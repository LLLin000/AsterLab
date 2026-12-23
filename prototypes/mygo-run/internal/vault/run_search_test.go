package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

func TestVaultIndexSearchFullTextIncludesRunRecords(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	rel := "Organoid/drug_screen.asterml"
	src := `---
asterml: "2.1"
title: 类器官联合药筛
scheduled_date: "2026-12-20"
stage: "in_progress"
---

#@ Day 1 铺板与加药
- [ ] 配制梯度药物工作液
`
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

	now := time.Date(2026, 12, 20, 14, 30, 0, 0, time.Local)
	run, err := asterdoc.StartScientificRun(rel, src, 1, now)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	if err := asterdoc.AppendRunDeviation(run, "", "deviation", "D4换液巡检发现B4孔真菌污染，已标记隔离观察", now); err != nil {
		t.Fatalf("AppendRunDeviation: %v", err)
	}
	run.Conclusion = "B4孔剔除后联合组直径缩小42%，建议提高抗生素浓度至双抗2X。"
	run.NextIterationNote = "下次铺板边缘孔改加无菌PBS封闭"
	if err := v.SaveRun(run); err != nil {
		t.Fatalf("SaveRun: %v", err)
	}

	// Verify immediate search (even without explicit Refresh) finds deviation & review conclusion.
	devHits := idx.SearchFullText("真菌污染", 10)
	if len(devHits) == 0 {
		t.Fatalf("expected SearchFullText(真菌污染) to return hit from run deviation, got none")
	}
	if devHits[0].RelPath != rel {
		t.Fatalf("deviation hit RelPath = %q, want %q", devHits[0].RelPath, rel)
	}
	if !strings.Contains(devHits[0].Snippet, "运行偏离") || !strings.Contains(devHits[0].Snippet, "真菌污染") {
		t.Fatalf("unexpected deviation snippet: %q", devHits[0].Snippet)
	}

	concHits := idx.SearchFullText("提高抗生素", 10)
	if len(concHits) == 0 {
		t.Fatalf("expected SearchFullText(提高抗生素) to return hit from run conclusion, got none")
	}
	if concHits[0].RelPath != rel {
		t.Fatalf("conclusion hit RelPath = %q, want %q", concHits[0].RelPath, rel)
	}
	if !strings.Contains(concHits[0].Snippet, "复盘结论") || !strings.Contains(concHits[0].Snippet, "提高抗生素") {
		t.Fatalf("unexpected conclusion snippet: %q", concHits[0].Snippet)
	}

	// Verify next-iteration note is searchable too.
	nextHits := idx.SearchFullText("边缘孔改加无菌PBS", 10)
	if len(nextHits) == 0 || !strings.Contains(nextHits[0].Snippet, "下次改进") {
		t.Fatalf("expected next iteration note hit, got %+v", nextHits)
	}
	if nextHits[0].Title != "类器官联合药筛" {
		t.Fatalf("expected hit title linked to parent design, got %q", nextHits[0].Title)
	}

	// Verify updating the run invalidates the cached run entries via mtime/size check.
	run.Conclusion = "已复核确认：采用两性霉素B预处理"
	if err := v.SaveRun(run); err != nil {
		t.Fatalf("SaveRun update: %v", err)
	}
	if updated := idx.SearchFullText("两性霉素B", 10); len(updated) == 0 {
		t.Fatalf("expected updated run conclusion hit after SaveRun")
	}
	if stale := idx.SearchFullText("提高抗生素", 10); len(stale) != 0 {
		t.Fatalf("expected stale run conclusion removed after SaveRun, got %+v", stale)
	}

	// Verify deleting the run file clears hits cleanly.
	_ = os.Remove(filepath.Join(v.runsDir(), run.RunID+".json"))
	if afterDel := idx.SearchFullText("真菌污染", 10); len(afterDel) != 0 {
		t.Fatalf("expected 0 hits after run file deleted, got %+v", afterDel)
	}
}
