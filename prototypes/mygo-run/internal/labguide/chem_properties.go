package labguide

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// PhysicalState identifies the physical form of a reagent at room temperature (20–25 °C).
type PhysicalState string

const (
	StateUnknown    PhysicalState = ""
	StatePureLiquid PhysicalState = "pure_liquid" // neat liquid reagent (pipette volume)
	StateConcSoln   PhysicalState = "conc_soln"   // commercial concentrated solution (w/w % + density)
	StateSolid      PhysicalState = "solid"       // powder / crystal / anhydrous or hydrate (weigh mass)
	StateStock      PhysicalState = "stock"       // liquid stock solution with known concentration
)

// ChemProperty holds verified physical constants for a laboratory reagent at 20–25 °C.
type ChemProperty struct {
	CanonicalName     string
	Formula           string
	State             PhysicalState
	MW                float64 // g/mol (formula unit incl. waters of hydration)
	DensityGPerML     float64 // g/mL at 20–25 °C (0 for solids)
	PurityPct         float64 // w/w % (100 for neat pure liquids; e.g. 37 for conc. HCl)
	NeatMolarity      float64 // mol/L derived as 10 * DensityGPerML * PurityPct / MW (0 for solids)
	EquivalentsPerMol int     // acid/base equivalence (eq/mol) for Normality N <-> M (0 = unknown)
	SolubilityGL      float64 // approx. RT (20–25 °C) water solubility upper limit in g/L (0 = unspecified)
	SolubilityNote    string  // gentle RT solubility / dissolution advice (never hard-blocks)
	DefaultPct        string  // default "%" interpretation: "v/v" for liquids, "w/v" for solids
	SafetyNote        string
	HydrateNote       string
	Aliases           []string
}

// InlineChemHints holds chemical properties parsed directly from inline prose or parentheses.
type InlineChemHints struct {
	HasMW             bool
	MW                float64
	HasDensity        bool
	DensityGPerML     float64
	HasPurity         bool
	PurityPct         float64
	PurityMode        string // "w/w" | "v/v" | "w/v" | ""
	HasEquivalents    bool
	EquivalentsPerMol int
	HasState          bool
	State             PhysicalState
	HasStock          bool
	StockVal          float64
	StockUnit         string
	StockPctMode      string // "w/w" | "v/v" | "w/v" | ""
	CleanedRef        string
	RawParen          string
}

// builtinChemDB contains verified room-temperature (20–25 °C) constants:
//   - ~52 pure liquids (MW, ρ, purity, neat molarity)
//   - ~19 commercial concentrated solutions (w/w %, ρ, MW, neat molarity)
//   - ~82 solids (anhydrous and hydrated forms explicitly separated)
var builtinChemDB = []ChemProperty{
	// =========================================================================
	// PURE LIQUIDS (StatePureLiquid) — pipette volume, mass as secondary note
	// =========================================================================
	{CanonicalName: "DMSO", Formula: "C2H6OS", State: StatePureLiquid, MW: 78.13, DensityGPerML: 1.1004, PurityPct: 100, SafetyNote: "可促渗皮肤，佩戴丁腈手套操作", Aliases: []string{"dmso", "二甲基亚砜", "dimethyl sulfoxide", "dimethylsulfoxide"}},
	{CanonicalName: "乙醇", Formula: "C2H5OH", State: StatePureLiquid, MW: 46.07, DensityGPerML: 0.789, PurityPct: 100, SafetyNote: "易燃，远离明火", Aliases: []string{"ethanol", "etoh", "无水乙醇", "absolute ethanol", "100% ethanol", "100% 乙醇", "酒精", "乙醇"}},
	{CanonicalName: "甲醇", Formula: "CH3OH", State: StatePureLiquid, MW: 32.04, DensityGPerML: 0.792, PurityPct: 100, SafetyNote: "易燃有毒，通风橱操作", Aliases: []string{"methanol", "meoh", "甲醇"}},
	{CanonicalName: "异丙醇", Formula: "C3H8O", State: StatePureLiquid, MW: 60.10, DensityGPerML: 0.786, PurityPct: 100, SafetyNote: "易燃，远离明火", Aliases: []string{"isopropanol", "ipa", "2-propanol", "i-proh", "异丙醇"}},
	{CanonicalName: "正丙醇", Formula: "C3H8O", State: StatePureLiquid, MW: 60.10, DensityGPerML: 0.803, PurityPct: 100, SafetyNote: "易燃", Aliases: []string{"1-propanol", "n-propanol", "proh", "正丙醇"}},
	{CanonicalName: "正丁醇", Formula: "C4H10O", State: StatePureLiquid, MW: 74.12, DensityGPerML: 0.810, PurityPct: 100, SafetyNote: "易燃，刺激性气味", Aliases: []string{"1-butanol", "n-butanol", "buoh", "正丁醇"}},
	{CanonicalName: "异戊醇", Formula: "C5H12O", State: StatePureLiquid, MW: 88.15, DensityGPerML: 0.809, PurityPct: 100, SafetyNote: "易燃，刺激性气味", Aliases: []string{"isoamyl alcohol", "iaa alcohol", "3-methyl-1-butanol", "异戊醇"}},
	{CanonicalName: "叔丁醇", Formula: "C4H10O", State: StatePureLiquid, MW: 74.12, DensityGPerML: 0.789, PurityPct: 100, SafetyNote: "易燃，熔点约 25 °C", Aliases: []string{"tert-butanol", "t-butanol", "tbuoh", "叔丁醇"}},
	{CanonicalName: "丙酮", Formula: "C3H6O", State: StatePureLiquid, MW: 58.08, DensityGPerML: 0.784, PurityPct: 100, SafetyNote: "高度易燃挥发，通风橱操作", Aliases: []string{"acetone", "丙酮"}},
	{CanonicalName: "乙腈", Formula: "CH3CN", State: StatePureLiquid, MW: 41.05, DensityGPerML: 0.786, PurityPct: 100, SafetyNote: "易燃有毒，通风橱操作", Aliases: []string{"acetonitrile", "acn", "mecn", "乙腈"}},
	{CanonicalName: "DMF", Formula: "C3H7NO", State: StatePureLiquid, MW: 73.09, DensityGPerML: 0.944, PurityPct: 100, SafetyNote: "生殖毒性，通风橱操作", Aliases: []string{"dmf", "n,n-dimethylformamide", "二甲基甲酰胺", "n,n-二甲基甲酰胺"}},
	{CanonicalName: "DMAc", Formula: "C4H9NO", State: StatePureLiquid, MW: 87.12, DensityGPerML: 0.937, PurityPct: 100, SafetyNote: "生殖毒性，通风橱操作", Aliases: []string{"dmac", "dma", "n,n-dimethylacetamide", "二甲基乙酰胺"}},
	{CanonicalName: "NMP", Formula: "C5H9NO", State: StatePureLiquid, MW: 99.13, DensityGPerML: 1.028, PurityPct: 100, SafetyNote: "生殖毒性，通风橱操作", Aliases: []string{"nmp", "n-methyl-2-pyrrolidone", "n-甲基吡咯烷酮"}},
	{CanonicalName: "THF", Formula: "C4H8O", State: StatePureLiquid, MW: 72.11, DensityGPerML: 0.889, PurityPct: 100, SafetyNote: "高度易燃，防过氧化物积聚", Aliases: []string{"thf", "tetrahydrofuran", "四氢呋喃"}},
	{CanonicalName: "乙酸乙酯", Formula: "C4H8O2", State: StatePureLiquid, MW: 88.11, DensityGPerML: 0.902, PurityPct: 100, SafetyNote: "易燃挥发", Aliases: []string{"ethyl acetate", "etoac", "ea", "乙酸乙酯"}},
	{CanonicalName: "二氯甲烷", Formula: "CH2Cl2", State: StatePureLiquid, MW: 84.93, DensityGPerML: 1.326, PurityPct: 100, SafetyNote: "挥发有毒，通风橱操作", Aliases: []string{"dcm", "ch2cl2", "dichloromethane", "methylene chloride", "二氯甲烷"}},
	{CanonicalName: "氯仿", Formula: "CHCl3", State: StatePureLiquid, MW: 119.38, DensityGPerML: 1.489, PurityPct: 100, SafetyNote: "有毒疑致癌，通风橱操作", Aliases: []string{"chloroform", "chcl3", "氯仿", "三氯甲烷"}},
	{CanonicalName: "四氯化碳", Formula: "CCl4", State: StatePureLiquid, MW: 153.82, DensityGPerML: 1.594, PurityPct: 100, SafetyNote: "剧毒致癌，通风橱操作", Aliases: []string{"ccl4", "carbon tetrachloride", "四氯化碳"}},
	{CanonicalName: "1,2-二氯乙烷", Formula: "C2H4Cl2", State: StatePureLiquid, MW: 98.96, DensityGPerML: 1.253, PurityPct: 100, SafetyNote: "易燃致癌，通风橱操作", Aliases: []string{"dce", "1,2-dichloroethane", "二氯乙烷"}},
	{CanonicalName: "正己烷", Formula: "C6H14", State: StatePureLiquid, MW: 86.18, DensityGPerML: 0.659, PurityPct: 100, SafetyNote: "高度易燃，神经毒性", Aliases: []string{"hexane", "n-hexane", "正己烷", "己烷"}},
	{CanonicalName: "环己烷", Formula: "C6H12", State: StatePureLiquid, MW: 84.16, DensityGPerML: 0.779, PurityPct: 100, SafetyNote: "高度易燃", Aliases: []string{"cyclohexane", "环己烷"}},
	{CanonicalName: "正庚烷", Formula: "C7H16", State: StatePureLiquid, MW: 100.20, DensityGPerML: 0.684, PurityPct: 100, SafetyNote: "高度易燃", Aliases: []string{"heptane", "n-heptane", "正庚烷", "庚烷"}},
	{CanonicalName: "正戊烷", Formula: "C5H12", State: StatePureLiquid, MW: 72.15, DensityGPerML: 0.626, PurityPct: 100, SafetyNote: "极易燃，低沸点 36 °C", Aliases: []string{"pentane", "n-pentane", "正戊烷"}},
	{CanonicalName: "苯", Formula: "C6H6", State: StatePureLiquid, MW: 78.11, DensityGPerML: 0.876, PurityPct: 100, SafetyNote: "强致癌易燃，通风橱操作", Aliases: []string{"benzene", "c6h6", "苯"}},
	{CanonicalName: "甲苯", Formula: "C7H8", State: StatePureLiquid, MW: 92.14, DensityGPerML: 0.867, PurityPct: 100, SafetyNote: "易燃挥发，通风橱操作", Aliases: []string{"toluene", "phme", "甲苯"}},
	{CanonicalName: "二甲苯", Formula: "C8H10", State: StatePureLiquid, MW: 106.17, DensityGPerML: 0.860, PurityPct: 100, SafetyNote: "易燃刺激，通风橱操作", Aliases: []string{"xylene", "xylenes", "二甲苯"}},
	{CanonicalName: "乙醚", Formula: "C4H10O", State: StatePureLiquid, MW: 74.12, DensityGPerML: 0.713, PurityPct: 100, SafetyNote: "极易燃，严禁明火与蒸干", Aliases: []string{"diethyl ether", "et2o", "ether", "乙醚"}},
	{CanonicalName: "MTBE", Formula: "C5H12O", State: StatePureLiquid, MW: 88.15, DensityGPerML: 0.740, PurityPct: 100, SafetyNote: "高度易燃", Aliases: []string{"mtbe", "tert-butyl methyl ether", "甲基叔丁基醚"}},
	{CanonicalName: "1,4-二氧六环", Formula: "C4H8O2", State: StatePureLiquid, MW: 88.11, DensityGPerML: 1.033, PurityPct: 100, SafetyNote: "易燃疑致癌，防过氧化物", Aliases: []string{"dioxane", "1,4-dioxane", "1,4-二氧六环", "二氧六环"}},
	{CanonicalName: "吡啶", Formula: "C5H5N", State: StatePureLiquid, MW: 79.10, DensityGPerML: 0.982, PurityPct: 100, SafetyNote: "恶臭有毒易燃，通风橱操作", Aliases: []string{"pyridine", "py", "吡啶"}},
	{CanonicalName: "三乙胺", Formula: "C6H15N", State: StatePureLiquid, MW: 101.19, DensityGPerML: 0.726, PurityPct: 100, SafetyNote: "易燃强腐蚀，通风橱操作", Aliases: []string{"triethylamine", "tea", "et3n", "三乙胺"}},
	{CanonicalName: "DIPEA", Formula: "C8H19N", State: StatePureLiquid, MW: 129.24, DensityGPerML: 0.742, PurityPct: 100, SafetyNote: "易燃腐蚀，通风橱操作", Aliases: []string{"dipea", "diea", "hunig base", "n,n-diisopropylethylamine", "二异丙基乙胺"}},
	{CanonicalName: "苯胺", Formula: "C6H7N", State: StatePureLiquid, MW: 93.13, DensityGPerML: 1.022, PurityPct: 100, SafetyNote: "剧毒疑致癌，通风橱操作", Aliases: []string{"aniline", "苯胺"}},
	{CanonicalName: "β-巯基乙醇", Formula: "C2H6OS", State: StatePureLiquid, MW: 78.13, DensityGPerML: 1.114, PurityPct: 100, SafetyNote: "剧臭有毒，通风橱操作", Aliases: []string{"β-me", "beta-me", "bme", "2-me", "2-mercaptoethanol", "β-mercaptoethanol", "beta-mercaptoethanol", "β-巯基乙醇", "巯基乙醇"}},
	{CanonicalName: "甘油", Formula: "C3H8O3", State: StatePureLiquid, MW: 92.09, DensityGPerML: 1.261, PurityPct: 100, SafetyNote: "高粘度液体，建议使用粗口径吸头或称量核对", Aliases: []string{"glycerol", "glycerin", "甘油", "丙三醇"}},
	{CanonicalName: "乙二醇", Formula: "C2H6O2", State: StatePureLiquid, MW: 62.07, DensityGPerML: 1.113, PurityPct: 100, SafetyNote: "吞服有毒", Aliases: []string{"ethylene glycol", "乙二醇"}},
	{CanonicalName: "丙二醇", Formula: "C3H8O2", State: StatePureLiquid, MW: 76.09, DensityGPerML: 1.036, PurityPct: 100, Aliases: []string{"propylene glycol", "1,2-propanediol", "丙二醇"}},
	{CanonicalName: "PEG 400", Formula: "H(OCH2CH2)nOH", State: StatePureLiquid, MW: 400.0, DensityGPerML: 1.128, PurityPct: 100, SafetyNote: "平均分子量约 400；高粘度液体", Aliases: []string{"peg400", "peg 400", "peg-400", "聚乙二醇400"}},
	{CanonicalName: "冰乙酸", Formula: "CH3COOH", State: StatePureLiquid, MW: 60.05, DensityGPerML: 1.049, PurityPct: 99.7, EquivalentsPerMol: 1, SafetyNote: "强腐蚀易燃，稀释时酸缓慢入水，通风橱操作", Aliases: []string{"glacial acetic acid", "acetic acid", "hoac", "acoh", "ch3cooh", "冰乙酸", "冰醋酸", "乙酸", "醋酸"}},
	{CanonicalName: "甲酸", Formula: "HCOOH", State: StatePureLiquid, MW: 46.03, DensityGPerML: 1.220, PurityPct: 98, SafetyNote: "强腐蚀，通风橱操作，酸缓慢入水", Aliases: []string{"formic acid", "hcooh", "甲酸"}},
	{CanonicalName: "丙酸", Formula: "C3H6O2", State: StatePureLiquid, MW: 74.08, DensityGPerML: 0.993, PurityPct: 100, SafetyNote: "腐蚀性，刺激性气味", Aliases: []string{"propionic acid", "丙酸"}},
	{CanonicalName: "三氟乙酸", Formula: "CF3COOH", State: StatePureLiquid, MW: 114.02, DensityGPerML: 1.489, PurityPct: 99, SafetyNote: "强腐蚀挥发，通风橱操作", Aliases: []string{"tfa", "trifluoroacetic acid", "cf3cooh", "三氟乙酸"}},
	{CanonicalName: "TEMED", Formula: "C6H16N2", State: StatePureLiquid, MW: 116.20, DensityGPerML: 0.775, PurityPct: 100, SafetyNote: "易燃强腐蚀，通风橱操作", Aliases: []string{"temed", "tmeda", "n,n,n',n'-tetramethylethylenediamine", "四甲基乙二胺"}},
	{CanonicalName: "Triton X-100", Formula: "C14H22O(C2H4O)n", State: StatePureLiquid, MW: 647.0, DensityGPerML: 1.070, PurityPct: 100, SafetyNote: "平均 MW≈647；高粘度，常按 v/v 或 w/v 配制", Aliases: []string{"triton x-100", "triton x100", "triton-x100", "triton-x-100", "tx-100"}},
	{CanonicalName: "Tween-20", Formula: "C58H114O26", State: StatePureLiquid, MW: 1227.54, DensityGPerML: 1.100, PurityPct: 100, SafetyNote: "高粘度表面活性剂，建议慢吸慢排或提前配 10% 母液", Aliases: []string{"tween-20", "tween 20", "tween20", "polysorbate 20", "吐温20", "吐温-20"}},
	{CanonicalName: "Tween-80", Formula: "C64H124O26", State: StatePureLiquid, MW: 1309.63, DensityGPerML: 1.064, PurityPct: 100, SafetyNote: "高粘度表面活性剂，建议慢吸慢排或提前配 10% 母液", Aliases: []string{"tween-80", "tween 80", "tween80", "polysorbate 80", "吐温80", "吐温-80"}},
	{CanonicalName: "NP-40", Formula: "(C2H4O)nC15H24O", State: StatePureLiquid, MW: 603.0, DensityGPerML: 1.060, PurityPct: 100, SafetyNote: "高粘度非离子表面活性剂 (IGEPAL CA-630)", Aliases: []string{"np-40", "np40", "igepal ca-630", "igepal", "nonidet p-40"}},
	{CanonicalName: "甲酰胺", Formula: "CH3NO", State: StatePureLiquid, MW: 45.04, DensityGPerML: 1.133, PurityPct: 100, SafetyNote: "生殖毒性，通风橱操作", Aliases: []string{"formamide", "甲酰胺"}},
	{CanonicalName: "苯甲醇", Formula: "C7H8O", State: StatePureLiquid, MW: 108.14, DensityGPerML: 1.045, PurityPct: 100, Aliases: []string{"benzyl alcohol", "bnoh", "苯甲醇"}},
	{CanonicalName: "2,2,2-三氟乙醇", Formula: "C2H3F3O", State: StatePureLiquid, MW: 100.04, DensityGPerML: 1.373, PurityPct: 100, SafetyNote: "易燃有毒，通风橱操作", Aliases: []string{"tfe", "2,2,2-trifluoroethanol", "三氟乙醇", "2,2,2-三氟乙醇"}},
	{CanonicalName: "HFIP", Formula: "C3H2F6O", State: StatePureLiquid, MW: 168.04, DensityGPerML: 1.596, PurityPct: 100, SafetyNote: "强腐蚀挥发，通风橱操作", Aliases: []string{"hfip", "hexafluoroisopropanol", "六氟异丙醇"}},
	{CanonicalName: "水", Formula: "H2O", State: StatePureLiquid, MW: 18.015, DensityGPerML: 0.998, PurityPct: 100, Aliases: []string{"h2o", "water", "ddh2o", "dih2o", "milliq", "超纯水", "蒸馏水", "去离子水"}},
	{CanonicalName: "重水", Formula: "D2O", State: StatePureLiquid, MW: 20.028, DensityGPerML: 1.105, PurityPct: 99.9, Aliases: []string{"d2o", "heavy water", "重水"}},
	{CanonicalName: "二甲基砜-d6", Formula: "C2D6OS", State: StatePureLiquid, MW: 84.17, DensityGPerML: 1.190, PurityPct: 99.9, SafetyNote: "NMR 氘代试剂，防吸湿", Aliases: []string{"dmso-d6", "d6-dmso", "氘代dmso"}},
	{CanonicalName: "氘代氯仿", Formula: "CDCl3", State: StatePureLiquid, MW: 120.38, DensityGPerML: 1.500, PurityPct: 99.8, SafetyNote: "有毒挥发，通风橱操作", Aliases: []string{"cdcl3", "氘代氯仿"}},
	{CanonicalName: "乳酸", Formula: "C3H6O3", State: StatePureLiquid, MW: 90.08, DensityGPerML: 1.206, PurityPct: 85, SafetyNote: "按常见 85% w/w 溶液计，强刺激", Aliases: []string{"lactic acid", "85% lactic acid", "乳酸"}},
	{CanonicalName: "乙醇胺", Formula: "C2H7NO", State: StatePureLiquid, MW: 61.08, DensityGPerML: 1.012, PurityPct: 100, SafetyNote: "腐蚀性", Aliases: []string{"ethanolamine", "mea", "2-aminoethanol", "乙醇胺"}},
	{CanonicalName: "三乙醇胺", Formula: "C6H15NO3", State: StatePureLiquid, MW: 149.19, DensityGPerML: 1.124, PurityPct: 100, SafetyNote: "高粘度液体", Aliases: []string{"triethanolamine", "teoa", "三乙醇胺"}},
	{CanonicalName: "2-甲氧基乙醇", Formula: "C3H8O2", State: StatePureLiquid, MW: 76.09, DensityGPerML: 0.965, PurityPct: 100, SafetyNote: "生殖毒性，通风橱操作", Aliases: []string{"2-methoxyethanol", "2-甲氧基乙醇"}},
	{CanonicalName: "环丁砜", Formula: "C4H8O2S", State: StatePureLiquid, MW: 120.17, DensityGPerML: 1.261, PurityPct: 100, SafetyNote: "熔点约 27 °C，微热融化后移取", Aliases: []string{"sulfolane", "环丁砜"}},
	{CanonicalName: "硝基甲烷", Formula: "CH3NO2", State: StatePureLiquid, MW: 61.04, DensityGPerML: 1.137, PurityPct: 100, SafetyNote: "易燃易爆，通风橱操作", Aliases: []string{"nitromethane", "硝基甲烷"}},
	{CanonicalName: "二硫化碳", Formula: "CS2", State: StatePureLiquid, MW: 76.14, DensityGPerML: 1.263, PurityPct: 100, SafetyNote: "极易燃剧毒，通风橱操作", Aliases: []string{"cs2", "carbon disulfide", "二硫化碳"}},
	{CanonicalName: "乙酰丙酮", Formula: "C5H8O2", State: StatePureLiquid, MW: 100.12, DensityGPerML: 0.975, PurityPct: 100, SafetyNote: "易燃刺激", Aliases: []string{"acetylacetone", "acac", "乙酰丙酮"}},

	// =========================================================================
	// COMMERCIAL CONCENTRATED SOLUTIONS (StateConcSoln) — w/w % + ρ + MW
	// =========================================================================
	{CanonicalName: "37% 浓盐酸 (HCl)", Formula: "HCl", State: StateConcSoln, MW: 36.46, DensityGPerML: 1.19, PurityPct: 37, EquivalentsPerMol: 1, SafetyNote: "稀释时务必酸缓慢入水，通风橱操作（强腐蚀发烟）", Aliases: []string{"hcl", "37% hcl", "37% 盐酸", "37% 浓盐酸", "浓盐酸", "盐酸", "conc. hcl", "conc hcl", "hydrochloric acid", "37% hydrochloric acid"}},
	{CanonicalName: "36% 浓盐酸 (HCl)", Formula: "HCl", State: StateConcSoln, MW: 36.46, DensityGPerML: 1.18, PurityPct: 36, EquivalentsPerMol: 1, SafetyNote: "稀释时务必酸缓慢入水，通风橱操作（强腐蚀发烟）", Aliases: []string{"36% hcl", "36% 盐酸", "36% 浓盐酸", "36% hydrochloric acid"}},
	{CanonicalName: "98% 浓硫酸 (H2SO4)", Formula: "H2SO4", State: StateConcSoln, MW: 98.08, DensityGPerML: 1.84, PurityPct: 98, EquivalentsPerMol: 2, SafetyNote: "强放热强腐蚀！稀释务必将浓酸沿杯壁缓慢入水（建议冰水浴），严禁水入酸", Aliases: []string{"h2so4", "98% h2so4", "98% 硫酸", "98% 浓硫酸", "浓硫酸", "硫酸", "conc. h2so4", "conc h2so4", "sulfuric acid", "98% sulfuric acid"}},
	{CanonicalName: "65% 硝酸 (HNO3)", Formula: "HNO3", State: StateConcSoln, MW: 63.01, DensityGPerML: 1.391, PurityPct: 65, EquivalentsPerMol: 1, SafetyNote: "强氧化强腐蚀！酸缓慢入水，远离有机物，通风橱操作", Aliases: []string{"65% hno3", "65% 硝酸", "65% 浓硝酸", "65% nitric acid", "hno3", "硝酸", "浓硝酸", "nitric acid", "conc. hno3", "conc hno3"}},
	{CanonicalName: "70% 浓硝酸 (HNO3)", Formula: "HNO3", State: StateConcSoln, MW: 63.01, DensityGPerML: 1.413, PurityPct: 70, EquivalentsPerMol: 1, SafetyNote: "强氧化强腐蚀！酸缓慢入水，远离有机物，通风橱操作", Aliases: []string{"70% hno3", "70% 硝酸", "70% 浓硝酸", "70% nitric acid"}},
	{CanonicalName: "85% 磷酸 (H3PO4)", Formula: "H3PO4", State: StateConcSoln, MW: 98.00, DensityGPerML: 1.685, PurityPct: 85, EquivalentsPerMol: 3, SafetyNote: "强腐蚀高粘度，稀释时酸缓慢入水", Aliases: []string{"h3po4", "85% h3po4", "85% 磷酸", "浓磷酸", "磷酸", "phosphoric acid", "85% phosphoric acid"}},
	{CanonicalName: "28% 氨水 (NH4OH)", Formula: "NH3", State: StateConcSoln, MW: 17.03, DensityGPerML: 0.90, PurityPct: 28, SafetyNote: "强刺激强腐蚀，通风橱操作（按 NH3 w/w% 计）", Aliases: []string{"28% 氨水", "28% nh4oh", "28% nh3", "氨水", "浓氨水", "nh4oh", "ammonia solution", "ammonia water", "ammonium hydroxide", "28% ammonia"}},
	{CanonicalName: "25% 氨水 (NH4OH)", Formula: "NH3", State: StateConcSoln, MW: 17.03, DensityGPerML: 0.91, PurityPct: 25, SafetyNote: "强刺激强腐蚀，通风橱操作（按 NH3 w/w% 计）", Aliases: []string{"25% 氨水", "25% nh4oh", "25% nh3", "25% ammonia"}},
	{CanonicalName: "30% 过氧化氢 (H2O2)", Formula: "H2O2", State: StateConcSoln, MW: 34.01, DensityGPerML: 1.11, PurityPct: 30, SafetyNote: "强氧化腐蚀，避光低温保存，勿与有机物混合", Aliases: []string{"h2o2", "30% h2o2", "30% 过氧化氢", "30% 双氧水", "双氧水", "过氧化氢", "hydrogen peroxide", "30% hydrogen peroxide"}},
	{CanonicalName: "37% 福尔马林 (甲醛溶液)", Formula: "CH2O", State: StateConcSoln, MW: 30.03, DensityGPerML: 1.09, PurityPct: 37, SafetyNote: "有毒致癌，通风橱操作（注：10% 福尔马林 ≈ 3.7% w/v 甲醛）", Aliases: []string{"formalin", "37% formalin", "37% 福尔马林", "福尔马林", "37% 甲醛", "formaldehyde", "37% formaldehyde", "甲醛溶液"}},
	{CanonicalName: "70% 高氯酸 (HClO4)", Formula: "HClO4", State: StateConcSoln, MW: 100.46, DensityGPerML: 1.67, PurityPct: 70, SafetyNote: "极强氧化易爆！严禁接触有机物，专用通风橱操作", Aliases: []string{"hclo4", "70% hclo4", "70% 高氯酸", "高氯酸", "perchloric acid", "70% perchloric acid"}},
	{CanonicalName: "48% 氢氟酸 (HF)", Formula: "HF", State: StateConcSoln, MW: 20.01, DensityGPerML: 1.15, PurityPct: 48, SafetyNote: "剧毒致命！严禁使用玻璃器皿（用塑料），备葡萄糖酸钙凝胶", Aliases: []string{"hf", "48% hf", "48% 氢氟酸", "氢氟酸", "hydrofluoric acid", "48% hydrofluoric acid"}},
	{CanonicalName: "48% 氢溴酸 (HBr)", Formula: "HBr", State: StateConcSoln, MW: 80.91, DensityGPerML: 1.49, PurityPct: 48, SafetyNote: "强腐蚀发烟，酸缓慢入水，通风橱操作", Aliases: []string{"hbr", "48% hbr", "48% 氢溴酸", "氢溴酸", "hydrobromic acid"}},
	{CanonicalName: "50% 氢氧化钠溶液 (NaOH)", Formula: "NaOH", State: StateConcSoln, MW: 40.00, DensityGPerML: 1.525, PurityPct: 50, EquivalentsPerMol: 1, SafetyNote: "强碱放热腐蚀，护目镜操作", Aliases: []string{"50% naoh", "50% 氢氧化钠", "液碱"}},
	{CanonicalName: "25% 戊二醛", Formula: "C5H8O2", State: StateConcSoln, MW: 100.12, DensityGPerML: 1.06, PurityPct: 25, SafetyNote: "有毒致敏，通风橱操作", Aliases: []string{"25% glutaraldehyde", "25% 戊二醛", "戊二醛", "glutaraldehyde"}},
	{CanonicalName: "50% 戊二醛", Formula: "C5H8O2", State: StateConcSoln, MW: 100.12, DensityGPerML: 1.13, PurityPct: 50, SafetyNote: "有毒致敏，通风橱操作", Aliases: []string{"50% glutaraldehyde", "50% 戊二醛"}},
	{CanonicalName: "88% 甲酸", Formula: "HCOOH", State: StateConcSoln, MW: 46.03, DensityGPerML: 1.20, PurityPct: 88, SafetyNote: "强腐蚀，通风橱操作，酸缓慢入水", Aliases: []string{"88% formic acid", "88% 甲酸"}},
	{CanonicalName: "95% 乙醇", Formula: "C2H5OH", State: StateConcSoln, MW: 46.07, DensityGPerML: 0.808, PurityPct: 92.4, SafetyNote: "易燃（95% v/v ≈ 92.4% w/w）", Aliases: []string{"95% ethanol", "95% 乙醇", "95% etoh", "95% 酒精"}},
	{CanonicalName: "75% 乙醇", Formula: "C2H5OH", State: StateConcSoln, MW: 46.07, DensityGPerML: 0.860, PurityPct: 68.5, SafetyNote: "易燃（75% v/v ≈ 68.5% w/w）", Aliases: []string{"75% ethanol", "75% 乙醇", "75% etoh", "75% 酒精"}},

	// =========================================================================
	// SOLIDS (StateSolid) — explicit distinction between anhydrous & hydrates
	// =========================================================================
	// Tris family
	{CanonicalName: "Tris base", Formula: "C4H11NO3", State: StateSolid, MW: 121.14, SolubilityGL: 545.1, SolubilityNote: "室温水溶解度约 4.5 M (~545 g/L)；高浓度建议温水助溶并注意温度对 pH 的影响", HydrateNote: "Tris 游离碱 (121.14)；与 Tris-HCl (157.60) 不同", Aliases: []string{"tris", "tris base", "tris-base", "三羟甲基氨基甲烷", "tromethamine"}},
	{CanonicalName: "Tris-HCl", Formula: "C4H11NO3·HCl", State: StateSolid, MW: 157.60, SolubilityGL: 630.0, SolubilityNote: "室温水溶解度约 4.0 M (~630 g/L)", HydrateNote: "Tris 盐酸盐 (157.60)；与 Tris base (121.14) 不同", Aliases: []string{"tris-hcl", "tris hcl", "trishcl", "tris hydrochloride", "三羟甲基氨基甲烷盐酸盐"}},

	// EDTA family
	{CanonicalName: "EDTA", Formula: "C10H16N2O8", State: StateSolid, MW: 292.24, SolubilityGL: 0.5, SolubilityNote: "EDTA 游离酸几乎不溶于纯水 (~0.5 g/L)，需加 NaOH 调至 pH 8.0 方可溶解", HydrateNote: "EDTA 游离酸 (292.24)；若用二钠二水物 EDTA·2Na·2H2O 请注明 (372.24)", Aliases: []string{"edta", "edta acid", "edta游离酸", "乙二胺四乙酸"}},
	{CanonicalName: "EDTA·2Na (无水)", Formula: "C10H14N2Na2O8", State: StateSolid, MW: 336.21, SolubilityGL: 168.1, SolubilityNote: "室温水溶解度上限约 0.5 M，且需边搅拌边加 NaOH 调 pH 8.0 助溶", HydrateNote: "无水二钠盐 (336.21)；实验室最常用为二水物 EDTA·2Na·2H2O (372.24)", Aliases: []string{"edta·2na", "edta-2na", "edta 2na", "na2edta", "edta disodium anhydrous", "无水edta二钠"}},
	{CanonicalName: "EDTA·2Na·2H2O", Formula: "C10H14N2Na2O8·2H2O", State: StateSolid, MW: 372.24, SolubilityGL: 186.1, SolubilityNote: "室温水溶解度上限约 0.5 M，且需加 NaOH 调 pH 8.0 助溶", HydrateNote: "二钠二水合物 (372.24)；与无水二钠 (336.21) 及游离酸 (292.24) 不同", Aliases: []string{"edta·2na·2h2o", "edta-2na-2h2o", "edta 2na 2h2o", "na2edta·2h2o", "na2edta-2h2o", "edta disodium dihydrate", "edta二钠二水", "二水合edta二钠"}},

	// CaCl2 family
	{CanonicalName: "CaCl2 (无水)", Formula: "CaCl2", State: StateSolid, MW: 110.98, SolubilityGL: 745.0, SolubilityNote: "室温水溶解度约 6.7 M (~745 g/L)；溶解强烈放热", HydrateNote: "按无水 CaCl2 (110.98) 计；若用 CaCl2·2H2O (147.01) 请注明", Aliases: []string{"cacl2", "无水氯化钙", "氯化钙", "calcium chloride", "cacl2 anhydrous"}},
	{CanonicalName: "CaCl2·2H2O", Formula: "CaCl2·2H2O", State: StateSolid, MW: 147.01, SolubilityGL: 987.0, SolubilityNote: "室温水溶解度约 6.7 M (~987 g/L)", HydrateNote: "二水合物 (147.01)；与无水 CaCl2 (110.98) 不同", Aliases: []string{"cacl2·2h2o", "cacl2-2h2o", "cacl2 2h2o", "calcium chloride dihydrate", "二水合氯化钙", "氯化钙二水", "二水氯化钙"}},
	{CanonicalName: "CaCl2·6H2O", Formula: "CaCl2·6H2O", State: StateSolid, MW: 219.08, HydrateNote: "六水合物 (219.08)；与无水 CaCl2 (110.98) 不同", Aliases: []string{"cacl2·6h2o", "cacl2-6h2o", "cacl2 6h2o", "calcium chloride hexahydrate", "六水合氯化钙", "六水氯化钙"}},

	// MgCl2 & MgSO4 family
	{CanonicalName: "MgCl2 (无水)", Formula: "MgCl2", State: StateSolid, MW: 95.21, SolubilityGL: 543.0, SolubilityNote: "室温水溶解度约 5.7 M (~543 g/L)", HydrateNote: "按无水 MgCl2 (95.21) 计；实验室最常用为 MgCl2·6H2O (203.30)", Aliases: []string{"mgcl2", "无水氯化镁", "氯化镁", "magnesium chloride", "mgcl2 anhydrous"}},
	{CanonicalName: "MgCl2·6H2O", Formula: "MgCl2·6H2O", State: StateSolid, MW: 203.30, SolubilityGL: 1160.0, SolubilityNote: "室温水溶解度约 5.7 M (~1160 g/L)", HydrateNote: "六水合物 (203.30)；与无水 MgCl2 (95.21) 不同", Aliases: []string{"mgcl2·6h2o", "mgcl2-6h2o", "mgcl2 6h2o", "magnesium chloride hexahydrate", "六水合氯化镁", "六水氯化镁"}},
	{CanonicalName: "MgSO4 (无水)", Formula: "MgSO4", State: StateSolid, MW: 120.37, SolubilityGL: 357.0, SolubilityNote: "室温水溶解度约 2.97 M (~357 g/L)", HydrateNote: "按无水 MgSO4 (120.37) 计；若用 MgSO4·7H2O (246.47) 请注明", Aliases: []string{"mgso4", "无水硫酸镁", "硫酸镁", "magnesium sulfate", "mgso4 anhydrous"}},
	{CanonicalName: "MgSO4·7H2O", Formula: "MgSO4·7H2O", State: StateSolid, MW: 246.47, SolubilityGL: 710.0, SolubilityNote: "室温水溶解度约 2.88 M (~710 g/L)", HydrateNote: "七水合物 (246.47)；与无水 MgSO4 (120.37) 不同", Aliases: []string{"mgso4·7h2o", "mgso4-7h2o", "mgso4 7h2o", "magnesium sulfate heptahydrate", "七水合硫酸镁", "七水硫酸镁", "泻盐"}},

	// Sodium phosphates
	{CanonicalName: "Na2HPO4 (无水)", Formula: "Na2HPO4", State: StateSolid, MW: 141.96, SolubilityGL: 118.0, SolubilityNote: "室温水溶解度约 0.83 M (~118 g/L)，低温易结晶析出", HydrateNote: "按无水 Na2HPO4 (141.96) 计；常见水合物有 2H2O/7H2O/12H2O", Aliases: []string{"na2hpo4", "无水磷酸氢二钠", "磷酸氢二钠", "disodium phosphate", "na2hpo4 anhydrous"}},
	{CanonicalName: "Na2HPO4·2H2O", Formula: "Na2HPO4·2H2O", State: StateSolid, MW: 177.99, HydrateNote: "二水合物 (177.99)；与无水 (141.96) 及 12H2O (358.14) 不同", Aliases: []string{"na2hpo4·2h2o", "na2hpo4-2h2o", "na2hpo4 2h2o", "二水磷酸氢二钠", "二水合磷酸氢二钠"}},
	{CanonicalName: "Na2HPO4·7H2O", Formula: "Na2HPO4·7H2O", State: StateSolid, MW: 268.07, HydrateNote: "七水合物 (268.07)；与无水 (141.96) 及 12H2O (358.14) 不同", Aliases: []string{"na2hpo4·7h2o", "na2hpo4-7h2o", "na2hpo4 7h2o", "七水磷酸氢二钠", "七水合磷酸氢二钠"}},
	{CanonicalName: "Na2HPO4·12H2O", Formula: "Na2HPO4·12H2O", State: StateSolid, MW: 358.14, SolubilityGL: 298.0, SolubilityNote: "室温水溶解度约 0.83 M (~298 g/L)", HydrateNote: "十二水合物 (358.14)；与无水 Na2HPO4 (141.96) 相差 2.5 倍", Aliases: []string{"na2hpo4·12h2o", "na2hpo4-12h2o", "na2hpo4 12h2o", "十二水磷酸氢二钠", "十二水合磷酸氢二钠"}},
	{CanonicalName: "NaH2PO4 (无水)", Formula: "NaH2PO4", State: StateSolid, MW: 119.98, SolubilityGL: 850.0, SolubilityNote: "室温水溶解度约 7.1 M (~850 g/L)", HydrateNote: "按无水 NaH2PO4 (119.98) 计；常见水合物有 H2O (137.99) 与 2H2O (156.01)", Aliases: []string{"nah2po4", "无水磷酸二氢钠", "磷酸二氢钠", "monosodium phosphate", "nah2po4 anhydrous"}},
	{CanonicalName: "NaH2PO4·H2O", Formula: "NaH2PO4·H2O", State: StateSolid, MW: 137.99, HydrateNote: "一水合物 (137.99)", Aliases: []string{"nah2po4·h2o", "nah2po4-h2o", "nah2po4 h2o", "nah2po4·1h2o", "一水磷酸二氢钠", "一水合磷酸二氢钠"}},
	{CanonicalName: "NaH2PO4·2H2O", Formula: "NaH2PO4·2H2O", State: StateSolid, MW: 156.01, HydrateNote: "二水合物 (156.01)", Aliases: []string{"nah2po4·2h2o", "nah2po4-2h2o", "nah2po4 2h2o", "二水磷酸二氢钠", "二水合磷酸二氢钠"}},

	// Potassium phosphates
	{CanonicalName: "KH2PO4", Formula: "KH2PO4", State: StateSolid, MW: 136.09, SolubilityGL: 220.0, SolubilityNote: "室温水溶解度约 1.62 M (~220 g/L)", Aliases: []string{"kh2po4", "磷酸二氢钾", "monopotassium phosphate"}},
	{CanonicalName: "K2HPO4 (无水)", Formula: "K2HPO4", State: StateSolid, MW: 174.18, HydrateNote: "按无水 K2HPO4 (174.18) 计；若用三水物请注明 (228.22)", Aliases: []string{"k2hpo4", "无水磷酸氢二钾", "磷酸氢二钾", "dipotassium phosphate"}},
	{CanonicalName: "K2HPO4·3H2O", Formula: "K2HPO4·3H2O", State: StateSolid, MW: 228.22, HydrateNote: "三水合物 (228.22)", Aliases: []string{"k2hpo4·3h2o", "k2hpo4-3h2o", "k2hpo4 3h2o", "三水磷酸氢二钾", "三水合磷酸氢二钾"}},

	// Acetates & Citrates
	{CanonicalName: "NaOAc (无水)", Formula: "CH3COONa", State: StateSolid, MW: 82.03, SolubilityGL: 465.0, SolubilityNote: "室温水溶解度约 5.67 M (~465 g/L)", HydrateNote: "按无水乙酸钠 (82.03) 计；若用三水物 NaOAc·3H2O (136.08) 请注明", Aliases: []string{"naoac", "ch3coona", "sodium acetate", "无水乙酸钠", "无水醋酸钠", "乙酸钠", "醋酸钠"}},
	{CanonicalName: "NaOAc·3H2O", Formula: "CH3COONa·3H2O", State: StateSolid, MW: 136.08, SolubilityGL: 770.0, SolubilityNote: "室温水溶解度约 5.66 M (~770 g/L)", HydrateNote: "三水合物 (136.08)", Aliases: []string{"naoac·3h2o", "naoac-3h2o", "naoac 3h2o", "sodium acetate trihydrate", "三水乙酸钠", "三水合乙酸钠", "三水醋酸钠"}},
	{CanonicalName: "柠檬酸 (无水)", Formula: "C6H8O7", State: StateSolid, MW: 192.12, SolubilityGL: 590.0, SolubilityNote: "室温水溶解度约 3.07 M (~590 g/L)", HydrateNote: "按无水柠檬酸 (192.12) 计；若用一水物请注明 (210.14)", Aliases: []string{"citric acid", "无水柠檬酸", "柠檬酸", "枸橼酸"}},
	{CanonicalName: "柠檬酸一水合物", Formula: "C6H8O7·H2O", State: StateSolid, MW: 210.14, HydrateNote: "一水合物 (210.14)", Aliases: []string{"citric acid monohydrate", "citric acid·h2o", "一水柠檬酸", "柠檬酸一水合物", "一水合柠檬酸"}},
	{CanonicalName: "柠檬酸三钠·2H2O", Formula: "Na3C6H5O7·2H2O", State: StateSolid, MW: 294.10, HydrateNote: "二水合物 (294.10)；无水物为 258.07", Aliases: []string{"sodium citrate", "trisodium citrate", "sodium citrate dihydrate", "柠檬酸钠", "柠檬酸三钠", "二水柠檬酸钠", "柠檬酸三钠二水合物"}},
	{CanonicalName: "柠檬酸三钠 (无水)", Formula: "Na3C6H5O7", State: StateSolid, MW: 258.07, HydrateNote: "按无水物 (258.07) 计；常见为二水物 (294.10)", Aliases: []string{"sodium citrate anhydrous", "无水柠檬酸钠", "无水柠檬酸三钠"}},

	// Transition metal & sulfate hydrates
	{CanonicalName: "CuSO4 (无水)", Formula: "CuSO4", State: StateSolid, MW: 159.61, SolubilityGL: 220.0, SolubilityNote: "室温水溶解度约 1.38 M (~220 g/L)", HydrateNote: "按无水 CuSO4 (159.61) 计；常见蓝色晶体为五水物 (249.68)", Aliases: []string{"cuso4", "无水硫酸铜", "硫酸铜", "copper sulfate"}},
	{CanonicalName: "CuSO4·5H2O", Formula: "CuSO4·5H2O", State: StateSolid, MW: 249.68, SolubilityGL: 320.0, SolubilityNote: "室温水溶解度约 1.28 M (~320 g/L)", HydrateNote: "五水合物 (249.68)", Aliases: []string{"cuso4·5h2o", "cuso4-5h2o", "cuso4 5h2o", "copper sulfate pentahydrate", "五水硫酸铜", "五水合硫酸铜", "胆矾"}},
	{CanonicalName: "FeSO4·7H2O", Formula: "FeSO4·7H2O", State: StateSolid, MW: 278.01, HydrateNote: "七水合物 (278.01)", Aliases: []string{"feso4·7h2o", "feso4-7h2o", "feso4 7h2o", "七水硫酸亚铁", "绿矾", "feso4"}},
	{CanonicalName: "FeCl3 (无水)", Formula: "FeCl3", State: StateSolid, MW: 162.20, HydrateNote: "按无水 FeCl3 (162.20) 计；常见黄色晶体为六水物 (270.30)", Aliases: []string{"fecl3", "无水三氯化铁", "三氯化铁", "ferric chloride"}},
	{CanonicalName: "FeCl3·6H2O", Formula: "FeCl3·6H2O", State: StateSolid, MW: 270.30, HydrateNote: "六水合物 (270.30)", Aliases: []string{"fecl3·6h2o", "fecl3-6h2o", "fecl3 6h2o", "六水三氯化铁", "六水合三氯化铁"}},
	{CanonicalName: "ZnCl2", Formula: "ZnCl2", State: StateSolid, MW: 136.29, Aliases: []string{"zncl2", "氯化锌"}},
	{CanonicalName: "MnCl2·4H2O", Formula: "MnCl2·4H2O", State: StateSolid, MW: 197.91, HydrateNote: "四水合物 (197.91)", Aliases: []string{"mncl2·4h2o", "mncl2-4h2o", "mncl2 4h2o", "四水氯化锰"}},
	{CanonicalName: "CoCl2·6H2O", Formula: "CoCl2·6H2O", State: StateSolid, MW: 237.93, HydrateNote: "六水合物 (237.93)", Aliases: []string{"cocl2·6h2o", "cocl2-6h2o", "cocl2 6h2o", "六水氯化钴"}},
	{CanonicalName: "NiCl2·6H2O", Formula: "NiCl2·6H2O", State: StateSolid, MW: 237.69, HydrateNote: "六水合物 (237.69)", Aliases: []string{"nicl2·6h2o", "nicl2-6h2o", "nicl2 6h2o", "六水氯化镍"}},

	// Common inorganic salts
	{CanonicalName: "NaCl", Formula: "NaCl", State: StateSolid, MW: 58.44, SolubilityGL: 359.4, SolubilityNote: "室温水溶解度约 6.15 M (~359 g/L)", Aliases: []string{"nacl", "氯化钠", "sodium chloride", "食盐"}},
	{CanonicalName: "KCl", Formula: "KCl", State: StateSolid, MW: 74.55, SolubilityGL: 344.0, SolubilityNote: "室温水溶解度约 4.61 M (~344 g/L)", Aliases: []string{"kcl", "氯化钾", "potassium chloride"}},
	{CanonicalName: "LiCl", Formula: "LiCl", State: StateSolid, MW: 42.39, Aliases: []string{"licl", "氯化锂", "lithium chloride"}},
	{CanonicalName: "CsCl", Formula: "CsCl", State: StateSolid, MW: 168.36, Aliases: []string{"cscl", "氯化铯", "cesium chloride"}},
	{CanonicalName: "NH4Cl", Formula: "NH4Cl", State: StateSolid, MW: 53.49, SolubilityGL: 372.0, SolubilityNote: "室温水溶解度约 6.95 M (~372 g/L)", Aliases: []string{"nh4cl", "氯化铵", "ammonium chloride"}},
	{CanonicalName: "(NH4)2SO4", Formula: "(NH4)2SO4", State: StateSolid, MW: 132.14, SolubilityGL: 541.8, SolubilityNote: "25 °C 饱和溶液约 4.1 M（溶解伴随明显体积膨胀）", Aliases: []string{"(nh4)2so4", "ammonium sulfate", "硫酸铵"}},
	{CanonicalName: "NH4OAc", Formula: "CH3COONH4", State: StateSolid, MW: 77.08, Aliases: []string{"nh4oac", "ammonium acetate", "乙酸铵", "醋酸铵"}},
	{CanonicalName: "NaHCO3", Formula: "NaHCO3", State: StateSolid, MW: 84.01, EquivalentsPerMol: 1, SolubilityGL: 96.0, SolubilityNote: "室温水溶解度约 1.14 M (~96 g/L)，加热易分解", Aliases: []string{"nahco3", "碳酸氢钠", "sodium bicarbonate", "小苏打"}},
	{CanonicalName: "Na2CO3 (无水)", Formula: "Na2CO3", State: StateSolid, MW: 105.99, EquivalentsPerMol: 2, SolubilityGL: 215.0, SolubilityNote: "室温水溶解度约 2.03 M (~215 g/L)", HydrateNote: "按无水 Na2CO3 (105.99) 计；十水物为 286.14", Aliases: []string{"na2co3", "碳酸钠", "无水碳酸钠", "sodium carbonate"}},
	{CanonicalName: "Na2CO3·10H2O", Formula: "Na2CO3·10H2O", State: StateSolid, MW: 286.14, EquivalentsPerMol: 2, SolubilityGL: 580.0, SolubilityNote: "室温水溶解度约 2.03 M (~580 g/L)", HydrateNote: "十水合物 (286.14)", Aliases: []string{"na2co3·10h2o", "na2co3-10h2o", "na2co3 10h2o", "十水碳酸钠"}},
	{CanonicalName: "K2CO3", Formula: "K2CO3", State: StateSolid, MW: 138.21, Aliases: []string{"k2co3", "碳酸钾", "potassium carbonate"}},
	{CanonicalName: "KHCO3", Formula: "KHCO3", State: StateSolid, MW: 100.12, Aliases: []string{"khco3", "碳酸氢钾"}},
	{CanonicalName: "Na2SO4", Formula: "Na2SO4", State: StateSolid, MW: 142.04, SolubilityGL: 281.0, SolubilityNote: "室温水溶解度约 1.98 M (~281 g/L)", Aliases: []string{"na2so4", "硫酸钠", "无水硫酸钠", "sodium sulfate"}},
	{CanonicalName: "Na2SO3", Formula: "Na2SO3", State: StateSolid, MW: 126.04, Aliases: []string{"na2so3", "亚硫酸钠"}},
	{CanonicalName: "Na2S2O3 (无水)", Formula: "Na2S2O3", State: StateSolid, MW: 158.11, HydrateNote: "按无水 (158.11) 计；五水物为 248.18", Aliases: []string{"na2s2o3", "硫代硫酸钠", "无水硫代硫酸钠"}},
	{CanonicalName: "Na2S2O3·5H2O", Formula: "Na2S2O3·5H2O", State: StateSolid, MW: 248.18, HydrateNote: "五水合物 (248.18)", Aliases: []string{"na2s2o3·5h2o", "na2s2o3-5h2o", "na2s2o3 5h2o", "五水硫代硫酸钠", "大苏打"}},
	{CanonicalName: "KBr", Formula: "KBr", State: StateSolid, MW: 119.00, Aliases: []string{"kbr", "溴化钾"}},
	{CanonicalName: "KI", Formula: "KI", State: StateSolid, MW: 166.00, Aliases: []string{"ki", "碘化钾"}},
	{CanonicalName: "NaI", Formula: "NaI", State: StateSolid, MW: 149.89, Aliases: []string{"nai", "碘化钠"}},
	{CanonicalName: "NaF", Formula: "NaF", State: StateSolid, MW: 41.99, SafetyNote: "剧毒", Aliases: []string{"naf", "氟化钠"}},
	{CanonicalName: "NaNO3", Formula: "NaNO3", State: StateSolid, MW: 84.99, Aliases: []string{"nano3", "硝酸钠"}},
	{CanonicalName: "KNO3", Formula: "KNO3", State: StateSolid, MW: 101.10, Aliases: []string{"kno3", "硝酸钾"}},
	{CanonicalName: "AgNO3", Formula: "AgNO3", State: StateSolid, MW: 169.87, SafetyNote: "强氧化避光腐蚀，染黑皮肤", Aliases: []string{"agno3", "硝酸银", "silver nitrate"}},
	{CanonicalName: "NaOH", Formula: "NaOH", State: StateSolid, MW: 40.00, EquivalentsPerMol: 1, SolubilityGL: 1090.0, SolubilityNote: "室温水溶解度约 27.2 M (~1090 g/L)；剧烈放热注意散热", SafetyNote: "强碱溶解剧烈放热，佩戴护目镜", Aliases: []string{"naoh", "氢氧化钠", "sodium hydroxide", "烧碱"}},
	{CanonicalName: "KOH", Formula: "KOH", State: StateSolid, MW: 56.11, EquivalentsPerMol: 1, SolubilityGL: 1120.0, SolubilityNote: "室温水溶解度约 20 M (~1120 g/L)；剧烈放热注意散热", SafetyNote: "强碱溶解剧烈放热，佩戴护目镜", Aliases: []string{"koh", "氢氧化钾", "potassium hydroxide"}},
	{CanonicalName: "Ca(OH)2", Formula: "Ca(OH)2", State: StateSolid, MW: 74.09, EquivalentsPerMol: 2, SolubilityGL: 1.73, SolubilityNote: "室温水微溶（饱和石灰水约 1.73 g/L ≈ 0.023 M），过高浓度将呈悬浊液", SafetyNote: "强碱腐蚀，佩戴护目镜操作", Aliases: []string{"ca(oh)2", "calcium hydroxide", "氢氧化钙", "熟石灰"}},
	{CanonicalName: "LiOH (无水)", Formula: "LiOH", State: StateSolid, MW: 23.95, HydrateNote: "按无水 LiOH (23.95) 计；一水物为 41.96", Aliases: []string{"lioh", "氢氧化锂"}},
	{CanonicalName: "LiOH·H2O", Formula: "LiOH·H2O", State: StateSolid, MW: 41.96, HydrateNote: "一水合物 (41.96)", Aliases: []string{"lioh·h2o", "lioh-h2o", "lioh h2o", "一水氢氧化锂"}},
	{CanonicalName: "H3BO3", Formula: "H3BO3", State: StateSolid, MW: 61.83, SolubilityGL: 57.0, SolubilityNote: "室温水溶解度较低，约 0.92 M (~57 g/L)，高浓度需温水助溶", Aliases: []string{"h3bo3", "boric acid", "硼酸"}},
	{CanonicalName: "NaN3", Formula: "NaN3", State: StateSolid, MW: 65.01, SafetyNote: "剧毒！遇酸或重金属释毒/易爆", Aliases: []string{"nan3", "叠氮化钠", "sodium azide"}},
	{CanonicalName: "K3Fe(CN)6", Formula: "K3Fe(CN)6", State: StateSolid, MW: 329.24, SafetyNote: "避光，勿与强酸混合", Aliases: []string{"k3fe(cn)6", "铁氰化钾", "赤血盐"}},
	{CanonicalName: "K4Fe(CN)6·3H2O", Formula: "K4Fe(CN)6·3H2O", State: StateSolid, MW: 422.39, HydrateNote: "三水合物 (422.39)", Aliases: []string{"k4fe(cn)6·3h2o", "k4fe(cn)6", "亚铁氰化钾", "黄血盐"}},

	// Good's buffers & organic buffers
	{CanonicalName: "HEPES", Formula: "C8H18N2O4S", State: StateSolid, MW: 238.30, SolubilityGL: 700.0, SolubilityNote: "室温水溶解度约 2.9 M (~700 g/L)；常规母液建议 ≤ 1 M", Aliases: []string{"hepes"}},
	{CanonicalName: "HEPES-Na", Formula: "C8H17N2NaO4S", State: StateSolid, MW: 260.29, Aliases: []string{"hepes-na", "hepes sodium"}},
	{CanonicalName: "MOPS", Formula: "C7H15NO4S", State: StateSolid, MW: 209.26, Aliases: []string{"mops"}},
	{CanonicalName: "MES (无水)", Formula: "C6H13NO4S", State: StateSolid, MW: 195.24, HydrateNote: "按无水 MES (195.24) 计；一水物为 213.25", Aliases: []string{"mes", "mes anhydrous"}},
	{CanonicalName: "MES·H2O", Formula: "C6H13NO4S·H2O", State: StateSolid, MW: 213.25, HydrateNote: "一水合物 (213.25)", Aliases: []string{"mes·h2o", "mes-h2o", "mes h2o", "mes monohydrate"}},
	{CanonicalName: "PIPES", Formula: "C8H18N2O6S2", State: StateSolid, MW: 302.37, Aliases: []string{"pipes"}},
	{CanonicalName: "Bis-Tris", Formula: "C8H19NO5", State: StateSolid, MW: 209.24, Aliases: []string{"bis-tris", "bistris"}},
	{CanonicalName: "Tricine", Formula: "C6H13NO5", State: StateSolid, MW: 179.17, Aliases: []string{"tricine"}},
	{CanonicalName: "Bicine", Formula: "C6H13NO4", State: StateSolid, MW: 163.17, Aliases: []string{"bicine"}},
	{CanonicalName: "CHES", Formula: "C8H17NO3S", State: StateSolid, MW: 207.29, Aliases: []string{"ches"}},
	{CanonicalName: "CAPS", Formula: "C9H19NO3S", State: StateSolid, MW: 221.32, Aliases: []string{"caps"}},
	{CanonicalName: "Glycine", Formula: "C2H5NO2", State: StateSolid, MW: 75.07, SolubilityGL: 250.0, SolubilityNote: "室温水溶解度约 3.33 M (~250 g/L)", Aliases: []string{"glycine", "gly", "甘氨酸"}},
	{CanonicalName: "Imidazole", Formula: "C3H4N2", State: StateSolid, MW: 68.08, Aliases: []string{"imidazole", "咪唑"}},
	{CanonicalName: "Betaine", Formula: "C5H11NO2", State: StateSolid, MW: 117.15, Aliases: []string{"betaine", "甜菜碱"}},
	{CanonicalName: "EGTA", Formula: "C14H24N2O10", State: StateSolid, MW: 380.35, SolubilityGL: 0.1, SolubilityNote: "EGTA 几乎不溶于纯水，需加 NaOH 调至 pH 8.0 助溶至 0.5 M", Aliases: []string{"egta"}},

	// Sugars & organic acids
	{CanonicalName: "Glucose", Formula: "C6H12O6", State: StateSolid, MW: 180.16, SolubilityGL: 900.8, SolubilityNote: "室温水溶解度约 5.0 M (~901 g/L)", Aliases: []string{"glucose", "d-glucose", "葡萄糖"}},
	{CanonicalName: "Sucrose", Formula: "C12H22O11", State: StateSolid, MW: 342.30, SolubilityGL: 2000.0, SolubilityNote: "室温溶解度约 2.0 g/mL（高浓度极粘稠且体积明显膨胀，需温热慢溶）", Aliases: []string{"sucrose", "蔗糖"}},
	{CanonicalName: "Trehalose (无水)", Formula: "C12H22O11", State: StateSolid, MW: 342.30, HydrateNote: "按无水海藻糖 (342.30) 计；二水物为 378.33", Aliases: []string{"trehalose", "海藻糖", "无水海藻糖"}},
	{CanonicalName: "Trehalose·2H2O", Formula: "C12H22O11·2H2O", State: StateSolid, MW: 378.33, HydrateNote: "二水合物 (378.33)", Aliases: []string{"trehalose·2h2o", "trehalose dihydrate", "二水海藻糖"}},
	{CanonicalName: "Mannitol", Formula: "C6H14O6", State: StateSolid, MW: 182.17, SolubilityGL: 182.0, SolubilityNote: "室温水溶解度约 1.0 M (~182 g/L)", Aliases: []string{"mannitol", "甘露醇"}},
	{CanonicalName: "Sorbitol", Formula: "C6H14O6", State: StateSolid, MW: 182.17, Aliases: []string{"sorbitol", "山梨醇"}},
	{CanonicalName: "Ascorbic acid", Formula: "C6H8O6", State: StateSolid, MW: 176.12, SafetyNote: "易氧化，现配现用避光", Aliases: []string{"ascorbic acid", "vitamin c", "vc", "抗坏血酸", "维生素c"}},
	{CanonicalName: "Oxalic acid·2H2O", Formula: "H2C2O4·2H2O", State: StateSolid, MW: 126.07, HydrateNote: "二水合物 (126.07)；无水草酸为 90.03", Aliases: []string{"oxalic acid·2h2o", "草酸二水", "二水草酸", "草酸"}},

	// Denaturants, detergents, reductants, gel reagents
	{CanonicalName: "SDS", Formula: "NaC12H25SO4", State: StateSolid, MW: 288.38, SolubilityGL: 100.0, SolubilityNote: "SDS >10% w/v 低温易析出，建议温水浴溶解并避免剧烈搅拌起泡", SafetyNote: "粉尘刺激呼吸道，建议通风橱或戴口罩称量", Aliases: []string{"sds", "sodium dodecyl sulfate", "十二烷基硫酸钠"}},
	{CanonicalName: "Urea", Formula: "CH4N2O", State: StateSolid, MW: 60.06, SolubilityGL: 600.6, SolubilityNote: "室温水溶解度上限约 10 M (~600 g/L)；高浓度吸热且体积膨胀明显", SafetyNote: "高浓度溶解吸热且体积膨胀明显，注意定容", Aliases: []string{"urea", "尿素"}},
	{CanonicalName: "Guanidine-HCl", Formula: "CH5N3·HCl", State: StateSolid, MW: 95.53, SolubilityGL: 764.0, SolubilityNote: "室温水溶解度约 8.0 M (~764 g/L)；溶解强吸热且体积膨胀明显", Aliases: []string{"guhcl", "guanidine-hcl", "guanidine hcl", "guanidine hydrochloride", "盐酸胍"}},
	{CanonicalName: "Guanidine thiocyanate", Formula: "CH5N3·HSCN", State: StateSolid, MW: 118.16, SafetyNote: "有毒，严禁遇酸或漂白水", Aliases: []string{"gitc", "guanidine thiocyanate", "硫氰酸胍", "异硫氰酸胍"}},
	{CanonicalName: "DTT", Formula: "C4H10O2S2", State: StateSolid, MW: 154.25, SolubilityGL: 1540.0, SolubilityNote: "水溶性高，但易氧化失活，建议现配现用或避光 -20 °C 分装冻存", SafetyNote: "易氧化，现配现用或避光 -20 °C 分装冻存", Aliases: []string{"dtt", "dithiothreitol", "二硫苏糖醇"}},
	{CanonicalName: "TCEP-HCl", Formula: "C9H15O6P·HCl", State: StateSolid, MW: 286.65, Aliases: []string{"tcep", "tcep-hcl", "tcep hcl"}},
	{CanonicalName: "CHAPS", Formula: "C32H58N2O7S", State: StateSolid, MW: 614.88, Aliases: []string{"chaps"}},
	{CanonicalName: "Sodium deoxycholate", Formula: "C24H39NaO4", State: StateSolid, MW: 414.55, Aliases: []string{"sdc", "sodium deoxycholate", "doc", "脱氧胆酸钠"}},
	{CanonicalName: "Iodoacetamide", Formula: "C2H4INO", State: StateSolid, MW: 184.96, SafetyNote: "避光操作，现配现用", Aliases: []string{"iaa", "iodoacetamide", "碘乙酰胺"}},
	{CanonicalName: "NEM", Formula: "C6H7NO2", State: StateSolid, MW: 125.13, SafetyNote: "有毒，通风橱称量", Aliases: []string{"nem", "n-ethylmaleimide", "n-乙基马来酰亚胺"}},
	{CanonicalName: "Acrylamide", Formula: "C3H5NO", State: StateSolid, MW: 71.08, SafetyNote: "强神经毒性疑致癌，通风橱佩戴手套口罩操作", Aliases: []string{"acrylamide", "丙烯酰胺"}},
	{CanonicalName: "Bis-acrylamide", Formula: "C7H10N2O2", State: StateSolid, MW: 154.17, SafetyNote: "神经毒性，通风橱操作", Aliases: []string{"bis-acrylamide", "mba", "甲叉双丙烯酰胺"}},
	{CanonicalName: "APS", Formula: "(NH4)2S2O8", State: StateSolid, MW: 228.20, SafetyNote: "强氧化剂，现配现用", Aliases: []string{"aps", "ammonium persulfate", "过硫酸铵"}},
	{CanonicalName: "PFA", Formula: "(CH2O)n", State: StateSolid, MW: 30.03, SolubilityGL: 40.0, SolubilityNote: "PFA 4% 室温难直接溶解，需 ~60 °C 加热加微量 NaOH 碱助溶后调回 pH 7.4（通风橱）", SafetyNote: "有毒致癌，按单体 CH2O (30.03) 计；PFA 4% 需加热加碱助溶且在通风橱操作", Aliases: []string{"pfa", "paraformaldehyde", "多聚甲醛"}},

	// Molecular biology, inhibitors, antibiotics, stains, BSA
	{CanonicalName: "IPTG", Formula: "C9H18O5S", State: StateSolid, MW: 238.30, Aliases: []string{"iptg"}},
	{CanonicalName: "X-gal", Formula: "C14H15BrClNO6", State: StateSolid, MW: 408.63, SafetyNote: "避光，常用 DMF 或 DMSO 配母液", Aliases: []string{"x-gal", "xgal"}},
	{CanonicalName: "PMSF", Formula: "C7H7FO2S", State: StateSolid, MW: 174.19, SafetyNote: "剧毒遇水失活，用异丙醇/乙醇/DMSO 配母液并避光", Aliases: []string{"pmsf"}},
	{CanonicalName: "BSA", Formula: "Protein", State: StateSolid, MW: 66500, SolubilityGL: 100.0, SolubilityNote: "BSA >10% w/v 粘度较高、溶解慢，建议分批撒于液面静置溶解避免剧烈涡旋起泡", HydrateNote: "牛血清白蛋白 (平均 MW≈66.5 kDa)，推荐按 w/v 配制", Aliases: []string{"bsa", "牛血清白蛋白", "bovine serum albumin"}},
	{CanonicalName: "Ampicillin (游离酸)", Formula: "C16H19N3O4S", State: StateSolid, MW: 349.41, HydrateNote: "游离酸 (349.41)；水溶钠盐 Ampicillin-Na 为 371.39", Aliases: []string{"ampicillin", "amp", "氨苄西林"}},
	{CanonicalName: "Ampicillin-Na", Formula: "C16H18N3NaO4S", State: StateSolid, MW: 371.39, HydrateNote: "钠盐 (371.39)", Aliases: []string{"ampicillin-na", "ampicillin sodium", "氨苄西林钠"}},
	{CanonicalName: "Kanamycin sulfate", Formula: "C18H36N4O11·H2SO4", State: StateSolid, MW: 582.58, HydrateNote: "硫酸盐 (582.58)；游离碱卡那霉素为 484.50", Aliases: []string{"kanamycin", "kan", "kanamycin sulfate", "卡那霉素", "硫酸卡那霉素"}},
	{CanonicalName: "Puromycin·2HCl", Formula: "C22H29N7O5·2HCl", State: StateSolid, MW: 544.43, HydrateNote: "二盐酸盐 (544.43)；游离碱为 471.51", Aliases: []string{"puromycin", "puro", "嘌呤霉素", "puromycin dihydrochloride"}},
	{CanonicalName: "Chloramphenicol", Formula: "C11H12Cl2N2O5", State: StateSolid, MW: 323.13, Aliases: []string{"chloramphenicol", "cm", "氯霉素"}},
	{CanonicalName: "DAPI", Formula: "C16H15N5", State: StateSolid, MW: 277.32, SafetyNote: "避光，疑致突变；二盐酸盐 MW 350.25", Aliases: []string{"dapi"}},
	{CanonicalName: "EtBr", Formula: "C21H20BrN3", State: StateSolid, MW: 394.31, SafetyNote: "强致突变致癌，双层手套操作与专用废液收集", Aliases: []string{"eb", "etbr", "ethidium bromide", "溴化乙锭"}},
	{CanonicalName: "Propidium iodide", Formula: "C27H34I2N4", State: StateSolid, MW: 668.39, SafetyNote: "避光，疑致突变", Aliases: []string{"pi", "propidium iodide", "碘化丙啶"}},
	{CanonicalName: "Hoechst 33342", Formula: "C27H28N6O", State: StateSolid, MW: 561.93, SafetyNote: "避光，二盐酸盐水合物 MW 615.99", Aliases: []string{"hoechst 33342", "hoechst"}},
	{CanonicalName: "L-Glutamine", Formula: "C5H10N2O3", State: StateSolid, MW: 146.14, Aliases: []string{"l-glutamine", "glutamine", "gln", "谷氨酰胺"}},
	{CanonicalName: "L-Cysteine", Formula: "C3H7NO2S", State: StateSolid, MW: 121.16, Aliases: []string{"l-cysteine", "cysteine", "cys", "半胱氨酸"}},
	{CanonicalName: "Bromophenol blue", Formula: "C19H10Br4O5S", State: StateSolid, MW: 669.96, Aliases: []string{"bromophenol blue", "bpb", "溴酚蓝"}},
	{CanonicalName: "Coomassie R-250", Formula: "C45H44N3NaO7S2", State: StateSolid, MW: 825.97, Aliases: []string{"coomassie r-250", "coomassie", "考马斯亮蓝r-250", "考马斯亮蓝"}},
}

// builtinChemIndex maps normalized aliases -> index in builtinChemDB.
var builtinChemIndex map[string]int

func init() {
	builtinChemIndex = make(map[string]int, len(builtinChemDB)*4)
	for i := range builtinChemDB {
		p := &builtinChemDB[i]
		if (p.State == StatePureLiquid || p.State == StateConcSoln) && p.MW > 0 && p.DensityGPerML > 0 {
			purity := p.PurityPct
			if purity <= 0 {
				purity = 100
				p.PurityPct = 100
			}
			// C_neat (mol/L) = rho (g/mL) * 1000 (mL/L) * (purity / 100) / MW (g/mol)
			p.NeatMolarity = 10.0 * p.DensityGPerML * purity / p.MW
		}
		if p.DefaultPct == "" {
			switch p.State {
			case StatePureLiquid, StateConcSoln:
				p.DefaultPct = "v/v"
			case StateSolid:
				p.DefaultPct = "w/v"
			}
		}
		// Register canonical name and aliases.
		addIdx := func(k string) {
			nk := normalizeChemKey(k)
			if nk == "" {
				return
			}
			if _, exists := builtinChemIndex[nk]; !exists {
				builtinChemIndex[nk] = i
			}
		}
		addIdx(p.CanonicalName)
		for _, a := range p.Aliases {
			addIdx(a)
		}
	}
}

func normalizeChemKey(s string) string {
	s = strings.TrimSpace(strings.TrimLeft(s, "@"))
	if s == "" {
		return ""
	}
	s = strings.ToLower(s)
	// Unify hydrate dot separators and dashes/spaces around hydrate counts.
	repl := strings.NewReplacer(
		"•", "·",
		"・", "·",
		"‧", "·",
		"×", "·",
		"（", "(",
		"）", ")",
		"　", " ",
	)
	s = repl.Replace(s)
	// Collapse repeated whitespace.
	s = strings.Join(strings.Fields(s), " ")
	// Strip trailing punctuation.
	s = strings.Trim(s, ",.;:，。；：")
	return s
}

func normalizeChemKeyAlt(s string) string {
	k := normalizeChemKey(s)
	// Convert alternative hydrate separators (".", "*", " ") before N H2O into "·".
	k = reHydrateSep.ReplaceAllString(k, "·${1}h2o")
	return k
}

var (
	reHydrateSep = regexp.MustCompile(`[\s.*·]+(\d*)\s*h2o\b`)

	// Inline parenthesized / free-text property patterns
	reParenBlock = regexp.MustCompile(`[（(]([^（）()]{1,120})[）)]`)
	reHintMW     = regexp.MustCompile(`(?i)(?:\bmw\b|\bmr\b|\bm\.?w\.?\b|分子量|摩尔质量)\s*(?:[:：=＝≈~约为为]*)\s*(\d+(?:\.\d+)?)\s*(?:g/mol|da|g·mol-?1)?`)
	reHintDens   = regexp.MustCompile(`(?i)(?:ρ|rho|\bd\b|密度|比重|density)\s*(?:[:：=＝≈~约为为]*)\s*(\d+(?:\.\d+)?)\s*(?:g/ml|g/cm3|g/cm³|kg/l)?`)
	reHintPurity = regexp.MustCompile(`(?i)(?:纯度|含量|质量分数|浓度|purity|assay)\s*(?:[:：=＝≈~约为为]*)\s*(\d+(?:\.\d+)?)\s*%\s*(?:\(?\s*(w/w|v/v|w/v)\s*\)?)?`)
	reHintEq     = regexp.MustCompile(`(?i)(?:eq/mol|价态|当量数|valence)\s*(?:[:：=＝≈]*)\s*([1-9])|([1-9])\s*价`)
	reHintEqZn   = regexp.MustCompile(`(?i)(?:\bz\b|\bn\b)\s*[:：=＝]\s*([1-9])`)
	reHintPctAny = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*%\s*(?:\(?\s*(w/w|v/v|w/v)\s*\)?)?`)
	reHintStock  = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(KU/mL|kU/mL|mU/mL|mU/μL|mU/uL|mU/µL|U/μL|U/uL|U/µL|U/mL|nmol/μL|nmol/uL|nmol/µL|pmol/μL|pmol/uL|pmol/µL|fmol/μL|fmol/uL|fmol/µL|nmol/mL|pmol/mL|fmol/mL|ng/μL|ng/uL|ng/µL|μg/μL|ug/μL|µg/µL|μg/uL|mg/μL|mg/uL|ng/mL|μg/mL|ug/mL|µg/mL|mg/mL|g/L|mg/L|μg/L|ug/L|pM|nM|μM|uM|µM|mM|M|mol/L|mmol/L|μmol/L|nmol/L|eq/L|X|x|×)(?:\s*(?:储备液|母液|原液|stock|储备|工作液)?)`)
	reHintStockN = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(N)(?:\s*(?:储备液|母液|原液|stock|储备|工作液)?)(?:[\s,;，；)]|$)`)
	reHintStockP = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*%\s*(?:\(?\s*(w/w|v/v|w/v)\s*\)?)?\s*(?:储备液|母液|原液|stock)`)
	reHintLiquid = regexp.MustCompile(`(?i)(纯液|液体|溶液|liquid|neat)`)
	reHintSolid  = regexp.MustCompile(`(?i)(固体|粉末|结晶|粉剂|solid|powder|crystal)`)

	// Leading Chinese/English reagent prefix verbs to strip safely
	reLeadingVerbPrefix  = regexp.MustCompile(`(?i)^(?:请|帮我|需要|欲|准备|配置|配制|制备|配成|配|加入|倒入|注入|滴加|补加|添加|移取|吸取|量取|称取|称量|称|取用|取|稀释|使用|采用|用|将|把|按|以|向|从|prepare|make|dilute|take|add|use|mix|weigh|pipette)\s*`)
	reTrailingVerbSuffix = regexp.MustCompile(`(?i)\s*(?:配制|配成|配至|配为|配到|配|稀释至|稀释成|稀释为|稀释到)\s*$`)
)

// LookupChemProperty returns verified physical constants for a reagent name/alias.
// Exact alias matching is used (after hydrate normalization) so anhydrous vs hydrate forms
// never cross-contaminate (e.g. "CaCl2" never matches "CaCl2·2H2O", "EDTA" never matches "EDTA·2Na·2H2O").
func LookupChemProperty(name string) (ChemProperty, bool) {
	k := normalizeChemKey(name)
	if k == "" {
		return ChemProperty{}, false
	}
	if idx, ok := builtinChemIndex[k]; ok {
		return builtinChemDB[idx], true
	}
	kAlt := normalizeChemKeyAlt(name)
	if kAlt != k {
		if idx, ok := builtinChemIndex[kAlt]; ok {
			return builtinChemDB[idx], true
		}
	}
	// Strip leading concentration prefix like "37% HCl" -> try exact match first (already done),
	// then try matching reagent core ONLY if user did not specify a conflicting hydrate or salt.
	// Note: do NOT strip "37%" away blindly when checking builtin conc solns unless caller handles override.
	return ChemProperty{}, false
}

// LookupChemPropertyCount returns the count of built-in reagents by category for testing/audit.
func LookupChemPropertyCount() (pureLiquids, concSolns, solids int) {
	for _, p := range builtinChemDB {
		switch p.State {
		case StatePureLiquid:
			pureLiquids++
		case StateConcSoln:
			concSolns++
		case StateSolid:
			solids++
		}
	}
	return
}

// ParseInlineChemHints extracts explicit chemical properties (MW, density ρ, purity %,
// stock concentration, physical state) from a reagent descriptor or natural-language phrase.
func ParseInlineChemHints(text string) InlineChemHints {
	var h InlineChemHints
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return h
	}

	// Collect parenthesized metadata blocks while preserving chemical formula groups
	// like Ca(OH)2, (NH4)2SO4, K3Fe(CN)6 that carry no inline property hints.
	parenIdxs := reParenBlock.FindAllStringSubmatchIndex(trimmed, -1)
	var metaChunks []string
	var outerBuf strings.Builder
	cursor := 0
	for _, idx := range parenIdxs {
		fullStart, fullEnd := idx[0], idx[1]
		inner := trimmed[idx[2]:idx[3]]
		// Keep formula parentheses intact if the group looks like a chemical moiety
		// (no metadata keyword/number+unit, attached directly to formula chars or followed by digit).
		if isChemicalFormulaParen(trimmed, fullStart, fullEnd, inner) {
			continue
		}
		outerBuf.WriteString(trimmed[cursor:fullStart])
		outerBuf.WriteByte(' ')
		cursor = fullEnd
		if strings.TrimSpace(inner) != "" {
			metaChunks = append(metaChunks, inner)
			if h.RawParen == "" {
				h.RawParen = trimmed[fullStart:fullEnd]
			}
		}
	}
	outerBuf.WriteString(trimmed[cursor:])
	outer := outerBuf.String()
	scanChunk := func(chunk string, fromParen bool) {
		if !h.HasMW {
			if m := reHintMW.FindStringSubmatch(chunk); len(m) >= 2 {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
					h.HasMW = true
					h.MW = v
				}
			}
		}
		if !h.HasDensity {
			if m := reHintDens.FindStringSubmatch(chunk); len(m) >= 2 {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
					// Sanity check: density must be realistic (0.1 to 25 g/mL)
					if v >= 0.1 && v <= 25 {
						h.HasDensity = true
						h.DensityGPerML = v
					}
				}
			}
		}
		if !h.HasPurity {
			if m := reHintPurity.FindStringSubmatch(chunk); len(m) >= 2 {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 && v <= 100 {
					h.HasPurity = true
					h.PurityPct = v
					if len(m) >= 3 && m[2] != "" {
						h.PurityMode = strings.ToLower(m[2])
					}
				}
			}
		}
		if fromParen && !h.HasPurity {
			if m := reHintPctAny.FindStringSubmatch(chunk); len(m) >= 2 {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 && v <= 100 {
					// Only treat bare % inside parens as purity/stock when not followed by "储备液/母液/stock"
					if !reHintStockP.MatchString(chunk) {
						h.HasPurity = true
						h.PurityPct = v
						if len(m) >= 3 && m[2] != "" {
							h.PurityMode = strings.ToLower(m[2])
						}
					}
				}
			}
		}
		if !h.HasEquivalents {
			if m := reHintEq.FindStringSubmatch(chunk); len(m) >= 3 {
				numStr := m[1]
				if numStr == "" {
					numStr = m[2]
				}
				if v, err := strconv.Atoi(numStr); err == nil && v >= 1 && v <= 9 {
					h.HasEquivalents = true
					h.EquivalentsPerMol = v
				}
			} else if fromParen {
				if m := reHintEqZn.FindStringSubmatch(chunk); len(m) >= 2 {
					if v, err := strconv.Atoi(m[1]); err == nil && v >= 1 && v <= 9 {
						h.HasEquivalents = true
						h.EquivalentsPerMol = v
					}
				}
			}
		}
		if !h.HasStock && fromParen {
			if m := reHintStockP.FindStringSubmatch(chunk); len(m) >= 2 {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
					h.HasStock = true
					h.StockVal = v
					h.StockUnit = "%"
					if len(m) >= 3 && m[2] != "" {
						h.StockPctMode = strings.ToLower(m[2])
					}
				}
			} else if m := reHintStock.FindStringSubmatch(chunk); len(m) >= 3 {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
					// Exclude density units or MW tokens accidentally matched
					h.HasStock = true
					h.StockVal = v
					h.StockUnit = m[2]
				}
			} else if m := reHintStockN.FindStringSubmatch(chunk); len(m) >= 3 {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil && v > 0 {
					h.HasStock = true
					h.StockVal = v
					h.StockUnit = "N"
				}
			}
		}
		if !h.HasState {
			if reHintLiquid.MatchString(chunk) {
				h.HasState = true
				h.State = StatePureLiquid
			} else if reHintSolid.MatchString(chunk) {
				h.HasState = true
				h.State = StateSolid
			}
		}
	}

	for _, mc := range metaChunks {
		scanChunk(mc, true)
	}
	scanChunk(outer, false)

	// If explicit purity % and density were declared together, it is a concentrated solution
	// (unless explicitly marked solid).
	if h.HasDensity && h.HasPurity && (h.PurityMode == "" || h.PurityMode == "w/w") && h.PurityPct < 99.9 && (!h.HasState || h.State == StatePureLiquid) {
		h.HasState = true
		h.State = StateConcSoln
	} else if h.HasDensity && (!h.HasState) {
		// Giving ρ=1.05 g/mL implies liquid!
		h.HasState = true
		h.State = StatePureLiquid
	}

	// Clean reagent reference: strip any inline property tokens that leaked into outer text.
	cleanRef := outer
	cleanRef = reHintMW.ReplaceAllString(cleanRef, " ")
	cleanRef = reHintDens.ReplaceAllString(cleanRef, " ")
	cleanRef = reHintPurity.ReplaceAllString(cleanRef, " ")
	cleanRef = reHintEq.ReplaceAllString(cleanRef, " ")
	cleanRef = reTrailingVerbSuffix.ReplaceAllString(cleanRef, "")
	cleanRef = strings.Join(strings.Fields(cleanRef), " ")
	cleanRef = strings.Trim(cleanRef, " ,.;:，。；：")
	h.CleanedRef = cleanRef
	return h
}

// isChemicalFormulaParen distinguishes formula subscripts like Ca(OH)2, (NH4)2SO4, K3Fe(CN)6
// from metadata annotations like (MW=342.5), (ρ=1.08), (100 mM 储备液), (液体).
func isChemicalFormulaParen(full string, start, end int, inner string) bool {
	s := strings.TrimSpace(inner)
	if s == "" {
		return false
	}
	// If it contains any metadata keyword or property token, it's NOT a formula group.
	if reHintMW.MatchString(s) || reHintDens.MatchString(s) || reHintPurity.MatchString(s) ||
		reHintPctAny.MatchString(s) || reHintEq.MatchString(s) || reHintEqZn.MatchString(s) ||
		reHintStockP.MatchString(s) || reHintStock.MatchString(s) || reHintStockN.MatchString(s) ||
		reHintLiquid.MatchString(s) || reHintSolid.MatchString(s) {
		return false
	}
	// Must have only ASCII letters/digits (e.g. OH, NH4, CN, NO3, SO4, PO4, CO3, OAc)
	// and be attached to an adjacent formula character or stoichiometric digit.
	for _, r := range s {
		if !((r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	attachedBefore := start > 0 && full[start-1] != ' ' && full[start-1] != '\t'
	attachedAfter := end < len(full) && ((full[end] >= '0' && full[end] <= '9') || (full[end] >= 'A' && full[end] <= 'Z'))
	return attachedBefore || attachedAfter
}

// computeNeatMolarity returns C_neat (mol/L) = 10 * ρ(g/mL) * purity(%) / MW(g/mol).
func computeNeatMolarity(mw, densityGPerML, purityPct float64) float64 {
	if mw <= 0 || densityGPerML <= 0 {
		return 0
	}
	if purityPct <= 0 {
		purityPct = 100
	}
	return 10.0 * densityGPerML * purityPct / mw
}

// stripLeadingReagentVerbs strips Chinese/English action verbs from the front of a reagent phrase.
func stripLeadingReagentVerbs(s string) string {
	cur := strings.TrimSpace(s)
	for i := 0; i < 4; i++ {
		next := reLeadingVerbPrefix.ReplaceAllString(cur, "")
		next = strings.TrimSpace(next)
		if next == cur {
			break
		}
		cur = next
	}
	return cur
}

// pantryMatchesName checks whether a PantryStockSnapshot matches the requested reagent reference.
func pantryMatchesName(name string, snap PantryStockSnapshot) bool {
	q := normalizeChemKey(name)
	if q == "" {
		return false
	}
	id := normalizeChemKey(snap.ID)
	sn := normalizeChemKey(snap.Name)
	if q == id || q == sn {
		return true
	}
	if sn != "" && len(q) >= 2 && strings.Contains(sn, q) {
		return true
	}
	return false
}

// extractPantryHints converts PantryStockSnapshot metadata into InlineChemHints.
func extractPantryHints(snap PantryStockSnapshot) InlineChemHints {
	// Wrap Notes in parentheses during scan so un-parenthesized pantry notes like
	// "100 mM 储备液" or "2 mg/mL stock" are parsed as authoritative stock metadata.
	noteWrapped := ""
	if strings.TrimSpace(snap.Notes) != "" {
		noteWrapped = "(" + strings.TrimSpace(snap.Notes) + ")"
	}
	h := ParseInlineChemHints(strings.TrimSpace(snap.Name + " " + noteWrapped))
	if snap.MolecularWeight > 0 && !h.HasMW {
		h.HasMW = true
		h.MW = snap.MolecularWeight
	}
	// Infer physical state from pantry stock quantity unit if not explicitly stated.
	if !h.HasState {
		switch strings.ToLower(strings.TrimSpace(snap.QtyUnit)) {
		case "nl", "μl", "ul", "µl", "ml", "l":
			h.HasState = true
			if h.HasStock {
				h.State = StateStock
			} else {
				h.State = StatePureLiquid
			}
		case "ng", "μg", "ug", "µg", "mg", "g", "kg":
			h.HasState = true
			h.State = StateSolid
		}
	}
	return h
}

// computeSerialDilutionHint returns a practical two-step serial dilution hint when
// direct pipetting volume is below the accurate limit of a standard P2 pipette (< 0.5 μL).
func computeSerialDilutionHint(stockVolUL, totalVolUL float64) string {
	if stockVolUL <= 0 || stockVolUL >= 0.5 || math.IsNaN(stockVolUL) || math.IsInf(stockVolUL, 0) {
		return ""
	}
	// Pick smallest power-of-10 dilution factor so intermediate pipetting volume >= 2 μL
	// (e.g. 0.14 μL -> 1:100 -> 14 μL; 0.4 μL -> 1:10 -> 4 μL; 0.02 μL -> 1:1000 -> 20 μL).
	factor := 10.0
	for factor < 1e6 && stockVolUL*factor < 2.0 {
		factor *= 10
	}
	intermUL := stockVolUL * factor
	// Guard: if the intermediate volume exceeds the total target volume, advise scaling up batch.
	if totalVolUL > 0 && intermUL >= totalVolUL {
		return "直接移取 " + fmtVolFromUL(stockVolUL) + " 误差大，建议先 1:" + fmtNumber(factor) + " 稀释母液或扩大配制总体积"
	}
	return "直接移取 " + fmtVolFromUL(stockVolUL) + " 误差大，建议先 1:" + fmtNumber(factor) + " 稀释再取 " + fmtVolFromUL(intermUL)
}
