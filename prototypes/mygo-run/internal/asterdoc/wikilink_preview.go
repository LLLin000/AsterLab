package asterdoc

import (
	"container/list"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

const (
	WikiPreviewWidth        = float32(360)
	WikiPreviewMaxHeight    = float32(320)
	WikiPreviewBodyMaxH     = float32(240)
	WikiPreviewHeaderHeight = float32(36)
	WikiPreviewFlipMinSpace = float32(340)
	WikiPreviewAnchorGap    = float32(6)
	WikiPreviewEdgeMargin   = float32(8)

	WikiPreviewDwellDelay   = 220 * time.Millisecond
	WikiPreviewGraceDelay   = 260 * time.Millisecond
	WikiPreviewSkeletonWait = 80 * time.Millisecond

	WikiPreviewMaxBytes = 4096
	WikiPreviewCacheCap = 64
)

// WikiPreviewData carries the read-only preview payload for a [[wikilink]] hover card (FE-2026-004 §3.2).
type WikiPreviewData struct {
	Exists       bool
	Title        string
	RelPath      string
	Date         string
	Status       string
	MarkdownBody string // Limited to first 4096 bytes (or context around #heading)
	AnchorOffset int    // 0-based line index of matched #heading inside MarkdownBody; -1 for top of note
	ErrText      string
	ModTimeUnix  int64  // Optional file mtime for cache invalidation
	ContentHash  uint64 // Optional content hash for cache invalidation
}

// WikiPreviewCallbacks wires navigation & recovery actions invoked from the preview card.
type WikiPreviewCallbacks struct {
	OnOpen         func(target, heading string)
	OnOpenSplit    func(target, heading string)
	OnCreateNote   func(target string)
	OnRefreshIndex func(target, heading string)
}

// ParseWikiLinkTarget parses `[[note]]`, `[[note|alias]]`, `[[note#heading]]`, or `[[note#heading|alias]]`
// (with or without outer `[[` `]]` brackets).
func ParseWikiLinkTarget(raw string) (target, heading, alias string) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "[[")
	s = strings.TrimSuffix(s, "]]")
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", ""
	}
	if bar := strings.IndexByte(s, '|'); bar >= 0 {
		alias = strings.TrimSpace(s[bar+1:])
		s = strings.TrimSpace(s[:bar])
	}
	if hash := strings.IndexByte(s, '#'); hash >= 0 {
		heading = strings.TrimSpace(s[hash+1:])
		target = strings.TrimSpace(s[:hash])
	} else {
		target = s
	}
	return target, heading, alias
}

// ParseWikiFrontmatterMeta extracts lightweight title/date/status metadata from optional YAML frontmatter.
func ParseWikiFrontmatterMeta(fullMarkdown string) (title, date, status string) {
	norm := strings.ReplaceAll(fullMarkdown, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return "", "", ""
	}
	rest := norm[4:]
	endIdx := strings.Index(rest, "\n---")
	if endIdx < 0 {
		return "", "", ""
	}
	fm := rest[:endIdx]
	for _, ln := range strings.Split(fm, "\n") {
		colon := strings.IndexByte(ln, ':')
		if colon <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(ln[:colon]))
		v := strings.TrimSpace(ln[colon+1:])
		v = strings.Trim(v, `"'`)
		switch k {
		case "title":
			if title == "" {
				title = v
			}
		case "date":
			if date == "" {
				date = v
			}
		case "status":
			if status == "" {
				status = v
			}
		}
	}
	return title, date, status
}

func stripFrontmatter(md string) string {
	norm := strings.ReplaceAll(md, "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return norm
	}
	rest := norm[4:]
	endIdx := strings.Index(rest, "\n---")
	if endIdx < 0 {
		return norm
	}
	after := rest[endIdx+4:]
	if strings.HasPrefix(after, "\n") {
		after = after[1:]
	}
	return strings.TrimLeft(after, "\n")
}

func normalizeHeadingQuery(h string) string {
	s := strings.TrimSpace(h)
	s = strings.TrimLeft(s, "#")
	s = strings.TrimSpace(s)
	return strings.ToLower(s)
}

func parseATXHeadingLine(line string) (level int, text string, ok bool) {
	trimmed := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(trimmed, "#") {
		return 0, "", false
	}
	n := 0
	for n < len(trimmed) && n < 6 && trimmed[n] == '#' {
		n++
	}
	if n == 0 || n >= len(trimmed) || (trimmed[n] != ' ' && trimmed[n] != '\t') {
		return 0, "", false
	}
	txt := strings.TrimSpace(trimmed[n+1:])
	txt = strings.TrimRight(txt, "# \t")
	return n, strings.TrimSpace(txt), true
}

// truncateUTF8Bytes returns s truncated at a valid UTF-8 rune boundary not exceeding maxBytes.
func truncateUTF8Bytes(s string, maxBytes int) (string, bool) {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s, false
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	if cut <= 0 {
		return "", true
	}
	// Prefer breaking cleanly at the last newline within the trailing 256 bytes if available.
	if nl := strings.LastIndexByte(s[:cut], '\n'); nl > 0 && cut-nl <= 256 {
		cut = nl
	}
	return strings.TrimRight(s[:cut], " \t\n"), true
}

// ExtractWikiPreviewExcerpt produces a UTF-8 safe preview body capped at maxBytes (default 4096)
// and resolves the 0-based AnchorOffset line index when heading is non-empty.
func ExtractWikiPreviewExcerpt(fullMarkdown string, heading string, maxBytes int) (excerpt string, anchorLine int) {
	if maxBytes <= 0 {
		maxBytes = WikiPreviewMaxBytes
	}
	body := stripFrontmatter(fullMarkdown)
	if strings.TrimSpace(body) == "" {
		return "", -1
	}

	targetHeading := normalizeHeadingQuery(heading)
	if targetHeading != "" {
		lines := strings.Split(body, "\n")
		matchedIdx := -1
		for i, ln := range lines {
			if _, hText, ok := parseATXHeadingLine(ln); ok {
				normH := strings.ToLower(strings.TrimSpace(hText))
				if normH == targetHeading || strings.Contains(normH, targetHeading) {
					matchedIdx = i
					break
				}
			}
		}
		if matchedIdx >= 0 {
			// Include up to 1 context line before the matched heading if non-empty, otherwise start at heading.
			startIdx := matchedIdx
			anchorInExcerpt := 0
			if matchedIdx > 0 && strings.TrimSpace(lines[matchedIdx-1]) != "" {
				startIdx = matchedIdx - 1
				anchorInExcerpt = 1
			}
			sliced := strings.Join(lines[startIdx:], "\n")
			out, truncated := truncateUTF8Bytes(sliced, maxBytes)
			if truncated {
				out += "\n…"
			}
			return out, anchorInExcerpt
		}
	}

	out, truncated := truncateUTF8Bytes(body, maxBytes)
	if truncated {
		out += "\n…"
	}
	return out, -1
}

// --- LRU Preview Cache (64 entries, 4KB excerpts, mtime/hash auto-invalidation) ---

type wikiCacheEntry struct {
	key  string
	data WikiPreviewData
}

// WikiPreviewCache is a thread-safe LRU cache for lightweight note preview excerpts.
type WikiPreviewCache struct {
	mu    sync.Mutex
	cap   int
	items map[string]*list.Element
	order *list.List
}

// NewWikiPreviewCache constructs an LRU cache with capacity cap (defaults to WikiPreviewCacheCap=64).
func NewWikiPreviewCache(capacity int) *WikiPreviewCache {
	if capacity <= 0 {
		capacity = WikiPreviewCacheCap
	}
	return &WikiPreviewCache{
		cap:   capacity,
		items: make(map[string]*list.Element, capacity),
		order: list.New(),
	}
}

func wikiCacheKey(target, heading string) string {
	return strings.TrimSpace(target) + "#" + strings.ToLower(strings.TrimSpace(heading))
}

// Get fetches a cached entry if present and still valid for the given modTimeUnix/contentHash.
// Passing 0 for modTimeUnix or contentHash skips that respective check.
func (c *WikiPreviewCache) Get(target, heading string, modTimeUnix int64, contentHash uint64) (WikiPreviewData, bool) {
	if c == nil {
		return WikiPreviewData{}, false
	}
	key := wikiCacheKey(target, heading)
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return WikiPreviewData{}, false
	}
	ent := el.Value.(*wikiCacheEntry)
	if modTimeUnix != 0 && ent.data.ModTimeUnix != 0 && ent.data.ModTimeUnix != modTimeUnix {
		c.order.Remove(el)
		delete(c.items, key)
		return WikiPreviewData{}, false
	}
	if contentHash != 0 && ent.data.ContentHash != 0 && ent.data.ContentHash != contentHash {
		c.order.Remove(el)
		delete(c.items, key)
		return WikiPreviewData{}, false
	}
	c.order.MoveToFront(el)
	return ent.data, true
}

// Put stores a preview entry (enforcing the 4KB body ceiling) and evicts LRU entries past capacity.
func (c *WikiPreviewCache) Put(target, heading string, data WikiPreviewData) {
	if c == nil {
		return
	}
	if len(data.MarkdownBody) > WikiPreviewMaxBytes {
		trunc, _ := truncateUTF8Bytes(data.MarkdownBody, WikiPreviewMaxBytes)
		data.MarkdownBody = trunc
	}
	key := wikiCacheKey(target, heading)
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		el.Value.(*wikiCacheEntry).data = data
		c.order.MoveToFront(el)
		return
	}
	el := c.order.PushFront(&wikiCacheEntry{key: key, data: data})
	c.items[key] = el
	for c.order.Len() > c.cap {
		back := c.order.Back()
		if back == nil {
			break
		}
		ent := back.Value.(*wikiCacheEntry)
		delete(c.items, ent.key)
		c.order.Remove(back)
	}
}

// Invalidate removes all cached headings for target (e.g. after target note is saved or renamed).
func (c *WikiPreviewCache) Invalidate(target string) {
	if c == nil {
		return
	}
	prefix := strings.TrimSpace(target) + "#"
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, el := range c.items {
		if strings.HasPrefix(k, prefix) {
			c.order.Remove(el)
			delete(c.items, k)
		}
	}
}

// Clear empties the cache.
func (c *WikiPreviewCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = make(map[string]*list.Element, c.cap)
	c.order.Init()
}

// Len returns the current number of cached entries.
func (c *WikiPreviewCache) Len() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}

// --- Timing State Machine (FE-2026-004 §3.3) ---

// WikiPreviewStateKind represents the hover preview finite state machine states.
type WikiPreviewStateKind uint8

const (
	WikiPreviewIdle WikiPreviewStateKind = iota
	WikiPreviewDwelling
	WikiPreviewOpen
	WikiPreviewGrace
)

// WikiPreviewSnapshot is the immutable UI-facing snapshot exposed via WikiPreviewController.StateSig.
type WikiPreviewSnapshot struct {
	State        WikiPreviewStateKind
	Target       string
	Heading      string
	Anchor       ui.Rect
	Loading      bool
	ShowSkeleton bool
	Data         WikiPreviewData
	HoveringCard bool
}

// WikiPreviewTimer abstracts timer cancellation for deterministic unit testing and real runtime use.
type WikiPreviewTimer interface {
	Stop() bool
}

// WikiPreviewControllerOptions configures a WikiPreviewController.
type WikiPreviewControllerOptions struct {
	Cache *WikiPreviewCache
	// LoadPreview resolves preview content (fast sync lookup or vault read).
	LoadPreview func(target, heading string) (WikiPreviewData, bool)
	// LoadPreviewAsync optionally performs background cold loading and calls done(data).
	// When nil and LoadPreview is set, cold loads execute in a goroutine so UI is never blocked.
	LoadPreviewAsync func(target, heading string, done func(WikiPreviewData))
	// StatMeta optionally returns (modTimeUnix, contentHash) for live cache freshness checks.
	StatMeta func(target string) (int64, uint64)
	// PostUI marshals state mutations onto the UI thread (defaults to direct invocation when nil).
	PostUI func(fn func())
	// AfterFunc schedules delayed callbacks (defaults to time.AfterFunc).
	AfterFunc func(d time.Duration, fn func()) WikiPreviewTimer
	// IsPreviewSurface marks a controller rendered inside an existing preview card to block recursion.
	IsPreviewSurface bool
}

type stdWikiTimer struct{ t *time.Timer }

func (s stdWikiTimer) Stop() bool { return s.t.Stop() }

// WikiPreviewController orchestrates Ctrl/Cmd+Hover dwell (220ms), card-entry grace (260ms),
// skeleton display (>80ms), async cache loading, and instant Esc/typing/blur dismissal.
type WikiPreviewController struct {
	mu               sync.Mutex
	cache            *WikiPreviewCache
	loadSync         func(target, heading string) (WikiPreviewData, bool)
	loadAsync        func(target, heading string, done func(WikiPreviewData))
	statMeta         func(target string) (int64, uint64)
	postUI           func(fn func())
	afterFunc        func(d time.Duration, fn func()) WikiPreviewTimer
	isPreviewSurface bool

	gen          uint64
	state        WikiPreviewStateKind
	target       string
	heading      string
	anchor       ui.Rect
	hoveringLink bool
	hoveringCard bool
	ctrlHeld     bool
	loading      bool
	showSkeleton bool
	data         WikiPreviewData

	dwellTimer    WikiPreviewTimer
	graceTimer    WikiPreviewTimer
	skeletonTimer WikiPreviewTimer

	// StateSig is updated on every state transition so MyGo UI renders reactively.
	StateSig *ui.Signal[WikiPreviewSnapshot]
}

// NewWikiPreviewController creates a standalone hover preview controller ready for View integration.
func NewWikiPreviewController(opts WikiPreviewControllerOptions) *WikiPreviewController {
	cache := opts.Cache
	if cache == nil {
		cache = NewWikiPreviewCache(WikiPreviewCacheCap)
	}
	after := opts.AfterFunc
	if after == nil {
		after = func(d time.Duration, fn func()) WikiPreviewTimer {
			return stdWikiTimer{t: time.AfterFunc(d, fn)}
		}
	}
	post := opts.PostUI
	if post == nil {
		post = func(fn func()) { fn() }
	}
	return &WikiPreviewController{
		cache:            cache,
		loadSync:         opts.LoadPreview,
		loadAsync:        opts.LoadPreviewAsync,
		statMeta:         opts.StatMeta,
		postUI:           post,
		afterFunc:        after,
		isPreviewSurface: opts.IsPreviewSurface,
		StateSig:         ui.NewSignal(WikiPreviewSnapshot{State: WikiPreviewIdle}),
	}
}

// Snapshot returns a thread-safe copy of the controller's current state.
func (c *WikiPreviewController) Snapshot() WikiPreviewSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshotLocked()
}

func (c *WikiPreviewController) snapshotLocked() WikiPreviewSnapshot {
	return WikiPreviewSnapshot{
		State:        c.state,
		Target:       c.target,
		Heading:      c.heading,
		Anchor:       c.anchor,
		Loading:      c.loading,
		ShowSkeleton: c.showSkeleton,
		Data:         c.data,
		HoveringCard: c.hoveringCard,
	}
}

func (c *WikiPreviewController) publish(snap WikiPreviewSnapshot) {
	if c.StateSig == nil {
		return
	}
	c.postUI(func() {
		c.StateSig.Set(snap)
	})
}

func (c *WikiPreviewController) cancelTimersLocked() {
	if c.dwellTimer != nil {
		c.dwellTimer.Stop()
		c.dwellTimer = nil
	}
	if c.graceTimer != nil {
		c.graceTimer.Stop()
		c.graceTimer = nil
	}
	if c.skeletonTimer != nil {
		c.skeletonTimer.Stop()
		c.skeletonTimer = nil
	}
}

func (c *WikiPreviewController) resetToIdleLocked() WikiPreviewSnapshot {
	c.gen++
	c.cancelTimersLocked()
	c.state = WikiPreviewIdle
	c.target = ""
	c.heading = ""
	c.hoveringLink = false
	c.hoveringCard = false
	c.loading = false
	c.showSkeleton = false
	c.data = WikiPreviewData{}
	return c.snapshotLocked()
}

// OnLinkHover reports pointer hover over a [[wikilink]].
// Respects Iron Rule 9: plain hover without Ctrl/Cmd NEVER opens a preview card.
func (c *WikiPreviewController) OnLinkHover(target, heading string, anchor ui.Rect, ctrlOrCmdHeld bool) {
	if c == nil || c.isPreviewSurface {
		return
	}
	target = strings.TrimSpace(target)
	heading = strings.TrimSpace(heading)
	if target == "" {
		return
	}

	c.mu.Lock()
	c.ctrlHeld = ctrlOrCmdHeld
	c.hoveringLink = true

	if !ctrlOrCmdHeld {
		if c.state == WikiPreviewDwelling {
			snap := c.resetToIdleLocked()
			c.mu.Unlock()
			c.publish(snap)
			return
		}
		c.mu.Unlock()
		return
	}

	// Already open or in grace for this exact target+heading: cancel grace and keep open.
	if (c.state == WikiPreviewOpen || c.state == WikiPreviewGrace) && c.target == target && c.heading == heading {
		if c.graceTimer != nil {
			c.graceTimer.Stop()
			c.graceTimer = nil
		}
		c.state = WikiPreviewOpen
		c.anchor = anchor
		snap := c.snapshotLocked()
		c.mu.Unlock()
		c.publish(snap)
		return
	}

	// Already dwelling on this exact target+heading: update anchor only.
	if c.state == WikiPreviewDwelling && c.target == target && c.heading == heading {
		c.anchor = anchor
		c.mu.Unlock()
		return
	}

	// Start fresh 220ms dwell timer.
	c.gen++
	gen := c.gen
	c.cancelTimersLocked()
	c.state = WikiPreviewDwelling
	c.target = target
	c.heading = heading
	c.anchor = anchor
	c.loading = false
	c.showSkeleton = false
	c.dwellTimer = c.afterFunc(WikiPreviewDwellDelay, func() {
		c.completeDwell(gen)
	})
	snap := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(snap)
}

func (c *WikiPreviewController) completeDwell(gen uint64) {
	c.mu.Lock()
	if c.gen != gen || c.state != WikiPreviewDwelling || !c.ctrlHeld || !c.hoveringLink {
		c.mu.Unlock()
		return
	}
	c.dwellTimer = nil
	c.state = WikiPreviewOpen
	target := c.target
	heading := c.heading

	var mtime int64
	var hash uint64
	if c.statMeta != nil {
		mtime, hash = c.statMeta(target)
	}

	// Hot cache hit (< 0.1ms): populate immediately without skeleton or goroutine.
	if cached, ok := c.cache.Get(target, heading, mtime, hash); ok {
		c.data = cached
		c.loading = false
		c.showSkeleton = false
		snap := c.snapshotLocked()
		c.mu.Unlock()
		c.publish(snap)
		return
	}

	// Cold load: open card, start 80ms skeleton threshold timer, load asynchronously.
	c.loading = true
	c.showSkeleton = false
	c.data = WikiPreviewData{Title: trimWikiNoteExt(target)}
	c.skeletonTimer = c.afterFunc(WikiPreviewSkeletonWait, func() {
		c.mu.Lock()
		if c.gen != gen || !c.loading {
			c.mu.Unlock()
			return
		}
		c.showSkeleton = true
		snap := c.snapshotLocked()
		c.mu.Unlock()
		c.publish(snap)
	})
	snap := c.snapshotLocked()
	loadAsync := c.loadAsync
	loadSync := c.loadSync
	c.mu.Unlock()
	c.publish(snap)

	finishLoad := func(data WikiPreviewData) {
		if len(data.MarkdownBody) > WikiPreviewMaxBytes {
			trunc, _ := truncateUTF8Bytes(data.MarkdownBody, WikiPreviewMaxBytes)
			data.MarkdownBody = trunc
		}
		if data.ErrText == "" {
			c.cache.Put(target, heading, data)
		}
		c.mu.Lock()
		if c.gen != gen || (c.state != WikiPreviewOpen && c.state != WikiPreviewGrace) {
			c.mu.Unlock()
			return
		}
		if c.skeletonTimer != nil {
			c.skeletonTimer.Stop()
			c.skeletonTimer = nil
		}
		c.data = data
		c.loading = false
		c.showSkeleton = false
		nextSnap := c.snapshotLocked()
		c.mu.Unlock()
		c.publish(nextSnap)
	}

	if loadAsync != nil {
		loadAsync(target, heading, finishLoad)
		return
	}
	if loadSync != nil {
		go func() {
			data, ok := loadSync(target, heading)
			if !ok && data.ErrText == "" {
				data = WikiPreviewData{
					Exists:       false,
					Title:        trimWikiNoteExt(target),
					RelPath:      target,
					AnchorOffset: -1,
				}
			}
			finishLoad(data)
		}()
		return
	}
	finishLoad(WikiPreviewData{
		Exists:       false,
		Title:        trimWikiNoteExt(target),
		RelPath:      target,
		AnchorOffset: -1,
	})
}

// OnLinkLeave reports the pointer exiting the [[wikilink]] span.
func (c *WikiPreviewController) OnLinkLeave() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.hoveringLink = false
	switch c.state {
	case WikiPreviewDwelling:
		snap := c.resetToIdleLocked()
		c.mu.Unlock()
		c.publish(snap)
	case WikiPreviewOpen:
		if c.hoveringCard {
			c.mu.Unlock()
			return
		}
		c.startGraceLocked()
		c.mu.Unlock()
	default:
		c.mu.Unlock()
	}
}

// OnCardEnter reports the pointer entering the floating preview card (cancels 260ms grace timer).
// Does not republish StateSig because the rendered card content is unchanged, preserving scroll & clicks.
func (c *WikiPreviewController) OnCardEnter() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.hoveringCard = true
	if c.state == WikiPreviewGrace || c.state == WikiPreviewOpen {
		if c.graceTimer != nil {
			c.graceTimer.Stop()
			c.graceTimer = nil
		}
		c.state = WikiPreviewOpen
	}
	c.mu.Unlock()
}

// OnCardLeave reports the pointer leaving the floating preview card (starts 260ms grace timer).
func (c *WikiPreviewController) OnCardLeave() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.hoveringCard = false
	if c.state == WikiPreviewOpen && !c.hoveringLink {
		c.startGraceLocked()
	}
	c.mu.Unlock()
}

// OnModifierChange updates Ctrl/Cmd modifier key state.
// If the pointer is already inside the card, releasing Ctrl/Cmd keeps the card open for one-handed scrolling.
func (c *WikiPreviewController) OnModifierChange(ctrlOrCmdHeld bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.ctrlHeld = ctrlOrCmdHeld
	if !ctrlOrCmdHeld {
		switch c.state {
		case WikiPreviewDwelling:
			snap := c.resetToIdleLocked()
			c.mu.Unlock()
			c.publish(snap)
			return
		case WikiPreviewOpen:
			// Keep open when user moved into the card for one-handed reading; otherwise dismiss immediately.
			if !c.hoveringCard {
				snap := c.resetToIdleLocked()
				c.mu.Unlock()
				c.publish(snap)
				return
			}
		case WikiPreviewGrace:
			if !c.hoveringCard {
				snap := c.resetToIdleLocked()
				c.mu.Unlock()
				c.publish(snap)
				return
			}
		}
	}
	c.mu.Unlock()
}

func (c *WikiPreviewController) startGraceLocked() {
	if c.graceTimer != nil {
		c.graceTimer.Stop()
		c.graceTimer = nil
	}
	c.state = WikiPreviewGrace
	gen := c.gen
	c.graceTimer = c.afterFunc(WikiPreviewGraceDelay, func() {
		c.mu.Lock()
		if c.gen != gen || c.state != WikiPreviewGrace || c.hoveringCard || c.hoveringLink {
			c.mu.Unlock()
			return
		}
		snap := c.resetToIdleLocked()
		c.mu.Unlock()
		c.publish(snap)
	})
}

// Dismiss immediately closes the preview card (Esc, typing, canvas scroll, blur, or link click).
func (c *WikiPreviewController) Dismiss() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.state == WikiPreviewIdle {
		c.mu.Unlock()
		return
	}
	snap := c.resetToIdleLocked()
	c.mu.Unlock()
	c.publish(snap)
}

// OnEscape dismisses the preview card immediately (Esc unwind stack).
func (c *WikiPreviewController) OnEscape() { c.Dismiss() }

// OnEditorTyping dismisses the preview card immediately when the user resumes typing.
func (c *WikiPreviewController) OnEditorTyping() { c.Dismiss() }

// OnEditorScroll dismisses the preview card immediately when the main editor canvas scrolls.
func (c *WikiPreviewController) OnEditorScroll() { c.Dismiss() }

// OnBlur dismisses the preview card immediately when the editor window loses focus.
func (c *WikiPreviewController) OnBlur() { c.Dismiss() }

// Reload invalidates the cache entry for the currently open preview and reloads it.
func (c *WikiPreviewController) Reload() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.state != WikiPreviewOpen && c.state != WikiPreviewGrace {
		c.mu.Unlock()
		return
	}
	target, anchor := c.target, c.anchor
	c.cache.Invalidate(target)
	c.gen++
	gen := c.gen
	c.cancelTimersLocked()
	c.state = WikiPreviewDwelling
	c.ctrlHeld = true
	c.hoveringLink = true
	c.anchor = anchor
	c.mu.Unlock()
	c.completeDwell(gen)
}

// --- Viewport Four-Edge Placement (FE-2026-004 §3.1) ---

// ComputeWikiPreviewPlacement anchors the 360x320 card 6px beneath anchor by default, flipping
// above the anchor when remaining bottom space < 340px, and clamping horizontally to avoid clipping.
func ComputeWikiPreviewPlacement(anchor ui.Rect, viewport ui.Size, cardW, cardH float32) ui.Point {
	if cardW <= 0 {
		cardW = WikiPreviewWidth
	}
	if cardH <= 0 {
		cardH = WikiPreviewMaxHeight
	}
	x := anchor.X
	y := anchor.Y + anchor.H + WikiPreviewAnchorGap

	if viewport.Height > 0 {
		bottomSpace := viewport.Height - (anchor.Y + anchor.H)
		if bottomSpace < WikiPreviewFlipMinSpace {
			aboveY := anchor.Y - cardH - WikiPreviewAnchorGap
			if aboveY >= WikiPreviewEdgeMargin {
				y = aboveY
			} else if y+cardH+WikiPreviewEdgeMargin > viewport.Height {
				y = viewport.Height - cardH - WikiPreviewEdgeMargin
			}
		}
	}
	if y < WikiPreviewEdgeMargin {
		y = WikiPreviewEdgeMargin
	}
	if viewport.Width > 0 && x+cardW+WikiPreviewEdgeMargin > viewport.Width {
		x = viewport.Width - cardW - WikiPreviewEdgeMargin
	}
	if x < WikiPreviewEdgeMargin {
		x = WikiPreviewEdgeMargin
	}
	return ui.Point{X: x, Y: y}
}

// --- Obsidian-Style Card & Mobile Sheet Renderer ---

// RenderWikiPreviewCard renders the floating 360x320 Ctrl/Cmd+Hover preview card when open.
// All interactive controls call KeepFocus() so hovering, scrolling, or clicking never steals
// the editor's active caret position.
func RenderWikiPreviewCard(tok theme.Tokens, ctrl *WikiPreviewController, viewport ui.Size, cb WikiPreviewCallbacks) {
	if ctrl == nil || ctrl.StateSig == nil {
		return
	}
	ui.Dynamic(func() {
		snap := ctrl.StateSig.Get()
		if snap.State != WikiPreviewOpen && snap.State != WikiPreviewGrace {
			return
		}
		origin := ComputeWikiPreviewPlacement(snap.Anchor, viewport, WikiPreviewWidth, WikiPreviewMaxHeight)

		card := ui.Column().Key("wikilink-preview-card").Label("双链预览卡片").Style(
			motion.AnchoredPopoverTransition(),
			style.Position(style.Absolute),
			style.Left(origin.X),
			style.Top(origin.Y),
			style.Width(WikiPreviewWidth),
			style.MaxHeight(WikiPreviewMaxHeight),
			style.Radius(float32(tok.PanelRadius)),
			style.Background(tok.Surface),
			style.BorderWidth(1),
			style.BorderColor(tok.Line2),
			style.Overflow(style.Clip),
			style.Shadow(style.BoxShadow{
				X:     0,
				Y:     float32(tok.Spacing4),
				Blur:  float32(tok.Spacing16),
				Color: tok.ShadowColor.Alpha(0.22),
			}),
		)
		theme.ApplyPanelGlass(card, tok, 0.35)
		card.OnHover(func(in bool) {
			if in {
				ctrl.OnCardEnter()
			} else {
				ctrl.OnCardLeave()
			}
		})
		card.Children(func() {
			renderWikiPreviewHeader(tok, snap, ctrl, cb)
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			renderWikiPreviewBody(tok, snap, ctrl, cb)
		})
	})
}

func renderWikiPreviewHeader(tok theme.Tokens, snap WikiPreviewSnapshot, ctrl *WikiPreviewController, cb WikiPreviewCallbacks) {
	title := firstNonEmpty(strings.TrimSpace(snap.Data.Title), trimWikiNoteExt(snap.Target), snap.Target)
	var metaParts []string
	if rp := strings.TrimSpace(snap.Data.RelPath); rp != "" {
		metaParts = append(metaParts, rp)
	}
	if d := strings.TrimSpace(snap.Data.Date); d != "" {
		metaParts = append(metaParts, d)
	}
	if st := strings.TrimSpace(snap.Data.Status); st != "" {
		metaParts = append(metaParts, st)
	}
	if snap.Heading != "" {
		metaParts = append(metaParts, "#"+snap.Heading)
	}
	metaLine := strings.Join(metaParts, " · ")

	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.MinHeight(WikiPreviewHeaderHeight-float32(tok.Spacing12)),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Icon(lucide.FileText()).Style(
				style.Width(float32(tok.IconSm)),
				style.Height(float32(tok.IconSm)),
				style.TextColor(tok.TextMuted),
				style.NoShrink(true),
			)
			ui.Text(title).Style(
				style.FontSize(float32(tok.TextData)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.SingleLine(true),
				style.Ellipsis("…"),
				style.Grow(1),
				style.MinWidth(0),
			)
			if snap.Data.Exists {
				ui.ButtonBase().Key("wiki-preview-split").Label("分屏打开").Tooltip("分屏打开").KeepFocus().OnClick(func() {
					if cb.OnOpenSplit != nil {
						cb.OnOpenSplit(snap.Target, snap.Heading)
					}
					ctrl.Dismiss()
				}).Style(
					style.Width(float32(tok.Spacing24)),
					style.Height(float32(tok.Spacing24)),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
					style.NoShrink(true),
				).Children(func() {
					ui.Icon(lucide.Columns2()).Style(
						style.Width(float32(tok.IconSm)),
						style.Height(float32(tok.IconSm)),
						style.TextColor(tok.TextMuted),
					)
				})
				ui.ButtonBase().Key("wiki-preview-open").Label("打开").Tooltip("打开").KeepFocus().OnClick(func() {
					if cb.OnOpen != nil {
						cb.OnOpen(snap.Target, snap.Heading)
					}
					ctrl.Dismiss()
				}).Style(
					style.Width(float32(tok.Spacing24)),
					style.Height(float32(tok.Spacing24)),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
					style.NoShrink(true),
				).Children(func() {
					ui.Icon(lucide.ExternalLink()).Style(
						style.Width(float32(tok.IconSm)),
						style.Height(float32(tok.IconSm)),
						style.TextColor(tok.TextMuted),
					)
				})
			}
		})
		if metaLine != "" {
			ui.Text(metaLine).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.SingleLine(true),
				style.Ellipsis("…"),
			)
		}
	})
}

func renderWikiPreviewBody(tok theme.Tokens, snap WikiPreviewSnapshot, ctrl *WikiPreviewController, cb WikiPreviewCallbacks) {
	// Loading skeleton state (> 80ms cold load).
	if snap.Loading {
		if snap.ShowSkeleton {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing12)),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Box().Label("预览加载骨架").Style(
					style.Width(style.Fill),
					style.Height(float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Fill2),
				)
			})
		}
		return
	}

	// Error recovery state (deleted / permission error).
	if errTxt := strings.TrimSpace(snap.Data.ErrText); errTxt != "" {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing12)),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text(errTxt).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
			)
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
				ui.ButtonBase().Key("wiki-preview-refresh").Label("刷新索引").KeepFocus().OnClick(func() {
					if cb.OnRefreshIndex != nil {
						cb.OnRefreshIndex(snap.Target, snap.Heading)
					}
					ctrl.Reload()
				}).Style(
					style.Height(float32(tok.Spacing24)),
					style.Padding(0, float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Fill1),
					style.BorderWidth(1),
					style.BorderColor(tok.Line1),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
				).Children(func() {
					ui.Text("刷新索引").Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.Text),
						style.SingleLine(true),
					)
				})
			})
		})
		return
	}

	// Broken link state: honest empty state + one-click create & open.
	if !snap.Data.Exists {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing12)),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("笔记尚未创建").Style(
				style.FontSize(float32(tok.TextData)),
				style.TextColor(tok.TextMuted),
			)
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
				ui.ButtonBase().Key("wiki-preview-create").Label("创建并打开").KeepFocus().OnClick(func() {
					if cb.OnCreateNote != nil {
						cb.OnCreateNote(snap.Target)
					}
					ctrl.Dismiss()
				}).Style(
					style.Height(float32(tok.Spacing24)),
					style.Padding(0, float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Accent),
					style.Align(style.Center),
					style.Justify(style.Center),
				).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Icon(lucide.FilePlus()).Style(
							style.Width(float32(tok.TextMeta)),
							style.Height(float32(tok.TextMeta)),
							style.TextColor(tok.AccentText),
						)
						ui.Text("创建并打开").Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(style.Medium),
							style.TextColor(tok.AccentText),
							style.SingleLine(true),
						)
					})
				})
			})
		})
		return
	}

	// Empty note state.
	if strings.TrimSpace(snap.Data.MarkdownBody) == "" {
		ui.Box().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing12)),
		).Children(func() {
			ui.Text("空白笔记").Style(
				style.FontSize(float32(tok.TextData)),
				style.TextColor(tok.TextMuted),
			)
		})
		return
	}

	// Scrollable read-only lightweight Markdown preview body (max 240px height, no recursive wikilinks).
	ui.ScrollView().Style(
		style.Width(style.Fill),
		style.MaxHeight(WikiPreviewBodyMaxH),
	).Children(func() {
		renderWikiPreviewMarkdownLines(tok, snap.Data.MarkdownBody, snap.Data.AnchorOffset)
	})
}

func renderWikiPreviewMarkdownLines(tok theme.Tokens, body string, anchorOffset int) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	ui.Column().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		inFence := false
		for i, rawLine := range lines {
			trimmed := strings.TrimSpace(rawLine)
			if strings.HasPrefix(trimmed, "```") {
				inFence = !inFence
				continue
			}
			if trimmed == "" {
				continue
			}
			isAnchor := anchorOffset >= 0 && i == anchorOffset

			// Render lightweight <step> summary badge without leaking raw XML tags.
			if strings.HasPrefix(strings.ToLower(trimmed), "<step") {
				stepSummary := summarizeStepTagForPreview(trimmed)
				ui.Row().Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Fill1),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
					ui.Text(stepSummary).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.Text),
						style.SingleLine(true),
						style.Ellipsis("…"),
					)
				})
				continue
			}
			if strings.EqualFold(trimmed, "</step>") {
				continue
			}

			// Horizontal rule.
			if trimmed == "---" || trimmed == "***" || trimmed == "___" {
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				continue
			}

			// ATX Heading (with optional #heading anchor vertical accent highlight).
			if lvl, hText, ok := parseATXHeadingLine(rawLine); ok {
				fontSize := float32(tok.TextData)
				if lvl == 1 {
					fontSize = float32(tok.TextSection)
				} else if lvl == 2 {
					fontSize = float32(tok.TextBody)
				}
				rowStyle := []style.Attr{
					style.Width(style.Fill),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
				}
				if isAnchor {
					rowStyle = append(rowStyle,
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.AccentSoftBg),
					)
				}
				row := ui.Row().Style(rowStyle...)
				if isAnchor {
					row.Label("锚点高亮标题")
				}
				row.Children(func() {
					if isAnchor {
						ui.Box().Style(
							style.Width(3),
							style.Height(float32(tok.Spacing16)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.Accent),
							style.NoShrink(true),
						)
					}
					ui.Text(cleanInlineMarkdownForPreview(hText)).Style(
						style.FontSize(fontSize),
						style.FontWeight(style.Semibold),
						style.TextColor(tok.Text),
						style.Grow(1),
						style.MinWidth(0),
					)
				})
				continue
			}

			// Blockquote.
			if strings.HasPrefix(trimmed, ">") {
				quoteText := cleanInlineMarkdownForPreview(strings.TrimSpace(strings.TrimPrefix(trimmed, ">")))
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Box().Style(style.Width(2), style.Background(tok.Line2), style.NoShrink(true))
					ui.Text(quoteText).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.Grow(1),
						style.MinWidth(0),
					)
				})
				continue
			}

			// Bullet / task list item.
			if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
				itemText := strings.TrimSpace(trimmed[2:])
				bullet := "•"
				if strings.HasPrefix(itemText, "[x] ") || strings.HasPrefix(itemText, "[X] ") {
					bullet = "☑"
					itemText = strings.TrimSpace(itemText[4:])
				} else if strings.HasPrefix(itemText, "[ ] ") {
					bullet = "☐"
					itemText = strings.TrimSpace(itemText[4:])
				}
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text(bullet).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.NoShrink(true),
					)
					ui.Text(cleanInlineMarkdownForPreview(itemText)).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.Text),
						style.Grow(1),
						style.MinWidth(0),
					)
				})
				continue
			}

			// Code line inside fence vs regular prose line.
			fg := tok.Text
			if inFence {
				fg = tok.TextMuted
			}
			ui.Text(cleanInlineMarkdownForPreview(trimmed)).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(fg),
			)
		}
	})
}

func summarizeStepTagForPreview(openTagLine string) string {
	// Extract title="..." or duration="..." cleanly without exposing raw tag syntax.
	extractAttr := func(attr string) string {
		needle := attr + `="`
		idx := strings.Index(openTagLine, needle)
		if idx < 0 {
			return ""
		}
		rest := openTagLine[idx+len(needle):]
		end := strings.IndexByte(rest, '"')
		if end < 0 {
			return ""
		}
		return strings.TrimSpace(rest[:end])
	}
	title := extractAttr("title")
	dur := extractAttr("duration")
	if title == "" {
		title = "实验步骤"
	}
	if dur != "" {
		return title + " · " + dur
	}
	return title
}

// cleanInlineMarkdownForPreview strips raw markdown markers (**, ==, [[note|alias]], [text](url))
// so preview cards stay clean, legible, and strictly non-recursive.
func cleanInlineMarkdownForPreview(s string) string {
	// Replace [[target|alias]] -> alias, [[target#h]] -> target.
	s = reCtxMenuWikiLink.ReplaceAllStringFunc(s, func(m string) string {
		t, _, a := ParseWikiLinkTarget(m)
		if a != "" {
			return a
		}
		return trimWikiNoteExt(t)
	})
	// Replace [label](url) -> label.
	s = reCtxMenuMDLink.ReplaceAllString(s, "$1")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "==", "")
	return s
}

// RenderWikiPreviewMobileSheet renders the mobile half-screen preview sheet triggered from the
// long-press Action Sheet's "预览内容" action (FE-2026-004 §2).
func RenderWikiPreviewMobileSheet(tok theme.Tokens, open *ui.Signal[bool], target, heading string, data WikiPreviewData, cb WikiPreviewCallbacks) {
	if open == nil {
		return
	}
	snap := WikiPreviewSnapshot{
		State:   WikiPreviewOpen,
		Target:  target,
		Heading: heading,
		Data:    data,
	}
	stubCtrl := NewWikiPreviewController(WikiPreviewControllerOptions{IsPreviewSurface: true})
	craft.MobileSheet(tok.Tokens, open, craft.MobileSheetOptions{Label: "双链预览"}, func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing4), 0, float32(tok.Spacing12), 0),
			style.Gap(float32(tok.Spacing4)),
		).Children(func() {
			wrappedCB := WikiPreviewCallbacks{
				OnOpen: func(t, h string) {
					open.Set(false)
					if cb.OnOpen != nil {
						cb.OnOpen(t, h)
					}
				},
				OnOpenSplit: func(t, h string) {
					open.Set(false)
					if cb.OnOpenSplit != nil {
						cb.OnOpenSplit(t, h)
					}
				},
				OnCreateNote: func(t string) {
					open.Set(false)
					if cb.OnCreateNote != nil {
						cb.OnCreateNote(t)
					}
				},
				OnRefreshIndex: cb.OnRefreshIndex,
			}
			renderWikiPreviewHeader(tok, snap, stubCtrl, wrappedCB)
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			renderWikiPreviewBody(tok, snap, stubCtrl, wrappedCB)
		})
	})
}
