package asterdoc

import (
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/theme"

	"github.com/egoist/mygo/ui"
)

func TestInlineLiveScientificPrimitives(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: Inline Live Refs",
		"---",
		"",
		"```asterlab",
		"kind: group_table",
		"id: gt-1",
		"schema: 1",
		"rows:",
		"  - {id: g_vl, name: HAMA + Van + Lys, role: treatment, independent_n: 3}",
		"  - {id: g_pos, name: 死菌阳性对照, role: positive_control, independent_n: 1}",
		"```",
		"",
		"```asterlab",
		"kind: param_table",
		"id: pt-1",
		"schema: 1",
		"rows:",
		"  - {key: od600, label: OD600, value: 0.1, unit: AU}",
		"  - {key: treat_vol, label: 处理液体积, value: 1.0, unit: mL}",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: dish-1",
		"schema: 1",
		"format: 24",
		"topology: dish",
		"groups:",
		"  g_vl: [A1, A2, A3]",
		"  g_pos: [A5]",
		"```",
		"",
		"```asterlab",
		"kind: calculator",
		"id: calc-1",
		"schema: 1",
		"mode: formula",
		"rows:",
		"  - {key: N, kind: input, label: 皿数, value: 3, unit: \"1\"}",
		"  - {key: V, kind: input, label: 单皿体积, value: \"@param.treat_vol\", unit: mL}",
		"  - {key: V_tot, kind: formula, label: 总体积, formula: 'N \\times V', unit: mL}",
		"```",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-1",
		"schema: 1",
		"title: 加药处理",
		"mode: countdown",
		"status: idle",
		"duration: {value: 8, unit: h}",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	graph := BuildSciGraph(doc)

	for _, tc := range []struct {
		kind, ref, want string
		wantFound       bool
	}{
		{"param", "od600", "0.1 AU", true},
		{"calc", "calc-1.V_tot", "3 mL", true},
		{"timer", "tm-1", "8 h", true},
		{"group", "g_vl", "HAMA + Van + Lys", true},
		{"plate", "dish-1:A5", "A5 · 死菌阳性对照", true},
		{"plate", "dish-1:A1-A3", "A1–A3 (3 皿)", true},
		{"param", "missing_key", "? @param.missing_key", false},
	} {
		res := resolveInlineSciRef(doc, graph, tc.kind, tc.ref, false)
		if res.Found != tc.wantFound || res.Text != tc.want {
			t.Fatalf("resolveInlineSciRef(%s, %s) = (%v, %q), want (%v, %q)", tc.kind, tc.ref, res.Found, res.Text, tc.wantFound, tc.want)
		}
	}

	// Markdown decoration pass: unfocused renders inline pills, active line reveals raw syntax
	tok := theme.GetTokens(theme.LightTheme())
	line := "加 {{@param.od600}}，总计 {{@calc.calc-1.V_tot}}，计时 {{@timer.tm-1}}，对照 {{@plate.dish-1:A5}}。"
	_, replsUnfocused, _ := computeLivePreviewDecorationsFull(line, -1, false, nil, tok, doc, 0, true, nil, nil, &liveCalloutHooks{}, nil, nil, nil, nil)
	labels := make([]string, 0, len(replsUnfocused))
	for _, r := range replsUnfocused {
		if r.Label != "" {
			labels = append(labels, r.Label)
		}
	}
	joined := strings.Join(labels, "|")
	for _, want := range []string{"0.1 AU", "3 mL", "8 h", "A5 · 死菌阳性对照"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("unfocused inline labels %q missing %q", joined, want)
		}
	}

	_, replsActive, _ := computeLivePreviewDecorationsFull(line, 0, true, nil, tok, doc, 0, true, nil, nil, &liveCalloutHooks{}, nil, nil, nil, nil)
	for _, r := range replsActive {
		if r.Label == "0.1 AU" || r.Label == "3 mL" {
			t.Fatalf("expected raw syntax on active cursor line, got replacement %+v", r)
		}
	}

	// toggleTimerByID starts idle timer and pauses running timer
	var editedPatch map[string]any
	v := &View{
		Doc: doc,
		OnUpdateModule: func(moduleID string, props map[string]any) {
			editedPatch = props
		},
	}
	v.toggleTimerByID("tm-1")
	if editedPatch == nil || editedPatch["status"] != "running" {
		t.Fatalf("expected toggleTimerByID to start timer, got %+v", editedPatch)
	}
}

func TestRelativeTimelineAndBackwardsSolver(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: Timeline & Backwards Solver",
		"---",
		"",
		"#@ 成膜培养 {#t0}",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-1",
		"schema: 1",
		"title: 2 h 黏附",
		"mode: countdown",
		"status: idle",
		"duration: {value: 2, unit: h}",
		"```",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-2",
		"schema: 1",
		"title: 48 h 成膜",
		"mode: countdown",
		"status: idle",
		"anchor: t0",
		"duration: {value: 48, unit: h}",
		"```",
		"",
		"#@ 支路 A · 共聚焦",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-3",
		"schema: 1",
		"title: 25 min 染色",
		"mode: countdown",
		"status: idle",
		"duration: {value: 25, unit: min}",
		"```",
		"",
		"#@ 支路 B · 结晶紫",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-4",
		"schema: 1",
		"title: 30 min CV",
		"mode: countdown",
		"status: idle",
		"duration: {value: 30, unit: min}",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	st := ParseStepTree(src, doc)
	nodes := buildRelativeTimeline(doc, st)
	if len(nodes) != 4 {
		t.Fatalf("expected 4 timeline nodes, got %d", len(nodes))
	}
	if !nodes[3].ParallelBranch || nodes[3].StartOffsetMin != nodes[2].StartOffsetMin {
		t.Fatalf("expected branch B timer to share start offset with branch A, got node2=%+v node3=%+v", nodes[2], nodes[3])
	}

	// Night detection boundary: 23:00-07:00
	if !isNightMinute(23*60) || !isNightMinute(2*60) || isNightMinute(7*60) || isNightMinute(22*60+59) {
		t.Fatalf("unexpected night boundary behavior")
	}

	// Pinning node 1 (48h maturation) end at 09:00 should derive start 09:00 on D0 and 0 night hits for 09:00->11:00, 09:00->09:00
	startMod, slots, nightHits := solveTimelineFromAnchor(nodes, 1, true, 9*60)
	if startMod != 9*60 || len(slots) != 4 || nightHits != 0 {
		t.Fatalf("unexpected backwards solve: startMod=%d nightHits=%d slots=%+v", startMod, nightHits, slots)
	}

	// Starting at 22:00 puts 2h adhesion end at D1 00:00 (night hit!)
	_, _, lateHits := solveTimelineFromAnchor(nodes, -1, false, 22*60)
	if lateHits == 0 {
		t.Fatalf("expected night hits when starting at 22:00")
	}

	bestStart, minHits := suggestDaytimeStartMinute(nodes)
	if minHits != 0 || bestStart < 8*60 || bestStart > 18*60 {
		t.Fatalf("unexpected suggested daytime start: %d (hits=%d)", bestStart, minHits)
	}

	// Desktop & Mobile render smoke for timeline panel
	for _, tc := range []struct {
		name   string
		w, h   int
		mobile bool
	}{
		{"desktop", 960, 900, false},
		{"mobile", 402, 874, true},
	} {
		view := &View{
			Doc:           doc,
			Mode:          ModeDesign,
			UnifiedLive:   true,
			MobileCompact: tc.mobile,
			timelineOpen:  true,
			OnChange:      func(string) {},
		}
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			view.Render()
		}, float32(tc.w), float32(tc.h))
		tt.Frame()
		texts := strings.Join(tt.Texts(), "\n")
		for _, want := range []string{"时间轴", "智能避夜", "2 h 黏附", "48 h 成膜"} {
			if !strings.Contains(texts, want) {
				t.Fatalf("%s timeline render missing %q in:\n%s", tc.name, want, texts)
			}
		}
	}
}

func TestParamTableAndCalculatorVisualHierarchy(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: Visual Hierarchy Fixture",
		"---",
		"",
		"#@ 01 基准参数与配液换算",
		"",
		"```asterlab",
		"kind: param_table",
		"id: pt-base",
		"schema: 1",
		"title: 培养与加药基准参数",
		"rows:",
		"  - {key: od600, label: 接种菌液 OD600, value: 0.1, unit: AU}",
		"  - {key: film_vol, label: 共聚焦皿成膜体积, value: 1.5, unit: mL}",
		"  - {key: treat_vol, label: 共聚焦皿处理液体积, value: 1, unit: mL}",
		"  - {key: temp, label: 恒温培养温度, value: 37, unit: °C}",
		"```",
		"",
		"```asterlab",
		"kind: calculator",
		"id: calc-biofilm-treat",
		"schema: 1",
		"title: 单组单轮处理液与 Van/Lys 等当量配制换算",
		"mode: formula",
		"rows:",
		"  - {key: N_dish, kind: input, label: 单组共聚焦复皿数, value: 3, unit: \"1\"}",
		"  - {key: V_dish, kind: input, label: 单皿处理液体积, value: \"@param.treat_vol\", unit: mL}",
		"  - {key: N_well, kind: input, label: 单组96孔复孔含本底数, value: 6, unit: \"1\"}",
		"  - {key: V_well, kind: input, label: 单孔处理液体积, value: 0.1, unit: mL}",
		"  - {key: r, kind: input, label: 移液与过滤损耗余量, value: 0.2, unit: \"1\"}",
		"  - {key: C_v0, kind: input, label: Van 母液浓度, value: 10000, unit: ug/mL}",
		"  - {key: C_v, kind: input, label: Van 目标工作浓度, value: 50, unit: ug/mL}",
		"  - {key: C_l0, kind: input, label: Lys 母液浓度, value: 100, unit: mg/mL}",
		"  - {key: C_l, kind: input, label: Lys 目标工作浓度, value: 1.0, unit: mg/mL}",
		"  - {key: V_tot, kind: formula, label: 单组单轮处理液总需求, formula: '(N_{dish} \\times V_{dish} + N_{well} \\times V_{well}) \\times (1 + r)', unit: mL}",
		"  - {key: V_van, kind: formula, label: Van 母液等当量取液量, formula: 'C_{v} \\times (N_{dish} \\times V_{dish} + N_{well} \\times V_{well}) \\times (1 + r) \\times 1000 / C_{v0}', unit: uL}",
		"  - {key: V_lys, kind: formula, label: Lys 母液等当量取液量, formula: 'C_{l} \\times (N_{dish} \\times V_{dish} + N_{well} \\times V_{well}) \\times (1 + r) \\times 1000 / C_{l0}', unit: uL}",
		"```",
	}, "\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse golden fixture failed: %v", err)
	}

	// 1. Default render: param_table shows tight "0.1 AU" in top viewport
	view := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		OnChange:    func(string) {},
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		view.Render()
	}, 960, 1400)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"0.1 AU", "1.5 mL", "37 °C"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("render missing %q", want)
		}
	}

	// 2. Render calc-biofilm-treat directly: collapsed 9 inputs + Hero Outputs, then expanded showing resolved "1 mL"
	var calcData map[string]any
	for _, m := range doc.Modules {
		if m.ID == "calc-biofilm-treat" {
			calcData = m.Data
			break
		}
	}
	if calcData == nil {
		t.Fatalf("missing calc-biofilm-treat in golden fixture")
	}
	ttCalc := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		view.renderUnifiedCalculator(tok, "calc-biofilm-treat", textValue(calcData, "title"), textValue(calcData, "mode"), calcData, true)
	}, 960, 800)
	ttCalc.Frame()
	calcTexts := strings.Join(ttCalc.Texts(), "\n")
	for _, want := range []string{"4.32 mL", "21.6 μL", "43.2 μL", "展开 9 项参数 ▾"} {
		if !strings.Contains(calcTexts, want) {
			t.Fatalf("collapsed calculator missing %q in:\n%s", want, calcTexts)
		}
	}

	*view.ensureWidgetBool("calc_vars_open:calc-biofilm-treat") = true
	ttCalc2 := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		view.renderUnifiedCalculator(tok, "calc-biofilm-treat", textValue(calcData, "title"), textValue(calcData, "mode"), calcData, true)
	}, 960, 900)
	ttCalc2.Frame()
	texts2 := strings.Join(ttCalc2.Texts(), "\n")
	if strings.Contains(texts2, "实验参数") {
		t.Fatalf("expanded calculator should display resolved '1 mL' instead of placeholder '实验参数'")
	}
	if !strings.Contains(texts2, "1 mL") {
		t.Fatalf("expanded calculator missing resolved '1 mL' for @param.treat_vol")
	}
}

func TestVisualHierarchyHardening(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: Visual Hardening",
		"---",
		"",
		"#@ 01 基准参数与加药",
		"",
		"> [!note]- 设计依据",
		"> 折叠说明正文",
		"",
		"向 {{@plate.plate-1:A1-A3}} 加入 {{@param.treat_vol}}，配制 {{@calc.calc-1.V_tot}}，对应 {{@group.g_vl}}，计时 {{@timer.tm-1}}。",
		"",
		"```asterlab",
		"kind: group_table",
		"id: gt-1",
		"schema: 1",
		"title: 实验分组",
		"factors: [HAMA, Van]",
		"rows:",
		"  - {id: g_vl, name: HAMA + Van, role: treatment, factors: {HAMA: true, Van: \"50 ug/mL\"}, independent_n: 3}",
		"```",
		"",
		"```asterlab",
		"kind: param_table",
		"id: pt-1",
		"schema: 1",
		"title: 基准参数",
		"rows:",
		"  - {key: treat_vol, label: 处理液体积, value: 1.0, unit: mL}",
		"  - {key: temp, label: 温度, value: 37, unit: Cel}",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: plate-1",
		"schema: 1",
		"title: 共聚焦皿分配",
		"format: 24",
		"topology: dish",
		"groups:",
		"  g_vl: [A1, A2, A3]",
		"```",
		"",
		"```asterlab",
		"kind: calculator",
		"id: calc-1",
		"schema: 1",
		"title: 处理液换算",
		"mode: formula",
		"rows:",
		"  - {key: N, kind: input, label: 复皿数, value: 3, unit: \"1\"}",
		"  - {key: V, kind: input, label: 单皿体积, value: \"@param.treat_vol\", unit: mL}",
		"  - {key: V_tot, kind: formula, label: 总需求, formula: 'N \\times V', unit: mL}",
		"  - {key: V_half, kind: formula, label: 半量参考, formula: 'N \\times V / 2', unit: mL}",
		"```",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-1",
		"schema: 1",
		"title: 加药处理",
		"mode: countdown",
		"status: idle",
		"duration: {value: 8, unit: h}",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	for _, tc := range []struct {
		name   string
		w, h   int
		mobile bool
	}{
		{"desktop", 960, 1100, false},
		{"mobile", 402, 874, true},
	} {
		view := &View{
			Doc:           doc,
			Mode:          ModeDesign,
			UnifiedLive:   true,
			MobileCompact: tc.mobile,
			OnChange:      func(string) {},
		}
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			view.Render()
		}, float32(tc.w), float32(tc.h))
		tt.Frame()
		texts := strings.Join(tt.Texts(), "\n")
		for _, want := range []string{"1 mL", "37 °C", "3 mL", "1.5 mL", "HAMA + Van", "08:00:00"} {
			if !strings.Contains(texts, want) {
				t.Fatalf("%s visual hardening render missing %q in:\n%s", tc.name, want, texts)
			}
		}
		if strings.Contains(texts, "点击/框选或右键排板") {
			t.Fatalf("%s populated plate should omit resting tutorial filler", tc.name)
		}
	}
}

func TestTimelineSemanticBoundaries(t *testing.T) {
	// Verify:
	// 1. Passive 48h incubation spanning 2 nights (D0 09:00 -> D2 09:00) yields 0 night hits
	//    because only human touchpoints (start/end) are checked against 23:00-07:00.
	// 2. Multi-day rollover, anchor t0 offset, parallel branch sharing start offset, and
	//    undeclared/zero-duration timer handled gracefully without panics or corrupted offsets.
	src := strings.Join([]string{
		"---",
		"title: Timeline Semantic Boundaries",
		"---",
		"",
		"#@ 黏附与成膜 {#t0}",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-maturation",
		"schema: 1",
		"title: 48 h 成膜",
		"mode: countdown",
		"status: idle",
		"anchor: t0",
		"duration: {value: 48, unit: h}",
		"```",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-zero",
		"schema: 1",
		"title: 即时确认",
		"mode: stopwatch",
		"status: idle",
		"```",
		"",
		"#@ 支路 A · CLSM",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-a",
		"schema: 1",
		"title: 25 min 双染",
		"mode: countdown",
		"status: idle",
		"duration: {value: 25, unit: min}",
		"```",
		"",
		"#@ 支路 B · CV",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-b",
		"schema: 1",
		"title: 30 min 结晶紫",
		"mode: countdown",
		"status: idle",
		"duration: {value: 30, unit: min}",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	st := ParseStepTree(src, doc)
	nodes := buildRelativeTimeline(doc, st)
	if len(nodes) != 3 {
		t.Fatalf("expected 3 timed nodes (0-duration stopwatch gracefully skipped), got %d", len(nodes))
	}
	// Branch B must align with Branch A start offset (48h = 2880 min)
	if !nodes[2].ParallelBranch || nodes[2].StartOffsetMin != nodes[1].StartOffsetMin || nodes[2].StartOffsetMin != 2880 {
		t.Fatalf("expected branch B parallel at 2880m, got A=%+v B=%+v", nodes[1], nodes[2])
	}

	// Start at D0 09:00 -> 48h maturation ends D2 09:00, branches end D2 09:25 and 09:30 -> 0 night hits!
	_, slots, hits := solveTimelineFromAnchor(nodes, -1, false, 9*60)
	if hits != 0 {
		t.Fatalf("passive 48h incubation from 09:00 should have 0 night hits, got %d (%+v)", hits, slots)
	}
	if slots[0].StartDay != 0 || slots[0].EndDay != 2 || slots[0].EndClock != "09:00" {
		t.Fatalf("expected D0->D2 09:00 rollover, got D%d %s -> D%d %s", slots[0].StartDay, slots[0].StartClock, slots[0].EndDay, slots[0].EndClock)
	}

	// Pinning branch B end at 01:00 forces a night touchpoint
	_, _, nightPinHits := solveTimelineFromAnchor(nodes, 2, true, 1*60)
	if nightPinHits == 0 {
		t.Fatalf("expected night hit when branch end is pinned at 01:00")
	}
}

func TestTimelineScheduleCalendarAndDayOffset(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: Multi-Day Campaign",
		"---",
		"",
		"#@ D0 造模 {#d0}",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-prep",
		"schema: 1",
		"title: 制备",
		"mode: countdown",
		"action: wait",
		"status: idle",
		"duration: {value: 3, unit: min}",
		"```",
		"",
		"#@ D6 终点取材 {day=6}",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-d6",
		"schema: 1",
		"title: 取材",
		"mode: countdown",
		"status: idle",
		"duration: {value: 30, unit: min}",
		"```",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-cal",
		"schema: 1",
		"title: 跨天随访",
		"mode: window",
		"anchor: d0",
		"offset: {value: 14, unit: d}",
		"schedule_window: schedule_calendar",
		"status: idle",
		"phases:",
		"  - {event_id: ev0, name: D0 造模, day_offset: 0, time_of_day: \"09:00\", duration: {value: 60, unit: min}, status: planned}",
		"  - {event_id: ev3, name: D3 采血, day_offset: 3, time_of_day: \"09:30\", duration: {value: 45, unit: min}, status: planned}",
		"  - {event_id: ev14, name: D14 终点, day_offset: 14, time_of_day: \"10:00\", duration: {value: 120, unit: min}, status: planned}",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	st := ParseStepTree(src, doc)
	nodes := buildRelativeTimeline(doc, st)
	if len(nodes) != 5 {
		t.Fatalf("expected 5 nodes (prep + d6 + 3 milestones), got %d: %+v", len(nodes), nodes)
	}
	byTitle := map[string]TimelineNode{}
	milestones := 0
	for i, n := range nodes {
		if i > 0 && n.StartOffsetMin < nodes[i-1].StartOffsetMin {
			t.Fatalf("timeline nodes must be sorted chronologically, got %+v before %+v", nodes[i-1], n)
		}
		if n.IsMilestone {
			milestones++
		}
		byTitle[n.Title] = n
	}
	if milestones != 3 {
		t.Fatalf("expected 3 schedule_calendar milestones, got %d: %+v", milestones, nodes)
	}
	var waitNode TimelineNode
	for _, n := range nodes {
		if n.ID == "tm-prep" {
			waitNode = n
		}
	}
	if !waitNode.IsWait {
		t.Fatalf("expected action=wait timer marked IsWait=true, got %+v", waitNode)
	}
	d6Node, okD6 := byTitle["取材"]
	if !okD6 || !d6Node.HasExplicitDay || d6Node.DayOffset != 6 || d6Node.StartOffsetMin != 6*1440 {
		t.Fatalf("expected D6 timer to land on day 6 (8640m), got %+v", d6Node)
	}
	if byTitle["D3 采血"].DayOffset != 3 || byTitle["D14 终点"].DayOffset != 14 {
		t.Fatalf("expected milestone offsets D3/D14, got %d / %d", byTitle["D3 采血"].DayOffset, byTitle["D14 终点"].DayOffset)
	}

	// Render smoke test for multi-day milestone ruler branch
	view := &View{
		Doc:          doc,
		Mode:         ModeDesign,
		UnifiedLive:  true,
		timelineOpen: true,
		OnChange:     func(string) {},
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		view.Render()
	}, 960, 900)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"时间轴", "全周期", "24h", "D3 · 采血 09:30", "D14 · 终点 10:00"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("multi-day milestone render missing %q in:\n%s", want, texts)
		}
	}

	// Toggle to 24h ribbon mode and confirm active days render while idle days are skipped.
	if err := tt.Click("24h"); err != nil {
		t.Fatalf("click 24h toggle: %v", err)
	}
	tt.Frame()
	if !view.timelineForce24h {
		t.Fatalf("expected timelineForce24h=true after clicking 24h toggle")
	}
	texts24 := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"D0", "D3", "D6", "D14"} {
		if !strings.Contains(texts24, want) {
			t.Fatalf("24h mode missing active day %q in:\n%s", want, texts24)
		}
	}
	for _, idle := range []string{"D1", "D2", "D4", "D5", "D7", "D8", "D9", "D10", "D11", "D12", "D13"} {
		// Check exact standalone day label does not appear as a ribbon row (D14 contains D1 as substring).
		for _, line := range tt.Texts() {
			if line == idle {
				t.Fatalf("24h mode should skip empty idle day %q", idle)
			}
		}
	}
}

func TestRefactoredBiofilmScientificFidelity(t *testing.T) {
	// Self-contained scientific fidelity guard: verifies key experimental groups,
	// SSOT parameters, calculator outputs, and inline live resolutions remain intact.
	src := strings.Join([]string{
		"---",
		"title: Biofilm Fidelity",
		"---",
		"",
		"```asterlab",
		"kind: group_table",
		"id: gt-biofilm-groups",
		"schema: 1",
		"title: 实验分组",
		"factors: [HAMA, Van, Lys]",
		"rows:",
		"  - {id: g_ctrl, name: Growth, role: control, factors: {HAMA: false, Van: false, Lys: false}, independent_n: 3}",
		"  - {id: g_hama, name: HAMA, role: vehicle, factors: {HAMA: true, Van: false, Lys: false}, independent_n: 3}",
		"  - {id: g_van, name: HAMA + Van, role: treatment, factors: {HAMA: true, Van: \"50 ug/mL\", Lys: false}, independent_n: 3}",
		"  - {id: g_lys, name: HAMA + Lys, role: treatment, factors: {HAMA: true, Van: false, Lys: \"1 mg/mL\"}, independent_n: 3}",
		"  - {id: g_vl, name: HAMA + Van + Lys, role: treatment, factors: {HAMA: true, Van: \"50 ug/mL\", Lys: \"1 mg/mL\"}, independent_n: 3}",
		"  - {id: g_pos, name: 死菌阳性对照, role: positive_control, condition: 75% 乙醇 30 min, independent_n: 1}",
		"```",
		"",
		"```asterlab",
		"kind: param_table",
		"id: pt-biofilm-cond",
		"schema: 1",
		"title: 基准参数",
		"rows:",
		"  - {key: od600, label: OD600, value: 0.1, unit: AU}",
		"  - {key: dish_vol, label: 成膜体积, value: 1.5, unit: mL}",
		"  - {key: well_vol, label: 孔板体积, value: 100, unit: uL}",
		"  - {key: treat_vol, label: 处理液体积, value: 1.0, unit: mL}",
		"  - {key: temp, label: 温度, value: 37, unit: Cel}",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: dish-biofilm-map",
		"schema: 1",
		"title: 共聚焦皿分配",
		"format: 24",
		"topology: dish",
		"groups:",
		"  g_hama: [A1, A2, A3]",
		"  g_van: [B1, B2, B3]",
		"  g_lys: [C1, C2, C3]",
		"  g_vl: [D1, D2, D3]",
		"  g_ctrl: [A4, B4, C4]",
		"roles: {A5: positive_control, B5: blank}",
		"```",
		"",
		"```asterlab",
		"kind: calculator",
		"id: calc-biofilm-treat",
		"schema: 1",
		"title: 处理液换算",
		"mode: formula",
		"rows:",
		"  - {key: N_dish, kind: input, label: 复皿数, value: 3, unit: \"1\"}",
		"  - {key: V_dish, kind: input, label: 单皿体积, value: \"@param.treat_vol\", unit: mL}",
		"  - {key: N_well, kind: input, label: 复孔数, value: 6, unit: \"1\"}",
		"  - {key: V_well, kind: input, label: 单孔体积, value: 0.1, unit: mL}",
		"  - {key: r, kind: input, label: 余量, value: 0.2, unit: \"1\"}",
		"  - {key: C_v0, kind: input, label: Van 母液, value: 10000, unit: ug/mL}",
		"  - {key: C_v, kind: input, label: Van 目标, value: 50, unit: ug/mL}",
		"  - {key: C_l0, kind: input, label: Lys 母液, value: 100, unit: mg/mL}",
		"  - {key: C_l, kind: input, label: Lys 目标, value: 1.0, unit: mg/mL}",
		"  - {key: V_tot, kind: formula, label: 总需求, formula: '(N_{dish} \\times V_{dish} + N_{well} \\times V_{well}) \\times (1 + r)', unit: mL}",
		"  - {key: V_van, kind: formula, label: Van 取液, formula: 'C_{v} \\times (N_{dish} \\times V_{dish} + N_{well} \\times V_{well}) \\times (1 + r) \\times 1000 / C_{v0}', unit: uL}",
		"  - {key: V_lys, kind: formula, label: Lys 取液, formula: 'C_{l} \\times (N_{dish} \\times V_{dish} + N_{well} \\times V_{well}) \\times (1 + r) \\times 1000 / C_{l0}', unit: uL}",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	g := BuildSciGraph(doc)
	for _, tc := range []struct {
		kind, ref, want string
	}{
		{"param", "od600", "0.1 AU"},
		{"param", "well_vol", "100 µL"},
		{"param", "treat_vol", "1 mL"},
		{"calc", "calc-biofilm-treat.V_tot", "4.32 mL"},
		{"calc", "calc-biofilm-treat.V_van", "21.6 µL"},
		{"calc", "calc-biofilm-treat.V_lys", "43.2 µL"},
		{"group", "g_vl", "HAMA + Van + Lys"},
		{"plate", "dish-biofilm-map:A1-D3", "A1–D3 (12 皿)"},
		{"plate", "dish-biofilm-map:A4-C4", "A4–C4 (3 皿)"},
	} {
		got := resolveInlineSciRef(doc, g, tc.kind, tc.ref, false)
		if !got.Found || got.Text != tc.want {
			t.Fatalf("inline %s:%s got Found=%v Text=%q, want %q", tc.kind, tc.ref, got.Found, got.Text, tc.want)
		}
	}
}
