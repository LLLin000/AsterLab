package labguide

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// InlineCalcSuggestion holds a computed inline dilution, stock-to-working, percentage,
// or molarity recipe — or a structured diagnostic ("needs_info" / "impossible") when
// required physical constants are missing or the requested preparation is physically invalid.
type InlineCalcSuggestion struct {
	Kind         string  // "dilution" | "molarity" | "normality" | "stock_to_work" | "pct_soln" | "mass_conc" | "reverse_conc"
	ReagentRef   string  // e.g. "@Akt-Ab", "DMSO", "未知化合物X"
	InputSpan    string  // matched trigger phrase
	FinalVolVal  float64
	FinalVolUnit string  // "μL" | "mL" | "L" | "g" | "kg" | "mg"
	SummaryText  string  // human-readable live hint
	StockVolText string  // primary quantity to pipette or weigh (e.g. "1.42 μL", "17.125 mg", "2.5 g")
	DiluentText  string  // diluent / solvent instruction (e.g. "4.995 mL", "定容至 50 mL")
	InlineToken  string  // committed token format compatible with asterdoc & materials.go

	// Extended scientific metadata (additive, backward-compatible).
	Status          string        // "ok" | "needs_info" | "impossible"
	PhysicalState   PhysicalState // "pure_liquid" | "conc_soln" | "solid" | "stock" | ""
	MissingFields   []string      // e.g. ["MW"] | ["密度 ρ"] | ["w/v 或 v/v"] | ["价态 (eq/mol)"]
	NeedInfoHint    string        // user-facing prompt explaining what constant is missing
	WarningHint     string        // safety note, hydrate note, solubility hint, ambiguity note, or impossibility reason
	SerialHint      string        // two-step serial dilution advice when pipette volume < 0.5 μL
	SecondaryNote   string        // auxiliary note (e.g. equivalent mass for pure liquid, normality equivalence)
	SourceProp      string        // "inline" | "pantry" | "builtin"
	PrepMode        string        // "pipette" | "weigh" | "dilute" | "pct_wv" | "pct_vv" | "pct_ww" | "calc_conc"
	StockVolUL      float64       // numeric pipetting volume in μL (0 when weighing solid)
	MassG           float64       // numeric mass in g (solid mass or liquid equivalent mass)
	PctMode         string        // "w/v" | "v/v" | "w/w"
	PctAssumed      bool          // true when bare "%" was disambiguated via physical state
	MWUsed          float64
	DensityUsed     float64
	PurityUsed      float64 // w/w % used
	NeatMolarity    float64 // max molarity (M) for pure liquid or commercial conc. solution
	EquivalentsUsed int     // acid/base eq/mol used for normality conversion (0 if not normality)
	NormalityUsed   float64 // eq/L (N) requested when Kind == "normality"
}

// Legacy builtinMW map retained for backward compatibility within package tests/helpers;
// authoritative constants live in builtinChemDB (chem_properties.go).
var builtinMW = func() map[string]float64 {
	m := make(map[string]float64, len(builtinChemIndex))
	for k, idx := range builtinChemIndex {
		m[k] = builtinChemDB[idx].MW
	}
	return m
}()

const (
	volUnitPat    = `(nL|μL|uL|µL|mL|L|纳升|微升|毫升|升)`
	massUnitPat   = `(ng|μg|ug|µg|mg|g|kg)`
	concUnitPat   = `(KU/mL|kU/mL|mU/mL|mU/μL|mU/uL|mU/µL|U/μL|U/uL|U/µL|U/mL|nmol/μL|nmol/uL|nmol/µL|pmol/μL|pmol/uL|pmol/µL|fmol/μL|fmol/uL|fmol/µL|nmol/mL|pmol/mL|fmol/mL|ng/μL|ng/uL|ng/µL|μg/μL|ug/μL|µg/µL|μg/uL|mg/μL|mg/uL|ng/mL|μg/mL|ug/mL|µg/mL|mg/mL|g/L|mg/L|μg/L|ug/L|pM|nM|μM|uM|µM|mM|(?-i:M)|mol/L|mmol/L|μmol/L|nmol/L|meq/L|eq/L|(?-i:mN|N)|%|X|x|×)`
	molarUnitPat  = `(pM|nM|μM|uM|µM|mM|(?-i:M)|mol/L|mmol/L|μmol/L|nmol/L|nmol/μL|nmol/uL|nmol/µL|pmol/μL|pmol/uL|pmol/µL|fmol/μL|fmol/uL|fmol/µL|nmol/mL|pmol/mL|fmol/mL)`
	normUnitPat   = `((?-i:mN|N)|meq/L|eq/L)`
	arrowPat      = `(?:->|→|=>|\bto\b|稀释至|稀释成|稀释为|稀释到|配成|配至|配为|配到|配)`
)

var (
	// (a) Ratio dilution: "@Akt-Ab 1:1000 5mL", "某抗体 1：500 -2 mL"
	reRatioDilution = regexp.MustCompile(`(?i)(@?[^\s,，。；;]+(?:\s+[（(][^（）()]{1,80}[）)])?)\s+1\s*[:：]\s*(-?\d+(?:\.\d+)?)\s+(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s*$`)

	// (b1) Explicit stock-to-working: "[ref] 100 mg/mL -> 5 mg/mL 10 mL" or "100 mM 储备液 配 10 μM 5 mL"
	reStockToWork = regexp.MustCompile(`(?i)^(.*?)\s*(-?\d+(?:\.\d+)?)\s*` + concUnitPat + `(?:\s*\(?\s*(w/w|v/v|w/v)\s*\)?)?(?:\s*(?:储备液|母液|原液|stock))?\s*` + arrowPat + `\s*(-?\d+(?:\.\d+)?)\s*` + concUnitPat + `(?:\s*\(?\s*(w/w|v/v|w/v)\s*\)?)?\s+(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s*$`)

	// (b2) Inline prose stock declaration: "某抗体母液 (2 mg/mL) 配 5 μg/mL 10 mL", "Taq (5 U/μL) 配 0.025 U/μL 50 μL"
	reInlineStockToWork = regexp.MustCompile(`(?i)^(.*?[（(][^（）()]{1,100}[）)])\s*(?:稀释至|稀释成|稀释为|稀释到|配成|配至|配为|配到|配|->|→|\bto\b)\s*(-?\d+(?:\.\d+)?)\s*` + concUnitPat + `(?:\s*\(?\s*(w/w|v/v|w/v)\s*\)?)?\s+(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s*$`)

	// (b3) Fold stock shorthand: "10X 500 mL", "@PBS 10X 500 mL", "@TAE 50× 1 L"
	reStockFold = regexp.MustCompile(`(?i)^(.*?)\s*(-?\d+(?:\.\d+)?)\s*[xX×]\s+(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s*$`)

	// (c1) Percentage solution (reagent before %): "BSA 5% w/v 50 mL", "Triton X-100 0.1% v/v 100 mL", "NaCl 5% w/w 100 g"
	rePctAfterRef = regexp.MustCompile(`(?i)^(.*?)\s+(-?\d+(?:\.\d+)?)\s*(?:%\s*(?:\(?\s*(w/w|v/v|w/v)\s*\)?)?|\(?\s*(w/w|v/v|w/v)\s*\)?\s*%)\s+(-?\d+(?:\.\d+)?)\s*(nL|μL|uL|µL|mL|L|纳升|微升|毫升|升|mg|g|kg)\s*$`)

	// (c2) Percentage solution (% before reagent): "5% 乙醇 100 mL", "5% w/v NaCl 100 mL", "5% NaCl 100 mL"
	rePctBeforeRef = regexp.MustCompile(`(?i)^(?:配制|配|制备|准备|取|用)?\s*(-?\d+(?:\.\d+)?)\s*(?:%\s*(?:\(?\s*(w/w|v/v|w/v)\s*\)?)?|\(?\s*(w/w|v/v|w/v)\s*\)?\s*%)\s+(.+?)\s+(-?\d+(?:\.\d+)?)\s*(nL|μL|uL|µL|mL|L|纳升|微升|毫升|升|mg|g|kg)\s*$`)

	// (d1) Normality: "1 N H2SO4 500 mL", "H2SO4 1 N 500 mL", "0.1 N NaOH 1 L"
	reNormalityBeforeRef = regexp.MustCompile(`(?i)^(?:配制|制备|准备|配)?\s*(-?\d+(?:\.\d+)?)\s*` + normUnitPat + `\s+(.+?)\s+(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s*$`)
	reNormalityAfterRef  = regexp.MustCompile(`(?i)^(.+?)\s+(?:(?:配制|配成|配至|配为|配到|配)\s*)?(-?\d+(?:\.\d+)?)\s*` + normUnitPat + `\s+(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s*$`)

	// (d2) Molarity: "@DMSO 10mM 2mL", "未知化合物X (MW=342.5) 10 mM 5 mL", "某酸 (85% w/w, ρ=1.685, MW=98.0) 配 2 M 250 mL"
	reMolarity = regexp.MustCompile(`(?i)^(.+?)\s+(?:(?:配制|配成|配至|配为|配到|配)\s*)?(-?\d+(?:\.\d+)?)\s*` + molarUnitPat + `\s+(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s*$`)

	// (d3) Molarity before reagent: "50 mM Tris-HCl 100 mL", "配制 10 mM DMSO 2 mL"
	reMolarityBeforeRef = regexp.MustCompile(`(?i)^(?:请|帮我|准备|配置|配制|制备|配|取|用)?\s*(-?\d+(?:\.\d+)?)\s*` + molarUnitPat + `\s+(.+?)\s+(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s*$`)

	// (e) Direct mass concentration preparation (no stock): "BSA 5 mg/mL 10 mL", "NaCl 10 g/L 500 mL"
	reMassConcPrep = regexp.MustCompile(`(?i)^(.+?)\s+(-?\d+(?:\.\d+)?)\s*(ng/μL|ng/uL|ng/µL|μg/μL|ug/μL|µg/µL|μg/uL|mg/μL|mg/uL|ng/mL|μg/mL|ug/mL|µg/mL|mg/mL|g/L|mg/L|μg/L|ug/L)\s+(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s*$`)

	// Natural Chinese extensions:
	// (f1) Trailing comma final volume: "将 10 mM 母液稀释至 100 nM，终体积 10 mL", "PBS 中加入 5% w/v BSA，配 50 mL"
	reTrailingFinalVol = regexp.MustCompile(`(?i)^(.+?)[，,；;]\s*(?:终体积|总体积|最终体积|定容至|共配制|共配|配制|配成|配至|配到|配|make\s+up\s+to|final\s+vol(?:ume)?)\s*(?:[:：为是=]\s*)?(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s*$`)

	// (f2) Solvent prefix: "PBS 中加入 5% w/v BSA" -> solvent="PBS", body="5% w/v BSA"
	reSolventJoin = regexp.MustCompile(`(?i)^(?:在|于|向|往)?\s*([^\s,，。；;]{1,24}?)\s*(?:中加入|中溶解|中溶入|里加入|内加入|中配制|中补加|中加)\s*(.+)$`)

	// (f3) Inverted prep order: "配制 500 mL 150 mM NaCl", "配 2 mL 10 mM DMSO"
	reInvertedPrep = regexp.MustCompile(`(?i)^(?:请|帮我|准备|配置|配制|制备|配)\s+(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s+(-?\d+(?:\.\d+)?)\s*` + concUnitPat + `(?:\s*\(?\s*(w/w|v/v|w/v)\s*\)?)?\s+(.+?)\s*$`)

	// (f4) Reverse concentration calculation: "取 50 mL 水加入 0.5 g BSA", "0.5 g BSA 溶于 50 mL 水"
	reReverseConcVolFirst  = regexp.MustCompile(`(?i)^(?:取|向|在|用|将)?\s*(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `\s*([^\s,，。；;]{0,20}?)\s*(?:中|里|内)?\s*(?:加入|溶解于|溶解|溶入|补加|放入|倒入|添加)\s*(-?\d+(?:\.\d+)?)\s*` + massUnitPat + `\s+([^\s,，。；;]+(?:\s+[（(][^（）()]{1,80}[）)])?)\s*$`)
	reReverseConcMassFirst = regexp.MustCompile(`(?i)^(?:取|称取|称量|称|将)?\s*(-?\d+(?:\.\d+)?)\s*` + massUnitPat + `\s+([^\s,，。；;]+(?:\s+[（(][^（）()]{1,80}[）)])?)\s*(?:溶于|溶解于|溶解在|加入|溶入)\s*(-?\d+(?:\.\d+)?)\s*` + volUnitPat + `(?:\s*([^\s,，。；;]{0,16}))?\s*$`)

	// Committed token: "@Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL]" or "[10X · 500 mL → 50 mL + 450 mL]"
	reCommittedToken = regexp.MustCompile(`^([^\[\]]*?)\s*\[([^·\]]+)·[^\]]*→[^\]]*\]$`)

	// Leading concentration prefix inside reagent name: "98% H2SO4", "37% 浓盐酸"
	reLeadingPctOnRef = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)\s*%\s*(?:\(?\s*(w/w|v/v|w/v)\s*\)?)?\s*(.+)$`)

	// Guard against dates like "2026-12-24" matching negative numbers
	reDateGuard = regexp.MustCompile(`\d-\d+`)

	// Guard against leading negative sign falsely sticking to a word (e.g. "Tris-HCl") vs numeric "-5"
	reLeadingNegSplit = regexp.MustCompile(`^.+[^\s]\s+-`)

	// Guard against non-preparation lab notes (measurements, dosing, PCR, washing, microscopy, stats)
	reNonPrepClause = regexp.MustCompile(`(?i)(?:测得|测量|测定|实测|检出|检测|读数|产量|回收率|吸光度|给药|灌胃|腹腔注射|尾静脉|皮下注射|静脉注射|注射|口服|孵育|离心|电泳|退火|延伸|循环|\bcycles?\b|\bpcr\b|\brpm\b|物镜|镜头|视野|显微镜|购买|订购|统计|显著|存活率|抑制率|百分比误差|误差范围|标准曲线)`)
	reActionInRef   = regexp.MustCompile(`(?:洗脱|洗涤|清洗|冲洗|消毒|润洗|固定|裂解|重悬|孵育|培养|浸泡|擦拭|涂布|换液|上样|点样|封膜|封闭|显影|曝光|过柱|上柱)`)
	reStatNContext  = regexp.MustCompile(`(?i)(?:样本|组别|对照组|实验组|重复|例数|动物|\bn\s*=|n\s*=\s*\d)`)
)

func trimLeadingVerbFromSpan(clause string) string {
	return stripLeadingReagentVerbs(strings.TrimSpace(clause))
}

func normalizeVolUnit(u string) (string, float64) {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "nl", "纳升":
		return "μL", 1e-3
	case "μl", "ul", "µl", "微升":
		return "μL", 1
	case "ml", "毫升":
		return "mL", 1e3
	case "l", "升":
		return "L", 1e6
	default:
		return "mL", 1e3
	}
}

func isMassUnit(u string) bool {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "ng", "μg", "ug", "µg", "mg", "g", "kg":
		return true
	default:
		return false
	}
}

func normalizeMassUnit(u string) (string, float64) {
	switch strings.ToLower(strings.TrimSpace(u)) {
	case "ng":
		return "ng", 1e-9
	case "μg", "ug", "µg":
		return "μg", 1e-6
	case "mg":
		return "mg", 1e-3
	case "g":
		return "g", 1
	case "kg":
		return "kg", 1e3
	default:
		return "g", 1
	}
}

func fmtNumber(v float64) string {
	switch {
	case v == 0:
		return "0"
	case math.Abs(v) >= 100:
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
	case math.Abs(v) >= 1:
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.3f", v), "0"), ".")
	default:
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
	}
}

func fmtConst(v float64) string {
	if v == 0 {
		return "0"
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}

func fmtVolFromUL(ul float64) string {
	if ul >= 1e6-1e-3 {
		return fmtNumber(ul/1e6) + " L"
	}
	if ul >= 1000-1e-6 {
		return fmtNumber(ul/1000) + " mL"
	}
	if ul < 0.01 && ul > 0 {
		return fmtNumber(ul*1000) + " nL"
	}
	return fmtNumber(ul) + " μL"
}

func fmtMassFromG(g float64) string {
	switch {
	case g >= 1000-1e-6:
		return fmtNumber(g/1000) + " kg"
	case g >= 1-1e-9:
		return fmtNumber(g) + " g"
	case g >= 1e-3-1e-12:
		return fmtNumber(g*1e3) + " mg"
	case g >= 1e-6-1e-15:
		return fmtNumber(g*1e6) + " μg"
	default:
		return fmtNumber(g*1e9) + " ng"
	}
}

// concToCanonical converts concentration value + unit into canonical base within its family:
//   - "mass":      base in g/L  (== mg/mL)
//   - "molar":     base in mol/L (M), incl. exact SI oligo equivalents (1 pmol/μL = 1 μM, 1 fmol/μL = 1 nM)
//   - "normality": base in eq/L (N)
//   - "activity":  base in U/mL (1 U/μL = 1 KU/mL = 1000 U/mL; 1 mU/mL = 0.001 U/mL)
//   - "pct":       base in %
//   - "fold":      base in X
func concToCanonical(val float64, unit string) (family string, base float64, displayUnit string) {
	raw := strings.TrimSpace(unit)
	u := strings.ToLower(raw)
	switch u {
	// Enzyme / bio activity units (base = U/mL)
	case "u/ml":
		return "activity", val, "U/mL"
	case "u/μl", "u/ul", "u/µl":
		return "activity", val * 1e3, "U/μL"
	case "ku/ml":
		return "activity", val * 1e3, "KU/mL"
	case "mu/ml":
		return "activity", val * 1e-3, "mU/mL"
	case "mu/μl", "mu/ul", "mu/µl":
		return "activity", val, "mU/μL"

	// Mass concentration (base = g/L == mg/mL)
	case "ng/ml", "μg/l", "ug/l", "µg/l":
		if strings.HasPrefix(u, "μ") || strings.HasPrefix(u, "u") || strings.HasPrefix(u, "µ") {
			return "mass", val * 1e-6, "μg/L"
		}
		return "mass", val * 1e-6, "ng/mL"
	case "μg/ml", "ug/ml", "µg/ml", "ng/μl", "ng/ul", "ng/µl", "mg/l":
		disp := "μg/mL"
		if strings.HasPrefix(u, "ng") {
			disp = "ng/μL"
		} else if u == "mg/l" {
			disp = "mg/L"
		}
		return "mass", val * 1e-3, disp
	case "mg/ml", "g/l", "μg/μl", "ug/ul", "µg/µl", "μg/ul", "ug/μl":
		disp := "mg/mL"
		if u == "g/l" {
			disp = "g/L"
		} else if strings.Contains(u, "/μl") || strings.Contains(u, "/ul") || strings.Contains(u, "/µl") {
			disp = "μg/μL"
		}
		return "mass", val, disp
	case "mg/μl", "mg/ul", "mg/µl", "g/ml":
		disp := "mg/μL"
		if u == "g/ml" {
			disp = "g/mL"
		}
		return "mass", val * 1e3, disp

	// Molarity & exact oligo SI equivalents (base = mol/L)
	case "pm":
		return "molar", val * 1e-12, "pM"
	case "fmol/ml":
		return "molar", val * 1e-12, "fmol/mL"
	case "nm", "nmol/l":
		return "molar", val * 1e-9, "nM"
	case "fmol/μl", "fmol/ul", "fmol/µl":
		// 1 fmol/μL = 1e-15 mol / 1e-6 L = 1e-9 mol/L = 1 nM
		return "molar", val * 1e-9, "fmol/μL"
	case "pmol/ml":
		return "molar", val * 1e-9, "pmol/mL"
	case "μm", "um", "µm", "μmol/l", "umol/l":
		return "molar", val * 1e-6, "μM"
	case "pmol/μl", "pmol/ul", "pmol/µl":
		// 1 pmol/μL = 1e-12 mol / 1e-6 L = 1e-6 mol/L = 1 μM
		return "molar", val * 1e-6, "pmol/μL"
	case "nmol/ml":
		return "molar", val * 1e-6, "nmol/mL"
	case "mm", "mmol/l":
		return "molar", val * 1e-3, "mM"
	case "nmol/μl", "nmol/ul", "nmol/µl":
		// 1 nmol/μL = 1e-9 mol / 1e-6 L = 1e-3 mol/L = 1 mM
		return "molar", val * 1e-3, "nmol/μL"
	case "m", "mol/l":
		return "molar", val, "M"

	// Normality (base = eq/L = N)
	case "eq/l":
		return "normality", val, "eq/L"
	case "meq/l":
		return "normality", val * 1e-3, "meq/L"
	case "n":
		if raw == "N" {
			return "normality", val, "N"
		}
		return "", 0, unit
	case "mn":
		if raw == "mN" {
			return "normality", val * 1e-3, "mN"
		}
		return "", 0, unit

	case "%":
		return "pct", val, "%"
	case "x", "×":
		return "fold", val, "X"
	default:
		return "", 0, unit
	}
}

func stripLeadingVerbRef(ref string) string {
	cleaned := stripLeadingReagentVerbs(ref)
	switch strings.ToLower(strings.TrimSpace(cleaned)) {
	case "", "加入", "将", "把", "配制", "取", "用", "稀释", "配", "add", "dilute", "prepare", "make", "take", "use", "mix":
		return ""
	default:
		return cleaned
	}
}

// lastClauseBreakOutsideParens finds the last sentence/clause punctuation break outside parentheses,
// so commas inside "(ρ=1.05 g/mL, MW=150)" never split the clause.
func lastClauseBreakOutsideParens(s string) int {
	depth := 0
	last := -1
	runes := []rune(s)
	byteOff := 0
	for _, r := range runes {
		rLen := len(string(r))
		switch r {
		case '(', '（':
			depth++
		case ')', '）':
			if depth > 0 {
				depth--
			}
		case '。', '；', ';', '\n', '，', ',':
			if depth == 0 {
				last = byteOff + rLen
			}
		}
		byteOff += rLen
	}
	return last
}

// resolvedProp merges chemical constants using strict priority:
//  1. Inline prose/parenthesis declarations ("inline")
//  2. Pantry reagent snapshot metadata ("pantry")
//  3. Built-in verified chemical database ("builtin")
type resolvedProp struct {
	CanonicalName     string
	DisplayName       string
	State             PhysicalState
	MW                float64
	DensityGPerML     float64
	PurityPct         float64
	PurityMode        string
	NeatMolarity      float64
	EquivalentsPerMol int
	SolubilityGL      float64
	SolubilityNote    string
	DefaultPct        string
	StockVal          float64
	StockUnit         string
	StockPctMode      string
	SourceProp        string // "inline" | "pantry" | "builtin"
	SafetyNote        string
	HydrateNote       string
	HasBuiltin        bool
	HasPantry         bool
	HasInline         bool
	InlineHints       InlineChemHints
}

func resolveChemProps(rawRef string, lookupMW func(name string) float64, pantry []PantryStockSnapshot) resolvedProp {
	var rp resolvedProp
	trimmed := strings.TrimSpace(rawRef)
	hints := ParseInlineChemHints(trimmed)
	rp.InlineHints = hints

	// Clean display name (strip leading action verbs and @ only for lookup).
	cleanRef := stripLeadingReagentVerbs(hints.CleanedRef)
	rp.DisplayName = cleanRef
	lookupName := strings.TrimSpace(strings.TrimLeft(cleanRef, "@"))

	// Check if reagent name has a leading purity % like "98% H2SO4" or "37% 浓盐酸".
	leadPct := 0.0
	leadPctMode := ""
	coreWithoutPct := lookupName
	if m := reLeadingPctOnRef.FindStringSubmatch(lookupName); len(m) >= 4 {
		if pv, err := strconv.ParseFloat(m[1], 64); err == nil && pv > 0 && pv <= 100 {
			leadPct = pv
			leadPctMode = strings.ToLower(m[2])
			coreWithoutPct = strings.TrimSpace(m[3])
		}
	}

	// --- Layer 3: Built-in verified database ---
	bp, okBuiltin := LookupChemProperty(lookupName)
	if !okBuiltin && leadPct > 0 && coreWithoutPct != "" {
		// e.g., "35% HCl" or "10% H2SO4" -> match base compound "HCl"/"H2SO4", override PurityPct below!
		bp, okBuiltin = LookupChemProperty(coreWithoutPct)
	}
	if okBuiltin {
		rp.HasBuiltin = true
		rp.CanonicalName = bp.CanonicalName
		rp.State = bp.State
		rp.MW = bp.MW
		rp.DensityGPerML = bp.DensityGPerML
		rp.PurityPct = bp.PurityPct
		rp.EquivalentsPerMol = bp.EquivalentsPerMol
		rp.SolubilityGL = bp.SolubilityGL
		rp.SolubilityNote = bp.SolubilityNote
		rp.DefaultPct = bp.DefaultPct
		rp.SafetyNote = bp.SafetyNote
		rp.HydrateNote = bp.HydrateNote
		rp.SourceProp = "builtin"
	}

	// --- Layer 2: Pantry metadata ---
	var matchedPantry PantryStockSnapshot
	var okPantry bool
	if len(pantry) > 0 {
		for _, snap := range pantry {
			if pantryMatchesName(lookupName, snap) || (coreWithoutPct != lookupName && pantryMatchesName(coreWithoutPct, snap)) {
				matchedPantry = snap
				okPantry = true
				break
			}
		}
	}
	if okPantry {
		rp.HasPantry = true
		ph := extractPantryHints(matchedPantry)
		if ph.HasMW {
			rp.MW = ph.MW
			rp.SourceProp = "pantry"
		}
		if ph.HasDensity {
			rp.DensityGPerML = ph.DensityGPerML
			rp.SourceProp = "pantry"
		}
		if ph.HasPurity {
			rp.PurityPct = ph.PurityPct
			if ph.PurityMode != "" {
				rp.PurityMode = ph.PurityMode
			}
			rp.SourceProp = "pantry"
		}
		if ph.HasStock {
			rp.StockVal = ph.StockVal
			rp.StockUnit = ph.StockUnit
			rp.StockPctMode = ph.StockPctMode
			rp.State = StateStock
			rp.SourceProp = "pantry"
		} else if ph.HasState && !okBuiltin {
			rp.State = ph.State
			rp.SourceProp = "pantry"
		}
	} else if lookupMW != nil {
		// Backward-compatible lookupMW callback
		if mw := lookupMW(lookupName); mw > 0 {
			rp.MW = mw
			if rp.SourceProp == "" || rp.SourceProp == "builtin" {
				rp.SourceProp = "pantry"
			}
		} else if coreWithoutPct != lookupName {
			if mw := lookupMW(coreWithoutPct); mw > 0 {
				rp.MW = mw
				rp.SourceProp = "pantry"
			}
		}
	}

	// --- Layer 1: Inline prose declarations (highest priority!) ---
	if leadPct > 0 && !hints.HasPurity && !hints.HasStock {
		// If it was an exact builtin alias like "95% 乙醇" keep its calibrated w/w% + ρ;
		// otherwise override purity with the inline number (e.g. "36% HCl", "10% H2SO4").
		exactAlias, isExact := LookupChemProperty(lookupName)
		if !isExact || exactAlias.CanonicalName == "" {
			hints.HasPurity = true
			hints.PurityPct = leadPct
			if leadPctMode != "" {
				hints.PurityMode = leadPctMode
			} else if !strings.Contains(strings.ToLower(coreWithoutPct), "乙醇") && !strings.Contains(strings.ToLower(coreWithoutPct), "ethanol") && !strings.Contains(strings.ToLower(coreWithoutPct), "etoh") {
				hints.PurityMode = "w/w"
			}
		}
	}
	if hints.HasMW {
		rp.HasInline = true
		rp.MW = hints.MW
		rp.SourceProp = "inline"
	}
	if hints.HasDensity {
		rp.HasInline = true
		rp.DensityGPerML = hints.DensityGPerML
		rp.SourceProp = "inline"
	}
	if hints.HasPurity {
		rp.HasInline = true
		// If user changed purity drastically from builtin conc solution without giving density, warn!
		if okBuiltin && bp.State == StateConcSoln && math.Abs(hints.PurityPct-bp.PurityPct) > 5 && !hints.HasDensity {
			rp.SafetyNote = appendNote(rp.SafetyNote, fmt.Sprintf("纯度已按 %s%% 覆盖，密度仍沿用内置 %s g/mL（误差可能较大，建议补充 ρ=）", fmtNumber(hints.PurityPct), fmtNumber(bp.DensityGPerML)))
		}
		rp.PurityPct = hints.PurityPct
		if hints.PurityMode != "" {
			rp.PurityMode = hints.PurityMode
		}
		rp.SourceProp = "inline"
	}
	if hints.HasEquivalents {
		rp.HasInline = true
		rp.EquivalentsPerMol = hints.EquivalentsPerMol
		if rp.SourceProp == "" {
			rp.SourceProp = "inline"
		}
	}
	if hints.HasStock {
		rp.HasInline = true
		rp.StockVal = hints.StockVal
		rp.StockUnit = hints.StockUnit
		rp.StockPctMode = hints.StockPctMode
		rp.State = StateStock
		rp.SourceProp = "inline"
	}
	if hints.HasState {
		rp.HasInline = true
		// Keep conc_soln if purity+density present, unless inline explicitly insists on solid.
		if hints.State == StateSolid {
			rp.State = StateSolid
		} else if rp.State != StateConcSoln && rp.State != StateStock {
			rp.State = hints.State
		} else if hints.State == StateConcSoln {
			rp.State = StateConcSoln
		}
		if rp.SourceProp == "" {
			rp.SourceProp = "inline"
		}
	}

	// Default purity for liquids when not specified.
	if (rp.State == StatePureLiquid || rp.State == StateConcSoln) && rp.PurityPct <= 0 {
		rp.PurityPct = 100
	}
	// Compute NeatMolarity for pure liquids & concentrated solutions.
	if (rp.State == StatePureLiquid || rp.State == StateConcSoln) && rp.MW > 0 && rp.DensityGPerML > 0 {
		rp.NeatMolarity = computeNeatMolarity(rp.MW, rp.DensityGPerML, rp.PurityPct)
	}
	if rp.DefaultPct == "" {
		switch rp.State {
		case StatePureLiquid, StateConcSoln:
			rp.DefaultPct = "v/v"
		case StateSolid:
			rp.DefaultPct = "w/v"
		}
	}
	if rp.HydrateNote != "" {
		rp.SafetyNote = appendNote(rp.HydrateNote, rp.SafetyNote)
	}
	return rp
}

func appendNote(a, b string) string {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	if strings.Contains(a, b) {
		return a
	}
	return a + "；" + b
}

// appendSolubilityWarning attaches a gentle room-temperature water solubility warning
// when the target concentration approaches (>= 80%) or exceeds (> 100%) the reference limit.
// Never blocks preparation (Status stays "ok").
func appendSolubilityWarning(warn string, rp resolvedProp, concGL float64) string {
	if rp.SolubilityGL <= 0 || concGL <= 0 {
		return warn
	}
	if concGL > rp.SolubilityGL*1.001 {
		msg := "提示：目标浓度可能超过室温水溶解度上限"
		if rp.SolubilityNote != "" {
			msg = "提示：目标浓度可能超过室温水溶解度上限（" + rp.SolubilityNote + "）"
		}
		return appendNote(warn, msg)
	}
	if concGL >= rp.SolubilityGL*0.80 {
		msg := "提示：目标浓度接近室温水溶解度上限"
		if rp.SolubilityNote != "" {
			msg = "提示：目标浓度接近室温水溶解度上限（" + rp.SolubilityNote + "）"
		}
		return appendNote(warn, msg)
	}
	return warn
}

func makeImpossible(kind, ref, span, reason string) InlineCalcSuggestion {
	return InlineCalcSuggestion{
		Kind:        kind,
		ReagentRef:  ref,
		InputSpan:   span,
		Status:      "impossible",
		WarningHint: reason,
		SummaryText: "⚠ 无法配制：" + reason,
		InlineToken: span, // safe no-op if a caller blindly commits
	}
}

func makeNeedsInfo(kind, ref, span string, state PhysicalState, missing []string, hint string) InlineCalcSuggestion {
	return InlineCalcSuggestion{
		Kind:          kind,
		ReagentRef:    ref,
		InputSpan:     span,
		Status:        "needs_info",
		PhysicalState: state,
		MissingFields: missing,
		NeedInfoHint:  hint,
		SummaryText:   "缺 " + strings.Join(missing, "/") + "：" + hint,
		InlineToken:   span, // safe no-op if a caller blindly commits
	}
}

func calcDilution(ref string, ratio, finalVal float64, finalUnit string, inputSpan string) (InlineCalcSuggestion, bool) {
	if finalVal <= 0 {
		return makeImpossible("dilution", ref, inputSpan, "目标体积必须大于 0"), true
	}
	if ratio <= 1 {
		return makeImpossible("dilution", ref, inputSpan, fmt.Sprintf("稀释倍数 1:%s 无效（需大于 1）", fmtNumber(ratio))), true
	}
	unit, factor := normalizeVolUnit(finalUnit)
	totalUL := finalVal * factor
	if strings.EqualFold(finalUnit, "nl") || strings.EqualFold(finalUnit, "纳升") {
		finalVal = totalUL
	}
	stockUL := totalUL / ratio
	diluentUL := totalUL - stockUL
	stockStr := fmtVolFromUL(stockUL)
	dilStr := fmtVolFromUL(diluentUL)
	finalStr := fmtNumber(finalVal) + " " + unit
	ratioLabel := "1:" + fmtNumber(ratio)
	serial := computeSerialDilutionHint(stockUL, totalUL)
	summary := fmt.Sprintf("→ %s 原液 + %s 稀释液", stockStr, dilStr)
	if serial != "" {
		summary += " · " + serial
	}
	return InlineCalcSuggestion{
		Kind:          "dilution",
		ReagentRef:    ref,
		InputSpan:     inputSpan,
		FinalVolVal:   finalVal,
		FinalVolUnit:  unit,
		SummaryText:   summary,
		StockVolText:  stockStr,
		DiluentText:   dilStr,
		InlineToken:   fmt.Sprintf("%s [%s · %s → %s + %s]", ref, ratioLabel, finalStr, stockStr, dilStr),
		Status:        "ok",
		PhysicalState: StateStock,
		PrepMode:      "dilute",
		StockVolUL:    stockUL,
		SerialHint:    serial,
	}, true
}

func convertConcToTargetFamily(val float64, unit, pctMode string, targetFamily string, rp resolvedProp) (converted float64, ok bool, needField string, needHint string) {
	fam, base, _ := concToCanonical(val, unit)
	if fam == "" {
		return 0, false, "浓度单位", "无法识别浓度单位 " + unit
	}
	if fam == targetFamily {
		return base, true, "", ""
	}
	// Exact identity: 1% w/v = 1 g/100 mL = 10 g/L = 10 mg/mL
	if fam == "pct" && pctMode == "w/v" && targetFamily == "mass" {
		return base * 10.0, true, "", ""
	}
	if fam == "mass" && targetFamily == "pct" && pctMode == "w/v" {
		return base / 10.0, true, "", ""
	}
	// Cross-family: mass (g/L) <-> molar (mol/L) requires MW
	if fam == "mass" && targetFamily == "molar" {
		if rp.MW <= 0 {
			return 0, false, "MW", "质量浓度与摩尔浓度跨族换算需要分子量 (MW)，请补充如 (MW=500)"
		}
		return base / rp.MW, true, "", ""
	}
	if fam == "molar" && targetFamily == "mass" {
		if rp.MW <= 0 {
			return 0, false, "MW", "摩尔浓度与质量浓度跨族换算需要分子量 (MW)，请补充如 (MW=500)"
		}
		return base * rp.MW, true, "", ""
	}
	// Cross-family: % w/v -> molar requires MW
	if fam == "pct" && pctMode == "w/v" && targetFamily == "molar" {
		if rp.MW <= 0 {
			return 0, false, "MW", "% w/v 与摩尔浓度换算需要分子量 (MW)"
		}
		return (base * 10.0) / rp.MW, true, "", ""
	}
	// Cross-family: % v/v -> mass/molar requires density (and MW for molar)
	if fam == "pct" && pctMode == "v/v" && targetFamily == "mass" {
		if rp.DensityGPerML <= 0 {
			return 0, false, "密度 ρ", "% v/v 与质量浓度换算需要液体密度 ρ"
		}
		return base * 10.0 * rp.DensityGPerML, true, "", ""
	}
	if fam == "pct" && pctMode == "v/v" && targetFamily == "molar" {
		if rp.DensityGPerML <= 0 {
			return 0, false, "密度 ρ", "% v/v 与摩尔浓度换算需要液体密度 ρ"
		}
		if rp.MW <= 0 {
			return 0, false, "MW", "% v/v 与摩尔浓度换算需要分子量 (MW)"
		}
		return (base * 10.0 * rp.DensityGPerML) / rp.MW, true, "", ""
	}
	// Cross-family: normality (eq/L) <-> molar (mol/L) requires acid/base valence (eq/mol)
	if fam == "normality" && targetFamily == "molar" {
		if rp.EquivalentsPerMol <= 0 {
			return 0, false, "价态 (eq/mol)", "当量浓度 (N) 与摩尔浓度 (M) 换算需要明确反应价态，请补充如 (eq/mol=2) 或改写为 M"
		}
		return base / float64(rp.EquivalentsPerMol), true, "", ""
	}
	if fam == "molar" && targetFamily == "normality" {
		if rp.EquivalentsPerMol <= 0 {
			return 0, false, "价态 (eq/mol)", "摩尔浓度 (M) 与当量浓度 (N) 换算需要明确反应价态，请补充如 (eq/mol=2)"
		}
		return base * float64(rp.EquivalentsPerMol), true, "", ""
	}
	if fam == "normality" && targetFamily == "mass" {
		if rp.EquivalentsPerMol <= 0 {
			return 0, false, "价态 (eq/mol)", "当量浓度 (N) 与质量浓度换算需要明确反应价态，请补充如 (eq/mol=2) 或改写为 M"
		}
		if rp.MW <= 0 {
			return 0, false, "MW", "当量浓度 (N) 与质量浓度换算需要分子量 (MW)"
		}
		return (base / float64(rp.EquivalentsPerMol)) * rp.MW, true, "", ""
	}
	if fam == "mass" && targetFamily == "normality" {
		if rp.EquivalentsPerMol <= 0 {
			return 0, false, "价态 (eq/mol)", "质量浓度与当量浓度 (N) 换算需要明确反应价态，请补充如 (eq/mol=2)"
		}
		if rp.MW <= 0 {
			return 0, false, "MW", "质量浓度与当量浓度 (N) 换算需要分子量 (MW)"
		}
		return (base / rp.MW) * float64(rp.EquivalentsPerMol), true, "", ""
	}
	return 0, false, "MW", fmt.Sprintf("无法在 %s 与 %s 之间直接换算", unit, targetFamily)
}

func calcStockToWork(ref string, stockVal float64, stockUnit, stockPctMode string, workVal float64, workUnit, workPctMode string, finalVal float64, finalUnit string, rp resolvedProp, inputSpan string) (InlineCalcSuggestion, bool) {
	if finalVal <= 0 {
		return makeImpossible("stock_to_work", ref, inputSpan, "目标体积必须大于 0"), true
	}
	if stockVal <= 0 {
		return makeImpossible("stock_to_work", ref, inputSpan, "母液浓度必须大于 0"), true
	}
	if workVal <= 0 {
		return makeImpossible("stock_to_work", ref, inputSpan, "目标浓度必须大于 0"), true
	}

	sf, sb, sd := concToCanonical(stockVal, stockUnit)
	wf, wb, wd := concToCanonical(workVal, workUnit)
	if sf == "" || wf == "" {
		return InlineCalcSuggestion{}, false
	}

	// Harmonize % modes for cross-family conversions
	if sf == "pct" && stockPctMode == "" {
		stockPctMode = rp.DefaultPct
		if stockPctMode == "" && wf == "mass" {
			stockPctMode = "w/v"
		}
	}
	if wf == "pct" && workPctMode == "" {
		workPctMode = rp.DefaultPct
		if workPctMode == "" && sf == "mass" {
			workPctMode = "w/v"
		}
	}

	ratio := 0.0
	if sf == wf {
		if sf == "pct" && stockPctMode != "" && workPctMode != "" && stockPctMode != workPctMode {
			return makeNeedsInfo("stock_to_work", ref, inputSpan, rp.State, []string{"统一 % 口径"}, fmt.Sprintf("母液为 %s%% (%s) 而目标为 %s%% (%s)，请统一为 w/v 或 v/v", fmtNumber(stockVal), stockPctMode, fmtNumber(workVal), workPctMode)), true
		}
		if wb > sb {
			return makeImpossible("stock_to_work", ref, inputSpan, fmt.Sprintf("目标浓度 %s %s 高于母液浓度 %s %s，无法通过稀释配制", fmtNumber(workVal), wd, fmtNumber(stockVal), sd)), true
		}
		if math.Abs(wb-sb) < 1e-12*math.Max(sb, 1) {
			return makeImpossible("stock_to_work", ref, inputSpan, fmt.Sprintf("目标浓度 %s %s 等于母液浓度 %s %s，无需稀释", fmtNumber(workVal), wd, fmtNumber(stockVal), sd)), true
		}
		ratio = wb / sb
	} else {
		// Cross-family conversion: if stock is "%" and work is mass/molar, convert stock -> work family
		// symmetrically so "10% w/v -> 5 mg/mL" and "10% w/v -> 0.1 mM" both resolve cleanly.
		var sBase, wBase float64
		var okConv bool
		var needField, needHint string
		if sf == "pct" && wf != "pct" {
			sBase, okConv, needField, needHint = convertConcToTargetFamily(stockVal, stockUnit, stockPctMode, wf, rp)
			wBase = wb
		} else {
			sBase = sb
			wBase, okConv, needField, needHint = convertConcToTargetFamily(workVal, workUnit, workPctMode, sf, rp)
		}
		if !okConv {
			if needField == "MW" || needField == "密度 ρ" || needField == "价态 (eq/mol)" {
				return makeNeedsInfo("stock_to_work", ref, inputSpan, rp.State, []string{needField}, needHint), true
			}
			return InlineCalcSuggestion{}, false
		}
		if wBase > sBase*(1+1e-9) {
			return makeImpossible("stock_to_work", ref, inputSpan, fmt.Sprintf("目标浓度 %s %s 折算后高于母液浓度 %s %s，无法通过稀释配制", fmtNumber(workVal), wd, fmtNumber(stockVal), sd)), true
		}
		if math.Abs(wBase-sBase) < 1e-12*math.Max(sBase, 1) {
			return makeImpossible("stock_to_work", ref, inputSpan, fmt.Sprintf("目标浓度 %s %s 与母液浓度 %s %s 相同，无需稀释", fmtNumber(workVal), wd, fmtNumber(stockVal), sd)), true
		}
		ratio = wBase / sBase
	}

	unit, factor := normalizeVolUnit(finalUnit)
	totalUL := finalVal * factor
	if strings.EqualFold(finalUnit, "nl") || strings.EqualFold(finalUnit, "纳升") {
		finalVal = totalUL
	}
	stockUL := totalUL * ratio
	diluentUL := totalUL - stockUL
	stockStr := fmtVolFromUL(stockUL)
	dilStr := fmtVolFromUL(diluentUL)
	finalStr := fmtNumber(finalVal) + " " + unit
	spec := fmt.Sprintf("%s %s→%s %s", fmtNumber(stockVal), sd, fmtNumber(workVal), wd)
	if sf == "fold" && wb == 1 {
		spec = fmtNumber(stockVal) + "X"
	}
	serial := computeSerialDilutionHint(stockUL, totalUL)
	summary := fmt.Sprintf("→ %s 母液 + %s 稀释液", stockStr, dilStr)
	if serial != "" {
		summary += " · " + serial
	}
	token := ""
	if ref == "" {
		token = fmt.Sprintf("[%s · %s → %s + %s]", spec, finalStr, stockStr, dilStr)
	} else {
		token = fmt.Sprintf("%s [%s · %s → %s + %s]", ref, spec, finalStr, stockStr, dilStr)
	}
	return InlineCalcSuggestion{
		Kind:          "stock_to_work",
		ReagentRef:    ref,
		InputSpan:     inputSpan,
		FinalVolVal:   finalVal,
		FinalVolUnit:  unit,
		SummaryText:   summary,
		StockVolText:  stockStr,
		DiluentText:   dilStr,
		InlineToken:   token,
		Status:        "ok",
		PhysicalState: StateStock,
		WarningHint:   rp.SafetyNote,
		SerialHint:    serial,
		SourceProp:    rp.SourceProp,
		PrepMode:      "dilute",
		StockVolUL:    stockUL,
		MWUsed:        rp.MW,
		DensityUsed:   rp.DensityGPerML,
	}, true
}

func calcPctSolution(ref string, pctVal float64, pctMode string, finalVal float64, finalUnit string, rp resolvedProp, inputSpan string) (InlineCalcSuggestion, bool) {
	if finalVal <= 0 {
		return makeImpossible("pct_soln", ref, inputSpan, "目标体积/质量必须大于 0"), true
	}
	if pctVal <= 0 {
		return makeImpossible("pct_soln", ref, inputSpan, "目标百分比浓度必须大于 0"), true
	}

	mode := strings.ToLower(strings.TrimSpace(pctMode))
	assumed := false
	if mode == "" {
		if rp.State == StatePureLiquid || rp.State == StateConcSoln {
			mode = "v/v"
			assumed = true
		} else if rp.State == StateSolid {
			mode = "w/v"
			assumed = true
		} else {
			return makeNeedsInfo("pct_soln", ref, inputSpan, StateUnknown, []string{"w/v 或 v/v"}, "未知试剂仅写 % 存在歧义，请明确写 w/v (质量/体积) 或 v/v (体积/体积)"), true
		}
	}

	if (mode == "v/v" || mode == "w/w") && pctVal > 100 {
		return makeImpossible("pct_soln", ref, inputSpan, fmt.Sprintf("%s%% (%s) 超过 100%% 物理上限", fmtNumber(pctVal), mode)), true
	}

	// Handle w/w with mass final unit (g, kg, mg)
	if mode == "w/w" && isMassUnit(finalUnit) {
		unit, factorG := normalizeMassUnit(finalUnit)
		totalG := finalVal * factorG
		soluteG := totalG * (pctVal / 100.0)
		solventG := totalG - soluteG
		solStr := fmtMassFromG(soluteG)
		slvStr := fmtMassFromG(solventG)
		finalStr := fmtNumber(finalVal) + " " + unit
		spec := fmtNumber(pctVal) + "% w/w"
		return InlineCalcSuggestion{
			Kind:          "pct_soln",
			ReagentRef:    ref,
			InputSpan:     inputSpan,
			FinalVolVal:   finalVal,
			FinalVolUnit:  unit,
			SummaryText:   fmt.Sprintf("→ %s 溶质 + %s 溶剂", solStr, slvStr),
			StockVolText:  solStr,
			DiluentText:   slvStr,
			InlineToken:   fmt.Sprintf("%s [%s · %s → %s + %s]", ref, spec, finalStr, solStr, slvStr),
			Status:        "ok",
			PhysicalState: rp.State,
			WarningHint:   rp.SafetyNote,
			SourceProp:    rp.SourceProp,
			PrepMode:      "pct_ww",
			MassG:         soluteG,
			PctMode:       "w/w",
			MWUsed:        rp.MW,
			DensityUsed:   rp.DensityGPerML,
		}, true
	}

	// Volume target
	unit, factorUL := normalizeVolUnit(finalUnit)
	totalUL := finalVal * factorUL
	if strings.EqualFold(finalUnit, "nl") || strings.EqualFold(finalUnit, "纳升") {
		finalVal = totalUL
	}
	totalML := totalUL / 1000.0
	finalStr := fmtNumber(finalVal) + " " + unit
	assumedTag := ""
	if assumed {
		assumedTag = fmt.Sprintf(" (按 %s)", mode)
	}
	spec := fmt.Sprintf("%s%% %s", fmtNumber(pctVal), mode)

	switch mode {
	case "w/v":
		// x% w/v = x g / 100 mL
		massG := (pctVal / 100.0) * totalML
		massStr := fmtMassFromG(massG)
		warn := appendSolubilityWarning(rp.SafetyNote, rp, pctVal*10.0)
		if assumed {
			warn = appendNote("未注明口径，已按固体习惯 w/v 计算", warn)
		}
		return InlineCalcSuggestion{
			Kind:          "pct_soln",
			ReagentRef:    ref,
			InputSpan:     inputSpan,
			FinalVolVal:   finalVal,
			FinalVolUnit:  unit,
			SummaryText:   fmt.Sprintf("→ %s%s 定容至 %s", massStr, assumedTag, finalStr),
			StockVolText:  massStr,
			DiluentText:   "定容至 " + finalStr,
			InlineToken:   fmt.Sprintf("%s [%s · %s → %s 定容至 %s]", ref, spec, finalStr, massStr, finalStr),
			Status:        "ok",
			PhysicalState: rp.State,
			WarningHint:   warn,
			SourceProp:    rp.SourceProp,
			PrepMode:      "pct_wv",
			MassG:         massG,
			PctMode:       "w/v",
			PctAssumed:    assumed,
			MWUsed:        rp.MW,
		}, true

	case "v/v":
		stockUL := totalUL * (pctVal / 100.0)
		diluentUL := totalUL - stockUL
		stockStr := fmtVolFromUL(stockUL)
		dilStr := fmtVolFromUL(diluentUL)
		serial := computeSerialDilutionHint(stockUL, totalUL)
		warn := rp.SafetyNote
		if assumed {
			warn = appendNote("未注明口径，已按液体习惯 v/v 计算", warn)
		}
		sec := ""
		if rp.DensityGPerML > 0 {
			massG := (stockUL / 1000.0) * rp.DensityGPerML
			sec = fmt.Sprintf("≈ %s (ρ %s g/mL)", fmtMassFromG(massG), fmtNumber(rp.DensityGPerML))
		}
		summary := fmt.Sprintf("→ %s%s + %s 稀释液", stockStr, assumedTag, dilStr)
		if serial != "" {
			summary += " · " + serial
		}
		return InlineCalcSuggestion{
			Kind:          "pct_soln",
			ReagentRef:    ref,
			InputSpan:     inputSpan,
			FinalVolVal:   finalVal,
			FinalVolUnit:  unit,
			SummaryText:   summary,
			StockVolText:  stockStr,
			DiluentText:   dilStr,
			InlineToken:   fmt.Sprintf("%s [%s · %s → %s + %s]", ref, spec, finalStr, stockStr, dilStr),
			Status:        "ok",
			PhysicalState: rp.State,
			WarningHint:   warn,
			SerialHint:    serial,
			SecondaryNote: sec,
			SourceProp:    rp.SourceProp,
			PrepMode:      "pct_vv",
			StockVolUL:    stockUL,
			PctMode:       "v/v",
			PctAssumed:    assumed,
			MWUsed:        rp.MW,
			DensityUsed:   rp.DensityGPerML,
		}, true

	case "w/w":
		// w/w requested with volume target: approximate as aqueous (ρ ≈ 1 g/mL) with explicit warning
		massG := (pctVal / 100.0) * totalML
		massStr := fmtMassFromG(massG)
		warn := appendNote("按近似水相密度 1 g/mL 估算；精确 w/w 配制请改用总质量 (g) 或提供溶液密度", appendSolubilityWarning(rp.SafetyNote, rp, pctVal*10.0))
		return InlineCalcSuggestion{
			Kind:          "pct_soln",
			ReagentRef:    ref,
			InputSpan:     inputSpan,
			FinalVolVal:   finalVal,
			FinalVolUnit:  unit,
			SummaryText:   fmt.Sprintf("→ ≈ %s (按 ρ≈1) 定容至 %s", massStr, finalStr),
			StockVolText:  massStr,
			DiluentText:   "定容至 " + finalStr,
			InlineToken:   fmt.Sprintf("%s [%s · %s → %s 定容至 %s]", ref, spec, finalStr, massStr, finalStr),
			Status:        "ok",
			PhysicalState: rp.State,
			WarningHint:   warn,
			SourceProp:    rp.SourceProp,
			PrepMode:      "pct_ww",
			MassG:         massG,
			PctMode:       "w/w",
			MWUsed:        rp.MW,
		}, true
	}
	return InlineCalcSuggestion{}, false
}

func calcMolaritySmart(ref string, concVal float64, concUnit string, finalVal float64, finalUnit string, rp resolvedProp, inputSpan string) (InlineCalcSuggestion, bool) {
	if finalVal <= 0 {
		return makeImpossible("molarity", ref, inputSpan, "目标体积必须大于 0"), true
	}
	if concVal <= 0 {
		return makeImpossible("molarity", ref, inputSpan, "目标浓度必须大于 0"), true
	}
	cf, cb, cd := concToCanonical(concVal, concUnit)
	if cf != "molar" {
		return InlineCalcSuggestion{}, false
	}

	// If Pantry or inline metadata provides a stock concentration, dilute via C1*V1 = C2*V2!
	if rp.State == StateStock && rp.StockVal > 0 && rp.StockUnit != "" {
		return calcStockToWork(ref, rp.StockVal, rp.StockUnit, rp.StockPctMode, concVal, concUnit, "", finalVal, finalUnit, rp, inputSpan)
	}

	// Missing MW check (never hallucinate MW!).
	if rp.MW <= 0 {
		if rp.State == StatePureLiquid || rp.State == StateConcSoln {
			return makeNeedsInfo("molarity", ref, inputSpan, rp.State, []string{"MW"}, "缺少分子量 (MW)，请在括号内补充如 (MW=150)"), true
		}
		return makeNeedsInfo("molarity", ref, inputSpan, rp.State, []string{"MW"}, "未知试剂缺少分子量 (MW)，请在括号内补充如 (MW=342.5)"), true
	}

	// Pure liquid explicitly declared ("液体") WITHOUT density ρ -> refuse to output mg!
	if (rp.State == StatePureLiquid || rp.State == StateConcSoln) && rp.DensityGPerML <= 0 {
		return makeNeedsInfo("molarity", ref, inputSpan, rp.State, []string{"密度 ρ"}, "已识别为液体，缺少密度 ρ，请补充如 (ρ=1.05 g/mL)"), true
	}

	unit, factor := normalizeVolUnit(finalUnit)
	totalUL := finalVal * factor
	if strings.EqualFold(finalUnit, "nl") || strings.EqualFold(finalUnit, "纳升") {
		finalVal = totalUL
	}
	totalL := totalUL / 1e6
	finalStr := fmtNumber(finalVal) + " " + unit
	concStr := fmtNumber(concVal) + " " + cd
	pureMassG := cb * totalL * rp.MW
	pureMassStr := fmtMassFromG(pureMassG)

	// --- Model 1 & 2: Pure Liquid OR Commercial Concentrated Solution ---
	if rp.State == StatePureLiquid || rp.State == StateConcSoln {
		neatM := rp.NeatMolarity
		if neatM <= 0 {
			neatM = computeNeatMolarity(rp.MW, rp.DensityGPerML, rp.PurityPct)
		}
		if cb > neatM*(1+1e-6) {
			label := "纯液"
			if rp.State == StateConcSoln {
				label = fmt.Sprintf("%s%% w/w 原液", fmtNumber(rp.PurityPct))
			}
			return makeImpossible("molarity", ref, inputSpan, fmt.Sprintf("目标浓度 %s 超过 %s (%s) 最大浓度 %s M", concStr, ref, label, fmtNumber(neatM))), true
		}
		volL := cb * totalL / neatM
		volUL := volL * 1e6
		volStr := fmtVolFromUL(volUL)
		serial := computeSerialDilutionHint(volUL, totalUL)

		var sec string
		var summary string
		if rp.State == StateConcSoln {
			sec = fmt.Sprintf("≈ %s 溶质 (%s%% w/w, MW %s, ρ %s g/mL, 原液 %s M)", pureMassStr, fmtNumber(rp.PurityPct), fmtConst(rp.MW), fmtConst(rp.DensityGPerML), fmtNumber(neatM))
			summary = fmt.Sprintf("→ %s (%s%%, ρ %s, ≈ %s) 定容至 %s", volStr, fmtNumber(rp.PurityPct), fmtConst(rp.DensityGPerML), pureMassStr, finalStr)
		} else {
			sec = fmt.Sprintf("≈ %s (MW %s, ρ %s g/mL, %s M)", pureMassStr, fmtConst(rp.MW), fmtConst(rp.DensityGPerML), fmtNumber(neatM))
			summary = fmt.Sprintf("→ %s (纯液 ρ %s, ≈ %s) 定容至 %s", volStr, fmtConst(rp.DensityGPerML), pureMassStr, finalStr)
		}
		if serial != "" {
			summary += " · " + serial
		}
		dilText := "定容至 " + finalStr
		return InlineCalcSuggestion{
			Kind:          "molarity",
			ReagentRef:    ref,
			InputSpan:     inputSpan,
			FinalVolVal:   finalVal,
			FinalVolUnit:  unit,
			SummaryText:   summary,
			StockVolText:  volStr,
			DiluentText:   dilText,
			InlineToken:   fmt.Sprintf("%s [%s · %s → %s 定容至 %s]", ref, concStr, finalStr, volStr, finalStr),
			Status:        "ok",
			PhysicalState: rp.State,
			WarningHint:   rp.SafetyNote,
			SerialHint:    serial,
			SecondaryNote: sec,
			SourceProp:    rp.SourceProp,
			PrepMode:      "pipette",
			StockVolUL:    volUL,
			MassG:         pureMassG,
			MWUsed:        rp.MW,
			DensityUsed:   rp.DensityGPerML,
			PurityUsed:    rp.PurityPct,
			NeatMolarity:  neatM,
		}, true
	}

	// --- Model 3: Solid Powder ---
	state := rp.State
	if state == StateUnknown {
		state = StateSolid
	}
	warn := appendSolubilityWarning(rp.SafetyNote, rp, cb*rp.MW)
	return InlineCalcSuggestion{
		Kind:          "molarity",
		ReagentRef:    ref,
		InputSpan:     inputSpan,
		FinalVolVal:   finalVal,
		FinalVolUnit:  unit,
		SummaryText:   fmt.Sprintf("→ %s (MW %s) 定容至 %s", pureMassStr, fmtNumber(rp.MW), finalStr),
		StockVolText:  pureMassStr,
		DiluentText:   "定容至 " + finalStr,
		InlineToken:   fmt.Sprintf("%s [%s · %s → %s]", ref, concStr, finalStr, pureMassStr),
		Status:        "ok",
		PhysicalState: state,
		WarningHint:   warn,
		SecondaryNote: fmt.Sprintf("MW %s g/mol", fmtNumber(rp.MW)),
		SourceProp:    rp.SourceProp,
		PrepMode:      "weigh",
		MassG:         pureMassG,
		MWUsed:        rp.MW,
	}, true
}

func calcNormality(ref string, normVal float64, normUnit string, finalVal float64, finalUnit string, rp resolvedProp, inputSpan string) (InlineCalcSuggestion, bool) {
	if finalVal <= 0 {
		return makeImpossible("normality", ref, inputSpan, "目标体积必须大于 0"), true
	}
	if normVal <= 0 {
		return makeImpossible("normality", ref, inputSpan, "目标当量浓度必须大于 0"), true
	}
	cf, nBase, nd := concToCanonical(normVal, normUnit)
	if cf != "normality" {
		return InlineCalcSuggestion{}, false
	}

	// If Pantry or inline metadata provides a stock concentration, dilute via C1*V1 = C2*V2!
	if rp.State == StateStock && rp.StockVal > 0 && rp.StockUnit != "" {
		return calcStockToWork(ref, rp.StockVal, rp.StockUnit, rp.StockPctMode, normVal, normUnit, "", finalVal, finalUnit, rp, inputSpan)
	}

	// STRICT SAFETY GATE: never assume valence = 1 for unknown compounds!
	if rp.EquivalentsPerMol <= 0 {
		return makeNeedsInfo("normality", ref, inputSpan, rp.State, []string{"价态 (eq/mol)"}, "未知化合物的当量浓度 (N) 取决于反应价态，请明确摩尔浓度 (M) 或补充如 (eq/mol=2) / (2 价)"), true
	}

	molarVal := nBase / float64(rp.EquivalentsPerMol)
	sug, ok := calcMolaritySmart(ref, molarVal, "M", finalVal, finalUnit, rp, inputSpan)
	if !ok {
		return sug, false
	}
	sug.Kind = "normality"
	sug.EquivalentsUsed = rp.EquivalentsPerMol
	sug.NormalityUsed = nBase
	if sug.Status == "impossible" {
		return sug, true
	}
	if sug.Status == "needs_info" {
		return sug, true
	}
	normStr := fmtNumber(normVal) + " " + nd
	molarStr := fmtNumber(molarVal) + " M"
	eqNote := fmt.Sprintf("%s = %s (eq/mol=%d)", normStr, molarStr, rp.EquivalentsPerMol)
	if rp.CanonicalName == "85% 磷酸 (H3PO4)" && rp.EquivalentsPerMol == 3 {
		eqNote += "，按三元完全中和计"
	}
	sug.SecondaryNote = appendNote(eqNote, sug.SecondaryNote)
	unit, _ := normalizeVolUnit(finalUnit)
	finalStr := fmtNumber(sug.FinalVolVal) + " " + unit
	if sug.PrepMode == "pipette" {
		sug.InlineToken = fmt.Sprintf("%s [%s · %s → %s 定容至 %s]", ref, normStr, finalStr, sug.StockVolText, finalStr)
	} else {
		sug.InlineToken = fmt.Sprintf("%s [%s · %s → %s]", ref, normStr, finalStr, sug.StockVolText)
	}
	sug.SummaryText = fmt.Sprintf("→ %s（%s = %s，%d 价）定容至 %s", sug.StockVolText, normStr, molarStr, rp.EquivalentsPerMol, finalStr)
	return sug, true
}

func calcReverseConc(ref string, massVal float64, massUnit string, volVal float64, volUnit string, solvent string, rp resolvedProp, inputSpan string) (InlineCalcSuggestion, bool) {
	if volVal <= 0 || massVal <= 0 {
		return makeImpossible("reverse_conc", ref, inputSpan, "体积与质量均必须大于 0"), true
	}
	_, massFactorG := normalizeMassUnit(massUnit)
	massG := massVal * massFactorG
	vUnit, volFactorUL := normalizeVolUnit(volUnit)
	totalUL := volVal * volFactorUL
	if strings.EqualFold(volUnit, "nl") || strings.EqualFold(volUnit, "纳升") {
		volVal = totalUL
	}
	totalL := totalUL / 1e6
	concGL := massG / totalL // == mg/mL
	pctWV := concGL / 10.0

	var concDisp string
	switch {
	case concGL >= 1:
		concDisp = fmtNumber(concGL) + " mg/mL"
	case concGL >= 1e-3:
		concDisp = fmtNumber(concGL*1e3) + " μg/mL"
	default:
		concDisp = fmtNumber(concGL*1e6) + " ng/mL"
	}

	parts := []string{concDisp, fmtNumber(pctWV) + "% w/v"}
	if rp.MW > 0 {
		molarM := concGL / rp.MW
		switch {
		case molarM >= 1:
			parts = append(parts, "≈ "+fmtNumber(molarM)+" M")
		case molarM >= 1e-3:
			parts = append(parts, "≈ "+fmtNumber(molarM*1e3)+" mM")
		case molarM >= 1e-6:
			parts = append(parts, "≈ "+fmtNumber(molarM*1e6)+" μM")
		default:
			parts = append(parts, "≈ "+fmtNumber(molarM*1e9)+" nM")
		}
	}
	warn := appendSolubilityWarning(rp.SafetyNote, rp, concGL)
	finalStr := fmtNumber(volVal) + " " + vUnit
	massStr := fmtMassFromG(massG)
	dilDesc := massStr + " / " + finalStr
	if solvent != "" {
		dilDesc = massStr + " / " + finalStr + " " + solvent
	}
	summary := "≈ " + strings.Join(parts, " · ")
	return InlineCalcSuggestion{
		Kind:          "reverse_conc",
		ReagentRef:    ref,
		InputSpan:     inputSpan,
		FinalVolVal:   volVal,
		FinalVolUnit:  vUnit,
		SummaryText:   summary,
		StockVolText:  concDisp,
		DiluentText:   dilDesc,
		InlineToken:   fmt.Sprintf("%s [%s / %s → %s]", ref, massStr, finalStr, concDisp),
		Status:        "ok",
		PhysicalState: rp.State,
		WarningHint:   warn,
		SecondaryNote: strings.Join(parts, " · "),
		SourceProp:    rp.SourceProp,
		PrepMode:      "calc_conc",
		MassG:         massG,
		PctMode:       "w/v",
		MWUsed:        rp.MW,
	}, true
}

func calcMassConcPrep(ref string, concVal float64, concUnit string, finalVal float64, finalUnit string, rp resolvedProp, inputSpan string) (InlineCalcSuggestion, bool) {
	if finalVal <= 0 {
		return makeImpossible("mass_conc", ref, inputSpan, "目标体积必须大于 0"), true
	}
	if concVal <= 0 {
		return makeImpossible("mass_conc", ref, inputSpan, "目标浓度必须大于 0"), true
	}
	cf, cbGL, cd := concToCanonical(concVal, concUnit)
	if cf != "mass" {
		return InlineCalcSuggestion{}, false
	}
	unit, factor := normalizeVolUnit(finalUnit)
	totalUL := finalVal * factor
	if strings.EqualFold(finalUnit, "nl") || strings.EqualFold(finalUnit, "纳升") {
		finalVal = totalUL
	}
	totalL := totalUL / 1e6
	massG := cbGL * totalL
	massStr := fmtMassFromG(massG)
	finalStr := fmtNumber(finalVal) + " " + unit
	concStr := fmtNumber(concVal) + " " + cd

	// If known pure liquid with density, offer pipetting volume as primary.
	if rp.State == StatePureLiquid && rp.DensityGPerML > 0 {
		volUL := (massG / rp.DensityGPerML) * 1000.0
		volStr := fmtVolFromUL(volUL)
		serial := computeSerialDilutionHint(volUL, totalUL)
		summary := fmt.Sprintf("→ %s (≈ %s) 定容至 %s", volStr, massStr, finalStr)
		if serial != "" {
			summary += " · " + serial
		}
		return InlineCalcSuggestion{
			Kind:          "mass_conc",
			ReagentRef:    ref,
			InputSpan:     inputSpan,
			FinalVolVal:   finalVal,
			FinalVolUnit:  unit,
			SummaryText:   summary,
			StockVolText:  volStr,
			DiluentText:   "定容至 " + finalStr,
			InlineToken:   fmt.Sprintf("%s [%s · %s → %s 定容至 %s]", ref, concStr, finalStr, volStr, finalStr),
			Status:        "ok",
			PhysicalState: StatePureLiquid,
			WarningHint:   rp.SafetyNote,
			SerialHint:    serial,
			SecondaryNote: fmt.Sprintf("≈ %s (ρ %s g/mL)", massStr, fmtNumber(rp.DensityGPerML)),
			SourceProp:    rp.SourceProp,
			PrepMode:      "pipette",
			StockVolUL:    volUL,
			MassG:         massG,
			DensityUsed:   rp.DensityGPerML,
		}, true
	}

	warn := appendSolubilityWarning(rp.SafetyNote, rp, cbGL)
	return InlineCalcSuggestion{
		Kind:          "mass_conc",
		ReagentRef:    ref,
		InputSpan:     inputSpan,
		FinalVolVal:   finalVal,
		FinalVolUnit:  unit,
		SummaryText:   fmt.Sprintf("→ %s 定容至 %s", massStr, finalStr),
		StockVolText:  massStr,
		DiluentText:   "定容至 " + finalStr,
		InlineToken:   fmt.Sprintf("%s [%s · %s → %s]", ref, concStr, finalStr, massStr),
		Status:        "ok",
		PhysicalState: StateSolid,
		WarningHint:   warn,
		SourceProp:    rp.SourceProp,
		PrepMode:      "weigh",
		MassG:         massG,
		MWUsed:        rp.MW,
	}, true
}

// SuggestInlineCalc inspects text before the cursor and returns a live inline calculation
// suggestion across all 4 physical models (pure liquid, concentrated solution, solid powder,
// and stock-to-work dilution including cross-family MW conversion and inline prose hints).
func SuggestInlineCalc(lineBeforeCursor string, lookupMW func(name string) float64) (InlineCalcSuggestion, bool) {
	return suggestInlineCalcCore(lineBeforeCursor, lookupMW, nil)
}

// SuggestInlineCalcWithPantry extends SuggestInlineCalc with full Pantry reagent metadata
// (MW, stock concentration in Notes, physical state inferred from QtyUnit).
func SuggestInlineCalcWithPantry(lineBeforeCursor string, pantry []PantryStockSnapshot) (InlineCalcSuggestion, bool) {
	return suggestInlineCalcCore(lineBeforeCursor, nil, pantry)
}

func suggestInlineCalcCore(lineBeforeCursor string, lookupMW func(name string) float64, pantry []PantryStockSnapshot) (InlineCalcSuggestion, bool) {
	trimmed := strings.TrimRight(lineBeforeCursor, " \t")
	if trimmed == "" {
		return InlineCalcSuggestion{}, false
	}
	// Do not trigger inside an already-committed token.
	if strings.HasSuffix(trimmed, "]") && strings.Contains(trimmed, "→") {
		return InlineCalcSuggestion{}, false
	}

	// Pre-check comma-separated trailing final volume BEFORE narrowing clause at comma:
	// e.g. "将 10 mM 母液稀释至 100 nM，终体积 10 mL", "从 2 mg/mL 稀释成 50 μg/mL，配 20 mL",
	//      "PBS 中加入 5% w/v BSA，配 50 mL"
	origSpan := ""
	solventCtx := ""
	clause := ""
	if m := reTrailingFinalVol.FindStringSubmatch(trimmed); len(m) >= 4 {
		body := strings.TrimSpace(m[1])
		fVolStr := m[2]
		fUnitStr := m[3]
		if !reNonPrepClause.MatchString(body) {
			// Check for leading sentence break before body (e.g. "步骤 2。PBS 中加入 ...")
			if brk := lastClauseBreakOutsideParens(body); brk > 0 && brk < len(body) {
				body = strings.TrimLeft(body[brk:], " \t")
			}
			// Peel solvent prefix if present: "PBS 中加入 5% w/v BSA" -> solvent="PBS", body="5% w/v BSA"
			if ms := reSolventJoin.FindStringSubmatch(body); len(ms) >= 3 {
				solventCtx = strings.TrimSpace(ms[1])
				body = strings.TrimSpace(ms[2])
			}
			origSpan = trimmed
			clause = fmt.Sprintf("%s %s %s", body, fVolStr, fUnitStr)
		}
	}

	if clause == "" {
		// Narrow to the latest clause outside parentheses so "步骤 1，某液体 (ρ=1.05, MW=150) 50 mM 10 mL"
		// preserves the full parenthesized descriptor while dropping unrelated earlier text.
		clauseStart := 0
		if brk := lastClauseBreakOutsideParens(trimmed); brk > 0 && brk < len(trimmed) {
			clauseStart = brk
		}
		clause = strings.TrimLeft(trimmed[clauseStart:], " \t")
		if clause == "" {
			return InlineCalcSuggestion{}, false
		}
		if ms := reSolventJoin.FindStringSubmatch(clause); len(ms) >= 3 {
			solventCtx = strings.TrimSpace(ms[1])
			clause = strings.TrimSpace(ms[2])
		}
	}

	if reNonPrepClause.MatchString(clause) {
		return InlineCalcSuggestion{}, false
	}

	span := trimLeadingVerbFromSpan(clause)
	if origSpan != "" {
		span = origSpan
	}
	finalize := func(s InlineCalcSuggestion, ok bool) (InlineCalcSuggestion, bool) {
		if !ok {
			return s, false
		}
		if origSpan != "" {
			s.InputSpan = origSpan
		}
		if solventCtx != "" && s.Status == "ok" && strings.HasPrefix(s.DiluentText, "定容至 ") {
			s.DiluentText = solventCtx + " " + s.DiluentText
		}
		return s, true
	}
	_ = reLeadingNegSplit

	// (f4) Reverse concentration calculation: "取 50 mL 水加入 0.5 g BSA", "0.5 g BSA 溶于 50 mL 水"
	if m := reReverseConcVolFirst.FindStringSubmatch(clause); len(m) >= 7 {
		vVal, err1 := strconv.ParseFloat(m[1], 64)
		vUnit := m[2]
		solvent := strings.TrimSpace(m[3])
		mVal, err2 := strconv.ParseFloat(m[4], 64)
		mUnit := m[5]
		rawRef := strings.TrimSpace(m[6])
		if err1 == nil && err2 == nil && rawRef != "" && !isNoiseRef(rawRef) {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			ref := strings.TrimSpace(rp.DisplayName)
			if ref == "" {
				ref = rawRef
			}
			return finalize(calcReverseConc(ref, mVal, mUnit, vVal, vUnit, solvent, rp, span))
		}
	}
	if m := reReverseConcMassFirst.FindStringSubmatch(clause); len(m) >= 7 {
		mVal, err1 := strconv.ParseFloat(m[1], 64)
		mUnit := m[2]
		rawRef := strings.TrimSpace(m[3])
		vVal, err2 := strconv.ParseFloat(m[4], 64)
		vUnit := m[5]
		solvent := strings.TrimSpace(m[6])
		if err1 == nil && err2 == nil && rawRef != "" && !isNoiseRef(rawRef) {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			ref := strings.TrimSpace(rp.DisplayName)
			if ref == "" {
				ref = rawRef
			}
			return finalize(calcReverseConc(ref, mVal, mUnit, vVal, vUnit, solvent, rp, span))
		}
	}

	// (f3) Inverted order: "配制 500 mL 150 mM NaCl", "配 2 mL 10 mM DMSO", "配 500 mL 1 N H2SO4"
	if m := reInvertedPrep.FindStringSubmatch(clause); len(m) >= 7 {
		fVolStr := m[1]
		fUnitStr := m[2]
		cValStr := m[3]
		cUnitStr := m[4]
		pctModeStr := m[5]
		rawRef := strings.TrimSpace(m[6])
		if rawRef != "" && !isNoiseRef(rawRef) && !reActionInRef.MatchString(rawRef) {
			concPart := cValStr + " " + cUnitStr
			if cUnitStr == "%" {
				concPart = cValStr + "%"
				if pctModeStr != "" {
					concPart += " " + pctModeStr
				}
			}
			canon := fmt.Sprintf("%s %s %s %s", rawRef, concPart, fVolStr, fUnitStr)
			out, ok := suggestInlineCalcCore(canon, lookupMW, pantry)
			if ok {
				out.InputSpan = span
				return finalize(out, true)
			}
		}
	}

	// (a) Ratio dilution: "@Akt-Ab 1:1000 5mL"
	if m := reRatioDilution.FindStringSubmatch(clause); len(m) >= 5 {
		ref := stripLeadingReagentVerbs(m[1])
		ratio, err1 := strconv.ParseFloat(m[2], 64)
		fVol, err2 := strconv.ParseFloat(m[3], 64)
		if err1 == nil && err2 == nil {
			return finalize(calcDilution(ref, ratio, fVol, m[4], m[0]))
		}
	}

	// (b2) Inline prose stock declaration BEFORE general stock->work so parens stay intact:
	// "某抗体母液 (2 mg/mL) 配 5 μg/mL 10 mL", "某试剂 (100 mM 储备液) 配 50 μM 20 mL", "Taq (5 U/μL) 配 0.025 U/μL 50 μL"
	if m := reInlineStockToWork.FindStringSubmatch(clause); len(m) >= 7 {
		rawRef := strings.TrimSpace(m[1])
		wv, err1 := strconv.ParseFloat(m[2], 64)
		wUnit := m[3]
		wPct := strings.ToLower(m[4])
		fVol, err2 := strconv.ParseFloat(m[5], 64)
		fUnit := m[6]
		if err1 == nil && err2 == nil {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			if rp.StockVal > 0 && rp.StockUnit != "" {
				ref := stripLeadingVerbRef(rp.DisplayName)
				return finalize(calcStockToWork(ref, rp.StockVal, rp.StockUnit, rp.StockPctMode, wv, wUnit, wPct, fVol, fUnit, rp, span))
			}
		}
	}

	// (b1) Explicit stock-to-working dilution (same-family & cross-family)
	if m := reStockToWork.FindStringSubmatch(clause); len(m) >= 10 {
		rawRef := strings.TrimSpace(m[1])
		sv, err1 := strconv.ParseFloat(m[2], 64)
		sUnit := m[3]
		sPct := strings.ToLower(m[4])
		wv, err2 := strconv.ParseFloat(m[5], 64)
		wUnit := m[6]
		wPct := strings.ToLower(m[7])
		fVol, err3 := strconv.ParseFloat(m[8], 64)
		fUnit := m[9]
		if err1 == nil && err2 == nil && err3 == nil {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			ref := stripLeadingVerbRef(rp.DisplayName)
			if ref == "" {
				ref = stripLeadingVerbRef(rawRef)
			}
			return finalize(calcStockToWork(ref, sv, sUnit, sPct, wv, wUnit, wPct, fVol, fUnit, rp, span))
		}
	}

	// (b3) Fold stock shorthand: "10X 500 mL" or "@PBS 10X 500 mL"
	if m := reStockFold.FindStringSubmatch(clause); len(m) >= 5 {
		rawRef := strings.TrimSpace(m[1])
		sv, err1 := strconv.ParseFloat(m[2], 64)
		fVol, err2 := strconv.ParseFloat(m[3], 64)
		if err1 == nil && err2 == nil && sv > 1 {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			ref := stripLeadingVerbRef(rawRef)
			return finalize(calcStockToWork(ref, sv, "X", "", 1, "X", "", fVol, m[4], rp, span))
		}
	}

	// (d1) Normality: "1 N H2SO4 500 mL" or "H2SO4 1 N 500 mL" (strict valence safety gate!)
	if m := reNormalityBeforeRef.FindStringSubmatch(clause); len(m) >= 6 {
		nv, err1 := strconv.ParseFloat(m[1], 64)
		nUnit := m[2]
		rawRef := strings.TrimSpace(m[3])
		fVol, err2 := strconv.ParseFloat(m[4], 64)
		fUnit := m[5]
		if err1 == nil && err2 == nil && !reDateGuard.MatchString(rawRef) && !reStatNContext.MatchString(clause) && !reActionInRef.MatchString(rawRef) && !strings.HasPrefix(rawRef, "=") {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			ref := strings.TrimSpace(rp.DisplayName)
			if ref == "" {
				ref = strings.TrimSpace(stripLeadingReagentVerbs(rawRef))
			}
			if ref != "" && !isNoiseRef(ref) {
				return finalize(calcNormality(ref, nv, nUnit, fVol, fUnit, rp, span))
			}
		}
	}
	if m := reNormalityAfterRef.FindStringSubmatch(clause); len(m) >= 6 {
		rawRef := strings.TrimSpace(m[1])
		nv, err1 := strconv.ParseFloat(m[2], 64)
		nUnit := m[3]
		fVol, err2 := strconv.ParseFloat(m[4], 64)
		fUnit := m[5]
		if err1 == nil && err2 == nil && !reDateGuard.MatchString(rawRef) && !reStatNContext.MatchString(clause) && !reActionInRef.MatchString(rawRef) {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			ref := strings.TrimSpace(rp.DisplayName)
			if ref == "" {
				ref = strings.TrimSpace(stripLeadingReagentVerbs(rawRef))
			}
			if ref != "" && !isNoiseRef(ref) {
				return finalize(calcNormality(ref, nv, nUnit, fVol, fUnit, rp, span))
			}
		}
	}

	// (d3) Molarity before reagent: "50 mM Tris-HCl 100 mL", "配制 10 mM DMSO 2 mL"
	if m := reMolarityBeforeRef.FindStringSubmatch(clause); len(m) >= 6 {
		cv, err1 := strconv.ParseFloat(m[1], 64)
		cUnit := m[2]
		rawRef := strings.TrimSpace(m[3])
		fVol, err2 := strconv.ParseFloat(m[4], 64)
		fUnit := m[5]
		if err1 == nil && err2 == nil && !reDateGuard.MatchString(rawRef) && !reActionInRef.MatchString(rawRef) {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			ref := strings.TrimSpace(rp.DisplayName)
			if ref == "" {
				ref = strings.TrimSpace(stripLeadingReagentVerbs(rawRef))
			}
			if ref != "" && !isNoiseRef(ref) {
				out, ok := calcMolaritySmart(ref, cv, cUnit, fVol, fUnit, rp, span)
				if ok && out.Status == "ok" && rp.HasInline && !rp.HasBuiltin && rp.InlineHints.RawParen != "" && !strings.Contains(out.InlineToken, "(") && !strings.Contains(out.InlineToken, "（") {
					tokRef := strings.TrimSpace(reTrailingVerbSuffix.ReplaceAllString(stripLeadingReagentVerbs(rawRef), ""))
					if tokRef != "" && strings.HasPrefix(out.InlineToken, ref+" [") {
						out.InlineToken = tokRef + out.InlineToken[len(ref):]
					}
				}
				return finalize(out, ok)
			}
		}
	}

	// (d2) Molarity calculation (run BEFORE percentage so "98% H2SO4 (ρ=1.84, MW=98.08) 1 M 500 mL" matches molarity!)
	if m := reMolarity.FindStringSubmatch(clause); len(m) >= 6 {
		rawRef := strings.TrimSpace(m[1])
		cv, err1 := strconv.ParseFloat(m[2], 64)
		cUnit := m[3]
		fVol, err2 := strconv.ParseFloat(m[4], 64)
		fUnit := m[5]
		if err1 == nil && err2 == nil && !reDateGuard.MatchString(rawRef) {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			ref := strings.TrimSpace(rp.DisplayName)
			if ref == "" {
				ref = strings.TrimSpace(stripLeadingReagentVerbs(rawRef))
			}
			if ref != "" && !isNoiseRef(ref) && !reActionInRef.MatchString(ref) {
				out, ok := calcMolaritySmart(ref, cv, cUnit, fVol, fUnit, rp, span)
				// Preserve inline property parentheses in InlineToken so RecalculateInlineToken
				// can round-trip unknown compounds (e.g. "未知化合物X (MW=342.5) [10 mM · 5 mL → 17.125 mg]").
				if ok && out.Status == "ok" && rp.HasInline && !rp.HasBuiltin && rp.InlineHints.RawParen != "" && !strings.Contains(out.InlineToken, "(") && !strings.Contains(out.InlineToken, "（") {
					tokRef := strings.TrimSpace(reTrailingVerbSuffix.ReplaceAllString(stripLeadingReagentVerbs(rawRef), ""))
					if tokRef != "" && strings.HasPrefix(out.InlineToken, ref+" [") {
						out.InlineToken = tokRef + out.InlineToken[len(ref):]
					}
				}
				return finalize(out, ok)
			}
		}
	}

	// (c1) Percentage solution (reagent before %): "BSA 5% w/v 50 mL", "Triton X-100 0.1% v/v 100 mL"
	if m := rePctAfterRef.FindStringSubmatch(clause); len(m) >= 7 {
		rawRef := strings.TrimSpace(m[1])
		pv, err1 := strconv.ParseFloat(m[2], 64)
		pMode := strings.ToLower(m[3])
		if pMode == "" {
			pMode = strings.ToLower(m[4])
		}
		fVol, err2 := strconv.ParseFloat(m[5], 64)
		fUnit := m[6]
		if err1 == nil && err2 == nil && rawRef != "" {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			ref := strings.TrimSpace(rp.DisplayName)
			if ref == "" {
				ref = strings.TrimSpace(stripLeadingReagentVerbs(rawRef))
			}
			if ref != "" && !isNoiseRef(ref) && !reActionInRef.MatchString(ref) {
				return finalize(calcPctSolution(ref, pv, pMode, fVol, fUnit, rp, span))
			}
		}
	}

	// (c2) Percentage solution (% before reagent): "5% 乙醇 100 mL", "5% NaCl 100 mL"
	if m := rePctBeforeRef.FindStringSubmatch(clause); len(m) >= 7 {
		pv, err1 := strconv.ParseFloat(m[1], 64)
		pMode := strings.ToLower(m[2])
		if pMode == "" {
			pMode = strings.ToLower(m[3])
		}
		rawRef := strings.TrimSpace(m[4])
		fVol, err2 := strconv.ParseFloat(m[5], 64)
		fUnit := m[6]
		if err1 == nil && err2 == nil && rawRef != "" {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			ref := strings.TrimSpace(rp.DisplayName)
			if ref == "" {
				ref = strings.TrimSpace(stripLeadingReagentVerbs(rawRef))
			}
			if ref != "" && !isNoiseRef(ref) && !reActionInRef.MatchString(ref) {
				return finalize(calcPctSolution(ref, pv, pMode, fVol, fUnit, rp, span))
			}
		}
	}

	// (e) Direct mass-concentration prep (no stock): "BSA 5 mg/mL 10 mL", "NaCl 10 g/L 500 mL"
	if m := reMassConcPrep.FindStringSubmatch(clause); len(m) >= 6 {
		rawRef := strings.TrimSpace(m[1])
		cv, err1 := strconv.ParseFloat(m[2], 64)
		cUnit := m[3]
		fVol, err2 := strconv.ParseFloat(m[4], 64)
		fUnit := m[5]
		if err1 == nil && err2 == nil && !reDateGuard.MatchString(rawRef) {
			rp := resolveChemProps(rawRef, lookupMW, pantry)
			ref := strings.TrimSpace(stripLeadingReagentVerbs(rawRef))
			if ref != "" && !isNoiseRef(ref) && !reActionInRef.MatchString(ref) && !strings.ContainsAny(rawRef, "()") && !strings.ContainsAny(rawRef, "（）") {
				return finalize(calcMassConcPrep(ref, cv, cUnit, fVol, fUnit, rp, span))
			}
		}
	}

	return InlineCalcSuggestion{}, false
}

func isNoiseRef(ref string) bool {
	switch strings.ToLower(strings.TrimSpace(ref)) {
	case "at", "in", "on", "of", "for", "by", "with", "from", "to", "the", "a", "an", "and", "or", "is", "was", "rpm", "min", "hr", "sec", "ph", "od", "temp":
		return true
	default:
		return false
	}
}

// RecalculateInlineToken re-parses a committed inline token (e.g. "@Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL]")
// and recomputes it in place for a new final volume and unit.
func RecalculateInlineToken(token string, newFinalVol float64, newUnit string, lookupMW func(name string) float64) (InlineCalcSuggestion, bool) {
	return recalcInlineTokenCore(token, newFinalVol, newUnit, lookupMW, nil)
}

// RecalculateInlineTokenWithPantry recomputes a committed inline token using Pantry metadata.
func RecalculateInlineTokenWithPantry(token string, newFinalVol float64, newUnit string, pantry []PantryStockSnapshot) (InlineCalcSuggestion, bool) {
	return recalcInlineTokenCore(token, newFinalVol, newUnit, nil, pantry)
}

func recalcInlineTokenCore(token string, newFinalVol float64, newUnit string, lookupMW func(name string) float64, pantry []PantryStockSnapshot) (InlineCalcSuggestion, bool) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" || newFinalVol <= 0 {
		return InlineCalcSuggestion{}, false
	}
	if strings.TrimSpace(newUnit) == "" {
		newUnit = "mL"
	}
	m := reCommittedToken.FindStringSubmatch(trimmed)
	if len(m) < 3 {
		return InlineCalcSuggestion{}, false
	}
	ref := strings.TrimSpace(m[1])
	spec := strings.TrimSpace(m[2])

	var synth string
	if strings.HasPrefix(spec, "1:") || strings.HasPrefix(spec, "1：") {
		synth = fmt.Sprintf("%s %s %s %s", ref, spec, fmtNumber(newFinalVol), newUnit)
	} else if strings.Contains(spec, "→") || strings.Contains(spec, "->") {
		normSpec := strings.ReplaceAll(spec, "→", " -> ")
		synth = fmt.Sprintf("%s %s %s %s", ref, normSpec, fmtNumber(newFinalVol), newUnit)
	} else {
		synth = fmt.Sprintf("%s %s %s %s", ref, spec, fmtNumber(newFinalVol), newUnit)
	}
	// If it was a ref-less stock token like "[10X · 500 mL → ...]", drop dummy ref.
	if strings.HasPrefix(trimmed, "[") {
		if m2 := regexp.MustCompile(`^\[([^·\]]+)·`).FindStringSubmatch(trimmed); len(m2) >= 2 {
			synth = fmt.Sprintf("%s %s %s", strings.TrimSpace(m2[1]), fmtNumber(newFinalVol), newUnit)
		}
	}
	out, ok := suggestInlineCalcCore(synth, lookupMW, pantry)
	if ok {
		out.InputSpan = trimmed
	}
	return out, ok
}
