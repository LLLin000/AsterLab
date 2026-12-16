package theme

import (
	"time"

	"github.com/LLLin000/AsterUI/motion"
	"github.com/LLLin000/AsterUI/tokens"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SheetBackdropScale is the background canvas depth-recede scale when a mobile
// bottom sheet rises over the workspace.
const SheetBackdropScale = motion.SheetBackdropScale

var (
	instantMotion = ui.Animation{
		Duration: 1 * time.Millisecond,
		Ease:     ui.EaseOut,
		Oklab:    true,
	}

	MotionMicro         = motion.Micro
	MotionMicroFade     = motion.MicroFade
	MotionSnappy        = motion.Snappy
	MotionFluid         = motion.Fluid
	MotionHero          = motion.Hero
	MotionInstant       = motion.Instant
	MotionTouchPress    = motion.TouchPress
	MotionEffect        = motion.Effect
	MotionInline        = motion.Inline
	MotionDrawer        = motion.Drawer
	MotionPagePush      = motion.PagePush
	MotionSheet         = motion.Sheet
	MotionQuickPalette  = motion.QuickPalette
	MotionPopover       = motion.Popover
	MotionModal         = motion.Modal
	MotionLightbox      = motion.Lightbox
	MotionSheetBackdrop = motion.SheetBackdrop
)

func applyMotionPreference(reduce bool) {
	MotionMicro = motion.EffectiveWith(motion.Micro, reduce)
	MotionMicroFade = motion.EffectiveWith(motion.MicroFade, reduce)
	MotionSnappy = motion.EffectiveWith(motion.Snappy, reduce)
	MotionFluid = motion.EffectiveWith(motion.Fluid, reduce)
	MotionHero = motion.EffectiveWith(motion.Hero, reduce)
	MotionInstant = motion.EffectiveWith(motion.Instant, reduce)
	MotionTouchPress = motion.EffectiveWith(motion.TouchPress, reduce)
	MotionEffect = motion.EffectiveWith(motion.Effect, reduce)
	MotionInline = motion.EffectiveWith(motion.Inline, reduce)
	MotionDrawer = motion.EffectiveWith(motion.Drawer, reduce)
	MotionPagePush = motion.EffectiveWith(motion.PagePush, reduce)
	MotionSheet = motion.EffectiveWith(motion.Sheet, reduce)
	MotionQuickPalette = motion.EffectiveWith(motion.QuickPalette, reduce)
	MotionPopover = motion.EffectiveWith(motion.Popover, reduce)
	MotionModal = motion.EffectiveWith(motion.Modal, reduce)
	MotionLightbox = motion.EffectiveWith(motion.Lightbox, reduce)
	MotionSheetBackdrop = motion.EffectiveWith(motion.SheetBackdrop, reduce)
}

// ReducedMotionEnabled reports whether app-level reduced motion is active.
func ReducedMotionEnabled() bool {
	return motion.ReducedMotionEnabled()
}

func AccordionTransition() s.Attr              { return motion.AccordionTransition() }
func FloatingBarTransition() s.Attr            { return motion.FloatingBarTransition() }
func DialogSurfaceTransition() s.Attr          { return motion.DialogSurfaceTransition() }
func QuickPaletteTransition() s.Attr           { return motion.QuickPaletteTransition() }
func AnchoredPopoverTransition() s.Attr        { return motion.AnchoredPopoverTransition() }
func ModalDialogTransition() s.Attr            { return motion.ModalDialogTransition() }
func DarkroomLightboxTransition() s.Attr       { return motion.LightboxTransition() }
func ContactSheetCardTransition() s.Attr       { return motion.ContactSheetCardTransition() }
func SharedPillTransition(id any) s.Attr      { return motion.SharedPillTransition(id) }
func LiquidSplitTransition(id any) s.Attr     { return motion.LiquidSplitTransition(id) }
func HeroFlyTransition(id any) s.Attr         { return motion.HeroFlyTransition(id) }
func MobilePagePushTransition() s.Attr         { return motion.MobilePagePushTransition() }
func MobileOverlayFadeTransition() s.Attr      { return motion.MobileOverlayFadeTransition() }
func MobileTabOverviewTransition() s.Attr      { return motion.MobileTabOverviewTransition() }
func MobileInlineAccordionTransition() s.Attr  { return motion.MobileInlineAccordionTransition() }
func MobileComposerCardTransition() s.Attr     { return motion.MobileComposerCardTransition() }
func MobileDockCrossfadeTransition() s.Attr    { return motion.MobileDockCrossfadeTransition() }

func NumericRoll(numeric bool) ui.ContentTransition {
	if numeric {
		return motion.NumericRoll()
	}
	return motion.IconMorph()
}

func IconMorph() ui.ContentTransition { return motion.IconMorph() }

// ApplyTactilePress applies subtle physical :active press feedback to interactive controls.
func ApplyTactilePress(el ui.Element) ui.Element {
	el.Style(motion.TactilePress())
	return el
}

// ApplyMobileTouchPress applies 90ms EaseOut :active 0.97 press feedback for mobile touch controls.
func ApplyMobileTouchPress(el ui.Element) ui.Element {
	if ReducedMotionEnabled() {
		return el
	}
	el.Style(
		ui.Animate(&ui.Transition{
			Animation: MotionTouchPress,
			Pose:      true,
		}),
		s.Pressed(s.Scale(0.97)),
	)
	return el
}

// ApplySheetBackdropDepth applies depth-recede scale when a bottom sheet is open.
func ApplySheetBackdropDepth(el ui.Element, open bool) ui.Element {
	el.Style(motion.SheetBackdropDepth(open))
	return el
}

// ApplyTopLitBorder applies a top-lit specular border in dark mode and crisp border in light mode.
func ApplyTopLitBorder(el ui.Element, tok Tokens, width float32) ui.Element {
	el.Style(tokens.TopLitBorder(tok.Tokens, width))
	return el
}

// ApplyEdgeFadeX applies horizontal alpha mask feathering on enabled edges.
func ApplyEdgeFadeX(el ui.Element, _ Tokens, leftFade, rightFade bool) ui.Element {
	return motion.EdgeFadeX(el, leftFade, rightFade)
}

// ApplyEdgeFadeY applies vertical alpha mask feathering on enabled edges.
func ApplyEdgeFadeY(el ui.Element, _ Tokens, topFade, bottomFade bool) ui.Element {
	return motion.EdgeFadeY(el, topFade, bottomFade)
}

// ApplyRecessedWell applies subtle recessed inner depth.
func ApplyRecessedWell(el ui.Element, tok Tokens) ui.Element {
	el.Style(tokens.RecessedWellStyle(tok.Tokens))
	return el
}

// ApplyParentParallaxRecede shifts and dims the parent view when a child view is open.
func ApplyParentParallaxRecede(el ui.Element, childOpen bool) ui.Element {
	el.Style(motion.ParentParallaxRecede(childOpen))
	return el
}

// NewNudge creates a zero-resting Animated value for horizontal validation shake feedback.
func NewNudge() *ui.Animated { return motion.NewNudge() }

// TriggerNudge triggers a horizontal spring shake on a.
func TriggerNudge(a *ui.Animated) { motion.TriggerNudge(a) }

// NudgePose binds a horizontal nudge Animated value to an element via LivePose.
func NudgePose(a *ui.Animated) s.Attr { return motion.NudgePose(a) }
