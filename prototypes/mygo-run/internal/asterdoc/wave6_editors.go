package asterdoc

import (
	"asterlab-mygo-prototype/internal/theme"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/egoist/mygo/ui"
)

func (v *View) renderCryoBox(p *Plate) {
	if v == nil || p == nil {
		return
	}
	model, ok := coreasterdoc.ParseCryoBoxFromPlate(localPlateToCorePlate(p))
	if !ok {
		return
	}
	tok := theme.GetTokens(ui.Current().Theme())
	st := &vizui.CryoBoxState{ID: p.ID, Model: model, ReadOnly: v.ReadOnly || v.Mode != ModeDesign, Rev: ui.NewSignal(uint64(1))}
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
	st := &vizui.CultureDishState{ID: p.ID, Model: model, ReadOnly: v.ReadOnly || v.Mode != ModeDesign, Rev: ui.NewSignal(uint64(1))}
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
	st := &vizui.AnimalCageState{ID: p.ID, Model: model, ReadOnly: v.ReadOnly || v.Mode != ModeDesign, Rev: ui.NewSignal(uint64(1))}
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
	st := &vizui.RandomizationState{ID: textValue(data, "id"), Model: model, ReadOnly: v.ReadOnly || !editableDesign, Rev: ui.NewSignal(uint64(1))}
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
	var st *vizui.CentrifugeState
	st = &vizui.CentrifugeState{
		ID: moduleID, Model: model, ReadOnly: v.ReadOnly || !editableDesign, Rev: ui.NewSignal(uint64(1)),
		OnChange: func() {
			patch := stripModuleMetaKeys(st.Model.ToBlockMap(moduleID))
			v.emitAnyModuleEdit(moduleID, patch)
		},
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
	var st *vizui.MolarityState
	st = &vizui.MolarityState{
		ID: moduleID, Model: model, ReadOnly: v.ReadOnly || !editableDesign, Rev: ui.NewSignal(uint64(1)),
		OnChange: func() {
			patch := stripModuleMetaKeys(st.Model.ToBlockMap(moduleID))
			v.emitAnyModuleEdit(moduleID, patch)
		},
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
	st := &vizui.ReagentBudgetState{ID: textValue(data, "id"), Model: model, ReadOnly: v.ReadOnly || !editableDesign, Rev: ui.NewSignal(uint64(1))}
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
	st := &vizui.MultilayerStackState{ID: textValue(data, "id"), Model: model, ReadOnly: v.ReadOnly || !editableDesign, Rev: ui.NewSignal(uint64(1))}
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
	st := &vizui.QuantCanvasState{ID: textValue(data, "id"), Model: model, ReadOnly: v.ReadOnly || !editableDesign, Rev: ui.NewSignal(uint64(1))}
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
