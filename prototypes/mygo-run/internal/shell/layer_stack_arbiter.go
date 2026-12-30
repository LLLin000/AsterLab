package shell

import (
	"sort"
	"sync"

	"github.com/egoist/mygo/ui"
)

// LayerTier defines the canonical Esc unwind priority ordering (XC-2026-010 §1.1–1.2).
// Higher values dismiss first. Tier ① (active IME composition) always short-circuits before
// any LayerTier entry is consulted.
type LayerTier uint8

const (
	TierEditorLocal   LayerTier = 10 // ⑩ 编辑器内联搜索高亮 / 多选区清除
	TierNousComposer  LayerTier = 15 // ⑨ AsterNous 子智能体钻取 / 追问跳过 / 流式停止
	TierModalMain     LayerTier = 20 // ⑦⑧ 主模态框：设置 / Ctrl+O / Ctrl+P / Ctrl+Shift+F / Tour
	TierLightbox      LayerTier = 30 // ⑥ 全屏媒体 / 图库 / SVG 灯箱
	TierModalNested   LayerTier = 40 // ⑤ 嵌套子模态：同步冲突 / 安全阻塞弹窗 / /login / /model / 插件详情
	TierFloatingTool  LayerTier = 50 // ④ 备料速记本 (Alt+M)
	TierPopoverMenu   LayerTier = 60 // ③ 右键 ContextMenu / [[双链]]悬浮卡 / @ 或 / 补全
	TierTransientDrag LayerTier = 70 // ② 快捷键录制 / 日历拖选 / XC-2026-005 内嵌块手势取消
)

// FocusAnchor captures the focus state when a layer transitions from closed to open,
// allowing deterministic restoration after dismissal (XC-2026-010 §1.3).
type FocusAnchor struct {
	Element         ui.Element
	EditorTabID     string
	CaretByteOffset int
}

// LayerSpec declares a dismissable overlay layer participating in canonical Esc arbitration.
type LayerSpec struct {
	ID            string
	Tier          LayerTier
	OpenSeq       uint64      // Monotonic sequence assigned on open transition; newer wins within a Tier
	BlocksTooltip bool        // true contributes to tooltip suppression
	BlocksCanvas  bool        // true freezes underlying canvas hover / selection
	OnDismiss     func() bool // returns true if Esc was consumed
	StillOpen     func() bool // optional predicate for multi-step unwind (e.g., sub-view back-step)
}

// LayerStackArbiter coordinates canonical 10-tier Esc unwinding, single-frame single-consume
// latching, blocking queries, and focus restoration across shell overlays (XC-2026-010).
type LayerStackArbiter struct {
	entries        []LayerSpec
	prevSeqByID    map[string]uint64
	seenThisFrame  map[string]bool
	anchors        map[string]FocusAnchor
	nextSeq        uint64
	lastConsumedID string
	lastFrameSeq   uint64
	focusFallback  func(FocusAnchor)
	restoreCaret   func(tabID string, byteOffset int) bool
}

// NewLayerStackArbiter constructs an initialized LayerStackArbiter.
func NewLayerStackArbiter() *LayerStackArbiter {
	return &LayerStackArbiter{
		prevSeqByID:   map[string]uint64{},
		seenThisFrame: map[string]bool{},
		anchors:       map[string]FocusAnchor{},
	}
}

// SetFocusFallback registers the host fallback when an anchor Element is invalid and no
// editor caret restoration handled the focus handoff.
func (a *LayerStackArbiter) SetFocusFallback(fn func(FocusAnchor)) {
	if a == nil {
		return
	}
	a.focusFallback = fn
}

// SetRestoreCaret registers the host callback for restoring an editor caret after dismissal.
func (a *LayerStackArbiter) SetRestoreCaret(fn func(tabID string, byteOffset int) bool) {
	if a == nil {
		return
	}
	a.restoreCaret = fn
}

// BeginFrame resets the frame registration slice while preserving OpenSeq values and
// FocusAnchors for layers that remained open from the previous frame.
func (a *LayerStackArbiter) BeginFrame() {
	if a == nil {
		return
	}
	// Preserve OpenSeq for layers that were active in the completed frame; prune stale anchors.
	nextPrev := make(map[string]uint64, len(a.entries))
	for _, e := range a.entries {
		nextPrev[e.ID] = e.OpenSeq
	}
	for id := range a.anchors {
		if _, ok := nextPrev[id]; !ok {
			delete(a.anchors, id)
		}
	}
	a.prevSeqByID = nextPrev
	a.seenThisFrame = map[string]bool{}
	a.entries = a.entries[:0]
}

// Register adds or removes a layer for the current frame.
// Within a frame, metadata updates keep the layer's OpenSeq stable.
func (a *LayerStackArbiter) Register(spec LayerSpec, open bool) {
	if a == nil || spec.ID == "" {
		return
	}
	if !open {
		for i := range a.entries {
			if a.entries[i].ID == spec.ID {
				a.entries = append(a.entries[:i], a.entries[i+1:]...)
				break
			}
		}
		delete(a.seenThisFrame, spec.ID)
		delete(a.prevSeqByID, spec.ID)
		return
	}

	for i := range a.entries {
		if a.entries[i].ID == spec.ID {
			spec.OpenSeq = a.entries[i].OpenSeq
			a.entries[i] = spec
			return
		}
	}
	if seq, existed := a.prevSeqByID[spec.ID]; existed && seq > 0 {
		spec.OpenSeq = seq
	} else {
		a.nextSeq++
		spec.OpenSeq = a.nextSeq
		a.prevSeqByID[spec.ID] = spec.OpenSeq
	}
	a.seenThisFrame[spec.ID] = true
	a.entries = append(a.entries, spec)
}

// CaptureFocus records the focus anchor on initial layer open.
// Calling CaptureFocus on subsequent rerender frames never overwrites an existing anchor.
func (a *LayerStackArbiter) CaptureFocus(layerID string, anchor FocusAnchor) {
	if a == nil || layerID == "" {
		return
	}
	if _, exists := a.anchors[layerID]; exists {
		return
	}
	a.anchors[layerID] = anchor
}

// AnchorFor returns the saved focus anchor for layerID, if present.
func (a *LayerStackArbiter) AnchorFor(layerID string) (FocusAnchor, bool) {
	if a == nil {
		return FocusAnchor{}, false
	}
	anc, ok := a.anchors[layerID]
	return anc, ok
}

// OrderedSpecs returns open layers sorted strictly in canonical unwind order
// (highest Tier first, breaking ties by highest OpenSeq first).
func (a *LayerStackArbiter) OrderedSpecs() []LayerSpec {
	if a == nil || len(a.entries) == 0 {
		return nil
	}
	out := make([]LayerSpec, len(a.entries))
	copy(out, a.entries)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tier != out[j].Tier {
			return out[i].Tier > out[j].Tier
		}
		return out[i].OpenSeq > out[j].OpenSeq
	})
	return out
}

// TopSpec returns the highest-priority currently open layer.
func (a *LayerStackArbiter) TopSpec() (LayerSpec, bool) {
	ordered := a.OrderedSpecs()
	if len(ordered) == 0 {
		return LayerSpec{}, false
	}
	return ordered[0], true
}

// TopID returns the ID of the highest-priority currently open layer, or "".
func (a *LayerStackArbiter) TopID() string {
	top, ok := a.TopSpec()
	if !ok {
		return ""
	}
	return top.ID
}

// HasOpen reports whether at least one layer is registered as open.
func (a *LayerStackArbiter) HasOpen() bool {
	return a != nil && len(a.entries) > 0
}

// HasBlockingCanvas reports whether any open layer blocks underlying canvas interaction.
func (a *LayerStackArbiter) HasBlockingCanvas() bool {
	if a == nil {
		return false
	}
	for _, e := range a.entries {
		if e.BlocksCanvas {
			return true
		}
	}
	return false
}

// HasBlockingTooltip reports whether any open layer suppresses underlying tooltips.
func (a *LayerStackArbiter) HasBlockingTooltip() bool {
	if a == nil {
		return false
	}
	for _, e := range a.entries {
		if e.BlocksTooltip {
			return true
		}
	}
	return false
}

// LastConsumedID returns the layer ID dismissed by the most recent DispatchEscape / UnwindTopOnEsc.
func (a *LayerStackArbiter) LastConsumedID() string {
	if a == nil {
		return ""
	}
	return a.lastConsumedID
}

// DispatchEscape enforces single-frame single-consume Esc unwinding across all open layers.
// Tier ① (imeComposing == true) always short-circuits without consuming Esc.
func (a *LayerStackArbiter) DispatchEscape(frameSeq uint64, imeComposing bool) bool {
	if a == nil || imeComposing || len(a.entries) == 0 {
		return false
	}
	if frameSeq != 0 && a.lastFrameSeq == frameSeq {
		return false
	}
	top, ok := a.TopSpec()
	if !ok {
		return false
	}
	consumed := true
	if top.OnDismiss != nil {
		consumed = top.OnDismiss()
	}
	if !consumed {
		return false
	}
	if frameSeq != 0 {
		a.lastFrameSeq = frameSeq
	}
	a.lastConsumedID = top.ID
	if top.StillOpen == nil || !top.StillOpen() {
		a.Register(LayerSpec{ID: top.ID}, false)
	}
	return true
}

// UnwindTopOnEsc is the coordinator helper that dismisses only the single highest-priority
// active layer (respecting IME composition) and returns its ID.
func (a *LayerStackArbiter) UnwindTopOnEsc(imeComposing bool) (consumedID string, ok bool) {
	if !a.DispatchEscape(0, imeComposing) {
		return "", false
	}
	return a.lastConsumedID, true
}

// RestoreFocusFor pops the saved FocusAnchor for layerID and restores focus in canonical order:
//  1. anchor.Element (if still valid)
//  2. anchor.EditorTabID + CaretByteOffset via restoreCaret callback
//  3. host focusFallback callback
//
// When ctx is non-nil, restoration is deferred via ctx.Post to run after unmount.
func (a *LayerStackArbiter) RestoreFocusFor(layerID string, ctx *ui.Context) bool {
	if a == nil || layerID == "" {
		return false
	}
	anchor, ok := a.anchors[layerID]
	if !ok {
		return false
	}
	delete(a.anchors, layerID)

	restoreFn := func() bool {
		if anchor.Element.Valid() {
			anchor.Element.Focus(ui.FocusOptions{NoRing: true})
			return true
		}
		if anchor.EditorTabID != "" && a.restoreCaret != nil && a.restoreCaret(anchor.EditorTabID, anchor.CaretByteOffset) {
			return true
		}
		if a.focusFallback != nil {
			a.focusFallback(anchor)
			return true
		}
		return false
	}
	if ctx != nil {
		ctx.Post(func() { _ = restoreFn() })
		return true
	}
	return restoreFn()
}

var (
	shellLayerArbitersMu sync.Mutex
	shellLayerArbiters   = map[*Shell]*LayerStackArbiter{}
)

// layerArbiter returns the canonical XC-2026-010 LayerStackArbiter attached to s.
func (s *Shell) layerArbiter() *LayerStackArbiter {
	if s == nil {
		return NewLayerStackArbiter()
	}
	shellLayerArbitersMu.Lock()
	defer shellLayerArbitersMu.Unlock()
	arb, ok := shellLayerArbiters[s]
	if !ok || arb == nil {
		arb = NewLayerStackArbiter()
		arb.SetFocusFallback(func(_ FocusAnchor) {
			if s.fallbackFocusEl.Valid() {
				s.fallbackFocusEl.Focus(ui.FocusOptions{NoRing: true})
			}
		})
		shellLayerArbiters[s] = arb
	}
	return arb
}

// UnwindTopOnEsc dismisses only the topmost layer managed by s's LayerStackArbiter,
// falling back to the legacy s.Layers stack when the arbiter has no active entries.
func (s *Shell) UnwindTopOnEsc(imeComposing bool) (consumedID string, ok bool) {
	if s == nil || imeComposing {
		return "", false
	}
	arb := s.layerArbiter()
	if id, hit := arb.UnwindTopOnEsc(false); hit {
		return id, true
	}
	topID := s.Layers.TopID()
	if s.Layers.DismissTop() {
		return topID, true
	}
	return "", false
}
