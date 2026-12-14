package vault

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const RunsDirName = "runs"

func (v *Vault) runsDir() string {
	return v.systemPath(RunsDirName)
}

func sanitizeRunID(runID string) (string, error) {
	id := strings.TrimSpace(runID)
	if id == "" || strings.ContainsAny(id, `/\..`) {
		if id == "" || strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
			return "", fmt.Errorf("无效的 Run ID %q", runID)
		}
	}
	return id, nil
}

// SaveRun atomically persists an isolated ScientificRun JSON file under `.asterlab/runs/<runID>.json`.
// It never writes back to the source Design `.asterml` file.
func (v *Vault) SaveRun(run *asterdoc.ScientificRun) error {
	if v == nil || v.Root == "" {
		return fmt.Errorf("Vault 未初始化")
	}
	if run == nil {
		return fmt.Errorf("Run 为空")
	}
	id, err := sanitizeRunID(run.RunID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(run.FrozenDesignSource) == "" || strings.TrimSpace(run.DesignSnapshotSHA) == "" {
		return fmt.Errorf("Run 快照 SHA-256 校验失败，可能已损坏或被篡改")
	}
	if actualSHA := asterdoc.SourceSHA256Hex(run.FrozenDesignSource); actualSHA != run.DesignSnapshotSHA {
		return fmt.Errorf("Run 快照 SHA-256 校验失败，可能已损坏或被篡改")
	}
	if run.SchemaVersion <= 0 {
		run.SchemaVersion = 2
	}
	run.Revision++
	dir := v.runsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建 runs 目录失败: %w", err)
	}
	data, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 Run 失败: %w", err)
	}
	target := filepath.Join(dir, id+".json")
	return asterdoc.WriteFileAtomic(target, data)
}

// LoadRun loads one ScientificRun by runID from `.asterlab/runs/<runID>.json`.
func (v *Vault) LoadRun(runID string) (*asterdoc.ScientificRun, error) {
	if v == nil || v.Root == "" {
		return nil, fmt.Errorf("Vault 未初始化")
	}
	id, err := sanitizeRunID(runID)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(v.runsDir(), id+".json"))
	if err != nil {
		return nil, err
	}
	var run asterdoc.ScientificRun
	if err := json.Unmarshal(raw, &run); err != nil {
		return nil, fmt.Errorf("解析 Run %q 失败: %w", id, err)
	}
	if strings.TrimSpace(run.DesignSnapshotSHA) == "" || asterdoc.SourceSHA256Hex(run.FrozenDesignSource) != run.DesignSnapshotSHA {
		return nil, fmt.Errorf("Run 快照 SHA-256 校验失败，可能已损坏或被篡改")
	}
	return &run, nil
}

// ListRunsForDesign returns all persisted ScientificRun instances linked to designRelPath,
// sorted ascending by RunNumber and StartedAt.
func (v *Vault) ListRunsForDesign(designRelPath string) ([]*asterdoc.ScientificRun, error) {
	return v.ListRunsForDesignWithID(designRelPath, "")
}

// ListRunsForDesignWithID matches strictly by design doc ID when both sides have one;
// otherwise (legacy docs with an empty DesignDocID on either side) it falls back to rel path.
func (v *Vault) ListRunsForDesignWithID(designRelPath, designDocID string) ([]*asterdoc.ScientificRun, error) {
	if v == nil || v.Root == "" {
		return nil, nil
	}
	wantRel := normalizeRunDesignRelPath(designRelPath)
	wantID := strings.TrimSpace(designDocID)
	if wantRel == "" && wantID == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(v.runsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []*asterdoc.ScientificRun
	for _, de := range entries {
		if de.IsDir() || strings.Contains(strings.ToLower(de.Name()), ".sync-conflict-") || !strings.HasSuffix(strings.ToLower(de.Name()), ".json") {
			continue
		}
		runID := strings.TrimSuffix(de.Name(), filepath.Ext(de.Name()))
		run, rErr := v.LoadRun(runID)
		if rErr != nil || run == nil {
			continue
		}
		runIDTrim := strings.TrimSpace(run.DesignDocID)
		matched := false
		if wantID != "" && runIDTrim != "" {
			matched = runIDTrim == wantID
		} else if wantRel != "" {
			matched = normalizeRunDesignRelPath(run.DesignRelPath) == wantRel
		}
		if matched {
			out = append(out, run)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RunNumber != out[j].RunNumber {
			return out[i].RunNumber < out[j].RunNumber
		}
		return out[i].StartedAt.Before(out[j].StartedAt)
	})
	return out, nil
}

// ListRunConflictFiles returns sorted vault-relative paths of .sync-conflict- JSON files in runs dir.
func (v *Vault) ListRunConflictFiles() ([]string, error) {
	if v == nil || v.Root == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(v.runsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".json") || !strings.Contains(strings.ToLower(de.Name()), ".sync-conflict-") {
			continue
		}
		out = append(out, SystemDirName+"/"+RunsDirName+"/"+de.Name())
	}
	sort.Strings(out)
	return out, nil
}

// RewriteRunDesignPaths rewrites stored DesignRelPath for exact file matches and folder-prefix matches.
func (v *Vault) RewriteRunDesignPaths(oldRel, newRel string) (int, error) {
	if v == nil || v.Root == "" {
		return 0, nil
	}
	oldNorm := normalizeRunDesignRelPath(oldRel)
	newNorm := normalizeRunDesignRelPath(newRel)
	if oldNorm == "" || newNorm == "" || oldNorm == newNorm {
		return 0, nil
	}
	entries, err := os.ReadDir(v.runsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	count := 0
	for _, de := range entries {
		if de.IsDir() || strings.Contains(strings.ToLower(de.Name()), ".sync-conflict-") || !strings.HasSuffix(strings.ToLower(de.Name()), ".json") {
			continue
		}
		runID := strings.TrimSuffix(de.Name(), filepath.Ext(de.Name()))
		run, rErr := v.LoadRun(runID)
		if rErr != nil || run == nil {
			continue
		}
		norm := normalizeRunDesignRelPath(run.DesignRelPath)
		if norm == oldNorm {
			run.DesignRelPath = newNorm
		} else if strings.HasPrefix(norm, oldNorm+"/") {
			run.DesignRelPath = newNorm + norm[len(oldNorm):]
		} else {
			continue
		}
		if sErr := v.SaveRun(run); sErr != nil {
			return count, sErr
		}
		count++
	}
	return count, nil
}

// NextRunNumber returns max(RunNumber)+1 for designRelPath across persisted runs.
func (v *Vault) NextRunNumber(designRelPath string) int {
	runs, err := v.ListRunsForDesign(designRelPath)
	if err != nil || len(runs) == 0 {
		return 1
	}
	maxN := 0
	for _, r := range runs {
		if r != nil && r.RunNumber > maxN {
			maxN = r.RunNumber
		}
	}
	return maxN + 1
}

func normalizeRunDesignRelPath(rel string) string {
	norm := strings.TrimSpace(filepath.ToSlash(rel))
	norm = strings.TrimPrefix(norm, "./")
	return norm
}
