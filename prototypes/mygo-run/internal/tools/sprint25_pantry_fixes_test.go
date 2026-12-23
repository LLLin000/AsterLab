package tools

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/modules/runs"
)

func newSprint25PantryTestWorkspace(t *testing.T, items []runs.PantryItem, meta map[string]PantryItemMeta, boxes []PantryBox) *Workspace {
	t.Helper()
	if meta == nil {
		meta = map[string]PantryItemMeta{}
	}
	nextID := 100
	w := New(Callbacks{
		ListPantry: func() (runs.PantryLedger, error) {
			return runs.PantryLedger{
				AsOf:           "2026-12-23",
				NearExpiryDays: 30,
				Items:          append([]runs.PantryItem(nil), items...),
			}, nil
		},
		UpsertPantry: func(in runs.PantryUpsert) (runs.PantryItem, error) {
			if in.ID != "" {
				for i := range items {
					if items[i].ID == in.ID {
						items[i].Name = in.Name
						items[i].Location = in.Location
						items[i].PurchasedOn = in.PurchasedOn
						items[i].OpenedOn = in.OpenedOn
						items[i].ShelfLifeDays = in.ShelfLifeDays
						items[i].OpenedShelfLifeDays = in.OpenedShelfLifeDays
						items[i].Exhausted = in.Exhausted
						items[i].Revision++
						return items[i], nil
					}
				}
			}
			nextID++
			ni := runs.PantryItem{
				ID:                  fmt.Sprintf("p-%d", nextID),
				LabelCode:           fmt.Sprintf("PN-%03d", nextID-100),
				Name:                in.Name,
				Location:            in.Location,
				PurchasedOn:         in.PurchasedOn,
				OpenedOn:            in.OpenedOn,
				ShelfLifeDays:       in.ShelfLifeDays,
				OpenedShelfLifeDays: in.OpenedShelfLifeDays,
				Exhausted:           in.Exhausted,
				Status:              "unopened",
				Revision:            1,
			}
			items = append(items, ni)
			return ni, nil
		},
		LoadPantryMeta: func() (map[string]PantryItemMeta, error) {
			out := map[string]PantryItemMeta{}
			for k, v := range meta {
				out[k] = clonePantryMeta(v)
			}
			return out, nil
		},
		SavePantryMeta: func(m map[string]PantryItemMeta) error {
			next := map[string]PantryItemMeta{}
			for k, v := range m {
				next[k] = clonePantryMeta(v)
			}
			meta = next
			return nil
		},
		LoadPantryBoxes: func() ([]PantryBox, error) {
			return append([]PantryBox(nil), boxes...), nil
		},
		SavePantryBoxes: func(b []PantryBox) error {
			boxes = append([]PantryBox(nil), b...)
			return nil
		},
	})
	return w
}

func TestSprint25PantryTableNoCheckboxClipAndRowHeight(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "r1", Name: "TBST 洗膜缓冲液 (1×)", Location: "-20°C 冰箱", Status: "opened", OpenedOn: "2026-12-01", OpenedShelfLifeDays: uint32Ptr(30), ExpiresOn: "2027-01-15", Revision: 1},
		{ID: "r2", Name: "DH5α 化学感受态细胞", Location: "-80°C", Status: "unopened", Revision: 1},
	}
	meta := map[string]PantryItemMeta{
		"r1": {CatalogNo: "自配配方", LotNo: "2612-A", RemainingQty: 400, QtyUnit: "mL", LowStockThreshold: 50},
		"r2": {CatalogNo: "Vazyme C502-02", RemainingQty: 10, QtyUnit: "支"},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, nil)
	w.pantryViewTab = 1 // desktop table view

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 720)
	tt.Frame()

	// Checkbox must NOT render visible "选择 ..." label text that clips into a broken glyph:
	// accessibility .Label() stays present, and the rendered checkbox bounds stay compact (<= 32px wide).
	cbRect, ok := tt.Find("选择 TBST 洗膜缓冲液 (1×)")
	if !ok {
		t.Fatalf("expected accessible checkbox label '选择 TBST 洗膜缓冲液 (1×)' in table")
	}
	if cbRect.W > 32 {
		t.Fatalf("desktop pantry table checkbox appears to render visible label text (width=%.1f > 32px)", cbRect.W)
	}
	// Verify no rendered child equals the broken clipped "j" glyph.
	for _, txt := range tt.Texts() {
		if strings.TrimSpace(txt) == "j" {
			t.Fatalf("found broken clipped checkbox glyph 'j' in table texts: %v", tt.Texts())
		}
	}

	// Row height must be >= 44px (48px target) so 2-line title + subline never overlap.
	r1, ok1 := tt.Find("查看 TBST 洗膜缓冲液 (1×) 详情")
	r2, ok2 := tt.Find("查看 DH5α 化学感受态细胞 详情")
	if !ok1 || !ok2 {
		t.Fatalf("expected both table row open buttons, ok1=%v ok2=%v", ok1, ok2)
	}
	if r1.H < 44 {
		t.Fatalf("expected table row height >= 44px, got %.1f", r1.H)
	}
	if r2.Y < r1.Y+r1.H-1 {
		t.Fatalf("table rows overlap vertically: row1=(y=%.1f,h=%.1f) row2=(y=%.1f)", r1.Y, r1.H, r2.Y)
	}

	// Selecting a row pins the dark floating batch bar inside the visible viewport.
	w.TogglePantrySelection("r1")
	w.Invalidate()
	tt.Frame()
	if !tt.HasText("已选 1 项") {
		t.Fatalf("expected floating selection bar showing '已选 1 项', texts=%v", tt.Texts())
	}
	bar, ok := tt.Find("已选 1 项")
	if !ok {
		t.Fatalf("could not locate '已选 1 项' inside viewport")
	}
	if bar.Y+bar.H > 720 {
		t.Fatalf("floating selection bar scrolled off viewport bottom: bar=(y=%.1f,h=%.1f) viewportH=720", bar.Y, bar.H)
	}
}

func TestSprint25PantrySaveAndContinueNoCrossWriteAndZoneDetach(t *testing.T) {
	boxes := []PantryBox{
		{ID: "box-20", Name: "-20°C 酶冻存盒", Kind: BoxCryo9x9, ZoneKey: "-20", Rows: 9, Cols: 9},
	}
	w := newSprint25PantryTestWorkspace(t, nil, nil, boxes)

	// Item #1: started inside -20°C box, with unit "g", notes, catalog, lot, and +5 stock ledger tx.
	w.OpenNewPantryDialogInBox(boxes[0], "A1")
	w.PantryName = "海藻酸钠"
	w.pantryDraftMeta.CatalogNo = "Sigma A2033"
	w.pantryDraftMeta.LotNo = "LOT-ALG-1"
	w.pantryDraftMeta.QtyUnit = "g"
	w.pantryDraftMeta.Notes = "海藻酸钠备注"
	reagent.ApplyTransaction(&w.pantryDraftMeta.RemainingQty, &w.pantryDraftMeta.StockLedger, reagent.StockTx{
		Kind: reagent.TxIn, Delta: 5, Unit: "g", Note: "采购入库",
	})

	if !w.SavePantryDetailAndContinue() {
		t.Fatalf("SavePantryDetailAndContinue item #1 failed: %s", w.pantryDialogErr)
	}
	if len(w.Pantry.Items) != 1 {
		t.Fatalf("expected 1 saved item after first SavePantryDetailAndContinue, got %d", len(w.Pantry.Items))
	}
	first := w.Pantry.Items[0]

	// After SavePantryDetailAndContinue, PantryID and all draft fields MUST be cleanly reset
	// and previous cryo box MUST NOT stay locked!
	if w.PantryID != "" {
		t.Fatalf("expected PantryID cleared to '', got %q", w.PantryID)
	}
	if w.PantryName != "" || w.pantryDraftMeta.CatalogNo != "" || w.pantryDraftMeta.LotNo != "" || w.pantryDraftMeta.Notes != "" {
		t.Fatalf("draft identity fields leaked: name=%q cat=%q lot=%q notes=%q", w.PantryName, w.pantryDraftMeta.CatalogNo, w.pantryDraftMeta.LotNo, w.pantryDraftMeta.Notes)
	}
	if len(w.pantryDraftMeta.StockLedger) != 0 || w.pantryDraftMeta.RemainingQty != 0 {
		t.Fatalf("draft ledger/qty leaked: ledger=%d rem=%v", len(w.pantryDraftMeta.StockLedger), w.pantryDraftMeta.RemainingQty)
	}
	if w.pantryDraftMeta.QtyUnit != "mL" {
		t.Fatalf("expected draft QtyUnit reset to 'mL', got %q", w.pantryDraftMeta.QtyUnit)
	}
	if w.pantryDraftMeta.BoxID != "" || w.pantryDraftMeta.BoxSlot != "" {
		t.Fatalf("expected previous cryo box detached after SavePantryDetailAndContinue, got box=%q slot=%q", w.pantryDraftMeta.BoxID, w.pantryDraftMeta.BoxSlot)
	}

	// Switch zone to 4°C and save item #2: must create a distinct second item without merging.
	w.SetPantryDraftZone("4C")
	w.PantryName = "无水 DMSO"
	w.pantryDraftMeta.QtyUnit = "mL"
	w.pantryDraftMeta.RemainingQty = 250
	if !w.SavePantryDetail() {
		t.Fatalf("SavePantryDetail item #2 failed: %s", w.pantryDialogErr)
	}
	if len(w.Pantry.Items) != 2 {
		t.Fatalf("expected 2 distinct items, got %d (%+v)", len(w.Pantry.Items), w.Pantry.Items)
	}
	second := w.Pantry.Items[1]
	if first.ID == second.ID {
		t.Fatalf("item #2 overwrote item #1 ID %q", first.ID)
	}
	m1 := w.MetaForPantryItem(first)
	m2 := w.MetaForPantryItem(second)
	if m1.QtyUnit != "g" || m1.Notes != "海藻酸钠备注" || len(m1.StockLedger) != 1 || m1.BoxID != "box-20" {
		t.Fatalf("item #1 metadata corrupted: %+v", m1)
	}
	if m2.QtyUnit != "mL" || m2.Notes != "" || len(m2.StockLedger) != 0 || m2.BoxID != "" {
		t.Fatalf("item #2 metadata cross-written: %+v", m2)
	}

	// Switching zone while inside an open cryo box must cleanly detach BoxID/BoxSlot.
	w.OpenNewPantryDialogInBox(boxes[0], "B2")
	if w.pantryDraftMeta.BoxID != "box-20" {
		t.Fatalf("expected prebound box-20, got %q", w.pantryDraftMeta.BoxID)
	}
	w.SetPantryDraftZone("4C")
	if w.pantryDraftMeta.BoxID != "" || w.pantryDraftMeta.BoxSlot != "" {
		t.Fatalf("switching zone to 4C must detach -20C box, got box=%q slot=%q", w.pantryDraftMeta.BoxID, w.pantryDraftMeta.BoxSlot)
	}
	if !strings.Contains(w.PantryLocation, "4°C") {
		t.Fatalf("expected 4°C location after switching zone, got %q", w.PantryLocation)
	}
}

func TestSprint25PantryDirectEXPBidirectionalSync(t *testing.T) {
	w := newSprint25PantryTestWorkspace(t, nil, nil, nil)
	w.OpenNewPantryDialog("4°C 冷藏架")
	w.PantryName = "FBS 胎牛血清"
	w.PantryPurchasedOn = "2026-12-01"

	// 1. Direct EXP -> computes shelf life days relative to PurchasedOn.
	w.pantryExpiresOn = "2027-06-30"
	w.SyncPantryShelfLifeFromExpiresOn()
	if w.PantryShelfLifeDays != "211" {
		t.Fatalf("expected 211 days from 2026-12-01 to 2027-06-30, got %q", w.PantryShelfLifeDays)
	}
	if !w.IsPantryFormDirty() {
		t.Fatal("expected setting direct EXP date to mark form dirty")
	}

	// 2. Shelf life days -> updates direct EXP preview.
	w.PantryShelfLifeDays = "365"
	w.SyncPantryExpiresOnFromShelfLife()
	if w.pantryExpiresOn != "2027-12-01" {
		t.Fatalf("expected EXP=2027-12-01 for 365 days after 2026-12-01, got %q", w.pantryExpiresOn)
	}

	// 3. Persist and reload: explicit EXP survives cleanly.
	if !w.SavePantryDetail() {
		t.Fatalf("SavePantryDetail failed: %s", w.pantryDialogErr)
	}
	savedItem := w.Pantry.Items[0]
	savedMeta := w.MetaForPantryItem(savedItem)
	if savedMeta.ExpiresOn != "2027-12-01" {
		t.Fatalf("expected persisted meta.ExpiresOn=2027-12-01, got %q", savedMeta.ExpiresOn)
	}
	lc := pantryEffectiveLifecycle(savedItem, savedMeta, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC))
	if lc.ExpiresOn != "2027-12-01" {
		t.Fatalf("expected effective lifecycle ExpiresOn=2027-12-01, got %q", lc.ExpiresOn)
	}
}

func TestSprint25PantryFourSheetXLSXAndRealFileSave(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "ln2", LabelCode: "C-01", Name: "HEK293T 种子管", Location: "-196°C 液氮", Status: "unopened", ExpiresOn: "2029-01-01", Revision: 1},
		{ID: "low", LabelCode: "R-01", Name: "p-AKT 一抗", Location: "-20°C 酶盒", Status: "opened", OpenedOn: "2026-12-10", OpenedShelfLifeDays: uint32Ptr(14), Revision: 1},
		{ID: "exp", LabelCode: "R-02", Name: "FBS 血清", Location: "4°C 冷藏架", Status: "expired", ExpiresOn: "2026-12-15", Revision: 1},
		{ID: "dep", LabelCode: "R-03", Name: "Taq 酶", Location: "-80°C 超低温", Status: "exhausted", Exhausted: true, Revision: 1},
		{ID: "rt", LabelCode: "R-04", Name: "无水乙醇", Location: "常温避光", Status: "unopened", ExpiresOn: "2028-06-01", Revision: 1},
	}
	meta := map[string]PantryItemMeta{
		"ln2": {RemainingQty: 8, QtyUnit: "管"},
		"low": {RemainingQty: 10, QtyUnit: "μL", LowStockThreshold: 20},
		"exp": {RemainingQty: 40, QtyUnit: "mL", LowStockThreshold: 100},
		"dep": {RemainingQty: 0, QtyUnit: "μL", LowStockThreshold: 10},
		"rt":  {RemainingQty: 500, QtyUnit: "mL", LowStockThreshold: 100},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, nil)
	exportDir := filepath.Join(t.TempDir(), "nested-export")
	w.PantryExportDir = exportDir

	name, data, savedPath, count, err := w.ExportPantryData(ExportInventory, "xlsx", false)
	if err != nil {
		t.Fatalf("ExportPantryData xlsx: %v", err)
	}
	if name != "inventory_20261223.xlsx" || count != 5 {
		t.Fatalf("unexpected export meta: name=%q count=%d", name, count)
	}
	info, statErr := os.Stat(savedPath)
	if statErr != nil || info.Size() == 0 {
		t.Fatalf("expected non-empty saved xlsx at %s, info=%v err=%v", savedPath, info, statErr)
	}
	if !strings.Contains(w.Status, savedPath) {
		t.Fatalf("expected status banner to include savedPath %q, got %q", savedPath, w.Status)
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("invalid xlsx zip: %v", err)
	}
	readEntry := func(entry string) string {
		t.Helper()
		for _, f := range zr.File {
			if f.Name == entry {
				rc, oErr := f.Open()
				if oErr != nil {
					t.Fatalf("open %s: %v", entry, oErr)
				}
				defer rc.Close()
				b, _ := io.ReadAll(rc)
				return string(b)
			}
		}
		t.Fatalf("missing xlsx entry %q", entry)
		return ""
	}

	wb := readEntry("xl/workbook.xml")
	for _, sheetTitle := range []string{"全库盘点", "采购补货", "临期与过期", "温区汇总"} {
		if !strings.Contains(wb, sheetTitle) {
			t.Fatalf("workbook.xml missing sheet %q: %s", sheetTitle, wb)
		}
	}
	sheet1 := readEntry("xl/worksheets/sheet1.xml")
	if !strings.Contains(sheet1, "HEK293T 种子管") || !strings.Contains(sheet1, "无水乙醇") {
		t.Fatalf("sheet1 全库盘点 missing inventory items")
	}
	sheet2 := readEntry("xl/worksheets/sheet2.xml")
	if !strings.Contains(sheet2, "p-AKT 一抗") || !strings.Contains(sheet2, "Taq 酶") || strings.Contains(sheet2, "无水乙醇") {
		t.Fatalf("sheet2 采购补货 did not filter to low-stock/depleted items")
	}
	sheet3 := readEntry("xl/worksheets/sheet3.xml")
	if !strings.Contains(sheet3, "p-AKT 一抗") || !strings.Contains(sheet3, "FBS 血清") || !strings.Contains(sheet3, "14") || strings.Contains(sheet3, "无水乙醇") {
		t.Fatalf("sheet3 临期与过期 missing expected expiry rows / OpenedShelfLifeDays")
	}
	sheet4 := readEntry("xl/worksheets/sheet4.xml")
	for _, zone := range []string{"-196°C", "-80°C", "-20°C", "4°C", "RT", "合计"} {
		if !strings.Contains(sheet4, zone) {
			t.Fatalf("sheet4 温区汇总 missing zone %q", zone)
		}
	}
}

func TestSprint25PantryMobileDedupAndTouchTargetsAndBatchCryo(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "p-ab", Name: "兔抗-VEGFA 一抗", Location: "-80°C", Status: "opened", Revision: 1},
		{ID: "p-taq", Name: "SYBR Green 预混液", Location: "-20°C 酶盒", Status: "near_expiry", ExpiresOn: "2026-12-28", Revision: 1},
		{ID: "p-loose", Name: "HUVEC 细胞管", Location: "-80°C", Status: "unopened", Revision: 1},
	}
	meta := map[string]PantryItemMeta{
		"p-ab": {BoxID: "box-cryo", BoxSlot: "C2"},
	}
	boxes := []PantryBox{
		{ID: "box-cryo", Name: "抗体冻存盒 #1", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, boxes)
	tt := ui.NewTester(func() {
		ViewPantry(w)
	}, 390, 844)
	tt.Frame()

	// Deduplicated: "临期 (1)" exists, duplicate "临期/过期 · 1" must NOT appear on mobile!
	if !tt.HasText("临期 (1)") {
		t.Fatalf("expected single mobile '临期 (1)' chip, texts=%v", tt.Texts())
	}
	if tt.HasText("临期/过期 · 1") {
		t.Fatalf("duplicate mobile pill '临期/过期 · 1' must be removed, texts=%v", tt.Texts())
	}
	// Touch height >= 44px for mobile filter chips.
	if r, ok := tt.Find("全部 (3)"); !ok || r.H < 44 {
		t.Fatalf("expected mobile filter chip height >= 44px, ok=%v rect=%+v", ok, r)
	}

	// Open mobile 9x9 cryo box sheet, select empty E5, verify 1管/3管/6管 batch presets exist.
	if err := tt.Click("打开盒子 抗体冻存盒 #1"); err != nil {
		t.Fatalf("open mobile cryo box: %v", err)
	}
	settleMobileSheet(tt)
	if err := tt.Click("孔位 E5"); err != nil {
		t.Fatalf("click E5: %v", err)
	}
	tt.Frame()
	for _, lbl := range []string{"1管", "3管", "6管"} {
		if _, ok := tt.Find(lbl); !ok {
			t.Fatalf("expected mobile cryo batch preset %q, texts=%v", lbl, tt.Texts())
		}
	}
	if err := tt.Click("3管"); err != nil {
		t.Fatalf("click 3管: %v", err)
	}
	tt.Frame()
	if !tt.HasText("E5–E7") {
		t.Fatalf("expected preview 'E5–E7' for 3管 at E5, texts=%v", tt.Texts())
	}
}
