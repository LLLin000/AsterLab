package nousadapter

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/vault"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

// ---------------------------------------------------------------------------
// 1. Timer DomainAdapter (5 actions, real `<Vault>/.asterlab/bench_timer.json`)
// ---------------------------------------------------------------------------

type timerAdapter struct {
	a *adapter
}

func (t *timerAdapter) Scheme() string { return "timer" }

func (t *timerAdapter) Actions() []string {
	return []string{
		"timer.start",
		"timer.pause",
		"timer.resume",
		"timer.reset",
		"timer.set",
	}
}

type canonicalBenchTimer struct {
	ID            string          `json:"id,omitempty"`
	Title         string          `json:"title,omitempty"`
	PresetMin     int             `json:"presetMin"`
	CustomMin     string          `json:"customMin,omitempty"`
	TotalSec      int             `json:"totalSec"`
	RemainingSec  int             `json:"remainingSec"`
	BaseRemSec    int             `json:"baseRemSec"`
	Running       bool            `json:"running"`
	StartedAt     string          `json:"startedAt,omitempty"`
	Steps         []TimerPlanStep `json:"steps,omitempty"`
	ActiveStepIdx int             `json:"activeStepIdx,omitempty"`
}

func parseTimerPlanSteps(params map[string]any) []TimerPlanStep {
	if params == nil {
		return nil
	}
	if typed, ok := params["_steps"].([]TimerPlanStep); ok && len(typed) > 0 {
		out := make([]TimerPlanStep, len(typed))
		copy(out, typed)
		return out
	}
	var rawList []any
	for _, k := range []string{"steps", "segments", "phases"} {
		if arr, ok := params[k].([]any); ok && len(arr) > 0 {
			rawList = arr
			break
		}
		if arr, ok := params[k].([]map[string]any); ok && len(arr) > 0 {
			for _, m := range arr {
				rawList = append(rawList, m)
			}
			break
		}
	}
	if len(rawList) == 0 {
		return nil
	}
	steps := make([]TimerPlanStep, 0, len(rawList))
	for i, item := range rawList {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		sec := 0
		if sVal, ok := floatField(m, "duration_sec", "seconds"); ok && sVal > 0 {
			sec = int(sVal)
		} else if mVal, ok := floatField(m, "duration_min", "minutes", "duration"); ok && mVal > 0 {
			sec = int(mVal * 60)
		}
		if sec <= 0 {
			continue
		}
		title := firstNonEmptyStr(strField(m, "title", "label", "name"), fmt.Sprintf("Step %d", i+1))
		mode := strings.ToLower(strings.TrimSpace(strField(m, "mode", "kind")))
		temp := strings.TrimSpace(strField(m, "temp", "temperature"))
		steps = append(steps, TimerPlanStep{
			Title:       title,
			DurationSec: sec,
			Mode:        mode,
			Temp:        temp,
		})
	}
	return steps
}

func canonicalBenchTimerPath(vaultRoot string) string {
	return filepath.Join(vaultRoot, ".asterlab", "bench_timer.json")
}

func loadCanonicalBenchTimer(vaultRoot string) (canonicalBenchTimer, bool) {
	raw, err := os.ReadFile(canonicalBenchTimerPath(vaultRoot))
	if err != nil || len(raw) == 0 {
		return canonicalBenchTimer{}, false
	}
	var bt canonicalBenchTimer
	if json.Unmarshal(raw, &bt) != nil {
		return canonicalBenchTimer{}, false
	}
	return bt, true
}

func saveCanonicalBenchTimer(vaultRoot string, bt canonicalBenchTimer) error {
	path := canonicalBenchTimerPath(vaultRoot)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(bt)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (t *timerAdapter) Read(_ context.Context, u host.ParsedURI) (any, error) {
	var timers []TimerEntry
	hasBench := false
	if t.a.p.ActiveTimers != nil {
		for _, tm := range t.a.p.ActiveTimers() {
			if tm.Source == "bench" || tm.ID == "bench-timer" {
				hasBench = true
			}
			timers = append(timers, tm)
		}
	}
	if !hasBench {
		if bt, ok := loadCanonicalBenchTimer(t.a.p.vaultRoot()); ok && (bt.TotalSec > 0 || bt.RemainingSec > 0) {
			rem := bt.RemainingSec
			status := "paused"
			if bt.Running {
				status = "running"
				if bt.StartedAt != "" {
					if st, err := time.Parse(time.RFC3339Nano, bt.StartedAt); err == nil {
						rem = bt.BaseRemSec - int(time.Since(st).Seconds())
						if rem < 0 {
							rem = 0
						}
					}
				}
			}
			elapsed := bt.TotalSec - rem
			if elapsed < 0 {
				elapsed = 0
			}
			timers = append(timers, TimerEntry{
				Source:        "bench",
				ID:            firstNonEmptyStr(bt.ID, "bench-timer"),
				Title:         firstNonEmptyStr(bt.Title, "Bench Countdown"),
				Status:        status,
				Mode:          "countdown",
				ElapsedSec:    elapsed,
				RemainingSec:  rem,
				Steps:         bt.Steps,
				ActiveStepIdx: bt.ActiveStepIdx,
			})
		}
	}

	if u.Selector == host.SelectorSingle {
		for _, tm := range timers {
			if tm.ID == u.ID || (u.ID == "bench" && tm.Source == "bench") {
				return map[string]any{"engine": "asterlab-live", "timer": tm}, nil
			}
		}
		return nil, fmt.Errorf("[NOT_FOUND] timer %q not found", u.ID)
	}

	var filtered []TimerEntry
	for _, tm := range timers {
		if u.LegacyAlias == "active" && tm.Status != "running" {
			continue
		}
		if u.LegacyAlias == "bench" && tm.Source != "bench" {
			continue
		}
		filtered = append(filtered, tm)
	}
	return map[string]any{
		"engine": "asterlab-live",
		"total":  len(filtered),
		"timers": paginateSlice(filtered, u.Offset, u.Limit),
	}, nil
}

func (t *timerAdapter) Prepare(_ context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	payload := cloneMap(params)
	id := firstNonEmptyStr(u.ID, strField(params, "id"), "bench-timer")
	if id == "bench" {
		id = "bench-timer"
	}
	steps := parseTimerPlanSteps(params)
	sec := 0
	if len(steps) > 0 {
		// Keep segmented timer_plan phases separate (Iron Law #3: never blend hands_on + incubation).
		// Start segment 0 directly while preserving all segments on BenchTimer.Steps.
		sec = steps[0].DurationSec
		payload["_steps"] = steps
	} else if sVal, ok := floatField(params, "duration_sec", "seconds"); ok && sVal > 0 {
		sec = int(sVal)
	} else if mVal, ok := floatField(params, "minutes", "duration_min", "total_min"); ok && mVal > 0 {
		sec = int(mVal * 60)
	}
	title := firstNonEmptyStr(strField(params, "label", "title"), "Bench Countdown")
	payload["_timer_id"] = id
	payload["_seconds"] = sec
	payload["_title"] = title

	verb := strings.TrimPrefix(action, "timer.")
	summary := fmt.Sprintf("timer.%s (%s): %s [%ds]", verb, id, title, sec)
	if len(steps) > 0 {
		summary = fmt.Sprintf("timer.%s (%s): %s [%d steps, step 1 = %ds]", verb, id, title, len(steps), sec)
	}
	return &host.WorkspaceEditPrepared{
		Action:      action,
		Target:      u.Raw,
		Summary:     summary,
		DiffPreview: summary,
		AutoApprove: true,
		Payload:     payload,
	}, nil
}

func (t *timerAdapter) Commit(_ context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	params := prepared.Payload
	id := firstNonEmptyStr(strField(params, "_timer_id"), "bench-timer")
	sec, _ := intField(params, "_seconds")
	title := firstNonEmptyStr(strField(params, "_title"), "Bench Countdown")
	steps := parseTimerPlanSteps(params)
	verb := strings.TrimPrefix(prepared.Action, "timer.")

	if t.a.p.OnTimerPlanAction != nil || t.a.p.OnTimerAction != nil {
		actVerb := verb
		if verb == "set" {
			if autoStart, _ := boolField(params, "auto_start"); autoStart {
				actVerb = "start"
			} else {
				actVerb = "reset"
			}
		}
		if t.a.p.OnTimerPlanAction != nil {
			if err := t.a.p.OnTimerPlanAction(actVerb, id, sec, title, steps); err != nil {
				return nil, err
			}
		} else if err := t.a.p.OnTimerAction(actVerb, id, sec, title); err != nil {
			return nil, err
		}
	} else {
		bt, _ := loadCanonicalBenchTimer(t.a.p.vaultRoot())
		now := time.Now()
		if id != "" {
			bt.ID = id
		}
		if title != "" && title != "Bench Countdown" {
			bt.Title = title
		} else if bt.Title == "" {
			bt.Title = title
		}
		if len(steps) > 0 {
			bt.Steps = steps
			bt.ActiveStepIdx = 0
		}
		switch verb {
		case "start":
			if sec > 0 {
				bt.TotalSec = sec
				bt.RemainingSec = sec
			} else if bt.RemainingSec <= 0 {
				if bt.TotalSec <= 0 {
					bt.TotalSec = 15 * 60
				}
				bt.RemainingSec = bt.TotalSec
			}
			bt.BaseRemSec = bt.RemainingSec
			bt.StartedAt = now.UTC().Format(time.RFC3339Nano)
			bt.Running = true
		case "resume":
			if bt.RemainingSec > 0 {
				bt.BaseRemSec = bt.RemainingSec
				bt.StartedAt = now.UTC().Format(time.RFC3339Nano)
				bt.Running = true
			}
		case "pause":
			if bt.Running && bt.StartedAt != "" {
				if st, err := time.Parse(time.RFC3339Nano, bt.StartedAt); err == nil {
					rem := bt.BaseRemSec - int(time.Since(st).Seconds())
					if rem < 0 {
						rem = 0
					}
					bt.RemainingSec = rem
				}
			}
			bt.BaseRemSec = bt.RemainingSec
			bt.StartedAt = ""
			bt.Running = false
		case "reset":
			bt.Running = false
			bt.StartedAt = ""
			if sec > 0 {
				bt.TotalSec = sec
			} else if bt.TotalSec <= 0 {
				bt.TotalSec = 15 * 60
			}
			bt.RemainingSec = bt.TotalSec
			bt.BaseRemSec = bt.TotalSec
		case "set":
			if sec <= 0 {
				sec = 15 * 60
			}
			bt.TotalSec = sec
			bt.RemainingSec = sec
			bt.BaseRemSec = sec
			bt.PresetMin = sec / 60
			bt.CustomMin = strconv.Itoa(max(1, sec/60))
			if autoStart, _ := boolField(params, "auto_start"); autoStart {
				bt.Running = true
				bt.StartedAt = now.UTC().Format(time.RFC3339Nano)
			} else {
				bt.Running = false
				bt.StartedAt = ""
			}
		}
		if err := saveCanonicalBenchTimer(t.a.p.vaultRoot(), bt); err != nil {
			return nil, err
		}
	}
	t.a.notifyWorkspaceMutated("timer", id)
	data := map[string]any{"id": id, "action": verb, "seconds": sec, "title": title}
	if len(steps) > 0 {
		data["steps"] = steps
		data["active_step_idx"] = 0
	}
	return &host.WorkspaceEditResult{
		OK:          true,
		Action:      prepared.Action,
		Target:      prepared.Target,
		Summary:     prepared.Summary,
		AffectedIDs: []string{id},
		Data:        data,
	}, nil
}

// ---------------------------------------------------------------------------
// 2. Run DomainAdapter (4 actions; `run.unblind` ALWAYS sets RequireApproval=true)
// ---------------------------------------------------------------------------

type runAdapter struct {
	a *adapter
}

func (r *runAdapter) Scheme() string { return "run" }

func (r *runAdapter) Actions() []string {
	return []string{
		"run.check",
		"run.actual",
		"run.exclude_wells",
		"run.unblind",
	}
}

func (r *runAdapter) Read(_ context.Context, u host.ParsedURI) (any, error) {
	src := r.a.p.source()
	docPath := r.a.p.path()
	if strings.TrimSpace(src) == "" && docPath != "" {
		if b, err := os.ReadFile(docPath); err == nil {
			src = string(b)
		}
	}
	doc, err := asterdoc.Parse(src)
	if err != nil {
		return map[string]any{
			"engine":   "asterlab-live",
			"doc_path": docPath,
			"mode_lab": r.a.p.modeLab(),
			"steps":    []any{},
		}, nil
	}

	type stepSummary struct {
		ID        string           `json:"id"`
		Title     string           `json:"title"`
		Checklist []map[string]any `json:"checklist,omitempty"`
		Actuals   []map[string]any `json:"actuals,omitempty"`
	}
	var steps []stepSummary
	var allChecklist []map[string]any
	var allActuals []map[string]any
	for _, m := range doc.Modules {
		if m.Kind == "step" {
			title, _ := m.Data["title"].(string)
			ss := stepSummary{ID: m.ID, Title: title}
			if blocks, ok := m.Data["blocks"].([]any); ok {
				for _, rawBlk := range blocks {
					bm, ok := rawBlk.(map[string]any)
					if !ok {
						continue
					}
					kind, _ := bm["kind"].(string)
					blkID, _ := bm["id"].(string)
					if kind == "checklist" {
						if items, ok := bm["items"].([]any); ok {
							for i, rawIt := range items {
								if im, ok := rawIt.(map[string]any); ok {
									entry := map[string]any{
										"step_id":  m.ID,
										"block_id": blkID,
										"index":    i,
										"id":       im["id"],
										"label":    im["label"],
										"checked":  im["checked"],
									}
									ss.Checklist = append(ss.Checklist, entry)
									allChecklist = append(allChecklist, entry)
								}
							}
						}
					}
					if act, ok := bm["actual"]; ok && act != nil {
						entry := map[string]any{"step_id": m.ID, "block_id": blkID, "actual": act}
						ss.Actuals = append(ss.Actuals, entry)
						allActuals = append(allActuals, entry)
					}
				}
			}
			steps = append(steps, ss)
		}
		if m.Kind == "checklist" {
			if items, ok := m.Data["items"].([]any); ok {
				for i, rawIt := range items {
					if im, ok := rawIt.(map[string]any); ok {
						allChecklist = append(allChecklist, map[string]any{
							"block_id": m.ID,
							"index":    i,
							"id":       im["id"],
							"label":    im["label"],
							"checked":  im["checked"],
						})
					}
				}
			}
		}
	}

	if u.SubResource == "checklist" || u.ID == "checklist" {
		return map[string]any{"engine": "asterlab-live", "doc_path": docPath, "checklist": allChecklist}, nil
	}
	if u.SubResource == "actuals" || u.ID == "actuals" {
		return map[string]any{"engine": "asterlab-live", "doc_path": docPath, "actuals": allActuals}, nil
	}
	if u.ResourceType == "step" && u.ID != "" {
		for _, st := range steps {
			if st.ID == u.ID {
				return map[string]any{"engine": "asterlab-live", "step": st}, nil
			}
		}
		return nil, fmt.Errorf("[NOT_FOUND] run step %q not found", u.ID)
	}
	fm, _, _ := asterdoc.ScanFrontmatter(src)
	return map[string]any{
		"engine":    "asterlab-live",
		"doc_path":  docPath,
		"title":     fm.Title,
		"stage":     fm.Stage,
		"mode_lab":  r.a.p.modeLab(),
		"steps":     steps,
		"checklist": allChecklist,
		"actuals":   allActuals,
	}, nil
}

func (r *runAdapter) Prepare(_ context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	payload := cloneMap(params)
	if u.ID != "" && u.ID != "current" {
		payload["_target_id"] = u.ID
	}

	switch action {
	case "run.check":
		target := firstNonEmptyStr(strField(params, "target_block_id", "item_id", "step_id"), strField(payload, "_target_id"))
		if target == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] run.check requires step_id, item_id, or target_block_id")
		}
		checked, _ := boolField(params, "checked", "done")
		payload["_target_block_id"] = target
		payload["checked"] = checked
		summary := fmt.Sprintf("Check %s (checked=%v)", target, checked)
		return &host.WorkspaceEditPrepared{
			Action:      action,
			Target:      u.Raw,
			Summary:     summary,
			DiffPreview: summary,
			AutoApprove: true,
			Payload:     payload,
		}, nil

	case "run.actual":
		target := firstNonEmptyStr(strField(params, "target_block_id", "module_id", "step_id"), strField(payload, "_target_id"))
		if target == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] run.actual requires module_id or target_block_id")
		}
		payload["_target_block_id"] = target
		summary := fmt.Sprintf("Record actual value on %s", target)
		return &host.WorkspaceEditPrepared{
			Action:      action,
			Target:      u.Raw,
			Summary:     summary,
			DiffPreview: tx.UnifiedDiff("", summary+"\n", r.a.p.path()),
			Payload:     payload,
		}, nil

	case "run.exclude_wells":
		plateID := firstNonEmptyStr(strField(params, "plate_id", "target_block_id"), strField(payload, "_target_id"))
		if plateID == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] run.exclude_wells requires plate_id")
		}
		payload["_target_block_id"] = plateID
		summary := fmt.Sprintf("Exclude wells %v on plate %s (reason: %s)", params["wells"], plateID, strField(params, "reason"))
		return &host.WorkspaceEditPrepared{
			Action:      action,
			Target:      u.Raw,
			Summary:     summary,
			DiffPreview: tx.UnifiedDiff("", summary+"\n", r.a.p.path()),
			Payload:     payload,
		}, nil

	case "run.unblind":
		reason := firstNonEmptyStr(strField(params, "reason"), "post-lock unblinding")
		operator := firstNonEmptyStr(strField(params, "operator"), "researcher")
		summary := fmt.Sprintf("IRREVERSIBLE: Unblind active experiment run (operator=%s, reason=%s)", operator, reason)
		return &host.WorkspaceEditPrepared{
			Action:          action,
			Target:          u.Raw,
			Summary:         summary,
			DiffPreview:     tx.UnifiedDiff("", summary+"\n", r.a.p.path()),
			AutoApprove:     false,
			RequireApproval: true,
			Payload:         payload,
		}, nil
	}
	return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported run action %q", action)
}

func (r *runAdapter) Commit(_ context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	params := prepared.Payload
	if params == nil {
		params = map[string]any{}
	}
	target := strField(params, "_target_block_id")

	switch prepared.Action {
	case "run.check":
		ops := []tx.EditOp{{CommandID: "lab.check", TargetBlockID: target, Args: params}}
		res, err := r.a.CommitEdit(r.a.DiskHash(), fmt.Sprintf("run-check-%d", time.Now().UnixNano()), ops)
		if err != nil {
			return nil, err
		}
		r.a.notifyWorkspaceMutated("run", target)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     prepared.Summary,
			AffectedIDs: []string{target},
			Data:        map[string]any{"commit": res},
		}, nil

	case "run.actual":
		ops := []tx.EditOp{{CommandID: "lab.param_actual", TargetBlockID: target, Args: params}}
		res, err := r.a.CommitEdit(r.a.DiskHash(), fmt.Sprintf("run-actual-%d", time.Now().UnixNano()), ops)
		if err != nil {
			return nil, err
		}
		r.a.notifyWorkspaceMutated("run", target)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     prepared.Summary,
			AffectedIDs: []string{target},
			Data:        map[string]any{"commit": res},
		}, nil

	case "run.exclude_wells":
		ops := []tx.EditOp{{CommandID: "lab.plate_exclude", TargetBlockID: target, Args: params}}
		res, err := r.a.CommitEdit(r.a.DiskHash(), fmt.Sprintf("run-exclude-%d", time.Now().UnixNano()), ops)
		if err != nil {
			return nil, err
		}
		r.a.notifyWorkspaceMutated("run", target)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     prepared.Summary,
			AffectedIDs: []string{target},
			Data:        map[string]any{"commit": res},
		}, nil

	case "run.unblind":
		note := fmt.Sprintf("UNBLINDED at %s by %s: %s",
			time.Now().UTC().Format(time.RFC3339),
			firstNonEmptyStr(strField(params, "operator"), "researcher"),
			firstNonEmptyStr(strField(params, "reason"), "post-lock review"),
		)
		docPath := r.a.p.path()
		if docPath != "" {
			if raw, err := os.ReadFile(docPath); err == nil {
				next := strings.TrimRight(string(raw), "\n") + "\n\n> [AUDIT] " + note + "\n"
				if err := os.WriteFile(docPath, []byte(next), 0o644); err != nil {
					return nil, err
				}
				if r.a.p.OnCommitted != nil {
					r.a.p.OnCommitted(next)
				}
			}
		}
		r.a.notifyWorkspaceMutated("run", "unblind")
		return &host.WorkspaceEditResult{
			OK:      true,
			Action:  prepared.Action,
			Target:  prepared.Target,
			Summary: note,
			Data:    map[string]any{"audit_note": note, "unblinded": true},
		}, nil
	}
	return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported run action %q", prepared.Action)
}

// ---------------------------------------------------------------------------
// 3. Vault DomainAdapter (10 actions; `vault.seal` ALWAYS sets RequireApproval=true)
// ---------------------------------------------------------------------------

type vaultAdapter struct {
	a *adapter
}

func (v *vaultAdapter) Scheme() string { return "vault" }

func (v *vaultAdapter) Actions() []string {
	return []string{
		"vault.create",
		"vault.mkdir",
		"vault.rename",
		"vault.move",
		"vault.duplicate",
		"vault.delete",
		"vault.restore_trash",
		"vault.save_template",
		"vault.backup_zip",
		"vault.seal",
	}
}

func sanitizeVaultRel(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "vault://")
	s = strings.TrimLeft(s, "/")
	clean := filepath.ToSlash(filepath.Clean(s))
	if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || filepath.IsAbs(s) {
		return "", fmt.Errorf("[INVALID_ARGS] unsafe vault path %q", raw)
	}
	return clean, nil
}

func (v *vaultAdapter) Read(_ context.Context, u host.ParsedURI) (any, error) {
	// Single `.asterml` file read: delegate to inner astercore host for full content/line slicing.
	if u.Selector == host.SelectorSingle && u.ID != "" && u.LegacyAlias == "" {
		rel, err := sanitizeVaultRel(firstNonEmptyStr(u.Path, u.ID))
		if err != nil {
			return nil, err
		}
		abs := filepath.Join(v.a.p.vaultRoot(), filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil {
			return nil, fmt.Errorf("[NOT_FOUND] vault file %q: %w", rel, err)
		}
		return map[string]any{
			"engine":   "asterlab-live",
			"rel_path": rel,
			"content":  string(raw),
		}, nil
	}

	var files []VaultFileEntry
	if v.a.p.VaultFiles != nil {
		files = v.a.p.VaultFiles()
	} else if vl, err := vault.Open(v.a.p.vaultRoot()); err == nil {
		if _, entries, err := vl.ScanTree(); err == nil {
			for _, f := range entries {
				if f.IsTemplate || f.IsAsset {
					continue
				}
				files = append(files, VaultFileEntry{
					RelPath: f.RelPath,
					Title:   firstNonEmptyStr(f.Title, f.Name),
					Folder:  f.Folder,
					Date:    f.Date,
				})
			}
		}
	}
	var filtered []VaultFileEntry
	for _, f := range files {
		if q := strings.ToLower(strings.TrimSpace(u.Query)); q != "" {
			hay := strings.ToLower(f.RelPath + " " + f.Title + " " + f.Date + " " + f.Folder)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		filtered = append(filtered, f)
	}
	if u.CountOnly {
		return map[string]any{"engine": "asterlab-live", "total": len(filtered)}, nil
	}
	return map[string]any{
		"engine": "asterlab-live",
		"total":  len(filtered),
		"files":  paginateSlice(filtered, u.Offset, u.Limit),
	}, nil
}

func (v *vaultAdapter) Prepare(_ context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	payload := cloneMap(params)
	rawRel := firstNonEmptyStr(u.Path, u.ID, strField(params, "rel_path", "path"))
	if action != "vault.backup_zip" {
		rel, err := sanitizeVaultRel(rawRel)
		if err != nil {
			return nil, err
		}
		payload["_rel_path"] = rel
	}

	rel := strField(payload, "_rel_path")
	summary := fmt.Sprintf("%s %s", action, rel)
	requireApproval := false
	if action == "vault.seal" {
		requireApproval = true
		summary = fmt.Sprintf("IRREVERSIBLE: Cryptographically seal %s", rel)
	}
	return &host.WorkspaceEditPrepared{
		Action:          action,
		Target:          u.Raw,
		Summary:         summary,
		DiffPreview:     tx.UnifiedDiff("", summary+"\n", firstNonEmptyStr(rel, "vault")),
		RequireApproval: requireApproval,
		Payload:         payload,
	}, nil
}

func (v *vaultAdapter) Commit(_ context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	params := prepared.Payload
	if params == nil {
		params = map[string]any{}
	}
	root := v.a.p.vaultRoot()
	rel := strField(params, "_rel_path")

	switch prepared.Action {
	case "vault.create":
		if !strings.HasSuffix(strings.ToLower(rel), ".asterml") {
			rel += ".asterml"
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, err
		}
		content := strField(params, "content")
		if content == "" {
			title := firstNonEmptyStr(strField(params, "title"), strings.TrimSuffix(filepath.Base(rel), ".asterml"))
			date := firstNonEmptyStr(strField(params, "date"), time.Now().Format("2006-01-02"))
			content = fmt.Sprintf("---\nasterml: \"2.1\"\ntitle: %s\ndate: %s\nstage: planned\n---\n\n# %s\n", title, date, title)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			return nil, err
		}
		v.a.notifyWorkspaceMutated("vault", rel)
		return &host.WorkspaceEditResult{OK: true, Action: prepared.Action, Target: prepared.Target, Summary: "Created " + rel, AffectedIDs: []string{rel}}, nil

	case "vault.mkdir":
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return nil, err
		}
		v.a.notifyWorkspaceMutated("vault", rel)
		return &host.WorkspaceEditResult{OK: true, Action: prepared.Action, Target: prepared.Target, Summary: "Created folder " + rel, AffectedIDs: []string{rel}}, nil

	case "vault.rename":
		newName := strField(params, "new_name", "name")
		if newName == "" || strings.Contains(newName, "/") || strings.Contains(newName, "..") {
			return nil, fmt.Errorf("[INVALID_ARGS] vault.rename requires safe new_name")
		}
		srcAbs := filepath.Join(root, filepath.FromSlash(rel))
		dstRel := filepath.ToSlash(filepath.Join(filepath.Dir(rel), newName))
		dstAbs := filepath.Join(root, filepath.FromSlash(dstRel))
		if err := os.Rename(srcAbs, dstAbs); err != nil {
			return nil, err
		}
		v.a.notifyWorkspaceMutated("vault", dstRel)
		return &host.WorkspaceEditResult{OK: true, Action: prepared.Action, Target: prepared.Target, Summary: fmt.Sprintf("Renamed %s -> %s", rel, dstRel), AffectedIDs: []string{rel, dstRel}}, nil

	case "vault.move":
		dstRel, err := sanitizeVaultRel(strField(params, "dest_path", "dest"))
		if err != nil {
			return nil, err
		}
		srcAbs := filepath.Join(root, filepath.FromSlash(rel))
		dstAbs := filepath.Join(root, filepath.FromSlash(dstRel))
		if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
			return nil, err
		}
		if err := os.Rename(srcAbs, dstAbs); err != nil {
			return nil, err
		}
		v.a.notifyWorkspaceMutated("vault", dstRel)
		return &host.WorkspaceEditResult{OK: true, Action: prepared.Action, Target: prepared.Target, Summary: fmt.Sprintf("Moved %s -> %s", rel, dstRel), AffectedIDs: []string{rel, dstRel}}, nil

	case "vault.duplicate":
		srcAbs := filepath.Join(root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(srcAbs)
		if err != nil {
			return nil, err
		}
		dstRelRaw := strField(params, "dest_path")
		if dstRelRaw == "" {
			ext := filepath.Ext(rel)
			dstRelRaw = strings.TrimSuffix(rel, ext) + "_copy" + ext
		}
		dstRel, err := sanitizeVaultRel(dstRelRaw)
		if err != nil {
			return nil, err
		}
		next := string(raw)
		if nt := strField(params, "new_title"); nt != "" {
			next = asterdoc.SetFrontmatterMetadata(next, nt, "", "")
		}
		dstAbs := filepath.Join(root, filepath.FromSlash(dstRel))
		if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dstAbs, []byte(next), 0o644); err != nil {
			return nil, err
		}
		v.a.notifyWorkspaceMutated("vault", dstRel)
		return &host.WorkspaceEditResult{OK: true, Action: prepared.Action, Target: prepared.Target, Summary: fmt.Sprintf("Duplicated %s -> %s", rel, dstRel), AffectedIDs: []string{dstRel}}, nil

	case "vault.delete":
		srcAbs := filepath.Join(root, filepath.FromSlash(rel))
		trashDir := filepath.Join(root, vault.SystemDirName, vault.TrashDirName)
		if err := os.MkdirAll(trashDir, 0o755); err != nil {
			return nil, err
		}
		trashName := fmt.Sprintf("%d_%s", time.Now().Unix(), filepath.Base(rel))
		dstAbs := filepath.Join(trashDir, trashName)
		if err := os.Rename(srcAbs, dstAbs); err != nil {
			return nil, err
		}
		v.a.notifyWorkspaceMutated("vault", rel)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Moved %s to trash (%s)", rel, trashName),
			AffectedIDs: []string{rel},
			Data:        map[string]any{"trash_name": trashName},
		}, nil

	case "vault.restore_trash":
		trashAbs := filepath.Join(root, vault.SystemDirName, vault.TrashDirName, filepath.Base(rel))
		dstRaw := firstNonEmptyStr(strField(params, "dest_path"), filepath.Base(rel))
		dstRel, err := sanitizeVaultRel(dstRaw)
		if err != nil {
			return nil, err
		}
		dstAbs := filepath.Join(root, filepath.FromSlash(dstRel))
		if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
			return nil, err
		}
		if err := os.Rename(trashAbs, dstAbs); err != nil {
			return nil, err
		}
		v.a.notifyWorkspaceMutated("vault", dstRel)
		return &host.WorkspaceEditResult{OK: true, Action: prepared.Action, Target: prepared.Target, Summary: "Restored " + dstRel, AffectedIDs: []string{dstRel}}, nil

	case "vault.save_template":
		srcAbs := filepath.Join(root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(srcAbs)
		if err != nil {
			return nil, err
		}
		tplName := firstNonEmptyStr(strField(params, "template_name"), filepath.Base(rel))
		if !strings.HasSuffix(strings.ToLower(tplName), ".asterml") {
			tplName += ".asterml"
		}
		tplRel := filepath.ToSlash(filepath.Join(vault.TemplatesDirName, filepath.Base(tplName)))
		tplAbs := filepath.Join(root, filepath.FromSlash(tplRel))
		if err := os.MkdirAll(filepath.Dir(tplAbs), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(tplAbs, raw, 0o644); err != nil {
			return nil, err
		}
		v.a.notifyWorkspaceMutated("vault", tplRel)
		return &host.WorkspaceEditResult{OK: true, Action: prepared.Action, Target: prepared.Target, Summary: "Saved template " + tplRel, AffectedIDs: []string{tplRel}}, nil

	case "vault.backup_zip":
		outRel := firstNonEmptyStr(strField(params, "output_path"), fmt.Sprintf("exports/vault_backup_%s.zip", time.Now().Format("20060102_150405")))
		outAbs := outRel
		if !filepath.IsAbs(outAbs) {
			outAbs = filepath.Join(root, filepath.FromSlash(outRel))
		}
		if err := os.MkdirAll(filepath.Dir(outAbs), 0o755); err != nil {
			return nil, err
		}
		f, err := os.Create(outAbs)
		if err != nil {
			return nil, err
		}
		zw := zip.NewWriter(f)
		count := 0
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, wErr error) error {
			if wErr != nil || d.IsDir() {
				return nil
			}
			if strings.EqualFold(p, outAbs) {
				return nil
			}
			relP, rErr := filepath.Rel(root, p)
			if rErr != nil {
				return nil
			}
			data, rErr := os.ReadFile(p)
			if rErr != nil {
				return nil
			}
			w, wErr := zw.Create(filepath.ToSlash(relP))
			if wErr != nil {
				return nil
			}
			_, _ = w.Write(data)
			count++
			return nil
		})
		_ = zw.Close()
		_ = f.Close()
		return &host.WorkspaceEditResult{
			OK:      true,
			Action:  prepared.Action,
			Target:  prepared.Target,
			Summary: fmt.Sprintf("Backed up %d vault files to %s", count, outAbs),
			Data:    map[string]any{"output_path": outAbs, "files_archived": count},
		}, nil

	case "vault.seal":
		srcAbs := filepath.Join(root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(srcAbs)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(raw)
		hashHex := hex.EncodeToString(sum[:])
		signer := firstNonEmptyStr(strField(params, "signer"), "researcher")
		stmt := firstNonEmptyStr(strField(params, "statement"), "Record sealed for integrity")
		sealRec := map[string]any{
			"rel_path":  rel,
			"sha256":    hashHex,
			"signer":    signer,
			"statement": stmt,
			"sealed_at": time.Now().UTC().Format(time.RFC3339),
		}
		sealPath := filepath.Join(root, vault.SystemDirName, "seals", slugID("seal", rel)+".json")
		if err := os.MkdirAll(filepath.Dir(sealPath), 0o755); err != nil {
			return nil, err
		}
		b, _ := json.MarshalIndent(sealRec, "", "  ")
		if err := os.WriteFile(sealPath, b, 0o644); err != nil {
			return nil, err
		}
		v.a.notifyWorkspaceMutated("vault", rel)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Sealed %s (sha256=%s)", rel, shortHashLen(hashHex, 12)),
			AffectedIDs: []string{rel},
			Data:        sealRec,
		}, nil
	}
	return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported vault action %q", prepared.Action)
}

// ---------------------------------------------------------------------------
// 4. UI DomainAdapter (9 actions, aliases `app://`)
// ---------------------------------------------------------------------------

type uiAdapter struct {
	a *adapter
}

func (u *uiAdapter) Scheme() string { return "ui" }

func (u *uiAdapter) Actions() []string {
	return []string{
		"ui.open",
		"ui.select",
		"ui.prefill_new",
		"ui.set_mode",
		"ui.undo",
		"ui.redo",
		"ui.export",
		"ui.sync_lan",
		"ui.pin",
	}
}

func (u *uiAdapter) Read(_ context.Context, _ host.ParsedURI) (any, error) {
	var vivSel, pantrySel []string
	if u.a.p.Bridge != nil {
		vivSel = u.a.p.Bridge.SelectedVivariumCageIDs()
		pantrySel = u.a.p.Bridge.SelectedPantryIDs()
	} else {
		vivSel = u.a.headlessSelectedVivariumIDs()
		pantrySel = u.a.headlessSelectedPantryIDs()
	}
	selText := ""
	if u.a.p.ActiveSelection != nil {
		selText = u.a.p.ActiveSelection()
	}
	return map[string]any{
		"engine":                "asterlab-live",
		"doc_path":              u.a.p.path(),
		"mode_lab":              u.a.p.modeLab(),
		"dirty":                 u.a.hasUnsavedDraft(),
		"active_selection":      selText,
		"selected_vivarium_ids": vivSel,
		"selected_pantry_ids":   pantrySel,
	}, nil
}

func (u *uiAdapter) Prepare(_ context.Context, action string, target host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	payload := cloneMap(params)
	if target.Raw != "" {
		payload["_target_uri"] = target.Raw
		payload["_target_scheme"] = target.Scheme
		if len(target.IDs) > 0 {
			payload["_target_ids"] = target.IDs
		} else if target.ID != "" {
			payload["_target_ids"] = []string{target.ID}
		}
	}
	autoApprove := action != "ui.sync_lan"
	summary := fmt.Sprintf("%s %s", action, firstNonEmptyStr(target.Raw, strField(params, "target", "mode")))
	return &host.WorkspaceEditPrepared{
		Action:      action,
		Target:      target.Raw,
		Summary:     summary,
		DiffPreview: summary,
		AutoApprove: autoApprove,
		Payload:     payload,
	}, nil
}

func (u *uiAdapter) Commit(_ context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	params := prepared.Payload
	if params == nil {
		params = map[string]any{}
	}
	targetURI := strField(params, "_target_uri")
	targetScheme := strings.ToLower(strField(params, "_target_scheme"))

	switch prepared.Action {
	case "ui.open":
		if u.a.p.OnAppAction != nil {
			act := firstNonEmptyStr(strField(params, "_legacy_app_action"), "open")
			tgt := firstNonEmptyStr(strField(params, "_legacy_app_target"), targetURI, strField(params, "tab", "target"))
			if err := u.a.p.OnAppAction(act, tgt, params); err != nil {
				return nil, err
			}
		} else if u.a.p.Bridge != nil && targetURI != "" {
			if err := u.a.p.Bridge.HandleWorkspaceURI(targetURI); err != nil {
				return nil, err
			}
		}
		return &host.WorkspaceEditResult{OK: true, Action: prepared.Action, Target: prepared.Target, Summary: "Opened " + firstNonEmptyStr(targetURI, strField(params, "tab", "target"))}, nil

	case "ui.select":
		ids := stringSliceField(params, "_target_ids", "ids", "cages")
		mode := strings.ToLower(firstNonEmptyStr(strField(params, "mode"), "replace"))
		if mode == "clear" {
			ids = nil
		}
		switch targetScheme {
		case "vivarium":
			if u.a.p.Bridge != nil {
				if len(ids) > 0 {
					if cages, err := u.a.p.Bridge.ListVivariumCages(); err == nil {
						resolved := make([]string, 0, len(ids))
						for _, rawID := range ids {
							if _, cg, ok := findCageByIDOrCode(cages, rawID); ok {
								resolved = append(resolved, cg.ID)
							} else {
								resolved = append(resolved, rawID)
							}
						}
						ids = resolved
					}
				}
				if mode == "add" {
					ids = append(u.a.p.Bridge.SelectedVivariumCageIDs(), ids...)
				}
				u.a.p.Bridge.SelectVivariumCageIDs(ids)
			} else {
				u.a.setHeadlessSelectedVivariumIDs(ids, mode == "add")
			}
		case "pantry":
			if u.a.p.Bridge != nil {
				if mode == "add" {
					ids = append(u.a.p.Bridge.SelectedPantryIDs(), ids...)
				}
				u.a.p.Bridge.SelectPantryIDs(ids)
			} else {
				u.a.setHeadlessSelectedPantryIDs(ids, mode == "add")
			}
		case "gallery":
			u.a.setHeadlessSelectedGalleryIDs(ids, mode == "add")
		}
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Updated %s selection (%d items)", targetScheme, len(ids)),
			AffectedIDs: ids,
			Data:        map[string]any{"scheme": targetScheme, "ids": ids, "mode": mode},
		}, nil

	case "ui.set_mode":
		mode := strings.ToLower(firstNonEmptyStr(strField(params, "mode"), "design"))
		if u.a.p.OnAppAction != nil {
			if err := u.a.p.OnAppAction("mode", mode, params); err != nil {
				return nil, err
			}
		}
		return &host.WorkspaceEditResult{OK: true, Action: prepared.Action, Target: prepared.Target, Summary: "Switched mode to " + mode}, nil

	case "ui.prefill_new", "ui.undo", "ui.redo", "ui.export", "ui.sync_lan", "ui.pin":
		verb := strings.TrimPrefix(prepared.Action, "ui.")
		tgt := firstNonEmptyStr(targetURI, strField(params, "format", "target"), verb)
		if u.a.p.OnAppAction != nil {
			if err := u.a.p.OnAppAction(verb, tgt, params); err != nil {
				return nil, err
			}
		}
		return &host.WorkspaceEditResult{OK: true, Action: prepared.Action, Target: prepared.Target, Summary: prepared.Summary}, nil
	}
	return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported ui action %q", prepared.Action)
}

// ---------------------------------------------------------------------------
// 5. Config DomainAdapter (1 action: `cfg.set`, canonical `.asterlab/config.json`)
// ---------------------------------------------------------------------------

type cfgAdapter struct {
	a *adapter
}

func (c *cfgAdapter) Scheme() string { return "cfg" }

func (c *cfgAdapter) Actions() []string { return []string{"cfg.set"} }

var cfgBlockedFragments = []string{
	"api_key", "apikey", "exa_key", "exakey", "secret", "token",
	"password", "passwd", "private_key", "privatekey", "credential", "oauth", "cookie",
}

func isCfgSecretKey(key string) bool {
	low := strings.ToLower(strings.TrimSpace(key))
	for _, frag := range cfgBlockedFragments {
		if strings.Contains(low, frag) {
			return true
		}
	}
	return false
}

func canonicalConfigPath(vaultRoot string) string {
	return filepath.Join(vaultRoot, vault.SystemDirName, vault.ConfigFileName)
}

func readCanonicalConfigMap(vaultRoot string) map[string]any {
	v, err := vault.Open(vaultRoot)
	if err != nil {
		return map[string]any{}
	}
	cfg := v.Config
	liquidGlass := true
	if cfg.LiquidGlass != nil {
		liquidGlass = *cfg.LiquidGlass
	}
	autoArchive := true
	if cfg.AutoArchiveAssets != nil {
		autoArchive = *cfg.AutoArchiveAssets
	}
	return map[string]any{
		"default_project_dir":  cfg.DefaultProjectDir,
		"hide_assets_in_tree":  cfg.HideAssetsInTree,
		"assets_collapsed":     cfg.AssetsCollapsed,
		"theme_source":         cfg.ThemeSource,
		"theme_preset":         cfg.ThemePreset,
		"liquid_glass":         liquidGlass,
		"text_scale":           cfg.TextScale,
		"density":              cfg.Density,
		"reduce_motion":        cfg.ReduceMotion,
		"default_open_mode":    cfg.DefaultOpenMode,
		"default_plate_format": cfg.DefaultPlateFormat,
		"default_excess_pct":   cfg.DefaultExcessPct,
		"auto_archive_assets":  autoArchive,
		"template_folder":      v.TemplateFolder(),
		"mobile_pull_action":   cfg.MobilePullAction,
	}
}

func (c *cfgAdapter) Read(_ context.Context, u host.ParsedURI) (any, error) {
	var safe map[string]any
	if c.a.p.Bridge != nil {
		var err error
		safe, err = c.a.p.Bridge.ReadConfig()
		if err != nil {
			return nil, err
		}
	} else {
		safe = readCanonicalConfigMap(c.a.p.vaultRoot())
	}

	key := ""
	if u.Selector == host.SelectorSingle && u.ID != "" && u.LegacyAlias == "" {
		key = strings.TrimPrefix(u.ID, "prefs/")
	} else if strings.HasPrefix(strings.ToLower(u.Path), "prefs/") {
		key = strings.TrimPrefix(u.Path, "prefs/")
	}
	if key != "" {
		if isCfgSecretKey(key) {
			return nil, fmt.Errorf("[SECURITY_BLOCKED] cfg:// cannot read secret key %q", key)
		}
		return map[string]any{"key": key, "value": safe[key]}, nil
	}
	return map[string]any{"engine": "asterlab-live", "settings": safe, "prefs": safe}, nil
}

func (c *cfgAdapter) Prepare(_ context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	key := strField(params, "key")
	if key == "" && u.ID != "" && u.ID != "all" && u.ID != "settings" && u.ID != "prefs" {
		key = strings.TrimPrefix(u.ID, "prefs/")
	}
	if key == "" && u.Path != "" {
		key = strings.TrimPrefix(u.Path, "prefs/")
	}
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return nil, fmt.Errorf("[INVALID_ARGS] cfg.set requires key")
	}
	if isCfgSecretKey(key) {
		return nil, fmt.Errorf("[SECURITY_BLOCKED] cfg:// cannot read or write secret key %q", key)
	}
	val, hasVal := params["value"]
	if !hasVal {
		return nil, fmt.Errorf("[INVALID_ARGS] cfg.set requires value")
	}
	if !isAllowedCfgKey(key) {
		return nil, fmt.Errorf("[INVALID_ARGS] unsupported config key %q", key)
	}
	payload := map[string]any{"key": key, "value": val}
	cur := readCanonicalConfigMap(c.a.p.vaultRoot())
	oldJSON, _ := json.MarshalIndent(map[string]any{key: cur[key]}, "", "  ")
	newJSON, _ := json.MarshalIndent(map[string]any{key: val}, "", "  ")
	return &host.WorkspaceEditPrepared{
		Action:      action,
		Target:      u.Raw,
		Summary:     fmt.Sprintf("Set config %s = %v", key, val),
		DiffPreview: tx.UnifiedDiff(string(oldJSON)+"\n", string(newJSON)+"\n", ".asterlab/config.json"),
		Payload:     payload,
	}, nil
}

func isAllowedCfgKey(k string) bool {
	switch k {
	case "default_project_dir", "hide_assets_in_tree", "assets_collapsed",
		"theme_source", "theme_preset", "liquid_glass", "text_scale",
		"density", "reduce_motion", "default_open_mode", "default_plate_format",
		"default_excess_pct", "auto_archive_assets", "template_folder",
		"mobile_pull_action", "mobile_auto_hide_dock", "mobile_edit_toolbar":
		return true
	default:
		return false
	}
}

func (c *cfgAdapter) Commit(_ context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	key := strings.ToLower(strField(prepared.Payload, "key"))
	val := prepared.Payload["value"]
	if isCfgSecretKey(key) {
		return nil, fmt.Errorf("[SECURITY_BLOCKED] cfg:// cannot read or write secret key %q", key)
	}

	if c.a.p.Bridge != nil {
		if _, err := c.a.p.Bridge.UpdateConfig(map[string]any{key: val}); err != nil {
			return nil, err
		}
	} else {
		vl, err := vault.Open(c.a.p.vaultRoot())
		if err != nil {
			return nil, err
		}
		if err := applyHeadlessVaultConfig(vl, key, val); err != nil {
			return nil, err
		}
	}
	c.a.notifyWorkspaceMutated("cfg", key)
	return &host.WorkspaceEditResult{
		OK:          true,
		Action:      prepared.Action,
		Target:      prepared.Target,
		Summary:     fmt.Sprintf("Updated %s", key),
		AffectedIDs: []string{key},
		Data:        map[string]any{"key": key, "value": val},
	}, nil
}

func applyHeadlessVaultConfig(vl *vault.Vault, key string, val any) error {
	switch key {
	case "default_project_dir":
		vl.Config.DefaultProjectDir = strings.TrimSpace(fmt.Sprint(val))
	case "hide_assets_in_tree":
		if b, ok := val.(bool); ok {
			vl.Config.HideAssetsInTree = b
		}
	case "assets_collapsed":
		if b, ok := val.(bool); ok {
			vl.Config.AssetsCollapsed = b
		}
	case "theme_source":
		v := strings.ToLower(strings.TrimSpace(fmt.Sprint(val)))
		if v != "system" && v != "light" && v != "dark" {
			return fmt.Errorf("[INVALID_ARGS] theme_source must be system|light|dark")
		}
		vl.Config.ThemeSource = v
	case "theme_preset":
		v := strings.ToLower(strings.TrimSpace(fmt.Sprint(val)))
		if v != "aurora" && v != "zinc" && v != "warm" {
			return fmt.Errorf("[INVALID_ARGS] theme_preset must be aurora|zinc|warm")
		}
		vl.Config.ThemePreset = v
	case "liquid_glass":
		if b, ok := val.(bool); ok {
			vl.Config.LiquidGlass = &b
		}
	case "text_scale":
		if f, ok := floatField(map[string]any{"v": val}, "v"); ok {
			vl.Config.TextScale = float32(f)
		}
	case "density":
		v := strings.ToLower(strings.TrimSpace(fmt.Sprint(val)))
		if v != "comfortable" && v != "compact" {
			return fmt.Errorf("[INVALID_ARGS] density must be comfortable|compact")
		}
		vl.Config.Density = v
	case "reduce_motion":
		if b, ok := val.(bool); ok {
			vl.Config.ReduceMotion = b
		}
	case "default_open_mode":
		v := strings.ToLower(strings.TrimSpace(fmt.Sprint(val)))
		if v != "edit" && v != "read" {
			return fmt.Errorf("[INVALID_ARGS] default_open_mode must be edit|read")
		}
		vl.Config.DefaultOpenMode = v
	case "default_plate_format":
		if n, ok := intField(map[string]any{"v": val}, "v"); ok {
			vl.Config.DefaultPlateFormat = n
		}
	case "default_excess_pct":
		if n, ok := intField(map[string]any{"v": val}, "v"); ok {
			vl.Config.DefaultExcessPct = n
		}
	case "auto_archive_assets":
		if b, ok := val.(bool); ok {
			vl.Config.AutoArchiveAssets = &b
		}
	case "template_folder":
		return vl.SetTemplateFolder(strings.TrimSpace(fmt.Sprint(val)))
	case "mobile_pull_action":
		vl.Config.MobilePullAction = strings.ToLower(strings.TrimSpace(fmt.Sprint(val)))
	case "mobile_auto_hide_dock":
		if b, ok := val.(bool); ok {
			vl.Config.MobileAutoHideDock = &b
		}
	case "mobile_edit_toolbar":
		if b, ok := val.(bool); ok {
			vl.Config.MobileEditToolbar = &b
		}
	default:
		return fmt.Errorf("[INVALID_ARGS] unsupported config key %q", key)
	}
	return vl.SaveConfig()
}

// Keep sort import used for deterministic selection/config helpers.
var _ = sort.Strings
