package kit

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/uikit/plate"
	"asterlab-mygo-prototype/internal/uikit/workflownode"
)

// StorySection defines one browsable, pluggable chapter in AsterLab's full UI Storybook.
// Feature packages (shell, asterdoc, tools) inject sections from outside kit to avoid import cycles.
type StorySection struct {
	ID       string
	Group    string
	NavTitle string
	Title    string
	Subtitle string
	Icon     *ui.SVG
	Render   func(c *ui.Context, tok theme.Tokens)
}

// GalleryState holds interactive state and live preview overrides for AsterLab's full UI Storybook.
type GalleryState struct {
	ActiveSection   string // "all" or section ID
	Search          string
	ThemeOverride   string // ""/"follow" | "light" | "dark"
	PresetOverride  string // "" | paper | zinc | warm
	DensityOverride string // "" | compact | default | comfortable
	NarrowPreview   bool   // Constrain canvas to 520dp narrow-pane check
	MobilePreview   bool   // Constrain canvas to 402dp iPhone viewport check

	SampleNum     float64
	ScrubVal      float64
	HoldConfirmed bool
	SelectedIdx   int
	MotionStep    int
	NudgeSeq      int
	DemoToggle    bool
	DemoCheck     bool
	DemoTab       int
	DemoSelect    string
	DemoInput     string
	CtxLastAction string
	PeekOpen      bool
	FilterState   FilterBarState
	DemoToasts    *ToastQueue

	// Spatial Emergence Motion Sandbox state
	SandboxTransition string // "quick-palette" | "popover" | "modal" | "lightbox"
	SandboxOpen       bool
	SandboxBackdrop   bool

	// Darkroom Lightbox & Contact-Sheet Gallery state
	ContactDarkroom bool
	ContactDarkInit bool
	ContactSelectOn bool
	ContactSelected map[string]bool
	LightboxOpen    bool
	LightboxItemID  string
	LightboxState   DarkroomLightboxState

	// Topinspo Craft Workshop & Break-UI Stress Mode state
	StressMode         bool
	CraftInit          bool
	CraftCounter       int
	CraftMorph         MorphActionState
	CraftSlide         SlideConfirmState
	CraftSelectedCount int

	plateState plate.InteractionState
}

// RenderComponentGallery draws the interactive full AsterLab UI Storybook covering:
// global tokens/motion, base onevra+kit controls & 6 UI engines, science carriers & all stickers,
// plus injected shell/asterdoc/vivarium/edge sections.
func RenderComponentGallery(st *GalleryState, extra ...StorySection) {
	c := ui.Current()
	if st == nil {
		st = &GalleryState{SampleNum: 12, ScrubVal: 24.5}
	}
	if st.SampleNum <= 0 {
		st.SampleNum = 12
	}
	if st.ScrubVal == 0 {
		st.ScrubVal = 24.5
	}
	if st.ActiveSection == "" {
		st.ActiveSection = "all"
	}
	if st.ThemeOverride == "" {
		st.ThemeOverride = "follow"
	}
	if st.DemoSelect == "" {
		st.DemoSelect = "SPF"
	}
	if st.DemoInput == "" {
		st.DemoInput = "C57BL/6J · PBS 空白对照"
	}
	if st.DemoToasts == nil {
		st.DemoToasts = NewToastQueue()
	}
	if !st.ContactDarkInit {
		st.ContactDarkInit = true
		st.ContactDarkroom = true
	}
	if st.SandboxTransition == "" {
		st.SandboxTransition = "quick-palette"
	}
	if st.ContactSelected == nil {
		st.ContactSelected = map[string]bool{"spec-huvec-1": true}
	}
	if !st.CraftInit {
		st.CraftInit = true
		if st.CraftCounter == 0 {
			st.CraftCounter = 12
		}
		if st.CraftSelectedCount == 0 {
			st.CraftSelectedCount = 3
		}
	}

	tok := theme.GetTokens(c.Theme())
	if st.ThemeOverride == "light" || st.ThemeOverride == "dark" || st.PresetOverride != "" || st.DensityOverride != "" {
		preset := tok.Preset
		if st.PresetOverride != "" {
			preset = st.PresetOverride
		}
		dark := tok.Dark
		if st.ThemeOverride == "light" {
			dark = false
		} else if st.ThemeOverride == "dark" {
			dark = true
		}
		if st.DensityOverride != "" {
			prev := theme.ActiveDensity()
			theme.SetActiveDensity(st.DensityOverride)
			tok = theme.TokensFor(preset, dark, tok.LiquidGlass)
			theme.SetActiveDensity(prev)
		} else {
			tok = theme.TokensFor(preset, dark, tok.LiquidGlass)
		}
	}

	sections := []StorySection{
		{
			ID:       "tokens-motion",
			Group:    "基础规范",
			NavTitle: "全局 Token 与动效",
			Title:    "1. 全局 Token、色板、海拔与动效",
			Subtitle: "语义色彩 · 字体阶梯 · 4px 间距 · 5 级表面海拔 · Motion",
			Icon:     lucide.Palette(),
			Render: func(tok theme.Tokens) {
				renderStoryTokensAndMotion(tok, st)
			},
		},
		{
			ID:       "controls-kit",
			Group:    "通用原语",
			NavTitle: "控件与交互引擎",
			Title:    "2. 基础控件与 6 大 UI 交互引擎",
			Subtitle: "onevra 控件 · ScrubNumber · ContextMenu · FilterBar · SidePeek · Toast",
			Icon:     lucide.SlidersHorizontal(),
			Render: func(tok theme.Tokens) {
				renderStoryControlsAndEngines(tok, st)
			},
		},
		{
			ID:       "science-carriers",
			Group:    "科学载体",
			NavTitle: "空间载体与贴纸",
			Title:    "3. 孔板、平皿、冻存盒与全量科研贴纸",
			Subtitle: "plate.View · plate.Rack · 全量试剂载体 + 8 种实验动物矢量贴纸",
			Icon:     lucide.FlaskConical(),
			Render: func(tok theme.Tokens) {
				renderStoryScienceCarriers(tok, st)
			},
		},
		{
			ID:       "darkroom-contact-sheet",
			Group:    "暗房图库",
			NavTitle: "暗房灯箱与印样",
			Title:    "3D. 暗房灯箱与印样画廊",
			Subtitle: "DarkroomLightbox · ContactSheetGrid · 2px 紧致方格 · tnum 时间线 · 双击 2x / 下滑关闭",
			Icon:     lucide.Aperture(),
			Render: func(tok theme.Tokens) {
				renderStoryDarkroomGallery(tok, st)
			},
		},
		{
			ID:       "craft-workshop",
			Group:    "工艺工坊",
			NavTitle: "工艺工坊",
			Title:    "3E. Topinspo 工艺工坊",
			Subtitle: "Top-lit 顶光 · EdgeFadeX · RecessedWell · NumericRoll · SlideConfirm · MorphAction · MiddleTruncate",
			Icon:     lucide.Sparkles(),
			Render: func(tok theme.Tokens) {
				renderStoryCraftWorkshop(tok, st)
			},
		},
	}
	sections = append(sections, extra...)

	densityLabel := map[string]string{
		theme.DensityCompact:     "紧凑密度",
		theme.DensityDefault:     "标准密度",
		theme.DensityComfortable: "舒展密度",
	}[tok.Density]
	if densityLabel == "" {
		densityLabel = "标准密度"
	}
	presetLabel := map[string]string{
		theme.PresetPaper: "纯净白纸",
		theme.PresetZinc:  "冷银极简",
		theme.PresetWarm:  "暖润纸面",
	}[tok.Preset]
	if presetLabel == "" {
		presetLabel = "纯净白纸"
	}
	modeLabel := "浅色"
	if tok.Dark {
		modeLabel = "深色"
	}

	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	vw, _ := c.Size()
	compactGallery := vw > 0 && vw < 760

	// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas))
	root.Children(func() {
		// Top Story Title & Live Control Toolbar
		topPadX := float32(tok.Spacing16)
		if compactGallery {
			topPadX = float32(tok.Spacing12)
		}
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(float32(tok.Spacing8), topPadX), style.Background(tok.Surface), style.Gap(float32(tok.Spacing8))).Children(func() {
			var desktopSearchSlot func()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !compactGallery {
				desktopSearchSlot = func() {
					// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(float32(tok.Spacing48) * 3.8)).Children(func() {
						components.TextBox(&st.Search, components.TextBoxOptions{
							LeadingIcon: lucide.Search(),
						}).Placeholder("过滤展区或控件…")
					})
				}
			}
			SectionHeader(tok, lucide.Layers(), "AsterLab 统一 UI 组件画廊",
				fmt.Sprintf("%s · %s · %s", densityLabel, presetLabel, modeLabel), desktopSearchSlot)
			if compactGallery {
				components.TextBox(&st.Search, components.TextBoxOptions{
					LeadingIcon: lucide.Search(),
				}).Placeholder("过滤展区或控件…").FillWidth()
			}

			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				trackInnerRad := tok.InnerControlRadius(tok.Spacing4 / 2)
				// Theme Light/Dark override pills
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("明暗").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
						for _, tm := range []struct{ id, lbl string }{
							{"follow", "跟随"},
							{"light", "浅色"},
							{"dark", "深色"},
						} {
							tm := tm
							on := st.ThemeOverride == tm.id
							v := components.ButtonGhost
							if on {
								v = components.ButtonToolbar
							}
							if components.Button(tm.lbl, v).Radius(trackInnerRad).Clicked() {
								st.ThemeOverride = tm.id
							}
						}
					})
				})

				// Preset override pills
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("色盘").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
						for _, pr := range []struct{ id, lbl string }{
							{theme.PresetPaper, "纯净白纸"},
							{theme.PresetZinc, "冷银灰"},
							{theme.PresetWarm, "暖润纸面"},
						} {
							pr := pr
							on := (st.PresetOverride == "" && tok.Preset == pr.id) || st.PresetOverride == pr.id
							v := components.ButtonGhost
							if on {
								v = components.ButtonToolbar
							}
							if components.Button(pr.lbl, v).Radius(trackInnerRad).Clicked() {
								st.PresetOverride = pr.id
							}
						}
					})
				})

				// Density override pills
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("密度").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
						for _, dn := range []struct{ id, lbl string }{
							{theme.DensityCompact, "紧凑"},
							{theme.DensityDefault, "标准"},
							{theme.DensityComfortable, "舒展"},
						} {
							dn := dn
							on := (st.DensityOverride == "" && tok.Density == dn.id) || st.DensityOverride == dn.id
							v := components.ButtonGhost
							if on {
								v = components.ButtonToolbar
							}
							if components.Button(dn.lbl, v).Radius(trackInnerRad).Clicked() {
								st.DensityOverride = dn.id
							}
						}
					})
				})

				if !compactGallery {
					narrowVar := components.ButtonSecondary
					if st.NarrowPreview {
						narrowVar = components.ButtonPrimary
					}
					if components.Button("520dp 窄屏预览", narrowVar).Clicked() {
						st.NarrowPreview = !st.NarrowPreview
						if st.NarrowPreview {
							st.MobilePreview = false
						}
					}

					mobileVar := components.ButtonSecondary
					if st.MobilePreview {
						mobileVar = components.ButtonPrimary
					}
					if components.Button("402dp iPhone 预览", mobileVar).Clicked() {
						st.MobilePreview = !st.MobilePreview
						if st.MobilePreview {
							st.NarrowPreview = false
						}
					}
				}

				stressLbl := "正常数据"
				stressVar := components.ButtonSecondary
				if st.StressMode {
					stressLbl = "极限压力"
					stressVar = components.ButtonPrimary
				}
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if components.Button(c.Key("gal-stress-toggle"), stressLbl, stressVar).Clicked() {
					st.StressMode = !st.StressMode
				}
			})
		})
		// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if compactGallery {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Background(tok.Surface)).Children(func() {
				ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						allBtn := components.Button("全部", components.ButtonGhost)
						if st.ActiveSection == "all" {
							allBtn = components.Button("全部", components.ButtonPrimary)
						}
						if allBtn.Clicked() {
							st.ActiveSection = "all"
						}
						for _, sec := range sections {
							sec := sec
							navLbl := sec.NavTitle
							if navLbl == "" {
								navLbl = sec.Title
							}
							v := components.ButtonSecondary
							if st.ActiveSection == sec.ID {
								v = components.ButtonPrimary
							}
							if components.Button(c.Key("mob-nav-"+sec.ID), navLbl, v).Clicked() {
								st.ActiveSection = sec.ID
							}
						}
					})
				})
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
		}

		// Main body: Left category sidebar (hidden on compact mobile screens) + Right live preview canvas
		ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !compactGallery {
				// Sidebar nav
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 4.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(float32(tok.Spacing48)*4.5), style.Height(style.Fill), style.Padding(float32(tok.Spacing8)), style.Gap(float32(tok.Spacing4)), style.Background(tok.Surface)).Children(func() {
					ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
							ListItem("story-nav-all", tok, ListItemOptions{
								Title:    "全部展区总览",
								Subtitle: fmt.Sprintf("%d 个模块组", len(sections)),
								Selected: st.ActiveSection == "all",
								StartSlot: func() {
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(lucide.LayoutGrid()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.Accent))
								},
								OnClick: func() { st.ActiveSection = "all" },
							})
							lastGroup := ""
							for _, sec := range sections {
								sec := sec
								if sec.Group != lastGroup {
									lastGroup = sec.Group
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing8), float32(tok.Spacing4), float32(tok.Spacing8))).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(sec.Group).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true))
									})
								}
								navLbl := sec.NavTitle
								if navLbl == "" {
									navLbl = sec.Title
								}
								ListItem("story-nav-"+sec.ID, tok, ListItemOptions{
									Title:    navLbl,
									Selected: st.ActiveSection == sec.ID,
									StartSlot: func() {
										ico := sec.Icon
										if ico == nil {
											ico = lucide.Box()
										}
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(ico).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.Accent))
									},
									OnClick: func() { st.ActiveSection = sec.ID },
								})
							}
						})
					})
				})
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(tok.BorderSubtle))
			}

			// Right preview canvas
			ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
				ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					canvasPad := float32(tok.Spacing16)
					if compactGallery {
						canvasPad = float32(tok.Spacing12)
					}
					// TODO(mygo 1.0): .Padding(canvasPad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					wrap := ui.Column().Style(style.Width(style.Fill), style.Padding(canvasPad), style.Gap(float32(tok.Spacing16)))
					if !compactGallery && (st.NarrowPreview || st.MobilePreview) {
						// TODO(mygo 1.0): .AlignItems is an attribute now: put s.AlignItems(…) in the element's Style, given a signal or a function of the state
						wrap.AlignItems(style.Center)
					}
					wrap.Children(func() {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						inner := ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing16)))
						if !compactGallery && st.MobilePreview {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
							inner.MaxWidth(402).Padding(float32(tok.Spacing12)).
								Radius(float32(tok.DialogRadius)).Border(2, tok.BorderStrong)
						} else if !compactGallery && st.NarrowPreview {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
							inner.MaxWidth(520).Padding(float32(tok.Spacing12)).
								Radius(float32(tok.PanelRadius)).Border(1, tok.BorderSelected)
						}
						inner.Children(func() {
							q := strings.ToLower(strings.TrimSpace(st.Search))
							shownCount := 0
							for _, sec := range sections {
								if st.ActiveSection != "all" && st.ActiveSection != sec.ID {
									continue
								}
								if q != "" && !strings.Contains(strings.ToLower(sec.Title+" "+sec.Subtitle+" "+sec.Group), q) {
									continue
								}
								shownCount++
								if sec.Render != nil {
									sec.Render(tok)
								}
							}
							if shownCount == 0 {
								EmptyState(tok, lucide.Search(), "未找到匹配的组件展区",
									"可清空顶部过滤词或切换回「全部展区总览」。", "重置过滤", func() {
										st.Search = ""
										st.ActiveSection = "all"
									})
							}
						})
					})
				})
			})
		})
	})

	// SidePeek + Toast live preview overlays (scoped inside Storybook root)
	SidePeek("storybook-sidepeek", tok, &st.PeekOpen, SidePeekOptions{
		Title:    "SidePeek 侧滑详情引擎预览",
		Subtitle: "Linear / Twenty 同款右侧滑出检查器，点击左侧遮罩或右上关闭返回画廊",
		Icon:     lucide.PanelRight(),
		Footer: func() {
			ui.Spacer()
			if components.Button("触发撤销提示 Toast", components.ButtonSecondary).Clicked() {
				prevVal := st.ScrubVal
				st.ScrubVal += 5
				st.DemoToasts.Push(Toast{
					Tone:    ToastSuccess,
					Message: fmt.Sprintf("SidePeek 已更新参数至 %.1f", st.ScrubVal),
					OnUndo:  func() { st.ScrubVal = prevVal },
				})
			}
			if components.Button("关闭抽屉", components.ButtonPrimary).Clicked() {
				st.PeekOpen = false
			}
		},
	}, func() {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("SidePeek 保留左侧笼架/表格全局视野，适合动物笼卡快速修订、试剂出入库核对与日程速览。").
			Style(style.FontSize(float32(tok.TextBody)), style.TextColor(tok.TextMuted))
		ScrubNumber("peek-scrub-demo", tok, &st.ScrubVal, ScrubOptions{
			Label: "实验给药剂量", Unit: "mg/kg", Min: 0, Max: 500, Step: 0.5, Decimals: 1, Width: 260,
		})
	})
	st.DemoToasts.Render(tok)

	if st.LightboxOpen {
		spec := findStorySpecimen(st.LightboxItemID)
		lbTitle := spec.Title
		if st.StressMode {
			lbTitle = craftStressFilename
		}
		DarkroomLightbox(tok, &st.LightboxOpen, &st.LightboxState, DarkroomLightboxProps{
			Key:          "storybook-darkroom-lightbox",
			Title:        lbTitle,
			FormatBadge:  spec.FormatBadge,
			MetaSummary:  spec.MetaSummary,
			Caption:      spec.Caption,
			HeroMatchKey: spec.HeroKey,
			Image:        spec.Bitmap,
			Actions: []DarkroomLightboxAction{
				{
					ID:      "insert",
					Label:   "插入当前实验",
					Icon:    lucide.Plus(),
					Primary: true,
					OnClick: func() {
						st.DemoToasts.Push(Toast{Tone: ToastSuccess, Message: "已插入：" + MiddleTruncate(lbTitle, 24)})
						st.LightboxOpen = false
					},
				},
				{
					ID:    "export",
					Label: "导出原片",
					Icon:  lucide.Download(),
					OnClick: func() {
						st.DemoToasts.Push(Toast{Tone: ToastInfo, Message: "已导出 " + spec.FormatBadge + "：" + spec.ID})
					},
				},
				{
					ID:    "ghost",
					Label: "设为叠影参考",
					Icon:  lucide.Layers(),
					OnClick: func() {
						st.DemoToasts.Push(Toast{Tone: ToastInfo, Message: "已设为叠影参考：" + spec.RoleBadge})
					},
				},
			},
		})
	}
}

func renderStoryTokensAndMotion(tok theme.Tokens, st *GalleryState) {
	// 1A. Color Swatches & Semantic Tokens
	c := ui.Current()
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	tokenCard := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)))
	ApplyElevation(tokenCard, tok, ElevationCard)
	tokenCard.Children(func() {
		SectionHeader(tok, lucide.Palette(), "1A. 全局色彩色板与状态 Token",
			fmt.Sprintf("Canvas/Surface/Element/Ghost/Border · 字号 %d/%d/%d/%d px", tok.TextPage, tok.TextSection, tok.TextBody, tok.TextMeta), nil)

		cat := theme.CategoricalPalette(tok.Dark)
		swatches := []struct {
			name string
			col  style.Color
		}{
			{"Canvas", tok.Canvas},
			{"Surface", tok.Surface},
			{"Elevated", tok.Elevated},
			{"Accent", tok.Accent},
			{"AccentSoft", tok.AccentSoftBg},
			{"ElementHover", tok.ElementHover},
			{"GhostHover", tok.GhostHover},
			{"Success", tok.Success},
			{"Warning", tok.Warning},
			{"Danger", tok.Danger},
		}
		for idx := 0; idx < min(4, len(cat)); idx++ {
			swatches = append(swatches, struct {
				name string
				col  style.Color
			}{fmt.Sprintf("实验分组 #%d", idx+1), cat[idx]})
		}
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			for i, sw := range swatches {
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Key(fmt.Sprintf("sw-%d", i)).
					Style(style.Width(float32(tok.Spacing48)*2.0), style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(tok.InnerControlRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(sw.col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(float32(tok.Spacing24)), style.Radius(tok.InnerControlRadius(tok.Spacing4)), style.Background(sw.col), style.BorderWidth(1), style.BorderColor(tok.Border))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(sw.name).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
				})
			}
		})

		// Brand + 5-Tier Elevation Ladder
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				if logo := theme.LogoParsedSmall(); logo != nil {
					ui.Icon(logo).Size(float32(tok.Spacing24), float32(tok.Spacing24))
				}
				ui.Column().Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("AsterLab 品牌与排版").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("H1=%d · Section=%d · Body=%d · Data=%d · Meta=%d px (tnum: 0123.45)",
						tok.TextPage, tok.TextSection, tok.TextBody, tok.TextData, tok.TextMeta).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				})
			})
		})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
			tiers := []struct {
				lbl, sub string
				ev       Elevation
			}{
				{"Canvas", "Level 0 · 画布", ElevationCanvas},
				{"Surface", "Level 1 · 表面", ElevationSurface},
				{"Card", "Level 2 · 卡片", ElevationCard},
				{"Floating", "Level 3 · 顶光", ElevationFloating},
				{"Modal", "Level 4 · 模态", ElevationModal},
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, tr := range tiers {
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.35) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				tile := ui.Column().Style(style.Width(float32(tok.Spacing48)*2.35), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Gap(2))
				ApplyElevation(tile, tok, tr.ev)
				if tr.ev <= ElevationSurface {
					// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
					tile.Radius(float32(tok.ControlRadius)).Border(1, tok.BorderStrong)
				}
				tile.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(tr.lbl).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(tr.sub).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
			}
		})

		// Interactive Motion Curve Sandbox + Spatial Emergence Grammar
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("动效沙盒：").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			nudgeBox := ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
			theme.ApplyNudge(nudgeBox, st.NudgeSeq)
			nudgeBox.Children(func() {
				if components.Button(fmt.Sprintf("切换磁吸状态 (#%d)", st.MotionStep), components.ButtonSecondary).Clicked() {
					st.MotionStep = (st.MotionStep + 1) % 3
				}
				if components.Button("触发轻晃提醒 ApplyNudge", components.ButtonGhost).Clicked() {
					st.NudgeSeq++
				}
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				pill := ui.Row().Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(1), style.BorderColor(tok.Border))
				bg := tok.Elevated
				lbl := "MotionSnappy · 静止态"
				if st.MotionStep == 1 {
					bg = tok.AccentSoftBg
					lbl = "MotionFluid · 过渡态"
				} else if st.MotionStep == 2 {
					bg = tok.SuccessBg
					lbl = "MotionHero · 达成态"
				}
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
				pill.Background(pill.AnimateColor("gal-mot-bg", bg, theme.MotionSnappy))
				pill.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
				})
			})
		})

		// 1B. Concentric Border Radius + Darkroom & Specular Rim Surface Ladder
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Stretch), style.Gap(float32(tok.Spacing12))).Children(func() {
			// Concentric Border Radius visual card
			// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 6.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			concCard := ui.Column().Key("gal-concentric-card").Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*6.5), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8)))
			concCard.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("1B. 同心圆角几何 (Concentric Border Radius)").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("R_inner = max(2, R_outer - pad) · 消除嵌套拐角视觉挤压").Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
					// DialogRadius (14) -> pad 4/6/8 -> Inner
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.DialogRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.BorderStrong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					dlgOuter := ui.Box().Style(style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.DialogRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderStrong))
					dlgOuter.Children(func() {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(tok.InnerDialogRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.SelectedRow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(tok.InnerDialogRadius(tok.Spacing4)), style.Background(tok.SelectedRow), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("Dialog %d -> Inner %.0f", tok.DialogRadius, tok.InnerDialogRadius(tok.Spacing4)).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("pad %d -> Inner %.0f", tok.Spacing8, tok.InnerDialogRadius(tok.Spacing8)).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true))
						})
					})

					// PanelRadius (12) -> pad Spacing4 (4) -> Inner (8)
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.BorderStrong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					pnlOuter := ui.Box().Style(style.Padding(float32(tok.Spacing4)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderStrong))
					pnlOuter.Children(func() {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.SelectedRow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.SelectedRow), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("Panel %d -> Inner %.0f", tok.PanelRadius, tok.InnerPanelRadius(tok.Spacing4)).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Textf("Control %d -> Inner %.0f", tok.ControlRadius, tok.InnerControlRadius(tok.Spacing4)).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true))
						})
					})
				})
			})

			// Darkroom & Specular Rim Surface Ladder card
			// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 6.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.DarkroomCanvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			drCard := ui.Column().Key("gal-darkroom-ladder").Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*6.5), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.DarkroomCanvas), style.BorderWidth(1), style.BorderColor(tok.DarkroomBorder), style.Gap(float32(tok.Spacing8)))
			drCard.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if tok.SpecularRim.A > 0 && r.W > 4 && r.H > 4 {
					p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, tok.SpecularRim, 1, theme.ConcentricRadius(float32(tok.PanelRadius), 1))
				}
			})
			drCard.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("1C. 暗房表面阶梯与 1px 高光边 (Darkroom & SpecularRim)").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.DarkroomText))
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					drSteps := []struct {
						lbl string
						bg  style.Color
					}{
						{"DarkroomCanvas", tok.DarkroomCanvas},
						{"DarkroomSurface", tok.DarkroomSurface},
						{"DarkroomElevated", tok.DarkroomElevated},
						{"DarkroomBadgeBg", tok.DarkroomBadgeBg},
					}
					for _, ds := range drSteps {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(ds.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(ds.bg), style.BorderWidth(1), style.BorderColor(tok.DarkroomBorder)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.DarkroomText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(ds.lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.DarkroomText), style.SingleLine(true))
						})
					}
				})
				// TODO(mygo 1.0): .Background(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.DarkroomMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("HairlineDivider · SpecularRim 1px 阳极氧化石墨边线（恒定暗房标定）").
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DarkroomMuted), style.SingleLine(true), style.Ellipsis("…"))
			})
		})

		// 1D. Spatial Emergence Motion Sandbox
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		sbCard := ui.Column().Key("gal-motion-sandbox").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8)))
		sbCard.Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("1D. 空间浮现动效沙盒 (Spatial Emergence)").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				triggers := []struct {
					id, lbl string
				}{
					{"quick-palette", "QuickPalette 95ms"},
					{"popover", "Popover 150ms"},
					{"modal", "Modal 190ms"},
					{"lightbox", "Lightbox 220ms"},
				}
				for _, tr := range triggers {
					tr := tr
					v := components.ButtonSecondary
					if st.SandboxOpen && st.SandboxTransition == tr.id {
						v = components.ButtonPrimary
					}
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					if components.Button(c.Key("sb-trig-"+tr.id), tr.lbl, v).Clicked() {
						if st.SandboxTransition == tr.id {
							st.SandboxOpen = !st.SandboxOpen
						} else {
							st.SandboxTransition = tr.id
							st.SandboxOpen = true
						}
					}
				}
				bdVar := components.ButtonSecondary
				if st.SandboxBackdrop {
					bdVar = components.ButtonPrimary
				}
				if components.Button(c.Key("sb-trig-backdrop"), "SheetBackdrop 0.94", bdVar).Clicked() {
					st.SandboxBackdrop = !st.SandboxBackdrop
				}
			})

			// Live Emergence Preview Stage
			// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48) * 1.7) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.HairlineDivider) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			stage := ui.Row().Key("gal-sb-stage").Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)*1.7), style.Padding(float32(tok.Spacing12)), style.Radius(tok.InnerPanelRadius(tok.Spacing4)), style.Background(tok.Canvas), style.BorderWidth(1), style.BorderColor(tok.HairlineDivider), style.Align(style.Center), style.Gap(float32(tok.Spacing12)))
			theme.ApplySheetBackdropDepth(stage, st.SandboxBackdrop)
			stage.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("工作区画布景深层 (ApplySheetBackdropDepth)").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					statusLbl := "Scale 1.00 · 正常前景"
					if st.SandboxBackdrop {
						statusLbl = fmt.Sprintf("Scale %.2f · 底部 Sheet 升起退让", theme.SheetBackdropScale)
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(statusLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if st.SandboxOpen {
					// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
					var tr ui.ElementTransition
					var trDesc string
					switch st.SandboxTransition {
					case "popover":
						tr = theme.AnchoredPopoverTransition()
						trDesc = "AnchoredPopoverTransition · 150ms · Scale 0.96 · Flip"
					case "modal":
						tr = theme.ModalDialogTransition()
						trDesc = "ModalDialogTransition · 190ms · Scale 0.96 · Y +6"
					case "lightbox":
						tr = theme.DarkroomLightboxTransition()
						trDesc = "DarkroomLightboxTransition · 220ms · Scale 0.93"
					default:
						tr = theme.QuickPaletteTransition()
						trDesc = "QuickPaletteTransition · 95ms · Scale 0.98 · Y -4"
					}
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
					surf := ui.Row().Key("sb-surf-"+st.SandboxTransition).
						Style(style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).
						Transition(tr)
					ApplyElevation(surf, tok, ElevationFloating)
					surf.Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.Sparkles()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.Accent))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(trDesc).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
					})
				}
			})
		})
	})
}

func renderStoryControlsAndEngines(tok theme.Tokens, st *GalleryState) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ctrlCard := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)))
	ApplyElevation(ctrlCard, tok, ElevationCard)
	ctrlCard.Children(func() {
		SectionHeader(tok, lucide.SlidersHorizontal(), "2A. 基础交互控件 & 6 大 UI 逻辑引擎",
			"onevra 全变体 · ScrubNumber · ContextMenu · FilterBar · SidePeek · Toast", nil)

		// Buttons & Badges row
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			components.Button("Primary 主按钮", components.ButtonPrimary)
			components.Button("Secondary 次按钮", components.ButtonSecondary)
			components.Button("Toolbar 工具", components.ButtonToolbar)
			components.Button("Ghost 幽灵", components.ButtonGhost)
			components.IconButton(lucide.Columns2(), "分屏图标钮", components.IconButtonCompact)
			Badge("Success", components.BadgeOptions{Tone: components.BadgeSuccess})
			Badge("Warning", components.BadgeOptions{Tone: components.BadgeWarning})
			Badge("Danger", components.BadgeOptions{Tone: components.BadgeDanger})
			Badge("Accent", components.BadgeOptions{Tone: components.BadgeAccent})
		})

		// Inputs, ScrubNumber, NumberInput, HoldToConfirm, Keycaps
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 4.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(float32(tok.Spacing48) * 4.5)).Children(func() {
				components.TextBox(&st.DemoInput, components.TextBoxOptions{LeadingIcon: lucide.PenLine()})
			})
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(float32(tok.Spacing48) * 3.3)).Children(func() {
				components.NumberInput(&st.SampleNum, 1, 100, 1, components.NumberInputOptions{
					LeadingText: "倍比",
				})
			})
			ScrubNumber("gal-scrub", tok, &st.ScrubVal, ScrubOptions{
				Label: "拖拽微调体重", Unit: "g", Min: 1, Max: 500, Step: 0.2, Decimals: 1, Width: float32(tok.Spacing48) * 3.8,
			})
			ui.Box().Key("kit-gal-hold").Children(func() {
				h := components.HoldToConfirm(&st.HoldConfirmed, "长按清空", components.HoldToConfirmOptions{
					ConfirmedLabel: "已清空",
					Duration:       900 * time.Millisecond,
					Tone:           components.HoldDanger,
				})
				if h.Changed() {
					st.HoldConfirmed = false
				}
			})
			components.Switch(&st.DemoToggle, "开关", components.SwitchOptions{})
			components.Checkbox(&st.DemoCheck, "已核验")
			Keycap(tok, "Ctrl+K / Ctrl+O")
			Keycap(tok, "Ctrl+Shift+F")
		})

		// FilterBar Engine Demo
		FilterBar("gal-filter", tok, &st.FilterState, []FilterField{
			{Key: "grade", Label: "设施等级", Options: []FilterOption{{Value: "SPF", Label: "SPF 屏障"}, {Value: "aquatic", Label: "水生系统"}}},
			{Key: "status", Label: "实验状态", Options: []FilterOption{{Value: "in_study", Label: "实验中"}, {Value: "breeding", Label: "繁育配对"}}},
		}, []SavedFilterView{
			{ID: "all", Label: "全部 (4)"},
			{ID: "spf", Label: "SPF 屏障", Filters: []ActiveFilter{{FieldKey: "grade", Value: "SPF"}}},
			{ID: "study", Label: "实验中", Filters: []ActiveFilter{{FieldKey: "status", Value: "in_study"}}},
		}, "组合筛选条件过滤演示…")

		// ContextMenu + SidePeek + Toast Triggers + ListItem
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			if components.Button("打开 SidePeek 侧滑抽屉", components.ButtonSecondary).Clicked() {
				st.PeekOpen = true
			}
			if components.Button("触发乐观撤销 Toast", components.ButtonSecondary).Clicked() {
				old := st.ScrubVal
				st.ScrubVal += 10
				st.DemoToasts.Push(Toast{
					Tone:    ToastInfo,
					Message: fmt.Sprintf("已调整参数为 %.1f g", st.ScrubVal),
					OnUndo:  func() { st.ScrubVal = old },
				})
			}
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ctxBox := ui.Row().Key("gal-ctx-box").
				Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
			ctxBox.Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.MousePointerClick()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.Accent))
				msg := "右键此处试用 kit.ContextMenu"
				if st.CtxLastAction != "" {
					msg = "已触发：" + st.CtxLastAction
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(msg).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
			})
			ContextMenu(ctxBox, func(m *Menu) {
				if m.Item("复制模块结构").Shortcut("Ctrl+C").Chosen() {
					st.CtxLastAction = "复制模块结构"
				}
				m.Submenu("导出与格式", func(sub *Menu) {
					if sub.Item("导出 PDF 报告").Chosen() {
						st.CtxLastAction = "导出 PDF 报告"
					}
					if sub.Item("导出 CSV 数据").Chosen() {
						st.CtxLastAction = "导出 CSV 数据"
					}
				})
				if m.Item("标记为基准模板").Chosen() {
					st.CtxLastAction = "标记为基准模板"
				}
			})
		})

		sampleRows := []struct {
			title, sub string
			indent     int
		}{
			{"抗肿瘤细胞增殖筛选", "文件夹 · 6 份实验", 0},
			{"HUVEC 水凝胶成管实验", "STEP 4 进行中 · 12 孔板", 1},
			{"MRSA 抑菌圈与 CFU 计数", "STEP 2 待记录 · 12 块平皿", 1},
		}
		if st.StressMode {
			sampleRows = []struct {
				title, sub string
				indent     int
			}{
				{MiddleTruncate(craftStressFilename, 34), "999+ 份实验 · 极限文件名压测 · 0 溢出", 0},
				{"HUVEC_VEGF50ng_GroupB_Plate02_WellA01_超长中英混排实验记录标题边界压测", "STEP 999+ 进行中 · 96 孔板 · 999+ 孔", 1},
				{"MRSA_InhibitionZone_LongTitleOverflowCheck_CFU_20261127_Batch999", "STEP 999+ 待记录 · 999+ 块平皿", 1},
			}
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
			for idx, r := range sampleRows {
				idx, r := idx, r
				badgeTxt := fmt.Sprintf("#%d", idx+1)
				if st.StressMode {
					badgeTxt = "999+"
				}
				ListItem(fmt.Sprintf("gal-li-%d", idx), tok, ListItemOptions{
					Title:       r.title,
					Subtitle:    r.sub,
					IndentLevel: r.indent,
					Selected:    st.SelectedIdx == idx,
					StartSlot: func() {
						ico := lucide.FlaskConical()
						if idx == 0 {
							ico = lucide.Folder()
						}
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(ico).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.Accent))
					},
					EndSlot: func() {
						components.Badge(badgeTxt, components.BadgeOptions{Tone: components.BadgeNeutral})
					},
					HoverEndSlot: func() {
						components.IconButton(lucide.Columns2(), "分屏打开", components.IconButtonCompact)
					},
					OnClick: func() {
						st.SelectedIdx = idx
					},
				})
			}
		})
		InlineBanner(tok, lucide.Info(), BannerInfo, "暗色模式下白底科研照片静息衰减至 86% 亮度，悬停恢复原图质感。", "", nil)
	})
}

func renderStoryScienceCarriers(tok theme.Tokens, st *GalleryState) {
	// Plates, Petri Dish & Cryo Rack
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	plateCard := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)))
	ApplyElevation(plateCard, tok, ElevationCard)
	plateCard.Children(func() {
		SectionHeader(tok, lucide.Grid2x2(), "3A. 空间实验载体（孔板 · 平皿 · 管架 · 流程节点）",
			"复用 internal/uikit/plate 与 workflownode 渲染", nil)

		demoWells := map[string]plate.WellState{
			"A1": {Group: "PBS", Role: "control"},
			"A2": {Group: "PBS", Role: "control"},
			"B1": {Group: "10uM", Role: "treatment"},
			"B2": {Group: "10uM", Role: "treatment"},
			"C1": {Group: "50uM", Role: "comparator"},
			"C2": {Group: "50uM", Role: "comparator"},
		}
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Start), style.Gap(float32(tok.Spacing16))).Children(func() {
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 8.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*8.2), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("24 孔板 / 框选分布视图").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				plate.View(plate.Props{
					Rows: 4, Cols: 6, Wells: demoWells, SelectedIDs: []string{"B1", "B2"},
					Interactive: true, HideFooter: true, Zoom: 0.72, State: &st.plateState,
				})
			})
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 5.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*5.2), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("四象限 90mm 琼脂平皿").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				plate.View(plate.Props{
					Rows: 2, Cols: 2, Topology: "dish", Wells: demoWells, HideFooter: true, Zoom: 0.78,
				})
			})
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 5.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*5.2), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("流程节点卡片 (workflownode)").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				workflownode.View(workflownode.NodeProps{
					ID: "gal-wf-1", Kind: workflownode.KindOperation, Order: "01", Tag: "Step",
					Title: "37°C CO2 孵育成管 6 h", State: workflownode.StateSelected,
					Params: []workflownode.ParamItem{{Key: "温度", Val: "37 °C"}, {Key: "湿度", Val: "95%"}},
				}, 1.0, nil)
			})
		})

		plate.Rack(plate.RackProps{
			Selected: "Lane2",
			Lanes: []plate.LaneState{
				{Position: "Lane1", SampleID: "PBS-1", Group: "对照", Status: "recorded", HasValue: true},
				{Position: "Lane2", SampleID: "HAMA-10", Group: "处理", Status: "recorded", HasValue: true},
				{Position: "Lane3", SampleID: "HAMA-50", Group: "阳性", Status: "excluded"},
				{Position: "Lane4", SampleID: "Blank", Status: "missing"},
			},
		})
	})

	// All Reagent + Box Stickers
	vessels := append([]labsticker.VesselSpec(nil), labsticker.AllVessels()...)
	vessels = append(vessels, labsticker.AllBoxes()...)
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	reagentCard := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing8)))
	ApplyElevation(reagentCard, tok, ElevationCard)
	reagentCard.Children(func() {
		SectionHeader(tok, lucide.Package(), "3B. 储藏室全量试剂器皿与冻存盒贴纸",
			fmt.Sprintf("%d 种标准耗材/冻存盒 SVG", len(vessels)), nil)
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, sp := range vessels {
				sp := sp
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.9) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				tile := ui.Column().Key("gal-ves-"+string(sp.ID)).
					Style(style.Width(float32(tok.Spacing48)*3.9), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(4))
				tile.Children(func() {
					if svg, err := labsticker.ParseVesselSVG(sp.ID); err == nil && svg != nil {
						ui.Image(svg).Size(44, 34)
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(sp.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(sp.VolumeLabel).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				})
			}
		})
	})

	// All 8 Lab Animal Vector Stickers
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	animalCard := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)))
	ApplyElevation(animalCard, tok, ElevationCard)
	animalCard.Children(func() {
		animals := labsticker.AllAnimals()
		SectionHeader(tok, lucide.PawPrint(), "3C. 实验动物矢量贴纸（动物房载体）", fmt.Sprintf("%d 种模式生物", len(animals)), nil)
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8))).Children(func() {
			for _, sp := range animals {
				sp := sp
				// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 4.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				tile := ui.Column().Key("gal-ani-"+string(sp.ID)).
					Style(style.Width(float32(tok.Spacing48)*4.5), style.Padding(float32(tok.Spacing12), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing4)))
				tile.Children(func() {
					labsticker.RenderAnimalSticker(sp.ID, 42)
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(sp.Title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(sp.CommonStrains).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				})
			}
		})
	})
}

type storySpecimen struct {
	ID          string
	BatchID     string
	Title       string
	FormatBadge string
	RoleBadge   string
	CapturedAt  string
	MetaSummary string
	Caption     string
	HeroKey     string
	Kind        string // "fluo" | "bright" | "gel" | "tube"
	Bitmap      *ui.Bitmap
}

var (
	storySpecimensOnce sync.Once
	storySpecimensList []storySpecimen
)

func getStorySpecimens() []storySpecimen {
	storySpecimensOnce.Do(func() {
		specs := []storySpecimen{
			{
				ID: "spec-huvec-1", BatchID: "B1",
				Title: "HUVEC · DAPI+FITC 共定位", FormatBadge: "DNG", RoleBadge: "A1", CapturedAt: "14:22",
				MetaSummary: "ISO 400 · 1/125 s · 5600K · 20x Obj",
				Caption:     "EXP-2026-1127 · 孔 A1 · 10 uM HAMA 处理组",
				HeroKey:     "sb-hero-huvec-1", Kind: "fluo",
			},
			{
				ID: "spec-huvec-2", BatchID: "B1",
				Title: "FITC 血管内皮通道", FormatBadge: "RAW+JPG", RoleBadge: "A2", CapturedAt: "14:24",
				MetaSummary: "ISO 640 · 1/60 s · 488nm · 20x Obj",
				Caption:     "EXP-2026-1127 · 孔 A2 · 荧光定量基线",
				HeroKey:     "sb-hero-huvec-2", Kind: "tube",
			},
			{
				ID: "spec-huvec-3", BatchID: "B1",
				Title: "PBS 对照明场相差", FormatBadge: "DNG", RoleBadge: "B1", CapturedAt: "14:27",
				MetaSummary: "ISO 100 · 1/500 s · 5400K · 10x Obj",
				Caption:     "EXP-2026-1127 · 孔 B1 · PBS 空白对照",
				HeroKey:     "sb-hero-huvec-3", Kind: "bright",
			},
			{
				ID: "spec-huvec-4", BatchID: "B1",
				Title: "TRITC 成管分支网络", FormatBadge: "PNG", RoleBadge: "B2", CapturedAt: "14:31",
				MetaSummary: "ISO 800 · 1/30 s · 561nm · 20x Obj",
				Caption:     "EXP-2026-1127 · 孔 B2 · 血管环完整度 92%",
				HeroKey:     "sb-hero-huvec-4", Kind: "fluo",
			},
			{
				ID: "spec-gel-1", BatchID: "B2",
				Title: "SDS-PAGE 考马斯亮蓝", FormatBadge: "TIFF", RoleBadge: "Lane1", CapturedAt: "18:05",
				MetaSummary: "16-bit · 曝光 0.8 s · 300 dpi",
				Caption:     "蛋白表达验证 · Marker 15–180 kDa",
				HeroKey:     "sb-hero-gel-1", Kind: "gel",
			},
			{
				ID: "spec-gel-2", BatchID: "B2",
				Title: "WB 化学发光 12s", FormatBadge: "DNG", RoleBadge: "Lane2", CapturedAt: "18:09",
				MetaSummary: "ISO 1600 · 12.0 s · f/2.8 · ChemiDoc",
				Caption:     "目的条带 52 kDa · 内参 GAPDH 36 kDa",
				HeroKey:     "sb-hero-gel-2", Kind: "gel",
			},
			{
				ID: "spec-gel-3", BatchID: "B2",
				Title: "抑菌圈平皿暗室复拍", FormatBadge: "RAW+JPG", RoleBadge: "Dish3", CapturedAt: "18:14",
				MetaSummary: "ISO 200 · 1/250 s · 5500K · f/4",
				Caption:     "MRSA 抑菌圈测定 · 环径 18.4 mm",
				HeroKey:     "sb-hero-gel-3", Kind: "tube",
			},
		}
		for i := range specs {
			specs[i].Bitmap = makeSyntheticLabBitmap(specs[i].Kind, i)
		}
		storySpecimensList = specs
	})
	return storySpecimensList
}

func findStorySpecimen(id string) storySpecimen {
	list := getStorySpecimens()
	for _, s := range list {
		if s.ID == id {
			return s
		}
	}
	return list[0]
}

func makeSyntheticLabBitmap(kind string, seed int) *ui.Bitmap {
	const sz = 160
	img := image.NewRGBA(image.Rect(0, 0, sz, sz))
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			fx := float64(x) / sz
			fy := float64(y) / sz
			var r, g, b uint8
			switch kind {
			case "fluo":
				// Darkfield fluorescence microscopy: glowing green/cyan/amber puncta on deep obsidian
				v1 := math.Sin((fx*9+float64(seed)*0.7)*math.Pi) * math.Cos((fy*9-float64(seed)*0.3)*math.Pi)
				v2 := math.Exp(-((fx-0.42)*(fx-0.42) + (fy-0.48)*(fy-0.48)) * 22)
				v3 := math.Exp(-((fx-0.66)*(fx-0.66) + (fy-0.36)*(fy-0.36)) * 30)
				glow := math.Max(0, v1)*0.45 + v2*0.95 + v3*0.75
				if seed%2 == 0 {
					r = uint8(min(255, int(12+glow*40)))
					g = uint8(min(255, int(18+glow*215)))
					b = uint8(min(255, int(24+glow*160)))
				} else {
					r = uint8(min(255, int(14+glow*220)))
					g = uint8(min(255, int(14+glow*145)))
					b = uint8(min(255, int(20+glow*45)))
				}
			case "tube":
				// Vascular ring / Petri colony ring pattern
				dx, dy := fx-0.5, fy-0.5
				dist := math.Sqrt(dx*dx + dy*dy)
				ring := math.Exp(-math.Pow((dist-0.28)*9, 2)) + 0.55*math.Exp(-math.Pow((dist-0.14)*12, 2))
				net := 0.5 + 0.5*math.Sin(fx*22+fy*14)
				val := math.Min(1.0, ring*(0.65+0.35*net))
				r = uint8(18 + val*120)
				g = uint8(24 + val*205)
				b = uint8(30 + val*180)
			case "gel":
				// SDS-PAGE electrophoresis bands across 4 lanes
				r, g, b = 18, 22, 28
				lane := int(fx * 5)
				inLane := (fx*5 - float64(lane))
				if lane >= 1 && lane <= 3 && inLane > 0.22 && inLane < 0.78 {
					band1 := math.Exp(-math.Pow((fy-0.28)*28, 2))
					band2 := math.Exp(-math.Pow((fy-0.54)*24, 2)) * (0.4 + 0.2*float64(lane))
					band3 := math.Exp(-math.Pow((fy-0.76)*30, 2)) * 0.85
					lum := math.Min(1.0, band1+band2+band3)
					r = uint8(18 + lum*195)
					g = uint8(24 + lum*210)
					b = uint8(36 + lum*215)
				}
			default: // brightfield phase contrast
				wave := 0.5 + 0.5*math.Sin(fx*16)*math.Cos(fy*16)
				base := 185 + int(wave*35)
				r, g, b = uint8(base), uint8(base+4), uint8(base+8)
			}
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return ui.NewBitmap(img)
}

func renderStoryDarkroomGallery(tok theme.Tokens, st *GalleryState) {
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	outer := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)))
	ApplyElevation(outer, tok, ElevationCard)
	outer.Children(func() {
		SectionHeader(tok, lucide.Aperture(), "3D. 暗房灯箱与印样画廊",
			"DarkroomLightbox · ContactSheetGrid · 2px 紧致方格 · tnum 时间线 · 点击入暗房（双击 2x / 下滑关闭）", func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					drVar := components.ButtonSecondary
					if st.ContactDarkroom {
						drVar = components.ButtonPrimary
					}
					if components.Button("暗房底色", drVar).Clicked() {
						st.ContactDarkroom = !st.ContactDarkroom
					}
					selVar := components.ButtonSecondary
					if st.ContactSelectOn {
						selVar = components.ButtonPrimary
					}
					if components.Button("多选模式", selVar).Clicked() {
						st.ContactSelectOn = !st.ContactSelectOn
					}
				})
			})

		specs := getStorySpecimens()
		var b1Items, b2Items []ContactSheetItem
		for i, sp := range specs {
			title := sp.Title
			roleBadge := sp.RoleBadge
			if st.StressMode {
				title = MiddleTruncate(craftStressFilename, 24)
				if i == 0 {
					roleBadge = "999+"
				}
			}
			it := ContactSheetItem{
				ID:           sp.ID,
				Title:        title,
				FormatBadge:  sp.FormatBadge,
				RoleBadge:    roleBadge,
				CapturedAt:   sp.CapturedAt,
				Image:        sp.Bitmap,
				HeroMatchKey: sp.HeroKey,
			}
			if sp.BatchID == "B1" {
				b1Items = append(b1Items, it)
			} else {
				b2Items = append(b2Items, it)
			}
		}

		b1Title := "2026-11-27 · B20261127-01 · HUVEC 免疫荧光"
		if st.StressMode {
			b1Title = MiddleTruncate(craftStressFilename, 32) + " (999+)"
		}
		batches := []ContactSheetBatch{
			{
				ID:          "B20261127-01",
				Title:       b1Title,
				Subtitle:    "20x 物镜 · 共聚焦/明场组",
				ActionLabel: "选择本批",
				OnAction: func() {
					st.ContactSelectOn = true
					for _, it := range b1Items {
						st.ContactSelected[it.ID] = true
					}
				},
				Items: b1Items,
			},
			{
				ID:          "B20261126-03",
				Title:       "2026-11-26 · B20261126-03 · 凝胶与平皿成像",
				Subtitle:    "ChemiDoc + 暗室复拍",
				ActionLabel: "清空选中",
				OnAction: func() {
					clear(st.ContactSelected)
				},
				Items: b2Items,
			},
		}

		var activeHero any
		if st.LightboxOpen {
			activeHero = findStorySpecimen(st.LightboxItemID).HeroKey
		}

		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		sheetWrap := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Overflow(style.Clip))
		if st.ContactDarkroom {
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			sheetWrap.Background(tok.DarkroomCanvas).Border(1, tok.DarkroomBorder)
		} else {
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			sheetWrap.Background(tok.Canvas).Border(1, tok.HairlineDivider)
		}
		sheetWrap.Children(func() {
			ContactSheetGrid(tok, batches, ContactSheetOptions{
				Darkroom:      st.ContactDarkroom,
				SelectedIDs:   st.ContactSelected,
				SelectionOn:   st.ContactSelectOn,
				ActiveHeroKey: activeHero,
				OnItemClick: func(item ContactSheetItem) {
					if st.ContactSelectOn {
						st.ContactSelected[item.ID] = !st.ContactSelected[item.ID]
						return
					}
					st.LightboxItemID = item.ID
					st.LightboxOpen = true
				},
			})
		})
	})
}

const (
	craftNormalFilename = "20261127_HUVEC_Plate02_WellA01_6h_FOV02.dng"
	craftStressFilename = "20261127_HUVECTUBE_VEGF50ng_GroupB_Plate02_WellA01_6h_FOV02_RAW_16bit.dng"
)

func renderStoryCraftWorkshop(tok theme.Tokens, st *GalleryState) {
	c := ui.Current()
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	outer := ui.Column().Key("craft-workshop-card").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12)))
	ApplyElevation(outer, tok, ElevationCard)
	outer.Children(func() {
		headerMeta := "Top-lit 顶光 · EdgeFadeX · RecessedWell · NumericRoll · SlideConfirm"
		if st.StressMode {
			headerMeta = "极限压力态 · 73 字符文件名 · 999+ 计数 · 402dp 零溢出"
		}
		SectionHeader(tok, lucide.Sparkles(), "3E. Topinspo 工艺工坊", headerMeta, func() {
			badgeTxt := "正常样本"
			badgeTone := components.BadgeNeutral
			if st.StressMode {
				badgeTxt = "999+ 极限压力"
				badgeTone = components.BadgeWarning
			}
			Badge(badgeTxt, components.BadgeOptions{Tone: badgeTone})
		})

		// 1. Top-lit Specular Rim cards & Recessed Well + ShortcutKeycaps
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Stretch), style.Gap(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 5.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			rimCard := ui.Column().Key("craft-toplit-card").Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*5.4), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8)))
			ApplyElevation(rimCard, tok, ElevationCard)
			rimCard.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("Top-lit Specular Rim (180° 顶光边线)").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
					Badge("ApplyTopLitBorder", components.BadgeOptions{Tone: components.BadgeAccent})
				})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("暗色模式由 SpecularRimTop → Border → SpecularRimBottom 单层渐变勾勒立体边缘。").
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				floatPill := ui.Row().Key("craft-toplit-floating").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
				ApplyElevation(floatPill, tok, ElevationFloating)
				floatPill.Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.Layers()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.Accent), style.NoShrink(true))
					lbl := "ElevationFloating · 顶光渐变描边"
					if st.StressMode {
						lbl = MiddleTruncate(craftStressFilename, 28)
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				})
			})

			// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 5.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			wellCard := ui.Column().Key("craft-recessed-card").Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*5.4), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8)))
			ApplyElevation(wellCard, tok, ElevationCard)
			wellCard.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("Recessed Well & 凹槽键帽 (ShortcutKeycaps)").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
					if st.StressMode {
						Badge("999+", components.BadgeOptions{Tone: components.BadgeDanger})
					}
				})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				wellTrack := ui.Row().Key("craft-recessed-well").Style(style.Width(style.Fill), style.Wrap(true), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Canvas), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
				theme.ApplyRecessedWell(wellTrack, tok)
				wellTrack.Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("快捷指令").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					ShortcutKeycaps(tok, "Ctrl", "K")
					ShortcutKeycaps(tok, "Shift", "Alt", "E")
				})
			})
		})

		// 2. ApplyEdgeFadeX Horizontal ScrollSnap Strip
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("craft-edgefade-box").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("ApplyEdgeFadeX + ScrollSnap(SnapMandatory) 印样横滑条").
					Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				stripMeta := "5 组样本"
				if st.StressMode {
					stripMeta = "999+ 样本"
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(stripMeta).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true))
			})
			strip := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill)).Key("craft-snap-strip").ScrollSnap(style.SnapMandatory)
			theme.ApplyEdgeFadeX(strip, tok, true, true)
			strip.Children(func() {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Stretch), style.Padding(float32(tok.Spacing4), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
					snapItems := []struct {
						id, title, meta string
					}{
						{"s1", "A1 · HUVEC_DAPI.dng", "ISO 400 · 20x"},
						{"s2", "A2 · VEGF_50ng.dng", "ISO 640 · 20x"},
						{"s3", "B1 · PBS_Ctrl.dng", "ISO 100 · 10x"},
						{"s4", "B2 · TRITC_Tube.dng", "ISO 800 · 20x"},
						{"s5", "C1 · ChemiDoc_WB.tiff", "16-bit · 12s"},
					}
					for _, item := range snapItems {
						item := item
						ttl := item.title
						meta := item.meta
						if st.StressMode {
							ttl = MiddleTruncate(craftStressFilename, 24)
							meta = "999+ · 16-bit RAW"
						}
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						sc := ui.Column().Key("craft-snap-"+item.id).
							Style(style.Width(float32(tok.Spacing48)*3.8), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Gap(float32(tok.Spacing4)), style.SnapAlign(style.Start))
						ApplyElevation(sc, tok, ElevationCard)
						sc.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(ttl).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
						})
					}
				})
			})
		})

		// 3. NumericRoll Mechanical Pipette Counter + MorphActionButton + SlideConfirm
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Stretch), style.Gap(float32(tok.Spacing12))).Children(func() {
			// Mechanical Pipette NumericRoll
			// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 5.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			pipetteCard := ui.Column().Key("craft-pipette-card").Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*5.4), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8)))
			ApplyElevation(pipetteCard, tok, ElevationCard)
			pipetteCard.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("机械移液器 NumericRoll 滚轮计数").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
					if components.Button(c.Key("craft-cnt-dec"), "-", components.ButtonSecondary).Clicked() {
						if st.CraftCounter > 0 {
							st.CraftCounter--
						}
					}
					cntStr := fmt.Sprintf("%d uL", st.CraftCounter)
					if st.StressMode {
						cntStr = "999+ uL"
					}
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					well := ui.Row().Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Justify(style.Center))
					theme.ApplyRecessedWell(well, tok)
					well.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(cntStr).
							Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.SingleLine(true)).
							ContentTransition(theme.NumericRoll(false))
					})
					if components.Button(c.Key("craft-cnt-inc"), "+", components.ButtonSecondary).Clicked() {
						st.CraftCounter++
					}
				})
			})

			// Width-stable MorphActionButton
			// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 5.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			morphCard := ui.Column().Key("craft-morph-card").Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*5.4), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8)))
			ApplyElevation(morphCard, tok, ElevationCard)
			morphCard.Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("等宽 MorphActionButton (Idle → Busy → Done)").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if MorphActionButton(tok, &st.CraftMorph, MorphActionOptions{
						Key:       "craft-morph-btn",
						IdleLabel: "归档实验数据",
						BusyLabel: "归档校验中…",
						DoneLabel: "已归档",
						IdleIcon:  lucide.Archive(),
						Primary:   true,
					}) {
						st.CraftMorph.Phase = MorphBusy
						st.CraftMorph.PhaseSince = time.Now()
					}
					if components.Button(c.Key("craft-morph-step"), "切换阶段", components.ButtonSecondary).Clicked() {
						st.CraftMorph.Phase = (st.CraftMorph.Phase + 1) % 3
					}
				})
			})
		})

		// SlideConfirm bar
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		slideCard := ui.Column().Key("craft-slide-card").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8)))
		ApplyElevation(slideCard, tok, ElevationCard)
		slideCard.Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("SlideConfirm 不可逆滑块确认 (≥82% 锁定 / <82% 弹簧回弹)").
					Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				if st.CraftSlide.Confirmed {
					if components.Button(c.Key("craft-slide-reset"), "重置滑块", components.ButtonGhost).Clicked() {
						st.CraftSlide.Reset()
					}
				}
			})
			slideLbl := "向右滑动销毁废液批号 · B20261127"
			if st.StressMode {
				slideLbl = "滑动确认销毁 " + MiddleTruncate(craftStressFilename, 24)
			}
			if SlideConfirm(tok, &st.CraftSlide, SlideConfirmOptions{
				Key:            "craft-slide-confirm",
				Label:          slideLbl,
				ConfirmedLabel: "已确认锁定销毁",
				Danger:         true,
			}) {
				st.DemoToasts.Push(Toast{
					Tone:             ToastDanger,
					Message:          "已锁定废液批号销毁操作",
					UndoLabel:        "撤销",
					ProgressOverride: 0.72,
					OnUndo: func() {
						st.CraftSlide.Reset()
					},
				})
			}
		})

		// 4. MiddleTruncate Before/After + FloatingSelectionBar + Undo Toast Trigger
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		truncCard := ui.Column().Key("craft-truncate-card").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8)))
		ApplyElevation(truncCard, tok, ElevationCard)
		truncCard.Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("MiddleTruncate 科研文件名智能中段截断对照").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			srcName := craftNormalFilename
			if st.StressMode {
				srcName = craftStressFilename
			}
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				Badge("原文", components.BadgeOptions{Tone: components.BadgeNeutral})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(srcName).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
			})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				Badge("28 字符", components.BadgeOptions{Tone: components.BadgeAccent})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(MiddleTruncate(srcName, 28)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
			})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				Badge("42 字符", components.BadgeOptions{Tone: components.BadgeSuccess})
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(MiddleTruncate(srcName, 42)).Style(style.FontSize(float32(tok.TextData)), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
			})
		})

		// FloatingSelectionBar + Undo Toast countdown hairline demo
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		fsbWrap := ui.Column().Key("craft-fsb-card").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8)))
		ApplyElevation(fsbWrap, tok, ElevationCard)
		fsbWrap.Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("FloatingSelectionBar 悬浮上下文操作条 & Undo Toast 倒计时进度条").
					Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				if components.Button(c.Key("craft-sel-add"), "选中 +1", components.ButtonSecondary).Clicked() {
					st.CraftSelectedCount++
				}
				if components.Button(c.Key("craft-sel-sub"), "选中 -1", components.ButtonSecondary).Clicked() {
					if st.CraftSelectedCount > 0 {
						st.CraftSelectedCount--
					}
				}
				if components.Button(c.Key("craft-undo-toast-btn"), "触发进度条 Undo Toast", components.ButtonSecondary).Clicked() {
					prev := st.CraftSelectedCount
					st.CraftSelectedCount = 0
					st.DemoToasts.Push(Toast{
						Tone:             ToastWarning,
						Message:          "已移除所选显微印样",
						UndoLabel:        "撤销",
						Duration:         6 * time.Second,
						ProgressOverride: 0.68,
						OnUndo: func() {
							st.CraftSelectedCount = prev
						},
					})
				}
			})
			selCount := st.CraftSelectedCount
			if st.StressMode {
				selCount = 999
			}
			FloatingSelectionBar(tok, FloatingSelectionBarProps{
				Key:        "craft-floating-bar",
				Count:      selCount,
				UnitLabel:  "项已选",
				ClearLabel: "清空",
				OnClear: func() {
					st.CraftSelectedCount = 0
				},
				Actions: []FloatingSelectionAction{
					{
						ID:      "export",
						Label:   "批量导出",
						Icon:    lucide.Download(),
						Primary: true,
						OnClick: func() {
							st.DemoToasts.Push(Toast{Tone: ToastSuccess, Message: fmt.Sprintf("已导出 %d 项样本", selCount)})
						},
					},
					{
						ID:     "delete",
						Label:  "移除",
						Icon:   lucide.Trash(),
						Danger: true,
						OnClick: func() {
							prev := st.CraftSelectedCount
							st.CraftSelectedCount = 0
							st.DemoToasts.Push(Toast{
								Tone:             ToastDanger,
								Message:          "已移除选中样本",
								UndoLabel:        "撤销",
								ProgressOverride: 0.65,
								OnUndo:           func() { st.CraftSelectedCount = prev },
							})
						},
					},
				},
			})
		})

		// 5. SkeletonCard & EmptyStateCard
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Stretch), style.Gap(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 5.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("craft-skel-wrap").Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*5.4), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("SkeletonCard 骨架占位卡").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				SkeletonCard(tok)
			})
			// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 5.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("craft-empty-wrap").Style(style.Grow(1), style.MinWidth(float32(tok.Spacing48)*5.4), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("EmptyStateCard 快捷键引导空态").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				emptyTitle := "暂无待归档的共聚焦图像"
				emptyHint := "拖拽 DNG/TIFF 至画廊或按下快捷键新建记录"
				if st.StressMode {
					emptyTitle = MiddleTruncate(craftStressFilename, 28)
					emptyHint = "999+ 条记录筛选为空 · 请重置条件或快捷键新建"
				}
				EmptyStateCard(tok, EmptyStateProps{
					Icon:        lucide.FlaskConical(),
					Title:       emptyTitle,
					Hint:        emptyHint,
					ActionLabel: "新建样本记录",
					Shortcuts:   []string{"Ctrl", "N"},
					OnAction: func() {
						st.CraftSelectedCount++
					},
				})
			})
		})
	})
}
