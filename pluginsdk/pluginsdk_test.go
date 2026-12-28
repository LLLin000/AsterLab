package pluginsdk

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

type fakeHost struct {
	inserted     []string
	openedMD     []string
	toasts       []string
	stateChanges int
}

func (f *fakeHost) HostVersion() string    { return "0.9.0" }
func (f *fakeHost) WorkspaceKey() string   { return "/vault/demo" }
func (f *fakeHost) ActiveTheme() ThemeInfo { return ThemeInfo{Dark: false, Preset: "default"} }
func (f *fakeHost) InsertAtCursor(text string) error {
	f.inserted = append(f.inserted, text)
	return nil
}
func (f *fakeHost) OpenExternalMarkdown(absPath string) error {
	f.openedMD = append(f.openedMD, absPath)
	return nil
}
func (f *fakeHost) CopyToWorkspaceData(s, n string) (string, error)       { return "data/" + n, nil }
func (f *fakeHost) OpenSystemPath(pathOrURL string) error                 { return nil }
func (f *fakeHost) ResolveModelRole(role string) string                   { return "deepseek-chat" }
func (f *fakeHost) TranslateText(context.Context, string) (string, error) { return "译文", nil }
func (f *fakeHost) OpenQuickSwitcher(tab, q string) error                 { return nil }
func (f *fakeHost) OpenSettingsCategory(catID string) error               { return nil }
func (f *fakeHost) OpenPluginSidebar(pluginID string) error               { return nil }
func (f *fakeHost) Notify(msg string)                                     { f.toasts = append(f.toasts, msg) }
func (f *fakeHost) EmitStateChanged()                                     { f.stateChanges++ }

type stubPlugin struct {
	manifest     Manifest
	host         Host
	enabled      bool
	closed       bool
	panicRender  bool
	handledURIs  []string
	lastTheme    ThemeInfo
	themeUpdates int
	lastWS       string
	wsUpdates    int
	panicRead    bool
}

func (s *stubPlugin) Manifest() Manifest            { return s.manifest }
func (s *stubPlugin) Init(host Host) error          { s.host = host; return nil }
func (s *stubPlugin) Enabled() bool                 { return s.enabled }
func (s *stubPlugin) SetEnabled(enabled bool) error { s.enabled = enabled; return nil }
func (s *stubPlugin) Close() error                  { s.closed = true; return nil }
func (s *stubPlugin) Health(context.Context) HealthStatus {
	if !s.enabled {
		return HealthStatus{State: HealthDormant, Summary: "未启用"}
	}
	return HealthStatus{State: HealthReady, Summary: "就绪"}
}
func (s *stubPlugin) SidebarIcon() *ui.SVG { return nil }
func (s *stubPlugin) SidebarTitle() string { return "Stub" }
func (s *stubPlugin) RenderSidebar(RenderContext) {
	if s.panicRender {
		panic("boom from third-party sidebar")
	}
}
func (s *stubPlugin) SearchTab() SearchTabSpec {
	return SearchTabSpec{Key: "papers", Label: "文献", AllModeLimit: 3}
}
func (s *stubPlugin) Search(context.Context, SearchRequest) (SearchResponse, error) {
	return SearchResponse{
		Sections: []SearchSection{{
			ID:    "papers",
			Title: "文献",
			Items: []SearchResultItem{{ID: "p1", Title: "Smith 2025"}},
		}},
	}, nil
}
func (s *stubPlugin) HandleURI(_ context.Context, rawURI string) (bool, error) {
	s.handledURIs = append(s.handledURIs, rawURI)
	return true, nil
}
func (s *stubPlugin) OnThemeChanged(info ThemeInfo) {
	s.lastTheme = info
	s.themeUpdates++
}
func (s *stubPlugin) OnWorkspaceChanged(ws string) {
	s.lastWS = ws
	s.wsUpdates++
}
func (s *stubPlugin) ReadResource(_ context.Context, rawURI string) (string, error) {
	if s.panicRead {
		panic("read boom")
	}
	return `{"uri":"` + rawURI + `"}`, nil
}
func (s *stubPlugin) QueryReferences(_ context.Context, scope, query string, limit int) []ReferenceItem {
	if scope != "" && scope != "paper" {
		return nil
	}
	return []ReferenceItem{
		{Kind: "paper", Label: "Smith 2025", Subtitle: "Nature Materials", URI: "paper://doc/smith2025"},
		{Kind: "paper", Label: "Duplicate", Subtitle: "Ignored", URI: "PAPER://DOC/SMITH2025"},
	}
}

func validPaperManifest() Manifest {
	return Manifest{
		ProtocolVersion:  ProtocolVersion,
		ID:               "com.asterlab.paperforge",
		Name:             "PaperForge 文献工作台",
		Version:          "0.1.0",
		Author:           "AsterLab",
		Category:         CategoryLiterature,
		Runtime:          RuntimeNativeGo,
		DormantByDefault: true,
		Permissions: []Permission{
			PermWorkspaceRead,
			PermEditorInsert,
			PermExternalTabOpen,
			PermSearchContribute,
			PermURIScheme,
			PermToast,
		},
		Contributions: Contributions{
			Sidebar:    &SidebarContribution{Title: "PaperForge 文献", Icon: "book-open"},
			Settings:   &SettingsContribution{Title: "PaperForge 文献工作台"},
			Search:     &SearchContribution{TabKey: "papers", TabLabel: "文献", AllModeLimit: 3},
			URISchemes: []string{"paper"},
		},
	}
}

func TestValidateManifestSafetyRules(t *testing.T) {
	if err := ValidateManifest(validPaperManifest()); err != nil {
		t.Fatalf("expected valid manifest, got %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Manifest)
	}{
		{"wrong major protocol", func(m *Manifest) { m.ProtocolVersion = "2.0" }},
		{"path traversal id", func(m *Manifest) { m.ID = "com..evil" }},
		{"bad semver", func(m *Manifest) { m.Version = "beta" }},
		{"unknown permission", func(m *Manifest) { m.Permissions = append(m.Permissions, "root:sudo") }},
		{"hijack asterlab scheme", func(m *Manifest) { m.Contributions.URISchemes = []string{"asterlab"} }},
		{"hijack pantry scheme", func(m *Manifest) { m.Contributions.URISchemes = []string{"pantry"} }},
		{"hijack https scheme", func(m *Manifest) { m.Contributions.URISchemes = []string{"https"} }},
		{"reserved search tab", func(m *Manifest) { m.Contributions.Search.TabKey = "files" }},
		{"search without permission", func(m *Manifest) { m.Permissions = []Permission{PermURIScheme} }},
		{"stdio without sidecar", func(m *Manifest) {
			m.Runtime = RuntimeStdioRPC
			m.Permissions = append(m.Permissions, PermSubprocess)
		}},
		{"stdio without subprocess perm", func(m *Manifest) {
			m.Runtime = RuntimeStdioRPC
			m.Sidecar = &SidecarSpec{Command: "paperforge-core"}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validPaperManifest()
			tc.mutate(&m)
			err := ValidateManifest(m)
			if !errors.Is(err, ErrInvalidManifest) {
				t.Fatalf("case %q: expected ErrInvalidManifest, got %v", tc.name, err)
			}
		})
	}
}

func TestScopedHostEnforcesLeastPrivilege(t *testing.T) {
	inner := &fakeHost{}
	m := Manifest{
		ProtocolVersion: ProtocolVersion,
		ID:              "com.example.minimal",
		Name:            "Minimal",
		Version:         "1.0.0",
		Category:        CategoryUtility,
		Runtime:         RuntimeNativeGo,
		Permissions:     []Permission{PermWorkspaceRead},
	}
	sh := NewScopedHost(inner, m, nil)

	if got := sh.WorkspaceKey(); got != "/vault/demo" {
		t.Fatalf("expected WorkspaceKey with perm, got %q", got)
	}
	if err := sh.InsertAtCursor("cite"); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("expected ErrPermissionDenied on InsertAtCursor, got %v", err)
	}
	if err := sh.OpenExternalMarkdown("/tmp/a.md"); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("expected ErrPermissionDenied on OpenExternalMarkdown, got %v", err)
	}
	if _, err := sh.TranslateText(context.Background(), "hello"); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("expected ErrPermissionDenied on TranslateText, got %v", err)
	}
	if got := sh.ResolveModelRole("translate"); got != "" {
		t.Fatalf("expected empty model role without perm, got %q", got)
	}
	if err := sh.OpenPluginSidebar("com.other.plugin"); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("expected cross-plugin sidebar open to be denied, got %v", err)
	}
}

func TestRegistryLifecycleCollisionAndPanicIsolation(t *testing.T) {
	host := &fakeHost{}
	reg := NewRegistry(host)

	changes := 0
	unsub := reg.OnChange(func() { changes++ })
	defer unsub()

	p1 := &stubPlugin{manifest: validPaperManifest(), panicRender: true}
	if err := reg.Register(p1); err != nil {
		t.Fatalf("register p1 failed: %v", err)
	}

	// Dormant by default: 0 enabled sidebar/search providers, URI returns disabled error.
	if got := reg.EnabledSidebarProviders(); len(got) != 0 {
		t.Fatalf("expected 0 enabled sidebar providers while dormant, got %d", len(got))
	}
	if got := reg.EnabledSearchProviders(); len(got) != 0 {
		t.Fatalf("expected 0 enabled search providers while dormant, got %d", len(got))
	}
	if reg.CanHandleURI("paper://doc/smith2025/page/2") {
		t.Fatalf("dormant plugin must not claim CanHandleURI")
	}
	if _, err := reg.SafeHandleURI(context.Background(), "paper://doc/smith2025/page/2"); !errors.Is(err, ErrPluginDisabled) {
		t.Fatalf("expected ErrPluginDisabled when handling URI while dormant, got %v", err)
	}
	if _, matched, err := reg.SafeReadResource(context.Background(), "paper://doc/smith2025"); !matched || !errors.Is(err, ErrPluginDisabled) {
		t.Fatalf("expected matched=true ErrPluginDisabled on dormant SafeReadResource, got matched=%v err=%v", matched, err)
	}
	if refs := reg.SafeQueryReferences(context.Background(), "", "", 10); len(refs) != 0 {
		t.Fatalf("expected 0 references while dormant, got %d", len(refs))
	}

	// Duplicate ID and URI scheme collisions are rejected.
	dupID := &stubPlugin{manifest: validPaperManifest()}
	if err := reg.Register(dupID); !errors.Is(err, ErrDuplicatePlugin) {
		t.Fatalf("expected ErrDuplicatePlugin, got %v", err)
	}
	dupSchemeManifest := validPaperManifest()
	dupSchemeManifest.ID = "com.example.other"
	dupSchemeManifest.Contributions.Search = nil
	if err := reg.Register(&stubPlugin{manifest: dupSchemeManifest}); !errors.Is(err, ErrSchemeConflict) {
		t.Fatalf("expected ErrSchemeConflict, got %v", err)
	}

	// Enable plugin: sidebar, search, URI routing, resource reader, references, theme & workspace observers all become live.
	if err := reg.SetEnabled(p1.manifest.ID, true); err != nil {
		t.Fatalf("SetEnabled(true) failed: %v", err)
	}
	if got := reg.EnabledSidebarProviders(); len(got) != 1 {
		t.Fatalf("expected 1 enabled sidebar provider, got %d", len(got))
	}
	if got := reg.EnabledSearchProviders(); len(got) != 1 {
		t.Fatalf("expected 1 enabled search provider, got %d", len(got))
	}
	if !reg.CanHandleURI("paper://doc/smith2025/page/3") {
		t.Fatalf("expected enabled plugin to claim paper:// URI")
	}
	handled, err := reg.SafeHandleURI(context.Background(), "paper://doc/smith2025/page/3")
	if err != nil || !handled || len(p1.handledURIs) != 1 {
		t.Fatalf("SafeHandleURI failed: handled=%v err=%v uris=%v", handled, err, p1.handledURIs)
	}
	body, matched, err := reg.SafeReadResource(context.Background(), "paper://doc/smith2025")
	if err != nil || !matched || body == "" {
		t.Fatalf("SafeReadResource failed: matched=%v err=%v body=%q", matched, err, body)
	}
	if _, matched, err := reg.SafeReadResource(context.Background(), "unknown://foo"); matched || err != nil {
		t.Fatalf("expected unmatched=false nil err for unknown scheme, got matched=%v err=%v", matched, err)
	}
	p1.panicRead = true
	if _, matched, err := reg.SafeReadResource(context.Background(), "paper://doc/smith2025"); !matched || err == nil {
		t.Fatalf("expected recovered panic error from SafeReadResource, got matched=%v err=%v", matched, err)
	}
	p1.panicRead = false
	if refs := reg.SafeQueryReferences(context.Background(), "paper", "smith", 10); len(refs) != 1 {
		t.Fatalf("expected 1 deduplicated paper reference, got %+v", refs)
	}

	// Panic isolation inside RenderSidebar.
	if err := reg.SafeRenderSidebar(p1.manifest.ID, RenderContext{}); err == nil {
		t.Fatalf("expected recovered panic error from SafeRenderSidebar")
	}

	// Theme & Workspace propagation & clean shutdown.
	reg.NotifyThemeChanged(ThemeInfo{Dark: true, Preset: "oled"})
	if p1.themeUpdates != 1 || !p1.lastTheme.Dark || p1.lastTheme.Preset != "oled" {
		t.Fatalf("expected theme observer update, got updates=%d theme=%+v", p1.themeUpdates, p1.lastTheme)
	}
	reg.NotifyWorkspaceChanged("/vault/project-b")
	if p1.wsUpdates != 1 || p1.lastWS != "/vault/project-b" {
		t.Fatalf("expected workspace observer update, got updates=%d ws=%q", p1.wsUpdates, p1.lastWS)
	}
	if err := reg.CloseAll(); err != nil || !p1.closed {
		t.Fatalf("expected CloseAll to close plugin cleanly, err=%v closed=%v", err, p1.closed)
	}
	if changes < 2 {
		t.Fatalf("expected OnChange notifications, got %d", changes)
	}
}

func TestDiscoverManifestsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	goodDir := filepath.Join(dir, "com.example.good")
	badDir := filepath.Join(dir, "com.example.bad")
	if err := os.MkdirAll(goodDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	m := validPaperManifest()
	m.Runtime = RuntimeStdioRPC
	m.Permissions = append(m.Permissions, PermSubprocess)
	m.Sidecar = &SidecarSpec{Command: "paperforge-core", Args: []string{"serve", "--stdio"}, Protocol: "jsonrpc-2.0"}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goodDir, "plugin.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "plugin.json"), []byte(`{"protocol_version":"9.0","id":"bad"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	found, err := DiscoverManifests(dir)
	if err != nil {
		t.Fatalf("DiscoverManifests failed: %v", err)
	}
	if len(found) != 2 {
		t.Fatalf("expected 2 discovered entries, got %d", len(found))
	}
	if found[0].Err == nil {
		t.Fatalf("expected com.example.bad to report validation error")
	}
	if found[1].Err != nil || found[1].Manifest.ID != m.ID {
		t.Fatalf("expected com.example.good valid, got err=%v id=%q", found[1].Err, found[1].Manifest.ID)
	}
}
