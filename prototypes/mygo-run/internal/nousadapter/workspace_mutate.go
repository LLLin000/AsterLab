package nousadapter

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

// Compile-time check: adapter satisfies symmetric WorkspaceMutateHost.
var _ host.WorkspaceMutateHost = (*adapter)(nil)

// workspaceEditPayload is the flexible JSON request shape accepted by
// edit(uri, ...) for workspace/UI schemes (pantry, vivarium, calendar, timer,
// run, krt, gallery, app, cfg). Callers may place fields either inside "props"
// or at the top level.
type workspaceEditPayload struct {
	Action string         `json:"action"`
	URI    string         `json:"uri"`
	Props  map[string]any `json:"props"`
}

func decodeWorkspacePayload(argsJSON string) (workspaceEditPayload, map[string]any, error) {
	var top map[string]any
	if err := json.Unmarshal([]byte(argsJSON), &top); err != nil {
		return workspaceEditPayload{}, nil, fmt.Errorf("[INVALID_ARGS] malformed JSON arguments: %w", err)
	}
	var p workspaceEditPayload
	_ = json.Unmarshal([]byte(argsJSON), &p)
	merged := make(map[string]any, len(top))
	for k, v := range top {
		if k == "uri" || k == "action" || k == "props" || k == "expected_hash" || k == "idempotency_key" {
			continue
		}
		merged[k] = v
	}
	for k, v := range p.Props {
		merged[k] = v
	}
	return p, merged, nil
}

func strField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func floatField(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch x := v.(type) {
			case float64:
				return x, true
			case int:
				return float64(x), true
			case json.Number:
				if f, err := x.Float64(); err == nil {
					return f, true
				}
			}
		}
	}
	return 0, false
}

func boolField(m map[string]any, keys ...string) (bool, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if b, ok := v.(bool); ok {
				return b, true
			}
		}
	}
	return false, false
}

func (a *adapter) PrepareWorkspaceEdit(uri, argsJSON string) (diffPreview string, autoApprove bool, err error) {
	u, err := url.Parse(strings.TrimSpace(uri))
	if err != nil {
		return "", false, fmt.Errorf("[INVALID_ARGS] invalid workspace URI %q: %w", uri, err)
	}
	scheme := strings.ToLower(u.Scheme)
	hostPart := strings.ToLower(u.Host)
	pathPart := strings.Trim(strings.TrimPrefix(u.Path, "/"), "/")
	payload, fields, err := decodeWorkspacePayload(argsJSON)
	if err != nil {
		return "", false, err
	}

	switch scheme {
	case "pantry":
		rec, oldJSON, err := a.buildPantryMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", false, err
		}
		newJSON, _ := json.MarshalIndent(rec, "", "  ")
		return tx.UnifiedDiff(oldJSON, string(newJSON)+"\n", ".asterlab/pantry.jsonl"), false, nil

	case "vivarium":
		rec, oldJSON, err := a.buildVivariumMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", false, err
		}
		newJSON, _ := json.MarshalIndent(rec, "", "  ")
		return tx.UnifiedDiff(oldJSON, string(newJSON)+"\n", ".asterlab/pantry.jsonl"), false, nil

	case "calendar":
		rec, oldJSON, err := a.buildCalendarMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", false, err
		}
		newJSON, _ := json.MarshalIndent(rec, "", "  ")
		return tx.UnifiedDiff(oldJSON, string(newJSON)+"\n", ".asterlab/calendar-notes.jsonl"), false, nil

	case "timer":
		act, id, sec, title, err := parseTimerMutation(hostPart, pathPart, payload.Action, fields)
		if err != nil {
			return "", false, err
		}
		return fmt.Sprintf("timer %s (%s): %s [%ds]", act, id, title, sec), true, nil

	case "run":
		ops, err := a.buildRunOps(hostPart, pathPart, payload.Action, fields)
		if err != nil {
			return "", false, err
		}
		diff, err := a.PreviewEdit("", ops)
		if err != nil {
			return "", false, err
		}
		return diff, false, nil

	case "krt":
		rec, oldJSON, err := a.buildKRTMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", false, err
		}
		newJSON, _ := json.MarshalIndent(rec, "", "  ")
		return tx.UnifiedDiff(oldJSON, string(newJSON)+"\n", ".asterlab/krt.jsonl"), false, nil

	case "gallery":
		relPath, entry, oldJSON, err := a.buildGalleryMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", false, err
		}
		newJSON, _ := json.MarshalIndent(entry, "", "  ")
		return tx.UnifiedDiff(oldJSON, string(newJSON)+"\n", ".asterlab/gallery-meta.json ("+relPath+")"), false, nil

	case "app":
		act, target, err := parseAppMutation(hostPart, pathPart, payload.Action, fields)
		if err != nil {
			return "", false, err
		}
		return fmt.Sprintf("app.%s -> %s", act, target), true, nil

	case "cfg":
		key, val, oldJSON, err := a.buildCfgMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", false, err
		}
		newJSON, _ := json.MarshalIndent(map[string]any{key: val}, "", "  ")
		return tx.UnifiedDiff(oldJSON, string(newJSON)+"\n", ".asterlab/vault-prefs.json"), false, nil

	default:
		return "", false, fmt.Errorf("[UNSUPPORTED_SCHEME] workspace edit is not supported for scheme %q", scheme)
	}
}

func (a *adapter) CommitWorkspaceEdit(uri, argsJSON string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(uri))
	if err != nil {
		return "", fmt.Errorf("[INVALID_ARGS] invalid workspace URI %q: %w", uri, err)
	}
	scheme := strings.ToLower(u.Scheme)
	hostPart := strings.ToLower(u.Host)
	pathPart := strings.Trim(strings.TrimPrefix(u.Path, "/"), "/")
	payload, fields, err := decodeWorkspacePayload(argsJSON)
	if err != nil {
		return "", err
	}

	switch scheme {
	case "pantry":
		rec, _, err := a.buildPantryMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", err
		}
		if err := appendJSONLRecord(filepath.Join(a.p.vaultRoot(), ".asterlab", "pantry.jsonl"), rec); err != nil {
			return "", err
		}
		id, _ := rec["id"].(string)
		a.notifyWorkspaceMutated("pantry", id)
		return marshalJSON(map[string]any{"ok": true, "scheme": "pantry", "id": id, "record": rec})

	case "vivarium":
		rec, _, err := a.buildVivariumMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", err
		}
		if err := appendJSONLRecord(filepath.Join(a.p.vaultRoot(), ".asterlab", "pantry.jsonl"), rec); err != nil {
			return "", err
		}
		id, _ := rec["id"].(string)
		a.notifyWorkspaceMutated("vivarium", id)
		return marshalJSON(map[string]any{"ok": true, "scheme": "vivarium", "id": id, "record": rec})

	case "calendar":
		rec, _, err := a.buildCalendarMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", err
		}
		if err := appendJSONLRecord(filepath.Join(a.p.vaultRoot(), ".asterlab", "calendar-notes.jsonl"), rec); err != nil {
			return "", err
		}
		id, _ := rec["id"].(string)
		a.notifyWorkspaceMutated("calendar", id)
		return marshalJSON(map[string]any{"ok": true, "scheme": "calendar", "id": id, "event": rec})

	case "timer":
		act, id, sec, title, err := parseTimerMutation(hostPart, pathPart, payload.Action, fields)
		if err != nil {
			return "", err
		}
		if a.p.OnTimerAction != nil {
			if err := a.p.OnTimerAction(act, id, sec, title); err != nil {
				return "", err
			}
		} else {
			// Headless fallback persistence.
			state := map[string]any{
				"id":         id,
				"action":     act,
				"title":      title,
				"seconds":    sec,
				"updated_at": time.Now().UTC().Format(time.RFC3339),
			}
			if err := writeAtomicJSON(filepath.Join(a.p.vaultRoot(), ".asterlab", "bench-timer.json"), state); err != nil {
				return "", err
			}
		}
		a.notifyWorkspaceMutated("timer", id)
		return marshalJSON(map[string]any{"ok": true, "scheme": "timer", "action": act, "id": id, "seconds": sec, "title": title})

	case "run":
		ops, err := a.buildRunOps(hostPart, pathPart, payload.Action, fields)
		if err != nil {
			return "", err
		}
		idemKey := fmt.Sprintf("run-%d", time.Now().UnixNano())
		res, err := a.CommitEdit(a.DiskHash(), idemKey, ops)
		if err != nil {
			return "", err
		}
		a.notifyWorkspaceMutated("run", pathPart)
		return marshalJSON(map[string]any{"ok": true, "scheme": "run", "commit": res})

	case "krt":
		rec, _, err := a.buildKRTMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", err
		}
		if err := appendJSONLRecord(filepath.Join(a.p.vaultRoot(), ".asterlab", "krt.jsonl"), rec); err != nil {
			return "", err
		}
		id, _ := rec["id"].(string)
		a.notifyWorkspaceMutated("krt", id)
		return marshalJSON(map[string]any{"ok": true, "scheme": "krt", "id": id, "entry": rec})

	case "gallery":
		relPath, entry, _, err := a.buildGalleryMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", err
		}
		metaPath := filepath.Join(a.p.vaultRoot(), ".asterlab", "gallery-meta.json")
		all := loadJSONMap(metaPath)
		all[relPath] = entry
		if err := writeAtomicJSON(metaPath, all); err != nil {
			return "", err
		}
		a.notifyWorkspaceMutated("gallery", relPath)
		return marshalJSON(map[string]any{"ok": true, "scheme": "gallery", "rel_path": relPath, "meta": entry})

	case "app":
		act, target, err := parseAppMutation(hostPart, pathPart, payload.Action, fields)
		if err != nil {
			return "", err
		}
		if a.p.OnAppAction != nil {
			if err := a.p.OnAppAction(act, target, fields); err != nil {
				return "", err
			}
		}
		return marshalJSON(map[string]any{"ok": true, "scheme": "app", "action": act, "target": target})

	case "cfg":
		key, val, _, err := a.buildCfgMutation(hostPart, pathPart, fields)
		if err != nil {
			return "", err
		}
		prefsPath := filepath.Join(a.p.vaultRoot(), ".asterlab", "vault-prefs.json")
		all := loadJSONMap(prefsPath)
		all[key] = val
		if err := writeAtomicJSON(prefsPath, all); err != nil {
			return "", err
		}
		a.notifyWorkspaceMutated("cfg", key)
		return marshalJSON(map[string]any{"ok": true, "scheme": "cfg", "key": key, "value": val})

	default:
		return "", fmt.Errorf("[UNSUPPORTED_SCHEME] workspace edit is not supported for scheme %q", scheme)
	}
}

func (a *adapter) notifyWorkspaceMutated(scheme, id string) {
	if a.p.OnWorkspaceMutated != nil {
		a.p.OnWorkspaceMutated(scheme, id)
	}
}

// --- Per-scheme builders & validators ---

func (a *adapter) buildPantryMutation(hostPart, pathPart string, fields map[string]any) (map[string]any, string, error) {
	recType := "reagent"
	if hostPart == "box" || hostPart == "boxes" || strings.EqualFold(strField(fields, "type"), "box") {
		recType = "box"
	}
	id := resolveRecordID(hostPart, pathPart, fields, "reagent")
	if id == "" {
		name := strField(fields, "name")
		if name == "" {
			return nil, "", fmt.Errorf("[INVALID_ARGS] pantry edit requires id or name")
		}
		id = slugID(recType, name)
	}
	existing := findLatestJSONLRecord(filepath.Join(a.p.vaultRoot(), ".asterlab", "pantry.jsonl"), recType, id)
	oldJSON := ""
	if existing != nil {
		b, _ := json.MarshalIndent(existing, "", "  ")
		oldJSON = string(b) + "\n"
	}
	rec := mergeMaps(existing, fields)
	rec["type"] = recType
	rec["id"] = id
	if strField(rec, "name") == "" {
		rec["name"] = id
	}
	rec["updated_at"] = time.Now().UTC().Format(time.RFC3339)
	return rec, oldJSON, nil
}

func (a *adapter) buildVivariumMutation(hostPart, pathPart string, fields map[string]any) (map[string]any, string, error) {
	id := resolveRecordID(hostPart, pathPart, fields, "cage")
	if id == "" {
		name := strField(fields, "name", "cage_code", "strain")
		if name == "" {
			return nil, "", fmt.Errorf("[INVALID_ARGS] vivarium edit requires id, cage_code, or name")
		}
		id = slugID("viv", name)
	}
	existing := findLatestJSONLRecord(filepath.Join(a.p.vaultRoot(), ".asterlab", "pantry.jsonl"), "vivarium", id)
	oldJSON := ""
	if existing != nil {
		b, _ := json.MarshalIndent(existing, "", "  ")
		oldJSON = string(b) + "\n"
	}
	rec := mergeMaps(existing, fields)
	rec["type"] = "vivarium"
	rec["id"] = id
	if strField(rec, "name") == "" {
		rec["name"] = strField(rec, "cage_code", "strain")
		if rec["name"] == "" {
			rec["name"] = id
		}
	}
	rec["updated_at"] = time.Now().UTC().Format(time.RFC3339)
	return rec, oldJSON, nil
}

func (a *adapter) buildCalendarMutation(hostPart, pathPart string, fields map[string]any) (map[string]any, string, error) {
	id := resolveRecordID(hostPart, pathPart, fields, "event")
	if id == "" {
		title := strField(fields, "title")
		if title == "" {
			return nil, "", fmt.Errorf("[INVALID_ARGS] calendar edit requires id or title")
		}
		id = slugID("cal", title)
	}
	calPath := filepath.Join(a.p.vaultRoot(), ".asterlab", "calendar-notes.jsonl")
	existing := findLatestJSONLRecord(calPath, "", id)
	oldJSON := ""
	if existing != nil {
		b, _ := json.MarshalIndent(existing, "", "  ")
		oldJSON = string(b) + "\n"
	}
	rec := mergeMaps(existing, fields)
	rec["id"] = id
	if hostPart == "done" {
		rec["done"] = true
	}
	if strField(rec, "date_ymd") == "" {
		rec["date_ymd"] = time.Now().Format("2006-01-02")
	}
	if strField(rec, "title") == "" {
		return nil, "", fmt.Errorf("[INVALID_ARGS] calendar event requires title")
	}
	if strField(rec, "domain") == "" {
		rec["domain"] = "lab"
	}
	if strField(rec, "kind") == "" {
		rec["kind"] = "note"
	}
	rec["updated_at"] = time.Now().UTC().Format(time.RFC3339)
	return rec, oldJSON, nil
}

func parseTimerMutation(hostPart, pathPart, action string, fields map[string]any) (act, id string, sec int, title string, err error) {
	act = strings.ToLower(strings.TrimSpace(action))
	if act == "" {
		switch hostPart {
		case "start", "pause", "resume", "reset", "stop":
			act = hostPart
		default:
			act = strings.ToLower(strField(fields, "command", "state"))
		}
	}
	if act == "" {
		act = "start"
	}
	switch act {
	case "start", "pause", "resume", "reset", "stop":
	default:
		return "", "", 0, "", fmt.Errorf("[INVALID_ARGS] unsupported timer action %q (use start|pause|resume|reset|stop)", act)
	}
	id = pathPart
	if id == "" && hostPart != "" && hostPart != act {
		id = hostPart
	}
	if id == "" {
		id = strField(fields, "id")
	}
	if id == "" {
		id = "bench-timer"
	}
	if sVal, ok := floatField(fields, "seconds", "duration_sec"); ok && sVal > 0 {
		sec = int(sVal)
	} else if mVal, ok := floatField(fields, "minutes", "duration_min"); ok && mVal > 0 {
		sec = int(mVal * 60)
	}
	title = strField(fields, "title", "label")
	if title == "" {
		title = "Bench Countdown"
	}
	return act, id, sec, title, nil
}

func (a *adapter) buildRunOps(hostPart, pathPart, action string, fields map[string]any) ([]tx.EditOp, error) {
	cmd := strings.ToLower(strings.TrimSpace(action))
	if cmd == "" {
		cmd = hostPart
	}
	switch cmd {
	case "check", "lab.check":
		target := pathPart
		if target == "" {
			target = strField(fields, "target_block_id", "item_id", "step_id")
		}
		if target == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] run://check requires target_block_id or path")
		}
		checked, _ := boolField(fields, "checked", "done")
		args := map[string]any{"checked": checked}
		for k, v := range fields {
			args[k] = v
		}
		return []tx.EditOp{{CommandID: "lab.check", TargetBlockID: target, Args: args}}, nil

	case "actual", "param_actual", "lab.param_actual":
		target := pathPart
		if target == "" {
			target = strField(fields, "target_block_id", "module_id")
		}
		if target == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] run://actual requires target_block_id or path")
		}
		return []tx.EditOp{{CommandID: "lab.param_actual", TargetBlockID: target, Args: fields}}, nil

	case "plate_exclude", "lab.plate_exclude":
		target := pathPart
		if target == "" {
			target = strField(fields, "target_block_id", "plate_id")
		}
		if target == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] run://plate_exclude requires plate_id/target_block_id")
		}
		return []tx.EditOp{{CommandID: "lab.plate_exclude", TargetBlockID: target, Args: fields}}, nil

	case "note", "append_note", "doc.append_note":
		note := strField(fields, "note", "text", "content")
		if note == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] run://note requires note/text")
		}
		return []tx.EditOp{{CommandID: "doc.append_note", Args: map[string]any{"note": note}}}, nil

	default:
		return nil, fmt.Errorf("[INVALID_ARGS] unsupported run:// action %q (use check|actual|plate_exclude|note)", cmd)
	}
}

func (a *adapter) buildKRTMutation(hostPart, pathPart string, fields map[string]any) (map[string]any, string, error) {
	id := resolveRecordID(hostPart, pathPart, fields, "entry")
	if id == "" {
		name := strField(fields, "name", "reagent", "identifier")
		if name == "" {
			return nil, "", fmt.Errorf("[INVALID_ARGS] krt edit requires id, name, or identifier")
		}
		id = slugID("krt", name)
	}
	krtPath := filepath.Join(a.p.vaultRoot(), ".asterlab", "krt.jsonl")
	existing := findLatestJSONLRecord(krtPath, "", id)
	oldJSON := ""
	if existing != nil {
		b, _ := json.MarshalIndent(existing, "", "  ")
		oldJSON = string(b) + "\n"
	}
	rec := mergeMaps(existing, fields)
	rec["id"] = id
	if strField(rec, "reagent_type", "category") == "" {
		rec["reagent_type"] = "Reagent"
	}
	if strField(rec, "name") == "" {
		rec["name"] = id
	}
	rec["updated_at"] = time.Now().UTC().Format(time.RFC3339)
	return rec, oldJSON, nil
}

func (a *adapter) buildGalleryMutation(hostPart, pathPart string, fields map[string]any) (string, map[string]any, string, error) {
	relPath := pathPart
	if relPath == "" {
		relPath = strField(fields, "rel_path", "path", "file")
	}
	relPath = filepath.ToSlash(filepath.Clean(strings.TrimSpace(relPath)))
	if relPath == "" || relPath == "." || strings.HasPrefix(relPath, "..") || filepath.IsAbs(relPath) {
		return "", nil, "", fmt.Errorf("[INVALID_ARGS] gallery edit requires a safe vault-relative image path")
	}
	metaPath := filepath.Join(a.p.vaultRoot(), ".asterlab", "gallery-meta.json")
	all := loadJSONMap(metaPath)
	var existing map[string]any
	oldJSON := ""
	if prev, ok := all[relPath].(map[string]any); ok {
		existing = prev
		b, _ := json.MarshalIndent(prev, "", "  ")
		oldJSON = string(b) + "\n"
	}
	entry := mergeMaps(existing, fields)
	entry["rel_path"] = relPath
	entry["updated_at"] = time.Now().UTC().Format(time.RFC3339)
	return relPath, entry, oldJSON, nil
}

func parseAppMutation(hostPart, pathPart, action string, fields map[string]any) (act, target string, err error) {
	act = strings.ToLower(strings.TrimSpace(action))
	if act == "" {
		act = hostPart
	}
	target = pathPart
	if target == "" {
		target = strField(fields, "target", "page", "file", "block_id", "tab")
	}
	switch act {
	case "navigate", "open", "focus", "open_file", "export", "mode":
		if target == "" {
			return "", "", fmt.Errorf("[INVALID_ARGS] app://%s requires a target (e.g. calendar, gallery, pantry, krt, or relpath)", act)
		}
		return act, target, nil
	default:
		return "", "", fmt.Errorf("[INVALID_ARGS] unsupported app:// action %q (use navigate|open|focus|open_file|export|mode)", act)
	}
}

func (a *adapter) buildCfgMutation(hostPart, pathPart string, fields map[string]any) (string, any, string, error) {
	key := pathPart
	if key == "" && hostPart != "" && hostPart != "set" && hostPart != "prefs" {
		key = hostPart
	}
	if key == "" {
		key = strField(fields, "key")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", nil, "", fmt.Errorf("[INVALID_ARGS] cfg edit requires a preference key")
	}
	low := strings.ToLower(key)
	for _, blocked := range []string{"api_key", "apikey", "secret", "token", "password", "credential"} {
		if strings.Contains(low, blocked) {
			return "", nil, "", fmt.Errorf("[SECURITY_BLOCKED] cfg:// cannot read or write secret key %q", key)
		}
	}
	val, ok := fields["value"]
	if !ok {
		return "", nil, "", fmt.Errorf("[INVALID_ARGS] cfg edit requires a value field")
	}
	prefsPath := filepath.Join(a.p.vaultRoot(), ".asterlab", "vault-prefs.json")
	all := loadJSONMap(prefsPath)
	oldJSON := ""
	if prev, exists := all[key]; exists {
		b, _ := json.MarshalIndent(map[string]any{key: prev}, "", "  ")
		oldJSON = string(b) + "\n"
	}
	return key, val, oldJSON, nil
}

// --- Symmetric read helpers for new P1 schemes (krt://, gallery://, cfg://, calendar-notes) ---

func (a *adapter) readExtraWorkspaceSchemes(scheme, hostPart, pathPart, qLower string, offset, limit int) (string, bool, error) {
	switch scheme {
	case "krt":
		items := loadAllLatestJSONL(filepath.Join(a.p.vaultRoot(), ".asterlab", "krt.jsonl"))
		filtered := filterMapRecords(items, qLower)
		out, err := marshalJSON(map[string]any{
			"engine":  "asterlab-live",
			"total":   len(filtered),
			"entries": sliceAny(filtered, offset, limit),
		})
		return out, true, err

	case "gallery":
		metaPath := filepath.Join(a.p.vaultRoot(), ".asterlab", "gallery-meta.json")
		all := loadJSONMap(metaPath)
		keys := make([]string, 0, len(all))
		for k := range all {
			if qLower == "" || strings.Contains(strings.ToLower(k), qLower) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		items := make([]any, 0, len(keys))
		for _, k := range keys {
			items = append(items, all[k])
		}
		out, err := marshalJSON(map[string]any{
			"engine": "asterlab-live",
			"total":  len(items),
			"items":  sliceAny(items, offset, limit),
		})
		return out, true, err

	case "cfg":
		prefsPath := filepath.Join(a.p.vaultRoot(), ".asterlab", "vault-prefs.json")
		all := loadJSONMap(prefsPath)
		safe := make(map[string]any, len(all))
		for k, v := range all {
			low := strings.ToLower(k)
			if strings.Contains(low, "key") || strings.Contains(low, "secret") || strings.Contains(low, "token") {
				continue
			}
			safe[k] = v
		}
		if key := pathPart; key != "" {
			out, err := marshalJSON(map[string]any{"key": key, "value": safe[key]})
			return out, true, err
		}
		out, err := marshalJSON(map[string]any{"engine": "asterlab-live", "prefs": safe})
		return out, true, err

	case "app":
		out, err := marshalJSON(map[string]any{
			"engine":   "asterlab-live",
			"doc_path": a.p.path(),
			"mode_lab": a.p.modeLab(),
			"dirty":    a.hasUnsavedDraft(),
		})
		return out, true, err
	}
	return "", false, nil
}

// --- Atomic JSON/JSONL persistence utilities ---

func resolveRecordID(hostPart, pathPart string, fields map[string]any, defaultHost string) string {
	if id := strField(fields, "id"); id != "" {
		return id
	}
	if pathPart != "" {
		return pathPart
	}
	if hostPart != "" && hostPart != "upsert" && hostPart != "add" && hostPart != "new" && hostPart != defaultHost && hostPart != "item" && hostPart != "box" && hostPart != "boxes" && hostPart != "done" {
		return hostPart
	}
	return ""
}

func slugID(prefix, raw string) string {
	var b strings.Builder
	b.WriteString(prefix)
	b.WriteByte('-')
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteByte('-')
		}
		if b.Len() >= 32 {
			break
		}
	}
	s := strings.TrimRight(b.String(), "-")
	if s == prefix {
		return fmt.Sprintf("%s-%d", prefix, time.Now().Unix()%100000)
	}
	return s
}

func mergeMaps(base, overlay map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(overlay)+4)
	for k, v := range base {
		out[k] = v
	}
	for k, v := range overlay {
		out[k] = v
	}
	return out
}

func findLatestJSONLRecord(path, wantType, id string) map[string]any {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var found map[string]any
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 16*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		if rid, _ := m["id"].(string); rid != id {
			continue
		}
		if wantType != "" {
			if rt, _ := m["type"].(string); !strings.EqualFold(rt, wantType) {
				continue
			}
		}
		found = m
	}
	return found
}

func loadAllLatestJSONL(path string) []map[string]any {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	byID := map[string]map[string]any{}
	var order []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 16*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		id, _ := m["id"].(string)
		if id == "" {
			continue
		}
		if _, ok := byID[id]; !ok {
			order = append(order, id)
		}
		byID[id] = m
	}
	out := make([]map[string]any, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out
}

func filterMapRecords(items []map[string]any, qLower string) []map[string]any {
	if qLower == "" {
		return items
	}
	var out []map[string]any
	for _, it := range items {
		b, _ := json.Marshal(it)
		if strings.Contains(strings.ToLower(string(b)), qLower) {
			out = append(out, it)
		}
	}
	return out
}

func appendJSONLRecord(path string, rec map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

func loadJSONMap(path string) map[string]any {
	b, err := os.ReadFile(path)
	if err != nil {
		return map[string]any{}
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil || m == nil {
		return map[string]any{}
	}
	return m
}

func writeAtomicJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
