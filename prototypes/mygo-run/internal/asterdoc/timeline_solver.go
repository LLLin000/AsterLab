package asterdoc

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

// TimelineNode represents one timer-backed experimental phase or schedule_calendar
// milestone in relative document order.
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
	DayOffset      int
	HasExplicitDay bool
	IsWait         bool
	IsMilestone    bool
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

func parseClockHHMM(raw string) (hour, min int, ok bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	h, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

// buildRelativeTimeline deterministically projects timer@1 modules and schedule_calendar
// campaigns onto a relative minute axis. Explicit step DayOffset jumps forward instead of
// falsely chaining a later-day timer onto D0. Parallelism is inferred ONLY when owning
// root steps explicitly declare a branch ("支路"/"Branch"/"Parallel") or share an anchor.
func buildRelativeTimeline(doc *Document, stepTree *StepTree) []TimelineNode {
	if doc == nil {
		return nil
	}
	flatMods, offsets, parentStepIDs := flattenModulesWithMeta(doc.Modules)
	anchorOffsets := map[string]float64{}
	stepDayCursor := map[int]float64{}
	lastStepIDByDay := map[int]string{}
	var curOffset float64
	var lastBranchRootID string
	var branchBaseOffset float64
	var nodes []TimelineNode

	for idx, m := range flatMods {
		if m.Kind != "timer" {
			continue
		}
		off := 0
		if idx < len(offsets) {
			off = offsets[idx]
		}
		pStepID := ""
		if idx < len(parentStepIDs) {
			pStepID = parentStepIDs[idx]
		}
		var stepID, stepTitle, rootID, rootTitle string
		var sn, root *StepNode
		if stepTree != nil {
			if pStepID != "" {
				sn = stepTree.ByID[pStepID]
			}
			if sn == nil {
				sn = StepOwnerAtOffset(stepTree, off)
			}
			if sn != nil {
				stepID = sn.ID
				stepTitle = sn.Title
				root = sn
				for root.ParentID != "" {
					if par := stepTree.ByID[root.ParentID]; par != nil {
						root = par
					} else {
						break
					}
				}
			}
			if root == nil {
				root = rootStepOfOffset(stepTree, off)
			}
			if root != nil {
				rootID = root.ID
				rootTitle = root.Title
				if root.Anchor != "" {
					if _, seen := anchorOffsets[root.Anchor]; !seen {
						anchorOffsets[root.Anchor] = curOffset
					}
				}
			}
		}

		// Multi-day schedule_calendar campaigns produce real milestone nodes at their exact day/clock
		// (expanding explicit recurrence_days up to TotalDays without guessing).
		if coreasterdoc.IsScheduleCalendarTimer(m.Data) {
			if cal, ok := coreasterdoc.ParseScheduleCalendarFromTimer(m.Data); ok && len(cal.Events) > 0 {
				for _, ev := range cal.Events {
					hh, mm := 9, 0
					if ph, pm, okC := parseClockHHMM(ev.TimeOfDay); okC {
						hh, mm = ph, pm
					}
					clockOffsetFrom9AM := float64(hh*60 + mm - 9*60)
					durMin := float64(ev.DurationMin)
					if durMin <= 0 {
						durMin = 30
					}
					days := []int{ev.DayOffset}
					if ev.RecurrenceDays > 0 && cal.TotalDays > ev.DayOffset {
						for d := ev.DayOffset + ev.RecurrenceDays; d <= cal.TotalDays; d += ev.RecurrenceDays {
							days = append(days, d)
						}
					}
					for _, d := range days {
						startMin := float64(d)*1440.0 + clockOffsetFrom9AM
						endMin := startMin + durMin
						evTitle := firstNonEmpty(ev.Name, ev.ID, m.ID)
						if len(days) > 1 {
							evTitle = fmt.Sprintf("D%d · %s", d, evTitle)
						}
						isEvWait := strings.EqualFold(ev.Action, "wait") ||
							strings.EqualFold(ev.EventKind, "wait") ||
							strings.EqualFold(ev.EventKind, "incubation")
						nodes = append(nodes, TimelineNode{
							ID:             m.ID,
							StepID:         stepID,
							StepTitle:      stepTitle,
							Title:          evTitle,
							StartOffsetMin: startMin,
							EndOffsetMin:   endMin,
							DurationMin:    durMin,
							IsWait:         isEvWait,
							Status:         firstNonEmpty(strings.ToLower(ev.Status), "planned"),
							DayOffset:      d,
							HasExplicitDay: true,
							IsMilestone:    !isEvWait,
						})
					}
				}
				lastBranchRootID = ""
				continue
			}
		}

		durMin, ok := durationMinutesFromQuantity(m.Data["duration"])
		if !ok {
			continue
		}

		mode := strings.ToLower(strings.TrimSpace(textValue(m.Data, "mode")))
		action := strings.ToLower(strings.TrimSpace(textValue(m.Data, "action")))
		isWait := action == "wait" || mode == "window" || (sn != nil && sn.ActionKind == ActionWait)

		hasExplicitDay := false
		stepDayOffset := 0
		if sn != nil && sn.DayOffset != nil {
			stepDayOffset = *sn.DayOffset
			hasExplicitDay = true
		} else if root != nil && root.DayOffset != nil {
			stepDayOffset = *root.DayOffset
			hasExplicitDay = true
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
		} else if hasExplicitDay {
			dayBase := float64(stepDayOffset) * 1440.0
			fixedHHMM := ""
			if sn != nil && sn.FixedTimeHHMM != "" {
				fixedHHMM = sn.FixedTimeHHMM
			} else if root != nil && root.FixedTimeHHMM != "" {
				fixedHHMM = root.FixedTimeHHMM
			}
			hasFixedClock := false
			fixedBase := dayBase
			if ph, pm, okC := parseClockHHMM(fixedHHMM); okC {
				fixedBase = dayBase + float64(ph*60+pm-9*60)
				hasFixedClock = true
			}
			prevStepOnDay := lastStepIDByDay[stepDayOffset]
			if hasFixedClock && prevStepOnDay != stepID {
				startMin = fixedBase
			} else if prev, okD := stepDayCursor[stepDayOffset]; okD && prev > fixedBase {
				startMin = prev
			} else {
				startMin = fixedBase
			}
			lastStepIDByDay[stepDayOffset] = stepID
			lastBranchRootID = ""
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
		if hasExplicitDay {
			if !isWait {
				stepDayCursor[stepDayOffset] = endMin
			} else if _, exists := stepDayCursor[stepDayOffset]; !exists {
				stepDayCursor[stepDayOffset] = startMin
			}
		}
		if endMin > curOffset {
			curOffset = endMin
		}
		nodeDay := int(math.Floor(startMin / 1440.0))
		if nodeDay < 0 {
			nodeDay = 0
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
			DayOffset:      nodeDay,
			HasExplicitDay: hasExplicitDay,
			IsWait:         isWait,
		})
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].StartOffsetMin != nodes[j].StartOffsetMin {
			return nodes[i].StartOffsetMin < nodes[j].StartOffsetMin
		}
		if nodes[i].IsMilestone != nodes[j].IsMilestone {
			return nodes[i].IsMilestone
		}
		return nodes[i].EndOffsetMin < nodes[j].EndOffsetMin
	})
	return nodes
}

func flattenModulesWithMeta(mods []Module) ([]Module, []int, []string) {
	var out []Module
	var offs []int
	var parentIDs []string
	for _, m := range mods {
		if m.Kind == "step" {
			for _, bm := range mapSlice(m.Data["blocks"]) {
				k := textValue(bm, "kind")
				id := textValue(bm, "id")
				if k != "" {
					out = append(out, Module{Kind: k, ID: id, Data: bm, Start: m.Start})
					offs = append(offs, m.Start)
					parentIDs = append(parentIDs, m.ID)
				}
			}
			continue
		}
		out = append(out, m)
		offs = append(offs, m.Start)
		parentIDs = append(parentIDs, "")
	}
	return out, offs, parentIDs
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

func clockStrToMinutes(clock string) int {
	h, m, ok := parseClockHHMM(clock)
	if !ok {
		return 0
	}
	return h*60 + m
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
		if n.IsWait {
			// Passive waits (e.g. overnight 4°C fixation / 37°C incubation) do not require bench staffing.
			sn = false
			en = false
		}
		slots = append(slots, SolvedTimeSlot{
			Node:       n,
			StartDay:   sd,
			StartClock: sc,
			EndDay:     ed,
			EndClock:   ec,
			StartNight: sn,
			EndNight:   en,
		})
		if n.IsWait {
			continue
		}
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

func stripDayPrefix(title, prefix string) string {
	t := strings.TrimSpace(title)
	if t == "" || prefix == "" || len(t) < len(prefix) {
		return t
	}
	if !strings.EqualFold(t[:len(prefix)], prefix) {
		return t
	}
	rest := t[len(prefix):]
	if rest == "" {
		return ""
	}
	switch rest[0] {
	case ' ', '\t', ':', '-', '_', '.', '/':
		return strings.TrimLeft(rest, " \t:-_./·")
	}
	if strings.HasPrefix(rest, "·") || strings.HasPrefix(rest, "：") || strings.HasPrefix(rest, "—") {
		return strings.TrimSpace(strings.TrimLeft(rest, "·：— \t"))
	}
	return t
}

func timelineChipLabel(slot SolvedTimeSlot) string {
	title := strings.TrimSpace(slot.Node.Title)
	if slot.Node.IsMilestone {
		dayTag := fmt.Sprintf("D%d", slot.StartDay)
		clean := stripDayPrefix(title, dayTag)
		if clean == "" {
			clean = title
		}
		return fmt.Sprintf("%s · %s %s", dayTag, clean, slot.StartClock)
	}
	if slot.EndDay > slot.StartDay {
		return fmt.Sprintf("%s · D%d–D%d", title, slot.StartDay, slot.EndDay)
	}
	return fmt.Sprintf("%s · %s", title, slot.StartClock)
}

func maxSlotDay(slots []SolvedTimeSlot) int {
	maxD := 0
	for _, sl := range slots {
		if sl.StartDay > maxD {
			maxD = sl.StartDay
		}
		if sl.EndDay > maxD {
			maxD = sl.EndDay
		}
	}
	return maxD
}

func (v *View) jumpToTimelineSlot(stepTree *StepTree, slot SolvedTimeSlot) {
	if slot.Node.StepID != "" && stepTree != nil {
		expandStepPath(v, stepTree, slot.Node.StepID)
	}
	v.ScrollToModuleID = slot.Node.ID
	v.invalidate()
}

func (v *View) renderRelativeTimelinePanel(tok theme.Tokens, stepTree *StepTree, nodes []TimelineNode) {
	if !v.timelinePinInit {
		v.timelinePinIdx = -1
		v.timelineHoverIdx = -1
		v.timelineTargetMin = 9 * 60
		v.timelinePinInit = true
	}
	pinIdx := v.timelinePinIdx
	if pinIdx >= len(nodes) {
		pinIdx = -1
	}
	if v.timelineHoverIdx >= len(nodes) {
		v.timelineHoverIdx = -1
	}
	pinIsEnd := pinIdx >= 0
	startMod, slots, nightHits := solveTimelineFromAnchor(nodes, pinIdx, pinIsEnd, v.timelineTargetMin)
	maxDay := maxSlotDay(slots)

	ui.Column().Key("relative-timeline-panel").Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.Surface),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing12)),
	).Children(func() {
		// 1. Clean 1-Row Header
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			// Title
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
				ui.Icon(lucide.Clock()).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.Accent), s.NoShrink(true))
				ui.Text("时间轴").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.SingleLine(true))
			})

			if maxDay >= 2 {
				ui.Row().Key("tl-mode-toggle").Style(
					s.Align(s.Center),
					s.Padding(float32(tok.Spacing4)*0.5),
					s.Radius(float32(tok.PillRadius)),
					s.Background(tok.Elevated),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
					s.Gap(float32(tok.Spacing4)*0.5),
					s.NoShrink(true),
				).Children(func() {
					for _, opt := range []struct {
						key     string
						label   string
						force24 bool
					}{
						{"tl-mode-full", "全周期", false},
						{"tl-mode-24h", "24h", true},
					} {
						opt := opt
						act := v.timelineForce24h == opt.force24
						bg := s.Transparent
						fg := tok.TextMuted
						fw := s.Medium
						if act {
							bg = tok.Surface
							fg = tok.Text
							fw = s.Semibold
						}
						btn := ui.ButtonBase().Key(opt.key).Style(
							s.Height(float32(tok.Spacing20)),
							s.Padding(0, float32(tok.Spacing8)),
							s.Radius(float32(tok.PillRadius)),
							s.Background(bg),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.NoShrink(true),
							s.Hover(s.Background(tok.GhostHover)),
						).Label(opt.label)
						btn.Children(func() {
							ui.Text(opt.label).Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontWeight(fw),
								s.TextColor(fg),
								s.SingleLine(true),
							)
						})
						btn.OnClick(func() {
							if v.timelineForce24h != opt.force24 {
								v.timelineForce24h = opt.force24
								v.invalidate()
							}
						})
					}
				})
			}

			// Compact Anchor Stepper Pill: [◀] D0 09:00 [▶]
			ui.Row().Style(
				s.Align(s.Center),
				s.Padding(0, float32(tok.Spacing4)),
				s.Radius(float32(tok.PillRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Gap(float32(tok.Spacing4)),
				s.NoShrink(true),
			).Children(func() {
				prevBtn := ui.ButtonBase().Key("tl-step-prev").Style(
					s.Width(float32(tok.Spacing20)),
					s.Height(float32(tok.Spacing20)),
					s.Radius(float32(tok.PillRadius)),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Hover(s.Background(tok.GhostHover)),
				).Label("提前 30 分钟")
				prevBtn.Children(func() {
					ui.Icon(lucide.ChevronLeft()).Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.TextColor(tok.TextMuted))
				})
				prevBtn.OnClick(func() {
					v.timelineTargetMin = ((v.timelineTargetMin - 30) + 1440) % 1440
					v.invalidate()
				})

				clockLbl := "D0 " + formatClockOnly(v.timelineTargetMin)
				if pinIdx >= 0 && pinIdx < len(slots) {
					clockLbl = fmt.Sprintf("D%d %s", slots[pinIdx].EndDay, formatClockOnly(v.timelineTargetMin))
				}
				ui.Text(clockLbl).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.Text),
					s.FontFeatures("tnum"),
					s.SingleLine(true),
				)

				nextBtn := ui.ButtonBase().Key("tl-step-next").Style(
					s.Width(float32(tok.Spacing20)),
					s.Height(float32(tok.Spacing20)),
					s.Radius(float32(tok.PillRadius)),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Hover(s.Background(tok.GhostHover)),
				).Label("推迟 30 分钟")
				nextBtn.Children(func() {
					ui.Icon(lucide.ChevronRight()).Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.TextColor(tok.TextMuted))
				})
				nextBtn.OnClick(func() {
					v.timelineTargetMin = (v.timelineTargetMin + 30) % 1440
					v.invalidate()
				})
			})

			// Compact Anchor Selector Pill (reduces SelectBase ratchet via kit.PopoverMenuButton)
			anchorTriggerLbl := "D0 起"
			if pinIdx >= 0 && pinIdx < len(nodes) {
				anchorTriggerLbl = nodes[pinIdx].Title + " 止"
			}
			anchorBtn := ui.ButtonBase().Key("tl-pin-sel").Style(
				s.Height(float32(tok.Spacing24)),
				s.Padding(0, float32(tok.Spacing8)),
				s.Radius(float32(tok.PillRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Hover(s.Background(tok.GhostHover)),
				s.NoShrink(true),
			).Label("切换锚点")
			anchorBtn.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text(anchorTriggerLbl).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(tok.TextMuted),
						s.SingleLine(true),
						s.Ellipsis("…"),
						s.MaxWidth(float32(tok.Spacing48*2)),
					)
					ui.Icon(lucide.ChevronDown()).Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.TextColor(tok.TextMuted))
				})
			})
			kit.PopoverMenuButton(anchorBtn, func(m *ui.Menu) {
				m.Item("D0 起（正向推演）").OnClick(func() {
					v.timelinePinIdx = -1
					v.invalidate()
				})
				if len(nodes) > 0 {
					m.Separator()
				}
				for i, n := range nodes {
					i, n := i, n
					label := n.Title + " 止（倒推）"
					m.Item(label).OnClick(func() {
						v.timelinePinIdx = i
						v.invalidate()
					})
				}
			})

			if pinIdx >= 0 {
				ui.Textf("→ D0 %s", formatClockOnly(startMod)).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.TextColor(tok.Accent),
					s.FontFeatures("tnum"),
					s.SingleLine(true),
				)
			}

			if !v.MobileCompact {
				ui.Spacer()
			}

			// Night Status Geometric Dot
			dotCol := tok.Success
			statusCol := tok.SuccessText
			statusText := "0 夜间"
			if nightHits > 0 {
				dotCol = tok.Warning
				statusCol = tok.WarningText
				statusText = fmt.Sprintf("%d 夜间", nightHits)
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
				ui.Box().Style(
					s.Width(float32(tok.Spacing8)),
					s.Height(float32(tok.Spacing8)),
					s.Radius(float32(tok.PillRadius)),
					s.Background(dotCol),
				)
				ui.Text(statusText).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Medium),
					s.TextColor(statusCol),
					s.FontFeatures("tnum"),
					s.SingleLine(true),
				)
			})

			// Moon-Icon Smart Avoid-Night Pill
			avoidBg := tok.Elevated
			avoidBorder := tok.BorderSubtle
			avoidFg := tok.Text
			if nightHits > 0 {
				avoidBg = tok.AccentSoftBg
				avoidBorder = tok.Accent.Alpha(0.42)
				avoidFg = tok.Accent
			}
			avoidBtn := ui.ButtonBase().Key("tl-smart-avoid").Style(
				s.Height(float32(tok.Spacing24)),
				s.Padding(0, float32(tok.Spacing8)),
				s.Radius(float32(tok.PillRadius)),
				s.Background(avoidBg),
				s.BorderWidth(1),
				s.BorderColor(avoidBorder),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Hover(s.Background(tok.AccentSoftBg)),
				s.NoShrink(true),
			).Label("智能避夜")
			avoidBtn.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Icon(lucide.Moon()).Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.TextColor(avoidFg))
					ui.Text("智能避夜").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(avoidFg), s.SingleLine(true))
				})
			})
			avoidBtn.OnClick(func() {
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

		// 2. GPU-Drawn Geometric Timeline Visualization
		if maxDay >= 2 && !v.timelineForce24h {
			v.renderMultiDayMilestoneRuler(tok, stepTree, slots, maxDay, pinIdx)
		} else {
			v.renderDayNightRibbons(tok, stepTree, slots, maxDay, pinIdx)
		}

		// 3. Ultra-Clean Compact Phase Chips Row
		v.renderTimelinePhaseChips(tok, stepTree, slots, pinIdx)
	})
}

func (v *View) renderMultiDayMilestoneRuler(tok theme.Tokens, stepTree *StepTree, slots []SolvedTimeSlot, maxDay int, pinIdx int) {
	c := ui.Current()
	rulerH := float32(tok.Spacing48 + tok.Spacing16)
	padX := float32(tok.Spacing16)

	// Collect distinct sorted days anchored with D0.
	daySet := map[int]bool{0: true}
	var maxEndMin float64 = float64(maxDay)*1440.0 + 360.0
	for _, sl := range slots {
		daySet[sl.StartDay] = true
		daySet[sl.EndDay] = true
		endTot := float64(sl.EndDay*1440 + clockStrToMinutes(sl.EndClock))
		if endTot > maxEndMin {
			maxEndMin = endTot
		}
	}
	days := make([]int, 0, len(daySet))
	for d := range daySet {
		days = append(days, d)
	}
	sort.Ints(days)

	minToX := func(originX, usableW float32, totalMin float64) float32 {
		if usableW <= 0 || maxEndMin <= 0 {
			return originX
		}
		frac := float32(totalMin / maxEndMin)
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		return originX + frac*usableW
	}

	slotCenterX := func(originX, usableW float32, sl SolvedTimeSlot) float32 {
		sMin := float64(sl.StartDay*1440 + clockStrToMinutes(sl.StartClock))
		eMin := float64(sl.EndDay*1440 + clockStrToMinutes(sl.EndClock))
		if sl.Node.IsMilestone || eMin <= sMin {
			return minToX(originX, usableW, sMin)
		}
		return minToX(originX, usableW, (sMin+eMin)*0.5)
	}

	ruler := ui.Box().Key("tl-milestone-ruler").Style(
		s.Width(s.Fill),
		s.Height(rulerH),
		s.Radius(float32(tok.ControlRadius)),
		s.Background(tok.Elevated),
	)

	ruler.OnHover(func(in bool) {
		if !in && v.timelineHoverIdx != -1 {
			v.timelineHoverIdx = -1
			ruler.Repaint()
		}
	})
	ruler.OnPointerMove(func(x, _ float32) {
		b := ruler.LayoutBounds()
		usableW := b.W - padX*2
		if usableW <= 0 || len(slots) == 0 {
			return
		}
		best := -1
		bestDist := float32(28)
		for i, sl := range slots {
			cx := slotCenterX(padX, usableW, sl)
			d := float32(math.Abs(float64(x - cx)))
			if d < bestDist {
				bestDist = d
				best = i
			}
		}
		if best != v.timelineHoverIdx {
			v.timelineHoverIdx = best
			ruler.Repaint()
		}
	})
	ruler.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress || ev.Button != 0 {
			return
		}
		b := ruler.LayoutBounds()
		usableW := b.W - padX*2
		if usableW <= 0 || len(slots) == 0 {
			return
		}
		best := -1
		bestDist := float32(28)
		for i, sl := range slots {
			cx := slotCenterX(padX, usableW, sl)
			d := float32(math.Abs(float64(ev.X - cx)))
			if d < bestDist {
				bestDist = d
				best = i
			}
		}
		if best >= 0 && best < len(slots) {
			if c.Modifiers()&ui.Shift != 0 {
				if v.timelinePinIdx == best {
					v.timelinePinIdx = -1
				} else {
					v.timelinePinIdx = best
				}
				v.invalidate()
				return
			}
			v.jumpToTimelineSlot(stepTree, slots[best])
		}
	})

	ruler.Draw(func(p *ui.Painter, r ui.Rect) {
		usableW := r.W - padX*2
		if usableW <= 0 {
			return
		}
		originX := r.X + padX
		trackY := r.Y + r.H*0.50

		// Quiet idle gap segments + "+Nd" pill markers for gaps >= 2 days
		fontPx := float32(tok.TextMeta)
		for i := 0; i < len(days)-1; i++ {
			d0, d1 := days[i], days[i+1]
			gap := d1 - d0
			x0 := minToX(originX, usableW, float64(d0*1440))
			x1 := minToX(originX, usableW, float64(d1*1440))
			if gap >= 2 && x1-x0 > 34 {
				// Subtle dashed gap rail
				dashRect := ui.Rect{X: x0 + 6, Y: trackY - 0.5, W: x1 - x0 - 12, H: 1}
				p.StrokeDashed(dashRect, tok.BorderStrong.Alpha(0.55), 0, 1)
				gapLbl := fmt.Sprintf("+%dd", gap)
				lay := c.ShapeText(gapLbl, s.Of(s.FontSize(fontPx), s.FontFeatures("tnum")), 40)
				midX := (x0 + x1) * 0.5
				pillW := float32(28)
				pillH := float32(tok.Spacing16)
				pillX := midX - pillW*0.5
				pillY := trackY - pillH - float32(tok.Spacing8)
				p.Fill(ui.Rect{X: pillX, Y: pillY, W: pillW, H: pillH}, tok.Surface, float32(tok.PillRadius))
				p.Border(ui.Rect{X: pillX, Y: pillY, W: pillW, H: pillH}, tok.BorderSubtle, 1, float32(tok.PillRadius))
				p.Text(lay, pillX+float32(tok.Spacing4), pillY+(pillH-fontPx)*0.35, tok.TextMuted)
			}
		}

		// Main continuous baseline track
		p.Line(originX, trackY, originX+usableW, trackY, 1.5, tok.BorderStrong)

		// Proportional Day ticks + non-overlapping D0, D3, D6, D14 labels
		lastLblRight := float32(-1e6)
		for _, d := range days {
			tx := minToX(originX, usableW, float64(d*1440))
			p.Line(tx, trackY-4, tx, trackY+4, 1, tok.BorderStrong)
			lbl := fmt.Sprintf("D%d", d)
			if tx-10 > lastLblRight {
				lay := c.ShapeText(lbl, s.Of(s.FontSize(fontPx), s.FontFeatures("tnum")), 36)
				lx := tx - 8
				if lx < r.X+4 {
					lx = r.X + 4
				}
				p.Text(lay, lx, trackY+float32(tok.Spacing8), tok.TextMuted)
				lastLblRight = lx + 24
			}
		}

		// Scheduled capsules and milestones
		for idx, sl := range slots {
			sMin := float64(sl.StartDay*1440 + clockStrToMinutes(sl.StartClock))
			eMin := float64(sl.EndDay*1440 + clockStrToMinutes(sl.EndClock))
			x0 := minToX(originX, usableW, sMin)
			x1 := minToX(originX, usableW, eMin)
			isActive := idx == pinIdx || idx == v.timelineHoverIdx
			hasNight := sl.StartNight || sl.EndNight

			if sl.Node.IsMilestone {
				cx := x0
				cy := trackY
				dotR := float32(5)
				if isActive {
					drawCircleFilled(p, cx, cy, dotR+4, tok.Accent.Alpha(0.24))
				}
				if hasNight {
					drawCircleStroked(p, cx, cy, dotR+2.5, 1.5, tok.Warning)
				}
				drawCircleFilled(p, cx, cy, dotR, tok.Accent)
				continue
			}

			w := x1 - x0
			if w < 10 {
				w = 10
			}
			capH := float32(10)
			if sl.Node.ParallelBranch {
				capH = 8
			}
			capY := trackY - capH*0.5
			if sl.Node.ParallelBranch {
				capY = trackY - capH - 3
			}
			capRect := ui.Rect{X: x0, Y: capY, W: w, H: capH}
			rad := float32(tok.PillRadius)
			if isActive {
				halo := ui.Rect{X: capRect.X - 3, Y: capRect.Y - 3, W: capRect.W + 6, H: capRect.H + 6}
				p.Fill(halo, tok.Accent.Alpha(0.22), rad)
			}
			if sl.Node.IsWait {
				p.Fill(capRect, tok.Accent.Alpha(0.20), rad)
				p.Border(capRect, tok.Accent.Alpha(0.65), 1, rad)
			} else {
				p.Fill(capRect, tok.Accent, rad)
			}
			if sl.StartNight {
				drawCircleFilled(p, x0, capY+capH*0.5, 3, tok.Warning)
			}
			if sl.EndNight {
				drawCircleFilled(p, x0+w, capY+capH*0.5, 3, tok.Warning)
			}
		}
	})
}

func (v *View) renderDayNightRibbons(tok theme.Tokens, stepTree *StepTree, slots []SolvedTimeSlot, maxDay int, pinIdx int) {
	c := ui.Current()
	ribbonH := float32(tok.Spacing24 + tok.Spacing16)
	dayLabelW := float32(tok.Spacing32)
	if maxDay < 0 {
		maxDay = 0
	}

	var activeDays []int
	for day := 0; day <= maxDay; day++ {
		dayStart := float64(day * 1440)
		dayEnd := dayStart + 1440
		hasSlot := false
		for _, sl := range slots {
			sMin := float64(sl.StartDay*1440 + clockStrToMinutes(sl.StartClock))
			eMin := float64(sl.EndDay*1440 + clockStrToMinutes(sl.EndClock))
			if eMin > dayStart && sMin < dayEnd {
				hasSlot = true
				break
			}
		}
		if hasSlot {
			activeDays = append(activeDays, day)
		}
	}
	if len(activeDays) == 0 {
		activeDays = []int{0}
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		for di, day := range activeDays {
			day := day
			showTicks := di == len(activeDays)-1
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Box().Style(s.Width(dayLabelW), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End)).Children(func() {
					ui.Textf("D%d", day).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(tok.TextMuted),
						s.FontFeatures("tnum"),
						s.SingleLine(true),
					)
				})

				canvas := ui.Box().Key(fmt.Sprintf("tl-ribbon-d%d", day)).Style(
					s.Grow(1),
					s.MinWidth(0),
					s.Height(ribbonH),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.Elevated),
					s.Overflow(s.Clip),
				)

				// Interactive horizontal drag shifts anchor time in 15-min steps.
				canvas.OnPointer(func(ev ui.PointerEvent) {
					switch ev.Kind {
					case ui.PointerPress:
						if ev.Button == 0 {
							v.timelineDragActive = true
							v.timelineDragStartX = ev.X
							v.timelineDragStartMin = v.timelineTargetMin
						}
					case ui.PointerMove:
						if !v.timelineDragActive {
							return
						}
						b := canvas.LayoutBounds()
						if b.W <= 0 {
							return
						}
						dx := ev.X - v.timelineDragStartX
						deltaMin := int(math.Round(float64(dx/b.W)*1440.0/15.0)) * 15
						next := ((v.timelineDragStartMin + deltaMin) % 1440 + 1440) % 1440
						if next != v.timelineTargetMin {
							v.timelineTargetMin = next
							v.invalidate()
						}
					case ui.PointerRelease, ui.PointerCancel:
						v.timelineDragActive = false
					}
				})

				canvas.OnHover(func(in bool) {
					if !in && v.timelineHoverIdx != -1 {
						v.timelineHoverIdx = -1
						canvas.Repaint()
					}
				})
				canvas.OnPointerMove(func(x, _ float32) {
					if v.timelineDragActive {
						return
					}
					b := canvas.LayoutBounds()
					if b.W <= 0 {
						return
					}
					dayStart := float64(day * 1440)
					dayEnd := dayStart + 1440
					best := -1
					for i, sl := range slots {
						sMin := float64(sl.StartDay*1440 + clockStrToMinutes(sl.StartClock))
						eMin := float64(sl.EndDay*1440 + clockStrToMinutes(sl.EndClock))
						if eMin <= dayStart || sMin >= dayEnd {
							continue
						}
						c0 := float32(math.Max(sMin, dayStart)-dayStart) / 1440.0 * b.W
						c1 := float32(math.Min(eMin, dayEnd)-dayStart) / 1440.0 * b.W
						if c1-c0 < 10 {
							c1 = c0 + 10
						}
						if x >= c0-4 && x <= c1+4 {
							best = i
							break
						}
					}
					if best != v.timelineHoverIdx {
						v.timelineHoverIdx = best
						canvas.Repaint()
					}
				})

				canvas.Draw(func(p *ui.Painter, r ui.Rect) {
					if r.W <= 0 {
						return
					}
					// Subtle cool night-zone bands: 00:00–07:00 and 23:00–24:00
					nightCol := tok.Border.Alpha(0.32)
					p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * (7.0 / 24.0), H: r.H}, nightCol, 0)
					p.Fill(ui.Rect{X: r.X + r.W*(23.0/24.0), Y: r.Y, W: r.W * (1.0 / 24.0), H: r.H}, nightCol, 0)

					// Subtle 06 / 12 / 18 hairline ticks
					fontPx := float32(tok.TextMeta)
					for _, hr := range []int{6, 12, 18} {
						tx := r.X + r.W*(float32(hr)/24.0)
						p.Line(tx, r.Y, tx, r.Y+r.H, 1, tok.Border.Alpha(0.55))
						if showTicks {
							lbl := fmt.Sprintf("%02d", hr)
							lay := c.ShapeText(lbl, s.Of(s.FontSize(fontPx), s.FontFeatures("tnum")), 24)
							p.Text(lay, tx+float32(tok.Spacing4), r.Y+r.H-fontPx-float32(tok.Spacing4), tok.TextMuted.Alpha(0.75))
						}
					}

					// Border framing
					p.Border(r, tok.BorderSubtle, 1, float32(tok.ControlRadius))

					// Capsules for each slot intersecting this day
					dayStart := float64(day * 1440)
					dayEnd := dayStart + 1440
					for idx, sl := range slots {
						sMin := float64(sl.StartDay*1440 + clockStrToMinutes(sl.StartClock))
						eMin := float64(sl.EndDay*1440 + clockStrToMinutes(sl.EndClock))
						if eMin <= dayStart || sMin >= dayEnd {
							continue
						}
						visStart := math.Max(sMin, dayStart) - dayStart
						visEnd := math.Min(eMin, dayEnd) - dayStart
						x0 := r.X + float32(visStart/1440.0)*r.W
						x1 := r.X + float32(visEnd/1440.0)*r.W
						w := x1 - x0
						if w < 10 {
							w = 10
						}
						if x0+w > r.X+r.W {
							w = r.X + r.W - x0
						}

						capH := float32(tok.Spacing12 + tok.Spacing4)
						cy := r.Y + (r.H-capH)*0.5
						if showTicks {
							cy = r.Y + float32(tok.Spacing8)
						}
						if sl.Node.ParallelBranch {
							capH = float32(tok.Spacing12)
							cy = r.Y + r.H*0.5
						}
						capRect := ui.Rect{X: x0, Y: cy, W: w, H: capH}
						rad := float32(tok.PillRadius)
						isActive := idx == pinIdx || idx == v.timelineHoverIdx
						if isActive {
							halo := ui.Rect{X: capRect.X - 2, Y: capRect.Y - 2, W: capRect.W + 4, H: capRect.H + 4}
							p.Fill(halo, tok.Accent.Alpha(0.24), rad)
						}
						if sl.Node.IsWait {
							p.Fill(capRect, tok.Accent.Alpha(0.20), rad)
							p.Border(capRect, tok.Accent.Alpha(0.60), 1, rad)
						} else {
							p.Fill(capRect, tok.Accent, rad)
						}

						// Warm warning dot on night-touching endpoints falling on this day
						if sl.StartNight && sMin >= dayStart && sMin < dayEnd {
							drawCircleFilled(p, x0, cy+capH*0.5, 3, tok.Warning)
						}
						if sl.EndNight && eMin > dayStart && eMin <= dayEnd {
							drawCircleFilled(p, x0+w, cy+capH*0.5, 3, tok.Warning)
						}
					}
				})
			})
		}
	})
}

func (v *View) renderTimelinePhaseChips(tok theme.Tokens, stepTree *StepTree, slots []SolvedTimeSlot, pinIdx int) {
	c := ui.Current()
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		for idx, sl := range slots {
			idx, sl := idx, sl
			isPinned := idx == pinIdx
			isHovered := idx == v.timelineHoverIdx
			hasNight := sl.StartNight || sl.EndNight

			bg := tok.Elevated
			borderCol := tok.BorderSubtle
			fg := tok.Text
			if isPinned {
				bg = tok.AccentSoftBg
				borderCol = tok.Accent.Alpha(0.55)
				fg = tok.Accent
			} else if isHovered {
				borderCol = tok.Accent.Alpha(0.35)
			}

			chip := ui.ButtonBase().Key(fmt.Sprintf("tl-slot:%d:%s", idx, sl.Node.ID)).Style(
				s.Height(float32(tok.Spacing24)),
				s.Padding(0, float32(tok.Spacing8)),
				s.Radius(float32(tok.PillRadius)),
				s.Background(bg),
				s.BorderWidth(1),
				s.BorderColor(borderCol),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Hover(s.Background(tok.AccentSoftBg)),
			).Label(sl.Node.Title)

			chip.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
					// Geometric phase indicator dot
					dotSz := float32(tok.Spacing8)
					if hasNight {
						ui.Box().Style(s.Width(dotSz), s.Height(dotSz), s.Radius(float32(tok.PillRadius)), s.Background(tok.Warning), s.NoShrink(true))
					} else if sl.Node.IsWait {
						ui.Box().Style(s.Width(dotSz), s.Height(dotSz), s.Radius(float32(tok.PillRadius)), s.Background(s.Transparent), s.BorderWidth(1.5), s.BorderColor(tok.Accent), s.NoShrink(true))
					} else if sl.Node.IsMilestone {
						ui.Box().Style(s.Width(dotSz), s.Height(dotSz), s.Radius(0), s.Background(tok.Accent), s.NoShrink(true))
					} else {
						ui.Box().Style(s.Width(dotSz), s.Height(dotSz), s.Radius(float32(tok.PillRadius)), s.Background(tok.Accent), s.NoShrink(true))
					}

					ui.Text(timelineChipLabel(sl)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.TextColor(fg),
						s.FontFeatures("tnum"),
						s.SingleLine(true),
					)
					if isPinned {
						ui.Icon(lucide.Pin()).Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.TextColor(tok.Accent), s.NoShrink(true))
					}
				})
			})
			components.Tooltip(chip, "点击定位 · Shift+点击设为倒推终点")
			chip.OnClick(func() {
				if c.Modifiers()&ui.Shift != 0 {
					if v.timelinePinIdx == idx {
						v.timelinePinIdx = -1
					} else {
						v.timelinePinIdx = idx
					}
					v.invalidate()
					return
				}
				v.jumpToTimelineSlot(stepTree, sl)
			})
		}
	})
}

func drawCircleFilled(p *ui.Painter, cx, cy, r float32, col s.Color) {
	var cp ui.Path
	cp.Circle(cx, cy, r)
	p.FillPath(&cp, col)
}

func drawCircleStroked(p *ui.Painter, cx, cy, r, w float32, col s.Color) {
	var cp ui.Path
	cp.Circle(cx, cy, r)
	p.StrokePath(&cp, w, col)
}
