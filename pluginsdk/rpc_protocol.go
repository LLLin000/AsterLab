package pluginsdk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Wire-level JSON-RPC 2.0 protocol envelope and method constants shared by
// out-of-process `stdio_rpc` sidecar plugins and `asterlink` companion apps.
// This ensures future third-party marketplace plugins written in Rust, Python,
// TypeScript, or Go speak the exact same stable contract as native Go plugins.

const JSONRPCVersion = "2.0"

// Standard JSON-RPC 2.0 + AsterPlugin extension error codes.
const (
	RPCErrParse            = -32700
	RPCErrInvalidRequest   = -32600
	RPCErrMethodNotFound   = -32601
	RPCErrInvalidParams    = -32602
	RPCErrInternal         = -32603
	RPCErrPermissionDenied = -32001
	RPCErrPluginDisabled   = -32002
	RPCErrProtocolMismatch = -32003
)

// Host -> Plugin wire methods.
const (
	MethodPluginHandshake    = "plugin.handshake"
	MethodPluginHealth       = "plugin.health"
	MethodPluginEnable       = "plugin.enable"
	MethodPluginDisable      = "plugin.disable"
	MethodPluginSearch       = "plugin.search"
	MethodPluginCommandRun   = "plugin.command.execute"
	MethodPluginHandleURI    = "plugin.uri.handle"
	MethodPluginThemeChanged = "plugin.theme.changed"
	MethodPluginShutdown     = "plugin.shutdown"
)

// Plugin -> Host wire callback methods (subject to Manifest.Permissions).
const (
	MethodHostWorkspaceInfo    = "host.workspace.info"
	MethodHostEditorInsert     = "host.editor.insert"
	MethodHostTabOpenMarkdown  = "host.tab.open_markdown"
	MethodHostWorkspaceCopy    = "host.workspace.copy_data"
	MethodHostSystemOpen       = "host.system.open"
	MethodHostModelResolveRole = "host.model.resolve_role"
	MethodHostModelTranslate   = "host.model.translate"
	MethodHostPaletteOpen      = "host.palette.open"
	MethodHostSettingsOpen     = "host.settings.open"
	MethodHostToast            = "host.toast"
)

// RPCRequest is a newline-delimited JSON-RPC 2.0 request frame.
type RPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// RPCError carries a structured JSON-RPC 2.0 error payload.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// RPCResponse is a newline-delimited JSON-RPC 2.0 response frame.
type RPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// HandshakeRequest is sent by AsterLab as the very first call to any external plugin process.
type HandshakeRequest struct {
	ProtocolVersion string       `json:"protocol_version"`
	HostVersion     string       `json:"host_version"`
	WorkspaceKey    string       `json:"workspace_key,omitempty"`
	Theme           ThemeInfo    `json:"theme"`
	GrantedPerms    []Permission `json:"granted_permissions,omitempty"`
}

// HandshakeResponse confirms the external plugin's protocol compatibility and live manifest.
type HandshakeResponse struct {
	ProtocolVersion string   `json:"protocol_version"`
	Manifest        Manifest `json:"manifest"`
}

// DiscoveredPlugin represents one `plugin.json` entry discovered in an external plugin directory
// (e.g. `~/.asterlab/plugins/<plugin-id>/plugin.json`). Invalid manifests are captured in Err
// rather than aborting discovery of other plugins.
type DiscoveredPlugin struct {
	Dir          string
	ManifestPath string
	Manifest     Manifest
	Err          error
}

// DiscoverManifests scans pluginsDir for `<subdir>/plugin.json` packages, validating
// each manifest cleanly for marketplace / third-party installation workflows.
// Returns an empty slice with nil error if pluginsDir does not exist yet.
func DiscoverManifests(pluginsDir string) ([]DiscoveredPlugin, error) {
	dir := strings.TrimSpace(pluginsDir)
	if dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})
	var out []DiscoveredPlugin
	for _, ent := range entries {
		if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		sub := filepath.Join(dir, ent.Name())
		mp := filepath.Join(sub, "plugin.json")
		if _, err := os.Stat(mp); err != nil {
			continue
		}
		m, loadErr := LoadManifestFile(mp)
		out = append(out, DiscoveredPlugin{
			Dir:          sub,
			ManifestPath: mp,
			Manifest:     m,
			Err:          loadErr,
		})
	}
	return out, nil
}
