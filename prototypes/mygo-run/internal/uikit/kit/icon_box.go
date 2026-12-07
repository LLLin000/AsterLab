package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// IconBox renders icon inside a fixed 24x24 transparent optical bounding box
// (scaled by tok.IconBoxSize) so varying SVG glyph aspect ratios stay optically aligned.
func IconBox(tok theme.Tokens, icon *ui.SVG, color s.Color) ui.Element {
	return IconBoxSized(tok, icon, float32(tok.IconBoxSize), float32(tok.IconMd), color)
}

// IconBoxSized renders icon centered inside a fixed boxSize x boxSize transparent frame.
func IconBoxSized(tok theme.Tokens, icon *ui.SVG, boxSize, iconSize float32, color s.Color) ui.Element {
	if boxSize <= 0 {
		boxSize = float32(tok.IconBoxSize)
	}
	if iconSize <= 0 {
		iconSize = float32(tok.IconMd)
	}
	box := ui.Box().Size(boxSize, boxSize).Style(s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if icon != nil {
		box.Children(func() {
			ui.Icon(icon).Size(iconSize, iconSize).Style(s.TextColor(color))
		})
	}
	return box
}
