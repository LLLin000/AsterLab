package theme

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestMotionTokensAndHelpersRenderCleanly(t *testing.T) {
	var nudge *ui.Animated
	tt := ui.NewTester(func() {
		nudge = NewNudge()
		c := ui.Current()
		c.SetTheme(LightPalette())
		box := ui.Column().Key("root").Style(AccordionTransition())
		box.Children(func() {
			btn := ui.ButtonBase().Key("btn").Label("点按").Style(NudgePose(nudge))
			ApplyTactilePress(btn)
			btn.Children(func() {
				ui.Text("14:59").ContentTransition(NumericRoll(true))
			})
		})
	}, 400, 300)
	tt.Frame()
	TriggerNudge(nudge)
	tt.Frame()
}

func TestMobileMotionTokensAndTransitions(t *testing.T) {
	if MotionDrawer.Spring.Duration == 0 || MotionPagePush.Spring.Duration == 0 || !MotionEffect.NonMotion {
		t.Fatalf("expected mobile motion tokens initialized properly")
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(DarkPalette())
		ui.Box().Key("page").Style(MobilePagePushTransition())
		ui.Box().Key("scrim").Style(MobileOverlayFadeTransition())
		ui.Box().Key("tabs").Style(MobileTabOverviewTransition())
		ui.Box().Key("acc").Style(MobileInlineAccordionTransition())
		ui.Box().Key("comp").Style(MobileComposerCardTransition())
		ui.Box().Key("dock").Style(MobileDockCrossfadeTransition())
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

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(DarkPalette())
		bg := ui.Box().Key("bg")
		ApplySheetBackdropDepth(bg, true)
		ui.Box().Key("qp").Style(QuickPaletteTransition())
		ui.Box().Key("ap").Style(AnchoredPopoverTransition())
		ui.Box().Key("md").Style(ModalDialogTransition())
		ui.Box().Key("lb").Style(DarkroomLightboxTransition())
		ui.Box().Key("cs").Style(ContactSheetCardTransition())
	}, 402, 874)
	tt.Frame()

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

	// Verify transition constructors return non-empty style attributes under ReduceMotion=true.
	for name, attr := range map[string]s.Attr{
		"QuickPaletteTransition":     QuickPaletteTransition(),
		"AnchoredPopoverTransition":  AnchoredPopoverTransition(),
		"ModalDialogTransition":      ModalDialogTransition(),
		"DarkroomLightboxTransition": DarkroomLightboxTransition(),
		"ContactSheetCardTransition": ContactSheetCardTransition(),
	} {
		if attr == (s.Attr{}) {
			t.Fatalf("%s returned empty s.Attr under ReduceMotion", name)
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

	ttDark := renderWithTokens(DarkTokens())
	ttDark.Frame()
	childOpen = true
	ttDark.Frame()
	childOpen = false
	ttDark.Frame()

	ttLight := renderWithTokens(LightTokens())
	childOpen = true
	ttLight.Frame()

	SetAccessibilityPrefs(1.0, true)
	if !ReducedMotionEnabled() {
		t.Fatal("expected ReducedMotionEnabled() to be true")
	}
	ttReduced := renderWithTokens(DarkTokens())
	childOpen = true
	ttReduced.Frame()
}
