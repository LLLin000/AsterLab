package kit

import (
	"github.com/LLLin000/asterui/components"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Badge renders an AsterUI Badge forced onto the horizontal row optical center line.
func Badge(text string, variant ...components.BadgeVariant) ui.Element {
	return components.Badge(text, variant...).Style(s.AlignSelf(s.Center))
}
