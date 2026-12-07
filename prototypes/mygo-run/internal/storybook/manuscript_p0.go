package storybook

import (
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

type manuscriptInlineSeg struct {
	text string
	kind string // "" | "param" | "calc" | "timer" | "plate"
}

type manuscriptGroupSpec struct {
	id         string
	name       string
	role       string
	condition  string
	n          int
	plateRow   int // 0..3 row index highlighted in mini spatial glyph
	plateCols  [2]int
	readings   []float64
	mean       float64
	clsmLive   int // 1..4 visual density bars for CLSM series illustration
	clsmDead   int // 0..4 visual dead-cell accent bars
	clsmNote   string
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
		Render: func(c *ui.Context, tok theme.Tokens) {
			initVar := os.Getenv("ASTERLAB_MANUSCRIPT_VARIANT")
			switch initVar {
			case "card", "cornell", "linear", "manuscript":
			default:
				initVar = "manuscript"
			}
			variant := ui.Local(c.Root(), "mp0-variant", func() string { return initVar })
			cvState := ui.Local(c.Root(), "mp0-cv-plate", func() *plateui.InteractionState { return &plateui.InteractionState{} })
			clsmState := ui.Local(c.Root(), "mp0-clsm-plate", func() *plateui.InteractionState { return &plateui.InteractionState{} })

			vw, _ := c.Size()
			mobile := vw > 0 && vw < 680
			dark := c.Theme() != nil && c.Theme().Dark

			renderSwitcherBar(c, tok, variant)

			switch *variant {
			case "card":
				renderP0CardLayout(c, tok, dark, mobile, doc, *cvState, *clsmState)
			case "cornell":
				renderP0CornellLayout(c, tok, dark, mobile, doc, *cvState, *clsmState)
			case "linear":
				renderP0LinearLayout(c, tok, dark, mobile, doc, *cvState, *clsmState)
			default:
				renderP0ManuscriptLayout(c, tok, dark, mobile, doc, *cvState, *clsmState)
			}
		},
	}
}

func renderSwitcherBar(c *ui.Context, tok theme.Tokens, variant *string) {
	bar := ui.Row(c).FillWidth().Wrap().Padding(float32(tok.Spacing8), float32(tok.Spacing12)).
		Radius(float32(tok.ControlRadius)).Background(tok.Surface).Border(1, tok.Border).
		AlignItems(ui.Center).Gap(float32(tok.Spacing8))
	bar.Children(func() {
		ui.Text(c, "布局对照").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
		for _, opt := range []struct{ id, lbl string }{
			{"card", "Card · 多卡片"},
			{"cornell", "Cornell · 固定双栏"},
			{"linear", "Linear · 纯线性"},
			{"manuscript", "Manuscript · 科学手稿"},
		} {
			opt := opt
			active := *variant == opt.id
			b := ui.ButtonBase(c.Key("mp0-var:"+opt.id)).
				Padding(float32(tok.Spacing4), float32(tok.Spacing12)).
				Radius(float32(tok.ControlRadius)).Label(opt.lbl)
			if active {
				b.Background(tok.AccentSoftBg).Border(1, tok.Accent.Alpha(0.45))
			} else {
				b.Background(tok.Elevated)
			}
			b.Children(func() {
				col := tok.TextMuted
				if active {
					col = tok.Accent
				}
				ui.Text(c, opt.lbl).FontSize(float32(tok.TextMeta)).Bold().TextColor(col)
			})
			if b.Clicked() {
				*variant = opt.id
			}
		}
	})
}

// --- Shared Atomic Renderers (strictly token-based, zero hardcoded literals) ---

func renderInlineParagraph(c *ui.Context, tok theme.Tokens, segs []manuscriptInlineSeg) {
	ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
		for _, s := range segs {
			switch s.kind {
			case "":
				ui.Text(c, s.text).FontSize(float32(tok.TextBody)).TextColor(tok.Text)
			case "param":
				ui.Box(c).Padding(0, float32(tok.Spacing4)).Radius(float32(tok.ControlRadius)).
					Background(tok.Elevated).Border(1, tok.BorderSubtle).Children(func() {
					ui.Text(c, s.text).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).FontFeatures("tnum")
				})
			case "calc":
				ui.Box(c).Padding(0, float32(tok.Spacing4)).Radius(float32(tok.ControlRadius)).
					Background(tok.AccentSoftBg).Border(1, tok.Accent.Alpha(0.35)).Children(func() {
					ui.Text(c, s.text).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Accent).FontFeatures("tnum")
				})
			case "timer":
				ui.Box(c).Padding(0, float32(tok.Spacing4)).Radius(float32(tok.PillRadius)).
					Background(tok.Surface).Border(1, tok.Border).Children(func() {
					ui.Text(c, "⏱ "+s.text).FontSize(float32(tok.TextData)).TextColor(tok.Text).FontFeatures("tnum")
				})
			}
		}
	})
}

func renderGroupLegendInline(c *ui.Context, tok theme.Tokens, dark bool, doc manuscriptBiofilmDoc) {
	ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing12)).Children(func() {
		for _, g := range doc.groups {
			col := plateui.GroupColorIndexed(g.id, doc.groupIdx, dark)
			ui.Row(c).AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
				ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).
					Radius(float32(tok.PillRadius)).Background(col)
				ui.Text(c, g.name).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Text)
			})
		}
	})
}

func renderDilutionCompactTable(c *ui.Context, tok theme.Tokens, doc manuscriptBiofilmDoc, withHeader bool) {
	ui.Column(c).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
		if withHeader {
			ui.Text(c, "配液体系 · V_tot = (N·V + n·v)·(1 + r)").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
		}
		ui.Row(c).FillWidth().Padding(float32(tok.Spacing4), 0).Gap(float32(tok.Spacing8)).Children(func() {
			ui.Text(c, "组分").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Grow(1).MinWidth(0)
			ui.Text(c, "单份").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Width(float32(tok.Spacing48) + float32(tok.Spacing12))
			ui.Text(c, "总配").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Width(float32(tok.Spacing48) + float32(tok.Spacing16))
		})
		ui.Box(c).FillWidth().Height(1).Background(tok.Border)
		for _, r := range doc.dilutionRow {
			ui.Row(c).FillWidth().Padding(float32(tok.Spacing4), 0).Gap(float32(tok.Spacing8)).Children(func() {
				ui.Text(c, r[0]).FontSize(float32(tok.TextData)).TextColor(tok.Text).Grow(1).MinWidth(0)
				ui.Text(c, r[1]).FontSize(float32(tok.TextData)).TextColor(tok.TextMuted).FontFeatures("tnum").
					Width(float32(tok.Spacing48) + float32(tok.Spacing12))
				ui.Text(c, r[2]).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Accent).FontFeatures("tnum").
					Width(float32(tok.Spacing48) + float32(tok.Spacing16))
			})
			ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
		}
	})
}

// renderMiniPlateGlyph draws a compact 4x6 miniature spatial matrix highlighting the group's row/cols
// without verbose coordinate prose.
func renderMiniPlateGlyph(c *ui.Context, tok theme.Tokens, groupCol ui.Color, activeRow int, cols [2]int) {
	ui.Column(c).Gap(float32(tok.Spacing4) / 2).Padding(float32(tok.Spacing4)).
		Radius(float32(tok.ControlRadius)).Border(1, tok.BorderSubtle).Background(tok.Surface).Children(func() {
		for r := 0; r < 4; r++ {
			ui.Row(c).Gap(float32(tok.Spacing4) / 2).Children(func() {
				for col := 0; col < 6; col++ {
					dotCol := tok.BorderSubtle
					if r == activeRow && col >= cols[0] && col <= cols[1] {
						dotCol = groupCol
					}
					ui.Box(c).Size(float32(tok.Spacing4), float32(tok.Spacing4)).
						Radius(float32(tok.PillRadius)).Background(dotCol)
				}
			})
		}
	})
}

// renderStripDotPlot draws an inline horizontal 0..1 replicate distribution track.
func renderStripDotPlot(c *ui.Context, tok theme.Tokens, col ui.Color, vals []float64) {
	trackW := float32(tok.Spacing48)*2 + float32(tok.Spacing16)
	ui.Column(c).Width(trackW).Gap(float32(tok.Spacing4) / 2).Children(func() {
		for _, v := range vals {
			ratio := float32(v)
			if ratio < 0.05 {
				ratio = 0.05
			}
			if ratio > 0.95 {
				ratio = 0.95
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Box(c).Height(1).Grow(ratio).Background(tok.BorderSubtle)
				ui.Box(c).Size(float32(tok.Spacing4)+float32(tok.Spacing4)/2, float32(tok.Spacing4)+float32(tok.Spacing4)/2).
					Radius(float32(tok.PillRadius)).Background(col)
				ui.Box(c).Height(1).Grow(1.0 - ratio).Background(tok.BorderSubtle)
			})
		}
	})
}

func renderReadingsHairlineTable(c *ui.Context, tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc) {
	ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
			ui.Text(c, "Table 1").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).Shrink(0)
			ui.Text(c, "分组、空间位置与 CV OD590 读数分布").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).Grow(1).MinWidth(0)
		})
		ui.Row(c).FillWidth().Padding(float32(tok.Spacing4), 0).Gap(float32(tok.Spacing12)).Children(func() {
			ui.Text(c, "分组").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Grow(1).MinWidth(0)
			if !mobile {
				ui.Text(c, "空间位置").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Width(float32(tok.Spacing48) + float32(tok.Spacing24))
			}
			ui.Text(c, "读数分布").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Width(float32(tok.Spacing48)*2 + float32(tok.Spacing16))
			ui.Text(c, "均值").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Width(float32(tok.Spacing48))
		})
		ui.Box(c).FillWidth().Height(1).Background(tok.Border)
		for _, g := range doc.groups {
			col := plateui.GroupColorIndexed(g.id, doc.groupIdx, dark)
			ui.Row(c).FillWidth().Padding(float32(tok.Spacing8), 0).Gap(float32(tok.Spacing12)).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
					ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).
						Radius(float32(tok.PillRadius)).Background(col)
					ui.Column(c).MinWidth(0).Children(func() {
						ui.Text(c, g.name).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text)
						ui.Text(c, g.condition).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
					})
				})
				if !mobile {
					ui.Row(c).Width(float32(tok.Spacing48) + float32(tok.Spacing24)).AlignItems(ui.Center).Children(func() {
						renderMiniPlateGlyph(c, tok, col, g.plateRow, g.plateCols)
					})
				}
				renderStripDotPlot(c, tok, col, g.readings)
				ui.Text(c, fmt.Sprintf("%.3f", g.mean)).FontSize(float32(tok.TextBody)).Bold().
					TextColor(tok.Text).FontFeatures("tnum").Width(float32(tok.Spacing48))
			})
			ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
		}
	})
}

func renderPlatesFigure(c *ui.Context, tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc, cvState, clsmState *plateui.InteractionState, framed bool) {
	renderContent := func() {
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing12)).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
				ui.Text(c, "Fig. 1").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).Shrink(0)
				ui.Text(c, "孔板空间分布（CV 96 孔板 & CLSM 玻底皿）").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
			})
			ui.Spacer(c)
			renderGroupLegendInline(c, tok, dark, doc)
		})
		ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)

		renderPair := func() {
			col96 := ui.Column(c).FillWidth().Gap(float32(tok.Spacing4))
			if !mobile {
				col96.Grow(1).MinWidth(0)
			}
			col96.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "A · CV 定量（96 孔板）").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Text)
					ui.Spacer(c)
					ui.Text(c, "16 孔已分配").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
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
				plateui.View(c, cvProps)
			})
			col6 := ui.Column(c).FillWidth().Gap(float32(tok.Spacing4))
			if !mobile {
				col6.Grow(1).MinWidth(0)
			}
			col6.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "B · CLSM 共聚焦（6 孔玻底皿）").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Text)
					ui.Spacer(c)
					ui.Text(c, "5 皿已分配").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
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
				plateui.View(c, clsmProps)
			})
		}

		if mobile {
			ui.Column(c).FillWidth().Gap(float32(tok.Spacing12)).Children(renderPair)
		} else {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(float32(tok.Spacing16)).Children(renderPair)
		}
		ui.Text(c, "注：CV 96 孔板与 CLSM 玻底皿仅共享处理条件（SharedCondition），彼此为独立物理容器，异常孔剔除不跨容器自动传播。").
			FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
	}

	if framed {
		card := ui.Column(c).FillWidth().Padding(float32(tok.Spacing12), float32(tok.Spacing16)).
			Radius(float32(tok.PanelRadius)).Background(tok.Surface).Border(1, tok.Border).Gap(float32(tok.Spacing8))
		card.Children(renderContent)
		return
	}
	ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(renderContent)
}

func renderCLSMSeriesFigure(c *ui.Context, tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc) {
	ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
			ui.Text(c, "Fig. 2").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).Shrink(0)
			ui.Text(c, "CLSM 活/死双染显微对比图列（SYTO 9 / PI · 24 h）").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).Grow(1).MinWidth(0)
		})

		renderPanel := func(g manuscriptGroupSpec) {
			col := plateui.GroupColorIndexed(g.id, doc.groupIdx, dark)
			ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing4)).Children(func() {
				// Clean proportional microscopy viewport frame (token-only, zero nested card clutter)
				ui.Column(c).FillWidth().Padding(float32(tok.Spacing8)).
					Radius(float32(tok.ControlRadius)).Background(tok.Elevated).Border(1, tok.BorderSubtle).
					Gap(float32(tok.Spacing8)).Children(func() {
					// Visual density bars simulating live (green/success) vs dead (danger/accent) biofilm Z-stack
					ui.Row(c).FillWidth().Height(float32(tok.Spacing48)).AlignItems(ui.End).Gap(float32(tok.Spacing4)).Children(func() {
						for i := 0; i < 4; i++ {
							barCol := tok.BorderSubtle
							if i < g.clsmLive {
								barCol = tok.Success.Alpha(0.75)
							}
							h := float32(tok.Spacing12) + float32(i)*float32(tok.Spacing8)
							ui.Box(c).Grow(1).Height(h).Radius(float32(tok.ControlRadius)).Background(barCol)
						}
						for i := 0; i < 4; i++ {
							barCol := tok.BorderSubtle
							if i < g.clsmDead {
								barCol = tok.Danger.Alpha(0.75)
							}
							h := float32(tok.Spacing12) + float32(i)*float32(tok.Spacing8)
							ui.Box(c).Grow(1).Height(h).Radius(float32(tok.ControlRadius)).Background(barCol)
						}
					})
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, "SYTO9 / PI").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
						ui.Spacer(c)
						ui.Column(c).AlignItems(ui.End).Children(func() {
							ui.Box(c).Width(float32(tok.Spacing24)).Height(float32(tok.Spacing4) / 2).Background(tok.Text)
							ui.Text(c, "50 µm").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
						})
					})
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
					ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).
						Radius(float32(tok.PillRadius)).Background(col)
					ui.Text(c, g.name).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text)
				})
				ui.Text(c, g.clsmNote).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			})
		}

		if mobile {
			ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
				ui.Row(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
					renderPanel(doc.groups[0])
					renderPanel(doc.groups[1])
				})
				ui.Row(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
					renderPanel(doc.groups[2])
					renderPanel(doc.groups[3])
				})
			})
		} else {
			ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(float32(tok.Spacing12)).Children(func() {
				for _, g := range doc.groups {
					renderPanel(g)
				}
			})
		}
	})
}

// --- Variant 1: Card Dashboard (traditional boxed modules) ---

func renderP0CardLayout(c *ui.Context, tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc, cvState, clsmState *plateui.InteractionState) {
	ui.Column(c).FillWidth().Padding(float32(tok.Spacing16)).Background(tok.Elevated).
		Radius(float32(tok.PanelRadius)).Gap(float32(tok.Spacing12)).Children(func() {
		// Header card
		hdrCard := ui.Column(c).FillWidth().Padding(float32(tok.Spacing16)).Gap(float32(tok.Spacing4))
		kit.ApplyElevation(hdrCard, tok, kit.ElevationCard)
		hdrCard.Children(func() {
			ui.Text(c, doc.eyebrow).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			ui.Text(c, doc.title).FontSize(float32(tok.TextPage)).Bold().TextColor(tok.Text)
			ui.Text(c, doc.subtitle).FontSize(float32(tok.TextData)).TextColor(tok.TextMuted)
		})

		// 2-col card grid for Steps & Tools
		makeCard := func(title string, body func()) {
			card := ui.Column(c).Grow(1).MinWidth(0).FillWidth().
				Padding(float32(tok.Spacing12), float32(tok.Spacing16)).Gap(float32(tok.Spacing8))
			kit.ApplyElevation(card, tok, kit.ElevationCard)
			card.Children(func() {
				ui.Text(c, title).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
				ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
				body()
			})
		}

		pair := func(left func(), right func()) {
			if mobile {
				ui.Column(c).FillWidth().Gap(float32(tok.Spacing12)).Children(func() {
					left()
					right()
				})
				return
			}
			ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(float32(tok.Spacing12)).Children(func() {
				left()
				right()
			})
		}

		pair(
			func() {
				makeCard("操作说明 · Step 01", func() {
					for _, p := range doc.steps[0].paragraphs {
						renderInlineParagraph(c, tok, p)
					}
				})
			},
			func() {
				makeCard("实验分组表", func() {
					for _, g := range doc.groups {
						col := plateui.GroupColorIndexed(g.id, doc.groupIdx, dark)
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
							ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).Radius(float32(tok.PillRadius)).Background(col)
							ui.Text(c, g.name).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text)
							ui.Spacer(c)
							ui.Text(c, fmt.Sprintf("%s · n=%d", g.condition, g.n)).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
						})
					}
				})
			},
		)

		pair(
			func() {
				makeCard("操作说明 · Step 02", func() {
					for _, p := range doc.steps[1].paragraphs {
						renderInlineParagraph(c, tok, p)
					}
				})
			},
			func() {
				makeCard("配液计算器", func() {
					renderDilutionCompactTable(c, tok, doc, true)
				})
			},
		)

		makeCard("孔板分配", func() {
			renderPlatesFigure(c, tok, dark, mobile, doc, cvState, clsmState, false)
		})

		pair(
			func() {
				makeCard("读数结果", func() {
					renderReadingsHairlineTable(c, tok, dark, mobile, doc)
				})
			},
			func() {
				makeCard("显微图像", func() {
					renderCLSMSeriesFigure(c, tok, dark, mobile, doc)
				})
			},
		)
	})
}

// --- Variant 2: Cornell (fixed 2-column cue + body for every band) ---

func renderP0CornellLayout(c *ui.Context, tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc, cvState, clsmState *plateui.InteractionState) {
	maxW := float32(tok.Spacing48) * 20 // 960px
	ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
		page := ui.Column(c).FillWidth().MaxWidth(maxW).
			Padding(float32(tok.Spacing24), float32(tok.Spacing32)).Gap(float32(tok.Spacing16))
		kit.ApplyElevation(page, tok, kit.ElevationCard)
		page.Children(func() {
			ui.Column(c).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
				ui.Text(c, doc.eyebrow).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
				ui.Text(c, doc.title).FontSize(float32(tok.TextPage)).Bold().TextColor(tok.Text)
				ui.Text(c, doc.subtitle).FontSize(float32(tok.TextData)).TextColor(tok.TextMuted)
			})
			band := func(cueLabel, cueMeta string, body func()) {
				ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
				if mobile {
					ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
						ui.Text(c, cueLabel+" · "+cueMeta).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
						body()
					})
					return
				}
				ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(float32(tok.Spacing24)).Children(func() {
					ui.Column(c).Width(float32(tok.Spacing48)*3 + float32(tok.Spacing24)).Shrink(0).Gap(float32(tok.Spacing4)).Children(func() {
						ui.Text(c, cueLabel).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
						ui.Text(c, cueMeta).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing12)).Children(body)
				})
			}

			band("DESIGN", "4 组 · n=3", func() {
				renderGroupLegendInline(c, tok, dark, doc)
			})
			band("01 · 接种", doc.steps[0].anchor, func() {
				for _, p := range doc.steps[0].paragraphs {
					renderInlineParagraph(c, tok, p)
				}
				ui.Text(c, doc.steps[0].marginNote).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			})
			band("02 · 加药", doc.steps[1].anchor, func() {
				for _, p := range doc.steps[1].paragraphs {
					renderInlineParagraph(c, tok, p)
				}
				renderDilutionCompactTable(c, tok, doc, true)
			})
			band("SAMPLES", "双容器", func() {
				renderPlatesFigure(c, tok, dark, mobile, doc, cvState, clsmState, true)
			})
			band("RESULTS", "CV & CLSM", func() {
				renderReadingsHairlineTable(c, tok, dark, mobile, doc)
				renderCLSMSeriesFigure(c, tok, dark, mobile, doc)
			})
		})
	})
}

// --- Variant 3: Linear (single-column vertical stream) ---

func renderP0LinearLayout(c *ui.Context, tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc, cvState, clsmState *plateui.InteractionState) {
	maxW := float32(tok.Spacing48) * 16 // 768px
	ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
		page := ui.Column(c).FillWidth().MaxWidth(maxW).
			Padding(float32(tok.Spacing24), float32(tok.Spacing32)).Gap(float32(tok.Spacing16))
		kit.ApplyElevation(page, tok, kit.ElevationCard)
		page.Children(func() {
			ui.Column(c).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
				ui.Text(c, doc.eyebrow).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
				ui.Text(c, doc.title).FontSize(float32(tok.TextPage)).Bold().TextColor(tok.Text)
				ui.Text(c, doc.subtitle).FontSize(float32(tok.TextData)).TextColor(tok.TextMuted)
			})
			ui.Box(c).FillWidth().Height(1).Background(tok.Border)
			renderGroupLegendInline(c, tok, dark, doc)
			for _, st := range doc.steps {
				ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
				ui.Text(c, st.num+" "+st.title).FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
				for _, p := range st.paragraphs {
					renderInlineParagraph(c, tok, p)
				}
				ui.Text(c, st.marginNote).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			}
			ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
			renderDilutionCompactTable(c, tok, doc, true)
			ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
			renderPlatesFigure(c, tok, dark, mobile, doc, cvState, clsmState, false)
			ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
			renderReadingsHairlineTable(c, tok, dark, mobile, doc)
			ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
			renderCLSMSeriesFigure(c, tok, dark, mobile, doc)
		})
	})
}

// --- Variant 4: Scientific Manuscript (continuous paper, 5 primitives: Inline/Aside/Figure/Series/Margin) ---

func renderP0ManuscriptLayout(c *ui.Context, tok theme.Tokens, dark bool, mobile bool, doc manuscriptBiofilmDoc, cvState, clsmState *plateui.InteractionState) {
	maxW := float32(tok.Spacing48) * 20 // 960px generous paper measure
	ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
		paper := ui.Column(c).FillWidth().MaxWidth(maxW).
			Padding(float32(tok.Spacing24), float32(tok.Spacing32)).
			Background(tok.Surface).Radius(float32(tok.PanelRadius)).Border(1, tok.BorderSubtle).
			Gap(float32(tok.Spacing24))
		paper.Children(func() {
			// Editorial header (zero card box, pure typography + hairline)
			ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
				ui.Text(c, doc.eyebrow).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
				ui.Text(c, doc.title).FontSize(float32(tok.TextPage)).Bold().TextColor(tok.Text)
				ui.Text(c, doc.subtitle).FontSize(float32(tok.TextBody)).TextColor(tok.TextMuted)
			})
			ui.Box(c).FillWidth().Height(1).Background(tok.Border)

			// Helper: Margin-aware band (Margin takes ZERO fixed width if note is empty)
			renderBandWithOptionalMargin := func(note string, isWarn bool, main func()) {
				if note == "" || mobile {
					ui.Column(c).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
						main()
						if note != "" {
							col := tok.TextMuted
							if isWarn {
								col = tok.Warning
							}
							ui.Box(c).FillWidth().Padding(float32(tok.Spacing8), float32(tok.Spacing12)).
								Radius(float32(tok.ControlRadius)).Background(tok.Elevated).Children(func() {
								ui.Text(c, note).FontSize(float32(tok.TextMeta)).TextColor(col)
							})
						}
					})
					return
				}
				ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(float32(tok.Spacing24)).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing12)).Children(main)
					marginCol := tok.TextMuted
					marginBg := tok.Canvas
					if isWarn {
						marginCol = tok.Warning
						marginBg = tok.Warning.Alpha(0.10)
					}
					ui.Column(c).Width(float32(tok.Spacing48)*3 + float32(tok.Spacing24)).Shrink(0).
						Padding(float32(tok.Spacing8), float32(tok.Spacing12)).
						Radius(float32(tok.ControlRadius)).Background(marginBg).
						Border(1, tok.BorderSubtle).Children(func() {
						ui.Text(c, note).FontSize(float32(tok.TextMeta)).TextColor(marginCol)
					})
				})
			}

			// Step 01: Aside (Prose + Inline parameters alongside compact Group Design) + Margin (QC rule)
			renderBandWithOptionalMargin(doc.steps[0].marginNote, doc.steps[0].marginWarn, func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
					ui.Text(c, doc.steps[0].num).FontSize(float32(tok.TextSection)).Bold().TextColor(tok.TextMuted).FontFeatures("tnum")
					ui.Text(c, doc.steps[0].title).FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
				})
				asideBlock := func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing8)).Children(func() {
						for _, p := range doc.steps[0].paragraphs {
							renderInlineParagraph(c, tok, p)
						}
					})
					ui.Column(c).Width(float32(tok.Spacing48)*4 + float32(tok.Spacing24)).Shrink(0).
						Padding(0, 0, 0, float32(tok.Spacing16)).Gap(float32(tok.Spacing8)).Children(func() {
						ui.Text(c, "实验分组 · n=3").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
						for _, g := range doc.groups {
							col := plateui.GroupColorIndexed(g.id, doc.groupIdx, dark)
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
								ui.Box(c).Size(float32(tok.Spacing8), float32(tok.Spacing8)).Radius(float32(tok.PillRadius)).Background(col)
								ui.Text(c, g.name).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text)
								ui.Spacer(c)
								ui.Text(c, g.role).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
							})
						}
					})
				}
				if mobile {
					ui.Column(c).FillWidth().Gap(float32(tok.Spacing12)).Children(asideBlock)
				} else {
					ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(float32(tok.Spacing16)).Children(asideBlock)
				}
			})

			ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)

			// Step 02: Aside (Prose + Inline calc/timer alongside Dilution Table) + Margin (Execution deviation)
			renderBandWithOptionalMargin(doc.steps[1].marginNote, doc.steps[1].marginWarn, func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
					ui.Text(c, doc.steps[1].num).FontSize(float32(tok.TextSection)).Bold().TextColor(tok.TextMuted).FontFeatures("tnum")
					ui.Text(c, doc.steps[1].title).FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
				})
				asideBlock := func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing8)).Children(func() {
						for _, p := range doc.steps[1].paragraphs {
							renderInlineParagraph(c, tok, p)
						}
					})
					ui.Box(c).Width(float32(tok.Spacing48)*5 + float32(tok.Spacing16)).Shrink(0).Children(func() {
						renderDilutionCompactTable(c, tok, doc, true)
					})
				}
				if mobile {
					ui.Column(c).FillWidth().Gap(float32(tok.Spacing12)).Children(asideBlock)
				} else {
					ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(float32(tok.Spacing16)).Children(asideBlock)
				}
			})

			ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)

			// Fig. 1: Figure primitive — full paper width, ZERO decorative outer card, ZERO margin column
			renderPlatesFigure(c, tok, dark, mobile, doc, cvState, clsmState, false)

			ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)

			// Table 1: Publication hairline table with Mini-Plate Glyphs & Strip Dot Plots
			renderReadingsHairlineTable(c, tok, dark, mobile, doc)

			ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)

			// Fig. 2: Series primitive — 4 equal-proportion CLSM panels side-by-side
			renderCLSMSeriesFigure(c, tok, dark, mobile, doc)

			// Concluding observation (pure prose, zero margin)
			if strings.TrimSpace(doc.freeNote) != "" {
				ui.Box(c).FillWidth().Height(1).Background(tok.BorderSubtle)
				ui.Text(c, doc.freeNote).FontSize(float32(tok.TextBody)).TextColor(tok.TextMuted)
			}
		})
	})
}
