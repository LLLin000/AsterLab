package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/modules/runs"
)

func newTestLookupWorkspace(lookupFn func(ctx context.Context, raw string) (ReagentLookupPreview, error)) (*Workspace, *atomic.Int32) {
	var netCalls atomic.Int32
	w := New(Callbacks{
		ClassifyReagentInput: func(raw string) ReagentInputHint {
			switch raw {
			case "https://www.cellsignal.com/products/primary-antibodies/phospho-akt-ser473-d9e-xp-rabbit-mab/4060":
				return ReagentInputHint{
					Kind:       "url",
					Vendor:     "CST",
					CatalogNo:  "4060",
					ProductURL: raw,
					Lookupable: true,
				}
			case "Takara RR820A":
				return ReagentInputHint{
					Kind:       "catalog_no",
					Vendor:     "Takara",
					CatalogNo:  "RR820A",
					Lookupable: true,
				}
			case "67-68-5":
				return ReagentInputHint{
					Kind:       "cas",
					CAS:        "67-68-5",
					Lookupable: true,
				}
			case "RRID:AB_2315049":
				return ReagentInputHint{
					Kind:       "rrid",
					RRID:       "RRID:AB_2315049",
					Lookupable: true,
				}
			case "Phospho-Akt (Ser473)\nCatalog No: 4060\nStorage: -20°C\nSize: 100 μL":
				return ReagentInputHint{
					Kind:       "pasted_text",
					Lookupable: true,
				}
			default:
				return ReagentInputHint{
					Kind:       "plain_name",
					Lookupable: false,
				}
			}
		},
		ExtractReagentFromText: func(raw, pageURL string) ReagentLookupPreview {
			return ReagentLookupPreview{
				Name:        "Phospho-Akt (Ser473) Antibody",
				Vendor:      "CST",
				CatalogNo:   "4060",
				StorageTemp: "-20°C",
				PackQty:     100,
				PackUnit:    "μL",
				ProductURL:  pageURL,
				SourceLabel: "本地文本解析",
				Sources: map[string]string{
					"name":        "kb_model",
					"catalogNo":   "kb_model",
					"storageTemp": "kb_model",
					"packQty":     "kb_model",
				},
			}
		},
		LookupReagent: func(ctx context.Context, raw string) (ReagentLookupPreview, error) {
			netCalls.Add(1)
			if lookupFn != nil {
				return lookupFn(ctx, raw)
			}
			return ReagentLookupPreview{}, errors.New("not configured")
		},
	})
	w.OpenNewPantryDialog("")
	return w, &netCalls
}

func TestL0URLPasteRelocatesAndNeverFiresNetwork(t *testing.T) {
	w, netCalls := newTestLookupWorkspace(nil)
	rawURL := "https://www.cellsignal.com/products/primary-antibodies/phospho-akt-ser473-d9e-xp-rabbit-mab/4060"
	w.PantryName = rawURL
	w.handlePantryFieldInput("name", "", rawURL)

	if netCalls.Load() != 0 {
		t.Fatalf("expected 0 network calls on URL paste, got %d", netCalls.Load())
	}
	if w.pantryDraftMeta.ProductURL != rawURL {
		t.Fatalf("expected ProductURL=%q, got %q", rawURL, w.pantryDraftMeta.ProductURL)
	}
	if w.pantryDraftMeta.CatalogNo != "CST 4060" {
		t.Fatalf("expected CatalogNo='CST 4060', got %q", w.pantryDraftMeta.CatalogNo)
	}
	if w.PantryName != "CST #4060" {
		t.Fatalf("expected cleaned PantryName='CST #4060', got %q", w.PantryName)
	}
	if lbl, loading, show := w.pantryChipForField("name"); !show || loading || lbl != "查档案" {
		t.Fatalf("expected trailing chip 查档案, got show=%v loading=%v lbl=%q", show, loading, lbl)
	}
	if !w.pantryS5().moreComplianceOpen {
		t.Fatalf("expected compliance section expanded so moved URL/catalog are visible")
	}
}

func TestL0URLPastePreservesExistingCatalogNo(t *testing.T) {
	w, _ := newTestLookupWorkspace(nil)
	w.pantryDraftMeta.CatalogNo = "USER-CUSTOM-99"
	rawURL := "https://www.cellsignal.com/products/primary-antibodies/phospho-akt-ser473-d9e-xp-rabbit-mab/4060"
	w.PantryName = rawURL
	w.handlePantryFieldInput("name", "", rawURL)

	if w.pantryDraftMeta.CatalogNo != "USER-CUSTOM-99" {
		t.Fatalf("existing CatalogNo must not be overwritten, got %q", w.pantryDraftMeta.CatalogNo)
	}
}

func TestL0PastedTextOpensLocalDiffWithoutNetwork(t *testing.T) {
	w, netCalls := newTestLookupWorkspace(nil)
	raw := "Phospho-Akt (Ser473)\nCatalog No: 4060\nStorage: -20°C\nSize: 100 μL"
	w.PantryName = raw
	w.handlePantryFieldInput("name", "我的原名", raw)

	if netCalls.Load() != 0 {
		t.Fatalf("expected 0 network calls on pasted text, got %d", netCalls.Load())
	}
	if w.PantryName != "我的原名" {
		t.Fatalf("expected short previous name restored, got %q", w.PantryName)
	}
	if !w.pantryLookup.diffOpen || w.pantryLookup.preview == nil {
		t.Fatalf("expected inline Diff preview opened immediately for pasted text")
	}
	if w.pantryLookup.preview.SourceLabel != "本地文本解析" {
		t.Fatalf("unexpected source label: %q", w.pantryLookup.preview.SourceLabel)
	}
}

func TestL0ChipVisibilityByInputKind(t *testing.T) {
	w, netCalls := newTestLookupWorkspace(nil)

	w.handlePantryFieldInput("name", "", "自配缓冲液 A")
	if _, _, show := w.pantryChipForField("name"); show {
		t.Fatalf("plain custom name must not show trailing chip")
	}

	for _, q := range []string{"Takara RR820A", "67-68-5", "RRID:AB_2315049"} {
		w.handlePantryFieldInput("catalog", "", q)
		if lbl, _, show := w.pantryChipForField("catalog"); !show || lbl != "补全" {
			t.Fatalf("query %q expected chip 补全, got show=%v lbl=%q", q, show, lbl)
		}
	}

	if netCalls.Load() != 0 {
		t.Fatalf("typing/classifying must never trigger network, got %d", netCalls.Load())
	}
}

func TestL1ManualLookupAndCancelAndStaleGuard(t *testing.T) {
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var callNum atomic.Int32
	w, netCalls := newTestLookupWorkspace(func(ctx context.Context, raw string) (ReagentLookupPreview, error) {
		n := callNum.Add(1)
		started <- struct{}{}
		if n == 1 {
			<-ctx.Done()
			return ReagentLookupPreview{}, ctx.Err()
		}
		<-release
		return ReagentLookupPreview{
			Name:        "DMSO",
			CAS:         "67-68-5",
			StorageTemp: "RT",
			SourceLabel: "PubChem API",
			Sources:     map[string]string{"name": "api", "cas": "api"},
		}, nil
	})

	w.pantryDraftMeta.CatalogNo = "67-68-5"
	w.handlePantryFieldInput("catalog", "", "67-68-5")
	if netCalls.Load() != 0 {
		t.Fatalf("must not fire before click")
	}

	// Start first lookup, then click again to cancel.
	w.TriggerPantryLookup("catalog")
	<-started
	if _, loading, show := w.pantryChipForField("catalog"); !show || !loading {
		t.Fatalf("expected loading state on chip while in-flight")
	}
	w.TriggerPantryLookup("catalog")
	if _, loading, _ := w.pantryChipForField("catalog"); loading {
		t.Fatalf("second click must cancel in-flight lookup")
	}

	// Start second lookup and complete it.
	w.TriggerPantryLookup("catalog")
	<-started
	close(release)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		w.pantryLookup.mu.Lock()
		done := !w.pantryLookup.loading && w.pantryLookup.diffOpen && w.pantryLookup.preview != nil
		w.pantryLookup.mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if w.pantryLookup.preview == nil || w.pantryLookup.preview.Name != "DMSO" {
		t.Fatalf("expected DMSO preview loaded, got %+v", w.pantryLookup.preview)
	}
	if !w.DismissPantryLookupDiff() {
		t.Fatalf("expected DismissPantryLookupDiff to return true when open")
	}
	if w.DismissPantryLookupDiff() {
		t.Fatalf("expected DismissPantryLookupDiff to return false when already closed")
	}
}

func TestApplyEmptyFieldsNeverOverwritesExistingValues(t *testing.T) {
	w, _ := newTestLookupWorkspace(nil)
	w.PantryName = "用户手填名称"
	w.PantryLocation = "-80°C 超低温"
	w.pantryDraftMeta.CatalogNo = ""
	w.pantryDraftMeta.RemainingQty = 0
	w.pantryDraftMeta.ProductURL = ""
	w.PantryShelfLifeDays = "730"
	w.pantryDraftMeta.Notes = "已有备注"

	p := ReagentLookupPreview{
		Name:            "API 返回名称",
		Vendor:          "Takara",
		CatalogNo:       "RR820A",
		CAS:             "67-68-5",
		StorageTemp:     "-20°C",
		LightSensitive:  true,
		PackQty:         5,
		PackUnit:        "mL",
		ShelfLifeDays:   365,
		ProductURL:      "https://www.takarabio.com/RR820A",
		Sources:         map[string]string{"name": "jsonld", "catalogNo": "api", "storageTemp": "kb_model"},
		SourceLabel:     "JSON-LD + KB解析",
	}
	w.pantryLookup.preview = &p
	w.pantryLookup.diffOpen = true

	// Validate provenance ordering in buildLookupDiffRows.
	rows := w.buildLookupDiffRows(p)
	if len(rows) == 0 {
		t.Fatalf("expected diff rows")
	}
	var sawNameOccupied, sawKBTemp bool
	for _, r := range rows {
		if r.Label == "名称" && r.Occupied {
			sawNameOccupied = true
		}
		if r.Label == "保存温度" && r.Provenance == "kb_model" {
			sawKBTemp = true
		}
	}
	if !sawNameOccupied || !sawKBTemp {
		t.Fatalf("diff rows missing occupied/provenance flags: %+v", rows)
	}

	filled := w.ApplyPantryLookup(false)
	if filled == 0 {
		t.Fatalf("expected empty fields filled")
	}
	// Existing fields strictly preserved:
	if w.PantryName != "用户手填名称" {
		t.Fatalf("PantryName was overwritten: %q", w.PantryName)
	}
	if w.PantryLocation != "-80°C 超低温" {
		t.Fatalf("PantryLocation was overwritten: %q", w.PantryLocation)
	}
	if w.PantryShelfLifeDays != "730" {
		t.Fatalf("ShelfLifeDays was overwritten: %q", w.PantryShelfLifeDays)
	}
	if w.pantryDraftMeta.Notes != "已有备注" {
		t.Fatalf("Notes was overwritten: %q", w.pantryDraftMeta.Notes)
	}
	// Empty fields filled:
	if w.pantryDraftMeta.CatalogNo != "Takara RR820A" {
		t.Fatalf("CatalogNo not filled: %q", w.pantryDraftMeta.CatalogNo)
	}
	if w.pantryDraftMeta.RemainingQty != 5 || w.pantryDraftMeta.QtyUnit != "mL" {
		t.Fatalf("PackQty/Unit not filled: %v %q", w.pantryDraftMeta.RemainingQty, w.pantryDraftMeta.QtyUnit)
	}
	if w.pantryDraftMeta.ProductURL != "https://www.takarabio.com/RR820A" {
		t.Fatalf("ProductURL not filled: %q", w.pantryDraftMeta.ProductURL)
	}

	// Overwrite mode replaces everything:
	w.pantryLookup.preview = &p
	w.pantryLookup.diffOpen = true
	w.ApplyPantryLookup(true)
	if w.PantryName != "API 返回名称" {
		t.Fatalf("overwrite did not update PantryName: %q", w.PantryName)
	}
	if w.PantryLocation != "-20°C 酶盒" {
		t.Fatalf("overwrite did not map -20°C location: %q", w.PantryLocation)
	}
	if w.PantryShelfLifeDays != "365" {
		t.Fatalf("overwrite did not update ShelfLifeDays: %q", w.PantryShelfLifeDays)
	}
}

func TestOpenNewPantryDialogWithProfile(t *testing.T) {
	w, _ := newTestLookupWorkspace(nil)
	w.OpenNewPantryDialogWithProfile(ReagentLookupPreview{
		Name:                "DMSO",
		Vendor:              "Sigma",
		CatalogNo:           "D2650",
		CAS:                 "67-68-5",
		MolecularFormula:    "C2H6OS",
		MolecularWeight:     "78.13 g/mol",
		StorageTemp:         "RT",
		LightSensitive:      true,
		PackQty:             100,
		PackUnit:            "mL",
		ShelfLifeDays:       730,
		OpenedShelfLifeDays: 180,
		ProductURL:          "https://www.sigmaaldrich.com/product/D2650",
		SDSURL:              "https://www.sigmaaldrich.com/sds/D2650",
		NeedsTextPaste:      true,
		SourceLabel:         "PubChem API",
	})

	if !w.PantryDialogOpen {
		t.Fatalf("expected dialog open")
	}
	if w.PantryName != "DMSO" || w.pantryDraftMeta.CatalogNo != "Sigma D2650" {
		t.Fatalf("unexpected prefill: name=%q catalog=%q", w.PantryName, w.pantryDraftMeta.CatalogNo)
	}
	if w.PantryLocation != "常温避光" {
		t.Fatalf("expected RT + light sensitive mapped to 常温避光, got %q", w.PantryLocation)
	}
	if w.pantryDraftMeta.RemainingQty != 100 || w.pantryDraftMeta.QtyUnit != "mL" {
		t.Fatalf("unexpected pack prefill: %v %q", w.pantryDraftMeta.RemainingQty, w.pantryDraftMeta.QtyUnit)
	}
	if w.PantryShelfLifeDays != "730" || w.pantryOpenedDaysStr != "180" {
		t.Fatalf("unexpected shelf life prefill: %q / %q", w.PantryShelfLifeDays, w.pantryOpenedDaysStr)
	}
	if !w.pantryS5().moreComplianceOpen {
		t.Fatalf("expected compliance section expanded after prefill")
	}
	if w.IsPantryFormDirty() {
		t.Fatalf("freshly prefilled dialog should have clean initial snapshot")
	}
}

func TestUntouchedDefault4CReplacedByFillEmpty(t *testing.T) {
	cases := []struct {
		name string
		temp string
		want string
	}{
		{"-20C", "-20°C", "-20°C 酶盒"},
		{"-80C", "-80°C", "-80°C"},
		{"-196C", "-196°C", "-196°C 液氮"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, _ := newTestLookupWorkspace(nil)
			w.OpenNewPantryDialog("4°C 冷藏架")
			if w.pantryLocationUserEdited {
				t.Fatalf("OpenNewPantryDialog must reset pantryLocationUserEdited=false")
			}

			p := ReagentLookupPreview{
				Name:        "Test Reagent",
				StorageTemp: tc.temp,
				AdapterName: "CST 专精适配",
				AdapterTier: "api",
			}
			rows := w.buildLookupDiffRows(p)
			sawTemp := false
			for _, r := range rows {
				if r.Label == "保存温度" {
					sawTemp = true
					if r.Occupied {
						t.Fatalf("untouched default 4°C 冷藏架 must NOT be marked Occupied (保留当前)")
					}
				}
			}
			if !sawTemp {
				t.Fatalf("expected 保存温度 row in diff")
			}

			w.pantryLookup.preview = &p
			w.pantryLookup.diffOpen = true
			if filled := w.ApplyPantryLookup(false); filled == 0 {
				t.Fatalf("expected fields filled")
			}
			if w.PantryLocation != tc.want {
				t.Fatalf("expected location %q, got %q", tc.want, w.PantryLocation)
			}
		})
	}
}

func TestUserEditedLocationStrictlyPreserved(t *testing.T) {
	w, _ := newTestLookupWorkspace(nil)
	w.OpenNewPantryDialog("4°C 冷藏架")
	// User explicitly clicks the 4°C storage zone button.
	w.SetPantryDraftZone("4C")
	if !w.pantryLocationUserEdited {
		t.Fatalf("SetPantryDraftZone must set pantryLocationUserEdited=true")
	}

	p := ReagentLookupPreview{
		Name:        "Antibody",
		StorageTemp: "-20°C",
		AdapterName: "CST 专精适配",
		AdapterTier: "api",
	}
	rows := w.buildLookupDiffRows(p)
	for _, r := range rows {
		if r.Label == "保存温度" && !r.Occupied {
			t.Fatalf("user-picked 4°C 冷藏架 must be marked Occupied (保留当前)")
		}
	}
	w.pantryLookup.preview = &p
	w.pantryLookup.diffOpen = true
	w.ApplyPantryLookup(false)
	if w.PantryLocation != "4°C 冷藏架" {
		t.Fatalf("user-picked 4°C 冷藏架 was overwritten: %q", w.PantryLocation)
	}

	// Opening an existing reagent marks location as user-edited too.
	w2, _ := newTestLookupWorkspace(nil)
	w2.OpenPantryDetail(runs.PantryItem{ID: "r-1", Name: "Buffer", Location: "4°C 冷藏架"})
	if !w2.pantryLocationUserEdited {
		t.Fatalf("OpenPantryDetail must set pantryLocationUserEdited=true")
	}
	w2.pantryLookup.preview = &p
	w2.pantryLookup.diffOpen = true
	w2.ApplyPantryLookup(false)
	if w2.PantryLocation != "4°C 冷藏架" {
		t.Fatalf("existing reagent 4°C 冷藏架 was overwritten: %q", w2.PantryLocation)
	}
}

func TestBiosampleAutoRoutingCellosaurusAndAddgene(t *testing.T) {
	// Cellosaurus via ApplyPantryLookup(false)
	w, _ := newTestLookupWorkspace(nil)
	w.OpenNewPantryDialog("4°C 冷藏架")
	cello := ReagentLookupPreview{
		Name:        "HeLa",
		ItemType:    "biosample",
		SampleKind:  "细胞株",
		StorageTemp: "-196°C",
		RRID:        "RRID:CVCL_0030",
		AdapterName: "Cellosaurus API",
		AdapterTier: "api",
		Sources:     map[string]string{"name": "api", "itemType": "api", "storageTemp": "api"},
	}
	rows := w.buildLookupDiffRows(cello)
	sawBioRow := false
	for _, r := range rows {
		if r.Label == "条目类型" && r.Value == "生物样本 · 细胞株" && !r.Occupied {
			sawBioRow = true
		}
	}
	if !sawBioRow {
		t.Fatalf("expected biosample diff row for Cellosaurus, got %+v", rows)
	}
	w.pantryLookup.preview = &cello
	w.pantryLookup.diffOpen = true
	w.ApplyPantryLookup(false)
	if w.pantryDraftMeta.ItemType != "biosample" || w.pantryDraftMeta.SampleKind != "细胞株" {
		t.Fatalf("expected biosample 细胞株, got type=%q kind=%q", w.pantryDraftMeta.ItemType, w.pantryDraftMeta.SampleKind)
	}
	if w.PantryLocation != "-196°C 液氮" {
		t.Fatalf("expected -196°C 液氮, got %q", w.PantryLocation)
	}

	// Addgene via OpenNewPantryDialogWithProfile
	w2, _ := newTestLookupWorkspace(nil)
	w2.OpenNewPantryDialogWithProfile(ReagentLookupPreview{
		Name:        "pSpCas9(BB)-2A-Puro (PX459) V2.0",
		Vendor:      "Addgene",
		CatalogNo:   "62988",
		ItemType:    "biosample",
		SampleKind:  "质粒",
		StorageTemp: "-20°C",
		AdapterName: "Addgene 直连",
		AdapterTier: "direct",
	})
	if w2.pantryDraftMeta.ItemType != "biosample" || w2.pantryDraftMeta.SampleKind != "质粒" {
		t.Fatalf("expected biosample 质粒, got type=%q kind=%q", w2.pantryDraftMeta.ItemType, w2.pantryDraftMeta.SampleKind)
	}
	if w2.PantryLocation != "-20°C 酶盒" {
		t.Fatalf("expected -20°C 酶盒, got %q", w2.PantryLocation)
	}
	if w2.IsPantryFormDirty() {
		t.Fatalf("prefilled biosample dialog should have clean initial snapshot")
	}

	// Existing biosample keeps user-picked SampleKind when fill-empty is used.
	w3, _ := newTestLookupWorkspace(nil)
	w3.OpenNewPantryDialog("")
	w3.pantryDraftMeta.ItemType = "biosample"
	w3.pantryDraftMeta.SampleKind = "菌株"
	addgene := ReagentLookupPreview{
		Name:       "pUC19",
		ItemType:   "biosample",
		SampleKind: "质粒",
	}
	w3.pantryLookup.preview = &addgene
	w3.pantryLookup.diffOpen = true
	w3.ApplyPantryLookup(false)
	if w3.pantryDraftMeta.SampleKind != "菌株" {
		t.Fatalf("existing SampleKind must not be overwritten in fill-empty mode, got %q", w3.pantryDraftMeta.SampleKind)
	}
}

func TestLookupAdapterLabelAndDotColor(t *testing.T) {
	tok := theme.LightTokens()
	if got := lookupAdapterDisplayLabel(ReagentLookupPreview{AdapterName: "CST 专精适配", SourceLabel: "JSON-LD"}); got != "CST 专精适配" {
		t.Fatalf("expected AdapterName preferred, got %q", got)
	}
	if got := lookupAdapterDisplayLabel(ReagentLookupPreview{SourceLabel: "PubChem API"}); got != "PubChem API" {
		t.Fatalf("expected fallback to SourceLabel, got %q", got)
	}
	if got := lookupAdapterDotColor(tok, ReagentLookupPreview{AdapterTier: "api"}); got != tok.Success {
		t.Fatalf("api tier must use Success dot")
	}
	if got := lookupAdapterDotColor(tok, ReagentLookupPreview{AdapterTier: "direct"}); got != tok.Success {
		t.Fatalf("direct tier must use Success dot")
	}
	if got := lookupAdapterDotColor(tok, ReagentLookupPreview{AdapterTier: "paste"}); got != tok.Warning {
		t.Fatalf("paste tier must use Warning dot")
	}
	if got := lookupAdapterDotColor(tok, ReagentLookupPreview{Sources: map[string]string{"name": "kb_model"}}); got != tok.Warning {
		t.Fatalf("empty tier with kb_model must fallback to Warning dot")
	}
	if got := lookupAdapterDotColor(tok, ReagentLookupPreview{Sources: map[string]string{"name": "api"}}); got != tok.Success {
		t.Fatalf("empty tier with api source must fallback to Success dot")
	}
}

func TestAttachManualPDFOpensDiffAndFillsLotAndExpiry(t *testing.T) {
	tmpDir := t.TempDir()
	pdfPath := filepath.Join(tmpDir, "P0013B_COA.pdf")
	pdfBytes := []byte("%PDF-1.4\n% synthetic test PDF\n")
	if err := os.WriteFile(pdfPath, pdfBytes, 0o600); err != nil {
		t.Fatalf("write temp pdf: %v", err)
	}
	txtPath := filepath.Join(tmpDir, "notes.txt")
	if err := os.WriteFile(txtPath, []byte("plain note"), 0o600); err != nil {
		t.Fatalf("write temp txt: %v", err)
	}

	var calls atomic.Int32
	var gotName string
	var gotLen int
	w := New(Callbacks{
		ExtractReagentFromPDF: func(data []byte, filename string) (ReagentLookupPreview, error) {
			calls.Add(1)
			gotName = filename
			gotLen = len(data)
			return ReagentLookupPreview{
				Name:        "RIPA 裂解液",
				Vendor:      "Beyotime",
				CatalogNo:   "P0013B",
				LotNo:       "AJF1042A",
				ExpiresOn:   "2028-06-30",
				StorageTemp: "-20°C",
				ShelfLifeDays: 365,
				AdapterName: "碧云天 · 说明书 PDF",
				AdapterTier: "direct",
				SourceLabel: "PDF 说明书解析",
				Sources: map[string]string{
					"name":        "kb_model",
					"lotNo":       "kb_model",
					"expiresOn":   "kb_model",
					"storageTemp": "kb_model",
				},
			}, nil
		},
	})
	w.OpenNewPantryDialog("4°C 冷藏架")

	// Non-PDF file must NOT trigger ExtractReagentFromPDF.
	if err := w.AttachManualFiles([]string{txtPath}); err != nil {
		t.Fatalf("attach txt: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("non-PDF attachment must not call ExtractReagentFromPDF, got %d", calls.Load())
	}

	// PDF attachment triggers local parse and opens Diff anchored to "name".
	if err := w.AttachManualFiles([]string{pdfPath}); err != nil {
		t.Fatalf("attach pdf: %v", err)
	}
	if calls.Load() != 1 || gotName != "P0013B_COA.pdf" || gotLen != len(pdfBytes) {
		t.Fatalf("unexpected ExtractReagentFromPDF invocation: calls=%d name=%q len=%d", calls.Load(), gotName, gotLen)
	}
	if !w.pantryLookup.diffOpen || w.pantryLookup.anchorField != "name" || w.pantryLookup.preview == nil {
		t.Fatalf("expected inline Diff open at anchor='name', got open=%v anchor=%q", w.pantryLookup.diffOpen, w.pantryLookup.anchorField)
	}
	rows := w.buildLookupDiffRows(*w.pantryLookup.preview)
	var sawLot, sawExp, sawTemp bool
	for _, r := range rows {
		switch r.Label {
		case "批次号":
			sawLot = r.Value == "AJF1042A" && !r.Occupied
		case "到期日":
			sawExp = r.Value == "2028-06-30" && !r.Occupied
		case "保存温度":
			sawTemp = r.Value == "-20°C" && !r.Occupied
		}
	}
	if !sawLot || !sawExp || !sawTemp {
		t.Fatalf("expected LotNo/ExpiresOn/StorageTemp rows (unoccupied), got %+v", rows)
	}

	w.ApplyPantryLookup(false)
	if w.pantryDraftMeta.LotNo != "AJF1042A" {
		t.Fatalf("expected LotNo=AJF1042A, got %q", w.pantryDraftMeta.LotNo)
	}
	if w.pantryExpiresOn != "2028-06-30" || w.pantryDraftMeta.ExpiresOn != "2028-06-30" {
		t.Fatalf("expected ExpiresOn=2028-06-30, got %q / %q", w.pantryExpiresOn, w.pantryDraftMeta.ExpiresOn)
	}
	if w.PantryLocation != "-20°C 酶盒" {
		t.Fatalf("expected untouched default 4°C upgraded to -20°C 酶盒, got %q", w.PantryLocation)
	}

	// Existing manual fields must NOT be overwritten when attaching PDF to an edited reagent.
	w2 := New(Callbacks{
		ExtractReagentFromPDF: func(data []byte, filename string) (ReagentLookupPreview, error) {
			return ReagentLookupPreview{
				Name:        "PDF Name",
				LotNo:       "NEW-LOT",
				ExpiresOn:   "2030-01-01",
				StorageTemp: "-20°C",
				SourceLabel: "PDF 说明书解析",
			}, nil
		},
	})
	w2.OpenPantryDetail(runs.PantryItem{ID: "r-2", Name: "已有试剂", Location: "4°C 冷藏架"})
	w2.pantryDraftMeta.LotNo = "USER-LOT-01"
	w2.pantryExpiresOn = "2027-05-01"
	if err := w2.AttachManualFiles([]string{pdfPath}); err != nil {
		t.Fatalf("attach pdf on existing item: %v", err)
	}
	rows2 := w2.buildLookupDiffRows(*w2.pantryLookup.preview)
	for _, r := range rows2 {
		if (r.Label == "批次号" || r.Label == "到期日" || r.Label == "保存温度") && !r.Occupied {
			t.Fatalf("existing field %q must be marked Occupied (保留当前)", r.Label)
		}
	}
	w2.ApplyPantryLookup(false)
	if w2.pantryDraftMeta.LotNo != "USER-LOT-01" || w2.pantryExpiresOn != "2027-05-01" || w2.PantryLocation != "4°C 冷藏架" {
		t.Fatalf("existing values were overwritten: lot=%q exp=%q loc=%q", w2.pantryDraftMeta.LotNo, w2.pantryExpiresOn, w2.PantryLocation)
	}
}

func TestSuggestPantryVesselIDWithProfileAndUserPickedGuard(t *testing.T) {
	cases := []struct {
		name           string
		reagentName    string
		location       string
		volumeNote     string
		itemType       string
		sampleKind     string
		packQty        float64
		packUnit       string
		lightSensitive bool
		want           labsticker.VesselID
	}{
		{"cell_line_biosample", "HeLa", "-196°C 液氮", "", "biosample", "细胞株", 1, "mL", false, labsticker.VesselCryovial2},
		{"plasmid_biosample", "pSpCas9", "-20°C 酶盒", "", "biosample", "质粒", 20, "μL", false, labsticker.VesselEP15},
		{"light_sensitive_100mL", "DMSO", "常温避光", "100 mL", "reagent", "", 100, "mL", true, labsticker.VesselAmberBottle500},
		{"antibody_100uL", "Phospho-Akt", "-20°C 酶盒", "100 μL", "reagent", "", 100, "μL", false, labsticker.VesselEP15},
		{"light_sensitive_uL", "Cy3 Secondary Ab", "4°C 冷藏架", "100 μL", "reagent", "", 100, "μL", true, labsticker.VesselAmberMicrovial},
		{"tube_15mL", "Trypsin-EDTA", "-20°C", "15 mL", "reagent", "", 15, "mL", false, labsticker.VesselFalcon15},
		{"tube_40mL", "Wash Buffer", "4°C", "40 mL", "reagent", "", 40, "mL", false, labsticker.VesselFalcon50},
		{"media_500mL", "DMEM 高糖培养基", "4°C 冷藏架", "500 mL", "reagent", "", 500, "mL", false, labsticker.VesselMediaBottle500},
		{"lyophilized_10mg", "BSA 冻干粉", "-20°C", "10 mg", "reagent", "", 10, "mg", false, labsticker.VesselSerumVial},
		{"bulk_powder_500g", "NaCl", "常温", "500 g", "reagent", "", 500, "g", false, labsticker.VesselReagentGL45},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SuggestPantryVesselIDWithProfile(tc.reagentName, tc.location, tc.volumeNote, tc.itemType, tc.sampleKind, tc.packQty, tc.packUnit, tc.lightSensitive)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}

	// 1. Auto-selected in applyReagentPreview when user has NOT manually picked a sticker.
	w, _ := newTestLookupWorkspace(nil)
	w.OpenNewPantryDialog("")
	w.pantryLookup.preview = &ReagentLookupPreview{
		Name:           "DMSO",
		StorageTemp:    "RT",
		LightSensitive: true,
		PackQty:        100,
		PackUnit:       "mL",
	}
	w.pantryLookup.diffOpen = true
	w.ApplyPantryLookup(false)
	if w.pantryDraftMeta.VesselID != labsticker.VesselAmberBottle500 {
		t.Fatalf("expected auto-selected VesselAmberBottle500, got %q", w.pantryDraftMeta.VesselID)
	}

	// 2. User-picked sticker MUST NEVER be overwritten (even in overwrite mode!).
	w2, _ := newTestLookupWorkspace(nil)
	w2.OpenNewPantryDialog("")
	w2.SelectDraftVessel(labsticker.VesselErlenmeyer250)
	if !w2.pantryVesselUserPicked {
		t.Fatalf("expected pantryVesselUserPicked=true")
	}
	w2.pantryLookup.preview = &ReagentLookupPreview{
		Name:        "HeLa",
		ItemType:    "biosample",
		SampleKind:  "细胞株",
		StorageTemp: "-196°C",
		PackQty:     1,
		PackUnit:    "mL",
	}
	w2.pantryLookup.diffOpen = true
	w2.ApplyPantryLookup(true)
	if w2.pantryDraftMeta.VesselID != labsticker.VesselErlenmeyer250 {
		t.Fatalf("user-picked sticker was overwritten: got %q", w2.pantryDraftMeta.VesselID)
	}

	// 3. CustomStickerRel MUST NEVER be overwritten either!
	w3, _ := newTestLookupWorkspace(nil)
	w3.OpenNewPantryDialog("")
	w3.pantryDraftMeta.CustomStickerRel = "stickers/custom.png"
	w3.pantryDraftMeta.VesselID = labsticker.VesselPCRStrip
	w3.pantryVesselUserPicked = false
	w3.pantryLookup.preview = &ReagentLookupPreview{
		Name:           "DMSO",
		LightSensitive: true,
		PackQty:        500,
		PackUnit:       "mL",
	}
	w3.pantryLookup.diffOpen = true
	w3.ApplyPantryLookup(true)
	if w3.pantryDraftMeta.VesselID != labsticker.VesselPCRStrip {
		t.Fatalf("custom sticker item vessel was overwritten: got %q", w3.pantryDraftMeta.VesselID)
	}
}
