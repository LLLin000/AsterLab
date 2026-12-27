package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

func TestWorkerAOLEDToLightAutoFallbackAndDisabledSwatch(t *testing.T) {
	prevPreset, prevGlass := theme.ActiveLook()
	defer theme.SetActiveLook(prevPreset, prevGlass)

	sh := &Shell{
		TodayDate:         "2026-12-27",
		ThemeSource:       "light",
		ThemePreset:       theme.PresetWarm,
		LiquidGlass:       true,
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "appearance"},
	}

	var ctx *ui.Context
	tt := ui.NewTesterWith(func() {
		ctx = ui.Current()
		sh.RenderSplitView()
	}, 1180, 820, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.SetDark(false)
	tt.Frame()

	// Remember warm light preset, then switch to dark + OLED 纯黑.
	sh.applyQuickTheme("dark", theme.PresetDarkroom)
	tt.Frame()
	if sh.ThemePreset != theme.PresetDarkroom || ctx == nil || !ctx.Theme().Dark {
		t.Fatalf("expected dark OLED state, preset=%q dark=%v", sh.ThemePreset, ctx != nil && ctx.Theme().Dark)
	}

	// Switching to Light via applyQuickTheme must auto-fallback from PresetDarkroom to remembered light preset.
	sh.applyQuickTheme("light", "")
	tt.Frame()
	if sh.ThemePreset != theme.PresetWarm || ctx.Theme().Dark {
		t.Fatalf("expected OLED -> light auto-fallback to %q with dark=false, got preset=%q dark=%v", theme.PresetWarm, sh.ThemePreset, ctx.Theme().Dark)
	}

	// Clicking 纯黑 swatch while resolved polarity is Light must remain disabled (cannot re-enter darkroom).
	_ = tt.Click("纯黑")
	tt.Frame()
	if sh.ThemePreset == theme.PresetDarkroom || ctx.Theme().Dark {
		t.Fatalf("expected 纯黑 swatch disabled in light mode, got preset=%q dark=%v", sh.ThemePreset, ctx.Theme().Dark)
	}

	// Switching OLED -> system on a Light OS must also auto-fallback to Light.
	sh.applyQuickTheme("dark", theme.PresetDarkroom)
	tt.Frame()
	sh.applyQuickTheme("system", "")
	tt.Frame()
	if sh.ThemePreset == theme.PresetDarkroom || ctx.Theme().Dark {
		t.Fatalf("expected OLED -> system (Light OS) auto-fallback to light, got preset=%q dark=%v", sh.ThemePreset, ctx.Theme().Dark)
	}
}

func TestWorkerATabAutoScrollAndSinglePassExtension(t *testing.T) {
	if stem, ext, ok := splitPreservedFilenameExt("cart_killing_facs_20261227.csv"); !ok || stem != "cart_killing_facs_20261227" || ext != ".csv" {
		t.Fatalf("expected .csv split preserved, got (%q, %q, %v)", stem, ext, ok)
	}
	if _, _, ok := splitPreservedFilenameExt("光热治疗 v2.5"); ok {
		t.Fatalf("expected version decimal 'v2.5' NOT split as file extension")
	}

	sh := &Shell{
		TodayDate: "2026-12-27",
		VaultTree: &vault.TreeNode{
			IsDir: true,
			Children: []*vault.TreeNode{
				{
					Name:    "CAR-T-Tumor",
					RelPath: "CAR-T-Tumor",
					IsDir:   true,
					Children: []*vault.TreeNode{
						{
							Name:    "cart_killing_facs_20261227.csv",
							RelPath: "CAR-T-Tumor/cart_killing_facs_20261227.csv",
							Entry: &vault.FileEntry{
								RelPath:  "CAR-T-Tumor/cart_killing_facs_20261227.csv",
								Name:     "cart_killing_facs_20261227.csv",
								FileKind: vault.FileKindData,
								IsAsset:  true,
							},
						},
					},
				},
			},
		},
	}
	sh.EnsureTabs()
	for i := 1; i <= 7; i++ {
		sh.OpenFileInPane(defaultPaneID, "p/exp"+string(rune('0'+i))+".md", "0"+string(rune('0'+i))+" 小鼠 MRSA 感染与万古霉素药效实验", ModeEdit, true)
	}

	tt := ui.NewTesterWith(func() {
		sh.RenderSplitView()
	}, 1020, 720, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.Frame()

	// Open a brand-new trailing tab (实验日程) -> active tab must scroll into view cleanly.
	sh.OpenCalendarTab()
	tt.Frame()
	tt.Frame()

	stripRect, okStrip := tt.Find("标签:主页")
	calRect, okCal := tt.Find("标签:实验日程")
	if !okStrip || !okCal {
		t.Fatalf("expected tabs rendered, okStrip=%v okCal=%v", okStrip, okCal)
	}
	if calRect.X+calRect.W > 1020 || calRect.W <= 0 {
		t.Fatalf("expected newly opened 实验日程 tab scrolled into visible viewport, rect=%+v", calRect)
	}
	if st := sh.scrollStateFor("tab-scroll-" + defaultPaneID); st.MaxX() > 0 && st.X() <= 0 {
		t.Fatalf("expected horizontal tab strip to auto-scroll right to reveal active tab, x=%.1f maxX=%.1f strip=%+v cal=%+v", st.X(), st.MaxX(), stripRect, calRect)
	}

	// Verify zero double-ellipsis across tabs & file tree.
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "……") || strings.Contains(txt, "......") {
			t.Fatalf("found double-ellipsis text %q", txt)
		}
	}
}

func TestWorkerAHomeCompletedExperimentSuppressionAndMobileWeekStrip(t *testing.T) {
	todayYMD := "2026-12-27"
	todayDate := time.Date(2026, 12, 27, 14, 0, 0, 0, time.Local)

	// Experiment completed (StageCompleted + all DaySteps done), even if a stale TodayAgenda entry still carries ChecksDone:0/ChecksTotal:1.
	sh := &Shell{
		TodayDate: todayYMD,
		HomeDate:  todayYMD,
		Experiments: []ExperimentItem{
			{
				ID:       "exp-done-1",
				FilePath: "BioFilm/done_exp.md",
				Title:    "生物膜杀菌复核实验",
				Date:     todayYMD,
				Stage:    StageCompleted,
				DaySteps: []CalendarDayStep{
					{StepID: "s1", Title: "涂板计数", DateYMD: todayYMD, Status: "done"},
				},
			},
		},
		TodayAgenda: vault.TodayAgendaProjection{
			TodayActions: []vault.AgendaEntry{
				{
					RelPath:     "BioFilm/done_exp.md",
					DocTitle:    "生物膜杀菌复核实验",
					DocDate:     todayYMD,
					Stage:       string(StageCompleted),
					StepID:      "s1",
					StepTitle:   "涂板计数",
					Status:      "planned",
					ChecksDone:  0,
					ChecksTotal: 1,
				},
			},
		},
	}
	sh.EnsureTabs()

	ag := sh.resolveHomeAgenda(todayDate, todayDate)
	if len(ag.DateActions) != 0 {
		t.Fatalf("expected completed experiment filtered out of DateActions, got %+v", ag.DateActions)
	}
	if len(ag.DateCompleted) != 1 {
		t.Fatalf("expected completed experiment moved to DateCompleted, got %+v", ag.DateCompleted)
	}
	if cand := selectHomeResumeCandidateAt(ag, ag, sh.Experiments, todayDate); cand != nil {
		t.Fatalf("expected nil hero resume candidate when all today experiments are completed, got %+v", cand)
	}

	tt := ui.NewTesterWith(func() {
		sh.RenderSplitView()
	}, 1180, 820, ui.TesterOptions{Dark: false})
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("今日实验已全部完成") {
		t.Fatalf("expected calm '今日实验已全部完成' banner on Home, texts=%v", tt.Texts())
	}
	if tt.HasText("今日待办") || tt.HasText("继续") || tt.HasText("0/1") {
		t.Fatalf("expected no pending '今日待办' / '继续' / stale '0/1' for completed experiment, texts=%v", tt.Texts())
	}

	// Mobile Home (390x844): 7th day (日 27) must stay strictly inside viewport & week strip right bound.
	sh.ForceMobilePreview = true
	ttMob := ui.NewTesterWith(func() {
		sh.RenderSplitView()
	}, 390, 844, ui.TesterOptions{Dark: false})
	defer ttMob.Close()
	ttMob.Frame()

	day1, ok1 := ttMob.Find("日期 2026-12-21")
	day7, ok7 := ttMob.Find("日期 2026-12-27")
	if !ok1 || !ok7 {
		t.Fatalf("expected all 7 days rendered in Mobile Home week strip, ok1=%v ok7=%v", ok1, ok7)
	}
	if day7.X+day7.W > 390-8 {
		t.Fatalf("expected 7th day (日 27) inside mobile Home week strip container (right <= 382), got day7=%+v day1=%+v", day7, day1)
	}
}

func TestWorkerAQuickSwitcherSpeciesEnumAssetsAndStepPinyin(t *testing.T) {
	// 1. Unit check all common species enums translate to Chinese without leaking snake_case.
	cases := map[string]string{
		"mouse_nude":  "免疫缺陷裸鼠",
		"mouse_c57":   "C57BL/6 小鼠",
		"mouse_balbc": "BALB/c 小鼠",
		"rat_sd":      "SD 大鼠",
		"rat_wistar":  "Wistar 大鼠",
		"zebrafish":   "斑马鱼",
	}
	for raw, want := range cases {
		if got := formatAnimalSpeciesLabel(raw); got != want {
			t.Fatalf("formatAnimalSpeciesLabel(%q) = %q, want %q", raw, got, want)
		}
	}

	tmpDir := t.TempDir()
	docRel := "CAR-T-Tumor/01_cart_assay.md"
	docAbs := filepath.Join(tmpDir, filepath.FromSlash(docRel))
	if err := os.MkdirAll(filepath.Dir(docAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\ntitle: CAR-T Co-Culture Assay\ndate: 2026-12-27\n---\n\n<step id=\"s1\" title=\"CAR-T 细胞杀伤流式测定\">\n按 5:1 效靶比共孵育 24 h 检测杀伤效率。\n</step>\n"
	if err := os.WriteFile(docAbs, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	sh := &Shell{
		TodayDate:      "2026-12-27",
		VaultPathInput: tmpDir,
		Experiments: []ExperimentItem{
			{
				ID:       "exp-cart",
				FilePath: docRel,
				Folder:   "CAR-T-Tumor",
				Title:    "CAR-T Co-Culture Assay",
				Date:     "2026-12-27",
				Stage:    StageInProgress,
			},
		},
		VaultFiles: []vault.FileEntry{
			{
				RelPath:  docRel,
				AbsPath:  docAbs,
				Name:     "01_cart_assay",
				Folder:   "CAR-T-Tumor",
				FileKind: vault.FileKindNote,
				Title:    "CAR-T Co-Culture Assay",
				HasSteps: true,
			},
			{
				RelPath:  "CAR-T-Tumor/data/cart_killing_facs_20261227.csv",
				Name:     "cart_killing_facs_20261227.csv",
				Folder:   "CAR-T-Tumor/data",
				FileKind: vault.FileKindData,
				IsAsset:  true,
			},
			{
				RelPath:  "CAR-T-Tumor/data/fig_cart_killing_24h.png",
				Name:     "fig_cart_killing_24h.png",
				Folder:   "CAR-T-Tumor/data",
				FileKind: vault.FileKindImage,
				IsAsset:  true,
			},
		},
		PaletteCages: []PaletteCageItem{
			{
				ID:       "cage-nude-1",
				Code:     "C-08",
				Strain:   "BALB/c-nu",
				Species:  "mouse_nude",
				Count:    4,
				Location: "SPF-A2",
			},
		},
	}

	// 2. Vivarium cage displays 免疫缺陷裸鼠 and never leaks raw "mouse_nude" in subtitle.
	sh.PaletteMode = "vivarium"
	sh.PaletteQuery = ""
	cageEntries := sh.buildPaletteEntries()
	if len(cageEntries) != 1 {
		t.Fatalf("expected 1 cage entry, got %d", len(cageEntries))
	}
	if !strings.Contains(cageEntries[0].subtitle, "免疫缺陷裸鼠") || strings.Contains(cageEntries[0].subtitle, "mouse_nude") {
		t.Fatalf("expected Chinese species label 免疫缺陷裸鼠 without raw mouse_nude, got subtitle=%q", cageEntries[0].subtitle)
	}

	// 3. Ctrl+O searching "cart" finds both data/ .csv and .png assets!
	sh.PaletteMode = ""
	sh.PaletteQuery = "cart"
	cartHits := sh.buildPaletteEntries()
	foundCSV, foundPNG := false, false
	for _, h := range cartHits {
		if h.kind == paletteAsset && h.title == "cart_killing_facs_20261227.csv" {
			foundCSV = true
		}
		if h.kind == paletteAsset && h.title == "fig_cart_killing_24h.png" {
			foundPNG = true
		}
	}
	if !foundCSV || !foundPNG {
		t.Fatalf("expected Ctrl+O query 'cart' to find both CSV and PNG data assets (csv=%v png=%v), hits=%+v", foundCSV, foundPNG, cartHits)
	}

	// 4. Ctrl+O searching Pinyin "shashang" matches step/body text containing "杀伤"!
	sh.PaletteMode = ""
	sh.PaletteQuery = "shashang"
	pyHits := sh.buildPaletteEntries()
	foundStepMatch := false
	for _, h := range pyHits {
		if h.kind == paletteExperiment && h.exp != nil && h.exp.ID == "exp-cart" {
			foundStepMatch = true
		}
	}
	if !foundStepMatch {
		t.Fatalf("expected Ctrl+O Pinyin query 'shashang' to match experiment containing step '杀伤', hits=%+v", pyHits)
	}
}

func TestWorkerAMobileDrawerEscapeSelectionDialogsAndRibbonToast(t *testing.T) {
	if got := renamePreselectRuneLen("protocol_01.md"); got != len([]rune("protocol_01")) {
		t.Fatalf("renamePreselectRuneLen(protocol_01.md) = %d, want %d", got, len([]rune("protocol_01")))
	}
	if got := renamePreselectRuneLen("实验记录.md"); got != len([]rune("实验记录")) {
		t.Fatalf("renamePreselectRuneLen(实验记录.md) = %d, want %d", got, len([]rune("实验记录")))
	}

	// Verify local timestamp normalization in Settings.
	utcRaw := "2026-12-27T01:30:00Z"
	wantLocal := time.Date(2026, 12, 27, 1, 30, 0, 0, time.UTC).Local().Format("2006-01-02 15:04")
	if got := formatLocalSettingsTimestamp(utcRaw); got != wantLocal {
		t.Fatalf("formatLocalSettingsTimestamp(%q) = %q, want %q", utcRaw, got, wantLocal)
	}

	// 1. Mobile File Tree Drawer: Escape closes drawer, footer uses 份笔记 (not 份实验).
	shMob := &Shell{
		TodayDate:          "2026-12-27",
		ForceMobilePreview: true,
		MobileDrawer:       "tree",
		VaultFiles: []vault.FileEntry{
			{RelPath: "notes/plain.md", Name: "plain", Title: "普通科研笔记", FileKind: vault.FileKindNote, HasSteps: false},
			{RelPath: "notes/exp.md", Name: "exp", Title: "带步骤实验", FileKind: vault.FileKindNote, HasSteps: true},
		},
	}
	shMob.EnsureTabs()
	ttMob := ui.NewTesterWith(func() {
		shMob.RenderSplitView()
	}, 390, 844, ui.TesterOptions{Dark: false})
	defer ttMob.Close()
	ttMob.Frame()

	if !ttMob.HasText("2 份笔记 · 0 模板") {
		t.Fatalf("expected mobile file tree footer '2 份笔记 · 0 模板' (not 份实验), texts=%v", ttMob.Texts())
	}
	ttMob.Key(0, ui.KeyEscape)
	ttMob.Frame()
	if shMob.MobileDrawer != "" {
		t.Fatalf("expected Escape to close Mobile File Tree drawer, got MobileDrawer=%q", shMob.MobileDrawer)
	}

	// 2. Desktop File Tree single-selection on tab switch, dynamic subfolder title, and cold-start Ribbon toast.
	shDesk := &Shell{
		TodayDate: "2026-12-27",
		VaultTree: &vault.TreeNode{
			IsDir: true,
			Children: []*vault.TreeNode{
				{
					Name: "BioFilm-Sensor", RelPath: "BioFilm-Sensor", IsDir: true,
					Children: []*vault.TreeNode{
						{Name: "a.md", RelPath: "BioFilm-Sensor/a.md", Entry: &vault.FileEntry{RelPath: "BioFilm-Sensor/a.md", Name: "a", Title: "文件 A", FileKind: vault.FileKindNote}},
						{Name: "b.md", RelPath: "BioFilm-Sensor/b.md", Entry: &vault.FileEntry{RelPath: "BioFilm-Sensor/b.md", Name: "b", Title: "文件 B", FileKind: vault.FileKindNote}},
					},
				},
			},
		},
	}
	shDesk.EnsureTabs()
	ttDesk := ui.NewTesterWith(func() {
		shDesk.RenderSplitView()
	}, 1180, 760, ui.TesterOptions{Dark: false})
	defer ttDesk.Close()
	ttDesk.Frame()

	// Cold-start Ribbon Editor/FileTree click (sidebar already open, no file tab open) pushes calm toast.
	if err := ttDesk.Click("实验文件树"); err != nil {
		t.Fatalf("click Ribbon 实验文件树: %v", err)
	}
	ttDesk.Frame()
	if !ttDesk.HasText("请先新建或打开一份实验笔记") {
		t.Fatalf("expected cold-start Ribbon toast '请先新建或打开一份实验笔记', texts=%v", ttDesk.Texts())
	}

	// Dynamic subfolder dialog title shows parent directory name.
	shDesk.startNewFolderPrompt("BioFilm-Sensor")
	ttDesk.Frame()
	if !ttDesk.HasText("在「BioFilm-Sensor」下新建子文件夹") {
		t.Fatalf("expected dynamic subfolder dialog title '在「BioFilm-Sensor」下新建子文件夹', texts=%v", ttDesk.Texts())
	}
	shDesk.newFolderDialogOpen = false
	shDesk.signalPool().Bool("vault-new-folder-open", &shDesk.newFolderDialogOpen).Set(false)

	// Switching between file tabs updates SelectedTreePath so only the active file is selected.
	shDesk.OpenFileInPane(defaultPaneID, "BioFilm-Sensor/a.md", "文件 A", ModeEdit, false)
	shDesk.OpenFileInPane(defaultPaneID, "BioFilm-Sensor/b.md", "文件 B", ModeEdit, false)
	if shDesk.SelectedTreePath != "BioFilm-Sensor/b.md" {
		t.Fatalf("expected SelectedTreePath synced to active tab B, got %q", shDesk.SelectedTreePath)
	}
	activeTab := shDesk.ActiveTab()
	if shDesk.isTreeRowSelected("BioFilm-Sensor/a.md", false, activeTab) || !shDesk.isTreeRowSelected("BioFilm-Sensor/b.md", false, activeTab) {
		t.Fatalf("expected ONLY active file B selected in tree (no double-selection highlight)")
	}
}
