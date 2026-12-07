package kit

import (
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
)

// ScrubOptions configures a Blender/Figma-style scrubbable numeric control.
type ScrubOptions struct {
	Label       string
	Unit        string
	Min         float64
	Max         float64
	Step        float64
	Decimals    int
	Sensitivity float32 // pixels per Step (default 6)
	Width       float32 // 0 uses responsive compact pill width
}

// ScrubResult describes whether a value changed live vs committed atomically.
type ScrubResult struct {
	Changed   bool
	Committed bool
}

type scrubMode uint8

const (
	scrubIdle scrubMode = iota
	scrubPointing
	scrubDragging
	scrubEditing
)

type scrubState struct {
	mode     scrubMode
	downX    float32
	startVal float64
	editBuf  string
}

func clampScrub(v, minV, maxV float64) float64 {
	if maxV > minV {
		if v < minV {
			return minV
		}
		if v > maxV {
			return maxV
		}
	}
	return v
}

func roundScrubDecimals(v float64, decimals int) float64 {
	if decimals <= 0 {
		return math.Round(v)
	}
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}

func formatScrubValue(v float64, decimals int) string {
	if decimals <= 0 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return fmt.Sprintf("%.*f", decimals, v)
}

// applyScrubDelta applies a 3px deadzone pointer delta with Shift (0.1x) & Cmd (5x) modifiers.
func applyScrubDelta(st *scrubState, ev ui.InputEvent, val *float64, opts ScrubOptions) ScrubResult {
	return applyScrubDeltaDeadzone(st, ev, val, opts, 3)
}

func applyScrubDeltaDeadzone(st *scrubState, ev ui.InputEvent, val *float64, opts ScrubOptions, deadzonePx float32) ScrubResult {
	var res ScrubResult
	step := opts.Step
	if step <= 0 {
		step = 1
	}
	sens := opts.Sensitivity
	if sens <= 0 {
		sens = 6
	}
	if deadzonePx <= 0 {
		deadzonePx = 3
	}
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return res
		}
		st.mode = scrubPointing
		st.downX = ev.X
		st.startVal = *val
	case ui.InputPointerMove:
		if st.mode != scrubPointing && st.mode != scrubDragging {
			return res
		}
		dx := ev.X - st.downX
		if st.mode == scrubPointing {
			if math.Abs(float64(dx)) < float64(deadzonePx) {
				return res
			}
			st.mode = scrubDragging
		}
		mult := 1.0
		if ev.Mods&ui.Shift != 0 {
			mult = 0.1
		} else if ev.Mods&ui.Cmd != 0 {
			mult = 5.0
		}
		steps := float64(dx) / float64(sens) * mult
		next := clampScrub(roundScrubDecimals(st.startVal+steps*step, opts.Decimals), opts.Min, opts.Max)
		if next != *val {
			*val = next
			res.Changed = true
		}
	case ui.InputPointerUp:
		if ev.Button != 0 {
			return res
		}
		switch st.mode {
		case scrubDragging:
			st.mode = scrubIdle
			res.Committed = true
		case scrubPointing:
			st.mode = scrubEditing
			st.editBuf = formatScrubValue(*val, opts.Decimals)
		}
	}
	return res
}

// ScrubNumber renders a Blender/Figma-style scrubbable numeric field:
// - Drag horizontally (>3px deadzone) to continuously scrub transient values; release commits once.
// - Hold Shift while scrubbing for 0.1x precision, or Ctrl/Cmd for 5x steps.
// - Click (<3px) to enter exact inline text edit (Enter commits, Esc cancels).
func ScrubNumber(key any, tok theme.Tokens, val *float64, opts ScrubOptions) ScrubResult {
	c := ui.Current()
	var res ScrubResult
	if c == nil || val == nil {
		return res
	}
	step := opts.Step
	if step <= 0 {
		step = 1
	}
	decimals := opts.Decimals
	if decimals < 0 {
		decimals = 0
	}
	host := ui.Row().Key(key).Style(s.Align(s.Center))
	if opts.Width > 0 {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		host.Width(opts.Width)
	}
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	st := ui.Local(host, "kit-scrub", func() scrubState { return scrubState{} })
	if st == nil {
		return res
	}

	// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
	if st.mode == scrubDragging && c.Shortcut(0, ui.KeyEscape) {
		if *val != st.startVal {
			*val = st.startVal
			res.Changed = true
		}
		st.mode = scrubIdle
		return res
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.mode == scrubEditing {
		focPtr := ui.Local(host, "kit-scrub-foc", func() bool { return false })
		commitEdit := func() {
			if parsed, err := strconv.ParseFloat(strings.TrimSpace(st.editBuf), 64); err == nil {
				clamped := clampScrub(roundScrubDecimals(parsed, decimals), opts.Min, opts.Max)
				if clamped != *val {
					*val = clamped
					res.Changed = true
				}
				res.Committed = true
			}
			*focPtr = false
			st.mode = scrubIdle
		}
		var tb ui.Element
		okClicked := false
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		host.Gap(float32(tok.Spacing4)).Children(func() {
			ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				tb = components.TextBox(&st.editBuf, components.TextBoxOptions{
					LeadingText: opts.Label,
				}).Keyboard(ui.KeyboardDecimal)
			})
			if opts.Unit != "" {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(opts.Unit).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.NoShrink(true))
			}
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			okBtn := ui.ButtonBase().Key("kit-scrub-ok").
				Size(float32(tok.Spacing32), float32(tok.Spacing32)).
				Style(s.Radius(float32(tok.ControlRadius)), s.Background(tok.AccentSoftBg), s.BorderWidth(1), s.BorderColor(tok.Accent.Alpha(0.35)), s.Align(s.Center), s.Justify(s.Center)).Label("确认")
			okBtn.Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.Check()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(s.TextColor(tok.Accent))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			okClicked = okBtn.Clicked()
		})
		focusedNow := tb.Focused()
		wasFocused := *focPtr
		*focPtr = focusedNow
		// TODO(mygo 1.0):  (left as it is: the if has an init, an else, or leaves the function)
		// TODO(mygo 1.0): c.Shortcut(mods, key) is gone: use ui.Shortcut(mods, key, func() { … })
		if c.Shortcut(0, ui.KeyEscape) {
			*focPtr = false
			st.mode = scrubIdle
			return res
		}
		if okClicked || c.Shortcut(0, ui.KeyEnter) || tb.Submitted() || (wasFocused && !focusedNow) {
			commitEdit()
		}
		return res
	}

	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	vw, _ := c.Size()
	deadzonePx := float32(3)
	if runtime.GOOS == "ios" || runtime.GOOS == "android" || (vw > 0 && vw < 680) {
		deadzonePx = 8
	}
	host.Children(func() {
		// TODO(mygo 1.0): .Height(float32(tok.InputHeight)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		pill := ui.ButtonBase().
			Style(s.Width(s.Fill), s.Height(float32(tok.InputHeight)), s.Padding(0, float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Justify(s.Start), s.Align(s.Center))
		lbl := opts.Label
		if lbl == "" {
			lbl = "数值"
		}
		pill.Label(fmt.Sprintf("%s %s %s", lbl, formatScrubValue(*val, decimals), opts.Unit))

		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if st.mode == scrubDragging {
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			pill.Background(tok.AccentSoftBg).Border(1.5, tok.BorderFocused)
		} else if pill.Hovered() {
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			pill.Background(tok.ElementHover).Border(1, tok.BorderStrong)
		}

		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
		pill.HandleInput(func(ev ui.InputEvent) bool {
			evRes := applyScrubDeltaDeadzone(st, ev, val, opts, deadzonePx)
			if evRes.Changed {
				res.Changed = true
			}
			if evRes.Committed {
				res.Committed = true
			}
			// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
			return ev.Kind == ui.InputPointerDown || (st.mode == scrubDragging && ev.Kind == ui.InputPointerMove)
		})

		pill.Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				if opts.Label != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(opts.Label).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.NoShrink(true))
				}
				ui.Spacer()
				// TODO(mygo 1.0): .TextColor(tok.TextPlaceholder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.MoveHorizontal()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(s.TextColor(tok.TextPlaceholder), s.NoShrink(true))
				valTxt := formatScrubValue(*val, decimals)
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(valTxt).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.FontFeatures("tnum"), s.SingleLine(true), s.NoShrink(true))
				if opts.Unit != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(opts.Unit).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.NoShrink(true))
				}
			})
		})
	})
	return res
}
