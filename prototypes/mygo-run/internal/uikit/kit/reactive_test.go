package kit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSignalPoolBoolSurvivesMultipleInvalidates(t *testing.T) {
	var vh ViewHost
	pool := NewSignalPool()
	open := false
	var sig *ui.Signal[bool]

	tt := ui.NewTester(func() {
		vh.Render(func() {
			sig = pool.Bool("dlg", &open)
			ui.Show(sig.Get, func() {
				ui.Text("dialog-open")
			})
		})
	}, 400, 200)
	tt.Frame()

	if sig == nil {
		t.Fatal("expected pooled bool signal to be initialized")
	}
	if open || sig.Peek() || tt.HasText("dialog-open") {
		t.Fatalf("expected initial closed state, open=%v sig=%v", open, sig.Peek())
	}

	// Open externally and invalidate 3 times.
	open = true
	for i := 0; i < 3; i++ {
		vh.Invalidate()
		tt.Frame()
		if !open || !sig.Peek() || !tt.HasText("dialog-open") {
			t.Fatalf("invalidate %d: expected open dialog, open=%v sig=%v", i+1, open, sig.Peek())
		}
	}

	// Simulate Escape/backdrop dismissal through the signal after multiple rebuilds.
	sig.Set(false)
	tt.Frame()
	if open {
		t.Fatalf("expected watcher to propagate sig.Set(false) back to *ptr, open=%v sig=%v", open, sig.Peek())
	}
	if tt.HasText("dialog-open") {
		t.Fatalf("expected dialog to hide after sig.Set(false)")
	}

	// Invalidate 3 more times — dialog must NEVER resurrect.
	for i := 0; i < 3; i++ {
		vh.Invalidate()
		tt.Frame()
		if open || sig.Peek() || tt.HasText("dialog-open") {
			t.Fatalf("post-dismiss invalidate %d: zombie resurrection detected, open=%v sig=%v", i+1, open, sig.Peek())
		}
	}

	// External reopen must still propagate cleanly to the signal.
	open = true
	vh.Invalidate()
	tt.Frame()
	if !sig.Peek() || !tt.HasText("dialog-open") {
		t.Fatalf("expected external reopen to propagate to sig, open=%v sig=%v", open, sig.Peek())
	}

	// Second dismiss cycle must also stay live.
	sig.Set(false)
	tt.Frame()
	if open || sig.Peek() {
		t.Fatalf("expected second dismiss to persist, open=%v sig=%v", open, sig.Peek())
	}
	vh.Invalidate()
	tt.Frame()
	if open || sig.Peek() || tt.HasText("dialog-open") {
		t.Fatalf("second dismiss zombie resurrection detected, open=%v sig=%v", open, sig.Peek())
	}

	if got := tt.OwnedWrites(); len(got) != 0 {
		t.Fatalf("expected zero owned writes, got %v", got)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("expected zero untracked reads, got %v", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Fatalf("expected zero static effects, got %v", got)
	}
}

func TestSignalPoolStringAndFloatSurviveMultipleInvalidates(t *testing.T) {
	var vh ViewHost
	pool := NewSignalPool()
	name := "init"
	vol := 1.5
	var strSig *ui.Signal[string]
	var fltSig *ui.Signal[float64]

	tt := ui.NewTester(func() {
		vh.Render(func() {
			strSig = pool.String("name", &name)
			fltSig = pool.Float("vol", &vol)
			ui.Text(strSig)
		})
	}, 400, 200)
	tt.Frame()

	if strSig == nil || fltSig == nil {
		t.Fatal("expected pooled string and float signals to be initialized")
	}

	// Trigger multiple rebuilds before user edits so the original owner is disposed.
	for i := 0; i < 3; i++ {
		vh.Invalidate()
		tt.Frame()
	}

	// Simulate user typing / scrubbing through the signals.
	strSig.Set("hello")
	fltSig.Set(42.25)
	tt.Frame()
	if name != "hello" || vol != 42.25 {
		t.Fatalf("expected edits to write back after rebuilds, got name=%q vol=%v", name, vol)
	}
	if !tt.HasText("hello") {
		t.Fatalf("expected UI bound to strSig to show hello, texts=%v", tt.Texts())
	}

	// Multiple subsequent rebuilds must preserve user edits.
	for i := 0; i < 3; i++ {
		vh.Invalidate()
		tt.Frame()
		if name != "hello" || strSig.Peek() != "hello" || vol != 42.25 || fltSig.Peek() != 42.25 {
			t.Fatalf("invalidate %d wiped edits: name=%q strSig=%q vol=%v fltSig=%v",
				i+1, name, strSig.Peek(), vol, fltSig.Peek())
		}
	}

	// External programmatic updates must still propagate cleanly to signals.
	name = "server"
	vol = 99.5
	vh.Invalidate()
	tt.Frame()
	if strSig.Peek() != "server" || fltSig.Peek() != 99.5 {
		t.Fatalf("expected external update to propagate, strSig=%q fltSig=%v", strSig.Peek(), fltSig.Peek())
	}
	if !tt.HasText("server") {
		t.Fatalf("expected UI bound to strSig to show server, texts=%v", tt.Texts())
	}

	// Edits after external update must keep writing back across rebuilds.
	strSig.Set("final")
	fltSig.Set(7.75)
	tt.Frame()
	if name != "final" || vol != 7.75 {
		t.Fatalf("expected post-external edits to write back, name=%q vol=%v", name, vol)
	}
	for i := 0; i < 2; i++ {
		vh.Invalidate()
		tt.Frame()
		if name != "final" || strSig.Peek() != "final" || vol != 7.75 || fltSig.Peek() != 7.75 {
			t.Fatalf("post-external invalidate %d wiped edits: name=%q strSig=%q vol=%v fltSig=%v",
				i+1, name, strSig.Peek(), vol, fltSig.Peek())
		}
	}

	if got := tt.OwnedWrites(); len(got) != 0 {
		t.Fatalf("expected zero owned writes, got %v", got)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("expected zero untracked reads, got %v", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Fatalf("expected zero static effects, got %v", got)
	}
}

func TestSignalPoolNilSafetyAndIdentity(t *testing.T) {
	var nilPool *SignalPool
	v := "abc"
	if got := nilPool.String("k", &v).Peek(); got != "abc" {
		t.Fatalf("nil pool String = %q, want abc", got)
	}
	b := true
	if got := nilPool.Bool("k", &b).Peek(); !got {
		t.Fatalf("nil pool Bool = %v, want true", got)
	}
	f := 3.5
	if got := nilPool.Float("k", &f).Peek(); got != 3.5 {
		t.Fatalf("nil pool Float = %v, want 3.5", got)
	}

	pool := NewSignalPool()
	s1 := pool.String("same", &v)
	s2 := pool.String("same", nil)
	if s1 != s2 {
		t.Fatal("expected pooled signal identity to remain stable")
	}
}
