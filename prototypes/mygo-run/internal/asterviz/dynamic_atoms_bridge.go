package asterviz

import (
	"strings"
	"sync"

	"github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/runtime"
	"github.com/LLLin000/AsterCore/docengine"
	"github.com/LLLin000/AsterCore/vizui/asterviz_atoms"
	"github.com/LLLin000/AsterUI/geo/interact"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// L3BlockRendererFunc mounts a native AsterLab L3 domain block (e.g. plate,
// serial_dilution, ratio_prep, standard_curve, wb_membrane, thermocycler) inside
// an AsterViz DocumentIR slot.
type L3BlockRendererFunc func(blockID, blockKind string, ctx asterviz_atoms.RenderCtx) ui.Element

// RuntimeEvalReader adapts *runtime.Runtime + live *docengine.Engine (via
// runtime.NewLiveDocAdapter) to satisfy asterviz_atoms.EvalReader.
type RuntimeEvalReader struct {
	mu      sync.RWMutex
	rt      *runtime.Runtime
	eng     *docengine.Engine
	adapter *runtime.AsterDocAdapter
}

// NewRuntimeEvalReader wraps rt, eng, and adapter into an EvalReader. If adapter
// is nil and eng is non-nil, runtime.NewLiveDocAdapter(eng) is constructed.
func NewRuntimeEvalReader(rt *runtime.Runtime, eng *docengine.Engine, adapter *runtime.AsterDocAdapter) *RuntimeEvalReader {
	if adapter == nil && eng != nil {
		adapter = runtime.NewLiveDocAdapter(eng)
	} else if adapter != nil && eng != nil {
		adapter.WithDocEngine(eng)
	}
	return &RuntimeEvalReader{
		rt:      rt,
		eng:     eng,
		adapter: adapter,
	}
}

// GetState reads a reactive state variable from the wrapped *runtime.Runtime.
func (r *RuntimeEvalReader) GetState(id string) (any, bool) {
	if r == nil || r.rt == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.rt.State != nil {
		if v, ok := r.rt.State[id]; ok {
			return v, true
		}
	}
	if r.rt.Doc != nil {
		for _, decl := range r.rt.Doc.StateDecls {
			if decl.ID == id {
				return decl.Value, true
			}
		}
	}
	return nil, false
}

// GetDerived reads a derived value from runtime.Runtime, falling back to the
// live docengine.EvalSnapshot.Derived map when available.
func (r *RuntimeEvalReader) GetDerived(id string) (any, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.rt != nil && r.rt.Derived != nil {
		if v, ok := r.rt.Derived[id]; ok {
			return v, true
		}
	}
	if r.eng != nil {
		if snap := r.eng.Snapshot(); snap != nil && snap.Derived != nil {
			if v, ok := snap.Derived[id]; ok {
				return v, true
			}
		}
	}
	return nil, false
}

// ReadDoc resolves "$doc.<id>.<field>" (or "<id>.<field>") read-only via the
// live runtime.AsterDocAdapter.
func (r *RuntimeEvalReader) ReadDoc(ref string) (any, bool) {
	if r == nil || r.adapter == nil {
		return nil, false
	}
	trimmed := strings.TrimSpace(ref)
	if trimmed == "" {
		return nil, false
	}
	if !strings.HasPrefix(trimmed, "$doc.") {
		trimmed = "$doc." + strings.TrimPrefix(trimmed, "doc.")
	}
	return r.adapter.ResolveRef(trimmed)
}

// Diagnostics returns formatted diagnostic messages from runtime.Runtime and
// the attached live docengine.Engine snapshot.
func (r *RuntimeEvalReader) Diagnostics() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []string
	if r.rt != nil {
		for _, d := range r.rt.Diagnostics {
			if strings.TrimSpace(d.Message) != "" {
				out = append(out, d.Message)
			} else if d.Code != "" {
				out = append(out, d.Code)
			}
		}
	}
	if r.eng != nil {
		if snap := r.eng.Snapshot(); snap != nil {
			for _, d := range snap.Diagnostics {
				if strings.TrimSpace(d.Summary) != "" {
					out = append(out, d.Summary)
				} else if strings.TrimSpace(d.Code) != "" {
					out = append(out, d.Code)
				}
			}
		}
	}
	return out
}

// AsterLabAtomHost satisfies asterviz_atoms.Host by routing actions, state
// updates, 60fps DragSession previews/commits, and native L3 blocks into
// AsterLab's live runtime.Runtime and docengine.Engine.
type AsterLabAtomHost struct {
	mu           sync.Mutex
	rt           *runtime.Runtime
	eng          *docengine.Engine
	ctrl         *interact.SessionController
	l3Renderer   L3BlockRendererFunc
	l3Registry   map[string]L3BlockRendererFunc
	mode         string
	author       string
	onAction     func(actionID string, payload map[string]any)
	onError      func(err error)
	activeDrags  map[string]*docengine.DragSession
	lastPreviews map[string]*docengine.EvalSnapshot
}

// NewAsterLabAtomHost constructs an AsterLabAtomHost wired to rt, eng, and an
// optional native L3 block renderer callback.
func NewAsterLabAtomHost(rt *runtime.Runtime, eng *docengine.Engine, l3Renderer L3BlockRendererFunc) *AsterLabAtomHost {
	return &AsterLabAtomHost{
		rt:           rt,
		eng:          eng,
		ctrl:         interact.NewSessionController(),
		l3Renderer:   l3Renderer,
		l3Registry:   map[string]L3BlockRendererFunc{},
		mode:         "design",
		author:       "human",
		activeDrags:  map[string]*docengine.DragSession{},
		lastPreviews: map[string]*docengine.EvalSnapshot{},
	}
}

// RegisterL3Block registers a custom renderer for a specific native L3 block kind.
func (h *AsterLabAtomHost) RegisterL3Block(blockKind string, fn L3BlockRendererFunc) {
	if h == nil || strings.TrimSpace(blockKind) == "" || fn == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.l3Registry == nil {
		h.l3Registry = map[string]L3BlockRendererFunc{}
	}
	h.l3Registry[strings.ToLower(strings.TrimSpace(blockKind))] = fn
}

// SetMode configures the docengine transaction mode ("design" | "run" | "review" | "notebook").
func (h *AsterLabAtomHost) SetMode(mode string) {
	if h == nil || strings.TrimSpace(mode) == "" {
		return
	}
	h.mu.Lock()
	h.mode = strings.TrimSpace(mode)
	h.mu.Unlock()
}

// OnAction installs a host callback invoked when DispatchAction fires.
func (h *AsterLabAtomHost) OnAction(fn func(actionID string, payload map[string]any)) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.onAction = fn
	h.mu.Unlock()
}

// OnError installs a host callback invoked on runtime/docengine errors.
func (h *AsterLabAtomHost) OnError(fn func(err error)) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.onError = fn
	h.mu.Unlock()
}

// LastPreview returns the latest ephemeral docengine.EvalSnapshot produced for bindingRef.
func (h *AsterLabAtomHost) LastPreview(bindingRef string) (*docengine.EvalSnapshot, bool) {
	if h == nil {
		return nil, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	snap, ok := h.lastPreviews[bindingRef]
	return snap, ok
}

// DispatchAction routes semantic action dispatches to docengine.Engine and/or runtime.Runtime.
func (h *AsterLabAtomHost) DispatchAction(actionID string, payload map[string]any) {
	if h == nil {
		return
	}
	h.mu.Lock()
	eng := h.eng
	rt := h.rt
	mode := h.mode
	author := h.author
	onAction := h.onAction
	onError := h.onError
	h.mu.Unlock()

	reportErr := func(err error) {
		if err != nil && onError != nil {
			onError(err)
		}
	}

	if eng != nil {
		switch strings.ToLower(strings.TrimSpace(actionID)) {
		case "docengine.undo", "undo":
			_, err := eng.Undo()
			reportErr(err)
		case "docengine.redo", "redo":
			_, err := eng.Redo()
			reportErr(err)
		case "set_rule_param", "docengine.set_rule_param":
			if key, ok := payload["key"].(string); ok && key != "" {
				if val, ok := payloadFloat(payload["value"]); ok {
					unit, _ := payload["unit"].(string)
					modID, _ := payload["module_id"].(string)
					_, err := eng.ApplyTx(docengine.TxRequest{
						ExpectRev: eng.Rev(),
						Author:    author,
						Mode:      mode,
						Commands: []docengine.TxCommand{
							docengine.SetRuleParamCmd{
								ModuleID: modID,
								Key:      key,
								Value:    asterdoc.QuantityVal{Value: val, Unit: unit},
							},
						},
					})
					reportErr(err)
				}
			}
		case "unpin_override", "docengine.unpin_override":
			plateID, _ := payload["plate_id"].(string)
			well, _ := payload["well"].(string)
			layer, _ := payload["layer"].(string)
			if plateID != "" && well != "" {
				_, err := eng.ApplyTx(docengine.TxRequest{
					ExpectRev: eng.Rev(),
					Author:    author,
					Mode:      mode,
					Commands: []docengine.TxCommand{
						docengine.UnpinOverrideCmd{PlateID: plateID, Well: well, Layer: layer},
					},
				})
				reportErr(err)
			}
		}
	}

	if rt != nil && strings.HasPrefix(actionID, "state.") {
		key := strings.TrimPrefix(actionID, "state.")
		if val, ok := payload["value"]; ok {
			_, err := rt.PatchStateValue(key, val, author)
			reportErr(err)
		}
	}

	if onAction != nil {
		onAction(actionID, payload)
	}
}

// SetState updates a declared state variable on runtime.Runtime.
func (h *AsterLabAtomHost) SetState(stateID string, value any) {
	if h == nil {
		return
	}
	h.mu.Lock()
	rt := h.rt
	author := h.author
	onError := h.onError
	h.mu.Unlock()
	if rt == nil {
		return
	}
	if _, err := rt.PatchStateValue(stateID, value, author); err != nil && onError != nil {
		onError(err)
	}
}

// DragHooks bridges interact.DragHooks[float64] directly to docengine.DragSession
// (BeginDrag -> Preview -> Commit / Cancel) so continuous scrubbing runs at 60fps
// and bumps docengine.Rev exactly once on release.
func (h *AsterLabAtomHost) DragHooks(bindingRef string) interact.DragHooks[float64] {
	paramKey, unit, isDocParam := parseDocParamBinding(bindingRef)
	stateID := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(bindingRef), "$state."), "state.")

	return interact.DragHooks[float64]{
		OnBegin: func(_ float64) {
			if h == nil {
				return
			}
			h.mu.Lock()
			eng := h.eng
			onError := h.onError
			h.mu.Unlock()
			if eng == nil || !isDocParam {
				return
			}
			ds, err := eng.BeginDrag("param:"+paramKey, eng.Rev())
			if err != nil {
				if onError != nil {
					onError(err)
				}
				return
			}
			h.mu.Lock()
			h.activeDrags[bindingRef] = ds
			h.mu.Unlock()
		},
		OnPreview: func(current float64) {
			if h == nil {
				return
			}
			h.mu.Lock()
			ds := h.activeDrags[bindingRef]
			onError := h.onError
			h.mu.Unlock()
			if ds == nil {
				return
			}
			snap, err := ds.Preview(docengine.SetRuleParamCmd{
				Key:   paramKey,
				Value: asterdoc.QuantityVal{Value: current, Unit: unit},
			})
			if err != nil {
				if onError != nil {
					onError(err)
				}
				return
			}
			h.mu.Lock()
			h.lastPreviews[bindingRef] = snap
			h.mu.Unlock()
		},
		OnCommit: func(_, final float64) {
			if h == nil {
				return
			}
			h.mu.Lock()
			ds := h.activeDrags[bindingRef]
			delete(h.activeDrags, bindingRef)
			eng := h.eng
			rt := h.rt
			mode := h.mode
			author := h.author
			onError := h.onError
			h.mu.Unlock()

			if ds != nil {
				if _, err := ds.Preview(docengine.SetRuleParamCmd{
					Key:   paramKey,
					Value: asterdoc.QuantityVal{Value: final, Unit: unit},
				}); err != nil && onError != nil {
					onError(err)
				}
				if _, err := ds.Commit(author, mode); err != nil && onError != nil {
					onError(err)
				}
				if rt != nil {
					_, _ = rt.Eval()
				}
				return
			}
			if isDocParam && eng != nil {
				if _, err := eng.ApplyTx(docengine.TxRequest{
					ExpectRev: eng.Rev(),
					Author:    author,
					Mode:      mode,
					Commands: []docengine.TxCommand{
						docengine.SetRuleParamCmd{
							Key:   paramKey,
							Value: asterdoc.QuantityVal{Value: final, Unit: unit},
						},
					},
				}); err != nil && onError != nil {
					onError(err)
				}
				if rt != nil {
					_, _ = rt.Eval()
				}
				return
			}
			if rt != nil && stateID != "" {
				if _, err := rt.PatchStateValue(stateID, final, author); err != nil && onError != nil {
					onError(err)
				}
			}
		},
		OnCancel: func(_ float64) {
			if h == nil {
				return
			}
			h.mu.Lock()
			ds := h.activeDrags[bindingRef]
			delete(h.activeDrags, bindingRef)
			delete(h.lastPreviews, bindingRef)
			h.mu.Unlock()
			if ds != nil {
				ds.Cancel()
			}
		},
	}
}

// RenderL3Block resolves registered native L3 domain block renderers into real MyGo ui.Elements.
func (h *AsterLabAtomHost) RenderL3Block(blockID, blockKind string, ctx asterviz_atoms.RenderCtx) ui.Element {
	if h == nil {
		return ui.Element{}
	}
	normKind := strings.ToLower(strings.TrimSpace(blockKind))
	h.mu.Lock()
	regFn := h.l3Registry[normKind]
	fallbackFn := h.l3Renderer
	h.mu.Unlock()

	if regFn != nil {
		return regFn(blockID, blockKind, ctx)
	}
	if fallbackFn != nil {
		return fallbackFn(blockID, blockKind, ctx)
	}
	switch normKind {
	case "plate", "serial_dilution", "ratio_prep", "standard_curve", "wb_membrane", "thermocycler":
		return renderNativeL3SlotBadge(ctx.Tok, blockID, normKind)
	default:
		return ui.Element{}
	}
}

// Controller returns the shared *interact.SessionController.
func (h *AsterLabAtomHost) Controller() *interact.SessionController {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctrl == nil {
		h.ctrl = interact.NewSessionController()
	}
	return h.ctrl
}

// RenderDynamicDocumentIR renders an AsterViz DocumentIR composing L1/L2 atoms
// and native L3 blocks backed by live runtime.Runtime + docengine.Engine +
// runtime.NewLiveDocAdapter.
func RenderDynamicDocumentIR(
	doc *ir.DocumentIR,
	rt *runtime.Runtime,
	eng *docengine.Engine,
	tok tokens.Tokens,
	density asterviz_atoms.Density,
	l3Renderer L3BlockRendererFunc,
	opts ...asterviz_atoms.RenderOption,
) ui.Element {
	adapter := runtime.NewLiveDocAdapter(eng)
	reader := NewRuntimeEvalReader(rt, eng, adapter)
	host := NewAsterLabAtomHost(rt, eng, l3Renderer)
	allOpts := make([]asterviz_atoms.RenderOption, 0, len(opts)+1)
	allOpts = append(allOpts, asterviz_atoms.WithDensity(density))
	allOpts = append(allOpts, opts...)
	return asterviz_atoms.RenderDocumentIR(doc, tok, reader, host, allOpts...)
}

func renderNativeL3SlotBadge(tok tokens.Tokens, blockID, blockKind string) ui.Element {
	return ui.Row().
		Key("l3-slot:"+blockKind+":"+blockID).
		Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(float32(tok.Spacing8)),
			s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.Fill1),
		).
		Children(func() {
			ui.Text(blockKind).Style(
				s.FontSize(float32(tok.TextData)),
				s.FontWeight(s.Semibold),
				s.TextColor(tok.Text),
				s.SingleLine(true),
			)
			ui.Text(blockID).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontFeatures("tnum"),
				s.TextColor(tok.TextMuted),
				s.SingleLine(true),
			)
		})
}

func parseDocParamBinding(bindingRef string) (key string, unit string, ok bool) {
	ref := strings.TrimSpace(bindingRef)
	switch {
	case strings.HasPrefix(ref, "$doc.param."):
		return strings.TrimPrefix(ref, "$doc.param."), "", true
	case strings.HasPrefix(ref, "doc.param."):
		return strings.TrimPrefix(ref, "doc.param."), "", true
	case strings.HasPrefix(ref, "$param."):
		return strings.TrimPrefix(ref, "$param."), "", true
	case strings.HasPrefix(ref, "@param."):
		return strings.TrimPrefix(ref, "@param."), "", true
	case strings.HasPrefix(ref, "param:"):
		return strings.TrimPrefix(ref, "param:"), "", true
	default:
		return "", "", false
	}
}

func payloadFloat(raw any) (float64, bool) {
	switch x := raw.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint64:
		return float64(x), true
	default:
		return 0, false
	}
}
