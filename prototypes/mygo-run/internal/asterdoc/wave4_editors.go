package asterdoc

import (
	"fmt"
	"strings"

	"asterlab-mygo-prototype/internal/theme"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/egoist/mygo/ui"
)

type cachedGelLanesState struct {
	sig   string
	state *vizui.GelLanesState
}

type cachedWBMembraneState struct {
	sig   string
	state *vizui.WBMembraneState
}

type cachedThermocyclerState struct {
	sig   string
	state *vizui.ThermocyclerState
}

type cachedWave4MasterMixState struct {
	sig   string
	state *vizui.MasterMixState
}

func localDocToCorePlates(doc *Document) *coreasterdoc.Document {
	if doc == nil {
		return nil
	}
	flat, _ := flattenModules(doc.Modules)
	out := &coreasterdoc.Document{Modules: make([]coreasterdoc.Module, 0, len(flat))}
	for _, m := range flat {
		cm := coreasterdoc.Module{ID: m.ID, Kind: m.Kind, Schema: m.Schema, Data: m.Data}
		if m.Kind == "plate" && m.Plate != nil {
			cm.Plate = localPlateToCorePlate(m.Plate)
		}
		out.Modules = append(out.Modules, cm)
	}
	return out
}

func (v *View) renderGelLanes(p *Plate) {
	if v == nil || p == nil {
		return
	}
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	model, ok := coreasterdoc.ParseGelLanesFromPlate(localPlateToCorePlate(p))
	if !ok {
		return
	}
	sig := fmt.Sprintf("t=%s|k=%s|u=%s|n=%d|%v", model.Title, model.GelKind, model.AxisUnit, len(model.Lanes), p.Layers)
	if v.vizGelLanesStates == nil {
		v.vizGelLanesStates = map[string]*cachedGelLanesState{}
	}
	cached := v.vizGelLanesStates[p.ID]
	if cached == nil {
		st := &vizui.GelLanesState{ID: p.ID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedGelLanesState{sig: sig, state: st}
		v.vizGelLanesStates[p.ID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = p.ID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		built := coreasterdoc.BuildPlateFromGelLanes(p.ID, st.Model.Title, st.Model)
		filterCorePlateGroupsToDoc(v.Doc, built)
		raw := corePlateToLocalMap(built)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|k=%s|u=%s|n=%d|%v", st.Model.Title, st.Model.GelKind, st.Model.AxisUnit, len(st.Model.Lanes), patch["layers"])
		v.emitModuleSelfEdit(p.ID, patch)
	}
	mobile := isMobileAsterdocViewport(v)
	if v.StepID != "" {
		vizui.RenderGelLanesContent(tok.Tokens, st, mobile)
	} else {
		vizui.RenderGelLanesBlock(tok.Tokens, st, mobile)
	}
}

func (v *View) renderWBMembrane(tok theme.Tokens, data map[string]any, editableDesign bool) {
	moduleID := textValue(data, "id")
	model, ok := coreasterdoc.ParseWBMembraneFromAttachment(data)
	if !ok {
		return
	}
	sig := fmt.Sprintf("t=%s|cuts=%d|strips=%d|%v", model.Title, len(model.CutLines), len(model.Strips), data["files"])
	if v.vizWBMembraneStates == nil {
		v.vizWBMembraneStates = map[string]*cachedWBMembraneState{}
	}
	cached := v.vizWBMembraneStates[moduleID]
	if cached == nil {
		st := &vizui.WBMembraneState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedWBMembraneState{sig: sig, state: st}
		v.vizWBMembraneStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.GelLabel = ResolvePlateDisplayTitle(v.Doc, st.Model.GelRef)
	if v.Doc != nil && strings.TrimSpace(st.Model.GelRef) != "" {
		for _, m := range v.Doc.Modules {
			if m.ID == st.Model.GelRef && m.Plate != nil {
				if pl := localPlateToCorePlate(m.Plate); pl != nil {
					if gm, okG := coreasterdoc.ParseGelLanesFromPlate(pl); okG {
						sampleCnt := 0
						for _, ln := range gm.Lanes {
							if strings.ToLower(strings.TrimSpace(ln.Role)) == "sample" {
								sampleCnt++
							}
						}
						if sampleCnt > 0 {
							st.SampleLaneCount = sampleCnt
						}
					}
				}
				break
			}
		}
	}
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		raw := coreasterdoc.SerializeWBMembraneToAttachment(moduleID, st.Model.Title, st.Model)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|cuts=%d|strips=%d|%v", st.Model.Title, len(st.Model.CutLines), len(st.Model.Strips), patch["files"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	mobile := isMobileAsterdocViewport(v)
	if v.StepID != "" {
		vizui.RenderWBMembraneContent(tok.Tokens, st, mobile)
	} else {
		vizui.RenderWBMembraneBlock(tok.Tokens, st, mobile)
	}
}

func (v *View) renderThermocycler(tok theme.Tokens, data map[string]any, editableDesign bool) {
	moduleID := textValue(data, "id")
	model, ok := coreasterdoc.ParseThermocyclerFromTimer(data)
	if !ok {
		return
	}
	sig := fmt.Sprintf("t=%s|p=%s|lid=%.1f|n=%d|%v", model.Title, model.Preset, model.LidTempC, len(model.Stages), data["phases"])
	if v.vizThermocyclerStates == nil {
		v.vizThermocyclerStates = map[string]*cachedThermocyclerState{}
	}
	cached := v.vizThermocyclerStates[moduleID]
	if cached == nil {
		st := &vizui.ThermocyclerState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedThermocyclerState{sig: sig, state: st}
		v.vizThermocyclerStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		raw := coreasterdoc.SerializeThermocyclerToTimer(moduleID, st.Model.Title, st.Model)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|p=%s|lid=%.1f|n=%d|%v", st.Model.Title, st.Model.Preset, st.Model.LidTempC, len(st.Model.Stages), patch["phases"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	mobile := isMobileAsterdocViewport(v)
	if v.StepID != "" {
		vizui.RenderThermocyclerContent(tok.Tokens, st, mobile)
	} else {
		vizui.RenderThermocyclerBlock(tok.Tokens, st, mobile)
	}
}

func (v *View) renderWave4MasterMix(tok theme.Tokens, moduleID string, data map[string]any, editableDesign bool) {
	coreDoc := localDocToCorePlates(v.Doc)
	model, ok := coreasterdoc.ParseMasterMixFromCalculator(coreDoc, data)
	if !ok {
		return
	}
	sig := fmt.Sprintf("t=%s|sm=%s|ref=%s|n=%d|v=%.2f|ov=%.1f|%v", model.Title, model.SourceMode, model.TargetRef.ContainerID, model.ReactionCount, model.ReactionVolUL, model.OveragePct, data["components"])
	if v.vizWave4MasterMixStates == nil {
		v.vizWave4MasterMixStates = map[string]*cachedWave4MasterMixState{}
	}
	cached := v.vizWave4MasterMixStates[moduleID]
	if cached == nil {
		st := &vizui.MasterMixState{ID: moduleID, Model: model, Doc: coreDoc, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedWave4MasterMixState{sig: sig, state: st}
		v.vizWave4MasterMixStates[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.SyncFromExternal(model, coreDoc)
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.Doc = coreDoc
	st.ContainerLabel = ResolvePlateDisplayTitle(v.Doc, st.Model.TargetRef.ContainerID)
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		raw := coreasterdoc.SerializeMasterMixToCalculator(moduleID, st.Model.Title, st.Model)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|sm=%s|ref=%s|n=%d|v=%.2f|ov=%.1f|%v", st.Model.Title, st.Model.SourceMode, st.Model.TargetRef.ContainerID, st.Model.ReactionCount, st.Model.ReactionVolUL, st.Model.OveragePct, patch["components"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	vizui.RenderMasterMixContent(tok.Tokens, st, isMobileAsterdocViewport(v))
}
