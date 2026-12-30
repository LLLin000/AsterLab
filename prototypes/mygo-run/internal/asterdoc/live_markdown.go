package asterdoc

import (
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"

	"asterlab-mygo-prototype/internal/labguide"
	"asterlab-mygo-prototype/internal/theme"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

// PantryMentionItem summarizes one Pantry reagent or biosample exposed in inline `@` completions.
type PantryMentionItem struct {
	ID        string
	Name      string
	LabelCode string
	Location  string
	ItemType  string // "reagent" | "biosample"
	Status    string // "" | "normal" | "near_expiry" | "expired" | "exhausted"
}

// SlashCommandItem represents one host-registered command exposed in Live Preview `/`
// menus, inter-block `+` menus, and mobile insert drawers (populated from astercmd.Registry).
type SlashCommandItem struct {
	CommandID   string
	Label       string
	Detail      string
	Slash       string
	Kind        string
	Preset      string
	SearchTerms string
}

type liveStepRail struct {
	FirstBodyLine int
	LastBodyLine  int
	StepID        string
	IsWait        bool
	HasDuration   bool
}

type pairedStepLineSpan struct {
	OpenLine      int
	CloseLine     int
	OpenLineStart int
	OpenLineEnd   int
	OpenRawEnd    int
	CloseLineStart int
	CloseLineEnd   int
	CloseRawEnd    int
}

type liveStepBlockHooks struct {
	view           *View
	colW           float32
	inlineBlocks   bool
	editableDesign bool
	dragFrozen     bool
	dragSelSig     *ui.Signal[[3]int]
	blockSpans     map[string][2]int
	gfmHub         *GFMTableSessionHub
}

func liveBlockSpanLookup(spans map[string][2]int, key string, fallbackStart, fallbackEnd int) func() (int, int) {
	return func() (int, int) {
		if spans != nil {
			if sp, ok := spans[key]; ok {
				return sp[0], sp[1]
			}
		}
		return fallbackStart, fallbackEnd
	}
}

func containsStepTagCI(s string) bool {
	return containsStepTagCIFast(s)
}

// scanPairedStepLines pairs `<step ...>` and `</step>` tag lines inside a single
// prose buffer while skipping fenced code blocks, with zero regex calls and zero slice splits.
func scanPairedStepLines(text string) []pairedStepLineSpan {
	if !containsStepTagCIFast(text) {
		return nil
	}
	type openItem struct {
		line      int
		lineStart int
		lineEnd   int
		rawEnd    int
	}
	var stack []openItem
	var out []pairedStepLineSpan
	inFence := false
	fenceTicks := 0
	off := 0
	li := 0
	n := len(text)
	for off < n {
		nl := strings.IndexByte(text[off:], '\n')
		var rawEnd, lineEnd int
		if nl < 0 {
			rawEnd = n
			lineEnd = n
		} else {
			lineEnd = off + nl
			rawEnd = lineEnd + 1
		}
		if lineEnd > off && text[lineEnd-1] == '\r' {
			lineEnd--
		}
		lineText := text[off:lineEnd]
		trimmed := strings.TrimSpace(lineText)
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
		if len(trimmed) >= 6 && trimmed[0] == '<' {
			if isStepOpenLineFast(trimmed) {
				stack = append(stack, openItem{line: li, lineStart: off, lineEnd: lineEnd, rawEnd: rawEnd})
			} else if isStepCloseLineFast(trimmed) && len(stack) > 0 {
				op := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				out = append(out, pairedStepLineSpan{
					OpenLine:       op.line,
					CloseLine:      li,
					OpenLineStart:  op.lineStart,
					OpenLineEnd:    op.lineEnd,
					OpenRawEnd:     op.rawEnd,
					CloseLineStart: off,
					CloseLineEnd:   lineEnd,
					CloseRawEnd:    rawEnd,
				})
			}
		}
		off = rawEnd
		li++
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].OpenLine < out[j-1].OpenLine; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

type liveEditorEntry struct {
	state               *editor.State
	mounted             bool
	syncedText          string
	lastOwnedSource     string
	lastVersion         uint64
	lastActiveLn        int
	lastSelStart        int
	lastSelEnd          int
	lastFocused         bool
	lastDark            bool
	lastReadOnly        bool
	lastDocHash         uint64
	lastDocOffset       int
	lastCompletionVer   uint64
	lastCalloutFoldGen  uint64
	lastStepCollapseGen uint64
	lastLabMode         bool
	dismissedSlashVer   uint64
	toolbarSlashStart   int
	toolbarSlashLen     int
	toolbarSlashActive  bool
	slashPopupActive    bool
	mentionPopupActive  bool
	forceSync           bool
	lastDocSrcForUndo   string
	docUndoPreferred    bool
	wasFocused          bool
	parkingFocus        bool
	docOffset           int
	spanStart           int
	spanEnd             int
	hasSpan             bool
	baseStyles          []editor.LineStyle
	baseRepls           []editor.Replacement
	baseBlocks          []editor.Block
	lastBlocksSig       string
	hasContentRepls     bool
	hasStepBlocks       bool
	stepRails           []liveStepRail
	lastNLTextSig       string
	mobileTouchPending  bool
	mobileTouchSwiped   bool
	mobileTouchX        float32
	mobileTouchY        float32
	lastPointerPt       ui.Point
	pointerInside       bool
	lastPointerCtrl     bool
	lastHoverCueStart   int
	lastHoverCueEnd     int
	hoverCueSig         *ui.Signal[int]
	semanticCues        []inlineSemanticCue
	semanticCuesStale   bool
	cachedLineCount     int
	cachedBufLen        int
	structuralLines     map[int]bool
	cachedActiveLineSig uint64
	cachedActiveCanSkip bool
	plainCursorLines    []bool
	lastVisBand         int
	lastFrameEnvHash    uint64
	lastStepMetaHash    uint64
	lastStylesSig       uint64
	lastReplsSig        uint64
	lastDiagsSig        uint64
	lastInlaysSig       uint64
	lastThemeSig             uint64
	lastTextBgsSig           uint64
	lastLineBgsSig           uint64
	lastSemToksSig           uint64
	lastDecorApplied         bool
	eofPadPressActive        bool
	eofPadPressDragged       bool
	eofPadPressPt            ui.Point
	pointerDown              bool
	pointerDragging          bool
	pointerDownPt            ui.Point
	dragSelectedVisualFreeze bool
	dragBlurred              bool
	dragSelSig               *ui.Signal[[3]int]
	blockSpans               map[string][2]int
	frozenBlockSpans         [][2]int
	gfmHub                   *GFMTableSessionHub
	stepID                   string
	edEl                     ui.Element
	onCommit                 func(nextText string) (ownedSource string)
	pendingPatches           []pendingExternalPatch
	hasPendingExternal       bool
	wasComposing             bool
}

// PatchUndoMode selects how a surgical patch interacts with editor.Buffer's
// native Undo/Redo history (XC-2026-001).
type PatchUndoMode uint8

const (
	// PatchUndoLocal enters the active editor's unified Ctrl+Z timeline via
	// EndGroup -> Transact -> NameStep -> Edit.
	PatchUndoLocal PatchUndoMode = iota
	// PatchUndoRemote applies via Buffer.EditRemote so passive external sync
	// (fsnotify, remote merge, doc undo/redo mirror) rebases non-overlapping
	// local undo steps without pushing a new undo step.
	PatchUndoRemote
)

const maxPendingExternalPatches = 64

type pendingExternalPatch struct {
	baseText   string
	nextText   string
	origin     string
	undoLabel  string
	mode       PatchUndoMode
	enqueuedAt int64
}

// applyToEditorBuffer is the single sanctioned entry point for injecting
// surgical edits into an active editor.Buffer without calling Buffer.Reset.
func applyToEditorBuffer(buf *editor.Buffer, mode PatchUndoMode, undoLabel string, edits []editor.Edit) {
	if buf == nil || len(edits) == 0 {
		return
	}
	if mode == PatchUndoRemote {
		buf.EditRemote(edits...)
		return
	}
	buf.EndGroup()
	buf.Transact(func() {
		if undoLabel != "" {
			buf.NameStep(undoLabel)
		}
		buf.Edit(edits...)
	})
}

// applySurgicalTextPatchToBuffer computes a UTF-8 rune-safe minimal byte diff
// between buf's current text and nextText and applies it via applyToEditorBuffer.
// Returns (applied, deltaBytes).
func applySurgicalTextPatchToBuffer(buf *editor.Buffer, nextText string, mode PatchUndoMode, origin, undoLabel string) (bool, int) {
	if buf == nil {
		return false, 0
	}
	curBuf := strings.ReplaceAll(buf.String(), "\r\n", "\n")
	patch, changed := coreasterdoc.ComputeMinimalDiffPatch(curBuf, nextText, origin, undoLabel)
	if !changed {
		return false, 0
	}
	delta := len(patch.Replacement) - (patch.ByteEnd - patch.ByteStart)
	applyToEditorBuffer(buf, mode, undoLabel, []editor.Edit{{
		Start: patch.ByteStart,
		End:   patch.ByteEnd,
		Text:  patch.Replacement,
	}})
	return true, delta
}

// enqueuePendingExternalPatch buffers an external update while IME composition
// is active so candidate windows are never interrupted and updates are never
// silently dropped (XC-2026-001 §3.2).
func enqueuePendingExternalPatch(entry *liveEditorEntry, baseText, nextText string, mode PatchUndoMode, origin, undoLabel string) {
	if entry == nil || baseText == nextText {
		return
	}
	item := pendingExternalPatch{
		baseText:   baseText,
		nextText:   nextText,
		origin:     origin,
		undoLabel:  undoLabel,
		mode:       mode,
		enqueuedAt: time.Now().UnixNano(),
	}
	// Coalesce consecutive updates from the same origin/label to avoid unbounded churn.
	if n := len(entry.pendingPatches); n > 0 {
		last := &entry.pendingPatches[n-1]
		if last.origin == origin && last.undoLabel == undoLabel && last.mode == mode {
			last.nextText = nextText
			last.enqueuedAt = item.enqueuedAt
			entry.hasPendingExternal = true
			return
		}
	}
	if len(entry.pendingPatches) >= maxPendingExternalPatches {
		// Evict oldest coalesced entry while keeping FIFO ordering of recent updates.
		copy(entry.pendingPatches, entry.pendingPatches[1:])
		entry.pendingPatches[len(entry.pendingPatches)-1] = item
	} else {
		entry.pendingPatches = append(entry.pendingPatches, item)
	}
	entry.hasPendingExternal = true
}

// flushPendingExternalPatches replays queued external updates after IME
// composition ends. Disjoint user IME edits and external patches are both
// preserved via UTF-8 rune-safe offset rebasing; overlapping edits preserve
// the user's freshly committed IME text instead of silently clobbering it.
func flushPendingExternalPatches(entry *liveEditorEntry) (appliedAny bool, mergedWithLocal bool, skippedConflict bool, finalText string) {
	if entry == nil || entry.state == nil || entry.state.Buffer == nil || len(entry.pendingPatches) == 0 {
		return false, false, false, ""
	}
	if entry.mounted && ui.Untrack(entry.state.Composing) {
		return false, false, false, ""
	}
	queue := entry.pendingPatches
	entry.pendingPatches = nil
	entry.hasPendingExternal = false

	buf := entry.state.Buffer
	curBuf := strings.ReplaceAll(buf.String(), "\r\n", "\n")
	for _, item := range queue {
		extPatch, ok := coreasterdoc.ComputeMinimalDiffPatch(item.baseText, item.nextText, item.origin, item.undoLabel)
		if !ok {
			continue
		}
		if curBuf == item.baseText {
			applyToEditorBuffer(buf, item.mode, item.undoLabel, []editor.Edit{{
				Start: extPatch.ByteStart,
				End:   extPatch.ByteEnd,
				Text:  extPatch.Replacement,
			}})
			curBuf = strings.ReplaceAll(buf.String(), "\r\n", "\n")
			appliedAny = true
			continue
		}
		userPatch, userChanged := coreasterdoc.ComputeMinimalDiffPatch(item.baseText, curBuf, "ime", "")
		if !userChanged {
			applyToEditorBuffer(buf, item.mode, item.undoLabel, []editor.Edit{{
				Start: extPatch.ByteStart,
				End:   extPatch.ByteEnd,
				Text:  extPatch.Replacement,
			}})
			curBuf = strings.ReplaceAll(buf.String(), "\r\n", "\n")
			appliedAny = true
			continue
		}
		switch {
		case extPatch.ByteEnd <= userPatch.ByteStart:
			// External patch lies strictly before the user's IME edit: apply directly.
			s, e := coreasterdoc.SnapPatchRangeToRuneBounds(curBuf, extPatch.ByteStart, extPatch.ByteEnd)
			applyToEditorBuffer(buf, item.mode, item.undoLabel, []editor.Edit{{
				Start: s,
				End:   e,
				Text:  extPatch.Replacement,
			}})
			curBuf = strings.ReplaceAll(buf.String(), "\r\n", "\n")
			appliedAny = true
			mergedWithLocal = true
		case extPatch.ByteStart >= userPatch.ByteEnd:
			// External patch lies strictly after the user's IME edit: rebase offsets.
			s := coreasterdoc.RebaseOffset(extPatch.ByteStart, userPatch.ByteStart, userPatch.ByteEnd, len(userPatch.Replacement))
			e := coreasterdoc.RebaseOffset(extPatch.ByteEnd, userPatch.ByteStart, userPatch.ByteEnd, len(userPatch.Replacement))
			s, e = coreasterdoc.SnapPatchRangeToRuneBounds(curBuf, s, e)
			applyToEditorBuffer(buf, item.mode, item.undoLabel, []editor.Edit{{
				Start: s,
				End:   e,
				Text:  extPatch.Replacement,
			}})
			curBuf = strings.ReplaceAll(buf.String(), "\r\n", "\n")
			appliedAny = true
			mergedWithLocal = true
		default:
			// Overlapping edit on the exact same byte range: keep the user's freshly
			// committed IME text rather than silently overwriting it.
			skippedConflict = true
		}
	}
	if appliedAny {
		entry.syncedText = curBuf
		entry.lastVersion = ^uint64(0)
		entry.lastActiveLn = -1
		entry.lastOwnedSource = ""
		entry.docUndoPreferred = true
	}
	return appliedAny, mergedWithLocal, skippedConflict, curBuf
}

type liveEditorWatchKey struct {
	ver       uint64
	composing bool
	activeLn  int
	selStart  int
	selEnd    int
	focused   bool
	visBand   int
}

type liveFrameDecorCtx struct {
	stepTree          *StepTree
	resolvedBySpan    map[int]ResolvedRelation
	usedAnchors       map[string]bool
	pairedCloseStarts map[int]bool
	visFirst          int
	visLast           int
	plainLines        []bool
	textBgs           []editor.TextBackground
	lineBgs           []editor.LineBackground
	semToks           []editor.SemanticToken
	frozenBlockSpans  [][2]int
}

type wikiBracketMatch struct {
	start       int
	end         int
	isEmbed     bool
	targetStart int
	targetEnd   int
	aliasStart  int
	aliasEnd    int
}

// scanLineWikiBrackets finds `[[target]]`, `[[target|alias]]`, and `![[embed]]`
// spans on a single line while allowing single `]` inside target or alias
// (e.g. `[[GelMA+10% (Batch #2) [final] & pH7.4]]`, `[[file [v2]|Alias [1]]]`).
func scanLineWikiBrackets(line string) []wikiBracketMatch {
	if !strings.Contains(line, "[[") {
		return nil
	}
	var out []wikiBracketMatch
	n := len(line)
	for i := 0; i+3 < n; {
		idx := strings.Index(line[i:], "[[")
		if idx < 0 {
			break
		}
		openPos := i + idx
		start := openPos
		isEmbed := false
		if openPos > 0 && line[openPos-1] == '!' {
			isEmbed = true
			start = openPos - 1
		}
		innerStart := openPos + 2
		closeIdx := strings.Index(line[innerStart:], "]]")
		if closeIdx < 0 {
			break
		}
		innerEnd := innerStart + closeIdx
		// If the target or alias itself ends with `]` (e.g. `[[note [final]]]`),
		// advance so the final two `]` close the wikilink while inner `]` stays inside.
		for innerEnd+2 < n && line[innerEnd+2] == ']' {
			innerEnd++
		}
		// If another `[[` appears before `]]`, advance to the later `[[` so
		// unmatched `[[ foo [[bar]]` still matches `[[bar]]`.
		if nested := strings.Index(line[innerStart:innerEnd], "[["); nested >= 0 {
			i = innerStart + nested
			continue
		}
		end := innerEnd + 2
		targetStart, targetEnd := innerStart, innerEnd
		aliasStart, aliasEnd := -1, -1
		if pipe := strings.IndexByte(line[innerStart:innerEnd], '|'); pipe >= 0 {
			targetEnd = innerStart + pipe
			aliasStart = innerStart + pipe + 1
			aliasEnd = innerEnd
		}
		if strings.TrimSpace(line[targetStart:targetEnd]) != "" {
			out = append(out, wikiBracketMatch{
				start:       start,
				end:         end,
				isEmbed:     isEmbed,
				targetStart: targetStart,
				targetEnd:   targetEnd,
				aliasStart:  aliasStart,
				aliasEnd:    aliasEnd,
			})
		}
		i = end
	}
	return out
}

// trimWikiNoteExt strips only recognized note extensions (`.md`, `.asterml`) from
// a wikilink target display name so decimal names like `pH7.4` are preserved intact.
func trimWikiNoteExt(target string) string {
	base := filepath.Base(strings.TrimSpace(target))
	lower := strings.ToLower(base)
	switch {
	case strings.HasSuffix(lower, ".md"):
		return base[:len(base)-len(".md")]
	case strings.HasSuffix(lower, ".asterml"):
		return base[:len(base)-len(".asterml")]
	default:
		return base
	}
}

// stripInvisibleArtifacts removes UTF-8 BOM (\ufeff) and zero-width spaces (\u200b)
// that commonly leak from PDF/browser copy-paste and corrupt Markdown syntax on disk.
func stripInvisibleArtifacts(s string) (string, bool) {
	if !strings.Contains(s, "\ufeff") && !strings.Contains(s, "\u200b") {
		return s, false
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\ufeff' || r == '\u200b' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String(), true
}

// proseNeedsStructuralRebuild reports whether a prose edit actually added or removed
// segment-splitting syntax (code fences, <step> tags, embeds, footnotes, modules, pipe tables,
// or callout/quote blocks) that requires View to re-segment.
func proseNeedsStructuralRebuild(prevText, nextText string) bool {
	boolInt := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	sig := func(s string) [6]int {
		return [6]int{
			strings.Count(s, "```"),
			strings.Count(s, "![["),
			strings.Count(s, "[^"),
			strings.Count(s, "<!-- aster:"),
			boolInt(strings.Contains(s, "|") && hasGFMPipeTable(s)),
			boolInt(hasCalloutOrQuoteInProse(s)),
		}
	}
	return sig(prevText) != sig(nextText)
}

func (v *View) shiftSpansAfterEdit(editedKey string, oldEnd, delta int) {
	if v == nil || delta == 0 || len(v.liveEditors) == 0 {
		return
	}
	for otherKey, other := range v.liveEditors {
		if otherKey == editedKey || other == nil {
			continue
		}
		if other.docOffset >= oldEnd {
			other.docOffset += delta
			if other.lastDocOffset >= oldEnd {
				other.lastDocOffset += delta
			}
			for i := range other.semanticCues {
				if other.semanticCues[i].Kind == inlineCueLegacyDilution {
					other.semanticCues[i].LegacyGlobalStart += delta
					other.semanticCues[i].LegacyGlobalEnd += delta
				}
			}
		}
		if other.hasSpan && other.spanStart >= oldEnd {
			other.spanStart += delta
			other.spanEnd += delta
		}
	}
}

func mixHash64(h, x uint64) uint64 {
	h ^= x + 0x9e3779b97f4a7c15 + (h << 6) + (h >> 2)
	return h
}

func (v *View) prepareLiveFrameCache(src string, stepTree *StepTree, resolvedBySpan map[int]ResolvedRelation, fnDoc *FootnoteDoc) {
	if v == nil {
		return
	}
	pantrySnaps := v.pantrySnapshotsForInlineCalc()
	pantryByKey := make(map[string]PantryMentionItem, len(v.PantryCompletionItems)*2)
	var envHash uint64 = 14695981039346656037
	for _, pm := range v.PantryCompletionItems {
		envHash = mixHash64(envHash, FastSourceHash(pm.ID+"|"+pm.Status+"|"+pm.Location+"|"+pm.LabelCode, ""))
		if pm.LabelCode != "" {
			pantryByKey[pm.LabelCode] = pm
		}
		if pm.ID != "" {
			pantryByKey[pm.ID] = pm
		}
		if pm.Name != "" {
			pantryByKey[pm.Name] = pm
		}
	}
	for _, ps := range pantrySnaps {
		envHash = mixHash64(envHash, FastSourceHash(fmt.Sprintf("%s|%s|%.6g|%s|%s|%s|%s", ps.ID, ps.Name, ps.RemainingQty, ps.QtyUnit, ps.Status, ps.ExpiresOn, ps.Notes), ""))
	}
	if v.openDilutionPopoverKey != "" {
		envHash = mixHash64(envHash, FastSourceHash(v.openDilutionPopoverKey, ""))
	}
	if v.fatalBannerRevSig != nil {
		envHash = mixHash64(envHash, uint64(v.fatalBannerRevSig.Peek()+1))
	}

	var fnHash uint64
	hasFN := fnDoc != nil && len(fnDoc.Entries) > 0
	if hasFN {
		fnHash = mixHash64(uint64(len(fnDoc.Entries)), FastSourceHash(v.pillHoveredFNID+"|"+v.railHoveredFNID+"|"+v.editingFootnoteID+"|"+v.openFootnotePopoverID, ""))
		for _, fe := range fnDoc.Entries {
			fnHash = mixHash64(fnHash, FastSourceHash(fe.ID, fe.Body)^uint64(fe.Number))
		}
	}

	var relHash uint64
	if len(resolvedBySpan) > 0 {
		relHash = uint64(len(resolvedBySpan))
		for sp, rr := range resolvedBySpan {
			itemH := uint64(sp) ^ FastSourceHash(rr.SourceKind, strings.Join(rr.Issues, ";"))
			for _, ctx := range rr.Contexts {
				itemH ^= FastSourceHash(ctx.ObjectID, ctx.SubTarget)
			}
			relHash ^= itemH
		}
	}

	pairedCloseStarts := map[int]bool{}
	var stepMetaHash uint64
	if stepTree != nil && len(stepTree.Flat) > 0 {
		stepMetaHash = uint64(len(stepTree.Flat))
		for _, sn := range stepTree.Flat {
			if sn == nil {
				continue
			}
			stepMetaHash = mixHash64(stepMetaHash, FastSourceHash(sn.ID+"|"+sn.Number+"|"+sn.SourceKind, sn.Title))
			if sn.IsStepTag && sn.CloseTagStart >= sn.OpenTagEnd && sn.CloseTagEnd > sn.CloseTagStart {
				pairedCloseStarts[sn.CloseTagStart] = true
			}
		}
	}

	usedAnchors := map[string]bool{}
	if v.Doc != nil && len(v.Doc.Modules) > 0 {
		flatMods, _ := flattenModules(v.Doc.Modules)
		for _, fm := range flatMods {
			if fm.Kind == "timer" && strings.EqualFold(textValue(fm.Data, "mode"), "window") {
				if anc := strings.TrimSpace(strings.TrimPrefix(textValue(fm.Data, "anchor"), "#")); anc != "" {
					usedAnchors[anc] = true
				}
			}
		}
	}

	v.frameCacheActive = true
	v.frameCacheDocPtr = v.Doc
	v.frameEnvHash = envHash
	v.frameFootnotesHash = fnHash
	v.frameRelationsHash = relHash
	v.frameStepMetaHash = stepMetaHash
	v.framePantrySnaps = pantrySnaps
	v.framePantryByKey = pantryByKey
	v.frameDocFN = fnDoc
	v.frameDocHasFootnotes = hasFN
	v.frameStepTree = stepTree
	v.frameResolvedBySpan = resolvedBySpan
	v.frameUsedAnchors = usedAnchors
	v.framePairedCloseStarts = pairedCloseStarts
}

func (v *View) ensureLiveFrameCache() {
	if v == nil {
		return
	}
	if v.frameCacheActive && v.frameCacheDocPtr == v.Doc {
		return
	}
	var src string
	var stepTree *StepTree
	var resolvedBySpan map[int]ResolvedRelation
	var fnDoc *FootnoteDoc
	if v.Doc != nil {
		src = v.Doc.Source
		stepTree = CachedParseStepTree(src, v.Doc, -1)
		rels := CachedResolveRelations(v.Doc)
		if len(rels) > 0 {
			resolvedBySpan = make(map[int]ResolvedRelation, len(rels))
			for _, rr := range rels {
				if rr.SourceKind == "inline" {
					resolvedBySpan[rr.SpanStart] = rr
				}
			}
		}
		if HasFootnotes(src) {
			fnDoc = v.parsedFootnotes()
		}
	}
	v.prepareLiveFrameCache(src, stepTree, resolvedBySpan, fnDoc)
}

func (v *View) segmentDepHash(segText string, docOffset int) uint64 {
	h := v.frameEnvHash
	if strings.Contains(segText, "[^") {
		h = mixHash64(h, v.frameFootnotesHash)
	}
	if strings.Contains(segText, "{@") {
		h = mixHash64(h, v.frameRelationsHash)
		h = mixHash64(h, uint64(docOffset+1))
	}
	if strings.Contains(segText, "#") {
		h = mixHash64(h, v.frameStepMetaHash)
	}
	if strings.Contains(segText, "[!") || strings.Contains(segText, "<step") || strings.Contains(segText, "</step") || strings.Contains(segText, "<STEP") || strings.Contains(segText, "</STEP") {
		h = mixHash64(h, v.frameStepMetaHash)
		h = mixHash64(h, uint64(docOffset+1))
	}
	if strings.Contains(segText, "{{@") && v.Doc != nil {
		h = mixHash64(h, FastSourceHash("", v.Doc.Source))
	}
	return h
}

const (
	inlineCueWikiLink    inlineCueKind = inlineCueLegacyDilution + 1
	inlineCueCage        inlineCueKind = inlineCueLegacyDilution + 2
	inlineCuePluginURI   inlineCueKind = inlineCueLegacyDilution + 3
	inlineCueExternalURL inlineCueKind = inlineCueLegacyDilution + 4
)

var (
	reMDHeading       = regexp.MustCompile(`^(#{1,6})([ \t]+)`)
	reMDCalloutHeader = regexp.MustCompile(`(?i)^[ \t]*>[ \t]*\[!(note|abstract|summary|tldr|info|todo|tip|hint|important|success|check|done|question|help|faq|warning|caution|attention|failure|fail|missing|danger|error|bug|example|quote|cite|obs|observation|dev|deviation)\]([+-])?[ \t]*(.*)$`)
	reMDEmojiCallout  = regexp.MustCompile(`^[ \t]*>[ \t]*(⚠️|⚠|💡|📌|❗|ℹ️|ℹ|✅)[ \t]*`)
	reMDBlockquote    = regexp.MustCompile(`^[ \t]*>[ \t]?`)
	reMDTask          = regexp.MustCompile(`^([ \t]*)([-*+][ \t]+)\[([ xX])\]`)
	reMDTaskLive      = regexp.MustCompile(`^([ \t]*)([-*+][ \t]+)\[([ xX])\][ \t]`)
	reMDBullet        = regexp.MustCompile(`^([ \t]*)([-*+])([ \t]+)`)
	reMDBold          = regexp.MustCompile(`\*\*([^*\r\n]+?)\*\*`)
	reMDItalic        = regexp.MustCompile(`(?:^|[^*])\*([^*\r\n]+?)\*(?:[^*]|$)`)
	reMDCode          = regexp.MustCompile("`([^`\r\n]+?)`")
	reMDStrike        = regexp.MustCompile(`~~([^~\r\n]+?)~~`)
	reMDInlineMention = regexp.MustCompile(`\[@([^\]\r\n]+)\]\((asterlab://(?:pantry\?code|vivarium\?cage)=[^)\r\n]+|#[A-Za-z0-9_.:-]+)\)`)
	reMDPluginLink    = regexp.MustCompile(`\[([^\]\r\n]+)\]\(([a-zA-Z][a-zA-Z0-9+.-]{1,31}://[^)\s\r\n]+)\)`)
	reMDFootnoteRef   = regexp.MustCompile(`\[\^([^\s\]\r\n]+)\]`)
	reMDDisplayMath   = regexp.MustCompile(`^\s*\$\$(.+?)\$\$\s*$`)
	reMDInlineMath    = regexp.MustCompile(`\$([^\$\r\n]+?)\$`)
	rePlainSciPower     = regexp.MustCompile(`\b(?:10|[a-zA-Z]{1,3})\^(?:\{[+-]?[0-9a-zA-Z]+\}|[+-]?[0-9]+)`)
	reAtomicNumberToken = regexp.MustCompile(`\d+(?:[.,]\d+)+`)
)

func isPluginLinkScheme(href string) bool {
	idx := strings.Index(href, "://")
	if idx <= 0 {
		return false
	}
	scheme := strings.ToLower(strings.TrimSpace(href[:idx]))
	switch scheme {
	case "", "http", "https", "file", "mailto", "asterlab":
		return false
	default:
		return true
	}
}

func liveEditorTheme(t *ui.Theme, tok theme.Tokens) *editor.Theme {
	ct := editor.DefaultTheme(t)
	ct.Background = style.Transparent
	ct.Text = tok.Text
	ct.Cursor = tok.Accent
	if tok.Dark {
		ct.Selection = tok.Accent.Alpha(0.22)
		ct.InactiveSelection = tok.Accent.Alpha(0.12)
	} else {
		ct.Selection = tok.Accent.Alpha(0.14)
		ct.InactiveSelection = tok.Accent.Alpha(0.08)
	}
	ct.ActiveLine = style.Transparent
	ct.MatchingBracket = style.Transparent
	ct.Occurrence = style.Transparent
	ct.Error = tok.Danger
	ct.Warning = tok.Warning
	ct.Info = tok.Accent
	ct.Hint = tok.TextMuted
	ct.Tokens[editor.TokenHeading] = editor.TokenStyle{Color: tok.Text, Bold: true}
	ct.Tokens[editor.TokenStrong] = editor.TokenStyle{Color: tok.Text, Bold: true}
	ct.Tokens[editor.TokenEmphasis] = editor.TokenStyle{Color: tok.Text, Italic: true}
	ct.Tokens[editor.TokenInserted] = editor.TokenStyle{Color: tok.Text, Bold: true, Italic: true}
	ct.Tokens[editor.TokenDeleted] = editor.TokenStyle{Color: tok.TextMuted, Strikethrough: true}
	ct.Tokens[editor.TokenLink] = editor.TokenStyle{Color: tok.Accent, Underline: true}
	ct.Tokens[editor.TokenCode] = editor.TokenStyle{Color: tok.Accent, Font: "monospace"}
	ct.Tokens[editor.TokenRegexp] = editor.TokenStyle{Color: tok.Accent.Alpha(0.84), Italic: true}
	ct.Tokens[editor.TokenComment] = editor.TokenStyle{Color: tok.TextMuted, Italic: true}
	return ct
}

// ShouldTriggerSlashAt reports whether a `/` completion menu should open at cursor offset
// in text. It triggers ONLY at the beginning of a line (optional leading whitespace) followed
// by `/` and word/query characters — never inside `1/1000`, file paths, URLs, or code.
func ShouldTriggerSlashAt(text string, cursor int) (startOff int, query string, ok bool) {
	if cursor <= 0 || cursor > len(text) {
		return 0, "", false
	}
	lineStart := strings.LastIndexByte(text[:cursor], '\n') + 1
	before := text[lineStart:cursor]
	trimmedLeft := strings.TrimLeft(before, " \t")
	if !strings.HasPrefix(trimmedLeft, "/") {
		return 0, "", false
	}
	slashIdx := lineStart + (len(before) - len(trimmedLeft))
	q := text[slashIdx+1 : cursor]
	// Reject path-like or numeric-like strings containing another '/' or whitespace
	if strings.ContainsAny(q, "/ \t\\:") {
		return 0, "", false
	}
	return slashIdx, q, true
}

// isEmptyHeadingLine reports whether line matches a Markdown heading prefix (`# ` .. `#### `)
// with no heading text after it (e.g. `## `). Pressing Enter on such a line exits heading mode.
func isEmptyHeadingLine(line string) (prefixLen int, ok bool) {
	m := reMDHeading.FindStringSubmatchIndex(line)
	if m == nil {
		return 0, false
	}
	if strings.TrimSpace(line[m[1]:]) == "" {
		return len(line), true
	}
	return 0, false
}

// GuardStepHeadingPrefix protects existing `#@` / `##@` heading-step lines against
// accidental prefix deletion when a user clicks a step title and presses Backspace.
// If the line still has non-empty title content, the step anchor prefix is silently
// restored so the step card never shatters into plain prose; if the user intentionally
// cleared the entire line empty, deletion is allowed.
func GuardStepHeadingPrefix(prevText, nextText string) (guarded string, changed bool) {
	if prevText == nextText || !strings.Contains(prevText, "#@") {
		return nextText, false
	}
	prevLines := strings.Split(prevText, "\n")
	nextLines := strings.Split(nextText, "\n")
	if len(prevLines) != len(nextLines) {
		return nextText, false
	}
	didChange := false
	for i := range prevLines {
		pLine := strings.TrimRight(prevLines[i], "\r")
		nLine := strings.TrimRight(nextLines[i], "\r")
		if pLine == nLine {
			continue
		}
		pHS, wasStep := ParseHeadingStepLine(pLine)
		if !wasStep || !pHS.IsLegacy {
			continue
		}
		if _, stillStep := ParseHeadingStepLine(nLine); stillStep {
			continue
		}
		trimmedNext := strings.TrimSpace(nLine)
		if trimmedNext == "" {
			continue
		}
		prefix := pLine[:pHS.PrefixEnd]
		// Only restore if the user edited/deleted inside the `#@ ` prefix rather than pasting a whole new block.
		cleanNext := strings.TrimLeft(nLine, "#@ \t")
		if cleanNext == "" {
			continue
		}
		nextLines[i] = prefix + cleanNext
		didChange = true
	}
	if !didChange {
		return nextText, false
	}
	return strings.Join(nextLines, "\n"), true
}

// isBareStepPrefixLine reports whether a line is an incomplete `#@` / `##@` step prefix
// with no title yet. Such lines must never collapse or swallow surrounding steps.
func isBareStepPrefixLine(line string) bool {
	tr := strings.TrimSpace(line)
	if !strings.HasPrefix(tr, "#") {
		return false
	}
	i := 0
	for i < len(tr) && tr[i] == '#' {
		i++
	}
	return i > 0 && i < len(tr) && tr[i] == '@' && strings.TrimSpace(tr[i+1:]) == ""
}

type liveFootnoteHooks struct {
	doc           *FootnoteDoc
	showSide      bool
	mobileCompact bool
	editable      bool
	onHover       func(id string)
	isActiveFN    func(id string) bool
	isPopOpen     func(id string) bool
	setPopOpen    func(id string, open bool)
	onClickFN     func(id string)
	renderPop     func(c *ui.Context, tok theme.Tokens, fn FootnoteEntry, editable bool)
	renderPreview func(panel ui.Element, tok theme.Tokens, fn FootnoteEntry, editable bool)
}

type liveCalloutHooks struct {
	labMode       bool
	dark          bool
	isFolded      func(key, foldMod, tone string) bool
	onToggleFold  func(key string, nextFolded bool)
	onToggleTimer func(moduleID string)
	lookupReagent     func(codeOrName string) (ReagentCapsuleInfo, bool)
	enrichReagent     func(codeOrID string)
	isEnriching       func(codeOrID string) bool
	enrichNotice      func(codeOrID string) string
	lookupCage        func(codeOrID string) (CageHoverInfo, bool)
	pantrySnaps       []labguide.PantryStockSnapshot
	openDilutionKey     string
	setOpenDilution     func(key, tokenStr string)
	renderDilutionPop   func(anchor ui.Element, popKey, tokenStr string, globalStart, globalEnd int)
	onToggleHeadingRole func(absLineStart int, asStep bool)
	onOpenPluginURI     func(rawURI string) bool
}

// ComputeLivePreviewDecorations builds MyGo editor LineStyles, Replacements, and Diagnostics
// for Obsidian-style Live Preview: non-active lines hide Markdown syntax markers, render
// headings at display sizes, replace `- [ ]`/`- [x]` with interactive native checkboxes, and
// replace `{@...}` scientific relation blocks with interactive chips; the active cursor line
// reveals raw Markdown syntax for frictionless editing.
func ComputeLivePreviewDecorations(
	text string,
	activeLine int,
	focused bool,
	t *ui.Theme,
	tok theme.Tokens,
	doc *Document,
	docOffset int,
	allowCheckToggle bool,
	onToggleCheck func(start, end int, checked bool),
	onClickTarget func(objID, sub string),
) (styles []editor.LineStyle, repls []editor.Replacement, diags []editor.Diagnostic) {
	return computeLivePreviewDecorationsFull(text, activeLine, focused, t, tok, doc, docOffset, allowCheckToggle, nil, nil, nil, onToggleCheck, onClickTarget, nil, nil)
}

func computeLivePreviewDecorationsFull(
	text string,
	activeLine int,
	focused bool,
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
) (styles []editor.LineStyle, repls []editor.Replacement, diags []editor.Diagnostic) {
	styles, repls, diags, _ = computeLivePreviewDecorationsCore(
		text, activeLine, focused, t, tok, doc, docOffset, allowCheckToggle,
		pantryByKey, fnHooks, calloutHooks, onToggleCheck, onClickTarget, onLocatePantry, onOpenVault, nil,
	)
	return styles, repls, diags
}

func computeLivePreviewDecorationsCore(
	text string,
	activeLine int,
	focused bool,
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
) (styles []editor.LineStyle, repls []editor.Replacement, diags []editor.Diagnostic, inlays []editor.Inlay) {
	styles, repls, diags, inlays, _, _ = computeLivePreviewDecorationsEx(
		text, activeLine, -1, -1, focused, t, tok, doc, docOffset, allowCheckToggle,
		pantryByKey, fnHooks, calloutHooks, nil, onToggleCheck, onClickTarget, onLocatePantry, onOpenVault, frameCtx,
	)
	return styles, repls, diags, inlays
}

func computeLivePreviewDecorationsEx(
	text string,
	activeLine int,
	selStart int,
	selEnd int,
	focused bool,
	t *ui.Theme,
	tok theme.Tokens,
	doc *Document,
	docOffset int,
	allowCheckToggle bool,
	pantryByKey map[string]PantryMentionItem,
	fnHooks *liveFootnoteHooks,
	calloutHooks *liveCalloutHooks,
	stepHooks *liveStepBlockHooks,
	onToggleCheck func(start, end int, checked bool),
	onClickTarget func(objID, sub string),
	onLocatePantry func(code string),
	onOpenVault func(relPath string),
	frameCtx *liveFrameDecorCtx,
) (styles []editor.LineStyle, repls []editor.Replacement, diags []editor.Diagnostic, inlays []editor.Inlay, blocks []editor.Block, stepRails []liveStepRail) {
	fontFamily := "sans-serif"
	if t != nil && t.Font != "" {
		fontFamily = t.Font
	}
	selLo, selHi := selStart, selEnd
	if selLo > selHi {
		selLo, selHi = selHi, selLo
	}
	hasSel := focused && selLo >= 0 && selHi > selLo
	curOff := selStart
	spanTouched := func(absS, absE int) bool {
		if !focused || selStart < 0 || selEnd < 0 {
			return false
		}
		if hasSel {
			return selHi > absS && selLo < absE
		}
		return curOff >= absS && curOff < absE
	}
	lines := strings.SplitAfter(text, "\n")
	lineStart := 0
	inCodeFence := false
	fenceTicks := 0
	inFootnoteDef := false
	activeCalloutTone := ""
	activeCalloutFolded := false

	calloutEndLine := map[int]int{}
	if strings.Contains(text, "[!") {
		curHdr := -1
		scanFence := false
		scanTicks := 0
		for li, rl := range lines {
			lt := strings.TrimRight(rl, "\r\n")
			tr := strings.TrimSpace(lt)
			if !scanFence {
				if tk := countLeadingBackticks(tr); tk >= 3 {
					scanFence = true
					scanTicks = tk
					curHdr = -1
					continue
				}
			} else {
				if isClosingBacktickFence(tr, scanTicks) {
					scanFence = false
					scanTicks = 0
				}
				continue
			}
			if reMDCalloutHeader.FindStringSubmatchIndex(lt) != nil {
				curHdr = li
				calloutEndLine[curHdr] = li
			} else if curHdr >= 0 && reMDBlockquote.FindStringSubmatchIndex(lt) != nil {
				calloutEndLine[curHdr] = li
			} else {
				curHdr = -1
			}
		}
	}

	var stepTree *StepTree
	var resolvedBySpan map[int]ResolvedRelation
	var usedAnchors map[string]bool
	var pairedCloseStarts map[int]bool
	if frameCtx != nil {
		stepTree = frameCtx.stepTree
		resolvedBySpan = frameCtx.resolvedBySpan
		usedAnchors = frameCtx.usedAnchors
		pairedCloseStarts = frameCtx.pairedCloseStarts
	} else if doc != nil {
		resolvedAll := CachedResolveRelations(doc)
		stepTree = CachedParseStepTree(doc.Source, doc, -1)
		usedAnchors = map[string]bool{}
		flatMods, _ := flattenModules(doc.Modules)
		for _, fm := range flatMods {
			if fm.Kind == "timer" && strings.EqualFold(textValue(fm.Data, "mode"), "window") {
				if anc := strings.TrimSpace(strings.TrimPrefix(textValue(fm.Data, "anchor"), "#")); anc != "" {
					usedAnchors[anc] = true
				}
			}
		}
		if len(resolvedAll) > 0 {
			resolvedBySpan = make(map[int]ResolvedRelation, len(resolvedAll))
			for _, rr := range resolvedAll {
				if rr.SourceKind == "inline" {
					resolvedBySpan[rr.SpanStart] = rr
				}
			}
		}
		if stepTree != nil && len(stepTree.Flat) > 0 {
			pairedCloseStarts = map[int]bool{}
			for _, sn := range stepTree.Flat {
				if sn != nil && sn.IsStepTag && sn.CloseTagStart >= sn.OpenTagEnd && sn.CloseTagEnd > sn.CloseTagStart {
					pairedCloseStarts[sn.CloseTagStart] = true
				}
			}
		}
	}

	// Scan paired `<step ...>` .. `</step>` blocks inside this single buffer for native editor.Block
	// headers, left step rails, fold-hiding, and atomic syntax reveal on caret/selection.
	hasStepTagsInSeg := containsStepTagCI(text)
	var pairedSteps []pairedStepLineSpan
	var handledStepLine map[int]bool
	var collapsedSkipLines map[int]bool
	if hasStepTagsInSeg {
		pairedSteps = scanPairedStepLines(text)
		if len(pairedSteps) > 0 {
			var tagSteps []*StepNode
			if stepTree != nil {
				for _, cand := range stepTree.Flat {
					if cand != nil && cand.IsStepTag && cand.LineStart >= docOffset && cand.LineStart <= docOffset+len(text) {
						tagSteps = append(tagSteps, cand)
					}
				}
			}
			var segLocalTree *StepTree
			handledStepLine = make(map[int]bool, len(pairedSteps)*2)
			for idx, sp := range pairedSteps {
				handledStepLine[sp.OpenLine] = true
				handledStepLine[sp.CloseLine] = true

				var sn *StepNode
				if stepTree != nil {
					if cand := stepTree.ByLineStart[docOffset+sp.OpenLineStart]; cand != nil && cand.IsStepTag {
						sn = cand
					} else if idx < len(tagSteps) {
						sn = tagSteps[idx]
					}
				}
				if sn == nil {
					if segLocalTree == nil {
						segLocalTree = CachedParseStepTree(text, nil, -1)
					}
					if segLocalTree != nil {
						if cand := segLocalTree.ByLineStart[sp.OpenLineStart]; cand != nil && cand.IsStepTag {
							sn = cand
						}
					}
				}
				if sn == nil {
					sn = &StepNode{
						ID:            fmt.Sprintf("step-inline-%d", idx+1),
						Number:        strconv.Itoa(idx + 1),
						IsStepTag:     true,
						LineStart:     docOffset + sp.OpenLineStart,
						OpenTagEnd:    docOffset + sp.OpenRawEnd,
						CloseTagStart: docOffset + sp.CloseLineStart,
						CloseTagEnd:   docOffset + sp.CloseRawEnd,
					}
				}
				// Fast zero-regex live checklist count inside this step body so checking boxes updates `0/3` immediately.
				if sp.OpenRawEnd < sp.CloseLineStart && sp.CloseLineStart <= len(text) {
					snLocal := *sn
					doneC, totC := 0, 0
					bodySlice := text[sp.OpenRawEnd:sp.CloseLineStart]
					for pos := 0; pos < len(bodySlice); {
						nl := strings.IndexByte(bodySlice[pos:], '\n')
						end := len(bodySlice)
						if nl >= 0 {
							end = pos + nl
						}
						if _, _, _, ch, ok := matchTaskLiveFast(bodySlice[pos:end]); ok {
							totC++
							if ch == 'x' || ch == 'X' {
								doneC++
							}
						}
						if nl < 0 {
							break
						}
						pos = end + 1
					}
					snLocal.ChecksDone = doneC
					snLocal.ChecksTotal = totC
					sn = &snLocal
				}

				collapsed := stepHooks != nil && stepHooks.view != nil && stepHooks.view.stepCollapsed[sn.ID]
				openTouched := (focused && activeLine == sp.OpenLine) || (hasSel && selHi > sp.OpenLineStart && selLo <= sp.OpenLineEnd)
				closeTouched := (focused && activeLine == sp.CloseLine) || (hasSel && selHi > sp.CloseLineStart && selLo <= sp.CloseLineEnd)
				collapsedBodyTouched := collapsed && ((focused && activeLine > sp.OpenLine && activeLine < sp.CloseLine) || (hasSel && selHi > sp.OpenLineStart && selLo <= sp.CloseLineEnd))
				tagsRevealed := openTouched || closeTouched || collapsedBodyTouched

				if tagsRevealed {
					continue
				}

				bodyHasOwnTitle := false
				if sp.OpenRawEnd < sp.CloseLineStart && sp.CloseLineStart <= len(text) {
					bodyPreview := strings.TrimSpace(text[sp.OpenRawEnd:sp.CloseLineStart])
					titleTrim := strings.TrimSpace(sn.Title)
					if strings.HasPrefix(bodyPreview, "#") || (titleTrim != "" && strings.HasPrefix(bodyPreview, titleTrim)) {
						bodyHasOwnTitle = true
					}
				}

				if stepHooks != nil && stepHooks.view != nil {
					vHost := stepHooks.view
					colW := stepHooks.colW
					snCopy := *sn
					isCollapsed := collapsed
					hasOwnTitle := bodyHasOwnTitle
					blockDark := t != nil && t.Dark
					popOpen := vHost.openDayOffsetStepID == snCopy.ID || vHost.openStepDurModeID == snCopy.ID || vHost.openTimerStepID == snCopy.ID
					dayKey := -1
					if snCopy.DayOffset != nil {
						dayKey = *snCopy.DayOffset
					}
					blockKey := fmt.Sprintf(
						"step-blk:%s:%t:%d:%d:%d:%s:%s:%d:%s:%t:%t:%s:%t",
						snCopy.ID, isCollapsed, snCopy.ChecksDone, snCopy.ChecksTotal,
						dayKey, snCopy.DateYMD, snCopy.FixedTimeHHMM,
						snCopy.DurationMin, string(snCopy.Mode), snCopy.InferredOvernight,
						blockDark, strings.TrimSpace(snCopy.Title), popOpen,
					)
					if isCollapsed {
						if collapsedSkipLines == nil {
							collapsedSkipLines = map[int]bool{}
						}
						for ln := sp.OpenLine + 1; ln < sp.CloseLine; ln++ {
							collapsedSkipLines[ln] = true
						}
						hideEnd := sp.CloseRawEnd
						if sp.CloseRawEnd == sp.CloseLineEnd {
							styles = append(styles, editor.LineStyle{
								Line:       sp.CloseLine,
								Font:       editor.Font{Family: fontFamily, Size: 1},
								LineHeight: 0.01,
							})
						}
						repls = append(repls, editor.Replacement{
							Start: sp.OpenLineStart,
							End:   hideEnd,
							Text:  "",
						})
					} else {
						if sp.OpenRawEnd > sp.OpenLineEnd {
							repls = append(repls, editor.Replacement{
								Start: sp.OpenLineStart,
								End:   sp.OpenRawEnd,
								Text:  "",
							})
						} else {
							styles = append(styles, editor.LineStyle{
								Line:       sp.OpenLine,
								Font:       editor.Font{Family: fontFamily, Size: 1},
								LineHeight: 0.01,
							})
							repls = append(repls, editor.Replacement{
								Start: sp.OpenLineStart,
								End:   sp.OpenLineEnd,
								Text:  "",
							})
						}
						if sp.CloseRawEnd > sp.CloseLineEnd {
							repls = append(repls, editor.Replacement{
								Start: sp.CloseLineStart,
								End:   sp.CloseRawEnd,
								Text:  "",
							})
						} else {
							styles = append(styles, editor.LineStyle{
								Line:       sp.CloseLine,
								Font:       editor.Font{Family: fontFamily, Size: 1},
								LineHeight: 0.01,
							})
							repls = append(repls, editor.Replacement{
								Start: sp.CloseLineStart,
								End:   sp.CloseLineEnd,
								Text:  "",
							})
						}
						if sp.CloseLine > sp.OpenLine+1 {
							stepRails = append(stepRails, liveStepRail{
								FirstBodyLine: sp.OpenLine + 1,
								LastBodyLine:  sp.CloseLine - 1,
								StepID:        snCopy.ID,
								IsWait:        snCopy.Mode == ActionWait || snCopy.InferredOvernight,
								HasDuration:   snCopy.HasDuration || snCopy.InferredOvernight,
							})
						}
					}
					blocks = append(blocks, editor.Block{
						Line:        sp.OpenLine,
						Above:       false,
						Height:      float32(tok.Spacing32),
						Interactive: true,
						Label:       "步骤 " + snCopy.Number,
						Key:         blockKey,
						Content: func(e ui.Element, _ editor.Block) {
							vHost.renderInlineStepHeaderBlock(e, tok, &snCopy, isCollapsed, hasOwnTitle, colW)
						},
					})
				} else {
					styles = append(styles,
						editor.LineStyle{Line: sp.OpenLine, Font: editor.Font{Family: fontFamily, Size: 1}, LineHeight: 0.01},
						editor.LineStyle{Line: sp.CloseLine, Font: editor.Font{Family: fontFamily, Size: 1}, LineHeight: 0.01},
					)
					repls = append(repls,
						editor.Replacement{Start: sp.OpenLineStart, End: sp.OpenLineEnd, Text: ""},
						editor.Replacement{Start: sp.CloseLineStart, End: sp.CloseLineEnd, Text: ""},
					)
				}
			}
		}
	}

	freezeBlocks := stepHooks != nil && stepHooks.dragFrozen
	var dragSelSig *ui.Signal[[3]int]
	var blockSpans map[string][2]int
	if stepHooks != nil {
		dragSelSig = stepHooks.dragSelSig
		blockSpans = stepHooks.blockSpans
	}
	if blockSpans != nil {
		clear(blockSpans)
	}
	if frameCtx != nil {
		frameCtx.textBgs = frameCtx.textBgs[:0]
		frameCtx.lineBgs = frameCtx.lineBgs[:0]
		frameCtx.semToks = frameCtx.semToks[:0]
		frameCtx.frozenBlockSpans = frameCtx.frozenBlockSpans[:0]
	}

	// Obsidian image-style scientific blocks (` ```asterlab ... ``` `) inside a single unified buffer:
	// - Normal state (not touched by caret/selection) OR drag-frozen state (`pointerDragging == true`):
	//   rendered as interactive native editor.Block (zero height oscillation during 1->2->3 drag-select!).
	// - Touched state (caret entered via Up/Down arrow or non-drag programmatic selection):
	//   unfolds full raw YAML/Markdown source in-place; moving caret away folds it right back.
	if stepHooks != nil && stepHooks.view != nil && stepHooks.inlineBlocks && strings.Contains(text, "```") {
		inlineMods := scanInlineAsterlabModules(text, doc, docOffset)
		if len(inlineMods) > 0 {
			vHost := stepHooks.view
			blockDark := t != nil && t.Dark
			edDesign := stepHooks.editableDesign
			for _, ms := range inlineMods {
				if ms.Module == nil {
					continue
				}
				if collapsedSkipLines != nil && collapsedSkipLines[ms.OpenLine] {
					continue
				}
				modTouched := !freezeBlocks && ((focused && activeLine >= ms.OpenLine && activeLine <= ms.CloseLine) ||
					(hasSel && selHi > ms.OpenLineStart && selLo <= ms.CloseLineEnd))
				if modTouched {
					continue
				}
				if frameCtx != nil {
					frameCtx.frozenBlockSpans = append(frameCtx.frozenBlockSpans, [2]int{ms.OpenLineStart, ms.CloseRawEnd})
				}
				if collapsedSkipLines == nil {
					collapsedSkipLines = map[int]bool{}
				}
				for ln := ms.OpenLine; ln <= ms.CloseLine; ln++ {
					collapsedSkipLines[ln] = true
				}
				if ms.CloseRawEnd > ms.CloseLineEnd {
					repls = append(repls, editor.Replacement{
						Start: ms.OpenLineStart,
						End:   ms.CloseRawEnd,
						Text:  "",
					})
				} else {
					styles = append(styles, editor.LineStyle{
						Line:       ms.CloseLine,
						Font:       editor.Font{Family: fontFamily, Size: 1},
						LineHeight: 0.01,
					})
					repls = append(repls, editor.Replacement{
						Start: ms.OpenLineStart,
						End:   ms.CloseLineEnd,
						Text:  "",
					})
				}
				if !ms.IsWorkflow {
					modCopy := *ms.Module
					openS, closeE := ms.OpenLineStart, ms.CloseRawEnd
					estH := float32(tok.Spacing48) * 3
					if modCopy.Kind == "plate" {
						estH = float32(tok.Spacing48) * 6
					}
					modKey := fmt.Sprintf("mod-blk:%s:%s:%t", modCopy.Kind, modCopy.ID, blockDark)
					if blockSpans != nil {
						blockSpans[modKey] = [2]int{openS, closeE}
					}
					spanFn := liveBlockSpanLookup(blockSpans, modKey, openS, closeE)
					blocks = append(blocks, editor.Block{
						Line:        ms.OpenLine,
						Above:       false,
						Height:      estH,
						Interactive: true,
						Label:       firstNonEmpty(textValue(modCopy.Data, "title"), modCopy.Kind),
						Key:         modKey,
						Content: func(e ui.Element, _ editor.Block) {
							vHost.renderInlineModuleBlock(e, tok, modCopy, edDesign, dragSelSig, spanFn)
						},
					})
				}
			}
		}
	}

	// Obsidian/Typora-style GFM pipe tables (`| col1 | col2 |`, FS-2026-002) inside a single unified buffer:
	// rendered natively via stable-key interactive NewGFMTableBlock; drag-frozen during pointer drag.
	if stepHooks != nil && stepHooks.view != nil && stepHooks.inlineBlocks && strings.IndexByte(text, '|') >= 0 {
		inlineTables := ScanGFMTables(text)
		if stepHooks.gfmHub != nil {
			stepHooks.gfmHub.PruneFrom(len(inlineTables))
		}
		if len(inlineTables) > 0 {
			vHost := stepHooks.view
			blockDark := t != nil && t.Dark
			edDesign := stepHooks.editableDesign
			hub := stepHooks.gfmHub
			for ti, tb := range inlineTables {
				if collapsedSkipLines != nil && collapsedSkipLines[tb.OpenLine] {
					continue
				}
				tblTouched := !freezeBlocks && ((focused && activeLine >= tb.OpenLine && activeLine <= tb.CloseLine) ||
					(hasSel && selHi > tb.OpenLineStart && selLo <= tb.CloseLineEnd))
				if tblTouched {
					continue
				}
				if frameCtx != nil {
					frameCtx.frozenBlockSpans = append(frameCtx.frozenBlockSpans, [2]int{tb.OpenLineStart, tb.CloseRawEnd})
				}
				if collapsedSkipLines == nil {
					collapsedSkipLines = map[int]bool{}
				}
				for ln := tb.OpenLine; ln <= tb.CloseLine; ln++ {
					collapsedSkipLines[ln] = true
				}
				if tb.CloseRawEnd > tb.CloseLineEnd {
					repls = append(repls, editor.Replacement{
						Start: tb.OpenLineStart,
						End:   tb.CloseRawEnd,
						Text:  "",
					})
				} else {
					styles = append(styles, editor.LineStyle{
						Line:       tb.CloseLine,
						Font:       editor.Font{Family: fontFamily, Size: 1},
						LineHeight: 0.01,
					})
					repls = append(repls, editor.Replacement{
						Start: tb.OpenLineStart,
						End:   tb.CloseLineEnd,
						Text:  "",
					})
				}
				openStartCap := tb.OpenLineStart
				closeEndCap := tb.CloseRawEnd
				if hub != nil {
					inStep := IsGFMTableInsideStep(text, tb.OpenLineStart, tb.CloseLineEnd)
					sessSig := hub.EnsureSession(ti, tb, !edDesign, inStep)
					scrollSt := hub.ScrollState(ti)
					if vHost.gfmTableScrolls == nil {
						vHost.gfmTableScrolls = map[string]*ui.ScrollState{}
					}
					vHost.gfmTableScrolls[GFMTableStableID(ti)] = scrollSt
					rightClear := float32(0)
					if !vHost.MobileCompact {
						rightClear = float32(tok.Spacing12)
					}
					blocks = append(blocks, NewGFMTableBlock(tok, GFMTableBlockOptions{
						Ordinal:       ti,
						Line:          tb.OpenLine,
						Dark:          blockDark,
						ReadOnly:      !edDesign,
						MobileCompact: vHost.MobileCompact,
						RightClear:    rightClear,
						SessionSig:    sessSig,
						ScrollState:   scrollSt,
						DragSelSig:    dragSelSig,
						Callbacks: GFMTableCallbacks{
							OnCommit: func(sess *GFMTableSession, serializedMD string) {
								ent := vHost.liveEditors["prose-flow:root:1"]
								if ent == nil || ent.state == nil || ent.state.Buffer == nil || sess == nil || sess.Table == nil {
									return
								}
								cur := ent.state.Buffer.String()
								nextSrc, newStart, newEnd, _, err := ApplyGFMTableWriteback(cur, sess.ByteStart, sess.ByteEnd, sess.Table)
								if err != nil || nextSrc == cur {
									return
								}
								// Minimal surgical Rope edit inside collapsed table span so focus & IME stay alive.
								delta := (newEnd - newStart) - (sess.ByteEnd - sess.ByteStart)
								oldEnd := sess.ByteEnd
								ent.state.Buffer.Edit(editor.Edit{
									Start: sess.ByteStart,
									End:   sess.ByteEnd,
									Text:  nextSrc[newStart:newEnd],
								})
								sess.ByteStart = newStart
								sess.ByteEnd = newEnd
								sess.RawEnd = newEnd
								if newEnd < len(nextSrc) && nextSrc[newEnd] == '\n' {
									sess.RawEnd = newEnd + 1
								}
								if delta != 0 {
									for i := range ent.baseRepls {
										if ent.baseRepls[i].Start >= oldEnd {
											ent.baseRepls[i].Start += delta
											ent.baseRepls[i].End += delta
										} else if ent.baseRepls[i].End >= oldEnd {
											ent.baseRepls[i].End += delta
										}
									}
								}
								ent.syncedText = ent.state.Buffer.String()
								ent.cachedLineCount = ent.state.Buffer.LineCount()
								ent.cachedBufLen = ent.state.Buffer.Len()
								ent.lastVersion = ent.state.Buffer.Version()
								if ent.onCommit != nil {
									ent.lastOwnedSource = ent.onCommit(ent.syncedText)
									ent.lastDocSrcForUndo = ent.lastOwnedSource
								}
							},
							OnExitAbove: func(sess *GFMTableSession) {
								ent := vHost.liveEditors["prose-flow:root:1"]
								if ent == nil || ent.state == nil || ent.state.Buffer == nil || sess == nil {
									return
								}
								cur := ent.state.Buffer.String()
								nextSrc, caretOff, prepended := ExitGFMTableAbove(cur, sess.ByteStart)
								if prepended {
									ent.state.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "\n"})
									ent.syncedText = nextSrc
									ent.lastVersion = ^uint64(0)
									ent.lastActiveLn = -1
									if ent.onCommit != nil {
										ent.lastOwnedSource = ent.onCommit(ent.state.Buffer.String())
										ent.lastDocSrcForUndo = ent.lastOwnedSource
									}
								}
								ent.state.Select(caretOff, caretOff)
								if ent.edEl.Valid() {
									ent.edEl.Focus(ui.FocusOptions{PreventScroll: true})
								}
							},
							OnExitBelow: func(sess *GFMTableSession) {
								ent := vHost.liveEditors["prose-flow:root:1"]
								if ent == nil || ent.state == nil || ent.state.Buffer == nil || sess == nil {
									return
								}
								cur := ent.state.Buffer.String()
								nextSrc, caretOff, appended := ExitGFMTableBelow(cur, sess.ByteEnd)
								if appended {
									end := ent.state.Buffer.Len()
									if len(nextSrc) > len(cur) {
										ent.state.Buffer.Edit(editor.Edit{Start: end, End: end, Text: nextSrc[len(cur):]})
									}
									ent.syncedText = ent.state.Buffer.String()
									ent.lastVersion = ^uint64(0)
									ent.lastActiveLn = -1
									if ent.onCommit != nil {
										ent.lastOwnedSource = ent.onCommit(ent.syncedText)
										ent.lastDocSrcForUndo = ent.lastOwnedSource
									}
								}
								ent.state.Select(caretOff, caretOff)
								if ent.edEl.Valid() {
									ent.edEl.Focus(ui.FocusOptions{PreventScroll: true})
								}
							},
							OnEditSource: func(sess *GFMTableSession) {
								ent := vHost.liveEditors["prose-flow:root:1"]
								if ent == nil || ent.state == nil {
									return
								}
								off := openStartCap
								if sess != nil {
									off = sess.ByteStart
								}
								ent.state.Select(off, off)
								if ent.edEl.Valid() {
									ent.edEl.Focus(ui.FocusOptions{PreventScroll: true})
								}
							},
						},
					}))
				} else {
					tblCap := tb.Table
					tblKey := fmt.Sprintf("inline-gfm:%d:%d", docOffset+tb.OpenLineStart, ti)
					blockKey := GFMTableBlockKey(ti, blockDark)
					if blockSpans != nil {
						blockSpans[blockKey] = [2]int{openStartCap, closeEndCap}
					}
					spanFn := liveBlockSpanLookup(blockSpans, blockKey, openStartCap, closeEndCap)
					estH := float32(tok.Spacing32) * float32(len(tblCap.Rows)+2)
					if estH < float32(tok.Spacing48)*2 {
						estH = float32(tok.Spacing48) * 2
					}
					blocks = append(blocks, editor.Block{
						Line:        tb.OpenLine,
						Above:       false,
						Height:      estH,
						Interactive: true,
						Label:       "Markdown 表格",
						Key:         blockKey,
						Content: func(e ui.Element, _ editor.Block) {
							vHost.renderInlineGFMTableBlock(e, tok, tblKey, tblCap, edDesign, func() {
								if ent := vHost.liveEditors["prose-flow:root:1"]; ent != nil && ent.state != nil {
									s0, _ := spanFn()
									ent.state.Select(s0, s0)
									if ent.edEl.Valid() {
										ent.edEl.Focus(ui.FocusOptions{PreventScroll: true})
									}
								}
							}, dragSelSig, spanFn)
						},
					})
				}
			}
		}
	}

	// Obsidian-style native GPU Mermaid diagrams (` ```mermaid ... ``` `, FS-2026-003) inside a single unified buffer:
	// zero-relayout 4-theme switching, hover path highlighting, drag-select freeze, and source unfold on caret/click.
	if stepHooks != nil && stepHooks.view != nil && stepHooks.inlineBlocks && strings.Contains(text, "```") {
		mermaidSpans := scanInlineFencedBlocks(text, func(info string) bool {
			return info == "mermaid" || strings.HasPrefix(info, "mermaid ") || strings.HasPrefix(info, "mermaid\t")
		})
		if len(mermaidSpans) > 0 {
			vHost := stepHooks.view
			blockDark := t != nil && t.Dark
			edDesign := stepHooks.editableDesign
			for mi, ms := range mermaidSpans {
				if collapsedSkipLines != nil && collapsedSkipLines[ms.OpenLine] {
					continue
				}
				mTouched := !freezeBlocks && ((focused && activeLine >= ms.OpenLine && activeLine <= ms.CloseLine) ||
					(hasSel && selHi > ms.OpenLineStart && selLo <= ms.CloseLineEnd))
				if mTouched {
					continue
				}
				if frameCtx != nil {
					frameCtx.frozenBlockSpans = append(frameCtx.frozenBlockSpans, [2]int{ms.OpenLineStart, ms.CloseRawEnd})
				}
				if collapsedSkipLines == nil {
					collapsedSkipLines = map[int]bool{}
				}
				for ln := ms.OpenLine; ln <= ms.CloseLine; ln++ {
					collapsedSkipLines[ln] = true
				}
				if ms.CloseRawEnd > ms.CloseLineEnd {
					repls = append(repls, editor.Replacement{
						Start: ms.OpenLineStart,
						End:   ms.CloseRawEnd,
						Text:  "",
					})
				} else {
					styles = append(styles, editor.LineStyle{
						Line:       ms.CloseLine,
						Font:       editor.Font{Family: fontFamily, Size: 1},
						LineHeight: 0.01,
					})
					repls = append(repls, editor.Replacement{
						Start: ms.OpenLineStart,
						End:   ms.CloseLineEnd,
						Text:  "",
					})
				}
				mSrc := text[ms.OpenRawEnd:ms.CloseLineStart]
				openS, closeE := ms.OpenLineStart, ms.CloseRawEnd
				stateKey := fmt.Sprintf("mermaid:%d", mi)
				blkKey := fmt.Sprintf("mermaid-blk:%d:%t", mi, blockDark)
				if blockSpans != nil {
					blockSpans[blkKey] = [2]int{openS, closeE}
				}
				spanFn := liveBlockSpanLookup(blockSpans, blkKey, openS, closeE)
				blocks = append(blocks, editor.Block{
					Line:        ms.OpenLine,
					Above:       false,
					Height:      float32(tok.Spacing48) * 5,
					Interactive: true,
					Label:       "Mermaid 流程图",
					Key:         blkKey,
					Content: func(e ui.Element, _ editor.Block) {
						vHost.renderInlineMermaidBlock(e, tok, stateKey, mSrc, !edDesign, func() {
							if ent := vHost.liveEditors["prose-flow:root:1"]; ent != nil && ent.state != nil {
								s0, _ := spanFn()
								ent.state.Select(s0, s0)
								if ent.edEl.Valid() {
									ent.edEl.Focus(ui.FocusOptions{PreventScroll: true})
								}
							}
						}, dragSelSig, spanFn)
					},
				})
			}
		}
	}

	// Multi-line display LaTeX blocks (`$$\n...\n$$`, FS-2026-006 Item #14):
	// Editing state: italic + soft theme accent tint (zero floating popup).
	// Rendered state: transparent centered Math Serif 2D block, drag-frozen during pointer drag.
	if strings.Contains(text, "$$") {
		mathBlocks := scanInlineDisplayMathBlocks(text)
		blockDark := t != nil && t.Dark
		for mi, dm := range mathBlocks {
			if collapsedSkipLines != nil && collapsedSkipLines[dm.OpenLine] {
				continue
			}
			mathTouched := !freezeBlocks && ((focused && activeLine >= dm.OpenLine && activeLine <= dm.CloseLine) ||
				(hasSel && selHi > dm.OpenLineStart && selLo <= dm.CloseLineEnd))
			if mathTouched {
				if frameCtx != nil {
					frameCtx.semToks = append(frameCtx.semToks, editor.SemanticToken{
						Start: dm.OpenLineStart,
						End:   dm.CloseLineEnd,
						Kind:  editor.TokenRegexp,
					})
				}
				continue
			}
			if frameCtx != nil {
				frameCtx.frozenBlockSpans = append(frameCtx.frozenBlockSpans, [2]int{dm.OpenLineStart, dm.CloseRawEnd})
			}
			if collapsedSkipLines == nil {
				collapsedSkipLines = map[int]bool{}
			}
			for ln := dm.OpenLine; ln <= dm.CloseLine; ln++ {
				collapsedSkipLines[ln] = true
			}
			if dm.CloseRawEnd > dm.CloseLineEnd {
				repls = append(repls, editor.Replacement{
					Start: dm.OpenLineStart,
					End:   dm.CloseRawEnd,
					Text:  "",
				})
			} else {
				styles = append(styles, editor.LineStyle{
					Line:       dm.CloseLine,
					Font:       editor.Font{Family: fontFamily, Size: 1},
					LineHeight: 0.01,
				})
				repls = append(repls, editor.Replacement{
					Start: dm.OpenLineStart,
					End:   dm.CloseLineEnd,
					Text:  "",
				})
			}
			exprCap := dm.Expr
			openS, closeE := dm.OpenLineStart, dm.CloseRawEnd
			mathRows := splitDisplayMathRows(exprCap)
			estH := float32(tok.Spacing32) * float32(max(1, len(mathRows)))
			if estH < float32(tok.Spacing48) {
				estH = float32(tok.Spacing48)
			}
			mathSize := float32(tok.TextProse) * 1.15
			mKey := fmt.Sprintf("math-blk:%d:%x:%t", mi, FastSourceHash("", exprCap), blockDark)
			if blockSpans != nil {
				blockSpans[mKey] = [2]int{openS, closeE}
			}
			spanFn := liveBlockSpanLookup(blockSpans, mKey, openS, closeE)
			blocks = append(blocks, editor.Block{
				Line:   dm.OpenLine,
				Above:  false,
				Height: estH,
				Label:  formatLatexInlinePretty(exprCap),
				Key:    mKey,
				Content: func(e ui.Element, _ editor.Block) {
					e.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0))
					attachBlockSelectionOverlay(e, tok, dragSelSig, spanFn, blockSelectionOpts{
						PadY: float32(tok.Spacing4),
						Kind: blockSelectionPill,
					})
					e.Children(func() {
						ui.Column().Style(
							style.Width(style.Fill),
							style.Align(style.Center),
							style.Justify(style.Center),
							style.Gap(float32(tok.Spacing4)),
						).Children(func() {
							for _, rowExpr := range mathRows {
								rowExpr := strings.TrimSpace(rowExpr)
								if rowExpr == "" {
									continue
								}
								parsedNode, pErr := ParseLatexMath(rowExpr)
								use2D := pErr == nil && parsedNode != nil && canUse2DMathNode(rowExpr)
								ui.Row().Style(style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									if use2D {
										RenderMathNode(tok, parsedNode, mathSize, tok.Text)
									} else {
										renderNativeScriptRow(tok, rowExpr, mathSize, tok.Text, true, false)
									}
								})
							}
						})
					})
				},
			})
		}
	}

	// Multi-line Obsidian hidden comments (`%%\n...\n%%`, FS-2026-006 Item #4):
	// Touched: reveal muted italic source; Untouched: hide completely.
	if strings.Contains(text, "%%") {
		mlComments := scanMultiLineObsidianComments(text)
		for _, cm := range mlComments {
			if collapsedSkipLines != nil && collapsedSkipLines[cm.OpenLine] {
				continue
			}
			cmTouched := (focused && activeLine >= cm.OpenLine && activeLine <= cm.CloseLine) ||
				(hasSel && selHi > cm.OpenLineStart && selLo <= cm.CloseLineEnd)
			if cmTouched {
				if frameCtx != nil {
					frameCtx.semToks = append(frameCtx.semToks, editor.SemanticToken{
						Start: cm.OpenLineStart,
						End:   cm.CloseLineEnd,
						Kind:  editor.TokenComment,
					})
				}
				continue
			}
			if collapsedSkipLines == nil {
				collapsedSkipLines = map[int]bool{}
			}
			for ln := cm.OpenLine; ln <= cm.CloseLine; ln++ {
				collapsedSkipLines[ln] = true
			}
			if cm.CloseRawEnd > cm.CloseLineEnd {
				repls = append(repls, editor.Replacement{Start: cm.OpenLineStart, End: cm.CloseRawEnd, Text: ""})
			} else {
				styles = append(styles, editor.LineStyle{
					Line:       cm.CloseLine,
					Font:       editor.Font{Family: fontFamily, Size: 1},
					LineHeight: 0.01,
				})
				repls = append(repls, editor.Replacement{Start: cm.OpenLineStart, End: cm.CloseLineEnd, Text: ""})
			}
		}
	}

	var plainLines []bool
	if frameCtx != nil {
		if cap(frameCtx.plainLines) >= len(lines) {
			plainLines = frameCtx.plainLines[:len(lines)]
			clear(plainLines)
		} else {
			plainLines = make([]bool, len(lines))
		}
		frameCtx.plainLines = plainLines
	}
	useInlineViewportWin := len(lines) > 250 && frameCtx != nil && frameCtx.visLast > 0
	inlineWinFirst, inlineWinLast := 0, len(lines)-1
	if useInlineViewportWin {
		inlineWinFirst = max(0, frameCtx.visFirst-80)
		inlineWinLast = min(len(lines)-1, frameCtx.visLast+120)
	}
	codeFenceOpenLine := -1

	for lineIdx, rawLine := range lines {
		if collapsedSkipLines != nil && collapsedSkipLines[lineIdx] {
			lineStart += len(rawLine)
			continue
		}
		lineText := strings.TrimRight(rawLine, "\r\n")
		trimmed := strings.TrimSpace(lineText)
		lineEnd := lineStart + len(lineText)
		isCaretLine := focused && lineIdx == activeLine
		isSelectedLine := hasSel && selHi > lineStart && selLo <= lineEnd
		isActive := isCaretLine || isSelectedLine
		lineReplStart := len(repls)

		if !inCodeFence {
			if ticks := countLeadingBackticks(trimmed); ticks >= 3 {
				inCodeFence = true
				fenceTicks = ticks
				codeFenceOpenLine = lineIdx
				lineStart += len(rawLine)
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				if frameCtx != nil && codeFenceOpenLine >= 0 {
					frameCtx.lineBgs = append(frameCtx.lineBgs, editor.LineBackground{
						First: codeFenceOpenLine,
						Last:  lineIdx,
						Color: tok.Elevated.Alpha(0.55),
					})
				}
				inCodeFence = false
				fenceTicks = 0
				codeFenceOpenLine = -1
			}
			lineStart += len(rawLine)
			continue
		}

		// Obsidian image-style standalone embed (`![[img.png]]`, `![alt](img.png)`, `![[note]]`) inside single buffer:
		// clicking interacts with image/note card; drag-frozen during pointer drag to prevent height oscillation.
		embedTouched := !freezeBlocks && isActive
		if stepHooks != nil && stepHooks.view != nil && stepHooks.inlineBlocks && !embedTouched && len(trimmed) >= 5 && trimmed[0] == '!' && trimmed[1] == '[' {
			if emb, ok := matchStandaloneInlineEmbedLine(lineText, rawLine, lineIdx, lineStart, docOffset); ok {
				vHost := stepHooks.view
				blockDark := t != nil && t.Dark
				edDesign := stepHooks.editableDesign
				segCap := emb.Seg
				openS, closeE := emb.LineStart, emb.RawEnd
				if frameCtx != nil {
					frameCtx.frozenBlockSpans = append(frameCtx.frozenBlockSpans, [2]int{openS, closeE})
				}
				if emb.RawEnd > emb.LineEnd {
					repls = append(repls, editor.Replacement{
						Start: emb.LineStart,
						End:   emb.RawEnd,
						Text:  "",
					})
				} else {
					styles = append(styles, editor.LineStyle{
						Line:       lineIdx,
						Font:       editor.Font{Family: fontFamily, Size: 1},
						LineHeight: 0.01,
					})
					repls = append(repls, editor.Replacement{
						Start: emb.LineStart,
						End:   emb.LineEnd,
						Text:  "",
					})
				}
				if emb.IsNote {
					noteRefCap := emb.NoteRef
					embKey := fmt.Sprintf("note-emb-blk:%d:%s:%t", segCap.Start, noteRefCap, blockDark)
					if blockSpans != nil {
						blockSpans[embKey] = [2]int{openS, closeE}
					}
					spanFn := liveBlockSpanLookup(blockSpans, embKey, openS, closeE)
					blocks = append(blocks, editor.Block{
						Line:        lineIdx,
						Above:       false,
						Height:      float32(tok.Spacing48) + float32(tok.Spacing12),
						Interactive: true,
						Label:       "引用笔记 " + trimWikiNoteExt(noteRefCap),
						Key:         embKey,
						Content: func(e ui.Element, _ editor.Block) {
							vHost.renderInlineNoteEmbedBlock(e, tok, noteRefCap, dragSelSig, spanFn)
						},
					})
				} else {
					embKey := fmt.Sprintf("emb-blk:%d:%s:%t", segCap.Start, segCap.Embed.Asset, blockDark)
					if blockSpans != nil {
						blockSpans[embKey] = [2]int{openS, closeE}
					}
					spanFn := liveBlockSpanLookup(blockSpans, embKey, openS, closeE)
					blocks = append(blocks, editor.Block{
						Line:        lineIdx,
						Above:       false,
						Height:      float32(tok.Spacing48) * 4,
						Interactive: true,
						Label:       "嵌入图片",
						Key:         embKey,
						Content: func(e ui.Element, _ editor.Block) {
							vHost.renderInlineEmbedBlock(e, tok, segCap, edDesign, dragSelSig, spanFn)
						},
					})
				}
				lineStart += len(rawLine)
				continue
			}
		}

		// Uniform line-height grid (FS-2026-006 Item #19): blank lines keep full body line height
		// with zero 0.52x compression so caret navigation and free layout never jump.
		if trimmed == "" {
			lineStart += len(rawLine)
			continue
		}

		// 1a-step-tag. Paired `<step ...>` / `</step>` lines are handled above via native stand-in
		// blocks or revealed when active/selected. Unclosed `<step ...>` or stray `</step>` tags stay
		// visible with an inline warning hint so authors notice broken step tags immediately.
		if hasStepTagsInSeg && (strings.Contains(lineText, "<") && strings.Contains(lineText, ">")) {
			if handledStepLine != nil && handledStepLine[lineIdx] {
				lineStart += len(rawLine)
				continue
			}
			if reStepTagOpenLine.MatchString(lineText) {
				absLineOff := docOffset + lineStart
				paired := false
				if stepTree != nil {
					if sn := stepTree.ByLineStart[absLineOff]; sn != nil && sn.IsStepTag && sn.CloseTagStart >= sn.OpenTagEnd && sn.CloseTagEnd > sn.CloseTagStart {
						paired = true
					}
				}
				if paired {
					if !isActive {
						styles = append(styles, editor.LineStyle{
							Line:       lineIdx,
							Font:       editor.Font{Family: fontFamily, Size: 1},
							LineHeight: 0.01,
						})
						repls = append(repls, editor.Replacement{
							Start: lineStart,
							End:   lineStart + len(lineText),
							Text:  "",
						})
					}
				} else {
					diags = append(diags, editor.Diagnostic{
						Start:    lineStart,
						End:      lineStart + len(lineText),
						Severity: editor.SeverityWarning,
						Message:  "未闭合的步骤标签：请补全 </step>",
						Source:   "步骤结构校验",
					})
					inlays = append(inlays, editor.Inlay{
						Offset:   lineStart + len(lineText),
						Text:     "  ⚠ 未闭合步骤标签，请补全 </step>",
						Trailing: true,
						Ellipsis: "…",
					})
				}
				lineStart += len(rawLine)
				continue
			}
			if reStepTagCloseLine.MatchString(lineText) {
				absLineOff := docOffset + lineStart
				paired := stepTree != nil && pairedCloseStarts[absLineOff]
				if paired {
					if !isActive {
						styles = append(styles, editor.LineStyle{
							Line:       lineIdx,
							Font:       editor.Font{Family: fontFamily, Size: 1},
							LineHeight: 0.01,
						})
						repls = append(repls, editor.Replacement{
							Start: lineStart,
							End:   lineStart + len(lineText),
							Text:  "",
						})
					}
				} else {
					diags = append(diags, editor.Diagnostic{
						Start:    lineStart,
						End:      lineStart + len(lineText),
						Severity: editor.SeverityWarning,
						Message:  "未配对的结束标签：缺少对应的 <step>",
						Source:   "步骤结构校验",
					})
					inlays = append(inlays, editor.Inlay{
						Offset:   lineStart + len(lineText),
						Text:     "  ⚠ 未配对的结束标签",
						Trailing: true,
						Ellipsis: "…",
					})
				}
				lineStart += len(rawLine)
				continue
			}
			if sm := reStepTagSingleLn.FindStringSubmatchIndex(lineText); sm != nil && !isActive {
				repls = append(repls,
					editor.Replacement{Start: lineStart + sm[2], End: lineStart + sm[3], Text: ""},
					editor.Replacement{Start: lineStart + sm[6], End: lineStart + sm[7], Text: ""},
				)
			}
		}

		// 1a-meta. Standalone `<!-- aster:step ... -->` / `<!-- aster:section -->` metadata line -> 0-height invisible on non-active lines.
		if strings.Contains(lineText, "<!--") {
			if isStMeta, isSecMeta, _ := coreasterdoc.ParseStandaloneAsterComment(lineText); isStMeta || isSecMeta {
				if !isActive {
					styles = append(styles, editor.LineStyle{
						Line:       lineIdx,
						Font:       editor.Font{Family: fontFamily, Size: 1},
						LineHeight: 0.01,
					})
					repls = append(repls, editor.Replacement{
						Start: lineStart,
						End:   lineStart + len(lineText),
						Text:  "",
					})
				}
				lineStart += len(rawLine)
				continue
			}
		}

		// 1a. AsterML step header (Z1 minimalist single-axis tabular number typography):
		//   - Legacy `#@ 主步骤` / `##@ 子步骤`
		//   - Standard `# / ## / ### 标题 <!-- aster:step ... -->`
		if len(lineText) >= 2 && lineText[0] == '#' && (strings.Contains(lineText, "#@") || strings.Contains(lineText, "<!--")) {
		if hs, isStep := ParseHeadingStepLine(lineText); isStep {
			var sn *StepNode
			if stepTree != nil {
				sn = stepTree.ByLineStart[docOffset+lineStart]
			}
			pillLabel, _, _, fSize, weight, lh, _ := stepHeaderZ1Typography(sn, tok)
			styles = append(styles, editor.LineStyle{
				Line:       lineIdx,
				Font:       editor.Font{Family: fontFamily, Size: fSize, Weight: weight},
				LineHeight: lh,
			})
			showPill := hs.IsLegacy || !isActive
			if showPill {
				// Hide `#@ ` (legacy) or `## ` (standard non-active) and redundant manual numbering
				// so users never see raw `#@` syntax or double numbering ("1.  1.").
				// Render via native same-run Text + Color so the number locks onto the EXACT
				// sub-pixel baseline and x=0 left axis of the heading glyphs.
				pillEnd := lineStart + hs.PrefixEnd
				if hs.PrefixEnd < len(lineText) {
					pillEnd += LeadingStepNumberPrefixLen(lineText[hs.PrefixEnd:])
				}
				repls = append(repls, editor.Replacement{
					Start: lineStart,
					End:   pillEnd,
					Text:  pillLabel + " ",
					Color: tok.TextMuted,
					Label: pillLabel,
				})
				if !hs.IsLegacy {
					// Hide standard HTML metadata comment ` <!-- aster:step ... -->` completely (0-width invisible metadata).
					if commRawStart, commRawEnd, isStepC, _, _ := coreasterdoc.ParseHeadingMetaComment(lineText); isStepC && commRawStart >= 0 {
						repls = append(repls, editor.Replacement{
							Start: lineStart + commRawStart,
							End:   lineStart + commRawEnd,
							Text:  "",
						})
					}
				} else if hs.AttrStart >= 0 && hs.AttrEnd > hs.AttrStart {
					// UI-02: Only surface step time anchors when an active window timer references it;
					// otherwise hide raw `{#t0}` syntax cleanly so headings stay focused for bench scientists.
					if hs.Anchor != "" && usedAnchors[hs.Anchor] {
						attrChip := "T₀ 起点"
						if !strings.EqualFold(hs.Anchor, "t0") {
							attrChip = strings.ToUpper(hs.Anchor) + " 锚点"
						}
						aW := estimateStepPillWidth(attrChip, float32(tok.TextMeta)) + float32(tok.Spacing4)
						repls = append(repls, editor.Replacement{
							Start: lineStart + hs.AttrStart,
							End:   lineStart + hs.AttrEnd,
							Width: aW,
							Label: attrChip,
							Content: func(e ui.Element, r editor.Replacement) {
								e.Children(func() {
									ui.Row().Style(style.Align(style.Center), style.Padding(0, 0, 0, float32(tok.Spacing4))).Children(func() {
										ui.Row().Style(style.Height(float32(tok.Spacing24)-4), style.Padding(0, float32(tok.Spacing8)*0.75), style.Align(style.Center), style.AlignSelf(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(0)).Children(func() {
											ui.Text(attrChip).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Accent), style.SingleLine(true))
										})
									})
								})
							},
						})
					} else if hs.Optional {
						attrChip := "可选"
						aW := estimateStepPillWidth(attrChip, float32(tok.TextMeta)) + float32(tok.Spacing4)
						repls = append(repls, editor.Replacement{
							Start: lineStart + hs.AttrStart,
							End:   lineStart + hs.AttrEnd,
							Width: aW,
							Label: attrChip,
							Content: func(e ui.Element, r editor.Replacement) {
								e.Children(func() {
									ui.Row().Style(style.Align(style.Center), style.Padding(0, 0, 0, float32(tok.Spacing4))).Children(func() {
										ui.Row().Style(style.Height(float32(tok.Spacing24)-4), style.Padding(0, float32(tok.Spacing8)*0.75), style.Align(style.Center), style.AlignSelf(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(0)).Children(func() {
											ui.Text(attrChip).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
										})
									})
								})
							},
						})
					} else {
						repls = append(repls, editor.Replacement{
							Start: lineStart + hs.AttrStart,
							End:   lineStart + hs.AttrEnd,
						})
					}
				}
			}
			lineStart += len(rawLine)
			continue
		}
		}

		// 1a-math. Standalone single-line display LaTeX (`$$ ... $$`, FS-2026-006 Item #14):
		// Active/editing state: minimalist italic + theme accent tint (zero floating popup).
		// Rendered state: transparent centered Math Serif, Height(Fill) baseline centered.
		if len(trimmed) >= 4 && trimmed[0] == '$' && trimmed[1] == '$' {
			if m := reMDDisplayMath.FindStringSubmatchIndex(lineText); m != nil {
				expr := strings.TrimSpace(lineText[m[2]:m[3]])
				if expr != "" {
					if isActive {
						if frameCtx != nil {
							frameCtx.semToks = append(frameCtx.semToks, editor.SemanticToken{
								Start: lineStart + m[0],
								End:   lineStart + m[1],
								Kind:  editor.TokenRegexp,
							})
						}
					} else {
						pretty := formatLatexInlinePretty(expr)
						parsedNode, pErr := ParseLatexMath(expr)
						use2D := pErr == nil && parsedNode != nil && canUse2DMathNode(expr)
						mathSize := float32(tok.TextProse) * 1.15
						mathW := max(measureInlineLatexNodeWidth(tok, expr, pretty, parsedNode, use2D, mathSize)+float32(tok.Spacing24), float32(tok.Spacing48)*4)
						styles = append(styles, editor.LineStyle{
							Line:       lineIdx,
							Font:       editor.Font{Family: fontFamily, Size: mathSize, Weight: 400},
							LineHeight: 1.8,
						})
						repls = append(repls, editor.Replacement{
							Start: lineStart + m[0],
							End:   lineStart + m[1],
							Width: mathW,
							Label: pretty,
							Content: func(e ui.Element, r editor.Replacement) {
								e.Style(style.Height(style.Fill))
								e.Children(func() {
									ui.Row().Style(
										style.Height(style.Fill),
										style.Align(style.Center),
										style.Justify(style.Center),
									).Children(func() {
										if use2D {
											RenderMathNode(tok, parsedNode, mathSize, tok.Text)
										} else {
											renderNativeScriptRow(tok, expr, mathSize, tok.Text, true, false)
										}
									})
								})
							},
						})
					}
					lineStart += len(rawLine)
					continue
				}
			}
		}

		// 1a-fndef. Markdown footnote definition lines (`[^1]: ...` + indented continuation)
		if len(lineText) >= 4 && lineText[0] == '[' && lineText[1] == '^' && reFootnoteDefLine.FindStringIndex(lineText) != nil {
			inFootnoteDef = true
			if !isActive {
				styles = append(styles, editor.LineStyle{
					Line:       lineIdx,
					Font:       editor.Font{Family: fontFamily, Size: 1},
					LineHeight: 0.01,
				})
				repls = append(repls, editor.Replacement{
					Start: lineStart,
					End:   lineStart + len(lineText),
					Text:  "",
				})
			}
			lineStart += len(rawLine)
			continue
		}
		if inFootnoteDef && (strings.HasPrefix(lineText, "  ") || strings.HasPrefix(lineText, "\t")) {
			if !isActive {
				styles = append(styles, editor.LineStyle{
					Line:       lineIdx,
					Font:       editor.Font{Family: fontFamily, Size: 1},
					LineHeight: 0.01,
				})
				repls = append(repls, editor.Replacement{
					Start: lineStart,
					End:   lineStart + len(lineText),
					Text:  "",
				})
			}
			lineStart += len(rawLine)
			continue
		}
		inFootnoteDef = false

		// 1a-hr. Thematic break (`---`) -> sleek horizontal divider closing preceding step cleanly
		if !isActive && len(trimmed) >= 3 && (trimmed[0] == '-' || trimmed[0] == '*' || trimmed[0] == '_') && matchThematicBreakFast(lineText) {
			repls = append(repls, editor.Replacement{
				Start: lineStart,
				End:   lineStart + len(lineText),
				Width: float32(tok.Spacing48) * 10,
				Label: "分隔线",
				Content: func(e ui.Element, r editor.Replacement) {
					e.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
							ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border.Alpha(0.75)))
						})
					})
				},
			})
			lineStart += len(rawLine)
			continue
		}

		// 1b. Plain Headings (# .. ######, H1–H6 per FS-2026-006 Item #1) -> Editorial typographic scale;
		// NEVER prepend step numbers onto plain headings outside <step>, and NEVER double-prefix
		// headings inside <step> whose title already starts with explicit numbering (01, 1., 二、, etc.).
		isPlainHeading := false
		if level, hPrefixEnd, okH := matchHeadingFast(lineText); okH {
			isPlainHeading = true
			absLineOff := docOffset + lineStart
			var snExplicit *StepNode
			var snTagHeader *StepNode
			if stepTree != nil && level <= 6 {
				if cand := stepTree.ByLineStart[absLineOff]; cand != nil && cand.SourceKind == "heading" {
					snExplicit = cand
				} else if ow := StepOwnerAtOffset(stepTree, absLineOff); ow != nil && ow.IsStepTag && absLineOff >= ow.OpenTagEnd && absLineOff < ow.CloseTagStart {
					// Check if this heading is the primary title heading of the <step> block.
					titleTail := strings.TrimSpace(coreasterdoc.StripHeadingAsterComment(lineText[hPrefixEnd:]))
					if titleTail != "" && titleTail == strings.TrimSpace(ow.Title) {
						snTagHeader = ow
					}
				}
			}
			var fSize float32
			var lh float32 = 1.45
			weight := 600
			switch level {
			case 1:
				fSize = float32(tok.TextPage)
				lh = 1.5
			case 2:
				fSize = float32(tok.TextSection) + 2
				lh = 1.48
			case 3:
				fSize = float32(tok.TextSection) + 1
				lh = 1.45
			case 4:
				fSize = float32(tok.TextProse) + 1
				lh = 1.45
			case 5:
				fSize = float32(tok.TextProse)
				lh = 1.45
			default:
				fSize = float32(tok.TextData)
				lh = 1.45
			}
			var pillLabel string
			if snExplicit != nil {
				pillLabel, _, _, fSize, weight, lh, _ = stepHeaderZ1Typography(snExplicit, tok)
			} else if snTagHeader != nil {
				pillLabel, _, _, fSize, weight, lh, _ = stepHeaderZ1Typography(snTagHeader, tok)
			}
			styles = append(styles, editor.LineStyle{
				Line:       lineIdx,
				Font:       editor.Font{Family: fontFamily, Size: fSize, Weight: weight},
				LineHeight: lh,
			})
			if !isActive {
				titleAfterHashes := ""
				if hPrefixEnd < len(lineText) {
					titleAfterHashes = lineText[hPrefixEnd:]
				}
				if snExplicit != nil {
					if titleHasLeadingStepNumber(titleAfterHashes) {
						repls = append(repls, editor.Replacement{
							Start: lineStart,
							End:   lineStart + hPrefixEnd,
						})
					} else {
						repls = append(repls, editor.Replacement{
							Start: lineStart,
							End:   lineStart + hPrefixEnd,
							Text:  pillLabel + " ",
							Color: tok.TextMuted,
							Label: pillLabel,
						})
					}
				} else if snTagHeader != nil {
					// Inside frameless `<step>` blocks the eyebrow already shows `步骤 N`,
					// so simply fold `### ` cleanly without duplicating the step number.
					repls = append(repls, editor.Replacement{
						Start: lineStart,
						End:   lineStart + hPrefixEnd,
					})
				} else {
					repls = append(repls, editor.Replacement{
						Start: lineStart,
						End:   lineStart + hPrefixEnd,
					})
				}
				// Fold trailing ` <!-- aster:section -->` or ` <!-- aster:step ... -->` to 0-width invisible metadata.
				if strings.Contains(lineText, "<!--") {
					if commRawStart, commRawEnd, isStepC, isSecC, _ := coreasterdoc.ParseHeadingMetaComment(lineText); (isStepC || isSecC) && commRawStart >= hPrefixEnd {
						repls = append(repls, editor.Replacement{
							Start: lineStart + commRawStart,
							End:   lineStart + commRawEnd,
							Text:  "",
						})
					}
				}
			}
		}

		// 2-quote. UI-01: Obsidian Callouts (all 13 types + aliases) & 1-3 level nested blockquotes (`> `, `>> `, `>>> `)
		if len(trimmed) > 0 && trimmed[0] == '>' {
			if strings.Contains(lineText, "[!") {
				if cm := reMDCalloutHeader.FindStringSubmatchIndex(lineText); cm != nil {
					kindKey := strings.ToLower(lineText[cm[2]:cm[3]])
					foldMod := ""
					if cm[4] >= 0 && cm[5] > cm[4] {
						foldMod = lineText[cm[4]:cm[5]]
					}
					activeCalloutTone = calloutToneFromKeyword(kindKey)
					calloutKey := fmt.Sprintf("%d:%s", docOffset+lineStart, kindKey)
					folded := false
					if calloutHooks != nil && calloutHooks.isFolded != nil {
						folded = calloutHooks.isFolded(calloutKey, foldMod, activeCalloutTone)
					} else if foldMod == "-" {
						folded = true
					}
					if focused {
						if endLn, ok := calloutEndLine[lineIdx]; ok && activeLine >= lineIdx && activeLine <= endLn {
							folded = false
						}
					}
					activeCalloutFolded = folded
					if !isActive {
						titleTail := strings.TrimSpace(lineText[cm[6]:cm[7]])
						col, icon, label := calloutVisualMeta(tok, activeCalloutTone)
						prefixEnd := cm[6]
						if titleTail == "" {
							prefixEnd = cm[1]
						}
						labelW := estimateChipWidth(label, float32(tok.TextMeta))
						badgeW := labelW + float32(tok.Spacing24) + float32(tok.Spacing4)
						if titleTail == "" {
							badgeW += float32(tok.Spacing4)
						}
						chevIcon := lucide.ChevronDown()
						if folded {
							chevIcon = lucide.ChevronRight()
						}
						repls = append(repls, editor.Replacement{
							Start:       lineStart + cm[0],
							End:         lineStart + prefixEnd,
							Width:       badgeW,
							Label:       label,
							Interactive: calloutHooks != nil && calloutHooks.onToggleFold != nil,
							Content: func(e ui.Element, r editor.Replacement) {
								e.Style(style.Height(style.Fill))
								e.Children(func() {
									ui.Row().Style(style.Height(style.Fill), style.Align(style.Center), style.Padding(0, float32(tok.Spacing4), 0, 0), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Box().Style(style.Width(3), style.Height(style.Fill), style.Background(col))
										labelCol := tok.TextMuted
										if activeCalloutTone == "warning" || activeCalloutTone == "danger" || activeCalloutTone == "failure" || activeCalloutTone == "bug" {
											labelCol = col
										}
										pillBtn := ui.ButtonBase().Key("callout-fold:"+calloutKey).
											Style(
												style.Height(float32(tok.Spacing20)),
												style.Padding(0, float32(tok.Spacing4)),
												style.Radius(float32(tok.ControlRadius)),
												style.Background(style.Transparent),
												style.Hover(style.Background(col.Alpha(0.10))),
											).
											Label(label)
										pillBtn.Children(func() {
											ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
												ui.Icon(chevIcon).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(labelCol))
												ui.Icon(icon).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(labelCol))
												ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(labelCol), style.SingleLine(true))
											})
										})
										pillBtn.OnClick(func() {
											if calloutHooks != nil && calloutHooks.onToggleFold != nil {
												calloutHooks.onToggleFold(calloutKey, !folded)
											}
										})
									})
								})
							},
						})
					}
					goto afterQuoteCheck
				}
			}
			if em := reMDEmojiCallout.FindStringSubmatchIndex(lineText); em != nil {
				emTok := lineText[em[2]:em[3]]
				activeCalloutTone = calloutToneFromEmoji(emTok)
				activeCalloutFolded = false
				if !isActive {
					col, icon, _ := calloutVisualMeta(tok, activeCalloutTone)
					repls = append(repls, editor.Replacement{
						Start: lineStart + em[0],
						End:   lineStart + em[1],
						Width: float32(tok.Spacing24) + float32(tok.Spacing4),
						Label: activeCalloutTone,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Style(style.Height(style.Fill))
							e.Children(func() {
								ui.Row().Style(style.Height(style.Fill), style.Align(style.Center), style.Padding(0, float32(tok.Spacing4), 0, 0), style.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Box().Style(style.Width(3), style.Height(style.Fill), style.Background(col))
									ui.Icon(icon).Style(style.Width(float32(tok.Spacing12)+2), style.Height(float32(tok.Spacing12)+2), style.TextColor(col))
								})
							})
						},
					})
				}
			} else if bqDepth, bmEnd, okBQ := matchNestedBlockquoteFast(lineText); okBQ {
				if activeCalloutTone == "" {
					activeCalloutTone = "quote"
				}
				if !isActive {
					if activeCalloutFolded {
						styles = append(styles, editor.LineStyle{
							Line:       lineIdx,
							Font:       editor.Font{Family: fontFamily, Size: 1},
							LineHeight: 0.01,
						})
						repls = append(repls, editor.Replacement{
							Start: lineStart,
							End:   lineStart + len(lineText),
							Text:  "",
						})
					} else {
						col, _, _ := calloutVisualMeta(tok, activeCalloutTone)
						depthCap := bqDepth
						barGap := float32(tok.Spacing8)
						totalW := float32(depthCap)*float32(tok.Spacing12) + float32(depthCap-1)*2
						repls = append(repls, editor.Replacement{
							Start: lineStart,
							End:   lineStart + bmEnd,
							Width: totalW,
							Label: "引用",
							Content: func(e ui.Element, r editor.Replacement) {
								e.Style(style.Height(style.Fill))
								e.Children(func() {
									ui.Row().Style(style.Height(style.Fill), style.Align(style.Center), style.Gap(barGap)).Children(func() {
										for d := 0; d < depthCap; d++ {
											barCol := col
											if d > 0 {
												barCol = col.Alpha(0.65)
											}
											ui.Box().Style(style.Width(3), style.Height(style.Fill), style.Background(barCol))
										}
									})
								})
							},
						})
					}
				}
			} else {
				activeCalloutTone = ""
				activeCalloutFolded = false
			}
		} else {
			activeCalloutTone = ""
			activeCalloutFolded = false
		}
	afterQuoteCheck:

		// 2. Task list `- [ ] ` / `- [x] `, Unordered list `- ` / `* ` / `+ `, and Ordered list `1. `:
		// Obsidian Live Preview parity (FS-2026-006 Items #6-#8): keep checkbox / bullet / number
		// rendered even on the active caret line whenever caret is AFTER the prefix, unfolding raw
		// syntax only when selection touches the line or caret enters `[0, prefixEnd)`.
		if indEnd, mBoxStart, mBoxEnd, chByte, okTask := matchTaskLiveFast(lineText); okTask {
			boxStart := lineStart + mBoxStart
			boxEnd := lineStart + mBoxEnd
			if !isSelectedLine && !spanTouched(boxStart, boxEnd) {
				indentLvl := listIndentLevel(lineText[:indEnd])
				indentPx := float32(indentLvl) * float32(tok.Spacing24)
				checked := chByte != ' '
				minBoxSz := float32(14)
				if fnHooks != nil && fnHooks.mobileCompact {
					minBoxSz = 18
				}
				boxSz := float32(tok.Spacing12) + 2 // crisp 14dp optical checkbox matching 14dp body text
				if boxSz < minBoxSz {
					boxSz = minBoxSz
				}
				chkColW := float32(tok.Spacing24) - 2
				if minW := boxSz + float32(tok.Spacing8); chkColW < minW {
					chkColW = minW
				}
				repls = append(repls, editor.Replacement{
					Start:       boxStart,
					End:         boxEnd,
					Width:       indentPx + chkColW,
					Interactive: allowCheckToggle,
					Label:       map[bool]string{true: "已完成", false: "未完成"}[checked],
					Content: func(e ui.Element, r editor.Replacement) {
						e.Style(style.Height(style.Fill))
						e.Children(func() {
							ui.Row().Style(style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Start), style.Padding(0, float32(tok.Spacing4), 0, indentPx)).Children(func() {
								chkAttrs := []style.Attr{
									style.Width(boxSz),
									style.Height(boxSz),
									style.Radius(float32(tok.Spacing4)),
									style.AlignSelf(style.Center),
								}
								if checked {
									chkAttrs = append(chkAttrs, style.Background(tok.Accent))
								} else {
									chkAttrs = append(chkAttrs, style.Background(tok.Surface), style.BorderWidth(1.5), style.BorderColor(tok.BorderStrong))
								}
								chkEl := ui.ButtonBase().Style(chkAttrs...).KeepFocus().Label(r.Label)
								chkEl.DrawOver(func(p *ui.Painter, rect ui.Rect) {
									if checked {
										var path ui.Path
										path.MoveTo(rect.X+rect.W*0.22, rect.Y+rect.H*0.52).
											LineTo(rect.X+rect.W*0.42, rect.Y+rect.H*0.72).
											LineTo(rect.X+rect.W*0.78, rect.Y+rect.H*0.30)
										p.StrokePath(&path, 1.75, tok.AccentText)
									}
								})
								if allowCheckToggle && onToggleCheck != nil {
									chkEl.OnClick(func() {
										onToggleCheck(r.Start, r.End, !checked)
									})
								}
							})
						})
					},
				})
			}
		} else if indEnd, markerPos, bPrefixEnd, okBul := matchBulletFast(lineText); okBul {
			if !isSelectedLine && !spanTouched(lineStart, lineStart+bPrefixEnd) {
				indentLvl := listIndentLevel(lineText[:indEnd])
				if indentLvl > 0 {
					indentPx := float32(indentLvl) * float32(tok.Spacing24)
					glyph := "•"
					if indentLvl >= 2 {
						glyph = "◦"
					}
					repls = append(repls, editor.Replacement{
						Start: lineStart,
						End:   lineStart + bPrefixEnd,
						Width: indentPx + float32(tok.Spacing16),
						Label: glyph,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Style(style.Height(style.Fill))
							e.Children(func() {
								ui.Row().Style(style.Height(style.Fill), style.Align(style.Center), style.Padding(0, float32(tok.Spacing4), 0, indentPx)).Children(func() {
									ui.Text(glyph).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
								})
							})
						},
					})
				} else {
					repls = append(repls, editor.Replacement{
						Start: lineStart + markerPos,
						End:   lineStart + markerPos + 1,
						Text:  "•",
						Color: tok.Accent,
					})
				}
			}
		} else if indEnd, numS, numE, ordEnd, okOrd := matchOrderedListFullFast(lineText); okOrd {
			if !isSelectedLine && !spanTouched(lineStart, lineStart+ordEnd) {
				indentLvl := listIndentLevel(lineText[:indEnd])
				indentPx := float32(indentLvl) * float32(tok.Spacing24)
				numTok := lineText[numS:numE] + "."
				numW := float32(tok.Spacing24)
				if len(numTok) > 3 {
					numW = float32(tok.Spacing32)
				}
				repls = append(repls, editor.Replacement{
					Start: lineStart,
					End:   lineStart + ordEnd,
					Width: indentPx + numW,
					Label: numTok,
					Content: func(e ui.Element, r editor.Replacement) {
						e.Style(style.Height(style.Fill))
						e.Children(func() {
							ui.Row().Style(style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Start), style.Padding(0, 0, 0, indentPx)).Children(func() {
								ui.Text(numTok).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
							})
						})
					},
				})
			}
		}

		// 3. Obsidian 3A token-level inline Markdown syntax hiding:
		//    - Selected lines always unfold full raw Markdown source.
		//    - Caret line unfolds ONLY the token overlapping the caret (or whole line for legacy callers with selStart < 0).
		//    - Non-active lines hide all inline syntax delimiters.
		tokTouched := func(relS, relE int) bool {
			if isSelectedLine {
				return true
			}
			if !isCaretLine {
				return false
			}
			if selStart < 0 || selEnd < 0 {
				return true
			}
			return curOff >= lineStart+relS && curOff <= lineStart+relE
		}
		inInlineWin := !useInlineViewportWin || (lineIdx >= inlineWinFirst && lineIdx <= inlineWinLast)
		if !isSelectedLine && inInlineWin {
			// Scan inline code spans FIRST so nothing inside `code` is ever parsed as Markdown/LaTeX/link/tag.
			var codeSpans [][]int
			if strings.IndexByte(lineText, '`') >= 0 {
				codeSpans = reMDCode.FindAllStringSubmatchIndex(lineText, -1)
				for _, m := range codeSpans {
					if frameCtx != nil {
						frameCtx.textBgs = append(frameCtx.textBgs, editor.TextBackground{
							Start: lineStart + m[2],
							End:   lineStart + m[3],
							Color: tok.Elevated,
						})
						frameCtx.semToks = append(frameCtx.semToks, editor.SemanticToken{
							Start: lineStart + m[2],
							End:   lineStart + m[3],
							Kind:  editor.TokenCode,
						})
					}
					if tokTouched(m[0], m[1]) {
						continue
					}
					repls = append(repls,
						editor.Replacement{Start: lineStart + m[0], End: lineStart + m[0] + 1},
						editor.Replacement{Start: lineStart + m[1] - 1, End: lineStart + m[1]},
					)
				}
			}
			inCodeSpan := func(pos int) bool {
				for _, cs := range codeSpans {
					if pos >= cs[0] && pos < cs[1] {
						return true
					}
				}
				return false
			}
			occupiedRanges := make([][2]int, 0, len(codeSpans)+8)
			for _, cs := range codeSpans {
				occupiedRanges = append(occupiedRanges, [2]int{cs[0], cs[1]})
			}
			inOccupied := func(pos int) bool {
				for _, occ := range occupiedRanges {
					if pos >= occ[0] && pos < occ[1] {
						return true
					}
				}
				return false
			}
			// Obsidian single-line hidden comments (`%% ... %%`, FS-2026-006 Item #4)
			if strings.Contains(lineText, "%%") {
				for _, cm := range scanInlineObsidianComments(lineText, inCodeSpan) {
					occupiedRanges = append(occupiedRanges, cm)
					if tokTouched(cm[0], cm[1]) {
						if frameCtx != nil {
							frameCtx.semToks = append(frameCtx.semToks, editor.SemanticToken{
								Start: lineStart + cm[0],
								End:   lineStart + cm[1],
								Kind:  editor.TokenComment,
							})
						}
						continue
					}
					repls = append(repls, editor.Replacement{
						Start: lineStart + cm[0],
						End:   lineStart + cm[1],
						Text:  "",
					})
				}
			}
			// Emphasis: `***bi***`, `___bi___`, `**b**`, `__b__`, `*i*`, `_i_` (guards `a_b_c` & `\*`/`\_`, Item #2)
			if strings.IndexByte(lineText, '*') >= 0 || strings.IndexByte(lineText, '_') >= 0 {
				for _, em := range scanEmphasisSpans(lineText, inOccupied) {
					if frameCtx != nil {
						tk := editor.TokenEmphasis
						if em.Kind == 2 {
							tk = editor.TokenStrong
						} else if em.Kind == 3 {
							tk = editor.TokenInserted
						}
						frameCtx.semToks = append(frameCtx.semToks, editor.SemanticToken{
							Start: lineStart + em.Start + em.DelimLen,
							End:   lineStart + em.End - em.DelimLen,
							Kind:  tk,
						})
					}
					if tokTouched(em.Start, em.End) {
						continue
					}
					repls = append(repls,
						editor.Replacement{Start: lineStart + em.Start, End: lineStart + em.Start + em.DelimLen},
						editor.Replacement{Start: lineStart + em.End - em.DelimLen, End: lineStart + em.End},
					)
				}
			}
			// Strikethrough `~~del~~` (Item #3)
			if strings.Contains(lineText, "~~") {
				for _, m := range reMDStrike.FindAllStringSubmatchIndex(lineText, -1) {
					if inOccupied(m[0]) || isEscapedAt(lineText, m[0]) {
						continue
					}
					if frameCtx != nil {
						frameCtx.semToks = append(frameCtx.semToks, editor.SemanticToken{
							Start: lineStart + m[2],
							End:   lineStart + m[3],
							Kind:  editor.TokenDeleted,
						})
					}
					if tokTouched(m[0], m[1]) {
						continue
					}
					repls = append(repls,
						editor.Replacement{Start: lineStart + m[0], End: lineStart + m[0] + 2},
						editor.Replacement{Start: lineStart + m[1] - 2, End: lineStart + m[1]},
					)
				}
			}
			// Highlight `==mark==` (warm amber paper tint in edit & render states, Item #3)
			if strings.Contains(lineText, "==") {
				for _, hl := range scanInlineHighlights(lineText, inOccupied) {
					if frameCtx != nil {
						frameCtx.textBgs = append(frameCtx.textBgs, editor.TextBackground{
							Start: lineStart + hl[0] + 2,
							End:   lineStart + hl[1] - 2,
							Color: tok.WarningBg,
						})
					}
					if tokTouched(hl[0], hl[1]) {
						continue
					}
					repls = append(repls,
						editor.Replacement{Start: lineStart + hl[0], End: lineStart + hl[0] + 2},
						editor.Replacement{Start: lineStart + hl[1] - 2, End: lineStart + hl[1]},
					)
				}
			}
			for _, wm := range scanLineWikiBrackets(lineText) {
				if inCodeSpan(wm.start) {
					continue
				}
				occupiedRanges = append(occupiedRanges, [2]int{wm.start, wm.end})
				if tokTouched(wm.start, wm.end) {
					continue
				}
				isEmbed := wm.isEmbed
				target := strings.TrimSpace(lineText[wm.targetStart:wm.targetEnd])
				disp := target
				if wm.aliasStart >= 0 && strings.TrimSpace(lineText[wm.aliasStart:wm.aliasEnd]) != "" {
					disp = strings.TrimSpace(lineText[wm.aliasStart:wm.aliasEnd])
				} else if !isEmbed {
					disp = trimWikiNoteExt(target)
				}
				if !isEmbed && onOpenVault != nil && target != "" {
					docRel := target
					pillLabel := firstNonEmpty(disp, target)
					pillW := estimateInlinePillWidth(pillLabel, float32(tok.TextMeta), true)
					repls = append(repls, editor.Replacement{
						Start:       lineStart + wm.start,
						End:         lineStart + wm.end,
						Width:       pillW,
						Interactive: true,
						Label:       pillLabel,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Children(func() {
								ui.Row().Style(style.Align(style.Center)).Children(func() {
									pill := ui.ButtonBase().
										Style(style.Padding(0, float32(tok.Spacing8)*0.75), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(0)).
										KeepFocus().Label(pillLabel)
									pill.Children(func() {
										ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
											ui.Icon(lucide.FileText()).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(tok.Accent))
											ui.Text(pillLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Accent), style.SingleLine(true))
										})
									})
									components.Tooltip(pill, "打开实验文档："+docRel)
									pill.OnClick(func() {
										onOpenVault(docRel)
									})
								})
							})
						},
					})
					continue
				}
				// Hide `[[` and `]]` (and leading `!` if inline)
				openEnd := wm.targetStart
				closeStart := wm.targetEnd
				if wm.aliasStart >= 0 {
					// Keep alias display if present
					openEnd = wm.aliasStart
					closeStart = wm.aliasEnd
				}
				repls = append(repls,
					editor.Replacement{Start: lineStart + wm.start, End: lineStart + openEnd},
					editor.Replacement{Start: lineStart + closeStart, End: lineStart + wm.end},
				)
			}
			if strings.Contains(lineText, "[@") {
				for _, m := range reMDInlineMention.FindAllStringSubmatchIndex(lineText, -1) {
				if inCodeSpan(m[0]) || (m[1] < len(lineText) && lineText[m[1]] == '{') {
					continue
				}
				occupiedRanges = append(occupiedRanges, [2]int{m[0], m[1]})
				if tokTouched(m[0], m[1]) {
					continue
				}
				rawLabel := strings.TrimSpace(lineText[m[2]:m[3]])
				href := strings.TrimSpace(lineText[m[4]:m[5]])
				if rawLabel == "" || href == "" {
					continue
				}
				if strings.HasPrefix(href, "asterlab://pantry?code=") {
					// Pure-paper Markdown: zero pill box, zero dot, zero border, zero click hijack.
					// Fades `@` to TextMuted.Alpha(0.55) while keeping reagent name raw in tok.Text.
					// 1px dashed underline + Ctrl+Hover / Ctrl+Click are handled by semantic cues.
					repls = append(repls,
						editor.Replacement{
							Start: lineStart + m[0],
							End:   lineStart + m[2],
							Text:  "@",
							Color: tok.TextMuted.Alpha(0.55),
						},
						editor.Replacement{
							Start: lineStart + m[3],
							End:   lineStart + m[1],
						},
					)
				} else if strings.HasPrefix(href, "asterlab://vivarium?cage=") {
					rawCage := strings.TrimPrefix(href, "asterlab://vivarium?cage=")
					if dec, err := url.QueryUnescape(rawCage); err == nil && dec != "" {
						rawCage = dec
					}
					chipLabel := "@" + rawLabel
					chipW := estimateInlinePillWidth(rawLabel, float32(tok.TextMeta), true)
					cageCapture := rawCage
					repls = append(repls, editor.Replacement{
						Start:       lineStart + m[0],
						End:         lineStart + m[1],
						Width:       chipW,
						Interactive: true,
						Label:       chipLabel,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Children(func() {
								ui.Row().Style(style.Align(style.Center)).Children(func() {
									pill := ui.ButtonBase().
										Style(style.Padding(0, float32(tok.Spacing8)*0.75), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(0)).
										KeepFocus().Label(chipLabel)
									pill.Children(func() {
										ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
											ui.Icon(lucide.Box()).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(tok.Accent))
											ui.Text(rawLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Accent), style.SingleLine(true))
										})
									})
									if calloutHooks != nil && calloutHooks.lookupCage != nil {
										if cInfo, ok := calloutHooks.lookupCage(cageCapture); ok {
											renderCageHoverPreview(pill, tok, cInfo)
										} else if cInfo, ok := calloutHooks.lookupCage(rawLabel); ok {
											renderCageHoverPreview(pill, tok, cInfo)
										}
									}
									pill.OnClick(func() {
										if onClickTarget != nil && cageCapture != "" {
											onClickTarget(cageCapture, "")
										}
									})
								})
							})
						},
					})
				} else if strings.HasPrefix(href, "#") {
					objID := strings.TrimSpace(strings.TrimPrefix(href, "#"))
					chipLabel := "@" + rawLabel
					chipW := estimateInlinePillWidth(rawLabel, float32(tok.TextMeta), true)
					repls = append(repls, editor.Replacement{
						Start:       lineStart + m[0],
						End:         lineStart + m[1],
						Width:       chipW,
						Interactive: true,
						Label:       chipLabel,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Children(func() {
								ui.Row().Style(style.Align(style.Center)).Children(func() {
									pill := ui.ButtonBase().
										Style(style.Padding(0, float32(tok.Spacing8)*0.75), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(0)).
										KeepFocus().Label(chipLabel)
									pill.Children(func() {
										ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
											ui.Icon(lucide.Link2()).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(tok.Accent))
											ui.Text(rawLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Accent), style.SingleLine(true))
										})
									})
									if calloutHooks != nil && calloutHooks.lookupCage != nil {
										if cInfo, ok := calloutHooks.lookupCage(objID); ok {
											renderCageHoverPreview(pill, tok, cInfo)
										} else if cInfo, ok := calloutHooks.lookupCage(rawLabel); ok {
											renderCageHoverPreview(pill, tok, cInfo)
										}
									}
									pill.OnClick(func() {
										if onClickTarget != nil && objID != "" {
											onClickTarget(objID, "")
										}
									})
								})
							})
						},
					})
				}
			}
			}
			// Plugin URI links (e.g. `[p.4](paper://doc/smith2025/page/4)` or `[p.4](paper://smith2025?p=4&annot=a1)`):
			// render cleanly as restrained interactive badges on non-active lines while preserving raw Markdown on active line.
			if strings.Contains(lineText, "](") && strings.Contains(lineText, "://") {
				for _, m := range reMDPluginLink.FindAllStringSubmatchIndex(lineText, -1) {
					if inCodeSpan(m[0]) {
						continue
					}
					overlaps := false
					for _, occ := range occupiedRanges {
						if m[0] < occ[1] && m[1] > occ[0] {
							overlaps = true
							break
						}
					}
					if overlaps {
						continue
					}
					rawLabel := strings.TrimSpace(lineText[m[2]:m[3]])
					href := strings.TrimSpace(lineText[m[4]:m[5]])
					if rawLabel == "" || !isPluginLinkScheme(href) {
						continue
					}
					occupiedRanges = append(occupiedRanges, [2]int{m[0], m[1]})
					if tokTouched(m[0], m[1]) {
						continue
					}
					if calloutHooks != nil && calloutHooks.onOpenPluginURI != nil {
						hrefCapture := href
						labelCapture := rawLabel
						onOpen := calloutHooks.onOpenPluginURI
						isPaper := strings.HasPrefix(strings.ToLower(href), "paper://")
						tip := "打开插件链接：" + href
						if isPaper {
							tip = "文献原文回跳：" + labelCapture
						}
						chipW := estimateInlinePillWidth(labelCapture, float32(tok.TextMeta), true)
						repls = append(repls, editor.Replacement{
							Start:       lineStart + m[0],
							End:         lineStart + m[1],
							Width:       chipW,
							Interactive: true,
							Label:       labelCapture,
							Content: func(e ui.Element, r editor.Replacement) {
								e.Children(func() {
									ui.Row().Style(style.Align(style.Center)).Children(func() {
										pill := ui.ButtonBase().
											Style(style.Padding(0, float32(tok.Spacing8)*0.75), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(0)).
											KeepFocus().Label(labelCapture)
										pill.Children(func() {
											ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
												ic := lucide.Link2()
												if isPaper {
													ic = lucide.BookOpen()
												}
												ui.Icon(ic).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(tok.Accent))
												ui.Text(labelCapture).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Accent), style.SingleLine(true))
											})
										})
										components.Tooltip(pill, tip)
										pill.OnClick(func() {
											onOpen(hrefCapture)
										})
									})
								})
							},
						})
					} else {
						repls = append(repls,
							editor.Replacement{Start: lineStart + m[0], End: lineStart + m[2]},
							editor.Replacement{Start: lineStart + m[3], End: lineStart + m[1]},
						)
					}
				}
			}
			// Live Inline Committed Legacy Dilution / Molarity Tokens (`@Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL]`)
			// Smoothly folded into pure plain text (zero box, zero dot, zero click hijack);
			// Ctrl+Hover shows the above-line whisper bar and Ctrl+Click opens the recipe card.
			if calloutHooks != nil && strings.IndexByte(lineText, '[') >= 0 {
				if dilMatches := extractCommittedDilutionTokens(lineText); len(dilMatches) > 0 {
					for _, dm := range dilMatches {
						if inCodeSpan(dm.Start) {
							continue
						}
						occupiedRanges = append(occupiedRanges, [2]int{dm.Start, dm.End})
						if tokTouched(dm.Start, dm.End) {
							continue
						}
						dmCap := dm
						refLabel, shortRes := formatCollapsedLegacyToken(dmCap.Token)
						dispText := refLabel
						if shortRes != "" {
							if dispText != "" {
								dispText += " · " + shortRes
							} else {
								dispText = shortRes
							}
						}
						if dispText == "" {
							dispText = dmCap.Token
						}
						if strings.HasPrefix(dispText, "@") {
							repls = append(repls,
								editor.Replacement{
									Start: lineStart + dm.Start,
									End:   lineStart + dm.Start + 1,
									Text:  "@",
									Color: tok.TextMuted.Alpha(0.55),
								},
								editor.Replacement{
									Start: lineStart + dm.Start + 1,
									End:   lineStart + dm.End,
									Text:  strings.TrimPrefix(dispText, "@"),
									Color: tok.Text,
									Label: dmCap.Token,
								},
							)
						} else {
							repls = append(repls, editor.Replacement{
								Start: lineStart + dm.Start,
								End:   lineStart + dm.End,
								Text:  dispText,
								Color: tok.Text,
								Label: dmCap.Token,
							})
						}
					}
				}
			}
			// Live Inline Scientific Primitives (`{{@param.od600}}`, `{{@calc.id.key}}`, `{{@timer.id}}`, `{{@group.id}}`, `{{@plate.id:A5}}`)
			if strings.Contains(lineText, "{{@") {
				if sciMatches := reMDInlineSciRef.FindAllStringSubmatchIndex(lineText, -1); len(sciMatches) > 0 {
				var sciGraph *SciGraph
				if doc != nil {
					sciGraph = BuildSciGraph(doc)
				}
				useDark := calloutHooks != nil && calloutHooks.dark
				for _, m := range sciMatches {
					if inCodeSpan(m[0]) {
						continue
					}
					occupiedRanges = append(occupiedRanges, [2]int{m[0], m[1]})
					if tokTouched(m[0], m[1]) {
						continue
					}
					kind := lineText[m[2]:m[3]]
					ref := lineText[m[4]:m[5]]
					res := resolveInlineSciRef(doc, sciGraph, kind, ref, useDark)
					isTimerControl := res.Kind == "timer" && res.Found && !res.IsDeviated
					isWarnPill := !res.Found || res.IsDeviated
					pillW := estimateInlineSciRefWidth(res, float32(tok.TextData), tok)
					resCap := res
					matchOff := lineStart + m[0]
					repls = append(repls, editor.Replacement{
						Start:       lineStart + m[0],
						End:         lineStart + m[1],
						Width:       pillW,
						Interactive: true,
						Label:       resCap.Text,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Children(func() {
								ui.Row().Style(style.Align(style.Center)).Children(func() {
									key := fmt.Sprintf("sci-ref:%s:%d", resCap.Kind, matchOff)
									if isWarnPill {
										pill := ui.ButtonBase().Key(key).
											Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.WarningBg), style.BorderWidth(0)).
											KeepFocus().Label(resCap.Text)
										pill.Children(func() {
											ui.Text(resCap.Text).
												Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.WarningText), style.FontFeatures("tnum"), style.SingleLine(true))
										})
										if resCap.Tooltip != "" {
											components.Tooltip(pill, resCap.Tooltip)
										}
										pill.OnClick(func() {
											if resCap.Found && onClickTarget != nil && resCap.TargetModuleID != "" {
												onClickTarget(resCap.TargetModuleID, resCap.TargetSub)
											}
										})
										return
									}

									if isTimerControl {
										bgCol := tok.Elevated
										fgCol := tok.Text
										switch resCap.TimerStatus {
										case "running":
											bgCol = tok.WarningBg
											fgCol = tok.WarningText
										case "completed":
											bgCol = tok.Elevated
											fgCol = tok.Success
										}
										pill := ui.ButtonBase().Key(key).
											Style(
												style.Padding(0, float32(tok.Spacing8)*0.75),
												style.Radius(float32(tok.ControlRadius)),
												style.Background(bgCol),
												style.BorderWidth(0),
												style.Hover(style.Background(tok.SelectedRow)),
											).
											KeepFocus().Label(resCap.Text)
										pill.Children(func() {
											ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
												tmIcon := lucide.Play()
												if resCap.TimerStatus == "running" {
													tmIcon = lucide.Pause()
												} else if resCap.TimerStatus == "completed" {
													tmIcon = lucide.Check()
												}
												ui.Icon(tmIcon).Style(style.Width(float32(tok.TextMeta)), style.Height(float32(tok.TextMeta)), style.TextColor(fgCol))
												ui.Text(resCap.Text).
													Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(fgCol), style.FontFeatures("tnum"), style.SingleLine(true))
											})
										})
										if resCap.Tooltip != "" {
											components.Tooltip(pill, resCap.Tooltip)
										}
										pill.OnClick(func() {
											if calloutHooks != nil && calloutHooks.onToggleTimer != nil {
												calloutHooks.onToggleTimer(resCap.TargetModuleID)
											} else if onClickTarget != nil && resCap.TargetModuleID != "" {
												onClickTarget(resCap.TargetModuleID, resCap.TargetSub)
											}
										})
										return
									}

									// Data/link inline refs (`param`, `calc`, `group`, `plate`):
									// render as calm inline typography rather than boxed pills.
									linkBtn := ui.ButtonBase().Key(key).
										Style(
											style.Padding(0, float32(tok.Spacing4)*0.5),
											style.Radius(float32(tok.ControlRadius)),
											style.Background(style.Transparent),
											style.Hover(style.Background(tok.GhostHover)),
										).
										KeepFocus().Label(resCap.Text)
									fgCol := tok.Text
									if resCap.Kind == "plate" {
										fgCol = tok.Accent
									}
									linkBtn.Children(func() {
										ui.Column().Style(style.Gap(0)).Children(func() {
											ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
												if resCap.HasColorDot {
													dotSz := float32(tok.Spacing8) * 0.75
													ui.Box().Style(style.Width(dotSz), style.Height(dotSz), style.Radius(float32(tok.PillRadius)), style.Background(resCap.DotColor))
												}
												txtAttrs := []style.Attr{
													style.FontSize(float32(tok.TextData)),
													style.TextColor(fgCol),
													style.FontFeatures("tnum"),
													style.SingleLine(true),
												}
												if resCap.Kind == "param" || resCap.Kind == "calc" {
													txtAttrs = append(txtAttrs, style.FontWeight(style.Bold))
												}
												ui.Text(resCap.Text).Style(txtAttrs...)
											})
											if resCap.Kind == "calc" {
												ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Accent.Alpha(0.45)))
											} else if resCap.Kind == "plate" {
												ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Accent.Alpha(0.30)))
											}
										})
									})
									if resCap.Tooltip != "" {
										components.Tooltip(linkBtn, resCap.Tooltip)
									}
									linkBtn.OnClick(func() {
										if onClickTarget != nil && resCap.TargetModuleID != "" {
											onClickTarget(resCap.TargetModuleID, resCap.TargetSub)
										}
									})
								})
							})
						},
					})
				}
			}
			}
			// Bare `@试剂名` mentions: pure-paper Markdown typography — fade only `@` to
			// TextMuted.Alpha(0.55) while keeping the reagent name in normal tok.Text.
			// Zero box, zero fill, zero border, zero dot, zero click hijack.
			if strings.IndexByte(lineText, '@') >= 0 {
				if bareMatches := findBareAtReagentMatches(lineText, occupiedRanges); len(bareMatches) > 0 {
					for _, bm := range bareMatches {
						if tokTouched(bm.Start, bm.End) {
							continue
						}
						repls = append(repls, editor.Replacement{
							Start: lineStart + bm.Start,
							End:   lineStart + bm.Start + 1,
							Text:  "@",
							Color: tok.TextMuted.Alpha(0.55),
							Label: "@" + bm.Name,
						})
					}
				}
			}
			// Obsidian/Tufte inline Markdown footnote superscript pills `[^1]` on non-touched tokens
			if strings.Contains(lineText, "[^") && reFootnoteDefLine.FindStringIndex(lineText) == nil {
				for _, m := range reMDFootnoteRef.FindAllStringSubmatchIndex(lineText, -1) {
					if inCodeSpan(m[0]) || (m[1] < len(lineText) && lineText[m[1]] == ':') {
						continue
					}
					if tokTouched(m[0], m[1]) {
						continue
					}
					fnID := strings.TrimSpace(lineText[m[2]:m[3]])
					if fnID == "" {
						continue
					}
					entry := FootnoteEntry{ID: fnID}
					dispNum := fnID
					if fnHooks != nil && fnHooks.doc != nil {
						if found := fnHooks.doc.ByID[fnID]; found != nil {
							entry = *found
							dispNum = strconv.Itoa(found.Number)
						}
					}
					supW := float32(len([]rune(dispNum)))*float32(tok.TextMeta)*0.75 + float32(tok.Spacing8) + 4
					if supW < float32(tok.Spacing20)+2 {
						supW = float32(tok.Spacing20) + 2
					}
					matchOff := lineStart + m[0]
					repls = append(repls, editor.Replacement{
						Start:       lineStart + m[0],
						End:         lineStart + m[1],
						Width:       supW,
						Interactive: true,
						Label:       "脚注 " + dispNum,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Style(style.Height(style.Fill))
							e.Children(func() {
								ui.Row().Style(style.Height(style.Fill), style.Align(style.Start), style.Padding(float32(tok.Spacing4)*0.25, 0, 0, float32(tok.Spacing4)*0.25)).Children(func() {
									active := fnHooks != nil && fnHooks.isActiveFN != nil && fnHooks.isActiveFN(fnID)
									bg := tok.Elevated
									fg := tok.Text
									bc := tok.Border
									if active {
										bg = tok.AccentSoftBg
										fg = tok.Accent
										bc = tok.Accent.Alpha(0.45)
									}
									draggingSig := ui.NewSignal(false)
									pill := ui.ButtonBase().Key(fmt.Sprintf("fn-sup:%s:%d", fnID, matchOff)).
										Style(
											style.MinWidth(supW-2),
											style.Height(float32(tok.TextMeta)+float32(tok.Spacing4)+2),
											style.Padding(0, float32(tok.Spacing4)*0.5),
											style.Align(style.Center),
											style.Justify(style.Center),
											style.Radius(float32(tok.ControlRadius)),
											style.Background(bg),
											style.BorderWidth(1),
											style.BorderColor(bc),
										).
										KeepFocus().
										Label("批注 " + dispNum).
										OnHover(func(in bool) {
											if in && fnHooks != nil && fnHooks.onHover != nil {
												fnHooks.onHover(fnID)
											}
										}).
										OnDragging(func(d bool) {
											draggingSig.Set(d)
										})
									pill.Children(func() {
										ui.Text(dispNum).Style(style.FontSize(float32(tok.TextMeta)-1), style.FontWeight(style.Semibold), style.TextColor(fg), style.FontFeatures("tnum"))
									})
									previewOpenSig := ui.NewSignal(false)
									popOpenNow := fnHooks != nil && fnHooks.isPopOpen != nil && fnHooks.isPopOpen(fnID)
									if fnHooks != nil && !fnHooks.mobileCompact && !popOpenNow && fnHooks.renderPreview != nil {
										components.PreviewCard(pill, func(panel ui.Element) {
											fnHooks.renderPreview(panel, tok, entry, fnHooks.editable)
										}, ui.PreviewCardOptions{Open: previewOpenSig})
									} else {
										tip := fmt.Sprintf("批注 %s", dispNum)
										if strings.TrimSpace(entry.Body) != "" {
											tip = fmt.Sprintf("批注 %s：%s", dispNum, singleLineFootnotePreview(entry.Body))
										} else {
											tip = fmt.Sprintf("批注 %s（点击补充内容）", dispNum)
										}
										components.Tooltip(pill, tip)
									}
									pill.OnClick(func() {
										previewOpenSig.Set(false)
										if !draggingSig.Peek() && fnHooks != nil && fnHooks.onClickFN != nil {
											fnHooks.onClickFN(fnID)
										}
									})
									if popOpenNow && fnHooks.renderPop != nil {
										popOpenSig := ui.NewSignal(true)
										ui.Watch(popOpenSig.Get, func(open, _ bool) {
											if !open && fnHooks.setPopOpen != nil {
												fnHooks.setPopOpen(fnID, false)
											}
										})
										components.Popover(pill, popOpenSig, func(panel ui.Element) {
											panel.Style(
												style.Background(tok.Surface),
												style.BorderWidth(1),
												style.BorderColor(tok.Border),
												style.Radius(float32(tok.PanelRadius)),
												style.Shadow(style.BoxShadow{X: 0, Y: float32(tok.Spacing8), Blur: float32(tok.Spacing24), Spread: 0, Color: tok.ShadowColor}),
											)
											fnHooks.renderPop(ui.Current(), tok, entry, fnHooks.editable)
										})
									}
								})
							})
						},
					})
				}
			}
			// Standard external links `[label](https://...)` / `mailto:` (FS-2026-006 Item #9; rejects javascript:/data:)
			if strings.Contains(lineText, "](") {
				for _, lm := range scanStandardHTTPLinks(lineText, inOccupied) {
					occupiedRanges = append(occupiedRanges, [2]int{lm.Start, lm.End})
					if frameCtx != nil {
						frameCtx.semToks = append(frameCtx.semToks, editor.SemanticToken{
							Start: lineStart + lm.LabelStart,
							End:   lineStart + lm.LabelEnd,
							Kind:  editor.TokenLink,
						})
					}
					if tokTouched(lm.Start, lm.End) {
						continue
					}
					repls = append(repls,
						editor.Replacement{Start: lineStart + lm.Start, End: lineStart + lm.LabelStart},
						editor.Replacement{Start: lineStart + lm.LabelEnd, End: lineStart + lm.End},
					)
				}
			}
			// Minimalist inline LaTeX (`$...$`, FS-2026-006 Item #13):
			// - Editing state: italic + soft theme accent tint via TokenRegexp (ZERO floating preview bubble!)
			// - Rendered state: transparent paper surface (NO gray pill box!), Math Serif TextProse*1.05,
			//   Height(Fill) vertical baseline centering, tight width with zero trailing gap.
			var mathSpans [][]int
			if strings.IndexByte(lineText, '$') >= 0 {
				for _, m := range reMDInlineMath.FindAllStringSubmatchIndex(lineText, -1) {
					if inOccupied(m[0]) || inOccupied(m[1]-1) || isEscapedAt(lineText, m[0]) || isEscapedAt(lineText, m[1]-1) {
						continue
					}
					// Skip `$$` display delimiters
					if (m[0] > 0 && lineText[m[0]-1] == '$') || (m[1] < len(lineText) && lineText[m[1]] == '$') {
						continue
					}
					inner := lineText[m[2]:m[3]]
					if !looksLikeInlineLatex(inner) {
						continue
					}
					mathSpans = append(mathSpans, []int{m[0], m[1]})
					occupiedRanges = append(occupiedRanges, [2]int{m[0], m[1]})
					if tokTouched(m[0], m[1]) {
						if frameCtx != nil {
							frameCtx.semToks = append(frameCtx.semToks, editor.SemanticToken{
								Start: lineStart + m[0],
								End:   lineStart + m[1],
								Kind:  editor.TokenRegexp,
							})
						}
						continue
					}
					expr := strings.TrimSpace(inner)
					pretty := formatLatexInlinePretty(expr)
					parsedNode, pErr := ParseLatexMath(expr)
					use2D := pErr == nil && parsedNode != nil && canUse2DMathNode(expr)
					mathSize := float32(tok.TextProse) * 1.05
					chipW := measureInlineLatexNodeWidth(tok, expr, pretty, parsedNode, use2D, mathSize)
					repls = append(repls, editor.Replacement{
						Start: lineStart + m[0],
						End:   lineStart + m[1],
						Width: chipW,
						Label: pretty,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Style(style.Height(style.Fill))
							e.Children(func() {
								ui.Row().Style(
									style.Height(style.Fill),
									style.Align(style.Center),
								).Children(func() {
									if use2D {
										RenderMathNode(tok, parsedNode, mathSize, tok.Text)
									} else {
										renderNativeScriptRow(tok, expr, mathSize, tok.Text, true, false)
									}
								})
							})
						},
					})
				}
			}
			// Inline academic HTML `<sup>`, `<sub>`, `<kbd>`, `<br>` (FS-2026-006 Item #18; zero attributes/scripts)
			if strings.IndexByte(lineText, '<') >= 0 {
				for _, hm := range scanInlineAcademicHTML(lineText, inOccupied) {
					occupiedRanges = append(occupiedRanges, [2]int{hm.Start, hm.End})
					if tokTouched(hm.Start, hm.End) {
						continue
					}
					hmCap := hm
					switch hmCap.Tag {
					case "sup", "sub":
						scriptSz := maxFloat32(10, float32(tok.TextProse)*0.72)
						w := measureInlineTextSpanWidth(hmCap.Inner, scriptSz, false) + 2
						offset := float32(tok.TextProse) * 0.28
						repls = append(repls, editor.Replacement{
							Start: lineStart + hmCap.Start,
							End:   lineStart + hmCap.End,
							Width: w,
							Label: hmCap.Inner,
							Content: func(e ui.Element, r editor.Replacement) {
								e.Style(style.Height(style.Fill))
								e.Children(func() {
									ui.Row().Style(style.Height(style.Fill), style.Align(style.Center)).Children(func() {
										padTop, padBot := float32(0), float32(0)
										if hmCap.Tag == "sup" {
											padBot = offset
										} else {
											padTop = offset
										}
										ui.Box().Style(style.Padding(padTop, 0, padBot, 0)).Children(func() {
											ui.Text(hmCap.Inner).Style(style.FontSize(scriptSz), style.TextColor(tok.Text), style.SingleLine(true))
										})
									})
								})
							},
						})
					case "kbd":
						kbdSz := float32(tok.TextMeta)
						w := measureInlineTextSpanWidth(hmCap.Inner, kbdSz, false) + float32(tok.Spacing12)
						repls = append(repls, editor.Replacement{
							Start: lineStart + hmCap.Start,
							End:   lineStart + hmCap.End,
							Width: w,
							Label: hmCap.Inner,
							Content: func(e ui.Element, r editor.Replacement) {
								e.Style(style.Height(style.Fill))
								e.Children(func() {
									ui.Row().Style(style.Height(style.Fill), style.Align(style.Center)).Children(func() {
										ui.Row().Style(
											style.Padding(0, float32(tok.Spacing4)),
											style.Radius(float32(tok.ControlRadius)),
											style.Background(tok.Elevated),
											style.BorderWidth(1),
											style.BorderColor(tok.BorderStrong),
											style.Align(style.Center),
										).Children(func() {
											ui.Text(hmCap.Inner).Style(style.Font("monospace"), style.FontSize(kbdSz), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true))
										})
									})
								})
							},
						})
					case "br":
						repls = append(repls, editor.Replacement{
							Start: lineStart + hmCap.Start,
							End:   lineStart + hmCap.End,
							Text:  "↵ ",
							Color: tok.TextMuted.Alpha(0.6),
						})
					}
				}
			}
			// Inline tags `#水凝胶` / `#课题/水凝胶` (FS-2026-006 Item #17; isolated from headings, URLs, hex colors)
			if strings.IndexByte(lineText, '#') >= 0 && !isPlainHeading {
				for _, tg := range scanInlineTags(lineText, inOccupied) {
					occupiedRanges = append(occupiedRanges, tg)
					if tokTouched(tg[0], tg[1]) {
						continue
					}
					tagTxt := lineText[tg[0]:tg[1]]
					tagW := measureInlineTextSpanWidth(tagTxt, float32(tok.TextMeta), false) + float32(tok.Spacing12)
					repls = append(repls, editor.Replacement{
						Start: lineStart + tg[0],
						End:   lineStart + tg[1],
						Width: tagW,
						Label: tagTxt,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Style(style.Height(style.Fill))
							e.Children(func() {
								ui.Row().Style(style.Height(style.Fill), style.Align(style.Center)).Children(func() {
									ui.Row().Style(
										style.Padding(0, float32(tok.Spacing4)),
										style.Radius(float32(tok.PillRadius)),
										style.Background(tok.Elevated),
										style.Align(style.Center),
									).Children(func() {
										ui.Text(tagTxt).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
									})
								})
							})
						},
					})
				}
			}
			// Backslash escapes `\*`, `\#`, `\-`, `\$`, `\[`, `\\` (FS-2026-006 Item #5; never touches code/math)
			if strings.IndexByte(lineText, '\\') >= 0 {
				for _, escPos := range scanBackslashEscapes(lineText, inOccupied) {
					if tokTouched(escPos, escPos+2) {
						continue
					}
					repls = append(repls, editor.Replacement{
						Start: lineStart + escPos,
						End:   lineStart + escPos + 1,
						Text:  "",
					})
				}
			}
			// UI-01: Plain scientific powers (`10^-3`, `10^8`, `cm^2`) outside code/math spans render with native raised superscripts.
			if strings.IndexByte(lineText, '^') >= 0 {
				inMathSpan := func(pos int) bool {
					for _, ms := range mathSpans {
						if pos >= ms[0] && pos < ms[1] {
							return true
						}
					}
					return false
				}
				for _, m := range rePlainSciPower.FindAllStringIndex(lineText, -1) {
					if inOccupied(m[0]) || inMathSpan(m[0]) || tokTouched(m[0], m[1]) {
						continue
					}
					rawPow := lineText[m[0]:m[1]]
					prettyPow := formatLatexInlinePretty(rawPow)
					powW := measureInlineLatexWidth(tok, rawPow, prettyPow, false, float32(tok.TextProse))
					repls = append(repls, editor.Replacement{
						Start: lineStart + m[0],
						End:   lineStart + m[1],
						Width: powW,
						Label: prettyPow,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Style(style.Height(style.Fill))
							e.Children(func() {
								ui.Row().Style(style.Height(style.Fill), style.Align(style.Center)).Children(func() {
									renderNativeScriptRow(tok, rawPow, float32(tok.TextProse), tok.Text, false, false)
								})
							})
						},
					})
				}
			}
		}

		// 4. Inline `{@...}` scientific relation attributes (diagnostics always; chip replacement on non-touched tokens)
		if strings.Contains(lineText, "{@") {
			lineRels := ExtractInlineRelations(lineText, true)
			for _, ir := range lineRels {
				if ir.AttrEnd <= ir.AttrStart {
					continue
				}
				localAttrStart := lineStart + ir.AttrStart
				localAttrEnd := lineStart + ir.AttrEnd
				globalSpanStart := docOffset + lineStart + ir.SpanStart
				rr, hasResolved := resolvedBySpan[globalSpanStart]
				hasIssue := hasResolved && len(rr.Issues) > 0
				if hasIssue {
					diags = append(diags, editor.Diagnostic{
						Start:    localAttrStart,
						End:      localAttrEnd,
						Severity: editor.SeverityWarning,
						Message:  strings.Join(rr.Issues, "；"),
						Source:   "科学关联校验",
					})
				}
				if !tokTouched(ir.AttrStart, ir.AttrEnd) {
					chipLabel := formatRelationChipLabel(ir, rr, hasResolved)
					chipW := estimateChipWidth(chipLabel, float32(tok.TextMeta))
					bgCol := tok.AccentSoftBg
					fgCol := tok.Accent
					bdCol := tok.Accent.Alpha(0.35)
					if hasIssue {
						bgCol = tok.Warning.Alpha(0.14)
						fgCol = tok.Warning
						bdCol = tok.Warning.Alpha(0.55)
					}
					var clickObj, clickSub string
					if len(rr.Contexts) > 0 {
						clickObj = rr.Contexts[0].ObjectID
						clickSub = rr.Contexts[0].SubTarget
					} else if len(ir.Targets) > 0 {
						clickObj = ir.Targets[0].ObjectID
						if len(ir.Targets[0].SubTargets) > 0 {
							clickSub = ir.Targets[0].SubTargets[0]
						}
					}
					repls = append(repls, editor.Replacement{
						Start:       localAttrStart,
						End:         localAttrEnd,
						Width:       chipW,
						Interactive: true,
						Label:       chipLabel,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Children(func() {
								ui.Row().Style(style.Align(style.Center)).Children(func() {
									pill := ui.ButtonBase().
										Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(bgCol), style.BorderWidth(1), style.BorderColor(bdCol)).
										KeepFocus().Label(chipLabel)
									pill.Children(func() {
										ui.Text(chipLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fgCol), style.SingleLine(true))
									})
									pill.OnClick(func() {
										if onClickTarget != nil && clickObj != "" {
											onClickTarget(clickObj, clickSub)
										}
									})
								})
							})
						},
					})
				}
			}
		}

		// 5. No mid-number line wrap (`2.04`, `1,000-fold`): wrap decimal/comma-grouped
		// numeric tokens (`\d[.,]\d`) as atomic inline spans on non-active prose lines so
		// MyGo soft-wrap never breaks right after `.` or `,` flanked by digits.
		// On large documents (>160 lines), restrict atomic-number replacements to the visible
		// viewport window so 2,000-10,000 line documents avoid thousands of off-screen elements.
		inNumWindow := len(lines) <= 160
		if !inNumWindow {
			w0, w1 := activeLine-40, activeLine+80
			if frameCtx != nil && frameCtx.visLast > 0 {
				w0 = frameCtx.visFirst - 30
				w1 = frameCtx.visLast + 60
			}
			inNumWindow = lineIdx >= w0 && lineIdx <= w1
		}
		if !isActive && !isPlainHeading && inNumWindow && strings.ContainsAny(lineText, ".,") {
			var numScratch [8][2]int
			numMatches := scanAtomicNumberTokensFast(lineText, numScratch[:0])
			if len(numMatches) > 0 {
				var codeSpansNum [][]int
				if strings.IndexByte(lineText, '`') >= 0 {
					codeSpansNum = reMDCode.FindAllStringIndex(lineText, -1)
				}
				var boldSpansNum [][]int
				if strings.Contains(lineText, "**") {
					boldSpansNum = reMDBold.FindAllStringSubmatchIndex(lineText, -1)
				}
				lineEnd := lineStart + len(lineText)
				for _, nm := range numMatches {
					absStart := lineStart + nm[0]
					absEnd := lineStart + nm[1]
					// Skip inside backtick code spans
					skip := false
					for _, cs := range codeSpansNum {
						if nm[0] < cs[1] && nm[1] > cs[0] {
							skip = true
							break
						}
					}
					if skip {
						continue
					}
					// Skip inside Markdown link targets `](...)` or raw URLs
					before := lineText[:nm[0]]
					if openURL := strings.LastIndex(before, "]("); openURL >= 0 && strings.IndexByte(before[openURL:], ')') < 0 {
						continue
					}
					// Skip if overlapping any existing replacement on this line (O(1) slice from lineReplStart)
					for _, er := range repls[lineReplStart:] {
						if er.End <= lineStart || er.Start >= lineEnd {
							continue
						}
						if absStart < er.End && absEnd > er.Start {
							skip = true
							break
						}
					}
					if skip {
						continue
					}
					isBoldNum := false
					for _, bs := range boldSpansNum {
						if nm[0] >= bs[2] && nm[1] <= bs[3] {
							isBoldNum = true
							break
						}
					}
					numTxt := lineText[nm[0]:nm[1]]
					numW := measureInlineTextSpanWidth(numTxt, float32(tok.TextProse), false) + 2
					repls = append(repls, editor.Replacement{
						Start: absStart,
						End:   absEnd,
						Width: numW,
						Label: numTxt,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Style(style.Height(style.Fill))
							e.Children(func() {
								attrs := []style.Attr{
									style.FontSize(float32(tok.TextProse)),
									style.TextColor(tok.Text),
									style.FontFeatures("tnum"),
									style.SingleLine(true),
									style.NoShrink(true),
								}
								if isBoldNum {
									attrs = append(attrs, style.FontWeight(style.Bold))
								}
								ui.Row().Style(style.Height(style.Fill), style.Align(style.Center)).Children(func() {
									ui.Text(numTxt).Style(attrs...)
								})
							})
						},
					})
				}
			}
		}

		if plainLines != nil && !isPlainHeading && len(repls) == lineReplStart &&
			(handledStepLine == nil || !handledStepLine[lineIdx]) &&
			isPlainCursorLineFast(lineText) {
			plainLines[lineIdx] = true
		}

		lineStart += len(rawLine)
	}
	return styles, repls, diags, inlays, blocks, stepRails
}

func canUse2DMathNode(expr string) bool {
	return !strings.Contains(expr, `\approx`) && !strings.Contains(expr, `\text`) &&
		!strings.Contains(expr, `\%`) && !strings.Contains(expr, `\sim`) &&
		!strings.Contains(expr, `\circ`) && !strings.Contains(expr, `\degree`) &&
		!strings.Contains(expr, `\pm`) && !strings.Contains(expr, `\le`) &&
		!strings.Contains(expr, `\ge`) && !strings.Contains(expr, `\ne`) &&
		!strings.Contains(expr, `\infty`) && !strings.Contains(expr, `\to`) &&
		!strings.Contains(expr, `\right`) && !strings.Contains(expr, `\left`) &&
		!reLatexOpCmd.MatchString(expr)
}

func splitDisplayMathRows(expr string) []string {
	norm := strings.ReplaceAll(expr, `\\`, "\n")
	rawRows := strings.Split(norm, "\n")
	var out []string
	for _, r := range rawRows {
		tr := strings.TrimSpace(r)
		if tr != "" {
			out = append(out, tr)
		}
	}
	if len(out) == 0 && strings.TrimSpace(expr) != "" {
		return []string{strings.TrimSpace(expr)}
	}
	return out
}

func listIndentLevel(ws string) int {
	cols := 0
	for _, r := range ws {
		if r == '\t' {
			cols += 2
		} else {
			cols++
		}
	}
	lvl := cols / 2
	if lvl > 4 {
		lvl = 4
	}
	return lvl
}

func calloutToneFromKeyword(kw string) string {
	switch strings.ToLower(strings.TrimSpace(kw)) {
	case "abstract", "summary", "tldr":
		return "abstract"
	case "info":
		return "info"
	case "todo":
		return "todo"
	case "tip", "hint", "important":
		return "tip"
	case "success", "check", "done":
		return "success"
	case "question", "help", "faq":
		return "question"
	case "warning", "caution", "attention":
		return "warning"
	case "failure", "fail", "missing":
		return "failure"
	case "danger", "error":
		return "danger"
	case "bug":
		return "bug"
	case "example":
		return "example"
	case "quote", "cite":
		return "quote"
	case "obs", "observation":
		return "obs"
	case "dev", "deviation":
		return "dev"
	default:
		return "note"
	}
}

func calloutToneFromEmoji(em string) string {
	switch em {
	case "⚠️", "⚠":
		return "warning"
	case "❗":
		return "danger"
	case "💡", "✅":
		return "tip"
	default:
		return "note"
	}
}

func calloutVisualMeta(tok theme.Tokens, tone string) (col style.Color, icon *ui.SVG, label string) {
	switch tone {
	case "abstract":
		return tok.Accent, lucide.FileText(), "摘要"
	case "info":
		return tok.InfoText, lucide.Info(), "信息"
	case "todo":
		return tok.Accent, lucide.ListChecks(), "待办"
	case "tip":
		return tok.Success, lucide.Lightbulb(), "提示"
	case "success":
		return tok.Success, lucide.Check(), "完成"
	case "question":
		return tok.Warning, lucide.Info(), "疑问"
	case "warning":
		return tok.Warning, lucide.TriangleAlert(), "提醒"
	case "failure":
		return tok.Danger, lucide.CircleAlert(), "失败"
	case "danger":
		return tok.Danger, lucide.CircleAlert(), "警告"
	case "bug":
		return tok.Danger, lucide.CircleAlert(), "缺陷"
	case "example":
		return tok.Accent, lucide.BookOpen(), "示例"
	case "obs":
		return tok.Accent, lucide.Eye(), "观察"
	case "dev":
		return tok.Warning, lucide.TriangleAlert(), "偏离"
	case "quote":
		return tok.BorderStrong, lucide.Quote(), "引用"
	default:
		return tok.Accent, lucide.Info(), "说明"
	}
}

func formatRelationChipLabel(ir InlineRelation, rr ResolvedRelation, hasResolved bool) string {
	var parts []string
	if hasResolved && len(rr.Contexts) > 0 {
		for _, tc := range rr.Contexts {
			base := firstNonEmpty(tc.ObjectTitle, tc.ObjectID)
			if tc.SubTarget != "" {
				parts = append(parts, base+"·"+tc.SubTarget)
			} else {
				parts = append(parts, base)
			}
		}
	} else {
		for _, t := range ir.Targets {
			if len(t.SubTargets) > 0 {
				parts = append(parts, t.ObjectID+"·"+strings.Join(t.SubTargets, ","))
			} else {
				parts = append(parts, t.ObjectID)
			}
		}
	}
	if ir.Timepoint != "" {
		parts = append(parts, ir.Timepoint)
	}
	if ir.FOV > 0 {
		parts = append(parts, fmt.Sprintf("FOV%d", ir.FOV))
	}
	if len(parts) == 0 {
		return ir.RawAttr
	}
	return strings.Join(parts, " · ")
}

func stepHeaderZ1Typography(sn *StepNode, tok theme.Tokens) (label string, numFontSize float32, numWeight style.Weight, titleFontSize float32, titleWeight int, lineHeight float32, rightPad float32) {
	depth := 0
	rawNum := "1"
	if sn != nil {
		depth = sn.Depth
		if strings.TrimSpace(sn.Number) != "" {
			rawNum = strings.TrimSpace(sn.Number)
		}
	}
	switch {
	case depth <= 0:
		label = rawNum + "."
		if strings.HasSuffix(rawNum, ".") {
			label = rawNum
		}
		numFontSize = float32(tok.TextSection) + 3
		numWeight = style.Semibold
		titleFontSize = float32(tok.TextSection) + 3
		titleWeight = 600
		lineHeight = 1.35
		rightPad = float32(tok.Spacing4)
	case depth == 1:
		label = rawNum
		numFontSize = float32(tok.TextSection) + 1
		numWeight = style.Medium
		titleFontSize = float32(tok.TextSection) + 1
		titleWeight = 600
		lineHeight = 1.35
		rightPad = float32(tok.Spacing4)
	default:
		label = rawNum
		numFontSize = float32(tok.TextBody)
		numWeight = style.Regular
		titleFontSize = float32(tok.TextBody)
		titleWeight = 500
		lineHeight = 1.35
		rightPad = float32(tok.Spacing4)
	}
	return
}

func estimateZ1StepNumberWidth(label string, fontSize, rightPad float32) float32 {
	var w float32
	for _, r := range label {
		switch {
		case r == '.':
			w += fontSize * 0.32
		case r >= '0' && r <= '9':
			w += fontSize * 0.62
		case r > 0x7F:
			w += fontSize * 1.02
		default:
			w += fontSize * 0.56
		}
	}
	return w + rightPad + 2
}

func estimateStepPillWidth(label string, fontSize float32) float32 {
	// Include outer spacing, 3px left accent stripe, inner padding, and bold glyph advance
	// so scaled UIs (1.2x/1.5x) never truncate "STEP 1" into "STE...".
	w := fontSize*2.6 + 12
	for _, r := range label {
		switch {
		case r > 0x7F:
			w += fontSize * 1.06
		case r == ' ':
			w += fontSize * 0.42
		case r >= 'A' && r <= 'Z':
			w += fontSize * 0.78
		default:
			w += fontSize * 0.68
		}
	}
	if w < 52 {
		w = 52
	}
	return w
}

func estimateInlineSciRefWidth(res resolvedInlineSciRef, fontSize float32, tok theme.Tokens) float32 {
	if res.Kind == "timer" && res.Found && !res.IsDeviated {
		return estimateInlinePillWidth(res.Text, float32(tok.TextMeta), true) + float32(tok.Spacing8)
	}
	if !res.Found || res.IsDeviated {
		return estimateInlinePillWidth(res.Text, float32(tok.TextMeta), false) + float32(tok.Spacing4)
	}
	var w float32 = float32(tok.Spacing4) + 2
	if res.HasColorDot {
		w += float32(tok.Spacing8)*0.75 + float32(tok.Spacing4)
	}
	for _, r := range res.Text {
		if r > 0x7F {
			w += fontSize * 1.02
		} else {
			w += fontSize * 0.60
		}
	}
	return w
}

func estimateInlinePillWidth(label string, fontSize float32, hasIcon bool) float32 {
	var w float32 = 12 // left+right pill padding + borders
	if hasIcon {
		w += fontSize + 6 // icon width + gap
	}
	for _, r := range label {
		if r > 0x7F {
			w += fontSize * 1.04
		} else {
			w += fontSize * 0.62
		}
	}
	return w
}

func estimateChipWidth(label string, fontSize float32) float32 {
	var w float32 = 22
	for _, r := range label {
		if r > 0x7F {
			w += fontSize * 1.02
		} else {
			w += fontSize * 0.62
		}
	}
	if w < 48 {
		w = 48
	}
	return w
}

// renderLiveMarkdownSegment renders a top-level Markdown prose segment (or step prose@1)
// using MyGo's native editor.View with Obsidian Live Preview decorations, IME-safe `/`
// Slash commands, `{@` scientific target completions, and unified relation Hover cards.
func (v *View) renderLiveMarkdownSegment(

	key string,
	text string,
	docOffset int,
	readOnly bool,
	allowCheckToggle bool,
	placeholder string,
	stepID string,
	onCommit func(nextText string),
) {
	v.renderLiveMarkdownSegmentFull(key, "科学笔记正文", text, docOffset, readOnly, allowCheckToggle, placeholder, stepID, false, func(nextText string) string {
		if onCommit != nil {
			onCommit(nextText)
		}
		return ""
	}, nil)
}

func (v *View) renderLiveMarkdownSegmentFull(

	key string,
	a11yLabel string,
	text string,
	docOffset int,
	readOnly bool,
	allowCheckToggle bool,
	placeholder string,
	stepID string,
	isTail bool,
	onCommit func(nextText string) (ownedSource string),
	onBlur func(curText string),
) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	tok := theme.GetTokens(t)
	if v.liveEditors == nil {
		v.liveEditors = map[string]*liveEditorEntry{}
	}
	if a11yLabel == "" {
		a11yLabel = "科学笔记正文"
	}
	entry := v.liveEditors[key]
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	isUnifiedSingleBuf := key == "prose-flow:root:1" && !readOnly && !v.LabMode
	hasInlineStepTag := containsStepTagCI(norm)
	if !isUnifiedSingleBuf &&
		!hasInlineStepTag &&
		!strings.HasPrefix(key, "gfm-raw:") &&
		!strings.HasPrefix(key, "gfm-prose:") &&
		!strings.HasPrefix(key, "blk-raw:") &&
		!strings.HasPrefix(key, "blk-prose:") &&
		!strings.HasPrefix(key, "step-hdr:") &&
		!(entry != nil && entry.state != nil && ui.Untrack(entry.state.Focused)) &&
		hasGFMPipeTable(norm) {
		v.renderProseWithGFMTables(key, a11yLabel, norm, docOffset, readOnly, allowCheckToggle, placeholder, stepID, isTail, onCommit, onBlur)
		return
	}
	shouldSplitRichBlocks := hasCalloutOrQuoteInProse(norm)
	if readOnly {
		shouldSplitRichBlocks = hasRichBlockInProse(norm)
	}
	if !isUnifiedSingleBuf &&
		!hasInlineStepTag &&
		!strings.HasPrefix(key, "gfm-raw:") &&
		!strings.HasPrefix(key, "blk-raw:") &&
		!strings.HasPrefix(key, "blk-prose:") &&
		!strings.HasPrefix(key, "step-hdr:") &&
		v.pendingFocusLiveKey != key &&
		!(entry != nil && entry.state != nil && ui.Untrack(entry.state.Focused)) &&
		shouldSplitRichBlocks {
		v.renderProseWithRichBlocks(key, a11yLabel, norm, docOffset, readOnly, allowCheckToggle, placeholder, stepID, isTail, onCommit, onBlur)
		return
	}
	if entry == nil {
		buf := editor.NewBuffer(norm)
		if lang := editor.LanguageFor("note.md"); lang != nil {
			buf.SetLanguage(lang)
		}
		st := &editor.State{
			Buffer:          buf,
			SoftWrap:        true,
			LineNumbers:     editor.LineNumbersOff,
			FitContent:      true,
			NoScrollbars:    true,
			NoActiveLine:    true,
			NoIndentGuides:  true,
			NoFolding:       true,
			NoAutoClose:     true,
			NoScrollPastEnd: true,
			Placeholder:     placeholder,
			Label:           a11yLabel,
			Bindings: []editor.Binding{
				{Mods: ui.Cmd, Key: ui.KeyE, Command: editor.NoCommand},
			},
		}
		entry = &liveEditorEntry{
			state:             st,
			syncedText:        norm,
			lastVersion:       ^uint64(0),
			lastActiveLn:      -1,
			toolbarSlashStart: -1,
			docOffset:         docOffset,
		}
		v.liveEditors[key] = entry
	}
	wasMounted := entry.mounted
	wasLiveFocused := entry.state != nil && ui.Untrack(entry.state.Focused)
	// Preserve mounted entry.state across frames instead of reconstructing a fresh
	// editor.State (which wipes IME MarkedRange/Composing and throws away shaped lines).
	rebuiltFocused := wasMounted && !readOnly && v.pendingFocusLiveKey == "" && (wasLiveFocused || (v.lastFocusedLiveKey == key && entry.wasFocused))
	entry.docOffset = docOffset
	entry.stepID = stepID
	entry.onCommit = onCommit
	st := entry.state
	st.Label = a11yLabel
	if isTail && !readOnly {
		pad := float32(360)
		if vpH := c.Size().Peek().Height; vpH > 0 && vpH*0.52 > pad {
			pad = vpH * 0.52
		}
		st.BottomPadding = pad
	} else {
		st.BottomPadding = 0
	}
	if len(st.Bindings) == 0 {
		st.Bindings = []editor.Binding{
			{Mods: ui.Cmd, Key: ui.KeyE, Command: editor.NoCommand},
		}
	}
	entry.mounted = true
	if isTail && !readOnly {
		v.lastActiveTailKey = key
	}

	// Sync external edits (Undo/Redo, Agent CLI writes, or Command Bus mutations) into buffer
	// via UTF-8 rune-safe surgical patches (XC-2026-001), NEVER Buffer.Reset.
	// While IME composition is active (st.Composing()==true), enqueue external updates
	// in FIFO order and flush/recompute cleanly once composition ends.
	isComposing := ui.Untrack(st.Composing)
	entry.wasComposing = isComposing
	curBuf := strings.ReplaceAll(st.Buffer.String(), "\r\n", "\n")
	curDocSrc := ""
	if v.Doc != nil {
		curDocSrc = v.Doc.Source
	}
	isSelfCommit := entry.lastOwnedSource != "" && curDocSrc == entry.lastOwnedSource
	if curDocSrc != "" && !isSelfCommit && entry.lastDocSrcForUndo != "" && curDocSrc != entry.lastDocSrcForUndo {
		entry.docUndoPreferred = true
	}
	if curDocSrc != "" {
		entry.lastDocSrcForUndo = curDocSrc
	}
	hasExternalChange := entry.forceSync || (norm != entry.syncedText && !isSelfCommit)
	if isComposing {
		if hasExternalChange && !entry.toolbarSlashActive {
			enqueuePendingExternalPatch(entry, entry.syncedText, norm, PatchUndoRemote, "external_sync", "")
			entry.forceSync = false
		}
	} else if !entry.toolbarSlashActive {
		if entry.hasPendingExternal {
			if applied, merged, _, finalText := flushPendingExternalPatches(entry); applied {
				curBuf = finalText
				entry.forceSync = false
				if merged && onCommit != nil {
					entry.lastOwnedSource = onCommit(finalText)
					entry.lastDocSrcForUndo = entry.lastOwnedSource
				}
			}
		} else if entry.forceSync || (norm != entry.syncedText && curBuf == entry.syncedText && !isSelfCommit) {
			entry.forceSync = false
			applySurgicalTextPatchToBuffer(st.Buffer, norm, PatchUndoRemote, "external_sync", "")
			entry.syncedText = norm
			entry.lastVersion = ^uint64(0)
			entry.lastActiveLn = -1
			entry.lastOwnedSource = ""
			entry.docUndoPreferred = true
			curBuf = norm
		} else if norm != entry.syncedText && curBuf != entry.syncedText && !isSelfCommit {
			// Concurrent local edit (e.g., IME commit) and external surgical update
			// (e.g., Calendar/Run): 3-way merge via UTF-8 rune-safe offset rebasing
			// instead of letting line 5389 overwrite the external edit with stale bytes.
			enqueuePendingExternalPatch(entry, entry.syncedText, norm, PatchUndoRemote, "external_sync", "")
			if applied, merged, _, finalText := flushPendingExternalPatches(entry); applied {
				curBuf = finalText
				entry.lastVersion = ^uint64(0)
				entry.lastActiveLn = -1
				entry.docUndoPreferred = true
				if merged && onCommit != nil {
					entry.lastOwnedSource = onCommit(finalText)
					entry.lastDocSrcForUndo = entry.lastOwnedSource
				}
			}
		}
	}

	markAllLiveEditorsForResync := func() {
		for _, other := range v.liveEditors {
			if other != nil {
				other.forceSync = true
				other.lastOwnedSource = ""
			}
		}
	}
	runDocUndo := func(park func()) bool {
		if readOnly || v.OnDocUndo == nil || ui.Untrack(st.Composing) {
			return false
		}
		if !entry.toolbarSlashActive && onCommit != nil {
			curNow := strings.ReplaceAll(st.Buffer.String(), "\r\n", "\n")
			if curNow != entry.syncedText {
				if _, _, _, matched := extractSlashSentinel(curNow, v.effectiveSlashItems()); !matched {
					entry.syncedText = curNow
					entry.lastOwnedSource = onCommit(curNow)
					entry.lastDocSrcForUndo = entry.lastOwnedSource
				}
			}
		}
		entry.docUndoPreferred = false
		if park != nil {
			park()
		}
		if v.OnDocUndo() {
			markAllLiveEditorsForResync()
			v.invalidate()
		}
		return true
	}
	runDocRedo := func(park func()) bool {
		if readOnly || v.OnDocRedo == nil || ui.Untrack(st.Composing) {
			return false
		}
		entry.docUndoPreferred = false
		if park != nil {
			park()
		}
		if v.OnDocRedo() {
			markAllLiveEditorsForResync()
			v.invalidate()
		}
		return true
	}

	st.ReadOnly = readOnly
	st.Placeholder = placeholder
	openCueCard := func(cue inlineSemanticCue) {
		if cue.Kind == inlineCueWikiLink {
			if v.OnOpenVaultLink != nil && cue.PantryCode != "" {
				st.ClosePopup()
				v.OnOpenVaultLink(cue.PantryCode)
				return
			}
		}
		if cue.Kind == inlineCueCage {
			if cue.PantryCode != "" {
				st.ClosePopup()
				v.focusRelationTarget(cue.PantryCode, "")
				return
			}
		}
		if cue.Kind == inlineCuePluginURI {
			if v.OnOpenPluginURI != nil && cue.PantryCode != "" {
				st.ClosePopup()
				v.OnOpenPluginURI(cue.PantryCode)
				return
			}
		}
		if cue.Kind == inlineCueExternalURL {
			if isSafeExternalURL(cue.PantryCode) {
				st.ClosePopup()
				_ = mygo.Shell.OpenExternal(cue.PantryCode)
				return
			}
		}
		cardKey := fmt.Sprintf("%s:%d:%d", key, cue.LineIdx, cue.Start)
		pantryNow := v.pantrySnapshotsForInlineCalc()
		st.ShowPopup(cue.Start, func(panel ui.Element) {
			switch cue.Kind {
			case inlineCueCalc:
				var onWriteBack func(string)
				if !readOnly && cue.Sug.Status == "ok" && cue.SpanEnd > cue.SpanStart {
					sStart, sEnd := cue.SpanStart, cue.SpanEnd
					onWriteBack = func(tokStr string) {
						full := st.Buffer.String()
						if sStart < 0 || sEnd > len(full) || sStart >= sEnd {
							return
						}
						nextAll := full[:sStart] + tokStr + full[sEnd:]
						nextCur := sStart + len(tokStr)
						applySurgicalTextPatchToBuffer(st.Buffer, nextAll, PatchUndoLocal, "inline_calc", "应用计算结果")
						st.Select(nextCur, nextCur)
						entry.syncedText = nextAll
						entry.lastVersion = ^uint64(0)
						entry.lastActiveLn = -1
						if onCommit != nil {
							entry.lastOwnedSource = onCommit(nextAll)
							entry.lastDocSrcForUndo = entry.lastOwnedSource
						}
						st.ClosePopup()
						v.invalidate()
					}
				}
				renderInlineCalcCardPanel(panel, tok, cardKey, cue.Sug, pantryNow, cue.Capsule, onWriteBack)
			case inlineCueFatal:
				renderInlineFatalCardPanel(panel, tok, cardKey, cue.Fatal, func() {
					if v.fatalBannerRevSig == nil {
						v.fatalBannerRevSig = ui.NewSignal(0)
					}
					v.dismissFatalAlert(key, cue.Fatal.RuleID)
					v.fatalBannerRevSig.Set(v.fatalBannerRevSig.Peek() + 1)
					st.ClosePopup()
					v.invalidate()
				})
			case inlineCueLegacyDilution:
				if cue.Sug.Status == "ok" {
					var onWriteBack func(string)
					if !readOnly && v.Doc != nil && v.OnChange != nil {
						gStart, gEnd := cue.LegacyGlobalStart, cue.LegacyGlobalEnd
						onWriteBack = func(tokStr string) {
							vol, unit := parseDilutionTokenVolUnit(tokStr)
							if nextSrc, _, ok := v.recalculateDilutionTokenInSource(v.Doc.Source, gStart, gEnd, vol, unit); ok {
								st.ClosePopup()
								v.OnChange(nextSrc)
								v.invalidate()
							}
						}
					}
					renderInlineCalcCardPanel(panel, tok, "legacy:"+cardKey, cue.Sug, pantryNow, cue.Capsule, onWriteBack)
				} else {
					info := ReagentCapsuleInfo{Name: firstNonEmpty(cue.ReagentName, cue.LegacyToken)}
					if cue.Capsule != nil {
						info = *cue.Capsule
					}
					renderInlineReagentCardPanel(panel, tok, cardKey, info, cue.LegacyToken, nil)
				}
			case inlineCueReagent:
				info := ReagentCapsuleInfo{Name: cue.ReagentName, LabelCode: cue.PantryCode}
				if cue.Capsule != nil {
					info = *cue.Capsule
				}
				var onLocate func()
				if v.OnLocatePantryCode != nil && (cue.PantryCode != "" || info.LabelCode != "" || info.ID != "") {
					code := firstNonEmpty(cue.PantryCode, info.LabelCode, cue.ReagentName)
					onLocate = func() {
						st.ClosePopup()
						v.OnLocatePantryCode(code)
					}
				}
				renderInlineReagentCardPanel(panel, tok, cardKey, info, cue.ReagentName, onLocate)
			}
		})
	}
	if entry.dragSelSig == nil {
		entry.dragSelSig = ui.NewSignal([3]int{0, 0, 0})
	}
	if entry.blockSpans == nil {
		entry.blockSpans = map[string][2]int{}
	}
	clearDragVisualFreeze := func() {
		entry.dragSelectedVisualFreeze = false
		if entry.dragSelSig != nil && entry.dragSelSig.Peek()[0] != 0 {
			entry.dragSelSig.Set([3]int{0, 0, 0})
		}
	}
	updateDragOverlayFromSelection := func() {
		if entry.dragSelSig == nil {
			return
		}
		sel := ui.Untrack(st.Selection)
		focused := ui.Untrack(st.Focused)
		lo, hi := sel.Start(), sel.End()
		if lo > hi {
			lo, hi = hi, lo
		}
		var next [3]int
		if hi > lo {
			active := 1
			if !focused && !entry.pointerDragging && (!entry.dragSelectedVisualFreeze || entry.dragBlurred) {
				active = 2
			}
			next = [3]int{active, lo, hi}
		}
		if entry.dragSelSig.Peek() != next {
			entry.dragSelSig.Set(next)
		}
	}
	var ensureSemanticCuesFresh func()
	// Mobile native edit-menu commands & strict ModeLab single-tap shield (zero focus/caret on single tap,
	// while long-press Clicks>=2 still selects a word for native iOS Copy / Select All).
	st.OnInput = func(ev editor.InputEvent) bool {
		if ev.Kind == editor.InputPointerMove {
			if entry.eofPadPressActive && (math.Abs(float64(ev.X-entry.eofPadPressPt.X)) > 3 || math.Abs(float64(ev.Y-entry.eofPadPressPt.Y)) > 3) {
				entry.eofPadPressDragged = true
			}
			// FS-2026-005 §3.2: Detect active mouse drag selection and freeze visual block heights
			// so dragging 1->2->3 across scientific blocks / tables / embeds / math NEVER flickers!
			if entry.pointerDown && (math.Abs(float64(ev.X-entry.pointerDownPt.X)) > 2 || math.Abs(float64(ev.Y-entry.pointerDownPt.Y)) > 2) {
				entry.pointerDragging = true
				entry.dragSelectedVisualFreeze = true
				entry.dragBlurred = false
				updateDragOverlayFromSelection()
			}
			entry.lastPointerPt = ui.Point{X: ev.X, Y: ev.Y}
			entry.pointerInside = true
			ctrlNow := ev.Mods&(ui.Ctrl|ui.Cmd) != 0 || ui.Untrack(c.Modifiers)&(ui.Ctrl|ui.Cmd) != 0
			ctrlChanged := ctrlNow != entry.lastPointerCtrl
			entry.lastPointerCtrl = ctrlNow
			if !v.MobileCompact && ctrlNow && entry.semanticCuesStale && ensureSemanticCuesFresh != nil {
				ensureSemanticCuesFresh()
			}
			if !v.MobileCompact && ctrlNow && len(entry.semanticCues) > 0 {
				nextS, nextE := -1, -1
				var wikiHit *inlineSemanticCue
				if off, ok := st.OffsetAt(entry.lastPointerPt); ok {
					if cue, hit := hitTestInlineSemanticCue(entry.semanticCues, off); hit {
						nextS, nextE = cue.Start, cue.End
						if cue.Kind == inlineCueWikiLink {
							cp := cue
							wikiHit = &cp
						}
					}
				}
				if ctrlChanged || nextS != entry.lastHoverCueStart || nextE != entry.lastHoverCueEnd {
					entry.lastHoverCueStart = nextS
					entry.lastHoverCueEnd = nextE
					if entry.hoverCueSig != nil {
						entry.hoverCueSig.Set(entry.hoverCueSig.Peek() + 1)
					}
				}
				if ctrlChanged && v.wikiPreviewCtrl != nil {
					v.wikiPreviewCtrl.OnModifierChange(ctrlNow)
				}
				if wikiHit != nil {
					target, heading, _ := ParseWikiLinkTarget(wikiHit.PantryCode)
					if target == "" {
						target = wikiHit.PantryCode
					}
					anchor := ui.Rect{X: entry.lastPointerPt.X, Y: float32(st.LineTop(wikiHit.LineIdx) - st.ScrollY()), W: 48, H: float32(tok.TextProse) * 1.4}
					if rc, okR := st.Rect(wikiHit.VisualStart); okR {
						anchor = rc
					} else if rc, okR := st.Rect(wikiHit.Start); okR {
						anchor = rc
					}
					v.ensureWikiPreviewCtrl(c).OnLinkHover(target, heading, anchor, ctrlNow)
				} else if v.wikiPreviewCtrl != nil {
					v.wikiPreviewCtrl.OnLinkLeave()
				}
			} else if ctrlChanged {
				entry.lastHoverCueStart = -1
				entry.lastHoverCueEnd = -1
				if entry.hoverCueSig != nil {
					entry.hoverCueSig.Set(entry.hoverCueSig.Peek() + 1)
				}
				if v.wikiPreviewCtrl != nil {
					v.wikiPreviewCtrl.OnModifierChange(ctrlNow)
					if !ctrlNow {
						v.wikiPreviewCtrl.OnLinkLeave()
					}
				}
			}
			return false
		}
		if ev.Kind == editor.InputPointerUp {
			wasPointerDrag := entry.pointerDragging
			entry.pointerDown = false
			entry.pointerDragging = false
			if wasPointerDrag {
				// Expand underlying selection to encompass complete [OpenLineStart, CloseRawEnd)
				// byte spans of any crossed frozen visual blocks so Ctrl+C / Backspace stay atomic.
				sel := ui.Untrack(st.Selection)
				lo, hi := sel.Start(), sel.End()
				reversed := sel.Anchor > sel.Head
				if lo > hi {
					lo, hi = hi, lo
				}
				if hi > lo && len(entry.frozenBlockSpans) > 0 {
					expandedLo, expandedHi := lo, hi
					for _, sp := range entry.frozenBlockSpans {
						if expandedHi > sp[0] && expandedLo < sp[1] {
							if sp[0] < expandedLo {
								expandedLo = sp[0]
							}
							if sp[1] > expandedHi {
								expandedHi = sp[1]
							}
						}
					}
					if expandedLo != lo || expandedHi != hi {
						if reversed {
							st.Select(expandedHi, expandedLo)
						} else {
							st.Select(expandedLo, expandedHi)
						}
					}
					entry.dragSelectedVisualFreeze = true
					entry.dragBlurred = false
					updateDragOverlayFromSelection()
				} else {
					clearDragVisualFreeze()
				}
			}
			if entry.eofPadPressActive {
				wasDragged := entry.eofPadPressDragged
				entry.eofPadPressActive = false
				entry.eofPadPressDragged = false
				// Pure click in lower blank canvas (NOT a drag 1->2 selection): if the document ends
				// directly on a closing `</step>`, fenced block, or standalone embed with no trailing
				// newline, append one clean `\n` so the caret sits outside ready for prose typing.
				if !wasDragged && isTail && !readOnly && !ui.Untrack(st.Composing) {
					sel := ui.Untrack(st.Selection)
					if sel.Start() == sel.End() && sel.Start() == st.Buffer.Len() && st.Buffer.LineCount() > 0 {
						lastLn := strings.TrimSpace(strings.TrimRight(st.Buffer.Line(st.Buffer.LineCount()-1), "\r\n"))
						needsTrailNL := isStepCloseLineFast(lastLn) ||
							isClosingBacktickFence(lastLn, 3) ||
							(len(lastLn) >= 5 && lastLn[0] == '!' && lastLn[1] == '[')
						if needsTrailNL {
							end := st.Buffer.Len()
							st.Buffer.Edit(editor.Edit{Start: end, End: end, Text: "\n"})
							nextAll := st.Buffer.String()
							entry.syncedText = nextAll
							entry.lastVersion = ^uint64(0)
							entry.lastActiveLn = -1
							if onCommit != nil {
								entry.lastOwnedSource = onCommit(nextAll)
								entry.lastDocSrcForUndo = entry.lastOwnedSource
							}
							eof := st.Buffer.Len()
							st.Select(eof, eof)
						}
					}
				}
			}
			return false
		}
		if ev.Kind == editor.InputPointerDown && ev.Button == 0 {
			entry.pointerDown = true
			entry.pointerDragging = false
			entry.dragBlurred = false
			entry.pointerDownPt = ui.Point{X: ev.X, Y: ev.Y}
			clearDragVisualFreeze()
		}
		if ev.Kind == editor.InputPointerDown && ev.Button == 0 && ev.Clicks == 1 && ev.Mods == 0 && isTail && !readOnly && st.BottomPadding > 0 {
			textBottom := float32(st.LineTop(st.Buffer.LineCount()) - st.ScrollY())
			if ev.Y >= textBottom-2 {
				entry.eofPadPressActive = true
				entry.eofPadPressDragged = false
				entry.eofPadPressPt = ui.Point{X: ev.X, Y: ev.Y}
			}
		}
		if ev.Kind == editor.InputPointerDown && ev.Button == 0 && !v.MobileCompact && (ev.Mods&(ui.Ctrl|ui.Cmd) != 0 || ui.Untrack(c.Modifiers)&(ui.Ctrl|ui.Cmd) != 0) {
			if entry.semanticCuesStale && ensureSemanticCuesFresh != nil {
				ensureSemanticCuesFresh()
			}
		}
		if ev.Kind == editor.InputPointerDown && ev.Button == 0 && !v.MobileCompact && (ev.Mods&(ui.Ctrl|ui.Cmd) != 0 || ui.Untrack(c.Modifiers)&(ui.Ctrl|ui.Cmd) != 0) && len(entry.semanticCues) > 0 {
			if off, ok := st.OffsetAt(ui.Point{X: ev.X, Y: ev.Y}); ok {
				if cue, hit := hitTestInlineSemanticCue(entry.semanticCues, off); hit {
					entry.lastHoverCueStart = -1
					entry.lastHoverCueEnd = -1
					if entry.hoverCueSig != nil {
						entry.hoverCueSig.Set(entry.hoverCueSig.Peek() + 1)
					}
					openCueCard(cue)
					return true
				}
			}
		}
		if ev.Kind == editor.InputPointerDown && ev.Button == 0 && v.MobileCompact && readOnly {
			if entry.semanticCuesStale && ensureSemanticCuesFresh != nil {
				ensureSemanticCuesFresh()
			}
			if len(entry.semanticCues) > 0 {
				if off, ok := st.OffsetAt(ui.Point{X: ev.X, Y: ev.Y}); ok {
					if cue, hit := hitTestInlineSemanticCue(entry.semanticCues, off); hit {
						openCueCard(cue)
						return true
					}
				}
			}
		}
		// Never intercept key/text events while IME composition is active (prevents leaked Enter/Escape/Backspace from corrupting preedit).
		if ui.Untrack(st.Composing) && (ev.Kind == editor.InputKeyDown || ev.Kind == editor.InputText || ev.Kind == editor.InputCommand) {
			return false
		}
		// FS-2026-002: When an interactive GFM table cell holds editing focus, yield inner keys
		// (Tab/Shift+Tab/Enter/Arrows/Esc/Undo when dirty) so the outer editor never steals them.
		if ev.Kind == editor.InputKeyDown && entry.gfmHub != nil && entry.gfmHub.TakesInnerKey(ui.KeyEvent{Key: ev.Key, Mods: ev.Mods}, ui.Untrack(st.Composing)) {
			return false
		}
		if ev.Kind == editor.InputKeyDown && entry.dragSelectedVisualFreeze {
			// Preserve drag freeze on Ctrl+C / Cmd+C so copying keeps the visual selection clean;
			// clear on navigation or editing keys.
			if !(ev.Mods == ui.Cmd && ev.Key == ui.KeyC) {
				clearDragVisualFreeze()
			}
		}
		if ev.Kind == editor.InputKeyDown && ev.Mods == ui.Cmd && ev.Key == ui.KeyE && v.OnToggleMode != nil {
			v.OnToggleMode()
			return true
		}
		if ev.Kind == editor.InputKeyDown && ev.Mods == ui.Cmd && ev.Key == ui.KeyF && v.OnOpenFind != nil {
			v.OnOpenFind()
			return true
		}
		if !readOnly && ev.Kind == editor.InputKeyDown && ev.Mods == ui.Cmd && ev.Key == ui.KeyZ && v.OnDocUndo != nil {
			return runDocUndo(nil)
		}
		if !readOnly && ev.Kind == editor.InputKeyDown && ((ev.Mods == (ui.Cmd|ui.Shift) && ev.Key == ui.KeyZ) || (ev.Mods == ui.Cmd && ev.Key == ui.KeyY)) && v.OnDocRedo != nil {
			return runDocRedo(nil)
		}
		// Paste URL onto non-empty selection wraps `[selection](url)` (FS-2026-006 Item #9),
		// and multi-row TSV pasted into plain prose auto-converts into a GFM pipe table (FS-2026-002).
		if !readOnly && ev.Kind == editor.InputText && ev.Text != "" {
			if v.wikiPreviewCtrl != nil {
				v.wikiPreviewCtrl.OnEditorTyping()
			}
			if cleaned, stripped := stripInvisibleArtifacts(ev.Text); stripped {
				if cleaned != "" {
					st.Insert(cleaned)
				}
				return true
			}
			if rows, okTSV := ShouldAutoCreateTableFromTSV(ev.Text); okTSV {
				full := st.Buffer.String()
				sel := ui.Untrack(st.Selection)
				lo, hi := sel.Start(), sel.End()
				if lo > hi {
					lo, hi = hi, lo
				}
				curLn := strings.Count(full[:min(lo, len(full))], "\n")
				inCodeFenceNow := false
				for _, fsp := range scanInlineFencedBlocks(full, nil) {
					if curLn >= fsp.OpenLine && curLn <= fsp.CloseLine {
						inCodeFenceNow = true
						break
					}
				}
				if !inCodeFenceNow {
					mdTable := SerializeGFMTable(BuildGFMTableFromTSV(rows))
					ins := mdTable + "\n"
					if lo > 0 && full[lo-1] != '\n' {
						ins = "\n" + ins
					}
					st.Buffer.Edit(editor.Edit{Start: lo, End: hi, Text: ins})
					nextCur := lo + len(ins)
					st.Select(nextCur, nextCur)
					nextAll := st.Buffer.String()
					entry.syncedText = nextAll
					entry.lastVersion = ^uint64(0)
					entry.lastActiveLn = -1
					if onCommit != nil {
						entry.lastOwnedSource = onCommit(nextAll)
						entry.lastDocSrcForUndo = entry.lastOwnedSource
					}
					return true
				}
			}
			trimmedURL := strings.TrimSpace(ev.Text)
			if isSafeExternalURL(trimmedURL) && !strings.ContainsAny(trimmedURL, " \t\r\n") {
				sel := ui.Untrack(st.Selection)
				lo, hi := sel.Start(), sel.End()
				if lo > hi {
					lo, hi = hi, lo
				}
				if hi > lo {
					selTxt := st.Buffer.Slice(lo, hi)
					if selTxt != "" && !strings.ContainsAny(selTxt, "\r\n[]") {
						wrapped := "[" + selTxt + "](" + trimmedURL + ")"
						st.Buffer.Edit(editor.Edit{Start: lo, End: hi, Text: wrapped})
						st.Select(lo+len(wrapped), lo+len(wrapped))
						nextAll := st.Buffer.String()
						entry.syncedText = nextAll
						entry.lastVersion = ^uint64(0)
						entry.lastActiveLn = -1
						if onCommit != nil {
							entry.lastOwnedSource = onCommit(nextAll)
							entry.lastDocSrcForUndo = entry.lastOwnedSource
						}
						return true
					}
				}
			}
		}
		// Helper to commit an in-place Buffer.Edit from keyboard handlers cleanly.
		commitKeyEdit := func() {
			nextAll := st.Buffer.String()
			entry.syncedText = nextAll
			entry.lastVersion = ^uint64(0)
			entry.lastActiveLn = -1
			if onCommit != nil {
				entry.lastOwnedSource = onCommit(nextAll)
				entry.lastDocSrcForUndo = entry.lastOwnedSource
			}
		}
		// Ctrl+Enter inside a fenced code block jumps cleanly outside the closing fence (FS-2026-006 Item #12).
		if !readOnly && ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == ui.Cmd {
			full := st.Buffer.String()
			cur := min(max(0, ui.Untrack(st.Cursor)), len(full))
			curLn := strings.Count(full[:cur], "\n")
			for _, fsp := range scanInlineFencedBlocks(full, nil) {
				if curLn >= fsp.OpenLine && curLn <= fsp.CloseLine {
					if fsp.CloseRawEnd == fsp.CloseLineEnd {
						end := st.Buffer.Len()
						st.Buffer.Edit(editor.Edit{Start: end, End: end, Text: "\n"})
						commitKeyEdit()
						eof := st.Buffer.Len()
						st.Select(eof, eof)
					} else {
						st.Select(fsp.CloseRawEnd, fsp.CloseRawEnd)
					}
					return true
				}
			}
		}
		// Tab & Shift+Tab: inline dilution commit, list indent/dedent (task/bullet/ordered), and code-fence indent.
		if !readOnly && ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyTab && (ev.Mods == 0 || ev.Mods == ui.Shift) && !entry.slashPopupActive {
			full := st.Buffer.String()
			sel := ui.Untrack(st.Selection)
			cur := min(max(0, sel.Start()), len(full))
			if ev.Mods == 0 && sel.Start() == sel.End() {
				if nextAll, nextCur, _, matched := v.tryCommitInlineDilution(full, cur); matched {
					applySurgicalTextPatchToBuffer(st.Buffer, nextAll, PatchUndoLocal, "inline_dilution", "换算稀释体积")
					st.Select(nextCur, nextCur)
					entry.syncedText = nextAll
					entry.lastVersion = ^uint64(0)
					entry.lastActiveLn = -1
					if onCommit != nil {
						entry.lastOwnedSource = onCommit(nextAll)
						entry.lastDocSrcForUndo = entry.lastOwnedSource
					}
					v.invalidate()
					return true
				}
			}
			if sel.Start() == sel.End() {
				lnStart := strings.LastIndexByte(full[:cur], '\n') + 1
				lnEnd := len(full)
				if nl := strings.IndexByte(full[cur:], '\n'); nl >= 0 {
					lnEnd = cur + nl
				}
				lineText := full[lnStart:lnEnd]
				_, _, _, _, isTask := matchTaskLiveFast(lineText)
				_, _, _, isBul := matchBulletFast(lineText)
				_, _, _, _, isOrd := matchOrderedListFullFast(lineText)
				if isTask || isBul || isOrd {
					if ev.Mods == 0 {
						// Indent 1 level (2 spaces), max 4 levels
						indCols := 0
						for i := 0; i < len(lineText) && (lineText[i] == ' ' || lineText[i] == '\t'); i++ {
							if lineText[i] == '\t' {
								indCols += 2
							} else {
								indCols++
							}
						}
						if indCols < 8 {
							st.Buffer.Edit(editor.Edit{Start: lnStart, End: lnStart, Text: "  "})
							st.Select(cur+2, cur+2)
							commitKeyEdit()
						}
						return true
					}
					// Shift+Tab: dedent 1 level (remove 1 tab or up to 2 leading spaces)
					remove := 0
					if len(lineText) > 0 && lineText[0] == '\t' {
						remove = 1
					} else {
						for remove < 2 && remove < len(lineText) && lineText[remove] == ' ' {
							remove++
						}
					}
					if remove > 0 {
						st.Buffer.Edit(editor.Edit{Start: lnStart, End: lnStart + remove, Text: ""})
						nextCur := max(lnStart, cur-remove)
						st.Select(nextCur, nextCur)
						commitKeyEdit()
					}
					return true
				}
				// Inside a fenced code block: Tab inserts 2 spaces.
				if ev.Mods == 0 {
					curLn := strings.Count(full[:cur], "\n")
					for _, fsp := range scanInlineFencedBlocks(full, nil) {
						if curLn > fsp.OpenLine && curLn < fsp.CloseLine {
							st.Buffer.Edit(editor.Edit{Start: cur, End: cur, Text: "  "})
							st.Select(cur+2, cur+2)
							commitKeyEdit()
							return true
						}
					}
				}
			}
		}
		if !readOnly && ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyBackspace && ev.Mods == 0 {
			sel := ui.Untrack(st.Selection)
			if sel.Start() == sel.End() {
				curOff := sel.Start()
				full := st.Buffer.String()
				if containsStepTagCI(full) {
					for _, sp := range scanPairedStepLines(full) {
						if curOff == sp.CloseRawEnd && sp.CloseRawEnd > sp.CloseLineEnd {
							st.Select(sp.CloseLineEnd, sp.CloseLineEnd)
							return true
						}
						if curOff == sp.OpenRawEnd && sp.OpenRawEnd > sp.OpenLineEnd {
							st.Select(sp.OpenLineEnd, sp.OpenLineEnd)
							return true
						}
					}
				}
			}
		}
		// Native `<step>` exit via Down arrow (`↓`) on the last line inside `<step>...</step>`:
		// steps cleanly onto the line outside `</step>` (appending `\n` only if `</step>` is at EOF).
		if !readOnly && ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyDown && ev.Mods == 0 {
			sel := ui.Untrack(st.Selection)
			if sel.Start() == sel.End() {
				full := st.Buffer.String()
				if containsStepTagCI(full) {
					curOff := min(max(0, sel.Start()), len(full))
					curLn := strings.Count(full[:curOff], "\n")
					for _, sp := range scanPairedStepLines(full) {
						if curLn == sp.CloseLine-1 {
							if strings.TrimSpace(full[sp.CloseRawEnd:]) == "" {
								if sp.CloseRawEnd == sp.CloseLineEnd {
									end := st.Buffer.Len()
									st.Buffer.Edit(editor.Edit{Start: end, End: end, Text: "\n"})
									commitKeyEdit()
								}
								eof := st.Buffer.Len()
								st.Select(eof, eof)
								return true
							}
							st.Select(sp.CloseRawEnd, sp.CloseRawEnd)
							return true
						}
					}
				}
			}
		}
		// Native Markdown Enter behavior (Enter inside `<step>` NEVER hijacks step exit):
		// 1. Task list continuation / empty dedent or clear (`- [ ] `)
		// 2. Unordered list continuation / empty dedent or clear (`- ` / `* ` / `+ `)
		// 3. Ordered list auto-increment / empty dedent or clear (`1. ` -> `2. `)
		// 4. Blockquote continuation / empty peel one `>` level (`> ` / `>> `)
		// 5. Empty heading cleanup (`# ` .. `###### `)
		if !readOnly && ev.Kind == editor.InputKeyDown && ev.Key == ui.KeyEnter && ev.Mods == 0 {
			sel := ui.Untrack(st.Selection)
			if sel.Start() == sel.End() {
				full := st.Buffer.String()
				cur := min(max(0, sel.Start()), len(full))
				lnStart := strings.LastIndexByte(full[:cur], '\n') + 1
				lnEnd := len(full)
				if nl := strings.IndexByte(full[cur:], '\n'); nl >= 0 {
					lnEnd = cur + nl
				}
				lineText := full[lnStart:lnEnd]
				dedentOrClearEmptyList := func(indent string) {
					remove := 0
					if len(indent) > 0 && indent[len(indent)-1] == '\t' {
						remove = 1
					} else {
						for remove < 2 && remove < len(indent) && indent[len(indent)-1-remove] == ' ' {
							remove++
						}
					}
					if remove > 0 {
						// Dedent 1 level keeping list prefix on current line
						st.Buffer.Edit(editor.Edit{Start: lnStart, End: lnStart + remove, Text: ""})
						nextCur := max(lnStart, lnEnd-remove)
						st.Select(nextCur, nextCur)
					} else {
						st.Buffer.Edit(editor.Edit{Start: lnStart, End: lnEnd, Text: ""})
						st.Select(lnStart, lnStart)
					}
					commitKeyEdit()
				}
				if indEnd, _, boxEnd, _, okTask := matchTaskLiveFast(lineText); okTask && cur >= lnStart+boxEnd {
					if strings.TrimSpace(lineText[boxEnd:]) == "" {
						dedentOrClearEmptyList(lineText[:indEnd])
					} else {
						bullet := lineText[indEnd]
						ins := "\n" + lineText[:indEnd] + string(bullet) + " [ ] "
						st.Buffer.Edit(editor.Edit{Start: cur, End: cur, Text: ins})
						st.Select(cur+len(ins), cur+len(ins))
						commitKeyEdit()
					}
					return true
				}
				if indEnd, markerPos, bPrefixEnd, okBul := matchBulletFast(lineText); okBul && cur >= lnStart+bPrefixEnd {
					if strings.TrimSpace(lineText[bPrefixEnd:]) == "" {
						dedentOrClearEmptyList(lineText[:indEnd])
					} else {
						bullet := lineText[markerPos]
						ins := "\n" + lineText[:indEnd] + string(bullet) + " "
						st.Buffer.Edit(editor.Edit{Start: cur, End: cur, Text: ins})
						st.Select(cur+len(ins), cur+len(ins))
						commitKeyEdit()
					}
					return true
				}
				if indEnd, numS, numE, ordEnd, okOrd := matchOrderedListFullFast(lineText); okOrd && cur >= lnStart+ordEnd {
					if strings.TrimSpace(lineText[ordEnd:]) == "" {
						dedentOrClearEmptyList(lineText[:indEnd])
					} else {
						numVal, _ := strconv.Atoi(lineText[numS:numE])
						ins := fmt.Sprintf("\n%s%d. ", lineText[:indEnd], numVal+1)
						st.Buffer.Edit(editor.Edit{Start: cur, End: cur, Text: ins})
						st.Select(cur+len(ins), cur+len(ins))
						commitKeyEdit()
					}
					return true
				}
				if bqDepth, bqEnd, okBQ := matchNestedBlockquoteFast(lineText); okBQ && cur >= lnStart+bqEnd && !strings.Contains(lineText, "[!") {
					if strings.TrimSpace(lineText[bqEnd:]) == "" {
						if bqDepth > 1 {
							newPrefix := strings.Repeat("> ", bqDepth-1)
							st.Buffer.Edit(editor.Edit{Start: lnStart, End: lnEnd, Text: newPrefix})
							st.Select(lnStart+len(newPrefix), lnStart+len(newPrefix))
						} else {
							st.Buffer.Edit(editor.Edit{Start: lnStart, End: lnEnd, Text: ""})
							st.Select(lnStart, lnStart)
						}
						commitKeyEdit()
					} else {
						ins := "\n" + strings.Repeat("> ", bqDepth)
						st.Buffer.Edit(editor.Edit{Start: cur, End: cur, Text: ins})
						st.Select(cur+len(ins), cur+len(ins))
						commitKeyEdit()
					}
					return true
				}
				if _, emptyHdr := isEmptyHeadingLine(lineText); emptyHdr {
					st.Buffer.Edit(editor.Edit{Start: lnStart, End: lnEnd, Text: ""})
					st.Select(lnStart, lnStart)
					commitKeyEdit()
					return true
				}
			}
		}
		if !readOnly && ((ev.Kind == editor.InputText && strings.Contains(ev.Text, "/")) || (ev.Kind == editor.InputKeyDown && ev.Mods == 0 && (ev.Key == ui.KeySlash || ev.Text == "/"))) {
			entry.dismissedSlashVer = 0
			entry.slashPopupActive = true
			entry.mentionPopupActive = false
			c.Post(func() {
				if entry.state == nil || ui.Untrack(entry.state.Composing) {
					return
				}
				bufNow := entry.state.Buffer.String()
				curNow := ui.Untrack(entry.state.Cursor)
				if slashStart, q, ok := ShouldTriggerSlashAt(bufNow, curNow); ok && len(v.effectiveSlashItems()) > 0 {
					if v.MobileCompact {
						entry.state.ShowCompletions(-1, nil)
						v.openMobilePickerAt(key, "slash", slashStart, curNow, false, q)
						return
					}
					entry.state.ShowCompletions(slashStart, v.buildSlashCompletions())
					entry.lastCompletionVer = entry.state.Buffer.Version()
				}
			})
		}
		if !readOnly && ((ev.Kind == editor.InputText && strings.Contains(ev.Text, "@")) || (ev.Kind == editor.InputKeyDown && ev.Text == "@")) {
			entry.dismissedSlashVer = 0
			entry.slashPopupActive = false
			entry.mentionPopupActive = true
			c.Post(func() {
				if entry.state == nil || ui.Untrack(entry.state.Composing) {
					return
				}
				bufNow := entry.state.Buffer.String()
				curNow := ui.Untrack(entry.state.Cursor)
				if atStart, wrapped, ok := findRelationAtTrigger(bufNow, curNow); ok {
					items := v.buildRelationTargetCompletions(wrapped)
					if len(items) > 0 {
						if v.MobileCompact {
							entry.state.ShowCompletions(-1, nil)
							v.openMobilePickerAt(key, "mention", atStart, curNow, wrapped, bufNow[atStart+1:curNow])
							return
						}
						entry.state.ShowCompletions(atStart, items)
						entry.lastCompletionVer = entry.state.Buffer.Version()
					}
				}
			})
		}
		if ev.Kind == editor.InputPointerDown {
			if readOnly {
				v.lastFocusedLiveKey = ""
			} else if !v.MobileCompact || ui.Untrack(st.Focused) {
				v.lastFocusedLiveKey = key
				entry.wasFocused = true
			}
		}
		if readOnly && v.MobileCompact && ev.Kind == editor.InputPointerDown && ev.Clicks == 1 {
			return true
		}
		if !readOnly && ev.Kind == editor.InputCommand {
			switch ev.Text {
			case "undo":
				if v.OnDocUndo != nil {
					return runDocUndo(nil)
				}
			case "redo":
				if v.OnDocRedo != nil {
					return runDocRedo(nil)
				}
			case "formatBold":
				v.lastFocusedLiveKey = key
				v.applyMarkdownInlineWrap("**", "**")
				return true
			case "formatItalic":
				v.lastFocusedLiveKey = key
				v.applyMarkdownInlineWrap("*", "*")
				return true
			case "formatCode":
				v.lastFocusedLiveKey = key
				v.applyMarkdownInlineWrap("`", "`")
				return true
			case "formatFootnote":
				v.lastFocusedLiveKey = key
				v.InsertFootnoteAtActiveCursor()
				return true
			}
		}
		return false
	}
	edTheme := liveEditorTheme(t, tok)
	if readOnly {
		// In strict read-only ModeLab/Read views, hide the edit caret completely.
		edTheme.Cursor = style.Transparent
	}
	st.Theme = edTheme
	fontFamily := "sans-serif"
	if t != nil && t.Font != "" {
		fontFamily = t.Font
	}
	st.Font = editor.Font{Family: fontFamily, Size: float32(tok.TextProse)}
	st.LineHeight = 1.65

	// Obsidian-aligned single modifier key: Ctrl (Cmd on macOS) for inline semantic whisper/card.
	// Alt+Hover realtime polling is retired; Alt+Enter explicit keyboard command remains intact.
	closeOtherHovers := func() {
		for otherKey, otherEnt := range v.liveEditors {
			if otherKey != key && otherEnt != nil && otherEnt.state != nil {
				otherEnt.state.Run(editor.Cancel)
			}
		}
	}
	lineBoundsForOffset := func(bufStr string, off int) (lineIdx, lnStart, lnEnd int) {
		off = min(max(0, off), len(bufStr))
		lnStart = strings.LastIndexByte(bufStr[:off], '\n') + 1
		lnEnd = len(bufStr)
		if nl := strings.IndexByte(bufStr[off:], '\n'); nl >= 0 {
			lnEnd = off + nl
		}
		lineIdx = strings.Count(bufStr[:lnStart], "\n")
		return lineIdx, lnStart, lnEnd
	}
	// UI-21: Per-document line suggestion cache — guarantees AnalyzeLabSentenceWithContext
	// (including SciGraph + ONNX inference) runs AT MOST ONCE per unique line while Alt is held
	// or while the cursor rests on a line (eliminates 60-FPS hover/spark freeze!).
	lookupLineSuggestionsCached := func(lineText string, globalOff int, dec *JevRouteDecision) []*NLSuggestion {
		if v.Doc == nil {
			return nil
		}
		if v.nlLineCache == nil || v.nlLineCacheDoc != curDocSrc {
			v.nlLineCache = make(map[string][]*NLSuggestion, 32)
			v.nlLineCacheDoc = curDocSrc
		}
		jevTag := "0"
		if dec != nil {
			jevTag = dec.Kind + ":" + dec.Mode
		}
		cKey := fmt.Sprintf("%d|%s|%s", globalOff, jevTag, lineText)
		if cached, ok := v.nlLineCache[cKey]; ok {
			return cached
		}
		sugs := AnalyzeLabSentenceWithContext(v.Doc, lineText, globalOff, dec)
		if len(v.nlLineCache) > 256 {
			v.nlLineCache = make(map[string][]*NLSuggestion, 32)
		}
		v.nlLineCache[cKey] = sugs
		return sugs
	}
	activateNLHoverForLine := func(bufStr string, off int, byShortcut bool) bool {
		if readOnly || v.Doc == nil {
			return false
		}
		lineIdx, lnStart, lnEnd := lineBoundsForOffset(bufStr, off)
		lineText := bufStr[lnStart:lnEnd]
		dec, _ := QueryJevDecisionAsync(lineText, func() {
			if v.OnAsyncInvalidate != nil {
				v.OnAsyncInvalidate()
			}
		})
		jevReady := dec != nil
		// Fast-path: if the exact same line is already active and Jev state didn't just arrive,
		// keep the existing nlHoverState untouched (zero churn, zero Cancel() flicker, zero invalidate storm).
		if v.nlHover != nil &&
			v.nlHover.editorKey == key &&
			v.nlHover.lineIdx == lineIdx &&
			v.nlHover.lineText == lineText &&
			v.nlHover.sug != nil &&
			v.nlHover.jevReady == jevReady {
			v.nlHover.hideAt = time.Time{}
			if byShortcut {
				v.nlHover.byShortcut = true
			}
			return true
		}
		if !byShortcut &&
			v.nlMissKey == key &&
			v.nlMissLine == lineIdx &&
			v.nlMissText == lineText &&
			v.nlMissJevReady == jevReady {
			return false
		}
		sugs := lookupLineSuggestionsCached(lineText, entry.docOffset+lnStart, dec)
		if len(sugs) == 0 {
			v.nlMissKey = key
			v.nlMissLine = lineIdx
			v.nlMissText = lineText
			v.nlMissJevReady = jevReady
			if v.nlHover != nil && v.nlHover.editorKey == key && !byShortcut {
				v.nlHover = nil
			}
			return false
		}
		v.nlMissKey = ""
		closeOtherHovers()
		st.Run(editor.Cancel) // keep editor's built-in above-line hover closed so only our below-line prism card shows
		openedAt := c.Now()
		activeIdx := 0
		if v.nlHover != nil && v.nlHover.editorKey == key && v.nlHover.lineIdx == lineIdx && v.nlHover.lineText == lineText {
			openedAt = v.nlHover.openedAt // preserve continuous left-to-right sweep animation phase
			if v.nlHover.activeIdx >= 0 && v.nlHover.activeIdx < len(sugs) {
				activeIdx = v.nlHover.activeIdx
			}
		}
		v.nlHover = &nlHoverState{
			editorKey:   key,
			lineIdx:     lineIdx,
			lineStart:   lnStart,
			lineEnd:     lnEnd,
			globalStart: entry.docOffset + lnStart,
			globalEnd:   entry.docOffset + lnEnd,
			lineText:    lineText,
			sug:         sugs[activeIdx],
			sugs:        sugs,
			activeIdx:   activeIdx,
			openedAt:    openedAt,
			byShortcut:  byShortcut,
			overCard:    v.nlHover != nil && v.nlHover.overCard,
			jevReady:    jevReady,
		}
		v.invalidate()
		return true
	}

	st.OnHover = func(req editor.HoverRequest) {
		if v.Doc == nil {
			return
		}
		rels := ResolveRelations(v.Doc)
		globalOff := entry.docOffset + req.Offset
		if rr, ok := RelationAtOffset(rels, globalOff); ok {
			closeOtherHovers()
			v.nlHover = nil
			localStart := max(0, rr.SpanStart-entry.docOffset)
			localEnd := min(len(st.Buffer.String()), rr.SpanEnd-entry.docOffset)
			st.ShowHover(localStart, localEnd, "", func() {
				v.renderRelationHoverContent(tok, rr)
			})
			return
		}
		// Markdown footnote hover preview when hovering raw `[^id]` on an active line
		if fnDoc := v.parsedFootnotes(); fnDoc != nil && len(fnDoc.Entries) > 0 {
			bufText := st.Buffer.String()
			for _, m := range reMDFootnoteRef.FindAllStringSubmatchIndex(bufText, -1) {
				if req.Offset >= m[0] && req.Offset <= m[1] {
					if m[1] < len(bufText) && bufText[m[1]] == ':' {
						continue
					}
					fid := strings.TrimSpace(bufText[m[2]:m[3]])
					if fn := fnDoc.ByID[fid]; fn != nil {
						closeOtherHovers()
						v.pillHoveredFNID = fid
						fnCopy := *fn
						st.ShowHover(m[0], m[1], "", func() {
							ui.Column().Style(style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.MaxWidth(float32(tok.Spacing48)*6), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Textf("批注 %d", fnCopy.Number).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
								ui.Text(firstNonEmpty(strings.TrimSpace(fnCopy.Body), "暂无批注内容")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
							})
						})
						return
					}
				}
			}
		}
	}

	// Deterministic visual-test / demo trigger for Alt+Enter preview dropdown on a matching sentence
	if !readOnly && v.AltHoverPreviewQuery != "" {
		if idx := strings.Index(curBuf, v.AltHoverPreviewQuery); idx >= 0 {
			activateNLHoverForLine(curBuf, idx, true)
		} else if v.nlHover != nil && v.nlHover.editorKey == key && v.nlHover.byShortcut {
			v.nlHover = nil
		}
	}

	buildSlashItems := func() []editor.Completion {
		return v.buildSlashCompletions()
	}

	buildWikiItems := func() []editor.Completion {
		items := make([]editor.Completion, 0, len(v.VaultCompletionTargets))
		for _, tgt := range v.VaultCompletionTargets {
			items = append(items, editor.Completion{
				Label:  tgt,
				Detail: "实验库文件",
				Kind:   editor.CompletionModule,
				Insert: "[[" + tgt + "]]",
			})
		}
		return items
	}

	triggerPopupAtCursor := func(full string, off int) bool {
		if readOnly {
			return false
		}
		off = min(max(0, off), len(full))
		if slashStart, q, isSlash := ShouldTriggerSlashAt(full, off); isSlash && len(v.effectiveSlashItems()) > 0 {
			entry.slashPopupActive = true
			entry.mentionPopupActive = false
			if v.MobileCompact {
				st.ShowCompletions(-1, nil)
				v.openMobilePickerAt(key, "slash", slashStart, off, false, q)
				return true
			}
			st.ShowCompletions(slashStart, buildSlashItems())
			return true
		}
		entry.slashPopupActive = false
		if atStart, wrapped, ok := findRelationAtTrigger(full, off); ok {
			items := v.buildRelationTargetCompletions(wrapped)
			if len(items) > 0 {
				entry.mentionPopupActive = true
				if v.MobileCompact {
					st.ShowCompletions(-1, nil)
					v.openMobilePickerAt(key, "mention", atStart, off, wrapped, full[atStart+1:off])
					return true
				}
				st.ShowCompletions(atStart, items)
				return true
			}
		}
		entry.mentionPopupActive = false
		if wikiStart, ok := findWikiTrigger(full, off); ok && len(v.VaultCompletionTargets) > 0 {
			st.ShowCompletions(wikiStart, buildWikiItems())
			return true
		}
		return false
	}

	// Unified Completions: `/` Slash commands, `{@` scientific target refs, `[[` Vault links
	st.OnCompletion = func(req editor.CompletionRequest) {
		if readOnly || ui.Untrack(st.Composing) {
			return
		}
		triggerPopupAtCursor(st.Buffer.String(), req.Offset)
	}

	// TopInspo / Notion-inspired crisp command palette dropdown
	st.RenderCompletions = func(panel ui.Element, m *editor.CompletionMenu) {
		v.renderStyledCompletionMenu(panel, m)
	}

	// Compute effective focus BEFORE completion checks using untracked reads so parent
	// ui.Dynamic scopes never subscribe to cursor moves or IME composition ticks.
	activeLine := ui.Untrack(st.CursorPos).Line
	focused := ui.Untrack(st.Focused) || rebuiltFocused
	if focused && !readOnly && v.pendingFocusLiveKey == "" {
		v.lastFocusedLiveKey = key
	}

	// Detect live edits and handle Slash command sentinel execution (never during IME composition).
	if !isComposing && !entry.hasPendingExternal && curBuf != entry.syncedText {
		prevSynced := entry.syncedText
		if nextClean, slashCmd, slashPos, matched := extractSlashSentinel(curBuf, v.effectiveSlashItems()); matched {
			entry.toolbarSlashActive = false
			entry.toolbarSlashStart = -1
			entry.toolbarSlashLen = 0
			entry.slashPopupActive = false
			entry.wasFocused = false
			if v.lastFocusedLiveKey == key {
				v.lastFocusedLiveKey = ""
			}
			applySurgicalTextPatchToBuffer(st.Buffer, nextClean, PatchUndoLocal, "slash_sentinel", "插入命令")
			entry.syncedText = nextClean
			entry.lastVersion = ^uint64(0)
			entry.lastActiveLn = -1
			if onCommit != nil {
				entry.lastOwnedSource = onCommit(nextClean)
				entry.lastDocSrcForUndo = entry.lastOwnedSource
			}
			if v.OnExecuteSlash != nil {
				insertAt := entry.docOffset + min(slashPos, len(nextClean))
				v.OnExecuteSlash(slashCmd, stepID, insertAt)
			} else if v.Doc != nil && v.OnChange != nil && slashCmd.CommandID == "step.create" {
				insertAt := entry.docOffset + min(slashPos, len(nextClean))
				prevDoc := v.Doc
				if nextSrc, _, err := InsertNewHeadingStepInSource(v.Doc.Source, insertAt, ""); err == nil {
					v.RequestFocusNewStepBody(prevDoc, nextSrc, insertAt)
					v.OnChange(nextSrc)
				}
			}
			return
		}
		if cleaned, stripped := stripInvisibleArtifacts(curBuf); stripped {
			curOff := min(max(0, ui.Untrack(st.Cursor)), len(curBuf))
			adjPrefix, _ := stripInvisibleArtifacts(curBuf[:curOff])
			adjCur := len(adjPrefix)
			st.Buffer.Edit(editor.Edit{Start: 0, End: st.Buffer.Len(), Text: cleaned})
			st.Select(adjCur, adjCur)
			curBuf = cleaned
			entry.lastVersion = ^uint64(0)
		}
		entry.syncedText = curBuf
		entry.docUndoPreferred = false
		if onCommit != nil {
			entry.lastOwnedSource = onCommit(curBuf)
			entry.lastDocSrcForUndo = entry.lastOwnedSource
		}
		// Immediately pop completions when user types `/`, `{@`, or `[[`
		// (MyGo's built-in afterTyping only auto-requests on word chars and `.:>`).
		verNow := st.Buffer.Version()
		if !readOnly && focused && verNow != entry.lastCompletionVer && verNow != entry.dismissedSlashVer {
			sel := ui.Untrack(st.Selection)
			if sel.Start() == sel.End() {
				curOff := ui.Untrack(st.Cursor)
				_, _, isSlashNow := ShouldTriggerSlashAt(curBuf, curOff)
				if len(curBuf) >= len(prevSynced) || isSlashNow {
					if triggerPopupAtCursor(curBuf, curOff) {
						entry.lastCompletionVer = verNow
					}
				}
			}
		}
	} else if !isComposing && !readOnly && focused && entry.slashPopupActive && st.Buffer.Version() != entry.dismissedSlashVer {
		sel := ui.Untrack(st.Selection)
		if sel.Start() == sel.End() {
			curOff := ui.Untrack(st.Cursor)
			if slashStart, q, isSlash := ShouldTriggerSlashAt(curBuf, curOff); isSlash && len(v.effectiveSlashItems()) > 0 {
				if v.MobileCompact {
					st.ShowCompletions(-1, nil)
					v.openMobilePickerAt(key, "slash", slashStart, curOff, false, q)
				} else {
					st.ShowCompletions(slashStart, buildSlashItems())
				}
				entry.lastCompletionVer = st.Buffer.Version()
			} else {
				entry.slashPopupActive = false
			}
		}
	} else if !isComposing && !readOnly && focused && entry.mentionPopupActive && st.Buffer.Version() != entry.dismissedSlashVer {
		sel := ui.Untrack(st.Selection)
		if sel.Start() == sel.End() {
			curOff := ui.Untrack(st.Cursor)
			if atStart, wrapped, ok := findRelationAtTrigger(curBuf, curOff); ok {
				if items := v.buildRelationTargetCompletions(wrapped); len(items) > 0 {
					if v.MobileCompact {
						st.ShowCompletions(-1, nil)
						v.openMobilePickerAt(key, "mention", atStart, curOff, wrapped, curBuf[atStart+1:curOff])
					} else {
						st.ShowCompletions(atStart, items)
					}
					entry.lastCompletionVer = st.Buffer.Version()
				} else {
					entry.mentionPopupActive = false
				}
			} else {
				entry.mentionPopupActive = false
			}
		}
	}

	if !rebuiltFocused && entry.wasFocused && !focused && onBlur != nil {
		onBlur(curBuf)
	}
	entry.wasFocused = focused

	// Reuse per-frame cached Pantry/Footnote/Relation/StepTree metadata computed ONCE per View.Render.
	v.ensureLiveFrameCache()
	pantrySnaps := v.framePantrySnaps
	pantryByKey := v.framePantryByKey
	docFN := v.frameDocFN
	frameCtx := &liveFrameDecorCtx{
		stepTree:          v.frameStepTree,
		resolvedBySpan:    v.frameResolvedBySpan,
		usedAnchors:       v.frameUsedAnchors,
		pairedCloseStarts: v.framePairedCloseStarts,
	}

	dark := t != nil && t.Dark
	ver := st.Buffer.Version()
	isLabLike := v.LabMode || v.Mode == ModeProtocol || v.Mode == ModeRun || v.docZoomTab == 1

	ensureSemanticCuesFresh = func() {
		if !entry.semanticCuesStale {
			return
		}
		bufText := entry.syncedText
		curLineCount := st.Buffer.LineCount()
		actLn := ui.Untrack(st.CursorPos).Line
		isFoc := ui.Untrack(st.Focused)
		if curLineCount <= 120 {
			entry.semanticCues = collectInlineSemanticCues(
				bufText, actLn, isFoc && !readOnly,
				pantrySnaps, pantryByKey, v.lookupReagentCapsule,
				func(ruleID string) bool { return v.isFatalAlertDismissed(key, ruleID) },
				entry.docOffset,
			)
			if linkCues := collectLinkAndCageSemanticCues(bufText, actLn, isFoc && !readOnly); len(linkCues) > 0 {
				entry.semanticCues = append(entry.semanticCues, linkCues...)
			}
		} else {
			vis := ui.Untrack(func() [2]int {
				f, l := st.VisibleLines()
				return [2]int{f, l}
			})
			winF, winL := max(0, actLn-30), min(curLineCount-1, actLn+60)
			if vis[1] > 0 {
				winF = max(0, vis[0]-25)
				winL = min(curLineCount-1, vis[1]+50)
			}
			winSlice, winStartLn, winStartByte := extractLineWindowSlice(bufText, winF, winL)
			cues := collectInlineSemanticCues(
				winSlice, actLn-winStartLn, isFoc && !readOnly,
				pantrySnaps, pantryByKey, v.lookupReagentCapsule,
				func(ruleID string) bool { return v.isFatalAlertDismissed(key, ruleID) },
				entry.docOffset+winStartByte,
			)
			if linkCues := collectLinkAndCageSemanticCues(winSlice, actLn-winStartLn, isFoc && !readOnly); len(linkCues) > 0 {
				cues = append(cues, linkCues...)
			}
			for i := range cues {
				cues[i].LineIdx += winStartLn
				cues[i].Start += winStartByte
				cues[i].End += winStartByte
				if cues[i].VisualStart >= 0 {
					cues[i].VisualStart += winStartByte
				}
				if cues[i].VisualEnd >= 0 {
					cues[i].VisualEnd += winStartByte
				}
			}
			entry.semanticCues = cues
		}
		entry.semanticCuesStale = false
	}

	hashLiveThemeSig := func(isDark bool, tk theme.Tokens) uint64 {
		var h uint64 = 14695981039346656037
		mix := func(v uint64) {
			h ^= v
			h *= 1099511628211
		}
		if isDark {
			mix(1)
		} else {
			mix(0)
		}
		mixCol := func(c style.Color) {
			mix(uint64(c.R) | uint64(c.G)<<8 | uint64(c.B)<<16 | uint64(c.A)<<24)
		}
		mixCol(tk.Canvas)
		mixCol(tk.Text)
		mixCol(tk.TextMuted)
		mixCol(tk.Accent)
		mixCol(tk.AccentSoftBg)
		mixCol(tk.Surface)
		mixCol(tk.Border)
		return h
	}
	curThemeSig := hashLiveThemeSig(dark, tok)

	var refreshDecorations func(bufText string, actLn, selStart, selEnd int, isFoc bool, force bool) bool
	refreshDecorations = func(bufText string, actLn, selStart, selEnd int, isFoc bool, force bool) bool {
		bufVer := st.Buffer.Version()
		curLineCount := st.Buffer.LineCount()
		visBand := 0
		var visFirstNow, visLastNow int
		if curLineCount > 250 {
			vis := ui.Untrack(func() [2]int {
				f, l := st.VisibleLines()
				return [2]int{f, l}
			})
			visFirstNow, visLastNow = vis[0], vis[1]
			if visLastNow <= 0 {
				visFirstNow = max(0, actLn-40)
				visLastNow = min(curLineCount-1, actLn+80)
			}
			visBand = visFirstNow / 40
		}
		// Ultra-fast O(1) active-line typing skip: when editing plain text on the same
		// focused, non-selected line without crossing any block/prefix decoration boundary,
		// MyGo's native Rope edit tracker ALREADY shifted every LineStyle, Replacement,
		// Block, Diagnostic, and Inlay to its exact new byte offset — skip full re-scan
		// and avoid calling SetReplacements (which drops/rebuilds elemBox children).
		if !force &&
			entry.lastDecorApplied &&
			bufVer != entry.lastVersion &&
			curLineCount == entry.cachedLineCount &&
			actLn == entry.lastActiveLn &&
			actLn >= 0 && actLn < curLineCount &&
			selStart == selEnd &&
			entry.lastSelStart == entry.lastSelEnd &&
			isFoc && entry.lastFocused &&
			dark == entry.lastDark &&
			curThemeSig == entry.lastThemeSig &&
			readOnly == entry.lastReadOnly &&
			v.frameEnvHash == entry.lastFrameEnvHash &&
			v.frameStepMetaHash == entry.lastStepMetaHash &&
			entry.docOffset == entry.lastDocOffset &&
			v.calloutFoldGen == entry.lastCalloutFoldGen &&
			v.stepCollapseGen == entry.lastStepCollapseGen &&
			isLabLike == entry.lastLabMode {
			curLine := strings.TrimRight(st.Buffer.Line(actLn), "\r\n")
			caretCol := ui.Untrack(st.CursorPos).Col
			if sig, canSkip := activeLineDecorFingerprint(curLine, caretCol); canSkip && entry.cachedActiveCanSkip && sig == entry.cachedActiveLineSig {
				newBufLen := st.Buffer.Len()
				if delta := newBufLen - entry.cachedBufLen; delta != 0 {
					oldLineEnd := st.Buffer.Offset(editor.Pos{Line: actLn, Col: 0}) + len(curLine) - delta
					shiftReplsAfter(entry.baseRepls, oldLineEnd+1, delta)
					entry.cachedBufLen = newBufLen
				}
				entry.lastVersion = bufVer
				entry.lastSelStart = selStart
				entry.lastSelEnd = selEnd
				entry.semanticCuesStale = true
				if actLn < len(entry.plainCursorLines) {
					entry.plainCursorLines[actLn] = isPlainCursorLineFast(curLine)
				}
				return false
			}
		}
		// Ultra-fast O(1) plain-line cursor-move skip: when moving caret between two
		// pure prose lines (neither has live-preview syntax to fold or unfold) in the
		// same scroll band, ZERO decorations change anywhere in the document (~30ns).
		if !force &&
			entry.lastDecorApplied &&
			bufVer == entry.lastVersion &&
			actLn != entry.lastActiveLn &&
			visBand == entry.lastVisBand &&
			selStart == selEnd &&
			entry.lastSelStart == entry.lastSelEnd &&
			isFoc && entry.lastFocused &&
			dark == entry.lastDark &&
			curThemeSig == entry.lastThemeSig &&
			readOnly == entry.lastReadOnly &&
			v.frameEnvHash == entry.lastFrameEnvHash &&
			v.frameStepMetaHash == entry.lastStepMetaHash &&
			entry.docOffset == entry.lastDocOffset &&
			v.calloutFoldGen == entry.lastCalloutFoldGen &&
			v.stepCollapseGen == entry.lastStepCollapseGen &&
			isLabLike == entry.lastLabMode &&
			entry.lastActiveLn >= 0 && entry.lastActiveLn < len(entry.plainCursorLines) &&
			actLn >= 0 && actLn < len(entry.plainCursorLines) &&
			entry.plainCursorLines[entry.lastActiveLn] && entry.plainCursorLines[actLn] {
			curLine := strings.TrimRight(st.Buffer.Line(actLn), "\r\n")
			caretCol := ui.Untrack(st.CursorPos).Col
			entry.cachedActiveLineSig, entry.cachedActiveCanSkip = activeLineDecorFingerprint(curLine, caretCol)
			entry.lastActiveLn = actLn
			entry.lastSelStart = selStart
			entry.lastSelEnd = selEnd
			return false
		}
		// O(1) incremental 1-line / 2-line rich-line patcher for large documents:
		// Re-decorates ONLY the 1-2 touched lines (e.g. moving caret onto/across `**bold**` or
		// typing inline Markdown on line 2,500 of a 5,000-line doc) in ~2 µs instead of re-scanning all lines.
		if !force &&
			curLineCount > 40 &&
			entry.lastDecorApplied &&
			curLineCount == entry.cachedLineCount &&
			actLn >= 0 && actLn < curLineCount &&
			entry.lastActiveLn >= 0 && entry.lastActiveLn < curLineCount &&
			selStart == selEnd &&
			entry.lastSelStart == entry.lastSelEnd &&
			isFoc && entry.lastFocused &&
			visBand == entry.lastVisBand &&
			dark == entry.lastDark &&
			curThemeSig == entry.lastThemeSig &&
			readOnly == entry.lastReadOnly &&
			v.frameEnvHash == entry.lastFrameEnvHash &&
			v.frameStepMetaHash == entry.lastStepMetaHash &&
			entry.docOffset == entry.lastDocOffset &&
			v.calloutFoldGen == entry.lastCalloutFoldGen &&
			v.stepCollapseGen == entry.lastStepCollapseGen &&
			isLabLike == entry.lastLabMode &&
			(bufVer != entry.lastVersion || actLn != entry.lastActiveLn || selStart != entry.lastSelStart) &&
			!entry.structuralLines[actLn] &&
			!entry.structuralLines[entry.lastActiveLn] &&
			(bufVer == entry.lastVersion || actLn == entry.lastActiveLn) {
			curLine := strings.TrimRight(st.Buffer.Line(actLn), "\r\n")
			prevLineOK := actLn == entry.lastActiveLn
			var prevLine string
			if !prevLineOK {
				prevLine = strings.TrimRight(st.Buffer.Line(entry.lastActiveLn), "\r\n")
				prevLineOK = isLineIncrementalEligible(prevLine)
			}
			if prevLineOK && isLineIncrementalEligible(curLine) {
				onToggleCheckInc := func(start, end int, checked bool) {
					raw := st.Buffer.String()
					if start < 0 || end > len(raw) || start >= end {
						return
					}
					seg := raw[start:end]
					nextSeg := seg
					if checked {
						nextSeg = strings.Replace(seg, "[ ]", "[x]", 1)
					} else {
						nextSeg = strings.Replace(strings.Replace(seg, "[x]", "[ ]", 1), "[X]", "[ ]", 1)
					}
					if nextSeg == seg {
						return
					}
					nextAll := raw[:start] + nextSeg + raw[end:]
					st.Buffer.Edit(editor.Edit{Start: start, End: end, Text: nextSeg})
					entry.syncedText = nextAll
					entry.lastVersion = ^uint64(0)
					entry.lastActiveLn = -1
					if onCommit != nil {
						entry.lastOwnedSource = onCommit(nextAll)
						entry.lastDocSrcForUndo = entry.lastOwnedSource
					}
					curSel := ui.Untrack(st.Selection)
					refreshDecorations(nextAll, ui.Untrack(st.CursorPos).Line, curSel.Start(), curSel.End(), ui.Untrack(st.Focused) && !readOnly, true)
				}
				onClickTargetInc := func(objID, sub string) {
					v.focusRelationTarget(objID, sub)
				}
				styles := entry.baseStyles
				repls := entry.baseRepls
				if actLn != entry.lastActiveLn {
					pStart := st.Buffer.Offset(editor.Pos{Line: entry.lastActiveLn, Col: 0})
					pEnd := pStart + len(prevLine)
					pStyles, pRepls, _ := computeSingleLineDecor(
						prevLine, pStart, false, -1, t, tok, v.Doc, entry.docOffset,
						allowCheckToggle, pantryByKey, nil, nil,
						onToggleCheckInc, onClickTargetInc, v.OnLocatePantryCode, v.OnOpenVaultLink, frameCtx,
					)
					styles = spliceLineStyles(styles, entry.lastActiveLn, pStyles)
					repls = spliceLineRepls(repls, pStart, pEnd, 0, pRepls)
				}
				cStart := st.Buffer.Offset(editor.Pos{Line: actLn, Col: 0})
				newBufLen := st.Buffer.Len()
				delta := newBufLen - entry.cachedBufLen
				oldCEnd := cStart + len(curLine) - delta
				cStyles, cRepls, _ := computeSingleLineDecor(
					curLine, cStart, true, selStart, t, tok, v.Doc, entry.docOffset,
					allowCheckToggle, pantryByKey, nil, nil,
					onToggleCheckInc, onClickTargetInc, v.OnLocatePantryCode, v.OnOpenVaultLink, frameCtx,
				)
				styles = spliceLineStyles(styles, actLn, cStyles)
				repls = spliceLineRepls(repls, cStart, oldCEnd, delta, cRepls)
				entry.baseStyles = styles
				entry.baseRepls = repls
				entry.cachedBufLen = newBufLen
				stylesSig := hashLineStylesSig(styles)
				if stylesSig != entry.lastStylesSig || bufVer != entry.lastVersion {
					st.SetLineStyles(styles)
					entry.lastStylesSig = stylesSig
				}
				replsSig := hashReplsLayoutSig(repls)
				if replsSig != entry.lastReplsSig || bufVer != entry.lastVersion {
					st.SetReplacements(repls)
					entry.lastReplsSig = replsSig
				}
				if actLn < len(entry.plainCursorLines) {
					entry.plainCursorLines[actLn] = isPlainCursorLineFast(curLine)
				}
				caretCol := ui.Untrack(st.CursorPos).Col
				entry.cachedActiveLineSig, entry.cachedActiveCanSkip = activeLineDecorFingerprint(curLine, caretCol)
				entry.lastVersion = bufVer
				entry.lastActiveLn = actLn
				entry.lastSelStart = selStart
				entry.lastSelEnd = selEnd
				entry.semanticCuesStale = true
				return true
			}
		}
		segHash := v.segmentDepHash(bufText, entry.docOffset)
		if !force &&
			bufVer == entry.lastVersion &&
			actLn == entry.lastActiveLn &&
			visBand == entry.lastVisBand &&
			selStart == selEnd &&
			entry.lastSelStart == entry.lastSelEnd &&
			selStart == entry.lastSelStart &&
			isFoc == entry.lastFocused &&
			dark == entry.lastDark &&
			curThemeSig == entry.lastThemeSig &&
			readOnly == entry.lastReadOnly &&
			segHash == entry.lastDocHash &&
			v.calloutFoldGen == entry.lastCalloutFoldGen &&
			v.stepCollapseGen == entry.lastStepCollapseGen &&
			isLabLike == entry.lastLabMode {
			if delta := entry.docOffset - entry.lastDocOffset; delta != 0 {
				for i := range entry.semanticCues {
					if entry.semanticCues[i].Kind == inlineCueLegacyDilution {
						entry.semanticCues[i].LegacyGlobalStart += delta
						entry.semanticCues[i].LegacyGlobalEnd += delta
					}
				}
				entry.lastDocOffset = entry.docOffset
			}
			return false
		}
		if frameCtx != nil {
			if curLineCount > 250 {
				frameCtx.visFirst = visFirstNow
				frameCtx.visLast = visLastNow
			} else {
				vis := ui.Untrack(func() [2]int {
					f, l := st.VisibleLines()
					return [2]int{f, l}
				})
				vf, vl := vis[0], vis[1]
				if vl <= 0 && curLineCount > 0 {
					vf = max(0, actLn-40)
					vl = min(curLineCount-1, actLn+80)
				}
				frameCtx.visFirst = vf
				frameCtx.visLast = vl
			}
		}
		var segFN *FootnoteDoc
		if v.frameDocHasFootnotes && strings.Contains(bufText, "[^") {
			segFN = docFN
		}
		fnHooks := &liveFootnoteHooks{
			doc:           segFN,
			showSide:      v.ShowRightSidenotes,
			mobileCompact: v.MobileCompact,
			editable:      !readOnly,
			onHover: func(id string) {
				v.pillHoveredFNID = id
			},
			isActiveFN: func(id string) bool {
				return v.pillHoveredFNID == id || v.railHoveredFNID == id || v.editingFootnoteID == id || v.openFootnotePopoverID == id
			},
			isPopOpen: func(id string) bool {
				return !v.MobileCompact && !v.ShowRightSidenotes && v.openFootnotePopoverID == id
			},
			setPopOpen: func(id string, open bool) {
				if !open && v.openFootnotePopoverID == id {
					if v.footnoteDrafts != nil {
						if d, ok := v.footnoteDrafts[id]; ok && d != nil {
							v.commitFootnoteBody(id, *d)
						}
					}
					v.openFootnotePopoverID = ""
					v.editingFootnoteID = ""
				}
			},
			onClickFN: func(id string) {
				if v.MobileCompact {
					v.ToggleMobileInlineFootnote(id)
					mygo.Haptics.Light()
					return
				}
				if v.ShowRightSidenotes {
					if v.footnoteCollapsed != nil {
						v.footnoteCollapsed[id] = false
					}
					if !readOnly {
						if v.footnoteDrafts != nil {
							delete(v.footnoteDrafts, id)
						}
						v.editingFootnoteID = id
						v.footnoteFocusPending = id
					} else {
						v.pillHoveredFNID = id
					}
					return
				}
				if v.openFootnotePopoverID == id {
					v.openFootnotePopoverID = ""
					v.editingFootnoteID = ""
				} else {
					if v.footnoteDrafts != nil {
						delete(v.footnoteDrafts, id)
					}
					v.openFootnotePopoverID = id
					if !readOnly {
						v.editingFootnoteID = id
						v.footnoteFocusPending = id
					}
				}
			},
			renderPop: func(_ *ui.Context, htok theme.Tokens, fn FootnoteEntry, ed bool) {
				v.renderFootnotePopoverContent(htok, fn, ed)
			},
			renderPreview: func(panel ui.Element, htok theme.Tokens, fn FootnoteEntry, ed bool) {
				v.renderFootnotePreviewCard(panel, htok, fn, ed)
			},
		}
		calloutHooks := &liveCalloutHooks{
			labMode: isLabLike,
			dark:    dark,
			isFolded: func(calloutKey, foldMod, tone string) bool {
				if v.calloutFolded != nil {
					if val, exists := v.calloutFolded[calloutKey]; exists {
						return val
					}
				}
				if foldMod == "-" {
					return true
				}
				if foldMod == "+" {
					return false
				}
				if isLabLike && (tone == "note" || tone == "tip") {
					return true
				}
				return false
			},
			onToggleFold: func(calloutKey string, nextFolded bool) {
				if v.calloutFolded == nil {
					v.calloutFolded = map[string]bool{}
				}
				v.calloutFolded[calloutKey] = nextFolded
				v.calloutFoldGen++
			},
			onToggleTimer:   v.toggleTimerByID,
			lookupReagent:   v.lookupReagentCapsule,
			enrichReagent:   v.triggerReagentEnrich,
			isEnriching:     v.isReagentEnrichBusy,
			enrichNotice:    v.getReagentEnrichNotice,
			lookupCage:      v.LookupVivariumCage,
			pantrySnaps:     pantrySnaps,
			openDilutionKey: v.openDilutionPopoverKey,
			setOpenDilution: func(popKey, tokenStr string) {
				v.openDilutionPopoverKey = popKey
				if popKey == "" {
					v.dilutionVolDraft = ""
					v.dilutionUnitDraft = ""
				} else {
					vol, unit := parseDilutionTokenVolUnit(tokenStr)
					v.dilutionVolDraft = formatDilutionStepVol(vol)
					v.dilutionUnitDraft = unit
				}
				v.invalidate()
			},
			renderDilutionPop: func(anchor ui.Element, popKey, tokenStr string, globalStart, globalEnd int) {
				v.renderInlineDilutionPopover(tok, anchor, popKey, tokenStr, func(newVol float64, newUnit string) {
					if v.Doc == nil || v.OnChange == nil {
						return
					}
					if nextSrc, updated, ok := v.recalculateDilutionTokenInSource(v.Doc.Source, globalStart, globalEnd, newVol, newUnit); ok {
						v.openDilutionPopoverKey = fmt.Sprintf("dil:%d:%d", globalStart, globalStart+len(updated.InlineToken))
						v.OnChange(nextSrc)
						v.invalidate()
					}
				}, func() {
					v.openDilutionPopoverKey = ""
					v.dilutionVolDraft = ""
					v.dilutionUnitDraft = ""
					v.invalidate()
				})
			},
			onToggleHeadingRole: func(absLineStart int, asStep bool) {
				v.ToggleHeadingRoleAtLine(absLineStart, asStep)
			},
			onOpenPluginURI: v.OnOpenPluginURI,
		}
		var stepHooks *liveStepBlockHooks
		if !v.LabMode && (isUnifiedSingleBuf || containsStepTagCI(bufText)) {
			if isUnifiedSingleBuf && entry.gfmHub == nil {
				entry.gfmHub = NewGFMTableSessionHub()
			}
			stepHooks = &liveStepBlockHooks{
				view:           v,
				colW:           v.currentColW,
				inlineBlocks:   isUnifiedSingleBuf,
				editableDesign: v.Mode == ModeDesign && !v.LabMode && !v.ReadOnly && v.Can(PermDocumentEdit),
				dragFrozen:     entry.pointerDragging || entry.dragSelectedVisualFreeze,
				dragSelSig:     entry.dragSelSig,
				blockSpans:     entry.blockSpans,
				gfmHub:         entry.gfmHub,
			}
		}
		styles, repls, diags, inlays, blocks, stepRails := computeLivePreviewDecorationsEx(
			bufText,
			actLn,
			selStart,
			selEnd,
			isFoc && !readOnly,
			t,
			tok,
			v.Doc,
			entry.docOffset,
			allowCheckToggle,
			pantryByKey,
			fnHooks,
			calloutHooks,
			stepHooks,
			func(start, end int, checked bool) {
				raw := st.Buffer.String()
				if start < 0 || end > len(raw) || start >= end {
					return
				}
				seg := raw[start:end]
				nextSeg := seg
				if checked {
					nextSeg = strings.Replace(seg, "[ ]", "[x]", 1)
				} else {
					nextSeg = strings.Replace(strings.Replace(seg, "[x]", "[ ]", 1), "[X]", "[ ]", 1)
				}
				if nextSeg == seg {
					return
				}
				nextAll := raw[:start] + nextSeg + raw[end:]
				st.Buffer.Edit(editor.Edit{Start: start, End: end, Text: nextSeg})
				entry.syncedText = nextAll
				entry.lastVersion = ^uint64(0)
				entry.lastActiveLn = -1
				if onCommit != nil {
					entry.lastOwnedSource = onCommit(nextAll)
					entry.lastDocSrcForUndo = entry.lastOwnedSource
				}
				curSel := ui.Untrack(st.Selection)
				refreshDecorations(nextAll, ui.Untrack(st.CursorPos).Line, curSel.Start(), curSel.End(), ui.Untrack(st.Focused) && !readOnly, true)
			},
			func(objID, sub string) {
				v.focusRelationTarget(objID, sub)
			},
			v.OnLocatePantryCode,
			v.OnOpenVaultLink,
			frameCtx,
		)
		hrTargetW := float32(0)
		if entry.edEl.Valid() && entry.edEl.Bounds().W > 80 {
			hrTargetW = entry.edEl.Bounds().W - 4
		} else if v.currentColW > 80 {
			hrTargetW = v.currentColW - 4
			if strings.HasPrefix(key, "prose-flow:") && !strings.HasPrefix(key, "prose-flow:root:") {
				hrTargetW = max(float32(tok.Spacing48)*4, hrTargetW-float32(tok.Spacing32))
			}
		}
		if isMobileAsterdocViewport(v) {
			vw := c.Size().Peek().Width
			maxHR := float32(tok.Spacing48) * 6.5
			if vw > 0 {
				maxHR = max(float32(tok.Spacing48)*4, vw-float32(tok.Spacing48)*1.5)
			}
			if hrTargetW <= 0 || hrTargetW > maxHR {
				hrTargetW = maxHR
			}
			for i := range repls {
				if repls[i].Label == "分隔线" {
					repls[i].Width = hrTargetW
				} else if repls[i].Width > maxHR {
					repls[i].Width = maxHR
				}
			}
		} else if hrTargetW > 0 {
			for i := range repls {
				if repls[i].Label == "分隔线" {
					repls[i].Width = hrTargetW
				}
			}
		}
		hasContent := false
		for i := range repls {
			if repls[i].Content != nil {
				hasContent = true
				break
			}
		}
		// Compute semantic cues on the full segment for normal notes (<=120 lines),
		// and restrict to the visible viewport window on massive documents (>120 lines)
		// so 2,000-10,000 line notes never stall mount or keystrokes scanning off-screen lines.
		if curLineCount <= 120 {
			entry.semanticCues = collectInlineSemanticCues(
				bufText,
				actLn,
				isFoc && !readOnly,
				pantrySnaps,
				pantryByKey,
				v.lookupReagentCapsule,
				func(ruleID string) bool { return v.isFatalAlertDismissed(key, ruleID) },
				entry.docOffset,
			)
			if linkCues := collectLinkAndCageSemanticCues(bufText, actLn, isFoc && !readOnly); len(linkCues) > 0 {
				entry.semanticCues = append(entry.semanticCues, linkCues...)
			}
		} else {
			winF, winL := max(0, actLn-30), min(curLineCount-1, actLn+60)
			if frameCtx != nil && frameCtx.visLast > 0 {
				winF = max(0, frameCtx.visFirst-25)
				winL = min(curLineCount-1, frameCtx.visLast+50)
			}
			winSlice, winStartLn, winStartByte := extractLineWindowSlice(bufText, winF, winL)
			cues := collectInlineSemanticCues(
				winSlice,
				actLn-winStartLn,
				isFoc && !readOnly,
				pantrySnaps,
				pantryByKey,
				v.lookupReagentCapsule,
				func(ruleID string) bool { return v.isFatalAlertDismissed(key, ruleID) },
				entry.docOffset+winStartByte,
			)
			if linkCues := collectLinkAndCageSemanticCues(winSlice, actLn-winStartLn, isFoc && !readOnly); len(linkCues) > 0 {
				cues = append(cues, linkCues...)
			}
			for i := range cues {
				cues[i].LineIdx += winStartLn
				cues[i].Start += winStartByte
				cues[i].End += winStartByte
				if cues[i].VisualStart >= 0 {
					cues[i].VisualStart += winStartByte
				}
				if cues[i].VisualEnd >= 0 {
					cues[i].VisualEnd += winStartByte
				}
			}
			entry.semanticCues = cues
		}
		entry.semanticCuesStale = false

		sortStylesAndRepls(styles, repls)
		themeChanged := !entry.lastDecorApplied || force || dark != entry.lastDark || curThemeSig != entry.lastThemeSig || readOnly != entry.lastReadOnly || isLabLike != entry.lastLabMode
		entry.baseStyles = styles
		stylesSig := hashLineStylesSig(styles)
		if themeChanged || stylesSig != entry.lastStylesSig || bufVer != entry.lastVersion {
			st.SetLineStyles(styles)
			entry.lastStylesSig = stylesSig
		}
		entry.baseRepls = repls
		entry.hasContentRepls = hasContent
		replsSig := hashReplsLayoutSig(repls)
		appliedRepls := false
		if themeChanged || replsSig != entry.lastReplsSig || bufVer != entry.lastVersion {
			if themeChanged && entry.lastDecorApplied && len(repls) > 0 {
				st.SetReplacements(nil)
			}
			st.SetReplacements(repls)
			entry.lastReplsSig = replsSig
			appliedRepls = true
		}
		var bSig strings.Builder
		for _, blk := range blocks {
			fmt.Fprintf(&bSig, "%d:%v|", blk.Line, blk.Key)
		}
		blocksSig := bSig.String()
		entry.baseBlocks = blocks
		entry.hasStepBlocks = len(blocks) > 0
		entry.stepRails = stepRails
		entry.structuralLines = collectStructuralLines(st.Buffer, blocks, repls)
		appliedBlocks := false
		if themeChanged || blocksSig != entry.lastBlocksSig {
			if themeChanged && entry.lastDecorApplied && len(blocks) > 0 {
				st.SetBlocks(nil)
			}
			st.SetBlocks(blocks)
			entry.lastBlocksSig = blocksSig
			appliedBlocks = true
		}
		diagsSig := hashDiagsSig(diags)
		if themeChanged || diagsSig != entry.lastDiagsSig || (len(diags) > 0 && bufVer != entry.lastVersion) {
			st.SetDiagnostics(bufVer, diags)
			entry.lastDiagsSig = diagsSig
		}
		inlaysSig := hashInlaysSig(inlays)
		if themeChanged || inlaysSig != entry.lastInlaysSig {
			st.SetInlays(inlays)
			entry.lastInlaysSig = inlaysSig
		}
		if frameCtx != nil {
			entry.frozenBlockSpans = append(entry.frozenBlockSpans[:0], frameCtx.frozenBlockSpans...)
			extraChanged := false
			tbSig := hashTextBackgroundsSig(frameCtx.textBgs)
			if themeChanged || tbSig != entry.lastTextBgsSig || bufVer != entry.lastVersion {
				st.TextBackgrounds = append([]editor.TextBackground(nil), frameCtx.textBgs...)
				entry.lastTextBgsSig = tbSig
				extraChanged = true
			}
			lbSig := hashLineBackgroundsSig(frameCtx.lineBgs)
			if themeChanged || lbSig != entry.lastLineBgsSig || bufVer != entry.lastVersion {
				st.LineBackgrounds = append([]editor.LineBackground(nil), frameCtx.lineBgs...)
				entry.lastLineBgsSig = lbSig
				extraChanged = true
			}
			stSig := hashSemanticTokensSig(frameCtx.semToks)
			if themeChanged || stSig != entry.lastSemToksSig || bufVer != entry.lastVersion {
				st.SemanticTokens = append([]editor.SemanticToken(nil), frameCtx.semToks...)
				entry.lastSemToksSig = stSig
				extraChanged = true
			}
			if extraChanged && !appliedRepls && !appliedBlocks {
				st.Refresh()
			}
		}
		entry.cachedLineCount = curLineCount
		entry.cachedBufLen = st.Buffer.Len()
		entry.lastVisBand = visBand
		if frameCtx != nil && len(frameCtx.plainLines) == curLineCount {
			if cap(entry.plainCursorLines) >= curLineCount {
				entry.plainCursorLines = entry.plainCursorLines[:curLineCount]
			} else {
				entry.plainCursorLines = make([]bool, curLineCount)
			}
			copy(entry.plainCursorLines, frameCtx.plainLines)
		} else {
			entry.plainCursorLines = nil
		}
		entry.cachedActiveLineSig = 0
		entry.cachedActiveCanSkip = false
		if isFoc && !readOnly && selStart == selEnd && actLn >= 0 && actLn < curLineCount {
			curLine := strings.TrimRight(st.Buffer.Line(actLn), "\r\n")
			caretCol := ui.Untrack(st.CursorPos).Col
			entry.cachedActiveLineSig, entry.cachedActiveCanSkip = activeLineDecorFingerprint(curLine, caretCol)
		}
		entry.lastDecorApplied = true
		entry.lastFrameEnvHash = v.frameEnvHash
		entry.lastStepMetaHash = v.frameStepMetaHash
		entry.lastVersion = bufVer
		entry.lastActiveLn = actLn
		entry.lastSelStart = selStart
		entry.lastSelEnd = selEnd
		entry.lastFocused = isFoc
		entry.lastDark = dark
		entry.lastThemeSig = curThemeSig
		entry.lastReadOnly = readOnly
		entry.lastDocHash = segHash
		entry.lastDocOffset = entry.docOffset
		entry.lastCalloutFoldGen = v.calloutFoldGen
		entry.lastStepCollapseGen = v.stepCollapseGen
		entry.lastLabMode = isLabLike
		entry.lastNLTextSig = ""
		_ = appliedRepls
		_ = appliedBlocks
		return true
	}

	initSel := ui.Untrack(st.Selection)
	_ = refreshDecorations(curBuf, activeLine, initSel.Start(), initSel.End(), focused, false)
	// When reusing a previously mounted editor.State on a View remount,
	// drop cached replacement and keyed block elements attached to the old elemBox
	// so checkboxes/chips/step blocks cleanly mount inside the fresh elemBox.
	if wasMounted {
		if entry.hasContentRepls {
			st.SetReplacements(nil)
			st.SetReplacements(entry.baseRepls)
		}
		if entry.hasStepBlocks {
			st.SetBlocks(nil)
			st.SetBlocks(entry.baseBlocks)
		}
	}

	// Apply pure-text rolling rainbow shimmer directly onto the hovered sentence glyphs (zero box!)
	if !readOnly && v.nlHover != nil && v.nlHover.editorKey == key && v.nlHover.sug != nil {
		phase := nlPrismPhase(v.nlHover.openedAt)
		bucket := int(phase * 48)
		sig := fmt.Sprintf("%d:%d:%d:%d:%t", ver, v.nlHover.lineStart, v.nlHover.lineEnd, bucket, dark)
		if sig != entry.lastNLTextSig {
			merged := buildRainbowTextReplacements(entry.baseRepls, curBuf, v.nlHover.lineStart, v.nlHover.lineEnd, tok, dark, phase)
			st.SetReplacements(merged)
			entry.lastNLTextSig = sig
		}
	} else if entry.lastNLTextSig != "" {
		st.SetReplacements(entry.baseRepls)
		entry.lastNLTextSig = ""
	}

	ui.Column().Key("live-md:" + key).Style(style.Width(style.Fill)).Children(func() {
		blurPark := ui.Box().Focusable().Style(style.Position(style.Absolute))
		var edEl ui.Element
		if v.MobileCompact {
			ui.Box().Key("live-md-mob-wrap:" + key).Style(style.Width(style.Fill)).Children(func() {
				edEl = editor.View(st).Style(style.Width(style.Fill))
				if !readOnly && !focused && !entry.hasStepBlocks {
					shield := ui.Box().Key("live-md-touch-shield:" + key).Style(
						style.Position(style.Absolute),
						style.Left(0),
						style.Top(0),
						style.Right(0),
						style.Bottom(0),
					)
					shield.OnPointer(func(ev ui.PointerEvent) {
						switch ev.Kind {
						case ui.PointerPress:
							entry.mobileTouchPending = true
							entry.mobileTouchSwiped = false
							entry.mobileTouchX = ev.X
							entry.mobileTouchY = ev.Y
						case ui.PointerMove:
							if entry.mobileTouchPending && math.Abs(float64(ev.Y-entry.mobileTouchY)) > 6 {
								entry.mobileTouchSwiped = true
							}
						case ui.PointerRelease:
							wasPending := entry.mobileTouchPending
							swiped := entry.mobileTouchSwiped
							entry.mobileTouchPending = false
							entry.mobileTouchSwiped = false
							if wasPending && !swiped {
								if off, ok := st.OffsetAt(ui.Point{X: ev.X, Y: ev.Y}); ok {
									if cue, hit := hitTestInlineSemanticCue(entry.semanticCues, off); hit {
										openCueCard(cue)
										v.invalidate()
										return
									}
									st.Select(off, off)
								}
								v.lastFocusedLiveKey = key
								v.pendingFocusLiveKey = key
								entry.wasFocused = true
								edEl.Focus()
								v.invalidate()
							}
						case ui.PointerCancel:
							entry.mobileTouchPending = false
							entry.mobileTouchSwiped = false
						}
					})
				}
			})
		} else {
			edEl = editor.View(st).Style(style.Width(style.Fill))
		}
		entry.edEl = edEl
		parkFocusForRebuild := func() {
			if ui.Untrack(st.Focused) {
				v.lastFocusedLiveKey = key
				entry.wasFocused = true
				entry.parkingFocus = true
				defer func() { entry.parkingFocus = false }()
				if blurPark.Valid() {
					blurPark.Focus(ui.FocusOptions{PreventScroll: true})
				}
			}
		}
		if !readOnly {
			thisEdEl := edEl
			edEl.OnFocus(func(foc bool) {
				if entry.edEl != thisEdEl {
					return
				}
				if foc {
					entry.wasFocused = true
					entry.dragBlurred = false
				} else if !entry.parkingFocus {
					entry.dragBlurred = true
					if entry.wasFocused && onBlur != nil {
						entry.wasFocused = false
						onBlur(st.Buffer.String())
					}
				}
				if !entry.parkingFocus && !ui.Untrack(st.Composing) {
					updateDragOverlayFromSelection()
					curSel := ui.Untrack(st.Selection)
					refreshDecorations(entry.syncedText, ui.Untrack(st.CursorPos).Line, curSel.Start(), curSel.End(), foc, false)
				}
			})
		}
		if !readOnly && (v.OnDocUndo != nil || v.OnDocRedo != nil) {
			edEl.OnKey(func(ev ui.KeyEvent) bool {
				if ui.Untrack(st.Composing) {
					return false
				}
				if ev.Mods == ui.Cmd && ev.Key == ui.KeyZ && v.OnDocUndo != nil {
					return runDocUndo(parkFocusForRebuild)
				}
				if ((ev.Mods == (ui.Cmd|ui.Shift) && ev.Key == ui.KeyZ) || (ev.Mods == ui.Cmd && ev.Key == ui.KeyY)) && v.OnDocRedo != nil {
					return runDocRedo(parkFocusForRebuild)
				}
				return false
			})
		}
		if !readOnly {
			ui.Watch(func() liveEditorWatchKey {
				sel := st.Selection()
				visBand := 0
				if st.Buffer.LineCount() > 250 {
					vf, vl := st.VisibleLines()
					if vl > 0 {
						visBand = vf / 40
					}
				}
				return liveEditorWatchKey{
					ver:       st.Version(),
					composing: st.Composing(),
					activeLn:  st.CursorPos().Line,
					selStart:  sel.Start(),
					selEnd:    sel.End(),
					focused:   st.Focused(),
					visBand:   visBand,
				}
			}, func(cur, _ liveEditorWatchKey) {
				// Rule A: Never commit buffer, mutate text, trigger completions, or invalidate while IME is composing.
				entry.wasComposing = cur.composing
				if cur.composing {
					return
				}
				if entry.hasPendingExternal && !entry.toolbarSlashActive {
					if applied, merged, _, finalText := flushPendingExternalPatches(entry); applied {
						if merged && onCommit != nil {
							entry.lastOwnedSource = onCommit(finalText)
							entry.lastDocSrcForUndo = entry.lastOwnedSource
						}
						refreshDecorations(finalText, cur.activeLn, cur.selStart, cur.selEnd, cur.focused && !readOnly, false)
						v.invalidate()
						return
					}
				}
				if onCommit != nil && cur.ver != entry.lastVersion {
					rawStr := st.Buffer.String()
					nextBuf := rawStr
					if strings.IndexByte(rawStr, '\r') >= 0 {
						nextBuf = strings.ReplaceAll(rawStr, "\r\n", "\n")
					}
					if strings.Contains(nextBuf, "__ASTER_SLASH__") {
						if nextClean, slashCmd, slashPos, matched := extractSlashSentinel(nextBuf, v.effectiveSlashItems()); matched {
							entry.toolbarSlashActive = false
							entry.toolbarSlashStart = -1
							entry.toolbarSlashLen = 0
							entry.slashPopupActive = false
							entry.wasFocused = false
							if v.lastFocusedLiveKey == key {
								v.lastFocusedLiveKey = ""
							}
							applySurgicalTextPatchToBuffer(st.Buffer, nextClean, PatchUndoLocal, "slash_sentinel", "插入命令")
							entry.syncedText = nextClean
							entry.lastVersion = ^uint64(0)
							entry.lastActiveLn = -1
							entry.lastOwnedSource = onCommit(nextClean)
							entry.lastDocSrcForUndo = entry.lastOwnedSource
							if v.OnExecuteSlash != nil {
								insertAt := entry.docOffset + min(slashPos, len(nextClean))
								v.OnExecuteSlash(slashCmd, stepID, insertAt)
							} else if v.Doc != nil && v.OnChange != nil && slashCmd.CommandID == "step.create" {
								insertAt := entry.docOffset + min(slashPos, len(nextClean))
								prevDoc := v.Doc
								if nextSrc, _, err := InsertNewHeadingStepInSource(v.Doc.Source, insertAt, ""); err == nil {
									v.RequestFocusNewStepBody(prevDoc, nextSrc, insertAt)
									v.OnChange(nextSrc)
								}
							}
							v.invalidate()
							return
						}
					}
					if entry.toolbarSlashActive {
						return
					}
					if nextBuf != entry.syncedText {
						prevSynced := entry.syncedText
						prevLineCount := entry.cachedLineCount
						curLineCount := st.Buffer.LineCount()
						if cleaned, stripped := stripInvisibleArtifacts(nextBuf); stripped {
							curOff := min(max(0, ui.Untrack(st.Cursor)), len(nextBuf))
							adjPrefix, _ := stripInvisibleArtifacts(nextBuf[:curOff])
							adjCur := len(adjPrefix)
							st.Buffer.Edit(editor.Edit{Start: 0, End: st.Buffer.Len(), Text: cleaned})
							st.Select(adjCur, adjCur)
							nextBuf = cleaned
							entry.lastVersion = ^uint64(0)
						}
						newlineChanged := curLineCount != prevLineCount
						entry.syncedText = nextBuf
						entry.docUndoPreferred = false
						entry.lastOwnedSource = onCommit(nextBuf)
						entry.lastDocSrcForUndo = entry.lastOwnedSource
						if cur.focused {
							v.lastFocusedLiveKey = key
							entry.wasFocused = true
						}
						refreshDecorations(nextBuf, cur.activeLn, cur.selStart, cur.selEnd, cur.focused && !readOnly, false)
						verNow := st.Buffer.Version()
						edFocused := cur.focused || rebuiltFocused || v.lastFocusedLiveKey == key
						if edFocused && verNow != entry.lastCompletionVer && verNow != entry.dismissedSlashVer {
							sel := ui.Untrack(st.Selection)
							if sel.Start() == sel.End() {
								curOff := ui.Untrack(st.Cursor)
								_, _, isSlashNow := ShouldTriggerSlashAt(nextBuf, curOff)
								if len(nextBuf) >= len(prevSynced) || isSlashNow {
									if triggerPopupAtCursor(nextBuf, curOff) {
										entry.lastCompletionVer = verNow
									}
								}
							}
						}
						needsRebuild := false
						if newlineChanged {
							if isUnifiedSingleBuf {
								needsRebuild = strings.Count(prevSynced, "[^") != strings.Count(nextBuf, "[^")
							} else {
								needsRebuild = proseNeedsStructuralRebuild(prevSynced, nextBuf)
							}
						}
						if needsRebuild {
							parkFocusForRebuild()
							v.invalidate()
						}
						return
					}
				}
				// Active line, selection, or focus moved within the same segment: update Obsidian Live Preview in-place without Shell rebuild.
				if (entry.pointerDragging || entry.dragSelectedVisualFreeze) && cur.selStart == cur.selEnd && !entry.pointerDragging {
					clearDragVisualFreeze()
				} else {
					updateDragOverlayFromSelection()
				}
				refreshDecorations(entry.syncedText, cur.activeLn, cur.selStart, cur.selEnd, cur.focused && !readOnly, false)
			})
		}
		if rebuiltFocused && v.pendingFocusLiveKey == "" {
			edEl.AutoFocus(ui.FocusOptions{PreventScroll: true})
		}

		// Record rendered line Y-offsets of inline `[^id]` refs for wide-screen right-margin collision avoidance
		if v.ShowRightSidenotes && v.footnoteAnchorY != nil && strings.Contains(curBuf, "[^") && edEl.Bounds().H > 0 {
			baseY := edEl.Bounds().Y - v.docRootTopY
			lnIdx := 0
			for pos := 0; pos <= len(curBuf); {
				nl := strings.IndexByte(curBuf[pos:], '\n')
				lnEnd := len(curBuf)
				nextPos := len(curBuf) + 1
				if nl >= 0 {
					lnEnd = pos + nl
					nextPos = lnEnd + 1
				}
				lnTxt := curBuf[pos:lnEnd]
				if strings.Contains(lnTxt, "[^") && reFootnoteDefLine.FindStringIndex(lnTxt) == nil {
					for _, fm := range reMDFootnoteRef.FindAllStringSubmatchIndex(lnTxt, -1) {
						if fm[1] < len(lnTxt) && lnTxt[fm[1]] == ':' {
							continue
						}
						fid := strings.TrimSpace(lnTxt[fm[2]:fm[3]])
						if fid != "" {
							v.footnoteAnchorY[fid] = baseY + float32(st.LineTop(lnIdx)-st.ScrollY())
						}
					}
				}
				lnIdx++
				pos = nextPos
			}
		}

		// Track pointer exit so the Ctrl/Cmd whisper bar clears immediately upon leaving.
		if entry.hoverCueSig == nil {
			entry.hoverCueSig = ui.NewSignal(0)
		}
		edEl.OnHover(func(in bool) {
			if !in {
				if v.wikiPreviewCtrl != nil {
					v.wikiPreviewCtrl.OnLinkLeave()
				}
				if entry.pointerInside || entry.lastPointerCtrl || entry.lastHoverCueEnd > 0 {
					entry.pointerInside = false
					entry.lastPointerCtrl = false
					entry.lastHoverCueStart = -1
					entry.lastHoverCueEnd = -1
					if entry.hoverCueSig != nil {
						entry.hoverCueSig.Set(entry.hoverCueSig.Peek() + 1)
					}
				}
			}
		})

		// Frameless Notion-style 2px vertical thread + 6px bottom closing foot tick for expanded `<step>...</step>` blocks (FS-2026-006 Item #20).
		if !v.LabMode {
			railLeft := float32(-10)
			if v.MobileCompact {
				railLeft = -6
			}
			ui.Box().Key("live-step-rails:" + key).
				IgnoreInput(true).
				Style(
					style.Position(style.Absolute),
					style.Top(0),
					style.Left(railLeft),
					style.Width(8),
					style.Bottom(0),
				).
				Draw(func(p *ui.Painter, r ui.Rect) {
					if len(entry.stepRails) == 0 {
						return
					}
					scrollY := st.ScrollY()
					for _, rail := range entry.stepRails {
						y0 := r.Y + float32(st.LineTop(rail.FirstBodyLine)-scrollY) + 2
						y1 := r.Y + float32(st.LineTop(rail.LastBodyLine+1)-scrollY) - 4
						if y1 <= y0+2 {
							continue
						}
						railCol := tok.BorderSubtle
						if rail.IsWait {
							railCol = tok.Accent.Alpha(0.45)
						} else if rail.HasDuration {
							railCol = tok.BorderStrong.Alpha(0.78)
						}
						if rail.IsWait {
							segH := float32(5)
							gapH := float32(4)
							for y := y0; y < y1; y += segH + gapH {
								h := segH
								if y+h > y1 {
									h = y1 - y
								}
								if h > 0 {
									p.Fill(ui.Rect{X: r.X, Y: y, W: 2, H: h}, railCol, 1)
								}
							}
						} else {
							p.Fill(ui.Rect{X: r.X, Y: y0, W: 2, H: y1 - y0}, railCol, 1)
						}
						// 6px bottom closing horizontal foot tick marking the lower boundary of `<step>`
						p.Fill(ui.Rect{X: r.X, Y: y1 - 1.5, W: 6, H: 1.5}, railCol, 0.75)
					}
				})
		}

		// Pure-paper Markdown 1px dashed underlines hugging the baseline (zero pill box, zero right column).
		if len(entry.semanticCues) > 0 {
			cuesSnapshot := entry.semanticCues
			ui.Box().Key("inline-cue-underlines:" + key).
				IgnoreInput(true).
				Style(
					style.Position(style.Absolute),
					style.Top(0),
					style.Left(0),
					style.Right(0),
					style.Bottom(0),
				).
				Draw(func(p *ui.Painter, r ui.Rect) {
					drawSemanticCueUnderlines(p, st, tok, r, cuesSnapshot)
				})
		}

		// Obsidian-style Ctrl/Cmd + Hover: ultra-thin single-line passthrough whisper bar strictly ABOVE current line.
		// Desktop `[[wikilink]]` previews are rendered via FE-2026-004's rich 360x320 card below instead.
		ui.Dynamic(func() {
			_ = entry.hoverCueSig.Get()
			ctrlNow := c.Modifiers()&(ui.Ctrl|ui.Cmd) != 0 || entry.lastPointerCtrl
			if !v.MobileCompact && ctrlNow && entry.pointerInside && len(entry.semanticCues) > 0 && !st.PopupShown() {
				if off, ok := st.OffsetAt(entry.lastPointerPt); ok {
					if cue, hit := hitTestInlineSemanticCue(entry.semanticCues, off); hit {
						if cue.Kind == inlineCueWikiLink {
							return
						}
						lineTop := float32(st.LineTop(cue.LineIdx) - st.ScrollY())
						leftX := st.TextX()
						if rc, okR := st.Rect(cue.VisualStart); okR {
							leftX = rc.X
						} else if rc, okR := st.Rect(cue.Start); okR {
							leftX = rc.X
						}
						if cue.Kind == inlineCueCage || cue.Kind == inlineCuePluginURI || cue.Kind == inlineCueExternalURL {
							renderLinkOrCageCueWhisperBar(tok, fmt.Sprintf("%s:%d:%d", key, cue.LineIdx, cue.Start), cue, v.LookupVivariumCage, lineTop, leftX)
						} else {
							renderInlineCueWhisperBar(tok, fmt.Sprintf("%s:%d:%d", key, cue.LineIdx, cue.Start), cue, pantrySnaps, lineTop, leftX)
						}
					}
				}
			}
		})

		// FE-2026-004: Reactive 360x320 Obsidian-style [[wikilink]] Ctrl+Hover preview card (zero focus steal).
		if !v.MobileCompact && isUnifiedSingleBuf {
			vp := ui.Size{Width: 960, Height: 720}
			if c != nil {
				sz := c.Size().Peek()
				if sz.Width > 0 && sz.Height > 0 {
					vp = sz
				}
			}
			RenderWikiPreviewCard(tok, v.ensureWikiPreviewCtrl(c), vp, v.wikiPreviewCallbacks())
		}

		// FE-2026-001: Anchored InlineCalcCard opened from Zone 1 "配液计算" without mutating prose until write-back.
		if isUnifiedSingleBuf && !readOnly {
			calcCard := v.ensureInlineCalcCard()
			ui.Dynamic(func() {
				if !calcCard.OpenSig.Get() {
					return
				}
				dm := calcCard.MatchSig.Get()
				if dm == nil {
					return
				}
				anchor := calcCard.AnchorSig.Get()
				vp := ui.Size{Width: 960, Height: 720}
				if c != nil {
					sz := c.Size().Peek()
					if sz.Width > 0 && sz.Height > 0 {
						vp = sz
					}
				}
				RenderInlineCalcCard(tok, InlineCalcCardOptions{
					CardKey:  key,
					Match:    dm,
					Anchor:   anchor,
					Viewport: vp,
					Pantry:   v.pantrySnapshotsForInlineCalc(),
					OnWriteBack: func(repS, repE int, tokStr string) {
						cur := st.Buffer.String()
						if repS < 0 {
							repS = 0
						}
						if repE > len(cur) {
							repE = len(cur)
						}
						if repE < repS {
							repE = repS
						}
						st.Buffer.Edit(editor.Edit{Start: repS, End: repE, Text: tokStr})
						st.Select(repS+len(tokStr), repS+len(tokStr))
						entry.syncedText = st.Buffer.String()
						entry.lastVersion = ^uint64(0)
						entry.lastActiveLn = -1
						if onCommit != nil {
							entry.lastOwnedSource = onCommit(entry.syncedText)
							entry.lastDocSrcForUndo = entry.lastOwnedSource
						}
						calcCard.Close()
						v.invalidate()
					},
					OnCopyRecipe: func(recipe string) {
						if c != nil && recipe != "" {
							c.WriteClipboard(recipe)
							c.AddToast(ui.Toast{Title: "已复制配方", Type: "success"})
						}
					},
					OnClose: func() {
						calcCard.Close()
					},
				})
			})
		}

		// Render colorful left-to-right luminous sweep on the exact hovered sentence + non-occluding popover BELOW it
		if !readOnly && v.nlHover != nil && v.nlHover.editorKey == key && v.nlHover.sug != nil {
			lineTop := float32(st.LineTop(v.nlHover.lineIdx) - st.ScrollY())
			lineBot := float32(st.LineTop(v.nlHover.lineIdx+1) - st.ScrollY())
			lineH := lineBot - lineTop
			if lineH < float32(tok.TextProse)*1.3 {
				lineH = float32(tok.TextProse) * 1.62
			}
			nlAnchor := v.renderNLLineSweepHighlight(tok, dark, lineTop, lineH, v.nlHover.openedAt)
			v.renderNLHoverOverlay(tok, dark, false, nlAnchor, v.nlHover, func() {
				v.AltHoverPreviewQuery = ""
				v.nlHover = nil
				st.Run(editor.Cancel)
			})
		}

		// Formatting hotkeys (Ctrl+Shift+B bold to avoid Ctrl+B left sidebar clash, Ctrl+I italic) directly inside Live Preview
		if !readOnly {
			edEl.OnShortcut(ui.Cmd|ui.Shift, ui.KeyB, func() {
				v.lastFocusedLiveKey = key
				v.applyMarkdownInlineWrap("**", "**")
				v.invalidate()
			})
			edEl.OnShortcut(ui.Cmd, ui.KeyI, func() {
				v.lastFocusedLiveKey = key
				v.applyMarkdownInlineWrap("*", "*")
				v.invalidate()
			})
			edEl.OnShortcut(ui.Cmd|ui.Shift, ui.KeyM, func() {
				v.lastFocusedLiveKey = key
				v.InsertFootnoteAtActiveCursor()
				v.invalidate()
			})
			edEl.OnShortcut(ui.Alt, ui.KeyEnter, func() {
				activateNLHoverForLine(st.Buffer.String(), ui.Untrack(st.Cursor), true)
			})
			// If user pressed Esc to cancel a toolbar-injected lone `/` or active slash popup, cleanly dismiss it
			edEl.OnKey(func(ev ui.KeyEvent) bool {
				if ui.Untrack(st.Composing) {
					return false
				}
				if ev.Key != ui.KeyEscape || ev.Mods != 0 {
					return false
				}
				if v.inlineCalcCard != nil && v.inlineCalcCard.OpenSig.Peek() {
					v.inlineCalcCard.Close()
					return true
				}
				if v.wikiPreviewCtrl != nil {
					snap := v.wikiPreviewCtrl.Snapshot()
					if snap.State != WikiPreviewIdle {
						v.wikiPreviewCtrl.OnEscape()
						return true
					}
				}
				if entry.toolbarSlashActive {
					raw := st.Buffer.String()
					s := entry.toolbarSlashStart
					e := s + entry.toolbarSlashLen
					if s >= 0 && e <= len(raw) && strings.HasSuffix(raw[s:e], "/") {
						st.Buffer.Edit(editor.Edit{Start: s, End: e, Text: ""})
						st.Select(s, s)
						cleaned := st.Buffer.String()
						entry.syncedText = cleaned
						if onCommit != nil {
							entry.lastOwnedSource = onCommit(cleaned)
							entry.lastDocSrcForUndo = entry.lastOwnedSource
						}
					}
					entry.toolbarSlashActive = false
					entry.toolbarSlashStart = -1
					entry.toolbarSlashLen = 0
					entry.slashPopupActive = false
					entry.mentionPopupActive = false
					entry.dismissedSlashVer = st.Buffer.Version()
					st.ShowCompletions(-1, nil)
					return true
				}
				if entry.slashPopupActive || entry.mentionPopupActive {
					entry.slashPopupActive = false
					entry.mentionPopupActive = false
					entry.dismissedSlashVer = st.Buffer.Version()
					st.ShowCompletions(-1, nil)
					return true
				}
				return false
			})
		}

		// Handle deferred focus relay & single-`+` toolbar Slash trigger
		matchesGlobalFocus := !readOnly && v.pendingFocusLiveKey != "" && v.pendingFocusGlobalSelStart >= 0 &&
			v.pendingFocusGlobalSelStart >= entry.docOffset &&
			v.pendingFocusGlobalSelStart <= entry.docOffset+st.Buffer.Len()
		matchesPending := !readOnly && (v.pendingFocusLiveKey == key || (v.pendingFocusLiveKey == "__tail__" && isTail) || matchesGlobalFocus)
		if matchesPending {
			edEl.Focus(ui.FocusOptions{PreventScroll: true})
			edEl.AutoFocus(ui.FocusOptions{PreventScroll: true})
			v.lastFocusedLiveKey = key
			entry.wasFocused = true
			if matchesGlobalFocus {
				bufLen := st.Buffer.Len()
				selA := min(max(0, v.pendingFocusGlobalSelStart-entry.docOffset), bufLen)
				selB := min(max(selA, v.pendingFocusGlobalSelEnd-entry.docOffset), bufLen)
				st.Select(selA, selB)
			} else if v.pendingFocusSelStart > 0 || v.pendingFocusSelEnd > 0 {
				bufLen := st.Buffer.Len()
				selA := min(max(0, v.pendingFocusSelStart), bufLen)
				selB := min(max(selA, v.pendingFocusSelEnd), bufLen)
				st.Select(selA, selB)
			} else if v.pendingFocusCursorEnd && !v.pendingInjectSlash {
				// FS-2026-005 §2: Never TrimRight back onto a closing fence (` ``` `), `</step>`, or embed line!
				bufStr := st.Buffer.String()
				trimmedEnd := len(strings.TrimRight(bufStr, "\r\n"))
				lnStart := strings.LastIndexByte(bufStr[:trimmedEnd], '\n') + 1
				lastNonEmpty := strings.TrimSpace(bufStr[lnStart:trimmedEnd])
				endsOnBlock := isClosingBacktickFence(lastNonEmpty, 3) ||
					isStepCloseLineFast(lastNonEmpty) ||
					(len(lastNonEmpty) >= 5 && lastNonEmpty[0] == '!' && lastNonEmpty[1] == '[')
				if endsOnBlock {
					if trimmedEnd == len(bufStr) {
						st.Buffer.Edit(editor.Edit{Start: len(bufStr), End: len(bufStr), Text: "\n"})
						bufStr = st.Buffer.String()
						entry.syncedText = bufStr
						entry.lastVersion = ^uint64(0)
						if onCommit != nil {
							entry.lastOwnedSource = onCommit(bufStr)
							entry.lastDocSrcForUndo = entry.lastOwnedSource
						}
					}
					endOff := len(bufStr)
					st.Select(endOff, endOff)
				} else {
					st.Select(trimmedEnd, trimmedEnd)
				}
			}
			if v.pendingInjectSlash && len(v.effectiveSlashItems()) > 0 {
				if v.MobileCompact {
					cursor := min(max(0, ui.Untrack(st.Cursor)), len(st.Buffer.String()))
					v.openMobilePickerAt(key, "slash", cursor, cursor, false, "")
				} else {
					full := st.Buffer.String()
					cursor := min(max(0, ui.Untrack(st.Cursor)), len(full))
					// Ensure `/` lands on a clean line start so ShouldTriggerSlashAt is guaranteed true
					lineStart := strings.LastIndexByte(full[:cursor], '\n') + 1
					injectStr := "/"
					slashStart := cursor
					if strings.TrimSpace(full[lineStart:cursor]) != "" {
						injectStr = "\n/"
						slashStart = cursor + 1
					}
					entry.toolbarSlashStart = cursor
					entry.toolbarSlashLen = len(injectStr)
					entry.toolbarSlashActive = true
					st.Insert(injectStr)
					entry.syncedText = st.Buffer.String()
					entry.lastCompletionVer = st.Buffer.Version()
					st.ShowCompletions(slashStart, buildSlashItems())
				}
			}
			v.pendingFocusLiveKey = ""
			v.pendingFocusCursorEnd = false
			v.pendingFocusSelStart = 0
			v.pendingFocusSelEnd = 0
			v.pendingFocusGlobalSelStart = -1
			v.pendingFocusGlobalSelEnd = -1
			v.pendingInjectSlash = false
		}
		// Generous clickable blank canvas zone beneath empty prose / tail editor so clicking below line 1 focuses prose.
		if !readOnly && (isTail || strings.TrimSpace(curBuf) == "") {
			blankMinH := float32(tok.Spacing48) * 2
			if isTail && !v.MobileCompact {
				blankMinH = float32(tok.Spacing48) * 4
			}
			blankBox := ui.Box().Key("live-md-blank-focus:" + key).
				Style(
					style.Width(style.Fill),
					style.MinHeight(blankMinH),
					style.Cursor(style.CursorText),
				).
				OnClick(func() {
					n := len(st.Buffer.String())
					st.Select(n, n)
					v.lastFocusedLiveKey = key
					entry.wasFocused = true
					edEl.Focus(ui.FocusOptions{PreventScroll: true})
				})
			if v.OnIngestDroppedFile != nil {
				dropStepID := stepID
				blankBox.OnFileDrop(func(dropped []string) {
					for _, p := range dropped {
						if strings.TrimSpace(p) != "" {
							v.OnIngestDroppedFile(dropStepID, p)
						}
					}
				})
			}
		}
		// Mobile Scheme A: Silky animated inline Tufte accordion note directly beneath the paragraph (zero heavy chrome).
		if v.MobileCompact && strings.Contains(curBuf, "[^") && v.Doc != nil {
			if mbDocFN := v.parsedFootnotes(); mbDocFN != nil {
				v.renderMobileInlineFootnotes(tok, key, curBuf, mbDocFN)
			}
		}
	})
}

func (v *View) renderMobileInlineFootnotes(tok theme.Tokens, key, curBuf string, docFN *FootnoteDoc) {
	if v == nil || docFN == nil {
		return
	}
	var ids []string
	seen := map[string]bool{}
	for pos := 0; pos <= len(curBuf); {
		nl := strings.IndexByte(curBuf[pos:], '\n')
		lnEnd := len(curBuf)
		nextPos := len(curBuf) + 1
		if nl >= 0 {
			lnEnd = pos + nl
			nextPos = lnEnd + 1
		}
		lnTxt := curBuf[pos:lnEnd]
		if strings.Contains(lnTxt, "[^") && reFootnoteDefLine.FindStringIndex(lnTxt) == nil {
			for _, fm := range reMDFootnoteRef.FindAllStringSubmatchIndex(lnTxt, -1) {
				if fm[1] < len(lnTxt) && lnTxt[fm[1]] == ':' {
					continue
				}
				fid := strings.TrimSpace(lnTxt[fm[2]:fm[3]])
				if fid != "" && !seen[fid] {
					seen[fid] = true
					ids = append(ids, fid)
				}
			}
		}
		pos = nextPos
	}
	if len(ids) == 0 {
		return
	}
	for _, fid := range ids {
		fn := docFN.ByID[fid]
		if fn == nil || !v.MobileInlineFootnoteExpanded(fn.ID) {
			continue
		}
		inner := ui.Row().Key("mb-fn-card:"+key+":"+fn.ID).Style(style.Width(style.Fill), style.Margin(float32(tok.Spacing4), 0, float32(tok.Spacing4), 0), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Overflow(style.Clip), theme.MobileInlineAccordionTransition())

		inner.Children(func() {
			ui.Box().Style(style.Width(2), style.Height(style.Fill), style.Background(tok.Accent.Alpha(0.75)))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Textf("%d", fn.Number).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.NoShrink(true))
					ui.Text(firstNonEmpty(strings.TrimSpace(fn.Body), "暂无批注内容")).
						Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				})
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
					if !v.ReadOnly && v.Can(PermDocumentEdit) {
						editBtn := ui.ButtonBase().Key("mb-fn-edit:"+key+":"+fn.ID).
							Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Label("编辑批注")
						editBtn.Children(func() {
							ui.Text("编辑").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
						})
						editBtn.OnClick(func() {
							v.OpenMobileFootnoteSheet(fn.ID)
							mygo.Haptics.Selection()
						})
					}
					foldBtn := ui.ButtonBase().Key("mb-fn-fold:"+key+":"+fn.ID).
						Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Label("收起批注")
					foldBtn.Children(func() {
						ui.Text("收起").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					})
					foldBtn.OnClick(func() {
						v.mobileExpandedFootnotes[fn.ID] = false
						mygo.Haptics.Light()
					})
				})
			})
		})
	}
}

func slashCompletionKind(si SlashCommandItem) editor.CompletionKind {
	switch si.Kind {
	case "plate":
		return editor.CompletionModule
	case "group_table", "param_table", "data_table":
		return editor.CompletionField
	case "calculator":
		return editor.CompletionFunction
	case "timer":
		return editor.CompletionConstant
	case "checklist":
		return editor.CompletionKeyword
	case "image", "figure", "attachment":
		return editor.CompletionType
	default:
		return editor.CompletionSnippet
	}
}

func completionIconForItem(it editor.Completion) *ui.SVG {
	slash := strings.TrimSpace(it.Detail)
	switch slash {
	case "/plate":
		return lucide.Grid2x2()
	case "/group":
		return lucide.Table2()
	case "/param":
		return lucide.SlidersHorizontal()
	case "/table":
		return lucide.TableProperties()
	case "/calc":
		return lucide.Calculator()
	case "/timer":
		return lucide.Timer()
	case "/check":
		return lucide.ListChecks()
	case "/image":
		return lucide.Image()
	case "/figure":
		return lucide.Shapes()
	case "/file":
		return lucide.Paperclip()
	case "/subflow":
		return lucide.GitBranch()
	case "/prose":
		return lucide.FileText()
	case "/note":
		return lucide.PenLine()
	}
	if strings.HasPrefix(slash, "/step") {
		return lucide.Layers()
	}
	if strings.HasPrefix(it.Detail, "样本") {
		return lucide.Snowflake()
	}
	if strings.HasPrefix(it.Detail, "试剂") {
		return lucide.FlaskConical()
	}
	switch it.Detail {
	case "孔板":
		return lucide.Grid2x2()
	case "计算器":
		return lucide.Calculator()
	case "参数表":
		return lucide.SlidersHorizontal()
	case "分组", "分组表", "实验分组":
		return lucide.Table2()
	case "步骤", "步骤引用":
		return lucide.Layers()
	case "实验文档", "实验库文件":
		return lucide.FileText()
	}
	if strings.HasPrefix(it.Label, "@") {
		return lucide.Link2()
	}
	return lucide.Sparkles()
}

// renderStyledCompletionMenu renders a clean TopInspo / Notion / Linear-inspired command
// dropdown for `/`, `@`, `{@`, and `[[` completions.
// UI-18: For `/` component commands, uses a crisp 2-column visual picker (compact list on left,
// live GPU vector wireframe mini-preview on right — zero verbose text walls!).
func (v *View) renderStyledCompletionMenu(panel ui.Element, m *editor.CompletionMenu) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	tok := theme.GetTokens(t)
	dark := t != nil && t.Dark
	items := m.Items()
	if len(items) == 0 {
		return
	}
	borderCol := tok.Border
	if dark {
		borderCol = tok.BorderStrong
	}
	isSlashMenu := strings.HasPrefix(strings.TrimSpace(items[0].Detail), "/")
	headerTitle := "插入科研组件"
	if strings.HasPrefix(items[0].Label, "@") {
		headerTitle = "引用试剂、组件或文档"
	} else if items[0].Detail == "实验库文件" || items[0].Detail == "实验文档" {
		headerTitle = "引用实验库文件"
	}

	panelW := float32(tok.Spacing48) * 6.8
	if isSlashMenu && !v.MobileCompact {
		panelW = float32(tok.Spacing48) * 9.2
	}
	if v.MobileCompact {
		if winW := c.Size().Peek().Width; winW > 32 && panelW > winW-24 {
			panelW = winW - 24
		}
	}
	panelMaxH := float32(tok.Spacing48) * 7.2
	listMaxH := float32(tok.Spacing48) * 5.8
	if isSlashMenu && !v.MobileCompact {
		panelMaxH = float32(tok.Spacing48) * 9.2
		listMaxH = float32(tok.Spacing48) * 7.5
	}
	panel.Style(
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(borderCol),
		style.Radius(float32(tok.PanelRadius)),
		style.Shadow(style.BoxShadow{X: 0, Y: float32(tok.Spacing8), Blur: float32(tok.Spacing24), Spread: 0, Color: tok.ShadowColor}),
		style.Padding(float32(tok.Spacing4)),
		style.Width(panelW),
		style.MaxHeight(panelMaxH),
	)

	selSig := m.Selected()
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		// Micro-header with keyboard affordance hints (desktop only)
		ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
			ui.Text(headerTitle).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			if !v.MobileCompact {
				ui.Spacer()
				ui.Text("↑↓ · Enter").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border.Alpha(0.55)), style.Margin(0, 0, float32(tok.Spacing4), 0))

		renderList := func() {
			ui.ScrollView().Key("slash-rows").Style(style.Width(style.Fill), style.MaxHeight(listMaxH)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
					for i, it := range items {
						if i >= 40 {
							break
						}
						i, it := i, it
						isSel := func() bool { return selSig.Get() == i }
						rowAttrs := []style.Attr{
							style.Width(style.Fill),
							style.Padding(float32(tok.Spacing4)*1.25, float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.When(isSel, style.Background(tok.AccentSoftBg)),
							style.When(func() bool { return !isSel() }, style.Hover(style.Background(tok.SelectedRow))),
						}
						if v.MobileCompact {
							rowAttrs = append(rowAttrs, style.MinHeight(float32(tok.Spacing48)))
						}
						row := m.Item(i).Style(rowAttrs...)
						// Commit selection on PointerPress before editor blur posts popup close.
						row.OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind == ui.PointerPress && ev.Button == 0 {
								m.Choose(i)
							}
						})
						row.Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Row().Style(
									style.Width(float32(tok.Spacing24)),
									style.Height(float32(tok.Spacing24)),
									style.Align(style.Center),
									style.Justify(style.Center),
									style.Radius(float32(tok.ControlRadius)),
									style.Background(func() style.Color {
										if isSel() {
											return tok.Surface
										}
										return tok.Elevated
									}),
									style.BorderWidth(1),
									style.BorderColor(tok.Border.Alpha(0.65)),
									style.NoShrink(true),
								).Children(func() {
									ui.Icon(completionIconForItem(it)).Style(
										style.Width(float32(tok.Spacing12)+2),
										style.Height(float32(tok.Spacing12)+2),
										style.TextColor(func() style.Color {
											if isSel() {
												return tok.Accent
											}
											return tok.TextMuted
										}),
									)
								})
								ui.Text(it.Label).Style(
									style.FontSize(float32(tok.TextData)),
									style.FontWeight(style.Bold),
									style.TextColor(func() style.Color {
										if isSel() {
											return tok.Accent
										}
										return tok.Text
									}),
									style.SingleLine(true),
									style.Ellipsis("…"),
									style.Grow(1),
									style.MinWidth(0),
								)
								if it.Detail != "" {
									ui.Row().Style(
										style.Padding(float32(tok.Spacing4)*0.3, float32(tok.Spacing8)*0.65),
										style.Radius(float32(tok.ControlRadius)),
										style.Background(func() style.Color {
											if isSel() {
												return tok.Accent.Alpha(0.14)
											}
											return tok.Elevated
										}),
										style.NoShrink(true),
									).Children(func() {
										ui.Text(it.Detail).Style(
											style.FontSize(float32(tok.TextMeta)),
											style.TextColor(func() style.Color {
												if isSel() {
													return tok.Accent
												}
												return tok.TextMuted
											}),
											style.FontFeatures("tnum"),
											style.SingleLine(true),
										)
									})
								}
							})
						})
					}
				})
			})
			if len(items) > 8 {
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8), 0, float32(tok.Spacing8)), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
					ui.Textf("共 %d 项 · 滚动或 ↑↓ 浏览全部", len(items)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
				})
			}
		}

		if !isSlashMenu || v.MobileCompact {
			renderList()
			return
		}

		ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(renderList)
			ui.Box().Style(style.Width(1), style.Background(tok.Border.Alpha(0.55)))
			ui.Dynamic(func() {
				selIdx := selSig.Get()
				if selIdx < 0 || selIdx >= len(items) {
					selIdx = 0
				}
				activeItem := items[selIdx]
				ui.Column().Style(style.Width(float32(tok.Spacing48)*3.8), style.NoShrink(true), style.Padding(float32(tok.Spacing8)), style.Gap(float32(tok.Spacing8)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					renderSlashVisualPreview(tok, activeItem)
					ui.Text(activeItem.Label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
					if activeItem.Documentation != "" {
						ui.Text(activeItem.Documentation).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					}
				})
			})
		})
	})
}

// renderSlashVisualPreview draws a crisp GPU vector wireframe miniature of each scientific component
// so users recognize `/plate`, `/calc`, `/timer`, `/group`, `/table`, `/param`, `/image`, `/figure`
// instantaneously without reading paragraphs.
func renderSlashVisualPreview(tok theme.Tokens, it editor.Completion) {
	slash := strings.TrimSpace(it.Detail)
	box := ui.Box().Key("slash-prev:"+slash).
		Style(style.Width(float32(tok.Spacing48)*3.2), style.Height(float32(tok.Spacing48)*2.0), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.75)))
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		pad := float32(10)
		ix, iy := r.X+pad, r.Y+pad
		iw, ih := r.W-pad*2, r.H-pad*2
		mutedBar := tok.TextMuted.Alpha(0.24)
		accentSoft := tok.Accent.Alpha(0.24)
		switch slash {
		case "/plate":
			// 4x3 well plate miniature with color-coded experimental groups
			cols, rows := 4, 3
			cellW := iw / float32(cols)
			cellH := ih / float32(rows)
			rad := min(cellW, cellH) * 0.34
			rowCols := []style.Color{tok.Accent, tok.Success, tok.Warning}
			for rr := 0; rr < rows; rr++ {
				for cc := 0; cc < cols; cc++ {
					cx := ix + (float32(cc)+0.5)*cellW
					cy := iy + (float32(rr)+0.5)*cellH
					col := rowCols[rr%len(rowCols)]
					if cc == cols-1 {
						col = mutedBar
					}
					p.Fill(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, col.Alpha(0.78), rad)
				}
			}
		case "/group":
			// 3 color-coded experimental group rows
			rowCols := []style.Color{tok.Accent, tok.Success, tok.Warning}
			rh := (ih - 8) / 3
			for rr := 0; rr < 3; rr++ {
				y := iy + float32(rr)*(rh+4)
				p.Fill(ui.Rect{X: ix, Y: y, W: 6, H: rh}, rowCols[rr], 3)
				p.Fill(ui.Rect{X: ix + 12, Y: y + 3, W: iw * 0.44, H: rh - 6}, mutedBar, 3)
				p.Fill(ui.Rect{X: ix + iw*0.64, Y: y + 3, W: iw * 0.34, H: rh - 6}, accentSoft, 3)
			}
		case "/calc":
			// Centered fraction equation + highlighted result pill
			p.Fill(ui.Rect{X: ix + 6, Y: iy + 8, W: iw * 0.42, H: 8}, mutedBar, 3)
			p.Fill(ui.Rect{X: ix + 4, Y: iy + 20, W: iw * 0.46, H: 2}, tok.TextMuted.Alpha(0.55), 1)
			p.Fill(ui.Rect{X: ix + 14, Y: iy + 26, W: iw * 0.28, H: 8}, mutedBar, 3)
			p.Fill(ui.Rect{X: ix + iw*0.58, Y: iy + 12, W: iw * 0.38, H: 18}, tok.Accent.Alpha(0.22), 5)
			p.Fill(ui.Rect{X: ix + iw*0.64, Y: iy + 18, W: iw * 0.26, H: 6}, tok.Accent, 3)
			// Bottom 2 input lines
			p.Fill(ui.Rect{X: ix, Y: iy + ih - 18, W: iw * 0.44, H: 8}, mutedBar, 3)
			p.Fill(ui.Rect{X: ix + iw*0.52, Y: iy + ih - 18, W: iw * 0.48, H: 8}, mutedBar, 3)
		case "/timer":
			// Sleek compact timer strip + countdown digits bar + play pill
			cy := iy + ih*0.32
			p.Fill(ui.Rect{X: ix, Y: cy, W: iw, H: 28}, tok.Surface, 6)
			p.Fill(ui.Rect{X: ix + 8, Y: cy + 8, W: 12, H: 12}, tok.Accent, 6)
			p.Fill(ui.Rect{X: ix + 26, Y: cy + 9, W: iw * 0.36, H: 10}, tok.Accent.Alpha(0.72), 3)
			p.Fill(ui.Rect{X: ix + iw - 28, Y: cy + 6, W: 20, H: 16}, tok.Accent.Alpha(0.22), 4)
		case "/table":
			// 3x3 data matrix with shaded header row
			p.Fill(ui.Rect{X: ix, Y: iy, W: iw, H: 14}, accentSoft, 3)
			for rr := 0; rr < 3; rr++ {
				y := iy + 18 + float32(rr)*16
				for cc := 0; cc < 3; cc++ {
					cw := (iw - 8) / 3
					p.Fill(ui.Rect{X: ix + float32(cc)*(cw+4), Y: y, W: cw, H: 10}, mutedBar, 2)
				}
			}
		case "/param":
			// Compact 2-column key-value parameter strip
			for rr := 0; rr < 3; rr++ {
				y := iy + float32(rr)*20 + 6
				p.Fill(ui.Rect{X: ix, Y: y, W: iw * 0.34, H: 10}, mutedBar, 3)
				p.Fill(ui.Rect{X: ix + iw*0.42, Y: y, W: iw * 0.56, H: 10}, accentSoft, 3)
			}
		default:
			// Framed image / schematic diagram thumbnail
			p.Fill(ui.Rect{X: ix + 6, Y: iy + 4, W: iw - 12, H: ih - 8}, tok.Surface, 6)
			p.Fill(ui.Rect{X: ix + 16, Y: iy + 14, W: 14, H: 14}, tok.Accent.Alpha(0.65), 7)
			p.Fill(ui.Rect{X: ix + 14, Y: iy + ih - 24, W: iw - 28, H: 12}, tok.Success.Alpha(0.32), 4)
		}
	})
}

func (v *View) focusRelationTarget(objectID, subTarget string) {
	if objectID == "" || v.Doc == nil {
		return
	}
	if p, _ := v.findPlate(objectID); p != nil {
		if subTarget != "" {
			v.SetPlateSelection(p.ID, []string{strings.ToUpper(subTarget)})
		}
		v.ScrollToModuleID = p.ID
		return
	}
	flat, _ := flattenModules(v.Doc.Modules)
	for _, m := range flat {
		if m.ID == objectID {
			if m.Kind == "step" {
				v.ScrollToStepID = m.ID
			} else {
				v.ScrollToModuleID = m.ID
			}
			return
		}
		if m.Kind == "group_table" {
			for _, g := range v.Doc.GroupList() {
				if g.ID == objectID {
					v.ScrollToModuleID = m.ID
					return
				}
			}
		}
	}
	if stTree := ParseStepTree(v.Doc.Source, v.Doc); stTree != nil {
		for _, sn := range stTree.Flat {
			if sn.ID == objectID {
				v.ScrollToStepID = sn.ID
				return
			}
		}
	}
}

func sanitizeInlineMentionLabel(s string) string {
	s = strings.TrimSpace(s)
	repl := strings.NewReplacer("[", "(", "]", ")", "\r", " ", "\n", " ")
	return strings.TrimSpace(repl.Replace(s))
}

func (v *View) buildRelationTargetCompletions(alreadyInBraces bool) []editor.Completion {
	if alreadyInBraces {
		if v.Doc == nil {
			return nil
		}
		var out []editor.Completion
		flat, _ := flattenModules(v.Doc.Modules)
		for _, m := range flat {
			switch m.Kind {
			case "plate":
				title := firstNonEmpty(textValue(m.Data, "title"), m.ID)
				out = append(out, editor.Completion{
					Label:      "@" + title,
					Detail:     "孔板",
					Kind:       editor.CompletionModule,
					Insert:     "@" + m.ID,
					FilterText: "@" + m.ID + " " + title + " 孔板",
				})
				var p *Plate
				if m.Plate != nil {
					p = m.Plate
				} else if parsed, err := plateFromData(m.Data); err == nil {
					cp := parsed
					p = &cp
				}
				if p != nil {
					lblMap := PlateGroupLabelMap(v.Doc)
					for well, gid := range p.WellGroups() {
						gLbl := firstNonEmpty(lblMap[gid], gid)
						out = append(out, editor.Completion{
							Label:      fmt.Sprintf("@%s · %s", title, well),
							Detail:     gLbl,
							Kind:       editor.CompletionField,
							Insert:     "@" + m.ID + ":" + well,
							FilterText: "@" + m.ID + ":" + well + " " + title + " " + well + " " + gLbl,
						})
					}
				}
			case "calculator":
				title := firstNonEmpty(textValue(m.Data, "title"), "计算器")
				out = append(out, editor.Completion{
					Label:      "@" + title,
					Detail:     "计算器",
					Kind:       editor.CompletionFunction,
					Insert:     "@" + m.ID,
					FilterText: "@" + m.ID + " " + title + " 计算器",
				})
			case "step":
				title := firstNonEmpty(textValue(m.Data, "title"), m.ID)
				out = append(out, editor.Completion{
					Label:      "@步骤 · " + title,
					Detail:     "步骤",
					Kind:       editor.CompletionFunction,
					Insert:     "@" + m.ID,
					FilterText: "@" + m.ID + " " + title + " 步骤",
				})
			}
		}
		for _, g := range v.Doc.GroupList() {
			name := firstNonEmpty(g.Name, g.ID)
			out = append(out, editor.Completion{
				Label:      "@" + name,
				Detail:     "实验分组",
				Kind:       editor.CompletionVariable,
				Insert:     "@" + g.ID,
				FilterText: "@" + g.ID + " " + name + " 分组",
			})
		}
		if stTree := ParseStepTree(v.Doc.Source, v.Doc); stTree != nil {
			for _, sn := range stTree.Flat {
				if sn.SourceKind != "heading" {
					continue
				}
				out = append(out, editor.Completion{
					Label:      fmt.Sprintf("@步骤 %s · %s", sn.Number, sn.Title),
					Detail:     "步骤引用",
					Kind:       editor.CompletionFunction,
					Insert:     "@" + sn.ID,
					FilterText: "@" + sn.ID + " " + sn.Title + " " + sn.Number + " 步骤",
				})
			}
		}
		return out
	}

	// Option A: Lightweight standalone `@` entity mention popup (reagents -> doc objects -> vault docs)
	var out []editor.Completion
	seenPantry := map[string]bool{}
	for _, pm := range v.PantryCompletionItems {
		name := sanitizeInlineMentionLabel(pm.Name)
		code := firstNonEmpty(pm.LabelCode, pm.ID, name)
		if name == "" || code == "" || seenPantry[code] {
			continue
		}
		seenPantry[code] = true
		tag := "试剂"
		kind := editor.CompletionConstant
		if pm.ItemType == "biosample" {
			tag = "样本"
			kind = editor.CompletionType
		}
		switch pm.Status {
		case "expired":
			tag += " · 已过期"
		case "near_expiry":
			tag += " · 临期"
		case "exhausted":
			tag += " · 已耗尽"
		}
		out = append(out, editor.Completion{
			Label:      "@" + name,
			Detail:     tag,
			Kind:       kind,
			Insert:     fmt.Sprintf("[@%s](asterlab://pantry?code=%s)", name, url.QueryEscape(code)),
			FilterText: "@" + name + " " + pm.LabelCode + " " + pm.Location + " " + tag,
		})
	}

	if v.Doc != nil {
		flat, _ := flattenModules(v.Doc.Modules)
		for _, m := range flat {
			var detail string
			var kind editor.CompletionKind
			var fallbackTitle string
			switch m.Kind {
			case "plate":
				detail, kind, fallbackTitle = "孔板", editor.CompletionModule, "孔板"
			case "calculator":
				detail, kind, fallbackTitle = "计算器", editor.CompletionFunction, "计算器"
			case "param_table":
				detail, kind, fallbackTitle = "参数表", editor.CompletionField, "参数表"
			case "group_table":
				detail, kind, fallbackTitle = "分组表", editor.CompletionField, "实验分组"
			case "data_table":
				detail, kind, fallbackTitle = "数据表", editor.CompletionField, "数据记录表"
			default:
				continue
			}
			title := sanitizeInlineMentionLabel(firstNonEmpty(textValue(m.Data, "title"), fallbackTitle, m.ID))
			out = append(out, editor.Completion{
				Label:      "@" + title,
				Detail:     detail,
				Kind:       kind,
				Insert:     fmt.Sprintf("[@%s](#%s)", title, m.ID),
				FilterText: "@" + title + " " + m.ID + " " + detail,
			})
		}
		for _, g := range v.Doc.GroupList() {
			name := sanitizeInlineMentionLabel(firstNonEmpty(g.Name, g.ID))
			if name == "" {
				continue
			}
			out = append(out, editor.Completion{
				Label:      "@" + name,
				Detail:     "分组",
				Kind:       editor.CompletionVariable,
				Insert:     fmt.Sprintf("[@%s](#%s)", name, g.ID),
				FilterText: "@" + name + " " + g.ID + " 实验分组",
			})
		}
		if stTree := ParseStepTree(v.Doc.Source, v.Doc); stTree != nil {
			for _, sn := range stTree.Flat {
				title := sanitizeInlineMentionLabel(firstNonEmpty(sn.Title, sn.ID))
				if title == "" {
					continue
				}
				lbl := fmt.Sprintf("步骤 %s · %s", sn.Number, title)
				if sn.Number == "" {
					lbl = "步骤 · " + title
				}
				out = append(out, editor.Completion{
					Label:      "@" + lbl,
					Detail:     "步骤",
					Kind:       editor.CompletionFunction,
					Insert:     fmt.Sprintf("[@%s](#%s)", lbl, sn.ID),
					FilterText: "@" + lbl + " " + sn.ID + " " + title + " 步骤",
				})
			}
		}
	}

	for _, tgt := range v.VaultCompletionTargets {
		tgt = strings.TrimSpace(tgt)
		if tgt == "" {
			continue
		}
		base := strings.TrimSuffix(filepath.Base(tgt), filepath.Ext(tgt))
		insert := "[[" + tgt + "|" + base + "]]"
		if strings.TrimSuffix(tgt, filepath.Ext(tgt)) == base {
			insert = "[[" + tgt + "]]"
		}
		out = append(out, editor.Completion{
			Label:      "@" + base,
			Detail:     "实验文档",
			Kind:       editor.CompletionSnippet,
			Insert:     insert,
			FilterText: "@" + base + " " + tgt + " 实验文档",
		})
	}
	return out
}

func isAtTriggerBoundaryRune(r rune) bool {
	if unicode.IsSpace(r) || unicode.Is(unicode.Han, r) {
		return true
	}
	switch r {
	case '(', '[', ']', '{', ')', ',', ':', ';', '+', '=', '/', '>', '|', '•', '—', '–', '·', '，', '、', '：', '；', '（', '【', '「', '『', '《', '》', '。', '！', '？', '“', '”', '‘', '’':
		return true
	}
	return false
}

func findRelationAtTrigger(text string, cursor int) (atPos int, alreadyInBraces bool, ok bool) {
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(text) {
		cursor = len(text)
	}
	lineStart := strings.LastIndexByte(text[:cursor], '\n') + 1
	before := text[lineStart:cursor]
	// Case 1: Inside `{@ ...` (backward compatible for attach/plate relations)
	openBrace := strings.LastIndexByte(before, '{')
	closeBrace := strings.LastIndexByte(before, '}')
	if openBrace >= 0 && closeBrace <= openBrace {
		if atIdx := strings.LastIndexByte(before[openBrace:], '@'); atIdx >= 0 {
			absAt := lineStart + openBrace + atIdx
			tail := text[absAt+1 : cursor]
			if !strings.ContainsAny(tail, " \t}") {
				return absAt, true, true
			}
		}
	}
	// Case 2: Zero-brace standalone `@` (start of line, punctuation, whitespace, or CJK character; NEVER `#@` or email!)
	atIdx := strings.LastIndexByte(before, '@')
	if atIdx < 0 {
		return 0, false, false
	}
	if atIdx > 0 {
		prevRune, _ := utf8.DecodeLastRuneInString(before[:atIdx])
		if !isAtTriggerBoundaryRune(prevRune) {
			return 0, false, false
		}
	}
	absAt := lineStart + atIdx
	tail := text[absAt+1 : cursor]
	if strings.ContainsAny(tail, " \t}\n])") {
		return 0, false, false
	}
	return absAt, false, true
}

func findWikiTrigger(text string, cursor int) (int, bool) {
	lineStart := strings.LastIndexByte(text[:cursor], '\n') + 1
	before := text[lineStart:cursor]
	open := strings.LastIndex(before, "[[")
	close := strings.LastIndex(before, "]]")
	if open < 0 || close > open {
		return 0, false
	}
	return lineStart + open, true
}

var reSlashSentinel = regexp.MustCompile(`__ASTER_SLASH__([^|]+)\|([^|]*)\|(.*?)__`)

func slashItemPriority(si SlashCommandItem) int {
	switch strings.TrimSpace(si.Slash) {
	case "/step":
		return 0
	case "/plate":
		return 1
	case "/group":
		return 2
	case "/table":
		return 3
	case "/calc":
		return 4
	case "/timer":
		return 5
	case "/param":
		return 6
	case "/image":
		return 7
	case "/figure":
		return 8
	default:
		if si.CommandID == "step.create" {
			return 0
		}
		if si.CommandID == "plate.create" {
			return 1
		}
		return 20
	}
}

func (v *View) effectiveSlashItems() []SlashCommandItem {
	hasStep := false
	for _, si := range v.SlashItems {
		if si.CommandID == "step.create" || strings.TrimSpace(si.Slash) == "/step" {
			hasStep = true
			break
		}
	}
	out := make([]SlashCommandItem, 0, len(v.SlashItems)+1)
	if !hasStep {
		out = append(out, DefaultStepSlashItem())
	}
	out = append(out, v.SlashItems...)
	// Stable partition: keep core high-frequency primitives (/step, /plate, /group, /table, /calc, /timer...)
	// right at the top so 孔板 is never hidden below the fold.
	for i := 1; i < len(out); i++ {
		cur := out[i]
		curP := slashItemPriority(cur)
		j := i - 1
		for j >= 0 && slashItemPriority(out[j]) > curP {
			out[j+1] = out[j]
			j--
		}
		out[j+1] = cur
	}
	return out
}

func (v *View) buildSlashCompletions() []editor.Completion {
	srcItems := v.effectiveSlashItems()
	items := make([]editor.Completion, 0, len(srcItems))
	for _, si := range srcItems {
		filterSlash := si.Slash
		if !strings.Contains(filterSlash, "/") {
			filterSlash = "/" + filterSlash
		}
		items = append(items, editor.Completion{
			Label:         si.Label,
			Detail:        si.Slash,
			Kind:          slashCompletionKind(si),
			Insert:        "__ASTER_SLASH__" + si.CommandID + "|" + si.Kind + "|" + si.Preset + "__",
			FilterText:    filterSlash + " " + si.Label + " " + si.SearchTerms,
			Documentation: si.Detail,
		})
	}
	return items
}

func extractSlashSentinel(text string, items []SlashCommandItem) (cleaned string, chosen SlashCommandItem, slashPos int, ok bool) {
	m := reSlashSentinel.FindStringSubmatchIndex(text)
	if m == nil {
		return text, SlashCommandItem{}, 0, false
	}
	cmdID := text[m[2]:m[3]]
	kind := text[m[4]:m[5]]
	preset := text[m[6]:m[7]]
	slashPos = m[0]
	// Defensively strip an orphaned lone `/` trigger directly preceding the sentinel on the same line.
	cutStart := m[0]
	if cutStart > 0 && text[cutStart-1] == '/' {
		if cutStart == 1 || text[cutStart-2] == '\n' || text[cutStart-2] == ' ' || text[cutStart-2] == '\t' {
			cutStart--
			slashPos = cutStart
		}
	}
	cleaned = text[:cutStart] + text[m[1]:]
	// Trim redundant trailing horizontal whitespace on the slash line
	cleaned = strings.TrimRightFunc(cleaned, func(r rune) bool { return unicode.IsSpace(r) && r != '\n' })
	for _, it := range items {
		if it.CommandID == cmdID && it.Kind == kind && it.Preset == preset {
			return cleaned, it, slashPos, true
		}
	}
	return cleaned, SlashCommandItem{CommandID: cmdID, Kind: kind, Preset: preset}, slashPos, true
}

// renderRelationHoverContent renders the unified scientific context card shared by
// Live Preview hover, Embed Card chip hover, and Plate well reverse inspection.
func (v *View) renderRelationHoverContent(tok theme.Tokens, rr ResolvedRelation) {
	c := ui.Current()
	t := c.Theme()
	dark := t != nil && t.Dark
	idxMap := plateGroupPaletteMap(v.Doc, nil)
	allRels := ResolveRelations(v.Doc)

	ui.Column().Style(style.Gap(float32(tok.Spacing8)), style.MaxWidth(float32(tok.Spacing48)*7)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Icon(lucide.Link2()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
			ui.Text(filepath.Base(rr.Asset)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
			if rr.Timepoint != "" {
				inlineBadge(rr.Timepoint)
			}
			if rr.FOV > 0 {
				inlineBadge(fmt.Sprintf("FOV %d", rr.FOV))
			}
		})
		for _, tc := range rr.Contexts {
			tc := tc
			ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing4))).Children(func() {
				if !tc.Valid {
					ui.Text(tc.Diagnostic).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning))
					return
				}
				title := tc.ObjectTitle
				if tc.SubTarget != "" {
					title += " · 孔 " + tc.SubTarget
				}
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if tc.GroupID != "" {
						ui.Box().
							Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(plateui.GroupColorIndexed(tc.GroupID, idxMap, dark)))
					}
					ui.Text(title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					ui.Spacer()
					if tc.Excluded {
						inlineBadge("异常孔", components.BadgeWarning)
					}
				})
				var details []string
				if tc.GroupName != "" {
					details = append(details, "组别: "+tc.GroupName)
				}
				if tc.WellRole != "" {
					details = append(details, "角色: "+tc.WellRole)
				}
				for k, val := range tc.Factors {
					details = append(details, k+"="+val)
				}
				if len(details) > 0 {
					ui.Text(strings.Join(details, " · ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				}
				if tc.SubTarget != "" {
					siblings := RelationsForTarget(allRels, tc.ObjectID, tc.SubTarget)
					ui.Textf("该孔已关联 %d 条实验图像/附件记录", len(siblings)).
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
				}
			})
		}
		if rr.Note != "" {
			ui.Text("备注: "+rr.Note).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
		if h, ok := labguide.LookupChemicalHazard(filepath.Base(rr.Asset)); ok {
			labguide.RenderNoticeInline(tok, formatHazardNoticeText(h))
		} else {
			for _, tc := range rr.Contexts {
				if h, ok := labguide.LookupChemicalHazard(tc.ObjectTitle); ok {
					labguide.RenderNoticeInline(tok, formatHazardNoticeText(h))
					break
				}
			}
		}
		if v.OnEnrichPantryReagent != nil {
			for _, tc := range rr.Contexts {
				if rInfo, ok := v.lookupReagentCapsule(tc.ObjectID); ok && reagentNeedsEnrich(rInfo) {
					key := firstNonEmpty(rInfo.ID, rInfo.LabelCode, tc.ObjectID)
					v.renderReagentEnrichGhostRow(tok, key)
					break
				}
			}
		}
	})
}

// OpenMobilePickerSheet opens the full-width bottom Sheet picker for "slash" (/) or "mention" (@).
func (v *View) OpenMobilePickerSheet(mode string) {
	if v == nil || v.ReadOnly || v.LabMode {
		return
	}
	if mode != "mention" {
		mode = "slash"
	}
	targetKey, ent := v.targetWritableLiveEntry()
	off := 0
	if ent != nil && ent.state != nil && ent.state.Buffer != nil {
		off = min(max(0, ent.state.Cursor()), len(ent.state.Buffer.String()))
	}
	v.openMobilePickerAt(targetKey, mode, off, off, false, "")
}

func (v *View) openMobilePickerAt(targetKey, mode string, replaceStart, replaceEnd int, inBraces bool, query string) {
	if mode != "mention" {
		mode = "slash"
	}
	v.mobilePickerMode = mode
	v.mobilePickerTargetKey = targetKey
	v.mobilePickerReplaceStart = replaceStart
	v.mobilePickerReplaceEnd = replaceEnd
	v.mobilePickerInBraces = inBraces
	v.mobilePickerQuery = query
	v.mobilePickerOpen = true
	if v.MobileCompact {
		mygo.Haptics.Selection()
	}
	v.invalidate()
}

func (v *View) renderMobilePickerSheet(tok theme.Tokens) {
	if v == nil {
		return
	}
	if !v.MobileCompact {
		v.mobilePickerOpen = false
		return
	}
	isMention := v.mobilePickerMode == "mention"
	title := "插入科学组件 (/)"
	searchPh := "搜索组件、步骤、表格或 / 命令…"
	if isMention {
		title = "引用试剂、组件或文档 (@)"
		searchPh = "搜索试剂、样本、孔板、步骤或文档…"
	}

	openSig := boolSignalFromPtr(v, "mb-picker-open", &v.mobilePickerOpen)
	querySig := stringSignalFromPtr(v, "mb-picker-query", &v.mobilePickerQuery)
	mobile.Sheet(openSig, mobile.SheetOptions{
		Detents:    []float32{0.62, 0.92},
		Background: tok.Surface,
		Label:      title,
	}, func() {
		ui.Column().Key("mb-picker-sheet:"+v.mobilePickerMode).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16), float32(tok.Spacing16), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ico := lucide.Plus()
				if isMention {
					ico = lucide.AtSign()
				}
				ui.Icon(ico).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
				ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				ui.ButtonBase().Key("mb-pk-close").
					Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing48)), style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Justify(style.Center)).
					Label("关闭选择器").
					Children(func() {
						ui.Icon(lucide.X()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.TextMuted))
					}).
					OnClick(func() {
						v.mobilePickerOpen = false
						openSig.Set(false)
						v.invalidate()
					})
			})

			ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(0, float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.Search()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
				tiQ := ui.TextInputBase(querySig).Placeholder(searchPh).Keyboard(ui.KeyboardSearch)
				tiQ.Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0), style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
			})

			ui.ScrollView().Key("mb-pk-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				ui.Dynamic(func() {
					q := strings.ToLower(strings.TrimSpace(querySig.Get()))
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						if !isMention {
							shown := 0
							for idx, si := range v.effectiveSlashItems() {
								if q != "" {
									hay := strings.ToLower(si.Label + " " + si.Slash + " " + si.Detail + " " + si.SearchTerms)
									if !strings.Contains(hay, q) {
										continue
									}
								}
								shown++
								si := si
								comp := editor.Completion{Label: si.Label, Detail: si.Slash}
								row := ui.ButtonBase().Key(fmt.Sprintf("mb-pk-slash:%d:%s", idx, si.CommandID)).
									Style(
										style.Width(style.Fill),
										style.MinHeight(float32(tok.Spacing48)),
										style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
										style.Radius(float32(tok.ControlRadius)),
										style.Background(tok.Elevated),
										style.BorderWidth(1),
										style.BorderColor(tok.Border.Alpha(0.65)),
										style.Pressed(style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.45))),
									).
									Label(si.Label)
								row.Children(func() {
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
										ui.Row().Style(style.Width(float32(tok.Spacing32)), style.Height(float32(tok.Spacing32)), style.Align(style.Center), style.Justify(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.75)), style.NoShrink(true)).Children(func() {
											ui.Icon(completionIconForItem(comp)).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
										})
										ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
											ui.Text(si.Label).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
											if si.Detail != "" {
												ui.Text(si.Detail).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
											}
										})
										if si.Slash != "" {
											ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.NoShrink(true)).Children(func() {
												ui.Text(si.Slash).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
											})
										}
									})
								})
								row.OnClick(func() {
									mygo.Haptics.Selection()
									v.applyMobileSlashSelection(si)
									v.mobilePickerOpen = false
									openSig.Set(false)
									v.invalidate()
								})
							}
							if shown == 0 {
								ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									ui.Text("未找到匹配的组件命令").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								})
							}
							return
						}

						items := v.buildRelationTargetCompletions(v.mobilePickerInBraces)
						shown := 0
						for idx, it := range items {
							if q != "" {
								hay := strings.ToLower(it.Label + " " + it.Detail + " " + it.FilterText)
								if !strings.Contains(hay, q) {
									continue
								}
							}
							shown++
							it := it
							row := ui.ButtonBase().Key(fmt.Sprintf("mb-pk-at:%d:%s", idx, it.Insert)).
								Style(
									style.Width(style.Fill),
									style.MinHeight(float32(tok.Spacing48)),
									style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
									style.Radius(float32(tok.ControlRadius)),
									style.Background(tok.Elevated),
									style.BorderWidth(1),
									style.BorderColor(tok.Border.Alpha(0.65)),
									style.Pressed(style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.45))),
								).
								Label(it.Label)
							row.Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
									ui.Row().Style(style.Width(float32(tok.Spacing32)), style.Height(float32(tok.Spacing32)), style.Align(style.Center), style.Justify(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.75)), style.NoShrink(true)).Children(func() {
										ui.Icon(completionIconForItem(it)).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
									})
									ui.Text(it.Label).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
									if it.Detail != "" {
										ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.NoShrink(true)).Children(func() {
											ui.Text(it.Detail).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
										})
									}
								})
							})
							row.OnClick(func() {
								mygo.Haptics.Selection()
								v.applyMobileMentionSelection(it)
								v.mobilePickerOpen = false
								openSig.Set(false)
								v.invalidate()
							})
						}
						if shown == 0 {
							ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
								ui.Text("未找到匹配的试剂、组件或文档").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							})
						}
					})
				})
			})
		})
	})
}

// ToggleHeadingRoleAtLine explicitly marks a standard Markdown `# / ## / ###` heading
// at absLineStart as `<!-- aster:step -->` (asStep=true) or `<!-- aster:section -->` (asStep=false).
func (v *View) ToggleHeadingRoleAtLine(absLineStart int, asStep bool) bool {
	if v == nil || v.Doc == nil || v.OnChange == nil {
		return false
	}
	nextSrc, err := coreasterdoc.ToggleHeadingRoleCommentInSource(v.Doc.Source, absLineStart, asStep)
	if err != nil {
		return false
	}
	v.OnChange(nextSrc)
	v.invalidate()
	return true
}

func (v *View) applyMobileSlashSelection(si SlashCommandItem) {
	if v == nil {
		return
	}
	insertAt := -1
	stepID := ""
	if v.liveEditors != nil {
		if ent := v.liveEditors[v.mobilePickerTargetKey]; ent != nil && ent.state != nil && ent.state.Buffer != nil && !ent.state.ReadOnly {
			stepID = ent.stepID
			bufStr := ent.state.Buffer.String()
			s := min(max(0, v.mobilePickerReplaceStart), len(bufStr))
			e := min(max(s, v.mobilePickerReplaceEnd), len(bufStr))
			if e > s {
				ent.state.Buffer.Edit(editor.Edit{Start: s, End: e, Text: ""})
				ent.state.Select(s, s)
				v.commitLiveEditorEntry(v.mobilePickerTargetKey, ent)
			}
			insertAt = ent.docOffset + s
		}
	}
	if v.OnExecuteSlash != nil {
		v.OnExecuteSlash(si, stepID, insertAt)
		return
	}
	if v.Doc != nil && v.OnChange != nil && si.CommandID == "step.create" {
		prevDoc := v.Doc
		if nextSrc, _, err := InsertNewHeadingStepInSource(v.Doc.Source, insertAt, ""); err == nil {
			v.RequestFocusNewStepBody(prevDoc, nextSrc, insertAt)
			v.OnChange(nextSrc)
		}
		return
	}
	if v.Doc != nil && v.OnChange != nil && si.Kind != "" {
		blk := DefaultStarterBlockWithPrefs(v.Doc, stepID, si.Kind, v.DefaultPlateFormat, v.DefaultExcessPct)
		if nextSrc, createdID, err := InsertTopLevelModuleInSource(v.Doc.Source, insertAt, blk); err == nil {
			nextSrc = v.RequestFocusAfterInsertedBlock(nextSrc, createdID, insertAt)
			v.OnChange(nextSrc)
		}
	}
}

func (v *View) applyMobileMentionSelection(it editor.Completion) {
	if v == nil || it.Insert == "" {
		return
	}
	if v.liveEditors != nil {
		targetKey := v.mobilePickerTargetKey
		ent := v.liveEditors[targetKey]
		if ent == nil {
			targetKey, ent = v.targetWritableLiveEntry()
		}
		if ent != nil && ent.state != nil && ent.state.Buffer != nil && !ent.state.ReadOnly {
			bufStr := ent.state.Buffer.String()
			s := min(max(0, v.mobilePickerReplaceStart), len(bufStr))
			e := min(max(s, v.mobilePickerReplaceEnd), len(bufStr))
			if targetKey != v.mobilePickerTargetKey {
				s = min(max(0, ent.state.Cursor()), len(bufStr))
				e = s
			}
			ent.state.Buffer.Edit(editor.Edit{Start: s, End: e, Text: it.Insert})
			nextCur := s + len(it.Insert)
			ent.state.Select(nextCur, nextCur)
			v.commitLiveEditorEntry(targetKey, ent)
			return
		}
	}
	if v.Doc != nil && v.OnChange != nil {
		src := v.Doc.Source
		insPos := len(src)
		if fnDoc := v.parsedFootnotes(); fnDoc != nil && fnDoc.TrailingDefStart >= 0 && fnDoc.TrailingDefStart < insPos {
			insPos = fnDoc.TrailingDefStart
		}
		if nextSrc, err := ReplaceByteRange(src, insPos, insPos, it.Insert); err == nil {
			v.OnChange(nextSrc)
		}
	}
}

func reagentNeedsEnrich(info ReagentCapsuleInfo) bool {
	hasIdentifier := strings.TrimSpace(info.CatalogNo) != "" || strings.TrimSpace(info.ProductURL) != ""
	if !hasIdentifier {
		return false
	}
	missingLoc := strings.TrimSpace(info.Location) == ""
	missingNotes := strings.TrimSpace(info.Notes) == ""
	missingSpec := info.InitialQty <= 0 && info.RemainingQty <= 0
	return missingLoc || missingNotes || missingSpec
}

func (v *View) isReagentEnrichBusy(codeOrID string) bool {
	if v == nil || v.reagentEnrichBusy == nil {
		return false
	}
	return v.reagentEnrichBusy[strings.TrimSpace(codeOrID)]
}

func (v *View) getReagentEnrichNotice(codeOrID string) string {
	if v == nil || v.reagentEnrichNotice == nil {
		return ""
	}
	return v.reagentEnrichNotice[strings.TrimSpace(codeOrID)]
}

func (v *View) triggerReagentEnrich(codeOrID string) {
	if v == nil || v.OnEnrichPantryReagent == nil {
		return
	}
	key := strings.TrimSpace(codeOrID)
	if key == "" {
		return
	}
	if v.reagentEnrichBusy == nil {
		v.reagentEnrichBusy = map[string]bool{}
	}
	if v.reagentEnrichNotice == nil {
		v.reagentEnrichNotice = map[string]string{}
	}
	if v.reagentEnrichBusy[key] {
		return
	}
	v.reagentEnrichBusy[key] = true
	v.reagentEnrichNotice[key] = ""
	v.invalidate()
	v.OnEnrichPantryReagent(key, func(_ ReagentCapsuleInfo, notice string, err error) {
		delete(v.reagentEnrichBusy, key)
		if err != nil {
			v.reagentEnrichNotice[key] = "补全未命中：" + err.Error()
		} else if strings.TrimSpace(notice) != "" {
			v.reagentEnrichNotice[key] = strings.TrimSpace(notice)
		} else {
			v.reagentEnrichNotice[key] = "已补全空白档案"
		}
		v.invalidate()
	})
}

func (v *View) renderReagentEnrichGhostRow(tok theme.Tokens, key string) {
	busy := v.isReagentEnrichBusy(key)
	notice := v.getReagentEnrichNotice(key)
	renderReagentEnrichActionRow(tok, key, busy, notice, func() {
		v.triggerReagentEnrich(key)
	})
}

func renderReagentEnrichActionRow(tok theme.Tokens, key string, busy bool, notice string, onClick func()) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(float32(tok.Spacing8))).Children(func() {
		if strings.TrimSpace(notice) != "" {
			ui.Text(notice).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		} else {
			ui.Spacer()
		}
		label := "✦ 补全档案"
		fg := tok.Accent
		if busy {
			label = "补全中…"
			fg = tok.TextMuted
		}
		btn := ui.ButtonBase().Key("hover-enrich-reagent-"+key).Label(label).
			Style(
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				style.Radius(float32(tok.PillRadius)),
				style.Background(tok.GhostHover),
				style.Align(style.Center),
				style.NoShrink(true),
			).
			OnClick(func() {
				if !busy && onClick != nil {
					onClick()
				}
			})
		btn.Children(func() {
			ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(fg), style.SingleLine(true))
		})
	})
}

func renderReagentHoverPreview(trigger ui.Element, tok theme.Tokens, info ReagentCapsuleInfo, fallbackName string, hooks *liveCalloutHooks) {
	components.PreviewCard(trigger, func(panel ui.Element) {
		panel.Style(
			style.Width(float32(tok.Spacing48)*5),
			style.Padding(float32(tok.Spacing12)),
			style.Radius(float32(tok.PanelRadius)),
			style.Background(tok.Surface),
			style.BorderWidth(1),
			style.BorderColor(tok.BorderSubtle),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			name := firstNonEmpty(info.Name, fallbackName, info.LabelCode)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.FlaskConical()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
				ui.Text(name).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
			})
			loc := strings.TrimSpace(info.Location)
			if loc != "" && info.BoxSlot != "" && !strings.Contains(loc, info.BoxSlot) {
				loc += " · " + info.BoxSlot
			} else if loc == "" && info.BoxSlot != "" {
				loc = info.BoxSlot
			}
			if loc != "" {
				ui.Text(loc).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			}
			if info.InitialQty > 0 || info.RemainingQty > 0 {
				ratio := 0.0
				if info.InitialQty > 0 {
					ratio = info.RemainingQty / info.InitialQty
				} else if info.RemainingQty > 0 {
					ratio = 1.0
				}
				if ratio < 0 {
					ratio = 0
				}
				if ratio > 1 {
					ratio = 1
				}
				barCol := tok.Accent
				switch info.Status {
				case "expired", "exhausted":
					barCol = tok.Danger
				case "near_expiry":
					barCol = tok.Warning
				default:
					if ratio <= 0.2 {
						barCol = tok.Warning
					}
				}
				unit := strings.TrimSpace(info.QtyUnit)
				qtyTxt := formatNumber(round4(info.RemainingQty))
				if unit != "" {
					qtyTxt += " " + unit
				}
				if info.InitialQty > 0 {
					qtyTxt += " / " + formatNumber(round4(info.InitialQty))
					if unit != "" {
						qtyTxt += " " + unit
					}
				}
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
					ui.Text("余量").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Text(qtyTxt).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.FontFeatures("tnum"))
				})
				ui.Box().Style(
					style.Width(style.Fill),
					style.Height(float32(tok.Spacing4)),
					style.Radius(float32(tok.PillRadius)),
					style.Background(tok.Elevated),
					style.Overflow(style.Clip),
				).Children(func() {
					ui.Box().Style(
						style.Width(style.Percent(float32(ratio*100))),
						style.Height(style.Fill),
						style.Radius(float32(tok.PillRadius)),
						style.Background(barCol),
					)
				})
			}
			if h, ok := lookupChemicalHazardForPreview(info, fallbackName); ok {
				labguide.RenderNoticeInline(tok, formatHazardNoticeText(h))
			}
			if hooks != nil && hooks.enrichReagent != nil && reagentNeedsEnrich(info) {
				key := firstNonEmpty(info.ID, info.LabelCode, fallbackName)
				busy := hooks.isEnriching != nil && hooks.isEnriching(key)
				notice := ""
				if hooks.enrichNotice != nil {
					notice = hooks.enrichNotice(key)
				}
				renderReagentEnrichActionRow(tok, key, busy, notice, func() {
					hooks.enrichReagent(key)
				})
			}
		})
	}, ui.PreviewCardOptions{
		Delay:      250 * time.Millisecond,
		CloseDelay: -1,
	})
}

func renderCageHoverPreview(trigger ui.Element, tok theme.Tokens, info CageHoverInfo) {
	components.PreviewCard(trigger, func(panel ui.Element) {
		panel.Style(
			style.Width(float32(tok.Spacing48)*5),
			style.Padding(float32(tok.Spacing12)),
			style.Radius(float32(tok.PanelRadius)),
			style.Background(tok.Surface),
			style.BorderWidth(1),
			style.BorderColor(tok.BorderSubtle),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(firstNonEmpty(info.Code, "笼位")).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true))
				if info.Count > 0 {
					ui.Text(fmt.Sprintf("%d 只", info.Count)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
				}
			})
			meta := strings.TrimSpace(info.Strain)
			if meta == "" {
				meta = strings.TrimSpace(info.Species)
			} else if strings.TrimSpace(info.Species) != "" && !strings.Contains(meta, info.Species) {
				meta = info.Species + " · " + meta
			}
			if meta != "" {
				ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			}
			if loc := strings.TrimSpace(info.Location); loc != "" {
				ui.Text(loc).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			}
			if info.LatestWeightG > 0 || len(info.WeightSpark) >= 2 {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(float32(tok.Spacing8))).Children(func() {
					if info.LatestWeightG > 0 {
						ui.Text(fmt.Sprintf("均重 %.1f g", info.LatestWeightG)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
					} else {
						ui.Text("体重趋势").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					}
					if len(info.WeightSpark) >= 2 {
						sparkVals := append([]float64(nil), info.WeightSpark...)
						spark := ui.Box().Style(
							style.Width(float32(tok.Spacing48)*1.8),
							style.Height(float32(tok.Spacing24)),
							style.NoShrink(true),
						)
						spark.Draw(func(p *ui.Painter, r ui.Rect) {
							minV, maxV := sparkVals[0], sparkVals[0]
							for _, v := range sparkVals[1:] {
								if v < minV {
									minV = v
								}
								if v > maxV {
									maxV = v
								}
							}
							span := maxV - minV
							if span <= 0 {
								span = 1
							}
							pad := float32(2)
							coords := make([][2]float32, len(sparkVals))
							for i, v := range sparkVals {
								fx := r.X + pad + float32(i)/float32(len(sparkVals)-1)*(r.W-pad*2)
								fy := r.Y + pad + (r.H-pad*2)*(1-float32((v-minV)/span))
								coords[i] = [2]float32{fx, fy}
							}
							p.StrokePolyline(coords, 1.5, tok.Accent)
							last := coords[len(coords)-1]
							drawCircleFilled(p, last[0], last[1], 2.5, tok.Accent)
						})
					}
				})
			}
		})
	}, ui.PreviewCardOptions{
		Delay:      250 * time.Millisecond,
		CloseDelay: -1,
	})
}

func collectLinkAndCageSemanticCues(buf string, activeLine int, focused bool) []inlineSemanticCue {
	if strings.TrimSpace(buf) == "" {
		return nil
	}
	rawLines := strings.Split(buf, "\n")
	var out []inlineSemanticCue
	offset := 0
	inFence := false
	fenceTicks := 0
	for lineIdx, lineText := range rawLines {
		lineStart := offset
		offset += len(lineText) + 1
		trimmed := strings.TrimSpace(lineText)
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
		if !strings.Contains(lineText, "[[") && !strings.Contains(lineText, "[@") && !strings.Contains(lineText, "://") && !strings.Contains(lineText, "mailto:") {
			continue
		}
		isActive := focused && lineIdx == activeLine
		var codeSpans [][]int
		if strings.IndexByte(lineText, '`') >= 0 {
			codeSpans = reMDCode.FindAllStringSubmatchIndex(lineText, -1)
		}
		inCodeSpan := func(pos int) bool {
			for _, cs := range codeSpans {
				if pos >= cs[0] && pos < cs[1] {
					return true
				}
			}
			return false
		}
		for _, wm := range scanLineWikiBrackets(lineText) {
			if inCodeSpan(wm.start) {
				continue
			}
			if wm.isEmbed {
				continue
			}
			target := strings.TrimSpace(lineText[wm.targetStart:wm.targetEnd])
			if target == "" {
				continue
			}
			disp := target
			if wm.aliasStart >= 0 && strings.TrimSpace(lineText[wm.aliasStart:wm.aliasEnd]) != "" {
				disp = strings.TrimSpace(lineText[wm.aliasStart:wm.aliasEnd])
			} else {
				disp = trimWikiNoteExt(target)
			}
			vStart, vEnd := -1, -1
			if isActive {
				vStart, vEnd = lineStart+wm.start, lineStart+wm.end
			}
			out = append(out, inlineSemanticCue{
				Kind:        inlineCueWikiLink,
				LineIdx:     lineIdx,
				Start:       lineStart + wm.start,
				End:         lineStart + wm.end,
				VisualStart: vStart,
				VisualEnd:   vEnd,
				Severity:    "ok",
				ReagentName: firstNonEmpty(disp, target),
				PantryCode:  target,
				LegacyToken: target,
			})
		}
		for _, m := range reMDInlineMention.FindAllStringSubmatchIndex(lineText, -1) {
			if inCodeSpan(m[0]) || (m[1] < len(lineText) && lineText[m[1]] == '{') {
				continue
			}
			rawLabel := strings.TrimSpace(lineText[m[2]:m[3]])
			href := strings.TrimSpace(lineText[m[4]:m[5]])
			if rawLabel == "" || href == "" {
				continue
			}
			var targetID string
			if strings.HasPrefix(href, "asterlab://vivarium?cage=") {
				rawCage := strings.TrimPrefix(href, "asterlab://vivarium?cage=")
				if dec, err := url.QueryUnescape(rawCage); err == nil && dec != "" {
					rawCage = dec
				}
				targetID = strings.TrimSpace(rawCage)
			} else if strings.HasPrefix(href, "#") {
				targetID = strings.TrimSpace(strings.TrimPrefix(href, "#"))
			}
			if targetID == "" {
				continue
			}
			vStart, vEnd := -1, -1
			if isActive {
				vStart, vEnd = lineStart+m[0], lineStart+m[1]
			}
			out = append(out, inlineSemanticCue{
				Kind:        inlineCueCage,
				LineIdx:     lineIdx,
				Start:       lineStart + m[0],
				End:         lineStart + m[1],
				VisualStart: vStart,
				VisualEnd:   vEnd,
				Severity:    "ok",
				ReagentName: rawLabel,
				PantryCode:  targetID,
				LegacyToken: rawLabel,
			})
		}
		if strings.Contains(lineText, "](") {
			for _, lm := range scanStandardHTTPLinks(lineText, inCodeSpan) {
				rawLabel := strings.TrimSpace(lineText[lm.LabelStart:lm.LabelEnd])
				href := strings.TrimSpace(lineText[lm.URLStart:lm.URLEnd])
				if rawLabel == "" || !isSafeExternalURL(href) {
					continue
				}
				vStart, vEnd := lineStart+lm.LabelStart, lineStart+lm.LabelEnd
				if isActive {
					vStart, vEnd = lineStart+lm.Start, lineStart+lm.End
				}
				out = append(out, inlineSemanticCue{
					Kind:        inlineCueExternalURL,
					LineIdx:     lineIdx,
					Start:       lineStart + lm.Start,
					End:         lineStart + lm.End,
					VisualStart: vStart,
					VisualEnd:   vEnd,
					Severity:    "ok",
					ReagentName: rawLabel,
					PantryCode:  href,
					LegacyToken: href,
				})
			}
			if strings.Contains(lineText, "://") {
				for _, m := range reMDPluginLink.FindAllStringSubmatchIndex(lineText, -1) {
					if inCodeSpan(m[0]) {
						continue
					}
					rawLabel := strings.TrimSpace(lineText[m[2]:m[3]])
					href := strings.TrimSpace(lineText[m[4]:m[5]])
					if rawLabel == "" || !isPluginLinkScheme(href) {
						continue
					}
					vStart, vEnd := -1, -1
					if isActive {
						vStart, vEnd = lineStart+m[0], lineStart+m[1]
					}
					out = append(out, inlineSemanticCue{
						Kind:        inlineCuePluginURI,
						LineIdx:     lineIdx,
						Start:       lineStart + m[0],
						End:         lineStart + m[1],
						VisualStart: vStart,
						VisualEnd:   vEnd,
						Severity:    "ok",
						ReagentName: rawLabel,
						PantryCode:  href,
						LegacyToken: href,
					})
				}
			}
		}
	}
	return out
}

func renderLinkOrCageCueWhisperBar(
	tok theme.Tokens,
	barKey string,
	cue inlineSemanticCue,
	lookupCage func(codeOrID string) (CageHoverInfo, bool),
	lineTop float32,
	leftX float32,
) {
	mod := inlineCueModifierName()
	var text string
	switch cue.Kind {
	case inlineCueWikiLink:
		label := firstNonEmpty(cue.ReagentName, cue.PantryCode)
		if label == "" {
			return
		}
		text = fmt.Sprintf("双链笔记 · %s · %s+点击打开", label, mod)
	case inlineCueExternalURL:
		href := strings.TrimSpace(cue.PantryCode)
		if href == "" {
			return
		}
		text = fmt.Sprintf("外部链接 · %s · %s+点击打开", href, mod)
	case inlineCuePluginURI:
		label := firstNonEmpty(cue.ReagentName, cue.PantryCode)
		if label == "" {
			return
		}
		if strings.HasPrefix(strings.ToLower(cue.PantryCode), "paper://") {
			text = fmt.Sprintf("文献回跳 · %s · %s+点击打开原文", label, mod)
		} else {
			text = fmt.Sprintf("插件链接 · %s · %s+点击打开", label, mod)
		}
	case inlineCueCage:
		var briefParts []string
		if lookupCage != nil {
			cInfo, ok := lookupCage(cue.PantryCode)
			if !ok && cue.ReagentName != "" {
				cInfo, ok = lookupCage(cue.ReagentName)
			}
			if ok {
				if st := strings.TrimSpace(cInfo.Strain); st != "" {
					briefParts = append(briefParts, st)
				} else if sp := strings.TrimSpace(cInfo.Species); sp != "" {
					briefParts = append(briefParts, sp)
				}
				if cInfo.Count > 0 {
					briefParts = append(briefParts, fmt.Sprintf("%d 只", cInfo.Count))
				}
				if loc := strings.TrimSpace(cInfo.Location); loc != "" {
					briefParts = append(briefParts, loc)
				}
			}
		}
		if len(briefParts) > 0 {
			text = fmt.Sprintf("@%s · %s · %s+点击定位", firstNonEmpty(cue.ReagentName, cue.PantryCode), strings.Join(briefParts, " · "), mod)
		} else {
			text = fmt.Sprintf("@%s · 关联引用 · %s+点击定位", firstNonEmpty(cue.ReagentName, cue.PantryCode), mod)
		}
	default:
		return
	}
	barH := float32(tok.Spacing24) + float32(tok.Spacing4)
	topY := lineTop - barH - float32(tok.Spacing4)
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
				Y:      4,
				Blur:   14,
				Spread: 0,
				Color:  tok.ShadowColor.Alpha(0.55),
			}),
			style.ZIndex(60),
		).
		Children(func() {
			ui.Box().Style(
				style.Width(float32(tok.Spacing4)*1.5),
				style.Height(float32(tok.Spacing4)*1.5),
				style.Radius(float32(tok.PillRadius)),
				style.Background(tok.Accent),
				style.NoShrink(true),
			)
			ui.Text(text).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.FontWeight(style.Medium),
				style.TextColor(tok.Text),
				style.FontFeatures("tnum"),
				style.SingleLine(true),
				style.Ellipsis("…"),
			)
		})
}

