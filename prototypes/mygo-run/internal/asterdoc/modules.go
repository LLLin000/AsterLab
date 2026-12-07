package asterdoc

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"gopkg.in/yaml.v3"

	"asterlab-mygo-prototype/internal/theme"
)

func plateFromData(data map[string]any) (Plate, error) {
	raw, err := yaml.Marshal(data)
	if err != nil {
		return Plate{}, err
	}
	var plate Plate
	if err := yaml.Unmarshal(raw, &plate); err != nil {
		return Plate{}, err
	}
	plate.Groups = normalizeGroups(plate.Groups)
	if plate.Format == 0 {
		plate.Format = 96
	}
	plate.Samples = normalizeSamples(plate.Samples)
	plate.Replicates = normalizeReplicates(plate.Replicates)
	plate.Roles = normalizeRoles(plate.Roles)
	plate.Factors = normalizeFactors(plate.Factors)
	plate.Layers = normalizeFactors(plate.Layers)
	plate.ExcludedWells = normalizeWellList(plate.ExcludedWells)
	if err := validatePlate(plate); err != nil {
		return Plate{}, err
	}
	return plate, nil
}

func plateSpec() ModuleSpec {
	renderPlate := func(v *View, data map[string]any) {
		plate, err := plateFromData(data)
		if err != nil {
			v.moduleError(err)
			return
		}
		v.plate(&plate)
	}
	return ModuleSpec{
		Descriptor: builtinDescriptor("plate"),
		Validate:   specValidator("plate"),
		Implementations: map[string]RendererFunc{
			"plate.editor": renderPlate,
			"plate.viewer": renderPlate,
			"plate.run":    renderPlate,
		},
	}
}

func widgetModuleSpec(desc Descriptor, validate func(map[string]any) error, render RendererFunc) ModuleSpec {
	impls := map[string]RendererFunc{}
	if desc.Renderers.Design != "" {
		impls[desc.Renderers.Design] = render
	}
	if desc.Renderers.Document != "" {
		impls[desc.Renderers.Document] = render
	}
	if desc.Renderers.Run != "" {
		impls[desc.Renderers.Run] = render
	}
	return ModuleSpec{
		Descriptor:      desc,
		Validate:        validate,
		Implementations: impls,
	}
}

func proseSpec() ModuleSpec {
	return widgetModuleSpec(builtinDescriptor("prose"), specValidator("prose"), func(v *View, data map[string]any) {
		v.renderProse(data)
	})
}

func groupTableSpec() ModuleSpec {
	return widgetModuleSpec(builtinDescriptor("group_table"), specValidator("group_table"), func(v *View, data map[string]any) {
		v.renderGroupTable(data)
	})
}

func paramTableSpec() ModuleSpec {
	return widgetModuleSpec(builtinDescriptor("param_table"), specValidator("param_table"), func(v *View, data map[string]any) {
		v.renderParamTable(data)
	})
}

func figureSpec() ModuleSpec {
	return widgetModuleSpec(builtinDescriptor("figure"), specValidator("figure"), func(v *View, data map[string]any) {
		v.renderFigure(data)
	})
}

func dataTableSpec() ModuleSpec {
	return widgetModuleSpec(builtinDescriptor("data_table"), specValidator("data_table"), func(v *View, data map[string]any) {
		v.renderDataTable(data)
	})
}

func checklistSpec() ModuleSpec {
	return widgetModuleSpec(builtinDescriptor("checklist"), specValidator("checklist"), func(v *View, data map[string]any) {
		v.renderChecklist(data)
	})
}

func calculatorSpec() ModuleSpec {
	return widgetModuleSpec(builtinDescriptor("calculator"), specValidator("calculator"), func(v *View, data map[string]any) {
		v.renderCalculator(data)
	})
}

func timerSpec() ModuleSpec {
	return widgetModuleSpec(builtinDescriptor("timer"), specValidator("timer"), func(v *View, data map[string]any) {
		v.renderTimer(data)
	})
}

func attachmentSpec() ModuleSpec {
	return widgetModuleSpec(builtinDescriptor("attachment"), specValidator("attachment"), func(v *View, data map[string]any) {
		v.renderAttachment(data)
	})
}

func subflowSpec() ModuleSpec {
	return widgetModuleSpec(builtinDescriptor("subflow"), specValidator("subflow"), func(v *View, data map[string]any) {
		v.renderSubflow(data)
	})
}

func moduleDocumentSpec(descriptor Descriptor, validate func(map[string]any) error, render RendererFunc) ModuleSpec {
	return ModuleSpec{
		Descriptor: descriptor,
		Validate:   validate,
		Implementations: map[string]RendererFunc{
			descriptor.Renderers.Document: render,
		},
	}
}

func referenceSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("reference"), specValidator("reference"), func(v *View, data map[string]any) {
		c := ui.Current()
		t := c.Theme()
		ref := textValue(data, "ref")
		view := textValue(data, "view")
		// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(t.Space(2), t.Space(3)), s.Radius(t.Radius), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			tok := theme.GetTokens(t)
			components.Badge("引用")
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(ref).Style(s.FontSize(float32(tok.TextData)), s.TextColor(s.Palette.Text))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if view != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("· "+view).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

func experimentSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("experiment"), specValidator("experiment"), func(v *View, data map[string]any) {
		c := ui.Current()
		t := c.Theme()
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Padding(t.Space(3)), s.Radius(t.Radius), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border)).Children(func() {
			tok := theme.GetTokens(t)
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(textValue(data, "title")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			for _, key := range []string{"objective", "research_question", "experimental_unit"} {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if value := textValue(data, key); value != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(value).Style(s.FontSize(float32(tok.TextBody)), s.TextColor(s.Palette.TextMuted))
				}
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if points := stringList(data, "timepoints"); len(points) > 0 {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("时间点 · "+strings.Join(points, " / ")).
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

func groupSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("group"), specValidator("group"), func(v *View, data map[string]any) {
		c := ui.Current()
		t := c.Theme()
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(t.Space(1.5), t.Space(2.5)), s.Radius(t.Radius), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			tok := theme.GetTokens(t)
			// TODO(mygo 1.0): .Background(groupColorForCtx(textValue(data, "id"))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(t.Space(2), t.Space(2)).Style(s.Radius(t.Radius), s.Background(groupColorForCtx(textValue(data, "id"))))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(textValue(data, "name")).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			if role := textValue(data, "role"); role != "" {
				components.Badge(role)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if condition := textValue(data, "condition"); condition != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(condition).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

func assaySpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("assay"), specValidator("assay"), func(v *View, data map[string]any) {
		c := ui.Current()
		t := c.Theme()
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		col := ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1)))
		if v != nil && v.UnifiedLive {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			col.Padding(t.Space(1.5), 0)
		} else {
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			col.Padding(t.Space(3)).Radius(t.Radius).Background(s.Palette.Surface).Border(1, s.Palette.Border)
		}
		col.Children(func() {
			tok := theme.GetTokens(t)
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(textValue(data, "title")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			line := strings.Join(nonEmpty([]string{
				textValue(data, "endpoint"), textValue(data, "method"), textValue(data, "unit"),
			}), " · ")
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if line != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(s.FontSize(float32(tok.TextData)), s.TextColor(s.Palette.TextMuted))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if points := stringList(data, "timepoints"); len(points) > 0 {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("时间点 · "+strings.Join(points, " / ")).
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

func stepSpec() ModuleSpec {
	return ModuleSpec{
		Descriptor: descriptorFor("step", 1),
		Validate:   specValidatorFor("step", 1),
	}
}

func renderStepSummary(v *View, data map[string]any) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	prevStep := v.StepID
	v.StepID = textValue(data, "id")
	defer func() { v.StepID = prevStep }()
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	stepCol := ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8)))
	if v == nil || !v.UnifiedLive {
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		stepCol.Padding(float32(tok.Spacing12)).Radius(float32(tok.PanelRadius)).Background(tok.Surface).Border(1, tok.Border)
	} else {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		stepCol.Padding(float32(tok.Spacing8), 0)
	}
	stepCol.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8)), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(textValue(data, "title")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			if exec := textValue(data, "execution"); exec == "organizational" {
				components.Badge("组织分组")
			} else if v == nil || !v.UnifiedLive {
				components.Badge("步骤", components.BadgeOptions{Tone: components.BadgeAccent})
			}
			ui.Spacer()
			for _, tp := range stringList(data, "timepoints") {
				if strings.TrimSpace(tp) != "" {
					components.Badge(tp)
				}
			}
		})
		if blocks, ok := data["blocks"].([]any); ok && len(blocks) > 0 {
			for _, raw := range blocks {
				bm, _ := raw.(map[string]any)
				if bm == nil {
					continue
				}
				bk := textValue(bm, "kind")
				bs := int(numOrZero(bm["schema"]))
				if bs <= 0 {
					bs = 1
				}
				v.RenderModule(bk, bs, bm)
			}
		}
		if v.Doc != nil {
			for _, refID := range stringList(data, "block_refs") {
				for i := range v.Doc.Modules {
					if v.Doc.Modules[i].ID == refID {
						m := v.Doc.Modules[i]
						v.RenderModule(m.Kind, m.Schema, m.Data)
						break
					}
				}
			}
		}
	})
}

func workflowSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("workflow"), specValidator("workflow"), func(v *View, data map[string]any) {
		c := ui.Current()
		t := c.Theme()
		steps := stringList(data, "steps")
		edges, _ := data["edges"].([]any)
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Padding(t.Space(3)), s.Radius(t.Radius), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border)).Children(func() {
			tok := theme.GetTokens(t)
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("流程").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d 个步骤 · %d 条依赖", len(steps), len(edges)).
				Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(s.Palette.TextMuted), s.FontFeatures("tnum"))
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Wrap(true), s.Gap(t.Space(1))).Children(func() {
				for _, step := range steps {
					components.Badge(step)
				}
			})
		})
	})
}

func instrumentProfileSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("instrument_profile"), specValidator("instrument_profile"), func(v *View, data map[string]any) {
		c := ui.Current()
		t := c.Theme()
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		col := ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)))
		if v != nil && v.UnifiedLive {
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			col.Padding(t.Space(1.5), 0)
		} else {
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			col.Padding(t.Space(3)).Radius(t.Radius).Background(s.Palette.Surface).Border(1, s.Palette.Border)
		}
		col.Children(func() {
			tok := theme.GetTokens(t)
			// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(1.5))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(textValue(data, "class")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if model := textValue(data, "model"); model != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("· "+model).Style(s.FontSize(float32(tok.TextData)), s.TextColor(s.Palette.TextMuted))
				}
				ui.Spacer()
				components.Badge("能力档案")
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if capabilities, ok := data["capabilities"].([]any); ok {
				// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Wrap(true), s.Gap(t.Space(1))).Children(func() {
					for _, raw := range capabilities {
						item, _ := raw.(map[string]any)
						if name := textValue(item, "name"); name != "" {
							components.Badge(name)
						}
					}
				})
			}
		})
	})
}

func materialSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("material"), specValidator("material"), func(v *View, data map[string]any) {
		c := ui.Current()
		t := c.Theme()
		tok := theme.GetTokens(t)
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(t.Space(1.5), t.Space(2.5)), s.Radius(t.Radius), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(textValue(data, "name")).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			if role := textValue(data, "role"); role != "" {
				components.Badge(role)
			}
		})
	})
}

func sampleSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("sample"), specValidator("sample"), func(v *View, data map[string]any) {
		c := ui.Current()
		t := c.Theme()
		tok := theme.GetTokens(t)
		// TODO(mygo 1.0): .Padding(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(1.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(t.Space(1.5), t.Space(2.5)), s.Radius(t.Radius), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(textValue(data, "sample_id")).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			if grp := textValue(data, "group_ref"); grp != "" {
				components.Badge(grp)
			}
		})
	})
}

func readoutSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("readout"), func(data map[string]any) error {
		if err := specValidatorFor("readout", 1)(data); err != nil {
			return err
		}
		return validateReadoutFields(data)
	}, func(v *View, data map[string]any) {
		c := ui.Current()
		tok := theme.GetTokens(c.Theme())
		endpoint := textValue(data, "endpoint")
		schemaID := textValue(data, "schema_id")
		vkind := textValue(data, "value_kind")
		unit := textValue(data, "unit")
		pfmt := textValue(data, "plate_format")
		title := firstNonEmpty(textValue(data, "title"), endpoint, "观测读数定义")
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4)), s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border)).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				ui.Spacer()
				if vkind != "" {
					components.Badge(readoutKindLabel(vkind), components.BadgeOptions{Tone: components.BadgeAccent})
				}
				if unit != "" {
					components.Badge(unit)
				}
				if pfmt != "" {
					components.Badge(pfmt + " 孔")
				}
			})
			meta := nonEmpty([]string{
				func() string {
					if endpoint != "" && endpoint != title {
						return "观测终点 · " + endpoint
					}
					return ""
				}(),
				func() string {
					if schemaID != "" && !IsRawIdentifier(schemaID) {
						return schemaID
					}
					return ""
				}(),
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(meta) > 0 {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(strings.Join(meta, " · ")).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			}
		})
	})
}

func readoutKindLabel(vkind string) string {
	switch strings.ToLower(strings.TrimSpace(vkind)) {
	case "numeric":
		return "定量数值"
	case "table":
		return "结构化表格"
	case "plate":
		return "孔板矩阵"
	case "categorical":
		return "定性分类"
	case "file":
		return "文件 / 图像"
	default:
		return vkind
	}
}

func textValue(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	value, _ := data[key].(string)
	return strings.TrimSpace(value)
}

func stringList(data map[string]any, key string) []string {
	if data == nil {
		return nil
	}
	items, _ := data[key].([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if value, ok := item.(string); ok {
			out = append(out, value)
		}
	}
	return out
}

func nonEmpty(values []string) []string {
	out := values[:0]
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			out = append(out, value)
		}
	}
	return out
}

func formatNumber(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }
