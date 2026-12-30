package shell

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

const (
	// WideDisplayLogicalThresholdDIP triggers comfortable density recommendation
	// on 3.2K / wide desktop displays (FS-2026-022 D-022-1).
	WideDisplayLogicalThresholdDIP float32 = 1920
	// WideDisplayPhysicalThresholdPx triggers comfortable density recommendation
	// on high-DPI displays whose physical width reaches >= 2880px (e.g. 3200x2000 @2x = 1600x1000 DIP).
	WideDisplayPhysicalThresholdPx float32 = 2880
	// RecommendedWideDisplayZoom is the gentle ~1.08x comfortable scale hint applied
	// on first launch for 3.2K high-DPI displays when the user has not set a manual scale.
	RecommendedWideDisplayZoom float32 = 1.08
)

// RecommendDensityForViewport returns the recommended UI density, gentle zoom multiplier,
// and whether the viewport qualifies as a 3.2K / wide high-DPI display.
func RecommendDensityForViewport(logicalW, dpiScale float32) (density string, recommendedZoom float32, isWide bool) {
	if logicalW <= 0 {
		return theme.DensityDefault, 1.0, false
	}
	if dpiScale <= 0 {
		dpiScale = 1.0
	}
	physicalW := logicalW * dpiScale
	if logicalW >= WideDisplayLogicalThresholdDIP || physicalW >= WideDisplayPhysicalThresholdPx {
		return theme.DensityComfortable, RecommendedWideDisplayZoom, true
	}
	return theme.DensityDefault, 1.0, false
}

// ApplyInitialViewportDensity applies the first-launch comfortable density (~1.08x)
// recommendation on 3.2K high-DPI screens while strictly preserving any existing user
// manual override (either DensityUserOverride or a pre-populated Density/TextScale).
func (s *Shell) ApplyInitialViewportDensity(logicalW, dpiScale float32) bool {
	if s == nil {
		return false
	}
	if s.DensityUserOverride {
		s.densityAutoApplied = true
		return false
	}
	if strings.TrimSpace(s.Density) != "" {
		// Density was already loaded or set explicitly before first-launch detection.
		s.DensityUserOverride = true
		s.densityAutoApplied = true
		return false
	}
	if s.densityAutoApplied {
		return false
	}
	density, zoom, isWide := RecommendDensityForViewport(logicalW, dpiScale)
	if logicalW <= 0 {
		return false
	}
	s.densityAutoApplied = true
	s.Density = density
	if isWide && s.TextScale <= 0 {
		s.recommendedWideZoom = zoom
	} else {
		s.recommendedWideZoom = 0
	}
	theme.SetActiveDensity(s.Density)
	return isWide
}

func (s *Shell) applyInitialViewportDensityFromContext(c *ui.Context) {
	if s == nil || c == nil || s.densityAutoApplied {
		return
	}
	if s.DensityUserOverride || strings.TrimSpace(s.Density) != "" {
		if strings.TrimSpace(s.Density) != "" {
			s.DensityUserOverride = true
		}
		s.densityAutoApplied = true
		return
	}
	if s.IsMobileLayout() {
		return
	}
	sz := c.Size().Peek()
	if sz.Width <= 0 {
		return
	}
	scale := c.Scale().Peek()
	s.ApplyInitialViewportDensity(sz.Width, scale)
}

// SetDensityManual sets the user's explicit UI density choice, permanently overriding
// the 3.2K first-launch recommendation and clearing the auto-recommended zoom hint.
func (s *Shell) SetDensityManual(density string) {
	if s == nil {
		return
	}
	s.Density = strings.TrimSpace(density)
	s.DensityUserOverride = true
	s.densityAutoApplied = true
	s.recommendedWideZoom = 0
	theme.SetActiveDensity(s.Density)
	s.SyncThemeLook()
	s.notifySettingsChanged()
	s.Invalidate()
}

// EffectiveZoom returns the active GPU vector zoom factor: user TextScale takes
// precedence over the 3.2K first-launch comfortable recommendation (~1.08x).
func (s *Shell) EffectiveZoom() float32 {
	if s == nil {
		return 1.0
	}
	if s.TextScale > 0 {
		z := s.TextScale
		if z < 0.85 {
			z = 0.85
		}
		if z > 1.50 {
			z = 1.50
		}
		return z
	}
	if s.recommendedWideZoom > 0 {
		return s.recommendedWideZoom
	}
	return 1.0
}
