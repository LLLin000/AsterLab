package vault

import (
	"strings"
	"testing"
)

func TestSprint4SingleStackPureTextUndoRedoNoPingPong(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}
	base := "---\ntitle: PingPongTest\n---\n\n"
	entry, err := v.CreateExperiment("proj", "PingPongTest", "2026-12-24", base)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	ds := NewDocStore(v)
	ld, err := ds.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("Open doc: %v", err)
	}
	base = ld.Source

	step1 := base + "AAA\n"
	step2 := base + "AAA BBB\n"

	if err := ld.ApplyEdit(step1); err != nil {
		t.Fatalf("ApplyEdit AAA: %v", err)
	}
	if err := ld.ApplyEdit(step2); err != nil {
		t.Fatalf("ApplyEdit AAA BBB: %v", err)
	}

	// Ctrl+Z x 4 must step AAA BBB -> AAA -> base -> stay base (NEVER bounce forward!)
	if !ld.Undo() || ld.Source != step1 {
		t.Fatalf("undo 1: got %q, want %q", ld.Source, step1)
	}
	if !ld.Undo() || ld.Source != base {
		t.Fatalf("undo 2: got %q, want %q", ld.Source, base)
	}
	if ld.Undo() || ld.Source != base {
		t.Fatalf("undo 3 must be no-op at base, got %q", ld.Source)
	}
	if ld.Undo() || ld.Source != base {
		t.Fatalf("undo 4 must stay at base (no ping-pong), got %q", ld.Source)
	}

	// Ctrl+Y x 2 restores AAA -> AAA BBB cleanly
	if !ld.Redo() || ld.Source != step1 {
		t.Fatalf("redo 1: got %q, want %q", ld.Source, step1)
	}
	if !ld.Redo() || ld.Source != step2 {
		t.Fatalf("redo 2: got %q, want %q", ld.Source, step2)
	}
	if ld.Redo() || ld.Source != step2 {
		t.Fatalf("redo 3 must be no-op at tip, got %q", ld.Source)
	}
}

func TestSprint4MixedTextAndPlateModuleUndoRedo(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}
	s0 := "---\ntitle: Initial\n---\n\n# 实验记录\n"
	entry, err := v.CreateExperiment("proj", "MixedUndo", "2026-12-24", s0)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	ds := NewDocStore(v)
	ld, err := ds.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("Open doc: %v", err)
	}
	s0 = ld.Source
	s1 := s0 + "准备孔板。\n"
	s2 := s1 + "\n```asterlab\nkind: plate\nid: plate-96\nschema: 1\ntitle: 96孔板\nformat: 96\n```\n"
	s3 := strings.Replace(s2, "title: MixedUndo", "title: Renamed", 1)
	s4 := s3 + "\n加入 PBS。\n"

	for i, src := range []string{s1, s2, s3, s4} {
		if err := ld.ApplyEdit(src); err != nil {
			t.Fatalf("step %d ApplyEdit failed: %v", i+1, err)
		}
	}

	// Undo all 4 steps cleanly (including removing the inserted plate-96 module).
	wantUndo := []string{s3, s2, s1, s0}
	for i, want := range wantUndo {
		if !ld.Undo() {
			t.Fatalf("undo %d returned false", i+1)
		}
		if ld.Source != want {
			t.Fatalf("undo %d mismatch:\ngot:  %q\nwant: %q", i+1, ld.Source, want)
		}
		if i == 2 && strings.Contains(ld.Source, "plate-96") {
			t.Fatalf("expected inserted 96-well plate to be removed after undo 3")
		}
	}
	if ld.Undo() {
		t.Fatalf("extra undo must return false")
	}

	// Redo all 4 steps cleanly.
	wantRedo := []string{s1, s2, s3, s4}
	for i, want := range wantRedo {
		if !ld.Redo() {
			t.Fatalf("redo %d returned false", i+1)
		}
		if ld.Source != want {
			t.Fatalf("redo %d mismatch:\ngot:  %q\nwant: %q", i+1, ld.Source, want)
		}
	}
}

func TestSprint4ApplySourceDraftFromHistoryDoesNotPolluteStacks(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}
	s0 := "---\ntitle: DraftHistory\n---\n\nA\n"
	s1 := "---\ntitle: DraftHistory\n---\n\nAB\n"
	entry, err := v.CreateExperiment("proj", "DraftHistory", "2026-12-24", s0)
	if err != nil {
		t.Fatalf("CreateExperiment: %v", err)
	}
	ds := NewDocStore(v)
	ld, err := ds.Open(entry.RelPath)
	if err != nil {
		t.Fatalf("Open doc: %v", err)
	}
	s0 = ld.Source
	s1 = strings.TrimSuffix(s0, "A\n") + "AB\n"

	ld.ApplySourceDraft(s1)
	if !ld.Undo() || ld.Source != s0 {
		t.Fatalf("expected undo to restore s0, got %q", ld.Source)
	}
	if !ld.CanRedo() {
		t.Fatalf("expected redo stack to hold s1")
	}

	// Syncing a history snapshot must NOT push onto undoStack or wipe redoStack.
	ld.ApplySourceDraftFromHistory(s0)
	if ld.CanUndo() {
		t.Fatalf("ApplySourceDraftFromHistory must not push to undoStack")
	}
	if !ld.CanRedo() {
		t.Fatalf("ApplySourceDraftFromHistory must preserve redoStack")
	}

	// Subsequent draft edit immediately after Undo MUST start a fresh undo snapshot
	// even if issued within sourceUndoCoalesceDelay.
	s2 := strings.TrimSuffix(s0, "A\n") + "AC\n"
	ld.ApplySourceDraft(s2)
	if !ld.Undo() || ld.Source != s0 {
		t.Fatalf("expected fresh undo snapshot after Undo + rapid ApplySourceDraft, got %q", ld.Source)
	}
}
