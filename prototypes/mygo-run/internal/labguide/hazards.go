package labguide

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// HazardInfo holds calm, ultra-concise chemical hazard metadata for uncataloged reagents.
type HazardInfo struct {
	CanonicalName string
	Tags          []string // e.g. ["易燃", "有毒 · 通风橱"]
	Note          string   // 1 short calm Chinese sentence
}

// FatalOrderAlert describes a high-confidence fatal lab procedure or order violation.
type FatalOrderAlert struct {
	RuleID  string
	LineNum int
	Title   string // e.g. "稀释浓酸顺序危险"
	Detail  string // e.g. "切勿将水倒入浓硫酸/浓盐酸，应将浓酸沿壁缓慢加入水中"
}

// Compact tag & note bitmask table keeps the ~200-chemical dictionary well under 12 KB.
type hazardKind uint16

const (
	hkFlammable hazardKind = 1 << iota
	hkToxic
	hkCorrosive
	hkDark
	hkCarcinogen
	hkCryo
	hkOxidizer
	hkBase
	hkAcid
	hkAcidToxic
	hkWaterReactive
)

func (k hazardKind) tags() []string {
	var out []string
	if k&hkCarcinogen != 0 {
		out = append(out, "致癌/致突变")
	}
	if k&hkToxic != 0 {
		out = append(out, "有毒 · 通风橱")
	}
	if k&hkCorrosive != 0 {
		out = append(out, "强腐蚀")
	}
	if k&hkFlammable != 0 {
		out = append(out, "易燃")
	}
	if k&hkOxidizer != 0 {
		out = append(out, "易爆/强氧化")
	}
	if k&hkCryo != 0 {
		out = append(out, "低温冻伤")
	}
	if k&hkDark != 0 {
		out = append(out, "避光")
	}
	if k&hkWaterReactive != 0 {
		out = append(out, "遇水易燃")
	}
	if k&hkAcidToxic != 0 {
		out = append(out, "遇酸释毒")
	}
	return out
}

func (k hazardKind) note() string {
	switch {
	case k&hkWaterReactive != 0:
		return "远离水与醇类，干燥氮气或油封保存。"
	case k&hkCryo != 0:
		return "佩戴防冻手套与护目镜，保持通风防窒息。"
	case k&hkAcidToxic != 0:
		return "严禁与酸接触，废液单独收集。"
	case k&hkCarcinogen != 0:
		return "建议通风橱与双层手套操作，专桶回收。"
	case k&hkOxidizer != 0 && k&hkAcid != 0:
		return "强氧化强酸，远离有机物并在专用通风橱操作。"
	case k&hkOxidizer != 0:
		return "远离易燃溶剂与还原剂，阴凉避热存放。"
	case k&hkCorrosive != 0 && k&hkToxic != 0:
		return "建议通风橱操作，佩戴防护眼镜与耐酸碱手套。"
	case k&hkCorrosive != 0 && k&hkBase != 0:
		return "强碱腐蚀，溶解剧烈放热，勿与强酸混放。"
	case k&hkCorrosive != 0:
		return "强腐蚀性，稀释时将酸沿壁缓慢加入水中。"
	case k&hkToxic != 0 && k&hkFlammable != 0:
		return "有毒易燃，通风橱操作并远离火源。"
	case k&hkToxic != 0:
		return "建议在通风橱操作，避免吸入与皮肤接触。"
	case k&hkFlammable != 0:
		return "易燃溶剂，远离明火、烘箱与静电火花。"
	case k&hkDark != 0:
		return "光敏试剂，建议避光分装低温保存。"
	default:
		return "按实验室化学品安全规范操作。"
	}
}

type chemEntry struct {
	name    string
	aliases string // pipe-delimited compact aliases
	kind    hazardKind
	note    string // optional override
}

// ~205 common wet-lab chemicals (CN / EN / abbreviations / formulas).
var chemDict = []chemEntry{
	// Organic solvents
	{"甲醇", "meoh|methanol|ch3oh", hkFlammable | hkToxic, "易燃且有神经毒性，通风橱操作。"},
	{"乙醇", "etoh|ethanol|酒精|c2h5oh", hkFlammable, "远离明火、电炉与高温烘箱。"},
	{"异丙醇", "ipa|isopropanol|2-propanol", hkFlammable, ""},
	{"正丙醇", "n-propanol|1-propanol", hkFlammable, ""},
	{"正丁醇", "n-butanol|1-butanol", hkFlammable, ""},
	{"叔丁醇", "t-butanol|tert-butanol", hkFlammable, ""},
	{"乙醚", "diethyl ether|ether|et2o", hkFlammable | hkOxidizer, "极易挥发易燃，久置易生过氧化物。"},
	{"石油醚", "petroleum ether", hkFlammable, ""},
	{"甲基叔丁基醚", "mtbe", hkFlammable, ""},
	{"丙酮", "acetone|ch3coch3", hkFlammable, ""},
	{"丁酮", "mek|2-butanone", hkFlammable, ""},
	{"乙腈", "acn|acetonitrile|ch3cn", hkFlammable | hkToxic, ""},
	{"乙酸乙酯", "etoac|ethyl acetate", hkFlammable, ""},
	{"乙酸丁酯", "butyl acetate", hkFlammable, ""},
	{"四氢呋喃", "thf|tetrahydrofuran", hkFlammable | hkOxidizer, "易燃，勿蒸干以防过氧化物爆炸。"},
	{"二氧六环", "dioxane|1,4-dioxane", hkFlammable | hkCarcinogen, "可疑致癌且易生过氧化物。"},
	{"二氯甲烷", "dcm|ch2cl2|dichloromethane|methylene chloride", hkToxic | hkCarcinogen, ""},
	{"氯仿", "chcl3|chloroform|三氯甲烷", hkToxic | hkCarcinogen, "挥发性毒性溶剂，通风橱内操作并避光。"},
	{"四氯化碳", "ccl4|carbon tetrachloride", hkToxic | hkCarcinogen, ""},
	{"1,2-二氯乙烷", "dce|1,2-dichloroethane", hkFlammable | hkCarcinogen, ""},
	{"苯", "benzene|c6h6", hkFlammable | hkCarcinogen, ""},
	{"甲苯", "toluene", hkFlammable | hkToxic, ""},
	{"二甲苯", "xylene", hkFlammable | hkToxic, ""},
	{"正己烷", "hexane|n-hexane", hkFlammable | hkToxic, "易燃且具神经毒性，通风橱操作。"},
	{"环己烷", "cyclohexane", hkFlammable, ""},
	{"庚烷", "heptane|n-heptane", hkFlammable, ""},
	{"戊烷", "pentane|n-pentane", hkFlammable, ""},
	{"辛烷", "octane", hkFlammable, ""},
	{"二甲基亚砜", "dmso|dimethyl sulfoxide", hkToxic, "可促渗皮肤，佩戴丁腈手套。"},
	{"二甲基甲酰胺", "dmf|n,n-dimethylformamide", hkFlammable | hkToxic, "具生殖毒性，通风橱操作。"},
	{"二甲基乙酰胺", "dmac|dma", hkToxic, ""},
	{"n-甲基吡咯烷酮", "nmp", hkToxic, ""},
	{"吡啶", "pyridine", hkFlammable | hkToxic, ""},
	{"三乙胺", "tea|triethylamine", hkFlammable | hkCorrosive | hkToxic, ""},
	{"diisopropylethylamine", "dipea|hunig", hkFlammable | hkCorrosive, ""},
	{"乙二醇", "ethylene glycol", hkToxic, ""},
	{"甲酰胺", "formamide", hkToxic | hkDark, "具生殖毒性，建议避光通风橱操作。"},
	{"二硫化碳", "cs2|carbon disulfide", hkFlammable | hkToxic, ""},
	{"硝基苯", "nitrobenzene", hkToxic | hkCarcinogen, ""},
	{"氯苯", "chlorobenzene", hkFlammable | hkToxic, ""},
	{"苯甲醇", "benzyl alcohol", hkToxic, ""},
	{"苯胺", "aniline", hkToxic | hkCarcinogen, ""},
	{"甲基丙烯酸甲酯", "mma", hkFlammable | hkToxic, ""},
	{"苯乙烯", "styrene", hkFlammable | hkToxic, ""},
	{"乙酸酐", "acetic anhydride", hkFlammable | hkCorrosive, ""},
	{"丙二腈", "malononitrile", hkToxic, ""},

	// Phenols, fixatives & RNA reagents
	{"苯酚", "phenol|石炭酸", hkCorrosive | hkToxic | hkDark, "强腐蚀且透皮吸收，备聚乙二醇冲洗。"},
	{"trizol", "tri reagent|rnaiso|trizol reagent", hkCorrosive | hkToxic | hkDark, "含苯酚与异硫氰酸胍，通风橱操作防飞溅。"},
	{"多聚甲醛", "pfa|paraformaldehyde", hkToxic | hkCarcinogen | hkDark, "通风橱内配制，避光低温保存。"},
	{"甲醛", "formalin|福尔马林|formaldehyde", hkToxic | hkCarcinogen, "致癌挥发物，通风橱内操作。"},
	{"戊二醛", "glutaraldehyde", hkToxic | hkCorrosive | hkDark, ""},
	{"丙烯醛", "acrolein", hkFlammable | hkToxic, ""},
	{"乙醛", "acetaldehyde", hkFlammable | hkCarcinogen, ""},
	{"水合氯醛", "chloral hydrate", hkToxic, ""},
	{"间苯二酚", "resorcinol", hkToxic, ""},
	{"邻苯二酚", "catechol", hkToxic, ""},
	{"对苯二酚", "hydroquinone", hkToxic | hkDark, ""},
	{"甲酚", "cresol", hkCorrosive | hkToxic, ""},
	{"焦碳酸二乙酯", "depc", hkToxic | hkCarcinogen, "通风橱操作，高压灭菌分解后使用。"},
	{"异硫氰酸胍", "gitc|guanidine thiocyanate", hkToxic | hkAcidToxic, "遇酸易释氰化氢，勿与漂白液混倒。"},
	{"盐酸胍", "guanidine hydrochloride|guhcl", hkToxic, ""},
	{"b5固定液", "bouin|布安固定液", hkToxic | hkOxidizer, "含苦味酸，防干涸爆炸。"},
	{"苦味酸", "picric acid", hkOxidizer | hkToxic, "湿润保存，干涸后撞击易爆。"},

	// Strong acids
	{"浓硫酸", "h2so4|sulfuric acid|硫酸", hkCorrosive | hkAcid, "稀释时切勿倒水入酸，须沿壁缓慢加入水中。"},
	{"发烟硫酸", "oleum", hkCorrosive | hkOxidizer | hkAcid, "严禁加水，极端放热腐蚀。"},
	{"浓盐酸", "hcl|hydrochloric acid|盐酸", hkCorrosive | hkToxic | hkAcid, "挥发强刺激酸雾，通风橱操作。"},
	{"浓硝酸", "hno3|nitric acid|硝酸", hkCorrosive | hkOxidizer | hkAcid, "强氧化强酸，远离乙醇丙酮等有机物。"},
	{"氢氟酸", "hf|hydrofluoric acid", hkCorrosive | hkToxic | hkAcid, "腐蚀玻璃且剧毒透骨，备葡萄糖酸钙凝胶。"},
	{"高氯酸", "hclo4|perchloric acid", hkCorrosive | hkOxidizer | hkAcid, "易爆强氧化酸，须在专用通风橱使用。"},
	{"王水", "aqua regia", hkCorrosive | hkOxidizer | hkAcid, "现配现用，严禁密封存放。"},
	{"食人鱼洗液", "piranha", hkCorrosive | hkOxidizer | hkAcid, "极强氧化腐蚀，严禁接触有机溶剂或密封。"},
	{"铬酸洗液", "chromic acid", hkCorrosive | hkOxidizer | hkCarcinogen | hkAcid, ""},
	{"磷酸", "h3po4|phosphoric acid", hkCorrosive | hkAcid, ""},
	{"冰醋酸", "glacial acetic acid|acetic acid|acoh|乙酸", hkCorrosive | hkFlammable | hkAcid, ""},
	{"三氟乙酸", "tfa|trifluoroacetic acid", hkCorrosive | hkToxic | hkAcid, ""},
	{"三氯乙酸", "tca|trichloroacetic acid", hkCorrosive | hkAcid, ""},
	{"甲酸", "formic acid|hcooh", hkCorrosive | hkFlammable | hkAcid, ""},
	{"氯乙酸", "chloroacetic acid", hkCorrosive | hkToxic | hkAcid, ""},
	{"溴乙酸", "bromoacetic acid", hkCorrosive | hkToxic | hkAcid, ""},
	{"碘乙酸", "iodoacetic acid", hkCorrosive | hkToxic | hkAcid, ""},
	{"硼氟酸", "hbf4|fluoroboric acid", hkCorrosive | hkAcid, ""},
	{"溴化氢", "hbr|hydrobromic acid", hkCorrosive | hkAcid, ""},
	{"碘化氢", "hi|hydroiodic acid", hkCorrosive | hkAcid, ""},
	{"氯化亚砜", "socl2|thionyl chloride", hkCorrosive | hkWaterReactive | hkToxic, ""},
	{"草酰氯", "oxalyl chloride", hkCorrosive | hkWaterReactive | hkToxic, ""},
	{"乙酰氯", "acetyl chloride", hkFlammable | hkCorrosive | hkWaterReactive, ""},
	{"三氯化磷", "pcl3", hkCorrosive | hkWaterReactive | hkToxic, ""},
	{"五氯化磷", "pcl5", hkCorrosive | hkWaterReactive | hkToxic, ""},
	{"三氯氧磷", "pocl3", hkCorrosive | hkWaterReactive | hkToxic, ""},
	{"三氟化硼", "bf3", hkCorrosive | hkToxic, ""},
	{"四氯化钛", "ticl4", hkCorrosive | hkWaterReactive, ""},
	{"三氯化铝", "alcl3", hkCorrosive | hkWaterReactive, ""},

	// Strong bases & oxidizers / bleach
	{"氢氧化钠", "naoh|sodium hydroxide|烧碱|火碱", hkCorrosive | hkBase, ""},
	{"氢氧化钾", "koh|potassium hydroxide|苛性钾", hkCorrosive | hkBase, ""},
	{"氢氧化锂", "lioh|lithium hydroxide", hkCorrosive | hkBase, ""},
	{"氢氧化钙", "ca(oh)2", hkCorrosive | hkBase, ""},
	{"氨水", "nh4oh|ammonium hydroxide|氢氧化铵", hkCorrosive | hkToxic | hkBase, "勿与次氯酸钠混用，会产生氯胺毒气。"},
	{"叔丁醇钾", "kotbu", hkFlammable | hkCorrosive | hkWaterReactive | hkBase, ""},
	{"次氯酸钠", "84消毒液|84|bleach|naclo|漂白水", hkCorrosive | hkOxidizer | hkAcidToxic, "严禁与盐酸/强酸/氨水混合，防氯气中毒。"},
	{"次氯酸钙", "漂白粉|ca(clo)2", hkOxidizer | hkAcidToxic, ""},
	{"过氧化氢", "h2o2|双氧水|hydrogen peroxide", hkOxidizer | hkCorrosive | hkDark, "避光通风，勿与有机物或重金属混放。"},
	{"过氧乙酸", "peracetic acid", hkOxidizer | hkCorrosive, ""},
	{"高锰酸钾", "kmno4|potassium permanganate", hkOxidizer, ""},
	{"重铬酸钾", "k2cr2o7|potassium dichromate", hkOxidizer | hkCarcinogen | hkToxic, ""},
	{"重铬酸钠", "na2cr2o7", hkOxidizer | hkCarcinogen | hkToxic, ""},
	{"过硫酸铵", "aps|ammonium persulfate", hkOxidizer, "现配现用或分装冻存，远离还原剂。"},
	{"过硫酸钾", "k2s2o8", hkOxidizer, ""},
	{"硝酸铵", "nh4no3", hkOxidizer, ""},
	{"氯酸钾", "kclo3", hkOxidizer, ""},
	{"高氯酸钠", "naclo4", hkOxidizer, ""},
	{"亚硝酸钠", "nano2", hkOxidizer | hkToxic, ""},
	{"溴水", "br2|bromine|液溴", hkCorrosive | hkToxic | hkOxidizer, ""},
	{"碘", "i2|iodine", hkToxic | hkDark, ""},
	{"二氧化氯", "clo2", hkOxidizer | hkToxic, ""},
	{"臭氧", "o3|ozone", hkOxidizer | hkToxic, ""},

	// Electrophoresis, stains, dyes & nucleic acid reagents
	{"溴化乙锭", "eb|etbr|ethidium bromide", hkCarcinogen | hkDark, "强致突变染料，戴手套并在专用污染区操作。"},
	{"gelred", "gel green|gelgreen", hkDark, "光敏核酸染料，避光保存。"},
	{"sybr green", "sybr safe|sybr gold|sybr", hkDark, ""},
	{"dapi", "4',6-diamidino-2-phenylindole", hkToxic | hkDark, "避光保存，操作后彻底洗手。"},
	{"hoechst", "hoechst 33342|hoechst 33258", hkToxic | hkDark, ""},
	{"碘化丙啶", "pi|propidium iodide", hkCarcinogen | hkDark, "核酸嵌入染料，避光操作防皮肤接触。"},
	{"丙烯酰胺", "acrylamide|acr", hkCarcinogen | hkToxic, "神经毒与致癌单体，称量须在通风橱防粉尘。"},
	{"甲叉双丙烯酰胺", "bis-acrylamide|bis", hkToxic, ""},
	{"temed", "四甲基乙二胺", hkFlammable | hkCorrosive | hkToxic, "强刺激性挥发液，通风橱吸取。"},
	{"十二烷基硫酸钠", "sds|sodium dodecyl sulfate", hkToxic, "称量粉尘时戴口罩防吸入刺激呼吸道。"},
	{"二氨基联苯胺", "dab|3,3'-diaminobenzidine", hkCarcinogen | hkDark, ""},
	{"邻苯二胺", "opd", hkCarcinogen | hkDark, ""},
	{"tmb", "四甲基联苯胺", hkDark, ""},
	{"联苯胺", "benzidine", hkCarcinogen, ""},
	{"考马斯亮蓝", "coomassie", hkDark, ""},
	{"台盼蓝", "trypan blue", hkCarcinogen, "可疑致癌染料，戴手套操作。"},
	{"结晶紫", "crystal violet", hkCarcinogen | hkDark, ""},
	{"亚甲蓝", "methylene blue", hkDark, ""},
	{"fitc", "荧光素", hkDark, ""},
	{"罗丹明", "rhodamine|tritc", hkDark, ""},
	{"cy3", "cy5|cy5.5|cy7", hkDark, ""},
	{"alexa fluor", "alexa488|alexa594|alexa647", hkDark, ""},
	{"刚果红", "congo red", hkCarcinogen, ""},
	{"乙酰胆碱酯酶底物", "dtbn|ellman", hkDark, ""},

	// Azides, cyanides, reductants, enzyme inhibitors & heavy metals
	{"叠氮化钠", "nan3|sodium azide", hkToxic | hkAcidToxic, "严禁与酸或重金属接触，勿直接倒入铜/铅管道。"},
	{"叠氮化钾", "kn3", hkToxic | hkAcidToxic, ""},
	{"氰化钾", "kcn|potassium cyanide", hkToxic | hkAcidToxic, "剧毒，遇酸即释致命氰化氢。"},
	{"氰化钠", "nacn|sodium cyanide", hkToxic | hkAcidToxic, "剧毒，遇酸即释致命氰化氢。"},
	{"β-巯基乙醇", "bme|2-me|β-me|mercaptoethanol|2-mercaptoethanol", hkToxic | hkFlammable, "强恶臭挥发毒性，须在通风橱操作。"},
	{"二硫苏糖醇", "dtt|dithiothreitol", hkToxic | hkDark, "低温避光，现配现用。"},
	{"tcep", "三(2-羧乙基)膦", hkCorrosive, ""},
	{"pmsf", "苯甲基磺酰氟", hkToxic | hkDark, "剧毒不可逆蛋白酶抑制剂，通风橱配制。"},
	{"碘乙酰胺", "iaa|iodoacetamide", hkToxic | hkDark, ""},
	{"nem", "n-乙基马来酰亚胺", hkToxic | hkDark, ""},
	{"原钒酸钠", "na3vo4|sodium orthovanadate", hkToxic, ""},
	{"氟化钠", "naf|sodium fluoride", hkToxic, ""},
	{"硼氢化钠", "nabh4|sodium borohydride", hkFlammable | hkWaterReactive, ""},
	{"氢化铝锂", "lialh4|lah", hkFlammable | hkWaterReactive, "遇水剧烈起火爆炸。"},
	{"正丁基锂", "n-buli", hkFlammable | hkWaterReactive, "遇空气/水自燃。"},
	{"叔丁基锂", "t-buli", hkFlammable | hkWaterReactive, "遇空气立即自燃。"},
	{"金属钠", "sodium metal", hkFlammable | hkWaterReactive, "油封保存，严禁接触水或醇。"},
	{"金属钾", "potassium metal", hkFlammable | hkWaterReactive, "油封保存，遇水爆炸。"},
	{"连二亚硫酸钠", "na2s2o4|保险粉", hkFlammable | hkWaterReactive, ""},
	{"四氧化锇", "oso4|osmium tetroxide", hkToxic | hkOxidizer | hkCorrosive, "剧毒挥发固定剂，专柜通风橱操作。"},
	{"氯化汞", "hgcl2|mercuric chloride|升汞", hkToxic, ""},
	{"醋酸铀", "uranyl acetate", hkToxic | hkDark, "具放射性与重金属毒性，专人管理。"},
	{"磷钨酸", "phosphotungstic acid", hkCorrosive, ""},
	{"硝酸银", "agno3|silver nitrate", hkCorrosive | hkOxidizer | hkDark, "避光保存，废液勿与氨水久置。"},
	{"硫酸铜", "cuso4", hkToxic, ""},
	{"醋酸铅", "pb(ch3coo)2|lead acetate", hkToxic | hkCarcinogen, ""},
	{"氯化镉", "cdcl2", hkCarcinogen | hkToxic, ""},
	{"亚砷酸钠", "naaso2", hkCarcinogen | hkToxic, ""},
	{"亚硒酸钠", "na2seo3", hkToxic, ""},
	{"氯化钡", "bacl2", hkToxic, ""},
	{"氯化镍", "nicl2", hkCarcinogen | hkToxic, ""},
	{"氯化钴", "cocl2", hkCarcinogen | hkToxic, ""},
	{"叠氮磷酰二苯酯", "dppa", hkToxic | hkAcidToxic, ""},
	{"甲基磺酸甲酯", "mms", hkCarcinogen | hkToxic, ""},
	{"乙基硝基亚硝基胍", "enng|mnng", hkCarcinogen | hkToxic, ""},
	{"环氧乙烷", "ethylene oxide", hkFlammable | hkCarcinogen, ""},
	{"丙烯腈", "acrylonitrile", hkFlammable | hkCarcinogen | hkToxic, ""},
	{"氯乙烯", "vinyl chloride", hkFlammable | hkCarcinogen, ""},
	{"苯并芘", "benzo[a]pyrene|bap", hkCarcinogen, ""},
	{"黄曲霉毒素", "aflatoxin", hkCarcinogen | hkToxic, ""},
	{"多氯联苯", "pcb|polychlorinated biphenyl", hkCarcinogen | hkToxic, ""},

	// Cryogens & gases
	{"液氮", "ln2|liquid nitrogen", hkCryo, "严禁密封容器，防低温冻伤与缺氧窒息。"},
	{"干冰", "dry ice|固态二氧化碳", hkCryo, "严禁放入密闭拧紧的瓶子，防超压爆裂。"},
	{"液氦", "liquid helium|lhe", hkCryo, ""},
	{"氯气", "cl2|chlorine gas", hkToxic | hkOxidizer | hkCorrosive, ""},
	{"硫化氢", "h2s|hydrogen sulfide", hkFlammable | hkToxic, ""},
	{"一氧化碳", "co|carbon monoxide", hkFlammable | hkToxic, ""},
	{"氢气", "h2|hydrogen gas", hkFlammable, ""},
	{"乙炔", "acetylene|c2h2", hkFlammable, ""},

	// Cytotoxic drugs, antibiotics & biological toxins
	{"放线菌素d", "actinomycin d|actd", hkCarcinogen | hkToxic | hkDark, ""},
	{"丝裂霉素c", "mitomycin c|mmc", hkCarcinogen | hkToxic | hkDark, ""},
	{"环己酰亚胺", "cycloheximide|chx", hkToxic, ""},
	{"嘌呤霉素", "puromycin", hkToxic | hkDark, ""},
	{"潮霉素b", "hygromycin b", hkToxic | hkDark, ""},
	{"博来霉素", "bleomycin", hkCarcinogen | hkToxic, ""},
	{"阿霉素", "doxorubicin|adriamycin", hkCarcinogen | hkToxic | hkDark, ""},
	{"顺铂", "cisplatin", hkCarcinogen | hkToxic | hkDark, ""},
	{"卡铂", "carboplatin", hkCarcinogen | hkToxic, ""},
	{"奥沙利铂", "oxaliplatin", hkCarcinogen | hkToxic, ""},
	{"紫杉醇", "paclitaxel|taxol", hkToxic | hkDark, ""},
	{"长春新碱", "vincristine", hkCarcinogen | hkToxic, ""},
	{"秋水仙碱", "colchicine", hkToxic | hkDark, ""},
	{"诺考达唑", "nocodazole", hkToxic | hkDark, ""},
	{"5-氟尿嘧啶", "5-fu|5-fluorouracil", hkCarcinogen | hkToxic, ""},
	{"甲氨蝶呤", "methotrexate|mtx", hkCarcinogen | hkToxic, ""},
	{"环磷酰胺", "cyclophosphamide", hkCarcinogen | hkToxic, ""},
	{"喜树碱", "camptothecin|cpt", hkToxic | hkDark, ""},
	{"依托泊苷", "etoposide", hkCarcinogen | hkToxic | hkDark, ""},
	{"链脲佐菌素", "stz|streptozotocin", hkCarcinogen | hkToxic | hkDark, ""},
	{"鱼藤酮", "rotenone", hkToxic | hkDark, ""},
	{"寡霉素", "oligomycin", hkToxic | hkDark, ""},
	{"cccp", "氰氯苯腙", hkToxic | hkDark, ""},
	{"毒胡萝卜素", "thapsigargin", hkToxic | hkDark, ""},
	{"mg132", "蛋白酶体抑制剂", hkDark, ""},
	{"雷帕霉素", "rapamycin", hkDark, ""},
	{"巴弗洛霉素a1", "bafilomycin a1", hkDark, ""},
	{"细菌内毒素", "lps|lipopolysaccharide", hkToxic, "避免气溶胶吸入，做好台面去热原处理。"},
	{"利福平", "rifampicin|rifampin", hkDark, ""},
	{"四环素", "tetracycline", hkDark, ""},
	{"氯霉素", "chloramphenicol", hkCarcinogen | hkDark, ""},
	{"蛋白酶k", "proteinase k", hkToxic, "避免粉尘吸入刺激呼吸道。"},
}

type compiledChem struct {
	info        HazardInfo
	keys        []string
	keyIsASCII  []bool
	isShortCode []bool
	keyBucket   []uint8
	chemMask    [4]uint64
}

func chemBigramBucket(b0, b1 byte) uint8 {
	return uint8((uint16(b0)*131 + uint16(b1)) & 255)
}

var compiledChems []compiledChem
var exactChemMap map[string]HazardInfo

func init() {
	compiledChems = make([]compiledChem, 0, len(chemDict))
	exactChemMap = make(map[string]HazardInfo, len(chemDict)*3)
	for _, e := range chemDict {
		note := e.note
		if note == "" {
			note = e.kind.note()
		}
		info := HazardInfo{
			CanonicalName: e.name,
			Tags:          e.kind.tags(),
			Note:          note,
		}
		rawKeys := []string{e.name}
		if e.aliases != "" {
			rawKeys = append(rawKeys, strings.Split(e.aliases, "|")...)
		}
		var cc compiledChem
		cc.info = info
		for _, rk := range rawKeys {
			k := strings.ToLower(strings.TrimSpace(rk))
			if k == "" {
				continue
			}
			exactChemMap[k] = info
			cc.keys = append(cc.keys, k)
			ascii := isPureASCII(k)
			cc.keyIsASCII = append(cc.keyIsASCII, ascii)
			cc.isShortCode = append(cc.isShortCode, ascii && len(k) <= 4)
			var bkt uint8
			if len(k) >= 2 {
				bkt = chemBigramBucket(k[0], k[1])
				cc.chemMask[bkt>>6] |= uint64(1) << (bkt & 63)
			}
			cc.keyBucket = append(cc.keyBucket, bkt)
		}
		compiledChems = append(compiledChems, cc)
	}
}

func isPureASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 128 {
			return false
		}
	}
	return true
}

func isASCIIWordOrCompoundJoiner(r rune) bool {
	if r < 128 {
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-'
	}
	return r == '‑' || r == '–' || r == '−' || r == '·' || r == '•'
}

func containsKey(lowerText, key string, asciiOnly, shortCode bool) bool {
	idx := 0
	for {
		pos := strings.Index(lowerText[idx:], key)
		if pos < 0 {
			return false
		}
		start := idx + pos
		end := start + len(key)
		ok := true
		if asciiOnly {
			if start > 0 {
				r, _ := utf8.DecodeLastRuneInString(lowerText[:start])
				// Reject substrings inside words AND hyphen/middot-joined compounds
				// (e.g. Tris-HCl, Guanidine-HCl, L-Cysteine-HCl, Dopamine-HCl, PBS-T, TCEP-HCl).
				if isASCIIWordOrCompoundJoiner(r) {
					ok = false
				}
			}
			if ok && end < len(lowerText) {
				r, _ := utf8.DecodeRuneInString(lowerText[end:])
				if isASCIIWordOrCompoundJoiner(r) {
					ok = false
				}
			}
			// Guard very short numeric/common aliases like "84" unless near bleach context.
			if ok && shortCode && key == "84" {
				if !strings.Contains(lowerText, "84消毒") && !strings.Contains(lowerText, "84液") && !strings.Contains(lowerText, "84 ") {
					ok = false
				}
			}
		} else if key == "盐酸" {
			// Guard Chinese salt names like "盐酸胍" or "三羟甲基氨基甲烷盐酸盐" (Tris-HCl).
			if end < len(lowerText) {
				rest := lowerText[end:]
				if strings.HasPrefix(rest, "盐") || strings.HasPrefix(rest, "胍") {
					ok = false
				}
			}
		}
		if ok {
			return true
		}
		idx = start + 1
		if idx >= len(lowerText) {
			return false
		}
	}
}

func cloneHazard(h HazardInfo) HazardInfo {
	tags := make([]string, len(h.Tags))
	copy(tags, h.Tags)
	h.Tags = tags
	return h
}

// LookupChemicalHazard looks up a single chemical name, alias, abbreviation, formula, or phrase.
func LookupChemicalHazard(nameOrPhrase string) (HazardInfo, bool) {
	cleaned := strings.TrimSpace(strings.TrimLeft(nameOrPhrase, "@"))
	if cleaned == "" {
		return HazardInfo{}, false
	}
	lower := strings.ToLower(cleaned)
	if h, ok := exactChemMap[lower]; ok {
		return cloneHazard(h), true
	}
	hits := ScanLineHazards(cleaned)
	if len(hits) == 0 {
		return HazardInfo{}, false
	}
	return hits[0], true
}

// ScanLineHazards finds all known hazardous wet-lab chemicals referenced in text,
// deduplicated by CanonicalName and protected against ASCII substring false positives.
func ScanLineHazards(text string) []HazardInfo {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	lower := strings.ToLower(text)
	if len(lower) < 2 {
		return nil
	}
	var lineMask [4]uint64
	for i := 0; i+1 < len(lower); i++ {
		b := chemBigramBucket(lower[i], lower[i+1])
		lineMask[b>>6] |= uint64(1) << (b & 63)
	}
	var out []HazardInfo
	var seen map[string]bool
	for i := range compiledChems {
		cc := &compiledChems[i]
		if (lineMask[0]&cc.chemMask[0])|(lineMask[1]&cc.chemMask[1])|(lineMask[2]&cc.chemMask[2])|(lineMask[3]&cc.chemMask[3]) == 0 {
			continue
		}
		if seen != nil && seen[cc.info.CanonicalName] {
			continue
		}
		for j, k := range cc.keys {
			// Prevent single-char/tiny ambiguous matches in prose.
			if len(k) < 2 {
				continue
			}
			b := cc.keyBucket[j]
			if (lineMask[b>>6] & (uint64(1) << (b & 63))) == 0 {
				continue
			}
			if containsKey(lower, k, cc.keyIsASCII[j], cc.isShortCode[j]) {
				if seen == nil {
					seen = make(map[string]bool, 4)
				}
				seen[cc.info.CanonicalName] = true
				out = append(out, cloneHazard(cc.info))
				break
			}
		}
	}
	return out
}

type fatalRule struct {
	id     string
	title  string
	detail string
	re     *regexp.Regexp
	needA  []string // necessary lowercase substring set A (must match >=1 before regex runs)
	needB  []string // necessary lowercase substring set B (must match >=1 before regex runs)
	negate bool     // skip if line contains safety negation words like 切勿/不要/never/do not
}

var reNegationCue = regexp.MustCompile(`(?i)(切勿|严禁|禁止|不要|勿将|勿把|勿在|不得|避免|不可|绝不|千万别|\bnever\b|\bdo\s+not\b|\bdon't\b|\bavoid\b|\bforbid|\bprohibit)`)

// 20 high-precision, near-zero-false-positive fatal lab rules.
var fatalRules = []fatalRule{
	{
		id:     "fatal-water-into-acid",
		title:  "稀释浓酸顺序危险",
		detail: "切勿将水倒入浓硫酸/浓盐酸/浓硝酸，应将浓酸沿杯壁缓慢加入水中并散热。",
		re:     regexp.MustCompile(`(?i)((?:将|把|往|向)?(?:纯|蒸馏|去离子|冷|冰)?水\s*(?:缓慢|慢慢|快速|直接|逐滴)?\s*(?:加|倒|注|滴)入\s*(?:浓)?(?:硫酸|盐酸|硝酸|王水|发烟硫酸|强酸|h2so4|hcl|hno3)|(?:往|向)(?:浓)?(?:硫酸|盐酸|硝酸|强酸|h2so4|hcl|hno3)(?:中|里)?\s*(?:加|倒|注|滴)(?:入)?\s*(?:纯|蒸馏|去离子|冷|冰)?水|\b(?:add|pour|put|dump|squirt)\s+(?:the\s+)?(?:di\s+|distilled\s+|deionized\s+|cold\s+|ice\s+)?water\s+(?:in)?to\s+(?:conc(?:entrated)?\.?\s+)?(?:h2so4|hcl|hno3|sulfuric\s+acid|hydrochloric\s+acid|nitric\s+acid|strong\s+acid|oleum)\b)`),
		needA:  []string{"水", "water"},
		needB:  []string{"硫酸", "盐酸", "硝酸", "王水", "强酸", "h2so4", "hcl", "hno3", "acid", "oleum"},
		negate: true,
	},
	{
		id:     "fatal-bleach-acid",
		title:  "次氯酸钠禁与强酸或氨水混用",
		detail: "84消毒液/次氯酸钠与盐酸、洁厕灵或氨水混合会释放剧毒氯气或氯胺。",
		re:     regexp.MustCompile(`(?i)((84消毒液|84液|次氯酸钠|漂白水|漂白粉|naclo|bleach).*(盐酸|硫酸|硝酸|强酸|洁厕灵|氨水|hcl|h2so4|nh4oh)|(盐酸|硫酸|硝酸|强酸|洁厕灵|氨水|hcl|h2so4|nh4oh).*(84消毒液|84液|次氯酸钠|漂白水|漂白粉|naclo|bleach))`),
		needA:  []string{"84消毒液", "84液", "次氯酸钠", "漂白水", "漂白粉", "naclo", "bleach"},
		needB:  []string{"盐酸", "硫酸", "硝酸", "强酸", "洁厕灵", "氨水", "hcl", "h2so4", "nh4oh"},
		negate: true,
	},
	{
		id:     "fatal-azide-acid-metal",
		title:  "叠氮化钠禁接触酸或重金属",
		detail: "叠氮化钠遇酸生成剧毒叠氮酸，遇铜/铅管道形成爆炸性叠氮化物。",
		re:     regexp.MustCompile(`(?i)((叠氮化钠|nan3|sodium azide).*(盐酸|硫酸|硝酸|强酸|醋酸|重金属|铜管|铅管|下水道|hcl|h2so4|hno3)|(盐酸|硫酸|硝酸|强酸|重金属).*(叠氮化钠|nan3|sodium azide))`),
		needA:  []string{"叠氮化钠", "nan3", "sodium azide"},
		needB:  []string{"盐酸", "硫酸", "硝酸", "强酸", "醋酸", "重金属", "铜管", "铅管", "下水道", "hcl", "h2so4", "hno3"},
		negate: true,
	},
	{
		id:     "fatal-flammable-heat",
		title:  "易燃溶剂禁接触明火或高温设备",
		detail: "乙醚、丙酮、甲醇、正己烷等挥发易燃，严禁靠近明火、烘箱、电炉或灭菌锅。",
		re:     regexp.MustCompile(`(?i)((乙醚|丙酮|甲醇|乙醇|正己烷|石油醚|四氢呋喃|diethyl ether|acetone|methanol|ethanol|hexane|thf).*(明火|酒精灯|本生灯|电炉|烘箱|高温烘干|高压灭菌|灭菌锅|open flame|bunsen|oven|autoclave)|(明火|酒精灯|本生灯|电炉|烘箱|高压灭菌|灭菌锅|open flame|bunsen|oven|autoclave).*(乙醚|丙酮|甲醇|正己烷|石油醚|diethyl ether|acetone|hexane|thf))`),
		needA:  []string{"乙醚", "丙酮", "甲醇", "乙醇", "正己烷", "石油醚", "四氢呋喃", "diethyl ether", "acetone", "methanol", "ethanol", "hexane", "thf"},
		needB:  []string{"明火", "酒精灯", "本生灯", "电炉", "烘箱", "高温烘干", "高压灭菌", "灭菌锅", "open flame", "bunsen", "oven", "autoclave"},
		negate: true,
	},
	{
		id:     "fatal-sealed-autoclave",
		title:  "密闭玻璃瓶严禁高压灭菌",
		detail: "高压灭菌前须将瓶盖松开半圈，完全拧紧密封有爆裂飞溅风险。",
		re:     regexp.MustCompile(`(?i)((拧紧|完全密封|密封|密闭|tightly\s+cap|sealed).*(玻璃瓶|试剂瓶|蓝盖瓶|锥形瓶|bottle).*(高压灭菌|灭菌锅|autoclave)|(高压灭菌|灭菌锅|autoclave).*(拧紧|完全密封|密闭|tightly\s+cap|sealed).*(玻璃瓶|试剂瓶|蓝盖瓶|bottle|盖))`),
		needA:  []string{"高压灭菌", "灭菌锅", "autoclave"},
		needB:  []string{"拧紧", "密封", "密闭", "tightly", "sealed"},
		negate: true,
	},
	{
		id:     "fatal-ln2-sealed-thaw",
		title:  "液氮冻存管复苏前须防炸管",
		detail: "从液氮取出的冻存管直接拧紧水浴易因内压骤增炸裂，操作时请佩戴面罩或松盖泄压。",
		re:     regexp.MustCompile(`(?i)((液氮|ln2|liquid nitrogen).*(未松盖|不松盖|直接|拧紧).*(水浴|解冻|thaw)|(冻存管|cryovial).*(未松盖|不松盖).*(水浴|解冻|thaw))`),
		needA:  []string{"液氮", "ln2", "liquid nitrogen", "冻存管", "cryovial"},
		needB:  []string{"水浴", "解冻", "thaw"},
		negate: true,
	},
	{
		id:     "fatal-perchloric-organic",
		title:  "高氯酸与有机物存在爆炸风险",
		detail: "高氯酸为极强氧化酸，遇乙醇、丙酮等有机物或普通通风橱加热易剧烈爆炸。",
		re:     regexp.MustCompile(`(?i)((高氯酸|hclo4|perchloric).*(有机物|乙醇|丙酮|甲醇|甘油|木质|加热|蒸馏|organic|ethanol|acetone|methanol|heat)|(有机物|乙醇|丙酮|甲醇|甘油).*(高氯酸|hclo4|perchloric))`),
		needA:  []string{"高氯酸", "hclo4", "perchloric"},
		needB:  []string{"有机物", "乙醇", "丙酮", "甲醇", "甘油", "木质", "加热", "蒸馏", "organic", "ethanol", "acetone", "methanol", "heat"},
		negate: true,
	},
	{
		id:     "fatal-hf-glass",
		title:  "氢氟酸腐蚀玻璃并具剧毒",
		detail: "氢氟酸严禁用玻璃器皿盛装，操作须备葡萄糖酸钙急救凝胶并戴专用手套。",
		re:     regexp.MustCompile(`(?i)((氢氟酸|hf|hydrofluoric).*(玻璃瓶|玻璃杯|烧杯|量筒|试管|glass)|(玻璃瓶|玻璃烧杯|普通玻璃).*(氢氟酸|hf|hydrofluoric))`),
		needA:  []string{"氢氟酸", "hf", "hydrofluoric"},
		needB:  []string{"玻璃", "烧杯", "量筒", "试管", "glass"},
		negate: true,
	},
	{
		id:     "fatal-alkali-metal-water",
		title:  "活泼金属/氢化铝锂禁遇水",
		detail: "金属钠、金属钾、氢化铝锂遇水或醇剧烈放氢起火甚至爆炸。",
		re:     regexp.MustCompile(`(?i)((金属钠|金属钾|氢化铝锂|lialh4|正丁基锂|叔丁基锂|sodium metal|potassium metal).*(加水|倒入水|用水洗|水冲|water|乙醇)|(用水|水洗|水淬).*(金属钠|金属钾|氢化铝锂|lialh4|正丁基锂|叔丁基锂))`),
		needA:  []string{"金属钠", "金属钾", "氢化铝锂", "lialh4", "正丁基锂", "叔丁基锂", "sodium metal", "potassium metal"},
		needB:  []string{"水", "water", "乙醇"},
		negate: true,
	},
	{
		id:     "fatal-piranha-organic",
		title:  "食人鱼洗液严禁接触有机溶剂",
		detail: "硫酸与过氧化氢混合液遇丙酮、乙醇等有机物或密封存放可瞬间爆炸。",
		re:     regexp.MustCompile(`(?i)((食人鱼|piranha).*(丙酮|乙醇|甲醇|有机溶剂|密封|拧紧|acetone|ethanol|methanol|organic|seal)|(丙酮|乙醇|有机溶剂|密封).*(食人鱼|piranha))`),
		needA:  []string{"食人鱼", "piranha"},
		needB:  []string{"丙酮", "乙醇", "甲醇", "有机溶剂", "密封", "拧紧", "acetone", "ethanol", "methanol", "organic", "seal"},
		negate: true,
	},
	{
		id:     "fatal-phenol-chloroform-heat",
		title:  "苯酚/氯仿/TRIzol 禁高温明火或开放操作",
		detail: "苯酚、氯仿及 TRIzol 易挥发产生有毒蒸汽，严禁加热敞开或在通风橱外操作。",
		re:     regexp.MustCompile(`(?i)((苯酚|氯仿|trizol|chloroform|phenol).*(未开通风橱|通风橱外|加热|烘箱|微波炉|明火|heat|microwave|oven)|(烘箱|微波炉|明火|通风橱外).*(苯酚|氯仿|trizol|chloroform|phenol))`),
		needA:  []string{"苯酚", "氯仿", "trizol", "chloroform", "phenol"},
		needB:  []string{"未开通风橱", "通风橱外", "加热", "烘箱", "微波炉", "明火", "heat", "microwave", "oven"},
		negate: true,
	},
	{
		id:     "fatal-ether-dry-distill",
		title:  "醚类溶剂严禁蒸干",
		detail: "乙醚、THF、二氧六环浓缩至干时残留过氧化物极易受热摩擦爆炸。",
		re:     regexp.MustCompile(`(?i)((乙醚|四氢呋喃|thf|二氧六环|dioxane|diethyl ether).*(蒸干|旋干|浓缩至干|煮干|evaporate to dryness|distill to dryness)|(蒸干|旋干|浓缩至干).*(乙醚|四氢呋喃|thf|二氧六环|dioxane))`),
		needA:  []string{"乙醚", "四氢呋喃", "thf", "二氧六环", "dioxane", "diethyl ether"},
		needB:  []string{"蒸干", "旋干", "浓缩至干", "煮干", "evaporate to dryness", "distill to dryness"},
		negate: true,
	},
	{
		id:     "fatal-dewar-sealed",
		title:  "液氮杜瓦瓶严禁完全密封",
		detail: "液氮持续汽化会产生极高压力，杜瓦瓶或转运容器必须保持泄压通畅。",
		re:     regexp.MustCompile(`(?i)((液氮罐|杜瓦瓶|dewar|liquid nitrogen).*(完全密封|密闭封口|拧死|封死|weld|hermetic\s+seal))`),
		needA:  []string{"液氮罐", "杜瓦瓶", "dewar", "liquid nitrogen"},
		needB:  []string{"完全密封", "密闭封口", "拧死", "封死", "weld", "hermetic"},
		negate: true,
	},
	{
		id:     "fatal-microwave-sealed",
		title:  "微波炉严禁加热密封容器",
		detail: "配制琼脂糖凝胶或加热液体时须松盖，密封瓶在微波炉内会迅速爆裂喷溅。",
		re:     regexp.MustCompile(`(?i)((微波炉|微波加热|microwave).*(拧紧|密封|密闭|未开盖|sealed|tightly\s+capped)|(拧紧|密封|密闭|未开盖).*(微波炉|微波加热|microwave))`),
		needA:  []string{"微波炉", "微波加热", "microwave"},
		needB:  []string{"拧紧", "密封", "密闭", "未开盖", "sealed", "tightly"},
		negate: true,
	},
	{
		id:     "fatal-nitric-organic",
		title:  "浓硝酸禁与乙醇/丙酮混合",
		detail: "浓硝酸与乙醇、丙酮或甘油混合会引发剧烈放热氧化甚至爆炸。",
		re:     regexp.MustCompile(`(?i)((浓硝酸|发烟硝酸|fuming nitric|conc.*hno3|硝酸).*(乙醇|丙酮|异丙醇|甘油|ethanol|acetone|isopropanol|glycerol)|(乙醇|丙酮|异丙醇|甘油).*(浓硝酸|发烟硝酸|fuming nitric))`),
		needA:  []string{"硝酸", "fuming nitric", "hno3"},
		needB:  []string{"乙醇", "丙酮", "异丙醇", "甘油", "ethanol", "acetone", "isopropanol", "glycerol"},
		negate: true,
	},
	{
		id:     "fatal-cyanide-acid",
		title:  "氰化物遇酸释放致命氰化氢",
		detail: "氰化钾/氰化钠严禁接触任何酸或酸性废液，否则即刻产生剧毒 HCN 气体。",
		re:     regexp.MustCompile(`(?i)((氰化钾|氰化钠|氰化物|kcn|nacn|cyanide).*(盐酸|硫酸|硝酸|强酸|醋酸|酸性|acid|hcl|h2so4)|(盐酸|硫酸|硝酸|强酸|acid).*(氰化钾|氰化钠|kcn|nacn|cyanide))`),
		needA:  []string{"氰化钾", "氰化钠", "氰化物", "kcn", "nacn", "cyanide"},
		needB:  []string{"盐酸", "硫酸", "硝酸", "强酸", "醋酸", "酸性", "acid", "hcl", "h2so4"},
		negate: true,
	},
	{
		id:     "fatal-dry-ice-sealed",
		title:  "干冰严禁放入密闭容器",
		detail: "干冰升华体积膨胀约 800 倍，密封于塑料瓶或玻璃瓶内极易超压爆炸。",
		re:     regexp.MustCompile(`(?i)((干冰|dry ice).*(密封|密闭|拧紧|封口|seal|tightly\s+cap)|(密封|密闭|拧紧).*(干冰|dry ice))`),
		needA:  []string{"干冰", "dry ice"},
		needB:  []string{"密封", "密闭", "拧紧", "封口", "seal", "tightly"},
		negate: true,
	},
	{
		id:     "fatal-centrifuge-unbalanced",
		title:  "离心机未配平禁止启动",
		detail: "高速或超速离心未配平可能导致转头断裂飞出，开机前须对称称重配平。",
		re:     regexp.MustCompile(`(?i)((离心|centrifuge).*(未配平|不配平|跳过配平|直接离心|unbalanced|single tube)|(未配平|不配平|跳过配平|unbalanced).*(离心|centrifuge))`),
		needA:  []string{"离心", "centrifuge"},
		needB:  []string{"未配平", "不配平", "跳过配平", "直接离心", "unbalanced", "single tube"},
		negate: true,
	},
	{
		id:     "fatal-bleach-autoclave",
		title:  "含氯消毒液或氯仿严禁高压灭菌",
		detail: "次氯酸钠、漂白液或氯仿高温高压下会释放剧毒气体并严重腐蚀灭菌腔体。",
		re:     regexp.MustCompile(`(?i)((84消毒液|次氯酸钠|漂白水|漂白粉|氯仿|naclo|bleach|chloroform).*(高压灭菌|灭菌锅|autoclave)|(高压灭菌|灭菌锅|autoclave).*(84消毒液|次氯酸钠|漂白水|漂白粉|氯仿|naclo|bleach|chloroform))`),
		needA:  []string{"84消毒液", "次氯酸钠", "漂白水", "漂白粉", "氯仿", "naclo", "bleach", "chloroform"},
		needB:  []string{"高压灭菌", "灭菌锅", "autoclave"},
		negate: true,
	},
	{
		id:     "fatal-uv-exposed",
		title:  "紫外灯照射下严禁直视或停留",
		detail: "裸眼直视或无防护暴露于紫外灯下会造成角膜电光性眼炎及皮肤灼伤。",
		re:     regexp.MustCompile(`(?i)((紫外灯|紫外照射|uv\s+lamp|uv\s+light).*(直视|无防护|不戴护目镜|人员在内|裸眼|stare|without\s+protection|unprotected))`),
		needA:  []string{"紫外灯", "紫外照射", "uv"},
		needB:  []string{"直视", "无防护", "不戴护目镜", "人员在内", "裸眼", "stare", "without", "unprotected"},
		negate: true,
	},
}

type fatalKeyword struct {
	pat   string // lowercase ASCII / exact UTF-8, always len >= 2
	maskA uint32 // bit i set if pat is in fatalRules[i].needA
	maskB uint32 // bit i set if pat is in fatalRules[i].needB
}

var (
	fatalPairBucket [65536]uint16 // 0 = no keyword starts with these 2 bytes; otherwise 1-based index into fatalBuckets
	fatalBuckets    [][]fatalKeyword
)

func init() {
	byPat := map[string]*fatalKeyword{}
	var order []string
	addKw := func(pat string, ruleIdx int, isB bool) {
		kw, ok := byPat[pat]
		if !ok {
			kw = &fatalKeyword{pat: pat}
			byPat[pat] = kw
			order = append(order, pat)
		}
		bit := uint32(1) << uint(ruleIdx)
		if isB {
			kw.maskB |= bit
		} else {
			kw.maskA |= bit
		}
	}
	for i := range fatalRules {
		for _, p := range fatalRules[i].needA {
			addKw(p, i, false)
		}
		for _, p := range fatalRules[i].needB {
			addKw(p, i, true)
		}
	}
	grouped := map[uint16][]fatalKeyword{}
	for _, pat := range order {
		kw := byPat[pat]
		if len(kw.pat) < 2 {
			continue
		}
		key := uint16(kw.pat[0])<<8 | uint16(kw.pat[1])
		grouped[key] = append(grouped[key], *kw)
	}
	for key, list := range grouped {
		fatalBuckets = append(fatalBuckets, list)
		fatalPairBucket[key] = uint16(len(fatalBuckets))
	}
}

func lowerASCIIByte(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

func hasPrefixLowerASCII(s string, pos int, pat string) bool {
	if pos+len(pat) > len(s) {
		return false
	}
	for k := 2; k < len(pat); k++ {
		if lowerASCIIByte(s[pos+k]) != pat[k] {
			return false
		}
	}
	return true
}

// scanFatalMasks performs a single zero-allocation linear scan over s, returning the
// bitmask of rules whose necessary keyword sets A and B BOTH appear in s.
func scanFatalMasks(s string) uint32 {
	n := len(s)
	if n < 2 {
		return 0
	}
	var maskA, maskB uint32
	prev := lowerASCIIByte(s[0])
	for i := 1; i < n; i++ {
		cur := lowerASCIIByte(s[i])
		if bIdx := fatalPairBucket[uint16(prev)<<8|uint16(cur)]; bIdx != 0 {
			pos := i - 1
			for _, kw := range fatalBuckets[bIdx-1] {
				if hasPrefixLowerASCII(s, pos, kw.pat) {
					maskA |= kw.maskA
					maskB |= kw.maskB
				}
			}
		}
		prev = cur
	}
	return maskA & maskB
}

// ScanFatalSafetyRules scans an experiment Markdown document for ~20 high-confidence fatal lab
// procedures and ordering errors (e.g. pouring water into concentrated acid).
// Fenced asterlab YAML blocks and negated safety warnings ("切勿将水倒入浓硫酸") are skipped.
func ScanFatalSafetyRules(docSource string) []FatalOrderAlert {
	if strings.TrimSpace(docSource) == "" {
		return nil
	}
	// Whole-document zero-allocation single-pass pre-filter.
	docActiveMask := scanFatalMasks(docSource)
	if docActiveMask == 0 {
		return nil
	}

	inFence := false
	var alerts []FatalOrderAlert
	lineNum := 0
	for start := 0; start <= len(docSource); {
		lineNum++
		end := strings.IndexByte(docSource[start:], '\n')
		var raw string
		if end < 0 {
			raw = docSource[start:]
			start = len(docSource) + 1
		} else {
			raw = docSource[start : start+end]
			start += end + 1
		}
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence || trimmed == "" {
			continue
		}
		lineMask := scanFatalMasks(trimmed) & docActiveMask
		if lineMask == 0 {
			continue
		}
		negChecked := false
		negated := false
		for m := lineMask; m != 0; {
			bit := m & -m
			m ^= bit
			rIdx := trailingZeros32(bit)
			rule := &fatalRules[rIdx]
			if rule.negate {
				if !negChecked {
					negated = reNegationCue.MatchString(trimmed)
					negChecked = true
				}
				if negated {
					continue
				}
			}
			if rule.re.MatchString(trimmed) {
				alerts = append(alerts, FatalOrderAlert{
					RuleID:  rule.id,
					LineNum: lineNum,
					Title:   rule.title,
					Detail:  rule.detail,
				})
			}
		}
	}
	return alerts
}

func trailingZeros32(x uint32) int {
	n := 0
	for (x & 1) == 0 {
		x >>= 1
		n++
	}
	return n
}

// CheckCabinetCompatibility checks whether adding a reagent with newTags into a cabinet
// shelf holding existingNamesAndTags creates a classic chemical storage incompatibility.
// Returns a calm 1-line Chinese notice and true when incompatible.
func CheckCabinetCompatibility(newTags []string, existingNamesAndTags map[string][]string) (string, bool) {
	if len(newTags) == 0 || len(existingNamesAndTags) == 0 {
		return "", false
	}
	has := func(tags []string, substrs ...string) bool {
		for _, t := range tags {
			lt := strings.ToLower(t)
			for _, sub := range substrs {
				if strings.Contains(lt, sub) {
					return true
				}
			}
		}
		return false
	}

	newOx := has(newTags, "强氧化", "易爆")
	newFl := has(newTags, "易燃")
	newAcid := has(newTags, "强酸")
	newBase := has(newTags, "强碱")
	newAcidToxic := has(newTags, "遇酸", "次氯", "叠氮", "氰")
	newWaterRx := has(newTags, "遇水")
	newAqueous := has(newTags, "水性", "水溶液", "缓冲")

	// Also handle generic "强腐蚀" combined with caller passing acid/base labels.
	if !newAcid && has(newTags, "酸") && has(newTags, "腐蚀") {
		newAcid = true
	}
	if !newBase && has(newTags, "碱") && has(newTags, "腐蚀") {
		newBase = true
	}

	for name, exTags := range existingNamesAndTags {
		exOx := has(exTags, "强氧化", "易爆")
		exFl := has(exTags, "易燃")
		exAcid := has(exTags, "强酸")
		exBase := has(exTags, "强碱")
		exAcidToxic := has(exTags, "遇酸", "次氯", "叠氮", "氰")
		exWaterRx := has(exTags, "遇水")
		exAqueous := has(exTags, "水性", "水溶液", "缓冲")
		if !exAcid && has(exTags, "酸") && has(exTags, "腐蚀") {
			exAcid = true
		}
		if !exBase && has(exTags, "碱") && has(exTags, "腐蚀") {
			exBase = true
		}

		// Also infer from chemical name if tags are sparse.
		if !exAcidToxic && (strings.Contains(name, "84") || strings.Contains(name, "次氯") || strings.Contains(name, "叠氮") || strings.Contains(name, "氰")) {
			exAcidToxic = true
		}
		if !exAcid && (strings.Contains(name, "硫酸") || strings.Contains(name, "盐酸") || strings.Contains(name, "硝酸") || strings.Contains(strings.ToLower(name), "hcl") || strings.Contains(strings.ToLower(name), "h2so4")) {
			exAcid = true
		}
		if !exBase && (strings.Contains(name, "氢氧化钠") || strings.Contains(name, "氢氧化钾") || strings.Contains(name, "氨水") || strings.Contains(strings.ToLower(name), "naoh") || strings.Contains(strings.ToLower(name), "koh")) {
			exBase = true
		}

		switch {
		case (newOx && exFl) || (newFl && exOx):
			return fmt.Sprintf("配伍提示：与同柜「%s」存在强氧化/易燃混放风险，建议分格存放。", name), true
		case (newAcid && exAcidToxic) || (newAcidToxic && exAcid):
			return fmt.Sprintf("配伍提示：与同柜「%s」混放遇酸易释毒气，建议隔离存放。", name), true
		case (newAcid && exBase) || (newBase && exAcid):
			return fmt.Sprintf("配伍提示：与同柜「%s」属酸碱不相容类别，建议分开存放。", name), true
		case (newWaterRx && exAqueous) || (newAqueous && exWaterRx):
			return fmt.Sprintf("配伍提示：与同柜「%s」存在遇水反应风险，建议干燥隔离。", name), true
		}
	}
	return "", false
}
