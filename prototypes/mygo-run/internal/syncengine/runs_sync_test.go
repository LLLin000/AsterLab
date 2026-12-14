package syncengine

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunsSync_TwoDeviceConcurrentEditPreservesConflictCopy(t *testing.T) {
	srv := newMockWebDAVServer()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	vaultA := t.TempDir()
	vaultB := t.TempDir()
	runRel := ".asterlab/runs/run-0001.json"
	runAbsA := filepath.Join(vaultA, filepath.FromSlash(runRel))
	runAbsB := filepath.Join(vaultB, filepath.FromSlash(runRel))
	if err := os.MkdirAll(filepath.Dir(runAbsA), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(runAbsB), 0o755); err != nil {
		t.Fatal(err)
	}

	initial := "{\"runID\":\"run-0001\",\"revision\":1,\"status\":\"running\"}\n"
	contentA := "{\"runID\":\"run-0001\",\"revision\":2,\"status\":\"running\",\"source\":\"device-a\"}\n"
	contentB := "{\"runID\":\"run-0001\",\"revision\":3,\"status\":\"running\",\"source\":\"device-b\"}\n"

	if err := os.WriteFile(runAbsA, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	cA, _ := NewWebDAVClient(WebDAVConfig{BaseURL: ts.URL})
	cB, _ := NewWebDAVClient(WebDAVConfig{BaseURL: ts.URL})
	engA, _ := NewEngine(vaultA, cA, DefaultDesktopDownloadPolicy(), "win-lab")
	engB, _ := NewEngine(vaultB, cB, DefaultMobileDownloadPolicy(), "iphone-bench")
	fixedNow := time.Date(2026, 12, 14, 9, 30, 0, 0, time.UTC)
	engB.NowFn = func() time.Time { return fixedNow }

	if _, err := engA.Sync(context.Background()); err != nil {
		t.Fatalf("initial A sync: %v", err)
	}
	if _, err := engB.Sync(context.Background()); err != nil {
		t.Fatalf("initial B sync: %v", err)
	}
	gotInitial, err := os.ReadFile(runAbsB)
	if err != nil || string(gotInitial) != initial {
		t.Fatalf("Device B must receive initial run file, got %q err=%v", string(gotInitial), err)
	}

	// Independently modify the same run file on both devices.
	if err := os.WriteFile(runAbsA, []byte(contentA), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runAbsB, []byte(contentB), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := engA.Sync(context.Background()); err != nil {
		t.Fatalf("A push: %v", err)
	}
	repB, err := engB.Sync(context.Background())
	if err != nil {
		t.Fatalf("B sync: %v", err)
	}

	// Device B local content must be preserved (zero silent overwrite).
	gotLocalB, err := os.ReadFile(runAbsB)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotLocalB) != contentB {
		t.Fatalf("local run file on B was overwritten! got %q want %q", string(gotLocalB), contentB)
	}
	if len(repB.Conflicts) != 1 {
		t.Fatalf("expected 1 ConflictEntry, got %+v", repB.Conflicts)
	}
	ce := repB.Conflicts[0]
	if ce.RelPath != runRel {
		t.Fatalf("ConflictEntry RelPath=%q, want %q", ce.RelPath, runRel)
	}
	if !strings.HasPrefix(ce.ConflictCopyPath, ".asterlab/runs/run-0001.sync-conflict-") || !strings.HasSuffix(ce.ConflictCopyPath, ".json") {
		t.Fatalf("unexpected ConflictCopyPath %q", ce.ConflictCopyPath)
	}
	gotConflict, err := os.ReadFile(filepath.Join(vaultB, filepath.FromSlash(ce.ConflictCopyPath)))
	if err != nil {
		t.Fatalf("conflict copy missing: %v", err)
	}
	if string(gotConflict) != contentA {
		t.Fatalf("conflict copy must contain remote (device A) content, got %q want %q", string(gotConflict), contentA)
	}
}
