package kit

import (
	"fmt"
	"time"
	"math"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/LLLin000/AsterUI/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
)

const (
	lightboxDefaultDismissY = float32(110)
	lightboxMinZoom         = float32(1.0)
	lightboxDoubleZoom      = float32(2.0)
	lightboxMaxZoom         = float32(3.0)
)

// DarkroomLightboxAction describes one quiet footer action pill inside DarkroomLightbox.
type DarkroomLightboxAction struct {
	ID       string
	Label    string
	Icon     *ui.SVG
	Primary  bool
	Disabled bool
	OnClick  func()
}

// DarkroomLightboxState tracks interactive zoom, HUD chrome visibility, and swipe-to-dismiss state.
type DarkroomLightboxState struct {
	Zoom         float32
	ChromeHidden bool
	DragOffset   ui.Point
	draggingPrev bool
}

// DarkroomLightboxProps configures the darkroom specimen/image viewer.
type DarkroomLightboxProps struct {
	Key          any
	Title        string
	FormatBadge  string
	MetaSummary  string
	Caption      string
	HeroMatchKey any
	Image        ui.ImageSource
	RenderImage  func(zoom float32)
	Actions      []DarkroomLightboxAction
	OnClose      func()
}

func computeLightboxDismissMetrics(dragY, winH float32) (dismissThreshold, scrimAlpha, dragScale float32) {
	dismissThreshold = lightboxDefaultDismissY
	if winH > 0 {
		if cand := winH * 0.16; cand < dismissThreshold {
			dismissThreshold = max(72, cand)
		}
	}
	if dragY <= 0 {
		return dismissThreshold, 1.0, 1.0
	}
	progress := float32(math.Min(1.0, float64(dragY/(dismissThreshold*2.2))))
	scrimAlpha = 1.0 - progress*0.65
	if scrimAlpha < 0.30 {
		scrimAlpha = 0.30
	}
	scaleProgress := float32(math.Min(1.0, float64(dragY/(dismissThreshold*2.6))))
	dragScale = 1.0 - scaleProgress*0.12
	if dragScale < 0.88 {
		dragScale = 0.88
	}
	return dismissThreshold, scrimAlpha, dragScale
}

// DarkroomLightbox renders an immersive darkroom photo/specimen viewer inside ui.Overlay
// with vertical swipe-to-dismiss at 1.0x zoom, single-tap HUD chrome toggle, double-click
// 1.0x <-> 2.0x zoom, and a tabular (tnum) scientific footer strip.
func DarkroomLightbox(tok theme.Tokens, open *bool, st *DarkroomLightboxState, props DarkroomLightboxProps) {
	c := ui.Current()
	if c == nil || open == nil {
		return
	}
	if !*open {
		if st != nil {
			st.DragOffset = ui.Point{}
			st.draggingPrev = false
			st.ChromeHidden = false
			st.Zoom = lightboxMinZoom
		}
		return
	}

	rootKey := props.Key
	if rootKey == nil {
		rootKey = "kit-darkroom-lightbox"
	}

	ui.Overlay(func() {
		root := ui.Themed(theme.DarkTheme()).Key(rootKey).Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent)).Modal()
		if st == nil {
			st = &DarkroomLightboxState{Zoom: lightboxMinZoom}
		}
		if st.Zoom < lightboxMinZoom {
			st.Zoom = lightboxMinZoom
		} else if st.Zoom > lightboxMaxZoom {
			st.Zoom = lightboxMaxZoom
		}

		zoomSig := ui.NewSignal(st.Zoom)
		chromeHiddenSig := ui.NewSignal(st.ChromeHidden)
		dragSig := ui.NewSignal(st.DragOffset)

		closeLightbox := func() {
			*open = false
			st.DragOffset = ui.Point{}
			dragSig.Set(ui.Point{})
			st.draggingPrev = false
			st.ChromeHidden = false
			chromeHiddenSig.Set(false)
			st.Zoom = lightboxMinZoom
			zoomSig.Set(lightboxMinZoom)
			if props.OnClose != nil {
				props.OnClose()
			}
		}

		ui.Shortcut(0, ui.KeyEscape, closeLightbox)

		sz := c.Size().Peek()
		vw, vh := sz.Width, sz.Height
		compact := vw > 0 && vw < 680
		ins := c.SafeArea().Peek()
		topSafe, rightSafe, bottomSafe, leftSafe := ins.Top, ins.Right, ins.Bottom, ins.Left
		dismissThreshold, scrimAlpha, dragScale := computeLightboxDismissMetrics(st.DragOffset.Y, vh)

		root.Children(func() {
			ui.Box().Key("lb-scrim").Style(
				s.Position(s.Absolute),
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Background(tok.DarkroomCanvas.Alpha(scrimAlpha)),
				theme.MobileOverlayFadeTransition(),
			)

			stage := ui.ButtonBase().Key("lb-stage").Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).
				Label("暗房画布")
			if st.Zoom <= 1.01 {
				stage.Draggable(dragSig, ui.DraggableOptions{
					Axis: s.Vertical,
					Bounds: &ui.Rect{
						Y: -float32(tok.Spacing48),
						H: max(float32(tok.Spacing48)*10, vh),
					},
					Snap: func(projected ui.Point) ui.Point {
						if projected.Y >= dismissThreshold {
							closeLightbox()
							return ui.Point{Y: dismissThreshold + float32(tok.Spacing48)*3}
						}
						return ui.Point{}
					},
					Animation: theme.MotionLightbox,
				})
			}

			var lastTapAt time.Time
			var suppressNextClick bool
			stage.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress && ev.Button == 0 {
					now := ui.Current().Now()
					isDbl := ev.Clicks >= 2 || (!lastTapAt.IsZero() && now.Sub(lastTapAt) <= 120*time.Millisecond)
					if isDbl {
						lastTapAt = time.Time{}
						suppressNextClick = true
						st.ChromeHidden = false
						chromeHiddenSig.Set(false)
						if zoomSig.Peek() > 1.05 {
							st.Zoom = lightboxMinZoom
						} else {
							st.Zoom = lightboxDoubleZoom
						}
						zoomSig.Set(st.Zoom)
						return
					}
					lastTapAt = now
				}
			})
			stage.OnClick(func() {
				if suppressNextClick {
					suppressNextClick = false
					return
				}
				next := !chromeHiddenSig.Peek()
				st.ChromeHidden = next
				chromeHiddenSig.Set(next)
			})

			stage.Children(func() {
				tr := theme.DarkroomLightboxTransition()
				if props.HeroMatchKey != nil {
					tr = theme.HeroFlyTransition(props.HeroMatchKey)
				}
				hero := ui.Column().Key("lb-hero").Style(s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip), tr)
				if dragScale < 1.0 {
					hero.Style(s.Scale(dragScale))
				}
				hero.Children(func() {
					if props.RenderImage != nil {
						props.RenderImage(st.Zoom)
					} else if props.Image != nil {
						maxW := float32(840)
						maxH := float32(560)
						if vw > 0 {
							maxW = vw - float32(tok.Spacing32)
						}
						if vh > 0 {
							maxH = vh * 0.72
						}
						imgSrc := props.Image
						ui.Image(func() ui.ImageSource { return imgSrc }).
							Fit(ui.Contain).Style(
							s.Width(func() s.Length { return s.Px(maxW * zoomSig.Get()) }),
							s.Height(func() s.Length { return s.Px(maxH * zoomSig.Get()) }),
							s.Radius(float32(tok.ControlRadius)),
						)
					} else {
						ui.Column().Style(s.Width(float32(tok.Spacing48)*6), s.Height(float32(tok.Spacing48)*4), s.Align(s.Center), s.Justify(s.Center), s.Radius(float32(tok.PanelRadius)), s.Background(tok.DarkroomSurface), s.BorderWidth(1), s.BorderColor(tok.DarkroomBorder), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Icon(lucide.Image()).Style(s.Width(float32(tok.IconLg)), s.Height(float32(tok.IconLg)), s.TextColor(tok.DarkroomMuted))
							ui.Text("暂无可预览图像").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DarkroomMuted))
						})
					}
				})
			})

			ui.Show(func() bool { return !chromeHiddenSig.Get() }, func() {
				topBar := ui.Row().Key("lb-topbar").Style(
					s.Position(s.Absolute),
					s.Top(0), s.Left(0), s.Right(0),
					s.Padding(topSafe+float32(tok.Spacing12), rightSafe+float32(tok.Spacing16), float32(tok.Spacing12), leftSafe+float32(tok.Spacing16)),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
					s.Background(tok.DarkroomCanvas.Alpha(0.76)),
				)
				topBar.Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						title := props.Title
						if title == "" {
							title = "暗房检视"
						}
						maxRunes := 48
						if compact {
							maxRunes = 28
						}
						title = MiddleTruncate(title, maxRunes)
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.DarkroomText), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
						if props.FormatBadge != "" {
							renderDarkroomBadge(tok, props.FormatBadge, "")
						}
					})

					// Subtle zoom control pills (- / 100% / +)
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.DarkroomSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					zoomTrack := ui.Row().Style(s.Align(s.Center), s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.DarkroomSurface), s.BorderWidth(1), s.BorderColor(tok.DarkroomBorder), s.Gap(float32(tok.Spacing4)*0.5))
					zoomBtnRad := tok.InnerControlRadius(tok.Spacing4 / 2)
					zoomTrack.Children(func() {
						renderDarkroomIconPill("lb-zoom-out", tok, lucide.ZoomOut(), "缩小", zoomBtnRad).OnClick(func() {
							st.Zoom = max(lightboxMinZoom, zoomSig.Peek()-0.5)
							zoomSig.Set(st.Zoom)
						})
						zoomBtn := ui.ButtonBase().Key("lb-zoom-reset").
							Style(
								s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
								s.Radius(zoomBtnRad),
								s.Background(s.Transparent),
								s.Hover(s.Background(tok.DarkroomElevated)),
							).
							Label(fmt.Sprintf("%.0f%%", st.Zoom*100))
						zoomBtn.Children(func() {
							ui.Text(func() string {
								return fmt.Sprintf("%.0f%%", zoomSig.Get()*100)
							}).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.DarkroomText), s.SingleLine(true))
						})
						zoomBtn.OnClick(func() {
							if zoomSig.Peek() > 1.05 {
								st.Zoom = lightboxMinZoom
							} else {
								st.Zoom = lightboxDoubleZoom
							}
							zoomSig.Set(st.Zoom)
						})
						renderDarkroomIconPill("lb-zoom-in", tok, lucide.ZoomIn(), "放大", zoomBtnRad).OnClick(func() {
							st.Zoom = min(lightboxMaxZoom, zoomSig.Peek()+0.5)
							zoomSig.Set(st.Zoom)
						})
					})

					renderDarkroomIconPill("lb-close", tok, lucide.X(), "关闭灯箱", float32(tok.ControlRadius)).OnClick(func() {
						mygo.Haptics.Selection()
						closeLightbox()
					})
				})

				// Bottom tabular scientific footer strip
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Opacity(chromeAlpha) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				botWrap := ui.Column().Key("lb-botbar").Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Padding(float32(tok.Spacing8), rightSafe+float32(tok.Spacing16), bottomSafe+float32(tok.Spacing12), leftSafe+float32(tok.Spacing16)))
				botWrap.Children(func() {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.DarkroomSurface.Alpha(0.94)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					strip := ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.DarkroomSurface.Alpha(0.94)), s.BorderWidth(1), s.BorderColor(tok.DarkroomBorder), s.Gap(float32(tok.Spacing8)))
					if tok.SpecularRim.A > 0 {
						rim := tok.SpecularRim
						rad := float32(tok.PanelRadius)
						strip.DrawOver(func(p *ui.Painter, r ui.Rect) {
							if r.W > 4 && r.H > 4 {
								p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, rim, 1, theme.ConcentricRadius(rad, 1))
							}
						})
					}
					actionRad := tok.InnerPanelRadius(tok.Spacing8)
					strip.Children(func() {
						buildMeta := func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
								metaLine := props.MetaSummary
								zoomStr := fmt.Sprintf("%.0f%%", st.Zoom*100)
								if metaLine == "" {
									metaLine = zoomStr
								} else {
									metaLine = metaLine + " · " + zoomStr
								}
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
									if props.FormatBadge != "" {
										renderDarkroomBadge(tok, props.FormatBadge, "")
									}
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(metaLine).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.DarkroomText), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
								})
								if props.Caption != "" {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.DarkroomMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(props.Caption).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.DarkroomMuted), s.SingleLine(true), s.Ellipsis("…"))
								}
							})
						}
						buildActions := func() {
							if len(props.Actions) == 0 {
								return
							}
							limit := len(props.Actions)
							if limit > 3 {
								limit = 3
							}
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								for i := 0; i < limit; i++ {
									act := props.Actions[i]
									btn := renderDarkroomActionBtn(tok, i, act, actionRad)
									if act.OnClick != nil {
										btn.OnClick(act.OnClick)
									}
								}
							})
						}

						if compact {
							buildMeta()
							if len(props.Actions) > 0 {
								// TODO(mygo 1.0): .Background(tok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.DarkroomBorder))
								buildActions()
							}
						} else {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
								buildMeta()
								buildActions()
							})
						}
					})
				})
			})
		})
	})
}

func renderDarkroomBadge(tok theme.Tokens, format, role string) {
	lbl := format
	if role != "" && format != "" {
		lbl = role + " · " + format
	} else if role != "" {
		lbl = role
	}
	if lbl == "" {
		return
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(tok.InnerControlRadius(tok.Spacing4 / 2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.DarkroomBadgeBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.NoShrink(true), s.AlignSelf(s.Center), s.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), s.Radius(tok.InnerControlRadius(tok.Spacing4/2)), s.Background(tok.DarkroomBadgeBg), s.BorderWidth(1), s.BorderColor(tok.DarkroomBorder)).Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.DarkroomText), s.SingleLine(true))
	})
}

func renderDarkroomIconPill(key string, tok theme.Tokens, icon *ui.SVG, label string, rad float32) ui.Element {
	btn := ui.ButtonBase().Key(key).
		Style(
			s.Width(float32(tok.ButtonHeight)),
			s.Height(float32(tok.ButtonHeight)),
			s.Radius(rad),
			s.Background(tok.DarkroomSurface),
			s.BorderWidth(1),
			s.BorderColor(tok.DarkroomBorder),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Hover(s.Background(tok.DarkroomElevated)),
			s.Pressed(s.Background(tok.DarkroomElevated)),
		).
		Label(label)
	btn.Children(func() {
		ui.Icon(icon).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.DarkroomText))
	})
	return btn
}

func renderDarkroomActionBtn(tok theme.Tokens, idx int, act DarkroomLightboxAction, rad float32) ui.Element {
	bg := tok.DarkroomElevated
	fg := tok.DarkroomText
	if act.Primary {
		bg = tok.DarkroomText
		fg = tok.DarkroomCanvas
	}
	if act.Disabled {
		fg = tok.DarkroomMuted
	}
	btn := ui.ButtonBase().Key(fmt.Sprintf("lb-act-%d-%s", idx, act.ID)).
		Disabled(act.Disabled).
		Style(
			s.MinHeight(float32(tok.ButtonHeight)),
			s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
			s.Radius(rad),
			s.Background(bg),
			s.BorderWidth(1),
			s.BorderColor(tok.DarkroomBorder),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing4)),
			s.When(!act.Disabled, s.Pressed(s.Opacity(0.82))),
		).
		Label(act.Label)
	btn.Children(func() {
		if act.Icon != nil {
			ui.Icon(act.Icon).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(fg), s.NoShrink(true))
		}
		ui.Text(act.Label).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(fg), s.SingleLine(true))
	})
	return btn
}
