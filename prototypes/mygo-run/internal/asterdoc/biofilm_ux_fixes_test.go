package asterdoc

import (
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/theme"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/vizui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/egoist/mygo/ui"
)

func TestMaterialGroupSummaryPreviewAndFields(t *testing.T) {
	mats := []Module{
		{ID: "m1", Kind: "material", Data: map[string]any{"name": "戊二醛", "role": "reagent", "concentration": "2.5% v/v", "condition": "4°C 避光保存"}},
		{ID: "m2", Kind: "material", Data: map[string]any{"name": "PBS", "role": "buffer", "concentration": "1×", "pantry_code": "BUF-01"}},
		{ID: "m3", Kind: "material", Data: map[string]any{"name": "SYTO 9", "role": "dye", "concentration": "5 µM"}},
		{ID: "m4", Kind: "material", Data: map[string]any{"name": "PI", "role": "dye", "concentration": "30 µM"}},
	}
	preview := formatMaterialSummaryPreview(mats, 3)
	if preview != "戊二醛、PBS、SYTO 9…" {
		t.Fatalf("unexpected preview: %q", preview)
	}
	if got := materialConcentration(mats[0].Data); got != "2.5% v/v" {
		t.Fatalf("unexpected concentration: %q", got)
	}
	if got := materialConditionNote(mats[0].Data); got != "4°C 避光保存" {
		t.Fatalf("unexpected condition: %q", got)
	}
	if got := materialPantryMatch(mats[1].Data); got != "BUF-01" {
		t.Fatalf("unexpected pantry match: %q", got)
	}
}

func TestRenderMaterialGroupCollapsedByDefaultAndExpands(t *testing.T) {
	v := &View{Mode: ModeProtocol, ReadOnly: true}
	mats := []Module{
		{ID: "m1", Kind: "material", Data: map[string]any{"name": "戊二醛", "role": "reagent", "concentration": "2.5% v/v", "condition": "4°C 过夜固定"}},
		{ID: "m2", Kind: "material", Data: map[string]any{"name": "PBS", "role": "buffer", "concentration": "1×"}},
		{ID: "m3", Kind: "material", Data: map[string]any{"name": "SYTO 9", "role": "dye", "concentration": "5 µM"}},
		{ID: "m4", Kind: "material", Data: map[string]any{"name": "碘化丙啶 PI", "role": "dye", "concentration": "30 µM"}},
	}
	tt := ui.NewTesterWith(func() {
		renderMaterialGroup(v, mats)
	}, 720, 600, ui.TesterOptions{})

	if !tt.HasText("试剂与材料 · 4 项") {
		t.Fatalf("expected grouped summary header")
	}
	if !tt.HasText("展开") {
		t.Fatalf("expected collapsed state for >= 3 materials")
	}
	if tt.HasText("4°C 过夜固定") {
		t.Fatalf("condition text should be hidden while collapsed")
	}

	// Manually expand and verify details render.
	openPtr := v.ensureWidgetBoolInit("mat-grp:m1", false)
	*openPtr = true
	ttExpanded := ui.NewTesterWith(func() {
		renderMaterialGroup(v, mats)
	}, 720, 600, ui.TesterOptions{})
	if !ttExpanded.HasText("收起") {
		t.Fatalf("expected expanded toggle label")
	}
	if !ttExpanded.HasText("2.5% v/v") || !ttExpanded.HasText("4°C 过夜固定") {
		t.Fatalf("expected concentration and condition visible when expanded")
	}
}

func TestScheduleCalendarLocalizationAndNoRawIDs(t *testing.T) {
	cases := []struct {
		raw  string
		want string
		tone components.BadgeVariant
	}{
		{"planned", "待执行", components.BadgeNeutral},
		{"done", "已完成", components.BadgeSuccess},
		{"in_progress", "进行中", components.BadgeAccent},
		{"skipped", "已跳过", components.BadgeNeutral},
		{"delayed", "已顺延", components.BadgeWarning},
		{"shifted", "已顺延", components.BadgeWarning},
	}
	for _, tc := range cases {
		lbl, tone := schedulePhaseStatusLabel(tc.raw)
		if lbl != tc.want || tone != tc.tone {
			t.Fatalf("status %q => (%q, %v), want (%q, %v)", tc.raw, lbl, tone, tc.want, tc.tone)
		}
	}

	model := coreasterdoc.ScheduleCalendarModel{
		Title:     "生物膜 3 日排期",
		Anchor:    "2026-12-23",
		TotalDays: 4,
		Events: []coreasterdoc.ScheduleEvent{
			{ID: "ev-d0-seed", Name: "D0 菌液稀释与接种", DayOffset: 0, TimeOfDay: "09:30", Status: "planned"},
			{ID: "ev-d2-clsm", Name: "D2 CLSM 活死染色", DayOffset: 2, TimeOfDay: "15:30", DependsOn: "ev-d0-seed", Status: "in_progress"},
		},
	}
	if got := resolveSchedulePredecessorName(model.Events, "ev-d0-seed"); got != "D0 菌液稀释与接种" {
		t.Fatalf("unexpected predecessor name: %q", got)
	}

	v := &View{Mode: ModeDesign, ReadOnly: false}
	st := &vizui.ScheduleCalendarState{ID: "cal-1", Model: model, ReadOnly: false, Rev: ui.NewSignal(uint64(1))}
	tt := ui.NewTesterWith(func() {
		tok := theme.GetTokens(ui.Current().Theme())
		v.renderScheduleCalendarUI(tok, st, true)
	}, 900, 600, ui.TesterOptions{})

	if !tt.HasText("待执行") || !tt.HasText("进行中") {
		t.Fatalf("expected localized status badges")
	}
	if !tt.HasText("前置：D0 菌液稀释与接种") {
		t.Fatalf("expected human-readable predecessor phase name")
	}
	if !tt.HasText("-1d") || !tt.HasText("+1d") {
		t.Fatalf("expected compact -1d/+1d shift buttons")
	}
	if tt.HasText("ev-d0-seed") || tt.HasText("ev-d0-seed 顺延+1d") || tt.HasText("依赖 ev-d0-seed") || tt.HasText("planned") {
		t.Fatalf("raw internal IDs or English status enums leaked into UI")
	}
}

func TestSelectInitialActiveOperationIDSkipsScheduleOverview(t *testing.T) {
	ops := []RunOperationRecord{
		{
			OperationID: "cal-overview",
			Kind:        "timer",
			Status:      RunOpPending,
			Wave5:       &RunWave5Record{SubKind: Wave5ScheduleCalendar},
		},
		{
			OperationID: "d0-seed",
			Kind:        "calculator",
			Status:      RunOpPending,
		},
	}
	if got := selectInitialActiveOperationID(ops); got != "d0-seed" {
		t.Fatalf("got active op %q, want d0-seed", got)
	}
}

func TestTimelineFixedTimeAndPassiveWaitNightExclusion(t *testing.T) {
	src := `# 生物膜测试

#@ 接种 {day_offset=0 at=09:30}
` + "```asterlab" + `
kind: timer
id: tm-d0-seed
schema: 1
title: D0 接种
mode: countdown
duration: {value: 30, unit: min}
` + "```" + `

#@ 戊二醛过夜固定 {day_offset=1 at=16:00 action=wait}
` + "```asterlab" + `
kind: timer
id: tm-d1-fix
schema: 1
title: 2.5% 戊二醛 4°C 过夜固定
mode: countdown
action: wait
duration: {value: 16, unit: h}
` + "```" + `

#@ CLSM 活死染色 {day_offset=2 at=15:30}
` + "```asterlab" + `
kind: timer
id: tm-d2-clsm
schema: 1
title: CLSM 活死染色
mode: countdown
duration: {value: 20, unit: min}
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	stepTree := ParseStepTree(src, doc)
	nodes := buildRelativeTimeline(doc, stepTree)
	_, slots, nightHits := solveTimelineFromAnchor(nodes, -1, false, 9*60)

	if nightHits != 0 {
		t.Fatalf("passive overnight wait must not trigger night-work warnings, got nightHits=%d slots=%+v", nightHits, slots)
	}
	foundCLSM := false
	for _, sl := range slots {
		if sl.Node.ID == "tm-d2-clsm" {
			foundCLSM = true
			if sl.StartDay != 2 || sl.StartClock != "15:30" {
				t.Fatalf("CLSM step expected D2 15:30, got D%d %s", sl.StartDay, sl.StartClock)
			}
		}
	}
	if !foundCLSM {
		t.Fatalf("missing tm-d2-clsm slot")
	}
}

func TestStepRefSummaryIncludesPlateAndSubflow(t *testing.T) {
	src := `#@ 实验操作 [D2]
` + "```asterlab" + `
kind: plate
id: D2_treat_clsm_sem_fix
schema: 1
title: D2_treat_clsm_sem_fix
format: 24
groups: {}
` + "```" + `
` + "```asterlab" + `
kind: subflow
id: sf-clsm
schema: 1
title: CLSM 染色子步骤
items:
  - {id: s1, title: 避光孵育 15 min, done: true}
  - {id: s2, title: PBS 轻洗两次, done: false}
` + "```" + `
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	st := ParseStepTree(src, doc)
	if len(st.Flat) == 0 {
		t.Fatalf("expected step node")
	}
	ref := ExtractStepRefSummary(src, st.Flat[0].ID)
	if len(ref.QuickItems) != 2 {
		t.Fatalf("expected 2 quick items (plate + subflow), got %d", len(ref.QuickItems))
	}
	if ref.QuickItems[0].Title != "24 孔板" {
		t.Fatalf("expected raw snake_case plate title humanized, got %q", ref.QuickItems[0].Title)
	}
	if ref.QuickItems[1].Meta != "1/2" {
		t.Fatalf("expected subflow progress 1/2, got %q", ref.QuickItems[1].Meta)
	}
}

func TestParseResilientIsolatesBrokenBlock(t *testing.T) {
	src := `# Resilient Doc

` + "```asterlab" + `
kind: material
id: mat-ok
schema: 1
name: PBS
role: buffer
source: lab_imported
` + "```" + `

` + "```asterlab" + `
kind: broken_unknown_kind
id: bad-1
schema: 1
bad: [unterminated
` + "```" + `
`
	doc, errs := ParseResilient(src)
	if doc == nil {
		t.Fatalf("expected non-nil resilient document")
	}
	if len(errs) == 0 {
		t.Fatalf("expected block parse error")
	}
	foundOK := false
	for _, m := range doc.Modules {
		if m.ID == "mat-ok" {
			foundOK = true
		}
	}
	if !foundOK {
		t.Fatalf("expected valid block mat-ok to survive resilient parse, got modules=%v", doc.Modules)
	}
	if !strings.Contains(errs[0].Message, "") {
		t.Fatalf("unexpected error")
	}
}
