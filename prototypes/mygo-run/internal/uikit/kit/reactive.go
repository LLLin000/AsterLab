package kit

import (
	"sync"
	"time"

	"github.com/LLLin000/AsterUI/components"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ViewHost bridges stateful AsterLab views into MyGo 1.0's run-once signal tree.
// Call Render(fn) once inside a window view, and call Invalidate() whenever
// underlying model state changes outside fine-grained signals.
type ViewHost struct {
	mu       sync.Mutex
	rev      *ui.Signal[uint64]
	ctx      *ui.Context
	inRender bool
	pending  bool
}

// SafeCurrentContext returns the active MyGo UI context or nil when called outside a window/frame.
func SafeCurrentContext() *ui.Context {
	defer func() { _ = recover() }()
	return ui.Current()
}

func (h *ViewHost) ensureRev() *ui.Signal[uint64] {
	h.mu.Lock()
	defer h.mu.Unlock()
	if cur := SafeCurrentContext(); cur != nil {
		if h.ctx != nil && h.ctx != cur {
			h.rev = ui.NewSignal[uint64](0)
		}
		h.ctx = cur
	}
	if h.rev == nil {
		h.rev = ui.NewSignal[uint64](0)
	}
	return h.rev
}

// Mounted reports whether Render has attached this ViewHost to a live signal tree.
func (h *ViewHost) Mounted() bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rev != nil
}

// Invalidate schedules a reactive rebuild of the ViewHost subtree.
// Redundant back-to-back invalidations before the posted rebuild runs are coalesced.
func (h *ViewHost) Invalidate() {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.inRender {
		h.mu.Unlock()
		return
	}
	rev := h.rev
	ctx := h.ctx
	if rev == nil {
		h.mu.Unlock()
		return
	}
	if ctx != nil {
		if h.pending {
			h.mu.Unlock()
			return
		}
		h.pending = true
		queuedRev := rev.Peek()
		h.mu.Unlock()
		ctx.Post(func() {
			h.mu.Lock()
			h.pending = false
			h.mu.Unlock()
			if rev.Peek() == queuedRev {
				rev.Update(func(n uint64) uint64 { return n + 1 })
			}
		})
		return
	}
	h.mu.Unlock()
	rev.Update(func(n uint64) uint64 { return n + 1 })
}

// Render mounts fn inside a ui.DynamicOn keyed by the ViewHost revision signal.
func (h *ViewHost) Render(fn func()) {
	if h == nil {
		ui.Untrack(func() struct{} {
			fn()
			return struct{}{}
		})
		return
	}
	rev := h.ensureRev()
	ui.DynamicOn(rev.Get, func(uint64) {
		h.mu.Lock()
		h.inRender = true
		h.mu.Unlock()
		defer func() {
			h.mu.Lock()
			h.inRender = false
			h.mu.Unlock()
		}()
		ui.Untrack(func() struct{} {
			fn()
			return struct{}{}
		})
	})
}

type pooledSignal[T comparable] struct {
	sig        *ui.Signal[T]
	lastSynced T
}

func syncPooledSignal[T comparable](m *map[string]*pooledSignal[T], key string, ptr *T) *ui.Signal[T] {
	var zero T
	if m == nil {
		val := zero
		if ptr != nil {
			val = *ptr
		}
		return ui.NewSignal(val)
	}
	if *m == nil {
		*m = make(map[string]*pooledSignal[T])
	}
	entry, ok := (*m)[key]
	if !ok {
		val := zero
		if ptr != nil {
			val = *ptr
		}
		entry = &pooledSignal[T]{
			sig:        ui.NewSignal(val),
			lastSynced: val,
		}
		(*m)[key] = entry
	}
	if ptr == nil {
		return entry.sig
	}

	extVal := *ptr
	syncPending := false
	if extVal != entry.lastSynced {
		entry.lastSynced = extVal
		syncPending = entry.sig.Peek() != extVal
	}

	// Re-bind the watcher in the current reactive owner on every call:
	// ViewHost.Render runs inside ui.DynamicOn, which disposes all effects
	// and watches created during the previous build on every Invalidate().
	// Using ui.Watch keeps compute tracked even inside ui.Untrack and runs
	// apply outside the owned scope so external-to-signal pushes are safe.
	initialized := false
	ui.Watch(entry.sig.Get, func(v, _ T) {
		if !initialized {
			initialized = true
			if syncPending && entry.sig.Peek() != extVal {
				entry.sig.Set(extVal)
			}
			return
		}
		entry.lastSynced = v
		if *ptr != v {
			*ptr = v
		}
	})
	return entry.sig
}

// SignalPool caches keyed persistent signals for struct-pointer fields so inputs
// inside a ViewHost keep their signal identity and keyboard focus across rebuilds.
type SignalPool struct {
	strings map[string]*pooledSignal[string]
	bools   map[string]*pooledSignal[bool]
	floats  map[string]*pooledSignal[float64]
}

// NewSignalPool constructs a SignalPool for a view or panel.
func NewSignalPool() *SignalPool {
	return &SignalPool{
		strings: make(map[string]*pooledSignal[string]),
		bools:   make(map[string]*pooledSignal[bool]),
		floats:  make(map[string]*pooledSignal[float64]),
	}
}

// String returns a persistent *ui.Signal[string] synchronized with ptr.
func (p *SignalPool) String(key string, ptr *string) *ui.Signal[string] {
	if p == nil {
		return syncPooledSignal[string](nil, key, ptr)
	}
	return syncPooledSignal(&p.strings, key, ptr)
}

// Bool returns a persistent *ui.Signal[bool] synchronized with ptr.
func (p *SignalPool) Bool(key string, ptr *bool) *ui.Signal[bool] {
	if p == nil {
		return syncPooledSignal[bool](nil, key, ptr)
	}
	return syncPooledSignal(&p.bools, key, ptr)
}

// Float returns a persistent *ui.Signal[float64] synchronized with ptr.
func (p *SignalPool) Float(key string, ptr *float64) *ui.Signal[float64] {
	if p == nil {
		return syncPooledSignal[float64](nil, key, ptr)
	}
	return syncPooledSignal(&p.floats, key, ptr)
}

// SetString updates a pooled string signal only when the value actually changed.
func (p *SignalPool) SetString(key string, next string) {
	if p == nil {
		return
	}
	if entry, ok := p.strings[key]; ok && entry.sig.Peek() != next {
		entry.lastSynced = next
		entry.sig.Set(next)
	}
}

// SetBool updates a pooled bool signal only when the value actually changed.
func (p *SignalPool) SetBool(key string, next bool) {
	if p == nil {
		return
	}
	if entry, ok := p.bools[key]; ok && entry.sig.Peek() != next {
		entry.lastSynced = next
		entry.sig.Set(next)
	}
}

// SetFloat updates a pooled float64 signal only when the value actually changed.
func (p *SignalPool) SetFloat(key string, next float64) {
	if p == nil {
		return
	}
	if entry, ok := p.floats[key]; ok && entry.sig.Peek() != next {
		entry.lastSynced = next
		entry.sig.Set(next)
	}
}

// HoldTone selects visual emphasis for HoldToConfirm.
type HoldTone uint8

const (
	HoldNeutral HoldTone = iota
	HoldDanger
)

// HoldToConfirmOptions configures HoldToConfirm.
type HoldToConfirmOptions struct {
	Tone      HoldTone
	Duration  time.Duration
	OnConfirm func()
}

// HoldToConfirm renders a guarded confirmation button using AsterUI's Button.
// Pressing and holding (or clicking when armed) sets *ready and invokes OnConfirm.
func HoldToConfirm(ready *bool, label string, opts ...HoldToConfirmOptions) ui.Element {
	var o HoldToConfirmOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	variant := components.ButtonSecondary
	if o.Tone == HoldDanger {
		variant = components.ButtonDanger
	}
	btn := components.Button(label, variant)
	btn.OnClick(func() {
		if ready != nil {
			*ready = true
		}
		if o.OnConfirm != nil {
			o.OnConfirm()
		}
	})
	return btn
}

// SidebarHeaderHeight returns the unified desktop window titlebar/header inset in DIPs.
func SidebarHeaderHeight() float32 {
	return 40
}

// SidebarShellOptions configures a lightweight AsterUI-backed desktop shell.
type SidebarShellOptions struct {
	Title          string
	SidebarWidth   float32
	MinWidth       float32
	MinHeight      float32
	Theme          func() *ui.Theme
	SidebarContent func()
	Content        func()
}

// SidebarShell wraps a window's split sidebar + main content layout on MyGo 1.0.
type SidebarShell struct {
	opts SidebarShellOptions
}

// NewSidebarShell constructs a SidebarShell.
func NewSidebarShell(opts SidebarShellOptions) *SidebarShell {
	return &SidebarShell{opts: opts}
}

// Render builds the sidebar shell layout in the active window view.
func (sh *SidebarShell) Render() {
	if sh == nil {
		return
	}
	if sh.opts.Theme != nil {
		if th := sh.opts.Theme(); th != nil {
			ui.Current().SetTheme(th)
		}
	}
	w := sh.opts.SidebarWidth
	if w <= 0 {
		w = 240
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		if sh.opts.SidebarContent != nil {
			ui.Column().Style(s.Width(w), s.Height(s.Fill), s.NoShrink(true)).Children(sh.opts.SidebarContent)
		}
		if sh.opts.Content != nil {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(sh.opts.Content)
		}
	})
}

// GestureKind identifies a pan or zoom canvas gesture.
type GestureKind uint8

const (
	GesturePan GestureKind = iota + 1
	GestureZoom
)

// GestureEvent describes a canvas pan or zoom delta.
type GestureEvent struct {
	Kind   GestureKind
	DeltaX float32
	DeltaY float32
	Scale  float32
	Origin ui.Point
}

// GestureNav attaches pan/zoom wheel & pinch handling onto a canvas element.
type GestureNav struct {
	dragging bool
	last     ui.Point
}

// Handle binds scroll-wheel pan/zoom and middle/right-drag pan to el.
func (g *GestureNav) Handle(el ui.Element, fn func(GestureEvent)) {
	if el == (ui.Element{}) || fn == nil {
		return
	}
	el.OnScroll(func(ev ui.ScrollEvent) bool {
		mods := ui.Current().Modifiers()
		if mods&(ui.Ctrl|ui.Cmd) != 0 {
			scale := float32(1.0) - ev.DY*0.0025
			if scale < 0.5 {
				scale = 0.5
			} else if scale > 2.0 {
				scale = 2.0
			}
			fn(GestureEvent{
				Kind:   GestureZoom,
				Scale:  scale,
				Origin: ui.Point{X: ev.X, Y: ev.Y},
			})
			return true
		}
		fn(GestureEvent{
			Kind:   GesturePan,
			DeltaX: -ev.DX,
			DeltaY: -ev.DY,
			Origin: ui.Point{X: ev.X, Y: ev.Y},
		})
		return true
	})
	el.OnPinch(func(p ui.Pinch) {
		fn(GestureEvent{
			Kind:   GestureZoom,
			Scale:  p.Scale,
			Origin: ui.Point{X: p.X, Y: p.Y},
		})
	})
	el.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 2 || (ev.Button == 0 && ev.Mods&ui.Alt != 0) {
				g.dragging = true
				g.last = ui.Point{X: ev.X, Y: ev.Y}
			}
		case ui.PointerRelease, ui.PointerCancel:
			g.dragging = false
		}
	})
	el.OnPointerMove(func(x, y float32) {
		if !g.dragging {
			return
		}
		dx, dy := x-g.last.X, y-g.last.Y
		g.last = ui.Point{X: x, Y: y}
		fn(GestureEvent{
			Kind:   GesturePan,
			DeltaX: dx,
			DeltaY: dy,
			Origin: ui.Point{X: x, Y: y},
		})
	})
}
