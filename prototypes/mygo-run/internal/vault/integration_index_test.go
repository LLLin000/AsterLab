package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVaultIndexConsumesSciGraphModernTimersPantryAndObservations(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	src := `---
asterml: "2.1"
title: 现代生物膜评价
scheduled_date: "2026-12-07"
start_time: "09:00"
stage: "in_progress"
---

` + "```asterlab\n" +
		"kind: group_table\nid: gt1\nschema: 1\nrows:\n  - {id: g1, name: Growth}\n  - {id: g2, name: HAMA}\n  - {id: g3, name: Van}\n```\n\n" +
		"#@ 加药与观察 {#t0}\n" +
		"- [x] 配制 @pantry.VAN-01 工作液\n" +
		"> [!obs] 10:42 · 菌液浑浊度略高于预期，已记录\n\n" +
		"```asterlab\n" +
		"kind: timer\nid: tm_treat\nschema: 1\ntitle: 8 h 加药孵育\nmode: countdown\nduration:\n  value: 8\n  unit: h\nstatus: running\nstarted_at: \"2026-12-07T10:00:00+08:00\"\n```\n"

	rel := "2026/biofilm.asterml"
	if err := os.MkdirAll(filepath.Dir(v.AbsPath(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.AbsPath(rel), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		t.Fatal(err)
	}

	timers := idx.ActiveTimers()
	if len(timers) != 1 || timers[0].TimerID != "tm_treat" || timers[0].PlannedSec != 8*3600 {
		t.Fatalf("expected modern top-level running timer indexed, got %+v", timers)
	}
	pantryRefs := idx.DocsUsingPantry("VAN-01")
	if len(pantryRefs) != 1 || pantryRefs[0].RelPath != rel {
		t.Fatalf("expected DocsUsingPantry(VAN-01) -> %s, got %+v", rel, pantryRefs)
	}
	hits := idx.SearchFullText("浑浊度", 10)
	if len(hits) != 1 || hits[0].RelPath != rel {
		t.Fatalf("expected SearchFullText to find in-situ observation, got %+v", hits)
	}
	rows := idx.QueryBases(BasesQuery{Status: "in_progress"})
	if len(rows) != 1 || rows[0].GroupCount != 3 || rows[0].StepCount != 1 {
		t.Fatalf("expected modern group_table(3) & #@ step(1) indexed, got %+v", rows)
	}
}

func TestVaultIndexTodayAgendaAndCacheRebuildParity(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, loc)

	writeDoc := func(rel, content string) {
		abs := v.AbsPath(rel)
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Today scheduled active experiment
	writeDoc("exp/today.asterml", `---
asterml: "2.1"
title: 今日配液
scheduled_date: "2026-12-07"
start_time: "14:00"
stage: "planned"
---

#@ 量取定容
- [ ] 配制 1x PBS @pantry.PBS-10X
`)

	// 2. Yesterday incomplete in_progress experiment
	writeDoc("exp/overdue.asterml", `---
asterml: "2.1"
title: 昨日未完实验
scheduled_date: "2026-12-06"
start_time: "09:00"
stage: "in_progress"
---

#@ 仪器检测
- [ ] 测定 OD590
`)

	// 3. Running passive wait experiment
	writeDoc("exp/wait.asterml", `---
asterml: "2.1"
title: 材料平衡中
scheduled_date: "2026-12-07"
start_time: "08:00"
stage: "in_progress"
---

#@ 材料平衡 {wait}
`+"```asterlab\nkind: timer\nid: tm_wait\nschema: 1\nmode: window\nanchor: t0\noffset:\n  value: 24\n  unit: h\nstatus: running\nstarted_at: \"2026-12-07T08:00:00+08:00\"\n```\n")

	// 4. Unscheduled freeform note
	writeDoc("exp/free.asterml", `---
asterml: "2.1"
title: 自由草稿思路
stage: "planned"
---

随手记一段思路，暂未排期。
`)

	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		t.Fatal(err)
	}
	ag := idx.TodayAgenda(now)
	if len(ag.TodayActions) != 1 || ag.TodayActions[0].RelPath != "exp/today.asterml" {
		t.Fatalf("TodayActions mismatch: %+v", ag.TodayActions)
	}
	if len(ag.OverdueIncomplete) != 1 || ag.OverdueIncomplete[0].RelPath != "exp/overdue.asterml" {
		t.Fatalf("OverdueIncomplete mismatch: %+v", ag.OverdueIncomplete)
	}
	if len(ag.Waiting) != 1 || ag.Waiting[0].RelPath != "exp/wait.asterml" {
		t.Fatalf("Waiting mismatch: %+v", ag.Waiting)
	}
	if len(ag.Unscheduled) != 1 || ag.Unscheduled[0].RelPath != "exp/free.asterml" {
		t.Fatalf("Unscheduled mismatch: %+v", ag.Unscheduled)
	}

	// Delete derived cache index.json and verify full lossless rebuild
	_ = os.Remove(idx.cachePath())
	idx2 := NewVaultIndex(v)
	if err := idx2.Refresh(); err != nil {
		t.Fatal(err)
	}
	ag2 := idx2.TodayAgenda(now)
	if len(ag2.TodayActions) != 1 || len(ag2.OverdueIncomplete) != 1 || len(ag2.Waiting) != 1 || len(ag2.Unscheduled) != 1 {
		t.Fatalf("rebuilt TodayAgenda mismatch: %+v", ag2)
	}
	if len(idx2.ActiveTimers()) != 1 || len(idx2.DocsUsingPantry("PBS-10X")) != 1 {
		t.Fatalf("rebuilt timers/pantry mismatch: timers=%+v pantry=%+v", idx2.ActiveTimers(), idx2.DocsUsingPantry("PBS-10X"))
	}
}

func BenchmarkVaultIndexUpsertSource(b *testing.B) {
	v, err := Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	src := `---
asterml: "2.1"
title: 性能基准实验
scheduled_date: "2026-12-07"
start_time: "09:00"
stage: "in_progress"
---

#@ 步骤 1 {#t0}
- [ ] 配制 @pantry.VAN-01
> [!obs] 09:15 · 一切正常

#@ 步骤 2 {after=t0+24h}
- [ ] 检测
`
	rel := "bench/exp.asterml"
	_ = os.MkdirAll(filepath.Dir(v.AbsPath(rel)), 0o755)
	_ = os.WriteFile(v.AbsPath(rel), []byte(src), 0o644)
	idx := NewVaultIndex(v)
	_ = idx.Refresh()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		idx.UpsertSource(rel, fmt.Sprintf("%s\n> [!obs] 09:20 · #%d\n", src, i))
	}
}
