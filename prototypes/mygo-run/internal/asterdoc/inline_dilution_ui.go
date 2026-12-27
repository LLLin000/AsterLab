package asterdoc

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"asterlab-mygo-prototype/internal/labguide"
	"asterlab-mygo-prototype/internal/theme"
)

// reCommittedDilutionToken matches legacy committed inline dilution/molarity tokens emitted
// by labguide.SuggestInlineCalc, e.g.:
//   - "@Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL]"
//   - "@DMSO [10mM · 2 mL → 1.42 μL 定容至 2 mL]"
//   - "[10X · 500 mL → 50 mL + 450 mL]"
var reCommittedDilutionToken = regexp.MustCompile(`(?:@[^\s\[\]()]+[\t ]*)?\[[^·\]\r\n]+·[^\r\n\]]*→[^\r\n\]]*\]`)

// reDilutionTokenVolUnit extracts the final volume value and unit inside a committed token.
var reDilutionTokenVolUnit = regexp.MustCompile(`·\s*(\d+(?:\.\d+)?)\s*(nL|μL|uL|µL|mL|L)\s*→`)

// reTrailingProseChunk strips one trailing whitespace-separated non-numeric Chinese/alpha prose
// continuation (e.g. "缓冲液", "工作液", "加孔", "室温溶解", "混匀") without touching units or numbers.
var reTrailingProseChunk = regexp.MustCompile(`[\s]+[\p{Han}]{1,8}$`)

func stripTrailingProseOnce(s string) string {
	loc := reTrailingProseChunk.FindStringIndex(s)
	if loc == nil {
		return s
	}
	return strings.TrimSpace(s[:loc[0]])
}

// reBareAtReagent matches bare `@试剂名` mentions in prose (even when not yet in Pantry).
var reBareAtReagent = regexp.MustCompile(`@([\p{L}\p{N}_][\p{L}\p{N}_\-+.]*)`)

// committedDilutionMatch describes one committed inline dilution token span within a line.
type committedDilutionMatch struct {
	Start int
	End   int
	Token string
	Vol   float64
	Unit  string
}

// inlineCalcLineMatch holds one detected inline chemical calculation span within a prose line.
type inlineCalcLineMatch struct {
	Sug       labguide.InlineCalcSuggestion
	SpanStart int
	SpanEnd   int
}

// bareAtMatch holds one bare `@试剂名` span within a prose line.
type bareAtMatch struct {
	Start int
	End   int
	Name  string
}

func extractCommittedDilutionTokens(lineText string) []committedDilutionMatch {
	if !strings.Contains(lineText, "→") || !strings.Contains(lineText, "·") {
		return nil
	}
	idxs := reCommittedDilutionToken.FindAllStringIndex(lineText, -1)
	if len(idxs) == 0 {
		return nil
	}
	out := make([]committedDilutionMatch, 0, len(idxs))
	for _, m := range idxs {
		start := m[0]
		end := m[1]
		if lead := len(lineText[m[0]:m[1]]) - len(strings.TrimLeft(lineText[m[0]:m[1]], " \t")); lead > 0 {
			start += lead
		}
		if trail := len(lineText[m[0]:m[1]]) - len(strings.TrimRight(lineText[m[0]:m[1]], " \t")); trail > 0 {
			end -= trail
		}
		tokStr := lineText[start:end]
		vol, unit := parseDilutionTokenVolUnit(tokStr)
		out = append(out, committedDilutionMatch{
			Start: start,
			End:   end,
			Token: tokStr,
			Vol:   vol,
			Unit:  unit,
		})
	}
	return out
}

// formatCollapsedLegacyToken formats a legacy `[spec · vol → result]` token as a compact
// collapsed micro-badge label while preserving the underlying raw text untouched.
func formatCollapsedLegacyToken(token string) (refLabel string, shortResult string) {
	trimmed := strings.TrimSpace(token)
	openIdx := strings.IndexByte(trimmed, '[')
	closeIdx := strings.LastIndexByte(trimmed, ']')
	if openIdx < 0 || closeIdx <= openIdx {
		return trimmed, ""
	}
	refLabel = strings.TrimSpace(trimmed[:openIdx])
	inner := trimmed[openIdx+1 : closeIdx]
	arrowIdx := strings.Index(inner, "→")
	if arrowIdx < 0 {
		return refLabel, ""
	}
	rhs := strings.TrimSpace(inner[arrowIdx+len("→"):])
	if plusIdx := strings.Index(rhs, "+"); plusIdx > 0 {
		rhs = strings.TrimSpace(rhs[:plusIdx])
	}
	if cutIdx := strings.Index(rhs, "定容至"); cutIdx > 0 {
		rhs = strings.TrimSpace(rhs[:cutIdx])
	}
	return refLabel, rhs
}

func parseDilutionTokenVolUnit(token string) (float64, string) {
	m := reDilutionTokenVolUnit.FindStringSubmatch(token)
	if len(m) < 3 {
		return 1, "mL"
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil || val <= 0 {
		return 1, "mL"
	}
	return val, normalizeDilutionDisplayUnit(m[2])
}

func normalizeDilutionDisplayUnit(u string) string {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "nl":
		return "μL"
	case "μl", "ul", "µl":
		return "μL"
	case "ml":
		return "mL"
	case "l":
		return "L"
	default:
		return "mL"
	}
}

func cycleDilutionUnit(u string) string {
	switch normalizeDilutionDisplayUnit(u) {
	case "μL":
		return "mL"
	case "mL":
		return "L"
	default:
		return "μL"
	}
}

func dilutionVolStep(cur float64) float64 {
	switch {
	case cur >= 100:
		return 50
	case cur >= 20:
		return 5
	case cur >= 1:
		return 1
	case cur >= 0.1:
		return 0.1
	default:
		return 0.05
	}
}

func formatDilutionStepVol(val float64) string {
	if val == 0 {
		return "0"
	}
	rounded := math.Round(val*1000) / 1000
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.3f", rounded), "0"), ".")
}

func (v *View) pantrySnapshotsForInlineCalc() []labguide.PantryStockSnapshot {
	if v == nil || v.MaterialsPantryProvider == nil {
		return nil
	}
	return v.MaterialsPantryProvider()
}

func findPantrySnapshotForName(pantry []labguide.PantryStockSnapshot, name string) (labguide.PantryStockSnapshot, bool) {
	if len(pantry) == 0 {
		return labguide.PantryStockSnapshot{}, false
	}
	q := strings.TrimPrefix(strings.TrimSpace(name), "@")
	if idx := strings.IndexAny(q, "(（"); idx > 0 {
		q = strings.TrimSpace(q[:idx])
	}
	if q == "" {
		return labguide.PantryStockSnapshot{}, false
	}
	qLower := strings.ToLower(q)
	for _, snap := range pantry {
		if strings.EqualFold(strings.TrimSpace(snap.ID), q) || strings.EqualFold(strings.TrimSpace(snap.Name), q) {
			return snap, true
		}
	}
	for _, snap := range pantry {
		if snap.Name != "" && strings.Contains(strings.ToLower(snap.Name), qLower) {
			return snap, true
		}
	}
	return labguide.PantryStockSnapshot{}, false
}

func formatPantryBriefLine(snap labguide.PantryStockSnapshot) string {
	var parts []string
	loc := strings.TrimSpace(snap.Location)
	slot := strings.TrimSpace(snap.BoxSlot)
	switch {
	case loc != "" && slot != "" && !strings.Contains(loc, slot):
		parts = append(parts, loc+" · "+slot)
	case loc != "":
		parts = append(parts, loc)
	case slot != "":
		parts = append(parts, slot)
	}
	if snap.RemainingQty > 0 {
		qty := formatNumber(round4(snap.RemainingQty))
		if unit := strings.TrimSpace(snap.QtyUnit); unit != "" {
			qty += " " + unit
		}
		parts = append(parts, "剩 "+qty)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " · ")
}

func formatPantryBriefFromCapsule(info *ReagentCapsuleInfo) string {
	if info == nil {
		return ""
	}
	return formatPantryBriefLine(labguide.PantryStockSnapshot{
		Location:     info.Location,
		BoxSlot:      info.BoxSlot,
		RemainingQty: info.RemainingQty,
		QtyUnit:      info.QtyUnit,
	})
}

func splitSegmentsOutsideParens(s string, isSep func(rune) bool) [][2]int {
	var out [][2]int
	depth := 0
	segStart := 0
	for i, r := range s {
		switch r {
		case '(', '（':
			depth++
		case ')', '）':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && isSep(r) {
				if i > segStart {
					out = append(out, [2]int{segStart, i})
				}
				segStart = i + utf8.RuneLen(r)
			}
		}
	}
	if segStart < len(s) {
		out = append(out, [2]int{segStart, len(s)})
	}
	return out
}

func trySuggestClauseWithPantry(clause string, pantry []labguide.PantryStockSnapshot) (labguide.InlineCalcSuggestion, string, bool) {
	trimmed := strings.TrimSpace(clause)
	if trimmed == "" {
		return labguide.InlineCalcSuggestion{}, "", false
	}
	// Skip lines that are already committed legacy tokens.
	if strings.Contains(trimmed, "→") && strings.Contains(trimmed, "·") && strings.Contains(trimmed, "[") && strings.Contains(trimmed, "]") {
		if strings.HasSuffix(trimmed, "]") {
			return labguide.InlineCalcSuggestion{}, "", false
		}
	}
	if s, ok := labguide.SuggestInlineCalcWithPantry(trimmed, pantry); ok && strings.TrimSpace(s.InputSpan) != "" {
		// If a trailing Chinese prose noun/verb (e.g. "缓冲液", "混匀") got swallowed into an
		// inverted reagent ref and turned a known compound into needs_info, retry with tail stripped.
		if s.Status == "needs_info" {
			cur := trimmed
			for step := 0; step < 2; step++ {
				next := stripTrailingProseOnce(cur)
				if next == "" || next == cur {
					break
				}
				cur = next
				if s2, ok2 := labguide.SuggestInlineCalcWithPantry(cur, pantry); ok2 && s2.Status == "ok" && strings.TrimSpace(s2.InputSpan) != "" {
					return s2, s2.InputSpan, true
				}
			}
		}
		return s, s.InputSpan, true
	}
	// Strip up to 2 trailing short Chinese prose continuations (e.g. "加孔", "室温溶解", "混匀") and retry.
	cur := trimmed
	for step := 0; step < 2; step++ {
		next := stripTrailingProseOnce(cur)
		if next == "" || next == cur {
			break
		}
		cur = next
		if s, ok := labguide.SuggestInlineCalcWithPantry(cur, pantry); ok && strings.TrimSpace(s.InputSpan) != "" {
			return s, s.InputSpan, true
		}
	}
	return labguide.InlineCalcSuggestion{}, "", false
}

// detectInlineCalcsOnLine scans a prose line cleanly without mutating it and returns all
// matched inline chemical calculations (including natural Chinese sentences, unknown compounds,
// normality, activity units, reverse concentration, needs_info, and impossible states).
func detectInlineCalcsOnLine(lineText string, pantry []labguide.PantryStockSnapshot) []inlineCalcLineMatch {
	trimmedLine := strings.TrimSpace(lineText)
	if trimmedLine == "" || strings.HasPrefix(trimmedLine, "```") || strings.HasPrefix(trimmedLine, "#") {
		return nil
	}
	// Skip committed legacy token segments when matching.
	committed := extractCommittedDilutionTokens(lineText)
	overlapsCommitted := func(a, b int) bool {
		for _, cm := range committed {
			if a < cm.End && b > cm.Start {
				return true
			}
		}
		return false
	}

	var out []inlineCalcLineMatch
	addMatch := func(segBase int, segText string, s labguide.InlineCalcSuggestion, span string) {
		idx := strings.LastIndex(segText, span)
		var gStart, gEnd int
		if idx >= 0 {
			gStart = segBase + idx
			gEnd = gStart + len(span)
		} else {
			ts := strings.TrimSpace(segText)
			lead := len(segText) - len(strings.TrimLeft(segText, " \t"))
			gStart = segBase + lead
			gEnd = gStart + len(ts)
		}
		if gEnd <= gStart || overlapsCommitted(gStart, gEnd) {
			return
		}
		for _, ex := range out {
			if gStart < ex.SpanEnd && gEnd > ex.SpanStart {
				return
			}
		}
		out = append(out, inlineCalcLineMatch{
			Sug:       s,
			SpanStart: gStart,
			SpanEnd:   gEnd,
		})
	}

	sentRanges := splitSegmentsOutsideParens(lineText, func(r rune) bool {
		return r == '。' || r == '；' || r == ';' || r == '\n'
	})
	for _, sr := range sentRanges {
		sent := lineText[sr[0]:sr[1]]
		if s, span, ok := trySuggestClauseWithPantry(sent, pantry); ok {
			addMatch(sr[0], sent, s, span)
			continue
		}
		clauseRanges := splitSegmentsOutsideParens(sent, func(r rune) bool {
			return r == '，' || r == ','
		})
		for _, cr := range clauseRanges {
			clause := sent[cr[0]:cr[1]]
			if s, span, ok := trySuggestClauseWithPantry(clause, pantry); ok {
				addMatch(sr[0]+cr[0], clause, s, span)
			}
		}
	}
	return out
}

func matchCalcForReagent(calcs []inlineCalcLineMatch, name string) (labguide.InlineCalcSuggestion, bool) {
	q := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "@"))
	if q == "" || len(calcs) == 0 {
		return labguide.InlineCalcSuggestion{}, false
	}
	for _, c := range calcs {
		ref := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(c.Sug.ReagentRef), "@"))
		if ref == "" {
			continue
		}
		baseRef := ref
		if idx := strings.IndexAny(baseRef, "(（"); idx > 0 {
			baseRef = strings.TrimSpace(baseRef[:idx])
		}
		if ref == q || baseRef == q {
			return c.Sug, true
		}
	}
	return labguide.InlineCalcSuggestion{}, false
}

// findBareAtReagentMatches locates bare `@试剂名` spans outside occupied ranges
// (code spans, links, sci-refs, relation attributes, committed legacy tokens) and ignores emails.
func findBareAtReagentMatches(lineText string, occupied [][2]int) []bareAtMatch {
	if !strings.ContainsRune(lineText, '@') {
		return nil
	}
	idxs := reBareAtReagent.FindAllStringSubmatchIndex(lineText, -1)
	if len(idxs) == 0 {
		return nil
	}
	out := make([]bareAtMatch, 0, len(idxs))
	for _, m := range idxs {
		start, end := m[0], m[1]
		// Reject emails, paths, wiki/brace constructs immediately preceding `@`.
		if start > 0 {
			prev, _ := utf8.DecodeLastRuneInString(lineText[:start])
			if (prev >= 'a' && prev <= 'z') || (prev >= 'A' && prev <= 'Z') || (prev >= '0' && prev <= '9') ||
				prev == '_' || prev == '.' || prev == '{' || prev == '[' || prev == '/' || prev == '\\' {
				continue
			}
		}
		// Trim trailing connector punctuation from the reagent name.
		raw := lineText[start:end]
		trimmed := strings.TrimRight(raw, ".-+")
		end = start + len(trimmed)
		if end <= start+1 {
			continue
		}
		name := strings.TrimPrefix(trimmed, "@")
		if name == "" {
			continue
		}
		blocked := false
		for _, occ := range occupied {
			if start < occ[1] && end > occ[0] {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}
		out = append(out, bareAtMatch{
			Start: start,
			End:   end,
			Name:  name,
		})
	}
	return out
}

// suggestInlineDilutionAtCursor returns an inline dilution/molarity suggestion for the active
// line text ending at cursor byte offset, feeding full Pantry metadata (MW, QtyUnit, Notes).
func (v *View) suggestInlineDilutionAtCursor(buf string, cursor int) (sug labguide.InlineCalcSuggestion, spanStart, spanEnd int, ok bool) {
	if cursor < 0 || cursor > len(buf) {
		return labguide.InlineCalcSuggestion{}, 0, 0, false
	}
	lnStart := strings.LastIndexByte(buf[:cursor], '\n') + 1
	beforeCursor := buf[lnStart:cursor]
	// Avoid matching inside an already committed token.
	if strings.Contains(beforeCursor, "→") && strings.Contains(beforeCursor, "[") {
		lastOpen := strings.LastIndexByte(beforeCursor, '[')
		lastClose := strings.LastIndexByte(beforeCursor, ']')
		if lastOpen > lastClose {
			return labguide.InlineCalcSuggestion{}, 0, 0, false
		}
	}
	var pantry []labguide.PantryStockSnapshot
	if v != nil {
		pantry = v.pantrySnapshotsForInlineCalc()
	}
	s, matched := labguide.SuggestInlineCalcWithPantry(beforeCursor, pantry)
	if !matched || strings.TrimSpace(s.InputSpan) == "" {
		return labguide.InlineCalcSuggestion{}, 0, 0, false
	}
	idx := strings.LastIndex(beforeCursor, s.InputSpan)
	if idx < 0 {
		trimmed := strings.TrimSpace(beforeCursor)
		idx = strings.LastIndex(beforeCursor, trimmed)
		if idx < 0 {
			return labguide.InlineCalcSuggestion{}, 0, 0, false
		}
		s.InputSpan = trimmed
	}
	return s, lnStart + idx, lnStart + idx + len(s.InputSpan), true
}

// tryCommitInlineDilution replaces the active dilution/molarity trigger before cursor with
// the compact inline token returned by labguide.SuggestInlineCalcWithPantry.
// For any non-"ok" status ("needs_info" / "impossible"), this is a strict safe no-op.
func (v *View) tryCommitInlineDilution(buf string, cursor int) (nextBuf string, nextCursor int, sug labguide.InlineCalcSuggestion, ok bool) {
	s, spanStart, spanEnd, matched := v.suggestInlineDilutionAtCursor(buf, cursor)
	if !matched || s.Status != "ok" {
		return buf, cursor, s, false
	}
	nextBuf = buf[:spanStart] + s.InlineToken + buf[spanEnd:]
	nextCursor = spanStart + len(s.InlineToken)
	return nextBuf, nextCursor, s, true
}

// recalculateDilutionTokenInSource updates one committed inline dilution token inside src
// with a new final volume and unit, feeding full Pantry metadata and preserving surrounding prose.
func (v *View) recalculateDilutionTokenInSource(src string, start, end int, newVol float64, newUnit string) (nextSrc string, updated labguide.InlineCalcSuggestion, ok bool) {
	if start < 0 || end > len(src) || start >= end || newVol <= 0 {
		return src, labguide.InlineCalcSuggestion{}, false
	}
	token := strings.TrimSpace(src[start:end])
	var pantry []labguide.PantryStockSnapshot
	if v != nil {
		pantry = v.pantrySnapshotsForInlineCalc()
	}
	u, matched := labguide.RecalculateInlineTokenWithPantry(token, newVol, normalizeDilutionDisplayUnit(newUnit), pantry)
	if !matched || u.Status != "ok" {
		return src, labguide.InlineCalcSuggestion{}, false
	}
	lead := len(src[start:end]) - len(strings.TrimLeft(src[start:end], " \t"))
	trail := len(src[start:end]) - len(strings.TrimRight(src[start:end], " \t"))
	rStart := start + lead
	rEnd := end - trail
	nextSrc = src[:rStart] + u.InlineToken + src[rEnd:]
	return nextSrc, u, true
}

func inlineCalcBadgeMeta(sug labguide.InlineCalcSuggestion) (dotKind string, text string) {
	switch sug.Status {
	case "needs_info":
		return "warning", "缺参数"
	case "impossible":
		return "danger", "超上限"
	default:
		lbl := strings.TrimSpace(sug.StockVolText)
		if lbl == "" {
			lbl = strings.TrimSpace(strings.TrimPrefix(sug.SummaryText, "→ "))
		}
		return "ok", lbl
	}
}

func inlineCalcStateLabel(sug labguide.InlineCalcSuggestion) string {
	switch sug.Status {
	case "needs_info":
		return "待补充"
	case "impossible":
		return "超上限"
	}
	if sug.Kind == "reverse_conc" {
		return "反算"
	}
	switch sug.PhysicalState {
	case labguide.StatePureLiquid:
		return "纯液"
	case labguide.StateConcSoln:
		return "浓溶液"
	case labguide.StateSolid:
		return "固体"
	case labguide.StateStock:
		return "母液"
	default:
		return "配方"
	}
}

func inlineCalcPrimaryAction(sug labguide.InlineCalcSuggestion) string {
	switch sug.Status {
	case "needs_info":
		if len(sug.MissingFields) > 0 {
			return "缺少 " + strings.Join(sug.MissingFields, " / ")
		}
		return "缺少必要物性参数"
	case "impossible":
		return firstNonEmpty(strings.TrimSpace(sug.WarningHint), "无法按当前参数配制")
	}
	finalStr := ""
	if sug.FinalVolVal > 0 && sug.FinalVolUnit != "" {
		finalStr = formatDilutionStepVol(sug.FinalVolVal) + " " + sug.FinalVolUnit
	}
	if sug.Kind == "reverse_conc" {
		return "浓度 ≈ " + strings.TrimSpace(sug.StockVolText)
	}
	stock := strings.TrimSpace(sug.StockVolText)
	dil := strings.TrimSpace(sug.DiluentText)
	switch sug.PrepMode {
	case "pipette":
		if dil != "" {
			return fmt.Sprintf("移取 %s，%s", stock, dil)
		}
		if finalStr != "" {
			return fmt.Sprintf("移取 %s，定容至 %s", stock, finalStr)
		}
		return "移取 " + stock
	case "dilute", "pct_vv":
		if dil != "" {
			return fmt.Sprintf("移取 %s + %s", stock, dil)
		}
		return "移取 " + stock
	case "weigh", "pct_wv", "pct_ww":
		if dil != "" {
			return fmt.Sprintf("称取 %s，%s", stock, dil)
		}
		if finalStr != "" {
			return fmt.Sprintf("称取 %s，定容至 %s", stock, finalStr)
		}
		return "称取 " + stock
	default:
		return firstNonEmpty(strings.TrimSpace(strings.TrimPrefix(sug.SummaryText, "→ ")), stock)
	}
}

func inlineCalcSecondaryLine(sug labguide.InlineCalcSuggestion) string {
	if sec := strings.TrimSpace(sug.SecondaryNote); sec != "" {
		return sec
	}
	if sug.Status != "ok" {
		return ""
	}
	var parts []string
	if sug.MWUsed > 0 {
		parts = append(parts, "MW "+formatDilutionStepVol(sug.MWUsed))
	}
	if sug.DensityUsed > 0 {
		parts = append(parts, "ρ "+formatDilutionStepVol(sug.DensityUsed)+" g/mL")
	}
	if sug.PurityUsed > 0 && sug.PurityUsed < 99.9 {
		parts = append(parts, formatDilutionStepVol(sug.PurityUsed)+"% w/w")
	}
	return strings.Join(parts, " · ")
}

func canPreviewStepVolume(sug labguide.InlineCalcSuggestion) bool {
	return sug.Status == "ok" &&
		sug.Kind != "reverse_conc" &&
		sug.FinalVolVal > 0 &&
		sug.FinalVolUnit != "" &&
		strings.Contains(sug.InlineToken, "·") &&
		strings.Contains(sug.InlineToken, "→")
}

func recomputeCalcPreviewAtVolume(base labguide.InlineCalcSuggestion, nextVol float64, nextUnit string, pantry []labguide.PantryStockSnapshot) labguide.InlineCalcSuggestion {
	if !canPreviewStepVolume(base) || nextVol <= 0 {
		return base
	}
	if math.Abs(nextVol-base.FinalVolVal) < 1e-9 && normalizeDilutionDisplayUnit(nextUnit) == normalizeDilutionDisplayUnit(base.FinalVolUnit) {
		return base
	}
	if updated, ok := labguide.RecalculateInlineTokenWithPantry(base.InlineToken, nextVol, normalizeDilutionDisplayUnit(nextUnit), pantry); ok && updated.Status == "ok" {
		return updated
	}
	return base
}

// renderInlineCalcCardBody renders the Obsidian-style calm paper recipe micro-card content.
// Volume stepping inside the card is strictly pure-preview and never mutates the note
// unless the user explicitly clicks「写回备注」.
func renderInlineCalcCardBody(
	tok theme.Tokens,
	cardKey string,
	baseSug labguide.InlineCalcSuggestion,
	pantry []labguide.PantryStockSnapshot,
	capsule *ReagentCapsuleInfo,
	onWriteBack func(token string),
) {
	pantryLine := formatPantryBriefFromCapsule(capsule)
	if pantryLine == "" {
		if snap, ok := findPantrySnapshotForName(pantry, baseSug.ReagentRef); ok {
			pantryLine = formatPantryBriefLine(snap)
		}
	}
	previewVolSig := ui.NewSignal(baseSug.FinalVolVal)
	previewUnitSig := ui.NewSignal(normalizeDilutionDisplayUnit(baseSug.FinalVolUnit))

	ui.Dynamic(func() {
		curVol := previewVolSig.Get()
		curUnit := previewUnitSig.Get()
		sug := recomputeCalcPreviewAtVolume(baseSug, curVol, curUnit, pantry)

		// Row 1: State micro-chip + primary operational conclusion
		stateLabel := inlineCalcStateLabel(sug)
		stateBg := tok.Fill1
		stateFg := tok.TextMuted
		stateBd := tok.Line1
		switch sug.Status {
		case "needs_info":
			stateBg = tok.WarningBg
			stateFg = tok.WarningText
			stateBd = tok.Warning.Alpha(0.25)
		case "impossible":
			stateBg = tok.DangerBg
			stateFg = tok.DangerText
			stateBd = tok.Danger.Alpha(0.25)
		}
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Row().Style(
				style.Padding(0, float32(tok.Spacing4)),
				style.Height(float32(tok.Spacing20)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(stateBg),
				style.BorderWidth(1),
				style.BorderColor(stateBd),
				style.Align(style.Center),
				style.NoShrink(true),
			).Children(func() {
				ui.Text(stateLabel).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.TextColor(stateFg),
					style.SingleLine(true),
				)
			})
			ui.Text(inlineCalcPrimaryAction(sug)).Style(
				style.FontSize(float32(tok.TextBody)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.FontFeatures("tnum"),
				style.Grow(1),
				style.MinWidth(0),
			)
		})

		// Row 2: Secondary scientific metadata (MW / ρ / eq mass)
		if sec := inlineCalcSecondaryLine(sug); sec != "" {
			ui.Text(sec).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.FontFeatures("tnum"),
			)
		}

		// Row 2b: Pantry location & remaining stock (when matched)
		if pantryLine != "" {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Icon(lucide.Package()).Style(
					style.Width(float32(tok.TextMeta)),
					style.Height(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.NoShrink(true),
				)
				ui.Text(pantryLine).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
					style.Ellipsis("…"),
				)
			})
		}

		// Row 3: Gentle hints (only when non-empty)
		serial := strings.TrimSpace(sug.SerialHint)
		warn := strings.TrimSpace(sug.WarningHint)
		if sug.Status == "impossible" {
			// Already displayed cleanly as the primary conclusion.
			warn = ""
		}
		need := strings.TrimSpace(sug.NeedInfoHint)
		hazardTxt := ""
		if capsule != nil {
			if h, ok := lookupChemicalHazardForPreview(*capsule, baseSug.ReagentRef); ok {
				ht := formatHazardNoticeText(h)
				if ht != "" && !strings.Contains(warn, ht) {
					hazardTxt = ht
				}
			}
		}
		if serial != "" || warn != "" || need != "" || hazardTxt != "" {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Line1))
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				if serial != "" {
					ui.Text(serial).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
					)
				}
				if warn != "" {
					labguide.RenderNoticeInline(tok, warn)
				}
				if hazardTxt != "" {
					labguide.RenderNoticeInline(tok, hazardTxt)
				}
				if need != "" {
					ui.Text(need).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
					)
				}
			})
		}

		// Row 4: Pure-preview volume stepper + explicit opt-in「写回备注」
		if canPreviewStepVolume(baseSug) {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Line1))
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					minusBtn := ui.ButtonBase().Key("calc-prev-minus:"+cardKey).
						Style(
							style.Width(float32(tok.Spacing20)),
							style.Height(float32(tok.Spacing20)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.Fill1),
							style.BorderWidth(1),
							style.BorderColor(tok.Line1),
							style.Align(style.Center),
							style.Justify(style.Center),
							style.Hover(style.Background(tok.GhostHover)),
						).KeepFocus().Label("减小预览体积")
					minusBtn.Children(func() {
						ui.Icon(lucide.Minus()).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(tok.Text))
					})
					minusBtn.OnClick(func() {
						vNow := previewVolSig.Peek()
						step := dilutionVolStep(vNow)
						next := vNow - step
						if next <= 0 {
							next = step / 2
						}
						previewVolSig.Set(next)
					})

					unitBtn := ui.ButtonBase().Key("calc-prev-vol:"+cardKey).
						Style(
							style.Height(float32(tok.Spacing20)),
							style.Padding(0, float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(style.Transparent),
							style.BorderWidth(0),
							style.Align(style.Center),
							style.Justify(style.Center),
							style.Hover(style.Background(tok.GhostHover)),
						).KeepFocus().Label("切换预览单位")
					unitBtn.Children(func() {
						ui.Text(formatDilutionStepVol(curVol)+" "+curUnit).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(style.Medium),
							style.TextColor(tok.Text),
							style.FontFeatures("tnum"),
							style.SingleLine(true),
						)
					})
					unitBtn.OnClick(func() {
						previewUnitSig.Set(cycleDilutionUnit(previewUnitSig.Peek()))
					})

					plusBtn := ui.ButtonBase().Key("calc-prev-plus:"+cardKey).
						Style(
							style.Width(float32(tok.Spacing20)),
							style.Height(float32(tok.Spacing20)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.Fill1),
							style.BorderWidth(1),
							style.BorderColor(tok.Line1),
							style.Align(style.Center),
							style.Justify(style.Center),
							style.Hover(style.Background(tok.GhostHover)),
						).KeepFocus().Label("增大预览体积")
					plusBtn.Children(func() {
						ui.Icon(lucide.Plus()).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(tok.Text))
					})
					plusBtn.OnClick(func() {
						vNow := previewVolSig.Peek()
						previewVolSig.Set(vNow + dilutionVolStep(vNow))
					})
				})

				if onWriteBack != nil && sug.Status == "ok" && strings.TrimSpace(sug.InlineToken) != "" {
					writeTok := sug.InlineToken
					writeBtn := ui.ButtonBase().Key("calc-writeback:"+cardKey).
						Style(
							style.Height(float32(tok.Spacing20)),
							style.Padding(0, float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(style.Transparent),
							style.BorderWidth(0),
							style.Align(style.Center),
							style.Justify(style.Center),
							style.Hover(style.Background(tok.GhostHover)),
						).KeepFocus().Label("写回备注")
					writeBtn.Children(func() {
						ui.Text("写回备注").Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
						)
					})
					writeBtn.OnClick(func() {
						onWriteBack(writeTok)
					})
				}
			})
		}
	})
}

func renderInlineCalcCardPanel(
	panel ui.Element,
	tok theme.Tokens,
	cardKey string,
	baseSug labguide.InlineCalcSuggestion,
	pantry []labguide.PantryStockSnapshot,
	capsule *ReagentCapsuleInfo,
	onWriteBack func(token string),
) {
	panel.Key("calc-card:"+cardKey).Style(
		style.Width(float32(tok.Spacing48)*6),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.Line1),
		style.Gap(float32(tok.Spacing8)),
		style.Shadow(style.BoxShadow{
			X:      0,
			Y:      float32(tok.Spacing4),
			Blur:   float32(tok.Spacing16),
			Spread: 0,
			Color:  tok.ShadowColor.Alpha(0.18),
		}),
	).Children(func() {
		renderInlineCalcCardBody(tok, cardKey, baseSug, pantry, capsule, onWriteBack)
	})
}

func renderInlineFatalCardPanel(panel ui.Element, tok theme.Tokens, cardKey string, al labguide.FatalOrderAlert, onDismiss func()) {
	panel.Key("fatal-card:"+cardKey).Style(
		style.Width(float32(tok.Spacing48)*6),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.Line1),
		style.Gap(float32(tok.Spacing8)),
		style.Shadow(style.BoxShadow{
			X:      0,
			Y:      float32(tok.Spacing4),
			Blur:   float32(tok.Spacing16),
			Spread: 0,
			Color:  tok.ShadowColor.Alpha(0.18),
		}),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Row().Style(
				style.Padding(0, float32(tok.Spacing4)),
				style.Height(float32(tok.Spacing20)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.DangerBg),
				style.BorderWidth(1),
				style.BorderColor(tok.Danger.Alpha(0.25)),
				style.Align(style.Center),
				style.NoShrink(true),
			).Children(func() {
				ui.Text("安全顺序").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.TextColor(tok.DangerText),
					style.SingleLine(true),
				)
			})
			ui.Text(firstNonEmpty(strings.TrimSpace(al.Title), "操作顺序风险")).Style(
				style.FontSize(float32(tok.TextBody)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.Grow(1),
				style.MinWidth(0),
			)
		})
		if detail := strings.TrimSpace(al.Detail); detail != "" {
			ui.Text(detail).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
			)
		}
		if onDismiss != nil {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Line1))
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
				btn := ui.ButtonBase().Key("fatal-card-dismiss:"+cardKey).
					Style(
						style.Height(float32(tok.Spacing20)),
						style.Padding(0, float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(style.Transparent),
						style.BorderWidth(0),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Hover(style.Background(tok.GhostHover)),
					).KeepFocus().Label("不再提示")
				btn.Children(func() {
					ui.Text("不再提示").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
				btn.OnClick(onDismiss)
			})
		}
	})
}

func renderInlineReagentCardPanel(panel ui.Element, tok theme.Tokens, cardKey string, info ReagentCapsuleInfo, fallbackName string, onLocate func()) {
	panel.Key("reagent-card:"+cardKey).Style(
		style.Width(float32(tok.Spacing48)*5.5),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.Line1),
		style.Gap(float32(tok.Spacing8)),
		style.Shadow(style.BoxShadow{
			X:      0,
			Y:      float32(tok.Spacing4),
			Blur:   float32(tok.Spacing16),
			Spread: 0,
			Color:  tok.ShadowColor.Alpha(0.18),
		}),
	).Children(func() {
		name := firstNonEmpty(info.Name, fallbackName, info.LabelCode)
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Icon(lucide.FlaskConical()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
			ui.Text(name).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		})
		if brief := formatPantryBriefFromCapsule(&info); brief != "" {
			ui.Text(brief).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
		}
		if h, ok := lookupChemicalHazardForPreview(info, fallbackName); ok {
			labguide.RenderNoticeInline(tok, formatHazardNoticeText(h))
		}
		if onLocate != nil {
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Line1))
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
				btn := ui.ButtonBase().Key("reagent-card-locate:"+cardKey).
					Style(
						style.Height(float32(tok.Spacing20)),
						style.Padding(0, float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(style.Transparent),
						style.BorderWidth(0),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Hover(style.Background(tok.GhostHover)),
					).KeepFocus().Label("在储藏室中定位")
				btn.Children(func() {
					ui.Text("在储藏室中定位").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
				btn.OnClick(onLocate)
			})
		}
	})
}

type inlineCueKind uint8

const (
	inlineCueCalc inlineCueKind = iota + 1
	inlineCueFatal
	inlineCueReagent
	inlineCueLegacyDilution
)

type inlineSemanticCue struct {
	Kind              inlineCueKind
	LineIdx           int
	Start, End        int // editor buffer byte offsets for OffsetAt hit-testing
	VisualStart       int // visual anchor byte offset for Rect underline drawing
	VisualEnd         int
	Severity          string // "ok" | "warning" | "danger"
	Sug               labguide.InlineCalcSuggestion
	Fatal             labguide.FatalOrderAlert
	ReagentName       string
	PantryCode        string
	Capsule           *ReagentCapsuleInfo
	LegacyToken       string
	LegacyGlobalStart int
	LegacyGlobalEnd   int
	LegacyVol         float64
	LegacyUnit        string
	SpanStart         int // local buffer range replaced on explicit「写回备注」
	SpanEnd           int
}

func inlineCueSeverityRank(sev string) int {
	switch sev {
	case "danger":
		return 3
	case "warning":
		return 2
	default:
		return 1
	}
}

func inlineCueUnderlineColor(tok theme.Tokens, severity string) style.Color {
	switch severity {
	case "danger":
		return tok.Danger.Alpha(0.58)
	case "warning":
		return tok.Warning.Alpha(0.62)
	default:
		return tok.TextMuted.Alpha(0.38)
	}
}

func inlineCueModifierName() string {
	if ui.Cmd == ui.Super {
		return "Cmd"
	}
	return "Ctrl"
}

func inlineCueWhisperText(cue inlineSemanticCue, pantry []labguide.PantryStockSnapshot) string {
	mod := inlineCueModifierName()
	switch cue.Kind {
	case inlineCueCalc:
		switch cue.Sug.Status {
		case "needs_info":
			return fmt.Sprintf("待补充 · %s · %s+点击展开", inlineCalcPrimaryAction(cue.Sug), mod)
		case "impossible":
			return fmt.Sprintf("超上限 · %s · %s+点击展开", inlineCalcPrimaryAction(cue.Sug), mod)
		default:
			return fmt.Sprintf("%s · %s · %s+点击展开", inlineCalcStateLabel(cue.Sug), inlineCalcPrimaryAction(cue.Sug), mod)
		}
	case inlineCueFatal:
		msg := firstNonEmpty(strings.TrimSpace(cue.Fatal.Detail), strings.TrimSpace(cue.Fatal.Title), "操作顺序风险")
		return fmt.Sprintf("安全顺序 · %s · %s+点击展开", msg, mod)
	case inlineCueLegacyDilution:
		if cue.Sug.Status == "ok" {
			return fmt.Sprintf("%s · %s · %s+点击展开", inlineCalcStateLabel(cue.Sug), inlineCalcPrimaryAction(cue.Sug), mod)
		}
		return fmt.Sprintf("%s · %s+点击展开", cue.LegacyToken, mod)
	case inlineCueReagent:
		brief := formatPantryBriefFromCapsule(cue.Capsule)
		if brief == "" {
			if snap, ok := findPantrySnapshotForName(pantry, cue.ReagentName); ok {
				brief = formatPantryBriefLine(snap)
			}
		}
		if brief == "" && cue.Capsule != nil {
			if h, ok := lookupChemicalHazardForPreview(*cue.Capsule, cue.ReagentName); ok {
				brief = formatHazardNoticeText(h)
			}
		}
		if brief == "" {
			if h, ok := labguide.LookupChemicalHazard(cue.ReagentName); ok {
				brief = formatHazardNoticeText(h)
			}
		}
		if brief == "" {
			brief = "储藏室引用"
		}
		return fmt.Sprintf("@%s · %s · %s+点击展开", cue.ReagentName, brief, mod)
	default:
		return ""
	}
}

func collectInlineSemanticCues(
	buf string,
	activeLine int,
	focused bool,
	pantry []labguide.PantryStockSnapshot,
	pantryByKey map[string]PantryMentionItem,
	lookupReagent func(string) (ReagentCapsuleInfo, bool),
	fatalDismissed func(ruleID string) bool,
	docOffset int,
) []inlineSemanticCue {
	if strings.TrimSpace(buf) == "" {
		return nil
	}
	rawLines := strings.Split(buf, "\n")
	pantryHash := hashPantrySnapshots(pantry)
	fatalByLine := map[int]labguide.FatalOrderAlert{}
	if fatalAlerts := CachedScanFatalSafetyRules(buf); len(fatalAlerts) > 0 {
		for _, al := range fatalAlerts {
			if fatalDismissed != nil && fatalDismissed(al.RuleID) {
				continue
			}
			lnIdx := al.LineNum - 1
			if lnIdx >= 0 && lnIdx < len(rawLines) {
				if _, exists := fatalByLine[lnIdx]; !exists {
					fatalByLine[lnIdx] = al
				}
			}
		}
	}

	resolveCapsule := func(code, name string) *ReagentCapsuleInfo {
		if lookupReagent != nil {
			if code != "" {
				if rInfo, ok := lookupReagent(code); ok {
					rCopy := rInfo
					return &rCopy
				}
			}
			if name != "" {
				if rInfo, ok := lookupReagent(name); ok {
					rCopy := rInfo
					return &rCopy
				}
			}
		}
		if pm, ok := pantryByKey[code]; ok && code != "" {
			return &ReagentCapsuleInfo{
				ID:        pm.ID,
				Name:      firstNonEmpty(pm.Name, name),
				LabelCode: pm.LabelCode,
				Location:  pm.Location,
				Status:    pm.Status,
			}
		}
		if pm, ok := pantryByKey[name]; ok && name != "" {
			return &ReagentCapsuleInfo{
				ID:        pm.ID,
				Name:      firstNonEmpty(pm.Name, name),
				LabelCode: pm.LabelCode,
				Location:  pm.Location,
				Status:    pm.Status,
			}
		}
		return nil
	}

	var out []inlineSemanticCue
	lineByteOff := 0
	for lnIdx, rawLn := range rawLines {
		lnTxt := strings.TrimRight(rawLn, "\r")
		lnStart := lineByteOff
		lineByteOff += len(rawLn) + 1
		if focused && lnIdx == activeLine {
			continue
		}
		trimmed := strings.TrimSpace(lnTxt)
		if trimmed == "" || strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "#") {
			continue
		}

		// Collect code spans so we never underline code.
		codeSpans := reMDCode.FindAllStringIndex(lnTxt, -1)
		inCode := func(pos int) bool {
			for _, cs := range codeSpans {
				if pos >= cs[0] && pos < cs[1] {
					return true
				}
			}
			return false
		}
		occupied := make([][2]int, 0, len(codeSpans)+4)
		for _, cs := range codeSpans {
			occupied = append(occupied, [2]int{cs[0], cs[1]})
		}

		// Track pantry links for visual underline clamping & capsule enrichment.
		type linkSpan struct {
			start, end, visEnd int
			name, code, status string
		}
		var links []linkSpan
		for _, m := range reMDInlineMention.FindAllStringSubmatchIndex(lnTxt, -1) {
			if inCode(m[0]) || (m[1] < len(lnTxt) && lnTxt[m[1]] == '{') {
				continue
			}
			occupied = append(occupied, [2]int{m[0], m[1]})
			href := strings.TrimSpace(lnTxt[m[4]:m[5]])
			if !strings.HasPrefix(href, "asterlab://pantry?code=") {
				continue
			}
			rawName := strings.TrimSpace(lnTxt[m[2]:m[3]])
			rawCode := strings.TrimPrefix(href, "asterlab://pantry?code=")
			if dec, err := url.QueryUnescape(rawCode); err == nil && dec != "" {
				rawCode = dec
			}
			st := ""
			if pm, ok := pantryByKey[rawCode]; ok {
				st = pm.Status
			} else if pm, ok := pantryByKey[rawName]; ok {
				st = pm.Status
			}
			links = append(links, linkSpan{
				start:  m[0],
				end:    m[1],
				visEnd: m[3],
				name:   rawName,
				code:   rawCode,
				status: st,
			})
		}

		// 1. Committed legacy dilution tokens
		dilMatches := extractCommittedDilutionTokens(lnTxt)
		for _, dm := range dilMatches {
			if inCode(dm.Start) {
				continue
			}
			occupied = append(occupied, [2]int{dm.Start, dm.End})
			refLabel, _ := formatCollapsedLegacyToken(dm.Token)
			rName := strings.TrimPrefix(refLabel, "@")
			legacySug, _ := labguide.RecalculateInlineTokenWithPantry(dm.Token, dm.Vol, dm.Unit, pantry)
			out = append(out, inlineSemanticCue{
				Kind:              inlineCueLegacyDilution,
				LineIdx:           lnIdx,
				Start:             lnStart + dm.Start,
				End:               lnStart + dm.End,
				VisualStart:       lnStart + dm.Start,
				VisualEnd:         lnStart + dm.End,
				Severity:          "ok",
				Sug:               legacySug,
				ReagentName:       rName,
				Capsule:           resolveCapsule("", rName),
				LegacyToken:       dm.Token,
				LegacyGlobalStart: docOffset + lnStart + dm.Start,
				LegacyGlobalEnd:   docOffset + lnStart + dm.End,
				LegacyVol:         dm.Vol,
				LegacyUnit:        dm.Unit,
			})
		}

		// 2. Inline chemical calculations (pure liquid, solid, conc soln, needs_info, impossible)
		calcs := cachedDetectInlineCalcsOnLine(lnTxt, pantry, pantryHash)
		var calcRanges [][2]int
		for _, cm := range calcs {
			sev := "ok"
			switch cm.Sug.Status {
			case "needs_info":
				sev = "warning"
			case "impossible":
				sev = "danger"
			}
			visStart := lnStart + cm.SpanStart
			visEnd := lnStart + cm.SpanEnd
			for _, lk := range links {
				if cm.SpanEnd == lk.end {
					visEnd = lnStart + lk.visEnd
				}
			}
			rName := strings.TrimPrefix(strings.TrimSpace(cm.Sug.ReagentRef), "@")
			calcRanges = append(calcRanges, [2]int{cm.SpanStart, cm.SpanEnd})
			out = append(out, inlineSemanticCue{
				Kind:        inlineCueCalc,
				LineIdx:     lnIdx,
				Start:       lnStart + cm.SpanStart,
				End:         lnStart + cm.SpanEnd,
				VisualStart: visStart,
				VisualEnd:   visEnd,
				Severity:    sev,
				Sug:         cm.Sug,
				ReagentName: rName,
				Capsule:     resolveCapsule("", rName),
				SpanStart:   lnStart + cm.SpanStart,
				SpanEnd:     lnStart + cm.SpanEnd,
			})
		}

		overlapsCalc := func(a, b int) bool {
			for _, cr := range calcRanges {
				if a < cr[1] && b > cr[0] {
					return true
				}
			}
			return false
		}

		// 3. Pantry `@试剂` links (only when not already covered by a calc span)
		for _, lk := range links {
			if overlapsCalc(lk.start, lk.end) {
				continue
			}
			sev := "ok"
			switch lk.status {
			case "expired":
				sev = "danger"
			case "near_expiry", "exhausted":
				sev = "warning"
			}
			out = append(out, inlineSemanticCue{
				Kind:        inlineCueReagent,
				LineIdx:     lnIdx,
				Start:       lnStart + lk.start,
				End:         lnStart + lk.end,
				VisualStart: lnStart + lk.start,
				VisualEnd:   lnStart + lk.visEnd,
				Severity:    sev,
				ReagentName: lk.name,
				PantryCode:  lk.code,
				Capsule:     resolveCapsule(lk.code, lk.name),
			})
		}

		// 4. Bare `@试剂` mentions (only underline if stocked in pantry or has a known chemical hazard)
		for _, bm := range findBareAtReagentMatches(lnTxt, occupied) {
			if overlapsCalc(bm.Start, bm.End) {
				continue
			}
			pm, inPantry := pantryByKey[bm.Name]
			capPtr := resolveCapsule(pm.LabelCode, bm.Name)
			_, hasHaz := labguide.LookupChemicalHazard(bm.Name)
			if !inPantry && capPtr == nil && !hasHaz {
				continue
			}
			sev := "ok"
			switch pm.Status {
			case "expired":
				sev = "danger"
			case "near_expiry", "exhausted":
				sev = "warning"
			}
			if capPtr == nil && hasHaz {
				capPtr = &ReagentCapsuleInfo{Name: bm.Name}
			}
			out = append(out, inlineSemanticCue{
				Kind:        inlineCueReagent,
				LineIdx:     lnIdx,
				Start:       lnStart + bm.Start,
				End:         lnStart + bm.End,
				VisualStart: lnStart + bm.Start,
				VisualEnd:   lnStart + bm.End,
				Severity:    sev,
				ReagentName: bm.Name,
				PantryCode:  pm.LabelCode,
				Capsule:     capPtr,
			})
		}

		// 5. Fatal safety order rule alert (underlines trimmed prose of that line in danger)
		if al, hasFatal := fatalByLine[lnIdx]; hasFatal {
			lead := len(lnTxt) - len(strings.TrimLeft(lnTxt, " \t"))
			trail := len(lnTxt) - len(strings.TrimRight(lnTxt, " \t"))
			sOff := lnStart + lead
			eOff := lnStart + len(lnTxt) - trail
			if eOff > sOff {
				out = append(out, inlineSemanticCue{
					Kind:        inlineCueFatal,
					LineIdx:     lnIdx,
					Start:       sOff,
					End:         eOff,
					VisualStart: sOff,
					VisualEnd:   eOff,
					Severity:    "danger",
					Fatal:       al,
				})
			}
		}
	}
	return out
}

func hitTestInlineSemanticCue(cues []inlineSemanticCue, offset int) (inlineSemanticCue, bool) {
	var best inlineSemanticCue
	found := false
	bestLen := int(^uint(0) >> 1)
	bestRank := 0
	for _, c := range cues {
		if offset >= c.Start && offset <= c.End {
			spanLen := c.End - c.Start
			rank := inlineCueSeverityRank(c.Severity)
			if !found || spanLen < bestLen || (spanLen == bestLen && rank > bestRank) {
				best = c
				bestLen = spanLen
				bestRank = rank
				found = true
			}
		}
	}
	return best, found
}

func drawDashedUnderline(p *ui.Painter, x0, x1, y float32, c style.Color) {
	if x1 <= x0+1 {
		return
	}
	const dashW float32 = 3
	const gapW float32 = 2
	for x := x0; x < x1; x += dashW + gapW {
		w := dashW
		if x+w > x1 {
			w = x1 - x
		}
		p.Fill(ui.Rect{X: x, Y: y, W: w, H: 1}, c, 0)
	}
}

func drawSemanticCueUnderlines(p *ui.Painter, st *editor.State, tok theme.Tokens, bounds ui.Rect, cues []inlineSemanticCue) {
	if len(cues) == 0 || st == nil {
		return
	}
	// Deduplicate underlines per line by picking highest severity for overlapping visual segments.
	type drawSeg struct {
		x0, x1, y float32
		sev       string
	}
	var segs []drawSeg
	for _, cue := range cues {
		r0, ok0 := st.Rect(cue.VisualStart)
		r1, ok1 := st.Rect(cue.VisualEnd)
		if !ok0 || !ok1 {
			continue
		}
		if math.Abs(float64(r1.Y-r0.Y)) < 2 {
			y := float32(math.Round(float64(r0.Y + r0.H - 2)))
			if y < 0 || y > bounds.H {
				continue
			}
			segs = append(segs, drawSeg{x0: r0.X, x1: r1.X, y: y, sev: cue.Severity})
		} else {
			y0 := float32(math.Round(float64(r0.Y + r0.H - 2)))
			if y0 >= 0 && y0 <= bounds.H {
				segs = append(segs, drawSeg{x0: r0.X, x1: bounds.W - 2, y: y0, sev: cue.Severity})
			}
			y1 := float32(math.Round(float64(r1.Y + r1.H - 2)))
			if y1 >= 0 && y1 <= bounds.H {
				segs = append(segs, drawSeg{x0: st.TextX(), x1: r1.X, y: y1, sev: cue.Severity})
			}
		}
	}
	// Suppress lower-severity segments that overlap a higher-severity segment on the same visual row.
	for i, s := range segs {
		suppressed := false
		for j, other := range segs {
			if i == j {
				continue
			}
			if math.Abs(float64(s.y-other.y)) < 2 && s.x0 < other.x1 && s.x1 > other.x0 {
				if inlineCueSeverityRank(other.sev) > inlineCueSeverityRank(s.sev) {
					suppressed = true
					break
				}
				if inlineCueSeverityRank(other.sev) == inlineCueSeverityRank(s.sev) && j < i && other.x0 <= s.x0 && other.x1 >= s.x1 {
					suppressed = true
					break
				}
			}
		}
		if suppressed {
			continue
		}
		drawDashedUnderline(p, bounds.X+s.x0, bounds.X+s.x1, bounds.Y+s.y, inlineCueUnderlineColor(tok, s.sev))
	}
}

// renderInlineCueWhisperBar floats an ultra-thin (~28px) single-line passthrough bar strictly
// ABOVE the hovered line while Ctrl/Cmd is held, ensuring zero occlusion of rows below.
func renderInlineCueWhisperBar(
	tok theme.Tokens,
	barKey string,
	cue inlineSemanticCue,
	pantry []labguide.PantryStockSnapshot,
	lineTop float32,
	leftX float32,
) {
	text := inlineCueWhisperText(cue, pantry)
	if text == "" {
		return
	}
	barH := float32(tok.Spacing24) + float32(tok.Spacing4)
	topY := lineTop - barH - float32(tok.Spacing4)
	dotCol := tok.TextMuted.Alpha(0.65)
	switch cue.Severity {
	case "danger":
		dotCol = tok.Danger
	case "warning":
		dotCol = tok.Warning
	}
	if leftX < 0 {
		leftX = 0
	}
	ui.Row().Key("ctrl-whisper:"+barKey).
		IgnoreInput(true).
		Style(
			style.Position(style.Absolute),
			style.Top(topY),
			style.Left(leftX),
			style.Height(barH),
			style.MaxWidth(float32(tok.Spacing48)*11),
			style.Padding(0, float32(tok.Spacing8)),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Surface),
			style.BorderWidth(1),
			style.BorderColor(tok.Line1),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
			style.Shadow(style.BoxShadow{
				X:      0,
				Y:      float32(tok.Spacing4) / 2,
				Blur:   float32(tok.Spacing8),
				Spread: 0,
				Color:  tok.ShadowColor.Alpha(0.14),
			}),
		).
		Children(func() {
			ui.Row().Style(
				style.Width(float32(tok.Spacing4)+1),
				style.Height(float32(tok.Spacing4)+1),
				style.Radius(float32(tok.PillRadius)),
				style.Background(dotCol),
				style.NoShrink(true),
			)
			ui.Text(text).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.Text),
				style.FontFeatures("tnum"),
				style.SingleLine(true),
				style.Ellipsis("…"),
			)
		})
}

// lookupChemicalHazardForPreview resolves an optional calm L1 hazard notice for a Reagent
// Hover micro-preview card or relation preview card.
func lookupChemicalHazardForPreview(info ReagentCapsuleInfo, fallbackName string) (labguide.HazardInfo, bool) {
	candidates := []string{
		strings.TrimSpace(info.Name),
		strings.TrimSpace(fallbackName),
		strings.TrimSpace(info.CatalogNo),
		strings.TrimSpace(info.LabelCode),
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if h, ok := labguide.LookupChemicalHazard(c); ok {
			return h, true
		}
	}
	if notes := strings.TrimSpace(info.Notes); notes != "" {
		if hs := labguide.ScanLineHazards(notes); len(hs) > 0 {
			return hs[0], true
		}
	}
	return labguide.HazardInfo{}, false
}

func formatHazardNoticeText(h labguide.HazardInfo) string {
	if len(h.Tags) > 0 {
		return strings.Join(h.Tags, " · ")
	}
	return strings.TrimSpace(h.Note)
}

// parseFatalAlertsByStep scans docSource once via labguide.ScanFatalSafetyRules and groups
// triggered alerts by owning StepNode ID (alerts before/outside any step go into topAlerts).
func parseFatalAlertsByStep(docSource string, tree *StepTree) (topAlerts []labguide.FatalOrderAlert, byStep map[string][]labguide.FatalOrderAlert) {
	alerts := CachedScanFatalSafetyRules(docSource)
	if len(alerts) == 0 {
		return nil, nil
	}
	byStep = map[string][]labguide.FatalOrderAlert{}
	lineStarts := computeLineStartOffsets(docSource)
	for _, al := range alerts {
		off := 0
		if al.LineNum >= 1 && al.LineNum <= len(lineStarts) {
			off = lineStarts[al.LineNum-1]
		}
		ownerID := ""
		if tree != nil {
			for _, sn := range tree.Flat {
				if sn != nil && off >= sn.LineStart && off < sn.ScopeEnd {
					ownerID = sn.ID
				}
			}
		}
		if ownerID == "" {
			topAlerts = append(topAlerts, al)
		} else {
			byStep[ownerID] = append(byStep[ownerID], al)
		}
	}
	return topAlerts, byStep
}

func computeLineStartOffsets(s string) []int {
	starts := []int{0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func fatalRuleDismissKey(scopeKey, ruleID string) string {
	return scopeKey + "::" + ruleID
}

func (v *View) isFatalAlertDismissed(scopeKey, ruleID string) bool {
	if v == nil || v.dismissedFatalRules == nil {
		return false
	}
	return v.dismissedFatalRules[fatalRuleDismissKey(scopeKey, ruleID)]
}

func (v *View) dismissFatalAlert(scopeKey, ruleID string) {
	if v == nil {
		return
	}
	if v.dismissedFatalRules == nil {
		v.dismissedFatalRules = map[string]bool{}
	}
	v.dismissedFatalRules[fatalRuleDismissKey(scopeKey, ruleID)] = true
}

func (v *View) renderFatalAlertsBannerList(tok theme.Tokens, scopeKey string, alerts []labguide.FatalOrderAlert) {
	if v == nil || len(alerts) == 0 {
		return
	}
	if v.fatalBannerRevSig == nil {
		v.fatalBannerRevSig = ui.NewSignal(0)
	}
	ui.Dynamic(func() {
		_ = v.fatalBannerRevSig.Get()
		for _, al := range alerts {
			if v.isFatalAlertDismissed(scopeKey, al.RuleID) {
				continue
			}
			al := al
			msg := strings.TrimSpace(al.Title)
			if detail := strings.TrimSpace(al.Detail); detail != "" {
				msg = msg + " — " + detail
			}
			ui.Box().Key("fatal-banner:"+scopeKey+":"+al.RuleID).Style(style.Width(style.Fill)).Children(func() {
				labguide.RenderCriticalBanner(tok, msg, func() {
					v.dismissFatalAlert(scopeKey, al.RuleID)
					v.fatalBannerRevSig.Set(v.fatalBannerRevSig.Peek() + 1)
					v.invalidate()
				})
			})
			// Show at most one calm L3 banner per step/scope at a time.
			return
		}
	})
}

// renderInlineDilutionPopover renders a tiny floating 1-line volume stepper popover anchored
// to a legacy committed inline dilution token so the user can tweak final volume in place.
func (v *View) renderInlineDilutionPopover(
	tok theme.Tokens,
	anchor ui.Element,
	popKey string,
	tokenStr string,
	onApply func(newVol float64, newUnit string),
	onClose func(),
) {
	popOpenSig := ui.NewSignal(true)
	ui.Watch(popOpenSig.Get, func(open, _ bool) {
		if !open && onClose != nil {
			onClose()
		}
	})
	curVol, curUnit := parseDilutionTokenVolUnit(tokenStr)
	if v.dilutionVolDraft == "" {
		v.dilutionVolDraft = formatDilutionStepVol(curVol)
	}
	if v.dilutionUnitDraft == "" {
		v.dilutionUnitDraft = curUnit
	}
	volSig := ui.NewSignal(v.dilutionVolDraft)
	ui.Watch(volSig.Get, func(next, _ string) {
		v.dilutionVolDraft = next
	})
	unitVal := v.dilutionUnitDraft

	components.Popover(anchor, popOpenSig, func(panel ui.Element) {
		panel.Style(
			style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Surface),
			style.BorderWidth(1),
			style.BorderColor(tok.Line1),
			style.Shadow(style.BoxShadow{
				X:      0,
				Y:      float32(tok.Spacing4),
				Blur:   float32(tok.Spacing12),
				Spread: 0,
				Color:  tok.ShadowColor.Alpha(0.18),
			}),
		).Children(func() {
			ui.Row().Key("dil-pop:"+popKey).Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				minusBtn := ui.ButtonBase().Key("dil-minus:"+popKey).
					Style(
						style.Width(float32(tok.Spacing24)),
						style.Height(float32(tok.Spacing24)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Fill1),
						style.BorderWidth(1),
						style.BorderColor(tok.Line1),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Hover(style.Background(tok.GhostHover)),
					).Label("减少体积")
				minusBtn.Children(func() {
					ui.Icon(lucide.Minus()).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(tok.Text))
				})
				minusBtn.OnClick(func() {
					val, err := strconv.ParseFloat(strings.TrimSpace(v.dilutionVolDraft), 64)
					if err != nil || val <= 0 {
						val = curVol
					}
					step := dilutionVolStep(val)
					next := val - step
					if next <= 0 {
						next = step / 2
					}
					v.dilutionVolDraft = formatDilutionStepVol(next)
					if onApply != nil {
						onApply(next, unitVal)
					}
				})

				tb := components.TextBox(volSig, components.TextBoxOptions{Placeholder: "体积"})
				tb.Style(style.Width(float32(tok.Spacing48)))
				tb.OnSubmit(func() {
					val, err := strconv.ParseFloat(strings.TrimSpace(v.dilutionVolDraft), 64)
					if err == nil && val > 0 && onApply != nil {
						onApply(val, unitVal)
					}
					if onClose != nil {
						onClose()
					}
				})

				unitBtn := ui.ButtonBase().Key("dil-unit:"+popKey).
					Style(
						style.Height(float32(tok.Spacing24)),
						style.Padding(0, float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Fill1),
						style.BorderWidth(1),
						style.BorderColor(tok.Line1),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Hover(style.Background(tok.GhostHover)),
					).Label("切换体积单位")
				unitBtn.Children(func() {
					ui.Text(unitVal).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
				})
				unitBtn.OnClick(func() {
					nextUnit := cycleDilutionUnit(unitVal)
					v.dilutionUnitDraft = nextUnit
					val, err := strconv.ParseFloat(strings.TrimSpace(v.dilutionVolDraft), 64)
					if err != nil || val <= 0 {
						val = curVol
					}
					if onApply != nil {
						onApply(val, nextUnit)
					}
				})

				plusBtn := ui.ButtonBase().Key("dil-plus:"+popKey).
					Style(
						style.Width(float32(tok.Spacing24)),
						style.Height(float32(tok.Spacing24)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Fill1),
						style.BorderWidth(1),
						style.BorderColor(tok.Line1),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Hover(style.Background(tok.GhostHover)),
					).Label("增加体积")
				plusBtn.Children(func() {
					ui.Icon(lucide.Plus()).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(tok.Text))
				})
				plusBtn.OnClick(func() {
					val, err := strconv.ParseFloat(strings.TrimSpace(v.dilutionVolDraft), 64)
					if err != nil || val <= 0 {
						val = curVol
					}
					next := val + dilutionVolStep(val)
					v.dilutionVolDraft = formatDilutionStepVol(next)
					if onApply != nil {
						onApply(next, unitVal)
					}
				})

				applyBtn := components.Button("应用", components.ButtonGhost)
				applyBtn.OnClick(func() {
					val, err := strconv.ParseFloat(strings.TrimSpace(v.dilutionVolDraft), 64)
					if err == nil && val > 0 && onApply != nil {
						onApply(val, unitVal)
					}
					if onClose != nil {
						onClose()
					}
				})
			})
		})
	})
}

// Keep unicode import check clean across build tags.
var _ = unicode.IsLetter
