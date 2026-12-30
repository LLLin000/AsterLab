package search

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDefaultPartitionQuotasAndOverflow(t *testing.T) {
	q := DefaultPartitionQuotas()
	if q.Files != 6 || q.Assets != 4 || q.Pantry != 4 || q.Animals != 3 || q.Plugins != 3 || q.Snippets != 3 || q.ExternalLookup != 1 {
		t.Fatalf("unexpected default quotas: %+v", q)
	}
	files := []string{"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9"}
	sliced := ApplyPartitionQuota(PartitionFiles, "files", files, q)
	if len(sliced.Items) != 6 || sliced.Total != 9 || sliced.Overflow != 3 || sliced.TargetTab != "files" {
		t.Fatalf("unexpected partition slice: %+v", sliced)
	}
	if sliced.OverflowLabel != "查看全部 9 条 ↵" {
		t.Fatalf("unexpected overflow label: %q", sliced.OverflowLabel)
	}
	animals := []string{"c1", "c2", "c3"}
	exact := ApplyPartitionQuota(PartitionAnimals, "vivarium", animals, q)
	if len(exact.Items) != 3 || exact.Overflow != 0 || exact.OverflowLabel != "" {
		t.Fatalf("exact quota should have zero overflow: %+v", exact)
	}
}

func TestDualSearchEntryPointsPreserved(t *testing.T) {
	eps := DualSearchEntryPoints()
	if len(eps) != 2 {
		t.Fatalf("expected 2 entry points, got %d", len(eps))
	}
	if eps[0].Mode != EntryQuickSwitcher || eps[0].Shortcut != "Ctrl+O" {
		t.Fatalf("unexpected first entry point: %+v", eps[0])
	}
	if eps[1].Mode != EntryGlobalFullText || eps[1].Shortcut != "Ctrl+Shift+F" {
		t.Fatalf("unexpected second entry point: %+v", eps[1])
	}
}

func TestMatchTagExactOrNested(t *testing.T) {
	tags := []string{"assay/elisa", "WBC"}
	if !MatchTagExactOrNested(tags, "#assay") {
		t.Fatal("expected #assay to match nested tag assay/elisa")
	}
	if !MatchTagExactOrNested(tags, "assay/elisa") {
		t.Fatal("expected exact nested match")
	}
	if !MatchTagExactOrNested(tags, "#wbc") {
		t.Fatal("expected case-insensitive exact match")
	}
	if MatchTagExactOrNested(tags, "#elisa") {
		t.Fatal("must not fuzzily match nested leaf when not a prefix")
	}
	if MatchTagExactOrNested(tags, "#wb") {
		t.Fatal("must not match partial tag prefix without slash boundary")
	}
}

func TestPreserveCursorKey(t *testing.T) {
	rows := []string{"exp-1", "exp-2", "plug-1", "plug-2"}
	if got := PreserveCursorKey(rows, "exp-2"); got != 1 {
		t.Fatalf("expected cursor anchored at 1, got %d", got)
	}
	if got := PreserveCursorKey(rows, "missing"); got != 0 {
		t.Fatalf("expected fallback to 0, got %d", got)
	}
}

func TestAsyncSearchCoordinatorDropsStaleCallback(t *testing.T) {
	coord := NewAsyncSearchCoordinator()

	releaseOld := make(chan struct{})
	oldDone := make(chan struct{})
	newDone := make(chan struct{})

	var mu sync.Mutex
	var committed []string
	var oldCtxCanceled atomic.Bool

	coord.Dispatch(context.Background(), 2*time.Second, func(ctx context.Context) error {
		<-releaseOld
		if errors.Is(ctx.Err(), context.Canceled) {
			oldCtxCanceled.Store(true)
		}
		return ctx.Err()
	}, func(_ uint64, _ error) {
		mu.Lock()
		committed = append(committed, "stale")
		mu.Unlock()
		close(oldDone)
	})

	coord.Dispatch(context.Background(), 2*time.Second, func(ctx context.Context) error {
		return nil
	}, func(_ uint64, err error) {
		if err != nil {
			t.Errorf("unexpected error on fresh request: %v", err)
		}
		mu.Lock()
		committed = append(committed, "fresh")
		mu.Unlock()
		close(newDone)
	})

	select {
	case <-newDone:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for fresh async search")
	}

	close(releaseOld)
	// Give the stale goroutine time to attempt Commit and be dropped.
	deadline := time.Now().Add(time.Second)
	for coord.DroppedCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	if !oldCtxCanceled.Load() {
		t.Fatal("expected previous async search context to be canceled")
	}
	if coord.DroppedCount() != 1 {
		t.Fatalf("expected exactly 1 dropped stale callback, got %d", coord.DroppedCount())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(committed) != 1 || committed[0] != "fresh" {
		t.Fatalf("expected only fresh callback to commit, got %v", committed)
	}
}
