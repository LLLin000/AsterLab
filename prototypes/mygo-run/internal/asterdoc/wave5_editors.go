package asterdoc

import (
	"fmt"

	"asterlab-mygo-prototype/internal/theme"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/vizui"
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
		v.emitAnyModuleEdit(moduleID, patch)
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
		v.emitAnyModuleEdit(moduleID, patch)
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
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		raw := st.Model.ToBlockMap(moduleID)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|r=%d|%v", st.Model.Title, len(st.Model.Rows), patch["rows"])
		v.emitAnyModuleEdit(moduleID, patch)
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
		v.emitAnyModuleEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderQCGateContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderQCGateBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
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
		v.emitAnyModuleEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderScheduleCalendarContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderScheduleCalendarBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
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
		v.emitAnyModuleEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderGroupCompareContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderGroupCompareBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}
