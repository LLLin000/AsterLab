package asterdoc

import (
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

type asterMenu = kit.Menu
type asterMenuItem = kit.MenuItem

func asterContextMenu(target ui.Element, build func(m *asterMenu)) {
	var tok theme.Tokens
	if c := ui.Current(); c != nil {
		tok = theme.GetTokens(ui.Untrack(c.Theme))
		// Note: ui.Menu in MyGo v1.0.0-beta.14 accepts style.Attr only (no Element.Material hook),
		// so desktop menus use a translucent frosted surface + dark-mode TopLitBorder via craft.ContextMenu.
		if w := c.Size().Peek().Width; w == 0 || w >= 680 {
			if tok.Dark {
				tok.Surface = tok.Elevated.Alpha(0.88)
			} else {
				tok.Surface = tok.Surface.Alpha(0.86)
			}
		}
	} else {
		tok = theme.LightTokens()
		tok.Surface = tok.Surface.Alpha(0.86)
	}
	kit.ContextMenu(target, tok, build)
}
