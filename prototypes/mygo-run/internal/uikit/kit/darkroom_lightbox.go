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
	lightboxMinZoom         = float32(0.5)
	lightboxDefaultZoom     = float32(1.0)
	lightboxDoubleZoom      = float32(2.0)
	lightboxMaxZoom         = float32(8.0)
	lightboxDragClickGuard  = float32(6.0)
)

// ComputeLightboxPointerZoom computes pointer-centered focal-point zoom pan adjustment
// using the exact invariant:
//
//	panX' = cursorX - (cursorX - panX) * (nextScale / prevScale)
//	panY' = cursorY - (cursorY - panY) * (nextScale / prevScale)
//
// cursorX and cursorY are coordinates relative to the viewport/stage center.
// Scales are clamped strictly to [0.5, 8.0].
func ComputeLightboxPointerZoom(cursorX, cursorY float32, pan ui.Point, prevScale, nextScale float32) (ui.Point, float32) {
	if prevScale <= 0 {
		prevScale = lightboxDefaultZoom
	}
	if nextScale < lightboxMinZoom {
		nextScale = lightboxMinZoom
	} else if nextScale > lightboxMaxZoom {
		nextScale = lightboxMaxZoom
	}
	if nextScale <= lightboxDefaultZoom+0.01 {
		return ui.Point{}, nextScale
	}
	ratio := nextScale / prevScale
	return ui.Point{
		X: cursorX - (cursorX-pan.X)*ratio,
		Y: cursorY - (cursorY-pan.Y)*ratio,
	}, nextScale
}

// ClampLightboxPan clamps a pan offset so the zoomed image never detaches past viewport edges.
func ClampLightboxPan(pt ui.Point, zoom, vw, vh, contentW, contentH float32, allowSmallFallback bool) ui.Point {
	return clampLightboxPan(pt, zoom, vw, vh, contentW, contentH, allowSmallFallback)
}

// DarkroomLightboxAction describes one quiet footer action pill inside DarkroomLightbox.
type DarkroomLightboxAction struct {
	ID       string
	Label    string
	Icon     *ui.SVG
	Primary  bool
	Active   bool
	Disabled bool
	OnClick  func()
}

// DarkroomLightboxState tracks interactive zoom, pan, HUD chrome visibility, and swipe-to-dismiss state.
type DarkroomLightboxState struct {
	Zoom         float32
	PanOffset    ui.Point
	ChromeHidden bool
	DragOffset   ui.Point
	draggingPrev bool
	lastImageKey any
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
	Tools        []DarkroomLightboxAction
	Drawer       func()
	OnPrev        func()
	OnNext        func()
	OnSpace       func()
	OnEscape      func() bool // Single authoritative Esc unwind callback; return true when host consumed Esc.
	OnContextMenu func(m *Menu)
	OnClose       func()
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

func lightboxImageIntrinsicSize(img ui.ImageSource) (w, h float32) {
	switch src := img.(type) {
	case *ui.Bitmap:
		if src != nil {
			bw, bh := src.Size()
			return float32(bw), float32(bh)
		}
	case *ui.SVG:
		if src != nil {
			return src.Size()
		}
	}
	return 0, 0
}

func computeLightboxFittedSize(img ui.ImageSource, vw, vh, pad float32) (fitW, fitH float32) {
	maxW := float32(840)
	maxH := float32(560)
	if vw > 0 {
		maxW = max(float32(120), vw-pad)
	}
	if vh > 0 {
		maxH = max(float32(120), vh*0.72)
	}
	iw, ih := lightboxImageIntrinsicSize(img)
	if iw > 0 && ih > 0 {
		scale := min(maxW/iw, maxH/ih)
		return iw * scale, ih * scale
	}
	return maxW, maxH
}

func computeLightboxPanBounds(zoom, vw, vh, contentW, contentH float32, allowSmallFallback bool) (maxPanX, maxPanY float32) {
	if zoom <= 1.01 {
		return 0, 0
	}
	if vw <= 0 {
		vw = 840
	}
	if vh <= 0 {
		vh = 560
	}
	if contentW > 0 && contentH > 0 {
		if overX := (contentW - vw) * 0.5; overX > 0 {
			maxPanX = overX
		}
		if overY := (contentH - vh) * 0.5; overY > 0 {
			maxPanY = overY
		}
		if maxPanX == 0 && maxPanY == 0 && allowSmallFallback {
			maxPanX = min(vw*0.25, contentW*(zoom-1.0)*0.5)
			maxPanY = min(vh*0.25, contentH*(zoom-1.0)*0.5)
		}
		return maxPanX, maxPanY
	}
	scaledW := max(float32(120), vw-32) * zoom
	scaledH := max(float32(120), vh*0.72) * zoom
	if overX := (scaledW - vw) * 0.5; overX > 0 {
		maxPanX = overX
	}
	if overY := (scaledH - vh) * 0.5; overY > 0 {
		maxPanY = overY
	}
	return maxPanX, maxPanY
}

func clampLightboxPan(pt ui.Point, zoom, vw, vh, contentW, contentH float32, allowSmallFallback bool) ui.Point {
	if zoom <= 1.01 {
		return ui.Point{}
	}
	mx, my := computeLightboxPanBounds(zoom, vw, vh, contentW, contentH, allowSmallFallback)
	return ui.Point{
		X: min(mx, max(-mx, pt.X)),
		Y: min(my, max(-my, pt.Y)),
	}
}

// DarkroomLightbox renders an immersive darkroom photo/specimen viewer inside ui.Overlay
// with vertical swipe-to-dismiss at 1.0x zoom, smooth 2D pan at >1.0x zoom, single-tap HUD
// chrome toggle, double-click 1.0x <-> 2.0x zoom, +/=/-/0 shortcuts, and a tabular (tnum)
// scientific footer strip.
func DarkroomLightbox(tok theme.Tokens, open *bool, st *DarkroomLightboxState, props DarkroomLightboxProps) {
	c := ui.Current()
	if c == nil || open == nil {
		return
	}
	if !*open {
		if st != nil {
			st.DragOffset = ui.Point{}
			st.PanOffset = ui.Point{}
			st.draggingPrev = false
			st.ChromeHidden = false
			st.Zoom = lightboxDefaultZoom
			st.lastImageKey = nil
		}
		return
	}

	rootKey := props.Key
	if rootKey == nil {
		rootKey = "kit-darkroom-lightbox"
	}

	ui.Overlay(func() {
		root := ui.Themed(theme.DarkTheme()).Key(rootKey).Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent), s.Overflow(s.Clip)).Modal()
		if st == nil {
			st = &DarkroomLightboxState{Zoom: lightboxDefaultZoom}
		}
		if st.Zoom == 0 {
			st.Zoom = lightboxDefaultZoom
		} else if st.Zoom < lightboxMinZoom {
			st.Zoom = lightboxMinZoom
		} else if st.Zoom > lightboxMaxZoom {
			st.Zoom = lightboxMaxZoom
		}
		imgKey := props.HeroMatchKey
		if imgKey == nil {
			imgKey = props.Title
		}
		if imgKey != nil && st.lastImageKey != nil && st.lastImageKey != imgKey {
			st.PanOffset = ui.Point{}
			st.DragOffset = ui.Point{}
		}
		st.lastImageKey = imgKey
		if st.Zoom <= 1.01 {
			st.PanOffset = ui.Point{}
			st.DragOffset = ui.Point{}
		}

		sz := c.Size().Peek()
		vw, vh := sz.Width, sz.Height
		compact := vw > 0 && vw < 680
		ins := c.SafeArea().Peek()
		topSafe, rightSafe, bottomSafe, leftSafe := ins.Top, ins.Right, ins.Bottom, ins.Left
		dismissThreshold, _, _ := computeLightboxDismissMetrics(0, vh)

		fitW, fitH := computeLightboxFittedSize(props.Image, vw, vh, float32(tok.Spacing32))
		var heroEl ui.Element
		scaledContentSize := func(zoom float32) (float32, float32, bool) {
			if props.RenderImage != nil {
				if heroEl.Valid() {
					b := heroEl.LayoutBounds()
					if b.W > 0 && b.H > 0 {
						return b.W, b.H, true
					}
				}
				return 0, 0, true
			}
			if props.Image != nil {
				return fitW * zoom, fitH * zoom, false
			}
			return 0, 0, false
		}

		initCW, initCH, initFallback := scaledContentSize(st.Zoom)
		initPan := clampLightboxPan(st.PanOffset, st.Zoom, vw, vh, initCW, initCH, initFallback)
		if st.Zoom <= 1.01 {
			initPan = ui.Point{}
		}
		zoomSig := ui.NewSignal(st.Zoom)
		panSig := ui.NewSignal(initPan)
		chromeHiddenSig := ui.NewSignal(st.ChromeHidden)
		dragSig := ui.NewSignal(initPan)
		dragShownSig := ui.NewSignal(initPan)
		draggingSig := ui.NewSignal(false)
		closing := false

		// Ensure fresh open never carries stale swipe-dismiss DragOffset from a prior close.
		// dragSig and dragShownSig are already initialized from zeroed initPan above.
		if st.Zoom <= 1.01 {
			st.DragOffset = ui.Point{}
		}

		ui.Watch(dragSig.Get, func(cur, _ ui.Point) {
			if closing || !*open {
				return
			}
			st.DragOffset = cur
		})
		ui.Watch(panSig.Get, func(cur, _ ui.Point) {
			if closing || !*open {
				return
			}
			st.PanOffset = cur
		})

		setZoomAt := func(next, cursorX, cursorY float32, resetPan bool) {
			prev := zoomSig.Peek()
			if prev <= 0 {
				prev = lightboxDefaultZoom
			}
			var nextPan ui.Point
			if resetPan {
				if next < lightboxMinZoom {
					next = lightboxMinZoom
				} else if next > lightboxMaxZoom {
					next = lightboxMaxZoom
				}
				nextPan = ui.Point{}
			} else {
				nextPan, next = ComputeLightboxPointerZoom(cursorX, cursorY, panSig.Peek(), prev, next)
			}
			st.Zoom = next
			zoomSig.Set(next)
			if resetPan || next <= lightboxDefaultZoom+0.01 {
				st.PanOffset = ui.Point{}
				st.DragOffset = ui.Point{}
				panSig.Set(ui.Point{})
				dragSig.Set(ui.Point{})
				dragShownSig.Set(ui.Point{})
			} else {
				cw, ch, fb := scaledContentSize(next)
				clamped := clampLightboxPan(nextPan, next, vw, vh, cw, ch, fb)
				st.PanOffset = clamped
				st.DragOffset = clamped
				panSig.Set(clamped)
				dragSig.Set(clamped)
				dragShownSig.Set(clamped)
			}
		}
		setZoom := func(next float32, resetPan bool) {
			setZoomAt(next, 0, 0, resetPan)
		}

		zoomIn := func() { setZoom(zoomSig.Peek()+0.5, false) }
		zoomOut := func() { setZoom(zoomSig.Peek()-0.5, false) }
		zoomReset := func() { setZoom(lightboxDefaultZoom, true) }

		closeLightbox := func() {
			closing = true
			*open = false
			st.DragOffset = ui.Point{}
			dragSig.Set(ui.Point{})
			dragShownSig.Set(ui.Point{})
			st.PanOffset = ui.Point{}
			panSig.Set(ui.Point{})
			st.draggingPrev = false
			st.ChromeHidden = false
			chromeHiddenSig.Set(false)
			st.Zoom = lightboxDefaultZoom
			zoomSig.Set(lightboxDefaultZoom)
			st.lastImageKey = nil
			if props.OnClose != nil {
				props.OnClose()
			}
		}

		ui.Shortcut(0, ui.KeyEscape, func() {
			if props.OnEscape != nil && props.OnEscape() {
				return
			}
			closeLightbox()
		})
		ui.Shortcut(0, ui.KeyEqual, zoomIn)
		ui.Shortcut(ui.Shift, ui.KeyEqual, zoomIn)
		ui.Shortcut(0, ui.KeyMinus, zoomOut)
		ui.Shortcut(0, ui.Key0, zoomReset)
		ui.Shortcut(0, ui.Key1, zoomReset)
		if props.OnPrev != nil {
			ui.Shortcut(0, ui.KeyLeft, func() {
				st.PanOffset = ui.Point{}
				st.DragOffset = ui.Point{}
				panSig.Set(ui.Point{})
				dragSig.Set(ui.Point{})
				dragShownSig.Set(ui.Point{})
				props.OnPrev()
			})
		}
		if props.OnNext != nil {
			ui.Shortcut(0, ui.KeyRight, func() {
				st.PanOffset = ui.Point{}
				st.DragOffset = ui.Point{}
				panSig.Set(ui.Point{})
				dragSig.Set(ui.Point{})
				dragShownSig.Set(ui.Point{})
				props.OnNext()
			})
		}
		if props.OnSpace != nil {
			ui.Shortcut(0, ui.KeySpace, props.OnSpace)
		}

		var lastTapAt time.Time
		var suppressNextClick bool
		var pointerDownAt ui.Point
		var pointerActive bool

		root.Children(func() {
			ui.Box().Key("lb-scrim").Style(
				s.Position(s.Absolute),
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Background(func() s.Color {
					if zoomSig.Get() > 1.01 || !draggingSig.Get() {
						return tok.DarkroomCanvas
					}
					_, scrimAlpha, _ := computeLightboxDismissMetrics(dragShownSig.Get().Y, vh)
					return tok.DarkroomCanvas.Alpha(scrimAlpha)
				}),
				theme.MobileOverlayFadeTransition(),
			)

			stage := ui.ButtonBase().Key("lb-stage").Style(
				s.Position(s.Absolute),
				s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Label("暗房画布")
			stage.Draggable(dragSig, ui.DraggableOptions{
				Dragging: draggingSig,
				Shown:    dragShownSig,
				Snap: func(projected ui.Point) ui.Point {
					curZoom := zoomSig.Peek()
					if curZoom <= 1.01 {
						if projected.Y >= dismissThreshold {
							closeLightbox()
							return ui.Point{Y: dismissThreshold + float32(tok.Spacing48)*3}
						}
						st.PanOffset = ui.Point{}
						panSig.Set(ui.Point{})
						return ui.Point{}
					}
					cw, ch, fb := scaledContentSize(curZoom)
					clamped := clampLightboxPan(projected, curZoom, vw, vh, cw, ch, fb)
					st.PanOffset = clamped
					panSig.Set(clamped)
					return clamped
				},
				Animation: theme.MotionLightbox,
			})

			if props.OnContextMenu != nil {
				ContextMenu(stage, tok, props.OnContextMenu)
			}

			// Pointer-centered wheel zoom (0.5x–8.0x) and trackpad pinch zoom (FE-2026-013).
			stage.OnScroll(func(ev ui.ScrollEvent) bool {
				if ev.DY == 0 {
					return false
				}
				curZoom := zoomSig.Peek()
				factor := float32(math.Exp(float64(-ev.DY) * 0.0028))
				nextZoom := curZoom * factor
				cx := ev.X - vw*0.5
				cy := ev.Y - vh*0.5
				setZoomAt(nextZoom, cx, cy, false)
				return true
			})
			stage.OnPinch(func(p ui.Pinch) {
				if p.Scale <= 0 {
					return
				}
				curZoom := zoomSig.Peek()
				nextZoom := curZoom * p.Scale
				cx := p.X - vw*0.5
				cy := p.Y - vh*0.5
				setZoomAt(nextZoom, cx, cy, false)
			})

			stage.OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button == 0 {
						pointerDownAt = ui.Point{X: ev.X, Y: ev.Y}
						pointerActive = true
						now := ui.Current().Now()
						isDbl := ev.Clicks >= 2 || (!lastTapAt.IsZero() && now.Sub(lastTapAt) <= 220*time.Millisecond)
						if isDbl {
							lastTapAt = time.Time{}
							suppressNextClick = true
							st.ChromeHidden = false
							chromeHiddenSig.Set(false)
							if zoomSig.Peek() > lightboxDefaultZoom+0.05 {
								setZoom(lightboxDefaultZoom, true)
							} else {
								cx := ev.X - vw*0.5
								cy := ev.Y - vh*0.5
								setZoomAt(lightboxDoubleZoom, cx, cy, false)
							}
							return
						}
						lastTapAt = now
					}
				case ui.PointerMove:
					if pointerActive {
						dx := ev.X - pointerDownAt.X
						dy := ev.Y - pointerDownAt.Y
						if dx*dx+dy*dy >= lightboxDragClickGuard*lightboxDragClickGuard {
							suppressNextClick = true
						}
					}
				case ui.PointerRelease, ui.PointerCancel:
					if pointerActive {
						dx := ev.X - pointerDownAt.X
						dy := ev.Y - pointerDownAt.Y
						if dx*dx+dy*dy >= lightboxDragClickGuard*lightboxDragClickGuard {
							suppressNextClick = true
						}
					}
					pointerActive = false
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
				hero := ui.Column().Key("lb-hero").Style(
					s.Align(s.Center),
					s.Justify(s.Center),
					s.NoShrink(true),
					tr,
					s.Scale(func() float32 {
						if zoomSig.Get() > 1.01 || !draggingSig.Get() {
							return 1.0
						}
						_, _, dragScale := computeLightboxDismissMetrics(dragShownSig.Get().Y, vh)
						return dragScale
					}),
				)
				heroEl = hero
				hero.Children(func() {
					if props.RenderImage != nil {
						ui.Dynamic(func() {
							props.RenderImage(zoomSig.Get())
						})
					} else if props.Image != nil {
						imgSrc := props.Image
						ui.Image(func() ui.ImageSource { return imgSrc }).
							Fit(ui.Contain).Style(
							s.Width(func() s.Length { return s.Px(fitW * zoomSig.Get()) }),
							s.Height(func() s.Length { return s.Px(fitH * zoomSig.Get()) }),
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
					s.Background(func() s.Color {
						if zoomSig.Get() > 1.01 {
							return tok.DarkroomCanvas.Alpha(0.96)
						}
						return tok.DarkroomCanvas.Alpha(0.88)
					}),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(func() s.Color {
						if zoomSig.Get() > 1.01 {
							return tok.DarkroomBorder
						}
						return s.Transparent
					}),
				)
				topBar.Children(func() {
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
						ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.DarkroomText), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
						if props.FormatBadge != "" {
							renderDarkroomBadge(tok, props.FormatBadge, "")
						}
					})

					// Subtle zoom control pills (- / 100% / +)
					zoomTrack := ui.Row().Style(s.Align(s.Center), s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.DarkroomSurface), s.BorderWidth(1), s.BorderColor(tok.DarkroomBorder), s.Gap(float32(tok.Spacing4)*0.5))
					zoomBtnRad := tok.InnerControlRadius(tok.Spacing4 / 2)
					zoomTrack.Children(func() {
						renderDarkroomIconPill("lb-zoom-out", tok, lucide.ZoomOut(), "缩小", zoomBtnRad).OnClick(zoomOut)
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
								zoomReset()
							} else {
								setZoom(lightboxDoubleZoom, false)
							}
						})
						renderDarkroomIconPill("lb-zoom-in", tok, lucide.ZoomIn(), "放大", zoomBtnRad).OnClick(zoomIn)
					})

					renderDarkroomIconPill("lb-close", tok, lucide.X(), "关闭灯箱", float32(tok.ControlRadius)).OnClick(func() {
						mygo.Haptics.Selection()
						closeLightbox()
					})
				})

				// Bottom tabular scientific footer strip
				botWrap := ui.Column().Key("lb-botbar").Style(s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.Padding(float32(tok.Spacing8), rightSafe+float32(tok.Spacing16), bottomSafe+float32(tok.Spacing12), leftSafe+float32(tok.Spacing16)))
				botWrap.Children(func() {
					strip := ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.DarkroomSurface.Alpha(0.94)), s.BorderWidth(1), s.BorderColor(tok.DarkroomBorder), s.Gap(float32(tok.Spacing8)))
					if tok.DarkroomBorder.A > 0 {
						rim := tok.DarkroomBorder
						rad := float32(tok.PanelRadius)
						strip.DrawOver(func(p *ui.Painter, r ui.Rect) {
							if r.W > 4 && r.H > 4 {
								p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, rim, 1, theme.ConcentricRadius(rad, 1))
							}
						})
					}
					actionRad := tok.InnerPanelRadius(tok.Spacing8)
					strip.Children(func() {
						if props.Drawer != nil {
							props.Drawer()
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.DarkroomBorder))
						}
						buildMeta := func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
								metaSummary := props.MetaSummary
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Text(func() string {
										zoomStr := fmt.Sprintf("%.0f%%", zoomSig.Get()*100)
										if metaSummary == "" {
											return zoomStr
										}
										return metaSummary + " · " + zoomStr
									}).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(tok.DarkroomText), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0)).TooltipTruncated()
								})
								if props.Caption != "" {
									ui.Text(props.Caption).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.DarkroomMuted), s.SingleLine(true), s.Ellipsis("…")).TooltipTruncated()
								}
							})
						}
						buildActions := func() {
							if len(props.Tools) == 0 && len(props.Actions) == 0 {
								return
							}
							toolLimit := len(props.Tools)
							if toolLimit > 3 {
								toolLimit = 3
							}
							actLimit := len(props.Actions)
							if actLimit > 4 {
								actLimit = 4
							}
							ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
								for i := 0; i < toolLimit; i++ {
									act := props.Tools[i]
									btn := renderDarkroomActionBtn(tok, i, act, actionRad)
									if act.OnClick != nil {
										btn.OnClick(act.OnClick)
									}
								}
								if toolLimit > 0 && actLimit > 0 {
									ui.Box().Style(s.Width(1), s.Height(float32(tok.Spacing16)), s.Background(tok.DarkroomBorder))
								}
								for i := 0; i < actLimit; i++ {
									act := props.Actions[i]
									btn := renderDarkroomActionBtn(tok, toolLimit+i, act, actionRad)
									if act.OnClick != nil {
										btn.OnClick(act.OnClick)
									}
								}
							})
						}

						if compact {
							buildMeta()
							if len(props.Tools) > 0 || len(props.Actions) > 0 {
								ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.DarkroomBorder))
								buildActions()
							}
						} else {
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
	border := tok.DarkroomBorder
	if act.Primary {
		bg = tok.DarkroomText
		fg = tok.DarkroomCanvas
	} else if act.Active {
		bg = tok.AccentSoftBg
		fg = tok.Accent
		border = tok.Accent.Alpha(0.55)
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
			s.BorderColor(border),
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
