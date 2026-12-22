package manuscript

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterUI/geo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/asterviz"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

// ProjectionMode selects one of the four semantic zoom levels for any scientific object.
type ProjectionMode string

const (
	ModeMicro   ProjectionMode = "Micro"
	ModeCompact ProjectionMode = "Compact"
	ModeBody    ProjectionMode = "Body"
	ModeOperate ProjectionMode = "Operate"
)

// ProjectionCapability declares which semantic zoom modes a module kind supports.
type ProjectionCapability struct {
	Kind            string
	Label           string
	SupportsMicro   bool
	SupportsCompact bool
	SupportsBody    bool
	SupportsOperate bool
}

// ProjectionContext carries rendering context for a projected scientific object.
type ProjectionContext struct {
	Layout        LayoutContext
	Doc           *ManuscriptDoc
	Focus         *FocusController
	PlateState    *plateui.InteractionState
	OnAssignWells func(plateID string, wells []string, groupID string) error
	OnSetDensity  func(moduleID string, density asterviz.DensityLevel)
	IsRunLocked   bool
	WriteError    *ui.Signal[string]
}

// ProjectionRenderer renders a ModuleRef at a specific ProjectionMode.
type ProjectionRenderer func(ctx ProjectionContext, mod ModuleRef)

// ProjectionEntry binds capability metadata to the four semantic zoom renderers.
type ProjectionEntry struct {
	Capability    ProjectionCapability
	RenderMicro   ProjectionRenderer
	RenderCompact ProjectionRenderer
	RenderBody    ProjectionRenderer
	RenderOperate ProjectionRenderer
}

// ProjectionRegistry maps scientific module kinds to their Micro/Body/Operate projections.
type ProjectionRegistry struct {
	entries map[string]ProjectionEntry
}

// NewDefaultRegistry builds the standard registry covering all 7 core scientific object kinds:
// plate, calculator, group_table, data_table, timer, figure, sample.
func NewDefaultRegistry() *ProjectionRegistry {
	reg := &ProjectionRegistry{entries: map[string]ProjectionEntry{}}
	reg.Register(ProjectionEntry{
		Capability:    ProjectionCapability{Kind: "plate", Label: "孔板", SupportsMicro: true, SupportsCompact: true, SupportsBody: true, SupportsOperate: true},
		RenderMicro:   renderPlateMicro,
		RenderCompact: renderPlateCompact,
		RenderBody:    renderPlateBody,
		RenderOperate: renderPlateOperate,
	})
	reg.Register(ProjectionEntry{
		Capability:    ProjectionCapability{Kind: "calculator", Label: "配液计算", SupportsMicro: true, SupportsCompact: true, SupportsBody: true, SupportsOperate: true},
		RenderMicro:   renderCalculatorMicro,
		RenderBody:    renderCalculatorBody,
		RenderOperate: renderCalculatorOperate,
	})
	reg.Register(ProjectionEntry{
		Capability:    ProjectionCapability{Kind: "group_table", Label: "实验分组", SupportsMicro: true, SupportsCompact: true, SupportsBody: true, SupportsOperate: true},
		RenderMicro:   renderGroupTableMicro,
		RenderCompact: renderGroupTableBody,
		RenderBody:    renderGroupTableBody,
		RenderOperate: renderGroupTableOperate,
	})
	reg.Register(ProjectionEntry{
		Capability:    ProjectionCapability{Kind: "data_table", Label: "读数数据表", SupportsMicro: true, SupportsCompact: true, SupportsBody: true, SupportsOperate: true},
		RenderMicro:   renderDataTableMicro,
		RenderCompact: renderDataTableCompact,
		RenderBody:    renderDataTableBody,
		RenderOperate: renderDataTableOperate,
	})
	reg.Register(ProjectionEntry{
		Capability:    ProjectionCapability{Kind: "timer", Label: "计时", SupportsMicro: true, SupportsCompact: true, SupportsBody: true, SupportsOperate: true},
		RenderMicro:   renderTimerMicro,
		RenderCompact: renderTimerBody,
		RenderBody:    renderTimerBody,
		RenderOperate: renderTimerOperate,
	})
	reg.Register(ProjectionEntry{
		Capability:    ProjectionCapability{Kind: "figure", Label: "显微/图像", SupportsMicro: true, SupportsCompact: true, SupportsBody: true, SupportsOperate: true},
		RenderMicro:   renderFigureMicro,
		RenderCompact: renderFigureCompact,
		RenderBody:    renderFigureBody,
		RenderOperate: renderFigureOperate,
	})
	reg.Register(ProjectionEntry{
		Capability:    ProjectionCapability{Kind: "sample", Label: "样品", SupportsMicro: true, SupportsCompact: true, SupportsBody: true, SupportsOperate: true},
		RenderMicro:   renderSampleMicro,
		RenderCompact: renderSampleCompact,
		RenderBody:    renderSampleBody,
		RenderOperate: renderSampleOperate,
	})
	return reg
}

// Register adds or updates a ProjectionEntry in the registry.
func (r *ProjectionRegistry) Register(entry ProjectionEntry) {
	if r == nil || entry.Capability.Kind == "" {
		return
	}
	r.entries[entry.Capability.Kind] = entry
}

// Get returns the ProjectionEntry for a module kind.
func (r *ProjectionRegistry) Get(kind string) (ProjectionEntry, bool) {
	if r == nil {
		return ProjectionEntry{}, false
	}
	e, ok := r.entries[kind]
	return e, ok
}

// Kinds returns all registered module kinds in sorted order.
func (r *ProjectionRegistry) Kinds() []string {
	if r == nil {
		return nil
	}
	out := make([]string, 0, len(r.entries))
	for k := range r.entries {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Render dispatches rendering of mod at the requested ProjectionMode.
func (r *ProjectionRegistry) Render(ctx ProjectionContext, mod ModuleRef, mode ProjectionMode) {
	entry, ok := r.Get(mod.Kind)
	if !ok {
		renderFallbackModule(ctx, mod)
		return
	}
	switch mode {
	case ModeMicro:
		if entry.RenderMicro != nil {
			entry.RenderMicro(ctx, mod)
			return
		}
	case ModeCompact:
		if entry.RenderCompact != nil {
			entry.RenderCompact(ctx, mod)
			return
		}
		if entry.RenderBody != nil {
			entry.RenderBody(ctx, mod)
			return
		}
	case ModeOperate:
		if entry.RenderOperate != nil {
			entry.RenderOperate(ctx, mod)
			return
		}
	default:
		if entry.RenderBody != nil {
			entry.RenderBody(ctx, mod)
			return
		}
	}
	renderFallbackModule(ctx, mod)
}

func renderFallbackModule(ctx ProjectionContext, mod ModuleRef) {
	switch mod.Kind {
	case "checklist":
		renderChecklistModule(ctx, mod)
		return
	case "param_table":
		renderParamTableModule(ctx, mod)
		return
	}
	tok := ctx.Layout.Tokens
	label := localizedModuleKindLabel(mod.Kind)
	title := strings.TrimSpace(mod.Title)
	if title == "" {
		title = label
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Radius(float32(tok.ControlRadius)),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
			ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		})
	})
}

func localizedModuleKindLabel(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "checklist":
		return "核查清单"
	case "param_table":
		return "实验参数"
	case "attachment":
		return "实验附件"
	case "subflow":
		return "子流程"
	case "step":
		return "实验步骤"
	case "group":
		return "分组"
	case "protocol_block":
		return "方法模块"
	default:
		return "科学组件"
	}
}

func renderChecklistModule(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	rawItems, _ := mod.Data["items"].([]any)
	if len(rawItems) == 0 {
		rawItems, _ = mod.Data["rows"].([]any)
	}
	doneCount := 0
	type chkEntry struct {
		label string
		done  bool
	}
	var items []chkEntry
	for _, r := range rawItems {
		switch rm := r.(type) {
		case map[string]any:
			lbl, _ := rm["label"].(string)
			if lbl == "" {
				lbl, _ = rm["title"].(string)
			}
			if lbl == "" {
				lbl, _ = rm["text"].(string)
			}
			done, _ := rm["done"].(bool)
			if !done {
				done, _ = rm["checked"].(bool)
			}
			if done {
				doneCount++
			}
			if strings.TrimSpace(lbl) != "" {
				items = append(items, chkEntry{label: strings.TrimSpace(lbl), done: done})
			}
		case string:
			if strings.TrimSpace(rm) != "" {
				items = append(items, chkEntry{label: strings.TrimSpace(rm)})
			}
		}
	}
	title := strings.TrimSpace(mod.Title)
	if title == "" {
		title = "核查清单"
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Radius(float32(tok.ControlRadius)),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
			if len(items) > 0 {
				ui.Text(fmt.Sprintf("%d/%d 完成", doneCount, len(items))).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			}
		})
		for _, it := range items {
			stGlyph := geo.StatusPlanned
			if it.done {
				stGlyph = geo.StatusDone
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				geo.StatusGlyph(tok.Tokens, stGlyph, geo.WithStatusSize(12), geo.WithStatusLabel(it.label))
				ui.Text(it.label).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
			})
		}
	})
}

func renderParamTableModule(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	rawRows, _ := mod.Data["rows"].([]any)
	if len(rawRows) == 0 {
		rawRows, _ = mod.Data["params"].([]any)
	}
	type paramEntry struct {
		label string
		value string
		unit  string
	}
	var rows []paramEntry
	for _, r := range rawRows {
		rm, ok := r.(map[string]any)
		if !ok {
			continue
		}
		lbl, _ := rm["label"].(string)
		if lbl == "" {
			lbl, _ = rm["name"].(string)
		}
		if lbl == "" {
			lbl, _ = rm["key"].(string)
		}
		var valStr string
		if rawVal, exists := rm["value"]; exists && rawVal != nil {
			valStr = fmt.Sprintf("%v", rawVal)
		}
		unit, _ := rm["unit"].(string)
		if strings.TrimSpace(lbl) != "" || strings.TrimSpace(valStr) != "" {
			rows = append(rows, paramEntry{label: strings.TrimSpace(lbl), value: strings.TrimSpace(valStr), unit: strings.TrimSpace(unit)})
		}
	}
	title := strings.TrimSpace(mod.Title)
	if title == "" {
		title = "实验参数"
	}
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Radius(float32(tok.ControlRadius)),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
			if len(rows) > 0 {
				ui.Text(fmt.Sprintf("%d 项参数", len(rows))).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			}
		})
		for _, pr := range rows {
			valText := pr.value
			if valText == "" {
				valText = "—"
			} else if pr.unit != "" {
				valText = valText + " " + pr.unit
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(pr.label).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				ui.Text(valText).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
			})
		}
	})
}

func renderOperateTrigger(ctx ProjectionContext, mod ModuleRef, label string) {
	if ctx.Focus == nil || mod.ID == "" {
		return
	}
	tok := ctx.Layout.Tokens
	btn := ui.ButtonBase().Key("ms-op:" + mod.ID).Style(style.Padding(0, float32(tok.Spacing4))).Label(label)
	btn.Children(func() {
		ui.Text(label + " ↗").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent))
	})
	btn.OnClick(func() {
		ctx.Focus.OpenOperate(mod.ID)
	})
}

func renderExpandToBodyTrigger(ctx ProjectionContext, mod ModuleRef) {
	if ctx.OnSetDensity == nil || mod.ID == "" {
		return
	}
	tok := ctx.Layout.Tokens
	btn := ui.ButtonBase().Key("ms-dens-expand:"+mod.ID).Style(
		style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
	).Label("展开")
	btn.Children(func() {
		ui.Text("展开").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
	})
	btn.OnClick(func() {
		ctx.OnSetDensity(mod.ID, asterviz.DensityBody)
	})
}

// --- 1. Plate Projections ---

func buildPlateWells(ctx ProjectionContext, mod ModuleRef) (int, int, string, map[string]plateui.WellState) {
	rows, cols := 8, 12
	topology := "plate_96"
	wells := map[string]plateui.WellState{}
	if mod.Module != nil && mod.Module.Plate != nil {
		p := mod.Module.Plate
		if p.Rows > 0 {
			rows = p.Rows
		}
		if p.Columns > 0 {
			cols = p.Columns
		}
		if p.Topology != "" {
			topology = p.Topology
		}
		for gid, wids := range p.Groups {
			for _, wid := range wids {
				w := strings.ToUpper(strings.TrimSpace(wid))
				st := wells[w]
				st.Group = gid
				if p.Samples != nil {
					st.SampleID = p.Samples[w]
				}
				if p.Roles != nil {
					st.Role = p.Roles[w]
				}
				wells[w] = st
				if topology != "plate" {
					if idx, err := strconv.Atoi(w); err == nil && idx >= 1 {
						wells[fmt.Sprintf("A%d", idx)] = st
					}
				}
			}
		}
	}
	return rows, cols, topology, wells
}

func renderPlateMicro(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	rows, cols, _, wells := buildPlateWells(ctx, mod)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Column().Style(style.Gap(float32(tok.Spacing4) / 2)).Children(func() {
			rLimit := rows
			if rLimit > 4 {
				rLimit = 4
			}
			cLimit := cols
			if cLimit > 6 {
				cLimit = 6
			}
			for r := 0; r < rLimit; r++ {
				ui.Row().Style(style.Gap(float32(tok.Spacing4) / 2)).Children(func() {
					for c := 0; c < cLimit; c++ {
						wid := fmt.Sprintf("%c%d", 'A'+r, c+1)
						col := tok.BorderSubtle
						if w, ok := wells[wid]; ok && w.Group != "" {
							col = plateui.GroupColorIndexed(w.Group, ctx.Doc.AxisIndex, ctx.Layout.Dark)
						}
						ui.Box().Style(style.Width(float32(tok.Spacing4)), style.Height(float32(tok.Spacing4)), style.Radius(float32(tok.PillRadius)), style.Background(col))
					}
				})
			}
		})
		ui.Text(mod.Title).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Grow(1), style.MinWidth(0))
		renderExpandToBodyTrigger(ctx, mod)
	})
}

func renderPlateCompact(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	rows, cols, _, wells := buildPlateWells(ctx, mod)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Background(tok.Elevated),
		style.Radius(float32(tok.ControlRadius)),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
	).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text(mod.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Text(fmt.Sprintf("%d×%d 孔板 · %d 孔已分配", rows, cols, len(wells))).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.FontFeatures("tnum"),
			)
		})
		renderExpandToBodyTrigger(ctx, mod)
		renderOperateTrigger(ctx, mod, "编辑孔板")
	})
}

func renderPlateBody(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	rows, cols, topology, wells := buildPlateWells(ctx, mod)
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(mod.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			ui.Spacer()
			renderOperateTrigger(ctx, mod, "编辑孔板")
		})
		props := plateui.Props{
			Wells:       wells,
			Rows:        rows,
			Cols:        cols,
			Topology:    topology,
			Interactive: !ctx.Layout.Mobile,
			ColorBy:     "group",
			GroupIndex:  ctx.Doc.AxisIndex,
			GroupLabels: ctx.Doc.AxisLabels,
			HideFooter:  true,
			HideLegend:  true,
			State:       ctx.PlateState,
		}
		if ctx.Layout.Mobile {
			props.Zoom = 0.60
		}
		plateui.View(props)
	})
}

func renderPlateOperate(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	rows, cols, topology, wells := buildPlateWells(ctx, mod)
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Text(mod.Title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		if ctx.IsRunLocked {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Elevated),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
			).Children(func() {
				geo.StatusGlyph(tok.Tokens, geo.StatusLocked, geo.WithStatusSize(14), geo.WithStatusLabel("已锁定"))
				ui.Text("已锁定执行快照（plan_snapshot），孔板分组为只读视图").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
		}
		var onAssign func(groupID string, wellIDs []string)
		if !ctx.IsRunLocked && ctx.OnAssignWells != nil {
			onAssign = func(groupID string, wellIDs []string) {
				if err := ctx.OnAssignWells(mod.ID, wellIDs, groupID); err != nil {
					if ctx.WriteError != nil {
						ctx.WriteError.Set(err.Error())
					}
				} else if ctx.WriteError != nil {
					ctx.WriteError.Set("")
				}
			}
		}
		plateui.View(plateui.Props{
			Wells:         wells,
			Rows:          rows,
			Cols:          cols,
			Topology:      topology,
			Interactive:   !ctx.IsRunLocked,
			ColorBy:       "group",
			GroupIndex:    ctx.Doc.AxisIndex,
			GroupLabels:   ctx.Doc.AxisLabels,
			State:         ctx.PlateState,
			OnAssignGroup: onAssign,
		})
	})
}

// --- 2. Calculator Projections ---

func renderCalculatorMicro(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	val := extractCalcSummaryText(mod)
	ui.Text(val).Style(
		style.FontSize(float32(tok.TextBody)),
		style.FontWeight(style.Bold),
		style.TextColor(tok.Accent),
		style.FontFeatures("tnum"),
	)
}

func renderCalculatorBody(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(mod.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			ui.Spacer()
			renderOperateTrigger(ctx, mod, "调参")
		})
		// Three-line publication-grade formulation table
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderStrong))
		rows, _ := mod.Data["rows"].([]any)
		for _, r := range rows {
			rm, ok := r.(map[string]any)
			if !ok {
				continue
			}
			lbl, _ := rm["label"].(string)
			expr, _ := rm["formula"].(string)
			if expr == "" {
				expr = fmt.Sprintf("%v", rm["value"])
			}
			unit, _ := rm["unit"].(string)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(float32(tok.Spacing4), 0)).Children(func() {
				ui.Text(lbl).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				ui.Text(strings.TrimSpace(expr+" "+unit)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
			})
		}
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderStrong))
	})
}

func renderCalculatorOperate(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Text(mod.Title+" · 计算器工作台").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		renderCalculatorBody(ctx, mod)
		ui.Text("量纲与上游 @plate.sample_wells 依赖已绑定（只读投影）。").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
	})
}

func extractCalcSummaryText(mod ModuleRef) string {
	if mod.Data == nil {
		return mod.Title
	}
	if rows, ok := mod.Data["rows"].([]any); ok && len(rows) > 0 {
		if rm, ok := rows[0].(map[string]any); ok {
			val := fmt.Sprintf("%v", rm["value"])
			unit, _ := rm["unit"].(string)
			return strings.TrimSpace(val + " " + unit)
		}
	}
	return mod.Title
}

// --- 3. Group Table Projections ---

func renderGroupTableMicro(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Row().Style(style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
		for _, item := range ctx.Doc.AxisItems {
			col := plateui.GroupColorIndexed(item.ID, ctx.Doc.AxisIndex, ctx.Layout.Dark)
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(col))
				ui.Text(item.Label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
			})
		}
	})
}

func renderGroupTableBody(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(mod.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			ui.Spacer()
			renderOperateTrigger(ctx, mod, "编辑分组")
		})
		renderGroupTableMicro(ctx, mod)
	})
}

func renderGroupTableOperate(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Text(mod.Title+" · 条件与独立实验单位 n").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		for _, item := range ctx.Doc.AxisItems {
			col := plateui.GroupColorIndexed(item.ID, ctx.Doc.AxisIndex, ctx.Layout.Dark)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing4), 0)).Children(func() {
				ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(col))
				ui.Text(item.Label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				if ctx.Doc != nil && ctx.Doc.UnitStatus == "unknown" {
					ui.Text("n 待确认").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
				} else if item.Repeats > 0 {
					ui.Text(fmt.Sprintf("n = %d", item.Repeats)).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
				}
			})
		}
	})
}

// --- 4. Data Table Projections ---

func renderDataTableMicro(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	rows, _ := mod.Data["rows"].([]any)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text(fmt.Sprintf("%s (%d 行)", mod.Title, len(rows))).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.TextColor(tok.TextMuted),
			style.FontFeatures("tnum"),
			style.Grow(1),
			style.MinWidth(0),
		)
		renderExpandToBodyTrigger(ctx, mod)
	})
}

func renderDataTableCompact(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	rows, _ := mod.Data["rows"].([]any)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Background(tok.Elevated),
		style.Radius(float32(tok.ControlRadius)),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
	).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text(mod.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Text(fmt.Sprintf("%d 条读数记录", len(rows))).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.FontFeatures("tnum"),
			)
		})
		renderExpandToBodyTrigger(ctx, mod)
		renderOperateTrigger(ctx, mod, "核对读数")
	})
}

func renderDataTableBody(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(mod.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			ui.Spacer()
			renderOperateTrigger(ctx, mod, "核对读数")
		})
		// Publication-grade three-line table
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderStrong))
		rows, _ := mod.Data["rows"].([]any)
		for _, r := range rows {
			rm, ok := r.(map[string]any)
			if !ok {
				continue
			}
			axisID := matchAxisID(rm, ctx.Doc)
			lbl := ctx.Doc.AxisLabels[axisID]
			if lbl == "" {
				lbl, _ = rm["label"].(string)
			}
			_, valText := extractNumericCell(rm)
			unit, _ := rm["unit"].(string)
			isDim := ctx.Focus != nil && axisID != "" && ctx.Focus.IsDimmed(axisID)
			txtCol := tok.Text
			if isDim {
				txtCol = tok.TextMuted.Alpha(0.45)
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(float32(tok.Spacing4), 0)).Children(func() {
				ui.Text(lbl).Style(style.FontSize(float32(tok.TextData)), style.TextColor(txtCol), style.Grow(1), style.MinWidth(0))
				ui.Text(strings.TrimSpace(valText+" "+unit)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(txtCol), style.FontFeatures("tnum"))
			})
		}
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderStrong))
	})
}

func renderDataTableOperate(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Text(mod.Title+" · 数据核对与清洗").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		renderDataTableBody(ctx, mod)
	})
}

// --- 5. Timer Projections ---

func renderTimerMicro(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	dur := timerDurationLabel(mod)
	ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		geo.StatusGlyph(tok.Tokens, geo.StatusActive, geo.WithStatusSize(12), geo.WithStatusLabel("计时"))
		ui.Text(dur).Style(
			style.FontSize(float32(tok.TextBody)),
			style.FontWeight(style.Bold),
			style.TextColor(tok.Text),
			style.FontFeatures("tnum"),
		)
	})
}

func renderTimerBody(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	dur := timerDurationLabel(mod)
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		geo.StatusGlyph(tok.Tokens, geo.StatusActive, geo.WithStatusSize(13), geo.WithStatusLabel("计时"))
		ui.Text(mod.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
		ui.Text(dur).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
		renderOperateTrigger(ctx, mod, "计时调度")
	})
}

func renderTimerOperate(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Text(mod.Title+" · 调度与偏差修正").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		ui.Text("计划时长: "+timerDurationLabel(mod)).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.FontFeatures("tnum"))
	})
}

func timerDurationLabel(mod ModuleRef) string {
	if mod.Data == nil {
		return "0 min"
	}
	if d, ok := mod.Data["duration"].(string); ok && d != "" {
		return d
	}
	if m, ok := mod.Data["duration_min"]; ok {
		return strconv.Itoa(intValue(m)) + " min"
	}
	return "待定"
}

// --- 6. Figure Projections ---

func renderFigureMicro(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text("FIG · "+mod.Title).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
		renderExpandToBodyTrigger(ctx, mod)
	})
}

func renderFigureCompact(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Background(tok.Elevated),
		style.Radius(float32(tok.ControlRadius)),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
	).Children(func() {
		ui.Text("FIG · "+mod.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
		renderExpandToBodyTrigger(ctx, mod)
		renderOperateTrigger(ctx, mod, "检视图像")
	})
}

func renderFigureBody(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(mod.Title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			ui.Spacer()
			renderOperateTrigger(ctx, mod, "检视图像")
		})
		ui.Box().Style(
			style.Width(style.Fill),
			style.Height(float32(tok.Spacing48)*2),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Elevated),
			style.BorderWidth(1),
			style.BorderColor(tok.BorderSubtle),
		)
	})
}

func renderFigureOperate(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Text(mod.Title+" · 图像与孔位关联").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		renderFigureBody(ctx, mod)
	})
}

// --- 7. Sample Projections ---

func sampleDisplayTitle(mod ModuleRef) string {
	if mod.Data != nil {
		if sid, ok := mod.Data["sample_id"].(string); ok && strings.TrimSpace(sid) != "" {
			return strings.TrimSpace(sid)
		}
		if nm, ok := mod.Data["name"].(string); ok && strings.TrimSpace(nm) != "" {
			return strings.TrimSpace(nm)
		}
	}
	return mod.Title
}

func sampleGroupDisplayLabel(ctx ProjectionContext, rawGroup string) string {
	rawGroup = strings.TrimSpace(rawGroup)
	if rawGroup == "" {
		return ""
	}
	if ctx.Doc != nil && ctx.Doc.AxisLabels != nil {
		if lbl, ok := ctx.Doc.AxisLabels[rawGroup]; ok && strings.TrimSpace(lbl) != "" {
			return lbl
		}
	}
	for _, step := range ctx.Doc.Steps {
		if step.PrimaryObject != nil && step.PrimaryObject.ID == rawGroup && step.PrimaryObject.Title != "" {
			return step.PrimaryObject.Title
		}
		for _, p := range step.ParallelObjects {
			if p.ID == rawGroup && p.Title != "" {
				return p.Title
			}
		}
	}
	return rawGroup
}

func renderSampleMicro(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Text(sampleDisplayTitle(mod)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.Grow(1), style.MinWidth(0))
		renderExpandToBodyTrigger(ctx, mod)
	})
}

func renderSampleCompact(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	rows, _ := mod.Data["rows"].([]any)
	subCount := len(rows)
	if subCount == 0 {
		subCount = 1
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Background(tok.Elevated),
		style.Radius(float32(tok.ControlRadius)),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
	).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text(sampleDisplayTitle(mod)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			ui.Text(fmt.Sprintf("%d 个样本", subCount)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
		})
		renderExpandToBodyTrigger(ctx, mod)
		renderOperateTrigger(ctx, mod, "血缘详情")
	})
}

func renderSampleBody(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(sampleDisplayTitle(mod)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			ui.Spacer()
			renderOperateTrigger(ctx, mod, "血缘详情")
		})
		rows, _ := mod.Data["rows"].([]any)
		if len(rows) == 0 && mod.Data != nil {
			gref, _ := mod.Data["group_ref"].(string)
			gLabel := sampleGroupDisplayLabel(ctx, gref)
			amtText := ""
			if amt, ok := mod.Data["amount"].(map[string]any); ok {
				if v, ok2 := amt["value"]; ok2 {
					u, _ := amt["unit"].(string)
					amtText = strings.TrimSpace(fmt.Sprintf("%v %s", v, asterdoc.DisplayUnit(u)))
				}
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				if gLabel != "" {
					ui.Text("条件: "+gLabel).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text))
				}
				if amtText != "" {
					ui.Text("上样量 "+amtText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
				}
			})
			return
		}
		for _, r := range rows {
			rm, ok := r.(map[string]any)
			if !ok {
				continue
			}
			name, _ := rm["name"].(string)
			if strings.TrimSpace(name) == "" {
				name, _ = rm["sample_id"].(string)
			}
			cond, _ := rm["condition"].(string)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(name).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				if cond != "" {
					ui.Text(sampleGroupDisplayLabel(ctx, cond)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				}
			})
		}
	})
}

func renderSampleOperate(ctx ProjectionContext, mod ModuleRef) {
	tok := ctx.Layout.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Text(sampleDisplayTitle(mod)+" · 样本血缘").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		renderSampleBody(ctx, mod)
	})
}
