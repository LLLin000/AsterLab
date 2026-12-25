package shell

import (
	"fmt"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

type tourStepSpec struct {
	Badge   string
	Title   string
	Summary string
	Tips    []string
	Region  string // "left" | "top" | "center" | "ai" | "right"
}

var workbenchTourSteps = []tourStepSpec{
	{
		Badge:   "1 / 5 · 目录与库",
		Title:   "左侧管理实验、模板与试剂",
		Summary: "实验记录保存在本地目录，最左侧图标栏切换文件库、实验日程与储藏室。",
		Tips: []string{
			"右键文件夹：新建实验、建目录、重命名或移入回收站",
			"常用流程可「另存为模板」，开新实验时一键复用",
		},
		Region: "left",
	},
	{
		Badge:   "2 / 5 · 编辑与实验",
		Title:   "写方案用编辑，进台面切实验",
		Summary: "「编辑」自由排版；点「实验」或按 Ctrl+E 开启防误触。",
		Tips: []string{
			"实验模式锁定步骤与孔板布局，避免操作时误改方案",
			"锁定后仍可直接计时、勾待办、录读数与关联照片",
		},
		Region: "top",
	},
	{
		Badge:   "3 / 5 · 交互组件",
		Title:   "孔板、计算器与数据表自动联动",
		Summary: "通过点击或右键菜单完成编排，无需记忆任何代码语法。",
		Tips: []string{
			"孔板：拖选孔位涂色；右键支持排枪竖排与外周留空",
			"数据表：单元格直接 Ctrl+V 粘贴 Excel 或酶标仪读数",
			"计算器：可引用孔板有效孔或上游计算结果并自动重算",
		},
		Region: "center",
	},
	{
		Badge:   "4 / 5 · 文字转工具",
		Title:   "自然写法一键生成计算或计时",
		Summary: "写出稀释体积或孵育时长后，行尾自动提示可转化组件。",
		Tips: []string{
			"光标停在操作句时，点击行尾 ✦ 图标即可预览并插入",
			"也可按住 Alt 悬停句子预览可转化的计算器或计时器",
		},
		Region: "ai",
	},
	{
		Badge:   "5 / 5 · 右侧抽屉",
		Title:   "步骤大纲、计时与质检随手看",
		Summary: "长方案按步骤跳转，同时自动核对对照组、样本量与照片。",
		Tips: []string{
			"点击右下角指南图标可随时重看导览，也可从命令面板（Ctrl+P）打开",
			"按 Ctrl+O 快速切文档，Ctrl+P 打开命令，Ctrl+Shift+F 搜索全部实验记录",
		},
		Region: "right",
	},
}

var mobileWorkbenchTourSteps = []tourStepSpec{
	{
		Badge:   "1 / 5 · 目录与库",
		Title:   "左滑呼出实验目录与切换库",
		Summary: "从左边缘右滑打开目录抽屉，顶部可切文件与模板。",
		Tips: []string{
			"点击右上角筛选图标，可在全部实验与模板间切换",
			"长按或点行尾菜单可新建、收藏或管理实验档案",
		},
		Region: "left",
	},
	{
		Badge:   "2 / 5 · 编辑与实验",
		Title:   "底部胶囊一键切换编辑与实验",
		Summary: "在台面做实验时切到「实验」模式，防误触且更护手。",
		Tips: []string{
			"实验模式下锁定步骤正文与孔板结构，只保留执行控件",
			"轻点底栏菜单可展开快捷操作、搜索与 AsterNous",
		},
		Region: "top",
	},
	{
		Badge:   "3 / 5 · 交互组件",
		Title:   "触控点选孔板、算液与录读数",
		Summary: "直接点选孔位分组、勾选待办步骤并录入测量数值。",
		Tips: []string{
			"孔板支持直接点选分组涂色并同步计算所需体积",
			"步骤内支持直接调用相机或相册关联实验原图",
		},
		Region: "center",
	},
	{
		Badge:   "4 / 5 · AI 助手",
		Title:   "随时呼出 AsterNous 辅助",
		Summary: "在底栏点击 AsterNous，协助整理实验设计或排查记录。",
		Tips: []string{
			"AI 助手可直接读取当前实验上下文并给出修改建议",
			"所有写入操作均先预览确认，不会静默覆盖你的数据",
		},
		Region: "ai",
	},
	{
		Badge:   "5 / 5 · 大纲与速算",
		Title:   "右滑打开大纲、速算与计时器",
		Summary: "从右边缘左滑即可查看步骤大纲、配液速算与多端计时。",
		Tips: []string{
			"随时从「更多菜单 → 同步与设置」管理云盘同步策略",
			"下拉工作区顶部可快速呼出常用动作或切换标签页",
		},
		Region: "right",
	},
}

// StartTour opens the interactive 5-step region-highlighting onboarding tour from step 0.
func (s *Shell) StartTour() {
	s.TourOpen = true
	s.TourStep = 0
	s.syncTourRightDrawer()
	s.Invalidate()
}

// syncTourRightDrawer ensures the Right Companion Drawer is actually open during
// Step 5 ("right") so the highlight box frames the real drawer instead of empty canvas,
// and cleanly restores its prior collapsed state when stepping away or closing.
func (s *Shell) syncTourRightDrawer() {
	needRight := s.TourOpen && s.TourStep >= 0 && s.TourStep < len(workbenchTourSteps) &&
		workbenchTourSteps[s.TourStep].Region == "right"
	if needRight {
		if !s.RightOpen {
			s.tourAutoOpenedRight = true
			s.SetRightDrawer(true, 0)
		}
	} else if s.tourAutoOpenedRight {
		s.tourAutoOpenedRight = false
		s.SetRightDrawer(false, s.RightTab)
	}
}

type tourChromeGeom struct {
	WinW, WinH   float32
	TitleBarH    float32
	LeftRibbonW  float32
	LeftSidebarW float32
	RightRailW   float32
	RightDrawerW float32
	StatusBarH   float32
	DocHeaderH   float32
}

type tourRect struct {
	Top, Left, Width, Height float32
}

// tourHighlightRect derives responsive spotlight coordinates from real chrome geometry
// so highlight frames never overlap the titlebar, tab bar, or status bar.
func tourHighlightRect(region string, g tourChromeGeom) tourRect {
	if g.WinW <= 0 {
		g.WinW = 1280
	}
	if g.WinH <= 0 {
		g.WinH = 820
	}
	if g.TitleBarH <= 0 {
		g.TitleBarH = 44
	}
	if g.LeftRibbonW <= 0 {
		g.LeftRibbonW = 40
	}
	if g.RightRailW <= 0 {
		g.RightRailW = 36
	}
	if g.StatusBarH <= 0 {
		g.StatusBarH = 28
	}
	if g.DocHeaderH <= 0 {
		g.DocHeaderH = 44
	}

	leftEdge := g.LeftRibbonW + g.LeftSidebarW
	rightTotal := g.RightRailW + g.RightDrawerW
	centerW := max(float32(200), g.WinW-leftEdge-rightTotal)
	bodyTop := g.TitleBarH + 4
	bodyH := max(float32(120), g.WinH-bodyTop-g.StatusBarH-4)

	switch region {
	case "left":
		w := max(g.LeftRibbonW, g.LeftRibbonW+g.LeftSidebarW-4)
		return tourRect{Top: bodyTop, Left: 4, Width: w, Height: bodyH}
	case "top":
		// Target the right-side 编辑 / 实验 mode switch inside the document header (below TitleBar).
		w := min(float32(300), max(float32(160), centerW*0.40))
		left := leftEdge + centerW - w - 12
		if left < leftEdge+8 {
			left = leftEdge + 8
			w = max(float32(120), centerW-16)
		}
		return tourRect{Top: g.TitleBarH + 8, Left: left, Width: w, Height: g.DocHeaderH}
	case "center":
		top := g.TitleBarH + g.DocHeaderH + 16
		h := max(float32(120), g.WinH-top-g.StatusBarH-12)
		return tourRect{Top: top, Left: leftEdge + 12, Width: max(float32(160), centerW-24), Height: h}
	case "ai":
		top := g.TitleBarH + g.DocHeaderH + 48
		maxH := max(float32(96), g.WinH-top-g.StatusBarH-16)
		h := min(float32(156), max(float32(96), bodyH*0.26))
		if h > maxH {
			h = maxH
		}
		return tourRect{Top: top, Left: leftEdge + 20, Width: max(float32(160), centerW-40), Height: h}
	case "right":
		w := max(float32(220), g.RightDrawerW) + g.RightRailW - 4
		if w > g.WinW-leftEdge-40 {
			w = max(float32(180), g.WinW-leftEdge-40)
		}
		return tourRect{Top: bodyTop, Left: g.WinW - w - 4, Width: w, Height: bodyH}
	default:
		return tourRect{Top: bodyTop, Left: leftEdge + 12, Width: max(float32(160), centerW-24), Height: bodyH}
	}
}

// renderSpotlightTour draws a calm region-highlighted overlay teaching the 5 workbench zones.
func (s *Shell) renderSpotlightTour(tok theme.Tokens) {
	c := ui.Current()
	if !s.TourOpen {
		return
	}
	steps := workbenchTourSteps
	if s.PeekMobileLayout() {
		steps = mobileWorkbenchTourSteps
	}
	if s.TourStep < 0 {
		s.TourStep = 0
	}
	if s.TourStep >= len(steps) {
		s.TourStep = len(steps) - 1
	}
	step := steps[s.TourStep]

	closeTour := func() {
		s.TourOpen = false
		s.syncTourRightDrawer()
		s.Invalidate()
	}
	prevStep := func() {
		if s.TourStep > 0 {
			s.TourStep--
			s.syncTourRightDrawer()
			s.Invalidate()
		}
	}
	nextStep := func() {
		if s.TourStep < len(steps)-1 {
			s.TourStep++
			s.syncTourRightDrawer()
			s.Invalidate()
		} else {
			closeTour()
		}
	}

	if s.PeekMobileLayout() {
		ui.Overlay(func() {
			t := peekTheme(c)
			insets := c.SafeArea().Peek()
			topSafe, rightSafe, bottomSafe, leftSafe := insets.Top, insets.Right, insets.Bottom, insets.Left
			scrim := ui.Box().Key("mb-spotlight-tour-scrim").Style(
				style.Position(style.Absolute),
				style.Width(style.Fill),
				style.Height(style.Fill),
				style.Background(tok.Scrim),
				style.Padding(t.Space(4)+topSafe, t.Space(4)+rightSafe, t.Space(4)+bottomSafe, t.Space(4)+leftSafe),
				style.Align(style.Center),
				style.Justify(style.Center),
			).Modal()
			scrim.OnShortcut(0, ui.KeyEscape, closeTour)
			scrim.OnShortcut(0, ui.KeyLeft, prevStep)
			scrim.OnShortcut(0, ui.KeyRight, nextStep)
			scrim.Children(func() {
				card := ui.Column().Key(fmt.Sprintf("mb-tour-card-%d", s.TourStep)).
					Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing16)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.Gap(float32(tok.Spacing12)), theme.ModalDialogTransition())
				theme.ApplyTopLitBorder(card, tok, 1)
				card.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						kit.Badge(step.Badge, components.BadgeAccent)
						ui.Spacer()
						components.IconButton(lucide.X(), "关闭导览", components.ButtonGhost).OnClick(closeTour)
					})
					ui.Text(step.Title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					ui.Text(step.Summary).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted))
					if len(step.Tips) > 0 {
						ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing8))).Children(func() {
							for idx, tip := range step.Tips {
								ui.Row().Key(fmt.Sprintf("mb-tour-tip-%d-%d", s.TourStep, idx)).Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing8))).Children(func() {
									ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Accent), style.Margin(float32(tok.Spacing4), 0, 0, 0), style.NoShrink(true))
									ui.Text(tip).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
								})
							}
						})
					}
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							for i := range steps {
								dotCol := tok.BorderStrong
								dotW := float32(tok.Spacing8)
								if i == s.TourStep {
									dotCol = tok.Accent
									dotW = float32(tok.Spacing16)
								}
								ui.Box().Style(style.Width(dotW), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
							}
						})
						ui.Spacer()
						if s.TourStep > 0 {
							components.Button("上一步", components.ButtonOutline).OnClick(prevStep)
						}
						if s.TourStep < len(steps)-1 {
							components.Button("下一步", components.ButtonPrimary).OnClick(nextStep)
						} else {
							components.Button("开始使用", components.ButtonPrimary).OnClick(closeTour)
						}
					})
				})
			})
		})
		return
	}

	// Compute dynamic desktop highlight rects from real chrome geometry
	sz := c.Size().Peek()
	winW := sz.Width
	if winW <= 0 {
		winW = 1280
	}
	winH := sz.Height
	if winH <= 0 {
		winH = 820
	}
	titleBarH := float32(tok.Spacing32) + float32(tok.Spacing12)
	if tb := c.TitleBar().Peek(); tb.Height > float32(tok.Spacing32) {
		titleBarH = tb.Height
	}
	ribbonW := float32(tok.Spacing32) + float32(tok.Spacing8)
	leftSidebarW := float32(0)
	if s.LeftExpanded() {
		leftSidebarW = 244
		if s.leftSidebarW != nil {
			if w := s.leftSidebarW.Peek(); w >= 180 {
				leftSidebarW = w
			}
		} else if winW < 1100 {
			leftSidebarW = 216
		}
	}
	rightRailW := float32(tok.Spacing32) + float32(tok.Spacing4)
	rightW := float32(0)
	if s.RightOpen {
		rightW = s.desktopRightDrawerWidth(tok, winW)
	}
	statusH := float32(28)
	rect := tourHighlightRect(step.Region, tourChromeGeom{
		WinW:         winW,
		WinH:         winH,
		TitleBarH:    titleBarH,
		LeftRibbonW:  ribbonW,
		LeftSidebarW: leftSidebarW,
		RightRailW:   rightRailW,
		RightDrawerW: rightW,
		StatusBarH:   statusH,
		DocHeaderH:   float32(tok.Spacing32) + float32(tok.Spacing12),
	})

	// Full-window calm scrim overlay (modal + Esc/←/→ keyboard navigation)
	scrim := ui.Box().Key("spotlight-tour-scrim").Style(
		style.Position(style.Absolute),
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(tok.Scrim),
	).Modal()
	scrim.OnShortcut(0, ui.KeyEscape, closeTour)
	scrim.OnShortcut(0, ui.KeyLeft, prevStep)
	scrim.OnShortcut(0, ui.KeyRight, nextStep)

	scrim.Children(func() {
		// Visual spotlight frame highlighting the target region of the current step
		ui.Box().Key("tour-hl-"+step.Region).Style(
			style.Position(style.Absolute),
			style.Top(rect.Top),
			style.Left(rect.Left),
			style.Width(rect.Width),
			style.Height(rect.Height),
			style.Radius(float32(tok.PanelRadius)),
			style.Background(tok.SelectedRow.Alpha(0.45)),
			style.BorderWidth(2),
			style.BorderColor(tok.Accent),
		)

		// Anchor guide card opposite target zone so it never covers its own highlight
		justify := style.Center
		align := style.Center
		switch step.Region {
		case "left":
			justify = style.End
			align = style.Center
		case "top":
			justify = style.Center
			align = style.End
		case "center":
			justify = style.End
			align = style.End
		case "ai":
			justify = style.Center
			align = style.End
		case "right":
			justify = style.Start
			align = style.Center
		}

		cardWrap := ui.Box().Key("tour-card-wrap").Style(
			style.Position(style.Absolute),
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Padding(float32(tok.Spacing32)),
			style.Justify(justify),
			style.Align(align),
		)
		cardWrap.Children(func() {
			cardW := min(float32(tok.Spacing48)*10, max(float32(320), winW-float32(tok.Spacing48)*2))
			card := ui.Column().Key(fmt.Sprintf("tour-card-%d", s.TourStep)).
				Style(
					style.Width(cardW),
					style.MaxWidth(cardW),
					style.Padding(float32(tok.Spacing24)),
					style.Radius(float32(tok.PanelRadius)),
					style.Background(tok.Surface),
					style.Gap(float32(tok.Spacing12)),
					theme.ModalDialogTransition(),
				)
			theme.ApplyTopLitBorder(card, tok, 1)
			card.Children(func() {
				// Top header: step badge + close
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					kit.Badge(step.Badge, components.BadgeAccent)
					ui.Spacer()
					components.IconButton(lucide.X(), "关闭导览", components.ButtonGhost).OnClick(closeTour)
				})

				ui.Text(step.Title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				ui.Text(step.Summary).Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted))

				if len(step.Tips) > 0 {
					ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing8))).Children(func() {
						for idx, tip := range step.Tips {
							ui.Row().Key(fmt.Sprintf("tour-tip-%d-%d", s.TourStep, idx)).Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Accent), style.Margin(float32(tok.Spacing4), 0, 0, 0), style.NoShrink(true))
								ui.Text(tip).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
							})
						}
					})
				}

				// Progress dots + actions (strict 4px grid)
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						for i := range steps {
							dotCol := tok.BorderStrong
							dotW := float32(tok.Spacing8)
							if i == s.TourStep {
								dotCol = tok.Accent
								dotW = float32(tok.Spacing16)
							}
							ui.Box().Style(style.Width(dotW), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.PillRadius)), style.Background(dotCol))
						}
					})
					ui.Spacer()
					if s.OnOpenUserGuide != nil {
						components.Button("新手指南", components.ButtonGhost).OnClick(func() {
							closeTour()
							s.OnOpenUserGuide()
						})
					}
					if s.TourStep > 0 {
						components.Button("上一步", components.ButtonOutline).OnClick(prevStep)
					}
					if s.TourStep < len(steps)-1 {
						components.Button("下一步", components.ButtonPrimary).OnClick(nextStep)
					} else {
						components.Button("开始使用", components.ButtonPrimary).OnClick(closeTour)
					}
				})
			})
		})
	})
}
