package asterdoc

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRenderDocumentSheetPureMarkdownWithAndWithoutFrontmatter(t *testing.T) {
	cases := []struct {
		name      string
		src       string
		wantTitle string
		wantBody  string
	}{
		{
			name: "frontmatter_pure_markdown",
			src: `---
asterml: "2.1"
title: "GPV 水凝胶筛选方案"
date: 2026-08-15
stage: planned
---

# GPV 水凝胶筛选方案

## 1. 配液准备
称取 GelMA 50 mg 溶于 1 mL PBS，37°C 水浴溶解。
`,
			wantTitle: "GPV 水凝胶筛选方案",
			wantBody:  "称取 GelMA 50 mg 溶于 1 mL PBS",
		},
		{
			name: "bare_markdown_h1",
			src: `# 菌落涂布预实验记录

准备 LB 固体培养基平板，每组设置 3 个平行孔。
`,
			wantTitle: "菌落涂布预实验记录",
			wantBody:  "准备 LB 固体培养基平板",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, blkErrs := ParseResilient(tc.src)
			if doc == nil || len(blkErrs) > 0 {
				t.Fatalf("ParseResilient(%s) failed: doc=%v errs=%v", tc.name, doc, blkErrs)
			}
			v := &View{
				Doc:      doc,
				Registry: BuiltinRegistry(),
				Mode:     ModeProtocol,
				ReadOnly: true,
			}
			tester := ui.NewTester(func() {
				v.RenderDocumentSheet()
			}, 960, 720)
			tester.Frame()

			if tester.HasText("未命名实验方案") {
				t.Fatalf("pure markdown .asterml must NOT render as 未命名实验方案; texts=%v", tester.Texts())
			}
			if !tester.HasText(tc.wantTitle) {
				t.Fatalf("expected title %q in rendered sheet, got texts=%v", tc.wantTitle, tester.Texts())
			}
			if !tester.HasText(tc.wantBody) {
				t.Fatalf("expected body text %q in rendered sheet, got texts=%v", tc.wantBody, tester.Texts())
			}

			// Also verify UnifiedLive canvas mounts live Markdown editors containing the full prose body.
			if got := doc.DisplayTitle(); got != tc.wantTitle {
				t.Fatalf("doc.DisplayTitle() = %q, want %q", got, tc.wantTitle)
			}
			liveView := &View{
				Doc:           doc,
				Registry:      BuiltinRegistry(),
				Mode:          ModeDesign,
				UnifiedLive:   true,
				DocumentTitle: doc.DisplayTitle(),
				ReadOnly:      true,
			}
			liveTester := ui.NewTester(func() {
				liveView.Render()
			}, 960, 720)
			liveTester.Frame()
			foundBodyInLive := liveTester.HasText(tc.wantBody)
			if !foundBodyInLive {
				for _, ent := range liveView.liveEditors {
					if ent != nil && ent.state != nil && strings.Contains(ent.state.Buffer.String(), tc.wantBody) {
						foundBodyInLive = true
						break
					}
				}
			}
			if !foundBodyInLive {
				t.Fatalf("expected UnifiedLive pure markdown body %q in liveEditors or texts, got texts=%v", tc.wantBody, liveTester.Texts())
			}
		})
	}
}

func TestChatCardBlocksRenderViaChatFenceInUnifiedLiveAndSheet(t *testing.T) {
	src := `---
asterml: "2.1"
title: "GPV 水凝胶抗菌方案"
date: 2026-04-08
---

# GPV 水凝胶抗菌方案

` + "```asterlab" + `
kind: protocol_brief
title: GPV 复合水凝胶成胶与抑菌方案
goal: 评估 GelMA + ε-PL-MA + Vancomycin 对 MRSA 生物膜清除率
steps:
  - 称取 GelMA 50 mg + LAP 2.5 mg
  - 405 nm 蓝光交联 30 s
` + "```" + `

` + "```asterlab" + `
kind: mass_volume
title: GelMA 母液配制
reagent: GelMA
mass_mg: 50
volume_ml: 1
` + "```" + `
`
	doc, blkErrs := ParseResilient(src)
	if doc == nil {
		t.Fatalf("ParseResilient returned nil doc")
	}
	if len(blkErrs) != 0 {
		t.Fatalf("expected 0 BlockParseErrors for chat-card blocks, got %+v", blkErrs)
	}
	if len(doc.Modules) != 2 || !doc.Modules[0].CardPreview || !doc.Modules[1].CardPreview {
		t.Fatalf("expected 2 CardPreview modules, got %+v", doc.Modules)
	}

	// 1. UnifiedLive view
	vLive := &View{
		Doc:           doc,
		Registry:      BuiltinRegistry(),
		Mode:          ModeDesign,
		UnifiedLive:   true,
		DocumentTitle: doc.DisplayTitle(),
		ReadOnly:      true,
	}
	tLive := ui.NewTester(func() { vLive.Render() }, 960, 720)
	tLive.Frame()
	if tLive.HasText("无法渲染") || tLive.HasText("缺少渲染器") || tLive.HasText("未注册") {
		t.Fatalf("UnifiedLive rendered a rendererGap/error for chat-card block: %v", tLive.Texts())
	}
	if !tLive.HasText("GPV 复合水凝胶成胶与抑菌方案") || !tLive.HasText("GelMA 母液配制") {
		t.Fatalf("expected chat-card titles rendered in UnifiedLive, got %v", tLive.Texts())
	}

	// 2. RenderDocumentSheet view
	vSheet := &View{
		Doc:      doc,
		Registry: BuiltinRegistry(),
		Mode:     ModeProtocol,
		ReadOnly: true,
	}
	tSheet := ui.NewTester(func() { vSheet.RenderDocumentSheet() }, 960, 720)
	tSheet.Frame()
	if tSheet.HasText("未命名实验方案") || tSheet.HasText("unsupported") {
		t.Fatalf("sheet view failed on chat-card block: %v", tSheet.Texts())
	}
	if !tSheet.HasText("GPV 水凝胶抗菌方案") || !tSheet.HasText("GPV 复合水凝胶成胶与抑菌方案") {
		t.Fatalf("expected sheet title and chat-card content, got %v", tSheet.Texts())
	}
}
