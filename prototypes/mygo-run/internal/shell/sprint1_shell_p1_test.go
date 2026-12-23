package shell

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/vault"
)

func TestSprint1ThreePaneFloatingIslandsLightAndDark(t *testing.T) {
	for _, tc := range []struct {
		name string
		dark bool
		src  string
	}{
		{"light", false, "light"},
		{"dark", true, "dark"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Shell{
				TodayDate:   "2026-12-23",
				ThemeSource: tc.src,
				RightOpen:   true,
				RightTab:    RightTabInspector,
				VaultTree: &vault.TreeNode{
					Name:  "root",
					IsDir: true,
					Children: []*vault.TreeNode{
						{Name: "proj", IsDir: true, RelPath: "proj", Children: []*vault.TreeNode{
							{Name: "exp1.asterml", RelPath: "proj/exp1.asterml"},
						}},
					},
				},
			}
			s.EnsureTabs()
			s.SetLeftExpanded(true)

			tt := ui.NewTesterWith(func() {
				s.RenderSplitView()
			}, 1360, 840, ui.TesterOptions{Dark: tc.dark})
			tt.Frame()
			tt.Frame()

			if !tt.HasText("实验库") {
				t.Fatalf("expected left sidebar 实验库 visible, texts=%v", tt.Texts())
			}
			if !tt.HasText("模块详情") {
				t.Fatalf("expected inspector label 模块详情 (not 组件检视), texts=%v", tt.Texts())
			}
			if tt.HasText("组件检视") {
				t.Fatalf("legacy label 组件检视 must not appear in %s mode", tc.name)
			}

			// Optionally export screenshot when requested via env var for visual verification.
			if dir := os.Getenv("ASTERLAB_SPRINT1_SHOT_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0o755); err == nil {
					if f, err := os.Create(filepath.Join(dir, "three-pane-"+tc.name+".png")); err == nil {
						_ = png.Encode(f, tt.Image())
						_ = f.Close()
					}
				}
			}

			// Verify left, center, and right islands are distinct and ordered horizontally.
			leftHdr, okL := tt.Find("实验库")
			centerHdr, okC := tt.Find("今天")
			rightHdr, okR := tt.Find("模块详情")
			if !okL || !okC || !okR {
				t.Fatalf("expected all 3 pane headers found: left=%v center=%v right=%v", okL, okC, okR)
			}
			if !(leftHdr.X+leftHdr.W < centerHdr.X && centerHdr.X+centerHdr.W < rightHdr.X) {
				t.Fatalf("expected 3 non-overlapping panes left→center→right: L=%+v C=%+v R=%+v", leftHdr, centerHdr, rightHdr)
			}
		})
	}
}

func TestSprint1MobileSessionRestoreForcesModeLab(t *testing.T) {
	persisted := WorkspacePersistState{
		ActivePaneID: "pane-1",
		RootPane: &PaneNode{
			ID:          "pane-1",
			ActiveTabID: "file-1",
			Tabs: []WorkspaceTab{
				{ID: homeTabID, Kind: TabHome, Title: "主页", Pinned: true},
				{ID: "file-1", Kind: TabFile, Title: "桌面编辑实验", FilePath: "proj/desk.asterml", Mode: ModeEdit},
				{ID: "file-2", Kind: TabFile, Title: "桌面源码实验", FilePath: "proj/src.asterml", Mode: ModeSource},
			},
		},
	}

	s := &Shell{
		TodayDate:          "2026-12-23",
		ForceMobilePreview: true,
	}
	changed := s.RestorePersistState(persisted)
	if !changed {
		t.Fatalf("expected RestorePersistState on mobile to report coercion")
	}
	if def := s.DefaultFileOpenMode(); def != ModeLab {
		t.Fatalf("expected mobile DefaultFileOpenMode() == ModeLab, got %v", def)
	}
	tab1 := s.findTabInTree("file-1")
	tab2 := s.findTabInTree("file-2")
	if tab1 == nil || tab1.Mode != ModeLab {
		t.Fatalf("expected restored file-1 forced to ModeLab on mobile, got %+v", tab1)
	}
	if tab2 == nil || tab2.Mode != ModeLab {
		t.Fatalf("expected restored file-2 forced to ModeLab on mobile, got %+v", tab2)
	}

	// Users can still explicitly switch to ModeEdit when tapping the mode toggle.
	s.SetActiveTabMode(ModeEdit)
	if cur := s.ActiveTab(); cur == nil || cur.Mode != ModeEdit {
		t.Fatalf("expected explicit SetActiveTabMode(ModeEdit) to still succeed, got %+v", cur)
	}
}

func TestSprint1SplitPaneHomeNavigation(t *testing.T) {
	s := &Shell{TodayDate: "2026-12-23"}
	s.EnsureTabs()
	s.OpenFileInPane(s.ActivePaneID, "proj/a.asterml", "实验 A", ModeEdit, false)
	s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
		Kind: TabFile, Title: "实验 B", FilePath: "proj/b.asterml", Mode: ModeLab,
	}, "right")

	if s.leafCount() != 2 {
		t.Fatalf("expected 2 split panes, got %d", s.leafCount())
	}
	if s.ActiveTab().Kind != TabFile || s.ActiveTab().Title != "实验 B" {
		t.Fatalf("expected right split pane active on 实验 B, got %+v", s.ActiveTab())
	}

	tt := render(s.RenderSplitView, 1280, 800)
	tt.Frame()
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()

	// Click "主页" in left rail while right split pane is focused and left pane shows 实验 A.
	if err := tt.Click("主页"); err != nil {
		t.Fatalf("click left-rail 主页 in split-pane mode: %v", err)
	}
	tt.Frame()
	if cur := s.ActiveTab(); cur == nil || cur.Kind != TabHome {
		t.Fatalf("expected clicking left-rail 主页 to focus Home tab, got %+v (activePane=%s)", cur, s.ActivePaneID)
	}
	if !tt.HasText("今天") {
		t.Fatalf("expected Home content visible after clicking 主页 in split-pane mode")
	}

	// Focus right pane again, then click left-rail 主页 when left pane already displays Home.
	rightPane := s.lastLeaf(s.RootPane)
	if rightPane == nil || rightPane.ActiveTabID == "" {
		t.Fatalf("missing right pane")
	}
	s.SwitchTabInPane(rightPane.ID, rightPane.ActiveTabID, true)
	tt.Frame()
	if s.ActiveTab().Kind == TabHome {
		t.Fatalf("expected right pane active before re-clicking 主页")
	}
	if err := tt.Click("主页"); err != nil {
		t.Fatalf("re-click left-rail 主页: %v", err)
	}
	tt.Frame()
	if cur := s.ActiveTab(); cur == nil || cur.Kind != TabHome {
		t.Fatalf("expected re-clicking left-rail 主页 to refocus Home pane, got %+v", cur)
	}
}

func TestSprint1MobileVivariumDirectEntryAndTouchTargets(t *testing.T) {
	var openedTools []string
	s := &Shell{
		TodayDate:          "2026-12-23",
		HomeDate:           "2026-12-23",
		ForceMobilePreview: true,
		OnOpenWorkbench: func(toolID, subTarget string) {
			openedTools = append(openedTools, toolID+":"+subTarget)
		},
	}
	s.EnsureTabs()

	tt := ui.NewTesterWith(func() {
		s.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	tt.SetInsets(44, 0, 34, 0)
	tt.Frame()
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()

	// 1. Direct "动物房" entry exists on Mobile Home tools bar.
	if !tt.HasText("动物房") {
		t.Fatalf("expected direct 动物房 entry on Mobile Home, texts=%v", tt.Texts())
	}
	if dir := os.Getenv("ASTERLAB_SPRINT1_SHOT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err == nil {
			if f, err := os.Create(filepath.Join(dir, "mobile-home.png")); err == nil {
				_ = png.Encode(f, tt.Image())
				_ = f.Close()
			}
		}
	}

	// 2. Verify key Mobile Home interactive controls meet >= 44px touch height.
	for _, lbl := range []string{"+ 新建实验", "上一周", "下一周", "回到今天", "完整日历"} {
		r, ok := tt.Find(lbl)
		if !ok {
			t.Fatalf("expected mobile home control %q found, texts=%v", lbl, tt.Texts())
		}
		if r.H < 44 {
			t.Fatalf("expected mobile home control %q height >= 44px, got %.1f (%+v)", lbl, r.H, r)
		}
	}

	// 3. Click Mobile Home "动物房" tile -> dispatches pantry:vivarium directly.
	if err := tt.Click("动物房"); err != nil {
		t.Fatalf("click mobile home 动物房: %v", err)
	}
	tt.Frame()
	if len(openedTools) != 1 || openedTools[0] != "pantry:vivarium" {
		t.Fatalf("expected pantry:vivarium dispatched directly, got %v", openedTools)
	}

	// 4. Mobile dock menu sheet also exposes direct "动物房".
	s.OpenHomeTab()
	s.MobileMenuSheetOpen = true
	s.Invalidate()
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("储藏室与动物房") || !tt.HasText("动物房") {
		t.Fatalf("expected mobile menu sheet to list direct 动物房 entry, texts=%v", tt.Texts())
	}
}

func TestSprint1CalendarMonthOverflowInsideCellBounds(t *testing.T) {
	const targetDate = "2026-12-15"
	var evs []schedule.Event
	for i := 1; i <= 27; i++ {
		evs = append(evs, schedule.Event{
			ID:       fmt.Sprintf("ev-%d", i),
			Domain:   schedule.DomainVivarium,
			Title:    fmt.Sprintf("笼位检查 %d", i),
			DateYMD:  targetDate,
			Severity: schedule.SeverityInfo,
		})
	}

	for _, vp := range []struct {
		name string
		w, h int
	}{
		{"desktop-1186x753", 1186, 753},
		{"compact-900x600", 900, 600},
	} {
		t.Run(vp.name, func(t *testing.T) {
			s := &Shell{
				TodayDate:      "2026-12-15",
				SelectedDate:   targetDate,
				CalendarCursor: "2026-12-01",
				CalendarMode:   0,
				CalendarEvents: evs,
			}
			s.OpenCalendarTab()

			tt := render(s.RenderSplitView, vp.w, vp.h)
			tt.Frame()
			tt.Frame()

			cellRect, okCell := tt.Find("日历格 " + targetDate)
			if !okCell {
				t.Fatalf("expected calendar cell %s found", targetDate)
			}

			moreText := ""
			for _, txt := range tt.Texts() {
				if strings.HasPrefix(txt, "+") && strings.HasSuffix(txt, " 项") {
					moreText = txt
					break
				}
			}
			if moreText == "" {
				t.Fatalf("expected '+N 项' overflow label on %s, texts=%v", targetDate, tt.Texts())
			}
			moreRect, okMore := tt.Find(moreText)
			if !okMore {
				t.Fatalf("expected overflow label %q bounds found", moreText)
			}
			if moreRect.Y+moreRect.H > cellRect.Y+cellRect.H+1 {
				t.Fatalf("overflow label %q clipped below cell bottom: more=%+v cell=%+v", moreText, moreRect, cellRect)
			}
		})
	}
}
