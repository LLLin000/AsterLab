package shell

// RegisterLightboxLayer registers or clears a fullscreen lightbox overlay in the Shell's
// canonical XC-2026-010 LayerStackArbiter at TierLightbox (30) so Esc unwinds deterministically
// without competing ui.Overlay shortcut layers.
func (s *Shell) RegisterLightboxLayer(id string, open bool, onDismiss func() bool) {
	if s == nil || id == "" {
		return
	}
	s.layerArbiter().Register(LayerSpec{
		ID:            id,
		Tier:          TierLightbox,
		BlocksTooltip: true,
		BlocksCanvas:  true,
		OnDismiss:     onDismiss,
	}, open)
}
