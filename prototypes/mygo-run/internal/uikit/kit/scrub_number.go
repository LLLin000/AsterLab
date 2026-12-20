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
// Persist mutations via ScrubOptions.OnCommit (which receives from/to after *val is updated).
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
	var o ScrubOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	userCommit := o.OnCommit
	o.OnCommit = func(from, to float64) {
		if val != nil {
			*val = to
		}
		if userCommit != nil {
			userCommit(from, to)
		}
	}
	craft.ScrubNumber(tok.Tokens, sig, o).Key(key)
	return ScrubResult{}
}
