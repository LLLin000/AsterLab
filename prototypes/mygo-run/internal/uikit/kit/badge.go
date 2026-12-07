package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

// Badge renders a onevra Badge forced onto the horizontal row optical center line
// (fixing components.Badge's default AlignSelf(ui.Start) float when paired with buttons).
func Badge(text string, opts ...components.BadgeOptions) ui.Element {
	el := components.Badge(text, opts...)
	// TODO(mygo 1.0): .AlignSelf is an attribute now: put s.AlignSelf(…) in the element's Style, given a signal or a function of the state
	el.AlignSelf(s.Center)
	return el
}
