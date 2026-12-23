package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDedupeCalendarExperimentsPrefersRicherEntry(t *testing.T) {
	items := []ExperimentItem{
		{
			ID:          "exp.asterml#step-generic",
			FilePath:    "Biofilm/exp.asterml",
			Date:        "2026-12-25",
			StartHour:   15.5,
			Title:       "金黄色葡萄球菌生物膜实验",
			DurationMin: 0,
		},
		{
			ID:            "exp.asterml#phase-clsm",
			FilePath:      "Biofilm/exp.asterml",
			Date:          "2026-12-25",
			StartHour:     15.5,
			Title:         "金黄色葡萄球菌生物膜实验 · CLSM 活死染色",
			StepTitle:     "D2 CLSM 活死染色",
			IsDerivedStep: true,
			DurationMin:   45,
			DayBadge:      "D2",
		},
		{
			ID:            "exp.asterml#phase-sem",
			FilePath:      "Biofilm/exp.asterml",
			Date:          "2026-12-25",
			StartHour:     16.5,
			Title:         "金黄色葡萄球菌生物膜实验 · SEM 戊二醛固定",
			StepTitle:     "D2 SEM 戊二醛固定",
			IsDerivedStep: true,
			DurationMin:   30,
			DayBadge:      "D2",
		},
	}

	got := DedupeCalendarExperiments(items)
	if len(got) != 2 {
		t.Fatalf("expected 2 deduped items (15:30 merged, 16:30 kept), got %d", len(got))
	}
	if got[0].ID != "exp.asterml#phase-clsm" {
		t.Fatalf("expected richer derived step kept at 15:30, got %q", got[0].ID)
	}
	if got[1].ID != "exp.asterml#phase-sem" {
		t.Fatalf("expected 16:30 SEM entry preserved, got %q", got[1].ID)
	}
}

func TestFormatCompactWeekTitlePrioritizesStepTitle(t *testing.T) {
	clsm := ExperimentItem{
		Title:         "金黄色葡萄球菌生物膜实验 · CLSM 活死染色",
		StepTitle:     "D2 CLSM 活死染色",
		IsDerivedStep: true,
		DayBadge:      "D2",
	}
	sem := ExperimentItem{
		Title:         "金黄色葡萄球菌生物膜实验 · SEM 戊二醛固定",
		StepTitle:     "D2 SEM 戊二醛固定",
		IsDerivedStep: true,
		DayBadge:      "D2",
	}
	if got := formatCompactWeekTitle(clsm); got != "D2 CLSM 活死染色" {
		t.Fatalf("expected step-specific CLSM label, got %q", got)
	}
	if got := formatCompactWeekTitle(sem); got != "D2 SEM 戊二醛固定" {
		t.Fatalf("expected step-specific SEM label, got %q", got)
	}
}

func TestSetStatusMetaDuringRenderDefersSignalWrite(t *testing.T) {
	s := &Shell{}
	tt := ui.NewTesterWith(func() {
		s.SetStatusMeta("5 步骤 · 12 模块")
	}, 800, 600, ui.TesterOptions{})
	tt.Frame()
	if s.StatusMetaLabel != "5 步骤 · 12 模块" {
		t.Fatalf("expected StatusMetaLabel updated, got %q", s.StatusMetaLabel)
	}
	if got := s.StatusMetaSignal().Peek(); got != "5 步骤 · 12 模块" {
		t.Fatalf("expected StatusMetaSignal flushed to %q, got %q", "5 步骤 · 12 模块", got)
	}
	if writes := tt.OwnedWrites(); len(writes) > 0 {
		t.Fatalf("expected zero signal writes during render, got %v", writes)
	}
}
