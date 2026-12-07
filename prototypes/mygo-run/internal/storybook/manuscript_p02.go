package storybook

import (
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

// --- Generic Semantic Composition Data Model (never specialized per experiment) ---

type p02InlineSeg struct {
	text string
	kind string // "" | "plain" | "editable" | "calc" | "timer"
}

type p02AxisItem struct {
	id       string
	label    string
	sublabel string
}

type p02StepObject struct {
	kind        string // "" | "plate" | "vessels" | "dilution"
	title       string
	rows        int
	cols        int
	topology    string
	wells       map[string]plateui.WellState
	vesselNotes []string // concise per-axis-item formulation summary when kind == "vessels"
	tableRows   [][3]string
}

type p02Step struct {
	num        string
	title      string
	subtitle   string
	checks     []string
	paragraphs [][]p02InlineSeg
	marginNote string
	marginWarn bool
	object     *p02StepObject
}

type p02AlignedCell struct {
	axisID  string
	val     float64 // normalized 0..1 bar height for bar_quant
	valText string
	subText string
	dots    []float64
	aspect  string // "square" | "wide" | "tall"
	liveN   int
	deadN   int
	bandW   int // 1..4 for gel band thickness
	plateR  int
	plateC0 int
	plateC1 int
}

type p02AlignedPanel struct {
	label string // e.g. "A  CV · OD590"
	kind  string // "bar_quant" | "image_series" | "plate_glyphs"
	cells []p02AlignedCell
}

type p02Doc struct {
	id             string
	tabLabel       string
	eyebrow        string
	title          string
	subtitle       string
	alignAxis      string // "" | "group" | "timepoint" | "sample"
	alignLabel     string // e.g. "DESIGN · 按实验分组对齐"
	axisItems      []p02AxisItem
	axisIndex      map[string]int
	axisLabels     map[string]string
	designFootnote string
	steps          []p02Step
	alignedTitle   string
	alignedPanels  []p02AlignedPanel
	conclusion     string
}

type p02BandKind string

const (
	p02BandDesignIndex    p02BandKind = "DesignIndex"
	p02BandStepWithObject p02BandKind = "StepWithObject"
	p02BandLinearProse    p02BandKind = "LinearProse"
	p02BandAlignedResults p02BandKind = "AlignedResults"
)

type p02ComposedBand struct {
	kind p02BandKind
	step *p02Step
	doc  *p02Doc
}

// composeP02Bands deterministically maps a generic p02Doc + SciGraph relationships
// into semantic composition bands (Sequence / Association / Alignment / Linear fallback)
// without inspecting any experiment-specific ID.
func composeP02Bands(doc p02Doc) []p02ComposedBand {
	var bands []p02ComposedBand
	if doc.alignAxis != "" && len(doc.axisItems) > 0 {
		bands = append(bands, p02ComposedBand{kind: p02BandDesignIndex, doc: &doc})
	}
	for i := range doc.steps {
		st := &doc.steps[i]
		if st.object != nil && st.object.kind != "" {
			bands = append(bands, p02ComposedBand{kind: p02BandStepWithObject, step: st, doc: &doc})
		} else {
			bands = append(bands, p02ComposedBand{kind: p02BandLinearProse, step: st, doc: &doc})
		}
	}
	if doc.alignAxis != "" && len(doc.alignedPanels) > 0 {
		bands = append(bands, p02ComposedBand{kind: p02BandAlignedResults, doc: &doc})
	}
	return bands
}

// --- 4 Generic Experimental Presets (P0.2-08) ---

func buildP02Presets() []p02Doc {
	// 1. Biofilm Dual-Assay (Aligned by Group)
	bfIdx := map[string]int{"hama": 0, "van": 1, "lys": 2, "vl": 3}
	bfLbl := map[string]string{"hama": "HAMA", "van": "Van", "lys": "Lys", "vl": "Van + Lys"}
	bfWells := map[string]plateui.WellState{}
	for gi, g := range []struct{ id, row string }{{"hama", "B"}, {"van", "C"}, {"lys", "D"}, {"vl", "E"}} {
		for col := 2; col <= 5; col++ {
			bfWells[fmt.Sprintf("%s%d", g.row, col)] = plateui.WellState{
				Group: g.id, SampleID: fmt.Sprintf("U%d-%d", gi+1, col-1),
			}
		}
	}
	biofilm := p02Doc{
		id: "biofilm", tabLabel: "Biofilm (分组对齐)",
		eyebrow: "EXPERIMENT 007 / BIOFILM", title: "Biofilm assay",
		subtitle:  "材料处理与生物膜双支路评价（CV 定量 + CLSM 共聚焦）",
		alignAxis: "group", alignLabel: "DESIGN",
		axisItems: []p02AxisItem{
			{id: "hama", label: "HAMA", sublabel: "载体对照"},
			{id: "van", label: "Van", sublabel: "单药"},
			{id: "lys", label: "Lys", sublabel: "单药"},
			{id: "vl", label: "Van + Lys", sublabel: "联合处理组"},
		},
		axisIndex: bfIdx, axisLabels: bfLbl,
		designFootnote: "每组 n = 3 独立生物重复 · CV 96 孔板每组分配 4 孔技术复孔 · CLSM 玻底皿仅共享分组条件（SharedCondition）",
		steps: []p02Step{
			{
				num: "01", title: "样本制备", subtitle: "Sample preparation",
				checks: []string{"制备对数期金黄色葡萄球菌悬液（OD600 = 0.1 AU）", "分配至 96 孔板（100 µL/孔）与共聚焦玻底皿", "37 °C 静置黏附 2 h 后换液成膜 48 h"},
				paragraphs: [][]p02InlineSeg{
					{{text: "于 "}, {text: "37 °C", kind: "plain"}, {text: " 接种 "}, {text: "100 µL", kind: "editable"}, {text: " 菌液，静置成膜 "}, {text: "48 h", kind: "timer"}, {text: "。"}},
				},
				marginNote: "n = 3 独立重复\nCV 每组 4 孔为技术复孔均值，不计入独立样本量。",
				object: &p02StepObject{
					kind: "plate", title: "A · CV 96 孔板（B2–E5）",
					rows: 8, cols: 12, topology: "plate_96", wells: bfWells,
				},
			},
			{
				num: "02", title: "配液与处理", subtitle: "Treatment & dilution",
				paragraphs: [][]p02InlineSeg{
					{{text: "按实验条件核对各组浸提工作液（单组总配 "}, {text: "4.32 mL", kind: "calc"}, {text: "，含 10% 余量），避光作用 "}, {text: "8 h", kind: "timer"}, {text: "。"}},
				},
				marginNote: "+2 h 执行偏差\n下游染色与成像窗口已同步顺延。",
				marginWarn: true,
				object: &p02StepObject{
					kind: "vessels", title: "各组工作液配方",
					vesselNotes: []string{"空白凝胶浸提液 4.32 mL", "Van 20 µg/mL · 母液 21.6 µL", "Lys 50 µg/mL · 母液 43.2 µL", "Van 21.6 µL + Lys 43.2 µL"},
				},
			},
		},
		alignedTitle: "03 检测与结果",
		alignedPanels: []p02AlignedPanel{
			{
				label: "A  CV · OD590", kind: "bar_quant",
				cells: []p02AlignedCell{
					{axisID: "hama", val: 0.858, valText: "0.858"},
					{axisID: "van", val: 0.422, valText: "0.422"},
					{axisID: "lys", val: 0.577, valText: "0.577"},
					{axisID: "vl", val: 0.203, valText: "0.203"},
				},
			},
			{
				label: "B  CLSM · 成像对照（异分辨率视野）", kind: "image_series",
				cells: []p02AlignedCell{
					{axisID: "hama", subText: "18.4 µm", aspect: "square", liveN: 4, deadN: 1},
					{axisID: "van", subText: "10.2 µm", aspect: "wide", liveN: 2, deadN: 2},
					{axisID: "lys", subText: "13.1 µm", aspect: "square", liveN: 3, deadN: 2},
					{axisID: "vl", subText: "4.6 µm", aspect: "tall", liveN: 1, deadN: 4},
				},
			},
			{
				label: "C  对应孔板空间位置", kind: "plate_glyphs",
				cells: []p02AlignedCell{
					{axisID: "hama", plateR: 0, plateC0: 1, plateC1: 4},
					{axisID: "van", plateR: 1, plateC0: 1, plateC1: 4},
					{axisID: "lys", plateR: 2, plateC0: 1, plateC1: 4},
					{axisID: "vl", plateR: 3, plateC0: 1, plateC1: 4},
				},
			},
		},
		conclusion: "联合处理组（Van + Lys）在 CV 定量（0.203）与 CLSM 膜厚度（4.6 µm）均呈显著下降趋势（是否协同需另行 CI 检验）。",
	}

	// 2. CCK-8 Multi-timepoint Cell Viability (Aligned by Timepoint)
	cckIdx := map[string]int{"t24": 0, "t48": 1, "t72": 2}
	cckLbl := map[string]string{"t24": "24 h", "t48": "48 h", "t72": "72 h"}
	cckWells := map[string]plateui.WellState{
		"B2": {Group: "t24"}, "B3": {Group: "t24"}, "B4": {Group: "t24"},
		"C2": {Group: "t48"}, "C3": {Group: "t48"}, "C4": {Group: "t48"},
		"D2": {Group: "t72"}, "D3": {Group: "t72"}, "D4": {Group: "t72"},
	}
	cck8 := p02Doc{
		id: "cck8", tabLabel: "CCK-8 (时间对齐)",
		eyebrow: "EXPERIMENT 012 / L929 VIABILITY", title: "CCK-8 细胞增殖时间序列",
		subtitle:  "L929 成纤维细胞跨 24 h / 48 h / 72 h 增殖活性与形态追踪",
		alignAxis: "timepoint", alignLabel: "TIMEPOINTS",
		axisItems: []p02AxisItem{
			{id: "t24", label: "24 h", sublabel: "Day 1 贴壁"},
			{id: "t48", label: "48 h", sublabel: "Day 2 对数期"},
			{id: "t72", label: "72 h", sublabel: "Day 3 融合"},
		},
		axisIndex: cckIdx, axisLabels: cckLbl,
		designFootnote: "按时间点对齐读数与倒置相差显微视野 · 每孔接种密度 2,000 cells/well",
		steps: []p02Step{
			{
				num: "01", title: "细胞接种与分时点检测", subtitle: "Seeding & CCK-8",
				checks: []string{"每孔接种 100 µL L929 细胞悬液", "各时间点前 2 h 加入 10 µL CCK-8 试剂", "酶标仪 450 nm 测定吸光度"},
				paragraphs: [][]p02InlineSeg{
					{{text: "于 "}, {text: "37 °C", kind: "plain"}, {text: " / 5% CO₂ 培养，检测前每孔加 "}, {text: "10 µL", kind: "editable"}, {text: " CCK-8 显色 "}, {text: "2 h", kind: "timer"}, {text: "。"}},
				},
				object: &p02StepObject{
					kind: "plate", title: "时间点分板排布（24 孔示意）",
					rows: 4, cols: 6, topology: "plate_24", wells: cckWells,
				},
			},
		},
		alignedTitle: "02 跨时间点结果对齐",
		alignedPanels: []p02AlignedPanel{
			{
				label: "A  OD450 增殖活性", kind: "bar_quant",
				cells: []p02AlignedCell{
					{axisID: "t24", val: 0.412, valText: "0.412"},
					{axisID: "t48", val: 0.745, valText: "0.745"},
					{axisID: "t72", val: 0.962, valText: "0.962"},
				},
			},
			{
				label: "B  细胞汇合度视野", kind: "image_series",
				cells: []p02AlignedCell{
					{axisID: "t24", subText: "35% 汇合", aspect: "square", liveN: 1, deadN: 0},
					{axisID: "t48", subText: "68% 汇合", aspect: "square", liveN: 3, deadN: 0},
					{axisID: "t72", subText: "92% 汇合", aspect: "square", liveN: 4, deadN: 0},
				},
			},
		},
	}

	// 3. Western Blot (Aligned by Sample Lane)
	wbIdx := map[string]int{"ctrl": 0, "lps": 1, "lpsa": 2, "lpsb": 3}
	wbLbl := map[string]string{"ctrl": "Ctrl", "lps": "LPS", "lpsa": "LPS + A", "lpsb": "LPS + B"}
	wb := p02Doc{
		id: "western_blot", tabLabel: "Western Blot (样本对齐)",
		eyebrow: "EXPERIMENT 019 / SIGNALING", title: "Western Blot · p-AKT / GAPDH",
		subtitle:  "巨噬细胞炎症刺激及候选小分子抑制后的 AKT 磷酸化水平",
		alignAxis: "sample", alignLabel: "LANES",
		axisItems: []p02AxisItem{
			{id: "ctrl", label: "Lane 1 · Ctrl", sublabel: "空白对照"},
			{id: "lps", label: "Lane 2 · LPS", sublabel: "模型组"},
			{id: "lpsa", label: "Lane 3 · +A", sublabel: "10 µM"},
			{id: "lpsb", label: "Lane 4 · +B", sublabel: "20 µM"},
		},
		axisIndex: wbIdx, axisLabels: wbLbl,
		designFootnote: "按电泳泳道（Sample）纵向对齐条带图像与灰度定量 · 上样量 20 µg/lane",
		steps: []p02Step{
			{
				num: "01", title: "蛋白定量与电泳转膜", subtitle: "BCA & SDS-PAGE",
				checks: []string{"BCA 测定浓度并配平至 2.0 µg/µL", "10% SDS-PAGE 恒压 120 V 电泳 75 min", "PVDF 膜 300 mA 湿转 90 min"},
				paragraphs: [][]p02InlineSeg{
					{{text: "每泳道上样 "}, {text: "20 µg", kind: "editable"}, {text: "（约 "}, {text: "10.0 µL", kind: "calc"}, {text: "），一抗 4 °C 孵育过夜。"}},
				},
				marginNote: "曝光控制\n内参 GAPDH 与目的条带同膜显影，避免跨膜归一化误差。",
			},
		},
		alignedTitle: "02 泳道条带与灰度对齐",
		alignedPanels: []p02AlignedPanel{
			{
				label: "A  p-AKT / GAPDH 化学发光条带（宽幅横条）", kind: "image_series",
				cells: []p02AlignedCell{
					{axisID: "ctrl", subText: "60 / 37 kDa", aspect: "wide", bandW: 1},
					{axisID: "lps", subText: "60 / 37 kDa", aspect: "wide", bandW: 4},
					{axisID: "lpsa", subText: "60 / 37 kDa", aspect: "wide", bandW: 3},
					{axisID: "lpsb", subText: "60 / 37 kDa", aspect: "wide", bandW: 2},
				},
			},
			{
				label: "B  归一化灰度比值 (p-AKT / GAPDH)", kind: "bar_quant",
				cells: []p02AlignedCell{
					{axisID: "ctrl", val: 0.24, valText: "0.24"},
					{axisID: "lps", val: 0.94, valText: "0.94"},
					{axisID: "lpsa", val: 0.62, valText: "0.62"},
					{axisID: "lpsb", val: 0.36, valText: "0.36"},
				},
			},
		},
	}

	// 4. Plain Linear SOP (Fallback when no alignment axis exists)
	pbs := p02Doc{
		id: "pbs_sop", tabLabel: "线性 SOP (无强分栏)",
		eyebrow: "SOP-BUF-01 / REAGENT", title: "1× PBS 缓冲液配制（500 mL）",
		subtitle:  "无分组、无孔板的常规线性实验 SOP —— 语义编排引擎自动回退至清爽连续手稿",
		alignAxis: "",
		steps: []p02Step{
			{
				num: "01", title: "母液量取与定容", subtitle: "Dilution",
				checks: []string{"向无菌蓝盖瓶加入超纯水 450 mL", "移液加入 10× PBS 母液 50 mL 并磁力搅拌 5 min", "定容至终体积 500 mL"},
				paragraphs: [][]p02InlineSeg{
					{{text: "目标终体积 "}, {text: "500 mL", kind: "editable"}, {text: "，需量取 10× PBS 母液 "}, {text: "50.0 mL", kind: "calc"}, {text: "。"}},
				},
			},
			{
				num: "02", title: "pH 校核与湿热灭菌", subtitle: "Autoclave",
				checks: []string{"三点校准 pH 计复测至 7.35–7.45", "121 °C 湿热灭菌 20 min，贴标 4 °C 保存"},
				paragraphs: [][]p02InlineSeg{
					{{text: "于 "}, {text: "121 °C", kind: "plain"}, {text: " 湿热灭菌 "}, {text: "20 min", kind: "timer"}, {text: " 后冷却拧紧瓶盖。"}},
				},
				marginNote: "安全提示\n高压灭菌前须将蓝盖旋松半圈。",
				marginWarn: true,
			},
		},
		conclusion: "若用于原代细胞洗涤，灭菌冷却后建议经 0.22 µm 滤膜分装至 50 mL 离心管保存。",
	}

	return []p02Doc{biofilm, cck8, wb, pbs}
}

// --- Storybook Section Entry ---

func buildManuscriptP02Section() kit.StorySection {
	presets := buildP02Presets()
	presetMap := map[string]p02Doc{}
	for _, p := range presets {
		presetMap[p.id] = p
	}

	return kit.StorySection{
		ID:       "manuscript-p02",
		Group:    "文档排版",
		NavTitle: "P0.2 语义手稿",
		Title:    "11. Semantic Visual Manuscript (P0.2)",
		Subtitle: "语义编排层（Sequence / Parallel / Association / Alignment）+ 共享坐标对齐图版 + 移动端双态投影 + 4 类实验通用性验证",
		Icon:     lucide.Sparkles(),
		Render: func(tok theme.Tokens) {
			c := ui.Current()
			initPreset := os.Getenv("ASTERLAB_P02_PRESET")
			if _, ok := presetMap[initPreset]; !ok {
				initPreset = "biofilm"
			}
			initFocus := os.Getenv("ASTERLAB_P02_FOCUS")
			initMode := os.Getenv("ASTERLAB_P02_MODE")
			if initMode != "execute" {
				initMode = "read"
			}

			// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
			presetID := ui.Local(c.Root(), "mp02-preset", func() string { return initPreset })
			focusID := ui.Local(c.Root(), "mp02-focus", func() string { return initFocus })
			mobileMode := ui.Local(c.Root(), "mp02-mob-mode", func() string { return initMode })
			execStepIdx := ui.Local(c.Root(), "mp02-exec-step", func() int { return 0 })
			inspectIdx := ui.Local(c.Root(), "mp02-inspect", func() string { return "" })
			chkMap := ui.Local(c.Root(), "mp02-chk", func() map[string]bool { return map[string]bool{} })
			plateState := ui.Local(c.Root(), "mp02-plate", func() *plateui.InteractionState { return &plateui.InteractionState{} })

			doc := presetMap[*presetID]
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			vw, _ := c.Size()
			mobile := vw > 0 && vw < 680
			dark := c.Theme() != nil && c.Theme().Dark

			// Switcher bar
			renderP02ControlBar(tok, presets, presetID, focusID, mobileMode, execStepIdx, mobile)

			if mobile && *mobileMode == "execute" {
				renderP02MobileExecution(tok, dark, doc, execStepIdx, chkMap, *plateState)
				return
			}

			bands := composeP02Bands(doc)
			maxW := float32(tok.Spacing48) * 20 // 960px
			if doc.alignAxis == "" {
				maxW = float32(tok.Spacing48) * 16 // 768px comfortable linear measure
			}

			ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
				var paper ui.Element
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if mobile {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					paper = ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing16), float32(tok.Spacing12)), style.Background(tok.Surface), style.Radius(float32(tok.PanelRadius)), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing16)))
				} else {
					// TODO(mygo 1.0): .MaxWidth(maxW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					paper = ui.Column().Style(style.Width(style.Fill), style.MaxWidth(maxW), style.Padding(float32(tok.Spacing24), float32(tok.Spacing32)), style.Background(tok.Surface), style.Radius(float32(tok.PanelRadius)), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing24)))
				}
				paper.Children(func() {
					// Editorial Header
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(doc.eyebrow).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(doc.title).Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(doc.subtitle).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
					})
					// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))

					for _, b := range bands {
						switch b.kind {
						case p02BandDesignIndex:
							renderP02DesignIndex(tok, dark, mobile, *b.doc, focusID)
						case p02BandStepWithObject:
							renderP02StepBand(tok, dark, mobile, *b.doc, *b.step, true, focusID, inspectIdx, chkMap, *plateState)
						case p02BandLinearProse:
							renderP02StepBand(tok, dark, mobile, *b.doc, *b.step, false, focusID, inspectIdx, chkMap, *plateState)
						case p02BandAlignedResults:
							renderP02AlignedPanels(tok, dark, mobile, *b.doc, focusID)
						}
					}

					if strings.TrimSpace(doc.conclusion) != "" {
						renderP02BookAnnotation(tok, doc.conclusion, false)
					}
				})
			})
		},
	}
}

func renderP02ControlBar(tok theme.Tokens, presets []p02Doc, presetID, focusID, mobileMode *string, execStepIdx *int, mobile bool) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("实验预设").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
		for _, p := range presets {
			p := p
			active := *presetID == p.id
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key("mp02-p:"+p.id).
				Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).Label(p.tabLabel)
			if active {
				// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(tok.AccentSoftBg).Border(1, tok.Accent.Alpha(0.45))
			} else {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(tok.Elevated)
			}
			b.Children(func() {
				col := tok.TextMuted
				if active {
					col = tok.Accent
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(p.tabLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(col))
			})
			// TODO(mygo 1.0): this handler changes *presetID, *focusID, *execStepIdx, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				*presetID = p.id
				*focusID = ""
				*execStepIdx = 0
			})
		}
		if mobile {
			ui.Spacer()
			for _, m := range []struct{ id, lbl string }{{"read", "阅读态"}, {"execute", "执行态"}} {
				m := m
				act := *mobileMode == m.id
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				mb := ui.ButtonBase().Key("mp02-m:"+m.id).
					Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).Label(m.lbl)
				if act {
					// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					mb.Background(tok.AccentSoftBg).Border(1, tok.Accent.Alpha(0.45))
				} else {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					mb.Background(tok.Elevated)
				}
				mb.Children(func() {
					col := tok.TextMuted
					if act {
						col = tok.Accent
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(m.lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(col))
				})
				// TODO(mygo 1.0): this handler changes *mobileMode, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				mb.OnClick(func() {
					*mobileMode = m.id
				})
			}
		}
	})
}

func renderP02DesignIndex(tok theme.Tokens, dark bool, mobile bool, doc p02Doc, focusID *string) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(doc.alignLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if *focusID != "" {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				clr := ui.ButtonBase().Key("mp02-clr-top").
					Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).Label("清除聚焦")
				clr.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("清除聚焦").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent))
				})
				// TODO(mygo 1.0): this handler changes *focusID, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				clr.OnClick(func() {
					*focusID = ""
				})
			}
		})
		grid := func() {
			for _, item := range doc.axisItems {
				item := item
				col := plateui.GroupColorIndexed(item.id, doc.axisIndex, dark)
				dim := *focusID != "" && *focusID != item.id
				if dim {
					col = col.Alpha(0.28)
				}
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				btn := ui.ButtonBase().Key("mp02-idx:"+item.id).Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing4), 0)).Label(item.label)
				btn.Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .Height(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(col))
						txtCol := tok.Text
						subCol := tok.TextMuted
						if dim {
							txtCol = tok.TextMuted.Alpha(0.45)
							subCol = tok.TextMuted.Alpha(0.35)
						}
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(txtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(item.label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(txtCol))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(subCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(item.sublabel).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(subCol))
					})
				})
				btn.OnClick(func() {
					if *focusID == item.id {
						*focusID = ""
					} else {
						*focusID = item.id
					}
				})
			}
		}
		if mobile {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(grid)
		} else {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing16))).Children(grid)
		}
		if doc.designFootnote != "" {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(doc.designFootnote).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
	})
}

// renderP02InlineParagraph renders refined inline numbers (no pill soup: static text is plain tnum,
// editable params have subtle underline, calc values use Accent bold).
func renderP02InlineParagraph(tok theme.Tokens, segs []p02InlineSeg) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		for _, s := range segs {
			switch s.kind {
			case "", "plain":
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(s.text).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.FontFeatures("tnum"))
			case "editable":
				ui.Column().Style(style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(s.text).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
					// TODO(mygo 1.0): .Background(tok.Accent.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Accent.Alpha(0.55)))
				})
			case "calc":
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(s.text).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
			case "timer":
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("⏱ "+s.text).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
			}
		}
	})
}

// renderP02BookAnnotation renders a card-free book-margin annotation with a thin left vertical hairline.
func renderP02BookAnnotation(tok theme.Tokens, note string, isWarn bool) {
	barCol := tok.BorderStrong
	txtCol := tok.TextMuted
	if isWarn {
		barCol = tok.Warning
		txtCol = tok.Warning
	}
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Width(float32(tok.Spacing4) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(barCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(float32(tok.Spacing4)/2), style.Background(barCol))
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(txtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(note).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(txtCol), style.Grow(1), style.MinWidth(0))
	})
}

func renderP02StepHeader(tok theme.Tokens, st p02Step) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(st.num).Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted.Alpha(0.45)), style.FontFeatures("tnum"), style.NoShrink(true))
		ui.Column().Style(style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(st.title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			if st.subtitle != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(st.subtitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			}
		})
	})
}

func renderP02StepBand(tok theme.Tokens, dark bool, mobile bool, doc p02Doc, st p02Step, withObject bool, focusID *string, inspectIdx *string, chkMap *map[string]bool, plateState *plateui.InteractionState) {
	// Strictly <= 2 content regions: left narrative + right object (or right book annotation if no object).
	renderLeft := func() {
		renderP02StepHeader(tok, st)
		for ci, ch := range st.checks {
			key := doc.id + ":" + st.num + ":" + fmt.Sprintf("%d", ci)
			checked := (*chkMap)[key]
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			btn := ui.ButtonBase().Key("mp02-chk:"+key).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0)).Label(ch)
			btn.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					mark := "○"
					col := tok.TextMuted
					if checked {
						mark = "●"
						col = tok.Accent
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(mark).Style(style.FontSize(float32(tok.TextData)), style.TextColor(col), style.NoShrink(true))
					txtCol := tok.Text
					if checked {
						txtCol = tok.TextMuted
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(txtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(ch).Style(style.FontSize(float32(tok.TextData)), style.TextColor(txtCol), style.Grow(1), style.MinWidth(0))
				})
			})
			// TODO(mygo 1.0): this handler changes (*chkMap)[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			btn.OnClick(func() {
				(*chkMap)[key] = !checked
			})
		}
		for _, p := range st.paragraphs {
			renderP02InlineParagraph(tok, p)
		}
		if st.marginNote != "" && (withObject || mobile) {
			renderP02BookAnnotation(tok, st.marginNote, st.marginWarn)
		}
	}

	if withObject && st.object != nil {
		if mobile {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
				renderLeft()
				renderP02StepObject(tok, dark, mobile, doc, *st.object, focusID, inspectIdx, plateState)
			})
			return
		}
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing24))).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(renderLeft)
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(func() {
				renderP02StepObject(tok, dark, mobile, doc, *st.object, focusID, inspectIdx, plateState)
			})
		})
		return
	}

	// No step object: Linear prose (+ optional book annotation in right column on desktop, <= 2 columns total)
	if st.marginNote != "" && !mobile {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing24))).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(renderLeft)
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48)*4 + float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(tok.Spacing48)*4+float32(tok.Spacing24)), style.NoShrink(true)).Children(func() {
				renderP02BookAnnotation(tok, st.marginNote, st.marginWarn)
			})
		})
		return
	}
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(renderLeft)
}

func renderP02StepObject(tok theme.Tokens, dark bool, mobile bool, doc p02Doc, obj p02StepObject, focusID *string, inspectIdx *string, plateState *plateui.InteractionState) {
	switch obj.kind {
	case "plate":
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(obj.title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			props := plateui.Props{
				Wells: obj.wells, Rows: obj.rows, Cols: obj.cols, Topology: obj.topology,
				Interactive: !mobile, ColorBy: "group",
				GroupIndex: doc.axisIndex, GroupLabels: doc.axisLabels,
				HideFooter: true, HideLegend: true,
				State: plateState,
			}
			if mobile {
				props.Zoom = 0.60
			}
			plateui.View(props)
		})
	case "vessels":
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(obj.title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing12))).Children(func() {
				for i, item := range doc.axisItems {
					item := item
					col := plateui.GroupColorIndexed(item.id, doc.axisIndex, dark)
					dim := *focusID != "" && *focusID != item.id
					if dim {
						col = col.Alpha(0.28)
					}
					note := ""
					if i < len(obj.vesselNotes) {
						note = obj.vesselNotes[i]
					}
					isOpen := *inspectIdx == item.id
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						// Minimalist vessel silhouette (cap + translucent tinted liquid level)
						// TODO(mygo 1.0): .Width(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.BorderStrong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(float32(tok.Spacing24)), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.BorderStrong))
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing48)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border), style.Padding(float32(tok.Spacing12), float32(tok.Spacing4), float32(tok.Spacing4), float32(tok.Spacing4))).
							Children(func() {
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(col.Alpha(0.24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.Radius(float32(tok.ControlRadius)), style.Background(col.Alpha(0.24)))
							})
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(item.label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ib := ui.ButtonBase().Key("mp02-v:" + item.id).Style(style.Padding(0, float32(tok.Spacing4))).Label("查看配方")
						ib.Children(func() {
							lbl := "查看配方"
							if isOpen {
								lbl = "收起配方"
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent))
						})
						// TODO(mygo 1.0): this handler changes *inspectIdx, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						ib.OnClick(func() {
							if isOpen {
								*inspectIdx = ""
							} else {
								*inspectIdx = item.id
							}
						})
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if isOpen && note != "" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(note).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						}
					})
				}
			})
		})
	}
}

// renderP02AlignedPanels renders the shared-coordinate Aligned Scientific Panels
// (Group / Timepoint / Sample / Concentration).
func renderP02AlignedPanels(tok theme.Tokens, dark bool, mobile bool, doc p02Doc, focusID *string) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing16))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(doc.alignedTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if *focusID != "" {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				clr := ui.ButtonBase().Key("mp02-clr-res").Style(style.Padding(0, float32(tok.Spacing8))).Label("清除聚焦")
				clr.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("清除聚焦").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent))
				})
				// TODO(mygo 1.0): this handler changes *focusID, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				clr.OnClick(func() {
					*focusID = ""
				})
			}
		})

		// Shared column header strip (click any item to focus across all panels)
		if !mobile {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
				for _, item := range doc.axisItems {
					item := item
					col := plateui.GroupColorIndexed(item.id, doc.axisIndex, dark)
					dim := *focusID != "" && *focusID != item.id
					if dim {
						col = col.Alpha(0.25)
					}
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					btn := ui.ButtonBase().Key("mp02-ax:"+item.id).Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing4), 0)).Label(item.label)
					btn.Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							// TODO(mygo 1.0): .Height(float32(tok.Spacing4) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing4)/2), style.Background(col))
							txtCol := tok.Text
							if dim {
								txtCol = tok.TextMuted.Alpha(0.45)
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(txtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(item.label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(txtCol))
						})
					})
					btn.OnClick(func() {
						if *focusID == item.id {
							*focusID = ""
						} else {
							*focusID = item.id
						}
					})
				}
			})
		}

		for _, panel := range doc.alignedPanels {
			panel := panel
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(panel.label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				renderAlignedRow := func() {
					for _, cell := range panel.cells {
						cell := cell
						col := plateui.GroupColorIndexed(cell.axisID, doc.axisIndex, dark)
						dim := *focusID != "" && *focusID != cell.axisID
						if dim {
							col = col.Alpha(0.22)
						}
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							switch panel.kind {
							case "bar_quant":
								barH := float32(tok.Spacing48)*2*float32(cell.val) + float32(tok.Spacing8)
								if barH > float32(tok.Spacing48)*2 {
									barH = float32(tok.Spacing48) * 2
								}
								// TODO(mygo 1.0): .Height(float32(tok.Spacing48)*2 + float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing48)*2+float32(tok.Spacing24)), style.Justify(style.End), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									txtCol := tok.Text
									if dim {
										txtCol = tok.TextMuted.Alpha(0.45)
									}
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(txtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(cell.valText).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(txtCol), style.FontFeatures("tnum"))
									// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Height(barH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(style.Width(float32(tok.Spacing48)), style.Height(barH), style.Radius(float32(tok.ControlRadius)), style.Background(col))
								})
							case "image_series":
								// Supports mixed aspect ratios cleanly within aligned columns
								h := float32(tok.Spacing48) + float32(tok.Spacing24)
								if cell.aspect == "wide" {
									h = float32(tok.Spacing48)
								} else if cell.aspect == "tall" {
									h = float32(tok.Spacing48)*2 - float32(tok.Spacing12)
								}
								// TODO(mygo 1.0): .Height(float32(tok.Spacing48) * 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing48)*2), style.Justify(style.Center)).Children(func() {
									// TODO(mygo 1.0): .Height(h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									frame := ui.Column().Style(style.Width(style.Fill), style.Height(h), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Justify(style.End), style.Gap(float32(tok.Spacing4)))
									frame.Children(func() {
										if cell.bandW > 0 {
											// Gel band visual representation
											bandColor := tok.Text
											if dim {
												bandColor = tok.TextMuted.Alpha(0.25)
											}
											// TODO(mygo 1.0): .Width(float32(tok.Spacing16) * float32(cell.bandW)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Height(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(bandColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Box().Style(style.Width(float32(tok.Spacing16)*float32(cell.bandW)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(bandColor))
											// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Height(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(tok.TextMuted.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Box().Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.TextMuted.Alpha(0.55)))
										} else {
											// Microscopy live/dead visual bars
											// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.End), style.Gap(float32(tok.Spacing4))).Children(func() {
												for i := 0; i < 4; i++ {
													bCol := tok.BorderSubtle
													if i < cell.liveN {
														bCol = tok.Success.Alpha(0.75)
													}
													if dim {
														bCol = bCol.Alpha(0.25)
													}
													// TODO(mygo 1.0): .Height(float32(tok.Spacing8) + float32(i)*float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .Background(bCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Box().Style(style.Grow(1), style.Height(float32(tok.Spacing8)+float32(i)*float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(bCol))
												}
												for i := 0; i < 4; i++ {
													bCol := tok.BorderSubtle
													if i < cell.deadN {
														bCol = tok.Danger.Alpha(0.75)
													}
													if dim {
														bCol = bCol.Alpha(0.25)
													}
													// TODO(mygo 1.0): .Height(float32(tok.Spacing8) + float32(i)*float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .Background(bCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Box().Style(style.Grow(1), style.Height(float32(tok.Spacing8)+float32(i)*float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(bCol))
												}
											})
										}
									})
								})
								if cell.subText != "" {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(cell.subText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
								}
							case "plate_glyphs":
								renderMiniPlateGlyph(tok, col, cell.plateR, [2]int{cell.plateC0, cell.plateC1})
							}
							if mobile {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(doc.axisLabels[cell.axisID]).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							}
						})
					}
				}
				if mobile && len(panel.cells) > 3 {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							// Render compact 2-per-row on mobile when 4 items
							for i := 0; i < 2; i++ {
								cell := panel.cells[i]
								col := plateui.GroupColorIndexed(cell.axisID, doc.axisIndex, dark)
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(doc.axisLabels[cell.axisID]).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(col))
									if cell.valText != "" {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(cell.valText).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
									} else if cell.subText != "" {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(cell.subText).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
									} else {
										renderMiniPlateGlyph(tok, col, cell.plateR, [2]int{cell.plateC0, cell.plateC1})
									}
								})
							}
						})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
							for i := 2; i < len(panel.cells); i++ {
								cell := panel.cells[i]
								col := plateui.GroupColorIndexed(cell.axisID, doc.axisIndex, dark)
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(doc.axisLabels[cell.axisID]).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(col))
									if cell.valText != "" {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(cell.valText).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
									} else if cell.subText != "" {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(cell.subText).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
									} else {
										renderMiniPlateGlyph(tok, col, cell.plateR, [2]int{cell.plateC0, cell.plateC1})
									}
								})
							}
						})
					})
				} else {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing12))).Children(renderAlignedRow)
				}
			})
		}
	})
}

// renderP02MobileExecution renders the focused mobile Execution projection for the active step
// (same AsterML source, zero separate module schema).
func renderP02MobileExecution(tok theme.Tokens, dark bool, doc p02Doc, stepIdx *int, chkMap *map[string]bool, plateState *plateui.InteractionState) {
	if len(doc.steps) == 0 {
		return
	}
	idx := *stepIdx
	if idx < 0 || idx >= len(doc.steps) {
		idx = 0
	}
	st := doc.steps[idx]

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing16)), style.Background(tok.Surface), style.Radius(float32(tok.PanelRadius)), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing16))).Children(func() {
		// Step eyebrow + title + progress segments
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%s / %s", strings.ToUpper(doc.id), st.num).
				Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(st.title).Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				for i := range doc.steps {
					barCol := tok.BorderSubtle
					if i <= idx {
						barCol = tok.Accent
					}
					// TODO(mygo 1.0): .Height(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(barCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Grow(1), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(barCol))
				}
			})
		})

		// In-situ scientific object preview scaled cleanly for 402px
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.object != nil && st.object.kind == "plate" {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
				plateui.View(plateui.Props{
					Wells: st.object.wells, Rows: st.object.rows, Cols: st.object.cols, Topology: st.object.topology,
					Interactive: false, Zoom: 0.60, ColorBy: "group",
					GroupIndex: doc.axisIndex, GroupLabels: doc.axisLabels,
					HideFooter: true, HideLegend: true,
					State: plateState,
				})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("查看完整孔板 ↗").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
		}

		// Touch-friendly checklist
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for ci, ch := range st.checks {
				key := doc.id + ":" + st.num + ":" + fmt.Sprintf("%d", ci)
				checked := (*chkMap)[key]
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				btn := ui.ButtonBase().Key("mp02-echk:"+key).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0)).Label(ch)
				btn.Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						mark := "○"
						col := tok.TextMuted
						if checked {
							mark = "●"
							col = tok.Accent
						}
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(mark).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(col), style.NoShrink(true))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(ch).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
					})
				})
				// TODO(mygo 1.0): this handler changes (*chkMap)[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				btn.OnClick(func() {
					(*chkMap)[key] = !checked
				})
			}
		})

		for _, p := range st.paragraphs {
			renderP02InlineParagraph(tok, p)
		}

		if st.marginNote != "" {
			renderP02BookAnnotation(tok, st.marginNote, st.marginWarn)
		}

		// Full-width Next Step CTA
		nextLabel := "下一步骤"
		if idx == len(doc.steps)-1 {
			nextLabel = "返回第 1 步"
		}
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		cta := ui.ButtonBase().Key("mp02-next").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Accent)).Label(nextLabel)
		cta.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.AccentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(nextLabel).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.AccentText))
			})
		})
		// TODO(mygo 1.0): this handler changes *stepIdx, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		cta.OnClick(func() {
			*stepIdx = (idx + 1) % len(doc.steps)
		})
	})
}
