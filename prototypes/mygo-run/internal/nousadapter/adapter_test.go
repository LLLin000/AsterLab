package nousadapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

const testDocSource = "---\nasterml: \"2.1\"\nkind: experiment\nid: exp-test\ntitle: Test\n---\n\n```step\nid: s1\ntitle: Incubation\n```\n"

func setupProvider(t *testing.T) (DocProvider, string, *string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "exp.asterml")
	if err := os.WriteFile(path, []byte(testDocSource), 0o644); err != nil {
		t.Fatal(err)
	}
	var committed string
	var p DocProvider
	p = DocProvider{
		Path:      func() string { return path },
		Source:    func() string { return testDocSource },
		VaultRoot: func() string { return dir },
		OnCommitted: func(newSource string) {
			committed = newSource
			// Simulate the editor reloading from the committed source.
			p.Source = func() string { return newSource }
		},
	}
	return p, path, &committed
}

func TestAdapterInspectEvalPreviewCommit(t *testing.T) {
	p, path, committed := setupProvider(t)
	h := NewHost(p)

	if got := h.Docs.Path(); got != path {
		t.Fatalf("Path = %q, want %q", got, path)
	}
	if h.Docs.Dirty() || h.Docs.ModeLab() {
		t.Fatal("expected clean, non-lab document")
	}
	hash := h.Docs.DiskHash()
	if hash == "" || hash != tx.SHA256Hex([]byte(testDocSource)) {
		t.Fatalf("DiskHash = %q", hash)
	}

	obj, err := h.Docs.Inspect("asterml://current/objects")
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if !strings.Contains(obj, "astercore") {
		t.Fatalf("Inspect output missing astercore tag: %s", obj)
	}

	res, err := h.Compute.Eval("4.5 mL - 22.5 uL", nil, "uL")
	if err != nil {
		t.Fatalf("Eval: %v", err)
	}
	if res.Formatted != "4477.5 uL" {
		t.Fatalf("Eval = %+v, want 4477.5 uL", res)
	}

	lines := strings.Split(testDocSource, "\n")
	anchor := tx.HashlineTag(6, lines[5]) // line 6 is empty; use title line below instead
	_ = anchor
	titleIdx := 4 // 0-based: title line is line 5
	ops := []tx.EditOp{{Anchor: tx.HashlineTag(titleIdx+1, lines[titleIdx]), Replacement: "title: Updated"}}

	diff, err := h.Docs.PreviewEdit(hash, ops)
	if err != nil {
		t.Fatalf("PreviewEdit: %v", err)
	}
	if !strings.Contains(diff, "title: Updated") {
		t.Fatalf("PreviewEdit diff missing replacement:\n%s", diff)
	}

	commitRes, err := h.Docs.CommitEdit(hash, "test-key-1", ops)
	if err != nil {
		t.Fatalf("CommitEdit: %v", err)
	}
	if commitRes.WritesCount != 1 || commitRes.NewHash == "" {
		t.Fatalf("CommitEdit result = %+v", commitRes)
	}
	if *committed == "" || !strings.Contains(*committed, "title: Updated") {
		t.Fatalf("OnCommitted source = %q", *committed)
	}
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(onDisk) != *committed {
		t.Fatal("on-disk source differs from OnCommitted source")
	}
	// Idempotent dedup: same key returns without a second write.
	dedup, err := h.Docs.CommitEdit(hash, "test-key-1", ops)
	if err != nil {
		t.Fatalf("CommitEdit dedup: %v", err)
	}
	if !dedup.Deduplicated || dedup.WritesCount != 0 {
		t.Fatalf("dedup result = %+v", dedup)
	}
}

func TestAdapterCommitRejectsDirtyAndModeLab(t *testing.T) {
	p, _, _ := setupProvider(t)
	dirty, lab := true, false
	p.Dirty = func() bool { return dirty }
	p.ModeLab = func() bool { return lab }
	h := NewHost(p)
	if _, err := h.Docs.CommitEdit(h.Docs.DiskHash(), "k-dirty", nil); err == nil || !strings.Contains(err.Error(), tx.ErrUnsavedDraft.Error()) {
		t.Fatalf("dirty commit err = %v, want ErrUnsavedDraft", err)
	}

	dirty, lab = false, true
	if _, err := h.Docs.CommitEdit(h.Docs.DiskHash(), "k-lab", nil); err == nil || !strings.Contains(err.Error(), tx.ErrModeLabShield.Error()) {
		t.Fatalf("ModeLab commit err = %v, want ErrModeLabShield", err)
	}
}

var _ host.DocumentHost = (*adapter)(nil)
