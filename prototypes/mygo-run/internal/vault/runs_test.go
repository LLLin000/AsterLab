package vault

import (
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
