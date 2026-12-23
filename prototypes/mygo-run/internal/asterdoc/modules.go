package asterdoc

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"gopkg.in/yaml.v3"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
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
	plate.PinnedWells = normalizeWellList(plate.PinnedWells)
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
		ui.Row().Style(s.Padding(t.Space(2), t.Space(3)), s.Radius(t.Radius), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			tok := theme.GetTokens(t)
			inlineBadge("引用")
			ui.Text(ref).Style(s.FontSize(float32(tok.TextData)), s.TextColor(s.Palette.Text))
			if view != "" {
				ui.Text("· "+view).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(s.Palette.TextMuted))
			}
		})
	})
}

func experimentSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("experiment"), specValidator("experiment"), func(v *View, data map[string]any) {
		c := ui.Current()
		tok := theme.GetTokens(c.Theme())
		ui.Column().Style(
			s.Width(s.Fill),
			s.Gap(float32(tok.Spacing8)),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(float32(tok.PanelRadius)),
			s.Background(tok.Surface),
			s.BorderWidth(1),
			s.BorderColor(tok.Border),
		).Children(func() {
			if title := textValue(data, "title"); title != "" {
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.LineHeight(1.4))
			}
			if obj := textValue(data, "objective"); obj != "" {
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("实验目的").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted))
					ui.Text(obj).Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.Text), s.LineHeight(1.45))
				})
			}
			if rq := textValue(data, "research_question"); rq != "" {
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("研究问题").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted))
					ui.Text(rq).Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.TextMuted), s.LineHeight(1.45))
				})
			}
			if unit := textValue(data, "experimental_unit"); unit != "" {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Start), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text("实验单位").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted), s.NoShrink(true), s.LineHeight(1.45))
					ui.Text(unit).Style(s.Grow(1), s.MinWidth(0), s.FontSize(float32(tok.TextData)), s.TextColor(tok.Text), s.LineHeight(1.45))
				})
			}
			randText := textValue(data, "randomization")
			blindText := textValue(data, "blinding")
			points := stringList(data, "timepoints")
			if randText != "" || blindText != "" || len(points) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					if randText != "" {
						inlineBadge("随机化: " + randText)
					}
					if blindText != "" {
						inlineBadge("盲法: " + blindText)
					}
					if len(points) > 0 {
						inlineBadge("时间点 · " + strings.Join(points, " / "))
					}
				})
			}
		})
	})
}

func groupSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("group"), specValidator("group"), func(v *View, data map[string]any) {
		c := ui.Current()
		tok := theme.GetTokens(c.Theme())
		ui.Row().Style(
			s.Wrap(true),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Surface),
			s.BorderWidth(1),
			s.BorderColor(tok.Border),
			s.Gap(float32(tok.Spacing8)),
			s.Align(s.Center),
		).Children(func() {
			ui.Box().Style(s.Width(float32(tok.Spacing8)), s.Height(float32(tok.Spacing8)), s.Radius(float32(tok.PillRadius)), s.Background(groupColorForCtx(textValue(data, "id"))), s.NoShrink(true))
			ui.Text(textValue(data, "name")).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			if role := textValue(data, "role"); role != "" {
				inlineBadge(groupRoleLabel(role))
			}
			if condition := textValue(data, "condition"); condition != "" {
				ui.Text(condition).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.LineHeight(1.4))
			}
		})
	})
}

func assaySpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("assay"), specValidator("assay"), func(v *View, data map[string]any) {
		c := ui.Current()
		tok := theme.GetTokens(c.Theme())
		col := ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4)))
		if v != nil && v.UnifiedLive {
			col.Style(s.Padding(float32(tok.Spacing8), 0))
		} else {
			col.Style(s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border))
		}
		col.Children(func() {
			ui.Text(textValue(data, "title")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.LineHeight(1.4))
			endpoint := resolveDomainLabel(data, "endpoint_label", "endpoint", assayEndpointLabel)
			title := strings.TrimSpace(textValue(data, "title"))
			method := strings.TrimSpace(textValue(data, "method"))
			if endpoint != "" && IsRawIdentifier(endpoint) && (title != "" || method != "") {
				endpoint = ""
			}
			unit := textValue(data, "unit")
			if unit != "" {
				unit = DisplayUnit(unit)
			}
			line := strings.Join(nonEmpty([]string{
				endpoint, method, unit,
			}), " · ")
			if line != "" {
				ui.Text(line).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.TextMuted), s.LineHeight(1.4))
			}
			if points := stringList(data, "timepoints"); len(points) > 0 {
				ui.Text("时间点 · "+strings.Join(points, " / ")).
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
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
	stepCol := ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8)))
	if v == nil || !v.UnifiedLive {
		stepCol.Style(s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border))
	} else {
		stepCol.Style(s.Padding(float32(tok.Spacing8), 0))
	}
	stepCol.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8)), s.Align(s.Center)).Children(func() {
			ui.Text(textValue(data, "title")).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			if exec := textValue(data, "execution"); exec == "organizational" {
				inlineBadge("组织分组")
			} else if v == nil || !v.UnifiedLive {
				inlineBadge("步骤", components.BadgeAccent)
			}
			ui.Spacer()
			for _, tp := range stringList(data, "timepoints") {
				if strings.TrimSpace(tp) != "" {
					inlineBadge(tp)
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
		ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1.5)), s.Padding(t.Space(3)), s.Radius(t.Radius), s.Background(s.Palette.
			Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border)).Children(func() {
			tok := theme.GetTokens(t)
			ui.Text("流程").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			ui.Textf("%d 个步骤 · %d 条依赖", len(steps), len(edges)).
				Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(s.Palette.TextMuted), s.FontFeatures("tnum"))
			ui.Row().Style(s.Wrap(true), s.Gap(t.Space(1))).Children(func() {
				for _, step := range steps {
					inlineBadge(step)
				}
			})
		})
	})
}

func instrumentProfileSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("instrument_profile"), specValidator("instrument_profile"), func(v *View, data map[string]any) {
		c := ui.Current()
		tok := theme.GetTokens(c.Theme())
		col := ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8)))
		if v != nil && v.UnifiedLive {
			col.Style(s.Padding(float32(tok.Spacing8), 0))
		} else {
			col.Style(s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border))
		}
		col.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(resolveDomainLabel(data, "class_label", "class", instrumentClassLabel)).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				if model := textValue(data, "model"); model != "" {
					ui.Text("· "+model).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.TextMuted))
				}
				ui.Spacer()
				inlineBadge("能力档案")
			})
			if capabilities, ok := data["capabilities"].([]any); ok {
				ui.Row().Style(s.Wrap(true), s.Gap(float32(tok.Spacing4))).Children(func() {
					for _, raw := range capabilities {
						item, _ := raw.(map[string]any)
						if capLbl := resolveDomainLabel(item, "endpoint_label", "name", assayEndpointLabel); capLbl != "" {
							inlineBadge(capLbl)
						}
					}
				})
			}
		})
	})
}

func materialConcentration(data map[string]any) string {
	for _, k := range []string{"concentration", "conc", "strength", "amount", "working_conc", "stock_conc"} {
		if val := strings.TrimSpace(textValue(data, k)); val != "" {
			return val
		}
		if raw, ok := data[k]; ok && raw != nil {
			if m, okM := raw.(map[string]any); okM {
				v := formatAnyValue(m["value"])
				u := DisplayUnit(textValue(m, "unit"))
				if v != "" {
					return strings.TrimSpace(v + " " + u)
				}
			}
		}
	}
	return ""
}

func materialConditionNote(data map[string]any) string {
	for _, k := range []string{"condition", "storage", "preparation", "note", "notes"} {
		if val := strings.TrimSpace(textValue(data, k)); val != "" {
			return val
		}
	}
	return ""
}

func materialPantryMatch(data map[string]any) string {
	for _, k := range []string{"pantry_code", "pantry_ref", "lot", "catalog_no", "cas"} {
		if val := strings.TrimSpace(textValue(data, k)); val != "" {
			return val
		}
	}
	return ""
}

func formatMaterialSummaryPreview(mats []Module, maxNames int) string {
	if len(mats) == 0 || maxNames <= 0 {
		return ""
	}
	var names []string
	for _, m := range mats {
		n := strings.TrimSpace(textValue(m.Data, "name"))
		if n == "" {
			continue
		}
		names = append(names, n)
		if len(names) >= maxNames {
			break
		}
	}
	if len(names) == 0 {
		return ""
	}
	preview := strings.Join(names, "、")
	if len(mats) > len(names) {
		preview += "…"
	}
	return preview
}

func renderMaterialRow(tok theme.Tokens, data map[string]any) {
	name := firstNonEmpty(textValue(data, "name"), textValue(data, "title"), "未命名材料")
	roleLbl := resolveDomainLabel(data, "role_label", "role", materialRoleLabel)
	conc := materialConcentration(data)
	cond := materialConditionNote(data)
	pantry := materialPantryMatch(data)

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text(name).Style(
				s.FontSize(float32(tok.TextBody)),
				s.FontWeight(s.Medium),
				s.TextColor(tok.Text),
				s.LineHeight(1.35),
			)
			if roleLbl != "" {
				inlineBadge(roleLbl)
			}
			if conc != "" {
				ui.Text(conc).Style(
					s.FontSize(float32(tok.TextData)),
					s.FontWeight(s.Medium),
					s.TextColor(tok.Accent),
					s.FontFeatures("tnum"),
					s.SingleLine(true),
				)
			}
			ui.Spacer()
			if pantry != "" {
				inlineBadge("库存 "+pantry, components.BadgeSuccess)
			}
		})
		if cond != "" {
			ui.Text(cond).Style(
				s.Width(s.Fill),
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.TextMuted),
				s.LineHeight(1.4),
			)
		}
	})
}

func renderMaterialGroup(v *View, mats []Module) {
	if len(mats) == 0 {
		return
	}
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	groupKey := firstNonEmpty(mats[0].ID, "materials")
	defaultOpen := len(mats) < 3
	openPtr := v.ensureWidgetBoolInit("mat-grp:"+groupKey, defaultOpen)
	isOpen := *openPtr

	boxAttrs := []s.Attr{s.Width(s.Fill), s.Overflow(s.Clip)}
	if v == nil || v.StepID == "" {
		boxAttrs = append(boxAttrs,
			s.Background(tok.Surface),
			s.BorderWidth(1),
			s.BorderColor(tok.Border),
			s.Radius(float32(tok.PanelRadius)),
		)
	}
	box := ui.Column().Key("mat-grp:" + groupKey).Style(boxAttrs...)
	box.Children(func() {
		title := fmt.Sprintf("试剂与材料 · %d 项", len(mats))
		hdrBtn := ui.ButtonBase().Key("mat-grp-hdr:"+groupKey).Label(title).Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Background(tok.Elevated.Alpha(0.45)),
			s.BorderWidth(0),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing8)),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(tok.GhostHover)),
		)
		theme.ApplyTactilePress(hdrBtn)
		hdrBtn.Children(func() {
			kit.IconBox(tok, lucide.FlaskConical(), tok.Accent)
			ui.Text(title).Style(
				s.FontSize(float32(tok.TextData)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
				s.FontFeatures("tnum"),
				s.SingleLine(true),
				s.NoShrink(true),
			)
			if !isOpen {
				if preview := formatMaterialSummaryPreview(mats, 3); preview != "" {
					ui.Text(preview).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
						s.Ellipsis("…"),
						s.Grow(1),
						s.MinWidth(0),
					)
				} else {
					ui.Spacer()
				}
			} else {
				ui.Spacer()
			}
			toggleLbl := "展开"
			chev := lucide.ChevronRight()
			if isOpen {
				toggleLbl = "收起"
				chev = lucide.ChevronDown()
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
				ui.Text(toggleLbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
				ui.Icon(chev).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.TextMuted))
			})
		})
		hdrBtn.OnClick(func() {
			*openPtr = !*openPtr
			v.invalidate()
		})

		if isOpen {
			for _, m := range mats {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
				renderMaterialRow(tok, m.Data)
			}
		}
	})
}

func materialSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("material"), specValidator("material"), func(v *View, data map[string]any) {
		c := ui.Current()
		tok := theme.GetTokens(c.Theme())
		box := ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.PanelRadius)),
			s.Background(tok.Surface),
			s.BorderWidth(1),
			s.BorderColor(tok.Border),
			s.Overflow(s.Clip),
		)
		box.Children(func() {
			renderMaterialRow(tok, data)
		})
	})
}

func sampleSpec() ModuleSpec {
	return moduleDocumentSpec(builtinDescriptor("sample"), specValidator("sample"), func(v *View, data map[string]any) {
		c := ui.Current()
		t := c.Theme()
		tok := theme.GetTokens(t)
		ui.Row().Style(s.Padding(t.Space(1.5), t.Space(2.5)), s.Radius(t.Radius), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
			Border), s.Gap(t.Space(1.5)), s.Align(s.Center)).Children(func() {
			ui.Text(textValue(data, "sample_id")).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			if grp := textValue(data, "group_ref"); grp != "" {
				inlineBadge(grp)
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
		endpointLabel := resolveDomainLabel(data, "endpoint_label", "endpoint", assayEndpointLabel)
		schemaID := textValue(data, "schema_id")
		vkind := textValue(data, "value_kind")
		unit := textValue(data, "unit")
		pfmt := textValue(data, "plate_format")
		title := firstNonEmpty(textValue(data, "title"), endpointLabel, endpoint, "观测读数定义")
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4)), s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				ui.Spacer()
				if vkind != "" {
					inlineBadge(readoutKindLabel(vkind), components.BadgeAccent)
				}
				if unit != "" {
					inlineBadge(DisplayUnit(unit))
				}
				if pfmt != "" {
					inlineBadge(pfmt + " 孔")
				}
			})
			meta := nonEmpty([]string{
				func() string {
					if endpointLabel != "" && endpointLabel != title {
						return "观测终点 · " + endpointLabel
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
			if len(meta) > 0 {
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

// isHumanReadableDomainLabel reports whether raw already looks like human-facing
// display prose (contains whitespace, punctuation such as ()/@%, or non-ASCII/CJK)
// rather than a legacy snake_case dictionary code.
func isHumanReadableDomainLabel(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if strings.ContainsAny(trimmed, " \t()/@%") {
		return true
	}
	for _, r := range trimmed {
		if r > 0x7F {
			return true
		}
	}
	return false
}

// resolveDomainLabel prefers document-supplied *_label fields and already
// human-readable strings before consulting FROZEN legacy translation fallbacks.
func resolveDomainLabel(data map[string]any, labelKey, codeKey string, fallback func(string) string) string {
	if lbl := textValue(data, labelKey); lbl != "" {
		return lbl
	}
	code := textValue(data, codeKey)
	if code == "" {
		return ""
	}
	if isHumanReadableDomainLabel(code) {
		return code
	}
	if fallback != nil {
		return fallback(code)
	}
	return code
}

// FROZEN legacy fallback — do NOT add new discipline-specific terms here.
// Authors and Agents should write human-readable `role_label` directly in .asterml.
func materialRoleLabel(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "reagent":
		return "试剂"
	case "matrix":
		return "基质"
	case "cell_line":
		return "细胞系"
	case "antibody":
		return "抗体"
	case "buffer":
		return "缓冲液"
	case "consumable":
		return "耗材"
	case "control":
		return "对照材料"
	case "treatment":
		return "处理物"
	case "primer":
		return "引物"
	case "plasmid":
		return "质粒"
	case "enzyme":
		return "酶"
	case "protein":
		return "蛋白"
	case "substrate":
		return "底物"
	case "dye":
		return "染料"
	case "solvent":
		return "溶剂"
	case "catalyst":
		return "催化剂"
	case "medium", "media":
		return "培养基"
	case "serum":
		return "血清"
	case "standard":
		return "标准品"
	case "kit":
		return "试剂盒"
	case "sample":
		return "样本"
	case "drug", "compound":
		return "药物 / 化合物"
	case "inhibitor":
		return "抑制剂"
	case "probe":
		return "探针"
	case "vector":
		return "载体"
	case "nanoparticle":
		return "纳米颗粒"
	case "polymer":
		return "高分子材料"
	case "hydrogel":
		return "水凝胶"
	case "scaffold":
		return "支架材料"
	case "bead":
		return "磁珠 / 微球"
	case "membrane":
		return "膜材料"
	case "gel":
		return "凝胶"
	default:
		return role
	}
}

// FROZEN legacy fallback — do NOT add new discipline-specific terms here.
// Authors and Agents should write human-readable `endpoint_label` directly in .asterml.
func assayEndpointLabel(endpoint string) string {
	switch strings.ToLower(strings.TrimSpace(endpoint)) {
	case "viable_count":
		return "活菌 / 活细胞计数"
	case "absorbance":
		return "吸光度"
	case "fluorescence":
		return "荧光强度"
	case "luminescence":
		return "发光强度"
	case "viability":
		return "细胞活力"
	case "concentration":
		return "浓度"
	case "tumor_volume":
		return "肿瘤体积"
	case "band_intensity":
		return "条带灰度"
	case "editing_efficiency":
		return "编辑效率"
	case "colony_count":
		return "菌落 / 克隆数"
	case "cell_count":
		return "细胞计数"
	case "proliferation":
		return "增殖水平"
	case "apoptosis":
		return "凋亡率"
	case "migration":
		return "迁移能力"
	case "invasion":
		return "侵袭能力"
	case "cytotoxicity":
		return "细胞毒性"
	case "ic50":
		return "半数抑制浓度 (IC50)"
	case "ec50":
		return "半数效应浓度 (EC50)"
	case "ct", "cq":
		return "循环阈值 (Ct/Cq)"
	case "fold_change":
		return "倍数变化"
	case "relative_expression":
		return "相对表达量"
	case "mfi":
		return "平均荧光强度 (MFI)"
	case "purity":
		return "纯度"
	case "yield":
		return "产率"
	case "isolated_yield_pct", "isolated_yield":
		return "分离产率"
	case "purified_yield_mg_per_l", "purification_yield":
		return "纯化蛋白产率"
	case "eta10_mv", "overpotential":
		return "过电位 (η₁₀)"
	case "back_calc_re_pct":
		return "回算相对误差 (%RE)"
	case "mfi_area_fraction_pct":
		return "荧光阳性面积占比"
	case "initial_velocity_v0", "initial_velocity":
		return "初速率 (v₀)"
	case "viability_pct_of_vehicle", "organoid_viability":
		return "相对活力 (%)"
	case "compressive_modulus_kpa", "compression_modulus":
		return "压缩模量"
	case "mbec":
		return "最小生物膜清除浓度 (MBEC)"
	case "mass":
		return "质量"
	case "potential":
		return "电位"
	case "current":
		return "电流"
	case "current_density":
		return "电流密度"
	case "impedance":
		return "阻抗"
	case "resistance":
		return "电阻"
	case "peak_area":
		return "峰面积"
	case "retention_time":
		return "保留时间"
	case "recovery":
		return "回收率"
	case "ratio":
		return "比值"
	case "percentage":
		return "百分比"
	case "area":
		return "面积"
	case "volume":
		return "体积"
	case "body_weight":
		return "体重"
	case "modulus":
		return "模量"
	case "intensity":
		return "信号强度"
	default:
		return endpoint
	}
}

// FROZEN legacy fallback — do NOT add new discipline-specific terms here.
// Authors and Agents should write human-readable `class_label` directly in .asterml.
func instrumentClassLabel(class string) string {
	switch strings.ToLower(strings.TrimSpace(class)) {
	case "instrument":
		return "通用仪器"
	case "electroporator":
		return "电转仪"
	case "plate_reader":
		return "酶标仪"
	case "cytometer", "flow_cytometer":
		return "流式细胞仪"
	case "thermocycler":
		return "PCR 仪"
	case "qpcr":
		return "荧光定量 PCR 仪"
	case "microscope":
		return "显微镜"
	case "fluorescence_microscope":
		return "荧光显微镜"
	case "confocal":
		return "共聚焦显微镜"
	case "centrifuge":
		return "离心机"
	case "incubator":
		return "培养箱"
	case "biosafety_cabinet":
		return "生物安全柜"
	case "pipette":
		return "移液器"
	case "liquid_handler":
		return "自动移液工作站"
	case "spectrophotometer":
		return "分光光度计"
	case "nanodrop":
		return "微量核酸蛋白仪"
	case "gel_imager":
		return "凝胶成像仪"
	case "blot_imager", "chemidoc":
		return "化学发光成像仪"
	case "western_blot":
		return "免疫印迹系统"
	case "hplc":
		return "高效液相色谱 (HPLC)"
	case "fplc", "akta":
		return "蛋白纯化系统 (FPLC)"
	case "rotavap", "rotary_evaporator":
		return "旋转蒸发仪"
	case "lcms", "lc_ms":
		return "液相色谱-质谱联用 (LC-MS)"
	case "gcms":
		return "气相色谱-质谱联用 (GC-MS)"
	case "mass_spec":
		return "质谱仪"
	case "potentiostat", "electrochemical_workstation":
		return "电化学工作站"
	case "rheometer":
		return "流变仪"
	case "utm", "mechanical_tester":
		return "万能材料试验机"
	case "balance", "analytical_balance":
		return "分析天平"
	case "ph_meter":
		return "pH 计"
	case "shaker":
		return "摇床"
	case "vortex":
		return "涡旋振荡器"
	case "water_bath":
		return "水浴锅"
	case "heat_block":
		return "金属浴"
	case "freezer":
		return "低温冰箱"
	case "autoclave":
		return "高压灭菌锅"
	case "lyophilizer":
		return "冻干机"
	case "sonicator":
		return "超声仪"
	case "cell_counter":
		return "细胞计数仪"
	case "hemocytometer":
		return "血球计数板"
	case "caliper":
		return "游标卡尺"
	case "fluorometer":
		return "荧光计"
	case "sequencer":
		return "测序仪"
	case "crosslinker":
		return "交联仪"
	case "uv_lamp":
		return "紫外灯"
	case "microtome":
		return "切片机"
	case "cryostat":
		return "冰冻切片机"
	default:
		return class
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
