package shell

import "asterlab-mygo-prototype/internal/search"

// Re-export shared CJK+EN fuzzy search primitives from internal/search so shell,
// tools (Pantry/Vivarium), Settings, and AsterNous @ mentions share one zero-alloc engine.
const (
	FuzzyTierExact          = search.FuzzyTierExact
	FuzzyTierPrefix         = search.FuzzyTierPrefix
	FuzzyTierSubstring      = search.FuzzyTierSubstring
	FuzzyTierLiteralFuzzy   = search.FuzzyTierLiteralFuzzy
	FuzzyTierPinyinFull     = search.FuzzyTierPinyinFull
	FuzzyTierPinyinMixed    = search.FuzzyTierPinyinMixed
	FuzzyTierPinyinInitials = search.FuzzyTierPinyinInitials
	FuzzyTierLiteralLoose   = search.FuzzyTierLiteralLoose

	pinyinRangeStart = search.PinyinRangeStart
	pinyinRangeEnd   = search.PinyinRangeEnd
)

type (
	SearchTermKind    = search.SearchTermKind
	SearchTerm        = search.SearchTerm
	ParsedSearchQuery = search.ParsedSearchQuery
	PreparedFuzzyText = search.PreparedFuzzyText
)

const (
	SearchTermFuzzy = search.SearchTermFuzzy
	SearchTermExt   = search.SearchTermExt
	SearchTermTag   = search.SearchTermTag
)

var (
	PinyinForRune          = search.PinyinForRune
	PrimaryPinyinForRune   = search.PrimaryPinyinForRune
	ParseSearchQuery       = search.ParseSearchQuery
	PrepareFuzzyText       = search.PrepareFuzzyText
	GetPreparedFuzzyText   = search.GetPreparedFuzzyText
	FuzzyMatch             = search.FuzzyMatch
	FuzzyMatchPrepared     = search.FuzzyMatchPrepared
	FuzzyMatchTermPrepared = search.FuzzyMatchTermPrepared
	fuzzyMatchSingleTerm   = search.FuzzyMatchSingleTerm
	matchLiteralPrepared   = search.MatchLiteralPrepared
)
