package vault

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/labio"
)

func TestInstrumentWatcherIngestDedupAndCallback(t *testing.T) {
	vaultRoot := t.TempDir()
	v, err := Open(vaultRoot)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}
	watchDir := t.TempDir()

	var mu sync.Mutex
	var events []IngestedInstrumentFile

	watcher, err := NewInstrumentWatcher(v, WatchIngestConfig{
		WatchDirs:    []string{watchDir},
		PollInterval: 30 * time.Millisecond,
		OnIngest: func(ev IngestedInstrumentFile) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("NewInstrumentWatcher: %v", err)
	}

	csvPlate := strings.Join([]string{
		"Well,Group,OD450",
		"A1,Control,0.910",
		"A2,Control,0.895",
		"B1,Drug,0.412",
	}, "\n")
	src1 := filepath.Join(watchDir, "biotek_run1.csv")
	if err := os.WriteFile(src1, []byte(csvPlate), 0o644); err != nil {
		t.Fatal(err)
	}
	// Temp office lock file must be ignored.
	if err := os.WriteFile(filepath.Join(watchDir, "~$biotek_run1.xlsx"), []byte("lock"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := watcher.ScanOnce(context.Background())
	if err != nil {
		t.Fatalf("ScanOnce: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 ingested file, got %d", len(got))
	}
	ev1 := got[0]
	if ev1.Deduplicated {
		t.Fatalf("first ingest should not be marked deduplicated")
	}
	if !strings.HasPrefix(ev1.AssetPath, "./assets/") {
		t.Fatalf("expected asset stored under ./assets/, got %q", ev1.AssetPath)
	}
	if ev1.Preview == nil || ev1.Preview.PlateFormat != 96 || ev1.Preview.WellCount != 3 || !ev1.Preview.HasGroup {
		t.Fatalf("unexpected plate preview metadata: %+v", ev1.Preview)
	}
	if ev1.Plate == nil || *ev1.Plate.Wells["A1"].Value != 0.910 {
		t.Fatalf("expected parsed plate well A1=0.910, got %+v", ev1.Plate)
	}

	// Verify immutable archived copy exists in <Vault>/assets/.
	archivedBytes, err := os.ReadFile(v.AbsPath(ev1.AssetPath))
	if err != nil || string(archivedBytes) != csvPlate {
		t.Fatalf("archived copy mismatch: err=%v", err)
	}

	// Rescanning identical path must produce 0 new events.
	got2, err := watcher.ScanOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got2) != 0 {
		t.Fatalf("expected 0 new events on unchanged rescan, got %d", len(got2))
	}

	// Dropping a different filename with identical SHA-256 content must deduplicate to same asset.
	src2 := filepath.Join(watchDir, "biotek_run1_copy.csv")
	if err := os.WriteFile(src2, []byte(csvPlate), 0o644); err != nil {
		t.Fatal(err)
	}
	got3, err := watcher.ScanOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got3) != 1 || !got3[0].Deduplicated || got3[0].AssetPath != ev1.AssetPath {
		t.Fatalf("expected SHA-256 deduplication to %q, got %+v", ev1.AssetPath, got3)
	}

	// Test background polling loop picks up a newly exported XLSX file.
	xlsxBytes, err := labio.ExportXLSX([]labio.XLSXSheet{
		{
			Name:    "Readout",
			Headers: []string{"Well", "OD450"},
			Rows:    [][]string{{"A1", "0.777"}, {"B2", "0.333"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := watcher.Start(ctx); err != nil {
		t.Fatalf("watcher.Start: %v", err)
	}

	if err := os.WriteFile(filepath.Join(watchDir, "tecan_export.xlsx"), xlsxBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	foundXLSX := false
	for time.Now().Before(deadline) {
		mu.Lock()
		for _, e := range events {
			if e.FileName == "tecan_export.xlsx" {
				foundXLSX = true
				if e.Preview == nil || e.Preview.Format != "xlsx" || e.Preview.WellCount != 2 {
					t.Fatalf("unexpected xlsx preview: %+v", e.Preview)
				}
			}
		}
		mu.Unlock()
		if foundXLSX {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	watcher.Stop()
	if !foundXLSX {
		t.Fatalf("background watcher did not ingest tecan_export.xlsx before deadline")
	}
}
