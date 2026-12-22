package asterdoc

import (
	"strings"
	"testing"
	"time"
)

func TestBench_BlockingChecklistGateEnforced(t *testing.T) {
	src := `---
asterml: "2.1"
title: WB Lysis Gate Test
---

` + "```asterlab" + `
kind: step
id: step-lysis
schema: 1
title: 01 细胞裂解
blocks:
  - kind: checklist
    id: chk-lysis
    schema: 1
    items:
      - id: c1
        label: 确认加入 PMSF (1 mM)
        blocking: true
      - id: c2
        label: 备注：预冷离心机
` + "```" + `
`
	t0 := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("wb.asterml", src, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun failed: %v", err)
	}
	if len(run.Operations) != 1 {
		t.Fatalf("expected 1 operation, got %d", len(run.Operations))
	}
	op := run.Operations[0]
	if len(op.CheckItems) != 2 {
		t.Fatalf("expected 2 checklist items, got %d", len(op.CheckItems))
	}
	if !op.CheckItems[0].Required {
		t.Fatalf("expected blocking:true item to set Required=true, got %+v", op.CheckItems[0])
	}
	if op.CheckItems[1].Required {
		t.Fatalf("expected non-blocking item to have Required=false, got %+v", op.CheckItems[1])
	}

	// Must block completion while blocking item is unchecked and note is empty.
	if err := CompleteRunOperation(run, op.OperationID, nil, "", t0.Add(time.Minute)); err == nil {
		t.Fatalf("expected unchecked blocking:true item to reject completion")
	}

	// Check the blocking item -> completion succeeds cleanly.
	if err := ToggleRunChecklistItem(run, op.OperationID, "c1", t0.Add(2*time.Minute)); err != nil {
		t.Fatalf("ToggleRunChecklistItem failed: %v", err)
	}
	if err := CompleteRunOperation(run, op.OperationID, nil, "", t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("expected completion to succeed after checking blocking item, got: %v", err)
	}
}

func TestBench_ExtractStepRefSummaryAndRecordParamActual(t *testing.T) {
	src := `---
asterml: "2.1"
title: CST Western Blot 2-Day
---

` + "```asterlab" + `
kind: material
id: mat-lysis
schema: 1
name: 1× RIPA 裂解液
role: treatment
condition: 冰上预冷，现配 1 mM PMSF
source: built_in
` + "```" + `

` + "```asterlab" + `
kind: material
id: mat-bsa
schema: 1
name: 5% BSA 封闭液
role: treatment
condition: 磷酸化抗体禁用脱脂牛奶
source: built_in
` + "```" + `

` + "```asterlab" + `
kind: step
id: step-transfer
schema: 1
title: 02 转膜与上样
blocks:
  - kind: prose
    id: prose-warn
    schema: 1
    title: 关键防错提醒
    tone: warning
    body: p-AKT 检测请使用 5% BSA，勿用牛奶封闭。
  - kind: param_table
    id: pt-load
    schema: 1
    title: 上样与转膜参数
    rows:
      - key: lysate_ug
        label: 蛋白上样量
        value: 30
        unit: µg
        record_actual: true
      - key: voltage
        label: 转膜电压
        value: 100
        unit: V
        record_actual: false
  - kind: timer
    id: tm-transfer
    schema: 1
    title: 湿转计时
    mode: countdown
    duration: {value: 90, unit: min}
` + "```" + `

` + "```asterlab" + `
kind: step
id: step-calm
schema: 1
title: 03 常规漂洗
blocks:
  - kind: prose
    id: prose-tip
    schema: 1
    tone: tip
    body: 温和摇床漂洗。
` + "```" + `
`
	if _, pErr := Parse(src); pErr != nil {
		t.Fatalf("Parse failed: %v", pErr)
	}
	ref := ExtractStepRefSummary(src, "step-transfer")
	if len(ref.Materials) != 2 {
		t.Fatalf("expected 2 doc-level materials, got %d: %+v", len(ref.Materials), ref.Materials)
	}
	if ref.Materials[0].Name != "1× RIPA 裂解液" || !strings.Contains(ref.Materials[0].Condition, "PMSF") {
		t.Fatalf("unexpected material[0]: %+v", ref.Materials[0])
	}
	if len(ref.StepProse) != 1 || ref.StepProse[0].Tone != "warning" || !strings.Contains(ref.StepProse[0].Body, "5% BSA") {
		t.Fatalf("unexpected step prose: %+v", ref.StepProse)
	}
	if len(ref.StepParams) != 2 {
		t.Fatalf("expected 2 step params, got %d: %+v", len(ref.StepParams), ref.StepParams)
	}
	if ref.StepParams[0].Key != "lysate_ug" || ref.StepParams[0].PlannedValue != "30" || ref.StepParams[0].Unit != "µg" || !ref.StepParams[0].RecordActual {
		t.Fatalf("unexpected param[0]: %+v", ref.StepParams[0])
	}
	if ref.StepParams[1].RecordActual {
		t.Fatalf("expected param[1] RecordActual=false")
	}
	if !ref.ShouldAutoExpand() {
		t.Fatalf("expected warning prose + record_actual param to auto-expand")
	}

	calmRef := ExtractStepRefSummary(src, "step-calm")
	if calmRef.ShouldAutoExpand() {
		t.Fatalf("expected tip-only step without record_actual to stay collapsed by default")
	}

	t0 := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("wb.asterml", src, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun failed: %v", err)
	}
	if err := RecordRunParamActual(run, "tm-transfer", "pt-load", "lysate_ug", "28.5", t0.Add(time.Minute)); err != nil {
		t.Fatalf("RecordRunParamActual failed: %v", err)
	}
	op, _ := findRunOperation(run, "tm-transfer")
	if got := op.ActualInputs["param:pt-load:lysate_ug"]; got != "28.5" {
		t.Fatalf("expected ActualInputs[param:pt-load:lysate_ug]=28.5, got %v", got)
	}
	if err := RecordRunParamActual(run, "tm-transfer", "pt-load", "lysate_ug", "", t0.Add(2*time.Minute)); err != nil {
		t.Fatalf("clearing param actual failed: %v", err)
	}
	if _, exists := op.ActualInputs["param:pt-load:lysate_ug"]; exists {
		t.Fatalf("expected empty value to delete param actual key")
	}
}

func TestBench_TimerModesAndWallClockRecovery(t *testing.T) {
	src := `---
asterml: "2.1"
title: Multi-Mode Timer Protocol
---

` + "```asterlab" + `
kind: timer
id: tm-count
schema: 1
title: 室温封闭
mode: countdown
action: active
duration: {value: 30, unit: min}
` + "```" + `

` + "```asterlab" + `
kind: timer
id: tm-window
schema: 1
title: 一抗 4℃ 过夜
mode: window
anchor: tm-count
offset: {value: 16, unit: h}
` + "```" + `

` + "```asterlab" + `
kind: timer
id: tm-cycle
schema: 1
title: TBST 洗膜
mode: cycle
rounds: 3
action: wait
phases:
  - name: 洗膜
    duration: {value: 5, unit: min}
` + "```" + `
`
	t0 := time.Date(2026, 12, 22, 18, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("timers.asterml", src, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun failed: %v", err)
	}
	if len(run.Operations) != 3 {
		t.Fatalf("expected 3 timer ops, got %d", len(run.Operations))
	}

	opCount, _ := findRunOperation(run, "tm-count")
	if opCount.Timer.PlannedSec != 1800 || opCount.Timer.ActionKind != "hands_on" || opCount.Timer.Status != "idle" {
		t.Fatalf("unexpected countdown timer: %+v", opCount.Timer)
	}
	opWin, _ := findRunOperation(run, "tm-window")
	if opWin.Timer.PlannedSec != 57600 || opWin.Timer.ActionKind != "wait" {
		t.Fatalf("expected window timer 57600s & wait, got %+v", opWin.Timer)
	}
	opCycle, _ := findRunOperation(run, "tm-cycle")
	if opCycle.Timer.PlannedSec != 900 || opCycle.Timer.ActionKind != "wait" {
		t.Fatalf("expected cycle timer 900s (3×5min) & wait, got %+v", opCycle.Timer)
	}

	// Start -> Pause -> Resume -> Complete with overtime wall-clock recovery
	if err := StartRunTimer(run, "tm-cycle", t0); err != nil {
		t.Fatalf("StartRunTimer failed: %v", err)
	}
	if got := RunTimerElapsedSec(opCycle.Timer, t0.Add(5*time.Minute)); got != 300 {
		t.Fatalf("expected 300s elapsed while running, got %d", got)
	}
	if err := PauseRunTimer(run, "tm-cycle", t0.Add(5*time.Minute)); err != nil {
		t.Fatalf("PauseRunTimer failed: %v", err)
	}
	if opCycle.Timer.Status != "paused" || opCycle.Timer.AccumulatedSec != 300 || opCycle.Timer.StartedAt != nil {
		t.Fatalf("unexpected paused state: %+v", opCycle.Timer)
	}
	// Pause doesn't advance time
	if got := RunTimerElapsedSec(opCycle.Timer, t0.Add(15*time.Minute)); got != 300 {
		t.Fatalf("expected paused timer to hold at 300s, got %d", got)
	}
	if err := StartRunTimer(run, "tm-cycle", t0.Add(15*time.Minute)); err != nil {
		t.Fatalf("Resume StartRunTimer failed: %v", err)
	}
	// Run 12 more minutes (total 17 min = 1020s, overtime = 120s over 900s)
	if err := CompleteRunTimer(run, "tm-cycle", t0.Add(27*time.Minute)); err != nil {
		t.Fatalf("CompleteRunTimer failed: %v", err)
	}
	if opCycle.Timer.Status != "completed" || opCycle.Timer.ActualSec == nil || *opCycle.Timer.ActualSec != 1020 {
		t.Fatalf("expected completed actualSec=1020, got %+v", opCycle.Timer)
	}
	if opCycle.Timer.OvertimeSec != 120 {
		t.Fatalf("expected overtimeSec=120, got %d", opCycle.Timer.OvertimeSec)
	}
	if len(run.Deviations) != 1 || run.Deviations[0].Kind != "timer_overtime" {
		t.Fatalf("expected timer_overtime deviation recorded, got %+v", run.Deviations)
	}
}

func TestBench_MultiDayResumeKPIsAndConclusionMarkdown(t *testing.T) {
	d0, d3 := 0, 3
	t0 := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	c0 := t0.Add(30 * time.Minute)
	run := &ScientificRun{
		RunID:     "run-md-test",
		RunNumber: 2,
		Status:    RunStatusRunning,
		StartedAt: t0,
		Operations: []RunOperationRecord{
			{
				OperationID: "op-d0",
				Title:       "D0 接种",
				Kind:        "step",
				ContainerID: "plate-1",
				DayOffset:   &d0,
				Status:      RunOpCompleted,
				CompletedAt: &c0,
				Amendments:  []RunAmendmentRecord{{ID: "a1", Field: "actual", Reason: "复核"}},
			},
			{
				OperationID: "op-d3-a",
				Title:       "D3 换液",
				Kind:        "timer",
				ContainerID: "plate-1",
				DayOffset:   &d3,
				Status:      RunOpPending,
				Timer:       &RunTimerRecord{PlannedSec: 900, OvertimeSec: 360},
			},
			{
				OperationID: "op-d3-b",
				Title:       "D3 拍图",
				Kind:        "step",
				ContainerID: "plate-1",
				DayOffset:   &d3,
				Status:      RunOpPending,
			},
		},
		ActiveOperationID: "op-d3-a",
		WellStatuses: map[string]map[string]RunWellStatusRecord{
			"plate-1": {
				"B4": {ContainerID: "plate-1", WellID: "B4", ExcludeFromAnalysis: true, ExcludeFromOps: []string{"op-d3-a"}},
				"C2": {ContainerID: "plate-1", WellID: "C2", ExcludeFromAnalysis: true},
			},
		},
		ExcludedWellsByPlate: map[string][]string{"plate-1": {"B4"}},
		Deviations: []RunDeviationRecord{
			{ID: "d1", OperationID: "op-d3-a", Kind: "timer_overtime", Content: "超时 6m", RecordedAt: c0},
		},
		Conclusion:        "处理组活性显著下降，建议验证低浓度梯度。",
		NextIterationNote: "将一抗稀释度由 1:1000 调至 1:2000 降低背景。",
	}

	// Resume summary 2h 15m after D0 completion
	res := BuildRunResumeSummary(run, c0.Add(2*time.Hour+15*time.Minute))
	if !res.HasLastCompleted || res.LastTitle != "D0 接种" || res.ElapsedText != "2h 15m 前" {
		t.Fatalf("unexpected resume summary: %+v", res)
	}
	if res.ActiveDay == nil || *res.ActiveDay != 3 || res.DayPendingCount != 2 {
		t.Fatalf("expected active day D3 with 2 pending ops, got %+v", res)
	}
	if !strings.Contains(res.SummaryText, "上次完成：D0 接种（2h 15m 前）") || !strings.Contains(res.SummaryText, "D3 待办 2 项") {
		t.Fatalf("unexpected resume text: %q", res.SummaryText)
	}

	// First-run summary before any completion
	fresh := &ScientificRun{
		RunID: "run-fresh",
		Operations: []RunOperationRecord{
			{OperationID: "o1", DayOffset: &d0, Status: RunOpPending},
			{OperationID: "o2", DayOffset: &d3, Status: RunOpPending},
		},
		ActiveOperationID: "o1",
	}
	freshRes := BuildRunResumeSummary(fresh, t0)
	if freshRes.HasLastCompleted || !strings.Contains(freshRes.SummaryText, "首次执行") || !strings.Contains(freshRes.SummaryText, "D0 待办 1 项") {
		t.Fatalf("unexpected fresh resume summary: %+v", freshRes)
	}

	// Review KPIs (B4 deduplicated across ExcludedWellsByPlate, AnalysisExcluded, and OpExcluded -> 2 total)
	rev := BuildRunReviewSummary(run, "")
	kpis := ComputeRunReviewKPIs(rev, run)
	if kpis.DeviationCount != 1 || kpis.MaxOvertimeSec != 360 || kpis.ExcludedUnitCount != 2 || kpis.AmendmentCount != 1 || kpis.CompletedCount != 1 || kpis.TotalCount != 3 {
		t.Fatalf("unexpected KPIs: %+v", kpis)
	}

	// Conclusion Markdown export
	md := FormatRunConclusionMarkdown(run)
	if !strings.Contains(md, "复盘结论与下次改进") || !strings.Contains(md, run.Conclusion) || !strings.Contains(md, run.NextIterationNote) {
		t.Fatalf("unexpected conclusion markdown: %q", md)
	}
	if got := FormatRunConclusionMarkdown(&ScientificRun{}); got != "" {
		t.Fatalf("expected empty conclusion markdown when both fields empty, got %q", got)
	}
}
