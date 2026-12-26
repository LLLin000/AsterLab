package nousadapter

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	if len(specs) != 67 {
		t.Fatalf("expected 67 canonical actions in DefaultActionRegistry, got %d", len(specs))
	}

	var missing []string
	for _, sp := range specs {
		if !bus.HasAction(sp.Action) {
			missing = append(missing, sp.Action)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("WorkspaceBus is missing %d registered actions: %v", len(missing), missing)
	}
	if got := len(bus.RegisteredActions()); got != len(specs) {
		t.Fatalf("expected exact parity %d actions, bus registered %d", len(specs), got)
	}
}

func TestUnifiedActAndReadRoundTripCanonicalStoresZeroShadowFiles(t *testing.T) {
	ctx := context.Background()
	vaultDir := t.TempDir()
	docPath := filepath.Join(vaultDir, "wb_study.asterml")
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
		"experiment_ref": "wb_study.asterml",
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

	// 3. Calendar: cascade_shift shifts real .asterml date + linked vivarium milestones
	execAct("calendar.cascade_shift", "vault://wb_study.asterml", map[string]any{
		"delta_days": 3,
	})
	docAfterShift, _ := os.ReadFile(docPath)
	if !strings.Contains(string(docAfterShift), "2026-12-28") {
		t.Fatalf("expected wb_study.asterml frontmatter date shifted to 2026-12-28, got:\n%s", string(docAfterShift))
	}

	// 4. Gallery: real assets/<id>.asterphoto.json sidecar
	execAct("gallery.update", "gallery://photo/20261225_WB_SMP_001", map[string]any{
		"caption": "Actin 42kDa band",
		"group":   "Lane1",
		"ref_doc": "wb_study.asterml",
	})
	if _, err := os.Stat(filepath.Join(vaultDir, "assets", "20261225_WB_SMP_001.asterphoto.json")); err != nil {
		t.Fatalf("expected canonical .asterphoto.json sidecar: %v", err)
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
	pwSeal, err := tl["act"].PrepareWrite(ctx, "c-seal", `{"action":"vault.seal","target":"vault://wb_study.asterml","params":{"signer":"PI"}}`)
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
