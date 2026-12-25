package labguide

import (
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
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
	Notices       []string // L1 notices only: e.g. "余量不足", "临期", "有毒 · 通风橱"
	StepRefs      []string
}

var (
	reStepHeading      = regexp.MustCompile(`^#{1,4}\s+(.+)$`)
	rePantryLink       = regexp.MustCompile(`\[@([^\]]+)\]\(asterlab://pantry\?code=([^)\s]+)\)`)
	reInlineCalcToken  = regexp.MustCompile(`@([^\s\[\]()]+)\s*\[([^\]]+→[^\]]+)\]`)
	reBareAtMention    = regexp.MustCompile(`@([\p{L}\p{N}_\-]+(?:\s+[\p{L}\p{N}_\-]+)?)`)
	reQtyNear          = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(nL|μL|uL|mL|L|μg|ug|mg|g|kg)\b`)
	reSingleQty        = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)\s*(nL|μL|uL|mL|L|μg|ug|mg|g|kg)?$`)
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

func matchPantry(code, display string, pantry []PantryStockSnapshot) (PantryStockSnapshot, bool) {
	cLow := strings.ToLower(strings.TrimSpace(code))
	dLow := strings.ToLower(strings.TrimSpace(display))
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

func parseQtyFromText(text string) (float64, string, bool) {
	m := reQtyNear.FindStringSubmatch(text)
	if len(m) < 3 {
		return 0, "", false
	}
	val, err := strconv.ParseFloat(m[1], 64)
	if err != nil || val <= 0 {
		return 0, "", false
	}
	unit := m[2]
	switch strings.ToLower(unit) {
	case "ul", "µl":
		unit = "μL"
	case "ml":
		unit = "mL"
	case "l":
		unit = "L"
	case "nl":
		unit = "nL"
	case "ug", "µg":
		unit = "μg"
	case "mg":
		unit = "mg"
	case "g":
		unit = "g"
	case "kg":
		unit = "kg"
	}
	return val, unit, true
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

type bomAccum struct {
	row      MaterialRow
	dim      qtyDim
	baseSum  float64
	pantry   PantryStockSnapshot
	hasStock bool
}

// BuildMaterialsTable scans an AsterML document in sub-millisecond time and aggregates
// all @reagent mentions (summing multi-step quantities with μL↔mL↔L / μg↔mg↔g conversions),
// inline dilution recipes, uncataloged chemical hazards, and matching Pantry stock snapshots.
// Calm L1 Notices are emitted ONLY for low/insufficient stock, near-expiry/expired, or hazards.
func BuildMaterialsTable(docSource string, pantry []PantryStockSnapshot, asOf time.Time) []MaterialRow {
	if strings.TrimSpace(docSource) == "" {
		return nil
	}
	if asOf.IsZero() {
		asOf = time.Now()
	}
	asOfDay := time.Date(asOf.Year(), asOf.Month(), asOf.Day(), 0, 0, 0, 0, asOf.Location())

	var order []string
	acc := make(map[string]*bomAccum)

	getOrCreate := func(code, display string) *bomAccum {
		matched, ok := matchPantry(code, display, pantry)
		var key string
		if ok {
			key = "pantry:" + strings.ToLower(matched.ID)
		} else {
			key = "ref:" + strings.ToLower(strings.TrimSpace(display))
			if key == "ref:" {
				key = "ref:" + strings.ToLower(strings.TrimSpace(code))
			}
		}
		if existing, exists := acc[key]; exists {
			return existing
		}
		item := &bomAccum{
			row: MaterialRow{
				Key:         key,
				DisplayName: strings.TrimSpace(display),
			},
			hasStock: ok,
			pantry:   matched,
		}
		if item.row.DisplayName == "" {
			item.row.DisplayName = strings.TrimSpace(code)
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

		// Track covered spans so bare-@ regex doesn't double-count link/calc mentions.
		covered := make([]bool, len(raw))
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
			name := strings.TrimSpace(raw[idx[2]:idx[3]])
			body := strings.TrimSpace(raw[idx[4]:idx[5]])
			a := getOrCreate(name, name)
			if currentStep != "" {
				a.row.StepRefs = appendUniqueStr(a.row.StepRefs, currentStep)
			}
			a.row.PrepRecipe = body
			if qv, qu, ok := parseStockAmountFromTokenBody(body); ok {
				addQty(a, qv, qu)
			}
			if hz, ok := LookupChemicalHazard(name); ok {
				for _, t := range hz.Tags {
					a.row.Notices = appendUniqueStr(a.row.Notices, t)
				}
			}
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
			if currentStep != "" {
				a.row.StepRefs = appendUniqueStr(a.row.StepRefs, currentStep)
			}
			// Look for a quantity in the immediate window right after the link (up to next @ or punctuation break).
			after := raw[idx[1]:]
			if cut := strings.IndexAny(after, "@,，;；。"); cut >= 0 {
				after = after[:cut]
			}
			if qv, qu, ok := parseQtyFromText(after); ok {
				addQty(a, qv, qu)
			}
			if hz, ok := LookupChemicalHazard(label); ok {
				for _, t := range hz.Tags {
					a.row.Notices = appendUniqueStr(a.row.Notices, t)
				}
			}
			markCovered(idx[0], idx[1])
		}

		// 3. Bare @Reagent mentions (skipping already-covered spans, emails, headings, #plate links).
		for _, idx := range reBareAtMention.FindAllStringSubmatchIndex(raw, -1) {
			start, end := idx[0], idx[1]
			if covered[start] || !isValidBareMentionBoundary(raw, start) {
				continue
			}
			name := strings.TrimSpace(raw[idx[2]:idx[3]])
			if name == "" || strings.HasPrefix(name, "plate-") {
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
			if currentStep != "" {
				a.row.StepRefs = appendUniqueStr(a.row.StepRefs, currentStep)
			}
			after := raw[end:]
			if cut := strings.IndexAny(after, "@,，;；。"); cut >= 0 {
				after = after[:cut]
			}
			if qv, qu, ok := parseQtyFromText(after); ok {
				addQty(a, qv, qu)
			}
			if hz, ok := LookupChemicalHazard(name); ok {
				for _, t := range hz.Tags {
					a.row.Notices = appendUniqueStr(a.row.Notices, t)
				}
			}
			markCovered(start, end)
		}

		// 4. Scan line for uncataloged hazardous chemicals not already captured as a BOM row.
		for _, hz := range ScanLineHazards(raw) {
			// Check if any existing row already represents this canonical chemical.
			found := false
			for _, k := range order {
				cur := acc[k]
				if matchedHz, ok := LookupChemicalHazard(cur.row.DisplayName); ok && matchedHz.CanonicalName == hz.CanonicalName {
					for _, t := range hz.Tags {
						cur.row.Notices = appendUniqueStr(cur.row.Notices, t)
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
				for _, t := range hz.Tags {
					a.row.Notices = appendUniqueStr(a.row.Notices, t)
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
		if a.hasStock {
			// Expiry notices (calm L1).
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
			// Attach hazard tags for pantry name too (if known).
			if hz, ok := LookupChemicalHazard(a.pantry.Name); ok {
				for _, t := range hz.Tags {
					a.row.Notices = appendUniqueStr(a.row.Notices, t)
				}
			}
		}
		out = append(out, a.row)
	}
	return out
}
