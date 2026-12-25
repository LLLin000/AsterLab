package tools

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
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
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/modules/runs"
)

func TestSprint26DynamicLifecycleShelfAndTableAndExpiryFormat(t *testing.T) {
	asOf := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)

	expiredItem := runs.PantryItem{
		ID:        "exp-206",
		Name:      "Taq 高保真酶 (已过期)",
		Location:  "-20°C 酶盒",
		Status:    "unopened", // stale backend status!
		ExpiresOn: "2026-05-31",
		Revision:  1,
	}
	todayItem := runs.PantryItem{
		ID:        "exp-0",
		Name:      "T4 连接酶 (今日到期)",
		Location:  "-20°C 酶盒",
		Status:    "unopened", // stale backend status!
		ExpiresOn: "2026-12-23",
		Revision:  1,
	}
	nearItem := runs.PantryItem{
		ID:        "exp-10",
		Name:      "RNase Inhibitor (临期)",
		Location:  "-20°C 酶盒",
		Status:    "unopened", // stale backend status!
		ExpiresOn: "2027-01-02",
		Revision:  1,
	}
	okItem := runs.PantryItem{
		ID:        "ok-1",
		Name:      "PBS 缓冲液",
		Location:  "4°C 冷藏架",
		Status:    "unopened",
		ExpiresOn: "2028-06-30",
		Revision:  1,
	}

	stExp, badgeExp := toLabStickerStatus(expiredItem, PantryItemMeta{}, asOf)
	if stExp != labsticker.StatusExpired || badgeExp != "已过期" {
		t.Fatalf("206d-expired item: got (%q, %q), want (%q, %q)", stExp, badgeExp, labsticker.StatusExpired, "已过期")
	}
	expTxt, expTone := formatPantryExpiryDisplay(expiredItem, PantryItemMeta{}, asOf)
	if expTxt != "已过期 206d" || expTone != "danger" {
		t.Fatalf("206d-expired expiry display: got (%q, %q), want (%q, %q)", expTxt, expTone, "已过期 206d", "danger")
	}

	stToday, badgeToday := toLabStickerStatus(todayItem, PantryItemMeta{}, asOf)
	if stToday != labsticker.StatusNearExpiry || badgeToday != "今日到期" {
		t.Fatalf("0d-expiring item: got (%q, %q), want (%q, %q)", stToday, badgeToday, labsticker.StatusNearExpiry, "今日到期")
	}
	todayTxt, todayTone := formatPantryExpiryDisplay(todayItem, PantryItemMeta{}, asOf)
	if !strings.Contains(todayTxt, "12-23") || !strings.Contains(todayTxt, "今日到期") || todayTone != "warning" {
		t.Fatalf("0d-expiring expiry display: got (%q, %q), want contains '12-23' & '今日到期' with tone warning", todayTxt, todayTone)
	}

	stNear, badgeNear := toLabStickerStatus(nearItem, PantryItemMeta{}, asOf)
	if stNear != labsticker.StatusNearExpiry || badgeNear != "临期" {
		t.Fatalf("10d-remaining item: got (%q, %q), want (%q, %q)", stNear, badgeNear, labsticker.StatusNearExpiry, "临期")
	}
	nearTxt, nearTone := formatPantryExpiryDisplay(nearItem, PantryItemMeta{}, asOf)
	if nearTxt != "01-02 · 剩10d" || nearTone != "warning" {
		t.Fatalf("10d-remaining expiry display: got (%q, %q), want (%q, %q)", nearTxt, nearTone, "01-02 · 剩10d", "warning")
	}

	// Verify desktop shelf, table, and cryo box interior reflect dynamic lifecycle status.
	items := []runs.PantryItem{expiredItem, todayItem, nearItem, okItem}
	meta := map[string]PantryItemMeta{
		"exp-206": {BoxID: "box-1", BoxSlot: "A1"},
		"ok-1":    {BoxID: "box-1", BoxSlot: "A2"},
	}
	boxes := []PantryBox{
		{ID: "box-1", Name: "酶冻存盒 #1", Kind: BoxCryo9x9, ZoneKey: "-20", Rows: 5, Cols: 5},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, boxes)
	w.pantryViewTab = 1 // Table view

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 720)
	tt.Frame()

	// Unboxed today-expiring & 10d-near items must show dynamic status in table (NOT "未开封").
	if !tt.HasText("今日到期") {
		t.Fatalf("expected table to display '今日到期', texts=%v", tt.Texts())
	}
	if !tt.HasText("01-02 · 剩10d") {
		t.Fatalf("expected table to display '01-02 · 剩10d', texts=%v", tt.Texts())
	}
	if !tt.HasText("已过期") {
		t.Fatalf("expected table to display '已过期', texts=%v", tt.Texts())
	}

	// Switch to box interior and verify default 按效期 mode + toggle to 按品目.
	w.OpenPantryBox("box-1", "A1")
	w.Invalidate()
	tt.Frame()
	if w.boxColorByCategory {
		t.Fatalf("expected cryo box default color mode to be 按效期 (boxColorByCategory=false)")
	}
	if !tt.HasText("按效期") || !tt.HasText("按品目") {
		t.Fatalf("expected cryo box toolbar to render 按效期 | 按品目 toggle, texts=%v", tt.Texts())
	}
	if !tt.HasText("正常") || !tt.HasText("已过期") {
		t.Fatalf("expected cryo box legend in 按效期 mode to show 正常 and 已过期, texts=%v", tt.Texts())
	}
	if err := tt.Click("按品目"); err != nil {
		t.Fatalf("click 按品目 toggle: %v", err)
	}
	tt.Frame()
	if !w.boxColorByCategory {
		t.Fatalf("expected boxColorByCategory=true after clicking 按品目")
	}
}

func TestSprint26DirtyDialogEscGuardAndCalendarFirst(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "r1", Name: "DMEM 高糖培养基", Location: "4°C 冷藏架", PurchasedOn: "2026-10-01", ExpiresOn: "2027-10-01", Status: "unopened", Revision: 1},
	}
	w := newSprint25PantryTestWorkspace(t, items, nil, nil)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 800)
	tt.Frame()

	w.OpenPantryDetail(items[0])
	tt.Frame()
	if !w.PantryDialogOpen {
		t.Fatalf("expected dialog open")
	}

	// Make form dirty.
	w.PantryName = "DMEM 高糖培养基 (修改)"
	if !w.IsPantryFormDirty() {
		t.Fatalf("expected form to be dirty after editing PantryName")
	}

	// Open inline calendar first.
	w.pantryDateOpen = map[string]bool{"pantry-purchased-date": true}
	w.Invalidate()
	tt.Frame()

	// 1st Escape: closes ONLY the inline calendar, keeps dialog open, does NOT show dirty guard yet.
	tt.KeyPress(0, ui.KeyEscape)
	tt.Frame()
	if w.hasOpenPantryDateCalendar() {
		t.Fatalf("expected 1st Escape to close open inline calendar")
	}
	if !w.PantryDialogOpen {
		t.Fatalf("expected dialog to stay open after 1st Escape closed inline calendar")
	}
	if w.pantryDirtyConfirmOpen {
		t.Fatalf("did not expect dirty confirm guard when closing inline calendar first")
	}

	// 2nd Escape while dirty: keeps dialog open AND activates dirty-confirm guard.
	tt.KeyPress(0, ui.KeyEscape)
	tt.Frame()
	if !w.PantryDialogOpen {
		t.Fatalf("Esc on dirty dialog must NOT close dialog")
	}
	if !w.pantryDirtyConfirmOpen || !tt.HasText("表单有未保存修改，确定放弃吗？") {
		t.Fatalf("expected dirty guard bar after Esc on dirty form, open=%v texts=%v", w.pantryDirtyConfirmOpen, tt.Texts())
	}

	// Click "继续编辑" keeps dialog open and hides guard.
	if err := tt.Click("继续编辑"); err != nil {
		t.Fatalf("click 继续编辑: %v", err)
	}
	tt.Frame()
	if !w.PantryDialogOpen || w.pantryDirtyConfirmOpen {
		t.Fatalf("expected dialog open and guard dismissed after 继续编辑")
	}

	// Esc again + "放弃修改" cleanly closes dialog.
	tt.KeyPress(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click("放弃修改"); err != nil {
		t.Fatalf("click 放弃修改: %v", err)
	}
	tt.Frame()
	if w.PantryDialogOpen {
		t.Fatalf("expected dialog closed after clicking 放弃修改")
	}
}

func TestSprint26BatchMovePanelAndBatchDepleteAndBoxDimFocus(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "r1", Name: "TBST 洗膜缓冲液", Location: "4°C 冷藏架", Status: "unopened", Revision: 1},
		{ID: "r2", Name: "DPBS 无钙镁", Location: "4°C 冷藏架", Status: "unopened", Revision: 1},
	}
	meta := map[string]PantryItemMeta{
		"r1": {RemainingQty: 500, QtyUnit: "mL"},
		"r2": {RemainingQty: 250, QtyUnit: "mL"},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, nil)
	w.pantryViewTab = 1 // Table view

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 720)
	tt.Frame()

	// Click row checkbox button directly (no per-row ui.Watch jitter).
	if err := tt.Click("选择 TBST 洗膜缓冲液"); err != nil {
		t.Fatalf("click row checkbox: %v", err)
	}
	tt.Frame()
	if w.SelectedPantryCount() != 1 {
		t.Fatalf("expected 1 selected item, got %d", w.SelectedPantryCount())
	}
	if !tt.HasText("已选 1 项") {
		t.Fatalf("expected selection bar '已选 1 项', texts=%v", tt.Texts())
	}

	// Click 批量改温区/位置 to toggle pantry-batch-move-panel.
	if err := tt.Click("批量改温区/位置"); err != nil {
		t.Fatalf("click 批量改温区/位置: %v", err)
	}
	tt.Frame()
	if !w.pantryBatchMoveOpen || !tt.HasText("应用迁移") {
		t.Fatalf("expected pantry-batch-move-panel open with '应用迁移', open=%v texts=%v", w.pantryBatchMoveOpen, tt.Texts())
	}

	// Click 批量标耗尽 and verify item marked exhausted & qty clamped to 0.
	if err := tt.Click("批量标耗尽"); err != nil {
		t.Fatalf("click 批量标耗尽: %v", err)
	}
	tt.Frame()
	it1, _ := findPantryItemByID(w.Pantry.Items, "r1")
	if !it1.Exhausted {
		t.Fatalf("expected r1 marked Exhausted=true after 批量标耗尽")
	}
	if m1 := w.PantryMeta["r1"]; m1.RemainingQty != 0 || len(m1.StockLedger) == 0 || m1.StockLedger[len(m1.StockLedger)-1].Kind != reagent.TxDiscard {
		t.Fatalf("expected r1 remaining=0 and TxDiscard logged, got %+v", m1)
	}

	// Open new box dialog and verify box-draft-rows / box-draft-cols signals update cleanly.
	w.OpenNewBoxDialog("-80")
	tt.Frame()
	rowsSig := w.pool().String("box-draft-rows", &w.boxDraftRowsStr)
	colsSig := w.pool().String("box-draft-cols", &w.boxDraftColsStr)
	rowsSig.Set("5")
	colsSig.Set("5")
	tt.Frame()
	if w.boxDraftRowsStr != "5" || w.boxDraftColsStr != "5" {
		t.Fatalf("expected 5x5 draft dims, got %q x %q", w.boxDraftRowsStr, w.boxDraftColsStr)
	}
}

func TestSprint26QuickDispenseHonestLedger(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "enz-1", Name: "BsaI 内切酶", Location: "-20°C 酶盒", Status: "opened", Revision: 1},
	}
	meta := map[string]PantryItemMeta{
		"enz-1": {RemainingQty: 3, QtyUnit: "μL"},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, nil)

	if err := w.QuickDispensePantryItem("enz-1", -5, "μL", "林博士"); err != nil {
		t.Fatalf("QuickDispensePantryItem: %v", err)
	}
	m := w.PantryMeta["enz-1"]
	if m.RemainingQty != 0 {
		t.Fatalf("expected remaining clamped to 0, got %v", m.RemainingQty)
	}
	if len(m.StockLedger) != 1 {
		t.Fatalf("expected 1 ledger tx, got %d", len(m.StockLedger))
	}
	tx := m.StockLedger[0]
	if tx.Delta != -3 {
		t.Fatalf("expected honest actual delta -3, got %v", tx.Delta)
	}
	if !strings.Contains(tx.Note, "快捷领用 3 μL（请求 5 μL，按实扣清）") {
		t.Fatalf("unexpected honest ledger note: %q", tx.Note)
	}

	// Custom dispense clamping path.
	w.OpenPantryDetail(items[0])
	w.pantryDraftMeta.RemainingQty = 2
	w.pantryDraftMeta.QtyUnit = "μL"
	w.pantryDispenseStr = "5"
	w.pantryDispenseUnit = "μL"
	if err := w.ApplyCustomPantryDispense(); err != nil {
		t.Fatalf("ApplyCustomPantryDispense: %v", err)
	}
	last := w.pantryDraftMeta.StockLedger[len(w.pantryDraftMeta.StockLedger)-1]
	if w.pantryDraftMeta.RemainingQty != 0 || last.Delta != -2 || !strings.Contains(last.Note, "按实扣清") {
		t.Fatalf("expected custom dispense clamped to 0 with delta -2, got rem=%v tx=%+v", w.pantryDraftMeta.RemainingQty, last)
	}
}

func TestSprint26CSVFormulaDefenseRestockSheetNameAndLabelJSONExport(t *testing.T) {
	// 1. CSV Formula Injection Defense (CWE-1236) while keeping numeric values intact.
	rows := []PantryExportRow{
		{
			ID:           "=SUM(1,2)",
			LabelCode:    "@LOT",
			Name:         "+CMD",
			CatalogNo:    "-abc",
			Notes:        "\tTAB",
			RemainingQty: 3.5,
			DaysRemaining: func() *int {
				d := -1
				return &d
			}(),
		},
	}
	csvBytes := BuildPantryCSV(rows)
	trimmed := bytes.TrimPrefix(csvBytes, []byte{0xEF, 0xBB, 0xBF})
	recs, err := csv.NewReader(bytes.NewReader(trimmed)).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(recs) != 2 {
		t.Fatalf("expected 2 CSV rows, got %d", len(recs))
	}
	r := recs[1]
	if r[0] != "'=SUM(1,2)" || r[1] != "'@LOT" || r[2] != "'+CMD" || r[4] != "'-abc" || r[22] != "'\tTAB" {
		t.Fatalf("CSV formula prefixes not neutralized: id=%q label=%q name=%q cat=%q notes=%q", r[0], r[1], r[2], r[4], r[22])
	}
	if r[11] != "3.5" || r[18] != "-1" {
		t.Fatalf("numeric CSV cells must stay untouched: qty=%q daysRem=%q", r[11], r[18])
	}

	// 2. Honest XLSX Sheet 1 name for ExportRestock + empty restock sheet note.
	healthyItems := []runs.PantryItem{
		{ID: "ok-1", Name: "健康缓冲液", Location: "4°C 冷藏架", Status: "unopened", ExpiresOn: "2029-01-01", Revision: 1},
	}
	w := newSprint25PantryTestWorkspace(t, healthyItems, nil, nil)
	exportDir := t.TempDir()
	w.PantryExportDir = exportDir
	w.Callbacks.ExportPantry = func() (runs.PantryLabels, error) {
		return runs.PantryLabels{
			SchemaVersion: 1,
			Labels: []runs.PantryLabel{
				{PantryItemID: "ok-1", LabelCode: "PN-001", Name: "健康缓冲液"},
			},
		}, nil
	}

	fname, xData, savedXLSX, _, err := w.ExportPantryData(ExportRestock, "xlsx", false)
	if err != nil {
		t.Fatalf("ExportRestock xlsx: %v", err)
	}
	if fname != "restock_20261223.xlsx" || savedXLSX == "" {
		t.Fatalf("unexpected restock xlsx result: fname=%q saved=%q", fname, savedXLSX)
	}
	zr, err := zip.NewReader(bytes.NewReader(xData), int64(len(xData)))
	if err != nil {
		t.Fatalf("invalid xlsx zip: %v", err)
	}
	readZipEntry := func(entry string) string {
		for _, f := range zr.File {
			if f.Name == entry {
				rc, _ := f.Open()
				defer rc.Close()
				b, _ := io.ReadAll(rc)
				return string(b)
			}
		}
		t.Fatalf("missing entry %q", entry)
		return ""
	}
	wb := readZipEntry("xl/workbook.xml")
	if !strings.Contains(wb, `name="采购补货与临期"`) || strings.Contains(wb, `name="全库盘点"`) {
		t.Fatalf("restock XLSX Sheet 1 must be named '采购补货与临期' (NOT '全库盘点'), got: %s", wb)
	}
	s2 := readZipEntry("xl/worksheets/sheet2.xml")
	if !strings.Contains(s2, "当前暂无需要采购补货的条目") {
		t.Fatalf("expected empty note row on sheet2 when restock has 0 items, got: %s", s2)
	}

	// 3. ExportPantryLabels writes real labels_YYYYMMDD.json file.
	w.ExportPantryLabels()
	labelPath := filepath.Join(exportDir, "labels_20261223.json")
	info, statErr := os.Stat(labelPath)
	if statErr != nil || info.Size() == 0 {
		t.Fatalf("expected real JSON file at %s, info=%v err=%v status=%q", labelPath, info, statErr, w.Status)
	}
	if !strings.Contains(w.Status, labelPath) {
		t.Fatalf("expected status banner to contain saved label path %q, got %q", labelPath, w.Status)
	}
}

func TestSprint26HarvestLabelContradictoryDatesAndMobileSegHeightAndTopStatus(t *testing.T) {
	harvItem := runs.PantryItem{
		ID:          "harv-liver-01",
		Name:        "小鼠肝脏组织管",
		Location:    "-80°C",
		PurchasedOn: "2026-12-20",
		ExpiresOn:   "2026-12-01",
		Status:      "unopened",
		Revision:    1,
	}
	harvMeta := map[string]PantryItemMeta{
		"harv-liver-01": {Notes: "@trace cage-01", ExpiresOn: "2026-12-01"},
	}
	w := newSprint25PantryTestWorkspace(t, []runs.PantryItem{harvItem}, harvMeta, nil)
	w.Status = "已导出测试文件至 /tmp/test.csv"

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 720)
	tt.Frame()

	// Transient status notice must route to floating Toast (cleared from w.Status, no inline top banner pushing Pantry down).
	if w.Status != "" {
		t.Fatalf("expected transient w.Status to be promoted to floating toast and cleared, got %q", w.Status)
	}
	if stRect, ok := tt.Find("已导出测试文件至 /tmp/test.csv"); ok && stRect.Y <= 80 {
		t.Fatalf("expected no inline top status banner pushing Pantry layout down, got rect=%+v", stRect)
	}

	// Harvest tube detail shows "取材日期" instead of "购入日期" + contradictory date warning.
	w.OpenPantryDetail(harvItem)
	tt.Frame()
	if !tt.HasText("取材日期") {
		t.Fatalf("expected harvested tissue tube date label '取材日期', texts=%v", tt.Texts())
	}
	if !tt.HasText("购入日期晚于到期日，请核对") {
		t.Fatalf("expected contradictory date warning '购入日期晚于到期日，请核对', texts=%v", tt.Texts())
	}

	// Mobile segmented control height >= 44px.
	w.ForceClosePantryDialog()
	tm := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 390, 844)
	tm.Frame()
	for _, lbl := range []string{"试剂耗材", "动物房"} {
		r, ok := tm.Find(lbl)
		if !ok || r.H < 44 {
			t.Fatalf("expected mobile segmented tab %q height >= 44px, ok=%v rect=%+v", lbl, ok, r)
		}
	}
}
