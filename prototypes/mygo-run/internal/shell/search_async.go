package shell

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/LLLin000/AsterLab/pluginsdk"

	"asterlab-mygo-prototype/internal/search"
)

// DefaultPluginSearchTimeout caps asynchronous Ctrl+O plugin searches (FS-2026-018 §3.1).
const DefaultPluginSearchTimeout = 1200 * time.Millisecond

// PluginSearchSnapshot holds the latest non-blocking async search result for a Shell.
type PluginSearchSnapshot struct {
	Gen     uint64
	Mode    string
	Query   string
	Loading bool
	ErrText string
	Entries []paletteEntry
}

type shellAsyncSearchState struct {
	mu      sync.Mutex
	coord   *search.AsyncSearchCoordinator
	timeout time.Duration
	lastKey string
	snap    PluginSearchSnapshot
	lastRev uint64
}

var (
	shellAsyncSearchMu    sync.Mutex
	shellAsyncSearchStore = map[*Shell]*shellAsyncSearchState{}
)

func (s *Shell) asyncSearchState() *shellAsyncSearchState {
	shellAsyncSearchMu.Lock()
	defer shellAsyncSearchMu.Unlock()
	st, ok := shellAsyncSearchStore[s]
	if !ok || st == nil {
		st = &shellAsyncSearchState{
			coord:   search.NewAsyncSearchCoordinator(),
			timeout: DefaultPluginSearchTimeout,
		}
		shellAsyncSearchStore[s] = st
	}
	return st
}

// DualSearchEntryPoints exposes both Ctrl+O Quick Switcher and Ctrl+Shift+F Global Search
// entry point specifications retained per FS-2026-018 D-018-2.
func (s *Shell) DualSearchEntryPoints() []search.EntryPointSpec {
	return search.DualSearchEntryPoints()
}

// isEntryMatchingTag evaluates a #tag SearchTerm strictly against doc tags (exact or
// nested prefix, never degrading to fuzzy title/body matching per FS-2026-018 G-018-4).
func isEntryMatchingTag(tags []string, term SearchTerm) bool {
	if term.Kind != SearchTermTag {
		return false
	}
	return search.MatchTagExactOrNested(tags, term.Value)
}

// PartitionPaletteEntriesAllMode enforces FS-2026-018 D-018-1 default quotas:
// files<=6, assets<=4, pantry<=4, animals<=3, plugins<=3, snippets<=3, external<=1.
// Returns the ordered entries with overflow jump rows ("查看全部 N 条 ↵") appended.
func PartitionPaletteEntriesAllMode(
	files, assets, animals, pantry, plugins, snippets, external []paletteEntry,
	quotas search.PartitionQuotas,
) []paletteEntry {
	slices := []struct {
		key   search.PartitionKey
		tab   string
		items []paletteEntry
	}{
		{search.PartitionFiles, "files", files},
		{search.PartitionAssets, "files", assets},
		{search.PartitionAnimals, "vivarium", animals},
		{search.PartitionPantry, "pantry", pantry},
		{search.PartitionPlugins, "", plugins},
		{search.PartitionSnippets, "", snippets},
		{search.PartitionExternal, "pantry", external},
	}

	var out []paletteEntry
	for _, spec := range slices {
		if len(spec.items) == 0 {
			continue
		}
		ps := search.ApplyPartitionQuota(spec.key, spec.tab, spec.items, quotas)
		out = append(out, ps.Items...)
		if ps.Overflow > 0 {
			targetTab := ps.TargetTab
			out = append(out, paletteEntry{
				kind:        paletteAction,
				key:         "overflow-" + string(ps.Key),
				title:       ps.OverflowLabel,
				customGroup: "",
				keepOpen:    true,
				runAct: func() {
					// Callers wire tab switching via OpenPaletteWith when available.
					_ = targetTab
				},
			})
		}
	}
	return out
}

// buildPluginPaletteEntriesNonBlocking returns cached async plugin entries immediately
// (zero UI-thread blocking) and dispatches a generation-guarded background query whenever
// (mode, rawQ, registry revision) changes. Stale callbacks whose generation no longer matches
// are dropped cleanly (FS-2026-018 G-018-2 / D-018-3).
func (s *Shell) buildPluginPaletteEntriesNonBlocking(mode, rawQ string) []paletteEntry {
	if s == nil || s.PluginRegistry == nil {
		return nil
	}
	providers := s.PluginRegistry.EnabledSearchProviders()
	if len(providers) == 0 {
		return nil
	}

	regRev := s.PluginRegistry.Revision()
	reqKey := mode + "\x00" + rawQ
	st := s.asyncSearchState()

	st.mu.Lock()
	sameReq := st.lastKey == reqKey && st.lastRev == regRev
	cached := st.snap.Entries
	st.mu.Unlock()

	if sameReq {
		return cached
	}

	// Copy providers snapshot before leaving the UI thread.
	providersCopy := make([]pluginsdk.SearchProviderEntry, len(providers))
	copy(providersCopy, providers)
	reg := s.PluginRegistry
	defaultPluginsCap := search.DefaultPartitionQuotas().Plugins

	st.mu.Lock()
	st.lastKey = reqKey
	st.lastRev = regRev
	st.snap.Mode = mode
	st.snap.Query = rawQ
	st.snap.Loading = true
	st.snap.ErrText = ""
	timeout := st.timeout
	st.mu.Unlock()

	// Capture UI context on the calling thread; never call ui.Current() from background goroutines.
	uiCtx := currentUIContext()
	if uiCtx == nil {
		uiCtx = s.hostCtx
	}

	var results []paletteEntry
	done := make(chan struct{}, 1)
	st.coord.Dispatch(context.Background(), timeout, func(ctx context.Context) error {
		results = runPluginPaletteQueries(ctx, reg, providersCopy, mode, rawQ, defaultPluginsCap)
		return ctx.Err()
	}, func(gen uint64, err error) {
		st.mu.Lock()
		st.snap = PluginSearchSnapshot{
			Gen:     gen,
			Mode:    mode,
			Query:   rawQ,
			Loading: false,
			Entries: results,
		}
		if err != nil && len(results) == 0 {
			st.snap.ErrText = err.Error()
		}
		st.mu.Unlock()
		select {
		case done <- struct{}{}:
		default:
		}
		if uiCtx != nil {
			uiCtx.Post(func() {
				s.Invalidate()
			})
		}
	})

	// Fast 10ms grace allows local in-memory plugin matchers (e.g. DOI recognition) to land
	// on the first frame with zero stale flash, while slow/hung plugins stay non-blocking.
	select {
	case <-done:
		st.mu.Lock()
		fresh := st.snap.Entries
		st.mu.Unlock()
		return fresh
	case <-time.After(10 * time.Millisecond):
	}

	// Return previously cached results only if mode matches (avoids flashing stale plugin tab rows).
	st.mu.Lock()
	sameMode := st.snap.Mode == mode
	st.mu.Unlock()
	if sameMode {
		return cached
	}
	return nil
}

// PluginSearchSnapshot returns a copy of the latest async plugin search snapshot.
func (s *Shell) PluginSearchSnapshot() PluginSearchSnapshot {
	if s == nil {
		return PluginSearchSnapshot{}
	}
	st := s.asyncSearchState()
	st.mu.Lock()
	defer st.mu.Unlock()
	cp := st.snap
	if len(st.snap.Entries) > 0 {
		cp.Entries = make([]paletteEntry, len(st.snap.Entries))
		copy(cp.Entries, st.snap.Entries)
	}
	return cp
}

// DroppedAsyncPluginSearches returns how many stale async plugin search callbacks were dropped.
func (s *Shell) DroppedAsyncPluginSearches() uint64 {
	if s == nil {
		return 0
	}
	return s.asyncSearchState().coord.DroppedCount()
}

// CancelAsyncPluginSearch cancels any pending plugin search and bumps the generation counter.
func (s *Shell) CancelAsyncPluginSearch() {
	if s == nil {
		return
	}
	st := s.asyncSearchState()
	st.coord.Cancel()
	st.mu.Lock()
	st.snap.Loading = false
	st.mu.Unlock()
}

func runPluginPaletteQueries(
	ctx context.Context,
	reg *pluginsdk.Registry,
	providers []pluginsdk.SearchProviderEntry,
	mode, rawQ string,
	defaultAllLimit int,
) []paletteEntry {
	isAllMode := mode == ""
	var out []paletteEntry
	for _, ent := range providers {
		if ctx.Err() != nil {
			break
		}
		if !isAllMode && ent.Tab.Key != mode {
			continue
		}
		limit := 30
		if isAllMode {
			limit = 12
		}
		resp, err := reg.SafeSearch(ctx, ent.ID, pluginsdk.SearchRequest{
			Query: rawQ,
			Tab:   mode,
			Limit: limit,
		})
		if err != nil {
			continue
		}

		for _, it := range resp.PriorityItems {
			out = append(out, pluginResultToPaletteEntry(ent.ID, "快速识别", it))
		}
		for _, sec := range resp.Sections {
			items := sec.Items
			capN := sec.AllLimit
			if capN <= 0 {
				capN = ent.Tab.AllModeLimit
			}
			if capN <= 0 {
				capN = defaultAllLimit
			}
			if capN <= 0 {
				capN = 3
			}
			truncated := false
			if isAllMode && len(items) > capN {
				items = items[:capN]
				truncated = true
			}
			hdr := strings.TrimSpace(sec.Title)
			if hdr == "" {
				hdr = ent.Tab.Label
			}
			for _, it := range items {
				out = append(out, pluginResultToPaletteEntry(ent.ID, hdr, it))
			}
			if truncated && sec.OverflowRow != nil {
				out = append(out, pluginResultToPaletteEntry(ent.ID, hdr, *sec.OverflowRow))
			}
		}
		for _, it := range resp.FooterItems {
			out = append(out, pluginResultToPaletteEntry(ent.ID, "在线学术检索", it))
		}
	}
	return out
}
