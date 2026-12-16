package nousadapter

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"asterlab-mygo-prototype/internal/nlengine"
	"github.com/LLLin000/AsterNous/pkg/aci"
)

const realLocalNLRouterDir = `D:\L\AI\Cindy\CellPlanner-ProductStudy\cellplanner-replica\prototypes\mygo-run\models\nl-router`

func TestB3RealONNXNLRouterAndMissingFallback(t *testing.T) {
	ctx := context.Background()
	cat := aci.ToolCatalog()
	cands := make([]aci.ToolRankItem, 0, len(cat))
	for _, e := range cat {
		cands = append(cands, aci.ToolRankItem{ToolName: e.ToolName, Component: e.Components[0], Examples: e.Examples})
	}

	// 1. Missing model dir -> Available() MUST be false (Harness degrades cleanly to ACIFull).
	// Explicit opt-in via OpenKeywordSemanticAdvisor still provides lexical ranking.
	missingDir := filepath.Join(t.TempDir(), "does-not-exist")
	missingAdv := nlengine.OpenSemanticAdvisor(missingDir)
	if missingAdv.ONNXLoaded() {
		t.Fatal("expected ONNXLoaded=false for missing directory")
	}
	if missingAdv.Available() {
		t.Fatal("expected Available=false when ONNX files are missing so Harness falls back to ACIFull")
	}
	kwAdv := nlengine.OpenKeywordSemanticAdvisor(missingDir)
	if !kwAdv.Available() {
		t.Fatal("expected Available=true when explicit keyword fallback is opted in")
	}
	fbRank := kwAdv.RankTools(ctx, "standard curve BCA unknown", cands, 3)
	if len(fbRank) != 3 || fbRank[0].ToolName != "fit_standard_curve" {
		t.Fatalf("expected fit_standard_curve top-1 in explicit keyword fallback, got %+v", fbRank)
	}

	// 2. Real INT8 ONNX model bundle verification (if present on machine).
	if _, err := os.Stat(filepath.Join(realLocalNLRouterDir, "manifest.json")); err != nil {
		t.Skipf("real NL-Router bundle not present at %s: %v", realLocalNLRouterDir, err)
	}
	adv := nlengine.OpenSemanticAdvisor(realLocalNLRouterDir)
	defer adv.Close()
	if !adv.ONNXLoaded() {
		t.Fatalf("expected real INT8 ONNX NL-Router to load from %s, err=%v", realLocalNLRouterDir, adv.LoadError())
	}
	t.Logf("Loaded real INT8 ONNX NL-Router: %s", adv.Name())

	queries := []struct {
		query string
		want  string
	}{
		{"Fit a BCA protein standard curve and back-calculate unknown samples", "fit_standard_curve"},
		{"Plan a 6-step 2-fold serial dilution ladder", "serial_dilution"},
		{"Count cells on hemocytometer and calculate seeding suspension volume", "calculate_seeding"},
		{"Prepare 1:200 primary antibody working solution", "prepare_solution"},
	}
	for _, q := range queries {
		ranked := adv.RankTools(ctx, q.query, cands, 3)
		foundInTop3 := false
		for _, r := range ranked {
			if r.ToolName == q.want {
				foundInTop3 = true
				break
			}
		}
		t.Logf("Query %q -> Top-3: [%s (%.3f), %s (%.3f), %s (%.3f)]",
			q.query, ranked[0].ToolName, ranked[0].Score, ranked[1].ToolName, ranked[1].Score, ranked[2].ToolName, ranked[2].Score)
		if !foundInTop3 {
			t.Fatalf("expected %q in Top-3 for %q, got %+v", q.want, q.query, ranked)
		}
	}

	// 3. Object location with ActiveSelection disambiguation via real ONNX advisor.
	objs := []aci.ObjectLocateHint{
		{ObjectID: "plate-bca", Kind: "plate", Title: "BCA Assay Plate"},
		{ObjectID: "plate-cck8", Kind: "plate", Title: "CCK-8 Viability Plate"},
	}
	located := adv.LocateObjects(ctx, "viability assay plate", "plate-cck8", objs, 2)
	if len(located) != 2 || located[0].ObjectID != "plate-cck8" {
		t.Fatalf("expected plate-cck8 top-1 with active selection, got %+v", located)
	}
}
