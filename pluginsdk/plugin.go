package pluginsdk

import (
	"context"

	"github.com/egoist/mygo/ui"
)

// Plugin is the core lifecycle contract every AsterLab plugin implements.
// Plugins MUST stay dormant (zero goroutines, zero subprocesses) when Enabled() is false.
type Plugin interface {
	Manifest() Manifest
	Init(host Host) error
	Enabled() bool
	SetEnabled(enabled bool) error
	Health(ctx context.Context) HealthStatus
	Close() error
}

// SidebarProvider is an optional capability for plugins that contribute a right-rail
// icon button and right-drawer workbench panel when enabled.
type SidebarProvider interface {
	SidebarIcon() *ui.SVG
	SidebarTitle() string
	RenderSidebar(ctx RenderContext)
}

// SettingsProvider is an optional capability for plugins that render custom
// settings controls inside AsterLab's Settings -> 插件 category.
type SettingsProvider interface {
	RenderSettings(ctx RenderContext, onChanged func())
}

// SearchTabSpec configures how a SearchProvider appears in Ctrl+O Quick Switcher.
type SearchTabSpec struct {
	Key          string // e.g. "papers"
	Label        string // e.g. "文献"
	Placeholder  string
	Icon         *ui.SVG
	AllModeLimit int // max items per primary section in `全部` tab (defaults to 3)
}

// SearchRequest carries the active Ctrl+O query and partition scope.
type SearchRequest struct {
	Query string
	Tab   string // "" for `全部`, or the provider's SearchTabSpec.Key
	Limit int
}

// SearchResultItem represents one actionable row returned by a plugin in Ctrl+O.
type SearchResultItem struct {
	ID         string
	Title      string
	Subtitle   string
	Badge      string // concise Chinese badge e.g. "文献" | "批注" | "正文" | "DOI"
	Icon       *ui.SVG
	Keywords   string
	KeepOpen   bool // true to keep Ctrl+O open after OnActivate (e.g. switching to plugin's dedicated tab)
	OnActivate func(split bool)
}

// SearchSection groups related hits (e.g. "文献", "正文与批注片段") under one partition header.
type SearchSection struct {
	ID          string
	Title       string
	AllLimit    int // 0 => fall back to SearchTabSpec.AllModeLimit (default 3)
	TotalCount  int // optional total before capping (used for "查看全部 N 条")
	Items       []SearchResultItem
	OverflowRow *SearchResultItem // optional row appended when capped in `全部` tab
}

// SearchResponse is the partitioned output returned by a SearchProvider.
type SearchResponse struct {
	PriorityItems []SearchResultItem // e.g. detected DOI fast-capture action
	Sections      []SearchSection
	FooterItems   []SearchResultItem // e.g. online academic lookup fallback
}

// SearchProvider is an optional capability for plugins contributing zero-syntax
// partitioned results into AsterLab's global Ctrl+O Quick Switcher.
type SearchProvider interface {
	SearchTab() SearchTabSpec
	Search(ctx context.Context, req SearchRequest) (SearchResponse, error)
}

// CommandAction is an actionable command surfaced in AsterLab's Ctrl+P Command Palette.
type CommandAction struct {
	ID       string
	Title    string
	Subtitle string
	Shortcut string
	Icon     *ui.SVG
	OnRun    func()
}

// CommandProvider is an optional capability for plugins contributing commands to Ctrl+P.
type CommandProvider interface {
	Commands() []CommandAction
}

// URIHandler is an optional capability for plugins handling custom URI schemes
// declared in Manifest.Contributions.URISchemes (e.g. `paper://...`).
type URIHandler interface {
	HandleURI(ctx context.Context, rawURI string) (bool, error)
}

// ThemeObserver is an optional capability for plugins that react to live host theme changes.
type ThemeObserver interface {
	OnThemeChanged(info ThemeInfo)
}

// WorkspaceObserver is an optional capability for plugins that maintain per-workspace
// view bookmarks (e.g. pinned literature collections) and react to Vault switches.
type WorkspaceObserver interface {
	OnWorkspaceChanged(workspaceKey string)
}

// ResourceReader is an optional capability for plugins that expose structured read-only
// data for their declared URI schemes to AsterLab's AI Harness (`read("<scheme>://...")`).
// Plugins MUST return ErrPluginDisabled and spawn zero processes when disabled.
type ResourceReader interface {
	ReadResource(ctx context.Context, rawURI string) (string, error)
}

// ReferenceItem describes one URI-backed candidate contributed to AsterNous's `@` picker.
type ReferenceItem struct {
	Kind     string // e.g. "paper"
	Label    string
	Subtitle string
	URI      string // canonical read URI (e.g. "paper://doc/smith2025gel")
}

// ReferenceProvider is an optional capability for plugins contributing URI-backed
// reference candidates into AsterNous's `@` mention picker when enabled.
type ReferenceProvider interface {
	QueryReferences(ctx context.Context, scope, query string, limit int) []ReferenceItem
}
