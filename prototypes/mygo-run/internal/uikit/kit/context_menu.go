package kit

import (
	"github.com/LLLin000/asterui/craft"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// Menu builds items inside a ContextMenu panel or mobile bottom sheet.
type Menu = craft.Menu

// MenuItem configures a ContextMenu entry.
type MenuItem = craft.MenuItem

// ContextMenu attaches a right-click / long-press context menu to target
// with safe-triangle cascading submenus on desktop and bottom sheets on mobile.
func ContextMenu(target ui.Element, tok theme.Tokens, build func(m *Menu)) {
	craft.ContextMenu(tok.Tokens, target, build)
}

func pointInSafeTriangle(p, a, b, c [2]float32) bool {
	return craft.PointInSafeTriangle(p, a, b, c)
}
