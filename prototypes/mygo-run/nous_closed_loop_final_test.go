package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/modules/runs"
)

func writeStubPNGForMainTest(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 12, G: 180, B: 90, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
}

func TestClosedLoop_MediaArtifactRoutingNeverOpensAsterMLEditor(t *testing.T) {
	a := newNousBridgeTestApp(t)
	a.shell.EnsureTabs()

	pngRel := "exports/plot_4pl.png"
	pngAbs := filepath.Join(a.vault.Root, filepath.FromSlash(pngRel))
	writeStubPNGForMainTest(t, pngAbs)

	// 1. Direct OnOpenMediaArtifact via handleOpenMediaArtifact
	if err := a.handleOpenMediaArtifact(pngAbs); err != nil {
		t.Fatalf("handleOpenMediaArtifact(abs): %v", err)
	}
	if !a.shell.IsNousMediaLightboxOpen() || a.shell.NousMediaLightboxPath() != pngAbs {
		t.Fatalf("expected native media lightbox open for %q, open=%v path=%q", pngAbs, a.shell.IsNousMediaLightboxOpen(), a.shell.NousMediaLightboxPath())
	}
	a.shell.CloseNousMediaLightbox()

	// 2. vault://<media-file> MUST route to native media lightbox, NEVER TabFile / docStore.Open
	if err := a.handleWorkspaceURI("vault://" + pngRel); err != nil {
		t.Fatalf("handleWorkspaceURI(vault://png): %v", err)
	}
	if !a.shell.IsNousMediaLightboxOpen() || a.shell.NousMediaLightboxPath() != pngAbs {
		t.Fatalf("vault://png did not open native media lightbox")
	}
	a.shell.CloseNousMediaLightbox()

	// 3. file://<media-file> MUST route to native media lightbox
	if err := a.handleWorkspaceURI("file://" + filepath.ToSlash(pngAbs)); err != nil {
		t.Fatalf("handleWorkspaceURI(file://png): %v", err)
	}
	if !a.shell.IsNousMediaLightboxOpen() || a.shell.NousMediaLightboxPath() != pngAbs {
		t.Fatalf("file://png did not open native media lightbox")
	}
	a.shell.CloseNousMediaLightbox()

	// 4. openVaultIntentInActivePane with a media file MUST ALSO route to native lightbox
	a.openVaultIntentInActivePane(shell.OpenExperimentIntent{FilePath: pngRel})
	if !a.shell.IsNousMediaLightboxOpen() {
		t.Fatalf("openVaultIntentInActivePane(png) did not route to native media lightbox")
	}
	for _, tab := range a.shell.ActivePane().Tabs {
		if strings.HasSuffix(strings.ToLower(tab.FilePath), ".png") {
			t.Fatalf("PNG file must NEVER be opened as a TabFile: %+v", tab)
		}
	}
}

func TestClosedLoop_RunModeLiveRefreshAndSplitPaneSync(t *testing.T) {
	a := newNousBridgeTestApp(t)
	a.liveViews = map[string]*asterdoc.View{}
	a.shell.EnsureTabs()

	relA := "run_a.asterml"
	relB := "split_b.asterml"
	srcA1 := "---\nasterml: \"2.1\"\ntitle: \"Run A\"\n---\n\n# Run A\n\n```asterlab\nkind: checklist\nid: chk-1\nschema: 1\nitems:\n  - {id: i1, label: \"Step 1\", done: false}\n```\n"
	srcA2 := strings.ReplaceAll(srcA1, "done: false", "done: true")
	srcB1 := "---\nasterml: \"2.1\"\ntitle: \"Split B\"\n---\n\n# Split B\n"
	srcB2 := "---\nasterml: \"2.1\"\ntitle: \"Split B Updated\"\n---\n\n# Split B Updated\n"

	_ = os.WriteFile(filepath.Join(a.vault.Root, relA), []byte(srcA1), 0o644)
	_ = os.WriteFile(filepath.Join(a.vault.Root, relB), []byte(srcB1), 0o644)

	ldA, err := a.docStore.Open(relA)
	if err != nil {
		t.Fatalf("open A: %v", err)
	}
	ldB, err := a.docStore.Open(relB)
	if err != nil {
		t.Fatalf("open B: %v", err)
	}

	viewA := &asterdoc.View{Doc: ldA.Parsed}
	viewB := &asterdoc.View{Doc: ldB.Parsed}
	a.liveViews["pane-1|"+relA] = viewA
	a.liveViews["pane-2|"+relB] = viewB

	// Put active tab in ModeLab (Run mode)!
	a.shell.OpenFileInPane(a.shell.ActivePaneID, relA, "Run A", shell.ModeLab, false)

	// Simulate external run.check disk write on A and split edit on B.
	_ = os.WriteFile(filepath.Join(a.vault.Root, relA), []byte(srcA2), 0o644)
	_ = os.WriteFile(filepath.Join(a.vault.Root, relB), []byte(srcB2), 0o644)

	// Call handleNousCommitted from a background goroutine (must refresh ModeLab + split pane safely).
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		a.handleNousCommitted(srcA2)
	}()
	wg.Wait()

	if !strings.Contains(ldA.Source, "done: true") {
		t.Fatalf("expected ModeLab LiveDocument A refreshed with done:true, got:\n%s", ldA.Source)
	}
	if viewA.Doc == nil || viewA.Doc.Source != ldA.Parsed.Source {
		t.Fatalf("expected live Run viewA.Doc updated after handleNousCommitted in ModeLab")
	}

	// Verify notifyDomainMutated("run") ALSO refreshes split pane B.
	a.notifyDomainMutated("run")
	if !strings.Contains(ldB.Source, "Split B Updated") {
		t.Fatalf("expected split pane LiveDocument B refreshed on notifyDomainMutated(\"run\"), got:\n%s", ldB.Source)
	}
	if viewB.Doc == nil || !strings.Contains(viewB.Doc.Source, "Split B Updated") {
		t.Fatalf("expected split pane viewB.Doc updated")
	}
}

func TestClosedLoop_AllRemainingInlineURISchemesHandled(t *testing.T) {
	a := newNousBridgeTestApp(t)
	a.shell.EnsureTabs()

	rel := "assay.asterml"
	_ = os.WriteFile(filepath.Join(a.vault.Root, rel), []byte("---\nasterml: \"2.1\"\ntitle: \"Assay\"\n---\n\n# Assay\n"), 0o644)
	a.shell.OpenFileInPane(a.shell.ActivePaneID, rel, "Assay", shell.ModeEdit, false)
	_, _, _ = a.nousUpsertPantryItem(runs.PantryUpsert{Name: "Triton X-100", Location: "常温"}, &tools.PantryItemMeta{CatalogNo: "T8787"})

	// 1. run:// switches active tab to ModeLab
	if err := a.handleWorkspaceURI("run://step/step-1"); err != nil {
		t.Fatalf("run:// failed: %v", err)
	}
	if tab := a.shell.ActiveTab(); tab == nil || tab.Mode != shell.ModeLab {
		t.Fatalf("expected ModeLab after run://, got %+v", tab)
	}

	// 2. timer:// opens right drawer to tab 1 (速算与计时)
	if err := a.handleWorkspaceURI("timer://bench"); err != nil {
		t.Fatalf("timer:// failed: %v", err)
	}
	if !a.shell.RightOpen || a.shell.RightTab != 1 {
		t.Fatalf("expected RightOpen=true RightTab=1 after timer://, got open=%v tab=%d", a.shell.RightOpen, a.shell.RightTab)
	}

	// 3. ui:// navigates cleanly
	if err := a.handleWorkspaceURI("ui://calendar"); err != nil {
		t.Fatalf("ui:// failed: %v", err)
	}
	if tab := a.shell.ActiveTab(); tab == nil || tab.Kind != shell.TabCalendar {
		t.Fatalf("expected TabCalendar after ui://calendar, got %+v", tab)
	}

	// 4. cfg:// opens settings modal
	if err := a.handleWorkspaceURI("cfg://settings"); err != nil {
		t.Fatalf("cfg:// failed: %v", err)
	}
	if !a.shell.VaultSettingsOpen {
		t.Fatal("expected VaultSettingsOpen=true after cfg://settings")
	}

	// 5. reagent:// opens pantry focused on matching reagent
	if err := a.handleWorkspaceURI("reagent://T8787"); err != nil {
		t.Fatalf("reagent:// failed: %v", err)
	}

	// 6. source:// opens file in ModeSource
	if err := a.handleWorkspaceURI("source://" + rel + "#L1"); err != nil {
		t.Fatalf("source:// failed: %v", err)
	}
	if tab := a.shell.ActiveTab(); tab == nil || tab.Mode != shell.ModeSource {
		t.Fatalf("expected ModeSource after source://, got %+v", tab)
	}

	// 7. pmc:// and rrid:// validate empty IDs cleanly (proving they hit their dedicated cases, NOT default!)
	if err := a.handleWorkspaceURI("pmc://"); err == nil || !strings.Contains(err.Error(), "PMC") {
		t.Fatalf("expected pmc:// handler (not default unsupported), got: %v", err)
	}
	if err := a.handleWorkspaceURI("rrid://"); err == nil || !strings.Contains(err.Error(), "RRID") {
		t.Fatalf("expected rrid:// handler (not default unsupported), got: %v", err)
	}
}
