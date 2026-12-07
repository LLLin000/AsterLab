// Package kit provides AsterLab's unified application-level UI primitives layered
// cleanly between theme tokens / AsterUI components and feature packages.
package kit

import (
	"github.com/LLLin000/asterui/craft"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// Elevation mirrors Zed GPUI's ElevationIndex for consistent surface hierarchy,
// shadows, borders, and dark-mode specular top highlights.
type Elevation = craft.Elevation

const (
	ElevationCanvas   = craft.LevelCanvas
	ElevationSurface  = craft.LevelSurface
	ElevationCard     = craft.LevelCard
	ElevationFloating = craft.LevelFloating
	ElevationModal    = craft.LevelModal
)

// ApplyElevation styles el according to its semantic elevation tier using theme tokens.
func ApplyElevation(el ui.Element, tok theme.Tokens, level Elevation) ui.Element {
	return craft.ApplyElevation(el, tok.Tokens, level)
}

// ApplyFocusRing adds a crisp accessible focus ring when keyboard-focused.
func ApplyFocusRing(el ui.Element, tok theme.Tokens) ui.Element {
	el.Style(s.FocusVisible(s.BorderWidth(2), s.BorderColor(tok.BorderFocused)))
	return el
}
