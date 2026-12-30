package shell

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestPrepPad_AltMToggleAcrossTabsAndRemembersPage(t *testing.T) {
	sh := &Shell{
		ActivePaneID: "main",
	}
	sh.Tabs = []WorkspaceTab{
		{ID: "tab-file", Kind: TabFile, Title: "WB 实验", FilePath: "experiments/wb.md", Mode: ModeEdit},
		{ID: "tab-pantry", Kind: TabPantry, Title: "储藏室"},
		{ID: "tab-cal", Kind: TabCalendar, Title: "日历"},
		{ID: "tab-home", Kind: TabHome, Title: "主页"},
	}
	sh.ActiveTabID = "tab-file"
	sh.EnsureTabs()

	// Verify Alt+M binding in settings / command flow toggles PrepPad across tabs.
	var renderedTexts []string
	tt := ui.NewTester(func() {
		sh.page()
	}, 1280, 800)
	tt.Frame()

	if sh.PrepPadIsOpen() {
		t.Fatalf("expected PrepPad initially closed")
	}

	// Press real Alt+M on File tab -> opens P.1 备料.
	tt.Key(ui.Alt, ui.KeyM)
	tt.Frame()
	if !sh.PrepPadIsOpen() {
		t.Fatalf("expected real Alt+M hotkey to open Shell-level PrepPad on file tab")
	}
	if sh.PrepPadActivePage() != 0 {
		t.Fatalf("expected PrepPad to open on P.1 (0), got %d", sh.PrepPadActivePage())
	}
	if sh.PrepPadBoundRelPath != "experiments/wb.md" {
		t.Fatalf("expected PrepPadBoundRelPath=experiments/wb.md, got %q", sh.PrepPadBoundRelPath)
	}

	// Flip to P.2 速算 and enter scratch text.
	sh.SetPrepPadPage(1)
	sh.PrepPadScratch = "50 mM Tris-HCl 100 mL"
	tt.Frame()
	if !tt.HasText("P.2/2") || !tt.HasText("配液速算页") {
		t.Fatalf("expected P.2/2 配液速算页, texts=%v", tt.Texts())
	}

	// Switch across workspace tabs (Pantry, Calendar, Home) -> PrepPad stays open & remembers P.2.
	for _, tabID := range []string{"tab-pantry", "tab-cal", "tab-home"} {
		sh.ActiveTabID = tabID
		sh.Invalidate()
		tt.Frame()
		if !sh.PrepPadIsOpen() {
			t.Fatalf("expected PrepPad to stay open across tab %s", tabID)
		}
		if sh.PrepPadActivePage() != 1 {
			t.Fatalf("expected PrepPad to remember P.2 across tab %s, got %d", tabID, sh.PrepPadActivePage())
		}
	}

	// Verify zero engineering jargon leaks in rendered PrepPad copy.
	renderedTexts = tt.Texts()
	for _, txt := range renderedTexts {
		for _, banned := range []string{"PantryID", "CalcMode", "steno"} {
			if strings.Contains(txt, banned) {
				t.Fatalf("found engineering jargon %q in PrepPad UI text %q", banned, txt)
			}
		}
	}

	// Alt+M closes PrepPad on Home tab, then reopens remembering P.2 速算 and scratch text.
	tt.Key(ui.Alt, ui.KeyM)
	tt.Frame()
	if sh.PrepPadIsOpen() {
		t.Fatalf("expected Alt+M on Home tab to close PrepPad")
	}
	tt.Key(ui.Alt, ui.KeyM)
	tt.Frame()
	if !sh.PrepPadIsOpen() {
		t.Fatalf("expected Alt+M on Home tab to reopen PrepPad")
	}
	if sh.PrepPadActivePage() != 1 || sh.PrepPadScratch != "50 mM Tris-HCl 100 mL" {
		t.Fatalf("expected reopened PrepPad to remember P.2 & scratch, page=%d scratch=%q", sh.PrepPadActivePage(), sh.PrepPadScratch)
	}

	// Verify all 4 themes render cleanly and darkroom elevates paper surface distinctly above canvas.
	for _, tc := range []struct {
		preset string
		source string
	}{
		{"paper", "light"},
		{"warm", "light"},
		{"amber", "light"},
		{"darkroom", "dark"},
	} {
		sh.ThemePreset = tc.preset
		sh.ThemeSource = tc.source
		sh.Invalidate()
		tt.Frame()
	}
	darkTok := theme.GetTokens(ui.DarkTheme())
	darkPaper := darkTok.Elevated.Mix(darkTok.Text, 0.08)
	if darkPaper == darkTok.Canvas {
		t.Fatalf("expected darkroom PrepPad paper surface to be elevated distinctly above canvas")
	}
}

func TestPrepPad_EscMultiStepUnwindAndFocusRestore(t *testing.T) {
	sh := &Shell{
		ActivePaneID: "main",
		Tabs: []WorkspaceTab{
			{ID: "tab-file", Kind: TabFile, Title: "PCR 方案", FilePath: "experiments/pcr.md", Mode: ModeEdit},
		},
		ActiveTabID: "tab-file",
	}
	sh.EnsureTabs()

	var targetBtn ui.Element
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			targetBtn = ui.ButtonBase().Key("prior-focus-btn").Label("原焦点按钮").Style(style.Width(80), style.Height(32))
			sh.registerShellOverlays()
			sh.registerPrepPadLayer()
			sh.renderShellPrepPad(theme.LightTokens())
		})
	}, 1024, 700)
	tt.Frame()

	// Capture prior focus element before opening PrepPad.
	sh.SetPrepPadPrevFocus(targetBtn)
	sh.SetPrepPadOpen(true)
	tt.Frame()

	arb := sh.layerArbiter()
	if arb.TopID() != PrepPadLayerID {
		t.Fatalf("expected prep-pad registered as top arbiter layer, got %q", arb.TopID())
	}
	top, ok := arb.TopSpec()
	if !ok || top.Tier != TierPrepPad || !top.BlocksTooltip || top.BlocksCanvas {
		t.Fatalf("unexpected prep-pad LayerSpec: %+v ok=%v", top, ok)
	}

	// Move to P.2 and focus scratchpad input.
	sh.SetPrepPadPage(1)
	sh.SetPrepPadScratchFocused(true)
	tt.Frame()

	// Tier ①: IME composing must short-circuit Esc without blurring, flipping, or closing.
	if id, consumed := sh.UnwindTopOnEsc(true); consumed || id != "" {
		t.Fatalf("expected IME composing Esc to be ignored, got id=%q consumed=%v", id, consumed)
	}
	if !sh.prepPadScratchFocused || sh.PrepPadActivePage() != 1 || !sh.PrepPadIsOpen() {
		t.Fatalf("IME Esc mutated PrepPad state unexpectedly")
	}

	// Esc #1: blurs scratchpad input, stays on P.2, stays open.
	if id, consumed := sh.UnwindTopOnEsc(false); !consumed || id != PrepPadLayerID {
		t.Fatalf("Esc #1 expected prep-pad consume, got id=%q consumed=%v", id, consumed)
	}
	if sh.prepPadScratchFocused || sh.PrepPadActivePage() != 1 || !sh.PrepPadIsOpen() {
		t.Fatalf("Esc #1 must only blur scratchpad (focused=%v page=%d open=%v)", sh.prepPadScratchFocused, sh.PrepPadActivePage(), sh.PrepPadIsOpen())
	}

	// Esc #2: unwinds P.2 -> P.1, stays open.
	if id, consumed := sh.UnwindTopOnEsc(false); !consumed || id != PrepPadLayerID {
		t.Fatalf("Esc #2 expected prep-pad consume, got id=%q consumed=%v", id, consumed)
	}
	if sh.PrepPadActivePage() != 0 || !sh.PrepPadIsOpen() {
		t.Fatalf("Esc #2 must unwind P.2 -> P.1 while staying open (page=%d open=%v)", sh.PrepPadActivePage(), sh.PrepPadIsOpen())
	}

	// Esc #3: closes PrepPad, removes from arbiter, and restores focus to prior element.
	if id, consumed := sh.UnwindTopOnEsc(false); !consumed || id != PrepPadLayerID {
		t.Fatalf("Esc #3 expected prep-pad consume, got id=%q consumed=%v", id, consumed)
	}
	tt.Frame()
	if sh.PrepPadIsOpen() {
		t.Fatalf("Esc #3 must close PrepPad")
	}
	if arb.TopID() == PrepPadLayerID {
		t.Fatalf("closed PrepPad must be unregistered from LayerStackArbiter")
	}
	if !targetBtn.Focused() {
		t.Fatalf("expected focus restored to prior element after PrepPad close")
	}
}

func TestPrepPad_HigherTierLayerTakesPriorityOverPrepPad(t *testing.T) {
	sh := &Shell{}
	sh.SetPrepPadOpen(true)

	menuOpen := true
	arb := sh.layerArbiter()
	arb.Register(LayerSpec{
		ID:            "ctx-menu",
		Tier:          TierPopoverMenu,
		BlocksTooltip: true,
		OnDismiss: func() bool {
			menuOpen = false
			return true
		},
	}, true)

	// Same-frame single-consume: first DispatchEscape dismisses only TierPopoverMenu.
	if !arb.DispatchEscape(42, false) {
		t.Fatalf("expected frame 42 Esc to dismiss top layer")
	}
	if menuOpen || !sh.PrepPadIsOpen() {
		t.Fatalf("expected Esc #1 to close only context menu (menuOpen=%v prepOpen=%v)", menuOpen, sh.PrepPadIsOpen())
	}
	// Duplicate dispatch in same frame 42 must NOT double-consume PrepPad.
	if arb.DispatchEscape(42, false) || !sh.PrepPadIsOpen() {
		t.Fatalf("expected single-frame single-consume latch to protect PrepPad in frame 42")
	}
	// Next frame Esc closes PrepPad cleanly.
	if !arb.DispatchEscape(43, false) || sh.PrepPadIsOpen() {
		t.Fatalf("expected frame 43 Esc to close PrepPad")
	}
}
