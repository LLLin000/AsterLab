package labio

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// InstrumentOCRKind identifies the detected lab image/display category.
type InstrumentOCRKind string

const (
	InstrumentOCRUnknown       InstrumentOCRKind = "unknown"
	InstrumentOCRNanoDrop      InstrumentOCRKind = "nanodrop"
	InstrumentOCRBalance       InstrumentOCRKind = "balance"
	InstrumentOCRPHMeter       InstrumentOCRKind = "ph_meter"
	InstrumentOCRReagentBottle InstrumentOCRKind = "reagent_bottle"
)

// NanoDropRow represents one parsed sample row from a NanoDrop or UV-Vis
// spectrophotometer table.
type NanoDropRow struct {
	Sample         string  `json:"sample"`
	ConcNgUL       float64 `json:"concNgUL"`
	HasConc        bool    `json:"hasConc"`
	A260280        float64 `json:"a260280"`
	HasA260280     bool    `json:"hasA260280"`
	A260230        float64 `json:"a260230"`
	HasA260230     bool    `json:"hasA260230"`
	ConcUnitRaw    string  `json:"concUnitRaw,omitempty"`
	RawLine        string  `json:"rawLine"`
	ConfidenceNote string  `json:"confidenceNote,omitempty"`
}

// BalanceReading holds a structured analytical/precision balance reading.
type BalanceReading struct {
	Value             float64 `json:"value"`
	HasValue          bool    `json:"hasValue"`
	Unit              string  `json:"unit,omitempty"` // g | mg | μg | kg
	Stable            bool    `json:"stable"`
	SevenSegSuspected bool    `json:"sevenSegSuspected"`
	RawText           string  `json:"rawText"`
}

// PHReading holds a structured pH meter display reading.
type PHReading struct {
	PH       float64 `json:"ph"`
	HasPH    bool    `json:"hasPH"`
	TempC    float64 `json:"tempC"`
	HasTempC bool    `json:"hasTempC"`
	ATC      bool    `json:"atc"`
	RawText  string  `json:"rawText"`
}

// InstrumentOCRResult is the structured output of ParseInstrumentOCR, ready
// for direct handoff to lab tables or AsterNous's ExtractReagentFromPastedText.
type InstrumentOCRResult struct {
	Kind           InstrumentOCRKind `json:"kind"`
	NormalizedText string            `json:"normalizedText"`
	EngineLang     string            `json:"engineLang,omitempty"`
	Warnings       []OCRWarn         `json:"warnings,omitempty"`
	Hints          []string          `json:"hints,omitempty"`
	NanoDrop       []NanoDropRow     `json:"nanodrop,omitempty"`
	Balance        *BalanceReading   `json:"balance,omitempty"`
	PH             *PHReading        `json:"ph,omitempty"`
	// ReagentText is clean normalized multi-line text ready to feed straight
	// into AsterNous pkg/source.ExtractReagentFromPastedText.
	ReagentText string `json:"reagentText,omitempty"`
}

var (
	reNDHeaderCue   = regexp.MustCompile(`(?i)(?:nanodrop|260\s*/\s*280|260\s*/\s*230|ng\s*/\s*[μµupgw]l|核酸浓度|分光光度)`)
	reNDUnitToken   = regexp.MustCompile(`(?i)\b(ng/[μµupg]l|μg/ml|ug/ml)\b`)
	reNDNumToken    = regexp.MustCompile(`^-?\d+(?:\.\d+)?$`)
	reNDHeaderWord  = regexp.MustCompile(`(?i)^(?:sample|name|id|conc|concentration|ng/[μµupg]l|a260/?280|a260/?230|260/?280|260/?230|a260|a280|a230|factor|样品|名称|浓度|比值|#)$`)
	reBalCue        = regexp.MustCompile(`(?i)\b(?:stable|stability|tare|net|gross|balance|mettler|sartorius|ohaus)\b|天平|稳定|去皮|净重|毛重`)
	reBalValueUnit  = regexp.MustCompile(`(-?\d+(?:\.\d+)?)\s*(μg|µg|ug|mg|kg|g)(?:\b|$)`)
	reBalOnlyUnit   = regexp.MustCompile(`(?:^|\s)(μg|µg|ug|mg|kg|g)(?:\s|$)`)
	reBalAnyNumber  = regexp.MustCompile(`\d+(?:\.\d+)?`)
	rePHCue         = regexp.MustCompile(`(?i)(?:^|[\s:：(（])pH(?:\b|[\s:=：=]*\d)`)
	rePHValue       = regexp.MustCompile(`(?i)\bpH\s*[:=]?\s*(-?\d+(?:\.\d+)?)`)
	rePHStandalone  = regexp.MustCompile(`^\s*(\d{1,2}\.\d{1,2})\s*$`)
	reTempC         = regexp.MustCompile(`(-?\d+(?:\.\d+)?)\s*°\s*C`)
	reATC           = regexp.MustCompile(`(?i)\bATC\b`)
	reReagentCue    = regexp.MustCompile(`(?i)(?:cat(?:alog)?\.?\s*(?:no\.?|#)|cas\s*[:#]?\s*\d{2,7}-\d{2}-\d|lot\s*(?:no\.?|#)|batch\s*(?:no\.?|#)|exp(?:iry)?\.?|store\s+at|storage|sigma|aladdin|macklin|sinopharm|beyotime|solarbio|vazyme|sangon|cst|cell\s+signaling|货号|批号|有效期|保存|储存|分析纯|化学纯|国药|阿拉丁|麦克林|碧云天|索莱宝|诺唯赞|生工|乙醇|缓冲|裂解液)`)
	reHasAnyPackVol = regexp.MustCompile(`(?i)\b\d+(?:\.\d+)?\s*(?:mL|μL|µL|uL|pL|gL|L|mg|g|kg)\b`)
)

// ParseInstrumentOCR classifies an OCRDocument into one of the four high-frequency
// lab image types (NanoDrop table, analytical balance, pH meter, reagent bottle)
// and extracts structured fields without mutating suspicious tokens.
func ParseInstrumentOCR(doc *OCRDocument) InstrumentOCRResult {
	res := InstrumentOCRResult{
		Kind: InstrumentOCRUnknown,
	}
	if doc == nil {
		return res
	}

	// Ensure normalization & warnings have been computed (idempotent).
	work := cloneOCRDoc(doc)
	PostProcessOCRDocument(&work)

	lines := make([]string, 0, len(work.Lines))
	for _, ln := range work.Lines {
		if t := strings.TrimSpace(ln.Text); t != "" {
			lines = append(lines, t)
		}
	}
	joined := strings.Join(lines, "\n")
	res.NormalizedText = joined
	res.EngineLang = work.EngineLang
	res.Warnings = append(res.Warnings, work.Warnings...)

	// 1. NanoDrop / Spectrophotometer table
	if rows, matched := parseNanoDropLines(lines, res.Warnings); matched {
		res.Kind = InstrumentOCRNanoDrop
		res.NanoDrop = rows
		return res
	}

	// 2. pH Meter display (checked before balance so "pH 7.42 23.8 °C" never looks like a weight)
	if ph, matched := parsePHMeterLines(lines, &res); matched {
		res.Kind = InstrumentOCRPHMeter
		res.PH = ph
		return res
	}

	// 3. Analytical / precision balance (including explicit 7-segment display rejection)
	if bal, matched := parseBalanceLines(lines, joined, &res); matched {
		res.Kind = InstrumentOCRBalance
		res.Balance = bal
		return res
	}

	// 4. Reagent bottle label (ready for AsterNous ExtractReagentFromPastedText)
	if isReagentBottle(joined) {
		res.Kind = InstrumentOCRReagentBottle
		res.ReagentText = joined
		return res
	}

	if joined != "" {
		res.ReagentText = joined
	}
	return res
}

func cloneOCRDoc(doc *OCRDocument) OCRDocument {
	out := OCRDocument{
		EngineLang: doc.EngineLang,
		ElapsedMs:  doc.ElapsedMs,
		RawText:    doc.RawText,
	}
	if len(doc.Lines) > 0 {
		out.Lines = make([]OCRLine, len(doc.Lines))
		copy(out.Lines, doc.Lines)
	}
	if len(doc.Warnings) > 0 {
		out.Warnings = make([]OCRWarn, len(doc.Warnings))
		copy(out.Warnings, doc.Warnings)
	}
	return out
}

// --- 1. NanoDrop / Spectrophotometer table parser -----------------------------

func parseNanoDropLines(lines []string, warns []OCRWarn) ([]NanoDropRow, bool) {
	if len(lines) == 0 {
		return nil, false
	}
	hasHeaderCue := false
	headerUnit := ""
	for _, ln := range lines {
		if reNDHeaderCue.MatchString(ln) {
			hasHeaderCue = true
			if u := reNDUnitToken.FindString(ln); u != "" {
				headerUnit = u
			}
		}
	}
	hasUnitWarn := false
	for _, w := range warns {
		if w.Code == "suspicious_unit_pl" || w.Code == "suspicious_unit_gl" {
			hasUnitWarn = true
			break
		}
	}

	var rows []NanoDropRow
	for _, ln := range lines {
		row, ok := parseSingleNanoDropRow(ln, headerUnit, hasUnitWarn)
		if ok {
			rows = append(rows, row)
		}
	}
	if hasHeaderCue && len(rows) > 0 {
		return rows, true
	}
	// Fallback when header cropped out: require at least 2 clean numeric rows
	// carrying realistic A260/280 ratio values (0.5..3.5).
	if len(rows) >= 2 {
		ratioOK := 0
		for _, r := range rows {
			if r.HasA260280 && r.A260280 >= 0.5 && r.A260280 <= 3.5 {
				ratioOK++
			}
		}
		if ratioOK >= 2 {
			return rows, true
		}
	}
	return nil, false
}

func parseSingleNanoDropRow(line, headerUnit string, hasUnitWarn bool) (NanoDropRow, bool) {
	fields := strings.Fields(line)
	if len(fields) < 3 {
		return NanoDropRow{}, false
	}
	// Skip header rows composed mostly of known column names.
	headerHits := 0
	for _, f := range fields {
		clean := strings.Trim(f, "()（）:：|,;")
		if reNDHeaderWord.MatchString(clean) {
			headerHits++
		}
	}
	if headerHits >= 2 {
		return NanoDropRow{}, false
	}

	// Collect numeric columns from the right; everything before them is the sample name.
	var nums []float64
	firstNumIdx := -1
	for i := len(fields) - 1; i >= 0; i-- {
		tok := strings.Trim(fields[i], ",;")
		if reNDNumToken.MatchString(tok) {
			v, err := strconv.ParseFloat(tok, 64)
			if err == nil {
				nums = append([]float64{v}, nums...)
				firstNumIdx = i
				continue
			}
		}
		break
	}
	if len(nums) < 2 || firstNumIdx <= 0 {
		return NanoDropRow{}, false
	}

	sample := strings.TrimSpace(strings.Join(fields[:firstNumIdx], " "))
	if sample == "" {
		return NanoDropRow{}, false
	}
	row := NanoDropRow{
		Sample:      sample,
		ConcNgUL:    nums[0],
		HasConc:     true,
		ConcUnitRaw: headerUnit,
		RawLine:     line,
	}
	if len(nums) >= 2 {
		row.A260280 = nums[1]
		row.HasA260280 = true
	}
	if len(nums) >= 3 {
		row.A260230 = nums[2]
		row.HasA260230 = true
	}
	if hasUnitWarn && (strings.EqualFold(headerUnit, "ng/pL") || strings.EqualFold(headerUnit, "ng/gL")) {
		row.ConfidenceNote = "表头浓度单位疑似误读（可能为 ng/μL），请核对"
	}
	return row, true
}

// --- 2. pH Meter parser -------------------------------------------------------

func parsePHMeterLines(lines []string, res *InstrumentOCRResult) (*PHReading, bool) {
	joined := strings.Join(lines, "\n")
	if !rePHCue.MatchString(joined) {
		return nil, false
	}
	// Do not hijack reagent bottle labels like "PBS Buffer pH 7.4\nCat. No. P1020\n500 mL".
	hasATC := reATC.MatchString(joined)
	hasTemp := reTempC.MatchString(joined)
	if reReagentCue.MatchString(joined) && !hasATC && !hasTemp {
		return nil, false
	}
	reading := &PHReading{
		ATC:     hasATC,
		RawText: joined,
	}
	if m := rePHValue.FindStringSubmatch(joined); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			reading.PH = v
			reading.HasPH = true
		}
	} else {
		// Multi-line LCD layouts sometimes place "pH" on one line and "7.42" alone on another.
		for _, ln := range lines {
			if m := rePHStandalone.FindStringSubmatch(ln); m != nil {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v >= 0 && v <= 14 {
					reading.PH = v
					reading.HasPH = true
					break
				}
			}
		}
	}
	if m := reTempC.FindStringSubmatch(joined); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			reading.TempC = v
			reading.HasTempC = true
		}
	}
	if !reading.HasPH && !reading.HasTempC && !reading.ATC {
		return nil, false
	}
	if reading.HasPH && (reading.PH < 0 || reading.PH > 14) {
		res.Warnings = append(res.Warnings, OCRWarn{
			Code:    "ph_out_of_range",
			Message: fmt.Sprintf("识别到异常 pH 值 %.2f（正常范围 0–14），请人工核对小数点或读数", reading.PH),
			LineIdx: -1,
			Token:   fmt.Sprintf("%.2f", reading.PH),
		})
	}
	return reading, true
}

// --- 3. Analytical Balance parser (with explicit 7-seg rejection) -------------

func parseBalanceLines(lines []string, joined string, res *InstrumentOCRResult) (*BalanceReading, bool) {
	hasCue := reBalCue.MatchString(joined)
	stable := strings.Contains(strings.ToUpper(joined), "STABLE") || strings.Contains(joined, "稳定")

	// Try direct value + mass unit match first.
	if m := reBalValueUnit.FindStringSubmatch(joined); m != nil {
		// Avoid misclassifying reagent bottles (e.g. "CAS 64-17-5\n无水乙醇\n500 g") as balances
		// unless explicit balance cue (STABLE / TARE / NET / 天平) is present.
		if !hasCue && isReagentBottle(joined) {
			return nil, false
		}
		// Avoid classifying a single multi-line doc with no balance cues and > 4 lines.
		if !hasCue && len(lines) > 4 {
			return nil, false
		}
		val, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return nil, false
		}
		unit := normalizeBalanceUnit(m[2])
		return &BalanceReading{
			Value:    val,
			HasValue: true,
			Unit:     unit,
			Stable:   stable,
			RawText:  joined,
		}, true
	}

	// Explicit 7-segment LCD rejection: saw STABLE (or balance cue) without any readable number!
	if hasCue && !reBalAnyNumber.MatchString(joined) {
		unit := ""
		if mu := reBalOnlyUnit.FindStringSubmatch(joined); mu != nil {
			unit = normalizeBalanceUnit(mu[1])
		}
		msg := "检测到 STABLE/天平标识但未识别到数字，疑似 7 段数码管字体不被系统原生 OCR 支持，请手动录入"
		res.Warnings = append(res.Warnings, OCRWarn{
			Code:    "seven_seg_unsupported",
			Message: msg,
			LineIdx: -1,
			Token:   "STABLE",
		})
		res.Hints = append(res.Hints, msg)
		return &BalanceReading{
			HasValue:          false,
			Unit:              unit,
			Stable:            stable,
			SevenSegSuspected: true,
			RawText:           joined,
		}, true
	}
	return nil, false
}

func normalizeBalanceUnit(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "μg", "µg", "ug":
		return "μg"
	case "mg":
		return "mg"
	case "kg":
		return "kg"
	default:
		return "g"
	}
}

// --- 4. Reagent bottle label detector -----------------------------------------

func isReagentBottle(joined string) bool {
	if reReagentCue.MatchString(joined) {
		return true
	}
	// Secondary cue: multi-line text with a volume/mass pack size and no balance/pH keywords.
	return strings.Contains(joined, "\n") && reHasAnyPackVol.MatchString(joined)
}
