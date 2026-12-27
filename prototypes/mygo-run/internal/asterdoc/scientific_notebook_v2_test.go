package asterdoc

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestScientificNotebookV2_StepTagMicroCapsulesHideRawTagsAndNoDoubleNumbering(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: \"ExoGel-DM 实验记录\"",
		"date: 2026-08-01",
		"---",
		"",
		"## 1. 实验背景",
		"",
		"普通章节标题绝不前置步骤序号。",
		"",
		"<step day=\"0\" at=\"09:00\" duration=\"30m\" mode=\"hands_on\">",
		"### 01 配制前驱液",
		"",
		"- [ ] 称量 0.5 g GelMA",
		"</step>",
		"",
		"<step day=\"3\" duration=\"2h\" mode=\"wait\">",
		"### 二、摇床孵育",
		"",
		"37°C 避光静置孵育。",
		"</step>",
		"",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tree := ParseStepTree(src, doc)
	if len(tree.Roots) != 2 {
		t.Fatalf("expected 2 <step> roots, got %d", len(tree.Roots))
	}

	latestSrc := src
	var v *View
	v = &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		OnChange: func(next string) {
			latestSrc = next
			if p, pErr := Parse(next); pErr == nil {
				v.Doc = p
			}
		},
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 960, 760)
	defer tt.Close()
	tt.Frame()

	allText := strings.Join(tt.Texts(), "\n")
	if strings.Contains(allText, "<step") || strings.Contains(allText, "</step>") {
		t.Fatalf("raw <step>/</step> tags leaked into rendered UI:\n%s", allText)
	}
	for _, want := range []string{"D0 · 09:00", "30m", "D3", "2h 孵育"} {
		if !tt.HasText(want) {
			t.Fatalf("expected quiet micro-capsule %q rendered, texts=%v", want, tt.Texts())
		}
	}

	// Verify duplicate numbering prevention:
	// - Plain heading outside <step> ("## 1. 实验背景") MUST NOT get any step pill replacement.
	// - Already-numbered headings inside <step> ("### 01 配制前驱液", "### 二、摇床孵育") MUST NOT be double-prefixed!
	tok := theme.LightTokens()
	_, repls, _ := ComputeLivePreviewDecorations(src, -1, false, nil, tok, doc, 0, false, nil, nil)
	for _, r := range repls {
		if r.Label == "1." || r.Label == "2." {
			t.Fatalf("unexpected duplicate step number prefix %q on already-numbered/plain heading: %+v", r.Label, r)
		}
	}

	// Verify clicking micro-capsule opens popover and updates <step> attrs atomically via UpdateStepTagAttrsInSource.
	if err := tt.Click("时长 30m"); err != nil {
		t.Fatalf("failed clicking duration micro-capsule '时长 30m': %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("2h"); err != nil {
		r2h, ok2h := tt.Find("2h")
		t.Fatalf("failed clicking 2h duration preset: %v (found=%v rect=%+v texts=%v)", err, ok2h, r2h, tt.Texts())
	}
	tt.Frame()
	if !strings.Contains(latestSrc, `duration="2h"`) {
		t.Fatalf("expected duration=\"2h\" written atomically to <step>, got:\n%s", latestSrc)
	}
	if v.openStepDurModeID != "" {
		t.Fatalf("expected duration preset click to auto-close popover, still open: %q", v.openStepDurModeID)
	}
	if err := tt.Click("时长 2h"); err != nil {
		t.Fatalf("failed re-opening duration micro-capsule '时长 2h': %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("静置孵育"); err != nil {
		t.Fatalf("failed clicking 静置孵育 mode toggle: %v", err)
	}
	tt.Frame()
	if !strings.Contains(latestSrc, `mode="wait"`) {
		t.Fatalf("expected mode=\"wait\" written atomically to <step>, got:\n%s", latestSrc)
	}

	// Verify UnwrapStep removes <step> wrapper cleanly while keeping inner content verbatim.
	if !v.UnwrapStep(tree.Roots[0].ID) {
		t.Fatalf("UnwrapStep failed")
	}
	if !strings.Contains(latestSrc, "### 01 配制前驱液") || strings.Count(latestSrc, "</step>") != 1 {
		t.Fatalf("expected first <step> unwrapped cleanly, got:\n%s", latestSrc)
	}

	// Verify /step insertion emits canonical paired <step> block.
	nextWithSlash, n, err := InsertNewHeadingStepInSource(latestSrc, -1, "")
	if err != nil {
		t.Fatalf("InsertNewHeadingStepInSource failed: %v", err)
	}
	if n != 2 || !strings.Contains(nextWithSlash, "<step>\n### 步骤 2\n\n- [ ] \n</step>") {
		t.Fatalf("expected paired <step> block inserted by /step, got n=%d src:\n%s", n, nextWithSlash)
	}
}

func TestScientificNotebookV2_GFMPipeTablesRenderInDesignRunAndSheet(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: \"流变学与分组表\"",
		"---",
		"",
		"## 组别与成胶温度",
		"",
		"| 组别 | 配方 | 成胶温度 | 样本数 |",
		"| :--- | :--- | :---: | ---: |",
		"| 对照组 | PBS 缓冲液 | — | 6 |",
		"| 实验组 | ExoGel-DM | $T_{\\text{gel}} \\approx 31\\text{–}33\\ ^\\circ\\text{C}$ | 6 |",
		"",
		"后文说明。",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	checkRenderedTable := func(name string, mode Mode, labMode bool, sheet bool) {
		t.Helper()
		v := &View{
			Doc:         doc,
			Mode:        mode,
			LabMode:     labMode,
			UnifiedLive: !sheet,
			Allowed:     map[string]bool{PermDocumentEdit: true},
		}
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			if sheet {
				v.RenderDocumentSheet()
			} else {
				v.Render()
			}
		}, 860, 700)
		defer tt.Close()
		tt.Frame()

		all := strings.Join(tt.Texts(), "\n")
		if strings.Contains(all, "| :--- |") || strings.Contains(all, "|---|") {
			t.Fatalf("[%s] raw GFM delimiter row leaked into UI:\n%s", name, all)
		}
		for _, want := range []string{"对照组", "实验组", "ExoGel-DM", "31–33 °C"} {
			if !strings.Contains(all, want) {
				t.Fatalf("[%s] expected table cell %q rendered, got texts:\n%s", name, want, all)
			}
		}
		if strings.ContainsRune(all, utf8.RuneError) {
			t.Fatalf("[%s] garbled UTF-8 replacement rune leaked in table:\n%s", name, all)
		}
	}

	checkRenderedTable("DesignMode", ModeDesign, false, false)
	checkRenderedTable("RunMode", ModeRun, true, false)
	checkRenderedTable("SheetView", ModeProtocol, false, true)
}

func TestScientificNotebookV2_DesignChecklistWrapsLongLines(t *testing.T) {
	longLabel := "确认所有 96 孔板边缘孔已按实验设计加入 200 µL 无菌 PBS 护城河以防止 37°C 长时间孵育期间边缘蒸发导致的 OD450 系统性偏移"
	src := strings.Join([]string{
		"---",
		"title: \"检查清单换行测试\"",
		"---",
		"",
		"```asterlab",
		"kind: checklist",
		"id: chk-wrap-1",
		"schema: 1",
		"items:",
		"  - id: c1",
		"    label: \"" + longLabel + "\"",
		"    done: false",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(style.Width(420)).Children(func() {
			v.Render()
		})
	}, 440, 400)
	defer tt.Close()
	tt.Frame()

	rect, ok := tt.Find("编辑检查项：" + longLabel)
	if !ok {
		t.Fatalf("expected long checklist text rendered in Design mode, texts=%v", tt.Texts())
	}
	if rect.H < 36 {
		t.Fatalf("expected long Design-mode checklist item to wrap across >=2 lines (H >= 36px), got rect=%+v", rect)
	}
}

func TestScientificNotebookV2_InlineLaTeXNoGarbledRuneAndSnugWidth(t *testing.T) {
	tok := theme.LightTokens()
	expr := `T_{\text{gel}} \approx 31\text{–}33\ ^\circ\text{C}`

	pretty := formatLatexInlinePretty(expr)
	if strings.ContainsRune(pretty, utf8.RuneError) || strings.Contains(pretty, "^") || !strings.Contains(pretty, "31–33 °C") {
		t.Fatalf("formatLatexInlinePretty produced garbled output: %q", pretty)
	}

	runs := parseRichScriptRuns(expr)
	var joined strings.Builder
	hasSubGel := false
	for _, r := range runs {
		if strings.ContainsRune(r.Text, utf8.RuneError) || strings.Contains(r.Text, "^") {
			t.Fatalf("parseRichScriptRuns produced garbled run %+v", r)
		}
		if r.Kind == scriptSub && r.Text == "gel" {
			hasSubGel = true
		}
		joined.WriteString(r.Text)
	}
	if !hasSubGel || !strings.Contains(joined.String(), "31–33 °C") {
		t.Fatalf("unexpected script runs for %q: %+v", expr, runs)
	}

	// Verify snug width: previously estimateChipWidth returned ~190px (creating a huge blank gap before ')').
	w := measureInlineLatexWidth(tok, expr, pretty, false, float32(tok.TextBody)-0.5)
	if w < 60 || w > 140 {
		t.Fatalf("expected snug inline LaTeX width in [60, 140]px, got %.1fpx", w)
	}
}
