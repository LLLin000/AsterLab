package asterdoc

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labguide"
	"asterlab-mygo-prototype/internal/theme"
)

func TestInlineDilutionSuggestCommitAndRecalc(t *testing.T) {
	v := &View{
		MaterialsPantryProvider: func() []labguide.PantryStockSnapshot {
			return []labguide.PantryStockSnapshot{
				{ID: "p-custom", Name: "CustomDrug", MolecularWeight: 500},
			}
		},
	}

	// 1. Ratio dilution: @Akt-Ab 1:1000 5mL
	buf := "加入一抗 @Akt-Ab 1:1000 5mL"
	sug, start, end, ok := v.suggestInlineDilutionAtCursor(buf, len(buf))
	if !ok {
		t.Fatalf("expected inline dilution suggestion for %q", buf)
	}
	if !strings.Contains(sug.SummaryText, "5 μL") || !strings.Contains(sug.SummaryText, "4.995 mL") {
		t.Fatalf("unexpected summary text: %q", sug.SummaryText)
	}
	if buf[start:end] != sug.InputSpan {
		t.Fatalf("span mismatch: buf[%d:%d]=%q, want %q", start, end, buf[start:end], sug.InputSpan)
	}

	nextBuf, nextCur, committed, ok := v.tryCommitInlineDilution(buf, len(buf))
	if !ok {
		t.Fatalf("tryCommitInlineDilution failed")
	}
	if !strings.HasPrefix(nextBuf, "加入一抗 @Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL]") {
		t.Fatalf("unexpected committed buffer: %q", nextBuf)
	}
	if nextCur != len(nextBuf) {
		t.Fatalf("cursor = %d, want %d", nextCur, len(nextBuf))
	}

	// 2. Click-to-recalc: 5 mL -> 10 mL in place
	tokMatches := extractCommittedDilutionTokens(nextBuf)
	if len(tokMatches) != 1 {
		t.Fatalf("expected 1 committed dilution token, got %d (%+v)", len(tokMatches), tokMatches)
	}
	if tokMatches[0].Vol != 5 || tokMatches[0].Unit != "mL" {
		t.Fatalf("parsed vol/unit = %v %s, want 5 mL", tokMatches[0].Vol, tokMatches[0].Unit)
	}
	recalcedSrc, upd, ok := v.recalculateDilutionTokenInSource(nextBuf, tokMatches[0].Start, tokMatches[0].End, 10, "mL")
	if !ok {
		t.Fatalf("recalculateDilutionTokenInSource failed for %q", committed.InlineToken)
	}
	if !strings.Contains(recalcedSrc, "10 mL → 10 μL + 9.99 mL") || !strings.HasPrefix(recalcedSrc, "加入一抗 ") {
		t.Fatalf("unexpected recalced source: %q (updated=%+v)", recalcedSrc, upd)
	}

	// 3. Molarity with built-in MW (DMSO) & custom MW provider (CustomDrug)
	dmsoLine := "配制 @DMSO 10mM 2mL"
	dmsoNext, _, dmsoSug, ok := v.tryCommitInlineDilution(dmsoLine, len(dmsoLine))
	if !ok || !strings.Contains(dmsoSug.SummaryText, "1.563 mg") {
		t.Fatalf("expected DMSO 10mM 2mL -> 1.563 mg, got ok=%v sug=%+v next=%q", ok, dmsoSug, dmsoNext)
	}

	customLine := "称取 @CustomDrug 10mM 2mL"
	_, _, customSug, ok := v.tryCommitInlineDilution(customLine, len(customLine))
	if !ok || !strings.Contains(customSug.SummaryText, "10 mg") {
		t.Fatalf("expected CustomDrug (MW=500) 10mM 2mL -> 10 mg, got ok=%v sug=%+v", ok, customSug)
	}
}

func TestCommittedDilutionTokenLivePreviewReplacement(t *testing.T) {
	line := "使用 @Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL] 孵育过夜。"
	th := ui.LightTheme()
	tok := theme.GetTokens(th)
	hooks := &liveCalloutHooks{
		openDilutionKey: "",
		setOpenDilution: func(_, _ string) {},
	}
	_, repls, _ := computeLivePreviewDecorationsFull(line, -1, false, th, tok, nil, 0, true, nil, nil, hooks, nil, nil, nil, nil)
	found := false
	for _, r := range repls {
		if strings.Contains(r.Label, "@Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL]") && !r.Interactive {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected non-hijacking pure-Markdown replacement for committed dilution token, got %d replacements (%+v)", len(repls), repls)
	}
}

func TestHoverHazardNoticeAndNoProseNoise(t *testing.T) {
	info := ReagentCapsuleInfo{
		ID:        "r-pfa",
		Name:      "多聚甲醛 PFA",
		Location:  "4°C 试剂柜",
		LabelCode: "R-PFA",
	}
	h, ok := lookupChemicalHazardForPreview(info, "PFA")
	if !ok {
		t.Fatalf("expected hazard lookup match for PFA")
	}
	noticeTxt := formatHazardNoticeText(h)
	if noticeTxt == "" {
		t.Fatalf("expected non-empty calm hazard notice text, got %+v", h)
	}

	// Ensure prose itself stays 100% clean (no injected hazard badges or banners in normal prose).
	src := "# 固定细胞\n加入 4% 多聚甲醛 室温静置 15 分钟。\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeProtocol,
		UnifiedLive: true,
	}
	tt := ui.NewTester(func() {
		v.Render()
	}, 900, 600)
	tt.Frame()
	if _, found := tt.Find(noticeTxt); found {
		t.Fatalf("expected clean prose without L1 hazard notice leaked into document flow, found %q", noticeTxt)
	}
}

func TestFatalSafetyRuleScanAndDismiss(t *testing.T) {
	dangerSrc := strings.Join([]string{
		"---",
		"title: 酸液稀释测试",
		"---",
		"",
		"#@ 配制酸液 {#step-acid}",
		"将水加入浓盐酸稀释至 1 M。",
		"",
		"#@ 安全操作 {#step-safe}",
		"将浓硫酸沿杯壁缓慢加入水中。",
		"",
	}, "\n")
	tree := ParseStepTree(dangerSrc, nil)
	topAlerts, byStep := parseFatalAlertsByStep(dangerSrc, tree)
	if len(topAlerts) != 0 {
		t.Fatalf("expected 0 top-level alerts, got %+v", topAlerts)
	}
	acidAlerts := byStep["step-acid"]
	if len(acidAlerts) == 0 {
		t.Fatalf("expected fatal order alert on step-acid for water-into-acid")
	}
	if len(byStep["step-safe"]) != 0 {
		t.Fatalf("expected NO false-positive alert on step-safe, got %+v", byStep["step-safe"])
	}

	doc, err := Parse(dangerSrc)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeProtocol,
		UnifiedLive: true,
	}
	th := ui.LightTheme()
	tok := theme.GetTokens(th)

	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			v.renderFatalAlertsBannerList(tok, "step-acid", acidAlerts)
		})
	}, 700, 120)
	tt.Frame()
	expectedBanner := acidAlerts[0].Title
	if detail := strings.TrimSpace(acidAlerts[0].Detail); detail != "" {
		expectedBanner += " — " + detail
	}
	if _, found := tt.Find(expectedBanner); !found {
		t.Fatalf("expected L3 fatal banner containing %q", expectedBanner)
	}

	// Clicking "关闭" dismisses the rule for this step session so it never nags again.
	if _, ok := tt.Find("关闭"); !ok {
		t.Fatalf("expected dismiss button '关闭' on L3 fatal banner")
	}
	tt.Click("关闭")
	tt.Frame()
	if !v.isFatalAlertDismissed("step-acid", acidAlerts[0].RuleID) {
		t.Fatalf("expected fatal rule %q to be marked dismissed", acidAlerts[0].RuleID)
	}
	if _, found := tt.Find(expectedBanner); found {
		t.Fatalf("expected dismissed L3 banner to stay hidden; texts=%q alerts=%+v", tt.Texts(), acidAlerts)
	}
}

func TestMaterialsSectionCollapsedByDefaultAndExpand(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: WB 材料表测试",
		"---",
		"",
		"#@ 一抗孵育 {#step-ab}",
		"使用 @Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL] 孵育。",
		"补充 4% 多聚甲醛 室温固定。",
		"",
	}, "\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	now := time.Now()
	soon := now.Add(5 * 24 * time.Hour).Format("2006-01-02")
	v := &View{
		Doc: doc,
		MaterialsPantryProvider: func() []labguide.PantryStockSnapshot {
			return []labguide.PantryStockSnapshot{
				{
					ID:                "ab-1",
					Name:              "Akt-Ab",
					Location:          "-20°C 酶盒",
					BoxSlot:           "B3",
					ExpiresOn:         soon,
					RemainingQty:      2,
					LowStockThreshold: 10,
					QtyUnit:           "μL",
				},
			}
		},
	}

	rows := v.MaterialsRows(now)
	if len(rows) == 0 {
		t.Fatalf("expected non-empty materials rows")
	}
	if v.MaterialsExpanded() {
		t.Fatalf("expected Materials Table to be collapsed by default")
	}

	th := ui.LightTheme()
	tok := theme.GetTokens(th)
	tt := ui.NewTester(func() {
		v.RenderMaterialsSection(tok)
	}, 320, 480)
	tt.Frame()

	// Collapsed state: shows quiet 1-line summary only; no pantry slot / recipe / hazard noise visible.
	summaryLabel := "材料表 · " + strconv.Itoa(len(rows)) + " 项"
	if _, ok := tt.Find(summaryLabel); !ok {
		t.Fatalf("expected collapsed summary label %q", summaryLabel)
	}
	if _, found := tt.Find("B3"); found {
		t.Fatalf("expected collapsed materials section to hide pantry slot B3")
	}

	// Expand materials section.
	tt.Click(summaryLabel)
	tt.Frame()
	if !v.MaterialsExpanded() {
		t.Fatalf("expected Materials Table to expand on click")
	}
	if _, found := tt.Find("Akt-Ab"); !found {
		t.Fatalf("expected Akt-Ab row after expanding Materials Table; texts=%q rows=%+v", tt.Texts(), rows)
	}
	if _, found := tt.Find("-20°C 酶盒 · B3"); !found {
		t.Fatalf("expected pantry location and box slot after expanding Materials Table")
	}

	// Verify clicking a row with prep info expands its prep card inline.
	var recipeRow labguide.MaterialRow
	for _, r := range rows {
		if strings.TrimSpace(materialPrepText(r, 1)) != "" {
			recipeRow = r
			break
		}
	}
	if recipeRow.Key == "" {
		t.Fatalf("expected at least one row with prep info, got %+v", rows)
	}
	if _, ok := tt.Find(recipeRow.DisplayName); !ok {
		t.Fatalf("expected clickable row for %q", recipeRow.DisplayName)
	}
	tt.Click(recipeRow.DisplayName)
	tt.Frame()
	wantPrep := materialPrepText(recipeRow, 1)
	if _, found := tt.Find(wantPrep); !found {
		t.Fatalf("expected expanded prep instruction %q after clicking row; texts=%q", wantPrep, tt.Texts())
	}
}

func TestMaterialsBenchTableScalingHoverAndMobileSheet(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: WB 实验备料",
		"---",
		"",
		"#@ 配液与孵育 {#step-prep}",
		"配制 50 mM Tris-HCl 100 mL 缓冲液。",
		"配制 10 mM DMSO 2 mL。",
		"加入 150 μL RIPA 裂解液。",
		"使用 @Anti-Akt 1:1000 5 mL 过夜孵育。",
		"",
	}, "\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	pantry := []labguide.PantryStockSnapshot{
		{
			ID:                "p-akt",
			Name:              "Anti-Akt (pan)",
			Location:          "-20°C 冰箱 · 盒#1",
			BoxSlot:           "A1",
			RemainingQty:      15,
			LowStockThreshold: 10,
			QtyUnit:           "μL",
		},
		{
			ID:           "p-ripa",
			Name:         "RIPA 裂解液",
			Location:     "4°C",
			RemainingQty: 35,
			QtyUnit:      "mL",
		},
	}

	located := ""
	v := &View{
		Doc: doc,
		MaterialsPantryProvider: func() []labguide.PantryStockSnapshot {
			return pantry
		},
		OnLocatePantryCode: func(code string) {
			located = code
		},
	}
	rows := v.MaterialsRows(time.Now())
	if len(rows) < 4 {
		t.Fatalf("expected at least 4 rows, got %d (%+v)", len(rows), rows)
	}

	th := ui.LightTheme()
	tok := theme.GetTokens(th)
	tt := ui.NewTester(func() {
		v.RenderMaterialsSection(tok)
	}, 320, 720)
	tt.Frame()

	// Expand desktop table.
	summaryLabel := "材料表 · " + strconv.Itoa(len(rows)) + " 项"
	tt.Click(summaryLabel)
	tt.Frame()

	// 2-column faint header present; NO "未入库" spam; NO "浓盐酸" misdetection.
	if _, ok := tt.Find("材料"); !ok {
		t.Fatalf("expected left header '材料', texts=%q", tt.Texts())
	}
	if _, ok := tt.Find("浓度 · 用量"); !ok {
		t.Fatalf("expected right header '浓度 · 用量', texts=%q", tt.Texts())
	}
	if tt.HasText("未入库") {
		t.Fatalf("expected zero '未入库' spam in bench table, texts=%q", tt.Texts())
	}
	if tt.HasText("浓盐酸") {
		t.Fatalf("expected Tris-HCl not to appear as '浓盐酸', texts=%q", tt.Texts())
	}
	// Pantry location shown ONLY for in-pantry items; no false low-stock on Anti-Akt (5 μL used vs 15 μL left).
	if _, ok := tt.Find("-20°C 冰箱 · 盒#1 · A1"); !ok {
		t.Fatalf("expected Anti-Akt pantry location, texts=%q", tt.Texts())
	}
	if tt.HasText("余量不足") {
		t.Fatalf("expected no false low-stock alert for Anti-Akt, texts=%q", tt.Texts())
	}

	// Hover opens Tris-HCl prep card; moving away closes it cleanly.
	trisRect, ok := tt.Find("Tris-HCl")
	if !ok {
		t.Fatalf("expected Tris-HCl row, texts=%q", tt.Texts())
	}
	tt.MoveTo(trisRect.Center())
	tt.Frame()
	if _, ok := tt.Find("称取 0.788 g (MW 157.60)，定容至 100 mL"); !ok {
		t.Fatalf("expected Tris-HCl prep card on hover, texts=%q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 300, Y: 700})
	tt.Frame()
	if tt.HasText("称取 0.788 g (MW 157.60)，定容至 100 mL") {
		t.Fatalf("expected unpinned hover card to close when pointer leaves, texts=%q", tt.Texts())
	}

	// Click pins card, and ×2 / ×0.5 scale live in memory without mutating document source.
	tt.Click("Tris-HCl")
	tt.Frame()
	tt.Click("×2")
	tt.Frame()
	if _, ok := tt.Find("称取 1.576 g (MW 157.60)，定容至 200 mL"); !ok {
		t.Fatalf("expected scaled 2x Tris-HCl prep, texts=%q", tt.Texts())
	}
	tt.Click("×0.5")
	tt.Frame()
	if _, ok := tt.Find("称取 0.394 g (MW 157.60)，定容至 50 mL"); !ok {
		t.Fatalf("expected scaled 0.5x Tris-HCl prep, texts=%q", tt.Texts())
	}
	if v.Doc.Source != src {
		t.Fatalf("dynamic scaling must NEVER mutate document source")
	}

	// Click DMSO -> calm safety tip + 5x liquid scaling.
	tt.Click("DMSO")
	tt.Frame()
	if _, ok := tt.Find("可促渗皮肤，佩戴丁腈手套"); !ok {
		t.Fatalf("expected calm SafetyTip for DMSO, texts=%q", tt.Texts())
	}
	tt.Click("×5")
	tt.Frame()
	if _, ok := tt.Find("移取 7.1 μL 纯液，定容至 10 mL"); !ok {
		t.Fatalf("expected scaled 5x DMSO prep, texts=%q", tt.Texts())
	}

	// Click Anti-Akt -> locate pantry slot button invokes OnLocatePantryCode.
	tt.Click("Anti-Akt (pan)")
	tt.Frame()
	if _, ok := tt.Find("移取 5 μL 原液 + 4.995 mL 稀释液"); !ok {
		t.Fatalf("expected Anti-Akt prep instruction, texts=%q", tt.Texts())
	}
	tt.Click("定位盒位")
	tt.Frame()
	if located != "p-akt" {
		t.Fatalf("expected OnLocatePantryCode('p-akt'), got %q", located)
	}

	// Mobile sheet: empty state when no materials exist.
	emptyDoc, _ := Parse("# 纯笔记\n今天整理了文件夹。\n")
	ev := &View{Doc: emptyDoc}
	ett := ui.NewTester(func() {
		ev.RenderMaterialsMobileSheet(tok)
	}, 390, 480)
	ett.Frame()
	if !ett.HasText("正文写上试剂或配液（如 50 mM Tris-HCl 100 mL）后自动汇总在此") {
		t.Fatalf("expected calm empty hint in mobile sheet, texts=%q", ett.Texts())
	}

	// Mobile sheet: immediately expanded (no toggle header), local check circle works without mutating doc.
	mv := &View{
		Doc: doc,
		MaterialsPantryProvider: func() []labguide.PantryStockSnapshot {
			return pantry
		},
		OnLocatePantryCode: func(code string) {
			located = code
		},
	}
	mtt := ui.NewTester(func() {
		mv.RenderMaterialsMobileSheet(tok)
	}, 390, 720)
	mtt.Frame()
	if mtt.HasText(summaryLabel) {
		t.Fatalf("mobile sheet must be expanded directly without collapsible header")
	}
	if _, ok := mtt.Find("Tris-HCl"); !ok {
		t.Fatalf("expected Tris-HCl visible immediately in mobile sheet, texts=%q", mtt.Texts())
	}
	mtt.Click("标记已备 Tris-HCl")
	mtt.Frame()
	if _, ok := mtt.Find("已备 1/" + strconv.Itoa(len(rows))); !ok {
		t.Fatalf("expected mobile checked counter '已备 1/%d', texts=%q", len(rows), mtt.Texts())
	}
	if mv.Doc.Source != src {
		t.Fatalf("mobile check circle must NEVER mutate document source")
	}
	mtt.Click("Tris-HCl")
	mtt.Frame()
	mtt.Click("×2")
	mtt.Frame()
	if _, ok := mtt.Find("称取 1.576 g (MW 157.60)，定容至 200 mL"); !ok {
		t.Fatalf("expected scaled 2x prep in mobile sheet, texts=%q", mtt.Texts())
	}
}

func TestSafeBlankCanvasFileDropAndGalleryCallback(t *testing.T) {
	var gotStep, gotPath string
	var gotGalleryStep, gotGalleryMod string
	src := "#@ 步骤一 {#step-1}\n正文\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeProtocol,
		UnifiedLive: true,
		OnIngestDroppedFile: func(stepID, filePath string) {
			gotStep = stepID
			gotPath = filePath
		},
		OnPickFigureFromGallery: func(stepID, moduleID string) {
			gotGalleryStep = stepID
			gotGalleryMod = moduleID
		},
	}
	v.OnPickFigureFromGallery("step-1", "fig-1")
	if gotGalleryStep != "step-1" || gotGalleryMod != "fig-1" {
		t.Fatalf("OnPickFigureFromGallery mismatch: (%q, %q)", gotGalleryStep, gotGalleryMod)
	}

	tt := ui.NewTester(func() {
		v.Render()
	}, 800, 500)
	tt.Frame()
	// Drop a file onto the step area inside the document canvas.
	stepHdr, ok := tt.Find("步骤一")
	dropPt := ui.Point{X: 200, Y: 40}
	if ok {
		dropPt = stepHdr.Center()
	}
	if !tt.DropFiles(dropPt, `C:\data\plate_readout.csv`) {
		t.Fatalf("expected document blank canvas or step scope to accept file drop at %+v", dropPt)
	}
	if gotPath != `C:\data\plate_readout.csv` {
		t.Fatalf("expected dropped path %q, got %q (step=%q)", `C:\data\plate_readout.csv`, gotPath, gotStep)
	}
	if gotStep != "step-1" && gotStep != "" {
		t.Fatalf("unexpected stepID %q", gotStep)
	}
}

func TestDMSOPureLiquidNaturalChineseAndSafeTabNoOp(t *testing.T) {
	pantry := []labguide.PantryStockSnapshot{
		{
			ID:           "p-dmso",
			Name:         "DMSO",
			Location:     "常温试剂柜",
			BoxSlot:      "A2",
			RemainingQty: 420,
			QtyUnit:      "mL",
		},
		{
			ID:           "p-stock",
			Name:         "MyStock",
			Location:     "-20°C 冰箱",
			BoxSlot:      "B4",
			RemainingQty: 5,
			QtyUnit:      "mL",
			Notes:        "100 mM 母液",
		},
	}
	v := &View{
		MaterialsPantryProvider: func() []labguide.PantryStockSnapshot {
			return pantry
		},
	}

	// 1. @DMSO 10mM 2mL -> pure liquid, 1.42 μL primary, ≈ 1.563 mg secondary
	dmsoCalcs := detectInlineCalcsOnLine("@DMSO 10mM 2mL", pantry)
	if len(dmsoCalcs) != 1 {
		t.Fatalf("expected 1 calc for @DMSO 10mM 2mL, got %d (%+v)", len(dmsoCalcs), dmsoCalcs)
	}
	dmso := dmsoCalcs[0].Sug
	if dmso.Status != "ok" || dmso.PhysicalState != labguide.StatePureLiquid {
		t.Fatalf("unexpected DMSO status/state: status=%q state=%q sug=%+v", dmso.Status, dmso.PhysicalState, dmso)
	}
	dotKind, badgeTxt := inlineCalcBadgeMeta(dmso)
	if dotKind != "ok" || badgeTxt != "1.42 μL" {
		t.Fatalf("DMSO badge = (%q, %q), want (ok, 1.42 μL)", dotKind, badgeTxt)
	}
	if !strings.Contains(dmso.SecondaryNote, "1.563 mg") {
		t.Fatalf("expected DMSO SecondaryNote to mention 1.563 mg, got %q", dmso.SecondaryNote)
	}
	if got := formatPantryBriefLine(pantry[0]); !strings.Contains(got, "常温试剂柜 · A2") || !strings.Contains(got, "420 mL") {
		t.Fatalf("unexpected pantry brief line: %q", got)
	}

	// 2. Pantry full metadata wiring (Notes stock concentration + QtyUnit)
	stockCalcs := detectInlineCalcsOnLine("@MyStock 1 mM 10 mL", pantry)
	if len(stockCalcs) != 1 || stockCalcs[0].Sug.Status != "ok" || stockCalcs[0].Sug.StockVolText != "100 μL" {
		t.Fatalf("expected Pantry Notes stock (100 mM) -> 100 μL, got %+v", stockCalcs)
	}

	// 3. Zero-library natural Chinese sentences
	cases := []struct {
		line      string
		wantState string
		wantSub   string
	}{
		{"配制 500 mL 150 mM NaCl", "固体", "称取"},
		{"未知药A (MW=342.5) 10mM 5mL", "固体", "17.125 mg"},
		{"1 N H2SO4 500 mL", "浓溶液", "移取"},
		{"Taq (5 U/μL) 配 0.025 U/μL 50 μL", "母液", "移取"},
		{"取 50 mL 水加入 0.5 g BSA", "反算", "10 mg/mL"},
		{"配制 500 mL 150 mM NaCl 混匀", "固体", "称取"},
	}
	for _, tc := range cases {
		ms := detectInlineCalcsOnLine(tc.line, nil)
		if len(ms) != 1 {
			t.Fatalf("line %q: expected 1 match, got %d (%+v)", tc.line, len(ms), ms)
		}
		if ms[0].Sug.Status != "ok" {
			t.Fatalf("line %q: expected status=ok, got %+v", tc.line, ms[0].Sug)
		}
		if lbl := inlineCalcStateLabel(ms[0].Sug); lbl != tc.wantState {
			t.Fatalf("line %q: state label = %q, want %q", tc.line, lbl, tc.wantState)
		}
		if prim := inlineCalcPrimaryAction(ms[0].Sug); !strings.Contains(prim, tc.wantSub) {
			t.Fatalf("line %q: primary action = %q, want substring %q", tc.line, prim, tc.wantSub)
		}
	}

	// 4. needs_info & impossible: badge labels + Tab is a strict safe NO-OP
	needLine := "未知化合物Z 10 mM 5 mL"
	needNext, needCur, needSug, needOK := v.tryCommitInlineDilution(needLine, len(needLine))
	if needOK || needNext != needLine || needCur != len(needLine) {
		t.Fatalf("expected Tab safe no-op on needs_info: ok=%v next=%q cur=%d", needOK, needNext, needCur)
	}
	if needSug.Status != "needs_info" {
		t.Fatalf("expected needs_info status, got %+v", needSug)
	}
	if d, txt := inlineCalcBadgeMeta(needSug); d != "warning" || txt != "缺参数" {
		t.Fatalf("needs_info badge = (%q, %q), want (warning, 缺参数)", d, txt)
	}

	impLine := "@DMSO 20 M 10 mL"
	impNext, impCur, impSug, impOK := v.tryCommitInlineDilution(impLine, len(impLine))
	if impOK || impNext != impLine || impCur != len(impLine) {
		t.Fatalf("expected Tab safe no-op on impossible: ok=%v next=%q cur=%d", impOK, impNext, impCur)
	}
	if impSug.Status != "impossible" {
		t.Fatalf("expected impossible status, got %+v", impSug)
	}
	if d, txt := inlineCalcBadgeMeta(impSug); d != "danger" || txt != "超上限" {
		t.Fatalf("impossible badge = (%q, %q), want (danger, 超上限)", d, txt)
	}
}

func TestBareReagentChipsAndLegacyCollapse(t *testing.T) {
	pantry := []labguide.PantryStockSnapshot{
		{ID: "p-dmso", Name: "DMSO", Location: "常温试剂柜", BoxSlot: "A2", RemainingQty: 420, QtyUnit: "mL"},
	}
	pantryByKey := map[string]PantryMentionItem{
		"DMSO": {ID: "p-dmso", Name: "DMSO", Location: "常温试剂柜 · A2", ItemType: "reagent", Status: "normal"},
	}
	line := "配制 @DMSO 10mM 2mL，加入 @未知药A 备用，联系 user@example.com。"
	for _, th := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
		tok := theme.GetTokens(th)
		hooks := &liveCalloutHooks{pantrySnaps: pantry}
		_, repls, _ := computeLivePreviewDecorationsFull(line, -1, false, th, tok, nil, 0, true, pantryByKey, nil, hooks, nil, nil, nil, nil)
		var gotDMSO, gotUnknown, gotEmail bool
		for _, r := range repls {
			switch r.Label {
			case "@DMSO":
				if !r.Interactive && r.Text == "@" && r.Color == tok.TextMuted.Alpha(0.55) {
					gotDMSO = true
				}
			case "@未知药A":
				if !r.Interactive && r.Text == "@" && r.Color == tok.TextMuted.Alpha(0.55) {
					gotUnknown = true
				}
			case "@example.com":
				gotEmail = true
			}
		}
		if !gotDMSO || !gotUnknown || gotEmail {
			t.Fatalf("dark=%v: gotDMSO=%v gotUnknown=%v gotEmail=%v repls=%+v", tok.Dark, gotDMSO, gotUnknown, gotEmail, repls)
		}
		// Active line suppresses bare @ chips so raw Markdown edits stay clean.
		_, replsActive, _ := computeLivePreviewDecorationsFull(line, 0, true, th, tok, nil, 0, true, pantryByKey, nil, hooks, nil, nil, nil, nil)
		for _, r := range replsActive {
			if r.Label == "@DMSO" || r.Label == "@未知药A" {
				t.Fatalf("dark=%v: unexpected bare @ chip on active editing line: %+v", tok.Dark, r)
			}
		}
	}

	// Legacy token folding stays compact without mutating raw text.
	ref, short := formatCollapsedLegacyToken("@Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL]")
	if ref != "@Akt-Ab" || short != "5 μL" {
		t.Fatalf("formatCollapsedLegacyToken = (%q, %q), want (@Akt-Ab, 5 μL)", ref, short)
	}
}

func TestInlineCalcHoverCardPreviewAndExplicitWriteBack(t *testing.T) {
	pantry := []labguide.PantryStockSnapshot{
		{ID: "p-dmso", Name: "DMSO", Location: "常温试剂柜", BoxSlot: "A2", RemainingQty: 420, QtyUnit: "mL"},
	}
	calcs := detectInlineCalcsOnLine("@DMSO 10mM 2mL", pantry)
	if len(calcs) != 1 {
		t.Fatalf("expected DMSO calc match")
	}
	written := ""
	th := ui.LightTheme()
	tok := theme.GetTokens(th)

	tt := ui.NewTester(func() {
		panel := ui.Column()
		renderInlineCalcCardPanel(panel, tok, "dmso-test", calcs[0].Sug, pantry, nil, func(tokStr string) {
			written = tokStr
		})
	}, 640, 360)
	tt.Frame()

	if _, found := tt.Find("纯液"); !found {
		t.Fatalf("expected state badge '纯液' on recipe card, texts=%q", tt.Texts())
	}
	if _, found := tt.Find("移取 1.42 μL，定容至 2 mL"); !found {
		t.Fatalf("expected primary action on recipe card, texts=%q", tt.Texts())
	}
	if _, found := tt.Find("常温试剂柜 · A2 · 剩 420 mL"); !found {
		t.Fatalf("expected pantry location/remaining stock on recipe card, texts=%q", tt.Texts())
	}

	// Pure-preview stepper updates preview volume WITHOUT writing back to the note!
	tt.Click("增大预览体积")
	tt.Frame()
	if written != "" {
		t.Fatalf("pure-preview stepper must NOT mutate document, got written=%q", written)
	}
	if _, found := tt.Find("移取 2.13 μL，定容至 3 mL"); !found {
		t.Fatalf("expected preview card to recompute to 2.13 μL / 3 mL, texts=%q", tt.Texts())
	}

	// Only explicit click on「写回备注」emits the write-back token.
	tt.Click("写回备注")
	tt.Frame()
	if written == "" || !strings.Contains(written, "3 mL") || !strings.Contains(written, "2.13 μL") {
		t.Fatalf("expected explicit write-back token for 3 mL preview, got %q", written)
	}
}

func TestPureMarkdownCtrlHoverAndClickDualStage(t *testing.T) {
	pantry := []labguide.PantryStockSnapshot{
		{ID: "p-dmso", Name: "DMSO", Location: "常温试剂柜", BoxSlot: "A2", RemainingQty: 420, QtyUnit: "mL"},
	}
	src := strings.Join([]string{
		"# 实验准备",
		"配制 @DMSO 10mM 2mL",
		"配制 500 mL 150 mM NaCl",
		"未知化合物Z 10 mM 5 mL",
		"将水加入浓盐酸稀释至 1 M",
	}, "\n") + "\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	curSrc := src
	v := &View{
		Doc:         doc,
		Mode:        ModeProtocol,
		UnifiedLive: true,
		MaterialsPantryProvider: func() []labguide.PantryStockSnapshot {
			return pantry
		},
		OnChange: func(next string) {
			curSrc = next
			if d, e := Parse(next); e == nil {
				doc = d
			}
		},
	}

	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(48, 24, 24, 24)).Children(func() {
			v.renderLiveMarkdownSegment("pure-md-test", curSrc, 0, false, true, "", "", func(next string) {
				curSrc = next
			})
		})
	}, 900, 560)
	tt.Frame()

	// 1. Zero trailing right-column micro-badges anywhere in pure-paper view.
	for _, banned := range []string{"• 1.42 μL", "• 缺参数", "• 超上限", "• 留意"} {
		if _, found := tt.Find(banned); found {
			t.Fatalf("expected removed trailing badge %q to be absent, texts=%q", banned, tt.Texts())
		}
	}

	entry := v.liveEditors["pure-md-test"]
	if entry == nil || entry.state == nil {
		t.Fatalf("expected live editor state to be mounted")
	}
	st := entry.state
	ptForOffset := func(sub string) (ui.Point, float32) {
		idx := strings.Index(curSrc, sub)
		if idx < 0 {
			t.Fatalf("substring %q not found in source", sub)
		}
		r0, ok0 := st.Rect(idx)
		r1, ok1 := st.Rect(idx + len(sub))
		if !ok0 || !ok1 {
			t.Fatalf("st.Rect failed for %q (ok0=%v ok1=%v)", sub, ok0, ok1)
		}
		// Add outer padding (left=24, top=48) because tester coordinates are window-space.
		return ui.Point{X: 24 + (r0.X+r1.X)/2, Y: 48 + r0.Y + r0.H/2}, 48 + r0.Y
	}

	dmsoPt, dmsoTopY := ptForOffset("@DMSO")
	unknownPt, _ := ptForOffset("未知化合物Z")
	acidPt, _ := ptForOffset("将水加入浓盐酸")

	// 2. Without Ctrl: hover shows ZERO whisper bars and ZERO cards.
	tt.MoveTo(dmsoPt)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if tt.HasText("Ctrl+点击展开") || tt.HasText("移取 1.42 μL，定容至 2 mL") {
		t.Fatalf("hovering without Ctrl must NOT open any whisper bar or card, texts=%q", tt.Texts())
	}

	// 3. Hold Ctrl + Hover over @DMSO -> slim above-line whisper bar strictly ABOVE line!
	tt.HoldModifiers(ui.Ctrl)
	tt.MoveTo(dmsoPt)
	tt.Frame()
	wantWhisper := "纯液 · 移取 1.42 μL，定容至 2 mL · Ctrl+点击展开"
	wRect, found := tt.Find(wantWhisper)
	if !found {
		t.Fatalf("expected Ctrl+Hover whisper bar %q, texts=%q", wantWhisper, tt.Texts())
	}
	if wRect.Y+wRect.H > dmsoTopY+1 {
		t.Fatalf("whisper bar must sit strictly ABOVE the hovered line (whisper bottom=%.1f > lineTop=%.1f)", wRect.Y+wRect.H, dmsoTopY)
	}

	// Sweeping down to needs_info and fatal lines updates whisper cleanly.
	tt.MoveTo(unknownPt)
	tt.Frame()
	if !tt.HasText("待补充") || !tt.HasText("Ctrl+点击展开") {
		t.Fatalf("expected needs_info whisper bar on unknown compound, texts=%q", tt.Texts())
	}
	tt.MoveTo(acidPt)
	tt.Frame()
	if !tt.HasText("安全顺序") || !tt.HasText("Ctrl+点击展开") {
		t.Fatalf("expected fatal safety whisper bar on acid line, texts=%q", tt.Texts())
	}

	// 4. Releasing Ctrl hides whisper bar immediately.
	tt.HoldModifiers(0)
	tt.Frame()
	if tt.HasText("Ctrl+点击展开") {
		t.Fatalf("whisper bar must disappear when Ctrl is released, texts=%q", tt.Texts())
	}

	// 5. Ctrl+Click locks open the full Obsidian paper recipe micro-card; stepping is pure-preview.
	tt.HoldModifiers(ui.Ctrl)
	tt.MoveTo(dmsoPt)
	tt.Frame()
	tt.ClickAt(dmsoPt)
	tt.HoldModifiers(0)
	tt.Frame()
	if !st.PopupShown() {
		t.Fatalf("expected Ctrl+Click on underlined span to lock open popup card")
	}
	if _, ok := tt.Find("常温试剂柜 · A2 · 剩 420 mL"); !ok {
		t.Fatalf("expected full recipe card pantry info on Ctrl+Click, texts=%q", tt.Texts())
	}
	origSrc := curSrc
	tt.Click("增大预览体积")
	tt.Frame()
	if curSrc != origSrc {
		t.Fatalf("pure-preview stepper must NOT mutate document source")
	}
	if _, ok := tt.Find("移取 2.13 μL，定容至 3 mL"); !ok {
		t.Fatalf("expected stepped preview 2.13 μL / 3 mL inside locked card, texts=%q", tt.Texts())
	}

	// 6. Esc closes the locked card immediately.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if st.PopupShown() {
		t.Fatalf("expected Esc to close locked recipe card")
	}

	// 7. Mobile compact mode: single direct tap opens locked recipe card without entering edit mode.
	mv := &View{
		Doc:           doc,
		Mode:          ModeProtocol,
		UnifiedLive:   true,
		MobileCompact: true,
		MaterialsPantryProvider: func() []labguide.PantryStockSnapshot {
			return pantry
		},
	}
	mtt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(48, 24, 24, 24)).Children(func() {
			mv.renderLiveMarkdownSegment("mobile-pure-md", curSrc, 0, false, true, "", "", nil)
		})
	}, 402, 700)
	mtt.Frame()
	mEntry := mv.liveEditors["mobile-pure-md"]
	if mEntry == nil || mEntry.state == nil {
		t.Fatalf("expected mobile live editor mounted")
	}
	mIdx := strings.Index(curSrc, "@DMSO")
	mr0, mok0 := mEntry.state.Rect(mIdx)
	mr1, mok1 := mEntry.state.Rect(mIdx + len("@DMSO"))
	if !mok0 || !mok1 {
		t.Fatalf("mobile st.Rect failed for @DMSO")
	}
	mtt.ClickAt(ui.Point{X: 24 + (mr0.X+mr1.X)/2, Y: 48 + mr0.Y + mr0.H/2})
	mtt.Frame()
	if !mEntry.state.PopupShown() {
		t.Fatalf("expected mobile single tap on underlined span to open locked recipe card")
	}
}

func TestFloatingStenoPadKeyboardAndMobileStyleA(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: 速记本测试",
		"---",
		"",
		"#@ 配液与孵育 {#step-prep}",
		"配制 50 mM Tris-HCl 100 mL 缓冲液。",
		"配制 10 mM DMSO 2 mL。",
		"使用 @Anti-Akt 1:1000 5 mL 过夜孵育。",
		"",
	}, "\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	pantry := []labguide.PantryStockSnapshot{
		{
			ID:           "p-akt",
			Name:         "Anti-Akt (pan)",
			Location:     "-20°C 冰箱 · 盒#1",
			BoxSlot:      "A1",
			RemainingQty: 15,
			QtyUnit:      "μL",
		},
	}

	located := ""
	closedMobile := false
	v := &View{
		Doc: doc,
		MaterialsPantryProvider: func() []labguide.PantryStockSnapshot {
			return pantry
		},
		OnLocatePantryCode: func(code string) {
			located = code
		},
		OnCloseMobileMaterials: func() {
			closedMobile = true
		},
	}
	rows := v.MaterialsRows(time.Now())
	if len(rows) < 3 {
		t.Fatalf("expected at least 3 material rows, got %d (%+v)", len(rows), rows)
	}

	// 1. Dark mode palette must lift paper well above dark canvas.
	darkTok := theme.GetTokens(ui.DarkTheme())
	lightTok := theme.GetTokens(ui.LightTheme())
	darkPal := resolveStenoPalette(darkTok)
	lightPal := resolveStenoPalette(lightTok)
	if darkPal.p1Bg == darkTok.Canvas || darkPal.p2Bg == darkPal.p1Bg {
		t.Fatalf("expected dark mode steno paper surfaces to elevate distinctly above canvas")
	}
	if lightPal.p1Bg == lightPal.p2Bg {
		t.Fatalf("expected light mode P.1 and P.2 paper shades to differ subtly")
	}

	// 2. Empty doc shows zero collapsed bookmark footprint, yet ToggleStenoPad opens scratchpad.
	emptyDoc, _ := Parse("# 空白实验\n今天仅做整理。\n")
	ev := &View{Doc: emptyDoc}
	ett := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ev.RenderFloatingStenoPad(lightTok)
		})
	}, 900, 600)
	ett.Frame()
	if ett.HasText("材") || ett.HasText("料") {
		t.Fatalf("expected zero bookmark footprint on 0-material doc, texts=%q", ett.Texts())
	}
	ev.ToggleStenoPad()
	ett.Frame()
	if !ev.StenoPadOpen() || !ett.HasText("打开草稿速算 →") {
		t.Fatalf("expected Alt+M / ToggleStenoPad to open empty pad with scratch shortcut, texts=%q", ett.Texts())
	}

	// 3. Collapsed bookmark -> click opens P.1 in dark mode without unindexed/acid noise.
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			v.RenderFloatingStenoPad(darkTok)
		})
	}, 960, 680)
	tt.Frame()
	if !tt.HasText("材") || !tt.HasText(strconv.Itoa(len(rows))) {
		t.Fatalf("expected right-edge bookmark with count %d, texts=%q", len(rows), tt.Texts())
	}
	tt.Click("打开备料速记本")
	tt.Frame()
	if !v.StenoPadOpen() || !tt.HasText("备料速记本") || !tt.HasText("P.1/2") {
		t.Fatalf("expected opened steno pad P.1/2, texts=%q", tt.Texts())
	}
	if !tt.HasText("材料 · 盒位") || !tt.HasText("浓度 · 用量") {
		t.Fatalf("expected Gregg 2-column headers, texts=%q", tt.Texts())
	}
	if tt.HasText("未入库") || tt.HasText("浓盐酸") {
		t.Fatalf("expected zero '未入库' / '浓盐酸' noise, texts=%q", tt.Texts())
	}

	// 4. Full desktop keyboard flow + strict 3-layer Escape unwind.
	// P.1: Down moves cursor, Space checks locally without mutating source, Enter flips to P.2.
	startCur := v.stenoCursor
	if !v.HandleStenoKey(ui.KeyDown, 0) || v.stenoCursor != startCur+1 {
		t.Fatalf("expected Down to advance stenoCursor from %d, got %d", startCur, v.stenoCursor)
	}
	if !v.HandleStenoKey(ui.KeyUp, 0) || v.stenoCursor != startCur {
		t.Fatalf("expected Up to decrement stenoCursor back to %d, got %d", startCur, v.stenoCursor)
	}
	if !v.HandleStenoKey(ui.KeySpace, 0) || !v.isMaterialChecked(rows[startCur].Key) {
		t.Fatalf("expected Space to check current row")
	}
	if v.Doc.Source != src {
		t.Fatalf("keyboard check must NOT mutate document source")
	}
	// Modified chords must pass through.
	if v.HandleStenoKey(ui.KeySpace, ui.Ctrl) || v.HandleStenoKey(ui.KeyM, ui.Alt) {
		t.Fatalf("modified chords (Ctrl/Alt) must not be swallowed by HandleStenoKey")
	}
	if !v.HandleStenoKey(ui.KeyEnter, 0) || !v.stenoFlipped {
		t.Fatalf("expected Enter to flip P.1 -> P.2")
	}
	tt.Frame()
	if !tt.HasText("配液草稿页") || !tt.HasText("P.2/2") || !tt.HasText("临时草稿速算（不写入正文）") {
		t.Fatalf("expected P.2 prep/scratch page after Enter, texts=%q", tt.Texts())
	}

	// P.2: 1/2/3/4 scale focused item; [ / ] switch prep items; L locates Anti-Akt.
	trisKey := ""
	aktKey := ""
	for _, r := range rows {
		if strings.Contains(r.DisplayName, "Tris-HCl") {
			trisKey = r.Key
		}
		if strings.Contains(r.DisplayName, "Anti-Akt") {
			aktKey = r.Key
		}
	}
	v.stenoSelectFocusKey(rows, trisKey)
	if !v.HandleStenoKey(ui.Key3, 0) || v.materialScale(trisKey) != 2.0 {
		t.Fatalf("expected key '3' to select x2 scale, got %v", v.materialScale(trisKey))
	}
	if !v.HandleStenoKey(ui.Key1, 0) || v.materialScale(trisKey) != 0.5 {
		t.Fatalf("expected key '1' to select x0.5 scale, got %v", v.materialScale(trisKey))
	}
	if !v.HandleStenoKey(ui.Key4, 0) || v.materialScale(trisKey) != 5.0 {
		t.Fatalf("expected key '4' to select x5 scale, got %v", v.materialScale(trisKey))
	}
	if !v.HandleStenoKey(ui.Key2, 0) || v.materialScale(trisKey) != 1.0 {
		t.Fatalf("expected key '2' to select x1 scale, got %v", v.materialScale(trisKey))
	}
	if !v.HandleStenoKey(ui.KeyBracketRight, 0) || v.stenoFocusKey == trisKey {
		t.Fatalf("expected ']' to cycle to next prep item")
	}
	if !v.HandleStenoKey(ui.KeyBracketLeft, 0) || v.stenoFocusKey != trisKey {
		t.Fatalf("expected '[' to cycle back to previous prep item")
	}
	v.stenoSelectFocusKey(rows, aktKey)
	if !v.HandleStenoKey(ui.KeyL, 0) || located != "p-akt" {
		t.Fatalf("expected key 'L' to call OnLocatePantryCode('p-akt'), got %q", located)
	}

	// Live scratchpad calculation result without mutating document source.
	v.stenoScratch = "10 mM DMSO 2 mL"
	v.ensureStenoScratchSig().Set(v.stenoScratch)
	tt.Frame()
	if !tt.HasText("移取 1.42 μL，定容至 2 mL") {
		t.Fatalf("expected live scratchpad result for DMSO, texts=%q", tt.Texts())
	}
	if v.Doc.Source != src {
		t.Fatalf("scratchpad must NEVER mutate document source")
	}

	// Strict 3-layer Escape:
	// Tier 1: scratchpad focused -> unfocuses, stays on P.2, pad stays open.
	v.stenoScratchFocused = true
	if !v.HandleStenoKey(ui.KeyEscape, 0) {
		t.Fatalf("expected Esc tier 1 to be consumed")
	}
	if v.stenoScratchFocused || !v.stenoFlipped || !v.StenoPadOpen() {
		t.Fatalf("Esc tier 1 must only unfocus scratchpad (focused=%v flipped=%v open=%v)", v.stenoScratchFocused, v.stenoFlipped, v.StenoPadOpen())
	}
	// Tier 2: on P.2 -> flips back to P.1, pad stays open.
	if !v.HandleStenoKey(ui.KeyEscape, 0) {
		t.Fatalf("expected Esc tier 2 to be consumed")
	}
	if v.stenoFlipped || !v.StenoPadOpen() {
		t.Fatalf("Esc tier 2 must flip P.2 -> P.1 while staying open (flipped=%v open=%v)", v.stenoFlipped, v.StenoPadOpen())
	}
	// Tier 3: on P.1 -> closes pad.
	if !v.HandleStenoKey(ui.KeyEscape, 0) {
		t.Fatalf("expected Esc tier 3 to be consumed")
	}
	if v.StenoPadOpen() {
		t.Fatalf("Esc tier 3 must close steno pad")
	}

	// 5. Mobile Style A sheet close callback + flip back to P.1.
	mv := &View{
		Doc: doc,
		MaterialsPantryProvider: func() []labguide.PantryStockSnapshot {
			return pantry
		},
		OnCloseMobileMaterials: func() {
			closedMobile = true
		},
	}
	mtt := ui.NewTester(func() {
		mv.RenderMaterialsMobileSheet(darkTok)
	}, 390, 560)
	mtt.Frame()
	if !mtt.HasText("备料速记本") || !mtt.HasText("P.1/2") {
		t.Fatalf("expected mobile Style A P.1/2 header, texts=%q", mtt.Texts())
	}
	mtt.Click("配液页 ›")
	mtt.Frame()
	if !mtt.HasText("配液草稿页") || !mtt.HasText("P.2/2") {
		t.Fatalf("expected mobile flip to P.2/2, texts=%q", mtt.Texts())
	}
	mtt.Click("‹ 材料表")
	mtt.Frame()
	if !mtt.HasText("备料速记本") || !mtt.HasText("P.1/2") {
		t.Fatalf("expected mobile flip back to P.1/2, texts=%q", mtt.Texts())
	}
	mtt.Click("关闭速记本")
	mtt.Frame()
	if !closedMobile {
		t.Fatalf("expected mobile close button to invoke OnCloseMobileMaterials")
	}
}
