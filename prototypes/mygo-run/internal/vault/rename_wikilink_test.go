package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenamePreservesNoteExtOnDecimalAndVersionNames(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}
	origName := "GelMA+10% (Batch #2) [final] & pH7.4"
	fe, err := v.CreateNote("Hydrogel", origName, "2026-12-27", "")
	if err != nil {
		t.Fatalf("create note: %v", err)
	}
	if !strings.HasSuffix(fe.RelPath, ".md") {
		t.Fatalf("expected created note to end with .md, got %q", fe.RelPath)
	}

	// Create a referencing note containing wikilinks (with/without anchor/alias) and markdown link.
	refSrc := strings.Join([]string{
		"---",
		"title: Referencing Note",
		"---",
		"",
		"See [[" + origName + "]] and [[" + origName + "#准备阶段|凝胶]] and [[" + origName + ".md]].",
		"Also [doc](<Hydrogel/" + origName + ".md>) and [plain](Hydrogel/" + origName + ".md).",
		"",
	}, "\n")
	refFE, err := v.CreateNote("", "Referencing Note", "", refSrc)
	if err != nil {
		t.Fatalf("create ref note: %v", err)
	}

	// Verify ExtractWikiLinks handles single brackets `[final]` and `#` inside `(Batch #2)`.
	links := ExtractWikiLinks(refSrc)
	foundOrig := false
	for _, lk := range links {
		if lk == origName {
			foundOrig = true
		}
	}
	if !foundOrig {
		t.Fatalf("expected ExtractWikiLinks to extract %q, got %v", origName, links)
	}

	// Verify ExtractMarkdownLinks preserves `(Batch #2)` and `[final]`.
	mdLinks := ExtractMarkdownLinks(refFE.RelPath, refSrc)
	wantMD := "Hydrogel/" + origName + ".md"
	foundMD := false
	for _, ml := range mdLinks {
		if ml == wantMD {
			foundMD = true
		}
	}
	if !foundMD {
		t.Fatalf("expected ExtractMarkdownLinks to extract %q, got %v", wantMD, mdLinks)
	}

	// Rename to a filename ending in `.2` (pH7.2) -> MUST preserve `.md`!
	targetName := "GelMA+15% (Batch #3) [v2] & pH7.2"
	newRel, err := v.Rename(fe.RelPath, targetName)
	if err != nil {
		t.Fatalf("rename to pH7.2 failed: %v", err)
	}
	wantRel := "Hydrogel/" + targetName + ".md"
	if newRel != wantRel {
		t.Fatalf("Rename(%q, %q) = %q, want %q", fe.RelPath, targetName, newRel, wantRel)
	}
	if _, err := os.Stat(v.AbsPath(newRel)); err != nil {
		t.Fatalf("renamed file missing on disk: %v", err)
	}

	// Verify referencing note had ALL wikilinks and markdown links rewritten cleanly.
	updatedRefBytes, err := os.ReadFile(v.AbsPath(refFE.RelPath))
	if err != nil {
		t.Fatalf("read ref note: %v", err)
	}
	updatedRef := string(updatedRefBytes)
	for _, want := range []string{
		"[[" + targetName + "]]",
		"[[" + targetName + "#准备阶段|凝胶]]",
		"[[" + targetName + ".md]]",
		"[doc](<Hydrogel/" + targetName + ".md>)",
		"[plain](Hydrogel/" + targetName + ".md)",
	} {
		if !strings.Contains(updatedRef, want) {
			t.Fatalf("expected rewritten ref note to contain %q, got:\n%s", want, updatedRef)
		}
	}

	// Rename to version suffix v1.2 and trailing bracket [v3] -> MUST still keep .md!
	v12Rel, err := v.Rename(newRel, "Protocol v1.2")
	if err != nil {
		t.Fatalf("rename to v1.2 failed: %v", err)
	}
	if v12Rel != "Hydrogel/Protocol v1.2.md" {
		t.Fatalf("expected Hydrogel/Protocol v1.2.md, got %q", v12Rel)
	}
	v3Rel, err := v.Rename(v12Rel, "Protocol [v3]")
	if err != nil {
		t.Fatalf("rename to [v3] failed: %v", err)
	}
	if v3Rel != "Hydrogel/Protocol [v3].md" {
		t.Fatalf("expected Hydrogel/Protocol [v3].md, got %q", v3Rel)
	}
	if got := ExtractWikiLinks("Link [[Protocol [v3]]] and [[Other]]"); len(got) != 2 || got[0] != "Protocol [v3]" || got[1] != "Other" {
		t.Fatalf("expected trailing bracket wikilink parsed cleanly, got %v", got)
	}
}

func TestRenameAssetPreservesExtOnDecimalAndVersionNames(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}
	dataDir := filepath.Join(v.Root, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir data: %v", err)
	}
	csvAbs := filepath.Join(dataDir, "plate.csv")
	if err := os.WriteFile(csvAbs, []byte("well,od\nA1,0.5\n"), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	// Decimal `.2` must keep `.csv`
	r1, err := v.Rename("data/plate.csv", "plate_pH7.2")
	if err != nil {
		t.Fatalf("rename csv to pH7.2: %v", err)
	}
	if r1 != "data/plate_pH7.2.csv" {
		t.Fatalf("got %q, want data/plate_pH7.2.csv", r1)
	}

	// Version suffix `.v2` must keep `.csv`
	r2, err := v.Rename(r1, "plate.v2")
	if err != nil {
		t.Fatalf("rename csv to .v2: %v", err)
	}
	if r2 != "data/plate.v2.csv" {
		t.Fatalf("got %q, want data/plate.v2.csv", r2)
	}

	// Genuine alphabetic extension `.tsv` is respected
	r3, err := v.Rename(r2, "plate_export.tsv")
	if err != nil {
		t.Fatalf("rename csv to .tsv: %v", err)
	}
	if r3 != "data/plate_export.tsv" {
		t.Fatalf("got %q, want data/plate_export.tsv", r3)
	}
}
