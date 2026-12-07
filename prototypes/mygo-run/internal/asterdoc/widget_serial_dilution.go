package asterdoc

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"
)

// serialDilutionVesselSpec chooses the appropriate wet-lab centrifuge tube sticker
// and vessel label based on the final solution volume per tube (UI-05).
func serialDilutionVesselSpec(finalVolUL float64) (labsticker.VesselID, string) {
	switch {
	case finalVolUL > 15000:
		return labsticker.VesselFalcon50, "50 mL 离心管"
	case finalVolUL > 10000:
		return labsticker.VesselFalcon15, "15 mL 离心管"
	case finalVolUL > 5000:
		return labsticker.VesselFalcon15, "10/15 mL 离心管"
	case finalVolUL > 1500:
		return labsticker.VesselFalcon15, "5/15 mL 离心管"
	default:
		return labsticker.VesselEP15, "1.5 mL EP 管"
	}
}

// renderSerialDilutionTubeSchematic renders a clean serial-dilution schematic supporting
// BOTH centrifuge tube strips AND 96-well multichannel pipetting strips (`vessel: "tube" | "plate96"`).
func (v *View) renderSerialDilutionTubeSchematic(tok theme.Tokens, moduleID string, data map[string]any, res CalcResult) {
	c := ui.Current()
	if res.Err != nil {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(friendlyCalcError(res.Err)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Warning))
		return
	}
	df, ok1 := numericValue(data["dilution_factor"])
	stepsF, ok2 := numericValue(data["steps_count"])
	if !ok1 || df <= 1 || !ok2 || stepsF < 1 {
		return
	}
	steps := int(stepsF)
	if steps > 12 {
		steps = 12
	}

	vpuVal, vpuUnit, qerr := quantityParts(data["volume_per_unit"])
	if qerr != nil || vpuVal <= 0 {
		vpuVal, vpuUnit = 1, "mL"
	}
	vpuUL := vpuVal
	switch vpuUnit {
	case "mL":
		vpuUL = vpuVal * 1000
	case "L":
		vpuUL = vpuVal * 1e6
	}
	vesselMode := ""
	if mod := findModuleByID(v.Doc, moduleID); mod != nil {
		vesselMode = strings.ToLower(strings.TrimSpace(moduleDirectiveValue(mod.Body, "vessel")))
	}
	if vesselMode == "" {
		vesselMode = strings.ToLower(strings.TrimSpace(textValue(data, "vessel")))
	}
	if vesselMode == "" && vpuUL > 0 && vpuUL <= 250 {
		vesselMode = "plate96"
	}
	if vesselMode != "plate96" {
		vesselMode = "tube"
	}

	var transferUL, diluentUL, finalVolUL float64
	if vpuUnit == "mL" || vpuUnit == "L" || vpuUL >= 100 {
		finalVolUL = vpuUL
		transferUL = vpuUL / df
		diluentUL = vpuUL - transferUL
	} else {
		transferUL = vpuUL
		diluentUL = vpuUL * (df - 1)
		finalVolUL = transferUL + diluentUL
	}
	vesselID, vesselLabel := serialDilutionVesselSpec(finalVolUL)
	if vesselMode == "plate96" {
		vesselLabel = "96 孔板排枪"
	}
	transferLabel := formatBenchVolUL(transferUL)
	diluentLabel := formatBenchVolUL(diluentUL)

	stockVal, stockUnit, stockErr := quantityParts(data["stock"])
	hasStock := stockErr == nil && stockVal > 0
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && !v.LabMode && v.Can(PermDocumentEdit)

	// 1. Clean single-line bench cue + subtle vessel badge + right-aligned 参数 Popover trigger
	// (vessel switcher lives cleanly inside 参数 Popover — zero redundant toggle bar clutter!).
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	cfgOpen := ui.Local(c.Root(), "sd-cfg:"+moduleID, func() bool { return false })
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		vesselModeName := "离心管"
		if vesselMode == "plate96" {
			vesselModeName = "96 孔板排枪"
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if editableDesign {
			// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			modeChip := ui.ButtonBase().Key("sd-mode-chip:"+moduleID).
				Style(s.Height(float32(tok.Spacing24)-2), s.Padding(0, float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center)).Label("切换稀释容器")
			theme.ApplyTactilePress(modeChip)
			modeChip.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(vesselModeName).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true))
			})
			// TODO(mygo 1.0): this handler changes *cfgOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			modeChip.OnClick(func() {
				*cfgOpen = !*cfgOpen
			})
		} else {
			components.Badge(vesselModeName)
		}

		benchCue := fmt.Sprintf("预加 %s 稀释液 · 逐级移取 %s 混匀转移", diluentLabel, transferLabel)
		if vesselMode == "plate96" {
			benchCue = fmt.Sprintf("每孔预加 %s 稀释液 · 排枪 %s 混匀逐列转移（末列弃 %s）", diluentLabel, transferLabel, transferLabel)
		}
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(benchCue).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
		ui.Spacer()

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if editableDesign {
			// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			paramBtn := ui.ButtonBase().Key("sd-param-btn:"+moduleID).
				Style(s.Height(float32(tok.Spacing24)), s.Padding(0, float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Align(s.Center)).Label("调整稀释参数")
			theme.ApplyTactilePress(paramBtn)
			hoverBg := s.Transparent
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if *cfgOpen || paramBtn.Hovered() {
				hoverBg = tok.Text.Alpha(0.05)
			}
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			paramBtn.Background(paramBtn.AnimateColor("sd-pbg", hoverBg, theme.MotionMicroFade))
			paramBtn.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.SlidersHorizontal()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(s.TextColor(tok.TextMuted))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("参数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
				})
			})
			paramBtn.OnClick(func() {
				*cfgOpen = !*cfgOpen
			})
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			components.Popover(c.Key("sd-pop:"+moduleID), paramBtn, cfgOpen, func(panel ui.Element) {
				panel.Width(float32(tok.Spacing48)*6.0).Padding(float32(tok.Spacing12)).
					Background(tok.Surface).Border(1, tok.Border).Radius(float32(tok.PanelRadius)).
					Gap(float32(tok.Spacing8)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("稀释参数").Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
					dfDraft := v.ensureWidgetDraft("sd:"+moduleID+":df", formatNumber(df))
					stDraft := v.ensureWidgetDraft("sd:"+moduleID+":steps", strconv.Itoa(steps))
					vDraft := v.ensureWidgetDraft("sd:"+moduleID+":vpu", formatNumber(finalVolUL))

					dfVal := df
					if parsed, err := strconv.ParseFloat(strings.TrimSpace(*dfDraft), 64); err == nil && parsed > 1 {
						dfVal = parsed
					}
					stepsVal := float64(steps)
					if parsed, err := strconv.Atoi(strings.TrimSpace(*stDraft)); err == nil && parsed >= 1 && parsed <= 12 {
						stepsVal = float64(parsed)
					}

					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(2)).Children(func() {
						for _, vm := range []struct {
							id    string
							label string
						}{
							{"tube", "离心管"},
							{"plate96", "96 孔板排枪"},
						} {
							vm := vm
							active := vesselMode == vm.id
							// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							vBtn := ui.ButtonBase().Key("sd-ves:"+moduleID+":"+vm.id).
								Style(s.Grow(1), s.Height(float32(tok.Spacing24)-2), s.Radius(float32(tok.ControlRadius)-1), s.Align(s.Center), s.Justify(s.Center)).Label(vm.label)
							theme.ApplyTactilePress(vBtn)
							targetBg, targetFg := s.Transparent, tok.TextMuted
							if active {
								targetBg, targetFg = tok.Surface, tok.Accent
							}
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							vBtn.Background(vBtn.AnimateColor("sdv-bg", targetBg, theme.MotionMicroFade))
							vBtn.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(targetFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(vm.label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(targetFg), s.SingleLine(true))
							})
							// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
							if vBtn.Clicked() && !active {
								patch := map[string]any{}
								if vm.id == "plate96" {
									*vDraft = "200"
									if finalVolUL >= 500 {
										patch["volume_per_unit"] = map[string]any{"value": 200, "unit": "uL"}
									}
								} else {
									*vDraft = "1000"
									if finalVolUL <= 250 {
										patch["volume_per_unit"] = map[string]any{"value": 1, "unit": "mL"}
									}
								}
								v.emitModuleDirectiveEdit(moduleID, "vessel", vm.id, patch)
							}
						}
					})

					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("倍比 D").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Width(float32(tok.Spacing48)*1.5))
						ui.Box().Style(s.Grow(1)).Children(func() {
							ni := components.NumberInput(&dfVal, 2, 1000, 1, components.NumberInputOptions{
								LeadingText: "×",
							}).Label("倍比 D")
							if ni.Changed() {
								*dfDraft = formatNumber(dfVal)
							}
						})
					})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("级数 (列/管)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Width(float32(tok.Spacing48)*1.5))
						ui.Box().Style(s.Grow(1)).Children(func() {
							ni := components.NumberInput(&stepsVal, 1, 12, 1, components.NumberInputOptions{
								LeadingText: "#",
							}).Label("级数")
							if ni.Changed() {
								*stDraft = strconv.Itoa(int(math.Round(stepsVal)))
							}
						})
					})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("终体积 (µL)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Width(float32(tok.Spacing48)*1.5))
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								components.TextBox(vDraft, components.TextBoxOptions{}).Placeholder("200")
							})
							scrubVol := finalVolUL
							if parsed, err := strconv.ParseFloat(strings.TrimSpace(*vDraft), 64); err == nil && parsed > 0 {
								scrubVol = parsed
							}
							sc := kit.ScrubNumber("sd-vol-scrub:"+moduleID, tok, &scrubVol, kit.ScrubOptions{
								Label: "拖拽微调", Unit: "µL", Min: 10, Max: 50000, Step: 10, Decimals: 0, Width: float32(tok.Spacing48) * 3.0,
							})
							if sc.Changed {
								*vDraft = formatNumber(scrubVol)
							}
							if sc.Committed {
								v.emitModuleDirectiveEdit(moduleID, "", "", map[string]any{
									"volume_per_unit": map[string]any{"value": scrubVol, "unit": "uL"},
								})
							}
						})
					})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing4))).Children(func() {
						if components.Button("96孔板 180+20 µL", components.ButtonGhost).Clicked() {
							*dfDraft = "10"
							*vDraft = "200"
							v.emitModuleDirectiveEdit(moduleID, "vessel", "plate96", map[string]any{
								"dilution_factor": 10,
								"volume_per_unit": map[string]any{"value": 200, "unit": "uL"},
							})
							*cfgOpen = false
						}
						if components.Button("EP管 900+100 µL", components.ButtonGhost).Clicked() {
							*dfDraft = "10"
							*vDraft = "1000"
							v.emitModuleDirectiveEdit(moduleID, "vessel", "tube", map[string]any{
								"dilution_factor": 10,
								"volume_per_unit": map[string]any{"value": 1, "unit": "mL"},
							})
							*cfgOpen = false
						}
					})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(float32(tok.Spacing8))).Children(func() {
						if components.Button("应用", components.ButtonPrimary).Clicked() {
							patch := map[string]any{}
							if ndf, err := strconv.ParseFloat(strings.TrimSpace(*dfDraft), 64); err == nil && ndf > 1 {
								patch["dilution_factor"] = ndf
							}
							if nst, err := strconv.Atoi(strings.TrimSpace(*stDraft)); err == nil && nst >= 1 && nst <= 12 {
								patch["steps_count"] = nst
							}
							if nvol, err := strconv.ParseFloat(strings.TrimSpace(*vDraft), 64); err == nil && nvol > 0 {
								patch["volume_per_unit"] = map[string]any{"value": nvol, "unit": "uL"}
							}
							if len(patch) > 0 {
								v.emitAnyModuleEdit(moduleID, patch)
							}
							*cfgOpen = false
						}
					})
				})
			})
		}
	})

	if vesselMode == "plate96" {
		v.renderSerialDilutionPlate96Strip(tok, moduleID, df, steps, diluentLabel, transferLabel, hasStock, stockVal, stockUnit)
		return
	}

	// 2a. Horizontal tube rack reusing labsticker vessel art + overhead transfer arrows
	ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill)).Key("serial-rack-" + moduleID).Children(func() {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(float32(tok.Spacing8), float32(tok.Spacing4)), s.Align(s.End), s.Gap(0)).Children(func() {
			if hasStock {
				renderMicroTubeNode(tok, vesselID, vesselLabel, "原液", "Stock", stockVal, stockUnit, true)
				renderTransferArrowBridge(tok, transferLabel)
			}
			factor := 1.0
			for i := 1; i <= steps; i++ {
				factor *= df
				var dilExpr string
				if math.Abs(df-10) < 1e-6 {
					dilExpr = fmt.Sprintf("10^{-%d}", i)
				} else {
					dilExpr = "1:" + formatSciCompactText(factor)
				}
				concVal := 0.0
				if hasStock {
					concVal = stockVal / factor
				}
				renderMicroTubeNode(tok, vesselID, vesselLabel, fmt.Sprintf("T%d", i), dilExpr, concVal, stockUnit, false)
				if i < steps {
					renderTransferArrowBridge(tok, transferLabel)
				}
			}
		})
	})
}

func toUnicodeSuperExp(exp int) string {
	supDigits := map[rune]rune{
		'0': '⁰', '1': '¹', '2': '²', '3': '³', '4': '⁴',
		'5': '⁵', '6': '⁶', '7': '⁷', '8': '⁸', '9': '⁹', '-': '⁻', '+': '⁺',
	}
	raw := strconv.Itoa(exp)
	var b strings.Builder
	for _, r := range raw {
		if sr, ok := supDigits[r]; ok {
			b.WriteRune(sr)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (v *View) serialDilutionGroupRows() []string {
	var names []string
	if v != nil && v.Doc != nil {
		for _, m := range v.Doc.Modules {
			if m.Kind == "group_table" {
				if rows, ok := m.Data["rows"].([]any); ok {
					for _, raw := range rows {
						if rowMap, ok := raw.(map[string]any); ok {
							nm := firstNonEmpty(textValue(rowMap, "name"), textValue(rowMap, "label"), textValue(rowMap, "id"))
							if nm != "" {
								names = append(names, nm)
							}
						}
						if len(names) >= 8 {
							break
						}
					}
				}
				if len(names) > 0 {
					break
				}
			}
		}
	}
	if len(names) == 0 {
		return []string{"复孔 A", "复孔 B", "复孔 C"}
	}
	return names
}

func (v *View) renderSerialDilutionPlate96Strip(tok theme.Tokens, moduleID string, df float64, steps int, diluentLabel, transferLabel string, hasStock bool, stockVal float64, stockUnit string) {
	rowGroups := v.serialDilutionGroupRows()
	activeRows := len(rowGroups)
	if activeRows < 1 {
		activeRows = 3
	}
	if activeRows > 8 {
		activeRows = 8
	}

	type colMeta struct {
		colIdx int
		header string
		alpha  float32
	}
	var colSpecs []colMeta
	colIdx := 0
	if hasStock {
		colSpecs = append(colSpecs, colMeta{colIdx: colIdx, header: "原液", alpha: 0.92})
		colIdx++
	}
	factor := 1.0
	totalCols := steps
	if hasStock {
		totalCols++
	}
	if totalCols > 12 {
		totalCols = 12
	}
	for i := 1; i <= steps && colIdx < 12; i++ {
		factor *= df
		hdr := "1:" + formatSciCompactText(factor)
		if math.Abs(df-10) < 1e-6 {
			hdr = "10" + toUnicodeSuperExp(-i)
		}
		alpha := float32(0.85)
		if totalCols > 1 {
			alpha = 0.94 - (float32(colIdx)/float32(totalCols-1))*0.74
		}
		if alpha < 0.20 {
			alpha = 0.20
		}
		colSpecs = append(colSpecs, colMeta{colIdx: colIdx, header: hdr, alpha: alpha})
		colIdx++
	}

	wells := make(map[string]plateui.WellState, len(colSpecs)*activeRows)
	groupIndex := make(map[string]int, activeRows)
	groupLabels := make(map[string]string, activeRows)
	dilCols := make([]plateui.DilutionColumn, 0, len(colSpecs))

	for r, gName := range rowGroups {
		if r >= activeRows {
			break
		}
		groupIndex[gName] = r
		groupLabels[gName] = gName
	}

	for _, cs := range colSpecs {
		dilCols = append(dilCols, plateui.DilutionColumn{
			ColIndex: cs.colIdx,
			Header:   cs.header,
			Alpha:    cs.alpha,
		})
		for r := 0; r < activeRows; r++ {
			id := fmt.Sprintf("%c%d", 'A'+r, cs.colIdx+1)
			gName := rowGroups[r]
			wells[id] = plateui.WellState{
				Group:     gName,
				Replicate: r + 1,
				Factors:   map[string]string{"稀释度": cs.header},
			}
		}
	}

	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("serial-p96-"+moduleID).Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
		ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill)).Children(func() {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated.Alpha(0.55)), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle)).Children(func() {
				plateui.View(plateui.Props{
					Wells:       wells,
					Rows:        8,
					Cols:        12,
					Topology:    "plate",
					ColorBy:     "group",
					GroupIndex:  groupIndex,
					GroupLabels: groupLabels,
					HideFooter:  true,
					Zoom:        1.0,
					DilutionFlow: &plateui.DilutionOverlay{
						Columns:       dilCols,
						TransferLabel: transferLabel,
						ActiveRows:    activeRows,
					},
				})
			})
		})
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("8×12 标准 96 孔板 · 第 1–%d 列逐级移液 · 每孔预加 %s 稀释液 · 逐列移取 %s · 复孔行 A–%c",
			len(colSpecs), diluentLabel, transferLabel, rune('A'+activeRows-1)).
			Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
	})
}

func renderTransferArrowBridge(tok theme.Tokens, transferLabel string) {
	// TODO(mygo 1.0): .Width(float32(tok.Spacing48) + float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing48) + float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(float32(tok.Spacing48)+float32(tok.Spacing4)), s.Align(s.Center), s.Padding(0, 0, float32(tok.Spacing48)+float32(tok.Spacing12), 0), s.Gap(2)).Children(func() {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.30)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.AccentSoftBg), s.BorderWidth(1), s.BorderColor(tok.Accent.Alpha(0.30))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(transferLabel).Style(s.FontSize(float32(tok.TextMeta)-1), s.FontWeight(s.Bold), s.TextColor(tok.Accent), s.FontFeatures("tnum"), s.SingleLine(true), s.NoShrink(true))
		})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, float32(tok.Spacing4)*0.5), s.Gap(0)).Children(func() {
			// TODO(mygo 1.0): .Background(tok.Accent.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Grow(1), s.Height(2), s.Background(tok.Accent.Alpha(0.75)))
			// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.ChevronRight()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(s.TextColor(tok.Accent))
		})
	})
}

func renderMicroTubeNode(tok theme.Tokens, vesselID labsticker.VesselID, vesselLabel, code, dilExpr string, concVal float64, concUnit string, isStock bool) {
	// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.42) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(float32(tok.Spacing48)*1.42), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
		// Tube dilution header with native raised exponent (e.g. 10^-1)
		if isStock {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(code).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Accent), s.SingleLine(true))
		} else {
			renderNativeScriptRow(tok, dilExpr, float32(tok.TextMeta), tok.Text, false, true)
		}

		// Reuse Pantry's authentic labsticker vessel illustration (UI-05)
		labsticker.RenderSticker(vesselID, nil, labsticker.StickerOptions{
			TargetHeightDIP: 56,
			BorderDIP:       2.5,
		})

		// Tube index & concentration readout (scientific notation >= 1000 per UI-05)
		if isStock {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(vesselLabel).Style(s.FontSize(float32(tok.TextMeta)-1), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
		} else {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(code).Style(s.FontSize(float32(tok.TextMeta)-1), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted), s.SingleLine(true))
		}
		if concVal > 0 {
			renderSciNumber(tok, concVal, "", float32(tok.TextMeta)-1, tok.Accent, true)
			if concUnit != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(DisplayUnit(concUnit)).Style(s.FontSize(float32(tok.TextMeta)-2), s.TextColor(tok.TextMuted), s.SingleLine(true))
			}
		}
	})
}

func formatBenchVolUL(ul float64) string {
	if ul >= 1000 {
		return fmt.Sprintf("%s mL", formatNumber(round4(ul/1000)))
	}
	return fmt.Sprintf("%s µL", formatNumber(round4(ul)))
}
