package nousadapter

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
	asternous "github.com/LLLin000/AsterNous"
	"github.com/LLLin000/AsterNous/pkg/host"
	nousui "github.com/LLLin000/AsterNous/ui"
)

func execBusAction(t *testing.T, bus *WorkspaceBus, action, target string, params map[string]any) *host.WorkspaceEditResult {
	t.Helper()
	ctx := context.Background()
	prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: action,
		Target: target,
		Params: params,
	})
	if err != nil {
		t.Fatalf("Prepare(%s %s): %v", action, target, err)
	}
	res, err := bus.CommitWorkspaceAction(ctx, prep)
	if err != nil {
		t.Fatalf("Commit(%s %s): %v", action, target, err)
	}
	return res
}

func TestAudit59_HeadlessDispenseUnitConversionAndExportFormats(t *testing.T) {
	vaultDir := t.TempDir()
	_, bus := NewHostWithBus(DocProvider{VaultRoot: func() string { return vaultDir }})

	// 1. Seed a 10 mL reagent and a 1 g reagent.
	resVol := execBusAction(t, bus, "pantry.upsert", "pantry://items", map[string]any{
		"name":                "Anti-Ki67",
		"location":            "-20°C",
		"remaining_qty":       10.0,
		"qty_unit":            "mL",
		"low_stock_threshold": 2.0,
	})
	volID := resVol.AffectedIDs[0]

	resMass := execBusAction(t, bus, "pantry.upsert", "pantry://items", map[string]any{
		"name":          "BSA Powder",
		"location":      "4°C",
		"remaining_qty": 1.0,
		"qty_unit":      "g",
	})
	massID := resMass.AffectedIDs[0]

	// 2. Dispense 500 uL from 10 mL -> MUST convert to 0.5 mL, leaving 9.5 mL (NOT -490 or 0 uL!).
	execBusAction(t, bus, "pantry.dispense", "pantry://item/"+volID, map[string]any{
		"qty":      500.0,
		"unit":     "uL",
		"operator": "Dr. Chen",
	})
	// Dispense 250 mg from 1 g -> MUST convert to 0.25 g, leaving 0.75 g.
	execBusAction(t, bus, "pantry.dispense", "pantry://item/"+massID, map[string]any{
		"qty":      250.0,
		"unit":     "mg",
		"operator": "Dr. Chen",
	})

	// Cold reload from disk to prove delta JSONL persisted converted quantities accurately.
	canonicalPantryCache.invalidate(canonicalPantryCacheKey(canonicalPantryPath(vaultDir)))
	st, err := loadCanonicalPantryStoreReadOnly(vaultDir)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	if math.Abs(st.Meta[volID].RemainingQty-9.5) > 1e-6 || st.Meta[volID].QtyUnit != "mL" {
		t.Fatalf("expected 9.5 mL after 500 uL dispense, got %g %s", st.Meta[volID].RemainingQty, st.Meta[volID].QtyUnit)
	}
	if st.Meta[volID].Operator != "Dr. Chen" {
		t.Fatalf("expected operator Dr. Chen persisted, got %q", st.Meta[volID].Operator)
	}
	if math.Abs(st.Meta[massID].RemainingQty-0.75) > 1e-6 || st.Meta[massID].QtyUnit != "g" {
		t.Fatalf("expected 0.75 g after 250 mg dispense, got %g %s", st.Meta[massID].RemainingQty, st.Meta[massID].QtyUnit)
	}

	// 3. Export parity: csv, tsv, md, plus invalid format rejection.
	for _, tc := range []struct {
		fmt   string
		check func(string) bool
	}{
		{"csv", func(s string) bool { return strings.Contains(s, "id,label_code,name") && strings.Contains(s, "Anti-Ki67") }},
		{"tsv", func(s string) bool { return strings.Contains(s, "id\tlabel_code\tname") && strings.Contains(s, "BSA Powder") }},
		{"md", func(s string) bool { return strings.Contains(s, "| id | label_code | name |") && strings.Contains(s, "| --- |") }},
	} {
		out := execBusAction(t, bus, "pantry.export", "pantry://items", map[string]any{"format": tc.fmt})
		content, _ := out.Data["content"].(string)
		if !tc.check(content) {
			t.Fatalf("pantry.export(%s) unexpected content:\n%s", tc.fmt, content)
		}
	}
	prepBad, err := bus.PrepareWorkspaceAction(context.Background(), host.ActionRequest{
		Action: "pantry.export",
		Target: "pantry://items",
		Params: map[string]any{"format": "yaml"},
	})
	if err == nil {
		if _, cErr := bus.CommitWorkspaceAction(context.Background(), prepBad); cErr == nil {
			t.Fatal("expected error for unsupported pantry.export format yaml")
		}
	}
}

func TestAudit59_BoxCanisterRackAndDeltaCompaction(t *testing.T) {
	vaultDir := t.TempDir()
	_, bus := NewHostWithBus(DocProvider{VaultRoot: func() string { return vaultDir }})

	res := execBusAction(t, bus, "pantry.box_upsert", "pantry://boxes", map[string]any{
		"name":      "LN2 盒 #1",
		"kind":      string(tools.BoxCryo9x9),
		"zone_key":  "-196",
		"canister":  "罐#3",
		"rack":      "T1-R4",
		"shelf_pos": "中层",
	})
	boxID := res.AffectedIDs[0]

	// Partial update of notes must preserve Canister and Rack.
	execBusAction(t, bus, "pantry.box_upsert", "pantry://box/"+boxID, map[string]any{
		"name":  "LN2 盒 #1",
		"notes": "已盘点",
	})
	canonicalPantryCache.invalidate(canonicalPantryCacheKey(canonicalPantryPath(vaultDir)))
	st, err := loadCanonicalPantryStoreReadOnly(vaultDir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(st.Boxes) != 1 || st.Boxes[0].Canister != "罐#3" || st.Boxes[0].Rack != "T1-R4" || st.Boxes[0].Notes != "已盘点" {
		t.Fatalf("expected Canister/Rack preserved on partial box_upsert, got %+v", st.Boxes)
	}

	// Trigger > 64 delta lines to verify automatic compaction brings line count back down cleanly.
	itRes := execBusAction(t, bus, "pantry.upsert", "pantry://items", map[string]any{
		"name":          "Compaction Reagent",
		"remaining_qty": 1000.0,
		"qty_unit":      "uL",
	})
	itID := itRes.AffectedIDs[0]
	for i := 0; i < 70; i++ {
		execBusAction(t, bus, "pantry.dispense", "pantry://item/"+itID, map[string]any{"qty": 1.0, "unit": "uL"})
	}
	raw, err := os.ReadFile(canonicalPantryPath(vaultDir))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) > 20 {
		t.Fatalf("expected compaction after >64 deltas, got %d lines in pantry.jsonl", len(lines))
	}
	canonicalPantryCache.invalidate(canonicalPantryCacheKey(canonicalPantryPath(vaultDir)))
	st2, err := loadCanonicalPantryStoreReadOnly(vaultDir)
	if err != nil {
		t.Fatalf("reload post-compact: %v", err)
	}
	if math.Abs(st2.Meta[itID].RemainingQty-930.0) > 1e-6 {
		t.Fatalf("expected 930 uL after 70x1uL dispense + compaction, got %g", st2.Meta[itID].RemainingQty)
	}
}

type mockPantryBridge struct {
	items             []runs.PantryItem
	meta              map[string]tools.PantryItemMeta
	boxes             []tools.PantryBox
	lastUpsertInput   runs.PantryUpsert
	removeSlotsCalled bool
	removeSlotsBoxID  string
	removeSlotsList   []string
}

func (m *mockPantryBridge) NotifyDomainMutated(...string)                               {}
func (m *mockPantryBridge) HandleWorkspaceURI(string) error                             { return nil }
func (m *mockPantryBridge) ListVivariumCages() ([]tools.VivariumCage, error)            { return nil, nil }
func (m *mockPantryBridge) SaveVivariumCages([]tools.VivariumCage) error                { return nil }
func (m *mockPantryBridge) UpsertVivariumCage(tools.VivariumCage) (tools.VivariumCage, error) {
	return tools.VivariumCage{}, nil
}
func (m *mockPantryBridge) DeleteVivariumCage(string) error { return nil }
func (m *mockPantryBridge) SplitVivariumCage(string, int, int) (tools.VivariumCage, error) {
	return tools.VivariumCage{}, nil
}
func (m *mockPantryBridge) PlanGB14925BatchCages(tools.VivariumCage, int, bool) (vivarium.BatchCagePlan, []tools.VivariumCage, error) {
	return vivarium.BatchCagePlan{}, nil, nil
}
func (m *mockPantryBridge) RecordVivariumWeigh(string, map[int]float64, float64, string) (tools.VivariumCage, error) {
	return tools.VivariumCage{}, nil
}
func (m *mockPantryBridge) RecordVivariumAttrition(string, vivarium.AttritionRecord) (tools.VivariumCage, error) {
	return tools.VivariumCage{}, nil
}
func (m *mockPantryBridge) ToggleVivariumMilestone(string, string) (string, bool, error) {
	return "", false, nil
}
func (m *mockPantryBridge) ShiftVivariumMilestones([]string, int) (int, error) { return 0, nil }
func (m *mockPantryBridge) ApplyVivariumTemplate([]string, vivarium.ScheduleTemplate, string) (int, error) {
	return 0, nil
}
func (m *mockPantryBridge) HarvestVivariumToCryoBox([]string, map[string][]int, []string, string) ([]vivarium.HarvestCryoRef, error) {
	return nil, nil
}
func (m *mockPantryBridge) SelectedVivariumCageIDs() []string { return nil }
func (m *mockPantryBridge) SelectVivariumCageIDs([]string)    {}
func (m *mockPantryBridge) ListPantry() (runs.PantryLedger, map[string]tools.PantryItemMeta, []tools.PantryBox, error) {
	return runs.PantryLedger{Items: m.items}, m.meta, m.boxes, nil
}
func (m *mockPantryBridge) UpsertPantryItem(input runs.PantryUpsert, meta *tools.PantryItemMeta) (runs.PantryItem, tools.PantryItemMeta, error) {
	m.lastUpsertInput = input
	if meta != nil {
		m.meta[input.ID] = *meta
	}
	return m.items[0], m.meta[input.ID], nil
}
func (m *mockPantryBridge) DeletePantryItem(string, *int64) error          { return nil }
func (m *mockPantryBridge) DispensePantryItem(string, float64, string, string) error { return nil }
func (m *mockPantryBridge) DiscardPantryItem(string, string) error         { return nil }
func (m *mockPantryBridge) BatchRelocatePantry([]string, string, string) (int, error) { return 0, nil }
func (m *mockPantryBridge) BatchDepletePantry([]string) (int, error)       { return 0, nil }
func (m *mockPantryBridge) UpsertPantryBox(b tools.PantryBox) (tools.PantryBox, error) { return b, nil }
func (m *mockPantryBridge) DeletePantryBox(string) error                   { return nil }
func (m *mockPantryBridge) PlacePantryInBoxSlots(string, string, []string, bool) error { return nil }
func (m *mockPantryBridge) MovePantryBoxSlot(string, string, string, string) error { return nil }
func (m *mockPantryBridge) RemovePantryBoxSlots(itemID, boxID string, slots []string) ([]string, error) {
	m.removeSlotsCalled = true
	m.removeSlotsBoxID = boxID
	m.removeSlotsList = append([]string(nil), slots...)
	return []string{"p-1"}, nil
}
func (m *mockPantryBridge) SelectedPantryIDs() []string { return nil }
func (m *mockPantryBridge) SelectPantryIDs([]string)    {}
func (m *mockPantryBridge) ExportPantry(tools.PantryExportScope, string, bool) (string, []byte, string, int, error) {
	return "inventory.csv", []byte("ok"), "", 1, nil
}
func (m *mockPantryBridge) TraceAnimalFromPantryItem(string) (vivarium.HarvestCryoRef, bool) {
	return vivarium.HarvestCryoRef{}, false
}
func (m *mockPantryBridge) ListCalendarEvents() ([]schedule.Event, []CalendarExperimentEntry) {
	return nil, nil
}
func (m *mockPantryBridge) RescheduleExperiment(string, string, string, bool) error { return nil }
func (m *mockPantryBridge) ToggleCalendarEventDone(schedule.Event) (string, bool, error) {
	return "", false, nil
}
func (m *mockPantryBridge) CreateExperimentOnDate(string, string, string) (string, error) {
	return "", nil
}
func (m *mockPantryBridge) ListGalleryPhotos(string) ([]scicamera.GalleryItem, error) { return nil, nil }
func (m *mockPantryBridge) UpdateGalleryPhotoMeta(string, func(*scicamera.PhotoMetadata)) (scicamera.PhotoMetadata, error) {
	return scicamera.PhotoMetadata{}, nil
}
func (m *mockPantryBridge) LinkGalleryPhotoToDoc(string, string) (bool, error) { return false, nil }
func (m *mockPantryBridge) PickGalleryStackBest(string) error                  { return nil }
func (m *mockPantryBridge) RefreshGallery()                                    {}
func (m *mockPantryBridge) SelectedGalleryIDs() []string                       { return nil }
func (m *mockPantryBridge) ExtractKRT(string, string, string) (labio.KRTResult, error) {
	return labio.KRTResult{}, nil
}
func (m *mockPantryBridge) SyncKRTToPantry([]labio.KRTRow) (int, error) { return 0, nil }
func (m *mockPantryBridge) ExportKRT(string, string, string, string, bool) (string, []byte, string, int, int, error) {
	return "", nil, "", 0, 0, nil
}
func (m *mockPantryBridge) ReadConfig() (map[string]any, error)               { return nil, nil }
func (m *mockPantryBridge) UpdateConfig(map[string]any) (map[string]any, error) { return nil, nil }

func TestAudit59_AttachManualPreservesFieldsAndRemoveSlotUsesBridge(t *testing.T) {
	shelf := uint32(365)
	openedShelf := uint32(30)
	bridge := &mockPantryBridge{
		items: []runs.PantryItem{{
			ID:                  "p-1",
			ProjectID:           "proj-alpha",
			Name:                "Trypsin-EDTA",
			Location:            "-20°C",
			PurchasedOn:         "2026-01-10",
			OpenedOn:            "2026-02-01",
			ShelfLifeDays:       &shelf,
			OpenedShelfLifeDays: &openedShelf,
			Exhausted:           false,
		}},
		meta: map[string]tools.PantryItemMeta{
			"p-1": {BoxID: "box-1", BoxSlot: "A1", RemainingQty: 50, QtyUnit: "mL"},
		},
	}
	_, bus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return t.TempDir() },
		Bridge:    bridge,
	})

	// 1. pantry.attach_manual via Bridge must preserve PurchasedOn, OpenedOn, ShelfLifeDays, etc.
	execBusAction(t, bus, "pantry.attach_manual", "pantry://item/p-1", map[string]any{
		"url": "https://example.org/datasheet.pdf",
	})
	up := bridge.lastUpsertInput
	if up.ProjectID != "proj-alpha" || up.PurchasedOn != "2026-01-10" || up.OpenedOn != "2026-02-01" ||
		up.ShelfLifeDays == nil || *up.ShelfLifeDays != 365 ||
		up.OpenedShelfLifeDays == nil || *up.OpenedShelfLifeDays != 30 {
		t.Fatalf("pantry.attach_manual wiped existing item fields: %+v", up)
	}
	if bridge.meta["p-1"].ProductURL != "https://example.org/datasheet.pdf" {
		t.Fatalf("expected ProductURL updated, got %+v", bridge.meta["p-1"])
	}

	// 2. pantry.remove_slot MUST route through Bridge.RemovePantryBoxSlots (not direct file write).
	execBusAction(t, bus, "pantry.remove_slot", "pantry://box/box-1", map[string]any{
		"slots": []string{"A1"},
	})
	if !bridge.removeSlotsCalled || bridge.removeSlotsBoxID != "box-1" || len(bridge.removeSlotsList) != 1 || bridge.removeSlotsList[0] != "A1" {
		t.Fatalf("expected Bridge.RemovePantryBoxSlots called, got called=%v box=%q slots=%v",
			bridge.removeSlotsCalled, bridge.removeSlotsBoxID, bridge.removeSlotsList)
	}
}

func TestAudit59_UIOnAppActionErrorPropagation_SegmentedTimer_EvalMobileMode_AndCaches(t *testing.T) {
	vaultDir := t.TempDir()
	var gotSteps []TimerPlanStep
	var gotID, gotTitle string
	var gotSec int

	_, bus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return vaultDir },
		OnAppAction: func(action, target string, props map[string]any) error {
			if action == "export" && props["format"] == "invalid_fmt" {
				return errors.New("unsupported export format")
			}
			return nil
		},
		OnTimerPlanAction: func(action, id string, seconds int, title string, steps []TimerPlanStep) error {
			gotID = id
			gotTitle = title
			gotSec = seconds
			gotSteps = steps
			return nil
		},
	})

	// 1. OnAppAction error MUST propagate out of CommitWorkspaceAction!
	prepErr, err := bus.PrepareWorkspaceAction(context.Background(), host.ActionRequest{
		Action: "ui.export",
		Target: "ui://export",
		Params: map[string]any{"format": "invalid_fmt"},
	})
	if err != nil {
		t.Fatalf("Prepare ui.export: %v", err)
	}
	if _, err := bus.CommitWorkspaceAction(context.Background(), prepErr); err == nil || !strings.Contains(err.Error(), "unsupported export format") {
		t.Fatalf("expected OnAppAction error propagated, got %v", err)
	}

	// 2. Segmented timer_plan preserves id, title, and separate steps (starts step 0 = 600s, NOT blended 7800s!).
	execBusAction(t, bus, "timer.start", "timer://cck8-run", map[string]any{
		"title":     "CCK-8 分段计时",
		"total_min": 130.0,
		"steps": []any{
			map[string]any{"title": "避光加入 CCK-8", "duration_min": 10.0, "mode": "hands_on"},
			map[string]any{"title": "37°C 孵育", "duration_min": 120.0, "mode": "incubation", "temp": "37°C"},
		},
	})
	if gotID != "cck8-run" || gotTitle != "CCK-8 分段计时" || gotSec != 600 || len(gotSteps) != 2 {
		t.Fatalf("expected segmented timer plan preserved (id=cck8-run, sec=600, 2 steps), got id=%q title=%q sec=%d steps=%+v",
			gotID, gotTitle, gotSec, gotSteps)
	}
	if gotSteps[0].Mode != "hands_on" || gotSteps[1].Mode != "incubation" || gotSteps[1].DurationSec != 7200 {
		t.Fatalf("unexpected timer plan steps: %+v", gotSteps)
	}

	// 3. EvalMobileMode & OMP default ApprovalAutoEdit in LiveControllerOptions.
	store := nousui.NewChatStore()
	ctrl := NewLiveControllerWithOptions(DocProvider{
		VaultRoot: func() string { return vaultDir },
	}, store, nil, LiveControllerOptions{EvalMobileMode: true})
	defer ctrl.Close()
	if store.Settings.Peek().ApprovalMode != asternous.ApprovalAutoEdit {
		t.Fatalf("expected default ApprovalAutoEdit, got %q", store.Settings.Peek().ApprovalMode)
	}

	// 4. Gallery & KRT mtime cache coherence: reads see immediate invalidation after mutation.
	assetsDir := filepath.Join(vaultDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "shot1.jpg"), []byte("fakejpg"), 0o644); err != nil {
		t.Fatal(err)
	}
	meta := scicamera.PhotoMetadata{
		Schema:     scicamera.MetadataSchema,
		LabPhotoID: "shot1",
		Experiment: scicamera.ExperimentInfo{Bucket: scicamera.BucketDarkroom, SampleKey: "WT", CapturedAt: time.Now().Format(time.RFC3339)},
	}
	if err := scicamera.WriteSidecarJSON(filepath.Join(assetsDir, "shot1.asterphoto.json"), meta); err != nil {
		t.Fatal(err)
	}
	raw1, err := bus.ReadURI(context.Background(), "gallery://photos", "", 0, 0)
	if err != nil || !strings.Contains(raw1, `"WT"`) {
		t.Fatalf("first gallery read failed: err=%v raw=%s", err, raw1)
	}
	execBusAction(t, bus, "gallery.update", "gallery://photo/shot1", map[string]any{"sample_key": "KO"})
	raw2, err := bus.ReadURI(context.Background(), "gallery://photos", "", 0, 0)
	if err != nil || !strings.Contains(raw2, `"KO"`) {
		t.Fatalf("post-update gallery read missed invalidation: err=%v raw=%s", err, raw2)
	}

	// KRT cache coherence across pantry mutation.
	execBusAction(t, bus, "krt.upsert_row", "krt://rows", map[string]any{
		"name":       "Anti-Beta-Actin",
		"vendor":     "CST",
		"catalog_no": "4970S",
		"rrid":       "RRID:AB_2223172",
	})
	krtRaw, err := bus.ReadURI(context.Background(), "krt://rows", "", 0, 0)
	if err != nil {
		t.Fatalf("krt read failed: %v", err)
	}
	var krtResp struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal([]byte(krtRaw), &krtResp)
	if krtResp.Total == 0 || !strings.Contains(krtRaw, "AB_2223172") {
		t.Fatalf("expected KRT row visible after upsert, got: %s", krtRaw)
	}
}
