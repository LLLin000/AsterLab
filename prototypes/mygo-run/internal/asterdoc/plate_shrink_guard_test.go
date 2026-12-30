package asterdoc

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

func TestPlateFormatSwitchChecked_GuardsDataLossWithoutMutation(t *testing.T) {
	p := &Plate{
		ID:       "pl-guard",
		Title:    "96 孔板",
		Format:   96,
		Rows:     8,
		Columns:  12,
		Topology: "plate",
		Groups: map[string][]string{
			"g-ctrl":  {"B2", "E1", "E2"},
			"g-treat": {"F5", "H12"},
		},
		Samples: map[string]string{
			"B2": "Ctrl-1",
			"E1": "Ctrl-2",
		},
		PinnedWells:   []string{"E2"},
		ExcludedWells: []string{"F5"},
	}

	// Unconfirmed shrink 96 -> 24 must return *PlateFormatShrinkError and leave p untouched.
	patch, impact, err := ApplyPlateFormatSwitchChecked(nil, p, 24, false)
	if err == nil {
		t.Fatal("expected PlateFormatShrinkError on unconfirmed shrink")
	}
	var shrinkErr *PlateFormatShrinkError
	if !errors.As(err, &shrinkErr) {
		t.Fatalf("expected *PlateFormatShrinkError, got %T: %v", err, err)
	}
	if patch != nil {
		t.Fatal("expected nil patch when shrink guard cancels")
	}
	if impact == nil || !impact.RequiresConfirmation() || impact.RangeSummary != "E1–H12" {
		t.Fatalf("unexpected impact: %+v", impact)
	}
	if p.Format != 96 || p.Rows != 8 || p.Columns != 12 {
		t.Fatalf("plate dimensions mutated on refused shrink: %dx%d (%d)", p.Rows, p.Columns, p.Format)
	}
	if len(p.Groups["g-treat"]) != 2 || len(p.ExcludedWells) != 1 {
		t.Fatalf("plate wells mutated on refused shrink: groups=%v excluded=%v", p.Groups, p.ExcludedWells)
	}

	// Explicit confirmation proceeds cleanly.
	patch, impact2, err := ApplyPlateFormatSwitchChecked(nil, p, 24, true)
	if err != nil {
		t.Fatalf("confirmed shrink failed: %v", err)
	}
	if patch == nil || impact2 == nil || p.Format != 24 || p.Rows != 4 || p.Columns != 6 {
		t.Fatalf("expected clean switch to 24-well, got format=%d rows=%d cols=%d", p.Format, p.Rows, p.Columns)
	}
	if len(p.ExcludedWells) != 0 {
		t.Fatalf("expected OOB excluded well F5 pruned after confirmed shrink, got %v", p.ExcludedWells)
	}
}

func TestPlateUI_EdgePBSBlankSeparationAndLocalizedRoles(t *testing.T) {
	wells := map[string]plateui.WellState{
		"B2": {Group: "g-treat", SampleID: "T1", Role: "sample"},
		"B3": {Group: "g-treat", SampleID: "T2", Role: "sample"},
		"C2": {Group: "g-blank", Role: "blank"},
		"C3": {Group: "g-blank", Role: "blank"},
	}
	roles := map[string]string{
		"B2": "sample",
		"B3": "sample",
		"C2": "blank",
		"C3": "blank",
	}
	for _, w := range plateui.OuterRingWellIDs(8, 12) {
		roles[w] = "edge_pbs"
	}

	counts := plateui.CountWellCategories(wells, roles, 8, 12, false)
	if counts.Sample != 2 || counts.Blank != 2 || counts.EdgePBS != 36 || counts.Assigned != 40 {
		t.Fatalf("edge_pbs must not merge into blank: got %+v", counts)
	}
	summary := plateui.FormatWellSummaryText(counts, 96)
	if !strings.Contains(summary, "含样本 2") || !strings.Contains(summary, "空白对照 2") || !strings.Contains(summary, "外圈 PBS 36") {
		t.Fatalf("unexpected summary text: %q", summary)
	}

	// Zero raw English role leaks.
	for _, r := range []string{"sample", "blank", "edge_pbs", "ntc", "standard", "positive_control", "negative_control", "vehicle", "treatment", "unknown_raw_enum"} {
		lbl := plateui.RoleLabel(r)
		if lbl == "" || strings.Contains(lbl, "Blank") || strings.Contains(lbl, "NTC") || strings.Contains(lbl, "Std") || lbl == "unknown_raw_enum" {
			t.Fatalf("RoleLabel(%q) leaked raw English: %q", r, lbl)
		}
	}
}

func TestPlateUI_OOBReleaseAndPointerCancelNeverStick(t *testing.T) {
	st := &plateui.InteractionState{}
	arb := st.EnsureArbiter()

	// Simulate active marquee drag on plate.
	var lastSel []string
	wells := map[string]plateui.WellState{}
	props := plateui.Props{
		Wells:       wells,
		Rows:        8,
		Cols:        12,
		Interactive: true,
		State:       st,
		OnSelect:    func(ids []string) { lastSel = ids },
	}
	tt := ui.NewTesterWith(func() {
		th := theme.Palette(false)
		ui.Column().Children(func() {
			plateui.View(props)
		})
		_ = th
	}, 960, 640, ui.TesterOptions{})
	tt.Frame()

	// Simulate OOB drag via arbiter lease + out-of-bounds release.
	var forwarded []ui.PointerEvent
	arb.TryAcquireInner("uikit-plate-8x12", 0, 10, 10, ui.Rect{X: 0, Y: 0, W: 200, H: 150}, func() {
		st.CancelActiveDrag()
	}, func(ev ui.PointerEvent) {
		forwarded = append(forwarded, ev)
	})
	st.HandleOutOfBoundsPointer(ui.PointerEvent{Kind: ui.PointerMove, X: 999, Y: 999})
	if len(forwarded) != 1 || forwarded[0].X != 200 || forwarded[0].Y != 150 {
		t.Fatalf("expected OOB move clamped to (200,150), got %+v", forwarded)
	}
	st.HandleOutOfBoundsPointer(ui.PointerEvent{Kind: ui.PointerRelease, X: 999, Y: 999})
	if st.IsDragging() || arb.ActiveOwner() != 0 {
		t.Fatalf("expected drag and arbiter released after OOB release, dragging=%v owner=%v", st.IsDragging(), arb.ActiveOwner())
	}

	// Simulate PointerCancel cleanup.
	arb.TryAcquireInner("uikit-plate-8x12", 0, 10, 10, ui.Rect{X: 0, Y: 0, W: 200, H: 150}, func() {
		st.CancelActiveDrag()
	}, nil)
	st.HandleOutOfBoundsPointer(ui.PointerEvent{Kind: ui.PointerCancel})
	if st.IsDragging() || arb.ActiveOwner() != 0 {
		t.Fatalf("expected drag and arbiter cleared after PointerCancel, dragging=%v owner=%v", st.IsDragging(), arb.ActiveOwner())
	}
	_ = lastSel
}

func TestPlateUI_ShrinkConfirmGuardDefaultsToCancel(t *testing.T) {
	wells := map[string]plateui.WellState{
		"B2": {Group: "g1", SampleID: "S1"},
		"E1": {Group: "g1", SampleID: "S2"},
		"H12": {Group: "g2", SampleID: "S3"},
	}
	canceled := false
	confirmed := 0
	prompt := plateui.EvaluateShrinkPrompt(wells, nil, 8, 12, 24, 4, 6, func(fmtVal int) {
		confirmed = fmtVal
	}, func() {
		canceled = true
	})
	if prompt == nil || !strings.Contains(prompt.Summary, "E1–H12") {
		t.Fatalf("expected shrink prompt summarizing E1–H12, got %+v", prompt)
	}

	st := &plateui.InteractionState{}
	st.RequestShrinkConfirm(prompt)
	tt := ui.NewTesterWith(func() {
		plateui.View(plateui.Props{
			Wells:       wells,
			Rows:        8,
			Cols:        12,
			Interactive: true,
			State:       st,
		})
	}, 960, 640, ui.TesterOptions{})
	tt.Frame()
	if !tt.HasText("E1–H12") {
		t.Fatalf("expected confirmation prompt text E1–H12, got %v", tt.Texts())
	}
	if err := tt.Click("取消（保留原板）"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	if !canceled || confirmed != 0 {
		t.Fatalf("expected safe cancel without confirm, canceled=%v confirmed=%d", canceled, confirmed)
	}

	// Re-open and explicitly confirm.
	canceled = false
	st.RequestShrinkConfirm(prompt)
	tt.Frame()
	if err := tt.Click("确认裁剪并切换"); err != nil {
		t.Fatalf("click confirm: %v", err)
	}
	if confirmed != 24 || canceled {
		t.Fatalf("expected confirmed=24, got confirmed=%d canceled=%v", confirmed, canceled)
	}
}
