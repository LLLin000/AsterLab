package asterdoc

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSprint1DataTableMatrixResolvesHumanGroupNames(t *testing.T) {
	src := strings.Join([]string{
		"```asterlab",
		"kind: group_table",
		"id: gt-sprint1",
		"schema: 1",
		"rows:",
		"  - id: g-1",
		"    name: DMSO Vehicle 对照",
		"    role: control",
		"  - id: g-2",
		"    name: 10 uM Dox",
		"    role: treatment",
		"```",
		"",
		"```asterlab",
		"kind: plate",
		"id: plate-sprint1",
		"schema: 1",
		"format: 96",
		"groups:",
		"  g-1: [A1, A2]",
		"  g-2: [B1, B2]",
		"samples:",
		"  A1: g-1-1",
		"  A2: g-1-2",
		"  B1: g-2-1",
		"  B2: g-2-2",
		"```",
		"",
		"```asterlab",
		"kind: data_table",
		"id: dt-sprint1",
		"schema: 1",
		"title: 读数矩阵",
		"layout: matrix",
		"container_ref: plate-sprint1",
		"columns:",
		"  - key: well",
		"    label: 孔位",
		"    value_kind: text",
		"  - key: sample_id",
		"    label: 样本",
		"    value_kind: text",
		"  - key: od450",
		"    label: OD450",
		"    value_kind: number",
		"rows:",
		"  - well: A1",
		"    sample_id: g-1-1",
		"    od450: 0.42",
		"  - well: B1",
		"    sample_id: g-2-1",
		"    od450: 1.18",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeRun,
		UnifiedLive: true,
		ReadOnly:    true,
	}

	tt := ui.NewTester(func() {
		v.Render()
	}, 1200, 900)
	tt.Frame()

	texts := tt.Texts()
	joined := strings.Join(texts, "\n")

	for _, want := range []string{"DMSO Vehicle 对照", "10 uM Dox"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("data_table matrix missing human group name %q in rendered texts:\n%s", want, joined)
		}
	}
	for _, banned := range []string{"g-1-", "g-2-", "g-1-1", "g-2-1", "排除单元"} {
		if strings.Contains(joined, banned) {
			t.Fatalf("data_table matrix leaked raw internal string %q in rendered texts:\n%s", banned, joined)
		}
	}
}

func TestSprint1DataTableRowsResolveGroupNamesAndExcludedCopy(t *testing.T) {
	src := strings.Join([]string{
		"```asterlab",
		"kind: group_table",
		"id: gt-s1-rows",
		"schema: 1",
		"rows:",
		"  - id: g-1",
		"    name: DMSO Vehicle 对照",
		"    role: control",
		"  - id: g-2",
		"    name: 10 uM Dox",
		"    role: treatment",
		"```",
		"",
		"```asterlab",
		"kind: data_table",
		"id: dt-s1-rows",
		"schema: 1",
		"title: 实验结果表",
		"layout: rows",
		"columns:",
		"  - key: sample_id",
		"    label: 分组/样本",
		"    value_kind: text",
		"  - key: status",
		"    label: 状态",
		"    value_kind: text",
		"rows:",
		"  - sample_id: g-1-1",
		"    status: ok",
		"  - sample_id: g-2-1",
		"    status: excluded",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeRun,
		UnifiedLive: true,
		ReadOnly:    true,
	}

	tt := ui.NewTester(func() {
		v.Render()
	}, 1024, 768)
	tt.Frame()

	joined := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"DMSO Vehicle 对照 #1", "10 uM Dox #1", "已剔除孔"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("data_table rows missing %q in rendered texts:\n%s", want, joined)
		}
	}
	for _, banned := range []string{"g-1-1", "g-2-1", "排除单元"} {
		if strings.Contains(joined, banned) {
			t.Fatalf("data_table rows leaked %q in rendered texts:\n%s", banned, joined)
		}
	}

	// Unit-level verification of qualifier mapping & matrix label helper.
	if q, ok := classifyDataTableToken("排除单元"); !ok || q.Label != "已剔除孔" {
		t.Fatalf("classifyDataTableToken(排除单元) = (%+v, %v), want Label=已剔除孔", q, ok)
	}
	if q, ok := classifyDataTableToken("excluded"); !ok || q.Label != "已剔除孔" {
		t.Fatalf("classifyDataTableToken(excluded) = (%+v, %v), want Label=已剔除孔", q, ok)
	}
	lblMap := map[string]string{"g-1": "DMSO Vehicle 对照", "g-2": "10 uM Dox"}
	s1, f1 := resolveMatrixWellMeta("A1", "g-1", "g-1-1", lblMap)
	if s1 != "DMSO Vehicle 对照" || f1 != "A1 · DMSO Vehicle 对照 #1" {
		t.Fatalf("resolveMatrixWellMeta(A1) = (%q, %q)", s1, f1)
	}
	s2, f2 := resolveMatrixWellMeta("B1", "g-2", "g-2-2", lblMap)
	if s2 != "10 uM Dox" || f2 != "B1 · 10 uM Dox #2" {
		t.Fatalf("resolveMatrixWellMeta(B1) = (%q, %q)", s2, f2)
	}
}
