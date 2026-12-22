package shell

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

// BuiltinShellStorySection builds the Global Shell Chrome Storybook section
// without creating circular imports inside kit.
func (s *Shell) BuiltinShellStorySection() kit.StorySection {
	return kit.StorySection{
		ID:       "shell-chrome",
		Group:    "全局壳层",
		NavTitle: "全局工作台壳层",
		Title:    "4. 全局工作台壳层（Shell Chrome & Navigation）",
		Subtitle: "多窗格激活紫条 · Pinned/Dirty 标签 · 文件树引导线 · 状态栏 · 移动端浮岛",
		Icon:     lucide.AppWindow(),
		Render: func(_ *ui.Context, tok theme.Tokens) {
			card := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)))
			kit.ApplyElevation(card, tok, kit.ElevationCard)
			card.Children(func() {
				kit.SectionHeader(tok, lucide.AppWindow(), "4A. 顶栏标签页、分屏与模式头",
					"AsterLab 平权分屏视觉样本（当前实机组件映射）", nil)

				// Top tab strip mockup using real tokens
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(lucide.ArrowLeft()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
					ui.Icon(lucide.ArrowRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
					tabs := []struct {
						lbl            string
						active, pinned bool
						ico            *ui.SVG
					}{
						{"实验日程", false, true, lucide.CalendarDays()},
						{"HAMA 水凝胶抗菌.asterml", true, false, lucide.FlaskConical()},
						{"储藏室 · 动物房", false, false, lucide.PawPrint()},
					}
					for idx, tb := range tabs {
						box := ui.Column().Key(fmt.Sprintf("st-tab-%d", idx)).
							Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)))
						if tb.active {
							box.Style(style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border))
						}
						box.Children(func() {
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Icon(tb.ico).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent))
								txtCol := tok.TextMuted
								if tb.active {
									txtCol = tok.Text
								}
								ui.Text(tb.lbl).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(txtCol), style.SingleLine(true))
								if tb.pinned {
									ui.Icon(lucide.Pin()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.TextMuted))
								}
							})
						})
					}
					ui.Spacer()
					kit.Keycap(tok, "Ctrl+O")
					kit.Keycap(tok, "Ctrl+Shift+R")
				})

				// Breadcrumb + Edit/Lab Mode Pill + Active 2px Accent pane indicator
				paneMock := ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip))
				paneMock.Children(func() {
					ui.Box().Style(style.Width(style.Fill), style.Height(2), style.Background(tok.Accent))
					ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("水凝胶抗菌项目  >  HAMA 双靶向抑菌测定").
							Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
						kit.Badge("编辑态", components.BadgeAccent)
						kit.Badge("实验态", components.BadgeNeutral)
					})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

					// Simulated File Tree + Calendar Day Pill + Status Bar
					ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing16))).Children(func() {
						ui.Column().Style(style.Width(float32(tok.Spacing48)*5.4), style.Gap(2)).Children(func() {
							kit.ListItem("st-tree-0", tok, kit.ListItemOptions{
								Title: "HAMA 课题组", Subtitle: "3 份实验", IndentLevel: 0,
								StartSlot: func() {
									ui.Icon(lucide.FolderOpen()).Style(style.Width(14), style.Height(14), style.TextColor(tok.Accent))
								},
							})
							kit.ListItem("st-tree-1", tok, kit.ListItemOptions{
								Title: "2026-11-24_抗菌涂板", IndentLevel: 1, Selected: true,
								StartSlot: func() {
									ui.Icon(lucide.FlaskConical()).Style(style.Width(14), style.Height(14), style.TextColor(tok.Accent))
								},
							})
							kit.ListItem("st-tree-2", tok, kit.ListItemOptions{
								Title: "CCK-8 细胞毒性复核", IndentLevel: 1,
								StartSlot: func() {
									ui.Icon(lucide.CircleCheck()).Style(style.Width(14), style.Height(14), style.TextColor(tok.Success))
								},
							})
						})

						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Text("底部状态栏与移动端 iOS 26 玻璃浮岛语义").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
							ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(tok.Success))
								ui.Text("实时已保存").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.SuccessText))
								ui.Text("· 3 步骤 · 5 模块").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
								ui.Spacer()
								ui.Text("快捷键：Ctrl+K / Ctrl+O").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							})
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Row().Style(style.Height(float32(tok.Spacing48)), style.Padding(0, float32(tok.Spacing16)), style.Radius(float32(tok.PillRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderStrong), style.Align(style.Center), style.Gap(float32(tok.Spacing16))).Children(func() {
									ui.Icon(lucide.ChevronLeft()).Style(style.Width(16), style.Height(16), style.TextColor(tok.TextMuted))
									ui.Icon(lucide.ChevronRight()).Style(style.Width(16), style.Height(16), style.TextColor(tok.TextMuted))
									ui.Icon(lucide.Search()).Style(style.Width(16), style.Height(16), style.TextColor(tok.Text))
									ui.Icon(lucide.Plus()).Style(style.Width(18), style.Height(18), style.TextColor(tok.Accent))
									ui.Icon(lucide.Menu()).Style(style.Width(16), style.Height(16), style.TextColor(tok.TextMuted))
								})
								ui.Text("移动端底浮岛 (< 680dp)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							})
						})
					})
				})
			})
		},
	}
}

// RenderStewardPreviewPanel renders the live Ambient Lab Steward status pills and compact
// 「关联体检」 drawer body for the UI Gallery Storybook.
func RenderStewardPreviewPanel(tok theme.Tokens) {
	demo := &Shell{
		CurrentDocRelPath: "HAMA/L929-CCK8.asterml",
		CurrentDiagnostics: []DiagnosticItem{
			{
				Code:         "PANTRY_EXPIRED",
				Severity:     "blocking",
				Path:         "pantry.p-old",
				Message:      "文中提及试剂「旧批号胰酶 (Trypsin)」在储藏室中已过期（2026-10-15）",
				PantryItemID: "p-old",
			},
			{
				Code:         "PANTRY_NEAR_EXPIRY",
				Severity:     "needs_confirmation",
				Path:         "pantry.p-cck8",
				Message:      "文中提及试剂「CCK-8 试剂盒」即将过期（2026-11-28）",
				PantryItemID: "p-cck8",
			},
		},
		CurrentMatchedReagents: []MatchedReagentItem{
			{ID: "p-old", Name: "旧批号胰酶", Location: "-20°C B2", Status: "expired"},
			{ID: "p-cck8", Name: "CCK-8 试剂盒", Location: "-20°C A1", Status: "near_expiry"},
			{ID: "p-dmem", Name: "DMEM 培养基", Location: "4°C 上层", Status: "normal"},
		},
		CurrentDocSuggestions: []DocSuggestionItem{
			{KindLabel: "参数表 (param_table)", Summary: "37°C · 5% CO₂ · 24h", ByteOffset: 120},
			{KindLabel: "计时器 (timer)", Summary: "避光显色 90 min", ByteOffset: 240},
		},
		CurrentRelatedDocs: []RelatedDocItem{
			{RelPath: "Fig4/Van-Lys-抗菌测定.asterml", Title: "Van-Lys 液体共培养抗菌测定", Date: "2026-11-20", Folder: "Fig4"},
			{RelPath: "Cell/L929-毒性初筛-R1.asterml", Title: "L929 细胞毒性初筛（第 1 轮）", Date: "2026-11-12", Folder: "Cell"},
		},
		OnLocatePantry:       func(string) {},
		OnApplyDocSuggestion: func(DocSuggestionItem) {},
		OnOpenSearchHit:      func(string, string) {},
	}
	ui.Column().Key("sb-steward-preview").Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("底栏状态胶囊三态：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			for _, p := range []struct {
				txt string
				col style.Color
				bg  style.Color
			}{
				{"2 项提醒", tok.DangerText, tok.DangerBg},
				{"✦ 2 处可结构化", tok.Accent, tok.AccentSoftBg},
				{"方案就绪", tok.SuccessText, tok.Elevated},
			} {
				ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(p.bg), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					if !strings.HasPrefix(p.txt, "✦") {
						ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(p.col))
					}
					ui.Text(p.txt).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(p.col), style.SingleLine(true))
				})
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border)).Children(func() {
			demo.renderDrawerLinksAndDiagnostics(tok)
		})
	})
}

// BuiltinMobileStorySection renders AsterLab's iOS 402×874 mobile-first design
// specification inside the UI Component Gallery so phone layouts, top/bottom SafeArea
// reserves, gesture drawer loops, and mobile.Sheet forms can be inspected alongside desktop tokens.
func (s *Shell) BuiltinMobileStorySection() kit.StorySection {
	return kit.StorySection{
		ID:       "mobile-ios-design",
		Group:    "移动端规范",
		NavTitle: "移动端 402dp 设计",
		Title:    "8. 移动端 iOS 专属设计规范与 402×874 真机参考",
		Subtitle: "顶部 64dp 安全避让 · 双向抽屉闭环 · 全屏页面与两级设置 · 移动端工具栏",
		Icon:     lucide.Smartphone(),
		Render: func(c *ui.Context, tok theme.Tokens) {
			t := peekTheme(c)
			card := ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(4)), style.Gap(t.Space(4)))
			kit.ApplyElevation(card, tok, kit.ElevationCard)
			card.Children(func() {
				kit.SectionHeader(tok, lucide.Smartphone(),
					"8A. 402dp 移动工作台壳层、顶/底 SafeArea 避让与手势闭环",
					"原生无桌面 sidebar.Shell 顶栏 · 中置顶部下拉热区 · 右抽屉无底岛遮挡 · Horizontal 滑闭", nil)

				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Start), style.Gap(t.Space(4))).Children(func() {
					// Frame A: 402dp Top Clearance + Pull Zone + Pantry Header + Bottom Dock
					phoneA := ui.Column().Style(style.Grow(1), style.Basis(float32(tok.Spacing48)*7), style.MinWidth(float32(tok.Spacing48)*6), style.MaxWidth(float32(tok.Spacing48)*8), style.Padding(t.Space(3)), style.Radius(float32(tok.DialogRadius)), style.Background(tok.Canvas), style.BorderWidth(1), style.BorderColor(tok.BorderStrong), style.Gap(t.Space(2)), style.Overflow(style.Clip))
					phoneA.Children(func() {
						ui.Text("iPhone 402dp · 顶栏避让与下拉热区").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
						// Floating Top Bar simulation (Left Orb + Center Pull Strip + Right Twin Pill)
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							orb := ui.Box().Style(style.Width(float32(tok.Spacing48)-t.Space(2)), style.Height(float32(tok.Spacing48)-t.Space(2)), style.Radius(float32(tok.DialogRadius)), style.Align(style.Center), style.Justify(style.Center), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border))
							orb.Children(func() {
								ui.Icon(lucide.PanelLeft()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Text))
							})
							pullTag := ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Height(t.Space(8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.35)), style.Align(style.Center), style.Justify(style.Center), style.Gap(t.Space(1)))
							pullTag.Children(func() {
								ui.Icon(lucide.Zap()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent))
								ui.Text("中置下拉热区 (46dp)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.SingleLine(true))
							})
							twin := ui.Row().Style(style.Height(float32(tok.Spacing48)-t.Space(2)), style.Padding(0, t.Space(2)), style.Radius(float32(tok.DialogRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(t.Space(2)))
							twin.Children(func() {
								ui.Icon(lucide.Calculator()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Text))
								ui.Icon(lucide.Search()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Text))
							})
						})
						// 64dp reserved clearance below floating top bar -> Pantry Header
						ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							ui.Text("储藏室").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
							kit.Badge("试剂耗材 | 动物房", components.BadgeNeutral)
						})
						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
							components.Button("+ 收纳盒", components.ButtonSecondary).Style(style.Grow(1), style.Basis(0))
							components.Button("+ 新试剂", components.ButtonPrimary).Style(style.Grow(1), style.Basis(0))
						})
						// Floating Glass Bottom Dock + Edit Toolbar Capsule sample
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2)), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border)).Children(func() {
							ui.Icon(lucide.AtSign()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
							ui.Icon(lucide.Slash()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
							ui.Icon(lucide.MessageSquareQuote()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Text))
							ui.Icon(lucide.Sparkles()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
							ui.Icon(lucide.ListPlus()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
							ui.Spacer()
							ui.Text("底岛避让 SafeArea").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						})
					})

					// Frame B: Dedicated Right Companion Drawer (no bottom island overlap)
					phoneB := ui.Column().Style(style.Grow(1), style.Basis(float32(tok.Spacing48)*7), style.MinWidth(float32(tok.Spacing48)*6), style.MaxWidth(float32(tok.Spacing48)*8), style.Padding(t.Space(3)), style.Radius(float32(tok.DialogRadius)), style.Background(tok.Canvas), style.BorderWidth(1), style.BorderColor(tok.BorderStrong), style.Gap(t.Space(2)), style.Overflow(style.Clip))
					phoneB.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							ui.Icon(lucide.Calculator()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
							ui.Text("步骤与速算（独立右抽屉）").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
							ui.Icon(lucide.PanelLeft()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
							ui.Icon(lucide.X()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
						})
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
						ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(2))).Children(func() {
							ui.Text("快捷倒计时 · 全量露出无底岛遮挡").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent))
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
								ui.Text("15:00").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
								components.Button("开始", components.ButtonPrimary)
								components.Button("重置", components.ButtonSecondary)
							})
						})
						ui.Text("闭环规则：Axis: ui.Horizontal 支持抽屉内反向滑闭，且左抽屉与 SwipeRow 互不抢占。").
							Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					})
				})

				kit.SectionHeader(tok, lucide.Layers(),
					"8B. 全屏移动页面规范（两级设置页 & 全屏表单导航栏）",
					"手机端设置与重表单采用 edge-to-edge 全屏页面：一级分组列表 + ‹ 设置 返回二级详情 + 取消 | 标题 | 保存 顶栏", nil)

				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Start), style.Gap(t.Space(4))).Children(func() {
					// Full-Screen Card 1: Obsidian 2-Level Settings + Toolbar Customize Row
					sheetA := ui.Column().Style(style.Grow(1), style.Basis(float32(tok.Spacing48)*7), style.MinWidth(float32(tok.Spacing48)*6), style.MaxWidth(float32(tok.Spacing48)*8), style.Padding(t.Space(3)), style.Radius(float32(tok.DialogRadius)), style.Background(tok.Canvas), style.BorderWidth(1), style.BorderColor(tok.BorderStrong), style.Gap(t.Space(2)), style.Overflow(style.Clip))
					sheetA.Children(func() {
						// Level 2 Obsidian Top Nav Bar preview
						ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
								ui.Icon(lucide.ChevronLeft()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent))
								ui.Text("设置").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Accent), style.SingleLine(true))
							})
							ui.Text("外观 · 二级设置页").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
							ui.Text("完成").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
						})
						// Level 1 Grouped Settings Section preview
						ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
							for i, item := range []struct{ title, hint string }{
								{"文件与库", "AsterLab"},
								{"多端同步", "WebDAV"},
							} {
								if i > 0 {
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
								}
								ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(3)), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
									ui.Text(item.title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
									ui.Text(item.hint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
									ui.Icon(lucide.ChevronRight()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
								})
							}
						})
						// Full-width untruncated Mobile Toolbar Customize row
						for _, rowSpec := range []struct{ name, grp string }{
							{"标题 H1–H3", "排版与结构"},
							{"自然语言转结构", "科研快捷"},
						} {
							ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
								ui.Icon(lucide.Heading()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
									ui.Text(rowSpec.name).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
									ui.Text(rowSpec.grp).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
								})
								ui.Icon(lucide.ChevronUp()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
								ui.Icon(lucide.ChevronDown()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
								kit.Badge("显示", components.BadgeAccent)
							})
						}
					})

					// Full-Screen Card 2: Full-Screen Form Navigation + 2-Col Pantry Grid
					sheetB := ui.Column().Style(style.Grow(1), style.Basis(float32(tok.Spacing48)*7), style.MinWidth(float32(tok.Spacing48)*6), style.MaxWidth(float32(tok.Spacing48)*8), style.Padding(t.Space(3)), style.Radius(float32(tok.DialogRadius)), style.Background(tok.Canvas), style.BorderWidth(1), style.BorderColor(tok.BorderStrong), style.Gap(t.Space(2)), style.Overflow(style.Clip))
					sheetB.Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							ui.Text("取消").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted), style.SingleLine(true))
							ui.Text("新增试剂 / 新建实验").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
							components.Button("保存", components.ButtonPrimary).Style(style.Shrink(0))
						})
						ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.45)), style.Gap(t.Space(1))).Children(func() {
							ui.Text("全屏页面替代弹窗 · 无顶部留黑与超宽裁切").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
							ui.Text("全文搜索 / 动物房笼卡 & SidePeek / 灯箱 / 反馈均贴齐 SafeArea 全屏铺满").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						})
						ui.Column().Style(style.Width(style.Fill), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip)).Children(func() {
							for idx, row := range []struct{ code, strain, meta, status string }{
								{"SPF-A01", "C57BL/6J", "♂3 ♀2 · 8w · 22.4g", "实验中"},
								{"SPF-B04", "BALB/c", "♀4 · 6w · 19.1g", "正常在养"},
							} {
								if idx > 0 {
									ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
								}
								ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(3)), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
									ui.Text(row.code).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
									ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										ui.Text(row.strain).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
										ui.Text(row.meta).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
									})
									kit.Badge(row.status, components.BadgeAccent)
								})
							}
						})
						ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
							for _, box := range []struct{ title, hint string }{
								{"标准冻存管盒", "9×9 · 81 孔"},
								{"EP 离心管盒", "5×10 · 50 孔"},
							} {
								ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
									ui.Icon(lucide.Package()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
									ui.Text(box.title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
									ui.Text(box.hint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
								})
							}
						})
					})
				})
			})
		},
	}
}
