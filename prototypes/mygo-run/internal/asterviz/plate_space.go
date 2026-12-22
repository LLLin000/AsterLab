package asterviz

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/LLLin000/AsterUI/geo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// PlateLayer selects the single active visual encoding dimension in PlateSpace (AV-06).
type PlateLayer string

const (
	LayerGroup   PlateLayer = "group"
	LayerSample  PlateLayer = "sample"
	LayerUnit    PlateLayer = "unit"
	LayerReadout PlateLayer = "readout"
	LayerQC      PlateLayer = "qc"
)

// AllPlateLayers returns the 5 single-dimension layers in canonical order.
func AllPlateLayers() []PlateLayer {
	return []PlateLayer{LayerGroup, LayerSample, LayerUnit, LayerReadout, LayerQC}
}

// PlateLayerLabel returns the Chinese display label for a PlateLayer.
func PlateLayerLabel(l PlateLayer) string {
	switch l {
	case LayerGroup:
		return "分组"
	case LayerSample:
		return "样本"
	case LayerUnit:
		return "单位"
	case LayerReadout:
		return "读数"
	case LayerQC:
		return "质控"
	default:
		return string(l)
	}
}

// RelationKind mirrors the 4 SciGraph relation semantics (§4.2).
type RelationKind string

const (
	RelationExactObjectRef  RelationKind = "ExactObjectRef"
	RelationSampleLineage   RelationKind = "SampleLineage"
	RelationSharedCondition RelationKind = "SharedCondition"
	RelationCalcDependency  RelationKind = "CalcDependency"
)

// PlateWell represents a single physical well on a multi-well plate.
type PlateWell struct {
	Coord         string
	Row           int
	Col           int
	GroupID       string
	GroupLabel    string
	BioUnitID     string
	TechRep       int
	Role          string // "sample", "blank", "positive_control", "negative_control", "empty"
	Readout       float64
	Unit          string
	Excluded      bool
	ExcludeReason string
}

// LinkedContainerRef represents an external container (e.g., CLSM dish) linked via SciGraph.
type LinkedContainerRef struct {
	ContainerID string
	Label       string
	GroupID     string
	Relation    RelationKind
	Excluded    bool
}

// PlateGroupSummary aggregates biological-unit-level statistics for a treatment group.
// Technical replicates are averaged within each BioUnitID before computing group Mean ± SD
// across independent biological units n.
type PlateGroupSummary struct {
	GroupID        string
	GroupLabel     string
	BioUnits       int
	TotalTechWells int
	ValidTechWells int
	ExcludedWells  int
	UnitMeans      []float64
	Mean           float64
	SD             float64
	Unit           string
}

// PlateSpaceModel is the pure-Go state for AV-06 PlateSpace.
type PlateSpaceModel struct {
	PlateID          string
	Title            string
	Subtitle         string
	Rows             int
	Cols             int
	ActiveLayer      PlateLayer
	FocusedGroupID   string
	HoveredGroupID   string
	SelectedCoord    string
	Wells            []PlateWell
	LinkedContainers []LinkedContainerRef
}

// DefaultBiofilmPlateSpace returns a 96-well (8x12) Biofilm CV plate with 4 groups,
// n = 3 independent biological units per group, 4 technical replicate wells per unit,
// plus blank controls and a SharedCondition CLSM dish reference.
func DefaultBiofilmPlateSpace() PlateSpaceModel {
	type groupDef struct {
		id       string
		label    string
		startRow int
		startCol int
		baseOD   float64
	}
	groups := []groupDef{
		{id: "ctrl", label: "对照组", startRow: 0, startCol: 0, baseOD: 1.42},
		{id: "van", label: "Van 单药组", startRow: 0, startCol: 4, baseOD: 0.96},
		{id: "lys", label: "Lys 单药组", startRow: 3, startCol: 0, baseOD: 0.88},
		{id: "combo", label: "联合处理组", startRow: 3, startCol: 4, baseOD: 0.34},
	}

	wells := make([]PlateWell, 0, 96)
	occupied := make(map[string]PlateWell, 64)

	for _, g := range groups {
		for bioIdx := 0; bioIdx < 3; bioIdx++ {
			r := g.startRow + bioIdx
			bioID := fmt.Sprintf("Bio-%d", bioIdx+1)
			for tech := 0; tech < 4; tech++ {
				c := g.startCol + tech
				coord := fmt.Sprintf("%c%d", 'A'+r, c+1)
				jitter := float64(bioIdx)*0.03 + float64(tech)*0.015 - 0.04
				od := math.Max(0.05, g.baseOD+jitter)
				excluded := false
				reason := ""
				// Seed one realistic outlier well in Van group (B6) for immediate QC visibility.
				if g.id == "van" && coord == "B6" {
					od = 1.98
					excluded = true
					reason = "气泡干扰 (OD590 异常偏高)"
				}
				occupied[coord] = PlateWell{
					Coord:         coord,
					Row:           r,
					Col:           c,
					GroupID:       g.id,
					GroupLabel:    g.label,
					BioUnitID:     bioID,
					TechRep:       tech + 1,
					Role:          "sample",
					Readout:       math.Round(od*1000) / 1000,
					Unit:          "OD590",
					Excluded:      excluded,
					ExcludeReason: reason,
				}
			}
		}
	}

	// Blank controls in row G (index 6), cols 1..4
	for tech := 0; tech < 4; tech++ {
		r, c := 6, tech
		coord := fmt.Sprintf("%c%d", 'A'+r, c+1)
		occupied[coord] = PlateWell{
			Coord:      coord,
			Row:        r,
			Col:        c,
			GroupID:    "blank",
			GroupLabel: "Blank 空白",
			BioUnitID:  "Blank",
			TechRep:    tech + 1,
			Role:       "blank",
			Readout:    0.042 + float64(tech)*0.002,
			Unit:       "OD590",
		}
	}

	for r := 0; r < 8; r++ {
		for c := 0; c < 12; c++ {
			coord := fmt.Sprintf("%c%d", 'A'+r, c+1)
			if w, ok := occupied[coord]; ok {
				wells = append(wells, w)
			} else {
				wells = append(wells, PlateWell{
					Coord: coord,
					Row:   r,
					Col:   c,
					Role:  "empty",
					Unit:  "OD590",
				})
			}
		}
	}

	return PlateSpaceModel{
		PlateID:       "plate-cv-96",
		Title:         "结晶紫 (CV) 96 孔板",
		Subtitle:      "单维视图切换 · 生物重复 n=3 × 技术复孔 4",
		Rows:          8,
		Cols:          12,
		ActiveLayer:   LayerGroup,
		SelectedCoord: "B6",
		Wells:         wells,
		LinkedContainers: []LinkedContainerRef{
			{
				ContainerID: "clsm-dish-ctrl",
				Label:       "CLSM 玻底皿 #01 (对照组)",
				GroupID:     "ctrl",
				Relation:    RelationSharedCondition,
			},
			{
				ContainerID: "clsm-dish-van",
				Label:       "CLSM 玻底皿 #02 (Van 单药组)",
				GroupID:     "van",
				Relation:    RelationSharedCondition,
			},
			{
				ContainerID: "clsm-dish-combo",
				Label:       "CLSM 玻底皿 #03 (联合处理组)",
				GroupID:     "combo",
				Relation:    RelationSharedCondition,
			},
		},
	}
}

// ExactObjectRef returns the canonical SciGraph ExactObjectRef for a well on this plate.
func (m *PlateSpaceModel) ExactObjectRef(coord string) string {
	return m.PlateID + ":" + coord
}

// WellByCoord returns a pointer to the well matching coord, or nil if not found.
func (m *PlateSpaceModel) WellByCoord(coord string) *PlateWell {
	for i := range m.Wells {
		if m.Wells[i].Coord == coord {
			return &m.Wells[i]
		}
	}
	return nil
}

// ExcludeWell marks ONLY the exact well (ExactObjectRef) as excluded.
// By scientific red-line rule (§4.2), exclusion NEVER silently propagates across
// SharedCondition to other wells in the same group or to linked containers.
func (m *PlateSpaceModel) ExcludeWell(coord, reason string) bool {
	w := m.WellByCoord(coord)
	if w == nil || w.Role == "empty" {
		return false
	}
	if strings.TrimSpace(reason) == "" {
		reason = "手动剔除异常孔"
	}
	w.Excluded = true
	w.ExcludeReason = reason
	return true
}

// RestoreWell clears exclusion ONLY on the specified exact well.
func (m *PlateSpaceModel) RestoreWell(coord string) bool {
	w := m.WellByCoord(coord)
	if w == nil {
		return false
	}
	w.Excluded = false
	w.ExcludeReason = ""
	return true
}

// IsLinkedHighlighted reports whether a linked container should visually highlight
// under Hover/Focus. Only SharedCondition (or ExactObjectRef) propagates highlight,
// never exclusion.
func (m *PlateSpaceModel) IsLinkedHighlighted(ref LinkedContainerRef) bool {
	targetGroup := m.HoveredGroupID
	if targetGroup == "" {
		targetGroup = m.FocusedGroupID
	}
	if targetGroup == "" {
		return false
	}
	return (ref.Relation == RelationSharedCondition || ref.Relation == RelationExactObjectRef) &&
		ref.GroupID == targetGroup
}

// GroupSummaries computes per-group statistics respecting biological unit n vs technical replicates.
func (m *PlateSpaceModel) GroupSummaries() []PlateGroupSummary {
	type groupAcc struct {
		id         string
		label      string
		unit       string
		order      int
		totalTech  int
		validTech  int
		excluded   int
		bioSamples map[string][]float64
		bioOrder   []string
	}
	groups := make(map[string]*groupAcc)
	var keys []string

	for _, w := range m.Wells {
		if w.Role == "empty" || w.GroupID == "" {
			continue
		}
		acc, ok := groups[w.GroupID]
		if !ok {
			acc = &groupAcc{
				id:         w.GroupID,
				label:      w.GroupLabel,
				unit:       w.Unit,
				order:      len(keys),
				bioSamples: make(map[string][]float64),
			}
			groups[w.GroupID] = acc
			keys = append(keys, w.GroupID)
		}
		acc.totalTech++
		if w.Excluded {
			acc.excluded++
			continue
		}
		acc.validTech++
		if _, seen := acc.bioSamples[w.BioUnitID]; !seen {
			acc.bioOrder = append(acc.bioOrder, w.BioUnitID)
		}
		acc.bioSamples[w.BioUnitID] = append(acc.bioSamples[w.BioUnitID], w.Readout)
	}

	sort.Slice(keys, func(i, j int) bool {
		return groups[keys[i]].order < groups[keys[j]].order
	})

	out := make([]PlateGroupSummary, 0, len(keys))
	for _, k := range keys {
		acc := groups[k]
		unitMeans := make([]float64, 0, len(acc.bioOrder))
		for _, bID := range acc.bioOrder {
			vals := acc.bioSamples[bID]
			if len(vals) == 0 {
				continue
			}
			sum := 0.0
			for _, v := range vals {
				sum += v
			}
			unitMeans = append(unitMeans, sum/float64(len(vals)))
		}
		mean, sd := meanAndSD(unitMeans)
		out = append(out, PlateGroupSummary{
			GroupID:        acc.id,
			GroupLabel:     acc.label,
			BioUnits:       len(unitMeans),
			TotalTechWells: acc.totalTech,
			ValidTechWells: acc.validTech,
			ExcludedWells:  acc.excluded,
			UnitMeans:      unitMeans,
			Mean:           mean,
			SD:             sd,
			Unit:           acc.unit,
		})
	}
	return out
}

func meanAndSD(vals []float64) (float64, float64) {
	n := len(vals)
	if n == 0 {
		return 0, 0
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	mean := sum / float64(n)
	if n == 1 {
		return mean, 0
	}
	sq := 0.0
	for _, v := range vals {
		d := v - mean
		sq += d * d
	}
	return mean, math.Sqrt(sq / float64(n-1))
}

func (m *PlateSpaceModel) readoutRange() (minV, maxV float64) {
	first := true
	for _, w := range m.Wells {
		if w.Role == "empty" || w.Excluded {
			continue
		}
		if first {
			minV, maxV = w.Readout, w.Readout
			first = false
			continue
		}
		if w.Readout < minV {
			minV = w.Readout
		}
		if w.Readout > maxV {
			maxV = w.Readout
		}
	}
	if first || maxV <= minV {
		return 0, 1
	}
	return minV, maxV
}

// PlateSpaceProvider projects a PlateSpaceModel into AsterViz SceneSpec (AV-06).
type PlateSpaceProvider struct{}

// SupportedModes returns all 4 projection modes for PlateSpace.
func (PlateSpaceProvider) SupportedModes() []ProjectionMode {
	return []ProjectionMode{ModeInline, ModeTable, ModeTransfer, ModeOperate}
}

// BuildScene builds a declarative SceneSpec from a PlateSpaceModel.
func (PlateSpaceProvider) BuildScene(ctx ProjectionContext, obj ScientificObject) (SceneSpec, error) {
	var model PlateSpaceModel
	switch p := obj.Payload.(type) {
	case nil:
		model = DefaultBiofilmPlateSpace()
	case PlateSpaceModel:
		model = p
	case *PlateSpaceModel:
		if p == nil {
			return SceneSpec{}, errors.New("plate space payload is nil")
		}
		model = *p
	default:
		return SceneSpec{}, fmt.Errorf("unsupported plate space payload %T", obj.Payload)
	}

	if model.ActiveLayer == "" {
		model.ActiveLayer = LayerGroup
	}

	summaries := model.GroupSummaries()
	sampleGroups := 0
	excludedTotal := 0
	bioUnitsMax := 0
	for _, gs := range summaries {
		excludedTotal += gs.ExcludedWells
		if gs.GroupID != "blank" {
			sampleGroups++
			if gs.BioUnits > bioUnitsMax {
				bioUnitsMax = gs.BioUnits
			}
		}
	}

	title := obj.Title
	if title == "" {
		title = model.Title
	}
	summaryNote := fmt.Sprintf("视图:%s · %d 组 · n=%d 独立重复 · 剔除 %d 孔",
		PlateLayerLabel(model.ActiveLayer), sampleGroups, bioUnitsMax, excludedTotal)

	spec := SceneSpec{
		ID:          obj.ID,
		Title:       title,
		Subtitle:    model.Subtitle,
		Precision:   ctx.Precision,
		Grammar:     DefaultEditorialGrammar(ctx.ReduceMotion),
		SummaryNote: summaryNote,
		Nodes: []SceneNode{
			{
				ID:         model.PlateID,
				Kind:       NodeVessel,
				PartID:     "plate_96",
				Role:       RolePrimary,
				Label:      title,
				Sublabel:   fmt.Sprintf("视图: %s", PlateLayerLabel(model.ActiveLayer)),
				ValueLabel: fmt.Sprintf("n=%d 生物重复", bioUnitsMax),
				Palette:    EditorialPalettePBS,
				Precision:  ctx.Precision,
			},
			{
				ID:         "shared_condition_clsm",
				Kind:       NodeReadout,
				Role:       RoleSupporting,
				Label:      "SharedCondition 关联容器",
				Sublabel:   fmt.Sprintf("%d 个 CLSM 玻底皿（仅同步高亮）", len(model.LinkedContainers)),
				ValueLabel: fmt.Sprintf("剔除隔离: %d 孔", excludedTotal),
				Palette:    EditorialPaletteAmber,
				Precision:  ctx.Precision,
			},
		},
	}

	if ctx.Mode == ModeTransfer || ctx.Mode == ModeOperate {
		spec.Transfers = []TransferArc{
			{
				ID:         "bio_to_tech_lineage",
				FromNode:   model.PlateID,
				FromAnchor: AnchorRightWall,
				ToNode:     "shared_condition_clsm",
				ToAnchor:   AnchorMouth,
				Label:      "SharedCondition (仅高亮)",
				Progress:   1.0,
				Color:      EditorialSteelBlue,
			},
		}
	}

	return spec, nil
}

// PlateSpaceOpts configures the MyGo 1.0 RenderPlateSpace widget.
type PlateSpaceOpts struct {
	InitialMode   ProjectionMode
	InitialModel  PlateSpaceModel
	Precision     PrecisionMode
	ReduceMotion  bool
	OnModelChange func(PlateSpaceModel)
}

// RenderPlateSpace renders the AV-06 PlateSpace component with single-dimension layer
// switching, 4 projection modes, biological n vs technical replicate distinction, and
// ExactObjectRef outlier isolation.
func RenderPlateSpace(c *ui.Context, tok theme.Tokens, opts PlateSpaceOpts) {
	if opts.InitialMode == "" {
		opts.InitialMode = ModeOperate
	}
	if opts.Precision == "" {
		opts.Precision = PrecisionProportional
	}
	model := opts.InitialModel
	if len(model.Wells) == 0 {
		model = DefaultBiofilmPlateSpace()
	}
	if model.ActiveLayer == "" {
		model.ActiveLayer = LayerGroup
	}

	modeSig := ui.NewSignal(opts.InitialMode)
	tickSig := ui.NewSignal(0)
	bump := func() {
		tickSig.Set(tickSig.Peek() + 1)
		if opts.OnModelChange != nil {
			opts.OnModelChange(model)
		}
	}

	steelMid := toStyleColor(EditorialSteelBlue)
	steelDeep := toStyleColor(EditorialSteelDeep)
	if tok.Dark {
		steelDeep = toStyleColor(EditorialSteelLight)
	}
	steelMist := toStyleColor(EditorialSteelMist)

	activeBtnStyle := s.Of(
		s.Background(steelMid.Alpha(0.14)),
		s.BorderWidth(1),
		s.BorderColor(steelMid.Alpha(0.45)),
	)
	idleBtnStyle := s.Of(
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	)

	provider := PlateSpaceProvider{}

	host := ui.Column().Style(s.Width(s.Fill))
	isMobile := containerNarrow(c, host)
	host.Children(func() {
		ui.DynamicOn(isMobile, func(mobile bool) {
			pad := float32(tok.Spacing24)
			gap := float32(tok.Spacing16)
			if mobile {
				pad = float32(tok.Spacing12)
				gap = float32(tok.Spacing12)
			}

			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(pad),
				s.Background(tok.Surface),
				s.Radius(float32(tok.PanelRadius)),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Gap(gap),
			).Children(func() {
				// Header: Title + 4-mode Projection Switcher
				headerTitle := func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text("AsterViz · 孔板科学数据空间（AV-06）").
							Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
						ui.Text(model.Subtitle).
							Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					})
				}
				headerModes := func() {
					ui.Row().Style(s.Wrap(true), s.Gap(float32(tok.Spacing4))).Children(func() {
						modes := []struct {
							m   ProjectionMode
							lbl string
						}{
							{ModeInline, "Inline"},
							{ModeTable, "Table"},
							{ModeTransfer, "Transfer"},
							{ModeOperate, "Operate"},
						}
						for _, item := range modes {
							item := item
							btn := ui.ButtonBase().Key("av-plate-mode-"+string(item.m)).
								Style(
									s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
									s.Radius(float32(tok.ControlRadius)),
									s.Dynamic(func() s.Attr {
										if modeSig.Get() == item.m {
											return activeBtnStyle
										}
										return idleBtnStyle
									}),
								).Label(item.lbl)
							btn.Children(func() {
								ui.Text(item.lbl).Style(
									s.FontSize(float32(tok.TextMeta)),
									s.FontWeight(s.Bold),
									s.TextColor(func() s.Color {
										if modeSig.Get() == item.m {
											return steelDeep
										}
										return tok.TextMuted
									}),
								)
							})
							btn.OnClick(func() {
								modeSig.Set(item.m)
							})
						}
					})
				}
				if mobile {
					ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
						headerTitle()
						headerModes()
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						headerTitle()
						headerModes()
					})
				}

				// Single-dimension layer switcher (shown in Transfer & Operate)
				ui.Dynamic(func() {
					mode := modeSig.Get()
					_ = tickSig.Get()

					pCtx := ProjectionContext{
						Mode:         mode,
						Precision:    opts.Precision,
						Dark:         tok.Dark,
						Mobile:       mobile,
						ReduceMotion: opts.ReduceMotion || theme.ReducedMotionEnabled(),
					}
					spec, _ := provider.BuildScene(pCtx, ScientificObject{
						Kind:    "plate",
						ID:      model.PlateID,
						Title:   model.Title,
						Payload: &model,
					})

					switch mode {
					case ModeInline:
						renderInlineProjection(tok, spec, steelMist, steelDeep)
					case ModeTable:
						renderPlateTableProjection(tok, &model, steelDeep)
					case ModeTransfer:
						renderPlateLayerBar(tok, &model, activeBtnStyle, idleBtnStyle, steelDeep, bump)
						renderPlateTransferProjection(tok, mobile, &model, steelMid, steelDeep, bump)
					case ModeOperate:
						renderPlateLayerBar(tok, &model, activeBtnStyle, idleBtnStyle, steelDeep, bump)
						renderPlateOperateProjection(tok, mobile, &model, activeBtnStyle, idleBtnStyle, steelMid, steelDeep, bump)
					}
				})
			})
		})
	})
}

func renderPlateLayerBar(
	tok theme.Tokens,
	model *PlateSpaceModel,
	activeBtnStyle, idleBtnStyle s.Attr,
	steelDeep s.Color,
	bump func(),
) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text("单维视图:").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
		ui.Row().Style(s.Wrap(true), s.Gap(float32(tok.Spacing4))).Children(func() {
			for _, layer := range AllPlateLayers() {
				layer := layer
				lbl := PlateLayerLabel(layer)
				isActive := model.ActiveLayer == layer
				st := idleBtnStyle
				txtColor := tok.TextMuted
				if isActive {
					st = activeBtnStyle
					txtColor = steelDeep
				}
				btn := ui.ButtonBase().Key("av-plate-layer-"+string(layer)).
					Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						st,
					).Label(lbl)
				btn.Children(func() {
					ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(txtColor))
				})
				btn.OnClick(func() {
					model.ActiveLayer = layer
					bump()
				})
			}
		})
	})
}

func renderPlateTableProjection(tok theme.Tokens, model *PlateSpaceModel, steelDeep s.Color) {
	summaries := model.GroupSummaries()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Canvas),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Children(func() {
		// Header row
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("分组").Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			ui.Text("生物重复 n / 技术复孔").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			ui.Text("Mean ± SD").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
		})
		for _, gs := range summaries {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					dotColor := groupPaletteColor(gs.GroupID, tok.Dark)
					if gs.GroupID == "blank" {
						dotColor = tok.BorderStrong
					}
					ui.Box().Style(s.Width(float32(tok.Spacing8)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.PillRadius)), s.Background(dotColor))
					ui.Text(gs.GroupLabel).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				})
				repText := fmt.Sprintf("n=%d · %d/%d 孔", gs.BioUnits, gs.ValidTechWells, gs.TotalTechWells)
				if gs.ExcludedWells > 0 {
					repText += fmt.Sprintf(" (剔除 %d)", gs.ExcludedWells)
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
					if gs.ExcludedWells > 0 {
						geo.StatusGlyph(tok.Tokens, geo.StatusExcluded, geo.WithStatusSize(12), geo.WithStatusLabel("含剔除孔"))
					}
					ui.Text(repText).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
				})
				ui.Text(fmt.Sprintf("%.3f ± %.3f %s", gs.Mean, gs.SD, gs.Unit)).
					Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(steelDeep), s.FontFeatures("tnum"))
			})
		}
	})
}

func renderPlateTransferProjection(
	tok theme.Tokens,
	mobile bool,
	model *PlateSpaceModel,
	steelMid, steelDeep s.Color,
	bump func(),
) {
	renderPlateGridCanvas(tok, mobile, model, steelMid, bump)
	renderPlateLinkedContainers(tok, model, steelMid, steelDeep, bump)
}

func renderPlateOperateProjection(
	tok theme.Tokens,
	mobile bool,
	model *PlateSpaceModel,
	activeBtnStyle, idleBtnStyle s.Attr,
	steelMid, steelDeep s.Color,
	bump func(),
) {
	renderPlateGridCanvas(tok, mobile, model, steelMid, bump)
	renderPlateWellInspector(tok, mobile, model, activeBtnStyle, idleBtnStyle, steelDeep, bump)
	renderPlateLinkedContainers(tok, model, steelMid, steelDeep, bump)
}

func wellLayerColor(tok theme.Tokens, model *PlateSpaceModel, w PlateWell, minV, maxV float64) s.Color {
	if w.Role == "empty" {
		return tok.Elevated
	}
	if w.Excluded && model.ActiveLayer != LayerQC {
		return tok.Elevated
	}
	switch model.ActiveLayer {
	case LayerGroup:
		if w.Role == "blank" {
			return tok.BorderStrong.Alpha(0.55)
		}
		return groupPaletteColor(w.GroupID, tok.Dark)
	case LayerSample:
		if w.Role == "blank" {
			return tok.BorderStrong.Alpha(0.55)
		}
		return theme.CategoricalColor(w.BioUnitID, tok.Dark)
	case LayerUnit:
		if w.Role == "blank" {
			return tok.BorderStrong.Alpha(0.55)
		}
		// Highlight biological unit tier (Bio-1/2/3) distinctly from tech replicate index
		return theme.CategoricalColor(w.GroupID+":"+w.BioUnitID, tok.Dark)
	case LayerReadout:
		tNorm := 0.0
		if maxV > minV {
			tNorm = (w.Readout - minV) / (maxV - minV)
		}
		return theme.GradientRampColor(tNorm, tok.Dark)
	case LayerQC:
		if w.Excluded {
			return tok.Danger
		}
		if w.Role == "blank" {
			return tok.BorderStrong
		}
		return tok.Success.Alpha(0.85)
	default:
		return tok.Accent
	}
}

func renderPlateGridCanvas(
	tok theme.Tokens,
	mobile bool,
	model *PlateSpaceModel,
	steelMid s.Color,
	bump func(),
) {
	minV, maxV := model.readoutRange()

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Canvas),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		// Top legend strip for the single active layer
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(fmt.Sprintf("96 孔板 · 当前编码：%s", PlateLayerLabel(model.ActiveLayer))).
				Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				geo.StatusGlyph(tok.Tokens, geo.StatusExcluded, geo.WithStatusSize(12), geo.WithStatusLabel("已剔除异常孔"))
				ui.Text("异常剔除（仅限本孔）").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
			if model.FocusedGroupID != "" {
				clearBtn := ui.ButtonBase().Key("av-plate-clear-focus").
					Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.Elevated),
						s.BorderWidth(1),
						s.BorderColor(tok.BorderSubtle),
					).Label("清除聚焦")
				clearBtn.Children(func() {
					ui.Text("清除聚焦").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				})
				clearBtn.OnClick(func() {
					model.FocusedGroupID = ""
					bump()
				})
			}
		})

		// Interactive grid canvas
		gridH := float32(tok.Spacing48)*4 + float32(tok.Spacing24)
		if mobile {
			gridH = float32(tok.Spacing48)*3 + float32(tok.Spacing16)
		}
		gridBox := ui.Box().Key("av-plate-grid").Style(
			s.Width(s.Fill),
			s.Height(gridH),
		)

		// Store hit boxes on draw for pointer click selection
		type wellHit struct {
			coord string
			rect  ui.Rect
		}
		var hits []wellHit

		gridBox.Draw(func(p *ui.Painter, r ui.Rect) {
			hits = hits[:0]
			labelColW := float32(20)
			headerH := float32(18)
			availW := r.W - labelColW - 4
			availH := r.H - headerH - 4
			if availW <= 0 || availH <= 0 {
				return
			}
			cellW := availW / float32(model.Cols)
			cellH := availH / float32(model.Rows)
			cellSize := cellW
			if cellH < cellSize {
				cellSize = cellH
			}
			if cellSize < 12 {
				cellSize = 12
			}
			stepX := availW / float32(model.Cols)
			stepY := availH / float32(model.Rows)
			wellDia := cellSize * 0.78
			wellRad := wellDia / 2

			// Column headers 1..12
			for cIdx := 0; cIdx < model.Cols; cIdx++ {
				cx := r.X + labelColW + float32(cIdx)*stepX + stepX/2 - 4
				p.Text(p.ShapeText(fmt.Sprintf("%d", cIdx+1), s.FontSize(float32(tok.TextMeta)), 0), cx, r.Y+2, tok.TextMuted)
			}

			// Row headers A..H
			for rIdx := 0; rIdx < model.Rows; rIdx++ {
				ry := r.Y + headerH + float32(rIdx)*stepY + stepY/2 - 6
				p.Text(p.ShapeText(fmt.Sprintf("%c", 'A'+rIdx), s.FontSize(float32(tok.TextMeta)), 0), r.X+2, ry, tok.TextMuted)
			}

			// Wells
			for _, w := range model.Wells {
				cx := r.X + labelColW + float32(w.Col)*stepX + stepX/2
				cy := r.Y + headerH + float32(w.Row)*stepY + stepY/2
				wr := ui.Rect{
					X: cx - wellRad,
					Y: cy - wellRad,
					W: wellDia,
					H: wellDia,
				}
				hits = append(hits, wellHit{coord: w.Coord, rect: wr})

				col := wellLayerColor(tok, model, w, minV, maxV)
				dimmed := model.FocusedGroupID != "" && w.GroupID != model.FocusedGroupID && w.Role != "empty"
				if dimmed {
					col = col.Alpha(0.22)
				}
				p.Fill(wr, col, wellRad)

				if w.Role == "empty" {
					p.Border(wr, tok.BorderSubtle, 1, wellRad)
				} else if w.Coord == model.SelectedCoord {
					p.Border(wr, steelMid, 2, wellRad)
				} else if w.Excluded {
					p.Border(wr, tok.Danger, 1.5, wellRad)
				}

				// Mark excluded wells with an explicit diagonal slash
				if w.Excluded {
					slash := (&ui.Path{}).MoveTo(wr.X+3, wr.Y+wr.H-3).LineTo(wr.X+wr.W-3, wr.Y+3)
					p.StrokePath(slash, 1.5, tok.Danger)
				}
			}
		})

		gridBox.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress || ev.Button != 0 {
				return
			}
			for _, h := range hits {
				if ev.X >= h.rect.X && ev.X <= h.rect.X+h.rect.W &&
					ev.Y >= h.rect.Y && ev.Y <= h.rect.Y+h.rect.H {
					model.SelectedCoord = h.coord
					if w := model.WellByCoord(h.coord); w != nil && w.GroupID != "" {
						if model.FocusedGroupID == w.GroupID {
							model.FocusedGroupID = ""
						} else {
							model.FocusedGroupID = w.GroupID
						}
					}
					bump()
					return
				}
			}
		})
	})
}

func renderPlateWellInspector(
	tok theme.Tokens,
	mobile bool,
	model *PlateSpaceModel,
	activeBtnStyle, idleBtnStyle s.Attr,
	steelDeep s.Color,
	bump func(),
) {
	w := model.WellByCoord(model.SelectedCoord)
	if w == nil {
		return
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Elevated),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		topRow := func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4))).Children(func() {
				title := fmt.Sprintf("孔位 %s · %s", w.Coord, w.GroupLabel)
				if w.Role == "empty" {
					title = fmt.Sprintf("孔位 %s · 空孔", w.Coord)
				}
				ui.Text(title).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				if w.Role != "empty" {
					detail := fmt.Sprintf("ExactObjectRef: %s · 独立重复: %s · 技术复孔 #%d · 读数: %.3f %s",
						model.ExactObjectRef(w.Coord), w.BioUnitID, w.TechRep, w.Readout, w.Unit)
					ui.Text(detail).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
				}
				if w.Excluded {
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok.Tokens, geo.StatusExcluded, geo.WithStatusSize(13), geo.WithStatusColor(tok.Danger), geo.WithStatusLabel("已剔除"))
						ui.Text(fmt.Sprintf("已剔除（仅限本孔）: %s", w.ExcludeReason)).
							Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Danger))
					})
				}
			})
		}

		actionBtn := func() {
			if w.Role == "empty" {
				return
			}
			lbl := "剔除异常孔"
			st := idleBtnStyle
			txtCol := tok.Danger
			if w.Excluded {
				lbl = "恢复该孔位"
				st = activeBtnStyle
				txtCol = steelDeep
			}
			btn := ui.ButtonBase().Key("av-plate-toggle-exclude").
				Style(
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Radius(float32(tok.ControlRadius)),
					st,
				).Label(lbl)
			btn.Children(func() {
				ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(txtCol))
			})
			btn.OnClick(func() {
				if w.Excluded {
					model.RestoreWell(w.Coord)
				} else {
					model.ExcludeWell(w.Coord, "质控异常（仅作用于当前孔位）")
				}
				bump()
			})
		}

		if mobile {
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				topRow()
				actionBtn()
			})
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
				topRow()
				actionBtn()
			})
		}
	})
}

func renderPlateLinkedContainers(
	tok theme.Tokens,
	model *PlateSpaceModel,
	steelMid, steelDeep s.Color,
	bump func(),
) {
	if len(model.LinkedContainers) == 0 {
		return
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Canvas),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Text("SharedCondition 关联容器（同组仅同步视觉高亮，异常孔剔除绝不跨容器静默传播）").
			Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
			for _, ref := range model.LinkedContainers {
				ref := ref
				hl := model.IsLinkedHighlighted(ref)
				bg := tok.Elevated
				border := tok.BorderSubtle
				txt := tok.TextMuted
				if hl {
					bg = steelMid.Alpha(0.14)
					border = steelMid
					txt = steelDeep
				}
				btn := ui.ButtonBase().Key("av-plate-linked-"+ref.ContainerID).
					Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(border),
					).Label(ref.Label)
				btn.Children(func() {
					status := "未剔除"
					glyph := geo.StatusPlanned
					if ref.Excluded {
						status = "已剔除"
						glyph = geo.StatusExcluded
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						geo.StatusGlyph(tok.Tokens, glyph, geo.WithStatusSize(12), geo.WithStatusLabel(status))
						ui.Text(fmt.Sprintf("%s · %s", ref.Label, status)).
							Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(txt))
					})
				})
				btn.OnClick(func() {
					if model.FocusedGroupID == ref.GroupID {
						model.FocusedGroupID = ""
					} else {
						model.FocusedGroupID = ref.GroupID
					}
					bump()
				})
			}
		})
	})
}
