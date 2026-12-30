package search

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// PartitionKey identifies a canonical section inside Ctrl+O "全部" (All) mode (FS-2026-018 D-018-1).
type PartitionKey string

const (
	PartitionFiles    PartitionKey = "files"
	PartitionAssets   PartitionKey = "assets"
	PartitionAnimals  PartitionKey = "vivarium"
	PartitionPantry   PartitionKey = "pantry"
	PartitionPlugins  PartitionKey = "plugins"
	PartitionSnippets PartitionKey = "snippets"
	PartitionExternal PartitionKey = "external"
)

// DefaultPartitionOrder follows ARCHITECTURE_AND_SPEC.md §7 and FS-2026-018 G-018-3:
// files -> assets -> animals -> pantry -> plugins -> snippets -> external lookup.
var DefaultPartitionOrder = []PartitionKey{
	PartitionFiles,
	PartitionAssets,
	PartitionAnimals,
	PartitionPantry,
	PartitionPlugins,
	PartitionSnippets,
	PartitionExternal,
}

// PartitionQuotas caps per-section result counts in Ctrl+O "全部" mode so no single
// large entity class drowns out other sections (FS-2026-018 D-018-1).
type PartitionQuotas struct {
	Files          int
	Assets         int
	Pantry         int
	Animals        int
	Plugins        int
	Snippets       int
	ExternalLookup int
}

// DefaultPartitionQuotas returns the enacted FS-2026-018 anti-flooding quotas:
// files<=6, assets<=4, pantry<=4, animals<=3, plugins<=3, snippets<=3, external<=1.
func DefaultPartitionQuotas() PartitionQuotas {
	return PartitionQuotas{
		Files:          6,
		Assets:         4,
		Pantry:         4,
		Animals:        3,
		Plugins:        3,
		Snippets:       3,
		ExternalLookup: 1,
	}
}

// LimitFor returns the maximum item count allowed for key in All mode.
func (q PartitionQuotas) LimitFor(key PartitionKey) int {
	switch key {
	case PartitionFiles:
		return q.Files
	case PartitionAssets:
		return q.Assets
	case PartitionPantry:
		return q.Pantry
	case PartitionAnimals:
		return q.Animals
	case PartitionPlugins:
		return q.Plugins
	case PartitionSnippets:
		return q.Snippets
	case PartitionExternal:
		return q.ExternalLookup
	default:
		return 0
	}
}

// PartitionSlice holds a capped partition plus overflow metadata for "查看全部 N 条 ↵".
type PartitionSlice[T any] struct {
	Key           PartitionKey
	Items         []T
	Total         int
	Overflow      int
	TargetTab     string
	OverflowLabel string
}

// ApplyPartitionQuota caps items according to quotas for key while preserving order.
func ApplyPartitionQuota[T any](key PartitionKey, targetTab string, items []T, quotas PartitionQuotas) PartitionSlice[T] {
	total := len(items)
	limit := quotas.LimitFor(key)
	if limit <= 0 || total <= limit {
		copied := make([]T, total)
		copy(copied, items)
		return PartitionSlice[T]{
			Key:       key,
			Items:     copied,
			Total:     total,
			TargetTab: targetTab,
		}
	}
	copied := make([]T, limit)
	copy(copied, items[:limit])
	return PartitionSlice[T]{
		Key:           key,
		Items:         copied,
		Total:         total,
		Overflow:      total - limit,
		TargetTab:     targetTab,
		OverflowLabel: fmt.Sprintf("查看全部 %d 条 ↵", total),
	}
}

// EntryPointMode identifies the dual search surfaces retained by FS-2026-018 D-018-2.
type EntryPointMode string

const (
	EntryQuickSwitcher  EntryPointMode = "quick_switcher"   // Ctrl+O
	EntryGlobalFullText EntryPointMode = "global_full_text" // Ctrl+Shift+F
)

// EntryPointSpec describes a user-facing search entry point.
type EntryPointSpec struct {
	Mode        EntryPointMode
	Shortcut    string
	Label       string
	Description string
}

// DualSearchEntryPoints returns the canonical dual entry points (FS-2026-018 D-018-2).
func DualSearchEntryPoints() []EntryPointSpec {
	return []EntryPointSpec{
		{
			Mode:        EntryQuickSwitcher,
			Shortcut:    "Ctrl+O",
			Label:       "快速切换",
			Description: "零语法跨实体瞬时跳转（文件/附件/试剂/动物/插件）",
		},
		{
			Mode:        EntryGlobalFullText,
			Shortcut:    "Ctrl+Shift+F",
			Label:       "全库全文搜索",
			Description: "按文档分组的多行正文命中与行号跳转",
		},
	}
}

// MatchTagExactOrNested reports whether any tag in docTags matches filterTag
// either exactly or as a nested descendant (e.g. filter "assay" matches "assay/elisa"),
// preventing #tag queries from degrading to fuzzy title/body matching (FS-2026-018 G-018-4).
func MatchTagExactOrNested(docTags []string, filterTag string) bool {
	want := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(filterTag)), "#")
	if want == "" {
		return true
	}
	wantPrefix := want + "/"
	for _, raw := range docTags {
		tag := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), "#")
		if tag == want || strings.HasPrefix(tag, wantPrefix) {
			return true
		}
	}
	return false
}

// PreserveCursorKey returns the index of prevKey inside keys if still present so
// asynchronous search arrivals never jump the user's cursor back to row 0 (FS-2026-018 D-018-3).
// Returns 0 when prevKey is empty or no longer present.
func PreserveCursorKey(keys []string, prevKey string) int {
	if len(keys) == 0 || prevKey == "" {
		return 0
	}
	for i, k := range keys {
		if k == prevKey {
			return i
		}
	}
	return 0
}

// AsyncSearchCoordinator manages generation-guarded asynchronous search dispatches.
// Every Dispatch increments the generation counter and cancels the prior request context;
// stale callbacks whose generation no longer matches are silently dropped.
type AsyncSearchCoordinator struct {
	gen     atomic.Uint64
	dropped atomic.Uint64

	mu     sync.Mutex
	cancel context.CancelFunc
}

// NewAsyncSearchCoordinator creates a new coordinator.
func NewAsyncSearchCoordinator() *AsyncSearchCoordinator {
	return &AsyncSearchCoordinator{}
}

// CurrentGen returns the latest issued request generation.
func (c *AsyncSearchCoordinator) CurrentGen() uint64 {
	if c == nil {
		return 0
	}
	return c.gen.Load()
}

// DroppedCount returns how many stale async completions have been discarded.
func (c *AsyncSearchCoordinator) DroppedCount() uint64 {
	if c == nil {
		return 0
	}
	return c.dropped.Load()
}

// IsCurrent reports whether gen is still the active generation.
func (c *AsyncSearchCoordinator) IsCurrent(gen uint64) bool {
	if c == nil {
		return false
	}
	return c.gen.Load() == gen
}

// Cancel cancels any in-flight request and advances the generation counter so
// late completions are guaranteed to be dropped.
func (c *AsyncSearchCoordinator) Cancel() {
	if c == nil {
		return
	}
	c.gen.Add(1)
	c.mu.Lock()
	cancel := c.cancel
	c.cancel = nil
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Begin starts a new generation with timeout, cancelling the previous request context.
func (c *AsyncSearchCoordinator) Begin(parent context.Context, timeout time.Duration) (gen uint64, ctx context.Context, cancel context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	var reqCtx context.Context
	var reqCancel context.CancelFunc
	if timeout > 0 {
		reqCtx, reqCancel = context.WithTimeout(parent, timeout)
	} else {
		reqCtx, reqCancel = context.WithCancel(parent)
	}

	gen = c.gen.Add(1)
	c.mu.Lock()
	prevCancel := c.cancel
	c.cancel = reqCancel
	c.mu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}
	return gen, reqCtx, func() {
		reqCancel()
		c.mu.Lock()
		if c.gen.Load() == gen {
			c.cancel = nil
		}
		c.mu.Unlock()
	}
}

// Commit invokes apply only if gen is still the active generation; otherwise it
// increments DroppedCount and returns false.
func (c *AsyncSearchCoordinator) Commit(gen uint64, apply func()) bool {
	if c == nil || c.gen.Load() != gen {
		if c != nil {
			c.dropped.Add(1)
		}
		return false
	}
	if apply != nil {
		apply()
	}
	return true
}

// Dispatch launches fn on a background goroutine under a timeout and calls onCommit
// only if no newer generation superseded this request before fn returned.
func (c *AsyncSearchCoordinator) Dispatch(parent context.Context, timeout time.Duration, fn func(ctx context.Context) error, onCommit func(gen uint64, err error)) uint64 {
	gen, ctx, done := c.Begin(parent, timeout)
	go func() {
		defer done()
		var err error
		if fn != nil {
			err = fn(ctx)
		}
		c.Commit(gen, func() {
			if onCommit != nil {
				onCommit(gen, err)
			}
		})
	}()
	return gen
}
