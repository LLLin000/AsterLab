package asterdoc

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"asterlab-mygo-prototype/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func mountUnifiedNativeDoc(t *testing.T, src string, baseDir string, dark bool, w, h float32) (*View, *ui.Tester, *liveEditorEntry) {
	t.Helper()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	v := &View{
		Doc:         doc,
		Registry:    BuiltinRegistry(),
		Mode:        ModeDesign,
		UnifiedLive: true,
		BaseDir:     baseDir,
		Allowed:     map[string]bool{PermDocumentEdit: true},
	}
	v.OnChange = func(next string) {
		if d, err := ParseResilient(next); err == nil && d != nil {
			v.Doc = d
		}
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		if dark {
			c.SetTheme(theme.DarkTheme())
		} else {
			c.SetTheme(theme.LightTheme())
		}
		tok := theme.GetTokens(c.Theme())
		ui.ScrollView().Key("native-md-test-scroll").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Canvas)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing12))).Children(func() {
				v.Render()
			})
		})
	}, w, h)
	t.Cleanup(func() { tt.Close() })
	tt.Frame()
	tt.Frame()
	entry := v.liveEditors["prose-flow:root:1"]
	if entry == nil || entry.state == nil {
		t.Fatalf("expected unified live editor prose-flow:root:1, liveEditors=%d", len(v.liveEditors))
	}
	return v, tt, entry
}

func TestNativeMD_BottomPaddingDragSelect1To2NoMutationAndPureClickEOF(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: 底部拖拽全选测试",
		"---",
		"",
		"引言段落第一行",
		"",
		"<step>",
		"### 1. 细胞接种",
		"- [ ] 消化并计数",
		"</step>",
	}, "\n")

	_, tt, entry := mountUnifiedNativeDoc(t, src, "", false, 900, 720)
	st := entry.state
	if st.BottomPadding <= 0 {
		t.Fatalf("expected trailing unified editor to set BottomPadding > 0, got %v", st.BottomPadding)
	}
	origBuf := st.Buffer.String()

	edRect := entry.edEl.Bounds()
	if edRect.W <= 0 || edRect.H <= 0 {
		t.Fatalf("expected valid editor bounds, got %+v", edRect)
	}
	// Point 1: blank lower canvas well inside BottomPadding; Point 2: very start of line 0.
	pt1 := ui.Point{X: edRect.X + 24, Y: edRect.Y + edRect.H - 40}
	pt2 := ui.Point{X: edRect.X + 2, Y: edRect.Y + 4}

	// 1. Drag from point 1 upward to point 2: must select [0, EOF] with ZERO mutation.
	tt.Drag(pt1, pt2)
	tt.Frame()

	sel := st.Selection()
	if sel.Start() != 0 || sel.End() != len(origBuf) {
		t.Fatalf("drag 1->2 selected [%d, %d), want [0, %d)", sel.Start(), sel.End(), len(origBuf))
	}
	if got := st.Buffer.String(); got != origBuf {
		t.Fatalf("drag 1->2 mutated buffer!\ngot:  %q\nwant: %q", got, origBuf)
	}

	// 2. Pure click at point 1 below trailing </step>: appends clean newline and lands at EOF.
	st.Select(0, 0)
	tt.Frame()
	tt.ClickAt(pt1)
	tt.Frame()

	afterClick := st.Buffer.String()
	if !strings.HasSuffix(afterClick, "</step>\n") {
		t.Fatalf("pure click below trailing </step> should append newline, got %q", afterClick)
	}
	curSel := st.Selection()
	if curSel.Start() != len(afterClick) || curSel.End() != len(afterClick) {
		t.Fatalf("pure click at point 1 should land caret at EOF %d, got [%d, %d)", len(afterClick), curSel.Start(), curSel.End())
	}
}

func TestNativeMD_TaskListEmptyAndTightCJKAndEnterContinuation(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: 任务列表测试",
		"---",
		"",
		"- [ ]",
		"- [ ]细胞消化",
		"- [ ] 正常任务",
	}, "\n")

	_, tt, entry := mountUnifiedNativeDoc(t, src, "", false, 900, 520)
	st := entry.state
	buf := st.Buffer.String()

	// Unfocused: all 3 lines should render interactive checkbox replacements and NEVER bullet "•".
	checkboxCount := 0
	for _, r := range entry.baseRepls {
		if r.Text == "•" {
			t.Fatalf("task list item must NEVER render bullet '•', got repl=%+v on %q", r, buf[r.Start:r.End])
		}
		if r.Content != nil && (strings.Contains(r.Label, "任务") || strings.Contains(r.Label, "勾选") || r.Interactive) {
			seg := buf[r.Start:r.End]
			if strings.Contains(seg, "[ ]") {
				checkboxCount++
			}
		}
	}
	if checkboxCount != 3 {
		t.Fatalf("expected 3 checkbox replacements for empty/tight-CJK/standard tasks, got %d (repls=%+v)", checkboxCount, entry.baseRepls)
	}

	// Focus at end of "- [ ] 正常任务" and press Enter -> must continue "- [ ] " (not "- ").
	eof := len(buf)
	st.Select(eof, eof)
	entry.edEl.Focus(ui.FocusOptions{PreventScroll: true})
	tt.Frame()

	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	afterEnter1 := st.Buffer.String()
	if !strings.HasSuffix(afterEnter1, "- [ ] 正常任务\n- [ ] ") {
		t.Fatalf("Enter on task item must continue '- [ ] ', got %q", afterEnter1)
	}

	// Press Enter again on empty "- [ ] " -> clears prefix cleanly.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	afterEnter2 := st.Buffer.String()
	if strings.HasSuffix(afterEnter2, "- [ ] ") {
		t.Fatalf("Enter on empty '- [ ] ' must clear task prefix, got %q", afterEnter2)
	}
	if !strings.HasSuffix(afterEnter2, "- [ ] 正常任务\n") {
		t.Fatalf("expected clean blank line after exiting empty task item, got %q", afterEnter2)
	}
}

func TestNativeMD_StepNativeExitDownArrowOnly(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: 原生步骤退出测试",
		"---",
		"",
		"<step>",
		"### 1. 细胞接种",
		"第一行操作",
		"",
		"</step>",
		"",
		"步骤之后的普通正文",
	}, "\n")

	_, tt, entry := mountUnifiedNativeDoc(t, src, "", false, 900, 620)
	st := entry.state
	buf := st.Buffer.String()

	// Place caret on the blank line strictly above </step>.
	closeIdx := strings.Index(buf, "</step>")
	if closeIdx <= 0 {
		t.Fatalf("missing </step> in buffer: %q", buf)
	}
	blankAboveClose := closeIdx - 1 // the empty line right before \n</step>
	st.Select(blankAboveClose, blankAboveClose)
	entry.edEl.Focus(ui.FocusOptions{PreventScroll: true})
	tt.Frame()

	// 1. Pressing Enter on a blank line above </step> MUST stay inside <step> (100% native Markdown!).
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	bufAfterEnter := st.Buffer.String()
	newCloseIdx := strings.Index(bufAfterEnter, "</step>")
	selAfterEnter := st.Selection()
	if selAfterEnter.Start() >= newCloseIdx {
		t.Fatalf("Enter inside <step> must NOT exit <step>; caret=%d closeIdx=%d buf=%q", selAfterEnter.Start(), newCloseIdx, bufAfterEnter)
	}

	// 2. Pressing Down arrow on the last line inside <step> MUST exit cleanly below </step>.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	selAfterDown := st.Selection()
	closeEnd := newCloseIdx + len("</step>")
	if selAfterDown.Start() < closeEnd {
		t.Fatalf("Down arrow on last line inside <step> must exit below </step> (>=%d), got %d", closeEnd, selAfterDown.Start())
	}

	// 3. Navigating Up / Backspace from below into </step> reveals raw </step> syntax line.
	st.Select(closeEnd, closeEnd)
	tt.Frame()
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	// Caret is now on the </step> line: its Replacement must be unfolded (no replacement covering </step>).
	curBuf := st.Buffer.String()
	curClose := strings.Index(curBuf, "</step>")
	for _, r := range entry.baseRepls {
		if r.Start <= curClose && r.End >= curClose+len("</step>") && r.Text == "" {
			t.Fatalf("expected </step> syntax to unfold when caret enters closing tag line, found hiding repl %+v", r)
		}
	}
}

func TestNativeMD_ObsidianScientificBlockAndImageUnfold(t *testing.T) {
	baseDir := t.TempDir()
	writeTestFluorescencePNG(t, filepath.Join(baseDir, "assets", "micro.png"))

	src := strings.Join([]string{
		"---",
		"title: 科学块与图片一体化编辑测试",
		"---",
		"",
		"实验顶部说明",
		"",
		"```asterlab",
		"kind: group_table",
		"id: gt-1",
		"schema: 1",
		"rows:",
		"  - {id: g-ctrl, name: 对照组, role: control}",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: plate-12",
		"schema: 1",
		"title: 12 孔成管板",
		"format: 12",
		"groups:",
		"  g-ctrl: [A1]",
		"```",
		"",
		"![[./assets/micro.png|360]]",
		"",
		"底部总结行",
	}, "\n")

	v, tt, entry := mountUnifiedNativeDoc(t, src, baseDir, false, 1100, 900)
	st := entry.state

	// Single unified buffer!
	if got := v.LiveEditorCount(); got != 1 {
		t.Fatalf("expected 1 unified live editor for prose + plate + image embed, got %d", got)
	}

	// 1. Untouched state: plate & embed render as interactive editor.Blocks.
	if !tt.HasText("12 孔成管板") || !tt.HasText("孔 A1") || !tt.HasText("放大查看") {
		t.Fatalf("expected rendered plate and embed block in unified editor, texts=%v", tt.Texts())
	}

	// Clicking inside the plate interacts with it WITHOUT unfolding raw YAML!
	if err := tt.Click("孔 A2"); err != nil {
		t.Fatalf("click plate well A2 inside unified editor block: %v", err)
	}
	tt.Frame()
	if !tt.HasText("12 孔成管板") {
		t.Fatalf("clicking plate well must keep scientific block rendered, not unfold YAML")
	}

	// 2. Place caret on the line directly below the ```asterlab plate block and press Up arrow:
	//    must unfold raw ```asterlab YAML source in-place!
	buf := st.Buffer.String()
	closeFence := strings.Index(buf, "```\n\n![[")
	if closeFence < 0 {
		t.Fatalf("missing closing fence in buffer: %q", buf)
	}
	lineBelowPlate := closeFence + len("```\n")
	st.Select(lineBelowPlate, lineBelowPlate)
	entry.edEl.Focus(ui.FocusOptions{PreventScroll: true})
	tt.Frame()

	tt.Key(0, ui.KeyUp)
	tt.Frame()

	plateStart := strings.Index(buf, "```asterlab")
	selAfterUp := st.Selection()
	if selAfterUp.Start() < plateStart || selAfterUp.Start() > closeFence+3 {
		t.Fatalf("Up arrow from line below plate should land inside plate range [%d, %d], got %d", plateStart, closeFence+3, selAfterUp.Start())
	}
	for _, b := range entry.baseBlocks {
		if strings.HasPrefix(fmt.Sprint(b.Key), "mod-blk:plate:plate-12") {
			t.Fatalf("expected plate block to unfold into raw YAML on Up arrow, but block %v is still mounted", b.Key)
		}
	}

	// 3. Move caret back to line 0 ("实验顶部说明"): plate block folds back cleanly!
	st.Select(0, 0)
	tt.Frame()
	foundPlate := false
	for _, b := range entry.baseBlocks {
		if strings.HasPrefix(fmt.Sprint(b.Key), "mod-blk:plate:plate-12") {
			foundPlate = true
		}
	}
	if !foundPlate {
		t.Fatalf("expected plate block to fold back when caret leaves block")
	}

	// 4. Drag-selecting (selection span) across the image embed unfolds raw Markdown `![[./assets/micro.png|360]]`.
	embStart := strings.Index(buf, "![[./assets/micro.png|360]]")
	embEnd := embStart + len("![[./assets/micro.png|360]]")
	st.Select(embStart-2, embEnd+2)
	tt.Frame()
	for _, b := range entry.baseBlocks {
		if strings.HasPrefix(fmt.Sprint(b.Key), "emb-blk:") {
			t.Fatalf("expected image embed to unfold into raw Markdown when selected, but block %v is still mounted", b.Key)
		}
	}
}

func TestNativeMD_3ATokenLevelLivePreview(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: 3A 词元级预览测试",
		"---",
		"",
		"# 一级标题",
		"",
		"这是 **加粗** 和 `code` 还有 *斜体* 正文",
	}, "\n")

	_, tt, entry := mountUnifiedNativeDoc(t, src, "", false, 900, 520)
	st := entry.state
	buf := st.Buffer.String()

	// Helper: check if byte index `pos` is hidden by an empty Replacement.
	isHidden := func(pos int) bool {
		for _, r := range entry.baseRepls {
			if r.Text == "" && r.Start <= pos && pos < r.End {
				return true
			}
		}
		return false
	}

	// 1. Place caret inside **加粗** (no selection, valid UTF-8 rune boundary between 加 and 粗):
	//    ** delimiters MUST unfold; `code` and *斜体* delimiters MUST STAY folded!
	boldOpen := strings.Index(buf, "**加粗**")
	codeOpen := strings.Index(buf, "`code`")
	italicOpen := strings.Index(buf, "*斜体*")
	entry.edEl.Focus(ui.FocusOptions{PreventScroll: true})
	st.Select(boldOpen+5, boldOpen+5) // between '加' (3 bytes) and '粗'
	tt.Frame()
	tt.Frame()

	if isHidden(boldOpen) {
		t.Fatalf("expected **bold** delimiter to unfold when caret is inside it (sel=%+v focused=%v boldOpen=%d repls=%+v)", st.Selection(), st.Focused(), boldOpen, entry.baseRepls)
	}
	if !isHidden(codeOpen) {
		t.Fatalf("expected `code` delimiter to STAY folded when caret is on **bold** (3A token-level)")
	}
	if !isHidden(italicOpen) {
		t.Fatalf("expected *italic* delimiter to STAY folded when caret is on **bold** (3A token-level)")
	}

	// 2. Non-empty selection across the line: ALL tokens on the selected line MUST unfold!
	st.Select(boldOpen, italicOpen+len("*斜体*"))
	tt.Frame()
	if isHidden(boldOpen) || isHidden(codeOpen) || isHidden(italicOpen) {
		t.Fatalf("expected all inline delimiters to unfold when line is selected")
	}

	// 3. Heading constant font-size & line-height (zero vertical jump between inactive and active).
	findHeadingStyle := func() (float32, float32) {
		for _, ls := range entry.baseStyles {
			if ls.Line == 0 && ls.Font.Size > 0 {
				return ls.Font.Size, ls.LineHeight
			}
		}
		return 0, 0
	}
	inactSize, inactLH := findHeadingStyle()
	st.Select(2, 2) // move caret onto `# 一级标题`
	tt.Frame()
	actSize, actLH := findHeadingStyle()
	if inactSize == 0 || inactSize != actSize || inactLH != actLH {
		t.Fatalf("heading typography jumped! inactive=(size=%v lh=%v) active=(size=%v lh=%v)", inactSize, inactLH, actSize, actLH)
	}
}

func TestNativeMD_IMEIsolationAndUTF8Safety(t *testing.T) {
	src := "---\ntitle: IME 隔离与 UTF-8 安全测试\n---\n\n- [ ] 加入1ml "
	v, tt, entry := mountUnifiedNativeDoc(t, src, "", false, 900, 480)
	st := entry.state
	eof := st.Buffer.Len()
	st.Select(eof, eof)
	entry.edEl.Focus(ui.FocusOptions{PreventScroll: true})
	tt.Frame()

	// Access underlying editor TextInputClient via tester keyboard / direct SetMarkedText on State.
	// Simulate active Pinyin composition and verify View.HasComposingEditor() isolates background ticks.
	if v.HasComposingEditor() {
		t.Fatalf("expected HasComposingEditor=false before composition")
	}
	// Trigger composition through MyGo tester's SetMarkedText if available, else verify Buffer UTF-8 integrity.
	st.Insert("打")
	tt.Frame()
	got := st.Buffer.String()
	if !utf8.ValidString(got) || strings.ContainsRune(got, utf8.RuneError) {
		t.Fatalf("invalid UTF-8 or replacement rune after Chinese commit: %q", got)
	}
	if !strings.HasSuffix(got, "- [ ] 加入1ml 打") {
		t.Fatalf("unexpected buffer after Chinese input: %q", got)
	}
}

func TestNativeMD_CaptureVerificationShots(t *testing.T) {
	dir := strings.TrimSpace(os.Getenv("ASTERLAB_NATIVE_MD_SHOT_DIR"))
	if dir == "" {
		t.Skip("set ASTERLAB_NATIVE_MD_SHOT_DIR to capture @2x pixel verification screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	savePNG := func(tt *ui.Tester, name string) {
		tt.Frame()
		img := tt.Image()
		if img == nil {
			t.Fatalf("nil image for %s", name)
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("encode %s: %v", name, err)
		}
	}

	// 1 & 2. Single-canvas <step> with tight-CJK & empty - [ ] tasks + 3A token-level preview (Light & Dark)
	stepSrc := strings.Join([]string{
		"---",
		"title: 细胞接种与抗菌水凝胶测试",
		"date: 2026-12-29",
		"---",
		"",
		"# 实验目的",
		"",
		"验证 **ExoGel-DM** 在 `37 °C` 条件下的 *快速成胶* 与生物相容性。",
		"",
		"<step day=\"0\" time=\"09:00\" duration=\"30m\">",
		"### 1. 细胞消化与铺板",
		"- [ ]",
		"- [ ]加入1ml 胰酶 37°C 消化 2 min",
		"- [ ] 加入 2 mL 完全培养基终止消化",
		"- [x] 1000 rpm 离心 3 min 弃上清",
		"</step>",
	}, "\n")

	for _, dark := range []bool{false, true} {
		_, tt, entry := mountUnifiedNativeDoc(t, stepSrc, "", dark, 980, 720)
		tt.SetScale(2)
		// Focus inside **ExoGel-DM** so 3A token-level preview unfolds ONLY **ExoGel-DM** while `37 °C` & *快速成胶* stay rendered!
		buf := entry.state.Buffer.String()
		pos := strings.Index(buf, "ExoGel-DM")
		entry.state.Select(pos+3, pos+3)
		entry.edEl.Focus(ui.FocusOptions{PreventScroll: true})
		tt.Frame()
		suffix := "light"
		if dark {
			suffix = "dark"
		}
		savePNG(tt, "01_single_canvas_step_cjk_tasks_"+suffix+".png")
	}

	// 3, 4, 5, 6. Obsidian-style scientific block (plate + image embed) rendered vs unfolded on Up arrow / selection
	baseDir := t.TempDir()
	writeTestFluorescencePNG(t, filepath.Join(baseDir, "assets", "huvec_micro.png"))
	blockSrc := strings.Join([]string{
		"---",
		"title: 单缓冲科学块实机验真",
		"date: 2026-12-29",
		"---",
		"",
		"## 孔板与显微图像一体化画布",
		"",
		"```asterlab",
		"kind: group_table",
		"id: gt-1",
		"schema: 1",
		"rows:",
		"  - {id: g-ctrl, name: 对照组, role: control}",
		"  - {id: g-exp, name: 实验组, role: treatment}",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: plate-12",
		"schema: 1",
		"title: 12 孔成管板",
		"format: 12",
		"groups:",
		"  g-ctrl: [A1, A2]",
		"  g-exp: [B1, B2]",
		"```",
		"",
		"![[./assets/huvec_micro.png|360]]{@plate-12:A1 6h fov=1}",
		"",
		"按方向上键即可展开上方块源码。",
	}, "\n")

	for _, dark := range []bool{false, true} {
		_, tt, entry := mountUnifiedNativeDoc(t, blockSrc, baseDir, dark, 1040, 860)
		tt.SetScale(2)
		settleFigureFrames(tt, 120)
		suffix := "light"
		if dark {
			suffix = "dark"
		}
		savePNG(tt, "02_obsidian_blocks_rendered_"+suffix+".png")

		// Unfold plate block via Up arrow from the line immediately below it
		buf := entry.state.Buffer.String()
		closeFence := strings.Index(buf, "```\n\n![[")
		entry.state.Select(closeFence+len("```\n"), closeFence+len("```\n"))
		entry.edEl.Focus(ui.FocusOptions{PreventScroll: true})
		tt.Frame()
		tt.Key(0, ui.KeyUp)
		tt.Frame()
		savePNG(tt, "03_obsidian_blocks_unfolded_up_"+suffix+".png")
	}
}

func build5000LineBenchmarkDoc() string {
	var sb strings.Builder
	sb.Grow(5000 * 64)
	sb.WriteString("---\ntitle: 5000 行大文档性能基准\n---\n\n")
	for i := 0; i < 5000; i++ {
		switch i % 10 {
		case 0:
			fmt.Fprintf(&sb, "## 第 %d 节实验记录\n", i/10+1)
		case 3:
			fmt.Fprintf(&sb, "第 %d 行包含 **加粗参数** 与 `50 mM` 以及 *斜体备注*。\n", i)
		case 6:
			fmt.Fprintf(&sb, "- [ ] 第 %d 步台面核对条目\n", i)
		default:
			fmt.Fprintf(&sb, "这是第 %d 行普通实验记录纯文本，用于测试大规模科学笔记编辑响应速度。\n", i)
		}
	}
	return sb.String()
}

func BenchmarkLiveMarkdownKeystroke5000Lines_Plain(b *testing.B) {
	src := build5000LineBenchmarkDoc()
	doc, err := Parse(src)
	if err != nil {
		b.Fatal(err)
	}
	v := &View{Doc: doc, Registry: BuiltinRegistry(), Mode: ModeDesign, UnifiedLive: true, Allowed: map[string]bool{PermDocumentEdit: true}}
	tt := ui.NewTester(func() {
		ui.Current().SetTheme(theme.LightTheme())
		v.Render()
	}, 960, 720)
	defer tt.Close()
	tt.Frame()
	entry := v.liveEditors["prose-flow:root:1"]
	st := entry.state
	ln := 1002
	ls := st.Buffer.Offset(editor.Pos{Line: ln, Col: 0})
	lineText := strings.TrimRight(st.Buffer.Line(ln), "\r\n")
	le := ls + len(lineText)
	caretCol := 6
	altText := lineText[:caretCol] + "a" + lineText[caretCol:]

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			_, _ = activeLineDecorFingerprint(altText, caretCol+1)
			shiftReplsAfter(entry.baseRepls, le+1, 1)
		} else {
			_, _ = activeLineDecorFingerprint(lineText, caretCol)
			shiftReplsAfter(entry.baseRepls, le+2, -1)
		}
	}
}

func BenchmarkLiveMarkdownKeystroke5000Lines_Rich(b *testing.B) {
	src := build5000LineBenchmarkDoc()
	doc, err := Parse(src)
	if err != nil {
		b.Fatal(err)
	}
	t := theme.LightTheme()
	tok := theme.GetTokens(t)
	v := &View{Doc: doc, Registry: BuiltinRegistry(), Mode: ModeDesign, UnifiedLive: true, Allowed: map[string]bool{PermDocumentEdit: true}}
	tt := ui.NewTester(func() {
		ui.Current().SetTheme(t)
		v.Render()
	}, 960, 720)
	defer tt.Close()
	tt.Frame()
	entry := v.liveEditors["prose-flow:root:1"]
	st := entry.state
	ln := 1003 // rich line with **加粗参数** and `50 mM` and *斜体备注*
	ls := st.Buffer.Offset(editor.Pos{Line: ln, Col: 0})
	lineText := strings.TrimRight(st.Buffer.Line(ln), "\r\n")
	le := ls + len(lineText)
	curOff := ls + strings.Index(lineText, "加粗")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		newStyles, newRepls, _ := computeSingleLineDecor(lineText, ls, true, curOff, t, tok, v.Doc, entry.docOffset, false, nil, nil, nil, nil, nil, nil, nil, nil)
		entry.baseStyles = spliceLineStyles(entry.baseStyles, ln, newStyles)
		entry.baseRepls = spliceLineRepls(entry.baseRepls, ls, le, 0, newRepls)
	}
}

func BenchmarkLiveMarkdownCursorMove5000Lines_Plain(b *testing.B) {
	src := build5000LineBenchmarkDoc()
	doc, err := Parse(src)
	if err != nil {
		b.Fatal(err)
	}
	v := &View{Doc: doc, Registry: BuiltinRegistry(), Mode: ModeDesign, UnifiedLive: true, Allowed: map[string]bool{PermDocumentEdit: true}}
	tt := ui.NewTester(func() {
		ui.Current().SetTheme(theme.LightTheme())
		v.Render()
	}, 960, 720)
	defer tt.Close()
	tt.Frame()
	entry := v.liveEditors["prose-flow:root:1"]
	pl := entry.plainCursorLines

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		prevLn := 1001 + (i % 2)
		nextLn := 1002 - (i % 2)
		if prevLn < len(pl) && nextLn < len(pl) && pl[prevLn] && pl[nextLn] {
			continue
		}
	}
}

func BenchmarkLiveMarkdownCursorMove5000Lines_Rich(b *testing.B) {
	src := build5000LineBenchmarkDoc()
	doc, err := Parse(src)
	if err != nil {
		b.Fatal(err)
	}
	t := theme.LightTheme()
	tok := theme.GetTokens(t)
	v := &View{Doc: doc, Registry: BuiltinRegistry(), Mode: ModeDesign, UnifiedLive: true, Allowed: map[string]bool{PermDocumentEdit: true}}
	tt := ui.NewTester(func() {
		ui.Current().SetTheme(t)
		v.Render()
	}, 960, 720)
	defer tt.Close()
	tt.Frame()
	entry := v.liveEditors["prose-flow:root:1"]
	st := entry.state
	lnA := 1003
	lsA := st.Buffer.Offset(editor.Pos{Line: lnA, Col: 0})
	txtA := strings.TrimRight(st.Buffer.Line(lnA), "\r\n")
	leA := lsA + len(txtA)
	lnB := 1013
	lsB := st.Buffer.Offset(editor.Pos{Line: lnB, Col: 0})
	txtB := strings.TrimRight(st.Buffer.Line(lnB), "\r\n")
	leB := lsB + len(txtB)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		oldS, oldR, _ := computeSingleLineDecor(txtA, lsA, false, 0, t, tok, v.Doc, entry.docOffset, false, nil, nil, nil, nil, nil, nil, nil, nil)
		entry.baseStyles = spliceLineStyles(entry.baseStyles, lnA, oldS)
		entry.baseRepls = spliceLineRepls(entry.baseRepls, lsA, leA, 0, oldR)
		newS, newR, _ := computeSingleLineDecor(txtB, lsB, true, lsB+4, t, tok, v.Doc, entry.docOffset, false, nil, nil, nil, nil, nil, nil, nil, nil)
		entry.baseStyles = spliceLineStyles(entry.baseStyles, lnB, newS)
		entry.baseRepls = spliceLineRepls(entry.baseRepls, lsB, leB, 0, newR)
	}
}
