package asterdoc

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
)

// RequestFocusTailProse schedules keyboard focus to land on the writable trailing
// Markdown prose segment on the next frame (e.g., right after inserting a module via `/`).
func (v *View) RequestFocusTailProse() {
	v.pendingFocusLiveKey = "__tail__"
	v.pendingInjectSlash = false
}

// TriggerSlashFromToolbar focuses the active (or trailing) writable Markdown editor,
// injects `/` on a clean line if needed, and immediately opens the unified Slash popup.
func (v *View) TriggerSlashFromToolbar() {
	if v.LabMode || v.ReadOnly {
		return
	}
	target := v.activeWritableLiveKey()
	if target == "" {
		target = "__tail__"
	}
	v.pendingFocusLiveKey = target
	v.pendingInjectSlash = true
}

// InsertFootnoteAtActiveCursor inserts a standard Markdown `[^n]` footnote at the active cursor
// (or trailing writable segment) and focuses the inline/sidenote editor for immediate input.
func (v *View) InsertFootnoteAtActiveCursor() {
	if v.ReadOnly || v.Doc == nil || v.OnChange == nil {
		return
	}
	if v.footnoteCollapsed == nil {
		v.footnoteCollapsed = map[string]bool{}
	}
	target := v.activeWritableLiveKey()
	if target != "" {
		if ent := v.liveEditors[target]; ent != nil && ent.state != nil && ent.state.Buffer != nil && !ent.state.ReadOnly {
			curBuf := strings.ReplaceAll(ent.state.Buffer.String(), "\r\n", "\n")
			localOff := min(max(0, ent.state.Cursor()), len(curBuf))
			globalOff := min(max(0, ent.docOffset+localOff), len(v.Doc.Source))
			nextSrc, id := InsertFootnoteAtOffset(v.Doc.Source, globalOff, "")
			refTok := "[^" + id + "]"
			ent.state.Buffer.Edit(editor.Edit{Start: localOff, End: localOff, Text: refTok})
			ent.state.Select(localOff+len(refTok), localOff+len(refTok))
			ent.syncedText = ent.state.Buffer.String()
			ent.lastOwnedSource = nextSrc
			ent.lastVersion = 0
			v.footnoteCollapsed[id] = false
			v.editingFootnoteID = id
			v.footnoteFocusPending = id
			if !v.ShowRightSidenotes {
				v.openFootnotePopoverID = id
			}
			v.OnChange(nextSrc)
			return
		}
	}
	fnDoc := v.parsedFootnotes()
	insertOff := len(v.Doc.Source)
	if fnDoc != nil && fnDoc.TrailingDefStart >= 0 && fnDoc.TrailingDefStart < insertOff {
		insertOff = fnDoc.TrailingDefStart
		for insertOff > 0 && (v.Doc.Source[insertOff-1] == '\n' || v.Doc.Source[insertOff-1] == '\r') {
			insertOff--
		}
	}
	nextSrc, id := InsertFootnoteAtOffset(v.Doc.Source, insertOff, "")
	v.footnoteCollapsed[id] = false
	v.editingFootnoteID = id
	v.footnoteFocusPending = id
	if !v.ShowRightSidenotes {
		v.openFootnotePopoverID = id
	}
	v.OnChange(nextSrc)
}

func (v *View) activeWritableLiveKey() string {
	if v.liveEditors == nil {
		return ""
	}
	// Prefer whichever writable live editor currently has keyboard focus
	for k, ent := range v.liveEditors {
		if ent != nil && ent.state != nil && !ent.state.ReadOnly && ent.state.Focused() {
			return k
		}
	}
	// Fallback to the last focused writable editor if still mounted
	if v.lastFocusedLiveKey != "" {
		if ent, ok := v.liveEditors[v.lastFocusedLiveKey]; ok && ent != nil && ent.state != nil && !ent.state.ReadOnly {
			return v.lastFocusedLiveKey
		}
	}
	if v.lastActiveTailKey != "" {
		if ent, ok := v.liveEditors[v.lastActiveTailKey]; ok && ent != nil && ent.state != nil && !ent.state.ReadOnly {
			return v.lastActiveTailKey
		}
	}
	return ""
}

// RenderFloatingToolbar draws the ultra-lightweight centered floating icon-only toolbar
// (5 Markdown formatting icons | 1 unified component `+` trigger that opens the Slash palette).
// In Lab Mode (locked == true), it renders in-place in a muted disabled state with zero layout jump.
func (v *View) RenderFloatingToolbar(locked bool) {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	dark := t != nil && t.Dark

	bgCol := tok.Surface
	borderCol := tok.BorderSubtle
	if dark {
		borderCol = tok.Border
	}

	// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(bgCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(borderCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Shadow(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Key("doc-floating-toolbar").
		Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.PanelRadius)), s.Background(bgCol), s.BorderWidth(1), s.BorderColor(borderCol), s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: float32(tok.Spacing8), Spread: 0, Color: tok.ShadowAmbient}))

	bar.Children(func() {
		toolBtn := func(key string, icon *ui.SVG, tip string, accent bool, onClick func()) {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			btn := components.IconButton(c.Key("ftb-"+key), icon, tip, components.IconButtonCompact)
			btn.KeepFocus()
			theme.ApplyTactilePress(btn)
			if locked {
				btn.Disabled(true).Style(ui.LiveOpacity(0.45))
				components.Tooltip(btn, "实验模式已锁定排版，切换编辑模式可修改")
				return
			}
			if accent {
				btn.TextColor(tok.Accent)
			}
			components.Tooltip(btn, tip)
			if btn.Clicked() && onClick != nil {
				onClick()
			}
		}

		// Group A: 5 high-frequency Markdown formatting icons (icon-only, hover tooltips)
		toolBtn("heading", lucide.Heading(), "标题层级 H1–H3 (#)", false, func() {
			v.applyMarkdownLineTransform(cycleMarkdownHeading)
		})
		toolBtn("bold", lucide.Bold(), "加粗 (Ctrl+B)", false, func() {
			v.applyMarkdownInlineWrap("**", "**")
		})
		toolBtn("italic", lucide.Italic(), "斜体 (Ctrl+I)", false, func() {
			v.applyMarkdownInlineWrap("*", "*")
		})
		toolBtn("bullet", lucide.List(), "无序列表 (- )", false, func() {
			v.applyMarkdownLineTransform(func(line string) string {
				return toggleMarkdownPrefix(line, "- ")
			})
		})
		toolBtn("todo", lucide.ListChecks(), "待办清单 (- [ ])", false, func() {
			v.applyMarkdownLineTransform(func(line string) string {
				return toggleMarkdownPrefix(line, "- [ ] ")
			})
		})
		toolBtn("footnote", lucide.MessageSquarePlus(), "插入批注 / 脚注 (Ctrl+Shift+M)", false, func() {
			v.InsertFootnoteAtActiveCursor()
		})

		// 1px vertical hairline divider between Markdown formatting and Component Inserter
		// TODO(mygo 1.0): .Height(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(1), s.Height(float32(tok.Spacing16)), s.Margin(0, float32(tok.Spacing4)), s.Background(tok.Border))

		// Group B: Single unified component inserter button -> summons the exact same `/` Slash popup
		toolBtn("insert", lucide.Plus(), "插入科学组件 / 步骤 / 图片 (/)", true, func() {
			v.TriggerSlashFromToolbar()
		})
	})
}

func (v *View) applyMarkdownLineTransform(fn func(line string) string) {
	key := v.activeWritableLiveKey()
	if key == "" {
		return
	}
	ent := v.liveEditors[key]
	if ent == nil || ent.state == nil || ent.state.Buffer == nil || ent.state.ReadOnly {
		return
	}
	st := ent.state
	full := st.Buffer.String()
	cursor := min(max(0, st.Cursor()), len(full))
	lineStart := strings.LastIndexByte(full[:cursor], '\n') + 1
	lineEnd := len(full)
	if nl := strings.IndexByte(full[lineStart:], '\n'); nl >= 0 {
		lineEnd = lineStart + nl
	}
	origLine := full[lineStart:lineEnd]
	nextLine := fn(origLine)
	if nextLine == origLine {
		return
	}
	delta := len(nextLine) - len(origLine)
	st.Buffer.Edit(editor.Edit{Start: lineStart, End: lineEnd, Text: nextLine})
	nextCursor := max(lineStart, cursor+delta)
	st.Select(nextCursor, nextCursor)
}

func (v *View) applyMarkdownInlineWrap(openMark, closeMark string) {
	key := v.activeWritableLiveKey()
	if key == "" {
		return
	}
	ent := v.liveEditors[key]
	if ent == nil || ent.state == nil || ent.state.Buffer == nil || ent.state.ReadOnly {
		return
	}
	st := ent.state
	full := st.Buffer.String()
	sel := st.Selection()
	a, b := sel.Start(), sel.End()
	if a > b {
		a, b = b, a
	}
	a = min(max(0, a), len(full))
	b = min(max(0, b), len(full))
	// Toggle unwrap if selection is already wrapped by openMark..closeMark
	if a >= len(openMark) && b+len(closeMark) <= len(full) &&
		full[a-len(openMark):a] == openMark && full[b:b+len(closeMark)] == closeMark {
		inner := full[a:b]
		st.Buffer.Edit(editor.Edit{Start: a - len(openMark), End: b + len(closeMark), Text: inner})
		st.Select(a-len(openMark), b-len(openMark))
		return
	}
	selected := full[a:b]
	if strings.HasPrefix(selected, openMark) && strings.HasSuffix(selected, closeMark) && len(selected) >= len(openMark)+len(closeMark) {
		inner := selected[len(openMark) : len(selected)-len(closeMark)]
		st.Buffer.Edit(editor.Edit{Start: a, End: b, Text: inner})
		st.Select(a, a+len(inner))
		return
	}
	wrapped := openMark + selected + closeMark
	st.Buffer.Edit(editor.Edit{Start: a, End: b, Text: wrapped})
	if a == b {
		// Place caret inside empty markers (e.g., `**|**`)
		st.Select(a+len(openMark), a+len(openMark))
	} else {
		// Keep original text selected inside markers so user can stack Bold + Italic effortlessly
		st.Select(a+len(openMark), b+len(openMark))
	}
}

func cycleMarkdownHeading(line string) string {
	trimmed := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(trimmed)]
	switch {
	case strings.HasPrefix(trimmed, "### "):
		return indent + strings.TrimPrefix(trimmed, "### ")
	case strings.HasPrefix(trimmed, "## "):
		return indent + "### " + strings.TrimPrefix(trimmed, "## ")
	case strings.HasPrefix(trimmed, "# "):
		return indent + "## " + strings.TrimPrefix(trimmed, "# ")
	default:
		return indent + "# " + trimmed
	}
}

func toggleMarkdownPrefix(line, prefix string) string {
	trimmed := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(trimmed)]
	if strings.HasPrefix(trimmed, prefix) {
		return indent + strings.TrimPrefix(trimmed, prefix)
	}
	// If toggling `- [ ] ` over `- ` (or vice versa), replace cleanly
	if prefix == "- [ ] " {
		if strings.HasPrefix(trimmed, "- [x] ") || strings.HasPrefix(trimmed, "- [X] ") {
			return indent + strings.TrimPrefix(strings.TrimPrefix(trimmed, "- [x] "), "- [X] ")
		}
		if strings.HasPrefix(trimmed, "- ") {
			return indent + "- [ ] " + strings.TrimPrefix(trimmed, "- ")
		}
	}
	if prefix == "- " && (strings.HasPrefix(trimmed, "- [ ] ") || strings.HasPrefix(trimmed, "- [x] ") || strings.HasPrefix(trimmed, "- [X] ")) {
		rest := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(trimmed, "- [ ] "), "- [x] "), "- [X] ")
		return indent + "- " + rest
	}
	return indent + prefix + trimmed
}
