package asterdoc

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
)

// RenderDocumentSheet renders the entire AsterML v2 document as a single continuous,
// publication-clean sheet covering experiment metadata, group/material overviews,
// unowned top-level blocks, and all sequential workflow steps in read-only fidelity.
func (v *View) RenderDocumentSheet() {
	c := ui.Current()
	if v == nil || v.Doc == nil || c == nil {
		return
	}
	t := c.Theme()
	tok := theme.GetTokens(t)

	// Switch to read-only ModeProtocol temporarily while keeping Interactive overlays
	// (e.g. Maximize plate/figure modal) working seamlessly against the host View.
	prevMode := v.Mode
	prevRO := v.ReadOnly
	prevHideHdr := v.HideStepHeader
	v.Mode = ModeProtocol
	v.ReadOnly = true
	v.HideStepHeader = true
	defer func() {
		v.Mode = prevMode
		v.ReadOnly = prevRO
		v.HideStepHeader = prevHideHdr
	}()

	doc := v.Doc
	stepOwnedRefs := map[string]bool{}
	var steps []*Module
	for i := range doc.Modules {
		if doc.Modules[i].Kind == "step" {
			steps = append(steps, &doc.Modules[i])
			for _, ref := range stringList(doc.Modules[i].Data, "block_refs") {
				stepOwnedRefs[ref] = true
			}
		}
	}

	expTitle := "未命名实验方案"
	var expData map[string]any
	for _, m := range doc.Modules {
		if m.Kind == "experiment" {
			expData = m.Data
			if s := strings.TrimSpace(textValue(m.Data, "title")); s != "" {
				expTitle = s
			}
			break
		}
	}

	// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4)), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .MaxWidth(float32(tok.Spacing48) * 18) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Shadow(tok.Text.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(style.Percent(100)), style.Padding(t.Space(4)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: tok.Text.Alpha(0.05)}), style.Gap(t.Space(4))).Children(func() {
			// Sheet Header + Experiment Objective Card
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.FileText()).Size(t.Space(5), t.Space(5)).Style(style.TextColor(tok.Accent))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 3.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(expTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.2))
					if expData != nil {
						if sched := NormalizeDateYMD(textValue(expData, "scheduled_date")); sched != "" {
							components.Badge("计划 "+sched, components.BadgeOptions{Tone: components.BadgeNeutral})
						}
					}
					sheetTag := "实验方案预览"
					if strings.TrimSpace(v.RunID) != "" {
						sheetTag = "实验实测记录"
					}
					components.Badge(sheetTag, components.BadgeOptions{Tone: components.BadgeAccent})
				})

				if expData != nil {
					summaryPairs := [][2]string{}
					if obj := strings.TrimSpace(textValue(expData, "objective")); obj != "" {
						summaryPairs = append(summaryPairs, [2]string{"实验目的", obj})
					}
					if hyp := strings.TrimSpace(textValue(expData, "hypothesis")); hyp != "" {
						summaryPairs = append(summaryPairs, [2]string{"科学假说", hyp})
					}
					if unit := strings.TrimSpace(textValue(expData, "experimental_unit")); unit != "" {
						summaryPairs = append(summaryPairs, [2]string{"实验单元", unit})
					}
					if ep := strings.TrimSpace(textValue(expData, "primary_endpoint")); ep != "" {
						method := strings.TrimSpace(textValue(expData, "endpoint_method"))
						val := ep
						if method != "" {
							val += " · " + method
						}
						summaryPairs = append(summaryPairs, [2]string{"核心终点", val})
					}
					if len(summaryPairs) > 0 {
						// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(1))).Children(func() {
							for _, kv := range summaryPairs {
								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2)), style.Align(style.Start)).Children(func() {
									// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.8)).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(kv[0]).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
									})
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(kv[1]).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
								})
							}
						})
					}
				}
			})

			ui.Divider()

			// Global Overview Modules (groups, materials, top-level unowned figures/plates/tables)
			hasGlobal := false
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, m := range doc.Modules {
				switch m.Kind {
				case "experiment", "assay", "sample", "readout", "instrument_profile", "reference", "workflow", "step":
					continue
				}
				if stepOwnedRefs[m.ID] {
					continue
				}
				if !hasGlobal {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("一、实验分组与关键材料总览").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					})
					hasGlobal = true
				}
				v.RenderModule(m.Kind, m.Schema, m.Data)
			}

			// Sequential Workflow Steps on the Same Continuous Sheet
			if len(steps) > 0 {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2)), style.Padding(t.Space(2), t.Space(0), t.Space(0), t.Space(0))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("二、完整实验操作流程").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					components.Badge(fmt.Sprintf("共 %d 步", len(steps)), components.BadgeOptions{Tone: components.BadgeNeutral})
				})
			}

			for idx, step := range steps {
				idx := idx
				step := step
				stepTitle := stripLeadingStepNumber(firstNonEmpty(textValue(step.Data, "title"), step.ID))
				execMode := firstNonEmpty(textValue(step.Data, "execution"), "executable")
				tps := strings.Join(stringList(step.Data, "timepoints"), " · ")

				// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(3))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						components.Badge(fmt.Sprintf("步骤 %02d", idx+1), components.BadgeOptions{Tone: components.BadgeAccent})
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(stepTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
						if tps != "" {
							components.Badge(tps, components.BadgeOptions{Tone: components.BadgeNeutral})
						}
						if execMode == "organizational" {
							components.Badge("组织分组", components.BadgeOptions{Tone: components.BadgeNeutral})
						}
					})
					StepBlockComposer(v, step)
				})
			}
		})
	})
}
