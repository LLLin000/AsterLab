package kit

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
)

// FilterOption defines one selectable option within a FilterField.
type FilterOption struct {
	Value string
	Label string
}

// FilterField defines a filterable dimension in a Twenty/Plane-style FilterBar.
type FilterField struct {
	Key     string
	Label   string
	Options []FilterOption
}

// ActiveFilter represents one active Field=Value pill filter.
type ActiveFilter struct {
	FieldKey string
	Value    string
}

// SavedFilterView defines a reusable quick-view preset (e.g., "SPF 屏障", "密度预警").
type SavedFilterView struct {
	ID      string
	Label   string
	Filters []ActiveFilter
}

// FilterBarState holds search text, active multi-condition pills, and popover UI state.
type FilterBarState struct {
	Query       string
	Active      []ActiveFilter
	SavedViewID string
	pickerOpen  bool
	pickerField string
}

// HasFilter reports whether fieldKey=value is currently active.
func (s *FilterBarState) HasFilter(fieldKey, value string) bool {
	if s == nil {
		return false
	}
	for _, f := range s.Active {
		if f.FieldKey == fieldKey && f.Value == value {
			return true
		}
	}
	return false
}

// ToggleFilter adds or removes a Field=Value condition pill (clearing active SavedViewID).
func (s *FilterBarState) ToggleFilter(fieldKey, value string) {
	if s == nil {
		return
	}
	s.SavedViewID = ""
	for i, f := range s.Active {
		if f.FieldKey == fieldKey && f.Value == value {
			s.Active = append(s.Active[:i], s.Active[i+1:]...)
			return
		}
	}
	s.Active = append(s.Active, ActiveFilter{FieldKey: fieldKey, Value: value})
}

// ClearFilters removes all active condition pills and saved view selection.
func (s *FilterBarState) ClearFilters() {
	if s == nil {
		return
	}
	s.Active = nil
	s.SavedViewID = ""
}

// ApplySavedView installs a saved quick view's filter list onto FilterBarState.
func (s *FilterBarState) ApplySavedView(v SavedFilterView) {
	if s == nil {
		return
	}
	s.SavedViewID = v.ID
	if len(v.Filters) == 0 {
		s.Active = nil
		return
	}
	cp := make([]ActiveFilter, len(v.Filters))
	copy(cp, v.Filters)
	s.Active = cp
}

func resolveFilterLabels(fields []FilterField, f ActiveFilter) (fieldLbl, optLbl string) {
	fieldLbl, optLbl = f.FieldKey, f.Value
	for _, fd := range fields {
		if fd.Key != f.FieldKey {
			continue
		}
		fieldLbl = fd.Label
		for _, opt := range fd.Options {
			if opt.Value == f.Value {
				optLbl = opt.Label
				break
			}
		}
		break
	}
	return fieldLbl, optLbl
}

// FilterBar renders a composable Twenty/Plane-style search + saved quick views +
// removable multi-condition filter pills bar.
func FilterBar(key any, tok theme.Tokens, st *FilterBarState, fields []FilterField, savedViews []SavedFilterView, searchPlaceholder string) {
	c := ui.Current()
	if c == nil || st == nil {
		return
	}
	t := c.Theme()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	vw, _ := c.Size()
	narrow := isMobileContextViewport()

	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key(key).Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
			searchBox := ui.Box()
			if narrow {
				// TODO(mygo 1.0): .FillWidth is an attribute now: put s.FillWidth(…) in the element's Style, given a signal or a function of the state
				searchBox.FillWidth()
			} else {
				// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
				searchBox.Width(float32(tok.Spacing48) * 5.2)
			}
			searchBox.Children(func() {
				components.TextBox(&st.Query, components.TextBoxOptions{
					LeadingIcon: lucide.Search(),
				}).Placeholder(searchPlaceholder).FillWidth()
			})

			if len(savedViews) > 0 {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !narrow {
					// TODO(mygo 1.0): .Height(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.BorderStrong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(1), style.Height(t.Space(4)), style.Background(tok.BorderStrong))
				}
				for _, sv := range savedViews {
					sv := sv
					active := st.SavedViewID == sv.ID || (st.SavedViewID == "" && len(sv.Filters) == 0 && len(st.Active) == 0)
					variant := components.ButtonGhost
					if active {
						variant = components.ButtonToolbar
					}
					if components.Button(sv.Label, variant).FontFeatures("tnum").Clicked() {
						st.ApplySavedView(sv)
					}
				}
			}

			if len(fields) > 0 {
				addBtn := components.Button("+ 筛选", components.ButtonSecondary)
				if addBtn.Clicked() {
					st.pickerOpen = !st.pickerOpen
					if st.pickerField == "" {
						st.pickerField = fields[0].Key
					}
				}
				components.Popover(addBtn, &st.pickerOpen, func(panel ui.Element) {
					popW := float32(tok.Spacing48) * 6.8
					if vw > 0 && popW > vw-float32(tok.Spacing32) {
						popW = max(float32(tok.Spacing48)*5, vw-float32(tok.Spacing32))
					}
					panel.Column().Width(popW).Padding(float32(tok.Spacing8)).Gap(float32(tok.Spacing8))
					ApplyElevation(panel, tok, ElevationFloating)
					panel.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("组合条件筛选").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
							for _, fd := range fields {
								fd := fd
								var variant components.ButtonVariant = components.ButtonGhost
								if st.pickerField == fd.Key {
									variant = components.ButtonToolbar
								}
								if components.Button(fd.Label, variant).Clicked() {
									st.pickerField = fd.Key
								}
							}
						})
						// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
						for _, fd := range fields {
							if fd.Key != st.pickerField {
								continue
							}
							ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
								for _, opt := range fd.Options {
									opt := opt
									on := st.HasFilter(fd.Key, opt.Value)
									ListItem(fmt.Sprintf("fopt-%s-%s", fd.Key, opt.Value), tok, ListItemOptions{
										Title:    opt.Label,
										Selected: on,
										StartSlot: func() {
											ico := lucide.Circle()
											col := tok.TextMuted
											if on {
												ico = lucide.CircleCheck()
												col = tok.Accent
											}
											// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Icon(ico).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(col))
										},
										OnClick: func() {
											st.ToggleFilter(fd.Key, opt.Value)
										},
									})
								}
							})
						}
					})
				})
			}

			if len(st.Active) > 0 || st.Query != "" {
				if components.Button("清空筛选", components.ButtonGhost).Clicked() {
					st.Query = ""
					st.ClearFilters()
				}
			}
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(st.Active) > 0 {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("已启用条件：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				for idx, f := range st.Active {
					idx, f := idx, f
					fLbl, oLbl := resolveFilterLabels(fields, f)
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					chip := ui.ButtonBase().Key(fmt.Sprintf("fchip-%d-%s-%s", idx, f.FieldKey, f.Value)).
						Label(fmt.Sprintf("%s: %s", fLbl, oLbl)).
						Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.45)))
					chip.Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(fLbl+":").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.AccentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(oLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.AccentText), style.SingleLine(true))
							// TODO(mygo 1.0): .TextColor(tok.AccentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.X()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.AccentText))
						})
					})
					chip.OnClick(func() {
						st.ToggleFilter(f.FieldKey, f.Value)
					})
				}
			})
		}
	})
}
