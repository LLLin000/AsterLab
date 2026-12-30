package plate

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func settleSprint2Anim(tt *ui.Tester) {
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
}

func TestSprint2OuterRingPBSSeals36AndLeaves60Inner(t *testing.T) {
	ring := OuterRingWellIDs(8, 12)
	if len(ring) != 36 {
		t.Fatalf("expected 36 perimeter wells on 96-well plate, got %d: %v", len(ring), ring)
	}
	ringSet := map[string]bool{}
	for _, id := range ring {
		ringSet[id] = true
		if !IsOuterRingWell(id, 8, 12) {
			t.Fatalf("IsOuterRingWell(%q, 8, 12) = false, want true", id)
		}
	}
	for _, sample := range []string{"A1", "A12", "H1", "H12", "B1", "G1", "B12", "G12"} {
		if !ringSet[sample] {
			t.Fatalf("missing expected perimeter well %q", sample)
		}
	}
	for _, inner := range []string{"B2", "C4", "C6", "G11"} {
		if ringSet[inner] || IsOuterRingWell(inner, 8, 12) {
			t.Fatalf("inner well %q must not be in outer ring", inner)
		}
	}

	// Pre-populate 60 inner wells + 1 border well.
	wells := map[string]WellState{}
	for r := 1; r <= 6; r++ {
		for c := 1; c <= 10; c++ {
			id := wellID(r, c)
			wells[id] = WellState{Group: "g-dox", SampleID: fmt.Sprintf("S-%s", id)}
		}
	}
	sealed := ApplyOuterRingPBS(wells, 8, 12, true)
	if len(sealed) != 96 {
		t.Fatalf("expected 96 total entries after sealing outer ring, got %d", len(sealed))
	}
	pbsCount := 0
	innerCount := 0
	for id, ws := range sealed {
		if IsOuterRingWell(id, 8, 12) {
			if !IsPBSBarrierWell(ws, ws.Role) {
				t.Fatalf("border well %q not marked as PBS barrier: %+v", id, ws)
			}
			pbsCount++
		} else {
			if ws.Group != "g-dox" || ws.SampleID != "S-"+id {
				t.Fatalf("inner well %q mutated unexpectedly: %+v", id, ws)
			}
			innerCount++
		}
	}
	if pbsCount != 36 || innerCount != 60 {
		t.Fatalf("got pbs=%d inner=%d, want pbs=36 inner=60", pbsCount, innerCount)
	}
	if !HasOuterRingPBS(sealed, nil, 8, 12) {
		t.Fatalf("HasOuterRingPBS should report true")
	}

	// Unsealing removes the 36 PBS barriers and keeps all 60 inner wells intact.
	unsealed := ApplyOuterRingPBS(sealed, 8, 12, false)
	if len(unsealed) != 60 {
		t.Fatalf("expected 60 wells after unsealing PBS outer ring, got %d", len(unsealed))
	}
	if HasOuterRingPBS(unsealed, nil, 8, 12) {
		t.Fatalf("HasOuterRingPBS should report false after unsealing")
	}
}

func TestSprint2CustomSerialDilutionFactors(t *testing.T) {
	// 3-fold dilution
	threeFold, err := ComputeSerialDilution(30, 3, 4)
	if err != nil {
		t.Fatalf("ComputeSerialDilution(30, 3, 4): %v", err)
	}
	want3 := []float64{30, 10, 3.3333, 1.1111}
	for i, w := range want3 {
		if math.Abs(threeFold[i]-w) > 0.01 {
			t.Fatalf("3-fold step %d: got %.4f, want %.4f", i, threeFold[i], w)
		}
	}

	// Half-log (√10 ≈ 3.162) dilution: 30 -> 9.49 -> 3.00 -> 0.95 -> 0.30
	halfLog, err := ComputeSerialDilution(30, 3.162, 5)
	if err != nil {
		t.Fatalf("ComputeSerialDilution(30, 3.162, 5): %v", err)
	}
	wantHL := []string{"30.00", "9.49", "3.00", "0.95", "0.30"}
	for i, want := range wantHL {
		got := fmt.Sprintf("%.2f", halfLog[i])
		if got != want {
			t.Fatalf("half-log step %d: got %s (%.4f), want %s", i, got, halfLog[i], want)
		}
	}

	// Label formatting
	for factor, wantLbl := range map[float64]string{
		2:     "÷2",
		3:     "÷3",
		3.162: "÷3.162",
		10:    "÷10",
		4.5:   "÷4.5",
	} {
		if got := FormatDilutionFactor(factor); got != wantLbl {
			t.Fatalf("FormatDilutionFactor(%v) = %q, want %q", factor, got, wantLbl)
		}
	}

	// Reject invalid factor <= 1
	if _, err := ComputeSerialDilution(30, 1, 3); err == nil {
		t.Fatalf("expected error for dilution factor == 1")
	}
	if _, err := ComputeSerialDilution(30, 0.5, 3); err == nil {
		t.Fatalf("expected error for dilution factor < 1")
	}
}

func TestSprint2GeometricToolbarAndMobileDosingChecklist(t *testing.T) {
	// 1. Desktop geometric toolbar test
	stDesk := &InteractionState{}
	outerPBS := false
	dilFactor := 3.162
	excluded := map[string]bool{"C6": true}
	wells := ApplyOuterRingPBS(map[string]WellState{
		"C4": {Group: "g-dox", SampleID: "3.16 uM"},
		"C6": {Group: "g-dox", SampleID: "0.32 uM"},
	}, 8, 12, false)

	var deskRev *ui.Signal[int]
	ttDesk := ui.NewTester(func() {
		deskRev = ui.NewSignal(0)
		ui.DynamicOn(deskRev.Get, func(int) {
			View(Props{
				Rows:                 8,
				Cols:                 12,
				Interactive:          true,
				ShowGeometricToolbar: true,
				OuterRingPBS:         outerPBS,
				DilutionFactor:       dilFactor,
				Wells:                wells,
				SelectedIDs:          []string{"C4"},
				ExcludedIDs:          excluded,
				State:                stDesk,
				OnToggleOuterRingPBS: func(enabled bool) {
					outerPBS = enabled
					wells = ApplyOuterRingPBS(wells, 8, 12, enabled)
					deskRev.Update(func(n int) int { return n + 1 })
				},
				OnDilutionFactorChange: func(f float64) {
					dilFactor = f
					deskRev.Update(func(n int) int { return n + 1 })
				},
				OnToggleExclude: func(ids []string) {
					for _, id := range ids {
						excluded[id] = !excluded[id]
					}
					deskRev.Update(func(n int) int { return n + 1 })
				},
			})
		})
	}, 1100, 720)
	ttDesk.Frame()
	settleSprint2Anim(ttDesk)

	joined := strings.Join(ttDesk.Texts(), " | ")
	for _, want := range []string{"▢ 外圈 PBS", "÷3.162", "⊘ 标污染孔"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("desktop geometric toolbar missing %q, got texts: %s", want, joined)
		}
	}

	// Click 1-click Outer Ring PBS seal
	if err := ttDesk.Click("外圈 PBS"); err != nil {
		t.Fatalf("click 外圈 PBS: %v", err)
	}
	settleSprint2Anim(ttDesk)
	if !outerPBS {
		t.Fatalf("expected outerPBS toggled true")
	}
	if !ttDesk.HasText("60 有效孔 + 36 PBS") {
		t.Fatalf("expected summary '60 有效孔 + 36 PBS', texts=%v", ttDesk.Texts())
	}

	// 2. Mobile Cell-Room Dosing Checklist skips both PBS outer ring AND unassigned empty wells (FS-2026-005F)
	var dc DosingChecklistState
	partialActive := dc.ActiveWells(8, 12, wells, nil, true)
	if len(partialActive) != 2 || partialActive[0] != "C4" || partialActive[1] != "C6" {
		t.Fatalf("expected ActiveWells to skip unassigned wells and return [C4 C6], got %v", partialActive)
	}
	fullInner := ApplyOuterRingPBS(map[string]WellState{}, 8, 12, true)
	for r := 1; r <= 6; r++ {
		for col := 1; col <= 10; col++ {
			fullInner[wellID(r, col)] = WellState{Group: "g-dox"}
		}
	}
	active := dc.ActiveWells(8, 12, fullInner, nil, true)
	if len(active) != 60 {
		t.Fatalf("expected 60 active assigned non-PBS wells, got %d", len(active))
	}
	if active[0] != "B2" || active[len(active)-1] != "G11" {
		t.Fatalf("expected active wells B2..G11 skipping PBS border, got first=%s last=%s", active[0], active[len(active)-1])
	}
	cur := dc.EnsureCurrent(active)
	if cur != "B2" {
		t.Fatalf("expected initial cursor B2, got %s", cur)
	}
	confirmed, next := dc.ConfirmCurrent(active, map[string]bool{"B3": true})
	if confirmed != "B2" || next != "B4" {
		t.Fatalf("ConfirmCurrent skipping excluded B3: got confirmed=%s next=%s, want B2/B4", confirmed, next)
	}
	if !dc.Dosed["B2"] || dc.DosedCount(active) != 1 {
		t.Fatalf("expected B2 marked dosed (count=1), got dosed=%v", dc.Dosed)
	}

	// Render mobile sheet with DosingMode enabled at 402×874
	stMob := &InteractionState{
		MobileSheetOpen: true,
		OuterRingPBS:    true,
		DilutionFactor:  3.162,
	}
	dosedMap := map[string]bool{}
	ttMob := ui.NewTester(func() {
		View(Props{
			Rows:           8,
			Cols:           12,
			Interactive:    true,
			OuterRingPBS:   true,
			DilutionFactor: 3.162,
			DosingMode:     true,
			DosedWells:     dosedMap,
			Wells:          fullInner,
			ExcludedIDs:    map[string]bool{"B3": true},
			State:          stMob,
			OnDosedChange: func(next map[string]bool) {
				dosedMap = next
			},
		})
	}, 402, 874)
	ttMob.SetInsets(44, 0, 34, 0)
	ttMob.Frame()
	settleSprint2Anim(ttMob)

	mobJoined := strings.Join(ttMob.Texts(), " | ")
	if !strings.Contains(mobJoined, "逐孔防呆打卡") || !strings.Contains(mobJoined, "确认 B2 已加药 → B4") || !strings.Contains(mobJoined, "已加 0 / 60 孔") {
		t.Fatalf("mobile dosing checklist missing expected state text: %s", mobJoined)
	}

	if err := ttMob.Click("确认已加药"); err != nil {
		t.Fatalf("click 确认已加药: %v", err)
	}
	settleSprint2Anim(ttMob)
	if !dosedMap["B2"] {
		t.Fatalf("expected B2 dosed after tap, dosedMap=%v", dosedMap)
	}
	mobAfter := strings.Join(ttMob.Texts(), " | ")
	if !strings.Contains(mobAfter, "已加 1 / 60 孔") || !strings.Contains(mobAfter, "确认 B4 已加药") || !strings.Contains(mobAfter, "✓") {
		t.Fatalf("mobile dosing checklist did not advance cleanly after confirm: %s", mobAfter)
	}
}
