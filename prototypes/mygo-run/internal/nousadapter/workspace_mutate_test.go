package nousadapter

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/runtime"
)

func TestP1WorkspaceMutateHostEndToEndAllSchemes(t *testing.T) {
	vaultDir := t.TempDir()
	docPath := filepath.Join(vaultDir, "exp.asterml")
	initialDoc := "---\nasterml: \"2.1\"\nkind: experiment\nid: exp-1\ntitle: Demo\n---\n\n## Step 1\n"
	if err := os.WriteFile(docPath, []byte(initialDoc), 0o644); err != nil {
		t.Fatal(err)
	}

	var timerCalls []string
	var appCalls []string
	var mutatedSchemes []string

	h := NewHost(DocProvider{
		Path:      func() string { return docPath },
		Source:    func() string { b, _ := os.ReadFile(docPath); return string(b) },
		VaultRoot: func() string { return vaultDir },
		OnTimerAction: func(action, id string, seconds int, title string) error {
			timerCalls = append(timerCalls, action+":"+id)
			return nil
		},
		OnAppAction: func(action, target string, _ map[string]any) error {
			appCalls = append(appCalls, action+":"+target)
			return nil
		},
		OnWorkspaceMutated: func(scheme, id string) {
			mutatedSchemes = append(mutatedSchemes, scheme+":"+id)
		},
	})

	mut, ok := h.Workspace.(host.WorkspaceMutateHost)
	if !ok {
		t.Fatal("nousadapter host.Workspace must implement host.WorkspaceMutateHost")
	}

	// Wire straight into AsterNous ScientificHarness to verify symmetric read/edit through SchemeRegistry!
	harness, err := runtime.NewScientificHarness(context.Background(), runtime.HarnessConfig{
		VaultRoot: vaultDir,
		Host:      h,
	})
	if err != nil {
		t.Fatalf("NewScientificHarness failed: %v", err)
	}
	tools := map[string]runtime.LoopTool{}
	for _, tl := range harness.Tools {
		tools[tl.Name] = tl
	}

	// 1. pantry:// upsert -> approval preview -> commit -> symmetric read back
	pwPantry, err := tools["edit"].PrepareWrite(context.Background(), "p1", `{"uri":"pantry://reagent/pbs-10x","props":{"name":"10x PBS Buffer","location":"Shelf A2","catalog_number":"10010023","remaining_qty":500,"qty_unit":"mL"}}`)
	if err != nil || pwPantry == nil || pwPantry.BlockedOutput != "" {
		t.Fatalf("pantry PrepareWrite failed: pw=%+v err=%v", pwPantry, err)
	}
	if !strings.Contains(pwPantry.DiffPreview, "10x PBS Buffer") {
		t.Fatalf("expected pantry diff preview to show reagent name, got:\n%s", pwPantry.DiffPreview)
	}
	if _, err := tools["edit"].CommitWrite(context.Background(), pwPantry); err != nil {
		t.Fatalf("pantry CommitWrite failed: %v", err)
	}
	pantryRead, err := tools["read"].Run(context.Background(), "r1", `{"uri":"pantry://all"}`)
	if err != nil || !strings.Contains(pantryRead, "10x PBS Buffer") {
		t.Fatalf("symmetric read(pantry://all) failed: out=%s err=%v", pantryRead, err)
	}

	// 2. vivarium:// upsert -> commit -> read back
	pwViv, err := tools["edit"].PrepareWrite(context.Background(), "v1", `{"uri":"vivarium://cage/c57-01","props":{"strain":"C57BL/6J","cage_code":"C57-01","location":"Room 3B"}}`)
	if err != nil || pwViv == nil {
		t.Fatalf("vivarium PrepareWrite failed: %v", err)
	}
	if _, err := tools["edit"].CommitWrite(context.Background(), pwViv); err != nil {
		t.Fatalf("vivarium CommitWrite failed: %v", err)
	}
	vivRead, err := tools["read"].Run(context.Background(), "r2", `{"uri":"vivarium://all"}`)
	if err != nil || !strings.Contains(vivRead, "C57BL/6J") {
		t.Fatalf("symmetric read(vivarium://all) failed: out=%s err=%v", vivRead, err)
	}

	// 3. calendar:// upsert -> commit -> persisted as canonical .asterml file (ZERO shadow file)
	pwCal, err := tools["edit"].PrepareWrite(context.Background(), "cal1", `{"uri":"calendar://event/if-day2","props":{"date_ymd":"2026-12-26","title":"Secondary Antibody Incubation"}}`)
	if err != nil || pwCal == nil {
		t.Fatalf("calendar PrepareWrite failed: %v", err)
	}
	if _, err := tools["edit"].CommitWrite(context.Background(), pwCal); err != nil {
		t.Fatalf("calendar CommitWrite failed: %v", err)
	}
	calRead, err := tools["read"].Run(context.Background(), "r-cal", `{"uri":"calendar://date/2026-12-26"}`)
	if err != nil || !strings.Contains(calRead, "Secondary Antibody Incubation") {
		t.Fatalf("symmetric read(calendar://date/2026-12-26) failed: out=%s err=%v", calRead, err)
	}

	// 4. timer:// auto-commits (WriteTierAuto) via OnTimerAction
	pwTimer, err := tools["edit"].PrepareWrite(context.Background(), "t1", `{"uri":"timer://start/bench-timer","props":{"minutes":30,"title":"Blocking 30 min"}}`)
	if err != nil || pwTimer == nil || pwTimer.BlockedOutput == "" {
		t.Fatalf("timer PrepareWrite expected WriteTierAuto immediate commit: pw=%+v err=%v", pwTimer, err)
	}
	if len(timerCalls) != 1 || timerCalls[0] != "start:bench-timer" {
		t.Fatalf("expected OnTimerAction start:bench-timer, got %v", timerCalls)
	}

	// 5. krt:// upsert -> commit -> symmetric read back
	pwKRT, err := tools["edit"].PrepareWrite(context.Background(), "k1", `{"uri":"krt://entry/ab-cd31","props":{"reagent_type":"Antibody","name":"Anti-CD31","source":"Abcam","identifier":"RRID:AB_726362"}}`)
	if err != nil || pwKRT == nil {
		t.Fatalf("krt PrepareWrite failed: %v", err)
	}
	if _, err := tools["edit"].CommitWrite(context.Background(), pwKRT); err != nil {
		t.Fatalf("krt CommitWrite failed: %v", err)
	}
	krtRead, err := tools["read"].Run(context.Background(), "r3", `{"uri":"krt://all"}`)
	if err != nil || !strings.Contains(krtRead, "RRID:AB_726362") {
		t.Fatalf("symmetric read(krt://all) failed: out=%s err=%v", krtRead, err)
	}

	// 6. gallery:// metadata upsert -> commit -> symmetric read back + path traversal blocked
	if _, _, err := mut.PrepareWorkspaceEdit("gallery://tag/../../etc/passwd", `{"props":{"caption":"bad"}}`); err == nil {
		t.Fatal("expected gallery path traversal to be rejected")
	}
	pwGal, err := tools["edit"].PrepareWrite(context.Background(), "g1", `{"uri":"gallery://caption/assets/gel_day1.png","props":{"caption":"SDS-PAGE 12%","tags":["wb","gel"]}}`)
	if err != nil || pwGal == nil {
		t.Fatalf("gallery PrepareWrite failed: %v", err)
	}
	if _, err := tools["edit"].CommitWrite(context.Background(), pwGal); err != nil {
		t.Fatalf("gallery CommitWrite failed: %v", err)
	}
	galRead, err := tools["read"].Run(context.Background(), "r4", `{"uri":"gallery://all"}`)
	if err != nil || !strings.Contains(galRead, "SDS-PAGE 12%") {
		t.Fatalf("symmetric read(gallery://all) failed: out=%s err=%v", galRead, err)
	}

	// 7. app:// auto-executes (WriteTierAuto) via OnAppAction
	pwApp, err := tools["edit"].PrepareWrite(context.Background(), "a1", `{"uri":"app://navigate/calendar"}`)
	if err != nil || pwApp == nil || pwApp.BlockedOutput == "" {
		t.Fatalf("app PrepareWrite expected auto-exec: pw=%+v err=%v", pwApp, err)
	}
	if len(appCalls) != 1 || appCalls[0] != "navigate:calendar" {
		t.Fatalf("expected OnAppAction navigate:calendar, got %v", appCalls)
	}

	// 8. cfg:// blocks secret keys & symmetrically persists non-secret prefs into canonical config.json
	if _, _, err := mut.PrepareWorkspaceEdit("cfg://prefs/openai_api_key", `{"value":"sk-123"}`); err == nil || !strings.Contains(err.Error(), "SECURITY_BLOCKED") {
		t.Fatalf("expected SECURITY_BLOCKED for secret cfg key, got %v", err)
	}
	pwCfg, err := tools["edit"].PrepareWrite(context.Background(), "c1", `{"uri":"cfg://prefs/theme_preset","props":{"value":"warm"}}`)
	if err != nil || pwCfg == nil {
		t.Fatalf("cfg PrepareWrite failed: %v", err)
	}
	if _, err := tools["edit"].CommitWrite(context.Background(), pwCfg); err != nil {
		t.Fatalf("cfg CommitWrite failed: %v", err)
	}
	cfgRead, err := tools["read"].Run(context.Background(), "r5", `{"uri":"cfg://prefs/theme_preset"}`)
	if err != nil {
		t.Fatalf("symmetric read(cfg://prefs/theme_preset) failed: %v", err)
	}
	var cfgObj map[string]any
	if err := json.Unmarshal([]byte(cfgRead), &cfgObj); err != nil || cfgObj["value"] != "warm" {
		t.Fatalf("unexpected cfg readback: %s", cfgRead)
	}

	if len(mutatedSchemes) < 6 {
		t.Fatalf("expected OnWorkspaceMutated called across mutated schemes, got %v", mutatedSchemes)
	}
}
