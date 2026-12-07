package labsticker

import (
	"fmt"
	"image"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
)

// ItemStatus describes stock/expiry urgency displayed beneath each shelf sticker.
type ItemStatus string

const (
	StatusOK         ItemStatus = "ok"
	StatusOpened     ItemStatus = "opened"
	StatusNearExpiry ItemStatus = "near_expiry"
	StatusExpired    ItemStatus = "expired"
	StatusExhausted  ItemStatus = "exhausted"
)

// ShelfItem represents one reagent or storage box placed as a physical sticker on a shelf.
type ShelfItem struct {
	ID             string
	Name           string
	Location       string
	Vessel         VesselID
	CustomImage    image.Image // optional custom user bitmap auto-wrapped in die-cut white border
	Status         ItemStatus
	MetaLine       string // concise subtitle e.g. "500 mL · 4°C 门架"
	BadgeText      string // optional urgency or occupancy badge above sticker
	TooltipText    string // optional full detail string on hover
	HasManual      bool   // shows compact datasheet indicator on shelf label
	HasURL         bool   // shows compact vendor link indicator on shelf label
	IsBox          bool   // true for cryoboxes / tube racks that drill down into slot grids
	OccupancyText  string // e.g. "4/81 孔"
	MatchHighlight bool   // highlights box card when search matches a reagent inside
	HeightScale    float32
}

// ShelfTier groups stickers belonging to one physical storage shelf level or temperature cabinet.
type ShelfTier struct {
	Title    string
	Subtitle string
	ZoneKey  string
	Items    []ShelfItem
}

// ShelfRenderOptions configures interactive selection, quick-add slots, and compact cubby layout.
type ShelfRenderOptions struct {
	SelectedID     string
	CompactCubby   bool
	OnSelect       func(ShelfItem)
	OnAddInTier    func(ShelfTier)
	OnAddBoxInTier func(ShelfTier)
}

// SlotWidthDIP returns the natural horizontal footprint of a shelf slot so small tubes
// cluster comfortably instead of stretching awkwardly across wide monitors.
func SlotWidthDIP(item ShelfItem, metrics StickerMetrics) float32 {
	if item.IsBox || item.Vessel == VesselPCRStrip || item.Vessel == VesselErlenmeyer250 || metrics.WidthDIP > 88 {
		return 156
	}
	return 142
}

// RenderSticker renders a single white-bordered vessel sticker at its natural aspect.
func RenderSticker(id VesselID, customImg image.Image, opts StickerOptions) ui.Element {
	bmp, metrics := resolveStickerBitmap(id, customImg, opts)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if bmp == nil {
		return ui.Box()
	}
	return ui.Image(bmp).Size(metrics.WidthDIP, metrics.HeightDIP)
}

func resolveStickerBitmap(id VesselID, customImg image.Image, opts StickerOptions) (*ui.Bitmap, StickerMetrics) {
	if customImg != nil {
		return StickerFromImage(customImg, opts)
	}
	bmp, metrics, err := Sticker(id, opts)
	if err != nil || bmp == nil {
		return nil, StickerMetrics{}
	}
	return bmp, metrics
}

func tierZoneIcon(title string) *ui.SVG {
	lower := strings.ToLower(title)
	switch {
	case strings.Contains(lower, "-80") || strings.Contains(lower, "超低温") || strings.Contains(lower, "液氮"):
		return lucide.Snowflake()
	case strings.Contains(lower, "-20") || strings.Contains(lower, "4°c") || strings.Contains(lower, "冷藏") || strings.Contains(lower, "冻"):
		return lucide.ThermometerSnowflake()
	case strings.Contains(lower, "避光") || strings.Contains(lower, "常温") || strings.Contains(lower, "干燥"):
		return lucide.SunDim()
	default:
		return lucide.Archive()
	}
}

func itemHeightDIP(item ShelfItem) float32 {
	spec, _ := Lookup(item.Vessel)
	h := spec.DefaultHeight
	if h <= 0 {
		h = 84
	}
	if item.HeightScale > 0 {
		h *= item.HeightScale
	}
	return h
}

// RenderShelfGrid arranges storage zones ergonomically: adjacent compact zones (<= 3 items)
// pair into balanced side-by-side cabinet bays, while fuller zones span the cabinet width.
func RenderShelfGrid(tiers []ShelfTier, opts ShelfRenderOptions) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(4))).Children(func() {
		for i := 0; i < len(tiers); {
			cur := tiers[i]
			canPair := len(cur.Items) <= 3 && i+1 < len(tiers) && len(tiers[i+1].Items) <= 3
			if canPair {
				next := tiers[i+1]
				// TODO(mygo 1.0): .Gap(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(4)), style.Align(style.Stretch)).Children(func() {
					pairOpts := opts
					pairOpts.CompactCubby = true
					ui.Column().Style(style.Grow(1), style.Basis(440), style.MinWidth(340)).Children(func() {
						RenderShelfTierWithOptions(cur, pairOpts)
					})
					ui.Column().Style(style.Grow(1), style.Basis(440), style.MinWidth(340)).Children(func() {
						RenderShelfTierWithOptions(next, pairOpts)
					})
				})
				i += 2
				continue
			}
			singleOpts := opts
			singleOpts.CompactCubby = false
			RenderShelfTierWithOptions(cur, singleOpts)
			i++
		}
	})
}

// RenderShelfTier renders one visual laboratory shelf tier with natural vessel clustering,
// recessed cabinet shadow, beveled 3D shelf deck, and integrated shelf-clip label rail.
func RenderShelfTier(tier ShelfTier, onSelect func(ShelfItem)) {
	RenderShelfTierWithOptions(tier, ShelfRenderOptions{OnSelect: onSelect})
}

// RenderShelfTierWithOptions renders a laboratory cabinet tier configured by ShelfRenderOptions.
func RenderShelfTierWithOptions(tier ShelfTier, opts ShelfRenderOptions) {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)

	// Top-lit recessed cabinet interior & beveled deck colors derived strictly from tokens.
	nicheTop := tok.Canvas.Mix(tok.BorderStrong, 0.24)
	nicheBottom := tok.Surface.Mix(tok.Canvas, 0.42)
	plankTop := tok.Surface.Mix(tok.Elevated, 0.35)
	plankBottom := tok.Elevated.Mix(tok.BorderStrong, 0.48)
	plankEdge := tok.BorderStrong.Mix(tok.TextMuted, 0.30)
	railBg := tok.Elevated.Mix(tok.Canvas, 0.55)

	maxPerShelf := 6
	if opts.CompactCubby {
		maxPerShelf = 3
	}

	// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Shadow(tok.Text.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: tok.Text.Alpha(0.05)}), style.Gap(t.Space(2))).Children(func() {
		// Cabinet zone header
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Padding(t.Space(1)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg)).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(tierZoneIcon(tier.Title)).Size(t.Space(4), t.Space(4)).Style(style.TextColor(tok.Accent))
			})
			// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(0))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(tier.Title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
				if tier.Subtitle != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(tier.Subtitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				}
			})
			if opts.OnAddBoxInTier != nil {
				if components.Button("+ 放盒", components.ButtonGhost).Clicked() {
					opts.OnAddBoxInTier(tier)
				}
			}
			if opts.OnAddInTier != nil {
				if components.Button("+ 上架", components.ButtonGhost).Clicked() {
					opts.OnAddInTier(tier)
				}
			}
			components.Badge(fmt.Sprintf("%d 件在架", len(tier.Items)), components.BadgeOptions{Tone: components.BadgeNeutral})
		})

		// Recessed shelf cubby stack
		if len(tier.Items) == 0 {
			renderEmptyShelfBay(tok, nicheTop, nicheBottom, plankTop, plankBottom, plankEdge, railBg, tier, opts)
			return
		}

		for start := 0; start < len(tier.Items); start += maxPerShelf {
			end := min(start+maxPerShelf, len(tier.Items))
			rowItems := tier.Items[start:end]

			type renderedSlot struct {
				item    ShelfItem
				bmp     *ui.Bitmap
				metrics StickerMetrics
				slotW   float32
			}
			slots := make([]renderedSlot, 0, len(rowItems))
			for _, it := range rowItems {
				bmp, metrics := resolveStickerBitmap(it.Vessel, it.CustomImage, StickerOptions{
					TargetHeightDIP: itemHeightDIP(it),
					BorderDIP:       4.0,
					Exhausted:       it.Status == StatusExhausted,
				})
				slots = append(slots, renderedSlot{
					item:    it,
					bmp:     bmp,
					metrics: metrics,
					slotW:   SlotWidthDIP(it, metrics),
				})
			}

			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .LinearGradient(ui.LinearGradient{Angle: 180, Oklab: true, From: nicheTop, To: nicheBottom}) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LinearGradient(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .InsetShadow(tok.Text.Alpha(0.06)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border), ui.GradientFill(ui.LinearGradient{Angle: 180, Oklab: true, From: nicheTop, To: nicheBottom}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 5, Spread: 0, Color: tok.Text.Alpha(0.06), Inset: true}), style.Gap(t.Space(0))).Children(func() {
				// 1. Vessels clustered naturally from the left edge with uniform stage height so paired cabinet shelves align
				// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48) * 2.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)*2.6), style.Align(style.End), style.Gap(t.Space(2)), style.Padding(t.Space(3), t.Space(3), t.Space(0), t.Space(3))).Children(func() {
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, s := range slots {
						s := s
						// TODO(mygo 1.0): .Width(s.slotW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						slotBtn := ui.ButtonBase().Key("shelf-item-"+s.item.ID).Label(s.item.Name).
							Style(style.Width(s.slotW), style.Justify(style.End), style.Padding(t.Space(1), t.Space(0), t.Space(0), t.Space(0)), style.Radius(float32(tok.ControlRadius))).
							OnClick(func() {
								if opts.OnSelect != nil {
									opts.OnSelect(s.item)
								}
							})
						// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if slotBtn.Pressed() {
							// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
							slotBtn.Translate(0, 1)
						} else if slotBtn.Hovered() {
							slotBtn.Translate(0, -2)
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							slotBtn.Background(tok.AccentSoftBg)
						}
						slotBtn.Children(func() {
							// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(0))).Children(func() {
								topBadge := s.item.BadgeText
								topTone := shelfStatusTone(s.item.Status)
								if s.item.IsBox && topBadge == "" && s.item.OccupancyText != "" {
									topBadge = s.item.OccupancyText
									topTone = components.BadgeAccent
								}
								if topBadge != "" {
									// TODO(mygo 1.0): .Padding(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(t.Space(0), t.Space(0), t.Space(1), t.Space(0))).Children(func() {
										components.Badge(topBadge, components.BadgeOptions{Tone: topTone})
									})
								}
								if s.bmp != nil {
									ui.Image(s.bmp).Size(s.metrics.WidthDIP, s.metrics.HeightDIP)
								}
								// Contact shadow directly beneath the bottle or box foot
								footW := clampFloat32(s.metrics.WidthDIP*0.72, 26, 84)
								// TODO(mygo 1.0): .Width(footW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Height(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.Text.Alpha(0.14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(footW), style.Height(t.Space(1)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Text.Alpha(0.14)))
							})
						})
						tip := strings.TrimSpace(s.item.TooltipText)
						if tip == "" && s.item.MetaLine != "" {
							tip = s.item.Name + " · " + s.item.MetaLine + "（点击查看档案与说明书）"
						}
						if tip != "" {
							components.Tooltip(slotBtn, tip)
						}
					}
				})

				// 2. Dimensional 3D beveled shelf ledge + soft under-ledge drop shadow
				// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(0))).Children(func() {
					// TODO(mygo 1.0): .Height(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .LinearGradient(ui.LinearGradient{Angle: 180, Oklab: true, From: plankTop, To: plankBottom}) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LinearGradient(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(plankEdge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .InsetShadow(tok.Surface.Alpha(0.85)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(t.Space(2)), ui.GradientFill(ui.LinearGradient{Angle: 180, Oklab: true, From: plankTop, To: plankBottom}), style.BorderWidth(1), style.BorderColor(plankEdge), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: tok.Surface.Alpha(0.85), Inset: true}))
					// TODO(mygo 1.0): .Height(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .LinearGradient(ui.LinearGradient{Angle: 180, Oklab: true, From: tok.Text.Alpha(0.09), To: tok.Text.Alpha(0.0)}) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LinearGradient(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(t.Space(1)), ui.GradientFill(ui.LinearGradient{Angle: 180, Oklab: true, From: tok.Text.Alpha(0.09), To: tok.Text.Alpha(0.0)}))
				})

				// 3. Integrated shelf-edge label strip aligned 1:1 with the vessels above
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(railBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(t.Space(2)), style.Background(railBg), style.Padding(t.Space(2), t.Space(3), t.Space(2), t.Space(3))).Children(func() {
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, s := range slots {
						s := s
						spec, _ := Lookup(s.item.Vessel)
						selected := opts.SelectedID != "" && opts.SelectedID == s.item.ID
						metaColor := shelfMetaTextColor(tok, s.item.Status)
						tagBg := tok.Surface
						tagBorder := tok.Border
						if selected || s.item.MatchHighlight {
							tagBg = tok.AccentSoftBg
							tagBorder = tok.Accent
						}
						lblPrefix := "打开 "
						lblSuffix := " 详情"
						if s.item.IsBox {
							lblPrefix = "打开盒子 "
							lblSuffix = ""
						}
						// TODO(mygo 1.0): .Width(s.slotW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tagBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tagBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Shadow(tok.Text.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						card := ui.ButtonBase().Key("shelf-lbl-"+s.item.ID).Label(lblPrefix+s.item.Name+lblSuffix).
							Style(style.Width(s.slotW), style.Padding(t.Space(1), t.Space(1)), style.Radius(float32(tok.ControlRadius)), style.Background(tagBg), style.BorderWidth(1), style.BorderColor(tagBorder), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: tok.Text.Alpha(0.05)})).
							OnClick(func() {
								if opts.OnSelect != nil {
									opts.OnSelect(s.item)
								}
							})
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if card.Hovered() && !selected && !s.item.MatchHighlight {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							card.Border(1, tok.BorderStrong)
						}
						card.Children(func() {
							// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(0))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(s.item.Name).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
								meta := strings.TrimSpace(s.item.MetaLine)
								if meta == "" {
									meta = spec.VolumeLabel
								}
								// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
									if s.item.IsBox {
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(lucide.Grid3x3()).Size(t.Space(3), t.Space(3)).Style(style.TextColor(tok.Accent))
									}
									// TODO(mygo 1.0): .FontSize(t.Rem(.82)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(metaColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(meta).Style(style.FontSize(t.Rem(.82)), style.FontFeatures("tnum"), style.TextColor(metaColor), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
									if s.item.HasManual {
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(lucide.FileText()).Size(t.Space(3), t.Space(3)).Style(style.TextColor(tok.Accent))
									}
									if s.item.HasURL {
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(lucide.Link()).Size(t.Space(3), t.Space(3)).Style(style.TextColor(tok.TextMuted))
									}
								})
							})
						})
					}
				})
			})
		}
	})
}

func renderEmptyShelfBay(

	tok theme.Tokens,
	nicheTop, nicheBottom, plankTop, plankBottom, plankEdge, railBg style.Color,
	tier ShelfTier,
	opts ShelfRenderOptions,
) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .InsetShadow(tok.Text.Alpha(0.06)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border), ui.GradientFill(ui.LinearGradient{Angle: 180, Oklab: true, From: nicheTop, To: nicheBottom}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 5, Spread: 0, Color: tok.Text.Alpha(0.06), Inset: true}), style.Gap(t.Space(0))).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Height(84), style.Align(style.Center), style.Justify(style.Center), style.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("本层暂无在架试剂").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			if opts.OnAddInTier != nil {
				if components.Button("上架试剂", components.ButtonSecondary).Clicked() {
					opts.OnAddInTier(tier)
				}
			}
		})
		// TODO(mygo 1.0): .Height(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(t.Space(2)), ui.GradientFill(ui.LinearGradient{Angle: 180, Oklab: true, From: plankTop, To: plankBottom}), style.BorderWidth(1), style.BorderColor(plankEdge))
		// TODO(mygo 1.0): .Height(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(t.Space(4)), style.Background(railBg))
	})
}

func shelfStatusTone(status ItemStatus) components.BadgeTone {
	switch status {
	case StatusNearExpiry:
		return components.BadgeWarning
	case StatusExpired, StatusExhausted:
		return components.BadgeDanger
	case StatusOpened:
		return components.BadgeAccent
	default:
		return components.BadgeNeutral
	}
}

func shelfMetaTextColor(tok theme.Tokens, status ItemStatus) style.Color {
	switch status {
	case StatusNearExpiry:
		return tok.WarningText
	case StatusExpired, StatusExhausted:
		return tok.DangerText
	default:
		return tok.TextMuted
	}
}

func clampFloat32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// RenderStickerCatalogSheet renders the complete 12-vessel BioRender-style die-cut
// sticker showcase grid for documentation and visual inspection.
func RenderStickerCatalogSheet() {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	specs := AllVessels()
	stageTop := tok.Canvas.Mix(tok.BorderStrong, 0.22)
	stageBottom := tok.Surface.Mix(tok.Canvas, 0.42)
	plankTop := tok.Surface.Mix(tok.Elevated, 0.35)
	plankBottom := tok.Elevated.Mix(tok.BorderStrong, 0.45)
	plankEdge := tok.BorderStrong.Mix(tok.TextMuted, 0.28)

	// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(t.Space(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas), style.Padding(t.Space(6)), style.Gap(t.Space(3))).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Gap(t.Space(0))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("BioRender 风实验室容器白边贴纸图鉴（12 款标准器皿 · 2D SDF 刀模白边）").
					Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("基于 NIH BioArt Source (Public Domain 2024–2025) 精准器皿骨架，经清透渐变调色、闭孔洪水填充与欧氏距离场白边刀模合成。").
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
			ui.Spacer()
			components.Badge("uikit/labsticker", components.BadgeOptions{Tone: components.BadgeAccent})
		})

		const cols = 4
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := 0; i < len(specs); i += cols {
			end := min(i+cols, len(specs))
			// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(3)), style.Align(style.Stretch)).Children(func() {
				for _, spec := range specs[i:end] {
					spec := spec
					// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Shadow(tok.Text.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: tok.Text.Alpha(0.05)}), style.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .LinearGradient(ui.LinearGradient{Angle: 180, Oklab: true, From: stageTop, To: stageBottom}) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LinearGradient(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .InsetShadow(tok.Text.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(style.Fill), style.Height(124), style.Justify(style.End), style.Align(style.Center), style.Radius(float32(tok.ControlRadius)), ui.GradientFill(ui.LinearGradient{Angle: 180, Oklab: true, From: stageTop, To: stageBottom}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 4, Spread: 0, Color: tok.Text.Alpha(0.05), Inset: true}), style.BorderWidth(1), style.BorderColor(tok.Border), style.Padding(t.Space(2), t.Space(2), t.Space(0), t.Space(2))).Children(func() {
							RenderSticker(spec.ID, nil, StickerOptions{
								TargetHeightDIP: spec.DefaultHeight,
								BorderDIP:       4.0,
							})
							// TODO(mygo 1.0): .Height(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .LinearGradient(ui.LinearGradient{Angle: 180, Oklab: true, From: plankTop, To: plankBottom}) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LinearGradient(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(plankEdge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(style.Fill), style.Height(t.Space(2)), style.Radius(float32(tok.ControlRadius)), ui.GradientFill(ui.LinearGradient{Angle: 180, Oklab: true, From: plankTop, To: plankBottom}), style.BorderWidth(1), style.BorderColor(plankEdge))
							// TODO(mygo 1.0): .Height(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(style.Fill), style.Height(t.Space(1)))
						})

						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(spec.Title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
							components.Badge(spec.VolumeLabel, components.BadgeOptions{Tone: components.BadgeNeutral})
						})
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(spec.ExampleUsage).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
					})
				}
			})
		}
	})
}

// RenderBoxCatalogSheet renders the 5 BioRender-style storage box & tube rack die-cut stickers.
func RenderBoxCatalogSheet() {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	specs := AllBoxes()
	stageTop := tok.Canvas.Mix(tok.BorderStrong, 0.22)
	stageBottom := tok.Surface.Mix(tok.Canvas, 0.42)
	plankTop := tok.Surface.Mix(tok.Elevated, 0.35)
	plankBottom := tok.Elevated.Mix(tok.BorderStrong, 0.45)
	plankEdge := tok.BorderStrong.Mix(tok.TextMuted, 0.28)

	// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(t.Space(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas), style.Padding(t.Space(6)), style.Gap(t.Space(3))).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Gap(t.Space(0))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("储藏室二级收纳盒与离心管架贴纸（5 类冻存盒 / EP 盒 / 离心管架 / PCR 盒）").
					Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("用于在温区货架陈列收纳盒，点击任意收纳盒贴纸即可下钻查看盒内孔位坐标与试剂排布。").
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
			ui.Spacer()
			components.Badge("uikit/labsticker", components.BadgeOptions{Tone: components.BadgeAccent})
		})

		// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(3)), style.Align(style.Stretch)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, spec := range specs {
				spec := spec
				// TODO(mygo 1.0): .Basis(float32(tok.Spacing48) * 4.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Basis(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 3.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Shadow(tok.Text.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Grow(1), style.Basis(float32(tok.Spacing48)*4.5), style.MinWidth(float32(tok.Spacing48)*3.8), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: tok.Text.Alpha(0.05)}), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Height(float32(tok.Spacing48) * 2.7) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .LinearGradient(ui.LinearGradient{Angle: 180, Oklab: true, From: stageTop, To: stageBottom}) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LinearGradient(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .InsetShadow(tok.Text.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing48)*2.7), style.Justify(style.End), style.Align(style.Center), style.Radius(float32(tok.ControlRadius)), ui.GradientFill(ui.LinearGradient{Angle: 180, Oklab: true, From: stageTop, To: stageBottom}), style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 4, Spread: 0, Color: tok.Text.Alpha(0.05), Inset: true}), style.BorderWidth(1), style.BorderColor(tok.Border), style.Padding(t.Space(2), t.Space(2), t.Space(0), t.Space(2))).Children(func() {
						RenderSticker(spec.ID, nil, StickerOptions{
							TargetHeightDIP: spec.DefaultHeight,
							BorderDIP:       4.0,
						})
						// TODO(mygo 1.0): .Height(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .LinearGradient(ui.LinearGradient{Angle: 180, Oklab: true, From: plankTop, To: plankBottom}) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LinearGradient(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(plankEdge) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Height(t.Space(2)), style.Radius(float32(tok.ControlRadius)), ui.GradientFill(ui.LinearGradient{Angle: 180, Oklab: true, From: plankTop, To: plankBottom}), style.BorderWidth(1), style.BorderColor(plankEdge))
						// TODO(mygo 1.0): .Height(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Height(t.Space(1)))
					})

					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(spec.Title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						components.Badge(spec.VolumeLabel, components.BadgeOptions{Tone: components.BadgeAccent})
					})
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(spec.ExampleUsage).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				})
			}
		})
	})
}
