package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
)

// Layered modal stack IDs connecting Settings to /login & /model (FE-2026-021 D-021-1 / XC-2026-010).
const (
	SettingsLayerID      = "settings-main"
	ModelHubLoginLayerID = "settings-nested-login"
	ModelHubModelLayerID = "settings-nested-model"
)

// CurrentPrefsSchemaVersion is the current schema version for AppPrefs & VaultPrefsOverride.
const CurrentPrefsSchemaVersion = 2

// AppPrefs stores user-scoped global defaults (~/.asterlab/app_prefs.json) that travel
// across vaults while preserving unknown keys from newer releases (FE-2026-021 D-021-2).
type AppPrefs struct {
	SchemaVersion   int                        `json:"schemaVersion"`
	ThemeSource     string                     `json:"themeSource,omitempty"`
	ThemePreset     string                     `json:"themePreset,omitempty"`
	LiquidGlass     *bool                      `json:"liquidGlass,omitempty"`
	TextScale       float32                    `json:"textScale,omitempty"`
	Density         string                     `json:"density,omitempty"`
	ReduceMotion    *bool                      `json:"reduceMotion,omitempty"`
	DefaultOpenMode string                     `json:"defaultOpenMode,omitempty"`
	Hotkeys         map[string]string          `json:"hotkeys,omitempty"`
	Extra           map[string]json.RawMessage `json:"-"`
}

// VaultPrefsOverride stores vault-scoped overrides (<Vault>/.asterlab/config.json subset)
// merged over AppPrefs (FE-2026-021 D-021-2). Only non-zero/explicit fields override AppPrefs.
type VaultPrefsOverride struct {
	SchemaVersion      int                        `json:"schemaVersion,omitempty"`
	ThemeSource        string                     `json:"themeSource,omitempty"`
	ThemePreset        string                     `json:"themePreset,omitempty"`
	LiquidGlass        *bool                      `json:"liquidGlass,omitempty"`
	TextScale          float32                    `json:"textScale,omitempty"`
	Density            string                     `json:"density,omitempty"`
	ReduceMotion       *bool                      `json:"reduceMotion,omitempty"`
	DefaultOpenMode    string                     `json:"defaultOpenMode,omitempty"`
	DefaultPlateFormat int                        `json:"defaultPlateFormat,omitempty"`
	DefaultExcessPct   int                        `json:"defaultExcessPct,omitempty"`
	TemplateFolder     string                     `json:"templateFolder,omitempty"`
	Hotkeys            map[string]string          `json:"hotkeys,omitempty"`
	Extra              map[string]json.RawMessage `json:"-"`
}

// EffectivePrefs holds the resolved preferences after merging VaultPrefsOverride over AppPrefs.
type EffectivePrefs struct {
	ThemeSource        string
	ThemePreset        string
	LiquidGlass        bool
	TextScale          float32
	Density            string
	ReduceMotion       bool
	DefaultOpenMode    string
	DefaultPlateFormat int
	DefaultExcessPct   int
	TemplateFolder     string
	Hotkeys            map[string]string
}

func migrateThemePreset(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "", "aurora", "obsidian":
		return theme.PresetPaper
	case theme.PresetPaper, theme.PresetWarm, theme.PresetAmber, theme.PresetZinc, theme.PresetDarkroom:
		return strings.ToLower(strings.TrimSpace(p))
	default:
		return strings.TrimSpace(p)
	}
}

func migrateOpenMode(m string) string {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "edit":
		return "edit"
	case "read", "run":
		return "run"
	default:
		return strings.TrimSpace(m)
	}
}

// MergePreferences computes effective preferences with Vault-level overrides taking
// precedence over App-level global defaults (FE-2026-021 D-021-2).
func MergePreferences(app AppPrefs, vault VaultPrefsOverride) EffectivePrefs {
	eff := EffectivePrefs{
		ThemeSource:        "system",
		ThemePreset:        theme.PresetPaper,
		LiquidGlass:        true,
		TextScale:          1.0,
		Density:            "default",
		ReduceMotion:       false,
		DefaultOpenMode:    "edit",
		DefaultPlateFormat: 96,
		DefaultExcessPct:   10,
		Hotkeys:            map[string]string{},
	}

	// Layer 1: App-level global defaults
	if v := strings.TrimSpace(app.ThemeSource); v != "" {
		eff.ThemeSource = v
	}
	if v := strings.TrimSpace(app.ThemePreset); v != "" {
		eff.ThemePreset = migrateThemePreset(v)
	}
	if app.LiquidGlass != nil {
		eff.LiquidGlass = *app.LiquidGlass
	}
	if app.TextScale > 0 {
		eff.TextScale = app.TextScale
	}
	if v := strings.TrimSpace(app.Density); v != "" {
		eff.Density = v
	}
	if app.ReduceMotion != nil {
		eff.ReduceMotion = *app.ReduceMotion
	}
	if v := strings.TrimSpace(app.DefaultOpenMode); v != "" {
		eff.DefaultOpenMode = migrateOpenMode(v)
	}
	for k, v := range app.Hotkeys {
		eff.Hotkeys[k] = v
	}

	// Layer 2: Vault-level overrides
	if v := strings.TrimSpace(vault.ThemeSource); v != "" {
		eff.ThemeSource = v
	}
	if v := strings.TrimSpace(vault.ThemePreset); v != "" {
		eff.ThemePreset = migrateThemePreset(v)
	}
	if vault.LiquidGlass != nil {
		eff.LiquidGlass = *vault.LiquidGlass
	}
	if vault.TextScale > 0 {
		eff.TextScale = vault.TextScale
	}
	if v := strings.TrimSpace(vault.Density); v != "" {
		eff.Density = v
	}
	if vault.ReduceMotion != nil {
		eff.ReduceMotion = *vault.ReduceMotion
	}
	if v := strings.TrimSpace(vault.DefaultOpenMode); v != "" {
		eff.DefaultOpenMode = migrateOpenMode(v)
	}
	if vault.DefaultPlateFormat > 0 {
		eff.DefaultPlateFormat = vault.DefaultPlateFormat
	}
	if vault.DefaultExcessPct > 0 {
		eff.DefaultExcessPct = vault.DefaultExcessPct
	}
	if v := strings.TrimSpace(vault.TemplateFolder); v != "" {
		eff.TemplateFolder = v
	}
	for k, v := range vault.Hotkeys {
		eff.Hotkeys[k] = v
	}
	return eff
}

// MarshalAppPrefs encodes AppPrefs while retaining all unknown Extra JSON fields.
func MarshalAppPrefs(p AppPrefs) ([]byte, error) {
	if p.SchemaVersion < CurrentPrefsSchemaVersion {
		p.SchemaVersion = CurrentPrefsSchemaVersion
	}
	p.ThemePreset = migrateThemePreset(p.ThemePreset)
	if p.DefaultOpenMode != "" {
		p.DefaultOpenMode = migrateOpenMode(p.DefaultOpenMode)
	}
	type alias AppPrefs
	baseBytes, err := json.Marshal(alias(p))
	if err != nil {
		return nil, err
	}
	merged := map[string]json.RawMessage{}
	for k, v := range p.Extra {
		merged[k] = v
	}
	if err := json.Unmarshal(baseBytes, &merged); err != nil {
		return nil, err
	}
	return json.MarshalIndent(merged, "", "  ")
}

// UnmarshalAppPrefs decodes AppPrefs, migrating legacy values and preserving unknown fields.
func UnmarshalAppPrefs(data []byte) (AppPrefs, error) {
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return AppPrefs{}, err
	}
	type alias AppPrefs
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return AppPrefs{}, err
	}
	p := AppPrefs(a)
	if p.ThemePreset != "" {
		p.ThemePreset = migrateThemePreset(p.ThemePreset)
	}
	if p.DefaultOpenMode != "" {
		p.DefaultOpenMode = migrateOpenMode(p.DefaultOpenMode)
	}
	known := map[string]bool{
		"schemaVersion": true, "themeSource": true, "themePreset": true,
		"liquidGlass": true, "textScale": true, "density": true,
		"reduceMotion": true, "defaultOpenMode": true, "hotkeys": true,
	}
	for k, v := range raw {
		if !known[k] {
			if p.Extra == nil {
				p.Extra = map[string]json.RawMessage{}
			}
			p.Extra[k] = v
		}
	}
	return p, nil
}

// LoadAppPrefs reads and migrates AppPrefs from path. Returns zero AppPrefs when missing.
func LoadAppPrefs(path string) (AppPrefs, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return AppPrefs{SchemaVersion: CurrentPrefsSchemaVersion}, nil
		}
		return AppPrefs{}, err
	}
	return UnmarshalAppPrefs(data)
}

// SaveAppPrefs atomically writes AppPrefs to path preserving unknown Extra JSON fields.
func SaveAppPrefs(path string, p AppPrefs) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := MarshalAppPrefs(p)
	if err != nil {
		return err
	}
	return asterdoc.WriteFileAtomic(path, data)
}

// ApplyEffectivePrefs applies merged App+Vault preferences to s.
func (s *Shell) ApplyEffectivePrefs(eff EffectivePrefs) {
	if s == nil {
		return
	}
	s.ThemeSource = eff.ThemeSource
	s.ThemePreset = eff.ThemePreset
	s.LiquidGlass = eff.LiquidGlass
	s.TextScale = eff.TextScale
	s.Density = eff.Density
	s.ReduceMotion = eff.ReduceMotion
	s.DefaultOpenMode = eff.DefaultOpenMode
	s.DefaultPlateFormat = eff.DefaultPlateFormat
	s.DefaultExcessPct = eff.DefaultExcessPct
	if s.Hotkeys == nil {
		s.Hotkeys = map[string]string{}
	}
	for k, v := range eff.Hotkeys {
		s.Hotkeys[k] = v
	}
}

// OpenSettingsNestedModal opens /login or /model as a TierModalNested layer stacked
// on top of Settings (TierModalMain) so Esc pops only the top layer back to Settings
// (FE-2026-021 D-021-1 / XC-2026-010).
func (s *Shell) OpenSettingsNestedModal(kind string, onDismiss func()) {
	if s == nil {
		return
	}
	layerID := nestedModalLayerID(kind)
	if layerID == "" {
		return
	}
	arb := s.layerArbiter()
	// Ensure Settings sits beneath on the canonical modal stack.
	if s.VaultSettingsOpen {
		arb.Register(LayerSpec{
			ID:            SettingsLayerID,
			Tier:          TierModalMain,
			BlocksTooltip: true,
			BlocksCanvas:  true,
			OnDismiss: func() bool {
				s.CloseSettings()
				return true
			},
		}, true)
	}
	arb.Register(LayerSpec{
		ID:            layerID,
		Tier:          TierModalNested,
		BlocksTooltip: true,
		BlocksCanvas:  true,
		OnDismiss: func() bool {
			if onDismiss != nil {
				onDismiss()
			}
			s.Invalidate()
			return true
		},
	}, true)
	s.Invalidate()
}

// CloseSettingsNestedModal explicitly dismisses a nested /login or /model layer without closing Settings.
func (s *Shell) CloseSettingsNestedModal(kind string) {
	if s == nil {
		return
	}
	layerID := nestedModalLayerID(kind)
	if layerID == "" {
		return
	}
	s.layerArbiter().Register(LayerSpec{ID: layerID}, false)
	s.Invalidate()
}

// IsSettingsNestedModalOpen reports whether the given nested modal (/login or /model) is open on the stack.
func (s *Shell) IsSettingsNestedModalOpen(kind string) bool {
	if s == nil {
		return false
	}
	layerID := nestedModalLayerID(kind)
	if layerID == "" {
		return false
	}
	for _, sp := range s.layerArbiter().OrderedSpecs() {
		if sp.ID == layerID {
			return true
		}
	}
	return false
}

func nestedModalLayerID(kind string) string {
	switch strings.ToLower(strings.TrimPrefix(strings.TrimSpace(kind), "/")) {
	case "login":
		return ModelHubLoginLayerID
	case "model":
		return ModelHubModelLayerID
	default:
		return ""
	}
}

// handleSettingsEscape routes Escape inside Settings through the XC-2026-010
// LayerStackArbiter so nested /login or /model modals (or plugin detail view)
// unwind cleanly one layer at a time before closing Settings itself.
func (s *Shell) handleSettingsEscape() bool {
	if s == nil {
		return false
	}
	arb := s.layerArbiter()
	if top, ok := arb.TopSpec(); ok && top.Tier > TierModalMain {
		_, consumed := s.UnwindTopOnEsc(false)
		return consumed
	}
	// When drilled into Settings -> 插件 -> detail, Esc returns to plugin list first.
	if s.SettingsView.Category == "plugins" && s.selectedSettingsPluginID != "" {
		s.setSelectedSettingsPluginID("")
		return true
	}
	s.VaultSettingsOpen = false
	s.signalPool().Bool("vault-settings-open", &s.VaultSettingsOpen).Set(false)
	arb.Register(LayerSpec{ID: SettingsLayerID}, false)
	arb.RestoreFocusFor(SettingsLayerID, currentUIContext())
	s.Invalidate()
	return true
}
