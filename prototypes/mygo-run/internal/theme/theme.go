// Package theme is AsterLab's visual system, backed by github.com/LLLin000/AsterUI/tokens.
// It preserves AsterLab-specific helpers (PresetObsidian alias, AccessibilityPrefs,
// WellRoleColor, Window/Apply, and brand_logo) while delegating all design tokens
// and surface styles to AsterUI.
package theme

import (
	"strings"

	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Tokens embeds AsterUI's monochrome paper design token set and adds AsterLab's
// calibrated Darkroom photo-inspection surface tokens.
type Tokens struct {
	tokens.Tokens
	DarkroomCanvas   s.Color
	DarkroomSurface  s.Color
	DarkroomElevated s.Color
	DarkroomBorder   s.Color
	DarkroomText     s.Color
	DarkroomMuted    s.Color
	DarkroomBadgeBg  s.Color
}

func withDarkroom(t tokens.Tokens) Tokens {
	if t.Preset == PresetDarkroom {
		return Tokens{
			Tokens:           t,
			DarkroomCanvas:   s.Hex("#000000"),
			DarkroomSurface:  s.Hex("#0C0C0C"),
			DarkroomElevated: s.Hex("#141414"),
			DarkroomBorder:   s.RGBA(255, 255, 255, 0.065),
			DarkroomText:     s.Hex("#C4C4C4"),
			DarkroomMuted:    s.Hex("#737373"),
			DarkroomBadgeBg:  s.RGBA(12, 12, 12, 0.86),
		}
	}
	return Tokens{
		Tokens:           t,
		DarkroomCanvas:   s.Hex("#0b0c0e"),
		DarkroomSurface:  s.Hex("#141518"),
		DarkroomElevated: s.Hex("#1d1f24"),
		DarkroomBorder:   s.RGBA(255, 255, 255, 0.10),
		DarkroomText:     s.Hex("#f4f4f5"),
		DarkroomMuted:    s.Hex("#9a9ca6"),
		DarkroomBadgeBg:  s.RGBA(11, 12, 14, 0.72),
	}
}

func normalizePreset(preset string) string {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case PresetWarm:
		return PresetWarm
	case PresetAmber:
		return PresetAmber
	case PresetZinc:
		return PresetZinc
	case PresetDarkroom:
		return PresetDarkroom
	default:
		return PresetPaper
	}
}

const (
	PresetPaper    = tokens.PresetPaper
	PresetObsidian = tokens.PresetPaper // Deprecated alias kept for source compatibility
	PresetWarm     = tokens.PresetWarm
	PresetAmber    = tokens.PresetAmber
	PresetZinc     = tokens.PresetZinc
	PresetDarkroom = tokens.PresetDarkroom

	DensityCompact     = tokens.DensityCompact
	DensityDefault     = tokens.DensityDefault
	DensityComfortable = tokens.DensityComfortable
)

// ParseHexColor parses a #RGB, #RRGGBB, or #RRGGBBAA color string cleanly.
func ParseHexColor(raw string) (s.Color, bool) {
	return tokens.ParseHexColor(raw)
}

// MixColor linearly interpolates between two registered theme colors in sRGB space.
func MixColor(c0, c1 s.Color, frac float32) s.Color {
	return tokens.MixColor(c0, c1, frac)
}

// SetActiveLook configures the active surface preset ("paper" | "warm" | "amber" | "zinc" | "darkroom")
// and whether MyGo Liquid Glass refractive surfaces are active.
func SetActiveLook(preset string, liquidGlass bool) {
	tokens.SetActiveLook(preset, liquidGlass)
}

// ActiveLook returns the currently active theme preset and Liquid Glass toggle.
func ActiveLook() (preset string, liquidGlass bool) {
	return tokens.ActiveLook()
}

// SetAccessibilityPrefs configures user-selected in-app text scale (0 = follow OS)
// and reduced motion preference, immediately syncing motion tokens.
func SetAccessibilityPrefs(textScale float32, reduceMotion bool) {
	tokens.SetTextScale(textScale)
	motion.SetReduceMotion(reduceMotion)
	applyMotionPreference(reduceMotion)
}

// AccessibilityPrefs returns the currently active in-app text scale and reduce-motion flag.
func AccessibilityPrefs() (textScale float32, reduceMotion bool) {
	return tokens.TextScale(), motion.ReducedMotionEnabled()
}

// SetSystemTextScale records the OS accessibility text scale reported by MyGo.
func SetSystemTextScale(scale float32) {
	tokens.SetSystemTextScale(scale)
}

// EffectiveScale returns the single unified UI scale factor applied consistently.
func EffectiveScale() float32 {
	return tokens.EffectiveScale()
}

// NormalizeDensity normalizes UI density string to compact | default | comfortable.
func NormalizeDensity(density string) string {
	return tokens.NormalizeDensity(density)
}

// SetActiveDensity updates the global active UI spacing density tier.
func SetActiveDensity(density string) {
	tokens.SetActiveDensity(density)
}

// ActiveDensity returns the active UI spacing density tier.
func ActiveDensity() string {
	return tokens.ActiveDensity()
}

// ConcentricRadius returns max(2, outer - pad), or 0 when outer <= 0.
func ConcentricRadius(outer, pad float32) float32 {
	return tokens.ConcentricRadius(outer, pad)
}

// TokensFor returns the full design token set for an explicit preset, dark flag, and glass toggle.
func TokensFor(preset string, dark, liquidGlass bool) Tokens {
	return withDarkroom(tokens.TokensFor(preset, dark, liquidGlass))
}

// LightTokens returns the active light-mode design tokens.
func LightTokens() Tokens {
	return withDarkroom(tokens.LightTokens())
}

// DarkTokens returns the active dark-mode design tokens.
func DarkTokens() Tokens {
	return withDarkroom(tokens.DarkTokens())
}

// PaintCanvasBackground paints a clean, crisp neutral editorial canvas.
func PaintCanvasBackground(el ui.Element, tok Tokens) ui.Element {
	el.Style(tokens.CanvasStyle(tok.Tokens))
	return el
}

// ApplyChromeGlass equips top bars with crisp frosted surface without glass-on-glass washout.
func ApplyChromeGlass(el ui.Element, tok Tokens, interactive bool) ui.Element {
	return tokens.ApplyChromeGlass(el, tok.Tokens, interactive)
}

// ApplyCapsuleGlass gives floating pills optimal Light/Dark contrast.
func ApplyCapsuleGlass(el ui.Element, tok Tokens, interactive bool) ui.Element {
	return tokens.ApplyCapsuleGlass(el, tok.Tokens, interactive)
}

// ApplyPanelGlass applies clean sheet/drawer surfaces.
func ApplyPanelGlass(el ui.Element, tok Tokens, clarity float32) ui.Element {
	return tokens.ApplyPanelGlass(el, tok.Tokens, clarity)
}

// ApplyComposerFrost paints an opaque-leaning frosted surface for open writing
// and reading surfaces ("what you write in reads as a surface; folded it is glass").
func ApplyComposerFrost(el ui.Element, tok Tokens) ui.Element {
	return tokens.ApplyComposerFrost(el, tok.Tokens)
}

// DropletRect describes a rounded rectangle along a liquid-droplet spring trajectory.
type DropletRect = motion.DropletRect

// SampleDroplet samples Tern's 3-edge asymmetric liquid-droplet spring physics at 120 Hz.
func SampleDroplet(from, to DropletRect, open bool) ([]DropletRect, float64) {
	return motion.SampleDroplet(from, to, open)
}

// Droplet glide spring presets matching Tern's glide.rs.
var (
	GlideSmooth = motion.GlideSmooth
	GlideSnappy = motion.GlideSnappy
	GlideHeavy  = motion.GlideHeavy
)

// ApplyAccentGlass gives primary CTA buttons a clean tinted finish.
func ApplyAccentGlass(el ui.Element, tok Tokens, interactive bool) ui.Element {
	return tokens.ApplyAccentGlass(el, tok.Tokens, interactive)
}

// ScrollEdgeKind selects the position and frost mode of ApplyScrollEdgeGlass.
type ScrollEdgeKind = tokens.ScrollEdgeKind

const (
	ScrollEdgeTopSoft    = tokens.ScrollEdgeTopSoft
	ScrollEdgeBottomSoft = tokens.ScrollEdgeBottomSoft
	ScrollEdgeTopHard    = tokens.ScrollEdgeTopHard
	ScrollEdgeBottomHard = tokens.ScrollEdgeBottomHard
)

// NewLiquidGroup creates an optically merging Liquid Glass group container.
func NewLiquidGroup(tok Tokens, radius ...float32) *glass.GroupElement {
	return tokens.NewLiquidGroup(tok.Tokens, radius...)
}

// ApplyLiquidGroup equips a container with a unified Liquid Glass group surface.
func ApplyLiquidGroup(el ui.Element, tok Tokens) ui.Element {
	return tokens.ApplyLiquidGroup(el, tok.Tokens)
}

// ApplyScrollEdgeGlass equips an absolute overlay strip with progressive scroll-edge glass.
func ApplyScrollEdgeGlass(el ui.Element, tok Tokens, edge ...ScrollEdgeKind) ui.Element {
	return tokens.ApplyScrollEdgeGlass(el, tok.Tokens, edge...)
}

// ApplyLiquidCard equips an interactive card with specular rim and Oklab spring hover/press.
func ApplyLiquidCard(el ui.Element, tok Tokens) ui.Element {
	return tokens.ApplyLiquidCard(el, tok.Tokens)
}

// ApplyCeramicSheet styles the floating primary ceramic paper sheet inside the translucent frame.
func ApplyCeramicSheet(el ui.Element, tok Tokens) ui.Element {
	return tokens.ApplyCeramicSheet(el, tok.Tokens)
}

// ApplyFluidFloatingBar styles a floating Apple Liquid Glass command capsule/bar.
func ApplyFluidFloatingBar(el ui.Element, tok Tokens, interactive bool) ui.Element {
	return tokens.ApplyFluidFloatingBar(el, tok.Tokens, interactive)
}

// LiquidSurfaceTransition drives fluid Oklab spring interpolation for Liquid Glass interactive surfaces.
func LiquidSurfaceTransition() s.Attr {
	return motion.LiquidSurfaceTransition()
}

// LiquidCapsuleTransition drives Liquid Glass shared-element capsule morphing.
func LiquidCapsuleTransition(matchKey string) s.Attr {
	return motion.LiquidCapsuleTransition(matchKey)
}

// LiquidLens drives mercury-like shared-element active-indicator morphing across tabs/modes/segments.
func LiquidLens(matchKey string) s.Attr {
	return motion.LiquidLens(matchKey)
}

// LiquidPanelTransition drives spring enter/exit transitions for expandable Liquid Glass panels.
func LiquidPanelTransition() s.Attr {
	return motion.LiquidPanelTransition()
}

// LiquidDrawerTransition drives smooth spring transitions for side drawers.
func LiquidDrawerTransition() s.Attr {
	return motion.LiquidDrawerTransition()
}

// LiquidDialogTransition drives crisp spring scale+fade enter/exit transitions for modal dialogs.
func LiquidDialogTransition() s.Attr {
	return motion.LiquidDialogTransition()
}

// GetTokens returns the painter tokens matching the frame's appearance.
func GetTokens(t *ui.Theme) Tokens {
	return withDarkroom(tokens.GetTokens(t))
}

// LightPalette is the AsterLab light theme for the active look.
func LightPalette() *ui.Theme {
	return tokens.LightTheme()
}

// DarkPalette is the AsterLab dark theme for the active look.
func DarkPalette() *ui.Theme {
	return tokens.DarkTheme()
}

// Palette returns the AsterLab palette for the given appearance.
func Palette(dark bool) *ui.Theme {
	return tokens.Theme(dark)
}

// PaletteFor constructs a *ui.Theme for the specified preset, dark mode, and glass toggle.
func PaletteFor(preset string, dark, liquidGlass bool) *ui.Theme {
	return tokens.ThemeFor(preset, dark, liquidGlass)
}

// Window builds a *ui.Theme matching the current window's appearance, OS text scale, and contrast.
func Window() *ui.Theme {
	return tokens.WindowTheme(ui.Current())
}

// Apply installs the AsterLab palette for the current window.
func Apply() {
	tokens.Apply(ui.Current())
}

// CategoricalPalette returns the 8-color accessible scientific categorical palette.
func CategoricalPalette(dark bool) []s.Color {
	return tokens.CategoricalPalette(dark)
}

// CategoricalColor maps an arbitrary label deterministically onto CategoricalPalette.
func CategoricalColor(key string, dark bool) s.Color {
	return tokens.CategoricalColor(key, dark)
}

// WellRoleColor returns the semantic scientific color for well control roles.
func WellRoleColor(role string, dark bool) s.Color {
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

// GradientRampColor returns a monotonic light-to-dark scientific sequential color along [0, 1].
func GradientRampColor(tNorm float64, dark bool) s.Color {
	return tokens.GradientRampColor(tNorm, dark)
}

// LightTheme and DarkTheme install a fixed appearance, for isolated studios.
func LightTheme() *ui.Theme { return LightPalette() }

func DarkTheme() *ui.Theme { return DarkPalette() }
