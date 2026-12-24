package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
)

func seedPantryFixture(tb testing.TB, dir string, nReagents, nCages int) (*app, []runs.PantryItem) {
	tb.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		tb.Fatal(err)
	}
	a := &app{}
	shelf := uint32(365)
	opened := uint32(60)
	nowRFC := time.Now().UTC().Format(time.RFC3339)

	store := pantryStore{
		Items:    make([]runs.PantryItem, 0, nReagents),
		Meta:     make(map[string]tools.PantryItemMeta, nReagents),
		Boxes:    []tools.PantryBox{{ID: "box-1", Name: "Cryo Box 1", Kind: tools.BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9}},
		Vivarium: make([]tools.VivariumCage, 0, nCages),
	}
	for i := 1; i <= nReagents; i++ {
		id := fmt.Sprintf("reagent-%04d", i)
		s := shelf
		o := opened
		store.Items = append(store.Items, runs.PantryItem{
			ID:                  id,
			LabelCode:           fmt.Sprintf("PN-%04d", i),
			Name:                fmt.Sprintf("Recombinant Antibody #%04d", i),
			Location:            "-80°C Rack A",
			PurchasedOn:         "2026-10-01",
			OpenedOn:            "2026-11-01",
			ShelfLifeDays:       &s,
			OpenedShelfLifeDays: &o,
			Revision:            1,
			CreatedAt:           nowRFC,
			UpdatedAt:           nowRFC,
		})
		store.Meta[id] = tools.PantryItemMeta{
			CatalogNo:         fmt.Sprintf("CAT-%05d", i),
			LotNo:             fmt.Sprintf("LOT-2026-%03d", i%100),
			VolumeNote:        "500 uL",
			BoxID:             "box-1",
			BoxSlot:           "A1",
			RemainingQty:      250,
			QtyUnit:           "uL",
			LowStockThreshold: 50,
		}
	}
	for i := 1; i <= nCages; i++ {
		store.Vivarium = append(store.Vivarium, tools.VivariumCage{
			ID:             fmt.Sprintf("viv-%04d", i),
			CageCode:       fmt.Sprintf("SPF-M%03d", i),
			Species:        "mouse_white",
			Strain:         "C57BL/6J",
			Genotype:       "WT",
			MaleCount:      4,
			FacilityGrade:  "SPF",
			Room:           "Barrier 302",
			RackPos:        fmt.Sprintf("IVC-A%d-%02d", (i%5)+1, i%20),
			DOB:            "2026-09-15",
			ArrivedOn:      "2026-10-20",
			QuarantineDays: 7,
			WeightG:        23.5,
			IACUCNo:        "IACUC-2026-042",
			Status:         "in_study",
			Milestones: []vivarium.Milestone{
				{ID: fmt.Sprintf("ms-%d", i), Kind: vivarium.MilestoneHarvest, DateYMD: "2026-12-30", Title: "Harvest"},
			},
		})
	}
	if err := savePantryStore(dir, store); err != nil {
		tb.Fatal(err)
	}
	return a, store.Items
}

func TestPantrySinglePassAndDeltaCompaction(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LABWORKBENCH_DATA_DIR", dir)
	a, items := seedPantryFixture(t, dir, 10, 5)
	targetID := items[0].ID

	// Verify single-pass parsing catches malformed JSON on vivarium and reagent lines.
	if _, err := parsePantryJSONL([]byte(`{"type":"vivarium","id":"v1","cageCode":` + "\n")); err == nil {
		t.Fatal("expected error on corrupt vivarium JSON line")
	}
	if _, err := parsePantryJSONL([]byte(`{"type":"reagent","id":"r1","name":"ok \"type\":\"vivarium\""}` + "\n")); err != nil {
		t.Fatalf("unexpected error on escaped type literal inside name: %v", err)
	}

	// Verify delta upsert persists without losing metadata and triggers compaction after threshold.
	for i := 0; i < 80; i++ {
		if _, err := a.localUpsertPantry(runs.PantryUpsert{
			ID:       targetID,
			Name:     fmt.Sprintf("Updated Antibody v%d", i),
			Location: "4°C Shelf B",
		}); err != nil {
			t.Fatalf("localUpsertPantry iteration %d: %v", i, err)
		}
	}
	// Force fresh disk parse by clearing cache.
	invalidatePantryCacheForDir(dir)
	reloaded, err := loadPantryStore(dir)
	if err != nil {
		t.Fatalf("reload after delta+compaction: %v", err)
	}
	if len(reloaded.Items) != 10 || len(reloaded.Vivarium) != 5 {
		t.Fatalf("unexpected counts after reload: items=%d viv=%d", len(reloaded.Items), len(reloaded.Vivarium))
	}
	found := false
	for _, it := range reloaded.Items {
		if it.ID == targetID {
			found = true
			if it.Name != "Updated Antibody v79" || it.Revision != 81 {
				t.Fatalf("unexpected updated item: %+v", it)
			}
		}
	}
	if !found {
		t.Fatalf("target item missing after reload")
	}
	if reloaded.Meta[targetID].CatalogNo != "CAT-00001" {
		t.Fatalf("metadata lost during delta upsert: %+v", reloaded.Meta[targetID])
	}

	// Verify file was compacted (no bloated 80+ duplicate lines).
	raw, err := os.ReadFile(filepath.Join(dir, pantryJSONLFileName))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Count(string(raw), "\n")
	if lines > 40 {
		t.Fatalf("expected compacted pantry.jsonl (<40 lines), got %d lines", lines)
	}

	// Verify delete compacts cleanly and item never resurrects after reload.
	if err := a.localDeletePantry(runs.PantryDelete{ID: targetID}); err != nil {
		t.Fatalf("localDeletePantry: %v", err)
	}
	invalidatePantryCacheForDir(dir)
	afterDel, err := loadPantryStore(dir)
	if err != nil {
		t.Fatalf("reload after delete: %v", err)
	}
	for _, it := range afterDel.Items {
		if it.ID == targetID {
			t.Fatalf("deleted item %s resurrected on reload", targetID)
		}
	}
}

func BenchmarkPantryLoad_2000Items(b *testing.B) {
	dir := b.TempDir()
	b.Setenv("LABWORKBENCH_DATA_DIR", dir)
	seedPantryFixture(b, dir, 2000, 200)

	b.Run("cold_parse", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			invalidatePantryCacheForDir(dir)
			st, err := loadPantryStore(dir)
			if err != nil || len(st.Items) != 2000 || len(st.Vivarium) != 200 {
				b.Fatalf("unexpected load result: err=%v items=%d viv=%d", err, len(st.Items), len(st.Vivarium))
			}
		}
	})

	// Prime cache once for warm benchmark.
	if _, err := loadPantryStore(dir); err != nil {
		b.Fatal(err)
	}

	b.Run("warm_stat_cached", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			st, err := loadPantryStore(dir)
			if err != nil || len(st.Items) != 2000 || len(st.Vivarium) != 200 {
				b.Fatalf("unexpected warm load result: err=%v items=%d viv=%d", err, len(st.Items), len(st.Vivarium))
			}
		}
	})
}

func BenchmarkPantrySingleItemUpsert_2000Items(b *testing.B) {
	b.Run("full_rewrite_baseline", func(b *testing.B) {
		dir := b.TempDir()
		b.Setenv("LABWORKBENCH_DATA_DIR", dir)
		_, items := seedPantryFixture(b, dir, 2000, 200)
		targetID := items[0].ID
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			invalidatePantryCacheForDir(dir)
			st, err := loadPantryStore(dir)
			if err != nil {
				b.Fatal(err)
			}
			next := clonePantryStore(st)
			for j := range next.Items {
				if next.Items[j].ID == targetID {
					next.Items[j].Revision++
					next.Items[j].Location = "4°C Shelf C"
					break
				}
			}
			if err := savePantryStore(dir, next); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("delta_append_o1", func(b *testing.B) {
		dir := b.TempDir()
		b.Setenv("LABWORKBENCH_DATA_DIR", dir)
		a, items := seedPantryFixture(b, dir, 2000, 200)
		targetID := items[0].ID
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := a.localUpsertPantry(runs.PantryUpsert{
				ID:       targetID,
				Name:     "Recombinant Antibody #0001",
				Location: "4°C Shelf C",
			}); err != nil {
				b.Fatal(err)
			}
		}
	})
}
