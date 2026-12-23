package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/vault"
)

func TestSprint1ScrollStatePersistenceAcrossRebuilds(t *testing.T) {
	a := &app{}
	s1 := a.docScrollState("doc-scroll:pane-1:tab-1:exp.asterml")
	s2 := a.docScrollState("doc-scroll:pane-1:tab-1:exp.asterml")
	sOther := a.docScrollState("doc-scroll:pane-1:tab-2:other.asterml")
	if s1 == nil || s1 != s2 {
		t.Fatalf("expected docScrollState to return identical persistent ScrollState instance across rebuilds")
	}
	if s1 == sOther {
		t.Fatalf("expected distinct ScrollState instances for different tabs/documents")
	}

	nb1 := a.nbScrollState("nb-timeline-scroll:run-1")
	nb2 := a.nbScrollState("nb-timeline-scroll:run-1")
	nbOther := a.nbScrollState("nb-timeline-scroll:run-2")
	if nb1 == nil || nb1 != nb2 {
		t.Fatalf("expected nbScrollState to return identical persistent ScrollState instance across rebuilds")
	}
	if nb1 == nbOther {
		t.Fatalf("expected distinct nbScrollState instances for different runs")
	}
}

func TestSprint1TitleEditSyncsOpenTabTitle(t *testing.T) {
	root := &shell.PaneNode{
		ID: "split-1",
		First: &shell.PaneNode{
			ID: "pane-1",
			Tabs: []shell.WorkspaceTab{
				{ID: "t1", Kind: shell.TabFile, FilePath: "exp/cck8.asterml", Title: "cck8.asterml"},
				{ID: "t2", Kind: shell.TabFile, FilePath: "exp/other.asterml", Title: "Other"},
			},
		},
		Second: &shell.PaneNode{
			ID: "pane-2",
			Tabs: []shell.WorkspaceTab{
				{ID: "t3", Kind: shell.TabFile, FilePath: "exp/cck8.asterml", Title: "cck8.asterml"},
			},
		},
	}

	a := &app{shell: &shell.Shell{RootPane: root}}
	a.syncOpenTabTitle("exp/cck8.asterml", "CCK-8 药物敏感性测定")

	if got := root.First.Tabs[0].Title; got != "CCK-8 药物敏感性测定" {
		t.Fatalf("pane-1 tab title not synced: got %q", got)
	}
	if got := root.Second.Tabs[0].Title; got != "CCK-8 药物敏感性测定" {
		t.Fatalf("pane-2 tab title not synced: got %q", got)
	}
	if got := root.First.Tabs[1].Title; got != "Other" {
		t.Fatalf("unrelated tab title mutated: got %q", got)
	}
}

func TestSprint1FreshRunNoFalseDriftAndRealEditDetected(t *testing.T) {
	original := "---\ntitle: \"CCK-8 测试\"\nscheduled_date: 2026-12-23\nstage: planned\nupdated_at: 2026-12-23T10:00:00Z\n---\n\n#@ 1. Day 1 铺板\n- [ ] 接种细胞\n"
	// Re-serialized frontmatter as produced by SetFrontmatterMetadata on 启动新执行 + plan_snapshot pinning
	remarshaled := "---\nasterml: asterml/2\nscheduled_date: \"2026-12-23\"\ntitle: CCK-8 测试\nstage: in_progress\nplan_snapshot: abc123deadbeef\nupdated_at: 2026-12-23T10:00:01Z\n---\r\n\r\n#@ 1. Day 1 铺板   \r\n- [ ] 接种细胞\r\n\r\n"

	run := &asterdoc.ScientificRun{
		RunID:              "run-1",
		FrozenDesignSource: original,
	}
	if runDesignDiverged(run, remarshaled) {
		t.Fatalf("expected NO false design drift after lifecycle transition / YAML re-serialization / CRLF / plan_snapshot")
	}

	// Real scientific edit MUST still be detected as diverged.
	mutated := "---\ntitle: CCK-8 测试\nscheduled_date: 2026-12-23\nstage: in_progress\n---\n\n#@ 1. Day 1 铺板\n- [ ] 接种细胞 10000 细胞/孔\n"
	if !runDesignDiverged(run, mutated) {
		t.Fatalf("expected real scientific content edit to trigger design drift")
	}
}

func TestSprint1StepNumberDeduplicationAndMobileGroupSummary(t *testing.T) {
	cases := []struct {
		num   string
		title string
		want  string
	}{
		{"1", "1. Day 1", "1. Day 1"},
		{"1", "01. Day 1", "1. Day 1"},
		{"1", "1、Day 1", "1. Day 1"},
		{"1", "Step 1. Day 1", "1. Day 1"},
		{"2", "STEP 02: 孵育", "2. 孵育"},
		{"1", "1) 准备培养基", "1. 准备培养基"},
		{"1", "1：配液", "1. 配液"},
		{"3", "第 3 步 加药", "3. 加药"},
		{"1.", "1. Day 1", "1. Day 1"},
		{"2", "检测 OD450", "2. 检测 OD450"},
	}
	for _, tc := range cases {
		if got := formatRunStepHeader(tc.num, tc.title); got != tc.want {
			t.Errorf("formatRunStepHeader(%q, %q) = %q, want %q", tc.num, tc.title, got, tc.want)
		}
	}

	// Verify Mobile Pocket Bench extracts experiment group summaries from group_table.
	src := "---\ntitle: 分组测试\n---\n\n```asterlab\nkind: group_table\nid: gt-1\nschema: 1\nrows:\n  - {id: g1, name: 对照组, condition: 0 nM}\n  - {id: g2, name: 给药组, condition: 100 nM}\n```\n"
	doc, err := asterdoc.Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	groups := extractRunGroupSummaries(doc)
	if len(groups) != 2 || groups[0].Name != "对照组" || groups[1].Condition != "100 nM" {
		t.Fatalf("unexpected group summaries: %+v", groups)
	}
}

func TestSprint1UndoCoversStructuralGroupAndBlockMutations(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Open(dir)
	if err != nil {
		t.Fatalf("vault.Open failed: %v", err)
	}
	rel := "exp/undo-test.asterml"
	abs := v.AbsPath(rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	initial := "---\ntitle: Undo 测试\n---\n\n```asterlab\nkind: group_table\nid: gt-1\nschema: 1\nrows:\n  - {id: g1, name: 对照组}\n```\n"
	if err := os.WriteFile(abs, []byte(initial), 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	store := vault.NewDocStore(v)
	ld, err := store.Open(rel)
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	// Simulate "+ 添加组" structural mutation
	afterAddGroup := strings.Replace(initial, "  - {id: g1, name: 对照组}\n", "  - {id: g1, name: 对照组}\n  - {id: g2, name: 处理组}\n", 1)
	if err := ld.ApplyEdit(afterAddGroup); err != nil {
		t.Fatalf("ApplyEdit add group failed: %v", err)
	}
	if !strings.Contains(ld.Source, "处理组") {
		t.Fatalf("expected added group in source")
	}
	// Undo should revert structural group addition cleanly.
	if !ld.Undo() {
		t.Fatalf("expected ld.Undo() to succeed after structural group mutation")
	}
	if strings.Contains(ld.Source, "处理组") {
		t.Fatalf("expected added group removed after Undo, got:\n%s", ld.Source)
	}
}
