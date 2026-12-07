package theme

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Global 4-tier motion tokens for AsterLab's tactile desktop workbench.
// Every spring preserves velocity on interruption, mixes colors in Oklab space,
// and automatically respects OS ReduceMotion preferences via mygo/ui.
var (
	baseMotionMicro = ui.Animation{
		Duration: 100 * time.Millisecond,
		Ease:     ui.EaseOut,
		Oklab:    true,
	}
	baseMotionMicroFade = ui.Animation{
		Duration:  110 * time.Millisecond,
		Ease:      ui.EaseOut,
		Oklab:     true,
		NonMotion: true,
	}
	baseMotionSnappy = ui.Animation{
		Spring: ui.SpringOptions{
			Duration: 160 * time.Millisecond,
			Bounce:   0,
		},
		Oklab: true,
	}
	baseMotionFluid = ui.Animation{
		Spring: ui.SpringOptions{
			Duration: 220 * time.Millisecond,
			Bounce:   0.04,
		},
		Oklab: true,
	}
	baseMotionHero = ui.Animation{
		Spring: ui.SpringOptions{
			Duration: 260 * time.Millisecond,
			Bounce:   0.03,
		},
		Oklab: true,
	}
	instantMotion = ui.Animation{
		Duration: 1 * time.Millisecond,
		Ease:     ui.EaseOut,
		Oklab:    true,
	}
	baseMotionInstant = ui.Animation{
		Duration: 60 * time.Millisecond,
		Ease:     ui.EaseOut,
		Oklab:    true,
	}

	// Mobile Motion System tokens (Spatial vs Effects dual-track).
	baseMotionTouchPress = ui.Animation{
		Duration: 90 * time.Millisecond,
		Ease:     ui.EaseOut,
		Oklab:    true,
	}
	baseMotionEffect = ui.Animation{
		Duration:  180 * time.Millisecond,
		Ease:      ui.EaseOut,
		Oklab:     true,
		NonMotion: true,
	}
	baseMotionInline = ui.Animation{
		Spring: ui.SpringOptions{
			Duration: 260 * time.Millisecond,
			Bounce:   0,
		},
		Oklab: true,
	}
	baseMotionDrawer = ui.Animation{
		Spring: ui.SpringOptions{
			Duration: 300 * time.Millisecond,
			Bounce:   0,
		},
		Oklab: true,
	}
	baseMotionPagePush = ui.Animation{
		Spring: ui.SpringOptions{
			Duration: 330 * time.Millisecond,
			Bounce:   0,
		},
		Oklab: true,
	}
	baseMotionSheet = ui.Animation{
		Spring: ui.SpringOptions{
			Duration: 340 * time.Millisecond,
			Bounce:   0.04,
		},
		Oklab: true,
	}

	// Spatial Emergence Motion tokens (frequency-aware & calibrated per surface distance).
	baseMotionQuickPalette = ui.Animation{
		Duration: 95 * time.Millisecond,
		Ease:     ui.EaseOut,
		Oklab:    true,
	}
	baseMotionPopover = ui.Animation{
		Spring: ui.SpringOptions{
			Duration: 150 * time.Millisecond,
			Bounce:   0,
		},
		Oklab: true,
	}
	baseMotionModal = ui.Animation{
		Spring: ui.SpringOptions{
			Duration: 190 * time.Millisecond,
			Bounce:   0.02,
		},
		Oklab: true,
	}
	baseMotionLightbox = ui.Animation{
		Spring: ui.SpringOptions{
			Duration: 220 * time.Millisecond,
			Bounce:   0,
		},
		Oklab: true,
	}
	baseMotionSheetBackdrop = ui.Animation{
		Spring: ui.SpringOptions{
			Duration: 340 * time.Millisecond,
			Bounce:   0,
		},
		Oklab: true,
	}

	// SheetBackdropScale is the background canvas depth-recede scale when a mobile
	// bottom sheet rises over the workspace.
	SheetBackdropScale = float32(0.94)

	// MotionInstant drives high-frequency hover/tab color snaps per the frequency-tiered motion law.
	MotionInstant = baseMotionInstant

	// MotionMicro drives immediate tactile press states (:active 0.97) and hover reveals.
	MotionMicro = baseMotionMicro

	// MotionMicroFade drives pure opacity/color shifts that remain smooth even under ReduceMotion.
	MotionMicroFade = baseMotionMicroFade

	// MotionSnappy is a critically damped spring (~160ms, zero overshoot) for magnetic
	// shared-layout pills, well Oklab dyeing, and crisp popover/bar entrances.
	MotionSnappy = baseMotionSnappy

	// MotionFluid is a gentle physical spring (~220ms, subtle 0.04 bounce) for accordion
	// height expand/collapse, liquid split drop-zone morphing, and numeric rolling wheels.
	MotionFluid = baseMotionFluid

	// MotionHero drives spatial continuity across larger distances (figure & plate lightbox zoom).
	MotionHero = baseMotionHero

	// MotionTouchPress drives mobile 90ms :active press feedback.
	MotionTouchPress = baseMotionTouchPress

	// MotionEffect drives pure opacity/scrim/color transitions (zero spatial overshoot, NonMotion).
	MotionEffect = baseMotionEffect

	// MotionInline drives mobile compact inline accordions and dock <-> edit bar crossfades.
	MotionInline = baseMotionInline

	// MotionDrawer drives symmetric 1:1 mobile drawer open/close settle springs.
	MotionDrawer = baseMotionDrawer

	// MotionPagePush drives full-screen mobile page push/pop transitions.
	MotionPagePush = baseMotionPagePush

	// MotionSheet drives mobile bottom sheets and tab overview spatial scaling.
	MotionSheet = baseMotionSheet

	// MotionQuickPalette drives ultra-snappy ~95ms ease-out emergence for high-frequency Ctrl+K / Search.
	MotionQuickPalette = baseMotionQuickPalette

	// MotionPopover drives crisp ~150ms critically damped anchored popover & menu emergence.
	MotionPopover = baseMotionPopover

	// MotionModal drives smooth ~190ms modal/dialog spring emergence.
	MotionModal = baseMotionModal

	// MotionLightbox drives calm ~220ms darkroom lightbox image emergence.
	MotionLightbox = baseMotionLightbox

	// MotionSheetBackdrop drives synchronized ~340ms background canvas depth-recede when a sheet rises.
	MotionSheetBackdrop = baseMotionSheetBackdrop
)

func applyMotionPreference(reduce bool) {
	if reduce {
		MotionInstant = instantMotion
		MotionMicro = instantMotion
		MotionSnappy = instantMotion
		MotionFluid = instantMotion
		MotionHero = instantMotion
		MotionTouchPress = instantMotion
		MotionInline = instantMotion
		MotionDrawer = instantMotion
		MotionPagePush = instantMotion
		MotionSheet = instantMotion
		MotionQuickPalette = instantMotion
		MotionPopover = instantMotion
		MotionModal = instantMotion
		MotionLightbox = instantMotion
		MotionSheetBackdrop = instantMotion
		return
	}
	MotionInstant = baseMotionInstant
	MotionMicro = baseMotionMicro
	MotionSnappy = baseMotionSnappy
	MotionFluid = baseMotionFluid
	MotionHero = baseMotionHero
	MotionTouchPress = baseMotionTouchPress
	MotionEffect = baseMotionEffect
	MotionInline = baseMotionInline
	MotionDrawer = baseMotionDrawer
	MotionPagePush = baseMotionPagePush
	MotionSheet = baseMotionSheet
	MotionQuickPalette = baseMotionQuickPalette
	MotionPopover = baseMotionPopover
	MotionModal = baseMotionModal
	MotionLightbox = baseMotionLightbox
	MotionSheetBackdrop = baseMotionSheetBackdrop
}

// ReducedMotionEnabled reports whether in-app reduced motion is active.
func ReducedMotionEnabled() bool {
	_, rm := AccessibilityPrefs()
	return rm
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// AccordionTransition smoothly expands and collapses list items, folder children,
// inline deviation inputs, and newly inserted document blocks without jarring layout jumps.
func AccordionTransition() ui.ElementTransition {
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionFluid,
		ExitDuration: 115 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Collapse: true, Opacity: 0, Y: -4},
		Exit:         &ui.Motion{Collapse: true, Opacity: 0, Y: -4},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// FloatingBarTransition lifts a contextual toolbar (such as the plate annotation bar)
// from 0.97 scale + 6px below, and tucks it away swiftly in 110ms when dismissed.
func FloatingBarTransition() ui.ElementTransition {
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionSnappy,
		ExitDuration: 110 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Collapse: true, Opacity: 0, Y: 6, Scale: 0.97},
		Exit:         &ui.Motion{Collapse: true, Opacity: 0, Y: 4, Scale: 0.98},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// DialogSurfaceTransition gives custom overlay surfaces an origin-grounded 0.96 -> 1.0 entrance
// and a fast 110ms exit (never scaling from 0).
func DialogSurfaceTransition() ui.ElementTransition {
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionSnappy,
		ExitDuration: 110 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0, Scale: 0.96, Y: 6},
		Exit:         &ui.Motion{Opacity: 0, Scale: 0.98, Y: 4},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
func reducedFadeTransition(exit time.Duration, anim *ui.Animation) ui.ElementTransition {
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    anim,
		ExitDuration: exit,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0},
		Exit:         &ui.Motion{Opacity: 0},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// QuickPaletteTransition drives ultra-snappy ~95ms emergence for high-frequency
// Ctrl+K command palette and global search overlays with zero cognitive tax.
func QuickPaletteTransition() ui.ElementTransition {
	if ReducedMotionEnabled() {
		return reducedFadeTransition(75*time.Millisecond, &MotionMicroFade)
	}
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionQuickPalette,
		ExitDuration: 75 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0, Scale: 0.98, Y: -4},
		Exit:         &ui.Motion{Opacity: 0, Scale: 0.99, Y: -2},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// AnchoredPopoverTransition drives crisp ~150ms anchored emergence with 6px directional
// slide (automatically mirrored via Flip when flipped above an anchor) and 0.96 -> 1.0 scale.
func AnchoredPopoverTransition() ui.ElementTransition {
	if ReducedMotionEnabled() {
		return reducedFadeTransition(80*time.Millisecond, &MotionMicroFade)
	}
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionPopover,
		ExitDuration: 105 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0, Scale: 0.96, Y: -6, Flip: true},
		Exit:         &ui.Motion{Opacity: 0, Scale: 0.98, Y: -4, Flip: true},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// ModalDialogTransition drives smooth ~190ms modal/dialog spring emergence (0.96 -> 1.0).
func ModalDialogTransition() ui.ElementTransition {
	if ReducedMotionEnabled() {
		return reducedFadeTransition(90*time.Millisecond, &MotionMicroFade)
	}
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionModal,
		ExitDuration: 120 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0, Scale: 0.96, Y: 6},
		Exit:         &ui.Motion{Opacity: 0, Scale: 0.98, Y: 4},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// DarkroomLightboxTransition drives calm ~220ms darkroom fade + 0.93 -> 1.0 image scale-in.
func DarkroomLightboxTransition() ui.ElementTransition {
	if ReducedMotionEnabled() {
		return reducedFadeTransition(120*time.Millisecond, &MotionEffect)
	}
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionLightbox,
		ExitDuration: 150 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0, Scale: 0.93},
		Exit:         &ui.Motion{Opacity: 0, Scale: 0.95},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// ContactSheetCardTransition drives crisp ~150ms thumbnail/card emergence in the Contact-Sheet Lab Gallery.
func ContactSheetCardTransition() ui.ElementTransition {
	if ReducedMotionEnabled() {
		return reducedFadeTransition(80*time.Millisecond, &MotionMicroFade)
	}
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionPopover,
		ExitDuration: 100 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0, Scale: 0.96},
		Exit:         &ui.Motion{Opacity: 0, Scale: 0.97},
	}
}

// ApplySheetBackdropDepth scales the underlying canvas subtly to SheetBackdropScale (0.94)
// while a mobile bottom sheet is open, creating layered spatial depth.
func ApplySheetBackdropDepth(elem ui.Element, sheetOpen bool) ui.Element {
	if ReducedMotionEnabled() {
		return elem
	}
	target := float32(1.0)
	if sheetOpen {
		target = SheetBackdropScale
	}
	s := elem.AnimateTo("sheet-backdrop-depth", target, MotionSheetBackdrop)
	if s > 0 && s != 1.0 {
		elem.Scale(s, s)
	}
	return elem
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// SharedPillTransition creates a magnetic shared-geometry transition (`layoutId` / `matchedGeometryEffect`)
// for active tab indicators, command palette cursor highlight, and plate layer pills.
func SharedPillTransition(matchKey any) ui.ElementTransition {
	return ui.ElementTransition{
		Match:     matchKey,
		Animation: &MotionSnappy,
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// LiquidSplitTransition morphs the drag-to-split preview rectangle continuously across
// left / right / top / bottom / center drop zones within a pane.
func LiquidSplitTransition(matchKey any) ui.ElementTransition {
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Match:        matchKey,
		Animation:    &MotionFluid,
		ExitDuration: 100 * time.Millisecond,
		Enter:        &ui.Motion{Opacity: 0, Scale: 0.96},
		Exit:         &ui.Motion{Opacity: 0, Scale: 0.98},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// HeroFlyTransition flies a thumbnail figure or inline plate smoothly into its enlarged
// lightbox modal and back into its exact document slot on close.
func HeroFlyTransition(matchKey any) ui.ElementTransition {
	return ui.ElementTransition{
		Match:        matchKey,
		Fly:          true,
		ScaleContent: true,
		Animation:    &MotionHero,
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// MobilePagePushTransition pushes full-screen mobile overlay views in from the trailing
// edge with a critically damped MotionPagePush spring and exits swiftly in 200ms.
func MobilePagePushTransition() ui.ElementTransition {
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionPagePush,
		ExitDuration: 200 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{XPercent: 1.0, Opacity: 1},
		Exit:         &ui.Motion{XPercent: 1.0, Opacity: 1},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// MobileOverlayFadeTransition drives pure scrim/backdrop opacity without spatial overshoot.
func MobileOverlayFadeTransition() ui.ElementTransition {
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionEffect,
		ExitDuration: 150 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0},
		Exit:         &ui.Motion{Opacity: 0},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// MobileTabOverviewTransition scales the mobile tab switcher cleanly into view.
func MobileTabOverviewTransition() ui.ElementTransition {
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionSheet,
		ExitDuration: 180 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0, Scale: 0.94},
		Exit:         &ui.Motion{Opacity: 0, Scale: 0.96},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// MobileInlineAccordionTransition collapses/expands inline mobile footnotes cleanly.
func MobileInlineAccordionTransition() ui.ElementTransition {
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionInline,
		ExitDuration: 170 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Collapse: true, Opacity: 0, Y: -4},
		Exit:         &ui.Motion{Collapse: true, Opacity: 0, Y: -4},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// MobileComposerCardTransition lifts keyboard-docked mobile floating composers cleanly.
func MobileComposerCardTransition() ui.ElementTransition {
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionInline,
		ExitDuration: 160 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0, Y: 14, Scale: 0.97},
		Exit:         &ui.Motion{Opacity: 0, Y: 10, Scale: 0.98},
	}
}

// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
// MobileDockCrossfadeTransition crossfades between Navigation Dock and Keyboard Edit Toolbar.
func MobileDockCrossfadeTransition() ui.ElementTransition {
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.ElementTransition{
		Animation:    &MotionInline,
		ExitDuration: 140 * time.Millisecond,
		ExitEase:     ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0, Y: 8},
		Exit:         &ui.Motion{Opacity: 0, Y: 6},
	}
}

// NumericRoll returns a mechanical pipette-wheel digit rolling transition.
// Unchanged digits stay rock-solid while changed digits roll vertically.
func NumericRoll(countdown bool) ui.ContentTransition {
	return ui.ContentTransition{
		Numeric:   true,
		Down:      countdown,
		Animation: &MotionFluid,
	}
}

// IconMorph smoothly shrinks an outgoing icon/label while growing the replacement in.
func IconMorph() ui.ContentTransition {
	return ui.ContentTransition{
		Animation: &MotionSnappy,
	}
}

// ApplyTactilePress applies a subtle physical `:active` 0.97 press scale to interactive controls.
func ApplyTactilePress(elem ui.Element) ui.Element {
	if ReducedMotionEnabled() {
		return elem
	}
	target := float32(1.0)
	if elem.Pressed() {
		target = 0.97
	}
	s := elem.AnimateTo("tactile-press", target, MotionMicro)
	if s > 0 && s != 1.0 {
		elem.Scale(s, s)
	}
	return elem
}

// ApplyNudge imparts a gentle horizontal sponge shake (~±5px settling in ~200ms)
// whenever seq increments (e.g., submitting an empty required field or invalid factor),
// using a velocity-injected spring with zero timers or goroutines.
func ApplyNudge(elem ui.Element, seq int) ui.Element {
	if seq <= 0 || ReducedMotionEnabled() {
		return elem
	}
	target := float32(seq%2) * 0.001
	dx := elem.AnimateTo("tactile-nudge", target, ui.Animation{
		Spring: ui.SpringOptions{
			Mass:      1,
			Stiffness: 580,
			Damping:   16,
			Velocity:  240,
		},
	})
	if dx > 0.05 || dx < -0.05 {
		elem.Translate(dx, 0)
	}
	return elem
}

// ApplyTopLitBorder applies a studio top-lit border gradient on dark surfaces
// (bright SpecularRimTop fading through Border to a subtle SpecularRimBottom)
// and a crisp Border in light mode.
func ApplyTopLitBorder(el ui.Element, tok Tokens, width float32) ui.Element {
	if width <= 0 {
		return el
	}
	if !tok.Dark {
		return el.Border(width, tok.Border)
	}
	return el.Border(width, tok.Border).BorderLinearGradient(ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: tok.SpecularRimTop, At: 0},
			{Color: tok.Border, At: 0.35},
			{Color: tok.SpecularRimBottom, At: 1},
		},
	})
}

func applyEdgeFade(el ui.Element, tok Tokens, angle, feather float32, startFade, endFade bool) ui.Element {
	if !startFade && !endFade {
		return el
	}
	solid := tok.MaskSolid
	if solid.A == 0 {
		solid = style.RGB(0, 0, 0)
	}
	stops := make([]ui.GradientStop, 0, 4)
	if startFade {
		stops = append(stops,
			ui.GradientStop{Color: style.Transparent, At: 0},
			ui.GradientStop{Color: solid, At: feather},
		)
	} else {
		stops = append(stops, ui.GradientStop{Color: solid, At: 0})
	}
	if endFade {
		stops = append(stops,
			ui.GradientStop{Color: solid, At: 1 - feather},
			ui.GradientStop{Color: style.Transparent, At: 1},
		)
	} else {
		stops = append(stops, ui.GradientStop{Color: solid, At: 1})
	}
	return el.MaskLinearGradient(ui.LinearGradient{
		Angle: angle,
		Stops: stops,
	})
}

// ApplyEdgeFadeX applies horizontal alpha mask feathering (8% on enabled edges)
// for scrollable strips, tab bars, and horizontal ribbons without literal color hexes.
func ApplyEdgeFadeX(el ui.Element, tok Tokens, leftFade, rightFade bool) ui.Element {
	return applyEdgeFade(el, tok, 90, 0.08, leftFade, rightFade)
}

// ApplyEdgeFadeY applies vertical alpha mask feathering (6% on enabled edges)
// for scrollable lists and drawers without literal color hexes.
func ApplyEdgeFadeY(el ui.Element, tok Tokens, topFade, bottomFade bool) ui.Element {
	return applyEdgeFade(el, tok, 180, 0.06, topFade, bottomFade)
}

// ApplyRecessedWell imparts tactile recessed inner depth to segmented tracks,
// keycaps, empty wells, and inputs using tok.InsetShadow (plus a subtle bottom
// catch-light in dark mode).
func ApplyRecessedWell(el ui.Element, tok Tokens) ui.Element {
	el.InsetShadow(0, 1, 2, 0, tok.InsetShadow)
	if tok.Dark {
		el.InsetShadow(0, -1, 0, 0, tok.SpecularRimBottom)
	}
	return el
}

// ApplyParentParallaxRecede implements directional motion for push-style child
// views: when childOpen is true (and ReduceMotion is off), the parent canvas
// smoothly shifts left by 48px using MotionPagePush and dims to 0.86 opacity
// via MotionEffect, springing back cleanly to (0, 1.0) on close.
func ApplyParentParallaxRecede(el ui.Element, childOpen bool) ui.Element {
	if ReducedMotionEnabled() {
		return el
	}
	targetX := float32(0)
	targetOpacity := float32(1.0)
	if childOpen {
		targetX = -48
		targetOpacity = 0.86
	}
	dx := el.AnimateTo("parent-parallax-x", targetX, MotionPagePush)
	if dx != 0 {
		el.Translate(dx, 0)
	}
	op := el.AnimateTo("parent-parallax-opacity", targetOpacity, MotionEffect)
	if op > 0 && op < 1.0 {
		el.Style(ui.LiveOpacity(op))
	}
	return el
}
