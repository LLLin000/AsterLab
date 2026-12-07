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
		tok = theme.GetTokens(c.Theme())
	} else {
		tok = theme.LightTokens()
	}
	kit.ContextMenu(target, tok, build)
}
