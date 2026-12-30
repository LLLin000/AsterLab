package shell

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/agent"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	nousui "github.com/LLLin000/AsterNous/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

func (s *Shell) ensureRightDrawerDefaults() {
	if s.RightTab < 0 || s.RightTab > RightTabCalendar {
		s.RightTab = 0
	}
	if s.RightTab == RightTabPlugin {
		if _, ok := s.activePluginSidebar(); !ok {
			s.RightTab = 0
		}
	}
	if !s.RightCalc.Initialized {
		s.RightCalc.Initialized = true
		if strings.TrimSpace(s.RightCalc.StockUnit) == "" {
			s.RightCalc.StockUnit = "µg/mL"
		}
		if strings.TrimSpace(s.RightCalc.TargetUnit) == "" {
			s.RightCalc.TargetUnit = "ng/mL"
		}
		if strings.TrimSpace(s.RightCalc.VolUnit) == "" {
			s.RightCalc.VolUnit = "mL"
		}
		if strings.TrimSpace(s.RightCalc.MolarTargetUnit) == "" {
			s.RightCalc.MolarTargetUnit = "mM"
		}
		if strings.TrimSpace(s.RightCalc.MolarVolUnit) == "" {
			s.RightCalc.MolarVolUnit = "mL"
		}
	}
	// Normalize legacy ASCII micro symbols cleanly across both isolated modes.
	s.RightCalc.StockUnit = normalizeQuickUnitDisplay(s.RightCalc.StockUnit)
	s.RightCalc.TargetUnit = normalizeQuickUnitDisplay(s.RightCalc.TargetUnit)
	s.RightCalc.VolUnit = normalizeQuickVolUnit(s.RightCalc.VolUnit)
	s.RightCalc.MolarTargetUnit = normalizeQuickUnitDisplay(s.RightCalc.MolarTargetUnit)
	s.RightCalc.MolarVolUnit = normalizeQuickVolUnit(s.RightCalc.MolarVolUnit)

	if !s.BenchTimer.Initialized {
		s.BenchTimer = BenchTimerState{
			Initialized:  true,
			PresetMin:    15,
			CustomMin:    "15",
			TotalSec:     15 * 60,
			RemainingSec: 15 * 60,
		}
		s.loadBenchTimerState()
	}
}

type benchTimerPersist struct {
	ID            string           `json:"id,omitempty"`
	Title         string           `json:"title,omitempty"`
	PresetMin     int              `json:"presetMin"`
	CustomMin     string           `json:"customMin,omitempty"`
	TotalSec      int              `json:"totalSec"`
	RemainingSec  int              `json:"remainingSec"`
	BaseRemSec    int              `json:"baseRemSec"`
	Running       bool             `json:"running"`
	StartedAt     string           `json:"startedAt,omitempty"`
	Steps         []BenchTimerStep `json:"steps,omitempty"`
	ActiveStepIdx int              `json:"activeStepIdx,omitempty"`
}

func (s *Shell) benchTimerStatePath() string {
	if s == nil {
		return ""
	}
	if vp := strings.TrimSpace(s.VaultPathInput); vp != "" && filepath.IsAbs(vp) {
		return filepath.Join(vp, ".asterlab", "bench_timer.json")
	}
	return ""
}

func (s *Shell) saveBenchTimerState() {
	vp := ""
	if s != nil {
		vp = strings.TrimSpace(s.VaultPathInput)
	}
	if vp == "" {
		return
	}
	if fi, err := os.Stat(vp); err != nil || !fi.IsDir() {
		return
	}
	path := s.benchTimerStatePath()
	if path == "" {
		return
	}
	bt := &s.BenchTimer
	p := benchTimerPersist{
		ID:            bt.ID,
		Title:         bt.Title,
		PresetMin:     bt.PresetMin,
		CustomMin:     bt.CustomMin,
		TotalSec:      bt.TotalSec,
		RemainingSec:  bt.RemainingSec,
		BaseRemSec:    bt.BaseRemSec,
		Running:       bt.Running,
		Steps:         bt.Steps,
		ActiveStepIdx: bt.ActiveStepIdx,
	}
	if bt.Running && !bt.StartedAt.IsZero() {
		p.StartedAt = bt.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	data, err := json.Marshal(p)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err == nil {
		_ = os.Rename(tmp, path)
	} else {
		_ = os.WriteFile(path, data, 0o600)
	}
}

func (s *Shell) loadBenchTimerState() {
	path := s.benchTimerStatePath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return
	}
	var p benchTimerPersist
	if err := json.Unmarshal(data, &p); err != nil {
		return
	}
	if p.TotalSec <= 0 {
		return
	}
	bt := &s.BenchTimer
	bt.Initialized = true
	bt.ID = p.ID
	bt.Title = p.Title
	bt.Steps = p.Steps
	bt.ActiveStepIdx = p.ActiveStepIdx
	bt.PresetMin = p.PresetMin
	bt.CustomMin = p.CustomMin
	if strings.TrimSpace(bt.CustomMin) == "" && p.PresetMin > 0 {
		bt.CustomMin = strconv.Itoa(p.PresetMin)
	}
	bt.TotalSec = p.TotalSec
	bt.BaseRemSec = p.BaseRemSec
	if bt.BaseRemSec <= 0 {
		bt.BaseRemSec = p.RemainingSec
	}
	bt.RemainingSec = max(0, p.RemainingSec)
	bt.Running = false
	bt.StartedAt = time.Time{}
	if p.Running && p.StartedAt != "" {
		if st, err := time.Parse(time.RFC3339Nano, p.StartedAt); err == nil {
			rem := bt.BaseRemSec - int(time.Since(st).Seconds())
			if rem <= 0 {
				bt.RemainingSec = 0
				bt.Running = false
				s.saveBenchTimerState()
			} else {
				bt.RemainingSec = rem
				bt.StartedAt = st
				bt.Running = true
			}
		}
	}
}

type drawerContextKind uint8

const (
	drawerCtxDocument drawerContextKind = iota
	drawerCtxCalendar
	drawerCtxPantry
)

func (s *Shell) activeDrawerContext() drawerContextKind {
	tab := s.ActiveTab()
	if tab != nil {
		switch tab.Kind {
		case TabCalendar:
			return drawerCtxCalendar
		case TabPantry:
			return drawerCtxPantry
		case TabFile:
			return drawerCtxDocument
		}
	}
	if s.Page == Tools {
		return drawerCtxPantry
	}
	if s.Page == Project {
		return drawerCtxCalendar
	}
	return drawerCtxDocument
}

type rightDrawerTabSpec struct {
	short string
	title string
	icon  *ui.SVG
}

func (s *Shell) drawerTabSpecsForContext(ctx drawerContextKind) []rightDrawerTabSpec {
	switch ctx {
	case drawerCtxCalendar:
		return []rightDrawerTabSpec{
			{short: "日程概览", title: "日程概览", icon: lucide.CalendarDays()},
		}
	case drawerCtxPantry:
		return []rightDrawerTabSpec{
			{short: "库存概览", title: "试剂库存概览", icon: lucide.Package()},
		}
	default:
		return []rightDrawerTabSpec{
			{short: "文档导览", title: "文档导览", icon: lucide.ListTree()},
		}
	}
}

func (s *Shell) drawerTabsForContext(ctx drawerContextKind) (shortLabels, fullTitles []string) {
	specs := s.drawerTabSpecsForContext(ctx)
	shortLabels = make([]string, len(specs))
	fullTitles = make([]string, len(specs))
	for i, sp := range specs {
		shortLabels[i] = sp.short
		fullTitles[i] = sp.title
	}
	return shortLabels, fullTitles
}

func renderDrawerLiquidLensPill[T comparable](
	tok theme.Tokens,
	selected *ui.Signal[T],
	options []craft.SharedPillOption[T],
	matchKey string,
	label string,
	fillWidth bool,
	onChange func(T),
) ui.Element {
	trackAttrs := []style.Attr{
		style.Direction(style.Horizontal),
		craft.RecessedWellStyle(tok.Tokens),
		style.Padding(float32(tok.Spacing4)),
		style.Radius(float32(tok.PillRadius)),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing4)),
	}
	if fillWidth {
		trackAttrs = append(trackAttrs, style.Width(style.Fill))
	} else {
		trackAttrs = append(trackAttrs, style.NoShrink(true))
	}
	track := ui.Row().Role(ui.RoleRadioGroup).BaseStyle(trackAttrs...)
	if label != "" {
		track.Label(label)
	}
	track.Children(func() {
		for _, opt := range options {
			opt := opt
			isSelected := func() bool {
				return selected != nil && selected.Get() == opt.Value
			}
			btnAttrs := []style.Attr{
				style.Radius(float32(tok.PillRadius)),
				style.Align(style.Center),
				style.Justify(style.Center),
				style.Cursor(style.CursorPointer),
				style.Hover(style.Background(tok.GhostHover)),
			}
			if fillWidth {
				btnAttrs = append(btnAttrs, style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)))
			} else {
				btnAttrs = append(btnAttrs, style.NoShrink(true), style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing12)))
			}
			btn := ui.ButtonBase().
				Role(ui.RoleRadio).
				Label(opt.Label).
				Checked(isSelected).
				BaseStyle(btnAttrs...)
			theme.ApplyTactilePress(btn)
			btn.OnClick(func() {
				if selected != nil {
					selected.Set(opt.Value)
				}
				if onChange != nil {
					onChange(opt.Value)
				}
			})
			btn.Children(func() {
				ui.Box().IgnoreInput(true).Style(
					style.Position(style.Absolute),
					style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
				).Children(func() {
					ui.Show(isSelected, func() {
						ui.Box().IgnoreInput(true).Style(
							style.Position(style.Absolute),
							style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
							style.Radius(float32(tok.PillRadius)),
							style.Background(tok.Fill2),
							style.BorderWidth(1),
							style.BorderColor(tok.Line2),
							theme.LiquidLens(matchKey),
						)
					})
				})
				ui.Text(opt.Label).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(func() style.Weight {
						if isSelected() {
							return style.Semibold
						}
						return style.Medium
					}),
					style.SingleLine(true),
					style.Ellipsis("…"),
					style.TextColor(func() style.Color {
						if isSelected() {
							return tok.Text
						}
						return tok.TextMuted
					}),
				)
			})
		}
	})
	return track
}

func (s *Shell) rightDrawerHeader() {
	c := ui.Current()
	tok := ui.Untrack(func() theme.Tokens { return theme.GetTokens(c.Theme()) })
	s.ensureRightDrawerDefaults()
	if s.RightTab == RightTabCalendar {
		s.renderRightCalendarHeader(tok)
		return
	}
	if s.RightTab == RightTabPlugin {
		if ent, ok := s.activePluginSidebar(); ok {
			ico := ent.Provider.SidebarIcon()
			if ico == nil {
				ico = lucide.Puzzle()
			}
			title := strings.TrimSpace(ent.Provider.SidebarTitle())
			if title == "" {
				title = ent.Manifest.Name
			}
			ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				kit.IconBox(tok, ico, tok.Text)
				ui.Text(title).Style(
					style.FontSize(float32(tok.TextBody)),
					style.FontWeight(style.Semibold),
					style.TextColor(tok.Text),
					style.SingleLine(true),
					style.Ellipsis("…"),
					style.MinWidth(0),
					style.Grow(1),
				).TooltipTruncated()
			})
			return
		}
	}
	if s.RightTab == RightTabInspector {
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			kit.IconBox(tok, lucide.SlidersHorizontal(), tok.Text)
			ui.Text("模块详情").Style(
				style.FontSize(float32(tok.TextBody)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.SingleLine(true),
				style.Ellipsis("…"),
				style.MinWidth(0),
				style.Grow(1),
			).TooltipTruncated()
		})
		return
	}
	if s.RightTab == 3 {
		inSettings := s.ensureNousDockedSettings()
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.DynamicOn(s.nousOrbState, func(orbState agent.OrbState) {
				agent.AsterOrb(tok.Tokens, agent.OrbOptions{
					Size:   float32(tok.Spacing20),
					State:  orbState,
					Static: s.nousStaticOrb,
				})
			})
			ui.Text(func() string {
				if inSettings.Get() {
					return "科研助手设置"
				}
				return "AsterNous"
			}).Style(
				style.FontSize(float32(tok.TextBody)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.SingleLine(true),
				style.Ellipsis("…"),
				style.MinWidth(0),
				style.Grow(1),
			).TooltipTruncated()
		})
		return
	}
	ctx := s.activeDrawerContext()
	_, titles := s.drawerTabsForContext(ctx)
	title := titles[0]
	if s.RightTab == 1 {
		title = "速算与计时"
	}
	ui.Text(title).Style(
		style.FontSize(float32(tok.TextBody)),
		style.FontWeight(style.Semibold),
		style.TextColor(tok.Text),
		style.SingleLine(true),
		style.Ellipsis("…"),
		style.MinWidth(0),
		style.Grow(1),
	).TooltipTruncated()
}

func (s *Shell) rightDrawer() {
	s.withHost(func() {
		c := ui.Current()
		tok := peekTokens(c)
		s.ensureRightDrawerDefaults()
		ctx := s.activeDrawerContext()
		shortLabels, _ := s.drawerTabsForContext(ctx)
		if s.RightTab == 2 {
			s.RightTab = 0
			s.drawerLinksToggled = true
			s.drawerLinksExpanded = true
		}

		drawerCol := ui.Column().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Background(func() style.Color {
				if c.Vibrancy().Get() {
					return style.Transparent
				}
				return tok.Surface
			}),
		)
		drawerCol.Children(func() {
			if s.PeekMobileLayout() && s.RightTab != 3 && s.RightTab != RightTabInspector && s.RightTab != RightTabPlugin && s.RightTab != RightTabCalendar && len(shortLabels) > 1 {
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12))).Children(func() {
					tabSig := s.intSignal(fmt.Sprintf("rd-tab-ctx-%d", ctx), s.RightTab, nil)
					opts := make([]craft.SharedPillOption[int], len(shortLabels))
					for idx, lbl := range shortLabels {
						opts[idx] = craft.SharedPillOption[int]{Value: idx, Label: lbl}
					}
					shellSharedPill(tok, tabSig, opts, craft.SharedPillOptions{
						MatchKey:  fmt.Sprintf("rd-tab-pill-%d", ctx),
						FillWidth: true,
						Compact:   true,
						Label:     "右侧面板",
					}, func(v int) {
						if v != s.RightTab {
							s.RightTab = v
							s.Invalidate()
						}
					})
				})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
			}
			s.rightDrawerBodyOnly(tok)
		})
	})
}

func (s *Shell) rightDrawerBodyOnly(tok theme.Tokens) {
	s.ensureRightDrawerDefaults()
	if s.RightTab == RightTabCalendar {
		s.renderRightCalendarBody(tok)
		return
	}
	if s.RightTab == RightTabPlugin {
		s.renderPluginSidebarBody(tok)
		return
	}
	if s.RightTab == 3 {
		ui.Column().Key("rd-body-nous").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), theme.LiquidDrawerTransition()).Children(func() {
			s.renderDockedAsterNousBody()
		})
		return
	}
	if s.RightTab == RightTabInspector {
		ui.Box().Key("rd-body-inspector").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), theme.LiquidDrawerTransition()).Children(func() {
			ui.ScrollView().Key("rd-inspector-scroll").Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing12))).Children(func() {
					s.renderDrawerInspector(tok)
				})
			})
			theme.ApplyScrollEdgeGlass(
				ui.Box().IgnoreInput(true).Style(
					style.Position(style.Absolute),
					style.Top(0), style.Left(0), style.Right(0),
					style.Height(float32(tok.Spacing16)),
				),
				tok, theme.ScrollEdgeTopSoft,
			)
		})
		return
	}
	ctx := s.activeDrawerContext()
	activeTab := s.RightTab
	if activeTab != 1 && activeTab != 2 {
		activeTab = 0
	}
	ui.Box().Key(fmt.Sprintf("rd-body-ctx-%d-tab-%d", ctx, activeTab)).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), theme.LiquidDrawerTransition()).Children(func() {
		ui.ScrollView().Key("rd-body-scroll").Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing8))).Children(func() {
				if activeTab == 1 {
					s.renderDrawerTimerAndCalc(tok)
					return
				}
				switch ctx {
				case drawerCtxCalendar:
					s.renderDrawerCalendarSummary(tok)
				case drawerCtxPantry:
					s.renderDrawerPantrySummary(tok)
				default:
					s.renderDrawerDocGuide(tok, activeTab == 2)
				}
			})
		})
		theme.ApplyScrollEdgeGlass(
			ui.Box().IgnoreInput(true).Style(
				style.Position(style.Absolute),
				style.Top(0), style.Left(0), style.Right(0),
				style.Height(float32(tok.Spacing16)),
			),
			tok, theme.ScrollEdgeTopSoft,
		)
	})
}

func (s *Shell) nousOrbState() agent.OrbState {
	_ = s.ensureNousStoreGenSig().Get()
	drawerOpen := (s.RightOpen && s.RightTab == 3) || s.ensureNousOpen().Get()
	if tab := s.ActiveTab(); tab != nil && tab.Kind == TabChat {
		drawerOpen = true
	}
	if s.nousMgr != nil {
		if s.nousMgr.AggregateState != nil {
			_ = s.nousMgr.AggregateState.Get()
		}
		if s.nousMgr.Version != nil {
			_ = s.nousMgr.Version.Get()
		}
		return s.nousMgr.OrbState(drawerOpen)
	}
	store := s.ensureNousStoreRef()
	if store.Streaming.Get() {
		return agent.OrbThinking
	}
	for _, t := range store.Turns.Get() {
		if t != nil && t.Approval.Get() != nil {
			return agent.OrbApproval
		}
	}
	if drawerOpen {
		return agent.OrbOpen
	}
	return agent.OrbIdle
}

// renderDesktopRightRail renders a slim 36px vertical tool rail on the far right
// edge of the desktop workbench, below the unified Row 1 titlebar.
func (s *Shell) renderDesktopRightRail(tok theme.Tokens) {
	s.ensureRightDrawerDefaults()
	ctx := s.activeDrawerContext()
	specs := s.drawerTabSpecsForContext(ctx)
	railW := float32(tok.Spacing32) + float32(tok.Spacing4)
	btnDim := float32(tok.Spacing24) + float32(tok.Spacing4)

	ui.Row().Style(
		style.Width(railW),
		style.Height(style.Fill),
		style.Background(tok.RailBackground),
		style.NoShrink(true),
	).Children(func() {
		ui.Column().Style(
			style.Grow(1),
			style.Height(style.Fill),
			style.Padding(float32(tok.Spacing8), float32(tok.Spacing4)),
			style.Gap(float32(tok.Spacing8)),
			style.Align(style.Center),
		).Children(func() {
			for idx, sp := range specs {
				idx, sp := idx, sp
				active := s.RightOpen && s.RightTab == idx
				bg := style.Transparent
				fg := tok.TextMuted
				var borderW float32
				borderCol := style.Transparent
				if active {
					bg = tok.Surface
					borderW = 1
					borderCol = tok.BorderSubtle
					fg = tok.Text
				}
				btn := ui.ButtonBase().Key(fmt.Sprintf("right-rail-%d-%d", ctx, idx)).
					Style(
						style.Width(btnDim),
						style.Height(btnDim),
						style.Radius(float32(tok.ControlRadius)),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Background(bg),
						style.BorderWidth(borderW),
						style.BorderColor(borderCol),
						style.Cursor(style.CursorPointer),
						style.When(!active, style.Hover(style.Background(tok.GhostHover))),
						theme.LiquidSurfaceTransition(),
					).Label(sp.title)
				components.Tooltip(btn, sp.title)
				btn.Children(func() {
					kit.IconBox(tok, sp.icon, fg)
				})
				btn.OnClick(func() {
					if s.RightOpen && s.RightTab == idx {
						s.RightOpen = false
					} else {
						s.RightOpen = true
						s.RightTab = idx
						s.autoCollapseOppositeForNarrowDesktop(true)
					}
					s.Invalidate()
				})
			}

			// Permanent live Right-Sidebar Calendar button (default Day View, syncs live while writing)
			calActive := s.RightOpen && s.RightTab == RightTabCalendar
			calBg := style.Transparent
			calFg := tok.TextMuted
			var calBorderW float32
			calBorderCol := style.Transparent
			if calActive {
				calBg = tok.Surface
				calBorderW = 1
				calBorderCol = tok.BorderSubtle
				calFg = tok.Accent
			}
			calBtn := ui.ButtonBase().Key("right-rail-calendar").
				Style(
					style.Width(btnDim),
					style.Height(btnDim),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Background(calBg),
					style.BorderWidth(calBorderW),
					style.BorderColor(calBorderCol),
					style.Cursor(style.CursorPointer),
					style.When(!calActive, style.Hover(style.Background(tok.GhostHover))),
					theme.LiquidSurfaceTransition(),
				).Label("实时日程")
			components.Tooltip(calBtn, "实时日程（边写边同步 · 日/周/月）")
			calBtn.Children(func() {
				kit.IconBox(tok, lucide.CalendarClock(), calFg)
			})
			calBtn.OnClick(func() {
				if s.RightOpen && s.RightTab == RightTabCalendar {
					s.RightOpen = false
					s.Invalidate()
				} else {
					s.OpenRightCalendarDrawer()
				}
			})

			ui.Box().Style(style.Width(float32(tok.Spacing20)), style.Height(1), style.Background(tok.BorderSubtle))

			inspActive := s.RightOpen && s.RightTab == RightTabInspector
			inspBg := style.Transparent
			inspFg := tok.TextMuted
			var inspBorderW float32
			inspBorderCol := style.Transparent
			if inspActive {
				inspBg = tok.Surface
				inspBorderW = 1
				inspBorderCol = tok.BorderSubtle
				inspFg = tok.Text
			}
			inspBtn := ui.ButtonBase().Key("right-rail-inspector").
				Style(
					style.Width(btnDim),
					style.Height(btnDim),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Background(inspBg),
					style.BorderWidth(inspBorderW),
					style.BorderColor(inspBorderCol),
					style.Cursor(style.CursorPointer),
					style.When(!inspActive, style.Hover(style.Background(tok.GhostHover))),
				).Label("模块详情")
			components.Tooltip(inspBtn, "模块详情")
			inspBtn.Children(func() {
				kit.IconBox(tok, lucide.SlidersHorizontal(), inspFg)
			})
			inspBtn.OnClick(func() {
				if s.RightOpen && s.RightTab == RightTabInspector {
					s.RightOpen = false
				} else {
					s.RightOpen = true
					s.RightTab = RightTabInspector
					s.autoCollapseOppositeForNarrowDesktop(true)
				}
				s.Invalidate()
			})

			nousActive := s.RightOpen && s.RightTab == 3
			nousBg := style.Transparent
			var nousBorderW float32
			nousBorderCol := style.Transparent
			if nousActive {
				nousBg = tok.Surface
				nousBorderW = 1
				nousBorderCol = tok.BorderSubtle
			}
			nousBtn := ui.ButtonBase().Key("right-rail-asternous").
				Style(
					style.Width(btnDim),
					style.Height(btnDim),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Background(nousBg),
					style.BorderWidth(nousBorderW),
					style.BorderColor(nousBorderCol),
					style.Cursor(style.CursorPointer),
					style.When(!nousActive, style.Hover(style.Background(tok.GhostHover))),
				).Label("AsterNous AI")
			components.Tooltip(nousBtn, "AsterNous AI")
			nousBtn.Children(func() {
				ui.DynamicOn(s.nousOrbState, func(orbState agent.OrbState) {
					agent.AsterOrb(tok.Tokens, agent.OrbOptions{
						Size:   float32(tok.Spacing24),
						State:  orbState,
						Static: s.nousStaticOrb,
					})
				})
			})
			nousBtn.OnClick(func() {
				if s.RightOpen && s.RightTab == 3 {
					s.RightOpen = false
				} else {
					s.RightOpen = true
					s.RightTab = 3
					s.ensureNousOpen().Set(false)
					s.markActiveNousSessionRead()
					s.autoCollapseOppositeForNarrowDesktop(true)
				}
				s.Invalidate()
			})

			// Enabled plugin sidebar rail icons (strictly 0 extra buttons when all plugins are dormant).
			revSig := s.ensurePluginRevSig()
			ui.Dynamic(func() {
				_ = revSig.Get()
				if s.PluginRegistry == nil {
					return
				}
				pluginSidebars := s.PluginRegistry.EnabledSidebarProviders()
				if len(pluginSidebars) == 0 {
					return
				}
				ui.Box().Style(style.Width(float32(tok.Spacing20)), style.Height(1), style.Background(tok.BorderSubtle))
				for _, ent := range pluginSidebars {
					ent := ent
					pActive := s.RightOpen && s.RightTab == RightTabPlugin && s.ActiveRightPluginID == ent.ID
					pBg := style.Transparent
					pFg := tok.TextMuted
					var pBorderW float32
					pBorderCol := style.Transparent
					if pActive {
						pBg = tok.Surface
						pBorderW = 1
						pBorderCol = tok.BorderSubtle
						pFg = tok.Text
					}
					ico := ent.Provider.SidebarIcon()
					if ico == nil {
						ico = lucide.Puzzle()
					}
					title := firstNonEmptyStr(ent.Provider.SidebarTitle(), ent.Manifest.Name)
					pBtn := ui.ButtonBase().Key("right-rail-plugin-"+ent.ID).
						Style(
							style.Width(btnDim),
							style.Height(btnDim),
							style.Radius(float32(tok.ControlRadius)),
							style.Align(style.Center),
							style.Justify(style.Center),
							style.Background(pBg),
							style.BorderWidth(pBorderW),
							style.BorderColor(pBorderCol),
							style.Cursor(style.CursorPointer),
							style.When(!pActive, style.Hover(style.Background(tok.GhostHover))),
							theme.LiquidSurfaceTransition(),
						).Label(title)
					components.Tooltip(pBtn, title)
					pBtn.Children(func() {
						kit.IconBox(tok, ico, pFg)
					})
					pBtn.OnClick(func() {
						if s.RightOpen && s.RightTab == RightTabPlugin && s.ActiveRightPluginID == ent.ID {
							s.RightOpen = false
						} else {
							s.RightOpen = true
							s.RightTab = RightTabPlugin
							s.ActiveRightPluginID = ent.ID
							s.ensureNousOpen().Set(false)
							s.autoCollapseOppositeForNarrowDesktop(true)
						}
						s.Invalidate()
					})
				}
			})
			_ = nousui.RenderChat // ensure package usage stays linked if needed
		})
	})
}

// UI-14: Calendar-specific context panel inside the right companion drawer.
func (s *Shell) renderDrawerCalendarSummary(tok theme.Tokens) {
	selDate := s.ensureSelectedDate()
	todayYMD := s.resolvedToday().Format("2006-01-02")

	var dayExps []ExperimentItem
	var upcoming []ExperimentItem
	var draftCnt, readyCnt, activeCnt, doneCnt int
	for _, exp := range s.Experiments {
		switch exp.Stage {
		case StageReady:
			readyCnt++
		case StageInProgress:
			activeCnt++
		case StageCompleted:
			doneCnt++
		default:
			draftCnt++
		}
		if exp.Date == selDate {
			dayExps = append(dayExps, exp)
		}
		if exp.Date >= todayYMD {
			upcoming = append(upcoming, exp)
		}
	}
	sort.Slice(upcoming, func(i, j int) bool {
		if upcoming[i].Date != upcoming[j].Date {
			return upcoming[i].Date < upcoming[j].Date
		}
		return upcoming[i].Title < upcoming[j].Title
	})

	// Stage overview (flat hairline section)
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0, float32(tok.Spacing12), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("实验排期统计").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			ui.Spacer()
			ui.Textf("%d", len(s.Experiments)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			renderDrawerStatTile(tok, "进行中", fmt.Sprintf("%d", activeCnt), tok.Accent)
			renderDrawerStatTile(tok, "待执行", fmt.Sprintf("%d", readyCnt+draftCnt), tok.TextMuted)
			renderDrawerStatTile(tok, "已完成", fmt.Sprintf("%d", doneCnt), tok.Success)
		})
	})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

	// Selected date agenda (flat hairline section)
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("选中日期 · "+selDate).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
			ui.Spacer()
			if s.OnCreateForDate != nil || s.OnCreate != nil {
				components.Button("+ 新建", components.ButtonGhost).OnClick(func() {
					s.triggerCreateForDate(selDate)
					s.Invalidate()
				})
			}
		})
		if len(dayExps) == 0 {
			ui.Text("暂无排期").
				Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		} else {
			for _, exp := range dayExps {
				exp := exp
				btn := ui.ButtonBase().Key("rd-cal-day-"+exp.ID).Style(
					style.Width(style.Fill), style.Justify(style.Start),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(style.Transparent),
					style.Hover(style.Background(tok.GhostHover)),
				).Label(exp.Title)
				btn.Children(func() {
					ui.Text(exp.Title).Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
				})
				btn.OnClick(func() {
					s.openExperiment(exp)
					s.Invalidate()
				})
			}
		}
	})

	// Upcoming schedule list
	if len(upcoming) > 0 {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("近期排期").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted))
			limit := len(upcoming)
			if limit > 6 {
				limit = 6
			}
			for _, exp := range upcoming[:limit] {
				exp := exp
				row := ui.ButtonBase().Key("rd-cal-up-"+exp.ID).Style(
					style.Width(style.Fill), style.Justify(style.Start),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(style.Transparent),
					style.Hover(style.Background(tok.GhostHover)),
				).Label(exp.Title)
				row.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						dateShort := exp.Date
						if len(dateShort) >= 5 {
							dateShort = dateShort[5:]
						}
						ui.Text(dateShort).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.NoShrink(true))
						ui.Text(exp.Title).Style(
							style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text),
							style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0),
						)
					})
				})
				row.OnClick(func() {
					s.openExperiment(exp)
					s.Invalidate()
				})
			}
		})
	}

	// Upcoming 7-day Reagent & Vivarium schedule alerts & harvests
	upSum := schedule.SummarizeUpcoming(s.CalendarEvents, todayYMD, 7)
	if len(upSum.NextEvents) > 0 {
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), 0), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("未来 7 天试剂与动物节点").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				ui.Textf("%d", len(upSum.NextEvents)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
			})
			for i, ev := range upSum.NextEvents {
				ev := ev
				row := ui.ButtonBase().Key(fmt.Sprintf("rd-dom-%d-%s", i, ev.ID)).Style(
					style.Width(style.Fill), style.Justify(style.Start),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(style.Transparent),
					style.Hover(style.Background(tok.GhostHover)),
				).Label(ev.Title)
				row.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						dtCol := tok.Accent
						if ev.Severity == schedule.SeverityDanger {
							dtCol = tok.Danger
						} else if ev.Severity == schedule.SeverityWarning {
							dtCol = tok.Warning
						}
						ui.Text(ev.DateYMD).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(dtCol), style.NoShrink(true))
						ui.Text(ev.Title).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
					})
				})
				row.OnClick(func() {
					if s.OnOpenScheduleEvent != nil {
						s.OnOpenScheduleEvent(ev)
						s.Invalidate()
					}
				})
			}
		})
	}
}

// UI-14: Pantry-specific context panel inside the right companion drawer.
// Uses unified reagent.EvaluateHealth flags so multi-dimensional alerts (e.g.
// near-expiry + low-stock) never get dropped by a mutually exclusive switch.
func (s *Shell) renderDrawerPantrySummary(tok theme.Tokens) {
	today := s.resolvedToday()
	var exhaustedItems []QuickPantryItem
	var lowItems []QuickPantryItem
	var expItems []QuickPantryItem
	var lowCnt, expCnt, exhaustedCnt, okCnt int
	for _, it := range s.PantryItems {
		h := it.HealthFlags(today)
		if !h.Depleted && !h.Expired && !h.ExpiringSoon && !h.LowStock {
			okCnt++
			continue
		}
		if h.Depleted {
			exhaustedCnt++
		}
		if h.Expired || h.ExpiringSoon {
			expCnt++
		}
		if h.LowStock {
			lowCnt++
		}
		// Deduplicate visual rows by primary severity while preserving secondary tags.
		switch h.PrimaryStatus {
		case "exhausted":
			exhaustedItems = append(exhaustedItems, it)
		case "expired", "near_expiry":
			expItems = append(expItems, it)
		case "low":
			lowItems = append(lowItems, it)
		}
	}

	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0, float32(tok.Spacing12), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("试剂耗材健康度").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			ui.Spacer()
			ui.Textf("%d", len(s.PantryItems)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			renderDrawerStatTile(tok, "充足", fmt.Sprintf("%d", okCnt), tok.Success)
			renderDrawerStatTile(tok, "偏低", fmt.Sprintf("%d", lowCnt), tok.Warning)
			renderDrawerStatTile(tok, "已耗尽", fmt.Sprintf("%d", exhaustedCnt), tok.Danger)
			renderDrawerStatTile(tok, "效期预警", fmt.Sprintf("%d", expCnt), tok.Danger)
		})
	})
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

	if s.RenderPantryInspector != nil {
		s.RenderPantryInspector(tok)
	}

	if len(exhaustedItems) == 0 && len(lowItems) == 0 && len(expItems) == 0 {
		ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), 0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(tok.Success), style.NoShrink(true))
			ui.Text("库存充足").
				Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
		})
		return
	}

	if len(exhaustedItems) > 0 {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("已耗尽待补货").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Danger))
			for i, it := range exhaustedItems {
				if i > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				s.renderDrawerPantryAlertRow(tok, fmt.Sprintf("rd-pexh-%d", i), it, tok.Danger)
			}
		})
	}
	if len(expItems) > 0 {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("效期预警").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Danger))
			for i, it := range expItems {
				if i > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				s.renderDrawerPantryAlertRow(tok, fmt.Sprintf("rd-pexp-%d", i), it, tok.Danger)
			}
		})
	}
	if len(lowItems) > 0 {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("低库存补货清单").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Warning))
			for i, it := range lowItems {
				if i > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				s.renderDrawerPantryAlertRow(tok, fmt.Sprintf("rd-plow-%d", i), it, tok.Warning)
			}
		})
	}
}

func renderDrawerStatTile(tok theme.Tokens, label, val string, accent style.Color) {
	ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Align(style.Center), style.Gap(2)).Children(func() {
		ui.Text(val).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(accent), style.FontFeatures("tnum"), style.SingleLine(true)).ContentTransition(theme.NumericRoll(false))
		ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
	})
}

func drawerPantryHealthTags(h reagent.HealthFlags) string {
	var parts []string
	if h.Depleted {
		return "已耗尽"
	}
	if h.Expired {
		parts = append(parts, "已过期")
	} else if h.ExpiringSoon {
		parts = append(parts, "临期")
	}
	if h.LowStock {
		parts = append(parts, "偏低")
	}
	return strings.Join(parts, " · ")
}

func (s *Shell) renderDrawerPantryAlertRow(tok theme.Tokens, key string, it QuickPantryItem, tone style.Color) {
	tag := drawerPantryHealthTags(it.HealthFlags(s.resolvedToday()))
	row := ui.Row().Key(key).Label(it.Name).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Align(style.Center), style.Gap(float32(tok.Spacing8)))
	row.Children(func() {
		ui.Box().Style(style.Width(6), style.Height(6), style.Radius(float32(tok.PillRadius)), style.Background(tone), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text(it.Name).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
				if tag != "" {
					ui.Text(tag).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tone), style.SingleLine(true), style.NoShrink(true))
				}
			})
			meta := firstNonEmptyStr(it.Location, it.LotNumber)
			if it.ExpiresOn != "" {
				if meta != "" {
					meta += " · 效期 " + it.ExpiresOn
				} else {
					meta = "效期 " + it.ExpiresOn
				}
			}
			if meta != "" {
				ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			}
		})
	})
	if it.ID != "" && (s.OnLocatePantry != nil || s.OnDeductPantryItem != nil) {
		kit.ContextMenu(row, tok, func(m *kit.Menu) {
			if s.OnLocatePantry != nil {
				m.Item("去储藏室定位").OnClick(func() {
					s.OnLocatePantry(it.ID)
					s.Invalidate()
				})
			}
			if s.OnDeductPantryItem != nil {
				m.Item("领用 1 份").OnClick(func() {
					s.OnDeductPantryItem(it.ID)
					s.Invalidate()
				})
			}
		})
	}
}

func (s *Shell) docLinksItemCount() int {
	return len(s.CurrentRelatedDocs) + len(s.CurrentBacklinks)
}

func (s *Shell) reagentAnomalySummary(tok theme.Tokens) (string, style.Color) {
	today := s.resolvedToday()
	var expiredCnt, exhaustedCnt, nearCnt, lowCnt int
	for _, rg := range s.CurrentMatchedReagents {
		h := (QuickPantryItem{
			ID:        rg.ID,
			Name:      rg.Name,
			Location:  rg.Location,
			Status:    rg.Status,
			ExpiresOn: rg.ExpiresOn,
		}).HealthFlags(today)
		if h.Expired {
			expiredCnt++
		}
		if h.Depleted {
			exhaustedCnt++
		}
		if h.ExpiringSoon {
			nearCnt++
		}
		if h.LowStock {
			lowCnt++
		}
	}
	var parts []string
	if expiredCnt > 0 {
		parts = append(parts, fmt.Sprintf("%d 项过期", expiredCnt))
	}
	if exhaustedCnt > 0 {
		parts = append(parts, fmt.Sprintf("%d 项用尽", exhaustedCnt))
	}
	if nearCnt > 0 {
		parts = append(parts, fmt.Sprintf("%d 项临期", nearCnt))
	}
	if lowCnt > 0 {
		parts = append(parts, fmt.Sprintf("%d 项偏低", lowCnt))
	}
	if len(parts) == 0 {
		return "", tok.TextMuted
	}
	col := tok.WarningText
	if expiredCnt > 0 || exhaustedCnt > 0 {
		col = tok.Danger.Alpha(0.85)
	}
	return "· " + strings.Join(parts, " · "), col
}

func (s *Shell) renderDrawerCollapsibleSection(tok theme.Tokens, key, title string, badgeCount int, expanded bool, onToggle func(), body func()) {
	hdr := ui.ButtonBase().Key(key).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)),
		style.Radius(float32(tok.ControlRadius)),
		style.Justify(style.Start),
		style.Hover(style.Background(tok.GhostHover)),
	).Label(title)
	hdr.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			chev := lucide.ChevronRight()
			if expanded {
				chev = lucide.ChevronDown()
			}
			ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
			ui.Text(title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true))
			ui.Spacer()
			if badgeCount > 0 {
				components.Badge(fmt.Sprintf("%d", badgeCount))
			}
		})
	})
	hdr.OnClick(onToggle)
	if expanded {
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(body)
	}
}

func cleanOutlineTitle(raw string) string {
	return strings.TrimSpace(strings.ReplaceAll(raw, "`", ""))
}

func (s *Shell) renderDrawerAssetSummary(tok theme.Tokens, tab *WorkspaceTab) {
	if tab == nil {
		return
	}
	relPath := normalizeTabRelPath(tab.FilePath)
	fileName := filepath.Base(relPath)
	if fileName == "" || fileName == "." {
		fileName = tab.Title
	}
	meta := s.previewStatusMetaForPath(relPath)
	extBadge := strings.ToUpper(strings.TrimPrefix(filepath.Ext(fileName), "."))
	if extBadge == "" {
		extBadge = "文件"
	}
	ui.Column().Key("rd-sec-asset-summary").Style(
		style.Width(style.Fill),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("文件概览").Style(
				style.FontSize(float32(tok.TextData)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.SingleLine(true),
			)
			ui.Spacer()
			components.Badge(extBadge)
		})
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing8)),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Elevated),
			style.BorderWidth(1),
			style.BorderColor(tok.BorderSubtle),
			style.Gap(float32(tok.Spacing4)),
		).Children(func() {
			ui.Text(fileName).Style(
				style.FontSize(float32(tok.TextData)),
				style.FontWeight(style.Medium),
				style.TextColor(tok.Text),
				style.SingleLine(true),
				style.Ellipsis("…"),
			).TooltipTruncated()
			if meta != "" {
				ui.Text(meta).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
					style.Ellipsis("…"),
				)
			}
			if relPath != "" && relPath != fileName {
				ui.Text(relPath).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.SingleLine(true),
					style.Ellipsis("…"),
				).TooltipTruncated()
			}
		})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing4))).Children(func() {
			components.Button("用系统软件打开", components.ButtonGhost).Key("rd-asset-open-sys").OnClick(func() {
				s.triggerOpenSystemFile(relPath)
			})
			components.Button("发给 AsterNous 分析", components.ButtonGhost).Key("rd-asset-send-nous").OnClick(func() {
				s.triggerSendFileToNous(relPath)
			})
		})
	})
}

func (s *Shell) renderDrawerDocGuide(tok theme.Tokens, forceExpandLinks bool) {
	if tab := s.ActiveTab(); tab != nil && tab.Kind == TabFile && IsPreviewableAssetPath(tab.FilePath) {
		s.renderDrawerAssetSummary(tok, tab)
		linksCount := s.docLinksItemCount()
		if linksCount == 0 {
			return
		}
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		linksOpen := true
		if s.drawerLinksToggled && !forceExpandLinks {
			linksOpen = s.drawerLinksExpanded
		}
		s.renderDrawerCollapsibleSection(tok, "rd-sec-links", "关联", linksCount, linksOpen, func() {
			s.drawerLinksToggled = true
			s.drawerLinksExpanded = !linksOpen
			s.Invalidate()
		}, func() {
			s.renderDrawerLinksAndDiagnostics(tok)
		})
		return
	}

	outlineOpen := !s.drawerOutlineCollapsed
	outlineBadgeCount := len(s.OutlineSteps)
	if s.OutlineOnlySteps {
		outlineBadgeCount = 0
		for _, it := range s.OutlineSteps {
			if it.IsStep {
				outlineBadgeCount++
			}
		}
	}
	s.renderDrawerCollapsibleSection(tok, "rd-sec-outline", "步骤大纲", outlineBadgeCount, outlineOpen, func() {
		s.drawerOutlineCollapsed = !s.drawerOutlineCollapsed
		s.Invalidate()
	}, func() {
		s.renderDrawerOutline(tok)
		if s.RenderOutlineFooter != nil {
			if summary, col := s.reagentAnomalySummary(tok); summary != "" {
				const materialsDividerH float32 = 1
				topOffset := float32(tok.Spacing8) + materialsDividerH + float32(tok.Spacing4)
				ui.Box().Style(style.Width(style.Fill), style.Overflow(style.Clip)).Children(func() {
					s.RenderOutlineFooter(tok)
					ui.Box().IgnoreInput(true).Style(
						style.Position(style.Absolute),
						style.Top(topOffset),
						style.Right(0),
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					).Children(func() {
						ui.Text(summary).Key("rd-materials-anomaly").Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(col),
							style.FontFeatures("tnum"),
							style.SingleLine(true),
						)
					})
				})
			} else {
				s.RenderOutlineFooter(tok)
			}
		}
	})

	linksCount := s.docLinksItemCount()
	if linksCount == 0 {
		return
	}

	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

	linksOpen := true
	if s.drawerLinksToggled && !forceExpandLinks {
		linksOpen = s.drawerLinksExpanded
	}
	s.renderDrawerCollapsibleSection(tok, "rd-sec-links", "关联", linksCount, linksOpen, func() {
		s.drawerLinksToggled = true
		s.drawerLinksExpanded = !linksOpen
		s.Invalidate()
	}, func() {
		s.renderDrawerLinksAndDiagnostics(tok)
	})
}

func (s *Shell) renderDrawerOutline(tok theme.Tokens) {
	if len(s.OutlineSteps) == 0 {
		ui.Box().Key("rd-outline-empty").Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing24), float32(tok.Spacing8)),
			style.Align(style.Center),
			style.Justify(style.Center),
		).Children(func() {
			ui.Text("暂无步骤").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		})
		return
	}
	// Compact segmented filter: [ 全部 | 仅步骤 ] (count lives solely in the section header badge)
	hasSteps := false
	hasHeadings := false
	for _, it := range s.OutlineSteps {
		if it.IsStep {
			hasSteps = true
		} else {
			hasHeadings = true
		}
	}
	if hasSteps && hasHeadings {
		ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, float32(tok.Spacing8), 0), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			olMode := 0
			if s.OutlineOnlySteps {
				olMode = 1
			}
			olSig := s.intSignal("rd-outline-filter", olMode, nil)
			renderDrawerLiquidLensPill(tok, olSig, []craft.SharedPillOption[int]{
				{Value: 0, Label: "全部"},
				{Value: 1, Label: "仅步骤"},
			}, "drawer-outline-lens", "大纲筛选", false, func(v int) {
				next := v == 1
				if next != s.OutlineOnlySteps {
					s.OutlineOnlySteps = next
					s.Invalidate()
				}
			})
		})
	}

	visible := make([]OutlineItem, 0, len(s.OutlineSteps))
	for _, item := range s.OutlineSteps {
		if s.OutlineOnlySteps && !item.IsStep {
			continue
		}
		visible = append(visible, item)
	}

	// Resolve live step completion state so Design & Run modes both reflect completed steps
	// with filled done checkmarks (geo.StatusDone) matching Home.
	activeDocCompleted := false
	dayStepStatusByID := map[string]string{}
	if tab := s.ActiveTab(); tab != nil && tab.Kind == TabFile && tab.FilePath != "" {
		normTab := strings.Trim(strings.ReplaceAll(strings.TrimSpace(tab.FilePath), "\\", "/"), "/")
		for _, exp := range s.Experiments {
			if exp.IsDerivedStep {
				continue
			}
			if strings.Trim(strings.ReplaceAll(strings.TrimSpace(exp.FilePath), "\\", "/"), "/") == normTab {
				if exp.Stage == StageCompleted {
					activeDocCompleted = true
				}
				for _, st := range exp.DaySteps {
					if st.StepID != "" {
						dayStepStatusByID[st.StepID] = strings.ToLower(strings.TrimSpace(st.Status))
					}
				}
				break
			}
		}
	}
	outlineChecksByID := map[string][2]int{}
	if s.NousDocSource != nil {
		if src := s.NousDocSource(); strings.TrimSpace(src) != "" {
			for _, on := range asterdoc.CachedParseDocumentOutline(src, nil) {
				if on != nil && on.IsStep && on.ID != "" {
					outlineChecksByID[on.ID] = [2]int{on.ChecksDone, on.ChecksTotal}
				}
			}
		}
	}

	for idx, item := range visible {
		item := item
		cleanTitle := cleanOutlineTitle(item.Title)
		isFirst := idx == 0
		isLast := idx == len(visible)-1
		depth := item.Depth
		if s.OutlineOnlySteps {
			depth = item.StepDepth
		}
		fg := tok.TextMuted
		if item.Active {
			fg = tok.Accent
		} else if !item.IsStep && depth == 0 {
			fg = tok.Text
		} else if item.IsStep && item.StepDepth == 0 {
			fg = tok.Text
		}
		leftPad := float32(tok.Spacing8) + float32(min(depth, 4))*float32(tok.Spacing12)
		bg := style.Transparent
		if item.Active {
			bg = tok.AccentSoftBg
		}
		btn := ui.ButtonBase().Key("rd-step-"+item.ID).Style(
			style.Width(style.Fill), style.Justify(style.Start),
			style.Padding(float32(tok.Spacing4), float32(tok.Spacing8), float32(tok.Spacing4), leftPad),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(bg),
			style.When(!item.Active, style.Hover(style.Background(tok.GhostHover))),
			ui.Animate(&ui.Transition{Animation: theme.MotionMicroFade}),
		).Label("跳至 " + cleanTitle)
		theme.ApplyTactilePress(btn)
		stepDone := false
		stepChecks := outlineChecksByID[item.ID]
		if item.IsStep {
			if st := dayStepStatusByID[item.ID]; st == "done" || st == "completed" {
				stepDone = true
			} else if stepChecks[1] > 0 && stepChecks[0] >= stepChecks[1] {
				stepDone = true
			} else if activeDocCompleted && stepChecks[1] == 0 {
				stepDone = true
			}
		}
		btn.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// Vertical hairline step rail aligned behind each status glyph
				ui.Box().Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.RowHeight)), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					ui.Box().IgnoreInput(true).Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Left(0), style.Right(0)).Draw(func(p *ui.Painter, r ui.Rect) {
						cx := r.X + r.W/2
						cy := r.Y + r.H/2
						if !isFirst {
							p.Line(cx, r.Y-4, cx, cy-8, 1, tok.HairlineDivider)
						}
						if !isLast {
							p.Line(cx, cy+8, cx, r.Y+r.H+4, 1, tok.HairlineDivider)
						}
					})
					renderOutlineItemGlyph(tok, item, stepDone, stepChecks[0], stepChecks[1])
				})
				if item.IsStep && item.Number != "" {
					numCol := tok.TextMuted
					if item.Active {
						numCol = tok.Accent
					}
					ui.Text(item.Number).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(numCol), style.FontFeatures("tnum"), style.NoShrink(true))
				}
				attrs := []style.Attr{
					style.FontSize(float32(tok.TextData)), style.TextColor(fg),
					style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0),
				}
				if !item.IsStep && depth == 0 {
					attrs = append(attrs, style.FontWeight(style.Semibold))
				}
				ui.Text(cleanTitle).Style(attrs...)
				if item.Meta != "" && item.Meta != "✓" {
					ui.Text(item.Meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.NoShrink(true)).ContentTransition(theme.NumericRoll(false))
				}
			})
		})
		btn.OnClick(func() {
			if s.OnSelectOutlineStep != nil {
				s.OnSelectOutlineStep(item.ID)
				s.Invalidate()
			}
		})
	}
}

func renderOutlineItemGlyph(tok theme.Tokens, item OutlineItem, stepDone bool, checksDone, checksTotal int) {
	meta := strings.TrimSpace(item.Meta)
	if meta == "✓" || strings.EqualFold(meta, "done") || strings.EqualFold(meta, "completed") || meta == "已完成" {
		geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(13), geo.WithStatusLabel("已完成"))
		return
	}
	if meta == "计时中" {
		geo.ProgressRing(tok.Tokens, 0.65,
			geo.WithProgressStyle(geo.StyleRing),
			geo.WithProgressSize(13),
			geo.WithProgressLabel("计时中"),
		)
		return
	}
	if doneS, totalS, ok := strings.Cut(meta, "/"); ok {
		done, errD := strconv.Atoi(strings.TrimSpace(doneS))
		total, errT := strconv.Atoi(strings.TrimSpace(totalS))
		if errD == nil && errT == nil && total > 0 {
			if done >= total {
				geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(13), geo.WithStatusLabel("已完成"))
				return
			}
			if done > 0 {
				geo.ProgressRing(tok.Tokens, float32(done)/float32(total),
					geo.WithProgressStyle(geo.StylePie),
					geo.WithProgressSize(13),
					geo.WithProgressLabel(meta),
				)
				return
			}
		}
	}
	if stepDone {
		geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(13), geo.WithStatusLabel("已完成"))
		return
	}
	if checksTotal > 0 && checksDone > 0 {
		geo.ProgressRing(tok.Tokens, float32(checksDone)/float32(checksTotal),
			geo.WithProgressStyle(geo.StylePie),
			geo.WithProgressSize(13),
			geo.WithProgressLabel(fmt.Sprintf("%d/%d", checksDone, checksTotal)),
		)
		return
	}
	if item.Active {
		geo.ProgressRing(tok.Tokens, 0.55,
			geo.WithProgressStyle(geo.StylePie),
			geo.WithProgressSize(13),
			geo.WithProgressLabel("当前步骤"),
		)
		return
	}
	geo.StatusGlyph(tok.Tokens, geo.StatusPlanned, geo.WithStatusSize(13), geo.WithStatusLabel("待执行"))
}

func (s *Shell) renderDrawerTimerAndCalc(tok theme.Tokens) {
	// Top: Quick calculator (C1V1 dilution / Molar weighing toggle)
	s.renderDrawerQuickCalc(tok)

	// Bottom: Always-visible lightweight standalone countdown timer
	ui.Divider()
	s.renderDrawerBenchTimer(tok)

	if len(s.VaultTimers) > 0 {
		ui.Divider()
		ui.Text("全部计时器").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
		now := time.Now()
		for _, vt := range s.VaultTimers {
			vt := vt
			ui.Row().Key("rd-vt-"+vt.RelPath+"-"+vt.TimerID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(.25)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.Timer()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(fmt.Sprintf("%s · %s", firstNonEmptyStr(vt.DocTitle, vt.RelPath), vt.Title)).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
					ui.Text(formatVaultTimerClock(vt, now)).
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum")).
						ContentTransition(theme.NumericRoll(vt.Mode == "countdown"))
				})
				components.Button("打开", components.ButtonGhost).OnClick(func() {
					if s.OnOpenIntent != nil {
						s.dispatchOpenIntent(OpenExperimentIntent{
							FilePath: vt.RelPath,
							Title:    firstNonEmptyStr(vt.DocTitle, vt.RelPath),
							StepID:   vt.StepID,
							Mode:     OpenModeLab,
						})
					} else if s.OnOpenSearchHit != nil {
						s.OnOpenSearchHit(vt.RelPath, "")
					}
					s.Invalidate()
				})
			})
		}
	}
	if len(s.ActiveTimers) > 0 {
		ui.Divider()
		ui.Text("运行中计时器").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
		for _, tm := range s.ActiveTimers {
			tm := tm
			ui.Row().Key("rd-tm-"+tm.TimerID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(.25)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.Timer()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(tm.RunTitle).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
					ui.Text(formatTimerClock(tm)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum")).
						ContentTransition(theme.NumericRoll(tm.RemainingS != nil))
				})
				if s.OnTimerSelect != nil {
					components.Button("跳转", components.ButtonGhost).OnClick(func() {
						s.OnTimerSelect(tm.RunID)
						s.Invalidate()
					})
				}
			})
		}
	}
}

func formatBenchCountdown(sec int) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	ss := sec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, ss)
	}
	return fmt.Sprintf("%02d:%02d", m, ss)
}

func formatBenchStepDur(sec int) string {
	if sec < 60 {
		return fmt.Sprintf("%d秒", max(1, sec))
	}
	if sec%3600 == 0 {
		return fmt.Sprintf("%d时", sec/3600)
	}
	if sec%60 == 0 {
		return fmt.Sprintf("%d分", sec/60)
	}
	return fmt.Sprintf("%d分%d秒", sec/60, sec%60)
}

func benchStepModeMeta(mode string, tok theme.Tokens) (string, style.Color, style.Color) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	// Keep legacy NL aliases ("incubation"/"incubate") mapped to canonical ActionWait -> 「等待」.
	case "incubation", "wait", "incubate", "passive", "rest":
		return "等待", tok.InfoText, tok.InfoBg
	default:
		return "操作", tok.Accent, tok.AccentSoftBg
	}
}

// SelectBenchTimerStep activates a single BenchTimer.Steps segment without
// blending hands-on and wait (ActionWait) durations (Iron Law #3).
func (s *Shell) SelectBenchTimerStep(idx int) {
	if s == nil {
		return
	}
	bt := &s.BenchTimer
	if idx < 0 || idx >= len(bt.Steps) {
		return
	}
	st := bt.Steps[idx]
	dur := st.DurationSec
	if dur <= 0 {
		dur = 60
	}
	bt.ActiveStepIdx = idx
	bt.TotalSec = dur
	bt.RemainingSec = dur
	bt.BaseRemSec = dur
	bt.Running = false
	bt.StartedAt = time.Time{}
	s.saveBenchTimerState()
	s.Invalidate()
}

// AdvanceBenchTimerStep completes the active BenchTimer segment and prepares the
// next segment (paused/ready so hands-on and wait phases never auto-blend).
// Returns true when advanced to a subsequent segment, false when all segments finished.
func (s *Shell) AdvanceBenchTimerStep() bool {
	if s == nil {
		return false
	}
	bt := &s.BenchTimer
	if len(bt.Steps) == 0 {
		return false
	}
	nextIdx := bt.ActiveStepIdx + 1
	if nextIdx < len(bt.Steps) {
		s.SelectBenchTimerStep(nextIdx)
		return true
	}
	bt.Running = false
	bt.StartedAt = time.Time{}
	bt.RemainingSec = 0
	bt.BaseRemSec = 0
	s.saveBenchTimerState()
	s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已完成全部阶段计时"})
	s.Invalidate()
	return false
}

func (s *Shell) renderDrawerBenchTimer(tok theme.Tokens) {
	bt := &s.BenchTimer
	if bt.Running {
		elapsed := int(time.Since(bt.StartedAt).Seconds())
		rem := bt.BaseRemSec - elapsed
		if rem <= 0 {
			bt.RemainingSec = 0
			bt.Running = false
			s.saveBenchTimerState()
		} else {
			bt.RemainingSec = rem
			if !bt.tickQueued {
				bt.tickQueued = true
				if c := currentUIContext(); c != nil {
					c.After(500*time.Millisecond, func() {
						s.BenchTimer.tickQueued = false
						s.Invalidate()
					})
				} else {
					time.AfterFunc(500*time.Millisecond, func() {
						mygo.RunOnMain(func() {
							s.BenchTimer.tickQueued = false
							s.Invalidate()
						})
					})
				}
			}
		}
	}

	applyMinutes := func(mins float64, preset int) {
		secs := int(math.Round(mins * 60))
		if secs < 1 {
			secs = 1
		}
		bt.PresetMin = preset
		bt.TotalSec = secs
		bt.RemainingSec = secs
		bt.BaseRemSec = secs
		bt.Running = false
		bt.StartedAt = time.Time{}
		bt.Steps = nil
		bt.ActiveStepIdx = 0
		s.saveBenchTimerState()
		s.Invalidate()
	}

	pool := s.signalPool()
	customMinSig := pool.String("rd-bt-custom-min", &bt.CustomMin)

	timerNudge := s.nudgeAnim("rd-bench-timer")
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
	timerCard := ui.Column().Key("rd-bench-timer").Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(float32(tok.Spacing12), 0), style.Gap(float32(tok.Spacing8)), theme.NudgePose(timerNudge))
	timerCard.Children(func() {
		headerTitle := "快捷倒计时"
		if len(bt.Steps) > 0 && strings.TrimSpace(bt.Title) != "" && bt.Title != "Bench Countdown" {
			headerTitle = strings.TrimSpace(bt.Title)
		}
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Icon(lucide.Timer()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Accent), style.NoShrink(true))
			ui.Text(headerTitle).Style(
				style.FontSize(float32(tok.TextData)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.SingleLine(true),
				style.Ellipsis("…"),
				style.MinWidth(0),
				style.Grow(1),
			).TooltipTruncated()
			statusLbl := "就绪"
			statusColor := tok.TextMuted
			if bt.Running {
				statusLbl = "计时中"
				statusColor = tok.Accent
			} else if bt.TotalSec > 0 && bt.RemainingSec == 0 {
				if len(bt.Steps) > 0 && bt.ActiveStepIdx+1 < len(bt.Steps) {
					statusLbl = "本段完成"
				} else {
					statusLbl = "时间到"
				}
				statusColor = tok.Warning
			}
			ui.Text(statusLbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(statusColor), style.SingleLine(true), style.NoShrink(true))
		})

		// Segmented BenchTimer.Steps (strictly separating hands_on vs wait phases).
		if len(bt.Steps) > 0 {
			activeIdx := bt.ActiveStepIdx
			if activeIdx < 0 {
				activeIdx = 0
			}
			if activeIdx >= len(bt.Steps) {
				activeIdx = len(bt.Steps) - 1
			}
			// Segmented geometric progress strip
			ui.Row().Key("rd-bt-steps-bar").Style(
				style.Width(style.Fill),
				style.Gap(float32(tok.Spacing4)),
				style.Align(style.Center),
			).Children(func() {
				for i, st := range bt.Steps {
					_, fg, bg := benchStepModeMeta(st.Mode, tok)
					segColor := tok.Fill2
					if i < activeIdx {
						segColor = tok.Success
					} else if i == activeIdx {
						segColor = fg
					} else {
						segColor = bg
					}
					ui.Box().Key(fmt.Sprintf("rd-bt-seg-%d", i)).Style(
						style.Grow(1),
						style.Height(float32(tok.Spacing4)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(segColor),
					)
				}
			})

			// Step pills list
			ui.Column().Key("rd-bt-steps-list").Style(
				style.Width(style.Fill),
				style.Gap(float32(tok.Spacing4)),
			).Children(func() {
				for i, st := range bt.Steps {
					stepIdx := i
					st := st
					modeLbl, modeFg, modeBg := benchStepModeMeta(st.Mode, tok)
					isActive := stepIdx == activeIdx
					isDone := stepIdx < activeIdx || (isActive && bt.TotalSec > 0 && bt.RemainingSec == 0 && !bt.Running)

					rowBg := tok.Surface
					borderCol := tok.HairlineDivider
					if isActive {
						rowBg = modeBg
						borderCol = modeFg
					}
					btn := ui.ButtonBase().
						Key(fmt.Sprintf("rd-bt-step-pill-%d", stepIdx)).
						Label(fmt.Sprintf("%s %s %s", st.Title, modeLbl, formatBenchStepDur(st.DurationSec))).
						BaseStyle(
							style.Width(style.Fill),
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(rowBg),
							style.BorderWidth(1),
							style.BorderColor(borderCol),
							style.Direction(style.Horizontal),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing8)),
							style.Cursor(style.CursorPointer),
							style.Hover(style.Background(tok.GhostHover)),
						)
					theme.ApplyTactilePress(btn)
					btn.OnClick(func() {
						s.SelectBenchTimerStep(stepIdx)
					})
					btn.Children(func() {
						if isDone {
							ui.Icon(lucide.Check()).Style(
								style.Width(float32(tok.IconSm)),
								style.Height(float32(tok.IconSm)),
								style.TextColor(tok.Success),
								style.NoShrink(true),
							)
						} else {
							dotColor := tok.TextMuted
							if isActive {
								dotColor = modeFg
							}
							ui.Text(fmt.Sprintf("%d", stepIdx+1)).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(style.Semibold),
								style.FontFeatures("tnum"),
								style.TextColor(dotColor),
								style.NoShrink(true),
							)
						}
						titleColor := tok.TextMuted
						titleWeight := style.Medium
						if isActive {
							titleColor = tok.Text
							titleWeight = style.Semibold
						}
						ui.Text(st.Title).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(titleWeight),
							style.TextColor(titleColor),
							style.SingleLine(true),
							style.Ellipsis("…"),
							style.MinWidth(0),
							style.Grow(1),
						).TooltipTruncated()

						badgeText := modeLbl
						if strings.TrimSpace(st.Temp) != "" {
							badgeText = modeLbl + "·" + strings.TrimSpace(st.Temp)
						}
						ui.Box().Style(
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							style.Radius(float32(tok.PillRadius)),
							style.Background(modeBg),
							style.NoShrink(true),
						).Children(func() {
							ui.Text(badgeText).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(style.Medium),
								style.TextColor(modeFg),
								style.SingleLine(true),
							)
						})

						ui.Text(formatBenchStepDur(st.DurationSec)).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontFeatures("tnum"),
							style.TextColor(titleColor),
							style.SingleLine(true),
							style.NoShrink(true),
						)
					})
				}
			})
		}

		// Presets row: 4-column equal grid so all 4 presets are 100% readable with zero ellipsis
		presetSig := s.intSignal("rd-bt-preset-pill", bt.PresetMin, nil)
		presetOpts := []struct {
			val int
			lbl string
		}{
			{5, "5分"},
			{15, "15分"},
			{30, "30分"},
			{60, "60分"},
		}
		ui.Box().Role(ui.RoleRadioGroup).Label("倒计时预设").BaseStyle(
			craft.RecessedWellStyle(tok.Tokens),
			style.Width(style.Fill),
			style.MinHeight(float32(tok.Spacing32)),
			style.NoShrink(true),
			style.Columns(style.Repeat(4, style.Fr(1))),
			style.Padding(float32(tok.Spacing4)),
			style.Radius(float32(tok.PillRadius)),
			style.Gap(float32(tok.Spacing4)),
		).Children(func() {
			for _, opt := range presetOpts {
				opt := opt
				isSelected := func() bool {
					return presetSig.Get() == opt.val
				}
				btn := ui.ButtonBase().
					Role(ui.RoleRadio).
					Label(opt.lbl).
					Checked(isSelected).
					BaseStyle(
						style.Width(style.Fill),
						style.MinWidth(0),
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)),
						style.Radius(float32(tok.PillRadius)),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Cursor(style.CursorPointer),
						style.Hover(style.Background(tok.GhostHover)),
					)
				theme.ApplyTactilePress(btn)
				btn.OnClick(func() {
					presetSig.Set(opt.val)
					bt.CustomMin = strconv.Itoa(opt.val)
					customMinSig.Set(bt.CustomMin)
					applyMinutes(float64(opt.val), opt.val)
				})
				btn.Children(func() {
					ui.Box().IgnoreInput(true).Style(
						style.Position(style.Absolute),
						style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
					).Children(func() {
						ui.Show(isSelected, func() {
							ui.Box().IgnoreInput(true).Style(
								style.Position(style.Absolute),
								style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
								style.Radius(float32(tok.PillRadius)),
								style.Background(tok.Fill2),
								style.BorderWidth(1),
								style.BorderColor(tok.Line2),
								theme.LiquidLens("drawer-timer-preset-lens"),
							)
						})
					})
					ui.Text(opt.lbl).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
						style.TextColor(func() style.Color {
							if isSelected() {
								return tok.Text
							}
							return tok.TextMuted
						}),
					)
				})
			}
		})

		// Custom minutes input + apply
		ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)), style.Align(style.Center)).Children(func() {
			ui.Text("分钟").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
			ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				tb := components.TextBox(customMinSig, components.TextBoxOptions{Placeholder: "输入分钟数"})
				tb.OnSubmit(func() {
					if v, err := strconv.ParseFloat(strings.TrimSpace(bt.CustomMin), 64); err == nil && v > 0 {
						applyMinutes(v, 0)
					} else {
						theme.TriggerNudge(timerNudge)
						mygo.Haptics.Error()
					}
				})
				tb.Style(style.FontFeatures("tnum"))
			})
			components.Button("设定", components.ButtonSecondary).OnClick(func() {
				if v, err := strconv.ParseFloat(strings.TrimSpace(bt.CustomMin), 64); err == nil && v > 0 {
					applyMinutes(v, 0)
				} else {
					theme.TriggerNudge(timerNudge)
					mygo.Haptics.Error()
				}
			})
		})

		// Countdown readout on row 1 + balanced Start/Pause & Reset buttons on row 2 (zero card overflow)
		timerWell := ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing8)),
			style.Radius(float32(tok.ControlRadius)),
			style.Background(tok.Elevated),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
		)
		theme.ApplyRecessedWell(timerWell, tok)
		timerWell.Children(func() {
			clockColor := tok.Text
			if bt.Running {
				clockColor = tok.Accent
			} else if bt.TotalSec > 0 && bt.RemainingSec == 0 {
				clockColor = tok.Warning
			}
			var remFrac float32
			if bt.TotalSec > 0 {
				remFrac = float32(bt.RemainingSec) / float32(bt.TotalSec)
			}
			ui.Row().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
				geo.ProgressRing(tok.Tokens, remFrac,
					geo.WithProgressStyle(geo.StyleRing),
					geo.WithProgressSize(36),
					geo.WithCountdownWarn(bt.TotalSec > 0 && bt.RemainingSec <= 60),
					geo.WithProgressLabel("倒计时进度"),
				)
				ui.Text(formatBenchCountdown(bt.RemainingSec)).Key("rd-bt-clock").
					Style(
						style.FontSize(float32(tok.TextPage)),
						style.FontWeight(style.Semibold),
						style.TextColor(clockColor),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
					).
					ContentTransition(theme.NumericRoll(true))
			})
			ui.Box().Style(
				style.Width(style.Fill),
				style.Columns(style.Repeat(2, style.Fr(1))),
				style.Gap(float32(tok.Spacing8)),
				style.Align(style.Center),
			).Children(func() {
				if bt.Running {
					components.Button("暂停", components.ButtonSecondary).Style(style.Width(style.Fill), style.MinWidth(0)).OnClick(func() {
						if !bt.StartedAt.IsZero() {
							rem := bt.BaseRemSec - int(time.Since(bt.StartedAt).Seconds())
							bt.RemainingSec = max(0, rem)
							bt.BaseRemSec = bt.RemainingSec
						}
						bt.Running = false
						bt.StartedAt = time.Time{}
						s.saveBenchTimerState()
						s.Invalidate()
					})
				} else {
					components.Button("开始", components.ButtonPrimary).Style(style.Width(style.Fill), style.MinWidth(0)).OnClick(func() {
						if bt.RemainingSec <= 0 {
							bt.RemainingSec = bt.TotalSec
						}
						if bt.RemainingSec <= 0 {
							bt.TotalSec = 15 * 60
							bt.RemainingSec = 15 * 60
						}
						bt.BaseRemSec = bt.RemainingSec
						bt.StartedAt = time.Now()
						bt.Running = true
						s.saveBenchTimerState()
						s.Invalidate()
					})
				}
				components.Button("重置", components.ButtonGhost).Style(style.Width(style.Fill), style.MinWidth(0)).OnClick(func() {
					bt.Running = false
					bt.StartedAt = time.Time{}
					bt.RemainingSec = bt.TotalSec
					bt.BaseRemSec = bt.TotalSec
					s.saveBenchTimerState()
					s.Invalidate()
				})
			})
			if len(bt.Steps) > 0 {
				nextLbl := "完成本段"
				if bt.ActiveStepIdx+1 < len(bt.Steps) {
					nextLbl = fmt.Sprintf("下一段（%d/%d）", bt.ActiveStepIdx+2, len(bt.Steps))
				}
				components.Button(nextLbl, components.ButtonSecondary).
					Key("rd-bt-next-step").
					Style(style.Width(style.Fill), style.MinWidth(0)).
					OnClick(func() {
						s.AdvanceBenchTimerStep()
					})
			}
		})
	})
}

func formatVaultTimerClock(vt vault.VaultTimerEntry, now time.Time) string {
	elapsed := vt.ElapsedSec
	if vt.Status == "running" && vt.StartedAt != "" {
		if started, err := time.Parse(time.RFC3339, vt.StartedAt); err == nil {
			if delta := int(now.Sub(started).Seconds()); delta > elapsed {
				elapsed = delta
			}
		}
	}
	if elapsed < 0 {
		elapsed = 0
	}
	formatSec := func(sec int) string {
		h := sec / 3600
		m := (sec % 3600) / 60
		s := sec % 60
		if h > 0 {
			return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
		}
		return fmt.Sprintf("%02d:%02d", m, s)
	}
	stateLbl := "暂停"
	if vt.Status == "running" {
		stateLbl = "进行中"
	}
	if vt.Mode == "countdown" && vt.PlannedSec > 0 {
		rem := vt.PlannedSec - elapsed
		if rem < 0 {
			rem = 0
		}
		return fmt.Sprintf("%s · 剩余 %s", stateLbl, formatSec(rem))
	}
	return fmt.Sprintf("%s · 已用 %s", stateLbl, formatSec(elapsed))
}

func (s *Shell) renderDrawerLinksAndDiagnostics(tok theme.Tokens) {
	if s.docLinksItemCount() == 0 {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		hasSection := false

		// 1. 相关历史实验（语义/关键词召回）
		if len(s.CurrentRelatedDocs) > 0 {
			hasSection = true
			ui.Text("相关历史实验").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
			for i, rd := range s.CurrentRelatedDocs {
				rd := rd
				if i > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				row := ui.ButtonBase().Key(fmt.Sprintf("rd-rel-%d-%s", i, rd.RelPath)).
					Style(
						style.Width(style.Fill), style.Justify(style.Start),
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing4)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(style.Transparent),
						style.Hover(style.Background(tok.GhostHover)),
					).
					Label(firstNonEmptyStr(rd.Title, rd.RelPath))
				row.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Icon(lucide.FileText()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.Accent))
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
							ui.Text(kit.MiddleTruncate(firstNonEmptyStr(rd.Title, rd.RelPath), 26)).
								Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
							meta := firstNonEmptyStr(rd.Date, rd.Folder)
							if rd.Date != "" && rd.Folder != "" {
								meta = rd.Date + " · " + rd.Folder
							}
							if meta != "" {
								ui.Text(meta).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
							}
						})
					})
				})
				row.OnClick(func() {
					if s.OnOpenSearchHit != nil {
						s.OnOpenSearchHit(rd.RelPath, "")
						s.Invalidate()
					}
				})
			}
		}

		// 2. 反向链接（仅存在引用时显示，零空状态占屏）
		if len(s.CurrentBacklinks) > 0 {
			c := ui.Current()
			if hasSection {
				ui.Divider()
			}
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				ui.Text("反向链接").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text))
				ui.Spacer()
				components.Badge(fmt.Sprintf("%d", len(s.CurrentBacklinks)))
			})
			for i, ref := range s.CurrentBacklinks {
				ref := ref
				kindLbl := "双链引用"
				if ref.Kind == "repeat_of" {
					kindLbl = "复现引用"
				}
				if i > 0 {
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
				}
				row := ui.ButtonBase().Key(fmt.Sprintf("rd-link-%d-%s", i, ref.SourceRel)).
					Style(
						style.Width(style.Fill), style.Justify(style.Start),
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing4)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(style.Transparent),
						style.Hover(style.Background(tok.GhostHover)),
					).
					Label(firstNonEmptyStr(ref.SourceTitle, ref.SourceRel))
				theme.ApplyTactilePress(row)
				row.Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Icon(lucide.Link()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.Accent))
						ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							ui.Text(firstNonEmptyStr(ref.SourceTitle, ref.SourceRel)).
								Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
							sub := kindLbl
							if ref.SourceDate != "" {
								sub += " · " + ref.SourceDate
							}
							ui.Text(sub).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						})
					})
				})
				row.OnClick(func() {
					if s.OnOpenSearchHit != nil {
						s.OnOpenSearchHit(ref.SourceRel, "")
						s.Invalidate()
					}
				})
				if ref.SourceRel != "" {
					title := firstNonEmptyStr(ref.SourceTitle, ref.SourceRel)
					kit.ContextMenu(row, tok, func(m *kit.Menu) {
						m.Item("在新标签页打开").OnClick(func() {
							openMode := s.DefaultFileOpenMode()
							if s.PeekMobileLayout() {
								openMode = s.mobileDefaultOpenModeForPath(ref.SourceRel)
							}
							s.OpenFileInPane(s.ActivePaneID, ref.SourceRel, title, openMode, true)
							s.Invalidate()
						})
						m.Item("向右分屏打开").OnClick(func() {
							openMode := s.DefaultFileOpenMode()
							if s.PeekMobileLayout() {
								openMode = s.mobileDefaultOpenModeForPath(ref.SourceRel)
							}
							s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
								Kind: TabFile, Title: title, FilePath: ref.SourceRel, Mode: openMode,
							}, "right")
							s.Invalidate()
						})
						if wiki := noteWikiLinkText(ref.SourceRel); wiki != "" {
							m.Item("复制双链 [[...]]").OnClick(func() {
								s.writeClipboard(c, wiki)
								s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "已复制双链"})
								s.Invalidate()
							})
						}
					})
				}
			}
		}
	})
}

// Complete wet-lab concentration & volume unit lists (UI-07 & UI-08).
var (
	quickMolarUnits = []string{"M", "mM", "µM", "nM", "pM", "fM"}
	quickMassUnits  = []string{"g/mL", "mg/mL", "µg/mL", "ng/mL", "pg/mL", "g/L", "mg/L", "µg/L"}
	quickFoldUnits  = []string{"X"}
	quickPctUnits   = []string{"%"}
	quickActUnits   = []string{"U/mL", "mU/mL"}
	quickCellUnits  = []string{"CFU/mL", "cells/mL"}
	quickVolUnits   = []string{"L", "mL", "µL", "nL"}

	quickAllStockUnits = []string{
		"M", "mM", "µM", "nM", "pM",
		"g/mL", "mg/mL", "µg/mL", "ng/mL", "pg/mL", "g/L", "mg/L", "µg/L",
		"%", "X", "U/mL", "mU/mL", "CFU/mL", "cells/mL",
	}
)

func normalizeQuickUnitDisplay(u string) string {
	switch strings.TrimSpace(u) {
	case "uM":
		return "µM"
	case "ug/mL":
		return "µg/mL"
	case "ug/L":
		return "µg/L"
	case "uL":
		return "µL"
	case "":
		return "µg/mL"
	default:
		return strings.TrimSpace(u)
	}
}

func normalizeQuickVolUnit(u string) string {
	switch strings.TrimSpace(u) {
	case "uL", "µL":
		return "µL"
	case "L", "mL", "nL":
		return strings.TrimSpace(u)
	default:
		return "mL"
	}
}

func compatibleTargetUnitsFor(stockUnit string) []string {
	fam, _ := quickConcUnitBase(stockUnit)
	switch fam {
	case "molar":
		return quickMolarUnits
	case "mass":
		return quickMassUnits
	case "fold":
		return quickFoldUnits
	case "percent":
		return quickPctUnits
	case "activity":
		return quickActUnits
	case "count":
		return quickCellUnits
	default:
		return quickMassUnits
	}
}

func defaultCompatibleTargetUnit(stockUnit string) string {
	compat := compatibleTargetUnitsFor(stockUnit)
	for i, u := range compat {
		if u == stockUnit && i+1 < len(compat) {
			return compat[i+1]
		}
	}
	return compat[0]
}

// UI-07, UI-08, UI-09: Cohesive editorial card calculator with complete wet-lab units
// and strict compatible-unit filtering (no unusable options ever shown).
func (s *Shell) renderDrawerQuickCalc(tok theme.Tokens) {
	pool := s.signalPool()
	// Segmented mode switch: top calculator toggles between C1V1 dilution and Molar weighing.
	calcSig := s.intSignal("rd-calc-mode-pill", s.RightCalc.Mode, nil)
	renderDrawerLiquidLensPill(tok, calcSig, []craft.SharedPillOption[int]{
		{Value: 0, Label: "C₁V₁ 稀释"},
		{Value: 1, Label: "摩尔称量"},
	}, "drawer-calc-lens", "速算模式", true, func(idx int) {
		if idx != s.RightCalc.Mode {
			s.RightCalc.Mode = idx
			s.Invalidate()
		}
	})

	if s.RightCalc.Mode == 0 {
		// UI-08: Auto-coerce TargetUnit so it always matches StockUnit's dimension family.
		compatTargets := compatibleTargetUnitsFor(s.RightCalc.StockUnit)
		fam1, _ := quickConcUnitBase(s.RightCalc.StockUnit)
		fam2, _ := quickConcUnitBase(s.RightCalc.TargetUnit)
		if fam1 == "" {
			s.RightCalc.StockUnit = "µg/mL"
			compatTargets = quickMassUnits
			fam1 = "mass"
		}
		if fam2 != fam1 {
			s.RightCalc.TargetUnit = defaultCompatibleTargetUnit(s.RightCalc.StockUnit)
		}

		stockSig := pool.String("rd-dil-stock", &s.RightCalc.Stock)
		stockUnitSig := pool.String("rd-dil-stock-unit", &s.RightCalc.StockUnit)
		targetSig := pool.String("rd-dil-target", &s.RightCalc.Target)
		targetUnitSig := pool.String("rd-dil-target-unit", &s.RightCalc.TargetUnit)
		volSig := pool.String("rd-dil-vol", &s.RightCalc.FinalVol)
		volUnitSig := pool.String("rd-dil-vol-unit", &s.RightCalc.VolUnit)

		ui.Watch(stockUnitSig.Get, func(u, prev string) {
			if prev == "" || u == prev {
				return
			}
			if f1, _ := quickConcUnitBase(u); f1 != "" {
				if f2, _ := quickConcUnitBase(targetUnitSig.Peek()); f2 != f1 {
					next := defaultCompatibleTargetUnit(u)
					s.RightCalc.TargetUnit = next
					targetUnitSig.Set(next)
				}
			}
			s.Invalidate()
		})

		ui.Column().Key("rd-dil-card").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing12))).Children(func() {
			drawerLabeledInput(tok, "母液浓度 (C₁)", stockSig, "例如 100", stockUnitSig, quickAllStockUnits)
			drawerLabeledInput(tok, "目标浓度 (C₂)", targetSig, "例如 50", targetUnitSig, compatTargets)
			drawerLabeledInput(tok, "配制总体积 (V₂)", volSig, "例如 4", volUnitSig, quickVolUnits)

			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

			dilWell := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing4)))
			theme.ApplyRecessedWell(dilWell, tok)
			dilWell.Children(func() {
				ui.Dynamic(func() {
					st := s.RightCalc
					st.Stock = stockSig.Get()
					st.StockUnit = stockUnitSig.Get()
					st.Target = targetSig.Get()
					st.TargetUnit = targetUnitSig.Get()
					st.FinalVol = volSig.Get()
					st.VolUnit = volUnitSig.Get()

					blankDil := strings.TrimSpace(st.Stock) == "" ||
						strings.TrimSpace(st.Target) == "" ||
						strings.TrimSpace(st.FinalVol) == ""
					if blankDil {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
							ui.Text("取母液 V₁").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							ui.Spacer()
							ui.Text("—").Key("rd-dil-v1-empty").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
						})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
							ui.Text("补加稀释液").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							ui.Spacer()
							ui.Text("—").Key("rd-dil-dil-empty").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
						})
						return
					}
					v1UL, diluentUL, msg := computeQuickDilution(st)
					if msg != "" {
						ui.Text(msg).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger))
						return
					}
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
						ui.Text("取母液 V₁").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ui.Spacer()
						ui.Text(formatQuickVolUL(v1UL)).Key("rd-dil-v1").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Accent), style.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
					})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
						ui.Text("补加稀释液").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ui.Spacer()
						ui.Text(formatQuickVolUL(diluentUL)).Key("rd-dil-dil").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
					})
				})
			})
		})
		return
	}

	// Molar weighing mode uses isolated MolarTarget/MolarTargetUnit/MolarVol/MolarVolUnit/MolarMass
	// so switching between Dilution and Molar modes never mutates or morphs values (UI-03).
	if fam, _ := quickConcUnitBase(s.RightCalc.MolarTargetUnit); fam != "molar" {
		s.RightCalc.MolarTargetUnit = "mM"
	}
	if strings.TrimSpace(s.RightCalc.MolarVolUnit) == "" {
		s.RightCalc.MolarVolUnit = "mL"
	}
	molTargetSig := pool.String("rd-mol-target", &s.RightCalc.MolarTarget)
	molTargetUnitSig := pool.String("rd-mol-target-unit", &s.RightCalc.MolarTargetUnit)
	molVolSig := pool.String("rd-mol-vol", &s.RightCalc.MolarVol)
	molVolUnitSig := pool.String("rd-mol-vol-unit", &s.RightCalc.MolarVolUnit)
	molMassSig := pool.String("rd-mol-mass", &s.RightCalc.MolarMass)

	ui.Column().Key("rd-mol-card").Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0), style.Gap(float32(tok.Spacing12))).Children(func() {
		drawerLabeledInput(tok, "目标摩尔浓度", molTargetSig, "例如 10", molTargetUnitSig, quickMolarUnits)
		drawerLabeledInput(tok, "配制总体积", molVolSig, "例如 5", molVolUnitSig, quickVolUnits)
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text("分子量 MW (g/mol)").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
			components.TextBox(molMassSig, components.TextBoxOptions{Placeholder: "例如 1449.25"})
		})

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

		molWell := ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing4)))
		theme.ApplyRecessedWell(molWell, tok)
		molWell.Children(func() {
			ui.Dynamic(func() {
				st := s.RightCalc
				st.MolarTarget = molTargetSig.Get()
				st.MolarTargetUnit = molTargetUnitSig.Get()
				st.MolarVol = molVolSig.Get()
				st.MolarVolUnit = molVolUnitSig.Get()
				st.MolarMass = molMassSig.Get()

				blankMol := strings.TrimSpace(st.MolarTarget) == "" ||
					strings.TrimSpace(st.MolarVol) == "" ||
					strings.TrimSpace(st.MolarMass) == ""
				if blankMol {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
						ui.Text("需称量溶质").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ui.Spacer()
						ui.Text("—").Key("rd-mol-empty").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
					})
					return
				}
				massMg, msg := computeQuickMolarMass(st)
				if msg != "" {
					ui.Text(msg).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger))
					return
				}
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Baseline)).Children(func() {
					ui.Text("需称量溶质").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Spacer()
					ui.Text(formatQuickMassMg(massMg)).Key("rd-mol-res").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Accent), style.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
				})
			})
		})
	})
}

func drawerLabeledInput(tok theme.Tokens, label string, valSig *ui.Signal[string], placeholder string, unitSig *ui.Signal[string], units []string) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Semibold), style.TextColor(tok.TextMuted))
		if unitSig != nil && len(units) > 0 {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Columns(style.Tracks(style.Fr(1), style.Fixed(float32(tok.Spacing48)*2+float32(tok.Spacing8)))),
				style.Gap(float32(tok.Spacing8)),
				style.Align(style.Center),
			).Children(func() {
				ui.Box().Style(style.MinWidth(0)).Children(func() {
					tb := components.TextBox(valSig, components.TextBoxOptions{Placeholder: placeholder})
					tb.Style(style.Width(style.Fill), style.FontFeatures("tnum"))
				})
				sel := components.SelectString(unitSig, units)
				sel.Style(
					style.Width(style.Fill),
					style.MinWidth(0),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Gap(float32(tok.Spacing4)),
				)
			})
			return
		}
		tb := components.TextBox(valSig, components.TextBoxOptions{Placeholder: placeholder})
		tb.Style(style.Width(style.Fill), style.FontFeatures("tnum"))
	})
}

func formatQuickVolUL(ul float64) string {
	switch {
	case ul >= 1e6:
		return fmt.Sprintf("%.3f L", ul/1e6)
	case ul >= 1000:
		return fmt.Sprintf("%.2f mL", ul/1000)
	case ul > 0 && ul < 1:
		return fmt.Sprintf("%.1f nL", ul*1000)
	default:
		return fmt.Sprintf("%.2f µL", ul)
	}
}

func formatQuickMassMg(mg float64) string {
	switch {
	case mg >= 1000:
		return fmt.Sprintf("%.3f g", mg/1000)
	case mg > 0 && mg < 1:
		return fmt.Sprintf("%.2f µg", mg*1000)
	default:
		return fmt.Sprintf("%.3f mg", mg)
	}
}

func quickConcUnitBase(unit string) (family string, factor float64) {
	switch strings.TrimSpace(unit) {
	case "M":
		return "molar", 1
	case "mM":
		return "molar", 1e-3
	case "uM", "µM":
		return "molar", 1e-6
	case "nM":
		return "molar", 1e-9
	case "pM":
		return "molar", 1e-12
	case "fM":
		return "molar", 1e-15
	case "g/mL":
		return "mass", 1e3
	case "mg/mL", "g/L":
		return "mass", 1
	case "ug/mL", "µg/mL", "mg/L":
		return "mass", 1e-3
	case "ng/mL", "ug/L", "µg/L":
		return "mass", 1e-6
	case "pg/mL":
		return "mass", 1e-9
	case "X", "x":
		return "fold", 1
	case "%":
		return "percent", 1
	case "U/mL":
		return "activity", 1
	case "mU/mL":
		return "activity", 1e-3
	case "CFU/mL", "cells/mL":
		return "count", 1
	default:
		return "", 0
	}
}

func quickVolToUL(val float64, unit string) float64 {
	switch strings.TrimSpace(unit) {
	case "L":
		return val * 1e6
	case "mL", "":
		return val * 1e3
	case "uL", "µL":
		return val
	case "nL":
		return val * 1e-3
	default:
		return val * 1e3
	}
}

func computeQuickDilution(st RightCalcState) (v1UL, dilUL float64, errMsg string) {
	c1, err1 := strconv.ParseFloat(strings.TrimSpace(st.Stock), 64)
	c2, err2 := strconv.ParseFloat(strings.TrimSpace(st.Target), 64)
	v2, err3 := strconv.ParseFloat(strings.TrimSpace(st.FinalVol), 64)
	if err1 != nil || err2 != nil || err3 != nil || c1 <= 0 || c2 <= 0 || v2 <= 0 {
		return 0, 0, "请输入大于 0 的有效数值"
	}
	fam1, f1 := quickConcUnitBase(st.StockUnit)
	fam2, f2 := quickConcUnitBase(st.TargetUnit)
	if fam1 == "" || fam1 != fam2 {
		return 0, 0, "C₁ 与 C₂ 浓度单位量纲不一致"
	}
	v2UL := quickVolToUL(v2, st.VolUnit)
	v1UL = v2UL * (c2 * f2) / (c1 * f1)
	if v1UL > v2UL || math.IsNaN(v1UL) || math.IsInf(v1UL, 0) {
		return 0, 0, "母液浓度低于目标浓度，无法稀释"
	}
	return v1UL, v2UL - v1UL, ""
}

func computeQuickMolarMass(st RightCalcState) (massMg float64, errMsg string) {
	c2, err1 := strconv.ParseFloat(strings.TrimSpace(st.MolarTarget), 64)
	v2, err2 := strconv.ParseFloat(strings.TrimSpace(st.MolarVol), 64)
	mw, err3 := strconv.ParseFloat(strings.TrimSpace(st.MolarMass), 64)
	if err1 != nil || err2 != nil || err3 != nil || c2 <= 0 || v2 <= 0 || mw <= 0 {
		return 0, "请输入有效浓度、体积和分子量"
	}
	fam, f := quickConcUnitBase(st.MolarTargetUnit)
	if fam != "molar" {
		return 0, "称量模式请选择摩尔浓度单位 (M / mM / µM / nM)"
	}
	volL := quickVolToUL(v2, st.MolarVolUnit) * 1e-6
	grams := (c2 * f) * volL * mw
	return grams * 1000.0, ""
}
