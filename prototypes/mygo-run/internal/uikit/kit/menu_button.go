package kit

import (
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func activeThemeTokens() theme.Tokens {
	if c := ui.Current(); c != nil {
		return theme.GetTokens(ui.Untrack(c.Theme))
	}
	return theme.LightTokens()
}

func applyMenuThemeStyle(m *ui.Menu, tok theme.Tokens) {
	shadow := s.Shadow(
		s.BoxShadow{Y: 2, Blur: 6, Color: tok.ShadowAmbient},
		s.BoxShadow{Y: 8, Blur: 26, Color: tok.ShadowAmbient},
	)
	if tok.Dark {
		shadow = s.Shadow(s.BoxShadow{Y: 10, Blur: 30, Color: tok.ShadowColor})
	}
	m.MaxWidth(360)
	m.Style(
		theme.AnchoredPopoverTransition(),
		s.Background(tok.Surface),
		tokens.TopLitBorder(tok.Tokens, 1),
		s.Radius(float32(tok.PanelRadius)),
		s.Padding(float32(tok.Spacing4)),
		s.MinWidth(180),
		s.Gap(2),
		s.TextColor(tok.Text),
		shadow,
	)
	m.ItemStyle(
		s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
		s.FontSize(float32(tok.TextData)),
	)
	m.SeparatorStyle(
		s.Height(1),
		s.Margin(float32(tok.Spacing4), float32(tok.Spacing8)),
		s.Background(tok.HairlineDivider),
	)
}

// PopoverMenuButton attaches a click-anchored popup menu to trigger styled with
// AsterLab's elevated surface tokens (Surface, TopLitBorder, PanelRadius,
// elevation shadow, and safe token spacing) across both root menus and submenus.
func PopoverMenuButton(trigger ui.Element, build func(m *ui.Menu)) ui.Element {
	if !trigger.Valid() || build == nil {
		return trigger
	}
	tok := activeThemeTokens()
	return trigger.PopoverMenuButton(func(m *ui.Menu) {
		applyMenuThemeStyle(m, activeThemeTokens())
		build(m)
	}, ui.PopoverMenuButtonOptions{
		Placement: ui.Placement{
			Side:   ui.SideBottom,
			Offset: float32(tok.Spacing4),
		},
	})
}
