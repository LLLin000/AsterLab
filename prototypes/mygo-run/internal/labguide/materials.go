package labguide

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// PantryStockSnapshot is a lightweight read-only snapshot of a Pantry reagent or biosample.
type PantryStockSnapshot struct {
	ID, Name, Location, BoxSlot, ExpiresOn, Status, Notes string
	RemainingQty, LowStockThreshold                       float64
	QtyUnit                                               string
	MolecularWeight                                       float64 // g/mol if known
}

// MaterialRow represents one aggregated line item in the experiment Materials Table (BOM).
type MaterialRow struct {
	Key           string
	DisplayName   string
	InPantry      bool
	PantryID      string
	Location      string
	BoxSlot       string
	RequiredQty   float64
	RequiredUnit  string
	RemainingQty  float64
	RemainingUnit string
	PrepRecipe    string   // expandable preparation formula if dilution/solution
	Notices       []string // L1 stock/expiry notices only: "余量不足", "已过期", "临期"
	StepRefs      []string

	// Structured spec, calm safety tip & dynamic prep scaling fields.
	Concentration  string  // e.g. "50 mM", "10 mM", "1:1000"
	TargetVolume   string  // e.g. "100 mL", "2 mL", "5 mL"
	SpecSummary    string  // concise right-column summary: "50 mM · 100 mL" / "1:1000 · 5 mL" / "150 μL" / "50 mM"
	PrepAction     string  // 1x human-readable preparation instruction
	SafetyTip      string  // at most 1 concise practical safety tip (empty if non-hazardous)
	CalcMode       string  // "solid" | "liquid" | "dilution" | ""
	BaseSoluteQty  float64 // base solute mass or liquid/stock volume for 1x prep
	BaseSoluteUnit string  // unit of BaseSoluteQty ("g", "mg", "μg", "μL", "mL", "L", ...)
	BaseFinalVolML float64 // final volume in mL for 1x prep
	SoluteMW       float64 // molecular weight in g/mol (0 if N/A)
	SoluteDetail   string  // optional extra metadata e.g. "MW 157.60" or "ρ 1.1004 g/mL"
}

// FormatScaledPrep renders the scaled preparation instruction for multiplier mult
// (e.g. 0.5 / 1 / 2 / 5) without mutating the document source.
func (r MaterialRow) FormatScaledPrep(mult float64) string {
	if mult <= 0 || math.IsNaN(mult) || math.IsInf(mult, 0) {
		mult = 1
	}
	if r.CalcMode == "" || r.BaseSoluteQty <= 0 || r.BaseFinalVolML <= 0 {
		return ""
	}
	finalVolStr := formatVolFromML(r.BaseFinalVolML * mult)
	switch r.CalcMode {
	case "solid":
		massG := qtyToGrams(r.BaseSoluteQty, r.BaseSoluteUnit) * mult
		massStr := formatScaledMass(massG)
		suffix := ""
		if r.SoluteMW > 0 {
			suffix = fmt.Sprintf(" (MW %.2f)", r.SoluteMW)
		}
		return fmt.Sprintf("称取 %s%s，定容至 %s", massStr, suffix, finalVolStr)
	case "liquid":
		volUL := qtyToUL(r.BaseSoluteQty, r.BaseSoluteUnit) * mult
		label := "纯液"
		if strings.Contains(r.SoluteDetail, "%") {
			label = "原液"
		}
		return fmt.Sprintf("移取 %s %s，定容至 %s", fmtVolFromUL(volUL), label, finalVolStr)
	case "dilution":
		totalUL := r.BaseFinalVolML * 1000.0 * mult
		stockUL := qtyToUL(r.BaseSoluteQty, r.BaseSoluteUnit) * mult
		dilUL := totalUL - stockUL
		if dilUL < 0 {
			dilUL = 0
		}
		return fmt.Sprintf("移取 %s 原液 + %s 稀释液", fmtVolFromUL(stockUL), fmtVolFromUL(dilUL))
	default:
		return ""
	}
}

var (
	reStepHeading       = regexp.MustCompile(`^#{1,4}\s+(.+)$`)
	rePantryLink        = regexp.MustCompile(`\[@([^\]]+)\]\(asterlab://pantry\?code=([^)\s]+)\)`)
	reInlineCalcToken   = regexp.MustCompile(`@([^\s\[\]()]+)\s*\[([^\]]+→[^\]]+)\]`)
	rePantryDotRef      = regexp.MustCompile(`@pantry\.([\p{L}\p{N}_\-]+)`)
	reBareAtMention     = regexp.MustCompile(`@([\p{L}\p{N}_\-]+(?:\s+[\p{L}\p{N}_\-]+)?)`)
	reQtyNear           = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(nL|μL|uL|µL|mL|L|μg|ug|mg|g|kg)\b`)
	reSingleQty         = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)\s*(nL|μL|uL|µL|mL|L|μg|ug|mg|g|kg)?$`)
	reTrailingSolnNoun  = regexp.MustCompile(`(?i)\s*(?:缓冲液|工作液|储备液|母液|原液|溶液|固定液|裂解液|染色液|洗液|孵育液|封闭液|buffer|solution|working\s+solution)\s*$`)
	reTrailingVerbBreak = regexp.MustCompile(`(?i)\s*(?:进行|室温|冰上|过夜|孵育|固定|洗涤|清洗|裂解|重悬|振荡|混匀|静置|离心|培养|处理|滴加|覆盖|浸泡|润洗|冲洗|避光|震荡|摇床|转膜|封闭|显影)\b.*$`)
	reEmbeddedRatioCalc = regexp.MustCompile(`(?i)(@?[\p{L}\p{N}_\-]+)\s+1\s*[:：]\s*(\d+(?:\.\d+)?)\s+(\d+(?:\.\d+)?)\s*(nL|μL|uL|µL|mL|L|纳升|微升|毫升|升)`)
	reEmbeddedMolarPre  = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(pM|nM|μM|uM|µM|mM|(?-i:M)|mol/L|mmol/L|μmol/L|nmol/L)\s+(@?[\p{L}\p{N}_\-]+)\s+(\d+(?:\.\d+)?)\s*(nL|μL|uL|µL|mL|L|纳升|微升|毫升|升)`)
	reEmbeddedMolarPost = regexp.MustCompile(`(?i)(@?[\p{L}\p{N}_\-]+)\s+(\d+(?:\.\d+)?)\s*(pM|nM|μM|uM|µM|mM|(?-i:M)|mol/L|mmol/L|μmol/L|nmol/L)\s+(\d+(?:\.\d+)?)\s*(nL|μL|uL|µL|mL|L|纳升|微升|毫升|升)`)
	reAfterBreakCut     = regexp.MustCompile(`(?i)(?:@|,|，|;|；|。|然后|随后|再|并|加入|补加|添加|倒入|移取|吸取|洗涤|清洗|固定|裂解|孵育|定容|配制|室温|冰上|过夜)`)
	reBeforeBreakCut    = regexp.MustCompile(`(?i)(?:@|,|，|;|；|。|加入|倒入|注入|滴加|补加|添加|移取|吸取|量取|称取|取|用|以|向|为|和|与)`)
)

// qtyDim separates volume vs mass unit families for safe addition.
type qtyDim uint8

const (
	dimNone qtyDim = iota
	dimVol
	dimMass
)

func unitToBase(unit string) (qtyDim, float64, string) {
	u := strings.ToLower(strings.TrimSpace(unit))
	switch u {
	case "nl":
		return dimVol, 1e-3, "μL"
	case "μl", "ul", "µl":
		return dimVol, 1, "μL"
	case "ml":
		return dimVol, 1e3, "μL"
	case "l":
		return dimVol, 1e6, "μL"
	case "ng":
		return dimMass, 1e-6, "mg"
	case "μg", "ug", "µg":
		return dimMass, 1e-3, "mg"
	case "mg":
		return dimMass, 1, "mg"
	case "g":
		return dimMass, 1e3, "mg"
	case "kg":
		return dimMass, 1e6, "mg"
	default:
		return dimNone, 1, unit
	}
}

func qtyToGrams(val float64, unit string) float64 {
	_, factorG := normalizeMassUnit(unit)
	return val * factorG
}

func qtyToUL(val float64, unit string) float64 {
	_, factorUL := normalizeVolUnit(unit)
	return val * factorUL
}

func formatVolFromML(ml float64) string {
	return fmtVolFromUL(ml * 1000.0)
}

func formatScaledMass(g float64) string {
	switch {
	case g >= 1000-1e-6:
		return fmtNumber(g/1000) + " kg"
	case g >= 0.1-1e-9:
		return fmtNumber(g) + " g"
	case g >= 1e-3-1e-12:
		return fmtNumber(g*1e3) + " mg"
	case g >= 1e-6-1e-15:
		return fmtNumber(g*1e6) + " μg"
	default:
		return fmtNumber(g*1e9) + " ng"
	}
}

func formatBaseQty(dim qtyDim, baseVal float64) (float64, string) {
	if baseVal <= 0 {
		return 0, ""
	}
	switch dim {
	case dimVol:
		if baseVal >= 1e6 {
			return roundSig(baseVal/1e6, 4), "L"
		}
		if baseVal >= 1000 {
			return roundSig(baseVal/1000, 4), "mL"
		}
		return roundSig(baseVal, 4), "μL"
	case dimMass:
		if baseVal >= 1e6 {
			return roundSig(baseVal/1e6, 4), "kg"
		}
		if baseVal >= 1000 {
			return roundSig(baseVal/1000, 4), "g"
		}
		return roundSig(baseVal, 4), "mg"
	default:
		return roundSig(baseVal, 4), ""
	}
}

func roundSig(v float64, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}

func convertQty(val float64, fromUnit, toUnit string) (float64, bool) {
	d1, f1, _ := unitToBase(fromUnit)
	d2, f2, _ := unitToBase(toUnit)
	if d1 == dimNone || d1 != d2 {
		return 0, false
	}
	return val * f1 / f2, true
}

func cleanPantryCode(code string) string {
	c := strings.TrimSpace(strings.TrimLeft(code, "@"))
	if strings.HasPrefix(strings.ToLower(c), "pantry.") {
		c = strings.TrimSpace(c[len("pantry."):])
	}
	return c
}

func matchPantry(code, display string, pantry []PantryStockSnapshot) (PantryStockSnapshot, bool) {
	cLow := strings.ToLower(cleanPantryCode(code))
	dLow := strings.ToLower(cleanPantryCode(display))
	for _, p := range pantry {
		if cLow != "" && strings.EqualFold(p.ID, cLow) {
			return p, true
		}
	}
	for _, p := range pantry {
		pName := strings.ToLower(strings.TrimSpace(p.Name))
		if dLow != "" && pName == dLow {
			return p, true
		}
		if cLow != "" && pName == cLow {
			return p, true
		}
	}
	for _, p := range pantry {
		pName := strings.ToLower(strings.TrimSpace(p.Name))
		pNotes := strings.ToLower(p.Notes)
		if cLow != "" && len(cLow) >= 2 && (strings.Contains(pNotes, cLow) || strings.Contains(pName, cLow)) {
			return p, true
		}
		if dLow != "" && len(dLow) >= 2 && strings.Contains(pName, dLow) {
			return p, true
		}
	}
	return PantryStockSnapshot{}, false
}

func appendUniqueStr(dst []string, s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return dst
	}
	for _, cur := range dst {
		if cur == s {
			return dst
		}
	}
	return append(dst, s)
}

func compactSafetyTip(note string) string {
	s := strings.TrimSpace(note)
	if s == "" {
		return ""
	}
	// Take only the first concise clause/sentence.
	for _, sep := range []string{"。", "；", ";"} {
		if i := strings.Index(s, sep); i > 0 {
			s = s[:i]
		}
	}
	return strings.TrimSpace(s)
}

func canonicalChemKey(name string) string {
	cleaned := strings.TrimSpace(strings.TrimLeft(name, "@"))
	if cleaned == "" {
		return ""
	}
	if hz, ok := LookupChemicalHazard(cleaned); ok && hz.CanonicalName != "" {
		return "hz:" + strings.ToLower(hz.CanonicalName)
	}
	if cp, ok := LookupChemProperty(cleaned); ok && cp.CanonicalName != "" {
		return "cp:" + strings.ToLower(cp.CanonicalName)
	}
	return ""
}

func sameCanonicalChem(nameA, nameB string) bool {
	a := strings.TrimSpace(strings.TrimLeft(nameA, "@"))
	b := strings.TrimSpace(strings.TrimLeft(nameB, "@"))
	if a == "" || b == "" {
		return false
	}
	if strings.EqualFold(a, b) {
		return true
	}
	if hA, okA := LookupChemicalHazard(a); okA {
		if hB, okB := LookupChemicalHazard(b); okB && hA.CanonicalName == hB.CanonicalName {
			return true
		}
	}
	if cA, okA := LookupChemProperty(a); okA {
		if cB, okB := LookupChemProperty(b); okB && cA.CanonicalName == cB.CanonicalName {
			return true
		}
	}
	return false
}

func normalizeQtyUnit(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "ul", "µl", "μl", "微升":
		return "μL"
	case "ml", "毫升":
		return "mL"
	case "l", "升":
		return "L"
	case "nl", "纳升":
		return "nL"
	case "ug", "µg", "μg":
		return "μg"
	case "ng":
		return "ng"
	case "mg":
		return "mg"
	case "g":
		return "g"
	case "kg":
		return "kg"
	default:
		return raw
	}
}

func parseQtyFromText(text string) (float64, string, bool) {
	m := reQtyNear.FindStringSubmatch(text)
	if len(m) < 3 {
		return 0, "", false
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil || val <= 0 {
		return 0, "", false
	}
	return val, normalizeQtyUnit(m[2]), true
}

func parseLastQtyFromText(text string) (float64, string, bool) {
	all := reQtyNear.FindAllStringSubmatch(text, -1)
	if len(all) == 0 {
		return 0, "", false
	}
	m := all[len(all)-1]
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil || val <= 0 {
		return 0, "", false
	}
	return val, normalizeQtyUnit(m[2]), true
}

func extractAdjacentQty(line string, start, end int) (float64, string, bool) {
	// 1. Check immediate text right after reagent (e.g. "RIPA 裂解液 150 μL").
	after := line[end:]
	if loc := reAfterBreakCut.FindStringIndex(after); loc != nil {
		after = after[:loc[0]]
	}
	trimmedAfter := strings.TrimLeft(after, " \t:：")
	if m := reQtyNear.FindStringSubmatchIndex(trimmedAfter); m != nil && m[0] == 0 {
		if qv, qu, ok := parseQtyFromText(trimmedAfter); ok {
			return qv, qu, true
		}
	}

	// 2. Check immediate text right before reagent (e.g. "加入 150 μL RIPA 裂解液").
	before := line[:start]
	if all := reBeforeBreakCut.FindAllStringIndex(before, -1); len(all) > 0 {
		before = before[all[len(all)-1][1]:]
	}
	if qv, qu, ok := parseLastQtyFromText(before); ok {
		return qv, qu, true
	}

	// 3. Fallback: remaining short window after reagent before verb/clause break.
	return parseQtyFromText(after)
}

func parseStockAmountFromTokenBody(body string) (float64, string, bool) {
	parts := strings.Split(body, "→")
	if len(parts) < 2 {
		return 0, "", false
	}
	rhs := strings.TrimSpace(parts[1])
	// Take the first quantity on the RHS (stock volume or reagent mass).
	return parseQtyFromText(rhs)
}

func parseTokenSpecLHS(body string) (conc, targetVol string) {
	parts := strings.Split(body, "→")
	if len(parts) == 0 {
		return "", ""
	}
	lhs := strings.TrimSpace(parts[0])
	segs := strings.Split(lhs, "·")
	if len(segs) >= 1 {
		conc = strings.TrimSpace(segs[0])
	}
	if len(segs) >= 2 {
		targetVol = strings.TrimSpace(segs[1])
	}
	return conc, targetVol
}

func isValidBareMentionBoundary(line string, start int) bool {
	if start == 0 {
		return true
	}
	prev := line[start-1]
	// Ignore emails like test@example.com, Markdown links (#plate-1), and #@步骤.
	if prev == '#' || prev == '[' || prev == '(' || prev == '/' {
		return false
	}
	if prev < 128 && (unicode.IsLetter(rune(prev)) || unicode.IsDigit(rune(prev)) || prev == '.' || prev == '_' || prev == '-') {
		return false
	}
	return true
}

func findPlainPantryMatch(line string, name string, covered []bool) (int, int, bool) {
	lowerLine := strings.ToLower(line)
	lowerName := strings.ToLower(strings.TrimSpace(name))
	if lowerName == "" {
		return 0, 0, false
	}
	asciiOnly := isPureASCII(lowerName)
	idx := 0
	for {
		pos := strings.Index(lowerLine[idx:], lowerName)
		if pos < 0 {
			return 0, 0, false
		}
		start := idx + pos
		end := start + len(lowerName)
		overlap := false
		for i := start; i < end && i < len(covered); i++ {
			if covered[i] {
				overlap = true
				break
			}
		}
		boundaryOK := true
		if asciiOnly {
			if start > 0 {
				r, _ := utf8.DecodeLastRuneInString(lowerLine[:start])
				if isASCIIWordOrCompoundJoiner(r) {
					boundaryOK = false
				}
			}
			if boundaryOK && end < len(lowerLine) {
				r, _ := utf8.DecodeRuneInString(lowerLine[end:])
				if isASCIIWordOrCompoundJoiner(r) {
					boundaryOK = false
				}
			}
		}
		if !overlap && boundaryOK {
			return start, end, true
		}
		idx = start + 1
		if idx >= len(lowerLine) {
			return 0, 0, false
		}
	}
}

type clauseSpan struct {
	start, end int
	text       string
}

func splitClausesOutsideParens(line string) []clauseSpan {
	var out []clauseSpan
	depth := 0
	segStart := 0
	for i, r := range line {
		switch r {
		case '(', '（':
			depth++
		case ')', '）':
			if depth > 0 {
				depth--
			}
		case '。', '；', ';', '，', ',':
			if depth == 0 {
				seg := strings.TrimSpace(line[segStart:i])
				if seg != "" {
					out = append(out, clauseSpan{start: segStart, end: i, text: seg})
				}
				segStart = i + len(string(r))
			}
		}
	}
	if segStart < len(line) {
		seg := strings.TrimSpace(line[segStart:])
		if seg != "" {
			out = append(out, clauseSpan{start: segStart, end: len(line), text: seg})
		}
	}
	return out
}

func cleanClauseForCalc(s string) string {
	cur := strings.TrimSpace(s)
	cur = strings.Trim(cur, " \t*`\"'“”‘’。！!？?")
	// Trim trailing solution nouns like "缓冲液" / "buffer" / "溶液"
	for i := 0; i < 2; i++ {
		next := strings.TrimSpace(reTrailingSolnNoun.ReplaceAllString(cur, ""))
		if next == cur {
			break
		}
		cur = next
	}
	// Trim trailing verb phrases like "孵育 1 h" / "固定 10 min"
	if idx := reTrailingVerbBreak.FindStringIndex(cur); idx != nil && idx[0] > 0 {
		cand := strings.TrimSpace(cur[:idx[0]])
		if cand != "" {
			cur = cand
		}
	}
	return strings.TrimSpace(cur)
}

func extractConcFromSuggestion(s InlineCalcSuggestion) string {
	switch s.Kind {
	case "dilution":
		if m := reEmbeddedRatioCalc.FindStringSubmatch(s.InputSpan); len(m) >= 3 {
			return "1:" + m[2]
		}
		if i := strings.Index(s.InlineToken, "["); i >= 0 {
			if j := strings.Index(s.InlineToken[i:], "·"); j > 0 {
				return strings.TrimSpace(s.InlineToken[i+1 : i+j])
			}
		}
	case "molarity", "normality", "pct_soln", "stock_to_work", "mass_conc":
		if i := strings.Index(s.InlineToken, "["); i >= 0 {
			if j := strings.Index(s.InlineToken[i:], "·"); j > 0 {
				return strings.TrimSpace(s.InlineToken[i+1 : i+j])
			}
		}
	}
	return ""
}

type lineCalcHit struct {
	sug        InlineCalcSuggestion
	start, end int
}

func extractLineCalcHits(raw string, covered []bool, pantry []PantryStockSnapshot) []lineCalcHit {
	var hits []lineCalcHit
	clauses := splitClausesOutsideParens(raw)
	isOverlapping := func(s, e int) bool {
		for i := s; i < e && i < len(covered); i++ {
			if covered[i] {
				return true
			}
		}
		return false
	}

	for _, cl := range clauses {
		if isOverlapping(cl.start, cl.end) {
			continue
		}
		cleaned := cleanClauseForCalc(cl.text)
		if cleaned != "" {
			if sug, ok := SuggestInlineCalcWithPantry(cleaned, pantry); ok && sug.Status == "ok" && sug.Kind != "reverse_conc" && strings.TrimSpace(sug.ReagentRef) != "" {
				s, e := cl.start, cl.end
				if pos := strings.Index(raw[cl.start:cl.end], sug.InputSpan); pos >= 0 && sug.InputSpan != "" {
					s = cl.start + pos
					e = s + len(sug.InputSpan)
				}
				hits = append(hits, lineCalcHit{sug: sug, start: s, end: e})
				continue
			}
		}
		// Embedded pattern fallback for prose sentences like "使用 @Anti-Akt 1:1000 5 mL 室温孵育".
		sub := raw[cl.start:cl.end]
		matched := false
		for _, re := range []*regexp.Regexp{reEmbeddedRatioCalc, reEmbeddedMolarPre, reEmbeddedMolarPost} {
			for _, loc := range re.FindAllStringIndex(sub, -1) {
				s, e := cl.start+loc[0], cl.start+loc[1]
				if isOverlapping(s, e) {
					continue
				}
				phrase := strings.TrimSpace(raw[s:e])
				if sug, ok := SuggestInlineCalcWithPantry(phrase, pantry); ok && sug.Status == "ok" && strings.TrimSpace(sug.ReagentRef) != "" {
					hits = append(hits, lineCalcHit{sug: sug, start: s, end: e})
					matched = true
				}
			}
			if matched {
				break
			}
		}
	}
	return hits
}

func applySuggestionToRow(a *bomAccum, s InlineCalcSuggestion) {
	if s.Status != "ok" {
		return
	}
	if s.FinalVolVal > 0 && s.FinalVolUnit != "" {
		a.row.TargetVolume = fmtNumber(s.FinalVolVal) + " " + s.FinalVolUnit
		a.row.BaseFinalVolML = qtyToUL(s.FinalVolVal, s.FinalVolUnit) / 1000.0
	}
	if c := extractConcFromSuggestion(s); c != "" {
		a.row.Concentration = c
	}
	switch {
	case s.Kind == "dilution" || s.Kind == "stock_to_work" || s.PrepMode == "dilute" || s.PrepMode == "pct_vv":
		a.row.CalcMode = "dilution"
		if s.StockVolUL > 0 {
			volStr := fmtVolFromUL(s.StockVolUL)
			parts := strings.Fields(volStr)
			if len(parts) == 2 {
				if v, err := strconv.ParseFloat(parts[0], 64); err == nil {
					a.row.BaseSoluteQty = v
					a.row.BaseSoluteUnit = parts[1]
				}
			}
			if a.row.BaseSoluteQty <= 0 {
				a.row.BaseSoluteQty = s.StockVolUL
				a.row.BaseSoluteUnit = "μL"
			}
		}
		if s.DensityUsed > 0 {
			a.row.SoluteDetail = fmt.Sprintf("ρ %s g/mL", fmtConst(s.DensityUsed))
		}
	case s.PrepMode == "pipette":
		a.row.CalcMode = "liquid"
		if s.StockVolUL > 0 {
			volStr := fmtVolFromUL(s.StockVolUL)
			parts := strings.Fields(volStr)
			if len(parts) == 2 {
				if v, err := strconv.ParseFloat(parts[0], 64); err == nil {
					a.row.BaseSoluteQty = v
					a.row.BaseSoluteUnit = parts[1]
				}
			}
			if a.row.BaseSoluteQty <= 0 {
				a.row.BaseSoluteQty = s.StockVolUL
				a.row.BaseSoluteUnit = "μL"
			}
		}
		if s.MWUsed > 0 {
			a.row.SoluteMW = s.MWUsed
		}
		if s.PurityUsed > 0 && s.PurityUsed < 99.9 {
			a.row.SoluteDetail = fmt.Sprintf("%s%% w/w · ρ %s g/mL", fmtNumber(s.PurityUsed), fmtConst(s.DensityUsed))
		} else if s.DensityUsed > 0 {
			a.row.SoluteDetail = fmt.Sprintf("ρ %s g/mL", fmtConst(s.DensityUsed))
		}
	case s.PrepMode == "weigh" || s.PrepMode == "pct_wv":
		a.row.CalcMode = "solid"
		if s.MassG > 0 {
			massStr := formatScaledMass(s.MassG)
			parts := strings.Fields(massStr)
			if len(parts) == 2 {
				if v, err := strconv.ParseFloat(parts[0], 64); err == nil {
					a.row.BaseSoluteQty = v
					a.row.BaseSoluteUnit = parts[1]
				}
			}
			if a.row.BaseSoluteQty <= 0 {
				a.row.BaseSoluteQty = s.MassG
				a.row.BaseSoluteUnit = "g"
			}
		}
		if (s.Kind == "molarity" || s.Kind == "normality") && s.MWUsed > 0 {
			a.row.SoluteMW = s.MWUsed
			a.row.SoluteDetail = fmt.Sprintf("MW %.2f", s.MWUsed)
		}
	}
	if pa := a.row.FormatScaledPrep(1); pa != "" {
		a.row.PrepAction = pa
	}
	if a.row.PrepRecipe == "" && s.InlineToken != "" {
		if i := strings.Index(s.InlineToken, "["); i >= 0 {
			if j := strings.LastIndex(s.InlineToken, "]"); j > i {
				a.row.PrepRecipe = strings.TrimSpace(s.InlineToken[i+1 : j])
			}
		}
	}
}

func buildSpecSummary(r MaterialRow) string {
	switch {
	case r.Concentration != "" && r.TargetVolume != "":
		return r.Concentration + " · " + r.TargetVolume
	case r.Concentration != "":
		return r.Concentration
	case r.TargetVolume != "":
		return r.TargetVolume
	case r.RequiredQty > 0 && r.RequiredUnit != "":
		return fmtNumber(r.RequiredQty) + " " + r.RequiredUnit
	default:
		return ""
	}
}

type bomAccum struct {
	row      MaterialRow
	dim      qtyDim
	baseSum  float64
	pantry   PantryStockSnapshot
	hasStock bool
}

// BuildMaterialsTable scans an AsterML document in sub-millisecond time and aggregates
// all @reagent mentions, @pantry.<id> references, plain-text pantry reagents, inline
// chemical calculations (205-compound DB + dilution/molarity/%), and concise safety tips.
// Calm L1 Notices are emitted ONLY for stock/expiry alerts ("余量不足", "已过期", "临期").
func BuildMaterialsTable(docSource string, pantry []PantryStockSnapshot, asOf time.Time) []MaterialRow {
	if strings.TrimSpace(docSource) == "" {
		return nil
	}
	if asOf.IsZero() {
		asOf = time.Now()
	}
	asOfDay := time.Date(asOf.Year(), asOf.Month(), asOf.Day(), 0, 0, 0, 0, asOf.Location())

	// Sort plain-text pantry candidates longest-name-first so "PBS 缓冲液" beats "PBS".
	plainCandidates := make([]PantryStockSnapshot, 0, len(pantry))
	for _, p := range pantry {
		if len([]rune(strings.TrimSpace(p.Name))) >= 2 {
			plainCandidates = append(plainCandidates, p)
		}
	}
	sort.Slice(plainCandidates, func(i, j int) bool {
		return len([]rune(strings.TrimSpace(plainCandidates[i].Name))) > len([]rune(strings.TrimSpace(plainCandidates[j].Name)))
	})

	var order []string
	acc := make(map[string]*bomAccum)

	getOrCreate := func(code, display string) *bomAccum {
		cClean := cleanPantryCode(code)
		dClean := cleanPantryCode(display)
		matched, ok := matchPantry(cClean, dClean, pantry)
		var key string
		if ok {
			key = "pantry:" + strings.ToLower(matched.ID)
		} else {
			if ck := canonicalChemKey(dClean); ck != "" {
				key = "chem:" + ck
			} else if ck := canonicalChemKey(cClean); ck != "" {
				key = "chem:" + ck
			} else {
				key = "ref:" + strings.ToLower(strings.TrimSpace(dClean))
				if key == "ref:" {
					key = "ref:" + strings.ToLower(strings.TrimSpace(cClean))
				}
			}
		}
		if existing, exists := acc[key]; exists {
			return existing
		}
		// Fallback dedup across already-created non-pantry rows with same canonical chemical.
		if !ok {
			checkName := dClean
			if checkName == "" {
				checkName = cClean
			}
			for _, k := range order {
				cur := acc[k]
				if sameCanonicalChem(cur.row.DisplayName, checkName) {
					return cur
				}
			}
		}
		item := &bomAccum{
			row: MaterialRow{
				Key:         key,
				DisplayName: strings.TrimSpace(dClean),
			},
			hasStock: ok,
			pantry:   matched,
		}
		if item.row.DisplayName == "" {
			item.row.DisplayName = strings.TrimSpace(cClean)
		}
		if ok {
			item.row.InPantry = true
			item.row.PantryID = matched.ID
			item.row.DisplayName = matched.Name
			item.row.Location = matched.Location
			item.row.BoxSlot = matched.BoxSlot
			item.row.RemainingQty = matched.RemainingQty
			item.row.RemainingUnit = matched.QtyUnit
		}
		order = append(order, key)
		acc[key] = item
		return item
	}

	attachSafetyTip := func(a *bomAccum, name string) {
		if a.row.SafetyTip != "" {
			return
		}
		if hz, ok := LookupChemicalHazard(name); ok {
			a.row.SafetyTip = compactSafetyTip(hz.Note)
		}
	}

	addQty := func(a *bomAccum, val float64, unit string) {
		if val <= 0 || unit == "" {
			return
		}
		d, factor, _ := unitToBase(unit)
		if d == dimNone {
			if a.row.RequiredUnit == "" {
				a.row.RequiredQty += val
				a.row.RequiredUnit = unit
			}
			return
		}
		if a.dim == dimNone {
			a.dim = d
			a.baseSum = val * factor
		} else if a.dim == d {
			a.baseSum += val * factor
		}
	}

	currentStep := ""
	inFence := false
	lines := strings.Split(docSource, "\n")
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence || trimmed == "" {
			continue
		}
		if hm := reStepHeading.FindStringSubmatch(trimmed); len(hm) >= 2 {
			currentStep = strings.TrimSpace(hm[1])
		}

		// Track covered spans & per-line touched keys so nothing is double-counted.
		covered := make([]bool, len(raw))
		lineKeys := make(map[string]bool)
		markCovered := func(start, end int) {
			if start < 0 {
				start = 0
			}
			if end > len(covered) {
				end = len(covered)
			}
			for i := start; i < end; i++ {
				covered[i] = true
			}
		}

		// 1. Committed inline dilution / molarity tokens: @Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL]
		for _, idx := range reInlineCalcToken.FindAllStringSubmatchIndex(raw, -1) {
			token := strings.TrimSpace(raw[idx[0]:idx[1]])
			name := strings.TrimSpace(raw[idx[2]:idx[3]])
			body := strings.TrimSpace(raw[idx[4]:idx[5]])
			a := getOrCreate(name, name)
			lineKeys[a.row.Key] = true
			if currentStep != "" {
				a.row.StepRefs = appendUniqueStr(a.row.StepRefs, currentStep)
			}
			a.row.PrepRecipe = body
			if conc, tv := parseTokenSpecLHS(body); conc != "" || tv != "" {
				a.row.Concentration = conc
				a.row.TargetVolume = tv
				// Recompute structured fields for dynamic scaling.
				if fQty, fUnit, ok := parseQtyFromText(tv); ok {
					if sug, ok := RecalculateInlineTokenWithPantry(token, fQty, fUnit, pantry); ok && sug.Status == "ok" {
						applySuggestionToRow(a, sug)
					}
				}
			}
			if qv, qu, ok := parseStockAmountFromTokenBody(body); ok {
				addQty(a, qv, qu)
			}
			attachSafetyTip(a, name)
			markCovered(idx[0], idx[1])
		}

		// 2. Canonical AsterLab pantry links: [@DMEM 培养基](asterlab://pantry?code=R-001)
		for _, idx := range rePantryLink.FindAllStringSubmatchIndex(raw, -1) {
			label := strings.TrimSpace(raw[idx[2]:idx[3]])
			rawCode := raw[idx[4]:idx[5]]
			if dec, err := url.QueryUnescape(rawCode); err == nil && dec != "" {
				rawCode = dec
			}
			a := getOrCreate(rawCode, label)
			lineKeys[a.row.Key] = true
			if currentStep != "" {
				a.row.StepRefs = appendUniqueStr(a.row.StepRefs, currentStep)
			}
			after := raw[idx[1]:]
			if cut := strings.IndexAny(after, "@,，;；。"); cut >= 0 {
				after = after[:cut]
			}
			if qv, qu, ok := parseQtyFromText(after); ok {
				addQty(a, qv, qu)
			}
			attachSafetyTip(a, label)
			markCovered(idx[0], idx[1])
		}

		// 3. Canonical @pantry.<codeOrID> references (must run BEFORE reBareAtMention!)
		for _, idx := range rePantryDotRef.FindAllStringSubmatchIndex(raw, -1) {
			start, end := idx[0], idx[1]
			if covered[start] || !isValidBareMentionBoundary(raw, start) {
				continue
			}
			code := strings.TrimSpace(raw[idx[2]:idx[3]])
			if code == "" {
				continue
			}
			// If an unresolved `@pantry.CODE` sits inside a parenthetical cross-reference
			// like `（关联 @pantry.P001）` on a line that already resolved a reagent, skip
			// emitting a noisy bare code row.
			if _, okMatch := matchPantry(cleanPantryCode(code), cleanPantryCode(code), pantry); !okMatch {
				prefix := raw[:start]
				if strings.Contains(prefix, "关联") && (strings.Contains(prefix, "(") || strings.Contains(prefix, "（")) {
					markCovered(start, end)
					continue
				}
			}
			a := getOrCreate(code, code)
			lineKeys[a.row.Key] = true
			if currentStep != "" {
				a.row.StepRefs = appendUniqueStr(a.row.StepRefs, currentStep)
			}
			// Check if immediately followed by dilution/molarity calc, e.g. "@pantry.P001 1:1000 5 mL".
			after := raw[end:]
			if cut := strings.IndexAny(after, "@,，;；。"); cut >= 0 {
				after = after[:cut]
			}
			handledCalc := false
			if sug, ok := SuggestInlineCalcWithPantry(code+" "+cleanClauseForCalc(after), pantry); ok && sug.Status == "ok" && sug.Kind != "reverse_conc" {
				applySuggestionToRow(a, sug)
				if sug.StockVolUL > 0 {
					addQty(a, sug.StockVolUL, "μL")
				} else if sug.MassG > 0 {
					addQty(a, sug.MassG, "g")
				}
				handledCalc = true
				markCovered(start, end+len(after))
			}
			if !handledCalc {
				if qv, qu, ok := parseQtyFromText(after); ok {
					addQty(a, qv, qu)
				}
				markCovered(start, end)
			}
			attachSafetyTip(a, a.row.DisplayName)
		}

		// 4. Natural-language chemical calculations & dilutions on uncovered clauses.
		for _, hit := range extractLineCalcHits(raw, covered, pantry) {
			sug := hit.sug
			refName := strings.TrimSpace(strings.TrimLeft(sug.ReagentRef, "@"))
			if refName == "" {
				continue
			}
			a := getOrCreate(refName, refName)
			lineKeys[a.row.Key] = true
			if currentStep != "" {
				a.row.StepRefs = appendUniqueStr(a.row.StepRefs, currentStep)
			}
			applySuggestionToRow(a, sug)
			// Scientific fix: dilution/liquid prep consumes ACTUAL stock/pure-liquid volume (NOT final volume!).
			if sug.StockVolUL > 0 {
				addQty(a, sug.StockVolUL, "μL")
			} else if sug.MassG > 0 {
				addQty(a, sug.MassG, "g")
			}
			attachSafetyTip(a, refName)
			attachSafetyTip(a, a.row.DisplayName)
			markCovered(hit.start, hit.end)
		}

		// 5. Bare @Reagent mentions (skipping already-covered spans, emails, headings, #plate links).
		for _, idx := range reBareAtMention.FindAllStringSubmatchIndex(raw, -1) {
			start, end := idx[0], idx[1]
			if covered[start] || !isValidBareMentionBoundary(raw, start) {
				continue
			}
			name := strings.TrimSpace(raw[idx[2]:idx[3]])
			if name == "" || strings.HasPrefix(name, "plate-") || strings.EqualFold(name, "pantry") {
				continue
			}
			// Trim trailing quantity accidentally captured as second word (e.g. "@PBS 5mL").
			fields := strings.Fields(name)
			if len(fields) == 2 && reSingleQty.MatchString(fields[1]) {
				name = fields[0]
				end = start + 1 + len(fields[0])
			}
			// Ignore plate/well relation tokens like @plate-1:A1.
			if end < len(raw) && raw[end] == ':' {
				continue
			}
			a := getOrCreate(name, name)
			lineKeys[a.row.Key] = true
			if currentStep != "" {
				a.row.StepRefs = appendUniqueStr(a.row.StepRefs, currentStep)
			}
			after := raw[end:]
			if cut := strings.IndexAny(after, "@,，;；。(（"); cut >= 0 {
				after = after[:cut]
			}
			handledCalc := false
			if sug, ok := SuggestInlineCalcWithPantry("@"+name+" "+cleanClauseForCalc(after), pantry); ok && sug.Status == "ok" && sug.Kind != "reverse_conc" {
				applySuggestionToRow(a, sug)
				if sug.StockVolUL > 0 {
					addQty(a, sug.StockVolUL, "μL")
				} else if sug.MassG > 0 {
					addQty(a, sug.MassG, "g")
				}
				handledCalc = true
				markCovered(start, end+len(after))
			}
			if !handledCalc {
				if qv, qu, ok := parseQtyFromText(after); ok {
					addQty(a, qv, qu)
				}
				markCovered(start, end)
			}
			attachSafetyTip(a, name)
		}

		// 6. Plain-text pantry reagent absorption (merges "关联试剂" into Materials Table).
		for _, p := range plainCandidates {
			key := "pantry:" + strings.ToLower(p.ID)
			if lineKeys[key] {
				continue
			}
			start, end, ok := findPlainPantryMatch(raw, p.Name, covered)
			if !ok {
				continue
			}
			a := getOrCreate(p.ID, p.Name)
			lineKeys[key] = true
			if currentStep != "" {
				a.row.StepRefs = appendUniqueStr(a.row.StepRefs, currentStep)
			}
			if qv, qu, ok := extractAdjacentQty(raw, start, end); ok {
				addQty(a, qv, qu)
			}
			attachSafetyTip(a, p.Name)
			markCovered(start, end)
		}

		// 7. Scan line for uncataloged hazardous chemicals not already captured as a BOM row.
		for _, hz := range ScanLineHazards(raw) {
			tip := compactSafetyTip(hz.Note)
			found := false
			for _, k := range order {
				cur := acc[k]
				if sameCanonicalChem(cur.row.DisplayName, hz.CanonicalName) {
					if cur.row.SafetyTip == "" {
						cur.row.SafetyTip = tip
					}
					found = true
					break
				}
			}
			if !found {
				a := getOrCreate(hz.CanonicalName, hz.CanonicalName)
				if currentStep != "" {
					a.row.StepRefs = appendUniqueStr(a.row.StepRefs, currentStep)
				}
				if a.row.SafetyTip == "" {
					a.row.SafetyTip = tip
				}
			}
		}
	}

	out := make([]MaterialRow, 0, len(order))
	for _, k := range order {
		a := acc[k]
		if a.dim != dimNone && a.baseSum > 0 {
			a.row.RequiredQty, a.row.RequiredUnit = formatBaseQty(a.dim, a.baseSum)
		}
		a.row.SpecSummary = buildSpecSummary(a.row)
		if a.hasStock {
			// Expiry notices (calm L1 — stock/expiry ONLY, never stacked hazard tags).
			if strings.EqualFold(a.pantry.Status, "expired") {
				a.row.Notices = appendUniqueStr(a.row.Notices, "已过期")
			} else if strings.EqualFold(a.pantry.Status, "near_expiry") {
				a.row.Notices = appendUniqueStr(a.row.Notices, "临期")
			}
			if expStr := strings.TrimSpace(a.pantry.ExpiresOn); len(expStr) >= 10 {
				if expDate, err := time.Parse("2006-01-02", expStr[:10]); err == nil {
					days := int(expDate.Sub(asOfDay).Hours() / 24)
					if days < 0 {
						a.row.Notices = appendUniqueStr(a.row.Notices, "已过期")
					} else if days <= 30 {
						a.row.Notices = appendUniqueStr(a.row.Notices, "临期")
					}
				}
			}
			// Low stock threshold check.
			if a.pantry.LowStockThreshold > 0 && a.pantry.RemainingQty <= a.pantry.LowStockThreshold {
				a.row.Notices = appendUniqueStr(a.row.Notices, "余量不足")
			}
			// Insufficient stock check (when units are dimensionally compatible).
			if a.row.RequiredQty > 0 && a.row.RemainingUnit != "" {
				if remInReq, ok := convertQty(a.pantry.RemainingQty, a.row.RemainingUnit, a.row.RequiredUnit); ok {
					if remInReq+1e-9 < a.row.RequiredQty {
						a.row.Notices = appendUniqueStr(a.row.Notices, "余量不足")
					}
				}
			}
			// Attach calm 1-sentence safety tip if known (NOT into Notices).
			attachSafetyTip(a, a.pantry.Name)
		}
		out = append(out, a.row)
	}
	return out
}
