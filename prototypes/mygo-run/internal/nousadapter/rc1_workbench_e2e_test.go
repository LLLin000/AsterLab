package nousadapter

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LLLin000/AsterCore/asterviz"
	asternous "github.com/LLLin000/AsterNous"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/tx"
	nousui "github.com/LLLin000/AsterNous/ui"
)

const rc1DocSource = "---\nasterml: \"2.1\"\nkind: experiment\nid: exp-if\ntitle: IF Reagent Prep\n---\n\n```step\nid: s1\ntitle: Incubation\n```\n"

type openAIScriptedServer struct {
	mu           sync.Mutex
	step         int
	docHash      string
	turn2Payload string
	llmCalls     atomic.Int32
}

func (s *openAIScriptedServer) serveHTTP(w http.ResponseWriter, r *http.Request) {
	bodyBytes, _ := io.ReadAll(r.Body)
	s.llmCalls.Add(1)

	s.mu.Lock()
	step := s.step
	s.step++
	docHash := s.docHash
	if step == 3 {
		s.turn2Payload = string(bodyBytes)
	}
	if step >= 4 {
		s.turn2Payload = string(bodyBytes)
	}
	s.mu.Unlock()

	var req struct {
		Stream bool `json:"stream"`
	}
	_ = json.Unmarshal(bodyBytes, &req)

	writeSSEToolCalls := func(calls []map[string]any) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		for i, tc := range calls {
			argsBytes, _ := json.Marshal(tc["args"])
			chunk := map[string]any{
				"choices": []map[string]any{{
					"delta": map[string]any{
						"role": "assistant",
						"tool_calls": []map[string]any{{
							"index": i,
							"id":    fmt.Sprintf("tc_%d_%d", step, i),
							"type":  "function",
							"function": map[string]any{
								"name":      tc["name"],
								"arguments": string(argsBytes),
							},
						}},
					},
				}},
			}
			b, _ := json.Marshal(chunk)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			if fl != nil {
				fl.Flush()
			}
		}
		endChunk := `{"choices":[{"delta":{},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":60,"completion_tokens":20,"total_tokens":80}}`
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", endChunk)
		if fl != nil {
			fl.Flush()
		}
	}

	writeSSEText := func(text string) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		chunk, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{
				"delta": map[string]any{
					"role":    "assistant",
					"content": text,
				},
			}},
		})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", chunk)
		if fl != nil {
			fl.Flush()
		}
		endChunk := `{"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":80,"completion_tokens":15,"total_tokens":95}}`
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", endChunk)
		if fl != nil {
			fl.Flush()
		}
	}

	switch step {
	case 0:
		// Turn 1 step 1: query pantry://all, record EvidenceRef & OpenQuestion in ledger://current, compose live interactive scene.
		writeSSEToolCalls([]map[string]any{
			{
				"name": "read",
				"args": map[string]any{"uri": "pantry://all"},
			},
			{
				"name": "edit",
				"args": map[string]any{
					"uri": "ledger://current",
					"ops": []map[string]any{
						{
							"command_id": "ledger.upsert",
							"args": map[string]any{
								"id":         "ev-ab1",
								"kind":       "EvidenceRef",
								"summary":    "Anti-GFP Ab lot A123 available in pantry",
								"source_uri": "pantry://all",
							},
						},
						{
							"command_id": "ledger.upsert",
							"args": map[string]any{
								"id":      "oq-rep",
								"kind":    "OpenQuestion",
								"summary": "Confirm final replicates count",
							},
						},
					},
				},
			},
			{
				"name": "eval",
				"args": map[string]any{
					"runtime": "js",
					"code":    "4 * 3 * 100",
				},
			},
		})
	case 1:
		// Turn 1 step 2: propose astercmd edit (pauses with ApprovalSpec).
		writeSSEToolCalls([]map[string]any{
			{
				"name": "edit",
				"args": map[string]any{
					"uri":             "vault://exp-if.asterml",
					"expected_hash":   docHash,
					"idempotency_key": "rc1-edit-1",
					"ops": []map[string]any{
						{
							"command_id": "group.create",
							"client_ref": "g1",
							"args":       map[string]any{"name": "Treatment", "color": "teal"},
						},
					},
				},
			},
		})
	case 2:
		writeSSEText("Proposed Treatment group and composed interactive IF prep scene.")
	default:
		writeSSEText("Turn 2 confirmed: replicates=5, structural co-authoring edit, and ledger entries are visible.")
	}
}

func waitWorkbenchCond(t *testing.T, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestRC1WorkbenchClosedLoop(t *testing.T) {
	vault := t.TempDir()
	docPath := filepath.Join(vault, "exp-if.asterml")
	if err := os.WriteFile(docPath, []byte(rc1DocSource), 0o644); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	currentSource := rc1DocSource
	modeLab := false
	committedCount := 0
	insertedCount := 0

	scripted := &openAIScriptedServer{
		docHash: tx.SHA256Hex([]byte(rc1DocSource)),
	}
	srv := httptest.NewServer(http.HandlerFunc(scripted.serveHTTP))
	defer srv.Close()

	provider := DocProvider{
		Path:      func() string { return docPath },
		Source:    func() string { mu.Lock(); defer mu.Unlock(); return currentSource },
		VaultRoot: func() string { return vault },
		ModeLab:   func() bool { mu.Lock(); defer mu.Unlock(); return modeLab },
		PantryItems: func() []PantryEntry {
			return []PantryEntry{
				{ID: "ab-1", Name: "Anti-GFP Ab", LotNumber: "A123", Status: "ok", Location: "-20C Box 1"},
			}
		},
		OnCommitted: func(newSource string) {
			mu.Lock()
			currentSource = newSource
			committedCount++
			mu.Unlock()
		},
		OnInsertAsterML: func(aml string) error {
			mu.Lock()
			base := strings.TrimRight(currentSource, "\r\n")
			next := base + "\n\n" + strings.TrimSpace(aml) + "\n"
			if err := os.WriteFile(docPath, []byte(next), 0o644); err != nil {
				mu.Unlock()
				return err
			}
			currentSource = next
			insertedCount++
			mu.Unlock()
			return nil
		},
	}

	store := nousui.NewChatStore()
	store.SetAPIKey("test-key")
	ctrl := NewLiveController(provider, store)
	defer func() { _ = ctrl.Close() }()

	st := nousui.DefaultSettings()
	st.Dialect = asternous.DialectOpenAI
	st.BaseURL = srv.URL + "/v1"
	st.ModelID = "gpt-4o"
	st.AlwaysAskEdit = true // This E2E test explicitly verifies the approval pause/resume flow.
	st.ApprovalMode = asternous.ApprovalAskEveryTime
	if err := ctrl.SaveSettings(st); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	// Turn 1: pantry query + ledger entries + viz compose + astercmd edit (pauses for approval).
	ctrl.Send("Check pantry, record evidence & question, compose IF prep scene, and add Treatment group.")
	ctrl.Wait()

	// Verify pending approval exists on store.
	var interruptID string
	waitWorkbenchCond(t, "pending approval", func() bool {
		for _, tm := range store.Turns.Peek() {
			if ap := tm.Approval.Peek(); ap != nil {
				interruptID = ap.InterruptID
				return true
			}
		}
		return false
	})

	// Verify Design Ledger has EvidenceRef and OpenQuestion.
	ledger := store.Ledger.Peek()
	hasEvidence, hasQuestion := false, false
	for _, e := range ledger {
		if e.ID == "ev-ab1" && e.Kind == asternous.StateEvidenceRef {
			hasEvidence = true
		}
		if e.ID == "oq-rep" && e.Kind == asternous.StateOpenQuestion {
			hasQuestion = true
		}
	}
	if !hasEvidence || !hasQuestion {
		t.Fatalf("expected EvidenceRef & OpenQuestion in ledger, got %+v", ledger)
	}

	// Seed a local Host.Viz scene directly (viz LLM tool is retired in Harness vNext,
	// while local Host.Viz persistence/patching remains covered for backwards compat).
	specBytes, _ := json.Marshal(map[string]any{
		"title": "IF Prep",
		"inputs": []map[string]any{
			{"id": "replicates", "label": "Replicates", "value": 3, "unit": "", "min": 1, "max": 24, "step": 1},
			{"id": "well_vol", "label": "Well Vol", "value": 100, "unit": "uL"},
		},
		"state":       []map[string]any{{"id": "include_ctrl", "label": "Include Control", "kind": "bool", "value": true}},
		"derived":     []map[string]any{{"id": "prep_vol", "label": "Prep Volume", "expr": "4 * replicates * well_vol", "unit": "mL"}},
		"constraints": []map[string]any{{"id": "fits_5ml", "label": "Fits 5 mL", "expr": "prep_vol <= 5 mL", "severity": "warning"}},
		"nodes":       []map[string]any{{"id": "master_mix", "kind": "vessel", "role": "primary", "label": "Master Mix", "fill_frac": 0.24, "bind": "prep_vol"}},
	})
	if _, err := ctrl.Host.Viz.Compose("if-prep", specBytes); err != nil {
		t.Fatalf("Host.Viz.Compose: %v", err)
	}

	// Verify interactive scene was composed.
	ss, ok := ctrl.Host.Viz.(host.SceneStoreHost)
	if !ok {
		t.Fatal("adapter Viz does not implement SceneStoreHost")
	}
	rawSnap, err := ss.SnapshotScenes()
	if err != nil || !strings.Contains(string(rawSnap), "if-prep") {
		for i, tm := range store.Turns.Peek() {
			t.Logf("turn[%d] mine=%v err=%q acts=%+v", i, tm.Mine, tm.Error.Peek(), tm.Activities.Peek())
		}
		t.Fatalf("SnapshotScenes missing if-prep: err=%v raw=%s", err, rawSnap)
	}

	// Human patches parameter locally (0 LLM calls).
	callsBeforePatch := scripted.llmCalls.Load()
	if _, err := store.OnPatchScene("if-prep", "replicates", 5); err != nil {
		t.Fatalf("OnPatchScene: %v", err)
	}
	if scripted.llmCalls.Load() != callsBeforePatch {
		t.Fatalf("OnPatchScene triggered an LLM call")
	}

	// Human performs structural co-authoring edit via OnMutateScene.
	rawSnap, err = ss.SnapshotScenes()
	if err != nil {
		t.Fatal(err)
	}
	var allScenes map[string]json.RawMessage
	if err := json.Unmarshal(rawSnap, &allScenes); err != nil {
		t.Fatal(err)
	}
	var sceneObj map[string]any
	if err := json.Unmarshal(allScenes["if-prep"], &sceneObj); err != nil {
		t.Fatal(err)
	}
	nodes, _ := sceneObj["nodes"].([]any)
	nodes = append(nodes, map[string]any{
		"id":    "human_tube_ctrl",
		"kind":  "vessel",
		"role":  "secondary",
		"label": "Human Control Tube",
		"bind":  "prep_vol",
	})
	sceneObj["nodes"] = nodes
	mutatedBytes, err := json.Marshal(sceneObj)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.OnMutateScene("if-prep", string(mutatedBytes)); err != nil {
		t.Fatalf("OnMutateScene: %v", err)
	}
	if scripted.llmCalls.Load() != callsBeforePatch {
		t.Fatalf("OnMutateScene triggered an LLM call")
	}

	// Human approves pending astercmd edit -> OnCommitted updates disk .asterml.
	ctrl.Approve(interruptID, true)
	ctrl.Wait()

	mu.Lock()
	cCount := committedCount
	cur := currentSource
	mu.Unlock()
	if cCount == 0 || !strings.Contains(cur, "Treatment") {
		t.Fatalf("expected OnCommitted to persist Treatment group, committedCount=%d source:\n%s", cCount, cur)
	}

	// Human clicks Insert into Document (compile scene -> InsertAsterML).
	compiledAML, err := ctrl.Host.Viz.CompileToAsterML("if-prep")
	if err != nil {
		t.Fatalf("CompileToAsterML: %v", err)
	}
	if err := ctrl.InsertAsterML(compiledAML); err != nil {
		t.Fatalf("InsertAsterML: %v", err)
	}
	mu.Lock()
	iCount := insertedCount
	cur = currentSource
	mu.Unlock()
	if iCount != 1 || !strings.Contains(cur, "if-prep") {
		t.Fatalf("expected InsertAsterML to insert scene block, insertedCount=%d source:\n%s", iCount, cur)
	}
	diskBytes, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(diskBytes) != cur {
		t.Fatalf("disk content mismatch after InsertAsterML")
	}

	// Turn 2: model sees human's patched parameter, structural edit, and Design Ledger entries.
	ctrl.Send("Summarize current scene and ledger state.")
	ctrl.Wait()

	scripted.mu.Lock()
	t2 := scripted.turn2Payload
	scripted.mu.Unlock()
	if !strings.Contains(t2, "Human Control Tube") {
		t.Fatalf("Turn 2 payload missing human structural edit:\n%s", t2)
	}
	if !strings.Contains(t2, "Anti-GFP Ab lot A123") || !strings.Contains(t2, "Confirm final replicates count") {
		t.Fatalf("Turn 2 payload missing Design Ledger entries:\n%s", t2)
	}
	if !strings.Contains(t2, "replicates") || !strings.Contains(t2, "2 mL") {
		t.Fatalf("Turn 2 payload missing replicates=5 / 2 mL scene state:\n%s", t2)
	}

	// Switch to ModeLab = true: verify group.create is blocked by ErrModeLabShield while doc.append_note is allowed.
	mu.Lock()
	modeLab = true
	mu.Unlock()

	_, err = ctrl.Host.Docs.PreviewEdit("", []tx.EditOp{{
		CommandID: "group.create",
		Args:      map[string]any{"name": "BlockedGroup"},
	}})
	if err == nil || !strings.Contains(err.Error(), tx.ErrModeLabShield.Error()) {
		t.Fatalf("expected ErrModeLabShield for group.create in ModeLab, got %v", err)
	}
	diff, err := ctrl.Host.Docs.PreviewEdit("", []tx.EditOp{{
		CommandID: "doc.append_note",
		Args:      map[string]any{"text": "Observed fluorescence in Treatment group."},
	}})
	if err != nil || !strings.Contains(diff, "Observed fluorescence") {
		t.Fatalf("expected doc.append_note allowed in ModeLab, err=%v diff=%s", err, diff)
	}

	// Close & reopen controller on same vault: verify scene state, Design Ledger, and session history recover cleanly.
	if err := ctrl.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	store2 := nousui.NewChatStore()
	store2.SetAPIKey("test-key")
	ctrl2 := NewLiveController(provider, store2)
	defer func() { _ = ctrl2.Close() }()

	if err := ctrl2.SaveSettings(st); err != nil {
		t.Fatalf("reopen SaveSettings: %v", err)
	}

	// Scene state recovered cleanly.
	ss2, ok := ctrl2.Host.Viz.(host.SceneStoreHost)
	if !ok {
		t.Fatal("reopened adapter Viz does not implement SceneStoreHost")
	}
	rawSnap2, err := ss2.SnapshotScenes()
	if err != nil {
		t.Fatalf("reopened SnapshotScenes: %v", err)
	}
	var scenes2 map[string]json.RawMessage
	if err := json.Unmarshal(rawSnap2, &scenes2); err != nil {
		t.Fatal(err)
	}
	parsed2, err := asterviz.ParseInteractiveSceneFromAsterML(mustCompileFromRaw(t, ctrl2.Host.Viz, "if-prep"))
	if err != nil {
		t.Fatalf("ParseInteractiveSceneFromAsterML: %v", err)
	}
	if parsed2.Inputs["replicates"].Value != 5 {
		t.Fatalf("reopened replicates=%v, want 5", parsed2.Inputs["replicates"].Value)
	}
	if !strings.Contains(string(scenes2["if-prep"]), "Human Control Tube") {
		t.Fatalf("reopened scene missing Human Control Tube: %s", scenes2["if-prep"])
	}

	// Design Ledger recovered cleanly.
	ledger2 := store2.Ledger.Peek()
	if len(ledger2) < 2 {
		t.Fatalf("reopened Design Ledger missing entries: %+v", ledger2)
	}

	// Session history recovered cleanly: sending a follow-up turn on ctrl2 includes prior turns in model context.
	ctrl2.Send("Verify recovered history.")
	ctrl2.Wait()
	scripted.mu.Lock()
	reopenPayload := scripted.turn2Payload
	scripted.mu.Unlock()
	if !strings.Contains(reopenPayload, "Check pantry, record evidence") || !strings.Contains(reopenPayload, "Summarize current scene") {
		t.Fatalf("expected recovered session history in reopened controller payload:\n%s", reopenPayload)
	}
}

func mustCompileFromRaw(t *testing.T, v host.VizHost, sceneID string) string {
	t.Helper()
	aml, err := v.CompileToAsterML(sceneID)
	if err != nil {
		t.Fatalf("CompileToAsterML(%s): %v", sceneID, err)
	}
	return aml
}
