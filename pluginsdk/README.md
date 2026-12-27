# AsterPlugin SDK (`github.com/LLLin000/AsterLab/pluginsdk`)

`pluginsdk` defines the versioned **AsterPlugin v1** protocol (`ProtocolVersion = "1.0"`) for extending AsterLab cleanly without coupling to AsterLab internals or bloating the core scientific kernel.

## Design Guarantees

1. **Zero Internal Coupling**: Depends only on the Go standard library and `github.com/egoist/mygo` (for native UI rendering hooks). No `AsterLab/internal/*`, `AsterCore`, or `AsterNous` imports are required.
2. **Dormant by Default**: Disabled plugins spawn **0 processes**, **0 goroutines**, **0 right-rail icons**, and **0 `Ctrl+O` entries**.
3. **Least-Privilege Permissions**: Every plugin declares explicit `Permissions` in its `Manifest` (`plugin.json`); AsterLab wraps the host bridge in `NewScopedHost` and rejects undeclared calls with `ErrPermissionDenied`.
4. **Panic & Collision Isolation**: `Registry` prevents duplicate plugin IDs, reserved/conflicting URI schemes (`asterlab://`, `vault://`, `http://`, etc.), and reserved `Ctrl+O` tab keys, and wraps every render/search/URI/lifecycle call in panic recovery.
5. **Marketplace Ready**: The same `Manifest` (`plugin.json`) schema supports:
   - `native_go` (in-process MyGo UI plugins such as PaperForge),
   - `stdio_rpc` (external sidecar binaries speaking newline-delimited JSON-RPC 2.0 over stdio), and
   - `asterlink` (standalone companion desktop apps over `AsterLink` v1 local IPC).

## Quick Start (Native Go Plugin)

```go
package myplugin

import (
    "context"
    "github.com/LLLin000/AsterLab/pluginsdk"
)

type MyPlugin struct {
    host    pluginsdk.Host
    enabled bool
}

func (p *MyPlugin) Manifest() pluginsdk.Manifest {
    return pluginsdk.Manifest{
        ProtocolVersion:  pluginsdk.ProtocolVersion,
        ID:               "com.example.myplugin",
        Name:             "My Research Tool",
        Version:          "0.1.0",
        Category:         pluginsdk.CategoryUtility,
        Runtime:          pluginsdk.RuntimeNativeGo,
        DormantByDefault: true,
        Permissions: []pluginsdk.Permission{
            pluginsdk.PermWorkspaceRead,
            pluginsdk.PermToast,
        },
        Contributions: pluginsdk.Contributions{
            Sidebar:  &pluginsdk.SidebarContribution{Title: "My Tool"},
            Settings: &pluginsdk.SettingsContribution{Title: "My Research Tool"},
        },
    }
}

func (p *MyPlugin) Init(host pluginsdk.Host) error { p.host = host; return nil }
func (p *MyPlugin) Enabled() bool                  { return p.enabled }
func (p *MyPlugin) SetEnabled(v bool) error        { p.enabled = v; return nil }
func (p *MyPlugin) Close() error                   { return nil }
func (p *MyPlugin) Health(context.Context) pluginsdk.HealthStatus {
    if !p.enabled {
        return pluginsdk.HealthStatus{State: pluginsdk.HealthDormant, Summary: "未启用"}
    }
    return pluginsdk.HealthStatus{State: pluginsdk.HealthReady, Summary: "已就绪"}
}
```

Implement any subset of optional capability interfaces (`SidebarProvider`, `SettingsProvider`, `SearchProvider`, `CommandProvider`, `URIHandler`, `ThemeObserver`) to attach to AsterLab's host slots.

## External Plugin Discovery (`plugin.json`)

Third-party marketplace plugins placed at `~/.asterlab/plugins/<plugin-id>/plugin.json` are discovered and validated via `pluginsdk.DiscoverManifests(dir)` and speak the JSON-RPC 2.0 handshake and method vocabulary in `rpc_protocol.go`.
