package tools

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/modules/runs"
)

const sprint5ShotsDir = `C:\Users\Lin\.gemini\antigravity-cli\brain\042e8fc5-a5d2-4389-90fc-0ae4530de957\sprint5-shots`

func saveSprint5PNG(t *testing.T, tt *ui.Tester, filename string) {
	t.Helper()
	if err := os.MkdirAll(sprint5ShotsDir, 0o755); err != nil {
		t.Fatalf("mkdir shots dir: %v", err)
	}
	path := filepath.Join(sprint5ShotsDir, filename)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create shot %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode shot %s: %v", path, err)
	}
}

func TestSprint5MobileWeighDeclutterOrphanPillAndSparkline(t *testing.T) {
	w := New(Callbacks{})
	w.VivariumCages = []VivariumCage{
		{
			ID: "viv-m5", CageCode: "C-101", Species: labsticker.AnimalMouseBlack, Strain: "C57BL/6J",
			MaleCount: 5, WeightG: 20.0, IACUCNo: "IACUC-2026-0412", Status: "in_study",
			WeightHistory: []WeightEntry{
				{Date: "2026-12-10", WeightG: 20.0},
				{Date: "2026-12-14", WeightG: 20.4},
				{Date: "2026-12-18", WeightG: 19.6},
				{Date: "2026-12-22", WeightG: 19.8},
			},
		},
	}
	w.OpenVivariumWeighSheet("viv-m5")
	w.vivS2().weighInputStr = "19.8"

	// Dark mode mobile 402x874 render
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderVivariumWeighOverlay(w, tok)
		})
	}, 402, 874)
	tt.Frame()

	// 1. Removed static red badge & noisy filler copy
	for _, banned := range []string{"降幅 ≥20% 自动红标", "输入体重后自动校验人道终点", "可点切换剂量系数", "距人道终点安全"} {
		if tt.HasText(banned) {
			t.Fatalf("banned clutter copy %q must not appear when weight is normal, texts=%v", banned, tt.Texts())
		}
	}
	// 2. Sparkline header visible
	if !tt.HasText("体重趋势 · #1") {
		t.Fatalf("expected mini weight trend sparkline header, texts=%v", tt.Texts())
	}
	// 3. Standard 5-mouse SPF cage places all 5 mouse pills cleanly on 1 row with equal width (no stranded #5 on row 2)
	r1, ok1 := tt.Find("个体 #1")
	r5, ok5 := tt.Find("个体 #5")
	if !ok1 || !ok5 {
		t.Fatalf("expected pills #1 and #5, ok1=%v ok5=%v texts=%v", ok1, ok5, tt.Texts())
	}
	if math.Abs(float64(r5.W-r1.W)) > 1.5 {
		t.Fatalf("expected #5 pill width (%.1f) == #1 pill width (%.1f)", r5.W, r1.W)
	}
	if math.Abs(float64(r5.Y-r1.Y)) > 1.5 {
		t.Fatalf("expected #5 pill Y (%.1f) on same single row as #1 pill Y (%.1f)", r5.Y, r1.Y)
	}

	saveSprint5PNG(t, tt, "sprint5_mob_weigh_dark_5mice.png")

	// 4. >=20% drop dynamically displays humane-endpoint alert
	w.vivS2().weighInputStr = "15.5"
	ttDrop := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderVivariumWeighOverlay(w, tok)
		})
	}, 402, 874)
	ttDrop.Frame()
	if !ttDrop.HasText("降幅 -22.5% · 达人道终点") {
		t.Fatalf("expected dynamic humane-endpoint alert on 22.5%% drop, texts=%v", ttDrop.Texts())
	}
}

func TestSprint5VivariumIACUCDedupLedgerAndSimpleNewCage(t *testing.T) {
	if got := formatVivariumIACUC("IACUC-2026-0412"); got != "IACUC-2026-0412" {
		t.Fatalf("expected deduplicated IACUC-2026-0412, got %q", got)
	}
	if got := formatVivariumIACUC("iacuc-2026-0412"); got != "iacuc-2026-0412" {
		t.Fatalf("expected case-insensitive dedup, got %q", got)
	}
	if got := formatVivariumIACUC("2026-0412"); got != "IACUC 2026-0412" {
		t.Fatalf("expected prefix added when missing, got %q", got)
	}

	w := New(Callbacks{
		LoadVivarium: func() ([]VivariumCage, error) {
			return []VivariumCage{
				{ID: "c1", CageCode: "SPF-A01", Species: labsticker.AnimalMouseBlack, Strain: "C57BL/6J", MaleCount: 6, FemaleCount: 0, WeightG: 22.4, IACUCNo: "IACUC-2026-0412", Status: "in_study"},
				{ID: "c2", CageCode: "SPF-B04", Species: labsticker.AnimalMouseWhite, Strain: "BALB/c", MaleCount: 0, FemaleCount: 4, WeightG: 19.1, IACUCNo: "IACUC-2026-0510", Status: "active"},
			}, nil
		},
	})
	w.pantryDomainTab = 1
	w.vivariumViewTab = 0

	// Cage cards & inspector must never render "IACUC IACUC-2026-0412"
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		tok := theme.GetTokens(c.Theme())
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderVivariumView(w, tok)
			w.OpenVivariumPeek(w.VivariumCages[0])
			w.RenderVivariumInspector(tok)
		})
	}, 1380, 880)
	tt.Frame()
	if strings.Contains(strings.Join(tt.Texts(), " | "), "IACUC IACUC-") {
		t.Fatalf("duplicate 'IACUC IACUC-' prefix detected, texts=%v", tt.Texts())
	}

	// Wide-screen 1380x880 ledger table: rightmost 状态 column is visible and unclipped
	w.vivariumViewTab = 1
	ttTable := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderVivariumTableView(w, tok, w.VivariumCages)
		})
	}, 1380, 880)
	ttTable.Frame()
	stRect, ok := ttTable.Find("状态")
	if !ok {
		t.Fatalf("expected 状态 column header visible, texts=%v", ttTable.Texts())
	}
	if stRect.X+stRect.W > 1380 {
		t.Fatalf("expected 状态 column unclipped at 1380px width, rect=%+v", stRect)
	}

	// New Cage form defaults to collapsed 更多字段
	w.OpenNewVivariumDialog()
	if w.vivS2().moreFieldsOpen {
		t.Fatal("expected New Cage form 更多字段 to default collapsed")
	}
	ttDlg := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			renderVivariumDialog(w, tok)
		})
	}, 1280, 800)
	ttDlg.Frame()
	if !ttDlg.HasText("更多字段") {
		t.Fatalf("expected 更多字段 toggle in New Cage dialog, texts=%v", ttDlg.Texts())
	}
	if ttDlg.HasText("伦理批件号 (IACUC)") {
		t.Fatalf("expected compliance field IACUC hidden under collapsed 更多字段, texts=%v", ttDlg.Texts())
	}
}

func TestSprint5MobilePantry1RowFilterQuickDeductAndSimpleNewReagent(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "rg-1", Name: "Lipofectamine 3000", Location: "-80°C · 盒 A-2 · C4", Status: "opened", Revision: 1},
		{ID: "rg-2", Name: "SYBR Green Premix", Location: "-20°C 酶盒", Status: "unopened", Revision: 1},
		{ID: "rg-3", Name: "FBS 胎牛血清", Location: "4°C 冷藏架", Status: "opened", Revision: 1},
	}
	w := New(Callbacks{
		ListPantry: func() (runs.PantryLedger, error) { return runs.PantryLedger{Items: items}, nil },
	})
	w.PantryMeta = map[string]PantryItemMeta{
		"rg-1": {
			VesselID:     labsticker.VesselAmberMicrovial,
			RemainingQty: 120,
			QtyUnit:      "μL",
			BoxID:        "box-a2",
			BoxSlot:      "C4",
		},
	}
	w.PantryBoxes = []PantryBox{
		{ID: "box-a2", Name: "盒 A-2", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
	}
	w.pantryMetaLoaded = true
	w.pantryBoxesLoaded = true

	// 1. Mobile 1-row filter bar (collapsed by default)
	ttList := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 402, 874)
	ttList.Frame()
	filterBtn, ok := ttList.Find("筛选")
	if !ok || filterBtn.H < 44 {
		t.Fatalf("expected >=44px mobile filter toggle button, ok=%v rect=%+v", ok, filterBtn)
	}
	chipAll, okAll := ttList.Find("全部 (3)")
	if !okAll {
		t.Fatalf("expected 全部 (3) chip in 1-row scroll strip, texts=%v", ttList.Texts())
	}
	if math.Abs(float64(chipAll.Y-filterBtn.Y)) > 6 {
		t.Fatalf("expected temp chips and filter icon on ONE single row (chipY=%.1f btnY=%.1f)", chipAll.Y, filterBtn.Y)
	}
	saveSprint5PNG(t, ttList, "sprint5_mob_pantry_1row_filter.png")

	// 2. Mobile reagent tap -> Read-Only Quick-Deduct Card with >=48px buttons + 编辑 switch
	w.OpenPantryDetail(items[0])
	ttCard := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			w.renderMobilePantryDetailPage(tok, items[0].Name)
		})
	}, 402, 874)
	ttCard.Frame()

	for _, wantBtn := range []string{"-5 μL", "-10 μL", "-50 μL", "-100 μL", "自定义扣减"} {
		r, ok := ttCard.Find(wantBtn)
		if !ok || r.H < 44 {
			t.Fatalf("expected glove-friendly >=44px quick-deduct button %q, ok=%v rect=%+v texts=%v", wantBtn, ok, r, ttCard.Texts())
		}
	}
	if !ttCard.HasText("120.0 μL") || !ttCard.HasText("编辑") {
		t.Fatalf("expected remaining stock 120.0 μL and 编辑 button, texts=%v", ttCard.Texts())
	}
	saveSprint5PNG(t, ttCard, "sprint5_mob_pantry_quick_deduct.png")

	// Deduct -10 μL via tap
	if err := ttCard.Click("-10 μL"); err != nil {
		t.Fatalf("click -10 μL: %v", err)
	}
	ttCard.Frame()
	if got := w.PantryMeta["rg-1"].RemainingQty; got != 110 {
		t.Fatalf("expected remaining qty 110 μL after -10 μL tap, got %v", got)
	}

	// Switch to Edit mode via 编辑 button
	if err := ttCard.Click("编辑"); err != nil {
		t.Fatalf("click 编辑: %v", err)
	}
	ttCard.Frame()
	if !w.pantryS5().mobileEditMode {
		t.Fatal("expected 编辑 button to enable mobileEditMode")
	}

	// 3. New Reagent defaults to 3-field simple mode with 更多合规字段 collapsed
	w.OpenNewPantryDialog("-80°C")
	ttNew := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			w.renderMobilePantryDetailPage(tok, "新增储藏室试剂")
		})
	}, 402, 874)
	ttNew.Frame()
	if !ttNew.HasText("更多合规字段") {
		t.Fatalf("expected 更多合规字段 disclosure on New Reagent form, texts=%v", ttNew.Texts())
	}
	if ttNew.HasText("品牌与货号 (Catalog #)") {
		t.Fatalf("expected Catalog # folded under 更多合规字段 on New Reagent form, texts=%v", ttNew.Texts())
	}
}
