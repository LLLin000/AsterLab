package asterdoc

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labguide"
	"asterlab-mygo-prototype/internal/theme"
)

func TestContextMenu_NoStepLeakInBottomPadding(t *testing.T) {
	src := "<step id=\"s1\" title=\"细胞接种\" duration=\"30m\">\n接种 HUVEC 细胞至 96 孔板\n</step>\n"
	tree := ParseStepTree(src, nil)
	if tree == nil || tree.ByID["s1"] == nil {
		t.Fatalf("expected step s1 parsed from source")
	}
	sn := tree.ByID["s1"]
	rails := []StepRailGeom{{
		StepID:       sn.ID,
		TopY:         20,
		BottomY:      120,
		OpenTagStart: sn.OpenTagStart,
		CloseTagEnd:  sn.CloseTagEnd,
	}}

	// 1. Click in BottomPadding (ClickPt.Y > TextBottom) even with ClickOffset clamped to EOF / inside step.
	bottomHit := ResolveContextHit(ContextHitInput{
		Source:         src,
		ClickPt:        ui.Point{X: 120, Y: 260},
		TextBottom:     140,
		HasClickOffset: true,
		ClickOffset:    sn.CloseTagEnd - 1, // simulates OffsetAt clamping to EOF inside last step
		StepTree:       tree,
		StepRails:      rails,
	})
	if bottomHit.Kind != HitBlankCanvas {
		t.Fatalf("BottomPadding click Kind = %d, want HitBlankCanvas (%d)", bottomHit.Kind, HitBlankCanvas)
	}
	if bottomHit.StepID != "" {
		t.Fatalf("BottomPadding click leaked StepID = %q, want empty", bottomHit.StepID)
	}

	// 2. Click visually below step rail (Y=130 > rail.BottomY=120) even with offset inside step tag.
	outsideRailHit := ResolveContextHit(ContextHitInput{
		Source:         src,
		ClickPt:        ui.Point{X: 120, Y: 130},
		TextBottom:     140,
		HasClickOffset: true,
		ClickOffset:    sn.OpenTagEnd + 5,
		StepTree:       tree,
		StepRails:      rails,
	})
	if outsideRailHit.Kind == HitStep || outsideRailHit.StepID != "" {
		t.Fatalf("click outside step rail leaked step: kind=%d stepID=%q", outsideRailHit.Kind, outsideRailHit.StepID)
	}

	// 3. Click at exact CloseTagEnd boundary (half-open [OpenTagStart, CloseTagEnd)) must not match step.
	atCloseEndHit := ResolveContextHit(ContextHitInput{
		Source:         src,
		ClickPt:        ui.Point{X: 120, Y: 80},
		TextBottom:     140,
		HasClickOffset: true,
		ClickOffset:    sn.CloseTagEnd,
		StepTree:       tree,
		StepRails:      rails,
	})
	if atCloseEndHit.Kind == HitStep || atCloseEndHit.StepID != "" {
		t.Fatalf("click at CloseTagEnd leaked step: kind=%d stepID=%q", atCloseEndHit.Kind, atCloseEndHit.StepID)
	}

	// 4. Render context menu for BottomPadding hit: must show Paste/SelectAll/Insert and ZERO step items.
	tt := ui.NewTester(func() {
		tok := theme.LightTokens()
		ui.Box().Style(style.Width(600), style.Height(400), style.Padding(float32(tok.Spacing16))).Children(func() {
			canvas := ui.ButtonBase().Label("bottom-canvas").Style(style.Width(240), style.Height(60)).Children(func() {
				ui.Text("Canvas")
			})
			asterContextMenu(canvas, func(m *asterMenu) {
				BuildEditorContextMenu(m, bottomHit, EditorMenuState{HasClipboard: true, CanUndo: true}, EditorMenuActions{
					OnPaste:          func() {},
					OnSelectAll:      func() {},
					OnUndo:           func() {},
					OnInsertBlock:    func(string) {},
					OnPastePlainText: func() {},
					OnStepSchedule:   func(string) {},
					OnStepToggleMode: func(string) {},
					OnStepUnwrap:     func(string) {},
				})
			})
		})
	}, 600, 400)

	if err := tt.RightClick("bottom-canvas"); err != nil {
		t.Fatalf("RightClick bottom-canvas: %v", err)
	}
	tt.Advance(250 * time.Millisecond)

	if _, ok := tt.Find("粘贴"); !ok {
		t.Fatalf("expected QuickStrip '粘贴' in BottomPadding menu")
	}
	if _, ok := tt.Find("全选"); !ok {
		t.Fatalf("expected QuickStrip '全选' in BottomPadding menu")
	}
	if !tt.HasText("插入") || !tt.HasText("粘贴纯文本") {
		t.Fatalf("expected '插入' and '粘贴纯文本' in BottomPadding menu, got %v", tt.Texts())
	}
	for _, forbidden := range []string{"时间与时长", "解散步骤", "切换 人工 / 等待", "孵育"} {
		if tt.HasText(forbidden) {
			t.Fatalf("BottomPadding menu leaked forbidden step/legacy item %q: texts=%v", forbidden, tt.Texts())
		}
	}

	// 5. Dual-verified click INSIDE step rail and inside [OpenTagStart, CloseTagEnd) must resolve HitStep.
	insideStepHit := ResolveContextHit(ContextHitInput{
		Source:         src,
		ClickPt:        ui.Point{X: 120, Y: 60},
		TextBottom:     140,
		HasClickOffset: true,
		ClickOffset:    sn.OpenTagEnd + 6,
		StepTree:       tree,
		StepRails:      rails,
	})
	if insideStepHit.Kind != HitStep || insideStepHit.StepID != "s1" {
		t.Fatalf("inside step click = (kind=%d, stepID=%q), want (HitStep, s1)", insideStepHit.Kind, insideStepHit.StepID)
	}
}

func TestContextMenu_DilutionPrimaryPromotionAndScope(t *testing.T) {
	// Case A: Self-contained selection "@Akt-Ab 1:1000 5 mL" -> Zone 1 direct promotion.
	srcA := "加入 @Akt-Ab 1:1000 5 mL 室温摇匀"
	idxA := strings.Index(srcA, "@Akt-Ab 1:1000 5 mL")
	dmA, ok := ResolveDilutionForSelection(srcA, idxA, idxA+len("@Akt-Ab 1:1000 5 mL"), nil)
	if !ok || dmA == nil {
		t.Fatal("expected self-contained dilution selection to match")
	}
	if dmA.ReagentDisplay != "@Akt-Ab" || dmA.UsedSameLineLeftScan {
		t.Fatalf("unexpected match A: reagent=%q leftScan=%t", dmA.ReagentDisplay, dmA.UsedSameLineLeftScan)
	}
	if !strings.Contains(dmA.Suggestion.StockVolText, "5") || !strings.Contains(dmA.Suggestion.DiluentText, "4.995") {
		t.Fatalf("unexpected calc A: stock=%q dil=%q", dmA.Suggestion.StockVolText, dmA.Suggestion.DiluentText)
	}

	// Case B: Selection "1:1000 5 mL" with "@Akt-Ab" to its left on the SAME line -> left scan completes reagent!
	srcB := "用 @Akt-Ab 配置 1:1000 5 mL 工作液"
	idxB := strings.Index(srcB, "1:1000 5 mL")
	dmB, ok := ResolveDilutionForSelection(srcB, idxB, idxB+len("1:1000 5 mL"), nil)
	if !ok || dmB == nil {
		t.Fatal("expected same-line left scan dilution match")
	}
	if !dmB.UsedSameLineLeftScan || dmB.ReagentDisplay != "@Akt-Ab" {
		t.Fatalf("expected same-line left scan to resolve @Akt-Ab, got reagent=%q leftScan=%t", dmB.ReagentDisplay, dmB.UsedSameLineLeftScan)
	}

	// Case C: ANTI-CROSS-LINE GUESSING: "@DMSO" is on previous line; current line only has "1:1000 5 mL".
	srcC := "上一步使用 @DMSO 溶解母液\n按 1:1000 5 mL 稀释"
	idxC := strings.Index(srcC, "1:1000 5 mL")
	dmC, ok := ResolveDilutionForSelection(srcC, idxC, idxC+len("1:1000 5 mL"), nil)
	if !ok || dmC == nil {
		t.Fatal("expected generic ratio dilution match on line 2")
	}
	if dmC.UsedSameLineLeftScan || !dmC.IsGenericDilution || dmC.ReagentDisplay != "通用稀释" {
		t.Fatalf("MUST NOT guess reagent across lines! got reagent=%q leftScan=%t generic=%t",
			dmC.ReagentDisplay, dmC.UsedSameLineLeftScan, dmC.IsGenericDilution)
	}
	if strings.Contains(dmC.ReagentDisplay, "DMSO") {
		t.Fatalf("leaked reagent from previous line: %q", dmC.ReagentDisplay)
	}

	// Case C2: Same-line clause boundary ("；"): "@DMSO" before Chinese semicolon must NOT leak into next clause.
	srcC2 := "先用 @DMSO 溶解；按 1:1000 5 mL 稀释"
	idxC2 := strings.Index(srcC2, "1:1000 5 mL")
	dmC2, ok := ResolveDilutionForSelection(srcC2, idxC2, idxC2+len("1:1000 5 mL"), nil)
	if !ok || dmC2 == nil || !dmC2.IsGenericDilution || dmC2.UsedSameLineLeftScan {
		t.Fatalf("clause delimiter '；' must block left scan: got %+v", dmC2)
	}

	// Case D: Same-line known reagent without '@' ("BSA 50 mg/mL 10 mL" with selection "50 mg/mL 10 mL").
	srcD := "称取 BSA 50 mg/mL 10 mL"
	idxD := strings.Index(srcD, "50 mg/mL 10 mL")
	dmD, ok := ResolveDilutionForSelection(srcD, idxD, idxD+len("50 mg/mL 10 mL"), nil)
	if !ok || dmD == nil {
		t.Fatal("expected same-line known reagent mass conc match")
	}
	if !dmD.UsedSameLineLeftScan || dmD.ReagentDisplay != "BSA" {
		t.Fatalf("expected same-line left scan to resolve BSA, got reagent=%q leftScan=%t", dmD.ReagentDisplay, dmD.UsedSameLineLeftScan)
	}
	if !strings.Contains(dmD.Suggestion.StockVolText, "500 mg") {
		t.Fatalf("expected 500 mg mass calc, got %q", dmD.Suggestion.StockVolText)
	}

	// Case E: "10X 500 mL" fold dilution promotes directly.
	srcE := "稀释 10X 500 mL 缓冲液"
	idxE := strings.Index(srcE, "10X 500 mL")
	dmE, ok := ResolveDilutionForSelection(srcE, idxE, idxE+len("10X 500 mL"), nil)
	if !ok || dmE == nil {
		t.Fatal("expected 10X 500 mL fold dilution match")
	}
	if !strings.Contains(dmE.Suggestion.StockVolText, "50 mL") || !strings.Contains(dmE.Suggestion.DiluentText, "450 mL") {
		t.Fatalf("unexpected 10X calc: stock=%q dil=%q", dmE.Suggestion.StockVolText, dmE.Suggestion.DiluentText)
	}

	// Case F: End-to-end UI flow — Zone 1 "配液计算" opens anchored InlineCalcCard;
	// opening/copying/closing NEVER mutates source; only explicit "写回正文" mutates source!
	docSource := srcB
	cardState := NewInlineCalcCardState()
	copiedRecipe := ""
	writeBackCalls := 0

	selHit := ResolveContextHit(ContextHitInput{
		Source:           docSource,
		ClickPt:          ui.Point{X: 120, Y: 40},
		TextBottom:       200,
		HasClickOffset:   true,
		ClickOffset:      idxB + 2,
		SelStart:         idxB,
		SelEnd:           idxB + len("1:1000 5 mL"),
		ClickInSelection: true,
	})
	if selHit.Kind != HitSelection || !selHit.HasDilution || selHit.Dilution == nil {
		t.Fatalf("expected HitSelection with HasDilution, got kind=%d hasDilution=%t", selHit.Kind, selHit.HasDilution)
	}

	tt := ui.NewTester(func() {
		tok := theme.LightTokens()
		ui.Box().Style(style.Width(800), style.Height(600), style.Padding(float32(tok.Spacing16))).Children(func() {
			ed := ui.ButtonBase().Label("sel-editor").Style(style.Width(320), style.Height(48)).Children(func() {
				ui.Text("Selected Dilution")
			})
			asterContextMenu(ed, func(m *asterMenu) {
				BuildEditorContextMenu(m, selHit, EditorMenuState{}, EditorMenuActions{
					OnCut:  func() {},
					OnCopy: func() {},
					OnOpenDilutionCalc: func(dm *DilutionContextMatch) {
						cardState.Show(dm, ui.Rect{X: 100, Y: 80, W: 110, H: 20})
					},
					OnConvertSelection: func(string) {},
					OnCopyAs:           func(string) {},
					OnAskNous:          func(string) {},
				})
			})
			ui.Show(cardState.OpenSig, func() {
				RenderInlineCalcCard(tok, InlineCalcCardOptions{
					CardKey:  "test-dilution",
					Match:    cardState.MatchSig.Peek(),
					Anchor:   cardState.AnchorSig.Peek(),
					Viewport: ui.Size{Width: 800, Height: 600},
					OnCopyRecipe: func(r string) {
						copiedRecipe = r
					},
					OnWriteBack: func(start, end int, token string) {
						writeBackCalls++
						docSource = docSource[:start] + token + docSource[end:]
					},
					OnClose: func() {
						cardState.Close()
					},
				})
			})
		})
	}, 800, 600)

	if err := tt.RightClick("sel-editor"); err != nil {
		t.Fatalf("RightClick sel-editor: %v", err)
	}
	tt.Advance(250 * time.Millisecond)

	// "配液计算" must be directly visible in Zone 1 primary menu!
	if !tt.HasText("配液计算") {
		t.Fatalf("expected Zone 1 direct '配液计算', got %v", tt.Texts())
	}
	if err := tt.Click("配液计算"); err != nil {
		t.Fatalf("Click 配液计算: %v", err)
	}
	tt.Advance(250 * time.Millisecond)

	// Card is open and source has NOT been mutated!
	if !cardState.OpenSig.Peek() {
		t.Fatal("expected InlineCalcCard to open")
	}
	if docSource != srcB || writeBackCalls != 0 {
		t.Fatalf("opening InlineCalcCard mutated document prematurely: %q", docSource)
	}
	if !tt.HasText("@Akt-Ab") || !tt.HasText("写回正文") || !tt.HasText("复制配方") || !tt.HasText("关闭") {
		t.Fatalf("InlineCalcCard missing expected header or 3 exits: %v", tt.Texts())
	}

	// Exit 2: "复制配方" copies recipe without mutating original source.
	if err := tt.Click("复制配方"); err != nil {
		t.Fatalf("Click 复制配方: %v", err)
	}
	if copiedRecipe == "" || !strings.Contains(copiedRecipe, "5 μL") {
		t.Fatalf("unexpected copied recipe: %q", copiedRecipe)
	}
	if docSource != srcB || writeBackCalls != 0 {
		t.Fatal("复制配方 must not mutate document")
	}

	// Exit 3: "关闭" closes card without mutating original source.
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("Click 关闭: %v", err)
	}
	tt.Frame()
	if cardState.OpenSig.Peek() || docSource != srcB {
		t.Fatal("关闭 must dismiss card without mutating document")
	}

	// Reopen and use Exit 1: "写回正文" atomically updates the selected span.
	cardState.Show(selHit.Dilution, ui.Rect{X: 100, Y: 80, W: 110, H: 20})
	tt.Frame()
	if err := tt.Click("写回正文"); err != nil {
		t.Fatalf("Click 写回正文: %v", err)
	}
	tt.Frame()
	if writeBackCalls != 1 || docSource == srcB || !strings.Contains(docSource, "4.995 mL") {
		t.Fatalf("expected 写回正文 to replace selected span, calls=%d doc=%q", writeBackCalls, docSource)
	}
	if strings.Count(docSource, "@Akt-Ab") != 1 {
		t.Fatalf("write-back duplicated @Akt-Ab from same-line left scan: %q", docSource)
	}
	if cardState.OpenSig.Peek() {
		t.Fatal("expected card to close after 写回正文")
	}
}

func TestContextMenu_TSVPrimaryPromotion(t *testing.T) {
	tsv := "组别\t浓度(µM)\tOD450\n对照\t0\t0.052\n处理\t10\t0.418"
	md, ok := DetectTSVToMarkdownTable(tsv)
	if !ok {
		t.Fatal("expected TSV selection to trigger 转为表格")
	}
	if !strings.Contains(md, "| 组别") || !strings.Contains(md, "| --- ") || !strings.Contains(md, "0.418") {
		t.Fatalf("unexpected GFM pipe table:\n%s", md)
	}

	// CSV with ragged row and pipe escaping.
	csv := "Reagent,Note\nPBS|1X,OK\nDMSO"
	mdCSV, ok := DetectTSVToMarkdownTable(csv)
	if !ok {
		t.Fatal("expected 2+ row comma-delimited text to trigger 转为表格")
	}
	if !strings.Contains(mdCSV, `PBS\|1X`) {
		t.Fatalf("expected pipe char escaped in GFM table:\n%s", mdCSV)
	}

	// Plain single-line or non-delimited text must NOT trigger.
	if _, ok := DetectTSVToMarkdownTable("普通单行正文"); ok {
		t.Fatal("single line must not trigger TSV table conversion")
	}
	if _, ok := DetectTSVToMarkdownTable("第一行普通说明\n第二行普通说明"); ok {
		t.Fatal("plain multi-line prose without delimiters must not trigger TSV table conversion")
	}

	hit := ResolveContextHit(ContextHitInput{
		Source:           tsv,
		ClickPt:          ui.Point{X: 20, Y: 20},
		TextBottom:       100,
		HasClickOffset:   true,
		ClickOffset:      2,
		SelStart:         0,
		SelEnd:           len(tsv),
		ClickInSelection: true,
	})
	if hit.Kind != HitSelection || !hit.HasTSV {
		t.Fatalf("expected HitSelection with HasTSV=true, got kind=%d hasTSV=%t", hit.Kind, hit.HasTSV)
	}
}

func TestContextMenu_All7HitZonesAndReadOnly(t *testing.T) {
	// Verify object detection for Link, Math, and click-outside-selection clearing.
	linkSrc := "参考 [[HUVEC 培养 SOP#关键参数|HUVEC SOP]] 与公式 $C_1 V_1 = C_2 V_2$"
	linkOff := strings.Index(linkSrc, "HUVEC")
	linkHit := ResolveContextHit(ContextHitInput{
		Source:           linkSrc,
		ClickPt:          ui.Point{X: 40, Y: 20},
		TextBottom:       80,
		HasClickOffset:   true,
		ClickOffset:      linkOff,
		SelStart:         0,
		SelEnd:           6,
		ClickInSelection: false, // clicked outside selection -> resolves Link at ClickOffset!
	})
	if linkHit.Kind != HitLink || !linkHit.LinkIsWiki || linkHit.LinkTarget != "HUVEC 培养 SOP" || linkHit.LinkHeading != "关键参数" {
		t.Fatalf("unexpected link hit: %+v", linkHit)
	}

	mathOff := strings.Index(linkSrc, "C_1")
	mathHit := ResolveContextHit(ContextHitInput{
		Source:         linkSrc,
		ClickPt:        ui.Point{X: 200, Y: 20},
		TextBottom:     80,
		HasClickOffset: true,
		ClickOffset:    mathOff,
	})
	if mathHit.Kind != HitMath || mathHit.MathIsBlock || !strings.Contains(mathHit.MathRaw, "C_1 V_1") {
		t.Fatalf("unexpected math hit: %+v", mathHit)
	}

	cases := []struct {
		name         string
		hit          ContextHit
		readOnly     bool
		mustHave     []string
		mustNotHave  []string
		quickLabels  []string
	}{
		{
			name:        "1_blank_prose",
			hit:         ContextHit{Kind: HitBlankProse},
			mustHave:    []string{"插入", "粘贴纯文本"},
			mustNotHave: []string{"解散步骤", "孵育"},
			quickLabels: []string{"粘贴", "全选", "撤销", "重做"},
		},
		{
			name: "2_selection_with_smart_items",
			hit: ContextHit{
				Kind:               HitSelection,
				SelectedText:       "1:1000 5 mL",
				FormatBoldActive:   true,
				HasDilution:        true,
				Dilution:           &DilutionContextMatch{ReagentDisplay: "通用稀释"},
				HasTSV:             true,
				TSVMarkdown:        "| A | B |\n| --- | --- |\n| 1 | 2 |",
			},
			mustHave:    []string{"配液计算", "转为表格", "转为", "复制为", "问 AsterNous"},
			mustNotHave: []string{"孵育"},
			quickLabels: []string{"剪切", "复制", "加粗", "斜体", "高亮", "公式"},
		},
		{
			name:        "3_step_internal",
			hit:         ContextHit{Kind: HitStep, StepID: "s1"},
			mustHave:    []string{"时间与时长", "切换 人工 / 等待", "解散步骤", "插入", "粘贴纯文本"},
			mustNotHave: []string{"孵育"},
			quickLabels: []string{"粘贴", "全选", "撤销", "重做"},
		},
		{
			name:        "4_table_cell",
			hit:         ContextHit{Kind: HitTableCell, TableKey: "tbl-1", TableRow: 1, TableCol: 2},
			mustHave:    []string{"行", "列", "复制 TSV", "编辑源码"},
			mustNotHave: []string{"孵育"},
			quickLabels: []string{"粘贴", "全选", "撤销", "重做"},
		},
		{
			name:        "5_math",
			hit:         ContextHit{Kind: HitMath, MathRaw: "$E=mc^2$"},
			mustHave:    []string{"复制 LaTeX", "行内 / 块级切换", "问 AsterNous"},
			mustNotHave: []string{"孵育"},
			quickLabels: []string{"剪切", "复制", "编辑源码"},
		},
		{
			name:        "6_mermaid",
			hit:         ContextHit{Kind: HitMermaid, MermaidKey: "mm-1"},
			mustHave:    []string{"复制源码", "转为图片附件", "删除图块"},
			mustNotHave: []string{"孵育"},
			quickLabels: []string{"复制 PNG", "复制 SVG", "放大", "编辑源码"},
		},
		{
			name:        "7_link",
			hit:         ContextHit{Kind: HitLink, LinkTarget: "SOP", LinkIsWiki: true},
			mustHave:    []string{"在新标签打开", "取消链接", "插入"},
			mustNotHave: []string{"孵育"},
			quickLabels: []string{"打开", "复制链接"},
		},
		{
			name:        "8_readonly_step",
			hit:         ContextHit{Kind: HitStep, StepID: "s1"},
			readOnly:    true,
			mustNotHave: []string{"剪切", "粘贴", "插入", "时间与时长", "切换 人工 / 等待", "解散步骤", "孵育"},
			quickLabels: []string{"复制", "全选"},
		},
		{
			name:        "8_readonly_table",
			hit:         ContextHit{Kind: HitTableCell, TableKey: "tbl-1"},
			readOnly:    true,
			mustHave:    []string{"复制 TSV"},
			mustNotHave: []string{"行", "列", "编辑源码", "粘贴"},
			quickLabels: []string{"复制", "全选"},
		},
	}

	noopActions := EditorMenuActions{
		OnCut: func() {}, OnCopy: func() {}, OnPaste: func() {}, OnPastePlainText: func() {},
		OnSelectAll: func() {}, OnUndo: func() {}, OnRedo: func() {},
		OnToggleBold: func() {}, OnToggleItalic: func() {}, OnToggleHighlight: func() {}, OnToggleMath: func() {},
		OnOpenDilutionCalc: func(*DilutionContextMatch) {}, OnConvertToTable: func(string) {},
		OnInsertBlock: func(string) {}, OnConvertSelection: func(string) {}, OnCopyAs: func(string) {}, OnAskNous: func(string) {},
		OnStepSchedule: func(string) {}, OnStepToggleMode: func(string) {}, OnStepUnwrap: func(string) {},
		OnTableInsertRowAbove: func(string, int) {}, OnTableInsertRowBelow: func(string, int) {}, OnTableDeleteRow: func(string, int) {},
		OnTableInsertColLeft: func(string, int) {}, OnTableInsertColRight: func(string, int) {},
		OnTableAlignCol: func(string, int, string) {}, OnTableSortCol: func(string, int, bool) {}, OnTableDeleteCol: func(string, int) {},
		OnTableCopyTSV: func(string) {}, OnTableEditSource: func(string) {},
		OnMathEditSource: func(string) {}, OnMathCopyLaTeX: func(string) {}, OnMathToggleStyle: func(string, bool) {},
		OnMermaidCopyPNG: func(string) {}, OnMermaidCopySVG: func(string) {}, OnMermaidZoom: func(string) {},
		OnMermaidEditSource: func(string) {}, OnMermaidCopySource: func(string) {}, OnMermaidConvertToImage: func(string) {}, OnMermaidDelete: func(string) {},
		OnLinkOpen: func(string, string, bool) {}, OnLinkOpenNewTab: func(string, string, bool) {},
		OnLinkCopy: func(string, string, bool) {}, OnLinkUnlink: func(ContextHit) {},
	}

	for _, tc := range cases {
		for _, dark := range []bool{false, true} {
			mode := "light"
			if dark {
				mode = "dark"
			}
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				tt := ui.NewTesterWith(func() {
					tok := theme.LightTokens()
					if dark {
						tok = theme.DarkTokens()
					}
					ui.Box().Style(style.Width(800), style.Height(600), style.Padding(float32(tok.Spacing16))).Children(func() {
						target := ui.ButtonBase().Label("zone-target").Style(style.Width(200), style.Height(48)).Children(func() {
							ui.Text("Zone Target")
						})
						asterContextMenu(target, func(m *asterMenu) {
							BuildEditorContextMenu(m, tc.hit, EditorMenuState{
								ReadOnly:     tc.readOnly,
								HasClipboard: true,
								CanUndo:      true,
								CanRedo:      true,
							}, noopActions)
						})
					})
				}, 800, 600, ui.TesterOptions{Dark: dark})

				if untracked := tt.Untracked(); len(untracked) > 0 {
					t.Fatalf("unexpected untracked signal reads: %v", untracked)
				}
				if err := tt.RightClick("zone-target"); err != nil {
					t.Fatalf("RightClick: %v", err)
				}
				tt.Advance(250 * time.Millisecond)

				for _, want := range tc.mustHave {
					if !tt.HasText(want) {
						t.Errorf("missing expected menu item %q in %v", want, tt.Texts())
					}
				}
				for _, forbid := range tc.mustNotHave {
					if tt.HasText(forbid) {
						t.Errorf("unexpected forbidden item %q in %v", forbid, tt.Texts())
					}
				}
				for _, ql := range tc.quickLabels {
					if _, ok := tt.Find(ql); !ok {
						t.Errorf("missing QuickStrip button %q", ql)
					}
				}
				// Verify no parenthetical bloat in visible top-level menu labels.
				for _, txt := range tt.Texts() {
					if strings.Contains(txt, "（") || strings.Contains(txt, "(") {
						t.Errorf("menu label contains parenthetical clutter: %q", txt)
					}
				}
				// Verify native shortcut text on 粘贴纯文本 when present.
				if tt.HasText("粘贴纯文本") {
					wantSC := ui.ShortcutText(ui.Cmd|ui.Shift, ui.KeyV)
					if wantSC != "" && !tt.HasText(wantSC) {
						t.Errorf("expected native shortcut %q for 粘贴纯文本, got %v", wantSC, tt.Texts())
					}
				}
			})
		}
	}
}

func TestContextMenu_InlineCalcNeedsInfoHonestMWInput(t *testing.T) {
	pantry := []labguide.PantryStockSnapshot{}
	src := "配制 未知化合物Z 10 mM 5 mL"
	dm, ok := ResolveDilutionForSelection(src, 0, len(src), pantry)
	if !ok || dm == nil {
		t.Fatal("expected unknown molarity expression to still produce honest needs_info match")
	}
	if dm.Suggestion.Status != "needs_info" {
		t.Fatalf("expected status=needs_info, got %q", dm.Suggestion.Status)
	}

	tt := ui.NewTester(func() {
		tok := theme.LightTokens()
		ui.Box().Style(style.Width(600), style.Height(400)).Children(func() {
			RenderInlineCalcCard(tok, InlineCalcCardOptions{
				CardKey:      "needs-info",
				Match:        dm,
				Anchor:       ui.Rect{X: 40, Y: 40, W: 120, H: 20},
				Viewport:     ui.Size{Width: 600, Height: 400},
				OnCopyRecipe: func(string) {},
				OnWriteBack:  func(int, int, string) {},
				OnClose:      func() {},
			})
		})
	}, 600, 400)

	if !tt.HasText("待补充") || !tt.HasText("分子量 MW") {
		t.Fatalf("expected honest needs_info MW prompt, got %v", tt.Texts())
	}
}
