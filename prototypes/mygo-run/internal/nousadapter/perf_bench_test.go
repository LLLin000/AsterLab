package nousadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/modules/runs"
	"github.com/LLLin000/AsterNous/pkg/host"
)

const (
	perfBenchVivariumQuery = "vivarium://cages?grade=SPF&strain=C57BL/6J&sex=M&age_wk=8-10&status=active&sort=age_wk:asc&limit=30"
	perfBenchPantryQuery   = "pantry://items?zone=-80,-20&status=low,near_expiry&q=Ki67&limit=30"
)

type perfLatencyStats struct {
	Samples int
	Min     time.Duration
	P50     time.Duration
	P95     time.Duration
	P99     time.Duration
	Max     time.Duration
	Mean    time.Duration
}

func computePerfLatencyStats(samples []time.Duration) perfLatencyStats {
	if len(samples) == 0 {
		return perfLatencyStats{}
	}
	sorted := append([]time.Duration(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	var sum time.Duration
	for _, d := range sorted {
		sum += d
	}
	pct := func(p float64) time.Duration {
		idx := int(math.Ceil(p*float64(len(sorted)))) - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sorted) {
			idx = len(sorted) - 1
		}
		return sorted[idx]
	}
	return perfLatencyStats{
		Samples: len(sorted),
		Min:     sorted[0],
		P50:     pct(0.50),
		P95:     pct(0.95),
		P99:     pct(0.99),
		Max:     sorted[len(sorted)-1],
		Mean:    sum / time.Duration(len(sorted)),
	}
}

type syntheticScaleDataset struct {
	VaultRoot     string
	PristineBytes []byte
	CageCount     int
	ReagentCount  int
	BoxCount      int
	SplitCageIDs  []string
	DispenseID    string
	SelectCageIDs []string
}

func buildSyntheticCanonicalPantryStore(now time.Time) (canonicalPantryStore, []string, string) {
	strains := []string{"C57BL/6J", "C57BL/6J", "BALB/c", "ICR", "NOD/SCID", "SD"}
	grades := []string{"SPF", "SPF", "SPF", "conventional", "isolator"}
	statuses := []string{"active", "active", "active", "in_study", "quarantine", "breeding", "archived"}
	rooms := []string{"A1", "A2", "B1", "B2", "C1"}
	genotypes := []string{"WT", "WT", "KO+/-", "Tg+", "flox/flox"}
	vendors := []string{"Vital River", "GemPharmatech", "Jackson Lab", "Charles River"}
	rowLetters := []byte{'A', 'B', 'C', 'D', 'E', 'F', 'G', 'H'}

	cages := make([]tools.VivariumCage, 0, 1000)
	splitIDs := make([]string, 0, 300)
	for i := 0; i < 1000; i++ {
		id := fmt.Sprintf("cage-%04d", i+1)
		code := fmt.Sprintf("C-%04d", i+1)
		strain := strains[i%len(strains)]
		grade := grades[i%len(grades)]
		status := statuses[i%len(statuses)]
		room := rooms[i%len(rooms)]
		ageWk := 6 + (i % 9) // 6..14 weeks; plenty in 8..10 weeks
		dob := now.AddDate(0, 0, -(ageWk * 7)).Format("2006-01-02")
		arrived := now.AddDate(0, 0, -(ageWk*7 - 21)).Format("2006-01-02")

		species := labsticker.AnimalSpeciesID("mouse")
		weight := 20.5 + float64(ageWk-6)*0.65 + float64(i%5)*0.2
		if strain == "SD" {
			species = labsticker.AnimalSpeciesID("rat")
			weight = 210.0 + float64(ageWk-6)*12.0
		}

		var maleCnt, femaleCnt int
		switch i % 3 {
		case 0:
			maleCnt, femaleCnt = 4+(i%2), 0
		case 1:
			maleCnt, femaleCnt = 0, 4+(i%2)
		default:
			maleCnt, femaleCnt = 2, 2
		}

		// Guarantee deterministic high-population SPF C57BL/6J 8-10wk male active cages
		// for both filtering and split benchmarks.
		if i < 200 {
			strain = "C57BL/6J"
			species = labsticker.AnimalSpeciesID("mouse")
			grade = "SPF"
			status = "active"
			ageWk = 8 + (i % 3)
			dob = now.AddDate(0, 0, -(ageWk * 7)).Format("2006-01-02")
			maleCnt, femaleCnt = 5, 0
			weight = 22.0 + float64(i%10)*0.25
			splitIDs = append(splitIDs, id)
		}

		rackPos := fmt.Sprintf("R%d-%c%d", (i/40)+1, rowLetters[(i/5)%len(rowLetters)], (i%5)+1)
		cages = append(cages, tools.VivariumCage{
			ID:             id,
			CageCode:       code,
			Species:        species,
			Strain:         strain,
			Genotype:       genotypes[i%len(genotypes)],
			MaleCount:      maleCnt,
			FemaleCount:    femaleCnt,
			FacilityGrade:  grade,
			Room:           room,
			RackPos:        rackPos,
			DOB:            dob,
			ArrivedOn:      arrived,
			QuarantineDays: 7,
			WeightG:        math.Round(weight*10) / 10,
			IACUCNo:        fmt.Sprintf("IACUC-2026-%03d", (i%12)+1),
			IACUCExpiresOn: now.AddDate(1, 0, 0).Format("2006-01-02"),
			Vendor:         vendors[i%len(vendors)],
			Status:         status,
			ExperimentRef:  fmt.Sprintf("exp-%03d.asterml", (i%25)+1),
			HealthNotes:    "Routine SPF health check normal",
			UpdatedAt:      now.Format("2006-01-02 15:04"),
		})
	}

	// Build 50 canonical freezer/rack boxes + 1,950 canonical reagents = 2,000 pantry records
	// (every reagent carries camelCase fields + nested PantryItemMeta).
	zones := []string{"-80", "-20", "4C", "ambient", "-196"}
	boxKinds := []tools.PantryBoxKind{tools.BoxCryo9x9, tools.BoxCryo10x10, tools.BoxEP50, tools.BoxFalcon15}
	boxes := make([]tools.PantryBox, 0, 50)
	for b := 0; b < 50; b++ {
		z := zones[b%len(zones)]
		kind := boxKinds[b%len(boxKinds)]
		rows, cols := 9, 9
		if kind == tools.BoxCryo10x10 {
			rows, cols = 10, 10
		} else if kind == tools.BoxEP50 {
			rows, cols = 5, 10
		}
		boxes = append(boxes, tools.PantryBox{
			ID:       fmt.Sprintf("box-%03d", b+1),
			Name:     fmt.Sprintf("%s Cryo Box %02d", z, b+1),
			Kind:     kind,
			ZoneKey:  z,
			Rack:     fmt.Sprintf("R%d", (b%6)+1),
			ShelfPos: fmt.Sprintf("Shelf-%d", (b%4)+1),
			Rows:     rows,
			Cols:     cols,
			Notes:    "Synthetic benchmark box",
		})
	}

	baseNames := []string{
		"Anti-Ki67 Rabbit pAb",
		"Anti-Beta-Actin Mouse mAb",
		"Anti-NeuN Antibody",
		"Anti-GFAP Antibody",
		"Anti-Cleaved Caspase-3",
		"Anti-Iba1 Rabbit pAb",
		"CCK-8 Assay Reagent",
		"10x PBS Buffer",
		"5% BSA Blocking Stock",
		"RIPA Lysis Buffer",
		"DMEM High Glucose",
		"Fetal Bovine Serum",
		"Triton X-100 10%",
		"4% Paraformaldehyde",
		"DAPI Mounting Medium",
		"Goat Anti-Rabbit Alexa488",
	}
	reagentCount := 1950
	items := make([]runs.PantryItem, 0, reagentCount)
	meta := make(map[string]tools.PantryItemMeta, reagentCount)
	todayYMD := now.Format("2006-01-02")
	dispenseID := "reag-0001"

	for i := 0; i < reagentCount; i++ {
		id := fmt.Sprintf("reag-%04d", i+1)
		label := fmt.Sprintf("PN-%04d", i+1)
		zone := zones[i%len(zones)]
		name := fmt.Sprintf("%s #%04d", baseNames[i%len(baseNames)], i+1)
		box := boxes[i%len(boxes)]
		slot := fmt.Sprintf("%c%d", 'A'+(i%8), (i%9)+1)

		shelfDays := uint32(365)
		purchased := now.AddDate(0, -3, 0).Format("2006-01-02")
		opened := now.AddDate(0, -1, 0).Format("2006-01-02")
		exhausted := false
		remQty := 250.0
		lowThresh := 25.0
		unit := "uL"
		itemType := "reagent"
		if i%5 == 0 {
			itemType = "biosample"
		}

		// Ensure strong match population for `pantry://items?zone=-80,-20&status=low,near_expiry&q=Ki67&limit=30`
		if i < 120 {
			if i%2 == 0 {
				zone = "-80"
			} else {
				zone = "-20"
			}
			name = fmt.Sprintf("Anti-Ki67 Rabbit pAb (ab15580) Lot-%03d", i+1)
			if i%2 == 0 {
				// low stock
				remQty = 12.0 + float64(i%8)
				lowThresh = 25.0
			} else {
				// near_expiry (expires in 10..20 days)
				remQty = 80.0
				lowThresh = 10.0
				purchased = now.AddDate(0, 0, -(350 - (i % 10))).Format("2006-01-02")
				opened = ""
			}
		} else if i%11 == 0 {
			// additional low stock across other reagents
			remQty = 10.0
			lowThresh = 20.0
		} else if i%13 == 0 {
			// near expiry across other reagents
			purchased = now.AddDate(0, 0, -345).Format("2006-01-02")
			opened = ""
		} else if i%29 == 0 {
			exhausted = true
			remQty = 0
		}

		// Dedicated high-stock item for repeated pantry.dispense benchmarks.
		if id == dispenseID {
			zone = "-20"
			name = "Anti-Ki67 Bench Working Stock"
			remQty = 1000000.0
			lowThresh = 10.0
			exhausted = false
			purchased = now.AddDate(0, -1, 0).Format("2006-01-02")
			opened = todayYMD
		}

		shelfCopy := shelfDays
		it := runs.PantryItem{
			ID:            id,
			LabelCode:     label,
			ProjectID:     fmt.Sprintf("proj-%02d", (i%8)+1),
			Name:          name,
			Location:      zone,
			PurchasedOn:   purchased,
			OpenedOn:      opened,
			ShelfLifeDays: &shelfCopy,
			Exhausted:     exhausted,
			Revision:      int64(1 + (i % 5)),
			CreatedAt:     purchased,
			UpdatedAt:     todayYMD,
		}
		items = append(items, it)
		meta[id] = tools.PantryItemMeta{
			ItemType:          itemType,
			SampleKind:        "antibody",
			Concentration:     "0.5 mg/mL",
			Operator:          "Dr. Lin",
			CatalogNo:         fmt.Sprintf("AB-%05d", 15580+i),
			LotNo:             fmt.Sprintf("GR%06d", 340000+i),
			VolumeNote:        "100 uL aliquot",
			Notes:             fmt.Sprintf("Zone %s rack %s", zone, box.Rack),
			BoxID:             box.ID,
			BoxSlot:           slot,
			RemainingQty:      remQty,
			QtyUnit:           unit,
			LowStockThreshold: lowThresh,
			StockLedger: []reagent.StockTx{
				{
					Kind:  reagent.TxIn,
					Delta: remQty,
					Unit:  unit,
					Note:  "Initial inventory seed",
				},
			},
		}
	}

	return canonicalPantryStore{
		Items:    items,
		Meta:     meta,
		Boxes:    boxes,
		Vivarium: cages,
	}, splitIDs, dispenseID
}

func setupSyntheticScaleDataset(tb testing.TB) (syntheticScaleDataset, *WorkspaceBus) {
	tb.Helper()
	vaultDir := tb.TempDir()
	store, splitIDs, dispenseID := buildSyntheticCanonicalPantryStore(time.Now())
	if err := saveCanonicalPantryStore(vaultDir, store); err != nil {
		tb.Fatalf("saveCanonicalPantryStore: %v", err)
	}
	raw, err := os.ReadFile(canonicalPantryPath(vaultDir))
	if err != nil {
		tb.Fatalf("ReadFile pantry.jsonl: %v", err)
	}
	_, bus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return vaultDir },
	})
	return syntheticScaleDataset{
		VaultRoot:     vaultDir,
		PristineBytes: raw,
		CageCount:     len(store.Vivarium),
		ReagentCount:  len(store.Items),
		BoxCount:      len(store.Boxes),
		SplitCageIDs:  splitIDs,
		DispenseID:    dispenseID,
		SelectCageIDs: []string{"cage-0001", "cage-0002", "cage-0003"},
	}, bus
}

func resetCanonicalPantryFile(tb testing.TB, ds syntheticScaleDataset) {
	tb.Helper()
	if err := os.WriteFile(canonicalPantryPath(ds.VaultRoot), ds.PristineBytes, 0o644); err != nil {
		tb.Fatalf("reset pantry.jsonl: %v", err)
	}
	if _, err := loadCanonicalPantryStoreReadOnly(ds.VaultRoot); err != nil {
		tb.Fatalf("warm pantry.jsonl cache after reset: %v", err)
	}
}

func TestWorkspaceBusScalePerfReport(t *testing.T) {
	ctx := context.Background()
	ds, bus := setupSyntheticScaleDataset(t)

	allActions := bus.RegisteredActions()
	if len(allActions) != 68 {
		t.Fatalf("expected 68 registered actions on WorkspaceBus, got %d", len(allActions))
	}

	// Verify dataset cardinality & query matches before timing.
	if ds.CageCount != 1000 {
		t.Fatalf("expected 1000 cages, got %d", ds.CageCount)
	}
	if ds.ReagentCount+ds.BoxCount != 2000 {
		t.Fatalf("expected 2000 pantry reagents+boxes, got %d (%d reagents + %d boxes)", ds.ReagentCount+ds.BoxCount, ds.ReagentCount, ds.BoxCount)
	}

	vivRaw, err := bus.ReadURI(ctx, perfBenchVivariumQuery, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI vivarium failed: %v", err)
	}
	var vivResp struct {
		Total int   `json:"total"`
		Cages []any `json:"cages"`
	}
	if err := json.Unmarshal([]byte(vivRaw), &vivResp); err != nil {
		t.Fatalf("unmarshal vivarium resp: %v", err)
	}
	if vivResp.Total == 0 || len(vivResp.Cages) == 0 {
		t.Fatalf("expected non-empty vivarium matches, got total=%d len=%d", vivResp.Total, len(vivResp.Cages))
	}

	panRaw, err := bus.ReadURI(ctx, perfBenchPantryQuery, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI pantry failed: %v", err)
	}
	var panResp struct {
		Total int   `json:"total"`
		Items []any `json:"items"`
	}
	if err := json.Unmarshal([]byte(panRaw), &panResp); err != nil {
		t.Fatalf("unmarshal pantry resp: %v", err)
	}
	if panResp.Total == 0 || len(panResp.Items) == 0 {
		t.Fatalf("expected non-empty pantry matches, got total=%d len=%d", panResp.Total, len(panResp.Items))
	}

	type reportRow struct {
		Name  string
		Stats perfLatencyStats
	}
	rows := make([]reportRow, 0, 7)

	measure := func(name string, n int, fn func(i int) error) {
		t.Helper()
		// 2 warmup runs
		for w := 0; w < 2; w++ {
			if err := fn(-1 - w); err != nil {
				t.Fatalf("%s warmup %d failed: %v", name, w, err)
			}
		}
		samples := make([]time.Duration, n)
		for i := 0; i < n; i++ {
			start := time.Now()
			if err := fn(i); err != nil {
				t.Fatalf("%s iter %d failed: %v", name, i, err)
			}
			samples[i] = time.Since(start)
		}
		rows = append(rows, reportRow{Name: name, Stats: computePerfLatencyStats(samples)})
	}

	// 1. ReadURI vivarium scale query
	measure("ReadURI vivarium://cages (1000 cages, multi-facet + sort + limit=30)", 50, func(_ int) error {
		_, err := bus.ReadURI(ctx, perfBenchVivariumQuery, "", 0, 0)
		return err
	})

	// 2. ReadURI pantry scale query
	measure("ReadURI pantry://items (2000 reagents+boxes, zone+status+q=Ki67)", 50, func(_ int) error {
		_, err := bus.ReadURI(ctx, perfBenchPantryQuery, "", 0, 0)
		return err
	})

	// 3. Prepare + Commit: vivarium.split (resetting pristine 1000+2000 file between runs so scale stays constant)
	for w := 0; w < 2; w++ {
		resetCanonicalPantryFile(t, ds)
		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "vivarium.split",
			Target: "vivarium://cage/" + ds.SplitCageIDs[w],
			Params: map[string]any{"male_count": 2},
		})
		if err != nil {
			t.Fatalf("vivarium.split warmup prepare failed: %v", err)
		}
		if _, err := bus.CommitWorkspaceAction(ctx, prep); err != nil {
			t.Fatalf("vivarium.split warmup commit failed: %v", err)
		}
	}
	splitSamples := make([]time.Duration, 25)
	for i := 0; i < len(splitSamples); i++ {
		resetCanonicalPantryFile(t, ds)
		cageID := ds.SplitCageIDs[i%len(ds.SplitCageIDs)]
		start := time.Now()
		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "vivarium.split",
			Target: "vivarium://cage/" + cageID,
			Params: map[string]any{"male_count": 2},
		})
		if err != nil {
			t.Fatalf("vivarium.split prepare failed: %v", err)
		}
		if _, err := bus.CommitWorkspaceAction(ctx, prep); err != nil {
			t.Fatalf("vivarium.split commit failed: %v", err)
		}
		splitSamples[i] = time.Since(start)
	}
	rows = append(rows, reportRow{Name: "Prepare+Commit vivarium.split (canonical JSONL round-trip)", Stats: computePerfLatencyStats(splitSamples)})

	// 4. Prepare + Commit: pantry.dispense
	resetCanonicalPantryFile(t, ds)
	for w := 0; w < 2; w++ {
		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "pantry.dispense",
			Target: "pantry://item/" + ds.DispenseID,
			Params: map[string]any{"qty": 5.0, "unit": "uL", "operator": "Bench"},
		})
		if err != nil {
			t.Fatalf("pantry.dispense warmup prepare failed: %v", err)
		}
		if _, err := bus.CommitWorkspaceAction(ctx, prep); err != nil {
			t.Fatalf("pantry.dispense warmup commit failed: %v", err)
		}
	}
	resetCanonicalPantryFile(t, ds)
	dispenseSamples := make([]time.Duration, 25)
	for i := 0; i < len(dispenseSamples); i++ {
		start := time.Now()
		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "pantry.dispense",
			Target: "pantry://item/" + ds.DispenseID,
			Params: map[string]any{"qty": 5.0, "unit": "uL", "operator": "Bench"},
		})
		if err != nil {
			t.Fatalf("pantry.dispense prepare failed: %v", err)
		}
		if _, err := bus.CommitWorkspaceAction(ctx, prep); err != nil {
			t.Fatalf("pantry.dispense commit failed: %v", err)
		}
		dispenseSamples[i] = time.Since(start)
	}
	rows = append(rows, reportRow{Name: "Prepare+Commit pantry.dispense (canonical JSONL round-trip)", Stats: computePerfLatencyStats(dispenseSamples)})

	// 5. Prepare + Commit: ui.select
	selectTarget := "vivarium://cages/" + strings.Join(ds.SelectCageIDs, ",")
	measure("Prepare+Commit ui.select (3 cages)", 100, func(_ int) error {
		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "ui.select",
			Target: selectTarget,
			Params: map[string]any{"mode": "replace"},
		})
		if err != nil {
			return err
		}
		_, err = bus.CommitWorkspaceAction(ctx, prep)
		return err
	})

	// 6. Prepare + Commit: timer.start
	measure("Prepare+Commit timer.start (bench_timer.json write)", 50, func(_ int) error {
		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "timer.start",
			Target: "timer://bench",
			Params: map[string]any{"duration_sec": 900, "title": "Blocking Incubation"},
		})
		if err != nil {
			return err
		}
		_, err = bus.CommitWorkspaceAction(ctx, prep)
		return err
	})

	// 7. WorkspaceBus 67-action dispatch lookup overhead (full 67-action sweep per sample)
	lookupSamples := make([]time.Duration, 1000)
	for i := 0; i < len(lookupSamples); i++ {
		start := time.Now()
		for _, act := range allActions {
			if !bus.HasAction(act) {
				t.Fatalf("missing action %q", act)
			}
		}
		lookupSamples[i] = time.Since(start)
	}
	sweepStats := computePerfLatencyStats(lookupSamples)
	perActionStats := perfLatencyStats{
		Samples: sweepStats.Samples * len(allActions),
		Min:     sweepStats.Min / time.Duration(len(allActions)),
		P50:     sweepStats.P50 / time.Duration(len(allActions)),
		P95:     sweepStats.P95 / time.Duration(len(allActions)),
		P99:     sweepStats.P99 / time.Duration(len(allActions)),
		Max:     sweepStats.Max / time.Duration(len(allActions)),
		Mean:    sweepStats.Mean / time.Duration(len(allActions)),
	}
	rows = append(rows, reportRow{Name: "WorkspaceBus 67-action dispatch sweep (all 67 HasAction)", Stats: sweepStats})
	rows = append(rows, reportRow{Name: "WorkspaceBus single-action lookup (mean across 67 actions)", Stats: perActionStats})

	var sb strings.Builder
	fmt.Fprintf(&sb, "\n=== WorkspaceBus Layer-1 Scale Perf Report ===\n")
	fmt.Fprintf(&sb, "Dataset: %d vivarium cages + %d pantry reagents + %d boxes (pantry.jsonl = %.2f MB)\n",
		ds.CageCount, ds.ReagentCount, ds.BoxCount, float64(len(ds.PristineBytes))/(1024*1024))
	fmt.Fprintf(&sb, "Query hits: vivarium total=%d (page=%d), pantry total=%d (page=%d), actions=%d\n\n",
		vivResp.Total, len(vivResp.Cages), panResp.Total, len(panResp.Items), len(allActions))
	fmt.Fprintf(&sb, "| Operation | N | P50 (ms) | P95 (ms) | P99 (ms) | Mean (ms) |\n")
	fmt.Fprintf(&sb, "|---|---:|---:|---:|---:|---:|\n")
	for _, r := range rows {
		ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
		fmt.Fprintf(&sb, "| %s | %d | %.4f | %.4f | %.4f | %.4f |\n",
			r.Name, r.Stats.Samples, ms(r.Stats.P50), ms(r.Stats.P95), ms(r.Stats.P99), ms(r.Stats.Mean))
	}
	t.Log(sb.String())
}

func BenchmarkWorkspaceBusReadVivariumQuery(b *testing.B) {
	ctx := context.Background()
	_, bus := setupSyntheticScaleDataset(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := bus.ReadURI(ctx, perfBenchVivariumQuery, "", 0, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWorkspaceBusReadPantryQuery(b *testing.B) {
	ctx := context.Background()
	_, bus := setupSyntheticScaleDataset(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := bus.ReadURI(ctx, perfBenchPantryQuery, "", 0, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWorkspaceBusActVivariumSplit(b *testing.B) {
	ctx := context.Background()
	ds, bus := setupSyntheticScaleDataset(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		resetCanonicalPantryFile(b, ds)
		cageID := ds.SplitCageIDs[i%len(ds.SplitCageIDs)]
		b.StartTimer()

		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "vivarium.split",
			Target: "vivarium://cage/" + cageID,
			Params: map[string]any{"male_count": 2},
		})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := bus.CommitWorkspaceAction(ctx, prep); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWorkspaceBusActPantryDispense(b *testing.B) {
	ctx := context.Background()
	ds, bus := setupSyntheticScaleDataset(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i > 0 && i%200 == 0 {
			b.StopTimer()
			resetCanonicalPantryFile(b, ds)
			b.StartTimer()
		}
		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "pantry.dispense",
			Target: "pantry://item/" + ds.DispenseID,
			Params: map[string]any{"qty": 5.0, "unit": "uL", "operator": "Bench"},
		})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := bus.CommitWorkspaceAction(ctx, prep); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWorkspaceBusActUISelect(b *testing.B) {
	ctx := context.Background()
	ds, bus := setupSyntheticScaleDataset(b)
	target := "vivarium://cages/" + strings.Join(ds.SelectCageIDs, ",")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "ui.select",
			Target: target,
			Params: map[string]any{"mode": "replace"},
		})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := bus.CommitWorkspaceAction(ctx, prep); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWorkspaceBusActTimerStart(b *testing.B) {
	ctx := context.Background()
	_, bus := setupSyntheticScaleDataset(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
			Action: "timer.start",
			Target: "timer://bench",
			Params: map[string]any{"duration_sec": 900, "title": "Blocking Incubation"},
		})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := bus.CommitWorkspaceAction(ctx, prep); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWorkspaceBusDispatchLookup67(b *testing.B) {
	_, bus := setupSyntheticScaleDataset(b)
	actions := bus.RegisteredActions()
	if len(actions) != 68 {
		b.Fatalf("expected 68 actions, got %d", len(actions))
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !bus.HasAction(actions[i%len(actions)]) {
			b.Fatalf("missing action")
		}
	}
}
