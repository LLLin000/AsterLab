package search

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"asterlab-mygo-prototype/internal/vault"
)

// Tiered fuzzy ranking constants ensure strict separation across match classes:
// Literal exact/prefix/substring > Tight/word-boundary literal fuzzy > Syllable-anchored
// full/mixed/initials pinyin > Loose scattered mid-word literal fuzzy.
const (
	FuzzyTierExact          = 100000
	FuzzyTierPrefix         = 80000
	FuzzyTierSubstring      = 60000
	FuzzyTierLiteralFuzzy   = 40000
	FuzzyTierPinyinFull     = 30000
	FuzzyTierPinyinMixed    = 20000
	FuzzyTierPinyinInitials = 10000
	FuzzyTierLiteralLoose   = 6000
)

// fzf-v2 Smith-Waterman DP scoring parameters.
const (
	fzfScoreMatch             = 16
	fzfScoreGapStart          = -3
	fzfScoreGapExtension      = -1
	fzfBonusBoundary          = fzfScoreMatch / 2     // 8
	fzfBonusBoundaryWhite     = fzfScoreMatch/2 + 2   // 10
	fzfBonusBoundaryDelimiter = fzfScoreMatch/2 + 1   // 9
	fzfBonusCamel123          = fzfScoreMatch/2 - 1   // 7
	fzfBonusNonWord           = fzfScoreMatch / 2     // 8
	fzfBonusConsecutive       = 4
	fzfBonusFirstCharMult     = 2
	fzfNegInf                 = -1 << 28
)

// SearchTermKind distinguishes structured filter prefixes from fuzzy search terms.
type SearchTermKind uint8

const (
	SearchTermFuzzy SearchTermKind = iota
	SearchTermExt
	SearchTermTag
)

// SearchTerm represents one parsed token from an fzf-style multi-term query.
type SearchTerm struct {
	Raw       string
	Kind      SearchTermKind
	Negated   bool
	Value     string // lowercased payload (without leading `!`, `ext:`, `#`, or `.`)
	Fold      string // scientific-folded lowercase payload
	Runes     []rune
	FoldRunes []rune
	IsASCII   bool
	FoldASCII bool
	Mask      uint64 // ASCII a-z / 0-9 bitmask for 1-cycle rejection
}

// ParsedSearchQuery holds the parsed terms of a space-separated AND query.
type ParsedSearchQuery struct {
	Raw   string
	Terms []SearchTerm
}

// ParseSearchQuery parses space-separated fzf-style terms supporting:
//   - plain fuzzy/pinyin terms (AND semantics)
//   - `!term` negation (including `!ext:csv`, `!#tag`)
//   - `#tag` tag filters
//   - `ext:csv` / `ext:.png` extension filters
func ParseSearchQuery(raw string) ParsedSearchQuery {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ParsedSearchQuery{Raw: trimmed}
	}
	fields := strings.Fields(trimmed)
	terms := make([]SearchTerm, 0, len(fields))
	for _, f := range fields {
		tok := strings.TrimSpace(f)
		if tok == "" {
			continue
		}
		negated := false
		if strings.HasPrefix(tok, "!") {
			negated = true
			tok = tok[1:]
			if tok == "" {
				continue
			}
		}
		low := strings.ToLower(tok)
		switch {
		case strings.HasPrefix(low, "ext:"):
			ext := strings.TrimPrefix(strings.TrimSpace(low[len("ext:"):]), ".")
			if ext == "" {
				continue
			}
			terms = append(terms, SearchTerm{
				Raw:     f,
				Kind:    SearchTermExt,
				Negated: negated,
				Value:   ext,
			})
		case strings.HasPrefix(low, "#"):
			tagVal := strings.TrimSpace(low[1:])
			if tagVal == "" {
				continue
			}
			fold := vault.FoldSearchText(tagVal)
			terms = append(terms, SearchTerm{
				Raw:       f,
				Kind:      SearchTermTag,
				Negated:   negated,
				Value:     tagVal,
				Fold:      fold,
				Runes:     []rune(tagVal),
				FoldRunes: []rune(fold),
				IsASCII:   isASCIIOnly(tagVal),
				FoldASCII: isASCIIOnly(fold),
				Mask:      fuzzyASCIIAlnumMask(fold),
			})
		default:
			fold := vault.FoldSearchText(low)
			terms = append(terms, SearchTerm{
				Raw:       f,
				Kind:      SearchTermFuzzy,
				Negated:   negated,
				Value:     low,
				Fold:      fold,
				Runes:     []rune(low),
				FoldRunes: []rune(fold),
				IsASCII:   isASCIIOnly(low),
				FoldASCII: isASCIIOnly(fold),
				Mask:      fuzzyASCIIAlnumMask(fold),
			})
		}
	}
	return ParsedSearchQuery{Raw: trimmed, Terms: terms}
}

type fuzzyUnit struct {
	isHanzi    bool
	ch         byte
	readings   []string
	isBoundary bool
	runePos    int
}

// PreparedFuzzyText caches lowercase/folded runes, fzf-v2 boundary bonuses,
// per-character pinyin syllables, and ASCII bitmasks for repeated matching.
type PreparedFuzzyText struct {
	Raw         string
	Low         string
	LowRunes    []rune
	Bonus       []int
	Fold        string
	FoldRunes   []rune
	HasCJK      bool
	Units       []fuzzyUnit
	LiteralMask uint64
	PinyinMask  uint64
}

func isASCIIOnly(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func fuzzyASCIIAlnumMask(s string) uint64 {
	var m uint64
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			m |= 1 << (c - 'a')
		} else if c >= 'A' && c <= 'Z' {
			m |= 1 << (c - 'A')
		} else if c >= '0' && c <= '9' {
			m |= 1 << (26 + (c - '0'))
		}
	}
	return m
}

type fzfCharClass uint8

const (
	fzfClassWhite fzfCharClass = iota
	fzfClassNonWord
	fzfClassDelimiter
	fzfClassLower
	fzfClassUpper
	fzfClassLetter
	fzfClassNumber
)

func classifyFZFRune(r rune) fzfCharClass {
	if r < utf8.RuneSelf {
		switch {
		case r >= 'a' && r <= 'z':
			return fzfClassLower
		case r >= 'A' && r <= 'Z':
			return fzfClassUpper
		case r >= '0' && r <= '9':
			return fzfClassNumber
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			return fzfClassWhite
		case r == '/' || r == '\\' || r == '_' || r == '-' || r == '.' || r == ':':
			return fzfClassDelimiter
		default:
			return fzfClassNonWord
		}
	}
	if unicode.IsSpace(r) {
		return fzfClassWhite
	}
	if unicode.IsNumber(r) {
		return fzfClassNumber
	}
	if unicode.IsUpper(r) {
		return fzfClassUpper
	}
	if unicode.IsLower(r) {
		return fzfClassLower
	}
	if unicode.IsLetter(r) {
		return fzfClassLetter
	}
	return fzfClassNonWord
}

func fzfBonusFor(prev, cur fzfCharClass) int {
	if cur > fzfClassDelimiter {
		switch prev {
		case fzfClassWhite:
			return fzfBonusBoundaryWhite
		case fzfClassDelimiter:
			return fzfBonusBoundaryDelimiter
		case fzfClassNonWord:
			return fzfBonusBoundary
		}
	}
	if prev == fzfClassLower && cur == fzfClassUpper {
		return fzfBonusCamel123
	}
	if prev != fzfClassNumber && cur == fzfClassNumber {
		return fzfBonusCamel123
	}
	if prev == fzfClassNumber && (cur == fzfClassLower || cur == fzfClassUpper || cur == fzfClassLetter) {
		return fzfBonusCamel123
	}
	if cur == fzfClassNonWord || cur == fzfClassDelimiter {
		return fzfBonusNonWord
	}
	if cur == fzfClassWhite {
		return fzfBonusBoundaryWhite
	}
	return 0
}

// PrepareFuzzyText precomputes fzf-v2 metadata and per-character pinyin syllable units for text.
func PrepareFuzzyText(text string) *PreparedFuzzyText {
	if text == "" {
		return &PreparedFuzzyText{}
	}
	low := strings.ToLower(text)
	fold := vault.FoldSearchText(text)

	origRunes := []rune(text)
	lowRunes := make([]rune, len(origRunes))
	bonus := make([]int, len(origRunes))
	prevClass := fzfClassWhite

	units := make([]fuzzyUnit, 0, len(origRunes))
	var litMask, pyMask uint64
	hasCJK := false
	prevSep := true
	prevHanzi := false
	prevLower := false
	prevIsDigit := false

	appendASCIIUnits := func(s string, pos int, boundary bool) {
		for k := 0; k < len(s); k++ {
			b := s[k]
			units = append(units, fuzzyUnit{
				isHanzi:    false,
				ch:         b,
				isBoundary: boundary && k == 0,
				runePos:    pos,
			})
			if b >= 'a' && b <= 'z' {
				bit := uint64(1) << (b - 'a')
				litMask |= bit
				pyMask |= bit
			} else if b >= '0' && b <= '9' {
				bit := uint64(1) << (26 + (b - '0'))
				litMask |= bit
				pyMask |= bit
			}
		}
	}

	for i, r := range origRunes {
		lr := unicode.ToLower(r)
		lowRunes[i] = lr
		cls := classifyFZFRune(r)
		bonus[i] = fzfBonusFor(prevClass, cls)
		prevClass = cls

		if reads := PinyinForRune(r); len(reads) > 0 {
			hasCJK = true
			units = append(units, fuzzyUnit{
				isHanzi:    true,
				readings:   reads,
				isBoundary: true,
				runePos:    i,
			})
			for _, rd := range reads {
				for k := 0; k < len(rd); k++ {
					b := rd[k]
					if b >= 'a' && b <= 'z' {
						pyMask |= 1 << (b - 'a')
					}
				}
			}
			prevSep = false
			prevHanzi = true
			prevLower = false
			prevIsDigit = false
			continue
		}

		nr := r
		if nr >= 0xFF01 && nr <= 0xFF5E {
			nr -= 0xFEE0
		}
		switch nr {
		case 'µ', 'μ', 'Μ':
			appendASCIIUnits("u", i, prevSep || prevHanzi)
			prevSep, prevHanzi, prevLower, prevIsDigit = false, false, true, false
			continue
		case '℃':
			appendASCIIUnits("c", i, prevSep || prevHanzi)
			prevSep, prevHanzi, prevLower, prevIsDigit = false, false, true, false
			continue
		case 'α', 'Α':
			appendASCIIUnits("alpha", i, prevSep || prevHanzi)
			prevSep, prevHanzi, prevLower, prevIsDigit = false, false, true, false
			continue
		case 'β', 'Β':
			appendASCIIUnits("beta", i, prevSep || prevHanzi)
			prevSep, prevHanzi, prevLower, prevIsDigit = false, false, true, false
			continue
		}

		if (nr >= 'a' && nr <= 'z') || (nr >= 'A' && nr <= 'Z') {
			isUpper := nr >= 'A' && nr <= 'Z'
			lb := byte(nr)
			if isUpper {
				lb += 'a' - 'A'
			}
			bound := prevSep || prevHanzi || (prevLower && isUpper) || prevIsDigit
			units = append(units, fuzzyUnit{
				isHanzi:    false,
				ch:         lb,
				isBoundary: bound,
				runePos:    i,
			})
			bit := uint64(1) << (lb - 'a')
			litMask |= bit
			pyMask |= bit
			prevSep = false
			prevHanzi = false
			prevLower = !isUpper
			prevIsDigit = false
			continue
		}
		if nr >= '0' && nr <= '9' {
			lb := byte(nr)
			bound := prevSep || prevHanzi || !prevIsDigit
			units = append(units, fuzzyUnit{
				isHanzi:    false,
				ch:         lb,
				isBoundary: bound,
				runePos:    i,
			})
			bit := uint64(1) << (26 + (lb - '0'))
			litMask |= bit
			pyMask |= bit
			prevSep = false
			prevHanzi = false
			prevLower = false
			prevIsDigit = true
			continue
		}

		prevSep = true
		prevHanzi = false
		prevLower = false
		prevIsDigit = false
	}

	litMask |= fuzzyASCIIAlnumMask(fold)
	pyMask |= litMask

	return &PreparedFuzzyText{
		Raw:         text,
		Low:         low,
		LowRunes:    lowRunes,
		Bonus:       bonus,
		Fold:        fold,
		FoldRunes:   []rune(fold),
		HasCJK:      hasCJK,
		Units:       units,
		LiteralMask: litMask,
		PinyinMask:  pyMask,
	}
}

const maxPreparedFuzzyCache = 4096

var (
	preparedFuzzyMu    sync.RWMutex
	preparedFuzzyCache = make(map[string]*PreparedFuzzyText, 256)
)

// GetPreparedFuzzyText returns a cached PreparedFuzzyText for text.
func GetPreparedFuzzyText(text string) *PreparedFuzzyText {
	if text == "" {
		return &PreparedFuzzyText{}
	}
	preparedFuzzyMu.RLock()
	p, ok := preparedFuzzyCache[text]
	preparedFuzzyMu.RUnlock()
	if ok {
		return p
	}
	p = PrepareFuzzyText(text)
	preparedFuzzyMu.Lock()
	if len(preparedFuzzyCache) >= maxPreparedFuzzyCache {
		preparedFuzzyCache = make(map[string]*PreparedFuzzyText, 256)
	}
	preparedFuzzyCache[text] = p
	preparedFuzzyMu.Unlock()
	return p
}

// FuzzyMatch matches text against a space-separated multi-term query (supporting
// literal exact/substring, fzf-v2 Smith-Waterman fuzzy, syllable-anchored full/mixed/initials
// Chinese Pinyin with polyphones, and `!term` negation).
func FuzzyMatch(text, query string) (int, bool) {
	pq := ParseSearchQuery(query)
	if len(pq.Terms) == 0 {
		return 0, true
	}
	return FuzzyMatchPrepared(GetPreparedFuzzyText(text), pq)
}

// FuzzyMatchPrepared scores a pre-indexed text against a parsed multi-term query.
func FuzzyMatchPrepared(p *PreparedFuzzyText, pq ParsedSearchQuery) (int, bool) {
	if len(pq.Terms) == 0 {
		return 0, true
	}
	if p == nil {
		return 0, false
	}
	total := 0
	prevPos := -1
	for _, t := range pq.Terms {
		if t.Kind != SearchTermFuzzy {
			continue
		}
		if t.Negated {
			if _, _, ok := fuzzyMatchSingleTerm(p, t); ok {
				return 0, false
			}
			continue
		}
		sc, pos, ok := fuzzyMatchSingleTerm(p, t)
		if !ok {
			return 0, false
		}
		total += sc
		if prevPos >= 0 && pos >= prevPos {
			total += 100
		}
		prevPos = pos
	}
	return total, true
}

// FuzzyMatchTermPrepared scores a single non-negated fuzzy term against a PreparedFuzzyText.
func FuzzyMatchTermPrepared(p *PreparedFuzzyText, t SearchTerm) (int, bool) {
	sc, _, ok := fuzzyMatchSingleTerm(p, t)
	return sc, ok
}

// FuzzyMatchSingleTerm scores a single non-negated term against p, returning score, first rune position, and match flag.
func FuzzyMatchSingleTerm(p *PreparedFuzzyText, t SearchTerm) (score int, firstPos int, ok bool) {
	if p == nil || p.Raw == "" {
		return 0, 0, false
	}
	if t.Value == "" {
		return 0, 0, true
	}
	// 1-cycle Bloom bitmask reject across both literal and pinyin characters.
	if t.Mask != 0 && (p.PinyinMask&t.Mask) != t.Mask {
		return 0, 0, false
	}

	bestScore, bestPos, matched := 0, 0, false

	// Tier 1 & 2: Literal exact / prefix / substring / fzf-v2 Smith-Waterman DP.
	if t.Mask == 0 || (p.LiteralMask&t.Mask) == t.Mask {
		if sc, pos, hit := MatchLiteralPrepared(p, t); hit {
			bestScore, bestPos, matched = sc, pos, true
			if sc >= FuzzyTierLiteralFuzzy {
				return bestScore, bestPos, true
			}
		}
	}

	// Tier 3-5: Syllable-anchored Chinese Pinyin (full / mixed / initials).
	if p.HasCJK && t.Fold != "" && t.FoldASCII {
		if sc, pos, hit := matchPinyinSyllables(p, t.Fold); hit {
			if !matched || sc > bestScore {
				bestScore, bestPos, matched = sc, pos, true
			}
		}
	}

	return bestScore, bestPos, matched
}

func fuzzyMatchSingleTerm(p *PreparedFuzzyText, t SearchTerm) (score int, firstPos int, ok bool) {
	return FuzzyMatchSingleTerm(p, t)
}

func literalFuzzyTier(rawScore int, patLen int) int {
	if patLen > 0 && rawScore >= patLen*(fzfScoreMatch+2) {
		return FuzzyTierLiteralFuzzy
	}
	return FuzzyTierLiteralLoose
}

// MatchLiteralPrepared scores a term using literal/folded matching only (without Pinyin expansion).
func MatchLiteralPrepared(p *PreparedFuzzyText, t SearchTerm) (int, int, bool) {
	lenPenalty := len(p.LowRunes)
	if lenPenalty > 400 {
		lenPenalty = 400
	}

	// Exact match
	if p.Low == t.Value {
		return FuzzyTierExact + 1000 - lenPenalty, 0, true
	}
	if t.Fold != "" && p.Fold == t.Fold {
		return FuzzyTierExact + 500 - lenPenalty, 0, true
	}

	// Prefix match
	if strings.HasPrefix(p.Low, t.Value) {
		return FuzzyTierPrefix + 1000 - lenPenalty, 0, true
	}
	if t.Fold != "" && strings.HasPrefix(p.Fold, t.Fold) {
		return FuzzyTierPrefix + 500 - lenPenalty, 0, true
	}

	// Contiguous substring match
	if idx := strings.Index(p.Low, t.Value); idx >= 0 {
		rpos := utf8.RuneCountInString(p.Low[:idx])
		boundBonus := 0
		if rpos < len(p.Bonus) && p.Bonus[rpos] >= fzfBonusCamel123 {
			boundBonus = 400
		}
		posPen := rpos * 4
		if posPen > 400 {
			posPen = 400
		}
		return FuzzyTierSubstring + 500 + boundBonus - posPen - lenPenalty, rpos, true
	}
	if t.Fold != "" && p.Fold != "" {
		if idx := strings.Index(p.Fold, t.Fold); idx >= 0 {
			rpos := utf8.RuneCountInString(p.Fold[:idx])
			posPen := rpos * 3
			if posPen > 350 {
				posPen = 350
			}
			return FuzzyTierSubstring + 200 - posPen - lenPenalty, rpos, true
		}
	}

	// Tier 2: fzf-v2 Smith-Waterman DP literal fuzzy match (tight acronym vs loose scatter)
	if sc, pos, ok := fzfV2Score(p.LowRunes, p.Bonus, t.Runes); ok {
		return literalFuzzyTier(sc, len(t.Runes)) + sc, pos, true
	}
	if t.Fold != "" && t.Fold != t.Value && len(t.FoldRunes) > 0 && len(p.FoldRunes) > 0 {
		if sc, pos, ok := fzfV2Score(p.FoldRunes, nil, t.FoldRunes); ok {
			return literalFuzzyTier(sc, len(t.FoldRunes)) + sc - 100, pos, true
		}
	}
	return 0, 0, false
}

// fzfV2Score executes fzf v2 Smith-Waterman DP with consecutive-run bonus matrix C,
// word/path/camelCase boundary bonuses, gap open (-3) & extend (-1) penalties,
// and shorter-candidate length tiebreaking.
func fzfV2Score(text []rune, bonus []int, pat []rune) (score int, firstPos int, ok bool) {
	m := len(pat)
	n := len(text)
	if m == 0 {
		return 0, 0, true
	}
	if m > n {
		return 0, 0, false
	}
	// Subsequence pre-filter + tight DP window [firstIdx..lastIdx].
	firstIdx := -1
	pi := 0
	for i := 0; i < n; i++ {
		if text[i] == pat[pi] {
			if pi == 0 {
				firstIdx = i
			}
			pi++
			if pi == m {
				break
			}
		}
	}
	if pi < m {
		return 0, 0, false
	}
	lastIdx := n - 1
	for i := n - 1; i >= firstIdx; i-- {
		if text[i] == pat[m-1] {
			lastIdx = i
			break
		}
	}
	width := lastIdx - firstIdx + 1
	if width <= 0 || m > 64 {
		// Graceful fallback for extremely long queries
		return fzfScoreMatch * m, firstIdx, true
	}
	if width > 512 {
		width = 512
		lastIdx = firstIdx + width - 1
	}

	// Stack-allocate DP rows for typical identifiers/paths (zero heap allocations).
	var hBuf0, hBuf1, cBuf0, cBuf1 [256]int
	var hPrev, hCur, cPrev, cCur []int
	if width <= len(hBuf0) {
		hPrev, hCur = hBuf0[:width], hBuf1[:width]
		cPrev, cCur = cBuf0[:width], cBuf1[:width]
	} else {
		hPrev = make([]int, width)
		hCur = make([]int, width)
		cPrev = make([]int, width)
		cCur = make([]int, width)
	}

	bonusAt := func(idx int) int {
		if bonus != nil && idx < len(bonus) {
			return bonus[idx]
		}
		if idx == 0 {
			return fzfBonusBoundaryWhite
		}
		return 0
	}

	// Row 0: match pat[0]
	p0 := pat[0]
	for k := 0; k < width; k++ {
		ti := firstIdx + k
		if text[ti] == p0 {
			b := bonusAt(ti)
			hPrev[k] = fzfScoreMatch + b*fzfBonusFirstCharMult
			cPrev[k] = b
		} else {
			hPrev[k] = fzfNegInf
			cPrev[k] = 0
		}
	}

	// Rows 1..m-1: Gotoh/fzf-v2 DP with consecutive bonus inheritance.
	for i := 1; i < m; i++ {
		pr := pat[i]
		bestGap := fzfNegInf
		for k := 0; k < width; k++ {
			if bestGap > fzfNegInf {
				bestGap += fzfScoreGapExtension
			}
			if k >= 2 && hPrev[k-2] > fzfNegInf {
				if cand := hPrev[k-2] + fzfScoreGapStart; cand > bestGap {
					bestGap = cand
				}
			}
			ti := firstIdx + k
			if text[ti] != pr {
				hCur[k] = fzfNegInf
				cCur[k] = 0
				continue
			}
			b := bonusAt(ti)
			best := fzfNegInf
			bestC := 0

			// Consecutive match from (i-1, k-1)
			if k > 0 && hPrev[k-1] > fzfNegInf {
				cb := cPrev[k-1]
				if cb < fzfBonusConsecutive {
					cb = fzfBonusConsecutive
				}
				if b >= fzfBonusBoundary && b > cb {
					cb = b
				}
				sc := hPrev[k-1] + fzfScoreMatch + cb
				best = sc
				bestC = cb
			}
			// Non-consecutive gap match from (i-1, <=k-2)
			if bestGap > fzfNegInf {
				sc := bestGap + fzfScoreMatch + b
				if sc > best {
					best = sc
					bestC = b
				}
			}
			hCur[k] = best
			cCur[k] = bestC
		}
		hPrev, hCur = hCur, hPrev
		cPrev, cCur = cCur, cPrev
	}

	bestScore := fzfNegInf
	for k := 0; k < width; k++ {
		if hPrev[k] > bestScore {
			bestScore = hPrev[k]
		}
	}
	if bestScore <= fzfNegInf/2 {
		return 0, 0, false
	}
	// Shorter candidate length tiebreaker
	lenPen := n / 4
	if lenPen > 200 {
		lenPen = 200
	}
	return bestScore - lenPen, firstIdx, true
}

type pyDPCell struct {
	valid       bool
	score       int
	hanziCount  uint8
	fullCount   uint8
	prefixCount uint8
	firstPos    int16
}

func pyCellBetter(a, b pyDPCell) bool {
	if !b.valid {
		return a.valid
	}
	if !a.valid {
		return false
	}
	if a.score != b.score {
		return a.score > b.score
	}
	if a.fullCount != b.fullCount {
		return a.fullCount > b.fullCount
	}
	return a.prefixCount > b.prefixCount
}

func isDigraphInitial(s string) bool {
	if len(s) < 2 || s[1] != 'h' {
		return false
	}
	return s[0] == 'z' || s[0] == 'c' || s[0] == 's'
}

// matchPinyinSyllables performs syllable-anchored DP over PreparedFuzzyText.Units,
// supporting full pinyin ("shengwumo"), initials ("swm"), mixed syllable-prefixes
// ("shengwm", "swmo", "shuinj", "xib", "chuangm"), polyphones, and mixed ASCII+CJK.
func matchPinyinSyllables(p *PreparedFuzzyText, q string) (score int, firstPos int, ok bool) {
	ql := len(q)
	if ql == 0 || ql > 64 || len(p.Units) == 0 {
		return 0, 0, false
	}
	units := p.Units
	if len(units) > 256 {
		units = units[:256]
	}

	var prevMBuf, prevGBuf, curMBuf, nextGBuf [65]pyDPCell
	prevM := prevMBuf[:ql+1]
	prevG := prevGBuf[:ql+1]
	curM := curMBuf[:ql+1]
	nextG := nextGBuf[:ql+1]

	found := false
	bestFinalScore := fzfNegInf
	bestFirstPos := 0

	tryConsumeUnit := func(u fuzzyUnit, base pyDPCell, qi int, startBonus int) {
		if u.isHanzi {
			for _, rd := range u.readings {
				if len(rd) == 0 || rd[0] != q[qi] {
					continue
				}
				rem := ql - qi
				maxK := len(rd)
				if rem < maxK {
					maxK = rem
				}
				matchedK := 1
				for matchedK < maxK && rd[matchedK] == q[qi+matchedK] {
					matchedK++
				}

				// Valid syllable-anchored consumption lengths:
				// 1) Initial (k=1)
				// 2) Digraph initial zh/ch/sh (k=2)
				// 3) Full syllable (k=len(rd))
				// 4) End-of-query partial syllable prefix (qi+matchedK == ql)
				var ks [4]int
				nk := 0
				addK := func(k int) {
					for i := 0; i < nk; i++ {
						if ks[i] == k {
							return
						}
					}
					ks[nk] = k
					nk++
				}
				addK(1)
				if matchedK >= 2 && isDigraphInitial(rd) {
					addK(2)
				}
				if matchedK == len(rd) {
					addK(len(rd))
				}
				if qi+matchedK == ql {
					addK(matchedK)
				}

				for i := 0; i < nk; i++ {
					k := ks[i]
					cand := base
					cand.valid = true
					cand.hanziCount++
					if k == len(rd) {
						cand.fullCount++
						cand.prefixCount++
						cand.score += startBonus + 120 + k*12
					} else if k >= 2 {
						cand.prefixCount++
						cand.score += startBonus + 70 + k*10
					} else {
						cand.score += startBonus + 30
					}
					dst := qi + k
					if pyCellBetter(cand, curM[dst]) {
						curM[dst] = cand
					}
				}
			}
			return
		}

		// Literal ASCII unit mixed inside CJK text (e.g. "MRSA生物膜_D7")
		if u.ch != q[qi] {
			return
		}
		cand := base
		cand.valid = true
		cand.score += startBonus + 35
		dst := qi + 1
		if pyCellBetter(cand, curM[dst]) {
			curM[dst] = cand
		}
	}

	for ui, u := range units {
		clear(curM)

		// Option A: Start a brand new match at this unit (qi = 0).
		// Require ASCII starts to be on a word/segment boundary so we don't start
		// mid-English-word when entering pinyin DP.
		if u.isHanzi || u.isBoundary {
			startBonus := 0
			if ui == 0 {
				startBonus = 80
			} else if u.isBoundary {
				startBonus = 30
			}
			initCell := pyDPCell{valid: true, firstPos: int16(u.runePos)}
			tryConsumeUnit(u, initCell, 0, startBonus)
		}

		// Option B: Extend an active match from prevM (contiguous) or prevG (gapped).
		for qi := 1; qi < ql; qi++ {
			if prevM[qi].valid {
				tryConsumeUnit(u, prevM[qi], qi, 60)
			}
			if prevG[qi].valid {
				b := 0
				if u.isBoundary {
					b = 15
				}
				tryConsumeUnit(u, prevG[qi], qi, b)
			}
		}

		// Record completed matches reaching ql with at least 1 matched Hanzi.
		if fin := curM[ql]; fin.valid && fin.hanziCount > 0 {
			var tier int
			switch {
			case fin.fullCount == fin.hanziCount:
				tier = FuzzyTierPinyinFull
			case fin.fullCount > 0 || fin.prefixCount > 0:
				tier = FuzzyTierPinyinMixed
			default:
				tier = FuzzyTierPinyinInitials
			}
			lenPen := len(p.LowRunes) * 2
			if lenPen > 400 {
				lenPen = 400
			}
			total := tier + fin.score - lenPen
			if !found || total > bestFinalScore {
				found = true
				bestFinalScore = total
				bestFirstPos = int(fin.firstPos)
			}
		}

		// Advance gap table for unit ui+1:
		// prevM[qi] (matched at ui-1, skipped at ui) opens a gap (-20);
		// prevG[qi] (already gapped) extends the gap (-6).
		clear(nextG)
		for qi := 1; qi < ql; qi++ {
			var best pyDPCell
			if prevG[qi].valid {
				c := prevG[qi]
				c.score -= 6
				best = c
			}
			if prevM[qi].valid {
				c := prevM[qi]
				c.score -= 20
				if pyCellBetter(c, best) {
					best = c
				}
			}
			nextG[qi] = best
		}
		prevM, curM = curM, prevM
		prevG, nextG = nextG, prevG
	}

	if !found {
		return 0, 0, false
	}
	return bestFinalScore, bestFirstPos, true
}
