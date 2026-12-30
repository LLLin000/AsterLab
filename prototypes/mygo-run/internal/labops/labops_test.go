package labops

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testSubscriber struct {
	scope  ChangeScope
	mu     sync.Mutex
	events []ChangeEvent
}

func (s *testSubscriber) LabOpsScope() ChangeScope { return s.scope }
func (s *testSubscriber) OnLabOpsChanged(ev ChangeEvent) {
	s.mu.Lock()
	s.events = append(s.events, ev)
	s.mu.Unlock()
}

func TestXC003_ProjectionBusScopeFilteringAndColdStartMeta(t *testing.T) {
	bus := NewProjectionBus()
	reagentSub := &testSubscriber{scope: ScopeReagent}
	boxSub := &testSubscriber{scope: ScopeBox}
	allSub := &testSubscriber{scope: ScopeAll}

	unsubBox := bus.Subscribe(boxSub)
	defer bus.Subscribe(reagentSub)()
	defer bus.Subscribe(allSub)()

	// Cold start EnsureMetaLoaded retries after failure, then latches once.
	var calls atomic.Int32
	if err := bus.EnsureMetaLoaded(func() error {
		calls.Add(1)
		return errors.New("temp io err")
	}); err == nil {
		t.Fatalf("expected transient error propagated")
	}
	if err := bus.EnsureMetaLoaded(func() error { calls.Add(1); return nil }); err != nil {
		t.Fatalf("unexpected retry error: %v", err)
	}
	if err := bus.EnsureMetaLoaded(func() error { calls.Add(1); return nil }); err != nil {
		t.Fatalf("unexpected cached call error: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected exactly 2 loader invocations (fail+succeed+cached), got %d", calls.Load())
	}

	ev1 := bus.NotifyMutated(ChangeEvent{Scope: ScopeReagent, ItemIDs: []string{"item-1"}, Source: "ui"})
	if ev1.Revision != 1 {
		t.Fatalf("expected revision 1, got %d", ev1.Revision)
	}
	if len(reagentSub.events) != 1 || len(allSub.events) != 1 || len(boxSub.events) != 0 {
		t.Fatalf("scope filter mismatch: reagent=%d box=%d all=%d", len(reagentSub.events), len(boxSub.events), len(allSub.events))
	}

	unsubBox()
	bus.NotifyMutated(ChangeEvent{Scope: ScopeBox, BoxIDs: []string{"box-80"}, Source: "ui"})
	if len(boxSub.events) != 0 || len(allSub.events) != 2 {
		t.Fatalf("unsubscribe failed: box=%d all=%d", len(boxSub.events), len(allSub.events))
	}
}

func TestXC003_ReversalLedger5sUndoAndAppendOnlyReversal(t *testing.T) {
	bus := NewProjectionBus()
	sub := &testSubscriber{scope: ScopeReagent}
	bus.Subscribe(sub)
	ledger := NewReversalLedger(bus)

	t0 := time.Date(2026, 12, 30, 14, 0, 0, 0, time.Local)
	tx, tok, err := ledger.RecordTx(TxRecord{
		ItemID:        "r-pbs",
		Kind:          TxOut,
		Delta:         -5.0,
		Unit:          "mL",
		ExperimentRef: "exp/wb.md",
		Operator:      "alice",
	}, "领用 PBS 5 mL", t0)
	if err != nil {
		t.Fatalf("RecordTx failed: %v", err)
	}
	if got := ledger.Balance("r-pbs", 50); got != 45 {
		t.Fatalf("expected balance 45, got %v", got)
	}

	// Undo within 5 seconds appends a Kind=TxUndo reversal row instead of deleting orig tx.
	res, err := ledger.Undo(tok, t0.Add(3*time.Second))
	if err != nil {
		t.Fatalf("Undo within 5s failed: %v", err)
	}
	if res.ReversalTx == nil || res.ReversalTx.Kind != TxUndo || res.ReversalTx.ReversesTxID != tx.TxID || res.ReversalTx.Delta != 5.0 {
		t.Fatalf("unexpected reversal tx: %+v", res.ReversalTx)
	}
	if len(ledger.Transactions()) != 2 {
		t.Fatalf("ledger must be append-only (2 rows: orig + undo), got %d", len(ledger.Transactions()))
	}
	if got := ledger.Balance("r-pbs", 50); got != 50 {
		t.Fatalf("expected restored balance 50, got %v", got)
	}
	// Double undo must fail cleanly.
	if _, err := ledger.Undo(tok, t0.Add(4*time.Second)); !errors.Is(err, ErrUndoAlreadyApplied) {
		t.Fatalf("expected ErrUndoAlreadyApplied, got %v", err)
	}

	// Expired (>5s) undo must fail cleanly.
	_, tok2, err := ledger.RecordTx(TxRecord{ItemID: "r-pbs", Kind: TxOut, Delta: -2, Unit: "mL"}, "", t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Undo(tok2, t0.Add(UndoWindow+time.Millisecond)); !errors.Is(err, ErrUndoExpired) {
		t.Fatalf("expected ErrUndoExpired after 5s, got %v", err)
	}
	if len(sub.events) < 3 {
		t.Fatalf("expected broadcast events for RecordTx + Undo + RecordTx, got %d", len(sub.events))
	}

	// Sealed-referenced entity cannot be silently deleted.
	ledger.SetSealedRefChecker(func(scope ChangeScope, id string) bool {
		return scope == ScopeReagent && id == "r-pbs"
	})
	if err := ledger.CanDelete(ScopeReagent, "r-pbs"); !errors.Is(err, ErrSealedEntityMutation) {
		t.Fatalf("expected ErrSealedEntityMutation, got %v", err)
	}
}

func TestXC006_LiveBindingAndSealedFreezeComparison(t *testing.T) {
	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.Local)

	// 1. reagent_budget: live drift vs sealed frozen immutability.
	rFrozen := ReagentBudgetSnapshot{ItemID: "r-ab1", Name: "Anti-GFP", RemainingQty: 50, Unit: "µL", LotNo: "L1"}
	rLive := ReagentBudgetSnapshot{ItemID: "r-ab1", Name: "Anti-GFP", RemainingQty: 5, Unit: "µL", LotNo: "L1", LowStock: true}
	rFreeze := FreezeReagentSnapshot(rFrozen, "seal", 7, "seal-001", now)
	rContract := BindingContract{TargetKind: BindReagent, Mode: "frozen", VaultURI: "pantry://item/r-ab1", Freeze: &rFreeze}
	rc := CompareReagentBinding(rContract, rFrozen, &rLive, true)
	if rc.Status != BindingFrozen || !rc.Drifted || rc.CanUnfreeze {
		t.Fatalf("unexpected sealed reagent comparison: %+v", rc)
	}
	if _, err := UnfreezeBinding(rContract, true); !errors.Is(err, ErrSealedUnfreezeBlocked) {
		t.Fatalf("expected ErrSealedUnfreezeBlocked, got %v", err)
	}

	// 2. cryo_box: drift + slot collision guard + missing entity graceful fallback.
	boxFrozen := CryoBoxSnapshot{
		BoxID: "box-80", BoxName: "-80°C Box #1", ZoneLabel: "-80°C", Rows: 9, Cols: 9,
		OccupiedSlot: map[string]string{"A1": "HeLa-P3"},
	}
	boxLive := CryoBoxSnapshot{
		BoxID: "box-80", BoxName: "-80°C Box #1", ZoneLabel: "-80°C", Rows: 9, Cols: 9,
		OccupiedSlot: map[string]string{"A1": "HeLa-P3", "A2": "HEK293-Other"},
	}
	boxFreeze := FreezeCryoBoxSnapshot(boxFrozen, "bind", 3, "", now)
	boxContract := BindingContract{TargetKind: BindCryoBox, Mode: "live", BoxID: "box-80", Freeze: &boxFreeze}
	bc := CompareCryoBoxBinding(boxContract, boxFrozen, &boxLive, []CryoSlotPlacement{
		{Slot: "a2", SampleID: "NEW-TUBE"},
		{Slot: "A3", SampleID: "EMPTY-OK"},
	}, false)
	if bc.Status != BindingLiveDrifted || !bc.Drifted {
		t.Fatalf("expected live drift on cryo_box, got %+v", bc)
	}
	if len(bc.SlotCollisions) != 1 || bc.SlotCollisions[0] != "A2" {
		t.Fatalf("expected slot collision on A2, got %+v", bc.SlotCollisions)
	}
	missBox := CompareCryoBoxBinding(boxContract, boxFrozen, nil, nil, false)
	if missBox.Status != BindingMissing {
		t.Fatalf("expected BindingMissing fallback when box absent, got %+v", missBox)
	}

	// 3. animal_cage: harvested animal conflict + capacity overflow detection.
	cageFrozen := AnimalCageSnapshot{
		CageID: "C-101", MaxPerCage: 5,
		Animals: []AnimalSnapshot{
			{AnimalID: "M-01", Sex: "M", WeightG: 22.0, Status: "active", Group: "Ctrl"},
			{AnimalID: "M-02", Sex: "M", WeightG: 23.1, Status: "active", Group: "Ctrl"},
			{AnimalID: "M-03", Sex: "M", WeightG: 21.8, Status: "active", Group: "Ctrl"},
		},
	}
	cageLive := AnimalCageSnapshot{
		CageID: "C-101", MaxPerCage: 5,
		Animals: []AnimalSnapshot{
			{AnimalID: "M-01", Sex: "M", WeightG: 22.5, Status: "active", Group: "Ctrl"},
			{AnimalID: "M-02", Sex: "M", WeightG: 23.4, Status: "active", Group: "Ctrl"},
			{AnimalID: "M-03", Sex: "M", WeightG: 21.8, Status: "harvested", Group: "Ctrl"},
			{AnimalID: "M-04", Sex: "M", WeightG: 24.0, Status: "active", Group: "Ctrl"},
			{AnimalID: "M-05", Sex: "M", WeightG: 22.1, Status: "active", Group: "Ctrl"},
		},
	}
	cageFreeze := FreezeAnimalCageSnapshot(cageFrozen, "bind", 4, "", now)
	cageContract := BindingContract{TargetKind: BindVivarium, Mode: "live", VivariumCages: []string{"C-101"}, Freeze: &cageFreeze}
	cc := CompareAnimalCageBinding(cageContract, cageFrozen, &cageLive, []string{"M-03", "M-06", "M-07"}, false)
	if cc.Status != BindingLiveDrifted {
		t.Fatalf("expected drifted animal_cage status, got %+v", cc)
	}
	if len(cc.HarvestedActiveConflict) != 1 || cc.HarvestedActiveConflict[0] != "M-03" {
		t.Fatalf("expected harvested conflict M-03, got %+v", cc.HarvestedActiveConflict)
	}
	if !cc.CapacityExceeded {
		t.Fatalf("expected capacity exceeded (4 active + 2 new > 5), got %+v", cc)
	}
}
