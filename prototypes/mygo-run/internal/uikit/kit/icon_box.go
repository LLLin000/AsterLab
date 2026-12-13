package kit

import (
	"github.com/LLLin000/AsterUI/craft"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// IconBox renders icon inside a fixed 24x24 transparent optical bounding box
// (scaled by tok.IconBoxSize) so varying SVG glyph aspect ratios stay optically aligned.
func IconBox(tok theme.Tokens, icon *ui.SVG, color s.Color) ui.Element {
	return craft.IconBox(tok.Tokens, icon, color)
}

// IconBoxSized renders icon centered inside a fixed boxSize x boxSize transparent frame.
func IconBoxSized(tok theme.Tokens, icon *ui.SVG, boxSize, iconSize float32, color s.Color) ui.Element {
	return craft.IconBoxSized(tok.Tokens, icon, boxSize, iconSize, color)
}
