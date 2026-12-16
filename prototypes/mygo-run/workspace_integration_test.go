package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
)

func TestPhase2WorkspaceIntegration(t *testing.T) {
	vRoot := t.TempDir()
	sh := &shell.Shell{
		TodayDate:          "2026-12-07",
		SelectedDate:       "2026-12-07",
		DefaultPlateFormat: 96,
		DefaultExcessPct:   20,
	}
	a := &app{shell: sh}
	a.installCrashGuard()
	if err := a.initVaultWorkspace(vRoot); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}
	a.wireRecoveryHost()

	src := `---
asterml: "2.1"
title: 跨天水凝胶评价
scheduled_date: "2026-12-07"
start_time: "09:00"
stage: "in_progress"
---

#@ 样本准备 {#t0}
- [x] 制备水凝胶样本
` + "```asterlab\nkind: timer\nid: tm_prep\nschema: 1\nmode: countdown\nanchor: t0\nduration:\n  value: 15\n  unit: min\nstatus: completed\nstarted_at: \"2026-12-07T09:05:00+08:00\"\n```\n\n" +
		"#@ 材料平衡 {wait after=t0+24h}\n" +
		"```asterlab\nkind: timer\nid: tm_wait\nschema: 1\nmode: window\nanchor: t0\noffset:\n  value: 24\n  unit: h\nstatus: running\nstarted_at: \"2026-12-07T09:20:00+08:00\"\n```\n\n" +
		"#@ 今日仪器检测 {#step_detect at=14:00}\n" +
		"- [ ] 上机检测记录数据\n"

	// Mark step 1 completed so human-first resume skips it and picks #step_detect
	var err error
	src, err = asterdoc.SetStepStatusInSource(src, "t0", asterdoc.StepCompleted)
	if err != nil {
		t.Fatal(err)
	}

	entry, err := a.vault.CreateExperiment("Proj", "跨天水凝胶评价", "2026-12-07", src)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	a.refreshVaultTreeAndCalendar()

	// 1. Verify cross-day derived step projected onto 2026-12-08 & primary item has DurationMin + ResumeStepID
	foundPrimary := false
	foundCrossDay := false
	for _, exp := range a.shell.Experiments {
		if exp.FilePath != entry.RelPath {
			continue
		}
		if !exp.IsDerivedStep && exp.Date == "2026-12-07" {
			foundPrimary = true
			if exp.DurationMin <= 0 {
				t.Fatalf("expected primary ExperimentItem DurationMin > 0, got %d", exp.DurationMin)
			}
			if exp.ResumeStepID != "step_detect" {
				t.Fatalf("expected human-first ResumeStepID='step_detect', got %q", exp.ResumeStepID)
			}
		}
		if exp.IsDerivedStep && exp.Date == "2026-12-08" {
			foundCrossDay = true
		}
	}
	if !foundPrimary || !foundCrossDay {
		t.Fatalf("expected primary (12-07) and cross-day (12-08) items, got %+v", a.shell.Experiments)
	}

	// 2. Open in ModeEdit first, then dispatch OpenModeLab intent -> switches to ModeLab & sets scrollToStepID
	a.openVaultFileInActivePane(entry.RelPath, entry.Title)
	if tab := a.shell.ActiveTab(); tab == nil || tab.Mode != shell.ModeEdit {
		t.Fatalf("expected initial ModeEdit from file tree, got %+v", tab)
	}
	a.openVaultIntentInActivePane(shell.OpenExperimentIntent{
		FilePath: entry.RelPath,
		Title:    entry.Title,
		Mode:     shell.OpenModeLab,
	})
	if tab := a.shell.ActiveTab(); tab == nil || tab.Mode != shell.ModeLab {
		t.Fatalf("expected ModeLab after resume intent, got %+v", tab)
	}
	if a.scrollToStepID != "step_detect" {
		t.Fatalf("expected scrollToStepID='step_detect', got %q", a.scrollToStepID)
	}

	// 3. PreviewReschedule & rescheduleExperiment to 2026-12-09 10:00
	preview := a.previewExperimentReschedule(entry.RelPath, "2026-12-09", "10:00")
	if !strings.Contains(preview, "已实际发生") {
		t.Fatalf("expected reschedule preview to preserve already-occurred ActualAt step, got:\n%s", preview)
	}
	a.rescheduleExperiment(entry.RelPath, "2026-12-09", "10:00")
	rawBytes, err := os.ReadFile(a.vault.AbsPath(entry.RelPath))
	if err != nil {
		t.Fatal(err)
	}
	fm, _, _ := asterdoc.ScanFrontmatter(string(rawBytes))
	if fm.ScheduledDate != "2026-12-09" || fm.StartTime != "10:00" {
		t.Fatalf("expected rescheduled frontmatter 2026-12-09 10:00, got %+v", fm)
	}
}

func TestPhase3ExecutionObservationAndPlanVsActualRestartRecovery(t *testing.T) {
	vRoot := t.TempDir()
	sh := &shell.Shell{
		TodayDate:          "2026-12-07",
		SelectedDate:       "2026-12-07",
		DefaultPlateFormat: 96,
		DefaultExcessPct:   20,
	}
	a := &app{shell: sh}
	a.installCrashGuard()
	if err := a.initVaultWorkspace(vRoot); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}
	a.wireRecoveryHost()

	origPlan := "---\nasterml: \"2.1\"\ntitle: 观察与回顾闭环测试\nscheduled_date: \"2026-12-07\"\nstart_time: \"09:00\"\nstage: \"planned\"\n---\n\n#@ 配制处理液 {#step_prep}\n- [ ] 配制 10 mL 工作液\n\n#@ 整理实验数据 {#step_data}\n整理本次测量结果，检查原始文件。\n"
	entry, err := a.vault.CreateExperiment("Proj", "观察与回顾闭环测试", "2026-12-07", origPlan)
	if err != nil {
		t.Fatal(err)
	}
	a.refreshVaultTreeAndCalendar()

	// 1. Bare ModeLab browsing MUST NOT promote stage or pin plan_snapshot
	a.openVaultIntentInActivePane(shell.OpenExperimentIntent{
		FilePath: entry.RelPath,
		Title:    entry.Title,
		Mode:     shell.OpenModeLab,
	})
	raw0, _ := os.ReadFile(a.vault.AbsPath(entry.RelPath))
	fm0, _, _ := asterdoc.ScanFrontmatter(string(raw0))
	if fm0.Stage != "planned" || fm0.PlanSnapshot != "" {
		t.Fatalf("bare ModeLab browsing must NOT mutate stage/plan_snapshot, got %+v", fm0)
	}

	// 2. First real execution action: in-situ deviation observation + pure-text step completion
	if err := a.appendStepObservation(entry.RelPath, "step_prep", "deviation", "样本出现轻微絮状沉淀"); err != nil {
		t.Fatalf("appendStepObservation: %v", err)
	}
	if err := a.setStepStatus(entry.RelPath, "step_data", asterdoc.StepCompleted); err != nil {
		t.Fatalf("setStepStatus: %v", err)
	}

	raw1, _ := os.ReadFile(a.vault.AbsPath(entry.RelPath))
	fm1, _, _ := asterdoc.ScanFrontmatter(string(raw1))
	if fm1.Stage != "in_progress" || fm1.PlanSnapshot == "" {
		t.Fatalf("expected stage=in_progress and pinned plan_snapshot after first action, got %+v", fm1)
	}
	if !strings.Contains(string(raw1), "- [ ] 配制 10 mL 工作液") || !strings.Contains(string(raw1), "整理本次测量结果") {
		t.Fatalf("original plan prose was altered:\n%s", string(raw1))
	}

	// 3. Full restart simulation: fresh app + VaultIndex rebuild
	sh2 := &shell.Shell{TodayDate: "2026-12-08", SelectedDate: "2026-12-08"}
	a2 := &app{shell: sh2}
	a2.installCrashGuard()
	if err := a2.initVaultWorkspace(vRoot); err != nil {
		t.Fatalf("restart initVaultWorkspace: %v", err)
	}
	a2.wireRecoveryHost()

	hits := a2.vaultIndex.SearchFullText("絮状沉淀", 10)
	if len(hits) != 1 || hits[0].RelPath != entry.RelPath {
		t.Fatalf("expected SearchFullText after restart to find observation, got %+v", hits)
	}
	ld2, err := a2.docStore.Open(entry.RelPath)
	if err != nil || ld2.Parsed == nil {
		t.Fatalf("docStore.Open after restart: %v", err)
	}
	proj2 := asterdoc.ProjectSchedule(ld2.Parsed, nil, time.Now())
	if len(proj2.Observations) != 1 || proj2.Observations[0].Content != "样本出现轻微絮状沉淀" || proj2.Observations[0].Kind != "deviation" {
		t.Fatalf("observation lost or corrupted after restart: %+v", proj2.Observations)
	}
	if proj2.Steps[1].Status != asterdoc.StepCompleted {
		t.Fatalf("pure-text step completion lost after restart: %+v", proj2.Steps[1])
	}
	pinnedPlan, ok := a2.loadPinnedPlanSnapshot(entry.RelPath, fm1.PlanSnapshot)
	if !ok || !strings.Contains(pinnedPlan, "stage: planned") || strings.Contains(pinnedPlan, "絮状沉淀") {
		t.Fatalf("pinned plan snapshot missing or polluted: ok=%v\n%s", ok, pinnedPlan)
	}
}

func TestPhase4PantryVivariumReverseLookupAndJump(t *testing.T) {
	vRoot := t.TempDir()
	sh := &shell.Shell{TodayDate: "2026-12-03", SelectedDate: "2026-12-03"}
	a := &app{shell: sh}
	a.installCrashGuard()
	if err := a.initVaultWorkspace(vRoot); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}

	docSrc := `---
title: "HAMA-Van 动物抗菌实验"
scheduled_date: "2026-12-03"
stage: "in_progress"
---

# 1. 给药处理 {#step_dose at="10:00"}

使用试剂 @pantry.P-01 对笼位 @cage.C-01 小鼠进行局部给药。
`
	entry, err := a.vault.CreateExperiment("2026", "HAMA-Van 动物抗菌实验", "2026-12-03", docSrc)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	if err := a.vaultIndex.Refresh(); err != nil {
		t.Fatalf("vaultIndex.Refresh: %v", err)
	}
	a.tools = a.newToolsWorkspace()

	pDocs := a.tools.Callbacks.LinkedDocsForPantry("P-01")
	if len(pDocs) != 1 || pDocs[0].RelPath != entry.RelPath {
		t.Fatalf("expected LinkedDocsForPantry(P-01) to hit %q, got %+v", entry.RelPath, pDocs)
	}
	cDocs := a.tools.Callbacks.LinkedDocsForCage("C-01")
	if len(cDocs) != 1 || cDocs[0].RelPath != entry.RelPath {
		t.Fatalf("expected LinkedDocsForCage(C-01) to hit %q, got %+v", entry.RelPath, cDocs)
	}

	a.tools.Callbacks.OnOpenLinkedDoc(pDocs[0].RelPath, pDocs[0].Title)
	pane := a.shell.ActivePane()
	if pane == nil || len(pane.Tabs) == 0 {
		t.Fatalf("expected active tab after OnOpenLinkedDoc")
	}
	var activeTab *shell.WorkspaceTab
	for i := range pane.Tabs {
		if pane.Tabs[i].ID == pane.ActiveTabID {
			activeTab = &pane.Tabs[i]
			break
		}
	}
	if activeTab == nil || activeTab.FilePath != entry.RelPath || activeTab.Mode != shell.ModeEdit {
		t.Fatalf("expected active tab %q in ModeEdit, got %+v", entry.RelPath, activeTab)
	}
}

func TestHardeningSaveFailureInjectionDoesNotPolluteIndexOrMemory(t *testing.T) {
	vRoot := t.TempDir()
	sh := &shell.Shell{TodayDate: "2026-12-03", SelectedDate: "2026-12-03"}
	a := &app{shell: sh}
	a.installCrashGuard()
	if err := a.initVaultWorkspace(vRoot); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}
	a.wireRecoveryHost()

	src := `---
asterml: "2.1"
title: 保存失败注入测试
scheduled_date: "2026-12-03"
start_time: "09:00"
stage: "planned"
---

#@ 步骤一 {#s1}
- [ ] 配制样本
`
	entry, err := a.vault.CreateExperiment("Proj", "保存失败注入测试", "2026-12-03", src)
	if err != nil {
		t.Fatal(err)
	}
	a.refreshVaultTreeAndCalendar()

	ld, err := a.docStore.Open(entry.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	origSource := ld.Source

	// Pin snapshot first so only disk write of the target .asterml fails
	if _, err := a.ensureExecutionStartedAndPinned(entry.RelPath, ld.Source); err != nil {
		t.Fatal(err)
	}

	// Replace target .asterml file with a directory to force atomic write failure on Windows & Unix
	absTarget := a.vault.AbsPath(entry.RelPath)
	if err := os.Remove(absTarget); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(absTarget, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := a.appendStepObservation(entry.RelPath, "s1", "observation", "不应污染内存与索引"); err == nil {
		t.Fatalf("expected appendStepObservation to fail when disk write fails")
	}
	if ld.Source != origSource {
		t.Fatalf("LiveDocument.Source mutated despite disk write failure")
	}
	if hits := a.vaultIndex.SearchFullText("不应污染内存与索引", 5); len(hits) != 0 {
		t.Fatalf("VaultIndex polluted despite disk write failure: %+v", hits)
	}
	if err := a.rescheduleExperiment(entry.RelPath, "2026-12-09", "11:00"); err == nil {
		t.Fatalf("expected rescheduleExperiment to fail when disk write fails")
	}
	if doc, ok := a.vaultIndex.DocByRelPath(entry.RelPath); !ok || doc.Date != "2026-12-03" {
		t.Fatalf("VaultIndex date mutated despite reschedule write failure: %+v", doc)
	}
}

func TestHardeningPlanFreezeFailureBlocksExecutionTransition(t *testing.T) {
	vRoot := t.TempDir()
	sh := &shell.Shell{TodayDate: "2026-12-03", SelectedDate: "2026-12-03"}
	a := &app{shell: sh}
	a.installCrashGuard()
	if err := a.initVaultWorkspace(vRoot); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}
	a.wireRecoveryHost()

	src := `---
asterml: "2.1"
title: 冻结失败阻塞测试
scheduled_date: "2026-12-03"
stage: "planned"
---

#@ 步骤一 {#s1}
- [ ] 配制样本
`
	entry, err := a.vault.CreateExperiment("Proj", "冻结失败阻塞测试", "2026-12-03", src)
	if err != nil {
		t.Fatal(err)
	}

	// Sabotage .asterlab/history and .asterlab/plan-snapshots so plan freeze fails
	for _, dirName := range []string{"history", "plan-snapshots"} {
		p := filepath.Join(vRoot, ".asterlab", dirName)
		_ = os.RemoveAll(p)
		if err := os.WriteFile(p, []byte("not-a-dir"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := a.appendStepObservation(entry.RelPath, "s1", "observation", "冻结失败不应写入"); err == nil {
		t.Fatalf("expected appendStepObservation to fail when plan freeze fails")
	}
	raw, _ := os.ReadFile(a.vault.AbsPath(entry.RelPath))
	fm, _, _ := asterdoc.ScanFrontmatter(string(raw))
	if fm.Stage != "planned" || fm.PlanSnapshot != "" {
		t.Fatalf("experiment silently entered execution despite snapshot failure: %+v", fm)
	}
}

func TestHardeningRealTimerLifecycleRestartRecovery(t *testing.T) {
	vRoot := t.TempDir()
	sh := &shell.Shell{TodayDate: "2026-12-03", SelectedDate: "2026-12-03"}
	a := &app{shell: sh}
	a.installCrashGuard()
	if err := a.initVaultWorkspace(vRoot); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}
	a.wireRecoveryHost()

	src := `---
asterml: "2.1"
title: 真实 Timer 重启恢复测试
scheduled_date: "2026-12-03"
stage: "planned"
---

` + "```asterlab\n" + `id: p-1
kind: param_table
schema: 1
rows:
  - key: mix_min
    label: 混匀
    value: 30
    unit: min
` + "```\n\n" + `#@ 混匀步骤 {#step_mix}
- [ ] 执行混匀

` + "```asterlab\n" + `id: tm-1
kind: timer
schema: 1
mode: countdown
title: 混匀倒计时
duration:
  value: 10
  unit: min
  ref: "@param.mix_min"
` + "```\n"

	entry, err := a.vault.CreateExperiment("Proj", "真实 Timer 重启恢复测试", "2026-12-03", src)
	if err != nil {
		t.Fatal(err)
	}
	ld, err := a.docStore.Open(entry.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	timerID := ""
	if ld.Parsed != nil {
		for _, m := range ld.Parsed.Modules {
			if m.Kind == "timer" {
				timerID = m.ID
				break
			}
		}
	}
	if timerID == "" {
		t.Fatalf("expected timer module in parsed document")
	}
	base, err := a.ensureExecutionStartedAndPinned(entry.RelPath, ld.Source)
	if err != nil {
		t.Fatal(err)
	}
	next, err := asterdoc.ApplyTimerActionInSource(base, "", timerID, "start", time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.commitDocumentEdit(entry.RelPath, next, true); err != nil {
		t.Fatal(err)
	}

	// Fresh app restart
	sh2 := &shell.Shell{TodayDate: "2026-12-03", SelectedDate: "2026-12-03"}
	a2 := &app{shell: sh2}
	a2.installCrashGuard()
	if err := a2.initVaultWorkspace(vRoot); err != nil {
		t.Fatal(err)
	}
	timers := a2.vaultIndex.ActiveTimers()
	if len(timers) != 1 || timers[0].PlannedSec != 1800 || timers[0].Status != "running" {
		t.Fatalf("expected running 1800s timer after restart, got %+v", timers)
	}
}
