package asterdoc

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestStepAutoNumberingDoesNotSkipScientificQuantityPrefixes(t *testing.T) {
	mustNotMatch := []string{
		"48 h 成熟生物膜形成",
		"24 小时恒温培养",
		"37°C 孵育",
		"37 °C 恒温摇床",
		"4°C 过夜孵育",
		"5% 脱脂奶粉封闭",
		"100 mL 缓冲液配制",
		"0.5 mL RIPA 裂解液",
		"1.5 h 避光显色",
		"2.5 mg/mL 万古霉素工作液",
		"09:00 细胞接种",
		"405 nm 光交联",
		"96 孔板排布",
	}
	for _, title := range mustNotMatch {
		if got := LeadingStepNumberPrefixLen(title); got != 0 {
			t.Errorf("LeadingStepNumberPrefixLen(%q) = %d, want 0", title, got)
		}
		if titleHasLeadingStepNumber(title) {
			t.Errorf("titleHasLeadingStepNumber(%q) = true, want false", title)
		}
		if stripped := StripLeadingStepNumber(title); stripped != title {
			t.Errorf("StripLeadingStepNumber(%q) = %q, want unchanged", title, stripped)
		}
	}

	mustMatch := []struct {
		title    string
		stripped string
	}{
		{"1. 常规步骤", "常规步骤"},
		{"1、中文序号", "中文序号"},
		{"1) 英文括号", "英文括号"},
		{"1）中文括号", "中文括号"},
		{"2.1 子步骤", "子步骤"},
		{"1.2.3 深层子步骤", "深层子步骤"},
		{"2.1. 带点子步骤", "带点子步骤"},
		{"Step 1: Prepare buffer", "Prepare buffer"},
		{"步骤 1：准备试剂", "准备试剂"},
		{"一、快速冲洗换液", "快速冲洗换液"},
		{"01 配制前驱液", "配制前驱液"},
	}
	for _, tc := range mustMatch {
		if !titleHasLeadingStepNumber(tc.title) {
			t.Errorf("titleHasLeadingStepNumber(%q) = false, want true", tc.title)
		}
		if got := StripLeadingStepNumber(tc.title); got != tc.stripped {
			t.Errorf("StripLeadingStepNumber(%q) = %q, want %q", tc.title, got, tc.stripped)
		}
	}

	// End-to-end check: inside frameless `<step>` blocks, the step eyebrow carries `步骤 1` / `步骤 2`
	// while the heading line cleanly hides `### ` without double-numbering (`1.` / `2.`).
	// Legacy explicit heading steps (`### 48 h ... <!-- aster:step -->`) still receive `1.` / `2.` pills.
	legacySrc := strings.Join([]string{
		"---",
		"title: 生物膜实验",
		"date: 2026-12-27",
		"---",
		"",
		"### 48 h 成熟生物膜培养 <!-- aster:step -->",
		"",
		"- [ ] 接种 MRSA 菌液",
		"",
		"### 37°C 孵育与结晶紫染色 <!-- aster:step -->",
		"",
		"- [ ] 37°C 静置显色",
		"",
	}, "\n")
	doc, err := Parse(legacySrc)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tok := theme.LightTokens()
	_, repls, _ := ComputeLivePreviewDecorations(legacySrc, -1, false, nil, tok, doc, 0, false, nil, nil)
	found1, found2 := false, false
	for _, r := range repls {
		if r.Label == "1." {
			found1 = true
		}
		if r.Label == "2." {
			found2 = true
		}
	}
	if !found1 || !found2 {
		t.Fatalf("expected both step 1 ('1.') and step 2 ('2.') auto-number pills for numeric-prefixed legacy heading steps, got found1=%v found2=%v repls=%+v", found1, found2, repls)
	}
}

func TestGFMTableLayoutWrapFirstAndHorizontalScroll(t *testing.T) {
	// 1. Unit test resolveGFMTableLayout across fit, wrap-first, and scroll-second regimes.
	m := gfmTableColMetrics{
		Widths:   []float32{120, 200, 180, 180, 160, 200}, // SumWidth = 1040
		Mins:     []float32{90, 130, 120, 120, 110, 130},  // SumMin = 700
		SumWidth: 1040,
		SumMin:   700,
	}

	colsFit, totalFit, overFit := resolveGFMTableLayout(m, 1200)
	if overFit || totalFit != 1200 || len(colsFit) != 6 {
		t.Fatalf("fit regime: total=%v over=%v cols=%v", totalFit, overFit, colsFit)
	}
	colsWrap, totalWrap, overWrap := resolveGFMTableLayout(m, 840)
	if overWrap || totalWrap != 840 {
		t.Fatalf("wrap-first regime: total=%v over=%v cols=%v", totalWrap, overWrap, colsWrap)
	}
	for i, w := range colsWrap {
		if w < m.Mins[i]-1 || w > m.Widths[i]+1 {
			t.Fatalf("wrap-first col %d width=%v out of [%v, %v]", i, w, m.Mins[i], m.Widths[i])
		}
	}
	colsScroll, totalScroll, overScroll := resolveGFMTableLayout(m, 520)
	if !overScroll || totalScroll != m.SumMin {
		t.Fatalf("scroll-second regime: total=%v over=%v cols=%v", totalScroll, overScroll, colsScroll)
	}

	// 2. Unit test edge fade visibility gating.
	fadeCases := []struct {
		x, maxX    float32
		left, right bool
	}{
		{0, 0, false, false},
		{0, 0.5, false, false},
		{0, 240, false, true},
		{100, 240, true, true},
		{240, 240, true, false},
	}
	for _, tc := range fadeCases {
		gotL, gotR := shouldShowGFMTableEdgeFades(tc.x, tc.maxX)
		if gotL != tc.left || gotR != tc.right {
			t.Errorf("shouldShowGFMTableEdgeFades(%v, %v) = (%v, %v), want (%v, %v)", tc.x, tc.maxX, gotL, gotR, tc.left, tc.right)
		}
	}

	// 3. Real headless MyGo render of a wide 6-column GFM table in a narrow 520px viewport:
	// must NOT hard-clip columns 4–6; must establish real horizontal scroll (MaxX > 0)
	// and reveal column 6 cleanly inside the viewport when scrolled right.
	wideSrc := strings.Join([]string{
		"---",
		"title: 宽表格横向滚动验证",
		"---",
		"",
		"| 实验组别 | 水凝胶配方组成 | 万古霉素浓度 | 凝胶化温度 | NIR 光热温升 | 成熟生物膜抑菌评价备注 |",
		"| :--- | :--- | :---: | :---: | :---: | :--- |",
		"| Q1-PBS | 无菌磷酸盐缓冲液空白对照 | 0 ug/mL | — | +1.2 °C | 基线生物膜完整未破坏 |",
		"| Q2-ExoGel | GelMA 10% + PDA 纳米颗粒 | 50 ug/mL | 31–33 °C | +14.8 °C | 生物膜清除率 96.4% 显著 |",
	}, "\n")

	doc, err := Parse(wideSrc)
	if err != nil {
		t.Fatalf("Parse wide table: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
	}

	const viewW = 520
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(style.Width(viewW)).Children(func() {
			v.Render()
		})
	}, viewW, 560)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	var scrollSt *ui.ScrollState
	for _, st := range v.gfmTableScrolls {
		scrollSt = st
		break
	}
	if scrollSt == nil {
		t.Fatalf("expected horizontal ScrollState registered for GFM table")
	}
	if scrollSt.MaxX() <= 20 {
		t.Fatalf("expected wide 6-column table in %dpx viewport to activate horizontal scroll (MaxX > 20), got MaxX=%.1f", viewW, scrollSt.MaxX())
	}
	showL, showR := shouldShowGFMTableEdgeFades(scrollSt.X(), scrollSt.MaxX())
	if showL || !showR {
		t.Fatalf("expected at-rest fade cues (left=false, right=true), got (%v, %v) at X=%.1f MaxX=%.1f", showL, showR, scrollSt.X(), scrollSt.MaxX())
	}
	saveShot := func(name string) {
		dir := strings.TrimSpace(os.Getenv("ASTERLAB_VERIFY_SHOT_DIR"))
		if dir == "" {
			return
		}
		if img := tt.Image(); img != nil {
			_ = os.MkdirAll(dir, 0o755)
			if f, err := os.Create(filepath.Join(dir, name)); err == nil {
				_ = png.Encode(f, img)
				_ = f.Close()
			}
		}
	}
	saveShot("asterdoc_wide_table_520px_rest.png")

	// Scroll to right end and confirm Column 6 header moves into the visible viewport.
	scrollSt.ScrollTo(scrollSt.MaxX(), 0)
	tt.Frame()
	tt.Frame()
	if scrollSt.X() <= 10 {
		t.Fatalf("expected horizontal ScrollTo to advance scrollSt.X(), got X=%.1f MaxX=%.1f", scrollSt.X(), scrollSt.MaxX())
	}
	col6Rect, ok := tt.Find("成熟生物膜抑菌评价备注")
	if !ok {
		t.Fatalf("expected column 6 header present after scrolling right, texts=%v", tt.Texts())
	}
	if col6Rect.X < 0 || col6Rect.X+col6Rect.W > float32(viewW)+2 {
		t.Fatalf("expected column 6 header visible within [0, %d] after scrolling right, got rect=%+v (X=%.1f MaxX=%.1f)", viewW, col6Rect, scrollSt.X(), scrollSt.MaxX())
	}
	saveShot("asterdoc_wide_table_520px_scrolled.png")
}
