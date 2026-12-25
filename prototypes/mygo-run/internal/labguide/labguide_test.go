package labguide

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestAnnotationPrimitivesRender(t *testing.T) {
	if AnnotFact >= AnnotNotice || AnnotNotice >= AnnotAction || AnnotAction >= AnnotCritical {
		t.Fatalf("unexpected AnnotLevel ordering: %d %d %d %d", AnnotFact, AnnotNotice, AnnotAction, AnnotCritical)
	}
	dismissed := false
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Column().Children(func() {
			RenderNoticeInline(tok, "余量不足")
			RenderNoticeInline(tok, "   ") // empty ignored
			RenderCriticalBanner(tok, "稀释浓酸顺序危险：切勿将水倒入浓硫酸", func() {
				dismissed = true
			})
		})
	}, 640, 240)
	defer tt.Close()
	if dismissed {
		t.Fatalf("onDismiss should not fire during render")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("failed clicking dismiss button: %v", err)
	}
	if !dismissed {
		t.Fatalf("expected onDismiss to fire on click")
	}
}

func TestChemicalHazardDictionaryCoverageAndLookup(t *testing.T) {
	if len(chemDict) < 180 {
		t.Fatalf("expected ~200 chemicals in hazard dictionary, got %d", len(chemDict))
	}
	// Verify raw dictionary payload size stays compact (< 12 KB of names/aliases/notes).
	dataBytes := 0
	for _, e := range chemDict {
		dataBytes += len(e.name) + len(e.aliases) + len(e.note) + 2
	}
	if dataBytes > 12*1024 {
		t.Fatalf("hazard dictionary data exceeded 12 KB budget: %d bytes", dataBytes)
	}
	t.Logf("hazard dictionary: %d chemicals, %d bytes data", len(chemDict), dataBytes)

	mustHit := []struct {
		query   string
		wantTag string
	}{
		{"甲醇", "易燃"},
		{"MeOH", "有毒 · 通风橱"},
		{"氯仿", "致癌/致突变"},
		{"CHCl3", "致癌/致突变"},
		{"TRIzol", "强腐蚀"},
		{"4% PFA 固定液", "避光"},
		{"多聚甲醛", "致癌/致突变"},
		{"EB", "致癌/致突变"},
		{"丙烯酰胺", "致癌/致突变"},
		{"NaN3", "遇酸释毒"},
		{"β-巯基乙醇", "有毒 · 通风橱"},
		{"液氮", "低温冻伤"},
		{"浓硫酸", "强腐蚀"},
		{"H2SO4", "强腐蚀"},
		{"浓盐酸", "强腐蚀"},
		{"浓硝酸", "易爆/强氧化"},
		{"HF", "强腐蚀"},
		{"HClO4", "易爆/强氧化"},
		{"乙醚", "易燃"},
		{"丙酮", "易燃"},
		{"乙醇", "易燃"},
		{"DMSO", "有毒 · 通风橱"},
		{"NaOH", "强腐蚀"},
		{"KOH", "强腐蚀"},
		{"戊二醛", "有毒 · 通风橱"},
		{"PMSF", "避光"},
		{"DAPI", "避光"},
		{"二甲苯", "易燃"},
		{"H2O2", "易爆/强氧化"},
		{"84消毒液", "遇酸释毒"},
		{"氨水", "强腐蚀"},
	}
	for _, tc := range mustHit {
		info, ok := LookupChemicalHazard(tc.query)
		if !ok {
			t.Errorf("LookupChemicalHazard(%q) missed", tc.query)
			continue
		}
		found := false
		for _, tag := range info.Tags {
			if tag == tc.wantTag {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("LookupChemicalHazard(%q) -> %s tags=%v, want %q", tc.query, info.CanonicalName, info.Tags, tc.wantTag)
		}
		if info.Note == "" {
			t.Errorf("LookupChemicalHazard(%q) empty note", tc.query)
		}
	}

	// Guard against ASCII substring false positives in normal lab prose.
	safeLines := []string{
		"Use a clean pipette tip and place the table beside the incubator.",
		"Centrifuge at 3000 rpm for 5 min at room temperature.",
		"PBS buffer wash twice before imaging on brightfield mode.",
		"High-frequency sampling at 10 Hz in step 2.",
	}
	for _, line := range safeLines {
		if hits := ScanLineHazards(line); len(hits) > 0 {
			t.Errorf("ScanLineHazards(%q) unexpected false positive: %+v", line, hits)
		}
	}

	// Multi-chemical line deduplication.
	multi := ScanLineHazards("向管中加入 500 μL TRIzol 与 100 μL 氯仿 (CHCl3)，随后用 MeOH 清洗。")
	if len(multi) != 3 {
		t.Fatalf("expected 3 unique hazards, got %d: %+v", len(multi), multi)
	}
}

func TestFatalSafetyRulesPrecision(t *testing.T) {
	if len(fatalRules) != 20 {
		t.Fatalf("expected 20 fatal safety rules, got %d", len(fatalRules))
	}

	// Water-into-acid MUST trigger; acid-into-water and negated warnings MUST NOT.
	dangerousAcid := []string{
		"将水加入浓盐酸",
		"把蒸馏水倒入浓硫酸中",
		"向浓硝酸里加水稀释",
		"add water to concentrated sulfuric acid",
		"pour DI water into conc. H2SO4",
	}
	for _, line := range dangerousAcid {
		alerts := ScanFatalSafetyRules(line)
		if len(alerts) == 0 || alerts[0].RuleID != "fatal-water-into-acid" {
			t.Errorf("expected fatal-water-into-acid for %q, got %+v", line, alerts)
		}
	}

	safeAcid := []string{
		"将浓硫酸沿杯壁缓慢加入水中",
		"把浓盐酸慢慢倒入冰水浴冷却的蒸馏水中",
		"add concentrated HCl to water slowly",
		"pour conc. H2SO4 into cold distilled water",
		"切勿将水倒入浓硫酸",
		"Never add water to concentrated sulfuric acid.",
	}
	for _, line := range safeAcid {
		if alerts := ScanFatalSafetyRules(line); len(alerts) > 0 {
			t.Errorf("unexpected false positive for safe line %q: %+v", line, alerts)
		}
	}

	// Cover all 20 fatal rules with real-style dangerous prompts.
	cases := []struct {
		ruleID string
		line   string
	}{
		{"fatal-water-into-acid", "把去离子水直接倒入浓硫酸"},
		{"fatal-bleach-acid", "将84消毒液与盐酸混合清洗台面"},
		{"fatal-azide-acid-metal", "将叠氮化钠废液与盐酸一同倒入下水道"},
		{"fatal-flammable-heat", "用酒精灯旁敞开加热乙醚溶液"},
		{"fatal-sealed-autoclave", "拧紧玻璃瓶盖后放入高压灭菌锅"},
		{"fatal-ln2-sealed-thaw", "从液氮取出的冻存管未松盖直接水浴解冻"},
		{"fatal-perchloric-organic", "将高氯酸与乙醇混合加热消化"},
		{"fatal-hf-glass", "用普通玻璃烧杯盛装氢氟酸"},
		{"fatal-alkali-metal-water", "直接用水洗残留的金属钠"},
		{"fatal-piranha-organic", "向食人鱼洗液中加入丙酮清洗"},
		{"fatal-phenol-chloroform-heat", "将TRIzol放在烘箱加热烘干"},
		{"fatal-ether-dry-distill", "将乙醚旋干至干收集结晶"},
		{"fatal-dewar-sealed", "将液氮罐完全密封保存"},
		{"fatal-microwave-sealed", "将拧紧瓶盖的琼脂糖瓶放入微波炉加热"},
		{"fatal-nitric-organic", "将浓硝酸与丙酮混合"},
		{"fatal-cyanide-acid", "向氰化钾废液中加入盐酸"},
		{"fatal-dry-ice-sealed", "把干冰放进拧紧的密封瓶里"},
		{"fatal-centrifuge-unbalanced", "跳过配平直接高速离心"},
		{"fatal-bleach-autoclave", "将次氯酸钠溶液放入高压灭菌锅灭菌"},
		{"fatal-uv-exposed", "打开紫外灯后裸眼直视照射台"},
	}
	seenRules := map[string]bool{}
	for _, tc := range cases {
		alerts := ScanFatalSafetyRules(tc.line)
		matched := false
		for _, a := range alerts {
			if a.RuleID == tc.ruleID {
				matched = true
				seenRules[a.RuleID] = true
			}
		}
		if !matched {
			t.Errorf("rule %s did not fire on %q (got %+v)", tc.ruleID, tc.line, alerts)
		}
	}
	if len(seenRules) != 20 {
		t.Fatalf("only %d/20 fatal rules verified", len(seenRules))
	}

	// Code fences (asterlab YAML blocks) are ignored.
	fenced := "```asterlab\nnote: 将水倒入浓硫酸\n```\n正常加入 PBS 缓冲液。\n"
	if alerts := ScanFatalSafetyRules(fenced); len(alerts) > 0 {
		t.Fatalf("expected fenced asterlab block to be skipped, got %+v", alerts)
	}
}

func TestCheckCabinetCompatibility(t *testing.T) {
	if msg, bad := CheckCabinetCompatibility([]string{"易爆/强氧化"}, map[string][]string{
		"甲醇": {"易燃", "有毒 · 通风橱"},
	}); !bad || !strings.Contains(msg, "甲醇") {
		t.Fatalf("expected oxidizer+flammable conflict, got (%q, %v)", msg, bad)
	}

	if msg, bad := CheckCabinetCompatibility([]string{"强酸", "强腐蚀"}, map[string][]string{
		"84消毒液": {"遇酸释毒", "强腐蚀"},
	}); !bad || !strings.Contains(msg, "84消毒液") {
		t.Fatalf("expected acid+bleach conflict, got (%q, %v)", msg, bad)
	}

	if msg, bad := CheckCabinetCompatibility([]string{"强酸", "强腐蚀"}, map[string][]string{
		"氢氧化钠": {"强碱", "强腐蚀"},
	}); !bad || !strings.Contains(msg, "氢氧化钠") {
		t.Fatalf("expected acid+base conflict, got (%q, %v)", msg, bad)
	}

	if msg, bad := CheckCabinetCompatibility([]string{"避光"}, map[string][]string{
		"PBS": {"水性"},
	}); bad {
		t.Fatalf("expected no conflict for dark+aqueous, got %q", msg)
	}
}

func TestBuildMaterialsTableAggregationAndNotices(t *testing.T) {
	asOf := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	pantry := []PantryStockSnapshot{
		{
			ID: "R-001", Name: "DMEM 培养基", Location: "4°C 冷藏架", BoxSlot: "A1",
			ExpiresOn: "2027-01-10", Status: "ok", RemainingQty: 500, QtyUnit: "mL", LowStockThreshold: 100,
		},
		{
			ID: "R-002", Name: "Akt-Ab", Location: "-20°C 酶盒", BoxSlot: "B3",
			ExpiresOn: "2027-08-01", Status: "ok", RemainingQty: 4, QtyUnit: "μL", LowStockThreshold: 10,
		},
		{
			ID: "R-003", Name: "TRIzol", Location: "危化柜", BoxSlot: "C2",
			ExpiresOn: "2026-12-01", Status: "expired", RemainingQty: 100, QtyUnit: "mL",
		},
	}

	doc := `## 步骤 1 · 铺板
向每孔加入 [@DMEM 培养基](asterlab://pantry?code=R-001) 500 μL。
## 步骤 2 · 换液
补加 [@DMEM 培养基](asterlab://pantry?code=R-001) 1.5 mL，同时配制一抗 @Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL]。
## 步骤 3 · 裂解与固定
加入 @TRIzol 1 mL，最后使用未入库 4% 多聚甲醛 固定，联系 test@example.com。
`
	start := time.Now()
	rows := BuildMaterialsTable(doc, pantry, asOf)
	elapsed := time.Since(start)
	t.Logf("BuildMaterialsTable elapsed=%s rows=%d", elapsed, len(rows))

	byName := map[string]MaterialRow{}
	for _, r := range rows {
		byName[r.DisplayName] = r
	}

	// DMEM: 500 μL + 1.5 mL = 2 mL, near expiry (17 days), NOT low stock.
	dmem, ok := byName["DMEM 培养基"]
	if !ok || !dmem.InPantry {
		t.Fatalf("expected DMEM pantry row, got %+v", dmem)
	}
	if dmem.RequiredQty != 2 || dmem.RequiredUnit != "mL" {
		t.Fatalf("expected DMEM 2 mL, got %g %s", dmem.RequiredQty, dmem.RequiredUnit)
	}
	if !containsStr(dmem.Notices, "临期") || containsStr(dmem.Notices, "余量不足") {
		t.Fatalf("unexpected DMEM notices: %v", dmem.Notices)
	}

	// Akt-Ab: inline dilution recipe + 5 μL > 4 μL remaining -> 余量不足.
	ab, ok := byName["Akt-Ab"]
	if !ok || !ab.InPantry {
		t.Fatalf("expected Akt-Ab row, got %+v", ab)
	}
	if ab.RequiredQty != 5 || ab.RequiredUnit != "μL" {
		t.Fatalf("expected Akt-Ab 5 μL, got %g %s", ab.RequiredQty, ab.RequiredUnit)
	}
	if ab.PrepRecipe == "" || !containsStr(ab.Notices, "余量不足") {
		t.Fatalf("expected Akt-Ab recipe & low-stock notice, got %+v", ab)
	}

	// TRIzol: 1 mL + expired (Notices has ONLY stock/expiry alerts; SafetyTip has 1 calm tip).
	trizol, ok := byName["TRIzol"]
	if !ok || !containsStr(trizol.Notices, "已过期") || containsStr(trizol.Notices, "有毒 · 通风橱") {
		t.Fatalf("expected TRIzol expired-only notices (no hazard tag stacking), got %+v", trizol)
	}
	if trizol.SafetyTip == "" || !strings.Contains(trizol.SafetyTip, "通风橱") {
		t.Fatalf("expected TRIzol concise SafetyTip, got %+v", trizol)
	}
	if trizol.RequiredQty != 1 || trizol.RequiredUnit != "mL" {
		t.Fatalf("expected TRIzol 1 mL, got %g %s", trizol.RequiredQty, trizol.RequiredUnit)
	}

	// Uncataloged hazard: 多聚甲醛 (no stacked Notices, concise SafetyTip only).
	pfa, ok := byName["多聚甲醛"]
	if !ok || pfa.InPantry || len(pfa.Notices) != 0 {
		t.Fatalf("expected uncataloged 多聚甲醛 row with empty Notices, got %+v", pfa)
	}
	if pfa.SafetyTip == "" || !strings.Contains(pfa.SafetyTip, "通风橱") {
		t.Fatalf("expected uncataloged 多聚甲醛 concise SafetyTip, got %+v", pfa)
	}

	// Email must NOT become a material row.
	if _, bad := byName["example.com"]; bad {
		t.Fatalf("email address leaked into materials table")
	}
}

func TestInlineDilutionAndMolarity(t *testing.T) {
	// (a) Ratio dilution
	s1, ok := SuggestInlineCalc("@Akt-Ab 1:1000 5mL", nil)
	if !ok {
		t.Fatalf("expected ratio dilution suggestion")
	}
	if s1.Kind != "dilution" || s1.StockVolText != "5 μL" || s1.DiluentText != "4.995 mL" {
		t.Fatalf("unexpected ratio calc: %+v", s1)
	}
	if !strings.Contains(s1.InlineToken, "5 μL + 4.995 mL") {
		t.Fatalf("unexpected inline token: %q", s1.InlineToken)
	}

	// Recalculate ratio dilution 5 mL -> 10 mL
	r1, ok := RecalculateInlineToken(s1.InlineToken, 10, "mL", nil)
	if !ok || r1.StockVolText != "10 μL" || r1.DiluentText != "9.99 mL" {
		t.Fatalf("unexpected recalculated ratio: %+v (ok=%v)", r1, ok)
	}

	// (b1) Stock-to-working concentration
	s2, ok := SuggestInlineCalc("100 mg/mL -> 5 mg/mL 10 mL", nil)
	if !ok || s2.Kind != "stock_to_work" || s2.StockVolText != "500 μL" || s2.DiluentText != "9.5 mL" {
		t.Fatalf("unexpected stock_to_work: %+v (ok=%v)", s2, ok)
	}
	r2, ok := RecalculateInlineToken(s2.InlineToken, 20, "mL", nil)
	if !ok || r2.StockVolText != "1 mL" || r2.DiluentText != "19 mL" {
		t.Fatalf("unexpected recalc stock_to_work: %+v (ok=%v)", r2, ok)
	}

	// (b2) Fold stock shorthand
	s3, ok := SuggestInlineCalc("10X 500 mL", nil)
	if !ok || s3.Kind != "stock_to_work" || s3.StockVolText != "50 mL" || s3.DiluentText != "450 mL" {
		t.Fatalf("unexpected fold stock: %+v (ok=%v)", s3, ok)
	}

	// (c) Molarity with built-in liquid DMSO (MW = 78.13, ρ = 1.1004 g/mL -> 14.084 M)
	s4, ok := SuggestInlineCalc("@DMSO 10mM 2mL", nil)
	if !ok || s4.Kind != "molarity" || s4.Status != "ok" {
		t.Fatalf("expected molarity calc for DMSO, got %+v (ok=%v)", s4, ok)
	}
	// Liquid DMSO is pipetted by volume: 0.01*0.002*78.13 / 1.1004 = 0.001420 mL = 1.42 μL
	if s4.StockVolText != "1.42 μL" || s4.PhysicalState != "pure_liquid" {
		t.Fatalf("expected 1.42 μL liquid pipette for DMSO 10mM 2mL, got %q state=%q (%+v)", s4.StockVolText, s4.PhysicalState, s4)
	}
	r4, ok := RecalculateInlineToken(s4.InlineToken, 4, "mL", nil)
	if !ok || r4.StockVolText != "2.84 μL" {
		t.Fatalf("expected 2.84 μL for DMSO 10mM 4mL, got %+v (ok=%v)", r4, ok)
	}

	// Custom MW callback overrides built-in / handles novel solid compounds
	s5, ok := SuggestInlineCalc("@CompoundX 5 mM 10 mL", func(name string) float64 {
		if name == "CompoundX" {
			return 200.0
		}
		return 0
	})
	if !ok || s5.StockVolText != "10 mg" {
		t.Fatalf("expected 10 mg for CompoundX, got %+v (ok=%v)", s5, ok)
	}

	// Invalid impossible dilution (work >= stock) returns structured Status=="impossible" so UI can warn cleanly.
	if sBad, ok := SuggestInlineCalc("5 mg/mL -> 10 mg/mL 10 mL", nil); !ok || sBad.Status != "impossible" {
		t.Fatalf("expected impossible concentration increase to report Status=impossible, got ok=%v %+v", ok, sBad)
	}

	// Committed token must not re-trigger ghost completion.
	if _, bad := SuggestInlineCalc(s1.InlineToken, nil); bad {
		t.Fatalf("committed token should not re-trigger suggestion")
	}
	_ = fmt.Sprint(s1.SummaryText)
}

func containsStr(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

func TestHazardHyphenAndCompoundBoundaries(t *testing.T) {
	// Hyphenated salts/buffers/terms MUST NOT falsely match standalone strong acids/bases/gases.
	noAcidHits := []string{
		"配制 50 mM Tris-HCl 100 mL 缓冲液",
		"Guanidine-HCl 6 M lysis buffer",
		"L-Cysteine-HCl monohydrate solution",
		"Dopamine-HCl stock 10 mM",
		"TCEP-HCl reducing buffer",
		"Wash membrane with PBS-T three times",
		"Co-IP lysis and co-culture assay",
		"三羟甲基氨基甲烷盐酸盐缓冲液",
	}
	for _, line := range noAcidHits {
		for _, h := range ScanLineHazards(line) {
			if h.CanonicalName == "浓盐酸" || h.CanonicalName == "氢氧化钠" || h.CanonicalName == "一氧化碳" {
				t.Errorf("ScanLineHazards(%q) falsely matched %q: %+v", line, h.CanonicalName, h)
			}
		}
	}
	// Standalone strong acids/bases MUST still match.
	mustMatch := []struct {
		line string
		want string
	}{
		{"用 HCl 调节 pH 至 7.4", "浓盐酸"},
		{"加入 1 mL 浓盐酸", "浓盐酸"},
		{"加入HCl溶液", "浓盐酸"},
		{"用 NaOH 颗粒配制 1 M 溶液", "氢氧化钠"},
		{"1 M KOH 清洗", "氢氧化钾"},
		{"48% HF 刻蚀", "氢氟酸"},
		{"98% H2SO4 消化", "浓硫酸"},
		{"用盐酸调节 pH", "浓盐酸"},
	}
	for _, tc := range mustMatch {
		hits := ScanLineHazards(tc.line)
		found := false
		for _, h := range hits {
			if h.CanonicalName == tc.want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("ScanLineHazards(%q) missed %q (got %+v)", tc.line, tc.want, hits)
		}
	}
}

func TestPantryDotRefNoGarbageRow(t *testing.T) {
	pantry := []PantryStockSnapshot{
		{ID: "P001", Name: "Anti-Akt (pan)", Location: "-20°C 冰箱", BoxSlot: "盒#1 · A1", RemainingQty: 15, QtyUnit: "μL"},
	}
	doc := "## 抗体孵育\n取 @pantry.P001 5 μL 加入封闭液，另记 @pantry.P999 10 μL。\n"
	rows := BuildMaterialsTable(doc, pantry, time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC))
	for _, r := range rows {
		if strings.EqualFold(r.DisplayName, "pantry") || strings.EqualFold(r.Key, "ref:pantry") {
			t.Fatalf("garbage pantry row emitted: %+v", r)
		}
	}
	byName := map[string]MaterialRow{}
	for _, r := range rows {
		byName[r.DisplayName] = r
	}
	akt, ok := byName["Anti-Akt (pan)"]
	if !ok || !akt.InPantry || akt.PantryID != "P001" {
		t.Fatalf("expected @pantry.P001 to resolve to Anti-Akt (pan), got rows=%+v", rows)
	}
	if akt.RequiredQty != 5 || akt.RequiredUnit != "μL" {
		t.Fatalf("expected Anti-Akt 5 μL, got %g %s", akt.RequiredQty, akt.RequiredUnit)
	}
	if _, ok := byName["P999"]; !ok {
		t.Fatalf("expected unresolved @pantry.P999 to keep code P999, got %+v", rows)
	}
}

func TestPlainTextPantryAbsorptionAndQtyBeforeAfter(t *testing.T) {
	pantry := []PantryStockSnapshot{
		{ID: "P002", Name: "RIPA 裂解液", Location: "4°C 冷藏", RemainingQty: 35, QtyUnit: "mL"},
		{ID: "P003", Name: "PBS 缓冲液", Location: "4°C 冷藏", RemainingQty: 500, QtyUnit: "mL"},
		{ID: "P004", Name: "PBS", Location: "4°C 冷藏", RemainingQty: 100, QtyUnit: "mL"},
	}
	doc := `## 1. 细胞裂解
用 PBS 缓冲液洗涤两次后加入 150 μL RIPA 裂解液。
## 2. 补充裂解
再加入 RIPA 裂解液 50 μL。
`
	rows := BuildMaterialsTable(doc, pantry, time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC))
	byName := map[string]MaterialRow{}
	for _, r := range rows {
		byName[r.DisplayName] = r
	}
	ripa, ok := byName["RIPA 裂解液"]
	if !ok || !ripa.InPantry {
		t.Fatalf("expected plain-text RIPA 裂解液 row, got %+v", rows)
	}
	if ripa.RequiredQty != 200 || ripa.RequiredUnit != "μL" {
		t.Fatalf("expected RIPA 150+50=200 μL, got %g %s", ripa.RequiredQty, ripa.RequiredUnit)
	}
	if ripa.SpecSummary != "200 μL" {
		t.Fatalf("expected RIPA SpecSummary '200 μL', got %q", ripa.SpecSummary)
	}
	pbs, ok := byName["PBS 缓冲液"]
	if !ok || !pbs.InPantry {
		t.Fatalf("expected plain-text PBS 缓冲液 row, got %+v", rows)
	}
	if pbs.RequiredQty != 0 {
		t.Fatalf("expected PBS 缓冲液 NOT to steal 150 μL from RIPA, got %g %s", pbs.RequiredQty, pbs.RequiredUnit)
	}
	if _, dup := byName["PBS"]; dup {
		t.Fatalf("expected longest-match PBS 缓冲液 to prevent duplicate PBS row, got %+v", rows)
	}
}

func TestScreenshotEndToEndMaterialsEngineV2(t *testing.T) {
	asOf := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	pantry := []PantryStockSnapshot{
		{ID: "P001", Name: "Anti-Akt (pan)", Location: "-20°C 冰箱", BoxSlot: "盒#1 · A1", RemainingQty: 15, QtyUnit: "μL", LowStockThreshold: 5},
		{ID: "P002", Name: "RIPA 裂解液", Location: "4°C 冷藏", RemainingQty: 35, QtyUnit: "mL"},
		{ID: "P003", Name: "PBS 缓冲液", Location: "4°C 冷藏", RemainingQty: 500, QtyUnit: "mL"},
	}
	doc := `## 1. 细胞裂解与配液
用 PBS 缓冲液洗涤 2 次。
加入 150 μL RIPA 裂解液。
配制 50 mM Tris-HCl 100 mL 缓冲液。
配制 10 mM DMSO 2 mL。
@Anti-Akt 1:1000 5 mL
参考编号 @pantry.P001。
加入甲醇溶液固定 10 min。
`
	rows := BuildMaterialsTable(doc, pantry, asOf)
	byName := map[string]MaterialRow{}
	for _, r := range rows {
		byName[r.DisplayName] = r
		if r.DisplayName == "浓盐酸" {
			t.Fatalf("Tris-HCl must NEVER produce 浓盐酸 row: %+v", rows)
		}
		if strings.EqualFold(r.DisplayName, "pantry") {
			t.Fatalf("@pantry.P001 must NEVER produce pantry row: %+v", rows)
		}
		if r.DisplayName == "二甲基亚砜" {
			t.Fatalf("DMSO must NOT produce duplicate 二甲基亚砜 row: %+v", rows)
		}
	}

	// Tris-HCl: solid molarity calc, NO hazard tip, NO notices.
	tris, ok := byName["Tris-HCl"]
	if !ok {
		t.Fatalf("missing Tris-HCl row, got %+v", rows)
	}
	if tris.SpecSummary != "50 mM · 100 mL" || tris.CalcMode != "solid" {
		t.Fatalf("unexpected Tris-HCl spec/mode: %+v", tris)
	}
	if tris.PrepAction != "称取 0.788 g (MW 157.60)，定容至 100 mL" {
		t.Fatalf("unexpected Tris-HCl PrepAction: %q", tris.PrepAction)
	}
	if tris.FormatScaledPrep(2) != "称取 1.576 g (MW 157.60)，定容至 200 mL" {
		t.Fatalf("unexpected Tris-HCl 2x prep: %q", tris.FormatScaledPrep(2))
	}
	if tris.FormatScaledPrep(0.5) != "称取 0.394 g (MW 157.60)，定容至 50 mL" {
		t.Fatalf("unexpected Tris-HCl 0.5x prep: %q", tris.FormatScaledPrep(0.5))
	}
	if tris.SafetyTip != "" || len(tris.Notices) != 0 {
		t.Fatalf("Tris-HCl should be calm with no safety tip/notices: %+v", tris)
	}

	// DMSO: liquid molarity calc, concise SafetyTip, NO notices, deduplicated.
	dmso, ok := byName["DMSO"]
	if !ok {
		t.Fatalf("missing DMSO row, got %+v", rows)
	}
	if dmso.SpecSummary != "10 mM · 2 mL" || dmso.CalcMode != "liquid" {
		t.Fatalf("unexpected DMSO spec/mode: %+v", dmso)
	}
	if dmso.PrepAction != "移取 1.42 μL 纯液，定容至 2 mL" {
		t.Fatalf("unexpected DMSO PrepAction: %q", dmso.PrepAction)
	}
	if dmso.FormatScaledPrep(5) != "移取 7.1 μL 纯液，定容至 10 mL" {
		t.Fatalf("unexpected DMSO 5x prep: %q", dmso.FormatScaledPrep(5))
	}
	if dmso.SafetyTip != "可促渗皮肤，佩戴丁腈手套" || len(dmso.Notices) != 0 {
		t.Fatalf("unexpected DMSO SafetyTip/Notices: tip=%q notices=%v", dmso.SafetyTip, dmso.Notices)
	}

	// Anti-Akt: dilution consumes 5 μL stock (NOT 5 mL!) -> sufficient vs 15 μL remaining!
	akt, ok := byName["Anti-Akt (pan)"]
	if !ok || !akt.InPantry || akt.PantryID != "P001" {
		t.Fatalf("missing Anti-Akt (pan) pantry row, got %+v", rows)
	}
	if akt.RequiredQty != 5 || akt.RequiredUnit != "μL" {
		t.Fatalf("Anti-Akt MUST consume 5 μL stock (not 5 mL!), got %g %s", akt.RequiredQty, akt.RequiredUnit)
	}
	if containsStr(akt.Notices, "余量不足") {
		t.Fatalf("Anti-Akt has 15 μL remaining vs 5 μL required; must NOT warn 余量不足: %+v", akt)
	}
	if akt.SpecSummary != "1:1000 · 5 mL" || akt.CalcMode != "dilution" {
		t.Fatalf("unexpected Anti-Akt spec/mode: %+v", akt)
	}
	if akt.PrepAction != "移取 5 μL 原液 + 4.995 mL 稀释液" {
		t.Fatalf("unexpected Anti-Akt PrepAction: %q", akt.PrepAction)
	}
	if akt.FormatScaledPrep(2) != "移取 10 μL 原液 + 9.99 mL 稀释液" {
		t.Fatalf("unexpected Anti-Akt 2x prep: %q", akt.FormatScaledPrep(2))
	}

	// RIPA & PBS absorbed from plain text.
	ripa, ok := byName["RIPA 裂解液"]
	if !ok || !ripa.InPantry || ripa.RequiredQty != 150 || ripa.RequiredUnit != "μL" || ripa.SpecSummary != "150 μL" {
		t.Fatalf("unexpected RIPA row: %+v", ripa)
	}
	if _, ok := byName["PBS 缓冲液"]; !ok {
		t.Fatalf("missing plain-text PBS 缓冲液 row")
	}

	// Methanol: single calm SafetyTip, empty Notices.
	meoh, ok := byName["甲醇"]
	if !ok || meoh.InPantry || len(meoh.Notices) != 0 || meoh.SafetyTip == "" {
		t.Fatalf("unexpected 甲醇 row: %+v", meoh)
	}
}
