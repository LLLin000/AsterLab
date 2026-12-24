package asterdoc

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func buildPerfTestDocument(t testing.TB, lines int, embeds int) (string, *Document, []int) {
	t.Helper()
	var b strings.Builder
	b.WriteString("---\ntitle: Perf Benchmark Experiment\ndate: 2026-12-24\n---\n\n")
	b.WriteString("```asterlab\nkind: group_table\nid: gt-perf\nschema: 1\nrows:\n  - {id: g-ctrl, name: Control, role: control}\n  - {id: g-trt, name: Treated, role: treatment}\n```\n\n")
	b.WriteString("```asterlab\nkind: plate\nid: plate-perf\nschema: 1\ntitle: Perf 96 Plate\nformat: 96\ngroups:\n  g-ctrl: [A1, A2, A3]\n  g-trt: [B1, B2, B3]\n```\n\n")

	var offsets []int
	embedEvery := max(1, lines/max(1, embeds))
	for i := 0; i < lines; i++ {
		offsets = append(offsets, b.Len()+2)
		if i > 0 && i%embedEvery == 0 && embeds > 0 {
			b.WriteString(fmt.Sprintf("![[./assets/fov_%03d.png]]{@plate-perf:A1 %dh fov=%d}\n", i, i%24, i))
			embeds--
			continue
		}
		b.WriteString(fmt.Sprintf("- Step line %04d: incubate sample in incubator at 37C for 10 min with gentle shaking.\n", i))
	}
	src := b.String()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	return src, doc, offsets
}

func writeLargeTestPNG(t testing.TB, path string, w, h int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		off := y * img.Stride
		for x := 0; x < w; x++ {
			img.Pix[off+x*4+0] = uint8((x * 255) / max(1, w-1))
			img.Pix[off+x*4+1] = uint8((y * 255) / max(1, h-1))
			img.Pix[off+x*4+2] = uint8(((x ^ y) * 3) & 0xff)
			img.Pix[off+x*4+3] = 255
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("Create PNG: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("Encode PNG: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close PNG: %v", err)
	}
}

func TestCachedSplitSegments_CursorMoveEquivalence(t *testing.T) {
	ResetRenderCaches()
	src, doc, _ := buildPerfTestDocument(t, 40, 6)
	// Also append a trailing embed without newline to verify EOF boundary handling.
	src += "![[./assets/last.png]]{@plate-perf:B1}"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse trailing embed: %v", err)
	}

	// Prime base cache
	_ = CachedSplitDocumentSegments(src, doc, -1)

	// Verify exact byte-for-byte segment equivalence across representative offsets
	// including start/middle/end of embeds, prose lines, module lines, and EOF.
	checkOffsets := []int{-1, 0, len(src) - 1, len(src)}
	for off := 0; off < len(src); off += 7 {
		checkOffsets = append(checkOffsets, off)
	}
	// Explicitly test every embed line boundary
	baseSegs := SplitDocumentSegmentsExcludingLine(src, doc, -1)
	for _, seg := range baseSegs {
		if seg.Kind == SegmentEmbed {
			checkOffsets = append(checkOffsets, seg.Start-1, seg.Start, (seg.Start+seg.End)/2, seg.End-1, seg.End)
		}
	}

	for _, off := range checkOffsets {
		got := CachedSplitDocumentSegments(src, doc, off)
		want := SplitDocumentSegmentsExcludingLine(src, doc, off)
		if len(got) != len(want) {
			t.Fatalf("offset %d: segment count mismatch got=%d want=%d", off, len(got), len(want))
		}
		for i := range got {
			if got[i].Kind != want[i].Kind ||
				got[i].Index != want[i].Index ||
				got[i].Start != want[i].Start ||
				got[i].End != want[i].End ||
				got[i].Text != want[i].Text {
				t.Fatalf("offset %d seg[%d]: mismatch got={%v %d [%d:%d]} want={%v %d [%d:%d]}",
					off, i, got[i].Kind, got[i].Index, got[i].Start, got[i].End,
					want[i].Kind, want[i].Index, want[i].Start, want[i].End)
			}
		}
	}
	baseHits, baseMisses := RenderBaseSegCacheStats()
	if baseMisses != 1 {
		t.Fatalf("expected exactly 1 base segment parse, got misses=%d hits=%d", baseMisses, baseHits)
	}
	if baseHits == 0 {
		t.Fatalf("expected base segment cache hits on cursor moves")
	}
}

func TestTextureCache_ThumbnailPyramidAndByteBudget(t *testing.T) {
	baseDir := t.TempDir()
	imgPath := filepath.Join(baseDir, "assets", "large_microscopy.png")
	writeLargeTestPNG(t, imgPath, 1600, 1200)

	cache := NewTextureCache(4 << 20) // 4 MB strict budget

	// 1. Inline thumbnail request (512px) creates disk pyramid JPEG and caches small RGBA.
	thumbImg, errText := cache.Load(baseDir, imgPath, 512)
	if errText != "" || thumbImg == nil {
		t.Fatalf("Load(512) failed: %q", errText)
	}
	tw, th := ui.ImageSize(thumbImg)
	if tw > 512 || th > 512 || tw <= 0 || th <= 0 {
		t.Fatalf("expected thumbnail <= 512px, got %.0fx%.0f", tw, th)
	}
	info, err := os.Stat(imgPath)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	abs, _ := filepath.Abs(imgPath)
	diskThumb := ThumbnailDiskPath(baseDir, filepath.Clean(abs), info.Size(), 512)
	if st, err := os.Stat(diskThumb); err != nil || st.Size() == 0 {
		t.Fatalf("expected non-empty disk thumbnail at %s, err=%v", diskThumb, err)
	}

	// 2. Evict RAM and reload several distinct images to verify hard byte budget eviction.
	cache.EvictAll()
	if cache.UsedBytes() != 0 || cache.EntryCount() != 0 {
		t.Fatalf("expected empty cache after EvictAll, got bytes=%d count=%d", cache.UsedBytes(), cache.EntryCount())
	}
	for i := 0; i < 10; i++ {
		p := filepath.Join(baseDir, "assets", fmt.Sprintf("tile_%d.png", i))
		writeLargeTestPNG(t, p, 800, 600)
		img, e := cache.Load(baseDir, p, 512)
		if e != "" || img == nil {
			t.Fatalf("Load tile %d failed: %q", i, e)
		}
		if cache.UsedBytes() > cache.MaxBytes() {
			t.Fatalf("budget exceeded: used=%d max=%d", cache.UsedBytes(), cache.MaxBytes())
		}
	}

	// 3. Full-res image larger than budget must not stay resident above budget.
	fullPath := filepath.Join(baseDir, "assets", "huge.png")
	writeLargeTestPNG(t, fullPath, 1600, 1200) // ~7.68 MB RGBA > 4 MB budget
	fullImg, e := cache.Load(baseDir, fullPath, 0)
	if e != "" || fullImg == nil {
		t.Fatalf("Load full failed: %q", e)
	}
	fw, fh := ui.ImageSize(fullImg)
	if fw != 1600 || fh != 1200 {
		t.Fatalf("expected full-res 1600x1200, got %.0fx%.0f", fw, fh)
	}
	if cache.UsedBytes() > cache.MaxBytes() {
		t.Fatalf("budget exceeded after full-res load: used=%d max=%d", cache.UsedBytes(), cache.MaxBytes())
	}
}

func TestSVGLRUCache_BoundedEviction(t *testing.T) {
	c := NewSVGLRUCache(DefaultSVGCacheMaxEntries)
	for i := 0; i < DefaultSVGCacheMaxEntries+40; i++ {
		raw := fmt.Sprintf(`<svg viewBox="0 0 100 100"><circle cx="%d" cy="50" r="10"/></svg>`, i)
		_, err := c.GetOrParse(raw, func(s string) (*ui.SVG, error) {
			return ui.ParseSVG([]byte(s))
		})
		if err != nil {
			t.Fatalf("parse svg %d failed: %v", i, err)
		}
	}
	if c.Len() != DefaultSVGCacheMaxEntries {
		t.Fatalf("expected SVG LRU bounded at %d, got %d", DefaultSVGCacheMaxEntries, c.Len())
	}
	c.EvictAll()
	if c.Len() != 0 {
		t.Fatalf("expected 0 after EvictAll, got %d", c.Len())
	}
}

func BenchmarkCachedSplitSegments_CursorMove(b *testing.B) {
	src, doc, offsets := buildPerfTestDocument(b, 400, 24)
	if len(offsets) < 300 {
		b.Fatalf("expected >= 300 offsets, got %d", len(offsets))
	}

	b.Run("full_resplit_baseline", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			off := offsets[i%len(offsets)]
			_ = SplitDocumentSegmentsExcludingLine(src, doc, off)
		}
	})

	b.Run("cached_cursor_move_o1", func(b *testing.B) {
		ResetRenderCaches()
		// Prime base cache once.
		_ = CachedSplitDocumentSegments(src, doc, -1)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			// Cycle across > 256 distinct offsets so Tier-1 exact cache misses and
			// exercises Tier-2 O(log E)/O(1) base segment adjustment every iteration.
			off := offsets[i%len(offsets)]
			_ = CachedSplitDocumentSegments(src, doc, off)
		}
	})
}

func BenchmarkTextureCache_ThumbnailVsFullRes(b *testing.B) {
	baseDir := b.TempDir()
	imgPath := filepath.Join(baseDir, "assets", "bench_2k.png")
	if err := os.MkdirAll(filepath.Dir(imgPath), 0o755); err != nil {
		b.Fatalf("MkdirAll: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 2048, 1536))
	for y := 0; y < 1536; y++ {
		for x := 0; x < 2048; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8((x + y) >> 1), A: 255})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		b.Fatalf("Create: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		b.Fatalf("Encode: %v", err)
	}
	_ = f.Close()

	// Warm disk thumbnail once.
	warmCache := NewTextureCache(DefaultDesktopTextureBudgetBytes)
	if src, e := warmCache.Load(baseDir, imgPath, 512); e != "" || src == nil {
		b.Fatalf("warm Load(512) failed: %q", e)
	}

	b.Run("full_res_decode", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			raw, err := os.ReadFile(imgPath)
			if err != nil {
				b.Fatalf("ReadFile: %v", err)
			}
			if _, err := ui.DecodeImage(raw); err != nil {
				b.Fatalf("DecodeImage: %v", err)
			}
		}
	})

	b.Run("disk_thumb_decode_512", func(b *testing.B) {
		cache := NewTextureCache(DefaultDesktopTextureBudgetBytes)
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			cache.EvictAll()
			if src, e := cache.Load(baseDir, imgPath, 512); e != "" || src == nil {
				b.Fatalf("Load(512): %q", e)
			}
		}
	})

	b.Run("warm_ram_hit_512", func(b *testing.B) {
		cache := NewTextureCache(DefaultDesktopTextureBudgetBytes)
		if src, e := cache.Load(baseDir, imgPath, 512); e != "" || src == nil {
			b.Fatalf("prime Load(512): %q", e)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if src, _, ok := cache.Lookup(imgPath, 512); !ok || src == nil {
				b.Fatalf("expected warm cache hit")
			}
		}
	})
}
