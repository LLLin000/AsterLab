package shell

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LLLin000/AsterUI/agent"
)

func TestNousOnTimerActionStartPauseResumeResetAndPersist(t *testing.T) {
	vaultDir := t.TempDir()
	s := &Shell{VaultPathInput: vaultDir}
	dp := s.nousDocProvider()

	// 1. Start 300s countdown: must set BaseRemSec and StartedAt BEFORE Running=true.
	if err := dp.OnTimerAction("start", "bench-timer", 300, ""); err != nil {
		t.Fatalf("OnTimerAction start: %v", err)
	}
	if !s.BenchTimer.Initialized || !s.BenchTimer.Running {
		t.Fatalf("expected BenchTimer Initialized & Running, got %+v", s.BenchTimer)
	}
	if s.BenchTimer.TotalSec != 300 || s.BenchTimer.RemainingSec != 300 || s.BenchTimer.BaseRemSec != 300 {
		t.Fatalf("expected Total/Remaining/BaseRem=300, got total=%d rem=%d base=%d",
			s.BenchTimer.TotalSec, s.BenchTimer.RemainingSec, s.BenchTimer.BaseRemSec)
	}
	if s.BenchTimer.StartedAt.IsZero() {
		t.Fatal("expected StartedAt to be non-zero on start")
	}

	// Simulate 12 seconds elapsed and verify ActiveTimers + pause clamping.
	s.BenchTimer.StartedAt = time.Now().Add(-12 * time.Second)
	timers := dp.ActiveTimers()
	if len(timers) != 1 || timers[0].ID != "bench-timer" || timers[0].Status != "running" {
		t.Fatalf("unexpected ActiveTimers: %+v", timers)
	}
	if timers[0].RemainingSec < 286 || timers[0].RemainingSec > 289 {
		t.Fatalf("expected live RemainingSec around 288s, got %d", timers[0].RemainingSec)
	}

	// 2. Pause must recompute RemainingSec & BaseRemSec, clear StartedAt, set Running=false.
	if err := dp.OnTimerAction("pause", "bench-timer", 0, ""); err != nil {
		t.Fatalf("OnTimerAction pause: %v", err)
	}
	if s.BenchTimer.Running {
		t.Fatal("expected Running=false after pause")
	}
	if !s.BenchTimer.StartedAt.IsZero() {
		t.Fatalf("expected StartedAt cleared on pause, got %v", s.BenchTimer.StartedAt)
	}
	if s.BenchTimer.RemainingSec < 286 || s.BenchTimer.RemainingSec > 289 {
		t.Fatalf("expected RemainingSec around 288s after pause, got %d", s.BenchTimer.RemainingSec)
	}
	if s.BenchTimer.BaseRemSec != s.BenchTimer.RemainingSec {
		t.Fatalf("expected BaseRemSec==RemainingSec (%d), got %d", s.BenchTimer.RemainingSec, s.BenchTimer.BaseRemSec)
	}
	pausedRem := s.BenchTimer.RemainingSec

	// 3. Resume must preserve paused remaining seconds and stamp fresh StartedAt.
	if err := dp.OnTimerAction("resume", "bench-timer", 0, ""); err != nil {
		t.Fatalf("OnTimerAction resume: %v", err)
	}
	if !s.BenchTimer.Running || s.BenchTimer.StartedAt.IsZero() {
		t.Fatalf("expected Running=true and non-zero StartedAt on resume, got %+v", s.BenchTimer)
	}
	if s.BenchTimer.BaseRemSec != pausedRem {
		t.Fatalf("expected BaseRemSec=%d on resume, got %d", pausedRem, s.BenchTimer.BaseRemSec)
	}

	// Verify persisted state reloads cleanly as running (not expired to 0!).
	statePath := filepath.Join(vaultDir, ".asterlab", "bench_timer.json")
	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("expected bench_timer.json persisted: %v", err)
	}
	s2 := &Shell{VaultPathInput: vaultDir}
	s2.loadBenchTimerState()
	if !s2.BenchTimer.Running || s2.BenchTimer.RemainingSec < pausedRem-3 {
		t.Fatalf("expected reloaded timer running with ~%ds remaining, got %+v", pausedRem, s2.BenchTimer)
	}

	// 4. Stop after overrun must clamp RemainingSec to 0.
	s.BenchTimer.StartedAt = time.Now().Add(-600 * time.Second)
	if err := dp.OnTimerAction("stop", "bench-timer", 0, ""); err != nil {
		t.Fatalf("OnTimerAction stop: %v", err)
	}
	if s.BenchTimer.Running || s.BenchTimer.RemainingSec != 0 || s.BenchTimer.BaseRemSec != 0 || !s.BenchTimer.StartedAt.IsZero() {
		t.Fatalf("expected clamped zero paused state after stop overrun, got %+v", s.BenchTimer)
	}

	// 5. Reset restores TotalSec, RemainingSec, BaseRemSec, clears StartedAt and Running.
	if err := dp.OnTimerAction("reset", "bench-timer", 0, ""); err != nil {
		t.Fatalf("OnTimerAction reset: %v", err)
	}
	if s.BenchTimer.Running || !s.BenchTimer.StartedAt.IsZero() || s.BenchTimer.RemainingSec != 300 || s.BenchTimer.BaseRemSec != 300 {
		t.Fatalf("unexpected state after reset: %+v", s.BenchTimer)
	}
}

func TestNousOnAppActionVivariumOpenFileAndFocus(t *testing.T) {
	var wbCalls []string
	var openIntents []OpenExperimentIntent
	var focusedSteps []string
	var handledURIs []string

	s := &Shell{
		OnOpenWorkbench: func(toolID, subTarget string) {
			wbCalls = append(wbCalls, toolID+":"+subTarget)
		},
		OnOpenIntent: func(in OpenExperimentIntent) {
			openIntents = append(openIntents, in)
		},
		OnSelectOutlineStep: func(stepID string) {
			focusedSteps = append(focusedSteps, stepID)
		},
	}
	s.SetNousWorkspaceURIHandler(func(uri string) error {
		handledURIs = append(handledURIs, uri)
		return nil
	})
	dp := s.nousDocProvider()

	if err := dp.OnAppAction("navigate", "vivarium", nil); err != nil {
		t.Fatalf("OnAppAction vivarium: %v", err)
	}
	if len(wbCalls) != 1 || wbCalls[0] != "pantry:vivarium" {
		t.Fatalf("expected OpenWorkbench(pantry, vivarium), got %v", wbCalls)
	}

	if err := dp.OnAppAction("open_file", "proj/exp1.asterml", map[string]any{
		"step_id": "step-2",
		"mode":    "lab",
	}); err != nil {
		t.Fatalf("OnAppAction open_file: %v", err)
	}
	if len(openIntents) != 1 || openIntents[0].FilePath != "proj/exp1.asterml" || openIntents[0].StepID != "step-2" || openIntents[0].Mode != OpenModeLab {
		t.Fatalf("unexpected openIntents: %+v", openIntents)
	}

	if err := dp.OnAppAction("focus", "step-3", nil); err != nil {
		t.Fatalf("OnAppAction focus: %v", err)
	}
	if len(focusedSteps) != 1 || focusedSteps[0] != "step-3" {
		t.Fatalf("unexpected focusedSteps: %v", focusedSteps)
	}

	// Verify OnOpenCitation & OnZoomSVG wiring in both chat callback builders.
	var zoomedSVGs []string
	s.SetNousZoomSVGHandler(func(src string) {
		zoomedSVGs = append(zoomedSVGs, src)
	})
	cb := s.nousRootChatCallbacks()
	if cb.OnOpenCitation == nil {
		t.Fatal("expected OnOpenCitation wired in nousRootChatCallbacks")
	}
	if cb.OnZoomSVG == nil {
		t.Fatal("expected OnZoomSVG wired in nousRootChatCallbacks")
	}
	cb.OnOpenCitation(agent.CitationItem{URI: "pantry://item/p-1"})
	cb.OnZoomSVG("<svg></svg>")
	if len(handledURIs) != 1 || handledURIs[0] != "pantry://item/p-1" {
		t.Fatalf("expected URI forwarded to workspace URI handler, got %v", handledURIs)
	}
	if len(zoomedSVGs) != 1 || zoomedSVGs[0] != "<svg></svg>" {
		t.Fatalf("expected SVG forwarded to zoom handler, got %v", zoomedSVGs)
	}

	// Verify OnWorkspaceMutated delegation.
	var mutated []string
	s.SetNousWorkspaceMutatedHandler(func(scheme, id string) {
		mutated = append(mutated, scheme+":"+id)
	})
	dp.OnWorkspaceMutated("pantry", "p-1")
	if len(mutated) != 1 || mutated[0] != "pantry:p-1" {
		t.Fatalf("expected OnWorkspaceMutated delegated, got %v", mutated)
	}
}

func TestNousOnActTierAutoRoutingAndApprovalGuard(t *testing.T) {
	vaultDir := t.TempDir()
	var openedURIs []string
	var wbCalls []string
	var prefilled []ExternalReagentPreview

	s := &Shell{
		VaultPathInput: vaultDir,
		OnOpenWorkbench: func(toolID, subTarget string) {
			wbCalls = append(wbCalls, toolID+":"+subTarget)
		},
		OnPrefillNewReagent: func(p ExternalReagentPreview) {
			prefilled = append(prefilled, p)
		},
	}
	s.SetNousWorkspaceURIHandler(func(uri string) error {
		openedURIs = append(openedURIs, uri)
		return nil
	})

	cb := s.nousRootChatCallbacks()
	if cb.OnAct == nil {
		t.Fatal("expected OnAct wired in nousRootChatCallbacks")
	}

	// 1. ui.open -> routes through WorkspaceBus -> OnAppAction -> HandleWorkspaceURI
	cb.OnAct("ui.open", "calendar://upcoming", nil)
	if len(openedURIs) != 1 || openedURIs[0] != "calendar://upcoming" {
		t.Fatalf("expected ui.open to route calendar://upcoming, got %v", openedURIs)
	}

	// 2. ui.select -> highlights vivarium cages & opens vivarium workbench + calm toast
	cb.OnAct("ui.select", "vivarium://cages/C-101,C-102", map[string]any{"cages": []string{"C-101", "C-102"}})
	if len(wbCalls) == 0 || wbCalls[len(wbCalls)-1] != "pantry:vivarium" {
		t.Fatalf("expected ui.select vivarium to open pantry:vivarium, got %v", wbCalls)
	}
	if s.Toasts == nil || s.Toasts.Len() == 0 {
		t.Fatal("expected calm top-right toast after ui.select")
	}

	// 3. ui.prefill_new -> invokes OnPrefillNewReagent with reagent card params
	cb.OnAct("ui.prefill_new", "pantry://items", map[string]any{
		"from_reagent": "reagent://ab15580",
		"name":         "Anti-Ki67 Antibody",
		"vendor":       "Abcam",
		"catalog_no":   "ab15580",
	})
	if len(prefilled) != 1 || prefilled[0].CatalogNo != "ab15580" || prefilled[0].Vendor != "Abcam" || prefilled[0].Name != "Anti-Ki67 Antibody" {
		t.Fatalf("expected prefilled reagent preview, got %+v", prefilled)
	}

	// 4. timer.start -> starts live BenchTimer with total_min from timer_plan card (BaseRemSec & StartedAt set!)
	cb.OnAct("timer.start", "timer://bench", map[string]any{
		"title":     "Blocking + Incubation",
		"total_min": 25.0,
	})
	if !s.BenchTimer.Running || s.BenchTimer.TotalSec != 1500 || s.BenchTimer.BaseRemSec != 1500 || s.BenchTimer.StartedAt.IsZero() {
		t.Fatalf("expected live BenchTimer started for 1500s, got %+v", s.BenchTimer)
	}

	// 5. Approval-required action (e.g. vault.seal) MUST NOT auto-commit on direct card click
	prevToastCount := s.Toasts.Len()
	cb.OnAct("vault.seal", "vault://exp.asterml", map[string]any{"signer": "PI"})
	if s.Toasts.Len() <= prevToastCount {
		t.Fatal("expected guard info toast when non-TierAuto action is triggered via card click")
	}
}

