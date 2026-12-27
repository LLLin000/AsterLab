package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterNous/pkg/tx"
	nousui "github.com/LLLin000/AsterNous/ui"
	"gopkg.in/yaml.v3"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/shell"
)

func TestStage2_SC32ImageCompareCanonicalFilesAndLegacyItemsMigration(t *testing.T) {
	// 1. Canonical SC-32 block inside step using `files`
	canonicalSrc := `---
asterml: "2.1"
title: SC-32 Schema Test
---

#@ 成像 {#step-img}
` + "```asterlab\nid: step-img\nkind: step\nschema: 1\ntitle: 成像\nblocks:\n  - kind: attachment\n    id: imgcmp-1\n    schema: 1\n    title: 显微对照\n    scope: step_evidence\n    media_hint: image_compare\n    files:\n      - slot_id: slot-1\n        condition: Control\n        channel: DAPI\n        fov_index: 1\n        status: empty\n      - slot_id: slot-2\n        condition: Model\n        channel: DAPI\n        fov_index: 1\n        status: empty\n```\n"
	doc, err := asterdoc.Parse(canonicalSrc)
	if err != nil {
		t.Fatalf("parse canonical: %v", err)
	}
	patch, ok := applyAttachmentFilesToBlock(doc, "step-img", "imgcmp-1", "slot-2", []attachedFileEntry{{
		OrigName:  "model_dapi.png",
		RefPath:   "./assets/model_dapi.png",
		SHA256:    "abc123",
		SizeBytes: 2048,
	}})
	if !ok {
		t.Fatal("applyAttachmentFilesToBlock returned false")
	}
	if _, hasFiles := patch["files"]; !hasFiles {
		t.Fatalf("expected canonical files key in patch, got %+v", patch)
	}
	if itemsVal, hasItems := patch["items"]; !hasItems || itemsVal != nil {
		t.Fatalf("expected legacy items cleared (nil) in patch, got %+v", patch["items"])
	}
	nextSrc, err := asterdoc.UpdateStepBlockInSource(canonicalSrc, "step-img", "imgcmp-1", patch)
	if err != nil {
		t.Fatalf("UpdateStepBlockInSource: %v", err)
	}
	if strings.Contains(nextSrc, "\n    items:") {
		t.Fatalf("expected no items key in updated SC-32 YAML:\n%s", nextSrc)
	}
	nextDoc, err := asterdoc.Parse(nextSrc)
	if err != nil {
		t.Fatalf("parse updated: %v", err)
	}
	blk := findBlockDataInDoc(nextDoc, "step-img", "imgcmp-1")
	model, parsedOK := coreasterdoc.ParseImageCompareFromAttachment(blk)
	if !parsedOK || len(model.Slots) != 2 || model.Slots[1].AssetPath != "./assets/model_dapi.png" || model.Slots[1].Status != "captured" {
		t.Fatalf("parsed canonical SC-32 unexpected: ok=%v slots=%+v", parsedOK, model.Slots)
	}

	// 2. Legacy SC-32 block map with `items` migrates gracefully into `files` on read/save
	legDoc := &asterdoc.Document{
		Modules: []asterdoc.Module{{
			Kind:   "attachment",
			ID:     "imgcmp-legacy",
			Schema: 1,
			Data: map[string]any{
				"kind":       "attachment",
				"id":         "imgcmp-legacy",
				"schema":     1,
				"title":      "旧版图像对照",
				"scope":      "step_evidence",
				"media_hint": "image_compare",
				"items": []any{
					map[string]any{
						"id":      "att-1",
						"label":   "ctrl_legacy.png",
						"src":     "./assets/ctrl_legacy.png",
						"well_id": "slot-1",
					},
				},
			},
		}},
	}
	legPatch, ok := applyAttachmentFilesToBlock(legDoc, "", "imgcmp-legacy", "slot-2", []attachedFileEntry{{
		OrigName:  "treat.png",
		RefPath:   "./assets/treat.png",
		SHA256:    "def456",
		SizeBytes: 4096,
	}})
	if !ok {
		t.Fatal("legacy applyAttachmentFilesToBlock returned false")
	}
	if itemsVal, hasItems := legPatch["items"]; !hasItems || itemsVal != nil {
		t.Fatalf("expected legacy items cleared in patch, got %+v", legPatch["items"])
	}
	migBlk := map[string]any{
		"kind":       "attachment",
		"id":         "imgcmp-legacy",
		"schema":     1,
		"title":      "旧版图像对照",
		"scope":      "step_evidence",
		"media_hint": "image_compare",
		"files":      legPatch["files"],
	}
	migModel, migOK := coreasterdoc.ParseImageCompareFromAttachment(migBlk)
	if !migOK || len(migModel.Slots) != 2 {
		t.Fatalf("migrated SC-32 invalid: ok=%v model=%+v", migOK, migModel)
	}
	if migModel.Slots[0].AssetPath != "./assets/ctrl_legacy.png" || migModel.Slots[1].AssetPath != "./assets/treat.png" {
		t.Fatalf("expected both migrated and new slots preserved, got %+v", migModel.Slots)
	}
}

func TestStage2_ActiveSelectionEndToEndAndLabeling(t *testing.T) {
	vRoot := t.TempDir()
	a, sh := newWiredFSMTestApp(t, vRoot)
	sh.NousActiveSelection = func() string { return a.activeSelectionForCurrentDoc() }

	src := `---
asterml: "2.1"
title: Active Selection Scope
---

#@ 步骤一 {#step-1}
- [ ] 配液

` + "```asterlab\nkind: group_table\nid: gt-main\nschema: 1\ntitle: 核心分组\nrows:\n  - id: grp-ctrl\n    name: 对照组\n    role: control\n```\n\n```asterlab\nkind: plate\nid: plate-main\nschema: 1\ntitle: 96 孔检测板\nformat: 96\ngroups:\n  grp-ctrl: [A1, A2]\n```\n"
	entry, err := a.vault.CreateExperiment("Proj", "ActiveSelection", "2026-12-16", src)
	if err != nil {
		t.Fatal(err)
	}
	a.openVaultFileInActivePane(entry.RelPath, entry.Title)

	ld, oErr := a.docStore.Open(entry.RelPath)
	if oErr != nil || ld.Parsed == nil || len(ld.Parsed.Modules) < 2 {
		t.Fatalf("open failed: err=%v parseErr=%v", oErr, func() error { if ld != nil { return ld.ParseErr }; return nil }())
	}
	plateID := ld.Parsed.Modules[1].ID

	a.setDocActiveSelection(entry.RelPath, plateID)
	if got := a.activeSelectionForCurrentDoc(); got != plateID {
		t.Fatalf("activeSelectionForCurrentDoc = %q, want %s", got, plateID)
	}
	lbl := activeSelectionLabelForDoc(ld.Parsed, plateID)
	if !strings.Contains(lbl, "96 孔检测板") || strings.Contains(lbl, "SC-") || strings.Contains(lbl, "blk-") {
		t.Fatalf("unexpected human label: %q (modules=%+v)", lbl, ld.Parsed.Modules)
	}

	ctrl := nousadapter.NewLiveController(nousadapter.DocProvider{
		Path:            func() string { return a.vault.AbsPath(entry.RelPath) },
		VaultRoot:       func() string { return a.vault.Root },
		ActiveSelection: sh.NousActiveSelection,
	}, nil)
	defer ctrl.Close()
	if got := ctrl.ActiveSelection(); got != plateID {
		t.Fatalf("LiveController.ActiveSelection = %q, want %s", got, plateID)
	}

	// Switch to group focus and verify resolution & label
	a.setDocActiveSelection(entry.RelPath, "grp-ctrl")
	if got := ctrl.ActiveSelection(); got != "grp-ctrl" {
		t.Fatalf("LiveController.ActiveSelection after group switch = %q, want grp-ctrl", got)
	}
	if gl := activeSelectionLabelForDoc(ld.Parsed, "grp-ctrl"); !strings.Contains(gl, "对照组") {
		t.Fatalf("group label = %q, want 对照组", gl)
	}

	// Clear selection
	a.setDocActiveSelection(entry.RelPath, "")
	if got := a.activeSelectionForCurrentDoc(); got != "" {
		t.Fatalf("expected cleared selection, got %q", got)
	}
}

func TestStage2_OnNousInsertAsterMLGuardsApprovalAndUndoStack(t *testing.T) {
	vRoot := t.TempDir()
	a, sh := newWiredFSMTestApp(t, vRoot)
	sh.OnNousInsertAsterML = a.insertNousAsterML
	sh.OnUndo = a.undoActiveLiveDoc
	sh.OnRedo = a.redoActiveLiveDoc

	src := "---\nasterml: \"2.1\"\ntitle: Nous Safety Test\n---\n\n# 初始内容\n"
	entry, err := a.vault.CreateExperiment("Proj", "NousSafety", "2026-12-16", src)
	if err != nil {
		t.Fatal(err)
	}
	a.openVaultFileInActivePane(entry.RelPath, entry.Title)

	// 1. ModeLab shield closes bypass even on direct OnNousInsertAsterML call
	sh.SetActiveTabMode(shell.ModeLab)
	err = sh.OnNousInsertAsterML("补充实验步骤")
	if !errors.Is(err, tx.ErrModeLabShield) {
		t.Fatalf("expected tx.ErrModeLabShield in ModeLab, got %v", err)
	}
	ld, _ := a.docStore.Open(entry.RelPath)
	if strings.Contains(ld.Source, "补充实验步骤") {
		t.Fatal("ModeLab shield failed: source was mutated")
	}

	// 2. OMP default is ApprovalAutoEdit (AlwaysAskEdit=false); explicitly opt into AlwaysAskEdit=true to test decline guard.
	if a.nousAlwaysAskEdit() {
		t.Fatal("expected OMP default AlwaysAskEdit=false")
	}
	if err := nousui.SaveSettingsFile(vRoot, nousui.SettingsState{AlwaysAskEdit: true}); err != nil {
		t.Fatalf("SaveSettingsFile(AlwaysAskEdit=true): %v", err)
	}
	sh.SetActiveTabMode(shell.ModeEdit)
	a.nousApproveInsertFn = func(diffPreview string) bool {
		return false
	}
	err = sh.OnNousInsertAsterML("## AI 建议步骤\n- 37°C 孵育 30 min")
	if !errors.Is(err, tx.ErrDeclined) {
		t.Fatalf("expected tx.ErrDeclined when user cancels approval, got %v", err)
	}
	if strings.Contains(ld.Source, "AI 建议步骤") {
		t.Fatal("declined insert must not mutate document")
	}

	// 3. AlwaysAskEdit=true via interactive pendingNousInsert dialog -> confirm -> Undo/Redo stack works!
	a.nousApproveInsertFn = nil
	if err := sh.OnNousInsertAsterML("## AI 建议步骤\n- 37°C 孵育 30 min"); !errors.Is(err, shell.ErrInsertPendingApproval) {
		t.Fatalf("expected shell.ErrInsertPendingApproval when dialog opens, got %v", err)
	}
	if a.pendingNousInsert == nil {
		t.Fatal("expected pendingNousInsert dialog state when AlwaysAskEdit=true")
	}
	if err := a.confirmPendingNousInsert(); err != nil {
		t.Fatalf("confirmPendingNousInsert failed: %v", err)
	}
	ld, _ = a.docStore.Open(entry.RelPath)
	if !strings.Contains(ld.Source, "AI 建议步骤") {
		t.Fatalf("expected approved insert in document, got:\n%s", ld.Source)
	}
	// Ctrl+Z undoes AI insertion cleanly
	sh.OnUndo()
	if strings.Contains(ld.Source, "AI 建议步骤") {
		t.Fatalf("expected Undo to revert AI insert, got:\n%s", ld.Source)
	}
	// Ctrl+Y restores AI insertion cleanly
	sh.OnRedo()
	if !strings.Contains(ld.Source, "AI 建议步骤") {
		t.Fatalf("expected Redo to restore AI insert, got:\n%s", ld.Source)
	}

	// 4. AlwaysAskEdit=false bypasses approval dialog, still respects Sealed read-only lock!
	if err := nousui.SaveSettingsFile(vRoot, nousui.SettingsState{AlwaysAskEdit: false}); err != nil {
		t.Fatalf("SaveSettingsFile: %v", err)
	}
	if _, err := a.sealActiveDocument(entry.RelPath); err != nil {
		t.Fatalf("sealActiveDocument: %v", err)
	}
	if !a.isDocumentSealed(entry.RelPath) {
		t.Fatal("expected isDocumentSealed=true")
	}
	if err := sh.OnNousInsertAsterML("不应写入已锁定记录"); err == nil {
		t.Fatal("expected sealed document to reject AI insert")
	}
	verRes, err := a.verifyActiveDocumentSeal(entry.RelPath)
	if err != nil || verRes == nil || !verRes.Valid {
		t.Fatalf("verifyActiveDocumentSeal failed: res=%+v err=%v", verRes, err)
	}
}

func TestStage2_Phase2ExportsImportsAndWatchIngest(t *testing.T) {
	vRoot := t.TempDir()
	a, _ := newWiredFSMTestApp(t, vRoot)

	src := `---
asterml: "2.1"
title: CCK8 Phase2 Interop
scheduled_date: "2026-12-16"
stage: planned
---

` + "```asterlab\nkind: group_table\nid: gt-1\nschema: 1\ntitle: 实验分组\nrows:\n  - id: ctrl\n    name: Control\n    role: control\n    independent_n: 3\n  - id: treat\n    name: Drug\n    role: treatment\n    independent_n: 3\n```\n\n```asterlab\nkind: plate\nid: pl-1\nschema: 1\ntitle: 96 孔读数板\nformat: 96\ngroups:\n  ctrl: [A1, A2, A3]\n  treat: [B1, B2, B3]\n```\n\n```asterlab\nkind: data_table\nid: dt-1\nschema: 1\ntitle: CCK-8 读数\ncolumns:\n  - key: well\n    label: Well\n    value_kind: text\n  - key: od450\n    label: OD450\n    value_kind: number\nrows:\n  - well: A1\n    od450: 1.05\n  - well: A2\n    od450: 1.10\n  - well: A3\n    od450: 1.02\n  - well: B1\n    od450: 0.61\n  - well: B2\n    od450: 0.58\n  - well: B3\n    od450: 0.63\n```\n"
	entry, err := a.vault.CreateExperiment("Proj", "CCK8 Phase2 Interop", "2026-12-16", src)
	if err != nil {
		t.Fatal(err)
	}
	a.openVaultFileInActivePane(entry.RelPath, entry.Title)

	exported := map[string][]byte{}
	a.saveExportFileFn = func(defaultName, title string, data []byte) (string, error) {
		exported[defaultName] = data
		return filepath.Join(t.TempDir(), defaultName), nil
	}

	if ldChk, oErr := a.docStore.Open(entry.RelPath); oErr != nil || ldChk.Parsed == nil {
		t.Fatalf("phase2 doc parse failed: err=%v parseErr=%v", oErr, func() error { if ldChk != nil { return ldChk.ParseErr }; return nil }())
	}
	if err := a.exportActiveDocXLSX(); err != nil {
		t.Fatalf("exportActiveDocXLSX: %v", err)
	}
	if err := a.exportActiveDocPZFX(); err != nil {
		t.Fatalf("exportActiveDocPZFX: %v", err)
	}
	if err := a.exportActiveDocBundle(); err != nil {
		t.Fatalf("exportActiveDocBundle: %v", err)
	}
	if err := a.exportActiveDocELN(); err != nil {
		t.Fatalf("exportActiveDocELN: %v", err)
	}

	var pzfxRaw []byte
	var bundleRaw []byte
	var foundXLSX, foundELN bool
	for name, b := range exported {
		switch {
		case strings.HasSuffix(name, ".xlsx"):
			foundXLSX = len(b) > 0
		case strings.HasSuffix(name, ".pzfx"):
			pzfxRaw = b
		case strings.HasSuffix(name, ".asterbundle"):
			bundleRaw = b
		case strings.HasSuffix(name, ".eln"):
			zr, zErr := zip.NewReader(bytes.NewReader(b), int64(len(b)))
			if zErr != nil {
				t.Fatalf("eln zip invalid: %v", zErr)
			}
			for _, f := range zr.File {
				if f.Name == "ro-crate-metadata.json" {
					foundELN = true
				}
			}
		}
	}
	if !foundXLSX || len(pzfxRaw) == 0 || len(bundleRaw) == 0 || !foundELN {
		t.Fatalf("missing Phase 2 exports: xlsx=%v pzfx=%d bundle=%d eln=%v", foundXLSX, len(pzfxRaw), len(bundleRaw), foundELN)
	}

	// Test PZFX import into current experiment
	pzfxPath := filepath.Join(t.TempDir(), "out.pzfx")
	if err := os.WriteFile(pzfxPath, pzfxRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	a.openImportFileFn = func(title string) (string, error) { return pzfxPath, nil }
	if err := a.importPZFXAction(); err != nil {
		t.Fatalf("importPZFXAction: %v", err)
	}
	ldAfterPZFX, _ := a.docStore.Open(entry.RelPath)
	if !strings.Contains(ldAfterPZFX.Source, "| OD450") || !strings.Contains(ldAfterPZFX.Source, "blk-data-table") {
		t.Fatalf("expected imported Prism data_table block in doc, got:\n%s", ldAfterPZFX.Source)
	}

	// Test SOP import (.md)
	sopPath := filepath.Join(t.TempDir(), "cell_passage.md")
	if err := os.WriteFile(sopPath, []byte("# 细胞传代标准 SOP\n\n## 步骤 1 消化\n- 37°C 孵育 3 min\n- [ ] 确认细胞变圆脱落\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.openImportFileFn = func(title string) (string, error) { return sopPath, nil }
	if err := a.importSOPAction(); err != nil {
		t.Fatalf("importSOPAction: %v", err)
	}

	// Test Bundle import into fresh vault
	vRoot2 := t.TempDir()
	a2, _ := newWiredFSMTestApp(t, vRoot2)
	bundlePath := filepath.Join(t.TempDir(), "export.asterbundle")
	if err := os.WriteFile(bundlePath, bundleRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	a2.openImportFileFn = func(title string) (string, error) { return bundlePath, nil }
	if err := a2.importAsterBundleAction(); err != nil {
		t.Fatalf("importAsterBundleAction: %v", err)
	}

	// Test WatchIngest -> InstrumentWatcher scan -> pending banner/toast -> 1-click plate import draft
	watchDir := t.TempDir()
	a.shell.WatchIngestEnabled = true
	a.shell.WatchIngestDir = watchDir
	a.saveWatchIngestConfig(true, watchDir)
	plateCSV := "Well,OD450\nA1,1.12\nA2,1.15\nB1,0.52\n"
	if err := os.WriteFile(filepath.Join(watchDir, "biotek_readout.csv"), []byte(plateCSV), 0o644); err != nil {
		t.Fatal(err)
	}
	ingested, err := a.scanWatchDirNow()
	if err != nil || len(ingested) != 1 {
		t.Fatalf("scanWatchDirNow: len=%d err=%v", len(ingested), err)
	}
	if a.watchIngestPending == nil || a.watchIngestPending.FileName != "biotek_readout.csv" {
		t.Fatalf("expected watchIngestPending set, got %+v", a.watchIngestPending)
	}
	a.openVaultFileInActivePane(entry.RelPath, entry.Title)
	a.openWatchIngestIntoPlate(ingested[0])
	if draft := a.currentPlateImportDraft(); draft == nil || !draft.Open {
		t.Fatalf("expected 1-click plate import draft open, got %+v", draft)
	}

	_ = yaml.Node{}
}
