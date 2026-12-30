package asterdoc

import (
	"fmt"
	"strings"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type cachedFactorialState struct {
	sig   string
	state *vizui.FactorialMatrixState
}

type cachedWorkflowDAGState struct {
	sig   string
	state *vizui.WorkflowDAGState
}

type cachedAliquotTransferState struct {
	sig   string
	state *vizui.AliquotTransferState
}

type cachedQCGateState struct {
	sig   string
	state *vizui.QCGateState
}

type cachedScheduleCalendarState struct {
	sig   string
	state *vizui.ScheduleCalendarState
}

type cachedGroupCompareState struct {
	sig   string
	state *vizui.GroupCompareState
}

func (v *View) renderFactorialMatrix(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseFactorialMatrix(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	sig := fmt.Sprintf("t=%s|s=%d|c=%d|%v", model.Title, model.Seed, len(model.Cells), data["rows"])
	if v.vizFactorialStates == nil {
		v.vizFactorialStates = map[string]*cachedFactorialState{}
	}
	cached := v.vizFactorialStates[moduleID]
	if cached == nil {
		st := &vizui.FactorialMatrixState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedFactorialState{sig: sig, state: st}
		v.vizFactorialStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		raw := st.Model.ToBlockMap(moduleID)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|s=%d|c=%d|%v", st.Model.Title, st.Model.Seed, len(st.Model.Cells), patch["rows"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderFactorialMatrixContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderFactorialMatrixBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderWorkflowDAG(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseWorkflowDAGFromSubflow(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	sig := fmt.Sprintf("t=%s|n=%d|%v", model.Title, len(model.Nodes), data["items"])
	if v.vizWorkflowDAGStates == nil {
		v.vizWorkflowDAGStates = map[string]*cachedWorkflowDAGState{}
	}
	cached := v.vizWorkflowDAGStates[moduleID]
	if cached == nil {
		st := &vizui.WorkflowDAGState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedWorkflowDAGState{sig: sig, state: st}
		v.vizWorkflowDAGStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		raw := st.Model.ToBlockMap(moduleID)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|n=%d|%v", st.Model.Title, len(st.Model.Nodes), patch["items"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderWorkflowDAGContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderWorkflowDAGBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderAliquotTransfer(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseAliquotTransfer(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	sig := fmt.Sprintf("t=%s|r=%d|%v", model.Title, len(model.Rows), data["rows"])
	if v.vizAliquotStates == nil {
		v.vizAliquotStates = map[string]*cachedAliquotTransferState{}
	}
	cached := v.vizAliquotStates[moduleID]
	if cached == nil {
		st := &vizui.AliquotTransferState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedAliquotTransferState{sig: sig, state: st}
		v.vizAliquotStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.SyncFromExternal(model)
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		raw := st.Model.ToBlockMap(moduleID)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|r=%d|%v", st.Model.Title, len(st.Model.Rows), patch["rows"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderAliquotTransferContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderAliquotTransferBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderQCGate(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseQCGatesFromChecklist(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	sig := fmt.Sprintf("t=%s|g=%d|%v", model.Title, len(model.Gates), data["items"])
	if v.vizQCGateStates == nil {
		v.vizQCGateStates = map[string]*cachedQCGateState{}
	}
	cached := v.vizQCGateStates[moduleID]
	if cached == nil {
		st := &vizui.QCGateState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedQCGateState{sig: sig, state: st}
		v.vizQCGateStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		raw := st.Model.ToBlockMap(moduleID)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|g=%d|%v", st.Model.Title, len(st.Model.Gates), patch["items"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderQCGateContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderQCGateBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func schedulePhaseStatusLabel(raw string) (string, components.BadgeVariant) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "done", "completed":
		return "已完成", components.BadgeSuccess
	case "in_progress", "active", "running":
		return "进行中", components.BadgeAccent
	case "skipped":
		return "已跳过", components.BadgeNeutral
	case "delayed", "shifted":
		return "已顺延", components.BadgeWarning
	case "", "planned", "pending":
		return "待执行", components.BadgeNeutral
	default:
		return raw, components.BadgeNeutral
	}
}

func resolveSchedulePredecessorName(events []coreasterdoc.ScheduleEvent, depID string) string {
	id := strings.TrimSpace(depID)
	if id == "" {
		return ""
	}
	for _, ev := range events {
		if ev.ID == id {
			if name := strings.TrimSpace(ev.Name); name != "" {
				return name
			}
		}
	}
	return ""
}

func (v *View) renderScheduleCalendarUI(tok theme.Tokens, st *vizui.ScheduleCalendarState, wrapped bool) {
	if st == nil {
		return
	}
	if st.Rev == nil {
		st.Rev = ui.NewSignal(uint64(1))
	}
	renderContent := func() {
		eval := coreasterdoc.EvaluateScheduleCalendar(st.Model)
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			title := strings.TrimSpace(st.Model.Title)
			if title == "" {
				title = "跨天纵向实验日程"
			}
			ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			kit.Badge(fmt.Sprintf("锚点 %s · D%d–D%d（%d 项）", st.Model.Anchor, eval.MinDay, eval.MaxDay, len(st.Model.Events)), components.BadgeAccent)
			if eval.ShiftedCount > 0 {
				kit.Badge(fmt.Sprintf("联动顺延 %d 项", eval.ShiftedCount), components.BadgeWarning)
			}
		})

		if len(st.Model.Events) > 0 {
			railNodes := make([]geo.StepRailNode, 0, len(st.Model.Events))
			for _, ev := range st.Model.Events {
				nodeState := geo.StatusPlanned
				switch strings.ToLower(strings.TrimSpace(ev.Status)) {
				case "done", "completed":
					nodeState = geo.StatusDone
				case "shifted", "delayed":
					nodeState = geo.StatusBlocked
				case "active", "running", "in_progress":
					nodeState = geo.StatusActive
				}
				meta := ev.Name
				if ev.TimeOfDay != "" {
					meta = ev.TimeOfDay
				}
				railNodes = append(railNodes, geo.StepRailNode{
					Label:  fmt.Sprintf("D%d", ev.DayOffset),
					Meta:   meta,
					State:  nodeState,
					Active: ev.DayOffset == 0 || ev.Status == "active" || ev.Status == "running" || ev.Status == "in_progress",
				})
			}
			geo.StepRail(tok.Tokens, railNodes, geo.WithStepAxis(geo.AxisHorizontal), geo.WithSignalDoneNodes(), geo.WithStepRailLabel("锚点日程"))
		}

		ui.Column().Style(
			style.Width(style.Fill),
			style.Radius(float32(tok.PanelRadius)),
			style.Background(tok.Canvas),
			style.BorderWidth(1),
			style.BorderColor(tok.BorderSubtle),
			style.Overflow(style.Clip),
		).Children(func() {
			for idx := range st.Model.Events {
				ev := st.Model.Events[idx]
				if idx > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
				}
				ui.Row().Style(
					style.Width(style.Fill),
					style.Wrap(true),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				).Children(func() {
					kit.Badge(fmt.Sprintf("D%d", ev.DayOffset), components.BadgeAccent)
					ui.Text(ev.Name).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text))
					if ev.TimeOfDay != "" {
						ui.Text(ev.TimeOfDay).Style(style.FontSize(float32(tok.TextData)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					}
					if ev.DependsOn != "" {
						if depName := resolveSchedulePredecessorName(st.Model.Events, ev.DependsOn); depName != "" {
							ui.Text("前置："+depName).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						}
					}
					stLabel, stTone := schedulePhaseStatusLabel(ev.Status)
					kit.Badge(stLabel, stTone)
					ui.Spacer()
					if !st.ReadOnly {
						minusBtn := components.Button("-1d", components.ButtonGhost).Key(fmt.Sprintf("cal-shift-minus:%s:%s", st.ID, ev.ID)).Label("提前 1 天")
						components.Tooltip(minusBtn, "提前 1 天")
						minusBtn.OnClick(func() {
							_, _ = coreasterdoc.ShiftEventDay(&st.Model, ev.ID, -1)
							st.Rev.Update(func(n uint64) uint64 { return n + 1 })
							if st.OnChange != nil {
								st.OnChange()
							}
						})
						plusBtn := components.Button("+1d", components.ButtonGhost).Key(fmt.Sprintf("cal-shift-plus:%s:%s", st.ID, ev.ID)).Label("顺延 1 天")
						components.Tooltip(plusBtn, "顺延 1 天")
						plusBtn.OnClick(func() {
							_, _ = coreasterdoc.ShiftEventDay(&st.Model, ev.ID, 1)
							st.Rev.Update(func(n uint64) uint64 { return n + 1 })
							if st.OnChange != nil {
								st.OnChange()
							}
						})
					}
				})
			}
		})

		for _, iss := range eval.Issues {
			tone := components.BadgeWarning
			if iss.Blocking {
				tone = components.BadgeDanger
			}
			kit.Badge(iss.Message, tone)
		}
	}

	ui.DynamicOn(st.Rev.Get, func(uint64) {
		if wrapped {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing12)),
				style.Radius(float32(tok.PanelRadius)),
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
				style.Gap(float32(tok.Spacing12)),
			).Children(renderContent)
		} else {
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(renderContent)
		}
	})
}

func (v *View) renderScheduleCalendar(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseScheduleCalendarFromTimer(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	sig := fmt.Sprintf("t=%s|d=%d|e=%d|%v", model.Title, model.TotalDays, len(model.Events), data["phases"])
	if v.vizScheduleCalendarStates == nil {
		v.vizScheduleCalendarStates = map[string]*cachedScheduleCalendarState{}
	}
	cached := v.vizScheduleCalendarStates[moduleID]
	if cached == nil {
		st := &vizui.ScheduleCalendarState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedScheduleCalendarState{sig: sig, state: st}
		v.vizScheduleCalendarStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		raw := st.Model.ToBlockMap(moduleID)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|d=%d|e=%d|%v", st.Model.Title, st.Model.TotalDays, len(st.Model.Events), patch["phases"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	v.renderScheduleCalendarUI(tok, st, v.StepID == "")
}

func (v *View) renderGroupCompare(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseGroupCompare(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	sig := fmt.Sprintf("t=%s|tk=%s|b=%v|r=%d|%v", model.Title, model.TestKind, model.Blinded, len(model.Rows), data["rows"])
	if v.vizGroupCompareStates == nil {
		v.vizGroupCompareStates = map[string]*cachedGroupCompareState{}
	}
	cached := v.vizGroupCompareStates[moduleID]
	if cached == nil {
		st := &vizui.GroupCompareState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedGroupCompareState{sig: sig, state: st}
		v.vizGroupCompareStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		raw := st.Model.ToBlockMap(moduleID)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|tk=%s|b=%v|r=%d|%v", st.Model.Title, st.Model.TestKind, st.Model.Blinded, len(st.Model.Rows), patch["rows"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderGroupCompareContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderGroupCompareBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}
