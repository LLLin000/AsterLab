package asterviz

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func sampleAgentSceneSpec(t *testing.T) SceneSpec {
	t.Helper()
	raw := `{
		"version": "asterviz/v1",
		"id": "agent_pbs_scene",
		"title": "Agent PBS 配液图",
		"precision": "proportional",
		"nodes": [
			{"id": "working", "kind": "vessel", "part_id": "media_bottle_500ml", "role": "primary", "label": "工作液", "fill_frac": 0.8, "bind": "stock_ml"}
		],
		"annotations": [
			{"id": "a1", "target_node": "working", "anchor": "surface", "text": "1× PBS"}
		]
	}`
	spec, res := ParseDeclarativeScene([]byte(raw))
	if !res.Valid {
		t.Fatalf("unexpected invalid fixture: %+v", res)
	}
	return spec
}

func TestHumanSceneControllerParityOperations(t *testing.T) {
	spec := sampleAgentSceneSpec(t)
	var deletedID string
	ctrl := NewHumanSceneController(spec, DensityBody)
	ctrl.OnDelete = func(id string) {
		deletedID = id
	}

	// 1. Edit bound object ref
	if err := ctrl.SetNodeBinding("working", "module:calc_1.total_ml"); err != nil {
		t.Fatalf("expected valid structured binding, got %v", err)
	}
	if ctrl.Spec.Nodes[0].DragParam != "module:calc_1.total_ml" || !ctrl.Spec.Nodes[0].Draggable {
		t.Fatalf("expected updated binding on node, got %+v", ctrl.Spec.Nodes[0])
	}
	if err := ctrl.SetNodeBinding("working", "bad..ref"); err == nil {
		t.Fatalf("expected malformed binding to be rejected")
	}

	// 2. Edit title & annotations
	if err := ctrl.SetTitle("人类修订：PBS 配液"); err != nil {
		t.Fatalf("SetTitle failed: %v", err)
	}
	if err := ctrl.SetAnnotationText("a1", "终浓度 1.0×"); err != nil {
		t.Fatalf("SetAnnotationText failed: %v", err)
	}
	if err := ctrl.AddAnnotation("a2", "working", AnchorMouth, "加样口"); err != nil {
		t.Fatalf("AddAnnotation failed: %v", err)
	}
	if len(ctrl.Spec.Annotations) != 2 || ctrl.Spec.Annotations[0].Text != "终浓度 1.0×" {
		t.Fatalf("unexpected annotations: %+v", ctrl.Spec.Annotations)
	}
	ctrl.RemoveAnnotation("a2")
	if len(ctrl.Spec.Annotations) != 1 {
		t.Fatalf("expected annotation removal")
	}

	// 3. Toggle 4 densities
	for _, d := range AllDensityLevels() {
		if err := ctrl.SetDensity(d); err != nil {
			t.Fatalf("SetDensity(%q) failed: %v", d, err)
		}
		if ctrl.Density != d {
			t.Fatalf("expected density %q, got %q", d, ctrl.Density)
		}
	}

	// 4. Inspect & edit raw SceneSpec JSON
	exported, err := ctrl.ExportSceneJSON()
	if err != nil || !strings.Contains(exported, "人类修订：PBS 配液") {
		t.Fatalf("ExportSceneJSON failed: err=%v json=%s", err, exported)
	}
	edited := strings.ReplaceAll(exported, "人类修订：PBS 配液", "JSON 修订标题")
	if err := ctrl.ApplySceneJSON(edited); err != nil {
		t.Fatalf("ApplySceneJSON failed: %v", err)
	}
	if ctrl.Spec.Title != "JSON 修订标题" {
		t.Fatalf("expected applied JSON title, got %q", ctrl.Spec.Title)
	}
	if err := ctrl.ApplySceneJSON(`{"id":"x","title":"bad","nodes":[]}`); err == nil {
		t.Fatalf("expected invalid JSON edit to fail strict validation")
	}

	// 5. Fallback to standard table
	ctrl.FallbackToStandardTable()
	if !ctrl.TableFallback || len(ctrl.Spec.Nodes) != 1 || ctrl.Spec.Nodes[0].Kind != NodeReadout {
		t.Fatalf("expected standard table fallback, got %+v", ctrl.Spec)
	}

	// 6. Delete custom figure
	ctrl.DeleteCustomFigure()
	if !ctrl.Deleted || deletedID != "agent_pbs_scene" || len(ctrl.Spec.Nodes) != 0 {
		t.Fatalf("expected custom figure deletion, got deleted=%v id=%q", ctrl.Deleted, deletedID)
	}
}

func TestRenderHumanSceneControlsHeadless(t *testing.T) {
	spec := sampleAgentSceneSpec(t)
	ctrl := NewHumanSceneController(spec, DensityOperate)
	tok := theme.LightTokens()
	th := theme.LightTheme()

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(th)
		ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Background(tok.Canvas)).Children(func() {
			RenderHumanSceneControls(c, tok, ctrl)
		})
	}, 1000, 320)
	tt.Frame()

	for _, want := range []string{"退回标准表", "查看/编辑源码", "删除自定义图", "应用标题"} {
		if !tt.HasText(want) {
			t.Fatalf("missing control %q", want)
		}
	}
}
