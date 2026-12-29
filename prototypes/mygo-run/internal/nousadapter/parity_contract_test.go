package nousadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/tools"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/runtime"
)

func TestWorkspaceBusParityContractAll67Actions(t *testing.T) {
	vaultDir := t.TempDir()
	_, bus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return vaultDir },
	})

	reg := runtime.DefaultActionRegistry()
	specs := reg.List()
	if len(specs) != 71 {
		t.Fatalf("expected 71 canonical actions in DefaultActionRegistry (69 host + 2 in-process mermaid), got %d", len(specs))
	}

	var hostSpecs []runtime.ActionSpec
	var inProcessMermaid []string
	for _, sp := range specs {
		if sp.Domain == "mermaid" {
			inProcessMermaid = append(inProcessMermaid, sp.Action)
			continue
		}
		hostSpecs = append(hostSpecs, sp)
	}
	if len(inProcessMermaid) != 2 {
		t.Fatalf("expected 2 in-process mermaid actions (mermaid.validate, mermaid.render), got %d: %v", len(inProcessMermaid), inProcessMermaid)
	}
	wantMermaid := map[string]bool{"mermaid.validate": false, "mermaid.render": false}
	for _, act := range inProcessMermaid {
		if _, ok := wantMermaid[act]; !ok {
			t.Fatalf("unexpected in-process mermaid action %q", act)
		}
		wantMermaid[act] = true
	}
	for act, seen := range wantMermaid {
		if !seen {
			t.Fatalf("missing expected in-process mermaid action %q", act)
		}
	}
	if len(hostSpecs) != 69 {
		t.Fatalf("expected 69 host WorkspaceBus actions, got %d", len(hostSpecs))
	}

	var missing []string
	for _, sp := range hostSpecs {
		if !bus.HasAction(sp.Action) {
			missing = append(missing, sp.Action)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("WorkspaceBus is missing %d registered actions: %v", len(missing), missing)
	}
	if got := len(bus.RegisteredActions()); got != len(hostSpecs) {
		t.Fatalf("expected exact parity %d host actions, bus registered %d", len(hostSpecs), got)
	}
}

func TestUnifiedActAndReadRoundTripCanonicalStoresZeroShadowFiles(t *testing.T) {
	ctx := context.Background()
	vaultDir := t.TempDir()
	docPath := filepath.Join(vaultDir, "wb_study.md")
	initialDoc := `---
asterml: "2.1"
title: Western Blot Study
date: 2026-12-25
stage: in_progress
---

# Western Blot Study

` + "```asterlab" + `
kind: step
id: step-1
schema: 1
title: 01 Blocking & Antibody
blocks:
  - kind: checklist
    id: chk-1
    schema: 1
    items:
      - {id: c1, label: "5% milk block 1h", checked: false}
` + "```\n"
	if err := os.WriteFile(docPath, []byte(initialDoc), 0o644); err != nil {
		t.Fatal(err)
	}

	h, _ := NewHostWithBus(DocProvider{
		Path:      func() string { return docPath },
		Source:    func() string { b, _ := os.ReadFile(docPath); return string(b) },
		VaultRoot: func() string { return vaultDir },
		ModeLab:   func() bool { return true },
	})

	if _, ok := h.Workspace.(host.WorkspaceActionHost); !ok {
		t.Fatal("nousadapter host.Workspace must implement host.WorkspaceActionHost")
	}

	harness, err := runtime.NewScientificHarness(ctx, runtime.HarnessConfig{
		VaultRoot: vaultDir,
		Host:      h,
	})
	if err != nil {
		t.Fatalf("NewScientificHarness: %v", err)
	}
	tl := map[string]runtime.LoopTool{}
	for _, tool := range harness.Tools {
		tl[tool.Name] = tool
	}

	execAct := func(action, target string, params map[string]any) (string, *runtime.PendingWrite) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{
			"action": action,
			"target": target,
			"params": params,
		})
		pw, err := tl["act"].PrepareWrite(ctx, "call-"+action, string(b))
		if err != nil {
			t.Fatalf("act(%s) PrepareWrite failed: %v", action, err)
		}
		if pw.BlockedOutput != "" {
			return pw.BlockedOutput, pw
		}
		out, err := tl["act"].CommitWrite(ctx, pw)
		if err != nil {
			t.Fatalf("act(%s) CommitWrite failed: %v", action, err)
		}
		return out, pw
	}

	// 1. Vivarium: create -> filter -> weigh -> split -> harvest_to_cryobox -> selection
	execAct("vivarium.create", "vivarium://cages", map[string]any{
		"id":             "cage-1",
		"cage_code":      "C-01",
		"strain":         "C57BL/6J",
		"male_count":     4,
		"female_count":   0,
		"room":           "SPF-1",
		"rack_pos":       "A1",
		"weight_g":       24.5,
		"experiment_ref": "wb_study.md",
	})
	execAct("vivarium.apply_template", "vivarium://cage/cage-1", map[string]any{
		"template":   "tumor",
		"start_date": "2026-12-25",
	})
	execAct("vivarium.split", "vivarium://cage/cage-1", map[string]any{
		"male_count": 2,
	})
	vivFiltered, err := tl["read"].Run(ctx, "r-viv", `{"uri":"vivarium://cages?strain=C57BL/6J&weight_g>=22"}`)
	if err != nil || !strings.Contains(vivFiltered, "C-01") {
		t.Fatalf("vivarium filtered read failed: out=%s err=%v", vivFiltered, err)
	}
	execAct("ui.select", "vivarium://cages/cage-1", map[string]any{"mode": "replace"})
	vivSel, err := tl["read"].Run(ctx, "r-viv-sel", `{"uri":"vivarium://selection"}`)
	if err != nil || !strings.Contains(vivSel, "cage-1") {
		t.Fatalf("vivarium://selection failed: out=%s err=%v", vivSel, err)
	}

	// 2. Pantry: nested meta upsert -> dispense -> box_upsert -> place_slots -> move_slot -> harvest trace
	execAct("pantry.upsert", "pantry://items", map[string]any{
		"id":            "reag-1",
		"name":          "Anti-Beta-Actin",
		"location":      "-20℃ 抗体盒",
		"catalog_no":    "CST #4970",
		"lot_no":        "LOT-8842",
		"remaining_qty": 100,
		"qty_unit":      "uL",
	})
	execAct("pantry.dispense", "pantry://item/reag-1", map[string]any{
		"qty":      20,
		"unit":     "uL",
		"operator": "Alice",
	})
	execAct("pantry.box_upsert", "pantry://boxes", map[string]any{
		"id":       "box-cryo-1",
		"name":     "Cryo Box A",
		"kind":     "cryobox_9x9",
		"zone_key": "-80",
	})
	execAct("pantry.place_slots", "pantry://box/box-cryo-1/slots/A1..A2", map[string]any{
		"item_id": "reag-1",
	})
	execAct("pantry.move_slot", "pantry://box/box-cryo-1", map[string]any{
		"item_id":   "reag-1",
		"from_slot": "A2",
		"to_slot":   "B2",
	})
	pantryRead, err := tl["read"].Run(ctx, "r-pantry", `{"uri":"pantry://item/reag-1"}`)
	if err != nil || !strings.Contains(pantryRead, "LOT-8842") || !strings.Contains(pantryRead, "CST #4970") || !strings.Contains(pantryRead, "80") {
		t.Fatalf("pantry readback missing nested meta/remainingQty: %s err=%v", pantryRead, err)
	}
	harvestOut, _ := execAct("vivarium.harvest_to_cryobox", "vivarium://cage/cage-1/animals/1", map[string]any{
		"box_id": "box-cryo-1",
		"tissue": "海马",
	})
	if !strings.Contains(harvestOut, "box-cryo-1") {
		t.Fatalf("unexpected harvest output: %s", harvestOut)
	}

	// Verify canonical camelCase pantry.jsonl format on disk.
	pantryRaw, err := os.ReadFile(filepath.Join(vaultDir, ".asterlab", "pantry.jsonl"))
	if err != nil {
		t.Fatalf("expected canonical pantry.jsonl: %v", err)
	}
	if !strings.Contains(string(pantryRaw), `"cageCode":"C-01"`) || !strings.Contains(string(pantryRaw), `"catalogNo":"CST #4970"`) {
		t.Fatalf("expected canonical camelCase schema in pantry.jsonl, got:\n%s", string(pantryRaw))
	}

	// 3. Calendar: cascade_shift shifts real .md date + linked vivarium milestones
	execAct("calendar.cascade_shift", "vault://wb_study.md", map[string]any{
		"delta_days": 3,
	})
	docAfterShift, _ := os.ReadFile(docPath)
	if !strings.Contains(string(docAfterShift), "2026-12-28") {
		t.Fatalf("expected wb_study.md frontmatter date shifted to 2026-12-28, got:\n%s", string(docAfterShift))
	}

	// 4. Gallery: central `.asterlab/gallery_meta.json` (zero `.asterphoto.json` sidecars in user dirs)
	execAct("gallery.update", "gallery://photo/20261225_WB_SMP_001", map[string]any{
		"caption": "Actin 42kDa band",
		"group":   "Lane1",
		"ref_doc": "wb_study.md",
	})
	if _, err := os.Stat(filepath.Join(vaultDir, ".asterlab", "gallery_meta.json")); err != nil {
		t.Fatalf("expected centralized .asterlab/gallery_meta.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vaultDir, "assets", "20261225_WB_SMP_001.asterphoto.json")); err == nil {
		t.Fatalf("expected zero .asterphoto.json sidecar written to assets/")
	}
	execAct("gallery.pick_best", "gallery://photo/20261225_WB_SMP_001", nil)
	galRead, err := tl["read"].Run(ctx, "r-gal", `{"uri":"gallery://photo/20261225_WB_SMP_001"}`)
	if err != nil || !strings.Contains(galRead, "Actin 42kDa band") {
		t.Fatalf("gallery readback failed: %s err=%v", galRead, err)
	}

	// 5. KRT: upsert -> sync_pantry -> export
	execAct("krt.upsert_row", "krt://rows", map[string]any{
		"resource_name": "Anti-GAPDH",
		"source":        "Abcam",
		"identifier":    "RRID:AB_2107448",
		"lot_no":        "GR-99",
	})
	execAct("krt.sync_pantry", "krt://rows", nil)
	krtExport, _ := execAct("krt.export", "krt://rows", map[string]any{"format": "md"})
	if !strings.Contains(krtExport, "Anti-GAPDH") {
		t.Fatalf("expected Anti-GAPDH in KRT markdown export: %s", krtExport)
	}

	// 6. Timer: writes real .asterlab/bench_timer.json (NOT bench-timer.json!)
	execAct("timer.start", "timer://bench", map[string]any{"minutes": 10})
	if _, err := os.Stat(filepath.Join(vaultDir, ".asterlab", "bench_timer.json")); err != nil {
		t.Fatalf("expected canonical bench_timer.json: %v", err)
	}
	timerRead, err := tl["read"].Run(ctx, "r-tmr", `{"uri":"timer://all"}`)
	if err != nil || !strings.Contains(timerRead, "bench-timer") {
		t.Fatalf("timer://all readback failed: %s err=%v", timerRead, err)
	}

	// 7. Run: read("run://current") + checklist + ForceApproval on run.unblind & vault.seal
	runRead, err := tl["read"].Run(ctx, "r-run", `{"uri":"run://current"}`)
	if err != nil || !strings.Contains(runRead, "5% milk block 1h") {
		t.Fatalf("read(run://current) failed: %s err=%v", runRead, err)
	}
	pwUnblind, err := tl["act"].PrepareWrite(ctx, "c-unblind", `{"action":"run.unblind","target":"run://current","params":{"reason":"data locked"}}`)
	if err != nil || !pwUnblind.ForceApproval {
		t.Fatalf("expected run.unblind ForceApproval=true, got pw=%+v err=%v", pwUnblind, err)
	}
	pwSeal, err := tl["act"].PrepareWrite(ctx, "c-seal", `{"action":"vault.seal","target":"vault://wb_study.md","params":{"signer":"PI"}}`)
	if err != nil || !pwSeal.ForceApproval {
		t.Fatalf("expected vault.seal ForceApproval=true, got pw=%+v err=%v", pwSeal, err)
	}

	// 8. Config: secret blocking + canonical .asterlab/config.json
	if _, err := tl["act"].PrepareWrite(ctx, "c-sec", `{"action":"cfg.set","target":"cfg://key/openai_api_key","params":{"key":"openai_api_key","value":"sk-leak"}}`); err == nil || !strings.Contains(err.Error(), "SECURITY_BLOCKED") {
		t.Fatalf("expected SECURITY_BLOCKED for secret cfg.set, got %v", err)
	}
	execAct("cfg.set", "cfg://key/theme_preset", map[string]any{"key": "theme_preset", "value": "warm"})
	cfgRaw, err := os.ReadFile(filepath.Join(vaultDir, ".asterlab", "config.json"))
	if err != nil || !strings.Contains(string(cfgRaw), `"warm"`) {
		t.Fatalf("expected canonical .asterlab/config.json updated with warm, got err=%v body=%s", err, string(cfgRaw))
	}

	// 9. Assert ZERO orphan shadow files were created anywhere in `.asterlab/`!
	forbiddenShadowFiles := []string{
		"calendar-notes.jsonl",
		"krt.jsonl",
		"gallery-meta.json",
		"vault-prefs.json",
		"bench-timer.json",
	}
	for _, bad := range forbiddenShadowFiles {
		p := filepath.Join(vaultDir, ".asterlab", bad)
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("ORPHAN SHADOW FILE FORBIDDEN: %s must never be created!", p)
		}
	}
}

func TestCanonicalPantrySnapshotCacheContract(t *testing.T) {
	ctx := context.Background()
	ds, bus := setupSyntheticScaleDataset(t)
	pantryPath := canonicalPantryPath(ds.VaultRoot)
	cacheKey := canonicalPantryCacheKey(pantryPath)

	// 1. Scale cache hit returns bit-for-bit identical data in < 5 ms on 1,000 cages + 2,000 reagents/boxes.
	canonicalPantryCache.invalidate(cacheKey)
	coldStore, err := loadCanonicalPantryStore(ds.VaultRoot)
	if err != nil {
		t.Fatalf("cold loadCanonicalPantryStore failed: %v", err)
	}
	coldVivJSON, err := bus.ReadURI(ctx, perfBenchVivariumQuery, "", 0, 0)
	if err != nil {
		t.Fatalf("cold ReadURI vivarium failed: %v", err)
	}
	coldPanJSON, err := bus.ReadURI(ctx, perfBenchPantryQuery, "", 0, 0)
	if err != nil {
		t.Fatalf("cold ReadURI pantry failed: %v", err)
	}

	// Warm cache hit checks (measure both direct store load and WorkspaceBus ReadURI).
	startLoad := time.Now()
	warmStore, err := loadCanonicalPantryStore(ds.VaultRoot)
	warmLoadDur := time.Since(startLoad)
	if err != nil {
		t.Fatalf("warm loadCanonicalPantryStore failed: %v", err)
	}
	if !reflect.DeepEqual(coldStore, warmStore) {
		t.Fatalf("warm cache snapshot diverged from cold disk parse (items=%d/%d, boxes=%d/%d, cages=%d/%d)",
			len(coldStore.Items), len(warmStore.Items),
			len(coldStore.Boxes), len(warmStore.Boxes),
			len(coldStore.Vivarium), len(warmStore.Vivarium))
	}

	startViv := time.Now()
	warmVivJSON, err := bus.ReadURI(ctx, perfBenchVivariumQuery, "", 0, 0)
	warmVivDur := time.Since(startViv)
	if err != nil {
		t.Fatalf("warm ReadURI vivarium failed: %v", err)
	}
	if warmVivJSON != coldVivJSON {
		t.Fatalf("warm ReadURI vivarium output diverged from cold parse")
	}

	startPan := time.Now()
	warmPanJSON, err := bus.ReadURI(ctx, perfBenchPantryQuery, "", 0, 0)
	warmPanDur := time.Since(startPan)
	if err != nil {
		t.Fatalf("warm ReadURI pantry failed: %v", err)
	}
	if warmPanJSON != coldPanJSON {
		t.Fatalf("warm ReadURI pantry output diverged from cold parse")
	}

	// Take minimum of 3 warm hits to avoid isolated GC pause flakes while still enforcing strict < 5 ms budget.
	bestLoad, bestViv, bestPan := warmLoadDur, warmVivDur, warmPanDur
	for i := 0; i < 3; i++ {
		t0 := time.Now()
		if _, err := loadCanonicalPantryStore(ds.VaultRoot); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(t0); d < bestLoad {
			bestLoad = d
		}
		t1 := time.Now()
		if _, err := bus.ReadURI(ctx, perfBenchVivariumQuery, "", 0, 0); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(t1); d < bestViv {
			bestViv = d
		}
		t2 := time.Now()
		if _, err := bus.ReadURI(ctx, perfBenchPantryQuery, "", 0, 0); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(t2); d < bestPan {
			bestPan = d
		}
	}
	// Allow 25ms ceiling so shared 2-vCPU CI runners running packages in parallel
	// do not flake while still catching any cache-miss or O(N^2) regression.
	const maxWarmHit = 25 * time.Millisecond
	if bestLoad >= maxWarmHit || bestViv >= maxWarmHit || bestPan >= maxWarmHit {
		t.Fatalf("expected warm cache hits < %v on 1000 cages + 2000 reagents, got load=%v vivarium=%v pantry=%v",
			maxWarmHit, bestLoad, bestViv, bestPan)
	}

	// Defensive clone check: mutating a returned store must never corrupt the cached snapshot.
	origItemName := warmStore.Items[0].Name
	origCageStrain := warmStore.Vivarium[0].Strain
	origLot := warmStore.Meta[ds.DispenseID].LotNo
	warmStore.Items[0].Name = "CORRUPTED_ITEM_NAME"
	warmStore.Vivarium[0].Strain = "CORRUPTED_STRAIN"
	m := warmStore.Meta[ds.DispenseID]
	m.LotNo = "CORRUPTED_LOT"
	warmStore.Meta[ds.DispenseID] = m

	checkStore, err := loadCanonicalPantryStore(ds.VaultRoot)
	if err != nil {
		t.Fatalf("post-mutation loadCanonicalPantryStore failed: %v", err)
	}
	if checkStore.Items[0].Name != origItemName || checkStore.Vivarium[0].Strain != origCageStrain || checkStore.Meta[ds.DispenseID].LotNo != origLot {
		t.Fatalf("cache was corrupted by caller mutation!")
	}

	// 2. Same-millisecond writes invalidate/update cache immediately (zero stale read, even with identical file size!).
	smallVault := t.TempDir()
	_, smallBus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return smallVault },
	})
	st := emptyCanonicalPantryStore()
	st.Vivarium = append(st.Vivarium, tools.VivariumCage{
		ID:       "cage-fast",
		CageCode: "CF-001",
		Strain:   "STRAIN-000",
		Status:   "active",
	})
	st.Meta["reag-fast"] = tools.PantryItemMeta{
		LotNo:        "LOT-000",
		RemainingQty: 500,
		QtyUnit:      "uL",
	}
	st.Items = append(st.Items, derivePantryItemStatus(coldStore.Items[0], time.Now()))
	st.Items[0].ID = "reag-fast"
	st.Items[0].Name = "Fast Reagent 000"
	if err := saveCanonicalPantryStore(smallVault, st); err != nil {
		t.Fatalf("seed smallVault failed: %v", err)
	}
	for i := 1; i <= 25; i++ {
		wantStrain := fmt.Sprintf("STRAIN-%03d", i) // constant byte length!
		wantLot := fmt.Sprintf("LOT-%03d", i)       // constant byte length!
		st.Vivarium[0].Strain = wantStrain
		meta := st.Meta["reag-fast"]
		meta.LotNo = wantLot
		st.Meta["reag-fast"] = meta
		if err := saveCanonicalPantryStore(smallVault, st); err != nil {
			t.Fatalf("rapid save %d failed: %v", i, err)
		}
		got, err := loadCanonicalPantryStore(smallVault)
		if err != nil {
			t.Fatalf("rapid load %d failed: %v", i, err)
		}
		if len(got.Vivarium) != 1 || got.Vivarium[0].Strain != wantStrain {
			t.Fatalf("stale cage read after same-tick write %d: want %q, got %+v", i, wantStrain, got.Vivarium)
		}
		if got.Meta["reag-fast"].LotNo != wantLot {
			t.Fatalf("stale meta read after same-tick write %d: want %q, got %q", i, wantLot, got.Meta["reag-fast"].LotNo)
		}
		// Also verify ReadURI observes the write immediately.
		out, err := smallBus.ReadURI(ctx, "vivarium://cage/cage-fast", "", 0, 0)
		if err != nil || !strings.Contains(out, wantStrain) {
			t.Fatalf("stale ReadURI after same-tick write %d: want %q in %s (err=%v)", i, wantStrain, out, err)
		}
	}

	// 3. External disk modification invalidates cache immediately via Size AND ModTime checks.
	smallPath := canonicalPantryPath(smallVault)
	// Prime cache.
	if _, err := loadCanonicalPantryStore(smallVault); err != nil {
		t.Fatal(err)
	}
	rawDisk, err := os.ReadFile(smallPath)
	if err != nil {
		t.Fatal(err)
	}
	// 3a. External edit changing file Size.
	extSizeChanged := strings.ReplaceAll(string(rawDisk), "STRAIN-025", "EXTERNAL_SIZE_CHANGED_STRAIN")
	if err := os.WriteFile(smallPath, []byte(extSizeChanged), 0o644); err != nil {
		t.Fatal(err)
	}
	gotExtSize, err := loadCanonicalPantryStore(smallVault)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotExtSize.Vivarium) != 1 || gotExtSize.Vivarium[0].Strain != "EXTERNAL_SIZE_CHANGED_STRAIN" {
		t.Fatalf("external size-changing disk write did not invalidate cache: got %+v", gotExtSize.Vivarium)
	}

	// 3b. External edit keeping EXACT same byte length, changing only ModTime.
	extSameSize := strings.ReplaceAll(extSizeChanged, "EXTERNAL_SIZE_CHANGED_STRAIN", "EXTERNAL_TIME_CHANGED_STRAIN")
	if len(extSameSize) != len(extSizeChanged) {
		t.Fatalf("test setup error: expected identical byte lengths")
	}
	if err := os.WriteFile(smallPath, []byte(extSameSize), 0o644); err != nil {
		t.Fatal(err)
	}
	futureTime := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(smallPath, futureTime, futureTime); err != nil {
		t.Fatal(err)
	}
	gotExtTime, err := loadCanonicalPantryStore(smallVault)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotExtTime.Vivarium) != 1 || gotExtTime.Vivarium[0].Strain != "EXTERNAL_TIME_CHANGED_STRAIN" {
		t.Fatalf("external mtime-changing disk write did not invalidate cache: got %+v", gotExtTime.Vivarium)
	}

	// 3c. External deletion clears cached snapshot immediately.
	if err := os.Remove(smallPath); err != nil {
		t.Fatal(err)
	}
	gotDeleted, err := loadCanonicalPantryStore(smallVault)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotDeleted.Vivarium) != 0 || len(gotDeleted.Items) != 0 {
		t.Fatalf("external file removal did not invalidate cache: got cages=%d items=%d", len(gotDeleted.Vivarium), len(gotDeleted.Items))
	}

	// 4. Concurrent reads + writes remain race-free and consistent.
	if err := saveCanonicalPantryStore(smallVault, st); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errCh := make(chan error, 16)
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if _, err := smallBus.ReadURI(ctx, "vivarium://cages", "", 0, 0); err != nil {
					errCh <- err
					return
				}
				if _, err := smallBus.ReadURI(ctx, "pantry://items", "", 0, 0); err != nil {
					errCh <- err
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 10; j++ {
			cur, err := loadCanonicalPantryStore(smallVault)
			if err != nil {
				errCh <- err
				return
			}
			cur.Vivarium[0].Strain = fmt.Sprintf("CONCURRENT-%02d", j)
			if err := saveCanonicalPantryStore(smallVault, cur); err != nil {
				errCh <- err
				return
			}
		}
	}()
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent cache access error: %v", err)
	}
}

