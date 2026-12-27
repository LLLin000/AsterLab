package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
	nousui "github.com/LLLin000/AsterNous/ui"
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
	refs := store.DraftRefTokens.Peek()
	if len(refs) != 1 || refs[0].URI != "vault://ExoGel-DM/data/plate_120rows.csv" || refs[0].Label != "plate_120rows.csv" {
		t.Fatalf("expected canonical DraftRefTokens chip, got %+v", refs)
	}
	mat := store.MaterializePromptWithRefs(store.Input.Peek())
	if !strings.Contains(mat, "@[plate_120rows.csv](vault://ExoGel-DM/data/plate_120rows.csv)") {
		t.Fatalf("expected materialized canonical URI reference, got %q", mat)
	}

	// Second call for same file is idempotent.
	before := store.Input.Peek()
	s.SendFileToNous("ExoGel-DM/data/plate_120rows.csv")
	if store.Input.Peek() != before || len(store.DraftRefTokens.Peek()) != 1 {
		t.Fatalf("expected idempotent SendFileToNous, input=%q refs=%+v", store.Input.Peek(), store.DraftRefTokens.Peek())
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
