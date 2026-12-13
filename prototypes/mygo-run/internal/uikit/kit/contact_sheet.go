package kit

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
)

// ContactSheetItem represents one square specimen/photo tile in a museum-style contact-sheet grid.
type ContactSheetItem struct {
	ID           string
	Title        string
	FormatBadge  string
	RoleBadge    string
	CapturedAt   string
	Image        ui.ImageSource
	HeroMatchKey any
	RenderThumb  func()
}

// ContactSheetBatch groups contact-sheet tiles under a tabular timeline/batch header.
type ContactSheetBatch struct {
	ID          string
	Title       string
	Subtitle    string
	ActionLabel string
	OnAction    func()
	Items       []ContactSheetItem
}

// ContactSheetOptions configures grid responsiveness, darkroom surface mode, and selection.
type ContactSheetOptions struct {
	Darkroom      bool
	Columns       int
	SelectedIDs   map[string]bool
	SelectionOn   bool
	ActiveHeroKey any
	EmptyTitle    string
	EmptySub      string
	OnItemClick   func(item ContactSheetItem)
}

// ContactSheetGrid renders a Halide / Apple Photos style 2px-gap square thumbnail grid
// grouped by timeline batch headers, with zero noisy tile borders, bottom-right translucent
// DNG/role badges, and optional DarkroomCanvas seamless background.
func ContactSheetGrid(tok theme.Tokens, batches []ContactSheetBatch, opts ContactSheetOptions) {
	c := ui.Current()
	if c == nil {
		return
	}

	canvasBg := tok.Canvas
	primaryFg := tok.Text
	mutedFg := tok.TextMuted
	tileBg := tok.Elevated
	dividerCol := tok.HairlineDivider
	selAccent := tok.Accent
	selCheckFg := tok.AccentText
	if opts.Darkroom {
		canvasBg = tok.DarkroomCanvas
		primaryFg = tok.DarkroomText
		mutedFg = tok.DarkroomMuted
		tileBg = tok.DarkroomElevated
		dividerCol = tok.DarkroomBorder
		selAccent = tok.DarkroomText
		selCheckFg = tok.DarkroomCanvas
	}

	root := ui.Column().Key("kit-contact-sheet").Style(s.Width(s.Fill), s.Background(canvasBg), s.Gap(float32(tok.Spacing16)))
	availW := c.Size().Peek().Width
	if bw := root.Bounds().W; bw > 0 && (availW <= 0 || bw < availW) {
		availW = bw
	}
	cols := opts.Columns
	if cols <= 0 {
		switch {
		case availW > 0 && availW < 680:
			cols = 3
		case availW >= 960:
			cols = 5
		default:
			cols = 4
		}
	}
	tileGap := float32(tok.Spacing4) * 0.5

	root.Children(func() {
		totalItems := 0
		for _, b := range batches {
			totalItems += len(b.Items)
		}
		if totalItems == 0 {
			title := opts.EmptyTitle
			if title == "" {
				title = "暂无实验图样"
			}
			sub := opts.EmptySub
			if sub == "" {
				sub = "拍摄或导入显微图像后将按批次时间线排列于此。"
			}
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing24), float32(tok.Spacing16)), s.Align(s.Center), s.Justify(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.Images()).Style(s.Width(float32(tok.IconLg)), s.Height(float32(tok.IconLg)), s.TextColor(mutedFg))
				ui.Text(title).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(primaryFg))
				ui.Text(sub).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(mutedFg))
			})
			return
		}

		for bi, batch := range batches {
			if len(batch.Items) == 0 {
				continue
			}
			batch := batch
			batchKey := batch.ID
			if batchKey == "" {
				batchKey = fmt.Sprintf("batch-%d", bi)
			}
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("cs-batch-"+batchKey).Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
				// Batch timeline header with tnum count + optional right-side action
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(primaryFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(batch.Title).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(primaryFg), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(mutedFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("%d 张", len(batch.Items)).
								Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(mutedFg), s.SingleLine(true), s.NoShrink(true))
						})
						if batch.Subtitle != "" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(mutedFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(batch.Subtitle).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(mutedFg), s.SingleLine(true), s.Ellipsis("…"))
						}
					})
					if batch.ActionLabel != "" && batch.OnAction != nil {
						if opts.Darkroom {
							actBtn := ui.ButtonBase().Key("cs-act-"+batchKey).
								Style(
									s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
									s.Radius(float32(tok.ControlRadius)),
									s.Background(tok.DarkroomSurface),
									s.BorderWidth(1),
									s.BorderColor(tok.DarkroomBorder),
									s.Hover(s.Background(tok.DarkroomElevated)),
									s.Pressed(s.Background(tok.DarkroomElevated)),
								).
								Label(batch.ActionLabel)
							actBtn.Children(func() {
								ui.Text(batch.ActionLabel).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.DarkroomText), s.SingleLine(true))
							})
							actBtn.OnClick(func() {
								batch.OnAction()
							})
						} else {
							components.Button(batch.ActionLabel, components.ButtonGhost).Key("cs-act-" + batchKey).OnClick(batch.OnAction)
						}
					}
				})
				// TODO(mygo 1.0): .Background(dividerCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(dividerCol))

				// Tight 2px gap square museum grid (zero outer tile borders/shadows)
				// TODO(mygo 1.0): .Columns(cols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(tileGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("cs-grid-"+batchKey).Style(s.Width(s.Fill), s.Columns(s.Repeat(cols, s.Fr(1))), s.Gap(tileGap)).Children(func() {
					for ii, item := range batch.Items {
						item := item
						itemKey := item.ID
						if itemKey == "" {
							itemKey = fmt.Sprintf("%s-%d", batchKey, ii)
						}
						lbl := item.Title
						if lbl == "" {
							lbl = itemKey
						}
						selected := opts.SelectedIDs != nil && opts.SelectedIDs[item.ID]
						// TODO(mygo 1.0): .Background(tileBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						tile := ui.ButtonBase().Key("cs-tile-"+itemKey).
							Style(s.Width(s.Fill), s.AspectRatio(1), s.Overflow(s.Clip), s.Background(tileBg), s.Pressed(s.Opacity(0.86))).
							Label(lbl)
						if item.HeroMatchKey != nil && item.HeroMatchKey != opts.ActiveHeroKey {
							tile.Style(theme.HeroFlyTransition(item.HeroMatchKey))
						} else if item.HeroMatchKey == nil {
							tile.Style(theme.ContactSheetCardTransition())
						}
						tile.Children(func() {
							if item.RenderThumb != nil {
								ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
									item.RenderThumb()
								})
							} else if item.Image != nil {
								imgSrc := item.Image
								ui.Image(func() ui.ImageSource { return imgSrc }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
							} else {
								ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
									ui.Icon(lucide.Image()).Style(s.Width(float32(tok.IconMd)), s.Height(float32(tok.IconMd)), s.TextColor(mutedFg))
								})
							}

							// Bottom-right translucent DNG / role badge
							if item.FormatBadge != "" || item.RoleBadge != "" {
								badgeText := item.FormatBadge
								if item.RoleBadge != "" && item.FormatBadge != "" {
									badgeText = item.RoleBadge + " · " + item.FormatBadge
								} else if item.RoleBadge != "" {
									badgeText = item.RoleBadge
								}
								// TODO(mygo 1.0): .Bottom(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Right(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(tok.InnerControlRadius(tok.Spacing4 / 2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.DarkroomBadgeBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(s.Position(s.Absolute), s.Bottom(float32(tok.Spacing4)), s.Right(float32(tok.Spacing4)), s.Padding(0, float32(tok.Spacing4)), s.Radius(tok.InnerControlRadius(tok.Spacing4/2)), s.Background(tok.DarkroomBadgeBg)).
									IgnoreInput(true).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(badgeText).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.DarkroomText), s.SingleLine(true))
								})
							}

							// Top-right crisp selection indicator when SelectionOn or SelectedIDs active
							if opts.SelectionOn || selected {
								dotSize := float32(tok.Spacing16) + float32(tok.Spacing4)
								dotStyle := []s.Attr{
									s.Position(s.Absolute),
									s.Top(float32(tok.Spacing4)),
									s.Right(float32(tok.Spacing4)),
									s.Width(dotSize),
									s.Height(dotSize),
									s.Radius(float32(tok.PillRadius)),
									s.Align(s.Center),
									s.Justify(s.Center),
								}
								if selected {
									dotStyle = append(dotStyle, s.Background(selAccent))
								} else {
									dotStyle = append(dotStyle, s.Background(tok.DarkroomBadgeBg), s.BorderWidth(1), s.BorderColor(tok.DarkroomText.Alpha(0.75)))
								}
								dot := ui.Box().Style(dotStyle...).IgnoreInput(true)
								if selected {
									dot.Children(func() {
										ui.Icon(lucide.Check()).Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.TextColor(selCheckFg))
									})
								}
							}
						})

						if selected {
							col := selAccent
							tile.DrawOver(func(p *ui.Painter, r ui.Rect) {
								if r.W > 4 && r.H > 4 {
									p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, col, 2, 0)
								}
							})
						}

						if opts.OnItemClick != nil {
							tile.OnClick(func() {
								opts.OnItemClick(item)
							})
						}
					}
				})
			})
		}
	})
}
