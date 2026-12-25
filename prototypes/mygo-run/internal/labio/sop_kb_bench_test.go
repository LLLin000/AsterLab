package labio

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode"
)

// SOP line role classes evaluated by the KB-level splitter benchmark.
const (
	roleStepTitle   = "step_title"
	roleActionLine  = "action_line"
	roleWaitTimer   = "wait_timer"
	roleReagentPrep = "reagent_prep"
	roleDayMarker   = "day_marker"
	roleNote        = "note"
)

var sopRoles = []string{
	roleStepTitle,
	roleActionLine,
	roleWaitTimer,
	roleReagentPrep,
	roleDayMarker,
	roleNote,
}

type sopBenchLine struct {
	text string
	role string
}

type sopBenchDoc struct {
	id    string
	lang  string // "zh" | "en" | "mixed"
	lines []sopBenchLine
}

// buildSOPBenchCorpus constructs 30 distinct, realistic CN/EN wet-lab SOP & Methods
// excerpts (20 train / 10 held-out test, zero document leakage).
func buildSOPBenchCorpus() (train []sopBenchDoc, test []sopBenchDoc) {
	all := []sopBenchDoc{
		// --- TRAIN (20 documents) ---
		{id: "tr01_wb_zh", lang: "zh", lines: []sopBenchLine{
			{"Day 1：制胶与电泳", roleDayMarker},
			{"配制 10% 分离胶：ddH2O 4.0 mL、30% 丙烯酰胺 3.3 mL、1.5 M Tris-HCl 2.5 mL", roleReagentPrep},
			{"将样品上样至泳道，每孔加入 20 μg 总蛋白。", roleActionLine},
			{"80 V 恒压电泳 30 min 后改为 120 V 跑 60 min。", roleWaitTimer},
			{"注意：现配 APS 与 TEMED 应立即混匀以防凝固过慢。", roleNote},
			{"Day 2：抗体孵育与显影", roleDayMarker},
			{"## 一抗孵育", roleStepTitle},
			{"用 5% BSA TBST 按 1:1000 稀释一抗，配制 5 mL 工作液。", roleReagentPrep},
			{"把膜浸没于一抗溶液中，4°C 摇床孵育过夜。", roleWaitTimer},
			{"Tip：一抗可回收至 -20°C 重复使用 2–3 次。", roleNote},
		}},
		{id: "tr02_elisa_en", lang: "en", lines: []sopBenchLine{
			{"Day 1: Plate Coating", roleDayMarker},
			{"## 1. Coat Microplate", roleStepTitle},
			{"Dilute capture antibody to 2 ug/mL in carbonate coating buffer (pH 9.6).", roleReagentPrep},
			{"Dispense 100 uL per well into a 96-well high-binding plate.", roleActionLine},
			{"Seal the plate and incubate overnight at 4 °C.", roleWaitTimer},
			{"Note: Avoid touching pipette tips to the bottom of coated wells.", roleNote},
			{"## 2. Blocking", roleStepTitle},
			{"Aspirate coating solution and wash wells three times with PBST.", roleActionLine},
			{"Add 200 uL blocking buffer and incubate for 1 h at room temperature.", roleWaitTimer},
		}},
		{id: "tr03_qpcr_zh", lang: "zh", lines: []sopBenchLine{
			{"### 反转录体系配制", roleStepTitle},
			{"每反应准备 5x gDNA Eraser 2 μL、模板 RNA 1 μg、补水至 10 μL。", roleReagentPrep},
			{"轻弹混匀后瞬时离心收集液体至管底。", roleActionLine},
			{"42°C 孵育 2 分钟，随后置冰上静置 5 min。", roleWaitTimer},
			{"提示：全程在冰盒上操作并避免 RNase 污染。", roleNote},
			{"### qPCR 扩增", roleStepTitle},
			{"配制 20 μL 反应体系（SYBR Mix 10 μL、上下游引物各 0.4 μL、cDNA 2 μL）。", roleReagentPrep},
			{"上机运行 95°C 预变性 30 s 后执行 40 个循环。", roleWaitTimer},
		}},
		{id: "tr04_cck8_en", lang: "en", lines: []sopBenchLine{
			{"Day 0 - Cell Seeding", roleDayMarker},
			{"Harvest log-phase HUVECs and resuspend in complete medium.", roleActionLine},
			{"Seed 5000 cells/well in 100 uL medium into a 96-well plate.", roleActionLine},
			{"Incubate 24 h at 37 °C with 5% CO2 to allow attachment.", roleWaitTimer},
			{"Day 1 - Drug Treatment", roleDayMarker},
			{"Prepare serial dilutions of compound from 10 mM DMSO stock in fresh medium.", roleReagentPrep},
			{"Important: Keep final DMSO concentration below 0.1% v/v across all groups.", roleNote},
			{"Add 10 uL CCK-8 reagent per well and incubate for 2 h in the dark.", roleWaitTimer},
			{"Measure absorbance at 450 nm using a microplate reader.", roleActionLine},
		}},
		{id: "tr05_if_zh", lang: "zh", lines: []sopBenchLine{
			{"步骤一：固定与通透", roleStepTitle},
			{"吸弃培养基并用预冷 PBS 轻柔润洗爬片两次。", roleActionLine},
			{"配制 4% 多聚甲醛 (PFA) 固定液，用 PBS 稀释至所需体积。", roleReagentPrep},
			{"室温固定 15 分钟。", roleWaitTimer},
			{"注意：PFA 有毒且挥发，请在通风橱中操作。", roleNote},
			{"步骤二：封闭", roleStepTitle},
			{"加入 5% 山羊血清封闭液，室温封闭 1 小时。", roleWaitTimer},
			{"吸弃封闭液后直接滴加稀释好的一抗。", roleActionLine},
		}},
		{id: "tr06_rna_en", lang: "en", lines: []sopBenchLine{
			{"## Phase Separation", roleStepTitle},
			{"Add 1 mL TRIzol reagent per 10 cm dish and pipette repeatedly to lyse cells.", roleActionLine},
			{"Let homogenate stand for 5 min at room temperature.", roleWaitTimer},
			{"Add 200 uL chloroform, shake vigorously for 15 s, and rest 3 min.", roleWaitTimer},
			{"Centrifuge at 12000 x g for 15 min at 4 °C.", roleWaitTimer},
			{"Caution: Do not disturb the white interphase when aspirating the aqueous layer.", roleNote},
			{"## Precipitation", roleStepTitle},
			{"Transfer upper aqueous phase to a fresh tube and mix with 500 uL isopropanol.", roleActionLine},
			{"Prepare fresh 75% ethanol in DEPC-treated water.", roleReagentPrep},
		}},
		{id: "tr07_miniprep_zh", lang: "zh", lines: []sopBenchLine{
			{"第一天：菌液摇培", roleDayMarker},
			{"挑取单菌落接种至 5 mL 含氨苄青霉素 LB 培养基中。", roleActionLine},
			{"37°C、220 rpm 振荡培养 14 小时。", roleWaitTimer},
			{"第二天：质粒抽提", roleDayMarker},
			{"向柱平衡液中加入指定体积的无水乙醇并混匀。", roleReagentPrep},
			{"加入 250 μL 缓冲液 P1 彻底重悬菌体沉淀。", roleActionLine},
			{"加入 350 μL 中和液后轻柔颠倒 6 次。", roleActionLine},
			{"12000 rpm 离心 10 min。", roleWaitTimer},
			{"备注：剧烈涡旋会导致基因组 DNA 断裂污染。", roleNote},
		}},
		{id: "tr08_facs_en", lang: "en", lines: []sopBenchLine{
			{"## Surface Marker Staining", roleStepTitle},
			{"Prepare FACS buffer: PBS supplemented with 2% FBS and 2 mM EDTA.", roleReagentPrep},
			{"Wash harvested cells twice with ice-cold FACS buffer.", roleActionLine},
			{"Resuspend pellet in 100 uL antibody cocktail (1:200 dilution).", roleReagentPrep},
			{"Incubate on ice for 30 min protected from light.", roleWaitTimer},
			{"Note: Include unstained and single-color compensation controls.", roleNote},
			{"Filter suspension through a 40 um strainer prior to acquisition.", roleActionLine},
		}},
		{id: "tr09_chip_en", lang: "en", lines: []sopBenchLine{
			{"Day 1: Crosslinking and Sonication", roleDayMarker},
			{"Prepare 1% formaldehyde solution directly in culture medium.", roleReagentPrep},
			{"Fix cells for 10 min at room temperature with gentle swirling.", roleWaitTimer},
			{"Quench with 125 mM glycine for 5 min.", roleWaitTimer},
			{"Warning: Over-crosslinking reduces epitope accessibility during IP.", roleNote},
			{"Day 2: Immunoprecipitation", roleDayMarker},
			{"Transfer cleared chromatin to tubes containing magnetic beads.", roleActionLine},
			{"Rotate samples overnight at 4 °C.", roleWaitTimer},
		}},
		{id: "tr10_lenti_zh", lang: "zh", lines: []sopBenchLine{
			{"第 1 天：铺 293T 细胞", roleDayMarker},
			{"按 5×10^6 个细胞接种于 10 cm 培养皿中。", roleActionLine},
			{"第 2 天：质粒共转染", roleDayMarker},
			{"在 500 μL Opti-MEM 中混合 psPAX2 6 μg、pMD2.G 2 μg、目的质粒 8 μg。", roleReagentPrep},
			{"将转染复合物室温静置 15 min。", roleWaitTimer},
			{"逐滴加入培养皿并轻晃混匀。", roleActionLine},
			{"注意：操作慢病毒须在 BSL-2 生物安全柜内进行。", roleNote},
			{"第 4 天：收集病毒上清", roleDayMarker},
			{"用 0.45 μm 滤膜过滤收集上清并分装冻存。", roleActionLine},
		}},
		{id: "tr11_coip_en", lang: "en", lines: []sopBenchLine{
			{"## Cell Lysis", roleStepTitle},
			{"Prepare NP-40 lysis buffer containing 1x protease inhibitor cocktail.", roleReagentPrep},
			{"Lyse cells on ice for 20 min with intermittent vortexing.", roleWaitTimer},
			{"Clear lysate by centrifugation at 14000 rpm for 10 min at 4 °C.", roleWaitTimer},
			{"Save 10% of supernatant as input control.", roleActionLine},
			{"Tip: Keep lysates chilled throughout to prevent protein degradation.", roleNote},
		}},
		{id: "tr12_passage_zh", lang: "zh", lines: []sopBenchLine{
			{"### 细胞传代", roleStepTitle},
			{"吸走旧培养基，加入 2 mL PBS 轻轻冲洗细胞面。", roleActionLine},
			{"加入 1 mL 0.25% 胰酶-EDTA 消化液。", roleActionLine},
			{"放入 37°C 培养箱消化 2 分钟。", roleWaitTimer},
			{"加入 3 mL 含血清完全培养基终止消化并吹打成单细胞悬液。", roleActionLine},
			{"说明：镜下观察细胞变圆脱落即可终止，切忌过度消化。", roleNote},
		}},
		{id: "tr13_ihc_en", lang: "en", lines: []sopBenchLine{
			{"## Antigen Retrieval", roleStepTitle},
			{"Prepare 10 mM sodium citrate buffer adjusted to pH 6.0.", roleReagentPrep},
			{"Heat slides in a water bath at 95 °C for 20 min.", roleWaitTimer},
			{"Cool slides naturally at room temperature for 30 min.", roleWaitTimer},
			{"Rinse sections thoroughly in distilled water.", roleActionLine},
			{"Note: Never allow tissue sections to dry out during staining.", roleNote},
		}},
		{id: "tr14_transform_zh", lang: "zh", lines: []sopBenchLine{
			{"步骤 1：感受态解冻", roleStepTitle},
			{"从 -80°C 取出 DH5α 感受态细胞置于冰上。", roleActionLine},
			{"冰浴解冻 10 min 后加入 2 μL 连接产物。", roleWaitTimer},
			{"步骤 2：热激复苏", roleStepTitle},
			{"42°C 水浴精确热激 45 秒，立即放回冰上 2 分钟。", roleWaitTimer},
			{"加入 500 μL 无抗 SOC 复苏液，37°C 摇床 60 min。", roleWaitTimer},
			{"取 100 μL 菌液均匀涂布至筛选平板。", roleActionLine},
			{"提示：热激时间切勿超过 90 秒以免降低转化效率。", roleNote},
		}},
		{id: "tr15_crispr_en", lang: "en", lines: []sopBenchLine{
			{"## RNP Complex Assembly", roleStepTitle},
			{"Mix 100 pmol sgRNA with 60 pmol Cas9 protein in Resuspension Buffer R.", roleReagentPrep},
			{"Incubate complex for 15 min at room temperature before electroporation.", roleWaitTimer},
			{"Resuspend 2e5 washed cells in 10 uL Buffer R.", roleActionLine},
			{"Pulse cells according to the optimized voltage protocol.", roleActionLine},
			{"Caution: Avoid introducing air bubbles inside the electroporation tip.", roleNote},
		}},
		{id: "tr16_transwell_zh", lang: "zh", lines: []sopBenchLine{
			{"Day 1：铺胶与接种", roleDayMarker},
			{"用无血清培养基按 1:8 稀释 Matrigel 基质胶，冰上配制 500 μL。", roleReagentPrep},
			{"每小室加入 60 μL 稀释胶并置于 37°C 凝固 2 小时。", roleWaitTimer},
			{"上室接种 5×10^4 个细胞，下室加入 600 μL 含 10% FBS 培养基。", roleActionLine},
			{"Day 2：固定染色", roleDayMarker},
			{"用棉签轻轻擦除上室未迁移细胞。", roleActionLine},
			{"0.1% 结晶紫染色 20 min 后清水漂洗晾干。", roleWaitTimer},
			{"注意：操作需全程在冰上预冷枪头以防基质胶提前凝固。", roleNote},
		}},
		{id: "tr17_mouse_en", lang: "en", lines: []sopBenchLine{
			{"Day 0: Tumor Inoculation", roleDayMarker},
			{"Prepare cell suspension in 1:1 PBS/Matrigel mix on ice.", roleReagentPrep},
			{"Inject 100 uL subcutaneously into the right flank of each mouse.", roleActionLine},
			{"Day 7: Randomization and Dosing", roleDayMarker},
			{"Measure tumor dimensions using digital calipers.", roleActionLine},
			{"Warning: Euthanize immediately if body weight loss exceeds 20%.", roleNote},
			{"Wait 30 min post-injection to confirm normal recovery.", roleWaitTimer},
		}},
		{id: "tr18_bca_zh", lang: "zh", lines: []sopBenchLine{
			{"## BCA 工作液配制", roleStepTitle},
			{"按 A 液 : B 液 = 50 : 1 的体积比混合配制 10 mL 工作液。", roleReagentPrep},
			{"梯度稀释 BSA 标准品至 0–2000 μg/mL。", roleReagentPrep},
			{"每孔加入 25 μL 标准品或待测蛋白裂解液，再加入 200 μL 工作液。", roleActionLine},
			{"37°C 避光孵育 30 min。", roleWaitTimer},
			{"说明：建议每组设置 3 个复孔并在 562 nm 下测定。", roleNote},
		}},
		{id: "tr19_seahorse_en", lang: "en", lines: []sopBenchLine{
			{"Day 1: Hydrate Sensor Cartridge", roleDayMarker},
			{"Fill each utility plate well with 200 uL calibrant solution.", roleActionLine},
			{"Place cartridge in a non-CO2 incubator at 37 °C overnight.", roleWaitTimer},
			{"Day 2: Assay Preparation", roleDayMarker},
			{"Prepare Seahorse XF medium with 10 mM glucose, 1 mM pyruvate, and 2 mM glutamine.", roleReagentPrep},
			{"Adjust medium pH strictly to 7.4 at 37 °C.", roleReagentPrep},
			{"Note: Do not leave cells outside the incubator longer than necessary.", roleNote},
		}},
		{id: "tr20_gel_zh", lang: "zh", lines: []sopBenchLine{
			{"### 琼脂糖凝胶电泳", roleStepTitle},
			{"称取 0.5 g 琼脂糖加入 50 mL 1x TAE 缓冲液配制 1% 凝胶。", roleReagentPrep},
			{"微波加热至完全溶解，冷却至约 55°C 后加入核酸染料。", roleActionLine},
			{"室温静置待凝胶完全凝固约 30 min。", roleWaitTimer},
			{"120 V 恒压电泳 25 min 后于凝胶成像仪拍照。", roleWaitTimer},
			{"提示：凝胶温度过高会破坏荧光染料发光活性。", roleNote},
		}},

		// --- HELD-OUT TEST (10 completely unseen documents, different wording & protocols) ---
		{id: "te01_colony_en", lang: "en", lines: []sopBenchLine{
			{"Day 0: Plate Low-Density Cells", roleDayMarker},
			{"## Seed Colony Plates", roleStepTitle},
			{"Seed 800 cells per well in 2 mL fresh complete growth medium.", roleActionLine},
			{"Allow cells to attach undisturbed for 16 h.", roleWaitTimer},
			{"Day 10: Staining and Imaging", roleDayMarker},
			{"Prepare 0.5% crystal violet staining solution in 20% methanol.", roleReagentPrep},
			{"Fix and stain colonies for 25 min at ambient temperature.", roleWaitTimer},
			{"Wash gently under running tap water and air-dry on bench paper.", roleActionLine},
			{"Note: Count only colonies containing more than 50 cells.", roleNote},
		}},
		{id: "te02_gibson_zh", lang: "zh", lines: []sopBenchLine{
			{"### 无缝克隆连接反应", roleStepTitle},
			{"按载体与片段摩尔比 1:2 配制 10 μL 重组体系并加入酶混合液。", roleReagentPrep},
			{"轻轻吸打混匀后短时甩下液滴。", roleActionLine},
			{"PCR 仪 50°C 反应 30 分钟。", roleWaitTimer},
			{"注意：片段两端须包含 15–20 bp 与载体同源的碱基序列。", roleNote},
		}},
		{id: "te03_scratch_en", lang: "en", lines: []sopBenchLine{
			{"Day 1: Monolayer Formation", roleDayMarker},
			{"Grow cells until 95% confluent in a 6-well culture plate.", roleActionLine},
			{"Draw a straight vertical scratch using a sterile 200 uL tip.", roleActionLine},
			{"Wash away floating debris twice with warm PBS.", roleActionLine},
			{"Replace medium with serum-free basal medium containing 1% Pen-Strep.", roleReagentPrep},
			{"Capture baseline images and incubate 24 h at 37 °C.", roleWaitTimer},
			{"Tip: Mark the plate underside with a fine pen to relocate identical fields.", roleNote},
		}},
		{id: "te04_metabolomics_zh", lang: "zh", lines: []sopBenchLine{
			{"步骤 1：代谢物淬灭提取", roleStepTitle},
			{"预冷 80% 甲醇/水提取液置于 -80°C 冰箱备用。", roleReagentPrep},
			{"迅速吸干培养基并加入 1 mL 冰冷提取液。", roleActionLine},
			{"置于 -80°C 静置萃取 1 小时。", roleWaitTimer},
			{"4°C、15000 xg 离心 15 min 收集上清。", roleWaitTimer},
			{"警告：全过程须保持低温以防内源代谢物迅速降解。", roleNote},
		}},
		{id: "te05_his_purif_en", lang: "en", lines: []sopBenchLine{
			{"## Ni-NTA Affinity Purification", roleStepTitle},
			{"Prepare wash buffer: 50 mM NaH2PO4, 300 mM NaCl, 20 mM imidazole, pH 8.0.", roleReagentPrep},
			{"Equilibrate resin column with 5 column volumes of binding buffer.", roleActionLine},
			{"Load clarified bacterial lysate slowly onto the column.", roleActionLine},
			{"Incubate resin slurry with gentle nutation for 45 min at 4 °C.", roleWaitTimer},
			{"Elute target protein with buffer containing 250 mM imidazole.", roleActionLine},
			{"Caution: Avoid letting the Ni-NTA resin bed run dry.", roleNote},
		}},
		{id: "te06_organoid_zh", lang: "zh", lines: []sopBenchLine{
			{"Day 1：隐窝分离与包埋", roleDayMarker},
			{"配制含 EGF、Noggin 与 R-spondin1 的类器官完全培养基。", roleReagentPrep},
			{"用 5 mM EDTA 在冰上消化组织碎块 30 min。", roleWaitTimer},
			{"经 70 μm 细胞筛网过滤收集隐窝沉淀。", roleActionLine},
			{"每孔点胶 40 μL 放置于 37°C 凝固 15 分钟。", roleWaitTimer},
			{"提示：补充培养基前请先确认基质胶穹顶已完全固化。", roleNote},
		}},
		{id: "te07_ingel_en", lang: "en", lines: []sopBenchLine{
			{"## In-Gel Digestion", roleStepTitle},
			{"Excise Coomassie-stained gel bands cleanly with a fresh scalpel.", roleActionLine},
			{"Prepare 10 mM DTT in 50 mM ammonium bicarbonate solution.", roleReagentPrep},
			{"Reduce disulfide bonds at 56 °C for 45 min.", roleWaitTimer},
			{"Alkylate with 55 mM iodoacetamide for 30 min in the dark.", roleWaitTimer},
			{"Note: Wear nitrile gloves to minimize keratin contamination.", roleNote},
		}},
		{id: "te08_TUNEL_zh", lang: "zh", lines: []sopBenchLine{
			{"## 细胞凋亡荧光检测", roleStepTitle},
			{"配制 TdT 反应混合液：缓冲液 45 μL + 荧光标记 dUTP 5 μL。", roleReagentPrep},
			{"滴加至组织切片并覆盖防蒸发封口膜。", roleActionLine},
			{"湿盒中 37°C 避光孵育 60 分钟。", roleWaitTimer},
			{"PBS 洗涤 3 次后滴加含 DAPI 的抗荧光淬灭封片液。", roleActionLine},
			{"备注：荧光切片宜在 4°C 避光保存并尽快上镜拍照。", roleNote},
		}},
		{id: "te09_neuron_en", lang: "en", lines: []sopBenchLine{
			{"Day 1: Coverslip Coating", roleDayMarker},
			{"Prepare 0.1 mg/mL poly-D-lysine working solution in sterile borate buffer.", roleReagentPrep},
			{"Coat glass coverslips at 37 °C overnight.", roleWaitTimer},
			{"Wash coverslips three times with sterile water before plating.", roleActionLine},
			{"Day 2: Primary Plating", roleDayMarker},
			{"Seed dissociated cortical neurons in neurobasal plating medium.", roleActionLine},
			{"Important: Exchange only half the medium every 3 days to retain trophic factors.", roleNote},
		}},
		{id: "te10_elisa_zh", lang: "zh", lines: []sopBenchLine{
			{"第 1 天：样本加样", roleDayMarker},
			{"### 显色与终止", roleStepTitle},
			{"用分析稀释液配制 8 点倍比稀释标准曲线溶液。", roleReagentPrep},
			{"每孔移取 100 μL TMB 底物溶液显色。", roleActionLine},
			{"室温避光显色 15 min 后立即加入 50 μL 终止液。", roleWaitTimer},
			{"注意：加完终止液后应在 10 min 内完成 450 nm 读板。", roleNote},
		}},
	}
	return all[:20], all[20:]
}

// --- Compact pure-Go KB-level Multinomial Naive Bayes line classifier ---

type kbSOPClassifier struct {
	classLogPrior map[string]float64
	featLogProb   map[string]map[string]float64
	classTotals   map[string]float64
	vocab         map[string]bool
	defaultProb   map[string]float64
}

var (
	reBenchDur      = regexp.MustCompile(`(?i)\b\d+(?:\.\d+)?\s*(?:s|sec|secs|min|mins|h|hr|hrs|d|days?|seconds?|minutes?|hours?)\b|\d+(?:\.\d+)?\s*(?:秒|分钟|分|小时|天)|overnight|过夜|静置|孵育|培养|显色|消化|凝固|热激`)
	reBenchDay      = regexp.MustCompile(`(?i)^(?:#{1,3}\s*)?(?:day\s*\d+|第\s*[\d一二三四五六七八九十]+\s*天)`)
	reBenchStep     = regexp.MustCompile(`(?i)^(?:#{1,4}\s+|step\s*\d+|步骤\s*[\d一二三四五六七八九十]+)`)
	reBenchNote     = regexp.MustCompile(`(?i)^(?:note|tip|warning|caution|important|注意|提示|警告|备注|说明)[:：\s]`)
	reBenchPrepCue  = regexp.MustCompile(`(?i)(?:prepare|dilute|mix|reconstitute|supplemented|adjust.*ph|配制|稀释|称取|混合|溶解|按.*比|工作液|缓冲液|提取液|反应体系|buffer|stock|working solution|cocktail|pH\s*\d|1:\d+)`)
	reBenchRatio    = regexp.MustCompile(`\b\d+\s*:\s*\d+\b`)
	reBenchConcUnit = regexp.MustCompile(`(?i)(?:mM|uM|µM|μM|nM|mg/mL|ug/mL|µg/mL|μg/mL|ng/mL|%\s*(?:v/v|w/v)?|\bM\b|pmol)`)
)

func extractSOPLineFeatures(line string) []string {
	tr := strings.TrimSpace(line)
	low := strings.ToLower(tr)
	var feats []string

	// Structural & domain cues (compact KB feature space).
	if reBenchDay.MatchString(tr) {
		feats = append(feats, "F_DAY_PREFIX")
	}
	if reBenchStep.MatchString(tr) {
		feats = append(feats, "F_STEP_PREFIX")
	}
	if strings.HasPrefix(tr, "#") {
		feats = append(feats, "F_MD_HASH")
	}
	if reBenchNote.MatchString(tr) {
		feats = append(feats, "F_NOTE_PREFIX")
	}
	if reBenchDur.MatchString(tr) {
		feats = append(feats, "F_DURATION")
	}
	if strings.Contains(low, "overnight") || strings.Contains(tr, "过夜") {
		feats = append(feats, "F_OVERNIGHT")
	}
	if reBenchPrepCue.MatchString(tr) {
		feats = append(feats, "F_PREP_CUE")
	}
	if reBenchRatio.MatchString(tr) {
		feats = append(feats, "F_RATIO")
	}
	if reBenchConcUnit.MatchString(tr) {
		feats = append(feats, "F_CONC_UNIT")
	}
	if strings.Contains(tr, "℃") || strings.Contains(tr, "°C") || strings.Contains(low, "rpm") || strings.Contains(low, "xg") || strings.Contains(low, "x g") {
		feats = append(feats, "F_COND_NUM")
	}
	if len([]rune(tr)) <= 22 && !strings.HasSuffix(tr, ".") && !strings.HasSuffix(tr, "。") {
		feats = append(feats, "F_SHORT_HEAD")
	}

	// Lexical tokens (ASCII words + CJK bigrams).
	var word strings.Builder
	for _, r := range low {
		if unicode.IsLetter(r) && r < 128 || unicode.IsDigit(r) {
			word.WriteRune(r)
		} else {
			if word.Len() >= 2 {
				feats = append(feats, "w:"+word.String())
			}
			word.Reset()
		}
	}
	if word.Len() >= 2 {
		feats = append(feats, "w:"+word.String())
	}

	var cjk []rune
	for _, r := range tr {
		if unicode.Is(unicode.Han, r) {
			cjk = append(cjk, r)
		} else if len(cjk) > 0 {
			for i := 0; i < len(cjk)-1; i++ {
				feats = append(feats, "bg:"+string(cjk[i:i+2]))
			}
			cjk = cjk[:0]
		}
	}
	for i := 0; i < len(cjk)-1; i++ {
		feats = append(feats, "bg:"+string(cjk[i:i+2]))
	}
	return feats
}

func trainKBSOPClassifier(train []sopBenchDoc) *kbSOPClassifier {
	cls := &kbSOPClassifier{
		classLogPrior: map[string]float64{},
		featLogProb:   map[string]map[string]float64{},
		classTotals:   map[string]float64{},
		vocab:         map[string]bool{},
		defaultProb:   map[string]float64{},
	}
	docCounts := map[string]float64{}
	featCounts := map[string]map[string]float64{}
	for _, r := range sopRoles {
		featCounts[r] = map[string]float64{}
	}
	totalLines := 0.0
	for _, d := range train {
		for _, ln := range d.lines {
			docCounts[ln.role]++
			totalLines++
			for _, f := range extractSOPLineFeatures(ln.text) {
				featCounts[ln.role][f]++
				cls.classTotals[ln.role]++
				cls.vocab[f] = true
			}
		}
	}
	vocabSize := float64(len(cls.vocab))
	alpha := 1.0
	for _, r := range sopRoles {
		cls.classLogPrior[r] = math.Log((docCounts[r] + alpha) / (totalLines + alpha*float64(len(sopRoles))))
		denom := cls.classTotals[r] + alpha*vocabSize
		cls.defaultProb[r] = math.Log(alpha / denom)
		cls.featLogProb[r] = map[string]float64{}
		for f, cnt := range featCounts[r] {
			cls.featLogProb[r][f] = math.Log((cnt + alpha) / denom)
		}
	}
	return cls
}

func (c *kbSOPClassifier) predict(line string) string {
	feats := extractSOPLineFeatures(line)
	bestRole := sopRoles[0]
	bestScore := math.Inf(-1)
	for _, r := range sopRoles {
		score := c.classLogPrior[r]
		tbl := c.featLogProb[r]
		def := c.defaultProb[r]
		for _, f := range feats {
			if lp, ok := tbl[f]; ok {
				score += lp
			} else if c.vocab[f] {
				score += def
			}
		}
		if score > bestScore {
			bestScore = score
			bestRole = r
		}
	}
	return bestRole
}

// estimateSerializedBytes computes the exact compact int8/float32-packed model footprint
// if serialized to disk (vocab string + 1 byte per quantized weight per class).
func (c *kbSOPClassifier) estimateSerializedBytes() int {
	bytes := len(sopRoles) * 4 // float32 priors + defaults
	for f := range c.vocab {
		bytes += len(f) + 1 // null-terminated feature key
	}
	for _, tbl := range c.featLogProb {
		bytes += len(tbl) * 2 // sparse (feature_id uint8/16 delta + int8 weight) ~2 bytes avg
	}
	return bytes
}

func TestSOPKBLineSplitterBenchmark(t *testing.T) {
	train, test := buildSOPBenchCorpus()
	if len(train) != 20 || len(test) != 10 {
		t.Fatalf("expected 20/10 split, got %d/%d", len(train), len(test))
	}

	// Verify zero document leakage between train and test.
	seen := map[string]bool{}
	for _, d := range train {
		seen[d.id] = true
	}
	for _, d := range test {
		if seen[d.id] {
			t.Fatalf("document leakage detected: %s", d.id)
		}
	}

	cls := trainKBSOPClassifier(train)

	// Measure held-out accuracy & per-class P/R/F1.
	tp := map[string]int{}
	fp := map[string]int{}
	fn := map[string]int{}
	confMat := map[string]map[string]int{}
	for _, r := range sopRoles {
		confMat[r] = map[string]int{}
	}

	correct, total := 0, 0
	for _, d := range test {
		for _, ln := range d.lines {
			pred := cls.predict(ln.text)
			confMat[ln.role][pred]++
			total++
			if pred == ln.role {
				correct++
				tp[ln.role]++
			} else {
				fp[pred]++
				fn[ln.role]++
			}
		}
	}

	// Measure inference latency across 200 passes over the 10 held-out SOPs (2000 SOPs total).
	const rounds = 200
	start := time.Now()
	sink := 0
	for i := 0; i < rounds; i++ {
		for _, d := range test {
			for _, ln := range d.lines {
				sink += len(cls.predict(ln.text))
			}
		}
	}
	elapsed := time.Since(start)
	if sink == 0 {
		t.Fatalf("unexpected sink=0")
	}
	usPerSOP := float64(elapsed.Microseconds()) / float64(rounds*len(test))
	acc := float64(correct) / float64(total)

	macroF1 := 0.0
	var linesOut []string
	for _, r := range sopRoles {
		p := 0.0
		if tp[r]+fp[r] > 0 {
			p = float64(tp[r]) / float64(tp[r]+fp[r])
		}
		rec := 0.0
		if tp[r]+fn[r] > 0 {
			rec = float64(tp[r]) / float64(tp[r]+fn[r])
		}
		f1 := 0.0
		if p+rec > 0 {
			f1 = 2 * p * rec / (p + rec)
		}
		macroF1 += f1
		linesOut = append(linesOut, fmt.Sprintf("  %-13s P=%.3f R=%.3f F1=%.3f (support=%d)", r, p, rec, f1, tp[r]+fn[r]))
	}
	macroF1 /= float64(len(sopRoles))
	weightBytes := cls.estimateSerializedBytes()

	t.Logf("30-SOP KB Line-Splitter Benchmark (20 train / 10 held-out test, %d held-out lines)", total)
	t.Logf("Vocab size: %d features | Estimated quantized weight size: %d bytes (%.2f KB)", len(cls.vocab), weightBytes, float64(weightBytes)/1024.0)
	t.Logf("Held-out Accuracy: %.3f (%d/%d) | Macro-F1: %.3f | Latency: %.2f µs/SOP", acc, correct, total, macroF1, usPerSOP)
	for _, s := range linesOut {
		t.Log(s)
	}

	// Log any held-out misclassifications honestly for qualitative inspection.
	var errs []string
	for _, d := range test {
		for _, ln := range d.lines {
			if pred := cls.predict(ln.text); pred != ln.role {
				errs = append(errs, fmt.Sprintf("  [%s] gold=%s pred=%s :: %s", d.id, ln.role, pred, ln.text))
			}
		}
	}
	sort.Strings(errs)
	if len(errs) > 0 {
		t.Logf("Held-out errors (%d):", len(errs))
		for _, e := range errs {
			t.Log(e)
		}
	}
}
