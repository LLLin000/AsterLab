package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/LLLin000/AsterUI/components"

	"asterlab-mygo-prototype/internal/theme"
)

// BannerTone classifies inline feedback banners.
type BannerTone uint8

const (
	BannerInfo BannerTone = iota
	BannerSuccess
	BannerWarning
	BannerDanger
)

// EmptyState renders a calm single-action empty state placeholder adhering to L3 minimalism.
func EmptyState(tok theme.Tokens, icon *ui.SVG, title, subtitle, actionLabel string, onAction func()) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing24), float32(tok.Spacing16)), s.Align(s.Center), s.Justify(s.Center), s.Gap(float32(tok.Spacing8)))
	ApplyElevation(box, tok, ElevationCard)
	box.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if icon != nil {
			ui.Icon(icon).Style(s.Width(float32(tok.IconLg)), s.Height(float32(tok.IconLg)), s.TextColor(tok.TextMuted))
		}
		if title != "" {
			ui.Text(title).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
		}
		if subtitle != "" {
			ui.Text(subtitle).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		}
		if actionLabel != "" && onAction != nil {
			components.Button(actionLabel, components.ButtonPrimary).OnClick(onAction)
		}
	})
}

// InlineBanner renders a token-backed inline status/error strip with optional recovery action.
func InlineBanner(tok theme.Tokens, icon *ui.SVG, tone BannerTone, message, actionLabel string, onAction func()) {
	bg, fg, bd := tok.InfoBg, tok.InfoText, tok.Border
	switch tone {
	case BannerSuccess:
		bg, fg, bd = tok.SuccessBg, tok.SuccessText, tok.Success.Alpha(0.28)
	case BannerWarning:
		bg, fg, bd = tok.WarningBg, tok.WarningText, tok.Warning.Alpha(0.28)
	case BannerDanger:
		bg, fg, bd = tok.Danger.Alpha(0.10), tok.DangerText, tok.Danger.Alpha(0.28)
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(bd) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(bg), s.BorderWidth(1), s.BorderColor(bd), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if icon != nil {
			ui.Icon(icon).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(fg), s.NoShrink(true))
		}
		ui.Text(message).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.Grow(1), s.MinWidth(0))
		if actionLabel != "" && onAction != nil {
			components.Button(actionLabel, components.ButtonGhost).OnClick(onAction)
		}
	})
}

// SectionHeader renders a uniform icon + bold title + optional count meta + trailing slot header.
func SectionHeader(tok theme.Tokens, icon *ui.SVG, title, meta string, rightSlot func()) {
	inlineMeta := meta != "" && len([]rune(meta)) <= 12
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Grow(1), s.MinWidth(float32(tok.Spacing48)*3), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				if icon != nil {
					IconBox(tok, icon, tok.Accent)
				}
				if title != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if inlineMeta {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(meta).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"), s.SingleLine(true), s.NoShrink(true))
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if rightSlot != nil {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(rightSlot)
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if meta != "" && !inlineMeta {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(meta).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"), s.Width(s.Fill))
		}
	})
}
