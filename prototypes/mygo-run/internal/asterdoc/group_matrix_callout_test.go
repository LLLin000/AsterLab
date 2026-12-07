package asterdoc

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/theme"

	"github.com/egoist/mygo/ui"
)

func TestGroupTableFactorMatrixRenderAndExport(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: Factor Matrix Smoke",
		"---",
		"",
		"```asterlab",
		"kind: group_table",
		"id: gt-mat",
		"schema: 1",
		"title: 实验分组矩阵",
		"factors: [HAMA, Van, Lys]",
		"rows:",
		"  - {id: g_ctrl, name: Growth, role: control, factors: {HAMA: false, Van: false, Lys: false}, independent_n: 3}",
		"  - {id: g_van, name: HAMA+Van, role: treatment, factors: {HAMA: true, Van: \"50 ug/mL\", Lys: false}, independent_n: 3}",
		"  - {id: g_lys, name: HAMA+Lys, role: treatment, factors: {HAMA: true, Van: false, Lys: \"1 mg/mL\"}, independent_n: 3}",
		"  - {id: g_pos, name: 死菌阳性, role: positive_control, condition: 75% 乙醇 30 min, independent_n: 1}",
		"  - {id: g_blank1, name: 未染色膜, role: blank, condition: PBS 零点}",
		"  - {id: g_blank2, name: 培养基空白, role: blank, condition: 扣本底}",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(doc.Modules) != 1 {
		t.Fatalf("expected 1 module, got %d", len(doc.Modules))
	}
	gt := doc.Modules[0].Data
	factors := extractGroupTableFactors(gt, mapSlice(gt["rows"]))
	if !slices.Equal(factors, []string{"HAMA", "Van", "Lys"}) {
		t.Fatalf("unexpected factors: %v", factors)
	}

	// Desktop & Mobile UI Render checks
	for _, tc := range []struct {
		name   string
		w, h   int
		mobile bool
	}{
		{name: "desktop", w: 960, h: 720, mobile: false},
		{name: "mobile", w: 402, h: 874, mobile: true},
	} {
		view := &View{
			Doc:           doc,
			Mode:          ModeDesign,
			UnifiedLive:   true,
			MobileCompact: tc.mobile,
			OnChange:      func(string) {},
		}
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			view.Render()
		}, float32(tc.w), float32(tc.h))
		tt.Frame()
		texts := strings.Join(tt.Texts(), "\n")
		for _, want := range []string{"HAMA", "Van", "Lys", "50 ug/mL", "1 mg/mL", "质控与校准（3）"} {
			if !strings.Contains(texts, want) {
				t.Fatalf("%s render missing %q in texts:\n%s", tc.name, want, texts)
			}
		}
		if strings.Contains(texts, "复孔") {
			t.Fatalf("%s render should hide empty 复孔 column, got:\n%s", tc.name, texts)
		}
	}

	// SVG Export check
	tok := theme.GetTokens(theme.LightTheme())
	v := &View{Doc: doc}
	svg := v.renderGroupTableSVG(gt, tok, false)
	for _, want := range []string{"HAMA", "Van", "Lys", "50 ug/mL", "1 mg/mL", "质控与校准（3）"} {
		if !strings.Contains(svg, want) {
			t.Fatalf("SVG export missing %q", want)
		}
	}

	// PDF Export check via ExportDocumentPDF (handles CJK font + renderGroupTablePDF)
	var pdfBuf bytes.Buffer
	if pdfErr := ExportDocumentPDF(&pdfBuf, doc, DocumentPDFOptions{}); pdfErr != nil {
		t.Fatalf("ExportDocumentPDF failed: %v", pdfErr)
	}
	if pdfBuf.Len() == 0 {
		t.Fatalf("expected non-empty PDF output")
	}

	// Legacy condition-only group_table check
	legacySrc := "---\ntitle: Legacy\n---\n\n```asterlab\nkind: group_table\nid: gt-leg\nschema: 1\nrows:\n  - {id: g1, name: Ctrl, role: control, condition: PBS, independent_n: 3}\n```\n"
	legDoc, err := Parse(legacySrc)
	if err != nil {
		t.Fatalf("Parse legacy failed: %v", err)
	}
	legView := &View{Doc: legDoc, Mode: ModeDesign, UnifiedLive: true, OnChange: func(string) {}}
	ttLeg := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		legView.Render()
	}, 960, 720)
	ttLeg.Frame()
	legTexts := strings.Join(ttLeg.Texts(), "\n")
	if !strings.Contains(legTexts, "处理条件") {
		t.Fatalf("legacy group_table missing 处理条件 header, got:\n%s", legTexts)
	}
	if strings.Contains(legTexts, "复孔") {
		t.Fatalf("legacy group_table should hide empty 复孔 header, got:\n%s", legTexts)
	}
}

func TestFoldableCalloutDecorationsAndLabMode(t *testing.T) {
	tok := theme.GetTokens(theme.LightTheme())

	// 1. Callout badge width must fit full label without truncation + default '-' folds body lines
	src := strings.Join([]string{
		"> [!info] 实验目标",
		"> 目标正文",
		"",
		"> [!note]- 设计依据",
		"> 第一行依据",
		"> 第二行依据",
	}, "\n")

	_, repls, _ := computeLivePreviewDecorationsFull(src, -1, false, nil, tok, nil, 0, true, nil, nil, nil, nil, nil, nil, nil)
	foundInfo := false
	hiddenCount := 0
	for _, r := range repls {
		frag := src[r.Start:r.End]
		if strings.Contains(frag, "[!info]") {
			foundInfo = true
			if r.Width < 68 {
				t.Fatalf("expected callout badgeWidth >= 68 to avoid '...' truncation, got %v", r.Width)
			}
		}
		if (frag == "> 第一行依据" || frag == "> 第二行依据") && r.Text == "" && r.Width == 0 {
			hiddenCount++
		}
	}
	if !foundInfo {
		t.Fatalf("expected [!info] replacement")
	}
	if hiddenCount != 2 {
		t.Fatalf("expected 2 folded body lines for [!note]-, got %d", hiddenCount)
	}

	// 2. When cursor is inside the folded callout (line 4), body lines auto-expand
	_, replsFocused, _ := computeLivePreviewDecorationsFull(src, 4, true, nil, tok, nil, 0, true, nil, nil, nil, nil, nil, nil, nil)
	hiddenWhileFocused := 0
	for _, r := range replsFocused {
		frag := src[r.Start:r.End]
		if (frag == "> 第一行依据" || frag == "> 第二行依据") && r.Text == "" && r.Width == 0 {
			hiddenWhileFocused++
		}
	}
	if hiddenWhileFocused != 0 {
		t.Fatalf("expected folded callout to expand while cursor is inside, got %d hidden lines", hiddenWhileFocused)
	}

	// 3. Explicit toggle override opens [!note]-, and LabMode auto-folds plain [!note]
	plainSrc := "> [!note] 原理\n> 原理正文"
	hooksDesign := &liveCalloutHooks{
		labMode: false,
		isFolded: func(key, foldMod, tone string) bool {
			return foldMod == "-"
		},
	}
	_, replsDesign, _ := computeLivePreviewDecorationsFull(plainSrc, -1, false, nil, tok, nil, 0, true, nil, nil, hooksDesign, nil, nil, nil, nil)
	for _, r := range replsDesign {
		if srcFrag := plainSrc[r.Start:r.End]; srcFrag == "> 原理正文" && r.Text == "" && r.Width == 0 {
			t.Fatalf("plain [!note] should NOT be folded in Design mode")
		}
	}

	hooksLab := &liveCalloutHooks{
		labMode: true,
		isFolded: func(key, foldMod, tone string) bool {
			return foldMod == "-" || (tone == "note" || tone == "tip")
		},
	}
	_, replsLab, _ := computeLivePreviewDecorationsFull(plainSrc, -1, false, nil, tok, nil, 0, true, nil, nil, hooksLab, nil, nil, nil, nil)
	labHidden := false
	for _, r := range replsLab {
		if srcFrag := plainSrc[r.Start:r.End]; srcFrag == "> 原理正文" && r.Text == "" && r.Width == 0 {
			labHidden = true
		}
	}
	if !labHidden {
		t.Fatalf("plain [!note] should auto-fold in LabMode")
	}
}
