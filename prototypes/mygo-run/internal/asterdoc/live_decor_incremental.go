package asterdoc

import (
	"sort"
	"strings"

	"asterlab-mygo-prototype/internal/theme"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// shiftReplsAfter shifts byte offsets of all replacements starting at or after minStart
// by delta. Used to keep entry.baseRepls byte-exact across O(1) single-line edits without
// re-scanning the entire document.
func shiftReplsAfter(repls []editor.Replacement, minStart, delta int) {
	if delta == 0 || len(repls) == 0 {
		return
	}
	idx := sort.Search(len(repls), func(i int) bool { return repls[i].Start >= minStart })
	for i := idx; i < len(repls); i++ {
		repls[i].Start += delta
		repls[i].End += delta
	}
}

// spliceLineStyles replaces all LineStyle entries for targetLine in sorted slice base
// with repl (whose Line fields are adjusted to targetLine).
func spliceLineStyles(base []editor.LineStyle, targetLine int, repl []editor.LineStyle) []editor.LineStyle {
	lo := sort.Search(len(base), func(i int) bool { return base[i].Line >= targetLine })
	hi := lo
	for hi < len(base) && base[hi].Line == targetLine {
		hi++
	}
	for i := range repl {
		repl[i].Line = targetLine
	}
	oldLen := hi - lo
	newLen := len(repl)
	if oldLen == newLen {
		copy(base[lo:hi], repl)
		return base
	}
	out := make([]editor.LineStyle, len(base)-oldLen+newLen)
	copy(out, base[:lo])
	copy(out[lo:], repl)
	copy(out[lo+newLen:], base[hi:])
	return out
}

// spliceLineRepls replaces all Replacement entries strictly inside [lineStart, oldLineEnd]
// in sorted slice base, shifts subsequent replacements by delta, and inserts repl (shifted
// by +lineStart).
func spliceLineRepls(base []editor.Replacement, lineStart, oldLineEnd, delta int, repl []editor.Replacement) []editor.Replacement {
	lo := sort.Search(len(base), func(i int) bool { return base[i].Start >= lineStart })
	hi := lo
	for hi < len(base) && base[hi].Start <= oldLineEnd && base[hi].End <= oldLineEnd {
		hi++
	}
	if delta != 0 {
		for i := hi; i < len(base); i++ {
			base[i].Start += delta
			base[i].End += delta
		}
	}
	for i := range repl {
		repl[i].Start += lineStart
		repl[i].End += lineStart
	}
	oldLen := hi - lo
	newLen := len(repl)
	if oldLen == newLen {
		copy(base[lo:hi], repl)
		return base
	}
	out := make([]editor.Replacement, len(base)-oldLen+newLen)
	copy(out, base[:lo])
	copy(out[lo:], repl)
	copy(out[lo+newLen:], base[hi:])
	return out
}

// computeSingleLineDecor computes styles & replacements for a single non-structural line
// in O(lineLen) time (typically < 1 µs) so cursor moves and single-line rich Markdown edits
// on 5,000+ line documents never re-scan off-screen lines.
func computeSingleLineDecor(
	lineText string,
	lineStart int,
	isCaretLine bool,
	curOff int,
	t *ui.Theme,
	tok theme.Tokens,
	doc *Document,
	docOffset int,
	allowCheckToggle bool,
	pantryByKey map[string]PantryMentionItem,
	fnHooks *liveFootnoteHooks,
	calloutHooks *liveCalloutHooks,
	onToggleCheck func(start, end int, checked bool),
	onClickTarget func(objID, sub string),
	onLocatePantry func(code string),
	onOpenVault func(relPath string),
	frameCtx *liveFrameDecorCtx,
) ([]editor.LineStyle, []editor.Replacement, []editor.Diagnostic) {
	actLn := -1
	selS, selE := -1, -1
	foc := false
	if isCaretLine {
		actLn = 0
		foc = true
		relOff := curOff - lineStart
		if relOff < 0 {
			relOff = 0
		}
		if relOff > len(lineText) {
			relOff = len(lineText)
		}
		selS, selE = relOff, relOff
	}
	// Pass nil frameCtx.plainLines copy-free (use a lightweight clone without overwriting full-doc plainLines).
	var subCtx *liveFrameDecorCtx
	if frameCtx != nil {
		c := *frameCtx
		c.plainLines = nil
		c.visFirst = 0
		c.visLast = 0
		subCtx = &c
	}
	styles, repls, diags, _, _, _ := computeLivePreviewDecorationsEx(
		lineText,
		actLn,
		selS,
		selE,
		foc,
		t,
		tok,
		doc,
		docOffset+lineStart,
		allowCheckToggle,
		pantryByKey,
		fnHooks,
		calloutHooks,
		nil,
		onToggleCheck,
		onClickTarget,
		onLocatePantry,
		onOpenVault,
		subCtx,
	)
	return styles, repls, diags
}

// isLineIncrementalEligible reports whether a single line can be patched incrementally
// without touching multi-line structural state (fences, <step>, callouts, footnotes, embeds,
// or `{@` relation diagnostics).
func isLineIncrementalEligible(line string) bool {
	if line == "" {
		return false
	}
	if lineHasBlockStateTrigger(line) {
		return false
	}
	tr := strings.TrimSpace(line)
	if len(tr) >= 5 && tr[0] == '!' && tr[1] == '[' {
		return false
	}
	if strings.Contains(line, "[^") || strings.Contains(line, "{@") {
		return false
	}
	return true
}

func sortStylesAndRepls(styles []editor.LineStyle, repls []editor.Replacement) {
	if len(styles) > 1 && !sort.SliceIsSorted(styles, func(i, j int) bool { return styles[i].Line < styles[j].Line }) {
		sort.SliceStable(styles, func(i, j int) bool { return styles[i].Line < styles[j].Line })
	}
	if len(repls) > 1 && !sort.SliceIsSorted(repls, func(i, j int) bool { return repls[i].Start < repls[j].Start }) {
		sort.SliceStable(repls, func(i, j int) bool { return repls[i].Start < repls[j].Start })
	}
}

func collectStructuralLines(buf *editor.Buffer, blocks []editor.Block, repls []editor.Replacement) map[int]bool {
	if buf == nil || (len(blocks) == 0 && len(repls) == 0) {
		return nil
	}
	var out map[int]bool
	mark := func(ln int) {
		if out == nil {
			out = map[int]bool{}
		}
		out[ln] = true
	}
	for _, b := range blocks {
		mark(b.Line)
	}
	for _, r := range repls {
		if r.End > r.Start {
			l0 := buf.Pos(r.Start).Line
			l1 := buf.Pos(r.End).Line
			if l1 > l0 {
				for l := l0; l <= l1; l++ {
					mark(l)
				}
			}
		}
	}
	return out
}

