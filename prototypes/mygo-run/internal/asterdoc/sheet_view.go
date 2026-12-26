package asterdoc

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/protocol"
	"asterlab-mygo-prototype/internal/theme"
)

// RenderDocumentSheet renders the entire AsterML v2 document as a single continuous,
// publication-clean sheet covering experiment metadata, group/material overviews,
// unowned top-level blocks, pure Markdown prose, and all sequential workflow steps
// in read-only fidelity.
func (v *View) RenderDocumentSheet() {
	if v == nil || v.Doc == nil {
		return
	}
	if !v.inHostRender {
		host, _ := v.ensureUI()
		host.Render(func() {
			v.inHostRender = true
			defer func() { v.inHostRender = false }()
			v.renderDocumentSheetBody()
		})
		return
	}
	v.renderDocumentSheetBody()
}

func (v *View) renderDocumentSheetBody() {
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

	fm, _, _ := ScanFrontmatter(doc.Source)
	var expData map[string]any
	for _, m := range doc.Modules {
		if m.Kind == "experiment" {
			expData = m.Data
			break
		}
	}
	expTitle := strings.TrimSpace(doc.DisplayTitle())
	if expTitle == "" || expTitle == "未命名实验方案" {
		if s := strings.TrimSpace(v.DocumentTitle); s != "" {
			expTitle = s
		} else if s := strings.TrimSpace(ExtractTitle(doc.Source)); s != "" {
			expTitle = s
		} else if expTitle == "" {
			expTitle = "未命名实验方案"
		}
	}

	schedDate := ""
	if expData != nil {
		schedDate = NormalizeDateYMD(textValue(expData, "scheduled_date"))
	}
	if schedDate == "" {
		schedDate = NormalizeDateYMD(fm.ScheduledDate)
	}

	bodySrc := strings.TrimLeft(MarkdownBody(doc.Source), "\r\n")

	ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4)), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MaxWidth(style.Percent(100)), style.Padding(t.Space(4)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: tok.Text.Alpha(0.05)}), style.Gap(t.Space(4))).Children(func() {
			// Sheet Header + Experiment Objective Card
			ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					ui.Icon(lucide.FileText()).Style(style.Width(t.Space(5)), style.Height(t.Space(5)), style.TextColor(tok.Accent))
					ui.Text(expTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(float32(tok.Spacing48)*3.2))
					if schedDate != "" {
						inlineBadge("计划 "+schedDate, components.BadgeNeutral)
					}
					sheetTag := "实验方案预览"
					if strings.TrimSpace(v.RunID) != "" {
						sheetTag = "实验实测记录"
					}
					inlineBadge(sheetTag, components.BadgeAccent)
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
						ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(1))).Children(func() {
							for _, kv := range summaryPairs {
								ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2)), style.Align(style.Start)).Children(func() {
									ui.Box().Style(style.Width(float32(tok.Spacing48) * 1.8)).Children(func() {
										ui.Text(kv[0]).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
									})
									ui.Text(kv[1]).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
								})
							}
						})
					}
				}
			})

			ui.Divider()

			// Pure Markdown / heading-step documents (no structured `kind: step` blocks):
			// render full Markdown prose + embedded modules faithfully instead of a blank sheet.
			if len(steps) == 0 && strings.TrimSpace(bodySrc) != "" {
				renderedBody := stripDuplicateLeadingH1(bodySrc, expTitle)
				if strings.TrimSpace(renderedBody) != "" {
					protocol.RenderMarkdownWith(renderedBody, v.codeBlock)
				}
				return
			}

			// Global Overview Modules (groups, materials, top-level unowned figures/plates/tables)
			hasGlobal := false
			for _, m := range doc.Modules {
				switch m.Kind {
				case "experiment", "assay", "sample", "readout", "instrument_profile", "reference", "workflow", "step":
					continue
				}
				if stepOwnedRefs[m.ID] {
					continue
				}
				if !hasGlobal {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						ui.Text("一、实验分组与关键材料总览").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					})
					hasGlobal = true
				}
				v.RenderModule(m.Kind, m.Schema, m.Data)
			}

			// Sequential Workflow Steps on the Same Continuous Sheet
			if len(steps) > 0 {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2)), style.Padding(t.Space(2), t.Space(0), t.Space(0), t.Space(0))).Children(func() {
					ui.Text("二、完整实验操作流程").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					inlineBadge(fmt.Sprintf("共 %d 步", len(steps)), components.BadgeNeutral)
				})
			}

			for idx, step := range steps {
				idx := idx
				step := step
				stepTitle := stripLeadingStepNumber(firstNonEmpty(textValue(step.Data, "title"), step.ID))
				execMode := firstNonEmpty(textValue(step.Data, "execution"), "executable")
				tps := strings.Join(stringList(step.Data, "timepoints"), " · ")

				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(3))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						inlineBadge(fmt.Sprintf("步骤 %02d", idx+1), components.BadgeAccent)
						ui.Text(stepTitle).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
						if tps != "" {
							inlineBadge(tps, components.BadgeNeutral)
						}
						if execMode == "organizational" {
							inlineBadge("组织分组", components.BadgeNeutral)
						}
					})
					StepBlockComposer(v, step)
				})
			}
		})
	})
}
