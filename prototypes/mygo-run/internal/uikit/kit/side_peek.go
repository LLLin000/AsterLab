package kit

import (
	"github.com/LLLin000/AsterUI/craft"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// SidePeekOptions configures a Linear/Twenty-style right slide-over inspector drawer
// on desktop that adapts into an Obsidian-style full-screen page on mobile (< 680dp).
type SidePeekOptions = craft.SidePeekOptions

// SidePeek renders a right-hand detail drawer keeping the left workspace visible on desktop,
// and an Obsidian-style SafeArea-aware full-screen page on mobile viewports (< 680dp).
func SidePeek(key any, tok theme.Tokens, open *bool, opts SidePeekOptions, body func()) {
	if open == nil {
		return
	}
	sig := ui.NewSignal(*open)
	ui.Effect(func() {
		*open = sig.Get()
	})
	_ = key
	craft.SidePeek(tok.Tokens, sig, opts, body)
}
