package nousadapter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterdoc"
	asternous "github.com/LLLin000/AsterNous"
	"github.com/LLLin000/AsterNous/pkg/aci"
	nousui "github.com/LLLin000/AsterNous/ui"
)

func sha256File(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestB4ChatDraftIsolationAndExplicitCommit(t *testing.T) {
	ctx := context.Background()
	vault := t.TempDir()
	docPath := filepath.Join(vault, "isolation.asterml")
	initialSrc := "---\nasterml: \"2.1\"\nkind: experiment\nid: exp-iso\ntitle: Draft Isolation Check\n---\n\n#@ 1. Working Buffer {#step-1}\n\nPrepare antibody solution.\n"
	if err := os.WriteFile(docPath, []byte(initialSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	hashBefore := sha256File(t, docPath)

	curSrc := initialSrc
	committedCalls := 0
	p := DocProvider{
		Path:      func() string { return docPath },
		Source:    func() string { return curSrc },
		VaultRoot: func() string { return vault },
		OnCommitted: func(next string) {
			committedCalls++
			curSrc = next
		},
	}

	store := nousui.NewChatStore()
	ctrl := NewLiveControllerWithOptions(p, store, nil, LiveControllerOptions{
		ACIMode: asternous.ACIAll,
	})
	defer ctrl.Close()

	// Also open an isolated session + service wired cleanly to the same Host/session ID.
	sessionID := "iso-sess"
	drafts, err := aci.OpenDraftStore(vault, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewACIService(p, sessionID, nil)

	// 1. Run trial calculations (SC-11, SC-14, SC-13) via ACI.
	rSol := svc.PrepareSolution(ctx, aci.PrepareSolutionReq{
		Title:             "Ki67 Dilution Trial",
		Mode:              "ratio_dilution",
		StockName:         "Anti-Ki67",
		DiluentName:       "Blocking Buffer",
		RatioDenom:        200,
		VolumePerTargetUL: 100,
		TargetCount:       24,
		OveragePct:        10,
	})
	if !rSol.OK || rSol.Status != aci.StatusDraft || rSol.DraftWidget == nil {
		t.Fatalf("expected chat_draft SC-11, got %+v", rSol)
	}

	// 2. Patch draft widget multiple times with 0 LLM calls.
	patched1, err := svc.RecomputeDraftWidget(rSol.DraftWidget.DraftID, map[string]any{
		"overage_pct": float64(20),
		"ratio_denom": float64(100),
	})
	if err != nil || patched1 == nil {
		t.Fatalf("RecomputeDraftWidget failed: %v", err)
	}
	var res1 struct {
		Calculation struct {
			StockVolumeUL float64 `json:"StockVolumeUL"`
			TotalVolumeUL float64 `json:"TotalVolumeUL"`
		} `json:"calculation"`
	}
	if err := json.Unmarshal(patched1.ResultJSON, &res1); err != nil {
		t.Fatalf("unmarshal patched ResultJSON: %v", err)
	}
	// 24 * 100 * 1.20 = 2880 uL; 1:100 -> 28.8 uL stock.
	if res1.Calculation.TotalVolumeUL != 2880 || res1.Calculation.StockVolumeUL != 28.8 {
		t.Fatalf("unexpected deterministic recompute: %+v", res1.Calculation)
	}

	// 3. Verify formal .asterml bytes & SHA-256 are 100% untouched AND persisted in .asterlab/sessions/<id>.drafts.json.
	if hashMid := sha256File(t, docPath); hashMid != hashBefore {
		t.Fatalf("formal .asterml modified during Chat trial edits! before=%s mid=%s", hashBefore, hashMid)
	}
	if committedCalls != 0 {
		t.Fatalf("expected OnCommitted=0 during trial drafting, got %d", committedCalls)
	}
	draftFile := filepath.Join(vault, ".asterlab", "sessions", sessionID+".drafts.json")
	if _, err := os.Stat(draftFile); err != nil {
		t.Fatalf("expected persisted draft store at %s: %v", draftFile, err)
	}
	_ = drafts // verified file exists

	// 4. Re-hydrate fresh ChatStore from session DraftWidgetsSnapshot and confirm scope stays draft.
	reloadedDrafts, err := aci.OpenDraftStore(vault, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	store2 := nousui.NewChatStore()
	store2.HydrateDrafts(reloadedDrafts.List())
	if len(store2.Turns.Peek()) == 0 {
		t.Fatal("expected HydrateDrafts to mount draft card onto restored assistant turn")
	}

	// 5. Stale expected_hash conflict guard after external formal document edit!
	staleHash := hashBefore
	updatedExternal := curSrc + "\nExternal edit note.\n"
	if err := os.WriteFile(docPath, []byte(updatedExternal), 0o644); err != nil {
		t.Fatal(err)
	}
	curSrc = updatedExternal
	extHash := sha256File(t, docPath)
	staleResp := svc.CommitDraftWidget(ctx, rSol.DraftWidget.DraftID, staleHash)
	if staleResp.OK {
		t.Fatalf("expected CommitDraftWidget with stale hash to fail conflict check, got %+v", staleResp)
	}
	if sha256File(t, docPath) != extHash || committedCalls != 0 {
		t.Fatal("stale hash commit unexpectedly mutated formal .asterml")
	}

	// 6. Explicit user confirmation with current hash promotes draft to formal .asterml via HarnessGate!
	cResp := svc.CommitDraftWidget(ctx, rSol.DraftWidget.DraftID, extHash)
	if !cResp.OK || cResp.Status != aci.StatusCommitted || cResp.DraftWidget == nil || !cResp.DraftWidget.Committed {
		t.Fatalf("CommitDraftWidget failed: resp=%+v errDetail=%+v", cResp, cResp.Error)
	}
	if committedCalls != 1 {
		t.Fatalf("expected OnCommitted=1 after explicit confirmation, got %d", committedCalls)
	}
	if hashFinal := sha256File(t, docPath); hashFinal == extHash {
		t.Fatal("expected formal .asterml SHA-256 to change after explicit CommitDraftWidget")
	}
	doc, parseErr := asterdoc.Parse(curSrc)
	if parseErr != nil || doc == nil {
		t.Fatalf("formal .asterml failed asterdoc.Parse after commit: %v\n%s", parseErr, curSrc)
	}
	if !strings.Contains(curSrc, "kind: calculator") || !strings.Contains(curSrc, "Ki67 Dilution Trial") {
		t.Fatalf("expected committed calculator block inside formal .asterml:\n%s", curSrc)
	}
}
