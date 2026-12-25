package asterdoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSprint25TimerPersistsWithoutExistingTimerBlock(t *testing.T) {
	src := `---
asterml: "2.1"
title: "连环计时器持久化验证"
stage: planned
---

#@ 洗膜与一抗孵育 {day_offset=0}
PBS-T 漂洗并过夜摇床孵育。

#@ 显影成像 {day_offset=2}
上机曝光并记录结果。
`
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse initial doc failed: %v", err)
	}
	tree := ParseStepTree(src, doc)
	if tree == nil || len(tree.Roots) != 2 {
		t.Fatalf("expected 2 root steps, got %+v", tree)
	}
	step1ID := tree.Roots[0].ID
	step2ID := tree.Roots[1].ID

	// Verify neither step initially has a timer module
	v := &View{Doc: doc, Allowed: map[string]bool{PermDocumentEdit: true}}
	if id, _ := v.stepTimerModule(tree.Roots[0]); id != "" {
		t.Fatalf("expected step 1 to start without a timer module, got %q", id)
	}

	var latestSrc string
	v.OnChange = func(next string) {
		latestSrc = next
	}

	t0 := time.Date(2026, 12, 23, 21, 0, 0, 0, time.Local)

	// 1. Apply 3×10m on step 1 (no existing timer block)
	tm1ID, err := v.ApplyStepCyclicTimer(step1ID, "3×10m", t0)
	if err != nil {
		t.Fatalf("ApplyStepCyclicTimer(3×10m) failed: %v", err)
	}
	if tm1ID == "" {
		t.Fatalf("expected created timer module id")
	}
	if latestSrc == "" {
		t.Fatalf("expected OnChange to be called with persisted source")
	}

	// Re-parse from disk-like raw source and confirm timer block persisted identically
	reloaded1, err := Parse(latestSrc)
	if err != nil {
		t.Fatalf("re-parse after 3×10m failed: %v\nsource:\n%s", err, latestSrc)
	}
	tree1 := ParseStepTree(latestSrc, reloaded1)
	if tree1 == nil || len(tree1.Roots) != 2 {
		t.Fatalf("expected 2 steps after reload, got %+v", tree1)
	}
	vReload1 := &View{Doc: reloaded1}
	gotID1, gotData1 := vReload1.stepTimerModule(tree1.Roots[0])
	if gotID1 != tm1ID || gotData1 == nil {
		t.Fatalf("expected persisted timer %q under step 1, got id=%q data=%v\nsource:\n%s", tm1ID, gotID1, gotData1, latestSrc)
	}
	ct1 := cyclicTimerFromModule(gotData1)
	if ct1.Label != "3×10m" || ct1.TotalCycles != 3 || ct1.CurrentCycle != 1 || ct1.DurationSec != 600 {
		t.Fatalf("unexpected reloaded 3×10m timer: %+v", ct1)
	}

	// 2. Apply 过夜→09:00 on step 2 (also without existing timer block)
	v.Doc = reloaded1
	tm2ID, err := v.ApplyStepCyclicTimer(step2ID, "过夜→09:00", t0)
	if err != nil {
		t.Fatalf("ApplyStepCyclicTimer(过夜→09:00) failed: %v", err)
	}
	if tm2ID == "" || tm2ID == tm1ID {
		t.Fatalf("expected distinct timer id for step 2, got %q (step1=%q)", tm2ID, tm1ID)
	}

	reloaded2, err := Parse(latestSrc)
	if err != nil {
		t.Fatalf("re-parse after overnight failed: %v\nsource:\n%s", err, latestSrc)
	}
	tree2 := ParseStepTree(latestSrc, reloaded2)
	vReload2 := &View{Doc: reloaded2}
	gotID2, gotData2 := vReload2.stepTimerModule(tree2.Roots[1])
	if gotID2 != tm2ID || gotData2 == nil {
		t.Fatalf("expected persisted timer %q under step 2, got id=%q data=%v\nsource:\n%s", tm2ID, gotID2, gotData2, latestSrc)
	}
	ct2 := cyclicTimerFromModule(gotData2)
	if ct2.Label != "过夜→09:00" || ct2.OvernightTargetHHMM != "09:00" || ct2.TotalCycles != 1 {
		t.Fatalf("unexpected reloaded overnight timer: %+v", ct2)
	}

	// 3. Updating step 1 preset again must update IN PLACE (no duplicate timer block)
	updatedSrc, sameID, err := UpsertStepCyclicTimerInSource(latestSrc, reloaded2, step1ID, func() *CyclicTimerState {
		st := &CyclicTimerState{}
		st.ApplyPreset("3×5m", t0)
		return st
	}())
	if err != nil {
		t.Fatalf("UpsertStepCyclicTimerInSource update failed: %v", err)
	}
	if sameID != tm1ID {
		t.Fatalf("expected in-place update of %q, got %q", tm1ID, sameID)
	}
	reloaded3, err := Parse(updatedSrc)
	if err != nil {
		t.Fatalf("re-parse after update failed: %v", err)
	}
	timerCount := 0
	for _, m := range reloaded3.Modules {
		if m.Kind == "timer" {
			timerCount++
		}
	}
	if timerCount != 2 {
		t.Fatalf("expected exactly 2 timer modules total after in-place update, got %d", timerCount)
	}
	tree3 := ParseStepTree(updatedSrc, reloaded3)
	_, data3 := (&View{Doc: reloaded3}).stepTimerModule(tree3.Roots[0])
	ct3 := cyclicTimerFromModule(data3)
	if ct3.Label != "3×5m" || ct3.TotalCycles != 3 || ct3.DurationSec != 300 {
		t.Fatalf("unexpected updated step 1 timer: %+v", ct3)
	}

	// 4. Switching step 1 from cycle (3×5m) -> overnight (过夜→09:00) keeps TotalCycles=1 and target_time=09:00
	switchSrc, switchID, err := UpsertStepCyclicTimerInSource(updatedSrc, reloaded3, step1ID, func() *CyclicTimerState {
		st := &CyclicTimerState{}
		st.ApplyPreset("过夜→09:00", t0)
		return st
	}())
	if err != nil || switchID != tm1ID {
		t.Fatalf("switch cycle->overnight failed: err=%v id=%q want=%q", err, switchID, tm1ID)
	}
	reloaded4, err := Parse(switchSrc)
	if err != nil {
		t.Fatalf("re-parse after cycle->overnight failed: %v", err)
	}
	tree4 := ParseStepTree(switchSrc, reloaded4)
	_, data4 := (&View{Doc: reloaded4}).stepTimerModule(tree4.Roots[0])
	ct4 := cyclicTimerFromModule(data4)
	if ct4.Label != "过夜→09:00" || ct4.OvernightTargetHHMM != "09:00" || ct4.TotalCycles != 1 {
		t.Fatalf("unexpected switched overnight timer on step 1: %+v", ct4)
	}
}

func TestSprint25TimerSlashStepCompletionAndInsert(t *testing.T) {
	v := &View{
		SlashItems: []SlashCommandItem{
			{CommandID: "group.create", Label: "实验分组", Slash: "/group", Kind: "group_table"},
			{CommandID: "plate.create", Label: "孔板布局", Slash: "/plate", Kind: "plate"},
		},
	}
	comps := v.buildSlashCompletions()
	foundStep := false
	for _, c := range comps {
		if strings.TrimSpace(c.Detail) == "/step" {
			foundStep = true
			if !strings.Contains(c.FilterText, "/step") {
				t.Fatalf("/step completion FilterText missing '/step': %q", c.FilterText)
			}
			if !strings.Contains(c.Documentation, "Day +N") || !strings.Contains(c.Documentation, "连环计时") {
				t.Fatalf("/step completion detail missing expected hints: %q", c.Documentation)
			}
		}
	}
	if !foundStep {
		t.Fatalf("expected /step in buildSlashCompletions even when host omits it; got %+v", comps)
	}

	// Verify sentinel extraction cleanly resolves /step
	cleaned, chosen, _, ok := extractSlashSentinel("前文\n/__ASTER_SLASH__step.create|step|blank__", v.effectiveSlashItems())
	if !ok || chosen.CommandID != "step.create" || chosen.Kind != "step" {
		t.Fatalf("expected /step sentinel match, got ok=%v chosen=%+v", ok, chosen)
	}
	if strings.Contains(cleaned, "__ASTER_SLASH__") || strings.Contains(cleaned, "/") {
		t.Fatalf("expected sentinel and '/' stripped, got %q", cleaned)
	}

	// Verify inserting /step produces clean auto-incremented native `## 步骤 N` with no `1 1.` duplicate prefix
	src := `---
asterml: "2.1"
title: "步骤编号测试"
stage: planned
---

#@ 1. 细胞接种
接种到 96 孔板。
`
	next1, n1, err := InsertNewHeadingStepInSource(src, -1, "")
	if err != nil {
		t.Fatalf("InsertNewHeadingStepInSource #1 failed: %v", err)
	}
	if n1 != 2 || !strings.Contains(next1, "## 步骤 2") {
		t.Fatalf("expected '## 步骤 2' (n=2), got n=%d\nsource:\n%s", n1, next1)
	}
	if strings.Contains(next1, "2 2.") || strings.Contains(next1, "1 1.") {
		t.Fatalf("duplicate step numbering detected:\n%s", next1)
	}

	next2, n2, err := InsertNewHeadingStepInSource(next1, -1, "3. 显色读数")
	if err != nil {
		t.Fatalf("InsertNewHeadingStepInSource #2 failed: %v", err)
	}
	if n2 != 3 || !strings.Contains(next2, "## 显色读数") || strings.Contains(next2, "## 3.") {
		t.Fatalf("expected leading manual number stripped to '## 显色读数' (n=3), got n=%d\nsource:\n%s", n2, next2)
	}
}

func TestSprint25TimerExportCallbacksAndMobileSheetKind(t *testing.T) {
	tmp := t.TempDir()
	exportDir := filepath.Join(tmp, "exports")
	v := &View{
		MobileCompact: true,
		ExpandedPlate: "plate-96",
		ExportDir:     exportDir,
		OnSaveExportFile: func(filename string, data []byte) (string, error) {
			if err := os.MkdirAll(exportDir, 0o755); err != nil {
				return "", err
			}
			target := filepath.Join(exportDir, filepath.Base(filename))
			if err := os.WriteFile(target, data, 0o644); err != nil {
				return "", err
			}
			return target, nil
		},
	}

	saved, err := v.OnSaveExportFile("plate_export.csv", []byte("well,group\nA1,WT\n"))
	if err != nil {
		t.Fatalf("OnSaveExportFile failed: %v", err)
	}
	if filepath.Dir(saved) != exportDir {
		t.Fatalf("expected saved path inside %s, got %s", exportDir, saved)
	}
	if raw, rErr := os.ReadFile(saved); rErr != nil || !strings.Contains(string(raw), "A1,WT") {
		t.Fatalf("exported file unreadable or wrong contents: err=%v raw=%q", rErr, string(raw))
	}

	if got := v.ActiveMobileSheetKind(); got != "plate" {
		t.Fatalf("expected ActiveMobileSheetKind()='plate', got %q", got)
	}
	if !v.DismissActiveMobileSheet() || v.ExpandedPlate != "" {
		t.Fatalf("expected DismissActiveMobileSheet to clear ExpandedPlate, got %q", v.ExpandedPlate)
	}
}
