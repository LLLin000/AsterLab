package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
)

// SidePeekOptions configures a Linear/Twenty-style right slide-over inspector drawer.
type SidePeekOptions struct {
	Title         string
	Subtitle      string
	Icon          *ui.SVG
	Width         float32
	HeaderActions func()
	Footer        func()
}

// SidePeek renders a right-hand detail drawer keeping the left workspace visible on desktop,
// and an Obsidian-style SafeArea-aware full-screen page on mobile viewports (< 680dp).
// Clicking the dim scrim or pressing Escape closes the drawer cleanly.
func SidePeek(key any, tok theme.Tokens, open *bool, opts SidePeekOptions, body func()) {
	c := ui.Current()
	if c == nil || open == nil || !*open {
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if isMobileContextViewport() {
		ui.Overlay(func() {
			renderMobileSidePeekPage(key, tok, open, opts, body)
		})
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	panelW := opts.Width
	if panelW <= 0 {
		panelW = float32(tok.Spacing48) * 10.8
	}
	if w > 0 && panelW > w*0.56 {
		panelW = max(320, w*0.56)
	}

	root := ui.Row().Key(key).Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill))
	root.Children(func() {
		// TODO(mygo 1.0): .Background(tok.Scrim) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		scrim := ui.ButtonBase().Key("sidepeek-scrim").Style(s.Grow(1), s.Height(s.Fill), s.Background(tok.Scrim)).Label("关闭侧滑详情").
			Transition(theme.MobileOverlayFadeTransition())
		// TODO(mygo 1.0): this handler changes *open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		scrim.OnClick(func() {
			*open = false
		})

		// TODO(mygo 1.0): .Width(panelW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		panel := ui.Column().Key("sidepeek-panel").
			Style(s.Width(panelW), s.Height(s.Fill), s.Overflow(s.Clip)).
			Transition(theme.ModalDialogTransition())
		ApplyElevation(panel, tok, ElevationModal)
		panel.Children(func() {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				if opts.Icon != nil {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(opts.Icon).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(s.TextColor(tok.Accent), s.NoShrink(true))
				}
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(opts.Title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"))
					if opts.Subtitle != "" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(opts.Subtitle).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
					}
				})
				if opts.HeaderActions != nil {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(opts.HeaderActions)
				}
				if components.IconButton(lucide.X(), "关闭侧滑面板", components.IconButtonPlain).Clicked() {
					*open = false
				}
			})
			// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))

			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing12))).Children(func() {
					if body != nil {
						body()
					}
				})
			})

			if opts.Footer != nil {
				// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(opts.Footer)
			}
		})
	})
}

func renderMobileSidePeekPage(key any, tok theme.Tokens, open *bool, opts SidePeekOptions, body func()) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
	// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	ui.Column().Key(key).Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Canvas)).Modal().
		Transition(theme.MobilePagePushTransition()).Children(func() {
		// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), s.MinHeight(t.Space(12)+topSafe), s.Align(s.Center), s.Gap(t.Space(2)), s.Background(tok.Surface)).Children(func() {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if components.Button(c.Key("sidepeek-mb-back"), "返回", components.ButtonGhost).Shrink(0).Clicked() {
				*open = false
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(opts.Title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"))
				if opts.Subtitle != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(opts.Subtitle).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
				}
			})
			if opts.HeaderActions != nil {
				// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(t.Space(1))).Children(opts.HeaderActions)
			}
		})
		// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))

		ui.ScrollView().Key("sidepeek-mb-scroll").Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(6)+bottomSafe, t.Space(4)+leftSafe), s.Gap(t.Space(3))).Children(func() {
				if body != nil {
					body()
				}
			})
		})

		if opts.Footer != nil {
			// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
			// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Padding(t.Space(3), t.Space(4)+rightSafe, t.Space(3)+bottomSafe, t.Space(4)+leftSafe), s.Align(s.Center), s.Gap(t.Space(2)), s.Background(tok.Surface)).Children(opts.Footer)
		}
	})
}
