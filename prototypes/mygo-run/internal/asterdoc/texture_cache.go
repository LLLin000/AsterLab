package asterdoc

import (
	"bytes"
	"container/list"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/tiff"
)

const (
	// DefaultDesktopTextureBudgetBytes is the hard RAM ceiling for decoded RGBA textures on desktop (256 MB).
	DefaultDesktopTextureBudgetBytes int64 = 256 << 20
	// DefaultMobileTextureBudgetBytes is the hard RAM ceiling for decoded RGBA textures on mobile (64 MB).
	DefaultMobileTextureBudgetBytes int64 = 64 << 20
	// DefaultSVGCacheMaxEntries bounds the shared SVG LRU cache across all Views.
	DefaultSVGCacheMaxEntries = 128
)

// TextureCacheKey uniquely identifies a decoded image at a specific file version and resolution bucket.
// BucketPx ∈ {256, 512, 1024, 0} where 0 means full resolution.
type TextureCacheKey struct {
	AbsPath  string
	Size     int64
	MtimeNS  int64
	BucketPx int
}

const textureStatTTLNS = int64(time.Second)

type texturePathKey struct {
	rawPath  string
	bucketPx int
}

type textureCacheEntry struct {
	key        TextureCacheKey
	pathKey    texturePathKey
	lastStatNS int64
	img        ui.ImageSource
	byteSize   int64
	widthPx    int
	heightPx   int
	thumbPath  string
}

// TextureCache is a process-wide thread-safe byte-budgeted LRU cache for decoded images
// paired with a persistent disk thumbnail pyramid under `<baseDir>/.asterlab/cache/thumbs/`.
type TextureCache struct {
	mu        sync.Mutex
	maxBytes  int64
	usedBytes int64
	entries   map[TextureCacheKey]*list.Element
	byPath    map[texturePathKey]*list.Element
	lru       *list.List
	hits      atomic.Uint64
	misses    atomic.Uint64
}

// NewTextureCache creates a byte-budgeted LRU texture cache.
func NewTextureCache(maxBytes int64) *TextureCache {
	if maxBytes < 0 {
		maxBytes = 0
	}
	return &TextureCache{
		maxBytes: maxBytes,
		entries:  make(map[TextureCacheKey]*list.Element, 64),
		byPath:   make(map[texturePathKey]*list.Element, 64),
		lru:      list.New(),
	}
}

func defaultTextureBudget() int64 {
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		return DefaultMobileTextureBudgetBytes
	}
	return DefaultDesktopTextureBudgetBytes
}

// GlobalTextureCache is the shared process-wide texture cache for all figure/image widgets.
var GlobalTextureCache = NewTextureCache(defaultTextureBudget())

// SetMaxBytes updates the hard RAM byte budget and immediately evicts LRU entries if needed.
func (c *TextureCache) SetMaxBytes(n int64) {
	if n < 0 {
		n = 0
	}
	c.mu.Lock()
	c.maxBytes = n
	c.evictLocked()
	c.mu.Unlock()
}

// MaxBytes returns the current hard RAM budget in bytes.
func (c *TextureCache) MaxBytes() int64 {
	c.mu.Lock()
	n := c.maxBytes
	c.mu.Unlock()
	return n
}

// UsedBytes returns the sum of estimated RGBA byte sizes currently held in RAM.
func (c *TextureCache) UsedBytes() int64 {
	c.mu.Lock()
	n := c.usedBytes
	c.mu.Unlock()
	return n
}

// EntryCount returns the number of textures currently cached in RAM.
func (c *TextureCache) EntryCount() int {
	c.mu.Lock()
	n := len(c.entries)
	c.mu.Unlock()
	return n
}

// EvictAll clears every cached texture and resets UsedBytes to 0 (safe for memory warnings).
func (c *TextureCache) EvictAll() {
	c.mu.Lock()
	clear(c.entries)
	clear(c.byPath)
	c.lru.Init()
	c.usedBytes = 0
	c.mu.Unlock()
}

// InvalidatePath drops all cached resolution buckets associated with path so the next
// lookup immediately re-stats and reloads from disk.
func (c *TextureCache) InvalidatePath(path string) {
	abs := path
	if a, err := filepath.Abs(path); err == nil {
		abs = filepath.Clean(a)
	}
	c.mu.Lock()
	for _, b := range []int{0, 256, 512, 1024} {
		pk := texturePathKey{rawPath: path, bucketPx: b}
		if el, ok := c.byPath[pk]; ok {
			ent := el.Value.(*textureCacheEntry)
			delete(c.byPath, pk)
			delete(c.entries, ent.key)
			c.lru.Remove(el)
			c.usedBytes -= ent.byteSize
		}
	}
	for k, el := range c.entries {
		if k.AbsPath == abs {
			ent := el.Value.(*textureCacheEntry)
			delete(c.entries, k)
			if ent.pathKey.rawPath != "" {
				delete(c.byPath, ent.pathKey)
			}
			c.lru.Remove(el)
			c.usedBytes -= ent.byteSize
		}
	}
	if c.usedBytes < 0 {
		c.usedBytes = 0
	}
	c.mu.Unlock()
}

// Stats returns cumulative (hits, misses).
func (c *TextureCache) Stats() (hits, misses uint64) {
	return c.hits.Load(), c.misses.Load()
}

// ResetStats clears hit/miss counters without evicting entries.
func (c *TextureCache) ResetStats() {
	c.hits.Store(0)
	c.misses.Store(0)
}

func (c *TextureCache) evictLocked() {
	for c.usedBytes > c.maxBytes && c.lru.Len() > 0 {
		back := c.lru.Back()
		if back == nil {
			break
		}
		ent := back.Value.(*textureCacheEntry)
		delete(c.entries, ent.key)
		if ent.pathKey.rawPath != "" {
			if cur, ok := c.byPath[ent.pathKey]; ok && cur == back {
				delete(c.byPath, ent.pathKey)
			}
		}
		c.lru.Remove(back)
		c.usedBytes -= ent.byteSize
		if c.usedBytes < 0 {
			c.usedBytes = 0
		}
	}
}

func (c *TextureCache) get(key TextureCacheKey) (ui.ImageSource, bool) {
	c.mu.Lock()
	if el, ok := c.entries[key]; ok {
		c.lru.MoveToFront(el)
		ent := el.Value.(*textureCacheEntry)
		ent.lastStatNS = time.Now().UnixNano()
		img := ent.img
		c.mu.Unlock()
		c.hits.Add(1)
		return img, true
	}
	c.mu.Unlock()
	return nil, false
}

func (c *TextureCache) put(key TextureCacheKey, rawPath string, img ui.ImageSource, byteSize int64, w, h int, thumbPath string) {
	if img == nil {
		return
	}
	if byteSize <= 0 {
		byteSize = estimateImageSourceBytes(img)
	}
	nowNS := time.Now().UnixNano()
	pk := texturePathKey{rawPath: rawPath, bucketPx: key.BucketPx}
	c.mu.Lock()
	defer c.mu.Unlock()

	if el, ok := c.entries[key]; ok {
		old := el.Value.(*textureCacheEntry)
		c.usedBytes -= old.byteSize
		if old.pathKey.rawPath != "" && old.pathKey != pk {
			if cur, ok := c.byPath[old.pathKey]; ok && cur == el {
				delete(c.byPath, old.pathKey)
			}
		}
		old.pathKey = pk
		old.lastStatNS = nowNS
		old.img = img
		old.byteSize = byteSize
		old.widthPx = w
		old.heightPx = h
		old.thumbPath = thumbPath
		c.byPath[pk] = el
		c.usedBytes += byteSize
		c.lru.MoveToFront(el)
		c.evictLocked()
		return
	}
	// Never retain a single texture larger than the entire cache budget.
	if byteSize > c.maxBytes {
		return
	}
	for c.usedBytes+byteSize > c.maxBytes && c.lru.Len() > 0 {
		back := c.lru.Back()
		if back == nil {
			break
		}
		ent := back.Value.(*textureCacheEntry)
		delete(c.entries, ent.key)
		if ent.pathKey.rawPath != "" {
			if cur, ok := c.byPath[ent.pathKey]; ok && cur == back {
				delete(c.byPath, ent.pathKey)
			}
		}
		c.lru.Remove(back)
		c.usedBytes -= ent.byteSize
	}
	ent := &textureCacheEntry{
		key:        key,
		pathKey:    pk,
		lastStatNS: nowNS,
		img:        img,
		byteSize:   byteSize,
		widthPx:    w,
		heightPx:   h,
		thumbPath:  thumbPath,
	}
	el := c.lru.PushFront(ent)
	c.entries[key] = el
	c.byPath[pk] = el
	c.usedBytes += byteSize
}

func normalizeTextureBucket(bucketPx int) int {
	if bucketPx <= 0 {
		return 0
	}
	switch {
	case bucketPx <= 256:
		return 256
	case bucketPx <= 512:
		return 512
	default:
		return 1024
	}
}

func estimateImageSourceBytes(img ui.ImageSource) int64 {
	if img == nil {
		return 0
	}
	w, h := ui.ImageSize(img)
	if w <= 0 || h <= 0 {
		return 4096
	}
	return int64(w+0.5) * int64(h+0.5) * 4
}

func statTextureKey(path string, bucketPx int) (TextureCacheKey, error) {
	abs := path
	if a, err := filepath.Abs(path); err == nil {
		abs = a
	}
	abs = filepath.Clean(abs)
	info, err := os.Stat(abs)
	if err != nil {
		return TextureCacheKey{}, err
	}
	return TextureCacheKey{
		AbsPath:  abs,
		Size:     info.Size(),
		MtimeNS:  info.ModTime().UnixNano(),
		BucketPx: normalizeTextureBucket(bucketPx),
	}, nil
}

// ThumbnailDiskPath returns the deterministic disk pyramid thumbnail path for a file and bucket size.
func ThumbnailDiskPath(baseDir, absPath string, fileSize int64, bucketPx int) string {
	b := normalizeTextureBucket(bucketPx)
	if b <= 0 {
		return ""
	}
	root := strings.TrimSpace(baseDir)
	if root == "" {
		dir := filepath.Dir(absPath)
		if strings.EqualFold(filepath.Base(dir), "assets") {
			root = filepath.Dir(dir)
		} else {
			root = dir
		}
	}
	h := FastSourceHash("thumb", absPath)
	name := fmt.Sprintf("%016x_%d_%d.jpg", h, fileSize, b)
	return filepath.Join(root, ".asterlab", "cache", "thumbs", name)
}

// Lookup returns a cached image immediately in O(1) without disk I/O when present
// in RAM within the 1-second stat validation TTL, otherwise re-stats the file.
func (c *TextureCache) Lookup(path string, bucketPx int) (ui.ImageSource, TextureCacheKey, bool) {
	b := normalizeTextureBucket(bucketPx)
	pk := texturePathKey{rawPath: path, bucketPx: b}
	nowNS := time.Now().UnixNano()
	c.mu.Lock()
	if el, ok := c.byPath[pk]; ok {
		ent := el.Value.(*textureCacheEntry)
		if nowNS-ent.lastStatNS < textureStatTTLNS {
			c.lru.MoveToFront(el)
			img := ent.img
			key := ent.key
			c.mu.Unlock()
			c.hits.Add(1)
			return img, key, true
		}
	}
	c.mu.Unlock()

	key, err := statTextureKey(path, b)
	if err != nil {
		return nil, TextureCacheKey{}, false
	}
	img, ok := c.get(key)
	if ok {
		c.mu.Lock()
		if el, exists := c.entries[key]; exists {
			ent := el.Value.(*textureCacheEntry)
			ent.pathKey = pk
			c.byPath[pk] = el
		}
		c.mu.Unlock()
	}
	return img, key, ok
}

// Load reads and decodes the image for the requested bucketPx (using the disk thumbnail
// pyramid for bucketPx > 0 and full resolution for bucketPx == 0), caching it in RAM.
func (c *TextureCache) Load(baseDir, path string, bucketPx int) (ui.ImageSource, string) {
	key, err := statTextureKey(path, bucketPx)
	if err != nil {
		return nil, "未找到本地文件"
	}
	if img, ok := c.get(key); ok {
		return img, ""
	}
	c.misses.Add(1)

	isSVG := strings.EqualFold(filepath.Ext(key.AbsPath), ".svg")
	if key.BucketPx == 0 || isSVG {
		rawBytes, readErr := os.ReadFile(key.AbsPath)
		if readErr != nil {
			return nil, "未找到本地文件"
		}
		img, decErr := ui.DecodeImage(rawBytes)
		if decErr != nil {
			return nil, "图像解码失败"
		}
		w, h := ui.ImageSize(img)
		c.put(key, path, img, int64(w+0.5)*int64(h+0.5)*4, int(w+0.5), int(h+0.5), "")
		return img, ""
	}

	thumbPath := ThumbnailDiskPath(baseDir, key.AbsPath, key.Size, key.BucketPx)
	// 1. Fast path: existing disk thumbnail pyramid hit.
	if thumbBytes, readErr := os.ReadFile(thumbPath); readErr == nil && len(thumbBytes) > 0 {
		if img, decErr := ui.DecodeImage(thumbBytes); decErr == nil {
			w, h := ui.ImageSize(img)
			c.put(key, path, img, int64(w+0.5)*int64(h+0.5)*4, int(w+0.5), int(h+0.5), thumbPath)
			return img, ""
		}
	}

	// 2. Cold path: decode source once, downsample if larger than bucketPx, persist thumbnail JPEG.
	rawBytes, readErr := os.ReadFile(key.AbsPath)
	if readErr != nil {
		return nil, "未找到本地文件"
	}
	srcImg, _, stdErr := image.Decode(bytes.NewReader(rawBytes))
	if stdErr != nil {
		// Fall back to MyGo's decoder if format isn't handled by stdlib image.Decode.
		img, decErr := ui.DecodeImage(rawBytes)
		if decErr != nil {
			return nil, "图像解码失败"
		}
		w, h := ui.ImageSize(img)
		c.put(key, path, img, int64(w+0.5)*int64(h+0.5)*4, int(w+0.5), int(h+0.5), "")
		return img, ""
	}

	bounds := srcImg.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= key.BucketPx && srcH <= key.BucketPx {
		img, decErr := ui.DecodeImage(rawBytes)
		if decErr != nil {
			return nil, "图像解码失败"
		}
		w, h := ui.ImageSize(img)
		c.put(key, path, img, int64(w+0.5)*int64(h+0.5)*4, int(w+0.5), int(h+0.5), "")
		return img, ""
	}

	dstW, dstH := fitWithinSquare(srcW, srcH, key.BucketPx)
	thumb := downsampleBilinear(srcImg, dstW, dstH)
	var jpgBuf bytes.Buffer
	if encErr := jpeg.Encode(&jpgBuf, thumb, &jpeg.Options{Quality: 85}); encErr == nil && jpgBuf.Len() > 0 {
		jpgBytes := jpgBuf.Bytes()
		persistThumbnailAtomic(thumbPath, jpgBytes)
		if img, decErr := ui.DecodeImage(jpgBytes); decErr == nil {
			c.put(key, path, img, int64(dstW)*int64(dstH)*4, dstW, dstH, thumbPath)
			return img, ""
		}
	}

	// Fallback if JPEG encode failed.
	img, decErr := ui.DecodeImage(rawBytes)
	if decErr != nil {
		return nil, "图像解码失败"
	}
	w, h := ui.ImageSize(img)
	c.put(key, path, img, int64(w+0.5)*int64(h+0.5)*4, int(w+0.5), int(h+0.5), "")
	return img, ""
}

func fitWithinSquare(w, h, maxSide int) (int, int) {
	if w <= 0 || h <= 0 || maxSide <= 0 || (w <= maxSide && h <= maxSide) {
		return max(w, 1), max(h, 1)
	}
	if w >= h {
		return maxSide, max(1, (h*maxSide+w/2)/w)
	}
	return max(1, (w*maxSide+h/2)/h), maxSide
}

// downsampleBilinear performs a fast, zero-dependency bilinear/box downsample into an opaque NRGBA buffer.
func downsampleBilinear(src image.Image, dstW, dstH int) *image.RGBA {
	sb := src.Bounds()
	srcW, srcH := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)

	// Fast direct access path for standard in-memory RGBA/NRGBA images.
	rgbaSrc, isRGBA := src.(*image.RGBA)
	nrgbaSrc, isNRGBA := src.(*image.NRGBA)

	sample := func(x, y int) (r, g, b float64) {
		px := sb.Min.X + x
		py := sb.Min.Y + y
		if isRGBA {
			off := rgbaSrc.PixOffset(px, py)
			a := float64(rgbaSrc.Pix[off+3]) / 255.0
			if a >= 0.999 {
				return float64(rgbaSrc.Pix[off]), float64(rgbaSrc.Pix[off+1]), float64(rgbaSrc.Pix[off+2])
			}
			// Composite translucent pixels over white for JPEG thumbnails.
			bg := 255.0 * (1.0 - a)
			return float64(rgbaSrc.Pix[off]) + bg, float64(rgbaSrc.Pix[off+1]) + bg, float64(rgbaSrc.Pix[off+2]) + bg
		}
		if isNRGBA {
			off := nrgbaSrc.PixOffset(px, py)
			a := float64(nrgbaSrc.Pix[off+3]) / 255.0
			if a >= 0.999 {
				return float64(nrgbaSrc.Pix[off]), float64(nrgbaSrc.Pix[off+1]), float64(nrgbaSrc.Pix[off+2])
			}
			bg := 255.0 * (1.0 - a)
			return float64(nrgbaSrc.Pix[off])*a + bg, float64(nrgbaSrc.Pix[off+1])*a + bg, float64(nrgbaSrc.Pix[off+2])*a + bg
		}
		cr, cg, cb, ca := src.At(px, py).RGBA()
		if ca == 0xffff {
			return float64(cr >> 8), float64(cg >> 8), float64(cb >> 8)
		}
		a := float64(ca) / 65535.0
		bg := 255.0 * (1.0 - a)
		return float64(cr>>8) + bg, float64(cg>>8) + bg, float64(cb>>8) + bg
	}

	// For large downscale factors (> 2x), average a small box around the mapped center to reduce aliasing.
	boxStepX := max(1, int(scaleX*0.5))
	boxStepY := max(1, int(scaleY*0.5))
	useBox := scaleX >= 2.0 || scaleY >= 2.0

	for y := 0; y < dstH; y++ {
		sy := (float64(y)+0.5)*scaleY - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(sy)
		y1 := min(y0+1, srcH-1)
		fy := sy - float64(y0)
		if useBox {
			by0 := max(0, int(float64(y)*scaleY))
			by1 := min(srcH, max(by0+1, int(float64(y+1)*scaleY)))
			for x := 0; x < dstW; x++ {
				bx0 := max(0, int(float64(x)*scaleX))
				bx1 := min(srcW, max(bx0+1, int(float64(x+1)*scaleX)))
				var sr, sg, sbSum float64
				var cnt float64
				for py := by0; py < by1; py += boxStepY {
					for px := bx0; px < bx1; px += boxStepX {
						r, g, b := sample(px, py)
						sr += r
						sg += g
						sbSum += b
						cnt++
					}
				}
				if cnt == 0 {
					cnt = 1
				}
				dst.SetRGBA(x, y, color.RGBA{
					R: clampByte(sr / cnt),
					G: clampByte(sg / cnt),
					B: clampByte(sbSum / cnt),
					A: 255,
				})
			}
			continue
		}
		for x := 0; x < dstW; x++ {
			sx := (float64(x)+0.5)*scaleX - 0.5
			if sx < 0 {
				sx = 0
			}
			x0 := int(sx)
			x1 := min(x0+1, srcW-1)
			fx := sx - float64(x0)

			r00, g00, b00 := sample(x0, y0)
			r10, g10, b10 := sample(x1, y0)
			r01, g01, b01 := sample(x0, y1)
			r11, g11, b11 := sample(x1, y1)

			r := (r00*(1-fx)+r10*fx)*(1-fy) + (r01*(1-fx)+r11*fx)*fy
			g := (g00*(1-fx)+g10*fx)*(1-fy) + (g01*(1-fx)+g11*fx)*fy
			b := (b00*(1-fx)+b10*fx)*(1-fy) + (b01*(1-fx)+b11*fx)*fy
			dst.SetRGBA(x, y, color.RGBA{
				R: clampByte(r),
				G: clampByte(g),
				B: clampByte(b),
				A: 255,
			})
		}
	}
	return dst
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func persistThumbnailAtomic(thumbPath string, data []byte) {
	if thumbPath == "" || len(data) == 0 {
		return
	}
	dir := filepath.Dir(thumbPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp := thumbPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, thumbPath); err != nil {
		_ = os.Remove(tmp)
	}
}

// svgCacheKey avoids retaining huge raw SVG strings as map keys.
type svgCacheKey struct {
	hash uint64
	len  int
}

type svgCacheEntry struct {
	key svgCacheKey
	svg *ui.SVG
}

// SVGLRUCache is a thread-safe bounded LRU cache for parsed *ui.SVG geometry.
type SVGLRUCache struct {
	mu      sync.Mutex
	cap     int
	entries map[svgCacheKey]*list.Element
	lru     *list.List
}

// NewSVGLRUCache creates a bounded SVG LRU cache.
func NewSVGLRUCache(capacity int) *SVGLRUCache {
	if capacity <= 0 {
		capacity = DefaultSVGCacheMaxEntries
	}
	return &SVGLRUCache{
		cap:     capacity,
		entries: make(map[svgCacheKey]*list.Element, min(capacity, 64)),
		lru:     list.New(),
	}
}

// GlobalSVGCache is the shared 128-entry SVG LRU cache replacing unbounded per-View maps.
var GlobalSVGCache = NewSVGLRUCache(DefaultSVGCacheMaxEntries)

// GetOrParse looks up raw SVG in the bounded LRU cache or parses and stores it once.
func (c *SVGLRUCache) GetOrParse(raw string, parseFn func(string) (*ui.SVG, error)) (*ui.SVG, error) {
	key := svgCacheKey{
		hash: FastSourceHash("svg-obj", raw),
		len:  len(raw),
	}
	c.mu.Lock()
	if el, ok := c.entries[key]; ok {
		c.lru.MoveToFront(el)
		svg := el.Value.(*svgCacheEntry).svg
		c.mu.Unlock()
		return svg, nil
	}
	c.mu.Unlock()

	svg, err := parseFn(raw)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	if el, ok := c.entries[key]; ok {
		c.lru.MoveToFront(el)
		el.Value.(*svgCacheEntry).svg = svg
	} else {
		if c.lru.Len() >= c.cap {
			if back := c.lru.Back(); back != nil {
				old := back.Value.(*svgCacheEntry)
				delete(c.entries, old.key)
				c.lru.Remove(back)
			}
		}
		el := c.lru.PushFront(&svgCacheEntry{key: key, svg: svg})
		c.entries[key] = el
	}
	c.mu.Unlock()
	return svg, nil
}

// Len returns the current number of cached SVG objects.
func (c *SVGLRUCache) Len() int {
	c.mu.Lock()
	n := len(c.entries)
	c.mu.Unlock()
	return n
}

// EvictAll clears all cached SVG objects.
func (c *SVGLRUCache) EvictAll() {
	c.mu.Lock()
	clear(c.entries)
	c.lru.Init()
	c.mu.Unlock()
}
