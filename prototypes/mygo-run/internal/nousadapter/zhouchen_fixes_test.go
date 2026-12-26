package nousadapter

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/tools"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

func execZhouchenBusAction(t *testing.T, bus *WorkspaceBus, action, target string, params map[string]any) *host.WorkspaceEditResult {
	t.Helper()
	ctx := context.Background()
	prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: action,
		Target: target,
		Params: params,
	})
	if err != nil {
		t.Fatalf("PrepareWorkspaceAction(%s, %s): %v", action, target, err)
	}
	res, err := bus.CommitWorkspaceAction(ctx, prep)
	if err != nil {
		t.Fatalf("CommitWorkspaceAction(%s, %s): %v", action, target, err)
	}
	return res
}

func writeTinyPNG(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 15), G: uint8(y * 15), B: 180, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
}

func TestZhouchenFix1_PantryVendorKRTTableAndNoBogusAsterlabRow(t *testing.T) {
	ctx := context.Background()
	vaultDir := t.TempDir()

	// Seed a real .asterml doc containing fenced ```asterlab blocks to confirm no bogus
	// "asterlab" software row is ever injected into KRT.
	docPath := filepath.Join(vaultDir, "gelma_screen.asterml")
	docSrc := `---
asterml: "2.1"
title: "GelMA Hydrogel Screen"
date: 2026-08-10
stage: planned
---

# GelMA Hydrogel Screen

` + "```asterlab" + `
kind: material
id: mat-vancomycin
schema: 1
name: Vancomycin HCl
catalog_no: V2002
` + "```\n"
	if err := os.WriteFile(docPath, []byte(docSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	_, bus := NewHostWithBus(DocProvider{
		Path:      func() string { return docPath },
		Source:    func() string { b, _ := os.ReadFile(docPath); return string(b) },
		VaultRoot: func() string { return vaultDir },
	})

	// 1. Pantry upsert with explicit Vendor + CatalogNo + LotNo.
	resUp := execZhouchenBusAction(t, bus, "pantry.upsert", "pantry://items", map[string]any{
		"name":       "Vancomycin HCl",
		"vendor":     "Sigma-Aldrich",
		"catalog_no": "V2002",
		"lot_no":     "WXBD1234V",
		"location":   "4°C 冰箱",
	})
	if !resUp.OK || len(resUp.AffectedIDs) != 1 {
		t.Fatalf("unexpected upsert result: %+v", resUp)
	}

	// Also add an item with legacy "Vendor CatNo" format (empty explicit Vendor) and one with unknown vendor.
	execZhouchenBusAction(t, bus, "pantry.upsert", "pantry://items", map[string]any{
		"name":       "Anti-CD31 Rabbit mAb",
		"catalog_no": "CST #9102",
		"location":   "-20°C 冰箱",
	})
	execZhouchenBusAction(t, bus, "pantry.upsert", "pantry://items", map[string]any{
		"name":       "Custom Peptide X",
		"catalog_no": "CP-404",
		"location":   "-80°C 冰箱",
	})

	// 2. Verify Vendor persists across disk reload and supports pantry filter ?vendor=...
	canonicalPantryCache.invalidate(canonicalPantryCacheKey(canonicalPantryPath(vaultDir)))
	pantryFiltered, err := bus.ReadURI(ctx, "pantry://items?vendor=Sigma-Aldrich", "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI pantry vendor filter: %v", err)
	}
	var pResp struct {
		Total int              `json:"total"`
		Items []pantryItemView `json:"items"`
	}
	if err := json.Unmarshal([]byte(pantryFiltered), &pResp); err != nil {
		t.Fatalf("unmarshal pantryFiltered: %v", err)
	}
	if pResp.Total != 1 || len(pResp.Items) != 1 || pResp.Items[0].Vendor != "Sigma-Aldrich" {
		t.Fatalf("expected 1 Sigma-Aldrich item, got %+v", pResp)
	}

	// 3. Verify krt://table, krt://rows, and krt:// all succeed without NOT_FOUND and without duplicate "entries".
	for _, uri := range []string{"krt://table", "krt://rows", "krt://"} {
		krtRaw, err := bus.ReadURI(ctx, uri, "", 0, 0)
		if err != nil {
			t.Fatalf("ReadURI(%q) failed: %v", uri, err)
		}
		var top map[string]any
		if err := json.Unmarshal([]byte(krtRaw), &top); err != nil {
			t.Fatalf("unmarshal %q: %v", uri, err)
		}
		if _, hasEntries := top["entries"]; hasEntries {
			t.Fatalf("expected no redundant 'entries' key in %q response, got keys in %s", uri, krtRaw)
		}
		var kResp struct {
			Total int `json:"total"`
			Rows  []struct {
				Name      string `json:"name"`
				Vendor    string `json:"vendor"`
				CatalogNo string `json:"catalogNo"`
			} `json:"rows"`
		}
		if err := json.Unmarshal([]byte(krtRaw), &kResp); err != nil {
			t.Fatalf("unmarshal rows for %q: %v", uri, err)
		}
		if kResp.Total < 3 {
			t.Fatalf("expected >=3 KRT rows from %q, got %+v", uri, kResp)
		}
		var foundVanco, foundCD31, foundPeptide bool
		for _, r := range kResp.Rows {
			if strings.EqualFold(strings.TrimSpace(r.Name), "asterlab") {
				t.Fatalf("bogus 'asterlab' software row leaked into KRT (%q): %+v", uri, r)
			}
			switch r.Name {
			case "Vancomycin HCl":
				foundVanco = true
				if r.Vendor != "Sigma-Aldrich" || r.CatalogNo != "V2002" {
					t.Fatalf("Vancomycin KRT mismatch: %+v", r)
				}
			case "Anti-CD31 Rabbit mAb":
				foundCD31 = true
				if r.Vendor != "CST" || r.CatalogNo != "#9102" {
					t.Fatalf("CST fallback KRT mismatch: %+v", r)
				}
			case "Custom Peptide X":
				foundPeptide = true
				if r.Vendor != "" || r.CatalogNo != "CP-404" {
					t.Fatalf("expected empty vendor (never fabricated) for Custom Peptide X, got %+v", r)
				}
			}
		}
		if !foundVanco || !foundCD31 || !foundPeptide {
			t.Fatalf("missing expected rows in %q: vanco=%v cd31=%v pep=%v raw=%s", uri, foundVanco, foundCD31, foundPeptide, krtRaw)
		}
	}
}

func TestZhouchenFix2_VivariumGroupRoundTripFilterAndSplit(t *testing.T) {
	ctx := context.Background()
	vaultDir := t.TempDir()
	_, bus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return vaultDir },
	})

	// 1. Create two cages in distinct experimental groups.
	c1 := execZhouchenBusAction(t, bus, "vivarium.create", "vivarium://cages", map[string]any{
		"cage_code":      "C-G1",
		"strain":         "C57BL/6J",
		"male_count":     6,
		"facility_grade": "SPF",
		"room":           "B2-SPF",
		"group":          "GPV-Hydrogel",
	})
	c2 := execZhouchenBusAction(t, bus, "vivarium.create", "vivarium://cages", map[string]any{
		"cage_code":      "C-CTL",
		"strain":         "C57BL/6J",
		"male_count":     4,
		"facility_grade": "SPF",
		"room":           "B2-SPF",
		"group":          "PBS-Control",
	})
	if len(c1.AffectedIDs) != 1 || len(c2.AffectedIDs) != 1 {
		t.Fatalf("unexpected create affected ids: %v / %v", c1.AffectedIDs, c2.AffectedIDs)
	}

	// 2. Filter by group=... after cold reload from disk.
	canonicalPantryCache.invalidate(canonicalPantryCacheKey(canonicalPantryPath(vaultDir)))
	raw, err := bus.ReadURI(ctx, "vivarium://cages?group=GPV-Hydrogel", "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI vivarium group filter: %v", err)
	}
	var resp struct {
		Total int                  `json:"total"`
		Cages []tools.VivariumCage `json:"cages"`
	}
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("unmarshal cages: %v", err)
	}
	if resp.Total != 1 || len(resp.Cages) != 1 || resp.Cages[0].Group != "GPV-Hydrogel" {
		t.Fatalf("expected 1 cage in group GPV-Hydrogel, got %+v", resp)
	}

	// 3. Split inherits group by default, and supports overriding group explicitly.
	splitInherit := execZhouchenBusAction(t, bus, "vivarium.split", "vivarium://cage/"+c1.AffectedIDs[0], map[string]any{
		"male_count": 2,
	})
	childInheritID := splitInherit.AffectedIDs[1]
	splitOverride := execZhouchenBusAction(t, bus, "vivarium.split", "vivarium://cage/"+c1.AffectedIDs[0], map[string]any{
		"male_count": 2,
		"group":      "GPV-Day7-Harvest",
	})
	childOverrideID := splitOverride.AffectedIDs[1]

	rawChild1, err := bus.ReadURI(ctx, "vivarium://cage/"+childInheritID, "", 0, 0)
	if err != nil || !strings.Contains(rawChild1, `"group": "GPV-Hydrogel"`) {
		t.Fatalf("split child should inherit group GPV-Hydrogel: err=%v raw=%s", err, rawChild1)
	}
	rawChild2, err := bus.ReadURI(ctx, "vivarium://cage/"+childOverrideID, "", 0, 0)
	if err != nil || !strings.Contains(rawChild2, `"group": "GPV-Day7-Harvest"`) {
		t.Fatalf("split child should apply explicit group override: err=%v raw=%s", err, rawChild2)
	}

	// 4. Update group on C-CTL.
	execZhouchenBusAction(t, bus, "vivarium.update", "vivarium://cage/"+c2.AffectedIDs[0], map[string]any{
		"group": "Sham-Control",
	})
	rawCtl, err := bus.ReadURI(ctx, "vivarium://cages?group=Sham-Control", "", 0, 0)
	if err != nil || !strings.Contains(rawCtl, "C-CTL") {
		t.Fatalf("expected updated group Sham-Control to match C-CTL: err=%v raw=%s", err, rawCtl)
	}
}

func TestZhouchenFix3_GalleryImportVaultAndExternalImage(t *testing.T) {
	ctx := context.Background()
	vaultDir := t.TempDir()
	_, bus := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return vaultDir },
	})

	// Warm empty gallery cache first to verify gallery.import invalidates it cleanly.
	beforeRaw, err := bus.ReadURI(ctx, "gallery://photos", "", 0, 0)
	if err != nil || !strings.Contains(beforeRaw, `"total": 0`) {
		t.Fatalf("expected empty initial gallery, got err=%v raw=%s", err, beforeRaw)
	}

	// 1. Import an existing PNG already placed inside `<vault>/assets/`.
	vaultAssetRel := "assets/wound_macro_panel_202608.png"
	writeTinyPNG(t, filepath.Join(vaultDir, filepath.FromSlash(vaultAssetRel)))

	impRes := execZhouchenBusAction(t, bus, "gallery.import", "gallery://photos", map[string]any{
		"path":          vaultAssetRel,
		"caption":       "创面宏观愈合面板 Day 0–14",
		"tags":          []any{"wound", "macro", "GPV"},
		"experiment_id": "exp-wound-202608",
		"group":         "GPV-Hydrogel",
		"timepoint":     "Day 7",
	})
	if !impRes.OK || len(impRes.AffectedIDs) != 1 || impRes.AffectedIDs[0] != "wound_macro_panel_202608" {
		t.Fatalf("unexpected gallery.import result: %+v", impRes)
	}

	// Metadata must persist in centralized `.asterlab/gallery_meta.json` (zero `.asterphoto.json` in assets/)
	// and appear immediately in gallery://photos.
	if _, err := os.Stat(filepath.Join(vaultDir, ".asterlab", "gallery_meta.json")); err != nil {
		t.Fatalf("expected centralized .asterlab/gallery_meta.json on disk: %v", err)
	}
	sidecarPath := filepath.Join(vaultDir, "assets", "wound_macro_panel_202608.asterphoto.json")
	if _, err := os.Stat(sidecarPath); err == nil {
		t.Fatalf("expected zero legacy .asterphoto.json sidecar written at %s", sidecarPath)
	}
	afterRaw, err := bus.ReadURI(ctx, "gallery://photos", "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI gallery://photos after import: %v", err)
	}
	for _, want := range []string{"wound_macro_panel_202608", "创面宏观愈合面板", "GPV-Hydrogel", "Day 7", "tag:wound"} {
		if !strings.Contains(afterRaw, want) {
			t.Fatalf("gallery://photos missing %q after import:\n%s", want, afterRaw)
		}
	}

	// 2. Import an external local PNG outside the vault -> copies into assets/ + writes sidecar.
	extPNG := filepath.Join(t.TempDir(), "confocal_cd31_day14.png")
	writeTinyPNG(t, extPNG)
	impExt := execZhouchenBusAction(t, bus, "gallery.import", "gallery://photos", map[string]any{
		"path":      extPNG,
		"caption":   "CD31 IF Day 14",
		"group":     "GPV-Hydrogel",
		"timepoint": "Day 14",
	})
	if !impExt.OK || impExt.AffectedIDs[0] != "confocal_cd31_day14" {
		t.Fatalf("unexpected external gallery.import result: %+v", impExt)
	}
	if _, err := os.Stat(filepath.Join(vaultDir, "assets", "confocal_cd31_day14.png")); err != nil {
		t.Fatalf("expected external PNG copied into vault assets/: %v", err)
	}
	singleRaw, err := bus.ReadURI(ctx, "gallery://photo/confocal_cd31_day14", "", 0, 0)
	if err != nil || !strings.Contains(singleRaw, "CD31 IF Day 14") {
		t.Fatalf("expected imported external photo readable by ID: err=%v raw=%s", err, singleRaw)
	}
}

func TestZhouchenFix4_UIModeRunToDesignSyncAndCalendarDefaultRange(t *testing.T) {
	ctx := context.Background()
	vaultDir := t.TempDir()
	docPath := filepath.Join(vaultDir, "exp_mode.asterml")
	docSrc := `---
asterml: "2.1"
title: "Mode Switch Test"
date: 2026-08-10
stage: in_progress
---

# Mode Switch Test
`
	if err := os.WriteFile(docPath, []byte(docSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	// Part A: Headless / CLI server mode (`OnAppAction == nil`) starting in Run mode (`ModeLab: true`).
	hHeadless, busHeadless := NewHostWithBus(DocProvider{
		Path:      func() string { return docPath },
		Source:    func() string { b, _ := os.ReadFile(docPath); return string(b) },
		VaultRoot: func() string { return vaultDir },
		ModeLab:   func() bool { return true },
	})

	// Before switching, ModeLab blocks structural edit (`group.create`).
	if _, err := hHeadless.Docs.PreviewEdit(hHeadless.Docs.DiskHash(), []tx.EditOp{
		{CommandID: "group.create", Args: map[string]any{"name": "Treatment"}},
	}); err == nil || !strings.Contains(err.Error(), tx.ErrModeLabShield.Error()) {
		t.Fatalf("expected ErrModeLabShield in Run mode, got %v", err)
	}

	// Switch Run -> Design via `ui.set_mode` (`ui://mode/design`).
	execZhouchenBusAction(t, busHeadless, "ui.set_mode", "ui://mode/design", nil)

	// Immediately read `ui://state`: MUST see `mode_lab: false`!
	uiStateRaw, err := busHeadless.ReadURI(ctx, "ui://state", "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI ui://state: %v", err)
	}
	var uiState struct {
		ModeLab bool `json:"mode_lab"`
	}
	if err := json.Unmarshal([]byte(uiStateRaw), &uiState); err != nil {
		t.Fatalf("unmarshal ui://state: %v", err)
	}
	if uiState.ModeLab {
		t.Fatalf("expected mode_lab=false immediately after ui.set_mode(design), got: %s", uiStateRaw)
	}
	// Structural edit must now succeed immediately without ErrModeLabShield!
	if _, err := hHeadless.Docs.PreviewEdit(hHeadless.Docs.DiskHash(), []tx.EditOp{
		{CommandID: "group.create", Args: map[string]any{"name": "Treatment"}},
	}); err != nil {
		t.Fatalf("expected structural edit allowed immediately after ui.set_mode(design), got %v", err)
	}

	// Switch back Design -> Run via `ui.set_mode` (`ui://mode/run`).
	execZhouchenBusAction(t, busHeadless, "ui.set_mode", "ui://mode/run", nil)
	if !hHeadless.Docs.ModeLab() {
		t.Fatalf("expected ModeLab()=true after ui.set_mode(run)")
	}

	// Part B: Async live-shell simulation (OnAppAction posts async; provider flips later,
	// then human user manually toggles back to Run).
	providerModeLab := true
	var pendingUIPost func()
	hLive, busLive := NewHostWithBus(DocProvider{
		Path:      func() string { return docPath },
		Source:    func() string { b, _ := os.ReadFile(docPath); return string(b) },
		VaultRoot: func() string { return vaultDir },
		ModeLab:   func() bool { return providerModeLab },
		OnAppAction: func(action, target string, _ map[string]any) error {
			if action == "mode" {
				pendingUIPost = func() {
					providerModeLab = (target == "run" || target == "lab")
				}
			}
			return nil
		},
	})
	execZhouchenBusAction(t, busLive, "ui.set_mode", "ui://mode/design", nil)
	if hLive.Docs.ModeLab() {
		t.Fatalf("live async shell should observe ModeLab=false BEFORE async UI post runs")
	}
	// Now async UI thread runs and catches up to false, then user clicks Run manually.
	pendingUIPost()
	if hLive.Docs.ModeLab() {
		t.Fatalf("expected ModeLab=false after UI thread caught up")
	}
	providerModeLab = true
	if !hLive.Docs.ModeLab() {
		t.Fatalf("expected subsequent manual GUI Run toggle to be reflected immediately")
	}

	// Part C: `calendar://` returns all scheduled events (outside today), while `calendar://today` filters to today.
	calVault := t.TempDir()
	_, busCal := NewHostWithBus(DocProvider{
		VaultRoot: func() string { return calVault },
	})
	today := time.Now().Format("2006-01-02")
	future1 := time.Now().AddDate(0, 0, 20).Format("2006-01-02")
	future2 := time.Now().AddDate(0, 3, 5).Format("2006-01-02")

	execZhouchenBusAction(t, busCal, "calendar.create_event", "calendar://events", map[string]any{
		"title": "今日对照组换液",
		"date":  today,
	})
	// Include a YAML-special colon in title to verify proper quoting & valid .asterml parsing.
	resColon := execZhouchenBusAction(t, busCal, "calendar.create_event", "calendar://events", map[string]any{
		"title": "Q1 筛选: GelMA+TA 交联测试",
		"date":  future1,
	})
	execZhouchenBusAction(t, busCal, "calendar.create_event", "calendar://events", map[string]any{
		"title": "Q2 动物造模复测",
		"date":  future2,
	})

	// Verify created `.asterml` file with colon in title parses cleanly.
	createdRel, _ := resColon.Data["rel_path"].(string)
	createdRaw, err := os.ReadFile(filepath.Join(calVault, filepath.FromSlash(createdRel)))
	if err != nil {
		t.Fatalf("read created calendar doc: %v", err)
	}
	fm, _, hasFM := asterdoc.ScanFrontmatter(string(createdRaw))
	if !hasFM || fm.Title != "Q1 筛选: GelMA+TA 交联测试" || fm.ScheduledDate != future1 {
		t.Fatalf("expected valid frontmatter on created .asterml, got hasFM=%v fm=%+v raw=%s", hasFM, fm, string(createdRaw))
	}

	// `calendar://` MUST return all 3 events (not silently restricted to today).
	bareRaw, err := busCal.ReadURI(ctx, "calendar://", "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI calendar://: %v", err)
	}
	var bareResp struct {
		View   string          `json:"view"`
		Total  int             `json:"total"`
		Events []CalendarEntry `json:"events"`
	}
	if err := json.Unmarshal([]byte(bareRaw), &bareResp); err != nil {
		t.Fatalf("unmarshal calendar://: %v", err)
	}
	if bareResp.Total != 3 || bareResp.View != "all" {
		t.Fatalf("expected calendar:// to return all 3 scheduled events (view=all), got total=%d view=%q raw=%s", bareResp.Total, bareResp.View, bareRaw)
	}

	// `calendar://today` MUST still return ONLY today's event.
	todayRaw, err := busCal.ReadURI(ctx, "calendar://today", "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI calendar://today: %v", err)
	}
	var todayResp struct {
		Total  int             `json:"total"`
		Events []CalendarEntry `json:"events"`
	}
	if err := json.Unmarshal([]byte(todayRaw), &todayResp); err != nil {
		t.Fatalf("unmarshal calendar://today: %v", err)
	}
	if todayResp.Total != 1 || todayResp.Events[0].DateYMD != today {
		t.Fatalf("expected calendar://today to return only today's 1 event, got %+v", todayResp)
	}
}

func TestVaultImportAssetAndReadCSV(t *testing.T) {
	ctx := context.Background()
	vaultDir := t.TempDir()
	extDir := t.TempDir()

	expRel := "2026-08-01_wound_closure.asterml"
	if err := os.WriteFile(filepath.Join(vaultDir, expRel), []byte("# Wound Closure Study\n\nInitial notes.\n"), 0o644); err != nil {
		t.Fatalf("write exp: %v", err)
	}
	csvPath := filepath.Join(extDir, "in_vivo_wound_closure_202608.csv")
	csvBody := "mouse_id,group,day14_closure_pct,cd31_per_hpf\nC101-M1,PBS,45.2,6.1\nC104-M1,GPV,95.4,19.8\n"
	if err := os.WriteFile(csvPath, []byte(csvBody), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	_, bus := NewHostWithBus(DocProvider{VaultRoot: func() string { return vaultDir }})

	prep, err := bus.PrepareWorkspaceAction(ctx, host.ActionRequest{
		Action: "vault.import_asset",
		Target: "vault://assets",
		Params: map[string]any{
			"path":    csvPath,
			"link_to": expRel,
			"note":    "体内创面闭合与 CD31 原始数据",
		},
	})
	if err != nil {
		t.Fatalf("PrepareWorkspaceAction vault.import_asset: %v", err)
	}
	if prep.RequireApproval {
		t.Fatalf("expected vault.import_asset to be auto-approved")
	}
	res, err := bus.CommitWorkspaceAction(ctx, prep)
	if err != nil {
		t.Fatalf("CommitWorkspaceAction vault.import_asset: %v", err)
	}
	if !res.OK {
		t.Fatalf("expected OK=true, got %+v", res)
	}
	dataMap := res.Data
	relPath, _ := dataMap["rel_path"].(string)
	if !strings.HasPrefix(relPath, "assets/") || !strings.HasSuffix(relPath, ".csv") {
		t.Fatalf("unexpected imported rel_path: %q (data=%+v)", relPath, dataMap)
	}
	if rows, _ := dataMap["data_rows"].(int); rows != 2 {
		t.Fatalf("expected 2 CSV data rows, got %+v", dataMap["data_rows"])
	}

	// Verify link_to appended cleanly to the .asterml doc.
	docAfter, err := os.ReadFile(filepath.Join(vaultDir, expRel))
	if err != nil {
		t.Fatalf("read linked doc: %v", err)
	}
	if !strings.Contains(string(docAfter), "./"+relPath) {
		t.Fatalf("expected doc to contain markdown link to ./%s, got:\n%s", relPath, string(docAfter))
	}

	// Verify vault://assets?ext=csv lists the imported CSV.
	assetsRaw, err := bus.ReadURI(ctx, "vault://assets?ext=csv", "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI vault://assets?ext=csv: %v", err)
	}
	if !strings.Contains(assetsRaw, relPath) {
		t.Fatalf("expected vault://assets to include %q, got: %s", relPath, assetsRaw)
	}

	// Verify vault://files exposes assets_count >= 1.
	filesRaw, err := bus.ReadURI(ctx, "vault://files", "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI vault://files: %v", err)
	}
	if !strings.Contains(filesRaw, `"assets_count": 1`) {
		t.Fatalf("expected assets_count: 1 in vault://files, got: %s", filesRaw)
	}

	// Verify nested vault://file/assets/<name> and vault://assets/<name> read cleanly with line slicing.
	csvReadRaw, err := bus.ReadURI(ctx, "vault://file/"+relPath+"?offset=0&limit=2", "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI vault://file/%s: %v", relPath, err)
	}
	if !strings.Contains(csvReadRaw, "C101-M1") || strings.Contains(csvReadRaw, "C104-M1") {
		t.Fatalf("expected line-sliced CSV read to contain row 1 only, got: %s", csvReadRaw)
	}
	aliasRaw, err := bus.ReadURI(ctx, "vault://"+relPath, "", 0, 0)
	if err != nil {
		t.Fatalf("ReadURI vault://%s: %v", relPath, err)
	}
	if !strings.Contains(aliasRaw, "C104-M1") {
		t.Fatalf("expected vault://assets/<name> read to contain full CSV, got: %s", aliasRaw)
	}
}

