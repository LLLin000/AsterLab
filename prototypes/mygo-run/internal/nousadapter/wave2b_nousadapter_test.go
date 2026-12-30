package nousadapter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/vault"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

func TestWave2B_BlocksReadOnlyCSVPDFTemplateAndSealedTargets(t *testing.T) {
	dir := t.TempDir()
	ops := []tx.EditOp{{CommandID: "doc.append_note", Args: map[string]any{"text": "AI conclusion"}}}

	// 1. Read-only non-note files (.csv, .tsv, .pdf, .png) must be hard-blocked.
	for _, name := range []string{"plate1.csv", "reads.tsv", "paper.pdf", "blot.png"} {
		full := filepath.Join(dir, name)
		orig := "raw-" + name
		if err := os.WriteFile(full, []byte(orig), 0o600); err != nil {
			t.Fatal(err)
		}
		h := NewHost(DocProvider{
			Path:      func() string { return full },
			Source:    func() string { return orig },
			VaultRoot: func() string { return dir },
		})
		if _, err := h.Docs.PreviewEdit(h.Docs.DiskHash(), ops); !errors.Is(err, ErrReadOnlyNonNoteTarget) {
			t.Fatalf("%s PreviewEdit err = %v, want ErrReadOnlyNonNoteTarget", name, err)
		}
		if _, err := h.Docs.CommitEdit(h.Docs.DiskHash(), "k-"+name, ops); !errors.Is(err, ErrReadOnlyNonNoteTarget) {
			t.Fatalf("%s CommitEdit err = %v, want ErrReadOnlyNonNoteTarget", name, err)
		}
		after, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != orig {
			t.Fatalf("%s bytes mutated! got=%q want=%q", name, string(after), orig)
		}
	}

	// 2. Default templates/ directory is hard-blocked even without IsTemplate callback.
	tplDir := filepath.Join(dir, "templates")
	if err := os.MkdirAll(tplDir, 0o700); err != nil {
		t.Fatal(err)
	}
	tplPath := filepath.Join(tplDir, "pcr.md")
	if err := os.WriteFile(tplPath, []byte(testDocSource), 0o600); err != nil {
		t.Fatal(err)
	}
	hTpl := NewHost(DocProvider{
		Path:      func() string { return tplPath },
		Source:    func() string { return testDocSource },
		VaultRoot: func() string { return dir },
	})
	if _, err := hTpl.Docs.PreviewEdit(hTpl.Docs.DiskHash(), ops); !errors.Is(err, ErrReadOnlyTemplateTarget) {
		t.Fatalf("template PreviewEdit err = %v, want ErrReadOnlyTemplateTarget", err)
	}
	if _, err := hTpl.Docs.CommitEdit(hTpl.Docs.DiskHash(), "k-tpl", ops); !errors.Is(err, ErrReadOnlyTemplateTarget) {
		t.Fatalf("template CommitEdit err = %v, want ErrReadOnlyTemplateTarget", err)
	}

	// 3. Explicit IsTemplate callback blocks custom template folder.
	customTpl := filepath.Join(dir, "custom_tpl", "elisa.md")
	if err := os.MkdirAll(filepath.Dir(customTpl), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(customTpl, []byte(testDocSource), 0o600); err != nil {
		t.Fatal(err)
	}
	hCustomTpl := NewHost(DocProvider{
		Path:       func() string { return customTpl },
		Source:     func() string { return testDocSource },
		VaultRoot:  func() string { return dir },
		IsTemplate: func(rel string) bool { return strings.HasPrefix(rel, "custom_tpl/") },
	})
	if _, err := hCustomTpl.Docs.CommitEdit(hCustomTpl.Docs.DiskHash(), "k-ctpl", ops); !errors.Is(err, ErrReadOnlyTemplateTarget) {
		t.Fatalf("custom template CommitEdit err = %v, want ErrReadOnlyTemplateTarget", err)
	}

	// 4. Sealed .md document is hard-blocked via IsSealed.
	sealedPath := filepath.Join(dir, "sealed.md")
	if err := os.WriteFile(sealedPath, []byte(testDocSource), 0o600); err != nil {
		t.Fatal(err)
	}
	hSealed := NewHost(DocProvider{
		Path:      func() string { return sealedPath },
		Source:    func() string { return testDocSource },
		VaultRoot: func() string { return dir },
		IsSealed:  func(rel string) bool { return rel == "sealed.md" },
	})
	if _, err := hSealed.Docs.PreviewEdit(hSealed.Docs.DiskHash(), ops); !errors.Is(err, ErrSealedDocumentTarget) {
		t.Fatalf("sealed PreviewEdit err = %v, want ErrSealedDocumentTarget", err)
	}
	if _, err := hSealed.Docs.CommitEdit(hSealed.Docs.DiskHash(), "k-sealed", ops); !errors.Is(err, ErrSealedDocumentTarget) {
		t.Fatalf("sealed CommitEdit err = %v, want ErrSealedDocumentTarget", err)
	}
}

func TestWave2B_SuggestTargetMarkdownNotesRouting(t *testing.T) {
	files := []VaultFileEntry{
		{RelPath: "projA/data/plate1.csv", Title: "Plate 1", Date: "2026-12-30"},
		{RelPath: "projA/data/summary.md", Title: "Data Summary", Date: "2026-12-28"},
		{RelPath: "projA/exp-old.md", Title: "Exp Old", Date: "2026-12-20"},
		{RelPath: "projA/exp-linked.md", Title: "Exp Linked", Date: "2026-12-15"},
		{RelPath: "projA/exp-sealed.md", Title: "Exp Sealed", Date: "2026-12-30"},
		{RelPath: "templates/pcr.md", Title: "PCR Template", Date: "2026-12-30"},
		{RelPath: "projB/other.md", Title: "Other Project", Date: "2026-12-30"},
	}
	isSealed := func(rel string) bool { return rel == "projA/exp-sealed.md" }
	backlinks := []string{"projA/exp-linked.md", "projA/exp-sealed.md", "projA/data/plate1.csv"}

	all := SuggestTargetMarkdownNotes(files, "projA/data/plate1.csv", backlinks, nil, isSealed)
	gotOrder := make([]string, 0, len(all))
	for _, c := range all {
		gotOrder = append(gotOrder, c.RelPath+":"+c.Reason)
	}
	wantAll := []string{
		"projA/exp-linked.md:backlink",
		"projA/data/summary.md:same_dir",
		"projA/exp-old.md:same_project",
		"projB/other.md:recent",
	}
	if strings.Join(gotOrder, "|") != strings.Join(wantAll, "|") {
		t.Fatalf("SuggestTargetMarkdownNotes order mismatch:\n got=%v\nwant=%v", gotOrder, wantAll)
	}

	sameProj := SuggestSameProjectMarkdownNotes(files, "projA/data/plate1.csv", backlinks, nil, isSealed)
	if len(sameProj) != 3 {
		t.Fatalf("SuggestSameProjectMarkdownNotes len = %d, want 3 (%+v)", len(sameProj), sameProj)
	}
	for _, c := range sameProj {
		if strings.HasPrefix(c.RelPath, "projB/") {
			t.Fatalf("other-project note leaked into same-project list: %+v", c)
		}
	}
}

func TestWave2B_SilentDraftCheckpointAndSingleStepUndo(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.AbsPath("exp.md"), []byte(testDocSource), 0o600); err != nil {
		t.Fatal(err)
	}
	store := vault.NewDocStore(v)
	ld, err := store.Open("exp.md")
	if err != nil {
		t.Fatal(err)
	}

	// Simulate user typing unsaved draft S1 (debounce timer has not flushed to disk yet).
	draftSource := testDocSource + "\nUser unsaved draft note\n"
	ld.ApplyLiveProseFast(draftSource)
	if !ld.Dirty {
		t.Fatal("expected ld.Dirty=true for unsaved draft")
	}
	preFlushHash := tx.SHA256Hex([]byte(testDocSource))

	flushCount := 0
	committedCount := 0
	h := NewHost(DocProvider{
		Path:      func() string { return ld.AbsPath },
		Source:    func() string { return ld.Source },
		Dirty:     func() bool { return ld.Dirty },
		VaultRoot: func() string { return dir },
		LiveDoc:   func() *vault.LiveDocument { return ld },
		FlushDraft: func() error {
			flushCount++
			return ld.Flush()
		},
		OnCommitted: func(newSource string) {
			committedCount++
		},
	})

	ops := []tx.EditOp{{CommandID: "group.create", Args: map[string]any{"name": "AI Checkpoint Group", "role": "treatment"}}}
	res, err := h.Docs.CommitEdit(preFlushHash, "k-draft-checkpoint", ops)
	if err != nil {
		t.Fatalf("CommitEdit with FlushDraft failed: %v", err)
	}
	if flushCount != 1 || committedCount != 1 || res.WritesCount != 1 {
		t.Fatalf("unexpected counts: flush=%d commit=%d writes=%d", flushCount, committedCount, res.WritesCount)
	}
	if !strings.Contains(ld.Source, "User unsaved draft note") || !strings.Contains(ld.Source, "AI Checkpoint Group") {
		t.Fatalf("expected both user draft and AI patch in final doc, got:\n%s", ld.Source)
	}

	// 1st Undo reverses ONLY the AI patch, preserving the user's unsaved draft checkpoint.
	if !ld.Undo() {
		t.Fatal("expected 1st Undo to revert AI patch")
	}
	if strings.Contains(ld.Source, "AI Checkpoint Group") {
		t.Fatalf("AI patch still present after 1st Undo:\n%s", ld.Source)
	}
	if !strings.Contains(ld.Source, "User unsaved draft note") {
		t.Fatalf("user draft was lost after 1st Undo:\n%s", ld.Source)
	}

	// 2nd Undo reverses the user's draft checkpoint back to the original file S0.
	if !ld.Undo() {
		t.Fatal("expected 2nd Undo to revert user draft")
	}
	if strings.Contains(ld.Source, "User unsaved draft note") {
		t.Fatalf("user draft still present after 2nd Undo:\n%s", ld.Source)
	}
}

func TestWave2B_DraftCheckpointRespectsRealExternalConflict(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.AbsPath("conflict.md"), []byte(testDocSource), 0o600); err != nil {
		t.Fatal(err)
	}
	store := vault.NewDocStore(v)
	ld, err := store.Open("conflict.md")
	if err != nil {
		t.Fatal(err)
	}
	ld.ApplyLiveProseFast(testDocSource + "\nLocal typing\n")
	// External writer changes disk AFTER expectedHash was captured.
	staleHash := tx.SHA256Hex([]byte(testDocSource))
	if err := os.WriteFile(v.AbsPath("conflict.md"), []byte(testDocSource+"\nExternal change\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	flushed := false
	h := NewHost(DocProvider{
		Path:      func() string { return ld.AbsPath },
		Source:    func() string { return ld.Source },
		Dirty:     func() bool { return ld.Dirty },
		VaultRoot: func() string { return dir },
		LiveDoc:   func() *vault.LiveDocument { return ld },
		FlushDraft: func() error {
			flushed = true
			return ld.Flush()
		},
	})
	ops := []tx.EditOp{{CommandID: "doc.append_note", Args: map[string]any{"text": "AI"}}}
	if _, err := h.Docs.CommitEdit(staleHash, "k-ext-conflict", ops); !errors.Is(err, tx.ErrConflict) {
		t.Fatalf("expected tx.ErrConflict on external divergence, got %v", err)
	}
	if flushed {
		t.Fatal("FlushDraft must NOT clobber an external on-disk change")
	}
}
