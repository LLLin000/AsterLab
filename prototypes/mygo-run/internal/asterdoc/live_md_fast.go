package asterdoc

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
)

// containsStepTagCIFast checks case-insensitively for `<step` or `</step` using
// SIMD-accelerated strings.IndexByte with zero heap allocations.
func containsStepTagCIFast(s string) bool {
	n := len(s)
	for i := 0; i < n; {
		off := strings.IndexByte(s[i:], '<')
		if off < 0 {
			return false
		}
		p := i + off
		rem := n - p
		if rem >= 5 {
			if eqASCIICase(s[p+1], 's') && eqASCIICase(s[p+2], 't') && eqASCIICase(s[p+3], 'e') && eqASCIICase(s[p+4], 'p') {
				if rem == 5 || s[p+5] == '>' || s[p+5] == ' ' || s[p+5] == '\t' {
					return true
				}
			}
			if rem >= 6 && s[p+1] == '/' &&
				eqASCIICase(s[p+2], 's') && eqASCIICase(s[p+3], 't') && eqASCIICase(s[p+4], 'e') && eqASCIICase(s[p+5], 'p') {
				return true
			}
		}
		i = p + 1
	}
	return false
}

func eqASCIICase(b, lower byte) bool {
	if b == lower {
		return true
	}
	return b >= 'A' && b <= 'Z' && (b|0x20) == lower
}

func eqASCIIPrefixCI(s, lowerPrefix string) bool {
	if len(s) < len(lowerPrefix) {
		return false
	}
	for i := 0; i < len(lowerPrefix); i++ {
		if !eqASCIICase(s[i], lowerPrefix[i]) {
			return false
		}
	}
	return true
}

// isStepOpenLineFast matches `^\s*<step(?:\s+[^>]*)?>\s*$` with zero allocations.
func isStepOpenLineFast(trimmed string) bool {
	n := len(trimmed)
	if n < 6 || trimmed[0] != '<' || trimmed[n-1] != '>' {
		return false
	}
	if !eqASCIIPrefixCI(trimmed, "<step") {
		return false
	}
	if n == 6 {
		return trimmed[5] == '>'
	}
	if trimmed[5] != ' ' && trimmed[5] != '\t' {
		return false
	}
	// Ensure no extra '>' inside attributes.
	return strings.IndexByte(trimmed[6:n-1], '>') < 0
}

// isStepCloseLineFast matches `^\s*</step>\s*$` with zero allocations.
func isStepCloseLineFast(trimmed string) bool {
	return len(trimmed) == 7 && eqASCIIPrefixCI(trimmed, "</step>")
}

// matchHeadingFast matches `^(#{1,6})([ \t]+)` with zero regex overhead (FS-2026-006 Item #1).
func matchHeadingFast(line string) (level, prefixEnd int, ok bool) {
	n := len(line)
	if n < 2 || line[0] != '#' {
		return 0, 0, false
	}
	i := 0
	for i < n && i < 7 && line[i] == '#' {
		i++
	}
	if i == 0 || i > 6 || i >= n {
		return 0, 0, false
	}
	if line[i] != ' ' && line[i] != '\t' {
		return 0, 0, false
	}
	j := i + 1
	for j < n && (line[j] == ' ' || line[j] == '\t') {
		j++
	}
	return i, j, true
}

// matchTaskLiveFast matches `^([ \t]*)([-*+][ \t]+)\[([ xX])\]([ \t]?)` with zero regex overhead.
// Tolerates empty `- [ ]` at EOL and tight CJK `- [ ]细胞...` so task items never degrade into `• [ ]`.
func matchTaskLiveFast(line string) (indentEnd, boxStart, boxEnd int, checked byte, ok bool) {
	n := len(line)
	i := 0
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	indentEnd = i
	if i+4 >= n {
		return 0, 0, 0, 0, false
	}
	b := line[i]
	if b != '-' && b != '*' && b != '+' {
		return 0, 0, 0, 0, false
	}
	i++
	if i >= n || (line[i] != ' ' && line[i] != '\t') {
		return 0, 0, 0, 0, false
	}
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i+2 >= n || line[i] != '[' || line[i+2] != ']' {
		return 0, 0, 0, 0, false
	}
	ch := line[i+1]
	if ch != ' ' && ch != 'x' && ch != 'X' {
		return 0, 0, 0, 0, false
	}
	end := i + 3
	if end < n && (line[end] == ' ' || line[end] == '\t') {
		end++
	}
	return indentEnd, 0, end, ch, true
}

// matchBulletFast matches `^([ \t]*)([-*+])([ \t]+)` with zero regex overhead.
func matchBulletFast(line string) (indentEnd, markerPos, prefixEnd int, ok bool) {
	n := len(line)
	i := 0
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	indentEnd = i
	if i+1 >= n {
		return 0, 0, 0, false
	}
	b := line[i]
	if b != '-' && b != '*' && b != '+' {
		return 0, 0, 0, false
	}
	markerPos = i
	i++
	if i >= n || (line[i] != ' ' && line[i] != '\t') {
		return 0, 0, 0, false
	}
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return indentEnd, markerPos, i, true
}

// matchOrderedListFullFast matches `^([ \t]*)(\d+)\.([ \t]+)` returning indent, digit span, and prefix end.
func matchOrderedListFullFast(line string) (indentEnd, numStart, numEnd, prefixEnd int, ok bool) {
	n := len(line)
	i := 0
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	indentEnd = i
	digStart := i
	for i < n && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == digStart || i+1 >= n || line[i] != '.' {
		return 0, 0, 0, 0, false
	}
	digEnd := i
	i++
	if line[i] != ' ' && line[i] != '\t' {
		return 0, 0, 0, 0, false
	}
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return indentEnd, digStart, digEnd, i, true
}

// matchOrderedListFast matches `^[ \t]*(\d+\.[ \t]+)` with zero regex overhead.
func matchOrderedListFast(line string) (prefixEnd int, ok bool) {
	_, _, _, end, ok := matchOrderedListFullFast(line)
	return end, ok
}

// matchNestedBlockquoteFast matches 1–3 levels of blockquote prefixes (`> `, `>> `, `> > `) with zero regex overhead.
func matchNestedBlockquoteFast(line string) (depth, prefixEnd int, ok bool) {
	n := len(line)
	i := 0
	for depth < 3 {
		j := i
		for j < n && (line[j] == ' ' || line[j] == '\t') {
			j++
		}
		if j >= n || line[j] != '>' {
			break
		}
		depth++
		j++
		if j < n && (line[j] == ' ' || line[j] == '\t') {
			j++
		}
		i = j
	}
	if depth == 0 {
		return 0, 0, false
	}
	return depth, i, true
}

// matchBlockquoteFast matches `^[ \t]*>[ \t]?` with zero regex overhead.
func matchBlockquoteFast(line string) (prefixEnd int, ok bool) {
	_, end, ok := matchNestedBlockquoteFast(line)
	return end, ok
}

// matchThematicBreakFast matches `^[ \t]*([-*_])(?:[ \t]*\1){2,}[ \t]*$` with zero regex overhead.
func matchThematicBreakFast(line string) bool {
	n := len(line)
	i := 0
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= n {
		return false
	}
	ch := line[i]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for ; i < n; i++ {
		b := line[i]
		if b == ch {
			count++
		} else if b != ' ' && b != '\t' {
			return false
		}
	}
	return count >= 3
}

// scanAtomicNumberTokensFast finds `\d+(?:[.,]\d+)+` byte ranges in line with zero regex overhead.
func scanAtomicNumberTokensFast(line string, dst [][2]int) [][2]int {
	dst = dst[:0]
	n := len(line)
	for i := 0; i < n; {
		if line[i] < '0' || line[i] > '9' {
			i++
			continue
		}
		start := i
		for i < n && line[i] >= '0' && line[i] <= '9' {
			i++
		}
		hasSep := false
		for i+1 < n && (line[i] == '.' || line[i] == ',') && line[i+1] >= '0' && line[i+1] <= '9' {
			hasSep = true
			i++
			for i < n && line[i] >= '0' && line[i] <= '9' {
				i++
			}
		}
		if hasSep {
			dst = append(dst, [2]int{start, i})
		}
	}
	return dst
}

// lineHasBlockStateTrigger reports whether a line can open/close a multi-line structural
// block (code fence, <step> tag, callout/blockquote, footnote definition, display math,
// multi-line comment, or aster comment).
func lineHasBlockStateTrigger(line string) bool {
	if line == "" {
		return false
	}
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false // uniform blank-line height (FS-2026-006)
	}
	b0 := trimmed[0]
	if b0 == '`' || b0 == '>' || b0 == '<' || b0 == '$' || b0 == '-' || b0 == '*' || b0 == '_' || b0 == '#' {
		// Check specific structural triggers
		if b0 == '`' && len(trimmed) >= 3 && trimmed[1] == '`' && trimmed[2] == '`' {
			return true
		}
		if b0 == '>' {
			return true
		}
		if b0 == '$' && strings.HasPrefix(trimmed, "$$") {
			return true
		}
		if b0 == '#' && strings.Contains(trimmed, "#@") {
			return true
		}
		if b0 == '<' && (containsStepTagCIFast(trimmed) || strings.HasPrefix(trimmed, "<!--")) {
			return true
		}
		if matchThematicBreakFast(line) {
			return true
		}
	}
	if strings.HasPrefix(line, "[^") || strings.Contains(line, "{@") || strings.Contains(line, "<!--") || strings.Contains(line, "%%") || containsStepTagCIFast(line) {
		return true
	}
	return false
}

// hasInlineTokenDelimFast reports whether s contains any character that can start or end
// an inline Markdown / scientific Live Preview token (`**`, `*`, `__`, `_`, `~~`, `==`, `` ` ``,
// `[[`, `[@`, `[^`, `$`, `^`, `{{@`, `{@`, `[label](uri)`, `%%`, `\`, `#tag`, `<sup>`/`<sub>`/`<kbd>`).
func hasInlineTokenDelimFast(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '*', '_', '~', '=', '`', '[', ']', '$', '@', '^', '{', '}', '%', '\\', '#', '<', '>':
			return true
		}
	}
	return false
}

// activeLineDecorFingerprint encodes every decoration attribute that can change on an
// active (caret-focused, non-selected) line: heading level (H1-H6), task checkbox,
// unordered list bullet, ordered list number, caret-in-prefix state, and inline token presence.
func activeLineDecorFingerprint(line string, caretCol int) (sig uint64, canSkip bool) {
	if lineHasBlockStateTrigger(line) {
		return 0, false
	}
	var h uint64 = 1
	bodyStart := 0
	// 1. Heading level (`# ` .. `###### `)
	if lvl, prefixEnd, ok := matchHeadingFast(line); ok {
		if strings.Contains(line, "<!--") {
			return 0, false
		}
		h = h*31 + uint64(lvl)
		bodyStart = prefixEnd
	}
	// 2. Task checkbox `- [ ] ` / `- [x] `, unordered bullet `- ` / `* ` / `+ `, or ordered list `1. `
	if indEnd, _, boxEnd, ch, ok := matchTaskLiveFast(line); ok {
		inBox := caretCol >= 0 && caretCol < boxEnd
		h = h*31 + 100 + uint64(indEnd)*7 + uint64(ch)*3
		if inBox {
			h = h*31 + 1
		}
		bodyStart = boxEnd
	} else if indEnd, markerPos, bPrefixEnd, okBul := matchBulletFast(line); okBul {
		inPrefix := caretCol >= 0 && caretCol < bPrefixEnd
		h = h*31 + 200 + uint64(indEnd)*7 + uint64(line[markerPos])*3 + uint64(bPrefixEnd)*5
		if inPrefix {
			h = h*31 + 1
		}
		bodyStart = bPrefixEnd
	} else if indEnd, numS, numE, ordEnd, okOrd := matchOrderedListFullFast(line); okOrd {
		inPrefix := caretCol >= 0 && caretCol < ordEnd
		h = h*31 + 300 + uint64(indEnd)*7 + uint64(ordEnd)*5
		for k := numS; k < numE; k++ {
			h = h*31 + uint64(line[k])
		}
		if inPrefix {
			h = h*31 + 1
		}
		bodyStart = ordEnd
	}
	// 3. Under 3A token-level Live Preview, if the active line body contains inline token
	//    delimiters (`**bold**`, `` `code` ``, `[[link]]`, `$math$`, `#tag`, `==hi==`, etc.),
	//    horizontal caret movement or typing can fold/unfold an individual token on this line.
	if hasInlineTokenDelimFast(line[bodyStart:]) {
		return 0, false
	}
	// 4. Plain prose, plain headings, and plain list/task text after prefix ALL qualify for O(1) skip!
	return h, true
}

// isPlainCursorLineFast reports whether a non-structural prose line contains zero
// inline live-preview syntax tokens (so moving the caret onto or off this line
// cannot fold or unfold any LineStyle, Replacement, Diagnostic, or Inlay).
func isPlainCursorLineFast(line string) bool {
	if line == "" {
		return false
	}
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false
	}
	b0 := trimmed[0]
	if b0 == '#' || b0 == '>' || b0 == '-' || b0 == '*' || b0 == '+' || b0 == '_' || b0 == '`' || b0 == '$' || b0 == '<' || b0 == '[' || b0 == '%' {
		return false
	}
	if b0 >= '0' && b0 <= '9' {
		if _, ok := matchOrderedListFast(line); ok {
			return false
		}
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch c {
		case '*', '_', '`', '~', '$', '[', ']', '<', '>', '\\', '=', '^', '{', '}', '!', '@', '|', '%', '#':
			return false
		case '.', ',':
			if i > 0 && i+1 < len(line) && line[i-1] >= '0' && line[i-1] <= '9' && line[i+1] >= '0' && line[i+1] <= '9' {
				return false
			}
		}
	}
	return true
}

// sliceByteDiffWindow finds the minimal changed byte window [start, oldEnd) in prev and
// [start, newEnd) in next using fast common-prefix / common-suffix trimming.
func sliceByteDiffWindow(prev, next string) (prevDiff, nextDiff string) {
	pn, nn := len(prev), len(next)
	minN := pn
	if nn < minN {
		minN = nn
	}
	prefix := 0
	for prefix < minN && prev[prefix] == next[prefix] {
		prefix++
	}
	pEnd, nEnd := pn, nn
	for pEnd > prefix && nEnd > prefix && prev[pEnd-1] == next[nEnd-1] {
		pEnd--
		nEnd--
	}
	// Expand 12 bytes on each side so multi-byte tokens like ``` / ![[ / [^ / <!-- aster: / #@ are never split.
	ctxStart := prefix - 12
	if ctxStart < 0 {
		ctxStart = 0
	}
	pCtxEnd := pEnd + 12
	if pCtxEnd > pn {
		pCtxEnd = pn
	}
	nCtxEnd := nEnd + 12
	if nCtxEnd > nn {
		nCtxEnd = nn
	}
	return prev[ctxStart:pCtxEnd], next[ctxStart:nCtxEnd]
}

// hasQuickFullSyncMarker checks whether a small diff window contains any structural
// delimiter that might require liveProseEditNeedsFullSync.
func hasQuickFullSyncMarker(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '`', '[', '<', '#', '-':
			return true
		}
	}
	return false
}

// extractLineWindowSlice returns the byte slice covering lines [firstLine..lastLine]
// (clamped to text bounds) together with the starting line index and byte offset.
func extractLineWindowSlice(text string, firstLine, lastLine int) (slice string, startLine, startByte int) {
	if text == "" || lastLine < 0 {
		return "", 0, 0
	}
	if firstLine < 0 {
		firstLine = 0
	}
	ln := 0
	pos := 0
	n := len(text)
	startByte = -1
	endByte := n
	if firstLine == 0 {
		startByte = 0
	}
	for pos < n {
		nl := strings.IndexByte(text[pos:], '\n')
		var next int
		if nl < 0 {
			next = n
		} else {
			next = pos + nl + 1
		}
		if ln == firstLine && startByte < 0 {
			startByte = pos
		}
		if ln == lastLine {
			endByte = next
			break
		}
		ln++
		pos = next
	}
	if startByte < 0 {
		return "", 0, 0
	}
	if endByte < startByte {
		endByte = startByte
	}
	return text[startByte:endByte], firstLine, startByte
}

// hashLineStylesSig computes a fast 64-bit layout signature for editor.LineStyle slices.
func hashLineStylesSig(styles []editor.LineStyle) uint64 {
	var h uint64 = 14695981039346656037
	h = mixHash64(h, uint64(len(styles)))
	for _, s := range styles {
		h = mixHash64(h, uint64(s.Line)*1315423911^uint64(math.Float32bits(s.Font.Size))^uint64(s.Font.Weight)<<17^uint64(math.Float32bits(s.LineHeight))<<33)
	}
	return h
}

// hashReplsLayoutSig computes a fast 64-bit signature for editor.Replacement slices.
// Includes Start/End/Width/Text/Label/Color/Interactive/hasContent so unchanged sets
// skip st.SetReplacements and avoid dropping/rebuilding elemBox children.
func hashReplsLayoutSig(repls []editor.Replacement) uint64 {
	var h uint64 = 14695981039346656037
	h = mixHash64(h, uint64(len(repls)))
	for _, r := range repls {
		var flags uint64
		if r.Content != nil {
			flags |= 1
		}
		if r.Interactive {
			flags |= 2
		}
		h = mixHash64(h, uint64(r.Start)<<32|uint64(uint32(r.End)))
		h = mixHash64(h, uint64(math.Float32bits(r.Width))<<8|flags)
		if r.Text != "" {
			h = mixHash64(h, FastSourceHash("", r.Text))
		}
		if r.Label != "" {
			h = mixHash64(h, FastSourceHash("", r.Label))
		}
	}
	return h
}

// hashDiagsSig computes a fast 64-bit signature for editor.Diagnostic slices.
func hashDiagsSig(diags []editor.Diagnostic) uint64 {
	var h uint64 = 14695981039346656037
	h = mixHash64(h, uint64(len(diags)))
	for _, d := range diags {
		h = mixHash64(h, uint64(d.Start)<<32|uint64(uint32(d.End)))
		h = mixHash64(h, uint64(d.Severity)^FastSourceHash("", d.Message))
	}
	return h
}

// hashInlaysSig computes a fast 64-bit signature for editor.Inlay slices.
func hashInlaysSig(inlays []editor.Inlay) uint64 {
	var h uint64 = 14695981039346656037
	h = mixHash64(h, uint64(len(inlays)))
	for _, in := range inlays {
		h = mixHash64(h, uint64(in.Offset)^FastSourceHash("", in.Text))
	}
	return h
}

func hashTextBackgroundsSig(bgs []editor.TextBackground) uint64 {
	var h uint64 = 14695981039346656037
	h = mixHash64(h, uint64(len(bgs)))
	for _, b := range bgs {
		h = mixHash64(h, uint64(b.Start)<<32|uint64(uint32(b.End)))
		h = mixHash64(h, uint64(b.Color.R)|uint64(b.Color.G)<<8|uint64(b.Color.B)<<16|uint64(b.Color.A)<<24)
	}
	return h
}

func hashLineBackgroundsSig(bgs []editor.LineBackground) uint64 {
	var h uint64 = 14695981039346656037
	h = mixHash64(h, uint64(len(bgs)))
	for _, b := range bgs {
		h = mixHash64(h, uint64(b.First)<<32|uint64(uint32(b.Last)))
		h = mixHash64(h, uint64(b.Color.R)|uint64(b.Color.G)<<8|uint64(b.Color.B)<<16|uint64(b.Color.A)<<24)
	}
	return h
}

func hashSemanticTokensSig(toks []editor.SemanticToken) uint64 {
	var h uint64 = 14695981039346656037
	h = mixHash64(h, uint64(len(toks)))
	for _, t := range toks {
		h = mixHash64(h, uint64(t.Start)<<32|uint64(uint32(t.End)))
		h = mixHash64(h, uint64(t.Kind))
	}
	return h
}

// isEscapedAt reports whether byte position pos in s is preceded by an odd number of backslashes.
func isEscapedAt(s string, pos int) bool {
	bs := 0
	for i := pos - 1; i >= 0 && s[i] == '\\'; i-- {
		bs++
	}
	return bs%2 == 1
}

// isCommonMarkPunct reports whether b is in CommonMark's ASCII punctuation set eligible for `\` escape.
func isCommonMarkPunct(b byte) bool {
	switch b {
	case '!', '"', '#', '$', '%', '&', '\'', '(', ')', '*', '+', ',', '-', '.', '/',
		':', ';', '<', '=', '>', '?', '@', '[', '\\', ']', '^', '_', '`', '{', '|', '}', '~':
		return true
	}
	return false
}

// scanBackslashEscapes returns byte offsets of leading `\` characters that escape a CommonMark
// ASCII punctuation character (skipping any excluded byte ranges such as code or math spans).
func scanBackslashEscapes(line string, excluded func(pos int) bool) []int {
	if strings.IndexByte(line, '\\') < 0 {
		return nil
	}
	var out []int
	n := len(line)
	for i := 0; i+1 < n; i++ {
		if line[i] != '\\' {
			continue
		}
		if excluded != nil && excluded(i) {
			continue
		}
		if isCommonMarkPunct(line[i+1]) {
			out = append(out, i)
			i++ // consume escaped char (so `\\` escapes the second `\` without chaining)
		}
	}
	return out
}

type mdEmphasisSpan struct {
	Start    int
	End      int
	DelimLen int // 1 (`*`/`_`), 2 (`**`/`__`), or 3 (`***`/`___`)
	Kind     uint8 // 1=italic, 2=bold, 3=bold+italic
}

func isASCIIWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

// scanEmphasisSpans finds `***bi***`, `___bi___`, `**b**`, `__b__`, `*i*`, and `_i_`
// spans on a single line while honoring backslash escapes and guarding intra-word underscores (`a_b_c`).
func scanEmphasisSpans(line string, excluded func(pos int) bool) []mdEmphasisSpan {
	if strings.IndexByte(line, '*') < 0 && strings.IndexByte(line, '_') < 0 {
		return nil
	}
	var out []mdEmphasisSpan
	used := make([]bool, len(line))
	markUsed := func(s, e int) {
		for k := s; k < e && k < len(used); k++ {
			used[k] = true
		}
	}
	isUsed := func(s, e int) bool {
		for k := s; k < e && k < len(used); k++ {
			if used[k] {
				return true
			}
		}
		return false
	}

	scanDelim := func(ch byte, count int, kind uint8) {
		n := len(line)
		for i := 0; i+count*2 < n; {
			if line[i] != ch || isUsed(i, i+count) || (excluded != nil && excluded(i)) || isEscapedAt(line, i) {
				i++
				continue
			}
			// Exact run length check so `***` isn't partially matched as `**` or `*`.
			runEnd := i
			for runEnd < n && line[runEnd] == ch {
				runEnd++
			}
			if runEnd-i != count {
				i = runEnd
				continue
			}
			if ch == '_' && i > 0 && isASCIIWordByte(line[i-1]) {
				i = runEnd
				continue
			}
			innerStart := i + count
			if innerStart >= n || line[innerStart] == ' ' || line[innerStart] == '\t' {
				i = runEnd
				continue
			}
			// Search matching closing run of exact length `count`.
			found := -1
			for j := innerStart + 1; j+count <= n; j++ {
				if line[j] != ch {
					continue
				}
				if (excluded != nil && excluded(j)) || isEscapedAt(line, j) || isUsed(j, j+count) {
					continue
				}
				cEnd := j
				for cEnd < n && line[cEnd] == ch {
					cEnd++
				}
				if cEnd-j != count {
					j = cEnd - 1
					continue
				}
				if line[j-1] == ' ' || line[j-1] == '\t' {
					j = cEnd - 1
					continue
				}
				if ch == '_' && cEnd < n && isASCIIWordByte(line[cEnd]) {
					j = cEnd - 1
					continue
				}
				found = j
				break
			}
			if found > innerStart {
				end := found + count
				out = append(out, mdEmphasisSpan{Start: i, End: end, DelimLen: count, Kind: kind})
				markUsed(i, end)
				i = end
			} else {
				i = runEnd
			}
		}
	}

	// Longest delimiters first so `***text***` and `___text___` take precedence over `**` and `*`.
	scanDelim('*', 3, 3)
	scanDelim('_', 3, 3)
	scanDelim('*', 2, 2)
	scanDelim('_', 2, 2)
	scanDelim('*', 1, 1)
	scanDelim('_', 1, 1)
	return out
}

// scanInlineHighlights finds `==highlight==` spans on a single line outside excluded spans.
func scanInlineHighlights(line string, excluded func(pos int) bool) [][2]int {
	if !strings.Contains(line, "==") {
		return nil
	}
	var out [][2]int
	n := len(line)
	for i := 0; i+4 < n; {
		idx := strings.Index(line[i:], "==")
		if idx < 0 {
			break
		}
		open := i + idx
		if (excluded != nil && excluded(open)) || isEscapedAt(line, open) {
			i = open + 2
			continue
		}
		if open+2 >= n || line[open+2] == '=' || line[open+2] == ' ' || line[open+2] == '\t' {
			i = open + 2
			continue
		}
		closeIdx := strings.Index(line[open+2:], "==")
		if closeIdx <= 0 {
			i = open + 2
			continue
		}
		closePos := open + 2 + closeIdx
		if (excluded != nil && excluded(closePos)) || isEscapedAt(line, closePos) || line[closePos-1] == ' ' || line[closePos-1] == '\t' {
			i = closePos + 2
			continue
		}
		out = append(out, [2]int{open, closePos + 2})
		i = closePos + 2
	}
	return out
}

// scanInlineObsidianComments finds single-line `%% ... %%` hidden comment spans outside excluded ranges.
func scanInlineObsidianComments(line string, excluded func(pos int) bool) [][2]int {
	if !strings.Contains(line, "%%") {
		return nil
	}
	var out [][2]int
	n := len(line)
	for i := 0; i+3 < n; {
		idx := strings.Index(line[i:], "%%")
		if idx < 0 {
			break
		}
		open := i + idx
		if (excluded != nil && excluded(open)) || isEscapedAt(line, open) {
			i = open + 2
			continue
		}
		closeIdx := strings.Index(line[open+2:], "%%")
		if closeIdx < 0 {
			break
		}
		closePos := open + 2 + closeIdx
		if (excluded != nil && excluded(closePos)) || isEscapedAt(line, closePos) {
			i = closePos + 2
			continue
		}
		out = append(out, [2]int{open, closePos + 2})
		i = closePos + 2
	}
	return out
}

type multiLineCommentSpan struct {
	OpenLine       int
	CloseLine      int
	OpenLineStart  int
	CloseLineEnd   int
	CloseRawEnd    int
}

// scanMultiLineObsidianComments finds multi-line `%%\n...\n%%` blocks outside fenced code blocks.
func scanMultiLineObsidianComments(text string) []multiLineCommentSpan {
	if !strings.Contains(text, "%%") {
		return nil
	}
	var out []multiLineCommentSpan
	n := len(text)
	off := 0
	li := 0
	inFence := false
	fenceTicks := 0
	inComment := false
	openLine := 0
	openLineStart := 0

	for off < n {
		nl := strings.IndexByte(text[off:], '\n')
		var lineEnd, rawEnd int
		if nl < 0 {
			lineEnd = n
			rawEnd = n
		} else {
			lineEnd = off + nl
			rawEnd = lineEnd + 1
		}
		if lineEnd > off && text[lineEnd-1] == '\r' {
			lineEnd--
		}
		trimmed := strings.TrimSpace(text[off:lineEnd])
		if !inComment {
			if !inFence {
				if len(trimmed) >= 3 && trimmed[0] == '`' {
					if tk := countLeadingBackticks(trimmed); tk >= 3 {
						inFence = true
						fenceTicks = tk
						off = rawEnd
						li++
						continue
					}
				}
			} else {
				if len(trimmed) >= 3 && trimmed[0] == '`' && isClosingBacktickFence(trimmed, fenceTicks) {
					inFence = false
					fenceTicks = 0
				}
				off = rawEnd
				li++
				continue
			}
			// Multi-line comment opens on a line starting with `%%` that has no closing `%%` on the same line.
			if strings.HasPrefix(trimmed, "%%") && !strings.Contains(trimmed[2:], "%%") {
				inComment = true
				openLine = li
				openLineStart = off
			}
		} else {
			if strings.Contains(trimmed, "%%") {
				out = append(out, multiLineCommentSpan{
					OpenLine:      openLine,
					CloseLine:     li,
					OpenLineStart: openLineStart,
					CloseLineEnd:  lineEnd,
					CloseRawEnd:   rawEnd,
				})
				inComment = false
			}
		}
		off = rawEnd
		li++
	}
	return out
}

func isHexColorBody(s string) bool {
	if len(s) != 3 && len(s) != 4 && len(s) != 6 && len(s) != 8 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

func isTagBoundaryBefore(line string, hashPos int) bool {
	if hashPos == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(line[:hashPos])
	if unicode.IsSpace(r) {
		return true
	}
	switch r {
	case '(', '[', '{', ',', ';', ':', '，', '。', '、', '；', '：', '（', '【', '「', '『':
		return true
	}
	return false
}

func isTagBodyRune(r rune) bool {
	if r == '_' || r == '-' || r == '/' {
		return true
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// scanInlineTags finds Obsidian-style `#tag` and `#topic/subtag` tokens while strictly
// isolating headings (`# `), hex colors (`#fff`, `#1a2b3c`), pure numbers (`#123`),
// URL anchors (`https://...#sec`), `#@` legacy prefixes, and `\#tag` escapes (FS-2026-006 Item #17).
func scanInlineTags(line string, excluded func(pos int) bool) [][2]int {
	if strings.IndexByte(line, '#') < 0 {
		return nil
	}
	var out [][2]int
	n := len(line)
	for i := 0; i < n; {
		idx := strings.IndexByte(line[i:], '#')
		if idx < 0 {
			break
		}
		pos := i + idx
		if (excluded != nil && excluded(pos)) || isEscapedAt(line, pos) || !isTagBoundaryBefore(line, pos) {
			i = pos + 1
			continue
		}
		if pos+1 >= n {
			break
		}
		nextB := line[pos+1]
		if nextB == '#' || nextB == ' ' || nextB == '\t' || nextB == '@' || nextB == '/' {
			i = pos + 1
			continue
		}
		j := pos + 1
		hasLetter := false
		prevSlash := false
		for j < n {
			r, sz := utf8.DecodeRuneInString(line[j:])
			if r == utf8.RuneError && sz == 1 {
				break
			}
			if !isTagBodyRune(r) {
				break
			}
			if r == '/' {
				if prevSlash {
					break
				}
				prevSlash = true
			} else {
				prevSlash = false
				if unicode.IsLetter(r) {
					hasLetter = true
				}
			}
			j += sz
		}
		// Trim trailing `/` if any.
		for j > pos+1 && line[j-1] == '/' {
			j--
		}
		body := line[pos+1 : j]
		if len(body) > 0 && hasLetter && !isHexColorBody(body) {
			out = append(out, [2]int{pos, j})
		}
		if j > pos+1 {
			i = j
		} else {
			i = pos + 1
		}
	}
	return out
}

// isSafeExternalURL allows only http://, https://, and mailto: URLs (rejecting javascript:/data:).
func isSafeExternalURL(raw string) bool {
	low := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "mailto:")
}

type mdStandardLinkMatch struct {
	Start      int
	End        int
	LabelStart int
	LabelEnd   int
	URLStart   int
	URLEnd     int
}

// scanStandardHTTPLinks finds `[label](url)` standard Markdown links for http/https/mailto URLs.
func scanStandardHTTPLinks(line string, excluded func(pos int) bool) []mdStandardLinkMatch {
	if !strings.Contains(line, "](") {
		return nil
	}
	var out []mdStandardLinkMatch
	n := len(line)
	for i := 0; i < n; {
		lb := strings.IndexByte(line[i:], '[')
		if lb < 0 {
			break
		}
		open := i + lb
		if (excluded != nil && excluded(open)) || isEscapedAt(line, open) {
			i = open + 1
			continue
		}
		// Skip image `![alt](...)`, wikilink `[[...]]`, footnote `[^1]`, and reagent `[@...]`
		if open > 0 && line[open-1] == '!' {
			i = open + 1
			continue
		}
		if open+1 < n && (line[open+1] == '[' || line[open+1] == '^' || line[open+1] == '@') {
			i = open + 1
			continue
		}
		mid := strings.Index(line[open+1:], "](")
		if mid <= 0 {
			i = open + 1
			continue
		}
		lblStart := open + 1
		lblEnd := open + 1 + mid
		if strings.IndexByte(line[lblStart:lblEnd], '[') >= 0 {
			i = open + 1
			continue
		}
		urlStart := lblEnd + 2
		closeParen := strings.IndexByte(line[urlStart:], ')')
		if closeParen <= 0 {
			i = urlStart
			continue
		}
		urlEnd := urlStart + closeParen
		href := strings.TrimSpace(line[urlStart:urlEnd])
		if strings.ContainsAny(href, " \t\r\n") || !isSafeExternalURL(href) {
			i = urlEnd + 1
			continue
		}
		out = append(out, mdStandardLinkMatch{
			Start:      open,
			End:        urlEnd + 1,
			LabelStart: lblStart,
			LabelEnd:   lblEnd,
			URLStart:   urlStart,
			URLEnd:     urlEnd,
		})
		i = urlEnd + 1
	}
	return out
}

type inlineAcademicHTMLMatch struct {
	Start int
	End   int
	Tag   string // "sup" | "sub" | "kbd" | "br"
	Inner string
}

// scanInlineAcademicHTML finds safe paired `<sup>`, `<sub>`, `<kbd>`, and `<br>` / `<br/>` tags
// with ZERO attribute support (blocking any `on*` event handler or `<script>` injection, FS-2026-006 Item #18).
func scanInlineAcademicHTML(line string, excluded func(pos int) bool) []inlineAcademicHTMLMatch {
	if strings.IndexByte(line, '<') < 0 {
		return nil
	}
	var out []inlineAcademicHTMLMatch
	n := len(line)
	for i := 0; i < n; {
		lt := strings.IndexByte(line[i:], '<')
		if lt < 0 {
			break
		}
		pos := i + lt
		if (excluded != nil && excluded(pos)) || isEscapedAt(line, pos) {
			i = pos + 1
			continue
		}
		gtRel := strings.IndexByte(line[pos:], '>')
		if gtRel <= 1 {
			i = pos + 1
			continue
		}
		tagRaw := strings.TrimSpace(line[pos+1 : pos+gtRel])
		tagLow := strings.ToLower(tagRaw)
		if tagLow == "br" || tagLow == "br/" || tagLow == "br /" {
			out = append(out, inlineAcademicHTMLMatch{Start: pos, End: pos + gtRel + 1, Tag: "br"})
			i = pos + gtRel + 1
			continue
		}
		if tagLow == "sup" || tagLow == "sub" || tagLow == "kbd" {
			closeTag := "</" + tagLow + ">"
			rest := line[pos+gtRel+1:]
			closeIdx := strings.Index(strings.ToLower(rest), closeTag)
			if closeIdx > 0 {
				inner := rest[:closeIdx]
				if !strings.ContainsAny(inner, "<>") {
					end := pos + gtRel + 1 + closeIdx + len(closeTag)
					out = append(out, inlineAcademicHTMLMatch{
						Start: pos,
						End:   end,
						Tag:   tagLow,
						Inner: inner,
					})
					i = end
					continue
				}
			}
		}
		i = pos + 1
	}
	return out
}


