package pluginhost

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterLab/pluginsdk"
)

func TestSlotAllowedForTransportDecouplesStdioRPC(t *testing.T) {
	// stdio_rpc / asterlink allow decoupled slots
	for _, slot := range []SlotKind{SlotSearch, SlotCommand, SlotURI, SlotAIResource, SlotAIReference, SlotDeclarativeSettings} {
		if !SlotAllowedForTransport("stdio_rpc", slot) {
			t.Fatalf("expected stdio_rpc to allow slot %q", slot)
		}
	}
	// stdio_rpc / asterlink MUST NOT expose native render tree
	for _, tr := range []string{"stdio_rpc", "asterlink"} {
		for _, slot := range []SlotKind{SlotNativeSidebar, SlotNativeRenderTree} {
			if SlotAllowedForTransport(tr, slot) {
				t.Fatalf("transport %q must NOT allow native UI slot %q", tr, slot)
			}
		}
	}
	// native_go keeps native sidebar allowed
	if !SlotAllowedForTransport("native_go", SlotNativeSidebar) {
		t.Fatal("expected native_go to allow SlotNativeSidebar")
	}
}

func TestBuildRegistryEntryChecksMinHostVersionAndStripsNativeSidebar(t *testing.T) {
	m := pluginsdk.Manifest{
		ID:              "org.example.zotero-bridge",
		Name:            "Zotero Bridge",
		Version:         "1.0.0",
		ProtocolVersion: pluginsdk.ProtocolVersion,
		MinHostVersion:  "2.0.0",
		Contributions: pluginsdk.Contributions{
			Sidebar: &pluginsdk.SidebarContribution{Title: "Zotero"},
			Search:  &pluginsdk.SearchContribution{TabKey: "zot", TabLabel: "Zotero"},
		},
	}
	ent := BuildRegistryEntry(m, "stdio_rpc", "/plugins/zotero/plugin.json", "1.2.0")
	if ent.Origin != OriginExternal {
		t.Fatalf("expected external origin, got %q", ent.Origin)
	}
	if ent.MinHostErr == nil {
		t.Fatal("expected MinHostVersion incompatibility error")
	}
	for _, s := range ent.Slots {
		if s == SlotNativeSidebar || s == SlotNativeRenderTree {
			t.Fatalf("stdio_rpc entry must strip native UI slot %q", s)
		}
	}
}

func TestBuildMissingCoreInfoIsGenericNotHardcoded(t *testing.T) {
	m := pluginsdk.Manifest{
		ID:       "org.example.spectra",
		Name:     "Spectra Analyzer",
		Homepage: "https://example.org/spectra",
	}
	h := pluginsdk.HealthStatus{
		State:      pluginsdk.HealthMissingBinary,
		Summary:    "未安装 spectra-engine",
		Detail:     "请将 spectra-engine 放入 ~/.spectra/bin 或设置 SPECTRA_ENGINE_BIN",
		BinaryPath: "/opt/bin/spectra-engine",
	}
	info := BuildMissingCoreInfo(m, h)
	if info.BinaryName != "spectra-engine" {
		t.Fatalf("expected spectra-engine, got %q", info.BinaryName)
	}
	if strings.Contains(strings.ToLower(info.Summary+info.Detail+info.BinaryName), "paperforge") {
		t.Fatalf("missing core info must NOT hardcode paperforge: %+v", info)
	}
	if info.DownloadURL != "https://example.org/spectra/releases" {
		t.Fatalf("unexpected download url: %q", info.DownloadURL)
	}
}

func TestPermissionConfirmGateExternalOnly(t *testing.T) {
	gate := NewPermissionConfirmGate()
	if gate.NeedsConfirmation("com.asterlab.paperforge", OriginBuiltin) {
		t.Fatal("builtin plugin should not require confirmation prompt")
	}
	if !gate.NeedsConfirmation("org.example.tool", OriginExternal) {
		t.Fatal("external plugin must require first-enable permission confirmation")
	}
	gate.Confirm("org.example.tool")
	if gate.NeedsConfirmation("org.example.tool", OriginExternal) {
		t.Fatal("confirmed external plugin should bypass prompt")
	}
	gate.Revoke("org.example.tool")
	if !gate.NeedsConfirmation("org.example.tool", OriginExternal) {
		t.Fatal("revoked external plugin must require confirmation again")
	}
}

func TestHealthProbeCacheNonBlockingTimeout(t *testing.T) {
	cache := NewHealthProbeCache(60 * time.Millisecond)
	updated := make(chan HealthSnapshot, 1)

	start := time.Now()
	cache.RefreshAsync(context.Background(), "org.example.slow", func(ctx context.Context) pluginsdk.HealthStatus {
		<-ctx.Done()
		time.Sleep(80 * time.Millisecond)
		return pluginsdk.HealthStatus{State: pluginsdk.HealthReady, Summary: "too late"}
	}, func(snap HealthSnapshot) {
		updated <- snap
	})
	if elapsed := time.Since(start); elapsed > 20*time.Millisecond {
		t.Fatalf("RefreshAsync blocked caller for %v", elapsed)
	}

	// Immediate cached read shows non-blocking checking state.
	if snap, ok := cache.Cached("org.example.slow"); !ok || !snap.Checking {
		t.Fatalf("expected immediate checking snapshot, got ok=%v snap=%+v", ok, snap)
	}

	select {
	case snap := <-updated:
		if snap.Status.State != pluginsdk.HealthDegraded {
			t.Fatalf("expected degraded timeout status, got %+v", snap.Status)
		}
		if snap.Checking {
			t.Fatal("expected Checking=false after timeout")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for async health timeout callback")
	}
}
