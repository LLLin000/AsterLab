package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

func TestWorkerF2ColdRestartRightTabRestore(t *testing.T) {
	for _, wantTab := range []int{0, 1, 3, RightTabInspector} {
		sh := &Shell{TodayDate: "2026-12-27"}
		sh.EnsureTabs()
		sh.SetRightDrawer(true, wantTab)
		if sh.RightTab != wantTab || !sh.RightOpen {
			t.Fatalf("SetRightDrawer(true, %d) got open=%v tab=%d", wantTab, sh.RightOpen, sh.RightTab)
		}
		persisted := sh.ExportPersistState()
		if persisted.RightTab != wantTab {
			t.Fatalf("ExportPersistState().RightTab = %d, want %d", persisted.RightTab, wantTab)
		}

		restored := &Shell{TodayDate: "2026-12-27"}
		restored.RestorePersistState(persisted)
		if !restored.RightOpen || restored.RightTab != wantTab {
			t.Fatalf("RestorePersistState lost RightTab=%d: got open=%v tab=%d", wantTab, restored.RightOpen, restored.RightTab)
		}
	}
}

func TestWorkerF2FileTreeHashFilterFallbackAndDoubleClickDedup(t *testing.T) {
	// 1. '#' literal filename/title fallback alongside #tag matching.
	gelmaNode := &vault.TreeNode{
		Name:    "GelMA+10% (Batch #2) [final] & pH7.4.md",
		RelPath: "Hydrogel/GelMA+10% (Batch #2) [final] & pH7.4.md",
		Entry: &vault.FileEntry{
			RelPath: "Hydrogel/GelMA+10% (Batch #2) [final] & pH7.4.md",
			Title:   "GelMA+10% (Batch #2) [final] & pH7.4",
			Tags:    []string{"hydrogel"},
		},
	}
	biofilmNode := &vault.TreeNode{
		Name:    "biofilm_assay.md",
		RelPath: "Biofilm/biofilm_assay.md",
		Entry: &vault.FileEntry{
			RelPath: "Biofilm/biofilm_assay.md",
			Title:   "金黄色葡萄球菌生物膜检测",
			Tags:    []string{"biofilm", "plate"},
		},
	}

	if _, matched := ScoreTreeFilter(gelmaNode, "Batch #2", nil); !matched {
		t.Fatalf("expected 'Batch #2' to match filename containing literal '#2'")
	}
	if _, matched := ScoreTreeFilter(biofilmNode, "Batch #2", nil); matched {
		t.Fatalf("expected 'Batch #2' NOT to match unrelated biofilm note")
	}
	if _, matched := ScoreTreeFilter(biofilmNode, "#biofilm", nil); !matched {
		t.Fatalf("expected '#biofilm' to continue matching tag 'biofilm'")
	}
	if _, matched := ScoreTreeFilter(gelmaNode, "#biofilm", nil); matched {
		t.Fatalf("expected '#biofilm' NOT to match hydrogel note")
	}

	// 2. Rapid double-click on 新建笔记 creates exactly 1 note, and typing in filter
	// produces 0 Untracked reads in file_tree.go.
	created := 0
	var sh *Shell
	sh = &Shell{
		TodayDate: "2026-12-27",
		VaultTree: &vault.TreeNode{
			IsDir: true,
			Children: []*vault.TreeNode{
				{
					Name:     "Hydrogel",
					RelPath:  "Hydrogel",
					IsDir:    true,
					Children: []*vault.TreeNode{gelmaNode},
				},
				{
					Name:     "Biofilm",
					RelPath:  "Biofilm",
					IsDir:    true,
					Children: []*vault.TreeNode{biofilmNode},
				},
			},
		},
		OnVaultCreateFile: func(parent, _ string) {
			created++
			rel := fmt.Sprintf("新建实验_%d.md", created)
			sh.OpenFileInPane(defaultPaneID, rel, rel, ModeEdit, true)
		},
	}
	sh.EnsureTabs()

	tt := ui.NewTesterWith(func() {
		sh.RenderSplitView()
	}, 1280, 800, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()

	// Fire two back-to-back clicks (<350ms apart) on 新建笔记 (Ctrl+N).
	if err := tt.Click("新建笔记 (Ctrl+N)"); err != nil {
		t.Fatalf("failed to click 新建笔记 (Ctrl+N): %v", err)
	}
	tt.Frame()
	if err := tt.Click("新建笔记 (Ctrl+N)"); err != nil {
		t.Fatalf("failed to perform second click on 新建笔记 (Ctrl+N): %v", err)
	}
	tt.Frame()
	if created != 1 {
		t.Fatalf("rapid double-click created %d notes, want 1", created)
	}

	// Update tree filter query reactively via signal and verify zero Untracked reads in file_tree.go.
	filterSig := sh.signalPool().String("tree-filter-query", &sh.TreeFilterQuery)
	filterSig.Set("生物膜")
	tt.Frame()
	if sh.TreeFilterQuery != "生物膜" {
		t.Fatalf("expected TreeFilterQuery synced to 生物膜, got %q", sh.TreeFilterQuery)
	}
	for _, u := range tt.Untracked() {
		if strings.Contains(u, "file_tree.go") {
			t.Fatalf("unexpected Untracked read in file_tree.go: %s", u)
		}
	}
}

func TestWorkerF2GlobalF2RenameShortcut(t *testing.T) {
	note := &vault.TreeNode{
		Name:    "GelMA_pH7.2.md",
		RelPath: "Hydrogel/GelMA_pH7.2.md",
		Entry: &vault.FileEntry{
			RelPath: "Hydrogel/GelMA_pH7.2.md",
			Title:   "GelMA pH7.2",
		},
	}
	sh := &Shell{
		TodayDate: "2026-12-27",
		VaultTree: &vault.TreeNode{
			IsDir: true,
			Children: []*vault.TreeNode{
				{
					Name:     "Hydrogel",
					RelPath:  "Hydrogel",
					IsDir:    true,
					Children: []*vault.TreeNode{note},
				},
			},
		},
	}
	sh.EnsureTabs()
	sh.OpenFileInPane(defaultPaneID, note.RelPath, note.Entry.Title, ModeEdit, true)

	if ok := sh.triggerTreeRenameShortcut(); !ok {
		t.Fatalf("expected triggerTreeRenameShortcut to activate inline rename for active file")
	}
	if sh.renamingRelPath != note.RelPath || sh.renameDraft != note.Name {
		t.Fatalf("unexpected inline rename state: rel=%q draft=%q", sh.renamingRelPath, sh.renameDraft)
	}
}

func TestWorkerF2CommandPaletteEscapeFocusRestore(t *testing.T) {
	sh := &Shell{
		TodayDate: "2026-12-27",
	}
	sh.EnsureTabs()

	var rootCtx *ui.Context
	tt := ui.NewTesterWith(func() {
		rootCtx = ui.Current()
		sh.RenderSplitView()
	}, 1280, 800, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()

	// Focus a tab button before opening the command palette.
	if err := tt.Click("标签:主页"); err != nil {
		t.Fatalf("failed to click 主页 tab to establish focus: %v", err)
	}
	tt.Frame()
	if rootCtx == nil || !rootCtx.Root().FocusWithin() {
		t.Fatalf("expected focus inside shell root before opening palette")
	}

	sh.openPalette("commands")
	tt.Frame()
	tt.Frame()
	if !sh.PaletteOpen {
		t.Fatalf("expected PaletteOpen=true after openPalette")
	}

	// Dismiss palette via Escape and verify focus is restored (not <NONE>).
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if sh.PaletteOpen {
		t.Fatalf("expected PaletteOpen=false after Escape")
	}
	if !rootCtx.Root().FocusWithin() {
		t.Fatalf("expected focus restored inside shell root after Escape, got <NONE>")
	}
}

func TestWorkerF2CalendarToolbarBreakpointAndNoOverlap(t *testing.T) {
	prevDensity := theme.ActiveDensity()
	defer theme.SetActiveDensity(prevDensity)

	// Breakpoint checks across densities and modes:
	// 1024@1.5x -> ~682dp window -> ~400dp center; 1440 dual max sidebars -> ~600dp center.
	for _, d := range []string{theme.DensityCompact, theme.DensityDefault, theme.DensityComfortable} {
		theme.SetActiveDensity(d)
		tok := theme.GetTokens(theme.LightTheme())
		for _, mode := range []int{0, 1, 2} {
			if !isCalendarToolbarNarrow(600, mode, tok) {
				t.Fatalf("expected 600dp calendar toolbar narrow (density=%s mode=%d)", d, mode)
			}
			if !isCalendarToolbarNarrow(682, mode, tok) {
				t.Fatalf("expected 682dp calendar toolbar narrow (density=%s mode=%d)", d, mode)
			}
		}
		if isCalendarToolbarNarrow(1180, 0, tok) {
			t.Fatalf("expected 1180dp wide month toolbar to remain single-row (density=%s)", d)
		}
	}

	// Headless geometry tests:
	// (A) 1024x720 Week view across all 3 densities (compact/default/comfortable)
	// (B) 1440x900 Week view with both sidebars dragged wide (left=360, right=420 -> ~600dp center)
	type vpCase struct {
		name    string
		w, h    float32
		density string
		right   bool
		leftW   float32
		rightW  float32
	}
	cases := []vpCase{
		{name: "1024_compact", w: 1024, h: 720, density: theme.DensityCompact},
		{name: "1024_default", w: 1024, h: 720, density: theme.DensityDefault},
		{name: "1024_comfortable", w: 1024, h: 720, density: theme.DensityComfortable},
		{name: "1440_dual_max_sidebars", w: 1440, h: 900, density: theme.DensityDefault, right: true, leftW: 360, rightW: 420},
	}
	for _, tc := range cases {
		theme.SetActiveDensity(tc.density)
		sh := &Shell{
			TodayDate:            "2026-12-27",
			CalendarMode:         1,
			RightOpen:            tc.right,
			OnCreateForDate:      func(string) {},
			OnOpenTemplatePicker: func(string) {},
		}
		if tc.leftW > 0 {
			sh.ensureLeftSidebarWidthSignal().Set(tc.leftW)
		}
		if tc.rightW > 0 {
			rightSig, _ := sh.ensureRightDrawerWidthSignal()
			rightSig.Set(tc.rightW)
		}
		sh.EnsureTabs()
		sh.OpenCalendarTab()

		tt := ui.NewTesterWith(func() {
			sh.RenderSplitView()
		}, tc.w, tc.h, ui.TesterOptions{})
		tt.Frame()
		tt.Frame()

		segRect, okSeg := tt.Find("日")
		todayRect, okToday := tt.Find("今天")
		newRect, okNew := tt.Find("+ 新建实验")
		moreRect, okMore := tt.Find("更多创建方式")
		tt.Close()
		if !okSeg || !okToday || !okNew || !okMore {
			t.Fatalf("%s: expected calendar toolbar controls present: okSeg=%v okToday=%v okNew=%v okMore=%v", tc.name, okSeg, okToday, okNew, okMore)
		}
		if rectsOverlap(segRect, todayRect) {
			t.Fatalf("%s: calendar toolbar collision between mode switcher %+v and 今天 %+v", tc.name, segRect, todayRect)
		}
		if newRect.X+newRect.W > tc.w+0.5 || moreRect.X+moreRect.W > tc.w+0.5 {
			t.Fatalf("%s: calendar toolbar actions clipped off-screen: new=%+v more=%+v", tc.name, newRect, moreRect)
		}
	}
}

func rectsOverlap(a, b ui.Rect) bool {
	return a.W > 0 && a.H > 0 && b.W > 0 && b.H > 0 &&
		a.X < b.X+b.W && b.X < a.X+a.W &&
		a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

func TestWorkerF2MobileCalendarDayTwoLaneAndAgendaWrap(t *testing.T) {
	sh := &Shell{
		TodayDate:      "2026-12-27",
		CalendarCursor: "2026-12-27",
		CalendarMode:   2, // Day view
		Experiments: []ExperimentItem{
			{
				ID:          "exp-a",
				FilePath:    "A/exp_a.md",
				Title:       "细胞传代实验 A",
				Date:        "2026-12-27",
				StartHour:   9,
				DurationMin: 60,
				DaySteps: []CalendarDayStep{
					{
						StepID:      "step-a1",
						Title:       "胰酶消化与计数",
						DateYMD:     "2026-12-27",
						AtHHMM:      "09:00",
						StartMin:    540,
						HasDuration: true,
						DurationMin: 60,
						ActionKind:  "hands_on",
					},
				},
			},
			{
				ID:          "exp-b",
				FilePath:    "B/exp_b.md",
				Title:       "凝胶交联实验 B",
				Date:        "2026-12-27",
				StartHour:   9,
				DurationMin: 90,
				DaySteps: []CalendarDayStep{
					{
						StepID:      "step-b1",
						Title:       "UV 光交联固化",
						DateYMD:     "2026-12-27",
						AtHHMM:      "09:00",
						StartMin:    540,
						HasDuration: true,
						DurationMin: 90,
						ActionKind:  "wait",
					},
				},
			},
		},
	}
	sh.EnsureTabs()
	sh.OpenCalendarTab()

	tt := ui.NewTesterWith(func() {
		sh.RenderSplitView()
	}, 375, 667, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	// Both parallel lanes' step titles must be visible with non-zero width (never starved to 0px).
	titleA, okA := tt.Find("胰酶消化与计数")
	titleB, okB := tt.Find("UV 光交联固化")
	if !okA || !okB {
		t.Fatalf("expected both parallel day-view step titles rendered at 375x667: okA=%v okB=%v", okA, okB)
	}
	if titleA.W < 40 || titleB.W < 40 {
		t.Fatalf("expected readable non-starved step titles, got A=%+v B=%+v", titleA, titleB)
	}

	// Switch to mobile 3-day agenda (CalendarMode=1) and verify date header never wraps onto 2 lines.
	sh.CalendarMode = 1
	sh.Invalidate()
	tt.Frame()
	tt.Frame()
	dayHeader, okDay := tt.Find("12月27日 · 周日")
	if !okDay {
		t.Fatalf("expected mobile 3-day agenda date header '12月27日 · 周日'")
	}
	if dayHeader.H > 28 {
		t.Fatalf("expected single-line mobile 3-day agenda date header, got height=%.1f rect=%+v", dayHeader.H, dayHeader)
	}
}

func TestWorkerF2CSVPreviewStickyHeaderFooterAndRightDrawerSummary(t *testing.T) {
	tmp := t.TempDir()
	csvAbs := filepath.Join(tmp, "plate_5000.csv")
	var sb strings.Builder
	sb.WriteString("Well,Sample,OD450,OD600,Temp_C,Conc_uM,Note\n")
	for i := 1; i <= 200; i++ {
		sb.WriteString(fmt.Sprintf("A%02d,Sample_%03d,0.%03d,0.%03d,37.0,%d,ok\n", i, i, i%900, (i*3)%900, i*2))
	}
	if err := os.WriteFile(csvAbs, []byte(sb.String()), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	data := LoadFilePreview("data/plate_5000.csv", csvAbs, nil)
	if len(data.Rows) != MaxCSVPreviewRows || data.TotalRows != 200 {
		t.Fatalf("expected initial 50/200 CSV rows, got %d/%d", len(data.Rows), data.TotalRows)
	}

	var sh *Shell
	sh = &Shell{
		TodayDate: "2026-12-27",
		RightOpen: true,
		RightTab:  0,
		// Seed stale Markdown outline steps from a previously viewed .md note.
		OutlineSteps: []OutlineItem{
			{ID: "stale-step-1", Title: "旧实验残留步骤"},
		},
		RenderTabContent: func(_ *PaneNode, tab WorkspaceTab) {
			if tab.Kind == TabFile && tab.FilePath == "data/plate_5000.csv" {
				sh.RenderFilePreview(theme.GetTokens(ui.Current().Theme()), data)
			}
		},
	}
	sh.EnsureTabs()
	sh.OpenFileInPane(defaultPaneID, "data/plate_5000.csv", "plate_5000.csv", ModeEdit, true)

	tt := ui.NewTesterWith(func() {
		sh.RenderSplitView()
	}, 1280, 800, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()
	tt.Frame()

	// Right drawer must display 文件概览 and MUST NOT show stale Markdown step title.
	if _, ok := tt.Find("文件概览"); !ok {
		t.Fatalf("expected right drawer to show 文件概览 for CSV tab")
	}
	if _, stale := tt.Find("旧实验残留步骤"); stale {
		t.Fatalf("stale Markdown outline leaked into right drawer on CSV tab")
	}

	// Footer caption & Load More button must be visible.
	if _, ok := tt.Find("仅展示前 50 行 · 共 200 行（只读预览）"); !ok {
		t.Fatalf("expected initial CSV preview footer text")
	}
	if err := tt.Click("加载更多 (+100 行)"); err != nil {
		t.Fatalf("failed to click 加载更多 (+100 行): %v", err)
	}
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("仅展示前 150 行 · 共 200 行（只读预览）"); !ok {
		t.Fatalf("expected expanded 150-row CSV footer text after clicking Load More")
	}
	if err := tt.Click("重置 50 行"); err != nil {
		t.Fatalf("failed to click 重置 50 行: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("仅展示前 50 行 · 共 200 行（只读预览）"); !ok {
		t.Fatalf("expected reset 50-row CSV footer text")
	}
}

func TestWorkerF2HomeDeduplicateTodayOverdue(t *testing.T) {
	now := time.Date(2026, 12, 27, 15, 0, 0, 0, time.Local)
	today := time.Date(2026, 12, 27, 0, 0, 0, 0, time.Local)
	earlierEntry := vault.AgendaEntry{
		RelPath:        "Biofilm/assay.md",
		DocTitle:       "生物膜染色",
		DocDate:        "2026-12-27",
		StepID:         "step-morning",
		StepTitle:      "上午固定步骤",
		PlannedAt:      time.Date(2026, 12, 27, 9, 0, 0, 0, time.Local),
		TimeConstraint: "at",
		ChecksTotal:    1,
	}
	upcomingEntry := vault.AgendaEntry{
		RelPath:        "Biofilm/assay.md",
		DocTitle:       "生物膜染色",
		DocDate:        "2026-12-27",
		StepID:         "step-evening",
		StepTitle:      "下午成像步骤",
		PlannedAt:      time.Date(2026, 12, 27, 16, 0, 0, 0, time.Local),
		TimeConstraint: "at",
		ChecksTotal:    1,
	}
	exps := []ExperimentItem{
		{
			ID:           "biofilm-assay",
			FilePath:     "Biofilm/assay.md",
			Title:        "生物膜染色",
			Date:         "2026-12-27",
			StartTimeSet: true,
			StartHour:    9,
			DurationMin:  60,
			DaySteps: []CalendarDayStep{
				{
					StepID:      "step-morning",
					Title:       "上午固定步骤",
					DateYMD:     "2026-12-27",
					AtHHMM:      "09:00",
					StartMin:    540,
					HasDuration: true,
					DurationMin: 60,
				},
				{
					StepID:      "step-evening",
					Title:       "下午成像步骤",
					DateYMD:     "2026-12-27",
					AtHHMM:      "16:00",
					StartMin:    960,
					HasDuration: true,
					DurationMin: 60,
				},
			},
		},
	}

	// Path 1: Cached TodayAgenda fallback (earlier step promoted from TodayActions -> OverdueIncomplete).
	sh := &Shell{
		TodayDate:   "2026-12-27",
		HomeDate:    "2026-12-27",
		Experiments: exps,
		TodayAgenda: vault.TodayAgendaProjection{
			TodayActions:      []vault.AgendaEntry{earlierEntry, upcomingEntry},
			OverdueIncomplete: []vault.AgendaEntry{earlierEntry},
		},
	}
	proj := sh.resolveHomeAgenda(today, now)
	if len(proj.OverdueIncomplete) != 1 || proj.OverdueIncomplete[0].StepID != "step-morning" {
		t.Fatalf("expected earlier today step in OverdueIncomplete, got %+v", proj.OverdueIncomplete)
	}
	if len(proj.DateActions) != 1 || proj.DateActions[0].StepID != "step-evening" {
		t.Fatalf("expected earlier today step deduplicated out of DateActions, got %+v", proj.DateActions)
	}

	// Path 2: Live HomeAgendaForDate returning duplicate in both DateActions & OverdueIncomplete.
	sh.HomeAgendaForDate = func(targetDate, _ time.Time) vault.DayAgendaProjection {
		return vault.DayAgendaProjection{
			TargetDate:        "2026-12-27",
			DateActions:       []vault.AgendaEntry{earlierEntry, upcomingEntry},
			OverdueIncomplete: []vault.AgendaEntry{earlierEntry},
		}
	}
	proj2 := sh.resolveHomeAgenda(today, now)
	if len(proj2.OverdueIncomplete) != 1 || proj2.OverdueIncomplete[0].StepID != "step-morning" {
		t.Fatalf("live path: expected earlier today step in OverdueIncomplete, got %+v", proj2.OverdueIncomplete)
	}
	if len(proj2.DateActions) != 1 || proj2.DateActions[0].StepID != "step-evening" {
		t.Fatalf("live path: expected earlier today step deduplicated out of DateActions, got %+v", proj2.DateActions)
	}
}

func TestWorkerF2MobileSignalsZeroOwnedWritesAndAccessibleSplitters(t *testing.T) {
	sh := &Shell{
		TodayDate:         "2026-12-27",
		CalendarMode:      0,
		RightOpen:         true,
		RightTab:          0,
		VaultSettingsOpen: false,
	}
	sh.EnsureTabs()
	sh.OpenCalendarTab()

	tt := ui.NewTesterWith(func() {
		sh.RenderSplitView()
	}, 1280, 800, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()

	// Exercise external CalendarMode switches (which previously triggered mobile.go:162 OwnedWrites).
	sh.CalendarMode = 1
	sh.Invalidate()
	tt.Frame()
	sh.CalendarMode = 2
	sh.Invalidate()
	tt.Frame()
	sh.CalendarMode = 0
	sh.Invalidate()
	tt.Frame()

	for _, w := range tt.OwnedWrites() {
		if strings.Contains(w, "mobile.go") {
			t.Fatalf("unexpected OwnedWrites in mobile.go: %s", w)
		}
	}

	// Verify RoleSplitter dividers carry distinct Chinese accessible names (zero hardcoded "Divider").
	if _, ok := tt.Find("左侧边栏分隔线"); !ok {
		t.Fatalf("expected accessible splitter label '左侧边栏分隔线'")
	}
	if _, ok := tt.Find("右侧抽屉分隔线"); !ok {
		t.Fatalf("expected accessible splitter label '右侧抽屉分隔线'")
	}
	if _, bad := tt.Find("Divider"); bad {
		t.Fatalf("found legacy hardcoded 'Divider' splitter label")
	}

	// Open settings and verify close button is present.
	sh.VaultSettingsOpen = true
	sh.Invalidate()
	tt.Frame()
	if _, ok := tt.Find("关闭设置"); !ok {
		t.Fatalf("expected 关闭设置 button in settings dialog")
	}
}
