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

func buildBenchmark10KMarkdown() string {
	var sb strings.Builder
	sb.Grow(800 * 1024)
	sb.WriteString("---\ntitle: 10,000-Line Ultra-Scale Scientific Benchmark\ndate: 2026-12-28\n---\n\n")
	sb.WriteString("# 大规模原生 Markdown 性能压测文档\n\n")
	sb.WriteString("第一段普通实验观察记录用于测试光标在纯文本行之间快速移动和连续输入时的零开销路径。\n")
	sb.WriteString("第二段普通实验观察记录不包含内联标记用于验证纯文本行光标切换的 O(1) 跳过。\n\n")
	// 500 sections x 20 lines = ~10,000 lines (~750 KB), rich mix of prose, headings,
	// tasks, inline bold/code/math, and periodic <step> blocks.
	for i := 1; i <= 500; i++ {
		if i%10 == 1 {
			fmt.Fprintf(&sb, "<step mode=\"hands_on\" duration=\"15m\">\n")
			fmt.Fprintf(&sb, "### 实验批次 %03d：细胞接种与梯度加药\n", i)
			fmt.Fprintf(&sb, "- [ ] 用 PBS 润洗细胞两遍并吸弃上清\n")
			fmt.Fprintf(&sb, "- [x] 加入 **100 μL** 含药培养基 `DMEM+10%%FBS` 并混匀\n")
			fmt.Fprintf(&sb, "记录批次 %03d 接种后细胞状态良好无明显漂浮杂质。\n", i)
			fmt.Fprintf(&sb, "</step>\n\n")
		} else {
			fmt.Fprintf(&sb, "## 观察记录分节 %03d\n", i)
			fmt.Fprintf(&sb, "普通纯文本记录行 A：显微镜视野下细胞贴壁均匀形态完整密度适宜。\n")
			fmt.Fprintf(&sb, "普通纯文本记录行 B：对照组与处理组同步换液保持培养箱稳定条件。\n")
			fmt.Fprintf(&sb, "含格式行：**关键读数** `OD450 = 1.24` 且拟合方程为 $y = ax + b$，详见 [[相关笔记%03d]]。\n", i)
			fmt.Fprintf(&sb, "- [ ] 复核批次 %03d 原始板读数与空白校正曲线\n", i)
		}
		for j := 0; j < 14; j++ {
			if j%3 == 0 {
				fmt.Fprintf(&sb, "第 %03d-%02d 行实验过程详细记录说明试剂配制顺序与加样节奏保持恒定。\n", i, j)
			} else if j%3 == 1 {
				fmt.Fprintf(&sb, "第 %03d-%02d 行：**加样浓度** `25 μg/mL`，*重复孔一致*，温度 37.0°C。\n", i, j)
			} else {
				fmt.Fprintf(&sb, "第 %03d-%02d 行普通正文继续补充当日实验环境与仪器运行状态观察结果。\n", i, j)
			}
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

func BenchmarkMD_10KLines_ActiveLineKeystroke(b *testing.B) {
	src := buildBenchmark10KMarkdown()
	buf := editor.NewBuffer(src)
	targetLn := 7 // plain prose line near top
	lineStr := strings.TrimRight(buf.Line(targetLn), "\r\n")
	baseSig, canSkip := activeLineDecorFingerprint(lineStr, len(lineStr))
	if !canSkip {
		b.Fatalf("expected plain prose line to qualify for O(1) active-line skip")
	}
	off := 0
	for l := 0; l < targetLn; l++ {
		off += len(buf.Line(l))
	}
	insertAt := off + len(lineStr)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Edit(editor.Edit{Start: insertAt, End: insertAt, Text: "x"})
		curLine := strings.TrimRight(buf.Line(targetLn), "\r\n")
		sig, ok := activeLineDecorFingerprint(curLine, len(curLine))
		if !ok || sig != baseSig {
			b.Fatalf("unexpected fingerprint mismatch")
		}
		buf.Edit(editor.Edit{Start: insertAt, End: insertAt + 1, Text: ""})
	}
}

func BenchmarkMD_10KLines_CursorMovePlainLine(b *testing.B) {
	src := buildBenchmark10KMarkdown()
	buf := editor.NewBuffer(src)
	lines := strings.SplitAfter(src, "\n")
	plain := make([]bool, len(lines))
	for i, rl := range lines {
		plain[i] = isPlainCursorLineFast(strings.TrimRight(rl, "\r\n"))
	}
	lnA, lnB := 7, 8
	if !plain[lnA] || !plain[lnB] {
		b.Fatalf("expected lines %d and %d to be plain prose lines", lnA, lnB)
	}
	b.ReportAllocs()
	b.ResetTimer()
	cur := lnA
	for i := 0; i < b.N; i++ {
		next := lnB
		if cur == lnB {
			next = lnA
		}
		if plain[cur] && plain[next] {
			line := strings.TrimRight(buf.Line(next), "\r\n")
			_, _ = activeLineDecorFingerprint(line, 0)
			cur = next
		}
	}
}

func BenchmarkMD_10KLines_ViewportDecorationRefresh(b *testing.B) {
	src := buildBenchmark10KMarkdown()
	doc, err := Parse(src)
	if err != nil {
		b.Fatalf("Parse failed: %v", err)
	}
	uiTheme := &ui.Theme{}
	tok := theme.GetTokens(uiTheme)
	stepTree := CachedParseStepTree(src, doc, -1)
	frameCtx := &liveFrameDecorCtx{
		stepTree: stepTree,
		visFirst: 5000,
		visLast:  5060,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, _, _, _ = computeLivePreviewDecorationsEx(
			src, 5025, 0, 0, true, uiTheme, tok, doc, 0, true,
			nil, nil, nil, nil, nil, nil, nil, nil, frameCtx,
		)
	}
}

func TestMD_10KLines_PerfReportAndParity(t *testing.T) {
	src := buildBenchmark10KMarkdown()
	lineCount := strings.Count(src, "\n") + 1
	if lineCount < 9500 {
		t.Fatalf("expected ~10K lines, got %d", lineCount)
	}

	t0 := time.Now()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse 10K failed: %v", err)
	}
	parseDur := time.Since(t0)

	latest := src
	liveCommits := 0
	var v *View
	v = &View{
		Doc:         doc,
		UnifiedLive: true,
		Mode:        ModeDesign,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		OnLiveProseChange: func(next string) {
			// Mirror production vault_host fast path: update Doc.Source in place
			// without blocking the UI thread on full ParseResilient or fsync.
			liveCommits++
			latest = next
			if v.Doc != nil {
				v.Doc.Source = next
			}
		},
	}

	tMount0 := time.Now()
	tt := ui.NewTester(func() {
		ui.ScrollView().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
		).Children(func() {
			v.Render()
		})
	}, 1280, 820)
	defer tt.Close()
	mountDur := time.Since(tMount0)

	var ent *liveEditorEntry
	for _, e := range v.liveEditors {
		ent = e
		break
	}
	if ent == nil {
		t.Fatalf("expected single-buffer live editor on 10K doc")
	}

	// Find our two adjacent plain prose lines inside the mounted editor buffer.
	plainLn1 := -1
	for ln := 0; ln < min(20, ent.state.Buffer.LineCount()-1); ln++ {
		if strings.Contains(ent.state.Buffer.Line(ln), "第一段普通实验观察记录") {
			plainLn1 = ln
			break
		}
	}
	if plainLn1 < 0 {
		t.Fatalf("could not locate plain prose test line in mounted buffer")
	}
	lineOff := 0
	for l := 0; l < plainLn1; l++ {
		lineOff += len(ent.state.Buffer.Line(l))
	}
	lineLen := len(strings.TrimRight(ent.state.Buffer.Line(plainLn1), "\r\n"))
	ent.edEl.Focus()
	ent.state.Select(lineOff+lineLen, lineOff+lineLen)
	tt.Frame()

	// Measure 10 live keystrokes end-to-end (including full MyGo UI frame!).
	var keyTotal time.Duration
	for i := 0; i < 10; i++ {
		ts := time.Now()
		tt.Type("a")
		keyTotal += time.Since(ts)
	}
	avgKey := keyTotal / 10

	// Measure 10 live ArrowDown / ArrowUp cursor moves between adjacent plain prose lines.
	var moveTotal time.Duration
	for i := 0; i < 10; i++ {
		ts := time.Now()
		if i%2 == 0 {
			tt.Key(0, ui.KeyDown)
		} else {
			tt.Key(0, ui.KeyUp)
		}
		moveTotal += time.Since(ts)
	}
	avgMove := moveTotal / 10

	if !strings.Contains(latest, "aaaaaaaaaa") || liveCommits < 10 {
		t.Fatalf("expected 10 typed chars to commit cleanly (commits=%d)", liveCommits)
	}
	t.Logf("10K-Line Benchmark (%d lines, %d KB): Parse=%v, ColdMount=%v, AvgKeystrokeUI=%v, AvgCursorMoveUI=%v, Editors=%d",
		lineCount, len(src)/1024, parseDur, mountDur, avgKey, avgMove, len(v.liveEditors))
}
