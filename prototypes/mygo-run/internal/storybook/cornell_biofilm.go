package storybook

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

type cornellSpanSeg struct {
	text string
	kind string // "" | "param" | "calc" | "plate" | "timer"
}

type adaptiveParamKV struct {
	lbl string
	val string
}

type adaptiveCalcOut struct {
	lbl     string
	val     string
	primary bool
}

type adaptiveTimerItem struct {
	clock string
	title string
}

type adaptiveStepSpec struct {
	id           string
	num          string
	anchor       string
	title        string
	shortLabel   string
	duration     string
	scope        string
	warning      string
	note         string
	singleTm     string
	checks       [][]cornellSpanSeg
	paramTitle   string
	params       []adaptiveParamKV
	calcTitle    string
	calcFormula  string
	calcOuts     []adaptiveCalcOut
	pairedTimers []adaptiveTimerItem
}

type adaptiveGroupRow struct {
	id      string
	name    string
	role    string
	factors []string
	n       string
}

type adaptiveGroupDesign struct {
	title         string
	summaryLabel  string
	factorHeaders []string
	rows          []adaptiveGroupRow
	qcNotes       []string
	idxMap        map[string]int
	lblMap        map[string]string
	legendOrder   []string
	legendShort   map[string]string
}

type adaptivePlateSpec struct {
	id         string
	title      string
	panelLabel string
	countLabel string
	rows       int
	cols       int
	topology   string
	wells      map[string]plateui.WellState
}

type adaptiveDocPreset struct {
	id          string
	tabLabel    string
	eyebrow     string
	title       string
	summary     string
	plateTotals string
	groups      *adaptiveGroupDesign
	plates      []adaptivePlateSpec
	steps       []adaptiveStepSpec
	freeNotes   []string
}

// decideCompanionPlacement deterministically picks "margin" or "below" for a step's
// parameter/calculator companion block. It only inspects static document structure
// (never Run mode, checkbox completion, timer status, or fold state) so execution
// interactions never trigger layout reflows.
func decideCompanionPlacement(st adaptiveStepSpec, mode string, override string) string {
	if mode != "D" {
		return "below"
	}
	if override == "margin" || override == "below" {
		return override
	}
	proseLines := 0
	for _, segs := range st.checks {
		rc := 0
		for _, sg := range segs {
			rc += utf8.RuneCountInString(sg.text)
		}
		lines := (rc + 35) / 36
		if lines < 1 {
			lines = 1
		}
		proseLines += lines
	}
	if st.warning != "" {
		proseLines += 2
	}
	if len(st.params) > 0 {
		// Margin only when parameters are compact (<=4) and prose height matches/exceeds them.
		paramRows := (len(st.params) + 1) / 2
		if len(st.params) <= 4 && proseLines >= paramRows*2 {
			return "margin"
		}
		return "below"
	}
	if len(st.calcOuts) > 0 {
		calcLines := len(st.calcOuts) + 1
		if proseLines >= calcLines-1 {
			return "margin"
		}
		return "below"
	}
	return "below"
}

func buildCornellBiofilmSection() kit.StorySection {
	presets := buildAdaptivePresets()
	presetMap := make(map[string]adaptiveDocPreset, len(presets))
	for _, p := range presets {
		presetMap[p.id] = p
	}

	return kit.StorySection{
		ID:       "cornell-biofilm",
		Group:    "文档排版",
		NavTitle: "自适应笔记模拟",
		Title:    "9. Adaptive Notebook · 标准文档 (A) 与智能排版 (D)",
		Subtitle: "六种确定性排版原语（Flow / Cue / Columns / Margin / Span / Composite），同一份实验文档跨五类实验零改动切换",
		Icon:     lucide.Columns2(),
		Render: func(tok theme.Tokens) {
			c := ui.Current()
			initVar := os.Getenv("ASTERLAB_CORNELL_VARIANT")
			if initVar != "A" && initVar != "D" {
				initVar = "D"
			}
			initPreset := os.Getenv("ASTERLAB_CORNELL_PRESET")
			if _, ok := presetMap[initPreset]; !ok {
				initPreset = "biofilm"
			}
			initRun := os.Getenv("ASTERLAB_CORNELL_RUN") == "1"

			// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
			variant := ui.Local(c.Root(), "cb-variant", func() string { return initVar })
			presetID := ui.Local(c.Root(), "cb-preset", func() string { return initPreset })
			density := ui.Local(c.Root(), "cb-density", func() string { return "standard" })
			runMode := ui.Local(c.Root(), "cb-run-mode", func() bool { return initRun })
			allFolded := ui.Local(c.Root(), "cb-fold-all", func() bool { return false })
			tmRunMap := ui.Local(c.Root(), "cb-tm-map", func() map[string]bool { return map[string]bool{} })
			foldedMap := ui.Local(c.Root(), "cb-folded-map", func() map[string]bool { return map[string]bool{} })
			chkMap := ui.Local(c.Root(), "cb-chk-map", func() map[string]bool { return map[string]bool{} })
			overrideMap := ui.Local(c.Root(), "cb-ovr-map", func() map[string]string { return map[string]string{} })
			plateStates := ui.Local(c.Root(), "cb-plate-sts", func() map[string]*plateui.InteractionState {
				return map[string]*plateui.InteractionState{}
			})

			doc, ok := presetMap[*presetID]
			if !ok {
				doc = presets[0]
			}
			getPlateState := func(key string) *plateui.InteractionState {
				st := (*plateStates)[key]
				if st == nil {
					st = &plateui.InteractionState{}
					(*plateStates)[key] = st
				}
				return st
			}

			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			vw, _ := c.Size()
			mobile := vw > 0 && vw < 640
			dark := c.Theme() != nil && c.Theme().Dark

			// Density spacing tokens (purely from tok.Spacing*)
			bandGap := float32(tok.Spacing16)
			bandTopPad := float32(tok.Spacing12)
			innerGap := float32(tok.Spacing12)
			switch *density {
			case "compact":
				bandGap = float32(tok.Spacing8)
				bandTopPad = float32(tok.Spacing8)
				innerGap = float32(tok.Spacing8)
			case "notebook":
				bandGap = float32(tok.Spacing24)
				bandTopPad = float32(tok.Spacing16)
				innerGap = float32(tok.Spacing16)
			}

			renderCtrlBar := func() {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ctrlBar := ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Gap(float32(tok.Spacing12)))
				ctrlBar.Children(func() {
					// 1. Two modes only: Standard Document (A) vs Adaptive Hybrid (D)
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						for _, opt := range []struct{ id, lbl string }{
							{"A", "标准文档 (A)"},
							{"D", "智能排版 (D)"},
						} {
							opt := opt
							active := *variant == opt.id
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							b := ui.ButtonBase().Key("cb-var:"+opt.id).
								Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius))).Label(opt.lbl)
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
								ui.Text(opt.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(col))
							})
							// TODO(mygo 1.0): this handler changes *variant, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							b.OnClick(func() {
								*variant = opt.id
							})
						}
					})

					// 2. Five real lab archetypes switcher
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						for _, p := range presets {
							p := p
							active := *presetID == p.id
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							b := ui.ButtonBase().Key("cb-pre:"+p.id).
								Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius))).Label(p.tabLabel)
							if active {
								// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								b.Background(tok.Surface).Border(1, tok.BorderStrong)
							} else {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								b.Background(tok.Elevated)
							}
							b.Children(func() {
								col := tok.TextMuted
								if active {
									col = tok.Text
								}
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(p.tabLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(col))
							})
							// TODO(mygo 1.0): this handler changes *presetID, *allFolded, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							b.OnClick(func() {
								*presetID = p.id
								*allFolded = false
							})
						}
					})

					// 3. Density toggle
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						for _, dOpt := range []struct{ id, lbl string }{
							{"compact", "紧凑"},
							{"standard", "标准"},
							{"notebook", "笔记"},
						} {
							dOpt := dOpt
							active := *density == dOpt.id
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							b := ui.ButtonBase().Key("cb-den:"+dOpt.id).
								Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius))).Label(dOpt.lbl)
							if active {
								// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								b.Background(tok.Surface).Border(1, tok.BorderStrong)
							} else {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								b.Background(tok.Elevated)
							}
							b.Children(func() {
								col := tok.TextMuted
								if active {
									col = tok.Text
								}
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(dOpt.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(col))
							})
							// TODO(mygo 1.0): this handler changes *density, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							b.OnClick(func() {
								*density = dOpt.id
							})
						}
					})

					ui.Spacer()
					modeTxt := "设计态"
					if *runMode {
						modeTxt = "执行态"
					}
					if components.Button(modeTxt, components.ButtonGhost).Clicked() {
						*runMode = !*runMode
					}
					foldLbl := "全部收起"
					if *allFolded {
						foldLbl = "全部展开"
					}
					if components.Button(foldLbl, components.ButtonGhost).Clicked() {
						next := !*allFolded
						*allFolded = next
						for _, st := range doc.steps {
							(*foldedMap)[doc.id+":"+st.id] = next
						}
					}
				})
			}

			// Document Shell width discipline: A centered 816px | D centered 960px
			shellContainer := func(inner func()) {
				if mobile {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(bandGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					card := ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16), float32(tok.Spacing24)), s.Gap(bandGap))
					kit.ApplyElevation(card, tok, kit.ElevationCard)
					card.Children(inner)
					return
				}
				maxW := float32(tok.Spacing48) * 20 // 960px for Mode D
				if *variant == "A" {
					maxW = float32(tok.Spacing48) * 17 // 816px for Mode A
				}
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
					// TODO(mygo 1.0): .MaxWidth(maxW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(bandGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					page := ui.Column().Style(s.Width(s.Fill), s.MaxWidth(maxW), s.Padding(float32(tok.Spacing24), float32(tok.Spacing32)), s.Gap(bandGap))
					kit.ApplyElevation(page, tok, kit.ElevationCard)
					page.Children(inner)
				})
			}

			renderPlatesSection := func(inAdaptiveD bool) {
				if len(doc.plates) == 0 {
					return
				}
				// Composite multi-panel figure in Mode D when 2+ containers share a group table
				if inAdaptiveD && !mobile && len(doc.plates) >= 2 && doc.groups != nil {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					fig := ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), s.Radius(float32(tok.PanelRadius)), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(float32(tok.Spacing8)))
					fig.Children(func() {
						// Unified figure header + single shared legend
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("SAMPLES").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("容器分配").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
								if doc.plateTotals != "" {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(doc.plateTotals).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
								}
							})
							ui.Spacer()
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								for _, gid := range doc.groups.legendOrder {
									short := doc.groups.legendShort[gid]
									if short == "" {
										short = doc.groups.lblMap[gid]
									}
									dotCol := plateui.GroupColorIndexed(gid, doc.groups.idxMap, dark)
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
										// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
											Style(s.Radius(float32(tok.PillRadius)), s.Background(dotCol))
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(short).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									})
								}
							})
						})
						// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
						// Side-by-side panels with zero redundant card borders, legends, or bottom footers
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing16))).Children(func() {
							for _, pl := range doc.plates {
								pl := pl
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(pl.panelLabel).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
										ui.Spacer()
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(pl.countLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
									})
									plateui.View(plateui.Props{
										Wells: pl.wells, Rows: pl.rows, Cols: pl.cols, Topology: pl.topology,
										Interactive: true, ColorBy: "group",
										GroupIndex: doc.groups.idxMap, GroupLabels: doc.groups.lblMap,
										HideFooter: true, HideLegend: true,
										State: getPlateState(doc.id + ":" + pl.id),
									})
								})
							}
						})
					})
					return
				}

				// Mode A (or single container / mobile): clean framed container(s) without duplicate bottom footer
				renderOne := func(pl adaptivePlateSpec) {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					card := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(float32(tok.Spacing4)))
					card.Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(pl.title).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
							ui.Spacer()
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(pl.countLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
						})
						var idxMap map[string]int
						var lblMap map[string]string
						if doc.groups != nil {
							idxMap = doc.groups.idxMap
							lblMap = doc.groups.lblMap
						}
						plateui.View(plateui.Props{
							Wells: pl.wells, Rows: pl.rows, Cols: pl.cols, Topology: pl.topology,
							Interactive: true, ColorBy: "group",
							GroupIndex: idxMap, GroupLabels: lblMap,
							HideFooter: true, HideLegend: inAdaptiveD && len(doc.plates) > 1,
							State: getPlateState(doc.id + ":" + pl.id),
						})
					})
				}
				if mobile || len(doc.plates) == 1 {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
						for _, pl := range doc.plates {
							renderOne(pl)
						}
					})
				} else {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Stretch), s.Gap(float32(tok.Spacing12))).Children(func() {
						for _, pl := range doc.plates {
							renderOne(pl)
						}
					})
				}
			}

			renderStepBody := func(st adaptiveStepSpec, inAdaptiveD bool) {
				ovrKey := doc.id + ":" + st.id
				ovr := (*overrideMap)[ovrKey]
				modeStr := "A"
				if inAdaptiveD {
					modeStr = "D"
				}
				placement := decideCompanionPlacement(st, modeStr, ovr)

				renderWarning := func() {
					if st.warning == "" {
						return
					}
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.WarningBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.WarningBg), s.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .Background(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(2), s.Height(s.Fill), s.Background(tok.Warning))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("⚠ "+st.warning).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.WarningText), s.Grow(1), s.MinWidth(0))
					})
				}

				renderChecksOnly := func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
						for ci, segs := range st.checks {
							ci, segs := ci, segs
							key := fmt.Sprintf("%s:%s:%d", doc.id, st.id, ci)
							checked := (*chkMap)[key]
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing8))).Children(func() {
								// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
								cb := components.Checkbox(c.Key("cb-chk:"+*variant+":"+key), &checked, "")
								if cb.Changed() {
									(*chkMap)[key] = checked
								}
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
									for _, sg := range segs {
										switch sg.kind {
										case "param":
											// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(sg.text).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
										case "calc":
											ui.Column().Style(s.Gap(0)).Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(sg.text).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
												// TODO(mygo 1.0): .Background(tok.Accent.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Accent.Alpha(0.45)))
											})
										case "plate":
											ui.Column().Style(s.Gap(0)).Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(sg.text).Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.Accent))
												// TODO(mygo 1.0): .Background(tok.Accent.Alpha(0.30)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Accent.Alpha(0.30)))
											})
										case "timer":
											// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Row().Style(s.Padding(0, float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border)).Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text("▶ "+sg.text).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
											})
										default:
											// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											txt := ui.Text(sg.text).Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.Text))
											if checked {
												// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
												txt.TextColor(tok.TextMuted)
											}
										}
									}
								})
							})
						}
					})
				}

				onTogglePlacement := func() {
					if placement == "margin" {
						(*overrideMap)[ovrKey] = "below"
					} else {
						(*overrideMap)[ovrKey] = "margin"
					}
				}
				overrideBadge := ""
				if inAdaptiveD && !mobile && (len(st.params) > 0 || len(st.calcOuts) > 0) {
					switch ovr {
					case "margin":
						overrideBadge = "已固定·边注 ⇄"
					case "below":
						overrideBadge = "已固定·下方 ⇄"
					default:
						if placement == "margin" {
							overrideBadge = "自动·边注 ⇄"
						} else {
							overrideBadge = "自动·下方 ⇄"
						}
					}
				}

				renderCompanion := func(inMargin bool) {
					if len(st.params) > 0 {
						cols := 3
						if inMargin {
							cols = 2
						} else if mobile {
							cols = 2
						} else if len(st.params) >= 5 {
							cols = 6
						}
						renderFramelessParamStrip(tok, st.paramTitle, cols, st.params, overrideBadge, onTogglePlacement)
					} else if len(st.calcOuts) > 0 {
						renderFramelessCalcOutputs(tok, st.calcTitle, st.calcFormula, st.calcOuts, overrideBadge, onTogglePlacement)
					}
				}

				if inAdaptiveD && !mobile && placement == "margin" && (len(st.params) > 0 || len(st.calcOuts) > 0) {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(float32(tok.Spacing24))).Children(func() {
						// TODO(mygo 1.0): .Gap(innerGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(innerGap)).Children(func() {
							renderWarning()
							renderChecksOnly()
						})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48)*5 + float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(float32(tok.Spacing48)*5+float32(tok.Spacing12)), s.NoShrink(true), s.Padding(0, 0, 0, float32(tok.Spacing8))).Children(func() {
							renderCompanion(true)
						})
					})
				} else {
					renderWarning()
					renderChecksOnly()
					if len(st.params) > 0 || len(st.calcOuts) > 0 {
						renderCompanion(false)
					}
				}

				if len(st.pairedTimers) > 0 {
					renderPairedTimers(tok, mobile, st.pairedTimers)
				}
			}

			renderLeftCue := func(st adaptiveStepSpec, doneCnt, totalCnt int, collapsed bool, onFold func()) {
				railW := float32(tok.Spacing48)*3 + float32(tok.Spacing24) // uniform 168px Cue width
				// TODO(mygo 1.0): .Width(railW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				cueCol := ui.Column().Key("cb-rail:"+doc.id+":"+st.id).Style(s.Width(railW), s.NoShrink(true), s.Padding(0, float32(tok.Spacing12), 0, 0), s.Gap(float32(tok.Spacing4)))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				cueHover := cueCol.Hovered()
				cueCol.Children(func() {
					hdr := ui.ButtonBase().Key("cb-rhdr:" + doc.id + ":" + st.id).Style(s.Width(s.Fill)).Label(st.title)
					hdr.Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
								chev := lucide.ChevronDown()
								if collapsed {
									chev = lucide.ChevronRight()
								}
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(chev).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(s.TextColor(tok.TextMuted))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(st.num).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
								if st.anchor != "" {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(st.anchor).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Accent))
								}
								ui.Spacer()
								if *runMode || doneCnt > 0 {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Textf("%d/%d", doneCnt, totalCnt).
										Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
								}
							})
							// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(st.title).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
						})
					})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if hdr.Clicked() && onFold != nil {
						onFold()
					}

					if *runMode {
						// Run mode Cue: active timer, active scope, warning, progress
						if st.singleTm != "" {
							tmKey := doc.id + ":" + st.id
							running := (*tmRunMap)[tmKey]
							lbl := "▶ " + st.singleTm
							bg, fg := tok.Elevated, tok.Text
							if running {
								lbl = "⏸ 进行中 · " + st.singleTm
								bg, fg = tok.WarningBg, tok.WarningText
							}
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							tmBtn := ui.ButtonBase().Key("cb-rtm:"+tmKey).
								Style(s.Padding(0, float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(bg), s.BorderWidth(1), s.BorderColor(tok.Border)).Label("计时")
							tmBtn.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(fg), s.FontFeatures("tnum"))
							})
							// TODO(mygo 1.0): this handler changes (*tmRunMap)[tmKey], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							tmBtn.OnClick(func() {
								(*tmRunMap)[tmKey] = !running
							})
						} else if st.duration != "" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("耗时 "+st.duration).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
						}
						if st.scope != "" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("对象："+st.scope).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						}
						if st.warning != "" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("⚠ 存在关键限制").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.WarningText))
						}
					} else {
						// Design mode Cue: planned duration, sample scope, critical limit, note
						metaParts := make([]string, 0, 2)
						if st.duration != "" {
							metaParts = append(metaParts, st.duration)
						}
						if st.scope != "" {
							metaParts = append(metaParts, st.scope)
						}
						if len(metaParts) > 0 {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(strings.Join(metaParts, " · ")).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
						}
						if st.warning != "" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("⚠ 关键限制").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.WarningText))
						}
						if st.note != "" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(st.note).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						}
						op := float32(0)
						if cueHover {
							op = 1
						}
						ui.Box().Style(s.Opacity(op)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("+ 旁注").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						})
					}
				})
			}

			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
				renderCtrlBar()

				shellContainer(func() {
					// Editorial Header + optional auto-derived workflow path
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(doc.eyebrow).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(doc.title).Style(s.FontSize(float32(tok.TextPage)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(doc.summary).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if len(doc.steps) >= 2 {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.Padding(float32(tok.Spacing4), 0, 0, 0)).Children(func() {
								for si, st := range doc.steps {
									if si > 0 {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text("→").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									}
									lbl := st.num + " " + st.shortLabel
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
								}
							})
						}
					})

					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if *variant == "A" {
						// Mode A: Standard Centered Linear Document
						if doc.groups != nil {
							renderAdaptiveGroupMatrix(tok, dark, doc.groups, false)
						}
						renderPlatesSection(false)
						for _, st := range doc.steps {
							st := st
							foldKey := doc.id + ":" + st.id
							collapsed := (*foldedMap)[foldKey]
							// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							hdr := ui.ButtonBase().Key("cb-ahdr:"+foldKey).Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0)).Label(st.title)
							hdr.Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
									chev := lucide.ChevronDown()
									if collapsed {
										chev = lucide.ChevronRight()
									}
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(chev).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(s.TextColor(tok.TextMuted))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("STEP "+st.num).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Accent), s.FontFeatures("tnum"))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(st.title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
									if st.warning != "" {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text("⚠").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Warning))
									}
								})
							})
							// TODO(mygo 1.0): this handler changes (*foldedMap)[foldKey], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							hdr.OnClick(func() {
								(*foldedMap)[foldKey] = !collapsed
							})
							if !collapsed {
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Gap(innerGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Width(s.Fill), s.Padding(0, 0, 0, float32(tok.Spacing16)), s.Gap(innerGap)).Children(func() {
									renderStepBody(st, false)
								})
							}
						}
						if len(doc.freeNotes) > 0 {
							// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
							for _, ln := range doc.freeNotes {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(ln).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.TextMuted))
							}
						}
						return
					}

					// Mode D: Adaptive Scientific Typesetting Engine
					// 1. DESIGN (Cue + Factor Matrix + QC Margin)
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if doc.groups != nil {
						// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
						if mobile {
							renderAdaptiveGroupMatrix(tok, dark, doc.groups, false)
						} else {
							// TODO(mygo 1.0): .Padding(bandTopPad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Key("cb-design-band:"+doc.id).Style(s.Width(s.Fill), s.Padding(bandTopPad, 0, 0, 0), s.Align(s.Start), s.Gap(float32(tok.Spacing24))).Children(func() {
								railW := float32(tok.Spacing48)*3 + float32(tok.Spacing24)
								// TODO(mygo 1.0): .Width(railW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Width(railW), s.NoShrink(true), s.Padding(0, float32(tok.Spacing12), 0, 0), s.Gap(float32(tok.Spacing4))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("DESIGN").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(doc.groups.title).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(doc.groups.summaryLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
								})
								if len(doc.groups.qcNotes) > 0 {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Start), s.Gap(float32(tok.Spacing24))).Children(func() {
										ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
											renderAdaptiveGroupMatrix(tok, dark, doc.groups, true)
										})
										// TODO(mygo 1.0): .Width(float32(tok.Spacing48)*4 + float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(s.Width(float32(tok.Spacing48)*4+float32(tok.Spacing24)), s.NoShrink(true), s.Padding(float32(tok.Spacing4), 0, 0, float32(tok.Spacing8)), s.Gap(float32(tok.Spacing8))).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("质控与校准").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
											for _, qn := range doc.groups.qcNotes {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text("• "+qn).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
											}
										})
									})
								} else {
									ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
										renderAdaptiveGroupMatrix(tok, dark, doc.groups, true)
									})
								}
							})
						}
					}

					// 2. SAMPLES (Span + Composite shared-legend figure)
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(doc.plates) > 0 {
						// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
						renderPlatesSection(true)
					}

					// 3. Steps (Cue + Flow/Margin/Columns)
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, st := range doc.steps {
						st := st
						foldKey := doc.id + ":" + st.id
						collapsed := (*foldedMap)[foldKey]
						doneCnt, totalCnt := 0, len(st.checks)
						for ci := range st.checks {
							if (*chkMap)[fmt.Sprintf("%s:%s:%d", doc.id, st.id, ci)] {
								doneCnt++
							}
						}
						// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
						if mobile {
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							hdrBtn := ui.ButtonBase().Key("cb-m:"+foldKey).Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0)).Label(st.title)
							hdrBtn.Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(st.num).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(st.title).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
									if st.warning != "" {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text("⚠").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Warning))
									}
								})
							})
							hdrBtn.OnClick(func() {
								(*foldedMap)[foldKey] = !collapsed
							})
							if !collapsed {
								// TODO(mygo 1.0): .Gap(innerGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Width(s.Fill), s.Gap(innerGap)).Children(func() {
									renderStepBody(st, false)
								})
							}
							continue
						}
						// TODO(mygo 1.0): .Padding(bandTopPad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Key("cb-d:"+foldKey).Style(s.Width(s.Fill), s.Padding(bandTopPad, 0, 0, 0), s.Align(s.Start), s.Gap(float32(tok.Spacing24))).Children(func() {
							renderLeftCue(st, doneCnt, totalCnt, collapsed, func() {
								(*foldedMap)[foldKey] = !collapsed
							})
							if !collapsed {
								// TODO(mygo 1.0): .Gap(innerGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(innerGap)).Children(func() {
									renderStepBody(st, true)
								})
							}
						})
					}

					// 4. Freeform Observation Notes (Flow primitive — returns naturally to full-bleed single column)
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(doc.freeNotes) > 0 {
						// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
						// TODO(mygo 1.0): .MaxWidth(float32(tok.Spacing48) * 13) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(bandTopPad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Key("cb-flow-notes:"+doc.id).Style(s.Width(s.Fill), s.MaxWidth(float32(tok.Spacing48)*13), s.Padding(bandTopPad, 0, 0, 0), s.Gap(float32(tok.Spacing4))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("自由记录 · Flow").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
							for _, ln := range doc.freeNotes {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(ln).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.TextMuted))
							}
						})
					}
				})
			})
		},
	}
}

func renderAdaptiveGroupMatrix(tok theme.Tokens, dark bool, g *adaptiveGroupDesign, omitQC bool) {
	wName := float32(tok.Spacing48)*3 + float32(tok.Spacing24) // 168px
	wFactor := float32(tok.Spacing48) + float32(tok.Spacing24)
	wN := float32(tok.Spacing24)

	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(float32(tok.Spacing4), 0), s.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(wName) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("组别").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Width(wName))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, fh := range g.factorHeaders {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Width(wFactor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(fh).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Width(wFactor))
			}
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(wN) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("n").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Width(wN))
		})
		// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Border))
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, r := range g.rows {
			r := r
			dotCol := plateui.GroupColorIndexed(r.id, g.idxMap, dark)
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Padding(float32(tok.Spacing4), 0), s.Gap(float32(tok.Spacing8)), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): .Width(wName) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(wName), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).Style(s.Radius(float32(tok.PillRadius)), s.Background(dotCol))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(r.name).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
					if r.role != "" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(r.role).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					}
				})
				for _, fv := range r.factors {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Width(wFactor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(fv).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.Text), s.Width(wFactor), s.FontFeatures("tnum"))
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Width(wN) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r.n).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.Text), s.Width(wN), s.FontFeatures("tnum"))
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !omitQC && len(g.qcNotes) > 0 {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("质控与校准："+strings.Join(g.qcNotes, " · ")).
				Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Padding(float32(tok.Spacing4), 0, 0, 0))
		}
	})
}

// renderFramelessParamStrip renders parameters purely via alignment and whitespace (0 horizontal lines).
func renderFramelessParamStrip(tok theme.Tokens, title string, cols int, items []adaptiveParamKV, overrideBadge string, onToggle func()) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d 项", len(items)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if overrideBadge != "" && onToggle != nil {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := ui.ButtonBase().Key("cb-ovr-p:" + title).Style(s.Padding(0, float32(tok.Spacing4))).Label(overrideBadge)
				b.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(overrideBadge).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
				b.OnClick(func() {
					onToggle()
				})
			}
		})
		for i := 0; i < len(items); i += cols {
			end := i + cols
			if end > len(items) {
				end = len(items)
			}
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16))).Children(func() {
				for j := i; j < end; j++ {
					it := items[j]
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(it.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(it.val).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
					})
				}
			})
		}
	})
}

// renderFramelessCalcOutputs renders calculated outputs without outer card or top/bottom hairlines;
// only the primary readout carries a 2px Accent underline.
func renderFramelessCalcOutputs(tok theme.Tokens, title, formula string, outs []adaptiveCalcOut, overrideBadge string, onToggle func()) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if overrideBadge != "" && onToggle != nil {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := ui.ButtonBase().Key("cb-ovr-c:" + title).Style(s.Padding(0, float32(tok.Spacing4))).Label(overrideBadge)
				b.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(overrideBadge).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
				b.OnClick(func() {
					onToggle()
				})
			}
		})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing16))).Children(func() {
			for _, o := range outs {
				o := o
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(o.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					sz := float32(tok.TextData)
					if o.primary {
						sz = float32(tok.TextSection)
					}
					// TODO(mygo 1.0): .FontSize(sz) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(o.val).Style(s.FontSize(sz), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
					if o.primary {
						// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(s.Fill), s.Height(2), s.Background(tok.Accent))
					}
				})
			}
		})
		if formula != "" {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(formula).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		}
	})
}

func renderPairedTimers(tok theme.Tokens, mobile bool, timers []adaptiveTimerItem) {
	renderOne := func(tm adaptiveTimerItem) {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.BorderWidth(1), s.BorderColor(tok.Border), s.Background(tok.Surface), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Size(float32(tok.Spacing24), float32(tok.Spacing24)).
				Style(s.Radius(float32(tok.PillRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.Play()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(s.TextColor(tok.Text))
			})
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tm.clock).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tm.title).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"))
		})
	}
	if mobile {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			for _, tm := range timers {
				renderOne(tm)
			}
		})
	} else {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
			for _, tm := range timers {
				renderOne(tm)
			}
		})
	}
}

func buildAdaptivePresets() []adaptiveDocPreset {
	// 1. Biofilm dual-branch (primary case study)
	bioIdx := map[string]int{
		"g_ctrl": 0, "g_hama": 1, "g_van": 2, "g_lys": 3, "g_vl": 4, "g_pos": 5, "g_blank": 6,
	}
	bioLbl := map[string]string{
		"g_ctrl": "Growth", "g_hama": "HAMA", "g_van": "HAMA + Van", "g_lys": "HAMA + Lys",
		"g_vl": "HAMA + Van + Lys", "g_pos": "死菌阳性对照", "g_blank": "空白本底",
	}
	bioShort := map[string]string{
		"g_ctrl": "Growth", "g_hama": "HAMA", "g_van": "+ Van", "g_lys": "+ Lys",
		"g_vl": "+ Van + Lys", "g_pos": "死菌阳性", "g_blank": "空白本底",
	}
	dishWells := map[string]plateui.WellState{
		"A1": {Group: "g_hama", SampleID: "HAMA-R1", Replicate: 1},
		"A2": {Group: "g_hama", SampleID: "HAMA-R2", Replicate: 2},
		"A3": {Group: "g_hama", SampleID: "HAMA-R3", Replicate: 3},
		"B1": {Group: "g_van", SampleID: "Van-R1", Replicate: 1},
		"B2": {Group: "g_van", SampleID: "Van-R2", Replicate: 2},
		"B3": {Group: "g_van", SampleID: "Van-R3", Replicate: 3},
		"C1": {Group: "g_lys", SampleID: "Lys-R1", Replicate: 1},
		"C2": {Group: "g_lys", SampleID: "Lys-R2", Replicate: 2},
		"C3": {Group: "g_lys", SampleID: "Lys-R3", Replicate: 3},
		"D1": {Group: "g_vl", SampleID: "VL-R1", Replicate: 1},
		"D2": {Group: "g_vl", SampleID: "VL-R2", Replicate: 2},
		"D3": {Group: "g_vl", SampleID: "VL-R3", Replicate: 3},
		"A4": {Group: "g_ctrl", SampleID: "Growth-R1", Replicate: 1},
		"B4": {Group: "g_ctrl", SampleID: "Growth-R2", Replicate: 2},
		"C4": {Group: "g_ctrl", SampleID: "Growth-R3", Replicate: 3},
		"A5": {Group: "g_pos", SampleID: "PosCtrl", Role: "positive_control"},
		"B5": {Group: "g_blank", SampleID: "Unstained", Role: "blank"},
	}
	plate96Wells := map[string]plateui.WellState{}
	rowGroup := map[string]string{"B": "g_ctrl", "C": "g_hama", "D": "g_van", "E": "g_lys", "F": "g_vl"}
	for rKey, gid := range rowGroup {
		for col := 2; col <= 4; col++ {
			wID := fmt.Sprintf("%s%d", rKey, col)
			plate96Wells[wID] = plateui.WellState{Group: gid, SampleID: bioLbl[gid], Replicate: col - 1}
		}
		for col := 5; col <= 7; col++ {
			wID := fmt.Sprintf("%s%d", rKey, col)
			plate96Wells[wID] = plateui.WellState{Group: "g_blank", SampleID: "培养基/材料本底", Role: "blank"}
		}
	}

	biofilm := adaptiveDocPreset{
		id:          "biofilm",
		tabLabel:    "生物膜双支路",
		eyebrow:     "Fig 3.5 / Experiment",
		title:       "HAMA / Van / Lys 生物膜评价",
		summary:     "CLSM & CV · 5 核心组 (n = 3) · 17 皿 · 30 孔 · ~58.9 h",
		plateTotals: "CLSM 17 皿 · CV 30 孔",
		groups: &adaptiveGroupDesign{
			title:         "实验分组",
			summaryLabel:  "5 核心组 · n = 3",
			factorHeaders: []string{"HAMA", "Van", "Lys"},
			rows: []adaptiveGroupRow{
				{id: "g_ctrl", name: "Growth", role: "对照", factors: []string{"—", "—", "—"}, n: "3"},
				{id: "g_hama", name: "HAMA", role: "溶剂", factors: []string{"●", "—", "—"}, n: "3"},
				{id: "g_van", name: "HAMA + Van", factors: []string{"●", "50 µg/mL", "—"}, n: "3"},
				{id: "g_lys", name: "HAMA + Lys", factors: []string{"●", "—", "1 mg/mL"}, n: "3"},
				{id: "g_vl", name: "HAMA + Van + Lys", factors: []string{"●", "50 µg/mL", "1 mg/mL"}, n: "3"},
			},
			qcNotes: []string{
				"死菌阳性对照：75% 乙醇 30 min 校验 PI",
				"未染色/培养基：CLSM 零点与 CV 本底",
			},
			idxMap:      bioIdx,
			lblMap:      bioLbl,
			legendOrder: []string{"g_ctrl", "g_hama", "g_van", "g_lys", "g_vl", "g_pos", "g_blank"},
			legendShort: bioShort,
		},
		plates: []adaptivePlateSpec{
			{id: "dish", title: "共聚焦皿分配", panelLabel: "A · 共聚焦皿", countLabel: "17 / 24", rows: 4, cols: 6, topology: "dish", wells: dishWells},
			{id: "cv96", title: "96 孔板 CV 排布", panelLabel: "B · 96 孔板 CV", countLabel: "30 / 96", rows: 8, cols: 12, topology: "plate", wells: plate96Wells},
		},
		steps: []adaptiveStepSpec{
			{
				id: "s1", num: "01", title: "菌液活化与双容器接种", shortLabel: "接种",
				duration: "30 min", scope: "A1–B5 · B2–F7",
				checks: [][]cornellSpanSeg{
					{{text: "TSB + 1% 葡萄糖重悬对数期菌液至基准 "}, {text: "0.1 AU", kind: "param"}},
					{{text: "A1–B5", kind: "plate"}, {text: "（17 只玻底皿）沿侧壁加 "}, {text: "1.5 mL", kind: "param"}, {text: "；"}, {text: "B2–F7", kind: "plate"}, {text: " 加 "}, {text: "100 μL", kind: "param"}},
				},
				paramTitle: "基准参数",
				params: []adaptiveParamKV{
					{"OD600", "0.1 AU"}, {"葡萄糖", "1 % w/v"}, {"成膜体积", "1.5 mL"},
					{"孔板体积", "100 μL"}, {"处理液体积", "1.0 mL"}, {"温度", "37 °C"},
				},
			},
			{
				id: "s2", num: "02", anchor: "T₀", title: "黏附换液与 48 h 成膜", shortLabel: "成膜 48 h",
				duration: "48 h", scope: "全部生物膜",
				checks: [][]cornellSpanSeg{
					{{text: "静置黏附 "}, {text: "2 h", kind: "timer"}, {text: " 后轻吸弃浮游菌液，补预温 TSB + 1% 葡萄糖"}},
					{{text: "24 h 沿壁换液一次；48 h 结束确认玻底均匀半透明生物膜"}},
				},
				pairedTimers: []adaptiveTimerItem{
					{clock: "02:00:00", title: "2 h 初始黏附"},
					{clock: "48:00:00", title: "48 h 成膜周期"},
				},
			},
			{
				id: "s3", num: "03", title: "浸提液制备与成熟膜加药", shortLabel: "加药 8 h",
				duration: "8 h", scope: "A1–D3 · B2–F7", singleTm: "8 h",
				warning: "严禁在生物膜表面原位 UV 固化！4 组 HAMA 凝胶须先 PBS 漂洗 24 h 再按 1 g : 10 mL 浸提。",
				checks: [][]cornellSpanSeg{
					{{text: "共聚焦皿 "}, {text: "A1–D3", kind: "plate"}, {text: " 每皿加 "}, {text: "1.0 mL", kind: "param"}, {text: " 处理液（单组总配 "}, {text: "4.32 mL", kind: "calc"}, {text: "、Van "}, {text: "21.6 μL", kind: "calc"}, {text: "）；"}, {text: "A4–C4", kind: "plate"}, {text: " 加无菌 PBS"}},
					{{text: "96 孔板实验孔与本底孔每孔加 "}, {text: "100 μL", kind: "param"}, {text: " 处理液或无菌 PBS，静置处理 8 h"}},
				},
				calcTitle:   "处理液换算",
				calcFormula: "V_tot = (N·V + n·v)·(1 + r)",
				calcOuts: []adaptiveCalcOut{
					{lbl: "单组总需求", val: "4.32 mL", primary: true},
					{lbl: "Van 母液取液", val: "21.6 μL"},
					{lbl: "Lys 母液取液", val: "43.2 μL"},
				},
			},
			{
				id: "s4", num: "04", title: "双支路终点：CLSM & CV", shortLabel: "CLSM · CV",
				duration: "55 min", scope: "A5 阳控 + 双支路",
				checks: [][]cornellSpanSeg{
					{{text: "支路 A（CLSM）："}, {text: "A5", kind: "plate"}, {text: " 75% 乙醇 30 min；其余 16 皿加 500 μL SYTO 9/PI 避光孵育 25 min"}},
					{{text: "支路 B（CV）：96 孔板甲醇固定 15 min → 0.1% 结晶紫染 30 min → 脱色测 OD590"}},
				},
				pairedTimers: []adaptiveTimerItem{
					{clock: "00:25:00", title: "避光活死双染"},
					{clock: "00:30:00", title: "结晶紫染色"},
				},
			},
		},
		freeNotes: []string{
			"联合组重点对比生物膜 Z-Stack 厚度与结晶紫净 OD590（扣除同列本底均值）趋势。",
		},
	}

	// 2. Simple Buffer Preparation (tests low-overhead short experiment)
	buffer := adaptiveDocPreset{
		id:       "buffer",
		tabLabel: "简单配液",
		eyebrow:  "SOP-BUF-01 / Reagent",
		title:    "1× PBS 缓冲液配制（500 mL）",
		summary:  "常规缓冲液 · 无分组 · 2 步 · ~15 min",
		steps: []adaptiveStepSpec{
			{
				id: "b1", num: "01", title: "母液量取与定容", shortLabel: "量取定容",
				duration: "10 min", scope: "500 mL 蓝盖瓶",
				checks: [][]cornellSpanSeg{
					{{text: "向无菌蓝盖瓶中加入超纯水 "}, {text: "450 mL", kind: "param"}, {text: " 备用"}},
					{{text: "移液量取 10× PBS 母液 "}, {text: "50 mL", kind: "calc"}, {text: " 沿瓶壁缓加并混匀"}},
					{{text: "磁力搅拌 5 min 至溶液完全均一无分层"}},
					{{text: "用超纯水补足刻度至终体积 "}, {text: "500 mL", kind: "param"}},
				},
				paramTitle: "配液参数",
				params: []adaptiveParamKV{
					{"母液倍率", "10×"}, {"目标体积", "500 mL"}, {"目标 pH", "7.40"},
				},
			},
			{
				id: "b2", num: "02", title: "pH 校核与灭菌保存", shortLabel: "pH · 灭菌",
				duration: "5 min", scope: "室温 / 4 °C",
				warning: "高压灭菌前须将瓶盖旋松半圈，冷却后再拧紧。",
				checks: [][]cornellSpanSeg{
					{{text: "三点校准 pH 计后复测工作液，确保落在 "}, {text: "7.35–7.45", kind: "param"}},
					{{text: "121 °C 湿热灭菌 20 min，贴标签标明配制日期与批号"}},
				},
				calcTitle:   "稀释核对",
				calcFormula: "V_stock = V_final / 10",
				calcOuts: []adaptiveCalcOut{
					{lbl: "10× PBS 取量", val: "50.0 mL", primary: true},
					{lbl: "超纯水补足", val: "450.0 mL"},
				},
			},
		},
		freeNotes: []string{
			"若用于细胞洗涤，灭菌后建议 0.22 μm 滤膜过膜分装至 50 mL 离心管中 4 °C 保存。",
		},
	}

	// 3. Multi-day Animal Experiment (tests longitudinal Day 0 -> Day 14 timeline)
	anIdx := map[string]int{"a_sham": 0, "a_hama": 1, "a_vl": 2}
	anLbl := map[string]string{"a_sham": "PBS 对照", "a_hama": "HAMA 空白胶", "a_vl": "HAMA + Van + Lys"}
	anWells := map[string]plateui.WellState{
		"A1": {Group: "a_sham", SampleID: "M01"}, "A2": {Group: "a_sham", SampleID: "M02"},
		"A3": {Group: "a_sham", SampleID: "M03"}, "A4": {Group: "a_sham", SampleID: "M04"},
		"B1": {Group: "a_hama", SampleID: "M05"}, "B2": {Group: "a_hama", SampleID: "M06"},
		"B3": {Group: "a_hama", SampleID: "M07"}, "B4": {Group: "a_hama", SampleID: "M08"},
		"C1": {Group: "a_vl", SampleID: "M09"}, "C2": {Group: "a_vl", SampleID: "M10"},
		"C3": {Group: "a_vl", SampleID: "M11"}, "C4": {Group: "a_vl", SampleID: "M12"},
	}
	animal := adaptiveDocPreset{
		id:       "animal",
		tabLabel: "跨天动物",
		eyebrow:  "IACUC-2026-08 / In Vivo",
		title:    "小鼠皮下植入 14 天降解与组织相容性",
		summary:  "BALB/c 雄鼠 · 3 组 (n = 4) · 12 只 · D0 → D14",
		groups: &adaptiveGroupDesign{
			title:         "动物分组",
			summaryLabel:  "3 组 · 12 只",
			factorHeaders: []string{"植入物", "周龄"},
			rows: []adaptiveGroupRow{
				{id: "a_sham", name: "PBS 对照", role: "假手术", factors: []string{"无菌 PBS", "6–8 w"}, n: "4"},
				{id: "a_hama", name: "HAMA 空白", role: "载体", factors: []string{"100 μL 胶", "6–8 w"}, n: "4"},
				{id: "a_vl", name: "HAMA + Van + Lys", factors: []string{"载药凝胶", "6–8 w"}, n: "4"},
			},
			qcNotes:     []string{"每笼独立耳标编号", "体重下降 > 15% 触发人道终点"},
			idxMap:      anIdx,
			lblMap:      anLbl,
			legendOrder: []string{"a_sham", "a_hama", "a_vl"},
			legendShort: anLbl,
		},
		plates: []adaptivePlateSpec{
			{id: "cohort", title: "动物笼位与个体编号矩阵", panelLabel: "笼位队列 (12 只)", countLabel: "12 / 12", rows: 3, cols: 4, topology: "cohort", wells: anWells},
		},
		steps: []adaptiveStepSpec{
			{
				id: "an1", num: "01", anchor: "D0", title: "麻醉备皮与背部皮下植入", shortLabel: "D0 植入",
				duration: "90 min", scope: "M01–M12",
				warning: "切口缝合后需单笼苏醒 1 h 并确认无啃咬撕裂再合笼。",
				checks: [][]cornellSpanSeg{
					{{text: "异氟烷维持麻醉（"}, {text: "1.5%–2.0%", kind: "param"}, {text: "），背部剃毛碘伏消毒"}},
					{{text: "每只背部皮下注射 "}, {text: "100 μL", kind: "param"}, {text: " 预聚液或对照组，405 nm 照射 "}, {text: "30 s", kind: "timer"}},
				},
				paramTitle: "手术参数",
				params: []adaptiveParamKV{
					{"注射体积", "100 μL"}, {"光照固化", "30 s"}, {"动物品系", "BALB/c"},
				},
			},
			{
				id: "an2", num: "02", anchor: "D3/D7", title: "体征称重与局部炎症观察", shortLabel: "D3–D7 监测",
				duration: "30 min", scope: "全部在笼",
				checks: [][]cornellSpanSeg{
					{{text: "记录第 3 天、第 7 天体重变化率与植入部位红肿/破溃评分"}},
					{{text: "微卡尺测量残留凝胶外观直径并留存标准化光照照片"}},
				},
			},
			{
				id: "an3", num: "03", anchor: "D14", title: "安乐死取材与组织固定", shortLabel: "D14 取材",
				duration: "60 min", scope: "心肝脾肺肾 + 皮肤",
				checks: [][]cornellSpanSeg{
					{{text: "CO₂ 安乐死后剥离残留水凝胶称湿重，计算 14 天降解率"}},
					{{text: "植入区皮肤及主要脏器置于 "}, {text: "4% 多聚甲醛", kind: "param"}, {text: " 固定 24 h 行 H&E 染色"}},
				},
			},
		},
		freeNotes: []string{
			"病理阅片采用盲态编号，重点统计包膜厚度与 CD68/CD206 巨噬细胞浸润比例。",
		},
	}

	// 4. Microscopy Imaging (tests parameter strip + warning + imaging workflow)
	micIdx := map[string]int{"ch_live": 0, "ch_dead": 1}
	micLbl := map[string]string{"ch_live": "SYTO 9 (活菌)", "ch_dead": "PI (死菌)"}
	microscopy := adaptiveDocPreset{
		id:       "microscopy",
		tabLabel: "显微镜检测",
		eyebrow:  "CLSM-ZSTACK / Imaging",
		title:    "生物膜活死双染共聚焦 Z-Stack 成像",
		summary:  "双通道 · 63× 油镜 · 17 皿 × 3 视野 · ~2.5 h",
		groups: &adaptiveGroupDesign{
			title:         "荧光通道",
			summaryLabel:  "2 通道顺序扫描",
			factorHeaders: []string{"激发", "发射窗口"},
			rows: []adaptiveGroupRow{
				{id: "ch_live", name: "SYTO 9", role: "活菌", factors: []string{"488 nm", "500–550"}, n: "1"},
				{id: "ch_dead", name: "PI", role: "死菌", factors: []string{"561 nm", "590–650"}, n: "1"},
			},
			qcNotes:     []string{"以 75% 乙醇死菌皿标定 PI 增益上限", "同批次全程锁定 Laser Power"},
			idxMap:      micIdx,
			lblMap:      micLbl,
			legendOrder: []string{"ch_live", "ch_dead"},
			legendShort: micLbl,
		},
		steps: []adaptiveStepSpec{
			{
				id: "m1", num: "01", title: "物镜校准与光学参数锁定", shortLabel: "参数锁定",
				duration: "20 min", scope: "A5 阳控 + B5 本底",
				checks: [][]cornellSpanSeg{
					{{text: "63× 油镜滴加香柏油，先用 "}, {text: "A5", kind: "plate"}, {text: " 阳控皿调节 561 nm 增益避免过曝"}},
					{{text: "锁定分辨率 "}, {text: "1024×1024", kind: "param"}, {text: "、Z 步距 "}, {text: "1.0 μm", kind: "param"}, {text: " 后不再改动所有样本参数"}},
				},
				paramTitle: "采集参数",
				params: []adaptiveParamKV{
					{"物镜", "63× Oil"}, {"分辨率", "1024×1024"}, {"Z 步距", "1.0 μm"},
					{"针孔", "1.0 AU"}, {"帧平均", "2×"}, {"扫描模式", "顺序"},
				},
			},
			{
				id: "m2", num: "02", title: "避光三视野 Z-Stack 采集", shortLabel: "Z-Stack 采集",
				duration: "110 min", scope: "17 皿 × 3 ROI",
				warning: "严禁反复在同一视野预扫对焦，防止 SYTO 9 光漂白导致活菌荧光低估。",
				checks: [][]cornellSpanSeg{
					{{text: "每皿随机选取中心与边缘共 3 个视野，从玻底至膜顶逐层扫描"}},
					{{text: "保存原始 .lif/.czi 与 3D 重建最大投影快照"}},
				},
			},
			{
				id: "m3", num: "03", title: "定量导出与厚度统计", shortLabel: "定量分析",
				duration: "20 min", scope: "ImageJ / Imaris",
				checks: [][]cornellSpanSeg{
					{{text: "统一阈值提取 Green/Red 荧光体积比及平均生物膜厚度（μm）"}},
				},
			},
		},
		freeNotes: []string{
			"原始图像按 组别_皿号_ROI 命名归档，导出 CSV 时保留每层 z-profile 以便复核。",
		},
	}

	// 5. Materials Synthesis (tests formula calc + UV safety + precursor table)
	matIdx := map[string]int{"m_hama": 0, "m_dn": 1}
	matLbl := map[string]string{"m_hama": "单网络 HAMA", "m_dn": "HAMA/GelMA 双网络"}
	materials := adaptiveDocPreset{
		id:       "materials",
		tabLabel: "材料制备",
		eyebrow:  "MAT-SYN-04 / Hydrogel",
		title:    "HAMA / GelMA 光交联双网络水凝胶制备",
		summary:  "2 配方 · LAP 0.25% w/v · 405 nm 交联 · ~3.5 h",
		groups: &adaptiveGroupDesign{
			title:         "前驱体配方",
			summaryLabel:  "2 组配方 · 5 mL",
			factorHeaders: []string{"HAMA", "GelMA"},
			rows: []adaptiveGroupRow{
				{id: "m_hama", name: "单网络对照", role: "对照", factors: []string{"2.0% w/v", "—"}, n: "5"},
				{id: "m_dn", name: "双网络水凝胶", factors: []string{"2.0% w/v", "5.0% w/v"}, n: "5"},
			},
			qcNotes:     []string{"避光 37 °C 水浴完全溶解", "离心脱泡 3000 rpm × 3 min"},
			idxMap:      matIdx,
			lblMap:      matLbl,
			legendOrder: []string{"m_hama", "m_dn"},
			legendShort: matLbl,
		},
		steps: []adaptiveStepSpec{
			{
				id: "mt1", num: "01", title: "光引发剂溶解与前驱液脱泡", shortLabel: "溶解脱泡",
				duration: "45 min", scope: "避光棕色瓶",
				checks: [][]cornellSpanSeg{
					{{text: "PBS 配制 "}, {text: "0.25% w/v", kind: "param"}, {text: " LAP 工作液，37 °C 避光水浴溶解 15 min"}},
					{{text: "加入冻干 HAMA 与 GelMA 涡旋溶解后 3000 rpm 离心去除微气泡"}},
				},
			},
			{
				id: "mt2", num: "02", title: "模具灌注与 405 nm 光交联", shortLabel: "光交联",
				duration: "10 min", scope: "PDMS 圆盘模具", singleTm: "45 s",
				warning: "佩戴 405 nm 护目镜；每批灌注前校准光强至 20 mW/cm²。",
				checks: [][]cornellSpanSeg{
					{{text: "向直径 8 mm × 高 2 mm PDMS 模具注入前驱液 "}, {text: "100 μL", kind: "param"}},
					{{text: "405 nm 光源垂直距离 3 cm 照射 "}, {text: "45 s", kind: "timer"}, {text: " 形成完整弹性水凝胶"}},
				},
				calcTitle:   "单批次投料",
				calcFormula: "m = C(w/v) × V",
				calcOuts: []adaptiveCalcOut{
					{lbl: "GelMA 称量", val: "250 mg", primary: true},
					{lbl: "HAMA 称量", val: "100 mg"},
					{lbl: "LAP 称量", val: "12.5 mg"},
				},
			},
			{
				id: "mt3", num: "03", title: "PBS 平衡溶胀与压缩测试前处理", shortLabel: "平衡溶胀",
				duration: "2.5 h", scope: "24 孔板 · 37 °C",
				checks: [][]cornellSpanSeg{
					{{text: "脱模后置于无菌 PBS 中 37 °C 溶胀平衡 2 h，随后测定溶胀率与压缩模量"}},
				},
			},
		},
		freeNotes: []string{
			"记录脱模后的实际圆盘直径与厚度，用于压缩应力-应变曲线截面积归一化。",
		},
	}

	return []adaptiveDocPreset{biofilm, buffer, animal, microscopy, materials}
}
