package shell

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"
	"github.com/oneo-me/onevra/source/shells/sidebar"

	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

func (s *Shell) ensureRightDrawerDefaults() {
	if s.RightTab < 0 || s.RightTab > 2 {
		s.RightTab = 0
	}
	if !s.RightCalc.Initialized {
		s.RightCalc.Initialized = true
		if strings.TrimSpace(s.RightCalc.StockUnit) == "" {
			s.RightCalc.StockUnit = "µg/mL"
		}
		if strings.TrimSpace(s.RightCalc.TargetUnit) == "" {
			s.RightCalc.TargetUnit = "ng/mL"
		}
		if strings.TrimSpace(s.RightCalc.VolUnit) == "" {
			s.RightCalc.VolUnit = "mL"
		}
		if strings.TrimSpace(s.RightCalc.MolarTargetUnit) == "" {
			s.RightCalc.MolarTargetUnit = "mM"
		}
		if strings.TrimSpace(s.RightCalc.MolarVolUnit) == "" {
			s.RightCalc.MolarVolUnit = "mL"
		}
	}
	// Normalize legacy ASCII micro symbols cleanly across both isolated modes.
	s.RightCalc.StockUnit = normalizeQuickUnitDisplay(s.RightCalc.StockUnit)
	s.RightCalc.TargetUnit = normalizeQuickUnitDisplay(s.RightCalc.TargetUnit)
	s.RightCalc.VolUnit = normalizeQuickVolUnit(s.RightCalc.VolUnit)
	s.RightCalc.MolarTargetUnit = normalizeQuickUnitDisplay(s.RightCalc.MolarTargetUnit)
	s.RightCalc.MolarVolUnit = normalizeQuickVolUnit(s.RightCalc.MolarVolUnit)

	if !s.BenchTimer.Initialized {
		s.BenchTimer = BenchTimerState{
			Initialized:  true,
			PresetMin:    15,
			CustomMin:    "15",
			TotalSec:     15 * 60,
			RemainingSec: 15 * 60,
		}
	}
}

type drawerContextKind uint8

const (
	drawerCtxDocument drawerContextKind = iota
	drawerCtxCalendar
	drawerCtxPantry
)

func (s *Shell) activeDrawerContext() drawerContextKind {
	tab := s.ActiveTab()
	if tab != nil {
		switch tab.Kind {
		case TabCalendar:
			return drawerCtxCalendar
		case TabPantry:
			return drawerCtxPantry
		case TabFile:
			return drawerCtxDocument
		}
	}
	if s.Page == Tools {
		return drawerCtxPantry
	}
	if s.Page == Project {
		return drawerCtxCalendar
	}
	return drawerCtxDocument
}

type rightDrawerTabSpec struct {
	short string
	title string
	icon  *ui.SVG
}

func (s *Shell) drawerTabSpecsForContext(ctx drawerContextKind) []rightDrawerTabSpec {
	switch ctx {
	case drawerCtxCalendar:
		return []rightDrawerTabSpec{
			{short: "日程概览", title: "日程概览", icon: lucide.CalendarDays()},
			{short: "速算计时", title: "速算与计时", icon: lucide.Calculator()},
		}
	case drawerCtxPantry:
		return []rightDrawerTabSpec{
			{short: "库存概览", title: "试剂库存概览", icon: lucide.Package()},
			{short: "速算计时", title: "速算与计时", icon: lucide.Calculator()},
		}
	default:
		return []rightDrawerTabSpec{
			{short: "大纲", title: "步骤大纲", icon: lucide.ListTree()},
			{short: "速算计时", title: "速算与计时", icon: lucide.Calculator()},
			{short: "关联体检", title: "关联与诊断", icon: lucide.Link2()},
		}
	}
}

func (s *Shell) drawerTabsForContext(ctx drawerContextKind) (shortLabels, fullTitles []string) {
	specs := s.drawerTabSpecsForContext(ctx)
	shortLabels = make([]string, len(specs))
	fullTitles = make([]string, len(specs))
	for i, sp := range specs {
		shortLabels[i] = sp.short
		fullTitles[i] = sp.title
	}
	return shortLabels, fullTitles
}

func (s *Shell) rightDrawerHeader() {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	s.ensureRightDrawerDefaults()
	ctx := s.activeDrawerContext()
	_, titles := s.drawerTabsForContext(ctx)
	idx := s.RightTab
	if idx < 0 || idx >= len(titles) {
		idx = 0
	}
	components.Text(titles[idx]).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
}

func (s *Shell) rightDrawer() {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	s.ensureRightDrawerDefaults()
	ctx := s.activeDrawerContext()
	shortLabels, ariaLabels := s.drawerTabsForContext(ctx)
	if s.RightTab >= len(shortLabels) {
		s.RightTab = 0
	}

	var topInset float32
	if s.window != nil && !s.IsMobileLayout() {
		topInset = sidebar.HeaderHeight()
	}

	// TODO(mygo 1.0): .Padding(topInset) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	drawerCol := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(topInset, 0, 0, 0))
	// TODO(mygo 1.0): c.Vibrancy() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	if !c.Vibrancy() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		drawerCol.Background(tok.Surface.Alpha(0.92))
	}
	drawerCol.Children(func() {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			tabTrack := ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing4)), style.Align(style.Center))
			theme.ApplyRecessedWell(tabTrack, tok)
			tabTrack.Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for idx, lbl := range shortLabels {
					idx, lbl := idx, lbl
					active := s.RightTab == idx
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(tok.InnerControlRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					btn := ui.ButtonBase().Key(fmt.Sprintf("rd-tab-%d-%d", ctx, idx)).
						Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Radius(tok.InnerControlRadius(tok.Spacing4))).Label(ariaLabels[idx])
					fg := tok.TextMuted
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if active {
						// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						btn.Background(tok.Surface).Border(1, tok.BorderSubtle)
						fg = tok.Text
					} else if btn.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						btn.Background(tok.GhostHover)
						fg = tok.Text
					}
					btn.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(lbl).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"))
					})
					// TODO(mygo 1.0): this handler changes s.RightTab, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					btn.OnClick(func() {
						s.RightTab = idx
					})
				}
			})
		})
		// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
		s.rightDrawerBodyOnly(tok)
	})
}

func (s *Shell) rightDrawerBodyOnly(tok theme.Tokens) {
	s.ensureRightDrawerDefaults()
	ctx := s.activeDrawerContext()
	specs := s.drawerTabSpecsForContext(ctx)
	if s.RightTab >= len(specs) {
		s.RightTab = 0
	}
	ui.ScrollView().Key("rd-body-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8))).Children(func() {
			switch ctx {
			case drawerCtxCalendar:
				if s.RightTab == 0 {
					s.renderDrawerCalendarSummary(tok)
				} else {
					s.renderDrawerTimerAndCalc(tok)
				}
			case drawerCtxPantry:
				if s.RightTab == 0 {
					s.renderDrawerPantrySummary(tok)
				} else {
					s.renderDrawerTimerAndCalc(tok)
				}
			default:
				switch s.RightTab {
				case 0:
					s.renderDrawerOutline(tok)
				case 1:
					s.renderDrawerTimerAndCalc(tok)
				case 2:
					s.renderDrawerLinksAndDiagnostics(tok)
				}
			}
		})
	})
}

// UI-14: Calendar-specific context panel inside the right companion drawer.
func (s *Shell) renderDrawerCalendarSummary(tok theme.Tokens) {
	selDate := s.ensureSelectedDate()
	todayYMD := s.resolvedToday().Format("2006-01-02")

	var dayExps []ExperimentItem
	var upcoming []ExperimentItem
	var draftCnt, readyCnt, activeCnt, doneCnt int
	for _, exp := range s.Experiments {
		switch exp.Stage {
		case StageReady:
			readyCnt++
		case StageInProgress:
			activeCnt++
		case StageCompleted:
			doneCnt++
		default:
			draftCnt++
		}
		if exp.Date == selDate {
			dayExps = append(dayExps, exp)
		}
		if exp.Date >= todayYMD {
			upcoming = append(upcoming, exp)
		}
	}
	sort.Slice(upcoming, func(i, j int) bool {
		if upcoming[i].Date != upcoming[j].Date {
			return upcoming[i].Date < upcoming[j].Date
		}
		return upcoming[i].Title < upcoming[j].Title
	})

	// Stage overview card
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			components.Text("实验排期统计").FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text)
			ui.Spacer()
			components.Badge(fmt.Sprintf("共 %d 项", len(s.Experiments))).ContentTransition(theme.NumericRoll(false))
		})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			renderDrawerStatTile(tok, "进行中", fmt.Sprintf("%d", activeCnt), tok.Accent)
			renderDrawerStatTile(tok, "待执行", fmt.Sprintf("%d", readyCnt+draftCnt), tok.Warning)
			renderDrawerStatTile(tok, "已完成", fmt.Sprintf("%d", doneCnt), tok.Success)
		})
	})

	// Selected date agenda card
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			components.Text("选中日期 · " + selDate).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).FontFeatures("tnum")
			ui.Spacer()
			if s.OnCreateForDate != nil || s.OnCreate != nil {
				if components.Button("+ 新建", components.ButtonGhost).Clicked() {
					s.triggerCreateForDate(selDate)
				}
			}
		})
		if len(dayExps) == 0 {
			components.Text("当天暂无排期实验，可双击日历格或点右上角新建。").
				FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
		} else {
			for _, exp := range dayExps {
				exp := exp
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				btn := ui.ButtonBase().Key("rd-cal-day-"+exp.ID).Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated)).Label(exp.Title)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if btn.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					btn.Background(tok.SelectedRow)
				}
				btn.Children(func() {
					components.Text(exp.Title).FontSize(float32(tok.TextData)).TextColor(tok.Text).SingleLine().Ellipsis("…")
				})
				btn.OnClick(func() {
					s.openExperiment(exp)
				})
			}
		}
	})

	// Upcoming schedule list
	if len(upcoming) > 0 {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			components.Text("近期排期").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
			limit := len(upcoming)
			if limit > 6 {
				limit = 6
			}
			for _, exp := range upcoming[:limit] {
				exp := exp
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				row := ui.ButtonBase().Key("rd-cal-up-"+exp.ID).Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius))).Label(exp.Title)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if row.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Background(tok.Text.Alpha(0.04))
				}
				row.Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						dateShort := exp.Date
						if len(dateShort) >= 5 {
							dateShort = dateShort[5:]
						}
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(dateShort).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.NoShrink(true))
						components.Text(exp.Title).FontSize(float32(tok.TextData)).TextColor(tok.Text).
							SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					})
				})
				row.OnClick(func() {
					s.openExperiment(exp)
				})
			}
		})
	}

	// Upcoming 7-day Reagent & Vivarium schedule alerts & harvests
	upSum := schedule.SummarizeUpcoming(s.CalendarEvents, todayYMD, 7)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(upSum.NextEvents) > 0 {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.FlaskConical()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.Accent))
				components.Text("未来 7 天试剂与动物节点").FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).Grow(1).MinWidth(0)
				kit.Badge(fmt.Sprintf("%d 项", len(upSum.NextEvents)), components.BadgeOptions{Tone: components.BadgeAccent})
			})
			for i, ev := range upSum.NextEvents {
				ev := ev
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				row := ui.ButtonBase().Key(fmt.Sprintf("rd-dom-%d-%s", i, ev.ID)).Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated)).Label(ev.Title)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if row.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Background(tok.SelectedRow)
				}
				row.Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						dtCol := tok.Accent
						if ev.Severity == schedule.SeverityDanger {
							dtCol = tok.Danger
						} else if ev.Severity == schedule.SeverityWarning {
							dtCol = tok.Warning
						}
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(dtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(ev.DateYMD).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(dtCol), style.NoShrink(true))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(ev.Title).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
					})
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if row.Clicked() && s.OnOpenScheduleEvent != nil {
					s.OnOpenScheduleEvent(ev)
				}
			}
		})
	}
}

// UI-14: Pantry-specific context panel inside the right companion drawer.
func (s *Shell) renderDrawerPantrySummary(tok theme.Tokens) {
	var lowItems []QuickPantryItem
	var expItems []QuickPantryItem
	var okCnt int
	for _, it := range s.PantryItems {
		switch strings.ToLower(strings.TrimSpace(it.Status)) {
		case "exhausted", "low", "empty", "out":
			lowItems = append(lowItems, it)
		case "expired", "near_expiry", "expiring":
			expItems = append(expItems, it)
		default:
			okCnt++
		}
	}

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			components.Text("试剂耗材健康度").FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text)
			ui.Spacer()
			components.Badge(fmt.Sprintf("%d 项", len(s.PantryItems))).ContentTransition(theme.NumericRoll(false))
		})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			renderDrawerStatTile(tok, "充足", fmt.Sprintf("%d", okCnt), tok.Success)
			renderDrawerStatTile(tok, "偏低", fmt.Sprintf("%d", len(lowItems)), tok.Warning)
			renderDrawerStatTile(tok, "效期预警", fmt.Sprintf("%d", len(expItems)), tok.Danger)
		})
	})

	if s.RenderPantryInspector != nil {
		s.RenderPantryInspector(tok)
	}

	if len(lowItems) == 0 && len(expItems) == 0 {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .TextColor(tok.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.CircleCheck()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Success))
			components.Text("当前试剂库存充足，暂无低库存或过期预警。").
				FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).Grow(1).MinWidth(0)
		})
		return
	}

	if len(expItems) > 0 {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			components.Text("效期预警").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Danger)
			for i, it := range expItems {
				renderDrawerPantryAlertRow(tok, fmt.Sprintf("rd-pexp-%d", i), it, tok.Danger)
			}
		})
	}
	if len(lowItems) > 0 {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			components.Text("低库存补货清单").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Warning)
			for i, it := range lowItems {
				renderDrawerPantryAlertRow(tok, fmt.Sprintf("rd-plow-%d", i), it, tok.Warning)
			}
		})
	}
}

func renderDrawerStatTile(tok theme.Tokens, label, val string, accent style.Color) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing8)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated), style.Align(style.Center), style.Gap(2)).Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(val).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(accent), style.FontFeatures("tnum"), style.SingleLine(true)).ContentTransition(theme.NumericRoll(false))
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
	})
}

func renderDrawerPantryAlertRow(tok theme.Tokens, key string, it QuickPantryItem, tone style.Color) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tone.Alpha(0.32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key(key).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tone.Alpha(0.32)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			components.Text(it.Name).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).SingleLine().Ellipsis("…")
			meta := firstNonEmptyStr(it.Location, it.LotNumber)
			if it.ExpiresOn != "" {
				if meta != "" {
					meta += " · 效期 " + it.ExpiresOn
				} else {
					meta = "效期 " + it.ExpiresOn
				}
			}
			if meta != "" {
				components.Text(meta).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine().Ellipsis("…")
			}
		})
	})
}

func (s *Shell) renderDrawerOutline(tok theme.Tokens) {
	if len(s.OutlineSteps) == 0 {
		components.Text("打开实验文件后，此处显示文档大纲与步骤以便点击跳转。").
			FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
		return
	}
	// Compact segmented filter: [ 全部 | 仅步骤 ] + visible step count
	hasSteps := false
	hasHeadings := false
	visibleCount := 0
	for _, it := range s.OutlineSteps {
		if it.IsStep {
			hasSteps = true
		} else {
			hasHeadings = true
		}
		if !s.OutlineOnlySteps || it.IsStep {
			visibleCount++
		}
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, float32(tok.Spacing8), 0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		if hasSteps && hasHeadings {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			fltTrack := ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(2))
			theme.ApplyRecessedWell(fltTrack, tok)
			fltTrack.Children(func() {
				for idx, lbl := range []string{"全部", "仅步骤"} {
					idx, lbl := idx, lbl
					active := (idx == 1) == s.OutlineOnlySteps
					// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(tok.InnerControlRadius(tok.Spacing4 / 2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					pill := ui.ButtonBase().Key(fmt.Sprintf("rd-ol-flt-%d", idx)).
						Style(style.Height(float32(tok.Spacing24)), style.Padding(0, float32(tok.Spacing8)), style.Align(style.Center), style.Radius(tok.InnerControlRadius(tok.Spacing4/2))).Label("大纲筛选：" + lbl)
					fg := tok.TextMuted
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if active {
						// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						pill.Background(tok.Surface).Border(1, tok.BorderSubtle)
						fg = tok.Text
					} else if pill.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						pill.Background(tok.GhostHover)
						fg = tok.Text
					}
					pill.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
					})
					// TODO(mygo 1.0): this handler changes s.OutlineOnlySteps, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					pill.OnClick(func() {
						s.OutlineOnlySteps = idx == 1
					})
				}
			})
		}
		ui.Spacer()
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%d 项", visibleCount).Key("rd-ol-count").
			Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true)).ContentTransition(theme.NumericRoll(false))
	})

	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, item := range s.OutlineSteps {
		item := item
		if s.OutlineOnlySteps && !item.IsStep {
			continue
		}
		depth := item.Depth
		if s.OutlineOnlySteps {
			depth = item.StepDepth
		}
		fg := tok.TextMuted
		if item.Active {
			fg = tok.Accent
		} else if !item.IsStep && depth == 0 {
			fg = tok.Text
		} else if item.IsStep && item.StepDepth == 0 {
			fg = tok.Text
		}
		leftPad := float32(tok.Spacing8) + float32(min(depth, 4))*float32(tok.Spacing12)
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 1.25) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		btn := ui.ButtonBase().Key("rd-step-"+item.ID).Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(float32(tok.Spacing4)*1.25, float32(tok.Spacing8), float32(tok.Spacing4)*1.25, leftPad), style.Radius(float32(tok.ControlRadius))).Label("跳至 " + item.Title)
		bg := style.Transparent
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if item.Active {
			bg = tok.AccentSoftBg
		} else if btn.Hovered() {
			bg = tok.Text.Alpha(0.045)
			fg = tok.Text
		}
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		btn.Background(btn.AnimateColor("rd-bg", bg, theme.MotionMicroFade))
		theme.ApplyTactilePress(btn)
		btn.Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				if item.IsStep {
					if item.StepDepth == 0 {
						// TODO(mygo 1.0): .Height(float32(tok.Spacing16) + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 1.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Height(float32(tok.Spacing16)+2), style.Padding(0, float32(tok.Spacing4)*1.2), style.Align(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.28)), style.NoShrink(true)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(item.Number).Style(style.FontSize(float32(tok.TextMeta)-1), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
						})
					} else {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(item.Number).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
					}
				} else if item.Active {
					// TODO(mygo 1.0): .Height(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(2), style.Height(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Accent))
				}
				titleTxt := components.Text(item.Title).FontSize(float32(tok.TextData)).TextColor(fg).
					SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if !item.IsStep && depth == 0 {
					titleTxt.Bold()
				}
				if item.Meta != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(item.Meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true)).ContentTransition(theme.NumericRoll(false))
				}
			})
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if btn.Clicked() && s.OnSelectOutlineStep != nil {
			s.OnSelectOutlineStep(item.ID)
		}
	}
}

func (s *Shell) renderDrawerTimerAndCalc(tok theme.Tokens) {
	// Top: Quick calculator (C1V1 dilution / Molar weighing toggle)
	s.renderDrawerQuickCalc(tok)

	// Bottom: Always-visible lightweight standalone countdown timer
	ui.Divider()
	s.renderDrawerBenchTimer(tok)

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(s.VaultTimers) > 0 {
		ui.Divider()
		components.Text("Vault 全局计时器").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
		now := time.Now()
		for _, vt := range s.VaultTimers {
			vt := vt
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Accent.Alpha(.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("rd-vt-"+vt.RelPath+"-"+vt.TimerID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(.25)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.Timer()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Accent))
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					components.Text(fmt.Sprintf("%s · %s", firstNonEmptyStr(vt.DocTitle, vt.RelPath), vt.Title)).
						FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Text).SingleLine().Ellipsis("…")
					components.Text(formatVaultTimerClock(vt, now)).
						FontSize(float32(tok.TextMeta)).TextColor(tok.Accent).FontFeatures("tnum").
						ContentTransition(theme.NumericRoll(vt.Mode == "countdown"))
				})
				if components.Button("打开", components.ButtonGhost).Clicked() {
					if s.OnOpenIntent != nil {
						s.dispatchOpenIntent(OpenExperimentIntent{
							FilePath: vt.RelPath,
							Title:    firstNonEmptyStr(vt.DocTitle, vt.RelPath),
							StepID:   vt.StepID,
							Mode:     OpenModeLab,
						})
					} else if s.OnOpenSearchHit != nil {
						s.OnOpenSearchHit(vt.RelPath, "")
					}
				}
			})
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(s.ActiveTimers) > 0 {
		ui.Divider()
		components.Text("运行中计时器").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
		for _, tm := range s.ActiveTimers {
			tm := tm
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Accent.Alpha(.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("rd-tm-"+tm.TimerID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(.25)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.Timer()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Accent))
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					components.Text(tm.RunTitle).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Text).SingleLine().Ellipsis("…")
					components.Text(formatTimerClock(tm)).FontSize(float32(tok.TextMeta)).TextColor(tok.Accent).
						FontFeatures("tnum").ContentTransition(theme.NumericRoll(tm.RemainingS != nil))
				})
				if s.OnTimerSelect != nil && components.Button("跳转", components.ButtonGhost).Clicked() {
					s.OnTimerSelect(tm.RunID)
				}
			})
		}
	}
}

func formatBenchCountdown(sec int) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	ss := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, ss)
	}
	return fmt.Sprintf("%02d:%02d", m, ss)
}

func (s *Shell) renderDrawerBenchTimer(tok theme.Tokens) {
	bt := &s.BenchTimer
	if bt.Running {
		elapsed := int(time.Since(bt.StartedAt).Seconds())
		rem := bt.BaseRemSec - elapsed
		if rem <= 0 {
			bt.RemainingSec = 0
			bt.Running = false
		} else {
			bt.RemainingSec = rem
			if !bt.tickQueued {
				bt.tickQueued = true
				time.AfterFunc(500*time.Millisecond, func() {
					s.BenchTimer.tickQueued = false
					s.Invalidate()
				})
			}
		}
	}

	applyMinutes := func(mins float64, preset int) {
		secs := int(math.Round(mins * 60))
		if secs < 1 {
			secs = 1
		}
		bt.PresetMin = preset
		bt.TotalSec = secs
		bt.RemainingSec = secs
		bt.BaseRemSec = secs
		bt.Running = false
	}

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("rd-bench-timer").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.Timer()).Size(float32(tok.Spacing12)+2, float32(tok.Spacing12)+2).Style(style.TextColor(tok.Accent))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("快捷倒计时").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
			ui.Spacer()
			statusLbl := "就绪"
			statusColor := tok.TextMuted
			if bt.Running {
				statusLbl = "计时中"
				statusColor = tok.Accent
			} else if bt.TotalSec > 0 && bt.RemainingSec == 0 {
				statusLbl = "时间到"
				statusColor = tok.Warning
			}
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(statusColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(statusLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(statusColor), style.SingleLine(true))
		})

		// Presets row: 5m / 15m / 30m / 60m
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		presetTrack := ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing4)), style.Align(style.Center))
		theme.ApplyRecessedWell(presetTrack, tok)
		presetTrack.Children(func() {
			for _, m := range []int{5, 15, 30, 60} {
				m := m
				active := bt.PresetMin == m
				lbl := fmt.Sprintf("%d分", m)
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(tok.InnerControlRadius(tok.Spacing4 / 2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				btn := ui.ButtonBase().Key(fmt.Sprintf("rd-bt-preset-%d", m)).
					Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Radius(tok.InnerControlRadius(tok.Spacing4/2))).Label(lbl)
				fg := tok.TextMuted
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if active {
					// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					btn.Background(tok.Surface).Border(1, tok.BorderSubtle)
					fg = tok.Text
				} else if btn.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					btn.Background(tok.GhostHover)
					fg = tok.Text
				}
				btn.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
				})
				// TODO(mygo 1.0): this handler changes bt.CustomMin, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				btn.OnClick(func() {
					bt.CustomMin = strconv.Itoa(m)
					applyMinutes(float64(m), m)
				})
			}
		})

		// Custom minutes input + apply
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("分钟").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
			ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				tb := components.TextBox(&bt.CustomMin, components.TextBoxOptions{}).
					Placeholder("输入分钟数").FontFeatures("tnum")
				if tb.Submitted() {
					if v, err := strconv.ParseFloat(strings.TrimSpace(bt.CustomMin), 64); err == nil && v > 0 {
						applyMinutes(v, 0)
					}
				}
			})
			if components.Button("设定", components.ButtonSecondary).Clicked() {
				if v, err := strconv.ParseFloat(strings.TrimSpace(bt.CustomMin), 64); err == nil && v > 0 {
					applyMinutes(v, 0)
				}
			}
		})

		// Countdown readout + Start/Pause/Reset
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		timerWell := ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
		theme.ApplyRecessedWell(timerWell, tok)
		timerWell.Children(func() {
			clockColor := tok.Text
			if bt.Running {
				clockColor = tok.Accent
			} else if bt.TotalSec > 0 && bt.RemainingSec == 0 {
				clockColor = tok.Warning
			}
			// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(clockColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(formatBenchCountdown(bt.RemainingSec)).Key("rd-bt-clock").
				Style(style.FontSize(float32(tok.TextPage)), style.FontWeight(style.Bold), style.TextColor(clockColor), style.FontFeatures("tnum")).
				ContentTransition(theme.NumericRoll(true))
			ui.Spacer()
			if bt.Running {
				if components.Button("暂停", components.ButtonSecondary).Clicked() {
					bt.Running = false
				}
			} else {
				if components.Button("开始", components.ButtonPrimary).Clicked() {
					if bt.RemainingSec <= 0 {
						bt.RemainingSec = bt.TotalSec
					}
					if bt.RemainingSec <= 0 {
						bt.TotalSec = 15 * 60
						bt.RemainingSec = 15 * 60
					}
					bt.BaseRemSec = bt.RemainingSec
					bt.StartedAt = time.Now()
					bt.Running = true
				}
			}
			if components.Button("重置", components.ButtonGhost).Clicked() {
				bt.Running = false
				bt.RemainingSec = bt.TotalSec
				bt.BaseRemSec = bt.TotalSec
			}
		})
	})
}

func formatVaultTimerClock(vt vault.VaultTimerEntry, now time.Time) string {
	elapsed := vt.ElapsedSec
	if vt.Status == "running" && vt.StartedAt != "" {
		if started, err := time.Parse(time.RFC3339, vt.StartedAt); err == nil {
			if delta := int(now.Sub(started).Seconds()); delta > elapsed {
				elapsed = delta
			}
		}
	}
	if elapsed < 0 {
		elapsed = 0
	}
	formatSec := func(sec int) string {
		h := sec / 3600
		m := (sec % 3600) / 60
		s := sec % 60
		if h > 0 {
			return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
		}
		return fmt.Sprintf("%02d:%02d", m, s)
	}
	stateLbl := "暂停"
	if vt.Status == "running" {
		stateLbl = "进行中"
	}
	if vt.Mode == "countdown" && vt.PlannedSec > 0 {
		rem := vt.PlannedSec - elapsed
		if rem < 0 {
			rem = 0
		}
		return fmt.Sprintf("%s · 剩余 %s", stateLbl, formatSec(rem))
	}
	return fmt.Sprintf("%s · 已用 %s", stateLbl, formatSec(elapsed))
}

func (s *Shell) renderDrawerLinksAndDiagnostics(tok theme.Tokens) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		// 1. 方案体检（始终紧凑：无异常仅一行绿标，不堆砌废话）
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			components.Text("方案体检").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
			ui.Spacer()
			if len(s.CurrentDiagnostics) > 0 {
				components.Badge(fmt.Sprintf("%d", len(s.CurrentDiagnostics)))
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(s.CurrentDiagnostics) == 0 {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.CircleCheck()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Success))
				components.Text("结构与试剂状态正常").FontSize(float32(tok.TextMeta)).TextColor(tok.Success)
			})
		} else {
			for i, diag := range s.CurrentDiagnostics {
				diag := diag
				sevLbl := "建议"
				sevCol := tok.Accent
				switch diag.Severity {
				case "blocking":
					sevLbl = "阻断"
					sevCol = tok.Danger
				case "needs_confirmation":
					sevLbl = "待确认"
					sevCol = tok.Warning
				}
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(sevCol.Alpha(0.32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Key(fmt.Sprintf("rd-diag-%d-%s", i, diag.Code)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(sevCol.Alpha(0.32)), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(sevCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Size(6, 6).Style(style.Radius(float32(tok.PillRadius)), style.Background(sevCol))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(sevCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(sevLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(sevCol))
						ui.Spacer()
						if diag.PantryItemID != "" && s.OnLocatePantry != nil {
							if components.Button("查看储藏室", components.ButtonGhost).Clicked() {
								s.OnLocatePantry(diag.PantryItemID)
							}
						}
					})
					components.Text(diag.Message).FontSize(float32(tok.TextData)).TextColor(tok.Text)
				})
			}
		}

		// 2. 关联试剂（仅在正文识别到储藏室试剂时轻盈展示）
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(s.CurrentMatchedReagents) > 0 {
			ui.Divider()
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				components.Text("关联试剂").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
				ui.Spacer()
				components.Badge(fmt.Sprintf("%d", len(s.CurrentMatchedReagents)))
			})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
				for i, rg := range s.CurrentMatchedReagents {
					rg := rg
					bg := tok.Elevated
					bd := tok.Border
					fg := tok.Text
					tag := rg.Location
					switch rg.Status {
					case "expired":
						bg = tok.Danger.Alpha(0.08)
						bd = tok.Danger.Alpha(0.38)
						fg = tok.Danger
						tag = "已过期"
					case "exhausted":
						bg = tok.Warning.Alpha(0.10)
						bd = tok.Warning.Alpha(0.38)
						fg = tok.WarningText
						tag = "已用尽"
					case "near_expiry":
						bg = tok.Warning.Alpha(0.10)
						bd = tok.Warning.Alpha(0.38)
						fg = tok.WarningText
						tag = "临期"
					}
					label := rg.Name
					if tag != "" {
						label += " · " + tag
					}
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(bd) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					chip := ui.ButtonBase().Key(fmt.Sprintf("rd-reag-%d-%s", i, rg.ID)).
						Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(bd)).
						Label(rg.Name)
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if chip.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						chip.Background(tok.AccentSoftBg)
					}
					chip.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(fg), style.SingleLine(true))
					})
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					if chip.Clicked() && s.OnLocatePantry != nil {
						s.OnLocatePantry(rg.ID)
					}
				}
			})
		}

		// 3. 可转交互组件（仅在当前文档仍有未结构化动作句时显示）
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(s.CurrentDocSuggestions) > 0 {
			ui.Divider()
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				components.Text("可转交互组件").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
				ui.Spacer()
				components.Badge(fmt.Sprintf("%d", len(s.CurrentDocSuggestions)))
			})
			limit := len(s.CurrentDocSuggestions)
			if !s.drawerExpandAllSugs && limit > 6 {
				limit = 6
			}
			for i := 0; i < limit; i++ {
				sug := s.CurrentDocSuggestions[i]
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key(fmt.Sprintf("rd-sug-%d-%d", i, sug.ByteOffset)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(sug.KindLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true), style.Ellipsis("…"))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(firstNonEmptyStr(sug.Summary, sug.OriginalLine)).
							Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
					})
					if s.OnApplyDocSuggestion != nil && components.Button("插入", components.ButtonSecondary).Shrink(0).Clicked() {
						s.OnApplyDocSuggestion(sug)
					}
				})
			}
			if len(s.CurrentDocSuggestions) > 6 {
				lbl := fmt.Sprintf("展开其余 %d 项", len(s.CurrentDocSuggestions)-6)
				if s.drawerExpandAllSugs {
					lbl = "收起"
				}
				if components.Button(lbl, components.ButtonGhost).Clicked() {
					s.drawerExpandAllSugs = !s.drawerExpandAllSugs
				}
			}
		}

		// 4. 相关历史实验（语义/关键词召回）
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(s.CurrentRelatedDocs) > 0 {
			ui.Divider()
			components.Text("相关历史实验").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
			for i, rd := range s.CurrentRelatedDocs {
				rd := rd
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				row := ui.ButtonBase().Key(fmt.Sprintf("rd-rel-%d-%s", i, rd.RelPath)).
					Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(float32(tok.Spacing8), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated)).
					Label(firstNonEmptyStr(rd.Title, rd.RelPath))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if row.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Background(tok.AccentSoftBg)
				}
				row.Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.FileText()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.Accent))
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(kit.MiddleTruncate(firstNonEmptyStr(rd.Title, rd.RelPath), 26)).
								Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
							meta := firstNonEmptyStr(rd.Date, rd.Folder)
							if rd.Date != "" && rd.Folder != "" {
								meta = rd.Date + " · " + rd.Folder
							}
							if meta != "" {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
							}
						})
					})
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if row.Clicked() && s.OnOpenSearchHit != nil {
					s.OnOpenSearchHit(rd.RelPath, "")
				}
			}
		}

		// 5. 反向链接（仅存在引用时显示，零空状态占屏）
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(s.CurrentBacklinks) > 0 {
			ui.Divider()
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				components.Text("反向链接").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
				ui.Spacer()
				components.Badge(fmt.Sprintf("%d", len(s.CurrentBacklinks)))
			})
			for i, ref := range s.CurrentBacklinks {
				ref := ref
				kindLbl := "双链引用"
				if ref.Kind == "repeat_of" {
					kindLbl = "复现引用"
				}
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				row := ui.Row().Key(fmt.Sprintf("rd-link-%d-%s", i, ref.SourceRel)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
				theme.ApplyTactilePress(row)
				row.Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.Link()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.Accent))
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						components.Text(firstNonEmptyStr(ref.SourceTitle, ref.SourceRel)).
							FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).SingleLine().Ellipsis("…")
						sub := kindLbl
						if ref.SourceDate != "" {
							sub += " · " + ref.SourceDate
						}
						components.Text(sub).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
					})
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if row.Clicked() && s.OnOpenSearchHit != nil {
					s.OnOpenSearchHit(ref.SourceRel, "")
				}
			}
		}
	})
}

// Complete wet-lab concentration & volume unit lists (UI-07 & UI-08).
var (
	quickMolarUnits = []string{"M", "mM", "µM", "nM", "pM", "fM"}
	quickMassUnits  = []string{"g/mL", "mg/mL", "µg/mL", "ng/mL", "pg/mL", "g/L", "mg/L", "µg/L"}
	quickFoldUnits  = []string{"X"}
	quickPctUnits   = []string{"%"}
	quickActUnits   = []string{"U/mL", "mU/mL"}
	quickCellUnits  = []string{"CFU/mL", "cells/mL"}
	quickVolUnits   = []string{"L", "mL", "µL", "nL"}

	quickAllStockUnits = []string{
		"M", "mM", "µM", "nM", "pM",
		"g/mL", "mg/mL", "µg/mL", "ng/mL", "pg/mL", "g/L", "mg/L", "µg/L",
		"%", "X", "U/mL", "mU/mL", "CFU/mL", "cells/mL",
	}
)

func normalizeQuickUnitDisplay(u string) string {
	switch strings.TrimSpace(u) {
	case "uM":
		return "µM"
	case "ug/mL":
		return "µg/mL"
	case "ug/L":
		return "µg/L"
	case "uL":
		return "µL"
	case "":
		return "µg/mL"
	default:
		return strings.TrimSpace(u)
	}
}

func normalizeQuickVolUnit(u string) string {
	switch strings.TrimSpace(u) {
	case "uL", "µL":
		return "µL"
	case "L", "mL", "nL":
		return strings.TrimSpace(u)
	default:
		return "mL"
	}
}

func compatibleTargetUnitsFor(stockUnit string) []string {
	fam, _ := quickConcUnitBase(stockUnit)
	switch fam {
	case "molar":
		return quickMolarUnits
	case "mass":
		return quickMassUnits
	case "fold":
		return quickFoldUnits
	case "percent":
		return quickPctUnits
	case "activity":
		return quickActUnits
	case "count":
		return quickCellUnits
	default:
		return quickMassUnits
	}
}

func defaultCompatibleTargetUnit(stockUnit string) string {
	compat := compatibleTargetUnitsFor(stockUnit)
	for i, u := range compat {
		if u == stockUnit && i+1 < len(compat) {
			return compat[i+1]
		}
	}
	return compat[0]
}

// UI-07, UI-08, UI-09: Cohesive editorial card calculator with complete wet-lab units
// and strict compatible-unit filtering (no unusable options ever shown).
func (s *Shell) renderDrawerQuickCalc(tok theme.Tokens) {
	// Segmented mode switch: top calculator toggles between C1V1 dilution and Molar weighing.
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	calcSeg := ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing4)), style.Align(style.Center))
	theme.ApplyRecessedWell(calcSeg, tok)
	calcSeg.Children(func() {
		for idx, lbl := range []string{"C₁V₁ 稀释", "摩尔称量"} {
			idx, lbl := idx, lbl
			active := s.RightCalc.Mode == idx
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(tok.InnerControlRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			btn := ui.ButtonBase().Key(fmt.Sprintf("rd-calc-%d", idx)).
				Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Justify(style.Center), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Radius(tok.InnerControlRadius(tok.Spacing4))).Label(lbl)
			fg := tok.TextMuted
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if active {
				// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				btn.Background(tok.Surface).Border(1, tok.BorderSubtle)
				fg = tok.Text
			} else if btn.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				btn.Background(tok.GhostHover)
				fg = tok.Text
			}
			btn.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(lbl).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"))
			})
			// TODO(mygo 1.0): this handler changes s.RightCalc.Mode, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			btn.OnClick(func() {
				s.RightCalc.Mode = idx
			})
		}
	})

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.RightCalc.Mode == 0 {
		// UI-08: Auto-coerce TargetUnit so it always matches StockUnit's dimension family.
		compatTargets := compatibleTargetUnitsFor(s.RightCalc.StockUnit)
		fam1, _ := quickConcUnitBase(s.RightCalc.StockUnit)
		fam2, _ := quickConcUnitBase(s.RightCalc.TargetUnit)
		if fam1 == "" {
			s.RightCalc.StockUnit = "µg/mL"
			compatTargets = quickMassUnits
			fam1 = "mass"
		}
		if fam2 != fam1 {
			s.RightCalc.TargetUnit = defaultCompatibleTargetUnit(s.RightCalc.StockUnit)
		}

		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("rd-dil-card").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing12))).Children(func() {
			drawerLabeledInput(tok, "母液浓度 (C₁)", &s.RightCalc.Stock, "例如 100", &s.RightCalc.StockUnit, quickAllStockUnits)
			// Re-check compatibility immediately if user just changed StockUnit
			if f1, _ := quickConcUnitBase(s.RightCalc.StockUnit); f1 != "" {
				compatTargets = compatibleTargetUnitsFor(s.RightCalc.StockUnit)
				if f2, _ := quickConcUnitBase(s.RightCalc.TargetUnit); f2 != f1 {
					s.RightCalc.TargetUnit = defaultCompatibleTargetUnit(s.RightCalc.StockUnit)
				}
			}
			drawerLabeledInput(tok, "目标浓度 (C₂)", &s.RightCalc.Target, "例如 50", &s.RightCalc.TargetUnit, compatTargets)
			drawerLabeledInput(tok, "配置总体积 (V₂)", &s.RightCalc.FinalVol, "例如 4", &s.RightCalc.VolUnit, quickVolUnits)

			// TODO(mygo 1.0): .Background(tok.Border.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border.Alpha(0.65)))

			blankDil := strings.TrimSpace(s.RightCalc.Stock) == "" ||
				strings.TrimSpace(s.RightCalc.Target) == "" ||
				strings.TrimSpace(s.RightCalc.FinalVol) == ""
			v1UL, diluentUL, msg := computeQuickDilution(s.RightCalc)
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			dilWell := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing4)))
			theme.ApplyRecessedWell(dilWell, tok)
			dilWell.Children(func() {
				if blankDil {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("取母液 V₁").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ui.Spacer()
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("—").Key("rd-dil-v1-empty").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("补加稀释液").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ui.Spacer()
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("—").Key("rd-dil-dil-empty").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					})
					return
				}
				if msg != "" {
					components.Text(msg).FontSize(float32(tok.TextMeta)).TextColor(tok.Danger)
					return
				}
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("取母液 V₁").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Spacer()
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(formatQuickVolUL(v1UL)).Key("rd-dil-v1").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
				})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("补加稀释液").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Spacer()
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(formatQuickVolUL(diluentUL)).Key("rd-dil-dil").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
				})
			})
		})
		return
	}

	// Molar weighing mode uses isolated MolarTarget/MolarTargetUnit/MolarVol/MolarVolUnit/MolarMass
	// so switching between Dilution and Molar modes never mutates or morphs values (UI-03).
	if fam, _ := quickConcUnitBase(s.RightCalc.MolarTargetUnit); fam != "molar" {
		s.RightCalc.MolarTargetUnit = "mM"
	}
	if strings.TrimSpace(s.RightCalc.MolarVolUnit) == "" {
		s.RightCalc.MolarVolUnit = "mL"
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("rd-mol-card").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing12))).Children(func() {
		drawerLabeledInput(tok, "目标摩尔浓度", &s.RightCalc.MolarTarget, "例如 10", &s.RightCalc.MolarTargetUnit, quickMolarUnits)
		drawerLabeledInput(tok, "配置总体积", &s.RightCalc.MolarVol, "例如 5", &s.RightCalc.MolarVolUnit, quickVolUnits)
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("分子量 MW (g/mol)").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			components.TextBox(&s.RightCalc.MolarMass, components.TextBoxOptions{}).Placeholder("例如 1449.25")
		})

		// TODO(mygo 1.0): .Background(tok.Border.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border.Alpha(0.65)))

		blankMol := strings.TrimSpace(s.RightCalc.MolarTarget) == "" ||
			strings.TrimSpace(s.RightCalc.MolarVol) == "" ||
			strings.TrimSpace(s.RightCalc.MolarMass) == ""
		massMg, msg := computeQuickMolarMass(s.RightCalc)
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		molWell := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing4)))
		theme.ApplyRecessedWell(molWell, tok)
		molWell.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if blankMol {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("需称量溶质").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Spacer()
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("—").Key("rd-mol-empty").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				})
				return
			}
			if msg != "" {
				components.Text(msg).FontSize(float32(tok.TextMeta)).TextColor(tok.Danger)
				return
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("需称量溶质").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				ui.Spacer()
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(formatQuickMassMg(massMg)).Key("rd-mol-res").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
			})
		})
	})
}

func drawerLabeledInput(tok theme.Tokens, label string, val *string, placeholder string, unit *string, units []string) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				tb := components.TextBox(val, components.TextBoxOptions{}).FontFeatures("tnum")
				if placeholder != "" {
					tb.Placeholder(placeholder)
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if unit != nil && len(units) > 0 {
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.9) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(float32(tok.Spacing48)*1.9), style.NoShrink(true)).Children(func() {
					sel := components.Select(unit)
					sel.Trigger.FillWidth().Children(func() { components.Text(*unit).FontSize(float32(tok.TextMeta)).SingleLine() })
					sel.Popup(func(panel ui.Element) {
						for _, opt := range units {
							opt := opt
							item := sel.Item(opt)
							item.Children(func() { components.Text(opt).FontSize(float32(tok.TextMeta)).SingleLine() })
						}
					})
				})
			}
		})
	})
}

func formatQuickVolUL(ul float64) string {
	switch {
	case ul >= 1e6:
		return fmt.Sprintf("%.3f L", ul/1e6)
	case ul >= 1000:
		return fmt.Sprintf("%.2f mL", ul/1000)
	case ul > 0 && ul < 1:
		return fmt.Sprintf("%.1f nL", ul*1000)
	default:
		return fmt.Sprintf("%.2f µL", ul)
	}
}

func formatQuickMassMg(mg float64) string {
	switch {
	case mg >= 1000:
		return fmt.Sprintf("%.3f g", mg/1000)
	case mg > 0 && mg < 1:
		return fmt.Sprintf("%.2f µg", mg*1000)
	default:
		return fmt.Sprintf("%.3f mg", mg)
	}
}

func quickConcUnitBase(unit string) (family string, factor float64) {
	switch strings.TrimSpace(unit) {
	case "M":
		return "molar", 1
	case "mM":
		return "molar", 1e-3
	case "uM", "µM":
		return "molar", 1e-6
	case "nM":
		return "molar", 1e-9
	case "pM":
		return "molar", 1e-12
	case "fM":
		return "molar", 1e-15
	case "g/mL":
		return "mass", 1e3
	case "mg/mL", "g/L":
		return "mass", 1
	case "ug/mL", "µg/mL", "mg/L":
		return "mass", 1e-3
	case "ng/mL", "ug/L", "µg/L":
		return "mass", 1e-6
	case "pg/mL":
		return "mass", 1e-9
	case "X", "x":
		return "fold", 1
	case "%":
		return "percent", 1
	case "U/mL":
		return "activity", 1
	case "mU/mL":
		return "activity", 1e-3
	case "CFU/mL", "cells/mL":
		return "count", 1
	default:
		return "", 0
	}
}

func quickVolToUL(val float64, unit string) float64 {
	switch strings.TrimSpace(unit) {
	case "L":
		return val * 1e6
	case "mL", "":
		return val * 1e3
	case "uL", "µL":
		return val
	case "nL":
		return val * 1e-3
	default:
		return val * 1e3
	}
}

func computeQuickDilution(st RightCalcState) (v1UL, dilUL float64, errMsg string) {
	c1, err1 := strconv.ParseFloat(strings.TrimSpace(st.Stock), 64)
	c2, err2 := strconv.ParseFloat(strings.TrimSpace(st.Target), 64)
	v2, err3 := strconv.ParseFloat(strings.TrimSpace(st.FinalVol), 64)
	if err1 != nil || err2 != nil || err3 != nil || c1 <= 0 || c2 <= 0 || v2 <= 0 {
		return 0, 0, "请输入大于 0 的有效数值"
	}
	fam1, f1 := quickConcUnitBase(st.StockUnit)
	fam2, f2 := quickConcUnitBase(st.TargetUnit)
	if fam1 == "" || fam1 != fam2 {
		return 0, 0, "C₁ 与 C₂ 浓度单位量纲不一致"
	}
	v2UL := quickVolToUL(v2, st.VolUnit)
	v1UL = v2UL * (c2 * f2) / (c1 * f1)
	if v1UL > v2UL || math.IsNaN(v1UL) || math.IsInf(v1UL, 0) {
		return 0, 0, "母液浓度低于目标浓度，无法稀释"
	}
	return v1UL, v2UL - v1UL, ""
}

func computeQuickMolarMass(st RightCalcState) (massMg float64, errMsg string) {
	c2, err1 := strconv.ParseFloat(strings.TrimSpace(st.MolarTarget), 64)
	v2, err2 := strconv.ParseFloat(strings.TrimSpace(st.MolarVol), 64)
	mw, err3 := strconv.ParseFloat(strings.TrimSpace(st.MolarMass), 64)
	if err1 != nil || err2 != nil || err3 != nil || c2 <= 0 || v2 <= 0 || mw <= 0 {
		return 0, "请输入有效浓度、体积和分子量"
	}
	fam, f := quickConcUnitBase(st.MolarTargetUnit)
	if fam != "molar" {
		return 0, "称量模式请选择摩尔浓度单位 (M / mM / µM / nM)"
	}
	volL := quickVolToUL(v2, st.MolarVolUnit) * 1e-6
	grams := (c2 * f) * volL * mw
	return grams * 1000.0, ""
}
