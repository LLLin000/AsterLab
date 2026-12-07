package theme

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestMotionTokensAndHelpersRenderCleanly(t *testing.T) {
	nudgeSeq := 0
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(LightPalette())
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		box := ui.Column().Key("root").Transition(AccordionTransition())
		box.Children(func() {
			btn := ui.ButtonBase().Key("btn").Label("点按")
			ApplyTactilePress(btn)
			ApplyNudge(btn, nudgeSeq)
			btn.Children(func() {
				ui.Text("14:59").ContentTransition(NumericRoll(true))
			})
		})
	}, 400, 300)
	tt.Frame()
	nudgeSeq = 1
	tt.Frame()
}

func TestMobileMotionTokensAndTransitions(t *testing.T) {
	if MotionDrawer.Spring.Duration == 0 || MotionPagePush.Spring.Duration == 0 || !MotionEffect.NonMotion {
		t.Fatalf("expected mobile motion tokens initialized properly")
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(DarkPalette())
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		ui.Box().Key("page").Transition(MobilePagePushTransition())
		ui.Box().Key("scrim").Transition(MobileOverlayFadeTransition())
		ui.Box().Key("tabs").Transition(MobileTabOverviewTransition())
		ui.Box().Key("acc").Transition(MobileInlineAccordionTransition())
		ui.Box().Key("comp").Transition(MobileComposerCardTransition())
		ui.Box().Key("dock").Transition(MobileDockCrossfadeTransition())
	}, 402, 874)
	tt.Frame()

	SetAccessibilityPrefs(1.0, true)
	defer SetAccessibilityPrefs(1.0, false)
	if MotionDrawer.Duration != instantMotion.Duration {
		t.Fatalf("expected ReduceMotion to collapse MotionDrawer to instant")
	}
	if !MotionEffect.NonMotion {
		t.Fatalf("expected MotionEffect to keep NonMotion=true under ReduceMotion")
	}
}

func TestSpatialEmergenceMotionGrammarAndReduceMotion(t *testing.T) {
	SetAccessibilityPrefs(1.0, false)
	defer SetAccessibilityPrefs(1.0, false)

	if MotionQuickPalette.Duration != 95*time.Millisecond {
		t.Fatalf("MotionQuickPalette duration = %v, want 95ms", MotionQuickPalette.Duration)
	}
	if MotionPopover.Spring.Duration != 150*time.Millisecond || MotionPopover.Spring.Bounce != 0 {
		t.Fatalf("MotionPopover spring = %+v, want 150ms bounce 0", MotionPopover.Spring)
	}
	if MotionModal.Spring.Duration != 190*time.Millisecond {
		t.Fatalf("MotionModal spring = %+v, want 190ms", MotionModal.Spring)
	}
	if MotionLightbox.Spring.Duration != 220*time.Millisecond {
		t.Fatalf("MotionLightbox spring = %+v, want 220ms", MotionLightbox.Spring)
	}
	if MotionSheetBackdrop.Spring.Duration != 340*time.Millisecond || SheetBackdropScale != float32(0.94) {
		t.Fatalf("MotionSheetBackdrop=%+v SheetBackdropScale=%v", MotionSheetBackdrop.Spring, SheetBackdropScale)
	}

	qp := QuickPaletteTransition()
	ap := AnchoredPopoverTransition()
	md := ModalDialogTransition()
	lb := DarkroomLightboxTransition()
	cs := ContactSheetCardTransition()

	if qp.Enter == nil || qp.Enter.Scale != 0.98 || qp.ExitDuration >= MotionQuickPalette.Duration {
		t.Fatalf("QuickPaletteTransition unexpected: %+v", qp)
	}
	if ap.Enter == nil || ap.Enter.Scale != 0.96 || ap.Enter.Y != -6 || !ap.Enter.Flip {
		t.Fatalf("AnchoredPopoverTransition unexpected: %+v", ap.Enter)
	}
	if md.Enter == nil || md.Enter.Scale != 0.96 {
		t.Fatalf("ModalDialogTransition unexpected: %+v", md.Enter)
	}
	if lb.Enter == nil || lb.Enter.Scale != 0.93 {
		t.Fatalf("DarkroomLightboxTransition unexpected: %+v", lb.Enter)
	}
	if cs.Enter == nil || cs.Enter.Scale != 0.96 {
		t.Fatalf("ContactSheetCardTransition unexpected: %+v", cs.Enter)
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(DarkPalette())
		bg := ui.Box().Key("bg")
		ApplySheetBackdropDepth(bg, true)
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		ui.Box().Key("qp").Transition(qp)
		ui.Box().Key("ap").Transition(ap)
		ui.Box().Key("md").Transition(md)
		ui.Box().Key("lb").Transition(lb)
		ui.Box().Key("cs").Transition(cs)
	}, 402, 874)
	tt.Frame()

	// Verify ReduceMotion=true degradation across all spatial presets & transition constructors.
	SetAccessibilityPrefs(1.0, true)
	for name, anim := range map[string]ui.Animation{
		"MotionQuickPalette":  MotionQuickPalette,
		"MotionPopover":       MotionPopover,
		"MotionModal":         MotionModal,
		"MotionLightbox":      MotionLightbox,
		"MotionSheetBackdrop": MotionSheetBackdrop,
	} {
		if anim.Duration != instantMotion.Duration {
			t.Fatalf("%s did not degrade to instantMotion under ReduceMotion: %+v", name, anim)
		}
	}

	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	for name, tr := range map[string]ui.ElementTransition{
		"QuickPaletteTransition":     QuickPaletteTransition(),
		"AnchoredPopoverTransition":  AnchoredPopoverTransition(),
		"ModalDialogTransition":      ModalDialogTransition(),
		"DarkroomLightboxTransition": DarkroomLightboxTransition(),
		"ContactSheetCardTransition": ContactSheetCardTransition(),
	} {
		if tr.Animation == nil || !tr.Animation.NonMotion {
			t.Fatalf("%s should use NonMotion fade animation under ReduceMotion: %+v", name, tr.Animation)
		}
		if tr.Enter == nil || tr.Enter.Scale != 0 || tr.Enter.Y != 0 || tr.Enter.X != 0 || tr.Enter.Opacity != 0 {
			t.Fatalf("%s Enter should degrade to opacity-only fade under ReduceMotion: %+v", name, tr.Enter)
		}
		if tr.Exit == nil || tr.Exit.Scale != 0 || tr.Exit.Y != 0 || tr.Exit.X != 0 || tr.Exit.Opacity != 0 {
			t.Fatalf("%s Exit should degrade to opacity-only fade under ReduceMotion: %+v", name, tr.Exit)
		}
	}
}

func TestTopinspoCraftAndParallaxHelpers(t *testing.T) {
	SetAccessibilityPrefs(1.0, false)
	defer SetAccessibilityPrefs(1.0, false)

	childOpen := false
	renderWithTokens := func(tok Tokens) *ui.Tester {
		return ui.NewTester(func() {
			c := ui.Current()
			if tok.Dark {
				c.SetTheme(DarkPalette())
			} else {
				c.SetTheme(LightPalette())
			}
			canvas := ui.Column().Key("canvas")
			ApplyParentParallaxRecede(canvas, childOpen)
			canvas.Children(func() {
				ApplyTopLitBorder(ui.Box().Key("toplit"), tok, 1)
				ApplyTopLitBorder(ui.Box().Key("toplit-zero"), tok, 0)
				ApplyRecessedWell(ui.Box().Key("well"), tok)
				ApplyEdgeFadeX(ui.Box().Key("fadex-both"), tok, true, true)
				ApplyEdgeFadeX(ui.Box().Key("fadex-left"), tok, true, false)
				ApplyEdgeFadeX(ui.Box().Key("fadex-right"), tok, false, true)
				ApplyEdgeFadeX(ui.Box().Key("fadex-none"), tok, false, false)
				ApplyEdgeFadeY(ui.Box().Key("fadey-both"), tok, true, true)
				ApplyEdgeFadeY(ui.Box().Key("fadey-top"), tok, true, false)
				ApplyEdgeFadeY(ui.Box().Key("fadey-bottom"), tok, false, true)
				ApplyEdgeFadeY(ui.Box().Key("fadey-none"), tok, false, false)
			})
		}, 480, 360)
	}

	// Dark mode + state transitions (closed -> open -> closed)
	ttDark := renderWithTokens(DarkTokens())
	ttDark.Frame()
	childOpen = true
	ttDark.Frame()
	childOpen = false
	ttDark.Frame()

	// Light mode
	ttLight := renderWithTokens(LightTokens())
	childOpen = true
	ttLight.Frame()

	// Verify ReduceMotion=true skips spatial parallax recede cleanly without panics.
	SetAccessibilityPrefs(1.0, true)
	if !ReducedMotionEnabled() {
		t.Fatal("expected ReducedMotionEnabled() to be true")
	}
	ttReduced := renderWithTokens(DarkTokens())
	childOpen = true
	ttReduced.Frame()
}
