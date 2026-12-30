package asterdoc

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labguide"
	"asterlab-mygo-prototype/internal/theme"
)

var materialScaleOptions = []struct {
	Mult  float64
	Label string
	Key   string
}{
	{0.5, "×0.5", "1"},
	{1.0, "×1", "2"},
	{2.0, "×2", "3"},
	{5.0, "×5", "4"},
}

// StenoToastHandler routes PrepPad notifications through the host Shell.PushToast
// so direct c.AddToast calls can be avoided without changing View struct layout.
type StenoToastHandler func(title, tone, action string, onAction func())

var (
	stenoMetaMu        sync.Mutex
	stenoComposingMap  = map[*View]bool{}
	stenoToastHandlers = map[*View]StenoToastHandler{}
)

// SetStenoToastHandler registers a host notification handler (e.g. Shell.PushToast) for v.
func (v *View) SetStenoToastHandler(fn StenoToastHandler) {
	if v == nil {
		return
	}
	stenoMetaMu.Lock()
	defer stenoMetaMu.Unlock()
	if fn == nil {
		delete(stenoToastHandlers, v)
		return
	}
	stenoToastHandlers[v] = fn
}

func (v *View) isStenoScratchComposing() bool {
	if v == nil {
		return false
	}
	stenoMetaMu.Lock()
	defer stenoMetaMu.Unlock()
	return stenoComposingMap[v]
}

func (v *View) setStenoScratchComposing(composing bool) {
	if v == nil {
		return
	}
	stenoMetaMu.Lock()
	defer stenoMetaMu.Unlock()
	if composing {
		stenoComposingMap[v] = true
		return
	}
	delete(stenoComposingMap, v)
}

func (v *View) emitStenoToast(c *ui.Context, title, tone, action string, onAction func()) {
	if v != nil {
		stenoMetaMu.Lock()
		handler := stenoToastHandlers[v]
		stenoMetaMu.Unlock()
		if handler != nil {
			handler(title, tone, action, onAction)
			return
		}
	}
	if c == nil {
		return
	}
	c.AddToast(ui.Toast{
		Title:    title,
		Type:     tone,
		Action:   action,
		OnAction: onAction,
	})
}

// MaterialsRows builds the aggregated experiment Materials Table (BOM) rows from the
// current document and optional MaterialsPantryProvider snapshot.
func (v *View) MaterialsRows(asOf time.Time) []labguide.MaterialRow {
	if v == nil || v.Doc == nil {
		return nil
	}
	var pantry []labguide.PantryStockSnapshot
	if v.frameCacheActive {
		pantry = v.framePantrySnaps
	} else if v.MaterialsPantryProvider != nil {
		pantry = v.MaterialsPantryProvider()
	}
	return CachedBuildMaterialsTable(v.Doc.Source, pantry, asOf)
}

func (v *View) materialsPantrySnapshot() []labguide.PantryStockSnapshot {
	if v == nil || v.MaterialsPantryProvider == nil {
		return nil
	}
	return v.MaterialsPantryProvider()
}

// MaterialsExpanded reports whether the passive Materials Table section is expanded.
func (v *View) MaterialsExpanded() bool {
	return v != nil && v.materialsExpanded
}

// SetMaterialsExpanded sets the expanded state of the passive Materials Table section.
func (v *View) SetMaterialsExpanded(open bool) {
	if v == nil {
		return
	}
	v.materialsExpanded = open
}

// StenoPadOpen reports whether the floating Style A「备料速记本」is open.
func (v *View) StenoPadOpen() bool {
	return v != nil && v.stenoOpen
}

func (v *View) restoreLastLiveEditorFocus() {
	if v == nil || v.lastFocusedLiveKey == "" || v.liveEditors == nil {
		return
	}
	ent := v.liveEditors[v.lastFocusedLiveKey]
	if ent == nil || !ent.edEl.Valid() {
		return
	}
	el := ent.edEl
	if c := ui.Current(); c != nil {
		c.Post(func() {
			if el.Valid() {
				el.Focus(ui.FocusOptions{PreventScroll: true})
			}
		})
	} else {
		el.Focus(ui.FocusOptions{PreventScroll: true})
	}
}

// SetStenoPadOpen opens or closes the floating Style A「备料速记本」.
func (v *View) SetStenoPadOpen(open bool) {
	if v == nil {
		return
	}
	if v.stenoOpen == open {
		return
	}
	v.stenoOpen = open
	if open {
		v.stenoNeedFocus = true
	} else {
		v.stenoScratchFocused = false
		v.stenoNeedFocus = false
		v.restoreLastLiveEditorFocus()
	}
	v.bumpStenoRev()
}

// ToggleStenoPad toggles the floating Style A「备料速记本」open/closed.
func (v *View) ToggleStenoPad() {
	if v == nil {
		return
	}
	v.SetStenoPadOpen(!v.stenoOpen)
}

func (v *View) ensureMaterialsRevSig() {
	if v.materialsRevSig == nil {
		v.materialsRevSig = ui.NewSignal(0)
	}
}

func (v *View) ensureStenoRevSig() {
	if v.stenoRevSig == nil {
		v.stenoRevSig = ui.NewSignal(0)
	}
}

func (v *View) ensureStenoScratchSig() *ui.Signal[string] {
	if v.stenoScratchSig == nil {
		v.stenoScratchSig = ui.NewSignal(v.stenoScratch)
	}
	return v.stenoScratchSig
}

func (v *View) bumpMaterialsRev() {
	v.ensureMaterialsRevSig()
	v.materialsRevSig.Set(v.materialsRevSig.Peek() + 1)
	v.invalidate()
}

func (v *View) bumpStenoRev() {
	v.ensureStenoRevSig()
	v.stenoRevSig.Set(v.stenoRevSig.Peek() + 1)
	v.invalidate()
}

func (v *View) materialScale(key string) float64 {
	if v == nil || v.materialsScaleMap == nil {
		return 1.0
	}
	if m, ok := v.materialsScaleMap[key]; ok && m > 0 {
		return m
	}
	return 1.0
}

func (v *View) setMaterialScale(key string, mult float64) {
	if v == nil || mult <= 0 {
		return
	}
	if v.materialsScaleMap == nil {
		v.materialsScaleMap = map[string]float64{}
	}
	v.materialsScaleMap[key] = mult
	// Pin the row so clicking a multiplier on desktop keeps the card steady.
	v.materialsPinnedKey = key
	v.bumpMaterialsRev()
	v.bumpStenoRev()
}

func (v *View) isMaterialChecked(key string) bool {
	return v != nil && v.materialsCheckedMap != nil && v.materialsCheckedMap[key]
}

func (v *View) toggleMaterialChecked(key string) {
	if v == nil {
		return
	}
	if v.materialsCheckedMap == nil {
		v.materialsCheckedMap = map[string]bool{}
	}
	v.materialsCheckedMap[key] = !v.materialsCheckedMap[key]
	v.bumpMaterialsRev()
	v.bumpStenoRev()
}

func (v *View) toggleMaterialPinned(key string) {
	if v == nil {
		return
	}
	v.ensureMaterialsRevSig()
	if v.materialsPinnedKey == key {
		v.materialsPinnedKey = ""
		if v.materialsHoveredKey == key {
			v.materialsHoveredKey = ""
		}
	} else {
		v.materialsPinnedKey = key
		if v.materialsHoveredKey != key {
			v.materialsHoveredKey = ""
		}
	}
	v.bumpMaterialsRev()
}

func materialPantryLocText(row labguide.MaterialRow) string {
	if !row.InPantry {
		return ""
	}
	loc := strings.TrimSpace(row.Location)
	slot := strings.TrimSpace(row.BoxSlot)
	switch {
	case loc != "" && slot != "" && !strings.Contains(loc, slot):
		return loc + " · " + slot
	case loc != "":
		return loc
	case slot != "":
		return slot
	default:
		return ""
	}
}

func materialStockNotices(row labguide.MaterialRow) []string {
	var out []string
	for _, n := range row.Notices {
		s := strings.TrimSpace(n)
		if strings.Contains(s, "余量不足") || strings.Contains(s, "已过期") || strings.Contains(s, "临期") {
			out = append(out, s)
		}
	}
	return out
}

func materialSpecText(row labguide.MaterialRow) string {
	if spec := strings.TrimSpace(row.SpecSummary); spec != "" {
		return spec
	}
	if row.RequiredQty > 0 {
		qtyText := formatNumber(round4(row.RequiredQty))
		if unit := strings.TrimSpace(row.RequiredUnit); unit != "" {
			qtyText += " " + unit
		}
		return qtyText
	}
	return ""
}

func materialHasPrepInfo(row labguide.MaterialRow) bool {
	return strings.TrimSpace(row.PrepAction) != "" || strings.TrimSpace(row.PrepRecipe) != ""
}

func materialPrepText(row labguide.MaterialRow, mult float64) string {
	if scaled := strings.TrimSpace(row.FormatScaledPrep(mult)); scaled != "" {
		return scaled
	}
	if action := strings.TrimSpace(row.PrepAction); action != "" {
		return action
	}
	return strings.TrimSpace(row.PrepRecipe)
}

func (v *View) materialHasCardContent(row labguide.MaterialRow) bool {
	if materialPrepText(row, v.materialScale(row.Key)) != "" {
		return true
	}
	if strings.TrimSpace(row.SafetyTip) != "" {
		return true
	}
	if row.InPantry && v.OnLocatePantryCode != nil {
		return true
	}
	return false
}

// stenoPrepSwitchRows returns the items displayed in the P.2 quick-switch strip.
// Prefers items with preparation instructions; falls back to all rows if none qualify.
func stenoPrepSwitchRows(rows []labguide.MaterialRow) []labguide.MaterialRow {
	var prep []labguide.MaterialRow
	for _, r := range rows {
		if materialHasPrepInfo(r) {
			prep = append(prep, r)
		}
	}
	if len(prep) > 0 {
		return prep
	}
	return rows
}

func (v *View) stenoClampCursor(rows []labguide.MaterialRow) int {
	if len(rows) == 0 {
		v.stenoCursor = 0
		return 0
	}
	if v.stenoCursor < 0 {
		v.stenoCursor = 0
	}
	if v.stenoCursor >= len(rows) {
		v.stenoCursor = len(rows) - 1
	}
	return v.stenoCursor
}

func (v *View) stenoResolveFocusedRow(rows []labguide.MaterialRow) (labguide.MaterialRow, bool) {
	if len(rows) == 0 {
		return labguide.MaterialRow{}, false
	}
	if v.stenoFocusKey != "" {
		for _, r := range rows {
			if r.Key == v.stenoFocusKey {
				return r, true
			}
		}
	}
	// Default to the first prep-able row, or the cursor row.
	cur := v.stenoClampCursor(rows)
	if cur >= 0 && cur < len(rows) {
		v.stenoFocusKey = rows[cur].Key
		return rows[cur], true
	}
	prepRows := stenoPrepSwitchRows(rows)
	v.stenoFocusKey = prepRows[0].Key
	return prepRows[0], true
}

func (v *View) stenoSelectFocusKey(rows []labguide.MaterialRow, key string) {
	v.stenoFocusKey = key
	for i, r := range rows {
		if r.Key == key {
			v.stenoCursor = i
			break
		}
	}
	v.bumpStenoRev()
}

// HandleStenoKey handles desktop keyboard flow inside the open Style A floating steno pad.
// Returns true if the event was consumed.
//
// Escape strictly unwinds 3 layers:
//  1. If the scratchpad input is focused -> unfocus back to the pad.
//  2. Else if flipped to P.2 -> flip back to P.1 checklist.
//  3. Else on P.1 -> close the steno pad.
func (v *View) HandleStenoKey(key ui.Key, mods ui.Modifiers) bool {
	if v == nil || !v.stenoOpen {
		return false
	}
	// Never intercept OS/app modified chords (Ctrl+C, Alt+M, Super+K, etc.).
	if mods&(ui.Ctrl|ui.Alt|ui.Super) != 0 {
		return false
	}

	if key == ui.KeyEscape && mods == 0 {
		if v.stenoScratchFocused {
			v.stenoScratchFocused = false
			v.stenoNeedFocus = true
			v.bumpStenoRev()
			return true
		}
		if v.stenoFlipped {
			v.stenoFlipped = false
			v.stenoNeedFocus = true
			v.bumpStenoRev()
			return true
		}
		v.stenoOpen = false
		v.stenoNeedFocus = false
		v.restoreLastLiveEditorFocus()
		v.bumpStenoRev()
		return true
	}

	rows := v.MaterialsRows(time.Now())

	if key == ui.KeyTab && (mods == 0 || mods == ui.Shift) {
		v.stenoFlipped = !v.stenoFlipped
		if v.stenoFlipped {
			_, _ = v.stenoResolveFocusedRow(rows)
		} else {
			v.stenoScratchFocused = false
			v.stenoNeedFocus = true
		}
		v.bumpStenoRev()
		return true
	}

	// While typing inside the scratchpad input, let all normal typing keys pass through.
	if v.stenoScratchFocused {
		return false
	}

	if !v.stenoFlipped {
		// P.1: checklist / BOM page
		if len(rows) == 0 {
			return false
		}
		cur := v.stenoClampCursor(rows)
		switch key {
		case ui.KeyDown:
			if cur < len(rows)-1 {
				v.stenoCursor = cur + 1
				v.bumpStenoRev()
			}
			return true
		case ui.KeyUp:
			if cur > 0 {
				v.stenoCursor = cur - 1
				v.bumpStenoRev()
			}
			return true
		case ui.KeySpace:
			v.toggleMaterialChecked(rows[cur].Key)
			return true
		case ui.KeyEnter, ui.KeyRight:
			v.stenoFocusKey = rows[cur].Key
			v.stenoFlipped = true
			v.bumpStenoRev()
			return true
		}
		return false
	}

	// P.2: flipped prep / scratch page
	switch key {
	case ui.KeyLeft:
		v.stenoFlipped = false
		v.stenoNeedFocus = true
		v.bumpStenoRev()
		return true
	case ui.Key1:
		if row, ok := v.stenoResolveFocusedRow(rows); ok && strings.TrimSpace(row.CalcMode) != "" {
			v.setMaterialScale(row.Key, 0.5)
			return true
		}
	case ui.Key2:
		if row, ok := v.stenoResolveFocusedRow(rows); ok && strings.TrimSpace(row.CalcMode) != "" {
			v.setMaterialScale(row.Key, 1.0)
			return true
		}
	case ui.Key3:
		if row, ok := v.stenoResolveFocusedRow(rows); ok && strings.TrimSpace(row.CalcMode) != "" {
			v.setMaterialScale(row.Key, 2.0)
			return true
		}
	case ui.Key4:
		if row, ok := v.stenoResolveFocusedRow(rows); ok && strings.TrimSpace(row.CalcMode) != "" {
			v.setMaterialScale(row.Key, 5.0)
			return true
		}
	case ui.KeyBracketLeft, ui.KeyUp:
		switchRows := stenoPrepSwitchRows(rows)
		if len(switchRows) > 0 {
			focused, _ := v.stenoResolveFocusedRow(rows)
			idx := 0
			for i, r := range switchRows {
				if r.Key == focused.Key {
					idx = i
					break
				}
			}
			nextIdx := idx - 1
			if nextIdx < 0 {
				nextIdx = len(switchRows) - 1
			}
			v.stenoSelectFocusKey(rows, switchRows[nextIdx].Key)
			return true
		}
	case ui.KeyBracketRight, ui.KeyDown:
		switchRows := stenoPrepSwitchRows(rows)
		if len(switchRows) > 0 {
			focused, _ := v.stenoResolveFocusedRow(rows)
			idx := 0
			for i, r := range switchRows {
				if r.Key == focused.Key {
					idx = i
					break
				}
			}
			nextIdx := (idx + 1) % len(switchRows)
			v.stenoSelectFocusKey(rows, switchRows[nextIdx].Key)
			return true
		}
	case ui.KeyL:
		if row, ok := v.stenoResolveFocusedRow(rows); ok && row.InPantry && v.OnLocatePantryCode != nil {
			v.OnLocatePantryCode(firstNonEmpty(row.PantryID, row.DisplayName))
			return true
		}
	}
	return false
}

// stenoPalette captures the Style A architectural minimalist paper palette.
// Dark mode deliberately elevates the paper slab above dark canvases so it never blends in.
type stenoPalette struct {
	p1Bg         style.Color
	p2Bg         style.Color
	cardBg       style.Color
	scratchBg    style.Color
	border       style.Color
	rimTop       style.Color
	holeBg       style.Color
	wireColor    style.Color
	greggDivider style.Color
	shadow1      style.BoxShadow
	shadow2      style.BoxShadow
}

func resolveStenoPalette(tok theme.Tokens) stenoPalette {
	if tok.Dark {
		return stenoPalette{
			p1Bg:         tok.Elevated.Mix(tok.Text, 0.08),
			p2Bg:         tok.Elevated.Mix(tok.Text, 0.11),
			cardBg:       tok.Elevated.Mix(tok.Text, 0.04),
			scratchBg:    tok.RecessedWell,
			border:       tok.BorderStrong,
			rimTop:       tok.SpecularRimTop,
			holeBg:       tok.Canvas,
			wireColor:    tok.TextMuted.Mix(tok.Text, 0.35),
			greggDivider: tok.Line2,
			shadow1:      style.BoxShadow{X: 0, Y: 14, Blur: 36, Spread: 0, Color: tok.ShadowColor.Alpha(0.85)},
			shadow2:      style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: tok.ShadowColor.Alpha(0.65)},
		}
	}
	return stenoPalette{
		p1Bg:         tok.Surface,
		p2Bg:         tok.Surface.Mix(tok.Elevated, 0.35),
		cardBg:       tok.Surface,
		scratchBg:    tok.RecessedWell,
		border:       tok.Line2,
		rimTop:       tok.SpecularRimTop,
		holeBg:       tok.RecessedWell,
		wireColor:    tok.TextMuted.Alpha(0.72),
		greggDivider: tok.Line1,
		shadow1:      style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: tok.ShadowColor.Alpha(0.85)},
		shadow2:      style.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: tok.ShadowColor.Alpha(0.40)},
	}
}

// renderStenoCoilBar draws a refined architectural binding margin with precision
// punched holes and sleek vertical binding pins aligned to AsterLab's 90/10 aesthetic.
func renderStenoCoilBar(tok theme.Tokens, pal stenoPalette, ringCount int) {
	ui.Column().Style(style.Width(style.Fill), style.NoShrink(true)).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(float32(tok.Spacing20)),
			style.Padding(0, float32(tok.Spacing20)),
			style.Align(style.End),
			style.Justify(style.SpaceBetween),
		).Children(func() {
			for i := 0; i < ringCount; i++ {
				ui.Box().Style(
					style.Width(float32(tok.Spacing12)),
					style.Height(float32(tok.Spacing20)),
					style.Align(style.Center),
					style.Justify(style.End),
					style.Padding(0, 0, float32(tok.Spacing4), 0),
				).Children(func() {
					// Clean circular punched hole.
					ui.Box().Style(
						style.Width(6),
						style.Height(6),
						style.Radius(float32(tok.PillRadius)),
						style.Background(pal.holeBg),
						style.BorderWidth(1),
						style.BorderColor(tok.Line1),
					)
					// Single refined rounded metallic binding pin arching cleanly into the hole center.
					ui.Box().Style(
						style.Position(style.Absolute),
						style.Top(0),
						style.Left(5),
						style.Width(2),
						style.Height(float32(tok.Spacing12)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(pal.wireColor),
					)
				})
			}
		})
		ui.Box().Style(
			style.Width(style.Fill),
			style.Height(1),
			style.Background(tok.HairlineDivider),
		)
	})
}

// RenderFloatingStenoPad renders the desktop Style A floating right-edge bookmark tab
// (when collapsed and document has >=1 material) and the slide-out twin-ring「备料速记本」
// panel (when open) with P.1 checklist, P.2 prep/scratch page, and full keyboard flow.
func (v *View) RenderFloatingStenoPad(tok theme.Tokens) {
	if v == nil || v.Doc == nil {
		return
	}
	if v.ShellPrepPadOpen != nil && v.ShellPrepPadOpen() {
		return
	}
	v.ensureMaterialsRevSig()
	v.ensureStenoRevSig()
	pal := resolveStenoPalette(tok)

	ui.Dynamic(func() {
		_ = v.materialsRevSig.Get()
		_ = v.stenoRevSig.Get()
		rows := v.MaterialsRows(time.Now())

		if !v.stenoOpen {
			if len(rows) == 0 {
				return
			}
			v.renderStenoBookmark(tok, pal, len(rows))
			return
		}

		// Register global Esc while Prep Pad is open so Esc dismisses even if focus returned to editor.
		// Never hijack Esc while an active IME composition is open in the scratchpad input.
		ui.Shortcut(0, ui.KeyEscape, func() {
			if v.isStenoScratchComposing() {
				return
			}
			v.HandleStenoKey(ui.KeyEscape, 0)
		})

		paperBg := pal.p1Bg
		if v.stenoFlipped {
			paperBg = pal.p2Bg
		}
		minH := float32(236)
		maxH := float32(540)
		if v.stenoFlipped {
			minH = float32(196)
		}
		bottomInset := float32(tok.Spacing48 + tok.Spacing16)
		if c := ui.Current(); c != nil {
			if wh := c.Size().Peek().Height; wh > 0 {
				if wh < 560 {
					bottomInset = float32(tok.Spacing20)
				}
				capH := wh*0.66 - bottomInset
				if capH < minH {
					capH = minH
				}
				if capH < maxH {
					maxH = capH
				}
			}
		}
		var desiredH float32
		if !v.stenoFlipped {
			itemCount := max(len(rows), 1)
			desiredH = float32(156) + float32(itemCount)*56
		} else {
			// Compact adaptive height for Page 2 (配液草稿页): size tightly to actual content
			// so empty/short scratchpads never leave a 220px void.
			desiredH = float32(204)
			if len(stenoPrepSwitchRows(rows)) > 1 {
				desiredH += float32(34)
			}
			if focusedRow, hasF := v.stenoResolveFocusedRow(rows); hasF {
				desiredH += float32(96)
				if strings.TrimSpace(focusedRow.SoluteDetail) != "" {
					desiredH += float32(24)
				}
				if strings.TrimSpace(focusedRow.SafetyTip) != "" {
					desiredH += float32(28)
				}
				if strings.TrimSpace(focusedRow.CalcMode) != "" {
					desiredH += float32(32)
				}
			}
			if strings.TrimSpace(v.stenoScratch) != "" {
				desiredH += float32(44)
			}
		}
		padH := min(max(desiredH, minH), maxH)

		padEl := ui.Column().Key("steno-pad-panel").
			Focusable().
			TabStop(false).
			AutoFocus(ui.FocusOptions{PreventScroll: true}).
			Style(
				style.Position(style.Absolute),
				style.Right(float32(tok.Spacing16)),
				style.Bottom(bottomInset),
				style.Height(padH),
				style.MinHeight(minH),
				style.MaxHeight(maxH),
				style.Width(style.Percent(34)),
				style.MinWidth(296),
				style.MaxWidth(332),
				style.ZIndex(40),
				style.Radius(float32(tok.DialogRadius)),
				style.Background(paperBg),
				style.BorderWidth(1),
				style.BorderColor(pal.border),
				style.Overflow(style.Clip),
				style.Shadow(pal.shadow1, pal.shadow2),
				style.Enter(style.Opacity(0), style.X(float32(tok.Spacing24))),
				style.Exit(style.Opacity(0), style.X(float32(tok.Spacing24))),
				ui.Animate(&ui.Transition{Animation: theme.MotionDrawer, Colors: true, Opacity: true, Pose: true}),
			)
		v.stenoPadRootEl = padEl
		padEl.OnKey(func(ev ui.KeyEvent) bool {
			return v.HandleStenoKey(ev.Key, ev.Mods)
		})

		if v.stenoNeedFocus {
			v.stenoNeedFocus = false
			if c := ui.Current(); c != nil {
				c.Post(func() {
					if v.stenoPadRootEl.Valid() {
						v.stenoPadRootEl.Focus(ui.FocusOptions{PreventScroll: true})
					}
				})
			}
		}

		padEl.Children(func() {
			// Top 1px specular architectural rim highlight.
			ui.Box().Style(
				style.Position(style.Absolute),
				style.Top(0),
				style.Left(0),
				style.Right(0),
				style.Height(1),
				style.Background(pal.rimTop),
				style.ZIndex(2),
			)
			renderStenoCoilBar(tok, pal, 9)
			v.renderStenoPadBody(tok, pal, rows, false)
		})
	})
}

func (v *View) renderStenoBookmark(tok theme.Tokens, pal stenoPalette, count int) {
	dotSize := float32(tok.Spacing4) * 1.25
	bm := ui.ButtonBase().Key("steno-bookmark").
		Style(
			style.Position(style.Absolute),
			style.Right(0),
			style.Top(style.Percent(38)),
			style.ZIndex(30),
			style.Direction(style.Vertical),
			style.Align(style.Center),
			style.Padding(float32(tok.Spacing12), float32(tok.Spacing8)),
			style.Gap(float32(tok.Spacing4)),
			style.Radius(float32(tok.PanelRadius), 0, 0, float32(tok.PanelRadius)),
			style.Background(pal.p1Bg),
			style.BorderWidth(1, 0, 1, 1),
			style.BorderColor(pal.border),
			style.Shadow(pal.shadow2),
			style.Hover(style.Background(pal.p2Bg)),
			ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
		).
		Label("打开备料速记本")
	bm.Children(func() {
		ui.Box().Style(
			style.Width(dotSize),
			style.Height(dotSize),
			style.Radius(float32(tok.PillRadius)),
			style.Background(tok.Accent.Alpha(0.75)),
		)
		ui.Text("材").Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontWeight(style.Medium),
			style.TextColor(tok.Text),
			style.SingleLine(true),
		)
		ui.Text("料").Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontWeight(style.Medium),
			style.TextColor(tok.Text),
			style.SingleLine(true),
		)
		ui.Text(strconv.Itoa(count)).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.TextColor(tok.TextMuted),
			style.FontFeatures("tnum"),
			style.SingleLine(true),
		)
	})
	bm.OnClick(func() {
		if v.OnOpenShellPrepPad != nil {
			v.OnOpenShellPrepPad()
			return
		}
		v.SetStenoPadOpen(true)
	})
}

// RenderStenoPage1Body renders the live document materials checklist inside the
// unified Shell-level PrepPad P.1 body so materials & box slots persist across tabs.
func (v *View) RenderStenoPage1Body(tok theme.Tokens, onOpenScratch func()) {
	if v == nil || v.Doc == nil {
		return
	}
	v.ensureMaterialsRevSig()
	v.ensureStenoRevSig()
	pal := resolveStenoPalette(tok)
	padH := float32(tok.Spacing12)

	ui.Dynamic(func() {
		_ = v.materialsRevSig.Get()
		_ = v.stenoRevSig.Get()
		rows := v.MaterialsRows(time.Now())

		if len(rows) == 0 {
			ui.Column().Key("shell-preppad-p1-empty").Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing16), padH),
				style.Align(style.Start),
				style.Gap(float32(tok.Spacing12)),
			).Children(func() {
				ui.Text("正文写上试剂或配液（如 50 mM Tris-HCl 100 mL）后自动汇总在此").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.LineHeight(1.5),
				)
				if onOpenScratch != nil {
					gotoBtn := ui.ButtonBase().Key("shell-preppad-goto-p2").Label("打开速算页").Style(
						style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(style.Transparent),
						style.BorderWidth(1),
						style.BorderColor(tok.Line2),
						style.Hover(style.Background(tok.GhostHover)),
					)
					gotoBtn.Children(func() {
						ui.Text("打开速算页 →").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true))
					})
					gotoBtn.OnClick(onOpenScratch)
				}
			})
			return
		}

		// 2-column Gregg header with center vertical line.
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(0, padH),
			style.Align(style.Stretch),
			style.NoShrink(true),
		).Children(func() {
			ui.Row().Style(
				style.Grow(7),
				style.MinWidth(0),
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8), float32(tok.Spacing4), 0),
				style.Align(style.Center),
				style.Justify(style.Start),
			).Children(func() {
				ui.Text("材料 · 盒位").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			})
			ui.Box().Style(style.Width(1), style.AlignSelf(style.Stretch), style.Background(pal.greggDivider))
			ui.Row().Style(
				style.Grow(5),
				style.MinWidth(0),
				style.Padding(float32(tok.Spacing4), 0, float32(tok.Spacing4), float32(tok.Spacing8)),
				style.Align(style.Center),
				style.Justify(style.End),
			).Children(func() {
				ui.Text("浓度 · 用量").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))

		checkedCount := 0
		for _, r := range rows {
			if v.isMaterialChecked(r.Key) {
				checkedCount++
			}
		}
		if v.stenoP1Scroll == nil {
			v.stenoP1Scroll = ui.NewScrollState()
		}
		ui.ScrollView().Key("shell-preppad-p1-scroll").TrackScroll(v.stenoP1Scroll).Style(
			style.Width(style.Fill),
			style.MinHeight(120),
			style.MaxHeight(260),
		).Children(func() {
			ui.Column().Key("shell-preppad-p1-list").Style(style.Width(style.Fill)).Children(func() {
				for i, row := range rows {
					v.renderStenoRow(tok, pal, row, i, false, false, padH)
				}
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing4), padH),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.NoShrink(true),
		).Children(func() {
			ui.Text(fmt.Sprintf("已备 %d/%d", checkedCount, len(rows))).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.FontFeatures("tnum"),
				style.SingleLine(true),
			)
		})
	})
}

// RenderMaterialsMobileSheet renders the Style A twin-ring「备料速记本」adapted for
// mobile touch bottom sheets with elevated dark-mode contrast, >=44px rows, local
// checkmarks, dynamic scaling, and transient scratchpad calculation.
func (v *View) RenderMaterialsMobileSheet(tok theme.Tokens) {
	if v == nil || v.Doc == nil {
		return
	}
	v.ensureMaterialsRevSig()
	v.ensureStenoRevSig()
	rows := v.MaterialsRows(time.Now())
	pal := resolveStenoPalette(tok)

	ui.Dynamic(func() {
		_ = v.materialsRevSig.Get()
		_ = v.stenoRevSig.Get()

		paperBg := pal.p1Bg
		if v.stenoFlipped {
			paperBg = pal.p2Bg
		}
		sheet := ui.Column().Key("m-steno-sheet").Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Radius(float32(tok.DialogRadius)),
			style.Background(paperBg),
			style.BorderWidth(1),
			style.BorderColor(pal.border),
			style.Overflow(style.Clip),
			style.Shadow(pal.shadow1, pal.shadow2),
		)
		sheet.Children(func() {
			// Top 1px specular silver rim highlight.
			ui.Box().Style(
				style.Position(style.Absolute),
				style.Top(0),
				style.Left(0),
				style.Right(0),
				style.Height(1),
				style.Background(pal.rimTop),
				style.ZIndex(2),
			)
			renderStenoCoilBar(tok, pal, 10)
			v.renderStenoPadBody(tok, pal, rows, true)
		})
	})
}

func (v *View) renderStenoPadBody(tok theme.Tokens, pal stenoPalette, rows []labguide.MaterialRow, mobileTouch bool) {
	// Header bar: page title + page number + flip button + close button.
	v.renderStenoHeader(tok, mobileTouch, rows)

	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(1),
		style.Background(tok.HairlineDivider),
	)

	if !v.stenoFlipped {
		v.renderStenoPage1(tok, pal, rows, mobileTouch)
	} else {
		v.renderStenoPage2(tok, pal, rows, mobileTouch)
	}
}

func (v *View) renderStenoHeader(tok theme.Tokens, mobileTouch bool, rows []labguide.MaterialRow) {
	titleText := "备料速记本"
	pageTag := "P.1/2"
	flipLabel := "配液页 ›"
	if v.stenoFlipped {
		titleText = "配液草稿页"
		pageTag = "P.2/2"
		flipLabel = "‹ 材料表"
	}

	padH := float32(tok.Spacing12)
	if mobileTouch {
		padH = float32(tok.Spacing16)
	}
	btnMinH := float32(tok.Spacing24)
	closeSz := float32(tok.Spacing24)
	if mobileTouch {
		btnMinH = float32(tok.Spacing32)
		closeSz = float32(tok.Spacing32)
	}

	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), padH),
		style.Align(style.Center),
		style.Justify(style.SpaceBetween),
		style.Gap(float32(tok.Spacing8)),
		style.NoShrink(true),
	).Children(func() {
		ui.Row().Style(
			style.Align(style.Baseline),
			style.Gap(float32(tok.Spacing8)),
			style.MinWidth(0),
			style.Grow(1),
		).Children(func() {
			titleSize := float32(tok.TextData)
			if mobileTouch {
				titleSize = float32(tok.TextBody)
			}
			ui.Text(titleText).Style(
				style.FontSize(titleSize),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.SingleLine(true),
			)
			ui.Text(pageTag).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.FontFeatures("tnum"),
				style.SingleLine(true),
				style.NoShrink(true),
			)
		})

		ui.Row().Style(
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing4)),
			style.NoShrink(true),
		).Children(func() {
			flipBtn := ui.ButtonBase().Key("steno-flip-btn").
				Style(
					style.MinHeight(btnMinH),
					style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(tok.GhostHover.Alpha(0.5)),
					style.BorderWidth(1),
					style.BorderColor(tok.Line1),
					style.Align(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
				).
				Label(flipLabel)
			flipBtn.Children(func() {
				ui.Text(flipLabel).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.FontWeight(style.Medium),
					style.TextColor(tok.Text),
					style.SingleLine(true),
				)
			})
			flipBtn.OnClick(func() {
				v.stenoFlipped = !v.stenoFlipped
				if v.stenoFlipped {
					_, _ = v.stenoResolveFocusedRow(rows)
				} else {
					v.stenoScratchFocused = false
					v.stenoNeedFocus = true
				}
				v.bumpStenoRev()
			})

			closeBtn := ui.ButtonBase().Key("steno-close-btn").
				Style(
					style.Width(closeSz),
					style.Height(closeSz),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(style.Transparent),
					style.BorderWidth(0),
					style.Align(style.Center),
					style.Justify(style.Center),
					style.Hover(style.Background(tok.GhostHover)),
					style.NoShrink(true),
				).
				Label("关闭速记本")
			closeBtn.Children(func() {
				ui.Icon(lucide.X()).Style(
					style.Width(float32(tok.IconSm)),
					style.Height(float32(tok.IconSm)),
					style.TextColor(tok.TextMuted),
				)
			})
			closeBtn.OnClick(func() {
				if mobileTouch {
					if v.OnCloseMobileMaterials != nil {
						v.OnCloseMobileMaterials()
					}
					return
				}
				v.SetStenoPadOpen(false)
			})
		})
	})
}

func (v *View) renderStenoPage1(tok theme.Tokens, pal stenoPalette, rows []labguide.MaterialRow, mobileTouch bool) {
	padH := float32(tok.Spacing12)
	if mobileTouch {
		padH = float32(tok.Spacing16)
	}

	if len(rows) == 0 {
		emptyKey := "steno-empty"
		if mobileTouch {
			emptyKey = "m-materials-empty"
		}
		ui.Column().Key(emptyKey).Style(
			style.Grow(1),
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing24), padH),
			style.Align(style.Center),
			style.Justify(style.Center),
			style.Gap(float32(tok.Spacing12)),
		).Children(func() {
			ui.Text("正文写上试剂或配液（如 50 mM Tris-HCl 100 mL）后自动汇总在此").Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.LineHeight(1.5),
			)
			scratchBtn := ui.ButtonBase().Key("steno-empty-scratch-btn").
				Style(
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(style.Transparent),
					style.BorderWidth(1),
					style.BorderColor(tok.Line2),
					style.Hover(style.Background(tok.GhostHover)),
				).
				Label("打开草稿速算")
			scratchBtn.Children(func() {
				ui.Text("打开草稿速算 →").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.Text),
					style.SingleLine(true),
				)
			})
			scratchBtn.OnClick(func() {
				v.stenoFlipped = true
				v.bumpStenoRev()
			})
		})
		return
	}

	// 2-column Gregg header with center vertical line (strictly left/right aligned to match rows).
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(0, padH),
		style.Align(style.Stretch),
		style.NoShrink(true),
	).Children(func() {
		ui.Row().Style(
			style.Grow(7),
			style.MinWidth(0),
			style.Padding(float32(tok.Spacing4), float32(tok.Spacing8), float32(tok.Spacing4), 0),
			style.Align(style.Center),
			style.Justify(style.Start),
		).Children(func() {
			ui.Text("材料 · 盒位").Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.SingleLine(true),
			)
		})
		ui.Box().Style(
			style.Width(1),
			style.AlignSelf(style.Stretch),
			style.Background(pal.greggDivider),
		)
		ui.Row().Style(
			style.Grow(5),
			style.MinWidth(0),
			style.Padding(float32(tok.Spacing4), 0, float32(tok.Spacing4), float32(tok.Spacing8)),
			style.Align(style.Center),
			style.Justify(style.End),
		).Children(func() {
			ui.Text("浓度 · 用量").Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.SingleLine(true),
			)
		})
	})

	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(1),
		style.Background(tok.HairlineDivider),
	)

	checkedCount := 0
	for _, r := range rows {
		if v.isMaterialChecked(r.Key) {
			checkedCount++
		}
	}
	curIdx := v.stenoClampCursor(rows)

	listKey := "steno-p1-list"
	scrollKey := "steno-p1-scroll"
	if mobileTouch {
		listKey = "m-materials-list"
		scrollKey = "m-materials-scroll"
	}
	if v.stenoP1Scroll == nil {
		v.stenoP1Scroll = ui.NewScrollState()
	}
	ui.ScrollView().Key(scrollKey).TrackScroll(v.stenoP1Scroll).Style(
		style.Grow(1),
		style.Width(style.Fill),
		style.MinHeight(0),
	).Children(func() {
		ui.Column().Key(listKey).Style(
			style.Width(style.Fill),
		).Children(func() {
			for i, row := range rows {
				v.renderStenoRow(tok, pal, row, i, !mobileTouch && i == curIdx, mobileTouch, padH)
			}
		})
	})

	// Quiet footer bar.
	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(1),
		style.Background(tok.HairlineDivider),
	)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), padH),
		style.Align(style.Center),
		style.Justify(style.SpaceBetween),
		style.Gap(float32(tok.Spacing8)),
		style.NoShrink(true),
	).Children(func() {
		ui.Text(fmt.Sprintf("已备 %d/%d", checkedCount, len(rows))).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.TextColor(tok.TextMuted),
			style.FontFeatures("tnum"),
			style.SingleLine(true),
			style.NoShrink(true),
		)
		hint := "↑↓ 选行 · Space 勾 · ↵ 翻页 · Esc 关"
		if mobileTouch {
			hint = "点击条目翻到配液页"
		}
		ui.Text(hint).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.TextColor(tok.TextMuted),
			style.SingleLine(true),
			style.Ellipsis("…"),
		)
	})
}

func formatMaterialCopyInfo(row labguide.MaterialRow, mult float64) string {
	name := firstNonEmpty(strings.TrimSpace(row.DisplayName), strings.TrimSpace(row.Key))
	var parts []string
	if name != "" {
		parts = append(parts, name)
	}
	if loc := materialPantryLocText(row); loc != "" {
		parts = append(parts, loc)
	}
	if spec := materialSpecText(row); spec != "" {
		parts = append(parts, spec)
	} else {
		var cv []string
		if conc := strings.TrimSpace(row.Concentration); conc != "" {
			cv = append(cv, conc)
		}
		if vol := strings.TrimSpace(row.TargetVolume); vol != "" {
			cv = append(cv, vol)
		}
		if len(cv) > 0 {
			parts = append(parts, strings.Join(cv, " · "))
		}
	}
	if prep := materialPrepText(row, mult); prep != "" {
		parts = append(parts, prep)
	}
	return strings.Join(parts, " | ")
}

func materialQuickDeductSpec(row labguide.MaterialRow, mult float64) (float64, string) {
	if mult <= 0 {
		mult = 1
	}
	reqUnit := strings.TrimSpace(row.RequiredUnit)
	remUnit := strings.TrimSpace(row.RemainingUnit)
	if row.RequiredQty > 0 && (remUnit == "" || reqUnit == "" || strings.EqualFold(reqUnit, remUnit)) {
		return round4(row.RequiredQty * mult), firstNonEmpty(remUnit, reqUnit, "份")
	}
	return round4(mult), firstNonEmpty(remUnit, reqUnit, "份")
}

func (v *View) attachMaterialRowContextMenu(target ui.Element, row labguide.MaterialRow) {
	if v == nil || !target.Valid() {
		return
	}
	c := ui.Current()
	pantryID := strings.TrimSpace(row.PantryID)
	name := firstNonEmpty(row.DisplayName, row.Key)
	canLocate := (pantryID != "" || row.InPantry) && (v.OnLocatePantryCode != nil || v.OnOpenPantryDetail != nil)
	canDeduct := v.OnDeductPantryReagent != nil && pantryID != ""

	asterContextMenu(target, func(m *asterMenu) {
		if canLocate {
			m.Item("在储藏室定位").OnClick(func() {
				targetCode := firstNonEmpty(pantryID, row.DisplayName)
				if v.OnLocatePantryCode != nil {
					v.OnLocatePantryCode(targetCode)
				} else if v.OnOpenPantryDetail != nil {
					v.OnOpenPantryDetail(targetCode)
				}
			})
		}
		if canDeduct {
			mult := v.materialScale(row.Key)
			amt, unit := materialQuickDeductSpec(row, mult)
			deductLabel := "快速领用 1 份"
			if math.Abs(mult-1.0) > 1e-6 {
				deductLabel = fmt.Sprintf("快速领用（×%s · %s %s）", formatCleanFloat(mult), formatCleanFloat(amt), unit)
			}
			m.Item(deductLabel).OnClick(func() {
				operator := strings.TrimSpace(v.DefaultOperator)
				if operator == "" {
					operator = "实验员"
				}
				updated, err := v.OnDeductPantryReagent(pantryID, amt, unit, operator, "备料速记本快速领用")
				if err != nil {
					v.emitStenoToast(c, "领用失败："+err.Error(), "error", "", nil)
					return
				}
				remUnit := firstNonEmpty(updated.QtyUnit, unit)
				v.emitStenoToast(
					c,
					fmt.Sprintf("已领用 %s %s %s（剩余 %s %s）", name, formatCleanFloat(amt), unit, formatCleanFloat(updated.RemainingQty), remUnit),
					"success",
					"",
					nil,
				)
				v.bumpMaterialsRev()
				v.bumpStenoRev()
			})
		}
		if canLocate || canDeduct {
			m.Separator()
		}
		m.Item("复制用量信息").OnClick(func() {
			txt := formatMaterialCopyInfo(row, v.materialScale(row.Key))
			if txt == "" || c == nil {
				return
			}
			c.WriteClipboard(txt)
			v.emitStenoToast(c, "已复制用量信息", "success", "", nil)
		})
	})
}

func (v *View) renderStenoRow(tok theme.Tokens, pal stenoPalette, row labguide.MaterialRow, idx int, selected bool, mobileTouch bool, padH float32) {
	hasPrep := materialHasPrepInfo(row)
	checked := v.isMaterialChecked(row.Key)
	locText := materialPantryLocText(row)
	notices := materialStockNotices(row)
	specText := materialSpecText(row)
	name := firstNonEmpty(row.DisplayName, row.Key)
	prepPreview := materialPrepText(row, v.materialScale(row.Key))

	minRowH := float32(tok.Spacing32)
	nameSize := float32(tok.TextMeta)
	specSize := float32(tok.TextMeta)
	chkW := float32(tok.Spacing24)
	chkIconSz := float32(tok.IconSm)
	keyPrefix := "steno-"
	if mobileTouch {
		minRowH = float32(tok.Spacing48 - tok.Spacing4)
		nameSize = float32(tok.TextData)
		specSize = float32(tok.TextData)
		chkW = float32(tok.Spacing32)
		chkIconSz = float32(tok.IconMd)
		keyPrefix = "m-mat-"
	}

	rowHovered := ui.NewSignal(!mobileTouch && v.stenoHoveredKey == row.Key)

	rowBg := style.Transparent
	if selected {
		rowBg = tok.GhostHover
	}
	outer := ui.Column().Key(keyPrefix+"row:"+row.Key).Style(
		style.Width(style.Fill),
		style.Background(rowBg),
		style.Hover(style.Background(tok.GhostHover.Alpha(0.55))),
	)
	v.attachMaterialRowContextMenu(outer, row)
	if !mobileTouch && hasPrep {
		outer.OnHover(func(over bool) {
			if over {
				v.stenoHoveredKey = row.Key
				rowHovered.Set(true)
				return
			}
			if v.stenoHoveredKey == row.Key {
				v.stenoHoveredKey = ""
			}
			rowHovered.Set(false)
		})
	}

	outer.Children(func() {
		if idx > 0 {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Height(1),
				style.Background(tok.HairlineDivider),
			)
		}

		// Selected row inset 2px rounded Accent indicator bar.
		if selected {
			ui.Box().Style(
				style.Position(style.Absolute),
				style.Left(2),
				style.Top(float32(tok.Spacing4)),
				style.Bottom(float32(tok.Spacing4)),
				style.Width(2),
				style.Radius(float32(tok.PillRadius)),
				style.Background(tok.Accent),
				style.ZIndex(1),
			)
		}

		ui.Row().Style(
			style.Width(style.Fill),
			style.MinHeight(minRowH),
			style.Padding(0, padH),
			style.Align(style.Stretch),
		).Children(func() {
			// Left column (Grow 7): check circle + material name + optional pantry slot / real alerts.
			ui.Row().Style(
				style.Grow(7),
				style.MinWidth(0),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)),
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8), float32(tok.Spacing4), 0),
			).Children(func() {
				chkIcon := lucide.Circle()
				chkColor := tok.TextMuted
				chkLabel := "标记已备 " + name
				if checked {
					chkIcon = lucide.CircleCheck()
					chkColor = tok.Accent
					chkLabel = "取消已备 " + name
				}
				chkBtn := ui.ButtonBase().Key(keyPrefix+"chk:"+row.Key).
					Style(
						style.Width(chkW),
						style.Height(minRowH),
						style.Radius(float32(tok.ControlRadius)),
						style.Background(style.Transparent),
						style.BorderWidth(0),
						style.Align(style.Center),
						style.Justify(style.Center),
						style.Hover(style.Background(tok.GhostHover)),
						style.NoShrink(true),
					).
					Label(chkLabel)
				chkBtn.Children(func() {
					ui.Icon(chkIcon).Style(
						style.Width(chkIconSz),
						style.Height(chkIconSz),
						style.TextColor(chkColor),
					)
				})
				chkBtn.OnClick(func() {
					v.toggleMaterialChecked(row.Key)
				})

				leftBodyBtn := ui.ButtonBase().Key(keyPrefix+"btn:"+row.Key).
					Style(
						style.Grow(1),
						style.MinWidth(0),
						style.MinHeight(minRowH),
						style.Padding(float32(tok.Spacing4), 0),
						style.Background(style.Transparent),
						style.BorderWidth(0),
						style.Direction(style.Vertical),
						style.Justify(style.Center),
						style.Align(style.Start),
					).
					Label(name)
				leftBodyBtn.Children(func() {
					nameAttrs := []style.Attr{
						style.FontSize(nameSize),
						style.FontWeight(style.Medium),
						style.SingleLine(true),
						style.Ellipsis("…"),
						style.Width(style.Fill),
					}
					if checked {
						nameAttrs = append(nameAttrs, style.TextColor(tok.TextMuted), style.Strikethrough(true))
					} else {
						nameAttrs = append(nameAttrs, style.TextColor(tok.Text))
					}
					ui.Text(name).Style(nameAttrs...)

					if locText != "" || len(notices) > 0 {
						ui.Row().Style(
							style.Width(style.Fill),
							style.Wrap(true),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing8)),
						).Children(func() {
							if locText != "" {
								ui.Text(locText).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.TextMuted),
									style.SingleLine(true),
									style.Ellipsis("…"),
								)
							}
							for _, n := range notices {
								labguide.RenderNoticeInline(tok, n)
							}
						})
					}
				})
				leftBodyBtn.OnClick(func() {
					v.stenoCursor = idx
					v.stenoFocusKey = row.Key
					v.stenoFlipped = true
					v.bumpStenoRev()
				})
			})

			// Classic Gregg notebook vertical divider line.
			ui.Box().Style(
				style.Width(1),
				style.AlignSelf(style.Stretch),
				style.Background(pal.greggDivider),
			)

			// Right column (Grow 5): SpecSummary / qty in tabular numerals (clickable to flip to P.2).
			rightBtn := ui.ButtonBase().Key(keyPrefix+"spec:"+row.Key).
				Style(
					style.Grow(5),
					style.MinWidth(0),
					style.MinHeight(minRowH),
					style.Padding(float32(tok.Spacing4), 0, float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Background(style.Transparent),
					style.BorderWidth(0),
					style.Align(style.Center),
					style.Justify(style.End),
				).
				Label(firstNonEmpty(specText, name))
			rightBtn.Children(func() {
				if specText != "" {
					specColor := tok.TextMuted
					specWeight := style.Regular
					if hasPrep && !checked {
						specColor = tok.Text
						specWeight = style.Medium
					}
					ui.Text(specText).Style(
						style.FontSize(specSize),
						style.FontWeight(specWeight),
						style.TextColor(specColor),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
						style.Ellipsis("…"),
					)
				}
			})
			rightBtn.OnClick(func() {
				v.stenoCursor = idx
				v.stenoFocusKey = row.Key
				v.stenoFlipped = true
				v.bumpStenoRev()
			})
		})

		// Desktop subtle 1-line prep preview on selected or hovered prep-able row.
		if !mobileTouch && hasPrep && prepPreview != "" {
			ui.Dynamic(func() {
				hovered := rowHovered.Get()
				if v.stenoHoveredKey != row.Key {
					hovered = false
				}
				if !selected && !hovered {
					return
				}
				ui.Box().Style(
					style.Width(style.Fill),
					style.Padding(0, padH, float32(tok.Spacing4), padH+chkW+float32(tok.Spacing4)),
				).Children(func() {
					ui.Text(prepPreview).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
						style.Ellipsis("…"),
					)
				})
			})
		}
	})
}

func (v *View) renderStenoPage2(tok theme.Tokens, pal stenoPalette, rows []labguide.MaterialRow, mobileTouch bool) {
	padH := float32(tok.Spacing12)
	if mobileTouch {
		padH = float32(tok.Spacing16)
	}
	switchRows := stenoPrepSwitchRows(rows)
	focusedRow, hasFocused := v.stenoResolveFocusedRow(rows)

	scrollKey := "steno-p2-scroll"
	if mobileTouch {
		scrollKey = "m-materials-p2-scroll"
	}
	if v.stenoP2Scroll == nil {
		v.stenoP2Scroll = ui.NewScrollState()
	}
	ui.ScrollView().Key(scrollKey).TrackScroll(v.stenoP2Scroll).Style(
		style.Grow(1),
		style.Width(style.Fill),
		style.MinHeight(0),
	).Children(func() {
		ui.Column().Key("steno-p2-body").Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing12), padH),
			style.Gap(float32(tok.Spacing12)),
		).Children(func() {
			// Quick-switch pill strip for all prep-able items.
			if len(switchRows) > 0 {
				ui.Row().Style(
					style.Width(style.Fill),
					style.Wrap(true),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
					for _, r := range switchRows {
						active := hasFocused && r.Key == focusedRow.Key
						bg := tok.Elevated
						fg := tok.TextMuted
						wt := style.Regular
						if active {
							bg = tok.Accent
							fg = tok.AccentText
							wt = style.Medium
						}
						label := firstNonEmpty(r.DisplayName, r.Key)
						pillPadV := float32(tok.Spacing4) * 0.5
						pillPadH := float32(tok.Spacing8)
						if mobileTouch {
							pillPadV = float32(tok.Spacing4)
							pillPadH = float32(tok.Spacing12)
						}
						pill := ui.ButtonBase().Key("steno-switch:"+r.Key).
							Style(
								style.Padding(pillPadV, pillPadH),
								style.Radius(float32(tok.PillRadius)),
								style.Background(bg),
								style.BorderWidth(0),
								style.When(!active, style.Hover(style.Background(tok.GhostHover))),
								ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
							).
							Label(label)
						pill.Children(func() {
							ui.Text(label).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(wt),
								style.TextColor(fg),
								style.SingleLine(true),
							)
						})
						targetKey := r.Key
						pill.OnClick(func() {
							v.stenoSelectFocusKey(rows, targetKey)
						})
					}
				})
			}

			// Focused preparation card.
			if hasFocused {
				v.renderStenoFocusedCard(tok, pal, focusedRow, mobileTouch)
			}

			// Always-available transient scratchpad calculator (never writes to .md).
			v.renderStenoScratchCalc(tok, pal, mobileTouch)
		})
	})

	// Footer hint bar.
	ui.Box().Style(
		style.Width(style.Fill),
		style.Height(1),
		style.Background(tok.HairlineDivider),
	)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), padH),
		style.Align(style.Center),
		style.Justify(style.SpaceBetween),
		style.Gap(float32(tok.Spacing8)),
		style.NoShrink(true),
	).Children(func() {
		leftHint := "Esc / ← 返回材料页"
		rightHint := "1–4 倍率 · [ ] 切换"
		if mobileTouch {
			leftHint = "草稿不写入正文"
			rightHint = "点击上方胶囊切换"
		}
		ui.Text(leftHint).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.TextColor(tok.TextMuted),
			style.SingleLine(true),
		)
		ui.Text(rightHint).Style(
			style.FontSize(float32(tok.TextMeta)),
			style.TextColor(tok.TextMuted),
			style.SingleLine(true),
		)
	})
}

func (v *View) renderStenoFocusedCard(tok theme.Tokens, pal stenoPalette, row labguide.MaterialRow, mobileTouch bool) {
	mult := v.materialScale(row.Key)
	name := firstNonEmpty(row.DisplayName, row.Key)
	specText := materialSpecText(row)
	prepText := materialPrepText(row, mult)
	soluteDetail := strings.TrimSpace(row.SoluteDetail)
	safetyTip := strings.TrimSpace(row.SafetyTip)
	locText := materialPantryLocText(row)
	canLocate := row.InPantry && v.OnLocatePantryCode != nil
	hasScale := strings.TrimSpace(row.CalcMode) != ""

	prepFont := float32(tok.TextBody)
	if mobileTouch {
		prepFont = float32(tok.TextSection)
	}

	ui.Column().Key("steno-focus-card:"+row.Key).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(pal.cardBg),
		style.BorderWidth(1),
		style.BorderColor(tok.Line1),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		// Title + spec summary.
		ui.Row().Style(
			style.Width(style.Fill),
			style.Align(style.Baseline),
			style.Justify(style.SpaceBetween),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Text(name).Style(
				style.FontSize(float32(tok.TextData)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.Grow(1),
				style.MinWidth(0),
				style.SingleLine(true),
				style.Ellipsis("…"),
			)
			if specText != "" {
				ui.Text(specText).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
					style.SingleLine(true),
					style.NoShrink(true),
				)
			}
		})

		// Prominent scaled preparation instruction.
		if prepText != "" {
			ui.Text(prepText).Style(
				style.FontSize(prepFont),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.FontFeatures("tnum"),
				style.LineHeight(1.45),
			)
		} else {
			ui.Text("无自动配液公式 · 可用下方草稿速算").Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.LineHeight(1.4),
			)
		}

		if soluteDetail != "" && !strings.Contains(prepText, soluteDetail) {
			ui.Text(soluteDetail).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.FontFeatures("tnum"),
				style.LineHeight(1.35),
			)
		}

		// Multiplier selector pills (×0.5 / ×1 / ×2 / ×5, keys 1–4).
		if hasScale {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Wrap(true),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)),
			).Children(func() {
				for _, opt := range materialScaleOptions {
					active := math.Abs(mult-opt.Mult) < 1e-6
					bg := tok.Elevated
					fg := tok.TextMuted
					wt := style.Regular
					if active {
						bg = tok.Accent
						fg = tok.AccentText
						wt = style.Medium
					}
					padV := float32(tok.Spacing4) * 0.5
					padH := float32(tok.Spacing8)
					if mobileTouch {
						padV = float32(tok.Spacing4)
						padH = float32(tok.Spacing12)
					}
					pill := ui.ButtonBase().Key(fmt.Sprintf("steno-scale:%s:%s", row.Key, opt.Label)).
						Style(
							style.Padding(padV, padH),
							style.Radius(float32(tok.PillRadius)),
							style.Background(bg),
							style.BorderWidth(0),
							style.When(!active, style.Hover(style.Background(tok.GhostHover))),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
						).
						Label(opt.Label)
					pill.Children(func() {
						ui.Text(opt.Label).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(wt),
							style.TextColor(fg),
							style.FontFeatures("tnum"),
							style.SingleLine(true),
						)
					})
					chosenMult := opt.Mult
					pill.OnClick(func() {
						v.setMaterialScale(row.Key, chosenMult)
					})
				}
			})
		}

		if safetyTip != "" {
			ui.Text(safetyTip).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.LineHeight(1.4),
			)
		}

		if locText != "" || canLocate {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Height(1),
				style.Background(tok.HairlineDivider),
			)
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Justify(style.SpaceBetween),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				if locText != "" {
					ui.Text(locText).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.Grow(1),
						style.MinWidth(0),
						style.SingleLine(true),
						style.Ellipsis("…"),
					)
				} else {
					ui.Box().Style(style.Grow(1))
				}
				if canLocate {
					locLabel := "盒位聚光灯 (L)"
					if mobileTouch {
						locLabel = "盒位聚光灯"
					}
					locBtn := ui.ButtonBase().Key("steno-locate:"+row.Key).
						Style(
							style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(style.Transparent),
							style.BorderWidth(1),
							style.BorderColor(tok.Line1),
							style.Align(style.Center),
							style.Hover(style.Background(tok.GhostHover)),
							style.NoShrink(true),
						).
						Label(locLabel)
					locBtn.Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Icon(lucide.MapPin()).Style(
								style.Width(float32(tok.IconSm)),
								style.Height(float32(tok.IconSm)),
								style.TextColor(tok.TextMuted),
								style.NoShrink(true),
							)
							ui.Text(locLabel).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.Text),
								style.SingleLine(true),
							)
						})
					})
					targetCode := firstNonEmpty(row.PantryID, row.DisplayName)
					locBtn.OnClick(func() {
						v.OnLocatePantryCode(targetCode)
					})
				}
			})
		}
	})
}

func (v *View) renderStenoScratchCalc(tok theme.Tokens, pal stenoPalette, mobileTouch bool) {
	sig := v.ensureStenoScratchSig()
	if sig.Peek() != v.stenoScratch {
		if c := ui.Current(); c != nil {
			want := v.stenoScratch
			c.Post(func() {
				if sig.Peek() != want {
					sig.Set(want)
				}
			})
		}
	}

	inputFont := float32(tok.TextMeta)
	if mobileTouch {
		inputFont = float32(tok.TextData)
	}

	scratchBox := ui.Column().Key("steno-scratch-box").Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Radius(float32(tok.PanelRadius)),
		style.Background(pal.cardBg.Alpha(0.75)),
		style.BorderWidth(1),
		style.BorderColor(tok.Line1),
		style.Gap(float32(tok.Spacing8)),
	)
	cCtx := ui.Current()
	buildDraftMenu := func(m *asterMenu) {
		m.Item("复制配液草稿").OnClick(func() {
			if cCtx == nil {
				return
			}
			q := strings.TrimSpace(sig.Peek())
			var copyLines []string
			if q != "" {
				copyLines = append(copyLines, q)
				if sug, ok := labguide.SuggestInlineCalcWithPantry(q, v.materialsPantrySnapshot()); ok && sug.Status == "ok" {
					if prim := strings.TrimSpace(inlineCalcPrimaryAction(sug)); prim != "" {
						copyLines = append(copyLines, prim)
					}
					if sec := strings.TrimSpace(inlineCalcSecondaryLine(sug)); sec != "" {
						copyLines = append(copyLines, sec)
					}
				}
			} else if focusedRow, okF := v.stenoResolveFocusedRow(v.MaterialsRows(time.Now())); okF {
				if prep := strings.TrimSpace(materialPrepText(focusedRow, v.materialScale(focusedRow.Key))); prep != "" {
					copyLines = append(copyLines, firstNonEmpty(focusedRow.DisplayName, focusedRow.Key)+"："+prep)
				}
			}
			if len(copyLines) == 0 {
				return
			}
			cCtx.WriteClipboard(strings.Join(copyLines, "\n"))
			v.emitStenoToast(cCtx, "已复制配液草稿", "success", "", nil)
		})
		m.Item("清空草稿").OnClick(func() {
			prev := v.stenoScratch
			v.stenoScratch = ""
			sig.Set("")
			v.bumpStenoRev()
			if strings.TrimSpace(prev) != "" {
				v.emitStenoToast(cCtx, "已清空草稿", "info", "撤销", func() {
					v.stenoScratch = prev
					sig.Set(prev)
					v.bumpStenoRev()
				})
			}
		})
	}
	asterContextMenu(scratchBox, buildDraftMenu)
	scratchBox.Children(func() {
		ui.Text("临时草稿速算（不写入正文）").Style(
			style.FontSize(float32(tok.TextMeta)),
			style.FontWeight(style.Medium),
			style.TextColor(tok.TextMuted),
			style.SingleLine(true),
		)

		rawTI := ui.TextInputBase(sig)
		ti := rawTI.
			Placeholder("如 50 mM Tris-HCl 100 mL 或 1:1000 5 mL").
			Label("临时草稿速算输入")
		asterContextMenu(ti, buildDraftMenu)
		ti.Style(
			style.Width(style.Fill),
			style.FontSize(inputFont),
			style.TextColor(tok.Text),
			style.Background(pal.scratchBg),
			style.BorderWidth(1),
			style.BorderColor(tok.Line1),
			style.Focused(style.BorderColor(tok.Line3)),
			style.Radius(float32(tok.ControlRadius)),
			style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		)
		ti.OnFocus(func(foc bool) {
			if v.stenoScratchFocused != foc {
				v.stenoScratchFocused = foc
			}
			if !foc {
				v.setStenoScratchComposing(false)
			}
		})
		ti.OnKey(func(ev ui.KeyEvent) bool {
			composing := ui.Untrack(rawTI.Composing)
			v.setStenoScratchComposing(composing)
			if ev.Key == ui.KeyEscape && ev.Mods == 0 {
				// Never blur scratchpad while IME candidate selection is active.
				if composing {
					return false
				}
				v.stenoScratchFocused = false
				v.stenoNeedFocus = true
				v.bumpStenoRev()
				return true
			}
			return false
		})
		ti.OnChange(func() {
			v.stenoScratch = sig.Peek()
		})

		ui.Dynamic(func() {
			q := strings.TrimSpace(sig.Get())
			if q == "" {
				ui.Text("输入浓度与体积实时换算，关闭不留痕").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.LineHeight(1.4),
				)
				return
			}

			sug, ok := labguide.SuggestInlineCalcWithPantry(q, v.materialsPantrySnapshot())
			if !ok {
				ui.Text("暂未识别配方格式，示例：10 mM DMSO 2 mL").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.LineHeight(1.4),
				)
				return
			}

			if sug.Status == "ok" {
				stateLbl := inlineCalcStateLabel(sug)
				primary := inlineCalcPrimaryAction(sug)
				secondary := inlineCalcSecondaryLine(sug)
				ui.Column().Key("steno-scratch-result").Style(
					style.Width(style.Fill),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
					ui.Row().Style(
						style.Width(style.Fill),
						style.Align(style.Center),
						style.Gap(float32(tok.Spacing8)),
						style.Wrap(true),
					).Children(func() {
						ui.Text(stateLbl).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
						)
						ui.Text(primary).Style(
							style.FontSize(float32(tok.TextData)),
							style.FontWeight(style.Semibold),
							style.TextColor(tok.Text),
							style.FontFeatures("tnum"),
							style.LineHeight(1.4),
						)
					})
					if secondary != "" {
						ui.Text(secondary).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.FontFeatures("tnum"),
							style.LineHeight(1.35),
						)
					}
					if tip := strings.TrimSpace(sug.WarningHint); tip != "" {
						ui.Text(tip).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
							style.LineHeight(1.35),
						)
					}
				})
				return
			}

			// needs_info or impossible diagnostic
			diag := inlineCalcPrimaryAction(sug)
			if hint := strings.TrimSpace(sug.NeedInfoHint); hint != "" && sug.Status == "needs_info" {
				diag = hint
			}
			ui.Text(diag).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.LineHeight(1.4),
			)
		})
	})
}

// RenderMaterialsSection renders the calm, collapsible 2-column experiment「材料表」
// section at the bottom of the desktop right outline drawer (kept for backward compatibility).
func (v *View) RenderMaterialsSection(tok theme.Tokens) {
	if v == nil || v.Doc == nil {
		return
	}
	v.ensureMaterialsRevSig()
	rows := v.MaterialsRows(time.Now())
	if len(rows) == 0 {
		return
	}

	ui.Column().Key("materials-section").Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8), 0, float32(tok.Spacing4), 0),
		style.Gap(float32(tok.Spacing4)),
	).Children(func() {
		ui.Box().Style(
			style.Width(style.Fill),
			style.Height(1),
			style.Background(tok.HairlineDivider),
		)
		ui.Dynamic(func() {
			_ = v.materialsRevSig.Get()
			chev := lucide.ChevronRight()
			if v.materialsExpanded {
				chev = lucide.ChevronDown()
			}
			headerLabel := fmt.Sprintf("材料表 · %d 项", len(rows))
			toggleBtn := ui.ButtonBase().Key("materials-toggle").
				Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(style.Transparent),
					style.BorderWidth(0),
					style.Align(style.Center),
					style.Justify(style.SpaceBetween),
					style.Hover(style.Background(tok.GhostHover)),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
				).
				Label(headerLabel)
			toggleBtn.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
					ui.Icon(chev).Style(
						style.Width(float32(tok.IconSm)),
						style.Height(float32(tok.IconSm)),
						style.TextColor(tok.TextMuted),
						style.NoShrink(true),
					)
					ui.Text(headerLabel).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
					)
				})
			})
			toggleBtn.OnClick(func() {
				v.materialsExpanded = !v.materialsExpanded
				v.bumpMaterialsRev()
			})

			if !v.materialsExpanded {
				return
			}

			ui.Column().Key("materials-list").Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing8), 0, float32(tok.Spacing8)),
			).Children(func() {
				v.renderMaterialsTableHeader(tok, "")
				for i, row := range rows {
					v.renderDesktopMaterialRow(tok, row, i > 0)
				}
			})
		})
	})
}

func (v *View) renderMaterialsTableHeader(tok theme.Tokens, leftMeta string) {
	ui.Column().Style(style.Width(style.Fill)).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing4), 0),
			style.Align(style.Center),
			style.Justify(style.SpaceBetween),
			style.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("材料").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.SingleLine(true),
				)
				if leftMeta != "" {
					ui.Text(leftMeta).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
					)
				}
			})
			ui.Text("浓度 · 用量").Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.SingleLine(true),
				style.NoShrink(true),
			)
		})
		ui.Box().Style(
			style.Width(style.Fill),
			style.Height(1),
			style.Background(tok.HairlineDivider),
		)
	})
}

func (v *View) renderDesktopMaterialRow(tok theme.Tokens, row labguide.MaterialRow, withDivider bool) {
	hasPrep := materialHasPrepInfo(row)
	hasCard := v.materialHasCardContent(row)

	locText := materialPantryLocText(row)
	notices := materialStockNotices(row)
	specText := materialSpecText(row)
	name := firstNonEmpty(row.DisplayName, row.Key)

	rowHovered := ui.NewSignal(v.materialsHoveredKey == row.Key)
	outer := ui.Column().Key("mat-row:"+row.Key).Style(
		style.Width(style.Fill),
	)
	v.attachMaterialRowContextMenu(outer, row)
	if hasCard {
		outer.OnHover(func(over bool) {
			if over {
				v.materialsHoveredKey = row.Key
				rowHovered.Set(true)
				return
			}
			if v.materialsHoveredKey == row.Key {
				v.materialsHoveredKey = ""
			}
			rowHovered.Set(false)
		})
	}

	outer.Children(func() {
		if withDivider {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Height(1),
				style.Background(tok.HairlineDivider),
			)
		}

		renderSummaryLine := func() {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Start),
				style.Justify(style.SpaceBetween),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Column().Style(
					style.Grow(1),
					style.MinWidth(0),
					style.Gap(float32(tok.Spacing4)*0.5),
				).Children(func() {
					ui.Text(name).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.Text),
						style.SingleLine(true),
						style.Ellipsis("…"),
						style.MinWidth(0),
					)
					if locText != "" || len(notices) > 0 {
						ui.Row().Style(
							style.Width(style.Fill),
							style.Wrap(true),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing8)),
						).Children(func() {
							if locText != "" {
								ui.Text(locText).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.TextColor(tok.TextMuted),
									style.SingleLine(true),
									style.Ellipsis("…"),
								)
							}
							for _, n := range notices {
								labguide.RenderNoticeInline(tok, n)
							}
						})
					}
				})

				if specText != "" {
					specColor := tok.TextMuted
					specWeight := style.Regular
					if hasPrep {
						specColor = tok.Text
						specWeight = style.Medium
					}
					ui.Text(specText).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(specWeight),
						style.TextColor(specColor),
						style.FontFeatures("tnum"),
						style.SingleLine(true),
						style.NoShrink(true),
					)
				}
			})
		}

		if hasCard {
			rowBtn := ui.ButtonBase().Key("mat-btn:"+row.Key).
				Style(
					style.Width(style.Fill),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing4)),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(style.Transparent),
					style.BorderWidth(0),
					style.Hover(style.Background(tok.GhostHover)),
					ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
				).
				Label(name)
			rowBtn.Children(renderSummaryLine)
			rowBtn.OnClick(func() {
				v.toggleMaterialPinned(row.Key)
			})
		} else {
			ui.Box().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing4)),
			).Children(renderSummaryLine)
		}

		if hasCard {
			ui.Dynamic(func() {
				_ = v.materialsRevSig.Get()
				hovered := rowHovered.Get()
				if v.materialsHoveredKey != row.Key {
					hovered = false
				}
				pinned := v.materialsPinnedKey == row.Key
				if !hovered && !pinned {
					return
				}
				ui.Box().Style(
					style.Width(style.Fill),
					style.Padding(0, 0, float32(tok.Spacing8), 0),
				).Children(func() {
					v.renderMaterialPrepCard(tok, row, false)
				})
			})
		}
	})
}

func (v *View) renderMaterialPrepCard(tok theme.Tokens, row labguide.MaterialRow, mobileTouch bool) {
	mult := v.materialScale(row.Key)
	prepText := materialPrepText(row, mult)
	safetyTip := strings.TrimSpace(row.SafetyTip)
	canLocate := row.InPantry && v.OnLocatePantryCode != nil
	hasScale := strings.TrimSpace(row.CalcMode) != ""

	keyPrefix := "mat-card:"
	if mobileTouch {
		keyPrefix = "m-mat-card:"
	}

	ui.Column().Key(keyPrefix+row.Key).Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing8)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(1),
		style.BorderColor(tok.Line1),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		if prepText != "" {
			prepFont := float32(tok.TextMeta)
			if mobileTouch {
				prepFont = float32(tok.TextData)
			}
			ui.Text(prepText).Style(
				style.FontSize(prepFont),
				style.FontWeight(style.Medium),
				style.TextColor(tok.Text),
				style.FontFeatures("tnum"),
				style.LineHeight(1.45),
			)
		}

		if hasScale {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Wrap(true),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing4)),
			).Children(func() {
				for _, opt := range materialScaleOptions {
					active := math.Abs(mult-opt.Mult) < 1e-6
					bg := style.Transparent
					bd := tok.Line1
					fg := tok.TextMuted
					wt := style.Regular
					if active {
						bg = tok.AccentSoftBg
						bd = tok.Accent
						fg = tok.Accent
						wt = style.Medium
					}
					padV := float32(tok.Spacing4) * 0.5
					padH := float32(tok.Spacing8)
					if mobileTouch {
						padV = float32(tok.Spacing4)
						padH = float32(tok.Spacing12)
					}
					pill := ui.ButtonBase().Key(fmt.Sprintf("%sscale:%s:%s", keyPrefix, row.Key, opt.Label)).
						Style(
							style.Padding(padV, padH),
							style.Radius(float32(tok.PillRadius)),
							style.Background(bg),
							style.BorderWidth(1),
							style.BorderColor(bd),
							style.Hover(style.Background(tok.GhostHover)),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
						).
						Label(opt.Label)
					pill.Children(func() {
						ui.Text(opt.Label).Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(wt),
							style.TextColor(fg),
							style.FontFeatures("tnum"),
							style.SingleLine(true),
						)
					})
					chosenMult := opt.Mult
					pill.OnClick(func() {
						v.setMaterialScale(row.Key, chosenMult)
					})
				}
			})
		}

		if safetyTip != "" || canLocate {
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Center),
				style.Justify(style.SpaceBetween),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				if safetyTip != "" {
					ui.Text(safetyTip).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.Grow(1),
						style.MinWidth(0),
						style.LineHeight(1.4),
					)
				} else {
					ui.Box().Style(style.Grow(1))
				}

				if canLocate {
					locBtn := ui.ButtonBase().Key(keyPrefix+"locate:"+row.Key).
						Style(
							style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(style.Transparent),
							style.BorderWidth(0),
							style.Align(style.Center),
							style.Hover(style.Background(tok.GhostHover)),
							style.NoShrink(true),
						).
						Label("定位盒位")
					locBtn.Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Icon(lucide.MapPin()).Style(
								style.Width(float32(tok.IconSm)),
								style.Height(float32(tok.IconSm)),
								style.TextColor(tok.TextMuted),
								style.NoShrink(true),
							)
							ui.Text("定位盒位").Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
							)
						})
					})
					targetCode := firstNonEmpty(row.PantryID, row.DisplayName)
					locBtn.OnClick(func() {
						v.OnLocatePantryCode(targetCode)
					})
				}
			})
		}
	})
}
