package kit

import (
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
)

const (
	mobileContextBreakpoint = float32(680)
	mobileSheetMinRowHeight = float32(48)

	submenuOpenDelay  = 120 * time.Millisecond
	submenuCloseDelay = 260 * time.Millisecond
	safeTrianglePadY  = float32(6)
)

type menuState struct {
	open            bool
	asSheet         bool
	below           bool
	dx, dy          float32
	focus, keyboard bool
	pointer         [2]float32
	lastItems       int

	// Cascading submenu timing & Safe Triangle state
	openSub        string
	pendingSub     string
	hoverAt        time.Time
	pendingClose   string
	leaveAt        time.Time
	exitOrigin     [2]float32
	hasExitOrigin  bool
	openSubRect    ui.Rect
	subRect        ui.Rect
	subHovered     bool
	inSafeTriangle bool
	panelRect      ui.Rect
	now            time.Time
	globalPointer  [2]float32
}

// Menu builds items inside a ContextMenu panel or mobile bottom sheet.
type Menu struct {
	c       *ui.Context
	st      *menuState
	panel   ui.Element
	tok     theme.Tokens
	moved   bool
	asSheet bool
	isSub   bool
	pending *MenuItem
	divide  bool
	shown   bool
	items   []menuRow
}

func triSign(p1, p2, p3 [2]float32) float32 {
	return (p1[0]-p3[0])*(p2[1]-p3[1]) - (p2[0]-p3[0])*(p1[1]-p3[1])
}

type menuRow struct {
	e       ui.Element
	enabled bool
}

// pointInSafeTriangle reports whether pointer p lies inside triangle (a, b, c),
// supporting both right-opening and left-opening cascading submenus.
func pointInSafeTriangle(p, a, b, c [2]float32) bool {
	d1 := triSign(p, a, b)
	d2 := triSign(p, b, c)
	d3 := triSign(p, c, a)
	hasNeg := d1 < 0 || d2 < 0 || d3 < 0
	hasPos := d1 > 0 || d2 > 0 || d3 > 0
	return !(hasNeg && hasPos)
}

// MenuItem configures a menu entry and reports whether it was activated.
type MenuItem struct {
	m               *Menu
	label, shortcut string
	disabled        bool
	check, checked  bool
	built, chosen   bool
}

func isMobileContextViewport() bool {
	c := ui.Current()
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return true
	}
	if c == nil {
		return false
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	return w > 0 && w < mobileContextBreakpoint
}

// ContextMenu attaches a right-click / keyboard context menu on desktop (via PopoverBase)
// and a touch-native LongPressed() + haptic bottom Sheet (>=48dp rows) when viewport < 680dp or on mobile OS.
func ContextMenu(target ui.Element, build func(m *Menu)) {
	c := ui.Current()
	if c == nil || build == nil {
		return
	}
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	st := ui.Local(target, "kit-context-menu", func() menuState { return menuState{} })
	if st == nil {
		return
	}
	mobileOS := runtime.GOOS == "android" || runtime.GOOS == "ios"
	mobileViewport := isMobileContextViewport()

	asked := false
	target.ContextMenu(func(*ui.Menu) { asked = true })

	if asked {
		if mobileOS {
			mygo.Haptics.Medium()
			*st = menuState{open: true, asSheet: true, focus: true, lastItems: st.lastItems}
		} else if x, y, over := target.PointerPosition(); over {
			*st = menuState{open: true, asSheet: false, dx: x, dy: y, focus: true, lastItems: st.lastItems}
		} else {
			*st = menuState{open: true, asSheet: false, below: true, focus: true, keyboard: true, lastItems: st.lastItems}
		}
	}
	if mobileViewport && target.LongPressed() {
		mygo.Haptics.Medium()
		*st = menuState{open: true, asSheet: true, focus: true, lastItems: st.lastItems}
	}

	if target.IsDisabled() && st.open {
		st.open = false
	}

	if st.asSheet {
		renderMobileContextSheet(st, build)
		return
	}
	if !st.open {
		st.openSub = ""
		st.pendingSub = ""
		st.pendingClose = ""
		st.hasExitOrigin = false
		return
	}

	tok := theme.GetTokens(c.Theme())
	anchor := ui.Box().Key(st).Size(1, 1).IgnoreInput(true)
	if st.below {
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		anchor.AttachTo(target, s.AnchorBottomStart, s.AnchorTopStart)
	} else {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		anchor.AttachTo(target, s.AnchorTopLeft, s.AnchorTopLeft).Margin(st.dy, 0, 0, st.dx)
	}

	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep st.open in a *ui.Signal and pass it
	ui.PopoverBase(anchor, &st.open, func(panel ui.Element) {
		panel.Column().
			Role(ui.RoleMenu).Focusable().
			MinWidth(180).MaxWidth(360).
			Padding(float32(tok.Spacing4)).Gap(1).
			TextColor(tok.Text).
			Transition(theme.AnchoredPopoverTransition()).
			AttachTo(anchor, s.AnchorTopLeft, s.AnchorTopLeft)
		ApplyElevation(panel, tok, ElevationFloating)

		pb := panel.Bounds()
		st.panelRect = pb
		st.now = c.Now()
		lx, ly, _ := panel.PointerPosition()
		curPtr := [2]float32{pb.X + lx, pb.Y + ly}
		moved := curPtr != st.pointer
		st.pointer = curPtr
		st.globalPointer = curPtr

		st.inSafeTriangle = false
		if st.openSub != "" && st.subRect.W > 0 {
			origin := st.exitOrigin
			if !st.hasExitOrigin && st.openSubRect.W > 0 {
				origin = [2]float32{st.openSubRect.X + st.openSubRect.W*0.5, st.openSubRect.Y + st.openSubRect.H*0.5}
			}
			edgeX := st.subRect.X
			if st.subRect.X+st.subRect.W <= pb.X+pb.W*0.5 {
				edgeX = st.subRect.X + st.subRect.W
			}
			topEdge := [2]float32{edgeX, st.subRect.Y - safeTrianglePadY}
			botEdge := [2]float32{edgeX, st.subRect.Y + st.subRect.H + safeTrianglePadY}
			st.inSafeTriangle = pointInSafeTriangle(curPtr, origin, topEdge, botEdge)
		}

		subHoveredPrev := st.subHovered
		st.subHovered = false
		m := &Menu{c: c, st: st, panel: panel, tok: tok, moved: moved}
		panel.Children(func() {
			build(m)
			m.flush()
		})
		if st.openSub != "" && subHoveredPrev {
			st.pendingClose = ""
		}
		st.lastItems = len(m.items)
		switch {
		case !st.open:
		case panel.Shortcut(0, ui.KeyDown):
			m.move(1)
		case panel.Shortcut(0, ui.KeyUp):
			m.move(-1)
		case panel.Shortcut(0, ui.KeyHome):
			m.focusAt(0, 1)
		case panel.Shortcut(0, ui.KeyEnd):
			m.focusAt(len(m.items)-1, -1)
		case st.focus && st.keyboard:
			m.focusAt(0, 1)
		case st.focus:
			panel.Focus()
		}
		st.focus = false
	})
}

func renderMobileContextSheet(st *menuState, build func(m *Menu)) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	rowH := float32(tok.Spacing48)
	if rowH < mobileSheetMinRowHeight {
		rowH = mobileSheetMinRowHeight
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, winH := c.Size()
	if winH <= 0 {
		winH = 800
	}
	estCount := st.lastItems
	if estCount <= 0 {
		estCount = 5
	}
	needH := float32(estCount)*rowH + rowH + float32(tok.Spacing32) + float32(tok.Spacing24)
	detent := needH / winH
	if detent < 0.34 {
		detent = 0.34
	}
	if detent > 0.88 {
		detent = 0.88
	}
	detents := []float32{detent}
	if detent < 0.82 {
		detents = append(detents, 0.88)
	}
	bg := tok.Surface

	mobile.Sheet(&st.open, mobile.SheetOptions{
		Detents:    detents,
		Background: &bg,
		Label:      "操作菜单",
	}, func() {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(float32(tok.Spacing4), float32(tok.Spacing16), float32(tok.Spacing12), float32(tok.Spacing16)), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				m := &Menu{c: c, st: st, tok: tok, asSheet: true}
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Background(tok.Surface), s.Gap(float32(tok.Spacing4))).Children(func() {
					build(m)
					m.flush()
				})
				st.lastItems = len(m.items)
			})
			// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
			// TODO(mygo 1.0): .MinHeight(rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			cancelBtn := ui.ButtonBase().Key("kit-sheet-cancel").Style(s.Width(s.Fill), s.MinHeight(rowH), s.Radius(tok.InnerPanelRadius(tok.Spacing4)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.HairlineDivider), s.Align(s.Center), s.Justify(s.Center)).Label("取消")
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			if cancelBtn.Pressed() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				cancelBtn.Background(tok.GhostActive)
			}
			cancelBtn.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("取消").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Accent))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if st.open && cancelBtn.Clicked() {
				mygo.Haptics.Selection()
				st.open = false
			}
		})
	})
}

func (m *Menu) Item(label string) *MenuItem {
	m.flush()
	it := &MenuItem{m: m, label: label}
	m.pending = it
	return it
}

func (m *Menu) Separator() {
	m.flush()
	m.divide = true
}

func (m *Menu) Group(label string, build func(m *Menu)) {
	m.flush()
	m.dividing()
	// TODO(mygo 1.0): .FontSize(float32(m.tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(m.tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(m.tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(m.c, label).
		Style(s.FontSize(float32(m.tok.TextMeta)), s.TextColor(m.tok.TextMuted), s.Padding(float32(m.tok.Spacing8), float32(m.tok.Spacing8), float32(m.tok.Spacing4), float32(m.tok.Spacing8)), s.SingleLine(true), s.Ellipsis("…"))
	m.shown = true
	build(m)
	m.flush()
}

func (m *Menu) dividing() {
	if m.divide && m.shown {
		// TODO(mygo 1.0): .Margin(float32(m.tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(m.tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box(m.c).Style(s.Width(s.Fill), s.Height(1), s.Margin(float32(m.tok.Spacing4), float32(m.tok.Spacing8), float32(m.tok.Spacing4), float32(m.tok.Spacing8)), s.Background(m.tok.HairlineDivider), s.NoShrink(true))
	}
	m.divide = false
}

func (it *MenuItem) Disabled(d bool) *MenuItem {
	it.disabled = d
	return it
}

func (it *MenuItem) Checked(on bool) *MenuItem {
	it.check, it.checked = true, on
	return it
}

func (it *MenuItem) Shortcut(hint string) *MenuItem {
	it.shortcut = hint
	return it
}

func (it *MenuItem) Chosen() bool {
	it.m.flush()
	return it.chosen
}

// Submenu adds a cascading submenu entry on desktop with open/close delays and
// a Safe Triangle pointer corridor, and degrades cleanly to a labeled section on mobile sheets.
func (m *Menu) Submenu(label string, build func(sub *Menu)) {
	m.flush()
	if build == nil {
		return
	}
	if m.asSheet {
		m.Group(label, build)
		return
	}
	m.dividing()
	m.shown = true
	c, tok, st := m.c, m.tok, m.st
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase(c).Key(len(m.items)).Label(label).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(tok.InnerPanelRadius(tok.Spacing4)), s.Justify(s.Start), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.TextColor(tok.Text)).Role(ui.RoleMenuItem)
	m.items = append(m.items, menuRow{e: b, enabled: true})

	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := b.Hovered()
	isOpen := st.openSub == label
	if isOpen {
		st.openSubRect = b.Bounds()
		if !st.hasExitOrigin {
			st.exitOrigin = [2]float32{st.openSubRect.X + st.openSubRect.W*0.5, st.openSubRect.Y + st.openSubRect.H*0.5}
			st.hasExitOrigin = true
		}
	}

	if hovered {
		if isOpen {
			st.pendingClose = ""
			st.pendingSub = ""
			st.exitOrigin = st.globalPointer
			st.hasExitOrigin = true
		} else if !st.inSafeTriangle {
			canSwitch := st.openSub == ""
			if !canSwitch {
				if st.pendingClose != st.openSub {
					st.pendingClose = st.openSub
					st.leaveAt = st.now
				}
				rem := submenuCloseDelay - st.now.Sub(st.leaveAt)
				if rem <= 0 {
					canSwitch = true
				} else {
					c.After(rem)
				}
			}
			if canSwitch {
				if st.pendingSub != label {
					st.pendingSub = label
					st.hoverAt = st.now
					c.After(submenuOpenDelay)
				} else {
					rem := submenuOpenDelay - st.now.Sub(st.hoverAt)
					if rem <= 0 {
						st.openSub = label
						st.pendingSub = ""
						st.pendingClose = ""
						st.openSubRect = b.Bounds()
						st.exitOrigin = st.globalPointer
						st.hasExitOrigin = true
						isOpen = true
					} else {
						c.After(rem)
					}
				}
			}
		}
	} else if st.pendingSub == label {
		st.pendingSub = ""
	}

	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if b.Clicked() || (b.Focused() && m.panel.Shortcut(0, ui.KeyRight)) {
		st.openSub = label
		st.pendingSub = ""
		st.pendingClose = ""
		st.openSubRect = b.Bounds()
		st.exitOrigin = [2]float32{st.openSubRect.X + st.openSubRect.W*0.5, st.openSubRect.Y + st.openSubRect.H*0.5}
		st.hasExitOrigin = true
		isOpen = true
	}

	hoverBg := s.Transparent
	switch {
	case hovered && m.moved && !b.Focused():
		// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
		b.Focus()
		fallthrough
	case hovered, b.Focused(), isOpen:
		hoverBg = tok.GhostHover
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Background(b.AnimateColor("kit-cm-sub-bg", hoverBg, theme.MotionInstant))
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(c, label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(float32(tok.TextData)))
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(c, lucide.ChevronRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(s.TextColor(tok.TextMuted), s.NoShrink(true))
	})

	if isOpen {
		subOpen := true
		anchorSelf, anchorTarget := s.AnchorTopStart, s.AnchorTopEnd
		winW, _ := c.Size()
		if winW > 0 && st.panelRect.X+st.panelRect.W+float32(tok.Spacing48)*4 > winW {
			anchorSelf, anchorTarget = s.AnchorTopEnd, s.AnchorTopStart
		}
		// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep subOpen in a *ui.Signal and pass it
		ui.PopoverBase(c, b, &subOpen, func(subPanel ui.Element) {
			subPanel.Column().
				Role(ui.RoleMenu).Focusable().
				MinWidth(168).MaxWidth(320).
				Padding(float32(tok.Spacing4)).Gap(1).
				TextColor(tok.Text).
				Transition(theme.AnchoredPopoverTransition()).
				AttachTo(b, anchorSelf, anchorTarget)
			ApplyElevation(subPanel, tok, ElevationFloating)

			sx, sy, overSub := subPanel.PointerPosition()
			sb := subPanel.Bounds()
			st.subRect = sb
			if overSub {
				st.subHovered = true
				st.pendingClose = ""
			}
			subPtr := [2]float32{sb.X + sx, sb.Y + sy}
			subMoved := subPtr != st.pointer
			subMenu := &Menu{c: c, st: st, panel: subPanel, tok: tok, moved: subMoved, isSub: true}
			subPanel.Children(func() {
				build(subMenu)
				subMenu.flush()
			})
			switch {
			case subPanel.Shortcut(0, ui.KeyLeft):
				st.openSub = ""
				// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
				b.Focus()
			case subPanel.Shortcut(0, ui.KeyDown):
				subMenu.move(1)
			case subPanel.Shortcut(0, ui.KeyUp):
				subMenu.move(-1)
			}
		})
		if !subOpen {
			st.openSub = ""
		}
	}
}

func (m *Menu) flush() {
	it := m.pending
	if it == nil || it.built {
		return
	}
	m.pending, it.built = nil, true
	m.dividing()
	m.shown = true
	c, tok := m.c, m.tok
	if m.asSheet {
		if len(m.items) > 0 && m.shown {
			// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box(c).Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider), s.NoShrink(true))
		}
		rowH := float32(tok.Spacing48)
		if rowH < mobileSheetMinRowHeight {
			rowH = mobileSheetMinRowHeight
		}
		// TODO(mygo 1.0): .MinHeight(rowH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := ui.ButtonBase(c).Key(len(m.items)).Label(it.label).Disabled(it.disabled).
			Style(s.Width(s.Fill), s.MinWidth(0), s.MinHeight(rowH), s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), s.Radius(tok.InnerPanelRadius(tok.Spacing4)), s.Justify(s.Start), s.Align(s.Center), s.Gap(float32(tok.Spacing12)), s.TextColor(tok.Text))
		if it.check {
			b.Role(ui.RoleMenuItemCheckBox).Checked(it.checked)
		} else {
			b.Role(ui.RoleMenuItem)
		}
		m.items = append(m.items, menuRow{e: b, enabled: !it.disabled})

		bg := tok.Surface
		fg := tok.Text
		if it.disabled {
			fg = tok.TextDisabled
		} else if strings.Contains(it.label, "删除") || strings.Contains(it.label, "移入回收站") {
			fg = tok.DangerText
		}
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		if b.Pressed() && !it.disabled {
			bg = tok.GhostActive
		}
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(bg).TextColor(fg)
		b.Children(func() {
			if it.check {
				mark := ui.Box(c).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
				if it.checked {
					mark.Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(c, lucide.Check()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(s.TextColor(tok.Accent))
					})
				}
			}
			// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(c, it.label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(float32(tok.TextBody)))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if m.st.open && !it.disabled && b.Clicked() {
			mygo.Haptics.Selection()
			it.chosen, m.st.open = true, false
		}
		return
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase(c).Key(len(m.items)).Label(it.label).Disabled(it.disabled).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(tok.InnerPanelRadius(tok.Spacing4)), s.Justify(s.Start), s.Align(s.Center), s.Gap(float32(tok.Spacing8)), s.TextColor(tok.Text))
	if it.check {
		b.Role(ui.RoleMenuItemCheckBox).Checked(it.checked)
	} else {
		b.Role(ui.RoleMenuItem)
	}
	m.items = append(m.items, menuRow{e: b, enabled: !it.disabled})

	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := b.Hovered()
	if hovered && !m.isSub && m.st.openSub != "" && !m.st.inSafeTriangle && !m.st.subHovered {
		if m.st.pendingClose != m.st.openSub {
			m.st.pendingClose = m.st.openSub
			m.st.leaveAt = m.st.now
			c.After(submenuCloseDelay)
		} else {
			rem := submenuCloseDelay - m.st.now.Sub(m.st.leaveAt)
			if rem <= 0 {
				m.st.openSub = ""
				m.st.pendingClose = ""
				m.st.hasExitOrigin = false
			} else {
				c.After(rem)
			}
		}
	}

	hoverBg := s.Transparent
	switch {
	case it.disabled:
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		b.TextColor(tok.TextDisabled)
	case hovered && m.moved && !b.Focused():
		// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
		b.Focus()
		fallthrough
	case hovered, b.Focused():
		hoverBg = tok.GhostHover
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Background(b.AnimateColor("kit-cm-bg", hoverBg, theme.MotionInstant))
	b.Children(func() {
		if it.check {
			mark := ui.Box(c).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(s.NoShrink(true))
			if it.checked {
				mark.Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(c, lucide.Check()).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(s.TextColor(tok.Accent))
				})
			}
		}
		// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(c, it.label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(float32(tok.TextData)))
		if it.shortcut != "" {
			Keycap(c, tok, it.shortcut)
		}
	})
	// TODO(mygo 1.0): this handler changes it.chosen, m.st.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		it.chosen, m.st.open = true, false
	})
}

func (m *Menu) move(step int) {
	at := -1
	for i, r := range m.items {
		if r.e.Focused() {
			at = i
		}
	}
	if at < 0 {
		if step > 0 {
			m.focusAt(0, 1)
		} else {
			m.focusAt(len(m.items)-1, -1)
		}
		return
	}
	n := len(m.items)
	for i := 1; i <= n; i++ {
		if r := m.items[((at+step*i)%n+n)%n]; r.enabled {
			r.e.Focus()
			return
		}
	}
}

func (m *Menu) focusAt(i, step int) {
	for ; i >= 0 && i < len(m.items); i += step {
		if m.items[i].enabled {
			m.items[i].e.Focus()
			return
		}
	}
}
