package asterdoc

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"asterlab-mygo-prototype/internal/theme"
)

func TestGFMTableRoundTrip(t *testing.T) {
	t.Run("RichScientificAndEastAsianAlignment", func(t *testing.T) {
		raw := strings.Join([]string{
			`| 样品组别 | 配方 \| 备注 | 浓度 ($\mu\text{M}$) | 状态 |`,
			`| :--- | :---: | ---: | :--- |`,
			`| Q1-PBS | 缓冲液<br>空白对照 | 1.2e-3 | $T_{\text{gel}} \approx 31^\circ\text{C}$ |`,
			`| Q2-ExoGel | GelMA \| PDA | 10 µM | 稳定 |`,
		}, "\n")

		tbl, ok := ParseGFMTable(raw)
		if !ok || tbl == nil {
			t.Fatalf("ParseGFMTable failed for valid table")
		}
		if len(tbl.Headers) != 4 || len(tbl.Rows) != 2 {
			t.Fatalf("unexpected shape: cols=%d rows=%d", len(tbl.Headers), len(tbl.Rows))
		}
		if tbl.Headers[1] != "配方 | 备注" {
			t.Fatalf("expected unescaped pipe in header, got %q", tbl.Headers[1])
		}
		if tbl.Rows[1][1] != "GelMA | PDA" {
			t.Fatalf("expected unescaped pipe in body cell, got %q", tbl.Rows[1][1])
		}
		if tbl.Aligns[0] != gfmAlignLeft || tbl.Aligns[1] != gfmAlignCenter || tbl.Aligns[2] != gfmAlignRight {
			t.Fatalf("aligns mismatch: %+v", tbl.Aligns)
		}

		serialized := SerializeGFMTable(tbl)
		lines := strings.Split(serialized, "\n")
		if len(lines) != 4 {
			t.Fatalf("expected 4 lines, got %d:\n%s", len(lines), serialized)
		}
		// Verify alignment markers preserved.
		delimCells, okD := parseGFMPipeRowFlex(lines[1])
		if !okD || len(delimCells) != 4 {
			t.Fatalf("serialized delimiter row invalid: %q", lines[1])
		}
		if !strings.HasPrefix(delimCells[0], ":") || strings.HasSuffix(delimCells[0], ":") {
			t.Fatalf("col 0 should be left-aligned (:---), got %q", delimCells[0])
		}
		if !strings.HasPrefix(delimCells[1], ":") || !strings.HasSuffix(delimCells[1], ":") {
			t.Fatalf("col 1 should be center-aligned (:---:), got %q", delimCells[1])
		}
		if strings.HasPrefix(delimCells[2], ":") || !strings.HasSuffix(delimCells[2], ":") {
			t.Fatalf("col 2 should be right-aligned (---:), got %q", delimCells[2])
		}

		// Verify East Asian visual column widths align every unescaped '|' vertically.
		pipePositions := func(line string) []int {
			var pos []int
			col := 0
			for i := 0; i < len(line); {
				if line[i] == '\\' && i+1 < len(line) && line[i+1] == '|' {
					col += 2
					i += 2
					continue
				}
				if line[i] == '|' {
					pos = append(pos, col)
					col++
					i++
					continue
				}
				r, sz := utf8DecodeRune(line[i:])
				col += gfmRuneDisplayWidth(r)
				i += sz
			}
			return pos
		}
		wantPos := pipePositions(lines[0])
		for li := 1; li < len(lines); li++ {
			gotPos := pipePositions(lines[li])
			if fmt.Sprint(gotPos) != fmt.Sprint(wantPos) {
				t.Fatalf("pipe columns misaligned on line %d:\nwant=%v\ngot =%v\ntable:\n%s", li, wantPos, gotPos, serialized)
			}
		}

		// Re-parse serialized table and assert 100% lossless round-trip.
		tbl2, ok2 := ParseGFMTable(serialized)
		if !ok2 || !gfmTablesEqual(tbl, tbl2) {
			t.Fatalf("round-trip mismatch:\norig=%+v\ngot =%+v", tbl, tbl2)
		}
	})

	t.Run("EmptyBodySingleColumnAndRagged", func(t *testing.T) {
		// 1. Empty body table (0 data rows).
		emptyBody := "| H1 | H2 |\n| :--- | ---: |"
		tblEmpty, ok := ParseGFMTable(emptyBody)
		if !ok || len(tblEmpty.Headers) != 2 || len(tblEmpty.Rows) != 0 {
			t.Fatalf("empty body parse failed: ok=%v tbl=%+v", ok, tblEmpty)
		}
		serEmpty := SerializeGFMTable(tblEmpty)
		if strings.Count(serEmpty, "\n") != 1 {
			t.Fatalf("expected 2 lines for empty body table, got:\n%s", serEmpty)
		}

		// 2. Single-column table.
		singleCol := "| 样品 |\n| :---: |\n| S1 |\n| S2 |"
		tblSingle, ok := ParseGFMTable(singleCol)
		if !ok || len(tblSingle.Headers) != 1 || len(tblSingle.Rows) != 2 || tblSingle.Aligns[0] != gfmAlignCenter {
			t.Fatalf("single column parse failed: ok=%v tbl=%+v", ok, tblSingle)
		}
		serSingle := SerializeGFMTable(tblSingle)
		tblSingle2, ok := ParseGFMTable(serSingle)
		if !ok || !gfmTablesEqual(tblSingle, tblSingle2) {
			t.Fatalf("single column round-trip failed:\n%s", serSingle)
		}

		// 3. Ragged / uneven column counts across rows (must never drop data).
		ragged := strings.Join([]string{
			"| A | B |",
			"| --- | --- |",
			"| 1 |",
			"| 2 | 3 | 4 |",
		}, "\n")
		tblRagged, ok := ParseGFMTable(ragged)
		if !ok || len(tblRagged.Headers) != 3 || len(tblRagged.Rows) != 2 {
			t.Fatalf("ragged table parse failed: ok=%v tbl=%+v", ok, tblRagged)
		}
		if tblRagged.Rows[0][0] != "1" || tblRagged.Rows[0][1] != "" || tblRagged.Rows[0][2] != "" {
			t.Fatalf("row 0 padding wrong: %+v", tblRagged.Rows[0])
		}
		if tblRagged.Rows[1][2] != "4" {
			t.Fatalf("row 1 extra col dropped: %+v", tblRagged.Rows[1])
		}

		// 4. Raw newline in cell becomes <br> on serialize.
		tblSingle.Rows[0][0] = "第一行\n第二行"
		serNL := SerializeGFMTable(tblSingle)
		if !strings.Contains(serNL, "第一行<br>第二行") {
			t.Fatalf("expected newline encoded as <br>, got:\n%s", serNL)
		}
	})
}

func utf8DecodeRune(s string) (rune, int) {
	for i, r := range s {
		if i == 0 {
			return r, len(string(r))
		}
	}
	return 0, 1
}

func TestGFMTableScientificSortAndMutations(t *testing.T) {
	raw := strings.Join([]string{
		"| 样本 | 浓度 | 备注 |",
		"| :--- | ---: | :--- |",
		"| Q10-Ctrl | 10 µM | — |",
		"| Q2-ExoGel | 2 µM | 正常 |",
		"| Q1-PBS | — | 空白 |",
		"| Q3-Low | 1.2e-3 | 极低 |",
		"| Q4-NA | N/A | 缺失 |",
		"| Q5-Sci | 2.5×10^-4 | 科学计数 |",
	}, "\n")
	tbl, ok := ParseGFMTable(raw)
	if !ok {
		t.Fatalf("ParseGFMTable failed")
	}

	// Ascending scientific sort on column 1 (浓度).
	ascTbl, err := ApplyGFMTableMutation(tbl, TableMutation{Kind: MutSortCol, Col: 1, Ascending: true})
	if err != nil {
		t.Fatalf("sort asc failed: %v", err)
	}
	wantAsc := []string{"2.5×10^-4", "1.2e-3", "2 µM", "10 µM", "—", "N/A"}
	for i, want := range wantAsc {
		if got := ascTbl.Rows[i][1]; got != want {
			t.Fatalf("asc row %d = %q, want %q (all=%v)", i, got, want, colValues(ascTbl, 1))
		}
	}

	// Descending scientific sort on column 1: empty sentinels ("—", "N/A") MUST remain at bottom!
	descTbl, err := ApplyGFMTableMutation(tbl, TableMutation{Kind: MutSortCol, Col: 1, Ascending: false})
	if err != nil {
		t.Fatalf("sort desc failed: %v", err)
	}
	wantDesc := []string{"10 µM", "2 µM", "1.2e-3", "2.5×10^-4", "—", "N/A"}
	for i, want := range wantDesc {
		if got := descTbl.Rows[i][1]; got != want {
			t.Fatalf("desc row %d = %q, want %q (all=%v)", i, got, want, colValues(descTbl, 1))
		}
	}

	// Natural sort on column 0 (样本): Q1-PBS < Q2-ExoGel < Q3-Low < Q4-NA < Q5-Sci < Q10-Ctrl.
	natTbl, err := ApplyGFMTableMutation(tbl, TableMutation{Kind: MutSortCol, Col: 0, Ascending: true})
	if err != nil {
		t.Fatalf("natural sort failed: %v", err)
	}
	if natTbl.Rows[0][0] != "Q1-PBS" || natTbl.Rows[1][0] != "Q2-ExoGel" || natTbl.Rows[5][0] != "Q10-Ctrl" {
		t.Fatalf("natural sort order wrong: %v", colValues(natTbl, 0))
	}

	// Structural mutations: insert/delete/move row & col, align, and cannot delete last column.
	m1, err := ApplyGFMTableMutation(tbl, TableMutation{Kind: MutInsertRowAbove, Row: 0})
	if err != nil || len(m1.Rows) != len(tbl.Rows)+1 || m1.Rows[0][0] != "" {
		t.Fatalf("MutInsertRowAbove failed: err=%v len=%d", err, len(m1.Rows))
	}
	m2, err := ApplyGFMTableMutation(m1, TableMutation{Kind: MutDeleteRow, Row: 0})
	if err != nil || len(m2.Rows) != len(tbl.Rows) {
		t.Fatalf("MutDeleteRow failed: err=%v", err)
	}
	m3, err := ApplyGFMTableMutation(m2, TableMutation{Kind: MutInsertColRight, Col: 0})
	if err != nil || len(m3.Headers) != 4 || m3.Headers[1] != "" {
		t.Fatalf("MutInsertColRight failed: err=%v headers=%v", err, m3.Headers)
	}
	m4, err := ApplyGFMTableMutation(m3, TableMutation{Kind: MutMoveCol, Col: 3, TargetCol: 1})
	if err != nil || m4.Headers[1] != "备注" {
		t.Fatalf("MutMoveCol failed: err=%v headers=%v", err, m4.Headers)
	}
	m5, err := ApplyGFMTableMutation(m4, TableMutation{Kind: MutSetAlign, Col: 1, Align: gfmAlignCenter})
	if err != nil || m5.Aligns[1] != gfmAlignCenter {
		t.Fatalf("MutSetAlign failed: err=%v aligns=%v", err, m5.Aligns)
	}
	single, _ := ParseGFMTable("| Only |\n| :--- |\n| v |")
	if _, err := ApplyGFMTableMutation(single, TableMutation{Kind: MutDeleteCol, Col: 0}); err == nil {
		t.Fatalf("expected error deleting last remaining column")
	}
}

func colValues(tbl *gfmTableBlock, col int) []string {
	out := make([]string, len(tbl.Rows))
	for i, r := range tbl.Rows {
		if col < len(r) {
			out[i] = r[col]
		}
	}
	return out
}

func TestGFMTableTSVInterop(t *testing.T) {
	// Excel/Prism clipboard with CRLF, quoted multiline cell, and ragged row.
	rawTSV := "组别\t浓度\t备注\r\nG1\t2 µM\t\"第一行\r\n第二行\"\r\nG2\t10 µM\r\n"
	rows, ok := ParseClipboardTSV(rawTSV)
	if !ok || len(rows) != 3 || len(rows[0]) != 3 {
		t.Fatalf("ParseClipboardTSV failed: ok=%v rows=%+v", ok, rows)
	}
	if rows[1][2] != "第一行<br>第二行" {
		t.Fatalf("expected multiline quoted cell converted to <br>, got %q", rows[1][2])
	}
	if rows[2][2] != "" {
		t.Fatalf("expected ragged row padded with empty string, got %q", rows[2][2])
	}

	// Auto-create table detection for prose paste (consistent tab count >= 1, >= 2 rows).
	proseTSV := "A\tB\n1\t2\n3\t4\n"
	autoRows, autoOK := ShouldAutoCreateTableFromTSV(proseTSV)
	if !autoOK || len(autoRows) != 3 {
		t.Fatalf("ShouldAutoCreateTableFromTSV failed for valid TSV")
	}
	if _, badOK := ShouldAutoCreateTableFromTSV("only one line\twith tab"); badOK {
		t.Fatalf("single line TSV should not auto-create table")
	}

	tbl := BuildGFMTableFromTSV(autoRows)
	if tbl == nil || len(tbl.Headers) != 2 || len(tbl.Rows) != 2 {
		t.Fatalf("BuildGFMTableFromTSV failed: %+v", tbl)
	}

	// Region paste auto-expands rows and columns from (1, 1).
	pasted, err := ApplyGFMTableMutation(tbl, TableMutation{
		Kind:    MutPasteTSVRegion,
		Row:     1,
		Col:     1,
		TSVRows: [][]string{{"X", "Y"}, {"Z", "W"}},
	})
	if err != nil {
		t.Fatalf("MutPasteTSVRegion failed: %v", err)
	}
	if len(pasted.Headers) != 3 || len(pasted.Rows) != 3 {
		t.Fatalf("expected expanded 3x3 table, got cols=%d rows=%d", len(pasted.Headers), len(pasted.Rows))
	}
	if pasted.Rows[1][1] != "X" || pasted.Rows[1][2] != "Y" || pasted.Rows[2][1] != "Z" || pasted.Rows[2][2] != "W" {
		t.Fatalf("pasted values mismatch: %+v", pasted.Rows)
	}

	// Round-trip export back to TSV keeps empty cells empty (never "—").
	exported := FormatGFMTableAsTSV(pasted)
	expLines := strings.Split(exported, "\n")
	if len(expLines) != 4 || expLines[3] != "\tZ\tW" {
		t.Fatalf("FormatGFMTableAsTSV mismatch:\n%s", exported)
	}
}

func TestGFMTableBOFEOFAndStepNesting(t *testing.T) {
	// 1. BOF table (line 0): ExitGFMTableAbove must prepend blank line and land at 0.
	bofDoc := "| A | B |\n| :--- | :--- |\n| 1 | 2 |\nAfter"
	nextBOF, caretBOF, prepended := ExitGFMTableAbove(bofDoc, 0)
	if !prepended || caretBOF != 0 || !strings.HasPrefix(nextBOF, "\n| A | B |") {
		t.Fatalf("BOF exit above failed: prepended=%v caret=%d doc=%q", prepended, caretBOF, nextBOF)
	}

	// 2. EOF table (no trailing newline): ExitGFMTableBelow must append "\n" and land on new line.
	eofDoc := "Intro\n| A | B |\n| :--- | :--- |\n| 1 | 2 |"
	tblStart := strings.Index(eofDoc, "| A")
	nextEOF, caretEOF, appended := ExitGFMTableBelow(eofDoc, len(eofDoc))
	if !appended || caretEOF != len(nextEOF) || !strings.HasSuffix(nextEOF, "\n") {
		t.Fatalf("EOF exit below failed: appended=%v caret=%d len=%d", appended, caretEOF, len(nextEOF))
	}
	_ = tblStart

	// 3. Nested inside <step>...</step>: writeback adding rows must NEVER swallow </step>,
	// and ExitGFMTableBelow right before </step> inserts a clean line before </step>.
	stepDoc := strings.Join([]string{
		`<step id="s1" title="配液">`,
		`| 组分 | 体积 |`,
		`| :--- | ---: |`,
		`| PBS | 100 µL |`,
		`</step>`,
	}, "\n")
	spans := scanInlineGFMTables(stepDoc)
	if len(spans) != 1 {
		t.Fatalf("expected 1 GFM table inside <step>, got %d", len(spans))
	}
	sp := spans[0]
	if !IsGFMTableInsideStep(stepDoc, sp.OpenLineStart, sp.CloseLineEnd) {
		t.Fatalf("expected IsGFMTableInsideStep == true")
	}
	grown, err := ApplyGFMTableMutation(sp.Table, TableMutation{Kind: MutInsertRowBelow, Row: 0})
	if err != nil {
		t.Fatalf("insert row failed: %v", err)
	}
	updatedDoc, newStart, newEnd, lineDelta, err := ApplyGFMTableWriteback(stepDoc, sp.OpenLineStart, sp.CloseLineEnd, grown)
	if err != nil {
		t.Fatalf("ApplyGFMTableWriteback failed: %v", err)
	}
	if lineDelta != 1 {
		t.Fatalf("expected lineDelta=1 after adding 1 row, got %d", lineDelta)
	}
	if !strings.Contains(updatedDoc, "\n</step>") {
		t.Fatalf("writeback swallowed or corrupted </step>:\n%s", updatedDoc)
	}
	if !IsGFMTableInsideStep(updatedDoc, newStart, newEnd) {
		t.Fatalf("updated table should remain inside <step>")
	}

	// Exit below when </step> immediately follows table must insert a clean blank line before </step>.
	exitedDoc, caretPos, added := ExitGFMTableBelow(updatedDoc, newEnd)
	if !added {
		t.Fatalf("expected ExitGFMTableBelow before </step> to insert blank line")
	}
	if !strings.HasSuffix(strings.TrimSpace(exitedDoc), "</step>") {
		t.Fatalf("</step> missing after ExitGFMTableBelow:\n%s", exitedDoc)
	}
	if exitedDoc[caretPos:] != "\n</step>" {
		t.Fatalf("expected caret on blank line right before </step>, got rest=%q", exitedDoc[caretPos:])
	}
}

func TestGFMTableStableKeyNoFocusDrop(t *testing.T) {
	// Verifies FS-2026-002 §4.1: stable editor.Block.Key ("gfm-blk:<ordinal>:<dark>")
	// keeps the Block element mounted across SetBlocks updates, cell typing, Tab hops,
	// row insertion, and Chinese IME composition without destroying the element or dropping focus.
	if k1, k2 := GFMTableBlockKey(0, false), GFMTableBlockKey(0, false); k1 != "gfm-blk:0:false" || k1 != k2 {
		t.Fatalf("unexpected stable key: %q", k1)
	}
	if kDark := GFMTableBlockKey(2, true); kDark != "gfm-blk:2:true" {
		t.Fatalf("unexpected dark stable key: %q", kDark)
	}

	docText := "| 组别 | 浓度 |\n| :--- | ---: |\n| G1 | 2 µM |\n"
	spans := scanInlineGFMTables(docText)
	if len(spans) != 1 {
		t.Fatalf("expected 1 table span, got %d", len(spans))
	}
	hub := NewGFMTableSessionHub()
	sessSig := hub.EnsureSession(0, spans[0], false, false)

	edState := &editor.State{Buffer: editor.NewBuffer(docText)}
	contentMounts := 0
	var commits []string

	makeBlocks := func(tok theme.Tokens) []editor.Block {
		blk := NewGFMTableBlock(tok, GFMTableBlockOptions{
			Ordinal:     0,
			Line:        0,
			Dark:        false,
			SessionSig:  sessSig,
			ScrollState: hub.ScrollState(0),
			Callbacks: GFMTableCallbacks{
				OnCommit: func(sess *GFMTableSession, serializedMD string) {
					commits = append(commits, serializedMD)
				},
			},
		})
		origContent := blk.Content
		blk.Content = func(e ui.Element, b editor.Block) {
			contentMounts++
			origContent(e, b)
		}
		return []editor.Block{blk}
	}

	tok := theme.LightTokens()
	edState.SetReplacements([]editor.Replacement{{
		Start: spans[0].OpenLineStart,
		End:   spans[0].CloseRawEnd,
		Text:  "",
	}})
	edState.SetBlocks(makeBlocks(tok))

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(style.Width(640), style.Height(400)).Children(func() {
			editor.View(edState).Style(style.Width(style.Fill), style.Height(style.Fill))
		})
	}, 640, 400)
	defer tt.Close()

	tt.Frame()
	tt.Frame()
	if contentMounts != 1 {
		t.Fatalf("expected block Content mounted exactly once, got %d", contentMounts)
	}

	// Click body cell "G1" to enter Typora single-cell edit mode.
	if err := tt.Click("G1"); err != nil {
		t.Fatalf("click cell G1 failed: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	tt.Frame()

	if s := sessSig.Peek(); !s.IsEditing() || s.ActiveRow != 0 || s.ActiveCol != 0 {
		t.Fatalf("expected active cell (0,0), got row=%d col=%d", s.ActiveRow, s.ActiveCol)
	}

	// Simulate typing while SetBlocks is repeatedly called (as live_markdown does every edit).
	tt.Type("-A")
	tt.Frame()
	edState.SetBlocks(makeBlocks(tok))
	tt.Frame()
	if contentMounts != 1 {
		t.Fatalf("SetBlocks with stable key must NOT remount block Content, got mounts=%d", contentMounts)
	}

	// Chinese IME composition guard: composing + Enter/Tab/Escape must NOT navigate or exit cell!
	tt.Compose("shiyan", 6)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if s := sessSig.Peek(); !s.IsEditing() || s.ActiveRow != 0 || s.ActiveCol != 0 {
		t.Fatalf("IME composing keys leaked and moved/exited active cell: row=%d col=%d", s.ActiveRow, s.ActiveCol)
	}
	// Clear composition cleanly before continuing normal keyboard flow.
	tt.Compose("", 0)
	tt.Frame()

	// Tab commits "G1-A" and moves to (0, 1) without remounting the editor.Block.
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Frame()
	edState.SetBlocks(makeBlocks(tok))
	tt.Frame()

	if contentMounts != 1 {
		t.Fatalf("Tab cell hop remounted editor.Block Content: mounts=%d", contentMounts)
	}
	s := sessSig.Peek()
	if s.ActiveRow != 0 || s.ActiveCol != 1 {
		t.Fatalf("expected Tab to move to (0,1), got (%d,%d)", s.ActiveRow, s.ActiveCol)
	}
	if s.Table.Rows[0][0] != "G1-A" {
		t.Fatalf("expected committed value G1-A, got %q", s.Table.Rows[0][0])
	}
	if len(commits) == 0 {
		t.Fatalf("expected OnCommit fired on Tab")
	}
}

func TestGFMTableKeyboardPasteSortAndNesting(t *testing.T) {
	raw := strings.Join([]string{
		"| 样本 | 浓度 |",
		"| :--- | ---: |",
		"| G1 | 10 µM |",
		"| G2 | 2 µM |",
	}, "\n")
	tbl, ok := ParseGFMTable(raw)
	if !ok {
		t.Fatalf("ParseGFMTable failed")
	}
	span := inlineGFMTableSpan{
		OpenLine:      0,
		CloseLine:     3,
		OpenLineStart: 0,
		CloseLineEnd:  len(raw),
		CloseRawEnd:   len(raw),
		Table:         tbl,
		RawText:       raw,
	}
	hub := NewGFMTableSessionHub()
	sessSig := hub.EnsureSession(0, span, false, false)

	var exitAboveCount, exitBelowCount int
	var lastCommitted string
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(ui.Untrack(c.Theme))
		host := ui.Box().Style(style.Width(640))
		RenderGFMTableEditor(host, tok, GFMTableBlockOptions{
			Ordinal:     0,
			Line:        0,
			Dark:        false,
			SessionSig:  sessSig,
			ScrollState: hub.ScrollState(0),
			Callbacks: GFMTableCallbacks{
				OnCommit: func(_ *GFMTableSession, md string) {
					lastCommitted = md
				},
				OnExitAbove: func(_ *GFMTableSession) {
					exitAboveCount++
				},
				OnExitBelow: func(_ *GFMTableSession) {
					exitBelowCount++
				},
			},
		})
	}, 640, 480)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	// 1. Click cell (0,0) "G1" and check clean vs dirty takesInnerKey for Ctrl+Z.
	if err := tt.Click("G1"); err != nil {
		t.Fatalf("click G1 failed: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if GFMTableTakesInnerKey(sessSig.Peek(), ui.KeyEvent{Key: ui.KeyZ, Mods: ui.Ctrl}, false) {
		t.Fatalf("clean cell Ctrl+Z should delegate to outer doc undo (return false)")
	}
	if !GFMTableTakesInnerKey(sessSig.Peek(), ui.KeyEvent{Key: ui.KeyTab}, false) {
		t.Fatalf("Tab must be owned by active table cell")
	}

	// 2. Shift+Enter inserts <br> inside the active cell without leaving it.
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	if s := sessSig.Peek(); !s.IsEditing() || s.ActiveRow != 0 || s.ActiveCol != 0 {
		t.Fatalf("Shift+Enter should stay in cell (0,0), got (%d,%d)", s.ActiveRow, s.ActiveCol)
	}
	if !GFMTableTakesInnerKey(sessSig.Peek(), ui.KeyEvent{Key: ui.KeyZ, Mods: ui.Ctrl}, false) {
		t.Fatalf("dirty cell Ctrl+Z should stay in active cell (return true)")
	}

	// 3. ArrowUp from (0,0) -> header (-1,0), then ArrowUp from header -> OnExitAbove!
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	tt.Frame()
	if s := sessSig.Peek(); s.ActiveRow != GFMRowHeader || s.ActiveCol != 0 {
		t.Fatalf("expected ArrowUp to reach header (-1,0), got (%d,%d)", s.ActiveRow, s.ActiveCol)
	}
	if !strings.Contains(sessSig.Peek().Table.Rows[0][0], "<br>") {
		t.Fatalf("expected Shift+Enter <br> committed, got %q", sessSig.Peek().Table.Rows[0][0])
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if exitAboveCount != 1 || sessSig.Peek().IsEditing() {
		t.Fatalf("expected header ArrowUp to exit above, count=%d editing=%v", exitAboveCount, sessSig.Peek().IsEditing())
	}

	// 4. Click last cell (1,1) "2 µM", press Tab -> auto-append row 2 and focus (2,0)!
	if err := tt.Click("2 µM"); err != nil {
		t.Fatalf("click '2 µM' failed: %v", err)
	}
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Frame()
	if s := sessSig.Peek(); len(s.Table.Rows) != 3 || s.ActiveRow != 2 || s.ActiveCol != 0 {
		t.Fatalf("expected last-cell Tab to append row and focus (2,0), got rows=%d active=(%d,%d)", len(s.Table.Rows), s.ActiveRow, s.ActiveCol)
	}

	// 5. Shift+Tab wraps back to (1,1).
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	tt.Frame()
	if s := sessSig.Peek(); s.ActiveRow != 1 || s.ActiveCol != 1 {
		t.Fatalf("expected Shift+Tab to wrap to (1,1), got (%d,%d)", s.ActiveRow, s.ActiveCol)
	}

	// 6. Ctrl+Enter exits below cleanly.
	tt.Key(ui.Ctrl, ui.KeyEnter)
	tt.Frame()
	if exitBelowCount != 1 || sessSig.Peek().IsEditing() {
		t.Fatalf("expected Ctrl+Enter to exit below, count=%d editing=%v", exitBelowCount, sessSig.Peek().IsEditing())
	}

	// 7. Click cell (0,1) "10 µM", press Esc -> deactivates cleanly.
	if err := tt.Click("10 µM"); err != nil {
		t.Fatalf("click '10 µM' failed: %v", err)
	}
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if sessSig.Peek().IsEditing() {
		t.Fatalf("expected Esc to deactivate active cell")
	}

	// 8. Click header sort button on "浓度" -> 2 µM < 10 µM, blank row 2 at bottom!
	if err := tt.Click("按 浓度 排序"); err != nil {
		t.Fatalf("click sort button failed: %v", err)
	}
	tt.Frame()
	tt.Frame()
	s := sessSig.Peek()
	if s.Table.Rows[0][1] != "2 µM" || s.Table.Rows[1][1] != "10 µM" || s.Table.Rows[2][1] != "" {
		t.Fatalf("header sort order wrong: %v", colValues(s.Table, 1))
	}

	// 9. Notion-style edge '+' bars: 添加行 & 添加列.
	if err := tt.Click("添加行"); err != nil {
		t.Fatalf("click 添加行 failed: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if len(sessSig.Peek().Table.Rows) != 4 {
		t.Fatalf("expected 4 rows after 添加行, got %d", len(sessSig.Peek().Table.Rows))
	}
	if err := tt.Click("添加列"); err != nil {
		t.Fatalf("click 添加列 failed: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if len(sessSig.Peek().Table.Headers) != 3 {
		t.Fatalf("expected 3 cols after 添加列, got %d", len(sessSig.Peek().Table.Headers))
	}
	if lastCommitted == "" {
		t.Fatalf("expected committed Markdown output")
	}
}

func TestGFMTableWideLayoutDarkAndLightThemes(t *testing.T) {
	// Build a 10-column × 24-row biomedical dataset table to test defensive wide-table
	// layout under both Light and Dark themes and narrow (402px mobile & 520px) viewports.
	var sb strings.Builder
	sb.WriteString("| 样本ID | 实验组别 | 配方组成 | 药物浓度 | 温度 | pH | OD450 | 抑菌率 | 重复n | 备注说明 |\n")
	sb.WriteString("| :--- | :--- | :--- | ---: | ---: | ---: | ---: | ---: | :---: | :--- |\n")
	for i := 1; i <= 24; i++ {
		fmt.Fprintf(&sb, "| S-%02d | Q%d-ExoGel | GelMA 10%% + PDA | %.1f µM | 37.0 °C | 7.4 | %.3f | %.1f%% | 3 | 成熟生物膜对照样本 %d |\n",
			i, i, float64(i)*1.5, 0.125+float64(i)*0.02, 42.0+float64(i)*2.1, i)
	}
	raw := sb.String()
	tbl, ok := ParseGFMTable(raw)
	if !ok {
		t.Fatalf("ParseGFMTable failed on 24x10 table")
	}

	cases := []struct {
		name   string
		dark   bool
		mobile bool
		width  float32
	}{
		{"Light_Mobile_402px", false, true, 402},
		{"Dark_Mobile_402px", true, true, 402},
		{"Light_Narrow_520px", false, false, 520},
		{"Dark_Narrow_520px", true, false, 520},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hub := NewGFMTableSessionHub()
			sessSig := hub.EnsureSession(0, inlineGFMTableSpan{
				OpenLine:     0,
				CloseLine:    25,
				CloseLineEnd: len(raw),
				CloseRawEnd:  len(raw),
				Table:        tbl,
				RawText:      raw,
			}, false, false)

			tt := ui.NewTester(func() {
				c := ui.Current()
				if tc.dark {
					c.SetTheme(theme.DarkTheme())
				} else {
					c.SetTheme(theme.LightTheme())
				}
				tok := theme.GetTokens(ui.Untrack(c.Theme))
				host := ui.Box().Style(style.Width(tc.width))
				RenderGFMTableEditor(host, tok, GFMTableBlockOptions{
					Ordinal:       0,
					Line:          0,
					Dark:          tc.dark,
					MobileCompact: tc.mobile,
					SessionSig:    sessSig,
					ScrollState:   hub.ScrollState(0),
				})
			}, tc.width, 640)
			defer tt.Close()

			tt.Frame()
			tt.Frame()

			scrollSt := hub.ScrollState(0)
			if scrollSt.MaxX() <= 20 {
				t.Fatalf("%s: expected horizontal scroll for 10-col table at %.0fpx, got MaxX=%.1f", tc.name, tc.width, scrollSt.MaxX())
			}
			showL, showR := shouldShowGFMTableEdgeFades(scrollSt.X(), scrollSt.MaxX())
			if showL || !showR {
				t.Fatalf("%s: expected at-rest fades (false, true), got (%v, %v)", tc.name, showL, showR)
			}

			// Scroll to right end and confirm last column header ("备注说明") is visible inside viewport.
			scrollSt.ScrollTo(scrollSt.MaxX(), 0)
			tt.Frame()
			tt.Frame()
			rect, found := tt.Find("备注说明")
			if !found {
				t.Fatalf("%s: last column header not found after scrolling right", tc.name)
			}
			if rect.X < 0 || rect.X+rect.W > tc.width+2 {
				t.Fatalf("%s: last column header out of viewport [0, %.0f]: rect=%+v", tc.name, tc.width, rect)
			}
			if img := tt.Image(); img == nil {
				t.Fatalf("%s: expected non-nil rendered image", tc.name)
			}
		})
	}
}

func TestGFMTableReadOnlyDisablesEditing(t *testing.T) {
	raw := "| 样本 | 浓度 |\n| :--- | ---: |\n| G1 | 5 µM |"
	tbl, _ := ParseGFMTable(raw)
	hub := NewGFMTableSessionHub()
	sessSig := hub.EnsureSession(0, inlineGFMTableSpan{Table: tbl, RawText: raw}, true, false)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(ui.Untrack(c.Theme))
		host := ui.Box().Style(style.Width(520))
		RenderGFMTableEditor(host, tok, GFMTableBlockOptions{
			Ordinal:     0,
			ReadOnly:    true,
			SessionSig:  sessSig,
			ScrollState: hub.ScrollState(0),
		})
	}, 520, 320)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	_ = tt.Click("G1")
	tt.Frame()
	if sessSig.Peek().IsEditing() {
		t.Fatalf("read-only table must never enter cell editing mode")
	}
	if _, ok := tt.Find("添加行"); ok {
		t.Fatalf("read-only table must not render 添加行 bar")
	}
}

func TestGFMTableScanAndDragSelectionOverlay(t *testing.T) {
	doc := strings.Join([]string{
		"```markdown",
		"| fenced | ignored |",
		"| :--- | :--- |",
		"| 1 | 2 |",
		"```",
		"",
		"| 单列表 |",
		"| :---: |",
		"| S1 |",
		"",
		"| A | B |",
		"| :--- | ---: |",
	}, "\n")
	spans := ScanGFMTables(doc)
	if len(spans) != 2 {
		t.Fatalf("expected 2 tables (ignoring fenced block), got %d", len(spans))
	}
	if len(spans[0].Table.Headers) != 1 || spans[0].Table.Headers[0] != "单列表" || len(spans[0].Table.Rows) != 1 {
		t.Fatalf("single-column table scan mismatch: %+v", spans[0].Table)
	}
	if len(spans[1].Table.Headers) != 2 || len(spans[1].Table.Rows) != 0 {
		t.Fatalf("empty-body table scan mismatch: %+v", spans[1].Table)
	}

	// Verify DragSelSig overlay renders cleanly without remounting or crashing.
	dragSig := ui.NewSignal([3]int{0, 0, 0})
	hub := NewGFMTableSessionHub()
	sessSig := hub.EnsureSession(0, spans[0], false, false)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(ui.Untrack(c.Theme))
		host := ui.Box().Style(style.Width(480))
		RenderGFMTableEditor(host, tok, GFMTableBlockOptions{
			Ordinal:     0,
			SessionSig:  sessSig,
			ScrollState: hub.ScrollState(0),
			DragSelSig:  dragSig,
		})
	}, 480, 260)
	defer tt.Close()
	tt.Frame()
	dragSig.Set([3]int{1, spans[0].OpenLineStart, spans[0].CloseLineEnd})
	tt.Frame()
	if img := tt.Image(); img == nil {
		t.Fatalf("expected valid frame image with drag-selection overlay")
	}
}

// -----------------------------------------------------------------------------
// Performance Benchmarks (FS-2026-002 §3.2 budgets)
// -----------------------------------------------------------------------------

func buildBenchTable(rows, cols int) (*gfmTableBlock, string) {
	headers := make([]string, cols)
	aligns := make([]gfmTableAlign, cols)
	for c := 0; c < cols; c++ {
		headers[c] = fmt.Sprintf("列%d", c+1)
		if c%2 == 1 {
			aligns[c] = gfmAlignRight
		} else {
			aligns[c] = gfmAlignLeft
		}
	}
	body := make([][]string, rows)
	for r := 0; r < rows; r++ {
		row := make([]string, cols)
		for c := 0; c < cols; c++ {
			if c == 1 {
				row[c] = fmt.Sprintf("%.2f µM", float64((rows-r)%50)+0.5)
			} else {
				row[c] = fmt.Sprintf("val-%d-%d", r, c)
			}
		}
		body[r] = row
	}
	tbl := &gfmTableBlock{Headers: headers, Aligns: aligns, Rows: body}
	raw := SerializeGFMTable(tbl)
	tbl.Raw = raw
	return tbl, raw
}

func BenchmarkGFMTableParse50x8(b *testing.B) {
	_, raw := buildBenchTable(50, 8)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := ParseGFMTable(raw); !ok {
			b.Fatal("parse failed")
		}
	}
}

func BenchmarkGFMTableSort200Rows(b *testing.B) {
	tbl, _ := buildBenchTable(200, 8)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rowsCopy := make([][]string, len(tbl.Rows))
		copy(rowsCopy, tbl.Rows)
		sortGFMTableRowsInPlace(rowsCopy, 1, true)
	}
}

func BenchmarkGFMTableSerialize200x10(b *testing.B) {
	tbl, _ := buildBenchTable(200, 10)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = SerializeGFMTable(tbl)
	}
}
