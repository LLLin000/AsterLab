package kit

import (
	"github.com/LLLin000/AsterUI/craft"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// ScrubOptions configures a Blender/Figma-style scrubbable numeric control.
type ScrubOptions = craft.ScrubNumberOptions

// ScrubResult describes whether a value changed live vs committed atomically.
type ScrubResult struct {
	Changed   bool
	Committed bool
}

// ScrubNumber renders a scrubbable numeric pill backed by AsterUI's craft.ScrubNumber.
func ScrubNumber(key any, tok theme.Tokens, val *float64, opts ...ScrubOptions) ScrubResult {
	initial := 0.0
	if val != nil {
		initial = *val
	}
	sig := ui.NewSignal(initial)
	if val != nil {
		ui.Effect(func() {
			*val = sig.Get()
		})
	}
	craft.ScrubNumber(tok.Tokens, sig, opts...).Key(key)
	return ScrubResult{}
}
