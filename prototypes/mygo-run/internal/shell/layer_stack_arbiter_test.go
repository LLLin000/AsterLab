package shell

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestXC010_10TierEscapeUnwindOrderAndSingleConsume(t *testing.T) {
	arb := NewLayerStackArbiter()
	var log []string

	subViewOpen := true
	modalMainOpen := true

	arb.BeginFrame()
	arb.Register(LayerSpec{ID: "editor-find", Tier: TierEditorLocal, OnDismiss: func() bool {
		log = append(log, "editor-find")
		return true
	}}, true)
	arb.Register(LayerSpec{ID: "nous-composer", Tier: TierNousComposer, OnDismiss: func() bool {
		log = append(log, "nous-composer")
		return true
	}}, true)
	arb.Register(LayerSpec{ID: "settings", Tier: TierModalMain, BlocksCanvas: true, BlocksTooltip: true,
		OnDismiss: func() bool {
			if subViewOpen {
				subViewOpen = false
				log = append(log, "settings:subview")
				return true
			}
			modalMainOpen = false
			log = append(log, "settings:close")
			return true
		},
		StillOpen: func() bool { return modalMainOpen },
	}, true)
	arb.Register(LayerSpec{ID: "lightbox", Tier: TierLightbox, BlocksCanvas: true, BlocksTooltip: true, OnDismiss: func() bool {
		log = append(log, "lightbox")
		return true
	}}, true)
	arb.Register(LayerSpec{ID: "sync-conflict-modal", Tier: TierModalNested, BlocksCanvas: true, BlocksTooltip: true, OnDismiss: func() bool {
		log = append(log, "sync-conflict-modal")
		return true
	}}, true)
	arb.Register(LayerSpec{ID: "prep-pad", Tier: TierFloatingTool, BlocksTooltip: true, OnDismiss: func() bool {
		log = append(log, "prep-pad")
		return true
	}}, true)
	arb.Register(LayerSpec{ID: "context-menu", Tier: TierPopoverMenu, BlocksTooltip: true, OnDismiss: func() bool {
		log = append(log, "context-menu")
		return true
	}}, true)
	arb.Register(LayerSpec{ID: "plate-drag", Tier: TierTransientDrag, OnDismiss: func() bool {
		log = append(log, "plate-drag")
		return true
	}}, true)

	// Tier ①: IME composition must ALWAYS short-circuit.
	if arb.DispatchEscape(1, true) {
		t.Fatalf("IME composing must never consume Escape")
	}
	if len(log) != 0 {
		t.Fatalf("unexpected dismiss during IME composition: %v", log)
	}

	// Single-frame single-consume latch: calling twice with the same frameSeq only dismisses once.
	if !arb.DispatchEscape(2, false) {
		t.Fatalf("expected first Esc in frame 2 to dismiss top layer")
	}
	if arb.DispatchEscape(2, false) {
		t.Fatalf("second Esc in same frameSeq=2 must be latched out")
	}
	if len(log) != 1 || log[0] != "plate-drag" {
		t.Fatalf("expected only plate-drag dismissed in frame 2, got %v", log)
	}

	// Unwind remaining tiers in strict canonical order.
	for i := 0; i < 10; i++ {
		if _, ok := arb.UnwindTopOnEsc(false); !ok {
			break
		}
	}

	want := []string{
		"plate-drag",          // ② TierTransientDrag (70)
		"context-menu",        // ③ TierPopoverMenu (60)
		"prep-pad",            // ④ TierFloatingTool (50)
		"sync-conflict-modal", // ⑤ TierModalNested (40)
		"lightbox",            // ⑥ TierLightbox (30)
		"settings:subview",    // ⑦ TierModalMain (20) sub-view back-step
		"settings:close",      // ⑧ TierModalMain (20) close main modal
		"nous-composer",       // ⑨ TierNousComposer (15)
		"editor-find",         // ⑩ TierEditorLocal (10)
	}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("unexpected unwind order:\ngot:  %v\nwant: %v", log, want)
	}
}

func TestXC010_SameTierOpenSeqAndFocusRestoration(t *testing.T) {
	arb := NewLayerStackArbiter()
	arb.BeginFrame()
	arb.Register(LayerSpec{ID: "modal-a", Tier: TierModalNested, BlocksCanvas: true, BlocksTooltip: true}, true)
	arb.Register(LayerSpec{ID: "modal-b", Tier: TierModalNested, BlocksCanvas: true, BlocksTooltip: true}, true)

	// Within the same Tier, later OpenSeq must dismiss first even across rerender frames.
	if arb.TopID() != "modal-b" {
		t.Fatalf("expected newer modal-b on top, got %q", arb.TopID())
	}
	arb.BeginFrame()
	arb.Register(LayerSpec{ID: "modal-b", Tier: TierModalNested, BlocksCanvas: true, BlocksTooltip: true}, true)
	arb.Register(LayerSpec{ID: "modal-a", Tier: TierModalNested, BlocksCanvas: true, BlocksTooltip: true}, true)
	if arb.TopID() != "modal-b" {
		t.Fatalf("expected modal-b to retain higher OpenSeq across frames, got %q", arb.TopID())
	}

	// CaptureFocus must never overwrite the original anchor on rerender.
	arb.CaptureFocus("modal-b", FocusAnchor{EditorTabID: "tab-1", CaretByteOffset: 42})
	arb.CaptureFocus("modal-b", FocusAnchor{EditorTabID: "tab-other", CaretByteOffset: 99})

	var restoredTab string
	var restoredOffset int
	arb.SetRestoreCaret(func(tabID string, byteOffset int) bool {
		restoredTab = tabID
		restoredOffset = byteOffset
		return true
	})

	if !arb.RestoreFocusFor("modal-b", nil) {
		t.Fatalf("expected RestoreFocusFor to handle saved anchor")
	}
	if restoredTab != "tab-1" || restoredOffset != 42 {
		t.Fatalf("expected original anchor (tab-1, 42), got (%q, %d)", restoredTab, restoredOffset)
	}
	// Second restore is a no-op once consumed.
	if arb.RestoreFocusFor("modal-b", nil) {
		t.Fatalf("expected consumed anchor not to restore twice")
	}
}

func TestXC010_SyncModalsLayerStackRegistrationAndBlocking(t *testing.T) {
	s := &Shell{
		TodayDate: "2026-12-30",
		SyncConflicts: []SyncConflictItem{{
			RelPath:       "exp/tail.md",
			Title:         "长文档测试",
			LocalPreview:  "line1\nline2\nline3\nline4\nline5\nlocal-tail-90",
			RemotePreview: "line1\nline2\nline3\nline4\nline5\nremote-tail-85",
		}},
		SyncConflictModalOpen: true,
	}
	tt := ui.NewTesterWith(func() {
		s.RenderSplitView()
	}, 1280, 800, ui.TesterOptions{})
	tt.Frame()

	arb := s.layerArbiter()
	top, ok := arb.TopSpec()
	if !ok || top.ID != "sync-conflict-modal" || top.Tier != TierModalNested {
		t.Fatalf("expected sync-conflict-modal at TierModalNested on top, got ok=%v spec=%+v", ok, top)
	}
	if !arb.HasBlockingCanvas() || !arb.HasBlockingTooltip() {
		t.Fatalf("expected sync-conflict-modal to block canvas and tooltip")
	}

	// Verify UnwindTopOnEsc closes sync-conflict-modal cleanly.
	consumed, hit := s.UnwindTopOnEsc(false)
	if !hit || consumed != "sync-conflict-modal" {
		t.Fatalf("expected UnwindTopOnEsc to dismiss sync-conflict-modal, got id=%q hit=%v", consumed, hit)
	}
	if s.SyncConflictModalOpen {
		t.Fatalf("expected SyncConflictModalOpen=false after Esc unwind")
	}
}

func TestSyncConflict_DiffHunkShowsTailChangeWhenHeadMatches(t *testing.T) {
	local := "H1 标题\n第2行\n第3行\n第4行\n第5行\n第6行\n第7行\n最终读数：0.812"
	remote := "H1 标题\n第2行\n第3行\n第4行\n第5行\n第6行\n第7行\n最终读数：0.945"

	hunk := extractConflictDiffHunk(local, remote, 8)
	if hunk.FirstDiffLine != 8 {
		t.Fatalf("expected FirstDiffLine=8, got %d", hunk.FirstDiffLine)
	}
	if hunk.TotalHunks != 1 {
		t.Fatalf("expected TotalHunks=1, got %d", hunk.TotalHunks)
	}
	foundLocal, foundRemote := false, false
	for _, ln := range hunk.LocalLines {
		if ln.LineNo == 8 && ln.Kind == "removed" && ln.Text == "最终读数：0.812" {
			foundLocal = true
		}
	}
	for _, ln := range hunk.RemoteLines {
		if ln.LineNo == 8 && ln.Kind == "added" && ln.Text == "最终读数：0.945" {
			foundRemote = true
		}
	}
	if !foundLocal || !foundRemote {
		t.Fatalf("expected tail diff line 8 marked removed/added, got local=%+v remote=%+v", hunk.LocalLines, hunk.RemoteLines)
	}

	// Verify rendered modal surfaces the line-numbered diff header and tail values.
	s := &Shell{
		TodayDate: "2026-12-30",
		SyncConflicts: []SyncConflictItem{{
			RelPath:       "exp/tail_diff.md",
			Title:         "末尾差异实验",
			LocalPreview:  local,
			RemotePreview: remote,
		}},
		SyncConflictModalOpen: true,
	}
	tt := ui.NewTesterWith(func() {
		s.RenderSplitView()
	}, 1280, 800, ui.TesterOptions{})
	tt.Frame()

	for _, want := range []string{"首个差异：第 8 行（共 1 处）", "最终读数：0.812", "最终读数：0.945"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in rendered conflict modal; texts=%q", want, tt.Texts())
		}
	}
}
