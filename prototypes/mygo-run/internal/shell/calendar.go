package shell

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

// StageLabel returns the human-readable Chinese lifecycle label for an ExperimentStage.
func StageLabel(stage ExperimentStage) string {
	switch stage {
	case StageDraft:
		return "设计中"
	case StageReady:
		return "方案就绪"
	case StageInProgress:
		return "进行中"
	case StageCompleted:
		return "已完成"
	default:
		return "设计中"
	}
}

func stageTone(stage ExperimentStage) components.BadgeTone {
	switch stage {
	case StageDraft:
		return components.BadgeWarning
	case StageReady:
		return components.BadgeSuccess
	case StageInProgress:
		return components.BadgeAccent
	case StageCompleted:
		return components.BadgeNeutral
	default:
		return components.BadgeWarning
	}
}

func stageIcon(stage ExperimentStage) *ui.SVG {
	switch stage {
	case StageDraft:
		return lucide.PenLine()
	case StageReady:
		return lucide.FlaskConical()
	case StageInProgress:
		return lucide.Play()
	case StageCompleted:
		return lucide.Check()
	default:
		return lucide.FlaskConical()
	}
}

func stagePillColors(tok theme.Tokens, stage ExperimentStage) (bg, accent, fg style.Color) {
	switch stage {
	case StageReady:
		return tok.Success.Alpha(.12), tok.Success, tok.SuccessText
	case StageInProgress:
		return tok.AccentSoftBg, tok.Accent, tok.Accent
	case StageCompleted:
		return tok.Elevated, tok.BorderStrong, tok.TextMuted
	default: // StageDraft
		return tok.Warning.Alpha(.14), tok.Warning, tok.WarningText
	}
}

func (s *Shell) resolvedToday() time.Time {
	if raw := strings.TrimSpace(s.TodayDate); len(raw) >= 10 {
		if t, err := time.Parse("2006-01-02", raw[:10]); err == nil {
			return t
		}
	}
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
}

func (s *Shell) ensureSelectedDate() string {
	if raw := strings.TrimSpace(s.SelectedDate); len(raw) >= 10 {
		if _, err := time.Parse("2006-01-02", raw[:10]); err == nil {
			return raw[:10]
		}
	}
	today := s.resolvedToday().Format("2006-01-02")
	s.SelectedDate = today
	return today
}

func (s *Shell) ensureCalendarCursor() time.Time {
	if raw := strings.TrimSpace(s.CalendarCursor); len(raw) >= 10 {
		if t, err := time.Parse("2006-01-02", raw[:10]); err == nil {
			return t
		}
	}
	sel, err := time.Parse("2006-01-02", s.ensureSelectedDate())
	if err != nil {
		sel = s.resolvedToday()
	}
	s.CalendarCursor = sel.Format("2006-01-02")
	return sel
}

func (s *Shell) resolvedExperiments() []ExperimentItem {
	if len(s.Experiments) > 0 {
		return s.Experiments
	}
	today := s.resolvedToday().Format("2006-01-02")
	out := make([]ExperimentItem, 0, len(s.Designs)+len(s.RecentRuns))
	for _, r := range s.RecentRuns {
		st := StageInProgress
		if r.Meta == "completed" {
			st = StageCompleted
		}
		out = append(out, ExperimentItem{
			ID:          "run:" + r.ID,
			ActiveRunID: r.ID,
			Title:       r.Title,
			Date:        today,
			Stage:       st,
			Summary:     statusLabel(r.Meta),
		})
	}
	for _, d := range s.Designs {
		st := StageReady
		gap := ""
		if strings.Contains(d.Meta, "设计中") {
			st = StageDraft
			gap = d.Meta
		}
		out = append(out, ExperimentItem{
			ID:       "design:" + d.ID,
			DesignID: d.ID,
			Title:    d.Title,
			Date:     today,
			Stage:    st,
			Summary:  d.Meta,
			GapHint:  gap,
		})
	}
	return out
}

func (s *Shell) triggerCreateForDate(dateYMD string) {
	s.DayPopoverOpen = false
	if s.OnCreateForDate != nil {
		s.OnCreateForDate(dateYMD)
		return
	}
	if s.OnCreate != nil {
		s.OnCreate()
	}
}

func (s *Shell) triggerCreateForDateTime(dateYMD, startTimeHHMM string) {
	s.DayPopoverOpen = false
	if s.OnCreateForDateTime != nil {
		s.OnCreateForDateTime(dateYMD, startTimeHHMM)
		return
	}
	s.triggerCreateForDate(dateYMD)
}

func (s *Shell) openExperiment(exp ExperimentItem) {
	s.DayPopoverOpen = false
	if exp.DesignID != "" {
		s.Selected = exp.DesignID
	} else {
		s.Selected = exp.ID
	}
	if s.OnOpenExperiment != nil {
		s.OnOpenExperiment(exp)
		return
	}
	s.OpenExperimentTab(exp, defaultStageForExperiment(exp))
}

func (s *Shell) openExperimentInSplit(exp ExperimentItem) {
	s.DayPopoverOpen = false
	path := strings.TrimSpace(exp.FilePath)
	if path == "" {
		path = exp.DesignID
	}
	s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
		Kind:      TabFile,
		Title:     firstNonEmptyStr(exp.Title, "未命名实验"),
		FilePath:  path,
		DesignID:  exp.DesignID,
		RunID:     exp.ActiveRunID,
		Mode:      ModeEdit,
		StageLock: exp.Stage,
	}, "right")
}

func weekdayMondayIndex(w time.Weekday) int {
	if w == time.Sunday {
		return 6
	}
	return int(w) - 1
}

func weekdayCNShort(w time.Weekday) string {
	switch w {
	case time.Monday:
		return "一"
	case time.Tuesday:
		return "二"
	case time.Wednesday:
		return "三"
	case time.Thursday:
		return "四"
	case time.Friday:
		return "五"
	case time.Saturday:
		return "六"
	default:
		return "日"
	}
}

func isWeekend(w time.Weekday) bool {
	return w == time.Saturday || w == time.Sunday
}

func (s *Shell) calendarHomeView() {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	today := s.resolvedToday()
	todayYMD := today.Format("2006-01-02")
	selDateYMD := s.ensureSelectedDate()
	cursor := s.ensureCalendarCursor()

	if !s.calFilterInited {
		s.calFilterInited = true
		s.CalendarDomainFilter = schedule.DefaultFilter()
	}
	domFlt := s.CalendarDomainFilter
	domFlt.Query = s.Query
	evByDate := schedule.IndexByDate(s.CalendarEvents, domFlt)

	allExps := s.resolvedExperiments()
	query := strings.ToLower(strings.TrimSpace(s.Query))
	byDate := map[string][]ExperimentItem{}
	if domFlt.ShowExperiment {
		for _, exp := range allExps {
			if query != "" && !strings.Contains(strings.ToLower(exp.Title), query) && !strings.Contains(strings.ToLower(exp.Summary), query) {
				continue
			}
			if strings.TrimSpace(exp.Date) == "" {
				exp.Date = todayYMD
			}
			byDate[exp.Date] = append(byDate[exp.Date], exp)
		}
	}

	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, winH := c.Size()
	compactV := winH > 0 && winH < 720
	mobileMode := s.IsMobileLayout()
	if s.CalendarMode < 0 || s.CalendarMode > 1 {
		s.CalendarMode = 0
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if mobileMode {
		sc := ui.ScrollView().Key("cal-mobile-scroll").Style(style.Width(style.Fill), style.Height(style.Fill)).
			TrackScroll(s.MobileContentScrollState()).
			ScrollbarInsets(style.Pad(s.MobileTopReserve(), 0, s.MobileBottomReserve(), 0)).Children(func() {
			s.calendarHomeBody(tok, cursor, today, todayYMD, selDateYMD, compactV, mobileMode, allExps, byDate, evByDate)
		})
		s.HandleMobilePullRefresh(sc)
		return
	}
	s.calendarHomeBody(tok, cursor, today, todayYMD, selDateYMD, compactV, mobileMode, allExps, byDate, evByDate)
}

func (s *Shell) calendarHomeBody(

	tok theme.Tokens,
	cursor time.Time,
	today time.Time,
	todayYMD string,
	selDateYMD string,
	compactV bool,
	mobileMode bool,
	allExps []ExperimentItem,
	byDate map[string][]ExperimentItem,
	evByDate map[string][]schedule.Event,
) {
	// UI-15: Generous desktop breathing margins so the calendar grid sits comfortably in the canvas.
	padTop := float32(tok.Spacing24)
	padH := float32(tok.Spacing32)
	padB := float32(tok.Spacing24)
	if compactV {
		padTop = float32(tok.Spacing12)
		padH = float32(tok.Spacing24)
		padB = float32(tok.Spacing12)
	}
	if mobileMode {
		padTop = s.MobileTopReserve() + float32(tok.Spacing4)
		padH = float32(tok.Spacing8)
		padB = s.MobileBottomReserve() + float32(tok.Spacing8)
	}
	// TODO(mygo 1.0): .Padding(padTop) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	col := ui.Column().Style(style.Width(style.Fill), style.Padding(padTop, padH, padB, padH), style.Gap(float32(tok.Spacing16)))
	if !mobileMode {
		// TODO(mygo 1.0): .FillHeight is an attribute now: put s.FillHeight(…) in the element's Style, given a signal or a function of the state
		col.FillHeight()
	}
	col.Children(func() {
		if len(allExps) == 0 {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.CalendarDays()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Accent))
				hint := "双击任意日期格新建实验，或从左侧文件树创建项目文件夹分类整理 .asterml 文件。"
				if mobileMode {
					hint = "点按「+ 新建」或「+ 安排」记录实验，从左边缘向右滑展开实验库。"
				}
				components.Text(hint).
					FontSize(float32(tok.TextData)).TextColor(tok.TextMuted).Grow(1).MinWidth(0)
			})
		}
		if mobileMode {
			s.renderMobileCalendarToolbar(tok, &cursor, today, todayYMD, &selDateYMD)
		} else {
			// 1. Balanced 3-Column Calendar Toolbar:
			// UI-16: Left & Right tracks share equal Grow(1) so the center "月 | 周" segmented control
			// stays mathematically fixed in position regardless of date title width.
			// UI-17: Week date range renders as a smaller muted subtitle next to the bold year-month title.
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
				// Left track (Grow 1): Period heading + prev/today/next controls
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Align(style.Baseline), style.Gap(float32(tok.Spacing8))).Children(func() {
						components.Text(cursor.Format("2006 年 01 月")).FontSize(float32(tok.TextPage)).Bold().
							TextColor(tok.Text).FontFeatures("tnum").SingleLine()
						if s.CalendarMode == 1 {
							wStart := cursor.AddDate(0, 0, -weekdayMondayIndex(cursor.Weekday()))
							wEnd := wStart.AddDate(0, 0, 6)
							rangeLbl := fmt.Sprintf("%s – %s", wStart.Format("01/02"), wEnd.Format("01/02"))
							components.Text(rangeLbl).FontSize(float32(tok.TextData)).
								TextColor(tok.TextMuted).FontFeatures("tnum").SingleLine()
						}
					})

					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
						if components.IconButton(lucide.ChevronLeft(), "上一时段", components.IconButtonCompact).Clicked() {
							s.calAnimDir = -1
							s.DayPopoverOpen = false
							if s.CalendarMode == 0 {
								cursor = cursor.AddDate(0, -1, 0)
							} else {
								cursor = cursor.AddDate(0, 0, -7)
							}
							s.CalendarCursor = cursor.Format("2006-01-02")
						}
						if components.Button("今天", components.ButtonOutline).Clicked() {
							s.calAnimDir = 0
							s.SelectedDate = todayYMD
							s.CalendarCursor = todayYMD
							s.DayPopoverDate = todayYMD
							s.DayPopoverOpen = true
							selDateYMD = todayYMD
							cursor = today
						}
						if components.IconButton(lucide.ChevronRight(), "下一时段", components.IconButtonCompact).Clicked() {
							s.calAnimDir = 1
							s.DayPopoverOpen = false
							if s.CalendarMode == 0 {
								cursor = cursor.AddDate(0, 1, 0)
							} else {
								cursor = cursor.AddDate(0, 0, 7)
							}
							s.CalendarCursor = cursor.Format("2006-01-02")
						}
					})
				})

				// Center pinned track (Shrink 0): Month / Week segmented switcher
				ui.Row().Style(style.NoShrink(true), style.Align(style.Center)).Children(func() {
					modeTab := s.CalendarMode
					components.Tabs(&modeTab, components.TabsSegmented, "月", "周")
					if modeTab != s.CalendarMode {
						s.DayPopoverOpen = false
						s.CalendarMode = modeTab
					}
				})

				// Right track (Grow 1): Search + Primary CTA + More menu
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.End), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep s.Query in a *ui.Signal and pass it
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.TextInput(&s.Query).Placeholder("搜索实验…").Style(style.Width(float32(tok.Spacing48) * 3))
					if s.OnCreateForDate != nil || s.OnCreate != nil {
						if components.Button("＋ 加入新实验", components.ButtonPrimary).Clicked() {
							s.triggerCreateForDate(selDateYMD)
						}
					}
					if s.OnOpenTemplatePicker != nil || s.OnImport != nil || s.OnCreateReagentForDate != nil || s.OnCreateAnimalForDate != nil {
						moreBtn := components.IconButton(lucide.Ellipsis(), "更多创建方式", components.IconButtonCompact)
						s.shellMenuButton(moreBtn, func(m *shellMenu) {
							if s.OnOpenTemplatePicker != nil && m.Item("从模板创建实验…").Chosen() {
								s.OnOpenTemplatePicker(selDateYMD)
							}
							if s.OnCreateReagentForDate != nil && m.Item("登记试剂购入…").Chosen() {
								s.OnCreateReagentForDate(selDateYMD)
							}
							if s.OnCreateAnimalForDate != nil && m.Item("登记动物入栏 / 收样…").Chosen() {
								s.OnCreateAnimalForDate(selDateYMD)
							}
							if s.OnImport != nil && m.Item("导入 .asterml 文件…").Chosen() {
								s.OnImport()
							}
						})
					}
				})
			})
		}

		// 3-Domain Schedule Layer Bar: Experiment × Reagent × Vivarium
		reagentEvCnt, animalEvCnt := 0, 0
		for _, ev := range s.CalendarEvents {
			switch ev.Domain {
			case schedule.DomainReagent:
				reagentEvCnt++
			case schedule.DomainVivarium:
				animalEvCnt++
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(s.CalendarEvents) > 0 || len(allExps) > 0 {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("日历图层：").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true))
				allOn := s.CalendarDomainFilter.ShowExperiment && s.CalendarDomainFilter.ShowReagent && s.CalendarDomainFilter.ShowVivarium
				allVar := components.ButtonGhost
				if allOn {
					allVar = components.ButtonToolbar
				}
				if components.Button("全部三域", allVar).Clicked() {
					s.CalendarDomainFilter = schedule.DefaultFilter()
				}
				expVar := components.ButtonGhost
				if s.CalendarDomainFilter.ShowExperiment {
					expVar = components.ButtonToolbar
				}
				if components.Button(fmt.Sprintf("实验 (%d)", len(allExps)), expVar).FontFeatures("tnum").Clicked() {
					s.CalendarDomainFilter.ShowExperiment = !s.CalendarDomainFilter.ShowExperiment
				}
				rgVar := components.ButtonGhost
				if s.CalendarDomainFilter.ShowReagent {
					rgVar = components.ButtonToolbar
				}
				if components.Button(fmt.Sprintf("试剂效期与采购 (%d)", reagentEvCnt), rgVar).FontFeatures("tnum").Clicked() {
					s.CalendarDomainFilter.ShowReagent = !s.CalendarDomainFilter.ShowReagent
				}
				anVar := components.ButtonGhost
				if s.CalendarDomainFilter.ShowVivarium {
					anVar = components.ButtonToolbar
				}
				if components.Button(fmt.Sprintf("动物入栏与收样 (%d)", animalEvCnt), anVar).FontFeatures("tnum").Clicked() {
					s.CalendarDomainFilter.ShowVivarium = !s.CalendarDomainFilter.ShowVivarium
				}
			})
		}

		// 1b. 4-Section Today Agenda Strip (Today Actions / Overdue / Waiting / Unscheduled)
		s.renderTodayAgendaStrip(tok)

		// 2. Apple Seamless Surface Grid (or Mobile 3-Day / Day Agenda with swipeable date strip)
		if s.CalendarMode == 0 {
			s.renderAppleMonthGrid(tok, cursor, todayYMD, selDateYMD, compactV, byDate, evByDate)
			if mobileMode {
				s.renderMobileDayAgenda(tok, selDateYMD, byDate[selDateYMD], evByDate[selDateYMD])
			}
		} else if mobileMode {
			s.renderMobileAgendaView(tok, cursor, today, todayYMD, selDateYMD, byDate, evByDate)
		} else {
			s.renderAppleWeekTimeGrid(tok, cursor, todayYMD, selDateYMD, byDate, evByDate)
		}
		if s.rescheduleOpen {
			s.renderRescheduleDialog(tok)
		}
	})
}

func (s *Shell) renderMobileCalendarToolbar(tok theme.Tokens, cursor *time.Time, today time.Time, todayYMD string, selDateYMD *string) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			components.Text(cursor.Format("2006 年 01 月")).FontSize(float32(tok.TextSection)).Bold().
				TextColor(tok.Text).FontFeatures("tnum").SingleLine().Grow(1).MinWidth(0)

			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
				if components.IconButton(lucide.ChevronLeft(), "上一时段", components.IconButtonCompact).Clicked() {
					s.calAnimDir = -1
					s.DayPopoverOpen = false
					if s.CalendarMode == 0 {
						*cursor = cursor.AddDate(0, -1, 0)
					} else {
						*cursor = cursor.AddDate(0, 0, -7)
					}
					s.CalendarCursor = cursor.Format("2006-01-02")
				}
				if components.Button("今天", components.ButtonOutline).Clicked() {
					s.calAnimDir = 0
					s.SelectedDate = todayYMD
					s.CalendarCursor = todayYMD
					s.DayPopoverOpen = false
					*selDateYMD = todayYMD
					*cursor = today
				}
				if components.IconButton(lucide.ChevronRight(), "下一时段", components.IconButtonCompact).Clicked() {
					s.calAnimDir = 1
					s.DayPopoverOpen = false
					if s.CalendarMode == 0 {
						*cursor = cursor.AddDate(0, 1, 0)
					} else {
						*cursor = cursor.AddDate(0, 0, 7)
					}
					s.CalendarCursor = cursor.Format("2006-01-02")
				}
			})
		})

		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			modeTab := s.CalendarMode
			components.Tabs(&modeTab, components.TabsSegmented, "月", "日程")
			if modeTab != s.CalendarMode {
				s.DayPopoverOpen = false
				s.CalendarMode = modeTab
			}
			ui.Spacer()
			if s.OnCreateForDate != nil || s.OnCreate != nil {
				if components.Button("＋ 新建", components.ButtonPrimary).Clicked() {
					s.triggerCreateForDate(*selDateYMD)
				}
			}
			if s.OnOpenTemplatePicker != nil || s.OnImport != nil || s.OnCreateReagentForDate != nil || s.OnCreateAnimalForDate != nil {
				moreBtn := components.IconButton(lucide.Ellipsis(), "更多创建方式", components.IconButtonCompact)
				s.shellMenuButton(moreBtn, func(m *shellMenu) {
					if s.OnOpenTemplatePicker != nil && m.Item("从模板创建实验…").Chosen() {
						s.OnOpenTemplatePicker(*selDateYMD)
					}
					if s.OnCreateReagentForDate != nil && m.Item("登记试剂购入…").Chosen() {
						s.OnCreateReagentForDate(*selDateYMD)
					}
					if s.OnCreateAnimalForDate != nil && m.Item("登记动物入栏 / 收样…").Chosen() {
						s.OnCreateAnimalForDate(*selDateYMD)
					}
					if s.OnImport != nil && m.Item("导入 .asterml 文件…").Chosen() {
						s.OnImport()
					}
				})
			}
		})
	})
}

func (s *Shell) renderMobileAgendaView(

	tok theme.Tokens,
	cursor time.Time,
	today time.Time,
	todayYMD string,
	selDateYMD string,
	byDate map[string][]ExperimentItem,
	evByDate map[string][]schedule.Event,
) {
	extra := s.mobileExtra()
	if !extra.calAgendaInited {
		extra.calAgendaInited = true
		extra.calAgenda3Day = true
	}
	if !extra.calStripInited {
		extra.calStripInited = true
		extra.calStripPage = mobile.PageState{Page: 1}
	}

	selDate, err := time.Parse("2006-01-02", selDateYMD)
	if err != nil {
		selDate = cursor
		selDateYMD = selDate.Format("2006-01-02")
	}

	// 1. Swipeable Horizontal 7-Day Date Strip (Page 0 = prev week, Page 1 = current week, Page 2 = next week)
	stripH := float32(tok.Spacing48) + float32(tok.Spacing16)
	// TODO(mygo 1.0): .Height(stripH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key("mb-cal-strip-wrap").Style(style.Width(style.Fill), style.Height(stripH), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
		mobile.PageView(&extra.calStripPage, 3, func(pageIdx int) {
			weekShift := (pageIdx - 1) * 7
			anchor := cursor.AddDate(0, 0, weekShift)
			wStart := anchor.AddDate(0, 0, -weekdayMondayIndex(anchor.Weekday()))
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Padding(float32(tok.Spacing4)), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
				for i := 0; i < 7; i++ {
					day := wStart.AddDate(0, 0, i)
					ymd := day.Format("2006-01-02")
					isToday := ymd == todayYMD
					isSel := ymd == selDateYMD
					hasItems := len(byDate[ymd])+len(evByDate[ymd]) > 0

					bg := style.Transparent
					borderW := float32(0)
					borderCol := style.Transparent
					numCol := tok.Text
					wdCol := tok.TextMuted
					if isToday && isSel {
						bg = tok.Accent
						numCol = tok.AccentText
						wdCol = tok.AccentText.Alpha(0.85)
					} else if isSel {
						bg = tok.AccentSoftBg
						borderW = 1
						borderCol = tok.Accent
						numCol = tok.Accent
						wdCol = tok.Accent
					} else if isToday {
						borderW = 1
						borderCol = tok.Accent
						numCol = tok.Accent
					}

					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					cell := ui.ButtonBase().Key("mb-strip-day-"+ymd).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(borderW), style.BorderColor(borderCol), style.Align(style.Center), style.Justify(style.Center)).Label("日期 " + ymd)
					theme.ApplyTactilePress(cell)
					cell.Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							components.Text("周" + weekdayCNShort(day.Weekday())).
								FontSize(float32(tok.TextMeta) * 0.85).TextColor(wdCol).SingleLine()
							components.Text(fmt.Sprintf("%d", day.Day())).
								FontSize(float32(tok.TextBody)).Bold().TextColor(numCol).
								FontFeatures("tnum").SingleLine()
							dotCol := style.Transparent
							if hasItems {
								dotCol = tok.Accent
								if isToday && isSel {
									dotCol = tok.AccentText
								}
							}
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Size(float32(tok.Spacing4), float32(tok.Spacing4)).
								Style(style.Radius(float32(tok.ControlRadius)), style.Background(dotCol))
						})
					})
					// TODO(mygo 1.0): this handler changes s.SelectedDate, s.CalendarCursor, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					cell.OnClick(func() {
						mygo.Haptics.Selection()
						s.SelectedDate = ymd
						s.CalendarCursor = ymd
					})
				}
			})
		}).Fill()
	})

	if extra.calStripPage.Page != 1 {
		delta := (extra.calStripPage.Page - 1) * 7
		nextCursor := cursor.AddDate(0, 0, delta)
		nextSel := selDate.AddDate(0, 0, delta)
		s.CalendarCursor = nextCursor.Format("2006-01-02")
		s.SelectedDate = nextSel.Format("2006-01-02")
		extra.calStripPage.Page = 1
		mygo.Haptics.Selection()
		selDate = nextSel
		selDateYMD = s.SelectedDate
	}

	// 2. 3-Day / Single-Day Mode Toggle & Range Header
	spanDays := 1
	rangeText := fmt.Sprintf("%d月%d日 · 周%s", selDate.Month(), selDate.Day(), weekdayCNShort(selDate.Weekday()))
	if extra.calAgenda3Day {
		spanDays = 3
		endD := selDate.AddDate(0, 0, 2)
		rangeText = fmt.Sprintf("%d月%d日 – %d月%d日 · 3日日程", selDate.Month(), selDate.Day(), endD.Month(), endD.Day())
	}
	agendaTab := 0
	if !extra.calAgenda3Day {
		agendaTab = 1
	}
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		components.Text(rangeText).FontSize(float32(tok.TextData)).Bold().
			TextColor(tok.Text).FontFeatures("tnum").SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		components.Tabs(&agendaTab, components.TabsSegmented, "3日", "单日")
		if (agendaTab == 0) != extra.calAgenda3Day {
			extra.calAgenda3Day = (agendaTab == 0)
			mygo.Haptics.Selection()
		}
	})

	// 3. 3-Day / Day Agenda Flow Cards
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("mb-agenda-cards").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
		for i := 0; i < spanDays; i++ {
			day := selDate.AddDate(0, 0, i)
			ymd := day.Format("2006-01-02")
			isToday := ymd == todayYMD
			dayExps := append([]ExperimentItem(nil), byDate[ymd]...)
			sort.SliceStable(dayExps, func(a, b int) bool {
				return dayExps[a].StartHour < dayExps[b].StartHour
			})
			dayEvs := evByDate[ymd]
			totalCnt := len(dayExps) + len(dayEvs)

			cardBorder := tok.Border
			if isToday {
				cardBorder = tok.Accent.Alpha(0.55)
			}
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(cardBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("mb-ag-day-"+ymd).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(cardBorder), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					dayLbl := fmt.Sprintf("%d月%d日 · 周%s", day.Month(), day.Day(), weekdayCNShort(day.Weekday()))
					components.Text(dayLbl).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).FontFeatures("tnum")
					if isToday {
						kit.Badge("今天", components.BadgeOptions{Tone: components.BadgeAccent})
					}
					if totalCnt > 0 {
						kit.Badge(fmt.Sprintf("%d 项", totalCnt), components.BadgeOptions{Tone: components.BadgeNeutral})
					}
					ui.Spacer()
					if components.Button("+ 安排", components.ButtonGhost).Clicked() {
						s.SelectedDate = ymd
						s.triggerCreateForDate(ymd)
					}
				})

				if totalCnt == 0 {
					components.Text("暂无排期事项").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
					return
				}

				for _, exp := range dayExps {
					s.renderMobileAgendaExperimentCard(tok, exp)
				}
				for _, dev := range dayEvs {
					s.renderAgendaDomainEventRow(tok, dev)
				}
			})
		}
	})
}

func (s *Shell) renderMobileAgendaExperimentCard(tok theme.Tokens, exp ExperimentItem) {
	_, accentCol, _ := stagePillColors(tok, exp.Stage)
	timeText := "全天"
	if exp.StartHour > 0 {
		hr := int(exp.StartHour)
		mn := int(math.Round(float64(exp.StartHour-float32(hr)) * 60))
		if mn >= 60 {
			hr++
			mn -= 60
		}
		timeText = fmt.Sprintf("%02d:%02d", hr, mn)
	}
	rowH := float32(tok.Spacing48)
	if rowH < 48 {
		rowH = 48
	}
	// TODO(mygo 1.0): .MinHeight(rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.ButtonBase().Key("mb-ag-card-"+exp.ID).Style(style.Width(style.Fill), style.MinHeight(rowH), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Justify(style.Start)).Label(exp.Title)
	theme.ApplyTactilePress(row)
	row.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .Width(float32(tok.Spacing4) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(accentCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(tok.Spacing4)*0.75), style.Height(float32(tok.Spacing24)), style.Radius(float32(tok.ControlRadius)), style.Background(accentCol), style.NoShrink(true))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(timeText).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true))
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					components.Text(exp.Title).FontSize(float32(tok.TextBody)).Bold().
						TextColor(tok.Text).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					kit.Badge(StageLabel(exp.Stage), components.BadgeOptions{Tone: stageTone(exp.Stage)})
				})
				sub := exp.Folder
				if sub == "" {
					sub = exp.Summary
				}
				if exp.DurationMin > 0 {
					dur := formatMinutesCompact(exp.DurationMin)
					if sub != "" {
						sub += " · " + dur
					} else {
						sub = dur
					}
				}
				if sub != "" {
					components.Text(sub).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
						SingleLine().Ellipsis("…")
				}
			})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.ChevronRight()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(tok.TextMuted))
		})
	})
	row.OnClick(func() {
		s.openExperiment(exp)
	})
	if exp.FilePath != "" {
		kit.ContextMenu(row, func(m *kit.Menu) {
			if m.Item("打开实验").Chosen() {
				s.openExperiment(exp)
			}
			if s.OnVaultDuplicate != nil && m.Item("创建副本到今天").Chosen() {
				s.OnVaultDuplicate(exp.FilePath, s.resolvedToday().Format("2006-01-02"))
			}
			if s.OnSetExperimentDate != nil && m.Item("清除排期日期").Chosen() {
				s.OnSetExperimentDate(exp.FilePath, "")
			}
			if s.OnVaultDelete != nil && m.Item("移入回收站").Chosen() {
				s.OnVaultDelete(exp.FilePath)
			}
		})
	}
}

func (s *Shell) renderMobileDayAgenda(tok theme.Tokens, ymd string, dayExps []ExperimentItem, dayDomainEvs []schedule.Event) {
	dayHeading := ymd
	if parsed, err := time.Parse("2006-01-02", ymd); err == nil {
		dayHeading = fmt.Sprintf("%d月%d日 · 周%s", parsed.Month(), parsed.Day(), weekdayCNShort(parsed.Weekday()))
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			components.Text(dayHeading).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).Grow(1).MinWidth(0)
			if components.Button("+ 当日实验", components.ButtonGhost).Clicked() {
				s.triggerCreateForDate(ymd)
			}
		})
		if len(dayExps) == 0 && len(dayDomainEvs) == 0 {
			components.Text("当天暂无排期实验，点击右上角「+ 新建」安排实验。").
				FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			return
		}
		for _, exp := range dayExps {
			s.renderMobileAgendaExperimentCard(tok, exp)
		}
		for _, dev := range dayDomainEvs {
			s.renderAgendaDomainEventRow(tok, dev)
		}
	})
}

func (s *Shell) renderAppleMonthGrid(tok theme.Tokens, cursor time.Time, todayYMD, selDateYMD string, compactV bool, byDate map[string][]ExperimentItem, evByDate map[string][]schedule.Event) {
	c := ui.Current()
	firstOfMonth := time.Date(cursor.Year(), cursor.Month(), 1, 0, 0, 0, 0, cursor.Location())
	lead := weekdayMondayIndex(firstOfMonth.Weekday())
	startDay := firstOfMonth.AddDate(0, 0, -lead)
	daysInMonth := time.Date(cursor.Year(), cursor.Month()+1, 0, 0, 0, 0, 0, cursor.Location()).Day()
	totalCells := 35
	if lead+daysInMonth > 35 {
		totalCells = 42
	}
	weeks := totalCells / 7
	var gridDays []time.Time
	for d := 0; d < totalCells; d++ {
		gridDays = append(gridDays, startDay.AddDate(0, 0, d))
	}

	gridKey := cursor.Format("2006-01")
	slideX := float32(s.calAnimDir) * float32(tok.Spacing24)

	gridBg := tok.Surface
	if tok.LiquidGlass {
		gridBg = tok.Surface.Alpha(0.84)
	}
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(gridBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	gridBox := ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(gridBg), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.8)), style.Overflow(style.Clip))
	if !s.IsMobileLayout() {
		// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		gridBox.Grow(1).MinHeight(0)
	}
	gridBox.Children(func() {
		// Apple right-aligned weekday column headers above a crisp hairline separator
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(gridBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Gap(0), style.Padding(float32(tok.Spacing4), 0), style.Background(gridBg)).Children(func() {
			for idx, wd := range []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"} {
				txtCol := tok.TextMuted
				if idx >= 5 {
					txtCol = tok.TextMuted.Alpha(.75)
				}
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.End), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8))).Children(func() {
					components.Text(wd).FontSize(float32(tok.TextMeta)).Bold().TextColor(txtCol)
				})
			}
		})
		// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))

		// Animated month grid body
		gridBody := ui.Column().Key("cal-month-"+gridKey).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(0))
		if slideX != 0 {
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
			// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
			gridBody.Transition(ui.ElementTransition{
				Enter:     &ui.Motion{X: slideX, Opacity: 0},
				Animation: &theme.MotionFluid,
			})
		}
		gridBody.Children(func() {
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			_, availH := c.Size()
			cellMinH := float32(tok.Spacing48) * 1.9
			if s.IsMobileLayout() {
				cellMinH = float32(tok.Spacing48) * 0.95
			} else if compactV || (availH > 0 && availH < 720) {
				cellMinH = float32(tok.Spacing48) * 1.45
			}
			maxShow := 3
			if weeks == 6 || compactV {
				maxShow = 2
			}
			for w := 0; w < weeks; w++ {
				week := gridDays[w*7 : (w+1)*7]
				if w > 0 {
					// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))
				}
				// TODO(mygo 1.0): .MinHeight(cellMinH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(cellMinH), style.Gap(0)).Children(func() {
					for colIdx, day := range week {
						day := day
						if colIdx > 0 {
							// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Height(style.Fill), style.Width(1), style.Background(tok.Border))
						}
						ymd := day.Format("2006-01-02")
						isToday := ymd == todayYMD
						isSelected := ymd == selDateYMD
						inMonth := day.Year() == cursor.Year() && day.Month() == cursor.Month()
						weekend := isWeekend(day.Weekday())
						dayExps := byDate[ymd]
						dayDomainEvs := evByDate[ymd]

						cellBg := tok.Surface
						if weekend {
							cellBg = tok.Elevated
						}
						if isSelected && !isToday {
							cellBg = tok.AccentSoftBg.Mix(cellBg, .5)
						}

						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(cellBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						btn := ui.ButtonBase().Key("cal-"+ymd).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Justify(style.Start), style.Align(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Background(cellBg)).Label("日历格 " + ymd)

						dayClicked := false
						dayDoubleClicked := false
						btn.Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
								// Top bar inside day cell: optional month label + top-right Apple day badge
								mobileCell := s.IsMobileLayout()
								hdrBtn := ui.ButtonBase().Key("cal-hdr-"+ymd).Style(style.Width(style.Fill), style.Justify(style.Start), style.Align(style.Center)).Label(ymd)

								hdrBtn.Children(func() {
									// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
									if mobileCell {
										ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
											if day.Day() == 1 {
												txtColor := tok.Accent
												if isToday {
													txtColor = tok.AccentText
												}
												// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .Radius(float32(tok.Spacing24) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												pill := ui.Box().Key("mob-m1-"+ymd).Style(style.Height(float32(tok.Spacing24)), style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.Spacing24)*0.5), style.Align(style.Center), style.Justify(style.Center))
												if isToday {
													// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
													pill.Background(tok.Accent)
												} else if isSelected {
													// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
													// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
													pill.Background(tok.AccentSoftBg).Border(1, tok.Accent)
												}
												pill.Children(func() {
													components.Text(fmt.Sprintf("%d/%d", day.Month(), day.Day())).
														FontSize(float32(tok.TextMeta)).Bold().TextColor(txtColor).
														FontFeatures("tnum").SingleLine()
												})
											} else {
												s.renderAppleDayNumberBadge(tok, day.Day(), isToday, isSelected, inMonth)
											}
										})
									} else {
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
											if day.Day() == 1 {
												components.Text(fmt.Sprintf("%d月", day.Month())).
													FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Accent)
											}
											ui.Spacer()
											s.renderAppleDayNumberBadge(tok, day.Day(), isToday, isSelected, inMonth)
										})
									}
								})
								// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
								if hdrBtn.DoubleClicked() {
									dayDoubleClicked = true
								}
								// TODO(mygo 1.0): this handler changes dayClicked, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
								hdrBtn.OnClick(func() {
									dayClicked = true
								})
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if s.IsMobileLayout() {
									if len(dayExps) > 0 || len(dayDomainEvs) > 0 {
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Wrap(true), style.Gap(float32(tok.Spacing4)*0.75)).Children(func() {
											shownDots := 0
											for _, exp := range dayExps {
												if shownDots >= 4 {
													break
												}
												_, accentCol, _ := stagePillColors(tok, exp.Stage)
												// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .Background(accentCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Box().Size(float32(tok.Spacing4)*1.5, float32(tok.Spacing4)*1.5).
													Style(style.Radius(float32(tok.ControlRadius)), style.Background(accentCol))
												shownDots++
											}
											for _, dev := range dayDomainEvs {
												if shownDots >= 4 {
													break
												}
												_, dotCol, _ := domainEventColors(tok, dev)
												// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Box().Size(float32(tok.Spacing4)*1.5, float32(tok.Spacing4)*1.5).
													Style(style.Radius(float32(tok.ControlRadius)), style.Background(dotCol))
												shownDots++
											}
										})
									}
								} else {
									shown := 0
									totalCellItems := len(dayExps) + len(dayDomainEvs)
									for _, exp := range dayExps {
										if shown >= maxShow {
											break
										}
										s.renderAppleEventPill(tok, exp, false)
										shown++
									}
									for _, dev := range dayDomainEvs {
										if shown >= maxShow {
											break
										}
										s.renderDomainEventPill(tok, dev)
										shown++
									}
									if totalCellItems > shown {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Textf("还有 +%d 项…", totalCellItems-shown).
											Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Padding(0, float32(tok.Spacing4)))
									}
								}
							})
						})

						// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
						dbl := dayDoubleClicked || btn.DoubleClicked()
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
						if dayClicked || btn.Clicked() {
							now := time.Now()
							if dbl || (s.lastDayClickYMD == ymd && !s.lastDayClickAt.IsZero() && now.Sub(s.lastDayClickAt) <= 450*time.Millisecond) {
								s.lastDayClickYMD = ""
								s.lastDayClickAt = time.Time{}
								s.DayPopoverOpen = false
								s.SelectedDate = ymd
								s.triggerCreateForDate(ymd)
							} else {
								s.lastDayClickYMD = ymd
								s.lastDayClickAt = now
								s.SelectedDate = ymd
								if !s.IsMobileLayout() {
									s.DayPopoverDate = ymd
									s.DayPopoverOpen = true
								} else {
									s.DayPopoverOpen = false
								}
								if !inMonth {
									s.CalendarCursor = ymd
								}
							}
						}
						if ymd == s.DayPopoverDate {
							components.Popover(btn, &s.DayPopoverOpen, func(panel ui.Element) {
								s.renderDayPopover(panel, tok, ymd, dayExps, dayDomainEvs)
							})
						}
						// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if dragged, over := ui.DragOver[fileDragPayload](btn); over && !dragged.IsDir {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							btn.Border(2, tok.Accent)
						}
						// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if dragged, dropped := ui.Drop[fileDragPayload](btn); dropped && !dragged.IsDir && dragged.RelPath != "" {
							if s.OnSetExperimentDate != nil {
								s.OnSetExperimentDate(dragged.RelPath, ymd)
							}
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if dragged, over := ui.DragOver[ExperimentItem](btn); over && dragged.FilePath != "" {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							btn.Border(2, tok.Accent)
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if dragged, dropped := ui.Drop[ExperimentItem](btn); dropped && dragged.FilePath != "" {
							if s.OnSetExperimentDate != nil {
								s.OnSetExperimentDate(dragged.FilePath, ymd)
							}
						}
						kit.ContextMenu(btn, func(m *kit.Menu) {
							if m.Item("在此日新建实验").Chosen() {
								s.SelectedDate = ymd
								s.triggerCreateForDate(ymd)
							}
							if s.OnCreateReagentForDate != nil && m.Item("在此日登记试剂购入…").Chosen() {
								s.SelectedDate = ymd
								s.OnCreateReagentForDate(ymd)
							}
							if s.OnCreateAnimalForDate != nil && m.Item("在此日登记动物入栏 / 收样…").Chosen() {
								s.SelectedDate = ymd
								s.OnCreateAnimalForDate(ymd)
							}
							if s.OnOpenTemplatePicker != nil && m.Item("从模板新建…").Chosen() {
								s.SelectedDate = ymd
								s.OnOpenTemplatePicker(ymd)
							}
						})
					}
				})
			}
		})
	})
}

func (s *Shell) renderAppleDayNumberBadge(tok theme.Tokens, dayNum int, isToday, isSelected, inMonth bool) {
	numStr := fmt.Sprintf("%d", dayNum)
	badgeSize := float32(tok.Spacing24)
	circleRad := badgeSize * 0.5
	if isToday {
		// TODO(mygo 1.0): .Radius(circleRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key("today-pill").Size(badgeSize, badgeSize).Style(style.Radius(circleRad), style.Background(tok.Accent), style.Align(style.Center), style.Justify(style.Center), ui.Animate(&ui.Transition{Animation: theme.MotionSnappy, Position: true, Size: true, Colors: true, Shadow: true})).Children(func() {
			components.Text(numStr).FontSize(float32(tok.TextMeta)).Bold().
				TextColor(tok.AccentText).FontFeatures("tnum")
		})
		return
	}
	if isSelected {
		// TODO(mygo 1.0): .Radius(circleRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		ui.Box().Key("sel-pill").Size(badgeSize, badgeSize).Style(style.Radius(circleRad), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent), style.Align(style.Center), style.Justify(style.Center)).
			Transition(theme.SharedPillTransition("cal-selected-circle")).Children(func() {
			components.Text(numStr).FontSize(float32(tok.TextMeta)).Bold().
				TextColor(tok.Accent).FontFeatures("tnum")
		})
		return
	}
	numColor := tok.Text
	if !inMonth {
		numColor = tok.TextMuted.Alpha(.5)
	}
	ui.Box().Size(badgeSize, badgeSize).Style(style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		components.Text(numStr).FontSize(float32(tok.TextMeta)).
			TextColor(numColor).FontFeatures("tnum")
	})
}

func (s *Shell) renderAppleEventPill(tok theme.Tokens, exp ExperimentItem, showDuration bool) {
	bg, bar, fg := stagePillColors(tok, exp.Stage)
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.35) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	pill := ui.Row().Key("cal-pill-"+exp.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)*0.35, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		// TODO(mygo 1.0): .Width(float32(tok.Spacing4) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) * 0.35) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(bar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(float32(tok.Spacing4)*0.75), style.Height(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)*0.35), style.Background(bar), style.NoShrink(true))
		components.Text(exp.Title).FontSize(float32(tok.TextMeta)).TextColor(fg).
			SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if showDuration && exp.DurationMin > 0 {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(formatMinutesCompact(exp.DurationMin)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(fg), style.FontFeatures("tnum"), style.NoShrink(true))
		}
	})
	if exp.FilePath != "" {
		pill.Drag(exp)
		kit.ContextMenu(pill, func(m *kit.Menu) {
			if m.Item("打开").Chosen() {
				s.openExperiment(exp)
			}
			if m.Item("向右分屏打开").Chosen() {
				s.openExperimentInSplit(exp)
			}
			if s.OnVaultDuplicate != nil && m.Item("创建副本到今天").Chosen() {
				s.OnVaultDuplicate(exp.FilePath, s.resolvedToday().Format("2006-01-02"))
			}
			if s.OnSetExperimentDate != nil && m.Item("清除排期日期").Chosen() {
				s.OnSetExperimentDate(exp.FilePath, "")
			}
			if len(s.VaultFolders) > 0 && s.OnVaultMove != nil {
				m.Group("移动至项目", func(sub *kit.Menu) {
					if sub.Item("根目录 /").Chosen() {
						s.OnVaultMove(exp.FilePath, "")
					}
					for _, dir := range s.VaultFolders {
						dir := dir
						if sub.Item(dir).Chosen() {
							s.OnVaultMove(exp.FilePath, dir)
						}
					}
				})
			}
			m.Separator()
			if s.OnVaultDelete != nil && m.Item("删除").Chosen() {
				s.OnVaultDelete(exp.FilePath)
			}
		})
	}
}

func domainEventColors(tok theme.Tokens, ev schedule.Event) (bg, bar, fg style.Color) {
	if ev.Done {
		return tok.Elevated, tok.BorderStrong, tok.TextMuted
	}
	switch ev.Severity {
	case schedule.SeverityDanger:
		return tok.DangerBg, tok.Danger, tok.DangerText
	case schedule.SeverityWarning:
		return tok.WarningBg, tok.Warning, tok.WarningText
	case schedule.SeveritySuccess:
		return tok.SuccessBg, tok.Success, tok.SuccessText
	default:
		if ev.Domain == schedule.DomainReagent {
			return tok.InfoBg, tok.Accent, tok.InfoText
		}
		return tok.AccentSoftBg, tok.Accent, tok.AccentText
	}
}

func domainEventIcon(ev schedule.Event) *ui.SVG {
	if ev.Domain == schedule.DomainVivarium {
		return lucide.PawPrint()
	}
	if ev.Domain == schedule.DomainReagent {
		return lucide.Package()
	}
	return lucide.FlaskConical()
}

func (s *Shell) renderDomainEventPill(tok theme.Tokens, ev schedule.Event) {
	bg, bar, fg := domainEventColors(tok, ev)
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.35) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	btn := ui.ButtonBase().Key("cal-dom-"+ev.ID).Style(style.Width(style.Fill), style.Justify(style.Start), style.Padding(float32(tok.Spacing4)*0.35, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(bg)).Label(ev.Title)
	btn.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): .Width(float32(tok.Spacing4) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) * 0.35) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(bar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(tok.Spacing4)*0.75), style.Height(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)*0.35), style.Background(bar), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(bar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(domainEventIcon(ev)).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(bar), style.NoShrink(true))
			components.Text(ev.Title).FontSize(float32(tok.TextMeta)).TextColor(fg).
				SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			if ev.Done {
				// TODO(mygo 1.0): .TextColor(tok.Success) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.Check()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.Success), style.NoShrink(true))
			}
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if btn.Clicked() && s.OnOpenScheduleEvent != nil {
		s.DayPopoverOpen = false
		s.OnOpenScheduleEvent(ev)
	}
}

func (s *Shell) renderAppleWeekTimeGrid(tok theme.Tokens, cursor time.Time, todayYMD, selDateYMD string, byDate map[string][]ExperimentItem, evByDate map[string][]schedule.Event) {
	c := ui.Current()
	wStart := cursor.AddDate(0, 0, -weekdayMondayIndex(cursor.Weekday()))
	days := make([]time.Time, 7)
	for i := 0; i < 7; i++ {
		days[i] = wStart.AddDate(0, 0, i)
	}
	gutterW := float32(tok.Spacing48) + float32(tok.Spacing8)

	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
		// 1. Day Header Row
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Background(tok.Surface), style.Gap(0), style.Padding(float32(tok.Spacing4), 0)).Children(func() {
			// TODO(mygo 1.0): .Width(gutterW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(gutterW), style.NoShrink(true))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, day := range days {
				day := day
				ymd := day.Format("2006-01-02")
				isToday := ymd == todayYMD
				isSel := ymd == selDateYMD
				dayExps := byDate[ymd]
				// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Height(style.Fill), style.Width(1), style.Background(tok.Border))
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				hdrBtn := ui.ButtonBase().Key("wk-hdr-"+ymd).Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8))).Label(ymd)

				hdrBtn.Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						components.Text("周" + weekdayCNShort(day.Weekday())).
							FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
						s.renderAppleDayNumberBadge(tok, day.Day(), isToday, isSel, true)
					})
				})
				// TODO(mygo 1.0): this handler changes s.SelectedDate, s.DayPopoverDate, s.DayPopoverOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				hdrBtn.OnClick(func() {
					s.SelectedDate = ymd
					if !s.IsMobileLayout() {
						s.DayPopoverDate = ymd
						s.DayPopoverOpen = true
					}
				})
				if ymd == s.DayPopoverDate {
					components.Popover(hdrBtn, &s.DayPopoverOpen, func(panel ui.Element) {
						s.renderDayPopover(panel, tok, ymd, dayExps, evByDate[ymd])
					})
				}
			}
		})
		// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))

		// 2. All-Day / Unscheduled Hour Strip
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Background(tok.Elevated), style.Gap(0)).Children(func() {
			// TODO(mygo 1.0): .Width(gutterW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(gutterW), style.NoShrink(true), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.Center), style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("全天").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, day := range days {
				day := day
				ymd := day.Format("2006-01-02")
				// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Height(style.Fill), style.Width(1), style.Background(tok.Border))
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing4)), style.Gap(float32(tok.Spacing4))).Children(func() {
					allDay := filterAllDayExps(byDate[ymd])
					for _, exp := range allDay {
						exp := exp
						pillBtn := ui.ButtonBase().Key("wk-allday-"+exp.ID).Style(style.Width(style.Fill), style.Justify(style.Start)).Label(exp.Title)
						pillBtn.Children(func() {
							s.renderAppleEventPill(tok, exp, true)
						})
						pillBtn.OnClick(func() {
							s.openExperiment(exp)
						})
					}
					for _, dev := range evByDate[ymd] {
						s.renderDomainEventPill(tok, dev)
					}
				})
			}
		})
		// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border))

		// 3. Scrollable 07:00 – 22:00 Hourly Axis (UI-09 & UI-18: full-width continuous timeline
		// with gentle 30-minute magnetic snap across all 7 weekday columns).
		curHour := s.CurrentHour
		if curHour <= 0 {
			now := time.Now()
			curHour = float32(now.Hour()) + float32(now.Minute())/60.0
		}
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, availH := c.Size()
		const startHr = 7
		const endHr = 22
		rowCount := float32(endHr - startHr + 1)
		rowH := float32(tok.Spacing48)
		if availH > 260 {
			fitH := (availH - 220) / rowCount
			if fitH > rowH {
				rowH = fitH
			}
		}
		totalGridH := rowH * rowCount

		ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
			// UI-04: Virtualized single-canvas week hourly grid with quantized HandleInput —
			// updates hover state only when the 5-min/30-min snapped line actually changes so
			// horizontal pointer sweeps across columns cost zero full-window rebuilds.
			// TODO(mygo 1.0): .Height(totalGridH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			axisBox := ui.Box().Key("wk-axis-canvas").Style(style.Width(style.Fill), style.Height(totalGridH))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if s.AnyModalOpen() || !axisBox.Hovered() {
				s.weekHoverOn = false
			}
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			axisBox.HandleInput(func(ev ui.InputEvent) bool {
				// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
				switch ev.Kind {
				case ui.InputPointerDown:
					s.weekHoverX = ev.X
					s.weekHoverY = ev.Y
					return false
				case ui.InputPointerMove:
					s.weekHoverX = ev.X
					if s.AnyModalOpen() || ev.Y < 0 || ev.Y > totalGridH {
						wasOn := s.weekHoverOn
						s.weekHoverOn = false
						return wasOn
					}
					nextMins, nextSnapped, _ := weekGridYToMinutes(ev.Y, rowH, startHr, endHr)
					if s.weekHoverOn && nextMins == s.weekHoverMins && nextSnapped == s.weekHoverSnapped {
						return false
					}
					s.weekHoverOn = true
					s.weekHoverY = ev.Y
					s.weekHoverMins = nextMins
					s.weekHoverSnapped = nextSnapped
					return true
				}
				return false
			})

			// Single GPU Draw pass for all 7 day columns, hour lines, time labels, and current-time line.
			axisBox.Draw(func(p *ui.Painter, r ui.Rect) {
				gridW := r.W - gutterW
				if gridW <= 0 {
					return
				}
				colW := gridW / 7.0
				// 1. Column weekend shading + vertical separators
				for dIdx, day := range days {
					colX := r.X + gutterW + float32(dIdx)*colW
					if isWeekend(day.Weekday()) {
						p.Fill(ui.Rect{X: colX, Y: r.Y, W: colW, H: r.H}, tok.Elevated, 0)
					}
					p.Fill(ui.Rect{X: colX, Y: r.Y, W: 1, H: r.H}, tok.Border, 0)
				}
				// 2. Horizontal hour dividers (07:00 .. 22:00)
				for hr := startHr; hr <= endHr; hr++ {
					y := r.Y + float32(hr-startHr)*rowH
					if hr > startHr {
						p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 1}, tok.Border, 0)
					}
				}
				// Closing bottom hairline
				p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, tok.Border.Alpha(0.6), 0)

				// 3. Today's live red current-time indicator
				if curHour >= float32(startHr) && curHour <= float32(endHr+1) {
					for dIdx, day := range days {
						if day.Format("2006-01-02") == todayYMD {
							cy := r.Y + (curHour-float32(startHr))*rowH
							colX := r.X + gutterW + float32(dIdx)*colW
							dotR := float32(tok.Spacing4)
							p.Fill(ui.Rect{X: colX - dotR, Y: cy - dotR, W: dotR * 2, H: dotR * 2}, tok.Danger, dotR)
							p.Fill(ui.Rect{X: colX, Y: cy - 0.75, W: colW, H: 1.5}, tok.Danger, 0)
							break
						}
					}
				}
			})

			// Mount accessible left hour gutter labels (16 static labels) + real buttons ONLY for scheduled hourly events.
			axisBox.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(0)).Children(func() {
					// TODO(mygo 1.0): .Width(gutterW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(gutterW), style.Height(style.Fill), style.NoShrink(true), style.Gap(0)).Children(func() {
						for hr := startHr; hr <= endHr; hr++ {
							// TODO(mygo 1.0): .Height(rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Height(rowH), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.Start), style.Justify(style.End)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Textf("%02d:00", hr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
							})
						}
					})
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, day := range days {
						day := day
						ymd := day.Format("2006-01-02")
						ui.Box().Key("wk-col-"+ymd).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
							for _, exp := range byDate[ymd] {
								exp := exp
								if exp.StartHour < float32(startHr) || exp.StartHour > float32(endHr)+0.95 {
									continue
								}
								topY := (exp.StartHour - float32(startHr)) * rowH
								bg, bar, fg := stagePillColors(tok, exp.Stage)
								// TODO(mygo 1.0): .Left(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Right(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Top(topY + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								blk := ui.ButtonBase().Key("wk-hr-"+exp.ID).Style(style.Position(style.Absolute), style.Left(float32(tok.Spacing4)), style.Right(float32(tok.Spacing4)), style.Top(topY+2), style.Justify(style.Start), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(bg)).Label(exp.Title)
								blk.Children(func() {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										// TODO(mygo 1.0): .Width(float32(tok.Spacing4) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Height(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) * 0.35) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Background(bar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Box().Style(style.Width(float32(tok.Spacing4)*0.75), style.Height(float32(tok.Spacing16)), style.Radius(float32(tok.ControlRadius)*0.35), style.Background(bar), style.NoShrink(true))
										components.Text(exp.Title).FontSize(float32(tok.TextMeta)).Bold().
											TextColor(fg).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
										if exp.DurationMin > 0 {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(formatMinutesCompact(exp.DurationMin)).
												Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(fg), style.FontFeatures("tnum"), style.NoShrink(true))
										}
									})
								})
								blk.OnClick(func() {
									s.openExperiment(exp)
								})
							}
						})
					}
				})
			})

			// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
			if !s.AnyModalOpen() && axisBox.DoubleClicked() && s.weekHoverX > gutterW {
				bounds := axisBox.LayoutBounds()
				gridW := bounds.W - gutterW
				if gridW > 0 {
					dIdx := int((s.weekHoverX - gutterW) / (gridW / 7.0))
					if dIdx >= 0 && dIdx < 7 {
						ymd := days[dIdx].Format("2006-01-02")
						s.SelectedDate = ymd
						totalMins, _, _ := weekGridYToMinutes(s.weekHoverY, rowH, startHr, endHr)
						startHHMM := fmt.Sprintf("%02d:%02d", totalMins/60, totalMins%60)
						s.weekHoverOn = false
						s.triggerCreateForDateTime(ymd, startHHMM)
					}
				}
			}

			// Smooth click-through hover timeline with gentle ±7px 30-min snap and 5-min fine precision (:05/:15...).
			axisBox.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if s.AnyModalOpen() || !s.weekHoverOn || s.weekHoverY < 0 || s.weekHoverY > totalGridH {
					return
				}
				totalMins, snapped, lineY := weekGridYToMinutes(s.weekHoverY, rowH, startHr, endHr)
				timeLbl := fmt.Sprintf("%02d:%02d", totalMins/60, totalMins%60)
				yAbs := r.Y + lineY
				lineRect := ui.Rect{X: r.X + gutterW, Y: yAbs - 0.75, W: r.W - gutterW, H: 1.5}
				p.Fill(lineRect, tok.Accent.Alpha(0.75), 0)
				dotR := float32(3)
				if snapped {
					dotR = 4
				}
				p.Fill(ui.Rect{X: r.X + gutterW - dotR, Y: yAbs - dotR, W: dotR * 2, H: dotR * 2}, tok.Accent, dotR)
				pillW := gutterW - float32(tok.Spacing8)
				pillH := float32(tok.Spacing16) + 2
				pillX := r.X + float32(tok.Spacing4)
				pillY := yAbs - pillH*0.5
				if pillY < r.Y {
					pillY = r.Y
				}
				p.Fill(ui.Rect{X: pillX, Y: pillY, W: pillW, H: pillH}, tok.Accent, float32(tok.ControlRadius))
				fontPx := float32(tok.TextMeta) - 1
				p.Text(pillX+float32(tok.Spacing4), pillY+(pillH-fontPx)*0.42, timeLbl, fontPx, tok.AccentText)
			})
		})
	})
}

func filterAllDayExps(exps []ExperimentItem) []ExperimentItem {
	var out []ExperimentItem
	for _, exp := range exps {
		if exp.StartHour <= 0 {
			out = append(out, exp)
		}
	}
	return out
}

func formatMinutesCompact(min int) string {
	if min < 60 {
		return fmt.Sprintf("%dm", min)
	}
	h := min / 60
	m := min % 60
	if m == 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh%dm", h, m)
}

func (s *Shell) renderDayPopover(panel ui.Element, tok theme.Tokens, ymd string, exps []ExperimentItem, domEvs []schedule.Event) {
	c := ui.Current()
	dateLabel := ymd
	if t, err := time.Parse("2006-01-02", ymd); err == nil {
		dateLabel = fmt.Sprintf("%d 月 %d 日（周%s）", t.Month(), t.Day(), weekdayCNShort(t.Weekday()))
	}
	totalItems := len(exps) + len(domEvs)

	popoverTitle := dateLabel + " · 实验安排"
	if len(domEvs) > 0 {
		popoverTitle = dateLabel + " · 综合日程"
	}

	panelW := float32(tok.Spacing48) * 9.6
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	if vw, _ := c.Size(); vw > 0 && panelW > vw-float32(tok.Spacing24) {
		panelW = max(float32(tok.Spacing48)*5, vw-float32(tok.Spacing24))
	}
	panel.Width(panelW).MaxHeight(float32(tok.Spacing48) * 10.5).
		Transition(theme.AnchoredPopoverTransition()).
		Label(popoverTitle)
	kit.ApplyElevation(panel, tok, kit.ElevationFloating)
	panel.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.CalendarDays()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Accent))
			components.Text(popoverTitle).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).
				SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			kit.Badge(fmt.Sprintf("%d 项", totalItems), components.BadgeOptions{Tone: components.BadgeNeutral})
		})

		if totalItems == 0 {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing8)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing8))).Children(func() {
				components.Text("该日期暂无已安排实验、试剂提醒或动物房节点。").FontSize(float32(tok.TextBody)).TextColor(tok.TextMuted)
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if s.OnCreateForDate != nil || s.OnCreate != nil {
						if components.Button("＋ 在此日新建实验", components.ButtonPrimary).Clicked() {
							s.triggerCreateForDate(ymd)
						}
					}
					if s.OnCreateReagentForDate != nil && components.Button("+ 试剂购入", components.ButtonSecondary).Clicked() {
						s.DayPopoverOpen = false
						s.OnCreateReagentForDate(ymd)
					}
					if s.OnCreateAnimalForDate != nil && components.Button("+ 动物入栏", components.ButtonSecondary).Clicked() {
						s.DayPopoverOpen = false
						s.OnCreateAnimalForDate(ymd)
					}
				})
			})
			return
		}

		// TODO(mygo 1.0): .MaxHeight(float32(tok.Spacing48) * 9.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*9.0)).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
				if len(exps) > 0 {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("实验安排 (%d)", len(exps)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					for _, exp := range exps {
						exp := exp
						s.renderAgendaExperimentRow(tok, exp)
					}
				}
				var reagentEvs, animalEvs []schedule.Event
				for _, ev := range domEvs {
					if ev.Domain == schedule.DomainReagent {
						reagentEvs = append(reagentEvs, ev)
					} else if ev.Domain == schedule.DomainVivarium {
						animalEvs = append(animalEvs, ev)
					}
				}
				if len(reagentEvs) > 0 {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("试剂购入与效期 (%d)", len(reagentEvs)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					for _, ev := range reagentEvs {
						s.renderAgendaDomainEventRow(tok, ev)
					}
				}
				if len(animalEvs) > 0 {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("动物房节点 (%d)", len(animalEvs)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
					for _, ev := range animalEvs {
						s.renderAgendaDomainEventRow(tok, ev)
					}
				}
			})
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s.OnCreateForDate != nil || s.OnCreate != nil || s.OnCreateReagentForDate != nil || s.OnCreateAnimalForDate != nil {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				if s.OnCreateForDate != nil || s.OnCreate != nil {
					if components.Button("＋ 在此日新建实验", components.ButtonSecondary).Clicked() {
						s.triggerCreateForDate(ymd)
					}
				}
				if s.OnCreateReagentForDate != nil && components.Button("+ 登记试剂购入", components.ButtonGhost).Clicked() {
					s.DayPopoverOpen = false
					s.OnCreateReagentForDate(ymd)
				}
				if s.OnCreateAnimalForDate != nil && components.Button("+ 登记动物入栏", components.ButtonGhost).Clicked() {
					s.DayPopoverOpen = false
					s.OnCreateAnimalForDate(ymd)
				}
			})
		}
	})
}

func (s *Shell) renderAgendaDomainEventRow(tok theme.Tokens, ev schedule.Event) {
	bg, bar, fg := domainEventColors(tok, ev)
	tone := components.BadgeNeutral
	switch ev.Severity {
	case schedule.SeverityDanger:
		tone = components.BadgeDanger
	case schedule.SeverityWarning:
		tone = components.BadgeWarning
	case schedule.SeveritySuccess:
		tone = components.BadgeSuccess
	default:
		tone = components.BadgeAccent
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("agenda-dom-"+ev.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		mainBtn := ui.ButtonBase().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).Label(ev.Title)
		mainBtn.Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(float32(tok.Spacing24), float32(tok.Spacing24)).
					Style(style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(bar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(domainEventIcon(ev)).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(bar))
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						components.Text(ev.Title).FontSize(float32(tok.TextBody)).Bold().TextColor(fg).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						kit.Badge(schedule.KindLabel(ev.Kind), components.BadgeOptions{Tone: tone})
					})
					if ev.Subtitle != "" {
						components.Text(ev.Subtitle).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine().Ellipsis("…")
					}
				})
			})
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if mainBtn.Clicked() && s.OnOpenScheduleEvent != nil {
			s.DayPopoverOpen = false
			s.OnOpenScheduleEvent(ev)
		}
		if ev.MilestoneID != "" && s.OnToggleScheduleEventDone != nil {
			btnLbl := "✓ 完成"
			if ev.Done {
				btnLbl = "已完成"
			}
			if components.Button(btnLbl, components.ButtonSecondary).Clicked() {
				s.OnToggleScheduleEventDone(ev)
			}
		}
	})
}

func (s *Shell) renderAgendaExperimentRow(tok theme.Tokens, exp ExperimentItem) {
	detailLine := exp.Summary
	switch exp.Stage {
	case StageDraft:
		hint := exp.GapHint
		if hint == "" {
			hint = "方案尚不完整"
		}
		detailLine = "缺口：" + hint
	case StageReady:
		if detailLine == "" {
			detailLine = "方案已就绪，可直接开始实验"
		}
	case StageInProgress:
		if detailLine == "" {
			detailLine = "实验进行中，进入运行台录入实测"
		}
	case StageCompleted:
		if detailLine == "" {
			detailLine = "实验已完成，可查阅记录并导出 PDF"
		}
	}

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("agenda-"+exp.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		mainBtn := ui.ButtonBase().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start)).Label("打开 " + exp.Title)
		mainBtn.Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(float32(tok.Spacing24), float32(tok.Spacing24)).
					Style(style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(stageIcon(exp.Stage)).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.Accent))
				})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						components.Text(exp.Title).FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text).
							SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						components.Badge(StageLabel(exp.Stage), components.BadgeOptions{Tone: stageTone(exp.Stage)})
					})
					components.Text(detailLine).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
						SingleLine().Ellipsis("…")
				})
			})
		})
		mainBtn.OnClick(func() {
			if exp.IsDerivedStep {
				s.dispatchOpenIntent(OpenExperimentIntent{
					FilePath: exp.FilePath,
					Title:    exp.Title,
					StepID:   exp.StepID,
					Mode:     OpenModeLab,
				})
			} else {
				s.openExperiment(exp)
			}
		})

		splitBtn := components.IconButton(lucide.Columns2(), "在右侧分屏中打开", components.IconButtonCompact)
		if splitBtn.Clicked() {
			s.openExperimentInSplit(exp)
		}

		if s.OnRescheduleExperiment != nil && exp.FilePath != "" && exp.Stage != StageCompleted {
			if components.Button("调期", components.ButtonGhost).Clicked() {
				s.DayPopoverOpen = false
				s.rescheduleRelPath = exp.FilePath
				s.rescheduleTitle = exp.Title
				s.rescheduleDate = exp.Date
				if exp.StartHour > 0 {
					hr := int(exp.StartHour)
					mn := int((exp.StartHour-float32(hr))*60 + 0.5)
					s.rescheduleTime = fmt.Sprintf("%02d:%02d", hr, mn)
				} else {
					s.rescheduleTime = "09:00"
				}
				s.rescheduleOpen = true
			}
		}

		switch exp.Stage {
		case StageDraft:
			if components.Button("继续设计", components.ButtonSecondary).Clicked() {
				s.openExperiment(exp)
			}
		case StageReady:
			if exp.DesignID != "" && s.OnQuickStartRun != nil {
				if components.Button("开始实验", components.ButtonSecondary).Clicked() {
					s.DayPopoverOpen = false
					s.OnQuickStartRun(exp.DesignID)
				}
			} else if components.Button("打开", components.ButtonSecondary).Clicked() {
				s.openExperiment(exp)
			}
		case StageInProgress:
			if components.Button("继续运行", components.ButtonSecondary).Clicked() {
				s.dispatchOpenIntent(OpenExperimentIntent{
					FilePath: exp.FilePath,
					Title:    exp.Title,
					StepID:   firstNonEmptyStr(exp.StepID, exp.ResumeStepID),
					Mode:     OpenModeLab,
				})
			}
		case StageCompleted:
			if components.Button("查看记录", components.ButtonSecondary).Clicked() {
				s.dispatchOpenIntent(OpenExperimentIntent{
					FilePath: exp.FilePath,
					Title:    exp.Title,
					Mode:     OpenModeReview,
				})
			}
		}
	})
}

// weekGridYToMinutes maps a vertical pixel offset inside the week-grid time body
// to clock minutes, snapping within ±7 px of :00/:30 slots and resolving to
// 5-minute increments everywhere else. Hover preview and double-click creation
// share this helper so clicking always creates at the exact previewed time.
func weekGridYToMinutes(y, rowH float32, startHr, endHr int) (totalMins int, snapped bool, displayY float32) {
	if rowH <= 0 {
		return startHr * 60, true, 0
	}
	halfH := rowH * 0.5
	nearestStep := float32(math.Round(float64(y / halfH)))
	snapY := nearestStep * halfH
	if abs32Cal(y-snapY) <= 7 {
		totalMins = int(nearestStep)*30 + startHr*60
		snapped = true
		displayY = snapY
	} else {
		totalMins = int(math.Round(float64(y/rowH)*12.0))*5 + startHr*60
		displayY = y
	}
	minMins := startHr * 60
	maxMins := endHr*60 + 55
	if totalMins < minMins {
		totalMins = minMins
	}
	if totalMins > maxMins {
		totalMins = maxMins
	}
	return totalMins, snapped, displayY
}

func abs32Cal(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func (s *Shell) renderTodayAgendaStrip(tok theme.Tokens) {
	ag := s.TodayAgenda
	total := len(ag.TodayActions) + len(ag.OverdueIncomplete) + len(ag.Waiting) + len(ag.Unscheduled)
	if total == 0 {
		return
	}
	dayProj := vault.DayAgendaProjection{
		TargetDate:        s.resolvedToday().Format("2006-01-02"),
		DateActions:       ag.TodayActions,
		OverdueIncomplete: ag.OverdueIncomplete,
		Waiting:           ag.Waiting,
		Unscheduled:       ag.Unscheduled,
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("cal-today-agenda").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			components.Text("今日实验").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
			summary := fmt.Sprintf("今日操作 %d · 未完成 %d · 等待 %d · 待安排 %d",
				len(ag.TodayActions), len(ag.OverdueIncomplete), len(ag.Waiting), len(ag.Unscheduled))
			components.Text(summary).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
			ui.Spacer()

			// Quick human-first resume CTA for top overdue or today actionable entry
			var topAction *vault.AgendaEntry
			if len(ag.OverdueIncomplete) > 0 {
				topAction = &ag.OverdueIncomplete[0]
			} else if len(ag.TodayActions) > 0 {
				topAction = &ag.TodayActions[0]
			}
			if topAction != nil {
				lbl := "继续运行：" + topAction.DocTitle
				if components.Button(lbl, components.ButtonSecondary).Clicked() {
					s.dispatchOpenIntent(OpenExperimentIntent{
						FilePath: topAction.RelPath,
						Title:    topAction.DocTitle,
						StepID:   firstNonEmptyStr(topAction.StepID, topAction.ResumeStepID),
						Mode:     OpenModeLab,
					})
				}
			}

			toggleLbl := "展开今日议程"
			if s.TodayAgendaOpen {
				toggleLbl = "收起议程"
			}
			if components.Button(toggleLbl, components.ButtonGhost).Clicked() {
				s.TodayAgendaOpen = !s.TodayAgendaOpen
			}
		})

		if !s.TodayAgendaOpen {
			return
		}

		s.renderAgendaProjectionBuckets(tok, dayProj, agendaBucketRenderOpts{
			keyPrefix:          "ag",
			todayHeading:       "今日需要操作",
			overdueHeading:     "未完成",
			waitingHeading:     "正在等待",
			unscheduledHeading: "待安排实验",
			flatPaperRows:      false,
			unscheduledAsChips: true,
		})
	})
}

type agendaBucketRenderOpts struct {
	keyPrefix          string
	todayHeading       string
	completedHeading   string
	overdueHeading     string
	waitingHeading     string
	unscheduledHeading string
	flatPaperRows      bool
	unscheduledAsChips bool
	showEmptyDateNote  bool
	selectedDateYMD    string
}

func (s *Shell) renderAgendaProjectionBuckets(tok theme.Tokens, ag vault.DayAgendaProjection, opts agendaBucketRenderOpts) {
	renderBucket := func(key, heading string, items []vault.AgendaEntry, mode OpenMode, isWarning bool) {
		if len(items) == 0 {
			return
		}
		// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key(opts.keyPrefix+"-blk-"+key).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			hdCol := tok.TextMuted
			if isWarning {
				hdCol = tok.WarningText
			}
			components.Text(fmt.Sprintf("%s (%d)", heading, len(items))).
				FontSize(float32(tok.TextMeta)).Bold().TextColor(hdCol).FontFeatures("tnum")
			for idx, it := range items {
				it := it
				if idx > 0 && opts.flatPaperRows {
					// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				rowBg := tok.Elevated
				if opts.flatPaperRows {
					rowBg = style.Transparent
				}
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(rowBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				rowBtn := ui.ButtonBase().Key(fmt.Sprintf("%s-it-%s-%d", opts.keyPrefix, key, idx)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(rowBg), style.Justify(style.Start)).Label(it.DocTitle + " " + it.StepTitle)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if opts.flatPaperRows && rowBtn.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					rowBtn.Background(tok.GhostHover)
				}
				rowBtn.Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						if opts.flatPaperRows {
							dotCol := tok.Accent
							switch {
							case isWarning:
								dotCol = tok.Warning
							case mode == OpenModeReview:
								dotCol = tok.Success
							case key == "wait":
								dotCol = tok.TextMuted
							}
							// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(dotCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Size(float32(tok.Spacing4)*1.5, float32(tok.Spacing4)*1.5).
								Style(style.Radius(float32(tok.PillRadius)), style.Background(dotCol), style.NoShrink(true))
						}
						components.Text(it.DocTitle).FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).SingleLine()
						if it.StepTitle != "" && it.StepTitle != it.DocTitle {
							components.Text("· " + it.StepTitle).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
								SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						} else {
							ui.Spacer()
						}
						if !it.ForecastAt.IsZero() && !it.ForecastAt.Equal(it.PlannedAt) {
							components.Text("预计 " + it.ForecastAt.Format("15:04")).
								FontSize(float32(tok.TextMeta)).TextColor(tok.Accent).FontFeatures("tnum")
						} else if !it.PlannedAt.IsZero() {
							components.Text(it.PlannedAt.Format("15:04")).
								FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
						} else if isWarning && it.DocDate != "" {
							components.Text(it.DocDate).
								FontSize(float32(tok.TextMeta)).TextColor(tok.WarningText).FontFeatures("tnum")
						}
						if it.ChecksTotal > 0 {
							components.Text(fmt.Sprintf("%d/%d", it.ChecksDone, it.ChecksTotal)).
								FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum")
						}
					})
				})
				components.Tooltip(rowBtn, firstNonEmptyStr(it.DocTitle+" · "+it.StepTitle, it.DocTitle))
				rowBtn.OnClick(func() {
					s.dispatchOpenIntent(OpenExperimentIntent{
						FilePath: it.RelPath,
						Title:    it.DocTitle,
						StepID:   firstNonEmptyStr(it.StepID, it.ResumeStepID),
						Mode:     mode,
					})
				})
			}
		})
	}

	if opts.showEmptyDateNote && len(ag.DateActions) == 0 && len(ag.DateCompleted) == 0 {
		// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key(opts.keyPrefix+"-empty-date").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing8)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			kit.IconBox(tok, lucide.CalendarDays(), tok.TextMuted)
			components.Text("该日暂无安排的实验").FontSize(float32(tok.TextData)).
				TextColor(tok.TextMuted).Grow(1).MinWidth(0)
			if opts.selectedDateYMD != "" && (s.OnCreateForDate != nil || s.OnCreate != nil) {
				if components.Button("安排到该日", components.ButtonGhost).Clicked() {
					s.triggerCreateForDate(opts.selectedDateYMD)
				}
			}
		})
	}

	if opts.todayHeading != "" {
		renderBucket("today", opts.todayHeading, ag.DateActions, OpenModeLab, false)
	}
	if opts.completedHeading != "" {
		renderBucket("completed", opts.completedHeading, ag.DateCompleted, OpenModeReview, false)
	}
	if opts.overdueHeading != "" {
		renderBucket("overdue", opts.overdueHeading, ag.OverdueIncomplete, OpenModeLab, true)
	}
	if opts.waitingHeading != "" {
		renderBucket("wait", opts.waitingHeading, ag.Waiting, OpenModeLab, false)
	}

	if len(ag.Unscheduled) > 0 && opts.unscheduledHeading != "" {
		// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key(opts.keyPrefix+"-blk-unsched").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			components.Text(fmt.Sprintf("%s (%d)", opts.unscheduledHeading, len(ag.Unscheduled))).
				FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).FontFeatures("tnum")
			if opts.unscheduledAsChips {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
					for idx, u := range ag.Unscheduled {
						u := u
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						chip := ui.ButtonBase().Key(fmt.Sprintf("%s-un-%d", opts.keyPrefix, idx)).
							Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border)).
							Label(u.Title)
						chip.Children(func() {
							components.Text(u.Title).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
						})
						chip.OnClick(func() {
							s.dispatchOpenIntent(OpenExperimentIntent{
								FilePath: u.RelPath,
								Title:    u.Title,
								Mode:     OpenModeEdit,
							})
						})
					}
				})
				return
			}
			for idx, u := range ag.Unscheduled {
				u := u
				if idx > 0 {
					// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				rowBtn := ui.ButtonBase().Key(fmt.Sprintf("%s-un-%d", opts.keyPrefix, idx)).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Justify(style.Start)).Label(u.Title)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if rowBtn.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					rowBtn.Background(tok.GhostHover)
				}
				rowBtn.Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						kit.IconBox(tok, lucide.FlaskConical(), tok.TextMuted)
						components.Text(u.Title).FontSize(float32(tok.TextData)).TextColor(tok.Text).
							SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						if u.Folder != "" {
							components.Text(u.Folder).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
						}
					})
				})
				components.Tooltip(rowBtn, firstNonEmptyStr(u.RelPath, u.Title))
				rowBtn.OnClick(func() {
					s.dispatchOpenIntent(OpenExperimentIntent{
						FilePath: u.RelPath,
						Title:    u.Title,
						Mode:     OpenModeEdit,
					})
				})
			}
		})
	}
}

func (s *Shell) renderRescheduleDialog(tok theme.Tokens) {
	open := s.rescheduleOpen
	ui.Box().Key("cal-resched-dlg").Children(func() {
		components.Dialog(&open, components.DialogOptions{Label: "调整实验计划时间"}, func(panel ui.Element) {
			panel.Width(float32(tok.Spacing48) * 9).Padding(float32(tok.Spacing16)).Gap(float32(tok.Spacing12))
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.Children(func() {
				components.Text("调整计划时间 · " + s.rescheduleTitle).
					FontSize(float32(tok.TextSection)).Bold().TextColor(tok.Text)
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
						components.Text("计划日期 (YYYY-MM-DD)").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
						components.TextBox(&s.rescheduleDate, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD").FillWidth()
					})
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(float32(tok.Spacing48)*2.5), style.Gap(float32(tok.Spacing4))).Children(func() {
						components.Text("开始时间 (HH:MM)").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
						components.TextBox(&s.rescheduleTime, components.TextBoxOptions{}).Placeholder("09:00").FillWidth()
					})
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if s.OnPreviewReschedule != nil {
					preview := s.OnPreviewReschedule(s.rescheduleRelPath, s.rescheduleDate, s.rescheduleTime)
					if preview != "" {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle)).Children(func() {
							components.Text(preview).FontSize(float32(tok.TextMeta)).TextColor(tok.Text)
						})
					}
				}
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(float32(tok.Spacing8))).Children(func() {
					if components.Button("取消", components.ButtonGhost).Clicked() {
						s.rescheduleOpen = false
					}
					if components.Button("应用计划时间", components.ButtonPrimary).Clicked() {
						if s.OnRescheduleExperiment != nil {
							s.OnRescheduleExperiment(s.rescheduleRelPath, s.rescheduleDate, s.rescheduleTime)
						}
						s.rescheduleOpen = false
					}
				})
			})
		})
	})
	if !open {
		s.rescheduleOpen = false
	}
}
