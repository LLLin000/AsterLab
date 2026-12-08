package asterviz

import (
	"strings"
	"testing"
)

func TestParseDeclarativeSceneValidJSONAndYAML(t *testing.T) {
	jsonPayload := `{
		"version": "asterviz/v1",
		"id": "agent_pbs_combo",
		"title": "Agent 自由组合：PBS 稀释与孔板读数",
		"precision": "proportional",
		"nodes": [
			{
				"id": "working_bottle",
				"kind": "vessel",
				"primitive": "container",
				"part_id": "media_bottle_500ml",
				"role": "primary",
				"label": "工作液 500 mL",
				"fill_frac": 0.85,
				"bind": "stock_ml"
			},
			{
				"id": "od_chart",
				"kind": "chart",
				"primitive": "distribution",
				"role": "secondary",
				"label": "OD450 分布"
			}
		],
		"transfers": [
			{
				"id": "t1",
				"from_node": "working_bottle",
				"from_anchor": "mouth",
				"to_node": "od_chart",
				"to_anchor": "well:A1",
				"label": "100 µL/well"
			}
		],
		"annotations": [
			{
				"id": "a1",
				"target_node": "working_bottle",
				"anchor": "surface",
				"text": "1× PBS",
				"priority": 2
			}
		]
	}`

	spec, res := ParseDeclarativeScene([]byte(jsonPayload))
	if !res.Valid || res.UsedFallback || res.Format != "json" {
		t.Fatalf("expected valid json parse, got %+v", res)
	}
	if len(spec.Nodes) != 2 || len(spec.Transfers) != 1 || len(spec.Annotations) != 1 {
		t.Fatalf("unexpected scene counts: nodes=%d transfers=%d anns=%d", len(spec.Nodes), len(spec.Transfers), len(spec.Annotations))
	}
	if !spec.Nodes[0].Draggable || spec.Nodes[0].DragParam != "stock_ml" {
		t.Fatalf("expected whitelisted bind stock_ml to set Draggable/DragParam")
	}

	yamlPayload := `
version: asterviz/v1
id: agent_yaml_timer
title: Agent YAML 排程摘要
precision: calibrated
nodes:
  - id: step_summary
    kind: readout
    primitive: time
    role: primary
    label: 孵育倒计时
    value_label: "+2.0 h"
    bind: deviation_h
`
	specY, resY := ParseDeclarativeScene([]byte(yamlPayload))
	if !resY.Valid || resY.UsedFallback || resY.Format != "yaml" {
		t.Fatalf("expected valid yaml parse, got %+v", resY)
	}
	if specY.Precision != PrecisionCalibrated || len(specY.Nodes) != 1 {
		t.Fatalf("unexpected yaml spec: %+v", specY)
	}
}

func TestParseDeclarativeSceneWhitelistRejections(t *testing.T) {
	cases := []struct {
		name    string
		payload string
		wantErr string
	}{
		{
			name:    "empty_payload",
			payload: "   ",
			wantErr: "empty",
		},
		{
			name:    "disallowed_kind_script",
			payload: `{"id":"s1","title":"X","nodes":[{"id":"n1","kind":"script","role":"primary","label":"bad"}]}`,
			wantErr: "kind",
		},
		{
			name:    "disallowed_primitive_exec",
			payload: `{"id":"s1","title":"X","nodes":[{"id":"n1","kind":"readout","primitive":"exec","role":"primary","label":"bad"}]}`,
			wantErr: "primitive",
		},
		{
			name:    "disallowed_role",
			payload: `{"id":"s1","title":"X","nodes":[{"id":"n1","kind":"readout","role":"superuser","label":"bad"}]}`,
			wantErr: "role",
		},
		{
			name:    "disallowed_precision",
			payload: `{"id":"s1","title":"X","precision":"arbitrary_fake","nodes":[{"id":"n1","kind":"readout","role":"primary","label":"bad"}]}`,
			wantErr: "precision",
		},
		{
			name:    "disallowed_bind_code_injection",
			payload: `{"id":"s1","title":"X","nodes":[{"id":"n1","kind":"readout","role":"primary","label":"bad","bind":"eval(alert(1))"}]}`,
			wantErr: "bind",
		},
		{
			name:    "disallowed_vessel_part_id",
			payload: `{"id":"s1","title":"X","nodes":[{"id":"n1","kind":"vessel","part_id":"../../etc/passwd","role":"primary","label":"bad"}]}`,
			wantErr: "part_id",
		},
		{
			name:    "unknown_field_rejected",
			payload: `{"id":"s1","title":"X","onClick":"alert(1)","nodes":[{"id":"n1","kind":"readout","role":"primary","label":"bad"}]}`,
			wantErr: "unknown field",
		},
		{
			name:    "script_tag_in_label_rejected",
			payload: `{"id":"s1","title":"X","nodes":[{"id":"n1","kind":"readout","role":"primary","label":"<script>alert(1)</script>"}]}`,
			wantErr: "disallowed text",
		},
		{
			name:    "yaml_disallowed_bind",
			payload: "id: y1\ntitle: Bad YAML\nnodes:\n  - id: n1\n    kind: readout\n    role: primary\n    label: ok\n    bind: javascript:void(0)\n",
			wantErr: "bind",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec, res := ParseDeclarativeScene([]byte(tc.payload))
			if res.Valid || !res.UsedFallback || len(res.Errors) == 0 {
				t.Fatalf("expected rejection with fallback for %s, got %+v", tc.name, res)
			}
			if spec.ID != "agent_safe_fallback" || len(spec.Nodes) != 1 || spec.Nodes[0].Kind != NodeReadout {
				t.Fatalf("expected SafeFallbackSceneSpec, got %+v", spec)
			}
			joined := strings.Join(res.Errors, "; ")
			if !strings.Contains(strings.ToLower(joined), strings.ToLower(tc.wantErr)) {
				t.Fatalf("expected error containing %q, got %q", tc.wantErr, joined)
			}
			if _, err := ParseDeclarativeSceneStrict([]byte(tc.payload)); err == nil {
				t.Fatalf("expected ParseDeclarativeSceneStrict to return error")
			}
		})
	}
}
