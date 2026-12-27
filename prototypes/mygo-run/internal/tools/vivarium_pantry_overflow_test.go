package tools

import (
	"fmt"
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
