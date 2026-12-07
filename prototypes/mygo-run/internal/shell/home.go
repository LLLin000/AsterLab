package shell

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

const homeWideTwoColBreakpoint = float32(820)

type homeResumeCandidate struct {
	RelPath   string
	Title     string
	StepID    string
	StepTitle string
	Badge     string
	Meta      string
	IsOverdue bool
}

type homeRecentItem struct {
	RelPath string
	Title   string
	Folder  string
	Date    string
}

func (s *Shell) triggerCreateBlankExperiment() {
	if s.OnCreateBlank != nil {
		s.OnCreateBlank()
		return
	}
	if s.OnVaultCreateFile != nil {
		s.OnVaultCreateFile("", "")
		return
	}
	if s.OnCreate != nil {
		s.OnCreate()
	}
}

func (s *Shell) ensureHomeDate() (time.Time, string) {
	today := s.resolvedToday()
	todayYMD := today.Format("2006-01-02")
	if raw := strings.TrimSpace(s.HomeDate); len(raw) >= 10 {
		if parsed, err := time.ParseInLocation("2006-01-02", raw[:10], today.Location()); err == nil {
			s.HomeDate = parsed.Format("2006-01-02")
			return parsed, s.HomeDate
		}
	}
	s.HomeDate = todayYMD
	return today, todayYMD
}

func (s *Shell) resolveHomeContentWidth(scrollEl ui.Element) float32 {
	c := ui.Current()
	if bw := scrollEl.Bounds().W; bw > 0 {
		return bw
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	winW, _ := c.Size()
	if winW <= 0 {
		return 0
	}
	est := winW
	if s.window == nil || s.window.LeftExpanded() {
		if winW < 1100 {
			est -= 220
		} else {
			est -= 284
		}
	}
	if s.RightOpen {
		if winW < 1100 {
			est -= 220
		} else {
			est -= 380
		}
	}
	if leaves := s.leafCount(); leaves > 1 && s.RootPane != nil && !s.RootPane.Vertical {
		est = est / float32(leaves)
	}
	if est < 0 {
		est = 0
	}
	return est
}

func (s *Shell) resolveHomeAgenda(targetDate, now time.Time) vault.DayAgendaProjection {
	if s.HomeAgendaForDate != nil {
		return s.HomeAgendaForDate(targetDate, now)
	}
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	targetYMD := targetDate.In(loc).Format("2006-01-02")
	nowYMD := now.In(loc).Format("2006-01-02")

	proj := vault.DayAgendaProjection{
		TargetDate:        targetYMD,
		OverdueIncomplete: append([]vault.AgendaEntry(nil), s.TodayAgenda.OverdueIncomplete...),
		Waiting:           append([]vault.AgendaEntry(nil), s.TodayAgenda.Waiting...),
		Unscheduled:       append([]vault.DocRef(nil), s.TodayAgenda.Unscheduled...),
	}

	seenDateRel := map[string]bool{}
	if targetYMD == nowYMD && len(s.TodayAgenda.TodayActions) > 0 {
		for _, a := range s.TodayAgenda.TodayActions {
			proj.DateActions = append(proj.DateActions, a)
			seenDateRel[a.RelPath] = true
		}
	}
	for _, w := range proj.Waiting {
		seenDateRel[w.RelPath] = true
	}

	seenOverdueRel := map[string]bool{}
	for _, ov := range proj.OverdueIncomplete {
		seenOverdueRel[ov.RelPath] = true
	}

	for _, exp := range s.Experiments {
		if exp.IsDerivedStep {
			continue
		}
		rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		if exp.Date == targetYMD && rel != "" && !seenDateRel[rel] {
			entry := vault.AgendaEntry{
				RelPath:      rel,
				DocTitle:     exp.Title,
				Folder:       exp.Folder,
				Stage:        string(exp.Stage),
				DocDate:      exp.Date,
				StepID:       exp.StepID,
				StepTitle:    firstNonEmptyStr(exp.StepTitle, exp.Title),
				Status:       string(exp.Stage),
				ResumeStepID: exp.ResumeStepID,
			}
			if exp.Stage == StageCompleted {
				proj.DateCompleted = append(proj.DateCompleted, entry)
			} else {
				proj.DateActions = append(proj.DateActions, entry)
			}
			seenDateRel[rel] = true
		}
		if exp.Date != "" && exp.Date < nowYMD && exp.Stage == StageInProgress && rel != "" && !seenOverdueRel[rel] {
			proj.OverdueIncomplete = append(proj.OverdueIncomplete, vault.AgendaEntry{
				RelPath:      rel,
				DocTitle:     exp.Title,
				Folder:       exp.Folder,
				Stage:        string(exp.Stage),
				DocDate:      exp.Date,
				StepID:       exp.StepID,
				StepTitle:    firstNonEmptyStr(exp.StepTitle, exp.Title),
				Status:       string(exp.Stage),
				ResumeStepID: exp.ResumeStepID,
			})
			seenOverdueRel[rel] = true
		}
	}
	return proj
}

func agendaEntrySortTime(e vault.AgendaEntry) time.Time {
	if !e.ForecastAt.IsZero() {
		return e.ForecastAt
	}
	if !e.PlannedAt.IsZero() {
		return e.PlannedAt
	}
	if len(e.DocDate) >= 10 {
		if t, err := time.ParseInLocation("2006-01-02", e.DocDate[:10], time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}

// selectHomeResumeCandidate picks the top concrete resume target deterministically:
// 1) oldest overdue active -> 2) nearest due today active -> 3) recent in-progress.
func selectHomeResumeCandidate(selectedAg, todayAg vault.DayAgendaProjection, experiments []ExperimentItem) *homeResumeCandidate {
	if len(selectedAg.OverdueIncomplete) > 0 {
		sorted := append([]vault.AgendaEntry(nil), selectedAg.OverdueIncomplete...)
		sort.SliceStable(sorted, func(i, j int) bool {
			ti, tj := agendaEntrySortTime(sorted[i]), agendaEntrySortTime(sorted[j])
			if !ti.Equal(tj) {
				if ti.IsZero() {
					return false
				}
				if tj.IsZero() {
					return true
				}
				return ti.Before(tj)
			}
			return sorted[i].RelPath < sorted[j].RelPath
		})
		top := sorted[0]
		meta := "已逾期"
		if top.DocDate != "" {
			meta = "已逾期 · " + top.DocDate
		} else if !top.PlannedAt.IsZero() {
			meta = "已逾期 · " + top.PlannedAt.Format("01-02 15:04")
		}
		return &homeResumeCandidate{
			RelPath:   top.RelPath,
			Title:     top.DocTitle,
			StepID:    firstNonEmptyStr(top.StepID, top.ResumeStepID),
			StepTitle: top.StepTitle,
			Badge:     "需要处理",
			Meta:      meta,
			IsOverdue: true,
		}
	}

	if len(todayAg.DateActions) > 0 {
		sorted := append([]vault.AgendaEntry(nil), todayAg.DateActions...)
		sort.SliceStable(sorted, func(i, j int) bool {
			ti, tj := agendaEntrySortTime(sorted[i]), agendaEntrySortTime(sorted[j])
			if !ti.Equal(tj) {
				if ti.IsZero() {
					return false
				}
				if tj.IsZero() {
					return true
				}
				return ti.Before(tj)
			}
			return sorted[i].RelPath < sorted[j].RelPath
		})
		top := sorted[0]
		meta := "今日待办"
		if !top.ForecastAt.IsZero() {
			meta = "今日 · " + top.ForecastAt.Format("15:04")
		} else if !top.PlannedAt.IsZero() {
			meta = "今日 · " + top.PlannedAt.Format("15:04")
		}
		return &homeResumeCandidate{
			RelPath:   top.RelPath,
			Title:     top.DocTitle,
			StepID:    firstNonEmptyStr(top.StepID, top.ResumeStepID),
			StepTitle: top.StepTitle,
			Badge:     "今日待办",
			Meta:      meta,
		}
	}

	for _, exp := range experiments {
		if exp.IsDerivedStep || exp.Stage != StageInProgress {
			continue
		}
		rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		if rel == "" {
			continue
		}
		return &homeResumeCandidate{
			RelPath:   rel,
			Title:     exp.Title,
			StepID:    firstNonEmptyStr(exp.StepID, exp.ResumeStepID),
			StepTitle: exp.StepTitle,
			Badge:     "进行中",
			Meta:      firstNonEmptyStr(exp.Folder, exp.Date, "进行中"),
		}
	}
	return nil
}

func (s *Shell) homeRecentExperiments(limit int) []homeRecentItem {
	if limit <= 0 {
		limit = 5
	}
	var files []vault.FileEntry
	for _, f := range s.VaultFiles {
		if f.IsTemplate || f.IsAsset {
			continue
		}
		files = append(files, f)
	}
	if len(files) > 0 {
		sort.SliceStable(files, func(i, j int) bool {
			if !files[i].ModTime.Equal(files[j].ModTime) {
				return files[i].ModTime.After(files[j].ModTime)
			}
			if files[i].Date != files[j].Date {
				return files[i].Date > files[j].Date
			}
			return files[i].RelPath < files[j].RelPath
		})
		if len(files) > limit {
			files = files[:limit]
		}
		out := make([]homeRecentItem, 0, len(files))
		for _, f := range files {
			out = append(out, homeRecentItem{
				RelPath: f.RelPath,
				Title:   firstNonEmptyStr(f.Title, f.Name, "未命名实验"),
				Folder:  f.Folder,
				Date:    f.Date,
			})
		}
		return out
	}

	seen := map[string]bool{}
	var out []homeRecentItem
	for _, exp := range s.Experiments {
		if exp.IsDerivedStep {
			continue
		}
		rel := firstNonEmptyStr(exp.FilePath, exp.DesignID, exp.ID)
		if rel == "" || seen[rel] {
			continue
		}
		seen[rel] = true
		out = append(out, homeRecentItem{
			RelPath: rel,
			Title:   firstNonEmptyStr(exp.Title, "未命名实验"),
			Folder:  exp.Folder,
			Date:    exp.Date,
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (s *Shell) homeExpiryAlertItems() []QuickPantryItem {
	var out []QuickPantryItem
	for _, p := range s.PantryItems {
		if p.Status == "expired" || p.Status == "near_expiry" {
			out = append(out, p)
		}
	}
	return out
}

func (s *Shell) homeHasDateItems(ymd string) bool {
	for _, exp := range s.Experiments {
		if exp.Date == ymd {
			return true
		}
	}
	for _, ev := range s.CalendarEvents {
		if ev.DateYMD == ymd {
			return true
		}
	}
	return false
}

func (s *Shell) homeView() {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	isMobile := s.IsMobileLayout()
	today := s.resolvedToday()
	todayYMD := today.Format("2006-01-02")
	selDate, selYMD := s.ensureHomeDate()

	now := time.Now()
	nowAtToday := time.Date(today.Year(), today.Month(), today.Day(), now.Hour(), now.Minute(), now.Second(), 0, today.Location())
	selectedAg := s.resolveHomeAgenda(selDate, nowAtToday)
	todayAg := selectedAg
	if selYMD != todayYMD {
		todayAg = s.resolveHomeAgenda(today, nowAtToday)
	}

	scroll := ui.ScrollView().Key("home-scroll").Style(style.Width(style.Fill), style.Height(style.Fill))
	if isMobile {
		scroll.TrackScroll(s.MobileContentScrollState()).
			ScrollbarInsets(s.MobileTopReserve(), 0, s.MobileBottomReserve(), 0)
	}
	contentW := s.resolveHomeContentWidth(scroll)
	wideTwoCol := !isMobile && contentW >= homeWideTwoColBreakpoint

	padTop := float32(tok.Spacing24)
	padH := float32(tok.Spacing32)
	padB := float32(tok.Spacing24)
	if !wideTwoCol && !isMobile {
		padTop = float32(tok.Spacing16)
		padH = float32(tok.Spacing24)
		padB = float32(tok.Spacing16)
	} else if isMobile {
		padTop = s.MobileTopReserve() + float32(tok.Spacing8)
		padH = float32(tok.Spacing12)
		padB = s.MobileBottomReserve() + float32(tok.Spacing48)
	}

	scroll.Children(func() {
		// TODO(mygo 1.0): .Padding(padTop) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		rootCol := ui.Column().Key("home-root-col").Style(style.Width(style.Fill), style.Padding(padTop, padH, padB, padH), style.Gap(float32(tok.Spacing16)), style.Background(tok.Canvas))

		rootCol.Children(func() {
			s.renderHomeHeader(tok, today, isMobile)
			// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if wideTwoCol {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key("home-two-col").Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing24))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Key("home-left-col").Style(style.Grow(3), style.MinWidth(0), style.Gap(float32(tok.Spacing16))).Children(func() {
						s.renderHomeAgendaColumn(tok, today, todayYMD, selDate, selYMD, selectedAg, todayAg, false)
					})
					// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.HairlineDivider))
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Key("home-right-col").Style(style.Grow(2), style.MinWidth(0), style.Gap(float32(tok.Spacing16))).Children(func() {
						s.renderHomeUtilityColumn(tok, false)
					})
				})
				return
			}

			// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("home-single-col").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing16))).Children(func() {
				s.renderHomeAgendaColumn(tok, today, todayYMD, selDate, selYMD, selectedAg, todayAg, isMobile)
				// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				s.renderHomeUtilityColumn(tok, isMobile)
			})
		})
	})

	if isMobile {
		s.HandleMobilePullRefresh(scroll)
	}
}

func (s *Shell) renderHomeHeader(tok theme.Tokens, today time.Time, isMobile bool) {
	c := ui.Current()
	dateSub := fmt.Sprintf("%d 年 %d 月 %d 日 · 星期%s", today.Year(), today.Month(), today.Day(), weekdayCNShort(today.Weekday()))
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("home-header").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
			components.Text("今天").FontSize(float32(tok.TextPage)).Bold().TextColor(tok.Text).SingleLine()
			components.Text(dateSub).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
				FontFeatures("tnum").SingleLine().Ellipsis("…")
		})
		if !isMobile {
			// TODO(mygo 1.0): .MinHeight(float32(tok.ButtonHeight)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			quickBtn := ui.ButtonBase().Key("home-quick-open").
				Style(style.MinHeight(float32(tok.ButtonHeight)), style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.PillRadius)), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).
				Label("快速跳转")
			qBg := tok.Elevated
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if quickBtn.Hovered() {
				qBg = tok.ElementHover
			}
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			quickBtn.Background(quickBtn.AnimateColor("hm-quick-bg", qBg, theme.MotionInstant))
			theme.ApplyRecessedWell(quickBtn, tok)
			theme.ApplyTactilePress(quickBtn)
			kit.ApplyFocusRing(quickBtn, tok)
			quickBtn.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.Search()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.TextMuted), style.NoShrink(true))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("快速跳转").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					kit.ShortcutKeycaps(tok, "Ctrl", "O")
				})
			})
			components.Tooltip(quickBtn, "快速跳转 (Ctrl+O)")
			// TODO(mygo 1.0): this handler changes s.PaletteMode, s.PaletteOpen, s.PaletteCursor, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			quickBtn.OnClick(func() {
				s.PaletteMode = "files"
				s.PaletteOpen = true
				s.PaletteCursor = 0
			})

			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			searchBtn := components.IconButton(c.Key("home-global-search"), lucide.Search(), "全库搜索 (Ctrl+Shift+F)", components.IconButtonPlain)
			components.Tooltip(searchBtn, "全库搜索 (Ctrl+Shift+F)")
			if searchBtn.Clicked() {
				s.GlobalSearchOpen = true
				s.refreshGlobalSearch()
			}
		}
		ui.Box().Key("home-new-exp-cta-wrap").Style(style.NoShrink(true)).Children(func() {
			cta := components.Button("+ 新建实验", components.ButtonPrimary)
			theme.ApplyTactilePress(cta)
			theme.ApplyTopLitBorder(cta, tok, 1)
			if cta.Clicked() {
				s.triggerCreateBlankExperiment()
			}
		})
	})
}

func (s *Shell) renderHomeAgendaColumn(

	tok theme.Tokens,
	today time.Time,
	todayYMD string,
	selDate time.Time,
	selYMD string,
	selectedAg vault.DayAgendaProjection,
	todayAg vault.DayAgendaProjection,
	isMobile bool,
) {
	// 1. Refined Leica Spotlight for top concrete resume candidate
	c := ui.Current()
	cand := selectHomeResumeCandidate(selectedAg, todayAg, s.Experiments)
	if cand != nil {
		s.renderHomeResumeStrip(tok, *cand)
	}

	// 2. Single-line Week Navigation + 7-Day Recessed Well Date Strip
	weekStart := selDate.AddDate(0, 0, -weekdayMondayIndex(selDate.Weekday()))
	weekEnd := weekStart.AddDate(0, 0, 6)
	rangeLbl := fmt.Sprintf("%s – %s", weekStart.Format("01/02"), weekEnd.Format("01/02"))

	navGap := float32(tok.Spacing8)
	rangeFont := float32(tok.TextSection)
	if isMobile {
		navGap = float32(tok.Spacing4)
		rangeFont = float32(tok.TextBody)
	}
	// TODO(mygo 1.0): .Gap(navGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("home-week-nav").Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(navGap)).Children(func() {
		// TODO(mygo 1.0): .FontSize(rangeFont) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(rangeLbl).
			Style(style.FontSize(rangeFont), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true)).ContentTransition(theme.NumericRoll(false))

		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		prevBtn := components.IconButton(c.Key("home-prev-week"), lucide.ChevronLeft(), "上一周", components.IconButtonCompact)
		components.Tooltip(prevBtn, "上一周")
		if prevBtn.Clicked() {
			s.HomeDate = selDate.AddDate(0, 0, -7).Format("2006-01-02")
		}

		nextBtn := components.IconButton(c.Key("home-next-week"), lucide.ChevronRight(), "下一周", components.IconButtonCompact)
		components.Tooltip(nextBtn, "下一周")
		if nextBtn.Clicked() {
			s.HomeDate = selDate.AddDate(0, 0, 7).Format("2006-01-02")
		}

		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		todayPill := ui.ButtonBase().Key("home-back-today").
			Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).
			Label("回到今天")
		todayFg := tok.TextMuted
		if selYMD != todayYMD {
			todayFg = tok.Text
		}
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if todayPill.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			todayPill.Background(tok.ElementHover)
		}
		theme.ApplyTactilePress(todayPill)
		kit.ApplyFocusRing(todayPill, tok)
		todayPill.Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(todayFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("今天").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(todayFg), style.SingleLine(true))
		})
		// TODO(mygo 1.0): this handler changes s.HomeDate, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		todayPill.OnClick(func() {
			s.HomeDate = todayYMD
		})

		ui.Spacer()

		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		calBtn := ui.ButtonBase().Key("home-open-cal").
			Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).
			Label("完整日历")
		calBg := style.Transparent
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if calBtn.Hovered() {
			calBg = tok.GhostHover
		}
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		calBtn.Background(calBtn.AnimateColor("hm-cal-bg", calBg, theme.MotionInstant))
		theme.ApplyTactilePress(calBtn)
		kit.ApplyFocusRing(calBtn, tok)
		calBtn.Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("完整日历").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.ArrowUpRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.TextMuted), style.NoShrink(true))
			})
		})
		// TODO(mygo 1.0): this handler changes s.SelectedDate, s.CalendarCursor, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		calBtn.OnClick(func() {
			s.SelectedDate = selYMD
			s.CalendarCursor = selYMD
			s.OpenCalendarTab()
		})
	})

	s.renderHomeWeekDateStrip(tok, weekStart, todayYMD, selYMD, isMobile)

	// 3. Selected-date agenda + deduplicated overdue/waiting/unscheduled buckets
	displayAg := selectedAg
	if cand != nil && cand.IsOverdue && len(displayAg.OverdueIncomplete) > 0 {
		filtered := make([]vault.AgendaEntry, 0, len(displayAg.OverdueIncomplete))
		for _, ov := range displayAg.OverdueIncomplete {
			if ov.RelPath == cand.RelPath {
				continue
			}
			filtered = append(filtered, ov)
		}
		displayAg.OverdueIncomplete = filtered
	}

	todayHeading := "当日安排"
	if selYMD == todayYMD {
		todayHeading = "今日安排"
	}

	s.renderHomeAgendaBuckets(tok, displayAg, todayHeading, isMobile)
}

func (s *Shell) renderHomeResumeStrip(tok theme.Tokens, cand homeResumeCandidate) {
	signalCol := tok.Accent
	badgeTone := components.BadgeAccent
	if cand.IsOverdue {
		signalCol = tok.Warning
		badgeTone = components.BadgeWarning
	}
	sub := cand.StepTitle
	if sub == cand.Title {
		sub = ""
	}
	if sub != "" && cand.Meta != "" {
		sub = sub + " · " + cand.Meta
	} else {
		sub = firstNonEmptyStr(sub, cand.Meta)
	}
	displayTitle := kit.MiddleTruncate(cand.Title, 44)

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Row().Key("home-resume-row").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing12)), style.Align(style.Center), style.Gap(float32(tok.Spacing12)), style.Overflow(style.Clip))
	kit.ApplyElevation(card, tok, kit.ElevationCard)
	card.Children(func() {
		// TODO(mygo 1.0): .Width(float32(tok.Spacing4) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(float32(tok.Spacing32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(signalCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().
			Style(style.Width(float32(tok.Spacing4)*0.75), style.Height(float32(tok.Spacing32)), style.Radius(float32(tok.PillRadius)), style.Background(signalCol), style.NoShrink(true))
		kit.IconBox(tok, lucide.Play(), signalCol)
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				kit.Badge(cand.Badge, components.BadgeOptions{Tone: badgeTone})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				titleEl := ui.Text(displayTitle).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
				if displayTitle != cand.Title {
					components.Tooltip(titleEl, cand.Title)
				}
			})
			if sub != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sub).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true), style.Ellipsis("…"))
			}
		})
		ui.Box().Key("home-resume-btn-wrap").Style(style.NoShrink(true)).Children(func() {
			btn := components.Button("", components.ButtonSecondary).Label("继续 →")
			theme.ApplyTactilePress(btn)
			btn.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("继续").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.ArrowRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.Text), style.NoShrink(true))
				})
			})
			if btn.Clicked() {
				s.dispatchOpenIntent(OpenExperimentIntent{
					FilePath: cand.RelPath,
					Title:    cand.Title,
					StepID:   cand.StepID,
					Mode:     OpenModeLab,
				})
			}
		})
	})
}

func (s *Shell) renderHomeWeekDateStrip(tok theme.Tokens, weekStart time.Time, todayYMD, selYMD string, isMobile bool) {
	cellH := float32(tok.Spacing48) + float32(tok.Spacing8)
	if isMobile {
		cellH = float32(tok.Spacing48) + float32(tok.Spacing12)
	}
	innerRad := tok.InnerPanelRadius(tok.Spacing4)
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	track := ui.Row().Key("home-week-strip").Style(style.Width(style.Fill), style.Background(tok.Elevated), style.Radius(float32(tok.PanelRadius)), style.Padding(float32(tok.Spacing4)), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing4)))
	theme.ApplyRecessedWell(track, tok)
	track.Children(func() {
		for i := 0; i < 7; i++ {
			day := weekStart.AddDate(0, 0, i)
			ymd := day.Format("2006-01-02")
			isToday := ymd == todayYMD
			isSel := ymd == selYMD
			hasItems := s.homeHasDateItems(ymd)

			// TODO(mygo 1.0): .Height(cellH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(innerRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			cell := ui.ButtonBase().Key("home-day-"+ymd).
				Style(style.Grow(1), style.MinWidth(0), style.Height(cellH), style.Radius(innerRad), style.Align(style.Center), style.Justify(style.Center)).
				Label("日期 " + ymd)

			hoverBg := style.Transparent
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if !isSel && cell.Hovered() {
				hoverBg = tok.GhostHover
			}
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			cell.Background(cell.AnimateColor("hm-day-"+ymd, hoverBg, theme.MotionInstant))
			if !isSel && isToday {
				// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
				cell.Border(1, tok.Accent)
			}
			theme.ApplyTactilePress(cell)
			kit.ApplyFocusRing(cell, tok)

			numCol := tok.Text
			wdCol := tok.TextMuted
			dotCol := style.Transparent
			if isSel {
				numCol = tok.AccentText
				wdCol = tok.AccentText
				if hasItems {
					dotCol = tok.AccentText
				}
			} else if isToday {
				numCol = tok.Accent
				wdCol = tok.Accent
				if hasItems {
					dotCol = tok.Accent
				}
			} else if hasItems {
				dotCol = tok.Accent
			}

			cell.Children(func() {
				if isSel {
					// TODO(mygo 1.0): .Radius(innerRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
					pill := ui.Box().Key("home-week-pill-"+ymd).
						Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Radius(innerRad), style.Background(tok.Accent)).
						IgnoreInput(true).
						Transition(theme.SharedPillTransition("home-week-active-pill"))
					theme.ApplyTopLitBorder(pill, tok, 1)
				}
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				contentCol := ui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4)*0.5))
				if isSel {
					// Paint above the absolute SharedPillTransition layer so day labels never get occluded.
					// TODO(mygo 1.0): .Fill is an attribute now: put s.Fill(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Absolute is an attribute now: put s.Absolute(…) in the element's Style, given a signal or a function of the state
					contentCol.Absolute().Fill().IgnoreInput(true)
				}
				contentCol.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(wdCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(weekdayCNShort(day.Weekday())).
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(wdCol), style.SingleLine(true))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(numCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%d", day.Day()).
						Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(numCol), style.FontFeatures("tnum"), style.SingleLine(true))
					// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Size(float32(tok.Spacing4), float32(tok.Spacing4)).
						Style(style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
				})
			})
			// TODO(mygo 1.0): this handler changes s.HomeDate, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			cell.OnClick(func() {
				s.HomeDate = ymd
			})
		}
	})
}

func renderHomeSectionHeader(tok theme.Tokens, title string, count int, isWarning bool) {
	col := tok.TextMuted
	if isWarning {
		col = tok.WarningText
	}
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(col), style.SingleLine(true))
		if count >= 0 {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().
				Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d", count).
					Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(col), style.SingleLine(true)).ContentTransition(theme.NumericRoll(false))

			})
		}
	})
}

func renderHomeHoverActionPill(tok theme.Tokens, label string, withArrow bool) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	pill := ui.Row().
		Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5))
	pill.Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
		if withArrow {
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.ArrowRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.Text), style.NoShrink(true))
		}
	})
}

func (s *Shell) renderHomeAgendaBuckets(tok theme.Tokens, ag vault.DayAgendaProjection, todayHeading string, isMobile bool) {
	if len(ag.DateActions) == 0 && len(ag.DateCompleted) == 0 {
		kit.EmptyState(tok, lucide.CalendarCheck2(), "该日暂无安排的实验", "点击周日期条切换日期，或从右上角新建空白实验", "", nil)
	}

	renderBucket := func(key, heading string, items []vault.AgendaEntry, mode OpenMode, icon *ui.SVG, iconCol style.Color, isWarning bool, hoverAction string) {
		if len(items) == 0 {
			return
		}
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("hm-blk-"+key).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			renderHomeSectionHeader(tok, heading, len(items), isWarning)
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			card := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)), style.Gap(0), style.Overflow(style.Clip))
			kit.ApplyElevation(card, tok, kit.ElevationCard)
			card.Children(func() {
				for idx, it := range items {
					it := it
					if idx > 0 {
						// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					}
					sub := it.StepTitle
					if sub == it.DocTitle {
						sub = ""
					}
					timeLabel := ""
					timeCol := tok.TextMuted
					if !it.ForecastAt.IsZero() && !it.ForecastAt.Equal(it.PlannedAt) {
						timeLabel = "预计 " + it.ForecastAt.Format("15:04")
						timeCol = tok.Accent
					} else if !it.PlannedAt.IsZero() {
						timeLabel = it.PlannedAt.Format("15:04")
					} else if isWarning && it.DocDate != "" {
						timeLabel = it.DocDate
						timeCol = tok.WarningText
					}

					row := kit.ListItem(fmt.Sprintf("hm-it-%s-%d", key, idx), tok, kit.ListItemOptions{
						Label:    firstNonEmptyStr(it.DocTitle, it.RelPath),
						Title:    kit.MiddleTruncate(it.DocTitle, 44),
						Subtitle: sub,
						StartSlot: func() {
							kit.IconBox(tok, icon, iconCol)
						},
						EndSlot: func() {
							if timeLabel != "" {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(timeCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(timeLabel).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(timeCol), style.FontFeatures("tnum"), style.SingleLine(true))
							}
							if it.ChecksTotal > 0 {
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().
									Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Textf("%d/%d", it.ChecksDone, it.ChecksTotal).
										Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
								})
							}
						},
						HoverEndSlot: func() {
							renderHomeHoverActionPill(tok, hoverAction, hoverAction == "继续")
						},
						OnClick: func() {
							s.dispatchOpenIntent(OpenExperimentIntent{
								FilePath: it.RelPath,
								Title:    it.DocTitle,
								StepID:   firstNonEmptyStr(it.StepID, it.ResumeStepID),
								Mode:     mode,
							})
						},
					})
					if isMobile {
						row.MinHeight(float32(tok.Spacing48))
					}
					components.Tooltip(row, firstNonEmptyStr(it.DocTitle+" · "+it.StepTitle, it.DocTitle))
				}
			})
		})
	}

	renderBucket("today", todayHeading, ag.DateActions, OpenModeLab, lucide.FlaskConical(), tok.Accent, false, "继续")
	renderBucket("completed", "已完成记录", ag.DateCompleted, OpenModeReview, lucide.CircleCheck(), tok.Success, false, "打开")
	renderBucket("overdue", "需要处理", ag.OverdueIncomplete, OpenModeLab, lucide.TriangleAlert(), tok.Warning, true, "继续")
	renderBucket("wait", "正在等待", ag.Waiting, OpenModeLab, lucide.Clock(), tok.TextMuted, false, "继续")

	if len(ag.Unscheduled) > 0 {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("hm-blk-unsched").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			renderHomeSectionHeader(tok, "待安排", len(ag.Unscheduled), false)
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			card := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)), style.Gap(0), style.Overflow(style.Clip))
			kit.ApplyElevation(card, tok, kit.ElevationCard)
			card.Children(func() {
				for idx, u := range ag.Unscheduled {
					u := u
					if idx > 0 {
						// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
					}
					row := kit.ListItem(fmt.Sprintf("hm-un-%d", idx), tok, kit.ListItemOptions{
						Label: u.Title,
						Title: kit.MiddleTruncate(u.Title, 44),
						StartSlot: func() {
							kit.IconBox(tok, lucide.CircleDashed(), tok.TextMuted)
						},
						EndSlot: func() {
							if u.Folder != "" {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(u.Folder).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
							}
						},
						HoverEndSlot: func() {
							renderHomeHoverActionPill(tok, "打开", false)
						},
						OnClick: func() {
							s.dispatchOpenIntent(OpenExperimentIntent{
								FilePath: u.RelPath,
								Title:    u.Title,
								Mode:     OpenModeEdit,
							})
						},
					})
					if isMobile {
						row.MinHeight(float32(tok.Spacing48))
					}
					components.Tooltip(row, firstNonEmptyStr(u.RelPath, u.Title))
				}
			})
		})
	}
}

func (s *Shell) renderHomeUtilityColumn(tok theme.Tokens, isMobile bool) {
	expiryItems := s.homeExpiryAlertItems()
	expiredCnt, nearCnt := 0, 0
	for _, it := range expiryItems {
		if it.Status == "expired" {
			expiredCnt++
		} else {
			nearCnt++
		}
	}
	shelfTip := "打开工作台 · 试剂"
	switch {
	case expiredCnt > 0 && nearCnt > 0:
		shelfTip = fmt.Sprintf("打开工作台 · 试剂（%d 项已过期，%d 项临期）", expiredCnt, nearCnt)
	case expiredCnt > 0:
		shelfTip = fmt.Sprintf("打开工作台 · 试剂（%d 项已过期）", expiredCnt)
	case nearCnt > 0:
		shelfTip = fmt.Sprintf("打开工作台 · 试剂（%d 项临近效期）", nearCnt)
	}

	type benchToolBtn struct {
		key       string
		label     string
		icon      *ui.SVG
		toolID    string
		subTarget string
	}
	toolsList := []benchToolBtn{
		{key: "plate", label: "孔板", icon: lucide.Grid2x2(), toolID: "plate"},
		{key: "dilution", label: "配液", icon: lucide.Calculator(), toolID: "dilution"},
		{key: "boxes", label: "冻存", icon: lucide.Snowflake(), toolID: "pantry", subTarget: "boxes"},
		{key: "shelf", label: "试剂", icon: lucide.Package(), toolID: "pantry", subTarget: "shelf"},
	}

	renderToolTile := func(tb benchToolBtn, mobileStrip bool) {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		tile := ui.ButtonBase().Key("home-tool-"+tb.key).
			Style(style.Padding(float32(tok.Spacing12), float32(tok.Spacing8)), style.Align(style.Center), style.Justify(style.Center)).
			Label(tb.label)
		if mobileStrip {
			// TODO(mygo 1.0): .SnapAlign is an attribute now: put s.SnapAlign(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			tile.Width(float32(tok.Spacing48) * 1.8).MinHeight(float32(tok.Spacing48)).SnapAlign(style.Start)
		} else {
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			tile.Grow(1).MinWidth(0)
		}
		kit.ApplyElevation(tile, tok, kit.ElevationCard)
		bg := tok.Surface
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if tile.Hovered() {
			bg = tok.Elevated
		}
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		tile.Background(tile.AnimateColor("hm-tool-"+tb.key, bg, theme.MotionInstant))
		theme.ApplyTactilePress(tile)
		kit.ApplyFocusRing(tile, tok)
		tile.Children(func() {
			if tb.key == "shelf" && len(expiryItems) > 0 {
				// TODO(mygo 1.0): .Top(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Right(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Position(style.Absolute), style.Top(float32(tok.Spacing8)), style.Right(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Warning)).Size(float32(tok.Spacing4)*1.5, float32(tok.Spacing4)*1.5).
					IgnoreInput(true)
			}
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				kit.IconBox(tok, tb.icon, tok.Text)
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(tb.label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
			})
		})
		tip := "打开工作台 · " + tb.label
		if tb.key == "shelf" {
			tip = shelfTip
		}
		components.Tooltip(tile, tip)
		tile.OnClick(func() {
			s.OpenWorkbench(tb.toolID, tb.subTarget)
		})
	}

	// 1. 4-Column Tactile Bench Tool Dock
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("home-tools-sec").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("台面工具").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true))
			ui.Spacer()
			if !isMobile {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				moreBtn := ui.ButtonBase().Key("home-tool-more").
					Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).
					Label("更多 ↗")
				moreBg := style.Transparent
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if moreBtn.Hovered() {
					moreBg = tok.GhostHover
				}
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				moreBtn.Background(moreBtn.AnimateColor("hm-more-bg", moreBg, theme.MotionInstant))
				theme.ApplyTactilePress(moreBtn)
				kit.ApplyFocusRing(moreBtn, tok)
				moreBtn.Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("更多").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.ArrowUpRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.TextMuted), style.NoShrink(true))
					})
				})
				s.shellMenuButton(moreBtn, func(m *shellMenu) {
					if m.Item("动物房").Chosen() {
						s.OpenWorkbench("pantry", "vivarium")
					}
					if m.Item("参考示例").Chosen() {
						s.OpenWorkbench("sop", "")
					}
				})
			}
		})

		if isMobile {
			strip := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).Key("home-tools-bar").ScrollSnap(style.SnapMandatory)
			theme.ApplyEdgeFadeX(strip, tok, true, true)
			strip.Children(func() {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Stretch), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, tb := range toolsList {
						renderToolTile(tb, true)
					}
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					moreTile := ui.ButtonBase().Key("home-tool-more").
						Style(style.Width(float32(tok.Spacing48)*1.8), style.MinHeight(float32(tok.Spacing48)), style.SnapAlign(style.Start), style.Padding(float32(tok.Spacing12), float32(tok.Spacing8)), style.Align(style.Center), style.Justify(style.Center)).
						Label("更多")
					kit.ApplyElevation(moreTile, tok, kit.ElevationCard)
					mBg := tok.Surface
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if moreTile.Hovered() {
						mBg = tok.Elevated
					}
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					moreTile.Background(moreTile.AnimateColor("hm-tool-more", mBg, theme.MotionInstant))
					theme.ApplyTactilePress(moreTile)
					kit.ApplyFocusRing(moreTile, tok)
					moreTile.Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							kit.IconBox(tok, lucide.Ellipsis(), tok.TextMuted)
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("更多").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true))
						})
					})
					s.shellMenuButton(moreTile, func(m *shellMenu) {
						if m.Item("动物房").Chosen() {
							s.OpenWorkbench("pantry", "vivarium")
						}
						if m.Item("参考示例").Chosen() {
							s.OpenWorkbench("sop", "")
						}
					})
				})
			})
		} else {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Key("home-tools-bar").Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(float32(tok.Spacing8))).Children(func() {
				for _, tb := range toolsList {
					renderToolTile(tb, false)
				}
			})
		}
	})

	// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

	// 2. Compact HomePins list
	s.renderHomePinsSection(tok, isMobile)

	// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

	// 3. Recent non-template experiments (3-5 rows)
	s.renderHomeRecentSection(tok, isMobile)
}

func (s *Shell) renderHomePinsSection(tok theme.Tokens, isMobile bool) {
	c := ui.Current()
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("home-pins-sec").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		renderHomeSectionHeader(tok, "固定入口", len(s.HomePins), false)
		if len(s.HomePins) == 0 {
			components.Text("暂无固定入口，可在文件树或工具中固定常用目标。").
				FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			return
		}
		limit := len(s.HomePins)
		if limit > 8 {
			limit = 8
		}
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		card := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)), style.Gap(0), style.Overflow(style.Clip))
		kit.ApplyElevation(card, tok, kit.ElevationCard)
		card.Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for idx := 0; idx < limit; idx++ {
				pin := s.HomePins[idx]
				if idx > 0 {
					// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				icon := lucide.FlaskConical()
				icoCol := tok.TextMuted
				switch pin.Kind {
				case "folder":
					icon = lucide.Folder()
				case "box":
					icon = lucide.Snowflake()
				case "tool":
					icon = lucide.Wrench()
				}
				broken := pin.Status == "trashed" || pin.Status == "missing"
				if broken {
					icon = lucide.TriangleAlert()
					icoCol = tok.Warning
				}
				label := firstNonEmptyStr(pin.Label, pin.Target, "未命名入口")
				tip := label
				if pin.Target != "" && pin.Target != label {
					tip = label + " · " + pin.Target
				}
				statusText := ""
				switch pin.Status {
				case "trashed":
					statusText = "已移入回收站"
				case "missing":
					statusText = "已失效"
				}

				actionHandled := false
				var hoverEnd func()
				if !broken && s.OnRemoveHomePin != nil {
					hoverEnd = func() {
						// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
						xBtn := components.IconButton(c.Key("home-pin-unpin-"+pin.ID), lucide.X(), "取消固定", components.IconButtonCompact)
						components.Tooltip(xBtn, "取消固定主页")
						if xBtn.Clicked() {
							actionHandled = true
							s.OnRemoveHomePin(pin.ID)
						}
					}
				}
				row := kit.ListItem("home-pin-"+pin.ID, tok, kit.ListItemOptions{
					Label:    label,
					Title:    kit.MiddleTruncate(label, 30),
					Subtitle: statusText,
					StartSlot: func() {
						kit.IconBox(tok, icon, icoCol)
					},
					EndSlot: func() {
						if broken && s.OnRemoveHomePin != nil {
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.WarningBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							rmBtn := ui.ButtonBase().Key("home-pin-rm-"+pin.ID).
								Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.WarningBg), style.BorderWidth(1), style.BorderColor(tok.Warning), style.Align(style.Center), style.Justify(style.Center)).
								Label("移除")
							rmBtn.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("移除").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.WarningText), style.SingleLine(true))
							})
							// TODO(mygo 1.0): this handler changes actionHandled, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							rmBtn.OnClick(func() {
								actionHandled = true
								s.OnRemoveHomePin(pin.ID)
							})
						}
					},
					HoverEndSlot: hoverEnd,
					OnClick: func() {
						if actionHandled {
							return
						}
						s.openHomePin(pin)
					},
				})
				if isMobile {
					row.MinHeight(float32(tok.Spacing48))
				}
				components.Tooltip(row, tip)
			}
		})
	})
}

func (s *Shell) openHomePin(pin HomePinItem) {
	if s.OnOpenHomePin != nil {
		s.OnOpenHomePin(pin)
		return
	}
	switch pin.Kind {
	case "file":
		if pin.Status == "" && pin.Target != "" {
			s.dispatchOpenIntent(OpenExperimentIntent{
				FilePath: pin.Target,
				Title:    pin.Label,
				Mode:     OpenModeDefault,
			})
		}
	case "folder":
		if pin.Status == "" && pin.Target != "" {
			s.SelectedTreePath = pin.Target
			if s.folderOpen == nil {
				s.folderOpen = map[string]bool{}
			}
			s.folderOpen[pin.Target] = true
			if s.window != nil && !s.window.LeftExpanded() {
				s.window.SetLeftExpanded(true)
			}
		}
	case "box":
		if pin.Status == "" {
			s.OpenWorkbench("pantry", "box:"+pin.Target)
		} else {
			s.OpenWorkbench("pantry", "boxes")
		}
	case "tool":
		s.OpenWorkbench(pin.Target, pin.SubTarget)
	}
}

func (s *Shell) renderHomeRecentSection(tok theme.Tokens, isMobile bool) {
	recents := s.homeRecentExperiments(5)
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("home-recent-sec").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		renderHomeSectionHeader(tok, "最近实验", len(recents), false)
		if len(recents) == 0 {
			components.Text("暂无最近实验记录").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			return
		}
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		card := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)), style.Gap(0), style.Overflow(style.Clip))
		kit.ApplyElevation(card, tok, kit.ElevationCard)
		card.Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for idx, r := range recents {
				r := r
				if idx > 0 {
					// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				rightMeta := firstNonEmptyStr(r.Date, r.Folder)
				subFolder := ""
				if r.Date != "" && r.Folder != "" {
					subFolder = r.Folder
				}
				row := kit.ListItem(fmt.Sprintf("home-recent-%d", idx), tok, kit.ListItemOptions{
					Label:    r.Title,
					Title:    kit.MiddleTruncate(r.Title, 32),
					Subtitle: subFolder,
					StartSlot: func() {
						kit.IconBox(tok, lucide.FlaskConical(), tok.TextMuted)
					},
					EndSlot: func() {
						if rightMeta != "" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(rightMeta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
						}
					},
					HoverEndSlot: func() {
						renderHomeHoverActionPill(tok, "打开", false)
					},
					OnClick: func() {
						s.dispatchOpenIntent(OpenExperimentIntent{
							FilePath: r.RelPath,
							Title:    r.Title,
							Mode:     OpenModeDefault,
						})
					},
				})
				if isMobile {
					row.MinHeight(float32(tok.Spacing48))
				}
				tip := r.Title
				if r.RelPath != "" {
					tip = r.Title + " · " + r.RelPath
				}
				components.Tooltip(row, tip)
				kit.ContextMenu(row, func(m *kit.Menu) {
					if m.Item("打开").Chosen() {
						s.dispatchOpenIntent(OpenExperimentIntent{
							FilePath: r.RelPath,
							Title:    r.Title,
							Mode:     OpenModeDefault,
						})
					}
					if m.Item("在新标签页打开").Chosen() && r.RelPath != "" {
						s.OpenFileInPane(s.ActivePaneID, r.RelPath, r.Title, s.DefaultFileOpenMode(), true)
					}
					if m.Item("向右分屏打开").Chosen() && r.RelPath != "" {
						s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
							Kind: TabFile, Title: r.Title, FilePath: r.RelPath, Mode: s.DefaultFileOpenMode(),
						}, "right")
					}
					if r.RelPath != "" && (s.OnPinToHome != nil || s.OnRemoveHomePin != nil) {
						m.Separator()
						if pinned, ok := s.findHomePin(vault.PinKindFile, r.RelPath); ok {
							if s.OnRemoveHomePin != nil && m.Item("取消固定主页").Chosen() {
								s.OnRemoveHomePin(pinned.ID)
							}
						} else if s.OnPinToHome != nil && m.Item("固定到主页").Chosen() {
							s.OnPinToHome(vault.PinKindFile, r.RelPath, "", r.Title)
						}
					}
				})
			}
		})
	})
}
