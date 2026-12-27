package tools

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/modules/runs"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func filterToolsUntracked(reads []string) []string {
	var hits []string
	for _, r := range reads {
		if strings.Contains(r, "internal/tools/") {
			hits = append(hits, r)
		}
	}
	return hits
}

func newF3VivariumWorkspace(cages []VivariumCage) *Workspace {
	w := New(Callbacks{
		LoadVivarium: func() ([]VivariumCage, error) {
			return append([]VivariumCage(nil), cages...), nil
		},
		SaveVivarium: func(next []VivariumCage) error {
			cages = append([]VivariumCage(nil), next...)
			return nil
		},
	})
	w.pantryDomainTab = 1
	w.EnsureVivariumLoaded()
	return w
}

func TestF3PantryModalInitialFocusZeroRemakeIMEAndTab(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "r1", Name: "PBS 缓冲液", Location: "4°C 冷藏架", Status: "unopened", Revision: 1},
	}
	w := newSprint25PantryTestWorkspace(t, items, nil, nil)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 820)
	defer tt.Close()
	tt.Frame()

	// Open "+ 试剂" modal.
	w.OpenNewPantryDialog("")
	tt.Frame()
	tt.Frame()

	if !w.PantryDialogOpen {
		t.Fatalf("expected pantry new dialog open")
	}

	// Suite 3 P2-5: Initial focus must land on the required name input (NOT "更换器皿贴纸").
	if tt.Focused("更换器皿贴纸") {
		t.Fatalf("initial focus must NOT land on decorative 更换器皿贴纸 button")
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Fatalf("expected primary reagent name TextBox to have initial text input focus")
	}

	revBefore := w.ensureRev().Peek()
	initialVessel := w.pantryDraftMeta.VesselID

	// Suite 1 P0-3: IME composition + typing must NOT remake modal or drop focus/IME.
	tt.Compose("shengwumo", 9)
	if active, _ := tt.TextInputActive(); !active {
		t.Fatalf("focus dropped during IME composition")
	}
	if st := tt.TextInputState(); st.Client == nil {
		t.Fatalf("expected active IME TextInputClient while composing")
	} else if _, marked := st.Client.MarkedRange(); !marked {
		t.Fatalf("expected IME marked composition range to stay active")
	}
	if w.ensureRev().Peek() != revBefore {
		t.Fatalf("unexpected coarse viewRev bump during IME preedit: before=%d after=%d", revBefore, w.ensureRev().Peek())
	}

	// Commit Chinese text and append vessel-triggering hint ("50 mL 离心管").
	tt.Type("生物膜 50 mL 离心管")
	if w.ensureRev().Peek() != revBefore {
		t.Fatalf("typing into PantryName triggered coarse modal remake: rev before=%d after=%d", revBefore, w.ensureRev().Peek())
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Fatalf("typing into PantryName dropped text input focus")
	}
	if w.PantryName != "生物膜 50 mL 离心管" {
		t.Fatalf("expected PantryName='生物膜 50 mL 离心管', got %q", w.PantryName)
	}
	if w.pantryDraftMeta.VesselID == initialVessel {
		t.Fatalf("expected vessel auto-suggestion to reactively update from %q when typing '50 mL 离心管'", initialVessel)
	}

	// Tab from PantryName must advance forward (not jump backwards to "更换器皿贴纸").
	tt.Key(0, ui.KeyTab)
	if tt.Focused("更换器皿贴纸") {
		t.Fatalf("Tab from PantryName jumped backwards to 更换器皿贴纸")
	}

	if bad := filterToolsUntracked(tt.Untracked()); len(bad) > 0 {
		t.Fatalf("unexpected untracked reads in internal/tools during pantry modal typing: %v", bad)
	}
}

func TestF3DirtyEscapeFocusDiscardAndSecondEscape(t *testing.T) {
	t.Run("PantryModal", func(t *testing.T) {
		items := []runs.PantryItem{
			{ID: "r1", Name: "DMEM", Location: "4°C 冷藏架", Status: "unopened", Revision: 1},
		}
		w := newSprint25PantryTestWorkspace(t, items, nil, nil)
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ViewPantry(w)
			})
		}, 1280, 820)
		defer tt.Close()
		tt.Frame()

		w.OpenNewPantryDialog("")
		tt.Frame()
		tt.Frame()

		tt.Type("新试剂草稿")
		revBeforeEsc := w.ensureRev().Peek()

		// 1st Escape on dirty modal: shows confirm bar WITHOUT coarse remake & focuses "放弃修改".
		tt.KeyPress(0, ui.KeyEscape)
		tt.Frame()
		if !w.PantryDialogOpen {
			t.Fatalf("1st Escape on dirty pantry modal must keep dialog open")
		}
		if !w.pantryDirtyConfirmOpen || !tt.HasText("表单有未保存修改，确定放弃吗？") {
			t.Fatalf("expected dirty confirm bar after 1st Escape")
		}
		if w.ensureRev().Peek() != revBeforeEsc {
			t.Fatalf("1st Escape dirty confirm triggered coarse modal remake: before=%d after=%d", revBeforeEsc, w.ensureRev().Peek())
		}
		if !tt.Focused("放弃修改") {
			t.Fatalf("Suite 3 P1-8: expected focus to move immediately to '放弃修改' after dirty Escape")
		}

		// Tab moves to "继续编辑".
		tt.Key(0, ui.KeyTab)
		if !tt.Focused("继续编辑") {
			t.Fatalf("expected Tab from '放弃修改' to focus '继续编辑'")
		}

		// 2nd Escape cancels dirty confirm guard and keeps dialog open.
		tt.KeyPress(0, ui.KeyEscape)
		tt.Frame()
		if !w.PantryDialogOpen {
			t.Fatalf("expected dialog to stay open after 2nd Escape cancels dirty guard")
		}
		if w.pantryDirtyConfirmOpen {
			t.Fatalf("expected dirty guard cleared after 2nd Escape")
		}

		// Escape again -> Enter immediately confirms "放弃修改" and closes modal.
		tt.KeyPress(0, ui.KeyEscape)
		tt.Frame()
		if !tt.Focused("放弃修改") {
			t.Fatalf("expected focus on '放弃修改' after re-triggering dirty Escape")
		}
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if w.PantryDialogOpen {
			t.Fatalf("expected Enter on focused '放弃修改' to close dirty pantry modal")
		}
	})

	t.Run("VivariumModal", func(t *testing.T) {
		w := newF3VivariumWorkspace(nil)
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ViewPantry(w)
			})
		}, 1280, 820)
		defer tt.Close()
		tt.Frame()

		w.OpenNewVivariumDialog()
		tt.Frame()
		tt.Frame()

		if !w.VivariumDialogOpen {
			t.Fatalf("expected vivarium new dialog open")
		}
		if active, _ := tt.TextInputActive(); !active {
			t.Fatalf("expected vivarium dialog to auto-focus primary cage-code input")
		}

		tt.Type("-F3")
		if !strings.HasSuffix(w.vivariumDraft.CageCode, "-F3") {
			t.Fatalf("expected CageCode suffix '-F3', got %q", w.vivariumDraft.CageCode)
		}
		revBeforeEsc := w.ensureRev().Peek()

		// 1st Escape while dirty: shows confirm bar without coarse remake & focuses "放弃修改".
		tt.KeyPress(0, ui.KeyEscape)
		tt.Frame()
		if !w.VivariumDialogOpen || !w.vivariumDirtyConfirmOpen {
			t.Fatalf("expected vivarium dirty confirm open after 1st Escape")
		}
		if w.ensureRev().Peek() != revBeforeEsc {
			t.Fatalf("vivarium dirty Escape triggered coarse remake: before=%d after=%d", revBeforeEsc, w.ensureRev().Peek())
		}
		if !tt.Focused("放弃修改") {
			t.Fatalf("expected vivarium dirty Escape to focus '放弃修改'")
		}

		// Enter on focused '放弃修改' discards and closes cleanly.
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if w.VivariumDialogOpen {
			t.Fatalf("expected Enter on focused '放弃修改' to close vivarium modal")
		}
	})
}

func TestF3SearchIMEBackspaceDoesNotLeak(t *testing.T) {
	t.Run("PantrySearch", func(t *testing.T) {
		items := []runs.PantryItem{
			{ID: "r1", Name: "DMEM 高糖培养基", Location: "4°C 冷藏架", Status: "unopened", Revision: 1},
			{ID: "r2", Name: "SYBR Green Premix", Location: "-20°C 酶盒", Status: "unopened", Revision: 1},
		}
		w := newSprint25PantryTestWorkspace(t, items, nil, nil)
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ViewPantry(w)
			})
		}, 1280, 820)
		defer tt.Close()
		tt.Frame()

		if err := tt.Click("搜索名称、货号或孔位"); err != nil {
			t.Fatalf("click pantry search: %v", err)
		}
		revBefore := w.ensureRev().Peek()
		tt.Type("DMEM")
		if w.ensureRev().Peek() != revBefore {
			t.Fatalf("typing into pantry search triggered coarse viewRev remake: before=%d after=%d", revBefore, w.ensureRev().Peek())
		}
		if w.pantrySearch != "DMEM" {
			t.Fatalf("expected pantrySearch='DMEM', got %q", w.pantrySearch)
		}
		if !tt.HasText("DMEM 高糖培养基") || tt.HasText("SYBR Green Premix") {
			t.Fatalf("expected pantry search to reactively filter to DMEM only")
		}

		// Start IME composition and fire a raw KeyBackspace (simulating leaked platform key during preedit).
		tt.Compose("gaotang", 7)
		tt.KeyPress(0, ui.KeyBackspace)
		if w.pantrySearch != "DMEM" {
			t.Fatalf("Suite 1 P1-3: raw Backspace during IME composition leaked into committed search text: got %q, want 'DMEM'", w.pantrySearch)
		}
		// Commit composition -> must preserve all committed characters + new Chinese text.
		tt.Type(" 高糖")
		if w.pantrySearch != "DMEM 高糖" {
			t.Fatalf("expected pantrySearch='DMEM 高糖' after IME commit, got %q", w.pantrySearch)
		}
	})

	t.Run("VivariumSearch", func(t *testing.T) {
		w := newF3VivariumWorkspace([]VivariumCage{
			{ID: "c1", CageCode: "C-01", Species: labsticker.AnimalMouseBlack, Strain: "C57BL/6J", MaleCount: 3, Status: "active"},
			{ID: "c2", CageCode: "C-02", Species: labsticker.AnimalRat, Strain: "SD 大鼠", MaleCount: 2, Status: "active"},
		})
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ViewPantry(w)
			})
		}, 1280, 820)
		defer tt.Close()
		tt.Frame()

		if err := tt.Click("搜笼号、品系、基因型、伦理批件或实验…"); err != nil {
			t.Fatalf("click vivarium search: %v", err)
		}
		tt.Type("C57")
		tt.Compose("laoshu", 6)
		tt.KeyPress(0, ui.KeyBackspace)
		if got := w.vivariumFilterState.Query.Peek(); got != "C57" {
			t.Fatalf("raw Backspace during vivarium search IME leaked into committed query: got %q, want 'C57'", got)
		}
		tt.Type("B")
		if got := w.vivariumFilterState.Query.Peek(); got != "C57B" {
			t.Fatalf("expected vivarium search query 'C57B', got %q", got)
		}
	})
}

func TestF3RapidDoubleClickQuickDispenseAndRestock(t *testing.T) {
	items := []runs.PantryItem{
		{ID: "r-disp", Name: "PBS 1×", Location: "4°C 冷藏架", Status: "opened", Revision: 1},
	}
	meta := map[string]PantryItemMeta{
		"r-disp": {RemainingQty: 10.0, QtyUnit: "mL", LowStockThreshold: 2.0},
	}
	w := newSprint25PantryTestWorkspace(t, items, meta, nil)
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	w.actionClockNow = func() time.Time { return now }

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 900)
	defer tt.Close()
	tt.Frame()

	w.OpenPantryDetail(items[0])
	// Expand compliance/stock section so "- 记领用 1 份" and "+ 记入库 5 份" are visible in dialog.
	w.pantryS5().moreComplianceOpen = true
	w.Invalidate()
	tt.Frame()
	tt.Frame()

	// Rapid double-click (20ms apart) on "- 记领用 1 份" must deduct exactly 1.0 (NOT 2.0).
	if err := tt.Click("- 记领用 1 份"); err != nil {
		t.Fatalf("1st click - 记领用 1 份: %v", err)
	}
	now = now.Add(20 * time.Millisecond)
	if err := tt.Click("- 记领用 1 份"); err != nil {
		t.Fatalf("2nd rapid click - 记领用 1 份: %v", err)
	}
	if w.pantryDraftMeta.RemainingQty != 9.0 {
		t.Fatalf("Suite 1 P0-6: rapid double-click on '- 记领用 1 份' deducted wrong amount: got RemainingQty=%.1f, want 9.0", w.pantryDraftMeta.RemainingQty)
	}
	if len(w.pantryDraftMeta.StockLedger) != 1 {
		t.Fatalf("expected 1 ledger entry after rapid double-click, got %d", len(w.pantryDraftMeta.StockLedger))
	}

	// After cooldown (>350ms), a deliberate click works normally.
	now = now.Add(400 * time.Millisecond)
	if err := tt.Click("- 记领用 1 份"); err != nil {
		t.Fatalf("post-cooldown click - 记领用 1 份: %v", err)
	}
	if w.pantryDraftMeta.RemainingQty != 8.0 {
		t.Fatalf("expected post-cooldown click to deduct to 8.0, got %.1f", w.pantryDraftMeta.RemainingQty)
	}

	// Rapid double-click (20ms apart) on "+ 记入库 5 份" must add exactly 5.0 (NOT 10.0).
	if err := tt.Click("+ 记入库 5 份"); err != nil {
		t.Fatalf("1st click + 记入库 5 份: %v", err)
	}
	now = now.Add(20 * time.Millisecond)
	if err := tt.Click("+ 记入库 5 份"); err != nil {
		t.Fatalf("2nd rapid click + 记入库 5 份: %v", err)
	}
	if w.pantryDraftMeta.RemainingQty != 13.0 {
		t.Fatalf("rapid double-click on '+ 记入库 5 份' added wrong amount: got %.1f, want 13.0", w.pantryDraftMeta.RemainingQty)
	}
}

func TestF3VivariumZeroUntrackedReadsAndLiveFiltering(t *testing.T) {
	cages := make([]VivariumCage, 0, 8)
	for i := 1; i <= 8; i++ {
		st := "active"
		sp := labsticker.AnimalMouseBlack
		strain := "C57BL/6J"
		if i%3 == 0 {
			st = "in_study"
			sp = labsticker.AnimalRat
			strain = "SD 大鼠"
		}
		cages = append(cages, VivariumCage{
			ID:        fmt.Sprintf("cg-%d", i),
			CageCode:  fmt.Sprintf("C-%02d", i),
			Species:   sp,
			Strain:    strain,
			Room:      "SPF-01",
			MaleCount: 3,
			WeightG:   22.5,
			Status:    st,
		})
	}
	w := newF3VivariumWorkspace(cages)

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ViewPantry(w)
		})
	}, 1280, 820)
	defer tt.Close()
	tt.Frame()

	// Exercise live search filtering, saved view switching, SidePeek, and batch-split dialog.
	if err := tt.Click("搜笼号、品系、基因型、伦理批件或实验…"); err != nil {
		t.Fatalf("click vivarium search: %v", err)
	}
	tt.Type("SD")
	if !tt.HasText("C-03") || tt.HasText("C-01") {
		t.Fatalf("expected live search 'SD' to show C-03 and hide C-01")
	}

	// Clear query and open new cage dialog (renders renderVivariumBatchSplitSection).
	w.vivariumFilterState.Query.Set("")
	tt.Frame()
	if !tt.HasText("C-01") {
		t.Fatalf("expected clearing search to restore C-01")
	}

	w.OpenNewVivariumDialog()
	tt.Frame()
	tt.Frame()

	if bad := filterToolsUntracked(tt.Untracked()); len(bad) > 0 {
		t.Fatalf("Suite 4 REACT-02: expected 0 Untracked reads in internal/tools/, got %d: %v", len(bad), bad)
	}
}

func TestF3MobileZeroCountFilterPillsHidden(t *testing.T) {
	t.Run("MobilePantry", func(t *testing.T) {
		items := []runs.PantryItem{
			{ID: "p1", Name: "DMEM 高糖", Location: "4°C 冷藏架", PurchasedOn: "2026-10-01", ExpiresOn: "2028-10-01", Status: "unopened", Revision: 1},
			{ID: "p2", Name: "DPBS 缓冲液", Location: "4°C 冷藏架", PurchasedOn: "2026-10-01", ExpiresOn: "2028-10-01", Status: "unopened", Revision: 1},
		}
		meta := map[string]PantryItemMeta{
			"p1": {RemainingQty: 500, QtyUnit: "mL", LowStockThreshold: 50},
			"p2": {RemainingQty: 500, QtyUnit: "mL", LowStockThreshold: 50},
		}
		w := newSprint25PantryTestWorkspace(t, items, meta, nil)
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ViewPantry(w)
			})
		}, 375, 667)
		defer tt.Close()
		tt.Frame()

		// Non-zero pills must be visible.
		for _, want := range []string{"全部 (2)", "4°C (2)"} {
			if !tt.HasText(want) {
				t.Fatalf("expected mobile pantry filter pill %q, texts=%v", want, tt.Texts())
			}
		}
		// Zero-count inactive pills must be hidden on mobile (GEO-05).
		for _, hidden := range []string{"-80°C (0)", "-20°C (0)", "-196°C 液氮 (0)", "常温避光 (0)", "临期 (0)", "已过期 (0)", "低库存 (0)"} {
			if tt.HasText(hidden) {
				t.Fatalf("Suite 4 GEO-05: mobile pantry must hide zero-count pill %q, texts=%v", hidden, tt.Texts())
			}
		}

		// If a zero-count pill IS actively selected, keep it visible so user can see/clear it.
		w.pantryZoneFilter = "near_expiry"
		w.Invalidate()
		tt.Frame()
		if !tt.HasText("临期 (0)") {
			t.Fatalf("expected actively selected zero-count pill '临期 (0)' to remain visible, texts=%v", tt.Texts())
		}
	})

	t.Run("MobileVivarium", func(t *testing.T) {
		w := newF3VivariumWorkspace([]VivariumCage{
			{ID: "c1", CageCode: "C-01", Species: labsticker.AnimalMouseBlack, Strain: "C57BL/6J", MaleCount: 3, Status: "active"},
			{ID: "c2", CageCode: "C-02", Species: labsticker.AnimalMouseWhite, Strain: "BALB/c", FemaleCount: 3, Status: "active"},
		})
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ViewPantry(w)
			})
		}, 375, 667)
		defer tt.Close()
		tt.Frame()

		// Non-zero pills must be visible.
		for _, want := range []string{"全部 (2)", "SPF 屏障 (2)"} {
			if !tt.HasText(want) {
				t.Fatalf("expected mobile vivarium filter pill %q, texts=%v", want, tt.Texts())
			}
		}
		// Zero-count inactive pills must be hidden on mobile (GEO-05).
		for _, hidden := range []string{"实验中 (0)", "检疫/繁育 (0)", "密度预警 (0)"} {
			if tt.HasText(hidden) {
				t.Fatalf("Suite 4 GEO-05: mobile vivarium must hide zero-count pill %q, texts=%v", hidden, tt.Texts())
			}
		}
	})
}
