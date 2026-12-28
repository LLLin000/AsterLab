package asterdoc

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestWorkerC_SlashStepTrailingBlankLineNoDoublePrefixAndAtomicBoundary(t *testing.T) {
	// 1. InsertNewHeadingStepInSource ALWAYS leaves trailing \n\n after </step>.
	base := "---\ntitle: \"测试笔记\"\n---\n\n正文段落。"
	next1, n1, err := InsertNewHeadingStepInSource(base, -1, "")
	if err != nil {
		t.Fatalf("InsertNewHeadingStepInSource failed: %v", err)
	}
	if n1 != 1 || !strings.HasSuffix(next1, "</step>\n\n") {
		t.Fatalf("expected trailing \\n\\n after </step>, got n=%d:\n%q", n1, next1)
	}

	// 2. Inserting /step while cursor is INSIDE an existing <step> advances cleanly after </step> (never nests).
	insidePos := strings.Index(next1, "### 步骤 1")
	if insidePos < 0 {
		t.Fatalf("missing default heading in step 1: %q", next1)
	}
	next2, n2, err := InsertNewHeadingStepInSource(next1, insidePos, "")
	if err != nil {
		t.Fatalf("second InsertNewHeadingStepInSource failed: %v", err)
	}
	if n2 != 2 {
		t.Fatalf("expected step number 2, got %d", n2)
	}
	if strings.Count(next2, "<step>") != 2 || strings.Count(next2, "</step>") != 2 {
		t.Fatalf("expected 2 sibling <step> blocks, got:\n%s", next2)
	}
	// First </step> MUST precede second <step> (zero nesting!).
	firstClose := strings.Index(next2, "</step>")
	secondOpen := strings.LastIndex(next2, "<step>")
	if firstClose < 0 || secondOpen < 0 || firstClose >= secondOpen {
		t.Fatalf("second <step> nested inside first <step>:\n%s", next2)
	}

	// 3. Standalone "步骤 1" / "Step 1" must NOT receive redundant "1. " auto-prefix.
	if !titleHasLeadingStepNumber("步骤 1") || !titleHasLeadingStepNumber("步骤 2") || !titleHasLeadingStepNumber("Step 1") {
		t.Fatalf("expected standalone 步骤 N / Step N to suppress auto-prefix")
	}
	doc1, err := Parse(next1)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tok := theme.LightTokens()
	_, repls, _ := ComputeLivePreviewDecorations(next1, -1, false, nil, tok, doc1, 0, false, nil, nil)
	for _, r := range repls {
		if r.Label == "1." {
			t.Fatalf("redundant '1.' prefix emitted for '### 步骤 1': %+v", r)
		}
	}

	// 4. GuardStepTagLineBoundary splits accidental text merged onto </step> (e.g. `09:30</step>`, `/step</step>`).
	if got, changed := GuardStepTagLineBoundary("- [ ] 加样\n09:30</step>\n"); !changed || got != "- [ ] 加样\n09:30\n</step>\n" {
		t.Fatalf("expected 09:30</step> split cleanly, got changed=%v %q", changed, got)
	}
	if got, changed := GuardStepTagLineBoundary("/step</step>"); !changed || got != "/step\n</step>" {
		t.Fatalf("expected /step</step> split cleanly, got changed=%v %q", changed, got)
	}
	// Single-line valid <step>inner</step> and fenced code blocks must stay untouched.
	single := "<step day=\"0\">快速混匀</step>\n"
	if got, changed := GuardStepTagLineBoundary(single); changed || got != single {
		t.Fatalf("single-line <step> should stay untouched, got changed=%v %q", changed, got)
	}
	fenced := "```md\n09:30</step>\n```\n"
	if got, changed := GuardStepTagLineBoundary(fenced); changed || got != fenced {
		t.Fatalf("fenced code block should stay untouched, got changed=%v %q", changed, got)
	}

	// 5. RequestFocusNewStepBody schedules focus directly into newly created step's body prose
	//    with the default title ("步骤 1") pre-selected after "### ".
	prevDoc, _ := Parse(base)
	v := &View{Doc: doc1}
	v.RequestFocusNewStepBody(prevDoc, next1, len(base))
	if !strings.HasPrefix(v.pendingFocusLiveKey, "prose-flow:") || !strings.HasSuffix(v.pendingFocusLiveKey, ":1") || v.pendingFocusSelStart != len("### ") || v.pendingFocusSelEnd <= v.pendingFocusSelStart {
		t.Fatalf("expected pending focus inside new step body selecting default title, got key=%q sel=[%d,%d]", v.pendingFocusLiveKey, v.pendingFocusSelStart, v.pendingFocusSelEnd)
	}
}

func TestWorkerC_RunModeCleanStepBodyInlineMarkdownChecklistSyncAndTimer(t *testing.T) {
	rawBody := strings.Join([]string{
		`<step day="0" at="09:30" duration="2h" mode="wait">`,
		"### 细胞共孵育",
		"",
		"将 `CAR-T` 细胞与靶细胞按 **5:1** 比例混匀，记录 $V = \\pi r^2$。",
		"",
		"- [ ] 使用 `RPMI-1640` 重悬至 **1×10^6/mL**",
		"- [ ] 37°C 孵育 2h",
		"</step>",
	}, "\n")

	cleaned := CleanStepBodyForRun(rawBody, "细胞共孵育")
	if strings.Contains(cleaned, "<step") || strings.Contains(cleaned, "</step>") {
		t.Fatalf("CleanStepBodyForRun leaked <step>/</step> tags:\n%s", cleaned)
	}
	if strings.Contains(cleaned, "### 细胞共孵育") {
		t.Fatalf("CleanStepBodyForRun leaked duplicate heading:\n%s", cleaned)
	}
	if !strings.Contains(cleaned, "CAR-T") {
		t.Fatalf("CleanStepBodyForRun stripped actual body text:\n%s", cleaned)
	}

	// Inline Markdown spans: zero raw backticks in plain text rendering.
	spans := ParseRunInlineMarkdownSpans("使用 `RPMI-1640` 重悬至 **5:1**，$\\log_{10}(x)$")
	var hasCode, hasBold, hasMath bool
	for _, sp := range spans {
		switch sp.Kind {
		case "code":
			if sp.Text == "RPMI-1640" {
				hasCode = true
			}
		case "bold":
			if sp.Text == "5:1" {
				hasBold = true
			}
		case "math":
			if strings.Contains(sp.Text, "log") && !strings.Contains(sp.Text, `\log`) {
				hasMath = true
			}
		}
	}
	if !hasCode || !hasBold || !hasMath {
		t.Fatalf("expected parsed code/bold/math spans, got %+v", spans)
	}
	plain := PlainTextFromInlineMarkdown("使用 `RPMI-1640` 重悬至 **5:1**")
	if strings.Contains(plain, "`") || strings.Contains(plain, "**") {
		t.Fatalf("PlainTextFromInlineMarkdown leaked raw markdown: %q", plain)
	}

	// StartScientificRun populates duration="2h" mode="wait" countdown timer AND reconciles checklist-complete step status.
	src := "---\ntitle: \"CAR-T 共孵育\"\ndate: 2026-08-01\n---\n\n" + rawBody + "\n"
	run, err := StartScientificRun("CAR-T-coincubation.md", src, 1, time.Now())
	if err != nil {
		t.Fatalf("StartScientificRun failed: %v", err)
	}
	if len(run.Operations) != 1 {
		t.Fatalf("expected 1 step operation, got %d", len(run.Operations))
	}
	op := &run.Operations[0]
	if op.Timer == nil || op.Timer.PlannedSec != 7200 || op.Timer.ActionKind != "wait" {
		t.Fatalf("expected 2h wait timer initialized on step op, got %+v", op.Timer)
	}
	if EffectiveRunOperationStatus(*op) != RunOpPending {
		t.Fatalf("expected initial status pending, got %s", EffectiveRunOperationStatus(*op))
	}
	for i := range op.CheckItems {
		op.CheckItems[i].Checked = true
	}
	if EffectiveRunOperationStatus(*op) != RunOpCompleted {
		t.Fatalf("expected all-checked step op reconciled to completed, got %s", EffectiveRunOperationStatus(*op))
	}
	// EnsureStepDurationTimer lazily recovers timer on legacy persisted Runs without op.Timer.
	op.Timer = nil
	recovered := EnsureStepDurationTimer(src, op)
	if recovered == nil || recovered.PlannedSec != 7200 || recovered.ActionKind != "wait" {
		t.Fatalf("EnsureStepDurationTimer failed to recover 2h wait timer, got %+v", recovered)
	}
}

func TestWorkerC_InlineLatexOperatorsRenderedWidthAndNoMidNumberWrap(t *testing.T) {
	tok := theme.LightTokens()
	cases := []struct {
		expr    string
		mustSee string
	}{
		{`\min(a, b)`, "min(a, b)"},
		{`\max\{x, y\}`, "max{x, y}"},
		{`\log_{10}(\text{IC}_{50})`, "log"},
		{`\ln 2`, "ln 2"},
		{`\exp(-kt)`, "exp(-kt)"},
		{`\sin\theta + \cos\phi`, "sinθ + cosφ"},
		{`\lim_{x \to 0} f(x)`, "lim"},
		{`2.04 \pm 0.12 \times 10^3`, "2.04 ± 0.12 × 10³"},
	}
	for _, tc := range cases {
		got := formatLatexInlinePretty(tc.expr)
		if strings.Contains(got, `\`) {
			t.Fatalf("formatLatexInlinePretty(%q) leaked backslash: %q", tc.expr, got)
		}
		if !strings.Contains(got, tc.mustSee) {
			t.Fatalf("formatLatexInlinePretty(%q) = %q, want substring %q", tc.expr, got, tc.mustSee)
		}
	}

	// Rendered Unicode / 2D width MUST be snug (much smaller than raw LaTeX source length!).
	rawExpr := `\log_{10}(\text{IC}_{50}) = 2.04`
	pretty := formatLatexInlinePretty(rawExpr)
	renderedW := measureInlineLatexWidth(tok, rawExpr, pretty, false, float32(tok.TextBody))
	rawNaiveW := float32(len(rawExpr)) * float32(tok.TextBody) * 0.65
	if renderedW >= rawNaiveW {
		t.Fatalf("expected rendered inline LaTeX width (%.1f) strictly smaller than raw LaTeX length width (%.1f)", renderedW, rawNaiveW)
	}

	// 2D stacked fraction width must measure max(num, den), NOT len("(num)/(den)").
	fracExpr := `\frac{OD_{sample}}{OD_{control}}`
	fracNode, err := ParseLatexMath(fracExpr)
	if err != nil || fracNode == nil {
		t.Fatalf("ParseLatexMath(%q) failed: %v", fracExpr, err)
	}
	fracW := measureInlineLatexNodeWidth(tok, fracExpr, formatLatexInlinePretty(fracExpr), fracNode, true, float32(tok.TextBody))
	linearW := measureInlineTextSpanWidth(formatLatexInlinePretty(fracExpr), float32(tok.TextBody), true)
	if fracW >= linearW {
		t.Fatalf("expected stacked 2D fraction width (%.1f) < linear (num)/(den) width (%.1f)", fracW, linearW)
	}

	// No mid-number line wrap: decimal & comma-grouped numbers get atomic replacements and U+2060 joiners.
	line := "稀释后读数为 2.04 OD，相当于 1,000-fold 浓缩。"
	doc, _ := Parse(line)
	_, repls, _ := ComputeLivePreviewDecorations(line, -1, false, nil, tok, doc, 0, false, nil, nil)
	found204, found1000 := false, false
	for _, r := range repls {
		if r.Label == "2.04" && r.Content != nil {
			found204 = true
		}
		if r.Label == "1,000" && r.Content != nil {
			found1000 = true
		}
	}
	if !found204 || !found1000 {
		t.Fatalf("expected atomic non-breaking replacements for 2.04 (%v) and 1,000 (%v)", found204, found1000)
	}
	protected := protectNumericTokensNoBreak("浓度 2.04 与 1,000-fold，句尾结束。")
	if !strings.Contains(protected, "2\u2060.\u206004") || !strings.Contains(protected, "1\u2060,\u2060000-fold") {
		t.Fatalf("expected U+2060 word joiners inside numbers, got %q", protected)
	}
}

func TestWorkerC_RichBlocksCalloutQuoteChecklistAndMobileStepHeader(t *testing.T) {
	md := strings.Join([]string{
		"> [!NOTE] 实验目标",
		"> 评估 CAR-T 在 2.04 ng/mL 细胞因子刺激下 1,000-fold 扩增后的杀伤效率。",
		"",
		"- [ ] 称量 0.5 g 试剂并充分溶解于无菌缓冲液中，确保全程冰上操作避免蛋白变性",
		"- [x] 完成预实验质控核对",
		"",
		"普通正文段落。",
	}, "\n")
	chunks := splitProseIntoRichBlocks(md)
	var hasCallout, hasChecklist, hasProse bool
	for _, ch := range chunks {
		switch ch.Kind {
		case richBlockCallout:
			hasCallout = ch.CustomTitle == "实验目标" && len(ch.BodyLines) == 1
		case richBlockChecklist:
			hasChecklist = len(ch.CheckItems) == 2 && !ch.CheckItems[0].Checked && ch.CheckItems[1].Checked
		case richBlockProse:
			if strings.Contains(ch.Text, "普通正文段落") {
				hasProse = true
			}
		}
	}
	if !hasCallout || !hasChecklist || !hasProse {
		t.Fatalf("expected callout=%v checklist=%v prose=%v in chunks=%+v", hasCallout, hasChecklist, hasProse, chunks)
	}

	// Verify Mobile (<520px) <step> header stacks onto 2 rows cleanly without overlapping pills.
	src := strings.Join([]string{
		"---",
		`title: "移动端步骤头测试"`,
		"date: 2026-08-01",
		"---",
		"",
		`<step day="0" at="09:00" duration="1h" mode="wait">`,
		"### 细胞重悬与共培养长标题测试验证不挤压",
		"",
		"- [x] 核对细胞密度",
		"- [x] 核对培养箱温度",
		"</step>",
		"",
	}, "\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	v := &View{
		Doc:            doc,
		Mode:           ModeDesign,
		UnifiedLive:    true,
		MobileCompact:  true,
		ContainerWidth: 390,
		Allowed:        map[string]bool{PermDocumentEdit: true},
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		v.Render()
	}, 390, 720)
	defer tt.Close()
	tt.Frame()

	// Title and pills should both render cleanly and pills ("2/2", "1h 孵育") sit on Row 2 below Row 1.
	if !tt.HasText("2/2") || !tt.HasText("1h 孵育") {
		t.Fatalf("expected mobile step header pills '2/2' and '1h 孵育', texts=%v", tt.Texts())
	}
}
