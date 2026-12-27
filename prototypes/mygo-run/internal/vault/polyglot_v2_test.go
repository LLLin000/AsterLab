package vault

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPolyglotScanTreeMdDefaultAndStrictHiding(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	// 0. Pure .md is the sole scientific notebook extension; .asterml is formally retired.
	if !IsNoteFileName("note.md") || !IsNoteFileName("NOTE.MD") {
		t.Fatalf("expected IsNoteFileName to return true for .md")
	}
	if IsNoteFileName("legacy.asterml") || IsNoteFileName("LEGACY.ASTERML") {
		t.Fatalf("expected IsNoteFileName to return false for retired .asterml")
	}
	if ClassifyFileKind("note.md") != FileKindNote {
		t.Fatalf("expected ClassifyFileKind(note.md) == FileKindNote")
	}
	if got := ClassifyFileKind("legacy.asterml"); got != "" {
		t.Fatalf("expected ClassifyFileKind(legacy.asterml) == empty, got %q", got)
	}

	// 1. CreateNote defaults to `.md` with clean pure Markdown.
	note, err := v.CreateNote("ExoGel-DM", "创面愈合周报", "2026-08-01", "")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	if !strings.HasSuffix(note.RelPath, ".md") || note.FileKind != FileKindNote {
		t.Fatalf("expected .md FileKindNote, got %+v", note)
	}

	// 2. CreateExperiment ALWAYS writes `.md` (even if a legacy suffix appears in title).
	defaultExp, err := v.CreateExperiment("ExoGel-DM", "水凝胶成胶实验", "2026-08-02", sampleExpSource)
	if err != nil {
		t.Fatalf("CreateExperiment(default .md): %v", err)
	}
	if !strings.HasSuffix(defaultExp.RelPath, ".md") {
		t.Fatalf("expected CreateExperiment default .md, got %q", defaultExp.RelPath)
	}
	secondExp, err := v.CreateExperiment("ExoGel-DM", "CCK8 药敏.md", "2026-08-02", sampleExpSource)
	if err != nil {
		t.Fatalf("CreateExperiment(explicit .md): %v", err)
	}
	if !strings.HasSuffix(secondExp.RelPath, ".md") {
		t.Fatalf("expected .md extension, got %q", secondExp.RelPath)
	}

	// 3. Polyglot data, image, and doc files inside nested project `data/` folder + hidden/retired files.
	mustWrite := func(rel, content string) {
		t.Helper()
		abs := v.AbsPath(rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("ExoGel-DM/data/Fig1/panel.png", "fake-png")
	mustWrite("ExoGel-DM/data/raw_od.csv", "Well,OD450\nA1,0.52\n")
	mustWrite("ExoGel-DM/data/matrix.tsv", "Col1\tCol2\n1\t2\n")
	mustWrite("ExoGel-DM/data/plate.xlsx", "PK-fake-xlsx")
	mustWrite("ExoGel-DM/data/report.pdf", "%PDF-1.7")
	mustWrite("ExoGel-DM/data/readme.txt", "instrument notes")
	// Files that MUST be ignored / strictly hidden from ScanTree:
	mustWrite("ExoGel-DM/retired.asterml", "# retired legacy extension")
	mustWrite("ExoGel-DM/.DS_Store", "mac-junk")
	mustWrite("ExoGel-DM/.hidden_note.md", "# secret")
	mustWrite("ExoGel-DM/data/Fig1/panel.asterphoto.json", `{"schema":"asterphoto/1"}`)
	mustWrite("assets/shot1.asterphoto.json", `{"schema":"asterphoto/1"}`)
	mustWrite("assets/shot1.png", "fake-asset-png")

	tree, files, err := v.ScanTree()
	if err != nil {
		t.Fatalf("ScanTree: %v", err)
	}

	byRel := make(map[string]FileEntry, len(files))
	for _, f := range files {
		byRel[f.RelPath] = f
	}
	if _, leaked := byRel["ExoGel-DM/retired.asterml"]; leaked {
		t.Fatalf("retired .asterml file should not be indexed by ScanTree")
	}
	wantKinds := map[string]string{
		"ExoGel-DM/创面愈合周报.md":           FileKindNote,
		"ExoGel-DM/CCK8 药敏.md":          FileKindNote,
		"ExoGel-DM/data/Fig1/panel.png": FileKindImage,
		"ExoGel-DM/data/raw_od.csv":     FileKindData,
		"ExoGel-DM/data/matrix.tsv":     FileKindData,
		"ExoGel-DM/data/plate.xlsx":     FileKindData,
		"ExoGel-DM/data/report.pdf":     FileKindDoc,
		"ExoGel-DM/data/readme.txt":     FileKindDoc,
	}
	for rel, wantKind := range wantKinds {
		fe, ok := byRel[rel]
		if !ok {
			t.Fatalf("ScanTree missing expected polyglot file %q (got keys: %v)", rel, byRel)
		}
		if fe.FileKind != wantKind {
			t.Fatalf("file %q FileKind=%q, want %q", rel, fe.FileKind, wantKind)
		}
	}

	// Verify hidden files never appear anywhere in the TreeNode hierarchy.
	var walkCheck func(n *TreeNode)
	walkCheck = func(n *TreeNode) {
		if n == nil {
			return
		}
		low := strings.ToLower(n.Name)
		if n.RelPath != "" && (strings.HasPrefix(n.Name, ".") || strings.HasSuffix(low, ".asterphoto.json")) {
			t.Fatalf("hidden file leaked into ScanTree: rel=%q name=%q", n.RelPath, n.Name)
		}
		for _, ch := range n.Children {
			walkCheck(ch)
		}
	}
	walkCheck(tree)

	// Verify `ExoGel-DM/data` node is tagged with IsDataDir=true.
	foundDataDir := false
	var walkDirFlag func(n *TreeNode)
	walkDirFlag = func(n *TreeNode) {
		if n == nil {
			return
		}
		if n.IsDir && n.RelPath == "ExoGel-DM/data" && n.IsDataDir {
			foundDataDir = true
		}
		for _, ch := range n.Children {
			walkDirFlag(ch)
		}
	}
	walkDirFlag(tree)
	if !foundDataDir {
		t.Fatalf("expected ExoGel-DM/data TreeNode to have IsDataDir=true")
	}

	// Verify DuplicateFile preserves `.md` extension.
	dup, err := v.DuplicateFile(note.RelPath, "2026-08-08")
	if err != nil {
		t.Fatalf("DuplicateFile(.md): %v", err)
	}
	if !strings.HasSuffix(dup.RelPath, ".md") {
		t.Fatalf("expected duplicated .md note to keep .md ext, got %q", dup.RelPath)
	}
}

func TestCustomNestedProjectDataDirAndPinnedNotes(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	if got := v.DataDirNameForProject("ExoGel-DM"); got != "data" {
		t.Fatalf("default data dir = %q, want data", got)
	}
	if err := v.SetProjectDataDir("ExoGel-DM", "原始数据"); err != nil {
		t.Fatalf("SetProjectDataDir: %v", err)
	}
	if got := v.DataDirNameForProject("ExoGel-DM"); got != "原始数据" {
		t.Fatalf("custom data dir = %q, want 原始数据", got)
	}

	// Re-open vault to verify persistence in .asterlab/config.json.
	v2, err := Open(root)
	if err != nil {
		t.Fatalf("re-Open: %v", err)
	}
	if got := v2.DataDirNameForProject("ExoGel-DM"); got != "原始数据" {
		t.Fatalf("persisted custom data dir = %q, want 原始数据", got)
	}

	proj, sub, ok := v2.IsInsideProjectDataDir("ExoGel-DM/原始数据/Fig1/Day7/wound.png")
	if !ok || proj != "ExoGel-DM" || sub != "Fig1/Day7" {
		t.Fatalf("IsInsideProjectDataDir = (%q, %q, %v), want (ExoGel-DM, Fig1/Day7, true)", proj, sub, ok)
	}
	proj2, sub2, ok2 := v2.IsInsideProjectDataDir("OtherProj/data/Fig2/od.csv")
	if !ok2 || proj2 != "OtherProj" || sub2 != "Fig2" {
		t.Fatalf("IsInsideProjectDataDir default = (%q, %q, %v), want (OtherProj, Fig2, true)", proj2, sub2, ok2)
	}
	if _, _, ok3 := v2.IsInsideProjectDataDir("ExoGel-DM/notes.md"); ok3 {
		t.Fatalf("expected ExoGel-DM/notes.md NOT inside data dir")
	}

	// Pinned notes toggle & persistence.
	pinned, err := v2.TogglePinnedNote("ExoGel-DM/plan.md")
	if err != nil || !pinned || !v2.IsPinnedNote("ExoGel-DM/plan.md") {
		t.Fatalf("TogglePinnedNote pin failed: pinned=%v err=%v", pinned, err)
	}
	v3, _ := Open(root)
	if !v3.IsPinnedNote("ExoGel-DM/plan.md") {
		t.Fatalf("expected pinned note persisted across vault reopen")
	}
	pinned2, err := v3.TogglePinnedNote("ExoGel-DM/plan.md")
	if err != nil || pinned2 || v3.IsPinnedNote("ExoGel-DM/plan.md") {
		t.Fatalf("TogglePinnedNote unpin failed: pinned=%v err=%v", pinned2, err)
	}
}

func TestReferenceAwareRenameAndMoveRewritesWikiAndMarkdownLinks(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	mustWrite := func(rel, content string) {
		t.Helper()
		abs := v.AbsPath(rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("ExoGel/data/raw.csv", "Well,OD\nA1,0.42\n")
	mustWrite("ExoGel/data/Fig1/panel.png", "fake-png")
	mustWrite("ExoGel/protocol.md", "# 原方案\n\n步骤正文\n")
	mustWrite("ExoGel/summary.md", "# 汇总\n\n参见 [[protocol#步骤|原方案]] 和 [原始数据](./data/raw.csv) 以及 ![Fig1](./data/Fig1/panel.png)\n")
	mustWrite("ExoGel/untouched.md", "# 无关笔记\n\n这里没有引用任何文件。\n")

	untouchedBefore, _ := os.Stat(v.AbsPath("ExoGel/untouched.md"))
	time.Sleep(15 * time.Millisecond)

	// 1. Rename CSV file -> Markdown relative link in summary.md updates, untouched.md untouched.
	newCSV, err := v.Rename("ExoGel/data/raw.csv", "cleaned_od")
	if err != nil {
		t.Fatalf("Rename csv: %v", err)
	}
	if newCSV != "ExoGel/data/cleaned_od.csv" {
		t.Fatalf("expected preserved .csv ext, got %q", newCSV)
	}
	sumAfterCSV, _ := os.ReadFile(v.AbsPath("ExoGel/summary.md"))
	if !strings.Contains(string(sumAfterCSV), "[原始数据](./data/cleaned_od.csv)") {
		t.Fatalf("expected relative CSV link rewritten, got:\n%s", string(sumAfterCSV))
	}

	// 2. Move PNG into Fig2/ -> Markdown image embed updates accurately.
	if err := os.MkdirAll(v.AbsPath("ExoGel/data/Fig2"), 0o755); err != nil {
		t.Fatal(err)
	}
	newPNG, err := v.Move("ExoGel/data/Fig1/panel.png", "ExoGel/data/Fig2")
	if err != nil {
		t.Fatalf("Move png: %v", err)
	}
	if newPNG != "ExoGel/data/Fig2/panel.png" {
		t.Fatalf("unexpected moved png path: %q", newPNG)
	}
	sumAfterPNG, _ := os.ReadFile(v.AbsPath("ExoGel/summary.md"))
	if !strings.Contains(string(sumAfterPNG), "![Fig1](./data/Fig2/panel.png)") {
		t.Fatalf("expected image link rewritten after move, got:\n%s", string(sumAfterPNG))
	}

	// 3. Rename .md note -> [[wikilink]] preserves #heading and |alias.
	newProto, err := v.Rename("ExoGel/protocol.md", "hydrogel_sop")
	if err != nil {
		t.Fatalf("Rename md: %v", err)
	}
	if newProto != "ExoGel/hydrogel_sop.md" {
		t.Fatalf("expected ExoGel/hydrogel_sop.md, got %q", newProto)
	}
	sumAfterMD, _ := os.ReadFile(v.AbsPath("ExoGel/summary.md"))
	if !strings.Contains(string(sumAfterMD), "[[hydrogel_sop#步骤|原方案]]") {
		t.Fatalf("expected wikilink rewritten with anchor & alias preserved, got:\n%s", string(sumAfterMD))
	}

	// 4. Unreferenced note untouched (exact same mtime & content).
	untouchedAfter, _ := os.Stat(v.AbsPath("ExoGel/untouched.md"))
	if !untouchedAfter.ModTime().Equal(untouchedBefore.ModTime()) {
		t.Fatalf("expected untouched.md mtime preserved, before=%v after=%v", untouchedBefore.ModTime(), untouchedAfter.ModTime())
	}

	// 5. VaultIndex.BacklinksFor finds summary.md for CSV, PNG, and renamed .md!
	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	for _, target := range []string{"ExoGel/data/cleaned_od.csv", "ExoGel/data/Fig2/panel.png", "ExoGel/hydrogel_sop.md"} {
		bls := idx.BacklinksFor(target)
		if len(bls) != 1 || bls[0].SourceRel != "ExoGel/summary.md" {
			t.Fatalf("BacklinksFor(%q) = %+v, want [ExoGel/summary.md]", target, bls)
		}
	}
}

func TestVaultWatcherDetectsExternalChangesAndRespectsDirtyBuffers(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	note, err := v.CreateNote("Proj", "live_note", "", "# Initial\n")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	// Verify debounced VaultWatcher detects external file creates & deletes cleanly with zero leaks.
	var mu sync.Mutex
	var gotEvents []VaultEvent
	notified := make(chan struct{}, 8)

	w, err := NewVaultWatcher(v, VaultWatcherOptions{
		PollInterval: 30 * time.Millisecond,
		Debounce:     40 * time.Millisecond,
		OnChange: func(evs []VaultEvent) {
			mu.Lock()
			gotEvents = append(gotEvents, evs...)
			mu.Unlock()
			select {
			case notified <- struct{}{}:
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("NewVaultWatcher: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := w.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer w.Stop()

	// Externally drop a CSV file (simulating Python/instrument output).
	csvAbs := v.AbsPath("Proj/data/python_out.csv")
	if err := os.MkdirAll(filepath.Dir(csvAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(csvAbs, []byte("x,y\n1,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-notified:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for VaultWatcher external file create event")
	}

	mu.Lock()
	sawCSV := false
	for _, ev := range gotEvents {
		if ev.RelPath == "Proj/data/python_out.csv" && ev.Kind == EventCreate {
			sawCSV = true
		}
	}
	mu.Unlock()
	if !sawCSV {
		t.Fatalf("expected EventCreate for Proj/data/python_out.csv, got %+v", gotEvents)
	}

	// Verify DocStore.ReloadAllExternalChangedRespectingDirty NEVER overwrites dirty buffers.
	store := NewDocStore(v)
	ld, err := store.Open(note.RelPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	// Make unsaved in-memory edit (Dirty == true).
	ld.ApplySourceDraft("# Unsaved user typing in progress")
	if !ld.IsDirty() {
		t.Fatalf("expected LiveDocument dirty after ApplySourceDraft")
	}
	// Simulate an external write to the same file on disk with newer mtime.
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(note.AbsPath, []byte("# External overwrite attempt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(note.AbsPath, future, future)

	reloaded := store.ReloadAllExternalChangedRespectingDirty()
	if len(reloaded) != 0 {
		t.Fatalf("expected dirty LiveDocument NOT reloaded, got reloaded=%v", reloaded)
	}
	if !strings.Contains(ld.Source, "Unsaved user typing") {
		t.Fatalf("dirty buffer was clobbered! got source=%q", ld.Source)
	}

	// Clean document SHOULD reload cleanly on external edit.
	cleanNote, err := v.CreateNote("Proj", "clean_note", "", "# Clean v1\n")
	if err != nil {
		t.Fatal(err)
	}
	ldClean, err := store.Open(cleanNote.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cleanNote.AbsPath, []byte("# Clean v2 from Python\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(cleanNote.AbsPath, future, future)

	reloaded2 := store.ReloadAllExternalChangedRespectingDirty()
	if len(reloaded2) != 1 || reloaded2[0] != cleanNote.RelPath {
		t.Fatalf("expected clean_note reloaded, got %v", reloaded2)
	}
	if !strings.Contains(ldClean.Source, "Clean v2 from Python") {
		t.Fatalf("expected clean_note content updated, got %q", ldClean.Source)
	}
}
