package manuscript

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

// FocusPhase represents the 3-state global scientific relationship interaction model.
type FocusPhase string

const (
	PhaseIdle    FocusPhase = "idle"
	PhaseHover   FocusPhase = "hover"
	PhaseFocus   FocusPhase = "focus"
	PhaseInspect FocusPhase = "inspect"
)

// EdgeKind classifies the 4-tier SciGraph relationship semantics (§4.2).
// Aliased to asterdoc.SciEdgeKind so manuscript and asterdoc share a single source of truth.
type EdgeKind = asterdoc.SciEdgeKind

const (
	// EdgeExactObjectRef binds to a specific physical container and well (e.g. {@plate:B2}).
	// Outlier exclusion propagation is strictly restricted to ExactObjectRef.
	EdgeExactObjectRef EdgeKind = asterdoc.EdgeExactObjectRef
	// EdgeSampleLineage links physical sample aliquots or repeat_of derivations.
	EdgeSampleLineage EdgeKind = asterdoc.EdgeSampleLineage
	// EdgeSharedCondition links modules sharing an experimental group/condition.
	// Triggers visual Hover/Focus highlighting ONLY; never propagates outlier exclusion.
	EdgeSharedCondition EdgeKind = asterdoc.EdgeSharedCondition
	// EdgeCalcDependency links parameter -> dilution -> step forecast propagation.
	EdgeCalcDependency EdgeKind = asterdoc.EdgeCalcDependency
)

// LensKind identifies the polymorphic ContextLens morphology.
type LensKind string

const (
	LensNone       LensKind = ""
	LensMiniPlate  LensKind = "mini_plate"
	LensSampleDist LensKind = "sample_dist"
	LensTimeline   LensKind = "timeline"
)

// FocusController manages reactive Hover / Focus / Inspect signals,
// controlled Operate drawer state, and reading scroll preservation across the manuscript.
type FocusController struct {
	Hover         *ui.Signal[string]
	Focus         *ui.Signal[string]
	Inspect       *ui.Signal[string]
	OperateModule *ui.Signal[string]
	ScrollOffset  *ui.Signal[float32]
	OnJumpToStep  func(stepID string)
	Edges         []asterdoc.SciEdge
}

// NewFocusController creates a FocusController with initialized reactive signals.
func NewFocusController() *FocusController {
	return &FocusController{
		Hover:         ui.NewSignal(""),
		Focus:         ui.NewSignal(""),
		Inspect:       ui.NewSignal(""),
		OperateModule: ui.NewSignal(""),
		ScrollOffset:  ui.NewSignal[float32](0),
	}
}

// Phase returns the current interaction phase.
func (fc *FocusController) Phase() FocusPhase {
	if fc == nil {
		return PhaseIdle
	}
	if fc.Inspect.Get() != "" || fc.OperateModule.Get() != "" {
		return PhaseInspect
	}
	if fc.Focus.Get() != "" {
		return PhaseFocus
	}
	if fc.Hover.Get() != "" {
		return PhaseHover
	}
	return PhaseIdle
}

// ActiveID returns the currently active focus/hover axis or object ID.
func (fc *FocusController) ActiveID() string {
	if fc == nil {
		return ""
	}
	if f := fc.Focus.Get(); f != "" {
		return f
	}
	return fc.Hover.Get()
}

// ActiveIDPeek returns the active focus/hover ID without subscribing to signal reads.
func (fc *FocusController) ActiveIDPeek() string {
	if fc == nil {
		return ""
	}
	if f := fc.Focus.Peek(); f != "" {
		return f
	}
	return fc.Hover.Peek()
}

// BindSciGraph compiles canonical 4-tier SciGraph edges from doc and graph.
func (fc *FocusController) BindSciGraph(doc *asterdoc.Document, graph *asterdoc.SciGraph) {
	if fc == nil {
		return
	}
	fc.Edges = asterdoc.BuildSciEdges(doc, graph)
}

// RelatedObjects returns all canonical SciGraph edges incident to objectID across all 4 tiers.
func (fc *FocusController) RelatedObjects(objectID string) []asterdoc.SciEdge {
	if fc == nil {
		return nil
	}
	return asterdoc.RelatedObjects(fc.Edges, objectID)
}

// ExclusionScope returns the deterministic set of object IDs that should be excluded when
// objectID is marked as an outlier, strictly enforcing that EdgeSharedCondition never
// propagates exclusion across physical containers.
func (fc *FocusController) ExclusionScope(objectID string) []string {
	if fc == nil {
		return nil
	}
	return asterdoc.ExclusionScope(fc.Edges, objectID)
}

// IsDimmed reports whether an item with id should be visually dimmed while another item is focused/hovered.
// Items connected to the active target via canonical SciGraph edges remain highlighted.
func (fc *FocusController) IsDimmed(id string) bool {
	active := fc.ActiveID()
	if active == "" || active == id {
		return false
	}
	for _, e := range fc.RelatedObjects(active) {
		if e.FromID == id || e.ToID == id {
			return false
		}
	}
	return true
}

// SetHover sets the transient hover target without altering layout geometry.
func (fc *FocusController) SetHover(id string) {
	if fc != nil {
		fc.Hover.Set(id)
	}
}

// ClearHover clears the transient hover target.
func (fc *FocusController) ClearHover() {
	if fc != nil {
		fc.Hover.Set("")
	}
}

// ToggleFocus locks or unlocks a persistent Focus target across steps and scroll positions.
func (fc *FocusController) ToggleFocus(id string) {
	if fc == nil {
		return
	}
	if fc.Focus.Peek() == id {
		fc.Focus.Set("")
	} else {
		fc.Focus.Set(id)
	}
}

// ClearFocus clears the locked Focus target.
func (fc *FocusController) ClearFocus() {
	if fc != nil {
		fc.Focus.Set("")
	}
}

// ToggleInspect toggles inline inspection for an object or axis item.
func (fc *FocusController) ToggleInspect(id string) {
	if fc == nil {
		return
	}
	if fc.Inspect.Peek() == id {
		fc.Inspect.Set("")
	} else {
		fc.Inspect.Set(id)
	}
}

// OpenOperate opens the controlled Operate overlay/drawer for moduleID while preserving ScrollOffset.
func (fc *FocusController) OpenOperate(moduleID string) {
	if fc == nil {
		return
	}
	fc.OperateModule.Set(moduleID)
}

// CloseOperate closes the controlled Operate overlay/drawer without modifying ScrollOffset.
func (fc *FocusController) CloseOperate() {
	if fc == nil {
		return
	}
	fc.OperateModule.Set("")
}

// CanPropagateExclusion enforces the scientific redline (§4.2):
// SharedCondition (same group) MUST NEVER silently propagate outlier exclusion
// to other containers or microscopy figures. Only ExactObjectRef permits it.
func (fc *FocusController) CanPropagateExclusion(edge EdgeKind) bool {
	return edge == EdgeExactObjectRef
}

// ResolveContextLens determines which polymorphic ContextLens morphology to display
// based on the active focus target and document structure. Returns LensNone when unfocused.
func ResolveContextLens(doc *ManuscriptDoc, fc *FocusController) LensKind {
	if doc == nil || fc == nil {
		return LensNone
	}
	active := fc.ActiveID()
	inspect := fc.Inspect.Get()
	if active == "" && inspect == "" {
		return LensNone
	}
	if doc.AlignAxis == AxisTimepoint {
		return LensTimeline
	}
	if doc.AlignAxis == AxisSample {
		return LensSampleDist
	}
	// If document has a plate, prefer mini_plate; otherwise sample distribution or timeline.
	for _, st := range doc.Steps {
		if st.PrimaryObject != nil && st.PrimaryObject.Kind == "plate" {
			return LensMiniPlate
		}
	}
	for _, p := range doc.AlignedPanels {
		if p.Kind == "plate_glyphs" {
			return LensMiniPlate
		}
		if p.Kind == "image_series" {
			return LensSampleDist
		}
	}
	return LensTimeline
}

// RenderContextLens renders the polymorphic floating ContextLens anchored via
// absolute positioning so it NEVER squeezes or reflows main prose.
// When unfocused (LensNone), it renders nothing and occupies zero layout space.
func RenderContextLens(ctx LayoutContext, doc *ManuscriptDoc, fc *FocusController) {
	ui.Dynamic(func() {
		lens := ResolveContextLens(doc, fc)
		if lens == LensNone || ctx.Mobile {
			return
		}
		tok := ctx.Tokens
		active := fc.ActiveID()
		label := doc.AxisLabels[active]
		if label == "" {
			label = active
		}

		panel := ui.Column().Key("ms-context-lens").Style(
			style.Position(style.Absolute),
			style.Right(float32(tok.Spacing16)),
			style.Bottom(float32(tok.Spacing16)),
			style.Width(float32(tok.Spacing48)*4+float32(tok.Spacing16)),
			style.Padding(float32(tok.Spacing12)),
			style.Background(tok.Elevated),
			style.BorderWidth(1),
			style.BorderColor(tok.BorderStrong),
			style.Radius(float32(tok.PanelRadius)),
			style.Gap(float32(tok.Spacing8)),
		)
		panel.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text(lensTitle(lens)).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Bold),
					style.TextColor(tok.TextMuted),
				)
				ui.Spacer()
				clr := ui.ButtonBase().Key("ms-lens-clr").Style(style.Padding(0, float32(tok.Spacing4))).Label("×")
				clr.Children(func() {
					ui.Text("×").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				})
				clr.OnClick(func() {
					fc.ClearFocus()
					fc.ClearHover()
					fc.Inspect.Set("")
				})
			})

			switch lens {
			case LensMiniPlate:
				renderMiniPlateLens(ctx, doc, active, label)
			case LensSampleDist:
				renderSampleDistLens(ctx, doc, active, label)
			case LensTimeline:
				renderTimelineLens(ctx, doc, active, label)
			}

			if len(doc.Steps) > 0 && fc.OnJumpToStep != nil {
				jump := ui.ButtonBase().Key("ms-lens-jump").Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Surface),
					style.BorderWidth(1),
					style.BorderColor(tok.BorderSubtle),
				).Label("定位相关步骤")
				jump.Children(func() {
					ui.Text("定位相关步骤 ↗").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent))
				})
				jump.OnClick(func() {
					fc.OnJumpToStep(doc.Steps[0].ID)
				})
			}
		})
	})
}

func lensTitle(lens LensKind) string {
	switch lens {
	case LensMiniPlate:
		return "CONTEXT LENS · 孔板定位"
	case LensSampleDist:
		return "CONTEXT LENS · 样本分布"
	case LensTimeline:
		return "CONTEXT LENS · 时间轴"
	default:
		return "CONTEXT LENS"
	}
}

func renderMiniPlateLens(ctx LayoutContext, doc *ManuscriptDoc, active string, label string) {
	tok := ctx.Tokens
	col := plateui.GroupColorIndexed(active, doc.AxisIndex, ctx.Dark)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(col))
		ui.Text(label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
	})
	// Compact dot matrix covering all rows used by aligned plate_glyphs (e.g. Row E for Van+Lys).
	var matchedRow = -1
	var c0, c1 int
	rowsCount := 4
	for _, p := range doc.AlignedPanels {
		if p.Kind == "plate_glyphs" {
			if p.PlateRows > rowsCount {
				rowsCount = p.PlateRows
			}
			for _, cell := range p.Cells {
				if cell.PlateRow+1 > rowsCount {
					rowsCount = cell.PlateRow + 1
				}
				if cell.AxisID == active {
					matchedRow = cell.PlateRow
					c0, c1 = cell.PlateCol0, cell.PlateCol1
				}
			}
		}
	}
	if rowsCount > 8 {
		rowsCount = 8
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)/2)).Children(func() {
		for r := 0; r < rowsCount; r++ {
			r := r
			ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)/2)).Children(func() {
				for c := 0; c < 6; c++ {
					cCol := tok.BorderSubtle
					if r == matchedRow && c >= c0 && c <= c1 {
						cCol = col
					}
					ui.Box().Style(
						style.Grow(1),
						style.Height(float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(cCol),
					)
				}
			})
		}
	})
	ui.Text("仅同组实验条件联动高亮（独立物理容器）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
}

func renderSampleDistLens(ctx LayoutContext, doc *ManuscriptDoc, active string, label string) {
	tok := ctx.Tokens
	ui.Text("焦点样本: "+label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
	for _, item := range doc.AxisItems {
		item := item
		col := plateui.GroupColorIndexed(item.ID, doc.AxisIndex, ctx.Dark)
		isMatch := item.ID == active
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			dotCol := col.Alpha(0.28)
			txtCol := tok.TextMuted
			if isMatch {
				dotCol = col
				txtCol = tok.Text
			}
			ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
			ui.Text(item.Label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(txtCol))
		})
	}
}

func renderTimelineLens(ctx LayoutContext, doc *ManuscriptDoc, active string, label string) {
	tok := ctx.Tokens
	ui.Text(fmt.Sprintf("焦点节点: %s", strings.TrimSpace(label))).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
	for i, st := range doc.Steps {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			dotCol := tok.BorderStrong
			if i == 0 {
				dotCol = tok.Accent
			}
			ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
			ui.Text(st.Number+" "+st.Title).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
		})
	}
}
