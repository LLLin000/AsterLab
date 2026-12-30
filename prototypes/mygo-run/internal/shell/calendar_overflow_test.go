package shell

import (
	"fmt"
	"testing"
	"time"
)

func TestMonthSpanPackingThreeTracksAndOverflow_FS2026007(t *testing.T) {
	monday := time.Date(2026, 12, 7, 0, 0, 0, 0, time.Local)
	week := make([]time.Time, 7)
	for i := 0; i < 7; i++ {
		week[i] = monday.AddDate(0, 0, i)
	}

	var spans []monthSpanItem
	for i := 1; i <= 5; i++ {
		spans = append(spans, monthSpanItem{
			exp: ExperimentItem{
				ID:       fmt.Sprintf("exp-%d", i),
				FilePath: fmt.Sprintf("proj/exp-%d.md", i),
				Title:    fmt.Sprintf("多日实验 %d", i),
			},
			startYMD: "2026-12-07",
			endYMD:   "2026-12-10",
			spanDays: 4,
		})
	}

	tracks, overflow := packMonthWeekSpansWithOverflow(week, spans, 3)
	if len(tracks) != 3 {
		t.Fatalf("expected 3 visible tracks per week row, got %d", len(tracks))
	}
	for _, ymd := range []string{"2026-12-07", "2026-12-08", "2026-12-09", "2026-12-10"} {
		if len(overflow[ymd]) != 2 {
			t.Fatalf("expected 2 overflowing spans on %s (4th & 5th), got %d (%+v)", ymd, len(overflow[ymd]), overflow[ymd])
		}
		if overflow[ymd][0].exp.ID != "exp-4" || overflow[ymd][1].exp.ID != "exp-5" {
			t.Fatalf("unexpected overflow order on %s: %+v", ymd, overflow[ymd])
		}
	}
	if len(overflow["2026-12-11"]) != 0 {
		t.Fatalf("expected no overflow on uncovered day 2026-12-11, got %+v", overflow["2026-12-11"])
	}

	// Existing wrapper must keep returning the packed tracks identically.
	legacyTracks := packMonthWeekSpans(week, spans, 3)
	if len(legacyTracks) != 3 {
		t.Fatalf("expected packMonthWeekSpans wrapper to return 3 tracks, got %d", len(legacyTracks))
	}
}
