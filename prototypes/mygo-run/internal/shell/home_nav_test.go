package shell

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/vault"
)

func TestTabHomeWorkbenchEnumAndSingletonLifecycle(t *testing.T) {
	if TabCalendar != 0 || TabFile != 1 || TabPantry != 2 || TabHome != 3 || TabWorkbench != 4 {
		t.Fatalf("unexpected TabKind enum values: cal=%d file=%d pantry=%d home=%d wb=%d",
			TabCalendar, TabFile, TabPantry, TabHome, TabWorkbench)
	}

	var wbCalls []string
	s := &Shell{
		TodayDate: "2026-12-06",
		OnOpenWorkbench: func(toolID, subTarget string) {
			wbCalls = append(wbCalls, toolID+":"+subTarget)
		},
	}
	s.EnsureTabs()

	// New vaults default to pinned non-closable TabHome.
	cur := s.ActiveTab()
	if cur == nil || cur.Kind != TabHome || !cur.Pinned || cur.ID != homeTabID {
		t.Fatalf("new vault should default to pinned TabHome, got %+v", cur)
	}
	s.CloseTabInPane(s.ActivePaneID, homeTabID)
	s.TogglePinTab(s.ActivePaneID, homeTabID)
	if cur := s.ActiveTab(); cur == nil || cur.Kind != TabHome || !cur.Pinned {
		t.Fatalf("TabHome must remain pinned and non-closable, got %+v", cur)
	}

	// TabCalendar is global singleton and closable.
	s.OpenCalendarTab()
	if cur := s.ActiveTab(); cur == nil || cur.Kind != TabCalendar || cur.Pinned {
		t.Fatalf("expected closable TabCalendar active, got %+v", cur)
	}
	s.CloseTabInPane(s.ActivePaneID, calendarTabID)
	if s.findTabInTree(calendarTabID) != nil {
		t.Fatalf("expected TabCalendar to be closable")
	}

	// TabWorkbench shares global singleton with TabPantry across split panes.
	s.OpenWorkbench("plate", "")
	if cur := s.ActiveTab(); cur == nil || cur.Kind != TabWorkbench || cur.ID != pantryTabID {
		t.Fatalf("expected TabWorkbench active on pantry singleton ID, got %+v", cur)
	}
	s.OpenFileInPane(s.ActivePaneID, "proj/a.md", "实验 A", ModeEdit, false)
	s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
		Kind: TabFile, Title: "实验 A", FilePath: "proj/a.md", Mode: ModeSource,
	}, "right")
	if s.leafCount() != 2 {
		t.Fatalf("expected TabFile allowed in 2 split panes, got %d leaves", s.leafCount())
	}

	// Calling OpenPantryTab and OpenWorkbench from second pane focuses the single workbench tab.
	s.OpenPantryTab()
	s.OpenWorkbench("pantry", "box:box-1")
	wbCount := 0
	var countTabs func(n *PaneNode)
	countTabs = func(n *PaneNode) {
		if n == nil {
			return
		}
		if n.isLeaf() {
			for _, tb := range n.Tabs {
				if isWorkbenchTabKind(tb.Kind) {
					wbCount++
				}
			}
			return
		}
		countTabs(n.First)
		countTabs(n.Second)
	}
	countTabs(s.RootPane)
	if wbCount != 1 {
		t.Fatalf("expected global singleton workbench/pantry tab count=1, got %d", wbCount)
	}
	if len(wbCalls) != 2 || wbCalls[0] != "plate:" || wbCalls[1] != "pantry:box:box-1" {
		t.Fatalf("unexpected OnOpenWorkbench calls: %v", wbCalls)
	}
}

func TestRestorePersistStateLegacyWorkspaceMigration(t *testing.T) {
	legacy := WorkspacePersistState{
		ActivePaneID: "pane-2",
		RootPane: &PaneNode{
			ID:       "split-1",
			Vertical: false,
			Ratio:    50,
			First: &PaneNode{
				ID:          "pane-1",
				ActiveTabID: "file-a",
				Tabs: []WorkspaceTab{
					{ID: "calendar", Kind: TabCalendar, Title: "实验日程", Pinned: true},
					{ID: "file-a", Kind: TabFile, Title: "实验 A", FilePath: "proj/a.md", Mode: ModeEdit},
				},
			},
			Second: &PaneNode{
				ID:          "pane-2",
				ActiveTabID: "file-b",
				Tabs: []WorkspaceTab{
					{ID: "file-b", Kind: TabFile, Title: "实验 B", FilePath: "proj/b.md", Mode: ModeLab},
				},
			},
		},
	}

	s := &Shell{TodayDate: "2026-12-06"}
	repaired := s.RestorePersistState(legacy)
	if !repaired {
		t.Fatalf("expected legacy workspace restore to report migration")
	}
	if s.leafCount() != 2 || s.ActivePaneID != "pane-2" {
		t.Fatalf("split tree or ActivePaneID changed: leaves=%d activePane=%q", s.leafCount(), s.ActivePaneID)
	}
	p1 := s.findPane("pane-1")
	p2 := s.findPane("pane-2")
	if p1 == nil || p2 == nil {
		t.Fatalf("missing split panes after restore")
	}
	if len(p1.Tabs) != 3 || p1.Tabs[0].Kind != TabHome || !p1.Tabs[0].Pinned {
		t.Fatalf("expected pinned TabHome prepended to first leaf pane, got %+v", p1.Tabs)
	}
	if p1.ActiveTabID != "file-a" || p2.ActiveTabID != "file-b" {
		t.Fatalf("restored ActiveTabID changed: p1=%q p2=%q", p1.ActiveTabID, p2.ActiveTabID)
	}
	if cur := s.ActiveTab(); cur == nil || cur.ID != "file-b" {
		t.Fatalf("expected active tab preserved as file-b, got %+v", cur)
	}
	// Migrated legacy TabCalendar becomes closable.
	s.CloseTabInPane("pane-1", calendarTabID)
	if s.findTabInTree(calendarTabID) != nil {
		t.Fatalf("expected migrated legacy TabCalendar to be closable")
	}
}

func TestTabBarPlusDoubleClickAndShortcuts(t *testing.T) {
	createdDate := "SENTINEL"
	createdCalls := 0
	s := &Shell{
		TodayDate: "2026-12-06",
		OnVaultCreateFile: func(folderRel, dateYMD string) {
			createdCalls++
			createdDate = dateYMD
		},
	}
	s.EnsureTabs()
	s.OpenFileInPane(s.ActivePaneID, "proj/exp.md", "测试实验", ModeEdit, false)
	if s.ActiveTab().Kind != TabFile {
		t.Fatalf("expected TabFile active")
	}

	tt := render(s.RenderSplitView, 1280, 820)
	tt.Frame()

	// Trailing '+' focuses global TabHome instead of creating a file or duplicate Home tab.
	if err := tt.Click("回到主页"); err != nil {
		t.Fatalf("click trailing + button: %v", err)
	}
	tt.Frame()
	if s.ActiveTab().Kind != TabHome || createdCalls != 0 {
		t.Fatalf("expected + to focus TabHome without creating file; tab=%+v created=%d", s.ActiveTab(), createdCalls)
	}

	// Switch back to file tab and verify blank tab-bar double-click focuses global TabHome.
	s.OpenFileInPane(s.ActivePaneID, "proj/exp.md", "测试实验", ModeEdit, false)
	s.Invalidate()
	tt.Frame()
	if blankBox, ok := tt.Find("tab-bar-blank-" + s.ActivePaneID); ok && blankBox.W > 4 {
		cx, cy := blankBox.X+blankBox.W/2, blankBox.Y+blankBox.H/2
		tt.ClickAt(ui.Point{X: cx, Y: cy})
		tt.ClickAt(ui.Point{X: cx, Y: cy})
		tt.Frame()
		if s.ActiveTab().Kind != TabHome {
			t.Fatalf("expected blank tab-bar double-click to focus TabHome, got %+v", s.ActiveTab())
		}
	}

	// Ctrl+N creates a blank experiment with empty scheduled_date.
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	if createdCalls != 1 || createdDate != "" {
		t.Fatalf("expected Ctrl+N to create blank experiment with empty date, calls=%d date=%q", createdCalls, createdDate)
	}

	// Ctrl+O / Ctrl+K / Ctrl+P / Ctrl+Shift+F preserve semantics.
	tt.Key(ui.Cmd, ui.KeyO)
	tt.Frame()
	if !s.PaletteOpen || s.PaletteMode != "" {
		t.Fatalf("expected Ctrl+O to open Quick Switcher all tab, open=%v mode=%q", s.PaletteOpen, s.PaletteMode)
	}
	s.PaletteOpen = false
	s.Invalidate()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !s.PaletteOpen || s.PaletteMode != "commands" {
		t.Fatalf("expected Ctrl+K to open Command Palette, open=%v mode=%q", s.PaletteOpen, s.PaletteMode)
	}
	s.PaletteOpen = false
	s.Invalidate()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyP)
	tt.Frame()
	if !s.PaletteOpen || s.PaletteMode != "commands" {
		t.Fatalf("expected Ctrl+P to open Command Palette, open=%v mode=%q", s.PaletteOpen, s.PaletteMode)
	}
	s.PaletteOpen = false
	s.Invalidate()
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	if !s.GlobalSearchOpen {
		t.Fatalf("expected Ctrl+Shift+F to open Global Search")
	}
}

func makeSampleHomeShell() *Shell {
	loc := time.FixedZone("CST", 8*3600)
	return &Shell{
		TodayDate:    "2026-12-06",
		HomeDate:     "2026-12-06",
		VaultFolders: []string{"抗菌评价", "细胞毒性"},
		VaultFiles: []vault.FileEntry{
			{RelPath: "抗菌评价/biofilm.md", Name: "biofilm", Folder: "抗菌评价", Title: "Biofilm · 染色记录", Date: "2026-12-04", Status: "in_progress", ModTime: time.Date(2026, 12, 6, 9, 30, 0, 0, loc)},
			{RelPath: "抗菌评价/mic.md", Name: "mic", Folder: "抗菌评价", Title: "万古霉素 MIC 梯度测定", Date: "2026-12-06", Status: "in_progress", ModTime: time.Date(2026, 12, 6, 8, 15, 0, 0, loc)},
			{RelPath: "细胞毒性/cck8.md", Name: "cck8", Folder: "细胞毒性", Title: "L929 CCK-8 细胞活力测定", Date: "2026-12-06", Status: "planned", ModTime: time.Date(2026, 12, 5, 17, 40, 0, 0, loc)},
			{RelPath: "细胞毒性/hela_pass.md", Name: "hela_pass", Folder: "细胞毒性", Title: "HeLa 传代与冻存记录", Date: "2026-12-03", Status: "completed", ModTime: time.Date(2026, 12, 3, 16, 0, 0, 0, loc)},
			{RelPath: "templates/tpl.md", Name: "tpl", Folder: "templates", IsTemplate: true, Title: "模板不应出现在最近实验", ModTime: time.Date(2026, 12, 6, 10, 0, 0, 0, loc)},
		},
		Experiments: []ExperimentItem{
			{ID: "抗菌评价/biofilm.md", FilePath: "抗菌评价/biofilm.md", Folder: "抗菌评价", Title: "Biofilm · 染色记录", Date: "2026-12-04", Stage: StageInProgress},
			{ID: "抗菌评价/mic.md", FilePath: "抗菌评价/mic.md", Folder: "抗菌评价", Title: "万古霉素 MIC 梯度测定", Date: "2026-12-06", StartHour: 14, Stage: StageInProgress},
			{ID: "细胞毒性/cck8.md", FilePath: "细胞毒性/cck8.md", Folder: "细胞毒性", Title: "L929 CCK-8 细胞活力测定", Date: "2026-12-06", StartHour: 16, Stage: StageReady},
		},
		TodayAgenda: vault.TodayAgendaProjection{
			TodayActions: []vault.AgendaEntry{
				{
					RelPath:      "抗菌评价/mic.md",
					DocTitle:     "万古霉素 MIC 梯度测定",
					StepID:       "step-2",
					StepTitle:    "OD600 酶标仪读数",
					PlannedAt:    time.Date(2026, 12, 6, 14, 0, 0, 0, loc),
					ChecksDone:   1,
					ChecksTotal:  3,
					ResumeStepID: "step-2",
				},
			},
			OverdueIncomplete: []vault.AgendaEntry{
				{
					RelPath:      "抗菌评价/newer_ov.md",
					DocTitle:     "昨日未完实验",
					DocDate:      "2026-12-05",
					StepID:       "step-1",
					StepTitle:    "清洗固定",
					PlannedAt:    time.Date(2026, 12, 5, 16, 0, 0, 0, loc),
					ResumeStepID: "step-1",
				},
				{
					RelPath:      "抗菌评价/biofilm.md",
					DocTitle:     "Biofilm · 染色记录",
					DocDate:      "2026-12-04",
					StepID:       "step-stain",
					StepTitle:    "结晶紫染色",
					PlannedAt:    time.Date(2026, 12, 4, 10, 0, 0, 0, loc),
					ResumeStepID: "step-stain",
				},
			},
			Waiting: []vault.AgendaEntry{
				{
					RelPath:   "细胞毒性/cck8.md",
					DocTitle:  "L929 CCK-8 细胞活力测定",
					StepID:    "step-wait",
					StepTitle: "37°C 孵育 2 h",
				},
			},
			Unscheduled: []vault.DocRef{
				{RelPath: "抗菌评价/idea.md", Title: "耐药株传代方案草稿", Folder: "抗菌评价"},
			},
		},
		HomePins: []HomePinItem{
			{ID: "pin-1", Kind: "file", Target: "抗菌评价/biofilm.md", Label: "Biofilm · 染色记录"},
			{ID: "pin-2", Kind: "box", Target: "box-1", Label: "-80°C 菌株冻存盒 A1"},
			{ID: "pin-3", Kind: "file", Target: "抗菌评价/old.md", Label: "已删除对照实验", Status: "trashed"},
		},
		PantryItems: []QuickPantryItem{
			{ID: "p1", Name: "Vancomycin Stock", Status: "near_expiry", ExpiresOn: "2026-12-10"},
		},
		OnRemoveHomePin: func(string) {},
	}
}

func TestHomeResponsiveThreeTiersAndResumePriority(t *testing.T) {
	var intents []OpenExperimentIntent
	var blankCreated int
	var wbTools []string
	var removedPin string

	s := makeSampleHomeShell()
	s.OnOpenIntent = func(in OpenExperimentIntent) { intents = append(intents, in) }
	s.OnVaultCreateFile = func(folder, date string) {
		if date == "" {
			blankCreated++
		}
	}
	s.OnOpenWorkbench = func(toolID, subTarget string) {
		wbTools = append(wbTools, toolID+":"+subTarget)
	}
	s.OnRemoveHomePin = func(id string) { removedPin = id }

	// Tier 1: Wide 1360x880 -> 60/40 asymmetric two-column
	ttWide := render(s.RenderSplitView, 1360, 880)
	ttWide.Frame()
	ttWide.Frame() // second frame uses measured Bounds().W

	leftHdr, okL := ttWide.Find("今日安排")
	rightHdr, okR := ttWide.Find("台面工具")
	if !okL || !okR || rightHdr.X <= leftHdr.X+leftHdr.W {
		t.Fatalf("expected 60/40 side-by-side columns at 1360x880, left=%+v(%v) right=%+v(%v)", leftHdr, okL, rightHdr, okR)
	}

	// Verify templates excluded from Recent Experiments (while surfaced separately under 常用实验模板),
	// bottom orange alert boxes removed, fixed "+ 新建笔记", deterministic oldest overdue spotlight, and overdue deduplication.
	for _, rec := range s.homeRecentExperiments(10) {
		if rec.RelPath == "templates/tpl.md" || rec.Title == "模板不应出现在最近实验" {
			t.Fatalf("templates must not appear in recent experiments: %+v", rec)
		}
	}
	if !ttWide.HasText("常用实验模板") {
		t.Fatalf("expected dedicated 常用实验模板 section on Home dashboard")
	}
	if ttWide.HasText("需关注提醒") {
		t.Fatalf("legacy orange alert boxes (需关注提醒) must be removed")
	}
	if !ttWide.HasText("+ 新建笔记") || !ttWide.HasText("Biofilm · 染色记录") || !ttWide.HasText("结晶紫染色") {
		t.Fatalf("expected fixed + 新建笔记 and oldest overdue spotlight, texts=%q", ttWide.Texts())
	}
	if !ttWide.HasText("昨日未完实验") {
		t.Fatalf("expected remaining non-spotlight overdue item in 需要处理")
	}

	// Verify 4 bench tool tiles are in ONE horizontal row (no 4+1 wrapping)
	plateBox, okPlate := ttWide.Find("孔板")
	shelfBox, okShelf := ttWide.Find("试剂")
	if !okPlate || !okShelf || plateBox.Y != shelfBox.Y {
		t.Fatalf("expected 4 bench tools in one horizontal row without wrapping: plate=%+v(%v) shelf=%+v(%v)", plateBox, okPlate, shelfBox, okShelf)
	}

	if err := ttWide.Click("继续 →"); err != nil {
		t.Fatalf("click resume CTA: %v", err)
	}
	ttWide.Frame()
	if len(intents) != 1 || intents[0].FilePath != "抗菌评价/biofilm.md" || intents[0].StepID != "step-stain" || intents[0].Mode != OpenModeLab {
		t.Fatalf("unexpected resume intent: %+v", intents)
	}

	if err := ttWide.Click("+ 新建笔记"); err != nil {
		t.Fatalf("click + 新建笔记: %v", err)
	}
	if blankCreated != 1 {
		t.Fatalf("expected blank experiment creation without scheduled_date, count=%d", blankCreated)
	}

	if err := ttWide.Click("孔板"); err != nil {
		t.Fatalf("click 孔板 bench tool: %v", err)
	}
	if len(wbTools) == 0 || wbTools[0] != "plate:" {
		t.Fatalf("expected workbench tool plate dispatched, got %v", wbTools)
	}

	// Switch back to Home and test Week Date Strip navigation + empty state
	s.OpenHomeTab()
	ttWide.Frame()
	if err := ttWide.Click("上一周"); err != nil {
		t.Fatalf("click prev week: %v", err)
	}
	ttWide.Frame()
	if s.HomeDate != "2026-11-29" {
		t.Fatalf("expected HomeDate shifted to 2026-11-29, got %q", s.HomeDate)
	}
	if !ttWide.HasText("暂无安排") {
		t.Fatalf("expected explicit empty-date state on 2026-11-29, texts=%q", ttWide.Texts())
	}
	if err := ttWide.Click("回到今天"); err != nil {
		t.Fatalf("click 回到今天 pill: %v", err)
	}
	ttWide.Frame()
	if s.HomeDate != "2026-12-06" {
		t.Fatalf("expected 回到今天 to restore 2026-12-06, got %q", s.HomeDate)
	}
	if err := ttWide.Click("移除"); err != nil {
		t.Fatalf("click remove trashed pin: %v", err)
	}
	if removedPin != "pin-3" {
		t.Fatalf("expected OnRemoveHomePin(pin-3), got %q", removedPin)
	}

	// Quick-Jump Pill opens Ctrl+O Quick Switcher on default "全部" ("") tab
	if err := ttWide.Click("快速跳转"); err != nil {
		t.Fatalf("click 快速跳转 pill: %v", err)
	}
	ttWide.Frame()
	if !s.PaletteOpen || s.PaletteMode != "" {
		t.Fatalf("expected 快速跳转 pill to open switcher palette on 全部 (\"\"), open=%v mode=%q", s.PaletteOpen, s.PaletteMode)
	}
	s.PaletteOpen = false
	ttWide.Frame()

	// Tier 2: Medium 900x600 (left sidebar open -> contentW ~616 < 820) -> single-column
	ttMed := render(s.RenderSplitView, 900, 600)
	ttMed.Frame()
	ttMed.Frame()
	medAgenda, okML := ttMed.Find("今日安排")
	medTools, okMR := ttMed.Find("台面工具")
	if !okML || !okMR || medTools.Y <= medAgenda.Y {
		t.Fatalf("expected single-column vertical flow at 900x600, agenda=%+v(%v) tools=%+v(%v)", medAgenda, okML, medTools, okMR)
	}

	// Tier 3: Mobile 402x874 -> native mobile Home with single-line week nav
	ttMob := ui.NewTesterWith(func() {
		s.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMob.SetInsets(44, 0, 34, 0)
	ttMob.Frame()
	ttMob.Frame()
	if !ttMob.HasText("今天") || !ttMob.HasText("+ 新建笔记") || !ttMob.HasText("台面工具") {
		t.Fatalf("expected native mobile Home sections at 402x874, texts=%q", ttMob.Texts())
	}
	mobRange, okRange := ttMob.Find("11/30 – 12/06")
	mobCal, okCal := ttMob.Find("完整日历")
	if !okRange || !okCal || mobCal.Y > mobRange.Y+mobRange.H {
		t.Fatalf("expected week header on single line at 402dp mobile, range=%+v(%v) cal=%+v(%v)", mobRange, okRange, mobCal, okCal)
	}

	// Empty total agenda renders explicit empty state with next action
	emptyShell := &Shell{TodayDate: "2026-12-06", HomeDate: "2026-12-06"}
	ttEmpty := render(emptyShell.RenderSplitView, 1280, 800)
	ttEmpty.Frame()
	ttEmpty.Frame()
	if !ttEmpty.HasText("暂无安排") {
		t.Fatalf("expected explicit empty state when total==0, texts=%q", ttEmpty.Texts())
	}

	// Clicking "完整日历" opens TabCalendar
	if err := ttWide.Click("完整日历"); err != nil {
		t.Fatalf("click 完整日历: %v", err)
	}
	ttWide.Frame()
	if cur := s.ActiveTab(); cur == nil || cur.Kind != TabCalendar {
		t.Fatalf("expected 完整日历 to open TabCalendar, got %+v", cur)
	}
}

func TestHomeScreenshotsExport(t *testing.T) {
	shotDir := os.Getenv("ASTERLAB_HOME_SHOT_DIR")
	if shotDir == "" {
		t.Skip("set ASTERLAB_HOME_SHOT_DIR to export Home screenshots")
	}
	if err := os.MkdirAll(shotDir, 0o755); err != nil {
		t.Fatalf("mkdir shotDir: %v", err)
	}

	exportPNG := func(name string, tt *ui.Tester) {
		img := tt.Image()
		if img == nil {
			t.Fatalf("%s: nil image", name)
		}
		f, err := os.Create(filepath.Join(shotDir, name))
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("encode %s: %v", name, err)
		}
	}

	// 1. Wide Desktop Light 1360x880
	{
		s := makeSampleHomeShell()
		tt := ui.NewTesterWith(func() { s.RenderSplitView() }, 1360, 880, ui.TesterOptions{Dark: false})
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
		exportPNG("home_craft_wide_light_1360x880.png", tt)
	}

	// 2. Wide Desktop Dark 1360x880
	{
		s := makeSampleHomeShell()
		tt := ui.NewTesterWith(func() { s.RenderSplitView() }, 1360, 880, ui.TesterOptions{Dark: true})
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
		exportPNG("home_craft_wide_dark_1360x880.png", tt)
	}

	// 3. Medium / Narrow Desktop Light 900x600
	{
		s := makeSampleHomeShell()
		tt := ui.NewTesterWith(func() { s.RenderSplitView() }, 900, 600, ui.TesterOptions{Dark: false})
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
		exportPNG("home_craft_medium_light_900x600.png", tt)
	}

	// 4. Mobile Light 402x874
	{
		s := makeSampleHomeShell()
		tt := ui.NewTesterWith(func() { s.RenderSplitView() }, 402, 874, ui.TesterOptions{Dark: false})
		tt.SetInsets(44, 0, 34, 0)
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
		exportPNG("home_craft_mobile_light_402x874.png", tt)
	}
}
