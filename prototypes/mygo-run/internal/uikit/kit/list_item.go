package kit

import (
	"github.com/LLLin000/asterui/craft"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// ListItemOptions configures a standardized Zed-style row with StartSlot, main labels,
// persistent EndSlot, and zero-jitter HoverEndSlot swap.
type ListItemOptions = craft.ListItemOptions

// ListItem renders a unified selectable list row across file trees, command palettes,
// outline panels, and completion popups with consistent density, hover, and focus ring.
func ListItem(key any, tok theme.Tokens, opts ListItemOptions) ui.Element {
	return craft.ListItem(tok.Tokens, opts).Key(key)
}
