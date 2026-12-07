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

type manuscriptInlineSeg struct {
	text string
	kind string // "" | "param" | "calc" | "timer" | "plate"
}

type manuscriptGroupSpec struct {
	id        string
	name      string
	role      string
	condition string
	n         int
	plateRow  int // 0..3 row index highlighted in mini spatial glyph
	plateCols [2]int
	readings  []float64
	mean      float64
	clsmLive  int // 1..4 visual density bars for CLSM series illustration
	clsmDead  int // 0..4 visual dead-cell accent bars
	clsmNote  string
}

type manuscriptStepSpec struct {
	num        string
	title      string
	anchor     string
	paragraphs [][]manuscriptInlineSeg
	marginNote string
	marginWarn bool
}

type manuscriptBiofilmDoc struct {
	eyebrow     string
	title       string
	subtitle    string
	groups      []manuscriptGroupSpec
	groupIdx    map[string]int
	groupLbl    map[string]string
	cvWells     map[string]plateui.WellState
	clsmWells   map[string]plateui.WellState
	steps       []manuscriptStepSpec
	dilutionRow [][3]string // reagent | per-well | total (with 10% overage)
	freeNote    string
}

func buildManuscriptBiofilmDoc() manuscriptBiofilmDoc {
	groups := []manuscriptGroupSpec{
		{
			id: "hama", name: "HAMA", role: "载体对照", condition: "空白水凝胶浸提液", n: 3,
			plateRow: 0, plateCols: [2]int{1, 4},
			readings: []float64{0.84, 0.89, 0.85, 0.85}, mean: 0.858,
			clsmLive: 4, clsmDead: 1, clsmNote: "致密活菌膜 · 18.4 µm",
		},
		{
			id: "van", name: "Van", role: "单药组", condition: "20 µg/mL 万古霉素", n: 3,
			plateRow: 1, plateCols: [2]int{1, 4},
			readings: []float64{0.39, 0.44, 0.41, 0.45}, mean: 0.422,
			clsmLive: 2, clsmDead: 2, clsmNote: "局部解离 · 10.2 µm",
		},
		{
			id: "lys", name: "Lys", role: "单药组", condition: "50 µg/mL 溶葡球菌酶", n: 3,
			plateRow: 2, plateCols: [2]int{1, 4},
			readings: []float64{0.55, 0.60, 0.56, 0.60}, mean: 0.577,
			clsmLive: 3, clsmDead: 2, clsmNote: "表层裂解 · 13.1 µm",
		},
		{
			id: "vl", name: "Van + Lys", role: "协同组", condition: "20 + 50 µg/mL 联用", n: 3,
			plateRow: 3, plateCols: [2]int{1, 4},
			readings: []float64{0.18, 0.21, 0.20, 0.22}, mean: 0.203,
			clsmLive: 1, clsmDead: 4, clsmNote: "显著清除 · 4.6 µm",
		},
	}

	gIdx := map[string]int{}
	gLbl := map[string]string{}
	for i, g := range groups {
		gIdx[g.id] = i
		gLbl[g.id] = g.name
	}

	cvWells := map[string]plateui.WellState{}
	rowLetters := []string{"B", "C", "D", "E"}
	for gi, g := range groups {
		r := rowLetters[gi]
		for col := 2; col <= 5; col++ {
			well := fmt.Sprintf("%s%d", r, col)
			cvWells[well] = plateui.WellState{Group: g.id, SampleID: fmt.Sprintf("%s-%d", g.name, col-1)}
		}
	}

	clsmWells := map[string]plateui.WellState{
		"A1": {Group: "hama", SampleID: "CLSM-H1"},
		"A2": {Group: "van", SampleID: "CLSM-V1"},
		"A3": {Group: "lys", SampleID: "CLSM-L1"},
		"B1": {Group: "vl", SampleID: "CLSM-VL1"},
		"B2": {Group: "vl", SampleID: "CLSM-VL2"},
	}

	return manuscriptBiofilmDoc{
		eyebrow:   "EXPERIMENT / 007 · BIOFILM DUAL-ASSAY",
		title:     "Biofilm assay",
		subtitle:  "比较 HAMA 载体、万古霉素（Van）、溶葡球菌酶（Lys）及联用方案对金黄色葡萄球菌成熟生物膜的清除效果（CV 定量 + CLSM 共聚焦双支路）。",
		groups:    groups,
		groupIdx:  gIdx,
		groupLbl:  gLbl,
		cvWells:   cvWells,
		clsmWells: clsmWells,
		steps: []manuscriptStepSpec{
			{
				num: "01", title: "菌液接种与 48 h 成膜", anchor: "T₀",
				paragraphs: [][]manuscriptInlineSeg{
					{
						{text: "将对数期金黄色葡萄球菌用含 1% 葡萄糖的 TSB 培养基稀释至 "},
						{text: "OD600 = 0.1 AU", kind: "param"},
						{text: "。96 孔板每孔接种 "},
						{text: "100 µL", kind: "param"},
						{text: "（B2–E5），共聚焦玻底皿每皿沿侧壁缓慢加入 "},
						{text: "1.5 mL", kind: "param"},
						{text: "。"},
					},
					{
						{text: "置于 "},
						{text: "37 °C", kind: "param"},
						{text: " 静置黏附 "},
						{text: "2 h", kind: "timer"},
						{text: " 后吸弃浮游菌，补加新鲜预温培养基继续培养 "},
						{text: "48 h", kind: "timer"},
						{text: "（24 h 沿壁换液一次）至形成均匀半透明生物膜。"},
					},
				},
				marginNote: "质控红线：每组 n = 3 为独立生物重复，同孔连续测定仅作技术均值，不计入独立样本量。",
			},
			{
				num: "02", title: "浸提液配制与加药处理", anchor: "T₀ + 48h",
				paragraphs: [][]manuscriptInlineSeg{
					{
						{text: "4 组 HAMA 凝胶先以无菌 PBS 漂洗 24 h，按 1 g : 10 mL 制备浸提液。单组配液总需求 "},
						{text: "4.32 mL", kind: "calc"},
						{text: "（含 10% 余量），其中 Van 母液取 "},
						{text: "21.6 µL", kind: "calc"},
						{text: "、Lys 母液取 "},
						{text: "43.2 µL", kind: "calc"},
						{text: "。"},
					},
					{
						{text: "96 孔板每孔加入 "},
						{text: "100 µL", kind: "param"},
						{text: " 处理液，玻底皿每皿加入 "},
						{text: "1.0 mL", kind: "param"},
						{text: "，避光静置作用 "},
						{text: "8 h", kind: "timer"},
						{text: " 后分别进入结晶紫染色与 SYTO 9/PI 活死双染。"},
					},
				},
				marginNote: "⚠ 执行偏差：浸提步骤实测延后 +2 h，下游染色与成像窗口已同步顺延至 11:00。",
				marginWarn: true,
			},
		},
		dilutionRow: [][3]string{
			{"TSB 稀释基础液", "980 µL", "4.24 mL"},
			{"Van 母液 (4 mg/mL)", "5.0 µL", "21.6 µL"},
			{"Lys 母液 (5 mg/mL)", "10.0 µL", "43.2 µL"},
		},
		freeNote: "结论摘要：Van + Lys 联合组在 CV 定量（OD590 = 0.203）与 CLSM 膜厚度（4.6 µm）两个支路均呈一致协同清除趋势。",
	}
}

// buildManuscriptP0Section creates Section 10: P0 4-way layout comparison
// (Card vs Cornell vs Linear vs Scientific Manuscript) on a realistic Biofilm experiment.
func buildManuscriptP0Section() kit.StorySection {
	doc := buildManuscriptBiofilmDoc()

	return kit.StorySection{
		ID:       "manuscript-p0",
		Group:    "文档排版",
		NavTitle: "科学手稿 P0 对照",
		Title:    "10. Scientific Manuscript P0 · 四版布局公平对照",
		Subtitle: "同一份完整 Biofilm 双支路实验（Card / Cornell / Linear / Manuscript），纯验证去卡片化排版、五种排版原语与微图形表达",
		Icon:     lucide.BookOpen(),
		Render: func(tok theme.Tokens) {
			c := ui.Current()
			initVar := os.Getenv("ASTERLAB_MANUSCRIPT_VARIANT")
			switch initVar {
			case "card", "cornell", "linear", "manuscript":
			default:
				initVar = "manuscript"
			}
			// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
			variant := ui.Local(c.Root(), "mp0-variant", func() string { return initVar })
			cvState := ui.Local(c.Root(), "mp0-cv-plate", func() *plateui.InteractionState { return &plateui.InteractionState{} })
			clsmState := ui.Local(c.Root(), "mp0-clsm-plate", func() *plateui.InteractionState { return &plateui.InteractionState{} })

			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			vw, _ := c.Size()
			mobile := vw > 0 && vw < 680
			dark := c.Theme() != nil && c.Theme().Dark

			renderSwitcherBar(tok, variant)

			switch *variant {
			case "card":
				renderP0CardLayout(tok, dark, mobile, doc, *cvState, *clsmState)
			case "cornell":
				renderP0CornellLayout(tok, dark, mobile, doc, *cvState, *clsmState)
			case "linear":
				renderP0LinearLayout(tok, dark, mobile, doc, *cvState, *clsmState)
			default:
				renderP0ManuscriptLayout(tok, dark, mobile, doc, *cvState, *clsmState)
			}
		},
	}
}

func renderSwitcherBar(tok theme.Tokens, variant *string) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
	bar.Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("布局对照").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
		for _, opt := range []struct{ id, lbl string }{
			{"card", "Card · 多卡片"},
			{"cornell", "Cornell · 固定双栏"},
			{"linear", "Linear · 纯线性"},
			{"manuscript", "Manuscript · 科学手稿"},
		} {
			opt := opt
			active := *variant == opt.id
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := ui.ButtonBase().Key("mp0-var:"+opt.id).
				Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius))).Label(opt.lbl)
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
				ui.Text(opt.lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(col))
			})
			// TODO(mygo 1.0): this handler changes *variant, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				*variant = opt.id
			})
		}
	})
}

// --- Shared Atomic Renderers (strictly token-based, zero hardcoded literals) ---

func renderInlineParagraph(tok theme.Tokens, segs []manuscriptInlineSeg) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		for _, s := range segs {
			switch s.kind {
			case "":
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(s.text).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text))
			case "param":
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(s.text).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
				})
			case "calc":
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.35))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(s.text).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
				})
			case "timer":
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("⏱ "+s.text).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.FontFeatures("tnum"))
				})
			}
		}
	})
}

func renderGroupLegendInline(tok theme.Tokens, dark bool, doc manuscriptBiofilmDoc) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
		for _, g := range doc.groups {
			col := plateui.GroupColorIndexed(g.id, doc.groupIdx, dark)
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
					Style(style.Radius(float32(tok.PillRadius)), style.Background(col))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(g.name).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			})
		}
	})
}

func renderDilutionCompactTable(tok theme.Tokens, doc manuscriptBiofilmDoc, withHeader bool) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		if withHeader {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("配液体系 · V_tot = (N·V + n·v)·(1 + r)").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
		}
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("组分").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) + float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("单份").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Width(float32(tok.Spacing48)+float32(tok.Spacing12)))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) + float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("总配").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Width(float32(tok.Spacing48)+float32(tok.Spacing16)))
		})
		// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))
		for _, r := range doc.dilutionRow {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r[0]).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) + float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r[1]).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Width(float32(tok.Spacing48)+float32(tok.Spacing12)))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) + float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r[2]).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.Width(float32(tok.Spacing48)+float32(tok.Spacing16)))
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
		}
	})
}

// renderMiniPlateGlyph draws a compact 4x6 miniature spatial matrix highlighting the group's row/cols
// without verbose coordinate prose.
func renderMiniPlateGlyph(tok theme.Tokens, groupCol style.Color, activeRow int, cols [2]int) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Gap(float32(tok.Spacing4)/2), style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Background(tok.Surface)).Children(func() {
		for r := 0; r < 4; r++ {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Gap(float32(tok.Spacing4) / 2)).Children(func() {
				for col := 0; col < 6; col++ {
					dotCol := tok.BorderSubtle
					if r == activeRow && col >= cols[0] && col <= cols[1] {
						dotCol = groupCol
					}
					// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(float32(tok.Spacing4), float32(tok.Spacing4)).
						Style(style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
				}
			})
		}
	})
}

// renderStripDotPlot draws an inline horizontal 0..1 replicate distribution track.
func renderStripDotPlot(tok theme.Tokens, col style.Color, vals []float64) {
	trackW := float32(tok.Spacing48)*2 + float32(tok.Spacing16)
	// TODO(mygo 1.0): .Width(trackW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(trackW), style.Gap(float32(tok.Spacing4)/2)).Children(func() {
		for _, v := range vals {
			ratio := float32(v)
			if ratio < 0.05 {
				ratio = 0.05
			}
			if ratio > 0.95 {
				ratio = 0.95
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .Grow(ratio) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Grow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Height(1), style.Grow(ratio), style.Background(tok.BorderSubtle))
				// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(float32(tok.Spacing4)+float32(tok.Spacing4)/2, float32(tok.Spacing4)+float32(tok.Spacing4)/2).
					Style(style.Radius(float32(tok.PillRadius)), style.Background(col))
				// TODO(mygo 1.0): .Grow(1.0 - ratio) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Grow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Height(1), style.Grow(1.0-ratio), style.Background(tok.BorderSubtle))
			})
		}
	})
}

func renderReadingsHairlineTable(tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("Table 1").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.NoShrink(true))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("分组、空间位置与 CV OD590 读数分布").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
		})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0), style.Gap(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("分组").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
			if !mobile {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) + float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("空间位置").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Width(float32(tok.Spacing48)+float32(tok.Spacing24)))
			}
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48)*2 + float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("读数分布").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Width(float32(tok.Spacing48)*2+float32(tok.Spacing16)))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("均值").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Width(float32(tok.Spacing48)))
		})
		// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))
		for _, g := range doc.groups {
			col := plateui.GroupColorIndexed(g.id, doc.groupIdx, dark)
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing12)), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
						Style(style.Radius(float32(tok.PillRadius)), style.Background(col))
					ui.Column().Style(style.MinWidth(0)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(g.name).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(g.condition).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					})
				})
				if !mobile {
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48) + float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(float32(tok.Spacing48)+float32(tok.Spacing24)), style.Align(style.Center)).Children(func() {
						renderMiniPlateGlyph(tok, col, g.plateRow, g.plateCols)
					})
				}
				renderStripDotPlot(tok, col, g.readings)
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%.3f", g.mean).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.Width(float32(tok.Spacing48)))
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
		}
	})
}

func renderPlatesFigure(tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc, cvState, clsmState *plateui.InteractionState, framed bool) {
	renderContent := func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("Fig. 1").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.NoShrink(true))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("孔板空间分布（CV 96 孔板 & CLSM 玻底皿）").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			})
			ui.Spacer()
			renderGroupLegendInline(tok, dark, doc)
		})
		// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

		renderPair := func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			col96 := ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)))
			if !mobile {
				// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
				col96.Grow(1).MinWidth(0)
			}
			col96.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("A · CV 定量（96 孔板）").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					ui.Spacer()
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("16 孔已分配").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
				})
				cvProps := plateui.Props{
					Wells: doc.cvWells, Rows: 8, Cols: 12, Topology: "plate_96",
					Interactive: !mobile, ColorBy: "group",
					GroupIndex: doc.groupIdx, GroupLabels: doc.groupLbl,
					HideFooter: true, HideLegend: true,
					State: cvState,
				}
				if mobile {
					cvProps.Zoom = 0.60
				}
				plateui.View(cvProps)
			})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			col6 := ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)))
			if !mobile {
				// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
				col6.Grow(1).MinWidth(0)
			}
			col6.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("B · CLSM 共聚焦（6 孔玻底皿）").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					ui.Spacer()
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("5 皿已分配").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
				})
				clsmProps := plateui.Props{
					Wells: doc.clsmWells, Rows: 2, Cols: 3, Topology: "plate_6",
					Interactive: !mobile, ColorBy: "group",
					GroupIndex: doc.groupIdx, GroupLabels: doc.groupLbl,
					HideFooter: true, HideLegend: true,
					State: clsmState,
				}
				if mobile {
					clsmProps.Zoom = 0.72
				}
				plateui.View(clsmProps)
			})
		}

		if mobile {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(renderPair)
		} else {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing16))).Children(renderPair)
		}
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("注：CV 96 孔板与 CLSM 玻底皿仅共享处理条件（SharedCondition），彼此为独立物理容器，异常孔剔除不跨容器自动传播。").
			Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
	}

	if framed {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		card := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8)))
		card.Children(renderContent)
		return
	}
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(renderContent)
}

func renderCLSMSeriesFigure(tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("Fig. 2").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.NoShrink(true))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("CLSM 活/死双染显微对比图列（SYTO 9 / PI · 24 h）").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
		})

		renderPanel := func(g manuscriptGroupSpec) {
			col := plateui.GroupColorIndexed(g.id, doc.groupIdx, dark)
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
				// Clean proportional microscopy viewport frame (token-only, zero nested card clutter)
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8))).Children(func() {
					// Visual density bars simulating live (green/success) vs dead (danger/accent) biofilm Z-stack
					// TODO(mygo 1.0): .Height(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing48)), style.Align(style.End), style.Gap(float32(tok.Spacing4))).Children(func() {
						for i := 0; i < 4; i++ {
							barCol := tok.BorderSubtle
							if i < g.clsmLive {
								barCol = tok.Success.Alpha(0.75)
							}
							h := float32(tok.Spacing12) + float32(i)*float32(tok.Spacing8)
							// TODO(mygo 1.0): .Height(h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(barCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Grow(1), style.Height(h), style.Radius(float32(tok.ControlRadius)), style.Background(barCol))
						}
						for i := 0; i < 4; i++ {
							barCol := tok.BorderSubtle
							if i < g.clsmDead {
								barCol = tok.Danger.Alpha(0.75)
							}
							h := float32(tok.Spacing12) + float32(i)*float32(tok.Spacing8)
							// TODO(mygo 1.0): .Height(h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(barCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Grow(1), style.Height(h), style.Radius(float32(tok.ControlRadius)), style.Background(barCol))
						}
					})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("SYTO9 / PI").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ui.Spacer()
						ui.Column().Style(style.Align(style.End)).Children(func() {
							// TODO(mygo 1.0): .Width(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Height(float32(tok.Spacing4) / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(float32(tok.Spacing24)), style.Height(float32(tok.Spacing4)/2), style.Background(tok.Text))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("50 µm").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
						})
					})
				})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
						Style(style.Radius(float32(tok.PillRadius)), style.Background(col))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(g.name).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(g.clsmNote).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
		}

		if mobile {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					renderPanel(doc.groups[0])
					renderPanel(doc.groups[1])
				})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					renderPanel(doc.groups[2])
					renderPanel(doc.groups[3])
				})
			})
		} else {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing12))).Children(func() {
				for _, g := range doc.groups {
					renderPanel(g)
				}
			})
		}
	})
}

// --- Variant 1: Card Dashboard (traditional boxed modules) ---

func renderP0CardLayout(tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc, cvState, clsmState *plateui.InteractionState) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing16)), style.Background(tok.Elevated), style.Radius(float32(tok.PanelRadius)), style.Gap(float32(tok.Spacing12))).Children(func() {
		// Header card
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		hdrCard := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing16)), style.Gap(float32(tok.Spacing4)))
		kit.ApplyElevation(hdrCard, tok, kit.ElevationCard)
		hdrCard.Children(func() {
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

		// 2-col card grid for Steps & Tools
		makeCard := func(title string, body func()) {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			card := ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing8)))
			kit.ApplyElevation(card, tok, kit.ElevationCard)
			card.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
				body()
			})
		}

		pair := func(left func(), right func()) {
			if mobile {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
					left()
					right()
				})
				return
			}
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing12))).Children(func() {
				left()
				right()
			})
		}

		pair(
			func() {
				makeCard("操作说明 · Step 01", func() {
					for _, p := range doc.steps[0].paragraphs {
						renderInlineParagraph(tok, p)
					}
				})
			},
			func() {
				makeCard("实验分组表", func() {
					for _, g := range doc.groups {
						col := plateui.GroupColorIndexed(g.id, doc.groupIdx, dark)
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).Style(style.Radius(float32(tok.PillRadius)), style.Background(col))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(g.name).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
							ui.Spacer()
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("%s · n=%d", g.condition, g.n).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						})
					}
				})
			},
		)

		pair(
			func() {
				makeCard("操作说明 · Step 02", func() {
					for _, p := range doc.steps[1].paragraphs {
						renderInlineParagraph(tok, p)
					}
				})
			},
			func() {
				makeCard("配液计算器", func() {
					renderDilutionCompactTable(tok, doc, true)
				})
			},
		)

		makeCard("孔板分配", func() {
			renderPlatesFigure(tok, dark, mobile, doc, cvState, clsmState, false)
		})

		pair(
			func() {
				makeCard("读数结果", func() {
					renderReadingsHairlineTable(tok, dark, mobile, doc)
				})
			},
			func() {
				makeCard("显微图像", func() {
					renderCLSMSeriesFigure(tok, dark, mobile, doc)
				})
			},
		)
	})
}

// --- Variant 2: Cornell (fixed 2-column cue + body for every band) ---

func renderP0CornellLayout(tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc, cvState, clsmState *plateui.InteractionState) {
	maxW := float32(tok.Spacing48) * 20 // 960px
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
		// TODO(mygo 1.0): .MaxWidth(maxW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		page := ui.Column().Style(style.Width(style.Fill), style.MaxWidth(maxW), style.Padding(float32(tok.Spacing24), float32(tok.Spacing32)), style.Gap(float32(tok.Spacing16)))
		kit.ApplyElevation(page, tok, kit.ElevationCard)
		page.Children(func() {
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
			band := func(cueLabel, cueMeta string, body func()) {
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
				if mobile {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(cueLabel+" · "+cueMeta).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						body()
					})
					return
				}
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing24))).Children(func() {
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48)*3 + float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(float32(tok.Spacing48)*3+float32(tok.Spacing24)), style.NoShrink(true), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(cueLabel).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(cueMeta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing12))).Children(body)
				})
			}

			band("DESIGN", "4 组 · n=3", func() {
				renderGroupLegendInline(tok, dark, doc)
			})
			band("01 · 接种", doc.steps[0].anchor, func() {
				for _, p := range doc.steps[0].paragraphs {
					renderInlineParagraph(tok, p)
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(doc.steps[0].marginNote).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
			band("02 · 加药", doc.steps[1].anchor, func() {
				for _, p := range doc.steps[1].paragraphs {
					renderInlineParagraph(tok, p)
				}
				renderDilutionCompactTable(tok, doc, true)
			})
			band("SAMPLES", "双容器", func() {
				renderPlatesFigure(tok, dark, mobile, doc, cvState, clsmState, true)
			})
			band("RESULTS", "CV & CLSM", func() {
				renderReadingsHairlineTable(tok, dark, mobile, doc)
				renderCLSMSeriesFigure(tok, dark, mobile, doc)
			})
		})
	})
}

// --- Variant 3: Linear (single-column vertical stream) ---

func renderP0LinearLayout(tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc, cvState, clsmState *plateui.InteractionState) {
	maxW := float32(tok.Spacing48) * 16 // 768px
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
		// TODO(mygo 1.0): .MaxWidth(maxW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		page := ui.Column().Style(style.Width(style.Fill), style.MaxWidth(maxW), style.Padding(float32(tok.Spacing24), float32(tok.Spacing32)), style.Gap(float32(tok.Spacing16)))
		kit.ApplyElevation(page, tok, kit.ElevationCard)
		page.Children(func() {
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
			renderGroupLegendInline(tok, dark, doc)
			for _, st := range doc.steps {
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(st.num+" "+st.title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				for _, p := range st.paragraphs {
					renderInlineParagraph(tok, p)
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(st.marginNote).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			}
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			renderDilutionCompactTable(tok, doc, true)
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			renderPlatesFigure(tok, dark, mobile, doc, cvState, clsmState, false)
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			renderReadingsHairlineTable(tok, dark, mobile, doc)
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			renderCLSMSeriesFigure(tok, dark, mobile, doc)
		})
	})
}

// --- Variant 4: Scientific Manuscript (continuous paper, 5 primitives: Inline/Aside/Figure/Series/Margin) ---

func renderP0ManuscriptLayout(tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc, cvState, clsmState *plateui.InteractionState) {
	maxW := float32(tok.Spacing48) * 20 // 960px generous paper measure
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center)).Children(func() {
		// TODO(mygo 1.0): .MaxWidth(maxW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		paper := ui.Column().Style(style.Width(style.Fill), style.MaxWidth(maxW), style.Padding(float32(tok.Spacing24), float32(tok.Spacing32)), style.Background(tok.Surface), style.Radius(float32(tok.PanelRadius)), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing24)))
		paper.Children(func() {
			// Editorial header (zero card box, pure typography + hairline)
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(doc.eyebrow).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(doc.title).Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(doc.subtitle).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted))
			})
			// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))

			// Helper: Margin-aware band (Margin takes ZERO fixed width if note is empty)
			renderBandWithOptionalMargin := func(note string, isWarn bool, main func()) {
				if note == "" || mobile {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
						main()
						if note != "" {
							col := tok.TextMuted
							if isWarn {
								col = tok.Warning
							}
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(note).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(col))
							})
						}
					})
					return
				}
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing24))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing12))).Children(main)
					marginCol := tok.TextMuted
					marginBg := tok.Canvas
					if isWarn {
						marginCol = tok.Warning
						marginBg = tok.Warning.Alpha(0.10)
					}
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48)*3 + float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(marginBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(float32(tok.Spacing48)*3+float32(tok.Spacing24)), style.NoShrink(true), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(marginBg), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(marginCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(note).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(marginCol))
					})
				})
			}

			// Step 01: Aside (Prose + Inline parameters alongside compact Group Design) + Margin (QC rule)
			renderBandWithOptionalMargin(doc.steps[0].marginNote, doc.steps[0].marginWarn, func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(doc.steps[0].num).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(doc.steps[0].title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				})
				asideBlock := func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(func() {
						for _, p := range doc.steps[0].paragraphs {
							renderInlineParagraph(tok, p)
						}
					})
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48)*4 + float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(float32(tok.Spacing48)*4+float32(tok.Spacing24)), style.NoShrink(true), style.Padding(0, 0, 0, float32(tok.Spacing16)), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("实验分组 · n=3").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						for _, g := range doc.groups {
							col := plateui.GroupColorIndexed(g.id, doc.groupIdx, dark)
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).Style(style.Radius(float32(tok.PillRadius)), style.Background(col))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(g.name).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
								ui.Spacer()
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(g.role).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							})
						}
					})
				}
				if mobile {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(asideBlock)
				} else {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing16))).Children(asideBlock)
				}
			})

			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			// Step 02: Aside (Prose + Inline calc/timer alongside Dilution Table) + Margin (Execution deviation)
			renderBandWithOptionalMargin(doc.steps[1].marginNote, doc.steps[1].marginWarn, func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(doc.steps[1].num).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(doc.steps[1].title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				})
				asideBlock := func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(func() {
						for _, p := range doc.steps[1].paragraphs {
							renderInlineParagraph(tok, p)
						}
					})
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48)*5 + float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(float32(tok.Spacing48)*5+float32(tok.Spacing16)), style.NoShrink(true)).Children(func() {
						renderDilutionCompactTable(tok, doc, true)
					})
				}
				if mobile {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(asideBlock)
				} else {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing16))).Children(asideBlock)
				}
			})

			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			// Fig. 1: Figure primitive — full paper width, ZERO decorative outer card, ZERO margin column
			renderPlatesFigure(tok, dark, mobile, doc, cvState, clsmState, false)

			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			// Table 1: Publication hairline table with Mini-Plate Glyphs & Strip Dot Plots
			renderReadingsHairlineTable(tok, dark, mobile, doc)

			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

			// Fig. 2: Series primitive — 4 equal-proportion CLSM panels side-by-side
			renderCLSMSeriesFigure(tok, dark, mobile, doc)

			// Concluding observation (pure prose, zero margin)
			if strings.TrimSpace(doc.freeNote) != "" {
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(doc.freeNote).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted))
			}
		})
	})
}
