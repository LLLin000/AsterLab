package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/egoist/mygo/ui"
)

func TestNousUXPolish_SendFileToNousCanonicalChipAndIdempotency(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()
	s := &Shell{VaultPathInput: vaultDir, nousStaticOrb: true}
	s.EnsureTabs()
	t.Cleanup(s.CloseNous)

	s.SendFileToNous("ExoGel-DM/data/plate_120rows.csv")
	store := s.ActiveNousStore()
	if store == nil {
		t.Fatal("expected active Nous store")
	}
	if !s.RightOpen || s.RightTab != 3 {
		t.Fatalf("expected right Nous drawer open, open=%v tab=%d", s.RightOpen, s.RightTab)
	}
	if store.FocusComposerSeq.Peek() < 1 {
		t.Fatalf("expected SendFileToNous to request composer auto-focus, FocusComposerSeq=%d", store.FocusComposerSeq.Peek())
	}
	if strings.Contains(store.Input.Peek(), "@plate_120rows.csv") {
		t.Fatalf("expected SendFileToNous to avoid duplicating raw @filename in composer text, got %q", store.Input.Peek())
	}
	refs := store.DraftRefTokens.Peek()
	if len(refs) != 1 || refs[0].URI != "vault://ExoGel-DM/data/plate_120rows.csv" || refs[0].Label != "plate_120rows.csv" {
		t.Fatalf("expected canonical DraftRefTokens chip, got %+v", refs)
	}
	mat := store.MaterializePromptWithRefs(store.Input.Peek())
	if !strings.Contains(mat, "@[plate_120rows.csv](vault://ExoGel-DM/data/plate_120rows.csv)") {
		t.Fatalf("expected materialized canonical URI reference, got %q", mat)
	}

	// Second call for same file is idempotent and still focuses composer.
	before := store.Input.Peek()
	beforeFocus := store.FocusComposerSeq.Peek()
	s.SendFileToNous("ExoGel-DM/data/plate_120rows.csv")
	if store.Input.Peek() != before || len(store.DraftRefTokens.Peek()) != 1 {
		t.Fatalf("expected idempotent SendFileToNous, input=%q refs=%+v", store.Input.Peek(), store.DraftRefTokens.Peek())
	}
	if store.FocusComposerSeq.Peek() <= beforeFocus {
		t.Fatalf("expected repeat SendFileToNous to focus composer again, before=%d after=%d", beforeFocus, store.FocusComposerSeq.Peek())
	}
}

func TestNousUXPolish_FilePreviewContextAndAssetFuzzyAtRefs(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()
	s := &Shell{
		VaultPathInput: vaultDir,
		nousStaticOrb:  true,
		OutlineSteps: []OutlineItem{
			{ID: "step-stale", Title: "旧实验步骤", IsStep: true, Active: true},
		},
		NousActiveSelection: func() string { return "旧选区" },
		VaultFiles: []vault.FileEntry{
			{RelPath: "生物膜/实验记录.md", Title: "生物膜抑制实验", Folder: "生物膜"},
			{RelPath: "生物膜/data/od450_raw.csv", Name: "od450_raw.csv", Folder: "生物膜/data", IsAsset: true, FileKind: vault.FileKindData},
			{RelPath: "生物膜/data/gel_band.png", Name: "gel_band.png", Folder: "生物膜/data", IsAsset: true, FileKind: vault.FileKindImage},
		},
	}
	s.EnsureTabs()
	t.Cleanup(s.CloseNous)

	// Non-note CSV TabFile must emit file_preview with empty FocusStep/SelectedSummary.
	s.OpenFileInPane(s.ActivePaneID, "生物膜/data/od450_raw.csv", "od450_raw.csv", ModeEdit, false)
	ctx := s.BuildActivePageContext()
	if ctx.PageKind != "file_preview" || ctx.FocusStep != "" || ctx.SelectedSummary != "" || ctx.DocPath != "" {
		t.Fatalf("expected clean file_preview ActivePageContext without stale .md leak, got %+v", ctx)
	}

	// CJK Pinyin FuzzyMatch ("swm" -> "生物膜") and IsAsset CSV/PNG files must match in @ references.
	cands := s.queryNousReferences("vault", "swm")
	if len(cands) == 0 || !strings.Contains(cands[0].URI, "生物膜") {
		t.Fatalf("expected Pinyin FuzzyMatch 'swm' to match 生物膜 note, got %+v", cands)
	}
	csvCands := s.queryNousReferences("file", "od450")
	if len(csvCands) == 0 || csvCands[0].URI != "vault://生物膜/data/od450_raw.csv" {
		t.Fatalf("expected IsAsset CSV included in @file references, got %+v", csvCands)
	}
}

func TestNousUXPolish_PinNoteMD_CSVInAppPreview_SlashSettings_SVGBackdrop(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()
	csvRel := "data/plate.csv"
	csvAbs := filepath.Join(vaultDir, filepath.FromSlash(csvRel))
	if err := os.MkdirAll(filepath.Dir(csvAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(csvAbs, []byte("well,od\nA1,0.5\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := &Shell{VaultPathInput: vaultDir, nousStaticOrb: true}
	s.EnsureTabs()
	t.Cleanup(s.CloseNous)

	// 1. resolveNousPinTarget accepts .md notes as PinKindFile.
	kind, target, _ := s.resolveNousPinTarget("vault://proj/exp.md")
	if kind != vault.PinKindFile || target != "proj/exp.md" {
		t.Fatalf("expected .md vault pin as PinKindFile, got kind=%q target=%q", kind, target)
	}

	// 2. Vault-relative .csv opens in built-in TabFile preview, NOT external OS opener.
	if _, _, isMedia := IsMediaArtifactPath(csvRel); isMedia {
		t.Fatalf("expected .csv NOT classified as external-only media")
	}
	if err := s.OpenMediaArtifact("vault://" + csvRel); err != nil {
		t.Fatalf("OpenMediaArtifact(vault://data/plate.csv): %v", err)
	}
	if tab := s.ActiveTab(); tab == nil || tab.Kind != TabFile || tab.FilePath != csvRel {
		t.Fatalf("expected vault CSV opened in built-in TabFile preview, got %+v", tab)
	}

	// 3. /settings invokes AsterLab's docked settings toggle.
	store := s.ensureNousStore()
	if !nousui.ExecuteSlashCommand(store, s.nousChatCallbacksForSession(nil, true), "/settings") {
		t.Fatal("expected /settings handled")
	}
	if !s.ensureNousDockedSettings().Peek() {
		t.Fatal("expected /settings to open AsterLab docked Nous settings")
	}

	// 4. Transparent dark-ink SVG uses light paper plate inside darkroom lightbox.
	darkTok := theme.DarkTokens()
	lightTok := theme.LightTokens()
	darkInkSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><path d="M10 10 L90 90" stroke="#000000" fill="none"/></svg>`
	bg, _ := nousSVGPlateColors(darkTok, darkInkSVG)
	if bg != lightTok.Canvas {
		t.Fatalf("expected light paper plate for transparent dark-ink SVG, got %v want %v", bg, lightTok.Canvas)
	}
}

func TestNousUXPolish_RefuseInsertIntoReadOnlyCSVAndNonNoteViews(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()
	csvRel := "data/cart_killing_facs_20261227.csv"
	csvAbs := filepath.Join(vaultDir, filepath.FromSlash(csvRel))
	if err := os.MkdirAll(filepath.Dir(csvAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	origCSV := "Sample_ID,Group,ET_Ratio,Replicate,Killing_Pct\nS1,CAR-T,10:1,1,84.3\n"
	if err := os.WriteFile(csvAbs, []byte(origCSV), 0o644); err != nil {
		t.Fatal(err)
	}
	mdRel := "cart_killing_note.md"
	mdAbs := filepath.Join(vaultDir, mdRel)
	if err := os.WriteFile(mdAbs, []byte("# CAR-T 杀伤实验\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	insertCalls := 0
	s := &Shell{
		VaultPathInput: vaultDir,
		nousStaticOrb:  true,
		OnNousInsertAsterML: func(_ string) error {
			insertCalls++
			return nil
		},
	}
	s.EnsureTabs()
	t.Cleanup(s.CloseNous)

	// 1. Active TabFile is read-only .csv: MUST refuse without touching CSV or calling OnNousInsertAsterML.
	s.OpenFileInPane(s.ActivePaneID, csvRel, filepath.Base(csvRel), ModeEdit, false)
	cb := s.nousChatCallbacksForSession(nil, true)
	if ok := cb.OnInsertAsterMLChecked("### 总结\nCAR-T 杀伤率 84.3%"); ok {
		t.Fatal("expected OnInsertAsterMLChecked to refuse writing into read-only .csv tab")
	}
	cb.OnInsertAsterML("### 不应写入 CSV")
	if err := s.ensureNous().InsertAsterML("### 也不应写入 CSV"); err == nil {
		t.Fatal("expected LiveController.InsertAsterML to refuse writing into read-only .csv tab")
	}
	if insertCalls != 0 {
		t.Fatalf("OnNousInsertAsterML must NEVER be invoked on read-only .csv tab, called %d times", insertCalls)
	}
	gotCSV, err := os.ReadFile(csvAbs)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotCSV) != origCSV {
		t.Fatalf("read-only CSV was corrupted!\ngot:\n%s\nwant:\n%s", string(gotCSV), origCSV)
	}
	toasts := s.Toasts.Items()
	if len(toasts) == 0 || toasts[len(toasts)-1].Tone != kit.ToastInfo || !strings.Contains(toasts[len(toasts)-1].Message, "当前页为只读文件") {
		t.Fatalf("expected calm ToastInfo refusing read-only insert, toasts=%+v", toasts)
	}

	// 2. Direct nousadapter guard also refuses .csv paths even if invoked directly.
	directCtrl := nousadapter.NewLiveController(nousadapter.DocProvider{
		Path:      func() string { return csvAbs },
		VaultRoot: func() string { return vaultDir },
	}, nil)
	if err := directCtrl.InsertAsterML("### direct write"); err == nil {
		t.Fatal("expected nousadapter.InsertAsterML to reject .csv path directly")
	}
	gotCSV2, _ := os.ReadFile(csvAbs)
	if string(gotCSV2) != origCSV {
		t.Fatalf("direct nousadapter write mutated CSV!\ngot:\n%s", string(gotCSV2))
	}

	// 3. Non-note workspace tabs (Gallery, Pantry, Calendar, Home) also refuse cleanly.
	for _, tc := range []struct {
		name string
		open func()
	}{
		{"Gallery", s.OpenGalleryTab},
		{"Pantry", s.OpenPantryTab},
		{"Calendar", s.OpenCalendarTab},
		{"Home", s.OpenHomeTab},
	} {
		tc.open()
		if ok := cb.OnInsertAsterMLChecked("### 非笔记页插入"); ok {
			t.Fatalf("expected refusal on special tab %s", tc.name)
		}
	}
	if insertCalls != 0 {
		t.Fatalf("expected 0 insert calls across read-only/special tabs, got %d", insertCalls)
	}

	// 4. Switching to an editable .md note allows insert normally.
	s.OpenFileInPane(s.ActivePaneID, mdRel, "CAR-T 杀伤实验", ModeEdit, false)
	if ok := cb.OnInsertAsterMLChecked("### 复盘结论\n10:1 效靶比杀伤率最高。"); !ok {
		t.Fatal("expected OnInsertAsterMLChecked to succeed on editable .md note tab")
	}
	if insertCalls != 1 {
		t.Fatalf("expected OnNousInsertAsterML called once on .md note, got %d", insertCalls)
	}
}

func TestNousUXPolish_AtMentionsDeduplicateGalleryImages(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()
	s := &Shell{
		VaultPathInput: vaultDir,
		nousStaticOrb:  true,
		VaultFiles: []vault.FileEntry{
			{RelPath: "CAR-T/data/fig_cart_killing_24h.png", Name: "fig_cart_killing_24h.png", Folder: "CAR-T/data", IsAsset: true, FileKind: vault.FileKindImage},
			{RelPath: "CAR-T/data/cart_killing_facs_20261227.csv", Name: "cart_killing_facs_20261227.csv", Folder: "CAR-T/data", IsAsset: true, FileKind: vault.FileKindData},
		},
	}
	s.EnsureTabs()
	t.Cleanup(s.CloseNous)

	// Seed the cached reference snapshot with the same figure indexed in Gallery.
	snap := s.ensureNousRefSnapshot()
	snap.mu.Lock()
	snap.fetchedAt = time.Now()
	snap.galleryItems = []scicamera.GalleryItem{
		{
			LabPhotoID: "fig_cart_killing_24h",
			RelPath:    "CAR-T/data/fig_cart_killing_24h.png",
			PreviewRel: "CAR-T/data/fig_cart_killing_24h.png",
		},
	}
	snap.mu.Unlock()

	cands := s.queryNousReferences("", "fig_cart_killing")
	if len(cands) != 1 {
		t.Fatalf("expected fig_cart_killing_24h.png deduplicated to 1 candidate in global @, got %d: %+v", len(cands), cands)
	}
	if cands[0].Kind != "gallery" {
		t.Fatalf("expected deduplicated image surfaced under gallery (实验图库), got %+v", cands[0])
	}
}

func TestNousUXPolish_MobileSheetExplicitCloseButton(t *testing.T) {
	isolateNousTestEnv(t)
	vaultDir := t.TempDir()
	s := &Shell{
		VaultPathInput:      vaultDir,
		nousStaticOrb:       true,
		MobileNousSheetOpen: true,
	}
	s.EnsureTabs()
	t.Cleanup(s.CloseNous)

	tt := ui.NewTesterWith(func() {
		s.renderDockedAsterNous()
	}, 402, 760, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("关闭科研助手"); err != nil {
		t.Fatalf("expected explicit × close button (关闭科研助手) in mobile AsterNous sheet header: %v", err)
	}
	tt.Frame()
	if s.MobileNousSheetOpen {
		t.Fatal("expected clicking mobile sheet × close button to set MobileNousSheetOpen=false")
	}
}

func TestFilePreview_CSVNumericRightAlignAndSmartWidths(t *testing.T) {
	headers := []string{"Sample_ID", "Group", "ET_Ratio", "Replicate", "Killing_Pct", "Mean_SD", "Viability", "Notes"}
	rows := [][]string{
		{"S01", "CAR-T", "10:1", "1", "84.3%", "84.3 ± 2.1", "96.5", "24h"},
		{"S02", "CAR-T", "5:1", "2", "68.1%", "68.1 ± 3.4", "95.2", "24h"},
		{"S03", "Mock-T", "1:1", "3", "11.4%", "11.4 ± 1.2", "N/A", "ctrl"},
	}
	numCols := detectPreviewNumericCols(rows, len(headers))
	wantNum := []bool{false, false, true, true, true, true, true, false}
	for i, want := range wantNum {
		if numCols[i] != want {
			t.Fatalf("col %d (%s) numeric=%v, want %v (all=%v)", i, headers[i], numCols[i], want, numCols)
		}
	}

	widths := computePreviewColWidths(headers, rows, len(headers))
	if len(widths) != len(headers) {
		t.Fatalf("expected %d widths, got %d", len(headers), len(widths))
	}
	// Short columns like ET_Ratio and Replicate should be compact (< 96px), not bloated.
	if widths[2] >= 96 || widths[3] >= 96 {
		t.Fatalf("expected compact widths for ET_Ratio/Replicate (<96px), got ET_Ratio=%v Replicate=%v (all=%v)", widths[2], widths[3], widths)
	}
	var sum float32 = 48
	for i, w := range widths {
		if w < 56 || w > 220 {
			t.Fatalf("col %d width %v out of [56, 220]", i, w)
		}
		if int(w)%4 != 0 {
			t.Fatalf("col %d width %v not snapped to 4px grid", i, w)
		}
		sum += w
	}
	if sum > 820 {
		t.Fatalf("expected 8-column CSV preview table to fit comfortably (<= 820px), got %v (widths=%v)", sum, widths)
	}
}
