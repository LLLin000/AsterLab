package kit

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
)

// MiddleTruncate shortens s to at most maxRunes Unicode runes while preserving both
// the leading identifier prefix and trailing well/FOV/extension suffix around '…'.
func MiddleTruncate(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes == 1 {
		return "…"
	}
	if maxRunes == 2 {
		return string(runes[:1]) + "…"
	}
	avail := maxRunes - 1
	prefixLen := (avail + 1) / 2
	suffixLen := avail - prefixLen

	// Keep file extension + immediate identifier token intact when a short extension exists.
	extLen := 0
	for i := len(runes) - 1; i >= 0 && len(runes)-i <= 10; i-- {
		if runes[i] == '.' {
			extLen = len(runes) - i
			break
		}
	}
	if extLen > 0 && suffixLen < extLen+4 && avail > extLen+8 {
		suffixLen = min(avail-4, extLen+5)
		prefixLen = avail - suffixLen
	}
	return string(runes[:prefixLen]) + "…" + string(runes[len(runes)-suffixLen:])
}

// ShortcutKeycaps renders tactile recessed keyboard shortcut keycaps using
// theme.ApplyRecessedWell, tabular numerals (tnum), and concentric inner radii.
func ShortcutKeycaps(tok theme.Tokens, keys ...string) ui.Element {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	row := ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true))
	row.Children(func() {
		pad := tok.Spacing4 / 2
		capRad := tok.InnerControlRadius(pad)
		for _, raw := range keys {
			k := strings.TrimSpace(raw)
			if k == "" {
				continue
			}
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(capRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			capBox := ui.Row().
				Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(capRad), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Justify(style.Center))
			theme.ApplyRecessedWell(capBox, tok)
			capBox.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(k).
					Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true))
			})
		}
	})
	return row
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st == nil {
		// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
		st = ui.Local(btn, "morph-state", func() MorphActionState { return MorphActionState{} })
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

	// TODO(mygo 1.0): .Center is an attribute now: put s.Center(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .MinHeight is an attribute now: put s.MinHeight(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
	btn.MinWidth(minW).
		MinHeight(float32(tok.ButtonHeight)).
		Padding(float32(tok.Spacing4), float32(tok.Spacing12)).
		Radius(float32(tok.ControlRadius)).
		Background(bg).
		Border(1, bd).
		Center().
		Disabled(st.Phase == MorphBusy).
		Label(lbl)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if btn.Hovered() && st.Phase == MorphIdle {
		if opts.Primary {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			btn.Background(tok.AccentHover)
		} else {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			btn.Background(tok.ElementHover)
		}
	}
	theme.ApplyTactilePress(btn)
	btn.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		content := ui.Row().Key("morph-content").
			Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).
			ContentTransition(theme.IconMorph())
		content.Children(func() {
			if ico != nil {
				// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(ico).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(fg), style.NoShrink(true))
			}
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(lbl).
				Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(fg), style.SingleLine(true)).
				ContentTransition(theme.IconMorph())
		})
	})
	if b := btn.Bounds(); b.W > st.lockedW {
		st.lockedW = b.W
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return btn.Clicked() && st.Phase == MorphIdle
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st == nil {
		// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
		st = ui.Local(track, "slide-state", func() SlideConfirmState { return SlideConfirmState{} })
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
	// TODO(mygo 1.0): .Clip is an attribute now: put s.Clip(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .AlignItems is an attribute now: put s.AlignItems(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	track.Height(trackH).
		Padding(pad).
		Radius(float32(tok.ControlRadius)).
		Background(tok.Elevated).
		Border(1, tok.Border).
		AlignItems(style.Center).
		Clip()
	if opts.Width > 0 {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		track.Width(opts.Width)
	} else {
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.FillWidth(…) in the element's Style, given a signal or a function of the state
		track.FillWidth()
	}
	theme.ApplyRecessedWell(track, tok)
	theme.ApplyNudge(track, st.nudgeSeq)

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

	confirmedNow := false
	if st.Confirmed {
		st.DragOffset = ui.Point{X: maxTravel}
		st.Progress = 1
	}

	track.Children(func() {
		// Progress fill along the recessed well.
		pct := st.Progress
		if pct < 0 {
			pct = 0
		} else if pct > 1 {
			pct = 1
		}
		// TODO(mygo 1.0): .Background(tone.Alpha(0.20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): ClipInset is an attribute now: s.ClipInset(s.Inset{…, Percent: true})
		ui.Box().Key("slide-fill").
			Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Width(style.Fill), style.Background(tone.Alpha(0.20))).
			ClipInsetPercent(0, (1-pct)*100, 0, 0, 0).
			IgnoreInput(true)

		// Center prompt text.
		// TODO(mygo 1.0): .Padding(handleSz + float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(0, handleSz+float32(tok.Spacing8))).IgnoreInput(true).Children(func() {
			txt := label
			txtCol := tok.TextMuted
			if st.Confirmed {
				txt = confirmedLabel
				txtCol = tone
			}
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(txtCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(txt).
				Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(txtCol), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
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
		// TODO(mygo 1.0): .Radius(handleRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(handleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderStrong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		handle := ui.ButtonBase().Key("slide-handle").
			Size(handleSz, handleSz).
			Style(style.Radius(handleRad), style.Background(handleBg), style.BorderWidth(1), style.BorderColor(tok.BorderStrong), style.Align(style.Center), style.Justify(style.Center)).
			Focusable().
			Disabled(opts.Disabled).
			Label(label)
		ApplyFocusRing(handle, tok)

		if !st.Confirmed && !opts.Disabled {
			handle.Draggable(&st.DragOffset, ui.DraggableOptions{
				Axis:  ui.Horizontal,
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
				Animation: theme.MotionSnappy,
			})
			// TODO(mygo 1.0): DragOffset is gone: .Draggable(offset, options) writes the offset, a *ui.Signal[ui.Point]
			curDrag := handle.DragOffset()
			// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
			dragging := handle.Dragging()
			ratio := curDrag.X / maxTravel
			if ratio < 0 {
				ratio = 0
			} else if ratio > 1 {
				ratio = 1
			}
			st.Progress = ratio
			if !dragging && (st.DragOffset.X/maxTravel >= threshold || (st.dragging && ratio >= threshold)) {
				st.Confirmed = true
				st.DragOffset = ui.Point{X: maxTravel}
				st.Progress = 1
				confirmedNow = true
				mygo.Haptics.Selection()
			}
			st.dragging = dragging

			// Keyboard accessible confirmation when handle is focused, or nudge on plain pointer click.
			handle.ObserveInput(func(ev ui.InputEvent) {
				switch ev.Kind {
				case ui.InputPointerDown:
					st.pointerDown = true
				case ui.InputKeyDown:
					if ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace {
						st.pointerDown = false
					}
				}
			})
			// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if handle.Focused() && (c.Shortcut(0, ui.KeyEnter) || c.Shortcut(0, ui.KeySpace)) {
				st.Confirmed = true
				st.DragOffset = ui.Point{X: maxTravel}
				st.Progress = 1
				confirmedNow = true
				mygo.Haptics.Selection()
			} else if handle.Clicked() && !dragging {
				if !st.pointerDown {
					st.Confirmed = true
					st.DragOffset = ui.Point{X: maxTravel}
					st.Progress = 1
					confirmedNow = true
					mygo.Haptics.Selection()
				} else if ratio < 0.1 {
					st.nudgeSeq++
				}
			}
		} else {
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			handle.Translate(maxTravel, 0)
		}

		handle.Children(func() {
			// TODO(mygo 1.0): .TextColor(handleFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(handleIcon).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(handleFg))
		})
	})

	return confirmedNow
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

	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	bar := ui.Row().Key(key).
		Style(style.Wrap(true), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).
		Transition(theme.FloatingBarTransition())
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
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(act.Icon).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(fg), style.NoShrink(true))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(act.Label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
						})
					})
				} else {
					btn = components.Button(act.Label, variant)
					if act.Danger {
						btn.TextColor(tok.DangerText)
					}
				}
				btn.Radius(innerRad)
				theme.ApplyTactilePress(btn)
				if btn.Clicked() && act.OnClick != nil {
					act.OnClick()
				}
			})
		}

		if props.OnClear != nil {
			ui.Box().Key("fsb-clear").Children(func() {
				clr := components.Button(clearLbl, components.ButtonGhost).Radius(innerRad)
				theme.ApplyTactilePress(clr)
				if clr.Clicked() {
					props.OnClear()
				}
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
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	el := ui.Box().
		Style(style.Height(h), style.Radius(radius), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle))
	if w > 0 {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		el.Width(w)
	} else {
		// TODO(mygo 1.0): .FillWidth is an attribute now: put s.FillWidth(…) in the element's Style, given a signal or a function of the state
		el.FillWidth()
	}
	return el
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
			// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			well := ui.Box().
				Size(float32(tok.Spacing32)+float32(tok.Spacing8), float32(tok.Spacing32)+float32(tok.Spacing8)).
				Style(style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Justify(style.Center))
			theme.ApplyRecessedWell(well, tok)
			well.Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(props.Icon).Size(float32(tok.IconLg), float32(tok.IconLg)).Style(style.TextColor(tok.TextMuted))
			})
		}
		if props.Title != "" {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(props.Title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
		}
		if props.Hint != "" {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(props.Hint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
		if props.ActionLabel != "" && props.OnAction != nil {
			btn := components.Button(props.ActionLabel, components.ButtonPrimary)
			theme.ApplyTactilePress(btn)
			if btn.Clicked() {
				props.OnAction()
			}
		}
		if len(props.Shortcuts) > 0 {
			ShortcutKeycaps(tok, props.Shortcuts...)
		}
	})
	return card
}
