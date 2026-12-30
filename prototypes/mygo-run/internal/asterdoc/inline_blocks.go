package asterdoc

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LLLin000/AsterCore/vizui/mermaidview"
	"asterlab-mygo-prototype/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// inlineModuleHostState holds per-module reactive revision & self-echo suppression
// state so editing inside one scientific block never destroys its own subtree or siblings
// (FS-2026-005 §3.1).
type inlineModuleHostState struct {
	ModID          string
	RevSig         *ui.Signal[uint64] // increments ONLY on external change (Undo/Agent/Split/dependency)
	LocalEditGuard bool               // true while user is interacting inside this module
	LastSelfHash   uint64             // content hash of latest edit committed by this module itself
	LastSeenHash   uint64             // content hash of last snapshot observed from v.Doc
	Mounted        bool
	OpenStart      int
	CloseRawEnd    int
}

// inlineModuleLineSpan describes a fenced ```asterlab ... ``` scientific block inside
// a unified single-buffer Markdown editor.
type inlineModuleLineSpan struct {
	OpenLine       int
	CloseLine      int
	OpenLineStart  int
	OpenRawEnd     int
	CloseLineStart int
	CloseLineEnd   int
	CloseRawEnd    int
	Module         *Module
	IsWorkflow     bool
}

// inlineDisplayMathSpan describes a multi-line `$$\n...\n$$` display LaTeX block
// outside fenced code blocks inside a unified single-buffer editor.
type inlineDisplayMathSpan struct {
	OpenLine       int
	CloseLine      int
	OpenLineStart  int
	OpenRawEnd     int
	CloseLineStart int
	CloseLineEnd   int
	CloseRawEnd    int
	Expr           string
}

// inlineFencedSpan describes any fenced block (e.g. ```mermaid or ```asterlab) by line & byte bounds.
type inlineFencedSpan struct {
	Info           string
	OpenLine       int
	CloseLine      int
	OpenLineStart  int
	OpenRawEnd     int
	CloseLineStart int
	CloseLineEnd   int
	CloseRawEnd    int
}

// inlineEmbedLineSpan describes a standalone image or note embed line
// (`![[img.png]]`, `![alt](img.png)`, or `![[note]]`) inside a unified single-buffer editor.
type inlineEmbedLineSpan struct {
	Line      int
	LineStart int
	LineEnd   int
	RawEnd    int
	Seg       DocSegment
	IsNote    bool
	NoteRef   string
}

// fastModuleHash computes a deterministic 64-bit content hash for a parsed Module
// using its exact YAML source span when available (zero allocations).
func fastModuleHash(src string, m *Module) uint64 {
	if m == nil {
		return 0
	}
	if m.Start >= 0 && m.End > m.Start && m.End <= len(src) {
		return FastSourceHash(m.Kind+":"+m.ID, src[m.Start:m.End])
	}
	return FastSourceHash(m.Kind+":"+m.ID, fmt.Sprint(m.Data))
}

func (v *View) ensureInlineModuleState(modID string) *inlineModuleHostState {
	if v == nil {
		return nil
	}
	if v.inlineModStates == nil {
		v.inlineModStates = map[string]*inlineModuleHostState{}
	}
	if st, ok := v.inlineModStates[modID]; ok && st != nil {
		if st.RevSig == nil {
			st.RevSig = ui.NewSignal(uint64(1))
		}
		return st
	}
	st := &inlineModuleHostState{
		ModID:  modID,
		RevSig: ui.NewSignal(uint64(1)),
	}
	v.inlineModStates[modID] = st
	return st
}

// syncInlineModuleRevs compares each mounted inline module's current source hash against
// its LastSelfHash / LastSeenHash and increments ONLY the RevSig of modules changed by an
// external source (Undo/Redo, Agent edit, Split pane, or cross-module dependency).
func (v *View) syncInlineModuleRevs(c *ui.Context) {
	if v == nil || v.Doc == nil || len(v.inlineModStates) == 0 {
		return
	}
	src := v.Doc.Source
	for i := range v.Doc.Modules {
		m := &v.Doc.Modules[i]
		st, ok := v.inlineModStates[m.ID]
		if !ok || st == nil {
			continue
		}
		curHash := fastModuleHash(src, m)
		if curHash == st.LastSelfHash && st.LastSelfHash != 0 {
			// Self-echo suppression: this module itself committed this exact snapshot.
			st.LastSeenHash = curHash
			continue
		}
		if st.LastSeenHash == 0 {
			st.LastSeenHash = curHash
			continue
		}
		if curHash != st.LastSeenHash {
			st.LastSeenHash = curHash
			st.LastSelfHash = 0
			sig := st.RevSig
			if sig != nil {
				if c != nil {
					c.Post(func() {
						sig.Set(sig.Peek() + 1)
					})
				} else {
					sig.Set(sig.Peek() + 1)
				}
			}
		}
	}
}

// scanInlineFencedBlocks scans fenced code blocks matching a predicate on lowercased info string.
func scanInlineFencedBlocks(text string, matchInfo func(info string) bool) []inlineFencedSpan {
	if !strings.Contains(text, "```") {
		return nil
	}
	var out []inlineFencedSpan
	n := len(text)
	off := 0
	li := 0
	inFence := false
	fenceTicks := 0
	matched := false
	infoStr := ""
	openLine := 0
	openLineStart := 0
	openRawEnd := 0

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
		if !inFence {
			if len(trimmed) >= 3 && trimmed[0] == '`' {
				if tk := countLeadingBackticks(trimmed); tk >= 3 {
					inFence = true
					fenceTicks = tk
					infoStr = strings.ToLower(strings.TrimSpace(trimmed[tk:]))
					matched = matchInfo == nil || matchInfo(infoStr)
					openLine = li
					openLineStart = off
					openRawEnd = rawEnd
				}
			}
		} else if len(trimmed) >= 3 && trimmed[0] == '`' && isClosingBacktickFence(trimmed, fenceTicks) {
			if matched && openRawEnd <= off {
				out = append(out, inlineFencedSpan{
					Info:           infoStr,
					OpenLine:       openLine,
					CloseLine:      li,
					OpenLineStart:  openLineStart,
					OpenRawEnd:     openRawEnd,
					CloseLineStart: off,
					CloseLineEnd:   lineEnd,
					CloseRawEnd:    rawEnd,
				})
			}
			inFence = false
			fenceTicks = 0
			matched = false
			infoStr = ""
		}
		off = rawEnd
		li++
	}
	return out
}

// scanInlineDisplayMathBlocks scans multi-line `$$\n...\n$$` display math blocks outside code fences.
// Unclosed `$$` fences are NOT returned so they never swallow subsequent document lines.
func scanInlineDisplayMathBlocks(text string) []inlineDisplayMathSpan {
	if !strings.Contains(text, "$$") {
		return nil
	}
	var out []inlineDisplayMathSpan
	n := len(text)
	off := 0
	li := 0
	inFence := false
	fenceTicks := 0
	inMath := false
	openLine := 0
	openLineStart := 0
	openRawEnd := 0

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
		if !inMath {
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
			// Opening `$$` line for a multi-line display block (NOT a single-line `$$...$$`).
			if trimmed == "$$" || (strings.HasPrefix(trimmed, "$$") && !strings.HasSuffix(trimmed[2:], "$$")) {
				inMath = true
				openLine = li
				openLineStart = off
				openRawEnd = rawEnd
			}
		} else {
			if trimmed == "$$" || (strings.HasSuffix(trimmed, "$$") && !strings.HasSuffix(trimmed, `\$$`)) {
				inner := ""
				// Gather expression text between opening `$$` and closing `$$`.
				firstRest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text[openLineStart:openRawEnd]), "$$"))
				mid := ""
				if openRawEnd < off {
					mid = text[openRawEnd:off]
				}
				lastRest := strings.TrimSpace(strings.TrimSuffix(trimmed, "$$"))
				var parts []string
				if firstRest != "" {
					parts = append(parts, firstRest)
				}
				if strings.TrimSpace(mid) != "" {
					parts = append(parts, strings.TrimSpace(mid))
				}
				if lastRest != "" {
					parts = append(parts, lastRest)
				}
				inner = strings.Join(parts, "\n")
				if strings.TrimSpace(inner) != "" {
					out = append(out, inlineDisplayMathSpan{
						OpenLine:       openLine,
						CloseLine:      li,
						OpenLineStart:  openLineStart,
						OpenRawEnd:     openRawEnd,
						CloseLineStart: off,
						CloseLineEnd:   lineEnd,
						CloseRawEnd:    rawEnd,
						Expr:           inner,
					})
				}
				inMath = false
			}
		}
		off = rawEnd
		li++
	}
	return out
}

// EnsureBlockTrailingNewline guarantees that an inserted ```asterlab or ```mermaid fenced block
// has a trailing newline after its closing fence (so CloseLine + 1 always exists) and returns
// the updated source along with the exact byte offset of CloseLine + 1 (FS-2026-005 §2).
func EnsureBlockTrailingNewline(src string, insertedID string, insertHint int) (nextSrc string, afterOffset int) {
	if src == "" {
		return src, 0
	}
	spans := scanInlineFencedBlocks(src, func(info string) bool {
		return info == "asterlab" || strings.HasPrefix(info, "asterlab ") || strings.HasPrefix(info, "asterlab\t") ||
			info == "mermaid" || strings.HasPrefix(info, "mermaid ") || strings.HasPrefix(info, "mermaid\t")
	})
	if len(spans) == 0 {
		return src, len(src)
	}
	var chosen *inlineFencedSpan
	if insertedID != "" {
		needle := "id: " + insertedID
		for i := range spans {
			body := src[spans[i].OpenRawEnd:spans[i].CloseLineStart]
			if strings.Contains(body, needle) || strings.Contains(body, "id: \""+insertedID+"\"") {
				chosen = &spans[i]
				break
			}
		}
	}
	if chosen == nil && insertHint >= 0 {
		bestDist := len(src) + 1
		for i := range spans {
			d := spans[i].OpenLineStart - insertHint
			if d < 0 {
				d = -d
			}
			if d < bestDist {
				bestDist = d
				chosen = &spans[i]
			}
		}
	}
	if chosen == nil {
		chosen = &spans[len(spans)-1]
	}

	nextSrc = src
	closeRawEnd := chosen.CloseRawEnd
	// If the closing fence sits at EOF with no trailing newline, append `\n` so CloseLine + 1 exists.
	if closeRawEnd == chosen.CloseLineEnd {
		nextSrc = nextSrc[:closeRawEnd] + "\n" + nextSrc[closeRawEnd:]
		closeRawEnd++
	}
	// If the line immediately following CloseLine is `</step>`, insert a clean blank line inside
	// `<step>` so the caret lands on CloseLine + 1 inside the step without touching `</step>`.
	if closeRawEnd < len(nextSrc) {
		rest := nextSrc[closeRawEnd:]
		nl := strings.IndexByte(rest, '\n')
		nextLine := rest
		if nl >= 0 {
			nextLine = rest[:nl]
		}
		if isStepCloseLineFast(strings.TrimSpace(strings.TrimRight(nextLine, "\r"))) {
			nextSrc = nextSrc[:closeRawEnd] + "\n" + nextSrc[closeRawEnd:]
		}
	}
	return nextSrc, closeRawEnd
}

// lfOffsetForSource maps a byte offset in src to its LF-normalized byte offset
// so CRLF documents on Windows align cleanly with editor.Buffer offsets.
func lfOffsetForSource(src string, byteOff int) int {
	if byteOff <= 0 || len(src) == 0 || !strings.ContainsRune(src, '\r') {
		return byteOff
	}
	if byteOff > len(src) {
		byteOff = len(src)
	}
	cr := 0
	for i := 0; i < byteOff; i++ {
		if src[i] == '\r' && i+1 < len(src) && src[i+1] == '\n' {
			cr++
		}
	}
	return byteOff - cr
}

func hasBlockLevelParseError(errs []BlockParseError) bool {
	for _, be := range errs {
		if be.Index >= 0 {
			return true
		}
	}
	return false
}

// scanInlineAsterlabModules scans a single prose buffer for fenced ```asterlab blocks
// and matches each to its parsed *Module in doc (or parses a lightweight fallback when
// freshly typed). Zero regex overhead; returns nil immediately when no "```" is present.
func scanInlineAsterlabModules(text string, doc *Document, docOffset int) []inlineModuleLineSpan {
	if !strings.Contains(text, "```") {
		return nil
	}
	var out []inlineModuleLineSpan
	n := len(text)
	off := 0
	li := 0
	inFence := false
	fenceTicks := 0
	isAsterFence := false
	openLine := 0
	openLineStart := 0
	openRawEnd := 0

	baseDocOff := docOffset
	docSrc := ""
	if doc != nil {
		docSrc = doc.Source
		baseDocOff = lfOffsetForSource(docSrc, docOffset)
	}

	matchDocModule := func(absBodyStart, absBodyEnd int) *Module {
		if doc == nil {
			return nil
		}
		for i := range doc.Modules {
			m := &doc.Modules[i]
			mStart := lfOffsetForSource(docSrc, m.Start)
			mEnd := lfOffsetForSource(docSrc, m.End)
			if mStart >= absBodyStart-2 && mEnd <= absBodyEnd+2 && mStart < absBodyEnd && mEnd > absBodyStart {
				return m
			}
		}
		return nil
	}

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
		if !inFence {
			if len(trimmed) >= 3 && trimmed[0] == '`' {
				if tk := countLeadingBackticks(trimmed); tk >= 3 {
					inFence = true
					fenceTicks = tk
					info := strings.ToLower(strings.TrimSpace(trimmed[tk:]))
					isAsterFence = info == "asterlab" || strings.HasPrefix(info, "asterlab ") || strings.HasPrefix(info, "asterlab\t")
					openLine = li
					openLineStart = off
					openRawEnd = rawEnd
				}
			}
		} else {
			if len(trimmed) >= 3 && trimmed[0] == '`' && isClosingBacktickFence(trimmed, fenceTicks) {
				if isAsterFence && openRawEnd <= off {
					m := matchDocModule(baseDocOff+openRawEnd, baseDocOff+off)
					if m == nil {
						// Fallback parse so freshly typed/pasted asterlab blocks render immediately
						// even before a full View rebuild refreshes v.Doc.Modules. Allow standalone
						// cross-reference errors (Index == -1, e.g. plate referencing group_table)
						// while still rejecting block-level syntax/schema errors (Index >= 0).
						rawFence := text[openLineStart:rawEnd]
						if tmpDoc, blkErrs := ParseResilient(rawFence); tmpDoc != nil && len(tmpDoc.Modules) > 0 && !hasBlockLevelParseError(blkErrs) {
							mc := tmpDoc.Modules[0]
							mc.Start += baseDocOff + openLineStart
							mc.End += baseDocOff + openLineStart
							m = &mc
						}
					}
					if m != nil {
						out = append(out, inlineModuleLineSpan{
							OpenLine:       openLine,
							CloseLine:      li,
							OpenLineStart:  openLineStart,
							OpenRawEnd:     openRawEnd,
							CloseLineStart: off,
							CloseLineEnd:   lineEnd,
							CloseRawEnd:    rawEnd,
							Module:         m,
							IsWorkflow:     m.Kind == "workflow",
						})
					}
				}
				inFence = false
				fenceTicks = 0
				isAsterFence = false
			}
		}
		off = rawEnd
		li++
	}
	return out
}

func isInlineImageAssetExt(path string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(path)))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".tif", ".tiff", ".svg":
		return true
	}
	return false
}

// matchStandaloneInlineEmbedLine checks if lineText is a standalone image embed line
// (`![[img.png]]`, `![[img.png|alt]]`, `![[img.png]]{@...}`, or `![alt](img.png)`) or
// standalone note embed line (`![[note]]` / `![[note.md]]`).
func matchStandaloneInlineEmbedLine(lineText string, rawLine string, lineIdx, lineStart, docOffset int) (inlineEmbedLineSpan, bool) {
	trimmed := strings.TrimSpace(lineText)
	if len(trimmed) < 5 || trimmed[0] != '!' || trimmed[1] != '[' {
		return inlineEmbedLineSpan{}, false
	}
	rels := ExtractInlineRelations(trimmed, false)
	if len(rels) != 1 {
		// Check standalone note embed `![[note]]` or `![[note#heading]]`
		if strings.HasPrefix(trimmed, "![[") && strings.HasSuffix(trimmed, "]]") && !strings.Contains(trimmed[3:len(trimmed)-2], "]]") {
			ref := strings.TrimSpace(trimmed[3 : len(trimmed)-2])
			if ref != "" && !isInlineImageAssetExt(ref) {
				absLineStart := docOffset + lineStart
				return inlineEmbedLineSpan{
					Line:      lineIdx,
					LineStart: lineStart,
					LineEnd:   lineStart + len(lineText),
					RawEnd:    lineStart + len(rawLine),
					IsNote:    true,
					NoteRef:   ref,
					Seg: DocSegment{
						Kind:  SegmentEmbed,
						Start: absLineStart,
						End:   absLineStart + len(rawLine),
						Text:  rawLine,
					},
				}, true
			}
		}
		return inlineEmbedLineSpan{}, false
	}
	r := rels[0]
	if r.SpanStart != 0 || r.SpanEnd != len(trimmed) {
		return inlineEmbedLineSpan{}, false
	}
	if r.SyntaxKind != "wiki_embed" && r.SyntaxKind != "md_image" {
		return inlineEmbedLineSpan{}, false
	}
	if r.SyntaxKind == "wiki_embed" && !isInlineImageAssetExt(r.Asset) {
		absLineStart := docOffset + lineStart
		return inlineEmbedLineSpan{
			Line:      lineIdx,
			LineStart: lineStart,
			LineEnd:   lineStart + len(lineText),
			RawEnd:    lineStart + len(rawLine),
			IsNote:    true,
			NoteRef:   strings.TrimSpace(r.Asset),
			Seg: DocSegment{
				Kind:  SegmentEmbed,
				Start: absLineStart,
				End:   absLineStart + len(rawLine),
				Text:  rawLine,
			},
		}, true
	}
	leadWS := strings.Index(lineText, trimmed)
	if leadWS < 0 {
		leadWS = 0
	}
	absLineStart := docOffset + lineStart
	r.SpanStart += absLineStart + leadWS
	r.SpanEnd += absLineStart + leadWS
	r.AttrStart += absLineStart + leadWS
	r.AttrEnd += absLineStart + leadWS
	rCopy := r
	return inlineEmbedLineSpan{
		Line:      lineIdx,
		LineStart: lineStart,
		LineEnd:   lineStart + len(lineText),
		RawEnd:    lineStart + len(rawLine),
		Seg: DocSegment{
			Kind:  SegmentEmbed,
			Start: absLineStart,
			End:   absLineStart + len(rawLine),
			Text:  rawLine,
			Embed: &rCopy,
		},
	}, true
}

type blockSelectionKind uint8

const (
	blockSelectionCard blockSelectionKind = iota // opaque rounded card (module, GFM table, Mermaid, image/note embed)
	blockSelectionPill                           // transparent block on canvas (display math $$)
)

type blockSelectionOpts struct {
	PadY       float32            // vertical outer padding inside editor.Block `e` (inset to actual card rect)
	Radius     float32            // corner radius matching child card (PanelRadius or ControlRadius); <=0 defaults to PanelRadius
	UseCtrlRad bool               // when true, resolve ControlRadius dynamically from current theme; else PanelRadius
	Kind       blockSelectionKind // Card (canvas erase + outer halo + crisp border + whisper veil) vs Pill (canvas erase + soft pill)
}

func resolveBlockSelectionGeometry(curTok theme.Tokens, r ui.Rect, opts blockSelectionOpts) (cardRect ui.Rect, rad float32) {
	padY := opts.PadY
	if padY < 0 || padY*2 >= r.H {
		padY = 0
	}
	cardRect = ui.Rect{X: r.X, Y: r.Y + padY, W: r.W, H: r.H - padY*2}
	rad = float32(curTok.PanelRadius)
	if opts.UseCtrlRad {
		rad = float32(curTok.ControlRadius)
	} else if opts.Radius > 0 {
		rad = opts.Radius
	}
	return cardRect, rad
}

// attachBlockSelectionOverlay replaces MyGo's sharp 0px-radius paintStandIn slab
// with a concentric rounded card halo + crisp border + whisper tint veil (or soft
// pill for transparent display math blocks) without altering Block.Key or layout height.
func attachBlockSelectionOverlay(el ui.Element, tok theme.Tokens, dragSelSig *ui.Signal[[3]int], spanFn func() (int, int), opts blockSelectionOpts) {
	if dragSelSig == nil || spanFn == nil {
		return
	}
	ui.Watch(dragSelSig.Get, func(_, _ [3]int) {
		if el.Valid() {
			el.Repaint()
		}
	})
	isSelected := func(sel [3]int) (selected bool, focused bool) {
		if sel[0] == 0 || sel[2] <= sel[1] {
			return false, false
		}
		openStart, closeRawEnd := spanFn()
		if closeRawEnd <= openStart {
			return false, false
		}
		if sel[2] > openStart && sel[1] < closeRawEnd {
			return true, sel[0] == 1
		}
		return false, false
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		selected, focused := isSelected(dragSelSig.Peek())
		if !selected {
			return
		}
		curTok := tok
		if pt := p.Theme(); pt != nil {
			curTok = theme.GetTokens(pt)
		}
		// Erase MyGo's raw 0px-radius paintStandIn grey strip behind this block.
		eraseRect := ui.Rect{X: r.X - 32, Y: r.Y - 0.5, W: r.W + 64, H: r.H + 1}
		p.Fill(eraseRect, curTok.Canvas, 0)
		if opts.Kind != blockSelectionCard {
			return
		}
		cardRect, rad := resolveBlockSelectionGeometry(curTok, r, opts)
		const haloSpread float32 = 3
		haloRect := ui.Rect{
			X: cardRect.X - haloSpread,
			Y: cardRect.Y - haloSpread,
			W: cardRect.W + haloSpread*2,
			H: cardRect.H + haloSpread*2,
		}
		haloAlpha := float32(0.07)
		if curTok.Dark {
			haloAlpha = 0.13
		}
		if !focused {
			haloAlpha *= 0.45
		}
		p.Fill(haloRect, curTok.Accent.Alpha(haloAlpha), rad+haloSpread)
	})
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		selected, focused := isSelected(dragSelSig.Peek())
		if !selected {
			return
		}
		curTok := tok
		if pt := p.Theme(); pt != nil {
			curTok = theme.GetTokens(pt)
		}
		cardRect, rad := resolveBlockSelectionGeometry(curTok, r, opts)
		if opts.Kind == blockSelectionPill {
			fillA := float32(0.085)
			borderA := float32(0.42)
			if curTok.Dark {
				fillA = 0.15
				borderA = 0.55
			}
			if !focused {
				fillA *= 0.5
				borderA *= 0.5
			}
			p.Fill(cardRect, curTok.Accent.Alpha(fillA), rad)
			p.Border(cardRect, curTok.Accent.Alpha(borderA), 1.25, rad)
			return
		}
		fillA := float32(0.04)
		borderA := float32(0.46)
		borderW := float32(1.5)
		if curTok.Dark {
			fillA = 0.085
			borderA = 0.56
		}
		if !focused {
			fillA = 0.02
			if curTok.Dark {
				fillA = 0.045
			}
			borderA = 0.24
			borderW = 1.25
		}
		p.Fill(cardRect, curTok.Accent.Alpha(fillA), rad)
		p.Border(cardRect, curTok.Accent.Alpha(borderA), borderW, rad)
	})
}

// attachBlockDragSelectionOverlay preserves the legacy static-span signature on top of
// attachBlockSelectionOverlay.
func attachBlockDragSelectionOverlay(el ui.Element, tok theme.Tokens, dragSelSig *ui.Signal[[3]int], openStart, closeRawEnd int) {
	attachBlockSelectionOverlay(el, tok, dragSelSig, func() (int, int) {
		return openStart, closeRawEnd
	}, blockSelectionOpts{Kind: blockSelectionCard})
}

// renderInlineModuleBlock renders a scientific module (plate, calculator, data_table,
// group_table, timer, etc.) natively inside a single-buffer MyGo editor.Block.
// Uses per-module RevSig + LastSelfHash echo suppression so form editing never loses focus.
func (v *View) renderInlineModuleBlock(e ui.Element, tok theme.Tokens, fallbackMod Module, editableDesign bool, dragSelSig *ui.Signal[[3]int], spanFn func() (int, int)) {
	if v == nil {
		return
	}
	openStart, closeRawEnd := 0, 0
	if spanFn != nil {
		openStart, closeRawEnd = spanFn()
	}
	modID := fallbackMod.ID
	modSt := v.ensureInlineModuleState(modID)
	modSt.Mounted = true
	modSt.OpenStart = openStart
	modSt.CloseRawEnd = closeRawEnd
	if v.Doc != nil && modSt.LastSeenHash == 0 {
		if live := findModuleByID(v.Doc, modID); live != nil {
			modSt.LastSeenHash = fastModuleHash(v.Doc.Source, live)
		}
	}
	e.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0))
	attachBlockSelectionOverlay(e, tok, dragSelSig, spanFn, blockSelectionOpts{
		PadY: float32(tok.Spacing8),
		Kind: blockSelectionCard,
	})
	e.Children(func() {
		ui.Dynamic(func() {
			_ = modSt.RevSig.Get()
			curMod := &fallbackMod
			if v.Doc != nil && modID != "" {
				if live := findModuleByID(v.Doc, modID); live != nil {
					curMod = live
				}
			}
			registry := v.Registry
			if registry == nil {
				registry = BuiltinRegistry()
			}
			modWrap := ui.Column().Key("inline-mod:"+curMod.ID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).
				OnHover(func(in bool) {
					if in {
						v.activeModuleID = curMod.ID
					}
				}).
				OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress {
						v.activeModuleID = curMod.ID
						for otherID, ost := range v.inlineModStates {
							if ost != nil {
								ost.LocalEditGuard = otherID == curMod.ID
							}
						}
					}
				})
			if v.ScrollToModuleID != "" && v.ScrollToModuleID == curMod.ID {
				modWrap.ScrollIntoView(ui.ScrollIntoViewOptions{})
				v.ScrollToModuleID = ""
			}
			modWrap.Children(func() {
				if curMod.CardPreview && v.renderCardPreviewModule(curMod.Kind, curMod.Data) {
					return
				}
				v.renderRegisteredModule(registry, curMod.Kind, curMod.Schema, curMod.ID, curMod.Data)
			})
			if editableDesign && curMod.Kind != "workflow" {
				mCap := *curMod
				asterContextMenu(modWrap, func(menu *asterMenu) {
					if v.OnInspectModule != nil {
						menu.Item("检视组件（参数 / 布局 / 结构）").OnClick(func() {
							v.OnInspectModule(mCap.ID, mCap.Kind)
						})
						menu.Separator()
					}
					menu.Item("上移模块").OnClick(func() {
						if v.OnChange != nil && v.Doc != nil {
							if next, err := MoveTopLevelModuleInSource(v.Doc.Source, mCap.ID, -1); err == nil {
								v.OnChange(next)
							}
						}
					})
					menu.Item("下移模块").OnClick(func() {
						if v.OnChange != nil && v.Doc != nil {
							if next, err := MoveTopLevelModuleInSource(v.Doc.Source, mCap.ID, 1); err == nil {
								v.OnChange(next)
							}
						}
					})
					menu.Item("复制模块（新 ID）").OnClick(func() {
						if v.OnChange != nil && v.Doc != nil {
							if next, _, err := DuplicateTopLevelModuleInSource(v.Doc.Source, mCap.ID); err == nil {
								v.OnChange(next)
							}
						}
					})
					if mCap.Kind == "data_table" && (v.OnImportPlateMatrixFile != nil || v.OnExportTidyCSV != nil) {
						menu.Separator()
						if !v.ReadOnly && v.OnImportPlateMatrixFile != nil {
							menu.Item("导入仪器数据 (CSV / TSV / XLSX)…").OnClick(func() {
								v.OnImportPlateMatrixFile(mCap.ID)
							})
						}
						if v.OnExportTidyCSV != nil {
							menu.Item("导出本表 Tidy CSV…").OnClick(func() {
								v.OnExportTidyCSV(mCap.ID)
							})
						}
					}
					menu.Separator()
					menu.Item("删除模块").OnClick(func() {
						if v.OnChange != nil && v.Doc != nil {
							if next, err := RemoveTopLevelModuleInSource(v.Doc.Source, mCap.ID); err == nil {
								v.OnChange(next)
							}
						}
					})
				})
			}
		})
	})
}

// renderInlineEmbedBlock renders a standalone image embed card natively inside a
// single-buffer MyGo editor.Block (Obsidian image Live Preview semantics).
func (v *View) renderInlineEmbedBlock(e ui.Element, tok theme.Tokens, seg DocSegment, editableDesign bool, dragSelSig *ui.Signal[[3]int], spanFn func() (int, int)) {
	if v == nil {
		return
	}
	if v.inlineEmbedRevSig == nil {
		v.inlineEmbedRevSig = ui.NewSignal(0)
	}
	e.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0))
	attachBlockSelectionOverlay(e, tok, dragSelSig, spanFn, blockSelectionOpts{
		PadY: float32(tok.Spacing4),
		Kind: blockSelectionCard,
	})
	e.Children(func() {
		ui.Dynamic(func() {
			_ = v.inlineEmbedRevSig.Get()
			v.renderEmbedCard(seg, v.frameResolvedBySpan, editableDesign, !v.ReadOnly)
		})
	})
}

// renderInlineNoteEmbedBlock renders a compact read-only note embed card (`![[note]]`)
// with cycle/self-reference detection (FS-2026-006 Item #11).
func (v *View) renderInlineNoteEmbedBlock(e ui.Element, tok theme.Tokens, noteRef string, dragSelSig *ui.Signal[[3]int], spanFn func() (int, int)) {
	if v == nil {
		return
	}
	e.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0))
	attachBlockSelectionOverlay(e, tok, dragSelSig, spanFn, blockSelectionOpts{
		PadY:       float32(tok.Spacing4),
		UseCtrlRad: true,
		Kind:       blockSelectionCard,
	})
	target := strings.TrimSpace(noteRef)
	disp := trimWikiNoteExt(target)
	isSelfCycle := false
	if v.Doc != nil {
		curTitle := strings.TrimSpace(v.Doc.Frontmatter.Title)
		if curTitle != "" && (strings.EqualFold(disp, curTitle) || strings.EqualFold(target, curTitle)) {
			isSelfCycle = true
		}
	}
	e.Children(func() {
		ui.Row().Key("note-emb:"+target).Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Elevated.Alpha(0.7)),
			style.BorderWidth(1),
			style.BorderColor(tok.BorderSubtle),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			barCol := tok.Accent.Alpha(0.65)
			if isSelfCycle {
				barCol = tok.Warning
			}
			ui.Box().Style(style.Width(3), style.Height(float32(tok.Spacing20)), style.Radius(float32(tok.ControlRadius)), style.Background(barCol), style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(firstNonEmpty(disp, target)).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Medium),
					style.TextColor(tok.Text),
					style.SingleLine(true),
					style.Ellipsis("…"),
				)
				if isSelfCycle {
					ui.Text("检测到循环嵌入，已阻断递归展开").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.WarningText),
						style.SingleLine(true),
					)
				} else {
					ui.Text("引用笔记 · 点击打开源文档").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.SingleLine(true),
					)
				}
			})
			if !isSelfCycle && v.OnOpenVaultLink != nil {
				openBtn := ui.ButtonBase().Key("note-emb-open:"+target).KeepFocus().Label("打开 "+disp).Style(
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.AccentSoftBg),
					style.NoShrink(true),
				)
				openBtn.Children(func() {
					ui.Text("打开").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Accent), style.SingleLine(true))
				})
				openBtn.OnClick(func() {
					v.OnOpenVaultLink(target)
				})
			}
		})
	})
}

// inlineGFMTableSpan describes a GFM pipe table inside a unified single-buffer editor.
type inlineGFMTableSpan struct {
	OpenLine      int
	CloseLine     int
	OpenLineStart int
	CloseLineEnd  int
	CloseRawEnd   int
	Table         *gfmTableBlock
	RawText       string
}

// scanInlineGFMTables detects GFM pipe tables outside fenced code blocks inside text.
func scanInlineGFMTables(text string) []inlineGFMTableSpan {
	if strings.IndexByte(text, '|') < 0 || !hasGFMPipeTable(text) {
		return nil
	}
	chunks := splitProseAroundGFMTables(text)
	if len(chunks) == 0 {
		return nil
	}
	var out []inlineGFMTableSpan
	for _, ch := range chunks {
		if !ch.IsTable || ch.Table == nil || ch.Start < 0 || ch.End <= ch.Start || ch.End > len(text) {
			continue
		}
		openLine := strings.Count(text[:ch.Start], "\n")
		endTrim := ch.End
		if endTrim > ch.Start && text[endTrim-1] == '\n' {
			endTrim--
		}
		if endTrim > ch.Start && text[endTrim-1] == '\r' {
			endTrim--
		}
		closeLine := strings.Count(text[:endTrim], "\n")
		closeRawEnd := ch.End
		if closeRawEnd < len(text) && closeRawEnd == endTrim {
			if text[closeRawEnd] == '\r' && closeRawEnd+1 < len(text) && text[closeRawEnd+1] == '\n' {
				closeRawEnd += 2
			} else if text[closeRawEnd] == '\n' {
				closeRawEnd++
			}
		}
		out = append(out, inlineGFMTableSpan{
			OpenLine:      openLine,
			CloseLine:     closeLine,
			OpenLineStart: ch.Start,
			CloseLineEnd:  endTrim,
			CloseRawEnd:   closeRawEnd,
			Table:         ch.Table,
			RawText:       ch.Text,
		})
	}
	return out
}

// renderInlineGFMTableBlock renders a GFM pipe table natively inside a single-buffer
// MyGo editor.Block with horizontal scrolling, wrap-first layout, drag selection overlay,
// and TSV/Markdown context menu.
func (v *View) renderInlineGFMTableBlock(e ui.Element, tok theme.Tokens, tblKey string, tbl *gfmTableBlock, editable bool, onEditSource func(), dragSelSig *ui.Signal[[3]int], spanFn func() (int, int)) {
	if v == nil || tbl == nil {
		return
	}
	e.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0))
	attachBlockSelectionOverlay(e, tok, dragSelSig, spanFn, blockSelectionOpts{
		PadY:       float32(tok.Spacing8),
		UseCtrlRad: true,
		Kind:       blockSelectionCard,
	})
	e.Children(func() {
		v.renderGFMPipeTableWidget(tok, tblKey, tbl, editable, onEditSource)
	})
}

// renderInlineMermaidBlock renders a fenced ```mermaid block natively on GPU via
// AsterCore/vizui/mermaidview with persistent zoom/pan/hover state per ordinal key,
// zero-relayout 4-theme switching, drag-select overlay, and source unfold (FS-2026-003).
func (v *View) renderInlineMermaidBlock(e ui.Element, tok theme.Tokens, stateKey string, src string, readOnly bool, onEditSource func(), dragSelSig *ui.Signal[[3]int], spanFn func() (int, int)) {
	if v == nil {
		return
	}
	if v.mermaidStates == nil {
		v.mermaidStates = map[string]*mermaidview.State{}
	}
	st := v.mermaidStates[stateKey]
	if st == nil {
		st = mermaidview.NewState(stateKey, src)
		st.ShowDotGrid = true
		v.mermaidStates[stateKey] = st
	} else {
		st.Source = src
	}
	if v.BaseDir != "" {
		st.AssetsDir = filepath.Join(v.BaseDir, "assets")
	}
	st.ReadOnly = readOnly
	st.OnEditSource = onEditSource
	c := ui.Current()
	st.OnToast = func(msg string) {
		if c != nil && strings.TrimSpace(msg) != "" {
			c.AddToast(ui.Toast{Title: msg, Type: "success"})
		}
	}
	e.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0))
	attachBlockSelectionOverlay(e, tok, dragSelSig, spanFn, blockSelectionOpts{
		PadY: float32(tok.Spacing8),
		Kind: blockSelectionCard,
	})
	e.Children(func() {
		mermaidview.Render(tok.Tokens, st)
	})
}



