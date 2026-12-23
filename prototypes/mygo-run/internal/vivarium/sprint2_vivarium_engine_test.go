package vivarium

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestPlanGB14925BatchCagesSplits50SDRatsInto17Cages(t *testing.T) {
	tpl := CageInput{
		CageCode:       "C-101",
		Species:        "rat",
		Strain:         "SD",
		Room:           "SPF-02",
		RackPos:        "R1-A1",
		DOB:            "2026-10-01",
		ArrivedOn:      "2026-12-16",
		QuarantineDays: 7,
		IACUCNo:        "IACUC-2026-042",
		Status:         "active",
		ExperimentRef:  "EXP-7D-MODEL",
		MaleCount:      3,
		FemaleCount:    0,
		WeightG:        220.0,
	}
	occupied := []string{"R1-A2", "R1-A5"}
	plan, err := PlanGB14925BatchCages(tpl, 50, occupied)
	if err != nil {
		t.Fatalf("PlanGB14925BatchCages failed: %v", err)
	}
	if plan.DensityLimit != 3 {
		t.Fatalf("expected rat density limit 3, got %d", plan.DensityLimit)
	}
	if plan.CageCount != 17 || len(plan.Cages) != 17 {
		t.Fatalf("expected 17 cages for 50 SD rats, got %d", plan.CageCount)
	}
	if plan.Overcrowded != 0 {
		t.Fatalf("expected 0 overcrowded cages, got %d", plan.Overcrowded)
	}

	totalAnimals := 0
	fullCages := 0
	tailCages := 0
	seenRacks := map[string]bool{"R1-A2": true, "R1-A5": true}
	seenCodes := map[string]bool{}
	for _, cg := range plan.Cages {
		cnt := cg.TotalAnimals()
		totalAnimals += cnt
		if cnt == 3 {
			fullCages++
		} else if cnt == 2 {
			tailCages++
		} else {
			t.Fatalf("unexpected headcount %d in cage %s", cnt, cg.CageCode)
		}
		if cg.IACUCNo != "IACUC-2026-042" || cg.DOB != "2026-10-01" || cg.Strain != "SD" || cg.QuarantineDays != 7 {
			t.Fatalf("template metadata not inherited in cage %+v", cg)
		}
		rackKey := strings.ToUpper(cg.RackPos)
		if seenRacks[rackKey] {
			t.Fatalf("rack collision detected: %s", cg.RackPos)
		}
		seenRacks[rackKey] = true
		if seenCodes[cg.CageCode] {
			t.Fatalf("duplicate cage code detected: %s", cg.CageCode)
		}
		seenCodes[cg.CageCode] = true
	}
	if totalAnimals != 50 || fullCages != 16 || tailCages != 1 {
		t.Fatalf("expected 16x3 + 1x2 = 50, got %dx3 + %dx2 = %d", fullCages, tailCages, totalAnimals)
	}
	if plan.Cages[0].CageCode != "C-101" || plan.Cages[16].CageCode != "C-117" {
		t.Fatalf("expected sequential codes C-101..C-117, got %s..%s", plan.Cages[0].CageCode, plan.Cages[16].CageCode)
	}
}

func TestApplyScheduleTemplateAndShiftMilestones(t *testing.T) {
	cages := []CageInput{
		{ID: "c1", CageCode: "C-101", Species: "rat"},
		{
			ID:       "c2",
			CageCode: "C-102",
			Species:  "rat",
			Milestones: []Milestone{
				{ID: "done-1", Kind: MilestoneWeigh, DateYMD: "2026-12-20", Title: "历史完成称重", Done: true},
			},
		},
	}
	templates := BuiltinScheduleTemplates()
	if len(templates) < 2 {
		t.Fatalf("expected builtin templates, got %d", len(templates))
	}
	tpl := templates[0] // 7天给药造模
	stamped, err := ApplyScheduleTemplate(cages, tpl, "2026-12-23")
	if err != nil {
		t.Fatalf("ApplyScheduleTemplate failed: %v", err)
	}
	if len(stamped[0].Milestones) != len(tpl.Offsets) {
		t.Fatalf("expected %d milestones on c1, got %d", len(tpl.Offsets), len(stamped[0].Milestones))
	}
	lastC1 := stamped[0].Milestones[len(stamped[0].Milestones)-1]
	if lastC1.DateYMD != "2026-12-30" || lastC1.Kind != MilestoneHarvest {
		t.Fatalf("expected D7 harvest on 2026-12-30, got %+v", lastC1)
	}

	shifted, err := ShiftCageMilestones(stamped, 1)
	if err != nil {
		t.Fatalf("ShiftCageMilestones(+1) failed: %v", err)
	}
	if shifted[0].Milestones[0].DateYMD != "2026-12-24" {
		t.Fatalf("expected D0 shifted to 2026-12-24, got %s", shifted[0].Milestones[0].DateYMD)
	}
	if shifted[0].Milestones[len(shifted[0].Milestones)-1].DateYMD != "2026-12-31" {
		t.Fatalf("expected D7 shifted to 2026-12-31, got %s", shifted[0].Milestones[len(shifted[0].Milestones)-1].DateYMD)
	}
	// Completed milestone must remain frozen at 2026-12-20.
	if shifted[1].Milestones[0].DateYMD != "2026-12-20" {
		t.Fatalf("expected completed milestone frozen at 2026-12-20, got %s", shifted[1].Milestones[0].DateYMD)
	}
	if shifted[1].Milestones[1].DateYMD != "2026-12-24" {
		t.Fatalf("expected pending milestone shifted to 2026-12-24, got %s", shifted[1].Milestones[1].DateYMD)
	}
}

func TestGavageVolumeAndHumaneEndpointAlert(t *testing.T) {
	vol := CalcGavageVolumeML(231.4, 0.1)
	if math.Abs(vol-2.314) > 1e-9 {
		t.Fatalf("expected CalcGavageVolumeML(231.4, 0.1) = 2.314, got %.6f", vol)
	}
	if got := fmt.Sprintf("%.2f mL", vol); got != "2.31 mL" {
		t.Fatalf("expected formatted 2.31 mL, got %q", got)
	}
	if fac := CalcGavageFactorFromMLPerKg(10); math.Abs(fac-0.1) > 1e-9 {
		t.Fatalf("expected 10 mL/kg = 0.1 mL/10g, got %.6f", fac)
	}
	if vol2 := CalcGavageVolumeML(231.4, 0.2); math.Abs(vol2-4.628) > 1e-9 {
		t.Fatalf("expected CalcGavageVolumeML(231.4, 0.2) = 4.628, got %.6f", vol2)
	}

	drop, alert := IndividualWeightLossPct(220, 172)
	if !alert || drop < 20.0 {
		t.Fatalf("expected humane endpoint alert for 220 -> 172 (%.2f%%), alert=%v", drop, alert)
	}
	dropSafe, alertSafe := IndividualWeightLossPct(227.3, 231.4)
	if alertSafe || dropSafe != 0 {
		t.Fatalf("expected no alert on weight gain, got drop=%.2f alert=%v", dropSafe, alertSafe)
	}
	dropBorder, alertBorder := IndividualWeightLossPct(200, 160)
	if !alertBorder || math.Abs(dropBorder-20.0) > 1e-9 {
		t.Fatalf("expected exact 20%% threshold to trigger alert, got drop=%.2f alert=%v", dropBorder, alertBorder)
	}
}

func TestAllocateHarvestCryoSlotsAndTraceRoundTrip(t *testing.T) {
	cage := CageInput{ID: "viv-101", CageCode: "C-101", Species: "rat", Strain: "SD"}
	box := CryoBoxSpec{ID: "box-4", Name: "-80°C 盒#4", Rows: 9, Cols: 9}
	// Occupy A1, A2, and A4 so allocator picks the first contiguous run of 9 slots: A5..A9, B1..B4.
	existing := []ExistingSlotItem{
		{BoxID: "box-4", Slot: "A1"},
		{BoxID: "box-4", Slot: "A2"},
		{BoxID: "box-4", Slot: "A4"},
		{BoxID: "other-box", Slot: "A5"}, // different box must be ignored
	}
	refs, err := AllocateHarvestCryoSlots(cage, []int{1, 2, 3}, []string{"海马", "皮层", "血清"}, box, existing)
	if err != nil {
		t.Fatalf("AllocateHarvestCryoSlots failed: %v", err)
	}
	if len(refs) != 9 {
		t.Fatalf("expected 9 allocated tubes (3x3), got %d", len(refs))
	}
	wantSlots := []string{"A5", "A6", "A7", "A8", "A9", "B1", "B2", "B3", "B4"}
	for i, want := range wantSlots {
		if refs[i].BoxSlot != want {
			t.Fatalf("slot[%d]: got %s, want %s", i, refs[i].BoxSlot, want)
		}
		if refs[i].SourceCageID != "viv-101" || refs[i].BoxID != "box-4" {
			t.Fatalf("missing bidirectional IDs on ref %+v", refs[i])
		}
	}
	line := FormatTraceLine(refs[0])
	parsed, ok := ParseTraceLine("header\n" + line + "\nfooter")
	if !ok {
		t.Fatalf("ParseTraceLine failed for %q", line)
	}
	if parsed.SourceCageID != "viv-101" || parsed.SourceAnimalID != "#1" || parsed.TissueType != "海马" || parsed.BoxSlot != "A5" {
		t.Fatalf("unexpected parsed trace ref: %+v", parsed)
	}
}
