package asterviz

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestSerialDelayCascadeImmutability(t *testing.T) {
	plan := DefaultTimelinePlan()
	origPlannedStarts := make([]time.Time, len(plan.Steps))
	origPlannedEnds := make([]time.Time, len(plan.Steps))
	for i, st := range plan.Steps {
		origPlannedStarts[i] = st.PlannedStart
		origPlannedEnds[i] = st.PlannedEnd
	}

	// +2 h deviation on step_incubate (09:00-11:00) must shift downstream steps
	// step_stain (11:00-13:00 -> 13:00-15:00) and step_read (13:00-14:00 -> 15:00-16:00)
	// WITHOUT mutating any PlannedStart or PlannedEnd.
	resolved, err := ComputeSerialCascade(plan)
	if err != nil {
		t.Fatalf("ComputeSerialCascade error: %v", err)
	}
	if len(resolved) != 4 {
		t.Fatalf("expected 4 resolved steps, got %d", len(resolved))
	}

	// Verify immutable Planned timestamps
	for i, r := range resolved {
		if !r.Step.PlannedStart.Equal(origPlannedStarts[i]) || !r.Step.PlannedEnd.Equal(origPlannedEnds[i]) {
			t.Fatalf("step %d Planned timestamps mutated: got %v-%v, want %v-%v",
				i, r.Step.PlannedStart, r.Step.PlannedEnd, origPlannedStarts[i], origPlannedEnds[i])
		}
		if !plan.Steps[i].PlannedStart.Equal(origPlannedStarts[i]) || !plan.Steps[i].PlannedEnd.Equal(origPlannedEnds[i]) {
			t.Fatalf("input plan step %d Planned timestamps mutated", i)
		}
	}

	// step_seed completed on time
	if resolved[0].IsShifted {
		t.Fatalf("step_seed should not be shifted")
	}
	// step_incubate forecast end shifted by +2h (11:00 -> 13:00)
	if math.Abs(resolved[1].DeltaHours-2.0) > 1e-6 {
		t.Fatalf("step_incubate DeltaHours = %v, want 2.0", resolved[1].DeltaHours)
	}
	// step_stain shifted serially by +2h (11:00-13:00 -> 13:00-15:00)
	if !resolved[2].ForecastStart.Equal(origPlannedStarts[2].Add(2*time.Hour)) ||
		!resolved[2].ForecastEnd.Equal(origPlannedEnds[2].Add(2*time.Hour)) {
		t.Fatalf("step_stain forecast = %v-%v, want +2h shift", resolved[2].ForecastStart, resolved[2].ForecastEnd)
	}
	// step_read shifted serially by +2h (13:00-14:00 -> 15:00-16:00)
	if !resolved[3].ForecastStart.Equal(origPlannedStarts[3].Add(2*time.Hour)) ||
		!resolved[3].ForecastEnd.Equal(origPlannedEnds[3].Add(2*time.Hour)) {
		t.Fatalf("step_read forecast = %v-%v, want +2h shift", resolved[3].ForecastStart, resolved[3].ForecastEnd)
	}

	// Transaction FSM guard on TimelinePlan
	tx := NewTransaction(plan)
	tx.BeginPreview(func(p *TimelinePlan) {
		p.ActiveDeviationH = 4.0
	})
	if tx.Saved.ActiveDeviationH != 2.0 || tx.Draft.ActiveDeviationH != 4.0 {
		t.Fatalf("BeginPreview mutated Saved: saved=%v draft=%v", tx.Saved.ActiveDeviationH, tx.Draft.ActiveDeviationH)
	}
	tx.Cancel()
	if tx.Draft.ActiveDeviationH != 2.0 || tx.State != TxIdle {
		t.Fatalf("Cancel did not restore Draft: draft=%v state=%s", tx.Draft.ActiveDeviationH, tx.State)
	}
}

func TestTimelineProvider(t *testing.T) {
	p := TimelineProvider{}
	modes := p.SupportedModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %v", modes)
	}

	plan := DefaultTimelinePlan()
	for _, m := range modes {
		spec, err := p.BuildScene(ProjectionContext{
			Mode:         m,
			Precision:    PrecisionProportional,
			ReduceMotion: true,
		}, ScientificObject{
			Kind:    "timer",
			ID:      "tl-test",
			Payload: plan,
		})
		if err != nil {
			t.Fatalf("BuildScene(%s) error: %v", m, err)
		}
		if spec.SummaryNote == "" {
			t.Fatalf("BuildScene(%s) empty SummaryNote", m)
		}
	}
}

func TestTimelineHeadlessRenders(t *testing.T) {
	cases := []struct {
		name string
		mode ProjectionMode
		dark bool
		w, h float32
	}{
		{"desktop_light_operate", ModeOperate, false, 1360, 900},
		{"desktop_dark_operate", ModeOperate, true, 1360, 900},
		{"desktop_light_table", ModeTable, false, 1360, 900},
		{"mobile_light_operate", ModeOperate, false, 402, 874},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tok := theme.LightTokens()
			th := theme.LightTheme()
			if tc.dark {
				tok = theme.DarkTokens()
				th = theme.DarkTheme()
			}
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(th)
				ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
					RenderTimeline(c, tok, TimelineViewOpts{
						InitialMode: tc.mode,
						InitialPlan: DefaultTimelinePlan(),
					})
				})
			}, tc.w, tc.h)
			tt.Frame()

			if !tt.HasText("AV-09") {
				t.Fatalf("%s missing AV-09 header", tc.name)
			}
		})
	}
}
