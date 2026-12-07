// Package theme is AsterLab's visual system: monochrome graphite paper, neutral Zinc
// option, or classic Warm paper, paired with restrained ink-contrast accents,
// instrument amber status signals, and tuned MyGo Liquid Glass capsule materials.
package theme

import (
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	onevra "github.com/oneo-me/onevra/source/theme"
)

func isMobileFastSurface() bool {
	return runtime.GOOS == "ios" || runtime.GOOS == "android"
}

// ParseHexColor parses a #RGB or #RRGGBB color attribute string cleanly.
func ParseHexColor(raw string) (style.Color, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return style.Transparent, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return style.Transparent, false
	}
	return style.RGBA(uint8(v>>16), uint8((v>>8)&0xFF), uint8(v&0xFF), 1.0), true
}

// MixColor linearly interpolates between two registered theme colors in sRGB space.
func MixColor(c0, c1 style.Color, frac float32) style.Color {
	if frac < 0 {
		frac = 0
	} else if frac > 1 {
		frac = 1
	}
	mix := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a)*(1-float64(frac)) + float64(b)*float64(frac)))
	}
	return style.RGBA(mix(c0.R, c1.R), mix(c0.G, c1.G), mix(c0.B, c1.B), 1.0)
}

const (
	PresetPaper    = "paper"     // Pure white editorial paper + whisper-cool #f5f6f8 borderless cards
	PresetObsidian = PresetPaper // Deprecated alias kept for source compatibility; configs migrate to "paper"
	PresetZinc     = "zinc"      // Achromatic cool silver-zinc #f4f5f7 canvas + pure #ffffff cards
	PresetWarm     = "warm"      // Classic warm laboratory paper (#f7f6f3 / #171614)

	DensityCompact     = "compact"
	DensityDefault     = "default"
	DensityComfortable = "comfortable"
)

var (
	themeCfgMu            sync.RWMutex
	activePreset          = PresetPaper
	activeLiquidGlass     = true
	activeDensity         = DensityDefault
	activeTextScale       float32
	activeSystemTextScale float32 = 1.0
	activeReduceMotion    bool
)

// SetActiveLook configures the active surface preset ("obsidian" | "zinc" | "warm")
// and whether MyGo Liquid Glass refractive surfaces are active.
func SetActiveLook(preset string, liquidGlass bool) {
	p := normalizePreset(preset)
	themeCfgMu.Lock()
	activePreset = p
	activeLiquidGlass = liquidGlass
	themeCfgMu.Unlock()
}

// SetAccessibilityPrefs configures user-selected in-app text scale (0 = follow OS)
// and reduced motion preference, immediately syncing motion tokens.
func SetAccessibilityPrefs(textScale float32, reduceMotion bool) {
	if textScale < 0 {
		textScale = 0
	}
	themeCfgMu.Lock()
	activeTextScale = textScale
	activeReduceMotion = reduceMotion
	themeCfgMu.Unlock()
	applyMotionPreference(reduceMotion)
}

// AccessibilityPrefs returns the currently active in-app text scale and reduce-motion flag.
func AccessibilityPrefs() (textScale float32, reduceMotion bool) {
	themeCfgMu.RLock()
	s, rm := activeTextScale, activeReduceMotion
	themeCfgMu.RUnlock()
	return s, rm
}

// SetSystemTextScale records the OS accessibility text scale reported by MyGo
// (e.g. Windows "Make text bigger" slider) so GetTokens/TokensFor stay in lockstep
// with Onevra components without double-scaling.
func SetSystemTextScale(scale float32) {
	if scale <= 0 {
		scale = 1.0
	}
	if scale < 0.80 {
		scale = 0.80
	} else if scale > 2.0 {
		scale = 2.0
	}
	themeCfgMu.Lock()
	activeSystemTextScale = scale
	themeCfgMu.Unlock()
}

// EffectiveScale returns the single unified UI scale factor applied consistently
// across typography, icons, control heights, and Onevra theme metrics.
func EffectiveScale() float32 {
	themeCfgMu.RLock()
	userScale := activeTextScale
	sysScale := activeSystemTextScale
	themeCfgMu.RUnlock()
	if userScale > 0 {
		if userScale < 0.85 {
			return 0.85
		}
		if userScale > 1.50 {
			return 1.50
		}
		return userScale
	}
	if sysScale > 0 {
		return sysScale
	}
	return 1.0
}

// NormalizeDensity normalizes UI density string to compact | default | comfortable.
func NormalizeDensity(density string) string {
	switch strings.ToLower(strings.TrimSpace(density)) {
	case DensityCompact:
		return DensityCompact
	case DensityComfortable:
		return DensityComfortable
	default:
		return DensityDefault
	}
}

// SetActiveDensity updates the global active UI spacing density tier.
func SetActiveDensity(density string) {
	d := NormalizeDensity(density)
	themeCfgMu.Lock()
	activeDensity = d
	themeCfgMu.Unlock()
}

// ActiveDensity returns the active UI spacing density tier.
func ActiveDensity() string {
	themeCfgMu.RLock()
	d := activeDensity
	themeCfgMu.RUnlock()
	return NormalizeDensity(d)
}

// ActiveLook returns the currently active theme preset and Liquid Glass toggle.
func ActiveLook() (preset string, liquidGlass bool) {
	themeCfgMu.RLock()
	p, g := activePreset, activeLiquidGlass
	themeCfgMu.RUnlock()
	return p, g
}

func normalizePreset(preset string) string {
	switch preset {
	case PresetZinc, PresetWarm, PresetPaper:
		return preset
	case "obsidian", "aurora": // migrate legacy preset names cleanly to PresetPaper
		return PresetPaper
	default:
		return PresetPaper
	}
}

// Tokens defines the shared AsterLab design system.
type Tokens struct {
	Preset                                                                                        string
	Density                                                                                       string
	LiquidGlass                                                                                   bool
	Dark                                                                                          bool
	Canvas, Surface, Elevated, SelectedRow                                                        style.Color
	Border, BorderStrong, BorderSubtle, TopHighlight, SpecularRim, HairlineDivider, ShadowAmbient style.Color
	SpecularRimTop, SpecularRimBottom, InsetShadow, MaskSolid                                     style.Color
	Scrim, ShadowColor                                                                            style.Color
	DarkroomCanvas, DarkroomSurface, DarkroomElevated, DarkroomBorder                             style.Color
	DarkroomText, DarkroomMuted, DarkroomBadgeBg                                                  style.Color
	BorderFocused, BorderSelected, BorderDisabled                                                 style.Color
	ElementBg, ElementHover, ElementActive, ElementSelected, ElementDisabled                      style.Color
	GhostHover, GhostActive, GhostSelected                                                        style.Color
	Text, TextMuted, TextPlaceholder, TextDisabled                                                style.Color
	Accent, AccentHover, AccentText                                                               style.Color
	DropTargetBg, DropTargetBorder                                                                style.Color
	Success, Warning, Danger                                                                      style.Color
	RailBackground, SidebarBackground                                                             style.Color
	CardBackground, CardBorder                                                                    style.Color
	SuccessBg, SuccessText, WarningBg, WarningText, DangerBg, DangerText, NeutralBg, NeutralText  style.Color
	AccentSoftBg, InfoBg, InfoText, CodeBg                                                        style.Color
	Spacing4, Spacing8, Spacing12, Spacing16, Spacing24, Spacing32, Spacing48                     int
	TextPage, TextSection, TextBody, TextMeta, TextData                                           int
	IconSm, IconMd, IconLg, IconBoxSize                                                           int
	ButtonHeight, InputHeight, RowHeight                                                          int
	ControlRadius, PanelRadius, DialogRadius, PillRadius                                          int
}

// ConcentricRadius computes the optically matched inner corner radius for a child
// inset by pad DIPs inside a container with radius outer: max(2, outer - pad),
// or 0 when outer <= 0.
func ConcentricRadius(outer, pad float32) float32 {
	if outer <= 0 {
		return 0
	}
	if pad < 0 {
		pad = 0
	}
	r := outer - pad
	if r < 2 {
		return 2
	}
	return r
}

// InnerRadius returns ConcentricRadius for integer outer radius and inset padding tokens.
func (t Tokens) InnerRadius(outer, pad int) float32 {
	return ConcentricRadius(float32(outer), float32(pad))
}

// InnerControlRadius returns the concentric radius nested inside ControlRadius by pad.
func (t Tokens) InnerControlRadius(pad int) float32 {
	return ConcentricRadius(float32(t.ControlRadius), float32(pad))
}

// InnerPanelRadius returns the concentric radius nested inside PanelRadius by pad.
func (t Tokens) InnerPanelRadius(pad int) float32 {
	return ConcentricRadius(float32(t.PanelRadius), float32(pad))
}

// InnerDialogRadius returns the concentric radius nested inside DialogRadius by pad.
func (t Tokens) InnerDialogRadius(pad int) float32 {
	return ConcentricRadius(float32(t.DialogRadius), float32(pad))
}

func scaleToken(base int, scale float32, minVal int) int {
	if scale <= 0 || scale == 1 {
		return base
	}
	v := int(float32(base)*scale + 0.5)
	if v < minVal {
		v = minVal
	}
	return v
}

// scaleGridToken scales a base spacing/layout token and snaps it to the 4px grid.
func scaleGridToken(base int, scale float32, minVal int) int {
	v := base
	if scale > 0 && scale != 1 {
		v = int(float32(base)*scale + 0.5)
	}
	v = ((v + 2) / 4) * 4
	if v < minVal {
		v = minVal
	}
	return v
}

// TokensFor returns the full design token set for an explicit preset, dark flag,
// and Liquid Glass toggle. Typography, icons, and control heights scale together
// from EffectiveScale() so fonts and icons always stay proportional across monitors.
func TokensFor(preset string, dark, liquidGlass bool) Tokens {
	p := normalizePreset(preset)
	scale := EffectiveScale()
	density := ActiveDensity()
	sp8, sp12, sp16, sp24, sp32, sp48 := 8, 12, 16, 24, 32, 48
	btnH, inpH, rowH := 32, 32, 36
	switch density {
	case DensityCompact:
		sp8, sp12, sp16, sp24, sp32, sp48 = 4, 8, 12, 20, 24, 40
		btnH, inpH, rowH = 28, 28, 32
	case DensityComfortable:
		sp8, sp12, sp16, sp24, sp32, sp48 = 12, 16, 20, 28, 36, 56
		btnH, inpH, rowH = 36, 36, 40
	}
	t := Tokens{
		Preset:        p,
		Density:       density,
		LiquidGlass:   liquidGlass,
		Dark:          dark,
		Spacing4:      4,
		Spacing8:      scaleGridToken(sp8, scale, 4),
		Spacing12:     scaleGridToken(sp12, scale, 8),
		Spacing16:     scaleGridToken(sp16, scale, 12),
		Spacing24:     scaleGridToken(sp24, scale, 16),
		Spacing32:     scaleGridToken(sp32, scale, 24),
		Spacing48:     scaleGridToken(sp48, scale, 36),
		TextPage:      scaleToken(26, scale, 20),
		TextSection:   scaleToken(18, scale, 15),
		TextBody:      scaleToken(15, scale, 13),
		TextData:      scaleToken(14, scale, 12),
		TextMeta:      scaleToken(13, scale, 11),
		IconSm:        scaleToken(16, scale, 14),
		IconMd:        scaleToken(18, scale, 16),
		IconLg:        scaleToken(20, scale, 18),
		IconBoxSize:   scaleGridToken(24, scale, 24),
		ButtonHeight:  scaleGridToken(btnH, scale, 28),
		InputHeight:   scaleGridToken(inpH, scale, 28),
		RowHeight:     scaleGridToken(rowH, scale, 28),
		ControlRadius: 6,
		PanelRadius:   12,
		DialogRadius:  14,
		PillRadius:    999,
	}

	switch p {
	case PresetWarm:
		if dark {
			t.Canvas, t.Surface, t.Elevated = style.Hex("#171614"), style.Hex("#1e1d1a"), style.Hex("#242320")
			t.SelectedRow = style.Hex("#2c2a25")
			t.Border, t.BorderStrong = style.Hex("#37352f"), style.Hex("#4a473f")
			t.Text, t.TextMuted = style.Hex("#f2efe9"), style.Hex("#a9a49a")
			t.Accent, t.AccentHover, t.AccentText = style.Hex("#f2efe9"), style.Hex("#ffffff"), style.Hex("#171614")
			t.Success, t.Warning, t.Danger = style.Hex("#65c996"), style.Hex("#eab354"), style.Hex("#e79a9c")
			t.RailBackground, t.SidebarBackground = t.Canvas, t.Canvas
		} else {
			t.Canvas, t.Surface, t.Elevated = style.Hex("#f7f6f3"), style.Hex("#ffffff"), style.Hex("#faf9f7")
			t.SelectedRow = style.Hex("#edeae3")
			t.Border, t.BorderStrong = style.Hex("#e7e3db"), style.Hex("#d6d0c5")
			t.Text, t.TextMuted = style.Hex("#1c1b18"), style.Hex("#5f5a52")
			t.Accent, t.AccentHover, t.AccentText = style.Hex("#262420"), style.Hex("#1c1b18"), style.Hex("#ffffff")
			t.Success, t.Warning, t.Danger = style.Hex("#2f7a4f"), style.Hex("#b8670e"), style.Hex("#a3373a")
			t.RailBackground, t.SidebarBackground = style.Hex("#f1efea"), style.Hex("#f1efea")
		}
	case PresetZinc:
		if dark {
			t.Canvas, t.Surface, t.Elevated = style.Hex("#0f1115"), style.Hex("#16181e"), style.Hex("#1e2129")
			t.SelectedRow = style.Hex("#262a34")
			t.Border, t.BorderStrong = style.Hex("#262a35"), style.Hex("#383e4d")
			t.Text, t.TextMuted = style.Hex("#f3f4f6"), style.Hex("#9ca3af")
			t.Accent, t.AccentHover, t.AccentText = style.Hex("#e5e7eb"), style.Hex("#f3f4f6"), style.Hex("#0f1115")
			t.Success, t.Warning, t.Danger = style.Hex("#65c996"), style.Hex("#f0a52b"), style.Hex("#ed939b")
			t.RailBackground, t.SidebarBackground = style.Hex("#0c0d10"), style.Hex("#12141a")
		} else {
			t.Canvas, t.Surface, t.Elevated = style.Hex("#f4f5f7"), style.Hex("#ffffff"), style.Hex("#eceef2")
			t.SelectedRow = style.Hex("#e5e7ec")
			t.Border, t.BorderStrong = style.Hex("#e2e5ec"), style.Hex("#cbd0da")
			t.Text, t.TextMuted = style.Hex("#111827"), style.Hex("#5c6370")
			t.Accent, t.AccentHover, t.AccentText = style.Hex("#1f2430"), style.Hex("#111827"), style.Hex("#ffffff")
			t.Success, t.Warning, t.Danger = style.Hex("#18794e"), style.Hex("#c87010"), style.Hex("#c03641")
			t.RailBackground, t.SidebarBackground = style.Hex("#eff1f4"), style.Hex("#f1f2f5")
		}
	default: // PresetPaper (C1): monochrome graphite paper + instrument amber signal
		if dark {
			t.Canvas, t.Surface, t.Elevated = style.Hex("#111214"), style.Hex("#17181b"), style.Hex("#202226")
			t.SelectedRow = style.Hex("#282b31")
			t.Border, t.BorderStrong = style.Hex("#272a30"), style.Hex("#3a3e47")
			t.Text, t.TextMuted = style.Hex("#f4f4f5"), style.Hex("#9a9ca6")
			t.Accent, t.AccentHover, t.AccentText = style.Hex("#f4f4f5"), style.Hex("#e4e4e7"), style.Hex("#111214")
			t.Success, t.Warning, t.Danger = style.Hex("#65c996"), style.Hex("#f0a52b"), style.Hex("#f08e96")
			t.RailBackground, t.SidebarBackground = style.Hex("#0d0e10"), style.Hex("#131417")
		} else {
			t.Canvas, t.Surface, t.Elevated = style.Hex("#ffffff"), style.Hex("#ffffff"), style.Hex("#f4f4f5")
			t.SelectedRow = style.Hex("#eaeaef")
			t.Border, t.BorderStrong = style.Hex("#e4e4e7"), style.Hex("#d4d4d8")
			t.Text, t.TextMuted = style.Hex("#18181b"), style.Hex("#6b6b73")
			t.Accent, t.AccentHover, t.AccentText = style.Hex("#18181b"), style.Hex("#27272a"), style.Hex("#ffffff")
			t.Success, t.Warning, t.Danger = style.Hex("#16794b"), style.Hex("#c87010"), style.Hex("#c23643")
			t.RailBackground, t.SidebarBackground = style.Hex("#f7f7f8"), style.Hex("#f8f8fa")
		}
	}
	return aliases(t)
}

// LightTokens returns Tokens for the active preset in light mode.
func LightTokens() Tokens {
	p, g := ActiveLook()
	return TokensFor(p, false, g)
}

// DarkTokens returns Tokens for the active preset in dark mode.
func DarkTokens() Tokens {
	p, g := ActiveLook()
	return TokensFor(p, true, g)
}

func aliases(t Tokens) Tokens {
	t.CardBackground, t.CardBorder = t.Elevated, t.Border
	t.DarkroomCanvas = style.Hex("#0b0c0e")
	t.DarkroomSurface = style.Hex("#141518")
	t.DarkroomElevated = style.Hex("#1d1f24")
	t.DarkroomBorder = style.RGBA(255, 255, 255, 0.10)
	t.DarkroomText = style.Hex("#f4f4f5")
	t.DarkroomMuted = style.Hex("#9a9ca6")
	t.DarkroomBadgeBg = style.RGBA(11, 12, 14, 0.72)
	if t.Dark {
		t.BorderSubtle = style.RGBA(255, 255, 255, 0.08)
		t.TopHighlight = style.RGBA(255, 255, 255, 0.07)
		t.SpecularRim = style.RGBA(255, 255, 255, 0.08)
		t.SpecularRimTop = style.RGBA(255, 253, 248, 0.15)
		t.SpecularRimBottom = style.RGBA(255, 255, 255, 0.03)
		t.InsetShadow = style.RGBA(0, 0, 0, 0.48)
		t.HairlineDivider = style.RGBA(255, 255, 255, 0.08)
		t.ShadowAmbient = style.RGBA(0, 0, 0, 0.36)
		t.Scrim = style.RGBA(0, 0, 0, 0.56)
		t.ShadowColor = style.RGBA(0, 0, 0, 0.50)
		t.ElementBg = t.Elevated
		t.ElementHover = t.SelectedRow
		t.ElementActive = t.BorderStrong.Alpha(0.55)
		t.ElementSelected = t.SelectedRow
		t.ElementDisabled = t.Elevated.Alpha(0.45)
		t.GhostHover = style.RGBA(255, 255, 255, 0.06)
		t.GhostActive = style.RGBA(255, 255, 255, 0.11)
		t.GhostSelected = t.Accent.Alpha(0.18)
		t.TextPlaceholder = t.TextMuted.Alpha(0.72)
		t.TextDisabled = t.TextMuted.Alpha(0.48)
		t.DropTargetBg = t.Accent.Alpha(0.16)
		t.DropTargetBorder = t.Accent.Alpha(0.75)
	} else {
		t.BorderSubtle = t.Border.Alpha(0.65)
		t.TopHighlight = style.Transparent
		t.SpecularRim = style.RGBA(255, 255, 255, 0.65)
		t.SpecularRimTop = style.RGBA(255, 255, 255, 0.85)
		t.SpecularRimBottom = t.Border.Alpha(0.75)
		t.InsetShadow = style.RGBA(15, 23, 42, 0.09)
		t.HairlineDivider = t.Border.Alpha(0.55)
		t.ShadowAmbient = style.RGBA(15, 23, 42, 0.08)
		t.Scrim = style.RGBA(0, 0, 0, 0.28)
		t.ShadowColor = style.RGBA(0, 0, 0, 0.18)
		t.ElementBg = t.Elevated
		t.ElementHover = t.SelectedRow
		t.ElementActive = t.BorderStrong.Alpha(0.42)
		t.ElementSelected = t.SelectedRow
		t.ElementDisabled = t.Elevated.Alpha(0.55)
		t.GhostHover = style.RGBA(15, 23, 42, 0.045)
		t.GhostActive = style.RGBA(15, 23, 42, 0.085)
		t.GhostSelected = t.Accent.Alpha(0.12)
		t.TextPlaceholder = t.TextMuted.Alpha(0.75)
		t.TextDisabled = t.TextMuted.Alpha(0.45)
		t.DropTargetBg = t.Accent.Alpha(0.10)
		t.DropTargetBorder = t.Accent.Alpha(0.65)
	}
	t.MaskSolid = style.RGB(0, 0, 0)
	t.BorderFocused = t.Accent
	t.BorderSelected = t.Accent
	t.BorderDisabled = t.BorderSubtle
	t.SuccessBg, t.SuccessText = t.Surface, t.Success
	t.WarningBg, t.WarningText = t.Surface, t.Warning
	t.DangerBg, t.DangerText = t.Surface, t.Danger
	t.NeutralBg, t.NeutralText = t.Surface, t.TextMuted
	t.AccentSoftBg = t.SelectedRow
	t.InfoBg, t.InfoText = t.Elevated, t.Accent
	t.CodeBg = t.Elevated
	return t
}

// PaintCanvasBackground paints a clean, crisp neutral editorial canvas without distracting tints.
func PaintCanvasBackground(el ui.Element, tok Tokens) ui.Element {
	return el.Background(tok.Canvas)
}

// ApplyChromeGlass equips top bars with crisp frosted surface without glass-on-glass washout.
func ApplyChromeGlass(el ui.Element, tok Tokens, interactive bool) ui.Element {
	if tok.LiquidGlass && !isMobileFastSurface() {
		if tok.Dark {
			// In dark mode, Avoid glass.Regular lifting dark pixels to gray; use deep smoked Clear glass.
			return el.Material(glass.Glass{
				Style:       glass.Clear,
				Tint:        style.RGBA(20, 22, 28, 0.86),
				Interactive: interactive,
			})
		}
		return el.Material(glass.Glass{
			Style:       glass.Regular,
			Tint:        tok.Surface.Alpha(0.76),
			Interactive: interactive,
		})
	}
	if tok.Dark {
		return el.Background(style.RGBA(20, 22, 28, 0.94))
	}
	return el.Background(tok.Surface.Alpha(0.95))
}

// ApplyCapsuleGlass gives Obsidian iOS 26 floating pills optimal Light/Dark contrast:
// On mobile (iOS/Android), uses single-pass lightweight frosted fill + 1px specular rim
// so 120Hz scrolling never stalls on per-frame multi-pass Metal blur; Desktop retains Liquid Glass.
func ApplyCapsuleGlass(el ui.Element, tok Tokens, interactive bool) ui.Element {
	if tok.Dark {
		el.Shadow(0, 10, 30, 0, style.RGBA(0, 0, 0, 0.56)).
			Border(1, style.RGBA(255, 255, 255, 0.14))
		if tok.LiquidGlass && !isMobileFastSurface() {
			return el.Material(glass.Glass{
				Style:       glass.Clear,
				Tint:        style.RGBA(24, 26, 33, 0.84),
				Interactive: interactive,
			})
		}
		return el.Background(style.RGBA(24, 26, 34, 0.92))
	}
	el.Shadow(0, 8, 28, 0, style.RGBA(0, 0, 0, 0.11)).
		Border(1, tok.Border)
	if tok.LiquidGlass && !isMobileFastSurface() {
		return el.Material(glass.Glass{
			Style:       glass.Regular,
			Tint:        tok.Surface.Alpha(0.76),
			Interactive: interactive,
		})
	}
	return el.Background(tok.Surface.Alpha(0.95))
}

// ApplyPanelGlass applies clean sheet/drawer surfaces (lightweight frosted surface on mobile).
func ApplyPanelGlass(el ui.Element, tok Tokens, clarity float32) ui.Element {
	if tok.LiquidGlass && !isMobileFastSurface() {
		if tok.Dark {
			return el.Material(glass.Glass{
				Style:   glass.Clear,
				Clarity: clarity,
				Tint:    style.RGBA(20, 22, 28, 0.92),
			})
		}
		return el.Material(glass.Glass{
			Style:   glass.Regular,
			Clarity: clarity,
			Tint:    tok.Surface.Alpha(0.86),
		})
	}
	if tok.Dark {
		return el.Background(style.RGBA(20, 22, 28, 0.96))
	}
	return el.Background(tok.Surface.Alpha(0.97))
}

// ApplyAccentGlass gives primary CTA buttons a clean tinted finish.
func ApplyAccentGlass(el ui.Element, tok Tokens, interactive bool) ui.Element {
	if tok.LiquidGlass && !isMobileFastSurface() {
		return el.Material(glass.Glass{
			Style:       glass.Regular,
			Tint:        tok.Accent.Alpha(0.88),
			Interactive: interactive,
		})
	}
	return el.Background(tok.Accent)
}

// GetTokens returns the painter tokens matching the frame's appearance.
func GetTokens(t *ui.Theme) Tokens {
	if t != nil && t.Dark {
		return DarkTokens()
	}
	return LightTokens()
}

// LightPalette is the AsterLab light theme for the active look.
func LightPalette() *ui.Theme {
	p, g := ActiveLook()
	return PaletteFor(p, false, g)
}

// DarkPalette is the AsterLab dark theme for the active look.
func DarkPalette() *ui.Theme {
	p, g := ActiveLook()
	return PaletteFor(p, true, g)
}

// Palette returns the AsterLab palette for the given appearance.
func Palette(dark bool) *ui.Theme {
	if dark {
		return DarkPalette()
	}
	return LightPalette()
}

// PaletteFor constructs a *ui.Theme for the specified preset, dark mode, and glass toggle.
func PaletteFor(preset string, dark, liquidGlass bool) *ui.Theme {
	return applyTokens(TokensFor(preset, dark, liquidGlass))
}

// Window is the theme function Onevra's shells and Apply take: it follows the
// desktop's appearance, OS text scale, in-app zoom, and higher-contrast preference
// with a single unified scale factor (zero double-scaling).
func Window() *ui.Theme {
	c := ui.Current()
	p := c.Preferences()
	if p.TextScale > 0 {
		SetSystemTextScale(p.TextScale)
	} else {
		SetSystemTextScale(1.0)
	}
	t := Palette(c.Theme().Dark)
	if p.HighContrast {
		t.Border = t.Border.Mix(t.Text, 0.45)
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
		t.Scrollbar = t.Scrollbar.Alpha(1.6)
	}
	return t
}

// Apply installs the AsterLab palette for the current frame. Call it at the
// start of a root content builder that is not inside an Onevra shell.
func Apply() { c := ui.Current(); c.SetTheme(Window()) }

// CategoricalPalette returns the 8-color accessible scientific categorical palette
// for distinguishing samples, replicates, orthogonal plate factors, and groups.
func CategoricalPalette(dark bool) []style.Color {
	if dark {
		return []style.Color{
			style.Hex("#6b9cff"), // Cobalt
			style.Hex("#72c997"), // Emerald
			style.Hex("#e3b354"), // Amber
			style.Hex("#b28dff"), // Violet
			style.Hex("#f07c8b"), // Coral
			style.Hex("#57c5c2"), // Teal
			style.Hex("#8c9ae8"), // Indigo
			style.Hex("#d6986a"), // Terracotta
		}
	}
	return []style.Color{
		style.Hex("#3b6fd8"), // Cobalt
		style.Hex("#2f7a4f"), // Emerald
		style.Hex("#c47f17"), // Amber
		style.Hex("#7a49c4"), // Violet
		style.Hex("#c94a5a"), // Coral
		style.Hex("#1b8a88"), // Teal
		style.Hex("#5d6bb8"), // Indigo
		style.Hex("#9e6235"), // Terracotta
	}
}

// CategoricalColor maps an arbitrary label deterministically onto CategoricalPalette.
func CategoricalColor(key string, dark bool) style.Color {
	palette := CategoricalPalette(dark)
	if len(palette) == 0 {
		return GetTokens(Palette(dark)).Accent
	}
	idx := 0
	for _, r := range key {
		idx = (idx*31 + int(r)) % len(palette)
	}
	if idx < 0 {
		idx = -idx
	}
	return palette[idx]
}

// WellRoleColor returns the semantic scientific color for well control roles.
func WellRoleColor(role string, dark bool) style.Color {
	tok := GetTokens(Palette(dark))
	palette := CategoricalPalette(dark)
	switch role {
	case "sample":
		return palette[0]
	case "standard":
		return palette[2]
	case "positive_control":
		return tok.Success
	case "negative_control":
		return palette[5]
	case "vehicle":
		return palette[6]
	case "ntc":
		return tok.Danger
	case "blank":
		return tok.BorderStrong
	default:
		return tok.Accent
	}
}

// GradientRampColor returns a monotonic light-to-dark scientific sequential color
// along [0, 1] (used by plate concentration / numeric factor layers).
func GradientRampColor(tNorm float64, dark bool) style.Color {
	if tNorm < 0 {
		tNorm = 0
	}
	if tNorm > 1 {
		tNorm = 1
	}
	// Low -> High concentration: pale misty slate to deep scientific cobalt.
	if dark {
		lo := style.Hex("#1e293b")
		hi := style.Hex("#60a5fa")
		// TODO(mygo 1.0): .Mix is not in 1.0: see docs/ui/migration.md
		return lo.Mix(hi, float32(tNorm))
	}
	lo := style.Hex("#dbeafe")
	hi := style.Hex("#1d4ed8")
	return lo.Mix(hi, float32(tNorm))
}

// LightTheme and DarkTheme install a fixed appearance, for isolated studios.
func LightTheme() *ui.Theme { return LightPalette() }

func DarkTheme() *ui.Theme { return DarkPalette() }

func applyTokens(c Tokens) *ui.Theme {
	t := onevra.Palette(c.Dark)
	t.Background, t.Surface, t.SurfaceHover, t.SurfacePressed = c.Canvas, c.Surface, c.Elevated, c.SelectedRow
	t.Border, t.Text, t.TextMuted = c.Border, c.Text, c.TextMuted
	t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = c.Accent, c.AccentHover, c.AccentHover, c.AccentText
	t.Danger, t.Warning, t.Success = c.Danger, c.Warning, c.Success
	t.Selection = c.Accent.Alpha(.18)
	t.Focus = c.Accent.Alpha(.55)
	t.Scrollbar = c.Text.Alpha(.28)
	t.FocusRingWidth, t.FocusRingOffset = 2, 1
	t.Radius = float32(c.ControlRadius)
	if c.TextBody > 0 {
		t.FontSize = float32(c.TextBody)
		t.Spacing = max(3.5, min(6.0, 4.0*EffectiveScale()))
	} else {
		t.Spacing = 4
	}
	return t
}
