package shell

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

func TestFileTreePinyinTagExtFilterAndPinnedSection(t *testing.T) {
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	_, err = v.CreateNote("ExoGel-DM", "细胞活力测定", "2026-08-01", "---\ntitle: 细胞活力测定\ndate: 2026-08-01\ntags: [CCK-8, 细胞]\n---\n\n# 细胞活力测定\n")
	if err != nil {
		t.Fatal(err)
	}
	_, err = v.CreateNote("ExoGel-DM", "创面愈合记录", "", "# 创面愈合记录\n")
	if err != nil {
		t.Fatal(err)
	}
	csvAbs := v.AbsPath("ExoGel-DM/data/od450_raw.csv")
	if err := os.MkdirAll(filepath.Dir(csvAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(csvAbs, []byte("Well,OD450\nA1,0.52\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pngAbs := v.AbsPath("ExoGel-DM/data/Fig1/wound.png")
	if err := os.MkdirAll(filepath.Dir(pngAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pngAbs, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	pdfAbs := v.AbsPath("ExoGel-DM/data/report.pdf")
	if err := os.WriteFile(pdfAbs, []byte("%PDF-1.7"), 0o644); err != nil {
		t.Fatal(err)
	}

	tree, files, err := v.ScanTree()
	if err != nil {
		t.Fatal(err)
	}
	idx := vault.NewVaultIndex(v)
	_ = idx.RefreshWithEntries(files)

	// 1. Verify Pinyin initials & full Pinyin helpers.
	if got := ChinesePinyinInitials("细胞活力测定"); !strings.Contains(got, "xbhl") {
		t.Fatalf("ChinesePinyinInitials(细胞活力测定) = %q, want to contain xbhl", got)
	}
	if got := ChinesePinyinFull("创面愈合"); !strings.Contains(got, "chuangmian") {
		t.Fatalf("ChinesePinyinFull(创面愈合) = %q, want to contain chuangmian", got)
	}

	// 2. Verify monochrome file-kind icons (.csv -> Table, .png -> Image, .pdf -> FileText, plain .md -> FileText, scheduled .md -> FlaskConical).
	sh := &Shell{
		VaultTree:       tree,
		VaultFiles:      files,
		VaultTagsByPath: idx.TagsByPath(),
		PinnedNotes:     []string{"ExoGel-DM/创面愈合记录.md"},
	}
	csvNode := sh.findTreeLeafNode("ExoGel-DM/data/od450_raw.csv")
	pngNode := sh.findTreeLeafNode("ExoGel-DM/data/Fig1/wound.png")
	pdfNode := sh.findTreeLeafNode("ExoGel-DM/data/report.pdf")
	plainNode := sh.findTreeLeafNode("ExoGel-DM/创面愈合记录.md")
	expNode := sh.findTreeLeafNode("ExoGel-DM/细胞活力测定.md")
	if iconForTreeNode(csvNode) != lucide.Table() {
		t.Fatalf("expected CSV node icon to be lucide.Table()")
	}
	if iconForTreeNode(pngNode) != lucide.Image() {
		t.Fatalf("expected PNG node icon to be lucide.Image()")
	}
	if iconForTreeNode(pdfNode) != lucide.FileText() {
		t.Fatalf("expected PDF node icon to be lucide.FileText()")
	}
	if iconForTreeNode(plainNode) != lucide.FileText() {
		t.Fatalf("expected plain .md note icon to be lucide.FileText()")
	}
	if iconForTreeNode(expNode) != lucide.FlaskConical() {
		t.Fatalf("expected scheduled/step experiment note icon to be lucide.FlaskConical()")
	}

	// 3. Verify Pinyin, #tag, and ext: matching.
	if !MatchesTreeFilter(expNode, "xbhl", sh.tagsForRelPath(expNode.RelPath)) {
		t.Fatalf("expected Pinyin initials 'xbhl' to match 细胞活力测定")
	}
	if !MatchesTreeFilter(expNode, "xibao #cck8", sh.tagsForRelPath(expNode.RelPath)) {
		t.Fatalf("expected full Pinyin + #cck8 tag to match 细胞活力测定")
	}
	if !MatchesTreeFilter(csvNode, "ext:csv", nil) || MatchesTreeFilter(expNode, "ext:csv", nil) {
		t.Fatalf("expected ext:csv to match ONLY CSV files")
	}

	// 4. Render sidebar in ui.NewTesterWith: check Pinned section, Refresh button, and Filter query.
	refreshed := false
	sh.OnRefreshVault = func() { refreshed = true }
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderNavigation()
	}, 320, 720, ui.TesterOptions{})
	tt.Frame()

	if !tt.HasText("置顶 / 常用") {
		t.Fatalf("expected top Pinned section rendered, texts=%v", tt.Texts())
	}
	// Bug #12: top-level project folder starts expanded while data/ subfolder starts collapsed.
	if !sh.folderOpen["ExoGel-DM"] {
		t.Fatalf("expected project folder ExoGel-DM expanded by default")
	}
	if sh.folderOpen["ExoGel-DM/data"] {
		t.Fatalf("expected project data/ subfolder ExoGel-DM/data collapsed by default")
	}
	if tt.HasText("od450_raw.csv") {
		t.Fatalf("expected od450_raw.csv hidden while ExoGel-DM/data is collapsed by default")
	}

	tt.Click("刷新文件树")
	tt.Frame()
	if !refreshed {
		t.Fatalf("expected clicking 刷新文件树 button to invoke OnRefreshVault")
	}

	// Apply ext:csv filter -> data/ auto-expands, only od450_raw.csv remains visible, 创面愈合记录 hidden.
	sh.signalPool().String("tree-filter-query", &sh.TreeFilterQuery).Set("ext:csv")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("od450_raw.csv") {
		t.Fatalf("expected od450_raw.csv visible under ext:csv filter, texts=%v", tt.Texts())
	}
	if tt.HasText("创面愈合记录") {
		t.Fatalf("expected 创面愈合记录 filtered out under ext:csv, texts=%v", tt.Texts())
	}

	// Clearing filter returns data/ to collapsed; clicking data expands it manually.
	sh.signalPool().String("tree-filter-query", &sh.TreeFilterQuery).Set("")
	tt.Frame()
	tt.Frame()
	if tt.HasText("od450_raw.csv") {
		t.Fatalf("expected od450_raw.csv collapsed again after clearing filter")
	}
	if err := tt.Click("data"); err != nil {
		t.Fatalf("click data folder: %v", err)
	}
	tt.Frame()
	if !sh.folderOpen["ExoGel-DM/data"] || !tt.HasText("od450_raw.csv") {
		t.Fatalf("expected clicking data folder to expand it and show od450_raw.csv, open=%v texts=%v", sh.folderOpen["ExoGel-DM/data"], tt.Texts())
	}
}

func TestFolderLevelPinAndCustomDataDirDefaultCollapsed(t *testing.T) {
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.SetProjectDataDir("HydroGel", "原始数据"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.CreateNote("HydroGel", "凝胶降解测试", "", "# 凝胶降解测试\n"); err != nil {
		t.Fatal(err)
	}
	rawCSV := v.AbsPath("HydroGel/原始数据/degradation.csv")
	if err := os.MkdirAll(filepath.Dir(rawCSV), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rawCSV, []byte("Day,MassPct\n1,98.2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tree, files, err := v.ScanTree()
	if err != nil {
		t.Fatal(err)
	}
	sh := &Shell{
		VaultTree:   tree,
		VaultFiles:  files,
		PinnedNotes: []string{"HydroGel"},
		folderOpen:  map[string]bool{"HydroGel": false},
	}
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderNavigation()
	}, 240, 720, ui.TesterOptions{})
	tt.Frame()

	// Verify custom data dir (IsDataDir=true) defaults to collapsed even after opening HydroGel.
	if !tt.HasText("置顶 / 常用") || !tt.HasText("HydroGel") {
		t.Fatalf("expected pinned folder HydroGel rendered in 置顶 / 常用, texts=%v", tt.Texts())
	}
	// Clicking pinned folder row expands HydroGel and selects it.
	if err := tt.Click("HydroGel"); err != nil {
		t.Fatalf("click pinned folder HydroGel: %v", err)
	}
	tt.Frame()
	if !sh.folderOpen["HydroGel"] || sh.SelectedTreePath != "HydroGel" {
		t.Fatalf("expected clicking pinned folder to select & expand HydroGel, open=%v sel=%q", sh.folderOpen["HydroGel"], sh.SelectedTreePath)
	}
	if sh.folderOpen["HydroGel/原始数据"] {
		t.Fatalf("expected custom data dir 原始数据 collapsed by default")
	}
	if tt.HasText("degradation.csv") {
		t.Fatalf("expected degradation.csv hidden while custom data dir is collapsed")
	}

	// Toggling pin removes folder from PinnedNotes cleanly.
	sh.togglePinnedNote("HydroGel")
	if sh.isPinnedNote("HydroGel") {
		t.Fatalf("expected HydroGel unpinned after togglePinnedNote")
	}
	sh.togglePinnedNote("HydroGel")
	if !sh.isPinnedNote("HydroGel") {
		t.Fatalf("expected HydroGel re-pinned after second togglePinnedNote")
	}
}

func TestSyncTabsWithVaultFilesPrunesOrphansAndPreservesDirtyAndTemplates(t *testing.T) {
	dir := t.TempDir()
	tplAbs := filepath.Join(dir, "templates", "CCK-8.md")
	if err := os.MkdirAll(filepath.Dir(tplAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tplAbs, []byte("# CCK-8 模板\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	dirtyPaths := map[string]bool{"proj/dirty_deleted.md": true}
	sh := &Shell{
		VaultPathInput: dir,
		IsFileDirty:    func(rel string) bool { return dirtyPaths[rel] },
		VaultTree: &vault.TreeNode{
			RelPath: "",
			IsDir:   true,
			Children: []*vault.TreeNode{
				{
					RelPath: "proj",
					Name:    "proj",
					IsDir:   true,
					Children: []*vault.TreeNode{
						{RelPath: "proj/alive.md", Name: "alive.md"},
						{RelPath: "proj/data/alive.csv", Name: "alive.csv"},
					},
				},
			},
		},
		VaultFiles: []vault.FileEntry{
			{RelPath: "proj/alive.md", FileKind: vault.FileKindNote},
			{RelPath: "proj/data/alive.csv", IsAsset: true, FileKind: vault.FileKindData},
		},
	}
	sh.EnsureTabs()
	sh.OpenFileInPane(sh.ActivePaneID, "proj/alive.md", "Alive", ModeEdit, false)
	sh.OpenFileInPane(sh.ActivePaneID, "proj/deleted_note.md", "Deleted Note", ModeEdit, false)
	sh.OpenFileInPane(sh.ActivePaneID, "proj/data/alive.csv", "alive.csv", ModeEdit, false)
	sh.OpenFileInPane(sh.ActivePaneID, "proj/data/deleted.csv", "deleted.csv", ModeEdit, false)
	sh.OpenFileInPane(sh.ActivePaneID, "proj/dirty_deleted.md", "Dirty Deleted", ModeEdit, false)
	sh.OpenFileInPane(sh.ActivePaneID, "templates/CCK-8.md", "CCK-8 模板", ModeEdit, false)
	sh.OpenFileInPane(sh.ActivePaneID, "templates/deleted_tpl.md", "Deleted Tpl", ModeEdit, false)

	if !sh.SyncTabsWithVaultFiles() {
		t.Fatalf("expected SyncTabsWithVaultFiles to prune missing tabs")
	}

	pane := sh.ActivePane()
	gotPaths := map[string]bool{}
	for _, tab := range pane.Tabs {
		if tab.Kind == TabFile {
			gotPaths[tab.FilePath] = true
		}
	}
	for _, mustKeep := range []string{"proj/alive.md", "proj/data/alive.csv", "proj/dirty_deleted.md", "templates/CCK-8.md"} {
		if !gotPaths[mustKeep] {
			t.Fatalf("expected tab %q preserved, remaining=%v", mustKeep, gotPaths)
		}
	}
	for _, mustDrop := range []string{"proj/deleted_note.md", "proj/data/deleted.csv", "templates/deleted_tpl.md"} {
		if gotPaths[mustDrop] {
			t.Fatalf("expected deleted orphan tab %q pruned, remaining=%v", mustDrop, gotPaths)
		}
	}
	// History must also drop deleted paths so Back never resurrects orphan tabs.
	for _, h := range sh.History {
		if h.FilePath == "proj/deleted_note.md" || h.FilePath == "proj/data/deleted.csv" {
			t.Fatalf("expected deleted file %q removed from nav history", h.FilePath)
		}
	}
}

func TestDesktopStatusBarPreviewAssetMetadataAndWideCSVScrollCue(t *testing.T) {
	if !IsPreviewableAssetPath("ExoGel/data/od450.csv") || !IsPreviewableAssetPath("ExoGel/data/report.pdf") {
		t.Fatalf("expected .csv and .pdf to be previewable asset paths")
	}
	if IsPreviewableAssetPath("ExoGel/day1.md") || IsPreviewableAssetPath("") {
		t.Fatalf("expected .md and empty path NOT previewable asset paths")
	}

	dir := t.TempDir()
	// Create a 40-row x 7-column CSV file (wide enough to overflow a narrow viewport).
	var sb strings.Builder
	sb.WriteString("Well,Group,Replicate,OD450_Raw,Blank_Sub,Viability_Pct,Notes_Extended_Column\n")
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&sb, "W%02d,HydroGel-A,R%d,0.%03d,0.%03d,98.%d,Sample note for well %02d\n", i, (i%3)+1, 400+i, 350+i, i%10, i)
	}
	csvRel := "ExoGel/data/cck8_40x7.csv"
	csvAbs := filepath.Join(dir, filepath.FromSlash(csvRel))
	if err := os.MkdirAll(filepath.Dir(csvAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(csvAbs, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	pdfRel := "ExoGel/data/protocol.pdf"
	pdfAbs := filepath.Join(dir, filepath.FromSlash(pdfRel))
	if err := os.WriteFile(pdfAbs, []byte(strings.Repeat("%PDF-1.7\n", 160)), 0o644); err != nil {
		t.Fatal(err)
	}

	// Verify desktop status bar shows honest CSV metadata instead of "0 步骤 · 0 模块".
	var sh *Shell
	sh = &Shell{
		VaultPathInput:  dir,
		StatusMetaLabel: "0 步骤 · 0 模块",
		StatusSaveLabel: "实时已保存",
		RenderTabContent: func(_ *PaneNode, tab WorkspaceTab) {
			if IsPreviewableAssetPath(tab.FilePath) {
				c := ui.Current()
				tok := theme.GetTokens(ui.Untrack(c.Theme))
				data := LoadFilePreview(tab.FilePath, filepath.Join(dir, filepath.FromSlash(tab.FilePath)), nil)
				sh.RenderFilePreview(tok, data)
			}
		},
	}
	sh.EnsureTabs()
	sh.OpenFileInPane(sh.ActivePaneID, csvRel, "cck8_40x7.csv", ModeEdit, false)

	tt := render(sh.RenderSplitView, 720, 620)
	tt.Frame()
	tt.Frame()

	if tt.HasText("0 步骤 · 0 模块") {
		t.Fatalf("CSV preview status bar must NOT show '0 步骤 · 0 模块', texts=%v", tt.Texts())
	}
	if !tt.HasText("只读预览 · 40 行 × 7 列 · UTF-8") {
		t.Fatalf("expected CSV preview status bar '只读预览 · 40 行 × 7 列 · UTF-8', texts=%v", tt.Texts())
	}

	// Verify wide CSV overflows horizontally and activates right-edge scroll cue logic.
	st := sh.scrollStateFor("csv-preview:" + csvRel)
	if st.MaxX() <= 1 {
		t.Fatalf("expected 7-column CSV in 720px viewport to overflow horizontally (MaxX > 1), got MaxX=%.1f", st.MaxX())
	}
	if showL, showR := csvPreviewFadeVisibility(0, st.MaxX()); showL || !showR {
		t.Fatalf("at X=0 expected (false, true), got (%v, %v)", showL, showR)
	}
	if showL, showR := csvPreviewFadeVisibility(st.MaxX()*0.5, st.MaxX()); !showL || !showR {
		t.Fatalf("mid-scroll expected (true, true), got (%v, %v)", showL, showR)
	}
	if showL, showR := csvPreviewFadeVisibility(st.MaxX(), st.MaxX()); !showL || showR {
		t.Fatalf("at MaxX expected (true, false), got (%v, %v)", showL, showR)
	}

	// Switch to PDF asset tab -> status bar shows PDF + file size, never "0 步骤 · 0 模块".
	sh.OpenFileInPane(sh.ActivePaneID, pdfRel, "protocol.pdf", ModeEdit, false)
	sh.Invalidate()
	tt.Frame()
	if tt.HasText("0 步骤 · 0 模块") {
		t.Fatalf("PDF preview status bar must NOT show '0 步骤 · 0 模块', texts=%v", tt.Texts())
	}
	if !tt.HasText("只读预览 · PDF ·") {
		t.Fatalf("expected PDF preview status bar metadata, texts=%v", tt.Texts())
	}
}

func TestFooterCounterExcludesTemplatesAndNonNoteAssets(t *testing.T) {
	sh := &Shell{
		VaultTree: &vault.TreeNode{RelPath: "", IsDir: true},
		VaultFiles: []vault.FileEntry{
			{RelPath: "templates/CCK8.md", IsTemplate: true, FileKind: vault.FileKindNote},
			{RelPath: "templates/WB.md", IsTemplate: true, FileKind: vault.FileKindNote},
			{RelPath: "templates/ELISA.md", IsTemplate: true, FileKind: vault.FileKindNote},
			{RelPath: "templates/IF.md", IsTemplate: true, FileKind: vault.FileKindNote},
			{RelPath: "ExoGel/data/od.csv", IsAsset: true, FileKind: vault.FileKindData},
			{RelPath: "ExoGel/data/Fig1/fig.png", IsAsset: true, FileKind: vault.FileKindImage},
		},
	}
	if got := sh.UserNoteCount(); got != 0 {
		t.Fatalf("expected UserNoteCount()=0 for vault with only 4 templates + 2 assets, got %d", got)
	}

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.withHost(func() {
			sh.navigationFooter()
		})
	}, 260, 48, ui.TesterOptions{})
	tt.Frame()
	if !tt.HasText("AsterLab · 0 份笔记") {
		t.Fatalf("expected honest footer 'AsterLab · 0 份笔记' (NOT 4 份实验), got texts=%v", tt.Texts())
	}

	sh.VaultFiles = append(sh.VaultFiles,
		vault.FileEntry{RelPath: "ExoGel/day1.md", FileKind: vault.FileKindNote},
		vault.FileEntry{RelPath: "ExoGel/day2.md", FileKind: vault.FileKindNote},
	)
	sh.Invalidate()
	tt.Frame()
	if !tt.HasText("AsterLab · 2 份笔记") {
		t.Fatalf("expected 'AsterLab · 2 份笔记', got texts=%v", tt.Texts())
	}
}

func TestCloseOtherTabsActionAndCallback(t *testing.T) {
	closedCallbackFired := false
	sh := &Shell{
		OnCloseOtherTabs: func(_, _ string) { closedCallbackFired = true },
	}
	sh.EnsureTabs()
	sh.OpenFileInPane(sh.ActivePaneID, "proj/a.md", "A", ModeEdit, false)
	sh.OpenFileInPane(sh.ActivePaneID, "proj/b.md", "B", ModeEdit, false)
	sh.OpenFileInPane(sh.ActivePaneID, "proj/c.md", "C", ModeEdit, false)

	pane := sh.ActivePane()
	if len(pane.Tabs) != 4 { // Home + A + B + C
		t.Fatalf("expected 4 tabs, got %d", len(pane.Tabs))
	}
	keepID := pane.Tabs[2].ID // B
	sh.CloseOtherTabs(pane.ID, keepID)
	if !closedCallbackFired {
		t.Fatalf("expected OnCloseOtherTabs callback invoked")
	}
	if len(pane.Tabs) != 2 || pane.Tabs[0].Kind != TabHome || pane.Tabs[1].ID != keepID {
		t.Fatalf("expected only pinned Home + kept tab B remaining, got %+v", pane.Tabs)
	}
}

func TestCSV50RowReadOnlyPreviewAndHeavyFileMetadataCard(t *testing.T) {
	dir := t.TempDir()
	// 1. Write a 120-row CSV file -> preview MUST cap at 50 data rows while reporting 120 total.
	var sb strings.Builder
	sb.WriteString("Well,Group,OD450\n")
	for i := 1; i <= 120; i++ {
		fmt.Fprintf(&sb, "W%03d,ExoGel,%.3f\n", i, 0.250+float64(i)*0.001)
	}
	csvAbs := filepath.Join(dir, "plate_120rows.csv")
	if err := os.WriteFile(csvAbs, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	csvPrev := LoadFilePreview("ExoGel-DM/data/plate_120rows.csv", csvAbs, nil)
	if !csvPrev.IsTabular || csvPrev.TotalRows != 120 || csvPrev.TotalCols != 3 || len(csvPrev.Rows) != MaxCSVPreviewRows {
		t.Fatalf("unexpected CSV preview model: tabular=%v total=%d cols=%d rows=%d",
			csvPrev.IsTabular, csvPrev.TotalRows, csvPrev.TotalCols, len(csvPrev.Rows))
	}

	var openedSys, sentNous string
	sh := &Shell{
		VaultPathInput:   dir,
		OnOpenSystemFile: func(rel string) { openedSys = rel },
		OnSendFileToNous: func(rel string) { sentNous = rel },
	}
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.withHost(func() {
			sh.RenderFilePreview(theme.GetTokens(c.Theme()), csvPrev)
		})
	}, 960, 680, ui.TesterOptions{})
	tt.Frame()

	for _, want := range []string{"plate_120rows.csv", "120 行 × 3 列", "仅展示前 50 行 · 共 120 行（只读预览）", "用系统软件打开"} {
		if !tt.HasText(want) {
			t.Fatalf("CSV preview missing %q; texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("发给 AsterNous 分析") {
		t.Fatalf("expected '发给 AsterNous 分析' tucked into right-click context menu, not shown prominently on CSV header")
	}
	if tt.HasText("W051") {
		t.Fatalf("expected row 51 (W051) NOT rendered in 50-row capped preview")
	}

	tt.Click("用系统软件打开")
	tt.RightClickAt(ui.Point{X: 240, Y: 200})
	tt.Frame()
	if !tt.HasText("发给 AsterNous 分析") {
		t.Fatalf("expected '发给 AsterNous 分析' in CSV right-click context menu; texts=%v", tt.Texts())
	}
	tt.Click("发给 AsterNous 分析")
	tt.Frame()
	if openedSys != "ExoGel-DM/data/plate_120rows.csv" {
		t.Fatalf("expected OnOpenSystemFile called with relPath, got %q", openedSys)
	}
	if sentNous != "ExoGel-DM/data/plate_120rows.csv" {
		t.Fatalf("expected OnSendFileToNous called with relPath, got %q", sentNous)
	}

	// Verify built-in SendFileToNous attaches canonical vault:// reference and opens AsterNous drawer.
	sh.OnSendFileToNous = nil
	sh.SendFileToNous("ExoGel-DM/data/plate_120rows.csv")
	if !sh.RightOpen || sh.RightTab != 3 {
		t.Fatalf("expected SendFileToNous to open right AsterNous drawer (RightOpen=true, RightTab=3), got open=%v tab=%d", sh.RightOpen, sh.RightTab)
	}
	if draft := sh.ActiveNousStore().Input.Peek(); !strings.Contains(draft, "ExoGel-DM/data/plate_120rows.csv") && len(sh.ActiveNousStore().DraftRefTokens.Peek()) == 0 {
		t.Fatalf("expected canonical vault reference in Nous composer draft/tokens, got draft=%q tokens=%+v", draft, sh.ActiveNousStore().DraftRefTokens.Peek())
	}

	// 2. Heavy-File Metadata Card for `.pdf` with backlinks.
	pdfAbs := filepath.Join(dir, "supplement.pdf")
	if err := os.WriteFile(pdfAbs, []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pdfPrev := LoadFilePreview("ExoGel-DM/data/supplement.pdf", pdfAbs, []vault.LinkRef{
		{SourceRel: "ExoGel-DM/summary.md", SourceTitle: "实验总结", Kind: "markdown"},
	})
	if pdfPrev.IsTabular {
		t.Fatalf("expected PDF preview NOT tabular")
	}
	ttPDF := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.withHost(func() {
			sh.RenderFilePreview(theme.GetTokens(c.Theme()), pdfPrev)
		})
	}, 960, 680, ui.TesterOptions{})
	ttPDF.Frame()
	for _, want := range []string{"supplement.pdf", "文件信息卡 · PDF", "反向引用 (1)", "实验总结", "用系统软件打开"} {
		if !ttPDF.HasText(want) {
			t.Fatalf("PDF metadata card missing %q; texts=%v", want, ttPDF.Texts())
		}
	}
	if ttPDF.HasText("发给 AsterNous 分析") {
		t.Fatalf("expected '发给 AsterNous 分析' tucked into right-click context menu on PDF preview too")
	}
}

func TestPolyglotUXPixelVerifyScreenshots(t *testing.T) {
	shotDir := strings.TrimSpace(os.Getenv("ASTERLAB_SHOT_DIR"))
	if shotDir == "" {
		t.Skip("set ASTERLAB_SHOT_DIR to emit pixel verification screenshots")
	}
	if err := os.MkdirAll(shotDir, 0o755); err != nil {
		t.Fatal(err)
	}
	savePNG := func(name string, tt *ui.Tester) {
		t.Helper()
		img := tt.Image()
		if img == nil {
			t.Fatalf("nil screenshot image for %s", name)
		}
		f, err := os.Create(filepath.Join(shotDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = v.CreateNote("ExoGel-DM", "MRSA 生物膜结晶紫定量", "2026-12-27", "---\ntitle: MRSA 生物膜结晶紫定量\ndate: 2026-12-27\n---\n\n# MRSA 生物膜结晶紫定量\n")
	_, _ = v.CreateNote("ExoGel-DM", "水凝胶创面愈合记录", "", "# 水凝胶创面愈合记录\n")
	var sb strings.Builder
	sb.WriteString("Well,Group,Replicate,OD450_Raw,Blank_Sub,Viability_Pct,Temp_C,Notes_Extended_Column\n")
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&sb, "W%02d,HydroGel-A,R%d,0.%03d,0.%03d,98.%d,37.0,Sample note for well %02d\n", i, (i%3)+1, 400+i, 350+i, i%10, i)
	}
	csvRel := "ExoGel-DM/data/biofilm_od450_40x8.csv"
	csvAbs := v.AbsPath(csvRel)
	_ = os.MkdirAll(filepath.Dir(csvAbs), 0o755)
	_ = os.WriteFile(csvAbs, []byte(sb.String()), 0o644)
	tree, files, err := v.ScanTree()
	if err != nil {
		t.Fatal(err)
	}

	var sh *Shell
	sh = &Shell{
		VaultPathInput:  root,
		VaultTree:       tree,
		VaultFiles:      files,
		PinnedNotes:     []string{"ExoGel-DM", "ExoGel-DM/水凝胶创面愈合记录.md"},
		StatusMetaLabel: "0 步骤 · 0 模块",
		Experiments: []ExperimentItem{
			{ID: "e1", Folder: "ExoGel-DM", FilePath: "ExoGel-DM/MRSA 生物膜结晶紫定量.md", Title: "MRSA 生物膜结晶紫定量", Date: "2026-12-27", Stage: StageReady},
			{ID: "e2", Folder: "ExoGel-DM", FilePath: "ExoGel-DM/水凝胶创面愈合记录.md", Title: "水凝胶创面愈合记录", Date: "2026-12-26", Stage: StageReady},
		},
		RenderTabContent: func(_ *PaneNode, tab WorkspaceTab) {
			if IsPreviewableAssetPath(tab.FilePath) {
				c := ui.Current()
				tok := theme.GetTokens(ui.Untrack(c.Theme))
				data := LoadFilePreview(tab.FilePath, v.AbsPath(tab.FilePath), nil)
				sh.RenderFilePreview(tok, data)
			}
		},
	}
	sh.EnsureTabs()
	sh.OpenFileInPane(sh.ActivePaneID, csvRel, "biofilm_od450_40x8.csv", ModeEdit, false)

	// 1. 244px sidebar (default collapsed data/, pinned folder + file, shortened filter placeholder)
	ttSide := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderNavigation()
	}, 244, 720, ui.TesterOptions{})
	ttSide.Frame()
	savePNG("01_sidebar_244px.png", ttSide)

	// 2. Full desktop window (1120x680) showing wide CSV preview + horizontal scrollbar + right fade cue + honest status bar
	ttCSV := render(sh.RenderSplitView, 1120, 680)
	ttCSV.Frame()
	ttCSV.Frame()
	savePNG("02_wide_csv_preview_status.png", ttCSV)

	// 3. Ctrl+O Quick Switcher with mixed pinyin query "shengwm"
	sh.PaletteOpen = true
	sh.PaletteMode = ""
	sh.PaletteQuery = "shengwm"
	sh.signalPool().Bool("palette-open", &sh.PaletteOpen).Set(true)
	sh.signalPool().String("palette-mode", &sh.PaletteMode).Set("")
	sh.signalPool().String("palette-query", &sh.PaletteQuery).Set("shengwm")
	sh.Invalidate()
	ttCSV.Frame()
	ttCSV.Frame()
	savePNG("03_ctrl_o_pinyin_shengwm.png", ttCSV)
}

