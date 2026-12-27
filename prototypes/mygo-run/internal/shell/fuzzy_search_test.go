package shell

import (
	"slices"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/vault"
)

func TestPinyinTableFullBiomedicalAndPolyphoneCoverage(t *testing.T) {
	// Verify full BMP CJK coverage (>= 20,000 Hanzi mapped).
	mapped := 0
	for r := rune(pinyinRangeStart); r <= rune(pinyinRangeEnd); r++ {
		if len(PinyinForRune(r)) > 0 {
			mapped++
		}
	}
	if mapped < 20000 {
		t.Fatalf("expected >= 20000 mapped CJK runes, got %d", mapped)
	}

	// Verify ZERO missing chars across all required biomedical & daily vocabulary.
	vocab := []string{
		"生物膜", "水凝胶", "创面", "巨噬细胞", "免疫", "荧光", "探针", "蛋白",
		"转录", "微流控", "结晶紫", "细胞活力", "文献调研", "糖尿病", "动物房",
		"储藏室", "核查", "复盘", "归档", "标定", "漂白", "胶原", "极化",
		"流式", "光热", "抑菌",
	}
	for _, word := range vocab {
		for _, r := range word {
			if reads := PinyinForRune(r); len(reads) == 0 {
				t.Fatalf("missing pinyin mapping for %q in %q (U+%04X)", string(r), word, r)
			}
		}
	}

	// Verify required polyphones carry every expected reading.
	wantPoly := map[rune][]string{
		'重': {"chong", "zhong"},
		'长': {"chang", "zhang"},
		'血': {"xue", "xie"},
		'率': {"lv", "lu", "shuai"},
		'调': {"tiao", "diao"},
		'降': {"jiang", "xiang"},
		'行': {"xing", "hang"},
		'弹': {"tan", "dan"},
		'差': {"cha", "chai"},
		'数': {"shu"},
		'模': {"mo", "mu"},
		'干': {"gan"},
		'粘': {"nian", "zhan"},
		'菌': {"jun"},
		'度': {"du", "duo"},
		'解': {"jie", "xie"},
		'传': {"chuan", "zhuan"},
		'参': {"can", "shen"},
		'藏': {"cang", "zang"},
		'量': {"liang"},
		'载': {"zai"},
	}
	for r, wantReads := range wantPoly {
		got := PinyinForRune(r)
		for _, w := range wantReads {
			if !slices.Contains(got, w) {
				t.Fatalf("polyphone %q readings=%v, missing %q", string(r), got, w)
			}
		}
	}
}

func TestFuzzyMatchCJKFullInitialsMixedSpacedAndPolyphones(t *testing.T) {
	mustMatch := [][2]string{
		// Full pinyin
		{"生物膜", "shengwumo"},
		{"水凝胶", "shuiningjiao"},
		{"巨噬细胞极化", "jushixibao"},
		{"结晶紫染色", "jiejingzi"},
		{"文献调研笔记", "wenxiandiaoyan"},
		{"糖尿病创面模型", "tangniaobing"},
		{"储藏室试剂", "chucangshi"},
		{"微流控芯片", "weiliukong"},
		{"光热抑菌实验", "guangreyijun"},
		{"免疫荧光探针", "mianyiyingguang"},
		// Initials
		{"生物膜", "swm"},
		{"水凝胶", "snj"},
		{"巨噬细胞", "jsxb"},
		{"细胞活力测定", "xbhl"},
		{"动物房笼卡", "dwf"},
		{"储藏室", "ccs"},
		{"文献调研", "wxdy"},
		{"漂白核查复盘归档", "pbhcfpgd"},
		// Mixed syllable-prefix
		{"生物膜", "shengwm"},
		{"生物膜", "swmo"},
		{"水凝胶", "shuinj"},
		{"细胞活力", "xib"},
		{"细胞活力", "xiba"},
		{"创面愈合", "chuangm"},
		{"创面愈合", "chm"},
		{"巨噬细胞", "jushixb"},
		{"胶原蛋白", "jiaoydb"},
		{"转录组分析", "zhuanlz"},
		{"流式细胞术", "liushxb"},
		// Spaced syllables & multi-term AND
		{"生物膜", "sheng wu mo"},
		{"MRSA_生物膜_D7.md", "mrsa swm"},
		{"生物膜_OD450.csv", "swm csv"},
		{"ExoGel-DM 糖尿病水凝胶创面.md", "exogel shuinj cm"},
		// Polyphones
		{"重复实验记录", "chongfu"},
		{"样品重量核查", "zhongliang"},
		{"文献调研", "diaoyan"},
		{"参数调节", "tiaojie"},
		{"抑菌率标定", "yijunlv"},
		{"抑菌率标定", "yijunlu"},
		{"率先完成", "shuaixian"},
		{"水凝胶粘度测定", "niandu"},
		{"水凝胶粘度测定", "zhandu"},
		{"储藏室", "chucang"},
		{"小鼠肝脏切片", "ganzang"},
		{"细胞生长曲线", "shengzhang"},
		{"波长扫描", "bochang"},
		{"弹性模量", "tanxing"},
		{"校准曲线", "jiaozhun"},
		{"壳聚糖水凝胶", "kejutang"},
		{"壳聚糖水凝胶", "qiaojutang"},
		// Negation
		{"MRSA_生物膜_正式.md", "mrsa swm !draft"},
	}

	for _, tc := range mustMatch {
		sc, ok := FuzzyMatch(tc[0], tc[1])
		if !ok {
			t.Errorf("FuzzyMatch(%q, %q) = (0, false), want match", tc[0], tc[1])
		} else if sc < FuzzyTierPinyinInitials {
			t.Errorf("FuzzyMatch(%q, %q) score=%d unexpectedly low", tc[0], tc[1], sc)
		}
	}

	// Syllable anchoring & negation must reject false hits.
	mustReject := [][2]string{
		{"水凝胶", "ing"},        // middle of "ning" is NOT a syllable start
		{"细胞活力", "ao"},        // middle of "bao" is NOT a syllable start
		{"生物膜", "eng"},        // middle of "sheng" is NOT a syllable start
		{"MRSA_生物膜_draft.md", "mrsa !draft"},
		{"生物膜_OD450.csv", "swm !csv"},
		{"创面愈合", "cat"},
	}
	for _, tc := range mustReject {
		if sc, ok := FuzzyMatch(tc[0], tc[1]); ok {
			t.Errorf("FuzzyMatch(%q, %q) = (%d, true), want false", tc[0], tc[1], sc)
		}
	}

	// Spaced syllables should rank in-order match higher than reversed order.
	scOrder, ok1 := FuzzyMatch("生物膜", "sheng wu mo")
	scRev, ok2 := FuzzyMatch("膜物生", "sheng wu mo")
	if !ok1 || !ok2 || scOrder <= scRev {
		t.Fatalf("expected in-order '生物膜' (%d, %v) > reversed '膜物生' (%d, %v) for 'sheng wu mo'", scOrder, ok1, scRev, ok2)
	}
}

func TestFuzzyMatchTieredRanking(t *testing.T) {
	// 1. Literal exact/prefix/substring > Literal fzf fuzzy > Pinyin full > Pinyin mixed > Pinyin initials.
	scExact, okExact := FuzzyMatch("table", "table")
	scPrefix, okPrefix := FuzzyMatch("table_summary.csv", "table")
	scSub, okSub := FuzzyMatch("od450_table_raw.csv", "table")
	scFuzzy, okFuzzy := FuzzyMatch("total_assay_bio_log_exp.csv", "table")
	scPyMixed, okPyMixed := FuzzyMatch("他把蓝耳.md", "table")
	if !okExact || !okPrefix || !okSub || !okFuzzy {
		t.Fatalf("expected all literal candidates to match: exact=%v prefix=%v sub=%v fuzzy=%v", okExact, okPrefix, okSub, okFuzzy)
	}
	if !(scExact > scPrefix && scPrefix > scSub && scSub > scFuzzy) {
		t.Fatalf("literal tier order broken: exact=%d prefix=%d sub=%d fuzzy=%d", scExact, scPrefix, scSub, scFuzzy)
	}
	if okPyMixed && scFuzzy <= scPyMixed {
		t.Fatalf("expected literal fzf fuzzy (%d) > accidental pinyin hit (%d)", scFuzzy, scPyMixed)
	}

	// 2. Pinyin full > Pinyin mixed > Pinyin initials on the same Chinese term.
	scFull, okF := FuzzyMatch("生物膜", "shengwumo")
	scMixed, okM := FuzzyMatch("生物膜", "shengwm")
	scInit, okI := FuzzyMatch("生物膜", "swm")
	if !okF || !okM || !okI {
		t.Fatalf("expected pinyin matches: full=%v mixed=%v init=%v", okF, okM, okI)
	}
	if !(scFull > scMixed && scMixed > scInit) {
		t.Fatalf("pinyin tier order broken: full=%d mixed=%d init=%d", scFull, scMixed, scInit)
	}

	// 3. Literal exact 'swm' strictly beats pinyin initials '生物膜'.
	scLitSWM, okL := FuzzyMatch("swm_assay.csv", "swm")
	if !okL || scLitSWM <= scInit {
		t.Fatalf("expected literal 'swm_assay.csv' (%d) > pinyin initials '生物膜' (%d)", scLitSWM, scInit)
	}

	// 4. fzf-v2 word boundary bonus beats mid-word fuzzy scatter, and shorter candidate wins ties.
	scBound, okB := FuzzyMatch("Western_Blot_Run", "wb")
	scMid, okMid := FuzzyMatch("axwxxxbyyy", "wb")
	if !okB || !okMid || scBound <= scMid {
		t.Fatalf("expected word-boundary fzf match (%d) > mid-word match (%d)", scBound, scMid)
	}
	scShort, _ := FuzzyMatch("MRSA.md", "mrsa")
	scLong, _ := FuzzyMatch("MRSA_long_project_biofilm_experiment_2026.md", "mrsa")
	if scShort <= scLong {
		t.Fatalf("expected shorter candidate (%d) > longer candidate (%d)", scShort, scLong)
	}
}

func TestFileTreeFilterPreventsExtensionPinyinFalsePositiveAndSupportsNegation(t *testing.T) {
	nodeBiofilm := &vault.TreeNode{
		Name:    "MRSA_生物膜_D7.md",
		RelPath: "ExoGel-DM/MRSA_生物膜_D7.md",
		Entry:   &vault.FileEntry{Title: "MRSA 生物膜 D7", Tags: []string{"抗菌", "生物膜"}},
	}
	nodeWaterDoc := &vault.TreeNode{
		Name:    "水文.md",
		RelPath: "Notes/水文.md",
		Entry:   &vault.FileEntry{Title: "水文"},
	}
	nodeCSV := &vault.TreeNode{
		Name:    "生物膜_OD450.csv",
		RelPath: "ExoGel-DM/data/生物膜_OD450.csv",
	}

	// "swm" must match 生物膜 notes & CSV, NOT 水文.md (must not borrow 'm' from ".md"!).
	if !MatchesTreeFilter(nodeBiofilm, "swm", nil) {
		t.Fatalf("expected 'swm' to match 生物膜 note")
	}
	if MatchesTreeFilter(nodeWaterDoc, "swm", nil) {
		t.Fatalf("false positive: 'swm' must NOT match '水文.md' via '.md' extension")
	}
	if !MatchesTreeFilter(nodeBiofilm, "mrsa shengwm", nil) {
		t.Fatalf("expected multi-term 'mrsa shengwm' to match MRSA 生物膜 D7")
	}
	if !MatchesTreeFilter(nodeCSV, "swm ext:csv", nil) || MatchesTreeFilter(nodeBiofilm, "swm ext:csv", nil) {
		t.Fatalf("expected 'swm ext:csv' to match only CSV biofilm file")
	}
	if !MatchesTreeFilter(nodeBiofilm, "swm !ext:csv", nil) || MatchesTreeFilter(nodeCSV, "swm !ext:csv", nil) {
		t.Fatalf("expected 'swm !ext:csv' negation to exclude CSV")
	}
	if !MatchesTreeFilter(nodeBiofilm, "#kangjun", nil) {
		t.Fatalf("expected pinyin #tag '#kangjun' to match tag '抗菌'")
	}
	if MatchesTreeFilter(nodeBiofilm, "swm !mrsa", nil) {
		t.Fatalf("expected '!mrsa' to negate MRSA 生物膜 D7")
	}
}

func TestCommandPalettePinyinFuzzyAndNegation(t *testing.T) {
	sh := &Shell{
		TodayDate: "2026-12-27",
		Experiments: []ExperimentItem{
			{ID: "e-swm", FilePath: "ExoGel/生物膜测定.md", Folder: "ExoGel", Title: "MRSA 生物膜结晶紫定量", Date: "2026-12-27", Stage: StageReady},
			{ID: "e-gel", FilePath: "ExoGel/水凝胶合成.md", Folder: "ExoGel", Title: "光热响应水凝胶创面愈合", Date: "2026-12-26", Stage: StageReady},
			{ID: "e-draft", FilePath: "ExoGel/生物膜草稿.md", Folder: "ExoGel", Title: "生物膜方案草稿", Date: "2026-12-25", Stage: StageDraft},
		},
		PantryItems: []QuickPantryItem{
			{ID: "p-fbs", Name: "Gibco 胎牛血清 FBS", Location: "-20℃-A2", Status: "opened", CatalogNumber: "10099-141"},
			{ID: "p-cv", Name: "结晶紫染液 0.1%", Location: "RT-B1", Status: "unopened", CatalogNumber: "C0121"},
		},
		PaletteCages: []PaletteCageItem{
			{ID: "c-dm", Code: "DM-01", Strain: "BKS-db/db", Species: "糖尿病小鼠", Count: 6, Location: "IVC-3"},
		},
	}

	// 1. Ctrl+O files: full pinyin, mixed pinyin, initials, multi-term, and negation.
	sh.PaletteMode = "files"
	// Prefix-starting shorter title "生物膜方案草稿" ranks #1 and "MRSA 生物膜结晶紫定量" ranks #2.
	for _, q := range []string{"shengwumo", "shengwm", "swmo", "swm"} {
		sh.PaletteQuery = q
		hits := sh.buildPaletteEntries()
		if len(hits) != 2 || hits[0].key != "exp-e-draft" || hits[1].key != "exp-e-swm" {
			t.Fatalf("files query %q: want [exp-e-draft, exp-e-swm], got %+v", q, hits)
		}
	}
	for _, q := range []string{"mrsa swm", "mrsa jiejingzi", "jiejingz"} {
		sh.PaletteQuery = q
		hits := sh.buildPaletteEntries()
		if len(hits) != 1 || hits[0].key != "exp-e-swm" {
			t.Fatalf("files query %q: want only exp-e-swm, got %+v", q, hits)
		}
	}
	sh.PaletteQuery = "shuinj chuangm"
	if hits := sh.buildPaletteEntries(); len(hits) != 1 || hits[0].key != "exp-e-gel" {
		t.Fatalf("files query 'shuinj chuangm': want only exp-e-gel, got %+v", hits)
	}
	sh.PaletteQuery = "swm !caogao"
	if hits := sh.buildPaletteEntries(); len(hits) != 1 || hits[0].key != "exp-e-swm" {
		t.Fatalf("files query 'swm !caogao': want draft excluded leaving exp-e-swm, got %+v", hits)
	}

	// 2. Ctrl+O pantry & vivarium: pinyin search works on reagents and cages.
	sh.PaletteMode = "pantry"
	sh.PaletteQuery = "tainiu"
	if hits := sh.buildPaletteEntries(); len(hits) != 1 || hits[0].key != "pan-p-fbs" {
		t.Fatalf("pantry query 'tainiu': want pan-p-fbs, got %+v", hits)
	}
	sh.PaletteQuery = "jjz"
	if hits := sh.buildPaletteEntries(); len(hits) != 1 || hits[0].key != "pan-p-cv" {
		t.Fatalf("pantry query 'jjz': want pan-p-cv, got %+v", hits)
	}

	sh.PaletteMode = "vivarium"
	sh.PaletteQuery = "tangnb xs"
	if hits := sh.buildPaletteEntries(); len(hits) != 1 || hits[0].key != "cage-c-dm" {
		t.Fatalf("vivarium query 'tangnb xs': want cage-c-dm, got %+v", hits)
	}

	// 3. Ctrl+P commands: pinyin works on command titles (e.g. daochu -> 导出…, zhuti -> 切换外观主题…).
	sh.PaletteMode = "commands"
	sh.PaletteQuery = "daochu"
	hits := sh.buildPaletteEntries()
	if len(hits) == 0 || !strings.Contains(hits[0].title, "导出") {
		t.Fatalf("commands query 'daochu': want 导出 command first, got %+v", hits)
	}
	sh.PaletteQuery = "xinjian"
	hits = sh.buildPaletteEntries()
	if len(hits) == 0 || hits[0].key != "cmd-new" {
		t.Fatalf("commands query 'xinjian': want cmd-new first, got %+v", hits)
	}
}

func TestFuzzyMatchSWMRanksBiofilmChineseAboveEnglishScatter(t *testing.T) {
	cnTitle := "02 MRSA 生物膜清除与结晶紫/CFU 测定"
	enTitle := "NIR-Responsive GelMA-AgNP/NO Hydrogel Eradicates Mature MRSA Biofilms"

	scCN, okCN := FuzzyMatch(cnTitle, "swm")
	if !okCN {
		t.Fatalf("expected 'swm' to match %q via pinyin initials", cnTitle)
	}
	if scEN, okEN := FuzzyMatch(enTitle, "swm"); okEN && scCN <= scEN {
		t.Fatalf("expected Chinese biofilm title (%d) strictly > English loose scatter (%d)", scCN, scEN)
	}

	sh := &Shell{
		TodayDate: "2026-12-27",
		Experiments: []ExperimentItem{
			{ID: "en-lit", FilePath: "Lit/biofilm_review.md", Folder: "Lit", Title: enTitle, Date: "2026-12-26", Stage: StageDraft},
			{ID: "cn-exp", FilePath: "ExoGel/02_mrsa_biofilm.md", Folder: "ExoGel", Title: cnTitle, Date: "2026-12-27", Stage: StageReady},
		},
	}
	sh.PaletteMode = "files"
	sh.PaletteQuery = "swm"
	hits := sh.buildPaletteEntries()
	if len(hits) == 0 || hits[0].key != "exp-cn-exp" {
		t.Fatalf("expected 'swm' in Ctrl+O to rank %q first, got %+v", cnTitle, hits)
	}
}

func TestCommandPaletteDataRevisionInvalidatesMiddleItemEdit(t *testing.T) {
	sh := &Shell{
		TodayDate: "2026-12-27",
		Experiments: []ExperimentItem{
			{ID: "e1", FilePath: "A/1.md", Title: "Alpha", Date: "2026-12-25"},
			{ID: "e2", FilePath: "A/2.md", Title: "MiddleOld", Date: "2026-12-26"},
			{ID: "e3", FilePath: "A/3.md", Title: "Omega", Date: "2026-12-27"},
		},
		PantryItems: []QuickPantryItem{
			{ID: "p1", Name: "PBS", Location: "RT-A1", Status: "opened"},
			{ID: "p2", Name: "OldReagent", Location: "-20-B1", Status: "opened"},
			{ID: "p3", Name: "DMEM", Location: "4C-C1", Status: "opened"},
		},
	}
	sh.PaletteMode = ""
	sh.PaletteQuery = "MiddleNew"
	if hits := sh.buildPaletteEntries(); len(hits) != 0 {
		t.Fatalf("expected 0 hits before edit, got %+v", hits)
	}

	// Mutate middle experiment and middle reagent in-place (counts and first/last unchanged) and bump DataRevision.
	sh.Experiments[1].Title = "MiddleNew"
	sh.PantryItems[1].Name = "RenamedReagent"
	sh.DataRevision++

	if hits := sh.buildPaletteEntries(); len(hits) != 1 || hits[0].key != "exp-e2" {
		t.Fatalf("expected DataRevision bump to refresh edited middle experiment, got %+v", hits)
	}
	sh.PaletteQuery = "RenamedReagent"
	if hits := sh.buildPaletteEntries(); len(hits) != 1 || hits[0].key != "pan-p2" {
		t.Fatalf("expected DataRevision bump to refresh edited middle reagent, got %+v", hits)
	}
}

