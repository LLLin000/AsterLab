package nlengine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/LLLin000/AsterNous/pkg/aci"
)

func TestSemanticAdvisorUnavailableDoesNotSilentlySubstituteKeyword(t *testing.T) {
	ctx := context.Background()
	cat := aci.ToolCatalog()
	cands := make([]aci.ToolRankItem, 0, len(cat))
	for _, e := range cat {
		cands = append(cands, aci.ToolRankItem{ToolName: e.ToolName, Component: e.Components[0], Examples: e.Examples})
	}

	adv := OpenSemanticAdvisor(filepath.Join(t.TempDir(), "missing-bundle"))
	if adv.ONNXLoaded() {
		t.Fatal("expected ONNXLoaded=false when bundle is missing")
	}
	if adv.Available() {
		t.Fatal("expected Available()=false when ONNX bundle is unavailable")
	}
	if adv.Name() != "nl-router-unavailable" {
		t.Fatalf("unexpected Name()=%q, want nl-router-unavailable", adv.Name())
	}
	if ranked := adv.RankTools(ctx, "standard curve BCA", cands, 3); ranked != nil {
		t.Fatalf("expected nil RankTools when ONNX unavailable (must not silently substitute KeywordAdvisor), got %+v", ranked)
	}
	if located := adv.LocateObjects(ctx, "plate", "", []aci.ObjectLocateHint{{ObjectID: "p1", Kind: "plate", Title: "Plate 1"}}, 1); located != nil {
		t.Fatalf("expected nil LocateObjects when ONNX unavailable, got %+v", located)
	}
	if ex := adv.RecommendExamples(ctx, "fit_standard_curve", "BCA", 1); ex != nil {
		t.Fatalf("expected nil RecommendExamples when ONNX unavailable, got %+v", ex)
	}

	// Explicit keyword fallback opt-in remains available when requested.
	kwAdv := OpenKeywordSemanticAdvisor(filepath.Join(t.TempDir(), "missing-bundle"))
	if !kwAdv.Available() {
		t.Fatal("expected Available()=true when keyword fallback is explicitly opted in")
	}
	if kwAdv.Name() != "nl-router-keyword" {
		t.Fatalf("unexpected Name()=%q for opt-in keyword mode", kwAdv.Name())
	}
	kwRank := kwAdv.RankTools(ctx, "standard curve BCA", cands, 3)
	if len(kwRank) != 3 || kwRank[0].ToolName != "fit_standard_curve" {
		t.Fatalf("expected fit_standard_curve top-1 in opt-in keyword mode, got %+v", kwRank)
	}

	// Toggling SetKeywordFallback dynamically updates Available().
	adv.SetKeywordFallback(true)
	if !adv.Available() {
		t.Fatal("expected Available()=true after SetKeywordFallback(true)")
	}
	adv.SetKeywordFallback(false)
	if adv.Available() {
		t.Fatal("expected Available()=false after SetKeywordFallback(false)")
	}
}

func TestResolveUnixORTLibraryPathDiscovery(t *testing.T) {
	tmp := t.TempDir()

	// 1. macOS dylib discovery in bundleDir and Frameworks
	bundleDir := filepath.Join(tmp, "bundle")
	if err := os.MkdirAll(bundleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	macDylib := filepath.Join(bundleDir, "libonnxruntime.dylib")
	if err := os.WriteFile(macDylib, []byte("dylib"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveUnixORTLibraryPath("darwin", bundleDir, "", "", "", ""); got != macDylib {
		t.Fatalf("darwin bundle discovery = %q, want %q", got, macDylib)
	}

	// Env override wins over bundleDir
	envLib := filepath.Join(tmp, "override", "libonnxruntime.dylib")
	if err := os.MkdirAll(filepath.Dir(envLib), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envLib, []byte("override"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveUnixORTLibraryPath("darwin", bundleDir, "", envLib, "", ""); got != envLib {
		t.Fatalf("darwin env override = %q, want %q", got, envLib)
	}

	// 2. Linux .so and versioned .so.* discovery via LD_LIBRARY_PATH
	ldDir := filepath.Join(tmp, "ld")
	if err := os.MkdirAll(ldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	versionedSO := filepath.Join(ldDir, "libonnxruntime.so.1.19.2")
	if err := os.WriteFile(versionedSO, []byte("elf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveUnixORTLibraryPath("linux", "", "", "", ldDir, ""); got != versionedSO {
		t.Fatalf("linux versioned .so discovery = %q, want %q", got, versionedSO)
	}

	unversionedSO := filepath.Join(ldDir, "libonnxruntime.so")
	if err := os.WriteFile(unversionedSO, []byte("elf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveUnixORTLibraryPath("linux", "", "", "", ldDir, ""); got != unversionedSO {
		t.Fatalf("linux unversioned .so discovery = %q, want %q", got, unversionedSO)
	}

	// 3. Missing returns empty string cleanly
	if got := resolveUnixORTLibraryPath("linux", filepath.Join(tmp, "none"), "", "", "", ""); got != "" {
		t.Fatalf("expected empty path when ORT missing, got %q", got)
	}
}
