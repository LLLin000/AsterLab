package asterdoc

import (
	"fmt"

	"asterlab-mygo-prototype/internal/theme"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/egoist/mygo/ui"
)

type cachedCryoBoxState struct {
	sig   string
	state *vizui.CryoBoxState
}

type cachedCultureDishState struct {
	sig   string
	state *vizui.CultureDishState
}

type cachedAnimalCageState struct {
	sig   string
	state *vizui.AnimalCageState
}

type cachedRandomizationState struct {
	sig   string
	state *vizui.RandomizationState
}

type cachedCentrifugeState struct {
	sig   string
	state *vizui.CentrifugeState
}

type cachedMolarityState struct {
	sig   string
	state *vizui.MolarityState
}

type cachedReagentBudgetState struct {
	sig   string
	state *vizui.ReagentBudgetState
}

type cachedMultilayerStackState struct {
	sig   string
	state *vizui.MultilayerStackState
}

type cachedQuantCanvasState struct {
	sig   string
	state *vizui.QuantCanvasState
}

type wave6ViewCache struct {
	cryoBox         map[string]*cachedCryoBoxState
	cultureDish     map[string]*cachedCultureDishState
	animalCage      map[string]*cachedAnimalCageState
	randomization   map[string]*cachedRandomizationState
	centrifuge      map[string]*cachedCentrifugeState
	molarity        map[string]*cachedMolarityState
	reagentBudget   map[string]*cachedReagentBudgetState
	multilayerStack map[string]*cachedMultilayerStackState
	quantCanvas     map[string]*cachedQuantCanvasState
}

func getWave6Cache(v *View) *wave6ViewCache {
	if v == nil {
		return &wave6ViewCache{
			cryoBox:         map[string]*cachedCryoBoxState{},
			cultureDish:     map[string]*cachedCultureDishState{},
			animalCage:      map[string]*cachedAnimalCageState{},
			randomization:   map[string]*cachedRandomizationState{},
			centrifuge:      map[string]*cachedCentrifugeState{},
			molarity:        map[string]*cachedMolarityState{},
			reagentBudget:   map[string]*cachedReagentBudgetState{},
			multilayerStack: map[string]*cachedMultilayerStackState{},
			quantCanvas:     map[string]*cachedQuantCanvasState{},
		}
	}
	if v.wave6Cache == nil {
		v.wave6Cache = &wave6ViewCache{
			cryoBox:         map[string]*cachedCryoBoxState{},
			cultureDish:     map[string]*cachedCultureDishState{},
			animalCage:      map[string]*cachedAnimalCageState{},
			randomization:   map[string]*cachedRandomizationState{},
			centrifuge:      map[string]*cachedCentrifugeState{},
			molarity:        map[string]*cachedMolarityState{},
			reagentBudget:   map[string]*cachedReagentBudgetState{},
			multilayerStack: map[string]*cachedMultilayerStackState{},
			quantCanvas:     map[string]*cachedQuantCanvasState{},
		}
	}
	return v.wave6Cache
}

func (v *View) renderCryoBox(p *Plate) {
	if v == nil || p == nil {
		return
	}
	model, ok := coreasterdoc.ParseCryoBoxFromPlate(localPlateToCorePlate(p))
	if !ok {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	cache := getWave6Cache(v)
	sig := fmt.Sprintf("t=%s|b=%s|r=%d|c=%d|s=%d", model.Title, model.BoxID, model.Rows, model.Cols, len(model.Slots))
	cached := cache.cryoBox[p.ID]
	if cached == nil {
		st := &vizui.CryoBoxState{ID: p.ID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedCryoBoxState{sig: sig, state: st}
		cache.cryoBox[p.ID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = p.ID
	st.ReadOnly = v.ReadOnly || v.Mode != ModeDesign
	st.OnChange = func() {
		built := coreasterdoc.BuildPlateFromCryoBox(p.ID, st.Model)
		filterCorePlateGroupsToDoc(v.Doc, built)
		raw := corePlateToLocalMap(built)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|b=%s|r=%d|c=%d|s=%d", st.Model.Title, st.Model.BoxID, st.Model.Rows, st.Model.Cols, len(st.Model.Slots))
		v.emitModuleSelfEdit(p.ID, patch)
	}
	if v.StepID != "" {
		vizui.RenderCryoBoxContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderCryoBoxBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderCultureDish(p *Plate) {
	if v == nil || p == nil {
		return
	}
	model, ok := coreasterdoc.ParseCultureDishFromPlate(localPlateToCorePlate(p))
	if !ok {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	cache := getWave6Cache(v)
	sig := fmt.Sprintf("t=%s|r=%d|c=%d|s=%d", model.Title, model.Rows, model.Cols, len(model.Slots))
	cached := cache.cultureDish[p.ID]
	if cached == nil {
		st := &vizui.CultureDishState{ID: p.ID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedCultureDishState{sig: sig, state: st}
		cache.cultureDish[p.ID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = p.ID
	st.ReadOnly = v.ReadOnly || v.Mode != ModeDesign
	st.OnChange = func() {
		built := coreasterdoc.BuildPlateFromCultureDish(p.ID, st.Model)
		filterCorePlateGroupsToDoc(v.Doc, built)
		raw := corePlateToLocalMap(built)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|r=%d|c=%d|s=%d", st.Model.Title, st.Model.Rows, st.Model.Cols, len(st.Model.Slots))
		v.emitModuleSelfEdit(p.ID, patch)
	}
	if v.StepID != "" {
		vizui.RenderCultureDishContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderCultureDishBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderAnimalCage(p *Plate) {
	if v == nil || p == nil {
		return
	}
	model, ok := coreasterdoc.ParseAnimalCageFromPlate(localPlateToCorePlate(p))
	if !ok {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	cache := getWave6Cache(v)
	sig := fmt.Sprintf("t=%s|m=%d|r=%d|c=%d|a=%d", model.Title, model.MaxPerCage, model.Rows, model.Cols, len(model.Animals))
	cached := cache.animalCage[p.ID]
	if cached == nil {
		st := &vizui.AnimalCageState{ID: p.ID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedAnimalCageState{sig: sig, state: st}
		cache.animalCage[p.ID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = p.ID
	st.ReadOnly = v.ReadOnly || v.Mode != ModeDesign
	st.OnChange = func() {
		built := coreasterdoc.BuildPlateFromAnimalCage(p.ID, st.Model)
		filterCorePlateGroupsToDoc(v.Doc, built)
		raw := corePlateToLocalMap(built)
		patch := stripModuleMetaKeys(raw)
		cached.sig = fmt.Sprintf("t=%s|m=%d|r=%d|c=%d|a=%d", st.Model.Title, st.Model.MaxPerCage, st.Model.Rows, st.Model.Cols, len(st.Model.Animals))
		v.emitModuleSelfEdit(p.ID, patch)
	}
	if v.StepID != "" {
		vizui.RenderAnimalCageContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderAnimalCageBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderRandomization(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseRandomization(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	cache := getWave6Cache(v)
	sig := fmt.Sprintf("t=%s|s=%d|r=%d|%v", model.Title, model.Seed, len(model.Assignments), data["rows"])
	cached := cache.randomization[moduleID]
	if cached == nil {
		st := &vizui.RandomizationState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedRandomizationState{sig: sig, state: st}
		cache.randomization[moduleID] = cached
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
		cached.sig = fmt.Sprintf("t=%s|s=%d|r=%d|%v", st.Model.Title, st.Model.Seed, len(st.Model.Assignments), patch["rows"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderRandomizationContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderRandomizationBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderCentrifuge(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseCentrifugeFromCalculator(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	cache := getWave6Cache(v)
	sig := fmt.Sprintf("t=%s|m=%s|rn=%s|r=%.4f|rpm=%.2f|rcf=%.2f|mrpm=%.2f|mrcf=%.2f|d=%.2f|tc=%.2f",
		model.Title, model.Mode, model.RotorName, model.RadiusMM, model.RPM, model.RCF,
		model.MaxRotorRPM, model.MaxRotorRCF, model.DurationMin, model.TempC)
	cached := cache.centrifuge[moduleID]
	if cached == nil {
		st := &vizui.CentrifugeState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedCentrifugeState{sig: sig, state: st}
		cache.centrifuge[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.SyncFromExternal(model)
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		patch := stripModuleMetaKeys(st.Model.ToBlockMap(moduleID))
		cached.sig = fmt.Sprintf("t=%s|m=%s|rn=%s|r=%.4f|rpm=%.2f|rcf=%.2f|mrpm=%.2f|mrcf=%.2f|d=%.2f|tc=%.2f",
			st.Model.Title, st.Model.Mode, st.Model.RotorName, st.Model.RadiusMM, st.Model.RPM, st.Model.RCF,
			st.Model.MaxRotorRPM, st.Model.MaxRotorRCF, st.Model.DurationMin, st.Model.TempC)
		v.emitModuleSelfEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderCentrifugeContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderCentrifugeBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderMolarity(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseMolarityFromCalculator(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	cache := getWave6Cache(v)
	sig := fmt.Sprintf("t=%s|m=%s|s=%s|mw=%.4f|mm=%.4f|v=%.4f|mg=%.4f|pct=%.4f|mgml=%.4f|pur=%.2f|salt=%.4f|den=%.4f",
		model.Title, model.Mode, model.SoluteName, model.MWGPerMol, model.MolarityMM, model.VolumeML,
		model.MassMG, model.PercentWV, model.ConcMGPerML, model.PurityPct, model.SaltFactor, model.DensityGPerML)
	cached := cache.molarity[moduleID]
	if cached == nil {
		st := &vizui.MolarityState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedMolarityState{sig: sig, state: st}
		cache.molarity[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.SyncFromExternal(model)
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		patch := stripModuleMetaKeys(st.Model.ToBlockMap(moduleID))
		cached.sig = fmt.Sprintf("t=%s|m=%s|s=%s|mw=%.4f|mm=%.4f|v=%.4f|mg=%.4f|pct=%.4f|mgml=%.4f|pur=%.2f|salt=%.4f|den=%.4f",
			st.Model.Title, st.Model.Mode, st.Model.SoluteName, st.Model.MWGPerMol, st.Model.MolarityMM, st.Model.VolumeML,
			st.Model.MassMG, st.Model.PercentWV, st.Model.ConcMGPerML, st.Model.PurityPct, st.Model.SaltFactor, st.Model.DensityGPerML)
		v.emitModuleSelfEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderMolarityContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderMolarityBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderReagentBudget(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseReagentBudget(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	cache := getWave6Cache(v)
	sig := fmt.Sprintf("t=%s|r=%d|%v", model.Title, len(model.Items), data["rows"])
	cached := cache.reagentBudget[moduleID]
	if cached == nil {
		st := &vizui.ReagentBudgetState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedReagentBudgetState{sig: sig, state: st}
		cache.reagentBudget[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.SyncFromExternal(model)
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		patch := stripModuleMetaKeys(st.Model.ToBlockMap(moduleID))
		cached.sig = fmt.Sprintf("t=%s|r=%d|%v", st.Model.Title, len(st.Model.Items), patch["rows"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderReagentBudgetContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderReagentBudgetBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderMultilayerStack(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseMultilayerStack(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	cache := getWave6Cache(v)
	sig := fmt.Sprintf("t=%s|l=%d|%v", model.Title, len(model.Layers), data["rows"])
	cached := cache.multilayerStack[moduleID]
	if cached == nil {
		st := &vizui.MultilayerStackState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedMultilayerStackState{sig: sig, state: st}
		cache.multilayerStack[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		patch := stripModuleMetaKeys(st.Model.ToBlockMap(moduleID))
		cached.sig = fmt.Sprintf("t=%s|l=%d|%v", st.Model.Title, len(st.Model.Layers), patch["rows"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderMultilayerStackContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderMultilayerStackBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderQuantCanvas(tok theme.Tokens, data map[string]any, editableDesign bool) {
	model, ok := coreasterdoc.ParseQuantCanvasFromAttachment(data)
	if !ok {
		return
	}
	moduleID := textValue(data, "id")
	cache := getWave6Cache(v)
	sig := fmt.Sprintf("t=%s|m=%d|%v", model.Title, len(model.Shapes), data["measurements"])
	cached := cache.quantCanvas[moduleID]
	if cached == nil {
		st := &vizui.QuantCanvasState{ID: moduleID, Model: model, Rev: ui.NewSignal(uint64(1))}
		cached = &cachedQuantCanvasState{sig: sig, state: st}
		cache.quantCanvas[moduleID] = cached
	} else if cached.sig != sig {
		cached.state.Model = model
		cached.sig = sig
	}
	st := cached.state
	st.ID = moduleID
	st.ReadOnly = v.ReadOnly || !editableDesign
	st.OnChange = func() {
		patch := stripModuleMetaKeys(st.Model.ToBlockMap(moduleID))
		cached.sig = fmt.Sprintf("t=%s|m=%d|%v", st.Model.Title, len(st.Model.Shapes), patch["measurements"])
		v.emitModuleSelfEdit(moduleID, patch)
	}
	if v.StepID != "" {
		vizui.RenderQuantCanvasContent(tok.Tokens, st, isMobileAsterdocViewport(v))
	} else {
		vizui.RenderQuantCanvasBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
	}
}

func (v *View) renderSchematicFigure(tok theme.Tokens, data map[string]any) {
	st := &vizui.SchematicFigureState{
		ID: textValue(data, "id"),
		Model: coreasterdoc.SchematicFigureModel{
			ID:      textValue(data, "id"),
			Title:   firstNonEmpty(textValue(data, "title"), "机制通路与器皿概念示意图"),
			Caption: textValue(data, "caption"),
			SVG:     textValue(data, "svg"),
		},
	}
	vizui.RenderSchematicFigureBlock(tok.Tokens, st, isMobileAsterdocViewport(v))
}
