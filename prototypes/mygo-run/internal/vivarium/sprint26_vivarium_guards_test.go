package vivarium

import (
	"testing"
)

func TestSprint26ParseYMDStrictValidation(t *testing.T) {
	validCases := []string{
		"2026-01-01",
		"2026-12-31",
		"2024-02-29",
		"2026-12-23T08:30:00Z",
		"2026-12-23T08:30",
	}
	for _, raw := range validCases {
		if _, err := ParseYMD(raw); err != nil {
			t.Fatalf("ParseYMD(%q) unexpectedly failed: %v", raw, err)
		}
	}

	invalidCases := []string{
		"2026-13-45",
		"abc",
		"2026-02-30",
		"2025-02-29",
		"2026/12/23",
		"2026-1-5",
		"",
	}
	for _, raw := range invalidCases {
		if _, err := ParseYMD(raw); err == nil {
			t.Fatalf("ParseYMD(%q) expected error, got nil", raw)
		}
	}
}

func TestSprint26SpeciesMaxWeightG(t *testing.T) {
	cases := []struct {
		species string
		want    float64
	}{
		{"mouse_black", 100},
		{"mouse_white", 100},
		{"mouse_nude", 100},
		{"rat", 1200},
		{"guinea_pig", 2000},
		{"rabbit", 8000},
		{"beagle", 25000},
		{"zebrafish", 10},
		{"unknown_species", 50000},
	}
	for _, tc := range cases {
		if got := SpeciesMaxWeightG(tc.species); got != tc.want {
			t.Fatalf("SpeciesMaxWeightG(%q) = %v, want %v", tc.species, got, tc.want)
		}
	}
	if 999999.0 <= SpeciesMaxWeightG("mouse_black") {
		t.Fatalf("expected 999999g to exceed mouse_black physiological limit")
	}
}

func TestSprint26ArchivedEmptyCageClearsDensityWarning(t *testing.T) {
	cg := CageInput{
		ID:          "c1",
		CageCode:    "C-01",
		Species:     "mouse_black",
		MaleCount:   0,
		FemaleCount: 0,
		Status:      "archived",
	}
	rep := AssessWelfare(cg)
	if rep.DensityWarning != "" {
		t.Fatalf("archived empty cage should have no density warning, got %q", rep.DensityWarning)
	}
}
