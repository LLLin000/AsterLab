package tools

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/modules/runs"
)

func TestPantryDesktopTwoRowHeaderHealthyState(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "i1", Name: "Taq 酶", Location: "-20°C 酶盒", Status: "unopened", Revision: 1},
		{ID: "i2", Name: "PBS 缓冲液", Location: "4°C 冷藏架", Status: "unopened", Revision: 1},
		{ID: "i3", Name: "TRIzol", Location: "4°C 冷藏架", Status: "unopened", Revision: 1},
	}
	w := newSprint25PantryTestWorkspace(t, items, map[string]PantryItemMeta{}, nil)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 800)
	tt.Frame()

	// Row 1 controls & concise labels
	for _, want := range []string{"试剂耗材", "动物房", "货架", "表格", "+ 盒", "+ 试剂"} {
		if !tt.HasText(want) {
			t.Fatalf("expected Row 1 label %q, texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("+ 收纳盒") || tt.HasText("+ 新建试剂") {
		t.Fatalf("expected old verbose desktop action labels to be replaced, texts=%v", tt.Texts())
	}
	// Verify Row 1 and Row 2 sit cleanly as 2 horizontal rows with zero vertical bloat
	tabRect, ok := tt.Find("试剂耗材")
	if !ok {
		t.Fatal("missing 试剂耗材 rect")
	}
	searchRect, ok := tt.Find("搜索名称、货号或孔位")
	if !ok {
		t.Fatal("missing desktop search rect")
	}
	addRect, ok := tt.Find("+ 试剂")
	if !ok {
		t.Fatal("missing + 试剂 rect")
	}
	if absDiff := searchRect.Y - tabRect.Y; absDiff > 16 || absDiff < -16 {
		t.Fatalf("expected search box aligned on Row 1 with domain tabs: tab=%+v search=%+v", tabRect, searchRect)
	}
	if absDiff := addRect.Y - tabRect.Y; absDiff > 16 || absDiff < -16 {
		t.Fatalf("expected + 试剂 aligned on Row 1 with domain tabs: tab=%+v add=%+v", tabRect, addRect)
	}
	if searchRect.W < 190 || searchRect.W > 245 {
		t.Fatalf("expected compact desktop search width ~200-240px, got %.1f", searchRect.W)
	}
	zoneRect, ok := tt.Find("全部")
	if !ok {
		t.Fatal("missing 全部 zone rect")
	}
	okRect, ok := tt.Find("库存均正常")
	if !ok {
		t.Fatal("missing 库存均正常 rect")
	}
	expRect, ok := tt.Find("↓ 导出")
	if !ok {
		t.Fatal("missing ↓ 导出 rect")
	}
	if absDiff := okRect.Y - zoneRect.Y; absDiff > 12 || absDiff < -12 {
		t.Fatalf("expected 库存均正常 aligned on Row 2 with zones: zone=%+v ok=%+v", zoneRect, okRect)
	}
	if absDiff := expRect.Y - zoneRect.Y; absDiff > 12 || absDiff < -12 {
		t.Fatalf("expected ↓ 导出 aligned on Row 2 with zones: zone=%+v exp=%+v", zoneRect, expRect)
	}
	if expRect.X <= okRect.X+okRect.W {
		t.Fatalf("expected ↓ 导出 to the right of 库存均正常: ok=%+v exp=%+v", okRect, expRect)
	}

	// Row 2: zero-count zones show no (0); healthy inventory shows 库存均正常 with no · 0 pills
	joined := strings.Join(tt.Texts(), " | ")
	if strings.Contains(joined, "(0)") {
		t.Fatalf("expected zero-count zones to never display (0), texts=%v", tt.Texts())
	}
	for _, forbidden := range []string{"低库存 · 0", "已耗尽 · 0", "临期/过期 · 0", "低库存 0", "已耗尽 0", "临期 0"} {
		if tt.HasText(forbidden) {
			t.Fatalf("expected healthy inventory to omit zero status pill %q, texts=%v", forbidden, tt.Texts())
		}
	}
	for _, want := range []string{"全部", "液氮", "-80°C", "-20°C", "4°C", "常温", "库存均正常", "↓ 导出"} {
		if !tt.HasText(want) {
			t.Fatalf("expected Row 2 text %q, texts=%v", want, tt.Texts())
		}
	}

	// Accessible label preserved on export button
	if _, ok := tt.Find("导出盘点/补货"); !ok {
		t.Fatalf("expected accessible label '导出盘点/补货' on export trigger, texts=%v", tt.Texts())
	}

	// Clicking 表格 switches to table view
	if err := tt.Click("台账表格"); err != nil {
		t.Fatalf("click 台账表格 failed: %v", err)
	}
	tt.Frame()
	if w.pantryViewTab != 1 {
		t.Fatalf("expected pantryViewTab=1 after clicking 表格, got %d", w.pantryViewTab)
	}

	// Clicking 动物房 switches domain and shows aligned Row 1 vivarium controls
	w.VivariumCages = []VivariumCage{
		{ID: "c1", CageCode: "C-01", Species: labsticker.AnimalMouseBlack, Strain: "C57BL/6J", MaleCount: 3, Status: "active"},
	}
	w.vivariumLoaded = true
	if err := tt.Click("动物房"); err != nil {
		t.Fatalf("click 动物房 failed: %v", err)
	}
	tt.Frame()
	if w.pantryDomainTab != 1 {
		t.Fatalf("expected pantryDomainTab=1, got %d", w.pantryDomainTab)
	}
	for _, want := range []string{"笼架", "台账", "连续称重", "+ 新建笼卡"} {
		if !tt.HasText(want) {
			t.Fatalf("expected aligned vivarium Row 1 control %q, texts=%v", want, tt.Texts())
		}
	}
}

func TestPantryDesktopTwoRowHeaderAnomalyPills(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "low", Name: "BSA", Location: "4°C 冷藏架", Status: "opened", Revision: 1},
		{ID: "exp", Name: "抗体 A", Location: "-20°C 酶盒", Status: "near_expiry", ExpiresOn: "2026-12-28", Revision: 1},
	}
	meta := map[string]PantryItemMeta{
		"low": {RemainingQty: 2, LowStockThreshold: 5, QtyUnit: "mL"},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, nil)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 800)
	tt.Frame()

	if tt.HasText("库存均正常") {
		t.Fatalf("expected '库存均正常' to be hidden when anomalies exist, texts=%v", tt.Texts())
	}
	if !tt.HasText("低库存 1") || !tt.HasText("临期 1") {
		t.Fatalf("expected anomaly pills '低库存 1' and '临期 1', texts=%v", tt.Texts())
	}
	if tt.HasText("已耗尽 0") {
		t.Fatalf("expected zero-count anomaly pill '已耗尽 0' to stay hidden, texts=%v", tt.Texts())
	}

	// Clicking anomaly pill filters and clicking again clears
	if err := tt.Click("低库存 1"); err != nil {
		t.Fatalf("click 低库存 1 failed: %v", err)
	}
	tt.Frame()
	if w.pantryStatusFilter != "low_stock" {
		t.Fatalf("expected pantryStatusFilter=low_stock, got %q", w.pantryStatusFilter)
	}
	if err := tt.Click("低库存 1"); err != nil {
		t.Fatalf("second click 低库存 1 failed: %v", err)
	}
	tt.Frame()
	if w.pantryStatusFilter != "" {
		t.Fatalf("expected pantryStatusFilter cleared, got %q", w.pantryStatusFilter)
	}
}
