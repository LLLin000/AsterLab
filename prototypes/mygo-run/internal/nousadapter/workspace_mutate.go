package nousadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/LLLin000/AsterNous/pkg/host"
)

// workspaceEditPayload is the legacy JSON request shape accepted by
// edit(uri, ...) for workspace/UI schemes. All calls are cleanly translated
// into canonical ActionRequests and routed through WorkspaceBus (ZERO shadow
// files).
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
			case float32:
				return float64(x), true
			case int:
				return float64(x), true
			case int64:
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

func (a *adapter) notifyWorkspaceMutated(scheme, id string) {
	if a.p.OnWorkspaceMutated != nil {
		a.p.OnWorkspaceMutated(scheme, id)
	}
	if a.p.Bridge != nil {
		a.p.Bridge.NotifyDomainMutated(scheme)
	}
}

// legacyEditToActionRequest maps legacy `edit(uri, argsJSON)` calls onto
// canonical WorkspaceBus `host.ActionRequest`s so older callers and tests stay
// 100% compatible while persisting exclusively to real canonical AsterLab stores.
func legacyEditToActionRequest(rawURI, argsJSON string) (host.ActionRequest, error) {
	u, err := url.Parse(strings.TrimSpace(rawURI))
	if err != nil {
		return host.ActionRequest{}, fmt.Errorf("[INVALID_ARGS] invalid workspace URI %q: %w", rawURI, err)
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	hostPart := strings.ToLower(strings.TrimSpace(u.Host))
	pathPart := strings.Trim(strings.TrimPrefix(u.Path, "/"), "/")

	payload, fields, err := decodeWorkspacePayload(argsJSON)
	if err != nil {
		return host.ActionRequest{}, err
	}
	actHint := strings.ToLower(strings.TrimSpace(payload.Action))

	switch scheme {
	case "pantry":
		if hostPart == "box" || hostPart == "boxes" || strings.EqualFold(strField(fields, "type"), "box") {
			target := "pantry://boxes"
			if pathPart != "" {
				target = "pantry://box/" + pathPart
			}
			return host.ActionRequest{Action: "pantry.box_upsert", Target: target, Params: fields}, nil
		}
		target := "pantry://items"
		if pathPart != "" {
			target = "pantry://item/" + pathPart
		} else if hostPart != "" && hostPart != "reagent" && hostPart != "item" && hostPart != "items" && hostPart != "upsert" && hostPart != "add" && hostPart != "new" {
			target = "pantry://item/" + hostPart
		}
		return host.ActionRequest{Action: "pantry.upsert", Target: target, Params: fields}, nil

	case "vivarium":
		target := "vivarium://cages"
		action := "vivarium.create"
		if pathPart != "" {
			target = "vivarium://cage/" + pathPart
			action = "vivarium.update"
		} else if hostPart != "" && hostPart != "cage" && hostPart != "cages" && hostPart != "create" && hostPart != "new" {
			target = "vivarium://cage/" + hostPart
			action = "vivarium.update"
		}
		return host.ActionRequest{Action: action, Target: target, Params: fields}, nil

	case "calendar":
		if hostPart == "done" {
			return host.ActionRequest{Action: "calendar.toggle_done", Target: "calendar://event/" + pathPart, Params: fields}, nil
		}
		target := "calendar://events"
		if pathPart != "" {
			target = "calendar://event/" + pathPart
		}
		return host.ActionRequest{Action: "calendar.create_event", Target: target, Params: fields}, nil

	case "timer":
		verb := actHint
		if verb == "" {
			switch hostPart {
			case "start", "pause", "resume", "reset", "stop", "set":
				verb = hostPart
			default:
				verb = strings.ToLower(strField(fields, "command", "state"))
			}
		}
		if verb == "" {
			verb = "start"
		}
		if verb == "stop" {
			verb = "pause"
		}
		id := firstNonEmptyStr(pathPart, strField(fields, "id"), "bench-timer")
		if hostPart != "" && hostPart != verb && hostPart != "stop" && pathPart == "" {
			id = hostPart
		}
		return host.ActionRequest{
			Action: "timer." + verb,
			Target: "timer://timer/" + id,
			Params: fields,
		}, nil

	case "run":
		verb := actHint
		if verb == "" {
			verb = hostPart
		}
		switch verb {
		case "check", "lab.check":
			if pathPart != "" && strField(fields, "target_block_id") == "" {
				fields["target_block_id"] = pathPart
			}
			return host.ActionRequest{Action: "run.check", Target: "run://current", Params: fields}, nil
		case "actual", "param_actual", "lab.param_actual":
			if pathPart != "" && strField(fields, "target_block_id") == "" {
				fields["target_block_id"] = pathPart
			}
			return host.ActionRequest{Action: "run.actual", Target: "run://current", Params: fields}, nil
		case "plate_exclude", "lab.plate_exclude":
			if pathPart != "" && strField(fields, "plate_id") == "" {
				fields["plate_id"] = pathPart
			}
			return host.ActionRequest{Action: "run.exclude_wells", Target: "run://current", Params: fields}, nil
		case "unblind":
			return host.ActionRequest{Action: "run.unblind", Target: "run://current", Params: fields}, nil
		default:
			return host.ActionRequest{}, fmt.Errorf("[INVALID_ARGS] unsupported run:// action %q", verb)
		}

	case "krt":
		target := "krt://rows"
		if pathPart != "" {
			target = "krt://row/" + pathPart
		}
		return host.ActionRequest{Action: "krt.upsert_row", Target: target, Params: fields}, nil

	case "gallery":
		rawPath := pathPart
		if rawPath == "" {
			rawPath = strField(fields, "rel_path", "path", "file")
		}
		id, sErr := sanitizePhotoID(rawPath)
		if sErr != nil {
			return host.ActionRequest{}, sErr
		}
		return host.ActionRequest{Action: "gallery.update", Target: "gallery://photo/" + id, Params: fields}, nil

	case "app", "ui":
		verb := actHint
		if verb == "" {
			verb = hostPart
		}
		tgt := firstNonEmptyStr(pathPart, strField(fields, "target", "page", "file", "block_id", "tab"))
		if tgt == "" {
			return host.ActionRequest{}, fmt.Errorf("[INVALID_ARGS] app://%s requires a target", verb)
		}
		fields["_legacy_app_action"] = verb
		fields["_legacy_app_target"] = tgt
		switch verb {
		case "navigate", "open", "focus", "open_file":
			return host.ActionRequest{Action: "ui.open", Target: "ui://state", Params: fields}, nil
		case "mode":
			fields["mode"] = tgt
			return host.ActionRequest{Action: "ui.set_mode", Target: "ui://state", Params: fields}, nil
		case "export":
			fields["format"] = tgt
			return host.ActionRequest{Action: "ui.export", Target: "ui://state", Params: fields}, nil
		default:
			return host.ActionRequest{}, fmt.Errorf("[INVALID_ARGS] unsupported app:// action %q", verb)
		}

	case "cfg":
		key := pathPart
		if key == "" && hostPart != "" && hostPart != "set" && hostPart != "prefs" && hostPart != "settings" {
			key = hostPart
		}
		if key == "" {
			key = strField(fields, "key")
		}
		fields["key"] = key
		return host.ActionRequest{Action: "cfg.set", Target: "cfg://key/" + key, Params: fields}, nil

	default:
		return host.ActionRequest{}, fmt.Errorf("[UNSUPPORTED_SCHEME] workspace edit is not supported for scheme %q", scheme)
	}
}

// PrepareWorkspaceEdit implements host.WorkspaceMutateHost as a backward-compatible
// shim forwarding all non-doc workspace edits into WorkspaceBus.
func (a *adapter) PrepareWorkspaceEdit(uri, argsJSON string) (diffPreview string, autoApprove bool, err error) {
	req, err := legacyEditToActionRequest(uri, argsJSON)
	if err != nil {
		return "", false, err
	}
	prep, err := a.PrepareWorkspaceAction(context.Background(), req)
	if err != nil {
		return "", false, err
	}
	return prep.DiffPreview, prep.AutoApprove, nil
}

// CommitWorkspaceEdit implements host.WorkspaceMutateHost as a backward-compatible
// shim forwarding into WorkspaceBus.
func (a *adapter) CommitWorkspaceEdit(uri, argsJSON string) (string, error) {
	req, err := legacyEditToActionRequest(uri, argsJSON)
	if err != nil {
		return "", err
	}
	prep, err := a.PrepareWorkspaceAction(context.Background(), req)
	if err != nil {
		return "", err
	}
	res, err := a.CommitWorkspaceAction(context.Background(), prep)
	if err != nil {
		return "", err
	}
	return marshalJSON(res)
}
