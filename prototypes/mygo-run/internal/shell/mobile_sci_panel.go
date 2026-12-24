package shell

import (
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/motion"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

const (
	mobileSciPadTabSci     = "sci"
	mobileSciPadTabFmt     = "fmt"
	mobileSciPadTabCapture = "capture"

	mobileSciPadHeight     = float32(316)
	mobileSciPadReserve    = float32(332)
	mobileSciPadBarHeight  = float32(48)
	mobileSciPadKeyHeight  = float32(44)
	mobileSciPadTileHeight = float32(60)
	mobileSciPadRowHeight  = float32(50)
	mobileSciPadPillHeight = float32(44)
)

// MobileSciPadOpen reports whether the Obsidian v1.16-style bottom Scientific Panel is expanded.
func (s *Shell) MobileSciPadOpen() bool {
	if s == nil {
		return false
	}
	return s.mobileExtra().mobileSciPadOpen
}

// SetMobileSciPadOpen toggles the bottom Scientific Panel open/closed state.
func (s *Shell) SetMobileSciPadOpen(open bool) {
	if s == nil {
		return
	}
	extra := s.mobileExtra()
	if open && extra.mobileSciPadTab == "" {
		extra.mobileSciPadTab = mobileSciPadTabSci
	}
	extra.mobileSciPadOpen = open
	if open {
		s.MobileDockHidden = false
	}
}

// MobileSciPadTab returns the active Scientific Panel tab ("sci" | "fmt" | "capture").
func (s *Shell) MobileSciPadTab() string {
	if s == nil {
		return mobileSciPadTabSci
	}
	switch s.mobileExtra().mobileSciPadTab {
	case mobileSciPadTabFmt, mobileSciPadTabCapture:
		return s.mobileExtra().mobileSciPadTab
	default:
		return mobileSciPadTabSci
	}
}

// SetMobileSciPadTab selects the active Scientific Panel tab.
func (s *Shell) SetMobileSciPadTab(tab string) {
	if s == nil {
		return
	}
	switch tab {
	case mobileSciPadTabFmt, mobileSciPadTabCapture:
		s.mobileExtra().mobileSciPadTab = tab
	default:
		s.mobileExtra().mobileSciPadTab = mobileSciPadTabSci
	}
}

func (s *Shell) isMobileDocTab(activeTab *WorkspaceTab) bool {
	return activeTab != nil &&
		activeTab.Kind == TabFile &&
		(activeTab.Mode == ModeEdit || activeTab.Mode == ModeLab)
}

func (s *Shell) isMobileSciPadVisible(activeTab *WorkspaceTab) bool {
	if s == nil || !s.isMobileDocTab(activeTab) {
		return false
	}
	return s.mobileExtra().mobileSciPadOpen
}

func (s *Shell) emitMobileSciPadAction(activeTab *WorkspaceTab, action string) {
	mygo.Haptics.Selection()
	switch action {
	case "undo":
		if s.OnMobileDocToolbarAction != nil && activeTab != nil {
			s.OnMobileDocToolbarAction(*activeTab, action)
		} else if s.OnUndo != nil {
			s.OnUndo()
		}
	case "redo":
		if s.OnMobileDocToolbarAction != nil && activeTab != nil {
			s.OnMobileDocToolbarAction(*activeTab, action)
		} else if s.OnRedo != nil {
			s.OnRedo()
		}
	default:
		if s.OnMobileDocToolbarAction != nil && activeTab != nil {
			s.OnMobileDocToolbarAction(*activeTab, action)
		}
	}
	s.Invalidate()
}

type sciPadTile struct {
	key    string
	label  string
	icon   *ui.SVG
	action string
}

func mobileSciPadTabIndex(tab string) int {
	switch tab {
	case mobileSciPadTabFmt:
		return 1
	case mobileSciPadTabCapture:
		return 2
	default:
		return 0
	}
}

func mobileSciPadTabFromIndex(idx int) string {
	switch idx {
	case 1:
		return mobileSciPadTabFmt
	case 2:
		return mobileSciPadTabCapture
	default:
		return mobileSciPadTabSci
	}
}

// renderMobileSciPad renders the Obsidian v1.16-style bottom keyboard-slot Scientific Panel
// following AsterLab's PresetPaper 2A monochrome graphite-on-paper design language.
// It uses MyGo's native mobile.PageView for uninterrupted spring-physics horizontal swipe between tabs
// (zero full-tree Invalidate() during swipe!), Enter/Exit ui.Snappy slide-up/down transitions,
// vertical drag-down-to-dismiss on the top grabber bar, and mobile.Section + mobile.ListRow for quick capture.
func (s *Shell) renderMobileSciPad(tok theme.Tokens, activeTab *WorkspaceTab) {
	curTab := s.MobileSciPadTab()
	curIdx := mobileSciPadTabIndex(curTab)

	// Pure reactive Signal sync between PageView and SharedPill — NO s.Invalidate() on tab switch,
	// preserving MyGo's uninterrupted 60/120fps ui.Snappy spring momentum!
	var pageSig *ui.Signal[int]
	var tabSig *ui.Signal[string]
	tabSig = s.strChoiceSignal("mob-sci-pad-tab", curTab, func(next string) {
		if next != s.MobileSciPadTab() {
			s.SetMobileSciPadTab(next)
		}
		if pageSig != nil {
			wantIdx := mobileSciPadTabIndex(next)
			if pageSig.Peek() != wantIdx {
				pageSig.Set(wantIdx)
			}
		}
	})
	pageSig = s.intSignal("mob-sci-pad-page", curIdx, func(nextIdx int) {
		nextTab := mobileSciPadTabFromIndex(nextIdx)
		if nextTab != s.MobileSciPadTab() {
			mygo.Haptics.Selection()
			s.SetMobileSciPadTab(nextTab)
		}
		if tabSig != nil && tabSig.Peek() != nextTab {
			tabSig.Set(nextTab)
		}
	})

	// Interactive 1:1 vertical drag-down-to-dismiss on top grabber/accessory bar (matches mobile.Sheet physics)
	dragY := ui.NewSignal[float32](0)
	dragging := ui.NewSignal(false)
	var dragStartY float32
	onGrabberPointer := func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			dragStartY = ev.Window.Y
			dragging.Set(true)
			dragY.Set(0)
		case ui.PointerMove:
			if !dragging.Peek() {
				return
			}
			dy := ev.Window.Y - dragStartY
			if dy < 0 {
				// 1/3 rubber-band resistance when pulling upward past top rest
				dy = dy / 3
			}
			dragY.Set(dy)
		case ui.PointerRelease, ui.PointerCancel:
			if !dragging.Peek() {
				return
			}
			dy := dragY.Peek()
			dragging.Set(false)
			dragY.Set(0)
			if ev.Kind == ui.PointerRelease && dy > 48 {
				mygo.Haptics.Light()
				s.SetMobileSciPadOpen(false)
				s.Invalidate()
			}
		}
	}

	panel := ui.Column().Key("mob-sci-pad").Style(
		style.Position(style.Absolute),
		style.Left(0),
		style.Right(0),
		style.Bottom(0),
		style.Height(mobileSciPadHeight),
		style.Background(tok.Surface),
		style.BorderWidth(1, 0, 0, 0),
		style.BorderColor(tok.Border),
		style.Radius(float32(tok.PanelRadius), float32(tok.PanelRadius), 0, 0),
		style.Overflow(style.Clip),
		style.Enter(style.TranslatePercent(0, 100), style.Opacity(0.9)),
		style.Exit(style.TranslatePercent(0, 100), style.Opacity(0.9)),
		style.Dynamic(func() style.Attr {
			y := dragY.Get()
			if dragging.Get() {
				return style.Of(style.Y(y))
			}
			return style.Of(style.Y(y), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Opacity: true}))
		}),
	)
	panel.Children(func() {
		// 0. Subtle centered iOS grabber pill (drag down to dismiss)
		grabZone := ui.Row().Key("mob-sci-pad-grabber").Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing4)+2, 0, float32(tok.Spacing4)*0.5, 0),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Background(tok.Surface),
		).DragAxis(style.Vertical).OnPointer(onGrabberPointer)
		grabZone.Children(func() {
			ui.Box().Style(
				style.Width(float32(tok.Spacing32)+float32(tok.Spacing4)),
				style.Height(float32(tok.Spacing4)),
				style.Radius(float32(tok.PillRadius)),
				style.Background(tok.BorderStrong.Alpha(0.55)),
			)
		})

		// 1. Top Mode Accessory Bar (42px, 1px HairlineDivider bottom; also supports drag-down dismiss)
		bar := ui.Row().Key("mob-sci-pad-bar").Style(
			style.Width(style.Fill),
			style.Height(mobileSciPadBarHeight),
			style.Padding(0, float32(tok.Spacing12)),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing4)),
			style.BorderWidth(0, 0, 1, 0),
			style.BorderColor(tok.HairlineDivider),
		).DragAxis(style.Vertical).OnPointer(onGrabberPointer)
		bar.Children(func() {
			shellSharedPill(tok, tabSig, []craft.SharedPillOption[string]{
				{Value: mobileSciPadTabSci, Label: "科学"},
				{Value: mobileSciPadTabFmt, Label: "Aa"},
				{Value: mobileSciPadTabCapture, Label: "速记"},
			}, craft.SharedPillOptions{
				Compact:  true,
				MatchKey: "mob-sci-pad-tab",
				Label:    "科学面板模式",
			}, func(next string) {
				mygo.Haptics.Selection()
				s.SetMobileSciPadTab(next)
				pageSig.Set(mobileSciPadTabIndex(next))
			}).Style(style.MinHeight(mobileSciPadPillHeight))

			ui.Spacer()

			accessoryIcon := func(key, label string, icon *ui.SVG, onClick func()) {
				b := ui.ButtonBase().Key(key).Label(label).Style(
					motion.TactilePress(),
					style.Width(mobileSciPadKeyHeight),
					style.Height(mobileSciPadKeyHeight),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
					style.Pressed(style.Background(tok.GhostActive)),
				)
				b.Children(func() {
					kit.IconBox(tok, icon, tok.Text)
				})
				b.OnClick(onClick)
			}

			accessoryIcon("mob-sci-pad-undo", "撤销", lucide.Undo2(), func() {
				s.emitMobileSciPadAction(activeTab, "undo")
			})
			accessoryIcon("mob-sci-pad-redo", "重做", lucide.Redo2(), func() {
				s.emitMobileSciPadAction(activeTab, "redo")
			})
			accessoryIcon("mob-sci-pad-close", "收起科学面板", lucide.ChevronDown(), func() {
				mygo.Haptics.Light()
				s.SetMobileSciPadOpen(false)
				s.Invalidate()
			})
		})

		// 2. Native Swipeable PageView Body (tapping pill OR swiping horizontally switches tabs)
		body := ui.Column().Key("mob-sci-pad-body").Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.MinHeight(0),
			style.Overflow(style.Clip),
		)
		body.Children(func() {
			mobile.PageView(pageSig, 3, func(pageIdx int) {
				pagePad := ui.Column().Style(
					style.Width(style.Fill),
					style.Height(style.Fill),
					style.Background(tok.Surface),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12), float32(tok.Spacing12), float32(tok.Spacing12)),
					style.Gap(float32(tok.Spacing8)),
				)
				pagePad.Children(func() {
					switch pageIdx {
					case 1:
						s.renderMobileSciPadFormatTab(tok, activeTab)
					case 2:
						s.renderMobileSciPadCaptureTab(tok, activeTab)
					default:
						s.renderMobileSciPadSciTab(tok, activeTab)
					}
				})
			}).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
		})
	})
}

func (s *Shell) renderMobileSciPadTileRow(tok theme.Tokens, activeTab *WorkspaceTab, tiles []sciPadTile) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		for _, tile := range tiles {
			tile := tile
			btn := ui.ButtonBase().Key(tile.key).Label(tile.label).Style(
				motion.TactilePress(),
				style.Grow(1),
				style.MinWidth(0),
				style.Height(mobileSciPadTileHeight),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Elevated),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Hover(style.Background(tok.GhostHover)),
				style.Pressed(style.Background(tok.GhostActive)),
			).OnClick(func() {
				s.emitMobileSciPadAction(activeTab, tile.action)
			})
			btn.Children(func() {
				ui.Column().Style(
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
					kit.IconBox(tok, tile.icon, tok.Text)
					ui.Text(tile.label).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.Text),
						style.SingleLine(true),
					)
				})
			})
		}
	})
}

func (s *Shell) renderMobileSciPadSciTab(tok theme.Tokens, activeTab *WorkspaceTab) {
	// Top single row of crisp monochrome scientific unit/symbol keys
	symbols := []string{"µL", "mL", "°C", "×g", "µM", "mM", "±", "→"}
	ui.Row().Key("mob-sci-pad-symbols").Style(
		style.Width(style.Fill),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		for _, sym := range symbols {
			sym := sym
			keyBtn := ui.ButtonBase().Key("mob-sci-sym-"+sym).Label("插入符号 "+sym).Style(
				motion.TactilePress(),
				style.Grow(1),
				style.MinWidth(0),
				style.Height(mobileSciPadKeyHeight),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Elevated),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Hover(style.Background(tok.GhostHover)),
				style.Pressed(style.Background(tok.GhostActive)),
			).OnClick(func() {
				s.emitMobileSciPadAction(activeTab, "symbol:"+sym)
			})
			keyBtn.Children(func() {
				ui.Text(sym).Style(
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Medium),
					style.TextColor(tok.Text),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
				)
			})
		}
	})

	// 2x4 flat tactile block launcher grid (bare monochrome Lucide icons, zero colored icon boxes)
	row1 := []sciPadTile{
		{key: "mob-sci-timer", label: "计时", icon: lucide.Timer(), action: "insert_timer"},
		{key: "mob-sci-plate", label: "孔板", icon: lucide.Grid3x3(), action: "insert_plate"},
		{key: "mob-sci-calc", label: "配液", icon: lucide.FlaskConical(), action: "insert_calculator"},
		{key: "mob-sci-param", label: "参数", icon: lucide.SlidersHorizontal(), action: "insert_param_table"},
	}
	row2 := []sciPadTile{
		{key: "mob-sci-data", label: "数据", icon: lucide.Table(), action: "insert_data_table"},
		{key: "mob-sci-check", label: "清单", icon: lucide.ListChecks(), action: "insert_checklist"},
		{key: "mob-sci-step", label: "步骤", icon: lucide.ListOrdered(), action: "insert_step"},
		{key: "mob-sci-dev", label: "偏离", icon: lucide.TriangleAlert(), action: "insert_deviation"},
	}
	s.renderMobileSciPadTileRow(tok, activeTab, row1)
	s.renderMobileSciPadTileRow(tok, activeTab, row2)

	// Compact bottom 3-pill utility row
	utils := []sciPadTile{
		{key: "mob-sci-util-step", label: "新建步骤", icon: lucide.Plus(), action: "insert_step"},
		{key: "mob-sci-util-note", label: "批注", icon: lucide.MessageSquarePlus(), action: "footnote"},
		{key: "mob-sci-util-lib", label: "组件库", icon: lucide.LayoutGrid(), action: "component_browser"},
	}
	ui.Row().Key("mob-sci-pad-utils").Style(
		style.Width(style.Fill),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		for _, item := range utils {
			item := item
			pill := ui.ButtonBase().Key(item.key).Label(item.label).Style(
				motion.TactilePress(),
				style.Grow(1),
				style.MinWidth(0),
				style.Height(mobileSciPadPillHeight),
				style.Padding(0, float32(tok.Spacing8)),
				style.Radius(float32(tok.PillRadius)),
				style.Background(tok.Elevated),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderSubtle),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Hover(style.Background(tok.GhostHover)),
				style.Pressed(style.Background(tok.GhostActive)),
			).OnClick(func() {
				s.emitMobileSciPadAction(activeTab, item.action)
			})
			pill.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					kit.IconBox(tok, item.icon, tok.Text)
					ui.Text(item.label).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.Text),
						style.SingleLine(true),
					)
				})
			})
		}
	})
}

func (s *Shell) renderMobileSciPadFormatTab(tok theme.Tokens, activeTab *WorkspaceTab) {
	row1 := []sciPadTile{
		{key: "mob-fmt-h1", label: "一级标题", icon: lucide.Heading1(), action: "heading_1"},
		{key: "mob-fmt-h2", label: "二级标题", icon: lucide.Heading2(), action: "heading_2"},
		{key: "mob-fmt-h3", label: "三级标题", icon: lucide.Heading3(), action: "heading_3"},
		{key: "mob-fmt-bold", label: "粗体", icon: lucide.Bold(), action: "bold"},
	}
	row2 := []sciPadTile{
		{key: "mob-fmt-italic", label: "斜体", icon: lucide.Italic(), action: "italic"},
		{key: "mob-fmt-bullet", label: "列表", icon: lucide.List(), action: "bullet_list"},
		{key: "mob-fmt-check", label: "任务", icon: lucide.ListChecks(), action: "checklist"},
		{key: "mob-fmt-quote", label: "引用", icon: lucide.Quote(), action: "quote"},
	}
	s.renderMobileSciPadTileRow(tok, activeTab, row1)
	s.renderMobileSciPadTileRow(tok, activeTab, row2)
}

func (s *Shell) renderMobileSciPadCaptureTab(tok theme.Tokens, activeTab *WorkspaceTab) {
	// Native MyGo mobile.Section + mobile.ListRow grouped hairline list
	// (zero bento cards, zero colored icon squircles, zero 2-line marketing copy)
	items := []sciPadTile{
		{key: "mob-cap-photo", label: "拍摄凝胶 / 显微镜图像", icon: lucide.Camera(), action: "insert_attachment"},
		{key: "mob-cap-dev", label: "记录实测偏离", icon: lucide.GitCompare(), action: "insert_deviation"},
		{key: "mob-cap-obs", label: "插入现场观察备注", icon: lucide.MessageSquarePlus(), action: "insert_obs"},
		{key: "mob-cap-check", label: "新增检查项", icon: lucide.SquareCheck(), action: "insert_checklist"},
	}
	list := ui.Box().Key("mob-sci-capture-list").Style(
		style.Width(style.Fill),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(tok.Surface),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Overflow(style.Clip),
	)
	list.Children(func() {
		mobile.Section("", func() {
			for i, item := range items {
				item := item
				if i > 0 {
					ui.Row().Style(
						style.Width(style.Fill),
						style.Padding(0, 0, 0, float32(tok.Spacing48)),
					).Children(func() {
						ui.Box().Style(
							style.Width(style.Fill),
							style.Height(1),
							style.Background(tok.HairlineDivider),
						)
					})
				}
				rowOpts := mobile.RowOptions{
					Title: item.label,
					Leading: func() {
						kit.IconBox(tok, item.icon, tok.Text)
					},
					Disclosure: true,
				}
				if mobile.Current() != mobile.Cupertino {
					rowOpts.Trailing = func() {
						kit.IconBox(tok, lucide.ChevronRight(), tok.TextMuted)
					}
				}
				mobile.ListRow(rowOpts).Key(item.key).Style(
					style.MinHeight(mobileSciPadRowHeight),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Background(tok.Surface),
					style.FontSize(float32(tok.TextBody)),
					style.TextColor(tok.Text),
					style.Hover(style.Background(tok.GhostHover)),
				).OnClick(func() {
					s.emitMobileSciPadAction(activeTab, item.action)
				})
			}
		}).Style(style.Padding(0), style.Gap(0))
	})
}
