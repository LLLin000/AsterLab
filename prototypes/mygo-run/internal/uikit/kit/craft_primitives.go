package kit

import (
	"fmt"
	"time"
	"unicode"

	"github.com/LLLin000/asterui/components"
	"github.com/LLLin000/asterui/craft"
	"github.com/LLLin000/asterui/icons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// MiddleTruncate shortens s to at most maxRunes Unicode runes while preserving both
// the leading identifier prefix and trailing well/FOV/extension suffix around '…'.
func MiddleTruncate(s string, maxRunes int) string {
	return craft.MiddleTruncate(s, maxRunes)
}

// ShortcutKeycaps renders tactile recessed keyboard shortcut keycaps using
// AsterUI's craft.ShortcutKeycaps.
func ShortcutKeycaps(tok theme.Tokens, keys ...string) ui.Element {
	return craft.ShortcutKeycaps(tok.Tokens, keys...)
}

// MorphButtonPhase represents the lifecycle state of a width-stable MorphActionButton.
type MorphButtonPhase uint8

const (
	MorphIdle MorphButtonPhase = iota
	MorphBusy
	MorphDone
)

// MorphActionState tracks the active phase and locked minimum width across transitions.
type MorphActionState struct {
	Phase      MorphButtonPhase
	PhaseSince time.Time
	lockedW    float32
}

// MorphActionOptions configures a width-stable MorphActionButton.
type MorphActionOptions struct {
	Key       any
	IdleLabel string
	BusyLabel string
	DoneLabel string
	IdleIcon  *ui.SVG
	BusyIcon  *ui.SVG
	DoneIcon  *ui.SVG
	Primary   bool
	MinWidth  float32
	OnClick   func()
}

func estimateLabelWidth(s string, fontSize float32) float32 {
	var w float32
	for _, r := range s {
		if r > unicode.MaxASCII {
			w += fontSize
		} else {
			w += fontSize * 0.6
		}
	}
	return w
}

// MorphActionButton renders a width-stable action button using IconMorph and tactile press feedback
// so Idle -> Busy -> Done transitions never jitter surrounding layout width.
func MorphActionButton(tok theme.Tokens, st *MorphActionState, opts MorphActionOptions) bool {
	c := ui.Current()
	if c == nil {
		return false
	}
	key := opts.Key
	if key == nil {
		key = "kit-morph-btn"
	}
	idleLbl := opts.IdleLabel
	if idleLbl == "" {
		idleLbl = "保存更改"
	}
	busyLbl := opts.BusyLabel
	if busyLbl == "" {
		busyLbl = "处理中…"
	}
	doneLbl := opts.DoneLabel
	if doneLbl == "" {
		doneLbl = "已完成"
	}

	btn := ui.ButtonBase().Key(key)
	if st == nil {
		st = &MorphActionState{}
	}

	lbl := idleLbl
	ico := opts.IdleIcon
	bg := tok.Elevated
	fg := tok.Text
	bd := tok.Border
	if opts.Primary {
		bg = tok.Accent
		fg = tok.AccentText
		bd = tok.Accent
	}
	switch st.Phase {
	case MorphBusy:
		lbl = busyLbl
		if opts.BusyIcon != nil {
			ico = opts.BusyIcon
		} else {
			ico = lucide.LoaderCircle()
		}
		bg = tok.SelectedRow
		fg = tok.TextMuted
		bd = tok.BorderStrong
	case MorphDone:
		lbl = doneLbl
		if opts.DoneIcon != nil {
			ico = opts.DoneIcon
		} else {
			ico = lucide.Check()
		}
		bg = tok.SuccessBg
		fg = tok.SuccessText
		bd = tok.Success
	}

	maxLblW := max(
		estimateLabelWidth(idleLbl, float32(tok.TextData)),
		max(
			estimateLabelWidth(busyLbl, float32(tok.TextData)),
			estimateLabelWidth(doneLbl, float32(tok.TextData)),
		),
	)
	minW := maxLblW + float32(tok.Spacing12)*2 + float32(tok.IconSm) + float32(tok.Spacing8)
	if opts.MinWidth > minW {
		minW = opts.MinWidth
	}
	if st.lockedW > minW {
		minW = st.lockedW
	}

	hoverBg := tok.ElementHover
	if opts.Primary {
		hoverBg = tok.AccentHover
	}
	btn.Style(
		style.MinWidth(minW),
		style.MinHeight(float32(tok.ButtonHeight)),
		style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(bg),
		style.BorderWidth(1),
		style.BorderColor(bd),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.When(st.Phase == MorphIdle, style.Hover(style.Background(hoverBg))),
	).
		Disabled(st.Phase == MorphBusy).
		Label(lbl)
	theme.ApplyTactilePress(btn)
	btn.Children(func() {
		content := ui.Row().Key("morph-content").
			Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).
			ContentTransition(theme.IconMorph())
		content.Children(func() {
			if ico != nil {
				ui.Icon(ico).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(fg), style.NoShrink(true))
			}
			ui.Text(lbl).
				Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(fg), style.SingleLine(true)).
				ContentTransition(theme.IconMorph())
		})
	})
	btn.OnClick(func() {
		if st.Phase == MorphIdle && opts.OnClick != nil {
			opts.OnClick()
		}
	})
	if b := btn.Bounds(); b.W > st.lockedW {
		st.lockedW = b.W
	}
	return false
}

// SlideConfirmState holds drag progress and confirmed lock state for SlideConfirm.
type SlideConfirmState struct {
	Confirmed   bool
	DragOffset  ui.Point
	Progress    float32 // 0..1 normalized progress along track
	dragging    bool
	pointerDown bool
	nudgeSeq    int
}

// Reset clears the confirmed lock and snaps the handle back to 0.
func (s *SlideConfirmState) Reset() {
	if s == nil {
		return
	}
	s.Confirmed = false
	s.DragOffset = ui.Point{}
	s.Progress = 0
	s.dragging = false
}

// SlideConfirmOptions configures an irreversible horizontal drag-to-confirm bar.
type SlideConfirmOptions struct {
	Key            any
	Label          string
	ConfirmedLabel string
	Danger         bool
	Threshold      float32 // default 0.82
	Width          float32 // 0 fills available width cleanly
	Disabled       bool
	OnConfirm      func()
}

const slideConfirmDefaultThreshold = float32(0.82)

// SlideConfirm renders a Topinspo-inspired recessed horizontal drag-to-confirm track.
// Releasing below threshold (82%) snaps back via spring; releasing >= threshold locks confirmed
// and returns true on the transition frame. Keyboard Enter/Space when focused also confirms accessibly.
func SlideConfirm(tok theme.Tokens, st *SlideConfirmState, opts SlideConfirmOptions) bool {
	c := ui.Current()
	if c == nil {
		return false
	}
	key := opts.Key
	if key == nil {
		key = "kit-slide-confirm"
	}
	track := ui.Row().Key(key)
	if st == nil {
		st = &SlideConfirmState{}
	}
	threshold := opts.Threshold
	if threshold <= 0 || threshold > 0.98 {
		threshold = slideConfirmDefaultThreshold
	}
	label := opts.Label
	if label == "" {
		label = "向右滑动确认操作"
	}
	confirmedLabel := opts.ConfirmedLabel
	if confirmedLabel == "" {
		confirmedLabel = "已锁定确认"
	}

	tone := tok.Warning
	if opts.Danger {
		tone = tok.Danger
	}

	trackH := float32(tok.ButtonHeight) + float32(tok.Spacing8)
	pad := float32(tok.Spacing4)
	handleSz := trackH - pad*2
	wAttr := style.Width(style.Fill)
	if opts.Width > 0 {
		wAttr = style.Width(opts.Width)
	}
	track.Style(
		wAttr,
		style.Height(trackH),
		style.Padding(pad),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(1),
		style.BorderColor(tok.Border),
		style.Align(style.Center),
		style.Overflow(style.Clip),
	)
	theme.ApplyRecessedWell(track, tok)

	trackW := track.Bounds().W
	if trackW <= 0 {
		if opts.Width > 0 {
			trackW = opts.Width
		} else {
			trackW = float32(tok.Spacing48) * 6
		}
	}
	maxTravel := trackW - pad*2 - handleSz
	if maxTravel < handleSz {
		maxTravel = handleSz
	}

	initOffset := st.DragOffset
	if st.Confirmed {
		initOffset = ui.Point{X: maxTravel}
		st.Progress = 1
	}
	dragSig := ui.NewSignal(initOffset)
	confirmedSig := ui.NewSignal(st.Confirmed)

	track.Children(func() {
		ui.Box().Key("slide-fill").
			Style(
				style.Position(style.Absolute),
				style.Top(0), style.Bottom(0), style.Left(0),
				style.Width(style.Fill),
				style.Background(tone.Alpha(0.20)),
				style.ClipInset(func() style.Inset {
					pct := dragSig.Get().X / maxTravel
					if pct < 0 {
						pct = 0
					} else if pct > 1 {
						pct = 1
					}
					st.Progress = pct
					return style.Inset{Right: (1 - pct) * 100, Percent: true}
				}),
			).
			IgnoreInput(true)

		ui.Row().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(0, handleSz+float32(tok.Spacing8))).IgnoreInput(true).Children(func() {
			ui.Text(func() string {
				if confirmedSig.Get() {
					return confirmedLabel
				}
				return label
			}).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.FontWeight(style.Bold),
				style.TextColor(func() style.Color {
					if confirmedSig.Get() {
						return tone
					}
					return tok.TextMuted
				}),
				style.SingleLine(true),
				style.Ellipsis("…"),
				style.MinWidth(0),
			)
		})

		handleRad := tok.InnerControlRadius(tok.Spacing4)
		handleBg := tok.Surface
		handleFg := tok.Text
		handleIcon := lucide.ChevronsRight()
		if st.Confirmed {
			handleBg = tone
			handleFg = tok.AccentText
			handleIcon = lucide.Check()
		}
		handle := ui.ButtonBase().Key("slide-handle").
			Style(
				style.Width(handleSz),
				style.Height(handleSz),
				style.Radius(handleRad),
				style.Background(handleBg),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderStrong),
				style.Align(style.Center),
				style.Justify(style.Center),
			).
			Focusable().
			Disabled(opts.Disabled).
			Label(label)
		ApplyFocusRing(handle, tok)

		if !st.Confirmed && !opts.Disabled {
			confirmNow := func() {
				st.Confirmed = true
				st.DragOffset = ui.Point{X: maxTravel}
				st.Progress = 1
				confirmedSig.Set(true)
				dragSig.Set(ui.Point{X: maxTravel})
				mygo.Haptics.Selection()
				if opts.OnConfirm != nil {
					opts.OnConfirm()
				}
			}
			handle.Draggable(dragSig, ui.DraggableOptions{
				Axis:  style.Horizontal,
				Rigid: true,
				Bounds: &ui.Rect{
					X: 0,
					W: maxTravel,
				},
				Snap: func(projected ui.Point) ui.Point {
					if maxTravel > 0 && projected.X/maxTravel >= threshold {
						return ui.Point{X: maxTravel}
					}
					return ui.Point{}
				},
				OnDragEnd: func(ui.Point) {
					if !st.Confirmed && maxTravel > 0 && dragSig.Peek().X/maxTravel >= threshold {
						confirmNow()
					}
				},
				Animation: theme.MotionSnappy,
			})
			handle.OnDragging(func(dragging bool) {
				st.dragging = dragging
				if !dragging && !st.Confirmed && maxTravel > 0 && dragSig.Peek().X/maxTravel >= threshold {
					confirmNow()
				}
			})
			handle.OnClick(func() {
				if !st.pointerDown && !st.dragging && !st.Confirmed {
					confirmNow()
				}
			})
			handle.OnKey(func(ev ui.KeyEvent) bool {
				if (ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace) && !st.Confirmed {
					confirmNow()
					return true
				}
				return false
			})
		} else {
			handle.Style(style.X(maxTravel))
		}

		handle.Children(func() {
			ui.Icon(handleIcon).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(handleFg))
		})
	})

	return false
}

// FloatingSelectionAction describes one action button inside FloatingSelectionBar.
type FloatingSelectionAction struct {
	ID      string
	Label   string
	Icon    *ui.SVG
	Primary bool
	Danger  bool
	OnClick func()
}

// FloatingSelectionBarProps configures FloatingSelectionBar.
type FloatingSelectionBarProps struct {
	Key        any
	Count      int
	UnitLabel  string
	Actions    []FloatingSelectionAction
	ClearLabel string
	OnClear    func()
}

// FloatingSelectionBar renders an elevated contextual selection toolbar with a NumericRoll
// selected count badge, action buttons, and a clear action. Returns zero Element when Count <= 0.
func FloatingSelectionBar(tok theme.Tokens, props FloatingSelectionBarProps) ui.Element {
	c := ui.Current()
	if c == nil || props.Count <= 0 {
		return ui.Element{}
	}
	key := props.Key
	if key == nil {
		key = "kit-floating-selection-bar"
	}
	unitLbl := props.UnitLabel
	if unitLbl == "" {
		unitLbl = "项已选"
	}
	clearLbl := props.ClearLabel
	if clearLbl == "" {
		clearLbl = "取消选择"
	}

	bar := ui.Row().Key(key).
		Style(style.Wrap(true), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), theme.FloatingBarTransition())
	ApplyElevation(bar, tok, ElevationFloating)

	innerRad := tok.InnerPanelRadius(tok.Spacing8)
	bar.Children(func() {
		// Selected count badge with mechanical NumericRoll.
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderSelected) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().
			Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.BorderSelected), style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d", props.Count).
				Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(tok.Accent), style.SingleLine(true)).ContentTransition(theme.NumericRoll(false))

			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(unitLbl).
				Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true))
		})

		// TODO(mygo 1.0): .Height(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(1), style.Height(float32(tok.Spacing16)), style.Background(tok.HairlineDivider))

		for idx, act := range props.Actions {
			act := act
			variant := components.ButtonSecondary
			fg := tok.Text
			if act.Primary {
				variant = components.ButtonPrimary
				fg = tok.AccentText
			} else if act.Danger {
				variant = components.ButtonGhost
				fg = tok.DangerText
			}
			ui.Box().Key(fmt.Sprintf("fsb-act-%d-%s", idx, act.ID)).Children(func() {
				var btn ui.Element
				if act.Icon != nil {
					btn = components.Button("", variant).Label(act.Label)
					btn.Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Icon(act.Icon).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(fg), style.NoShrink(true))
							ui.Text(act.Label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
						})
					})
				} else {
					btn = components.Button(act.Label, variant)
					if act.Danger {
						btn.Style(style.TextColor(tok.DangerText))
					}
				}
				btn.Style(style.Radius(innerRad))
				theme.ApplyTactilePress(btn)
				if act.OnClick != nil {
					btn.OnClick(act.OnClick)
				}
			})
		}

		if props.OnClear != nil {
			ui.Box().Key("fsb-clear").Children(func() {
				clr := components.Button(clearLbl, components.ButtonGhost).Style(style.Radius(innerRad))
				theme.ApplyTactilePress(clr)
				clr.OnClick(props.OnClear)
			})
		}
	})
	return bar
}

// SkeletonBlock renders a single token-backed placeholder block with rounded corners.
func SkeletonBlock(tok theme.Tokens, w, h, radius float32) ui.Element {
	c := ui.Current()
	if c == nil {
		return ui.Element{}
	}
	if radius <= 0 {
		radius = float32(tok.ControlRadius)
	}
	if h <= 0 {
		h = float32(tok.Spacing12)
	}
	wAttr := style.Width(style.Fill)
	if w > 0 {
		wAttr = style.Width(w)
	}
	return ui.Box().
		Style(wAttr, style.Height(h), style.Radius(radius), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle))
}

// SkeletonCard renders a structured loading placeholder card composed of SkeletonBlocks.
func SkeletonCard(tok theme.Tokens) ui.Element {
	c := ui.Current()
	if c == nil {
		return ui.Element{}
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)))
	ApplyElevation(card, tok, ElevationCard)
	card.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			SkeletonBlock(tok, float32(tok.IconBoxSize), float32(tok.IconBoxSize), float32(tok.ControlRadius))
			SkeletonBlock(tok, float32(tok.Spacing48)*3.0, float32(tok.Spacing16), float32(tok.ControlRadius))
			ui.Spacer()
			SkeletonBlock(tok, float32(tok.Spacing48), float32(tok.Spacing16), float32(tok.PillRadius))
		})
		// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		SkeletonBlock(tok, 0, float32(tok.Spacing12), float32(tok.ControlRadius))
		SkeletonBlock(tok, float32(tok.Spacing48)*4.5, float32(tok.Spacing12), float32(tok.ControlRadius))
		SkeletonBlock(tok, float32(tok.Spacing48)*3.2, float32(tok.Spacing12), float32(tok.ControlRadius))
	})
	return card
}

// EmptyStateProps configures EmptyStateCard with optional keyboard shortcut hints.
type EmptyStateProps struct {
	Icon        *ui.SVG
	Title       string
	Hint        string
	ActionLabel string
	Shortcuts   []string
	OnAction    func()
}

// EmptyStateCard renders a calm Topinspo-crafted empty state with a recessed icon well,
// clear title/hint, primary action button, and optional tactile ShortcutKeycaps.
func EmptyStateCard(tok theme.Tokens, props EmptyStateProps) ui.Element {
	c := ui.Current()
	if c == nil {
		return ui.Element{}
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing24), float32(tok.Spacing16)), style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing8)))
	ApplyElevation(card, tok, ElevationCard)
	card.Children(func() {
		if props.Icon != nil {
			well := ui.Box().
				Style(
					style.Width(float32(tok.Spacing32)+float32(tok.Spacing8)),
					style.Height(float32(tok.Spacing32)+float32(tok.Spacing8)),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Elevated),
					style.BorderWidth(1),
					style.BorderColor(tok.Border),
					style.Align(style.Center),
					style.Justify(style.Center),
				)
			theme.ApplyRecessedWell(well, tok)
			well.Children(func() {
				ui.Icon(props.Icon).Style(style.Width(float32(tok.IconLg)), style.Height(float32(tok.IconLg)), style.TextColor(tok.TextMuted))
			})
		}
		if props.Title != "" {
			ui.Text(props.Title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		}
		if props.Hint != "" {
			ui.Text(props.Hint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
		if props.ActionLabel != "" && props.OnAction != nil {
			btn := components.Button(props.ActionLabel, components.ButtonPrimary)
			theme.ApplyTactilePress(btn)
			btn.OnClick(props.OnAction)
		}
		if len(props.Shortcuts) > 0 {
			ShortcutKeycaps(tok, props.Shortcuts...)
		}
	})
	return card
}
