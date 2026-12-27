package tools

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
)

func TestVivariumWide3Col12CagesNoStatusClipAndStrainVisible(t *testing.T) {
	w := New(Callbacks{})
	w.vivariumLoaded = true
	w.vivariumShowAll = true

	groups := []string{
		"Q3 HydroGel-A 协同干预组",
		"ExoGel-DM协同组",
		"Control-PBS 对照组",
		"NIR 光热单药组",
	}
	strains := []string{"C57BL/6J", "BKS-db/db"}
	statuses := []string{"active", "in_study"}

	cages := make([]VivariumCage, 0, 12)
	for i := 1; i <= 12; i++ {
		cages = append(cages, VivariumCage{
			ID:            fmt.Sprintf("cg-12-%02d", i),
			CageCode:      fmt.Sprintf("DB-%02d", i),
			Species:       labsticker.AnimalMouseBlack,
			Strain:        strains[(i-1)%len(strains)],
			Genotype:      "db/db",
			Group:         groups[(i-1)%len(groups)],
			MaleCount:     4,
			FemaleCount:   0,
			DOB:           "2026-06-15",
			WeightG:       36.4,
			FacilityGrade: "SPF",
			Room:          "SPF-A 室",
			RackPos:       fmt.Sprintf("R1-C%02d", i),
			IACUCNo:       "IACUC-2026-088",
			Status:        statuses[(i-1)%len(statuses)],
		})
	}
	w.VivariumCages = cages

	// Simulate realistic 1280px desktop main pane (after 240px sidebar -> ~1020px wide, 3-column card layout).
	const vpW = 1020
	const vpH = 860
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Canvas), s.Padding(float32(tok.Spacing12))).Children(func() {
			renderVivariumView(w, tok)
		})
	}, vpW, vpH, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	// Collect all cage card bounds & verify every card's status badge and strain fit strictly inside!
	type cardBox struct {
		code  string
		rect  ui.Rect
		found bool
	}
	cards := make([]cardBox, 0, len(cages))
	for _, cg := range cages {
		r, ok := tt.Find("编辑笼卡 " + cg.CageCode + " " + cg.Strain)
		if !ok {
			t.Fatalf("expected cage card %s %s to render", cg.CageCode, cg.Strain)
		}
		if r.X+r.W > vpW+1.5 {
			t.Fatalf("cage card %s overflows viewport: rect=%+v", cg.CageCode, r)
		}
		cards = append(cards, cardBox{code: cg.CageCode, rect: r, found: true})
	}

	if shotDir := strings.TrimSpace(os.Getenv("ASTERLAB_BUGFIX_SHOT_DIR")); shotDir != "" {
		_ = os.MkdirAll(shotDir, 0o755)
		if img := tt.Image(); img != nil {
			if f, err := os.Create(filepath.Join(shotDir, "bug10_vivarium_3col_12cages.png")); err == nil {
				_ = png.Encode(f, img)
				_ = f.Close()
			}
		}
	}

	// Verify 3-column layout actually occurred (cards share row Y across 3 distinct X columns).
	colX := map[int]bool{}
	for _, cb := range cards {
		colX[int(math.Round(float64(cb.rect.X/40)))] = true
	}
	if len(colX) < 3 {
		t.Fatalf("expected 3-column wide card grid at %dpx, got %d columns", vpW, len(colX))
	}

	// Verify all required texts (strains, groups, and status badges) are rendered.
	for _, want := range []string{
		"DB-01", "DB-02", "DB-03",
		"C57BL/6J", "BKS-db/db",
		"Q3 HydroGel-A 协同干预组", "ExoGel-DM协同组", "Control-PBS 对照组", "NIR 光热单药组",
		"正常在养", "实验中",
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q rendered on 3-column vivarium cage cards, texts=%v", want, tt.Texts())
		}
	}

	// Pixel-verify on rendered screenshot:
	// 1) Status badge ink renders cleanly INSIDE the right side of each card's line-1 header.
	// 2) Strain text ink renders cleanly INSIDE the middle-left of line-1 header (never squished/hidden).
	// 3) Gutter pixels immediately outside each card's right edge are clean canvas (zero clipped text bleed).
	shot := tt.Image()
	if shot == nil {
		t.Fatal("nil rendered vivarium image")
	}
	b := shot.Bounds()
	hasInkInRect := func(x0, y0, x1, y1 int) bool {
		for y := max(b.Min.Y, y0); y < min(b.Max.Y, y1); y++ {
			for x := max(b.Min.X, x0); x < min(b.Max.X, x1); x++ {
				r, g, bl, _ := shot.At(x, y).RGBA()
				lum := 0.2126*float64(r>>8) + 0.7152*float64(g>>8) + 0.0722*float64(bl>>8)
				if lum < 190 {
					return true
				}
			}
		}
		return false
	}
	for i := 0; i < 9 && i < len(cards); i++ {
		cr := cards[i].rect
		hdrTop := int(cr.Y + 8)
		hdrBot := int(cr.Y + 36)
		// Strain region (after checkbox + CageCode)
		if !hasInkInRect(int(cr.X+88), hdrTop, int(cr.X+175), hdrBot) {
			t.Fatalf("card %s missing visible Strain ink in line-1 header (rect=%+v)", cards[i].code, cr)
		}
		// Status badge region (inside right padding of card)
		if !hasInkInRect(int(cr.X+cr.W-92), hdrTop, int(cr.X+cr.W-10), hdrBot) {
			t.Fatalf("card %s missing visible status badge ink inside right edge (rect=%+v)", cards[i].code, cr)
		}
		// Gutter immediately past right edge of card must have zero dark/colored text bleed
		gutterX := int(cr.X + cr.W + 4)
		if gutterX+2 < b.Max.X && hasInkInRect(gutterX, hdrTop, gutterX+3, hdrBot) {
			t.Fatalf("card %s has header content bleeding past right edge into gutter x=%d (rect=%+v)", cards[i].code, gutterX, cr)
		}
	}
}

func TestPantryShelfWideScreenBottleLabelBreathingRoom(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "fbs", Name: "Gibco FBS 胎牛血清", Location: "4°C 冷藏架", Status: "opened", ExpiresOn: "2027-06-30"},
		{ID: "dmem", Name: "DMEM 高糖培养基", Location: "4°C 冷藏架", Status: "opened", ExpiresOn: "2027-05-15"},
		{ID: "pbs", Name: "1× 无菌 PBS 缓冲液", Location: "4°C 冷藏架", Status: "unopened", ExpiresOn: "2028-01-01"},
		{ID: "trypsin", Name: "0.25% 胰酶 EDTA", Location: "4°C 冷藏架", Status: "unopened", ExpiresOn: "2027-01-10"},
		{ID: "gelma", Name: "GelMA-60 水凝胶前驱体", Location: "-20°C 酶盒", Status: "unopened", ExpiresOn: "2027-09-01"},
		{ID: "t4lig", Name: "T4 DNA 连接酶", Location: "-20°C 酶盒", Status: "opened", ExpiresOn: "2027-04-01"},
	}
	meta := map[string]PantryItemMeta{
		"fbs":     {VesselID: labsticker.VesselMediaBottle500, VolumeNote: "500 mL · 南美特级", Vendor: "Gibco", CatalogNo: "10099141C"},
		"dmem":    {VesselID: labsticker.VesselMediaBottle500, VolumeNote: "500 mL · 含双抗"},
		"pbs":     {VesselID: labsticker.VesselReagentGL45, VolumeNote: "500 mL · pH 7.4"},
		"trypsin": {VesselID: labsticker.VesselFalcon50, VolumeNote: "50 mL · 分装"},
		"gelma":   {VesselID: labsticker.VesselAmberMicrovial, VolumeNote: "1 g · 避光"},
		"t4lig":   {VesselID: labsticker.VesselCryovial2, VolumeNote: "200 µL · Box A1"},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, nil)
	w.pantryViewTab = 0 // Desktop Sticker Shelf view

	const vpW = 1040
	const vpH = 780
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, vpW, vpH)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	for _, name := range []string{"Gibco FBS 胎牛血清", "DMEM 高糖培养基", "GelMA-60 水凝胶前驱体"} {
		slotRect, okSlot := tt.Find(name)
		lblRect, okLbl := tt.Find("打开 " + name + " 详情")
		if !okSlot || !okLbl {
			t.Fatalf("expected shelf vessel & label for %q, okSlot=%v okLbl=%v texts=%v", name, okSlot, okLbl, tt.Texts())
		}
		if lblRect.W < 170 {
			t.Fatalf("expected wide-screen shelf label %q width >= 170px for breathing room (was 142px), got %.1fpx", name, lblRect.W)
		}
		if math.Abs(float64(lblRect.X-slotRect.X)) > 2.0 || math.Abs(float64(lblRect.W-slotRect.W)) > 2.0 {
			t.Fatalf("expected 1:1 alignment between vessel and label for %q: slot=%+v lbl=%+v", name, slotRect, lblRect)
		}
		if lblRect.X+lblRect.W > vpW+1.5 {
			t.Fatalf("shelf label %q overflows viewport: rect=%+v", name, lblRect)
		}
	}

	if shotDir := strings.TrimSpace(os.Getenv("ASTERLAB_BUGFIX_SHOT_DIR")); shotDir != "" {
		_ = os.MkdirAll(shotDir, 0o755)
		if img := tt.Image(); img != nil {
			if f, err := os.Create(filepath.Join(shotDir, "bug11c_pantry_shelf_wide.png")); err == nil {
				_ = png.Encode(f, img)
				_ = f.Close()
			}
		}
	}
}

func TestPantryAndVivariumCJKPinyinFuzzySearch(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)

	// 1. Pantry reagent & cryobox slot search supports CJK full Pinyin & initials.
	abItem := runs.PantryItem{ID: "ab1", Name: "兔抗 CD31 多克隆抗体", Location: "-80°C 抗体冻存盒 A1", Status: "opened"}
	abMeta := PantryItemMeta{Vendor: "Abcam", CatalogNo: "ab28364", VolumeNote: "100 µL", BoxID: "box-ab", BoxSlot: "A1"}
	serumItem := runs.PantryItem{ID: "fbs1", Name: "胎牛血清 FBS", Location: "4°C 冷藏架", Status: "unopened"}
	serumMeta := PantryItemMeta{Vendor: "Gibco", VolumeNote: "500 mL"}
	gelItem := runs.PantryItem{ID: "gel1", Name: "多聚甲醛固定液", Location: "常温避光柜", Status: "unopened"}
	gelMeta := PantryItemMeta{VolumeNote: "500 mL"}

	for _, q := range []string{"kangti", "kt", "cd31"} {
		if !pantryMatchesFilter(abItem, abMeta, q, "all", now) {
			t.Fatalf("expected pantryMatchesFilter to match 抗体 with query %q", q)
		}
	}
	if pantryMatchesFilter(serumItem, serumMeta, "kangti", "all", now) {
		t.Fatalf("did not expect 胎牛血清 to match kangti")
	}
	if !pantryMatchesFilter(serumItem, serumMeta, "xs", "all", now) {
		t.Fatalf("expected 胎牛血清 to match pinyin initials 'xs'")
	}
	if !pantryMatchesFilter(gelItem, gelMeta, "jq", "all", now) {
		t.Fatalf("expected 多聚甲醛 to match pinyin initials 'jq'")
	}

	// Cryobox slot search matches via Pinyin.
	box := PantryBox{ID: "box-ab", Name: "免疫荧光抗体冻存盒", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9}
	w := newSprint25PantryTestWorkspace(t, []runs.PantryItem{abItem, serumItem}, map[string]PantryItemMeta{
		"ab1":  abMeta,
		"fbs1": serumMeta,
	}, []PantryBox{box})
	slotMap := w.BoxSlotMap(box)
	if hits := boxSlotSearchMatches("kangti", box, slotMap, w); !hits["A1"] {
		t.Fatalf("expected boxSlotSearchMatches('kangti') to hit A1, got %v", hits)
	}
	// Shelf tier search matches box name via Pinyin ("mianyi").
	w.pantrySearch = "mianyi"
	tiers, _ := w.buildShelfTiers(w.Pantry.Items)
	foundBox := false
	for _, tier := range tiers {
		for _, si := range tier.Items {
			if si.ID == "box:box-ab" {
				foundBox = true
			}
		}
	}
	if !foundBox {
		t.Fatalf("expected buildShelfTiers with pantrySearch='mianyi' to match 免疫荧光抗体冻存盒")
	}

	// 2. Vivarium cage/strain/group/room search supports CJK Pinyin & initials.
	cage := VivariumCage{
		ID:            "cg-py-1",
		CageCode:      "DM-01",
		Species:       labsticker.AnimalMouseBlack,
		Strain:        "C57BL/6J",
		Group:         "创面愈合实验组",
		Room:          "SPF-A 室",
		FacilityGrade: "SPF",
		Status:        "in_study",
	}
	for _, q := range []string{"chuangm", "cmyh", "xs"} {
		if !vivariumMatchesFilter(cage, q, "") {
			t.Fatalf("expected vivariumMatchesFilter to match cage %+v with query %q", cage, q)
		}
	}
	if vivariumMatchesFilter(cage, "dazhu", "") {
		t.Fatalf("did not expect mouse cage to match unrelated query 'dazhu'")
	}
}

func TestPantryExistingReagentPromotesDispenseAboveCollapsedCompliance(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "rg-pbs", Name: "1× 无菌 PBS", Location: "4°C 冷藏架", Status: "opened"},
	}
	meta := map[string]PantryItemMeta{
		"rg-pbs": {RemainingQty: 500, QtyUnit: "mL"},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, nil)
	w.OpenPantryDetail(items[0])
	if w.pantryS5().moreComplianceOpen {
		t.Fatalf("expected 更多合规字段 collapsed by default on basic existing reagent without compliance fields")
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			w.renderPantryDetailDialog()
		})
	}, 1200, 820)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("- 记领用 1 份") || !tt.HasText("领用") {
		t.Fatalf("expected promoted Dispense row visible above collapsed 更多合规字段, texts=%v", tt.Texts())
	}
	if tt.HasText("说明书与产品网址") {
		t.Fatalf("expected compliance section to remain collapsed initially, texts=%v", tt.Texts())
	}
}

func TestVivariumWeighSheetRejectsOverMaxWeightAndEscapeCloses(t *testing.T) {
	w := New(Callbacks{})
	w.vivariumLoaded = true
	w.VivariumCages = []VivariumCage{
		{
			ID:        "cg-wt-1",
			CageCode:  "WT-01",
			Species:   labsticker.AnimalMouseBlack,
			Strain:    "C57BL/6J",
			MaleCount: 3,
			WeightG:   22.5,
			Status:    "in_study",
		},
	}

	w.OpenVivariumWeighSheet("cg-wt-1")
	st := w.vivS2()
	st.weighInputStr = "500.0"

	if saved := w.saveCurrentWeighCage(false); saved {
		t.Fatalf("expected saveCurrentWeighCage to refuse 500.0 g for mouse")
	}
	if !st.weighOpen {
		t.Fatalf("expected weigh sheet to stay open after rejecting overMaxWeight")
	}
	if st.weighErr == "" {
		t.Fatalf("expected clear inline weighErr after rejecting 500.0 g")
	}
	if w.VivariumCages[0].WeightG != 22.5 || len(w.VivariumCages[0].IndividualWeights) != 0 {
		t.Fatalf("expected cage weight untouched on rejection, got WeightG=%.1f indiv=%+v", w.VivariumCages[0].WeightG, w.VivariumCages[0].IndividualWeights)
	}

	// Verify Escape closes the weigh sheet cleanly without committing invalid weight.
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		tok := theme.GetTokens(c.Theme())
		renderVivariumWeighOverlay(w, tok)
	}, 420, 840)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText(st.weighErr) {
		t.Fatalf("expected inline weighErr rendered in weigh overlay, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if st.weighOpen {
		t.Fatalf("expected Escape key to close Vivarium weigh overlay")
	}
	if len(st.weighDraftByCage["cg-wt-1"]) != 0 {
		t.Fatalf("expected rejected 500.0 g NOT committed into draft on Escape, got %+v", st.weighDraftByCage["cg-wt-1"])
	}
}

func TestVivariumMilestoneDateValidation(t *testing.T) {
	w := New(Callbacks{})
	w.vivariumLoaded = true
	w.VivariumCages = []VivariumCage{
		{
			ID:       "cg-ms-1",
			CageCode: "MS-01",
			Species:  labsticker.AnimalMouseBlack,
			Strain:   "C57BL/6J",
			Status:   "in_study",
		},
	}

	for _, bad := range []string{"", "2026-13-01", "2026-02-30", "2026/12/31", "not-a-date", "2026-1-5"} {
		if err := w.AddVivariumMilestone("cg-ms-1", vivarium.MilestoneHarvest, bad, "收样", "收样取材"); err == nil {
			t.Fatalf("expected AddVivariumMilestone to reject invalid date %q", bad)
		}
		if w.vivS2().milestoneErr == "" {
			t.Fatalf("expected inline milestoneErr set for invalid date %q", bad)
		}
	}
	if len(w.VivariumCages[0].Milestones) != 0 {
		t.Fatalf("expected 0 milestones after invalid date attempts, got %d", len(w.VivariumCages[0].Milestones))
	}

	if err := w.AddVivariumMilestone("cg-ms-1", vivarium.MilestoneHarvest, "2026-12-31", "取瘤测重", "收样取材"); err != nil {
		t.Fatalf("expected valid YYYY-MM-DD milestone accepted, got err=%v", err)
	}
	if w.vivS2().milestoneErr != "" {
		t.Fatalf("expected milestoneErr cleared after valid add, got %q", w.vivS2().milestoneErr)
	}
	if len(w.VivariumCages[0].Milestones) != 1 || w.VivariumCages[0].Milestones[0].DateYMD != "2026-12-31" {
		t.Fatalf("unexpected milestones after valid add: %+v", w.VivariumCages[0].Milestones)
	}
}

func openContextMenuAt(t *testing.T, tt *ui.Tester, target string, wantItems []string) {
	t.Helper()
	r, ok := tt.Find(target)
	if !ok {
		t.Fatalf("expected target %q to render, texts=%v", target, tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
	for _, want := range wantItems {
		if !tt.HasText(want) {
			t.Fatalf("expected context menu item %q after right-clicking %q, texts=%v", want, target, tt.Texts())
		}
	}
}

func clickOpenMenuItem(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click menu item %q: %v (texts=%v)", label, err, tt.Texts())
	}
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
}

func TestPantryTableAndShelfUnifiedContextMenuAndKRTCopy(t *testing.T) {
	var toasts []kit.Toast
	items := []runs.PantryItem{
		{ID: "fbs-1", LabelCode: "PN-001", Name: "Gibco FBS 胎牛血清", Location: "4°C 冷藏架", Status: "opened", ExpiresOn: "2027-06-30"},
	}
	meta := map[string]PantryItemMeta{
		"fbs-1": {
			VesselID:     labsticker.VesselMediaBottle500,
			Vendor:       "Gibco",
			CatalogNo:    "10099141C",
			LotNo:        "2409A",
			RemainingQty: 500,
			QtyUnit:      "mL",
		},
	}
	boxes := []PantryBox{
		{ID: "box-ab", Name: "-80°C 抗体冻存盒", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, boxes)
	w.Callbacks.OnToast = func(msg kit.Toast) {
		toasts = append(toasts, msg)
	}
	w.pantryViewTab = 1 // ≡ 表格 view

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1160, 780)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	reagentMenuItems := []string{"查看 / 编辑", "领用 1 份", "复制 KRT 信息", "复制 @试剂 引用", "删除"}

	// 1. Right-click table row -> copy KRT citation line + toast.
	openContextMenuAt(t, tt, "查看 Gibco FBS 胎牛血清 详情", reagentMenuItems)
	clickOpenMenuItem(t, tt, "复制 KRT 信息")
	wantKRT := "Gibco FBS 胎牛血清 | Gibco | Cat# 10099141C | Lot 2409A"
	if got := tt.Clipboard(); got != wantKRT {
		t.Fatalf("expected KRT clipboard %q, got %q", wantKRT, got)
	}
	if len(toasts) == 0 || toasts[len(toasts)-1].Message != "已复制 KRT 信息" {
		t.Fatalf("expected toast '已复制 KRT 信息', got %+v", toasts)
	}

	// 2. Right-click table row (on another cell!) -> copy @pantry ref.
	openContextMenuAt(t, tt, "4°C 冷藏架", reagentMenuItems)
	clickOpenMenuItem(t, tt, "复制 @试剂 引用")
	if got := tt.Clipboard(); got != "@pantry.PN-001" {
		t.Fatalf("expected @pantry ref '@pantry.PN-001', got %q", got)
	}

	// 3. Right-click table row -> quick dispense 1 unit.
	openContextMenuAt(t, tt, "查看 Gibco FBS 胎牛血清 详情", reagentMenuItems)
	clickOpenMenuItem(t, tt, "领用 1 份")
	if rem := w.PantryMeta["fbs-1"].RemainingQty; rem != 499 {
		t.Fatalf("expected RemainingQty 499 after menu dispense, got %v", rem)
	}

	// 4. Right-click table row -> open edit modal.
	openContextMenuAt(t, tt, "查看 Gibco FBS 胎牛血清 详情", reagentMenuItems)
	clickOpenMenuItem(t, tt, "查看 / 编辑")
	if !w.PantryDialogOpen || w.PantryID != "fbs-1" {
		t.Fatalf("expected Pantry detail dialog opened for fbs-1, open=%v id=%q", w.PantryDialogOpen, w.PantryID)
	}
	w.ForceClosePantryDialog()
	tt.Frame()

	// 5. Switch to Shelf view (tab 0): reagent card shares the exact same unified menu; box card keeps lean 2-item menu.
	w.pantryViewTab = 0
	w.Invalidate()
	tt.Frame()
	tt.Frame()

	openContextMenuAt(t, tt, "打开 Gibco FBS 胎牛血清 详情", reagentMenuItems)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(180 * time.Millisecond)
	tt.Frame()

	openContextMenuAt(t, tt, "打开盒子 -80°C 抗体冻存盒", []string{"打开收纳盒", "编辑盒子信息"})
}

func TestCryoboxSlotContextMenusEmptyAndOccupied(t *testing.T) {
	var toasts []kit.Toast
	box := PantryBox{ID: "box-cryo-1", Name: "-80°C 抗体冻存盒", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9}
	items := []runs.PantryItem{
		{ID: "ab-cd31", Name: "兔抗 CD31 抗体", Location: "-80°C 抗体冻存盒 · B4", Status: "opened", ExpiresOn: "2027-08-01"},
	}
	meta := map[string]PantryItemMeta{
		"ab-cd31": {
			VesselID:     labsticker.VesselCryovial2,
			BoxID:        box.ID,
			BoxSlot:      "B4",
			RemainingQty: 5,
			QtyUnit:      "管",
		},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, []PantryBox{box})
	w.Callbacks.OnToast = func(msg kit.Toast) {
		toasts = append(toasts, msg)
	}
	w.OpenPantryBox(box.ID, "A1")

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1220, 840)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	// 1. Empty slot C5: single ultra-lean item "存入试剂到此孔位" selects slot & opens deposit dialog bound to C5.
	openContextMenuAt(t, tt, "孔位 C5", []string{"存入试剂到此孔位"})
	if tt.HasText("从此孔位取出") || tt.HasText("领用 1 管") {
		t.Fatalf("empty slot menu must NOT show occupied-slot items, texts=%v", tt.Texts())
	}
	clickOpenMenuItem(t, tt, "存入试剂到此孔位")
	if w.selectedBoxSlot != "C5" || !w.PantryDialogOpen || w.pantryDraftMeta.BoxID != box.ID || w.pantryDraftMeta.BoxSlot != "C5" {
		t.Fatalf("expected deposit dialog bound to C5, selected=%q open=%v boxID=%q slot=%q", w.selectedBoxSlot, w.PantryDialogOpen, w.pantryDraftMeta.BoxID, w.pantryDraftMeta.BoxSlot)
	}
	w.ForceClosePantryDialog()
	tt.Frame()

	// 2. Occupied slot B4: copy coordinate, dispense 1 tube, view/edit, and remove from slot.
	occupiedMenu := []string{"查看 / 编辑", "领用 1 管", "复制盒位坐标", "从此孔位取出"}
	openContextMenuAt(t, tt, "孔位 B4", occupiedMenu)
	clickOpenMenuItem(t, tt, "复制盒位坐标")
	wantCoord := "-80°C 抗体冻存盒 · B4 (兔抗 CD31 抗体)"
	if got := tt.Clipboard(); got != wantCoord {
		t.Fatalf("expected slot coordinate clipboard %q, got %q", wantCoord, got)
	}
	if len(toasts) == 0 || toasts[len(toasts)-1].Message != "已复制盒位坐标" {
		t.Fatalf("expected toast '已复制盒位坐标', got %+v", toasts)
	}

	openContextMenuAt(t, tt, "孔位 B4", occupiedMenu)
	clickOpenMenuItem(t, tt, "领用 1 管")
	if rem := w.PantryMeta["ab-cd31"].RemainingQty; rem != 4 {
		t.Fatalf("expected RemainingQty 4 after 领用 1 管, got %v", rem)
	}

	openContextMenuAt(t, tt, "孔位 B4", occupiedMenu)
	clickOpenMenuItem(t, tt, "查看 / 编辑")
	if !w.PantryDialogOpen || w.PantryID != "ab-cd31" || w.selectedBoxSlot != "B4" {
		t.Fatalf("expected detail dialog opened for ab-cd31 at B4, open=%v id=%q slot=%q", w.PantryDialogOpen, w.PantryID, w.selectedBoxSlot)
	}
	w.ForceClosePantryDialog()
	tt.Frame()

	openContextMenuAt(t, tt, "孔位 B4", occupiedMenu)
	clickOpenMenuItem(t, tt, "从此孔位取出")
	if gotMeta := w.PantryMeta["ab-cd31"]; gotMeta.BoxID != "" || gotMeta.BoxSlot != "" {
		t.Fatalf("expected ab-cd31 unassigned from box after 从此孔位取出, got meta=%+v", gotMeta)
	}
	if _, stillOccupied := w.BoxSlotMap(box)["B4"]; stillOccupied {
		t.Fatalf("expected slot B4 cleared after 从此孔位取出")
	}
}

func TestVivariumCardAndTableUnifiedContextMenuWorkflows(t *testing.T) {
	var toasts []kit.Toast
	w := New(Callbacks{
		OnToast: func(msg kit.Toast) {
			toasts = append(toasts, msg)
		},
	})
	w.PantryLoaded = true
	w.pantryDomainTab = 1
	w.vivariumLoaded = true
	w.pantryBoxesLoaded = true
	w.pantryMetaLoaded = true
	w.PantryBoxes = []PantryBox{
		{ID: "box-m80", Name: "-80°C 组织样本盒", Kind: BoxCryo9x9, ZoneKey: "-80", Rows: 9, Cols: 9},
	}
	w.VivariumCages = []VivariumCage{
		{
			ID:            "cg-1",
			CageCode:      "DB-01",
			Species:       labsticker.AnimalMouseBlack,
			Strain:        "C57BL/6J",
			MaleCount:     4,
			FemaleCount:   0,
			WeightG:       24.2,
			FacilityGrade: "SPF",
			Room:          "SPF-A 室",
			RackPos:       "R1-C01",
			Status:        "active",
		},
		{
			ID:            "cg-2",
			CageCode:      "DB-02",
			Species:       labsticker.AnimalMouseBlack,
			Strain:        "BKS-db/db",
			MaleCount:     0,
			FemaleCount:   3,
			WeightG:       35.1,
			FacilityGrade: "SPF",
			Room:          "SPF-A 室",
			RackPos:       "R1-C02",
			Status:        "in_study",
		},
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1160, 840)
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	activeMenu := []string{"快速查看", "编辑笼卡", "连续称重", "拆笼 / 分笼", "终末取材入 -80°C", "复制笼号", "标记为实验中", "删除笼卡"}

	// 1. Cage card: copy @cage ref.
	openContextMenuAt(t, tt, "编辑笼卡 DB-01 C57BL/6J", activeMenu)
	clickOpenMenuItem(t, tt, "复制笼号")
	if got := tt.Clipboard(); got != "@cage.DB-01" {
		t.Fatalf("expected clipboard '@cage.DB-01', got %q", got)
	}
	if len(toasts) == 0 || !strings.Contains(toasts[len(toasts)-1].Message, "@cage.DB-01") {
		t.Fatalf("expected toast confirming cage code copy, got %+v", toasts)
	}

	// 2. Cage card: open continuous weigh sheet.
	openContextMenuAt(t, tt, "编辑笼卡 DB-01 C57BL/6J", activeMenu)
	clickOpenMenuItem(t, tt, "连续称重")
	if !w.vivS2().weighOpen || w.vivS2().weighCageID != "cg-1" {
		t.Fatalf("expected weigh sheet opened for cg-1, open=%v cageID=%q", w.vivS2().weighOpen, w.vivS2().weighCageID)
	}
	w.CloseVivariumWeighSheet()
	tt.Frame()

	// 3. Cage card: open split-cage panel in SidePeek.
	openContextMenuAt(t, tt, "编辑笼卡 DB-01 C57BL/6J", activeMenu)
	clickOpenMenuItem(t, tt, "拆笼 / 分笼")
	if !w.VivariumPeekOpen || w.vivariumPeekID != "cg-1" || !w.vivariumSplitOpen {
		t.Fatalf("expected SidePeek with split panel open for cg-1, peek=%v id=%q split=%v", w.VivariumPeekOpen, w.vivariumPeekID, w.vivariumSplitOpen)
	}
	w.VivariumPeekOpen = false
	w.vivariumSplitOpen = false
	w.Invalidate()
	tt.Frame()

	// 4. Cage card: open terminal harvest-to-freezer sheet.
	openContextMenuAt(t, tt, "编辑笼卡 DB-01 C57BL/6J", activeMenu)
	clickOpenMenuItem(t, tt, "终末取材入 -80°C")
	if !w.vivS2().harvestOpen || len(w.vivS2().harvestCageIDs) != 1 || w.vivS2().harvestCageIDs[0] != "cg-1" {
		t.Fatalf("expected harvest sheet opened for cg-1, open=%v ids=%v", w.vivS2().harvestOpen, w.vivS2().harvestCageIDs)
	}
	w.vivS2().harvestOpen = false
	w.Invalidate()
	tt.Frame()

	// 5. Cage card: context-sensitive status toggle active -> in_study -> active.
	openContextMenuAt(t, tt, "编辑笼卡 DB-01 C57BL/6J", activeMenu)
	clickOpenMenuItem(t, tt, "标记为实验中")
	if w.VivariumCages[0].Status != "in_study" {
		t.Fatalf("expected DB-01 status 'in_study', got %q", w.VivariumCages[0].Status)
	}
	inStudyMenu := []string{"快速查看", "编辑笼卡", "连续称重", "拆笼 / 分笼", "终末取材入 -80°C", "复制笼号", "恢复正常在养", "删除笼卡"}
	openContextMenuAt(t, tt, "编辑笼卡 DB-01 C57BL/6J", inStudyMenu)
	clickOpenMenuItem(t, tt, "恢复正常在养")
	if w.VivariumCages[0].Status != "active" {
		t.Fatalf("expected DB-01 status restored to 'active', got %q", w.VivariumCages[0].Status)
	}

	// 6. Switch to Vivarium Table view (tab 1) via UI toggle: right-click table row DB-02 ("in_study") opens identical unified menu & launches weigh/split/harvest cleanly.
	if err := tt.Click("动物台账"); err != nil {
		t.Fatalf("click 动物台账 tab: %v", err)
	}
	tt.Frame()
	tt.Frame()

	openContextMenuAt(t, tt, "查看笼卡 DB-02", inStudyMenu)
	clickOpenMenuItem(t, tt, "连续称重")
	if !w.vivS2().weighOpen || w.vivS2().weighCageID != "cg-2" {
		t.Fatalf("expected table row context menu to open weigh sheet for cg-2, open=%v cageID=%q", w.vivS2().weighOpen, w.vivS2().weighCageID)
	}
	w.CloseVivariumWeighSheet()
	tt.Frame()

	openContextMenuAt(t, tt, "查看笼卡 DB-02", inStudyMenu)
	clickOpenMenuItem(t, tt, "拆笼 / 分笼")
	if !w.VivariumPeekOpen || w.vivariumPeekID != "cg-2" || !w.vivariumSplitOpen {
		t.Fatalf("expected table row context menu to open split panel for cg-2, peek=%v id=%q split=%v", w.VivariumPeekOpen, w.vivariumPeekID, w.vivariumSplitOpen)
	}
	w.VivariumPeekOpen = false
	w.vivariumSplitOpen = false
	w.Invalidate()
	tt.Frame()

	openContextMenuAt(t, tt, "查看笼卡 DB-02", inStudyMenu)
	clickOpenMenuItem(t, tt, "终末取材入 -80°C")
	if !w.vivS2().harvestOpen || len(w.vivS2().harvestCageIDs) != 1 || w.vivS2().harvestCageIDs[0] != "cg-2" {
		t.Fatalf("expected table row context menu to open harvest sheet for cg-2, open=%v ids=%v", w.vivS2().harvestOpen, w.vivS2().harvestCageIDs)
	}
}
