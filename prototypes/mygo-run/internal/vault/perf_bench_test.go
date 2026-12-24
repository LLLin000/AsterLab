package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func buildThousandDocVault(tb testing.TB) (*Vault, string, string) {
	tb.Helper()
	v, err := Open(tb.TempDir())
	if err != nil {
		tb.Fatal(err)
	}
	var targetRel, targetSrc string
	folders := []string{"proj-a/batch1", "proj-a/batch2", "proj-b/wb", "proj-c/pcr", "proj-d/organoid"}
	for i := 0; i < 1000; i++ {
		folder := folders[i%len(folders)]
		dir := v.AbsPath(folder)
		if i < len(folders) {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				tb.Fatal(err)
			}
		}
		rel := fmt.Sprintf("%s/exp_%04d.asterml", folder, i)
		extra := "常规培养记录，状态稳定。"
		if i == 777 {
			extra = "罕见标记词 XylophoneFluoride99 与 特殊生物膜结晶现象"
		}
		src := fmt.Sprintf(`---
asterml: "2.1"
title: 实验 %04d CCK-8 活力测定
scheduled_date: "2026-12-%02d"
start_time: "09:00"
stage: "in_progress"
---

#@ 步骤 1 {#t0}
- [ ] 配制 @pantry.PBS-%03d 工作液
> [!obs] 09:15 · %s

#@ 步骤 2 {after=t0+24h}
- [ ] 酶标仪读数 OD450
`, i, (i%28)+1, i%50, extra)
		if err := os.WriteFile(v.AbsPath(rel), []byte(src), 0o644); err != nil {
			tb.Fatal(err)
		}
		if i == 777 {
			targetRel = rel
			targetSrc = src
		}
	}
	return v, targetRel, targetSrc
}

func BenchmarkScanTree_1000Docs_Cold(b *testing.B) {
	v, _, _ := buildThousandDocVault(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.entryCacheMu.Lock()
		v.entryCache = nil
		v.entryCacheMu.Unlock()
		if _, files, err := v.ScanTree(); err != nil || len(files) != 1000 {
			b.Fatalf("ScanTree cold failed: n=%d err=%v", len(files), err)
		}
	}
}

func BenchmarkScanTree_1000Docs_Warm(b *testing.B) {
	v, _, _ := buildThousandDocVault(b)
	if _, files, err := v.ScanTree(); err != nil || len(files) != 1000 {
		b.Fatalf("ScanTree warmup failed: n=%d err=%v", len(files), err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, files, err := v.ScanTree(); err != nil || len(files) != 1000 {
			b.Fatalf("ScanTree warm failed: n=%d err=%v", len(files), err)
		}
	}
}

func BenchmarkUpsertSource_1000Docs(b *testing.B) {
	v, rel, src := buildThousandDocVault(b)
	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		b.Fatal(err)
	}
	// Warm search structures so incremental ngram updates are exercised too.
	_ = idx.SearchFullText("XylophoneFluoride99", 5)
	b.Cleanup(func() { _ = idx.FlushCache() })

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		idx.UpsertSource(rel, fmt.Sprintf("%s\n> [!obs] 09:20 · #%d\n", src, i))
	}
}

func BenchmarkSearchFullText_1000Docs(b *testing.B) {
	v, _, _ := buildThousandDocVault(b)
	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		b.Fatal(err)
	}
	// Warm trigram index and run cache once outside timing.
	if hits := idx.SearchFullText("XylophoneFluoride99", 10); len(hits) != 1 {
		b.Fatalf("expected 1 ASCII hit, got %d", len(hits))
	}
	if hits := idx.SearchFullText("特殊生物膜结晶", 10); len(hits) != 1 {
		b.Fatalf("expected 1 CJK hit, got %d", len(hits))
	}

	b.Run("ASCII_Trigram", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if hits := idx.SearchFullText("XylophoneFluoride99", 10); len(hits) != 1 {
				b.Fatalf("unexpected hit count: %d", len(hits))
			}
		}
	})
	b.Run("CJK_Bigram", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if hits := idx.SearchFullText("生物膜结晶", 10); len(hits) != 1 {
				b.Fatalf("unexpected hit count: %d", len(hits))
			}
		}
	})
}

func TestVaultScanTreeStatCacheAndPrune(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rel := "proj/cached.asterml"
	abs := v.AbsPath(rel)
	_ = os.MkdirAll(filepath.Dir(abs), 0o755)
	src1 := "---\ntitle: 初版标题\nscheduled_date: \"2026-12-01\"\n---\n"
	if err := os.WriteFile(abs, []byte(src1), 0o644); err != nil {
		t.Fatal(err)
	}
	_, files1, err := v.ScanTree()
	if err != nil || len(files1) != 1 || files1[0].Title != "初版标题" {
		t.Fatalf("initial scan mismatch: %+v err=%v", files1, err)
	}
	// Warm scan hits cache.
	_, files2, err := v.ScanTree()
	if err != nil || len(files2) != 1 || files2[0].Title != "初版标题" {
		t.Fatalf("warm scan mismatch: %+v err=%v", files2, err)
	}
	// Modify file with different size/mtime -> invalidates cache.
	src2 := "---\ntitle: 更新后的实验标题\nscheduled_date: \"2026-12-05\"\n---\n"
	if err := os.WriteFile(abs, []byte(src2), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(abs, future, future)
	_, files3, err := v.ScanTree()
	if err != nil || len(files3) != 1 || files3[0].Title != "更新后的实验标题" {
		t.Fatalf("invalidated scan mismatch: %+v err=%v", files3, err)
	}
	// Delete file -> pruned from entryCache.
	_ = os.Remove(abs)
	_, files4, err := v.ScanTree()
	if err != nil || len(files4) != 0 {
		t.Fatalf("expected 0 files after remove: %+v err=%v", files4, err)
	}
	v.entryCacheMu.RLock()
	cacheLen := len(v.entryCache)
	v.entryCacheMu.RUnlock()
	if cacheLen != 0 {
		t.Fatalf("expected vanished file pruned from entryCache, got %d entries", cacheLen)
	}
}

func TestVaultIndexCompactCacheStripsLinesAndWarmsOnSearch(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rel := "proj/compact.asterml"
	abs := v.AbsPath(rel)
	_ = os.MkdirAll(filepath.Dir(abs), 0o755)
	src := "---\ntitle: 紧凑索引测试\nscheduled_date: \"2026-12-01\"\n---\n\n正文专属关键词 UniqueBodyToken42 与 中文正文检索词\n"
	if err := os.WriteFile(abs, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		t.Fatal(err)
	}
	rawJSON, err := os.ReadFile(idx.cachePath())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawJSON), `"lines"`) || strings.Contains(string(rawJSON), "UniqueBodyToken42") {
		t.Fatalf("expected compact index.json to strip raw lines, got:\n%s", string(rawJSON))
	}
	// Reopen cold index and search body-only token (must lazily warm lines & return hit).
	idx2 := NewVaultIndex(v)
	if hits := idx2.SearchFullText("UniqueBodyToken42", 5); len(hits) != 1 || hits[0].RelPath != rel {
		t.Fatalf("expected lazy warm search hit for ASCII body token, got %+v", hits)
	}
	if hits := idx2.SearchFullText("正文检索词", 5); len(hits) != 1 || hits[0].RelPath != rel {
		t.Fatalf("expected lazy warm search hit for CJK body token, got %+v", hits)
	}
	// Single-char fallback check.
	if hits := idx2.SearchFullText("索", 5); len(hits) != 1 || hits[0].RelPath != rel {
		t.Fatalf("expected 1-char fallback hit, got %+v", hits)
	}
}

func TestLiveDocumentGenerationAndDebouncedDraftFlush(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	entry, err := v.CreateExperiment("proj", "GenTest", "2026-12-24", "---\ntitle: GenTest\n---\n\nhello\n")
	if err != nil {
		t.Fatal(err)
	}
	ds := NewDocStore(v)
	ld, err := ds.Open(entry.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	if ld.Generation != 1 {
		t.Fatalf("expected initial Generation=1, got %d", ld.Generation)
	}
	origOnDisk, _ := os.ReadFile(ld.AbsPath)
	draft := ld.Source + "debounced-draft-line\n"
	ld.ApplySourceDraft(draft)
	if ld.Generation != 2 {
		t.Fatalf("expected Generation=2 after ApplySourceDraft, got %d", ld.Generation)
	}
	if !ld.Dirty {
		t.Fatalf("expected Dirty=true immediately after ApplySourceDraft")
	}
	nowOnDisk, _ := os.ReadFile(ld.AbsPath)
	if string(nowOnDisk) != string(origOnDisk) {
		t.Fatalf("expected ApplySourceDraft to debounce disk write, but disk already changed")
	}
	if err := ld.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	afterFlush, _ := os.ReadFile(ld.AbsPath)
	if string(afterFlush) != draft {
		t.Fatalf("expected disk content after Flush to match draft")
	}
	if ld.Dirty {
		t.Fatalf("expected Dirty=false after Flush")
	}
}
