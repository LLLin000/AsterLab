package nousadapter

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/csv"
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
		} else if verb == "start" || (verb == "set" && sec > 0) {
			bt.Steps = nil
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

func (r *runAdapter) loadActiveDoc() (*asterdoc.Document, string, string) {
	src := r.a.p.source()
	docPath := r.a.p.path()
	if strings.TrimSpace(src) == "" && docPath != "" {
		if b, err := os.ReadFile(docPath); err == nil {
			src = string(b)
		}
	}
	doc, err := asterdoc.Parse(src)
	if err != nil {
		return nil, src, docPath
	}
	return doc, src, docPath
}

func itemCheckedBool(im map[string]any) bool {
	if im == nil {
		return false
	}
	if b, ok := im["done"].(bool); ok {
		return b
	}
	if b, ok := im["checked"].(bool); ok {
		return b
	}
	return false
}

func extractParamTableEntry(stepID, modID string, data map[string]any) (map[string]any, []map[string]any) {
	title, _ := data["title"].(string)
	var rowsOut []map[string]any
	var actualsOut []map[string]any
	if rows, ok := data["rows"].([]any); ok {
		for _, rawRow := range rows {
			rm, ok := rawRow.(map[string]any)
			if !ok {
				continue
			}
			rowEntry := map[string]any{
				"key":     rm["key"],
				"label":   firstNonEmptyStr(fmt.Sprint(rm["label"]), fmt.Sprint(rm["name"]), fmt.Sprint(rm["key"])),
				"planned": rm["planned"],
				"value":   rm["value"],
				"unit":    rm["unit"],
			}
			if rm["label"] == nil && rm["name"] == nil {
				rowEntry["label"] = rm["key"]
			}
			if act, hasAct := rm["actual"]; hasAct && act != nil {
				rowEntry["actual"] = act
				actEntry := map[string]any{
					"module_id": modID,
					"block_id":  modID,
					"key":       rm["key"],
					"actual":    act,
					"unit":      firstNonEmptyStr(strField(rm, "actual_unit"), strField(rm, "unit")),
				}
				if stepID != "" {
					actEntry["step_id"] = stepID
				}
				actualsOut = append(actualsOut, actEntry)
			}
			if au, ok := rm["actual_unit"]; ok && au != nil {
				rowEntry["actual_unit"] = au
			}
			if note, ok := rm["note"]; ok && note != nil {
				rowEntry["note"] = note
			}
			rowsOut = append(rowsOut, rowEntry)
		}
	}
	tbl := map[string]any{
		"module_id": modID,
		"block_id":  modID,
		"title":     title,
		"rows":      rowsOut,
	}
	if stepID != "" {
		tbl["step_id"] = stepID
	}
	return tbl, actualsOut
}

func extractPlateEntry(stepID, modID string, data map[string]any) map[string]any {
	title, _ := data["title"].(string)
	entry := map[string]any{
		"plate_id":  modID,
		"module_id": modID,
		"title":     title,
	}
	if stepID != "" {
		entry["step_id"] = stepID
	}
	if f, ok := data["format"]; ok {
		entry["format"] = f
	}
	if ex, ok := data["excluded_wells"]; ok {
		entry["excluded_wells"] = ex
	}
	if reasons, ok := data["exclude_reasons"]; ok {
		entry["exclude_reasons"] = reasons
	}
	if grps, ok := data["groups"]; ok {
		entry["groups"] = grps
	}
	return entry
}

func (r *runAdapter) Read(_ context.Context, u host.ParsedURI) (any, error) {
	doc, src, docPath := r.loadActiveDoc()
	if doc == nil {
		return map[string]any{
			"engine":       "asterlab-live",
			"doc_path":     docPath,
			"mode_lab":     r.a.modeLab(),
			"steps":        []any{},
			"checklist":    []any{},
			"param_tables": []any{},
			"plates":       []any{},
		}, nil
	}

	type stepSummary struct {
		ID          string           `json:"id"`
		Title       string           `json:"title"`
		Checklist   []map[string]any `json:"checklist,omitempty"`
		ParamTables []map[string]any `json:"param_tables,omitempty"`
		Plates      []map[string]any `json:"plates,omitempty"`
		Actuals     []map[string]any `json:"actuals,omitempty"`
	}
	var steps []stepSummary
	var allChecklist []map[string]any
	var allParamTables []map[string]any
	var allPlates []map[string]any
	var allActuals []map[string]any
	for _, m := range doc.Modules {
		switch m.Kind {
		case "step":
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
					switch kind {
					case "checklist":
						if items, ok := bm["items"].([]any); ok {
							for i, rawIt := range items {
								if im, ok := rawIt.(map[string]any); ok {
									done := itemCheckedBool(im)
									entry := map[string]any{
										"step_id":   m.ID,
										"module_id": blkID,
										"block_id":  blkID,
										"index":     i,
										"id":        im["id"],
										"label":     im["label"],
										"done":      done,
										"checked":   done,
									}
									if note, ok := im["note"]; ok && note != nil {
										entry["note"] = note
									}
									ss.Checklist = append(ss.Checklist, entry)
									allChecklist = append(allChecklist, entry)
								}
							}
						}
					case "param_table":
						tbl, acts := extractParamTableEntry(m.ID, blkID, bm)
						ss.ParamTables = append(ss.ParamTables, tbl)
						allParamTables = append(allParamTables, tbl)
						ss.Actuals = append(ss.Actuals, acts...)
						allActuals = append(allActuals, acts...)
					case "plate":
						pl := extractPlateEntry(m.ID, blkID, bm)
						ss.Plates = append(ss.Plates, pl)
						allPlates = append(allPlates, pl)
					}
					if act, ok := bm["actual"]; ok && act != nil {
						entry := map[string]any{"step_id": m.ID, "module_id": blkID, "block_id": blkID, "actual": act}
						ss.Actuals = append(ss.Actuals, entry)
						allActuals = append(allActuals, entry)
					}
				}
			}
			steps = append(steps, ss)

		case "checklist":
			if items, ok := m.Data["items"].([]any); ok {
				for i, rawIt := range items {
					if im, ok := rawIt.(map[string]any); ok {
						done := itemCheckedBool(im)
						entry := map[string]any{
							"module_id": m.ID,
							"block_id":  m.ID,
							"index":     i,
							"id":        im["id"],
							"label":     im["label"],
							"done":      done,
							"checked":   done,
						}
						if note, ok := im["note"]; ok && note != nil {
							entry["note"] = note
						}
						allChecklist = append(allChecklist, entry)
					}
				}
			}

		case "param_table":
			tbl, acts := extractParamTableEntry("", m.ID, m.Data)
			allParamTables = append(allParamTables, tbl)
			allActuals = append(allActuals, acts...)

		case "plate":
			pl := extractPlateEntry("", m.ID, m.Data)
			allPlates = append(allPlates, pl)
		}
	}

	if u.SubResource == "checklist" || u.ID == "checklist" {
		return map[string]any{"engine": "asterlab-live", "doc_path": docPath, "checklist": allChecklist}, nil
	}
	if u.SubResource == "actuals" || u.ID == "actuals" {
		return map[string]any{"engine": "asterlab-live", "doc_path": docPath, "actuals": allActuals, "param_tables": allParamTables}, nil
	}
	if u.SubResource == "plates" || u.ID == "plates" {
		return map[string]any{"engine": "asterlab-live", "doc_path": docPath, "plates": allPlates}, nil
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
		"engine":       "asterlab-live",
		"doc_path":     docPath,
		"title":        fm.Title,
		"stage":        fm.Stage,
		"mode_lab":     r.a.modeLab(),
		"steps":        steps,
		"checklist":    allChecklist,
		"param_tables": allParamTables,
		"plates":       allPlates,
		"actuals":      allActuals,
	}, nil
}

// resolveRunModuleAndItem resolves checklist / param_table / plate module IDs
// and optional item_index -> item_id against the active document without
// silently guessing when ambiguous (Iron Law #3).
func (r *runAdapter) resolveRunModuleID(wantKind string, candidates ...string) (string, map[string]any, error) {
	doc, _, _ := r.loadActiveDoc()
	if doc == nil {
		for _, c := range candidates {
			if t := strings.TrimSpace(c); t != "" {
				return t, nil, nil
			}
		}
		return "", nil, nil
	}
	findDirect := func(id string) (string, map[string]any, bool) {
		for _, m := range doc.Modules {
			if m.ID == id && m.Kind == wantKind {
				return m.ID, m.Data, true
			}
			if m.Kind == "step" {
				if blocks, ok := m.Data["blocks"].([]any); ok {
					for _, rawBlk := range blocks {
						if bm, ok := rawBlk.(map[string]any); ok {
							bk, _ := bm["kind"].(string)
							bid, _ := bm["id"].(string)
							if bid == id && bk == wantKind {
								return bid, bm, true
							}
						}
					}
				}
			}
		}
		return "", nil, false
	}
	for _, raw := range candidates {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if modID, data, ok := findDirect(id); ok {
			return modID, data, nil
		}
		// Check if id names a step containing matching block(s).
		for _, m := range doc.Modules {
			if m.Kind == "step" && m.ID == id {
				var matches []struct {
					id   string
					data map[string]any
				}
				if blocks, ok := m.Data["blocks"].([]any); ok {
					for _, rawBlk := range blocks {
						if bm, ok := rawBlk.(map[string]any); ok {
							if bk, _ := bm["kind"].(string); bk == wantKind {
								bid, _ := bm["id"].(string)
								matches = append(matches, struct {
									id   string
									data map[string]any
								}{id: bid, data: bm})
							}
						}
					}
				}
				if len(matches) == 1 {
					return matches[0].id, matches[0].data, nil
				}
				if len(matches) > 1 {
					ids := make([]string, len(matches))
					for i, mt := range matches {
						ids[i] = mt.id
					}
					return "", nil, fmt.Errorf("[AMBIGUOUS] step %q contains %d %s modules (%s) | hint: specify module_id explicitly", id, len(matches), wantKind, strings.Join(ids, ", "))
				}
			}
		}
	}
	for _, c := range candidates {
		if t := strings.TrimSpace(c); t != "" {
			return t, nil, nil
		}
	}
	return "", nil, nil
}

func (r *runAdapter) resolveChecklistByItemID(itemID string) (string, map[string]any, error) {
	doc, _, _ := r.loadActiveDoc()
	if doc == nil || strings.TrimSpace(itemID) == "" {
		return "", nil, nil
	}
	type hit struct {
		id   string
		data map[string]any
	}
	var hits []hit
	checkMod := func(id string, data map[string]any) {
		if items, ok := data["items"].([]any); ok {
			for _, raw := range items {
				if im, ok := raw.(map[string]any); ok && strings.TrimSpace(fmt.Sprint(im["id"])) == itemID {
					hits = append(hits, hit{id: id, data: data})
					return
				}
			}
		}
	}
	for _, m := range doc.Modules {
		if m.Kind == "checklist" {
			checkMod(m.ID, m.Data)
		} else if m.Kind == "step" {
			if blocks, ok := m.Data["blocks"].([]any); ok {
				for _, rawBlk := range blocks {
					if bm, ok := rawBlk.(map[string]any); ok {
						if bk, _ := bm["kind"].(string); bk == "checklist" {
							bid, _ := bm["id"].(string)
							checkMod(bid, bm)
						}
					}
				}
			}
		}
	}
	if len(hits) == 1 {
		return hits[0].id, hits[0].data, nil
	}
	if len(hits) > 1 {
		ids := make([]string, len(hits))
		for i, h := range hits {
			ids[i] = h.id
		}
		return "", nil, fmt.Errorf("[AMBIGUOUS] checklist item %q appears in multiple checklists (%s) | hint: specify module_id explicitly", itemID, strings.Join(ids, ", "))
	}
	return "", nil, nil
}

func (r *runAdapter) Prepare(_ context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	payload := cloneMap(params)
	if u.ID != "" && u.ID != "current" && u.ID != "active" {
		payload["_target_id"] = u.ID
	}

	switch action {
	case "run.check":
		modID, modData, err := r.resolveRunModuleID("checklist",
			strField(params, "module_id"),
			strField(params, "block_id"),
			strField(params, "target_block_id"),
			strField(params, "step_id"),
			strField(payload, "_target_id"),
		)
		if err != nil {
			return nil, err
		}
		itemID := strField(params, "item_id")
		if modID == "" && itemID != "" {
			modID, modData, err = r.resolveChecklistByItemID(itemID)
			if err != nil {
				return nil, err
			}
		}
		if itemID == "" {
			if idx, hasIdx := intField(params, "item_index", "index"); hasIdx && modData != nil {
				if items, ok := modData["items"].([]any); ok {
					if idx < 0 || idx >= len(items) {
						return nil, fmt.Errorf("[NOT_FOUND] checklist %q item_index %d out of range (0..%d) | hint: call read(\"run://active\") to inspect checklist items", modID, idx, max(0, len(items)-1))
					}
					if im, ok := items[idx].(map[string]any); ok {
						itemID = strings.TrimSpace(fmt.Sprint(im["id"]))
					}
				}
			}
		}
		if modID == "" || itemID == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] run.check requires module_id (or step_id) and item_id (or item_index) | hint: call read(\"run://active\") to inspect checklist module_id and items")
		}
		done := true
		if b, ok := boolField(params, "done", "checked"); ok {
			done = b
		}
		payload["_target_block_id"] = modID
		payload["module_id"] = modID
		payload["item_id"] = itemID
		payload["done"] = done
		payload["checked"] = done
		summary := fmt.Sprintf("Check %s/%s (done=%v)", modID, itemID, done)
		return &host.WorkspaceEditPrepared{
			Action:      action,
			Target:      u.Raw,
			Summary:     summary,
			DiffPreview: summary,
			AutoApprove: true,
			Payload:     payload,
		}, nil

	case "run.actual":
		modID, _, err := r.resolveRunModuleID("param_table",
			strField(params, "module_id"),
			strField(params, "block_id"),
			strField(params, "target_block_id"),
			strField(params, "step_id"),
			strField(payload, "_target_id"),
		)
		if err != nil {
			return nil, err
		}
		key := strField(params, "key", "param", "name")
		var actual any
		hasActual := false
		for _, k := range []string{"actual", "actual_value", "value"} {
			if v, ok := params[k]; ok && v != nil {
				actual = v
				hasActual = true
				break
			}
		}
		if modID == "" || key == "" || !hasActual {
			return nil, fmt.Errorf("[INVALID_ARGS] run.actual requires module_id, key (or param), and actual (or actual_value) | hint: call read(\"run://active\") to inspect param_tables[].module_id and rows[].key")
		}
		payload["_target_block_id"] = modID
		payload["module_id"] = modID
		payload["key"] = key
		payload["actual"] = actual
		if unit := strField(params, "unit"); unit != "" {
			payload["unit"] = unit
		}
		summary := fmt.Sprintf("Record actual %s=%v on %s", key, actual, modID)
		return &host.WorkspaceEditPrepared{
			Action:      action,
			Target:      u.Raw,
			Summary:     summary,
			DiffPreview: tx.UnifiedDiff("", summary+"\n", r.a.p.path()),
			Payload:     payload,
		}, nil

	case "run.exclude_wells":
		plateID, _, err := r.resolveRunModuleID("plate",
			strField(params, "plate_id"),
			strField(params, "module_id"),
			strField(params, "block_id"),
			strField(params, "target_block_id"),
			strField(payload, "_target_id"),
		)
		if err != nil {
			return nil, err
		}
		wells := stringSliceField(params, "wells", "well")
		if plateID == "" || len(wells) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] run.exclude_wells requires plate_id (or module_id) and non-empty wells | hint: call read(\"run://active\") to inspect plates[].plate_id")
		}
		excluded := true
		if b, ok := boolField(params, "excluded"); ok {
			excluded = b
		}
		payload["_target_block_id"] = plateID
		payload["plate_id"] = plateID
		payload["module_id"] = plateID
		payload["wells"] = wells
		payload["excluded"] = excluded
		reason := strField(params, "reason", "note")
		if reason != "" {
			payload["reason"] = reason
		}
		verb := "Exclude"
		if !excluded {
			verb = "Restore"
		}
		summary := fmt.Sprintf("%s wells %v on plate %s (reason: %s)", verb, wells, plateID, reason)
		return &host.WorkspaceEditPrepared{
			Action:      action,
			Target:      u.Raw,
			Summary:     summary,
			DiffPreview: tx.UnifiedDiff("", summary+"\n", r.a.p.path()),
			Payload:     payload,
		}, nil

	case "run.unblind":
		reason := firstNonEmptyStr(strField(params, "reason"), "实验锁定后复盘揭盲")
		operator := firstNonEmptyStr(strField(params, "operator"), "当前实验员")
		docName := filepath.Base(r.a.p.path())
		if docName == "" || docName == "." {
			docName = "当前实验记录"
		}
		summary := fmt.Sprintf("解除实验「%s」盲法（操作人：%s）", docName, operator)
		preview := fmt.Sprintf("将永久解除实验「%s」的盲法保护并写入不可擦除的揭盲审计记录（此操作不可撤销）\n操作人：%s\n揭盲原因：%s",
			docName, operator, reason)
		return &host.WorkspaceEditPrepared{
			Action:          action,
			Target:          u.Raw,
			Summary:         summary,
			DiffPreview:     preview,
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
		modID := firstNonEmptyStr(strField(params, "module_id"), target)
		itemID := strField(params, "item_id")
		done := true
		if b, ok := boolField(params, "done", "checked"); ok {
			done = b
		}
		cmdArgs := map[string]any{
			"module_id": modID,
			"item_id":   itemID,
			"done":      done,
		}
		if note := strField(params, "note"); note != "" {
			cmdArgs["note"] = note
		}
		ops := []tx.EditOp{{CommandID: "lab.check", TargetBlockID: modID, Args: cmdArgs}}
		res, err := r.a.CommitEdit(r.a.DiskHash(), fmt.Sprintf("run-check-%d", time.Now().UnixNano()), ops)
		if err != nil {
			return nil, err
		}
		r.a.notifyWorkspaceMutated("run", modID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     prepared.Summary,
			AffectedIDs: []string{modID},
			Data:        map[string]any{"commit": res, "module_id": modID, "item_id": itemID, "done": done},
		}, nil

	case "run.actual":
		modID := firstNonEmptyStr(strField(params, "module_id"), target)
		key := strField(params, "key", "param", "name")
		var actual any
		for _, k := range []string{"actual", "actual_value", "value"} {
			if v, ok := params[k]; ok && v != nil {
				actual = v
				break
			}
		}
		cmdArgs := map[string]any{
			"module_id": modID,
			"key":       key,
			"actual":    actual,
		}
		if unit := strField(params, "unit"); unit != "" {
			cmdArgs["unit"] = unit
		}
		if note := strField(params, "note"); note != "" {
			cmdArgs["note"] = note
		}
		ops := []tx.EditOp{{CommandID: "lab.param_actual", TargetBlockID: modID, Args: cmdArgs}}
		res, err := r.a.CommitEdit(r.a.DiskHash(), fmt.Sprintf("run-actual-%d", time.Now().UnixNano()), ops)
		if err != nil {
			return nil, err
		}
		r.a.notifyWorkspaceMutated("run", modID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     prepared.Summary,
			AffectedIDs: []string{modID},
			Data:        map[string]any{"commit": res, "module_id": modID, "key": key, "actual": actual},
		}, nil

	case "run.exclude_wells":
		plateID := firstNonEmptyStr(strField(params, "plate_id", "module_id"), target)
		wells := stringSliceField(params, "wells", "well")
		excluded := true
		if b, ok := boolField(params, "excluded"); ok {
			excluded = b
		}
		cmdArgs := map[string]any{
			"plate_id":  plateID,
			"module_id": plateID,
			"wells":     wells,
			"excluded":  excluded,
		}
		if reason := strField(params, "reason", "note"); reason != "" {
			cmdArgs["reason"] = reason
		}
		ops := []tx.EditOp{{CommandID: "lab.plate_exclude", TargetBlockID: plateID, Args: cmdArgs}}
		res, err := r.a.CommitEdit(r.a.DiskHash(), fmt.Sprintf("run-exclude-%d", time.Now().UnixNano()), ops)
		if err != nil {
			return nil, err
		}
		r.a.notifyWorkspaceMutated("run", plateID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     prepared.Summary,
			AffectedIDs: []string{plateID},
			Data:        map[string]any{"commit": res, "plate_id": plateID, "wells": wells, "excluded": excluded},
		}, nil

	case "run.unblind":
		if r.a.hasUnsavedDraft() {
			return nil, fmt.Errorf("%w: save editor buffer before unblinding", tx.ErrUnsavedDraft)
		}
		note := fmt.Sprintf("UNBLINDED at %s by %s: %s",
			time.Now().UTC().Format(time.RFC3339),
			firstNonEmptyStr(strField(params, "operator"), "researcher"),
			firstNonEmptyStr(strField(params, "reason"), "post-lock review"),
		)
		docPath := r.a.p.path()
		if docPath != "" {
			raw, err := os.ReadFile(docPath)
			if err != nil {
				return nil, fmt.Errorf("[NOT_FOUND] read active document %q: %w", docPath, err)
			}
			next := strings.TrimRight(string(raw), "\n") + "\n\n> [AUDIT] " + note + "\n"
			if ld := r.a.p.liveDoc(); ld != nil {
				if err := ld.ApplyEdit(next); err != nil {
					return nil, err
				}
				if err := ld.Flush(); err != nil {
					return nil, err
				}
			} else {
				tmp := docPath + ".unblind.tmp"
				if err := os.WriteFile(tmp, []byte(next), 0o644); err != nil {
					return nil, err
				}
				if err := os.Rename(tmp, docPath); err != nil {
					_ = os.Remove(tmp)
					return nil, err
				}
			}
			if r.a.p.OnCommitted != nil {
				r.a.p.OnCommitted(next)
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
// 3. Vault DomainAdapter (11 actions; `vault.seal` ALWAYS sets RequireApproval=true)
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
		"vault.import_asset",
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

type vaultAssetEntry struct {
	RelPath    string `json:"rel_path"`
	Name       string `json:"name"`
	Ext        string `json:"ext"`
	SizeBytes  int64  `json:"size_bytes"`
	ModifiedAt string `json:"modified_at"`
	URI        string `json:"uri"`
}

func listVaultAssets(vaultRoot string) []vaultAssetEntry {
	if strings.TrimSpace(vaultRoot) == "" {
		return nil
	}
	assetsDir := filepath.Join(vaultRoot, vault.AssetsDirName)
	var out []vaultAssetEntry
	_ = filepath.WalkDir(assetsDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		low := strings.ToLower(name)
		if strings.HasPrefix(name, ".") || strings.HasSuffix(low, ".asterphoto.json") {
			return nil
		}
		rel, rErr := filepath.Rel(vaultRoot, p)
		if rErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		var size int64
		var mod string
		if info, iErr := d.Info(); iErr == nil {
			size = info.Size()
			mod = info.ModTime().UTC().Format(time.RFC3339)
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
		out = append(out, vaultAssetEntry{
			RelPath:    rel,
			Name:       name,
			Ext:        ext,
			SizeBytes:  size,
			ModifiedAt: mod,
			URI:        "vault://file/" + rel,
		})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out
}

func sliceTextLines(content string, offset, limit int) (sliced string, totalLines int, truncated bool) {
	lines := strings.Split(content, "\n")
	totalLines = len(lines)
	if offset <= 0 && limit <= 0 {
		return content, totalLines, false
	}
	start := offset
	if start < 0 {
		start = 0
	}
	if start > totalLines {
		start = totalLines
	}
	end := totalLines
	if limit > 0 && start+limit < end {
		end = start + limit
	}
	return strings.Join(lines[start:end], "\n"), totalLines, start > 0 || end < totalLines
}

func isVaultNoteRelPath(rel string) bool {
	low := strings.ToLower(strings.TrimSpace(rel))
	return strings.HasSuffix(low, ".md")
}

func normalizeVaultNoteRel(rel string) string {
	if isVaultNoteRelPath(rel) {
		return rel
	}
	if filepath.Ext(rel) == "" {
		return rel + ".md"
	}
	return rel
}

func scanVaultNotesOnDisk(vaultRoot string) []VaultFileEntry {
	if strings.TrimSpace(vaultRoot) == "" {
		return nil
	}
	var out []VaultFileEntry
	_ = filepath.WalkDir(vaultRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == vaultRoot {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if name == vault.SystemDirName || name == vault.AssetsDirName || name == vault.TemplatesDirName || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") || !isVaultNoteRelPath(name) {
			return nil
		}
		rel, rErr := filepath.Rel(vaultRoot, p)
		if rErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		folder := filepath.ToSlash(filepath.Dir(rel))
		if folder == "." {
			folder = ""
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		title := stem
		dateYMD := ""
		if raw, err := os.ReadFile(p); err == nil {
			fm, _, _ := asterdoc.ScanFrontmatter(string(raw))
			if t := strings.TrimSpace(fm.Title); t != "" {
				title = t
			} else if t := strings.TrimSpace(asterdoc.ExtractTitle(string(raw))); t != "" {
				title = t
			}
			dateYMD = asterdoc.NormalizeDateYMD(fm.ScheduledDate)
		}
		out = append(out, VaultFileEntry{
			RelPath: rel,
			Title:   title,
			Folder:  folder,
			Date:    dateYMD,
		})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out
}

func (v *vaultAdapter) Read(_ context.Context, u host.ParsedURI) (any, error) {
	// Single file or asset read (supports optional offset/limit line slicing and .md notes).
	if u.Selector == host.SelectorSingle && u.ID != "" && u.LegacyAlias == "" {
		rel, err := sanitizeVaultRel(firstNonEmptyStr(u.Path, u.ID))
		if err != nil {
			return nil, err
		}
		abs := filepath.Join(v.a.p.vaultRoot(), filepath.FromSlash(rel))
		raw, err := os.ReadFile(abs)
		if err != nil && filepath.Ext(rel) == "" {
			candRel := rel + ".md"
			candAbs := filepath.Join(v.a.p.vaultRoot(), filepath.FromSlash(candRel))
			if b, rErr := os.ReadFile(candAbs); rErr == nil {
				rel = candRel
				raw = b
				err = nil
			}
		}
		if err != nil {
			return nil, fmt.Errorf("[NOT_FOUND] vault file %q: %w", rel, err)
		}
		content := string(raw)
		lineOffset := u.Offset
		lineLimit := 0
		if u.LimitExplicit && u.Limit > 0 {
			lineLimit = u.Limit
		}
		sliced, totalLines, slicedFlag := sliceTextLines(content, lineOffset, lineLimit)
		resp := map[string]any{
			"engine":      "asterlab-live",
			"rel_path":    rel,
			"total_lines": totalLines,
			"size_bytes":  len(raw),
			"content":     sliced,
		}
		if slicedFlag {
			resp["offset"] = lineOffset
			resp["limit"] = lineLimit
			resp["truncated"] = true
		}
		return resp, nil
	}

	// Vault assets listing: vault://assets[?ext=csv&q=wound&limit=30&offset=0]
	if u.Collection == "assets" {
		allAssets := listVaultAssets(v.a.p.vaultRoot())
		var filtered []vaultAssetEntry
		for _, a := range allAssets {
			if q := strings.ToLower(strings.TrimSpace(u.Query)); q != "" {
				hay := strings.ToLower(a.RelPath + " " + a.Name + " " + a.Ext)
				if !strings.Contains(hay, q) {
					continue
				}
			}
			if expr, ok := u.Filters["ext"]; ok && !host.MatchStringFilter(a.Ext, expr) {
				continue
			}
			filtered = append(filtered, a)
		}
		if u.CountOnly {
			return map[string]any{"engine": "asterlab-live", "total": len(filtered)}, nil
		}
		return map[string]any{
			"engine": "asterlab-live",
			"total":  len(filtered),
			"assets": paginateSlice(filtered, u.Offset, u.Limit),
		}, nil
	}

	var files []VaultFileEntry
	seenRel := map[string]bool{}
	addFile := func(f VaultFileEntry) {
		key := strings.ToLower(filepath.ToSlash(strings.TrimSpace(f.RelPath)))
		if key == "" || seenRel[key] {
			return
		}
		seenRel[key] = true
		files = append(files, f)
	}
	if v.a.p.VaultFiles != nil {
		for _, f := range v.a.p.VaultFiles() {
			addFile(f)
		}
	} else if vl, err := vault.Open(v.a.p.vaultRoot()); err == nil {
		if _, entries, err := vl.ScanTree(); err == nil {
			for _, f := range entries {
				if f.IsTemplate || f.IsAsset {
					continue
				}
				addFile(VaultFileEntry{
					RelPath: f.RelPath,
					Title:   firstNonEmptyStr(f.Title, f.Name),
					Folder:  f.Folder,
					Date:    f.Date,
				})
			}
		}
	}
	// Always merge real `.md` files currently on disk so external files are never missed.
	for _, df := range scanVaultNotesOnDisk(v.a.p.vaultRoot()) {
		addFile(df)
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
	assets := listVaultAssets(v.a.p.vaultRoot())
	if u.CountOnly {
		return map[string]any{
			"engine":       "asterlab-live",
			"total":        len(filtered),
			"assets_count": len(assets),
		}, nil
	}
	out := map[string]any{
		"engine":       "asterlab-live",
		"total":        len(filtered),
		"files":        paginateSlice(filtered, u.Offset, u.Limit),
		"assets_count": len(assets),
	}
	if expr, ok := u.Filters["include_assets"]; ok && host.MatchStringFilter("true", expr) {
		out["assets"] = assets
	}
	return out, nil
}

func (v *vaultAdapter) Prepare(_ context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	payload := cloneMap(params)
	rawRel := firstNonEmptyStr(u.Path, u.ID, strField(params, "rel_path", "path"))
	if action == "vault.import_asset" {
		srcPath := strings.TrimSpace(firstNonEmptyStr(strField(params, "path", "source_path", "file"), u.Path))
		if srcPath == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] vault.import_asset requires params.path")
		}
		payload["_src_path"] = srcPath
		targetName := strings.TrimSpace(firstNonEmptyStr(strField(params, "name", "filename"), filepath.Base(srcPath)))
		summary := fmt.Sprintf("导入数据/附件「%s」至实验库 assets/", targetName)
		diff := fmt.Sprintf("将复制「%s」至实验库 assets/（按 SHA-256 去重归档）", srcPath)
		if linkTo := strings.TrimSpace(strField(params, "link_to", "experiment_rel")); linkTo != "" {
			diff += fmt.Sprintf("\n并在「%s」末尾附加 Markdown 附件链接", linkTo)
		}
		return &host.WorkspaceEditPrepared{
			Action:          action,
			Target:          firstNonEmptyStr(u.Raw, "vault://assets"),
			Summary:         summary,
			DiffPreview:     diff,
			RequireApproval: false,
			Payload:         payload,
		}, nil
	}
	if action != "vault.backup_zip" {
		rel, err := sanitizeVaultRel(rawRel)
		if err != nil {
			return nil, err
		}
		if action == "vault.create" {
			rel = normalizeVaultNoteRel(rel)
			overwrite, _ := boolField(params, "overwrite")
			abs := filepath.Join(v.a.p.vaultRoot(), filepath.FromSlash(rel))
			if _, statErr := os.Stat(abs); statErr == nil && !overwrite {
				return nil, fmt.Errorf("[ALREADY_EXISTS] file %q already exists on disk; read it first or pass overwrite:true", rel)
			}
		}
		payload["_rel_path"] = rel
	}

	rel := strField(payload, "_rel_path")
	summary := fmt.Sprintf("%s %s", action, rel)
	diff := tx.UnifiedDiff("", summary+"\n", firstNonEmptyStr(rel, "vault"))
	requireApproval := false
	switch action {
	case "vault.seal":
		requireApproval = true
		docName := firstNonEmptyStr(filepath.Base(rel), rel)
		signer := firstNonEmptyStr(strField(params, "signer"), "当前实验员")
		stmt := firstNonEmptyStr(strField(params, "statement"), "实验记录完整性封存")
		summary = fmt.Sprintf("防篡改封存实验记录「%s」", docName)
		diff = fmt.Sprintf("将对实验记录「%s」执行加密防篡改封存，封存后无法再修改内容（此操作不可撤销）\n路径：%s\n签署人：%s\n说明：%s",
			docName, rel, signer, stmt)
	case "vault.delete":
		requireApproval = true
		docName := firstNonEmptyStr(filepath.Base(rel), rel)
		summary = fmt.Sprintf("删除实验记录「%s」至回收站", docName)
		diff = fmt.Sprintf("将把实验记录「%s」移入实验库回收站（后续可在回收站中恢复）\n路径：%s", docName, rel)
	}
	return &host.WorkspaceEditPrepared{
		Action:          action,
		Target:          u.Raw,
		Summary:         summary,
		DiffPreview:     diff,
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
		rel = normalizeVaultNoteRel(rel)
		abs := filepath.Join(root, filepath.FromSlash(rel))
		overwrite, _ := boolField(params, "overwrite")
		if _, statErr := os.Stat(abs); statErr == nil && !overwrite {
			return nil, fmt.Errorf("[ALREADY_EXISTS] file %q already exists on disk; read it first or pass overwrite:true", rel)
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, err
		}
		content, _ := params["content"].(string)
		if strings.TrimSpace(content) == "" {
			stem := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
			title := firstNonEmptyStr(strField(params, "title"), stem)
			date := firstNonEmptyStr(strField(params, "date"), time.Now().Format("2006-01-02"))
			content = fmt.Sprintf("---\nid: %s\ntitle: %q\ndate: %s\nstage: planned\n---\n\n# %s\n", vault.NewExperimentDocID(), title, date, title)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			return nil, err
		}
		v.a.notifyWorkspaceMutated("vault", rel)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     "Created " + rel,
			AffectedIDs: []string{rel},
			Data:        map[string]any{"rel_path": rel},
		}, nil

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
		if !strings.HasSuffix(strings.ToLower(tplName), ".md") {
			tplName += ".md"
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

	case "vault.import_asset":
		srcPath := strings.TrimSpace(firstNonEmptyStr(strField(params, "_src_path"), strField(params, "path", "source_path", "file")))
		if srcPath == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] vault.import_asset requires path")
		}
		absSrc := srcPath
		if strings.HasPrefix(strings.ToLower(srcPath), "vault://") {
			relSrc, rErr := sanitizeVaultRel(strings.TrimPrefix(strings.TrimPrefix(srcPath, "vault://file/"), "vault://"))
			if rErr != nil {
				return nil, rErr
			}
			absSrc = filepath.Join(root, filepath.FromSlash(relSrc))
		} else if !filepath.IsAbs(srcPath) {
			candVault := filepath.Join(root, filepath.FromSlash(srcPath))
			if _, statErr := os.Stat(candVault); statErr == nil {
				absSrc = candVault
			} else {
				absSrc, _ = filepath.Abs(srcPath)
			}
		}
		raw, err := os.ReadFile(absSrc)
		if err != nil {
			return nil, fmt.Errorf("[NOT_FOUND] read source asset %q: %w", srcPath, err)
		}
		vl, err := vault.Open(root)
		if err != nil {
			return nil, fmt.Errorf("[INTERNAL] open vault %q: %w", root, err)
		}
		targetName := strings.TrimSpace(firstNonEmptyStr(strField(params, "name", "filename"), filepath.Base(absSrc)))
		assetRef, err := vl.ImportAssetBytes(raw, targetName)
		if err != nil {
			return nil, fmt.Errorf("[INTERNAL] import asset %q: %w", targetName, err)
		}
		assetRel := strings.TrimPrefix(filepath.ToSlash(assetRef), "./")
		sum := sha256.Sum256(raw)
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(assetRel)), ".")
		data := map[string]any{
			"rel_path":   assetRel,
			"asset_ref":  assetRef,
			"uri":        "vault://file/" + assetRel,
			"name":       filepath.Base(assetRel),
			"ext":        ext,
			"size_bytes": len(raw),
			"sha256":     hex.EncodeToString(sum[:]),
		}
		if ext == "csv" || ext == "tsv" {
			cr := csv.NewReader(strings.NewReader(string(raw)))
			if ext == "tsv" {
				cr.Comma = '\t'
			}
			cr.FieldsPerRecord = -1
			if recs, cErr := cr.ReadAll(); cErr == nil && len(recs) > 0 {
				data["columns"] = recs[0]
				data["data_rows"] = len(recs) - 1
			}
		}
		affected := []string{assetRel}
		if linkTo := strings.TrimSpace(strField(params, "link_to", "experiment_rel")); linkTo != "" {
			linkRel, lErr := sanitizeVaultRel(linkTo)
			if lErr != nil {
				return nil, lErr
			}
			linkAbs := filepath.Join(root, filepath.FromSlash(linkRel))
			docRaw, rErr := os.ReadFile(linkAbs)
			if rErr != nil {
				return nil, fmt.Errorf("[NOT_FOUND] link_to document %q: %w", linkRel, rErr)
			}
			docText := string(docRaw)
			if !strings.Contains(docText, assetRef) && !strings.Contains(docText, assetRel) {
				linkLine := fmt.Sprintf("- 数据附件：[%s](%s)", filepath.Base(assetRel), assetRef)
				if note := strings.TrimSpace(strField(params, "note")); note != "" {
					linkLine += " — " + note
				}
				next := strings.TrimRight(docText, "\n") + "\n\n" + linkLine + "\n"
				if wErr := asterdoc.WriteFileAtomic(linkAbs, []byte(next)); wErr != nil {
					return nil, wErr
				}
				data["linked_to"] = linkRel
				affected = append(affected, linkRel)
			} else {
				data["linked_to"] = linkRel
			}
		}
		v.a.notifyWorkspaceMutated("vault", assetRel)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      "vault://file/" + assetRel,
			Summary:     fmt.Sprintf("已导入附件至 %s", assetRef),
			AffectedIDs: affected,
			Data:        data,
		}, nil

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
	var vivSel, pantrySel, galSel []string
	if u.a.p.Bridge != nil {
		vivSel = u.a.p.Bridge.SelectedVivariumCageIDs()
		pantrySel = u.a.p.Bridge.SelectedPantryIDs()
		galSel = u.a.p.Bridge.SelectedGalleryIDs()
	} else {
		vivSel = u.a.headlessSelectedVivariumIDs()
		pantrySel = u.a.headlessSelectedPantryIDs()
	}
	if len(galSel) == 0 {
		galSel = u.a.headlessSelectedGalleryIDs()
	}
	selText := ""
	if u.a.p.ActiveSelection != nil {
		selText = u.a.p.ActiveSelection()
	}
	return map[string]any{
		"engine":                "asterlab-live",
		"doc_path":              u.a.p.path(),
		"mode_lab":              u.a.modeLab(),
		"dirty":                 u.a.hasUnsavedDraft(),
		"active_selection":      selText,
		"selected_vivarium_ids": vivSel,
		"selected_pantry_ids":   pantrySel,
		"selected_gallery_ids":  galSel,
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
			if u.a.p.Bridge != nil {
				if gs, ok := u.a.p.Bridge.(GallerySelectionBridge); ok {
					if err := gs.SelectGalleryIDs(ids, mode == "add"); err != nil {
						return nil, err
					}
				} else {
					u.a.setHeadlessSelectedGalleryIDs(ids, mode == "add")
				}
			} else {
				u.a.setHeadlessSelectedGalleryIDs(ids, mode == "add")
			}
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
		mode := strings.ToLower(strings.TrimSpace(strField(params, "mode")))
		if mode == "" {
			lowURI := strings.ToLower(strings.TrimSpace(targetURI))
			switch {
			case strings.HasPrefix(lowURI, "ui://mode/"):
				mode = strings.Trim(strings.TrimPrefix(lowURI, "ui://mode/"), "/")
			case strings.HasPrefix(lowURI, "app://mode/"):
				mode = strings.Trim(strings.TrimPrefix(lowURI, "app://mode/"), "/")
			}
		}
		if mode == "" {
			mode = "design"
		}
		var nextModeLab bool
		switch mode {
		case "run", "lab":
			nextModeLab = true
		case "design", "edit", "review", "source":
			nextModeLab = false
		default:
			return nil, fmt.Errorf("[INVALID_ARGS] unsupported ui mode %q (expected design, edit, run, lab, review, or source)", mode)
		}
		if u.a.p.OnAppAction != nil {
			if err := u.a.p.OnAppAction("mode", mode, params); err != nil {
				return nil, err
			}
		}
		// Immediately update authoritative ModeLab state so both headless/CLI servers
		// (where OnAppAction == nil) and live GUI sessions (where OnAppAction posts
		// asynchronously to the UI thread) observe mode_lab on the very next read/edit.
		if u.a.bus != nil {
			u.a.bus.SetModeLab(nextModeLab)
		} else {
			u.a.setModeLabOverride(nextModeLab)
		}
		return &host.WorkspaceEditResult{
			OK:      true,
			Action:  prepared.Action,
			Target:  prepared.Target,
			Summary: "Switched mode to " + mode,
			Data:    map[string]any{"mode": mode, "mode_lab": u.a.modeLab()},
		}, nil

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
		return nil, fmt.Errorf("[INVALID_ARGS] unsupported config key %q | hint: valid keys are %s", key, allowedCfgKeysHint)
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

const allowedCfgKeysHint = "default_project_dir, hide_assets_in_tree, assets_collapsed, theme_source, theme_preset, liquid_glass, text_scale, density, reduce_motion, default_open_mode, default_plate_format, default_excess_pct, auto_archive_assets, template_folder, mobile_pull_action, mobile_auto_hide_dock, mobile_edit_toolbar"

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
		switch v {
		case "paper", "warm", "amber", "zinc", "darkroom":
			vl.Config.ThemePreset = v
		case "aurora", "obsidian":
			vl.Config.ThemePreset = "paper"
		default:
			return fmt.Errorf("[INVALID_ARGS] theme_preset must be paper|warm|amber|zinc|darkroom")
		}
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
		if v != "compact" && v != "default" && v != "comfortable" {
			return fmt.Errorf("[INVALID_ARGS] density must be compact|default|comfortable")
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
