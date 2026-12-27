package pluginsdk

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrPermissionDenied is returned when a plugin invokes a Host capability
// it did not declare in Manifest.Permissions.
var ErrPermissionDenied = errors.New("asterplugin: permission denied")

// ThemeInfo carries minimal host appearance metadata without coupling plugins
// to AsterLab's internal theme package.
type ThemeInfo struct {
	Dark   bool   `json:"dark"`
	Preset string `json:"preset,omitempty"` // e.g. "default" | "warm" | "slate" | "dark" | "oled"
}

// RenderContext provides layout and theme context when AsterLab renders a
// plugin's native Sidebar or Settings view.
type RenderContext struct {
	Theme     ThemeInfo
	IsMobile  bool
	PaneWidth float32
}

// HealthState is an honest, zero-fake-green operational status for a plugin.
type HealthState string

const (
	HealthDormant       HealthState = "dormant"
	HealthReady         HealthState = "ready"
	HealthDegraded      HealthState = "degraded"
	HealthMissingBinary HealthState = "missing_binary"
	HealthError         HealthState = "error"
)

// HealthStatus describes a plugin's live readiness for display in Settings -> 插件.
type HealthStatus struct {
	State      HealthState `json:"state"`
	Summary    string      `json:"summary"`
	Detail     string      `json:"detail,omitempty"`
	BinaryPath string      `json:"binary_path,omitempty"`
}

// Host is the versioned capability boundary exposed by AsterLab to plugins.
// Each plugin receives a ScopedHost wrapper that enforces Manifest.Permissions.
type Host interface {
	// HostVersion returns AsterLab's SemVer version string (e.g. "0.9.0").
	HostVersion() string
	// WorkspaceKey returns the active AsterLab Vault identifier/path ("" if unpermitted or unbound).
	WorkspaceKey() string
	// ActiveTheme returns the current host theme metadata.
	ActiveTheme() ThemeInfo
	// InsertAtCursor inserts citation/text into the currently focused editable Markdown note.
	InsertAtCursor(text string) error
	// OpenExternalMarkdown opens an absolute external `.md` file (e.g. `~/.paperforge/notes/smith2025.md`)
	// inside an AsterLab editable tab without writing into the user's Vault directory.
	OpenExternalMarkdown(absPath string) error
	// CopyToWorkspaceData imports a file (e.g. cropped figure) into the active project's data/ folder
	// and returns the vault-relative destination path.
	CopyToWorkspaceData(srcPath, suggestedName string) (string, error)
	// OpenSystemPath asks the host OS to open a file path or external URL.
	OpenSystemPath(pathOrURL string) error
	// ResolveModelRole inspects the host's configured model label for a semantic role (e.g. "ocr", "translate").
	ResolveModelRole(role string) string
	// TranslateText invokes the host's configured translation model role when available.
	TranslateText(ctx context.Context, text string) (string, error)
	// OpenQuickSwitcher opens AsterLab's global Ctrl+O switcher optionally pre-selected on initialTab & initialQuery.
	OpenQuickSwitcher(initialTab, initialQuery string) error
	// OpenSettingsCategory opens AsterLab's Settings dialog directly on categoryID (e.g. "asternous", "plugins").
	OpenSettingsCategory(categoryID string) error
	// OpenPluginSidebar opens AsterLab's right drawer directly on pluginID's sidebar panel.
	OpenPluginSidebar(pluginID string) error
	// Notify displays a calm non-blocking host toast message.
	Notify(msg string)
	// EmitStateChanged tells the host shell to refresh plugin chrome (rail icons, tabs, badges).
	EmitStateChanged()
}

type scopedHost struct {
	inner    Host
	pluginID string
	perms    map[Permission]bool
	onNotify func()
}

// NewScopedHost wraps inner with least-privilege permission checks derived from manifest.
func NewScopedHost(inner Host, manifest Manifest, onStateChanged func()) Host {
	perms := make(map[Permission]bool, len(manifest.Permissions))
	for _, p := range manifest.Permissions {
		perms[p] = true
	}
	return &scopedHost{
		inner:    inner,
		pluginID: strings.TrimSpace(manifest.ID),
		perms:    perms,
		onNotify: onStateChanged,
	}
}

func (h *scopedHost) allow(p Permission) bool {
	return h != nil && h.perms[p]
}

func (h *scopedHost) denyErr(p Permission) error {
	return fmt.Errorf("%w: plugin %q lacks permission %q", ErrPermissionDenied, h.pluginID, p)
}

func (h *scopedHost) HostVersion() string {
	if h == nil || h.inner == nil {
		return ""
	}
	return h.inner.HostVersion()
}

func (h *scopedHost) WorkspaceKey() string {
	if h == nil || h.inner == nil || !h.allow(PermWorkspaceRead) {
		return ""
	}
	return h.inner.WorkspaceKey()
}

func (h *scopedHost) ActiveTheme() ThemeInfo {
	if h == nil || h.inner == nil {
		return ThemeInfo{}
	}
	return h.inner.ActiveTheme()
}

func (h *scopedHost) InsertAtCursor(text string) error {
	if !h.allow(PermEditorInsert) {
		return h.denyErr(PermEditorInsert)
	}
	if h.inner == nil {
		return errors.New("asterplugin: host unavailable")
	}
	return h.inner.InsertAtCursor(text)
}

func (h *scopedHost) OpenExternalMarkdown(absPath string) error {
	if !h.allow(PermExternalTabOpen) {
		return h.denyErr(PermExternalTabOpen)
	}
	if h.inner == nil {
		return errors.New("asterplugin: host unavailable")
	}
	return h.inner.OpenExternalMarkdown(absPath)
}

func (h *scopedHost) CopyToWorkspaceData(srcPath, suggestedName string) (string, error) {
	if !h.allow(PermWorkspaceImport) {
		return "", h.denyErr(PermWorkspaceImport)
	}
	if h.inner == nil {
		return "", errors.New("asterplugin: host unavailable")
	}
	return h.inner.CopyToWorkspaceData(srcPath, suggestedName)
}

func (h *scopedHost) OpenSystemPath(pathOrURL string) error {
	if !h.allow(PermSystemOpen) {
		return h.denyErr(PermSystemOpen)
	}
	if h.inner == nil {
		return errors.New("asterplugin: host unavailable")
	}
	return h.inner.OpenSystemPath(pathOrURL)
}

func (h *scopedHost) ResolveModelRole(role string) string {
	if h == nil || h.inner == nil || !h.allow(PermModelRoleRead) {
		return ""
	}
	return h.inner.ResolveModelRole(role)
}

func (h *scopedHost) TranslateText(ctx context.Context, text string) (string, error) {
	if !h.allow(PermModelTranslate) {
		return "", h.denyErr(PermModelTranslate)
	}
	if h.inner == nil {
		return "", errors.New("asterplugin: host unavailable")
	}
	return h.inner.TranslateText(ctx, text)
}

func (h *scopedHost) OpenQuickSwitcher(initialTab, initialQuery string) error {
	if !h.allow(PermCommandPalette) {
		return h.denyErr(PermCommandPalette)
	}
	if h.inner == nil {
		return errors.New("asterplugin: host unavailable")
	}
	return h.inner.OpenQuickSwitcher(initialTab, initialQuery)
}

func (h *scopedHost) OpenSettingsCategory(categoryID string) error {
	if !h.allow(PermSettingsNav) {
		return h.denyErr(PermSettingsNav)
	}
	if h.inner == nil {
		return errors.New("asterplugin: host unavailable")
	}
	return h.inner.OpenSettingsCategory(categoryID)
}

func (h *scopedHost) OpenPluginSidebar(pluginID string) error {
	target := strings.TrimSpace(pluginID)
	if target == "" {
		target = h.pluginID
	}
	if target != h.pluginID {
		return fmt.Errorf("%w: plugin %q may only open its own sidebar (got %q)", ErrPermissionDenied, h.pluginID, target)
	}
	if h.inner == nil {
		return errors.New("asterplugin: host unavailable")
	}
	return h.inner.OpenPluginSidebar(target)
}

func (h *scopedHost) Notify(msg string) {
	if h == nil || h.inner == nil || !h.allow(PermToast) {
		return
	}
	h.inner.Notify(msg)
}

func (h *scopedHost) EmitStateChanged() {
	if h == nil {
		return
	}
	if h.onNotify != nil {
		h.onNotify()
	}
	if h.inner != nil {
		h.inner.EmitStateChanged()
	}
}
