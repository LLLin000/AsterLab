package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestAsterLabCLIEndToEnd builds the real `asterlab` CLI binary and exercises
// real Vault listing, search, schedule projection, and document parsing/validation
// against a temporary pure-Markdown Vault (zero mocks, zero skipped fixtures).
func TestAsterLabCLIEndToEnd(t *testing.T) {
	binName := "asterlab"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(t.TempDir(), binName)
	build := exec.Command("go", "build", "-o", binPath, "../cmd/asterlab")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ../cmd/asterlab failed: %v\n%s", err, string(out))
	}

	vaultDir := filepath.Join(t.TempDir(), "CLIVault")
	projDir := filepath.Join(vaultDir, "GelMA_Study")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	docRel := "GelMA_Study/EXP-01.md"
	docSrc := `---
title: GelMA CLI 端到端测试
date: "2026-12-28"
start_time: "09:00"
duration: "2d"
stage: in_progress
---

# GelMA CLI 端到端测试

<step id="s1">
### 前体液配制
- [ ] 37°C 避光溶解 30 min
</step>

<step id="s2" day="1" at="10:00">
### 细胞接种孵育
- [ ] 37°C 孵育 2 h
</step>
`
	if err := os.WriteFile(filepath.Join(vaultDir, filepath.FromSlash(docRel)), []byte(docSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	runJSON := func(args ...string) map[string]any {
		t.Helper()
		fullArgs := append([]string{"--vault", vaultDir}, args...)
		cmd := exec.Command(binPath, fullArgs...)
		out, err := cmd.Output()
		if err != nil {
			var stderr []byte
			if ee, ok := err.(*exec.ExitError); ok {
				stderr = ee.Stderr
			}
			t.Fatalf("asterlab %s failed: %v\nstdout: %s\nstderr: %s", strings.Join(args, " "), err, string(out), string(stderr))
		}
		var resp map[string]any
		if err := json.Unmarshal(out, &resp); err != nil {
			t.Fatalf("asterlab %s returned non-JSON: %v\n%s", strings.Join(args, " "), err, string(out))
		}
		if ok, _ := resp["ok"].(bool); !ok {
			t.Fatalf("asterlab %s returned ok=false: %s", strings.Join(args, " "), string(out))
		}
		return resp
	}

	// 1. tools manifest
	toolsResp := runJSON("tools")
	if toolsList, _ := toolsResp["tools"].([]any); len(toolsList) < 10 {
		t.Fatalf("expected >=10 registered CLI tools, got %d", len(toolsList))
	}

	// 2. vault.list & vault.search
	listResp := runJSON("vault.list")
	rawList, _ := json.Marshal(listResp)
	if !strings.Contains(string(rawList), "EXP-01.md") {
		t.Fatalf("vault.list missing seeded EXP-01.md: %s", string(rawList))
	}

	searchResp := runJSON("vault.search", "避光溶解")
	rawSearch, _ := json.Marshal(searchResp)
	if !strings.Contains(string(rawSearch), "EXP-01.md") {
		t.Fatalf("vault.search missing seeded match: %s", string(rawSearch))
	}

	// 3. vault.today with explicit deterministic --now
	_ = runJSON("vault.today", "--now", "2026-12-28T08:30:00Z")

	// 4. asterdoc.read & asterdoc.validate
	readResp := runJSON("asterdoc.read", docRel)
	rawRead, _ := json.Marshal(readResp)
	if !strings.Contains(string(rawRead), "前体液配制") || !strings.Contains(string(rawRead), "细胞接种孵育") {
		t.Fatalf("asterdoc.read missing parsed steps: %s", string(rawRead))
	}
	_ = runJSON("asterdoc.validate", docRel)
}
