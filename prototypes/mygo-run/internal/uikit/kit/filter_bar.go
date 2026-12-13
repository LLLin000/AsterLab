package kit

import (
	"github.com/LLLin000/AsterUI/craft"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

type FilterOption = craft.FilterOption
type FilterField = craft.FilterField
type ActiveFilter = craft.ActiveFilter
type SavedFilterView = craft.SavedFilterView
type FilterBarState = craft.FilterBarState

// FilterBar renders AsterUI's Twenty/Plane-style search + multi-condition filter bar.
func FilterBar(tok theme.Tokens, st *FilterBarState, fields []FilterField, saved []SavedFilterView, searchPlaceholder string) ui.Element {
	return craft.FilterBar(tok.Tokens, st, fields, saved, searchPlaceholder)
}
