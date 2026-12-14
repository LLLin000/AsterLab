package vault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

func TestVaultRunsStore_IsolatedSaveLoadListAndRestart(t *testing.T) {
	root := t.TempDir()
	v1, err := Open(root)
	if err != nil {
		t.Fatalf("OpenVault: %v", err)
	}
	designSrc := "---\ntitle: Run Store Test\n---\n\n```asterlab\nkind: group_table\nid: gt1\nschema: 1\nrows:\n  - {id: g1, name: Group 1, role: treatment}\n```\n\n```asterlab\nkind: plate\nid: p1\nschema: 1\nformat: 96\ngroups:\n  g1: [B2, B3]\nroles:\n  B2: sample\n  B3: sample\n```\n\n```asterlab\nkind: calculator\nid: c1\nschema: 1\nmode: seeding\nplate_ref: p1\ninputs:\n  source_mode: bound\n  target_scope: cell_seeded_wells\n```\n"
	t0 := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)

	r1, err := asterdoc.StartScientificRun("exp/viability.asterml", designSrc, v1.NextRunNumber("exp/viability.asterml"), t0)
	if err != nil {
		t.Fatalf("StartScientificRun #1: %v", err)
	}
	if err := asterdoc.RecordRunCellCount(r1, "c1", []int{75, 76, 74, 75}, nil, 2, t0.Add(time.Minute)); err != nil {
		t.Fatalf("RecordRunCellCount #1: %v", err)
	}
	if err := v1.SaveRun(r1); err != nil {
		t.Fatalf("SaveRun #1: %v", err)
	}

	r2, err := asterdoc.StartScientificRun("./exp\\viability.asterml", designSrc, v1.NextRunNumber("exp/viability.asterml"), t0.Add(time.Hour))
	if err != nil {
		t.Fatalf("StartScientificRun #2: %v", err)
	}
	if r2.RunNumber != 2 {
		t.Fatalf("expected NextRunNumber=2, got %d", r2.RunNumber)
	}
	if err := asterdoc.RecordRunCellCount(r2, "c1", []int{40, 40, 40, 40}, nil, 2, t0.Add(61*time.Minute)); err != nil {
		t.Fatalf("RecordRunCellCount #2: %v", err)
	}
	if err := v1.SaveRun(r2); err != nil {
		t.Fatalf("SaveRun #2: %v", err)
	}

	other, err := asterdoc.StartScientificRun("other.asterml", designSrc, 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := v1.SaveRun(other); err != nil {
		t.Fatal(err)
	}

	// Reopen Vault fresh -> all runs load losslessly and filter cleanly by design
	v2, err := Open(root)
	if err != nil {
		t.Fatalf("reopen Vault: %v", err)
	}
	list, err := v2.ListRunsForDesign("exp/viability.asterml")
	if err != nil || len(list) != 2 {
		t.Fatalf("expected 2 runs for exp/viability.asterml, got %d err=%v", len(list), err)
	}
	if list[0].RunNumber != 1 || list[1].RunNumber != 2 {
		t.Fatalf("unexpected run ordering: %d, %d", list[0].RunNumber, list[1].RunNumber)
	}
	loaded1, err := v2.LoadRun(r1.RunID)
	if err != nil || loaded1.Operations[0].CellCount == nil || loaded1.Operations[0].CellCount.ViableCellsPerML != r1.Operations[0].CellCount.ViableCellsPerML {
		t.Fatalf("expected Run #1 cell count restored, got %+v err=%v", loaded1, err)
	}
	if list[1].Operations[0].CellCount.ViableCellsPerML == list[0].Operations[0].CellCount.ViableCellsPerML {
		t.Fatalf("expected Run #1 and Run #2 cell counts to remain independent")
	}
}

const vaultRunTestDesignSrc = "---\ntitle: Run Hardening Test\n---\n\n`asterlab\nkind: group_table\nid: gt1\nschema: 1\nrows:\n  - {id: g1, name: Group 1, role: treatment}\n`\n\n`asterlab\nkind: plate\nid: p1\nschema: 1\nformat: 96\ngroups:\n  g1: [B2, B3]\nroles:\n  B2: sample\n  B3: sample\n`\n\n`asterlab\nkind: calculator\nid: c1\nschema: 1\nmode: seeding\nplate_ref: p1\ninputs:\n  source_mode: bound\n  target_scope: cell_seeded_wells\n`\n"

func TestVaultRuns_SnapshotIntegrityRejectsTampering(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("OpenVault: %v", err)
	}
	t0 := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	run, err := asterdoc.StartScientificRun("exp/viability.asterml", vaultRunTestDesignSrc, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	run.SchemaVersion = 0
	run.Revision = 0

	// SaveRun must reject a mismatched snapshot SHA.
	bad := *run
	bad.RunID = run.RunID + "-bad"
	bad.DesignSnapshotSHA = strings.Repeat("0", 64)
	if err := v.SaveRun(&bad); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("SaveRun must reject mismatched SHA, got err=%v", err)
	}
	badFrozen := *run
	badFrozen.RunID = run.RunID + "-bad2"
	badFrozen.FrozenDesignSource = ""
	if err := v.SaveRun(&badFrozen); err == nil {
		t.Fatalf("SaveRun must reject empty FrozenDesignSource")
	}

	if err := v.SaveRun(run); err != nil {
		t.Fatalf("SaveRun good: %v", err)
	}
	if run.Revision != 1 {
		t.Fatalf("expected Revision=1 after first save, got %d", run.Revision)
	}
	if run.SchemaVersion != 2 {
		t.Fatalf("expected SchemaVersion=2 after save, got %d", run.SchemaVersion)
	}
	loaded, err := v.LoadRun(run.RunID)
	if err != nil {
		t.Fatalf("LoadRun good: %v", err)
	}
	if loaded.SchemaVersion != 2 || loaded.Revision != 1 {
		t.Fatalf("loaded SchemaVersion/Revision = %d/%d, want 2/1", loaded.SchemaVersion, loaded.Revision)
	}
	if err := v.SaveRun(run); err != nil {
		t.Fatalf("SaveRun second: %v", err)
	}
	if run.Revision != 2 {
		t.Fatalf("expected Revision=2 after second save, got %d", run.Revision)
	}

	runPath := filepath.Join(root, ".asterlab", "runs", run.RunID+".json")

	// Tamper FrozenDesignSource on disk -> LoadRun must fail integrity.
	raw, err := os.ReadFile(runPath)
	if err != nil {
		t.Fatal(err)
	}
	var tampered asterdoc.ScientificRun
	if err := json.Unmarshal(raw, &tampered); err != nil {
		t.Fatal(err)
	}
	tampered.FrozenDesignSource += "\n<!-- tampered -->\n"
	tamperedBytes, _ := json.MarshalIndent(&tampered, "", "  ")
	if err := os.WriteFile(runPath, tamperedBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := v.LoadRun(run.RunID); err == nil || !strings.Contains(err.Error(), "Run 快照 SHA-256 校验失败") {
		t.Fatalf("LoadRun must reject tampered FrozenDesignSource, got err=%v", err)
	}

	// Tamper DesignSnapshotSHA on disk -> LoadRun must fail integrity.
	if err := json.Unmarshal(raw, &tampered); err != nil {
		t.Fatal(err)
	}
	tampered.DesignSnapshotSHA = strings.Repeat("f", 64)
	tamperedBytes, _ = json.MarshalIndent(&tampered, "", "  ")
	if err := os.WriteFile(runPath, tamperedBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := v.LoadRun(run.RunID); err == nil || !strings.Contains(err.Error(), "Run 快照 SHA-256 校验失败") {
		t.Fatalf("LoadRun must reject tampered DesignSnapshotSHA, got err=%v", err)
	}
}

func TestVaultRuns_RenameMoveTrashAndSyncConflictIgnore(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("OpenVault: %v", err)
	}
	t0 := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	if err := os.MkdirAll(filepath.Join(root, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "proj", "exp1.asterml"), []byte("---\ntitle: Exp1\n---\n# Exp1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run, err := asterdoc.StartScientificRun("proj/exp1.asterml", vaultRunTestDesignSrc, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	run.DesignDocID = "doc-exp1"
	if err := v.SaveRun(run); err != nil {
		t.Fatalf("SaveRun: %v", err)
	}
	revAfterSave := run.Revision

	// Match by doc ID as well as by path.
	byID, err := v.ListRunsForDesignWithID("", "doc-exp1")
	if err != nil || len(byID) != 1 {
		t.Fatalf("ListRunsForDesignWithID by ID: len=%v err=%v", len(byID), err)
	}

	// Second run under a subfolder, for folder-prefix rewrite below.
	subRun, err := asterdoc.StartScientificRun("proj/sub/exp2.asterml", vaultRunTestDesignSrc, 1, t0.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("StartScientificRun sub: %v", err)
	}
	if err := v.SaveRun(subRun); err != nil {
		t.Fatalf("SaveRun sub: %v", err)
	}

	// Rename updates stored DesignRelPath.
	newRel, err := v.Rename("proj/exp1.asterml", "exp1-renamed")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if newRel != "proj/exp1-renamed.asterml" {
		t.Fatalf("Rename returned %q, want proj/exp1-renamed.asterml", newRel)
	}
	loaded, err := v.LoadRun(run.RunID)
	if err != nil {
		t.Fatalf("LoadRun after Rename: %v", err)
	}
	if loaded.DesignRelPath != "proj/exp1-renamed.asterml" {
		t.Fatalf("after Rename DesignRelPath=%q, want proj/exp1-renamed.asterml", loaded.DesignRelPath)
	}
	if loaded.Revision <= revAfterSave {
		t.Fatalf("Rename rewrite must increment Revision: before=%d after=%d", revAfterSave, loaded.Revision)
	}
	list, err := v.ListRunsForDesign("proj/exp1-renamed.asterml")
	if err != nil || len(list) != 1 || list[0].RunID != run.RunID {
		t.Fatalf("ListRunsForDesign after Rename: len=%v err=%v list=%+v", len(list), err, list)
	}

	// Move updates stored DesignRelPath.
	movedRel, err := v.Move("proj/exp1-renamed.asterml", "archive")
	if err != nil {
		t.Fatalf("Move: %v", err)
	}
	if movedRel != "archive/exp1-renamed.asterml" {
		t.Fatalf("Move returned %q, want archive/exp1-renamed.asterml", movedRel)
	}
	loaded, err = v.LoadRun(run.RunID)
	if err != nil {
		t.Fatalf("LoadRun after Move: %v", err)
	}
	if loaded.DesignRelPath != "archive/exp1-renamed.asterml" {
		t.Fatalf("after Move DesignRelPath=%q, want archive/exp1-renamed.asterml", loaded.DesignRelPath)
	}
	list, err = v.ListRunsForDesign("archive/exp1-renamed.asterml")
	if err != nil || len(list) != 1 || list[0].RunID != run.RunID {
		t.Fatalf("ListRunsForDesign after Move: len=%v err=%v", len(list), err)
	}

	// A sync-conflict copy in runs/ must not duplicate the run and must be surfaced.
	runsDir := filepath.Join(root, ".asterlab", "runs")
	runPath := filepath.Join(runsDir, run.RunID+".json")
	raw, err := os.ReadFile(runPath)
	if err != nil {
		t.Fatal(err)
	}
	conflictName := run.RunID + ".sync-conflict-devB-20261214.json"
	if err := os.WriteFile(filepath.Join(runsDir, conflictName), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	list, err = v.ListRunsForDesign("archive/exp1-renamed.asterml")
	if err != nil || len(list) != 1 {
		t.Fatalf("conflict file must not duplicate run in list, len=%v err=%v", len(list), err)
	}
	conflicts, err := v.ListRunConflictFiles()
	if err != nil || len(conflicts) != 1 || conflicts[0] != ".asterlab/runs/"+conflictName {
		t.Fatalf("ListRunConflictFiles=%v err=%v, want [.asterlab/runs/%s]", conflicts, err, conflictName)
	}

	// Trash of the design file preserves historical run records on disk.
	if _, err := v.Trash("archive/exp1-renamed.asterml"); err != nil {
		t.Fatalf("Trash: %v", err)
	}
	if _, err := os.Stat(runPath); err != nil {
		t.Fatalf("run file must survive Trash of design: %v", err)
	}
	if _, err := v.LoadRun(run.RunID); err != nil {
		t.Fatalf("LoadRun after Trash must still work: %v", err)
	}

	// Folder-prefix rewrite: only the sub run matches proj/sub.
	n, err := v.RewriteRunDesignPaths("proj/sub", "proj/sub-moved")
	if err != nil {
		t.Fatalf("RewriteRunDesignPaths: %v", err)
	}
	if n != 1 {
		t.Fatalf("RewriteRunDesignPaths count=%d, want 1", n)
	}
	loadedSub, err := v.LoadRun(subRun.RunID)
	if err != nil {
		t.Fatalf("LoadRun sub after rewrite: %v", err)
	}
	if loadedSub.DesignRelPath != "proj/sub-moved/exp2.asterml" {
		t.Fatalf("prefix rewrite DesignRelPath=%q, want proj/sub-moved/exp2.asterml", loadedSub.DesignRelPath)
	}
	conflicts, err = v.ListRunConflictFiles()
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("conflict file must remain listed after rewrite, got %v err=%v", conflicts, err)
	}
}

func TestListRunsForDesignWithID_StrictIDNoSamePathLeakage(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t0 := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	relPath := "proj/doc.asterml"
	if err := os.MkdirAll(filepath.Join(root, "proj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "proj", "doc.asterml"), []byte("---\nasterml: \"2.1\"\nid: exp-doc-a\ntitle: Doc A\n---\n\n# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runA, err := asterdoc.StartScientificRun(relPath, vaultRunTestDesignSrc, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun A: %v", err)
	}
	runA.DesignDocID = "exp-doc-a"
	if err := v.SaveRun(runA); err != nil {
		t.Fatalf("SaveRun A: %v", err)
	}
	if _, err := v.Trash(relPath); err != nil {
		t.Fatalf("Trash A: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "proj", "doc.asterml"), []byte("---\nasterml: \"2.1\"\nid: exp-doc-b\ntitle: Doc B\n---\n\n# B\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	listB, err := v.ListRunsForDesignWithID(relPath, "exp-doc-b")
	if err != nil {
		t.Fatal(err)
	}
	if len(listB) != 0 {
		t.Fatalf("Doc B at same path must inherit 0 runs, got %d", len(listB))
	}
	listA, err := v.ListRunsForDesignWithID("moved/path.asterml", "exp-doc-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(listA) != 1 || listA[0].RunID != runA.RunID {
		t.Fatalf("moved Doc A must resolve Run #1 strictly by ID, got %d runs", len(listA))
	}
	// Legacy fallback: run with empty DesignDocID resolves by path.
	legacy, err := asterdoc.StartScientificRun("legacy/old.asterml", vaultRunTestDesignSrc, 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	legacy.DesignDocID = ""
	if err := v.SaveRun(legacy); err != nil {
		t.Fatal(err)
	}
	byPath, err := v.ListRunsForDesignWithID("legacy/old.asterml", "exp-anything")
	if err != nil {
		t.Fatal(err)
	}
	if len(byPath) != 1 || byPath[0].RunID != legacy.RunID {
		t.Fatalf("legacy run must resolve by relPath, got %d runs", len(byPath))
	}
	byPathNoID, err := v.ListRunsForDesignWithID("legacy/old.asterml", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(byPathNoID) != 1 {
		t.Fatalf("legacy run without wantID must resolve by relPath, got %d", len(byPathNoID))
	}
}

func TestCreateAndDuplicateAssignDistinctDocIDs(t *testing.T) {
	root := t.TempDir()
	v, err := Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	tmpl := "---\nasterml: \"2.1\"\nid: exp-template-id\ntitle: Tmpl\nstage: planned\n---\n\n# Body\n"
	e1, err := v.CreateExperiment("", "Exp One", "", tmpl)
	if err != nil {
		t.Fatalf("CreateExperiment 1: %v", err)
	}
	e2, err := v.CreateExperiment("", "Exp Two", "", tmpl)
	if err != nil {
		t.Fatalf("CreateExperiment 2: %v", err)
	}
	readID := func(rel string) string {
		raw, rErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rErr != nil {
			t.Fatalf("read %s: %v", rel, rErr)
		}
		fm, _, ok := asterdoc.ScanFrontmatter(string(raw))
		if !ok {
			t.Fatalf("ScanFrontmatter failed for %s:\n%s", rel, string(raw))
		}
		return strings.TrimSpace(fm.ID)
	}
	id1, id2 := readID(e1.RelPath), readID(e2.RelPath)
	if id1 == "" || id2 == "" {
		t.Fatalf("created experiments must have non-empty id, got %q %q", id1, id2)
	}
	if id1 == id2 || id1 == "exp-template-id" || id2 == "exp-template-id" {
		t.Fatalf("template instances must not share template id, got %q %q", id1, id2)
	}
	dup, err := v.DuplicateFile(e1.RelPath, "")
	if err != nil {
		t.Fatalf("DuplicateFile: %v", err)
	}
	idDup := readID(dup.RelPath)
	if idDup == "" || idDup == id1 {
		t.Fatalf("duplicate must have fresh non-empty id distinct from original %q, got %q", id1, idDup)
	}
	if idDup == id2 {
		t.Fatalf("duplicate id must also differ from other experiment, got %q", idDup)
	}
	// ensure helper: preserves existing id, fills missing, preserves other keys.
	kept := ensureFrontmatterDocID("---\nasterml: \"2.1\"\nid: exp-keep\ntitle: Keep\n---\n\n# X\n", "exp-new")
	fm, _, ok := asterdoc.ScanFrontmatter(kept)
	if !ok || fm.ID != "exp-keep" || fm.Title != "Keep" {
		t.Fatalf("ensure must keep existing id and keys, got %+v ok=%v", fm, ok)
	}
	filled := ensureFrontmatterDocID("---\nasterml: \"2.1\"\ntitle: NoID\ncustom_key: 42\n---\n\n# X\n", "exp-filled")
	fm2, _, ok2 := asterdoc.ScanFrontmatter(filled)
	if !ok2 || fm2.ID != "exp-filled" {
		t.Fatalf("ensure must fill missing id, got %+v ok=%v src=%s", fm2, ok2, filled)
	}
	if !strings.Contains(filled, "custom_key: 42") {
		t.Fatalf("ensure must preserve unknown frontmatter keys, got %s", filled)
	}
}
