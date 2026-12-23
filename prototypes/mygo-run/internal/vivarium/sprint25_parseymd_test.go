package vivarium

import (
	"testing"
)

func TestSprint25ParseYMDStrictValidation(t *testing.T) {
	validCases := []struct {
		raw  string
		want string
	}{
		{"2026-12-23", "2026-12-23"},
		{"  2026-12-23  ", "2026-12-23"},
		{"2026-12-23T14:30:00Z", "2026-12-23"},
		{"2026-12-23T14:30:00+08:00", "2026-12-23"},
		{"2026-12-23T14:30", "2026-12-23"},
		{"2026-02-28", "2026-02-28"},
	}
	for _, tc := range validCases {
		got, err := parseYMD(tc.raw)
		if err != nil {
			t.Fatalf("parseYMD(%q) unexpectedly failed: %v", tc.raw, err)
		}
		if got.Format("2006-01-02") != tc.want {
			t.Fatalf("parseYMD(%q) = %s, want %s", tc.raw, got.Format("2006-01-02"), tc.want)
		}
	}

	invalidCases := []string{
		"",
		"   ",
		"2026-12-2",
		"2026-12-234",
		"2026-13-01",
		"2026-02-30",
		"2026/12/23",
		"2026-12-23 extra",
		"2026-12-23Tinvalid",
		"2026-12-23X14:30:00Z",
		"not-a-date",
	}
	for _, raw := range invalidCases {
		if got, err := parseYMD(raw); err == nil {
			t.Fatalf("parseYMD(%q) should fail, but returned %s", raw, got.Format("2006-01-02"))
		}
	}

	// Ensure ShiftCageMilestones rejects malformed dates instead of silently truncating.
	cages := []CageInput{
		{
			ID:       "c1",
			CageCode: "C-01",
			Species:  "rat",
			Milestones: []Milestone{
				{ID: "m1", Kind: MilestoneWeigh, DateYMD: "2026-12-234", Title: "坏日期节点"},
			},
		},
	}
	if _, err := ShiftCageMilestones(cages, 1); err == nil {
		t.Fatal("ShiftCageMilestones should reject malformed date 2026-12-234")
	}

	tpl := BuiltinScheduleTemplates()[0]
	if _, err := ApplyScheduleTemplate(cages, tpl, "2026-12-234"); err == nil {
		t.Fatal("ApplyScheduleTemplate should reject malformed start date 2026-12-234")
	}
}
