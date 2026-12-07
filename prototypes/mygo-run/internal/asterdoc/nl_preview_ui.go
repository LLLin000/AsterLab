package asterdoc

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/LLLin000/asterui/components"
	"github.com/LLLin000/asterui/icons/lucide"
	"gopkg.in/yaml.v3"

	"asterlab-mygo-prototype/internal/theme"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

// nlHoverState tracks the active Alt+Hover (or Alt+Enter) natural-language sentence preview,
// enabling instant zero-delay real Alt sweeps, left-to-right colorful luminous line sweep,
// and non-occluding below-line popover placement.
type nlHoverState struct {
	editorKey   string
	lineIdx     int
	lineStart   int
	lineEnd     int
	globalStart int
	globalEnd   int
	lineText    string
	sug         *NLSuggestion   // currently active suggestion (sugs[activeIdx])
	sugs        []*NLSuggestion // >=1 suggestions when multi-action clause split fires
	activeIdx   int
	openedAt    time.Time
	hideAt      time.Time
	byShortcut  bool
	overCard    bool
	jevReady    bool
}

// buildPrismSweepStops constructs a smooth left-to-right scrolling multi-stop Oklab gradient
// using AsterLab's registered theme & scientific semantic palette colors (zero literal hex).
func buildPrismSweepStops(tok theme.Tokens, dark bool, phase float32, alphaBase, alphaPeak float32) []ui.GradientStop {
	palIdx := map[string]int{"p0": 0, "p1": 1, "p2": 2}
	cViolet := tok.Accent
	cSky := plateui.GroupColorIndexed("p0", palIdx, dark)
	cEmerald := tok.Success
	cAmber := tok.Warning

	clamp01 := func(x float32) float32 {
		if x < 0 {
			return 0
		}
		if x > 1 {
			return 1
		}
		return x
	}
	// Traveling luminous wave sweeps smoothly from left (-0.18) across to right (+1.18)
	center := -0.18 + 1.36*phase
	s0 := clamp01(center - 0.34)
	s1 := clamp01(center - 0.16)
	s2 := clamp01(center)
	s3 := clamp01(center + 0.16)
	s4 := clamp01(center + 0.34)

	return []ui.GradientStop{
		{Color: cViolet.Alpha(alphaBase), At: 0},
		{Color: cViolet.Alpha(alphaBase * 1.15), At: s0},
		{Color: cSky.Alpha(alphaPeak * 0.92), At: s1},
		{Color: cViolet.Alpha(alphaPeak), At: s2},
		{Color: cEmerald.Alpha(alphaPeak * 0.88), At: s3},
		{Color: cAmber.Alpha(alphaBase * 1.35), At: s4},
		{Color: cViolet.Alpha(alphaBase), At: 1},
	}
}

// nlPrismPhase computes the continuous left-to-right scroll phase in [0, 1) for the hovered sentence.
func nlPrismPhase(openedAt time.Time) float32 {
	c := ui.Current()
	if theme.ReducedMotionEnabled() {
		return 0.28
	}
	elapsed := c.Now().Sub(openedAt).Seconds()
	if elapsed < 0 {
		elapsed = 0
	}
	return float32(math.Mod(elapsed/1.8, 1.0))
}

// nlPrismInkColor returns a rich, legible rainbow ink color at normalized sentence position pos01
// as a colorful prism wave rolls smoothly from left to right (phase in [0, 1)).
func nlPrismInkColor(tok theme.Tokens, dark bool, pos01, phase float32) style.Color {
	palIdx := map[string]int{"p0": 0, "p1": 1, "p2": 2}
	stops := [4]style.Color{
		tok.Accent, // AsterLab Violet
		plateui.GroupColorIndexed("p0", palIdx, dark), // Scientific Cobalt Blue
		tok.Success, // Crisp Emerald
		tok.Danger,  // Warm Rose/Magenta bridging back to Violet
	}
	// Subtracting phase makes the color wave visually travel LEFT -> RIGHT across characters.
	u := float64(pos01)*0.85 - float64(phase)
	u = u - math.Floor(u)
	scaled := u * float64(len(stops))
	i0 := int(scaled) % len(stops)
	i1 := (i0 + 1) % len(stops)
	frac := float32(scaled - math.Floor(scaled))
	return theme.MixColor(stops[i0], stops[i1], frac)
}

// buildRainbowTextReplacements overlays pure per-glyph rolling rainbow text colors onto the hovered
// sentence line (zero boxes, zero rectangles, zero underline clutter) while preserving existing
// live-markdown replacements such as `- ` bullets.
func buildRainbowTextReplacements(
	base []editor.Replacement,
	buf string,
	lnStart, lnEnd int,
	tok theme.Tokens,
	dark bool,
	phase float32,
) []editor.Replacement {
	if lnStart < 0 || lnEnd > len(buf) || lnStart >= lnEnd {
		return base
	}
	overlapsBase := func(s, e int) bool {
		for _, r := range base {
			if s < r.End && e > r.Start {
				return true
			}
		}
		return false
	}

	type glyphSpan struct {
		start, end int
		text       string
	}
	var glyphs []glyphSpan
	for off := lnStart; off < lnEnd; {
		r, sz := utf8.DecodeRuneInString(buf[off:lnEnd])
		if sz <= 0 {
			break
		}
		if r != ' ' && r != '\t' && !overlapsBase(off, off+sz) {
			glyphs = append(glyphs, glyphSpan{start: off, end: off + sz, text: buf[off : off+sz]})
		}
		off += sz
	}
	if len(glyphs) == 0 {
		return base
	}

	out := make([]editor.Replacement, 0, len(base)+len(glyphs))
	out = append(out, base...)
	denom := float32(max(1, len(glyphs)-1))
	for i, g := range glyphs {
		pos01 := float32(i) / denom
		out = append(out, editor.Replacement{
			Start: g.start,
			End:   g.end,
			Text:  g.text,
			Color: nlPrismInkColor(tok, dark, pos01, phase),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].End < out[j].End
	})
	return out
}

// renderNLLineSweepHighlight places a completely invisible PassThrough anchor over the hovered
// sentence line (no box, no border, no background — pure rolling rainbow glyphs carry the visual
// highlight) so the preview popover anchors cleanly right BELOW the sentence with zero occlusion.
func (v *View) renderNLLineSweepHighlight(

	tok theme.Tokens,
	dark bool,
	lineTop float32,
	lineH float32,
	openedAt time.Time,
) ui.Element {
	c := ui.Current()
	if !theme.ReducedMotionEnabled() {
		// Re-trigger pulse frame only while mounted
		c.After(28*time.Millisecond, func() {
			v.invalidate()
		})
	}
	return ui.Box().Key("nl-sweep-line").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(lineTop), style.Height(lineH)).
		PassThrough(true)
}

// renderNLHoverOverlay mounts the non-occluding preview card strictly BELOW the glowing sentence
// with a snappy spring entrance, keeping the hovered sentence 100% visible at all times.
func (v *View) renderNLHoverOverlay(

	tok theme.Tokens,
	dark bool,
	altHeld bool,
	anchor ui.Element,
	st *nlHoverState,
	onDismiss func(),
) {
	c := ui.Current()
	if st == nil || st.sug == nil {
		return
	}
	if v.MobileCompact {
		v.mobileNLSheetOpen = true
		return
	}
	phase := float32(0.42)
	if !theme.ReducedMotionEnabled() {
		elapsed := c.Now().Sub(st.openedAt).Seconds()
		if elapsed < 0 {
			elapsed = 0
		}
		phase = float32(math.Mod(elapsed/1.7, 1.0))
	}

	ui.AttachTo(anchor, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: float32(tok.Spacing8)}, func(panel ui.Element) {
		panel.Key("nl-hover-card").
			Style(
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.Accent.Alpha(0.26)),
				style.Radius(float32(tok.PanelRadius)),
				style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: 0, Color: tok.Text.Alpha(0.14)}),
				style.Overflow(style.Clip),
				style.Cursor(style.CursorDefault),
				theme.DialogSurfaceTransition(),
			).
			Role(ui.RoleTooltip).
			OnHover(func(in bool) {
				st.overCard = in
				if in {
					st.hideAt = time.Time{}
				}
			})

		if altHeld {
			st.hideAt = time.Time{}
		}
		ui.Shortcut(0, ui.KeyEscape, func() {
			if onDismiss != nil {
				onDismiss()
			}
		})

		panel.Children(func() {
			// Sleek 2.5px scrolling prism top hairline echoing the glowing sentence directly above
			ui.Box().Style(style.Width(style.Fill), style.Height(2.5), ui.GradientFill(ui.LinearGradient{
				Angle: 90,
				Oklab: true,
				Stops: buildPrismSweepStops(tok, dark, phase, 0.30, 0.92),
			}))
			ui.Box().Style(style.Padding(float32(tok.Spacing12))).Children(func() {
				v.renderNLSuggestionPopoverMulti(tok, st, onDismiss)
			})
		})
	})
}

// ApplyNLSuggestionToSource inserts (or replaces) the suggested AsterML v2 module(s)
// right at the hovered sentence's byte range in docSource.
func ApplyNLSuggestionToSource(docSource string, lineStart, lineEnd int, replaceLine bool, mods []map[string]any) (string, error) {
	if len(mods) == 0 {
		return docSource, fmt.Errorf("no modules to apply")
	}
	var blocks []string
	for _, m := range mods {
		raw, err := yaml.Marshal(m)
		if err != nil {
			return docSource, err
		}
		fenced := "```asterlab\n" + strings.TrimSpace(string(raw)) + "\n```"
		blocks = append(blocks, fenced)
	}
	joined := strings.Join(blocks, "\n\n")
	if replaceLine {
		return ReplaceByteRange(docSource, lineStart, lineEnd, joined)
	}
	// Keep original sentence intact and insert the live module(s) cleanly below it
	insertPos := lineEnd
	if insertPos > len(docSource) {
		insertPos = len(docSource)
	}
	prefix := "\n\n"
	if insertPos < len(docSource) && docSource[insertPos] == '\n' {
		insertPos++
		prefix = "\n"
	}
	suffix := "\n\n"
	if insertPos < len(docSource) && strings.HasPrefix(docSource[insertPos:], "\n") {
		suffix = "\n"
	}
	return docSource[:insertPos] + prefix + joined + suffix + docSource[insertPos:], nil
}

// renderNLSuggestionPopover renders the sleek Alt+Hover dropdown preview card showing:
//   - Jev routing badge & calibrated confidence
//   - Mini visual component diagram (timer timeline / 2D LaTeX formula / colored mini plate / FOV grid)
//   - Pre-filled extracted parameter pills
//   - One-click [✨ 下方插入组件] and [替换原句] actions
//
// renderNLSuggestionPopoverMulti wraps renderNLSuggestionPopover with multi-action tabs
// and a one-click [全部插入] bar when a compound sentence splits into >=2 actionable widgets.
func (v *View) renderNLSuggestionPopoverMulti(

	tok theme.Tokens,
	st *nlHoverState,
	onDismiss func(),
) {
	if st == nil || st.sug == nil {
		return
	}
	sugs := st.sugs
	if len(sugs) == 0 {
		sugs = []*NLSuggestion{st.sug}
	}
	if st.activeIdx < 0 || st.activeIdx >= len(sugs) {
		st.activeIdx = 0
	}
	st.sug = sugs[st.activeIdx]

	widthAttr := style.Width(float32(tok.Spacing48) * 8.2)
	if v.MobileCompact {
		widthAttr = style.Width(style.Fill)
	}
	col := ui.Column().Style(style.Gap(float32(tok.Spacing8)), widthAttr)
	col.Children(func() {
		if len(sugs) > 1 {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				inlineBadge(fmt.Sprintf("检测到 %d 个并行动作", len(sugs)), components.BadgeAccent)
				for i, item := range sugs {
					i, item := i, item
					isSel := i == st.activeIdx
					tabH := float32(tok.Spacing24) - 2
					if v.MobileCompact {
						tabH = float32(tok.Spacing32) + float32(tok.Spacing4)
					}
					bg, bd, fg := tok.Elevated, tok.Border.Alpha(0.75), tok.TextMuted
					if isSel {
						bg, bd, fg = tok.AccentSoftBg, tok.Accent.Alpha(0.35), tok.Accent
					}
					ui.ButtonBase().Key(fmt.Sprintf("nl-mtab:%d", i)).
						Style(
							style.Height(tabH),
							style.Padding(0, float32(tok.Spacing8)),
							style.Align(style.Center),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(bg),
							style.BorderWidth(1),
							style.BorderColor(bd),
						).
						Label(fmt.Sprintf("切换第 %d 个动作：%s", i+1, item.KindLabel)).
						Children(func() {
							ui.Textf("%d. %s", i+1, item.KindLabel).Style(style.FontSize(float32(tok.TextMeta)-1), style.FontWeight(style.Bold), style.TextColor(fg), style.SingleLine(true))
						}).
						OnClick(func() {
							st.activeIdx = i
							st.sug = item
							v.invalidate()
						})
				}
			})
		}

		v.renderNLSuggestionPopoverInner(tok, st.sug, sugs, st.globalStart, st.globalEnd, onDismiss)
	})
}

func (v *View) renderNLSuggestionPopover(
	tok theme.Tokens,
	sug *NLSuggestion,
	globalLineStart int,
	globalLineEnd int,
	onDismiss func(),
) {
	if sug == nil {
		return
	}
	widthAttr := style.Width(float32(tok.Spacing48) * 8.2)
	if v.MobileCompact {
		widthAttr = style.Width(style.Fill)
	}
	ui.Column().Style(style.Gap(float32(tok.Spacing8)), widthAttr).Children(func() {
		v.renderNLSuggestionPopoverInner(tok, sug, []*NLSuggestion{sug}, globalLineStart, globalLineEnd, onDismiss)
	})
}

func (v *View) humanizeInheritedFrom(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "#") {
		anc := strings.TrimPrefix(raw, "#")
		if v.Doc != nil {
			for _, a := range BuildSciGraph(v.Doc).Anchors {
				if a.ID == anc && a.StepTitle != "" {
					return "时间起点「" + a.StepTitle + "」"
				}
			}
		}
		return "时间起点 " + anc
	}
	if strings.HasPrefix(raw, "@") {
		id := strings.TrimPrefix(raw, "@")
		if v.Doc != nil {
			g := BuildSciGraph(v.Doc)
			if pl := g.ContainerByID(id); pl != nil {
				return fmt.Sprintf("「%s」（%d 有效孔）", firstNonEmpty(pl.Title, "孔板"), pl.SampleWells)
			}
			for _, m := range v.Doc.Modules {
				if m.ID == id {
					return "「" + firstNonEmpty(textValue(m.Data, "title"), m.Kind) + "」"
				}
			}
		}
		return "上游模块"
	}
	return raw
}

func (v *View) renderNLSuggestionPopoverInner(

	tok theme.Tokens,
	sug *NLSuggestion,
	allSugs []*NLSuggestion,
	globalLineStart int,
	globalLineEnd int,
	onDismiss func(),
) {
	c := ui.Current()
	t := c.Theme()
	dark := t != nil && t.Dark
	if sug == nil {
		return
	}

	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		// 1. Header row: Sparkles + Component Kind + Inherited Badge + Confidence Badge
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(float32(tok.Spacing24)), style.Height(float32(tok.Spacing24)), style.Align(style.Center), style.Justify(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.NoShrink(true)).Children(func() {
				ui.Icon(lucide.Sparkles()).Style(style.Width(float32(tok.Spacing12)+2), style.Height(float32(tok.Spacing12)+2), style.TextColor(tok.Accent))
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sug.KindLabel).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
				subTxt := "智能识别参数 · 确认后插入"
				humanInherit := v.humanizeInheritedFrom(sug.InheritedFrom)
				if humanInherit != "" {
					subTxt = "已参考 " + humanInherit
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(subTxt).Style(style.FontSize(float32(tok.TextMeta)-1), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			})
			if humanInherit := v.humanizeInheritedFrom(sug.InheritedFrom); humanInherit != "" {
				inlineBadge("已联动", components.BadgeSuccess)
			}
		})

		// 2. Mini Visual Component Diagram (简易组件渲染图)
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing8))).Children(func() {
			switch sug.Kind {
			case "timer":
				v.renderMiniTimerDiagram(tok, sug)
			case "calculator":
				v.renderMiniCalcDiagram(tok, sug)
			case "plate_group":
				v.renderMiniPlateDiagram(tok, sug, dark)
			case "attachment":
				v.renderMiniAttachmentDiagram(tok, sug)
			case "param_table":
				v.renderMiniParamDiagram(tok, sug)
			}
		})

		// 3. Extracted Pre-filled Parameter Chips (with explicit amber fallback highlight for missing slots)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(sug.Params) > 0 {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				for _, kv := range sug.Params {
					kv := kv
					chipBg := tok.Surface
					chipBorder := tok.Border.Alpha(0.75)
					valColor := tok.Text
					if kv.IsDefault {
						chipBg = tok.WarningBg
						chipBorder = tok.Warning.Alpha(0.55)
						valColor = tok.WarningText
					}
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(chipBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(chipBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.6, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(chipBg), style.BorderWidth(1), style.BorderColor(chipBorder), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(kv.Label).Style(style.FontSize(float32(tok.TextMeta)-1), style.TextColor(tok.TextMuted), style.SingleLine(true))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(valColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(kv.Value).Style(style.FontSize(float32(tok.TextMeta)-1), style.FontWeight(style.Bold), style.TextColor(valColor), style.FontFeatures("tnum"), style.SingleLine(true))
						if kv.IsDefault {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("待补").Style(style.FontSize(float32(tok.TextMeta)-2), style.FontWeight(style.Bold), style.TextColor(tok.WarningText), style.SingleLine(true))
						}
					})
				}
			})
		}

		// 3b. Missing-Parameter Fallback Banner (缺参兜底提示) or Formula-Uncertain Human-in-the-Loop Banner
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(sug.MissingSlots) > 0 {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 1.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.WarningBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Warning.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)*1.2, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.WarningBg), style.BorderWidth(1), style.BorderColor(tok.Warning.Alpha(0.45)), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.CircleAlert()).Style(style.Width(float32(tok.Spacing12)+1), style.Height(float32(tok.Spacing12)+1), style.TextColor(tok.WarningText), style.NoShrink(true))
				msg := fmt.Sprintf("缺参兜底：未写明 %s，已填占位值，插入后可直接修改", strings.Join(sug.MissingSlots, "、"))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(msg).Style(style.FontSize(float32(tok.TextMeta)-1), style.TextColor(tok.WarningText), style.Grow(1), style.MinWidth(0))
			})
		} else if sug.FormulaUncertain {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 1.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4)*1.2, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.35)), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.BookOpen()).Style(style.Width(float32(tok.Spacing12)+1), style.Height(float32(tok.Spacing12)+1), style.TextColor(tok.Accent), style.NoShrink(true))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("已提取关键科学变量；公式未确定，插入后可在「公式库」一键套用模板").
					Style(style.FontSize(float32(tok.TextMeta)-1), style.TextColor(tok.Accent), style.Grow(1), style.MinWidth(0))
			})
		}

		// 4. Action Footer: [✨ 下方插入组件] + optional [全部插入 (N)] + [替换原句]
		actionBtnH := float32(tok.Spacing24) + float32(tok.Spacing4)
		if v.MobileCompact {
			actionBtnH = float32(tok.Spacing48)
		}
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing4)*0.5, 0, 0, 0)).Children(func() {
			if len(allSugs) > 1 {
				ui.ButtonBase().Key("nl-ins-all").
					Style(
						style.Grow(1),
						style.Height(actionBtnH),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(tok.Accent),
						style.Hover(style.Background(tok.Accent.Alpha(0.88))),
					).
					Label(fmt.Sprintf("全部插入 (%d 个组件)", len(allSugs))).
					Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Icon(lucide.Plus()).Style(style.Width(float32(tok.Spacing12)+1), style.Height(float32(tok.Spacing12)+1), style.TextColor(tok.AccentText))
							ui.Textf("全部插入 (%d)", len(allSugs)).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.AccentText), style.SingleLine(true))
						})
					}).
					OnClick(func() {
						if v.Doc != nil && v.OnChange != nil {
							var allMods []map[string]any
							for _, s := range allSugs {
								allMods = append(allMods, s.Modules...)
							}
							if next, err := ApplyNLSuggestionToSource(v.Doc.Source, globalLineStart, globalLineEnd, false, allMods); err == nil {
								v.OnChange(next)
								if v.MobileCompact {
									mygo.Haptics.Success()
								}
							}
							if onDismiss != nil {
								onDismiss()
							}
							v.invalidate()
						}
					})
			}

			insBtn := ui.ButtonBase().Key("nl-ins-below").Label("下方插入组件")
			if len(allSugs) > 1 {
				insBtn.Style(
					style.Grow(1),
					style.Height(actionBtnH),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Surface),
					style.BorderWidth(1),
					style.BorderColor(tok.Border),
					style.Hover(style.Background(tok.Elevated)),
				).Children(func() {
					ui.Text("仅插当前").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
				})
			} else {
				insBtn.Style(
					style.Grow(1),
					style.Height(actionBtnH),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Accent),
					style.Hover(style.Background(tok.Accent.Alpha(0.88))),
				).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Icon(lucide.Plus()).Style(style.Width(float32(tok.Spacing12)+1), style.Height(float32(tok.Spacing12)+1), style.TextColor(tok.AccentText))
						insLabel := "下方插入组件"
						if v.MobileCompact {
							insLabel = "一键插入组件"
						}
						ui.Text(insLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.AccentText), style.SingleLine(true))
					})
				})
			}
			insBtn.OnClick(func() {
				if v.Doc != nil && v.OnChange != nil {
					if next, err := ApplyNLSuggestionToSource(v.Doc.Source, globalLineStart, globalLineEnd, false, sug.Modules); err == nil {
						v.OnChange(next)
						if v.MobileCompact {
							mygo.Haptics.Success()
						}
					}
					if onDismiss != nil {
						onDismiss()
					}
					v.invalidate()
				}
			})

			ui.ButtonBase().Key("nl-replace-line").
				Style(
					style.Height(actionBtnH),
					style.Padding(0, float32(tok.Spacing12)),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.Surface),
					style.BorderWidth(1),
					style.BorderColor(tok.Border),
					style.Hover(style.Background(tok.Elevated)),
				).
				Label("替换原句").
				Children(func() {
					ui.Text("替换原句").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
				}).
				OnClick(func() {
					if v.Doc != nil && v.OnChange != nil {
						if next, err := ApplyNLSuggestionToSource(v.Doc.Source, globalLineStart, globalLineEnd, true, sug.Modules); err == nil {
							v.OnChange(next)
							if v.MobileCompact {
								mygo.Haptics.Success()
							}
						}
						if onDismiss != nil {
							onDismiss()
						}
						v.invalidate()
					}
				})
		})
	})
}

func (v *View) renderMiniTimerDiagram(tok theme.Tokens, sug *NLSuggestion) {
	if len(sug.Modules) == 0 {
		return
	}
	m := sug.Modules[0]
	mode := textValue(m, "mode")
	title := firstNonEmpty(textValue(m, "title"), "实验计时")
	plannedSec, _, _ := timerBudgetSec(m)

	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(lucide.Timer()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.Accent))
		clockStr := formatClockHMS(plannedSec)
		if mode == "stopwatch" {
			clockStr = "00:00"
		}
		// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(clockStr).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
		// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
	})

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if mode == "cycle" {
		phases := mapSlice(m["phases"])
		rounds := int(numOrZero(m["rounds"]))
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
			for i, ph := range phases {
				if i > 0 {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("→").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				}
				pname := textValue(ph, "name")
				pv, pu, _ := quantityParts(ph["duration"])
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.6, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.32)), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(pname).Style(style.FontSize(float32(tok.TextMeta)-1), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%s %s", formatNumber(pv), pu).Style(style.FontSize(float32(tok.TextMeta)-1), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
				})
			}
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.6, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("× %d 轮", rounds).Style(style.FontSize(float32(tok.TextMeta)-1), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
			})
		})
	} else {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(sug.Summary).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
	}
}

func (v *View) renderMiniCalcDiagram(tok theme.Tokens, sug *NLSuggestion) {
	if len(sug.Modules) == 0 {
		return
	}
	m := sug.Modules[0]
	rows := mapSlice(m["rows"])
	res := EvalCalculatorWithActuals(v.Doc, m, nil)

	// Find primary formula row to render as a crisp 2D LaTeX equation
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for idx, rm := range rows {
		if fStr := strings.TrimSpace(textValue(rm, "formula")); fStr != "" {
			rkey := firstNonEmpty(textValue(rm, "key"), "y")
			runit := textValue(rm, "unit")
			amtStr := "—"
			if idx < len(res.Rows) && res.Err == nil {
				amtStr = formatNumber(res.Rows[idx].Amount)
				if runit != "" {
					amtStr += " " + DisplayUnit(runit)
				}
			}
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Align(style.Center), style.Wrap(true), style.Padding(float32(tok.Spacing4), 0), style.Gap(float32(tok.Spacing8))).Children(func() {
				RenderMathNode(tok, makeIdentNode(rkey), float32(tok.TextData)+1, tok.Text)
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("=").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
				if ast, err := ParseLatexMath(fStr); err == nil {
					RenderMathNode(tok, ast, float32(tok.TextData)+1, tok.Text)
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("=").Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.TextMuted))
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(amtStr).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
				})
			})
			break
		}
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.6)), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(lucide.FlaskConical()).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(tok.Accent))
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(sug.Summary).Style(style.FontSize(float32(tok.TextMeta)-1), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.FontFeatures("tnum"))
	})
}

func (v *View) renderMiniPlateDiagram(tok theme.Tokens, sug *NLSuggestion, dark bool) {
	if len(sug.Modules) < 2 {
		return
	}
	gtMod := sug.Modules[0]
	plMod := sug.Modules[1]
	gtRows := mapSlice(gtMod["rows"])
	format := int(numOrZero(plMod["format"]))
	geom, ok := geometryForPlate(format, "", 0, 0)
	if !ok {
		geom, _ = geometryForPlate(12, "", 0, 0)
	}
	idxMap := map[string]int{}
	for i, rm := range gtRows {
		idxMap[textValue(rm, "id")] = i
	}
	wellGrp := map[string]string{}
	if gm, ok := plMod["groups"].(map[string]any); ok {
		for gid, rawW := range gm {
			for _, w := range calcStringSlice(rawW) {
				wellGrp[strings.ToUpper(w)] = gid
			}
		}
	}

	// Render crisp miniature colored well dot matrix (clamped to max 6x8 visual preview for 96-well)
	showRows := min(geom.Rows, 6)
	showCols := min(geom.Columns, 8)
	dotSz := float32(tok.Spacing16)
	if showCols > 6 {
		dotSz = float32(tok.Spacing12)
	}
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for r := 0; r < showRows; r++ {
				r := r
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
					for col := 1; col <= showCols; col++ {
						w := fmt.Sprintf("%s%d", rowLabel(r), col)
						bg := tok.Elevated
						if gid, assigned := wellGrp[w]; assigned {
							bg = plateui.GroupColorIndexed(gid, idxMap, dark)
						}
						// TODO(mygo 1.0): .Radius(dotSz / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(dotSz), style.Height(dotSz), style.Radius(dotSz/2), style.Background(bg), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.5)))
					}
				})
			}
		})
		// Group legend column
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, rm := range gtRows {
				if i >= 4 {
					break
				}
				gid := textValue(rm, "id")
				gname := textValue(rm, "name")
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): .Radius(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(plateui.GroupColorIndexed(gid, idxMap, dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(float32(tok.Spacing8)), style.Height(float32(tok.Spacing8)), style.Radius(float32(tok.Spacing4)), style.Background(plateui.GroupColorIndexed(gid, idxMap, dark)), style.NoShrink(true))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(gname).Style(style.FontSize(float32(tok.TextMeta)-1), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
				})
			}
		})
	})
}

func (v *View) renderMiniAttachmentDiagram(tok theme.Tokens, sug *NLSuggestion) {
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(3), style.NoShrink(true)).Children(func() {
			for r := 0; r < 3; r++ {
				ui.Row().Style(style.Gap(3)).Children(func() {
					for col := 0; col < 3; col++ {
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)*0.5), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.35)))
					}
				})
			}
		})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("孔板网格采图槽位").Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sug.Summary).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
		})
	})
}

func (v *View) renderMiniParamDiagram(tok theme.Tokens, sug *NLSuggestion) {
	if len(sug.Modules) == 0 {
		return
	}
	rows := mapSlice(sug.Modules[0]["rows"])
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, rm := range rows {
			if i >= 6 {
				break
			}
			lbl := firstNonEmpty(textValue(rm, "label"), textValue(rm, "key"))
			val := fmt.Sprint(rm["value"])
			if u := textValue(rm, "unit"); u != "" {
				val += " " + DisplayUnit(u)
			}
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.6, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(lbl).Style(style.FontSize(float32(tok.TextMeta)-1), style.TextColor(tok.TextMuted), style.SingleLine(true))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(val).Style(style.FontSize(float32(tok.TextMeta)-1), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
			})
		}
	})
}

func shortNLChipLabel(sug *NLSuggestion) (*ui.SVG, string) {
	if sug == nil {
		return lucide.Sparkles(), "组件"
	}
	switch sug.Kind {
	case "timer":
		return lucide.Timer(), "计时"
	case "calculator":
		return lucide.Calculator(), "配液"
	case "plate_group":
		return lucide.Grid2x2(), "孔板"
	case "attachment":
		return lucide.Camera(), "采图"
	case "param_table":
		return lucide.SlidersHorizontal(), "参数"
	default:
		return lucide.Sparkles(), "组件"
	}
}

func lineBoundsInString(bufStr string, off int) (lineIdx, lnStart, lnEnd int) {
	off = min(max(0, off), len(bufStr))
	lnStart = strings.LastIndexByte(bufStr[:off], '\n') + 1
	lnEnd = len(bufStr)
	if nl := strings.IndexByte(bufStr[off:], '\n'); nl >= 0 {
		lnEnd = off + nl
	}
	lineIdx = strings.Count(bufStr[:lnStart], "\n")
	return lineIdx, lnStart, lnEnd
}

// OpenMobileNLSheetForLine analyzes the sentence containing byte offset off inside
// editorKey and opens the touch-friendly bottom Sheet preview when suggestions exist.
func (v *View) OpenMobileNLSheetForLine(editorKey string, bufStr string, off int) bool {
	if v == nil || v.ReadOnly || v.LabMode || v.Doc == nil {
		return false
	}
	lineIdx, lnStart, lnEnd := lineBoundsInString(bufStr, off)
	lineText := bufStr[lnStart:lnEnd]
	docOffset := 0
	if editorKey != "" && v.liveEditors != nil {
		if ent := v.liveEditors[editorKey]; ent != nil {
			docOffset = ent.docOffset
		}
	}
	globalStart := docOffset + lnStart
	globalEnd := docOffset + lnEnd
	sugs := AnalyzeLabSentenceWithContext(v.Doc, lineText, globalStart, nil)
	if len(sugs) == 0 {
		return false
	}
	v.nlHover = &nlHoverState{
		editorKey:   editorKey,
		lineIdx:     lineIdx,
		lineStart:   lnStart,
		lineEnd:     lnEnd,
		globalStart: globalStart,
		globalEnd:   globalEnd,
		lineText:    lineText,
		sug:         sugs[0],
		sugs:        sugs,
		activeIdx:   0,
		openedAt:    time.Now(),
		byShortcut:  true,
	}
	v.mobileNLSheetOpen = true
	if v.MobileCompact {
		mygo.Haptics.Selection()
	}
	return true
}

// OpenMobileNLSheet opens the NL structuring preview bottom Sheet for the active
// cursor line (or the first convertible sentence in the document when no editor is focused).
func (v *View) OpenMobileNLSheet() bool {
	if v == nil || v.ReadOnly || v.LabMode || v.Doc == nil {
		return false
	}
	if key := v.activeWritableLiveKey(); key != "" {
		if ent := v.liveEditors[key]; ent != nil && ent.state != nil && ent.state.Buffer != nil {
			bufStr := strings.ReplaceAll(ent.state.Buffer.String(), "\r\n", "\n")
			if v.OpenMobileNLSheetForLine(key, bufStr, ent.state.Cursor()) {
				return true
			}
		}
	}
	// Fallback: scan document prose segments for a convertible line
	src := v.Doc.Source
	segs := SplitDocumentSegments(src, v.Doc)
	for _, seg := range segs {
		if seg.Kind != SegmentProse {
			continue
		}
		off := seg.Start
		for _, rawLine := range strings.SplitAfter(seg.Text, "\n") {
			trimmed := strings.TrimSpace(strings.TrimRight(rawLine, "\r\n"))
			if len([]rune(trimmed)) >= 6 {
				if sugs := AnalyzeLabSentenceWithContext(v.Doc, trimmed, off, nil); len(sugs) > 0 {
					lineEnd := off + len(strings.TrimRight(rawLine, "\r\n"))
					v.nlHover = &nlHoverState{
						editorKey:   "",
						lineIdx:     0,
						lineStart:   0,
						lineEnd:     len(trimmed),
						globalStart: off,
						globalEnd:   lineEnd,
						lineText:    trimmed,
						sug:         sugs[0],
						sugs:        sugs,
						activeIdx:   0,
						openedAt:    time.Now(),
						byShortcut:  true,
					}
					v.mobileNLSheetOpen = true
					if v.MobileCompact {
						mygo.Haptics.Selection()
					}
					return true
				}
			}
			off += len(rawLine)
		}
	}
	return false
}

// HasActiveNLSuggestion reports whether the focused line currently has an NL-to-module suggestion.
func (v *View) HasActiveNLSuggestion() bool {
	if v == nil || v.ReadOnly || v.LabMode || v.Doc == nil {
		return false
	}
	if key := v.activeWritableLiveKey(); key != "" {
		if ent := v.liveEditors[key]; ent != nil && ent.state != nil && ent.state.Buffer != nil {
			bufStr := strings.ReplaceAll(ent.state.Buffer.String(), "\r\n", "\n")
			_, lnStart, lnEnd := lineBoundsInString(bufStr, ent.state.Cursor())
			lnTxt := strings.TrimSpace(bufStr[lnStart:lnEnd])
			if len([]rune(lnTxt)) >= 6 {
				sugs := AnalyzeLabSentenceWithContext(v.Doc, lnTxt, ent.docOffset+lnStart, nil)
				return len(sugs) > 0
			}
		}
	}
	return v.nlHover != nil && v.nlHover.sug != nil
}

func (v *View) renderMobileNLSheetOverlay(tok theme.Tokens) {
	if v == nil {
		return
	}
	if !v.MobileCompact {
		v.mobileNLSheetOpen = false
		return
	}
	if v.mobileNLSheetOpen && (v.nlHover == nil || v.nlHover.sug == nil) {
		v.mobileNLSheetOpen = false
	}
	openSig := boolSignalFromPtr(v, "nl-mobile-sheet-open", &v.mobileNLSheetOpen)
	mobile.Sheet(openSig, mobile.SheetOptions{
		Detents:    []float32{0.58, 0.90},
		Background: &tok.Surface,
		Label:      "智能转结构预览",
	}, func() {
		if v.nlHover == nil || v.nlHover.sug == nil {
			return
		}
		st := v.nlHover
		dismiss := func() {
			v.AltHoverPreviewQuery = ""
			v.mobileNLSheetOpen = false
			openSig.Set(false)
			v.nlHover = nil
			v.invalidate()
		}
		ui.Column().Key("nl-mobile-sheet-body").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16), float32(tok.Spacing16), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.Sparkles()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent))
				ui.Text("智能转结构预览").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				ui.ButtonBase().Key("nl-ms-close").
					Style(style.Width(float32(tok.Spacing48)), style.Height(float32(tok.Spacing48)), style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Justify(style.Center)).
					Label("关闭转结构预览").
					Children(func() {
						ui.Icon(lucide.X()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.TextMuted))
					}).
					OnClick(func() {
						dismiss()
					})
			})
			if strings.TrimSpace(st.lineText) != "" {
				ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.7))).Children(func() {
					ui.Text(strings.TrimSpace(st.lineText)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				})
			}
			ui.ScrollView().Key("nl-ms-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				v.renderNLSuggestionPopoverMulti(tok, st, dismiss)
			})
		})
	})
	if !v.mobileNLSheetOpen && v.nlHover != nil && v.nlHover.byShortcut {
		v.AltHoverPreviewQuery = ""
		v.nlHover = nil
	}
}
