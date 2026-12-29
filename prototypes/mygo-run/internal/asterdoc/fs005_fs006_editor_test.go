package asterdoc

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/theme"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestFS005_InsertRendersImmediatelyZeroYAMLShock(t *testing.T) {
	// 1. Insert ```asterlab at EOF via InsertTopLevelModuleInSource + RequestFocusAfterInsertedBlock:
	//    must normalize trailing newline, place caret strictly on CloseLine + 1, and mount editor.Block immediately!
	baseSrc := "---\ntitle: 插入即渲染测试\n---\n\n实验正文第一行"
	v, tt, entry := mountUnifiedNativeDoc(t, baseSrc, "", false, 960, 720)
	st := entry.state

	blk := DefaultStarterBlockWithPrefs(v.Doc, "", "plate", 12, 10)
	nextSrc, createdID, err := InsertTopLevelModuleInSource(v.Doc.Source, len(v.Doc.Source), blk)
	if err != nil {
		t.Fatalf("InsertTopLevelModuleInSource failed: %v", err)
	}
	nextSrc = v.RequestFocusAfterInsertedBlock(nextSrc, createdID, len(v.Doc.Source))
	if !strings.HasSuffix(nextSrc, "```\n") {
		t.Fatalf("expected trailing newline after closing fence so CloseLine+1 exists, got tail=%q", nextSrc[max(0, len(nextSrc)-20):])
	}
	if d, err := ParseResilient(nextSrc); err == nil && d != nil {
		v.Doc = d
	}
	v.Invalidate()
	tt.Frame()
	tt.Frame()

	buf := st.Buffer.String()
	fences := scanInlineAsterlabModules(buf, v.Doc, entry.docOffset)
	if len(fences) != 1 {
		t.Fatalf("expected 1 inline asterlab fence, got %d", len(fences))
	}
	curLine := st.CursorPos().Line
	if curLine <= fences[0].CloseLine {
		t.Fatalf("caret landed inside/on closing fence (line=%d <= CloseLine=%d); must be strictly CloseLine+1!", curLine, fences[0].CloseLine)
	}
	foundBlock := false
	for _, b := range entry.baseBlocks {
		if strings.HasPrefix(fmt.Sprint(b.Key), "mod-blk:plate:") {
			foundBlock = true
			break
		}
	}
	if !foundBlock {
		t.Fatalf("inserted scientific block failed to render immediately as editor.Block (blocks=%+v)", entry.baseBlocks)
	}

	// 2. EnsureBlockTrailingNewline inside <step> inserts a blank line before </step> so caret stays inside step without touching </step>.
	stepInsertSrc := "---\ntitle: Step内插入\n---\n\n<step>\n### 1. 配液\n```mermaid\ngraph TD\n  A --> B\n```\n</step>"
	normStep, afterOff := EnsureBlockTrailingNewline(stepInsertSrc, "", strings.Index(stepInsertSrc, "```mermaid"))
	if !strings.Contains(normStep, "```\n\n</step>") {
		t.Fatalf("expected blank line between closing mermaid fence and </step>, got:\n%s", normStep)
	}
	if afterOff < 0 || afterOff >= len(normStep) || normStep[afterOff] != '\n' {
		t.Fatalf("expected afterOffset (%d) to land on blank line between ``` and </step>, got char=%q", afterOff, normStep[afterOff:min(len(normStep), afterOff+10)])
	}

	// 3. RequestFocusTailProse() when doc ends on closing ``` fence must NOT trim caret back onto CloseLine!
	v.RequestFocusTailProse()
	v.Invalidate()
	tt.Frame()
	if st.CursorPos().Line <= fences[0].CloseLine {
		t.Fatalf("RequestFocusTailProse() trimmed caret back onto CloseLine (%d <= %d)", st.CursorPos().Line, fences[0].CloseLine)
	}
}

func TestFS005_SciBlockFormEditPerModuleEchoSuppressionZeroFocusLoss(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: 表单自回声隔离测试",
		"---",
		"",
		"```asterlab",
		"kind: calculator",
		"id: calc-a",
		"schema: 1",
		"title: 细胞接种计算",
		"mode: seeding",
		"inputs:",
		"  source_mode: manual",
		"  target_well_count: 12",
		"  target_cells_per_well: 5000",
		"  volume_per_well_ul: 100",
		"  overage_pct: 10",
		"```",
		"",
		"```asterlab",
		"kind: calculator",
		"id: calc-b",
		"schema: 1",
		"title: 连续稀释",
		"mode: serial_dilution",
		"inputs:",
		"  top_conc: 100",
		"  dilution_factor: 2",
		"  steps_count: 6",
		"  step_volume_ul: 200",
		"```",
		"",
	}, "\n")

	v, tt, entry := mountUnifiedNativeDoc(t, src, "", false, 1024, 900)
	stA := v.inlineModStates["calc-a"]
	stB := v.inlineModStates["calc-b"]
	if stA == nil || stB == nil || !stA.Mounted || !stB.Mounted {
		t.Fatalf("expected both calc-a and calc-b mounted in inlineModStates, got A=%+v B=%+v", stA, stB)
	}
	revA0 := stA.RevSig.Peek()
	revB0 := stB.RevSig.Peek()

	// 1. Self-reactive edit inside calc-a (e.g. typing overage_pct = 20 in TextBox):
	//    MUST suppress self-echo (revA unchanged, revB unchanged) while syncing v.Doc & st.Buffer quietly!
	v.emitModuleSelfEdit("calc-a", map[string]any{
		"inputs": map[string]any{
			"source_mode":           "manual",
			"target_well_count":     12,
			"target_cells_per_well": 5000,
			"volume_per_well_ul":    100,
			"overage_pct":           20,
		},
	})
	tt.Frame()

	if stA.RevSig.Peek() != revA0 {
		t.Fatalf("self-reactive edit bumped editing module RevSig (%d -> %d); must stay unchanged to preserve focus/IME", revA0, stA.RevSig.Peek())
	}
	if stB.RevSig.Peek() != revB0 {
		t.Fatalf("self-reactive edit bumped sibling module RevSig (%d -> %d)", revB0, stB.RevSig.Peek())
	}
	if !strings.Contains(v.Doc.Source, "overage_pct: 20") {
		t.Fatalf("expected v.Doc.Source updated with overage_pct: 20")
	}
	if !strings.Contains(entry.state.Buffer.String(), "overage_pct: 20") {
		t.Fatalf("expected unified editor Rope buffer quietly synced with overage_pct: 20")
	}

	// 2. External mutation (Undo / Agent write) to calc-a MUST bump ONLY calc-a's RevSig, leaving sibling calc-b untouched!
	extSrc := strings.Replace(v.Doc.Source, "overage_pct: 20", "overage_pct: 35", 1)
	dExt, err := ParseResilient(extSrc)
	if err != nil {
		t.Fatalf("ParseResilient failed: %v", err)
	}
	v.Doc = dExt
	v.syncInlineModuleRevs(nil)
	if stA.RevSig.Peek() != revA0+1 {
		t.Fatalf("expected external edit to bump calc-a RevSig to %d, got %d", revA0+1, stA.RevSig.Peek())
	}
	if stB.RevSig.Peek() != revB0 {
		t.Fatalf("external edit to calc-a must NOT bump sibling calc-b RevSig (%d -> %d)", revB0, stB.RevSig.Peek())
	}
}

func TestFS005_DragSelectAcrossHeightDiffZeroFlicker(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: 跨块拖选防闪烁测试",
		"---",
		"",
		"顶部段落第一行",
		"",
		"```asterlab",
		"kind: group_table",
		"id: gt-drag",
		"schema: 1",
		"rows:",
		"  - {id: g1, name: 对照组, role: control}",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: plate-drag",
		"schema: 1",
		"title: 12 孔测试板",
		"format: 12",
		"groups:",
		"  g1: [A1, A2]",
		"```",
		"",
		"底部段落最后一行",
		"",
	}, "\n")

	v, tt, entry := mountUnifiedNativeDoc(t, src, "", false, 980, 960)
	st := entry.state
	buf := st.Buffer.String()
	mods := scanInlineAsterlabModules(buf, v.Doc, entry.docOffset)
	if len(mods) < 2 {
		t.Fatalf("expected 2 asterlab fences (group_table + plate), got %d", len(mods))
	}
	modOpen := mods[1].OpenLineStart
	modCloseRaw := mods[1].CloseRawEnd

	edRect := entry.edEl.Bounds()
	// Start below plate block (point 1), drag smoothly upward across plate (point 2) to top line (point 3).
	botOff := strings.Index(buf, "底部段落")
	botRect, okB := st.Rect(botOff)
	topRect, okT := st.Rect(0)
	if !okB || !okT {
		t.Fatalf("failed to resolve top/bottom rects: top=%v bottom=%v", okT, okB)
	}
	pt1 := ui.Point{X: edRect.X + 40, Y: edRect.Y + botRect.Y + 4}
	pt3 := ui.Point{X: edRect.X + 4, Y: edRect.Y + topRect.Y + 4}

	// Simulate pointer down + intermediate moves while verifying plate block stays mounted (NEVER unfolds mid-drag!).
	st.OnInput(editor.InputEvent{Kind: editor.InputPointerDown, Button: 0, Clicks: 1, X: pt1.X - edRect.X, Y: pt1.Y - edRect.Y})
	for step := 1; step <= 4; step++ {
		frac := float32(step) / 4.0
		curY := (pt1.Y - edRect.Y) + ((pt3.Y - edRect.Y) - (pt1.Y - edRect.Y))*frac
		st.OnInput(editor.InputEvent{Kind: editor.InputPointerMove, Button: 0, X: 20, Y: curY})
		// Simulate MyGo selection updating across the block mid-drag
		midHead := max(0, botOff-int(float32(botOff)*frac))
		st.Select(botOff+6, midHead)
		tt.Frame()
		foundPlate := false
		for _, b := range entry.baseBlocks {
			if strings.HasPrefix(fmt.Sprint(b.Key), "mod-blk:plate:plate-drag:") {
				foundPlate = true
				break
			}
		}
		if !foundPlate {
			t.Fatalf("step %d mid-drag: plate block unfolded into raw YAML during pointerDragging! (causes 60Hz oscillation)", step)
		}
	}
	st.OnInput(editor.InputEvent{Kind: editor.InputPointerUp, Button: 0, X: pt3.X - edRect.X, Y: pt3.Y - edRect.Y})
	tt.Frame()

	// After PointerUp: underlying selection MUST cover complete [OpenLineStart, CloseRawEnd) for atomic Ctrl+C / Backspace!
	sel := st.Selection()
	lo, hi := sel.Start(), sel.End()
	if lo > hi {
		lo, hi = hi, lo
	}
	if lo > modOpen || hi < modCloseRaw {
		t.Fatalf("expected post-drag selection [%d,%d) to cover full block [%d,%d)", lo, hi, modOpen, modCloseRaw)
	}
	if entry.dragSelSig.Peek()[0] != 1 {
		t.Fatalf("expected translucent drag selection overlay active after drag across block, got %+v", entry.dragSelSig.Peek())
	}
}

func TestFS006_TerminologyUniformLinesAndMinimalistLatex(t *testing.T) {
	// 1. ActionWait terminology strictly unified to 「等待」 (zero 「孵育」).
	if got := FormatStepDurationModeBadge(&StepNode{DurationMin: 120, Mode: ActionWait}); got != "2h 等待" {
		t.Fatalf("FormatStepDurationModeBadge(2h wait) = %q, want %q", got, "2h 等待")
	}
	if got := FormatStepDurationModeBadge(&StepNode{Mode: ActionWait}); got != "等待" {
		t.Fatalf("FormatStepDurationModeBadge(wait) = %q, want %q", got, "等待")
	}

	// 2. Uniform line height: interior blank lines MUST NOT receive 0.52x compression.
	tok := theme.GetTokens(nil)
	blankSrc := "第一段正文\n\n\n第二段正文"
	styles, _, _ := ComputeLivePreviewDecorations(blankSrc, -1, false, nil, tok, nil, 0, false, nil, nil)
	for _, ls := range styles {
		if ls.Line == 1 || ls.Line == 2 {
			t.Fatalf("blank line %d received compressed LineStyle %+v; FS-2026-006 requires uniform line height", ls.Line, ls)
		}
	}

	// 3. Minimalist inline & multi-line LaTeX:
	//    - Rendered: transparent Math Serif, Height(Fill)
	//    - Editing (caret inside): TokenRegexp italic+accent tint, ZERO floating popup
	//    - Escaped \$10 to \$20: never parsed as math
	mathSrc := strings.Join([]string{
		"体积 $V = \\pi r^2 h$ 且价格 \\$10 到 \\$20",
		"$$",
		"E = mc^2",
		"$$",
	}, "\n")
	frameInact := &liveFrameDecorCtx{}
	_, replsInact, _, _, blocksInact, _ := computeLivePreviewDecorationsEx(
		mathSrc, -1, -1, -1, false, nil, tok, nil, 0, false, nil, nil, nil, nil, nil, nil, nil, nil, frameInact,
	)
	hasInlineMath := false
	for _, r := range replsInact {
		if strings.Contains(r.Label, "π") {
			hasInlineMath = true
		}
		if strings.Contains(r.Label, "10") {
			t.Fatalf("escaped currency \\$10 accidentally parsed as math: %+v", r)
		}
	}
	if !hasInlineMath {
		t.Fatalf("expected inline LaTeX replacement for $V = \\pi r^2 h$")
	}
	hasDisplayBlock := false
	for _, b := range blocksInact {
		if strings.HasPrefix(fmt.Sprint(b.Key), "math-blk:") {
			hasDisplayBlock = true
		}
	}
	if !hasDisplayBlock {
		t.Fatalf("expected multi-line $$ block rendered as editor.Block, blocks=%+v", blocksInact)
	}

	// Caret inside inline $V = \pi r^2 h$ -> unfolds source with TokenRegexp semantic token!
	mathOff := strings.Index(mathSrc, "V =")
	frameEdit := &liveFrameDecorCtx{}
	_, replsEdit, _, _, _, _ := computeLivePreviewDecorationsEx(
		mathSrc, 0, mathOff, mathOff, true, nil, tok, nil, 0, false, nil, nil, nil, nil, nil, nil, nil, nil, frameEdit,
	)
	for _, r := range replsEdit {
		if strings.Contains(r.Label, "π") {
			t.Fatalf("expected touched inline math to unfold source, got %+v", r)
		}
	}
	foundRegexpTok := false
	for _, stTok := range frameEdit.semToks {
		if stTok.Kind == editor.TokenRegexp && stTok.Start <= mathOff && stTok.End > mathOff {
			foundRegexpTok = true
		}
	}
	if !foundRegexpTok {
		t.Fatalf("expected TokenRegexp italic+accent semantic token for active inline LaTeX, got %+v", frameEdit.semToks)
	}
}

func TestFS006_Full22ItemMarkdownMatrix(t *testing.T) {
	tok := theme.GetTokens(nil)
	src := strings.Join([]string{
		"##### 五级标题",
		"###### 六级标题",
		"包含 **粗体**、__下划线粗__、*斜体*、_下划线斜_、***粗斜***、a_b_c、~~删除线~~、==荧光高亮==、`inline **code**`、%%隐藏注释%% 与 \\*转义星号\\*",
		"链接 [官方指南](https://asterlab.party) 与非法 [XSS](javascript:alert(1))",
		"标签 #水凝胶 与 #课题/水凝胶，排除 #fff #1a2b3c #123 https://a.com#sec \\#notTag",
		"化学式 H<sub>2</sub>O 与 Ca<sup>2+</sup>，按键 <kbd>Ctrl</kbd> 换行<br/>，安全拦截 <script>x</script> <sup onclick=\"x\">no</sup>",
		"> [!abstract] 摘要",
		"> [!success] 成功",
		"> [!question] 疑问",
		"> [!failure] 失败",
		"> [!bug] 缺陷",
		"> [!example] 示例",
		"> [!quote] 引用",
		">> 二级嵌套引用",
		"- 一级无序列表",
		"1. 一级有序列表",
		"```go",
		"fmt.Println(\"hi\")",
		"```",
	}, "\n")

	frame := &liveFrameDecorCtx{}
	styles, repls, _, _, _, _ := computeLivePreviewDecorationsEx(
		src, -1, -1, -1, false, nil, tok, nil, 0, true, nil, nil, nil, nil, nil, nil, nil, nil, frame,
	)

	// 1. H5 & H6 headings styled
	var hasH5, hasH6 bool
	for _, ls := range styles {
		if ls.Line == 0 && ls.Font.Weight >= 600 {
			hasH5 = true
		}
		if ls.Line == 1 && ls.Font.Weight >= 600 {
			hasH6 = true
		}
	}
	if !hasH5 || !hasH6 {
		t.Fatalf("expected H5 & H6 LineStyles, got hasH5=%v hasH6=%v", hasH5, hasH6)
	}

	// 2. Semantic tokens: Strong, Emphasis, Inserted (bold+italic), Deleted (strike), Code, Link; NO italic on a_b_c!
	abcStart := strings.Index(src, "a_b_c")
	var hasStrong, hasEmph, hasBoldItalic, hasDel, hasCode, hasLink bool
	for _, tk := range frame.semToks {
		if tk.Start >= abcStart && tk.End <= abcStart+len("a_b_c") {
			t.Fatalf("intra-word a_b_c must NOT be styled as emphasis: %+v", tk)
		}
		switch tk.Kind {
		case editor.TokenStrong:
			hasStrong = true
		case editor.TokenEmphasis:
			hasEmph = true
		case editor.TokenInserted:
			hasBoldItalic = true
		case editor.TokenDeleted:
			hasDel = true
		case editor.TokenCode:
			hasCode = true
		case editor.TokenLink:
			hasLink = true
		}
	}
	if !hasStrong || !hasEmph || !hasBoldItalic || !hasDel || !hasCode || !hasLink {
		t.Fatalf("missing semantic tokens: strong=%v emph=%v bi=%v del=%v code=%v link=%v", hasStrong, hasEmph, hasBoldItalic, hasDel, hasCode, hasLink)
	}

	// 3. TextBackgrounds for ==highlight== and `code`, LineBackground for ```go fence
	if len(frame.textBgs) < 2 {
		t.Fatalf("expected TextBackgrounds for inline code and ==highlight==, got %+v", frame.textBgs)
	}
	if len(frame.lineBgs) != 1 {
		t.Fatalf("expected 1 LineBackground for fenced code block, got %+v", frame.lineBgs)
	}

	// 4. Replacements check: comment hidden, javascript: link NOT hidden, tags isolated, academic HTML rendered, <script> ignored, all callouts mapped, nested blockquote rendered
	jsPos := strings.Index(src, "[XSS](javascript:")
	scriptPos := strings.Index(src, "<script>")
	commentPos := strings.Index(src, "%%隐藏注释%%")
	var hidComment, hasTag1, hasTag2, hasSup, hasSub, hasKbd, hasNestedBQ bool
	calloutLabels := map[string]bool{}
	for _, r := range repls {
		if r.Start == commentPos && r.End == commentPos+len("%%隐藏注释%%") && r.Text == "" {
			hidComment = true
		}
		if r.Start >= jsPos && r.Start < jsPos+len("[XSS](javascript:alert(1))") {
			t.Fatalf("unsafe javascript: URL must NOT be rendered as link replacement: %+v", r)
		}
		if r.Start >= scriptPos && r.Start < scriptPos+len("<script>x</script>") {
			t.Fatalf("unsafe <script> tag must NOT be rendered as HTML replacement: %+v", r)
		}
		switch r.Label {
		case "#水凝胶":
			hasTag1 = true
		case "#课题/水凝胶":
			hasTag2 = true
		case "#fff", "#1a2b3c", "#123", "#sec", "#notTag":
			t.Fatalf("non-tag %q was falsely rendered as inline tag!", r.Label)
		case "2+":
			hasSup = true
		case "2":
			hasSub = true
		case "Ctrl":
			hasKbd = true
		case "引用":
			if r.Width >= float32(tok.Spacing24) {
				hasNestedBQ = true
			}
		case "摘要", "完成", "疑问", "失败", "缺陷", "示例":
			calloutLabels[r.Label] = true
		}
	}
	if !hidComment || !hasTag1 || !hasTag2 || !hasSup || !hasSub || !hasKbd || !hasNestedBQ {
		t.Fatalf("missing inline matrix renders: comment=%v tag1=%v tag2=%v sup=%v sub=%v kbd=%v nestedBQ=%v",
			hidComment, hasTag1, hasTag2, hasSup, hasSub, hasKbd, hasNestedBQ)
	}
	for _, wantC := range []string{"摘要", "完成", "疑问", "失败", "缺陷", "示例"} {
		if !calloutLabels[wantC] {
			t.Fatalf("missing Obsidian callout label %q (got=%+v)", wantC, calloutLabels)
		}
	}

	// 5. Active-line unordered & ordered list rendering + Enter/Tab/Shift+Tab keyboard flows!
	listSrc := "---\ntitle: 列表测试\n---\n\n- 第一项\n1. 编号一\n> 引用第一行"
	_, tt, entry := mountUnifiedNativeDoc(t, listSrc, "", false, 900, 560)
	st := entry.state
	buf := st.Buffer.String()

	// Caret after `- 第一项`: bullet `•` MUST still render on the active line!
	endFirst := strings.Index(buf, "\n1. ")
	entry.edEl.Focus(ui.FocusOptions{PreventScroll: true})
	st.Select(endFirst, endFirst)
	tt.Frame()
	hasActiveBullet := false
	for _, r := range entry.baseRepls {
		if r.Text == "•" && r.Start < endFirst {
			hasActiveBullet = true
		}
	}
	if !hasActiveBullet {
		t.Fatalf("unordered list bullet MUST remain rendered on active line when caret is after prefix")
	}

	// Press Enter on `- 第一项` -> continues `- `
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !strings.Contains(st.Buffer.String(), "- 第一项\n- ") {
		t.Fatalf("Enter on unordered list should continue '- ', got:\n%s", st.Buffer.String())
	}
	// Press Tab -> indents to `  - `
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !strings.Contains(st.Buffer.String(), "\n  - ") {
		t.Fatalf("Tab on list item should indent by 2 spaces, got:\n%s", st.Buffer.String())
	}
	// Press Enter on empty `  - ` -> dedents 1 level to `- `
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if strings.Contains(st.Buffer.String(), "\n  - ") || !strings.Contains(st.Buffer.String(), "- 第一项\n- ") {
		t.Fatalf("Enter on empty indented list item should dedent 1 level, got:\n%s", st.Buffer.String())
	}
	// Press Enter again on empty `- ` -> clears prefix cleanly
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if strings.Contains(st.Buffer.String(), "- 第一项\n- ") {
		t.Fatalf("Enter on empty level-0 list item should clear prefix, got:\n%s", st.Buffer.String())
	}

	// Ordered list `1. 编号一` + Enter -> auto-increments `2. `
	buf = st.Buffer.String()
	endOrd := strings.Index(buf, "\n> 引用")
	st.Select(endOrd, endOrd)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !strings.Contains(st.Buffer.String(), "1. 编号一\n2. ") {
		t.Fatalf("Enter on ordered list item should auto-increment to '2. ', got:\n%s", st.Buffer.String())
	}

	// Blockquote `> 引用第一行` + Enter -> continues `> `
	buf = st.Buffer.String()
	st.Select(len(buf), len(buf))
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !strings.HasSuffix(st.Buffer.String(), "> 引用第一行\n> ") {
		t.Fatalf("Enter on blockquote should continue '> ', got:\n%s", st.Buffer.String())
	}
}

func TestFS003_MermaidBlockInlineRenderAndUnfold(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: Mermaid 原生内嵌测试",
		"---",
		"",
		"流程说明：",
		"",
		"```mermaid",
		"flowchart LR",
		"  A[样本准备] --> B[96孔板接种]",
		"```",
		"",
		"末尾正文",
		"",
	}, "\n")

	v, tt, entry := mountUnifiedNativeDoc(t, src, "", false, 980, 760)
	st := entry.state
	tt.Frame()

	foundMermaid := false
	for _, b := range entry.baseBlocks {
		if strings.HasPrefix(fmt.Sprint(b.Key), "mermaid-blk:0:") {
			foundMermaid = true
			break
		}
	}
	if !foundMermaid {
		t.Fatalf("expected fenced ```mermaid block rendered as native editor.Block, blocks=%+v", entry.baseBlocks)
	}
	if v.mermaidStates["mermaid:0"] == nil {
		t.Fatalf("expected persistent mermaidview.State cached under mermaid:0")
	}

	// Navigating caret inside the mermaid fence unfolds raw source in-place.
	buf := st.Buffer.String()
	inOff := strings.Index(buf, "flowchart LR")
	entry.edEl.Focus(ui.FocusOptions{PreventScroll: true})
	st.Select(inOff, inOff)
	tt.Frame()
	for _, b := range entry.baseBlocks {
		if strings.HasPrefix(fmt.Sprint(b.Key), "mermaid-blk:0:") {
			t.Fatalf("expected mermaid block to unfold into raw source when caret enters fence")
		}
	}

	// Moving caret away folds it right back with cached State intact.
	endOff := strings.Index(buf, "末尾正文")
	st.Select(endOff, endOff)
	tt.Frame()
	reFolded := false
	for _, b := range entry.baseBlocks {
		if strings.HasPrefix(fmt.Sprint(b.Key), "mermaid-blk:0:") {
			reFolded = true
			break
		}
	}
	if !reFolded {
		t.Fatalf("expected mermaid block to re-fold once caret exits fence")
	}

	// Dispose releases cached mermaidview states cleanly.
	v.Dispose()
	if v.mermaidStates != nil {
		t.Fatalf("expected Dispose() to release mermaidStates cache")
	}
}

func TestFE001_FE004_UnifiedHostWiring(t *testing.T) {
	// 1. FE-2026-004: safe BaseDir default wiki preview loader + path traversal guard.
	tmp := t.TempDir()
	noteBody := "---\ntitle: 目标方案\ndate: 2026-12-29\n---\n\n# 实验背景\n\n这里是关键步骤摘要。\n"
	if err := os.WriteFile(filepath.Join(tmp, "target-note.md"), []byte(noteBody), 0o644); err != nil {
		t.Fatalf("write note fixture: %v", err)
	}
	v := &View{BaseDir: tmp, VaultCompletionTargets: []string{"target-note.md"}}
	data, ok := v.defaultLoadWikiPreview("target-note", "实验背景")
	if !ok || !data.Exists || data.Title != "目标方案" || !strings.Contains(data.MarkdownBody, "关键步骤摘要") {
		t.Fatalf("unexpected defaultLoadWikiPreview result: ok=%v data=%+v", ok, data)
	}
	if _, travOK := v.resolveWikiNotePath("../outside.md"); travOK {
		t.Fatalf("path traversal outside BaseDir must be rejected")
	}
	if miss, okMiss := v.defaultLoadWikiPreview("no-such-note", ""); !okMiss || miss.Exists {
		t.Fatalf("expected missing note Exists=false, ok=%v data=%+v", okMiss, miss)
	}

	// 2. FE-2026-001: Right-click in BottomPadding below a <step> MUST NOT leak step menu items,
	//    and InlineCalcCard closes cleanly on Escape without mutating the document.
	src := "---\ntitle: BottomPadding 隔离测试\n---\n\n<step id=\"s1\" duration=\"30m\">\n### 01 混匀\n轻柔吹打混匀。\n</step>\n"
	vDoc, tt, entry := mountUnifiedNativeDoc(t, src, "", false, 960, 720)
	vDoc.BaseDir = tmp
	st := entry.state
	tt.Frame()

	edRect := entry.edEl.Bounds()
	textBottom := float32(st.LineTop(st.Buffer.LineCount()) - st.ScrollY())
	belowPt := ui.Point{X: edRect.X + 40, Y: edRect.Y + textBottom + 24}
	entry.lastPointerPt = ui.Point{X: 40, Y: textBottom + 24}
	entry.pointerInside = true
	tt.RightClickAt(belowPt)
	tt.Frame()
	for _, leaked := range []string{"时间与时长", "切换 人工 / 等待", "解散步骤"} {
		if tt.HasText(leaked) {
			t.Fatalf("BottomPadding right-click leaked step menu item %q (texts=%v)", leaked, tt.Texts())
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Verify InlineCalcCard open + Esc close leaves source untouched.
	origSrc := vDoc.Doc.Source
	dm, okDM := ResolveDilutionForSelection("1:10 100 uL", 0, len("1:10 100 uL"), nil)
	if !okDM {
		t.Fatalf("expected 1:10 100 uL to resolve as generic dilution")
	}
	vDoc.ensureInlineCalcCard().Show(dm, ui.Rect{X: 120, Y: 120, W: 60, H: 20})
	tt.Frame()
	if !vDoc.inlineCalcCard.OpenSig.Peek() {
		t.Fatalf("expected InlineCalcCard open")
	}
	entry.edEl.Focus(ui.FocusOptions{PreventScroll: true})
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if vDoc.inlineCalcCard.OpenSig.Peek() {
		t.Fatalf("expected Escape to dismiss InlineCalcCard")
	}
	if vDoc.Doc.Source != origSrc {
		t.Fatalf("dismissing InlineCalcCard must not mutate document source")
	}
}


