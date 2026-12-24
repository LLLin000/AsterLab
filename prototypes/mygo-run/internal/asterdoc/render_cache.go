package asterdoc

import (
	"container/list"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

const renderCacheMaxEntries = 256

type segmentCacheKey struct {
	hash          uint64
	length        int
	modCount      int
	excludeOffset int
}

type stepTreeCacheKey struct {
	hash          uint64
	length        int
	modCount      int
	excludeOffset int
}

type docCacheKey struct {
	hash     uint64
	length   int
	modCount int
}

type baseSegmentsVal struct {
	segs         []DocSegment
	embedIndices []int // sorted segment indices where Kind == SegmentEmbed
}

type svgMetricsCacheVal struct {
	vbX, vbY, vbW, vbH float64
	labels             []svgTextLabel
}

type latexCacheVal struct {
	ast MathNode
	err error
}

type lruEntry[K comparable, V any] struct {
	key K
	val V
}

// boundedLRU is a small non-thread-safe LRU cache guarded by renderCacheMu.
type boundedLRU[K comparable, V any] struct {
	cap   int
	items map[K]*list.Element
	order *list.List
}

func newBoundedLRU[K comparable, V any](capacity int) *boundedLRU[K, V] {
	return &boundedLRU[K, V]{
		cap:   capacity,
		items: make(map[K]*list.Element, min(capacity, 64)),
		order: list.New(),
	}
}

func (c *boundedLRU[K, V]) get(k K) (V, bool) {
	if el, ok := c.items[k]; ok {
		c.order.MoveToFront(el)
		return el.Value.(*lruEntry[K, V]).val, true
	}
	var zero V
	return zero, false
}

func (c *boundedLRU[K, V]) put(k K, v V) {
	if el, ok := c.items[k]; ok {
		c.order.MoveToFront(el)
		el.Value.(*lruEntry[K, V]).val = v
		return
	}
	if c.order.Len() >= c.cap {
		if back := c.order.Back(); back != nil {
			old := back.Value.(*lruEntry[K, V])
			delete(c.items, old.key)
			c.order.Remove(back)
		}
	}
	el := c.order.PushFront(&lruEntry[K, V]{key: k, val: v})
	c.items[k] = el
}

func (c *boundedLRU[K, V]) clear() {
	clear(c.items)
	c.order.Init()
}

var (
	renderCacheMu   sync.Mutex
	segCache        = newBoundedLRU[segmentCacheKey, []DocSegment](renderCacheMaxEntries)
	baseSegCache    = newBoundedLRU[docCacheKey, baseSegmentsVal](renderCacheMaxEntries)
	stepCache       = newBoundedLRU[stepTreeCacheKey, *StepTree](renderCacheMaxEntries)
	outlineCache    = newBoundedLRU[docCacheKey, []*OutlineNode](renderCacheMaxEntries)
	relCache        = newBoundedLRU[docCacheKey, []ResolvedRelation](renderCacheMaxEntries)
	sciGraphCache   = newBoundedLRU[docCacheKey, *SciGraph](renderCacheMaxEntries)
	svgMetricsCache = newBoundedLRU[uint64, svgMetricsCacheVal](renderCacheMaxEntries)
	latexASTCache   = newBoundedLRU[string, latexCacheVal](renderCacheMaxEntries)

	renderCacheHits     atomic.Uint64
	renderCacheMisses   atomic.Uint64
	renderBaseSegHits   atomic.Uint64
	renderBaseSegMisses atomic.Uint64

	// Tiny 8-slot strong-reference memo for string header -> FNV-1a hash.
	// Holding the string reference guarantees the Go GC cannot reuse its backing
	// address while cached, so matching (StringData, len) is mathematically exact
	// in O(1) (~1 ns) without re-scanning 40 KB+ documents on every cursor move.
	hashMemoMu   sync.Mutex
	hashMemoRing [8]struct {
		src  string
		ptr  *byte
		len  int
		hash uint64
	}
	hashMemoNext int
)

func fastSourceHashCached(source string) uint64 {
	n := len(source)
	if n == 0 {
		return 14695981039346656037
	}
	ptr := unsafe.StringData(source)
	hashMemoMu.Lock()
	for i := range hashMemoRing {
		if hashMemoRing[i].ptr == ptr && hashMemoRing[i].len == n {
			h := hashMemoRing[i].hash
			hashMemoMu.Unlock()
			return h
		}
	}
	hashMemoMu.Unlock()

	h := FastSourceHash("", source)

	hashMemoMu.Lock()
	idx := hashMemoNext & 7
	hashMemoNext++
	hashMemoRing[idx].src = source
	hashMemoRing[idx].ptr = ptr
	hashMemoRing[idx].len = n
	hashMemoRing[idx].hash = h
	hashMemoMu.Unlock()
	return h
}

// FastSourceHash computes a zero-allocation 64-bit FNV-1a digest over an
// optional namespace key and source text for per-frame render memoization.
func FastSourceHash(key, source string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	var h uint64 = offset64
	for i := 0; i < len(key); i++ {
		h ^= uint64(key[i])
		h *= prime64
	}
	if key != "" {
		h ^= 0xff
		h *= prime64
	}
	for i := 0; i < len(source); i++ {
		h ^= uint64(source[i])
		h *= prime64
	}
	return h
}

// ResetRenderCaches clears all memoized document/SVG/LaTeX caches and counters.
func ResetRenderCaches() {
	renderCacheMu.Lock()
	segCache.clear()
	baseSegCache.clear()
	stepCache.clear()
	outlineCache.clear()
	relCache.clear()
	sciGraphCache.clear()
	svgMetricsCache.clear()
	latexASTCache.clear()
	renderCacheMu.Unlock()
	hashMemoMu.Lock()
	clear(hashMemoRing[:])
	hashMemoNext = 0
	hashMemoMu.Unlock()
	renderCacheHits.Store(0)
	renderCacheMisses.Store(0)
	renderBaseSegHits.Store(0)
	renderBaseSegMisses.Store(0)
}

// RenderCacheStats returns cumulative (hits, misses) across render caches.
func RenderCacheStats() (hits, misses uint64) {
	return renderCacheHits.Load(), renderCacheMisses.Load()
}

// RenderBaseSegCacheStats returns cumulative (hits, misses) for the decoupled
// base segment cache that powers O(1) cursor-move adjustments.
func RenderBaseSegCacheStats() (hits, misses uint64) {
	return renderBaseSegHits.Load(), renderBaseSegMisses.Load()
}

func docKeyParts(source string, doc *Document) (uint64, int, int) {
	if source == "" && doc != nil {
		source = doc.Source
	}
	mods := 0
	if doc != nil {
		mods = len(doc.Modules)
	}
	return fastSourceHashCached(source), len(source), mods
}

// adjustSegmentsForActiveOffset clones and merges ONLY the single SegmentEmbed
// containing activeByteOffset (plus adjacent SegmentProse neighbors) in O(log E),
// avoiding a full document re-split on every cursor move.
func adjustSegmentsForActiveOffset(source string, base baseSegmentsVal, activeByteOffset int) []DocSegment {
	if activeByteOffset < 0 || len(base.embedIndices) == 0 {
		return base.segs
	}
	pos := sort.Search(len(base.embedIndices), func(i int) bool {
		seg := base.segs[base.embedIndices[i]]
		return seg.End > activeByteOffset
	})

	hitSegIdx := -1
	if pos < len(base.embedIndices) {
		candIdx := base.embedIndices[pos]
		seg := base.segs[candIdx]
		if activeByteOffset >= seg.Start && activeByteOffset < seg.End {
			hitSegIdx = candIdx
		}
	}
	if hitSegIdx < 0 && pos > 0 {
		candIdx := base.embedIndices[pos-1]
		seg := base.segs[candIdx]
		if activeByteOffset == seg.End && !strings.HasSuffix(seg.Text, "\n") {
			hitSegIdx = candIdx
		}
	}
	if hitSegIdx < 0 {
		return base.segs
	}

	leftIdx := hitSegIdx
	if leftIdx > 0 && base.segs[leftIdx-1].Kind == SegmentProse {
		leftIdx--
	}
	rightIdx := hitSegIdx
	if rightIdx+1 < len(base.segs) && base.segs[rightIdx+1].Kind == SegmentProse {
		rightIdx++
	}
	mergedStart := base.segs[leftIdx].Start
	mergedEnd := base.segs[rightIdx].End
	mergedText := ""
	if mergedStart >= 0 && mergedEnd <= len(source) && mergedStart <= mergedEnd {
		mergedText = source[mergedStart:mergedEnd]
	} else {
		var b strings.Builder
		for i := leftIdx; i <= rightIdx; i++ {
			b.WriteString(base.segs[i].Text)
		}
		mergedText = b.String()
	}

	removed := rightIdx - leftIdx
	out := make([]DocSegment, len(base.segs)-removed)
	copy(out[:leftIdx], base.segs[:leftIdx])
	out[leftIdx] = DocSegment{
		Kind:  SegmentProse,
		Index: leftIdx,
		Start: mergedStart,
		End:   mergedEnd,
		Text:  mergedText,
	}
	copy(out[leftIdx+1:], base.segs[rightIdx+1:])
	for i := leftIdx + 1; i < len(out); i++ {
		out[i].Index = i
	}
	return out
}

// CachedSplitDocumentSegments memoizes document segmentation across frames using a
// two-tier 256-entry LRU cache. The base parse is keyed strictly on (hash, len, modCount)
// with ZERO activeByteOffset, so cursor moves adjust at most 1 embed segment in O(log E)/O(1).
func CachedSplitDocumentSegments(source string, doc *Document, activeByteOffset int) []DocSegment {
	if source == "" && doc != nil {
		source = doc.Source
	}
	h, ln, mods := docKeyParts(source, doc)
	key := segmentCacheKey{hash: h, length: ln, modCount: mods, excludeOffset: activeByteOffset}
	baseKey := docCacheKey{hash: h, length: ln, modCount: mods}

	renderCacheMu.Lock()
	if cached, ok := segCache.get(key); ok {
		renderCacheMu.Unlock()
		renderCacheHits.Add(1)
		return cached
	}
	base, hasBase := baseSegCache.get(baseKey)
	renderCacheMu.Unlock()

	renderCacheMisses.Add(1)

	if hasBase {
		renderBaseSegHits.Add(1)
		res := adjustSegmentsForActiveOffset(source, base, activeByteOffset)
		renderCacheMu.Lock()
		segCache.put(key, res)
		renderCacheMu.Unlock()
		return res
	}

	renderBaseSegMisses.Add(1)
	baseSegs := SplitDocumentSegmentsExcludingLine(source, doc, -1)
	var embedIdxs []int
	for i := range baseSegs {
		if baseSegs[i].Kind == SegmentEmbed {
			embedIdxs = append(embedIdxs, i)
		}
	}
	newBase := baseSegmentsVal{segs: baseSegs, embedIndices: embedIdxs}
	res := adjustSegmentsForActiveOffset(source, newBase, activeByteOffset)

	renderCacheMu.Lock()
	baseSegCache.put(baseKey, newBase)
	segCache.put(key, res)
	renderCacheMu.Unlock()
	return res
}

// CachedParseStepTree memoizes ParseStepTreeExcludingLine across frames.
func CachedParseStepTree(source string, doc *Document, excludeOff int) *StepTree {
	h, ln, mods := docKeyParts(source, doc)
	key := stepTreeCacheKey{hash: h, length: ln, modCount: mods, excludeOffset: excludeOff}

	renderCacheMu.Lock()
	if cached, ok := stepCache.get(key); ok {
		renderCacheMu.Unlock()
		renderCacheHits.Add(1)
		return cached
	}
	renderCacheMu.Unlock()

	renderCacheMisses.Add(1)
	res := ParseStepTreeExcludingLine(source, doc, excludeOff)

	renderCacheMu.Lock()
	stepCache.put(key, res)
	renderCacheMu.Unlock()
	return res
}

// CachedParseDocumentOutline memoizes ParseDocumentOutline across frames.
func CachedParseDocumentOutline(source string, doc *Document) []*OutlineNode {
	h, ln, mods := docKeyParts(source, doc)
	key := docCacheKey{hash: h, length: ln, modCount: mods}

	renderCacheMu.Lock()
	if cached, ok := outlineCache.get(key); ok {
		renderCacheMu.Unlock()
		renderCacheHits.Add(1)
		return cached
	}
	renderCacheMu.Unlock()

	renderCacheMisses.Add(1)
	res := ParseDocumentOutline(source, doc)

	renderCacheMu.Lock()
	outlineCache.put(key, res)
	renderCacheMu.Unlock()
	return res
}

// CachedResolveRelations memoizes ResolveRelations across frames.
func CachedResolveRelations(doc *Document) []ResolvedRelation {
	if doc == nil {
		return nil
	}
	h, ln, mods := docKeyParts(doc.Source, doc)
	key := docCacheKey{hash: h, length: ln, modCount: mods}

	renderCacheMu.Lock()
	if cached, ok := relCache.get(key); ok {
		renderCacheMu.Unlock()
		renderCacheHits.Add(1)
		return cached
	}
	renderCacheMu.Unlock()

	renderCacheMisses.Add(1)
	res := ResolveRelations(doc)

	renderCacheMu.Lock()
	relCache.put(key, res)
	renderCacheMu.Unlock()
	return res
}

// CachedBuildSciGraph memoizes BuildSciGraph across frames keyed by document
// source hash, length, and module count in a thread-safe bounded LRU cache.
func CachedBuildSciGraph(doc *Document) *SciGraph {
	if doc == nil {
		return nil
	}
	h, ln, mods := docKeyParts(doc.Source, doc)
	key := docCacheKey{hash: h, length: ln, modCount: mods}

	renderCacheMu.Lock()
	if cached, ok := sciGraphCache.get(key); ok {
		renderCacheMu.Unlock()
		renderCacheHits.Add(1)
		return cached
	}
	renderCacheMu.Unlock()

	renderCacheMisses.Add(1)
	res := BuildSciGraph(doc)

	renderCacheMu.Lock()
	sciGraphCache.put(key, res)
	renderCacheMu.Unlock()
	return res
}

// CachedSVGMetrics memoizes SVG viewBox and label extraction across frames.
func CachedSVGMetrics(rawSVG string) (vbX, vbY, vbW, vbH float64, labels []svgTextLabel) {
	h := FastSourceHash("svg", rawSVG) ^ uint64(len(rawSVG))*1099511628211

	renderCacheMu.Lock()
	if cached, ok := svgMetricsCache.get(h); ok {
		renderCacheMu.Unlock()
		renderCacheHits.Add(1)
		return cached.vbX, cached.vbY, cached.vbW, cached.vbH, cached.labels
	}
	renderCacheMu.Unlock()

	renderCacheMisses.Add(1)
	vbX, vbY, vbW, vbH, labels = parseSVGMetricsAndLabels(rawSVG)

	renderCacheMu.Lock()
	svgMetricsCache.put(h, svgMetricsCacheVal{
		vbX:    vbX,
		vbY:    vbY,
		vbW:    vbW,
		vbH:    vbH,
		labels: labels,
	})
	renderCacheMu.Unlock()
	return vbX, vbY, vbW, vbH, labels
}

// CachedLatexAST memoizes ParseLatexMath results across frames.
func CachedLatexAST(src string) (MathNode, error) {
	renderCacheMu.Lock()
	if cached, ok := latexASTCache.get(src); ok {
		renderCacheMu.Unlock()
		renderCacheHits.Add(1)
		return cached.ast, cached.err
	}
	renderCacheMu.Unlock()

	renderCacheMisses.Add(1)
	ast, err := ParseLatexMath(src)

	renderCacheMu.Lock()
	latexASTCache.put(src, latexCacheVal{ast: ast, err: err})
	renderCacheMu.Unlock()
	return ast, err
}
