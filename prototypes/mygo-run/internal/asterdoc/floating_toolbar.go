package asterdoc

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"asterlab-mygo-prototype/internal/theme"
)

// RequestFocusTailProse schedules keyboard focus to land on the writable trailing
// Markdown prose segment on the next frame (e.g., right after inserting a module via `/`).
func (v *View) RequestFocusTailProse() {
	v.pendingFocusLiveKey = "__tail__"
	v.pendingFocusCursorEnd = true
	v.pendingFocusSelStart = 0
	v.pendingFocusSelEnd = 0
	v.pendingFocusGlobalSelStart = -1
	v.pendingFocusGlobalSelEnd = -1
	v.pendingInjectSlash = false
}

// RequestFocusAfterInsertedBlock ensures the newly inserted ```asterlab or ```mermaid
// block has a trailing newline and schedules editor focus strictly at CloseLine + 1
// (outside the closing fence) so the new block renders immediately as an interactive card
// with zero raw-YAML flash (FS-2026-005 §2).
func (v *View) RequestFocusAfterInsertedBlock(nextSrc, insertedID string, insertHint int) string {
	normSrc, afterOff := EnsureBlockTrailingNewline(nextSrc, insertedID, insertHint)
	if v != nil {
		v.pendingFocusLiveKey = "__tail__"
		v.pendingFocusCursorEnd = false
		v.pendingFocusSelStart = 0
		v.pendingFocusSelEnd = 0
		v.pendingFocusGlobalSelStart = afterOff
		v.pendingFocusGlobalSelEnd = afterOff
		v.pendingInjectSlash = false
	}
	return normSrc
}

// RequestFocusStepBody schedules keyboard focus to land directly inside the continuous
// Markdown body of stepID.
func (v *View) RequestFocusStepBody(stepID string) {
	if v == nil || strings.TrimSpace(stepID) == "" {
		return
	}
	v.pendingFocusLiveKey = "prose-flow:" + stepID + ":1"
	v.pendingFocusCursorEnd = true
	v.pendingFocusSelStart = 0
	v.pendingFocusSelEnd = 0
	v.pendingFocusGlobalSelStart = -1
	v.pendingFocusGlobalSelEnd = -1
	v.pendingInjectSlash = false
}

// RequestFocusNewStepBody finds the newly inserted `<step>` block in nextSrc (relative
// to prevDoc / insertOffset), schedules immediate editor focus inside its body, and selects
// the editable title placeholder (e.g. `步骤 1` right after `### `) so typing immediately
// renames the step naturally in both single-buffer and split-segment layouts.
func (v *View) RequestFocusNewStepBody(prevDoc *Document, nextSrc string, insertOffset int) {
	if v == nil || strings.TrimSpace(nextSrc) == "" {
		return
	}
	nextDoc, err := Parse(nextSrc)
	if err != nil || nextDoc == nil {
		return
	}
	nextTree := ParseStepTree(nextSrc, nextDoc)
	if nextTree == nil || len(nextTree.Flat) == 0 {
		return
	}
	prevIDs := map[string]bool{}
	if prevDoc != nil {
		if prevTree := ParseStepTree(prevDoc.Source, prevDoc); prevTree != nil {
			for _, sn := range prevTree.Flat {
				prevIDs[sn.ID] = true
			}
		}
	}
	var chosen *StepNode
	for _, sn := range nextTree.Flat {
		if sn == nil || !sn.IsStepTag {
			continue
		}
		if !prevIDs[sn.ID] {
			chosen = sn
			break
		}
	}
	if chosen == nil {
		for _, sn := range nextTree.Flat {
			if sn != nil && sn.IsStepTag && (insertOffset < 0 || sn.LineStart >= insertOffset) {
				chosen = sn
				break
			}
		}
	}
	if chosen == nil {
		for i := len(nextTree.Flat) - 1; i >= 0; i-- {
			if nextTree.Flat[i] != nil && nextTree.Flat[i].IsStepTag {
				chosen = nextTree.Flat[i]
				break
			}
		}
	}
	if chosen != nil {
		v.RequestFocusStepBody(chosen.ID)
		if chosen.OpenTagEnd >= 0 && chosen.CloseTagStart >= chosen.OpenTagEnd && chosen.CloseTagStart <= len(nextSrc) {
			bodyBase := chosen.OpenTagEnd
			inner := nextSrc[chosen.OpenTagEnd:chosen.CloseTagStart]
			if strings.HasPrefix(inner, "\r\n") {
				bodyBase += 2
				inner = inner[2:]
			} else if strings.HasPrefix(inner, "\n") {
				bodyBase++
				inner = inner[1:]
			}
			lineEnd := len(inner)
			if nl := strings.IndexByte(inner, '\n'); nl >= 0 {
				lineEnd = nl
			}
			firstLine := strings.TrimRight(inner[:lineEnd], "\r")
			if strings.HasPrefix(firstLine, "### ") && len(firstLine) > len("### ") {
				v.pendingFocusCursorEnd = false
				v.pendingFocusSelStart = len("### ")
				v.pendingFocusSelEnd = len(firstLine)
				v.pendingFocusGlobalSelStart = bodyBase + len("### ")
				v.pendingFocusGlobalSelEnd = bodyBase + len(firstLine)
			} else {
				v.pendingFocusGlobalSelStart = bodyBase
				v.pendingFocusGlobalSelEnd = bodyBase
			}
		}
	}
}

// GuardStepTagLineBoundary ensures closing `</step>` delimiter tags in WYSIWYG prose
// edits always remain on their own atomic line (never allowing text concatenation such
// as `09:30</step>`, `/step</step>`, or `</step>foo`), while leaving fenced code blocks
// and valid single-line `<step ...>...</step>` blocks untouched.
func GuardStepTagLineBoundary(text string) (string, bool) {
	if text == "" {
		return text, false
	}
	// Fast zero-allocation pre-scan: locate every `</step>` via SIMD IndexByte('<').
	// If every occurrence sits cleanly on its own line (or valid single-line `<step...>...</step>`),
	// return immediately with zero allocations and zero regex executions.
	needsRepair := false
	n := len(text)
	for i := 0; i < n; {
		off := strings.IndexByte(text[i:], '<')
		if off < 0 {
			break
		}
		p := i + off
		if n-p >= 7 && text[p+1] == '/' && eqASCIIPrefixCI(text[p:], "</step>") {
			ls := strings.LastIndexByte(text[:p], '\n') + 1
			le := n
			if nl := strings.IndexByte(text[p:], '\n'); nl >= 0 {
				le = p + nl
			}
			line := text[ls:le]
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			trimmed := strings.TrimSpace(line)
			if !isStepCloseLineFast(trimmed) && !eqASCIIPrefixCI(trimmed, "<step") {
				needsRepair = true
				break
			}
			i = p + 7
			continue
		}
		i = p + 1
	}
	if !needsRepair {
		return text, false
	}
	lines := strings.SplitAfter(text, "\n")
	inFence := false
	fenceTicks := 0
	changed := false
	var b strings.Builder
	b.Grow(len(text) + 16)
	for _, raw := range lines {
		nl := ""
		body := raw
		if strings.HasSuffix(body, "\r\n") {
			nl = "\r\n"
			body = body[:len(body)-2]
		} else if strings.HasSuffix(body, "\n") {
			nl = "\n"
			body = body[:len(body)-1]
		}
		trimmed := strings.TrimSpace(body)
		if !inFence {
			if tk := countLeadingBackticks(trimmed); tk >= 3 {
				inFence = true
				fenceTicks = tk
				b.WriteString(raw)
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inFence = false
				fenceTicks = 0
			}
			b.WriteString(raw)
			continue
		}
		if reStepTagSingleLn.MatchString(body) || reStepTagCloseLine.MatchString(body) {
			b.WriteString(raw)
			continue
		}
		low := strings.ToLower(body)
		idx := strings.Index(low, "</step>")
		if idx < 0 {
			b.WriteString(raw)
			continue
		}
		before := strings.TrimRight(body[:idx], " \t")
		after := strings.TrimLeft(body[idx+len("</step>"):], " \t")
		if before != "" {
			b.WriteString(before)
			b.WriteByte('\n')
			changed = true
		}
		b.WriteString("</step>")
		if after != "" {
			b.WriteByte('\n')
			b.WriteString(after)
			changed = true
		}
		b.WriteString(nl)
	}
	if !changed {
		return text, false
	}
	return b.String(), true
}

// TriggerSlashFromToolbar opens the direct floating component picker popover when
// mounted on desktop, or falls back to focusing the active/trailing editor and
// opening the inline Slash menu.
func (v *View) TriggerSlashFromToolbar() {
	if v.LabMode || v.ReadOnly {
		return
	}
	if !v.MobileCompact && v.toolbarInsertOpenSig != nil {
		v.toolbarInsertOpenSig.Set(!v.toolbarInsertOpenSig.Peek())
		return
	}
	target := v.activeWritableLiveKey()
	if target == "" {
		target = "__tail__"
	}
	v.pendingFocusLiveKey = target
	v.pendingInjectSlash = true
	v.invalidate()
}

// executeToolbarInsert executes a chosen SlashCommandItem directly from the floating
// toolbar `+` popover at the current active cursor (or document tail before footnotes).
func (v *View) executeToolbarInsert(si SlashCommandItem) {
	if v == nil || v.LabMode || v.ReadOnly || v.Doc == nil {
		return
	}
	if v.toolbarInsertOpenSig != nil && v.toolbarInsertOpenSig.Peek() {
		v.toolbarInsertOpenSig.Set(false)
	}
	insertAt := len(v.Doc.Source)
	if fnDoc := v.parsedFootnotes(); fnDoc != nil && fnDoc.TrailingDefStart >= 0 && fnDoc.TrailingDefStart < insertAt {
		insertAt = fnDoc.TrailingDefStart
		for insertAt > 0 && (v.Doc.Source[insertAt-1] == '\n' || v.Doc.Source[insertAt-1] == '\r') {
			insertAt--
		}
	}
	stepID := ""
	if target := v.activeWritableLiveKey(); target != "" {
		if ent := v.liveEditors[target]; ent != nil && ent.state != nil && ent.state.Buffer != nil && !ent.state.ReadOnly {
			curBuf := ent.state.Buffer.String()
			localOff := min(max(0, ui.Untrack(ent.state.Cursor)), len(curBuf))
			baseOff := ent.docOffset
			if ent.hasSpan {
				baseOff = ent.spanStart
			}
			insertAt = min(max(0, baseOff+localOff), len(v.Doc.Source))
		}
	}
	if tree := ParseStepTree(v.Doc.Source, v.Doc); tree != nil {
		if ow := StepOwnerAtOffset(tree, insertAt); ow != nil {
			stepID = ow.ID
		}
	}
	if v.OnExecuteSlash != nil {
		v.OnExecuteSlash(si, stepID, insertAt)
		return
	}
	if v.OnChange != nil && si.CommandID == "step.create" {
		prevDoc := v.Doc
		if nextSrc, _, err := InsertNewHeadingStepInSource(v.Doc.Source, insertAt, ""); err == nil {
			v.RequestFocusNewStepBody(prevDoc, nextSrc, insertAt)
			v.OnChange(nextSrc)
		}
	}
}

func slashItemIcon(si SlashCommandItem) *ui.SVG {
	switch si.CommandID {
	case "step.create":
		return lucide.ListOrdered()
	case "figure.insert":
		return lucide.Image()
	}
	switch strings.ToLower(strings.TrimSpace(si.Slash)) {
	case "/step":
		return lucide.ListOrdered()
	case "/plate":
		return lucide.Grid3x3()
	case "/group":
		return lucide.Users()
	case "/table":
		return lucide.Table()
	case "/calc":
		return lucide.Calculator()
	case "/timer":
		return lucide.Timer()
	case "/param":
		return lucide.SlidersHorizontal()
	case "/image", "/figure":
		return lucide.Image()
	case "/seeding":
		return lucide.Droplet()
	case "/ratio", "/serial":
		return lucide.FlaskConical()
	case "/stdcurve", "/ic50":
		return lucide.ChartLine()
	}
	switch strings.ToLower(strings.TrimSpace(si.Kind)) {
	case "plate":
		return lucide.Grid3x3()
	case "group", "groups":
		return lucide.Users()
	case "table", "readings", "data_table":
		return lucide.Table()
	case "calc", "calculator", "dilution", "recipe":
		return lucide.Calculator()
	case "timer":
		return lucide.Timer()
	case "param", "params", "parameters":
		return lucide.SlidersHorizontal()
	case "chart", "plot", "stdcurve", "ic50":
		return lucide.ChartLine()
	case "figure", "image", "attachment":
		return lucide.Image()
	default:
		return lucide.Plus()
	}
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
// (6 Markdown formatting icons | 1 unified component `+` trigger with direct floating Popover)
// inside a Liquid Glass capsule group.
// In Lab Mode (locked == true), it renders in-place in a muted disabled state with zero layout jump.
func (v *View) RenderFloatingToolbar(locked bool) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	tok := theme.GetTokens(t)
	if v.toolbarInsertOpenSig == nil {
		v.toolbarInsertOpenSig = ui.NewSignal(false)
	}

	toolBtn := func(key string, icon *ui.SVG, tip string, accent bool, onClick func()) ui.Element {
		btn := compactIconButton(icon, tip, components.ButtonGhost).Key("ftb-" + key)
		btn.KeepFocus()
		btn.Style(ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}))
		theme.ApplyTactilePress(btn)
		if locked {
			btn.Disabled(true).Style(ui.LiveOpacity(0.45))
			components.Tooltip(btn, "实验模式已锁定排版，切换编辑模式可修改")
			return btn
		}
		if accent {
			btn.Style(
				s.Background(tok.InfoBg),
				s.TextColor(tok.InfoText),
				s.Radius(float32(tok.PillRadius)),
				s.Hover(s.Background(tok.InfoText.Alpha(0.16))),
			)
		}
		components.Tooltip(btn, tip)
		if onClick != nil {
			btn.OnClick(func() {
				onClick()
				v.invalidate()
			})
		}
		return btn
	}

	grp := theme.NewLiquidGroup(tok, 20)
	grp.Key("doc-floating-toolbar").Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
		// Group A: 6 high-frequency Markdown formatting icons inside a Liquid Glass capsule
		formatPill := grp.Pane(ui.Row().Key("ftb-format-pill").Style(
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing4)),
			s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
			s.Radius(float32(tok.PillRadius)),
			theme.LiquidCapsuleTransition("ftb-pill"),
		))
		theme.ApplyFluidFloatingBar(formatPill, tok, true)
		formatPill.Children(func() {
			toolBtn("heading", lucide.Heading(), "标题层级 H1–H3 (#)", false, func() {
				v.applyMarkdownLineTransform(cycleMarkdownHeading)
			})
			toolBtn("bold", lucide.Bold(), "加粗 (Ctrl+Shift+B)", false, func() {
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
		})

		// Group B: Unified component inserter capsule with a direct native Popover picker
		insertPill := grp.Pane(ui.Row().Key("ftb-insert-pill").Style(
			s.Align(s.Center),
			s.Padding(float32(tok.Spacing4)),
			s.Radius(float32(tok.PillRadius)),
			theme.LiquidCapsuleTransition("doc-ftb-insert"),
		))
		theme.ApplyFluidFloatingBar(insertPill, tok, true)
		insertPill.Children(func() {
			insertBtn := toolBtn("insert", lucide.Plus(), "插入科学组件 / 步骤 / 图片 (/)", true, nil)
			if !locked {
				insertBtn.OnClick(func() {
					v.toolbarInsertOpenSig.Set(!v.toolbarInsertOpenSig.Peek())
				})
				components.Popover(insertBtn, v.toolbarInsertOpenSig, func(panel ui.Element) {
					panel.Key("ftb-insert-popover").Style(
						s.Width(float32(tok.Spacing48)*5.6),
						s.Padding(float32(tok.Spacing8)),
						s.Gap(float32(tok.Spacing4)),
					)
					panel.Children(func() {
						ui.Text("插入科研组件").Style(
							s.FontSize(float32(tok.TextMeta)),
							s.FontWeight(s.Semibold),
							s.TextColor(tok.TextMuted),
							s.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
						)
						items := v.effectiveSlashItems()
						ui.ScrollView().Key("ftb-insert-scroll").Scrollbars(false).Style(
							s.Width(s.Fill),
							s.MaxHeight(float32(tok.Spacing48)*7.5),
							s.Overflow(s.Scroll),
						).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
								for idx, si := range items {
									si := si
									rowBtn := ui.ButtonBase().Key(fmt.Sprintf("ftb-insert-item:%d:%s", idx, si.CommandID)).
										Style(
											s.Width(s.Fill),
											s.Padding(float32(tok.Spacing4)+2, float32(tok.Spacing8)),
											s.Radius(float32(tok.ControlRadius)),
											s.Background(s.Transparent),
											s.Align(s.Center),
											s.Gap(float32(tok.Spacing8)),
											s.Hover(s.Background(tok.GhostHover)),
											ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
										).KeepFocus().Label(si.Label)
									theme.ApplyTactilePress(rowBtn)
									rowBtn.Children(func() {
										ui.Icon(slashItemIcon(si)).Style(
											s.Width(float32(tok.IconSm)),
											s.Height(float32(tok.IconSm)),
											s.TextColor(tok.TextMuted),
											s.NoShrink(true),
										)
										ui.Text(si.Label).Style(
											s.FontSize(float32(tok.TextBody)),
											s.FontWeight(s.Medium),
											s.TextColor(tok.Text),
											s.Grow(1),
											s.MinWidth(0),
											s.SingleLine(true),
										)
										if sl := strings.TrimSpace(si.Slash); sl != "" {
											ui.Text(sl).Style(
												s.FontSize(float32(tok.TextMeta)),
												s.TextColor(tok.TextMuted),
												s.FontFeatures("tnum"),
												s.SingleLine(true),
												s.NoShrink(true),
											)
										}
									})
									rowBtn.OnClick(func() {
										v.executeToolbarInsert(si)
									})
								}
							})
						})
					})
				}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 8})
			}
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
