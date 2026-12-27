package kit

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestDarkroomLightboxSwipeDismissDoesNotLeaveStaleDragOffset(t *testing.T) {
	open := true
	st := &DarkroomLightboxState{Zoom: 1.0}
	rev := ui.NewSignal(0)

	tt := ui.NewTester(func() {
		_ = rev.Get()
		tok := theme.GetTokens(ui.Untrack(ui.Current().Theme))
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			DarkroomLightbox(tok, &open, st, DarkroomLightboxProps{
				Key:   "test-lb",
				Title: "Sample A1",
				RenderImage: func(zoom float32) {
					ui.Box().Style(style.Width(200), style.Height(150))
				},
				OnClose: func() {
					rev.Set(rev.Peek() + 1)
				},
			})
		})
	}, 400, 600)
	defer tt.Close()

	tt.Frame()
	if !open {
		t.Fatalf("expected lightbox open on initial frame")
	}

	// Swipe down beyond dismiss threshold (~96px on 600px viewport) to trigger Snap dismiss.
	tt.Drag(ui.Point{X: 200, Y: 250}, ui.Point{X: 200, Y: 480})
	tt.Frame()
	tt.Frame()

	if open {
		t.Fatalf("expected lightbox closed after downward swipe dismiss")
	}
	if st.DragOffset != (ui.Point{}) {
		t.Fatalf("expected st.DragOffset reset to {0,0} after swipe dismiss, got %+v", st.DragOffset)
	}

	// Reopen lightbox and verify DragOffset stays {0,0}.
	open = true
	rev.Set(rev.Peek() + 1)
	tt.Frame()
	tt.Frame()
	if st.DragOffset != (ui.Point{}) {
		t.Fatalf("expected st.DragOffset {0,0} on reopen, got %+v", st.DragOffset)
	}
}
