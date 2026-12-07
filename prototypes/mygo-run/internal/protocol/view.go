package protocol

import (
	"fmt"
	"strings"

	"asterlab-mygo-prototype/internal/blocks"
	"asterlab-mygo-prototype/internal/workflow"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// View renders the existing workflow in protocol order with read-only details.
func View(s *State) {
	if s == nil {
		return
	}

	ids := s.StepIDs()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() {
		ui.Row().Style(style.Height(34), style.Padding(0, 12), style.Gap(8)).Children(func() {
			ui.Text("Protocol").Style(style.FontSize(20), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))
			ui.Textf("Design %s · revision %d", display(s.DesignID, "unlinked"), s.Revision).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
		ui.Divider()
		ui.Row().Style(style.Grow(1)).Children(func() {
			ui.Column().Style(style.Width(224), style.Height(style.Fill), style.Padding(12), style.Gap(4), style.Background(style.Palette.Surface)).Children(func() {
				ui.Text("STEPS").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(ids) == 0 {
					ui.Text("No workflow steps in this design.").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				}
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, id := range ids {
					node := findNode(s.Document.Nodes, id)
					if node == nil {
						continue
					}
					label := fmt.Sprintf("%02d  %s", i+1, display(node.Title, string(node.Kind)))
					if id == s.SelectedStepID {
						label = "• " + label
					}
					ui.Button(label).OnClick(func() {
						s.selectStep(id)
					})
				}
			})
			ui.Divider()
			ui.ScrollView().Style(style.Grow(1)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(20), style.Gap(12)).Children(func() {
					node := s.selectedNode()
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if node == nil {
						ui.Text("Select a step to inspect its protocol details.").Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
						return
					}
					instances := s.Instances[node.ID]
					ui.Text(display(node.Title, "Untitled step")).Style(style.FontSize(20), style.FontWeight(style.Bold), style.TextColor(style.Palette.Text))
					ui.Textf("%s · step %s", display(string(node.Kind), "step"), node.ID).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					section("Purpose")
					hasPurpose := false
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, inst := range instances {
						if inst.Type != blocks.TypeNote {
							continue
						}
						var p blocks.NoteProps
						if inst.DecodeProps(&p) == nil && p.Text != "" {
							if p.Title != "" {
								ui.Text(p.Title).Style(style.FontSize(13), style.FontWeight(style.Bold))
							}
							ui.Text(p.Text).Style(style.FontSize(13))
							hasPurpose = true
						}
					}
					if !hasPurpose {
						ui.Text("Purpose is not recorded for this step.").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
					}

					section("Parameters")
					hasParameters := false
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, inst := range instances {
						if inst.Type != blocks.TypeParameterTable {
							continue
						}
						var p blocks.ParameterTableProps
						if inst.DecodeProps(&p) != nil {
							continue
						}
						for _, row := range p.Rows {
							ui.Row().Style(style.Gap(12)).Children(func() {
								ui.Text(row.Key).Style(style.Width(180), style.FontSize(13))
								ui.Text(strings.TrimSpace(row.Value+" "+row.Unit)).Style(style.FontSize(13), style.FontWeight(style.Bold))
							})
							hasParameters = true
						}
					}
					if !hasParameters {
						ui.Text("No structured parameters recorded.").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
					}

					section("Materials, reagents & instruments")
					ui.Textf("Workflow item: %s (%s)", display(node.Title, "Untitled"), display(string(node.Kind), "untyped")).Style(style.FontSize(13))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(node.ComponentRefs) > 0 {
						ui.Text("Linked component IDs: " + strings.Join(node.ComponentRefs, ", ")).Style(style.FontSize(13))
					} else {
						ui.Text("No component IDs linked to this step.").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
					}
					ui.Text("本步骤未单独列出结构化试剂或仪器条目。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))

					section("Checks")
					hasChecks := false
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, inst := range instances {
						if inst.Type != blocks.TypeChecklist {
							continue
						}
						var p blocks.ChecklistProps
						if inst.DecodeProps(&p) != nil {
							continue
						}
						for _, item := range p.Items {
							mark := "○"
							if item.Checked {
								mark = "✓"
							}
							ui.Text(mark + "  " + item.Text).Style(style.FontSize(13))
							hasChecks = true
						}
					}
					if !hasChecks {
						ui.Text("No checks recorded.").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
					}

					section("Expected outputs")
					ui.Text("本步骤未声明结构化预期产物。").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))

					section("Recorded measurements")
					hasMeasurements := false
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, inst := range instances {
						if inst.Type != blocks.TypeMeasurementTable {
							continue
						}
						var p blocks.MeasurementTableProps
						if inst.DecodeProps(&p) != nil {
							continue
						}
						for _, row := range p.Rows {
							ui.Textf("%s: %g %s", row.SampleID, row.Value, row.Unit).Style(style.FontSize(13))
							hasMeasurements = true
						}
					}
					if !hasMeasurements {
						ui.Text("No measurements recorded.").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
					}

					section("Design link & version")
					ui.Textf("%s · revision %d · workflow node %s", display(s.DesignID, "No linked design ID"), s.Revision, node.ID).Style(style.FontSize(13))
					ui.Text("实验方案页为只读视图；如需调整方案，请前往「实验设计」页。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
			})
		})
	})
}

func section(title string) {
	ui.Text(title).Style(style.FontSize(15), style.FontWeight(style.Bold))
}

func findNode(nodes []workflow.Node, id string) *workflow.Node {
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i]
		}
	}
	return nil
}

func display(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
