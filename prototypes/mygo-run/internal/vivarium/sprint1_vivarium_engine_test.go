package vivarium

import (
	"testing"
	"time"
)

func TestComputeSplitPreservesMilestonesAssignsRackAndSupportsMultiAnimal(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.Local)
	parent := CageInput{
		ID:          "viv-parent",
		CageCode:    "C-01",
		Species:     "mouse_black",
		Strain:      "C57BL/6J",
		Room:        "SPF-01",
		RackPos:     "R2-B4",
		IACUCNo:     "IACUC-2026-101",
		Status:      "in_study",
		MaleCount:   1,
		FemaleCount: 5,
		WeightG:     21.3,
		WeightHistory: []WeightPoint{
			{Date: "2026-12-20", WeightG: 21.0},
			{Date: "2026-12-23", WeightG: 21.3},
		},
		Milestones: []Milestone{
			{ID: "ms-done", Kind: MilestoneWeigh, DateYMD: "2026-12-20", Title: "已完成称重", Done: true, DoneAt: "2026-12-20"},
			{ID: "ms-past", Kind: MilestoneDosing, DateYMD: "2026-12-10", Title: "过期给药"},
			{ID: "ms-today", Kind: MilestoneCheck, DateYMD: "2026-12-23", Title: "今日巡检"},
			{ID: "ms-future", Kind: MilestoneHarvest, DateYMD: "2026-12-30", Title: "计划取材"},
		},
	}

	// Simulate R2-B5 already occupied by another cage so child must skip to R2-B6.
	updParent, child, err := ComputeSplitWithOccupied(parent, "C-01-S1", 0, 3, []string{"R2-B4", "R2-B5"}, now)
	if err != nil {
		t.Fatalf("ComputeSplitWithOccupied failed: %v", err)
	}
	if updParent.MaleCount != 1 || updParent.FemaleCount != 2 {
		t.Fatalf("expected parent 1M/2F after splitting 3F, got %dM/%dF", updParent.MaleCount, updParent.FemaleCount)
	}
	if child.MaleCount != 0 || child.FemaleCount != 3 {
		t.Fatalf("expected child 0M/3F, got %dM/%dF", child.MaleCount, child.FemaleCount)
	}
	if child.RackPos != "R2-B6" {
		t.Fatalf("expected non-conflicting RackPos R2-B6, got %q", child.RackPos)
	}
	if len(child.Milestones) != 2 {
		t.Fatalf("expected 2 upcoming milestones (today + future), got %d: %+v", len(child.Milestones), child.Milestones)
	}
	if child.Milestones[0].Title != "今日巡检" || child.Milestones[1].Title != "计划取材" {
		t.Fatalf("unexpected child milestones: %+v", child.Milestones)
	}
	if child.Milestones[0].ID == "ms-today" || child.Milestones[1].ID == "ms-future" {
		t.Fatalf("expected cloned milestone IDs distinct from parent, got %+v", child.Milestones)
	}
	if child.Milestones[0].Done || child.Milestones[1].Done {
		t.Fatalf("expected copied milestones to start incomplete, got %+v", child.Milestones)
	}
	if len(child.WeightHistory) != 2 {
		t.Fatalf("expected weight history copied to child, got %d", len(child.WeightHistory))
	}
}

func TestNextRackPositionPatternsAndEmptyBase(t *testing.T) {
	cases := []struct {
		name     string
		base     string
		occupied []string
		want     string
	}{
		{name: "increment suffix", base: "R2-B4", occupied: nil, want: "R2-B5"},
		{name: "skip occupied", base: "A1", occupied: []string{"a1", "A2", "A3"}, want: "A4"},
		{name: "preserve zero padding", base: "R1-S08", occupied: []string{"R1-S09"}, want: "R1-S10"},
		{name: "empty base", base: "", occupied: []string{"A1"}, want: "A2"},
		{name: "non-numeric suffix", base: "BenchWest", occupied: []string{"BenchWest-2"}, want: "BenchWest-3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NextRackPosition(tc.base, tc.occupied); got != tc.want {
				t.Fatalf("NextRackPosition(%q, %v) = %q, want %q", tc.base, tc.occupied, got, tc.want)
			}
		})
	}
}

func TestComputeSplitDefaultAssignsDifferentRackAndRatDensityLimit(t *testing.T) {
	if got := DensityLimitForSpecies("rat"); got != 3 {
		t.Fatalf("expected rat GB 14925 density limit = 3, got %d", got)
	}
	parent := CageInput{
		ID:          "viv-r1",
		CageCode:    "RAT-01",
		Species:     "rat",
		Strain:      "SD",
		RackPos:     "R1-A2",
		MaleCount:   2,
		FemaleCount: 1,
		Milestones: []Milestone{
			{ID: "m1", Kind: MilestoneHarvest, DateYMD: time.Now().AddDate(0, 0, 7).Format("2006-01-02"), Title: "大鼠取材"},
		},
	}
	_, child, err := ComputeSplit(parent, "RAT-02", 1, 0)
	if err != nil {
		t.Fatalf("ComputeSplit failed: %v", err)
	}
	if child.RackPos == parent.RackPos || child.RackPos != "R1-A3" {
		t.Fatalf("expected child RackPos R1-A3 != parent %q, got %q", parent.RackPos, child.RackPos)
	}
	if len(child.Milestones) != 1 || child.Milestones[0].Title != "大鼠取材" {
		t.Fatalf("expected upcoming milestone preserved in ComputeSplit, got %+v", child.Milestones)
	}
}
