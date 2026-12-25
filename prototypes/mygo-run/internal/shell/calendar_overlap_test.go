package shell

import "testing"

func TestDetectOverlappingExperimentIDs(t *testing.T) {
	items := []timedInterval{
		{id: "a", startMin: 9 * 60, endMin: 10*60 + 30},  // 09:00-10:30 overlaps b
		{id: "b", startMin: 10 * 60, endMin: 11 * 60},    // 10:00-11:00 overlaps a, touches c
		{id: "c", startMin: 11 * 60, endMin: 12 * 60},    // 11:00-12:00 back-to-back only
		{id: "d", startMin: 14 * 60, endMin: 15 * 60},    // 14:00-15:00 isolated
	}
	got := detectOverlappingExperimentIDs(items)
	if !got["a"] || !got["b"] {
		t.Fatalf("expected a and b to overlap, got %v", got)
	}
	if got["c"] || got["d"] {
		t.Fatalf("expected touching/isolated intervals c and d not to overlap, got %v", got)
	}

	// Verify ExperimentItem helper skips all-day entries (StartHour <= 0) and defaults duration < 30m to 30m.
	exps := []ExperimentItem{
		{ID: "allday1", StartHour: 0, DurationMin: 60},
		{ID: "allday2", StartHour: 0, DurationMin: 60},
		{ID: "short1", StartHour: 13.0, DurationMin: 15},  // 13:00-13:30 (effective)
		{ID: "short2", StartHour: 13.25, DurationMin: 15}, // 13:15-13:45 (effective)
		{ID: "solo", StartHour: 16.0, DurationMin: 45},
	}
	gotExps := overlappingTimedIDsForExperiments(exps)
	if !gotExps["short1"] || !gotExps["short2"] {
		t.Fatalf("expected short1 and short2 to overlap with 30m minimum span, got %v", gotExps)
	}
	if gotExps["allday1"] || gotExps["allday2"] || gotExps["solo"] {
		t.Fatalf("expected all-day and solo items excluded from overlap map, got %v", gotExps)
	}
}
