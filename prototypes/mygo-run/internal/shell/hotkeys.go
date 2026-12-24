package shell

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

const hotkeyUnboundSentinel = "none"

// isUnboundHotkeySpec reports whether spec explicitly represents an unbound shortcut.
func isUnboundHotkeySpec(spec string) bool {
	switch strings.ToLower(strings.TrimSpace(spec)) {
	case "", hotkeyUnboundSentinel, "unbound":
		return true
	default:
		return false
	}
}

// formatHotkeyKeyName returns a readable display/round-trip key name for ui.Key,
// filling punctuation keys (such as KeyBackslash) omitted by mygo's keyName().
func formatHotkeyKeyName(k ui.Key) string {
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		return string(rune('A' + k - ui.KeyA))
	case k >= ui.Key0 && k <= ui.Key9:
		return string(rune('0' + k - ui.Key0))
	case k >= ui.KeyF1 && k <= ui.KeyF12:
		return fmt.Sprintf("F%d", int(k-ui.KeyF1)+1)
	}
	switch k {
	case ui.KeyBackslash:
		return `\`
	case ui.KeySemicolon:
		return ";"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackquote:
		return "`"
	case ui.KeyQuote:
		return "'"
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	case ui.KeyMinus:
		return "-"
	case ui.KeyEqual:
		return "="
	case ui.KeyLeft:
		return "←"
	case ui.KeyRight:
		return "→"
	case ui.KeyUp:
		return "↑"
	case ui.KeyDown:
		return "↓"
	case ui.KeyEnter:
		return "Enter"
	case ui.KeyEscape:
		return "Esc"
	case ui.KeyBackspace:
		return "Backspace"
	case ui.KeyTab:
		return "Tab"
	case ui.KeySpace:
		return "Space"
	case ui.KeyDelete:
		return "Del"
	case ui.KeyHome:
		return "Home"
	case ui.KeyEnd:
		return "End"
	case ui.KeyPageUp:
		return "PageUp"
	case ui.KeyPageDown:
		return "PageDown"
	}
	return ""
}

// formatKeyShortcutDisplay formats a ui.KeyShortcut for keycaps and ShortcutRecorder,
// ensuring keys omitted by mygo's ShortcutText (e.g. Ctrl+\) never render blank.
func formatKeyShortcutDisplay(ks ui.KeyShortcut) string {
	if ks.IsZero() {
		return ""
	}
	if s := strings.TrimSpace(ks.String()); s != "" {
		return s
	}
	name := formatHotkeyKeyName(ks.Key)
	if name == "" {
		return ""
	}
	var parts []string
	if ks.Mods&ui.Super != 0 {
		parts = append(parts, "Super")
	}
	if ks.Mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if ks.Mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if ks.Mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	parts = append(parts, name)
	return strings.Join(parts, "+")
}

// formatKeyShortcutAccelerator serializes ks for settings persistence so keys omitted
// by mygo's Accelerator() (e.g. Ctrl+\) round-trip cleanly through parseHotkeySpec.
func formatKeyShortcutAccelerator(ks ui.KeyShortcut) string {
	if ks.IsZero() {
		return ""
	}
	if acc := strings.TrimSpace(ks.Accelerator()); acc != "" {
		return acc
	}
	return formatKeyShortcutDisplay(ks)
}

// formatHotkeySpecDisplay normalizes a stored hotkey spec for display. Unbound specs
// return "" so callers can omit keycaps or show an unbound placeholder.
func formatHotkeySpecDisplay(spec string) string {
	if isUnboundHotkeySpec(spec) {
		return ""
	}
	parsed := parseHotkeySpec(spec)
	if len(parsed) == 0 {
		return strings.TrimSpace(spec)
	}
	out := make([]string, 0, len(parsed))
	for _, hk := range parsed {
		if label := formatKeyShortcutDisplay(ui.KeyShortcut{Mods: hk.mods, Key: hk.key}); label != "" {
			out = append(out, label)
		}
	}
	return strings.Join(out, " / ")
}

// hotkeysConflict reports whether two hotkey specs share any bound (mods, key) chord.
// Explicitly unbound specs never conflict.
func hotkeysConflict(specA, specB string) bool {
	if isUnboundHotkeySpec(specA) || isUnboundHotkeySpec(specB) {
		return false
	}
	a := parseHotkeySpec(specA)
	b := parseHotkeySpec(specB)
	for _, ha := range a {
		for _, hb := range b {
			if ha == hb {
				return true
			}
		}
	}
	return false
}

type parsedHotkey struct {
	mods ui.Modifiers
	key  ui.Key
}

// parseHotkeySpec parses one or more slash-separated shortcut specs like
// "Ctrl+K / Ctrl+O", "Ctrl+Shift+R", "Alt+←", "Ctrl+\\", "F2", "Del".
// Explicitly unbound specs ("" / "none" / "unbound") return nil.
func parseHotkeySpec(spec string) []parsedHotkey {
	if isUnboundHotkeySpec(spec) {
		return nil
	}
	parts := strings.Split(spec, "/")
	var out []parsedHotkey
	for _, raw := range parts {
		raw = strings.TrimSpace(raw)
		if isUnboundHotkeySpec(raw) {
			continue
		}
		if hk, ok := parseSingleHotkey(raw); ok {
			out = append(out, hk)
		}
	}
	return out
}

func parseSingleHotkey(raw string) (parsedHotkey, bool) {
	tokens := strings.Split(raw, "+")
	var mods ui.Modifiers
	var keyToken string
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		switch strings.ToLower(tok) {
		case "ctrl", "cmd", "mod", "command", "control", "cmdorctrl":
			mods |= ui.Cmd
		case "shift":
			mods |= ui.Shift
		case "alt", "opt", "option":
			mods |= ui.Alt
		case "super", "meta", "win":
			mods |= ui.Super
		default:
			keyToken = tok
		}
	}
	if keyToken != "" {
		if k, ok := lookupUIKey(keyToken); ok {
			return parsedHotkey{mods: mods, key: k}, true
		}
	}
	if ks, err := ui.ParseKeyShortcut(strings.TrimSpace(raw)); err == nil && !ks.IsZero() {
		return parsedHotkey{mods: ks.Mods, key: ks.Key}, true
	}
	return parsedHotkey{}, false
}

// parsePrimaryKeyShortcut converts a stored hotkey spec (e.g. "Ctrl+K / Ctrl+O"
// or MyGo accelerator "Super+Shift+F") into a ui.KeyShortcut for ShortcutRecorder.
// Explicitly unbound specs return the zero ui.KeyShortcut.
func parsePrimaryKeyShortcut(spec string) ui.KeyShortcut {
	if isUnboundHotkeySpec(spec) {
		return ui.KeyShortcut{}
	}
	if parsed := parseHotkeySpec(spec); len(parsed) > 0 {
		return ui.KeyShortcut{Mods: parsed[0].mods, Key: parsed[0].key}
	}
	if ks, err := ui.ParseKeyShortcut(strings.TrimSpace(spec)); err == nil && !ks.IsZero() {
		return ks
	}
	return ui.KeyShortcut{}
}

func lookupUIKey(tok string) (ui.Key, bool) {
	if len(tok) == 1 {
		ch := strings.ToUpper(tok)[0]
		if ch >= 'A' && ch <= 'Z' {
			return ui.KeyA + ui.Key(ch-'A'), true
		}
		if ch >= '0' && ch <= '9' {
			return ui.Key0 + ui.Key(ch-'0'), true
		}
		switch ch {
		case '\\':
			return ui.KeyBackslash, true
		case ',':
			return ui.KeyComma, true
		case '.':
			return ui.KeyPeriod, true
		case '/':
			return ui.KeySlash, true
		case ';':
			return ui.KeySemicolon, true
		case '-':
			return ui.KeyMinus, true
		case '=':
			return ui.KeyEqual, true
		case '[':
			return ui.KeyBracketLeft, true
		case ']':
			return ui.KeyBracketRight, true
		case '`':
			return ui.KeyBackquote, true
		case '\'':
			return ui.KeyQuote, true
		}
	}
	switch strings.ToLower(tok) {
	case "←", "left", "arrowleft":
		return ui.KeyLeft, true
	case "→", "right", "arrowright":
		return ui.KeyRight, true
	case "↑", "up", "arrowup":
		return ui.KeyUp, true
	case "↓", "down", "arrowdown":
		return ui.KeyDown, true
	case "esc", "escape":
		return ui.KeyEscape, true
	case "enter", "return":
		return ui.KeyEnter, true
	case "tab":
		return ui.KeyTab, true
	case "space":
		return ui.KeySpace, true
	case "backspace":
		return ui.KeyBackspace, true
	case "del", "delete":
		return ui.KeyDelete, true
	case "home":
		return ui.KeyHome, true
	case "end":
		return ui.KeyEnd, true
	case "pageup", "pgup":
		return ui.KeyPageUp, true
	case "pagedown", "pgdn":
		return ui.KeyPageDown, true
	case "f1":
		return ui.KeyF1, true
	case "f2":
		return ui.KeyF2, true
	case "f3":
		return ui.KeyF3, true
	case "f4":
		return ui.KeyF4, true
	case "f5":
		return ui.KeyF5, true
	case "f6":
		return ui.KeyF6, true
	case "f7":
		return ui.KeyF7, true
	case "f8":
		return ui.KeyF8, true
	case "f9":
		return ui.KeyF9, true
	case "f10":
		return ui.KeyF10, true
	case "f11":
		return ui.KeyF11, true
	case "f12":
		return ui.KeyF12, true
	}
	return 0, false
}

// bindHotkey registers fn for every shortcut bound to commandID (customized in
// Settings or default fallback) for the lifetime of the current component.
// If s.Hotkeys[commandID] is explicitly set to "" / "none" / "unbound", no key is bound.
func (s *Shell) bindHotkey(commandID string, fn func(), fallback ...parsedHotkey) {
	if s.Hotkeys != nil {
		if raw, explicit := s.Hotkeys[commandID]; explicit && isUnboundHotkeySpec(raw) {
			return
		}
	}
	spec := s.HotkeyDisplay(commandID)
	if isUnboundHotkeySpec(spec) {
		return
	}
	parsed := parseHotkeySpec(spec)
	if len(parsed) == 0 {
		parsed = fallback
	}
	for _, hk := range parsed {
		ui.Shortcut(hk.mods, hk.key, func() {
			fn()
			s.Invalidate()
		})
	}
}
