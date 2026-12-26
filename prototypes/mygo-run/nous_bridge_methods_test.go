package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/vault"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
)

func newNousBridgeTestApp(t *testing.T) *app {
	t.Helper()
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	a := &app{
		vault:    v,
		docStore: vault.NewDocStore(v),
		shell:    &shell.Shell{VaultPathInput: root},
	}
	a.tools = a.newToolsWorkspace()
	a.wireHomeAndWorkbenchCallbacks()
	return a
}

func TestSyncPantrySnapshotToShellMapsCatalogAndLotProperly(t *testing.T) {
	a := newNousBridgeTestApp(t)

	saved, _, err := a.nousUpsertPantryItem(runs.PantryUpsert{
		Name:     "Anti-GFP Antibody",
		Location: "-20℃ 抗体盒",
	}, &tools.PantryItemMeta{
		CatalogNo: "CST #2956",
		LotNo:     "LOT-2026-09A",
		ExpiresOn: "2027-06-30",
	})
	if err != nil {
		t.Fatalf("nousUpsertPantryItem: %v", err)
	}
	if !strings.HasPrefix(saved.LabelCode, "PN-") {
		t.Fatalf("expected LabelCode PN-xxx, got %q", saved.LabelCode)
	}

	// Reload from disk and project into Shell.PantryItems.
	a.tools.ResetPantryState()
	a.syncPantrySnapshotToShell()

	if len(a.shell.PantryItems) != 1 {
		t.Fatalf("expected 1 PantryItem in shell, got %d", len(a.shell.PantryItems))
	}
	got := a.shell.PantryItems[0]
	if got.CatalogNumber != "CST #2956" {
		t.Fatalf("expected CatalogNumber %q, got %q", "CST #2956", got.CatalogNumber)
	}
	if got.LotNumber != "LOT-2026-09A" {
		t.Fatalf("expected LotNumber %q (not LabelCode %q), got %q", "LOT-2026-09A", saved.LabelCode, got.LotNumber)
	}
	if got.ExpiresOn != "2027-06-30" {
		t.Fatalf("expected ExpiresOn %q, got %q", "2027-06-30", got.ExpiresOn)
	}
}

func TestNousBridgeWorkspaceURIRouterAndDomainHelpers(t *testing.T) {
	a := newNousBridgeTestApp(t)

	// 1. Vivarium GB 14925 batch create + weigh + harvest to cryo box + trace animal.
	plan, created, err := a.nousPlanGB14925BatchCages(tools.VivariumCage{
		Strain:      "C57BL/6J",
		Room:        "SPF-2",
		RackPos:     "A1",
		MaleCount:   5,
		FacilityGrade: "SPF",
	}, 8, true)
	if err != nil {
		t.Fatalf("nousPlanGB14925BatchCages: %v", err)
	}
	if plan.CageCount != 2 || len(created) != 2 {
		t.Fatalf("expected 2 cages for 8 mice under GB 14925, got plan=%d created=%d", plan.CageCount, len(created))
	}

	weighed, err := a.nousRecordVivariumWeigh(created[0].ID, map[int]float64{1: 22.4, 2: 23.6}, 0, "D0")
	if err != nil {
		t.Fatalf("nousRecordVivariumWeigh: %v", err)
	}
	if weighed.WeightG != 23.0 || len(weighed.IndividualWeights) != 2 {
		t.Fatalf("expected avg 23.0g with 2 individuals, got weight=%.1f inds=%d", weighed.WeightG, len(weighed.IndividualWeights))
	}

	box, err := a.nousUpsertPantryBox(tools.PantryBox{
		Name:    "脑组织冻存盒 #1",
		Kind:    tools.BoxCryo9x9,
		ZoneKey: "-80",
	})
	if err != nil {
		t.Fatalf("nousUpsertPantryBox: %v", err)
	}

	refs, err := a.nousHarvestVivariumToCryoBox([]string{created[0].ID}, map[string][]int{created[0].ID: {1}}, []string{"海马", "皮层"}, box.ID)
	if err != nil {
		t.Fatalf("nousHarvestVivariumToCryoBox: %v", err)
	}
	if len(refs) != 2 {
		t.Fatalf("expected 2 harvested tubes, got %d", len(refs))
	}

	traced, ok := a.nousTraceAnimalFromPantryItem(refs[0].ItemID)
	if !ok || traced.SourceCageID != created[0].ID {
		t.Fatalf("expected bidirectional trace to cage %s, got ok=%v ref=%+v", created[0].ID, ok, traced)
	}

	// 2. Gallery sidecar update + AddRefDoc + pickStackBest.
	photoID := "20261225_WB_SMP_001"
	sidecarPath := filepath.Join(a.vault.AssetsDir(), photoID+".asterphoto.json")
	if err := scicamera.WriteSidecarJSON(sidecarPath, scicamera.PhotoMetadata{
		LabPhotoID: photoID,
		Experiment: scicamera.ExperimentInfo{
			ExperimentID: "WB-01",
			Bucket:       scicamera.BucketDarkroom,
			SampleKey:    "Lane1",
			CapturedAt:   "2026-12-25T10:00:00Z",
		},
	}); err != nil {
		t.Fatalf("WriteSidecarJSON: %v", err)
	}
	if err := os.WriteFile(filepath.Join(a.vault.AssetsDir(), photoID+".jpg"), []byte("stub"), 0o644); err != nil {
		t.Fatalf("write stub jpg: %v", err)
	}
	changed, err := a.nousLinkGalleryPhotoToDoc(photoID, "wb_exp.asterml")
	if err != nil || !changed {
		t.Fatalf("nousLinkGalleryPhotoToDoc: changed=%v err=%v", changed, err)
	}
	if err := a.nousPickGalleryStackBest(photoID); err != nil {
		t.Fatalf("nousPickGalleryStackBest: %v", err)
	}
	photos, err := a.nousListGalleryPhotos(scicamera.BucketDarkroom)
	if err != nil || len(photos) != 1 || photos[0].Meta.Experiment.PickStatus != scicamera.PickStatusPick {
		t.Fatalf("expected 1 picked darkroom photo, got len=%d err=%v", len(photos), err)
	}

	// 3. Config allowlist & secret blocking.
	if _, err := a.nousUpdateConfig(map[string]any{"api_key": "sk-evil"}); err == nil {
		t.Fatal("expected secret key api_key to be rejected")
	}
	if _, err := a.nousUpdateConfig(map[string]any{"unknown_field": true}); err == nil {
		t.Fatal("expected unknown config key to be rejected")
	}
	cfgMap, err := a.nousUpdateConfig(map[string]any{
		"theme_preset":         "warm",
		"default_plate_format": 96,
		"default_excess_pct":   15,
	})
	if err != nil {
		t.Fatalf("nousUpdateConfig allowlisted: %v", err)
	}
	if cfgMap["theme_preset"] != "warm" || cfgMap["default_plate_format"] != 96 || a.vault.Config.DefaultExcessPct != 15 {
		t.Fatalf("unexpected updated config: %+v", cfgMap)
	}

	// 4. Deep-link URI routing through wired shell handler.
	if err := a.shell.HandleWorkspaceURI("calendar://date/2026-12-28"); err != nil {
		t.Fatalf("calendar URI: %v", err)
	}
	if a.shell.SelectedDate != "2026-12-28" || a.shell.CalendarCursor != "2026-12-28" {
		t.Fatalf("expected calendar date 2026-12-28, got sel=%q cur=%q", a.shell.SelectedDate, a.shell.CalendarCursor)
	}
	if err := a.shell.HandleWorkspaceURI("vivarium://cage/" + created[0].ID); err != nil {
		t.Fatalf("vivarium URI: %v", err)
	}
	if err := a.shell.HandleWorkspaceURI("pantry://box/" + box.ID + "#A1"); err != nil {
		t.Fatalf("pantry box URI: %v", err)
	}
	if err := a.shell.HandleWorkspaceURI("gallery://photo/" + photoID); err != nil {
		t.Fatalf("gallery URI: %v", err)
	}
	if a.labGallery == nil || a.labGallery.selectedID != photoID {
		t.Fatalf("expected gallery selectedID=%q, got %+v", photoID, a.labGallery)
	}
	if err := a.shell.HandleWorkspaceURI("vault://../escape.asterml"); err == nil {
		t.Fatal("expected path-traversal vault URI to be rejected")
	}

	// 5. Vivarium milestone template + shift.
	tpl := vivarium.BuiltinScheduleTemplates()[0]
	nApplied, err := a.nousApplyVivariumTemplate([]string{created[0].ID}, tpl, "2026-12-25")
	if err != nil || nApplied != 1 {
		t.Fatalf("nousApplyVivariumTemplate: n=%d err=%v", nApplied, err)
	}
	shifted, err := a.nousShiftVivariumMilestones([]string{created[0].ID}, 2)
	if err != nil || shifted == 0 {
		t.Fatalf("nousShiftVivariumMilestones: shifted=%d err=%v", shifted, err)
	}

	// 6. Bidirectional live GUI Vivarium checkbox selection sync via Bridge + tools.Workspace.
	bridge := a.nousWorkspaceBridge()
	bridge.SelectVivariumCageIDs([]string{created[0].ID})
	gotSel := a.tools.SelectedVivariumCageIDs()
	if len(gotSel) != 1 || gotSel[0] != created[0].ID {
		t.Fatalf("expected live tools.Workspace selection [%s], got %v", created[0].ID, gotSel)
	}
	a.tools.ClearVivariumSelection()
	if len(bridge.SelectedVivariumCageIDs()) != 0 {
		t.Fatalf("expected bridge selection cleared when GUI clears selection, got %v", bridge.SelectedVivariumCageIDs())
	}
}

