package resultgrid

import (
	"image/png"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func schema() Schema {
	rows := []string{"A", "B", "C", "D", "E", "F", "G", "H"}
	cols := make([]string, 12)
	for i := range cols {
		cols[i] = string(rune('1' + i))
	}
	return Schema{ID: "test", Version: 1, RowLabels: rows, ColumnLabels: cols, Fields: []Field{{Key: "od450", Unit: "AU", DataType: "number"}}}
}
func TestEightByTwelvePasteAndSelection(t *testing.T) {
	g := New(schema(), nil)
	var input string
	for r := 0; r < 8; r++ {
		if r > 0 {
			input += "\n"
		}
		for c := 0; c < 12; c++ {
			if c > 0 {
				input += "\t"
			}
			input += "1.25"
		}
	}
	p, err := g.PasteTSV(input)
	if err != nil {
		t.Fatal(err)
	}
	if p.Rows != 8 || p.Columns != 12 || len(p.Cells) != 96 {
		t.Fatalf("preview dimensions: %+v cells=%d", p, len(p.Cells))
	}
	if err := g.CommitPaste(); err != nil {
		t.Fatal(err)
	}
	g.SetSelection(Selection{1, 2, 3, 5})
	selected := g.SelectedCells()
	if len(selected) != 12 {
		t.Fatalf("selected %d cells", len(selected))
	}
	if selected[0].Row != 1 || selected[0].Column != 2 || selected[11].Row != 3 || selected[11].Column != 5 {
		t.Fatalf("wrong rectangle: %+v", selected)
	}
}
func TestBlankInvalidOverwriteAndUndo(t *testing.T) {
	g := New(schema(), nil)
	if _, err := g.PasteTSV("not-number"); err == nil {
		t.Fatal("invalid value accepted")
	}
	p, err := g.PasteTSV("\t0")
	if err != nil || len(p.Cells) != 2 {
		t.Fatalf("blank/zero parse: %+v %v", p, err)
	}
	if err := g.CommitPaste(); err != nil {
		t.Fatal(err)
	}
	if a, _ := g.CellAt(0, 0); a.Value != nil || a.Status != "missing" {
		t.Fatalf("blank became value: %+v", a)
	}
	if b, _ := g.CellAt(0, 1); b.Value == nil || *b.Value != 0 {
		t.Fatalf("zero lost: %+v", b)
	}
	g.SetSelection(Selection{0, 1, 0, 1})
	_, _ = g.PasteTSV("2")
	if !g.ConfirmOverwrite {
		t.Fatal("overwrite confirmation not required")
	}
	if err := g.CommitPaste(); err == nil {
		t.Fatal("overwrite committed without confirmation")
	}
	if err := g.ConfirmPasteOverwrite(); err != nil {
		t.Fatal(err)
	}
	if !g.Undo() {
		t.Fatal("undo failed")
	}
	if !g.Redo() {
		t.Fatal("redo failed")
	}
}
func TestGridUIAndScreenshot(t *testing.T) {
	g := New(schema(), nil)
	tt := ui.NewTester(func() { View(g, Options{FullWidth: true}) }, 1200, 760)
	tt.Frame()
	f, err := os.Create("resultgrid.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestGridNativeTableCellSelectAndTypeToEdit(t *testing.T) {
	v := 0.42
	g := New(schema(), []Cell{{Row: 0, Column: 0, Value: &v, Status: "raw"}})
	tt := ui.NewTester(func() { View(g, Options{FullWidth: false}) }, 1000, 500)
	tt.Frame()

	if !tt.HasText("A") || !tt.HasText("0.42") {
		t.Fatalf("expected row header A and initial cell value 0.42, texts=%v", tt.Texts())
	}

	if err := tt.Click("0.42"); err != nil {
		t.Fatalf("click cell 0.42: %v", err)
	}
	tt.Frame()
	if g.Selection.StartRow != 0 || g.Selection.StartColumn != 0 {
		t.Fatalf("expected selection (0,0), got %+v", g.Selection)
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Fatalf("expected TypeToEdit table to report TextInputActive=true after cell click")
	}

	tt.Type("3.14")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	got, ok := g.CellAt(0, 0)
	val := -1.0
	if got.Value != nil {
		val = *got.Value
	}
	if !ok || got.Value == nil || val != 3.14 {
		t.Fatalf("expected TypeToEdit commit 3.14 at (0,0), got val=%v raw=%q err=%q cell=%+v", val, *g.input(0, 0), g.Error, got)
	}
}

func TestGridInvalidEditAndOverwriteErrorSurfaced(t *testing.T) {
	v := 1.23
	g := New(schema(), []Cell{{Row: 0, Column: 0, Value: &v, Status: "raw"}})
	tt := ui.NewTester(func() { View(g, Options{FullWidth: false}) }, 1000, 500)
	tt.Frame()

	// Invalid commit surfaces error banner without destroying table.
	if err := tt.Click("1.23"); err != nil {
		t.Fatalf("click cell 1.23: %v", err)
	}
	tt.Frame()
	tt.Type("abc")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if g.Error != "Invalid numeric value" || !tt.HasText("Invalid numeric value") {
		t.Fatalf("expected surfaced error banner, g.Error=%q texts=%v", g.Error, tt.Texts())
	}
	if !tt.HasText("A") {
		t.Fatalf("table row header disappeared after invalid edit: %v", tt.Texts())
	}

	// Recover with valid numeric value.
	if err := tt.Click("abc"); err != nil {
		t.Fatalf("click cell abc: %v", err)
	}
	tt.Frame()
	tt.Type("2.5")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if g.Error != "" || tt.HasText("Invalid numeric value") {
		t.Fatalf("expected error cleared after valid edit, g.Error=%q texts=%v", g.Error, tt.Texts())
	}
	got, _ := g.CellAt(0, 0)
	if got.Value == nil || *got.Value != 2.5 {
		t.Fatalf("expected 2.5 after recovery, got %+v", got)
	}
}
