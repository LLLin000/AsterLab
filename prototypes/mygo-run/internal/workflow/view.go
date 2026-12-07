package workflow

import (
	"fmt"
	"math"

	"github.com/LLLin000/asterui/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/workflownode"
)

func (e *Editor) View() {
	c := ui.Current()
	t := c.Theme()

	if !e.ExternalWrites {
		ui.Shortcut(0, ui.KeyDelete, func() { e.DeleteSelected() })
	}
	ui.Shortcut(ui.Shift, ui.KeyLeft, func() { e.PanX += 32; e.host.Invalidate() })
	ui.Shortcut(ui.Shift, ui.KeyRight, func() { e.PanX -= 32; e.host.Invalidate() })
	ui.Shortcut(ui.Shift, ui.KeyUp, func() { e.PanY += 32; e.host.Invalidate() })
	ui.Shortcut(ui.Shift, ui.KeyDown, func() { e.PanY -= 32; e.host.Invalidate() })
	ui.Shortcut(0, ui.KeyEscape, func() {
		e.ConnectMode, e.ConnectFrom = false, ""
		e.ClearSelection()
	})
	if !e.ExternalWrites {
		ui.Shortcut(ui.Cmd, ui.KeyZ, func() { e.Undo() })
		ui.Shortcut(ui.Cmd, ui.KeyY, func() { e.Redo() })
	}

	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		canvas(e, t)
	})
}

// canvas draws the workflow surface: a dot grid, the edges between steps, and
// one card per step. Steps keep their business order, never their position.
func canvas(e *Editor, t *ui.Theme) {
	var root ui.Element
	root = ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
		z := e.zoomOr1()
		dot := t.Text.Alpha(.14)
		step := float32(20) * z
		startX := float32(math.Mod(float64(e.PanX*z), float64(step)))
		startY := float32(math.Mod(float64(e.PanY*z), float64(step)))
		for x := r.X + startX; x < r.X+r.W; x += step {
			for y := r.Y + startY; y < r.Y+r.H; y += step {
				p.Fill(ui.Rect{X: x, Y: y, W: 1.5, H: 1.5}, dot, 0.75)
			}
		}

		nodeW := workflownode.CardWidth * z
		nodeH := workflownode.CardHeight * z
		// Reading order is a visual aid, not a dependency edge. Draw it
		// separately so no view can mistake it for workflow.edges.
		for _, edge := range e.Sequence {
			from, to := e.Doc.findNodePtr(edge.From), e.Doc.findNodePtr(edge.To)
			if from == nil || to == nil {
				continue
			}
			x0 := r.X + (from.Pos.X+e.PanX)*z
			y0 := r.Y + (from.Pos.Y+e.PanY)*z
			x1 := r.X + (to.Pos.X+e.PanX)*z
			y1 := r.Y + (to.Pos.Y+e.PanY)*z
			var path ui.Path
			if abs32(from.Pos.Y-to.Pos.Y) < 1 {
				if to.Pos.X > from.Pos.X {
					path.MoveTo(x0+nodeW, y0+nodeH/2).LineTo(x1, y1+nodeH/2)
				} else {
					path.MoveTo(x0, y0+nodeH/2).LineTo(x1+nodeW, y1+nodeH/2)
				}
			} else {
				path.MoveTo(x0+nodeW/2, y0+nodeH).LineTo(x1+nodeW/2, y1)
			}
			p.StrokePath(&path, 1.8*z, t.Accent.Alpha(.55))
			p.Fill(ui.Rect{X: x1 + nodeW/2 - 2.5*z, Y: y1 - 2.5*z, W: 5 * z, H: 5 * z}, t.Accent.Alpha(.55), 2.5*z)
		}

		for _, edge := range e.Doc.Edges {
			from, to := e.Doc.findNodePtr(edge.From), e.Doc.findNodePtr(edge.To)
			if from == nil || to == nil {
				continue
			}
			x0 := r.X + (from.Pos.X+e.PanX)*z + nodeW
			y0 := r.Y + (from.Pos.Y+e.PanY)*z + nodeH/2
			x1 := r.X + (to.Pos.X+e.PanX)*z
			y1 := r.Y + (to.Pos.Y+e.PanY)*z + nodeH/2

			dx := (x1 - x0) * 0.5
			var path ui.Path
			path.MoveTo(x0, y0).CubeTo(x0+dx, y0, x1-dx, y1, x1, y1)

			edgeColor := t.Text.Alpha(.22)
			lineWidth := float32(1.4) * z
			if to.ID == e.SelectedNode || from.ID == e.SelectedNode {
				edgeColor = t.Accent
				lineWidth = 2 * z
			}
			p.StrokePath(&path, lineWidth, edgeColor)
		}

		// Port nubs sit on each card's border so a connection reads as a join.
		for _, node := range e.Doc.Nodes {
			x := r.X + (node.Pos.X+e.PanX)*z
			y := r.Y + (node.Pos.Y+e.PanY)*z + nodeH/2
			for _, px := range []float32{x, x + nodeW} {
				port := ui.Rect{X: px - 3.5*z, Y: y - 3.5*z, W: 7 * z, H: 7 * z}
				p.Fill(port, t.Surface, 3.5*z)
				p.Border(port, t.Border, z, 3.5*z)
			}
		}
	}).Children(func() {
		e.host.Render(func() {
			z := e.zoomOr1()
			if len(e.Doc.Nodes) == 0 {
				emptyState(t)
			}

			nodeW := workflownode.CardWidth * z
			nodeH := workflownode.CardHeight * z
			for i := range e.Doc.Nodes {
				n := &e.Doc.Nodes[i]
				basePos := n.Pos
				off := ui.Point{X: (basePos.X + e.PanX) * z, Y: (basePos.Y + e.PanY) * z}
				order := n.Order
				if order == "" {
					order = fmt.Sprintf("%02d", i+1)
				}
				state := workflownode.StateDefault
				switch {
				case e.selectedSet()[n.ID]:
					state = workflownode.StateSelected
				case n.ID == e.HoveredNode:
					state = workflownode.StateHover
				}
				props := adaptWorkflowNode(*n, order, state)
				nodeID := n.ID
				nodeElement := ui.Box().Key(nodeID).
					Style(s.Position(s.Absolute), s.Left(off.X), s.Top(off.Y), s.Width(nodeW), s.Height(nodeH)).
					Children(func() {
						workflownode.View(props, z, func() {
							e.activateNode(nodeID, ui.Current().Modifiers())
							e.host.Invalidate()
						})
					})
				nodeElement.OnHover(func(in bool) {
					if in {
						if e.HoveredNode != nodeID {
							e.HoveredNode = nodeID
							e.host.Invalidate()
						}
					} else if e.HoveredNode == nodeID {
						e.HoveredNode = ""
						e.host.Invalidate()
					}
				})
				if !e.ReadOnly {
					dragOffset := ui.NewSignal(ui.Point{})
					draggingSig := ui.NewSignal(false)
					nodeElement.Draggable(dragOffset, ui.DraggableOptions{
						Dragging: draggingSig,
					})
					ui.Effect(func() {
						d := dragOffset.Get()
						isDragging := draggingSig.Get()
						pos := Position{X: basePos.X + d.X/z, Y: basePos.Y + d.Y/z}
						if isDragging {
							e.dragNode(nodeID, pos, true)
							root.Repaint()
						} else if e.MovingNode == nodeID {
							e.dragNode(nodeID, pos, false)
							e.host.Invalidate()
							root.Repaint()
						}
					})
				}
			}
		})
	}).DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !e.MarqueeActive {
			return
		}
		x0 := min32(e.MarqueeStartX, e.MarqueeCurrentX) + r.X
		y0 := min32(e.MarqueeStartY, e.MarqueeCurrentY) + r.Y
		w := abs32(e.MarqueeCurrentX - e.MarqueeStartX)
		h := abs32(e.MarqueeCurrentY - e.MarqueeStartY)
		rect := ui.Rect{X: x0, Y: y0, W: w, H: h}
		p.Fill(rect, t.Accent.Alpha(.12), 0)
		p.Border(rect, t.Accent, 0, 1)
	})
	e.Navigation.Handle(root, func(event kit.GestureEvent) {
		z := e.zoomOr1()
		switch event.Kind {
		case kit.GesturePan:
			e.PanX += event.DeltaX / z
			e.PanY += event.DeltaY / z
			e.host.Invalidate()
			root.Repaint()
		case kit.GestureZoom:
			if event.Scale <= 0 {
				return
			}
			next := z * event.Scale
			if next < 0.35 {
				next = 0.35
			}
			if next > 2.5 {
				next = 2.5
			}
			if next == z {
				return
			}
			e.PanX += event.Origin.X * (1/next - 1/z)
			e.PanY += event.Origin.Y * (1/next - 1/z)
			e.Zoom = next
			e.host.Invalidate()
			root.Repaint()
		}
	})
	root.OnPointer(func(ev ui.PointerEvent) {
		if e.handleMarqueePointer(ev) {
			e.host.Invalidate()
			root.Repaint()
		}
	})
}

// emptyState explains the canvas without inventing a design.
func emptyState(t *ui.Theme) {
	ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Column().Style(s.Width(360), s.Align(s.Center), s.Gap(t.Space(1))).Children(func() {
			ui.Icon(lucide.Workflow()).Style(s.Width(t.Space(7)), s.Height(t.Space(7)), s.TextColor(s.Palette.TextMuted))
			ui.Text("空白工作流").Style(s.FontWeight(600))
			ui.Text("从上方添加材料、操作或仪器节点，再用连线表达步骤顺序。").
				Style(s.TextColor(s.Palette.TextMuted), s.FontSize(t.Rem(.85)), s.TextAlign(s.Center), s.Width(s.Fill))
		})
	})
}

func adaptWorkflowNode(n Node, order string, state workflownode.NodeState) workflownode.NodeProps {
	kind := workflownode.KindOperation
	switch n.Kind {
	case KindFlask:
		kind = workflownode.KindMaterial
	case KindPlate:
		kind = workflownode.KindInstrument
	}
	params := make([]workflownode.ParamItem, len(n.Params))
	for i, param := range n.Params {
		params[i] = workflownode.ParamItem{Key: param.Key, Val: param.Val}
	}
	return workflownode.NodeProps{
		ID: n.ID, Kind: kind, Order: order, Tag: n.Tag, Title: n.Title,
		Composite: n.Composite, ChildCount: n.ChildCount,
		Instruction: n.Instruction, ParamStatus: n.ParamStatus,
		Params: params, State: state,
	}
}

// handleMarqueePointer owns empty-canvas drag selection.
func (e *Editor) handleMarqueePointer(event ui.PointerEvent) bool {
	switch event.Kind {
	case ui.PointerPress:
		if event.Button != 0 || event.Mods&ui.Alt != 0 || e.ConnectMode {
			return false
		}
		z := e.zoomOr1()
		docX, docY := event.X/z-e.PanX, event.Y/z-e.PanY
		for _, node := range e.Doc.Nodes {
			if docX >= node.Pos.X && docX <= node.Pos.X+NodeWidth &&
				docY >= node.Pos.Y && docY <= node.Pos.Y+NodeHeight {
				return false
			}
		}
		e.MarqueeActive = true
		e.MarqueeStartX, e.MarqueeStartY = event.X, event.Y
		e.MarqueeCurrentX, e.MarqueeCurrentY = event.X, event.Y
		e.MarqueeAdditive = event.Mods&(ui.Shift|ui.Cmd) != 0
		e.MarqueeBase = map[string]bool{}
		for id := range e.selectedSet() {
			e.MarqueeBase[id] = true
		}
		return true
	case ui.PointerMove:
		if !e.MarqueeActive {
			return false
		}
		e.MarqueeCurrentX, e.MarqueeCurrentY = event.X, event.Y
		e.SelectedNodes = map[string]bool{}
		for id := range e.MarqueeBase {
			e.SelectedNodes[id] = true
		}
		z := e.zoomOr1()
		x0 := min32(e.MarqueeStartX, e.MarqueeCurrentX)/z - e.PanX
		y0 := min32(e.MarqueeStartY, e.MarqueeCurrentY)/z - e.PanY
		w := abs32(e.MarqueeCurrentX-e.MarqueeStartX) / z
		h := abs32(e.MarqueeCurrentY-e.MarqueeStartY) / z
		e.SelectInBounds(x0, y0, w, h, true)
		return true
	case ui.PointerRelease, ui.PointerCancel:
		if !e.MarqueeActive {
			return false
		}
		e.MarqueeActive = false
		if event.Kind == ui.PointerCancel {
			e.SelectedNodes = e.MarqueeBase
		} else if abs32(e.MarqueeCurrentX-e.MarqueeStartX) < 3 && abs32(e.MarqueeCurrentY-e.MarqueeStartY) < 3 {
			if !e.MarqueeAdditive {
				e.ClearSelection()
			}
		}
		e.MarqueeBase = nil
		return true
	}
	return false
}

// activateNode selects a step, or completes a connection when 连线 is on.
func (e *Editor) activateNode(id string, mods ui.Modifiers) {
	if !e.ConnectMode {
		if mods&(ui.Shift|ui.Cmd) != 0 {
			e.ToggleNode(id)
		} else {
			e.SelectNode(id)
		}
		return
	}
	if e.ConnectFrom == "" {
		e.ConnectFrom = id
		return
	}
	if e.ConnectFrom != id {
		e.Connect(e.ConnectFrom, id)
	}
	e.ConnectFrom = ""
	e.ConnectMode = false
}

func (d *WorkflowDocument) findNodePtr(id string) *Node {
	for i := range d.Nodes {
		if d.Nodes[i].ID == id {
			return &d.Nodes[i]
		}
	}
	return nil
}

func (e *Editor) zoomOr1() float32 {
	if e.Zoom != 0 {
		return e.Zoom
	}
	return 1
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
