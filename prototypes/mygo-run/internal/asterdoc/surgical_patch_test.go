package asterdoc

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestXC001_UpstreamPatchPreservesCaret(t *testing.T) {
	initial := "<step id=\"s1\" duration=\"10m\">\n第一步：孵育细胞\n</step>\n\n下游正文：正在记录观察结果 XYZ\n"
	buf := editor.NewBuffer(initial)
	st := &editor.State{Buffer: buf}

	tt := ui.NewTester(func() {
		editor.View(st)
	}, 800, 600)
	defer tt.Close()

	origCaret := strings.Index(initial, "XYZ")
	if origCaret < 0 {
		t.Fatal("marker XYZ not found")
	}
	st.Select(origCaret, origCaret+3)
	tt.Frame()

	updated := strings.Replace(initial, `duration="10m"`, `duration="120m"`, 1)
	wantDelta := len(updated) - len(initial) // +1 byte
	applied, delta := applySurgicalTextPatchToBuffer(st.Buffer, updated, PatchUndoLocal, "live_calendar", "调整步骤时长")
	if !applied || delta != wantDelta {
		t.Fatalf("applySurgicalTextPatchToBuffer = (%v, %d), want (true, %d)", applied, delta, wantDelta)
	}
	tt.Frame()

	if st.Buffer != buf {
		t.Fatal("expected *editor.Buffer pointer identity preserved")
	}
	if got := st.Buffer.UndoName(); got != "调整步骤时长" {
		t.Fatalf("UndoName() = %q, want %q", got, "调整步骤时长")
	}
	sel := ui.Untrack(st.Selection)
	if sel.Start() != origCaret+wantDelta || sel.End() != origCaret+3+wantDelta {
		t.Fatalf("selection shifted to [%d, %d), want [%d, %d)", sel.Start(), sel.End(), origCaret+wantDelta, origCaret+3+wantDelta)
	}
	if got := ui.Untrack(st.SelectedText); got != "XYZ" {
		t.Fatalf("SelectedText() = %q, want %q", got, "XYZ")
	}
	if !utf8.ValidString(st.Buffer.String()) || strings.ContainsRune(st.Buffer.String(), utf8.RuneError) {
		t.Fatalf("buffer contains invalid UTF-8 after surgical patch: %q", st.Buffer.String())
	}
}

func TestXC001_IMEQueueMergeZeroDataLoss(t *testing.T) {
	t.Run("disjoint_multi_origin_merge", func(t *testing.T) {
		base := "<step id=\"s1\" duration=\"10m\">\n步骤说明\n</step>\n\n下游记录：\nstatus: draft\n"
		buf := editor.NewBuffer(base)
		entry := &liveEditorEntry{
			state:      &editor.State{Buffer: buf},
			syncedText: base,
		}

		// Queue two external updates from distinct origins while IME is composing.
		ext1 := strings.Replace(base, `duration="10m"`, `duration="25m"`, 1)
		ext2 := strings.Replace(ext1, "status: draft", "status: ready", 1)
		enqueuePendingExternalPatch(entry, base, ext1, PatchUndoRemote, "live_calendar", "调整步骤时长")
		enqueuePendingExternalPatch(entry, ext1, ext2, PatchUndoRemote, "run", "切换实验阶段")
		if !entry.hasPendingExternal || len(entry.pendingPatches) != 2 {
			t.Fatalf("expected 2 queued external patches, got %d (has=%v)", len(entry.pendingPatches), entry.hasPendingExternal)
		}

		// Simulate user committing Chinese IME text between the two external ranges.
		imeInsertAt := strings.Index(base, "下游记录：\n") + len("下游记录：\n")
		buf.Edit(editor.Edit{Start: imeInsertAt, End: imeInsertAt, Text: "完成细胞接种\n"})

		applied, merged, conflict, finalText := flushPendingExternalPatches(entry)
		if !applied || !merged || conflict {
			t.Fatalf("flushPendingExternalPatches = (applied=%v, merged=%v, conflict=%v), want (true, true, false)", applied, merged, conflict)
		}
		if entry.hasPendingExternal || len(entry.pendingPatches) != 0 {
			t.Fatal("expected pending queue drained after flush")
		}
		for _, want := range []string{`duration="25m"`, "完成细胞接种", "status: ready"} {
			if !strings.Contains(finalText, want) {
				t.Fatalf("merged text missing %q: %q", want, finalText)
			}
		}
		if !utf8.ValidString(finalText) {
			t.Fatalf("merged text is not valid UTF-8: %q", finalText)
		}
	})

	t.Run("coalesce_same_origin", func(t *testing.T) {
		base := "duration: 10m\n"
		entry := &liveEditorEntry{
			state:      &editor.State{Buffer: editor.NewBuffer(base)},
			syncedText: base,
		}
		enqueuePendingExternalPatch(entry, base, "duration: 15m\n", PatchUndoRemote, "live_calendar", "调整步骤时长")
		enqueuePendingExternalPatch(entry, "duration: 15m\n", "duration: 30m\n", PatchUndoRemote, "live_calendar", "调整步骤时长")
		if len(entry.pendingPatches) != 1 {
			t.Fatalf("expected coalesced queue len 1, got %d", len(entry.pendingPatches))
		}
		applied, _, _, finalText := flushPendingExternalPatches(entry)
		if !applied || finalText != "duration: 30m\n" {
			t.Fatalf("flush got (%v, %q), want (true, %q)", applied, finalText, "duration: 30m\n")
		}
	})

	t.Run("overlapping_preserves_user_ime_text", func(t *testing.T) {
		base := "step duration=10m\n"
		buf := editor.NewBuffer(base)
		entry := &liveEditorEntry{
			state:      &editor.State{Buffer: buf},
			syncedText: base,
		}
		ext := "step duration=25m\n"
		enqueuePendingExternalPatch(entry, base, ext, PatchUndoRemote, "live_calendar", "调整步骤时长")
		// User IME commit touches the exact same bytes ("10m" -> "45m").
		idx := strings.Index(base, "10m")
		buf.Edit(editor.Edit{Start: idx, End: idx + 3, Text: "45m"})

		applied, _, conflict, _ := flushPendingExternalPatches(entry)
		if applied || !conflict {
			t.Fatalf("expected conflict skipping stale external patch, got applied=%v conflict=%v", applied, conflict)
		}
		if got := buf.String(); got != "step duration=45m\n" {
			t.Fatalf("user IME commit overwritten: got %q", got)
		}
	})
}

func TestXC001_UnifiedUndoRedoInterleaved(t *testing.T) {
	initial := "duration: 10m\nbody: "
	buf := editor.NewBuffer(initial)

	// Step A: user types text.
	buf.EndGroup()
	buf.Transact(func() {
		buf.NameStep("Typing")
		buf.Edit(editor.Edit{Start: buf.Len(), End: buf.Len(), Text: "正文A"})
	})
	afterA := buf.String()

	// Step B: external surface adjusts duration (PatchUndoLocal).
	afterBWant := strings.Replace(afterA, "duration: 10m", "duration: 30m", 1)
	if applied, _ := applySurgicalTextPatchToBuffer(buf, afterBWant, PatchUndoLocal, "live_calendar", "调整步骤时长"); !applied {
		t.Fatal("expected Step B patch applied")
	}
	afterB := buf.String()

	// Step C: user types more text.
	buf.EndGroup()
	buf.Transact(func() {
		buf.NameStep("Typing")
		buf.Edit(editor.Edit{Start: buf.Len(), End: buf.Len(), Text: " -> 正文C"})
	})
	afterC := buf.String()

	// Remote passive sync on a disjoint line must NOT enter undo stack or clobber A/B/C.
	remoteAfter := afterC + "\n# remote-note"
	if applied, _ := applySurgicalTextPatchToBuffer(buf, remoteAfter, PatchUndoRemote, "fsnotify", ""); !applied {
		t.Fatal("expected remote patch applied")
	}

	// Undo C -> B -> A while preserving remote-note.
	if !buf.Undo() {
		t.Fatal("undo C failed")
	}
	if got := buf.String(); got != afterB+"\n# remote-note" {
		t.Fatalf("after undo C got %q, want %q", got, afterB+"\n# remote-note")
	}
	if got := buf.UndoName(); got != "调整步骤时长" {
		t.Fatalf("UndoName before undo B = %q, want %q", got, "调整步骤时长")
	}
	if !buf.Undo() {
		t.Fatal("undo B failed")
	}
	if got := buf.String(); got != afterA+"\n# remote-note" {
		t.Fatalf("after undo B got %q, want %q", got, afterA+"\n# remote-note")
	}
	if !buf.Undo() {
		t.Fatal("undo A failed")
	}
	if got := buf.String(); got != initial+"\n# remote-note" {
		t.Fatalf("after undo A got %q, want %q", got, initial+"\n# remote-note")
	}

	// Redo A -> B -> C.
	if !buf.Redo() || buf.String() != afterA+"\n# remote-note" {
		t.Fatalf("redo A mismatch: %q", buf.String())
	}
	if got := buf.RedoName(); got != "调整步骤时长" {
		t.Fatalf("RedoName before redo B = %q, want %q", got, "调整步骤时长")
	}
	if !buf.Redo() || buf.String() != afterB+"\n# remote-note" {
		t.Fatalf("redo B mismatch: %q", buf.String())
	}
	if !buf.Redo() || buf.String() != remoteAfter {
		t.Fatalf("redo C mismatch: %q", buf.String())
	}
}

func TestXC001_UTF8RuneSafety(t *testing.T) {
	cases := []struct {
		name string
		base string
		next string
	}{
		{"cjk_shared_lead", "实验中状态", "实验你状态"},
		{"cjk_shared_trail", "前\u4e2d后", "前\u4f2d后"},
		{"emoji_shared_3_bytes", "进度 😀 正常", "进度 😁 正常"},
		{"zwj_emoji", "操作 👨‍🔬 完毕", "操作 👩‍🔬 完毕"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buf := editor.NewBuffer(tc.base)
			applied, _ := applySurgicalTextPatchToBuffer(buf, tc.next, PatchUndoRemote, "external_sync", "")
			if !applied {
				t.Fatalf("expected surgical patch applied for %q -> %q", tc.base, tc.next)
			}
			got := buf.String()
			if got != tc.next {
				t.Fatalf("buffer = %q, want %q", got, tc.next)
			}
			if !utf8.ValidString(got) || strings.ContainsRune(got, utf8.RuneError) {
				t.Fatalf("buffer contains replacement rune / invalid UTF-8: %q", got)
			}
		})
	}
}
