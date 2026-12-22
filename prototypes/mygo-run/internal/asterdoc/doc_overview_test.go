package asterdoc

import (
	"slices"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/theme"

	"github.com/egoist/mygo/ui"
)

func sampleOverviewBiofilmDoc() string {
	return strings.Join([]string{
		"---",
		"title: Overview & Zoom Test",
		"---",
		"",
		"```asterlab",
		"kind: group_table",
		"id: gt-1",
		"schema: 1",
		"factors: [HAMA, Van]",
		"rows:",
		"  - {id: g_ctrl, name: Growth, role: control, factors: {HAMA: false, Van: false}, independent_n: 3}",
		"  - {id: g_hama, name: HAMA, role: vehicle, factors: {HAMA: true, Van: false}, independent_n: 3}",
		"  - {id: g_van, name: HAMA+Van, role: treatment, factors: {HAMA: true, Van: \"50 ug/mL\"}, independent_n: 3}",
		"  - {id: g_pos, name: Pos, role: positive_control, condition: 75% EtOH, independent_n: 1}",
		"  - {id: g_blank, name: Blank, role: blank, condition: PBS}",
		"```",
		"",
		"#@ 菌液活化与接种",
		"",
		"- [x] 摇菌活化",
		"- [ ] 接种铺板",
		"",
		"```asterlab",
		"kind: param_table",
		"id: pt-1",
		"schema: 1",
		"rows:",
		"  - {key: od, label: OD600, value: 0.1, unit: AU}",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: dish-1",
		"schema: 1",
		"format: 24",
		"topology: dish",
		"groups:",
		"  g_ctrl: [A1, A2, A3]",
		"  g_hama: [B1, B2, B3]",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: plate-96",
		"schema: 1",
		"format: 96",
		"topology: plate",
		"groups:",
		"  g_van: [B2, B3, B4]",
		"```",
		"",
		"#@ 成膜培养 {#t0}",
		"",
		"- [ ] 2 h 换液",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-1",
		"schema: 1",
		"mode: countdown",
		"status: idle",
		"duration: {value: 2, unit: h}",
		"```",
		"",
		"```asterlab",
		"kind: timer",
		"id: tm-2",
		"schema: 1",
		"mode: countdown",
		"status: idle",
		"anchor: t0",
		"duration: {value: 48, unit: h}",
		"```",
		"",
		"#@ 数据记录",
		"",
		"```asterlab",
		"kind: data_table",
		"id: dt-1",
		"schema: 1",
		"columns: [{key: s, label: 样本, value_kind: text}]",
		"rows: [{s: R1}]",
		"```",
		"",
		"```asterlab",
		"kind: data_table",
		"id: dt-2",
		"schema: 1",
		"columns: [{key: s, label: 样本, value_kind: text}]",
		"rows: [{s: R1}]",
		"```",
	}, "\n")
}

func TestDocOverviewSummaryAndStepBadges(t *testing.T) {
	src := sampleOverviewBiofilmDoc()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	st := ParseStepTree(src, doc)
	if st == nil || len(st.Roots) != 3 {
		t.Fatalf("expected 3 root steps, got %+v", st)
	}

	ov := computeDocOverviewSummary(doc, st)
	if ov.StepCount != 3 || ov.CoreGroups != 3 || ov.UniformN != 3 || ov.DishCount != 6 || ov.WellCount != 3 || ov.TimerCount != 2 || ov.ChecksDone != 1 || ov.ChecksTotal != 3 {
		t.Fatalf("unexpected overview summary: %+v", ov)
	}
	line := ov.CompactLine()
	for _, want := range []string{"3 步", "3 核心组 (n=3)", "6 皿 + 3 孔", "2 计时 (~50 h)", "1/3"} {
		if !strings.Contains(line, want) {
			t.Fatalf("CompactLine %q missing %q", line, want)
		}
	}

	modByID := map[string]*Module{}
	for i := range doc.Modules {
		modByID[doc.Modules[i].ID] = &doc.Modules[i]
	}
	b0 := collectStepModuleSummaryBadges(st.Roots[0], modByID)
	if !slices.Equal(b0, []string{"参数", "培养皿", "96 孔板"}) {
		t.Fatalf("step 0 badges = %v, want [参数 培养皿 96 孔板]", b0)
	}
	b1 := collectStepModuleSummaryBadges(st.Roots[1], modByID)
	if !slices.Equal(b1, []string{"Timer × 2"}) {
		t.Fatalf("step 1 badges = %v, want [Timer × 2]", b1)
	}
	b2 := collectStepModuleSummaryBadges(st.Roots[2], modByID)
	if !slices.Equal(b2, []string{"数据表 × 2"}) {
		t.Fatalf("step 2 badges = %v, want [数据表 × 2]", b2)
	}
}

func TestSemanticZoomAndStepFoldingRender(t *testing.T) {
	src := sampleOverviewBiofilmDoc()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	st := ParseStepTree(src, doc)

	// 1. L1 Overview collapses all root steps and displays summary chips + progress
	view := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		docZoomInit: true,
		docZoomTab:  0,
		OnChange:    func(string) {},
	}
	applySemanticZoom(view, st, 0)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		view.Render()
	}, 960, 900)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"培养皿", "96 孔板", "Timer × 2", "数据表 × 2", "1/2"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("L1 overview missing %q in:\n%s", want, texts)
		}
	}
	if strings.Contains(texts, "概览") && strings.Contains(texts, "聚焦") && strings.Contains(texts, "全文") {
		t.Fatalf("expected removed doc-overview-strip not to render zoom tabs inside document body")
	}
	if view.SemanticZoom() != 0 {
		t.Fatalf("expected SemanticZoom()==0, got %d", view.SemanticZoom())
	}

	// 2. L2 Focus opens only the first incomplete step (root 0), keeps root 1 & 2 folded
	applySemanticZoom(view, st, 1)
	if view.stepCollapsed[st.Roots[0].ID] || !view.stepCollapsed[st.Roots[1].ID] || !view.stepCollapsed[st.Roots[2].ID] {
		t.Fatalf("unexpected focus collapse state: %v", view.stepCollapsed)
	}

	// 3. ScrollToStepID auto-expands a collapsed step
	view.ScrollToStepID = st.Roots[2].ID
	tt2 := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		view.Render()
	}, 960, 900)
	tt2.Frame()
	if view.stepCollapsed[st.Roots[2].ID] {
		t.Fatalf("expected ScrollToStepID to auto-expand target step")
	}

	// 4. L3 Full opens all steps
	applySemanticZoom(view, st, 2)
	for _, r := range st.Roots {
		if view.stepCollapsed[r.ID] {
			t.Fatalf("expected L3 full to expand step %s", r.ID)
		}
	}
}

func TestParamTableAndAttachmentAdaptivePairing(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: Adaptive Pairing Test",
		"---",
		"",
		"```asterlab",
		"kind: group_table",
		"id: gt-1",
		"schema: 1",
		"rows:",
		"  - {id: g1, name: Ctrl, role: control, independent_n: 3}",
		"```",
		"",
		"```asterlab",
		"kind: param_table",
		"id: pt-3",
		"schema: 1",
		"rows:",
		"  - {key: p1, label: P1, value: 1, unit: mL}",
		"  - {key: p2, label: P2, value: 2, unit: mL}",
		"  - {key: p3, label: P3, value: 3, unit: mL}",
		"```",
		"",
		"```asterlab",
		"kind: param_table",
		"id: pt-6",
		"schema: 1",
		"rows:",
		"  - {key: p1, label: P1, value: 1, unit: mL}",
		"  - {key: p2, label: P2, value: 2, unit: mL}",
		"  - {key: p3, label: P3, value: 3, unit: mL}",
		"  - {key: p4, label: P4, value: 4, unit: mL}",
		"  - {key: p5, label: P5, value: 5, unit: mL}",
		"  - {key: p6, label: P6, value: 6, unit: mL}",
		"```",
		"",
		"```asterlab",
		"kind: param_table",
		"id: pt-9",
		"schema: 1",
		"rows:",
		"  - {key: a1, label: A1, value: 1, unit: mL}",
		"  - {key: a2, label: A2, value: 2, unit: mL}",
		"  - {key: a3, label: A3, value: 3, unit: mL}",
		"  - {key: a4, label: A4, value: 4, unit: mL}",
		"  - {key: a5, label: A5, value: 5, unit: mL}",
		"  - {key: a6, label: A6, value: 6, unit: mL}",
		"  - {key: a7, label: A7, value: 7, unit: mL}",
		"  - {key: a8, label: A8, value: 8, unit: mL}",
		"  - {key: a9, label: A9, value: 9, unit: mL}",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: dish-24",
		"schema: 1",
		"format: 24",
		"topology: dish",
		"groups: {g1: [A1]}",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: plate-96",
		"schema: 1",
		"format: 96",
		"groups: {g1: [A1]}",
		"```",
		"",
		"```asterlab",
		"kind: attachment",
		"id: att-1",
		"schema: 1",
		"scope: step_evidence",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	byID := map[string]visualFlowSeg{}
	for _, m := range doc.Modules {
		mc := m
		byID[m.ID] = visualFlowSeg{seg: DocSegment{Kind: SegmentModule, Module: &mc}}
	}

	if canPairVisualSegments(doc, byID["pt-6"], byID["dish-24"], 820) {
		t.Fatal("expected heterogeneous param_table + dish-24 NOT to pair under homogeneous timer/media-only rule")
	}
	if canPairVisualSegments(doc, byID["pt-3"], byID["att-1"], 820) {
		t.Fatal("expected heterogeneous param_table + attachment NOT to pair under homogeneous timer/media-only rule")
	}
	if canPairVisualSegments(doc, byID["pt-6"], byID["att-1"], 820) {
		t.Fatal("expected tall param_table (6 rows) + short attachment NOT to pair due to height ratio")
	}
	if canPairVisualSegments(doc, byID["pt-9"], byID["dish-24"], 820) {
		t.Fatal("expected >8 row param_table NOT to pair")
	}
	if canPairVisualSegments(doc, byID["pt-6"], byID["plate-96"], 820) {
		t.Fatal("expected param_table + 96-well plate NOT to pair")
	}
}
