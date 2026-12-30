package timerbus

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memAdapter struct {
	kind          TimerSourceKind
	mu            sync.Mutex
	entries       map[string]GlobalTimerEntry
	listCalls     atomic.Int64
	notifyCalls   atomic.Int64
	canceledKeys  []string
	completedKeys []string
}

func newMemAdapter(kind TimerSourceKind, items ...GlobalTimerEntry) *memAdapter {
	m := &memAdapter{
		kind:    kind,
		entries: make(map[string]GlobalTimerEntry, len(items)),
	}
	for _, it := range items {
		it.Source = kind
		m.entries[it.Key] = it
	}
	return m
}

func (m *memAdapter) Kind() TimerSourceKind { return m.kind }

func (m *memAdapter) ListActive(time.Time) []GlobalTimerEntry {
	m.listCalls.Add(1)
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]GlobalTimerEntry, 0, len(m.entries))
	for _, e := range m.entries {
		if e.IsActive() {
			out = append(out, e)
		}
	}
	return out
}

func (m *memAdapter) StartOrResume(key string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	if !ok {
		return ErrTimerNotFound
	}
	e.Status = TimerRunning
	e.StartedAt = now.UTC()
	m.entries[key] = e
	return nil
}

func (m *memAdapter) Pause(key string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	if !ok {
		return ErrTimerNotFound
	}
	e.AccumulatedSec = e.ElapsedSec(now)
	e.StartedAt = time.Time{}
	e.Status = TimerPaused
	m.entries[key] = e
	return nil
}

func (m *memAdapter) Complete(key string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	if !ok {
		return ErrTimerNotFound
	}
	e.AccumulatedSec = e.ElapsedSec(now)
	e.StartedAt = time.Time{}
	e.Status = TimerCompleted
	m.entries[key] = e
	m.completedKeys = append(m.completedKeys, key)
	return nil
}

func (m *memAdapter) Cancel(key string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	if !ok {
		return ErrTimerNotFound
	}
	e.Status = TimerCancelled
	m.entries[key] = e
	m.canceledKeys = append(m.canceledKeys, key)
	return nil
}

func (m *memAdapter) MarkOvertimeNotified(key string) error {
	m.notifyCalls.Add(1)
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.entries[key]; ok {
		e.OvertimeNotified = true
		m.entries[key] = e
	}
	return nil
}

func TestXC002_MultiChannelPriorityAndDeduplication(t *testing.T) {
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	runAd := newMemAdapter(TimerSourceRun, GlobalTimerEntry{
		Key: "run:r1:op1", ActionKind: "wait", Title: "Run 等待",
		DocRelPath: "exp/a.md", RunID: "r1", StepOrOpID: "op1",
		Status: TimerRunning, PlannedSec: 600, StartedAt: now.Add(-120 * time.Second),
	})
	docAd := newMemAdapter(TimerSourceDocModule,
		GlobalTimerEntry{
			Key: "doc:exp/a.md:op1", ActionKind: "incubation", Title: "静态重复块",
			DocRelPath: "./exp/a.md", StepOrOpID: "op1",
			Status: TimerRunning, PlannedSec: 600, StartedAt: now.Add(-60 * time.Second),
		},
		GlobalTimerEntry{
			Key: "doc:exp/b.md:op2", ActionKind: "wait", Title: "其他文档等待",
			DocRelPath: "exp/b.md", StepOrOpID: "op2",
			Status: TimerRunning, PlannedSec: 300, StartedAt: now.Add(-200 * time.Second),
		},
	)
	rwsAd := newMemAdapter(TimerSourceRunWorkspace, GlobalTimerEntry{
		Key: "rws:w1:t1", ActionKind: "hands_on", Title: "人工加样",
		DocRelPath: "exp/c.md", RunID: "w1", StepOrOpID: "t1",
		Status: TimerRunning, PlannedSec: 0, StartedAt: now.Add(-30 * time.Second),
	})
	benchAd := newMemAdapter(TimerSourceBench, GlobalTimerEntry{
		Key: "bench:b1", ActionKind: "", Title: "独立秒表",
		Status: TimerRunning, PlannedSec: 180, StartedAt: now.Add(-200 * time.Second), // overtime -20s
	})

	bus := NewBus()
	bus.RegisterSource(runAd)
	bus.RegisterSource(docAd)
	bus.RegisterSource(rwsAd)
	bus.RegisterSource(benchAd)
	bus.RefreshFromSources(now)

	snap := bus.ActiveSnapshot(now)
	if len(snap) != 4 {
		t.Fatalf("expected 4 deduplicated entries (doc:exp/a.md:op1 suppressed), got %d: %+v", len(snap), snap)
	}
	// Urgency order: overtime (bench:b1) -> shortest countdown (doc:exp/b.md:op2 rem=100s) -> run:r1:op1 rem=480s -> hands_on stopwatch (rws:w1:t1).
	wantOrder := []string{"bench:b1", "doc:exp/b.md:op2", "run:r1:op1", "rws:w1:t1"}
	for i, want := range wantOrder {
		if snap[i].Key != want {
			t.Fatalf("position %d: got %s, want %s (full=%+v)", i, snap[i].Key, want, snap)
		}
	}
	if got := ActionKindLabel("incubation"); got != "等待" {
		t.Fatalf("legacy incubation alias must render as 等待, got %q", got)
	}
}

func TestXC002_WallClockRecoveryAndSingleShotOvertime(t *testing.T) {
	start := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	runAd := newMemAdapter(TimerSourceRun, GlobalTimerEntry{
		Key: "run:r1:op1", ActionKind: "wait", Title: "冷重启恢复",
		DocRelPath: "exp/a.md", RunID: "r1", StepOrOpID: "op1",
		Status: TimerRunning, PlannedSec: 1800, StartedAt: start,
	})
	bus := NewBus()
	bus.RegisterSource(runAd)
	bus.RefreshFromSources(start)
	beforeListCalls := runAd.listCalls.Load()

	// Simulate 45-minute sleep / cold restart: 15m overtime.
	after45m := start.Add(45 * time.Minute)
	if got := bus.ActiveSnapshot(after45m)[0].ElapsedSec(after45m); got != 2700 {
		t.Fatalf("expected wall-clock elapsed 2700s, got %d", got)
	}
	newly := bus.TickClock(after45m)
	if len(newly) != 1 || newly[0].Key != "run:r1:op1" || newly[0].Status != TimerOvertime {
		t.Fatalf("expected single overtime transition, got %+v", newly)
	}
	// Next 10 ticks MUST emit zero repeat notifications and zero ListActive disk scans.
	for i := 1; i <= 10; i++ {
		if again := bus.TickClock(after45m.Add(time.Duration(i) * time.Second)); len(again) != 0 {
			t.Fatalf("expected zero duplicate overtime notification at tick %d, got %+v", i, again)
		}
	}
	if runAd.listCalls.Load() != beforeListCalls {
		t.Fatalf("TickClock must perform zero source scans: before=%d after=%d", beforeListCalls, runAd.listCalls.Load())
	}
	if runAd.notifyCalls.Load() != 1 {
		t.Fatalf("MarkOvertimeNotified must fire exactly once, got %d", runAd.notifyCalls.Load())
	}
}

func TestXC002_RunEndCleansUpActiveTimersAndJump(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	runAd := newMemAdapter(TimerSourceRun,
		GlobalTimerEntry{Key: "run:r1:op1", RunID: "r1", Status: TimerRunning, PlannedSec: 600, StartedAt: now},
		GlobalTimerEntry{Key: "run:r2:op1", RunID: "r2", Status: TimerPaused, PlannedSec: 600, AccumulatedSec: 30},
	)
	bus := NewBus()
	bus.RegisterSource(runAd)
	bus.RefreshFromSources(now)

	var jumpedKey string
	bus.SetJumpHandler(func(e GlobalTimerEntry) { jumpedKey = e.Key })
	bus.OnJumpToSource(bus.ActiveSnapshot(now)[0])
	if jumpedKey != "run:r1:op1" {
		t.Fatalf("expected jump to run:r1:op1, got %q", jumpedKey)
	}

	bus.OnRunEnded("r1", now.Add(5*time.Second))
	snap := bus.ActiveSnapshot(now.Add(5 * time.Second))
	if len(snap) != 1 || snap[0].Key != "run:r2:op1" {
		t.Fatalf("expected only r2 timer left after r1 ended, got %+v", snap)
	}
}

func TestXC002_ConcurrentTickAndSnapshotRaceSafe(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	runAd := newMemAdapter(TimerSourceRun,
		GlobalTimerEntry{Key: "run:r1:op1", RunID: "r1", Status: TimerRunning, PlannedSec: 10, StartedAt: now},
	)
	bus := NewBus()
	bus.RegisterSource(runAd)
	bus.RefreshFromSources(now)

	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				tNow := now.Add(time.Duration(i) * time.Second)
				if id%2 == 0 {
					_ = bus.TickClock(tNow)
				} else {
					_ = bus.ActiveSnapshot(tNow)
				}
			}
		}(g)
	}
	wg.Wait()
}
