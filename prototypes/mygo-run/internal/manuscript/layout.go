package manuscript

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// MobileBreakpoint is the viewport width threshold (in dp/px) below which
// desktop multi-region layouts degrade into mobile reading/execution layouts.
const MobileBreakpoint float32 = 680

// LayoutPrimitive enumerates the 5 universal scientific manuscript layout primitives.
type LayoutPrimitive string

const (
	LayoutInline LayoutPrimitive = "Inline"
	LayoutAside  LayoutPrimitive = "Aside"
	LayoutFigure LayoutPrimitive = "Figure"
	LayoutSeries LayoutPrimitive = "Series"
	LayoutMargin LayoutPrimitive = "Margin"
)

// LayoutContext carries the active design tokens and viewport geometry for layout primitives.
type LayoutContext struct {
	Tokens        theme.Tokens
	Dark          bool
	Mobile        bool
	ViewportWidth float32
}

// IsMobile reports whether the viewport width triggers mobile degradation (< 680dp).
func IsMobile(viewportWidth float32) bool {
	return viewportWidth > 0 && viewportWidth < MobileBreakpoint
}

// NewLayoutContext constructs a LayoutContext from theme tokens and viewport width.
func NewLayoutContext(tok theme.Tokens, dark bool, viewportWidth float32) LayoutContext {
	return LayoutContext{
		Tokens:        tok,
		Dark:          dark,
		Mobile:        IsMobile(viewportWidth),
		ViewportWidth: viewportWidth,
	}
}

// MarginColumnWidth returns the fixed desktop margin column width when a margin
// annotation is present, or 0 when empty (guaranteeing empty Margin occupies 0 width).
func MarginColumnWidth(tok theme.Tokens, hasContent bool, mobile bool) float32 {
	if !hasContent || mobile {
		return 0
	}
	return float32(tok.Spacing48)*4 + float32(tok.Spacing24)
}

// RenderInline renders inline narrative segments (text, de-pilled tnum numbers,
// editable params, calculated results, timers, sample/well refs) in a flowing wrapped row.
func RenderInline(ctx LayoutContext, content func()) {
	tok := ctx.Tokens
	ui.Row().Style(
		style.Width(style.Fill),
		style.Wrap(true),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing4)),
	).Children(content)
}

// RenderAside renders narrative prose alongside an associated scientific object
// (<= 2 content regions on desktop). On mobile (< 680dp), it degrades to a
// single-column vertical stack.
func RenderAside(ctx LayoutContext, primary func(), aside func()) {
	tok := ctx.Tokens
	if aside == nil {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(primary)
		return
	}
	if ctx.Mobile {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
			primary()
			aside()
		})
		return
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Start),
		style.Gap(float32(tok.Spacing24)),
	).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(primary)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(aside)
	})
}

// RenderFigure renders an independent scientific figure, plate, or three-line table
// at natural proportion with optional academic title and caption.
func RenderFigure(ctx LayoutContext, title string, caption string, body func()) {
	tok := ctx.Tokens
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		if title != "" {
			ui.Text(title).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.FontWeight(style.Bold),
				style.TextColor(tok.TextMuted),
			)
		}
		if body != nil {
			body()
		}
		if caption != "" {
			ui.Text(caption).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
			)
		}
	})
}

// RenderSeries renders multiple equal-proportion panels side-by-side on desktop,
// degrading to a 2-column grid (when > 2 items) or compact vertical stack on mobile (< 680dp).
func RenderSeries(ctx LayoutContext, items []func()) {
	tok := ctx.Tokens
	if len(items) == 0 {
		return
	}
	if ctx.Mobile && len(items) > 2 {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			for i := 0; i < len(items); i += 2 {
				end := i + 2
				if end > len(items) {
					end = len(items)
				}
				rowItems := items[i:end]
				ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
					for _, item := range rowItems {
						item := item
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(item)
					}
				})
			}
		})
		return
	}
	if ctx.Mobile {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
			for _, item := range items {
				item()
			}
		})
		return
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Start),
		style.Gap(float32(tok.Spacing12)),
	).Children(func() {
		for _, item := range items {
			item := item
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(item)
		}
	})
}

// RenderMargin renders main prose with an optional book-margin annotation.
// When hasContent is false, Margin occupies 0 width and main takes 100% width.
// On mobile (< 680dp), non-empty margin notes fold cleanly beneath main prose.
func RenderMargin(ctx LayoutContext, hasContent bool, main func(), margin func()) {
	tok := ctx.Tokens
	if !hasContent || margin == nil {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(main)
		return
	}
	if ctx.Mobile {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			main()
			margin()
		})
		return
	}
	marginW := MarginColumnWidth(tok, true, false)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Start),
		style.Gap(float32(tok.Spacing24)),
	).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(main)
		ui.Box().Style(style.Width(marginW), style.NoShrink(true)).Children(margin)
	})
}

// RenderMarginNote renders a card-free book-margin annotation with a thin left vertical hairline.
func RenderMarginNote(tok theme.Tokens, note string, isWarn bool) {
	barCol := tok.BorderStrong
	txtCol := tok.TextMuted
	if isWarn {
		barCol = tok.Warning
		txtCol = tok.Warning
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Align(style.Stretch),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Box().Style(style.Width(float32(tok.Spacing4) / 2), style.Background(barCol))
		ui.Text(note).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.TextColor(txtCol),
			style.Grow(1),
			style.MinWidth(0),
		)
	})
}
