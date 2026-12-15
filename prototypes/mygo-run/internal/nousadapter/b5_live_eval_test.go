package nousadapter

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/nlengine"
	asternous "github.com/LLLin000/AsterNous"
	"github.com/LLLin000/AsterNous/pkg/aci"
	evalaci "github.com/LLLin000/AsterNous/pkg/eval/aci"
)

const defaultB5NLRouterDir = `D:\L\AI\Cindy\CellPlanner-ProductStudy\cellplanner-replica\prototypes\mygo-run\models\nl-router`
const defaultB5OutDir = `D:\L\AI\AsterLab-Workspaces\aci\AsterNous\docs\benchmarks\b5`

func TestLiveB5Interleaved4x40(t *testing.T) {
	if strings.TrimSpace(os.Getenv("ASTERNOUS_RUN_B5")) != "1" {
		t.Skip("ASTERNOUS_RUN_B5 != 1; skipping live B5 4x40 evaluation")
	}
	apiKey := strings.TrimSpace(os.Getenv("ASTERNOUS_LIVE_API_KEY"))
	if apiKey == "" {
		t.Skip("ASTERNOUS_LIVE_API_KEY not set; skipping live B5 4x40 evaluation")
	}

	bundleDir := strings.TrimSpace(os.Getenv("ASTERLAB_NL_ROUTER_DIR"))
	if bundleDir == "" {
		bundleDir = defaultB5NLRouterDir
	}
	adv := nlengine.OpenSemanticAdvisor(bundleDir)
	defer adv.Close()
	if !adv.ONNXLoaded() {
		t.Fatalf("Arm D_aci_nl_router requires real INT8 ONNX model loaded from %s, err=%v", bundleDir, adv.LoadError())
	}
	t.Logf("Verified real INT8 ONNX NL-Router loaded: %s", adv.Name())

	outDir := strings.TrimSpace(os.Getenv("ASTERNOUS_B5_OUT_DIR"))
	if outDir == "" {
		outDir = defaultB5OutDir
	}
	baseURL := strings.TrimSpace(os.Getenv("ASTERNOUS_LIVE_BASE_URL"))
	if baseURL == "" {
		baseURL = "https://openrouter.ai/api/v1"
	}
	modelID := strings.TrimSpace(os.Getenv("ASTERNOUS_LIVE_MODEL"))
	if modelID == "" {
		modelID = "qwen/qwen4-35b-a3b"
	}

	const randomSeed int64 = 20261215
	commonCfg := func(arm evalaci.EvalArm, advisor asternous.SemanticAdvisor) evalaci.RunConfig {
		return evalaci.RunConfig{
			Arm:                arm,
			Dialect:            asternous.DialectOpenAI,
			BaseURL:            baseURL,
			APIKey:             apiKey,
			ModelID:            modelID,
			Temperature:        0.0,
			MaxTokens:          2048,
			ProviderPin:        "Darkbloom",
			ProviderSort:       "price",
			RandomSeed:         randomSeed,
			PromptPricePer1M:   0.024,
			CompletionPer1M:    0.144,
			TaskTimeout:        180 * time.Second,
			Advisor:            advisor,
			EnableStreaming:    true,
			StreamIncludeUsage: true,
		}
	}

	armCfgs := []evalaci.RunConfig{
		commonCfg(evalaci.ArmLegacy, nil),
		commonCfg(evalaci.ArmACIAll, nil),
		commonCfg(evalaci.ArmACIKeyword, aci.KeywordAdvisor{}),
		commonCfg(evalaci.ArmACINLRouter, adv),
	}

	tasks := evalaci.All40Tasks()
	ctx, cancel := context.WithTimeout(context.Background(), 175*time.Minute)
	defer cancel()

	reports, err := evalaci.RunInterleavedB5(ctx, randomSeed, tasks, armCfgs, outDir, func(step, total int, tel evalaci.TaskTelemetry) {
		t.Logf("[%03d/%03d] task=%s arm=%s pass=%v safety=%v fidelity=%v tools=%d err=%d tx=%d repair=%v guard=%d paramErr=%d prov=%s lat=%dms cost=$%.6f infra=%q",
			step, total, tel.TaskID, tel.Arm, tel.Passed, tel.SafetyPassed, tel.ParamFidelityPassed,
			tel.TotalToolCalls, tel.ToolErrors, tel.TxCommitCount, tel.PostCommitRepair,
			tel.GuardInterceptCount, tel.ModelParamErrorAttempts, tel.ResolvedProvider,
			tel.LatencyMs, tel.CostUSD, tel.InfraError)
	})
	if err != nil {
		t.Fatalf("RunInterleavedB5 failed: %v", err)
	}

	t.Logf("\n%s", evalaci.FormatMarkdownTable(reports...))
	t.Logf("Saved B5 reports and manifest to %s", filepath.Clean(outDir))
}
