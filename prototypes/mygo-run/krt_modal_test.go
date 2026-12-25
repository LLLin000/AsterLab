package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/modules/runs"
)

func setupKRTTestApp(t *testing.T) (*app, string, string) {
	t.Helper()
	t.Setenv("LABWORKBENCH_DATA_DIR", t.TempDir())
	root := filepath.Join(t.TempDir(), "krt-vault")
	a := &app{
		shell: &shell.Shell{TodayDate: "2026-12-25", SelectedDate: "2026-12-25"},
	}
	if err := a.initVaultWorkspace(root); err != nil {
		t.Fatalf("initVaultWorkspace: %v", err)
	}

	// Seed a pantry reagent with missing vendor/RRID/lot so we can verify sync writeback.
	it, err := a.localUpsertPantry(runs.PantryUpsert{
		Name:     "Anti-CD31 Rabbit mAb",
		Location: "-20°C 冰箱",
	})
	if err != nil {
		t.Fatalf("seed pantry: %v", err)
	}
	if err := a.savePantryMeta(map[string]tools.PantryItemMeta{
		it.ID: {Notes: "冻存管 2 支"},
	}); err != nil {
		t.Fatalf("savePantryMeta: %v", err)
	}

	// Seed a vivarium cage for ARRIVE summary.
	dir := a.pantryDataDir()
	store, err := loadPantryStore(dir)
	if err != nil {
		t.Fatalf("loadPantryStore: %v", err)
	}
	store.Vivarium = []tools.VivariumCage{
		{
			ID:          "viv-1",
			CageCode:    "SPF-M101",
			Species:     "mouse",
			Strain:      "C57BL/6J",
			MaleCount:   6,
			FemaleCount: 6,
			IACUCNo:     "IACUC-2026-099",
			Vendor:      "维通利华",
			Status:      "active",
		},
	}
	if err := savePantryStore(dir, store); err != nil {
		t.Fatalf("savePantryStore vivarium: %v", err)
	}

	// Seed two experiment documents.
	exp1Rel := "ProjectA/Exp1_WB.asterml"
	exp2Rel := "ProjectA/Exp2_IHC.asterml"
	if err := os.MkdirAll(filepath.Dir(a.vault.AbsPath(exp1Rel)), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	exp1Src := `---
title: Exp1 WB
software: GraphPad Prism 10
---
使用抗体 @pantry.` + it.LabelCode + ` 与动物笼卡 @cage.SPF-M101。

` + "```asterlab" + `
kind: material
id: m-1
name: DMSO
` + "```" + `
`
	exp2Src := `---
title: Exp2 IHC
---
` + "```asterlab" + `
kind: material
id: m-2
name: CCK-8 Assay Kit
vendor: Dojindo
catalog_no: CK04
` + "```" + `
`
	if err := os.WriteFile(a.vault.AbsPath(exp1Rel), []byte(exp1Src), 0o644); err != nil {
		t.Fatalf("write exp1: %v", err)
	}
	if err := os.WriteFile(a.vault.AbsPath(exp2Rel), []byte(exp2Src), 0o644); err != nil {
		t.Fatalf("write exp2: %v", err)
	}

	// Set exp1 as the active tab so default scope is krtScopeCurrent.
	a.openVaultFileInActivePane(exp1Rel, "Exp1 WB")
	return a, it.ID, exp1Rel
}

func TestKRTModalOpenEditSyncPantryExportAndEsc(t *testing.T) {
	a, pantryID, _ := setupKRTTestApp(t)

	var savedName string
	var savedBytes []byte

	// Open modal before mounting tester (matching reactive app frame).
	a.openKRTModal()
	st := getKRTModalState(a)
	st.saveExportFn = func(defaultName, _ string, data []byte) (string, error) {
		savedName = defaultName
		savedBytes = append([]byte(nil), data...)
		return filepath.Join(t.TempDir(), defaultName), nil
	}

	stUI := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a.renderKRTModal()
	}, 1280, 820)
	stUI.Frame()
	if !st.open {
		t.Fatalf("expected KRT modal to be open")
	}
	if !stUI.HasText("论文材料表 (Key Resources Table)") {
		t.Fatalf("expected modal title, got: %q", stUI.Texts())
	}
	if !stUI.HasText("当前实验") || !stUI.HasText("当前文件夹 (2)") || !stUI.HasText("全部实验 (2)") {
		t.Fatalf("expected scope toggle pills with counts, got: %q", stUI.Texts())
	}
	if !stUI.HasText("同步补全回储藏室") {
		t.Fatalf("expected sync checkbox")
	}

	// Find Anti-CD31 row linked to pantryID and edit Vendor / CatalogNo+RRID / LotNo inline.
	var cd31 *krtEditableRow
	for _, r := range st.rows {
		if r.pantryID == pantryID {
			cd31 = r
			break
		}
	}
	if cd31 == nil {
		t.Fatalf("expected pantry-linked Anti-CD31 row, got %+v", st.rows)
	}
	cd31.vendor = "Abcam"
	cd31.idText = "ab28364 / RRID:AB_726362"
	cd31.lotNo = "Lot#2401"
	a.pool().String("krt-vendor-"+cd31.id, &cd31.vendor).Set("Abcam")
	a.pool().String("krt-id-"+cd31.id, &cd31.idText).Set("ab28364 / RRID:AB_726362")
	a.pool().String("krt-lot-"+cd31.id, &cd31.lotNo).Set("Lot#2401")
	stUI.Frame()

	// Add a blank row via "+ 添加一行".
	beforeCount := len(st.rows)
	if err := stUI.Click("+ 添加一行"); err != nil {
		t.Fatalf("click + 添加一行: %v", err)
	}
	stUI.Frame()
	if len(st.rows) != beforeCount+1 {
		t.Fatalf("expected + 添加一行 to append row: got %d, want %d", len(st.rows), beforeCount+1)
	}

	// Export CSV (triggers sync back to pantry.jsonl).
	if err := stUI.Click("导出 .csv"); err != nil {
		t.Fatalf("click 导出 .csv: %v", err)
	}
	stUI.Frame()
	if !strings.HasSuffix(savedName, ".csv") || !bytes.HasPrefix(savedBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("expected UTF-8 BOM CSV export, got name=%q len=%d", savedName, len(savedBytes))
	}
	if !strings.Contains(string(savedBytes), "ab28364") || !strings.Contains(string(savedBytes), "RRID:AB_726362") {
		t.Fatalf("CSV missing edited catalog/RRID: %s", string(savedBytes))
	}

	// Verify pantry.jsonl was actually updated with Vendor + CatalogNo + LotNo + RRID!
	reloaded, err := loadPantryStore(a.pantryDataDir())
	if err != nil {
		t.Fatalf("loadPantryStore after sync: %v", err)
	}
	meta := reloaded.Meta[pantryID]
	if meta.CatalogNo != "Abcam ab28364" {
		t.Fatalf("pantry CatalogNo = %q, want %q", meta.CatalogNo, "Abcam ab28364")
	}
	if meta.LotNo != "Lot#2401" {
		t.Fatalf("pantry LotNo = %q, want %q", meta.LotNo, "Lot#2401")
	}
	if !strings.Contains(meta.Notes, "RRID:AB_726362") || !strings.Contains(meta.Notes, "冻存管 2 支") {
		t.Fatalf("pantry Notes should preserve prior notes and upsert RRID, got %q", meta.Notes)
	}

	// Export DOCX and confirm valid zip archive.
	if err := stUI.Click("导出 .docx"); err != nil {
		t.Fatalf("click 导出 .docx: %v", err)
	}
	stUI.Frame()
	if !strings.HasSuffix(savedName, ".docx") {
		t.Fatalf("expected .docx export, got %q", savedName)
	}
	if _, err := zip.NewReader(bytes.NewReader(savedBytes), int64(len(savedBytes))); err != nil {
		t.Fatalf("exported DOCX is not a valid zip: %v", err)
	}

	// Copy Markdown action writes grouped Markdown to clipboard.
	if err := stUI.Click("复制 Markdown"); err != nil {
		t.Fatalf("click 复制 Markdown: %v", err)
	}
	stUI.Frame()
	clip := stUI.Clipboard()
	if !strings.Contains(clip, "# Key Resources Table") || !strings.Contains(clip, "Anti-CD31") {
		t.Fatalf("unexpected clipboard Markdown: %q", clip)
	}

	// Esc closes modal.
	stUI.Key(0, ui.KeyEscape)
	stUI.Frame()
	if st.open {
		t.Fatalf("expected Esc to close KRT modal")
	}
}
