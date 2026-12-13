package kit

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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

// GalleryState holds interactive state and live preview overrides for AsterLab's UI Storybook.
type GalleryState struct {
	ActiveSection   string // "all" or section ID
	Search          string
	ThemeOverride   string // ""/"follow" | "light" | "dark"
	PresetOverride  string // "" | paper | zinc | warm
	DensityOverride string // "" | compact | default | comfortable
	NarrowPreview   bool
	MobilePreview   bool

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

	SandboxTransition string
	SandboxOpen       bool
	SandboxBackdrop   bool

	ContactDarkroom bool
	ContactDarkInit bool
	ContactSelectOn bool
	ContactSelected map[string]bool
	LightboxOpen    bool
	LightboxItemID  string
	LightboxState   DarkroomLightboxState

	StressMode         bool
	CraftInit          bool
	CraftCounter       int
	CraftMorph         MorphActionState
	CraftSlide         SlideConfirmState
	CraftSelectedCount int

	plateState plate.InteractionState
}

// RenderComponentGallery draws AsterLab's interactive UI Storybook backed by AsterUI and MyGo 1.0 Signals.
func RenderComponentGallery(st *GalleryState, extra ...StorySection) {
	c := ui.Current()
	if st == nil {
		st = &GalleryState{}
	}
	if st.PresetOverride != "" {
		_, g := theme.ActiveLook()
		theme.SetActiveLook(st.PresetOverride, g)
	}
	if st.DensityOverride != "" {
		theme.SetActiveDensity(st.DensityOverride)
	}
	switch st.ThemeOverride {
	case "light":
		c.SetTheme(theme.LightTheme())
	case "dark":
		c.SetTheme(theme.DarkTheme())
	}
	tok := theme.GetTokens(c.Theme())

	initSec := st.ActiveSection
	if initSec == "" {
		initSec = "tokens-motion"
	}
	activeSig := ui.NewSignal(initSec)

	builtin := []StorySection{
		{
			ID:       "tokens-motion",
			Group:    "基础规范",
			NavTitle: "Tokens & 动效",
			Title:    "设计令牌与 90/10 纸面体系 (Tokens & Motion)",
			Subtitle: "基于 AsterUI tokens + motion：4px 栅格、90/10 黑白灰纸面、四档圆角与 Darkroom 表面阶梯",
			Icon:     lucide.Palette(),
			Render:   func(_ *ui.Context, tk theme.Tokens) { renderTokensAndMotionStory(st, tk) },
		},
		{
			ID:       "controls-kit",
			Group:    "控件原语",
			NavTitle: "Controls & Kit",
			Title:    "AsterUI 原生信号控件与 Craft 交互原语",
			Subtitle: "Button, Badge, TextBox, ScrubNumber, FilterBar, Keycap, MorphActionButton, SlideConfirm",
			Icon:     lucide.SlidersHorizontal(),
			Render:   func(_ *ui.Context, tk theme.Tokens) { renderControlsAndKitStory(st, tk) },
		},
		{
			ID:       "science-carriers",
			Group:    "科学载体",
			NavTitle: "孔板 · 贴纸 · 节点",
			Title:    "科学领域视觉载体 (Plate, LabSticker, WorkflowNode)",
			Subtitle: "96 孔板、器皿贴纸货架与流程步骤卡片",
			Icon:     lucide.FlaskConical(),
			Render:   func(_ *ui.Context, tk theme.Tokens) { renderScienceCarriersStory(st, tk) },
		},
		{
			ID:       "craft-workshop",
			Group:    "工艺工坊",
			NavTitle: "Topinspo 工艺工坊",
			Title:    "3E. Topinspo 工艺工坊",
			Subtitle: "MorphActionButton · SlideConfirm · FloatingSelectionBar · SkeletonCard · EmptyStateCard",
			Icon:     lucide.Sparkles(),
			Render:   func(_ *ui.Context, tk theme.Tokens) { renderCraftWorkshopStory(st, tk) },
		},
	}

	allSections := make([]StorySection, 0, len(builtin)+len(extra))
	allSections = append(allSections, builtin...)
	allSections = append(allSections, extra...)

	findSection := func(id string) (StorySection, bool) {
		for _, sec := range allSections {
			if sec.ID == id {
				return sec, true
			}
		}
		return StorySection{}, false
	}

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Canvas)).Children(func() {
		// Left navigation rail (hidden on narrow mobile preview <= 520px)
		if !st.MobilePreview && c.Size().Peek().Width > 520 {
			ui.ScrollView().Style(
				s.Width(220),
				s.Height(s.Fill),
				s.NoShrink(true),
				s.Background(tok.SidebarBackground),
				s.Padding(float32(tok.Spacing12)),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Text("AsterLab Storybook").Style(
						s.FontSize(float32(tok.TextData)),
						s.FontWeight(s.Bold),
						s.TextColor(tok.Text),
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					)
					for _, sec := range allSections {
						sec := sec
						navLbl := sec.NavTitle
						if navLbl == "" {
							navLbl = sec.Title
						}
						craft.ListItem(tok.Tokens, craft.ListItemOptions{
							Label:        navLbl,
							Compact:      true,
							SelectedWhen: func() bool { return activeSig.Get() == sec.ID },
							StartSlot: func() {
								if sec.Icon != nil {
									craft.IconBox(tok.Tokens, sec.Icon, tok.TextMuted)
								}
							},
							OnClick: func() {
								st.ActiveSection = sec.ID
								activeSig.Set(sec.ID)
							},
						}).Key("gal-nav-" + sec.ID)
					}
				})
			})
		}

		// Main scrollable canvas
		ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(float32(tok.Spacing24))).Children(func() {
			ui.DynamicOn(activeSig.Get, func(curID string) {
				if curID == "all" {
					ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing24))).Children(func() {
						for _, sec := range allSections {
							renderStorySectionCard(c, tok, sec)
						}
					})
					return
				}
				if sec, ok := findSection(curID); ok {
					renderStorySectionCard(c, tok, sec)
					return
				}
				if len(allSections) > 0 {
					renderStorySectionCard(c, tok, allSections[0])
				}
			})
		})
	})
}

func renderStorySectionCard(c *ui.Context, tok theme.Tokens, sec StorySection) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16))).Children(func() {
		SectionHeader(tok, sec.Icon, sec.Title, sec.Group, nil)
		if sec.Subtitle != "" {
			ui.Text(sec.Subtitle).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		}
		if sec.Render != nil {
			sec.Render(c, tok)
		}
	})
}

func renderTokensAndMotionStory(_ *GalleryState, tok theme.Tokens) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16))).Children(func() {
		// Surface ladder
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing12))).Children(func() {
			for _, sw := range []struct {
				name string
				col  s.Color
			}{
				{"Canvas", tok.Canvas},
				{"Surface", tok.Surface},
				{"Elevated", tok.Elevated},
				{"RecessedWell", tok.RecessedWell},
				{"Accent", tok.Accent},
				{"Success", tok.Success},
				{"Warning", tok.Warning},
				{"Danger", tok.Danger},
			} {
				ui.Column().Style(
					s.MinWidth(120),
					s.Padding(float32(tok.Spacing12)),
					s.Radius(float32(tok.PanelRadius)),
					s.Background(tok.Surface),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
					s.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Box().Style(
						s.Width(s.Fill),
						s.Height(float32(tok.Spacing24)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(sw.col),
						s.BorderWidth(1),
						s.BorderColor(tok.Border),
					)
					ui.Text(sw.name).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
				})
			}
		})

		// Darkroom surface ladder
		ui.Column().Key("gal-darkroom-ladder").Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(float32(tok.PanelRadius)),
			s.Background(tok.DarkroomCanvas),
			s.BorderWidth(1),
			s.BorderColor(tok.DarkroomBorder),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text("1C. 暗房表面阶梯与 1px 高光边 (Darkroom & SpecularRim)").Style(
				s.FontSize(float32(tok.TextData)),
				s.FontWeight(s.Bold),
				s.TextColor(tok.DarkroomText),
			)
			ui.Row().Style(s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
				for _, ds := range []struct {
					lbl string
					bg  s.Color
				}{
					{"DarkroomCanvas", tok.DarkroomCanvas},
					{"DarkroomSurface", tok.DarkroomSurface},
					{"DarkroomElevated", tok.DarkroomElevated},
					{"DarkroomBadgeBg", tok.DarkroomBadgeBg},
				} {
					ui.Row().Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
						s.Background(ds.bg),
						s.BorderWidth(1),
						s.BorderColor(tok.DarkroomBorder),
					).Children(func() {
						ui.Text(ds.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.DarkroomText), s.SingleLine(true))
					})
				}
			})
		})
	})
}

func renderControlsAndKitStory(st *GalleryState, tok theme.Tokens) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16))).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			components.Button("Primary", components.ButtonPrimary)
			components.Button("Secondary", components.ButtonSecondary)
			components.Button("Outline", components.ButtonOutline)
			components.Button("Ghost", components.ButtonGhost)
			Badge("Neutral", components.BadgeNeutral)
			Badge("Accent", components.BadgeAccent)
			Badge("Success", components.BadgeSuccess)
			Badge("Warning", components.BadgeWarning)
			Badge("Danger", components.BadgeDanger)
		})

		ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
			inputSig := ui.NewSignal(st.DemoInput)
			ui.Box().Style(s.Width(220)).Children(func() {
				components.TextBox(inputSig, components.TextBoxOptions{Placeholder: "输入检索条件…"})
			})
			ScrubNumber("gal-scrub", tok, &st.ScrubVal, ScrubOptions{
				Label:    "体积",
				Unit:     "µL",
				Min:      0,
				Max:      500,
				Step:     0.5,
				Decimals: 1,
			})
			Keycap(tok, "Ctrl+K / Ctrl+P")
			HoldToConfirm(&st.HoldConfirmed, "长按清空", HoldToConfirmOptions{Tone: HoldDanger})
			MorphActionButton(tok, &st.CraftMorph, MorphActionOptions{
				Key:       "gal-morph",
				IdleLabel: "执行计算",
				BusyLabel: "计算中…",
				DoneLabel: "已完成",
			})
		})

		InlineBanner(tok, lucide.Info(), BannerInfo, "AsterUI Signals 原生组件已接入", "", nil)
	})
}

func renderScienceCarriersStory(st *GalleryState, tok theme.Tokens) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16))).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Gap(float32(tok.Spacing12))).Children(func() {
			workflownode.View(workflownode.NodeProps{
				ID:    "step-1",
				Kind:  workflownode.KindOperation,
				Order: "01",
				Title: "细胞接种",
				Params: []workflownode.ParamItem{
					{Key: "密度", Val: "5×10³ cells/well"},
					{Key: "体积", Val: "100 µL"},
				},
			}, 1.0, nil)
			if specs := labsticker.AllVessels(); len(specs) > 0 {
				labsticker.RenderSticker(specs[0].ID, nil, labsticker.StickerOptions{})
			}
		})
		plate.View(plate.Props{
			Rows:        3,
			Cols:        4,
			Interactive: true,
			State:       &st.plateState,
			Wells: map[string]plate.WellState{
				"A1": {Group: "Ctrl", SampleID: "NC-1", Replicate: 1},
				"A2": {Group: "Ctrl", SampleID: "NC-2", Replicate: 2},
				"B1": {Group: "Treat", SampleID: "Drug-1", Replicate: 1},
			},
		})
		ui.Text(fmt.Sprintf("SampleNum: %.1f", st.SampleNum)).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		_ = strings.TrimSpace("")
	})
}

func renderCraftWorkshopStory(st *GalleryState, tok theme.Tokens) {
	stressSig := ui.NewSignal(st.StressMode)
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			components.Button(func() string {
				if stressSig.Get() {
					return "极限压力"
				}
				return "正常数据"
			}, components.ButtonSecondary).OnClick(func() {
				next := !stressSig.Peek()
				st.StressMode = next
				stressSig.Set(next)
			})
			ui.Show(stressSig, func() {
				Badge("999+ uL", components.BadgeAccent)
			})
			MorphActionButton(tok, &st.CraftMorph, MorphActionOptions{
				Key:       "cw-morph",
				IdleLabel: "归档批次",
				BusyLabel: "归档中…",
				DoneLabel: "已归档",
				Primary:   true,
			})
		})
		SlideConfirm(tok, &st.CraftSlide, SlideConfirmOptions{
			Key:            "cw-slide",
			Label:          "滑动确认重置",
			ConfirmedLabel: "已确认重置",
			Danger:         true,
		})
		if st.CraftSelectedCount > 0 {
			FloatingSelectionBar(tok, FloatingSelectionBarProps{
				Key:        "cw-fsb",
				Count:      st.CraftSelectedCount,
				UnitLabel:  "项已选",
				ClearLabel: "清空",
				OnClear:    func() { st.CraftSelectedCount = 0 },
			})
		}
		if st.DemoToasts != nil {
			st.DemoToasts.Render(tok)
		}
		SkeletonCard(tok)
		EmptyStateCard(tok, EmptyStateProps{
			Icon:        lucide.FlaskConical(),
			Title:       "暂无实验记录",
			Hint:        "点击下方按钮创建新实验",
			ActionLabel: "新建实验",
			Shortcuts:   []string{"Ctrl", "N"},
			OnAction:    func() {},
		})
	})
}
