package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LLLin000/AsterLab/pluginsdk"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/pluginhost"
	"asterlab-mygo-prototype/internal/search"
	"asterlab-mygo-prototype/internal/theme"
)

type stubSearchPlugin struct {
	mu       sync.Mutex
	enabled  bool
	manifest pluginsdk.Manifest
	healthFn func(ctx context.Context) pluginsdk.HealthStatus
	searchFn func(ctx context.Context, req pluginsdk.SearchRequest) (pluginsdk.SearchResponse, error)
}

func (p *stubSearchPlugin) Manifest() pluginsdk.Manifest { return p.manifest }
func (p *stubSearchPlugin) Init(pluginsdk.Host) error    { return nil }
func (p *stubSearchPlugin) Enabled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.enabled
}
func (p *stubSearchPlugin) SetEnabled(b bool) error {
	p.mu.Lock()
	p.enabled = b
	p.mu.Unlock()
	return nil
}
func (p *stubSearchPlugin) Health(ctx context.Context) pluginsdk.HealthStatus {
	if p.healthFn != nil {
		return p.healthFn(ctx)
	}
	if p.Enabled() {
		return pluginsdk.HealthStatus{State: pluginsdk.HealthReady, Summary: "已就绪"}
	}
	return pluginsdk.HealthStatus{State: pluginsdk.HealthDormant, Summary: "已休眠"}
}
func (p *stubSearchPlugin) SearchTab() pluginsdk.SearchTabSpec {
	if p.manifest.Contributions.Search != nil {
		return pluginsdk.SearchTabSpec{
			Key:          p.manifest.Contributions.Search.TabKey,
			Label:        p.manifest.Contributions.Search.TabLabel,
			AllModeLimit: p.manifest.Contributions.Search.AllModeLimit,
		}
	}
	return pluginsdk.SearchTabSpec{}
}
func (p *stubSearchPlugin) Search(ctx context.Context, req pluginsdk.SearchRequest) (pluginsdk.SearchResponse, error) {
	if p.searchFn != nil {
		return p.searchFn(ctx, req)
	}
	return pluginsdk.SearchResponse{}, nil
}
func (p *stubSearchPlugin) Close() error { return nil }

func TestWave2A_FS018_AsyncPluginSearchDropsStaleAndDoesNotBlock(t *testing.T) {
	releaseFirst := make(chan struct{})
	firstStarted := make(chan struct{})
	secondDone := make(chan struct{})

	reg := pluginsdk.NewRegistry(nil)
	plug := &stubSearchPlugin{
		enabled: true,
		manifest: pluginsdk.Manifest{
			ID:              "com.asterlab.mocksearch",
			Name:            "Mock Search",
			Version:         "1.0.0",
			Category:        pluginsdk.CategoryUtility,
			Runtime:         pluginsdk.RuntimeNativeGo,
			ProtocolVersion: pluginsdk.ProtocolVersion,
			Permissions:     []pluginsdk.Permission{pluginsdk.PermSearchContribute},
			Contributions: pluginsdk.Contributions{
				Search: &pluginsdk.SearchContribution{
					TabKey:       "mock",
					TabLabel:     "Mock",
					AllModeLimit: 3,
				},
			},
		},
		searchFn: func(ctx context.Context, req pluginsdk.SearchRequest) (pluginsdk.SearchResponse, error) {
			if req.Query == "slow" {
				close(firstStarted)
				<-releaseFirst
				return pluginsdk.SearchResponse{
					Sections: []pluginsdk.SearchSection{{
						Title: "Mock",
						Items: []pluginsdk.SearchResultItem{{ID: "stale-1", Title: "STALE"}},
					}},
				}, ctx.Err()
			}
			defer close(secondDone)
			var items []pluginsdk.SearchResultItem
			for i := 1; i <= 6; i++ {
				items = append(items, pluginsdk.SearchResultItem{
					ID:    fmt.Sprintf("fresh-%d", i),
					Title: fmt.Sprintf("Fresh %d", i),
				})
			}
			return pluginsdk.SearchResponse{
				Sections: []pluginsdk.SearchSection{{
					Title: "Mock",
					Items: items,
				}},
			}, nil
		},
	}
	if err := reg.Register(plug); err != nil {
		t.Fatalf("register stub search plugin: %v", err)
	}

	sh := &Shell{}
	sh.SetPluginRegistry(reg)

	// Trigger slow query: must return immediately without blocking UI thread.
	start := time.Now()
	_ = sh.buildPluginPaletteEntries("", "slow")
	if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
		t.Fatalf("buildPluginPaletteEntries blocked UI thread for %v", elapsed)
	}

	select {
	case <-firstStarted:
	case <-time.After(time.Second):
		t.Fatal("first async search never started")
	}

	// Trigger newer fast query before first completes.
	_ = sh.buildPluginPaletteEntries("", "fast")

	select {
	case <-secondDone:
	case <-time.After(time.Second):
		t.Fatal("second async search never finished")
	}

	// Wait for fresh snapshot to commit.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		snap := sh.PluginSearchSnapshot()
		if !snap.Loading && snap.Query == "fast" && len(snap.Entries) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Release stale request and verify it gets dropped without overwriting fresh results.
	close(releaseFirst)
	deadline = time.Now().Add(time.Second)
	for sh.DroppedAsyncPluginSearches() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if sh.DroppedAsyncPluginSearches() == 0 {
		t.Fatal("expected stale async plugin search callback to be dropped")
	}

	snap := sh.PluginSearchSnapshot()
	if snap.Query != "fast" {
		t.Fatalf("expected fresh query 'fast' to stay committed, got %q", snap.Query)
	}
	// AllModeLimit=3 enforces cap in "" mode.
	if len(snap.Entries) != 3 {
		t.Fatalf("expected AllModeLimit=3 entries in All mode, got %d", len(snap.Entries))
	}
	if strings.Contains(snap.Entries[0].title, "STALE") {
		t.Fatalf("stale result leaked into snapshot: %+v", snap.Entries)
	}
}

func TestWave2A_FS018_PartitionQuotasAndDualEntryPoints(t *testing.T) {
	makeEntries := func(prefix string, n int) []paletteEntry {
		out := make([]paletteEntry, n)
		for i := 0; i < n; i++ {
			out[i] = paletteEntry{key: fmt.Sprintf("%s-%d", prefix, i), title: fmt.Sprintf("%s %d", prefix, i)}
		}
		return out
	}

	sh := &Shell{}
	eps := sh.DualSearchEntryPoints()
	if len(eps) != 2 || eps[0].Shortcut != "Ctrl+O" || eps[1].Shortcut != "Ctrl+Shift+F" {
		t.Fatalf("expected dual Ctrl+O / Ctrl+Shift+F entry points, got %+v", eps)
	}

	all := PartitionPaletteEntriesAllMode(
		makeEntries("file", 10),
		makeEntries("asset", 6),
		makeEntries("animal", 5),
		makeEntries("pantry", 7),
		makeEntries("plugin", 6),
		makeEntries("snippet", 5),
		makeEntries("ext", 3),
		search.DefaultPartitionQuotas(),
	)

	countPrefix := func(p string) int {
		n := 0
		for _, e := range all {
			if strings.HasPrefix(e.key, p+"-") {
				n++
			}
		}
		return n
	}
	if got := countPrefix("file"); got != 6 {
		t.Fatalf("files quota want 6 got %d", got)
	}
	if got := countPrefix("asset"); got != 4 {
		t.Fatalf("assets quota want 4 got %d", got)
	}
	if got := countPrefix("pantry"); got != 4 {
		t.Fatalf("pantry quota want 4 got %d", got)
	}
	if got := countPrefix("animal"); got != 3 {
		t.Fatalf("animals quota want 3 got %d", got)
	}
	if got := countPrefix("plugin"); got != 3 {
		t.Fatalf("plugins quota want 3 got %d", got)
	}
	if got := countPrefix("snippet"); got != 3 {
		t.Fatalf("snippets quota want 3 got %d", got)
	}
	if got := countPrefix("ext"); got != 1 {
		t.Fatalf("external quota want 1 got %d", got)
	}
	if got := countPrefix("overflow"); got != 7 {
		t.Fatalf("expected 7 overflow rows, got %d", got)
	}
	if !isEntryMatchingTag([]string{"assay/elisa"}, SearchTerm{Kind: SearchTermTag, Value: "assay"}) {
		t.Fatal("expected #assay to match nested tag assay/elisa")
	}
	if isEntryMatchingTag([]string{"assay/elisa"}, SearchTerm{Kind: SearchTermTag, Value: "elisa"}) {
		t.Fatal("expected #elisa NOT to match non-prefix leaf")
	}
}

func TestWave2A_FS019_GlobalTagRenameSkipsSealedAndReportsCount(t *testing.T) {
	sh := &Shell{
		IsDocumentSealed: func(rel string) bool {
			return rel == "exp/sealed.md"
		},
	}

	docs := map[string]string{
		"exp/open.md": "---\ntags: [elisa, control]\n---\n正文包含 #elisa 和 #elisa/day3。\n" +
			"```md\n#elisa 不可改\n```\n" +
			"# 标题不应改\n行内代码 `#elisa` 与色值 #ff00aa 和 #123 不改。\n",
		"exp/sealed.md": "---\ntags:\n  - elisa\n---\n已封存 #elisa 记录。\n",
		"exp/other.md":  "不含目标标签的文档。\n",
	}

	plan, err := sh.PlanGlobalTagRename(docs, "#elisa", "assay/elisa")
	if err != nil {
		t.Fatalf("PlanGlobalTagRename failed: %v", err)
	}
	if plan.SkippedSealedCount != 1 {
		t.Fatalf("expected 1 skipped sealed doc, got %d (%v)", plan.SkippedSealedCount, plan.SkippedSealedPaths)
	}
	if len(plan.Edits) != 1 || plan.Edits[0].RelPath != "exp/open.md" {
		t.Fatalf("expected only exp/open.md edited, got %+v", plan.Edits)
	}

	updated := plan.Edits[0].Updated
	if !strings.Contains(updated, "tags: [assay/elisa, control]") {
		t.Fatalf("frontmatter tag not renamed: %s", updated)
	}
	if !strings.Contains(updated, "#assay/elisa 和 #assay/elisa/day3") {
		t.Fatalf("inline/nested tags not renamed: %s", updated)
	}
	if !strings.Contains(updated, "```md\n#elisa 不可改\n```") {
		t.Fatalf("fenced code block should remain untouched: %s", updated)
	}
	if !strings.Contains(updated, "`#elisa`") || !strings.Contains(updated, "#ff00aa") || !strings.Contains(updated, "#123") {
		t.Fatalf("inline code/hex/numeric should remain untouched: %s", updated)
	}

	written := map[string]string{}
	res := ApplyGlobalTagRename(plan, func(rel, content string) error {
		written[rel] = content
		return nil
	})
	if res.UpdatedFiles != 1 || res.SkippedSealedCount != 1 {
		t.Fatalf("unexpected rename result: %+v", res)
	}
	if !strings.Contains(res.SummaryMessage, "跳过 1 篇已封存文档") {
		t.Fatalf("summary must explicitly report skipped sealed count, got %q", res.SummaryMessage)
	}
	if _, touched := written["exp/sealed.md"]; touched {
		t.Fatal("sealed document MUST NOT be written")
	}
}

func TestWave2A_FS019_ProgressiveTagsCapsuleAndAggregate(t *testing.T) {
	sh := &Shell{
		VaultTagsByPath: map[string][]string{
			"a.md": {"assay/elisa", "wb"},
			"b.md": {"assay/qpcr"},
			"c.md": {"assay"},
		},
	}
	stats := AggregateTagCounts(sh.VaultTagsByPath)
	if len(stats) == 0 || stats[0].Tag != "assay" || stats[0].Count != 3 || stats[0].DirectCnt != 1 {
		t.Fatalf("expected rolled-up #assay count=3 direct=1, got %+v", stats)
	}

	capState := &TagsCapsuleState{}
	if !capState.Toggle() || !capState.Expanded {
		t.Fatal("expected capsule toggle to expand")
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderTagsCapsule(theme.GetTokens(c.Theme()), capState, nil)
	}, 320, 200)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("#assay") || !tt.HasText("#assay/elisa") {
		t.Fatalf("expected expanded capsule to show tags, got %q", tt.Texts())
	}
}

func TestWave2A_FS020_PluginHealthTimeoutAndExternalConfirmGate(t *testing.T) {
	reg := pluginsdk.NewRegistry(nil)
	extManifest := pluginsdk.Manifest{
		ID:              "org.example.slow-ext",
		Name:            "Slow External Plugin",
		Version:         "1.0.0",
		Category:        pluginsdk.CategoryUtility,
		Runtime:         pluginsdk.RuntimeNativeGo,
		ProtocolVersion: pluginsdk.ProtocolVersion,
		Permissions:     []pluginsdk.Permission{pluginsdk.PermSearchContribute, pluginsdk.PermSubprocess},
		Homepage:        "https://example.org/slow-ext",
		Contributions: pluginsdk.Contributions{
			Search: &pluginsdk.SearchContribution{TabKey: "slowext", TabLabel: "SlowExt"},
		},
	}
	extPlug := &stubSearchPlugin{
		manifest: extManifest,
		healthFn: func(ctx context.Context) pluginsdk.HealthStatus {
			<-ctx.Done()
			return pluginsdk.HealthStatus{State: pluginsdk.HealthReady, Summary: "late"}
		},
	}
	if err := reg.Register(extPlug); err != nil {
		t.Fatalf("register external plugin: %v", err)
	}

	builtinManifest := pluginsdk.Manifest{
		ID:              "com.asterlab.builtin-demo",
		Name:            "Builtin Demo",
		Version:         "1.0.0",
		Category:        pluginsdk.CategoryUtility,
		Runtime:         pluginsdk.RuntimeNativeGo,
		ProtocolVersion: pluginsdk.ProtocolVersion,
	}
	builtinPlug := &stubSearchPlugin{manifest: builtinManifest}
	if err := reg.Register(builtinPlug); err != nil {
		t.Fatalf("register builtin plugin: %v", err)
	}

	sh := &Shell{}
	sh.SetPluginRegistry(reg)
	sh.SetPluginOrigin(extManifest.ID, pluginhost.OriginExternal)

	// Override shell health cache timeout for fast deterministic test.
	st := sh.pluginHostState()
	st.mu.Lock()
	st.healthCache = pluginhost.NewHealthProbeCache(60 * time.Millisecond)
	st.mu.Unlock()

	// 1. Non-blocking health check returns immediately; settles as HealthDegraded after timeout.
	start := time.Now()
	h0 := sh.cachedPluginHealth(extManifest.ID)
	if elapsed := time.Since(start); elapsed > 25*time.Millisecond {
		t.Fatalf("cachedPluginHealth blocked UI thread for %v", elapsed)
	}
	if h0.State != pluginsdk.HealthDormant {
		t.Fatalf("expected initial non-blocking dormant/checking state, got %+v", h0)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if snap, ok := st.healthCache.Cached(extManifest.ID); ok && !snap.Checking {
			if snap.Status.State != pluginsdk.HealthDegraded {
				t.Fatalf("expected degraded timeout health, got %+v", snap.Status)
			}
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// 2. Built-in plugin enables directly without confirmation.
	needsConfirm, err := sh.RequestEnablePlugin(builtinManifest, true)
	if needsConfirm || err != nil || !builtinPlug.Enabled() {
		t.Fatalf("expected builtin plugin direct enable, got needsConfirm=%v err=%v enabled=%v", needsConfirm, err, builtinPlug.Enabled())
	}

	// 3. External plugin requires first-enable permission confirmation.
	needsConfirm, err = sh.RequestEnablePlugin(extManifest, true)
	if !needsConfirm || !errors.Is(err, pluginhost.ErrPermissionConfirmRequired) || extPlug.Enabled() {
		t.Fatalf("expected external plugin confirm gate, got needsConfirm=%v err=%v enabled=%v", needsConfirm, err, extPlug.Enabled())
	}
	if sh.PendingPluginConfirmID() != extManifest.ID {
		t.Fatalf("expected pending confirm id %q, got %q", extManifest.ID, sh.PendingPluginConfirmID())
	}

	// 4. After explicit confirmation, external plugin enables cleanly.
	if err := sh.ConfirmAndEnablePlugin(extManifest.ID); err != nil {
		t.Fatalf("ConfirmAndEnablePlugin failed: %v", err)
	}
	if !extPlug.Enabled() || sh.PendingPluginConfirmID() != "" {
		t.Fatal("expected external plugin enabled and confirmation cleared")
	}

	// 5. Generic missing-core card must not hardcode paperforge.
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.renderPluginMissingCoreCard(theme.GetTokens(c.Theme()), extManifest, pluginsdk.HealthStatus{
			State:      pluginsdk.HealthMissingBinary,
			Summary:    "未安装 slow-ext-core",
			Detail:     "请安装 slow-ext-core 后重试。",
			BinaryPath: "/usr/local/bin/slow-ext-core",
		}, 16)
	}, 640, 400)
	defer tt.Close()
	tt.Frame()
	allText := strings.ToLower(strings.Join(tt.Texts(), " "))
	if strings.Contains(allText, "paperforge") {
		t.Fatalf("missing core card MUST NOT hardcode paperforge: %q", tt.Texts())
	}
	if !strings.Contains(allText, "slow-ext-core") {
		t.Fatalf("expected plugin-specific binary name in missing core card: %q", tt.Texts())
	}
}

func TestWave2A_FE021_LayeredModalEscReturnsToSettings(t *testing.T) {
	sh := &Shell{
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "asternous"},
	}

	// Push Settings base layer + /model + /login nested layers.
	sh.layerArbiter().Register(LayerSpec{
		ID:   SettingsLayerID,
		Tier: TierModalMain,
		OnDismiss: func() bool {
			sh.CloseSettings()
			return true
		},
	}, true)

	modelClosed, loginClosed := false, false
	sh.OpenSettingsNestedModal("/model", func() { modelClosed = true })
	sh.OpenSettingsNestedModal("/login", func() { loginClosed = true })

	if !sh.IsSettingsNestedModalOpen("/model") || !sh.IsSettingsNestedModalOpen("/login") {
		t.Fatal("expected both /model and /login nested layers open")
	}

	// 1st Esc pops ONLY /login; Settings and /model stay open.
	if !sh.handleSettingsEscape() {
		t.Fatal("expected 1st Esc to consume /login")
	}
	if !loginClosed || modelClosed || !sh.VaultSettingsOpen {
		t.Fatalf("1st Esc state mismatch: loginClosed=%v modelClosed=%v settingsOpen=%v", loginClosed, modelClosed, sh.VaultSettingsOpen)
	}

	// 2nd Esc pops /model; Settings stays open!
	if !sh.handleSettingsEscape() {
		t.Fatal("expected 2nd Esc to consume /model")
	}
	if !modelClosed || !sh.VaultSettingsOpen {
		t.Fatalf("2nd Esc state mismatch: modelClosed=%v settingsOpen=%v", modelClosed, sh.VaultSettingsOpen)
	}

	// Plugin detail drill-down unwinds to plugin list before closing Settings.
	sh.SettingsView.Category = "plugins"
	sh.selectedSettingsPluginID = "org.example.demo"
	if !sh.handleSettingsEscape() {
		t.Fatal("expected plugin detail Esc to unwind back to plugin list")
	}
	if sh.selectedSettingsPluginID != "" || !sh.VaultSettingsOpen {
		t.Fatalf("expected plugin detail cleared while Settings remains open, sel=%q open=%v", sh.selectedSettingsPluginID, sh.VaultSettingsOpen)
	}

	// Final Esc closes Settings itself.
	if !sh.handleSettingsEscape() {
		t.Fatal("expected final Esc to close Settings")
	}
	if sh.VaultSettingsOpen {
		t.Fatal("expected Settings closed on final Esc")
	}
}

func TestWave2A_FE021_AppAndVaultPrefsLayeringAndMigration(t *testing.T) {
	glassTrue := true
	glassFalse := false
	app := AppPrefs{
		SchemaVersion:   1,
		ThemeSource:     "dark",
		ThemePreset:     "aurora", // legacy name -> migrates to paper
		LiquidGlass:     &glassTrue,
		TextScale:       1.1,
		Density:         "comfortable",
		DefaultOpenMode: "read", // legacy -> migrates to run
		Hotkeys: map[string]string{
			"split.right": `Ctrl+\`,
			"nav.search":  "Ctrl+Shift+F",
		},
	}
	vault := VaultPrefsOverride{
		ThemePreset:        theme.PresetWarm,
		LiquidGlass:        &glassFalse,
		DefaultPlateFormat: 384,
		DefaultExcessPct:   15,
		TemplateFolder:     "SOP模板",
		Hotkeys: map[string]string{
			"nav.search": "Ctrl+Alt+F",
		},
	}

	eff := MergePreferences(app, vault)
	if eff.ThemeSource != "dark" {
		t.Fatalf("expected App themeSource 'dark', got %q", eff.ThemeSource)
	}
	if eff.ThemePreset != theme.PresetWarm {
		t.Fatalf("expected Vault override themePreset 'warm', got %q", eff.ThemePreset)
	}
	if eff.LiquidGlass {
		t.Fatal("expected Vault override liquidGlass=false")
	}
	if eff.DefaultOpenMode != "run" {
		t.Fatalf("expected legacy 'read' migrated to 'run', got %q", eff.DefaultOpenMode)
	}
	if eff.DefaultPlateFormat != 384 || eff.DefaultExcessPct != 15 || eff.TemplateFolder != "SOP模板" {
		t.Fatalf("unexpected vault-specific prefs: %+v", eff)
	}
	if eff.Hotkeys["split.right"] != `Ctrl+\` || eff.Hotkeys["nav.search"] != "Ctrl+Alt+F" {
		t.Fatalf("unexpected merged hotkeys: %+v", eff.Hotkeys)
	}

	// Verify unknown future fields survive round-trip and legacy preset migrates.
	raw := []byte(`{"schemaVersion":1,"themePreset":"obsidian","futureFlag":{"enabled":true}}`)
	decoded, err := UnmarshalAppPrefs(raw)
	if err != nil {
		t.Fatalf("UnmarshalAppPrefs failed: %v", err)
	}
	if decoded.ThemePreset != theme.PresetPaper {
		t.Fatalf("expected obsidian migrated to paper, got %q", decoded.ThemePreset)
	}
	encoded, err := MarshalAppPrefs(decoded)
	if err != nil {
		t.Fatalf("MarshalAppPrefs failed: %v", err)
	}
	var check map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &check); err != nil {
		t.Fatalf("re-unmarshal failed: %v", err)
	}
	var futureFlag struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(check["futureFlag"], &futureFlag); err != nil || !futureFlag.Enabled {
		t.Fatalf("unknown field lost on round-trip: %s (err=%v)", string(encoded), err)
	}

	// Verify Ctrl+\ round-trips via formatKeyShortcutAccelerator (FE-2026-021 G-021-3).
	ks := ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyBackslash}
	if acc := formatKeyShortcutAccelerator(ks); !strings.Contains(acc, `\`) {
		t.Fatalf("expected Ctrl+\\ accelerator to preserve backslash, got %q", acc)
	}
}
