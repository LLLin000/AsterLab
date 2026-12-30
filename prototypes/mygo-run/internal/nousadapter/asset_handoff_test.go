package nousadapter

import (
	"errors"
	"strings"
	"testing"
)

func TestBuildNousAssetHandoff_CanonicalURIsAndSanitization(t *testing.T) {
	// File handoff with nested custom data/ Unicode path and noisy selection metadata.
	fh, err := BuildNousAssetHandoffWithSurface(
		NousHandoffFile,
		"./中文课题\\data\\Fig1\\plate_120.csv",
		"已预览前 50 行\n\t· 共 2.40 MB\x00",
		"file_preview",
	)
	if err != nil {
		t.Fatalf("file handoff error: %v", err)
	}
	if fh.URI != "vault://中文课题/data/Fig1/plate_120.csv" {
		t.Fatalf("file URI = %q", fh.URI)
	}
	if fh.IsDir || fh.Label != "plate_120.csv" {
		t.Fatalf("unexpected file handoff: %+v", fh)
	}
	if strings.ContainsAny(fh.SelectionMeta, "\n\t\r\x00") {
		t.Fatalf("selectionMeta not sanitized: %q", fh.SelectionMeta)
	}
	if fh.SourceSurface != "file_preview" {
		t.Fatalf("sourceSurface = %q", fh.SourceSurface)
	}

	// Dir handoff carries trailing slash and directory prompt.
	dh, err := BuildNousAssetHandoff(NousHandoffDir, "ExoGel-DM/data/Fig1/", "含 12 个文件")
	if err != nil {
		t.Fatalf("dir handoff error: %v", err)
	}
	if !dh.IsDir || dh.URI != "vault://ExoGel-DM/data/Fig1/" || dh.Label != "Fig1/" {
		t.Fatalf("unexpected dir handoff: %+v", dh)
	}
	if !strings.Contains(dh.DefaultPrompt, "目录") {
		t.Fatalf("expected dir prompt, got %q", dh.DefaultPrompt)
	}

	// Selection handoff without file path falls back to selection://active.
	sh, err := BuildNousAssetHandoff(NousHandoffSelection, "", "IC50 = 12.4 nM")
	if err != nil {
		t.Fatalf("selection handoff error: %v", err)
	}
	if sh.URI != "selection://active" || sh.Summary != "IC50 = 12.4 nM" {
		t.Fatalf("unexpected selection handoff: %+v", sh)
	}
}

func TestBuildNousAssetHandoff_RejectsTraversalAndSidecar(t *testing.T) {
	bad := []string{
		"../secret.md",
		`C:\Windows\System32\cmd.exe`,
		"ExoGel/data/a.asterphoto.json",
		"",
	}
	for _, rel := range bad {
		if _, err := BuildNousAssetHandoff(NousHandoffFile, rel, ""); !errors.Is(err, ErrInvalidNousHandoff) {
			t.Fatalf("expected ErrInvalidNousHandoff for %q, got %v", rel, err)
		}
	}
}

func TestSyncVaultURIOnRename(t *testing.T) {
	// Single file rename.
	got, changed := SyncVaultURIOnRename("vault://ExoGel/data/old.csv", "ExoGel/data/old.csv", "ExoGel/data/new.csv", false)
	if !changed || got != "vault://ExoGel/data/new.csv" {
		t.Fatalf("file rename = (%q, %v)", got, changed)
	}
	// Directory rename updates nested file and directory URIs.
	got, changed = SyncVaultURIOnRename("vault://ExoGel/data/Fig1/wb.png", "ExoGel", "ExoGel_v2", true)
	if !changed || got != "vault://ExoGel_v2/data/Fig1/wb.png" {
		t.Fatalf("nested file under dir rename = (%q, %v)", got, changed)
	}
	got, changed = SyncVaultURIOnRename("vault://ExoGel/data/Fig1/", "ExoGel/data/Fig1", "ExoGel/data/Fig2", true)
	if !changed || got != "vault://ExoGel/data/Fig2/" {
		t.Fatalf("dir chip rename = (%q, %v)", got, changed)
	}
	// Prefix-similar sibling directory must NOT be mutated.
	got, changed = SyncVaultURIOnRename("vault://ExoGel2/data/a.csv", "ExoGel", "ExoGel_v2", true)
	if changed || got != "vault://ExoGel2/data/a.csv" {
		t.Fatalf("sibling dir mutated: (%q, %v)", got, changed)
	}
}
