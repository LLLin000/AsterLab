package asterviz

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// HumanSceneController provides human-parity editing controls over an Agent-generated
// SceneSpec (SEH-06): binding edits, title/annotation edits, 4-density toggle,
// standard-table fallback, custom figure deletion, and raw SceneSpec JSON inspect/edit.
type HumanSceneController struct {
	Spec          SceneSpec
	Density       DensityLevel
	TableFallback bool
	Deleted       bool
	ShowRawJSON   bool
	RawJSONDraft  string
	LastError     string

	OnChange func(SceneSpec, DensityLevel)
	OnDelete func(sceneID string)
}

// NewHumanSceneController initializes a controller for an Agent-generated SceneSpec.
func NewHumanSceneController(spec SceneSpec, density DensityLevel) *HumanSceneController {
	if !IsValidDensity(density) {
		density = DensityBody
	}
	ctrl := &HumanSceneController{
		Spec:    spec,
		Density: density,
	}
	ctrl.syncRawJSON()
	return ctrl
}

func (ctrl *HumanSceneController) syncRawJSON() {
	if raw, err := ctrl.ExportSceneJSON(); err == nil {
		ctrl.RawJSONDraft = raw
	}
}

func (ctrl *HumanSceneController) notifyChange() {
	ctrl.syncRawJSON()
	if ctrl.OnChange != nil {
		ctrl.OnChange(ctrl.Spec, ctrl.Density)
	}
}

// SetTitle updates the SceneSpec title after plain-text sanitization.
func (ctrl *HumanSceneController) SetTitle(title string) error {
	clean, ok := sanitizePlainText(title)
	if !ok || clean == "" {
		ctrl.LastError = "标题不能为空且不能包含非法脚本片段"
		return errors.New(ctrl.LastError)
	}
	ctrl.Spec.Title = clean
	ctrl.LastError = ""
	ctrl.notifyChange()
	return nil
}

// SetNodeBinding updates the bound scientific object reference (Bind/DragParam) on nodeID.
func (ctrl *HumanSceneController) SetNodeBinding(nodeID, bindRef string) error {
	trimmed := strings.TrimSpace(bindRef)
	if !isAllowedBindTarget(trimmed) {
		ctrl.LastError = fmt.Sprintf("绑定引用 %q 格式不合法", bindRef)
		return errors.New(ctrl.LastError)
	}
	for i := range ctrl.Spec.Nodes {
		if ctrl.Spec.Nodes[i].ID == nodeID {
			ctrl.Spec.Nodes[i].DragParam = trimmed
			ctrl.Spec.Nodes[i].Draggable = trimmed != "" && trimmed != "none"
			ctrl.LastError = ""
			ctrl.notifyChange()
			return nil
		}
	}
	ctrl.LastError = fmt.Sprintf("未找到节点 %q", nodeID)
	return errors.New(ctrl.LastError)
}

// SetAnnotationText edits an existing annotation's text.
func (ctrl *HumanSceneController) SetAnnotationText(annID, text string) error {
	clean, ok := sanitizePlainText(text)
	if !ok || clean == "" {
		ctrl.LastError = "标注文本不能为空且不能包含非法脚本片段"
		return errors.New(ctrl.LastError)
	}
	for i := range ctrl.Spec.Annotations {
		if ctrl.Spec.Annotations[i].ID == annID {
			ctrl.Spec.Annotations[i].Text = clean
			ctrl.LastError = ""
			ctrl.notifyChange()
			return nil
		}
	}
	ctrl.LastError = fmt.Sprintf("未找到标注 %q", annID)
	return errors.New(ctrl.LastError)
}

// AddAnnotation appends a new annotation anchored to targetNode, respecting MaxAnnotations.
func (ctrl *HumanSceneController) AddAnnotation(annID, targetNode, anchor, text string) error {
	if len(ctrl.Spec.Annotations) >= MaxAnnotations {
		ctrl.LastError = fmt.Sprintf("标注数量已达上限 %d", MaxAnnotations)
		return errors.New(ctrl.LastError)
	}
	if !safeIDRegexp.MatchString(annID) {
		ctrl.LastError = fmt.Sprintf("标注 ID %q 不合法", annID)
		return errors.New(ctrl.LastError)
	}
	if !isAllowedAnchor(anchor) {
		ctrl.LastError = fmt.Sprintf("锚点 %q 不合法", anchor)
		return errors.New(ctrl.LastError)
	}
	clean, ok := sanitizePlainText(text)
	if !ok || clean == "" {
		ctrl.LastError = "标注文本不能为空且不能包含非法脚本片段"
		return errors.New(ctrl.LastError)
	}
	foundNode := false
	for _, n := range ctrl.Spec.Nodes {
		if n.ID == targetNode {
			foundNode = true
			break
		}
	}
	if !foundNode {
		ctrl.LastError = fmt.Sprintf("未找到目标节点 %q", targetNode)
		return errors.New(ctrl.LastError)
	}
	ctrl.Spec.Annotations = append(ctrl.Spec.Annotations, Annotation{
		ID:         annID,
		TargetNode: targetNode,
		Anchor:     anchor,
		Text:       clean,
		Priority:   1,
		Color:      EditorialSteelDeep,
	})
	ctrl.LastError = ""
	ctrl.notifyChange()
	return nil
}

// RemoveAnnotation deletes an annotation by ID.
func (ctrl *HumanSceneController) RemoveAnnotation(annID string) {
	next := make([]Annotation, 0, len(ctrl.Spec.Annotations))
	for _, a := range ctrl.Spec.Annotations {
		if a.ID != annID {
			next = append(next, a)
		}
	}
	ctrl.Spec.Annotations = next
	ctrl.LastError = ""
	ctrl.notifyChange()
}

// SetDensity switches the scene display density among the 4 canonical levels.
func (ctrl *HumanSceneController) SetDensity(d DensityLevel) error {
	if !IsValidDensity(d) {
		ctrl.LastError = fmt.Sprintf("无效密度档位 %q", d)
		return errors.New(ctrl.LastError)
	}
	ctrl.Density = d
	ctrl.LastError = ""
	ctrl.notifyChange()
	return nil
}

// FallbackToStandardTable converts the custom Agent scene into a standard read-only table summary.
func (ctrl *HumanSceneController) FallbackToStandardTable() {
	ctrl.TableFallback = true
	summary := ctrl.Spec.SummaryNote
	if summary == "" {
		summary = ctrl.Spec.Subtitle
	}
	if summary == "" {
		summary = fmt.Sprintf("标准表视图（%d 节点）", len(ctrl.Spec.Nodes))
	}
	ctrl.Spec = SceneSpec{
		ID:          ctrl.Spec.ID,
		Title:       ctrl.Spec.Title,
		Subtitle:    "标准数据表视图",
		Precision:   ctrl.Spec.Precision,
		Grammar:     ctrl.Spec.Grammar,
		SummaryNote: summary,
		Nodes: []SceneNode{
			{
				ID:         "standard_table_readout",
				Kind:       NodeReadout,
				Role:       RolePrimary,
				Label:      ctrl.Spec.Title,
				ValueLabel: summary,
				Precision:  ctrl.Spec.Precision,
			},
		},
	}
	ctrl.LastError = ""
	ctrl.notifyChange()
}

// DeleteCustomFigure removes the custom Agent-generated figure and triggers OnDelete.
func (ctrl *HumanSceneController) DeleteCustomFigure() {
	id := ctrl.Spec.ID
	ctrl.Deleted = true
	ctrl.Spec.Nodes = nil
	ctrl.Spec.Transfers = nil
	ctrl.Spec.Annotations = nil
	ctrl.LastError = ""
	if ctrl.OnDelete != nil {
		ctrl.OnDelete(id)
	}
}

// ExportSceneJSON serializes the current SceneSpec as indented declarative JSON.
func (ctrl *HumanSceneController) ExportSceneJSON() (string, error) {
	payload := sceneSpecToDeclarativePayload(ctrl.Spec)
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ApplySceneJSON parses and validates user-edited raw SceneSpec JSON via SEH-10 strict rules.
func (ctrl *HumanSceneController) ApplySceneJSON(raw string) error {
	spec, err := ParseDeclarativeSceneStrict([]byte(raw))
	if err != nil {
		ctrl.LastError = err.Error()
		return err
	}
	ctrl.Spec = spec
	ctrl.TableFallback = false
	ctrl.Deleted = false
	ctrl.LastError = ""
	ctrl.notifyChange()
	return nil
}

func sceneSpecToDeclarativePayload(spec SceneSpec) DeclarativeScenePayload {
	nodes := make([]DeclarativeNode, 0, len(spec.Nodes))
	for _, n := range spec.Nodes {
		nodes = append(nodes, DeclarativeNode{
			ID:         n.ID,
			Kind:       string(n.Kind),
			PartID:     n.PartID,
			Role:       string(n.Role),
			Precision:  string(n.Precision),
			Label:      n.Label,
			Sublabel:   n.Sublabel,
			ValueLabel: n.ValueLabel,
			FillFrac:   n.FillFrac,
			Bind:       n.DragParam,
		})
	}
	transfers := make([]DeclarativeTransfer, 0, len(spec.Transfers))
	for _, tr := range spec.Transfers {
		transfers = append(transfers, DeclarativeTransfer{
			ID:         tr.ID,
			FromNode:   tr.FromNode,
			FromAnchor: tr.FromAnchor,
			ToNode:     tr.ToNode,
			ToAnchor:   tr.ToAnchor,
			Label:      tr.Label,
			Progress:   tr.Progress,
		})
	}
	anns := make([]DeclarativeAnnotation, 0, len(spec.Annotations))
	for _, a := range spec.Annotations {
		anns = append(anns, DeclarativeAnnotation{
			ID:         a.ID,
			TargetNode: a.TargetNode,
			Anchor:     a.Anchor,
			Text:       a.Text,
			Priority:   a.Priority,
		})
	}
	return DeclarativeScenePayload{
		Version:     "asterviz/v1",
		ID:          spec.ID,
		Title:       spec.Title,
		Subtitle:    spec.Subtitle,
		Precision:   string(spec.Precision),
		SummaryNote: spec.SummaryNote,
		Nodes:       nodes,
		Transfers:   transfers,
		Annotations: anns,
	}
}

// RenderHumanSceneControls renders the SEH-06 human parity control bar & optional raw JSON inspector.
func RenderHumanSceneControls(c *ui.Context, tok theme.Tokens, ctrl *HumanSceneController) {
	if ctrl == nil {
		return
	}
	tickSig := ui.NewSignal(0)
	titleSig := ui.NewSignal(ctrl.Spec.Title)
	rawSig := ui.NewSignal(ctrl.RawJSONDraft)
	bump := func() {
		tickSig.Set(tickSig.Peek() + 1)
	}

	steelMid := toStyleColor(EditorialSteelBlue)
	steelDeep := toStyleColor(EditorialSteelDeep)
	if tok.Dark {
		steelDeep = toStyleColor(EditorialSteelLight)
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12)),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		// Row 1: 4-density toggle + fallback to standard table + raw JSON + delete custom figure
		ui.Row().Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("密度").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			for _, d := range AllDensityLevels() {
				dens := d
				ui.ButtonBase().Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Dynamic(func() s.Attr {
						_ = tickSig.Get()
						if ctrl.Density == dens {
							return s.Of(s.Background(steelMid.Alpha(0.16)), s.BorderWidth(1), s.BorderColor(steelMid))
						}
						return s.Of(s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.BorderSubtle))
					}),
				).OnClick(func() {
					_ = ctrl.SetDensity(dens)
					bump()
				}).Children(func() {
					ui.Text(string(dens)).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontWeight(s.Semibold),
						s.TextColor(func() s.Color {
							_ = tickSig.Get()
							if ctrl.Density == dens {
								return steelDeep
							}
							return tok.TextMuted
						}),
					)
				})
			}

			ui.Spacer()

			ui.ButtonBase().Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).OnClick(func() {
				ctrl.FallbackToStandardTable()
				titleSig.Set(ctrl.Spec.Title)
				rawSig.Set(ctrl.RawJSONDraft)
				bump()
			}).Children(func() {
				ui.Text("退回标准表").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
			})

			ui.ButtonBase().Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
			).OnClick(func() {
				ctrl.ShowRawJSON = !ctrl.ShowRawJSON
				rawSig.Set(ctrl.RawJSONDraft)
				bump()
			}).Children(func() {
				ui.Text("查看/编辑源码").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
			})

			ui.ButtonBase().Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.DangerBg),
				s.BorderWidth(1),
				s.BorderColor(tok.Danger),
			).OnClick(func() {
				ctrl.DeleteCustomFigure()
				bump()
			}).Children(func() {
				ui.Text("删除自定义图").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
			})
		})

		// Row 2: Title editor
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("标题").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			ui.TextInput(titleSig).Style(
				s.Grow(1),
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Elevated),
				s.BorderWidth(1),
				s.BorderColor(tok.BorderSubtle),
				s.FontSize(float32(tok.TextMeta)),
				s.TextColor(tok.Text),
			)
			ui.ButtonBase().Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Accent),
			).OnClick(func() {
				_ = ctrl.SetTitle(titleSig.Peek())
				rawSig.Set(ctrl.RawJSONDraft)
				bump()
			}).Children(func() {
				ui.Text("应用标题").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.AccentText))
			})
		})

		// Optional Raw JSON Inspector/Editor
		ui.DynamicOn(func() bool {
			_ = tickSig.Get()
			return ctrl.ShowRawJSON
		}, func(show bool) {
			if !show {
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.TextInput(rawSig).Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.Elevated),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.Text),
				)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.ButtonBase().Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.Accent),
					).OnClick(func() {
						_ = ctrl.ApplySceneJSON(rawSig.Peek())
						titleSig.Set(ctrl.Spec.Title)
						bump()
					}).Children(func() {
						ui.Text("校验并应用 JSON").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.AccentText))
					})
					ui.Text(func() string {
						_ = tickSig.Get()
						return ctrl.LastError
					}).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
				})
			})
		})
	})
}
