package asterdoc

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

type richBlockKind uint8

const (
	richBlockProse richBlockKind = iota
	richBlockCallout
	richBlockQuote
	richBlockChecklist
)

type richChecklistItem struct {
	LineIdx    int
	RawStart   int // byte offset within chunk
	RawEnd     int
	IndentLvl  int
	Checked    bool
	BoxRelOff  int // offset of '[' within line
	Body       string
}

type richProseChunk struct {
	Kind        richBlockKind
	Start       int
	End         int
	Text        string
	CalloutKind string // normalized keyword (note/tip/info/warning/danger/check/...)
	CalloutTone string
	FoldMod     string // "+" | "-" | ""
	CustomTitle string
	BodyLines   []string
	CheckItems  []richChecklistItem
}

func isRichBlockChecklistEligible(lineText string) bool {
	m := reMDTask.FindStringSubmatchIndex(lineText)
	if m == nil {
		return false
	}
	body := strings.TrimSpace(lineText[m[1]:])
	// Keep empty starter `- [ ] ` and lines containing inline semantic cues (`@reagent`, `[^fn]`, `{@ref}`, `[[wiki]]`)
	// inside the native live editor so typing, Ctrl+Hover, and footnote anchors work seamlessly.
	if body == "" {
		return false
	}
	if strings.Contains(body, "@") || strings.Contains(body, "[^") || strings.Contains(body, "[[") {
		return false
	}
	return true
}

// hasCalloutOrQuoteInProse reports whether norm contains an Obsidian callout or blockquote
// (excluding checklists, which stay inside native continuous ui.Editor during editing).
func hasCalloutOrQuoteInProse(norm string) bool {
	if !strings.Contains(norm, ">") {
		return false
	}
	lines := strings.Split(norm, "\n")
	inFence := false
	fenceTicks := 0
	for _, ln := range lines {
		trimmed := strings.TrimSpace(ln)
		if !inFence {
			if tk := countLeadingBackticks(trimmed); tk >= 3 {
				inFence = true
				fenceTicks = tk
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inFence = false
				fenceTicks = 0
			}
			continue
		}
		if reMDCalloutHeader.MatchString(ln) || reMDEmojiCallout.MatchString(ln) || reMDBlockquote.MatchString(ln) {
			return true
		}
	}
	return false
}

// hasRichBlockInProse reports whether norm contains a blockquote, Obsidian callout,
// or eligible checklist block that benefits from unified container / hanging-indent rendering.
func hasRichBlockInProse(norm string) bool {
	if !strings.Contains(norm, ">") && !strings.Contains(norm, "[ ]") && !strings.Contains(norm, "[x]") && !strings.Contains(norm, "[X]") {
		return false
	}
	lines := strings.Split(norm, "\n")
	inFence := false
	fenceTicks := 0
	for _, ln := range lines {
		trimmed := strings.TrimSpace(ln)
		if !inFence {
			if tk := countLeadingBackticks(trimmed); tk >= 3 {
				inFence = true
				fenceTicks = tk
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inFence = false
				fenceTicks = 0
			}
			continue
		}
		if reMDCalloutHeader.MatchString(ln) || reMDEmojiCallout.MatchString(ln) || reMDBlockquote.MatchString(ln) {
			return true
		}
		if isRichBlockChecklistEligible(ln) {
			return true
		}
	}
	return false
}

// splitProseIntoRichBlocks partitions a Markdown prose segment into normal prose slices,
// unified Callout/Blockquote containers, and hanging-indent checklist blocks while
// preserving exact byte offsets for surgical round-trip editing.
func splitProseIntoRichBlocks(norm string) []richProseChunk {
	return splitProseIntoRichBlocksWithOpts(norm, true)
}

func splitProseIntoRichBlocksWithOpts(norm string, splitChecklists bool) []richProseChunk {
	if norm == "" {
		return nil
	}
	rawLines := strings.SplitAfter(norm, "\n")
	type lineRec struct {
		start int
		end   int
		raw   string
		text  string
	}
	recs := make([]lineRec, 0, len(rawLines))
	off := 0
	for _, rl := range rawLines {
		if rl == "" {
			continue
		}
		recs = append(recs, lineRec{
			start: off,
			end:   off + len(rl),
			raw:   rl,
			text:  strings.TrimRight(rl, "\r\n"),
		})
		off += len(rl)
	}

	var chunks []richProseChunk
	proseStart := -1
	flushProse := func(end int) {
		if proseStart >= 0 && end > proseStart {
			chunks = append(chunks, richProseChunk{
				Kind:  richBlockProse,
				Start: proseStart,
				End:   end,
				Text:  norm[proseStart:end],
			})
		}
		proseStart = -1
	}

	inFence := false
	fenceTicks := 0
	for i := 0; i < len(recs); {
		rec := recs[i]
		trimmed := strings.TrimSpace(rec.text)
		if !inFence {
			if tk := countLeadingBackticks(trimmed); tk >= 3 {
				inFence = true
				fenceTicks = tk
				if proseStart < 0 {
					proseStart = rec.start
				}
				i++
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inFence = false
				fenceTicks = 0
			}
			if proseStart < 0 {
				proseStart = rec.start
			}
			i++
			continue
		}

		// 1. Obsidian Callout (`> [!note] ...` / `> ⚠️ ...`) or Blockquote (`> ...`)
		if cm := reMDCalloutHeader.FindStringSubmatchIndex(rec.text); cm != nil {
			flushProse(rec.start)
			kindKey := strings.ToLower(rec.text[cm[2]:cm[3]])
			foldMod := ""
			if cm[4] >= 0 && cm[5] > cm[4] {
				foldMod = rec.text[cm[4]:cm[5]]
			}
			title := strings.TrimSpace(rec.text[cm[6]:cm[7]])
			endIdx := i + 1
			var bodyLines []string
			for endIdx < len(recs) {
				if bm := reMDBlockquote.FindStringSubmatchIndex(recs[endIdx].text); bm != nil && reMDCalloutHeader.FindStringSubmatchIndex(recs[endIdx].text) == nil {
					bodyLines = append(bodyLines, strings.TrimSpace(recs[endIdx].text[bm[1]:]))
					endIdx++
					continue
				}
				break
			}
			blkStart := rec.start
			blkEnd := recs[endIdx-1].end
			chunks = append(chunks, richProseChunk{
				Kind:        richBlockCallout,
				Start:       blkStart,
				End:         blkEnd,
				Text:        norm[blkStart:blkEnd],
				CalloutKind: kindKey,
				CalloutTone: calloutToneFromKeyword(kindKey),
				FoldMod:     foldMod,
				CustomTitle: title,
				BodyLines:   bodyLines,
			})
			i = endIdx
			continue
		}
		if em := reMDEmojiCallout.FindStringSubmatchIndex(rec.text); em != nil {
			flushProse(rec.start)
			emTok := rec.text[em[2]:em[3]]
			firstBody := strings.TrimSpace(rec.text[em[1]:])
			endIdx := i + 1
			var bodyLines []string
			if firstBody != "" {
				bodyLines = append(bodyLines, firstBody)
			}
			for endIdx < len(recs) {
				if bm := reMDBlockquote.FindStringSubmatchIndex(recs[endIdx].text); bm != nil && reMDCalloutHeader.FindStringSubmatchIndex(recs[endIdx].text) == nil {
					bodyLines = append(bodyLines, strings.TrimSpace(recs[endIdx].text[bm[1]:]))
					endIdx++
					continue
				}
				break
			}
			blkStart := rec.start
			blkEnd := recs[endIdx-1].end
			chunks = append(chunks, richProseChunk{
				Kind:        richBlockCallout,
				Start:       blkStart,
				End:         blkEnd,
				Text:        norm[blkStart:blkEnd],
				CalloutKind: "emoji",
				CalloutTone: calloutToneFromEmoji(emTok),
				BodyLines:   bodyLines,
			})
			i = endIdx
			continue
		}
		if bm := reMDBlockquote.FindStringSubmatchIndex(rec.text); bm != nil {
			flushProse(rec.start)
			endIdx := i
			var bodyLines []string
			for endIdx < len(recs) {
				if m2 := reMDBlockquote.FindStringSubmatchIndex(recs[endIdx].text); m2 != nil &&
					reMDCalloutHeader.FindStringSubmatchIndex(recs[endIdx].text) == nil &&
					reMDEmojiCallout.FindStringSubmatchIndex(recs[endIdx].text) == nil {
					bodyLines = append(bodyLines, strings.TrimSpace(recs[endIdx].text[m2[1]:]))
					endIdx++
					continue
				}
				break
			}
			blkStart := rec.start
			blkEnd := recs[endIdx-1].end
			chunks = append(chunks, richProseChunk{
				Kind:        richBlockQuote,
				Start:       blkStart,
				End:         blkEnd,
				Text:        norm[blkStart:blkEnd],
				CalloutTone: "quote",
				BodyLines:   bodyLines,
			})
			i = endIdx
			continue
		}

		// 2. Contiguous eligible checklist block (`- [ ] ...` / `- [x] ...`) — read-only / preview only
		if splitChecklists && isRichBlockChecklistEligible(rec.text) {
			flushProse(rec.start)
			blkStart := rec.start
			endIdx := i
			var items []richChecklistItem
			for endIdx < len(recs) && isRichBlockChecklistEligible(recs[endIdx].text) {
				lr := recs[endIdx]
				m := reMDTask.FindStringSubmatchIndex(lr.text)
				boxPos := strings.IndexByte(lr.text[:m[1]], '[')
				items = append(items, richChecklistItem{
					LineIdx:   endIdx,
					RawStart:  lr.start - blkStart,
					RawEnd:    lr.end - blkStart,
					IndentLvl: listIndentLevel(lr.text[m[2]:m[3]]),
					Checked:   lr.text[m[6]:m[7]] != " ",
					BoxRelOff: boxPos,
					Body:      strings.TrimSpace(lr.text[m[1]:]),
				})
				endIdx++
			}
			blkEnd := recs[endIdx-1].end
			chunks = append(chunks, richProseChunk{
				Kind:       richBlockChecklist,
				Start:      blkStart,
				End:        blkEnd,
				Text:       norm[blkStart:blkEnd],
				CheckItems: items,
			})
			i = endIdx
			continue
		}

		if proseStart < 0 {
			proseStart = rec.start
		}
		i++
	}
	flushProse(len(norm))
	return chunks
}

// protectNumericTokensNoBreak inserts invisible Word Joiners (U+2060) around `.` and `,`
// flanked by digits (`2.04`, `1,000-fold`) so ui.Text word-wrapping NEVER breaks mid-number.
func protectNumericTokensNoBreak(s string) string {
	if !strings.ContainsAny(s, ".,") {
		return s
	}
	b := []byte(s)
	var out strings.Builder
	out.Grow(len(s) + 8)
	for i := 0; i < len(b); i++ {
		if (b[i] == '.' || b[i] == ',') && i > 0 && i+1 < len(b) &&
			b[i-1] >= '0' && b[i-1] <= '9' && b[i+1] >= '0' && b[i+1] <= '9' {
			out.WriteString("\u2060")
			out.WriteByte(b[i])
			out.WriteString("\u2060")
			continue
		}
		out.WriteByte(b[i])
	}
	return out.String()
}

// renderRichBlockInlineLine renders one line of Markdown prose inside a unified Callout,
// Blockquote, or hanging-indent Checklist row with clean inline code, bold, italic, links,
// inline LaTeX, and mid-number wrap protection.
func renderRichBlockInlineLine(tok theme.Tokens, line string, fontSize float32, baseColor style.Color, strikeThrough bool, onOpenLink func(href string)) {
	spans := ParseRunInlineMarkdownSpans(line)
	if len(spans) == 0 {
		return
	}
	// Fast path: plain text with no special inline formatting -> single wrapping ui.Text so
	// wrapping flows seamlessly across the entire container width.
	if len(spans) == 1 && spans[0].Kind == "plain" {
		attrs := []style.Attr{
			style.FontSize(fontSize),
			style.TextColor(baseColor),
			style.LineHeight(1.55),
			style.FontFeatures("tnum"),
		}
		if strikeThrough {
			attrs = append(attrs, style.Strikethrough(true))
		}
		ui.Text(protectNumericTokensNoBreak(spans[0].Text)).Style(attrs...)
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(0)).Children(func() {
		for _, sp := range spans {
			sp := sp
			txt := protectNumericTokensNoBreak(sp.Text)
			switch sp.Kind {
			case "code":
				ui.Box().Style(
					style.Padding(0, float32(tok.Spacing4)),
					style.Margin(0, float32(tok.Spacing4)*0.5, 0, float32(tok.Spacing4)*0.5),
					style.Radius(float32(tok.ControlRadius)*0.75),
					style.Background(tok.Elevated),
				).Children(func() {
					ui.Text(txt).Style(
						style.FontSize(float32(tok.TextData)),
						style.TextColor(tok.Accent),
						style.FontFeatures("tnum"),
					)
				})
			case "bold":
				attrs := []style.Attr{
					style.FontSize(fontSize),
					style.FontWeight(style.Semibold),
					style.TextColor(baseColor),
					style.LineHeight(1.55),
					style.FontFeatures("tnum"),
				}
				if strikeThrough {
					attrs = append(attrs, style.Strikethrough(true))
				}
				ui.Text(txt).Style(attrs...)
			case "italic":
				attrs := []style.Attr{
					style.FontSize(fontSize),
					style.Italic(true),
					style.TextColor(baseColor),
					style.LineHeight(1.55),
				}
				if strikeThrough {
					attrs = append(attrs, style.Strikethrough(true))
				}
				ui.Text(txt).Style(attrs...)
			case "math":
				ui.Box().Style(
					style.Padding(0, float32(tok.Spacing4)*0.75),
					style.Margin(0, float32(tok.Spacing4)*0.35, 0, float32(tok.Spacing4)*0.35),
					style.Radius(float32(tok.ControlRadius)*0.75),
					style.Background(tok.AccentSoftBg.Alpha(0.55)),
				).Children(func() {
					ui.Text(txt).Style(
						style.FontSize(fontSize),
						style.Italic(true),
						style.TextColor(tok.Text),
						style.FontFeatures("tnum"),
					)
				})
			case "link":
				if onOpenLink != nil && sp.Href != "" {
					href := sp.Href
					if isPluginLinkScheme(href) {
						isPaper := strings.HasPrefix(strings.ToLower(href), "paper://")
						lnk := ui.ButtonBase().Label(sp.Text).Style(
							style.Padding(0, float32(tok.Spacing8)*0.75),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.AccentSoftBg),
							style.Hover(style.Background(tok.AccentSoftBg)),
						).OnClick(func() {
							onOpenLink(href)
						})
						lnk.Children(func() {
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								ic := lucide.Link2()
								if isPaper {
									ic = lucide.BookOpen()
								}
								ui.Icon(ic).Style(
									style.Width(float32(tok.TextMeta)),
									style.Height(float32(tok.TextMeta)),
									style.TextColor(tok.Accent),
								)
								ui.Text(txt).Style(
									style.FontSize(float32(tok.TextMeta)),
									style.FontWeight(style.Medium),
									style.TextColor(tok.Accent),
									style.SingleLine(true),
								)
							})
						})
					} else {
						lnk := ui.ButtonBase().Label(sp.Text).Style(
							style.Padding(0, float32(tok.Spacing4)*0.5),
							style.Radius(float32(tok.ControlRadius)*0.5),
							style.Hover(style.Background(tok.AccentSoftBg)),
						).OnClick(func() {
							onOpenLink(href)
						})
						lnk.Children(func() {
							ui.Text(txt).Style(
								style.FontSize(fontSize),
								style.TextColor(tok.Accent),
								style.Underline(true),
								style.LineHeight(1.55),
							)
						})
					}
				} else {
					ui.Text(txt).Style(
						style.FontSize(fontSize),
						style.TextColor(tok.Accent),
						style.LineHeight(1.55),
					)
				}
			default:
				attrs := []style.Attr{
					style.FontSize(fontSize),
					style.TextColor(baseColor),
					style.LineHeight(1.55),
					style.FontFeatures("tnum"),
				}
				if strikeThrough {
					attrs = append(attrs, style.Strikethrough(true))
				}
				ui.Text(txt).Style(attrs...)
			}
		}
	})
}

// renderProseWithRichBlocks renders Markdown prose containing Blockquotes, Obsidian Callouts,
// or hanging-indent Checklists by wrapping those blocks in unified padded containers with
// continuous `border-left` / hanging indent while keeping seamless click-to-edit in Design mode.
func (v *View) renderProseWithRichBlocks(
	key string,
	a11yLabel string,
	norm string,
	docOffset int,
	readOnly bool,
	allowCheckToggle bool,
	placeholder string,
	stepID string,
	isTail bool,
	onCommit func(nextText string) (ownedSource string),
	onBlur func(curText string),
) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	dark := t != nil && t.Dark
	tok := theme.GetTokens(t)
	chunks := splitProseIntoRichBlocksWithOpts(norm, readOnly)
	if len(chunks) == 0 {
		return
	}
	var openRichLink func(string)
	if v.OnOpenPluginURI != nil || v.OnOpenVaultLink != nil {
		openRichLink = func(href string) {
			if isPluginLinkScheme(href) && v.OnOpenPluginURI != nil {
				v.OnOpenPluginURI(href)
				return
			}
			if v.OnOpenVaultLink != nil {
				v.OnOpenVaultLink(href)
			}
		}
	}
	curFull := norm
	ui.Column().Key("rich-blk-wrap:" + key).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
		for ci, ch := range chunks {
			ci, ch := ci, ch
			chunkKey := fmt.Sprintf("blk-prose:%s:%d", key, ci)
			subCommit := func(nextChunk string) string {
				if onCommit == nil || ch.Start < 0 || ch.End > len(curFull) || ch.Start > ch.End {
					return ""
				}
				nextAll := curFull[:ch.Start] + nextChunk + curFull[ch.End:]
				delta := len(nextChunk) - (ch.End - ch.Start)
				ch.End += delta
				curFull = nextAll
				return onCommit(nextAll)
			}

			if ch.Kind == richBlockProse {
				txt := strings.Trim(ch.Text, "\r\n")
				if strings.TrimSpace(txt) == "" && !(isTail && ci == len(chunks)-1 && !readOnly) {
					continue
				}
				trimStart := ch.Start
				for trimStart < ch.End && (norm[trimStart] == '\r' || norm[trimStart] == '\n') {
					trimStart++
				}
				trimEnd := ch.End
				for trimEnd > trimStart && (norm[trimEnd-1] == '\r' || norm[trimEnd-1] == '\n') {
					trimEnd--
				}
				subText := norm[trimStart:trimEnd]
				leadSep := norm[ch.Start:trimStart]
				trailSep := norm[trimEnd:ch.End]
				v.renderLiveMarkdownSegmentFull(
					chunkKey,
					a11yLabel,
					subText,
					docOffset+trimStart,
					readOnly,
					allowCheckToggle,
					placeholder,
					stepID,
					isTail && ci == len(chunks)-1,
					func(nextSub string) string {
						return subCommit(leadSep + nextSub + trailSep)
					},
					onBlur,
				)
				continue
			}

			blkKey := fmt.Sprintf("%s:blk:%d", key, ci)
			if !readOnly && v.editingRichBlockKey == blkKey {
				rawText := strings.TrimRight(ch.Text, "\r\n")
				rawTrail := ch.Text[len(rawText):]
				v.renderLiveMarkdownSegmentFull(
					"blk-raw:"+blkKey,
					a11yLabel,
					rawText,
					docOffset+ch.Start,
					false,
					allowCheckToggle,
					placeholder,
					stepID,
					false,
					func(nextRaw string) string {
						return subCommit(nextRaw + rawTrail)
					},
					func(_ string) {
						if v.editingRichBlockKey == blkKey {
							v.editingRichBlockKey = ""
							v.invalidate()
						}
					},
				)
				continue
			}

			openRawEdit := func() {
				if readOnly {
					return
				}
				v.editingRichBlockKey = blkKey
				v.pendingFocusLiveKey = "blk-raw:" + blkKey
				v.pendingFocusCursorEnd = true
				v.invalidate()
			}

			switch ch.Kind {
			case richBlockCallout, richBlockQuote:
				col, icon, typeLabel := calloutVisualMeta(tok, ch.CalloutTone)
				calloutKey := fmt.Sprintf("%d:%s", docOffset+ch.Start, ch.CalloutKind)
				folded := false
				if ch.Kind == richBlockCallout && ch.CalloutKind != "emoji" {
					if v.calloutFolded != nil {
						if val, exists := v.calloutFolded[calloutKey]; exists {
							folded = val
						} else if ch.FoldMod == "-" {
							folded = true
						} else if v.LabMode && ch.FoldMod != "+" && ch.CalloutTone != "warning" && ch.CalloutTone != "danger" {
							folded = true
						}
					} else if ch.FoldMod == "-" {
						folded = true
					} else if v.LabMode && ch.FoldMod != "+" && ch.CalloutTone != "warning" && ch.CalloutTone != "danger" {
						folded = true
					}
				}
				bgTint := tok.Elevated.Alpha(0.32)
				if ch.Kind == richBlockCallout {
					if dark {
						bgTint = col.Alpha(0.11)
					} else {
						bgTint = col.Alpha(0.055)
					}
				} else if dark {
					bgTint = tok.Elevated.Alpha(0.45)
				}

				box := ui.Row().Key("rich-quote:" + blkKey).Style(
					style.Width(style.Fill),
					style.Align(style.Stretch),
					style.Radius(float32(tok.ControlRadius)),
					style.Background(bgTint),
					style.Overflow(style.Clip),
				)
				if !readOnly {
					box.Style(style.Cursor(style.CursorText))
					box.OnClick(openRawEdit)
				}
				box.Children(func() {
					// Continuous unbroken 3px left bar spanning 100% of wrapped height!
					ui.Box().Style(style.Width(3), style.NoShrink(true), style.Background(col))
					ui.Column().Style(
						style.Grow(1),
						style.MinWidth(0),
						style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
						style.Gap(float32(tok.Spacing4)),
					).Children(func() {
						if ch.Kind == richBlockCallout && ch.CalloutKind != "emoji" {
							chevIcon := lucide.ChevronDown()
							if folded {
								chevIcon = lucide.ChevronRight()
							}
							labelCol := tok.TextMuted
							if ch.CalloutTone == "warning" || ch.CalloutTone == "danger" || ch.CalloutTone == "info" || ch.CalloutTone == "note" {
								labelCol = col
							}
							ui.Row().Style(
								style.Width(style.Fill),
								style.Wrap(true),
								style.Align(style.Center),
								style.Gap(float32(tok.Spacing8)),
							).Children(func() {
								foldBtn := ui.ButtonBase().Key("callout-fold:"+calloutKey).
									Style(
										style.Height(float32(tok.Spacing20)),
										style.Padding(0, float32(tok.Spacing4)),
										style.Radius(float32(tok.ControlRadius)),
										style.Background(style.Transparent),
										style.Hover(style.Background(col.Alpha(0.12))),
										style.NoShrink(true),
									).
									Label(typeLabel)
								foldBtn.Children(func() {
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										ui.Icon(chevIcon).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(labelCol))
										ui.Icon(icon).Style(style.Width(float32(tok.Spacing12)), style.Height(float32(tok.Spacing12)), style.TextColor(labelCol))
										ui.Text(typeLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(labelCol), style.SingleLine(true))
									})
								})
								foldBtn.OnClick(func() {
									if v.calloutFolded == nil {
										v.calloutFolded = map[string]bool{}
									}
									v.calloutFolded[calloutKey] = !folded
									v.calloutFoldGen++
									v.invalidate()
								})
								if ch.CustomTitle != "" {
									ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
										renderRichBlockInlineLine(tok, ch.CustomTitle, float32(tok.TextProse), tok.Text, false, openRichLink)
									})
								}
							})
						}
						if !folded {
							textCol := tok.Text
							if ch.Kind == richBlockQuote {
								textCol = tok.TextMuted
							}
							for _, bl := range ch.BodyLines {
								if strings.TrimSpace(bl) == "" {
									continue
								}
								renderRichBlockInlineLine(tok, bl, float32(tok.TextProse), textCol, false, openRichLink)
							}
						}
					})
				})

			case richBlockChecklist:
				ui.Column().Key("rich-chk-blk:" + blkKey).Style(
					style.Width(style.Fill),
					style.Gap(float32(tok.Spacing4)),
				).Children(func() {
					for itemIdx, it := range ch.CheckItems {
						itemIdx, it := itemIdx, it
						indentPx := float32(it.IndentLvl) * float32(tok.Spacing24)
						ui.Row().Key(fmt.Sprintf("rich-chk-row:%s:%d", blkKey, itemIdx)).Style(
							style.Width(style.Fill),
							style.Align(style.Start),
							style.Padding(0, 0, 0, indentPx),
							style.Gap(float32(tok.Spacing8)),
						).Children(func() {
							minBoxSz := float32(14)
							if v.MobileCompact {
								minBoxSz = 18
							}
							boxSz := float32(tok.Spacing12) + 2
							if boxSz < minBoxSz {
								boxSz = minBoxSz
							}
							chkAttrs := []style.Attr{
								style.Width(boxSz),
								style.Height(boxSz),
								style.Margin(float32(tok.Spacing4), 0, 0, 0),
								style.Radius(float32(tok.Spacing4)),
								style.NoShrink(true),
							}
							if it.Checked {
								chkAttrs = append(chkAttrs, style.Background(tok.Accent))
							} else {
								chkAttrs = append(chkAttrs, style.Background(tok.Surface), style.BorderWidth(1.5), style.BorderColor(tok.BorderStrong))
							}
							lbl := "未完成"
							if it.Checked {
								lbl = "已完成"
							}
							chkBtn := ui.ButtonBase().Key(fmt.Sprintf("rich-chk-box:%s:%d", blkKey, itemIdx)).
								Style(chkAttrs...).
								Label(lbl)
							chkBtn.DrawOver(func(p *ui.Painter, rect ui.Rect) {
								if it.Checked {
									var path ui.Path
									path.MoveTo(rect.X+rect.W*0.22, rect.Y+rect.H*0.52).
										LineTo(rect.X+rect.W*0.42, rect.Y+rect.H*0.72).
										LineTo(rect.X+rect.W*0.78, rect.Y+rect.H*0.30)
									p.StrokePath(&path, 1.75, tok.AccentText)
								}
							})
							if allowCheckToggle {
								chkBtn.OnClick(func() {
									if it.BoxRelOff < 0 || it.RawStart+it.BoxRelOff+3 > len(ch.Text) {
										return
									}
									absBox := it.RawStart + it.BoxRelOff
									repl := "[x]"
									if it.Checked {
										repl = "[ ]"
									}
									nextChunk := ch.Text[:absBox] + repl + ch.Text[absBox+3:]
									subCommit(nextChunk)
									v.invalidate()
								})
							}
							textWrap := ui.Box().Style(style.Grow(1), style.MinWidth(0))
							if !readOnly {
								textWrap.Style(style.Cursor(style.CursorText))
								textWrap.OnClick(openRawEdit)
							}
							textCol := tok.Text
							if it.Checked {
								textCol = tok.TextMuted
							}
							textWrap.Children(func() {
								renderRichBlockInlineLine(tok, it.Body, float32(tok.TextProse), textCol, it.Checked, openRichLink)
							})
						})
					}
				})
			}
		}
	})
}
