package shell

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/LLLin000/AsterUI/tokens"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/internal/vault"
)

type paletteEntryKind uint8

const (
	paletteExperiment paletteEntryKind = iota
	paletteAsset
	paletteTemplate
	paletteCage
	palettePantry
	paletteAction
	paletteExternalLookup
	palettePluginItem
)

var paletteSwitcherTabs = []struct{ key, lbl string }{
	{"", "全部"},
	{"files", "文件"},
	{"pantry", "试剂库"},
	{"vivarium", "动物房"},
}

func isPaletteSwitcherMode(mode string) bool {
	return mode == "" || mode == "files" || mode == "pantry" || mode == "vivarium"
}

func isPaletteSubViewMode(mode string) bool {
	return mode == "templates" || mode == "export" || mode == "theme"
}

func isPaletteCommandMode(mode string) bool {
	return mode == "commands" || isPaletteSubViewMode(mode)
}

func paletteSubViewTitle(mode string) string {
	switch mode {
	case "templates":
		return "插入模板"
	case "export":
		return "导出"
	case "theme":
		return "切换外观主题"
	default:
		return ""
	}
}

func isExternalLookupMode(mode string) bool {
	return mode == "" || mode == "pantry"
}

func cyclePaletteSwitcherMode(cur string, delta int) string {
	idx := 0
	for i, tab := range paletteSwitcherTabs {
		if tab.key == cur {
			idx = i
			break
		}
	}
	n := len(paletteSwitcherTabs)
	next := (idx + delta) % n
	if next < 0 {
		next += n
	}
	return paletteSwitcherTabs[next].key
}

func pivotGreaterPrefix(mode, q string) (string, string, bool) {
	if isPaletteCommandMode(mode) {
		return mode, q, false
	}
	trimmedLeft := strings.TrimLeft(q, " ")
	if !strings.HasPrefix(trimmedLeft, ">") {
		return mode, q, false
	}
	rest := strings.TrimLeft(strings.TrimPrefix(trimmedLeft, ">"), " ")
	return "commands", rest, true
}

func palettePlaceholder(s *Shell, mode string) string {
	if p := s.pluginPlaceholderForMode(mode); p != "" {
		return p
	}
	switch mode {
	case "files":
		return "搜索实验文档（输入 > 切换命令）…"
	case "pantry":
		return "输入货号、CAS 或试剂名…"
	case "vivarium":
		return "搜索动物笼卡、品系或位置…"
	case "commands":
		return "输入操作名称（如 新建、模板、导出、主题、设置）…"
	case "templates":
		return "搜索 " + s.effectiveTemplateFolder() + "/ 中的模板并插入当前实验…"
	case "export":
		return "选择导出格式（PDF、Excel、Prism、归档、KRT）…"
	case "theme":
		return "选择外观主题（默认、暖纸、冷灰、深色、纯黑）…"
	default:
		if s != nil && s.PluginRegistry != nil && len(s.PluginRegistry.EnabledSearchProviders()) > 0 {
			return "搜索实验文件、试剂、动物笼卡、文献或粘贴 DOI…"
		}
		return "搜索实验文件、试剂货号或动物笼卡…"
	}
}

func (s *Shell) shouldShowExternalLookupRow(rawQ string, pantryHits int) bool {
	if s.ExternalLookupOffline || s.OnLookupExternalReagent == nil {
		return false
	}
	if !isExternalLookupMode(s.PaletteMode) {
		return false
	}
	q := strings.TrimSpace(rawQ)
	if q == "" {
		return false
	}
	if s.OnClassifyReagentQuery != nil && s.OnClassifyReagentQuery(q) {
		return true
	}
	return pantryHits == 0
}

func (s *Shell) resetExternalLookupState() {
	s.extLookupSeq++
	s.extLookupLoading = false
	s.extLookupQuery = ""
	s.extLookupErr = ""
	s.extLookupPreview = nil
}

func (s *Shell) triggerExternalReagentLookup(query string) {
	q := strings.TrimSpace(query)
	if q == "" || s.ExternalLookupOffline || s.OnLookupExternalReagent == nil {
		return
	}
	s.extLookupSeq++
	seq := s.extLookupSeq
	s.extLookupLoading = true
	s.extLookupQuery = q
	s.extLookupErr = ""
	s.extLookupPreview = nil
	s.Invalidate()
	s.OnLookupExternalReagent(q, func(p ExternalReagentPreview, err error) {
		if seq != s.extLookupSeq {
			return
		}
		s.extLookupLoading = false
		if err != nil {
			s.extLookupErr = strings.TrimSpace(err.Error())
			if s.extLookupErr == "" {
				s.extLookupErr = "外部检索暂不可用，请稍后重试"
			}
			s.extLookupPreview = nil
		} else {
			cp := p
			s.extLookupErr = ""
			s.extLookupPreview = &cp
		}
		s.Invalidate()
	})
}

type paletteEntry struct {
	kind         paletteEntryKind
	key          string
	title        string
	subtitle     string
	keywords     string
	shortcut     string
	icon         *ui.SVG
	tplPath      string
	assetPath    string
	assetAbsPath string
	assetKind    string
	cageID       string
	pantryID     string
	lookupQ      string
	customGroup  string
	customBadge  string
	keepOpen     bool
	exp          *ExperimentItem
	runAct       func()
	runActSplit  func(split bool)
	stepTexts    []string
	bodyTexts    []string
	ftTitle      *PreparedFuzzyText
	ftKW         *PreparedFuzzyText
	ftKWPinyin   *PreparedFuzzyText
	ftSub        *PreparedFuzzyText
	ftSteps      []*PreparedFuzzyText
	ftBody       []*PreparedFuzzyText
	pyMask       uint64
}

func stripNoteExtsForPinyin(s string) string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	for i, f := range fields {
		ext := filepath.Ext(f)
		if ext != "" && len(ext) <= 8 {
			stem := strings.TrimSuffix(f, ext)
			if stem != "" {
				fields[i] = stem
			}
		}
	}
	return strings.Join(fields, " ")
}

func preparePaletteEntry(e *paletteEntry) {
	e.ftTitle = GetPreparedFuzzyText(e.title)
	e.ftKW = GetPreparedFuzzyText(e.keywords)
	if e.ftKW.HasCJK {
		e.ftKWPinyin = GetPreparedFuzzyText(stripNoteExtsForPinyin(e.keywords))
	} else {
		e.ftKWPinyin = nil
	}
	e.ftSub = GetPreparedFuzzyText(e.subtitle)
	e.pyMask = e.ftTitle.PinyinMask | e.ftKW.PinyinMask | e.ftSub.PinyinMask
	if e.ftKWPinyin != nil {
		e.pyMask |= e.ftKWPinyin.PinyinMask
	}
	if len(e.stepTexts) > 0 {
		e.ftSteps = make([]*PreparedFuzzyText, 0, len(e.stepTexts))
		for _, st := range e.stepTexts {
			if trimmed := strings.TrimSpace(st); trimmed != "" {
				p := GetPreparedFuzzyText(trimmed)
				e.ftSteps = append(e.ftSteps, p)
				e.pyMask |= p.PinyinMask
			}
		}
	} else {
		e.ftSteps = nil
	}
	if len(e.bodyTexts) > 0 {
		e.ftBody = make([]*PreparedFuzzyText, 0, len(e.bodyTexts))
		for _, bt := range e.bodyTexts {
			if trimmed := strings.TrimSpace(bt); trimmed != "" {
				p := GetPreparedFuzzyText(trimmed)
				e.ftBody = append(e.ftBody, p)
				e.pyMask |= p.PinyinMask
			}
		}
	} else {
		e.ftBody = nil
	}
}

func preparePaletteEntries(entries []paletteEntry) {
	for i := range entries {
		preparePaletteEntry(&entries[i])
	}
}

func (e paletteEntry) toCommandItem() command.Item {
	kw := e.subtitle
	if e.keywords != "" {
		kw = strings.TrimSpace(kw + " " + e.keywords)
	}
	return command.Item{
		ID:       e.key,
		Title:    e.title,
		Detail:   e.subtitle,
		Keywords: kw,
	}
}

type paletteListRow struct {
	isHeader bool
	header   string
	entry    paletteEntry
	entryIdx int
	key      string
}

func buildPaletteListRows(entries []paletteEntry) []paletteListRow {
	rows := make([]paletteListRow, 0, len(entries)+4)
	var lastKind paletteEntryKind = 255
	lastGroup := ""
	for i, entry := range entries {
		hdr := paletteGroupLabel(entry.kind)
		if entry.customGroup != "" {
			hdr = entry.customGroup
		}
		if entry.kind != lastKind || hdr != lastGroup {
			lastKind = entry.kind
			lastGroup = hdr
			rows = append(rows, paletteListRow{
				isHeader: true,
				header:   hdr,
				key:      fmt.Sprintf("hdr-%d-%s", entry.kind, hdr),
			})
		}
		rows = append(rows, paletteListRow{
			entry:    entry,
			entryIdx: i,
			key:      entry.key,
		})
	}
	return rows
}

func paletteRowIndexForCursor(rows []paletteListRow, cursor int) int {
	for i, r := range rows {
		if !r.isHeader && r.entryIdx == cursor {
			return i
		}
	}
	return -1
}

// openPalette opens the desktop Command Palette / Quick Switcher reactively without
// calling s.Invalidate() on desktop so MyGo DialogBase captures the live focused element
// (for exact focus restoration on Escape).
func (s *Shell) openPalette(mode string) {
	if s == nil {
		return
	}
	s.GlobalSearchOpen = false
	s.signalPool().Bool("global-search-open", &s.GlobalSearchOpen).Set(false)
	s.PaletteMode = mode
	s.PaletteQuery = ""
	s.PaletteCursor = 0
	s.signalPool().String("palette-mode", &s.PaletteMode).Set(mode)
	s.signalPool().String("palette-query", &s.PaletteQuery).Set("")
	s.resetExternalLookupState()
	s.PaletteOpen = true
	s.signalPool().Bool("palette-open", &s.PaletteOpen).Set(true)
	if kit.SafeCurrentContext() != nil {
		components.SyncTooltipSuppression(s.hasTooltipBlockingOverlay())
	}
	if s.PeekMobileLayout() {
		s.Invalidate()
	}
}

// closePalette dismisses the Command Palette / Quick Switcher reactively so DialogBase
// restores focus to the previously focused element, falling back to the active tab if none.
func (s *Shell) closePalette() {
	if s == nil {
		return
	}
	s.PaletteOpen = false
	s.signalPool().Bool("palette-open", &s.PaletteOpen).Set(false)
	s.resetExternalLookupState()
	if ctx := kit.SafeCurrentContext(); ctx != nil {
		components.SyncTooltipSuppression(s.hasTooltipBlockingOverlay())
		if !s.PeekMobileLayout() {
			ctx.Post(func() {
				if !s.PaletteOpen && !ctx.Root().FocusWithin() && s.fallbackFocusEl.Valid() {
					s.fallbackFocusEl.Focus(ui.FocusOptions{NoRing: true})
				}
			})
		}
	}
	if s.PeekMobileLayout() {
		s.Invalidate()
	}
}

func (s *Shell) renderCommandPalette() {
	c := ui.Current()
	tok := peekTokens(c)
	openSig := s.signalPool().Bool("palette-open", &s.PaletteOpen)
	qSig := s.signalPool().String("palette-query", &s.PaletteQuery)
	modeSig := s.signalPool().String("palette-mode", &s.PaletteMode)
	cursorSig := ui.NewSignal(s.PaletteCursor)
	tplRefreshSig := ui.NewSignal(0)
	initKey := ""
	if initEntries := s.buildPaletteEntries(); len(initEntries) > 0 {
		cur := s.PaletteCursor
		if cur < 0 || cur >= len(initEntries) {
			cur = 0
		}
		initKey = initEntries[cur].key
	}
	chosenKeySig := ui.NewSignal(initKey)
	pluginRevSig := s.ensurePluginRevSig()
	shownRowsMemo := ui.NewMemoFunc(func() []paletteListRow {
		_ = tplRefreshSig.Get()
		_ = pluginRevSig.Get()
		s.PaletteQuery = qSig.Get()
		s.PaletteMode = modeSig.Get()
		_, rows := s.buildPaletteEntriesAndRows()
		return rows
	}, nil)
	var palList *ui.ListElement[paletteListRow, string]

	ui.Watch(openSig.Get, func(open, prev bool) {
		s.PaletteOpen = open
		components.SyncTooltipSuppression(s.hasTooltipBlockingOverlay())
		if prev && !open {
			s.resetExternalLookupState()
			if !s.PeekMobileLayout() {
				if ctx := kit.SafeCurrentContext(); ctx != nil {
					ctx.Post(func() {
						if !s.PaletteOpen && !ctx.Root().FocusWithin() && s.fallbackFocusEl.Valid() {
							s.fallbackFocusEl.Focus(ui.FocusOptions{NoRing: true})
						}
					})
				}
			}
		}
	})

	clampCursor := func(n int) int {
		if n <= 0 {
			s.PaletteCursor = 0
			return 0
		}
		cur := s.PaletteCursor
		if cur < 0 {
			cur = 0
		}
		if cur >= n {
			cur = n - 1
		}
		s.PaletteCursor = cur
		return cur
	}

	syncSelection := func(entries []paletteEntry, rows []paletteListRow, scroll bool) {
		if len(entries) == 0 {
			s.PaletteCursor = 0
			cursorSig.Set(0)
			chosenKeySig.Set("")
			return
		}
		cur := clampCursor(len(entries))
		cursorSig.Set(cur)
		chosenKeySig.Set(entries[cur].key)
		if scroll && palList != nil {
			if rIdx := paletteRowIndexForCursor(rows, cur); rIdx >= 0 {
				palList.ScrollTo(rIdx, 0)
			}
		}
	}

	stepCursor := func(delta int) {
		entries, rows := s.buildPaletteEntriesAndRows()
		if len(entries) == 0 {
			return
		}
		n := len(entries)
		next := (s.PaletteCursor + delta) % n
		if next < 0 {
			next += n
		}
		s.PaletteCursor = next
		syncSelection(entries, rows, true)
	}

	if s.PeekMobileLayout() {
		if !s.PaletteOpen {
			return
		}
		ui.Overlay(func() {
			s.renderMobileCommandPalettePage(tok, openSig, qSig, modeSig)
		})
		return
	}

	sz := c.Size().Peek()
	panelW := float32(tok.Spacing48) * 13
	if sz.Width > 0 && sz.Width-48 < panelW {
		panelW = max(float32(320), sz.Width-48)
	}
	panelH := float32(tok.Spacing48) * 11.5
	if sz.Height > 0 && sz.Height-48 < panelH {
		panelH = max(float32(320), sz.Height-48)
	}

	ui.Box().Key("command-palette-dlg").Children(func() {
		ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
			scrimCol := tok.Scrim.Alpha(0.55)
			if tok.Dark {
				scrimCol = tok.Scrim.Alpha(0.76)
			}
			backdrop.Style(
				theme.MobileOverlayFadeTransition(),
				style.Background(scrimCol),
				style.Padding(float32(tok.Spacing24)),
			)
			dlgLabel := "命令面板"
			if s.isPaletteSwitcherMode(modeSig.Peek()) {
				dlgLabel = "快速切换"
			}
			panelShadow := style.Shadow(
				style.BoxShadow{Y: 2, Blur: 8, Color: tok.ShadowAmbient},
				style.BoxShadow{Y: 16, Blur: 40, Color: tok.ShadowColor.Alpha(0.85)},
			)
			if tok.Dark {
				panelShadow = style.Shadow(
					style.BoxShadow{Y: 2, Blur: 10, Color: tok.ShadowAmbient},
					style.BoxShadow{Y: 20, Blur: 48, Color: tok.ShadowColor},
				)
			}
			panel.Label(dlgLabel).Style(
				style.Width(panelW),
				style.MaxWidth(panelW),
				style.Padding(float32(tok.Spacing12)),
				style.Gap(float32(tok.Spacing8)),
				style.MaxHeight(panelH),
				style.Radius(float32(tok.DialogRadius)),
				tokens.TopLitBorder(tok.Tokens, 1),
				panelShadow,
				theme.LiquidDialogTransition(),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			if !tok.LiquidGlass {
				panelBg := tok.Surface.Alpha(0.96)
				if tok.Dark {
					panelBg = tok.Surface
				}
				panel.Style(style.Background(panelBg))
			}
			var inp *ui.TextInputElement
			isComposing := func() bool {
				return inp != nil && inp.Composing()
			}
			panel.OnShortcut(0, ui.KeyDown, func() {
				if isComposing() {
					return
				}
				stepCursor(1)
			})
			panel.OnShortcut(0, ui.KeyUp, func() {
				if isComposing() {
					return
				}
				stepCursor(-1)
			})
			panel.OnShortcut(0, ui.KeyPageDown, func() {
				if isComposing() {
					return
				}
				stepCursor(8)
			})
			panel.OnShortcut(0, ui.KeyPageUp, func() {
				if isComposing() {
					return
				}
				stepCursor(-8)
			})
			cycleSwitcher := func(delta int) {
				if !s.isPaletteSwitcherMode(s.PaletteMode) {
					return
				}
				nextMode := s.cyclePaletteSwitcherMode(s.PaletteMode, delta)
				s.PaletteMode = nextMode
				modeSig.Set(nextMode)
				s.PaletteCursor = 0
				cursorSig.Set(0)
				if !isExternalLookupMode(nextMode) {
					s.resetExternalLookupState()
				}
			}
			returnToCommands := func() {
				s.PaletteMode = "commands"
				s.PaletteQuery = ""
				s.PaletteCursor = 0
				s.PaletteOpen = true
				modeSig.Set("commands")
				qSig.Set("")
				cursorSig.Set(0)
				openSig.Set(true)
				if inp != nil {
					inp.Focus()
				}
			}
			handleEscape := func() {
				if isComposing() {
					return
				}
				if isPaletteSubViewMode(s.PaletteMode) || isPaletteSubViewMode(modeSig.Peek()) {
					returnToCommands()
					return
				}
				s.closePalette()
			}
			panel.OnShortcut(0, ui.KeyTab, func() {
				if isComposing() {
					return
				}
				cycleSwitcher(1)
			})
			panel.OnShortcut(ui.Shift, ui.KeyTab, func() {
				if isComposing() {
					return
				}
				cycleSwitcher(-1)
			})
			panel.OnShortcut(0, ui.KeyEscape, handleEscape)
			panel.OverlayShortcut(0, ui.KeyEscape, handleEscape)
			panel.OnShortcut(0, ui.KeyBackspace, func() {
				if isComposing() {
					return
				}
				if isPaletteSubViewMode(s.PaletteMode) && strings.TrimSpace(qSig.Peek()) == "" {
					returnToCommands()
					openSig.Set(true)
					s.PaletteOpen = true
				}
			})
			syncPaletteSignals := func() {
				openSig.Set(s.PaletteOpen)
				if s.PaletteOpen {
					modeSig.Set(s.PaletteMode)
					qSig.Set(s.PaletteQuery)
					cursorSig.Set(s.PaletteCursor)
				} else {
					s.resetExternalLookupState()
				}
			}
			panel.OnShortcut(0, ui.KeyEnter, func() {
				if isComposing() {
					return
				}
				entries := s.buildPaletteEntries()
				if len(entries) == 0 {
					return
				}
				chosen := entries[clampCursor(len(entries))]
				s.executePaletteEntry(chosen, false)
				syncPaletteSignals()
			})
			panel.OnShortcut(ui.Cmd, ui.KeyEnter, func() {
				if isComposing() {
					return
				}
				entries := s.buildPaletteEntries()
				if len(entries) == 0 {
					return
				}
				chosen := entries[clampCursor(len(entries))]
				s.executePaletteEntry(chosen, true)
				syncPaletteSignals()
			})
			panel.OnShortcut(ui.Cmd|ui.Shift, ui.KeyF, func() {
				s.PaletteOpen = false
				openSig.Set(false)
				s.resetExternalLookupState()
				s.GlobalSearchQuery = ""
				s.GlobalSearchLastQuery = ""
				s.GlobalSearchCursor = 0
				s.GlobalSearchHits = nil
				s.GlobalSearchOpen = true
				s.signalPool().String("global-search-query", &s.GlobalSearchQuery).Set("")
				s.signalPool().Bool("global-search-open", &s.GlobalSearchOpen).Set(true)
				s.refreshGlobalSearch()
				s.Invalidate()
			})

			panel.Children(func() {
				ui.Show(func() bool { return isPaletteSubViewMode(modeSig.Get()) }, func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
						backBtn := ui.ButtonBase().Key("pal-sub-back").Label("返回命令").
							Style(
								style.Direction(style.Horizontal),
								style.Align(style.Center),
								style.Gap(float32(tok.Spacing4)),
								style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(style.Transparent),
								style.Hover(style.Background(tok.GhostHover)),
								ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
								style.NoShrink(true),
							).OnClick(returnToCommands)
						theme.ApplyTactilePress(backBtn)
						backBtn.Children(func() {
							ui.Icon(lucide.ArrowLeft()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
							ui.Text("返回命令").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.SingleLine(true))
						})
						ui.Text("·").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						ui.Text(func() string { return paletteSubViewTitle(modeSig.Get()) }).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true))
					})
				})

				searchWell := ui.Row().Style(
					style.Width(style.Fill),
					style.MinHeight(float32(tok.InputHeight)+float32(tok.Spacing4)),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					style.Radius(float32(tok.ControlRadius)),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
				)
				theme.ApplyRecessedWell(searchWell, tok)
				searchWell.Children(func() {
					ui.Icon(lucide.Search()).Style(style.Width(float32(tok.Spacing16)), style.Height(float32(tok.Spacing16)), style.TextColor(tok.TextMuted), style.NoShrink(true))
					inp = ui.TextInputBase(qSig)
					inpLabel := "命令面板"
					if s.isPaletteSwitcherMode(modeSig.Peek()) {
						inpLabel = "快速切换"
					}
					inp.Label(inpLabel).Role(ui.RoleComboBox)
					inp.AutoComplete(ui.AutoCompleteList).HasPopup(ui.PopupListBox)
					inp.Placeholder(palettePlaceholder(s, modeSig.Peek())).Style(style.Width(style.Fill), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.PlaceholderColor(tok.TextPlaceholder), style.Padding(float32(tok.Spacing4)*0.5, 0), style.Grow(1), style.MinWidth(0))
					ui.Effect(func() {
						_ = pluginRevSig.Get()
						m := modeSig.Get()
						inp.Placeholder(palettePlaceholder(s, m))
						if s.isPaletteSwitcherMode(m) {
							inp.Label("快速切换")
							panel.Label("快速切换")
						} else {
							inp.Label("命令面板")
							panel.Label("命令面板")
						}
					})
					// UI-15: Preempt MyGo's built-in textEdit.editKey while IME is composing (MyGo's appKey
					// skips OnTextKey during active composition), so leaked raw KeyPress(Backspace/Enter/Escape)
					// on Windows/Linux never eats committed CJK prefixes or closes/executes prematurely.
					inp.OnKey(func(k ui.KeyEvent) bool {
						if !ui.Untrack(inp.Composing) {
							return false
						}
						if k.Mods&(ui.Cmd|ui.Ctrl|ui.Alt) != 0 {
							return false
						}
						switch k.Key {
						case ui.KeyBackspace, ui.KeyDelete, ui.KeyEnter, ui.KeyEscape, ui.KeyTab,
							ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight,
							ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown:
							return true
						}
						return false
					})
					inp.OnTextKey(func(k ui.TextKey) bool {
						if inp.Composing() {
							switch k.Key {
							case ui.KeyEnter, ui.KeyEscape, ui.KeyBackspace, ui.KeyTab, ui.KeyUp, ui.KeyDown, ui.KeyPageUp, ui.KeyPageDown:
								return true
							}
							return false
						}
						if k.Key == ui.KeyTab && s.isPaletteSwitcherMode(s.PaletteMode) {
							if k.Mods&ui.Shift != 0 {
								cycleSwitcher(-1)
							} else {
								cycleSwitcher(1)
							}
							return true
						}
						if k.Key == ui.KeyEscape && isPaletteSubViewMode(s.PaletteMode) {
							returnToCommands()
							return true
						}
						if k.Key == ui.KeyBackspace && isPaletteSubViewMode(s.PaletteMode) && strings.TrimSpace(qSig.Peek()) == "" {
							returnToCommands()
							return true
						}
						entries := s.buildPaletteEntries()
						if len(entries) == 0 {
							return false
						}
						switch k.Key {
						case ui.KeyDown:
							stepCursor(1)
							return true
						case ui.KeyUp:
							stepCursor(-1)
							return true
						case ui.KeyPageDown:
							stepCursor(8)
							return true
						case ui.KeyPageUp:
							stepCursor(-8)
							return true
						case ui.KeyEnter:
							chosen := entries[clampCursor(len(entries))]
							s.executePaletteEntry(chosen, k.Mods&ui.Cmd != 0)
							syncPaletteSignals()
							return true
						}
						return false
					})
					inp.AutoFocus()
				})

				// Ctrl+O Quick Switcher ONLY: recessed pills (全部 | 文件 | 试剂库 | 动物房 [+ enabled plugin tabs]).
				// Ctrl+P / Ctrl+K commands mode and templates sub-view show NO recessed tab bar.
				ui.Show(func() bool {
					_ = pluginRevSig.Get()
					return s.isPaletteSwitcherMode(modeSig.Get())
				}, func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						ui.Dynamic(func() {
							_ = pluginRevSig.Get()
							tabs := s.paletteSwitcherTabsList()
							modeTrack := ui.Row().Style(style.Align(style.Center), style.Padding(float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(0), style.Gap(2), style.NoShrink(true))
							theme.ApplyRecessedWell(modeTrack, tok)
							modeTrack.Children(func() {
								pillShadow := style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient})
								if tok.Dark {
									pillShadow = style.Shadow(
										style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
										style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient},
									)
								}
								for _, m := range tabs {
									m := m
									isSel := func() bool { return modeSig.Get() == m.key }
									chip := ui.ButtonBase().Key("pal-mode-"+m.key).Label(m.lbl).
										Style(
											style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
											style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
											style.BorderWidth(0),
											style.Background(style.Transparent),
											style.When(func() bool { return !isSel() }, style.Hover(style.Background(tok.GhostHover))),
											ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
											style.NoShrink(true),
										).OnClick(func() {
										s.PaletteMode = m.key
										modeSig.Set(m.key)
										s.PaletteCursor = 0
										cursorSig.Set(0)
										if !isExternalLookupMode(m.key) {
											s.resetExternalLookupState()
										}
										if inp != nil {
											inp.Focus()
										}
									})
									theme.ApplyTactilePress(chip)
									chip.Children(func() {
										ui.Box().IgnoreInput(true).Style(
											style.Position(style.Absolute),
											style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
										).Children(func() {
											ui.Show(isSel, func() {
												ui.Box().IgnoreInput(true).Style(
													style.Position(style.Absolute),
													style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
													style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
													style.Background(tok.Surface),
													style.BorderWidth(0),
													pillShadow,
													theme.SharedPillTransition("pal-mode-pill"),
												)
											})
										})
										ui.Text(m.lbl).Style(
											style.FontSize(float32(tok.TextMeta)),
											style.TextColor(func() style.Color {
												if isSel() {
													return tok.Text
												}
												return tok.TextMuted
											}),
											style.When(isSel, style.FontWeight(style.Medium)),
											style.SingleLine(true),
										)
									})
								}
							})
						})
					})
				})

				ui.Divider()

				// Smoothly pivot `>` prefix from Ctrl+O switcher into Ctrl+P commands mode,
				// clear stale external preview when query diverges, and keep selection synced.
				ui.Watch(func() string { return qSig.Get() + "\x00" + modeSig.Get() }, func(_, _ string) {
					curQ := qSig.Get()
					curMode := modeSig.Get()
					if nextMode, nextQ, pivoted := pivotGreaterPrefix(curMode, curQ); pivoted {
						s.PaletteMode = nextMode
						s.PaletteQuery = nextQ
						s.PaletteCursor = 0
						s.resetExternalLookupState()
						modeSig.Set(nextMode)
						qSig.Set(nextQ)
						cursorSig.Set(0)
						return
					}
					if s.extLookupQuery != "" && strings.TrimSpace(curQ) != s.extLookupQuery {
						s.resetExternalLookupState()
					}
					rows := shownRowsMemo.Get()
					var entries []paletteEntry
					for _, r := range rows {
						if !r.isHeader {
							entries = append(entries, r.entry)
						}
					}
					syncSelection(entries, rows, false)
				})

				ui.Show(func() bool { return len(shownRowsMemo.Get()) == 0 }, func() {
					curMode := modeSig.Peek()
					if curMode == "templates" && strings.TrimSpace(qSig.Peek()) == "" {
						actionLbl := ""
						var onAct func()
						if s.OnSeedDefaultTemplates != nil {
							actionLbl = "导入常用实验模板"
							onAct = func() {
								s.OnSeedDefaultTemplates()
								tplRefreshSig.Set(tplRefreshSig.Get() + 1)
								s.Invalidate()
							}
						}
						kit.EmptyStateCard(tok, kit.EmptyStateProps{
							Icon:        lucide.FileCode(),
							Title:       "模板文件夹暂无模板",
							Hint:        "将任意 .md 笔记放入 " + s.effectiveTemplateFolder() + "/ 即可作为模板插入当前文档。",
							ActionLabel: actionLbl,
							OnAction:    onAct,
						})
						return
					}
					emptyTitle := "未找到匹配命令"
					emptyHint := "尝试输入命令名称或清空搜索。"
					emptyShortcuts := []string{"Ctrl", "P"}
					if s.isPaletteSwitcherMode(curMode) {
						emptyTitle = "未找到匹配文件、试剂或笼卡"
						emptyHint = "尝试输入实验名称、货号、试剂位置或直接清空搜索。"
						emptyShortcuts = []string{"Ctrl", "O"}
					} else if curMode == "templates" {
						emptyTitle = "未找到匹配模板"
						emptyHint = "尝试其他关键词或清空搜索。"
					} else if curMode == "export" {
						emptyTitle = "暂无可用导出项"
						emptyHint = "请先打开一份实验文档，或搜索其他关键词。"
					} else if curMode == "theme" {
						emptyTitle = "未找到匹配主题"
						emptyHint = "尝试输入 默认、暖纸、冷灰、深色 或 纯黑。"
					}
					kit.EmptyStateCard(tok, kit.EmptyStateProps{
						Icon:        lucide.Search(),
						Title:       emptyTitle,
						Hint:        emptyHint,
						ActionLabel: "清空搜索",
						Shortcuts:   emptyShortcuts,
						OnAction: func() {
							s.PaletteQuery = ""
							qSig.Set("")
							s.PaletteCursor = 0
							cursorSig.Set(0)
						},
					})
				})

				rowH := float32(tok.Spacing32)
				listMaxH := rowH * 10.0
				ui.Show(func() bool { return len(shownRowsMemo.Get()) > 0 }, func() {
					palList = ui.List(shownRowsMemo, func(r paletteListRow) string { return r.key }, func(r paletteListRow, row ui.ListRow) {
						if r.isHeader {
							row.Element().Disabled(true).Style(
								style.Width(style.Fill),
								style.Padding(float32(tok.Spacing4), float32(tok.Spacing12), float32(tok.Spacing4), float32(tok.Spacing12)),
								style.Align(style.Start),
								style.Justify(style.Center),
							)
							ui.Text(r.header).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.FontWeight(style.Medium),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
							)
							return
						}

						entry := r.entry
						isCmdLike := entry.kind == paletteAction || entry.kind == paletteTemplate
						row.Element().OnClick(func() {
							s.executePaletteEntry(entry, false)
							syncPaletteSignals()
						})
						if entry.subtitle != "" {
							row.Element().Description(entry.subtitle)
						}
						ui.Effect(func() {
							if row.Selected() && inp != nil {
								inp.ActiveDescendant(row.Element())
							}
						})
						row.Element().Style(
							style.Width(style.Fill),
							style.MinHeight(rowH),
							style.Direction(style.Horizontal),
							style.Align(style.Center),
							style.Gap(float32(tok.Spacing8)),
							style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
							style.Radius(tok.InnerDialogRadius(tok.Spacing8)),
							style.Background(func() style.Color {
								if row.Selected() {
									return tok.SelectedRow
								}
								return style.Transparent
							}),
							style.When(func() bool { return !row.Selected() }, style.Hover(style.Background(tok.GhostHover))),
							style.Checked(style.Background(tok.SelectedRow), style.TextColor(tok.Text)),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
						)

						ui.Icon(paletteEntryIcon(entry)).Style(
							style.Width(float32(tok.IconSm)),
							style.Height(float32(tok.IconSm)),
							style.TextColor(func() style.Color {
								if row.Selected() {
									return tok.Accent
								}
								return tok.TextMuted
							}),
							style.NoShrink(true),
						)
						if isCmdLike {
							// Obsidian-style single-line compact command row: keep subtitle/keywords
							// for fuzzy search only, never draw noisy gray sub-text on line 2.
							ui.Text(entry.title).Style(
								style.FontSize(float32(tok.TextData)),
								style.FontWeight(style.Medium),
								style.TextColor(tok.Text),
								style.SingleLine(true),
								style.Ellipsis("…"),
								style.Grow(1),
								style.MinWidth(0),
							)
							if entry.shortcut != "" {
								renderPaletteShortcutKeycaps(tok, entry.shortcut)
							} else if isPaletteSubViewTriggerKey(entry.key) {
								ui.Icon(lucide.ChevronRight()).Style(
									style.Width(float32(tok.IconSm)),
									style.Height(float32(tok.IconSm)),
									style.TextColor(tok.TextMuted),
									style.NoShrink(true),
								)
							}
							return
						}

						// Ctrl+O Quick Switcher: compact single-line left/right row.
						if badge := paletteSwitcherEntryBadge(entry); badge != "" {
							ui.Text(badge).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)),
								style.Radius(float32(tok.ControlRadius)),
								style.Background(tok.RecessedWell),
								style.SingleLine(true),
								style.NoShrink(true),
							)
						}
						ui.Text(entry.title).Style(
							style.FontSize(float32(tok.TextData)),
							style.FontWeight(style.Medium),
							style.TextColor(tok.Text),
							style.SingleLine(true),
							style.Ellipsis("…"),
							style.Grow(1),
							style.MinWidth(0),
						)
						if rightMeta := paletteSwitcherRightMeta(entry); rightMeta != "" && entry.kind != paletteExternalLookup {
							ui.Text(rightMeta).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.SingleLine(true),
								style.Ellipsis("…"),
								style.MaxWidth(style.Percent(40)),
								style.NoShrink(true),
							)
						}
						if entry.kind == paletteExternalLookup {
							tagText := "手动触发"
							if s.extLookupLoading && s.extLookupQuery == entry.lookupQ {
								tagText = "检索中…"
							}
							ui.Text(tagText).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(tok.TextMuted),
								style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
								style.Radius(float32(tok.PillRadius)),
								style.Background(tok.RecessedWell),
								style.SingleLine(true),
								style.NoShrink(true),
							)
						}
						if (entry.kind == paletteExperiment && entry.exp != nil) || (entry.kind == paletteAsset && entry.assetPath != "" && entry.assetKind != vault.FileKindImage) {
							components.IconButton(lucide.Columns2(), "在分屏中打开", components.ButtonGhost).OnClick(func() {
								s.executePaletteEntry(entry, true)
								openSig.Set(false)
							})
						}
					}).
						Select(chosenKeySig).
						RowHeight(rowH).
						RowLabel(func(r paletteListRow) string {
							if r.isHeader {
								return r.header
							}
							return r.entry.title
						})
					palList.KeepFocus()
					palList.Label("命令面板").Style(style.Width(style.Fill), style.Height(listMaxH), style.MinHeight(0), style.Padding(0))
					if inp != nil {
						inp.Controls(palList.Element)
					}
				})

				ui.Show(func() bool {
					return isExternalLookupMode(modeSig.Get()) &&
						!s.ExternalLookupOffline &&
						(s.extLookupLoading || s.extLookupErr != "" || s.extLookupPreview != nil)
				}, func() {
					s.renderExternalReagentPreviewCard(tok, openSig, false)
				})
			})
		})
	})
}

func provenanceDotColor(tok theme.Tokens, prov string) style.Color {
	switch prov {
	case "kb_model":
		return tok.Warning
	case "api", "jsonld", "url_rule":
		return tok.Success
	default:
		return tok.TextMuted
	}
}

func previewOverallProvenance(p ExternalReagentPreview) string {
	hasGreen := false
	hasAmber := false
	for _, prov := range p.Sources {
		switch prov {
		case "api", "jsonld", "url_rule":
			hasGreen = true
		case "kb_model":
			hasAmber = true
		}
	}
	if hasGreen {
		return "api"
	}
	if hasAmber {
		return "kb_model"
	}
	return ""
}

func adapterTierDotColor(tok theme.Tokens, p ExternalReagentPreview) style.Color {
	switch strings.ToLower(strings.TrimSpace(p.AdapterTier)) {
	case "api", "direct":
		return tok.Success
	case "paste":
		return tok.Warning
	}
	return provenanceDotColor(tok, previewOverallProvenance(p))
}

func externalAdapterDisplayLabel(p ExternalReagentPreview) string {
	return firstNonEmptyStr(strings.TrimSpace(p.AdapterName), strings.TrimSpace(p.SourceLabel))
}

func (s *Shell) renderExternalReagentPreviewCard(tok theme.Tokens, openSig *ui.Signal[bool], isMobile bool) {
	card := ui.Column().Key("ext-reagent-preview-card").Style(
		style.Width(style.Fill),
		style.Padding(float32(tok.Spacing12)),
		style.Gap(float32(tok.Spacing8)),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.Elevated),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
	)
	card.Children(func() {
		if s.extLookupLoading {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.LoaderCircle()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
				ui.Text(fmt.Sprintf("检索中… “%s”", s.extLookupQuery)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			})
			return
		}
		if s.extLookupErr != "" {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.CircleAlert()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.Warning), style.NoShrink(true))
				ui.Text(s.extLookupErr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Wrap(true))
			})
			return
		}
		p := s.extLookupPreview
		if p == nil {
			return
		}
		displayTitle := firstNonEmptyStr(p.Name, p.CatalogNo, s.extLookupQuery)
		adapterLabel := externalAdapterDisplayLabel(*p)
		adapterDot := adapterTierDotColor(tok, *p)
		// Header row: overall provenance dot + name + optional biosample kind + cache indicator + transparent adapter pill
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Box().Style(
				style.Width(6),
				style.Height(6),
				style.Radius(float32(tok.PillRadius)),
				style.Background(adapterDot),
				style.NoShrink(true),
			)
			ui.Text(displayTitle).Style(
				style.FontSize(float32(tok.TextBody)),
				style.FontWeight(style.Medium),
				style.TextColor(tok.Text),
				style.Grow(1),
				style.MinWidth(0),
				style.SingleLine(true),
				style.Ellipsis("…"),
			)
			if strings.TrimSpace(p.ItemType) == "biosample" {
				bioTag := firstNonEmptyStr(strings.TrimSpace(p.SampleKind), "生物样本")
				kit.Badge(bioTag, components.BadgeNeutral).Key("ext-reagent-biosample-tag")
			}
			if p.FromCache {
				kit.Badge("缓存", components.BadgeNeutral)
			}
			if adapterLabel != "" {
				ui.Row().Key("ext-reagent-adapter-pill").Style(
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing4)),
					style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
					style.Radius(float32(tok.PillRadius)),
					style.Background(tok.RecessedWell),
					style.NoShrink(true),
				).Children(func() {
					ui.Box().Style(
						style.Width(6),
						style.Height(6),
						style.Radius(float32(tok.PillRadius)),
						style.Background(adapterDot),
						style.NoShrink(true),
					)
					ui.Text(adapterLabel).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.SingleLine(true),
					)
				})
			}
		})

		// Compact matched metadata items with per-field provenance dots
		type metaField struct {
			label string
			prov  string
		}
		var fields []metaField
		if vc := strings.TrimSpace(strings.Trim(p.Vendor+" "+p.CatalogNo, " ")); vc != "" {
			prov := p.Sources["catalogNo"]
			if prov == "" {
				prov = p.Sources["vendor"]
			}
			fields = append(fields, metaField{label: vc, prov: prov})
		}
		if p.StorageTemp != "" {
			st := p.StorageTemp
			if p.LightSensitive {
				st += " · 避光"
			}
			fields = append(fields, metaField{label: st, prov: p.Sources["storageTemp"]})
		}
		if p.PackQty > 0 {
			qtyStr := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", p.PackQty), "0"), ".")
			pack := strings.TrimSpace(qtyStr + " " + p.PackUnit)
			if pack != "" {
				fields = append(fields, metaField{label: pack, prov: p.Sources["packQty"]})
			}
		} else if p.VolumeNote != "" {
			fields = append(fields, metaField{label: p.VolumeNote, prov: p.Sources["packQty"]})
		}
		if p.MolecularWeight != "" {
			fields = append(fields, metaField{label: "MW " + p.MolecularWeight, prov: p.Sources["mw"]})
		}
		if p.CAS != "" {
			fields = append(fields, metaField{label: "CAS " + p.CAS, prov: p.Sources["cas"]})
		}
		if p.RRID != "" {
			fields = append(fields, metaField{label: p.RRID, prov: p.Sources["rrid"]})
		}
		if p.ShelfLifeDays > 0 {
			fields = append(fields, metaField{label: fmt.Sprintf("效期 %d 天", p.ShelfLifeDays), prov: p.Sources["shelfLifeDays"]})
		}
		if len(fields) > 0 {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
				for _, f := range fields {
					f := f
					ui.Row().Style(
						style.Align(style.Center),
						style.Gap(float32(tok.Spacing4)),
						style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.RecessedWell),
						style.NoShrink(true),
					).Children(func() {
						ui.Box().Style(
							style.Width(6),
							style.Height(6),
							style.Radius(float32(tok.PillRadius)),
							style.Background(provenanceDotColor(tok, f.prov)),
							style.NoShrink(true),
						)
						ui.Text(f.label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true))
					})
				}
			})
		}

		if p.NeedsTextPaste || strings.TrimSpace(p.Notice) != "" {
			noticeText := strings.TrimSpace(p.Notice)
			if noticeText == "" {
				noticeText = "该官网启用了反爬保护，可在浏览器复制商品页文字后在添加弹窗粘贴，本地离线解析填入。"
			}
			ui.Row().Style(
				style.Width(style.Fill),
				style.Align(style.Start),
				style.Gap(float32(tok.Spacing8)),
				style.Padding(float32(tok.Spacing8)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.RecessedWell),
			).Children(func() {
				ui.Icon(lucide.Info()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted), style.NoShrink(true))
				ui.Text(noticeText).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Wrap(true), style.Grow(1), style.MinWidth(0))
			})
		}

		// 1-click actions: 插入 @试剂 / + 预填入库
		previewCopy := *p
		ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Align(style.Center), style.Gap(float32(tok.Spacing8)), style.Wrap(true)).Children(func() {
			insBtn := components.Button("插入 @试剂", components.ButtonSecondary).Key("ext-reagent-insert-ref").OnClick(func() {
				s.PaletteOpen = false
				openSig.Set(false)
				s.resetExternalLookupState()
				if s.OnInsertReagentRef != nil {
					s.OnInsertReagentRef(previewCopy)
				}
				s.Invalidate()
			})
			preBtn := components.Button("+ 预填入库", components.ButtonPrimary).Key("ext-reagent-prefill").OnClick(func() {
				s.PaletteOpen = false
				openSig.Set(false)
				s.resetExternalLookupState()
				if s.OnPrefillNewReagent != nil {
					s.OnPrefillNewReagent(previewCopy)
				}
				s.Invalidate()
			})
			if isMobile {
				insBtn.Style(style.MinHeight(float32(tok.Spacing48)))
				preBtn.Style(style.MinHeight(float32(tok.Spacing48)))
			}
		})
	})
}

func renderPaletteShortcutKeycaps(tok theme.Tokens, chord string) {
	chord = formatHotkeySpecDisplay(chord)
	if chord == "" {
		return
	}
	alts := strings.Split(chord, "/")
	ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)), style.NoShrink(true)).Children(func() {
		for ai, alt := range alts {
			alt = strings.TrimSpace(alt)
			if alt == "" {
				continue
			}
			if ai > 0 {
				ui.Text("/").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
			}
			parts := strings.Split(alt, "+")
			kit.ShortcutKeycaps(tok, parts...)
		}
	})
}

func (s *Shell) renderMobileCommandPalettePage(tok theme.Tokens, openSig *ui.Signal[bool], qSig, modeSig *ui.Signal[string]) {
	c := ui.Current()
	t := peekTheme(c)
	insets := c.SafeArea().Peek()
	topSafe, rightSafe, bottomSafe, leftSafe := insets.Top, insets.Right, insets.Bottom, insets.Left
	s.renderMobileSwipeBackContainer("mb-pal-root", tok, func() {
		s.PaletteOpen = false
		openSig.Set(false)
		s.resetExternalLookupState()
		s.Invalidate()
	}, func() {
		// Sticky Full-Screen Header: Search box + Cancel + Scope selector row (Ctrl+O only)
		ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(3), t.Space(4)+leftSafe), style.Gap(t.Space(2)), style.Background(tok.Surface)).OverlayShortcut(0, ui.KeyEscape, func() {
			if isPaletteSubViewMode(s.PaletteMode) || isPaletteSubViewMode(modeSig.Peek()) {
				s.PaletteMode = "commands"
				s.PaletteQuery = ""
				s.PaletteCursor = 0
				s.PaletteOpen = true
				modeSig.Set("commands")
				qSig.Set("")
				openSig.Set(true)
				s.Invalidate()
				return
			}
			s.PaletteOpen = false
			openSig.Set(false)
			s.resetExternalLookupState()
			s.Invalidate()
		}).Children(func() {
			ui.Show(func() bool { return isPaletteSubViewMode(modeSig.Get()) }, func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					backBtn := ui.ButtonBase().Key("mb-pal-sub-back").Label("返回命令").
						Style(
							style.Direction(style.Horizontal),
							style.Align(style.Center),
							style.Gap(t.Space(1)),
							style.Padding(t.Space(1), t.Space(2)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(style.Transparent),
							style.Hover(style.Background(tok.GhostHover)),
						).OnClick(func() {
						s.PaletteMode = "commands"
						s.PaletteQuery = ""
						s.PaletteCursor = 0
						modeSig.Set("commands")
						qSig.Set("")
						s.Invalidate()
					})
					theme.ApplyTactilePress(backBtn)
					backBtn.Children(func() {
						ui.Icon(lucide.ArrowLeft()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
						ui.Text("返回命令").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.SingleLine(true))
					})
					ui.Text("·").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					ui.Text(func() string { return paletteSubViewTitle(modeSig.Get()) }).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true))
				})
			})

			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
				searchWell := ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(0), style.Align(style.Center), style.Gap(t.Space(2)))
				theme.ApplyRecessedWell(searchWell, tok)
				searchWell.Children(func() {
					ui.Icon(lucide.Search()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.TextMuted))
					inp := ui.TextInputBase(qSig)
					inp.Placeholder(palettePlaceholder(s, modeSig.Peek())).Style(style.Grow(1), style.MinWidth(0), style.FontSize(float32(tok.TextBody)), style.TextColor(tok.Text), style.PlaceholderColor(tok.TextPlaceholder))
					ui.Effect(func() {
						inp.Placeholder(palettePlaceholder(s, modeSig.Get()))
					})
					inp.AutoFocus()
				})
				components.Button("取消", components.ButtonGhost).Style(style.Shrink(0)).OnClick(func() {
					s.PaletteOpen = false
					openSig.Set(false)
					s.resetExternalLookupState()
					s.Invalidate()
				})
			})

			mbPluginRevSig := s.ensurePluginRevSig()
			ui.Show(func() bool {
				_ = mbPluginRevSig.Get()
				return s.isPaletteSwitcherMode(modeSig.Get())
			}, func() {
				ui.Dynamic(func() {
					_ = mbPluginRevSig.Get()
					tabs := s.paletteSwitcherTabsList()
					modeTrack := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(t.Space(1)/2), style.Radius(float32(tok.ControlRadius)), style.BorderWidth(0), style.Gap(t.Space(1)))
					theme.ApplyRecessedWell(modeTrack, tok)
					modeTrack.Children(func() {
						pillShadow := style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient})
						if tok.Dark {
							pillShadow = style.Shadow(
								style.BoxShadow{Y: 1, Color: tok.SpecularRimTop, Inset: true},
								style.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient},
							)
						}
						for _, m := range tabs {
						m := m
						isSel := func() bool { return modeSig.Get() == m.key }
						chip := ui.ButtonBase().Key("mb-pal-mode-"+m.key).Label(m.lbl).
							Style(
								style.Grow(1),
								style.Basis(0),
								style.Padding(t.Space(1), t.Space(2)),
								style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
								style.BorderWidth(0),
								style.Background(style.Transparent),
								style.When(func() bool { return !isSel() }, style.Hover(style.Background(tok.GhostHover))),
								ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
								style.Align(style.Center),
								style.Justify(style.Center),
							).
							OnClick(func() {
								s.PaletteMode = m.key
								modeSig.Set(m.key)
								s.PaletteCursor = 0
								if !isExternalLookupMode(m.key) {
									s.resetExternalLookupState()
								}
							})
						theme.ApplyTactilePress(chip)
						chip.Children(func() {
							ui.Box().IgnoreInput(true).Style(
								style.Position(style.Absolute),
								style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
							).Children(func() {
								ui.Show(isSel, func() {
									ui.Box().IgnoreInput(true).Style(
										style.Position(style.Absolute),
										style.Top(0), style.Right(0), style.Bottom(0), style.Left(0),
										style.Radius(tok.InnerControlRadius(tok.Spacing4/2)),
										style.Background(tok.Surface),
										style.BorderWidth(0),
										pillShadow,
										theme.SharedPillTransition("mb-pal-mode-pill"),
									)
								})
							})
							ui.Text(m.lbl).Style(
								style.FontSize(float32(tok.TextMeta)),
								style.TextColor(func() style.Color {
									if isSel() {
										return tok.Text
									}
									return tok.TextMuted
								}),
								style.When(isSel, style.FontWeight(style.Medium)),
								style.SingleLine(true),
							)
							})
						}
					})
				})
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

		ui.Watch(func() string { return qSig.Get() + "\x00" + modeSig.Get() }, func(_, _ string) {
			curQ := qSig.Get()
			curMode := modeSig.Get()
			if nextMode, nextQ, pivoted := pivotGreaterPrefix(curMode, curQ); pivoted {
				s.PaletteMode = nextMode
				s.PaletteQuery = nextQ
				s.PaletteCursor = 0
				s.resetExternalLookupState()
				modeSig.Set(nextMode)
				qSig.Set(nextQ)
				return
			}
			if s.extLookupQuery != "" && strings.TrimSpace(curQ) != s.extLookupQuery {
				s.resetExternalLookupState()
			}
		})

		ui.Dynamic(func() {
			s.PaletteQuery = qSig.Get()
			s.PaletteMode = modeSig.Get()
			entries := s.buildPaletteEntries()

			if len(entries) == 0 {
				ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(6)+bottomSafe, t.Space(4)+leftSafe)).
					Children(func() {
						if s.PaletteMode == "templates" && strings.TrimSpace(s.PaletteQuery) == "" {
							actionLbl := ""
							var onAct func()
							if s.OnSeedDefaultTemplates != nil {
								actionLbl = "导入常用实验模板"
								onAct = func() {
									s.OnSeedDefaultTemplates()
									s.Invalidate()
								}
							}
							kit.EmptyStateCard(tok, kit.EmptyStateProps{
								Icon:        lucide.FileCode(),
								Title:       "模板文件夹暂无模板",
								Hint:        "将任意 .md 笔记放入 " + s.effectiveTemplateFolder() + "/ 即可作为模板。",
								ActionLabel: actionLbl,
								OnAction:    onAct,
							})
							return
						}
						kit.EmptyStateCard(tok, kit.EmptyStateProps{
							Icon:        lucide.Search(),
							Title:       "未找到匹配项",
							Hint:        "尝试输入其他关键词或清空搜索词。",
							ActionLabel: "清空搜索",
							OnAction: func() {
								s.PaletteQuery = ""
								qSig.Set("")
								s.PaletteCursor = 0
								s.resetExternalLookupState()
							},
						})
					})
				return
			}

			ui.ScrollView().Key("mb-pal-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(4)+rightSafe, max(float32(112), s.MobileBottomReserve()+float32(tok.Spacing48))+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(1))).Children(func() {
					var lastKind paletteEntryKind = 255
					for _, entry := range entries {
						entry := entry
						if entry.kind != lastKind {
							lastKind = entry.kind
							ui.Text(paletteGroupLabel(entry.kind)).
								Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.TextMuted), style.Padding(t.Space(2), t.Space(1), t.Space(1), t.Space(1)))
						}
						rowBtn := ui.ButtonBase().Key("mb-pal-"+entry.key).Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(0), style.Hover(style.Background(tok.GhostHover)), ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}), style.Justify(style.Start)).Label(entry.title).
							OnClick(func() {
								s.executePaletteEntry(entry, false)
								openSig.Set(s.PaletteOpen)
								if s.PaletteOpen {
									modeSig.Set(s.PaletteMode)
									qSig.Set(s.PaletteQuery)
								}
							})
						theme.ApplyTactilePress(rowBtn)
						rowBtn.Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(3))).Children(func() {
								ui.Box().Style(
									style.Width(float32(tok.IconBoxSize)),
									style.Height(float32(tok.IconBoxSize)),
									style.Radius(float32(tok.ControlRadius)),
									style.Background(tok.Elevated),
									style.BorderWidth(1),
									style.BorderColor(tok.BorderSubtle),
									style.Align(style.Center),
									style.Justify(style.Center),
									style.NoShrink(true),
								).Children(func() {
									ui.Icon(paletteEntryIcon(entry)).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
								})
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
									ui.Text(entry.title).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
									if entry.subtitle != "" {
										ui.Text(entry.subtitle).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
									}
								})
								if entry.kind == paletteExternalLookup {
									tagText := "手动触发"
									if s.extLookupLoading && s.extLookupQuery == entry.lookupQ {
										tagText = "检索中…"
									}
									ui.Text(tagText).Style(
										style.FontSize(float32(tok.TextMeta)),
										style.TextColor(tok.TextMuted),
										style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
										style.Radius(float32(tok.PillRadius)),
										style.Background(tok.RecessedWell),
										style.SingleLine(true),
										style.NoShrink(true),
									)
								}
							})
						})
					}
					if isExternalLookupMode(s.PaletteMode) && !s.ExternalLookupOffline && (s.extLookupLoading || s.extLookupErr != "" || s.extLookupPreview != nil) {
						s.renderExternalReagentPreviewCard(tok, openSig, true)
					}
				})
			})
		})
	})
}

func pantryQuickStatusBadge(st string) (string, components.BadgeVariant) {
	switch st {
	case "expired":
		return "已过期", components.BadgeDanger
	case "near_expiry":
		return "临期", components.BadgeWarning
	case "exhausted":
		return "已用尽", components.BadgeNeutral
	case "opened":
		return "已开封", components.BadgeAccent
	default:
		return "未开封", components.BadgeSuccess
	}
}

func isPaletteSubViewTriggerKey(key string) bool {
	return key == "cmd-insert-template" || key == "cmd-export-menu" || key == "cmd-theme-menu"
}

func paletteSwitcherKindBadge(k paletteEntryKind) string {
	switch k {
	case paletteExperiment:
		return "文件"
	case paletteAsset:
		return "数据"
	case palettePantry:
		return "试剂"
	case paletteCage:
		return "动物"
	default:
		return ""
	}
}

func paletteSwitcherEntryBadge(e paletteEntry) string {
	if e.customBadge != "" {
		return e.customBadge
	}
	if e.kind == paletteAsset {
		switch e.assetKind {
		case vault.FileKindImage:
			return "图片"
		case vault.FileKindData:
			return "数据"
		default:
			return "附件"
		}
	}
	return paletteSwitcherKindBadge(e.kind)
}

func paletteSwitcherRightMeta(e paletteEntry) string {
	if e.kind == paletteExperiment && e.exp != nil {
		var parts []string
		if p := strings.TrimSpace(e.exp.Folder); p != "" {
			parts = append(parts, p)
		} else if p := strings.TrimSpace(e.exp.FilePath); p != "" {
			parts = append(parts, p)
		}
		if d := strings.TrimSpace(e.exp.Date); d != "" {
			parts = append(parts, d)
		}
		if len(parts) > 0 {
			return strings.Join(parts, " · ")
		}
	}
	return e.subtitle
}

func isSecondaryHostCommand(cmd PaletteCommand) bool {
	lowID := strings.ToLower(strings.TrimSpace(cmd.ID))
	if lowID == "feedback-mode-toggle" || strings.HasPrefix(lowID, "dev-ui-") {
		return true
	}
	return strings.Contains(cmd.Title, "截图标注反馈")
}

func paletteGroupLabel(k paletteEntryKind) string {
	switch k {
	case paletteExperiment:
		return "笔记 / 实验"
	case paletteAsset:
		return "数据与附件"
	case paletteTemplate:
		return "实验模板"
	case paletteCage:
		return "动物房笼卡"
	case palettePantry:
		return "储藏室试剂"
	case paletteExternalLookup:
		return "外部档案"
	case palettePluginItem:
		return "插件结果"
	default:
		return "快捷命令"
	}
}

func (s *Shell) isStepExperiment(exp ExperimentItem) bool {
	if len(exp.DaySteps) > 0 || exp.IsDerivedStep {
		return true
	}
	if s != nil && strings.TrimSpace(exp.FilePath) != "" {
		norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(exp.FilePath), "\\", "/"), "/")
		for i := range s.VaultFiles {
			vf := &s.VaultFiles[i]
			if strings.Trim(strings.ReplaceAll(strings.TrimSpace(vf.RelPath), "\\", "/"), "/") == norm {
				if vf.IsTemplate {
					return false
				}
				return vf.HasSteps
			}
		}
	}
	return false
}

func (s *Shell) noteIconForExperiment(exp ExperimentItem) *ui.SVG {
	if s.isStepExperiment(exp) {
		return lucide.FlaskConical()
	}
	return lucide.FileText()
}

func paletteEntryIcon(e paletteEntry) *ui.SVG {
	if e.icon != nil {
		return e.icon
	}
	switch e.kind {
	case paletteExperiment:
		if e.exp != nil && (len(e.exp.DaySteps) > 0 || e.exp.IsDerivedStep) {
			return lucide.FlaskConical()
		}
		return lucide.FileText()
	case paletteAsset:
		switch e.assetKind {
		case vault.FileKindImage:
			return lucide.Image()
		case vault.FileKindData:
			return lucide.FileSpreadsheet()
		default:
			return lucide.FileText()
		}
	case paletteTemplate:
		return lucide.FileText()
	case paletteCage:
		return lucide.PawPrint()
	case palettePantry:
		return lucide.Package()
	case paletteExternalLookup:
		return lucide.Globe()
	case palettePluginItem:
		return lucide.Puzzle()
	default:
		return lucide.Terminal()
	}
}

func hostCommandIcon(cmd PaletteCommand) *ui.SVG {
	hay := strings.ToLower(cmd.ID + " " + cmd.Title)
	switch {
	case strings.Contains(hay, "krt") || strings.Contains(hay, "材料表"):
		return lucide.Table()
	case strings.Contains(hay, "import") || strings.Contains(hay, "导入"):
		return lucide.FileInput()
	case strings.Contains(hay, "pdf") || strings.Contains(hay, "导出"):
		return lucide.Download()
	case strings.Contains(hay, "new") || strings.Contains(hay, "新建"):
		return lucide.FilePlus()
	case strings.Contains(hay, "search") || strings.Contains(hay, "搜"):
		return lucide.Search()
	case strings.Contains(hay, "timer") || strings.Contains(hay, "计时"):
		return lucide.Timer()
	case strings.Contains(hay, "plate") || strings.Contains(hay, "孔板"):
		return lucide.Grid2x2()
	case strings.Contains(hay, "calc") || strings.Contains(hay, "配液"):
		return lucide.Calculator()
	case strings.Contains(hay, "split") || strings.Contains(hay, "分屏"):
		return lucide.Columns2()
	case strings.Contains(hay, "cal") || strings.Contains(hay, "日程"):
		return lucide.Calendar()
	case strings.Contains(hay, "set") || strings.Contains(hay, "设置"):
		return lucide.Settings()
	default:
		return lucide.Terminal()
	}
}

func (s *Shell) executePaletteEntry(entry paletteEntry, split bool) {
	switch entry.kind {
	case paletteExperiment:
		s.PaletteOpen = false
		if entry.exp != nil {
			if split {
				s.openExperimentInSplit(*entry.exp)
			} else {
				s.openExperiment(*entry.exp)
			}
		}
	case paletteAsset:
		s.PaletteOpen = false
		if entry.assetPath != "" {
			s.SelectedTreePath = entry.assetPath
			if entry.assetKind == vault.FileKindImage {
				if s.OnOpenImageFile != nil {
					s.OnOpenImageFile(entry.assetPath)
				} else if entry.assetAbsPath != "" {
					_ = s.OpenNousMediaLightbox(entry.assetAbsPath)
				} else {
					s.OpenFileInPane(s.ActivePaneID, entry.assetPath, entry.title, s.DefaultFileOpenMode(), false)
				}
			} else if split {
				s.SplitPaneWithTab(s.ActivePaneID, WorkspaceTab{
					Kind:     TabFile,
					Title:    entry.title,
					FilePath: entry.assetPath,
					Mode:     s.DefaultFileOpenMode(),
				}, "right")
			} else {
				s.OpenFileInPane(s.ActivePaneID, entry.assetPath, entry.title, s.DefaultFileOpenMode(), false)
			}
		}
	case paletteTemplate:
		s.PaletteOpen = false
		if s.OnInsertTemplate != nil && entry.tplPath != "" {
			s.OnInsertTemplate(entry.tplPath)
		}
	case paletteCage:
		s.PaletteOpen = false
		if s.OnOpenVivariumCage != nil && entry.cageID != "" {
			s.OnOpenVivariumCage(entry.cageID)
			s.Invalidate()
			return
		}
		s.OpenWorkbench("pantry", "vivarium")
	case palettePantry:
		s.PaletteOpen = false
		if s.OnLocatePantry != nil && entry.pantryID != "" {
			s.OnLocatePantry(entry.pantryID)
			s.Invalidate()
			return
		}
		s.OpenPantryTab()
	case paletteAction:
		s.PaletteOpen = false
		if entry.runAct != nil {
			entry.runAct()
		}
	case paletteExternalLookup:
		s.triggerExternalReagentLookup(entry.lookupQ)
		return
	case palettePluginItem:
		if !entry.keepOpen {
			s.PaletteOpen = false
		}
		if entry.runActSplit != nil {
			entry.runActSplit(split)
		} else if entry.runAct != nil {
			entry.runAct()
		}
	}
	s.Invalidate()
}

type paletteQueryTerm = SearchTerm

func buildPaletteQueryTerms(rawQ string) []paletteQueryTerm {
	return ParseSearchQuery(rawQ).Terms
}

func paletteEntryExt(e *paletteEntry) string {
	if e == nil {
		return ""
	}
	if strings.TrimSpace(e.assetPath) != "" {
		return strings.ToLower(strings.TrimPrefix(filepath.Ext(e.assetPath), "."))
	}
	if e.exp != nil && strings.TrimSpace(e.exp.FilePath) != "" {
		return strings.ToLower(strings.TrimPrefix(filepath.Ext(e.exp.FilePath), "."))
	}
	if strings.TrimSpace(e.tplPath) != "" {
		return strings.ToLower(strings.TrimPrefix(filepath.Ext(e.tplPath), "."))
	}
	return ""
}

func paletteMatchTermOnEntry(e *paletteEntry, t paletteQueryTerm) (int, int, bool) {
	if t.Kind == SearchTermExt {
		if paletteEntryExt(e) == t.Value {
			return FuzzyTierExact, 0, true
		}
		return 0, 0, false
	}
	// Single-cycle Bloom bitmask reject across title + keywords + subtitle + steps + body (literal + pinyin).
	if t.Mask != 0 && (e.pyMask&t.Mask) != t.Mask {
		return 0, 0, false
	}

	best := -1 << 30
	bestPos := 0
	matched := false

	if sc, pos, ok := fuzzyMatchSingleTerm(e.ftTitle, t); ok {
		sc += 3000
		if !matched || sc > best {
			best, bestPos, matched = sc, pos, true
		}
	}
	if e.ftKWPinyin != nil {
		if sc, ok := matchLiteralOnlyTerm(e.ftKW, t); ok {
			sc += 1200
			if !matched || sc > best {
				best, matched = sc, true
			}
		}
		if sc, ok := FuzzyMatchTermPrepared(e.ftKWPinyin, t); ok {
			sc += 1200
			if !matched || sc > best {
				best, matched = sc, true
			}
		}
	} else if sc, ok := FuzzyMatchTermPrepared(e.ftKW, t); ok {
		sc += 1200
		if !matched || sc > best {
			best, matched = sc, true
		}
	}
	if sc, ok := FuzzyMatchTermPrepared(e.ftSub, t); ok {
		if !matched || sc > best {
			best, matched = sc, true
		}
	}
	for _, st := range e.ftSteps {
		if sc, ok := FuzzyMatchTermPrepared(st, t); ok && sc >= FuzzyTierPinyinInitials {
			sc += 200
			if !matched || sc > best {
				best, matched = sc, true
			}
		}
	}
	for _, bt := range e.ftBody {
		if sc, ok := FuzzyMatchTermPrepared(bt, t); ok && sc >= FuzzyTierPinyinInitials {
			sc -= 2000
			if !matched || sc > best {
				best, matched = sc, true
			}
		}
	}
	return best, bestPos, matched
}

func paletteScoreEntry(e *paletteEntry, terms []paletteQueryTerm) (int, bool) {
	if len(terms) == 0 {
		return 0, true
	}
	if e.ftTitle == nil {
		preparePaletteEntry(e)
	}
	total := 0
	prevPos := -1
	for _, t := range terms {
		sc, pos, ok := paletteMatchTermOnEntry(e, t)
		if t.Negated {
			if ok {
				return 0, false
			}
			continue
		}
		if !ok {
			return 0, false
		}
		total += sc
		if prevPos >= 0 && pos >= prevPos {
			total += 100
		}
		prevPos = pos
	}
	return total, true
}

type scoredPaletteEntry struct {
	idx   int
	score int
}

func filterAndRankPaletteEntries(items []paletteEntry, terms []paletteQueryTerm) []paletteEntry {
	if len(terms) == 0 {
		return items
	}
	var stackBuf [32]scoredPaletteEntry
	matched := stackBuf[:0]
	for i := range items {
		if sc, ok := paletteScoreEntry(&items[i], terms); ok {
			matched = append(matched, scoredPaletteEntry{idx: i, score: sc})
		}
	}
	if len(matched) == 0 {
		return nil
	}
	if len(matched) > 1 {
		slices.SortStableFunc(matched, func(a, b scoredPaletteEntry) int {
			return cmp.Compare(b.score, a.score)
		})
	}
	out := make([]paletteEntry, len(matched))
	for i, m := range matched {
		out[i] = items[m.idx]
	}
	return out
}

type paletteBaseCacheKey struct {
	mode             string
	dataRevision     uint64
	pluginRev        uint64
	expCount         int
	fileCount        int
	pantryCount      int
	cageCount        int
	cmdCount         int
	templateFolder   string
	firstExpKey      string
	lastExpKey       string
	firstFileRel     string
	lastFileRel      string
	firstCmdID       string
	lastCmdID        string
	extOffline       bool
	extHasLookup     bool
	extHasClassify   bool
	extLoading       bool
	extQuery         string
	isFileTab        bool
	hasKRT           bool
	hasLANSync       bool
	hasNewReagent    bool
	hasUnifiedImport bool
	hasImport        bool
	hasGallery       bool
	themeSource      string
	themePreset      string
}

type paletteBaseCache struct {
	key         paletteBaseCacheKey
	tpls        []paletteEntry
	exps        []paletteEntry
	assets      []paletteEntry
	cages       []paletteEntry
	pantry      []paletteEntry
	actions     []paletteEntry
	subActions  []paletteEntry
	exportItems []paletteEntry
	themeItems  []paletteEntry
	lastQuery   string
	lastValid   bool
	lastEntries []paletteEntry
	lastRows    []paletteListRow
}

const maxPaletteShellCaches = 8

type paletteShellCacheSlot struct {
	sh    *Shell
	cache paletteBaseCache
}

type paletteExcerptCacheEntry struct {
	modUnix int64
	size    int64
	steps   []string
	body    []string
}

var (
	paletteCacheMu     sync.Mutex
	paletteCacheSlots  []paletteShellCacheSlot
	paletteExcerptMu   sync.Mutex
	paletteExcerptMap  = map[string]paletteExcerptCacheEntry{}
)

// formatAnimalSpeciesLabel translates internal animal species enums (e.g. "mouse_nude",
// "mouse_c57", "rat_sd") into clean Chinese scientific labels so raw internal identifiers
// never appear in Quick Switcher or UI surfaces.
func formatAnimalSpeciesLabel(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	low := strings.ToLower(trimmed)
	if sp, ok := labsticker.LookupAnimal(labsticker.AnimalSpeciesID(low)); ok && strings.TrimSpace(sp.Title) != "" {
		return sp.Title
	}
	switch low {
	case "mouse_nude", "nude_mouse", "balbc_nu", "balb_c_nu":
		return "免疫缺陷裸鼠"
	case "mouse_c57", "c57", "c57bl6", "c57bl_6", "c57bl6j", "mouse_black":
		return "C57BL/6 小鼠"
	case "mouse_balbc", "balbc", "balb_c":
		return "BALB/c 小鼠"
	case "mouse_icr", "icr":
		return "ICR 小鼠"
	case "mouse_km", "km":
		return "KM 小鼠"
	case "mouse_nod_scid", "nod_scid", "ncg", "nsg":
		return "免疫缺陷小鼠"
	case "mouse", "mice", "mouse_white":
		return "实验小鼠"
	case "rat_sd", "sd_rat":
		return "SD 大鼠"
	case "rat_wistar", "wistar_rat":
		return "Wistar 大鼠"
	case "rat_shr":
		return "SHR 大鼠"
	case "rat", "rats":
		return "实验大鼠"
	case "rabbit", "new_zealand_rabbit":
		return "实验兔"
	case "beagle", "dog":
		return "实验犬（比格犬）"
	case "guinea_pig", "guineapig":
		return "豚鼠"
	case "zebrafish", "danio_rerio":
		return "斑马鱼"
	case "hamster", "syrian_hamster":
		return "仓鼠"
	case "pig", "minipig", "mini_pig":
		return "小型猪"
	case "monkey", "macaque", "cynomolgus":
		return "实验猴"
	}
	for _, r := range trimmed {
		if r > 0x7f {
			return trimmed
		}
	}
	if strings.Contains(low, "_") {
		switch {
		case strings.HasPrefix(low, "mouse_"):
			return "实验小鼠"
		case strings.HasPrefix(low, "rat_"):
			return "实验大鼠"
		case strings.HasPrefix(low, "rabbit_"):
			return "实验兔"
		}
	}
	return trimmed
}

func extractStepTagTitle(line string) string {
	idx := strings.Index(line, "<step")
	if idx < 0 {
		return ""
	}
	rest := line[idx:]
	tIdx := strings.Index(rest, "title=")
	if tIdx < 0 {
		return ""
	}
	after := rest[tIdx+len("title="):]
	if len(after) < 2 {
		return ""
	}
	quote := after[0]
	if quote != '"' && quote != '\'' {
		return ""
	}
	end := strings.IndexByte(after[1:], quote)
	if end <= 0 {
		return ""
	}
	return strings.TrimSpace(after[1 : 1+end])
}

func stripMarkdownAndTagsLine(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	inTag := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == '<' {
			inTag = true
			b.WriteByte(' ')
			continue
		}
		if ch == '>' {
			inTag = false
			b.WriteByte(' ')
			continue
		}
		if inTag {
			continue
		}
		switch ch {
		case '#', '*', '`', '|', '[', ']', '~':
			b.WriteByte(' ')
		default:
			b.WriteByte(ch)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func cachedPaletteDocChunks(absPath string, modTime time.Time, size int64) ([]string, []string) {
	if strings.TrimSpace(absPath) == "" {
		return nil, nil
	}
	modUnix := modTime.UnixNano()
	if modUnix == 0 && size == 0 {
		if info, err := os.Stat(absPath); err == nil && !info.IsDir() {
			modUnix = info.ModTime().UnixNano()
			size = info.Size()
		} else {
			return nil, nil
		}
	}
	paletteExcerptMu.Lock()
	if ent, ok := paletteExcerptMap[absPath]; ok && ent.modUnix == modUnix && ent.size == size {
		paletteExcerptMu.Unlock()
		return ent.steps, ent.body
	}
	paletteExcerptMu.Unlock()

	f, err := os.Open(absPath)
	if err != nil {
		return nil, nil
	}
	raw, readErr := io.ReadAll(io.LimitReader(f, 16*1024))
	_ = f.Close()
	if readErr != nil || len(raw) == 0 {
		return nil, nil
	}

	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	startLine := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				startLine = i + 1
				break
			}
		}
	}

	var steps []string
	var body []string
	seenStep := map[string]bool{}
	var curBody strings.Builder
	curRunes := 0
	flushBody := func() {
		if curBody.Len() == 0 || len(body) >= 16 {
			curBody.Reset()
			curRunes = 0
			return
		}
		chunk := strings.TrimSpace(curBody.String())
		if chunk != "" {
			body = append(body, chunk)
		}
		curBody.Reset()
		curRunes = 0
	}

	inFence := false
	for _, rawLine := range lines[startLine:] {
		trimmed := strings.TrimSpace(rawLine)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence || trimmed == "" {
			continue
		}
		if stTitle := extractStepTagTitle(trimmed); stTitle != "" && !seenStep[stTitle] && len(steps) < 24 {
			seenStep[stTitle] = true
			steps = append(steps, stTitle)
		}
		if strings.HasPrefix(trimmed, "#") {
			h := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			h = stripMarkdownAndTagsLine(h)
			if h != "" && !seenStep[h] && len(steps) < 24 {
				seenStep[h] = true
				steps = append(steps, h)
			}
			continue
		}
		cleaned := stripMarkdownAndTagsLine(trimmed)
		if cleaned == "" {
			continue
		}
		rc := len([]rune(cleaned))
		if curRunes > 0 && curRunes+1+rc > 96 {
			flushBody()
		}
		if len(body) >= 16 {
			continue
		}
		if curRunes > 0 {
			curBody.WriteByte(' ')
			curRunes++
		}
		if rc > 96 {
			runes := []rune(cleaned)
			curBody.WriteString(string(runes[:96]))
			curRunes += 96
			flushBody()
		} else {
			curBody.WriteString(cleaned)
			curRunes += rc
		}
	}
	flushBody()

	paletteExcerptMu.Lock()
	if len(paletteExcerptMap) >= 256 {
		paletteExcerptMap = map[string]paletteExcerptCacheEntry{}
	}
	paletteExcerptMap[absPath] = paletteExcerptCacheEntry{
		modUnix: modUnix,
		size:    size,
		steps:   steps,
		body:    body,
	}
	paletteExcerptMu.Unlock()
	return steps, body
}

func (s *Shell) paletteCacheKey() paletteBaseCacheKey {
	expCount := len(s.Experiments)
	var firstExpKey, lastExpKey string
	if expCount > 0 {
		firstExpKey = s.Experiments[0].ID + "\x00" + s.Experiments[0].Title
		lastExpKey = s.Experiments[expCount-1].ID + "\x00" + s.Experiments[expCount-1].Title
	}
	fileCount := len(s.VaultFiles)
	var firstFileRel, lastFileRel string
	if fileCount > 0 {
		firstFileRel = s.VaultFiles[0].RelPath
		lastFileRel = s.VaultFiles[fileCount-1].RelPath
	}
	cmdCount := len(s.PaletteCommands)
	var firstCmdID, lastCmdID string
	if cmdCount > 0 {
		firstCmdID = s.PaletteCommands[0].ID
		lastCmdID = s.PaletteCommands[cmdCount-1].ID
	}
	var pluginRev uint64
	if s.PluginRegistry != nil {
		pluginRev = s.PluginRegistry.Revision()
	}
	return paletteBaseCacheKey{
		mode:             s.PaletteMode,
		dataRevision:     s.DataRevision,
		pluginRev:        pluginRev,
		expCount:         expCount,
		fileCount:        fileCount,
		pantryCount:      len(s.PantryItems),
		cageCount:        len(s.PaletteCages),
		cmdCount:         cmdCount,
		templateFolder:   s.effectiveTemplateFolder(),
		firstExpKey:      firstExpKey,
		lastExpKey:       lastExpKey,
		firstFileRel:     firstFileRel,
		lastFileRel:      lastFileRel,
		firstCmdID:       firstCmdID,
		lastCmdID:        lastCmdID,
		extOffline:       s.ExternalLookupOffline,
		extHasLookup:     s.OnLookupExternalReagent != nil,
		extHasClassify:   s.OnClassifyReagentQuery != nil,
		extLoading:       s.extLookupLoading,
		extQuery:         s.extLookupQuery,
		isFileTab:        s.isActiveTabFile(),
		hasKRT:           s.OnOpenKRTModal != nil,
		hasLANSync:       s.OnQuickLANSync != nil,
		hasNewReagent:    s.OnQuickNewReagent != nil,
		hasUnifiedImport: s.OnUnifiedImport != nil,
		hasImport:        s.OnImport != nil,
		hasGallery:       s.OnOpenLabGallery != nil,
		themeSource:      s.ThemeSource,
		themePreset:      s.ThemePreset,
	}
}

func (s *Shell) buildPaletteEntries() []paletteEntry {
	entries, _ := s.buildPaletteEntriesAndRows()
	return entries
}

func (s *Shell) buildPaletteEntriesAndRows() ([]paletteEntry, []paletteListRow) {
	rawQ := strings.TrimSpace(s.PaletteQuery)
	key := s.paletteCacheKey()

	paletteCacheMu.Lock()
	slotIdx := -1
	for i := range paletteCacheSlots {
		if paletteCacheSlots[i].sh == s {
			slotIdx = i
			break
		}
	}
	if slotIdx >= 0 {
		cached := &paletteCacheSlots[slotIdx].cache
		if cached.key == key && cached.lastValid && cached.lastQuery == rawQ {
			entries, rows := cached.lastEntries, cached.lastRows
			paletteCacheMu.Unlock()
			return entries, rows
		}
	}
	var base paletteBaseCache
	baseHit := false
	if slotIdx >= 0 && paletteCacheSlots[slotIdx].cache.key == key {
		base = paletteCacheSlots[slotIdx].cache
		baseHit = true
	}
	paletteCacheMu.Unlock()

	if !baseHit {
		base = paletteBaseCache{key: key}
		if s.PaletteMode == "templates" {
			var tpls []paletteEntry
			for _, f := range s.VaultFiles {
				if !f.IsTemplate || f.IsAsset {
					continue
				}
				title := strings.TrimSpace(f.Title)
				if title == "" {
					title = f.Name
				}
				kw := strings.TrimSpace(strings.Join([]string{f.Name, f.RelPath, f.Folder}, " "))
				tpls = append(tpls, paletteEntry{
					kind:     paletteTemplate,
					key:      "tpl-" + f.RelPath,
					title:    title,
					subtitle: f.RelPath,
					keywords: kw,
					icon:     lucide.FileText(),
					tplPath:  f.RelPath,
				})
			}
			preparePaletteEntries(tpls)
			base.tpls = tpls
		} else {
			includeExps := s.PaletteMode == "" || s.PaletteMode == "files"
			includeCages := s.PaletteMode == "" || s.PaletteMode == "vivarium"
			includePantry := s.PaletteMode == "" || s.PaletteMode == "pantry"
			includeCommands := s.PaletteMode == "commands"
			includeExport := s.PaletteMode == "export"
			includeTheme := s.PaletteMode == "theme"
			if includeExps {
				vfByRel := make(map[string]vault.FileEntry, len(s.VaultFiles))
				for _, vf := range s.VaultFiles {
					if norm := normalizeTabRelPath(vf.RelPath); norm != "" {
						vfByRel[norm] = vf
					}
				}
				// 1. Experiments (disambiguate duplicate titles in the same folder with filename)
				resolved := s.resolvedExperiments()
				dupCount := make(map[string]int, len(resolved))
				for _, exp := range resolved {
					dupKey := strings.ToLower(strings.TrimSpace(exp.Folder)) + "\x00" + strings.ToLower(strings.TrimSpace(exp.Title))
					dupCount[dupKey]++
				}
				var exps []paletteEntry
				for _, exp := range resolved {
					exp := exp
					sub := fmt.Sprintf("%s · %s", firstNonEmptyStr(exp.Date, s.resolvedToday().Format("2006-01-02")), StageLabel(exp.Stage))
					if exp.Summary != "" {
						sub += " · " + exp.Summary
					}
					fileName := strings.TrimSpace(exp.FileName)
					if fileName == "" && exp.FilePath != "" {
						norm := strings.ReplaceAll(exp.FilePath, "\\", "/")
						if idx := strings.LastIndexByte(norm, '/'); idx >= 0 {
							fileName = norm[idx+1:]
						} else {
							fileName = norm
						}
					}
					dupKey := strings.ToLower(strings.TrimSpace(exp.Folder)) + "\x00" + strings.ToLower(strings.TrimSpace(exp.Title))
					if dupCount[dupKey] > 1 && fileName != "" {
						sub += " · " + fileName
					}
					kwParts := []string{fileName, exp.FilePath, exp.Folder}
					var stepTexts []string
					seenStep := map[string]bool{}
					addStep := func(v string) {
						v = strings.TrimSpace(v)
						if v != "" && !seenStep[v] {
							seenStep[v] = true
							stepTexts = append(stepTexts, v)
						}
					}
					addStep(exp.StepTitle)
					for _, ds := range exp.DaySteps {
						addStep(ds.Title)
					}
					var bodyTexts []string
					normRel := normalizeTabRelPath(exp.FilePath)
					var absPath string
					var modTime time.Time
					var fileSize int64
					if vf, ok := vfByRel[normRel]; ok {
						if len(vf.Tags) > 0 {
							kwParts = append(kwParts, vf.Tags...)
						}
						absPath = vf.AbsPath
						modTime = vf.ModTime
						fileSize = vf.Size
					} else if normRel != "" && strings.TrimSpace(s.VaultPathInput) != "" {
						absPath = filepath.Join(strings.TrimSpace(s.VaultPathInput), filepath.FromSlash(normRel))
					}
					if absPath != "" {
						diskSteps, diskBody := cachedPaletteDocChunks(absPath, modTime, fileSize)
						for _, ds := range diskSteps {
							addStep(ds)
						}
						bodyTexts = diskBody
					}
					kw := strings.TrimSpace(strings.Join(kwParts, " "))
					exps = append(exps, paletteEntry{
						kind:      paletteExperiment,
						key:       "exp-" + exp.ID,
						title:     exp.Title,
						subtitle:  sub,
						keywords:  kw,
						icon:      s.noteIconForExperiment(exp),
						exp:       &exp,
						stepTexts: stepTexts,
						bodyTexts: bodyTexts,
					})
				}
				preparePaletteEntries(exps)
				base.exps = exps

				// 1b. Project data/ & media assets (.csv, .tsv, .png, .jpg, .pdf, etc.)
				var assets []paletteEntry
				seenAsset := map[string]bool{}
				addAsset := func(relPath, absPath, name, folder, fileKind string) {
					norm := normalizeTabRelPath(relPath)
					if norm == "" || seenAsset[norm] {
						return
					}
					seenAsset[norm] = true
					baseName := strings.TrimSpace(name)
					if baseName == "" {
						baseName = filepath.Base(norm)
					}
					dir := strings.TrimSpace(folder)
					if dir == "" {
						d := filepath.Dir(norm)
						if d != "." && d != "/" {
							dir = filepath.ToSlash(d)
						}
					}
					kind := strings.TrimSpace(fileKind)
					if kind == "" {
						kind = vault.ClassifyFileKind(norm)
					}
					ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(norm), "."))
					spacedName := strings.ReplaceAll(strings.ReplaceAll(baseName, "_", " "), "-", " ")
					sub := dir
					if sub == "" {
						sub = norm
					}
					kw := strings.TrimSpace(strings.Join([]string{baseName, spacedName, norm, dir, ext}, " "))
					assets = append(assets, paletteEntry{
						kind:         paletteAsset,
						key:          "asset-" + norm,
						title:        baseName,
						subtitle:     sub,
						keywords:     kw,
						icon:         s.iconForFilePath(norm),
						assetPath:    norm,
						assetAbsPath: absPath,
						assetKind:    kind,
					})
				}
				for _, vf := range s.VaultFiles {
					if vf.IsAsset || !vault.IsNoteFileName(vf.RelPath) {
						addAsset(vf.RelPath, vf.AbsPath, vf.Name, vf.Folder, vf.FileKind)
					}
				}
				if s.VaultTree != nil {
					var walkAssets func(n *vault.TreeNode)
					walkAssets = func(n *vault.TreeNode) {
						if n == nil {
							return
						}
						if !n.IsDir && n.RelPath != "" && ((n.Entry != nil && n.Entry.IsAsset) || !vault.IsNoteFileName(n.RelPath)) {
							folder := ""
							kind := ""
							if n.Entry != nil {
								folder = n.Entry.Folder
								kind = n.Entry.FileKind
							}
							addAsset(n.RelPath, n.AbsPath, n.Name, folder, kind)
						}
						for _, ch := range n.Children {
							walkAssets(ch)
						}
					}
					walkAssets(s.VaultTree)
				}
				preparePaletteEntries(assets)
				base.assets = assets
			}
			if includeCages {
				// 2b. Vivarium cages (index Code, Strain, Species, Project/IACUC, Location)
				var cages []paletteEntry
				for _, cg := range s.PaletteCages {
					title := strings.TrimSpace(cg.Code)
					if st := strings.TrimSpace(cg.Strain); st != "" {
						if title != "" {
							title += " · " + st
						} else {
							title = st
						}
					}
					if title == "" {
						title = cg.ID
					}
					spLabel := formatAnimalSpeciesLabel(cg.Species)
					var subParts []string
					if spLabel != "" {
						subParts = append(subParts, spLabel)
					}
					if cg.Count > 0 {
						unit := "只"
						if strings.EqualFold(strings.TrimSpace(cg.Species), string(labsticker.AnimalZebrafish)) {
							unit = "尾"
						}
						subParts = append(subParts, fmt.Sprintf("%d %s", cg.Count, unit))
					}
					if loc := strings.TrimSpace(cg.Location); loc != "" {
						subParts = append(subParts, loc)
					}
					if proj := strings.TrimSpace(cg.Project); proj != "" {
						subParts = append(subParts, proj)
					}
					kw := strings.TrimSpace(strings.Join([]string{cg.ID, cg.Code, cg.Strain, spLabel, cg.Species, cg.Project, cg.Location}, " "))
					cages = append(cages, paletteEntry{
						kind:     paletteCage,
						key:      "cage-" + cg.ID,
						title:    title,
						subtitle: strings.Join(subParts, " · "),
						keywords: kw,
						icon:     lucide.PawPrint(),
						cageID:   cg.ID,
					})
				}
				preparePaletteEntries(cages)
				base.cages = cages
			}
			if includePantry {
				// 3. Pantry reagents & biosamples (index Location, LotNumber, CatalogNumber)
				var pantry []paletteEntry
				for _, p := range s.PantryItems {
					stLabel, _ := pantryQuickStatusBadge(p.Status)
					sub := fmt.Sprintf("%s · %s", p.Location, stLabel)
					if p.ExpiresOn != "" {
						sub += " · 效期 " + p.ExpiresOn
					}
					if p.LotNumber != "" {
						sub += " · " + p.LotNumber
					}
					if p.CatalogNumber != "" {
						sub += " · " + p.CatalogNumber
					}
					kw := strings.TrimSpace(strings.Join([]string{p.LotNumber, p.CatalogNumber, p.Location, p.Name}, " "))
					pantry = append(pantry, paletteEntry{
						kind:     palettePantry,
						key:      "pan-" + p.ID,
						title:    p.Name,
						subtitle: sub,
						keywords: kw,
						pantryID: p.ID,
					})
				}
				preparePaletteEntries(pantry)
				base.pantry = pantry
			}
			if includeCommands {
				acts, subActs := s.buildPaletteActionsWithSearchExtras()
				preparePaletteEntries(acts)
				preparePaletteEntries(subActs)
				base.actions = acts
				base.subActions = subActs
			}
			if includeExport {
				expItems := s.buildPaletteExportItems()
				preparePaletteEntries(expItems)
				base.exportItems = expItems
			}
			if includeTheme {
				thItems := s.buildPaletteThemeItems()
				preparePaletteEntries(thItems)
				base.themeItems = thItems
			}
		}
	}

	terms := buildPaletteQueryTerms(rawQ)
	var out []paletteEntry
	switch s.PaletteMode {
	case "templates":
		out = filterAndRankPaletteEntries(base.tpls, terms)
	case "export":
		out = filterAndRankPaletteEntries(base.exportItems, terms)
	case "theme":
		out = filterAndRankPaletteEntries(base.themeItems, terms)
	case "commands":
		if len(terms) == 0 {
			out = base.actions
		} else {
			combined := make([]paletteEntry, 0, len(base.actions)+len(base.subActions))
			combined = append(combined, base.actions...)
			combined = append(combined, base.subActions...)
			out = filterAndRankPaletteEntries(combined, terms)
		}
	case "files":
		out = append(out, filterAndRankPaletteEntries(base.exps, terms)...)
		out = append(out, filterAndRankPaletteEntries(base.assets, terms)...)
	case "pantry":
		pantryHits := filterAndRankPaletteEntries(base.pantry, terms)
		out = append(out, pantryHits...)
		if s.shouldShowExternalLookupRow(rawQ, len(pantryHits)) {
			out = append(out, paletteEntry{
				kind:    paletteExternalLookup,
				key:     "ext-lookup-" + rawQ,
				title:   fmt.Sprintf("↵ 联网检索试剂档案：“%s”", rawQ),
				icon:    lucide.Globe(),
				lookupQ: rawQ,
			})
		}
	case "vivarium":
		out = append(out, filterAndRankPaletteEntries(base.cages, terms)...)
	case "": // Ctrl+O 全部：实验文件/试剂/动物房优先，插件文献分区严格后置且受 AllModeLimit 限流
		out = append(out, filterAndRankPaletteEntries(base.exps, terms)...)
		out = append(out, filterAndRankPaletteEntries(base.assets, terms)...)
		out = append(out, filterAndRankPaletteEntries(base.cages, terms)...)
		pantryHits := filterAndRankPaletteEntries(base.pantry, terms)
		out = append(out, pantryHits...)
		if s.shouldShowExternalLookupRow(rawQ, len(pantryHits)) {
			out = append(out, paletteEntry{
				kind:    paletteExternalLookup,
				key:     "ext-lookup-" + rawQ,
				title:   fmt.Sprintf("↵ 联网检索试剂档案：“%s”", rawQ),
				icon:    lucide.Globe(),
				lookupQ: rawQ,
			})
		}
		if plugHits := s.buildPluginPaletteEntries("", rawQ); len(plugHits) > 0 {
			out = append(out, plugHits...)
		}
	default: // Enabled plugin search tab (e.g. "papers")
		if plugHits := s.buildPluginPaletteEntries(s.PaletteMode, rawQ); len(plugHits) > 0 {
			out = append(out, plugHits...)
		}
	}
	rows := buildPaletteListRows(out)

	base.lastQuery = rawQ
	base.lastValid = true
	base.lastEntries = out
	base.lastRows = rows

	paletteCacheMu.Lock()
	found := false
	for i := range paletteCacheSlots {
		if paletteCacheSlots[i].sh == s {
			paletteCacheSlots[i].cache = base
			found = true
			break
		}
	}
	if !found {
		if len(paletteCacheSlots) >= maxPaletteShellCaches {
			copy(paletteCacheSlots, paletteCacheSlots[1:])
			paletteCacheSlots[len(paletteCacheSlots)-1] = paletteShellCacheSlot{sh: s, cache: base}
		} else {
			paletteCacheSlots = append(paletteCacheSlots, paletteShellCacheSlot{sh: s, cache: base})
		}
	}
	paletteCacheMu.Unlock()
	return out, rows
}

func (s *Shell) isActiveTabFile() bool {
	tab := s.ActiveTab()
	return tab != nil && tab.Kind == TabFile
}

func effectivePaletteCommandGroup(cmd PaletteCommand) string {
	switch strings.ToLower(strings.TrimSpace(cmd.Group)) {
	case "export":
		return "export"
	case "import":
		return "import"
	}
	lowID := strings.ToLower(strings.TrimSpace(cmd.ID))
	if strings.HasPrefix(lowID, "export-") {
		return "export"
	}
	if strings.HasPrefix(lowID, "import-") {
		return "import"
	}
	return ""
}

func (s *Shell) applyQuickTheme(source, preset string) {
	if source != "" {
		s.ThemeSource = source
		switch source {
		case "light":
			s.setNativeThemeSourceSafe(mygo.ThemeLight)
		case "dark":
			s.setNativeThemeSourceSafe(mygo.ThemeDark)
		default:
			s.setNativeThemeSourceSafe(mygo.ThemeSystem)
		}
	}
	if preset != "" {
		if preset != theme.PresetDarkroom {
			s.rememberLightPreset(preset)
		}
		s.ThemePreset = preset
	}
	if s.ThemeSource == "light" && s.ThemePreset == theme.PresetDarkroom {
		s.ThemePreset = s.fallbackLightPreset()
	}
	s.cachedTheme = nil
	s.cachedThemeKey = ""
	if c := currentUIContext(); c != nil {
		if (s.ThemeSource == "" || s.ThemeSource == "system") && s.ThemePreset == theme.PresetDarkroom {
			c.SetThemes(
				theme.PaletteFor(s.fallbackLightPreset(), false, s.LiquidGlass),
				theme.PaletteFor(theme.PresetDarkroom, true, s.LiquidGlass),
			)
			if !peekTheme(c).Dark {
				s.ThemePreset = s.fallbackLightPreset()
			}
		}
		if (s.ThemeSource == "" || s.ThemeSource == "system") && s.ThemePreset != theme.PresetDarkroom {
			theme.SetActiveLook(s.ThemePreset, s.LiquidGlass)
			tokens.ApplyThemes(c)
			s.SyncThemeLook()
		} else {
			tok := s.SyncThemeLook()
			wantDark := tok.Dark
			switch s.ThemeSource {
			case "light":
				wantDark = false
			case "dark":
				wantDark = true
			}
			if s.ThemePreset == theme.PresetDarkroom && s.ThemeSource != "light" {
				wantDark = true
			}
			c.SetTheme(theme.PaletteFor(s.ThemePreset, wantDark, s.LiquidGlass))
		}
	} else {
		s.SyncThemeLook()
	}
	s.notifySettingsChanged()
	s.Invalidate()
}

func (s *Shell) buildPaletteExportItems() []paletteEntry {
	isFile := s.isActiveTabFile()
	var items []paletteEntry
	for _, cmd := range s.PaletteCommands {
		cmd := cmd
		if effectivePaletteCommandGroup(cmd) != "export" {
			continue
		}
		if cmd.OnlyInFileTab && !isFile {
			continue
		}
		items = append(items, paletteEntry{
			kind:     paletteAction,
			key:      "host-" + cmd.ID,
			title:    cmd.Title,
			subtitle: cmd.Subtitle,
			keywords: "export 导出 " + cmd.ID,
			shortcut: cmd.Shortcut,
			icon:     hostCommandIcon(cmd),
			runAct:   cmd.OnRun,
		})
	}
	items = append(items, paletteEntry{
		kind:     paletteAction,
		key:      "cmd-export-krt",
		title:    "论文材料表 (KRT 可编辑面板)",
		subtitle: "汇总试剂、抗体、模型与仪器，导出 Markdown / CSV / Word",
		keywords: "krt key resources table 论文材料表 导出 试剂表",
		icon:     lucide.Table(),
		runAct: func() {
			if s.OnOpenKRTModal != nil {
				s.OnOpenKRTModal()
				return
			}
			s.PushToast(kit.Toast{Tone: kit.ToastInfo, Message: "论文材料表面板暂未连接"})
		},
	})
	return items
}

func (s *Shell) buildPaletteThemeItems() []paletteEntry {
	return []paletteEntry{
		{
			kind:     paletteAction,
			key:      "cmd-theme-default-light",
			title:    "默认（浅色）",
			subtitle: "浅色白纸",
			keywords: "theme preset default light paper white 默认 浅色 白纸 主题 外观",
			icon:     lucide.Sun(),
			runAct:   func() { s.applyQuickTheme("light", theme.PresetPaper) },
		},
		{
			kind:     paletteAction,
			key:      "cmd-theme-warm",
			title:    "暖纸",
			subtitle: "米白暖纸",
			keywords: "theme preset warm paper 暖纸 米白 护眼 主题 外观",
			icon:     lucide.Palette(),
			runAct:   func() { s.applyQuickTheme("light", theme.PresetWarm) },
		},
		{
			kind:     paletteAction,
			key:      "cmd-theme-zinc",
			title:    "冷灰",
			subtitle: "浅冷灰",
			keywords: "theme preset zinc gray grey cool 冷灰 主题 外观",
			icon:     lucide.Palette(),
			runAct:   func() { s.applyQuickTheme("light", theme.PresetZinc) },
		},
		{
			kind:     paletteAction,
			key:      "cmd-theme-dark",
			title:    "深色",
			subtitle: "深色背景",
			keywords: "theme preset dark night 深色 夜间 暗色 主题 外观",
			icon:     lucide.Moon(),
			runAct:   func() { s.applyQuickTheme("dark", theme.PresetPaper) },
		},
		{
			kind:     paletteAction,
			key:      "cmd-theme-darkroom",
			title:    "纯黑",
			subtitle: "纯黑背景",
			keywords: "theme preset black darkroom 纯黑 深黑 夜间 主题 外观",
			icon:     lucide.Moon(),
			runAct:   func() { s.applyQuickTheme("dark", theme.PresetDarkroom) },
		},
	}
}

func (s *Shell) buildPaletteActions() []paletteEntry {
	actions, _ := s.buildPaletteActionsWithSearchExtras()
	return actions
}

func (s *Shell) buildPaletteActionsWithSearchExtras() ([]paletteEntry, []paletteEntry) {
	isFile := s.isActiveTabFile()
	hasUnifiedImport := s.OnUnifiedImport != nil
	var actions []paletteEntry
	var subActions []paletteEntry

	actions = append(actions,
		paletteEntry{
			kind: paletteAction, key: "cmd-new", title: "新建实验",
			subtitle: "创建并打开空白实验文档", shortcut: s.HotkeyDisplay("vault.new_exp"),
			icon:   lucide.FilePlus(),
			runAct: func() { s.triggerCreateForDate(s.ensureSelectedDate()) },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-insert-template", title: "插入模板…",
			subtitle: "从模板文件夹选择模板插入当前实验",
			icon:     lucide.FileCode(),
			runAct: func() {
				s.PaletteOpen = true
				s.PaletteMode = "templates"
				s.PaletteQuery = ""
				s.PaletteCursor = 0
			},
		},
	)

	if isFile {
		actions = append(actions, paletteEntry{
			kind: paletteAction, key: "cmd-toggle-mode", title: "切换编辑 / 实验操作模式",
			subtitle: "在编辑与实验记录模式之间切换", shortcut: s.HotkeyDisplay("doc.toggle_mode"),
			icon: lucide.FlaskConical(),
			runAct: func() {
				if t := s.ActiveTab(); t != nil && t.Kind == TabFile {
					if t.Mode == ModeEdit {
						s.SetActiveTabMode(ModeLab)
					} else {
						s.SetActiveTabMode(ModeEdit)
					}
				}
			},
		})
	}

	actions = append(actions, paletteEntry{
		kind: paletteAction, key: "cmd-export-menu", title: "导出…",
		subtitle: "PDF / Excel / Prism / 归档 / 论文材料表 (KRT)",
		keywords: "export 导出 pdf excel xlsx prism pzfx 归档 krt",
		icon:     lucide.Download(),
		runAct: func() {
			s.PaletteOpen = true
			s.PaletteMode = "export"
			s.PaletteQuery = ""
			s.PaletteCursor = 0
		},
	})

	if hasUnifiedImport || s.OnImport != nil {
		actions = append(actions, paletteEntry{
			kind: paletteAction, key: "cmd-import-unified", title: "导入文件…",
			subtitle: "按文件后缀自动识别 Prism / 项目包 / SOP 文档",
			keywords: "import 导入 pzfx asterbundle sop docx md txt",
			icon:     lucide.FileInput(),
			runAct: func() {
				if s.OnUnifiedImport != nil {
					s.OnUnifiedImport()
				} else if s.OnImport != nil {
					s.OnImport()
				}
			},
		})
	}

	if s.OnQuickLANSync != nil {
		actions = append(actions, paletteEntry{
			kind: paletteAction, key: "cmd-quick-lan-sync", title: "局域网同步 / 配对二维码",
			subtitle: "查看配对二维码或立即与局域网设备同步",
			keywords: "lan sync qr 局域网 同步 配对 二维码",
			icon:     lucide.RefreshCw(),
			runAct:   func() { s.OnQuickLANSync() },
		})
	}

	if s.OnQuickNewReagent != nil {
		actions = append(actions, paletteEntry{
			kind: paletteAction, key: "cmd-quick-new-reagent", title: "快速登记试剂",
			subtitle: "打开试剂录入弹窗并加入储藏室",
			keywords: "reagent pantry new 登记 试剂 新增 入库",
			icon:     lucide.Package(),
			runAct:   func() { s.OnQuickNewReagent() },
		})
	}

	actions = append(actions, paletteEntry{
		kind: paletteAction, key: "cmd-theme-menu", title: "切换外观主题…",
		subtitle: "默认 / 暖纸 / 冷灰 / 深色 / 纯黑",
		keywords: "theme appearance preset 主题 外观 配色 默认 暖纸 冷灰 深色 纯黑",
		icon:     lucide.Palette(),
		runAct: func() {
			s.PaletteOpen = true
			s.PaletteMode = "theme"
			s.PaletteQuery = ""
			s.PaletteCursor = 0
		},
	})

	// Host-registered commands: filter by OnlyInFileTab, route export/import groups cleanly,
	// and defer visual feedback/dev inspector toggles to the bottom.
	var secondaryHostActions []paletteEntry
	for _, cmd := range s.PaletteCommands {
		cmd := cmd
		if cmd.OnlyInFileTab && !isFile {
			continue
		}
		grp := effectivePaletteCommandGroup(cmd)
		if grp == "export" {
			// Surfaced inside 导出… sub-view and directly searchable from top-level commands.
			continue
		}
		entry := paletteEntry{
			kind:     paletteAction,
			key:      "host-" + cmd.ID,
			title:    cmd.Title,
			subtitle: cmd.Subtitle,
			shortcut: cmd.Shortcut,
			icon:     hostCommandIcon(cmd),
			runAct:   cmd.OnRun,
		}
		if grp == "import" && hasUnifiedImport {
			subActions = append(subActions, entry)
			continue
		}
		if isSecondaryHostCommand(cmd) {
			secondaryHostActions = append(secondaryHostActions, entry)
			continue
		}
		actions = append(actions, entry)
	}

	actions = append(actions,
		paletteEntry{
			kind: paletteAction, key: "cmd-global-search", title: "全库搜索",
			subtitle: "搜索全部实验步骤、配方、试剂编号与笔记", shortcut: s.HotkeyDisplay("nav.global_search"),
			icon: lucide.Search(),
			runAct: func() {
				s.GlobalSearchQuery = ""
				s.GlobalSearchLastQuery = ""
				s.GlobalSearchCursor = 0
				s.GlobalSearchHits = nil
				s.GlobalSearchOpen = true
				s.signalPool().String("global-search-query", &s.GlobalSearchQuery).Set("")
				s.signalPool().Bool("global-search-open", &s.GlobalSearchOpen).Set(true)
				s.refreshGlobalSearch()
			},
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-split", title: "向右分屏",
			subtitle: "并排对照两份实验或储藏室", shortcut: s.HotkeyDisplay("pane.split_right"),
			icon:   lucide.Columns2(),
			runAct: func() { s.ToggleSplit() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-drawer-outline", title: "打开 / 收起右侧栏",
			subtitle: "步骤大纲与稀释速算抽屉", shortcut: s.HotkeyDisplay("nav.right_drawer"),
			icon:   lucide.PanelRight(),
			runAct: func() { s.ToggleRightDrawer() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-vault-launcher", title: "切换实验库…",
			subtitle: "新建实验库、切换文件夹或管理最近实验库",
			icon:     lucide.FolderOpen(),
			runAct:   func() { s.openVaultLauncher() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-settings", title: "打开设置",
			subtitle: "配置外观主题、界面密度、快捷键与更新", shortcut: "Ctrl+,",
			icon: lucide.Settings(),
			runAct: func() {
				s.VaultSettingsOpen = true
			},
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-feedback-diag", title: "反馈问题 / 诊断包",
			subtitle: "收集脱敏运行日志并提交问题反馈",
			icon:     lucide.LifeBuoy(),
			runAct: func() {
				s.FeedbackOpen = true
			},
		},
		// Left-sidebar navigation pinned at the very bottom so they do not crowd primary commands.
		paletteEntry{
			kind: paletteAction, key: "cmd-home", title: "回到主页",
			subtitle: "查看今日议程与固定入口",
			icon:     lucide.House(),
			runAct:   func() { s.OpenHomeTab() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-cal", title: "切换到实验日程",
			subtitle: "查看月 / 周实验安排与排期", shortcut: s.HotkeyDisplay("nav.calendar"),
			icon:   lucide.Calendar(),
			runAct: func() { s.OpenCalendarTab() },
		},
		paletteEntry{
			kind: paletteAction, key: "cmd-pantry", title: "打开储藏室",
			subtitle: "管理冰箱货架、冻存盒孔位与试剂库存",
			icon:     lucide.Box(),
			runAct:   func() { s.OpenPantryTab() },
		},
	)
	if s.OnOpenLabGallery != nil {
		actions = append(actions, paletteEntry{
			kind: paletteAction, key: "cmd-lab-gallery", title: "打开科研图库",
			subtitle: "查看实验图片与暗房对比视图",
			icon:     lucide.Images(),
			runAct:   func() { s.OnOpenLabGallery() },
		})
	}
	if s.PluginRegistry != nil {
		for _, pc := range s.PluginRegistry.EnabledCommands() {
			pc := pc
			ico := pc.Command.Icon
			if ico == nil {
				ico = lucide.Puzzle()
			}
			actions = append(actions, paletteEntry{
				kind:     paletteAction,
				key:      "plug-cmd-" + pc.PluginID + "-" + pc.Command.ID,
				title:    pc.Command.Title,
				subtitle: pc.Command.Subtitle,
				keywords: pc.PluginName + " " + pc.PluginID + " " + pc.Command.ID + " 插件 plugin",
				shortcut: pc.Command.Shortcut,
				icon:     ico,
				runAct:   pc.Command.OnRun,
			})
		}
	}
	actions = append(actions, secondaryHostActions...)

	// Sub-view items remain directly searchable when typing in top-level commands mode.
	subActions = append(subActions, s.buildPaletteExportItems()...)
	subActions = append(subActions, s.buildPaletteThemeItems()...)
	return actions, subActions
}
