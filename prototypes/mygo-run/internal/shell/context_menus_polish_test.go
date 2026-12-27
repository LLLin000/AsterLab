package shell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

func menuContains(tt *ui.Tester, label string) bool {
	return tt.HasText(label) || slices.Contains(tt.Menu(), label)
}

func clickMenuItem(t *testing.T, tt *ui.Tester, path ...string) {
	t.Helper()
	if err := tt.ChooseMenuItem(path...); err == nil {
		tt.Frame()
		return
	}
	for i := 0; i < len(path)-1; i++ {
		if err := tt.Hover(path[i]); err != nil {
			t.Fatalf("failed to hover submenu %q in %v: %v (texts=%v)", path[i], path, err, tt.Texts())
		}
		tt.Advance(150 * time.Millisecond)
		tt.Frame()
	}
	if len(path) > 0 {
		if err := tt.Click(path[len(path)-1]); err == nil {
			tt.Frame()
			return
		}
	}
	t.Fatalf("failed to activate menu item %v (menu=%v texts=%v)", path, tt.Menu(), tt.Texts())
}

func TestContextMenusPolish_HomeAgendaAndPins(t *testing.T) {
	var openedIntents []OpenExperimentIntent
	var reschedRel, reschedDate, reschedTime string
	var createdFolder, createdDate string
	var removedPin string

	s := &Shell{
		TodayDate: "2026-12-27",
		HomeDate:  "2026-12-27",
		Experiments: []ExperimentItem{
			{
				ID:       "exp-1",
				FilePath: "ExoGel/elisa_run.md",
				Title:    "ELISA 药敏测定",
				Date:     "2026-12-27",
				Stage:    StageReady,
			},
		},
		TodayAgenda: vault.TodayAgendaProjection{
			TodayActions: []vault.AgendaEntry{
				{
					RelPath:   "ExoGel/elisa_run.md",
					DocTitle:  "ELISA 药敏测定",
					DocDate:   "2026-12-27",
					StepID:    "s1",
					StepTitle: "加样孵育",
					Stage:     string(StageReady),
				},
			},
		},
		HomePins: []HomePinItem{
			{ID: "pin-dir", Kind: "folder", Target: "ExoGel", Label: "ExoGel 课题"},
			{ID: "pin-file", Kind: "file", Target: "ExoGel/protocol.md", Label: "标准方案"},
		},
		OnOpenIntent: func(in OpenExperimentIntent) {
			openedIntents = append(openedIntents, in)
		},
		OnRescheduleExperiment: func(relPath, newDateYMD, newStartHHMM string) {
			reschedRel, reschedDate, reschedTime = relPath, newDateYMD, newStartHHMM
		},
		OnVaultCreateFile: func(folderRel, dateYMD string) {
			createdFolder, createdDate = folderRel, dateYMD
		},
		OnRemoveHomePin: func(pinID string) {
			removedPin = pinID
		},
	}
	s.EnsureTabs()

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		s.RenderSplitView()
	}, 1280, 860, ui.TesterOptions{})
	tt.Frame()

	// 1. 今日安排 row context menu: 打开笔记 / 进入执行 / 整篇实验顺延到明天
	// Note: "加样孵育" is rendered exclusively inside the 今日安排 row (the resume card joins it with "· 今日 · 待定时").
	if err := tt.RightClick("加样孵育"); err != nil {
		t.Fatalf("RightClick today agenda row: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"打开笔记", "进入执行", "整篇实验顺延到明天"} {
		if !menuContains(tt, want) {
			t.Fatalf("expected agenda menu item %q, menu=%v texts=%v", want, tt.Menu(), tt.Texts())
		}
	}
	clickMenuItem(t, tt, "进入执行")
	if len(openedIntents) != 1 || openedIntents[0].Mode != OpenModeLab || openedIntents[0].StepID != "s1" {
		t.Fatalf("expected OpenModeLab intent for s1, got %+v", openedIntents)
	}

	if err := tt.RightClick("加样孵育"); err != nil {
		t.Fatalf("RightClick today agenda row (2nd): %v", err)
	}
	tt.Frame()
	clickMenuItem(t, tt, "整篇实验顺延到明天")
	if reschedRel != "ExoGel/elisa_run.md" || reschedDate != "2026-12-28" || reschedTime != "" {
		t.Fatalf("expected reschedule to 2026-12-28, got (%q, %q, %q)", reschedRel, reschedDate, reschedTime)
	}
	if !tt.HasText("整篇实验已顺延至明天") {
		t.Fatalf("expected toast 整篇实验已顺延至明天, texts=%v", tt.Texts())
	}

	// 2. Folder home pin context menu: 在此课题新建笔记 / 在文件树中定位 / 取消固定主页
	if err := tt.RightClick("ExoGel 课题"); err != nil {
		t.Fatalf("RightClick folder home pin: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"在此课题新建笔记", "在文件树中定位", "取消固定主页"} {
		if !menuContains(tt, want) {
			t.Fatalf("expected folder pin menu item %q, menu=%v", want, tt.Menu())
		}
	}
	clickMenuItem(t, tt, "在此课题新建笔记")
	if createdFolder != "ExoGel" || createdDate != "" {
		t.Fatalf("expected OnVaultCreateFile(ExoGel, \"\"), got (%q, %q)", createdFolder, createdDate)
	}

	// 3. File home pin context menu: 打开 / 在新标签页打开 / 取消固定主页
	if err := tt.RightClick("标准方案"); err != nil {
		t.Fatalf("RightClick file home pin: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"打开", "在新标签页打开", "取消固定主页"} {
		if !menuContains(tt, want) {
			t.Fatalf("expected file pin menu item %q, menu=%v", want, tt.Menu())
		}
	}
	clickMenuItem(t, tt, "在新标签页打开")
	if tab := s.ActiveTab(); tab == nil || tab.Kind != TabFile || tab.FilePath != "ExoGel/protocol.md" {
		t.Fatalf("expected new tab opened for ExoGel/protocol.md, got %+v", tab)
	}

	// Return to Home and unpin folder via context menu
	s.OpenHomeTab()
	tt.Frame()
	if err := tt.RightClick("ExoGel 课题"); err != nil {
		t.Fatalf("RightClick folder pin for unpin: %v", err)
	}
	tt.Frame()
	clickMenuItem(t, tt, "取消固定主页")
	if removedPin != "pin-dir" {
		t.Fatalf("expected removedPin=pin-dir, got %q", removedPin)
	}
}

func TestContextMenusPolish_TabBarCloseRightAndSendToNous(t *testing.T) {
	var sentToNous string
	s := &Shell{
		TodayDate: "2026-12-27",
		OnSendFileToNous: func(relPath string) {
			sentToNous = relPath
		},
	}
	s.EnsureTabs()
	pane := s.ActivePane()
	s.OpenFileInPane(pane.ID, "proj/alpha.md", "Alpha笔记", ModeEdit, true)
	s.OpenFileInPane(pane.ID, "proj/pinned.md", "固定笔记", ModeEdit, true)
	for i := range pane.Tabs {
		if pane.Tabs[i].FilePath == "proj/pinned.md" {
			pane.Tabs[i].Pinned = true
		}
	}
	s.OpenFileInPane(pane.ID, "proj/gamma.md", "Gamma笔记", ModeEdit, true)

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		s.RenderSplitView()
	}, 1280, 860, ui.TesterOptions{})
	tt.Frame()

	// Rightmost tab: 关闭右侧标签页 should NOT appear, while 发给 AsterNous 分析 MUST appear.
	if err := tt.RightClick("标签:Gamma笔记"); err != nil {
		t.Fatalf("RightClick rightmost tab: %v", err)
	}
	tt.Frame()
	if menuContains(tt, "关闭右侧标签页") {
		t.Fatalf("expected 关闭右侧标签页 omitted on rightmost tab, menu=%v", tt.Menu())
	}
	if !menuContains(tt, "发给 AsterNous 分析") {
		t.Fatalf("expected 发给 AsterNous 分析 on file tab, menu=%v", tt.Menu())
	}
	clickMenuItem(t, tt, "发给 AsterNous 分析")
	if sentToNous != "proj/gamma.md" {
		t.Fatalf("expected OnSendFileToNous(proj/gamma.md), got %q", sentToNous)
	}

	// Alpha tab (has pinned tab + unpinned Gamma tab to its right): 关闭右侧标签页 closes Gamma but preserves pinned tab!
	if err := tt.RightClick("标签:Alpha笔记"); err != nil {
		t.Fatalf("RightClick Alpha tab: %v", err)
	}
	tt.Frame()
	if !menuContains(tt, "关闭右侧标签页") {
		t.Fatalf("expected 关闭右侧标签页 on Alpha tab, menu=%v", tt.Menu())
	}
	clickMenuItem(t, tt, "关闭右侧标签页")

	var remaining []string
	for _, tab := range pane.Tabs {
		remaining = append(remaining, tab.Title)
	}
	if slices.Contains(remaining, "Gamma笔记") {
		t.Fatalf("expected Gamma笔记 closed, remaining=%v", remaining)
	}
	if !slices.Contains(remaining, "固定笔记") || !slices.Contains(remaining, "Alpha笔记") || !slices.Contains(remaining, "主页") {
		t.Fatalf("expected pinned and left tabs preserved, remaining=%v", remaining)
	}

	// Now Alpha only has a pinned tab to its right -> 关闭右侧标签页 should be omitted.
	if err := tt.RightClick("标签:Alpha笔记"); err != nil {
		t.Fatalf("RightClick Alpha tab after close-right: %v", err)
	}
	tt.Frame()
	if menuContains(tt, "关闭右侧标签页") {
		t.Fatalf("expected 关闭右侧标签页 omitted when only pinned tabs remain to right, menu=%v", tt.Menu())
	}
}

func TestContextMenusPolish_FileTreeCopyWikiLinkAndPath(t *testing.T) {
	noteEntry := &vault.FileEntry{
		RelPath:  "ExoGel/elisa_day1.md",
		Name:     "elisa_day1.md",
		Title:    "ELISA 第一天",
		Folder:   "ExoGel",
		FileKind: vault.FileKindNote,
	}
	csvEntry := &vault.FileEntry{
		RelPath:  "ExoGel/data/od450.csv",
		Name:     "od450.csv",
		Title:    "od450.csv",
		Folder:   "ExoGel/data",
		IsAsset:  true,
		FileKind: vault.FileKindData,
	}
	s := &Shell{
		TodayDate: "2026-12-27",
		VaultFiles: []vault.FileEntry{
			*noteEntry,
			*csvEntry,
		},
		VaultTree: &vault.TreeNode{
			IsDir: true,
			Children: []*vault.TreeNode{
				{
					Name:    "ExoGel",
					RelPath: "ExoGel",
					IsDir:   true,
					Children: []*vault.TreeNode{
						{Name: "elisa_day1.md", RelPath: "ExoGel/elisa_day1.md", FileKind: vault.FileKindNote, Entry: noteEntry},
						{Name: "od450.csv", RelPath: "ExoGel/data/od450.csv", FileKind: vault.FileKindData, Entry: csvEntry},
					},
				},
			},
		},
		folderOpen: map[string]bool{"ExoGel": true},
	}
	s.EnsureTabs()

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		s.RenderSplitView()
	}, 1280, 860, ui.TesterOptions{})
	tt.Frame()

	// Note leaf: 复制双链 [[...]] + 复制相对路径
	if err := tt.RightClick("ELISA 第一天"); err != nil {
		t.Fatalf("RightClick note in file tree: %v", err)
	}
	tt.Frame()
	if !menuContains(tt, "复制双链 [[...]]") || !menuContains(tt, "复制相对路径") {
		t.Fatalf("expected copy wikilink and copy path in note menu, menu=%v", tt.Menu())
	}
	clickMenuItem(t, tt, "复制双链 [[...]]")
	if got := tt.Clipboard(); got != "[[elisa_day1]]" {
		t.Fatalf("expected clipboard [[elisa_day1]], got %q", got)
	}

	if err := tt.RightClick("ELISA 第一天"); err != nil {
		t.Fatalf("RightClick note in file tree (2nd): %v", err)
	}
	tt.Frame()
	clickMenuItem(t, tt, "复制相对路径")
	if got := tt.Clipboard(); got != "ExoGel/elisa_day1.md" {
		t.Fatalf("expected clipboard ExoGel/elisa_day1.md, got %q", got)
	}

	// Asset leaf: NO 复制双链 [[...]], YES 复制相对路径
	if err := tt.RightClick("od450.csv"); err != nil {
		t.Fatalf("RightClick csv in file tree: %v", err)
	}
	tt.Frame()
	if menuContains(tt, "复制双链 [[...]]") {
		t.Fatalf("expected no wikilink copy item on non-note CSV file, menu=%v", tt.Menu())
	}
	clickMenuItem(t, tt, "复制相对路径")
	if got := tt.Clipboard(); got != "ExoGel/data/od450.csv" {
		t.Fatalf("expected clipboard ExoGel/data/od450.csv, got %q", got)
	}
}

func TestContextMenusPolish_CSVCopyTSVAndPDFPath(t *testing.T) {
	dir := t.TempDir()
	csvAbs := filepath.Join(dir, "plate.csv")
	if err := os.WriteFile(csvAbs, []byte("Well,OD450,Group\nA1,0.123,Ctrl\nA2,0.456,Drug\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pdfAbs := filepath.Join(dir, "paper.pdf")
	if err := os.WriteFile(pdfAbs, []byte("%PDF-1.7\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	csvPrev := LoadFilePreview("ExoGel/data/plate.csv", csvAbs, nil)
	pdfPrev := LoadFilePreview("ExoGel/data/paper.pdf", pdfAbs, nil)
	sh := &Shell{VaultPathInput: dir}

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.withHost(func() {
			sh.RenderFilePreview(theme.GetTokens(c.Theme()), csvPrev)
		})
	}, 960, 680, ui.TesterOptions{})
	tt.Frame()

	// Header stays clean: NEVER put "发给 AsterNous 分析" on the top header.
	if tt.HasText("发给 AsterNous 分析") {
		t.Fatalf("expected 发给 AsterNous 分析 absent from CSV header")
	}

	tt.RightClickAt(ui.Point{X: 240, Y: 200})
	tt.Frame()
	if !menuContains(tt, "复制为 TSV") || !menuContains(tt, "复制相对路径") {
		t.Fatalf("expected 复制为 TSV and 复制相对路径 in CSV menu, menu=%v", tt.Menu())
	}
	clickMenuItem(t, tt, "复制为 TSV")
	wantTSV := "Well\tOD450\tGroup\nA1\t0.123\tCtrl\nA2\t0.456\tDrug"
	if got := tt.Clipboard(); got != wantTSV {
		t.Fatalf("CSV TSV clipboard = %q, want %q", got, wantTSV)
	}

	tt.RightClickAt(ui.Point{X: 240, Y: 200})
	tt.Frame()
	clickMenuItem(t, tt, "复制相对路径")
	if got := tt.Clipboard(); got != "ExoGel/data/plate.csv" {
		t.Fatalf("CSV relpath clipboard = %q, want ExoGel/data/plate.csv", got)
	}

	// PDF card: 复制为 TSV omitted, 复制相对路径 present.
	ttPDF := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.withHost(func() {
			sh.RenderFilePreview(theme.GetTokens(c.Theme()), pdfPrev)
		})
	}, 960, 680, ui.TesterOptions{})
	ttPDF.Frame()
	ttPDF.RightClickAt(ui.Point{X: 300, Y: 200})
	ttPDF.Frame()
	if menuContains(ttPDF, "复制为 TSV") {
		t.Fatalf("expected no 复制为 TSV on PDF preview, menu=%v", ttPDF.Menu())
	}
	clickMenuItem(t, ttPDF, "复制相对路径")
	if got := ttPDF.Clipboard(); got != "ExoGel/data/paper.pdf" {
		t.Fatalf("PDF relpath clipboard = %q, want ExoGel/data/paper.pdf", got)
	}
}

func TestContextMenusPolish_CalendarUntimedAndDayStepMenus(t *testing.T) {
	var setStartRel, setStartDate, setStartHHMM string
	var clearedRel, clearedDate string
	var openStepRel, openStepID string
	var toggleRel, toggleStepID, toggleMode string
	var durRel, durStepID string
	var durMin int
	var atRel, atStepID, atHHMM string

	s := &Shell{
		TodayDate:      "2026-12-27",
		SelectedDate:   "2026-12-27",
		CalendarCursor: "2026-12-27",
		CalendarMode:   1, // Week View first
		Experiments: []ExperimentItem{
			{
				ID:           "exp-untimed",
				FilePath:     "proj/untimed.md",
				Title:        "待定实验A",
				Date:         "2026-12-27",
				StartTimeSet: false,
				Stage:        StageReady,
			},
			{
				ID:           "exp-timed",
				FilePath:     "proj/cell_assay.md",
				Title:        "细胞换液实验",
				Date:         "2026-12-27",
				StartTimeSet: true,
				StartHour:    9,
				DurationMin:  30,
				Stage:        StageInProgress,
				DaySteps: []CalendarDayStep{
					{
						StepID:      "step-wash",
						Title:       "PBS清洗",
						DateYMD:     "2026-12-27",
						AtHHMM:      "09:00",
						StartMin:    9 * 60,
						HasDuration: true,
						DurationMin: 30,
						ActionKind:  "hands_on",
					},
				},
			},
		},
		OnCalendarSetStartTime: func(relPath, dateYMD, startHHMM string) {
			setStartRel, setStartDate, setStartHHMM = relPath, dateYMD, startHHMM
		},
		OnSetExperimentDate: func(relPath, dateYMD string) {
			clearedRel, clearedDate = relPath, dateYMD
		},
		OnCalendarOpenStep: func(relPath, stepID string) {
			openStepRel, openStepID = relPath, stepID
		},
		OnCalendarStepToggleMode: func(relPath, stepID, nextMode string) {
			toggleRel, toggleStepID, toggleMode = relPath, stepID, nextMode
		},
		OnCalendarStepUpdateDuration: func(relPath, stepID string, durationMin int) {
			durRel, durStepID, durMin = relPath, stepID, durationMin
		},
		OnCalendarStepUpdateAt: func(relPath, stepID, nextHHMM string) {
			atRel, atStepID, atHHMM = relPath, stepID, nextHHMM
		},
	}
	s.EnsureTabs()
	s.OpenCalendarTab()

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		s.RenderSplitView()
	}, 1365, 900, ui.TesterOptions{})
	tt.Frame()

	// 1. Week View untimed pill context menu -> 排到 09:00
	if err := tt.RightClick("待定实验A"); err != nil {
		t.Fatalf("RightClick week untimed pill: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"打开", "排到 09:00", "清除排期日期"} {
		if !menuContains(tt, want) {
			t.Fatalf("expected week untimed pill menu item %q, menu=%v", want, tt.Menu())
		}
	}
	clickMenuItem(t, tt, "排到 09:00")
	if setStartRel != "proj/untimed.md" || setStartDate != "2026-12-27" || setStartHHMM != "09:00" {
		t.Fatalf("OnCalendarSetStartTime = (%q, %q, %q), want (proj/untimed.md, 2026-12-27, 09:00)", setStartRel, setStartDate, setStartHHMM)
	}

	// 2. Switch to Day View: test untimed pill 清除排期日期 + swimlane step 4-item context menu
	s.Experiments[0].StartTimeSet = false
	s.Experiments[0].StartHour = 0
	s.CalendarMode = 2
	s.Invalidate()
	tt.Frame()

	if err := tt.RightClick("待定时 待定实验A"); err != nil {
		t.Fatalf("RightClick day untimed pill: %v", err)
	}
	tt.Frame()
	clickMenuItem(t, tt, "清除排期日期")
	if clearedRel != "proj/untimed.md" || clearedDate != "" {
		t.Fatalf("OnSetExperimentDate = (%q, %q), want (proj/untimed.md, \"\")", clearedRel, clearedDate)
	}

	// Swimlane step card context menu: 打开并定位步骤 / 切换 人工操作 / 等待孵育 / 调整时长 -> 1 小时 / 顺延 30 分钟
	if err := tt.RightClick("打开步骤 PBS清洗"); err != nil {
		t.Fatalf("RightClick day swimlane step: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"打开并定位步骤", "切换 人工操作 / 等待孵育", "调整时长", "顺延 30 分钟"} {
		if !menuContains(tt, want) {
			t.Fatalf("expected day step menu item %q, menu=%v texts=%v", want, tt.Menu(), tt.Texts())
		}
	}
	clickMenuItem(t, tt, "打开并定位步骤")
	if openStepRel != "proj/cell_assay.md" || openStepID != "step-wash" {
		t.Fatalf("OnCalendarOpenStep = (%q, %q), want (proj/cell_assay.md, step-wash)", openStepRel, openStepID)
	}

	// Toggle mode
	if err := tt.RightClick("打开步骤 PBS清洗"); err != nil {
		t.Fatalf("RightClick day step for toggle: %v", err)
	}
	tt.Frame()
	clickMenuItem(t, tt, "切换 人工操作 / 等待孵育")
	if toggleRel != "proj/cell_assay.md" || toggleStepID != "step-wash" || toggleMode != "wait" {
		t.Fatalf("OnCalendarStepToggleMode = (%q, %q, %q), want (proj/cell_assay.md, step-wash, wait)", toggleRel, toggleStepID, toggleMode)
	}

	// Adjust duration submenu -> 1 小时
	if err := tt.RightClick("打开步骤 PBS清洗"); err != nil {
		t.Fatalf("RightClick day step for duration: %v", err)
	}
	tt.Frame()
	clickMenuItem(t, tt, "调整时长", "1 小时")
	if durRel != "proj/cell_assay.md" || durStepID != "step-wash" || durMin != 60 {
		t.Fatalf("OnCalendarStepUpdateDuration = (%q, %q, %d), want (proj/cell_assay.md, step-wash, 60)", durRel, durStepID, durMin)
	}

	// Shift +30m (09:00 -> 09:30)
	if err := tt.RightClick("打开步骤 PBS清洗"); err != nil {
		t.Fatalf("RightClick day step for +30m: %v", err)
	}
	tt.Frame()
	clickMenuItem(t, tt, "顺延 30 分钟")
	if atRel != "proj/cell_assay.md" || atStepID != "step-wash" || atHHMM != "09:30" {
		t.Fatalf("OnCalendarStepUpdateAt = (%q, %q, %q), want (proj/cell_assay.md, step-wash, 09:30)", atRel, atStepID, atHHMM)
	}
}

func TestContextMenusPolish_RightDrawerBacklinksAndReagents(t *testing.T) {
	var locatedID, deductedID string
	s := &Shell{
		TodayDate:         "2026-12-27",
		CurrentDocRelPath: "proj/target.md",
		CurrentBacklinks: []vault.LinkRef{
			{SourceRel: "proj/ref_note.md", SourceTitle: "上游参考实验", SourceDate: "2026-12-20", Kind: "wikilink"},
		},
		PantryItems: []QuickPantryItem{
			{ID: "rg-vanco", Name: "Vancomycin", Location: "-20°C", Status: "expired", ExpiresOn: "2026-12-01"},
		},
		OnLocatePantry: func(itemID string) {
			locatedID = itemID
		},
	}
	s.EnsureTabs()
	s.OpenFileInPane(s.ActivePaneID, "proj/target.md", "目标实验", ModeEdit, false)
	s.SetRightDrawer(true, 0)

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		s.RenderSplitView()
	}, 1365, 860, ui.TesterOptions{})
	tt.Frame()

	// 1. Backlink row context menu: 在新标签页打开 / 向右分屏打开 / 复制双链 [[...]]
	if err := tt.RightClick("上游参考实验"); err != nil {
		t.Fatalf("RightClick backlink row: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"在新标签页打开", "向右分屏打开", "复制双链 [[...]]"} {
		if !menuContains(tt, want) {
			t.Fatalf("expected backlink menu item %q, menu=%v", want, tt.Menu())
		}
	}
	clickMenuItem(t, tt, "复制双链 [[...]]")
	if got := tt.Clipboard(); got != "[[ref_note]]" {
		t.Fatalf("expected backlink wikilink [[ref_note]], got %q", got)
	}

	if err := tt.RightClick("上游参考实验"); err != nil {
		t.Fatalf("RightClick backlink row for split: %v", err)
	}
	tt.Frame()
	clickMenuItem(t, tt, "向右分屏打开")
	if s.leafCount() < 2 {
		t.Fatalf("expected split pane opened from backlink context menu, leaves=%d", s.leafCount())
	}

	// 2. Pantry drawer reagent alert row: 去储藏室定位 present, 领用 1 份 omitted when nil, present when wired.
	s.OpenPantryTab()
	s.SetRightDrawer(true, 0)
	tt.Frame()

	if err := tt.RightClick("Vancomycin"); err != nil {
		t.Fatalf("RightClick reagent alert row: %v", err)
	}
	tt.Frame()
	if !menuContains(tt, "去储藏室定位") {
		t.Fatalf("expected 去储藏室定位 on reagent row, menu=%v", tt.Menu())
	}
	if menuContains(tt, "领用 1 份") {
		t.Fatalf("expected 领用 1 份 omitted when OnDeductPantryItem is nil, menu=%v", tt.Menu())
	}
	clickMenuItem(t, tt, "去储藏室定位")
	if locatedID != "rg-vanco" {
		t.Fatalf("expected OnLocatePantry(rg-vanco), got %q", locatedID)
	}

	s.OnDeductPantryItem = func(itemID string) {
		deductedID = itemID
	}
	tt.Advance(20 * time.Millisecond)
	tt.Frame()
	if err := tt.RightClick("Vancomycin"); err != nil {
		t.Fatalf("RightClick reagent alert row with deduct wired: %v", err)
	}
	tt.Frame()
	if !menuContains(tt, "领用 1 份") {
		t.Fatalf("expected 领用 1 份 when OnDeductPantryItem wired, menu=%v", tt.Menu())
	}
	clickMenuItem(t, tt, "领用 1 份")
	if deductedID != "rg-vanco" {
		t.Fatalf("expected OnDeductPantryItem(rg-vanco), got %q", deductedID)
	}
	if !strings.Contains(tt.Clipboard(), "ref_note") {
		t.Fatalf("unexpected clipboard overwrite: %q", tt.Clipboard())
	}
}
