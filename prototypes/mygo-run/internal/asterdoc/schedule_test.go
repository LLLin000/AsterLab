package asterdoc

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestParamReactiveTimerAndStartedInstanceLock(t *testing.T) {
	src := `---
asterml: "2.1"
title: 参数联动计时测试
scheduled_date: "2026-12-07"
start_time: "09:00"
---

` + "```asterlab\n" +
		"kind: param_table\nid: pt1\nschema: 1\nrows:\n  - key: wait_h\n    label: 平衡时间\n    value: 24\n    unit: h\n  - key: mix_min\n    label: 混匀时间\n    value: 15\n    unit: min\n```\n\n" +
		"#@ 样本准备 {#t0}\n- [ ] 准备样本\n\n" +
		"#@ 未启动平衡 {wait}\n" +
		"```asterlab\n" +
		"kind: timer\nid: tm_unstarted\nschema: 1\nmode: window\nanchor: t0\noffset: \"@param.wait_h\"\nstatus: idle\n```\n\n" +
		"#@ 已启动混匀\n" +
		"```asterlab\n" +
		"kind: timer\nid: tm_started\nschema: 1\nmode: countdown\nduration:\n  value: 15\n  unit: min\n  ref: \"@param.mix_min\"\nstatus: running\nstarted_at: \"2026-12-07T09:10:00+08:00\"\n```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 7, 9, 30, 0, 0, loc)
	proj := ProjectSchedule(doc, nil, now)

	// Unstarted window timer reflects 24h; started timer reflects locked 15m (900s)
	if proj.Steps[1].DurationSec != 24*3600 {
		t.Fatalf("expected unstarted wait step DurationSec=86400, got %d", proj.Steps[1].DurationSec)
	}
	if proj.Steps[1].PlannedAt.Day() != 8 || proj.Steps[1].PlannedAt.Hour() != 9 {
		t.Fatalf("expected unstarted wait PlannedAt 2026-12-08 09:00, got %v", proj.Steps[1].PlannedAt)
	}
	if proj.Steps[2].DurationSec != 15*60 {
		t.Fatalf("expected started step DurationSec=900, got %d", proj.Steps[2].DurationSec)
	}

	// Mutate param_table: wait_h 24 -> 48, mix_min 15 -> 30
	mutated := strings.ReplaceAll(src, "value: 24", "value: 48")
	mutated = strings.ReplaceAll(mutated, "value: 15\n    unit: min", "value: 30\n    unit: min")
	doc2, err := Parse(mutated)
	if err != nil {
		t.Fatalf("Parse mutated failed: %v", err)
	}
	proj2 := ProjectSchedule(doc2, nil, now)

	// Unstarted timer & dependent schedule MUST update to 48h (Dec 9 09:00)
	if proj2.Steps[1].DurationSec != 48*3600 {
		t.Fatalf("expected unstarted timer to update to 48h (172800s), got %d", proj2.Steps[1].DurationSec)
	}
	if proj2.Steps[1].PlannedAt.Day() != 9 || proj2.Steps[1].PlannedAt.Hour() != 9 {
		t.Fatalf("expected unstarted PlannedAt 2026-12-09 09:00, got %v", proj2.Steps[1].PlannedAt)
	}
	// Already-started timer MUST stay locked at 15 min (900s), NOT jump to 30 min!
	if proj2.Steps[2].DurationSec != 15*60 {
		t.Fatalf("started timer instance was silently mutated! got %ds, want 900s", proj2.Steps[2].DurationSec)
	}
}

func TestForecastPropagationPreservesPlannedAt(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	// Planned Monday 09:00; T0 actually started Monday 11:00 (2h late).
	src := `---
asterml: "2.1"
title: 跨天延迟预测测试
scheduled_date: "2026-12-07"
start_time: "09:00"
---

#@ 样本准备 {#t0}
- [x] 样本制备完成
` + "```asterlab\n" +
		"kind: timer\nid: tm_prep\nschema: 1\nmode: countdown\nanchor: t0\nduration:\n  value: 10\n  unit: min\nstatus: completed\nstarted_at: \"2026-12-07T11:00:00+08:00\"\ncompleted_at: \"2026-12-07T11:10:00+08:00\"\n```\n\n" +
		"#@ 材料平衡 {wait after=t0+24h}\n" +
		"静置平衡 24 h。\n\n" +
		"#@ 仪器检测 {after=t0+24h}\n" +
		"- [ ] 上机检测\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, loc)
	proj := ProjectSchedule(doc, nil, now)

	detect := proj.Steps[2]
	if detect.PlannedAt.Day() != 8 || detect.PlannedAt.Hour() != 9 {
		t.Fatalf("PlannedAt must stay original Tuesday 09:00, got %v", detect.PlannedAt)
	}
	if detect.ForecastAt.Day() != 8 || detect.ForecastAt.Hour() != 11 {
		t.Fatalf("ForecastAt must shift +2h to Tuesday 11:00, got %v", detect.ForecastAt)
	}
}

func TestTimerExpiryDoesNotAutoCompleteStep(t *testing.T) {
	src := `---
asterml: "2.1"
title: 计时到期不自动完成步骤
scheduled_date: "2026-12-07"
---

#@ 孵育步骤
` + "```asterlab\n" +
		"kind: timer\nid: tm1\nschema: 1\nmode: countdown\nduration:\n  value: 5\n  unit: min\nstatus: completed\nstarted_at: \"2026-12-07T09:00:00+08:00\"\ncompleted_at: \"2026-12-07T09:05:00+08:00\"\n```\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	proj := ProjectSchedule(doc, nil, time.Now())
	if len(proj.Steps) != 1 {
		t.Fatalf("expected 1 step, got %d", len(proj.Steps))
	}
	if proj.Steps[0].Status == StepCompleted {
		t.Fatalf("expired/completed timer must NEVER auto-complete step status")
	}
	if proj.Steps[0].Status != StepInProgress {
		t.Fatalf("expected step status in_progress after timer ran, got %q", proj.Steps[0].Status)
	}
}

func TestPureTextStepScheduleAndCompletion(t *testing.T) {
	src := `---
asterml: "2.1"
title: 纯文字步骤测试
scheduled_date: "2026-12-07"
start_time: "14:00"
---

#@ 整理实验数据 {window=14:00-16:00}

整理本次测量结果，检查原始文件。
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 7, 14, 15, 0, 0, loc)
	proj := ProjectSchedule(doc, nil, now)
	st := proj.Steps[0]
	if st.ActionKind != ActionActive {
		t.Fatalf("window step with prose should be ActionActive, got %q", st.ActionKind)
	}
	if st.TimeConstraint != TimeWindow || st.PlannedAt.Hour() != 14 || st.WindowEnd.Hour() != 16 {
		t.Fatalf("expected TimeWindow 14:00-16:00, got %+v", st)
	}
	if st.Status != StepPending {
		t.Fatalf("expected initial pending status, got %q", st.Status)
	}

	updated, err := SetStepStatusInSource(src, st.StepID, StepCompleted)
	if err != nil {
		t.Fatalf("SetStepStatusInSource failed: %v", err)
	}
	doc2, _ := Parse(updated)
	proj2 := ProjectSchedule(doc2, nil, now)
	if proj2.Steps[0].Status != StepCompleted {
		t.Fatalf("expected StepCompleted after SetStepStatusInSource, got %q\nsrc:\n%s", proj2.Steps[0].Status, updated)
	}
}

func TestSelectResumeStepHumanFirstAndPreviewReschedule(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	src := `---
asterml: "2.1"
title: 人工优先落点与改期预览
scheduled_date: "2026-12-07"
start_time: "09:00"
---

#@ 准备 {#t0}
- [x] 准备完毕
` + "```asterlab\n" +
		"kind: timer\nid: tm_done\nschema: 1\nmode: countdown\nduration:\n  value: 5\n  unit: min\nstatus: completed\nstarted_at: \"2026-12-07T09:05:00+08:00\"\n```\n\n" +
		"#@ 长周期平衡 {wait after=t0+48h}\n" +
		"```asterlab\n" +
		"kind: timer\nid: tm_wait\nschema: 1\nmode: window\nanchor: t0\noffset:\n  value: 48\n  unit: h\nstatus: running\nstarted_at: \"2026-12-07T09:10:00+08:00\"\n```\n\n" +
		"#@ 今日仪器检测 {at=14:00}\n" +
		"- [ ] 今日必须人工检测\n"

	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 13, 50, 0, 0, loc)
	proj := ProjectSchedule(doc, nil, now)

	// Mark step 1 explicitly completed so step 2 (running wait) vs step 3 (due human action) compete.
	src2, _ := SetStepStatusInSource(src, proj.Steps[0].StepID, StepCompleted)
	doc2, _ := Parse(src2)
	proj2 := ProjectSchedule(doc2, nil, now)

	resume := SelectResumeStep(proj2, now)
	if resume == nil || resume.Title != "今日仪器检测" {
		t.Fatalf("SelectResumeStep should prioritize human-actionable step over passive running wait timer, got %+v", resume)
	}

	// PreviewReschedule to 2026-12-08 10:00: step 3 shifts, step 1 ActualAt stays Dec 7 09:05!
	prev := PreviewReschedule(doc2, nil, "2026-12-08", "10:00", now)
	if prev.Steps[0].ActualAt.Day() != 7 || prev.Steps[0].ActualAt.Hour() != 9 {
		t.Fatalf("PreviewReschedule must NOT alter already-recorded ActualAt, got %v", prev.Steps[0].ActualAt)
	}
	if prev.Steps[2].PlannedAt.Day() != 8 || prev.Steps[2].PlannedAt.Hour() != 14 {
		t.Fatalf("expected step 3 PlannedAt date to shift to Dec 8 14:00, got %v", prev.Steps[2].PlannedAt)
	}
}

func BenchmarkSciGraphAndProjectSchedule(b *testing.B) {
	makeDoc := func(nSteps int) string {
		var sb strings.Builder
		sb.WriteString("---\nasterml: \"2.1\"\ntitle: Benchmark\nscheduled_date: \"2026-12-07\"\nstart_time: \"09:00\"\n---\n\n")
		sb.WriteString("```asterlab\nkind: param_table\nid: pt1\nschema: 1\nrows:\n  - key: wait_h\n    label: 等待\n    value: 24\n    unit: h\n```\n\n")
		for i := 1; i <= nSteps; i++ {
			if i == 1 {
				sb.WriteString("#@ 步骤 1 {#t0}\n- [ ] 操作 1\n\n")
			} else {
				sb.WriteString(fmt.Sprintf("#@ 步骤 %d {after=t0+%dh}\n- [ ] 操作 %d\n> [!obs] 10:00 · 记录 %d\n\n", i, i, i, i))
			}
		}
		return sb.String()
	}

	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	for _, n := range []int{2, 4, 12} {
		src := makeDoc(n)
		b.Run(fmt.Sprintf("steps_%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				doc, err := Parse(src)
				if err != nil {
					b.Fatal(err)
				}
				g := BuildSciGraph(doc)
				_ = ProjectSchedule(doc, g, now)
			}
		})
	}
}

func TestAppendStepObservationInSourcePreservesProse(t *testing.T) {
	src := "---\nasterml: \"2.1\"\ntitle: 观察测试\n---\n\n#@ 步骤一\n- [ ] 原始操作 A\n\n#@ 步骤二\n纯文字操作说明。\n"
	ts := time.Date(2026, 12, 7, 10, 42, 0, 0, time.Local)
	s1, err := AppendStepObservationInSource(src, "step-1", "observation", "溶液轻微浑浊", ts)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := AppendStepObservationInSource(s1, "step-2", "deviation", "温度偏高 0.5°C", ts.Add(15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s2, "- [ ] 原始操作 A") || !strings.Contains(s2, "纯文字操作说明。") {
		t.Fatalf("original prose/checklist modified:\n%s", s2)
	}
	doc, err := Parse(s2)
	if err != nil {
		t.Fatal(err)
	}
	proj := ProjectSchedule(doc, nil, ts)
	if len(proj.Observations) != 2 {
		t.Fatalf("expected 2 observations, got %+v", proj.Observations)
	}
	if proj.Observations[0].StepID != "step-1" || proj.Observations[0].Kind != "observation" || proj.Observations[0].Content != "溶液轻微浑浊" {
		t.Fatalf("obs[0] mismatch: %+v", proj.Observations[0])
	}
	if proj.Observations[1].StepID != "step-2" || proj.Observations[1].Kind != "deviation" || proj.Observations[1].Content != "温度偏高 0.5°C" {
		t.Fatalf("obs[1] mismatch: %+v", proj.Observations[1])
	}
}
