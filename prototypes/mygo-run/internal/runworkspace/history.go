package runworkspace

import (
	"fmt"
	"strings"

	"asterlab-mygo-prototype/internal/notebook/record"
	"asterlab-mygo-prototype/internal/theme"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// historyRecord returns the shared Core record projection for the history
// tab plus the frozen task skeleton, both through host callbacks. The
// projection is Core's single read-only RecordProjection, memoized by the
// host's opaque key (Run revision, asset coordinates, FOV plan, view); the
// UI never re-derives plan slots, groups or counts. A nil FetchRecord means
// the host has nothing to project, and the history tab keeps its
// entry-level rendering only.
func (s *State) historyRecord() (proj *record.Projection, tasks []record.TaskStatus) {
	if s == nil || s.Callbacks.FetchRecord == nil {
		return nil, nil
	}
	bench := s.bench()
	key, fetched, err := s.Callbacks.FetchRecord()
	if err != nil {
		bench.historyErr = err.Error()
		return nil, nil
	}
	bench.historyErr = ""
	if bench.historyProj == nil || bench.historyKey != string(key) {
		cp := fetched
		bench.historyProj = &cp
		bench.historyKey = string(key)
	}
	// Tasks come from the host's frozen view model (Core-delivered snapshot);
	// Go never re-derives them.
	if s != nil && s.VM != nil {
		for _, st := range s.VM.Steps {
			if st == nil {
				continue
			}
			tasks = append(tasks, record.TaskStatus{
				Key:       st.TaskKey,
				Title:     st.StepTitle,
				Timepoint: st.Timepoint,
				Status:    string(st.Status),
			})
		}
	}
	return bench.historyProj, tasks
}

// InvalidateRecord drops the memoized history projection so the next frame
// refetches from Core. The host calls it after transitions that never bump
// the Run revision (sign/archive flips the persisted archive state, not the
// snapshot); every snapshot or asset change already moves the host key.
func (s *State) InvalidateRecord() {
	if s == nil {
		return
	}
	bench := s.bench()
	bench.historyKey = ""
	bench.historyProj = nil
	bench.historyErr = ""
}

// renderHistoryRecord draws the shared Core projection above the entry
// timeline: planned-vs-actual parameter groups, the frozen plan skeleton,
// then the capture audit matrix. The entries below stay exactly as
// notebook.Build projects them; this section never replaces the timeline.
func renderHistoryRecord(s *State, proj *record.Projection, tasks []record.TaskStatus, t *ui.Theme, tokens theme.Tokens) {
	if proj == nil {
		return
	}
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
		renderHistorySummary(proj, tasks, t, tokens)
		renderHistoryMatrix(proj, s.bench().Blind, t, tokens)
	})
}

func renderHistorySummary(proj *record.Projection, tasks []record.TaskStatus, t *ui.Theme, tokens theme.Tokens) {
	counts := record.Summarize(*proj, tasks)
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1.5))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tokens.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("计划 vs 实际").Style(style.FontSize(float32(tokens.TextSection)), style.FontWeight(600), style.TextColor(t.Text))
			ui.Spacer()
			// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(record.Headline(counts)).Style(style.FontSize(t.Rem(.7)), style.TextColor(t.TextMuted), style.FontFeatures("tnum"))
		})
		for _, task := range tasks {
			task := task
			title := task.Title
			if strings.TrimSpace(title) == "" {
				title = task.Key
			}
			line := title
			if strings.TrimSpace(task.Timepoint) != "" {
				line += " · " + task.Timepoint
			}
			// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line+" · "+record.TaskStatusWord(task.Status)).Style(style.FontSize(t.Rem(.72)), style.TextColor(t.TextMuted))
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, group := range record.GroupParameters(proj.Parameters) {
			group := group
			// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tokens.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tokens.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(1.5), t.Space(2)), style.Radius(6), style.Background(tokens.Elevated), style.BorderWidth(1), style.BorderColor(tokens.Border), style.Gap(t.Space(.75))).Children(func() {
				// TODO(mygo 1.0): .FontSize(t.Rem(.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(group.Title).Style(style.FontSize(t.Rem(.8)), style.FontWeight(style.Bold), style.TextColor(t.Text))
				for _, row := range group.Rows {
					row := row
					// TODO(mygo 1.0): .FontSize(t.Rem(.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%s：计划 %s → 实际 %s（%s）", row.Label, row.Planned, row.Actual, row.Status).
						Style(style.FontSize(t.Rem(.72)), style.TextColor(t.Text))
				}
			})
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, issue := range proj.Issues {
			issue := issue
			// TODO(mygo 1.0): .FontSize(t.Rem(.68)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tokens.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("缺项 "+issue.Code+"："+issue.Message).Style(style.FontSize(t.Rem(.68)), style.TextColor(tokens.WarningText))
		}
	})
}

func renderHistoryMatrix(proj *record.Projection, blind bool, t *ui.Theme, tokens theme.Tokens) {
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(1.5))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tokens.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("采图对账").Style(style.FontSize(float32(tokens.TextSection)), style.FontWeight(600), style.TextColor(t.Text))
			ui.Spacer()
			counts := record.Summarize(*proj, nil)
			// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d 孔位时间点 · 缺 %d 视野", len(record.MatrixCells(*proj)), counts.ImagesMissing).
				Style(style.FontSize(t.Rem(.7)), style.TextColor(t.TextMuted), style.FontFeatures("tnum"))
		})
		cells := record.MatrixCells(*proj)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(cells) == 0 {
			// TODO(mygo 1.0): .FontSize(t.Rem(.74)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("暂无采图记录。").Style(style.FontSize(t.Rem(.74)), style.TextColor(t.TextMuted))
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, cell := range cells {
			cell := cell
			label := fmt.Sprintf("%s · %s %d/%d", cell.Well, cell.Timepoint, cell.Filled, cell.Planned)
			bg, fg := tokens.Elevated, t.TextMuted
			if cell.Planned > 0 && cell.Filled == cell.Planned {
				bg, fg = tokens.SuccessBg, tokens.SuccessText
			} else if cell.Filled > 0 {
				bg, fg = tokens.WarningBg, tokens.WarningText
			}
			// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tokens.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(1), t.Space(1.5)), style.Radius(6), style.Background(bg), style.BorderWidth(1), style.BorderColor(tokens.Border), style.Gap(t.Space(.5))).Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(1.5))).Children(func() {
					// TODO(mygo 1.0): .FontSize(t.Rem(.74)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label).Style(style.FontSize(t.Rem(.74)), style.FontWeight(style.Bold), style.TextColor(fg), style.FontFeatures("tnum"))
					ui.Spacer()
					// TODO(mygo 1.0): .FontSize(t.Rem(.68)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(t.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(matrixGroups(*proj, cell.Well, blind)).
						Style(style.FontSize(t.Rem(.68)), style.TextColor(t.TextMuted))
				})
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(proj.Images.UnlocatedAssetIDs) > 0 {
			// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tokens.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("未定位图 %d 张：%s", len(proj.Images.UnlocatedAssetIDs),
				strings.Join(proj.Images.UnlocatedAssetIDs, "、")).
				Style(style.FontSize(t.Rem(.7)), style.TextColor(tokens.WarningText))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(proj.Images.UnplannedAssetIDs) > 0 {
			// TODO(mygo 1.0): .FontSize(t.Rem(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tokens.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("计划外图 %d 张：%s", len(proj.Images.UnplannedAssetIDs),
				strings.Join(proj.Images.UnplannedAssetIDs, "、")).
				Style(style.FontSize(t.Rem(.7)), style.TextColor(tokens.WarningText))
		}
	})
}

// matrixGroups names the group of one well, masked under blinding. Well
// identity is never masked: wells are coordinates, not group identity.
func matrixGroups(proj record.Projection, well string, blind bool) string {
	if blind || proj.View == "blind" {
		return "已设盲"
	}
	for _, plate := range proj.Images.Plates {
		for _, row := range plate.Wells {
			if strings.ToUpper(strings.TrimSpace(row.Coordinate)) != well {
				continue
			}
			if row.GroupLabel == nil || strings.TrimSpace(*row.GroupLabel) == "" {
				return "未分组"
			}
			return *row.GroupLabel
		}
	}
	return "未分组"
}
