package pluginsdk

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// ProtocolVersion is the current AsterPlugin wire & SDK protocol version (SemVer MAJOR.MINOR).
// Minor bumps remain backwards-compatible; major bumps indicate breaking contract changes.
const (
	ProtocolVersion = "1.0"
	ProtocolMajor   = 1
)

// PluginCategory classifies plugins in AsterLab Settings and future marketplace browsing.
type PluginCategory string

const (
	CategoryLiterature PluginCategory = "literature"
	CategoryAnalysis   PluginCategory = "analysis"
	CategoryInstrument PluginCategory = "instrument"
	CategoryPublishing PluginCategory = "publishing"
	CategoryWorkflow   PluginCategory = "workflow"
	CategoryUtility    PluginCategory = "utility"
)

// RuntimeKind declares how AsterLab hosts and communicates with a plugin.
type RuntimeKind string

const (
	// RuntimeNativeGo runs in-process as a compiled Go module implementing pluginsdk.Plugin.
	RuntimeNativeGo RuntimeKind = "native_go"
	// RuntimeStdioRPC runs an external sidecar executable speaking newline-delimited JSON-RPC 2.0 over stdio.
	RuntimeStdioRPC RuntimeKind = "stdio_rpc"
	// RuntimeAsterLink connects to a companion desktop app via the AsterLink v1 local IPC protocol.
	RuntimeAsterLink RuntimeKind = "asterlink"
)

// Permission is an explicit least-privilege capability declared in plugin.json
// and enforced at runtime by ScopedHost.
type Permission string

const (
	PermWorkspaceRead    Permission = "workspace:read"
	PermEditorInsert     Permission = "editor:insert"
	PermExternalTabOpen  Permission = "tab:open_external_md"
	PermWorkspaceImport  Permission = "workspace:import_data"
	PermSystemOpen       Permission = "system:open"
	PermModelRoleRead    Permission = "model:read_role"
	PermModelTranslate   Permission = "model:translate"
	PermSearchContribute Permission = "search:contribute"
	PermCommandPalette   Permission = "command:palette"
	PermURIScheme        Permission = "uri:scheme"
	PermToast            Permission = "ui:toast"
	PermSubprocess       Permission = "runtime:subprocess"
	PermSettingsNav      Permission = "settings:navigate"
)

var validPermissions = map[Permission]bool{
	PermWorkspaceRead:    true,
	PermEditorInsert:     true,
	PermExternalTabOpen:  true,
	PermWorkspaceImport:  true,
	PermSystemOpen:       true,
	PermModelRoleRead:    true,
	PermModelTranslate:   true,
	PermSearchContribute: true,
	PermCommandPalette:   true,
	PermURIScheme:        true,
	PermToast:            true,
	PermSubprocess:       true,
	PermSettingsNav:      true,
}

var validCategories = map[PluginCategory]bool{
	CategoryLiterature: true,
	CategoryAnalysis:   true,
	CategoryInstrument: true,
	CategoryPublishing: true,
	CategoryWorkflow:   true,
	CategoryUtility:    true,
}

var validRuntimes = map[RuntimeKind]bool{
	RuntimeNativeGo:  true,
	RuntimeStdioRPC:  true,
	RuntimeAsterLink: true,
}

var (
	// ErrInvalidManifest indicates a plugin manifest failed schema or safety validation.
	ErrInvalidManifest = errors.New("asterplugin: invalid manifest")

	rePluginID  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,63}$`)
	reSemVer    = regexp.MustCompile(`^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
	reURIScheme = regexp.MustCompile(`^[a-z][a-z0-9+.-]{1,31}$`)
	reTabKey    = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`)
)

// Reserved host URI schemes that plugins may never hijack.
var reservedURISchemes = map[string]bool{
	"asterlab":   true,
	"vault":      true,
	"pantry":     true,
	"vivarium":   true,
	"calendar":   true,
	"cal":        true,
	"gallery":    true,
	"run":        true,
	"timer":      true,
	"krt":        true,
	"ledger":     true,
	"ui":         true,
	"app":        true,
	"cfg":        true,
	"doi":        true,
	"pmid":       true,
	"pmc":        true,
	"rrid":       true,
	"source":     true,
	"http":       true,
	"https":      true,
	"file":       true,
	"mailto":     true,
	"data":       true,
	"javascript": true,
	"vbscript":   true,
	"about":      true,
	"blob":       true,
}

// Reserved Ctrl+O / Ctrl+P switcher mode keys owned by AsterLab core.
var reservedSearchTabs = map[string]bool{
	"":          true,
	"all":       true,
	"files":     true,
	"pantry":    true,
	"vivarium":  true,
	"commands":  true,
	"templates": true,
	"export":    true,
	"theme":     true,
}

// SidebarContribution declares a plugin's right-rail / right-drawer panel slot.
type SidebarContribution struct {
	Title string `json:"title"`
	Icon  string `json:"icon,omitempty"` // canonical Lucide icon name (e.g. "book-open")
}

// SettingsContribution declares a plugin's dedicated section inside Settings -> 插件.
type SettingsContribution struct {
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Keywords    []string `json:"keywords,omitempty"`
}

// SearchContribution declares a plugin's Ctrl+O Quick Switcher tab & partition cap.
type SearchContribution struct {
	TabKey       string `json:"tab_key"`
	TabLabel     string `json:"tab_label"`
	Placeholder  string `json:"placeholder,omitempty"`
	AllModeLimit int    `json:"all_mode_limit,omitempty"` // defaults to 3 to protect experiment-first recall
}

// CommandContribution declares one static command surfaced in Ctrl+P Command Palette.
type CommandContribution struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Shortcut string `json:"shortcut,omitempty"`
}

// Contributions enumerates all AsterLab UI and routing slots a plugin attaches to.
type Contributions struct {
	Sidebar    *SidebarContribution  `json:"sidebar,omitempty"`
	Settings   *SettingsContribution `json:"settings,omitempty"`
	Search     *SearchContribution   `json:"search,omitempty"`
	Commands   []CommandContribution `json:"commands,omitempty"`
	URISchemes []string              `json:"uri_schemes,omitempty"`
}

// SidecarSpec describes an out-of-process backend for stdio_rpc or asterlink plugins.
type SidecarSpec struct {
	Command           string            `json:"command,omitempty"`
	Args              []string          `json:"args,omitempty"`
	SocketName        string            `json:"socket_name,omitempty"`
	Protocol          string            `json:"protocol,omitempty"` // e.g. "jsonrpc-2.0" | "asterlink-v1"
	Env               map[string]string `json:"env,omitempty"`
	HealthMethod      string            `json:"health_method,omitempty"`
	ShutdownTimeoutMS int               `json:"shutdown_timeout_ms,omitempty"`
}

// Manifest is the canonical declarative metadata schema (`plugin.json`) shared by
// built-in native plugins and future third-party marketplace packages.
type Manifest struct {
	ProtocolVersion  string         `json:"protocol_version"`
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	Version          string         `json:"version"`
	Author           string         `json:"author,omitempty"`
	Description      string         `json:"description,omitempty"`
	Homepage         string         `json:"homepage,omitempty"`
	License          string         `json:"license,omitempty"`
	Category         PluginCategory `json:"category"`
	Runtime          RuntimeKind    `json:"runtime"`
	MinHostVersion   string         `json:"min_host_version,omitempty"`
	DormantByDefault bool           `json:"dormant_by_default"`
	Permissions      []Permission   `json:"permissions,omitempty"`
	Contributions    Contributions  `json:"contributions,omitempty"`
	Sidecar          *SidecarSpec   `json:"sidecar,omitempty"`
}

// HasPermission reports whether the manifest explicitly declares perm.
func (m Manifest) HasPermission(perm Permission) bool {
	for _, p := range m.Permissions {
		if p == perm {
			return true
		}
	}
	return false
}

// ValidateManifest enforces strict protocol, identity, permission, and slot safety rules.
func ValidateManifest(m Manifest) error {
	if err := validateProtocolVersion(m.ProtocolVersion); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidManifest, err)
	}
	id := strings.TrimSpace(m.ID)
	if !rePluginID.MatchString(id) || strings.Contains(id, "..") {
		return fmt.Errorf("%w: invalid plugin id %q (must match ^[a-z0-9][a-z0-9._-]{1,63}$ without '..')", ErrInvalidManifest, m.ID)
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("%w: plugin %q requires non-empty name", ErrInvalidManifest, id)
	}
	if !reSemVer.MatchString(strings.TrimSpace(m.Version)) {
		return fmt.Errorf("%w: plugin %q has invalid semver version %q", ErrInvalidManifest, id, m.Version)
	}
	if strings.TrimSpace(m.MinHostVersion) != "" && !reSemVer.MatchString(strings.TrimSpace(m.MinHostVersion)) {
		return fmt.Errorf("%w: plugin %q has invalid min_host_version %q", ErrInvalidManifest, id, m.MinHostVersion)
	}
	if !validCategories[m.Category] {
		return fmt.Errorf("%w: plugin %q has unknown category %q", ErrInvalidManifest, id, m.Category)
	}
	if !validRuntimes[m.Runtime] {
		return fmt.Errorf("%w: plugin %q has unknown runtime %q", ErrInvalidManifest, id, m.Runtime)
	}
	seenPerm := make(map[Permission]bool, len(m.Permissions))
	for _, perm := range m.Permissions {
		if !validPermissions[perm] {
			return fmt.Errorf("%w: plugin %q declares unknown permission %q", ErrInvalidManifest, id, perm)
		}
		if seenPerm[perm] {
			return fmt.Errorf("%w: plugin %q declares duplicate permission %q", ErrInvalidManifest, id, perm)
		}
		seenPerm[perm] = true
	}

	if m.Contributions.Sidebar != nil && strings.TrimSpace(m.Contributions.Sidebar.Title) == "" {
		return fmt.Errorf("%w: plugin %q sidebar contribution requires non-empty title", ErrInvalidManifest, id)
	}
	if m.Contributions.Settings != nil && strings.TrimSpace(m.Contributions.Settings.Title) == "" {
		return fmt.Errorf("%w: plugin %q settings contribution requires non-empty title", ErrInvalidManifest, id)
	}
	if sc := m.Contributions.Search; sc != nil {
		key := strings.TrimSpace(sc.TabKey)
		if !reTabKey.MatchString(key) || reservedSearchTabs[key] {
			return fmt.Errorf("%w: plugin %q has invalid or reserved search tab_key %q", ErrInvalidManifest, id, sc.TabKey)
		}
		if strings.TrimSpace(sc.TabLabel) == "" {
			return fmt.Errorf("%w: plugin %q search contribution requires non-empty tab_label", ErrInvalidManifest, id)
		}
		if sc.AllModeLimit < 0 {
			return fmt.Errorf("%w: plugin %q search all_mode_limit must be >= 0", ErrInvalidManifest, id)
		}
		if !seenPerm[PermSearchContribute] {
			return fmt.Errorf("%w: plugin %q contributes search without declaring %q permission", ErrInvalidManifest, id, PermSearchContribute)
		}
	}

	seenCmd := make(map[string]bool, len(m.Contributions.Commands))
	for _, cmd := range m.Contributions.Commands {
		cid := strings.TrimSpace(cmd.ID)
		if cid == "" || strings.TrimSpace(cmd.Title) == "" {
			return fmt.Errorf("%w: plugin %q command requires non-empty id and title", ErrInvalidManifest, id)
		}
		if seenCmd[cid] {
			return fmt.Errorf("%w: plugin %q declares duplicate command id %q", ErrInvalidManifest, id, cid)
		}
		seenCmd[cid] = true
	}
	if len(m.Contributions.Commands) > 0 && !seenPerm[PermCommandPalette] {
		return fmt.Errorf("%w: plugin %q contributes commands without declaring %q permission", ErrInvalidManifest, id, PermCommandPalette)
	}

	seenScheme := make(map[string]bool, len(m.Contributions.URISchemes))
	for _, rawScheme := range m.Contributions.URISchemes {
		scheme := strings.ToLower(strings.TrimSpace(rawScheme))
		if !reURIScheme.MatchString(scheme) || reservedURISchemes[scheme] {
			return fmt.Errorf("%w: plugin %q declares invalid or reserved uri scheme %q", ErrInvalidManifest, id, rawScheme)
		}
		if seenScheme[scheme] {
			return fmt.Errorf("%w: plugin %q declares duplicate uri scheme %q", ErrInvalidManifest, id, scheme)
		}
		seenScheme[scheme] = true
	}
	if len(m.Contributions.URISchemes) > 0 && !seenPerm[PermURIScheme] {
		return fmt.Errorf("%w: plugin %q declares uri_schemes without %q permission", ErrInvalidManifest, id, PermURIScheme)
	}

	switch m.Runtime {
	case RuntimeStdioRPC:
		if m.Sidecar == nil || strings.TrimSpace(m.Sidecar.Command) == "" {
			return fmt.Errorf("%w: stdio_rpc plugin %q requires sidecar.command", ErrInvalidManifest, id)
		}
		if !seenPerm[PermSubprocess] {
			return fmt.Errorf("%w: stdio_rpc plugin %q must declare %q permission", ErrInvalidManifest, id, PermSubprocess)
		}
	case RuntimeAsterLink:
		if m.Sidecar == nil || (strings.TrimSpace(m.Sidecar.SocketName) == "" && strings.TrimSpace(m.Sidecar.Command) == "") {
			return fmt.Errorf("%w: asterlink plugin %q requires sidecar.socket_name or sidecar.command", ErrInvalidManifest, id)
		}
	}

	return nil
}

func validateProtocolVersion(raw string) error {
	v := strings.TrimSpace(raw)
	if v == "" {
		return errors.New("protocol_version is required")
	}
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return fmt.Errorf("invalid protocol_version %q (expected MAJOR.MINOR)", raw)
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil || major != ProtocolMajor {
		return fmt.Errorf("incompatible protocol_version %q (host supports major %d.x)", raw, ProtocolMajor)
	}
	if minor, err := strconv.Atoi(parts[1]); err != nil || minor < 0 {
		return fmt.Errorf("invalid minor in protocol_version %q", raw)
	}
	return nil
}

// LoadManifestFile reads, decodes, and validates a `plugin.json` manifest from disk.
func LoadManifestFile(path string) (Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("%w: json decode %s: %v", ErrInvalidManifest, path, err)
	}
	if err := ValidateManifest(m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}
