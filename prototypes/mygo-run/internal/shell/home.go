package shell

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"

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

func (s *Shell) resolveHomeContentWidth(c *ui.Context, scrollEl ui.Element) float32 {
	if bw := scrollEl.Bounds().W; bw > 0 {
		return bw
	}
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

func (s *Shell) homeView(c *ui.Context) {
	tok := theme.GetTokens(c.Theme())
	isMobile := s.IsMobileLayout(c)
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

	scroll := ui.Scroll(c.Key("home-scroll")).Fill()
	if isMobile {
		scroll.TrackScroll(s.MobileContentScrollState()).
			ScrollbarInsets(s.MobileTopReserve(c), 0, s.MobileBottomReserve(c), 0)
	}
	contentW := s.resolveHomeContentWidth(c, scroll)
	wideTwoCol := !isMobile && contentW >= homeWideTwoColBreakpoint

	padTop := float32(tok.Spacing24)
	padH := float32(tok.Spacing32)
	padB := float32(tok.Spacing24)
	if !wideTwoCol && !isMobile {
		padTop = float32(tok.Spacing16)
		padH = float32(tok.Spacing24)
		padB = float32(tok.Spacing16)
	} else if isMobile {
		padTop = s.MobileTopReserve(c) + float32(tok.Spacing8)
		padH = float32(tok.Spacing12)
		padB = s.MobileBottomReserve(c) + float32(tok.Spacing48)
	}

	scroll.Children(func() {
		rootCol := ui.Column(c.Key("home-root-col")).FillWidth().
			Padding(padTop, padH, padB, padH).
			Gap(float32(tok.Spacing16)).
			Background(tok.Canvas)

		rootCol.Children(func() {
			s.renderHomeHeader(c, tok, today, isMobile)
			ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)

			if wideTwoCol {
				ui.Row(c.Key("home-two-col")).FillWidth().AlignItems(ui.Stretch).Gap(float32(tok.Spacing24)).Children(func() {
					ui.Column(c.Key("home-left-col")).Grow(3).MinWidth(0).Gap(float32(tok.Spacing16)).Children(func() {
						s.renderHomeAgendaColumn(c, tok, today, todayYMD, selDate, selYMD, selectedAg, todayAg, false)
					})
					ui.Box(c).Width(1).FillHeight().Background(tok.HairlineDivider)
					ui.Column(c.Key("home-right-col")).Grow(2).MinWidth(0).Gap(float32(tok.Spacing16)).Children(func() {
						s.renderHomeUtilityColumn(c, tok, false)
					})
				})
				return
			}

			ui.Column(c.Key("home-single-col")).FillWidth().Gap(float32(tok.Spacing16)).Children(func() {
				s.renderHomeAgendaColumn(c, tok, today, todayYMD, selDate, selYMD, selectedAg, todayAg, isMobile)
				ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)
				s.renderHomeUtilityColumn(c, tok, isMobile)
			})
		})
	})

	if isMobile {
		s.HandleMobilePullRefresh(c, scroll)
	}
}

func (s *Shell) renderHomeHeader(c *ui.Context, tok theme.Tokens, today time.Time, isMobile bool) {
	dateSub := fmt.Sprintf("%d 年 %d 月 %d 日 · 星期%s", today.Year(), today.Month(), today.Day(), weekdayCNShort(today.Weekday()))
	ui.Row(c.Key("home-header")).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing12)).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing4)*0.5).Children(func() {
			components.Text(c, "今天").FontSize(float32(tok.TextPage)).Bold().TextColor(tok.Text).SingleLine()
			components.Text(c, dateSub).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
				FontFeatures("tnum").SingleLine().Ellipsis("…")
		})
		if !isMobile {
			quickBtn := ui.ButtonBase(c.Key("home-quick-open")).
				MinHeight(float32(tok.ButtonHeight)).
				Padding(float32(tok.Spacing4), float32(tok.Spacing12)).
				Radius(float32(tok.PillRadius)).
				Border(1, tok.BorderSubtle).
				Center().
				Shrink(0).
				Label("快速跳转")
			qBg := tok.Elevated
			if quickBtn.Hovered() {
				qBg = tok.ElementHover
			}
			quickBtn.Background(quickBtn.AnimateColor("hm-quick-bg", qBg, theme.MotionInstant))
			theme.ApplyRecessedWell(quickBtn, tok)
			theme.ApplyTactilePress(quickBtn)
			kit.ApplyFocusRing(quickBtn, tok)
			quickBtn.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
					ui.Icon(c, lucide.Search()).Size(float32(tok.IconSm), float32(tok.IconSm)).TextColor(tok.TextMuted).Shrink(0)
					ui.Text(c, "快速跳转").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
					kit.ShortcutKeycaps(c, tok, "Ctrl", "O")
				})
			})
			components.Tooltip(c, quickBtn, "快速跳转 (Ctrl+O)")
			if quickBtn.Clicked() {
				s.PaletteMode = "files"
				s.PaletteOpen = true
				s.PaletteCursor = 0
			}

			searchBtn := components.IconButton(c.Key("home-global-search"), lucide.Search(), "全库搜索 (Ctrl+Shift+F)", components.IconButtonPlain)
			components.Tooltip(c, searchBtn, "全库搜索 (Ctrl+Shift+F)")
			if searchBtn.Clicked() {
				s.GlobalSearchOpen = true
				s.refreshGlobalSearch()
			}
		}
		ui.Box(c.Key("home-new-exp-cta-wrap")).Shrink(0).Children(func() {
			cta := components.Button(c, "+ 新建实验", components.ButtonPrimary)
			theme.ApplyTactilePress(cta)
			theme.ApplyTopLitBorder(cta, tok, 1)
			if cta.Clicked() {
				s.triggerCreateBlankExperiment()
			}
		})
	})
}

func (s *Shell) renderHomeAgendaColumn(
	c *ui.Context,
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
	cand := selectHomeResumeCandidate(selectedAg, todayAg, s.Experiments)
	if cand != nil {
		s.renderHomeResumeStrip(c, tok, *cand)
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
	ui.Row(c.Key("home-week-nav")).FillWidth().AlignItems(ui.Center).Gap(navGap).Children(func() {
		ui.Text(c, rangeLbl).
			FontSize(rangeFont).Bold().
			TextColor(tok.Text).
			FontFeatures("tnum").
			SingleLine().
			ContentTransition(theme.NumericRoll(false)).
			Shrink(0)

		prevBtn := components.IconButton(c.Key("home-prev-week"), lucide.ChevronLeft(), "上一周", components.IconButtonCompact)
		components.Tooltip(c, prevBtn, "上一周")
		if prevBtn.Clicked() {
			s.HomeDate = selDate.AddDate(0, 0, -7).Format("2006-01-02")
		}

		nextBtn := components.IconButton(c.Key("home-next-week"), lucide.ChevronRight(), "下一周", components.IconButtonCompact)
		components.Tooltip(c, nextBtn, "下一周")
		if nextBtn.Clicked() {
			s.HomeDate = selDate.AddDate(0, 0, 7).Format("2006-01-02")
		}

		todayPill := ui.ButtonBase(c.Key("home-back-today")).
			Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)).
			Radius(float32(tok.PillRadius)).
			Background(tok.Elevated).
			Border(1, tok.BorderSubtle).
			Center().
			Shrink(0).
			Label("回到今天")
		todayFg := tok.TextMuted
		if selYMD != todayYMD {
			todayFg = tok.Text
		}
		if todayPill.Hovered() {
			todayPill.Background(tok.ElementHover)
		}
		theme.ApplyTactilePress(todayPill)
		kit.ApplyFocusRing(todayPill, tok)
		todayPill.Children(func() {
			ui.Text(c, "今天").FontSize(float32(tok.TextMeta)).Bold().TextColor(todayFg).SingleLine()
		})
		if todayPill.Clicked() {
			s.HomeDate = todayYMD
		}

		ui.Spacer(c)

		calBtn := ui.ButtonBase(c.Key("home-open-cal")).
			Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)).
			Radius(float32(tok.ControlRadius)).
			Center().
			Shrink(0).
			Label("完整日历")
		calBg := ui.Transparent
		if calBtn.Hovered() {
			calBg = tok.GhostHover
		}
		calBtn.Background(calBtn.AnimateColor("hm-cal-bg", calBg, theme.MotionInstant))
		theme.ApplyTactilePress(calBtn)
		kit.ApplyFocusRing(calBtn, tok)
		calBtn.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(float32(tok.Spacing4)*0.5).Children(func() {
				ui.Text(c, "完整日历").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
				ui.Icon(c, lucide.ArrowUpRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).TextColor(tok.TextMuted).Shrink(0)
			})
		})
		if calBtn.Clicked() {
			s.SelectedDate = selYMD
			s.CalendarCursor = selYMD
			s.OpenCalendarTab()
		}
	})

	s.renderHomeWeekDateStrip(c, tok, weekStart, todayYMD, selYMD, isMobile)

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

	s.renderHomeAgendaBuckets(c, tok, displayAg, todayHeading, isMobile)
}

func (s *Shell) renderHomeResumeStrip(c *ui.Context, tok theme.Tokens, cand homeResumeCandidate) {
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

	card := ui.Row(c.Key("home-resume-row")).FillWidth().
		Padding(float32(tok.Spacing12), float32(tok.Spacing12)).
		AlignItems(ui.Center).
		Gap(float32(tok.Spacing12)).
		Clip()
	kit.ApplyElevation(card, tok, kit.ElevationCard)
	card.Children(func() {
		ui.Box(c).
			Width(float32(tok.Spacing4)*0.75).
			Height(float32(tok.Spacing32)).
			Radius(float32(tok.PillRadius)).
			Background(signalCol).
			Shrink(0)
		kit.IconBox(c, tok, lucide.Play(), signalCol)
		ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing4)*0.5).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
				kit.Badge(c, cand.Badge, components.BadgeOptions{Tone: badgeTone})
				titleEl := ui.Text(c, displayTitle).FontSize(float32(tok.TextBody)).Bold().
					TextColor(tok.Text).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				if displayTitle != cand.Title {
					components.Tooltip(c, titleEl, cand.Title)
				}
			})
			if sub != "" {
				ui.Text(c, sub).FontSize(float32(tok.TextMeta)).
					TextColor(tok.TextMuted).FontFeatures("tnum").SingleLine().Ellipsis("…")
			}
		})
		ui.Box(c.Key("home-resume-btn-wrap")).Shrink(0).Children(func() {
			btn := components.Button(c, "", components.ButtonSecondary).Label("继续 →")
			theme.ApplyTactilePress(btn)
			btn.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
					ui.Text(c, "继续").FontSize(float32(tok.TextData)).Bold().TextColor(tok.Text).SingleLine()
					ui.Icon(c, lucide.ArrowRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).TextColor(tok.Text).Shrink(0)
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

func (s *Shell) renderHomeWeekDateStrip(c *ui.Context, tok theme.Tokens, weekStart time.Time, todayYMD, selYMD string, isMobile bool) {
	cellH := float32(tok.Spacing48) + float32(tok.Spacing8)
	if isMobile {
		cellH = float32(tok.Spacing48) + float32(tok.Spacing12)
	}
	innerRad := tok.InnerPanelRadius(tok.Spacing4)
	track := ui.Row(c.Key("home-week-strip")).FillWidth().
		Background(tok.Elevated).
		Radius(float32(tok.PanelRadius)).
		Padding(float32(tok.Spacing4)).
		Border(1, tok.BorderSubtle).
		Gap(float32(tok.Spacing4))
	theme.ApplyRecessedWell(track, tok)
	track.Children(func() {
		for i := 0; i < 7; i++ {
			day := weekStart.AddDate(0, 0, i)
			ymd := day.Format("2006-01-02")
			isToday := ymd == todayYMD
			isSel := ymd == selYMD
			hasItems := s.homeHasDateItems(ymd)

			cell := ui.ButtonBase(c.Key("home-day-"+ymd)).
				Grow(1).MinWidth(0).Height(cellH).
				Radius(innerRad).
				Center().
				Label("日期 " + ymd)

			hoverBg := ui.Transparent
			if !isSel && cell.Hovered() {
				hoverBg = tok.GhostHover
			}
			cell.Background(cell.AnimateColor("hm-day-"+ymd, hoverBg, theme.MotionInstant))
			if !isSel && isToday {
				cell.Border(1, tok.Accent)
			}
			theme.ApplyTactilePress(cell)
			kit.ApplyFocusRing(cell, tok)

			numCol := tok.Text
			wdCol := tok.TextMuted
			dotCol := ui.Transparent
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
					pill := ui.Box(c.Key("home-week-pill-"+ymd)).
						Absolute().Fill().
						Radius(innerRad).
						Background(tok.Accent).
						IgnoreInput(true).
						Transition(theme.SharedPillTransition("home-week-active-pill"))
					theme.ApplyTopLitBorder(pill, tok, 1)
				}
				contentCol := ui.Column(c).Center().Gap(float32(tok.Spacing4) * 0.5)
				if isSel {
					// Paint above the absolute SharedPillTransition layer so day labels never get occluded.
					contentCol.Absolute().Fill().IgnoreInput(true)
				}
				contentCol.Children(func() {
					ui.Text(c, weekdayCNShort(day.Weekday())).
						FontSize(float32(tok.TextMeta)).TextColor(wdCol).SingleLine()
					ui.Text(c, fmt.Sprintf("%d", day.Day())).
						FontSize(float32(tok.TextBody)).Bold().TextColor(numCol).
						FontFeatures("tnum").SingleLine()
					ui.Box(c).Size(float32(tok.Spacing4), float32(tok.Spacing4)).
						Radius(float32(tok.PillRadius)).Background(dotCol)
				})
			})
			if cell.Clicked() {
				s.HomeDate = ymd
			}
		}
	})
}

func renderHomeSectionHeader(c *ui.Context, tok theme.Tokens, title string, count int, isWarning bool) {
	col := tok.TextMuted
	if isWarning {
		col = tok.WarningText
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
		ui.Text(c, title).FontSize(float32(tok.TextMeta)).Bold().TextColor(col).SingleLine()
		if count >= 0 {
			ui.Box(c).
				Padding(0, float32(tok.Spacing8)).
				Radius(float32(tok.PillRadius)).
				Background(tok.Elevated).
				Border(1, tok.BorderSubtle).
				Center().Children(func() {
				ui.Text(c, fmt.Sprintf("%d", count)).
					FontSize(float32(tok.TextMeta)).Bold().
					FontFeatures("tnum").
					TextColor(col).
					ContentTransition(theme.NumericRoll(false)).
					SingleLine()
			})
		}
	})
}

func renderHomeHoverActionPill(c *ui.Context, tok theme.Tokens, label string, withArrow bool) {
	pill := ui.Row(c).
		Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)).
		Radius(float32(tok.PillRadius)).
		Background(tok.Elevated).
		Border(1, tok.Border).
		AlignItems(ui.Center).
		Gap(float32(tok.Spacing4)*0.5)
	pill.Children(func() {
		ui.Text(c, label).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Text).SingleLine()
		if withArrow {
			ui.Icon(c, lucide.ArrowRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).TextColor(tok.Text).Shrink(0)
		}
	})
}

func (s *Shell) renderHomeAgendaBuckets(c *ui.Context, tok theme.Tokens, ag vault.DayAgendaProjection, todayHeading string, isMobile bool) {
	if len(ag.DateActions) == 0 && len(ag.DateCompleted) == 0 {
		kit.EmptyState(c, tok, lucide.CalendarCheck2(), "该日暂无安排的实验", "点击周日期条切换日期，或从右上角新建空白实验", "", nil)
	}

	renderBucket := func(key, heading string, items []vault.AgendaEntry, mode OpenMode, icon *ui.SVG, iconCol ui.Color, isWarning bool, hoverAction string) {
		if len(items) == 0 {
			return
		}
		ui.Column(c.Key("hm-blk-"+key)).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
			renderHomeSectionHeader(c, tok, heading, len(items), isWarning)
			card := ui.Column(c).FillWidth().Padding(float32(tok.Spacing4)).Gap(0).Clip()
			kit.ApplyElevation(card, tok, kit.ElevationCard)
			card.Children(func() {
				for idx, it := range items {
					it := it
					if idx > 0 {
						ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)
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

					row := kit.ListItem(c, fmt.Sprintf("hm-it-%s-%d", key, idx), tok, kit.ListItemOptions{
						Label:    firstNonEmptyStr(it.DocTitle, it.RelPath),
						Title:    kit.MiddleTruncate(it.DocTitle, 44),
						Subtitle: sub,
						StartSlot: func() {
							kit.IconBox(c, tok, icon, iconCol)
						},
						EndSlot: func() {
							if timeLabel != "" {
								ui.Text(c, timeLabel).FontSize(float32(tok.TextMeta)).TextColor(timeCol).FontFeatures("tnum").SingleLine()
							}
							if it.ChecksTotal > 0 {
								ui.Box(c).
									Padding(0, float32(tok.Spacing8)).
									Radius(float32(tok.PillRadius)).
									Background(tok.Elevated).
									Border(1, tok.BorderSubtle).
									Center().Children(func() {
									ui.Text(c, fmt.Sprintf("%d/%d", it.ChecksDone, it.ChecksTotal)).
										FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).FontFeatures("tnum").SingleLine()
								})
							}
						},
						HoverEndSlot: func() {
							renderHomeHoverActionPill(c, tok, hoverAction, hoverAction == "继续")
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
					components.Tooltip(c, row, firstNonEmptyStr(it.DocTitle+" · "+it.StepTitle, it.DocTitle))
				}
			})
		})
	}

	renderBucket("today", todayHeading, ag.DateActions, OpenModeLab, lucide.FlaskConical(), tok.Accent, false, "继续")
	renderBucket("completed", "已完成记录", ag.DateCompleted, OpenModeReview, lucide.CircleCheck(), tok.Success, false, "打开")
	renderBucket("overdue", "需要处理", ag.OverdueIncomplete, OpenModeLab, lucide.TriangleAlert(), tok.Warning, true, "继续")
	renderBucket("wait", "正在等待", ag.Waiting, OpenModeLab, lucide.Clock(), tok.TextMuted, false, "继续")

	if len(ag.Unscheduled) > 0 {
		ui.Column(c.Key("hm-blk-unsched")).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
			renderHomeSectionHeader(c, tok, "待安排", len(ag.Unscheduled), false)
			card := ui.Column(c).FillWidth().Padding(float32(tok.Spacing4)).Gap(0).Clip()
			kit.ApplyElevation(card, tok, kit.ElevationCard)
			card.Children(func() {
				for idx, u := range ag.Unscheduled {
					u := u
					if idx > 0 {
						ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)
					}
					row := kit.ListItem(c, fmt.Sprintf("hm-un-%d", idx), tok, kit.ListItemOptions{
						Label: u.Title,
						Title: kit.MiddleTruncate(u.Title, 44),
						StartSlot: func() {
							kit.IconBox(c, tok, lucide.CircleDashed(), tok.TextMuted)
						},
						EndSlot: func() {
							if u.Folder != "" {
								ui.Text(c, u.Folder).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
							}
						},
						HoverEndSlot: func() {
							renderHomeHoverActionPill(c, tok, "打开", false)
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
					components.Tooltip(c, row, firstNonEmptyStr(u.RelPath, u.Title))
				}
			})
		})
	}
}

func (s *Shell) renderHomeUtilityColumn(c *ui.Context, tok theme.Tokens, isMobile bool) {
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
		tile := ui.ButtonBase(c.Key("home-tool-"+tb.key)).
			Padding(float32(tok.Spacing12), float32(tok.Spacing8)).
			Center().
			Label(tb.label)
		if mobileStrip {
			tile.Width(float32(tok.Spacing48)*1.8).MinHeight(float32(tok.Spacing48)).SnapAlign(ui.Start)
		} else {
			tile.Grow(1).MinWidth(0)
		}
		kit.ApplyElevation(tile, tok, kit.ElevationCard)
		bg := tok.Surface
		if tile.Hovered() {
			bg = tok.Elevated
		}
		tile.Background(tile.AnimateColor("hm-tool-"+tb.key, bg, theme.MotionInstant))
		theme.ApplyTactilePress(tile)
		kit.ApplyFocusRing(tile, tok)
		tile.Children(func() {
			if tb.key == "shelf" && len(expiryItems) > 0 {
				ui.Box(c).Absolute().
					Top(float32(tok.Spacing8)).Right(float32(tok.Spacing8)).
					Size(float32(tok.Spacing4)*1.5, float32(tok.Spacing4)*1.5).
					Radius(float32(tok.PillRadius)).
					Background(tok.Warning).
					IgnoreInput(true)
			}
			ui.Column(c).Center().Gap(float32(tok.Spacing4)).Children(func() {
				kit.IconBox(c, tok, tb.icon, tok.Text)
				ui.Text(c, tb.label).FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.Text).SingleLine()
			})
		})
		tip := "打开工作台 · " + tb.label
		if tb.key == "shelf" {
			tip = shelfTip
		}
		components.Tooltip(c, tile, tip)
		if tile.Clicked() {
			s.OpenWorkbench(tb.toolID, tb.subTarget)
		}
	}

	// 1. 4-Column Tactile Bench Tool Dock
	ui.Column(c.Key("home-tools-sec")).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "台面工具").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).SingleLine()
			ui.Spacer(c)
			if !isMobile {
				moreBtn := ui.ButtonBase(c.Key("home-tool-more")).
					Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)).
					Radius(float32(tok.ControlRadius)).
					Center().
					Shrink(0).
					Label("更多 ↗")
				moreBg := ui.Transparent
				if moreBtn.Hovered() {
					moreBg = tok.GhostHover
				}
				moreBtn.Background(moreBtn.AnimateColor("hm-more-bg", moreBg, theme.MotionInstant))
				theme.ApplyTactilePress(moreBtn)
				kit.ApplyFocusRing(moreBtn, tok)
				moreBtn.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(float32(tok.Spacing4)*0.5).Children(func() {
						ui.Text(c, "更多").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).SingleLine()
						ui.Icon(c, lucide.ArrowUpRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).TextColor(tok.TextMuted).Shrink(0)
					})
				})
				s.shellMenuButton(c, moreBtn, func(m *shellMenu) {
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
			strip := ui.ScrollHorizontal(c.Key("home-tools-bar")).FillWidth().ScrollSnap(ui.SnapMandatory)
			theme.ApplyEdgeFadeX(strip, tok, true, true)
			strip.Children(func() {
				ui.Row(c).AlignItems(ui.Stretch).Padding(float32(tok.Spacing4), float32(tok.Spacing4)).Gap(float32(tok.Spacing8)).Children(func() {
					for _, tb := range toolsList {
						renderToolTile(tb, true)
					}
					moreTile := ui.ButtonBase(c.Key("home-tool-more")).
						Width(float32(tok.Spacing48)*1.8).
						MinHeight(float32(tok.Spacing48)).
						SnapAlign(ui.Start).
						Padding(float32(tok.Spacing12), float32(tok.Spacing8)).
						Center().
						Label("更多")
					kit.ApplyElevation(moreTile, tok, kit.ElevationCard)
					mBg := tok.Surface
					if moreTile.Hovered() {
						mBg = tok.Elevated
					}
					moreTile.Background(moreTile.AnimateColor("hm-tool-more", mBg, theme.MotionInstant))
					theme.ApplyTactilePress(moreTile)
					kit.ApplyFocusRing(moreTile, tok)
					moreTile.Children(func() {
						ui.Column(c).Center().Gap(float32(tok.Spacing4)).Children(func() {
							kit.IconBox(c, tok, lucide.Ellipsis(), tok.TextMuted)
							ui.Text(c, "更多").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted).SingleLine()
						})
					})
					s.shellMenuButton(c, moreTile, func(m *shellMenu) {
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
			ui.Row(c.Key("home-tools-bar")).FillWidth().AlignItems(ui.Stretch).Gap(float32(tok.Spacing8)).Children(func() {
				for _, tb := range toolsList {
					renderToolTile(tb, false)
				}
			})
		}
	})

	ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)

	// 2. Compact HomePins list
	s.renderHomePinsSection(c, tok, isMobile)

	ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)

	// 3. Recent non-template experiments (3-5 rows)
	s.renderHomeRecentSection(c, tok, isMobile)
}

func (s *Shell) renderHomePinsSection(c *ui.Context, tok theme.Tokens, isMobile bool) {
	ui.Column(c.Key("home-pins-sec")).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
		renderHomeSectionHeader(c, tok, "固定入口", len(s.HomePins), false)
		if len(s.HomePins) == 0 {
			components.Text(c, "暂无固定入口，可在文件树或工具中固定常用目标。").
				FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			return
		}
		limit := len(s.HomePins)
		if limit > 8 {
			limit = 8
		}
		card := ui.Column(c).FillWidth().Padding(float32(tok.Spacing4)).Gap(0).Clip()
		kit.ApplyElevation(card, tok, kit.ElevationCard)
		card.Children(func() {
			for idx := 0; idx < limit; idx++ {
				pin := s.HomePins[idx]
				if idx > 0 {
					ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)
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
						xBtn := components.IconButton(c.Key("home-pin-unpin-"+pin.ID), lucide.X(), "取消固定", components.IconButtonCompact)
						components.Tooltip(c, xBtn, "取消固定主页")
						if xBtn.Clicked() {
							actionHandled = true
							s.OnRemoveHomePin(pin.ID)
						}
					}
				}
				row := kit.ListItem(c, "home-pin-"+pin.ID, tok, kit.ListItemOptions{
					Label:    label,
					Title:    kit.MiddleTruncate(label, 30),
					Subtitle: statusText,
					StartSlot: func() {
						kit.IconBox(c, tok, icon, icoCol)
					},
					EndSlot: func() {
						if broken && s.OnRemoveHomePin != nil {
							rmBtn := ui.ButtonBase(c.Key("home-pin-rm-"+pin.ID)).
								Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)).
								Radius(float32(tok.PillRadius)).
								Background(tok.WarningBg).
								Border(1, tok.Warning).
								Center().
								Label("移除")
							rmBtn.Children(func() {
								ui.Text(c, "移除").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.WarningText).SingleLine()
							})
							if rmBtn.Clicked() {
								actionHandled = true
								s.OnRemoveHomePin(pin.ID)
							}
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
				components.Tooltip(c, row, tip)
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

func (s *Shell) renderHomeRecentSection(c *ui.Context, tok theme.Tokens, isMobile bool) {
	recents := s.homeRecentExperiments(5)
	ui.Column(c.Key("home-recent-sec")).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
		renderHomeSectionHeader(c, tok, "最近实验", len(recents), false)
		if len(recents) == 0 {
			components.Text(c, "暂无最近实验记录").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			return
		}
		card := ui.Column(c).FillWidth().Padding(float32(tok.Spacing4)).Gap(0).Clip()
		kit.ApplyElevation(card, tok, kit.ElevationCard)
		card.Children(func() {
			for idx, r := range recents {
				r := r
				if idx > 0 {
					ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)
				}
				rightMeta := firstNonEmptyStr(r.Date, r.Folder)
				subFolder := ""
				if r.Date != "" && r.Folder != "" {
					subFolder = r.Folder
				}
				row := kit.ListItem(c, fmt.Sprintf("home-recent-%d", idx), tok, kit.ListItemOptions{
					Label:    r.Title,
					Title:    kit.MiddleTruncate(r.Title, 32),
					Subtitle: subFolder,
					StartSlot: func() {
						kit.IconBox(c, tok, lucide.FlaskConical(), tok.TextMuted)
					},
					EndSlot: func() {
						if rightMeta != "" {
							ui.Text(c, rightMeta).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
								FontFeatures("tnum").SingleLine()
						}
					},
					HoverEndSlot: func() {
						renderHomeHoverActionPill(c, tok, "打开", false)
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
				components.Tooltip(c, row, tip)
				kit.ContextMenu(c, row, func(m *kit.Menu) {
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
