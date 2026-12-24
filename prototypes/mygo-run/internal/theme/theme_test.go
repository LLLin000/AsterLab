package theme

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
)

func TestDesignTokens(t *testing.T) {
	if PresetPaper != "paper" || PresetAmber != "amber" || normalizePreset("obsidian") != PresetPaper || normalizePreset("aurora") != PresetPaper || normalizePreset("amber") != PresetAmber {
		t.Fatalf("expected PresetPaper=='paper', PresetAmber=='amber', and legacy migration from obsidian/aurora, got obsidian=%q amber=%q", normalizePreset("obsidian"), normalizePreset("amber"))
	}
	SetActiveLook(PresetPaper, true)
	light, dark := LightTokens(), DarkTokens()
	if light.Canvas != s.Hex("#F4F4F3") || light.Elevated != s.Hex("#F7F7F5") || light.RecessedWell != s.Hex("#F0F0EE") {
		t.Fatalf("paper 2A light surfaces unexpected: canvas=%v elevated=%v well=%v", light.Canvas, light.Elevated, light.RecessedWell)
	}
	if light.Accent != s.Hex("#18181B") || light.AccentText != s.Hex("#FFFFFF") || light.Text != s.Hex("#141416") || light.Warning != s.Hex("#B84323") || light.InfoText != s.Hex("#18181B") {
		t.Fatalf("paper 2A light ink/accent unexpected: accent=%v text=%v warn=%v info=%v", light.Accent, light.Text, light.Warning, light.InfoText)
	}
	if dark.Canvas != s.Hex("#0E0E10") || dark.RecessedWell != s.Hex("#222227") || dark.Accent != s.Hex("#EAEAEF") || dark.AccentText != s.Hex("#0D0D0F") || dark.Text != s.Hex("#F2F2F4") || dark.Warning != s.Hex("#E06B4D") || dark.InfoText != s.Hex("#EAEAEF") {
		t.Fatalf("paper 2A dark palette unexpected: %+v", dark)
	}
	if light.AccentSoftBg != light.SelectedRow || dark.AccentSoftBg != dark.SelectedRow {
		t.Fatal("accent soft bg must match neutral SelectedRow in monochrome theme")
	}
	if light.Accent == light.Success || light.Accent == light.Warning {
		t.Fatal("accent must stay distinct from semantic success/warning")
	}

	warmL := TokensFor(PresetWarm, false, false)
	warmD := TokensFor(PresetWarm, true, false)
	if warmL.Canvas != s.Hex("#F5F3EE") || warmL.RecessedWell != s.Hex("#ECE8DE") || warmD.Canvas != s.Hex("#121D1A") {
		t.Fatalf("warm 2B preset mismatch: light=%v well=%v dark=%v", warmL.Canvas, warmL.RecessedWell, warmD.Canvas)
	}

	amberL := TokensFor(PresetAmber, false, true)
	amberD := TokensFor(PresetAmber, true, true)
	if amberL.Canvas != s.Hex("#F2F1EE") || amberL.InfoText != s.Hex("#B4631E") || amberD.Canvas != s.Hex("#1B1613") || amberD.Accent != s.Hex("#E59642") {
		t.Fatalf("amber 2C preset mismatch: light=%v info=%v dark=%v accent=%v", amberL.Canvas, amberL.InfoText, amberD.Canvas, amberD.Accent)
	}

	zincL := TokensFor(PresetZinc, false, true)
	zincD := TokensFor(PresetZinc, true, true)
	if zincL.Canvas != s.Hex("#F3F4F3") || zincL.RecessedWell != s.Hex("#ECEFEE") || zincL.Accent != s.Hex("#344E63") || zincD.Canvas != s.Hex("#1C232C") {
		t.Fatalf("zinc 2D preset mismatch: light=%v well=%v accent=%v dark=%v", zincL.Canvas, zincL.RecessedWell, zincL.Accent, zincD.Canvas)
	}

	lt, dt := LightTheme(), DarkTheme()
	if lt.Dark || !dt.Dark {
		t.Fatal("theme selection mismatch")
	}
	if lt.Background != light.Canvas || lt.Accent != light.Accent || lt.Radius != float32(light.ControlRadius) || lt.Spacing != 4 {
		t.Fatalf("onevra palette not layered with asterlab tokens: %+v", lt)
	}
	if GetTokens(dt).Danger != dark.Danger {
		t.Fatal("painter tokens do not follow the dark palette")
	}

	if !(light.TextPage == 18 && light.TextSection == 13 && light.TextBody == 13 && light.TextProse == 13 && light.TextData == 12 && light.TextMeta == 11) {
		t.Fatalf("typography hierarchy mismatch with Obsidian × Tern precision scale: %+v", light)
	}
	if light.RowHeight != 24 || light.ButtonHeight != 26 || light.InputHeight != 26 {
		t.Fatalf("control metrics mismatch with Obsidian × Tern scale: row=%d btn=%d inp=%d", light.RowHeight, light.ButtonHeight, light.InputHeight)
	}
	if light.ControlRadius != 6 || light.PanelRadius != 10 || light.DialogRadius != 14 {
		t.Fatalf("radius scale mismatch with Obsidian × Tern scale: control=%d panel=%d dialog=%d", light.ControlRadius, light.PanelRadius, light.DialogRadius)
	}
	if light.IconSm < 12 || light.IconMd < 14 || light.IconLg < 16 {
		t.Fatalf("icon scale tokens too small for desktop readability: %+v", light)
	}
	SetAccessibilityPrefs(1.2, false)
	defer SetAccessibilityPrefs(0, false)
	scaled := LightTokens()
	if scaled.TextBody <= light.TextBody || scaled.TextMeta <= light.TextMeta || scaled.IconMd <= light.IconMd {
		t.Fatalf("accessibility font+icon scale did not apply cleanly: base=%+v scaled=%+v", light, scaled)
	}
	// Verify OS TextScale is respected when user scale is 0 (follow OS) without double-scaling.
	SetAccessibilityPrefs(0, false)
	SetSystemTextScale(1.25)
	defer SetSystemTextScale(1.0)
	osScaled := LightTokens()
	osTheme := LightTheme()
	if osScaled.TextBody <= light.TextBody || osTheme.FontSize != float32(osScaled.TextData) {
		t.Fatalf("OS TextScale must drive both Tokens and Onevra FontSize without double-scaling: tok=%d theme=%.1f", osScaled.TextData, osTheme.FontSize)
	}

	SetSystemTextScale(1.0)
	SetActiveDensity(DensityCompact)
	defer SetActiveDensity(DensityDefault)
	comp := LightTokens()
	if comp.Density != DensityCompact || comp.RowHeight >= light.RowHeight || comp.Spacing16 >= light.Spacing16 {
		t.Fatalf("compact density should tighten row height & spacing: comp=(%d,%d) def=(%d,%d)", comp.RowHeight, comp.Spacing16, light.RowHeight, light.Spacing16)
	}
	SetActiveDensity(DensityComfortable)
	comf := LightTokens()
	if comf.Density != DensityComfortable || comf.RowHeight <= light.RowHeight || comf.Spacing16 <= light.Spacing16 {
		t.Fatalf("comfortable density should expand row height & spacing: comf=(%d,%d) def=(%d,%d)", comf.RowHeight, comf.Spacing16, light.RowHeight, light.Spacing16)
	}
	if dark.GhostHover.A == 0 || dark.TopHighlight.A == 0 || dark.BorderFocused != dark.Accent {
		t.Fatalf("expected Zed-inspired interaction state & top highlight tokens in dark mode: %+v", dark)
	}
	if light.IconSm != 12 || light.IconMd != 14 || light.IconLg != 16 || light.IconBoxSize != 20 || light.PillRadius != 999 {
		t.Fatalf("optical icon/box/pill tokens mismatch: %+v", light)
	}

	assert4pxGrid := func(label string, tk Tokens) {
		for name, val := range map[string]int{
			"Spacing4":    tk.Spacing4,
			"Spacing8":    tk.Spacing8,
			"Spacing12":   tk.Spacing12,
			"Spacing16":   tk.Spacing16,
			"Spacing24":   tk.Spacing24,
			"Spacing32":   tk.Spacing32,
			"Spacing48":   tk.Spacing48,
			"IconBoxSize": tk.IconBoxSize,
		} {
			if val <= 0 || val%4 != 0 {
				t.Fatalf("%s %s=%d violates strict 4px grid", label, name, val)
			}
		}
	}
	for _, sc := range []float32{0, 1.25} {
		SetAccessibilityPrefs(sc, false)
		for _, dn := range []string{DensityCompact, DensityDefault, DensityComfortable} {
			SetActiveDensity(dn)
			assert4pxGrid("scale="+dn, LightTokens())
		}
	}
}

func TestConcentricRadius(t *testing.T) {
	if got := ConcentricRadius(0, 4); got != 0 {
		t.Fatalf("ConcentricRadius(0, 4) = %v, want 0", got)
	}
	if got := ConcentricRadius(-6, 4); got != 0 {
		t.Fatalf("ConcentricRadius(-6, 4) = %v, want 0", got)
	}
	if got := ConcentricRadius(12, 4); got != 8 {
		t.Fatalf("ConcentricRadius(12, 4) = %v, want 8", got)
	}
	if got := ConcentricRadius(6, 4); got != 2 {
		t.Fatalf("ConcentricRadius(6, 4) = %v, want 2", got)
	}
	if got := ConcentricRadius(6, 12); got != 2 {
		t.Fatalf("ConcentricRadius(6, 12) = %v, want 2 (clamped floor)", got)
	}

	tok := LightTokens()
	if got := tok.InnerRadius(tok.PanelRadius, tok.Spacing4); got != 6 {
		t.Fatalf("InnerRadius(10, 4) = %v, want 6", got)
	}
	if got := tok.InnerControlRadius(tok.Spacing4); got != 2 {
		t.Fatalf("InnerControlRadius(4) = %v, want 2", got)
	}
	if got := tok.InnerPanelRadius(tok.Spacing4); got != 6 {
		t.Fatalf("InnerPanelRadius(4) = %v, want 6", got)
	}
	if got := tok.InnerDialogRadius(tok.Spacing8); got != 6 {
		t.Fatalf("InnerDialogRadius(8) = %v, want 6", got)
	}
}

func TestDarkroomAndSpecularTokens(t *testing.T) {
	SetActiveLook(PresetPaper, true)
	light, dark := LightTokens(), DarkTokens()

	for name, tk := range map[string]Tokens{"light": light, "dark": dark} {
		if tk.DarkroomCanvas != s.Hex("#0b0c0e") ||
			tk.DarkroomSurface != s.Hex("#141518") ||
			tk.DarkroomElevated != s.Hex("#1d1f24") ||
			tk.DarkroomText != s.Hex("#f4f4f5") ||
			tk.DarkroomMuted != s.Hex("#9a9ca6") {
			t.Fatalf("%s darkroom solid colors mismatch: %+v", name, tk)
		}
		if tk.DarkroomBorder != s.RGBA(255, 255, 255, 0.10) {
			t.Fatalf("%s DarkroomBorder mismatch: %+v", name, tk.DarkroomBorder)
		}
		if tk.DarkroomBadgeBg != s.RGBA(11, 12, 14, 0.72) {
			t.Fatalf("%s DarkroomBadgeBg mismatch: %+v", name, tk.DarkroomBadgeBg)
		}
		if tk.HairlineDivider.A == 0 {
			t.Fatalf("%s HairlineDivider must be non-transparent", name)
		}
	}

	if dark.SpecularRim != s.RGBA(255, 255, 255, 0.08) {
		t.Fatalf("dark SpecularRim mismatch: %+v", dark.SpecularRim)
	}
	if light.SpecularRim != s.RGBA(255, 255, 255, 0.65) {
		t.Fatalf("light SpecularRim mismatch: %+v", light.SpecularRim)
	}
}

func TestPresetDarkroomWiring(t *testing.T) {
	if PresetDarkroom != "darkroom" || normalizePreset("darkroom") != PresetDarkroom || normalizePreset(" DARKROOM ") != PresetDarkroom {
		t.Fatalf("unexpected PresetDarkroom normalization: %q", normalizePreset(" DARKROOM "))
	}
	defer SetActiveLook(PresetPaper, true)
	SetActiveLook(PresetDarkroom, true)
	for _, reqDark := range []bool{false, true} {
		tk := TokensFor(PresetDarkroom, reqDark, true)
		if !tk.Dark || tk.Canvas != s.Hex("#000000") || tk.Surface != s.Hex("#0C0C0C") || tk.Text != s.Hex("#C4C4C4") {
			t.Fatalf("reqDark=%t PresetDarkroom tokens mismatch: %+v", reqDark, tk)
		}
		if tk.DarkroomCanvas != s.Hex("#000000") || tk.DarkroomText != s.Hex("#C4C4C4") {
			t.Fatalf("reqDark=%t Darkroom* sub-tokens should stay achromatic OLED studio darkroom: canvas=%+v text=%+v", reqDark, tk.DarkroomCanvas, tk.DarkroomText)
		}
	}
	if gt := GetTokens(PaletteFor(PresetDarkroom, false, true)); !gt.Dark || gt.Canvas != s.Hex("#000000") {
		t.Fatalf("GetTokens(PaletteFor(PresetDarkroom, false, true)) mismatch: dark=%t canvas=%+v", gt.Dark, gt.Canvas)
	}
}

func TestTopinspoOpticalCraftTokensAcrossPresets(t *testing.T) {
	for _, preset := range []string{PresetPaper, PresetWarm, PresetAmber, PresetZinc, PresetDarkroom} {
		lt := TokensFor(preset, false, true)
		dk := TokensFor(preset, true, true)

		if dk.SpecularRimTop.A <= dk.SpecularRimBottom.A {
			t.Fatalf("preset=%s dark: expected SpecularRimTop.A (%d) > SpecularRimBottom.A (%d)",
				preset, dk.SpecularRimTop.A, dk.SpecularRimBottom.A)
		}
		if dk.SpecularRimTop.A <= dk.SpecularRim.A {
			t.Fatalf("preset=%s dark: expected SpecularRimTop.A (%d) > SpecularRim.A (%d)",
				preset, dk.SpecularRimTop.A, dk.SpecularRim.A)
		}
		if dk.SpecularRimBottom.A == 0 {
			t.Fatalf("preset=%s dark: expected SpecularRimBottom.A > 0", preset)
		}
		if lt.InsetShadow.A == 0 || dk.InsetShadow.A == 0 {
			t.Fatalf("preset=%s: expected InsetShadow.A > 0 in light (%d) and dark (%d)",
				preset, lt.InsetShadow.A, dk.InsetShadow.A)
		}
		if preset == PresetDarkroom {
			if !lt.Dark || !dk.Dark || lt.InsetShadow.A != dk.InsetShadow.A {
				t.Fatalf("preset=%s: darkroom must stay dark OLED regardless of light/dark request (lt.Dark=%t dk.Dark=%t lt.A=%d dk.A=%d)",
					preset, lt.Dark, dk.Dark, lt.InsetShadow.A, dk.InsetShadow.A)
			}
		} else if dk.InsetShadow.A <= lt.InsetShadow.A {
			t.Fatalf("preset=%s: expected dark InsetShadow.A (%d) > light InsetShadow.A (%d)",
				preset, dk.InsetShadow.A, lt.InsetShadow.A)
		}
		if lt.MaskSolid.A != 255 || dk.MaskSolid.A != 255 {
			t.Fatalf("preset=%s: expected MaskSolid.A == 255 in light (%d) and dark (%d)",
				preset, lt.MaskSolid.A, dk.MaskSolid.A)
		}
	}
}

func TestTernFillLineAndDropletForwards(t *testing.T) {
	SetActiveLook(PresetPaper, true)
	for _, tk := range []Tokens{LightTokens(), DarkTokens()} {
		if !(tk.Fill1.A > 0 && tk.Fill1.A < tk.Fill2.A && tk.Fill2.A < tk.Fill3.A && tk.Fill3.A < tk.Fill4.A) {
			t.Fatalf("dark=%t: Fill1..4 alphas must strictly increase: %d %d %d %d",
				tk.Dark, tk.Fill1.A, tk.Fill2.A, tk.Fill3.A, tk.Fill4.A)
		}
		if !(tk.Line1.A > 0 && tk.Line1.A < tk.Line2.A && tk.Line2.A < tk.Line3.A && tk.Line3.A < tk.Line4.A) {
			t.Fatalf("dark=%t: Line1..4 alphas must strictly increase: %d %d %d %d",
				tk.Dark, tk.Line1.A, tk.Line2.A, tk.Line3.A, tk.Line4.A)
		}
	}

	from := DropletRect{X: 16, Y: 360, W: 44, H: 44, R: 22}
	to := DropletRect{X: 16, Y: 40, W: 320, H: 360, R: 14}
	openFrames, openMs := SampleDroplet(from, to, true)
	closeFrames, closeMs := SampleDroplet(to, from, false)
	if len(openFrames) < 2 || openFrames[0] != from || openFrames[len(openFrames)-1] != to {
		t.Fatalf("unexpected open droplet frames: len=%d", len(openFrames))
	}
	if len(closeFrames) < 2 || closeFrames[0] != to || closeFrames[len(closeFrames)-1] != from {
		t.Fatalf("unexpected close droplet frames: len=%d", len(closeFrames))
	}
	if closeMs >= openMs {
		t.Fatalf("expected close (%.1fms) faster than open (%.1fms)", closeMs, openMs)
	}
	if GlideSmooth.Spring.Duration != 500*time.Millisecond || GlideSnappy.Spring.Bounce != 0.15 || GlideHeavy.Spring.Duration != 420*time.Millisecond {
		t.Fatalf("unexpected glide presets: smooth=%+v snappy=%+v heavy=%+v", GlideSmooth, GlideSnappy, GlideHeavy)
	}
}
