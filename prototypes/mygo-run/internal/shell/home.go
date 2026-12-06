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
		padB = s.MobileBottomReserve(c) + float32(tok.Spacing12)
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
						s.renderHomeUtilityColumn(c, tok, selectedAg, false)
					})
				})
				return
			}

			ui.Column(c.Key("home-single-col")).FillWidth().Gap(float32(tok.Spacing16)).Children(func() {
				s.renderHomeAgendaColumn(c, tok, today, todayYMD, selDate, selYMD, selectedAg, todayAg, isMobile)
				ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)
				s.renderHomeUtilityColumn(c, tok, selectedAg, isMobile)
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
			quickBtn := components.IconButton(c.Key("home-quick-open"), lucide.Command(), "快速打开 (Ctrl+O)", components.IconButtonPlain)
			components.Tooltip(c, quickBtn, "快速打开 (Ctrl+O)")
			if quickBtn.Clicked() {
				s.PaletteMode = "files"
				s.PaletteOpen = true
				s.PaletteCursor = 0
			}
			searchBtn := components.IconButton(c.Key("home-global-search"), lucide.Search(), "全局搜索 (Ctrl+Shift+F)", components.IconButtonPlain)
			components.Tooltip(c, searchBtn, "全局搜索 (Ctrl+Shift+F)")
			if searchBtn.Clicked() {
				s.GlobalSearchOpen = true
				s.refreshGlobalSearch()
			}
		}
		if components.Button(c.Key("home-new-exp-cta"), "+ 新建实验", components.ButtonPrimary).Shrink(0).Clicked() {
			s.triggerCreateBlankExperiment()
		}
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
	// 1. Concrete named "需要处理" resume row (deterministic priority)
	if cand := selectHomeResumeCandidate(selectedAg, todayAg, s.Experiments); cand != nil {
		s.renderHomeResumeStrip(c, tok, *cand)
	}

	// 2. 7-Day Week Date Strip + navigation controls + full calendar entry
	weekStart := selDate.AddDate(0, 0, -weekdayMondayIndex(selDate.Weekday()))
	weekEnd := weekStart.AddDate(0, 0, 6)
	rangeLbl := fmt.Sprintf("%s – %s", weekStart.Format("01/02"), weekEnd.Format("01/02"))

	ui.Row(c.Key("home-week-nav")).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
		components.Text(c, rangeLbl).FontSize(float32(tok.TextSection)).Bold().
			TextColor(tok.Text).FontFeatures("tnum").SingleLine()
		if components.Button(c.Key("home-prev-week"), "‹ 上一周", components.ButtonGhost).Clicked() {
			s.HomeDate = selDate.AddDate(0, 0, -7).Format("2006-01-02")
		}
		if components.Button(c.Key("home-back-today"), "返回今天", components.ButtonOutline).Clicked() {
			s.HomeDate = todayYMD
		}
		if components.Button(c.Key("home-next-week"), "下一周", components.ButtonGhost).Clicked() {
			s.HomeDate = selDate.AddDate(0, 0, 7).Format("2006-01-02")
		}
		ui.Spacer(c)
		if components.Button(c.Key("home-open-cal"), "完整日历 ↗", components.ButtonGhost).Clicked() {
			s.SelectedDate = selYMD
			s.CalendarCursor = selYMD
			s.OpenCalendarTab()
		}
	})

	s.renderHomeWeekDateStrip(c, tok, weekStart, todayYMD, selYMD, isMobile)

	// 3. Selected-date agenda + real-time buckets + explicit empty state
	todayHeading := "当日安排"
	if selYMD == todayYMD {
		todayHeading = "今日安排"
	}
	totalItems := len(selectedAg.DateActions) + len(selectedAg.DateCompleted) +
		len(selectedAg.OverdueIncomplete) + len(selectedAg.Waiting) + len(selectedAg.Unscheduled)

	if totalItems == 0 {
		s.renderHomeEmptyAgendaState(c, tok, selYMD)
		return
	}

	s.renderAgendaProjectionBuckets(c, tok, selectedAg, agendaBucketRenderOpts{
		keyPrefix:          "hm",
		todayHeading:       todayHeading,
		completedHeading:   "已完成记录",
		overdueHeading:     "需要处理",
		waitingHeading:     "正在等待",
		unscheduledHeading: "待安排",
		flatPaperRows:      true,
		unscheduledAsChips: false,
		showEmptyDateNote:  len(selectedAg.DateActions) == 0 && len(selectedAg.DateCompleted) == 0,
		selectedDateYMD:    selYMD,
	})
}

func (s *Shell) renderHomeResumeStrip(c *ui.Context, tok theme.Tokens, cand homeResumeCandidate) {
	accentCol := tok.Accent
	badgeBg := tok.SelectedRow
	badgeFg := tok.Text
	if cand.IsOverdue {
		accentCol = tok.Warning
		badgeBg = tok.WarningBg
		badgeFg = tok.WarningText
	}
	titleText := cand.Title
	if cand.StepTitle != "" && cand.StepTitle != cand.Title {
		titleText = cand.Title + " · " + cand.StepTitle
	}

	ui.Row(c.Key("home-resume-row")).FillWidth().
		Padding(float32(tok.Spacing8), float32(tok.Spacing12)).
		Radius(float32(tok.ControlRadius)).
		Background(tok.Elevated).
		Border(1, tok.BorderSubtle).
		AlignItems(ui.Center).
		Gap(float32(tok.Spacing8)).Children(func() {
		kit.IconBox(c, tok, lucide.Play(), accentCol)
		ui.Box(c).Padding(0, float32(tok.Spacing8)).
			Radius(float32(tok.ControlRadius)).
			Background(badgeBg).Shrink(0).Children(func() {
			components.Text(c, cand.Badge).FontSize(float32(tok.TextMeta)).Bold().TextColor(badgeFg).SingleLine()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(float32(tok.Spacing4)*0.25).Children(func() {
			components.Text(c, titleText).FontSize(float32(tok.TextData)).Bold().
				TextColor(tok.Text).SingleLine().Ellipsis("…")
			if cand.Meta != "" {
				components.Text(c, cand.Meta).FontSize(float32(tok.TextMeta)).
					TextColor(tok.TextMuted).FontFeatures("tnum").SingleLine().Ellipsis("…")
			}
		})
		if components.Button(c.Key("home-resume-btn"), "继续 →", components.ButtonSecondary).Shrink(0).Clicked() {
			s.dispatchOpenIntent(OpenExperimentIntent{
				FilePath: cand.RelPath,
				Title:    cand.Title,
				StepID:   cand.StepID,
				Mode:     OpenModeLab,
			})
		}
	})
}

func (s *Shell) renderHomeWeekDateStrip(c *ui.Context, tok theme.Tokens, weekStart time.Time, todayYMD, selYMD string, isMobile bool) {
	cellH := float32(tok.Spacing48) + float32(tok.Spacing8)
	if isMobile {
		cellH = float32(tok.Spacing48) + float32(tok.Spacing12)
	}
	ui.Row(c.Key("home-week-strip")).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
		for i := 0; i < 7; i++ {
			day := weekStart.AddDate(0, 0, i)
			ymd := day.Format("2006-01-02")
			isToday := ymd == todayYMD
			isSel := ymd == selYMD
			hasItems := s.homeHasDateItems(ymd)

			bg := ui.Transparent
			borderW := float32(0)
			borderCol := ui.Transparent
			numCol := tok.Text
			wdCol := tok.TextMuted

			if isToday && isSel {
				bg = tok.Accent
				numCol = tok.AccentText
				wdCol = tok.AccentText
			} else if isSel {
				bg = tok.SelectedRow
				borderW = 1
				borderCol = tok.BorderStrong
				numCol = tok.Text
				wdCol = tok.Text
			} else if isToday {
				borderW = 1
				borderCol = tok.Accent
				numCol = tok.Accent
				wdCol = tok.Accent
			}

			cell := ui.ButtonBase(c.Key("home-day-"+ymd)).Grow(1).MinWidth(0).Height(cellH).
				Radius(float32(tok.ControlRadius)).Background(bg).Border(borderW, borderCol).
				Center().Label("日期 " + ymd)
			if !isSel && cell.Hovered() {
				cell.Background(tok.GhostHover)
			}
			theme.ApplyTactilePress(cell)
			cell.Children(func() {
				ui.Column(c).Center().Gap(float32(tok.Spacing4)*0.5).Children(func() {
					components.Text(c, weekdayCNShort(day.Weekday())).
						FontSize(float32(tok.TextMeta)).TextColor(wdCol).SingleLine()
					components.Text(c, fmt.Sprintf("%d", day.Day())).
						FontSize(float32(tok.TextBody)).Bold().TextColor(numCol).
						FontFeatures("tnum").SingleLine()
					dotCol := ui.Transparent
					if hasItems {
						dotCol = tok.Accent
						if isToday && isSel {
							dotCol = tok.AccentText
						}
					}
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

func (s *Shell) renderHomeEmptyAgendaState(c *ui.Context, tok theme.Tokens, selYMD string) {
	ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)
	ui.Column(c.Key("home-empty-agenda")).FillWidth().
		Padding(float32(tok.Spacing24), float32(tok.Spacing16)).
		Center().Gap(float32(tok.Spacing8)).Children(func() {
		kit.IconBox(c, tok, lucide.CalendarDays(), tok.TextMuted)
		components.Text(c, "该日暂无安排的实验").FontSize(float32(tok.TextBody)).Bold().TextColor(tok.Text)
		components.Text(c, "可点击右上角「+ 新建实验」记录笔记，或将该日排期加入日历。").
			FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
		if s.OnCreateForDate != nil || s.OnCreate != nil {
			if components.Button(c.Key("home-empty-schedule-btn"), "在此日安排实验", components.ButtonOutline).Clicked() {
				s.triggerCreateForDate(selYMD)
			}
		}
	})
}

func (s *Shell) renderHomeUtilityColumn(c *ui.Context, tok theme.Tokens, selectedAg vault.DayAgendaProjection, isMobile bool) {
	// 1. Horizontal uniform line-icon bench tools
	ui.Column(c.Key("home-tools-sec")).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
		components.Text(c, "台面工具").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
		ui.Row(c.Key("home-tools-bar")).FillWidth().Wrap().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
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
			for _, tb := range toolsList {
				tb := tb
				btn := ui.ButtonBase(c.Key("home-tool-"+tb.key)).
					Padding(float32(tok.Spacing4), float32(tok.Spacing8)).
					Radius(float32(tok.ControlRadius)).
					Label(tb.label)
				if isMobile {
					btn.MinHeight(float32(tok.Spacing48))
				}
				if btn.Hovered() {
					btn.Background(tok.GhostHover)
				}
				theme.ApplyTactilePress(btn)
				btn.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
						kit.IconBox(c, tok, tb.icon, tok.Text)
						components.Text(c, tb.label).FontSize(float32(tok.TextData)).TextColor(tok.Text).SingleLine()
					})
				})
				components.Tooltip(c, btn, "打开工作台 · "+tb.label)
				if btn.Clicked() {
					s.OpenWorkbench(tb.toolID, tb.subTarget)
				}
			}

			moreBtn := ui.ButtonBase(c.Key("home-tool-more")).
				Padding(float32(tok.Spacing4), float32(tok.Spacing8)).
				Radius(float32(tok.ControlRadius)).
				Label("更多")
			if isMobile {
				moreBtn.MinHeight(float32(tok.Spacing48))
			}
			if moreBtn.Hovered() {
				moreBtn.Background(tok.GhostHover)
			}
			moreBtn.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
					kit.IconBox(c, tok, lucide.Ellipsis(), tok.TextMuted)
					components.Text(c, "更多").FontSize(float32(tok.TextData)).TextColor(tok.TextMuted).SingleLine()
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
		})
	})

	ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)

	// 2. Compact single-line HomePins list
	s.renderHomePinsSection(c, tok, isMobile)

	ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)

	// 3. Recent non-template experiments (3-5 rows)
	s.renderHomeRecentSection(c, tok, isMobile)

	// 4. Conditional overdue / expiry alerts ONLY (no duplicate running timer bar)
	s.renderHomeConditionalAlerts(c, tok, selectedAg)
}

func (s *Shell) renderHomePinsSection(c *ui.Context, tok theme.Tokens, isMobile bool) {
	ui.Column(c.Key("home-pins-sec")).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
		components.Text(c, "固定入口").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
		if len(s.HomePins) == 0 {
			components.Text(c, "暂无固定入口，可在文件树或工具中固定常用目标。").
				FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			return
		}
		limit := len(s.HomePins)
		if limit > 8 {
			limit = 8
		}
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
			if pin.Status == "trashed" || pin.Status == "missing" {
				icon = lucide.TriangleAlert()
				icoCol = tok.Warning
			}
			label := firstNonEmptyStr(pin.Label, pin.Target, "未命名入口")
			tip := label
			if pin.Target != "" && pin.Target != label {
				tip = label + " · " + pin.Target
			}

			ui.Row(c.Key("home-pin-row-"+pin.ID)).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing4)).Children(func() {
				btn := ui.ButtonBase(c.Key("home-pin-"+pin.ID)).Grow(1).MinWidth(0).
					Padding(float32(tok.Spacing4), float32(tok.Spacing4)).
					Radius(float32(tok.ControlRadius)).Justify(ui.Start).Label(label)
				if isMobile {
					btn.MinHeight(float32(tok.Spacing48))
				}
				if btn.Hovered() {
					btn.Background(tok.GhostHover)
				}
				btn.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
						kit.IconBox(c, tok, icon, icoCol)
						txtCol := tok.Text
						if pin.Status == "trashed" || pin.Status == "missing" {
							txtCol = tok.TextMuted
						}
						components.Text(c, label).FontSize(float32(tok.TextData)).TextColor(txtCol).
							SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
						switch pin.Status {
						case "trashed":
							components.Text(c, "已移入回收站").FontSize(float32(tok.TextMeta)).TextColor(tok.WarningText).SingleLine().Shrink(0)
						case "missing":
							components.Text(c, "已失效").FontSize(float32(tok.TextMeta)).TextColor(tok.WarningText).SingleLine().Shrink(0)
						}
					})
				})
				components.Tooltip(c, btn, tip)
				if btn.Clicked() {
					s.openHomePin(pin)
				}
				if (pin.Status == "trashed" || pin.Status == "missing") && s.OnRemoveHomePin != nil {
					if components.Button(c.Key("home-pin-rm-"+pin.ID), "移除", components.ButtonGhost).Shrink(0).Clicked() {
						s.OnRemoveHomePin(pin.ID)
					}
				}
			})
		}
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
	ui.Column(c.Key("home-recent-sec")).FillWidth().Gap(float32(tok.Spacing4)).Children(func() {
		components.Text(c, "最近实验").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.TextMuted)
		if len(recents) == 0 {
			components.Text(c, "暂无最近实验记录").FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted)
			return
		}
		for idx, r := range recents {
			r := r
			if idx > 0 {
				ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)
			}
			rowBtn := ui.ButtonBase(c.Key(fmt.Sprintf("home-recent-%d", idx))).FillWidth().
				Padding(float32(tok.Spacing4), float32(tok.Spacing4)).
				Radius(float32(tok.ControlRadius)).Justify(ui.Start).Label(r.Title)
			if isMobile {
				rowBtn.MinHeight(float32(tok.Spacing48))
			}
			if rowBtn.Hovered() {
				rowBtn.Background(tok.GhostHover)
			}
			rowBtn.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(float32(tok.Spacing8)).Children(func() {
					kit.IconBox(c, tok, lucide.FlaskConical(), tok.TextMuted)
					components.Text(c, r.Title).FontSize(float32(tok.TextData)).TextColor(tok.Text).
						SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
					meta := firstNonEmptyStr(r.Date, r.Folder)
					if meta != "" {
						components.Text(c, meta).FontSize(float32(tok.TextMeta)).TextColor(tok.TextMuted).
							FontFeatures("tnum").SingleLine().Shrink(0)
					}
				})
			})
			tip := r.Title
			if r.RelPath != "" {
				tip = r.Title + " · " + r.RelPath
			}
			components.Tooltip(c, rowBtn, tip)
			if rowBtn.Clicked() {
				s.dispatchOpenIntent(OpenExperimentIntent{
					FilePath: r.RelPath,
					Title:    r.Title,
					Mode:     OpenModeDefault,
				})
			}
		}
	})
}

func (s *Shell) renderHomeConditionalAlerts(c *ui.Context, tok theme.Tokens, selectedAg vault.DayAgendaProjection) {
	expiryItems := s.homeExpiryAlertItems()
	overdueCnt := len(selectedAg.OverdueIncomplete)
	if overdueCnt == 0 && len(expiryItems) == 0 {
		return
	}

	ui.Box(c).FillWidth().Height(1).Background(tok.HairlineDivider)
	ui.Column(c.Key("home-alerts-sec")).FillWidth().Gap(float32(tok.Spacing8)).Children(func() {
		components.Text(c, "需关注提醒").FontSize(float32(tok.TextMeta)).Bold().TextColor(tok.WarningText)
		if overdueCnt > 0 {
			top := selectedAg.OverdueIncomplete[0]
			msg := fmt.Sprintf("有 %d 项逾期未完实验（如「%s」）", overdueCnt, top.DocTitle)
			kit.InlineBanner(c, tok, lucide.TriangleAlert(), kit.BannerWarning, msg, "查看", func() {
				s.dispatchOpenIntent(OpenExperimentIntent{
					FilePath: top.RelPath,
					Title:    top.DocTitle,
					StepID:   firstNonEmptyStr(top.StepID, top.ResumeStepID),
					Mode:     OpenModeLab,
				})
			})
		}
		if len(expiryItems) > 0 {
			expiredCnt, nearCnt := 0, 0
			for _, it := range expiryItems {
				if it.Status == "expired" {
					expiredCnt++
				} else {
					nearCnt++
				}
			}
			tone := kit.BannerWarning
			if expiredCnt > 0 {
				tone = kit.BannerDanger
			}
			msg := ""
			switch {
			case expiredCnt > 0 && nearCnt > 0:
				msg = fmt.Sprintf("试剂效期：%d 项已过期 · %d 项临期", expiredCnt, nearCnt)
			case expiredCnt > 0:
				msg = fmt.Sprintf("试剂效期：%d 项已过期", expiredCnt)
			default:
				msg = fmt.Sprintf("试剂效期：%d 项临近效期", nearCnt)
			}
			kit.InlineBanner(c, tok, lucide.Package(), tone, msg, "查看试剂", func() {
				s.OpenWorkbench("pantry", "shelf")
			})
		}
	})
}
