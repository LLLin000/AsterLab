package asterdoc

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func TestSprint2StepDayOffsetMutation(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: WB 实验",
		"---",
		"",
		"#@ 制胶与上样 {#step-gel}",
		"配制 10% 分离胶。",
		"",
		"#@ 一抗孵育与 TBST 循环洗膜 {#step-wb action=wait}",
		"将 PVDF 膜转入孵育盒，4°C 摇床过夜。",
		"",
		"#@ 显影曝光",
		"ECL 发光液显影。",
		"",
	}, "\n")

	tree := ParseStepTree(src, nil)
	if tree == nil || len(tree.Roots) != 3 {
		t.Fatalf("expected 3 steps, got %+v", tree)
	}
	step1 := tree.Roots[0]
	step2 := tree.Roots[1]
	step3 := tree.Roots[2]

	if got := FormatStepDayBadge(step1); got != "D0" {
		t.Fatalf("default step badge = %q, want D0", got)
	}

	// Set D1 · 18:00 on step 2 (preserves #step-wb and action=wait, body, siblings)
	d1 := 1
	next1, err := UpdateStepDayOffsetInSource(src, step2.ID, &d1, "18:00")
	if err != nil {
		t.Fatalf("UpdateStepDayOffsetInSource failed: %v", err)
	}
	if !strings.Contains(next1, "#@ 一抗孵育与 TBST 循环洗膜 {#step-wb action=wait day_offset=1 at=18:00}") {
		t.Fatalf("unexpected updated header in:\n%s", next1)
	}
	if !strings.Contains(next1, "配制 10% 分离胶。") || !strings.Contains(next1, "将 PVDF 膜转入孵育盒，4°C 摇床过夜。") || !strings.Contains(next1, "#@ 显影曝光\nECL 发光液显影。") {
		t.Fatalf("body or sibling corrupted:\n%s", next1)
	}

	// Re-parse and verify StepNode fields + badge label
	tree2 := ParseStepTree(next1, nil)
	s2b := tree2.ByID[step2.ID]
	if s2b == nil || s2b.DayOffset == nil || *s2b.DayOffset != 1 || s2b.FixedTimeHHMM != "18:00" {
		t.Fatalf("expected D1 18:00 on step2, got %+v", s2b)
	}
	if got := FormatStepDayBadge(s2b); got != "D1 · 18:00" {
		t.Fatalf("step2 badge = %q, want D1 · 18:00", got)
	}

	// Update existing day_offset and at without duplicating tokens
	d2 := 2
	next2, err := UpdateStepDayOffsetInSource(next1, step2.ID, &d2, "09:30")
	if err != nil {
		t.Fatalf("second UpdateStepDayOffsetInSource failed: %v", err)
	}
	if strings.Count(next2, "day_offset=") != 1 || strings.Count(next2, "at=") != 1 {
		t.Fatalf("expected single day_offset/at token, got:\n%s", next2)
	}
	if !strings.Contains(next2, "day_offset=2 at=09:30") {
		t.Fatalf("expected day_offset=2 at=09:30 in:\n%s", next2)
	}

	// Step without existing {...} block gains clean trailing attributes
	d0 := 0
	next3, err := UpdateStepDayOffsetInSource(next2, step3.ID, &d0, "14:00")
	if err != nil {
		t.Fatalf("step3 UpdateStepDayOffsetInSource failed: %v", err)
	}
	if !strings.Contains(next3, "#@ 显影曝光 {day_offset=0 at=14:00}\nECL 发光液显影。") {
		t.Fatalf("unexpected step3 header in:\n%s", next3)
	}
}

func TestSprint2DilutionComputeAndWriteBack(t *testing.T) {
	// 1:1000 × 5 mL → 5 μL + 4.995 mL
	res, err := ComputeRatioDilution(1000, 5, "mL")
	if err != nil {
		t.Fatalf("ComputeRatioDilution(1000, 5, mL) failed: %v", err)
	}
	if res.StockUnit != "μL" || math.Abs(res.StockVol-5) > 1e-9 {
		t.Fatalf("stock = %v %s, want 5 μL", res.StockVol, res.StockUnit)
	}
	if res.DiluentUnit != "mL" || math.Abs(res.DiluentVol-4.995) > 1e-9 {
		t.Fatalf("diluent = %v %s, want 4.995 mL", res.DiluentVol, res.DiluentUnit)
	}
	if res.Summary != "5 μL + 4.995 mL" {
		t.Fatalf("summary = %q, want %q", res.Summary, "5 μL + 4.995 mL")
	}

	// 1:500 × 2 mL → 4 μL + 1.996 mL
	res2, err := ComputeRatioDilution(500, 2, "mL")
	if err != nil {
		t.Fatalf("ComputeRatioDilution(500, 2, mL) failed: %v", err)
	}
	if res2.Summary != "4 μL + 1.996 mL" {
		t.Fatalf("summary2 = %q, want %q", res2.Summary, "4 μL + 1.996 mL")
	}

	// 1:10 × 500 μL → 50 μL + 450 μL
	res3, err := ComputeRatioDilution(10, 500, "uL")
	if err != nil {
		t.Fatalf("ComputeRatioDilution(10, 500, uL) failed: %v", err)
	}
	if res3.Summary != "50 μL + 450 μL" {
		t.Fatalf("summary3 = %q, want %q", res3.Summary, "50 μL + 450 μL")
	}

	// Invalid inputs rejected cleanly
	if _, err := ComputeRatioDilution(0, 5, "mL"); err == nil {
		t.Fatalf("expected error for ratio=0")
	}
	if _, err := ComputeRatioDilution(100, -2, "mL"); err == nil {
		t.Fatalf("expected error for negative volume")
	}

	// Write-back to matching reagent line and replace idempotently on second write-back
	src := strings.Join([]string{
		"#@ 一抗孵育 {#step-ab}",
		"按 1:1000 稀释 [@p-AKT (CST #4060)](asterlab://pantry?code=RG-4060) 4°C 摇床过夜。",
		"",
		"#@ 二抗孵育 {#step-sec}",
		"TBST 洗膜后加二抗。",
		"",
	}, "\n")
	tree := ParseStepTree(src, nil)
	s1 := tree.Roots[0]

	written1, err := AppendDilutionNoteToStep(src, s1.ID, "p-AKT (CST #4060)", res)
	if err != nil {
		t.Fatalf("AppendDilutionNoteToStep failed: %v", err)
	}
	if !strings.Contains(written1, "（已写入：5 μL + 4.995 mL p-AKT (CST #4060)）") {
		t.Fatalf("missing dilution note in:\n%s", written1)
	}
	if !strings.Contains(written1, "#@ 二抗孵育 {#step-sec}\nTBST 洗膜后加二抗。") {
		t.Fatalf("sibling step corrupted:\n%s", written1)
	}

	// Replacing with 1:500 × 2 mL should update in-place without duplicating
	written2, err := AppendDilutionNoteToStep(written1, s1.ID, "p-AKT (CST #4060)", res2)
	if err != nil {
		t.Fatalf("second AppendDilutionNoteToStep failed: %v", err)
	}
	if strings.Count(written2, "（已写入：") != 1 {
		t.Fatalf("expected 1 dilution note after replacement, got:\n%s", written2)
	}
	if !strings.Contains(written2, "（已写入：4 μL + 1.996 mL p-AKT (CST #4060)）") {
		t.Fatalf("expected updated note in:\n%s", written2)
	}

	// Appending when reagent isn't mentioned in prose stays inside step scope
	written3, err := AppendDilutionNoteToStep(written2, tree.Roots[1].ID, "HRP 二抗", res3)
	if err != nil {
		t.Fatalf("AppendDilutionNoteToStep step2 failed: %v", err)
	}
	if !strings.Contains(written3, "（已写入：50 μL + 450 μL HRP 二抗）") {
		t.Fatalf("missing appended note on step2:\n%s", written3)
	}
}

func TestSprint2ReagentCapsuleLookupAndDeduct(t *testing.T) {
	src := strings.Join([]string{
		"#@ 一抗孵育 {#step-ab}",
		"按 1:1000 稀释 [@p-AKT (CST #4060)](asterlab://pantry?code=RG-4060) 4°C 过夜。",
		"",
		"#@ 二抗孵育 {#step-sec}",
		"加入 [@Anti-Rabbit HRP](asterlab://pantry?code=RG-HRP)。",
		"",
	}, "\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tree := ParseStepTree(src, doc)

	refs1 := ExtractStepReagentRefs(src, tree.Roots[0], doc)
	if len(refs1) != 1 || refs1[0].Code != "RG-4060" || refs1[0].Label != "p-AKT (CST #4060)" {
		t.Fatalf("unexpected refs1 = %+v", refs1)
	}
	refs2 := ExtractStepReagentRefs(src, tree.Roots[1], doc)
	if len(refs2) != 1 || refs2[0].Code != "RG-HRP" {
		t.Fatalf("unexpected refs2 = %+v", refs2)
	}

	rem := 80.0
	v := &View{
		Doc:             doc,
		DefaultOperator: "陈晓",
		LookupPantryReagent: func(codeOrName string) (ReagentCapsuleInfo, bool) {
			if codeOrName == "RG-4060" {
				return ReagentCapsuleInfo{
					ID:           "item-4060",
					Name:         "p-AKT (Ser473)",
					LabelCode:    "RG-4060",
					CatalogNo:    "CST #4060",
					Location:     "-20°C 盒#1 · A1",
					ExpiresOn:    "2027-08",
					RemainingQty: rem,
					InitialQty:   100,
					QtyUnit:      "μL",
					Operator:     "陈晓",
					HasBox:       true,
					BoxRows:      5,
					BoxCols:      10,
					BoxSlot:      "A1",
				}, true
			}
			return ReagentCapsuleInfo{}, false
		},
		OnDeductPantryReagent: func(codeOrID string, delta float64, unit, operator, note string) (ReagentCapsuleInfo, error) {
			if codeOrID != "item-4060" {
				return ReagentCapsuleInfo{}, fmt.Errorf("unexpected id %s", codeOrID)
			}
			rem -= delta
			return ReagentCapsuleInfo{
				ID:           "item-4060",
				RemainingQty: rem,
				InitialQty:   100,
				QtyUnit:      unit,
			}, nil
		},
	}

	info, ok := v.lookupReagentCapsule("RG-4060")
	if !ok || info.Location != "-20°C 盒#1 · A1" || !info.HasBox || info.BoxSlot != "A1" || info.RemainingQty != 80 {
		t.Fatalf("unexpected capsule info: ok=%v info=%+v", ok, info)
	}

	updated, err := v.OnDeductPantryReagent(info.ID, 5, info.QtyUnit, info.Operator, "步骤 一抗孵育")
	if err != nil {
		t.Fatalf("OnDeductPantryReagent failed: %v", err)
	}
	if updated.RemainingQty != 75 || rem != 75 {
		t.Fatalf("expected remaining 75 after deducting 5, got %v (rem=%v)", updated.RemainingQty, rem)
	}

	// OpenReagentCapsule locates the owning step cleanly and toggles closed on second call
	if !v.OpenReagentCapsule("", "RG-4060") {
		t.Fatalf("expected OpenReagentCapsule to find step")
	}
	if v.openReagentStepID != tree.Roots[0].ID || v.openReagentCode != "RG-4060" {
		t.Fatalf("unexpected open capsule state: step=%q code=%q", v.openReagentStepID, v.openReagentCode)
	}
	v.OpenReagentCapsule("", "RG-4060")
	if v.openReagentStepID != "" || v.openReagentCode != "" {
		t.Fatalf("expected capsule toggled closed")
	}
}

func TestSprint2CyclicTimerPresetsAndAdvance(t *testing.T) {
	t0 := time.Date(2026, 12, 23, 18, 0, 0, 0, time.Local)
	var ct CyclicTimerState

	// 3×10m preset
	ct.ApplyPreset("3×10m", t0)
	if ct.TotalCycles != 3 || ct.CurrentCycle != 1 || ct.DurationSec != 600 || ct.Status != "idle" {
		t.Fatalf("unexpected 3×10m state: %+v", ct)
	}
	if got := ct.FormatPill(t0); got != "1/3 · 10:00" {
		t.Fatalf("FormatPill = %q, want %q", got, "1/3 · 10:00")
	}
	if got := ct.FormatSummary(); got != "3 × 10 min" {
		t.Fatalf("FormatSummary = %q, want %q", got, "3 × 10 min")
	}

	// Start, advance cycle 1 -> 2, simulate 1:46 elapsed -> 08:14
	ct.ToggleRun(t0)
	if ct.Status != "running" {
		t.Fatalf("expected running after ToggleRun")
	}
	if !ct.AdvanceCycle() || ct.CurrentCycle != 2 || ct.ElapsedSec != 0 {
		t.Fatalf("expected cycle 2 after first AdvanceCycle, got %+v", ct)
	}
	ct.ToggleRun(t0)
	tCheck := t0.Add(106 * time.Second) // 1m46s elapsed → 08:14 remaining
	if got := ct.FormatPill(tCheck); got != "2/3 · 08:14" {
		t.Fatalf("FormatPill = %q, want %q", got, "2/3 · 08:14")
	}

	// Advance 2 -> 3 -> completed
	if !ct.AdvanceCycle() || ct.CurrentCycle != 3 {
		t.Fatalf("expected cycle 3, got %+v", ct)
	}
	if ct.AdvanceCycle() || ct.Status != "completed" {
		t.Fatalf("expected completed after final cycle, got %+v", ct)
	}

	// Reset back to 1/3 idle
	ct.Reset()
	if ct.CurrentCycle != 1 || ct.ElapsedSec != 0 || ct.Status != "idle" {
		t.Fatalf("expected reset state, got %+v", ct)
	}

	// 3×5m preset
	ct.ApplyPreset("3×5m", t0)
	if ct.TotalCycles != 3 || ct.DurationSec != 300 || ct.FormatSummary() != "3 × 5 min" {
		t.Fatalf("unexpected 3×5m state: %+v", ct)
	}

	// 10m single preset
	ct.ApplyPreset("10m", t0)
	if ct.TotalCycles != 1 || ct.DurationSec != 600 || ct.FormatPill(t0) != "10:00" {
		t.Fatalf("unexpected 10m state: %+v", ct)
	}

	// 过夜→09:00 from 18:00 = 15h = 54000s
	ct.ApplyPreset("过夜→09:00", t0)
	if ct.DurationSec != 15*3600 || ct.FormatPill(t0) != "过夜→09:00" || ct.FormatSummary() != "过夜 → 09:00" {
		t.Fatalf("unexpected overnight state: %+v", ct)
	}

	// Module patch round-trip
	ct.ApplyPreset("3×10m", t0)
	ct.AdvanceCycle()
	patch := ct.toModulePatch()
	restored := cyclicTimerFromModule(patch)
	if restored == nil || restored.TotalCycles != 3 || restored.CurrentCycle != 2 || restored.DurationSec != 600 {
		t.Fatalf("unexpected restored cyclic timer: %+v", restored)
	}
}
