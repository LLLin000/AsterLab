package pluginsdk

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	ErrPluginNotFound  = errors.New("asterplugin: plugin not found")
	ErrPluginDisabled  = errors.New("asterplugin: plugin disabled")
	ErrDuplicatePlugin = errors.New("asterplugin: duplicate plugin id")
	ErrSchemeConflict  = errors.New("asterplugin: uri scheme conflict")
	ErrSearchConflict  = errors.New("asterplugin: search tab conflict")
)

type registeredPlugin struct {
	plugin   Plugin
	manifest Manifest
	host     Host
}

// SidebarProviderEntry binds a registered plugin's ID/Manifest with its SidebarProvider.
type SidebarProviderEntry struct {
	ID       string
	Manifest Manifest
	Provider SidebarProvider
}

// SearchProviderEntry binds a registered plugin's ID/Manifest with its SearchProvider.
type SearchProviderEntry struct {
	ID       string
	Manifest Manifest
	Tab      SearchTabSpec
	Provider SearchProvider
}

// PluginCommandEntry binds a registered plugin's ID with a contributed CommandAction.
type PluginCommandEntry struct {
	PluginID   string
	PluginName string
	Command    CommandAction
}

// Registry manages AsterLab's loaded plugins with manifest validation, collision
// prevention, least-privilege host scoping, panic isolation, and clean shutdown.
type Registry struct {
	mu          sync.RWMutex
	host        Host
	order       []string
	byID        map[string]*registeredPlugin
	byScheme    map[string]string // lowercase scheme -> plugin ID
	bySearchTab map[string]string // search tab key -> plugin ID
	listeners   map[uint64]func()
	nextListen  uint64
	revision    atomic.Uint64
}

// NewRegistry constructs a Registry attached to host.
func NewRegistry(host Host) *Registry {
	return &Registry{
		host:        host,
		byID:        make(map[string]*registeredPlugin),
		byScheme:    make(map[string]string),
		bySearchTab: make(map[string]string),
		listeners:   make(map[uint64]func()),
	}
}

// Revision returns a monotonically increasing counter bumped whenever plugins
// are registered, enabled/disabled, or emit state changes.
func (r *Registry) Revision() uint64 {
	if r == nil {
		return 0
	}
	return r.revision.Load()
}

// OnChange subscribes fn to registry membership/enablement/state updates.
func (r *Registry) OnChange(fn func()) func() {
	if r == nil || fn == nil {
		return func() {}
	}
	r.mu.Lock()
	r.nextListen++
	id := r.nextListen
	r.listeners[id] = fn
	r.mu.Unlock()
	return func() {
		r.mu.Lock()
		delete(r.listeners, id)
		r.mu.Unlock()
	}
}

func (r *Registry) notifyChanged() {
	if r == nil {
		return
	}
	r.revision.Add(1)
	r.mu.RLock()
	cbs := make([]func(), 0, len(r.listeners))
	for _, fn := range r.listeners {
		cbs = append(cbs, fn)
	}
	r.mu.RUnlock()
	for _, fn := range cbs {
		func() {
			defer func() { _ = recover() }()
			fn()
		}()
	}
}

// Register validates p.Manifest(), checks for ID/URI-scheme/search-tab collisions,
// attaches a permission-scoped Host, and calls p.Init inside panic recovery.
func (r *Registry) Register(p Plugin) error {
	if r == nil {
		return errors.New("asterplugin: nil registry")
	}
	if p == nil {
		return errors.New("asterplugin: nil plugin")
	}
	m := p.Manifest()
	if err := ValidateManifest(m); err != nil {
		return err
	}
	id := strings.TrimSpace(m.ID)

	r.mu.Lock()
	if _, exists := r.byID[id]; exists {
		r.mu.Unlock()
		return fmt.Errorf("%w: %q", ErrDuplicatePlugin, id)
	}
	for _, rawScheme := range m.Contributions.URISchemes {
		scheme := strings.ToLower(strings.TrimSpace(rawScheme))
		if owner, taken := r.byScheme[scheme]; taken {
			r.mu.Unlock()
			return fmt.Errorf("%w: scheme %q already owned by %q", ErrSchemeConflict, scheme, owner)
		}
	}
	searchTabKey := ""
	if m.Contributions.Search != nil {
		searchTabKey = strings.TrimSpace(m.Contributions.Search.TabKey)
		if owner, taken := r.bySearchTab[searchTabKey]; taken {
			r.mu.Unlock()
			return fmt.Errorf("%w: tab %q already owned by %q", ErrSearchConflict, searchTabKey, owner)
		}
	}
	scoped := NewScopedHost(r.host, m, r.notifyChanged)
	r.mu.Unlock()

	if err := safeCall(func() error { return p.Init(scoped) }); err != nil {
		return fmt.Errorf("asterplugin: init %q: %w", id, err)
	}

	r.mu.Lock()
	if _, exists := r.byID[id]; exists {
		r.mu.Unlock()
		return fmt.Errorf("%w: %q", ErrDuplicatePlugin, id)
	}
	r.byID[id] = &registeredPlugin{
		plugin:   p,
		manifest: m,
		host:     scoped,
	}
	r.order = append(r.order, id)
	for _, rawScheme := range m.Contributions.URISchemes {
		r.byScheme[strings.ToLower(strings.TrimSpace(rawScheme))] = id
	}
	if searchTabKey != "" {
		r.bySearchTab[searchTabKey] = id
	}
	r.mu.Unlock()

	r.notifyChanged()
	return nil
}

// Plugins returns all registered plugins in deterministic registration order.
func (r *Registry) Plugins() []Plugin {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Plugin, 0, len(r.order))
	for _, id := range r.order {
		if rp := r.byID[id]; rp != nil {
			out = append(out, rp.plugin)
		}
	}
	return out
}

// Get returns the plugin registered under id.
func (r *Registry) Get(id string) (Plugin, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	rp := r.byID[strings.TrimSpace(id)]
	if rp == nil {
		return nil, false
	}
	return rp.plugin, true
}

// SetEnabled enables or disables plugin id safely and notifies host listeners.
func (r *Registry) SetEnabled(id string, enabled bool) error {
	p, ok := r.Get(id)
	if !ok {
		return fmt.Errorf("%w: %q", ErrPluginNotFound, id)
	}
	if err := safeCall(func() error { return p.SetEnabled(enabled) }); err != nil {
		return err
	}
	r.notifyChanged()
	return nil
}

// EnabledSidebarProviders returns enabled plugins implementing SidebarProvider.
// Returns nil/empty when all plugins are dormant so the right rail stays uncluttered.
func (r *Registry) EnabledSidebarProviders() []SidebarProviderEntry {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []SidebarProviderEntry
	for _, id := range r.order {
		rp := r.byID[id]
		if rp == nil || !safeEnabled(rp.plugin) {
			continue
		}
		if sp, ok := rp.plugin.(SidebarProvider); ok {
			out = append(out, SidebarProviderEntry{
				ID:       id,
				Manifest: rp.manifest,
				Provider: sp,
			})
		}
	}
	return out
}

// EnabledSearchProviders returns enabled plugins implementing SearchProvider.
func (r *Registry) EnabledSearchProviders() []SearchProviderEntry {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []SearchProviderEntry
	for _, id := range r.order {
		rp := r.byID[id]
		if rp == nil || !safeEnabled(rp.plugin) {
			continue
		}
		if sp, ok := rp.plugin.(SearchProvider); ok {
			tab := sp.SearchTab()
			if tab.Key == "" && rp.manifest.Contributions.Search != nil {
				tab.Key = rp.manifest.Contributions.Search.TabKey
			}
			if tab.Label == "" && rp.manifest.Contributions.Search != nil {
				tab.Label = rp.manifest.Contributions.Search.TabLabel
			}
			if tab.AllModeLimit <= 0 {
				if rp.manifest.Contributions.Search != nil && rp.manifest.Contributions.Search.AllModeLimit > 0 {
					tab.AllModeLimit = rp.manifest.Contributions.Search.AllModeLimit
				} else {
					tab.AllModeLimit = 3
				}
			}
			out = append(out, SearchProviderEntry{
				ID:       id,
				Manifest: rp.manifest,
				Tab:      tab,
				Provider: sp,
			})
		}
	}
	return out
}

// EnabledCommands returns commands contributed by currently enabled plugins.
func (r *Registry) EnabledCommands() []PluginCommandEntry {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []PluginCommandEntry
	for _, id := range r.order {
		rp := r.byID[id]
		if rp == nil || !safeEnabled(rp.plugin) {
			continue
		}
		cp, ok := rp.plugin.(CommandProvider)
		if !ok {
			continue
		}
		var cmds []CommandAction
		_ = safeCall(func() error {
			cmds = cp.Commands()
			return nil
		})
		for _, c := range cmds {
			out = append(out, PluginCommandEntry{
				PluginID:   id,
				PluginName: rp.manifest.Name,
				Command:    c,
			})
		}
	}
	return out
}

// SafeRenderSidebar renders plugin id's sidebar inside panic recovery.
func (r *Registry) SafeRenderSidebar(id string, ctx RenderContext) error {
	p, ok := r.Get(id)
	if !ok {
		return fmt.Errorf("%w: %q", ErrPluginNotFound, id)
	}
	if !safeEnabled(p) {
		return fmt.Errorf("%w: %q", ErrPluginDisabled, id)
	}
	sp, ok := p.(SidebarProvider)
	if !ok {
		return fmt.Errorf("asterplugin: %q does not implement SidebarProvider", id)
	}
	return safeCall(func() error {
		sp.RenderSidebar(ctx)
		return nil
	})
}

// SafeRenderSettings renders plugin id's settings panel inside panic recovery.
func (r *Registry) SafeRenderSettings(id string, ctx RenderContext, onChanged func()) error {
	p, ok := r.Get(id)
	if !ok {
		return fmt.Errorf("%w: %q", ErrPluginNotFound, id)
	}
	sp, ok := p.(SettingsProvider)
	if !ok {
		return nil
	}
	wrapped := func() {
		r.notifyChanged()
		if onChanged != nil {
			onChanged()
		}
	}
	return safeCall(func() error {
		sp.RenderSettings(ctx, wrapped)
		return nil
	})
}

// SafeSearch invokes Search on an enabled SearchProvider inside panic recovery.
func (r *Registry) SafeSearch(ctx context.Context, id string, req SearchRequest) (SearchResponse, error) {
	p, ok := r.Get(id)
	if !ok {
		return SearchResponse{}, fmt.Errorf("%w: %q", ErrPluginNotFound, id)
	}
	if !safeEnabled(p) {
		return SearchResponse{}, nil
	}
	sp, ok := p.(SearchProvider)
	if !ok {
		return SearchResponse{}, nil
	}
	var resp SearchResponse
	err := safeCall(func() error {
		var serr error
		resp, serr = sp.Search(ctx, req)
		return serr
	})
	return resp, err
}

// CanHandleURI reports whether an enabled plugin owns rawURI's scheme.
func (r *Registry) CanHandleURI(rawURI string) bool {
	if r == nil {
		return false
	}
	scheme := extractURIScheme(rawURI)
	if scheme == "" {
		return false
	}
	r.mu.RLock()
	ownerID, ok := r.byScheme[scheme]
	var rp *registeredPlugin
	if ok {
		rp = r.byID[ownerID]
	}
	r.mu.RUnlock()
	if rp == nil || !safeEnabled(rp.plugin) {
		return false
	}
	_, implements := rp.plugin.(URIHandler)
	return implements
}

// SafeHandleURI dispatches rawURI to the owning enabled plugin inside panic recovery.
func (r *Registry) SafeHandleURI(ctx context.Context, rawURI string) (bool, error) {
	if r == nil {
		return false, nil
	}
	scheme := extractURIScheme(rawURI)
	if scheme == "" {
		return false, nil
	}
	r.mu.RLock()
	ownerID, ok := r.byScheme[scheme]
	var rp *registeredPlugin
	if ok {
		rp = r.byID[ownerID]
	}
	r.mu.RUnlock()
	if rp == nil {
		return false, nil
	}
	if !safeEnabled(rp.plugin) {
		return false, fmt.Errorf("%w: %q (for %s://)", ErrPluginDisabled, ownerID, scheme)
	}
	handler, ok := rp.plugin.(URIHandler)
	if !ok {
		return false, nil
	}
	var handled bool
	err := safeCall(func() error {
		var herr error
		handled, herr = handler.HandleURI(ctx, rawURI)
		return herr
	})
	return handled, err
}

// SafeHealth returns plugin id's HealthStatus, recovering from panics cleanly.
func (r *Registry) SafeHealth(ctx context.Context, id string) HealthStatus {
	p, ok := r.Get(id)
	if !ok {
		return HealthStatus{State: HealthError, Summary: "未注册插件"}
	}
	var out HealthStatus
	if err := safeCall(func() error {
		out = p.Health(ctx)
		return nil
	}); err != nil {
		return HealthStatus{State: HealthError, Summary: "健康检查异常", Detail: err.Error()}
	}
	return out
}

// NotifyThemeChanged broadcasts host theme updates to all enabled ThemeObserver plugins.
func (r *Registry) NotifyThemeChanged(info ThemeInfo) {
	if r == nil {
		return
	}
	r.mu.RLock()
	var targets []ThemeObserver
	for _, id := range r.order {
		rp := r.byID[id]
		if rp == nil || !safeEnabled(rp.plugin) {
			continue
		}
		if obs, ok := rp.plugin.(ThemeObserver); ok {
			targets = append(targets, obs)
		}
	}
	r.mu.RUnlock()
	for _, obs := range targets {
		_ = safeCall(func() error {
			obs.OnThemeChanged(info)
			return nil
		})
	}
}

// NotifyWorkspaceChanged broadcasts active Vault switches to all enabled WorkspaceObserver plugins.
func (r *Registry) NotifyWorkspaceChanged(workspaceKey string) {
	if r == nil {
		return
	}
	r.mu.RLock()
	var targets []WorkspaceObserver
	for _, id := range r.order {
		rp := r.byID[id]
		if rp == nil || !safeEnabled(rp.plugin) {
			continue
		}
		if obs, ok := rp.plugin.(WorkspaceObserver); ok {
			targets = append(targets, obs)
		}
	}
	r.mu.RUnlock()
	for _, obs := range targets {
		_ = safeCall(func() error {
			obs.OnWorkspaceChanged(workspaceKey)
			return nil
		})
	}
}

// SafeReadResource dispatches a read-only plugin URI request to the owning ResourceReader
// inside panic recovery. matched is true whenever a registered plugin owns rawURI's scheme
// (even if currently disabled, in which case ErrPluginDisabled is returned).
func (r *Registry) SafeReadResource(ctx context.Context, rawURI string) (content string, matched bool, err error) {
	if r == nil {
		return "", false, nil
	}
	scheme := extractURIScheme(rawURI)
	if scheme == "" {
		return "", false, nil
	}
	r.mu.RLock()
	ownerID, ok := r.byScheme[scheme]
	var rp *registeredPlugin
	if ok {
		rp = r.byID[ownerID]
	}
	r.mu.RUnlock()
	if rp == nil {
		return "", false, nil
	}
	if !safeEnabled(rp.plugin) {
		return "", true, fmt.Errorf("%w: %q (for %s://)", ErrPluginDisabled, ownerID, scheme)
	}
	reader, ok := rp.plugin.(ResourceReader)
	if !ok {
		return "", false, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	err = safeCall(func() error {
		var rerr error
		content, rerr = reader.ReadResource(ctx, rawURI)
		return rerr
	})
	return content, true, err
}

// SafeQueryReferences collects URI-backed `@` mention candidates from all enabled
// ReferenceProvider plugins inside panic recovery.
func (r *Registry) SafeQueryReferences(ctx context.Context, scope, query string, limit int) []ReferenceItem {
	if r == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	r.mu.RLock()
	var targets []ReferenceProvider
	for _, id := range r.order {
		rp := r.byID[id]
		if rp == nil || !safeEnabled(rp.plugin) {
			continue
		}
		if prov, ok := rp.plugin.(ReferenceProvider); ok {
			targets = append(targets, prov)
		}
	}
	r.mu.RUnlock()
	if len(targets) == 0 {
		return nil
	}
	var out []ReferenceItem
	seen := make(map[string]bool)
	for _, prov := range targets {
		var items []ReferenceItem
		_ = safeCall(func() error {
			items = prov.QueryReferences(ctx, scope, query, limit)
			return nil
		})
		for _, it := range items {
			if strings.TrimSpace(it.Label) == "" || strings.TrimSpace(it.URI) == "" {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(it.URI))
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, it)
			if limit > 0 && len(out) >= limit {
				return out
			}
		}
	}
	return out
}

// CloseAll gracefully shuts down every registered plugin (reverse registration order).
func (r *Registry) CloseAll() error {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	list := make([]Plugin, 0, len(r.order))
	for i := len(r.order) - 1; i >= 0; i-- {
		if rp := r.byID[r.order[i]]; rp != nil {
			list = append(list, rp.plugin)
		}
	}
	r.mu.RUnlock()
	var errs []error
	for _, p := range list {
		if err := safeCall(func() error { return p.Close() }); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func safeEnabled(p Plugin) (enabled bool) {
	if p == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			enabled = false
		}
	}()
	return p.Enabled()
}

func safeCall(fn func() error) (err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("plugin panic recovered: %v", rec)
		}
	}()
	return fn()
}

func extractURIScheme(rawURI string) string {
	trimmed := strings.TrimSpace(rawURI)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(u.Scheme))
}
