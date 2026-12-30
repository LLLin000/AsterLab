package shell

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"asterlab-mygo-prototype/internal/labops"
)

// Shared hover timing constants matching FE-2026-004 / XC-2026-004.
const (
	EntityHoverDwellMS = 220
	EntityHoverGraceMS = 260
)

// EntityKind classifies an inline cross-entity reference in Markdown notes.
type EntityKind uint8

const (
	EntityReagent EntityKind = iota + 1
	EntityCage
	EntityTrace
)

// ParsedEntityRef describes one unescaped, non-code entity reference span inside a line.
type ParsedEntityRef struct {
	Kind      EntityKind
	RawText   string
	Label     string
	CodeOrID  string
	LineIdx   int
	StartByte int
	EndByte   int
	TraceKV   map[string]string
}

var (
	reMDEntityMention = regexp.MustCompile(`\[@([^\r\n\]]+)\]\(([^)\r\n]+)\)`)
	reRelationMention = regexp.MustCompile(`\[@[^\r\n\]]+\]\{[^}\r\n]*\}`)
	reBareCageToken   = regexp.MustCompile(`@cage\.([\p{Han}A-Za-z0-9_-]+)`)
	reBareReagentTok  = regexp.MustCompile(`@([\p{Han}A-Za-z0-9_-]+)`)
	reTraceKVLine     = regexp.MustCompile(`@trace((?:\s+(?:cage|animal|tissue|box|slot)=[^\s]+)+)`)
	reDilutionRatio   = regexp.MustCompile(`\b1\s*:\s*\d+(?:\.\d+)?\b`)
	reVolumeLiteral   = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(µL|μL|uL|ml|mL|L|mg|µg|μg|ug|g|vials?|支|管)`)
)

func isLeftEntityBoundary(line string, idx int) bool {
	if idx <= 0 {
		return true
	}
	// Backslash escape check: odd number of preceding backslashes escapes the token.
	bs := 0
	for i := idx - 1; i >= 0 && line[i] == '\\'; i-- {
		bs++
	}
	if bs%2 == 1 {
		return false
	}
	// Decode previous rune.
	r := rune(line[idx-1])
	if line[idx-1] >= 0x80 {
		runes := []rune(line[:idx])
		r = runes[len(runes)-1]
	}
	// Reject emails and URLs (e.g. user@example.com, https://example.org/@lab).
	if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-' || r == '/' {
		return false
	}
	return unicode.IsSpace(r) || strings.ContainsRune("(（[【,，:：;；", r)
}

func isRightEntityBoundary(line string, idx int) bool {
	if idx >= len(line) {
		return true
	}
	r := rune(line[idx])
	if line[idx] >= 0x80 {
		runes := []rune(line[idx:])
		r = runes[0]
	}
	// Relation syntax like [@plate:A1]{role=readout} belongs to SciGraph relations, not LabOps refs.
	if r == '{' {
		return false
	}
	return unicode.IsSpace(r) || strings.ContainsRune(")）]】,，.。:：;；", r)
}

func inlineCodeSpanRanges(line string) [][2]int {
	var ranges [][2]int
	inSpan := false
	start := 0
	for i := 0; i < len(line); i++ {
		if line[i] == '`' {
			if !inSpan {
				inSpan = true
				start = i
			} else {
				ranges = append(ranges, [2]int{start, i + 1})
				inSpan = false
			}
		}
	}
	return ranges
}

func inRanges(pos, end int, ranges [][2]int) bool {
	for _, rg := range ranges {
		if pos < rg[1] && end > rg[0] {
			return true
		}
	}
	return false
}

func isEscapedAt(line string, idx int) bool {
	bs := 0
	for i := idx - 1; i >= 0 && line[i] == '\\'; i-- {
		bs++
	}
	return bs%2 == 1
}

// ParseEntityRefs extracts unescaped @reagent / @cage / @trace references from a single Markdown line,
// ignoring inline code spans, backslash escapes, emails, URLs, and SciGraph {role=...} mentions.
func ParseEntityRefs(line string, lineIdx int) []ParsedEntityRef {
	if strings.TrimSpace(line) == "" || (!strings.Contains(line, "@")) {
		return nil
	}
	codeRanges := inlineCodeSpanRanges(line)
	var claimed [][2]int
	var out []ParsedEntityRef

	// 0. Reserve SciGraph relation spans (e.g. [@plate:A1]{role=readout}) so bare @ scan never captures them.
	for _, m := range reRelationMention.FindAllStringIndex(line, -1) {
		claimed = append(claimed, [2]int{m[0], m[1]})
	}

	// 1. @trace key=value lines
	for _, m := range reTraceKVLine.FindAllStringSubmatchIndex(line, -1) {
		s, e := m[0], m[1]
		if inRanges(s, e, codeRanges) || isEscapedAt(line, s) {
			continue
		}
		kv := map[string]string{}
		for _, tok := range strings.Fields(line[m[2]:m[3]]) {
			if k, v, ok := strings.Cut(tok, "="); ok && v != "" {
				kv[k] = v
			}
		}
		out = append(out, ParsedEntityRef{
			Kind:      EntityTrace,
			RawText:   line[s:e],
			Label:     "组织管溯源",
			CodeOrID:  kv["cage"],
			LineIdx:   lineIdx,
			StartByte: s,
			EndByte:   e,
			TraceKV:   kv,
		})
		claimed = append(claimed, [2]int{s, e})
	}

	// 2. Markdown entity mentions: [@PBS](asterlab://pantry?code=R-001) | [@C-101](asterlab://vivarium?cage=C-101) | [@name](#R-001)
	for _, m := range reMDEntityMention.FindAllStringSubmatchIndex(line, -1) {
		s, e := m[0], m[1]
		if inRanges(s, e, codeRanges) || inRanges(s, e, claimed) || isEscapedAt(line, s) {
			continue
		}
		if e < len(line) && line[e] == '{' {
			// Skip SciGraph relation mentions [@plate:A1]{role=...} and reserve the span.
			claimed = append(claimed, [2]int{s, e})
			continue
		}
		label := strings.TrimSpace(line[m[2]:m[3]])
		href := strings.TrimSpace(line[m[4]:m[5]])
		kind := EntityReagent
		code := ""
		switch {
		case strings.HasPrefix(href, "asterlab://pantry?code="):
			val, err := url.QueryUnescape(strings.TrimPrefix(href, "asterlab://pantry?code="))
			if err != nil || strings.Contains(val, "..") {
				continue
			}
			kind = EntityReagent
			code = strings.TrimSpace(val)
		case strings.HasPrefix(href, "asterlab://vivarium?cage="):
			val, err := url.QueryUnescape(strings.TrimPrefix(href, "asterlab://vivarium?cage="))
			if err != nil || strings.Contains(val, "..") {
				continue
			}
			kind = EntityCage
			code = strings.TrimSpace(val)
		case strings.HasPrefix(href, "#"):
			kind = EntityReagent
			code = strings.TrimSpace(strings.TrimPrefix(href, "#"))
		default:
			continue
		}
		if code == "" {
			continue
		}
		out = append(out, ParsedEntityRef{
			Kind:      kind,
			RawText:   line[s:e],
			Label:     label,
			CodeOrID:  code,
			LineIdx:   lineIdx,
			StartByte: s,
			EndByte:   e,
		})
		claimed = append(claimed, [2]int{s, e})
	}

	// 3. Bare @cage.<code>
	for _, m := range reBareCageToken.FindAllStringSubmatchIndex(line, -1) {
		s, e := m[0], m[1]
		if inRanges(s, e, codeRanges) || inRanges(s, e, claimed) {
			continue
		}
		if !isLeftEntityBoundary(line, s) || !isRightEntityBoundary(line, e) {
			continue
		}
		code := strings.TrimSpace(line[m[2]:m[3]])
		if code == "" {
			continue
		}
		out = append(out, ParsedEntityRef{
			Kind:      EntityCage,
			RawText:   line[s:e],
			Label:     code,
			CodeOrID:  code,
			LineIdx:   lineIdx,
			StartByte: s,
			EndByte:   e,
		})
		claimed = append(claimed, [2]int{s, e})
	}

	// 4. Bare @<code> (reagent code or name)
	for _, m := range reBareReagentTok.FindAllStringSubmatchIndex(line, -1) {
		s, e := m[0], m[1]
		if inRanges(s, e, codeRanges) || inRanges(s, e, claimed) {
			continue
		}
		if !isLeftEntityBoundary(line, s) || !isRightEntityBoundary(line, e) {
			continue
		}
		tok := strings.TrimSpace(line[m[2]:m[3]])
		if tok == "" || strings.EqualFold(tok, "cage") || strings.EqualFold(tok, "trace") {
			continue
		}
		out = append(out, ParsedEntityRef{
			Kind:      EntityReagent,
			RawText:   line[s:e],
			Label:     tok,
			CodeOrID:  tok,
			LineIdx:   lineIdx,
			StartByte: s,
			EndByte:   e,
		})
		claimed = append(claimed, [2]int{s, e})
	}
	return out
}

func normalizeDispenseUnit(raw string) string {
	switch strings.TrimSpace(raw) {
	case "uL", "μL", "µL":
		return "µL"
	case "ml", "mL":
		return "mL"
	case "ug", "μg", "µg":
		return "µg"
	default:
		return strings.TrimSpace(raw)
	}
}

// ExtractSameLineDilutionVolume extracts an explicit same-line dilution volume when a dilution ratio
// (e.g. "1:1000 5 mL" or "1:500, 200 µL") is present on the line. Returns ok=false when no dilution
// ratio is present so the caller never guesses an unrelated number on the line.
func ExtractSameLineDilutionVolume(line string) (vol float64, unit string, ratio string, ok bool) {
	rm := reDilutionRatio.FindStringIndex(line)
	if rm == nil {
		return 0, "", "", false
	}
	ratio = strings.ReplaceAll(line[rm[0]:rm[1]], " ", "")
	// Search after the dilution ratio first, then before if missing.
	if vm := reVolumeLiteral.FindStringSubmatch(line[rm[1]:]); len(vm) >= 3 {
		v, err := strconv.ParseFloat(vm[1], 64)
		if err == nil && v > 0 {
			return v, normalizeDispenseUnit(vm[2]), ratio, true
		}
	}
	if vm := reVolumeLiteral.FindStringSubmatch(line[:rm[0]]); len(vm) >= 3 {
		v, err := strconv.ParseFloat(vm[1], 64)
		if err == nil && v > 0 {
			return v, normalizeDispenseUnit(vm[2]), ratio, true
		}
	}
	return 0, "", ratio, false
}

// ReagentCardInput describes the immutable ID-bound reagent metadata feeding a hover card.
type ReagentCardInput struct {
	EntityID     string // Immutable internal ID (never changes on LabelCode/Name rename)
	LabelCode    string
	Name         string
	Location     string
	LotNo        string
	RemainingQty float64
	Unit         string
	StatusBadge  string
}

// CageCardInput describes the immutable ID-bound animal cage metadata feeding a hover card.
type CageCardInput struct {
	EntityID     string // Immutable internal ID
	CageCode     string
	Group        string
	Strain       string
	ActiveCount  int
	MaxPerCage   int
	LatestWeight float64
	WelfareBadge string
}

// EntityHoverCardModel is the unified frosted hover card model for @试剂 and @cage (XC-2026-004 D-XC04-1).
// Display strings never expose internal URI schemes such as pantry:// or vivarium://.
type EntityHoverCardModel struct {
	Kind               EntityKind
	EntityID           string
	Code               string
	DisplayName        string
	Location           string
	Subtitle           string
	LotNo              string
	StatusBadge        string
	ReadOnly           bool
	CanQuickDispense   bool
	CanOpenDetail      bool
	DispenseQty        float64
	DispenseUnit       string
	DilutionHint       string
	AutoFilledFromLine bool
	ExperimentRef      string
	DwellMS            int
	GraceMS            int
}

func scrubInternalURI(s string) string {
	s = strings.TrimSpace(s)
	for _, pref := range []string{"asterlab://pantry?code=", "asterlab://vivarium?cage=", "pantry://", "vivarium://", "库存://"} {
		s = strings.ReplaceAll(s, pref, "")
	}
	return s
}

// BuildReagentHoverCard builds the @试剂 hover card model with 1-click quick dispense
// auto-filled from same-line dilution volume when present.
func BuildReagentHoverCard(info ReagentCardInput, lineText, expRelPath string, docReadOnly bool) EntityHoverCardModel {
	unit := normalizeDispenseUnit(info.Unit)
	if unit == "" {
		unit = "mL"
	}
	qty := 1.0
	dilHint := ""
	autoFilled := false
	if v, u, ratio, ok := ExtractSameLineDilutionVolume(lineText); ok {
		qty = v
		unit = u
		dilHint = fmt.Sprintf("稀释 %s · %g %s", ratio, v, u)
		autoFilled = true
	}
	name := scrubInternalURI(info.Name)
	if name == "" {
		name = scrubInternalURI(info.LabelCode)
	}
	subtitle := fmt.Sprintf("余量 %.4g %s", info.RemainingQty, normalizeDispenseUnit(info.Unit))
	if info.LotNo != "" {
		subtitle += " · 批号 " + info.LotNo
	}
	return EntityHoverCardModel{
		Kind:               EntityReagent,
		EntityID:           strings.TrimSpace(info.EntityID),
		Code:               scrubInternalURI(info.LabelCode),
		DisplayName:        name,
		Location:           scrubInternalURI(info.Location),
		Subtitle:           subtitle,
		LotNo:              strings.TrimSpace(info.LotNo),
		StatusBadge:        strings.TrimSpace(info.StatusBadge),
		ReadOnly:           docReadOnly,
		CanQuickDispense:   !docReadOnly && strings.TrimSpace(info.EntityID) != "",
		CanOpenDetail:      true,
		DispenseQty:        qty,
		DispenseUnit:       unit,
		DilutionHint:       dilHint,
		AutoFilledFromLine: autoFilled,
		ExperimentRef:      strings.TrimSpace(expRelPath),
		DwellMS:            EntityHoverDwellMS,
		GraceMS:            EntityHoverGraceMS,
	}
}

// BuildCageHoverCard builds the @cage hover card model replacing dry single-line whispers.
func BuildCageHoverCard(info CageCardInput, expRelPath string) EntityHoverCardModel {
	sub := fmt.Sprintf("存栏 %d/%d", info.ActiveCount, info.MaxPerCage)
	if info.Strain != "" {
		sub = info.Strain + " · " + sub
	}
	if info.LatestWeight > 0 {
		sub += fmt.Sprintf(" · %.1f g", info.LatestWeight)
	}
	return EntityHoverCardModel{
		Kind:          EntityCage,
		EntityID:      strings.TrimSpace(info.EntityID),
		Code:          scrubInternalURI(info.CageCode),
		DisplayName:   scrubInternalURI(info.CageCode),
		Location:      strings.TrimSpace(info.Group),
		Subtitle:      sub,
		StatusBadge:   strings.TrimSpace(info.WelfareBadge),
		CanOpenDetail: true,
		ExperimentRef: strings.TrimSpace(expRelPath),
		DwellMS:       EntityHoverDwellMS,
		GraceMS:       EntityHoverGraceMS,
	}
}

// ErrQuickDispenseBlocked is returned when quick dispense is attempted on a read-only/sealed card.
var ErrQuickDispenseBlocked = errors.New("shell: quick dispense disabled for read-only or sealed document")

// QuickDispenseAction commits a 1-click reagent dispense bound to the immutable EntityID,
// recording ExperimentRef without modifying the Markdown document, and returns a 5-second UndoToken.
func QuickDispenseAction(card EntityHoverCardModel, ledger *labops.ReversalLedger, operator string, now time.Time) (labops.TxRecord, labops.UndoToken, error) {
	if !card.CanQuickDispense || card.ReadOnly {
		return labops.TxRecord{}, "", ErrQuickDispenseBlocked
	}
	if ledger == nil {
		return labops.TxRecord{}, "", errors.New("shell: labops reversal ledger is nil")
	}
	if card.DispenseQty <= 0 {
		return labops.TxRecord{}, "", errors.New("shell: dispense quantity must be positive")
	}
	note := "悬浮卡快捷领用"
	if card.DilutionHint != "" {
		note += "（" + card.DilutionHint + "）"
	}
	label := fmt.Sprintf("已领用 %s %.4g %s", card.DisplayName, card.DispenseQty, card.DispenseUnit)
	return ledger.RecordTx(labops.TxRecord{
		ItemID:        card.EntityID,
		Kind:          labops.TxOut,
		Delta:         -card.DispenseQty,
		Unit:          card.DispenseUnit,
		ExperimentRef: card.ExperimentRef,
		Operator:      strings.TrimSpace(operator),
		Note:          note,
	}, label, now)
}

// --- Immutable ID binding & optional batch rename propagation preview (XC-2026-004 D-XC04-2) ---

// RenameSourceDoc provides one candidate document to scan during rename preview.
type RenameSourceDoc struct {
	RelPath  string
	Title    string
	Content  string
	IsSealed bool
}

// RenameDocRef previews proposed text updates in one referencing note without mutating disk bytes.
type RenameDocRef struct {
	RelPath             string
	Title               string
	IsSealed            bool
	MatchCount          int
	OriginalLinePreview string
	ProposedLinePreview string
	Selected            bool // Defaults to false for sealed docs (never rewritten)
}

// RenamePropagationPreview summarizes optional batch rename updates across notes.
// Notes are bound by immutable EntityID; text rewrites require explicit user confirmation
// and always skip sealed documents (XC-2026-012).
type RenamePropagationPreview struct {
	EntityKind        EntityKind
	EntityID          string
	OldCode           string
	NewCode           string
	EditableDocs      []RenameDocRef
	SealedSkipped     []RenameDocRef
	TotalReplacements int
	RequiresConfirm   bool
}

func replaceCodeInLine(line, oldCode, newCode string, kind EntityKind) (string, int, string) {
	refs := ParseEntityRefs(line, 0)
	if len(refs) == 0 {
		return line, 0, ""
	}
	var b strings.Builder
	cursor := 0
	count := 0
	for _, r := range refs {
		if r.Kind != kind || r.CodeOrID != oldCode {
			continue
		}
		if r.StartByte < cursor {
			continue
		}
		b.WriteString(line[cursor:r.StartByte])
		repl := r.RawText
		switch {
		case strings.HasPrefix(r.RawText, "[@"):
			repl = strings.ReplaceAll(r.RawText, "code="+url.QueryEscape(oldCode), "code="+url.QueryEscape(newCode))
			repl = strings.ReplaceAll(repl, "cage="+url.QueryEscape(oldCode), "cage="+url.QueryEscape(newCode))
			repl = strings.ReplaceAll(repl, "code="+oldCode, "code="+newCode)
			repl = strings.ReplaceAll(repl, "cage="+oldCode, "cage="+newCode)
			repl = strings.ReplaceAll(repl, "(#"+oldCode+")", "(#"+newCode+")")
			if r.Label == oldCode {
				repl = strings.Replace(repl, "[@"+oldCode+"]", "[@"+newCode+"]", 1)
			}
		case kind == EntityCage && strings.HasPrefix(r.RawText, "@cage."):
			repl = "@cage." + newCode
		default:
			repl = "@" + newCode
		}
		b.WriteString(repl)
		cursor = r.EndByte
		count++
	}
	if count == 0 {
		return line, 0, ""
	}
	b.WriteString(line[cursor:])
	return b.String(), count, line
}

// BuildRenamePropagationPreview computes a read-only preview of notes referencing oldCode.
// It NEVER silently rewrites files on disk and strictly isolates sealed docs into SealedSkipped.
func BuildRenamePropagationPreview(entityKind EntityKind, entityID, oldCode, newCode string, docs []RenameSourceDoc) RenamePropagationPreview {
	preview := RenamePropagationPreview{
		EntityKind: entityKind,
		EntityID:   strings.TrimSpace(entityID),
		OldCode:    strings.TrimSpace(oldCode),
		NewCode:    strings.TrimSpace(newCode),
	}
	if preview.OldCode == "" || preview.NewCode == "" || preview.OldCode == preview.NewCode {
		return preview
	}
	for _, doc := range docs {
		lines := strings.Split(doc.Content, "\n")
		inFence := false
		total := 0
		firstOrig := ""
		firstProp := ""
		for _, ln := range lines {
			trim := strings.TrimSpace(ln)
			if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
				inFence = !inFence
				continue
			}
			if inFence {
				continue
			}
			updated, cnt, orig := replaceCodeInLine(ln, preview.OldCode, preview.NewCode, entityKind)
			if cnt > 0 {
				total += cnt
				if firstOrig == "" {
					firstOrig = orig
					firstProp = updated
				}
			}
		}
		if total == 0 {
			continue
		}
		ref := RenameDocRef{
			RelPath:             doc.RelPath,
			Title:               doc.Title,
			IsSealed:            doc.IsSealed,
			MatchCount:          total,
			OriginalLinePreview: firstOrig,
			ProposedLinePreview: firstProp,
			Selected:            !doc.IsSealed,
		}
		if doc.IsSealed {
			preview.SealedSkipped = append(preview.SealedSkipped, ref)
		} else {
			preview.EditableDocs = append(preview.EditableDocs, ref)
			preview.TotalReplacements += total
		}
	}
	preview.RequiresConfirm = len(preview.EditableDocs) > 0
	return preview
}

// ErrRenameSealedDocBlocked rejects any attempt to mutate text inside a sealed document.
var ErrRenameSealedDocBlocked = errors.New("shell: cannot rewrite entity references inside a sealed document")

// ApplyConfirmedRenameToContent applies an explicitly confirmed code rename to one document's text,
// skipping fenced code blocks, inline code spans, and escaped mentions.
func ApplyConfirmedRenameToContent(content, oldCode, newCode string, kind EntityKind, isSealed bool) (string, int, error) {
	if isSealed {
		return content, 0, ErrRenameSealedDocBlocked
	}
	lines := strings.Split(content, "\n")
	inFence := false
	total := 0
	for i, ln := range lines {
		trim := strings.TrimSpace(ln)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		updated, cnt, _ := replaceCodeInLine(ln, oldCode, newCode, kind)
		if cnt > 0 {
			lines[i] = updated
			total += cnt
		}
	}
	return strings.Join(lines, "\n"), total, nil
}
