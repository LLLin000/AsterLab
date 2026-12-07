package kit

import (
	"github.com/LLLin000/asterui/craft"

	"asterlab-mygo-prototype/internal/theme"
)

// Keycap renders a single shortcut label or chord (e.g., "Ctrl+K" or "Ctrl+K / Ctrl+O")
// as clean keyboard keycap pills matching desktop IDE/notebook polish.
func Keycap(tok theme.Tokens, chord string) {
	craft.Keycap(tok.Tokens, chord)
}
