package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

func TestFoldSearchText(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"CCK-8", "cck8"},
		{"cck8", "cck8"},
		{"ＣＣＫ８", "cck8"},
		{"ＣＣＫ－８", "cck8"},
		{"IL-6", "il6"},
		{"RT-qPCR", "rtqpcr"},
		{"RR-820A", "rr820a"},
		{"WB_01", "wb01"},
		{"PBS · 4°C", "pbs4c"},
		{"10 μL", "10ul"},
		{"10 µL", "10ul"},
		{"4℃", "4c"},
		{"TNF-α", "tnfalpha"},
		{"TGF-β1", "tgfbeta1"},
	}
	for _, tc := range cases {
		if got := FoldSearchText(tc.in); got != tc.want {
			t.Errorf("FoldSearchText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSearchFullTextFoldedMultiTermAndSymbols(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(rel, src string) {
		t.Helper()
		abs := v.AbsPath(rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("assay/cck8_exp.asterml", `---
asterml: "2.1"
title: CCK-8 细胞活力测定
scheduled_date: "2026-12-20"
tags: [IL-6, RR-820A]
---

#@ 加样步骤
- [ ] 加入 10 μL 工作液，置于 4℃ 避光保存，检测 TNF-α 与 TGF-β 表达
- [ ] 使用 RT-qPCR 与 WB_01 复核
`)
	write("assay/other.asterml", `---
asterml: "2.1"
title: 常规细胞传代
scheduled_date: "2026-12-21"
---

#@ 传代
- [ ] 仅传代记录
`)

	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		t.Fatal(err)
	}

	queries := []string{
		"cck8",
		"CCK-8",
		"ＣＣＫ８",
		"cck8 细胞",
		"il6",
		"rtqpcr",
		"rr820a",
		"wb01",
		"10ul",
		"4c",
		"tnfa",
		"tnfalpha",
		"tgfb",
	}
	for _, q := range queries {
		hits := idx.SearchFullText(q, 10)
		if len(hits) == 0 || hits[0].RelPath != "assay/cck8_exp.asterml" {
			t.Fatalf("SearchFullText(%q) = %+v, want assay/cck8_exp.asterml first", q, hits)
		}
	}

	// Verify run deviation folded matching ("cck8" matches "CCK-8" in deviation).
	src, _ := os.ReadFile(v.AbsPath("assay/other.asterml"))
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	run, err := asterdoc.StartScientificRun("assay/other.asterml", string(src), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := asterdoc.AppendRunDeviation(run, "", "deviation", "临时补充 CCK-8 复测与 10 μL 补加", now); err != nil {
		t.Fatal(err)
	}
	if err := v.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	devHits := idx.SearchFullText("cck8 补加", 10)
	if len(devHits) != 1 || devHits[0].RelPath != "assay/other.asterml" {
		t.Fatalf("expected folded run deviation hit for 'cck8 补加', got %+v", devHits)
	}

	// Verify HybridSearch returns exact hits immediately without appending semantic fallback.
	hybHits := idx.HybridSearch("cck8", 10)
	if len(hybHits) == 0 || hybHits[0].RelPath != "assay/cck8_exp.asterml" {
		t.Fatalf("HybridSearch(cck8) unexpected: %+v", hybHits)
	}
	for _, h := range hybHits {
		if strings.HasPrefix(h.Snippet, "语义相近 · ") {
			t.Fatalf("HybridSearch must not append semantic fallback when exact hits exist: %+v", h)
		}
	}
}

func TestSearchFullTextFieldWeightedRanking(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Format("2006-12-02")
	docs := map[string]string{
		"misc/body_hit.asterml": "---\ntitle: 常规观察\nscheduled_date: " + now + "\n---\n正文提到 cck8 试剂\n",
		"cck8/folder_hit.asterml": "---\ntitle: 常规培养\nscheduled_date: " + now + "\n---\n普通步骤\n",
		"misc/tag_hit.asterml": "---\ntitle: 药敏实验\nscheduled_date: " + now + "\ntags: [CCK-8]\n---\n普通步骤\n",
		"misc/title_fold.asterml": "---\ntitle: CCK-8\nscheduled_date: " + now + "\n---\n普通步骤\n",
		"misc/title_exact.asterml": "---\ntitle: cck8\nscheduled_date: " + now + "\n---\n普通步骤\n",
	}
	for rel, src := range docs {
		abs := v.AbsPath(rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		t.Fatal(err)
	}
	hits := idx.SearchFullText("cck8", 10)
	wantOrder := []string{
		"misc/title_exact.asterml",
		"misc/title_fold.asterml",
		"misc/tag_hit.asterml",
		"cck8/folder_hit.asterml",
		"misc/body_hit.asterml",
	}
	if len(hits) != len(wantOrder) {
		t.Fatalf("got %d hits (%+v), want %d", len(hits), hits, len(wantOrder))
	}
	for i, want := range wantOrder {
		if hits[i].RelPath != want {
			t.Fatalf("rank %d = %q, want %q (all: %+v)", i, hits[i].RelPath, want, hits)
		}
	}
}

func TestAsyncWarmAndZeroZombieOverlay(t *testing.T) {
	v, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const nDocs = 120
	targetRel := "batch/doc_0042.asterml"
	for i := 0; i < nDocs; i++ {
		rel := fmt.Sprintf("batch/doc_%04d.asterml", i)
		abs := v.AbsPath(rel)
		if i == 0 {
			if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		body := "常规记录"
		if i == 42 {
			body = "OldZombieToken99 与 初始标记"
		}
		src := fmt.Sprintf("---\ntitle: 异步预热 %04d CCK-8\nscheduled_date: \"2026-12-20\"\n---\n\n%s\n", i, body)
		if err := os.WriteFile(abs, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		t.Fatal(err)
	}

	// Reopen cold from compact index.json (linesLoaded == false for all 120 docs).
	cold := NewVaultIndex(v)
	t0 := time.Now()
	cold.WarmSearchIndexAsync()
	if elapsed := time.Since(t0); elapsed > 50*time.Millisecond {
		t.Fatalf("WarmSearchIndexAsync blocked for %v", elapsed)
	}
	// Searching title immediately works before body warming completes.
	titleHits := cold.SearchFullText("cck8", 5)
	if len(titleHits) != 5 {
		t.Fatalf("expected immediate title hits during async warm, got %d", len(titleHits))
	}
	// Wait briefly for background warm to finish loading all 120 bodies.
	deadline := time.Now().Add(3 * time.Second)
	var oldHits []SearchHit
	for time.Now().Before(deadline) {
		oldHits = cold.SearchFullText("OldZombieToken99", 5)
		if len(oldHits) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(oldHits) != 1 || oldHits[0].RelPath != targetRel {
		t.Fatalf("expected async warm to index body token, got %+v", oldHits)
	}

	// UpsertSource removes OldZombieToken99 and adds NewFreshToken99:
	// old token MUST vanish immediately (zero zombie postings), new token MUST hit immediately.
	newSrc := "---\ntitle: 异步预热 0042 CCK-8\nscheduled_date: \"2026-12-20\"\n---\n\nNewFreshToken99 与 更新标记\n"
	if err := os.WriteFile(v.AbsPath(targetRel), []byte(newSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	cold.UpsertSource(targetRel, newSrc)
	if zombie := cold.SearchFullText("OldZombieToken99", 5); len(zombie) != 0 {
		t.Fatalf("expected zero zombie hits after UpsertSource, got %+v", zombie)
	}
	if fresh := cold.SearchFullText("NewFreshToken99", 5); len(fresh) != 1 || fresh[0].RelPath != targetRel {
		t.Fatalf("expected immediate hit for NewFreshToken99, got %+v", fresh)
	}
}

func BenchmarkSearch_1000Docs(b *testing.B) {
	v, _, _ := buildThousandDocVault(b)
	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		b.Fatal(err)
	}
	// Warm snapshot & run cache outside timing.
	if hits := idx.SearchFullText("XylophoneFluoride99", 10); len(hits) != 1 {
		b.Fatalf("expected 1 ASCII hit, got %d", len(hits))
	}
	if hits := idx.SearchFullText("cck8", 10); len(hits) != 10 {
		b.Fatalf("expected 10 cck8 hits, got %d", len(hits))
	}
	if hits := idx.SearchFullText("特殊生物膜结晶", 10); len(hits) != 1 {
		b.Fatalf("expected 1 CJK hit, got %d", len(hits))
	}

	b.Run("Folded_cck8", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if hits := idx.SearchFullText("cck8", 10); len(hits) != 10 {
				b.Fatalf("unexpected hit count: %d", len(hits))
			}
		}
	})
	b.Run("ASCII_Rare", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if hits := idx.SearchFullText("XylophoneFluoride99", 10); len(hits) != 1 {
				b.Fatalf("unexpected hit count: %d", len(hits))
			}
		}
	})
	b.Run("CJK_Rare", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if hits := idx.SearchFullText("生物膜结晶", 10); len(hits) != 1 {
				b.Fatalf("unexpected hit count: %d", len(hits))
			}
		}
	})
	b.Run("MultiTerm_AND", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if hits := idx.SearchFullText("cck8 结晶", 10); len(hits) != 1 {
				b.Fatalf("unexpected hit count: %d", len(hits))
			}
		}
	})
}

func BenchmarkHybridSearch_1000Docs(b *testing.B) {
	v, _, _ := buildThousandDocVault(b)
	idx := NewVaultIndex(v)
	if err := idx.Refresh(); err != nil {
		b.Fatal(err)
	}
	_ = idx.HybridSearch("cck8", 10)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if hits := idx.HybridSearch("cck8", 10); len(hits) != 10 {
			b.Fatalf("unexpected hit count: %d", len(hits))
		}
	}
}
