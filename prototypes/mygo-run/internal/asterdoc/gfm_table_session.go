package asterdoc

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// ActiveRow sentinel values for GFMTableSession.
const (
	GFMRowInactive = -2
	GFMRowHeader   = -1
)

// TableMutationKind enumerates atomic structural and cell mutations on a GFM table.
type TableMutationKind uint8

const (
	MutSetCell TableMutationKind = iota
	MutInsertRowAbove
	MutInsertRowBelow
	MutDeleteRow
	MutInsertColLeft
	MutInsertColRight
	MutDeleteCol
	MutMoveRow
	MutMoveCol
	MutSetAlign
	MutSortCol
	MutPasteTSVRegion
)

// TableMutation describes a single atomic change applied via ApplyGFMTableMutation.
type TableMutation struct {
	Kind      TableMutationKind
	Row       int           // -1 for header row, 0..N-1 for body rows
	Col       int           // 0..C-1 column index
	TargetRow int           // destination row index for MutMoveRow
	TargetCol int           // destination col index for MutMoveCol
	Value     string        // cell text for MutSetCell
	Align     gfmTableAlign // alignment for MutSetAlign
	Ascending bool          // sort direction for MutSortCol
	TSVRows   [][]string    // 2D cell grid for MutPasteTSVRegion
}

// GFMTableSession holds the reactive editing state for one GFM pipe table instance
// inside a Markdown document. StableID and Ordinal are positional (by document
// appearance order), NEVER derived from a content hash, so editing cell text
// never invalidates the enclosing MyGo editor.Block element or drops IME/focus.
type GFMTableSession struct {
	StableID    string
	Ordinal     int
	Table       *gfmTableBlock
	OpenLine    int
	CloseLine   int
	ByteStart   int
	ByteEnd     int
	RawEnd      int // CloseRawEnd including trailing newline if present
	ActiveRow   int // GFMRowInactive (-2), GFMRowHeader (-1), or 0..N-1
	ActiveCol   int
	Draft       string
	DraftDirty  bool
	SortCol     int // -1 when unsorted
	SortAsc     bool
	ReadOnly    bool
	InStepBlock bool
	Rev         uint64
}

// GFMTableBlockKey returns the stable MyGo editor.Block.Key for a GFM table.
// It intentionally excludes RawText or any content hash so SetBlocks preserves
// the mounted element, TextInput focus, and Chinese IME composition state across
// keystrokes, cell hops, row/column mutations, and sorting.
func GFMTableBlockKey(stableOrdinal int, dark bool) string {
	return fmt.Sprintf("gfm-blk:%d:%t", stableOrdinal, dark)
}

// GFMTableStableID returns the stable logical identifier for a GFM table by document ordinal.
func GFMTableStableID(stableOrdinal int) string {
	return fmt.Sprintf("gfm-tbl:%d", stableOrdinal)
}

// NewGFMTableSession constructs an initial inactive session from a parsed table span.
func NewGFMTableSession(ordinal int, span inlineGFMTableSpan, readOnly bool, inStep bool) *GFMTableSession {
	tbl := cloneGFMTableBlock(span.Table)
	if tbl == nil && strings.TrimSpace(span.RawText) != "" {
		if parsed, ok := ParseGFMTable(span.RawText); ok {
			tbl = parsed
		}
	}
	rawEnd := span.CloseRawEnd
	if rawEnd < span.CloseLineEnd {
		rawEnd = span.CloseLineEnd
	}
	return &GFMTableSession{
		StableID:    GFMTableStableID(ordinal),
		Ordinal:     ordinal,
		Table:       tbl,
		OpenLine:    span.OpenLine,
		CloseLine:   span.CloseLine,
		ByteStart:   span.OpenLineStart,
		ByteEnd:     span.CloseLineEnd,
		RawEnd:      rawEnd,
		ActiveRow:   GFMRowInactive,
		ActiveCol:   -1,
		SortCol:     -1,
		SortAsc:     true,
		ReadOnly:    readOnly,
		InStepBlock: inStep,
		Rev:         1,
	}
}

// Clone returns a deep copy of s so signal updates remain immutable and race-free.
func (s *GFMTableSession) Clone() *GFMTableSession {
	if s == nil {
		return nil
	}
	cp := *s
	cp.Table = cloneGFMTableBlock(s.Table)
	return &cp
}

// IsEditing reports whether a cell inside this table is currently activated for inline editing.
func (s *GFMTableSession) IsEditing() bool {
	if s == nil || s.ReadOnly || s.Table == nil {
		return false
	}
	cols := len(s.Table.Headers)
	if cols == 0 {
		return false
	}
	return s.ActiveRow >= GFMRowHeader && s.ActiveRow < len(s.Table.Rows) && s.ActiveCol >= 0 && s.ActiveCol < cols
}

// ColCount returns the number of columns in the session's table.
func (s *GFMTableSession) ColCount() int {
	if s == nil || s.Table == nil {
		return 0
	}
	return len(s.Table.Headers)
}

// RowCount returns the number of body rows (excluding the header row).
func (s *GFMTableSession) RowCount() int {
	if s == nil || s.Table == nil {
		return 0
	}
	return len(s.Table.Rows)
}

// CellValue returns the raw Markdown text of cell (row, col), where row == -1 is the header.
func (s *GFMTableSession) CellValue(row, col int) string {
	if s == nil || s.Table == nil || col < 0 || col >= len(s.Table.Headers) {
		return ""
	}
	if row == GFMRowHeader {
		return s.Table.Headers[col]
	}
	if row >= 0 && row < len(s.Table.Rows) && col < len(s.Table.Rows[row]) {
		return s.Table.Rows[row][col]
	}
	return ""
}

// ClampActive keeps ActiveRow and ActiveCol within valid table dimensions if editing.
func (s *GFMTableSession) ClampActive() {
	if s == nil || s.ActiveRow < GFMRowHeader {
		return
	}
	if s.Table == nil || len(s.Table.Headers) == 0 {
		s.ActiveRow = GFMRowInactive
		s.ActiveCol = -1
		s.Draft = ""
		s.DraftDirty = false
		return
	}
	if s.ActiveCol < 0 {
		s.ActiveCol = 0
	} else if s.ActiveCol >= len(s.Table.Headers) {
		s.ActiveCol = len(s.Table.Headers) - 1
	}
	if s.ActiveRow >= len(s.Table.Rows) {
		s.ActiveRow = len(s.Table.Rows) - 1
	}
}

// GFMTableSessionHub manages reactive *ui.Signal[*GFMTableSession] instances and
// horizontal scroll states keyed by stable table ordinal inside one editor View.
type GFMTableSessionHub struct {
	sessions map[int]*ui.Signal[*GFMTableSession]
	scrolls  map[int]*ui.ScrollState
}

// NewGFMTableSessionHub creates an empty session hub for an editor View.
func NewGFMTableSessionHub() *GFMTableSessionHub {
	return &GFMTableSessionHub{
		sessions: map[int]*ui.Signal[*GFMTableSession]{},
		scrolls:  map[int]*ui.ScrollState{},
	}
}

// EnsureSession returns the stable reactive signal for table ordinal, creating it
// on first encounter or synchronizing external document updates without clobbering
// active cell focus / IME drafts on self-echoes.
func (h *GFMTableSessionHub) EnsureSession(ordinal int, span inlineGFMTableSpan, readOnly bool, inStep bool) *ui.Signal[*GFMTableSession] {
	if h == nil {
		return ui.NewSignal(NewGFMTableSession(ordinal, span, readOnly, inStep))
	}
	if h.sessions == nil {
		h.sessions = map[int]*ui.Signal[*GFMTableSession]{}
	}
	sig := h.sessions[ordinal]
	if sig == nil {
		sig = ui.NewSignal(NewGFMTableSession(ordinal, span, readOnly, inStep))
		h.sessions[ordinal] = sig
		return sig
	}

	cur := sig.Peek()
	if cur == nil {
		sig.Set(NewGFMTableSession(ordinal, span, readOnly, inStep))
		return sig
	}

	incomingRaw := span.RawText
	if incomingRaw == "" && span.Table != nil {
		incomingRaw = span.Table.Raw
	}
	curRaw := ""
	if cur.Table != nil {
		curRaw = cur.Table.Raw
	}

	sameContent := incomingRaw == curRaw
	if !sameContent && cur.Table != nil && span.Table != nil {
		sameContent = gfmTablesEqual(cur.Table, span.Table)
	}

	rawEnd := span.CloseRawEnd
	if rawEnd < span.CloseLineEnd {
		rawEnd = span.CloseLineEnd
	}
	// Self-echo or position-only shift: update line/byte coordinates without
	// triggering a reactive rebuild while the user is typing inside an active cell.
	if sameContent && cur.ReadOnly == readOnly && cur.InStepBlock == inStep {
		cur.OpenLine = span.OpenLine
		cur.CloseLine = span.CloseLine
		cur.ByteStart = span.OpenLineStart
		cur.ByteEnd = span.CloseLineEnd
		cur.RawEnd = rawEnd
		return sig
	}

	next := cur.Clone()
	if !sameContent {
		if span.Table != nil {
			next.Table = cloneGFMTableBlock(span.Table)
		} else if parsed, ok := ParseGFMTable(incomingRaw); ok {
			next.Table = parsed
		}
		next.DraftDirty = false
		if next.IsEditing() {
			next.ClampActive()
			if next.IsEditing() {
				next.Draft = next.CellValue(next.ActiveRow, next.ActiveCol)
			}
		}
	}
	next.OpenLine = span.OpenLine
	next.CloseLine = span.CloseLine
	next.ByteStart = span.OpenLineStart
	next.ByteEnd = span.CloseLineEnd
	next.RawEnd = rawEnd
	next.ReadOnly = readOnly
	next.InStepBlock = inStep
	if readOnly {
		next.ActiveRow = GFMRowInactive
		next.ActiveCol = -1
		next.Draft = ""
		next.DraftDirty = false
	}
	next.Rev++
	sig.Set(next)
	return sig
}

// Signal returns the existing session signal for ordinal, or nil if none exists.
func (h *GFMTableSessionHub) Signal(ordinal int) *ui.Signal[*GFMTableSession] {
	if h == nil || h.sessions == nil {
		return nil
	}
	return h.sessions[ordinal]
}

// ScrollState returns a persistent horizontal ScrollState for table ordinal.
func (h *GFMTableSessionHub) ScrollState(ordinal int) *ui.ScrollState {
	if h == nil {
		return ui.NewScrollState()
	}
	if h.scrolls == nil {
		h.scrolls = map[int]*ui.ScrollState{}
	}
	st := h.scrolls[ordinal]
	if st == nil {
		st = ui.NewScrollState()
		h.scrolls[ordinal] = st
	}
	return st
}

// ActiveSession returns the currently active (cell-editing) table session, if any.
func (h *GFMTableSessionHub) ActiveSession() (*ui.Signal[*GFMTableSession], *GFMTableSession) {
	if h == nil {
		return nil, nil
	}
	for _, sig := range h.sessions {
		if sig == nil {
			continue
		}
		sess := sig.Peek()
		if sess != nil && sess.IsEditing() {
			return sig, sess
		}
	}
	return nil, nil
}

// TakesInnerKey reports whether any active GFM table in this hub owns ev.
func (h *GFMTableSessionHub) TakesInnerKey(ev ui.KeyEvent, isComposing bool) bool {
	_, sess := h.ActiveSession()
	if sess == nil {
		return false
	}
	return GFMTableTakesInnerKey(sess, ev, isComposing)
}

// PruneFrom removes cached sessions for ordinals >= count when tables are removed.
func (h *GFMTableSessionHub) PruneFrom(count int) {
	if h == nil {
		return
	}
	for k := range h.sessions {
		if k >= count {
			delete(h.sessions, k)
		}
	}
	for k := range h.scrolls {
		if k >= count {
			delete(h.scrolls, k)
		}
	}
}

// GFMTableKeyAction describes the navigation or edit command resolved for a key event.
type GFMTableKeyAction uint8

const (
	GFMKeyPassThrough GFMTableKeyAction = iota
	GFMKeyComposingSwallow
	GFMKeyNextCell // Tab (wraps to next row; appends row on last cell)
	GFMKeyPrevCell // Shift+Tab (wraps to previous row)
	GFMKeyRowDown  // Enter (appends row on last row)
	GFMKeyArrowDown
	GFMKeyArrowUp
	GFMKeyInsertLineBreak // Shift+Enter -> <br>
	GFMKeyExitBelow       // Ctrl/Cmd+Enter
	GFMKeyEscape          // Esc -> commit & deactivate cell
	GFMKeyDelegateDocUndo // Ctrl/Cmd+Z when cell has no local unsaved edits
)

// ResolveGFMTableKey maps a keyboard event inside an active table cell to its
// canonical Excel/Typora table action while strictly honoring Chinese IME composition.
func ResolveGFMTableKey(sess *GFMTableSession, key ui.Key, mods ui.Modifiers, isComposing bool) GFMTableKeyAction {
	if sess == nil || !sess.IsEditing() {
		return GFMKeyPassThrough
	}
	if isComposing {
		switch key {
		case ui.KeyTab, ui.KeyEnter, ui.KeyEscape, ui.KeyUp, ui.KeyDown,
			ui.KeyLeft, ui.KeyRight, ui.KeyBackspace, ui.KeyDelete,
			ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown:
			return GFMKeyComposingSwallow
		}
		return GFMKeyPassThrough
	}

	hasPrimary := mods&(ui.Ctrl|ui.Super|ui.Cmd) != 0
	hasShift := mods&ui.Shift != 0
	hasAlt := mods&ui.Alt != 0

	switch key {
	case ui.KeyTab:
		if hasPrimary || hasAlt {
			return GFMKeyPassThrough
		}
		if hasShift {
			return GFMKeyPrevCell
		}
		return GFMKeyNextCell
	case ui.KeyEnter:
		if hasAlt {
			return GFMKeyPassThrough
		}
		if hasPrimary {
			return GFMKeyExitBelow
		}
		if hasShift {
			return GFMKeyInsertLineBreak
		}
		return GFMKeyRowDown
	case ui.KeyEscape:
		if mods == 0 {
			return GFMKeyEscape
		}
	case ui.KeyUp:
		if mods == 0 {
			return GFMKeyArrowUp
		}
	case ui.KeyDown:
		if mods == 0 {
			return GFMKeyArrowDown
		}
	case ui.KeyZ:
		if hasPrimary && !hasShift && !hasAlt && !sess.DraftDirty {
			return GFMKeyDelegateDocUndo
		}
	}
	return GFMKeyPassThrough
}

// GFMTableTakesInnerKey reports whether the outer live-Markdown editor must NOT
// intercept ev because the currently active GFM table cell owns the keystroke.
// When Ctrl/Cmd+Z is pressed on a clean (unmodified) cell, it returns false so
// the outer editor executes document-level atomic Undo.
func GFMTableTakesInnerKey(sess *GFMTableSession, ev ui.KeyEvent, isComposing bool) bool {
	if sess == nil || !sess.IsEditing() {
		return false
	}
	act := ResolveGFMTableKey(sess, ev.Key, ev.Mods, isComposing)
	if act == GFMKeyDelegateDocUndo {
		return false
	}
	if act != GFMKeyPassThrough {
		return true
	}
	// Editing keys typed inside the active TextInput also belong to the inner cell,
	// unless they are outer document commands (Undo on clean cell handled above,
	// Redo, Find, Save).
	hasPrimary := ev.Mods&(ui.Ctrl|ui.Super|ui.Cmd) != 0
	if hasPrimary {
		switch ev.Key {
		case ui.KeyZ:
			return sess.DraftDirty
		case ui.KeyY, ui.KeyF, ui.KeyS, ui.KeyP, ui.KeyO:
			return false
		case ui.KeyA, ui.KeyC, ui.KeyV, ui.KeyX:
			return true
		}
		return false
	}
	return true
}

// takesInnerKey is the package-internal convenience alias for outer live_markdown.go routing.
func takesInnerKey(sess *GFMTableSession, ev ui.KeyEvent, isComposing bool) bool {
	return GFMTableTakesInnerKey(sess, ev, isComposing)
}

// TakesInnerKey is the method form on GFMTableSession for ergonomic call sites.
func (s *GFMTableSession) TakesInnerKey(ev ui.KeyEvent, isComposing bool) bool {
	return GFMTableTakesInnerKey(s, ev, isComposing)
}

// -----------------------------------------------------------------------------
// GFM Parser & East-Asian-Width Auto-Aligned Pure .md Serializer
// -----------------------------------------------------------------------------

// parseGFMPipeRowFlex parses a GFM table row supporting:
//   - standard multi-column rows with or without outer pipes
//   - single-column rows with explicit outer pipe(s) (e.g. "| Col1 |")
//   - escaped pipe characters (`\|`) preserved as literal `|` inside cells
func parseGFMPipeRowFlex(line string) ([]string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.IndexByte(trimmed, '|') < 0 {
		return nil, false
	}
	hasLeading := trimmed[0] == '|'
	hasTrailing := trimmed[len(trimmed)-1] == '|' && !hasUnescapedTrailingBackslashPipe(trimmed)

	work := trimmed
	if hasLeading {
		work = work[1:]
	}
	if hasTrailing && len(work) > 0 {
		work = work[:len(work)-1]
	}

	var cells []string
	if strings.Index(work, `\|`) < 0 {
		// Fast zero-alloc path: no escaped pipes in row.
		estCols := strings.Count(work, "|") + 1
		cells = make([]string, 0, estCols)
		start := 0
		for {
			idx := strings.IndexByte(work[start:], '|')
			if idx < 0 {
				cells = append(cells, strings.TrimSpace(work[start:]))
				break
			}
			cells = append(cells, strings.TrimSpace(work[start:start+idx]))
			start += idx + 1
		}
	} else {
		var cur strings.Builder
		for i := 0; i < len(work); i++ {
			ch := work[i]
			if ch == '\\' && i+1 < len(work) && work[i+1] == '|' {
				cur.WriteByte('|')
				i++
				continue
			}
			if ch == '|' {
				cells = append(cells, strings.TrimSpace(cur.String()))
				cur.Reset()
				continue
			}
			cur.WriteByte(ch)
		}
		cells = append(cells, strings.TrimSpace(cur.String()))
	}

	// Single-column tables require explicit outer pipes so ordinary prose containing
	// one escaped or stray pipe is never misclassified.
	if len(cells) == 1 && !(hasLeading || hasTrailing) {
		return nil, false
	}
	if len(cells) == 0 {
		return nil, false
	}
	return cells, true
}

func hasUnescapedTrailingBackslashPipe(s string) bool {
	if !strings.HasSuffix(s, "|") {
		return false
	}
	bs := 0
	for i := len(s) - 2; i >= 0 && s[i] == '\\'; i-- {
		bs++
	}
	return bs%2 == 1
}

func isGFMDelimiterCell(c string) bool {
	if len(c) == 0 {
		return false
	}
	i, j := 0, len(c)
	if c[i] == ':' {
		i++
	}
	if j > i && c[j-1] == ':' {
		j--
	}
	if j <= i {
		return false
	}
	for k := i; k < j; k++ {
		if c[k] != '-' {
			return false
		}
	}
	return true
}

func parseGFMDelimiterRowFlex(line string) ([]gfmTableAlign, bool) {
	cells, ok := parseGFMPipeRowFlex(line)
	if !ok || len(cells) == 0 {
		return nil, false
	}
	aligns := make([]gfmTableAlign, len(cells))
	for i, raw := range cells {
		c := strings.TrimSpace(raw)
		if !isGFMDelimiterCell(c) {
			return nil, false
		}
		left := c[0] == ':'
		right := c[len(c)-1] == ':'
		switch {
		case left && right:
			aligns[i] = gfmAlignCenter
		case right:
			aligns[i] = gfmAlignRight
		default:
			aligns[i] = gfmAlignLeft
		}
	}
	return aligns, true
}

// ParseGFMTable parses a standalone GFM pipe table string into a normalized
// *gfmTableBlock, gracefully handling:
//   - empty body tables (header + delimiter only, 0 data rows)
//   - single-column tables (`| Col |\n| :--- |\n| val |`)
//   - ragged / uneven row column counts (auto-padded with "" without dropping data)
//   - escaped pipes (`\|`) and `<br>` line breaks
//   - alignment markers (`:---`, `:---:`, `---:`)
func ParseGFMTable(raw string) (*gfmTableBlock, bool) {
	norm := raw
	if strings.IndexByte(norm, '\r') >= 0 {
		norm = strings.ReplaceAll(norm, "\r\n", "\n")
		norm = strings.ReplaceAll(norm, "\r", "\n")
	}
	norm = strings.Trim(norm, "\n")
	if strings.TrimSpace(norm) == "" {
		return nil, false
	}
	firstNL := strings.IndexByte(norm, '\n')
	if firstNL < 0 {
		return nil, false
	}
	headers, okH := parseGFMPipeRowFlex(norm[:firstNL])
	if !okH {
		return nil, false
	}
	rest := norm[firstNL+1:]
	secondNL := strings.IndexByte(rest, '\n')
	var delimLine, body string
	if secondNL < 0 {
		delimLine = rest
		body = ""
	} else {
		delimLine = rest[:secondNL]
		body = rest[secondNL+1:]
	}
	aligns, okD := parseGFMDelimiterRowFlex(delimLine)
	if !okD {
		return nil, false
	}

	colCount := len(headers)
	if len(aligns) > colCount {
		colCount = len(aligns)
	}

	var parsedRows [][]string
	if body != "" {
		estRows := strings.Count(body, "\n") + 1
		parsedRows = make([][]string, 0, estRows)
		ragged := false
		start := 0
		for start <= len(body) {
			nl := strings.IndexByte(body[start:], '\n')
			var ln string
			if nl < 0 {
				ln = body[start:]
				start = len(body) + 1
			} else {
				ln = body[start : start+nl]
				start += nl + 1
			}
			if strings.TrimSpace(ln) == "" {
				continue
			}
			cells, okR := parseGFMPipeRowFlex(ln)
			if !okR {
				return nil, false
			}
			if len(cells) != colCount {
				ragged = true
				if len(cells) > colCount {
					colCount = len(cells)
				}
			}
			parsedRows = append(parsedRows, cells)
		}
		if ragged {
			for i, r := range parsedRows {
				if len(r) < colCount {
					nr := make([]string, colCount)
					copy(nr, r)
					parsedRows[i] = nr
				}
			}
		}
	}

	normHeaders := headers
	if len(normHeaders) < colCount {
		normHeaders = make([]string, colCount)
		copy(normHeaders, headers)
	}
	normAligns := aligns
	if len(normAligns) < colCount {
		normAligns = make([]gfmTableAlign, colCount)
		copy(normAligns, aligns)
	}

	return &gfmTableBlock{
		Start:   0,
		End:     len(raw),
		Raw:     raw,
		Headers: normHeaders,
		Aligns:  normAligns,
		Rows:    parsedRows,
	}, true
}

// escapeGFMCell prepares an in-memory cell string for emission inside a GFM pipe row:
//   - converts raw newlines to `<br>`
//   - escapes literal `|` to `\|`
func needsGFMCellEscape(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '|' || c == '\n' || c == '\r' {
			return true
		}
	}
	return false
}

func trimASCIISpace(s string) string {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	j := len(s)
	for j > i && (s[j-1] == ' ' || s[j-1] == '\t') {
		j--
	}
	return s[i:j]
}

// escapeGFMCell prepares an in-memory cell string for emission inside a GFM pipe row:
//   - converts raw newlines to `<br>`
//   - escapes literal `|` to `\|`
func escapeGFMCell(val string) string {
	s := trimASCIISpace(val)
	if s == "" {
		return ""
	}
	if !needsGFMCellEscape(s) {
		return s
	}
	s = strings.TrimSpace(val)
	if strings.IndexByte(s, '\r') >= 0 || strings.IndexByte(s, '\n') >= 0 {
		s = strings.ReplaceAll(s, "\r\n", "<br>")
		s = strings.ReplaceAll(s, "\n", "<br>")
		s = strings.ReplaceAll(s, "\r", "<br>")
	}
	if strings.IndexByte(s, '|') < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 4)
	for i := 0; i < len(s); i++ {
		if s[i] == '|' {
			b.WriteString(`\|`)
		} else {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// gfmDisplayWidth computes the monospace East Asian visual column width of s
// so CJK headers and ASCII numbers align vertically on pipe boundaries.
func gfmDisplayWidth(s string) int {
	w := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x80 {
			if c >= 0x20 && c != 0x7f {
				w++
			}
			continue
		}
		// Fall back to rune scan from first non-ASCII byte.
		for _, r := range s[i:] {
			w += gfmRuneDisplayWidth(r)
		}
		return w
	}
	return w
}

func gfmRuneDisplayWidth(r rune) int {
	if r < 0x20 || r == 0x7f {
		return 0
	}
	if r < 0x7f {
		return 1
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	// CJK / Hangul / Kana / Fullwidth forms / Emoji blocks.
	switch {
	case r >= 0x1100 && r <= 0x115F,
		r >= 0x2329 && r <= 0x232A,
		r >= 0x2E80 && r <= 0x303E,
		r >= 0x3040 && r <= 0x33FF,
		r >= 0x3400 && r <= 0x4DBF,
		r >= 0x4E00 && r <= 0xA4CF,
		r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE10 && r <= 0xFE19,
		r >= 0xFE30 && r <= 0xFE6F,
		r >= 0xFF01 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x1F300 && r <= 0x1FAFF,
		r >= 0x20000 && r <= 0x2FFFD,
		r >= 0x30000 && r <= 0x3FFFD:
		return 2
	}
	return 1
}

func gfmMinDelimWidth(a gfmTableAlign) int {
	if a == gfmAlignCenter {
		return 5 // :---:
	}
	return 4 // :--- or ---:
}

const (
	gfmSpaces64 = "                                                                "
	gfmDashes64 = "----------------------------------------------------------------"
)

// gfmInspectCell trims ASCII spaces, computes display width, and reports whether
// the cell needs pipe/newline escaping — all in a single byte scan.
func gfmInspectCell(raw string) (trimmed string, width int, needsEsc bool) {
	i := 0
	n := len(raw)
	for i < n && (raw[i] == ' ' || raw[i] == '\t') {
		i++
	}
	for n > i && (raw[n-1] == ' ' || raw[n-1] == '\t') {
		n--
	}
	s := raw[i:n]
	w := 0
	for k := 0; k < len(s); k++ {
		c := s[k]
		if c < 0x80 {
			if c == '|' || c == '\n' || c == '\r' {
				return s, 0, true
			}
			if c >= 0x20 && c != 0x7f {
				w++
			}
			continue
		}
		// Non-ASCII tail: check escape bytes and rune widths in one pass.
		for j := k; j < len(s); j++ {
			b := s[j]
			if b == '|' || b == '\n' || b == '\r' {
				return s, 0, true
			}
		}
		for _, r := range s[k:] {
			w += gfmRuneDisplayWidth(r)
		}
		return s, w, false
	}
	return s, w, false
}

func appendGFMRepeat(buf []byte, pattern string, n int) []byte {
	for n > 0 {
		chunk := min(n, len(pattern))
		buf = append(buf, pattern[:chunk]...)
		n -= chunk
	}
	return buf
}

func appendGFMPaddedCell(buf []byte, escaped string, dispW, targetWidth int, align gfmTableAlign) []byte {
	pad := targetWidth - dispW
	if pad <= 0 {
		return append(buf, escaped...)
	}
	switch align {
	case gfmAlignRight:
		buf = appendGFMRepeat(buf, gfmSpaces64, pad)
		return append(buf, escaped...)
	case gfmAlignCenter:
		left := pad / 2
		right := pad - left
		buf = appendGFMRepeat(buf, gfmSpaces64, left)
		buf = append(buf, escaped...)
		return appendGFMRepeat(buf, gfmSpaces64, right)
	default:
		buf = append(buf, escaped...)
		return appendGFMRepeat(buf, gfmSpaces64, pad)
	}
}

func appendGFMDelimiter(buf []byte, width int, align gfmTableAlign) []byte {
	switch align {
	case gfmAlignCenter:
		buf = append(buf, ':')
		buf = appendGFMRepeat(buf, gfmDashes64, max(3, width-2))
		return append(buf, ':')
	case gfmAlignRight:
		buf = appendGFMRepeat(buf, gfmDashes64, max(3, width-1))
		return append(buf, ':')
	default:
		buf = append(buf, ':')
		return appendGFMRepeat(buf, gfmDashes64, max(3, width-1))
	}
}

// SerializeGFMTable formats tbl as a clean, column-aligned pure Markdown GFM pipe
// table, preserving alignment markers (`:---`, `:---:`, `---:`), escaping literal
// pipe characters, converting newlines to `<br>`, and aligning East Asian column widths.
func SerializeGFMTable(tbl *gfmTableBlock) string {
	if tbl == nil || len(tbl.Headers) == 0 {
		return ""
	}
	cols := len(tbl.Headers)
	for _, r := range tbl.Rows {
		if len(r) > cols {
			cols = len(r)
		}
	}

	var alignBuf [16]gfmTableAlign
	var widthBuf [16]int
	var aligns []gfmTableAlign
	var colWidths []int
	if cols <= len(alignBuf) {
		aligns = alignBuf[:cols]
		colWidths = widthBuf[:cols]
	} else {
		aligns = make([]gfmTableAlign, cols)
		colWidths = make([]int, cols)
	}
	for c := 0; c < cols; c++ {
		if c < len(tbl.Aligns) {
			aligns[c] = tbl.Aligns[c]
		} else {
			aligns[c] = gfmAlignLeft
		}
		colWidths[c] = gfmMinDelimWidth(aligns[c])
	}

	// Pass 1: single-pass width scan (no allocations on normal cells).
	for c := 0; c < cols && c < len(tbl.Headers); c++ {
		_, w, esc := gfmInspectCell(tbl.Headers[c])
		if esc {
			w = gfmDisplayWidth(escapeGFMCell(tbl.Headers[c]))
		}
		if w > colWidths[c] {
			colWidths[c] = w
		}
	}
	for _, row := range tbl.Rows {
		limit := min(cols, len(row))
		for c := 0; c < limit; c++ {
			_, w, esc := gfmInspectCell(row[c])
			if esc {
				w = gfmDisplayWidth(escapeGFMCell(row[c]))
			}
			if w > colWidths[c] {
				colWidths[c] = w
			}
		}
	}

	estRowLen := 4
	for _, cw := range colWidths {
		estRowLen += cw + 3
	}
	var b strings.Builder
	b.Grow(estRowLen * (len(tbl.Rows) + 2))

	writePadded := func(cell string, dispW, targetW int, align gfmTableAlign) {
		pad := targetW - dispW
		if pad <= 0 {
			b.WriteString(cell)
			return
		}
		switch align {
		case gfmAlignRight:
			for pad > 0 {
				c := min(pad, len(gfmSpaces64))
				b.WriteString(gfmSpaces64[:c])
				pad -= c
			}
			b.WriteString(cell)
		case gfmAlignCenter:
			left := pad / 2
			right := pad - left
			for left > 0 {
				c := min(left, len(gfmSpaces64))
				b.WriteString(gfmSpaces64[:c])
				left -= c
			}
			b.WriteString(cell)
			for right > 0 {
				c := min(right, len(gfmSpaces64))
				b.WriteString(gfmSpaces64[:c])
				right -= c
			}
		default:
			b.WriteString(cell)
			for pad > 0 {
				c := min(pad, len(gfmSpaces64))
				b.WriteString(gfmSpaces64[:c])
				pad -= c
			}
		}
	}

	writeRow := func(cells []string) {
		b.WriteString("| ")
		for c := 0; c < cols; c++ {
			if c > 0 {
				b.WriteString(" | ")
			}
			var cell string
			var w int
			if c < len(cells) {
				var esc bool
				cell, w, esc = gfmInspectCell(cells[c])
				if esc {
					cell = escapeGFMCell(cells[c])
					w = gfmDisplayWidth(cell)
				}
			}
			writePadded(cell, w, colWidths[c], aligns[c])
		}
		b.WriteString(" |")
	}

	writeRow(tbl.Headers)
	b.WriteString("\n| ")
	for c := 0; c < cols; c++ {
		if c > 0 {
			b.WriteString(" | ")
		}
		w := colWidths[c]
		switch aligns[c] {
		case gfmAlignCenter:
			b.WriteByte(':')
			for d := max(3, w-2); d > 0; {
				ch := min(d, len(gfmDashes64))
				b.WriteString(gfmDashes64[:ch])
				d -= ch
			}
			b.WriteByte(':')
		case gfmAlignRight:
			for d := max(3, w-1); d > 0; {
				ch := min(d, len(gfmDashes64))
				b.WriteString(gfmDashes64[:ch])
				d -= ch
			}
			b.WriteByte(':')
		default:
			b.WriteByte(':')
			for d := max(3, w-1); d > 0; {
				ch := min(d, len(gfmDashes64))
				b.WriteString(gfmDashes64[:ch])
				d -= ch
			}
		}
	}
	b.WriteString(" |")

	for _, row := range tbl.Rows {
		b.WriteByte('\n')
		writeRow(row)
	}
	return b.String()
}

// -----------------------------------------------------------------------------
// Atomic Mutations & Scientific Numeric-Aware Sorting
// -----------------------------------------------------------------------------

func cloneGFMTableBlock(tbl *gfmTableBlock) *gfmTableBlock {
	if tbl == nil {
		return nil
	}
	cols := len(tbl.Headers)
	for _, r := range tbl.Rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	headers := make([]string, cols)
	copy(headers, tbl.Headers)
	aligns := make([]gfmTableAlign, cols)
	copy(aligns, tbl.Aligns)
	rows := make([][]string, len(tbl.Rows))
	for i, r := range tbl.Rows {
		nr := make([]string, cols)
		copy(nr, r)
		rows[i] = nr
	}
	return &gfmTableBlock{
		Start:   tbl.Start,
		End:     tbl.End,
		Raw:     tbl.Raw,
		Headers: headers,
		Aligns:  aligns,
		Rows:    rows,
	}
}

func gfmTablesEqual(a, b *gfmTableBlock) bool {
	if a == nil || b == nil {
		return a == b
	}
	if !slices.Equal(a.Headers, b.Headers) || !slices.Equal(a.Aligns, b.Aligns) || len(a.Rows) != len(b.Rows) {
		return false
	}
	for i := range a.Rows {
		if !slices.Equal(a.Rows[i], b.Rows[i]) {
			return false
		}
	}
	return true
}

// ApplyGFMTableMutation applies one atomic mutation to a deep copy of tbl,
// returning the updated *gfmTableBlock with its Raw field freshly serialized.
func ApplyGFMTableMutation(tbl *gfmTableBlock, mut TableMutation) (*gfmTableBlock, error) {
	if tbl == nil || len(tbl.Headers) == 0 {
		return nil, errors.New("empty GFM table")
	}
	next := cloneGFMTableBlock(tbl)
	cols := len(next.Headers)

	switch mut.Kind {
	case MutSetCell:
		if mut.Col < 0 || mut.Col >= cols {
			return nil, fmt.Errorf("column %d out of range [0, %d)", mut.Col, cols)
		}
		if mut.Row == GFMRowHeader {
			next.Headers[mut.Col] = mut.Value
		} else if mut.Row >= 0 && mut.Row < len(next.Rows) {
			next.Rows[mut.Row][mut.Col] = mut.Value
		} else {
			return nil, fmt.Errorf("row %d out of range [-1, %d)", mut.Row, len(next.Rows))
		}

	case MutInsertRowAbove:
		idx := mut.Row
		if idx < 0 {
			idx = 0
		}
		if idx > len(next.Rows) {
			idx = len(next.Rows)
		}
		blank := make([]string, cols)
		next.Rows = slices.Insert(next.Rows, idx, blank)

	case MutInsertRowBelow:
		idx := mut.Row + 1
		if idx < 0 {
			idx = 0
		}
		if idx > len(next.Rows) {
			idx = len(next.Rows)
		}
		blank := make([]string, cols)
		next.Rows = slices.Insert(next.Rows, idx, blank)

	case MutDeleteRow:
		if mut.Row < 0 || mut.Row >= len(next.Rows) {
			return nil, fmt.Errorf("cannot delete row %d", mut.Row)
		}
		next.Rows = slices.Delete(next.Rows, mut.Row, mut.Row+1)

	case MutInsertColLeft:
		idx := mut.Col
		if idx < 0 {
			idx = 0
		}
		if idx > cols {
			idx = cols
		}
		next.Headers = slices.Insert(next.Headers, idx, "")
		next.Aligns = slices.Insert(next.Aligns, idx, gfmAlignLeft)
		for r := range next.Rows {
			next.Rows[r] = slices.Insert(next.Rows[r], idx, "")
		}

	case MutInsertColRight:
		idx := mut.Col + 1
		if idx < 0 {
			idx = 0
		}
		if idx > cols {
			idx = cols
		}
		next.Headers = slices.Insert(next.Headers, idx, "")
		next.Aligns = slices.Insert(next.Aligns, idx, gfmAlignLeft)
		for r := range next.Rows {
			next.Rows[r] = slices.Insert(next.Rows[r], idx, "")
		}

	case MutDeleteCol:
		if cols <= 1 {
			return nil, errors.New("cannot delete the last remaining column")
		}
		if mut.Col < 0 || mut.Col >= cols {
			return nil, fmt.Errorf("column %d out of range", mut.Col)
		}
		next.Headers = slices.Delete(next.Headers, mut.Col, mut.Col+1)
		next.Aligns = slices.Delete(next.Aligns, mut.Col, mut.Col+1)
		for r := range next.Rows {
			next.Rows[r] = slices.Delete(next.Rows[r], mut.Col, mut.Col+1)
		}

	case MutMoveRow:
		if mut.Row < 0 || mut.Row >= len(next.Rows) {
			return nil, fmt.Errorf("source row %d out of range", mut.Row)
		}
		dst := mut.TargetRow
		if dst < 0 {
			dst = 0
		}
		if dst >= len(next.Rows) {
			dst = len(next.Rows) - 1
		}
		if dst != mut.Row {
			moved := next.Rows[mut.Row]
			next.Rows = slices.Delete(next.Rows, mut.Row, mut.Row+1)
			next.Rows = slices.Insert(next.Rows, dst, moved)
		}

	case MutMoveCol:
		if mut.Col < 0 || mut.Col >= cols {
			return nil, fmt.Errorf("source col %d out of range", mut.Col)
		}
		dst := mut.TargetCol
		if dst < 0 {
			dst = 0
		}
		if dst >= cols {
			dst = cols - 1
		}
		if dst != mut.Col {
			h := next.Headers[mut.Col]
			a := next.Aligns[mut.Col]
			next.Headers = slices.Delete(next.Headers, mut.Col, mut.Col+1)
			next.Headers = slices.Insert(next.Headers, dst, h)
			next.Aligns = slices.Delete(next.Aligns, mut.Col, mut.Col+1)
			next.Aligns = slices.Insert(next.Aligns, dst, a)
			for r := range next.Rows {
				v := next.Rows[r][mut.Col]
				next.Rows[r] = slices.Delete(next.Rows[r], mut.Col, mut.Col+1)
				next.Rows[r] = slices.Insert(next.Rows[r], dst, v)
			}
		}

	case MutSetAlign:
		if mut.Col < 0 || mut.Col >= cols {
			return nil, fmt.Errorf("column %d out of range", mut.Col)
		}
		next.Aligns[mut.Col] = mut.Align

	case MutSortCol:
		if mut.Col < 0 || mut.Col >= cols {
			return nil, fmt.Errorf("column %d out of range", mut.Col)
		}
		sortGFMTableRowsInPlace(next.Rows, mut.Col, mut.Ascending)

	case MutPasteTSVRegion:
		if len(mut.TSVRows) == 0 {
			return nil, errors.New("empty TSV paste region")
		}
		startCol := max(0, mut.Col)
		maxPasteCols := 0
		for _, pr := range mut.TSVRows {
			if len(pr) > maxPasteCols {
				maxPasteCols = len(pr)
			}
		}
		if maxPasteCols == 0 {
			return nil, errors.New("empty TSV columns")
		}
		needCols := startCol + maxPasteCols
		if needCols > cols {
			extra := needCols - cols
			for i := 0; i < extra; i++ {
				next.Headers = append(next.Headers, "")
				next.Aligns = append(next.Aligns, gfmAlignLeft)
			}
			for r := range next.Rows {
				for i := 0; i < extra; i++ {
					next.Rows[r] = append(next.Rows[r], "")
				}
			}
			cols = needCols
		}
		pasteIdx := 0
		bodyStartRow := mut.Row
		if mut.Row == GFMRowHeader {
			for dc, val := range mut.TSVRows[0] {
				next.Headers[startCol+dc] = val
			}
			pasteIdx = 1
			bodyStartRow = 0
		} else if bodyStartRow < 0 {
			bodyStartRow = 0
		}
		remRows := len(mut.TSVRows) - pasteIdx
		if remRows > 0 {
			needRows := bodyStartRow + remRows
			for len(next.Rows) < needRows {
				next.Rows = append(next.Rows, make([]string, cols))
			}
			for dr := 0; dr < remRows; dr++ {
				srcRow := mut.TSVRows[pasteIdx+dr]
				for dc, val := range srcRow {
					next.Rows[bodyStartRow+dr][startCol+dc] = val
				}
			}
		}

	default:
		return nil, fmt.Errorf("unknown table mutation kind %d", mut.Kind)
	}

	next.Raw = SerializeGFMTable(next)
	return next, nil
}

// IsEmptyScientificCell reports whether raw is an empty or missing-value sentinel
// (`""`, `—`, `–`, `-`, `N/A`, `NA`, `NaN`, `null`, `无`, `/`) that must always
// sink to the bottom during sorting.
func IsEmptyScientificCell(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return true
	}
	if len(s) > 4 {
		return false
	}
	switch s {
	case "-", "—", "–", "/", "无",
		"N/A", "n/a", "NA", "na", "NaN", "nan", "null", "NULL", "none", "NONE":
		return true
	}
	return strings.EqualFold(s, "n/a") || strings.EqualFold(s, "na") ||
		strings.EqualFold(s, "nan") || strings.EqualFold(s, "null") || strings.EqualFold(s, "none")
}

var gfmPow10 = [11]float64{
	1, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10,
}

// ParseScientificSortValue extracts a leading scientific numeric value from a table cell.
// Supports:
//   - signed decimals and thousands separators (`-4.5`, `+14.8 °C`, `1,250.5`)
//   - scientific notation (`1.2e-3`, `1.5E+4`, `10^-3`, `10⁻³`, `2.5×10^-4`, `$1.5\times 10^{-4}$`)
//   - trailing scientific units (`10 µM`, `2 µM`, `25 µg/mL`, `96.4%`, `48 h`)
//   - leading comparison/approximation symbols (`< 0.01`, `≤ 0.05`, `≈ 37 °C`)
func ParseScientificSortValue(raw string) (float64, bool) {
	if IsEmptyScientificCell(raw) {
		return 0, false
	}
	s := strings.TrimSpace(raw)
	if len(s) > 0 && (s[0] == '*' || s[0] == '`' || s[0] == '$') {
		s = strings.TrimSpace(strings.Trim(s, "*`$ "))
	}
	if s == "" {
		return 0, false
	}

	// Strip optional leading comparator symbols (`<`, `>`, `≤`, `≥`, `~`, `≈`).
	if s[0] == '<' || s[0] == '>' || s[0] == '~' || s[0] >= 0x80 {
		for _, pref := range []string{"<=", ">=", "≤", "≥", "≈", "~", "<", ">"} {
			if strings.HasPrefix(s, pref) {
				s = strings.TrimSpace(s[len(pref):])
				break
			}
		}
	}
	if s == "" {
		return 0, false
	}

	// Parse leading sign + mantissa digits (with optional thousand commas).
	i := 0
	neg := false
	if s[i] == '+' {
		i++
	} else if s[i] == '-' {
		neg = true
		i++
	}
	hasDigit := false
	hasDot := false
	hasComma := false
	var fastMant uint64
	fracDigits := 0
	totalDigits := 0
	for i < len(s) {
		ch := s[i]
		if ch >= '0' && ch <= '9' {
			hasDigit = true
			if totalDigits < 15 {
				fastMant = fastMant*10 + uint64(ch-'0')
				if hasDot {
					fracDigits++
				}
			}
			totalDigits++
			i++
			continue
		}
		if ch == '.' && !hasDot {
			hasDot = true
			i++
			continue
		}
		if ch == ',' && !hasDot && hasDigit && i+3 < len(s) &&
			isASCIIDigit(s[i+1]) && isASCIIDigit(s[i+2]) && isASCIIDigit(s[i+3]) {
			hasComma = true
			i++
			continue
		}
		break
	}
	if !hasDigit {
		return 0, false
	}

	// Standard e/E exponent (e.g. 1.2e-3, 1.5E+4).
	hasExp := false
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		expDigits := j
		for j < len(s) && isASCIIDigit(s[j]) {
			j++
		}
		if j > expDigits {
			hasExp = true
			i = j
		}
	}

	var baseVal float64
	if !hasExp && totalDigits <= 15 && fracDigits <= 10 {
		baseVal = float64(fastMant)
		if fracDigits > 0 {
			baseVal /= gfmPow10[fracDigits]
		}
		if neg {
			baseVal = -baseVal
		}
	} else {
		numStr := s[:i]
		if hasComma {
			var numBuf [64]byte
			nb := 0
			for k := 0; k < i && nb < len(numBuf); k++ {
				if s[k] != ',' {
					numBuf[nb] = s[k]
					nb++
				}
			}
			numStr = string(numBuf[:nb])
		}
		var err error
		baseVal, err = strconv.ParseFloat(numStr, 64)
		if err != nil || math.IsNaN(baseVal) || math.IsInf(baseVal, 0) {
			return 0, false
		}
	}

	rest := strings.TrimSpace(s[i:])
	if rest == "" {
		return baseVal, true
	}

	// Handle power-of-ten forms:
	//   - `10^-3`, `10^{-3}`, `10⁻³`
	//   - `2.5×10^-4`, `2.5 * 10^-4`, `2.5 x 10^-4`, `2.5 \times 10^{-4}`
	if baseVal == 10 || baseVal == -10 {
		if exp, consumed := parsePowerExponent(rest); consumed {
			sign := 1.0
			if baseVal < 0 {
				sign = -1.0
			}
			v := sign * math.Pow(10, float64(exp))
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				return v, true
			}
		}
	}

	if mulRest, ok := stripTimesTenPrefix(rest); ok {
		if exp, consumed := parsePowerExponent(mulRest); consumed {
			v := baseVal * math.Pow(10, float64(exp))
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				return v, true
			}
		}
	}

	// Ensure trailing characters are a plausible unit/separator rather than a date/time
	// like "2026-12-29" or "09:30".
	if rest[0] == ':' || rest[0] == '/' || rest[0] == '-' {
		if len(rest) > 1 && isASCIIDigit(rest[1]) {
			return 0, false
		}
	}
	return baseVal, true
}

func isASCIIDigit(b byte) bool { return b >= '0' && b <= '9' }

func stripTimesTenPrefix(rest string) (string, bool) {
	s := strings.TrimSpace(rest)
	for _, mul := range []string{`\times`, "×", "*", "x", "X"} {
		if strings.HasPrefix(s, mul) {
			after := strings.TrimSpace(s[len(mul):])
			if strings.HasPrefix(after, "10") {
				return strings.TrimSpace(after[2:]), true
			}
		}
	}
	return "", false
}

func parsePowerExponent(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	// Caret exponent: ^-3 or ^{-3}
	if s[0] == '^' {
		t := strings.TrimSpace(s[1:])
		if strings.HasPrefix(t, "{") {
			if closeIdx := strings.IndexByte(t, '}'); closeIdx > 1 {
				t = strings.TrimSpace(t[1:closeIdx])
				if n, err := strconv.Atoi(t); err == nil {
					return n, true
				}
			}
			return 0, false
		}
		j := 0
		if j < len(t) && (t[j] == '+' || t[j] == '-') {
			j++
		}
		start := j
		for j < len(t) && isASCIIDigit(t[j]) {
			j++
		}
		if j > start {
			if n, err := strconv.Atoi(t[:j]); err == nil {
				return n, true
			}
		}
		return 0, false
	}
	// Unicode superscript exponent: ⁻³, ⁴, ⁺²
	var supBuf [16]byte
	sb := 0
	for _, r := range s {
		b, ok := decodeSuperscriptRune(r)
		if !ok {
			break
		}
		if sb < len(supBuf) {
			supBuf[sb] = b
			sb++
		}
	}
	if sb > 0 {
		if n, err := strconv.Atoi(string(supBuf[:sb])); err == nil {
			return n, true
		}
	}
	return 0, false
}

func decodeSuperscriptRune(r rune) (byte, bool) {
	switch r {
	case '⁰':
		return '0', true
	case '¹':
		return '1', true
	case '²':
		return '2', true
	case '³':
		return '3', true
	case '⁴':
		return '4', true
	case '⁵':
		return '5', true
	case '⁶':
		return '6', true
	case '⁷':
		return '7', true
	case '⁸':
		return '8', true
	case '⁹':
		return '9', true
	case '⁻':
		return '-', true
	case '⁺':
		return '+', true
	}
	return 0, false
}

type gfmSortRowKey struct {
	row     []string
	origIdx int
	empty   bool
	isNum   bool
	numVal  float64
	text    string
}

func sortGFMTableRowsInPlace(rows [][]string, col int, ascending bool) {
	n := len(rows)
	if n <= 1 {
		return
	}
	keys := make([]gfmSortRowKey, n)
	nonEmpty := 0
	numCount := 0
	for i, row := range rows {
		cell := ""
		if col < len(row) {
			cell = row[col]
		}
		empty := IsEmptyScientificCell(cell)
		var val float64
		isNum := false
		if !empty {
			nonEmpty++
			if v, ok := ParseScientificSortValue(cell); ok {
				val = v
				isNum = true
				numCount++
			}
		}
		keys[i] = gfmSortRowKey{
			row:     row,
			origIdx: i,
			empty:   empty,
			isNum:   isNum,
			numVal:  val,
			text:    strings.TrimSpace(cell),
		}
	}

	numericMode := nonEmpty > 0 && numCount*10 >= nonEmpty*7

	slices.SortStableFunc(keys, func(a, b gfmSortRowKey) int {
		// Empty / N/A / — sentinels ALWAYS sort to the bottom regardless of direction.
		if a.empty != b.empty {
			if a.empty {
				return 1
			}
			return -1
		}
		if a.empty && b.empty {
			return 0
		}

		var cmp int
		if numericMode {
			if a.isNum != b.isNum {
				if a.isNum {
					return -1 // numeric values always precede non-numeric text
				}
				return 1
			}
			if a.isNum && b.isNum {
				switch {
				case a.numVal < b.numVal:
					cmp = -1
				case a.numVal > b.numVal:
					cmp = 1
				default:
					if a.text == b.text {
						cmp = 0
					} else {
						cmp = compareNaturalStrings(a.text, b.text)
					}
				}
			} else if a.text == b.text {
				cmp = 0
			} else {
				cmp = compareNaturalStrings(a.text, b.text)
			}
		} else if a.text == b.text {
			cmp = 0
		} else {
			cmp = compareNaturalStrings(a.text, b.text)
		}

		if !ascending {
			return -cmp
		}
		return cmp
	})

	for i, k := range keys {
		rows[i] = k.row
	}
}

// compareNaturalStrings compares a and b case-insensitively with natural integer
// run ordering (e.g. "Q2-ExoGel" < "Q10-Ctrl").
func compareNaturalStrings(a, b string) int {
	ia, ib := 0, 0
	la, lb := len(a), len(b)
	for ia < la && ib < lb {
		if isASCIIDigit(a[ia]) && isASCIIDigit(b[ib]) {
			ja := ia
			for ja < la && isASCIIDigit(a[ja]) {
				ja++
			}
			jb := ib
			for jb < lb && isASCIIDigit(b[jb]) {
				jb++
			}
			na := strings.TrimLeft(a[ia:ja], "0")
			nb := strings.TrimLeft(b[ib:jb], "0")
			if len(na) != len(nb) {
				if len(na) < len(nb) {
					return -1
				}
				return 1
			}
			if na != nb {
				if na < nb {
					return -1
				}
				return 1
			}
			ia, ib = ja, jb
			continue
		}
		ra, sa := utf8.DecodeRuneInString(a[ia:])
		rb, sb := utf8.DecodeRuneInString(b[ib:])
		laR := unicode.ToLower(ra)
		lbR := unicode.ToLower(rb)
		if laR != lbR {
			if laR < lbR {
				return -1
			}
			return 1
		}
		ia += sa
		ib += sb
	}
	if ia < la {
		return 1
	}
	if ib < lb {
		return -1
	}
	return 0
}

// -----------------------------------------------------------------------------
// Excel / GraphPad Prism Bidirectional TSV Interop
// -----------------------------------------------------------------------------

// ParseClipboardTSV parses tab-separated clipboard text from Excel, GraphPad Prism,
// Origin, or another AsterLab table into a rectangular 2D slice of cells.
// Handles RFC 4180-style quoted multiline cells (converting internal newlines to `<br>`)
// and pads irregular rows to the maximum column count.
func ParseClipboardTSV(raw string) (rows [][]string, ok bool) {
	if raw == "" {
		return nil, false
	}
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	// Trim trailing single/multiple blank newlines that Excel appends on copy.
	norm = strings.TrimRight(norm, "\n")
	if norm == "" {
		return nil, false
	}
	hasTab := strings.ContainsRune(norm, '\t')
	hasNL := strings.ContainsRune(norm, '\n')
	if !hasTab && !hasNL {
		return nil, false
	}

	var curRow []string
	var cell strings.Builder
	inQuotes := false
	fieldStart := true
	n := len(norm)

	flushCell := func() {
		s := cell.String()
		s = strings.ReplaceAll(s, "\n", "<br>")
		curRow = append(curRow, strings.TrimSpace(s))
		cell.Reset()
		fieldStart = true
	}
	flushRow := func() {
		flushCell()
		rows = append(rows, curRow)
		curRow = nil
	}

	for i := 0; i < n; i++ {
		ch := norm[i]
		if inQuotes {
			if ch == '"' {
				if i+1 < n && norm[i+1] == '"' {
					cell.WriteByte('"')
					i++
				} else {
					inQuotes = false
				}
			} else {
				cell.WriteByte(ch)
			}
			continue
		}
		if fieldStart && ch == '"' {
			inQuotes = true
			fieldStart = false
			continue
		}
		if ch == '\t' {
			flushCell()
			continue
		}
		if ch == '\n' {
			flushRow()
			continue
		}
		fieldStart = false
		cell.WriteByte(ch)
	}
	flushRow()

	if len(rows) == 0 {
		return nil, false
	}
	maxCols := 0
	for _, r := range rows {
		if len(r) > maxCols {
			maxCols = len(r)
		}
	}
	if maxCols == 0 {
		return nil, false
	}
	if len(rows) == 1 && maxCols == 1 {
		return nil, false
	}
	for i := range rows {
		if len(rows[i]) < maxCols {
			padded := make([]string, maxCols)
			copy(padded, rows[i])
			rows[i] = padded
		}
	}
	return rows, true
}

// ShouldAutoCreateTableFromTSV reports whether raw clipboard text pasted into document
// prose should automatically convert into a GFM table: at least 2 rows and every row
// has an identical tab count >= 1 (per FS-2026-002 §3.2).
func ShouldAutoCreateTableFromTSV(raw string) ([][]string, bool) {
	if !strings.ContainsRune(raw, '\t') {
		return nil, false
	}
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	norm = strings.TrimRight(norm, "\n")
	lines := strings.Split(norm, "\n")
	if len(lines) < 2 {
		return nil, false
	}
	expectedTabs := -1
	for _, ln := range lines {
		tc := strings.Count(ln, "\t")
		if tc < 1 {
			return nil, false
		}
		if expectedTabs < 0 {
			expectedTabs = tc
		} else if tc != expectedTabs {
			return nil, false
		}
	}
	rows, ok := ParseClipboardTSV(norm)
	if !ok || len(rows) < 2 || len(rows[0]) < 2 {
		return nil, false
	}
	return rows, true
}

// BuildGFMTableFromTSV constructs a normalized *gfmTableBlock from rectangular TSV rows
// (row 0 becomes Headers, remaining rows become body Rows).
func BuildGFMTableFromTSV(rows [][]string) *gfmTableBlock {
	if len(rows) == 0 || len(rows[0]) == 0 {
		return nil
	}
	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	headers := make([]string, cols)
	copy(headers, rows[0])
	aligns := make([]gfmTableAlign, cols)
	for i := range aligns {
		aligns[i] = gfmAlignLeft
	}
	body := make([][]string, 0, max(0, len(rows)-1))
	for i := 1; i < len(rows); i++ {
		nr := make([]string, cols)
		copy(nr, rows[i])
		body = append(body, nr)
	}
	tbl := &gfmTableBlock{
		Headers: headers,
		Aligns:  aligns,
		Rows:    body,
	}
	tbl.Raw = SerializeGFMTable(tbl)
	return tbl
}

// FormatGFMTableAsTSV serializes tbl to lossless tab-separated values for Excel / Prism.
// Empty cells remain empty (never converted to "—"), tabs/newlines inside cells are
// sanitized, and `<br>` tags are flattened cleanly.
func FormatGFMTableAsTSV(tbl *gfmTableBlock) string {
	if tbl == nil || len(tbl.Headers) == 0 {
		return ""
	}
	clean := func(raw string) string {
		s := strings.TrimSpace(raw)
		if s == "" {
			return ""
		}
		s = formatGFMCellText(s)
		s = strings.ReplaceAll(s, "\t", " ")
		s = strings.ReplaceAll(s, "\r\n", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		s = strings.ReplaceAll(s, "\r", " ")
		return strings.TrimSpace(s)
	}
	cols := len(tbl.Headers)
	lines := make([]string, 0, 1+len(tbl.Rows))
	hdrs := make([]string, cols)
	for c := 0; c < cols; c++ {
		hdrs[c] = clean(tbl.Headers[c])
	}
	lines = append(lines, strings.Join(hdrs, "\t"))
	for _, row := range tbl.Rows {
		cells := make([]string, cols)
		for c := 0; c < cols && c < len(row); c++ {
			cells[c] = clean(row[c])
		}
		lines = append(lines, strings.Join(cells, "\t"))
	}
	return strings.Join(lines, "\n")
}

// -----------------------------------------------------------------------------
// Document Source Writeback & BOF / EOF / <step> Nesting Guards
// -----------------------------------------------------------------------------

// ApplyGFMTableWriteback atomically splices SerializeGFMTable(tbl) into
// docSource[byteStart:byteEnd], preserving surrounding newlines and strictly
// preventing any trailing `</step>` closing tag from being swallowed or merged.
func ApplyGFMTableWriteback(docSource string, byteStart, byteEnd int, tbl *gfmTableBlock) (nextSource string, newStart, newEnd int, lineDelta int, err error) {
	if tbl == nil || len(tbl.Headers) == 0 {
		return docSource, byteStart, byteEnd, 0, errors.New("empty table cannot be written back")
	}
	if byteStart < 0 || byteEnd < byteStart || byteEnd > len(docSource) {
		return docSource, byteStart, byteEnd, 0, fmt.Errorf("invalid table byte span [%d, %d) for source len %d", byteStart, byteEnd, len(docSource))
	}

	serialized := SerializeGFMTable(tbl)
	oldSlice := docSource[byteStart:byteEnd]
	oldLines := strings.Count(oldSlice, "\n")
	newLines := strings.Count(serialized, "\n")

	prefix := docSource[:byteStart]
	suffix := docSource[byteEnd:]

	// Guard against merging with an immediately following </step> or prose line if
	// byteEnd landed right before non-newline text.
	sepAfter := ""
	if len(suffix) > 0 && suffix[0] != '\n' && suffix[0] != '\r' {
		sepAfter = "\n"
		newLines++
	}

	nextSource = prefix + serialized + sepAfter + suffix
	newStart = byteStart
	newEnd = byteStart + len(serialized)
	lineDelta = newLines - oldLines
	return nextSource, newStart, newEnd, lineDelta, nil
}

// ExitGFMTableAbove computes the target caret offset when pressing ArrowUp from the
// header row of a table starting at byteStart.
// If the table begins at BOF (byteStart == 0), a blank line is prepended so the user
// is never trapped at line 0.
func ExitGFMTableAbove(docSource string, byteStart int) (nextSource string, caretOffset int, prependedLine bool) {
	if byteStart <= 0 {
		return "\n" + docSource, 0, true
	}
	if byteStart > len(docSource) {
		byteStart = len(docSource)
	}
	// Find the newline right before the table line, then jump to the end of the preceding line.
	prevNL := byteStart - 1
	if prevNL >= 0 && docSource[prevNL] == '\n' {
		if prevNL > 0 && docSource[prevNL-1] == '\r' {
			return docSource, prevNL - 1, false
		}
		return docSource, prevNL, false
	}
	if idx := strings.LastIndexByte(docSource[:byteStart], '\n'); idx >= 0 {
		return docSource, idx, false
	}
	return "\n" + docSource, 0, true
}

// ExitGFMTableBelow computes the target caret offset when pressing Ctrl/Cmd+Enter or
// ArrowDown from the last row of a table ending at byteEnd.
//   - At EOF (no trailing line): appends "\n" and lands caret on the new line.
//   - Immediately before `</step>`: inserts an empty line BEFORE `</step>` so the
//     closing tag is never swallowed or corrupted, landing the caret cleanly inside `<step>`.
func ExitGFMTableBelow(docSource string, byteEnd int) (nextSource string, caretOffset int, appendedLine bool) {
	if byteEnd < 0 {
		byteEnd = 0
	}
	if byteEnd > len(docSource) {
		byteEnd = len(docSource)
	}
	rest := docSource[byteEnd:]
	if rest == "" {
		return docSource + "\n", len(docSource) + 1, true
	}
	if rest == "\n" || rest == "\r\n" {
		return docSource, len(docSource), false
	}

	// Skip the single line break terminating the table's last line.
	afterNL := byteEnd
	if strings.HasPrefix(rest, "\r\n") {
		afterNL = byteEnd + 2
	} else if strings.HasPrefix(rest, "\n") {
		afterNL = byteEnd + 1
	} else {
		// No newline after table at all: insert one.
		return docSource[:byteEnd] + "\n" + docSource[byteEnd:], byteEnd + 1, true
	}

	// Check if the next line is `</step>`: insert a blank line right before `</step>`
	// so typing below the table never collides with or eats the closing step tag.
	nextLineEnd := strings.IndexByte(docSource[afterNL:], '\n')
	var nextLine string
	if nextLineEnd < 0 {
		nextLine = docSource[afterNL:]
	} else {
		nextLine = strings.TrimRight(docSource[afterNL:afterNL+nextLineEnd], "\r")
	}
	if reStepTagCloseLine.MatchString(nextLine) {
		return docSource[:afterNL] + "\n" + docSource[afterNL:], afterNL, true
	}

	return docSource, afterNL, false
}

// IsGFMTableInsideStep reports whether byte span [byteStart, byteEnd) is nested inside
// an explicit `<step ...>...</step>` block in docSource (ignoring fenced code blocks).
func IsGFMTableInsideStep(docSource string, byteStart, byteEnd int) bool {
	if byteStart < 0 || byteEnd > len(docSource) || byteStart >= byteEnd {
		return false
	}
	lines := strings.SplitAfter(docSource, "\n")
	off := 0
	inFence := false
	fenceTicks := 0
	stepDepth := 0
	for _, rl := range lines {
		lineStart := off
		off += len(rl)
		trimmed := strings.TrimSpace(strings.TrimRight(rl, "\r\n"))

		if !inFence {
			if tk := countLeadingBackticks(trimmed); tk >= 3 {
				inFence = true
				fenceTicks = tk
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inFence = false
				fenceTicks = 0
			}
			continue
		}

		if lineStart >= byteStart {
			return stepDepth > 0
		}
		if reStepTagSingleLn.MatchString(trimmed) {
			continue
		}
		if reStepTagOpenLine.MatchString(trimmed) {
			stepDepth++
		} else if reStepTagCloseLine.MatchString(trimmed) && stepDepth > 0 {
			stepDepth--
		}
	}
	return false
}

// ScanGFMTables detects all GFM pipe tables in text (outside fenced code blocks),
// supporting multi-column, single-column (`| H |` + `| :--- |`), empty-body, and
// ragged tables while keeping exact byte and line spans and respecting `<step>` boundaries.
func ScanGFMTables(text string) []inlineGFMTableSpan {
	if !strings.Contains(text, "|") || !strings.Contains(text, "-") {
		return nil
	}
	lines := strings.SplitAfter(text, "\n")
	starts := make([]int, len(lines))
	ends := make([]int, len(lines))
	off := 0
	for i, rl := range lines {
		starts[i] = off
		off += len(rl)
		ends[i] = off
	}

	var out []inlineGFMTableSpan
	inFence := false
	fenceTicks := 0

	for i := 0; i < len(lines); {
		lineText := strings.TrimRight(lines[i], "\r\n")
		trimmed := strings.TrimSpace(lineText)

		if !inFence {
			if tk := countLeadingBackticks(trimmed); tk >= 3 {
				inFence = true
				fenceTicks = tk
				i++
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inFence = false
				fenceTicks = 0
			}
			i++
			continue
		}

		if i+1 < len(lines) {
			headers, okH := parseGFMPipeRowFlex(lineText)
			nextText := strings.TrimRight(lines[i+1], "\r\n")
			aligns, okD := parseGFMDelimiterRowFlex(nextText)
			if okH && okD && len(headers) == len(aligns) {
				colCount := len(headers)
				parsedRows := make([][]string, 0, 4)
				j := i + 2
				for j < len(lines) {
					rLine := strings.TrimRight(lines[j], "\r\n")
					rTrim := strings.TrimSpace(rLine)
					if rTrim == "" ||
						countLeadingBackticks(rTrim) >= 3 ||
						rePlainHeadingLine.MatchString(rLine) ||
						reThematicBreakLine.MatchString(rLine) ||
						reStepTagOpenLine.MatchString(rLine) ||
						reStepTagCloseLine.MatchString(rLine) ||
						reStepTagSingleLn.MatchString(rLine) {
						break
					}
					cells, okR := parseGFMPipeRowFlex(rLine)
					if !okR {
						break
					}
					if len(cells) > colCount {
						colCount = len(cells)
					}
					parsedRows = append(parsedRows, cells)
					j++
				}

				normHeaders := make([]string, colCount)
				copy(normHeaders, headers)
				normAligns := make([]gfmTableAlign, colCount)
				copy(normAligns, aligns)
				normRows := make([][]string, len(parsedRows))
				for rIdx, r := range parsedRows {
					nr := make([]string, colCount)
					copy(nr, r)
					normRows[rIdx] = nr
				}

				tblStart := starts[i]
				rawEnd := ends[j-1]
				lineEnd := rawEnd
				if lineEnd > tblStart && text[lineEnd-1] == '\n' {
					lineEnd--
					if lineEnd > tblStart && text[lineEnd-1] == '\r' {
						lineEnd--
					}
				}
				rawSlice := text[tblStart:lineEnd]
				out = append(out, inlineGFMTableSpan{
					OpenLine:      i,
					CloseLine:     j - 1,
					OpenLineStart: tblStart,
					CloseLineEnd:  lineEnd,
					CloseRawEnd:   rawEnd,
					RawText:       rawSlice,
					Table: &gfmTableBlock{
						Start:   tblStart,
						End:     lineEnd,
						Raw:     rawSlice,
						Headers: normHeaders,
						Aligns:  normAligns,
						Rows:    normRows,
					},
				})
				i = j
				continue
			}
		}
		i++
	}
	return out
}

