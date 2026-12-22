package asterviz

import (
	"errors"
	"fmt"
	"strings"

	"github.com/LLLin000/AsterUI/geo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// FactorAxis defines one experimental factor in a 2x2 factorial design (AV-07).
type FactorAxis struct {
	ID    string
	Label string
}

// FactorialCell represents one cell in a 2x2 factorial matrix.
type FactorialCell struct {
	ID                           string
	Row                          int
	Col                          int
	FactorA                      bool
	FactorB                      bool
	Label                        string
	ExperimentalUnitIndependence string
	IndependentN                 int
	TechRepsPerUnit              int
	Mean                         float64
	SD                           float64
	Unit                         string
	LinkedContainerIDs           []string
}

// GroupMatrixModel is the pure-Go state for AV-07 2x2 factorial GroupMatrix.
type GroupMatrixModel struct {
	MatrixID      string
	Title         string
	Subtitle      string
	FactorA       FactorAxis
	FactorB       FactorAxis
	Cells         []FactorialCell
	HoveredCellID string
	FocusedCellID string
	HoveredFactor string // "", "A", or "B"
}

// DefaultBiofilmGroupMatrix returns a 2x2 factorial Biofilm matrix (Van x Lys)
// using neutral scientific labels ("联合处理组", never assuming synergy) and
// explicit independent experimental unit n = 3.
func DefaultBiofilmGroupMatrix() GroupMatrixModel {
	return GroupMatrixModel{
		MatrixID: "group-matrix-van-lys",
		Title:    "2×2 因子实验分组矩阵",
		Subtitle: "条件指示聚焦 · 独立实验单位 n 显式呈现 · 中性科学标签",
		FactorA:  FactorAxis{ID: "van", Label: "Van (万古霉素)"},
		FactorB:  FactorAxis{ID: "lys", Label: "Lys (溶菌酶)"},
		Cells: []FactorialCell{
			{
				ID:                 "ctrl",
				Row:                0,
				Col:                0,
				FactorA:            false,
				FactorB:            false,
				Label:              "对照组",
				IndependentN:       3,
				TechRepsPerUnit:    4,
				Mean:               1.420,
				SD:                 0.030,
				Unit:               "OD590",
				LinkedContainerIDs: []string{"plate-cv-96", "clsm-dish-ctrl"},
			},
			{
				ID:                 "van",
				Row:                0,
				Col:                1,
				FactorA:            true,
				FactorB:            false,
				Label:              "Van 单药组",
				IndependentN:       3,
				TechRepsPerUnit:    4,
				Mean:               0.960,
				SD:                 0.031,
				Unit:               "OD590",
				LinkedContainerIDs: []string{"plate-cv-96", "clsm-dish-van"},
			},
			{
				ID:                 "lys",
				Row:                1,
				Col:                0,
				FactorA:            false,
				FactorB:            true,
				Label:              "Lys 单药组",
				IndependentN:       3,
				TechRepsPerUnit:    4,
				Mean:               0.880,
				SD:                 0.029,
				Unit:               "OD590",
				LinkedContainerIDs: []string{"plate-cv-96"},
			},
			{
				ID:                 "combo",
				Row:                1,
				Col:                1,
				FactorA:            true,
				FactorB:            true,
				Label:              "联合处理组",
				IndependentN:       3,
				TechRepsPerUnit:    4,
				Mean:               0.340,
				SD:                 0.028,
				Unit:               "OD590",
				LinkedContainerIDs: []string{"plate-cv-96", "clsm-dish-combo"},
			},
		},
	}
}

// IsNeutralLabel checks that a group label does not assume unverified synergy/antagonism.
func IsNeutralLabel(label string) bool {
	lower := strings.ToLower(label)
	banned := []string{"协同", "synerg", "拮抗", "antagon"}
	for _, b := range banned {
		if strings.Contains(lower, b) {
			return false
		}
	}
	return true
}

// ValidateNeutralLabels verifies all cells in the matrix use neutral scientific labels
// and declare explicit independent n >= 1.
func ValidateNeutralLabels(cells []FactorialCell) error {
	for _, c := range cells {
		if !IsNeutralLabel(c.Label) {
			return fmt.Errorf("group %q uses non-neutral label %q (use 联合处理组 instead of assuming synergy)", c.ID, c.Label)
		}
		if strings.EqualFold(strings.TrimSpace(c.ExperimentalUnitIndependence), "unknown") {
			return fmt.Errorf("group %q has unknown experimental unit independence (cannot treat unknown n as 0)", c.ID)
		}
		if c.IndependentN <= 0 {
			return fmt.Errorf("group %q must declare explicit independent n >= 1", c.ID)
		}
	}
	return nil
}

// CellByID returns a pointer to the cell matching id, or nil.
func (m *GroupMatrixModel) CellByID(id string) *FactorialCell {
	for i := range m.Cells {
		if m.Cells[i].ID == id {
			return &m.Cells[i]
		}
	}
	return nil
}

// CellVisualState returns (highlighted, dimmed) for a given cell under the current
// Hover / Focus / Top-row condition indicator state without altering layout.
func (m *GroupMatrixModel) CellVisualState(cellID string) (highlighted bool, dimmed bool) {
	c := m.CellByID(cellID)
	if c == nil {
		return false, false
	}

	if m.FocusedCellID != "" {
		if c.ID == m.FocusedCellID {
			return true, false
		}
		return false, true
	}

	if m.HoveredCellID != "" {
		if c.ID == m.HoveredCellID {
			return true, false
		}
		return false, true
	}

	switch m.HoveredFactor {
	case "A":
		if c.FactorA {
			return true, false
		}
		return false, true
	case "B":
		if c.FactorB {
			return true, false
		}
		return false, true
	}

	return false, false
}

// GroupMatrixProvider projects a GroupMatrixModel into AsterViz SceneSpec (AV-07).
type GroupMatrixProvider struct{}

// SupportedModes returns all 4 projection modes for GroupMatrix.
func (GroupMatrixProvider) SupportedModes() []ProjectionMode {
	return []ProjectionMode{ModeInline, ModeTable, ModeTransfer, ModeOperate}
}

// BuildScene builds a declarative SceneSpec from a GroupMatrixModel.
func (GroupMatrixProvider) BuildScene(ctx ProjectionContext, obj ScientificObject) (SceneSpec, error) {
	var model GroupMatrixModel
	switch p := obj.Payload.(type) {
	case nil:
		model = DefaultBiofilmGroupMatrix()
	case GroupMatrixModel:
		model = p
	case *GroupMatrixModel:
		if p == nil {
			return SceneSpec{}, errors.New("group matrix payload is nil")
		}
		model = *p
	default:
		return SceneSpec{}, fmt.Errorf("unsupported group matrix payload %T", obj.Payload)
	}

	if err := ValidateNeutralLabels(model.Cells); err != nil {
		return SceneSpec{}, err
	}

	title := obj.Title
	if title == "" {
		title = model.Title
	}
	nSummary := "n 待确认"
	if len(model.Cells) > 0 {
		nSummary = formatGroupNLabel(model.Cells[0].ExperimentalUnitIndependence, model.Cells[0].IndependentN, true)
	}
	summaryNote := fmt.Sprintf("2×2 (%s × %s) · %d 组 · %s",
		model.FactorA.Label, model.FactorB.Label, len(model.Cells), nSummary)

	nodes := make([]SceneNode, 0, len(model.Cells))
	for _, cell := range model.Cells {
		role := RoleSecondary
		if cell.FactorA && cell.FactorB {
			role = RolePrimary
		}
		nodes = append(nodes, SceneNode{
			ID:         cell.ID,
			Kind:       NodeReadout,
			Role:       role,
			Label:      cell.Label,
			Sublabel:   fmt.Sprintf("%s · %d 复孔", formatGroupNLabel(cell.ExperimentalUnitIndependence, cell.IndependentN, true), cell.TechRepsPerUnit),
			ValueLabel: fmt.Sprintf("%.3f ± %.3f %s", cell.Mean, cell.SD, cell.Unit),
			Precision:  ctx.Precision,
		})
	}

	return SceneSpec{
		ID:          obj.ID,
		Title:       title,
		Subtitle:    model.Subtitle,
		Precision:   ctx.Precision,
		Grammar:     DefaultEditorialGrammar(ctx.ReduceMotion),
		SummaryNote: summaryNote,
		Nodes:       nodes,
	}, nil
}

// GroupMatrixOpts configures the MyGo 1.0 RenderGroupMatrix widget.
type GroupMatrixOpts struct {
	InitialMode   ProjectionMode
	InitialModel  GroupMatrixModel
	Precision     PrecisionMode
	ReduceMotion  bool
	OnModelChange func(GroupMatrixModel)
}

// RenderGroupMatrix renders the AV-07 2x2 factorial GroupMatrix with top-row condition
// indicators, explicit independent n, neutral labels, and Hover/Focus dimming.
func RenderGroupMatrix(c *ui.Context, tok theme.Tokens, opts GroupMatrixOpts) {
	if opts.InitialMode == "" {
		opts.InitialMode = ModeOperate
	}
	if opts.Precision == "" {
		opts.Precision = PrecisionProportional
	}
	model := opts.InitialModel
	if len(model.Cells) == 0 {
		model = DefaultBiofilmGroupMatrix()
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

	provider := GroupMatrixProvider{}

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
				headerTitle := func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text("AsterViz · 2×2 因子实验分组矩阵（AV-07）").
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
							btn := ui.ButtonBase().Key("av-gm-mode-"+string(item.m)).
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
						Kind:    "group_matrix",
						ID:      model.MatrixID,
						Title:   model.Title,
						Payload: &model,
					})

					switch mode {
					case ModeInline:
						renderInlineProjection(tok, spec, steelMist, steelDeep)
					case ModeTable:
						renderGroupMatrixTable(tok, &model, steelDeep)
					case ModeTransfer, ModeOperate:
						renderGroupMatrixInteractive(tok, mobile, &model, activeBtnStyle, idleBtnStyle, steelMid, steelDeep, bump)
					}
				})
			})
		})
	})
}

func renderGroupMatrixTable(tok theme.Tokens, model *GroupMatrixModel, steelDeep s.Color) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Canvas),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("处理组").Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			ui.Text("因子条件").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			ui.Text("独立 n").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
			ui.Text("Mean ± SD").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
		})
		for _, cell := range model.Cells {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				s.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Text(cell.Label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				condStr := fmt.Sprintf("A:%s B:%s", factorSign(cell.FactorA), factorSign(cell.FactorB))
				ui.Text(condStr).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
				ui.Text(formatGroupNLabel(cell.ExperimentalUnitIndependence, cell.IndependentN, false)).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"))
				ui.Text(fmt.Sprintf("%.3f ± %.3f %s", cell.Mean, cell.SD, cell.Unit)).
					Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(steelDeep), s.FontFeatures("tnum"))
			})
		}
	})
}

func formatGroupNLabel(status string, n int, withSuffix bool) string {
	if strings.EqualFold(strings.TrimSpace(status), "unknown") || n <= 0 {
		if withSuffix {
			return "n 待确认（独立重复未证实）"
		}
		return "n 待确认"
	}
	if withSuffix {
		return fmt.Sprintf("n = %d 独立重复", n)
	}
	return fmt.Sprintf("n=%d", n)
}

func factorSign(on bool) string {
	if on {
		return "+"
	}
	return "−"
}

func renderGroupMatrixInteractive(
	tok theme.Tokens,
	mobile bool,
	model *GroupMatrixModel,
	activeBtnStyle, idleBtnStyle s.Attr,
	steelMid, steelDeep s.Color,
	bump func(),
) {
	// Top-row condition indicators (Factor A / Factor B interactive filter/focus)
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text("条件指示器:").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
		factors := []struct {
			key   string
			label string
		}{
			{"A", model.FactorA.Label + " (+)"},
			{"B", model.FactorB.Label + " (+)"},
		}
		for _, f := range factors {
			f := f
			isActive := model.HoveredFactor == f.key
			st := idleBtnStyle
			txtCol := tok.TextMuted
			if isActive {
				st = activeBtnStyle
				txtCol = steelDeep
			}
			btn := ui.ButtonBase().Key("av-gm-factor-"+f.key).
				Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					st,
				).Label(f.label)
			btn.Children(func() {
				ui.Text(f.label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(txtCol))
			})
			btn.OnHover(func(entering bool) {
				if entering {
					model.HoveredFactor = f.key
				} else if model.HoveredFactor == f.key {
					model.HoveredFactor = ""
				}
				bump()
			})
			btn.OnClick(func() {
				if model.HoveredFactor == f.key {
					model.HoveredFactor = ""
				} else {
					model.HoveredFactor = f.key
				}
				bump()
			})
		}
		if model.FocusedCellID != "" || model.HoveredFactor != "" {
			clearBtn := ui.ButtonBase().Key("av-gm-clear").
				Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					idleBtnStyle,
				).Label("清除聚焦")
			clearBtn.Children(func() {
				ui.Text("清除聚焦").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
			clearBtn.OnClick(func() {
				model.FocusedCellID = ""
				model.HoveredFactor = ""
				bump()
			})
		}
	})

	// 2x2 Matrix Grid (2 rows of 2 columns)
	// On mobile 402px, 2 columns side-by-side with concise labels still fits cleanly (~170px per cell),
	// or stacks if < 360px. At 402px, 2x2 keeps the factorial geometry intact!
	cellAt := func(r, c int) *FactorialCell {
		for i := range model.Cells {
			if model.Cells[i].Row == r && model.Cells[i].Col == c {
				return &model.Cells[i]
			}
		}
		return nil
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		for r := 0; r < 2; r++ {
			ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				for col := 0; col < 2; col++ {
					cell := cellAt(r, col)
					if cell == nil {
						continue
					}
					renderFactorialCell(tok, mobile, model, cell, steelMid, steelDeep, bump)
				}
			})
		}
	})
}

func groupPaletteColor(groupID string, dark bool) s.Color {
	pal := theme.CategoricalPalette(dark)
	if len(pal) == 0 {
		return theme.CategoricalColor(groupID, dark)
	}
	switch groupID {
	case "ctrl":
		return pal[0]
	case "van":
		return pal[1%len(pal)]
	case "lys":
		return pal[2%len(pal)]
	case "combo":
		return pal[3%len(pal)]
	default:
		return theme.CategoricalColor(groupID, dark)
	}
}

func renderFactorialCell(
	tok theme.Tokens,
	mobile bool,
	model *GroupMatrixModel,
	cell *FactorialCell,
	steelMid, steelDeep s.Color,
	bump func(),
) {
	highlighted, dimmed := model.CellVisualState(cell.ID)
	groupColor := groupPaletteColor(cell.ID, tok.Dark)

	bg := tok.Canvas
	border := tok.BorderSubtle
	borderW := float32(1)
	if highlighted {
		bg = steelMid.Alpha(0.10)
		border = steelMid
		borderW = 1.5
	}

	textCol := tok.Text
	mutedCol := tok.TextMuted
	valCol := steelDeep
	if dimmed {
		bg = tok.Canvas.Alpha(0.45)
		border = tok.BorderSubtle.Alpha(0.45)
		textCol = tok.Text.Alpha(0.32)
		mutedCol = tok.TextMuted.Alpha(0.32)
		valCol = steelDeep.Alpha(0.32)
		groupColor = groupColor.Alpha(0.28)
	}

	pad := float32(tok.Spacing12)
	if mobile {
		pad = float32(tok.Spacing8)
	}

	card := ui.ButtonBase().Key("av-gm-cell-"+cell.ID).
		Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Padding(pad),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(bg),
			s.BorderWidth(borderW),
			s.BorderColor(border),
		).Label(cell.Label)

	card.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
			// Top-row condition indicators inside cell
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				renderConditionChip(tok, "Van", cell.FactorA, dimmed, steelMid, steelDeep)
				renderConditionChip(tok, "Lys", cell.FactorB, dimmed, steelMid, steelDeep)
			})

			// Neutral scientific group label + dot
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Box().Style(
					s.Width(float32(tok.Spacing8)),
					s.Height(float32(tok.Spacing8)),
					s.Radius(float32(tok.PillRadius)),
					s.Background(groupColor),
				)
				ui.Text(cell.Label).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Bold),
					s.TextColor(textCol),
				)
			})

			// Explicit independent n vs technical replicate count
			ui.Text(fmt.Sprintf("%s · %d 复孔", formatGroupNLabel(cell.ExperimentalUnitIndependence, cell.IndependentN, true), cell.TechRepsPerUnit)).
				Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(mutedCol), s.FontFeatures("tnum"))

			// Mean ± SD readout
			ui.Text(fmt.Sprintf("%.3f ± %.3f %s", cell.Mean, cell.SD, cell.Unit)).
				Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(valCol), s.FontFeatures("tnum"))
		})
	})

	card.OnHover(func(entering bool) {
		if entering {
			model.HoveredCellID = cell.ID
		} else if model.HoveredCellID == cell.ID {
			model.HoveredCellID = ""
		}
		bump()
	})
	card.OnClick(func() {
		if model.FocusedCellID == cell.ID {
			model.FocusedCellID = ""
		} else {
			model.FocusedCellID = cell.ID
		}
		bump()
	})
}

func renderConditionChip(
	tok theme.Tokens,
	name string,
	present bool,
	dimmed bool,
	steelMid, steelDeep s.Color,
) {
	bg := tok.Elevated
	border := tok.BorderSubtle
	txtCol := tok.TextMuted
	sign := "−"
	if present {
		bg = steelMid.Alpha(0.14)
		border = steelMid.Alpha(0.45)
		txtCol = steelDeep
		sign = "+"
	}
	if dimmed {
		bg = bg.Alpha(0.35)
		border = border.Alpha(0.35)
		txtCol = txtCol.Alpha(0.35)
	}
	ui.Row().Style(
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(border),
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing4)),
	).Children(func() {
		glyph := geo.StatusPlanned
		opts := []geo.StatusOption{geo.WithStatusSize(10), geo.WithStatusColor(txtCol)}
		if present {
			glyph = geo.StatusActive
			opts = append(opts, geo.WithStatusProgress(1.0))
		}
		geo.StatusGlyph(tok.Tokens, glyph, opts...)
		ui.Text(fmt.Sprintf("%s %s", name, sign)).
			Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(txtCol))
	})
}
