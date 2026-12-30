package pluginhost

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LLLin000/AsterLab/pluginsdk"
)

// DefaultHealthTimeout caps non-blocking plugin health checks (FS-2026-020).
const DefaultHealthTimeout = 1500 * time.Millisecond

// ErrPermissionConfirmRequired is returned when an external plugin is enabled
// before the user has acknowledged its permission manifest (FS-2026-020 D-020-2).
var ErrPermissionConfirmRequired = errors.New("pluginhost: external plugin permission confirmation required")

// ErrIncompatibleHostVersion is returned when a plugin's MinHostVersion exceeds hostVersion.
var ErrIncompatibleHostVersion = errors.New("pluginhost: incompatible host version")

// Origin distinguishes first-party compiled plugins from external third-party plugins.
type Origin string

const (
	OriginBuiltin  Origin = "builtin"
	OriginExternal Origin = "external"
)

// SlotKind enumerates plugin extension slots.
type SlotKind string

const (
	SlotSearch              SlotKind = "search"
	SlotCommand             SlotKind = "command"
	SlotURI                 SlotKind = "uri"
	SlotAIResource          SlotKind = "ai_resource"
	SlotAIReference         SlotKind = "ai_reference"
	SlotDeclarativeSettings SlotKind = "declarative_settings"
	SlotNativeSidebar       SlotKind = "native_sidebar"
	SlotNativeRenderTree    SlotKind = "native_render_tree"
)

// SlotAllowedForTransport enforces FS-2026-020 D-020-1:
// out-of-process transports (stdio_rpc / asterlink) only access UI-decoupled slots
// and never gain access to the native render tree.
func SlotAllowedForTransport(transport string, slot SlotKind) bool {
	tr := strings.ToLower(strings.TrimSpace(transport))
	switch slot {
	case SlotSearch, SlotCommand, SlotURI, SlotAIResource, SlotAIReference, SlotDeclarativeSettings:
		return true
	case SlotNativeSidebar, SlotNativeRenderTree:
		return tr == "" || tr == "native_go" || tr == "builtin"
	default:
		return false
	}
}

// ClassifyOrigin determines whether manifest represents an external plugin requiring
// first-enable permission confirmation (FS-2026-020 D-020-2).
func ClassifyOrigin(manifest pluginsdk.Manifest, transport string) Origin {
	tr := strings.ToLower(strings.TrimSpace(transport))
	if tr == "stdio_rpc" || tr == "asterlink" {
		return OriginExternal
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(manifest.ID)), "com.asterlab.") {
		return OriginBuiltin
	}
	return OriginExternal
}

// RegistryEntry describes a de-hardcoded plugin entry registered with the host.
type RegistryEntry struct {
	ID         string
	Name       string
	Transport  string // "native_go" | "stdio_rpc" | "asterlink"
	Origin     Origin
	Manifest   pluginsdk.Manifest
	SourcePath string
	Slots      []SlotKind
	MinHostErr error
}

// BuildRegistryEntry constructs a validated, de-hardcoded RegistryEntry from a Manifest,
// checking MinHostVersion against hostVersion and stripping disallowed UI slots for stdio_rpc.
func BuildRegistryEntry(m pluginsdk.Manifest, transport, sourcePath, hostVersion string) RegistryEntry {
	tr := strings.ToLower(strings.TrimSpace(transport))
	if tr == "" {
		tr = "native_go"
	}
	origin := ClassifyOrigin(m, tr)
	var slots []SlotKind
	if m.Contributions.Search != nil && SlotAllowedForTransport(tr, SlotSearch) {
		slots = append(slots, SlotSearch)
	}
	if len(m.Contributions.Commands) > 0 && SlotAllowedForTransport(tr, SlotCommand) {
		slots = append(slots, SlotCommand)
	}
	if len(m.Contributions.URISchemes) > 0 && SlotAllowedForTransport(tr, SlotURI) {
		slots = append(slots, SlotURI)
	}
	if m.Contributions.Settings != nil && SlotAllowedForTransport(tr, SlotDeclarativeSettings) {
		slots = append(slots, SlotDeclarativeSettings)
	}
	if m.Contributions.Sidebar != nil && SlotAllowedForTransport(tr, SlotNativeSidebar) {
		slots = append(slots, SlotNativeSidebar)
	}

	var verErr error
	if req := strings.TrimSpace(m.MinHostVersion); req != "" && strings.TrimSpace(hostVersion) != "" {
		if cmp, ok := compareSemVer(hostVersion, req); ok && cmp < 0 {
			verErr = fmt.Errorf("%w: plugin %q requires host >= %s (current %s)", ErrIncompatibleHostVersion, m.ID, req, hostVersion)
		}
	}

	return RegistryEntry{
		ID:         strings.TrimSpace(m.ID),
		Name:       strings.TrimSpace(m.Name),
		Transport:  tr,
		Origin:     origin,
		Manifest:   m,
		SourcePath: sourcePath,
		Slots:      slots,
		MinHostErr: verErr,
	}
}

func compareSemVer(a, b string) (int, bool) {
	pa, oka := parseSemVer(a)
	pb, okb := parseSemVer(b)
	if !oka || !okb {
		return 0, false
	}
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1, true
		}
		if pa[i] > pb[i] {
			return 1, true
		}
	}
	return 0, true
}

func parseSemVer(v string) ([3]int, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return [3]int{}, false
	}
	var out [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}

// MissingCoreInfo carries de-hardcoded display metadata for plugins in HealthMissingBinary
// state (FS-2026-020 G-020-1 / D-020-3).
type MissingCoreInfo struct {
	BinaryName   string
	Summary      string
	Detail       string
	InstallHints []string
	EnvVarHint   string
	DownloadURL  string
}

// BuildMissingCoreInfo derives generic missing-core guidance strictly from the plugin's
// own HealthStatus and Manifest with zero hardcoded plugin-specific names.
func BuildMissingCoreInfo(m pluginsdk.Manifest, health pluginsdk.HealthStatus) MissingCoreInfo {
	binName := strings.TrimSpace(health.BinaryPath)
	if binName != "" {
		if idx := strings.LastIndexAny(binName, `/\`); idx >= 0 {
			binName = binName[idx+1:]
		}
	}
	if binName == "" {
		if runtime.GOOS == "windows" {
			binName = "本地核心可执行文件 (.exe)"
		} else {
			binName = "本地核心可执行文件"
		}
	}

	summary := strings.TrimSpace(health.Summary)
	if summary == "" {
		summary = "未检测到前置核心组件"
	}

	detail := strings.TrimSpace(health.Detail)
	var hints []string
	if detail != "" {
		hints = append(hints, detail)
	} else {
		hints = append(hints, fmt.Sprintf("请安装 %s 所需的本地核心组件后点击「重新检测核心」。", m.Name))
	}

	downloadURL := ""
	if hp := strings.TrimSpace(m.Homepage); hp != "" {
		downloadURL = strings.TrimRight(hp, "/") + "/releases"
	}

	return MissingCoreInfo{
		BinaryName:   binName,
		Summary:      summary,
		Detail:       detail,
		InstallHints: hints,
		DownloadURL:  downloadURL,
	}
}

// PermissionConfirmGate tracks first-enable permission confirmation for external plugins.
// Built-in plugins always bypass confirmation (FS-2026-020 D-020-2).
type PermissionConfirmGate struct {
	mu        sync.RWMutex
	confirmed map[string]bool
}

// NewPermissionConfirmGate creates an empty confirmation tracker.
func NewPermissionConfirmGate() *PermissionConfirmGate {
	return &PermissionConfirmGate{
		confirmed: make(map[string]bool),
	}
}

// NeedsConfirmation reports whether enabling this plugin requires showing a
// first-enable permission confirmation prompt.
func (g *PermissionConfirmGate) NeedsConfirmation(pluginID string, origin Origin) bool {
	if origin == OriginBuiltin {
		return false
	}
	if g == nil {
		return true
	}
	id := strings.TrimSpace(pluginID)
	g.mu.RLock()
	ok := g.confirmed[id]
	g.mu.RUnlock()
	return !ok
}

// Confirm records explicit user approval for pluginID's declared permissions.
func (g *PermissionConfirmGate) Confirm(pluginID string) {
	if g == nil {
		return
	}
	id := strings.TrimSpace(pluginID)
	if id == "" {
		return
	}
	g.mu.Lock()
	g.confirmed[id] = true
	g.mu.Unlock()
}

// Revoke clears confirmation for pluginID (e.g. on uninstall or manifest permission expansion).
func (g *PermissionConfirmGate) Revoke(pluginID string) {
	if g == nil {
		return
	}
	id := strings.TrimSpace(pluginID)
	g.mu.Lock()
	delete(g.confirmed, id)
	g.mu.Unlock()
}

// HealthSnapshot represents a cached non-blocking health probe result.
type HealthSnapshot struct {
	Status    pluginsdk.HealthStatus
	Checking  bool
	UpdatedAt time.Time
}

// HealthProbeCache caches plugin HealthStatus probes executed asynchronously with a
// bounded timeout so UI render paths never block on slow or hung plugins (FS-2026-020 G-020-2).
type HealthProbeCache struct {
	timeout time.Duration

	mu       sync.RWMutex
	entries  map[string]HealthSnapshot
	inFlight map[string]uint64
	seq      uint64
}

// NewHealthProbeCache creates a cache with timeout (defaults to DefaultHealthTimeout if <= 0).
func NewHealthProbeCache(timeout time.Duration) *HealthProbeCache {
	if timeout <= 0 {
		timeout = DefaultHealthTimeout
	}
	return &HealthProbeCache{
		timeout:  timeout,
		entries:  make(map[string]HealthSnapshot),
		inFlight: make(map[string]uint64),
	}
}

// Cached returns the latest cached snapshot immediately without blocking.
func (c *HealthProbeCache) Cached(pluginID string) (HealthSnapshot, bool) {
	if c == nil {
		return HealthSnapshot{}, false
	}
	c.mu.RLock()
	snap, ok := c.entries[strings.TrimSpace(pluginID)]
	c.mu.RUnlock()
	return snap, ok
}

// Set stores a known snapshot directly (useful for testing or initial state seeding).
func (c *HealthProbeCache) Set(pluginID string, status pluginsdk.HealthStatus) {
	if c == nil {
		return
	}
	id := strings.TrimSpace(pluginID)
	c.mu.Lock()
	c.entries[id] = HealthSnapshot{
		Status:    status,
		Checking:  false,
		UpdatedAt: time.Now(),
	}
	c.mu.Unlock()
}

// RefreshAsync launches probeFn on a background goroutine bounded by the cache timeout.
// Returns immediately (non-blocking). If the timeout fires before probeFn returns,
// a HealthDegraded timeout status is recorded and onUpdated is invoked.
func (c *HealthProbeCache) RefreshAsync(parent context.Context, pluginID string, probeFn func(ctx context.Context) pluginsdk.HealthStatus, onUpdated func(HealthSnapshot)) {
	if c == nil || probeFn == nil {
		return
	}
	if parent == nil {
		parent = context.Background()
	}
	id := strings.TrimSpace(pluginID)

	c.mu.Lock()
	c.seq++
	mySeq := c.seq
	c.inFlight[id] = mySeq
	prev := c.entries[id]
	prev.Checking = true
	if prev.Status.State == "" {
		prev.Status = pluginsdk.HealthStatus{
			State:   pluginsdk.HealthDormant,
			Summary: "正在检测插件状态…",
		}
	}
	c.entries[id] = prev
	c.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(parent, c.timeout)
		defer cancel()

		resCh := make(chan pluginsdk.HealthStatus, 1)
		go func() {
			defer func() {
				if r := recover(); r != nil {
					resCh <- pluginsdk.HealthStatus{
						State:   pluginsdk.HealthError,
						Summary: "健康检测异常",
						Detail:  fmt.Sprint(r),
					}
				}
			}()
			resCh <- probeFn(ctx)
		}()

		var status pluginsdk.HealthStatus
		select {
		case status = <-resCh:
		case <-ctx.Done():
			status = pluginsdk.HealthStatus{
				State:   pluginsdk.HealthDegraded,
				Summary: "健康检测超时",
				Detail:  fmt.Sprintf("插件在 %s 内未响应健康检测，主工作区不受影响。", c.timeout),
			}
		}

		snap := HealthSnapshot{
			Status:    status,
			Checking:  false,
			UpdatedAt: time.Now(),
		}
		c.mu.Lock()
		if c.inFlight[id] != mySeq {
			c.mu.Unlock()
			return
		}
		c.entries[id] = snap
		delete(c.inFlight, id)
		c.mu.Unlock()

		if onUpdated != nil {
			onUpdated(snap)
		}
	}()
}

// Invalidate removes cached health state for pluginID so the next check re-probes.
func (c *HealthProbeCache) Invalidate(pluginID string) {
	if c == nil {
		return
	}
	id := strings.TrimSpace(pluginID)
	c.mu.Lock()
	delete(c.entries, id)
	delete(c.inFlight, id)
	c.mu.Unlock()
}
