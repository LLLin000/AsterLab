package asterdoc

import (
	"fmt"
	"math"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// TimelineNode represents one timer-backed experimental phase in relative document order.
type TimelineNode struct {
	ID             string
	StepID         string
	StepTitle      string
	Title          string
	Anchor         string
	StartOffsetMin float64
	EndOffsetMin   float64
	DurationMin    float64
	ParallelBranch bool
	Status         string
}

// SolvedTimeSlot projects a TimelineNode onto a concrete D0..DN wall-clock schedule.
type SolvedTimeSlot struct {
	Node       TimelineNode
	StartDay   int
	StartClock string
	EndDay     int
	EndClock   string
	StartNight bool
	EndNight   bool
}

func isBranchRootTitle(title string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	return strings.Contains(title, "支路") ||
		strings.Contains(t, "branch") ||
		strings.Contains(t, "parallel")
}

func rootStepOfOffset(stepTree *StepTree, off int) *StepNode {
	if stepTree == nil {
		return nil
	}
	sn := StepOwnerAtOffset(stepTree, off)
	for sn != nil && sn.ParentID != "" {
		sn = stepTree.ByID[sn.ParentID]
	}
	return sn
}

func durationMinutesFromQuantity(q any) (float64, bool) {
	qm, ok := q.(map[string]any)
	if !ok || qm == nil {
		return 0, false
	}
	v, ok := numericValue(qm["value"])
	if !ok || v <= 0 {
		return 0, false
	}
	u := strings.ToLower(strings.TrimSpace(textValue(qm, "unit")))
	switch u {
	case "s", "sec":
		return v / 60.0, true
	case "min", "m":
		return v, true
	case "h", "hr":
		return v * 60.0, true
	case "d":
		return v * 24.0 * 60.0, true
	default:
		return 0, false
	}
}

// buildRelativeTimeline deterministically projects timer@1 modules onto a relative
// minute axis. Parallelism is inferred ONLY when owning root steps explicitly declare
// a branch ("支路"/"Branch"/"Parallel") or when timers share an explicit anchor+offset.
func buildRelativeTimeline(doc *Document, stepTree *StepTree) []TimelineNode {
	if doc == nil {
		return nil
	}
	flatMods, offsets := flattenModulesWithOffsets(doc.Modules)
	anchorOffsets := map[string]float64{}
	var curOffset float64
	var lastBranchRootID string
	var branchBaseOffset float64
	var nodes []TimelineNode

	for idx, m := range flatMods {
		if m.Kind != "timer" {
			continue
		}
		durMin, ok := durationMinutesFromQuantity(m.Data["duration"])
		if !ok {
			continue
		}
		off := 0
		if idx < len(offsets) {
			off = offsets[idx]
		}
		var stepID, stepTitle, rootID, rootTitle string
		if stepTree != nil {
			if sn := StepOwnerAtOffset(stepTree, off); sn != nil {
				stepID = sn.ID
				stepTitle = sn.Title
			}
			if root := rootStepOfOffset(stepTree, off); root != nil {
				rootID = root.ID
				rootTitle = root.Title
				if root.Anchor != "" {
					if _, seen := anchorOffsets[root.Anchor]; !seen {
						anchorOffsets[root.Anchor] = curOffset
					}
				}
			}
		}

		anchor := strings.TrimSpace(strings.TrimPrefix(textValue(m.Data, "anchor"), "#"))
		offsetMin := 0.0
		if oMin, okO := durationMinutesFromQuantity(m.Data["offset"]); okO {
			offsetMin = oMin
		}

		startMin := curOffset
		parallel := false
		if anchor != "" {
			if base, okA := anchorOffsets[anchor]; okA {
				startMin = base + offsetMin
				if startMin < curOffset {
					parallel = true
				}
			}
		} else if rootID != "" && isBranchRootTitle(rootTitle) {
			if lastBranchRootID == "" {
				branchBaseOffset = curOffset
				lastBranchRootID = rootID
			} else if lastBranchRootID != rootID {
				startMin = branchBaseOffset
				parallel = true
				lastBranchRootID = rootID
			}
		} else {
			lastBranchRootID = ""
		}

		endMin := startMin + durMin
		if endMin > curOffset {
			curOffset = endMin
		}
		nodes = append(nodes, TimelineNode{
			ID:             m.ID,
			StepID:         stepID,
			StepTitle:      stepTitle,
			Title:          firstNonEmpty(textValue(m.Data, "title"), m.ID),
			Anchor:         anchor,
			StartOffsetMin: startMin,
			EndOffsetMin:   endMin,
			DurationMin:    durMin,
			ParallelBranch: parallel,
			Status:         firstNonEmpty(strings.ToLower(textValue(m.Data, "status")), "idle"),
		})
	}
	return nodes
}

func flattenModulesWithOffsets(mods []Module) ([]Module, []int) {
	var out []Module
	var offs []int
	for _, m := range mods {
		if m.Kind == "step" {
			for _, bm := range mapSlice(m.Data["blocks"]) {
				k := textValue(bm, "kind")
				id := textValue(bm, "id")
				if k != "" {
					out = append(out, Module{Kind: k, ID: id, Data: bm, Start: m.Start})
					offs = append(offs, m.Start)
				}
			}
			continue
		}
		out = append(out, m)
		offs = append(offs, m.Start)
	}
	return out, offs
}

func isNightMinute(minOfDay int) bool {
	m := ((minOfDay % 1440) + 1440) % 1440
	return m >= 23*60 || m < 7*60
}

func formatClockOnly(minOfDay int) string {
	m := ((minOfDay % 1440) + 1440) % 1440
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

func formatDayClock(totalMin float64) (day int, clock string, night bool) {
	rounded := int(math.Round(totalMin))
	day = rounded / 1440
	rem := rounded % 1440
	if rem < 0 {
		rem += 1440
		day--
	}
	return day, fmt.Sprintf("%02d:%02d", rem/60, rem%60), isNightMinute(rem)
}

func solveTimelineFromAnchor(nodes []TimelineNode, pinIdx int, pinIsEnd bool, targetMinOfDay int) (startMinOfDay int, slots []SolvedTimeSlot, nightHits int) {
	anchorOffset := 0.0
	if pinIdx >= 0 && pinIdx < len(nodes) {
		if pinIsEnd {
			anchorOffset = nodes[pinIdx].EndOffsetMin
		} else {
			anchorOffset = nodes[pinIdx].StartOffsetMin
		}
	}
	rawStart := float64(targetMinOfDay) - anchorOffset
	startMod := ((int(math.Round(rawStart)) % 1440) + 1440) % 1440
	base := float64(startMod)

	seenNightTouch := map[string]bool{}
	slots = make([]SolvedTimeSlot, 0, len(nodes))
	for _, n := range nodes {
		sd, sc, sn := formatDayClock(base + n.StartOffsetMin)
		ed, ec, en := formatDayClock(base + n.EndOffsetMin)
		slots = append(slots, SolvedTimeSlot{
			Node:       n,
			StartDay:   sd,
			StartClock: sc,
			EndDay:     ed,
			EndClock:   ec,
			StartNight: sn,
			EndNight:   en,
		})
		if sn {
			k := fmt.Sprintf("D%d-%s", sd, sc)
			if !seenNightTouch[k] {
				seenNightTouch[k] = true
				nightHits++
			}
		}
		if en {
			k := fmt.Sprintf("D%d-%s", ed, ec)
			if !seenNightTouch[k] {
				seenNightTouch[k] = true
				nightHits++
			}
		}
	}
	return startMod, slots, nightHits
}

func suggestDaytimeStartMinute(nodes []TimelineNode) (bestStartMin int, minNightHits int) {
	bestStartMin = 9 * 60
	_, _, minNightHits = solveTimelineFromAnchor(nodes, -1, false, bestStartMin)
	for cand := 8 * 60; cand <= 18*60; cand += 30 {
		_, _, hits := solveTimelineFromAnchor(nodes, -1, false, cand)
		if hits < minNightHits || (hits == minNightHits && math.Abs(float64(cand-9*60)) < math.Abs(float64(bestStartMin-9*60))) {
			minNightHits = hits
			bestStartMin = cand
		}
	}
	return bestStartMin, minNightHits
}

func (v *View) renderRelativeTimelinePanel(tok theme.Tokens, stepTree *StepTree, nodes []TimelineNode) {
	if !v.timelinePinInit {
		v.timelinePinIdx = -1
		v.timelineTargetMin = 9 * 60
		v.timelinePinInit = true
	}
	pinIdx := v.timelinePinIdx
	if pinIdx >= len(nodes) {
		pinIdx = -1
	}
	pinIsEnd := pinIdx >= 0
	startMod, slots, nightHits := solveTimelineFromAnchor(nodes, pinIdx, pinIsEnd, v.timelineTargetMin)

	ui.Column().Key("relative-timeline-panel").Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(float32(tok.Spacing8))).Children(func() {
		// 1. Header
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Icon(lucide.Clock()).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.Accent))
			ui.Text("相对时间轴 · 倒推排班").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true))

			if nightHits == 0 {
				ui.Row().Style(s.Padding(0, float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Success.Alpha(0.45)), s.Align(s.Center)).Children(func() {
					ui.Text("0 夜间操作").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Success), s.FontFeatures("tnum"), s.SingleLine(true))
				})
			} else {
				ui.Row().Style(s.Padding(0, float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.WarningBg), s.BorderWidth(1), s.BorderColor(tok.Warning.Alpha(0.45)), s.Align(s.Center)).Children(func() {
					ui.Textf("%d 处夜间操作", nightHits).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.WarningText), s.FontFeatures("tnum"), s.SingleLine(true))
				})
			}

			if !v.MobileCompact {
				ui.Spacer()
			}
			components.Button("智能避夜", components.ButtonGhost).OnClick(func() {
				best, _ := suggestDaytimeStartMinute(nodes)
				v.timelinePinIdx = -1
				v.timelineTargetMin = best
				v.invalidate()
			})
			compactIconButton(lucide.X(), "收起时间轴", components.ButtonGhost).OnClick(func() {
				v.timelineOpen = false
				v.invalidate()
			})
		})

		// 2. Backwards Solver Anchor + Time Controls
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			pinSig := ui.NewSignal(fmt.Sprintf("%d", pinIdx))
			sel := ui.SelectBase(pinSig)
			sel.Trigger.Key("tl-pin-sel")
			StyleSelectQuiet(tok, sel)
			anchorLabel := "开始时间 (D0)"
			if pinIdx >= 0 && pinIdx < len(nodes) {
				anchorLabel = nodes[pinIdx].Title + " 结束"
			}
			sel.Trigger.Children(func() {
				ui.Text(anchorLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"))
				renderSelectChevron(tok, sel)
			})
			sel.Popup(func(panel ui.Element) {
				StyleSelectPopupPanel(tok, panel)
				curPin := pinSig.Peek()
				d0Item := sel.Item("-1")
				StyleSelectOptionItem(tok, d0Item, curPin == "-1")
				d0Item.Children(func() {
					ui.Text("开始时间 (D0)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
				})
				for i, n := range nodes {
					i, n := i, n
					val := fmt.Sprintf("%d", i)
					item := sel.Item(val)
					StyleSelectOptionItem(tok, item, curPin == val)
					item.Children(func() {
						ui.Text(n.Title+" 结束").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
					})
				}
			})
			ui.Watch(pinSig.Get, func(next, _ string) {
				var nextIdx int
				if _, err := fmt.Sscanf(next, "%d", &nextIdx); err == nil && nextIdx != v.timelinePinIdx {
					v.timelinePinIdx = nextIdx
					v.invalidate()
				}
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				components.Button("-1h", components.ButtonGhost).OnClick(func() {
					v.timelineTargetMin = ((v.timelineTargetMin - 60) + 1440) % 1440
					v.invalidate()
				})
				ui.Row().Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border)).Children(func() {
					ui.Text(formatClockOnly(v.timelineTargetMin)).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"), s.SingleLine(true))
				})
				components.Button("+1h", components.ButtonGhost).OnClick(func() {
					v.timelineTargetMin = (v.timelineTargetMin + 60) % 1440
					v.invalidate()
				})
			})

			for _, preset := range []struct {
				label string
				min   int
			}{
				{"09:00", 9 * 60},
				{"14:00", 14 * 60},
				{"18:00", 18 * 60},
			} {
				preset := preset
				components.Button(preset.label, components.ButtonGhost).OnClick(func() {
					v.timelineTargetMin = preset.min
					v.invalidate()
				})
			}

			if pinIdx >= 0 {
				ui.Textf("→ 建议 D0 %s 启动", formatClockOnly(startMod)).
					Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Accent), s.FontFeatures("tnum"), s.SingleLine(true))
			}
		})

		// 3. Projected Timeline Slots
		ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
			for idx, slot := range slots {
				slot := slot
				if idx > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.Border.Alpha(0.4)))
				}
				rowBtn := ui.ButtonBase().Key(fmt.Sprintf("tl-slot:%d:%s", idx, slot.Node.ID)).
					Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Hover(s.Background(tok.Elevated))).
					Label(slot.Node.Title)
				rowBtn.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						if slot.Node.ParallelBranch {
							ui.Row().Style(s.Padding(0, float32(tok.Spacing4)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.AccentSoftBg)).Children(func() {
								ui.Text("支路").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Accent), s.SingleLine(true))
							})
						}
						ui.Text(slot.Node.Title).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(float32(tok.Spacing48)*2.5))
						ui.Text(formatOverviewDuration(slot.Node.DurationMin)).
							Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"), s.NoShrink(true))
						ui.Textf("D%d %s → D%d %s", slot.StartDay, slot.StartClock, slot.EndDay, slot.EndClock).
							Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text), s.FontFeatures("tnum"), s.NoShrink(true))
						if slot.StartNight || slot.EndNight {
							ui.Row().Style(s.Padding(0, float32(tok.Spacing4)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.WarningBg)).Children(func() {
								ui.Text("夜间").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.WarningText), s.SingleLine(true))
							})
						}
					})
				})
				rowBtn.OnClick(func() {
					if slot.Node.StepID != "" && stepTree != nil {
						expandStepPath(v, stepTree, slot.Node.StepID)
					}
					v.ScrollToModuleID = slot.Node.ID
					v.invalidate()
				})
			}
		})
	})
}
