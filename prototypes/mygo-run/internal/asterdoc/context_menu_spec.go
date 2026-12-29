package asterdoc

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labguide"
	"asterlab-mygo-prototype/internal/theme"
)

// ContextHitKind classifies the mutually exclusive editor surface target for right-click menus (FE-2026-001).
type ContextHitKind uint8

const (
	HitBlankCanvas ContextHitKind = iota // BottomPadding or empty canvas (strictly isolated from <step>)
	HitBlankProse                        // Normal prose without an active selection
	HitSelection                         // Non-empty text selection containing the click point
	HitStep                              // Strictly within a <step> visual vertical band AND [OpenTagStart, CloseTagEnd)
	HitTableCell                         // Inside a GFM table cell (Row, Col)
	HitMath                              // Inside an inline $...$ or block $$...$$ math span
	HitMermaid                           // Inside a ```mermaid rendered block
	HitLink                              // Inside a [[wikilink]] / [text](url) / paper:// link
)

// StepRailGeom records the rendered vertical geometry and byte span of a <step> block for dual verification.
type StepRailGeom struct {
	StepID       string
	TopY         float32
	BottomY      float32
	OpenTagStart int
	CloseTagEnd  int
}

// TableHitGeom describes a pointer hit inside an active GFM table cell.
type TableHitGeom struct {
	TableKey string
	Row      int
	Col      int
	Rect     ui.Rect
}

// BlockHitGeom describes a pointer hit inside a rendered math or mermaid block.
type BlockHitGeom struct {
	Kind        ContextHitKind
	Key         string
	Rect        ui.Rect
	StartOffset int
	EndOffset   int
	IsBlockMath bool
	RawText     string
}

// ContextHitInput supplies geometry, selection, and parsed document metadata to ResolveContextHit.
// Notice hoveredStepID is intentionally absent: menu resolution never reads stale hover state.
type ContextHitInput struct {
	Source           string
	DocOffset        int // Byte offset of Source inside the full document (0 when Source is the full document)
	ClickPt          ui.Point
	TextBottom       float32 // Bottom Y of rendered text; ClickPt.Y > TextBottom forces HitBlankCanvas
	HasClickOffset   bool
	ClickOffset      int // Byte offset inside Source resolved via editor.State.OffsetAt
	SelStart         int // Selection anchor/start byte offset inside Source
	SelEnd           int // Selection head/end byte offset inside Source
	ClickInSelection bool
	StepTree         *StepTree
	StepRails        []StepRailGeom
	TableHit         *TableHitGeom
	MermaidHit       *BlockHitGeom
	MathHit          *BlockHitGeom
	Pantry           []labguide.PantryStockSnapshot
	Composing        bool
}

// DilutionContextMatch captures a high-confidence inline dilution/concentration match for Zone 1 promotion.
type DilutionContextMatch struct {
	Suggestion           labguide.InlineCalcSuggestion
	ReagentDisplay       string // Recognized reagent/batch name, or "通用稀释"
	IsGenericDilution    bool
	UsedSameLineLeftScan bool
	OriginalSelection    string
	ReplaceStart         int // Byte offset inside Source
	ReplaceEnd           int // Byte offset inside Source
	CopyRecipeText       string
}

// ContextHit holds the resolved, dual-verified editor context menu target.
type ContextHit struct {
	Kind               ContextHitKind
	ClickPt            ui.Point
	ByteOffset         int
	SelStart           int
	SelEnd             int
	SelectedText       string
	StepID             string // Non-empty only when dual-verified inside a <step>
	TableKey           string
	TableRow           int
	TableCol           int
	LinkTarget         string
	LinkAlias          string
	LinkHeading        string
	LinkIsWiki         bool
	MathIsBlock        bool
	MathRaw            string
	MermaidKey         string
	MermaidRaw         string
	HasDilution        bool
	Dilution           *DilutionContextMatch
	HasTSV             bool
	TSVMarkdown        string
	FormatBoldActive   bool
	FormatItalicActive bool
	FormatMarkActive   bool
	FormatMathActive   bool
}

var (
	reCtxMenuBareRatio    = regexp.MustCompile(`(?i)^1\s*[:：]\s*\d+(?:\.\d+)?\s+\d+(?:\.\d+)?\s*(?:nL|μL|uL|µL|mL|L|纳升|微升|毫升|升)\s*$`)
	reCtxMenuBareFold     = regexp.MustCompile(`(?i)^\d+(?:\.\d+)?\s*[xX×]\s+\d+(?:\.\d+)?\s*(?:nL|μL|uL|µL|mL|L|纳升|微升|毫升|升)\s*$`)
	reCtxMenuBareMassConc = regexp.MustCompile(`(?i)^\d+(?:\.\d+)?\s*(?:ng/μL|ng/uL|ng/µL|μg/μL|ug/μL|µg/µL|μg/uL|mg/μL|mg/uL|ng/mL|μg/mL|ug/mL|µg/mL|mg/mL|g/L|mg/L|μg/L|ug/L)\s+\d+(?:\.\d+)?\s*(?:nL|μL|uL|µL|mL|L|纳升|微升|毫升|升)\s*$`)
	reCtxMenuBareMolar    = regexp.MustCompile(`(?i)^\d+(?:\.\d+)?\s*(?:pM|nM|μM|uM|µM|mM|(?-i:M)|mol/L|mmol/L|μmol/L|nmol/L)\s+\d+(?:\.\d+)?\s*(?:nL|μL|uL|µL|mL|L|纳升|微升|毫升|升)\s*$`)
	reCtxMenuBarePct      = regexp.MustCompile(`(?i)^\d+(?:\.\d+)?\s*%(?:\s*\(?\s*(?:w/w|v/v|w/v)\s*\)?)?\s+\d+(?:\.\d+)?\s*(?:nL|μL|uL|µL|mL|L|mg|g|kg)\s*$`)
	reCtxMenuWordToken    = regexp.MustCompile(`@?[\p{L}\p{N}_][\p{L}\p{N}_\-+.]*`)
	reCtxMenuWikiLink     = regexp.MustCompile(`\[\[([^\]\r\n]+)\]\]`)
	reCtxMenuMDLink       = regexp.MustCompile(`\[([^\]\r\n]+)\]\(([^)\s\r\n]+)\)`)
	reCtxMenuPaperURI     = regexp.MustCompile(`paper://[^\s)\]>"']+`)
	reCtxMenuBlockMath    = regexp.MustCompile(`(?s)\$\$(.+?)\$\$`)
	reCtxMenuInlineMath   = regexp.MustCompile(`\$([^$\r\n]+?)\$`)
)

// ResolveContextHit performs geometry + byte-offset dual verification to resolve the right-click target.
// Iron rules enforced:
//  1. ClickPt.Y > TextBottom (BottomPadding) ALWAYS returns HitBlankCanvas with empty StepID.
//  2. HitStep requires BOTH visual vertical containment [rail.TopY, rail.BottomY] AND half-open
//     byte containment [OpenTagStart, CloseTagEnd). Never reads stale hoveredStepID.
//  3. Active selection is preserved only when ClickInSelection is true; clicking outside resolves
//     at ClickOffset instead.
func ResolveContextHit(in ContextHitInput) ContextHit {
	hit := ContextHit{
		Kind:       HitBlankCanvas,
		ClickPt:    in.ClickPt,
		ByteOffset: in.ClickOffset,
	}

	// Rule 1: BottomPadding / below-text canvas is strictly isolated from <step> and objects.
	if in.TextBottom > 0 && in.ClickPt.Y > in.TextBottom {
		hit.Kind = HitBlankCanvas
		hit.StepID = ""
		return hit
	}

	// Explicit rendered block / widget hits take precedence when the click point is inside their rect.
	if in.MermaidHit != nil && rectContainsOrEmpty(in.MermaidHit.Rect, in.ClickPt) {
		hit.Kind = HitMermaid
		hit.MermaidKey = in.MermaidHit.Key
		hit.MermaidRaw = in.MermaidHit.RawText
		hit.ByteOffset = in.MermaidHit.StartOffset
		return hit
	}
	if in.TableHit != nil && rectContainsOrEmpty(in.TableHit.Rect, in.ClickPt) {
		hit.Kind = HitTableCell
		hit.TableKey = in.TableHit.TableKey
		hit.TableRow = in.TableHit.Row
		hit.TableCol = in.TableHit.Col
		return hit
	}
	if in.MathHit != nil && rectContainsOrEmpty(in.MathHit.Rect, in.ClickPt) {
		hit.Kind = HitMath
		hit.MathIsBlock = in.MathHit.IsBlockMath
		hit.MathRaw = in.MathHit.RawText
		hit.ByteOffset = in.MathHit.StartOffset
		return hit
	}

	// Normalize selection bounds inside Source.
	selLo, selHi := normalizeRange(in.SelStart, in.SelEnd, len(in.Source))

	// Dual-verified step containment (never uses hoveredStepID).
	verifiedStepID := resolveDualVerifiedStepID(in)

	// Rule 3: Preserve selection when click falls inside selection; otherwise fall through to click point.
	if selLo < selHi && in.ClickInSelection {
		selText := in.Source[selLo:selHi]
		hit.Kind = HitSelection
		hit.SelStart = selLo
		hit.SelEnd = selHi
		hit.SelectedText = selText
		hit.StepID = verifiedStepID
		hit.FormatBoldActive, hit.FormatItalicActive, hit.FormatMarkActive, hit.FormatMathActive = detectSelectionFormats(in.Source, selLo, selHi)

		if dm, ok := ResolveDilutionForSelection(in.Source, selLo, selHi, in.Pantry); ok {
			hit.HasDilution = true
			hit.Dilution = dm
		}
		if tbl, ok := DetectTSVToMarkdownTable(selText); ok {
			hit.HasTSV = true
			hit.TSVMarkdown = tbl
		}
		return hit
	}

	if !in.HasClickOffset || len(in.Source) == 0 {
		if strings.TrimSpace(in.Source) == "" {
			hit.Kind = HitBlankCanvas
			return hit
		}
		if verifiedStepID != "" {
			hit.Kind = HitStep
			hit.StepID = verifiedStepID
			return hit
		}
		hit.Kind = HitBlankProse
		return hit
	}

	off := clampInt(in.ClickOffset, 0, len(in.Source))
	hit.ByteOffset = off

	// Check inline / block math spans at click offset.
	if mathRaw, isBlock, ok := findMathSpanAtOffset(in.Source, off); ok {
		hit.Kind = HitMath
		hit.MathIsBlock = isBlock
		hit.MathRaw = mathRaw
		hit.StepID = verifiedStepID
		return hit
	}

	// Check [[wikilink]], [text](url), or paper:// at click offset.
	if target, heading, alias, isWiki, ok := findLinkSpanAtOffset(in.Source, off); ok {
		hit.Kind = HitLink
		hit.LinkTarget = target
		hit.LinkHeading = heading
		hit.LinkAlias = alias
		hit.LinkIsWiki = isWiki
		hit.StepID = verifiedStepID
		return hit
	}

	// Check dual-verified <step> containment.
	if verifiedStepID != "" {
		hit.Kind = HitStep
		hit.StepID = verifiedStepID
		return hit
	}

	if strings.TrimSpace(in.Source) == "" {
		hit.Kind = HitBlankCanvas
		return hit
	}
	hit.Kind = HitBlankProse
	return hit
}

func rectContainsOrEmpty(r ui.Rect, p ui.Point) bool {
	if r.W <= 0 && r.H <= 0 {
		return true
	}
	return r.Contains(p)
}

func normalizeRange(a, b, maxLen int) (int, int) {
	if a > b {
		a, b = b, a
	}
	a = clampInt(a, 0, maxLen)
	b = clampInt(b, 0, maxLen)
	return a, b
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// resolveDualVerifiedStepID enforces BOTH visual vertical range AND half-open byte span [OpenTagStart, CloseTagEnd).
func resolveDualVerifiedStepID(in ContextHitInput) string {
	if !in.HasClickOffset {
		return ""
	}
	docOff := in.DocOffset + in.ClickOffset

	// Check rails first if provided: visual Y must fall inside [TopY, BottomY] AND docOff in [OpenTagStart, CloseTagEnd).
	if len(in.StepRails) > 0 {
		for _, r := range in.StepRails {
			if r.StepID == "" {
				continue
			}
			if in.ClickPt.Y < r.TopY || in.ClickPt.Y > r.BottomY {
				continue
			}
			openStart, closeEnd := r.OpenTagStart, r.CloseTagEnd
			if closeEnd <= openStart && in.StepTree != nil {
				if sn := in.StepTree.ByID[r.StepID]; sn != nil && sn.IsStepTag {
					openStart, closeEnd = sn.OpenTagStart, sn.CloseTagEnd
				}
			}
			if closeEnd > openStart && docOff >= openStart && docOff < closeEnd {
				return r.StepID
			}
		}
		// Rails were provided and click failed geometric+offset verification: strictly reject.
		return ""
	}

	// Fallback when caller has no rail geometry (pure text tests): still enforce strict half-open byte span.
	if in.StepTree == nil {
		return ""
	}
	ow := StepOwnerAtOffset(in.StepTree, docOff)
	if ow == nil || !ow.IsStepTag {
		return ""
	}
	if docOff >= ow.OpenTagStart && docOff < ow.CloseTagEnd {
		return ow.ID
	}
	return ""
}

func detectSelectionFormats(src string, lo, hi int) (bold, italic, mark, mathActive bool) {
	sel := src[lo:hi]
	trim := strings.TrimSpace(sel)
	hasWrap := func(delim string) bool {
		if len(trim) > 2*len(delim) && strings.HasPrefix(trim, delim) && strings.HasSuffix(trim, delim) {
			return true
		}
		if lo >= len(delim) && hi+len(delim) <= len(src) && src[lo-len(delim):lo] == delim && src[hi:hi+len(delim)] == delim {
			return true
		}
		return false
	}
	bold = hasWrap("**")
	mark = hasWrap("==")
	mathActive = hasWrap("$")
	if !bold {
		italic = hasWrap("*")
	}
	return bold, italic, mark, mathActive
}

func findMathSpanAtOffset(src string, off int) (raw string, isBlock bool, ok bool) {
	for _, m := range reCtxMenuBlockMath.FindAllStringSubmatchIndex(src, -1) {
		if off >= m[0] && off < m[1] {
			return src[m[0]:m[1]], true, true
		}
	}
	for _, m := range reCtxMenuInlineMath.FindAllStringSubmatchIndex(src, -1) {
		if off >= m[0] && off < m[1] {
			// Skip $$ delimiters already handled above.
			if m[0] > 0 && src[m[0]-1] == '$' {
				continue
			}
			if m[1] < len(src) && src[m[1]] == '$' {
				continue
			}
			return src[m[0]:m[1]], false, true
		}
	}
	return "", false, false
}

func findLinkSpanAtOffset(src string, off int) (target, heading, alias string, isWiki bool, ok bool) {
	for _, m := range reCtxMenuWikiLink.FindAllStringSubmatchIndex(src, -1) {
		if off >= m[0] && off < m[1] {
			inner := src[m[2]:m[3]]
			t, h, a := ParseWikiLinkTarget(inner)
			return t, h, a, true, true
		}
	}
	for _, m := range reCtxMenuMDLink.FindAllStringSubmatchIndex(src, -1) {
		if off >= m[0] && off < m[1] {
			return strings.TrimSpace(src[m[4]:m[5]]), "", strings.TrimSpace(src[m[2]:m[3]]), false, true
		}
	}
	for _, m := range reCtxMenuPaperURI.FindAllStringIndex(src, -1) {
		if off >= m[0] && off < m[1] {
			u := strings.TrimSpace(src[m[0]:m[1]])
			return u, "", u, false, true
		}
	}
	return "", "", "", false, false
}

// ResolveDilutionForSelection implements the FE-2026-001 §2.1 zero-guessing dilution recognition rule:
//  1. Parse the selection itself first (self-contained reagent + concentration + volume).
//  2. If selection only has numeric parameters (e.g. "1:1000 5 mL", "50 mg/mL 10 mL", "10 mM 5 mL"),
//     scan LEFT on the SAME LINE ONLY for the nearest @reagent or known reagent token (NEVER cross lines).
//  3. If no reagent exists on the same line, ratio/fold/mass-conc still returns an honest generic recipe
//     ("通用稀释") and molarity returns an honest needs_info state for the user to fill MW inside the card.
func ResolveDilutionForSelection(src string, selStart, selEnd int, pantry []labguide.PantryStockSnapshot) (*DilutionContextMatch, bool) {
	lo, hi := normalizeRange(selStart, selEnd, len(src))
	if lo >= hi {
		return nil, false
	}
	rawSel := src[lo:hi]
	trimmed := strings.TrimSpace(rawSel)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n") {
		return nil, false
	}

	// Step 1: Try parsing the selected text directly.
	if sug, ok := labguide.SuggestInlineCalcWithPantry(trimmed, pantry); ok {
		ref := strings.TrimSpace(sug.ReagentRef)
		// If selection is pure numeric fold (e.g. "10X 500 mL") with no reagent ref, check same-line left scan first.
		if ref != "" {
			return buildDilutionMatch(sug, ref, false, false, rawSel, lo, hi), true
		}
		if leftToken := findSameLineLeftReagent(src, lo, pantry); leftToken != "" {
			if sug2, ok2 := labguide.SuggestInlineCalcWithPantry(leftToken+" "+trimmed, pantry); ok2 {
				ref2 := firstNonEmpty(strings.TrimSpace(sug2.ReagentRef), leftToken)
				return buildDilutionMatch(sug2, ref2, false, true, rawSel, lo, hi), true
			}
		}
		return buildDilutionMatch(sug, "通用稀释", true, false, rawSel, lo, hi), true
	}

	// Step 2: Same-line left scan ONLY (strictly bounded by the current line's '\n').
	if leftToken := findSameLineLeftReagent(src, lo, pantry); leftToken != "" {
		if sug, ok := labguide.SuggestInlineCalcWithPantry(leftToken+" "+trimmed, pantry); ok {
			ref := firstNonEmpty(strings.TrimSpace(sug.ReagentRef), leftToken)
			return buildDilutionMatch(sug, ref, false, true, rawSel, lo, hi), true
		}
	}

	// Step 3: Generic fallback for pure numeric ratio / fold / mass-conc / molar / pct without reagent on same line.
	if isBareNumericDilutionExpr(trimmed) {
		if sug, ok := labguide.SuggestInlineCalcWithPantry("通用稀释 "+trimmed, pantry); ok {
			sug.ReagentRef = "通用稀释"
			return buildDilutionMatch(sug, "通用稀释", true, false, rawSel, lo, hi), true
		}
	}

	return nil, false
}

func isBareNumericDilutionExpr(trimmed string) bool {
	return reCtxMenuBareRatio.MatchString(trimmed) ||
		reCtxMenuBareFold.MatchString(trimmed) ||
		reCtxMenuBareMassConc.MatchString(trimmed) ||
		reCtxMenuBareMolar.MatchString(trimmed) ||
		reCtxMenuBarePct.MatchString(trimmed)
}

// findSameLineLeftReagent scans strictly backward within the same line before byte offset selStart.
// Priority: nearest @reagent mention > nearest Pantry/builtin chemical reagent name on the same line.
// Never crosses a newline boundary.
func findSameLineLeftReagent(src string, selStart int, pantry []labguide.PantryStockSnapshot) string {
	if selStart <= 0 || selStart > len(src) {
		return ""
	}
	lineStart := strings.LastIndexByte(src[:selStart], '\n') + 1
	left := strings.TrimRight(src[lineStart:selStart], " \t")
	if left == "" {
		return ""
	}

	// Restrict to the active clause (after the last sentence delimiter on the same line).
	if cut := strings.LastIndexAny(left, "。；;"); cut >= 0 {
		_, rLen := utf8.DecodeRuneInString(left[cut:])
		left = strings.TrimSpace(left[cut+rLen:])
		if left == "" {
			return ""
		}
	}

	// 1. Prefer the nearest @reagent token on the same line.
	if matches := findBareAtReagentMatches(left, nil); len(matches) > 0 {
		last := matches[len(matches)-1]
		return "@" + last.Name
	}

	// 2. Otherwise inspect tokens from right to left on the same line for Pantry or built-in chemicals.
	words := reCtxMenuWordToken.FindAllString(left, -1)
	for i := len(words) - 1; i >= 0; i-- {
		w := strings.TrimSpace(words[i])
		if w == "" {
			continue
		}
		if strings.HasPrefix(w, "@") {
			return w
		}
		if _, ok := findPantrySnapshotForName(pantry, w); ok {
			return w
		}
		if _, ok := labguide.LookupChemProperty(w); ok {
			return w
		}
	}
	return ""
}

func buildDilutionMatch(
	sug labguide.InlineCalcSuggestion,
	reagentDisplay string,
	isGeneric bool,
	usedLeftScan bool,
	origSel string,
	selStart, selEnd int,
) *DilutionContextMatch {
	if isGeneric || usedLeftScan {
		// Clean inline token so generic or same-line-left-scan write-back does not duplicate the reagent prefix.
		if idx := strings.IndexByte(sug.InlineToken, '['); idx >= 0 {
			sug.InlineToken = strings.TrimSpace(sug.InlineToken[idx:])
		}
	}
	recipe := formatDilutionCopyRecipe(reagentDisplay, sug)
	return &DilutionContextMatch{
		Suggestion:           sug,
		ReagentDisplay:       reagentDisplay,
		IsGenericDilution:    isGeneric,
		UsedSameLineLeftScan: usedLeftScan,
		OriginalSelection:    origSel,
		ReplaceStart:         selStart,
		ReplaceEnd:           selEnd,
		CopyRecipeText:       recipe,
	}
}

func formatDilutionCopyRecipe(reagent string, sug labguide.InlineCalcSuggestion) string {
	action := inlineCalcPrimaryAction(sug)
	if reagent != "" && reagent != "通用稀释" {
		return fmt.Sprintf("%s：%s", reagent, action)
	}
	return action
}

// DetectTSVToMarkdownTable checks whether selected text has >= 2 lines with consistent Tab or comma
// separation (>= 2 columns) and returns a neatly aligned GFM pipe table.
func DetectTSVToMarkdownTable(selected string) (string, bool) {
	rawLines := strings.Split(strings.ReplaceAll(selected, "\r\n", "\n"), "\n")
	var lines []string
	for _, ln := range rawLines {
		if strings.TrimSpace(ln) != "" {
			lines = append(lines, ln)
		}
	}
	if len(lines) < 2 {
		return "", false
	}

	// Prefer Tab delimiter if header + >=2 lines contain Tab; otherwise try comma.
	countWith := func(r rune) int {
		n := 0
		for _, ln := range lines {
			if strings.ContainsRune(ln, r) {
				n++
			}
		}
		return n
	}
	delim := ""
	if strings.ContainsRune(lines[0], '\t') && countWith('\t') >= 2 && countWith('\t')*2 >= len(lines) {
		delim = "\t"
	} else if strings.ContainsRune(lines[0], ',') && countWith(',') >= 2 && countWith(',')*2 >= len(lines) {
		delim = ","
	}
	if delim == "" {
		return "", false
	}

	rows := make([][]string, len(lines))
	maxCols := 0
	for i, ln := range lines {
		parts := strings.Split(ln, delim)
		row := make([]string, len(parts))
		for j, p := range parts {
			cell := strings.TrimSpace(p)
			cell = strings.ReplaceAll(cell, "|", `\|`)
			row[j] = cell
		}
		rows[i] = row
		if len(row) > maxCols {
			maxCols = len(row)
		}
	}
	if maxCols < 2 {
		return "", false
	}

	colW := make([]int, maxCols)
	for i := range rows {
		for len(rows[i]) < maxCols {
			rows[i] = append(rows[i], "")
		}
		for j, cell := range rows[i] {
			w := utf8.RuneCountInString(cell)
			if w < 3 {
				w = 3
			}
			if w > colW[j] {
				colW[j] = w
			}
		}
	}

	var b strings.Builder
	writeRow := func(r []string) {
		b.WriteString("|")
		for j, cell := range r {
			pad := colW[j] - utf8.RuneCountInString(cell)
			if pad < 0 {
				pad = 0
			}
			b.WriteByte(' ')
			b.WriteString(cell)
			b.WriteString(strings.Repeat(" ", pad))
			b.WriteString(" |")
		}
	}

	writeRow(rows[0])
	b.WriteByte('\n')
	b.WriteString("|")
	for j := 0; j < maxCols; j++ {
		b.WriteByte(' ')
		b.WriteString(strings.Repeat("-", colW[j]))
		b.WriteString(" |")
	}
	for i := 1; i < len(rows); i++ {
		b.WriteByte('\n')
		writeRow(rows[i])
	}
	return b.String(), true
}

// EditorMenuState carries live UI/editor state queried while assembling the context menu.
type EditorMenuState struct {
	ReadOnly     bool
	HasClipboard bool
	CanUndo      bool
	CanRedo      bool
	Composing    bool
	StepMode     ActionKind
}

// EditorMenuActions wires concrete editor operations invoked by BuildEditorContextMenu.
// Nil callbacks degrade gracefully to disabled items or no-ops so callers can wire incrementally.
type EditorMenuActions struct {
	// Core edit & quick-strip actions
	OnCut            func()
	OnCopy           func()
	OnPaste          func()
	OnPastePlainText func()
	OnSelectAll      func()
	OnUndo           func()
	OnRedo           func()
	OnToggleBold     func()
	OnToggleItalic   func()
	OnToggleHighlight func()
	OnToggleMath     func()

	// Zone 1 high-confidence scientific smart actions
	OnOpenDilutionCalc func(match *DilutionContextMatch)
	OnConvertToTable   func(gfmTable string)

	// Insert submenu (blank prose / blank canvas)
	OnInsertBlock func(kind string) // "step"|"table"|"math"|"mermaid"|"plate"|"group_table"|"data_table"|"calculator"|"timer"

	// Convert submenu (selection)
	OnConvertSelection func(target string) // "step"|"todo"|"callout"|"footnote"|"wikilink"

	// Copy-as submenu (selection)
	OnCopyAs func(format string) // "plain"|"latex"|"link"

	// Ask AsterNous submenu (selection / math)
	OnAskNous func(promptKind string) // "explain"|"verify"|"polish"|"derive"

	// Step actions
	OnStepSchedule   func(stepID string)
	OnStepToggleMode func(stepID string)
	OnStepUnwrap     func(stepID string)

	// GFM Table actions
	OnTableInsertRowAbove func(tableKey string, row int)
	OnTableInsertRowBelow func(tableKey string, row int)
	OnTableDeleteRow      func(tableKey string, row int)
	OnTableInsertColLeft  func(tableKey string, col int)
	OnTableInsertColRight func(tableKey string, col int)
	OnTableAlignCol       func(tableKey string, col int, align string) // "left"|"center"|"right"
	OnTableSortCol        func(tableKey string, col int, asc bool)
	OnTableDeleteCol      func(tableKey string, col int)
	OnTableCopyTSV        func(tableKey string)
	OnTableEditSource     func(tableKey string)

	// Math actions
	OnMathEditSource  func(raw string)
	OnMathCopyLaTeX   func(raw string)
	OnMathToggleStyle func(raw string, currentlyBlock bool)

	// Mermaid actions
	OnMermaidCopyPNG        func(key string)
	OnMermaidCopySVG        func(key string)
	OnMermaidZoom           func(key string)
	OnMermaidEditSource     func(key string)
	OnMermaidCopySource     func(key string)
	OnMermaidConvertToImage func(key string)
	OnMermaidDelete         func(key string)

	// Link / wikilink actions
	OnLinkOpen       func(target, heading string, isWiki bool)
	OnLinkOpenNewTab func(target, heading string, isWiki bool)
	OnLinkCopy       func(target, heading string, isWiki bool)
	OnLinkUnlink     func(hit ContextHit)
}

func shortcutTooltip(label string, mods ui.Modifiers, key ui.Key) string {
	sc := ui.ShortcutText(mods, key)
	if sc == "" {
		return label
	}
	return label + " " + sc
}

// BuildEditorContextMenu populates an AsterUI craft.Menu according to FE-2026-001's 7+1 context matrix.
// All shortcuts use MyGo's native ui.ShortcutText; labels are strictly 2–4 character short verbs with
// zero parenthetical clutter and zero legacy terminology.
func BuildEditorContextMenu(m *asterMenu, hit ContextHit, state EditorMenuState, act EditorMenuActions) {
	if m == nil {
		return
	}

	// Case 8: Read-only mode (Run / Sealed) — strictly hide all mutating items.
	if state.ReadOnly {
		buildReadOnlyContextMenu(m, hit, act)
		return
	}

	switch hit.Kind {
	case HitBlankCanvas, HitBlankProse:
		buildBlankQuickStrip(m, state, act)
		buildBlankBodyItems(m, state, act)

	case HitSelection:
		buildSelectionQuickStrip(m, hit, act)
		if hit.StepID != "" {
			buildStepZone1Items(m, hit.StepID, act)
			m.Separator()
		}
		buildSelectionSmartZone1(m, hit, act)
		buildSelectionZone2(m, act)

	case HitStep:
		buildBlankQuickStrip(m, state, act)
		buildStepZone1Items(m, hit.StepID, act)
		m.Separator()
		buildBlankBodyItems(m, state, act)

	case HitTableCell:
		if hit.SelectedText != "" {
			buildSelectionQuickStrip(m, hit, act)
		} else {
			buildBlankQuickStrip(m, state, act)
		}
		buildTableMenuItems(m, hit, act)

	case HitMath:
		raw := hit.MathRaw
		isBlk := hit.MathIsBlock
		m.QuickStrip(
			craft.QuickAction{
				Icon:     lucide.Scissors(),
				Label:    "剪切",
				Tooltip:  shortcutTooltip("剪切", ui.Cmd, ui.KeyX),
				Disabled: act.OnCut == nil,
				OnClick:  act.OnCut,
			},
			craft.QuickAction{
				Icon:     lucide.Copy(),
				Label:    "复制",
				Tooltip:  shortcutTooltip("复制", ui.Cmd, ui.KeyC),
				Disabled: act.OnCopy == nil,
				OnClick:  act.OnCopy,
			},
			craft.QuickAction{
				Icon:     lucide.Code(),
				Label:    "编辑源码",
				Tooltip:  "编辑源码",
				Disabled: act.OnMathEditSource == nil,
				OnClick: func() {
					if act.OnMathEditSource != nil {
						act.OnMathEditSource(raw)
					}
				},
			},
		)
		m.Item("复制 LaTeX").Disabled(act.OnMathCopyLaTeX == nil).OnClick(func() {
			if act.OnMathCopyLaTeX != nil {
				act.OnMathCopyLaTeX(raw)
			}
		})
		m.Item("行内 / 块级切换").Disabled(act.OnMathToggleStyle == nil).OnClick(func() {
			if act.OnMathToggleStyle != nil {
				act.OnMathToggleStyle(raw, isBlk)
			}
		})
		m.Separator()
		m.Submenu("问 AsterNous", func(sub *asterMenu) {
			sub.Item("解释").Disabled(act.OnAskNous == nil).OnClick(func() {
				if act.OnAskNous != nil {
					act.OnAskNous("explain")
				}
			})
			sub.Item("推导").Disabled(act.OnAskNous == nil).OnClick(func() {
				if act.OnAskNous != nil {
					act.OnAskNous("derive")
				}
			})
		})

	case HitMermaid:
		key := hit.MermaidKey
		m.QuickStrip(
			craft.QuickAction{
				Icon:     lucide.Image(),
				Label:    "复制 PNG",
				Tooltip:  "复制 PNG",
				Disabled: act.OnMermaidCopyPNG == nil,
				OnClick: func() {
					if act.OnMermaidCopyPNG != nil {
						act.OnMermaidCopyPNG(key)
					}
				},
			},
			craft.QuickAction{
				Icon:     lucide.FileCode(),
				Label:    "复制 SVG",
				Tooltip:  "复制 SVG",
				Disabled: act.OnMermaidCopySVG == nil,
				OnClick: func() {
					if act.OnMermaidCopySVG != nil {
						act.OnMermaidCopySVG(key)
					}
				},
			},
			craft.QuickAction{
				Icon:     lucide.ZoomIn(),
				Label:    "放大",
				Tooltip:  "放大",
				Disabled: act.OnMermaidZoom == nil,
				OnClick: func() {
					if act.OnMermaidZoom != nil {
						act.OnMermaidZoom(key)
					}
				},
			},
			craft.QuickAction{
				Icon:     lucide.Code(),
				Label:    "编辑源码",
				Tooltip:  "编辑源码",
				Disabled: act.OnMermaidEditSource == nil,
				OnClick: func() {
					if act.OnMermaidEditSource != nil {
						act.OnMermaidEditSource(key)
					}
				},
			},
		)
		m.Item("复制源码").Disabled(act.OnMermaidCopySource == nil).OnClick(func() {
			if act.OnMermaidCopySource != nil {
				act.OnMermaidCopySource(key)
			}
		})
		m.Item("转为图片附件").Disabled(act.OnMermaidConvertToImage == nil).OnClick(func() {
			if act.OnMermaidConvertToImage != nil {
				act.OnMermaidConvertToImage(key)
			}
		})
		m.Item("删除图块").Danger().Disabled(act.OnMermaidDelete == nil).OnClick(func() {
			if act.OnMermaidDelete != nil {
				act.OnMermaidDelete(key)
			}
		})

	case HitLink:
		tgt, hdg, isWiki := hit.LinkTarget, hit.LinkHeading, hit.LinkIsWiki
		m.QuickStrip(
			craft.QuickAction{
				Icon:     lucide.ExternalLink(),
				Label:    "打开",
				Tooltip:  "打开",
				Disabled: act.OnLinkOpen == nil,
				OnClick: func() {
					if act.OnLinkOpen != nil {
						act.OnLinkOpen(tgt, hdg, isWiki)
					}
				},
			},
			craft.QuickAction{
				Icon:     lucide.Link(),
				Label:    "复制链接",
				Tooltip:  "复制链接",
				Disabled: act.OnLinkCopy == nil,
				OnClick: func() {
					if act.OnLinkCopy != nil {
						act.OnLinkCopy(tgt, hdg, isWiki)
					}
				},
			},
		)
		m.Item("在新标签打开").Disabled(act.OnLinkOpenNewTab == nil).OnClick(func() {
			if act.OnLinkOpenNewTab != nil {
				act.OnLinkOpenNewTab(tgt, hdg, isWiki)
			}
		})
		m.Item("取消链接").Disabled(act.OnLinkUnlink == nil).OnClick(func() {
			if act.OnLinkUnlink != nil {
				act.OnLinkUnlink(hit)
			}
		})
		m.Separator()
		buildBlankBodyItems(m, state, act)
	}
}

func buildReadOnlyContextMenu(m *asterMenu, hit ContextHit, act EditorMenuActions) {
	m.QuickStrip(
		craft.QuickAction{
			Icon:     lucide.Copy(),
			Label:    "复制",
			Tooltip:  shortcutTooltip("复制", ui.Cmd, ui.KeyC),
			Disabled: act.OnCopy == nil,
			OnClick:  act.OnCopy,
		},
		craft.QuickAction{
			Icon:     lucide.CheckCheck(),
			Label:    "全选",
			Tooltip:  shortcutTooltip("全选", ui.Cmd, ui.KeyA),
			Disabled: act.OnSelectAll == nil,
			OnClick:  act.OnSelectAll,
		},
	)
	switch hit.Kind {
	case HitTableCell:
		tKey := hit.TableKey
		m.Item("复制 TSV").Disabled(act.OnTableCopyTSV == nil).OnClick(func() {
			if act.OnTableCopyTSV != nil {
				act.OnTableCopyTSV(tKey)
			}
		})
	case HitMath:
		raw := hit.MathRaw
		m.Item("复制 LaTeX").Disabled(act.OnMathCopyLaTeX == nil).OnClick(func() {
			if act.OnMathCopyLaTeX != nil {
				act.OnMathCopyLaTeX(raw)
			}
		})
	case HitMermaid:
		key := hit.MermaidKey
		m.Item("复制 PNG").Disabled(act.OnMermaidCopyPNG == nil).OnClick(func() {
			if act.OnMermaidCopyPNG != nil {
				act.OnMermaidCopyPNG(key)
			}
		})
		m.Item("复制 SVG").Disabled(act.OnMermaidCopySVG == nil).OnClick(func() {
			if act.OnMermaidCopySVG != nil {
				act.OnMermaidCopySVG(key)
			}
		})
		m.Item("复制源码").Disabled(act.OnMermaidCopySource == nil).OnClick(func() {
			if act.OnMermaidCopySource != nil {
				act.OnMermaidCopySource(key)
			}
		})
	case HitLink:
		tgt, hdg, isWiki := hit.LinkTarget, hit.LinkHeading, hit.LinkIsWiki
		m.Item("打开").Disabled(act.OnLinkOpen == nil).OnClick(func() {
			if act.OnLinkOpen != nil {
				act.OnLinkOpen(tgt, hdg, isWiki)
			}
		})
		m.Item("复制链接").Disabled(act.OnLinkCopy == nil).OnClick(func() {
			if act.OnLinkCopy != nil {
				act.OnLinkCopy(tgt, hdg, isWiki)
			}
		})
	}
}

func buildBlankQuickStrip(m *asterMenu, state EditorMenuState, act EditorMenuActions) {
	m.QuickStrip(
		craft.QuickAction{
			Icon:     lucide.ClipboardPaste(),
			Label:    "粘贴",
			Tooltip:  shortcutTooltip("粘贴", ui.Cmd, ui.KeyV),
			Disabled: !state.HasClipboard || act.OnPaste == nil,
			OnClick:  act.OnPaste,
		},
		craft.QuickAction{
			Icon:     lucide.CheckCheck(),
			Label:    "全选",
			Tooltip:  shortcutTooltip("全选", ui.Cmd, ui.KeyA),
			Disabled: act.OnSelectAll == nil,
			OnClick:  act.OnSelectAll,
		},
		craft.QuickAction{
			Icon:     lucide.Undo2(),
			Label:    "撤销",
			Tooltip:  shortcutTooltip("撤销", ui.Cmd, ui.KeyZ),
			Disabled: !state.CanUndo || act.OnUndo == nil,
			OnClick:  act.OnUndo,
		},
		craft.QuickAction{
			Icon:     lucide.Redo2(),
			Label:    "重做",
			Tooltip:  shortcutTooltip("重做", ui.Cmd|ui.Shift, ui.KeyZ),
			Disabled: !state.CanRedo || act.OnRedo == nil,
			OnClick:  act.OnRedo,
		},
	)
}

func buildSelectionQuickStrip(m *asterMenu, hit ContextHit, act EditorMenuActions) {
	m.QuickStrip(
		craft.QuickAction{
			Icon:     lucide.Scissors(),
			Label:    "剪切",
			Tooltip:  shortcutTooltip("剪切", ui.Cmd, ui.KeyX),
			Disabled: act.OnCut == nil,
			OnClick:  act.OnCut,
		},
		craft.QuickAction{
			Icon:     lucide.Copy(),
			Label:    "复制",
			Tooltip:  shortcutTooltip("复制", ui.Cmd, ui.KeyC),
			Disabled: act.OnCopy == nil,
			OnClick:  act.OnCopy,
		},
		craft.QuickAction{
			Icon:     lucide.Bold(),
			Text:     "B",
			Label:    "加粗",
			Tooltip:  shortcutTooltip("加粗", ui.Cmd, ui.KeyB),
			Active:   hit.FormatBoldActive,
			Disabled: act.OnToggleBold == nil,
			OnClick:  act.OnToggleBold,
		},
		craft.QuickAction{
			Icon:     lucide.Italic(),
			Text:     "I",
			Label:    "斜体",
			Tooltip:  shortcutTooltip("斜体", ui.Cmd, ui.KeyI),
			Active:   hit.FormatItalicActive,
			Disabled: act.OnToggleItalic == nil,
			OnClick:  act.OnToggleItalic,
		},
		craft.QuickAction{
			Icon:     lucide.Highlighter(),
			Label:    "高亮",
			Tooltip:  "高亮",
			Active:   hit.FormatMarkActive,
			Disabled: act.OnToggleHighlight == nil,
			OnClick:  act.OnToggleHighlight,
		},
		craft.QuickAction{
			Icon:     lucide.Sigma(),
			Text:     "$",
			Label:    "公式",
			Tooltip:  "公式",
			Active:   hit.FormatMathActive,
			Disabled: act.OnToggleMath == nil,
			OnClick:  act.OnToggleMath,
		},
	)
}

func buildBlankBodyItems(m *asterMenu, state EditorMenuState, act EditorMenuActions) {
	m.Submenu("插入", func(sub *asterMenu) {
		entries := []struct {
			label string
			kind  string
		}{
			{"步骤", "step"},
			{"表格", "table"},
			{"公式", "math"},
			{"Mermaid", "mermaid"},
			{"孔板", "plate"},
			{"分组表", "group_table"},
			{"数据表", "data_table"},
			{"计算器", "calculator"},
			{"计时器", "timer"},
		}
		for _, e := range entries {
			kind := e.kind
			sub.Item(e.label).Disabled(act.OnInsertBlock == nil).OnClick(func() {
				if act.OnInsertBlock != nil {
					act.OnInsertBlock(kind)
				}
			})
		}
	})
	m.Item("粘贴纯文本").
		Shortcut(ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyV)).
		Disabled(!state.HasClipboard || act.OnPastePlainText == nil).
		OnClick(act.OnPastePlainText)
}

func buildSelectionSmartZone1(m *asterMenu, hit ContextHit, act EditorMenuActions) {
	promoted := false
	if hit.HasDilution && hit.Dilution != nil {
		match := hit.Dilution
		m.Item("配液计算").Icon(lucide.FlaskConical()).OnClick(func() {
			if act.OnOpenDilutionCalc != nil {
				act.OnOpenDilutionCalc(match)
			}
		})
		promoted = true
	}
	if hit.HasTSV && hit.TSVMarkdown != "" {
		tbl := hit.TSVMarkdown
		m.Item("转为表格").Icon(lucide.Table()).OnClick(func() {
			if act.OnConvertToTable != nil {
				act.OnConvertToTable(tbl)
			}
		})
		promoted = true
	}
	if promoted {
		m.Separator()
	}
}

func buildSelectionZone2(m *asterMenu, act EditorMenuActions) {
	m.Submenu("转为", func(sub *asterMenu) {
		targets := []struct {
			label string
			id    string
		}{
			{"步骤", "step"},
			{"待办", "todo"},
			{"标注块", "callout"},
			{"批注", "footnote"},
			{"双链", "wikilink"},
		}
		for _, t := range targets {
			id := t.id
			sub.Item(t.label).Disabled(act.OnConvertSelection == nil).OnClick(func() {
				if act.OnConvertSelection != nil {
					act.OnConvertSelection(id)
				}
			})
		}
	})
	m.Submenu("复制为", func(sub *asterMenu) {
		formats := []struct {
			label string
			id    string
		}{
			{"纯文本", "plain"},
			{"LaTeX", "latex"},
			{"链接", "link"},
		}
		for _, f := range formats {
			id := f.id
			sub.Item(f.label).Disabled(act.OnCopyAs == nil).OnClick(func() {
				if act.OnCopyAs != nil {
					act.OnCopyAs(id)
				}
			})
		}
	})
	m.Submenu("问 AsterNous", func(sub *asterMenu) {
		modes := []struct {
			label string
			id    string
		}{
			{"解释", "explain"},
			{"核查", "verify"},
			{"润色", "polish"},
		}
		for _, pm := range modes {
			id := pm.id
			sub.Item(pm.label).Disabled(act.OnAskNous == nil).OnClick(func() {
				if act.OnAskNous != nil {
					act.OnAskNous(id)
				}
			})
		}
	})
}

func buildStepZone1Items(m *asterMenu, stepID string, act EditorMenuActions) {
	m.Item("时间与时长").Disabled(act.OnStepSchedule == nil).OnClick(func() {
		if act.OnStepSchedule != nil {
			act.OnStepSchedule(stepID)
		}
	})
	m.Item("切换 人工 / 等待").Disabled(act.OnStepToggleMode == nil).OnClick(func() {
		if act.OnStepToggleMode != nil {
			act.OnStepToggleMode(stepID)
		}
	})
	m.Item("解散步骤").Disabled(act.OnStepUnwrap == nil).OnClick(func() {
		if act.OnStepUnwrap != nil {
			act.OnStepUnwrap(stepID)
		}
	})
}

func buildTableMenuItems(m *asterMenu, hit ContextHit, act EditorMenuActions) {
	tKey, row, col := hit.TableKey, hit.TableRow, hit.TableCol
	m.Submenu("行", func(sub *asterMenu) {
		sub.Item("上方插入").Disabled(act.OnTableInsertRowAbove == nil).OnClick(func() {
			if act.OnTableInsertRowAbove != nil {
				act.OnTableInsertRowAbove(tKey, row)
			}
		})
		sub.Item("下方插入").Disabled(act.OnTableInsertRowBelow == nil).OnClick(func() {
			if act.OnTableInsertRowBelow != nil {
				act.OnTableInsertRowBelow(tKey, row)
			}
		})
		sub.Separator()
		sub.Item("删除行").Danger().Disabled(act.OnTableDeleteRow == nil).OnClick(func() {
			if act.OnTableDeleteRow != nil {
				act.OnTableDeleteRow(tKey, row)
			}
		})
	})
	m.Submenu("列", func(sub *asterMenu) {
		sub.Item("左侧插入").Disabled(act.OnTableInsertColLeft == nil).OnClick(func() {
			if act.OnTableInsertColLeft != nil {
				act.OnTableInsertColLeft(tKey, col)
			}
		})
		sub.Item("右侧插入").Disabled(act.OnTableInsertColRight == nil).OnClick(func() {
			if act.OnTableInsertColRight != nil {
				act.OnTableInsertColRight(tKey, col)
			}
		})
		sub.Submenu("对齐", func(al *asterMenu) {
			al.Item("左对齐").Disabled(act.OnTableAlignCol == nil).OnClick(func() {
				if act.OnTableAlignCol != nil {
					act.OnTableAlignCol(tKey, col, "left")
				}
			})
			al.Item("居中").Disabled(act.OnTableAlignCol == nil).OnClick(func() {
				if act.OnTableAlignCol != nil {
					act.OnTableAlignCol(tKey, col, "center")
				}
			})
			al.Item("右对齐").Disabled(act.OnTableAlignCol == nil).OnClick(func() {
				if act.OnTableAlignCol != nil {
					act.OnTableAlignCol(tKey, col, "right")
				}
			})
		})
		sub.Separator()
		sub.Item("升序").Disabled(act.OnTableSortCol == nil).OnClick(func() {
			if act.OnTableSortCol != nil {
				act.OnTableSortCol(tKey, col, true)
			}
		})
		sub.Item("降序").Disabled(act.OnTableSortCol == nil).OnClick(func() {
			if act.OnTableSortCol != nil {
				act.OnTableSortCol(tKey, col, false)
			}
		})
		sub.Separator()
		sub.Item("删除列").Danger().Disabled(act.OnTableDeleteCol == nil).OnClick(func() {
			if act.OnTableDeleteCol != nil {
				act.OnTableDeleteCol(tKey, col)
			}
		})
	})
	m.Separator()
	m.Item("复制 TSV").Disabled(act.OnTableCopyTSV == nil).OnClick(func() {
		if act.OnTableCopyTSV != nil {
			act.OnTableCopyTSV(tKey)
		}
	})
	m.Item("编辑源码").Disabled(act.OnTableEditSource == nil).OnClick(func() {
		if act.OnTableEditSource != nil {
			act.OnTableEditSource(tKey)
		}
	})
}

// --- Anchored InlineCalcCard Popover (FE-2026-001 §2.1) ---

const (
	inlineCalcCardWidth  = float32(312)
	inlineCalcCardEstH   = float32(210)
	inlineCalcCardMargin = float32(8)
)

// InlineCalcCardOptions configures the anchored dilution result card opened from Zone 1 "配液计算".
type InlineCalcCardOptions struct {
	CardKey      string
	Match        *DilutionContextMatch
	Anchor       ui.Rect
	Viewport     ui.Size
	Pantry       []labguide.PantryStockSnapshot
	Capsule      *ReagentCapsuleInfo
	OnWriteBack  func(replaceStart, replaceEnd int, token string)
	OnCopyRecipe func(recipeText string)
	OnClose      func()
}

// InlineCalcCardState manages reactive visibility and active payload for the anchored InlineCalcCard.
type InlineCalcCardState struct {
	OpenSig   *ui.Signal[bool]
	MatchSig  *ui.Signal[*DilutionContextMatch]
	AnchorSig *ui.Signal[ui.Rect]
}

// NewInlineCalcCardState creates a standalone reactive controller for the anchored dilution card.
func NewInlineCalcCardState() *InlineCalcCardState {
	return &InlineCalcCardState{
		OpenSig:   ui.NewSignal(false),
		MatchSig:  ui.NewSignal[*DilutionContextMatch](nil),
		AnchorSig: ui.NewSignal(ui.Rect{}),
	}
}

// Show anchors and opens the dilution calculation card without mutating the document.
func (s *InlineCalcCardState) Show(match *DilutionContextMatch, anchor ui.Rect) {
	if s == nil || match == nil {
		return
	}
	s.MatchSig.Set(match)
	s.AnchorSig.Set(anchor)
	s.OpenSig.Set(true)
}

// Close dismisses the dilution calculation card without touching the document.
func (s *InlineCalcCardState) Close() {
	if s == nil {
		return
	}
	s.OpenSig.Set(false)
}

// ComputeAnchoredCardOrigin places a floating card directly beneath anchor (6px gap), flipping above
// if viewport bottom space is tight and clamping X/Y inside viewport edges.
func ComputeAnchoredCardOrigin(anchor ui.Rect, viewport ui.Size, cardW, cardH float32) ui.Point {
	const gap = float32(6)
	x := anchor.X
	y := anchor.Y + anchor.H + gap

	if viewport.Height > 0 && y+cardH+inlineCalcCardMargin > viewport.Height {
		above := anchor.Y - cardH - gap
		if above >= inlineCalcCardMargin {
			y = above
		} else {
			y = viewport.Height - cardH - inlineCalcCardMargin
		}
	}
	if y < inlineCalcCardMargin {
		y = inlineCalcCardMargin
	}
	if viewport.Width > 0 && x+cardW+inlineCalcCardMargin > viewport.Width {
		x = viewport.Width - cardW - inlineCalcCardMargin
	}
	if x < inlineCalcCardMargin {
		x = inlineCalcCardMargin
	}
	return ui.Point{X: x, Y: y}
}

// RenderInlineCalcCard renders the anchored dilution/concentration result card with 3 explicit exits:
// (1) "写回正文", (2) "复制配方", (3) "关闭" (plus Esc / outside click), never modifying the note
// until "写回正文" is explicitly clicked.
func RenderInlineCalcCard(tok theme.Tokens, opts InlineCalcCardOptions) {
	if opts.Match == nil {
		return
	}
	match := opts.Match
	baseSug := match.Suggestion
	cardKey := firstNonEmpty(opts.CardKey, "ctx-calc")

	previewVolSig := ui.NewSignal(baseSug.FinalVolVal)
	previewUnitSig := ui.NewSignal(normalizeDilutionDisplayUnit(baseSug.FinalVolUnit))
	manualMWSig := ui.NewSignal("")

	origin := ComputeAnchoredCardOrigin(opts.Anchor, opts.Viewport, inlineCalcCardWidth, inlineCalcCardEstH)

	panel := ui.Column().Key("inline-calc-card:" + cardKey).Label("配液计算结果").Style(
		motion.AnchoredPopoverTransition(),
		style.Position(style.Absolute),
		style.Left(origin.X),
		style.Top(origin.Y),
		style.Width(inlineCalcCardWidth),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.Line2),
		style.Gap(float32(tok.Spacing8)),
		style.Shadow(style.BoxShadow{
			X:     0,
			Y:     float32(tok.Spacing4),
			Blur:  float32(tok.Spacing16),
			Color: tok.ShadowColor.Alpha(0.22),
		}),
	)
	theme.ApplyPanelGlass(panel, tok, 0.35)
	panel.OnKey(func(k ui.KeyEvent) bool {
		if k.Key == ui.KeyEscape && k.Mods == 0 {
			if opts.OnClose != nil {
				opts.OnClose()
			}
			return true
		}
		return false
	})

	panel.Children(func() {
		ui.Dynamic(func() {
			curVol := previewVolSig.Get()
			curUnit := previewUnitSig.Get()
			mwInput := strings.TrimSpace(manualMWSig.Get())

			sug := recomputeCalcPreviewAtVolume(baseSug, curVol, curUnit, opts.Pantry)
			if sug.Status == "needs_info" && mwInput != "" {
				if mwVal, err := strconv.ParseFloat(mwInput, 64); err == nil && mwVal > 0 && !math.IsNaN(mwVal) {
					reExpr := fmt.Sprintf("%s (MW=%s) %s", match.ReagentDisplay, mwInput, strings.TrimSpace(match.OriginalSelection))
					if s2, ok2 := labguide.SuggestInlineCalcWithPantry(reExpr, opts.Pantry); ok2 {
						sug = s2
					}
				}
			}

			// Header: recognized reagent/batch or "通用稀释" + state badge + close button.
			title := firstNonEmpty(match.ReagentDisplay, strings.TrimSpace(sug.ReagentRef), "通用稀释")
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

			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.FlaskConical()).Style(
					style.Width(float32(tok.IconSm)),
					style.Height(float32(tok.IconSm)),
					style.TextColor(tok.Accent),
					style.NoShrink(true),
				)
				ui.Text(title).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Semibold),
					style.TextColor(tok.Text),
					style.SingleLine(true),
					style.Ellipsis("…"),
					style.Grow(1),
					style.MinWidth(0),
				)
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
				ui.ButtonBase().Key("calc-card-x:" + cardKey).Label("关闭卡片").KeepFocus().OnClick(func() {
					if opts.OnClose != nil {
						opts.OnClose()
					}
				}).Style(
					style.Width(float32(tok.Spacing24)),
					style.Height(float32(tok.Spacing24)),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
					style.NoShrink(true),
				).Children(func() {
					ui.Icon(lucide.X()).Style(
						style.Width(float32(tok.IconSm)),
						style.Height(float32(tok.IconSm)),
						style.TextColor(tok.TextMuted),
					)
				})
			})

			// Primary recipe: stock + diluent + concentration breakdown.
			ui.Text(inlineCalcPrimaryAction(sug)).Style(
				style.FontSize(float32(tok.TextBody)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.FontFeatures("tnum"),
			)

			// Structured stock / diluent / final volume summary line.
			var breakdown []string
			if sv := strings.TrimSpace(sug.StockVolText); sv != "" && sug.Status == "ok" {
				breakdown = append(breakdown, "母液/溶质 "+sv)
			}
			if dv := strings.TrimSpace(sug.DiluentText); dv != "" && sug.Status == "ok" {
				breakdown = append(breakdown, "稀释液 "+dv)
			}
			if sug.FinalVolVal > 0 && sug.FinalVolUnit != "" && sug.Status == "ok" {
				breakdown = append(breakdown, "终体积 "+formatDilutionStepVol(sug.FinalVolVal)+" "+sug.FinalVolUnit)
			}
			if len(breakdown) > 0 {
				ui.Text(strings.Join(breakdown, " · ")).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
				)
			}

			if sec := inlineCalcSecondaryLine(sug); sec != "" {
				ui.Text(sec).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
				)
			}

			// Honest inline MW fill-in when molarity lacks molecular weight.
			if sug.Status == "needs_info" {
				if hint := strings.TrimSpace(sug.NeedInfoHint); hint != "" {
					ui.Text(hint).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
					)
				}
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("分子量 MW").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.NoShrink(true),
					)
					ui.TextInput(manualMWSig).Label("补充分子量").Placeholder("例如 342.5").Style(
						style.Grow(1),
						style.MinWidth(0),
						style.Height(float32(tok.Spacing24)),
						style.Padding(0, float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Fill1),
						style.BorderWidth(1),
						style.BorderColor(tok.Line1),
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.Text),
					)
				})
			}

			if warn := strings.TrimSpace(sug.WarningHint); warn != "" && sug.Status != "impossible" {
				labguide.RenderNoticeInline(tok, warn)
			}

			// Pure-preview volume stepper (never mutates original note).
			if canPreviewStepVolume(baseSug) {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("试算终体积").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.NoShrink(true),
					)
					ui.Box().Style(style.Grow(1))
					ui.ButtonBase().Key("ctx-calc-minus:" + cardKey).Label("减小体积").KeepFocus().OnClick(func() {
						vNow := previewVolSig.Peek()
						step := dilutionVolStep(vNow)
						next := vNow - step
						if next <= 0 {
							next = step / 2
						}
						previewVolSig.Set(next)
					}).Style(
						style.Width(float32(tok.Spacing20)),
						style.Height(float32(tok.Spacing20)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Fill1),
						style.BorderWidth(1),
						style.BorderColor(tok.Line1),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Hover(style.Background(tok.GhostHover)),
					).Children(func() {
						ui.Icon(lucide.Minus()).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(tok.Text))
					})
					ui.ButtonBase().Key("ctx-calc-unit:" + cardKey).Label("切换体积单位").KeepFocus().OnClick(func() {
						previewUnitSig.Set(cycleDilutionUnit(previewUnitSig.Peek()))
					}).Style(
						style.Height(float32(tok.Spacing20)),
						style.Padding(0, float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Hover(style.Background(tok.GhostHover)),
					).Children(func() {
						ui.Text(formatDilutionStepVol(curVol)+" "+curUnit).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(style.Medium),
							style.TextColor(tok.Text),
							style.FontFeatures("tnum"),
							style.SingleLine(true),
						)
					})
					ui.ButtonBase().Key("ctx-calc-plus:" + cardKey).Label("增大体积").KeepFocus().OnClick(func() {
						vNow := previewVolSig.Peek()
						previewVolSig.Set(vNow + dilutionVolStep(vNow))
					}).Style(
						style.Width(float32(tok.Spacing20)),
						style.Height(float32(tok.Spacing20)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Fill1),
						style.BorderWidth(1),
						style.BorderColor(tok.Line1),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Hover(style.Background(tok.GhostHover)),
					).Children(func() {
						ui.Icon(lucide.Plus()).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(tok.Text))
					})
				})
			}

			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

			// Footer: 3 explicit exits — 写回正文 / 复制配方 / 关闭.
			canWrite := sug.Status == "ok" && strings.TrimSpace(sug.InlineToken) != "" && opts.OnWriteBack != nil
			writeToken := sug.InlineToken
			if match.IsGenericDilution || match.UsedSameLineLeftScan {
				if idx := strings.IndexByte(writeToken, '['); idx >= 0 {
					writeToken = strings.TrimSpace(writeToken[idx:])
				}
			}
			recipeText := formatDilutionCopyRecipe(title, sug)

			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.ButtonBase().Key("ctx-calc-close:" + cardKey).Label("关闭").KeepFocus().OnClick(func() {
					if opts.OnClose != nil {
						opts.OnClose()
					}
				}).Style(
					style.Height(float32(tok.Spacing24)),
					style.Padding(0, float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
				).Children(func() {
					ui.Text("关闭").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.SingleLine(true),
					)
				})

				ui.ButtonBase().Key("ctx-calc-copy:" + cardKey).Label("复制配方").KeepFocus().Disabled(opts.OnCopyRecipe == nil).OnClick(func() {
					if opts.OnCopyRecipe != nil {
						opts.OnCopyRecipe(recipeText)
					}
				}).Style(
					style.Height(float32(tok.Spacing24)),
					style.Padding(0, float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Fill1),
					style.BorderWidth(1),
					style.BorderColor(tok.Line1),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
					style.Disabled(style.Opacity(0.35)),
				).Children(func() {
					ui.Text("复制配方").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.Text),
						style.SingleLine(true),
					)
				})

				ui.ButtonBase().Key("ctx-calc-writeback:" + cardKey).Label("写回正文").KeepFocus().Disabled(!canWrite).OnClick(func() {
					if canWrite && opts.OnWriteBack != nil {
						opts.OnWriteBack(match.ReplaceStart, match.ReplaceEnd, writeToken)
					}
					if opts.OnClose != nil {
						opts.OnClose()
					}
				}).Style(
					style.Height(float32(tok.Spacing24)),
					style.Padding(0, float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Accent),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Disabled(style.Opacity(0.35)),
				).Children(func() {
					ui.Text("写回正文").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.AccentText),
						style.SingleLine(true),
					)
				})
			})
		})
	})
}
