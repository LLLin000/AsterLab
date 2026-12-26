package shell

import (
	"fmt"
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
	tt.Click("刷新文件树")
	tt.Frame()
	if !refreshed {
		t.Fatalf("expected clicking 刷新文件树 button to invoke OnRefreshVault")
	}

	// Apply ext:csv filter -> only od450_raw.csv remains visible, 创面愈合记录 hidden.
	sh.signalPool().String("tree-filter-query", &sh.TreeFilterQuery).Set("ext:csv")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("od450_raw.csv") {
		t.Fatalf("expected od450_raw.csv visible under ext:csv filter, texts=%v", tt.Texts())
	}
	if tt.HasText("创面愈合记录") {
		t.Fatalf("expected 创面愈合记录 filtered out under ext:csv, texts=%v", tt.Texts())
	}
}

func TestFooterCounterExcludesTemplatesAndNonNoteAssets(t *testing.T) {
	sh := &Shell{
		VaultTree: &vault.TreeNode{RelPath: "", IsDir: true},
		VaultFiles: []vault.FileEntry{
			{RelPath: "templates/CCK8.asterml", IsTemplate: true, FileKind: vault.FileKindNote},
			{RelPath: "templates/WB.asterml", IsTemplate: true, FileKind: vault.FileKindNote},
			{RelPath: "templates/ELISA.asterml", IsTemplate: true, FileKind: vault.FileKindNote},
			{RelPath: "templates/IF.asterml", IsTemplate: true, FileKind: vault.FileKindNote},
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
		vault.FileEntry{RelPath: "ExoGel/day2.asterml", FileKind: vault.FileKindNote},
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

	for _, want := range []string{"plate_120rows.csv", "120 行 × 3 列", "仅展示前 50 行 · 共 120 行（只读预览）", "用系统软件打开", "发给 AsterNous 分析"} {
		if !tt.HasText(want) {
			t.Fatalf("CSV preview missing %q; texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("W051") {
		t.Fatalf("expected row 51 (W051) NOT rendered in 50-row capped preview")
	}

	tt.Click("用系统软件打开")
	tt.Click("发给 AsterNous 分析")
	tt.Frame()
	if openedSys != "ExoGel-DM/data/plate_120rows.csv" {
		t.Fatalf("expected OnOpenSystemFile called with relPath, got %q", openedSys)
	}
	if sentNous != "ExoGel-DM/data/plate_120rows.csv" {
		t.Fatalf("expected OnSendFileToNous called with relPath, got %q", sentNous)
	}

	// Verify built-in SendFileToNous attaches @vault://file/<rel> and opens AsterNous drawer.
	sh.OnSendFileToNous = nil
	sh.SendFileToNous("ExoGel-DM/data/plate_120rows.csv")
	if !sh.RightOpen || sh.RightTab != 3 {
		t.Fatalf("expected SendFileToNous to open right AsterNous drawer (RightOpen=true, RightTab=3), got open=%v tab=%d", sh.RightOpen, sh.RightTab)
	}
	if draft := sh.ActiveNousStore().Input.Peek(); !strings.Contains(draft, "@vault://file/ExoGel-DM/data/plate_120rows.csv") {
		t.Fatalf("expected @vault://file/ token in Nous composer draft, got %q", draft)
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
	for _, want := range []string{"supplement.pdf", "文件信息卡 · PDF", "反向引用 (1)", "实验总结", "用系统软件打开", "发给 AsterNous 分析"} {
		if !ttPDF.HasText(want) {
			t.Fatalf("PDF metadata card missing %q; texts=%v", want, ttPDF.Texts())
		}
	}
}
