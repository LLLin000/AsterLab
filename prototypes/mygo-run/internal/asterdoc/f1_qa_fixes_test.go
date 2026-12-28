package asterdoc

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"asterlab-mygo-prototype/internal/theme"
)

func TestF1_IMEPreeditDoesNotCommitOrCorruptBuffer(t *testing.T) {
	initial := "---\ntitle: IME 测试\n---\n\n实验记录："
	doc, err := Parse(initial)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	var committed []string
	curSource := initial
	var v *View
	v = &View{
		Doc:         doc,
		UnifiedLive: true,
		Mode:        ModeDesign,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		OnLiveProseChange: func(next string) {
			committed = append(committed, next)
			curSource = next
			if p, pErr := Parse(next); pErr == nil {
				doc = p
				v.Doc = p
			}
		},
	}
	v.OnChange = v.OnLiveProseChange

	rev := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		_ = rev.Get()
		v.Doc = doc
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			v.Render()
		})
	}, 900, 600)

	// Find the mounted prose editor and focus it at end of buffer.
	var ent *liveEditorEntry
	for _, e := range v.liveEditors {
		if e != nil && e.state != nil && strings.Contains(e.syncedText, "实验记录：") {
			ent = e
			break
		}
	}
	if ent == nil {
		t.Fatalf("expected mounted prose liveEditorEntry")
	}
	ent.state.Select(len(ent.syncedText), len(ent.syncedText))
	ent.edEl.Focus()
	tt.Frame()

	// 1. Start Chinese IME preedit: "ceshi"
	tt.Compose("ceshi", 5)
	if !ent.state.Composing() {
		t.Fatalf("expected editor to stay Composing()==true during IME preedit")
	}
	if len(committed) != 0 {
		t.Fatalf("IME preedit must NEVER commit raw pinyin to document source, got commits: %#v", committed)
	}
	if strings.Contains(curSource, "ceshi") {
		t.Fatalf("document source leaked raw pinyin during preedit: %q", curSource)
	}

	// 2. Trigger an external UI re-render mid-preedit: entry.state and MarkedRange MUST survive!
	rev.Set(rev.Peek() + 1)
	tt.Frame()
	if !ent.state.Composing() {
		t.Fatalf("reactive re-render wiped IME Composing() state")
	}
	if strings.Contains(curSource, "ceshi") {
		t.Fatalf("document source leaked raw pinyin after re-render mid-preedit: %q", curSource)
	}

	// 3. Commit CJK characters ("测试"): source must receive clean CJK with zero raw pinyin.
	tt.Type("测试")
	if ent.state.Composing() {
		t.Fatalf("expected Composing()==false after IME commit")
	}
	if !strings.Contains(curSource, "实验记录：测试") {
		t.Fatalf("expected committed CJK in source, got %q", curSource)
	}
	if strings.Contains(curSource, "ceshi") {
		t.Fatalf("committed source still contains raw pinyin: %q", curSource)
	}

	// 4. Cancel composition cleanly: must not commit cancelled preedit.
	commitsBeforeCancel := len(committed)
	tt.Compose("quxiao", 6)
	tt.Compose("", 0)
	if ent.state.Composing() {
		t.Fatalf("expected Composing()==false after cancelled composition")
	}
	if strings.Contains(curSource, "quxiao") {
		t.Fatalf("cancelled preedit leaked into source: %q", curSource)
	}
	if len(committed) != commitsBeforeCancel {
		t.Fatalf("cancelled preedit should not trigger extra commits: before=%d after=%d", commitsBeforeCancel, len(committed))
	}
}

func TestF1_SlashStepEnterCreatesStepAndFocusesBody(t *testing.T) {
	initial := "---\ntitle: Slash 测试\n---\n\n"
	curSource := initial
	doc, err := Parse(curSource)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	rev := ui.NewSignal(0)
	var v *View
	v = &View{
		Doc:         doc,
		UnifiedLive: true,
		Mode:        ModeDesign,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		SlashItems:  []SlashCommandItem{DefaultStepSlashItem()},
		OnChange: func(next string) {
			curSource = next
			if p, pErr := Parse(next); pErr == nil {
				doc = p
				v.Doc = p
			}
			rev.Set(rev.Peek() + 1)
		},
		OnLiveProseChange: func(next string) {
			curSource = next
			if p, pErr := Parse(next); pErr == nil {
				doc = p
				v.Doc = p
			}
		},
	}

	tt := ui.NewTester(func() {
		_ = rev.Get()
		v.Doc = doc
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			v.Render()
		})
	}, 900, 600)

	var ent *liveEditorEntry
	for _, e := range v.liveEditors {
		if e != nil && e.state != nil {
			ent = e
			break
		}
	}
	if ent == nil {
		t.Fatalf("expected blank doc prose editor")
	}
	ent.edEl.Focus()
	tt.Frame()

	tt.Type("/")
	tt.Type("step")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	if !strings.Contains(curSource, "<step") || !strings.Contains(curSource, "</step>") {
		t.Fatalf("expected /step + Enter to insert paired <step> block, got:\n%s", curSource)
	}
	if strings.Contains(curSource, "\n/step") || strings.HasPrefix(strings.TrimSpace(curSource), "/step") {
		t.Fatalf("expected /step trigger text to be cleanly replaced, got:\n%s", curSource)
	}
	// Focus should select the default title ("步骤 1") right after "### " so typing immediately
	// renames the step naturally, and pressing Enter moves cleanly into free Markdown body.
	tt.Type("加入 PBS 缓冲液")
	tt.Key(0, ui.KeyEnter)
	tt.Type("37°C 静置 10 min")
	tt.Frame()
	if !strings.Contains(curSource, "### 加入 PBS 缓冲液") {
		t.Fatalf("expected typing after /step+Enter to replace default step title, got:\n%s", curSource)
	}
	if !strings.Contains(curSource, "37°C 静置 10 min") {
		t.Fatalf("expected Enter+typing inside new step to land cleanly in step body, got:\n%s", curSource)
	}
}

func TestF1_WikilinkSingleBracketsAndDecimalName(t *testing.T) {
	th := theme.LightTheme()
	tok := theme.GetTokens(th)
	line := "参照 [[GelMA+10% (Batch #2) [final] & pH7.4]] 以及 [[Protocol [v2]|实验方案 [终稿]]] 继续操作"

	var opened []string
	_, repls, _ := computeLivePreviewDecorationsFull(
		line,
		-1,
		false,
		th,
		tok,
		nil,
		0,
		true,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		func(rel string) { opened = append(opened, rel) },
	)

	var labels []string
	for _, r := range repls {
		if r.Interactive && r.Label != "" {
			labels = append(labels, r.Label)
		}
	}
	if len(labels) != 2 {
		t.Fatalf("expected 2 clickable wikilink pills, got %d (%v)", len(labels), labels)
	}
	if labels[0] != "GelMA+10% (Batch #2) [final] & pH7.4" {
		t.Fatalf("wikilink[0] label = %q, want %q", labels[0], "GelMA+10% (Batch #2) [final] & pH7.4")
	}
	if labels[1] != "实验方案 [终稿]" {
		t.Fatalf("wikilink[1] label = %q, want %q", labels[1], "实验方案 [终稿]")
	}

	cues := collectLinkAndCageSemanticCues(line, 0, true)
	if len(cues) != 2 {
		t.Fatalf("expected 2 wikilink semantic cues, got %d (%+v)", len(cues), cues)
	}
	if cues[0].PantryCode != "GelMA+10% (Batch #2) [final] & pH7.4" {
		t.Fatalf("cue[0] target = %q", cues[0].PantryCode)
	}
	if cues[1].PantryCode != "Protocol [v2]" || cues[1].ReagentName != "实验方案 [终稿]" {
		t.Fatalf("cue[1] = (%q, %q)", cues[1].PantryCode, cues[1].ReagentName)
	}
	_ = opened
}

func TestF1_CtrlEInsideFocusedEditorTogglesMode(t *testing.T) {
	src := "---\ntitle: Hotkey 测试\n---\n\n测试正文内容"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	toggles := 0
	v := &View{
		Doc:          doc,
		UnifiedLive:  true,
		Mode:         ModeDesign,
		Allowed:      map[string]bool{PermDocumentEdit: true},
		OnToggleMode: func() { toggles++ },
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			v.Render()
		})
	}, 900, 600)

	var ent *liveEditorEntry
	for _, e := range v.liveEditors {
		if e != nil && e.state != nil {
			ent = e
			break
		}
	}
	if ent == nil {
		t.Fatalf("expected mounted editor")
	}
	ent.edEl.Focus()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyE)
	if toggles != 1 {
		t.Fatalf("expected Cmd/Ctrl+E inside focused editor to invoke OnToggleMode once, got %d", toggles)
	}
}

func TestF1_CompactCheckboxesMinSize(t *testing.T) {
	src := "---\ntitle: Checkbox 测试\n---\n\n- [ ] 检查细胞状态\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	defer theme.SetActiveDensity(theme.DensityDefault)
	theme.SetActiveDensity(theme.DensityCompact)

	for _, tc := range []struct {
		name   string
		mobile bool
		minSz  float32
	}{
		{name: "desktop_compact", mobile: false, minSz: 14},
		{name: "mobile_compact", mobile: true, minSz: 18},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &View{
				Doc:           doc,
				UnifiedLive:   true,
				Mode:          ModeDesign,
				MobileCompact: tc.mobile,
				Allowed:       map[string]bool{PermDocumentEdit: true},
			}
			tt := ui.NewTester(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					v.Render()
				})
			}, 420, 300)

			found := false
			for _, node := range tt.AccessAll() {
				if node.Name == "未完成" && node.Role == ui.RoleButton {
					found = true
					if node.Bounds.W < tc.minSz || node.Bounds.H < tc.minSz {
						t.Fatalf("%s checkbox bounds %.1fx%.1f smaller than minimum %.0fx%.0f", tc.name, node.Bounds.W, node.Bounds.H, tc.minSz, tc.minSz)
					}
				}
			}
			if !found {
				t.Fatalf("%s: checkbox button not found in accessibility tree", tc.name)
			}
		})
	}
}

func TestF1_UnclosedStepTagRemainsVisibleWithWarning(t *testing.T) {
	th := theme.LightTheme()
	tok := theme.GetTokens(th)

	unclosed := "<step title=\"未闭合步骤\">\n这里忘了写结束标签\n"
	_, repls, diags, inlays := computeLivePreviewDecorationsCore(
		unclosed, -1, false, th, tok, nil, 0, true, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	for _, r := range repls {
		if r.Start == 0 && r.Text == "" {
			t.Fatalf("unclosed <step> tag must NOT be silently hidden by empty replacement")
		}
	}
	if len(diags) == 0 || diags[0].Severity != editor.SeverityWarning {
		t.Fatalf("expected warning diagnostic for unclosed <step>, got %+v", diags)
	}
	if len(inlays) == 0 || !strings.Contains(inlays[0].Text, "</step>") {
		t.Fatalf("expected inline warning inlay hint for unclosed <step>, got %+v", inlays)
	}

	strayClose := "普通文字\n</step>\n"
	_, repls2, diags2, inlays2 := computeLivePreviewDecorationsCore(
		strayClose, -1, false, th, tok, nil, 0, true, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	closeStart := strings.Index(strayClose, "</step>")
	for _, r := range repls2 {
		if r.Start == closeStart && r.Text == "" {
			t.Fatalf("stray </step> tag must NOT be silently hidden")
		}
	}
	if len(diags2) == 0 || len(inlays2) == 0 {
		t.Fatalf("expected warning diagnostic and inlay for stray </step>, got diags=%+v inlays=%+v", diags2, inlays2)
	}

	paired := "<step>\n内容\n</step>\n"
	_, repls3, diags3, inlays3 := computeLivePreviewDecorationsCore(
		paired, -1, false, th, tok, nil, 0, true, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	if len(diags3) != 0 || len(inlays3) != 0 {
		t.Fatalf("paired <step>...</step> should have 0 warnings, got diags=%+v inlays=%+v", diags3, inlays3)
	}
	hiddenCount := 0
	for _, r := range repls3 {
		if r.Text == "" && r.Content == nil {
			hiddenCount++
		}
	}
	if hiddenCount < 2 {
		t.Fatalf("expected paired <step> and </step> lines to be hidden, hiddenCount=%d", hiddenCount)
	}
}

func TestF1_StripBOMAndZWSPOnInputAndPaste(t *testing.T) {
	initial := "---\ntitle: Sanitize 测试\n---\n\n内容："
	curSource := initial
	doc, err := Parse(curSource)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	var v *View
	v = &View{
		Doc:         doc,
		UnifiedLive: true,
		Mode:        ModeDesign,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		OnLiveProseChange: func(next string) {
			curSource = next
			if p, pErr := Parse(next); pErr == nil {
				doc = p
				v.Doc = p
			}
		},
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			v.Render()
		})
	}, 800, 500)

	var ent *liveEditorEntry
	for _, e := range v.liveEditors {
		if e != nil && e.state != nil {
			ent = e
			break
		}
	}
	if ent == nil {
		t.Fatalf("expected prose editor")
	}
	ent.state.Select(len(ent.syncedText), len(ent.syncedText))
	ent.edEl.Focus()
	tt.Frame()

	// 1. Direct text input containing BOM + ZWSP
	tt.Type("\ufeffGelMA\u200b10%")
	if strings.Contains(curSource, "\ufeff") || strings.Contains(curSource, "\u200b") {
		t.Fatalf("BOM or ZWSP leaked into source via InputText: %q", curSource)
	}
	if !strings.Contains(curSource, "内容：GelMA10%") {
		t.Fatalf("expected clean sanitized text, got %q", curSource)
	}

	// 2. Direct buffer edit simulating clipboard paste with BOM + ZWSP
	end := ent.state.Buffer.Len()
	ent.state.Buffer.Edit(editor.Edit{Start: end, End: end, Text: " \ufeffpH\u200b7.4"})
	tt.Frame()
	if strings.Contains(curSource, "\ufeff") || strings.Contains(curSource, "\u200b") {
		t.Fatalf("BOM or ZWSP leaked into source via paste edit: %q", curSource)
	}
	if !strings.Contains(curSource, "GelMA10% pH7.4") {
		t.Fatalf("expected clean pasted text, got %q", curSource)
	}
}

func TestF1_ExplicitStepTitleAttributePreferred(t *testing.T) {
	src := "---\ntitle: Step Title 测试\n---\n\n<step title=\"配制 PBS 缓冲液\">\n- [ ] 称量 8g NaCl\n- [ ] 定容至 1 L\n</step>\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	ResetRenderCaches()
	tree := CachedParseStepTree(src, doc, -1)
	if len(tree.Flat) != 1 {
		t.Fatalf("expected 1 step node, got %d", len(tree.Flat))
	}
	if tree.Flat[0].Title != "配制 PBS 缓冲液" {
		t.Fatalf("step tree title = %q, want %q", tree.Flat[0].Title, "配制 PBS 缓冲液")
	}
	outline := CachedParseDocumentOutline(src, doc)
	if len(outline) == 0 || outline[0].Title != "配制 PBS 缓冲液" {
		t.Fatalf("outline title = %+v, want %q", outline, "配制 PBS 缓冲液")
	}

	segs := CachedSplitDocumentSegments(src, doc, -1)
	vis := expandSegmentsForStepContainers(src, segs, tree, -1)
	var hasVirtualHdr, hasChecklistBody bool
	for _, vs := range vis {
		if vs.isStepHeader && vs.isVirtualStepHeader && vs.stepNode != nil && vs.stepNode.Title == "配制 PBS 缓冲液" {
			hasVirtualHdr = true
		}
		if !vs.isStepHeader && strings.Contains(vs.seg.Text, "- [ ] 称量 8g NaCl") {
			hasChecklistBody = true
		}
	}
	if !hasVirtualHdr {
		t.Fatalf("expected explicit <step title=...> to render as virtual step header")
	}
	if !hasChecklistBody {
		t.Fatalf("expected first checklist body line to remain in step body instead of being stolen as header")
	}
}

func buildMega2000TestDoc() string {
	var b strings.Builder
	b.WriteString("---\ntitle: Mega2000 性能基准文档\ndate: 2026-12-27\nstage: planned\n---\n\n")
	for s := 1; s <= 40; s++ {
		fmt.Fprintf(&b, "<step title=\"步骤 %02d 实验操作\">\n", s)
		fmt.Fprintf(&b, "## 步骤 %02d 实验操作\n", s)
		for l := 1; l <= 46; l++ {
			fmt.Fprintf(&b, "- 第 %02d.%02d 行：加入 10.5 mL PBS 缓冲液（pH 7.4），于 37.0 °C 轻柔混匀 15 min，记录对照组与处理组读数。\n", s, l)
		}
		b.WriteString("</step>\n\n")
	}
	return b.String()
}

func TestF1_Perf2000LineDocTypingAnd50KBPasteAndDispose(t *testing.T) {
	src := buildMega2000TestDoc()
	if strings.Count(src, "\n") < 1900 {
		t.Fatalf("expected ~2000 lines, got %d", strings.Count(src, "\n"))
	}
	curSource := src
	doc, err := Parse(curSource)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	fullRenderCount := 0
	liveProseCommits := 0
	var v *View
	v = &View{
		Doc:         doc,
		UnifiedLive: true,
		Mode:        ModeDesign,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		OnLiveProseChange: func(next string) {
			liveProseCommits++
			curSource = next
			if p, pErr := Parse(next); pErr == nil {
				doc = p
				v.Doc = p
			}
		},
	}

	tMountStart := time.Now()
	tt := ui.NewTester(func() {
		fullRenderCount++
		v.Doc = doc
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			v.Render()
		})
	}, 1200, 800)
	mountDur := time.Since(tMountStart)
	rendersAfterMount := fullRenderCount

	var firstBody *liveEditorEntry
	for k, e := range v.liveEditors {
		if strings.HasPrefix(k, "prose-flow:") && e != nil && e.state != nil && strings.Contains(e.syncedText, "第 01.01 行") {
			firstBody = e
			break
		}
	}
	if firstBody == nil {
		t.Fatalf("expected step 1 body liveEditorEntry (total editors=%d)", len(v.liveEditors))
	}

	firstBody.state.Select(len(firstBody.syncedText), len(firstBody.syncedText))
	firstBody.edEl.Focus()
	tt.Frame()

	// Measure 10 live prose keystrokes on a 2000-line doc.
	var keyDurs []time.Duration
	for i := 0; i < 10; i++ {
		t0 := time.Now()
		tt.Type("a")
		keyDurs = append(keyDurs, time.Since(t0))
	}
	if fullRenderCount != rendersAfterMount {
		t.Fatalf("expected 0 root View.Render rebuilds during plain prose typing, before=%d after=%d", rendersAfterMount, fullRenderCount)
	}
	if liveProseCommits < 10 {
		t.Fatalf("expected >=10 fast prose commits, got %d", liveProseCommits)
	}
	var totalKey time.Duration
	for _, d := range keyDurs {
		totalKey += d
	}
	avgKey := totalKey / time.Duration(len(keyDurs))
	t.Logf("Mega2000 (%d lines, %d editors): initialMount=%v, avgKeystroke=%v (samples=%v)",
		strings.Count(src, "\n"), len(v.liveEditors), mountDur, avgKey, keyDurs)
	if avgKey > 100*time.Millisecond {
		t.Fatalf("Mega2000 avg keystroke too slow: %v (want <100ms)", avgKey)
	}

	// Measure 50KB paste into first segment.
	paste50KB := strings.Repeat("记录细胞活性与荧光强度数据，样品批号 Batch2026，浓度 10.5 μM。", 750)
	if len(paste50KB) < 50*1024 {
		paste50KB += strings.Repeat("x", 50*1024-len(paste50KB))
	}
	tPaste := time.Now()
	endOff := firstBody.state.Buffer.Len()
	firstBody.state.Buffer.Edit(editor.Edit{Start: endOff, End: endOff, Text: "\n" + paste50KB})
	tt.Frame()
	pasteDur := time.Since(tPaste)
	t.Logf("Mega2000 50KB paste (%d bytes): %v", len(paste50KB), pasteDur)
	if pasteDur > 500*time.Millisecond {
		t.Fatalf("50KB paste too slow: %v (want <500ms)", pasteDur)
	}

	// Verify Dispose releases cached editors & per-frame state (MEM-01).
	v.Dispose()
	if len(v.liveEditors) != 0 {
		t.Fatalf("expected Dispose() to clear liveEditors, remaining=%d", len(v.liveEditors))
	}
}
