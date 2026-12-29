package asterdoc

import (
	"math"
	"strings"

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

// matchHeadingFast matches `^(#{1,4})([ \t]+)` with zero regex overhead.
func matchHeadingFast(line string) (level, prefixEnd int, ok bool) {
	n := len(line)
	if n < 2 || line[0] != '#' {
		return 0, 0, false
	}
	i := 0
	for i < n && i < 5 && line[i] == '#' {
		i++
	}
	if i == 0 || i > 4 || i >= n {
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

// matchOrderedListFast matches `^[ \t]*(\d+\.[ \t]+)` with zero regex overhead.
func matchOrderedListFast(line string) (prefixEnd int, ok bool) {
	n := len(line)
	i := 0
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	digStart := i
	for i < n && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == digStart || i+1 >= n || line[i] != '.' {
		return 0, false
	}
	i++
	if line[i] != ' ' && line[i] != '\t' {
		return 0, false
	}
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i, true
}

// matchBlockquoteFast matches `^[ \t]*>[ \t]?` with zero regex overhead.
func matchBlockquoteFast(line string) (prefixEnd int, ok bool) {
	n := len(line)
	i := 0
	for i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= n || line[i] != '>' {
		return 0, false
	}
	i++
	if i < n && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i, true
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
// block (code fence, <step> tag, callout/blockquote, footnote definition, or aster comment)
// or contains active-line diagnostics/replacements that must invalidate decorations.
func lineHasBlockStateTrigger(line string) bool {
	if line == "" {
		return false
	}
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return true // blank line height rhythm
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
	if strings.HasPrefix(line, "[^") || strings.Contains(line, "{@") || strings.Contains(line, "<!--") || containsStepTagCIFast(line) {
		return true
	}
	return false
}

// hasInlineTokenDelimFast reports whether s contains any character that can start or end
// an inline Markdown / scientific Live Preview token (`**`, `*`, `~~`, `` ` ``, `[[`, `[@`,
// `[^`, `$`, `^`, `{{@`, `{@`, `[label](uri)`). Zero allocations.
func hasInlineTokenDelimFast(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '*', '~', '`', '[', ']', '$', '@', '^', '{', '}':
			return true
		}
	}
	return false
}

// activeLineDecorFingerprint encodes every decoration attribute that can change on an
// active (caret-focused, non-selected) line: heading level, task checkbox prefix + caret-in-box,
// and block-trigger presence. If two consecutive edits on the same active line produce the
// exact same fingerprint (and neither line has block-state triggers or inline syntax tokens),
// zero decorations changed on the active line and MyGo's Buffer.Edit already shifted every
// other line's decorations.
func activeLineDecorFingerprint(line string, caretCol int) (sig uint64, canSkip bool) {
	if lineHasBlockStateTrigger(line) {
		return 0, false
	}
	var h uint64 = 1
	bodyStart := 0
	// 1. Heading level (`# ` .. `#### `)
	if lvl, prefixEnd, ok := matchHeadingFast(line); ok {
		if strings.Contains(line, "<!--") {
			return 0, false
		}
		h = h*31 + uint64(lvl)
		bodyStart = prefixEnd
	}
	// 2. Task checkbox `- [ ] ` / `- [x] ` (depends on checked byte, indent, AND whether caret entered [boxStart, boxEnd))
	if indEnd, _, boxEnd, ch, ok := matchTaskLiveFast(line); ok {
		inBox := caretCol >= 0 && caretCol < boxEnd
		h = h*31 + 100 + uint64(indEnd)*7 + uint64(ch)*3
		if inBox {
			h = h*31 + 1
		}
		bodyStart = boxEnd
	}
	// 3. Under 3A token-level Live Preview, if the active line body contains inline token
	//    delimiters (`**bold**`, `` `code` ``, `[[link]]`, `$math$`, `[^1]`, etc.), horizontal
	//    caret movement or typing can fold/unfold an individual token on this line.
	if hasInlineTokenDelimFast(line[bodyStart:]) {
		return 0, false
	}
	// 4. Plain prose, plain headings, and task text after `- [ ] ` ALL qualify for O(1) skip!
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
	if b0 == '#' || b0 == '>' || b0 == '-' || b0 == '*' || b0 == '+' || b0 == '_' || b0 == '`' || b0 == '$' || b0 == '<' || b0 == '[' {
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
		case '*', '_', '`', '~', '$', '[', ']', '<', '>', '\\', '=', '^', '{', '}', '!', '@', '|':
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

