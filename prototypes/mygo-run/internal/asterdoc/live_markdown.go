package asterdoc

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
	plateui "asterlab-mygo-prototype/internal/uikit/plate"
)

// PantryMentionItem summarizes one Pantry reagent or biosample exposed in inline `@` completions.
type PantryMentionItem struct {
	ID        string
	Name      string
	LabelCode string
	Location  string
	ItemType  string // "reagent" | "biosample"
	Status    string // "" | "normal" | "near_expiry" | "expired" | "exhausted"
}

// SlashCommandItem represents one host-registered command exposed in Live Preview `/`
// menus, inter-block `+` menus, and mobile insert drawers (populated from astercmd.Registry).
type SlashCommandItem struct {
	CommandID   string
	Label       string
	Detail      string
	Slash       string
	Kind        string
	Preset      string
	SearchTerms string
}

type liveEditorEntry struct {
	state              *editor.State
	syncedText         string
	lastOwnedSource    string
	lastVersion        uint64
	lastActiveLn       int
	lastFocused        bool
	lastDark           bool
	lastReadOnly       bool
	lastDocHash        uint64
	lastDocOffset      int
	lastCompletionVer  uint64
	lastCalloutFoldGen uint64
	lastLabMode        bool
	dismissedSlashVer  uint64
	toolbarSlashStart  int
	toolbarSlashLen    int
	toolbarSlashActive bool
	wasFocused         bool
	docOffset          int
	baseRepls          []editor.Replacement
	lastNLTextSig      string
	sparkDocSrc        string
	sparkBufVer        uint64
	sparkLineIdx       int
	sparkHasSug        bool
	sparkSug           *NLSuggestion
	stepID             string
	onCommit           func(nextText string) (ownedSource string)
}

var (
	reMDHeading       = regexp.MustCompile(`^(#{1,4})([ \t]+)`)
	reMDCalloutHeader = regexp.MustCompile(`(?i)^[ \t]*>[ \t]*\[!(note|tip|info|warning|caution|important|danger|check|todo)\]([+-])?[ \t]*(.*)$`)
	reMDEmojiCallout  = regexp.MustCompile(`^[ \t]*>[ \t]*(⚠️|⚠|💡|📌|❗|ℹ️|ℹ|✅)[ \t]*`)
	reMDBlockquote    = regexp.MustCompile(`^[ \t]*>[ \t]?`)
	reMDTask          = regexp.MustCompile(`^([ \t]*)([-*+][ \t]+)\[([ xX])\]`)
	reMDBullet        = regexp.MustCompile(`^([ \t]*)([-*+])([ \t]+)`)
	reMDBold          = regexp.MustCompile(`\*\*([^*\r\n]+?)\*\*`)
	reMDItalic        = regexp.MustCompile(`(?:^|[^*])\*([^*\r\n]+?)\*(?:[^*]|$)`)
	reMDCode          = regexp.MustCompile("`([^`\r\n]+?)`")
	reMDStrike        = regexp.MustCompile(`~~([^~\r\n]+?)~~`)
	reWikiBracket     = regexp.MustCompile(`(!?)\[\[([^\]|\r\n]+?)(?:\|([^\]\r\n]*))?\]\]`)
	reMDInlineMention = regexp.MustCompile(`\[@([^\]\r\n]+)\]\((asterlab://pantry\?code=[^)\r\n]+|#[A-Za-z0-9_.:-]+)\)`)
	reMDFootnoteRef   = regexp.MustCompile(`\[\^([^\s\]\r\n]+)\]`)
	reMDDisplayMath   = regexp.MustCompile(`^\s*\$\$(.+?)\$\$\s*$`)
	reMDInlineMath    = regexp.MustCompile(`\$([^\$\r\n]+?)\$`)
	rePlainSciPower   = regexp.MustCompile(`\b(?:10|[a-zA-Z]{1,3})\^(?:\{[+-]?[0-9a-zA-Z]+\}|[+-]?[0-9]+)`)
)

func liveEditorTheme(t *ui.Theme, tok theme.Tokens) *editor.Theme {
	ct := editor.DefaultTheme(t)
	ct.Background = tok.Canvas
	ct.Text = tok.Text
	ct.Cursor = tok.Accent
	ct.Selection = tok.Accent.Alpha(0.22)
	ct.InactiveSelection = tok.Accent.Alpha(0.12)
	ct.ActiveLine = style.Transparent
	ct.Error = tok.Danger
	ct.Warning = tok.Warning
	ct.Info = tok.Accent
	ct.Hint = tok.TextMuted
	ct.Tokens[editor.TokenHeading] = editor.TokenStyle{Color: tok.Text, Bold: true}
	ct.Tokens[editor.TokenStrong] = editor.TokenStyle{Color: tok.Text, Bold: true}
	ct.Tokens[editor.TokenEmphasis] = editor.TokenStyle{Color: tok.Text, Italic: true}
	ct.Tokens[editor.TokenLink] = editor.TokenStyle{Color: tok.Accent}
	ct.Tokens[editor.TokenCode] = editor.TokenStyle{Color: tok.Accent}
	ct.Tokens[editor.TokenComment] = editor.TokenStyle{Color: tok.TextMuted}
	return ct
}

// ShouldTriggerSlashAt reports whether a `/` completion menu should open at cursor offset
// in text. It triggers ONLY at the beginning of a line (optional leading whitespace) followed
// by `/` and word/query characters — never inside `1/1000`, file paths, URLs, or code.
func ShouldTriggerSlashAt(text string, cursor int) (startOff int, query string, ok bool) {
	if cursor <= 0 || cursor > len(text) {
		return 0, "", false
	}
	lineStart := strings.LastIndexByte(text[:cursor], '\n') + 1
	before := text[lineStart:cursor]
	trimmedLeft := strings.TrimLeft(before, " \t")
	if !strings.HasPrefix(trimmedLeft, "/") {
		return 0, "", false
	}
	slashIdx := lineStart + (len(before) - len(trimmedLeft))
	q := text[slashIdx+1 : cursor]
	// Reject path-like or numeric-like strings containing another '/' or whitespace
	if strings.ContainsAny(q, "/ \t\\:") {
		return 0, "", false
	}
	return slashIdx, q, true
}

type liveFootnoteHooks struct {
	doc        *FootnoteDoc
	showSide   bool
	editable   bool
	onHover    func(id string)
	isActiveFN func(id string) bool
	isPopOpen  func(id string) bool
	setPopOpen func(id string, open bool)
	onClickFN  func(id string)
	renderPop  func(c *ui.Context, tok theme.Tokens, fn FootnoteEntry, editable bool)
}

type liveCalloutHooks struct {
	labMode       bool
	dark          bool
	isFolded      func(key, foldMod, tone string) bool
	onToggleFold  func(key string, nextFolded bool)
	onToggleTimer func(moduleID string)
}

// ComputeLivePreviewDecorations builds MyGo editor LineStyles, Replacements, and Diagnostics
// for Obsidian-style Live Preview: non-active lines hide Markdown syntax markers, render
// headings at display sizes, replace `- [ ]`/`- [x]` with interactive native checkboxes, and
// replace `{@...}` scientific relation blocks with interactive chips; the active cursor line
// reveals raw Markdown syntax for frictionless editing.
func ComputeLivePreviewDecorations(
	text string,
	activeLine int,
	focused bool,
	t *ui.Theme,
	tok theme.Tokens,
	doc *Document,
	docOffset int,
	allowCheckToggle bool,
	onToggleCheck func(start, end int, checked bool),
	onClickTarget func(objID, sub string),
) (styles []editor.LineStyle, repls []editor.Replacement, diags []editor.Diagnostic) {
	return computeLivePreviewDecorationsFull(text, activeLine, focused, t, tok, doc, docOffset, allowCheckToggle, nil, nil, nil, onToggleCheck, onClickTarget, nil, nil)
}

func computeLivePreviewDecorationsFull(
	text string,
	activeLine int,
	focused bool,
	t *ui.Theme,
	tok theme.Tokens,
	doc *Document,
	docOffset int,
	allowCheckToggle bool,
	pantryByKey map[string]PantryMentionItem,
	fnHooks *liveFootnoteHooks,
	calloutHooks *liveCalloutHooks,
	onToggleCheck func(start, end int, checked bool),
	onClickTarget func(objID, sub string),
	onLocatePantry func(code string),
	onOpenVault func(relPath string),
) (styles []editor.LineStyle, repls []editor.Replacement, diags []editor.Diagnostic) {
	fontFamily := "sans-serif"
	if t != nil && t.Font != "" {
		fontFamily = t.Font
	}
	lines := strings.SplitAfter(text, "\n")
	lineStart := 0
	inCodeFence := false
	fenceTicks := 0
	inFootnoteDef := false
	activeCalloutTone := ""
	activeCalloutFolded := false

	calloutEndLine := map[int]int{}
	{
		curHdr := -1
		scanFence := false
		scanTicks := 0
		for li, rl := range lines {
			lt := strings.TrimRight(rl, "\r\n")
			tr := strings.TrimSpace(lt)
			if !scanFence {
				if tk := countLeadingBackticks(tr); tk >= 3 {
					scanFence = true
					scanTicks = tk
					curHdr = -1
					continue
				}
			} else {
				if isClosingBacktickFence(tr, scanTicks) {
					scanFence = false
					scanTicks = 0
				}
				continue
			}
			if reMDCalloutHeader.FindStringSubmatchIndex(lt) != nil {
				curHdr = li
				calloutEndLine[curHdr] = li
			} else if curHdr >= 0 && reMDBlockquote.FindStringSubmatchIndex(lt) != nil {
				calloutEndLine[curHdr] = li
			} else {
				curHdr = -1
			}
		}
	}

	var resolvedAll []ResolvedRelation
	var stepTree *StepTree
	usedAnchors := map[string]bool{}
	if doc != nil {
		resolvedAll = CachedResolveRelations(doc)
		stepTree = CachedParseStepTree(doc.Source, doc, -1)
		flatMods, _ := flattenModules(doc.Modules)
		for _, fm := range flatMods {
			if fm.Kind == "timer" && strings.EqualFold(textValue(fm.Data, "mode"), "window") {
				if anc := strings.TrimSpace(strings.TrimPrefix(textValue(fm.Data, "anchor"), "#")); anc != "" {
					usedAnchors[anc] = true
				}
			}
		}
	}
	resolvedBySpan := make(map[int]ResolvedRelation, len(resolvedAll))
	for _, rr := range resolvedAll {
		if rr.SourceKind == "inline" {
			resolvedBySpan[rr.SpanStart] = rr
		}
	}

	for lineIdx, rawLine := range lines {
		lineText := strings.TrimRight(rawLine, "\r\n")
		trimmed := strings.TrimSpace(lineText)
		isActive := focused && lineIdx == activeLine

		if !inCodeFence {
			if ticks := countLeadingBackticks(trimmed); ticks >= 3 {
				inCodeFence = true
				fenceTicks = ticks
				lineStart += len(rawLine)
				continue
			}
		} else {
			if isClosingBacktickFence(trimmed, fenceTicks) {
				inCodeFence = false
				fenceTicks = 0
			}
			lineStart += len(rawLine)
			continue
		}

		// 1a. AsterML orthogonal hierarchical step header (`#@ 主步骤` / `##@ 子步骤`)
		if hs, isStep := ParseHeadingStepLine(lineText); isStep {
			var sn *StepNode
			if stepTree != nil {
				sn = stepTree.ByLineStart[docOffset+lineStart]
			}
			isMainStep := sn == nil || sn.Depth == 0
			fSize := float32(tok.TextSection)
			lh := float32(1.48)
			weight := 600
			if isMainStep {
				fSize = float32(tok.TextSection) + 2
				lh = 1.56
				weight = 700
			}
			styles = append(styles, editor.LineStyle{
				Line:       lineIdx,
				Font:       ui.Font{Family: fontFamily, Size: fSize, Weight: weight},
				LineHeight: lh,
			})
			if !isActive {
				pillLabel := "STEP 1"
				if sn != nil {
					if sn.Depth == 0 {
						pillLabel = "STEP " + sn.Number
					} else {
						pillLabel = sn.Number
					}
				}
				// Hide redundant manual numbering like "1. " or "01 " right after "#@ " on non-active lines
				// so users never see double numbering ("STEP 1  1.") while preserving raw source when editing.
				pillEnd := lineStart + hs.PrefixEnd
				if hs.PrefixEnd < len(lineText) {
					pillEnd += LeadingStepNumberPrefixLen(lineText[hs.PrefixEnd:])
				}
				if isMainStep {
					// Scheme B Mainline Stage Header Pill: accent-tinted badge with 3px bold left stripe
					pillW := estimateStepPillWidth(pillLabel, float32(tok.TextMeta)) + float32(tok.Spacing8)
					repls = append(repls, editor.Replacement{
						Start: lineStart,
						End:   pillEnd,
						Width: pillW,
						Label: pillLabel,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Row().AlignItems(style.Center).Justify(style.Start).Padding(0, float32(tok.Spacing8), 0, 0).Children(func() {
								// TODO(mygo 1.0): .Height(float32(tok.Spacing24)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Height(float32(tok.Spacing24)), style.Align(style.Center), style.AlignSelf(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.32)), style.Overflow(style.Clip)).Children(func() {
									// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(style.Width(3), style.Height(style.Fill), style.Background(tok.Accent))
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Padding(0, float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(pillLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
									})
								})
							})
						},
					})
				} else {
					// Scheme B2 Sub-Step Header Pill: crisp quiet muted number pill (continuous rail is drawn by container!)
					pillW := estimateStepPillWidth(pillLabel, float32(tok.TextMeta))
					repls = append(repls, editor.Replacement{
						Start: lineStart,
						End:   pillEnd,
						Width: pillW,
						Label: pillLabel,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Row().AlignItems(style.Center).Justify(style.Start).Padding(0, float32(tok.Spacing8), 0, 0).Children(func() {
								// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing8) * 0.85) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(tok.BorderStrong.Alpha(0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Height(float32(tok.Spacing24)-4), style.Padding(0, float32(tok.Spacing8)*0.85), style.Align(style.Center), style.AlignSelf(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderStrong.Alpha(0.7))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(pillLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
								})
							})
						},
					})
				}
				if hs.AttrStart >= 0 && hs.AttrEnd > hs.AttrStart {
					// UI-02: Only surface step time anchors when an active window timer references it;
					// otherwise hide raw `{#t0}` syntax cleanly so headings stay focused for bench scientists.
					if hs.Anchor != "" && usedAnchors[hs.Anchor] {
						attrChip := "T₀ 起点"
						if !strings.EqualFold(hs.Anchor, "t0") {
							attrChip = strings.ToUpper(hs.Anchor) + " 锚点"
						}
						aW := estimateStepPillWidth(attrChip, float32(tok.TextMeta)) + float32(tok.Spacing4)
						repls = append(repls, editor.Replacement{
							Start: lineStart + hs.AttrStart,
							End:   lineStart + hs.AttrEnd,
							Width: aW,
							Label: attrChip,
							Content: func(e ui.Element, r editor.Replacement) {
								e.Row().AlignItems(style.Center).Padding(0, 0, 0, float32(tok.Spacing4)).Children(func() {
									// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing8) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Height(float32(tok.Spacing24)-4), style.Padding(0, float32(tok.Spacing8)*0.75), style.Align(style.Center), style.AlignSelf(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.28))).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(attrChip).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
									})
								})
							},
						})
					} else if hs.Optional {
						attrChip := "可选"
						aW := estimateStepPillWidth(attrChip, float32(tok.TextMeta)) + float32(tok.Spacing4)
						repls = append(repls, editor.Replacement{
							Start: lineStart + hs.AttrStart,
							End:   lineStart + hs.AttrEnd,
							Width: aW,
							Label: attrChip,
							Content: func(e ui.Element, r editor.Replacement) {
								e.Row().AlignItems(style.Center).Padding(0, 0, 0, float32(tok.Spacing4)).Children(func() {
									// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing8) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Height(float32(tok.Spacing24)-4), style.Padding(0, float32(tok.Spacing8)*0.75), style.Align(style.Center), style.AlignSelf(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border)).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(attrChip).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
									})
								})
							},
						})
					} else {
						repls = append(repls, editor.Replacement{
							Start: lineStart + hs.AttrStart,
							End:   lineStart + hs.AttrEnd,
						})
					}
				}
			}
			lineStart += len(rawLine)
			continue
		}

		// 1a-math. Standalone display LaTeX block (`$$ ... $$`) -> Obsidian-style rendered math block
		if m := reMDDisplayMath.FindStringSubmatchIndex(lineText); m != nil && !isActive {
			expr := strings.TrimSpace(lineText[m[2]:m[3]])
			if expr != "" {
				pretty := formatLatexInlinePretty(expr)
				parsedNode, pErr := ParseLatexMath(expr)
				mathW := max(estimateChipWidth(pretty, float32(tok.TextBody)+1)+float32(tok.Spacing24), float32(tok.Spacing48)*4)
				styles = append(styles, editor.LineStyle{
					Line:       lineIdx,
					Font:       ui.Font{Family: fontFamily, Size: float32(tok.TextBody) + 2, Weight: 500},
					LineHeight: 1.9,
				})
				repls = append(repls, editor.Replacement{
					Start: lineStart + m[0],
					End:   lineStart + m[1],
					Width: mathW,
					Label: pretty,
					Content: func(e ui.Element, r editor.Replacement) {
						e.Row().AlignItems(style.Center).Justify(style.Center).Padding(float32(tok.Spacing4), float32(tok.Spacing12)).
							Radius(float32(tok.ControlRadius)).Background(tok.Elevated.Alpha(0.75)).Border(1, tok.Border.Alpha(0.7)).Children(func() {
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if pErr == nil && parsedNode != nil {
								RenderMathNode(tok, parsedNode, float32(tok.TextBody)+1, tok.Text)
							} else {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody) + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(pretty).Style(style.FontSize(float32(tok.TextBody)+1), style.Italic(true), style.TextColor(tok.Text), style.SingleLine(true))
							}
						})
					},
				})
				lineStart += len(rawLine)
				continue
			}
		}

		// 1a-fndef. Markdown footnote definition lines (`[^1]: ...` + indented continuation)
		if reFootnoteDefLine.FindStringIndex(lineText) != nil {
			inFootnoteDef = true
			if !isActive {
				styles = append(styles, editor.LineStyle{
					Line:       lineIdx,
					Font:       ui.Font{Family: fontFamily, Size: 1},
					LineHeight: 0.01,
				})
				repls = append(repls, editor.Replacement{
					Start: lineStart,
					End:   lineStart + len(lineText),
					Text:  "",
				})
			}
			lineStart += len(rawLine)
			continue
		}
		if inFootnoteDef && (strings.HasPrefix(lineText, "  ") || strings.HasPrefix(lineText, "\t")) {
			if !isActive {
				styles = append(styles, editor.LineStyle{
					Line:       lineIdx,
					Font:       ui.Font{Family: fontFamily, Size: 1},
					LineHeight: 0.01,
				})
				repls = append(repls, editor.Replacement{
					Start: lineStart,
					End:   lineStart + len(lineText),
					Text:  "",
				})
			}
			lineStart += len(rawLine)
			continue
		}
		inFootnoteDef = false

		// 1a-hr. Thematic break (`---`) -> sleek horizontal divider closing preceding step cleanly
		if reThematicBreakLine.MatchString(lineText) && !isActive {
			repls = append(repls, editor.Replacement{
				Start: lineStart,
				End:   lineStart + len(lineText),
				Width: float32(tok.Spacing48) * 10,
				Label: "分隔线",
				Content: func(e ui.Element, r editor.Replacement) {
					e.Row().FillWidth().AlignItems(style.Center).Children(func() {
						// TODO(mygo 1.0): .Background(tok.Border.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border.Alpha(0.75)))
					})
				},
			})
			lineStart += len(rawLine)
			continue
		}

		// 1b. Plain Headings (# .. ####) -> Editorial typographic scale + crisp breathing
		if m := reMDHeading.FindStringSubmatchIndex(lineText); m != nil {
			level := m[3] - m[2]
			var fSize float32
			var lh float32 = 1.45
			switch level {
			case 1:
				fSize = float32(tok.TextPage)
				lh = 1.5
			case 2:
				fSize = float32(tok.TextSection) + 2
				lh = 1.48
			case 3:
				fSize = float32(tok.TextSection)
				lh = 1.45
			default:
				fSize = float32(tok.TextBody) + 0.5
				lh = 1.45
			}
			styles = append(styles, editor.LineStyle{
				Line:       lineIdx,
				Font:       ui.Font{Family: fontFamily, Size: fSize, Weight: 700},
				LineHeight: lh,
			})
			if !isActive {
				repls = append(repls, editor.Replacement{
					Start: lineStart + m[0],
					End:   lineStart + m[1],
				})
			}
		}

		// 2-quote. UI-01: Obsidian Callouts (`> [!warning]`, `> [!note]-`, `> ⚠️ ...`) & crisp blockquotes (`> ...`)
		if cm := reMDCalloutHeader.FindStringSubmatchIndex(lineText); cm != nil {
			kindKey := strings.ToLower(lineText[cm[2]:cm[3]])
			foldMod := ""
			if cm[4] >= 0 && cm[5] > cm[4] {
				foldMod = lineText[cm[4]:cm[5]]
			}
			activeCalloutTone = calloutToneFromKeyword(kindKey)
			calloutKey := fmt.Sprintf("%d:%s", docOffset+lineStart, kindKey)
			folded := false
			if calloutHooks != nil && calloutHooks.isFolded != nil {
				folded = calloutHooks.isFolded(calloutKey, foldMod, activeCalloutTone)
			} else if foldMod == "-" {
				folded = true
			}
			if focused {
				if endLn, ok := calloutEndLine[lineIdx]; ok && activeLine >= lineIdx && activeLine <= endLn {
					folded = false
				}
			}
			activeCalloutFolded = folded
			if !isActive {
				titleTail := strings.TrimSpace(lineText[cm[6]:cm[7]])
				col, icon, label := calloutVisualMeta(tok, activeCalloutTone)
				prefixEnd := cm[6]
				if titleTail == "" {
					prefixEnd = cm[1]
				}
				labelW := estimateChipWidth(label, float32(tok.TextMeta))
				badgeW := labelW + float32(tok.Spacing32) + float32(tok.Spacing12)
				if titleTail == "" {
					badgeW += float32(tok.Spacing8)
				}
				chevIcon := lucide.ChevronDown()
				if folded {
					chevIcon = lucide.ChevronRight()
				}
				repls = append(repls, editor.Replacement{
					Start:       lineStart + cm[0],
					End:         lineStart + prefixEnd,
					Width:       badgeW,
					Label:       label,
					Interactive: calloutHooks != nil && calloutHooks.onToggleFold != nil,
					Content: func(e ui.Element, r editor.Replacement) {
						e.Row().AlignItems(style.Center).Padding(0, float32(tok.Spacing4), 0, 0).Gap(float32(tok.Spacing4)).Children(func() {
							// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(2), style.Height(float32(tok.Spacing24)-4), style.Radius(float32(tok.PillRadius)), style.Background(col))
							labelCol := tok.TextMuted
							if activeCalloutTone == "warning" || activeCalloutTone == "danger" {
								labelCol = col
							}
							// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							pillBtn := ui.ButtonBase().Key("callout-fold:"+calloutKey).
								Style(style.Height(float32(tok.Spacing24)-4), style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(style.Transparent)).
								Label(label)
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if pillBtn.Hovered() {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								pillBtn.Background(col.Alpha(0.10))
							}
							pillBtn.Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
									// TODO(mygo 1.0): .TextColor(labelCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(chevIcon).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(labelCol))
									// TODO(mygo 1.0): .TextColor(labelCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(icon).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(labelCol))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(labelCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(labelCol), style.SingleLine(true))
								})
							})
							// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
							if pillBtn.Clicked() && calloutHooks != nil && calloutHooks.onToggleFold != nil {
								calloutHooks.onToggleFold(calloutKey, !folded)
							}
						})
					},
				})
			}
		} else if em := reMDEmojiCallout.FindStringSubmatchIndex(lineText); em != nil {
			emTok := lineText[em[2]:em[3]]
			activeCalloutTone = calloutToneFromEmoji(emTok)
			activeCalloutFolded = false
			if !isActive {
				col, icon, _ := calloutVisualMeta(tok, activeCalloutTone)
				repls = append(repls, editor.Replacement{
					Start: lineStart + em[0],
					End:   lineStart + em[1],
					Width: float32(tok.Spacing24) + float32(tok.Spacing4),
					Label: activeCalloutTone,
					Content: func(e ui.Element, r editor.Replacement) {
						e.Row().AlignItems(style.Center).Padding(0, float32(tok.Spacing4), 0, 0).Gap(float32(tok.Spacing4)).Children(func() {
							// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(3), style.Height(float32(tok.Spacing24)-4), style.Radius(float32(tok.PillRadius)), style.Background(col))
							// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(icon).Size(float32(tok.Spacing12)+2, float32(tok.Spacing12)+2).Style(style.TextColor(col))
						})
					},
				})
			}
		} else if bm := reMDBlockquote.FindStringSubmatchIndex(lineText); bm != nil {
			if activeCalloutTone == "" {
				activeCalloutTone = "quote"
			}
			if !isActive {
				if activeCalloutFolded {
					styles = append(styles, editor.LineStyle{
						Line:       lineIdx,
						Font:       ui.Font{Family: fontFamily, Size: 1},
						LineHeight: 0.01,
					})
					repls = append(repls, editor.Replacement{
						Start: lineStart,
						End:   lineStart + len(lineText),
						Text:  "",
					})
				} else {
					col, _, _ := calloutVisualMeta(tok, activeCalloutTone)
					repls = append(repls, editor.Replacement{
						Start: lineStart + bm[0],
						End:   lineStart + bm[1],
						Width: float32(tok.Spacing12),
						Content: func(e ui.Element, r editor.Replacement) {
							e.Row().AlignItems(style.Center).Children(func() {
								// TODO(mygo 1.0): .Height(float32(tok.Spacing24) - 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(col.Alpha(0.8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(3), style.Height(float32(tok.Spacing24)-4), style.Radius(float32(tok.PillRadius)), style.Background(col.Alpha(0.8)))
							})
						},
					})
				}
			}
		} else {
			activeCalloutTone = ""
			activeCalloutFolded = false
		}

		// 2. Task list `- [ ]` / `- [x]` -> Sleek 14x14 optically-centered checkbox + true multi-level indent (UI-04a)
		if m := reMDTask.FindStringSubmatchIndex(lineText); m != nil {
			if !isActive {
				indentLvl := listIndentLevel(lineText[m[2]:m[3]])
				indentPx := float32(indentLvl) * float32(tok.Spacing24)
				checked := lineText[m[6]:m[7]] != " "
				boxStart := lineStart + m[0]
				boxEnd := lineStart + m[1]
				repls = append(repls, editor.Replacement{
					Start:       boxStart,
					End:         boxEnd,
					Width:       indentPx + float32(tok.Spacing24) - 2,
					Interactive: allowCheckToggle,
					Label:       map[bool]string{true: "已完成", false: "未完成"}[checked],
					Content: func(e ui.Element, r editor.Replacement) {
						e.Row().AlignItems(style.Center).Justify(style.Start).Padding(0, float32(tok.Spacing4), 0, indentPx).Children(func() {
							boxSz := float32(tok.Spacing12) + 2 // crisp 14dp optical checkbox matching 14dp body text
							// TODO(mygo 1.0): .Radius(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							chkEl := ui.ButtonBase().Size(boxSz, boxSz).Style(style.Radius(float32(tok.Spacing4)), style.AlignSelf(style.Center)).KeepFocus().Label(r.Label)
							if checked {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								chkEl.Background(tok.Accent)
							} else {
								// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								chkEl.Background(tok.Surface).Border(1.5, tok.BorderStrong)
							}
							chkEl.DrawOver(func(p *ui.Painter, rect ui.Rect) {
								if checked {
									var path ui.Path
									path.MoveTo(rect.X+rect.W*0.22, rect.Y+rect.H*0.52).
										LineTo(rect.X+rect.W*0.42, rect.Y+rect.H*0.72).
										LineTo(rect.X+rect.W*0.78, rect.Y+rect.H*0.30)
									p.StrokePath(&path, 1.75, tok.AccentText)
								}
							})
							// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
							if allowCheckToggle && onToggleCheck != nil && chkEl.Clicked() {
								onToggleCheck(r.Start, r.End, !checked)
							}
						})
					},
				})
			}
		} else if m := reMDBullet.FindStringSubmatchIndex(lineText); m != nil && !isActive {
			// UI-04a: Bullet `- ` with real visual nesting indentation (`24px`/level) + crisp dot
			indentLvl := listIndentLevel(lineText[m[2]:m[3]])
			if indentLvl > 0 {
				indentPx := float32(indentLvl) * float32(tok.Spacing24)
				glyph := "•"
				if indentLvl >= 2 {
					glyph = "◦"
				}
				repls = append(repls, editor.Replacement{
					Start: lineStart + m[0],
					End:   lineStart + m[1],
					Width: indentPx + float32(tok.Spacing16),
					Label: glyph,
					Content: func(e ui.Element, r editor.Replacement) {
						e.Row().AlignItems(style.Center).Padding(0, float32(tok.Spacing4), 0, indentPx).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(glyph).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
						})
					},
				})
			} else {
				repls = append(repls, editor.Replacement{
					Start: lineStart + m[4],
					End:   lineStart + m[5],
					Text:  "•",
					Color: tok.Accent,
				})
			}
		} else if om := reStepOrderedLine.FindStringSubmatchIndex(lineText); om != nil && !isActive {
			// Clean tabular accent number for ordered list items `1. `
			numTok := strings.TrimSpace(lineText[:om[2]])
			repls = append(repls, editor.Replacement{
				Start: lineStart,
				End:   lineStart + om[2],
				Width: float32(tok.Spacing24),
				Label: numTok,
				Content: func(e ui.Element, r editor.Replacement) {
					e.Row().AlignItems(style.Center).Justify(style.Start).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(numTok).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
					})
				},
			})
		}

		// 3. Inline Markdown syntax hiding on non-active lines (**bold**, `code`, ~~strike~~, *italic*)
		if !isActive {
			for _, m := range reMDBold.FindAllStringSubmatchIndex(lineText, -1) {
				repls = append(repls,
					editor.Replacement{Start: lineStart + m[0], End: lineStart + m[0] + 2},
					editor.Replacement{Start: lineStart + m[1] - 2, End: lineStart + m[1]},
				)
			}
			for _, m := range reMDStrike.FindAllStringSubmatchIndex(lineText, -1) {
				repls = append(repls,
					editor.Replacement{Start: lineStart + m[0], End: lineStart + m[0] + 2},
					editor.Replacement{Start: lineStart + m[1] - 2, End: lineStart + m[1]},
				)
			}
			for _, m := range reMDCode.FindAllStringSubmatchIndex(lineText, -1) {
				repls = append(repls,
					editor.Replacement{Start: lineStart + m[0], End: lineStart + m[0] + 1},
					editor.Replacement{Start: lineStart + m[1] - 1, End: lineStart + m[1]},
				)
			}
			for _, m := range reMDItalic.FindAllStringSubmatchIndex(lineText, -1) {
				// m[2]..m[3] is the inner text; '*' sits immediately before m[2] and after m[3]
				if m[2] > 0 && m[3] < len(lineText) {
					repls = append(repls,
						editor.Replacement{Start: lineStart + m[2] - 1, End: lineStart + m[2]},
						editor.Replacement{Start: lineStart + m[3], End: lineStart + m[3] + 1},
					)
				}
			}
			codeSpans := reMDCode.FindAllStringSubmatchIndex(lineText, -1)
			inCodeSpan := func(pos int) bool {
				for _, cs := range codeSpans {
					if pos >= cs[0] && pos < cs[1] {
						return true
					}
				}
				return false
			}
			for _, m := range reWikiBracket.FindAllStringSubmatchIndex(lineText, -1) {
				if inCodeSpan(m[0]) {
					continue
				}
				isEmbed := m[2] >= 0 && m[3] > m[2]
				target := strings.TrimSpace(lineText[m[4]:m[5]])
				disp := target
				if m[6] >= 0 && strings.TrimSpace(lineText[m[6]:m[7]]) != "" {
					disp = strings.TrimSpace(lineText[m[6]:m[7]])
				} else if !isEmbed {
					disp = strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
				}
				if !isEmbed && onOpenVault != nil && target != "" {
					docRel := target
					pillLabel := firstNonEmpty(disp, target)
					pillW := estimateInlinePillWidth(pillLabel, float32(tok.TextMeta), true)
					repls = append(repls, editor.Replacement{
						Start:       lineStart + m[0],
						End:         lineStart + m[1],
						Width:       pillW,
						Interactive: true,
						Label:       pillLabel,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Row().AlignItems(style.Center).Children(func() {
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing8) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.AccentSoftBg.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								pill := ui.ButtonBase().
									Style(style.Padding(0, float32(tok.Spacing8)*0.75), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg.Alpha(0.55)), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.28))).
									KeepFocus().Label(pillLabel)
								pill.Children(func() {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(lucide.FileText()).Size(float32(tok.TextMeta), float32(tok.TextMeta)).Style(style.TextColor(tok.Accent))
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(pillLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
									})
								})
								components.Tooltip(pill, "打开实验文档："+docRel)
								pill.OnClick(func() {
									onOpenVault(docRel)
								})
							})
						},
					})
					continue
				}
				// Hide `[[` and `]]` (and leading `!` if inline)
				openEnd := m[4]
				closeStart := m[5]
				if m[6] >= 0 {
					// Keep alias display if present
					openEnd = m[6]
					closeStart = m[7]
				}
				repls = append(repls,
					editor.Replacement{Start: lineStart + m[0], End: lineStart + openEnd},
					editor.Replacement{Start: lineStart + closeStart, End: lineStart + m[1]},
				)
			}
			for _, m := range reMDInlineMention.FindAllStringSubmatchIndex(lineText, -1) {
				if inCodeSpan(m[0]) || (m[1] < len(lineText) && lineText[m[1]] == '{') {
					continue
				}
				rawLabel := strings.TrimSpace(lineText[m[2]:m[3]])
				href := strings.TrimSpace(lineText[m[4]:m[5]])
				if rawLabel == "" || href == "" {
					continue
				}
				if strings.HasPrefix(href, "asterlab://pantry?code=") {
					rawCode := strings.TrimPrefix(href, "asterlab://pantry?code=")
					if dec, err := url.QueryUnescape(rawCode); err == nil && dec != "" {
						rawCode = dec
					}
					pInfo, hasInfo := pantryByKey[rawCode]
					if !hasInfo {
						pInfo, hasInfo = pantryByKey[rawLabel]
					}
					bgCol := tok.AccentSoftBg.Alpha(0.62)
					fgCol := tok.Accent
					bdCol := tok.Accent.Alpha(0.30)
					icon := lucide.FlaskConical()
					tip := "点击在储藏室中定位"
					if hasInfo {
						if pInfo.ItemType == "biosample" {
							icon = lucide.Snowflake()
						}
						switch pInfo.Status {
						case "expired":
							bgCol = tok.DangerBg
							fgCol = tok.DangerText
							bdCol = tok.Danger.Alpha(0.45)
							tip = "已过期 · "
						case "near_expiry", "exhausted":
							bgCol = tok.WarningBg
							fgCol = tok.WarningText
							bdCol = tok.Warning.Alpha(0.45)
							tip = "临期/余量不足 · "
						default:
							tip = ""
						}
						if pInfo.Location != "" {
							tip += pInfo.Location + " · 点击定位储藏室"
						} else {
							tip += "点击定位储藏室"
						}
					}
					chipLabel := "@" + rawLabel
					chipW := estimateInlinePillWidth(rawLabel, float32(tok.TextMeta), true)
					codeCapture := rawCode
					repls = append(repls, editor.Replacement{
						Start:       lineStart + m[0],
						End:         lineStart + m[1],
						Width:       chipW,
						Interactive: true,
						Label:       chipLabel,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Row().AlignItems(style.Center).Children(func() {
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing8) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(bgCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(bdCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								pill := ui.ButtonBase().
									Style(style.Padding(0, float32(tok.Spacing8)*0.75), style.Radius(float32(tok.ControlRadius)), style.Background(bgCol), style.BorderWidth(1), style.BorderColor(bdCol)).
									KeepFocus().Label(chipLabel)
								pill.Children(func() {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										// TODO(mygo 1.0): .TextColor(fgCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(icon).Size(float32(tok.TextMeta), float32(tok.TextMeta)).Style(style.TextColor(fgCol))
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(fgCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(rawLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fgCol), style.SingleLine(true))
									})
								})
								components.Tooltip(pill, tip)
								// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
								if pill.Clicked() && onLocatePantry != nil {
									onLocatePantry(codeCapture)
								}
							})
						},
					})
				} else if strings.HasPrefix(href, "#") {
					objID := strings.TrimSpace(strings.TrimPrefix(href, "#"))
					chipLabel := "@" + rawLabel
					chipW := estimateInlinePillWidth(rawLabel, float32(tok.TextMeta), true)
					repls = append(repls, editor.Replacement{
						Start:       lineStart + m[0],
						End:         lineStart + m[1],
						Width:       chipW,
						Interactive: true,
						Label:       chipLabel,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Row().AlignItems(style.Center).Children(func() {
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing8) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.AccentSoftBg.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								pill := ui.ButtonBase().
									Style(style.Padding(0, float32(tok.Spacing8)*0.75), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg.Alpha(0.55)), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.28))).
									KeepFocus().Label(chipLabel)
								pill.Children(func() {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(lucide.Link2()).Size(float32(tok.TextMeta), float32(tok.TextMeta)).Style(style.TextColor(tok.Accent))
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(rawLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
									})
								})
								// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
								if pill.Clicked() && onClickTarget != nil && objID != "" {
									onClickTarget(objID, "")
								}
							})
						},
					})
				}
			}
			// Live Inline Scientific Primitives (`{{@param.od600}}`, `{{@calc.id.key}}`, `{{@timer.id}}`, `{{@group.id}}`, `{{@plate.id:A5}}`)
			if sciMatches := reMDInlineSciRef.FindAllStringSubmatchIndex(lineText, -1); len(sciMatches) > 0 {
				var sciGraph *SciGraph
				if doc != nil {
					sciGraph = BuildSciGraph(doc)
				}
				useDark := calloutHooks != nil && calloutHooks.dark
				for _, m := range sciMatches {
					if inCodeSpan(m[0]) {
						continue
					}
					kind := lineText[m[2]:m[3]]
					ref := lineText[m[4]:m[5]]
					res := resolveInlineSciRef(doc, sciGraph, kind, ref, useDark)
					isTimerControl := res.Kind == "timer" && res.Found && !res.IsDeviated
					isWarnPill := !res.Found || res.IsDeviated
					pillW := estimateInlineSciRefWidth(res, float32(tok.TextData), tok)
					resCap := res
					matchOff := lineStart + m[0]
					repls = append(repls, editor.Replacement{
						Start:       lineStart + m[0],
						End:         lineStart + m[1],
						Width:       pillW,
						Interactive: true,
						Label:       resCap.Text,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Row().AlignItems(style.Center).Children(func() {
								key := fmt.Sprintf("sci-ref:%s:%d", resCap.Kind, matchOff)
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if isWarnPill {
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.WarningBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(tok.Warning.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									pill := ui.ButtonBase().Key(key).
										Style(style.Padding(0, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.WarningBg), style.BorderWidth(1), style.BorderColor(tok.Warning.Alpha(0.45))).
										KeepFocus().Label(resCap.Text)
									pill.Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.WarningText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(resCap.Text).
											Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.WarningText), style.FontFeatures("tnum"), style.SingleLine(true))
									})
									if resCap.Tooltip != "" {
										components.Tooltip(pill, resCap.Tooltip)
									}
									// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
									if pill.Clicked() && resCap.Found && onClickTarget != nil && resCap.TargetModuleID != "" {
										onClickTarget(resCap.TargetModuleID, resCap.TargetSub)
									}
									return
								}

								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if isTimerControl {
									bgCol := tok.Elevated
									bdCol := tok.Border.Alpha(0.75)
									fgCol := tok.Text
									switch resCap.TimerStatus {
									case "running":
										bgCol = tok.WarningBg
										bdCol = tok.Warning.Alpha(0.50)
										fgCol = tok.WarningText
									case "completed":
										bgCol = tok.Elevated
										bdCol = tok.Success.Alpha(0.45)
										fgCol = tok.Success
									}
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing8) * 0.75) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(bgCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(bdCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									pill := ui.ButtonBase().Key(key).
										Style(style.Padding(0, float32(tok.Spacing8)*0.75), style.Radius(float32(tok.ControlRadius)), style.Background(bgCol), style.BorderWidth(1), style.BorderColor(bdCol)).
										KeepFocus().Label(resCap.Text)
									// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
									if pill.Hovered() {
										// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
										pill.Background(tok.SelectedRow)
									}
									pill.Children(func() {
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
											tmIcon := lucide.Play()
											if resCap.TimerStatus == "running" {
												tmIcon = lucide.Pause()
											} else if resCap.TimerStatus == "completed" {
												tmIcon = lucide.Check()
											}
											// TODO(mygo 1.0): .TextColor(fgCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Icon(tmIcon).Size(float32(tok.TextMeta), float32(tok.TextMeta)).Style(style.TextColor(fgCol))
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(fgCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(resCap.Text).
												Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fgCol), style.FontFeatures("tnum"), style.SingleLine(true))
										})
									})
									if resCap.Tooltip != "" {
										components.Tooltip(pill, resCap.Tooltip)
									}
									pill.OnClick(func() {
										if calloutHooks != nil && calloutHooks.onToggleTimer != nil {
											calloutHooks.onToggleTimer(resCap.TargetModuleID)
										} else if onClickTarget != nil && resCap.TargetModuleID != "" {
											onClickTarget(resCap.TargetModuleID, resCap.TargetSub)
										}
									})
									return
								}

								// Data/link inline refs (`param`, `calc`, `group`, `plate`):
								// render as calm inline typography rather than boxed pills.
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								linkBtn := ui.ButtonBase().Key(key).
									Style(style.Padding(0, float32(tok.Spacing4)*0.5), style.Radius(float32(tok.ControlRadius)), style.Background(style.Transparent)).
									KeepFocus().Label(resCap.Text)
								// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
								if linkBtn.Hovered() {
									// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
									linkBtn.Background(tok.GhostHover)
								}
								fgCol := tok.Text
								if resCap.Kind == "plate" {
									fgCol = tok.Accent
								}
								linkBtn.Children(func() {
									ui.Column().Style(style.Gap(0)).Children(func() {
										// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
											// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
											if resCap.HasColorDot {
												dotSz := float32(tok.Spacing8) * 0.75
												// TODO(mygo 1.0): .Radius(float32(tok.PillRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .Background(resCap.DotColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Box().Size(dotSz, dotSz).
													Style(style.Radius(float32(tok.PillRadius)), style.Background(resCap.DotColor))
											}
											// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(fgCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											txt := ui.Text(resCap.Text).
												Style(style.FontSize(float32(tok.TextData)), style.TextColor(fgCol), style.FontFeatures("tnum"), style.SingleLine(true))
											if resCap.Kind == "param" || resCap.Kind == "calc" {
												// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
												txt.Bold()
											}
										})
										// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
										if resCap.Kind == "calc" {
											// TODO(mygo 1.0): .Background(tok.Accent.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Accent.Alpha(0.45)))
										} else if resCap.Kind == "plate" {
											// TODO(mygo 1.0): .Background(tok.Accent.Alpha(0.30)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Accent.Alpha(0.30)))
										}
									})
								})
								if resCap.Tooltip != "" {
									components.Tooltip(linkBtn, resCap.Tooltip)
								}
								// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
								if linkBtn.Clicked() && onClickTarget != nil && resCap.TargetModuleID != "" {
									onClickTarget(resCap.TargetModuleID, resCap.TargetSub)
								}
							})
						},
					})
				}
			}
			// Obsidian/Tufte inline Markdown footnote superscript pills `[^1]` on non-active lines
			if reFootnoteDefLine.FindStringIndex(lineText) == nil {
				for _, m := range reMDFootnoteRef.FindAllStringSubmatchIndex(lineText, -1) {
					if inCodeSpan(m[0]) || (m[1] < len(lineText) && lineText[m[1]] == ':') {
						continue
					}
					fnID := strings.TrimSpace(lineText[m[2]:m[3]])
					if fnID == "" {
						continue
					}
					entry := FootnoteEntry{ID: fnID}
					dispNum := fnID
					if fnHooks != nil && fnHooks.doc != nil {
						if found := fnHooks.doc.ByID[fnID]; found != nil {
							entry = *found
							dispNum = strconv.Itoa(found.Number)
						}
					}
					supW := estimateInlinePillWidth(dispNum, float32(tok.TextMeta), false)
					if supW < float32(tok.Spacing16)+2 {
						supW = float32(tok.Spacing16) + 2
					}
					matchOff := lineStart + m[0]
					repls = append(repls, editor.Replacement{
						Start:       lineStart + m[0],
						End:         lineStart + m[1],
						Width:       supW,
						Interactive: true,
						Label:       "脚注 " + dispNum,
						Content: func(e ui.Element, r editor.Replacement) {
							e.Row().AlignItems(style.Start).Padding(float32(tok.Spacing4)*0.3, 0, 0, 0).Children(func() {
								active := fnHooks != nil && fnHooks.isActiveFN != nil && fnHooks.isActiveFN(fnID)
								bg := tok.AccentSoftBg.Alpha(0.82)
								fg := tok.Accent
								if active {
									bg = tok.Accent
									fg = tok.Surface
								}
								// TODO(mygo 1.0): .Height(float32(tok.TextMeta) + float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								pill := ui.ButtonBase().Key(fmt.Sprintf("fn-sup:%s:%d", fnID, matchOff)).
									Style(style.Height(float32(tok.TextMeta)+float32(tok.Spacing4)), style.Padding(0, float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(bg)).
									KeepFocus().
									Label("批注 " + dispNum)
								pill.Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(dispNum).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fg), style.FontFeatures("tnum"), style.SingleLine(true))
								})
								// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
								if pill.Hovered() && fnHooks != nil && fnHooks.onHover != nil {
									fnHooks.onHover(fnID)
								}
								tip := fmt.Sprintf("批注 %s", dispNum)
								if strings.TrimSpace(entry.Body) != "" {
									tip = fmt.Sprintf("批注 %s：%s", dispNum, singleLineFootnotePreview(entry.Body))
								} else {
									tip = fmt.Sprintf("批注 %s（点击补充内容）", dispNum)
								}
								components.Tooltip(pill, tip)
								// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
								// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
								if pill.Clicked() && !pill.Dragging() && fnHooks != nil && fnHooks.onClickFN != nil {
									fnHooks.onClickFN(fnID)
								}
								if fnHooks != nil && fnHooks.isPopOpen != nil && fnHooks.isPopOpen(fnID) && fnHooks.renderPop != nil {
									popOpen := true
									components.Popover(pill, &popOpen, func(panel ui.Element) {
										panel.Background(tok.Surface).
											Border(1, tok.Border).
											Radius(float32(tok.PanelRadius)).
											Shadow(0, float32(tok.Spacing8), float32(tok.Spacing24), 0, tok.Text.Alpha(0.14))
										fnHooks.renderPop(tok, entry, fnHooks.editable)
									})
									if !popOpen && fnHooks.setPopOpen != nil {
										fnHooks.setPopOpen(fnID, false)
									}
								}
							})
						},
					})
				}
			}
			// Obsidian-style inline LaTeX (`$...$`) on non-active lines (skipping code spans & currency like $10)
			var mathSpans [][]int
			for _, m := range reMDInlineMath.FindAllStringSubmatchIndex(lineText, -1) {
				if inCodeSpan(m[0]) || inCodeSpan(m[1]-1) {
					continue
				}
				// Skip `$$` display delimiters
				if (m[0] > 0 && lineText[m[0]-1] == '$') || (m[1] < len(lineText) && lineText[m[1]] == '$') {
					continue
				}
				inner := lineText[m[2]:m[3]]
				if !looksLikeInlineLatex(inner) {
					continue
				}
				mathSpans = append(mathSpans, []int{m[0], m[1]})
				expr := strings.TrimSpace(inner)
				pretty := formatLatexInlinePretty(expr)
				parsedNode, pErr := ParseLatexMath(expr)
				// Use 2D RenderMathNode when scimath parses cleanly AND contains no unsupported TeX macros;
				// otherwise render native raised/lowered superscript/subscript spans (UI-01).
				use2D := pErr == nil && parsedNode != nil && !strings.Contains(expr, `\approx`) && !strings.Contains(expr, `\text`) && !strings.Contains(expr, `\%`) && !strings.Contains(expr, `\sim`)
				chipW := estimateChipWidth(pretty, float32(tok.TextBody)) + float32(tok.Spacing4)
				if use2D && strings.Contains(expr, `\frac`) {
					chipW += float32(tok.Spacing8)
				}
				repls = append(repls, editor.Replacement{
					Start: lineStart + m[0],
					End:   lineStart + m[1],
					Width: chipW,
					Label: pretty,
					Content: func(e ui.Element, r editor.Replacement) {
						e.Row().AlignItems(style.Center).Padding(0, float32(tok.Spacing4)*0.75).
							Radius(float32(tok.ControlRadius) * 0.75).
							Background(tok.AccentSoftBg.Alpha(0.55)).Children(func() {
							if use2D {
								RenderMathNode(tok, parsedNode, float32(tok.TextBody)-0.5, tok.Text)
							} else {
								renderNativeScriptRow(tok, expr, float32(tok.TextBody)-0.5, tok.Text, true, false)
							}
						})
					},
				})
			}
			// UI-01: Plain scientific powers (`10^-3`, `10^8`, `cm^2`) outside code/math spans render with native raised superscripts.
			inMathSpan := func(pos int) bool {
				for _, ms := range mathSpans {
					if pos >= ms[0] && pos < ms[1] {
						return true
					}
				}
				return false
			}
			for _, m := range rePlainSciPower.FindAllStringIndex(lineText, -1) {
				if inCodeSpan(m[0]) || inMathSpan(m[0]) {
					continue
				}
				rawPow := lineText[m[0]:m[1]]
				prettyPow := formatLatexInlinePretty(rawPow)
				powW := estimateChipWidth(prettyPow, float32(tok.TextBody)) - float32(tok.Spacing12)
				if powW < float32(tok.Spacing24) {
					powW = float32(tok.Spacing24)
				}
				repls = append(repls, editor.Replacement{
					Start: lineStart + m[0],
					End:   lineStart + m[1],
					Width: powW,
					Label: prettyPow,
					Content: func(e ui.Element, r editor.Replacement) {
						e.Row().AlignItems(style.Center).Children(func() {
							renderNativeScriptRow(tok, rawPow, float32(tok.TextBody), tok.Text, false, false)
						})
					},
				})
			}
		}

		// 4. Inline `{@...}` scientific relation attributes (diagnostics always; chip replacement on non-active lines)
		lineRels := ExtractInlineRelations(lineText, true)
		for _, ir := range lineRels {
			if ir.AttrEnd <= ir.AttrStart {
				continue
			}
			localAttrStart := lineStart + ir.AttrStart
			localAttrEnd := lineStart + ir.AttrEnd
			globalSpanStart := docOffset + lineStart + ir.SpanStart
			rr, hasResolved := resolvedBySpan[globalSpanStart]
			hasIssue := hasResolved && len(rr.Issues) > 0
			if hasIssue {
				diags = append(diags, editor.Diagnostic{
					Start:    localAttrStart,
					End:      localAttrEnd,
					Severity: editor.SeverityWarning,
					Message:  strings.Join(rr.Issues, "；"),
					Source:   "科学关联校验",
				})
			}
			if !isActive {
				chipLabel := formatRelationChipLabel(ir, rr, hasResolved)
				chipW := estimateChipWidth(chipLabel, float32(tok.TextMeta))
				bgCol := tok.AccentSoftBg
				fgCol := tok.Accent
				bdCol := tok.Accent.Alpha(0.35)
				if hasIssue {
					bgCol = tok.Warning.Alpha(0.14)
					fgCol = tok.Warning
					bdCol = tok.Warning.Alpha(0.55)
				}
				var clickObj, clickSub string
				if len(rr.Contexts) > 0 {
					clickObj = rr.Contexts[0].ObjectID
					clickSub = rr.Contexts[0].SubTarget
				} else if len(ir.Targets) > 0 {
					clickObj = ir.Targets[0].ObjectID
					if len(ir.Targets[0].SubTargets) > 0 {
						clickSub = ir.Targets[0].SubTargets[0]
					}
				}
				repls = append(repls, editor.Replacement{
					Start:       localAttrStart,
					End:         localAttrEnd,
					Width:       chipW,
					Interactive: true,
					Label:       chipLabel,
					Content: func(e ui.Element, r editor.Replacement) {
						e.Row().AlignItems(style.Center).Children(func() {
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(bgCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(bdCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							pill := ui.ButtonBase().
								Style(style.Padding(0, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(bgCol), style.BorderWidth(1), style.BorderColor(bdCol)).
								KeepFocus().Label(chipLabel)
							pill.Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(fgCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(chipLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(fgCol), style.SingleLine(true))
							})
							// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
							if pill.Clicked() && onClickTarget != nil && clickObj != "" {
								onClickTarget(clickObj, clickSub)
							}
						})
					},
				})
			}
		}

		lineStart += len(rawLine)
	}
	return styles, repls, diags
}

func listIndentLevel(ws string) int {
	cols := 0
	for _, r := range ws {
		if r == '\t' {
			cols += 2
		} else {
			cols++
		}
	}
	lvl := cols / 2
	if lvl > 4 {
		lvl = 4
	}
	return lvl
}

func calloutToneFromKeyword(kw string) string {
	switch strings.ToLower(strings.TrimSpace(kw)) {
	case "warning", "caution":
		return "warning"
	case "danger":
		return "danger"
	case "tip", "check":
		return "tip"
	case "obs", "observation":
		return "obs"
	case "dev", "deviation":
		return "dev"
	default:
		return "note"
	}
}

func calloutToneFromEmoji(em string) string {
	switch em {
	case "⚠️", "⚠":
		return "warning"
	case "❗":
		return "danger"
	case "💡", "✅":
		return "tip"
	default:
		return "note"
	}
}

func calloutVisualMeta(tok theme.Tokens, tone string) (col style.Color, icon *ui.SVG, label string) {
	switch tone {
	case "warning":
		return tok.Warning, lucide.TriangleAlert(), "提醒"
	case "danger":
		return tok.Danger, lucide.CircleAlert(), "警告"
	case "tip":
		return tok.Success, lucide.Lightbulb(), "提示"
	case "obs":
		return tok.Accent, lucide.Eye(), "观察"
	case "dev":
		return tok.Warning, lucide.TriangleAlert(), "偏离"
	case "quote":
		return tok.BorderStrong, lucide.Quote(), "引用"
	default:
		return tok.Accent, lucide.Info(), "说明"
	}
}

func formatRelationChipLabel(ir InlineRelation, rr ResolvedRelation, hasResolved bool) string {
	var parts []string
	if hasResolved && len(rr.Contexts) > 0 {
		for _, tc := range rr.Contexts {
			base := firstNonEmpty(tc.ObjectTitle, tc.ObjectID)
			if tc.SubTarget != "" {
				parts = append(parts, base+"·"+tc.SubTarget)
			} else {
				parts = append(parts, base)
			}
		}
	} else {
		for _, t := range ir.Targets {
			if len(t.SubTargets) > 0 {
				parts = append(parts, t.ObjectID+"·"+strings.Join(t.SubTargets, ","))
			} else {
				parts = append(parts, t.ObjectID)
			}
		}
	}
	if ir.Timepoint != "" {
		parts = append(parts, ir.Timepoint)
	}
	if ir.FOV > 0 {
		parts = append(parts, fmt.Sprintf("FOV%d", ir.FOV))
	}
	if len(parts) == 0 {
		return ir.RawAttr
	}
	return strings.Join(parts, " · ")
}

func estimateStepPillWidth(label string, fontSize float32) float32 {
	// Include outer spacing, 3px left accent stripe, inner padding, and bold glyph advance
	// so scaled UIs (1.2x/1.5x) never truncate "STEP 1" into "STE...".
	w := fontSize*2.6 + 12
	for _, r := range label {
		switch {
		case r > 0x7F:
			w += fontSize * 1.06
		case r == ' ':
			w += fontSize * 0.42
		case r >= 'A' && r <= 'Z':
			w += fontSize * 0.78
		default:
			w += fontSize * 0.68
		}
	}
	if w < 52 {
		w = 52
	}
	return w
}

func estimateInlineSciRefWidth(res resolvedInlineSciRef, fontSize float32, tok theme.Tokens) float32 {
	if res.Kind == "timer" && res.Found && !res.IsDeviated {
		return estimateInlinePillWidth(res.Text, float32(tok.TextMeta), true) + float32(tok.Spacing8)
	}
	if !res.Found || res.IsDeviated {
		return estimateInlinePillWidth(res.Text, float32(tok.TextMeta), false) + float32(tok.Spacing4)
	}
	var w float32 = float32(tok.Spacing4) + 2
	if res.HasColorDot {
		w += float32(tok.Spacing8)*0.75 + float32(tok.Spacing4)
	}
	for _, r := range res.Text {
		if r > 0x7F {
			w += fontSize * 1.02
		} else {
			w += fontSize * 0.60
		}
	}
	return w
}

func estimateInlinePillWidth(label string, fontSize float32, hasIcon bool) float32 {
	var w float32 = 12 // left+right pill padding + borders
	if hasIcon {
		w += fontSize + 6 // icon width + gap
	}
	for _, r := range label {
		if r > 0x7F {
			w += fontSize * 1.04
		} else {
			w += fontSize * 0.62
		}
	}
	return w
}

func estimateChipWidth(label string, fontSize float32) float32 {
	var w float32 = 22
	for _, r := range label {
		if r > 0x7F {
			w += fontSize * 1.02
		} else {
			w += fontSize * 0.62
		}
	}
	if w < 48 {
		w = 48
	}
	return w
}

// renderLiveMarkdownSegment renders a top-level Markdown prose segment (or step prose@1)
// using MyGo's native editor.View with Obsidian Live Preview decorations, IME-safe `/`
// Slash commands, `{@` scientific target completions, and unified relation Hover cards.
func (v *View) renderLiveMarkdownSegment(

	key string,
	text string,
	docOffset int,
	readOnly bool,
	allowCheckToggle bool,
	placeholder string,
	stepID string,
	onCommit func(nextText string),
) {
	v.renderLiveMarkdownSegmentFull(key, "科学笔记正文", text, docOffset, readOnly, allowCheckToggle, placeholder, stepID, false, func(nextText string) string {
		if onCommit != nil {
			onCommit(nextText)
		}
		return ""
	}, nil)
}

func (v *View) renderLiveMarkdownSegmentFull(

	key string,
	a11yLabel string,
	text string,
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
	t := c.Theme()
	tok := theme.GetTokens(t)
	if v.liveEditors == nil {
		v.liveEditors = map[string]*liveEditorEntry{}
	}
	if a11yLabel == "" {
		a11yLabel = "科学笔记正文"
	}
	entry := v.liveEditors[key]
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	if entry == nil {
		buf := editor.NewBuffer(norm)
		if lang := editor.LanguageFor("note.md"); lang != nil {
			buf.SetLanguage(lang)
		}
		st := &editor.State{
			Buffer:          buf,
			SoftWrap:        true,
			LineNumbers:     editor.LineNumbersOff,
			FitContent:      true,
			NoScrollbars:    true,
			NoActiveLine:    true,
			NoIndentGuides:  true,
			NoFolding:       true,
			NoAutoClose:     true,
			NoScrollPastEnd: true,
			Placeholder:     placeholder,
			Label:           a11yLabel,
		}
		entry = &liveEditorEntry{
			state:             st,
			syncedText:        norm,
			lastActiveLn:      -1,
			toolbarSlashStart: -1,
			docOffset:         docOffset,
		}
		v.liveEditors[key] = entry
	}
	entry.docOffset = docOffset
	entry.stepID = stepID
	entry.onCommit = onCommit
	st := entry.state
	st.Label = a11yLabel
	if isTail && !readOnly {
		v.lastActiveTailKey = key
	}

	// Sync external edits (Undo/Redo, Agent CLI writes, or Command Bus mutations) into buffer.
	// NEVER rebuild st.Buffer when v.Doc.Source matches the commit this editor itself just emitted
	// (prevents cursor jumping to offset 0 after first char or Enter).
	curBuf := strings.ReplaceAll(st.Buffer.String(), "\r\n", "\n")
	curDocSrc := ""
	if v.Doc != nil {
		curDocSrc = v.Doc.Source
	}
	isSelfCommit := entry.lastOwnedSource != "" && curDocSrc == entry.lastOwnedSource
	if norm != entry.syncedText && curBuf == entry.syncedText && !isSelfCommit && !entry.toolbarSlashActive {
		st.Buffer = editor.NewBuffer(norm)
		if lang := editor.LanguageFor("note.md"); lang != nil {
			st.Buffer.SetLanguage(lang)
		}
		entry.syncedText = norm
		entry.lastVersion = 0
		entry.lastOwnedSource = ""
		curBuf = norm
	}

	st.ReadOnly = readOnly
	st.Placeholder = placeholder
	// Mobile native edit-menu commands & strict ModeLab single-tap shield (zero focus/caret on single tap,
	// while long-press Clicks>=2 still selects a word for native iOS Copy / Select All).
	st.OnInput = func(ev ui.InputEvent) bool {
		if readOnly && v.MobileCompact && ev.Kind == ui.InputPointerDown && ev.Clicks == 1 {
			return true
		}
		if !readOnly && ev.Kind == ui.InputCommand {
			switch ev.Text {
			case "formatBold":
				v.lastFocusedLiveKey = key
				v.applyMarkdownInlineWrap("**", "**")
				return true
			case "formatItalic":
				v.lastFocusedLiveKey = key
				v.applyMarkdownInlineWrap("*", "*")
				return true
			case "formatCode":
				v.lastFocusedLiveKey = key
				v.applyMarkdownInlineWrap("`", "`")
				return true
			case "formatFootnote":
				v.lastFocusedLiveKey = key
				v.InsertFootnoteAtActiveCursor()
				return true
			}
		}
		return false
	}
	edTheme := liveEditorTheme(t, tok)
	if readOnly {
		// In strict read-only ModeLab/Read views, hide the edit caret completely.
		edTheme.Cursor = style.Transparent
	}
	st.Theme = edTheme
	fontFamily := "sans-serif"
	if t != nil && t.Font != "" {
		fontFamily = t.Font
	}
	st.Font = ui.Font{Family: fontFamily, Size: float32(tok.TextBody)}
	st.LineHeight = 1.56

	// Unified Hover Card for inline `{@...}` scientific relations AND instant real Alt+Hover NL->Module preview
	altHeld := c.Modifiers()&ui.Alt != 0
	closeOtherHovers := func() {
		for otherKey, otherEnt := range v.liveEditors {
			if otherKey != key && otherEnt != nil && otherEnt.state != nil {
				otherEnt.state.Run(editor.Cancel)
			}
		}
	}
	lineBoundsForOffset := func(bufStr string, off int) (lineIdx, lnStart, lnEnd int) {
		off = min(max(0, off), len(bufStr))
		lnStart = strings.LastIndexByte(bufStr[:off], '\n') + 1
		lnEnd = len(bufStr)
		if nl := strings.IndexByte(bufStr[off:], '\n'); nl >= 0 {
			lnEnd = off + nl
		}
		lineIdx = strings.Count(bufStr[:lnStart], "\n")
		return lineIdx, lnStart, lnEnd
	}
	lineBoundsForIndex := func(bufStr string, targetLine int) (lnStart, lnEnd int, ok bool) {
		if targetLine < 0 {
			return 0, 0, false
		}
		cur := 0
		pos := 0
		for cur < targetLine {
			nl := strings.IndexByte(bufStr[pos:], '\n')
			if nl < 0 {
				return 0, 0, false
			}
			pos += nl + 1
			cur++
		}
		lnStart = pos
		lnEnd = len(bufStr)
		if nl := strings.IndexByte(bufStr[pos:], '\n'); nl >= 0 {
			lnEnd = pos + nl
		}
		return lnStart, lnEnd, true
	}
	// UI-21: Per-document line suggestion cache — guarantees AnalyzeLabSentenceWithContext
	// (including SciGraph + ONNX inference) runs AT MOST ONCE per unique line while Alt is held
	// or while the cursor rests on a line (eliminates 60-FPS hover/spark freeze!).
	lookupLineSuggestionsCached := func(lineText string, globalOff int, dec *JevRouteDecision) []*NLSuggestion {
		if v.Doc == nil {
			return nil
		}
		if v.nlLineCache == nil || v.nlLineCacheDoc != curDocSrc {
			v.nlLineCache = make(map[string][]*NLSuggestion, 32)
			v.nlLineCacheDoc = curDocSrc
		}
		jevTag := "0"
		if dec != nil {
			jevTag = dec.Kind + ":" + dec.Mode
		}
		cKey := fmt.Sprintf("%d|%s|%s", globalOff, jevTag, lineText)
		if cached, ok := v.nlLineCache[cKey]; ok {
			return cached
		}
		sugs := AnalyzeLabSentenceWithContext(v.Doc, lineText, globalOff, dec)
		if len(v.nlLineCache) > 256 {
			v.nlLineCache = make(map[string][]*NLSuggestion, 32)
		}
		v.nlLineCache[cKey] = sugs
		return sugs
	}
	activateNLHoverForLine := func(bufStr string, off int, byShortcut bool) bool {
		if readOnly || v.Doc == nil {
			return false
		}
		lineIdx, lnStart, lnEnd := lineBoundsForOffset(bufStr, off)
		lineText := bufStr[lnStart:lnEnd]
		dec, _ := QueryJevDecisionAsync(lineText, func() {
			if v.OnAsyncInvalidate != nil {
				v.OnAsyncInvalidate()
			}
		})
		jevReady := dec != nil
		// Fast-path: if the exact same line is already active and Jev state didn't just arrive,
		// keep the existing nlHoverState untouched (zero churn, zero Cancel() flicker, zero invalidate storm).
		if v.nlHover != nil &&
			v.nlHover.editorKey == key &&
			v.nlHover.lineIdx == lineIdx &&
			v.nlHover.lineText == lineText &&
			v.nlHover.sug != nil &&
			v.nlHover.jevReady == jevReady {
			v.nlHover.hideAt = time.Time{}
			if byShortcut {
				v.nlHover.byShortcut = true
			}
			return true
		}
		if !byShortcut &&
			v.nlMissKey == key &&
			v.nlMissLine == lineIdx &&
			v.nlMissText == lineText &&
			v.nlMissJevReady == jevReady {
			return false
		}
		sugs := lookupLineSuggestionsCached(lineText, entry.docOffset+lnStart, dec)
		if len(sugs) == 0 {
			v.nlMissKey = key
			v.nlMissLine = lineIdx
			v.nlMissText = lineText
			v.nlMissJevReady = jevReady
			if v.nlHover != nil && v.nlHover.editorKey == key && !byShortcut {
				v.nlHover = nil
			}
			return false
		}
		v.nlMissKey = ""
		closeOtherHovers()
		st.Run(editor.Cancel) // keep editor's built-in above-line hover closed so only our below-line prism card shows
		openedAt := c.Now()
		activeIdx := 0
		if v.nlHover != nil && v.nlHover.editorKey == key && v.nlHover.lineIdx == lineIdx && v.nlHover.lineText == lineText {
			openedAt = v.nlHover.openedAt // preserve continuous left-to-right sweep animation phase
			if v.nlHover.activeIdx >= 0 && v.nlHover.activeIdx < len(sugs) {
				activeIdx = v.nlHover.activeIdx
			}
		}
		v.nlHover = &nlHoverState{
			editorKey:   key,
			lineIdx:     lineIdx,
			lineStart:   lnStart,
			lineEnd:     lnEnd,
			globalStart: entry.docOffset + lnStart,
			globalEnd:   entry.docOffset + lnEnd,
			lineText:    lineText,
			sug:         sugs[activeIdx],
			sugs:        sugs,
			activeIdx:   activeIdx,
			openedAt:    openedAt,
			byShortcut:  byShortcut,
			overCard:    v.nlHover != nil && v.nlHover.overCard,
			jevReady:    jevReady,
		}
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		c.Invalidate()
		return true
	}

	st.OnHover = func(req editor.HoverRequest) {
		if v.Doc == nil {
			return
		}
		rels := ResolveRelations(v.Doc)
		globalOff := entry.docOffset + req.Offset
		if rr, ok := RelationAtOffset(rels, globalOff); ok {
			closeOtherHovers()
			v.nlHover = nil
			localStart := max(0, rr.SpanStart-entry.docOffset)
			localEnd := min(len(st.Buffer.String()), rr.SpanEnd-entry.docOffset)
			st.ShowHover(localStart, localEnd, "", func() {
				v.renderRelationHoverContent(tok, rr)
			})
			return
		}
		// Markdown footnote hover preview when hovering raw `[^id]` on an active line
		if fnDoc := v.parsedFootnotes(); fnDoc != nil && len(fnDoc.Entries) > 0 {
			bufText := st.Buffer.String()
			for _, m := range reMDFootnoteRef.FindAllStringSubmatchIndex(bufText, -1) {
				if req.Offset >= m[0] && req.Offset <= m[1] {
					if m[1] < len(bufText) && bufText[m[1]] == ':' {
						continue
					}
					fid := strings.TrimSpace(bufText[m[2]:m[3]])
					if fn := fnDoc.ByID[fid]; fn != nil {
						closeOtherHovers()
						v.pillHoveredFNID = fid
						fnCopy := *fn
						st.ShowHover(m[0], m[1], "", func() {
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .MaxWidth(float32(tok.Spacing48) * 6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.MaxWidth(float32(tok.Spacing48)*6), style.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Textf("批注 %d", fnCopy.Number).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(firstNonEmpty(strings.TrimSpace(fnCopy.Body), "暂无批注内容")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text))
							})
						})
						return
					}
				}
			}
		}
		if altHeld {
			activateNLHoverForLine(st.Buffer.String(), req.Offset, false)
		}
	}

	// Deterministic visual-test / demo trigger for Alt+Hover preview dropdown on a matching sentence
	if !readOnly && v.AltHoverPreviewQuery != "" {
		if idx := strings.Index(curBuf, v.AltHoverPreviewQuery); idx >= 0 {
			activateNLHoverForLine(curBuf, idx, true)
		} else if v.nlHover != nil && v.nlHover.editorKey == key && v.nlHover.byShortcut {
			v.nlHover = nil
		}
	}

	buildSlashItems := func() []editor.Completion {
		items := make([]editor.Completion, 0, len(v.SlashItems))
		for _, si := range v.SlashItems {
			items = append(items, editor.Completion{
				Label:         si.Label,
				Detail:        si.Slash,
				Kind:          slashCompletionKind(si),
				Insert:        "__ASTER_SLASH__" + si.CommandID + "|" + si.Kind + "|" + si.Preset + "__",
				FilterText:    si.Slash + " " + si.Label + " " + si.SearchTerms,
				Documentation: si.Detail,
			})
		}
		return items
	}

	buildWikiItems := func() []editor.Completion {
		items := make([]editor.Completion, 0, len(v.VaultCompletionTargets))
		for _, tgt := range v.VaultCompletionTargets {
			items = append(items, editor.Completion{
				Label:  tgt,
				Detail: "实验库文件",
				Kind:   editor.CompletionModule,
				Insert: "[[" + tgt + "]]",
			})
		}
		return items
	}

	triggerPopupAtCursor := func(full string, off int) bool {
		if readOnly {
			return false
		}
		off = min(max(0, off), len(full))
		if slashStart, q, isSlash := ShouldTriggerSlashAt(full, off); isSlash && len(v.SlashItems) > 0 {
			if v.MobileCompact {
				st.ShowCompletions(-1, nil)
				v.openMobilePickerAt(key, "slash", slashStart, off, false, q)
				return true
			}
			st.ShowCompletions(slashStart, buildSlashItems())
			return true
		}
		if atStart, wrapped, ok := findRelationAtTrigger(full, off); ok {
			items := v.buildRelationTargetCompletions(wrapped)
			if len(items) > 0 {
				if v.MobileCompact {
					st.ShowCompletions(-1, nil)
					v.openMobilePickerAt(key, "mention", atStart, off, wrapped, full[atStart+1:off])
					return true
				}
				st.ShowCompletions(atStart, items)
				return true
			}
		}
		if wikiStart, ok := findWikiTrigger(full, off); ok && len(v.VaultCompletionTargets) > 0 {
			st.ShowCompletions(wikiStart, buildWikiItems())
			return true
		}
		return false
	}

	// Unified Completions: `/` Slash commands, `{@` scientific target refs, `[[` Vault links
	st.OnCompletion = func(req editor.CompletionRequest) {
		if readOnly {
			return
		}
		triggerPopupAtCursor(st.Buffer.String(), req.Offset)
	}

	// TopInspo / Notion-inspired crisp command palette dropdown
	st.RenderCompletions = func(panel ui.Element, m *editor.CompletionMenu) {
		v.renderStyledCompletionMenu(panel, m)
	}

	// Detect live edits and handle Slash command sentinel execution
	if curBuf != entry.syncedText {
		prevSynced := entry.syncedText
		if nextClean, slashCmd, slashPos, matched := extractSlashSentinel(curBuf, v.SlashItems); matched {
			entry.toolbarSlashActive = false
			entry.toolbarSlashStart = -1
			entry.toolbarSlashLen = 0
			st.Buffer = editor.NewBuffer(nextClean)
			if lang := editor.LanguageFor("note.md"); lang != nil {
				st.Buffer.SetLanguage(lang)
			}
			entry.syncedText = nextClean
			entry.lastVersion = 0
			if onCommit != nil {
				entry.lastOwnedSource = onCommit(nextClean)
			}
			if v.OnExecuteSlash != nil {
				insertAt := entry.docOffset + min(slashPos, len(nextClean))
				v.OnExecuteSlash(slashCmd, stepID, insertAt)
			}
			return
		}
		entry.syncedText = curBuf
		if onCommit != nil {
			entry.lastOwnedSource = onCommit(curBuf)
		}
		// Immediately pop completions when user types `/`, `{@`, or `[[`
		// (MyGo's built-in afterTyping only auto-requests on word chars and `.:>`).
		verNow := st.Buffer.Version()
		if !readOnly && st.Focused() && verNow != entry.lastCompletionVer && verNow != entry.dismissedSlashVer {
			sel := st.Selection()
			if sel.Start() == sel.End() && len(curBuf) >= len(prevSynced) {
				if triggerPopupAtCursor(curBuf, st.Cursor()) {
					entry.lastCompletionVer = verNow
				}
			}
		}
	}

	// Recompute Obsidian Live Preview decorations whenever buffer version, caret line, focus, or theme changes
	activeLine := st.CursorPos().Line
	focused := st.Focused()
	if focused && !readOnly {
		v.lastFocusedLiveKey = key
	}
	if entry.wasFocused && !focused && onBlur != nil {
		onBlur(curBuf)
	}
	entry.wasFocused = focused

	dark := t != nil && t.Dark
	ver := st.Buffer.Version()
	var docHash uint64
	if v.Doc != nil {
		docHash = FastSourceHash("", v.Doc.Source)
	}
	for _, pm := range v.PantryCompletionItems {
		docHash = FastSourceHash(pm.ID+"|"+pm.Status+"|"+pm.Location+"|"+pm.LabelCode, "") ^ (docHash * 1315423911)
	}
	isLabLike := v.LabMode || v.Mode == ModeProtocol || v.Mode == ModeRun || v.docZoomTab == 1
	if ver != entry.lastVersion || activeLine != entry.lastActiveLn || focused != entry.lastFocused || dark != entry.lastDark || readOnly != entry.lastReadOnly || docHash != entry.lastDocHash || entry.docOffset != entry.lastDocOffset || v.calloutFoldGen != entry.lastCalloutFoldGen || isLabLike != entry.lastLabMode {
		pantryByKey := map[string]PantryMentionItem{}
		for _, pm := range v.PantryCompletionItems {
			if pm.LabelCode != "" {
				pantryByKey[pm.LabelCode] = pm
			}
			if pm.ID != "" {
				pantryByKey[pm.ID] = pm
			}
			if pm.Name != "" {
				pantryByKey[pm.Name] = pm
			}
		}
		var docFN *FootnoteDoc
		if v.Doc != nil && HasFootnotes(v.Doc.Source) {
			docFN = v.parsedFootnotes()
		}
		fnHooks := &liveFootnoteHooks{
			doc:      docFN,
			showSide: v.ShowRightSidenotes,
			editable: !readOnly,
			onHover: func(id string) {
				v.pillHoveredFNID = id
			},
			isActiveFN: func(id string) bool {
				return v.pillHoveredFNID == id || v.railHoveredFNID == id || v.editingFootnoteID == id || v.openFootnotePopoverID == id
			},
			isPopOpen: func(id string) bool {
				return !v.MobileCompact && !v.ShowRightSidenotes && v.openFootnotePopoverID == id
			},
			setPopOpen: func(id string, open bool) {
				if !open && v.openFootnotePopoverID == id {
					if v.footnoteDrafts != nil {
						if d, ok := v.footnoteDrafts[id]; ok && d != nil {
							v.commitFootnoteBody(id, *d)
						}
					}
					v.openFootnotePopoverID = ""
					v.editingFootnoteID = ""
				}
			},
			onClickFN: func(id string) {
				if v.MobileCompact {
					v.ToggleMobileInlineFootnote(id)
					mygo.Haptics.Light()
					return
				}
				if v.ShowRightSidenotes {
					if v.footnoteCollapsed != nil {
						v.footnoteCollapsed[id] = false
					}
					if !readOnly {
						if v.footnoteDrafts != nil {
							delete(v.footnoteDrafts, id)
						}
						v.editingFootnoteID = id
						v.footnoteFocusPending = id
					} else {
						v.pillHoveredFNID = id
					}
					return
				}
				if v.openFootnotePopoverID == id {
					v.openFootnotePopoverID = ""
					v.editingFootnoteID = ""
				} else {
					if v.footnoteDrafts != nil {
						delete(v.footnoteDrafts, id)
					}
					v.openFootnotePopoverID = id
					if !readOnly {
						v.editingFootnoteID = id
						v.footnoteFocusPending = id
					}
				}
			},
			renderPop: func(htok theme.Tokens, fn FootnoteEntry, ed bool) {
				v.renderFootnotePopoverContent(htok, fn, ed)
			},
		}
		calloutHooks := &liveCalloutHooks{
			labMode: isLabLike,
			dark:    dark,
			isFolded: func(calloutKey, foldMod, tone string) bool {
				if v.calloutFolded != nil {
					if val, exists := v.calloutFolded[calloutKey]; exists {
						return val
					}
				}
				if foldMod == "-" {
					return true
				}
				if foldMod == "+" {
					return false
				}
				if isLabLike && (tone == "note" || tone == "tip") {
					return true
				}
				return false
			},
			onToggleFold: func(calloutKey string, nextFolded bool) {
				if v.calloutFolded == nil {
					v.calloutFolded = map[string]bool{}
				}
				v.calloutFolded[calloutKey] = nextFolded
				v.calloutFoldGen++
			},
			onToggleTimer: v.toggleTimerByID,
		}
		styles, repls, diags := computeLivePreviewDecorationsFull(
			curBuf,
			activeLine,
			focused && !readOnly,
			t,
			tok,
			v.Doc,
			entry.docOffset,
			allowCheckToggle,
			pantryByKey,
			fnHooks,
			calloutHooks,
			func(start, end int, checked bool) {
				raw := st.Buffer.String()
				if start < 0 || end > len(raw) || start >= end {
					return
				}
				seg := raw[start:end]
				nextSeg := seg
				if checked {
					nextSeg = strings.Replace(seg, "[ ]", "[x]", 1)
				} else {
					nextSeg = strings.Replace(strings.Replace(seg, "[x]", "[ ]", 1), "[X]", "[ ]", 1)
				}
				if nextSeg == seg {
					return
				}
				nextAll := raw[:start] + nextSeg + raw[end:]
				st.Buffer.Edit(editor.Edit{Start: start, End: end, Text: nextSeg})
				entry.syncedText = nextAll
				entry.lastVersion = 0
				if onCommit != nil {
					entry.lastOwnedSource = onCommit(nextAll)
				}
			},
			func(objID, sub string) {
				v.focusRelationTarget(objID, sub)
			},
			v.OnLocatePantryCode,
			v.OnOpenVaultLink,
		)
		if isMobileAsterdocViewport(v) {
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			vw, _ := c.Size()
			maxHR := float32(tok.Spacing48) * 6.5
			if vw > 0 {
				maxHR = max(float32(tok.Spacing48)*4, vw-float32(tok.Spacing48)*1.5)
			}
			for i := range repls {
				if repls[i].Width > maxHR {
					repls[i].Width = maxHR
				}
			}
		}
		st.SetLineStyles(styles)
		entry.baseRepls = repls
		st.SetReplacements(repls)
		st.SetDiagnostics(ver, diags)
		entry.lastVersion = ver
		entry.lastActiveLn = activeLine
		entry.lastFocused = focused
		entry.lastDark = dark
		entry.lastReadOnly = readOnly
		entry.lastDocHash = docHash
		entry.lastDocOffset = entry.docOffset
		entry.lastCalloutFoldGen = v.calloutFoldGen
		entry.lastLabMode = isLabLike
		entry.lastNLTextSig = ""
	}

	// Apply pure-text rolling rainbow shimmer directly onto the hovered sentence glyphs (zero box!)
	if !readOnly && v.nlHover != nil && v.nlHover.editorKey == key && v.nlHover.sug != nil {
		phase := nlPrismPhase(v.nlHover.openedAt)
		bucket := int(phase * 48)
		sig := fmt.Sprintf("%d:%d:%d:%d:%t", ver, v.nlHover.lineStart, v.nlHover.lineEnd, bucket, dark)
		if sig != entry.lastNLTextSig {
			merged := buildRainbowTextReplacements(entry.baseRepls, curBuf, v.nlHover.lineStart, v.nlHover.lineEnd, tok, dark, phase)
			st.SetReplacements(merged)
			entry.lastNLTextSig = sig
		}
	} else if entry.lastNLTextSig != "" {
		st.SetReplacements(entry.baseRepls)
		entry.lastNLTextSig = ""
	}

	ui.Column().Key("live-md:" + key).Style(style.Width(style.Fill)).Children(func() {
		edEl := editor.View(st).FillWidth()

		// Record rendered line Y-offsets of inline `[^id]` refs for wide-screen right-margin collision avoidance
		if v.ShowRightSidenotes && v.footnoteAnchorY != nil && strings.Contains(curBuf, "[^") && edEl.Bounds().H > 0 {
			baseY := edEl.Bounds().Y - v.docRootTopY
			lnIdx := 0
			for pos := 0; pos <= len(curBuf); {
				nl := strings.IndexByte(curBuf[pos:], '\n')
				lnEnd := len(curBuf)
				nextPos := len(curBuf) + 1
				if nl >= 0 {
					lnEnd = pos + nl
					nextPos = lnEnd + 1
				}
				lnTxt := curBuf[pos:lnEnd]
				if strings.Contains(lnTxt, "[^") && reFootnoteDefLine.FindStringIndex(lnTxt) == nil {
					for _, fm := range reMDFootnoteRef.FindAllStringSubmatchIndex(lnTxt, -1) {
						if fm[1] < len(lnTxt) && lnTxt[fm[1]] == ':' {
							continue
						}
						fid := strings.TrimSpace(lnTxt[fm[2]:fm[3]])
						if fid != "" {
							if _, exists := v.footnoteAnchorY[fid]; !exists {
								v.footnoteAnchorY[fid] = baseY + float32(st.LineTop(lnIdx)-st.ScrollY())
							} else {
								// Keep first-line anchor updated if the first ref sits in this segment
								v.footnoteAnchorY[fid] = baseY + float32(st.LineTop(lnIdx)-st.ScrollY())
							}
						}
					}
				}
				lnIdx++
				pos = nextPos
			}
		}

		// Instant zero-delay real Alt+Hover tracking (rock-solid while Alt is held OR while pointer is on card/line)
		if !v.MobileCompact && !readOnly && v.AltHoverPreviewQuery == "" {
			_, py, insideEd := edEl.PointerPosition()
			hitLine := -1
			if insideEd {
				contentY := float64(py) + st.ScrollY()
				lineCount := strings.Count(curBuf, "\n") + 1
				for ln := 0; ln < lineCount; ln++ {
					top := st.LineTop(ln)
					bot := st.LineTop(ln + 1)
					if bot <= top {
						bot = top + float64(tok.TextBody)*1.56
					}
					if contentY >= top && contentY < bot {
						hitLine = ln
						break
					}
				}
			}
			activeHere := v.nlHover != nil && v.nlHover.editorKey == key
			if altHeld {
				// While Alt is held:
				// 1. If pointer is already on the open card, keep it rock-solid (never kill it!).
				// 2. If pointer is inside the editor on a line, activate/preserve that line.
				// 3. If pointer is outside the editor (e.g. moving toward card), keep existing card rock-solid!
				if activeHere && v.nlHover.overCard {
					v.nlHover.hideAt = time.Time{}
				} else if insideEd && hitLine >= 0 {
					if lnStart, _, ok := lineBoundsForIndex(curBuf, hitLine); ok {
						activateNLHoverForLine(curBuf, lnStart, false)
					}
				} else if focused {
					// Fallback: when user holds Alt while typing/cursoring without moving mouse onto the line
					activateNLHoverForLine(curBuf, st.Cursor(), false)
				} else if activeHere {
					v.nlHover.hideAt = time.Time{}
				}
			} else if activeHere && !v.nlHover.byShortcut {
				// Alt released: stay rock-solid indefinitely while pointer is over the card OR still on the highlighted line.
				onActiveLine := insideEd && hitLine == v.nlHover.lineIdx
				if v.nlHover.overCard || onActiveLine {
					v.nlHover.hideAt = time.Time{}
				} else {
					if v.nlHover.hideAt.IsZero() {
						v.nlHover.hideAt = c.Now().Add(900 * time.Millisecond)
					}
					if wait := v.nlHover.hideAt.Sub(c.Now()); wait > 0 {
						// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
						c.After(wait)
					} else {
						v.nlHover = nil
					}
				}
			}
		}

		// Quiet, single focused-line inline pill at right margin (L1 progressive disclosure: zero noise on unfocused lines).
		// UI-21: Strictly memoized per (docSource, bufferVersion, activeLine) — zero per-frame SciGraph/ONNX churn!
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !readOnly && focused && (v.nlHover == nil || v.nlHover.editorKey != key) {
			if lnStart, lnEnd, ok := lineBoundsForIndex(curBuf, activeLine); ok {
				if entry.sparkDocSrc != curDocSrc || entry.sparkBufVer != ver || entry.sparkLineIdx != activeLine {
					entry.sparkDocSrc = curDocSrc
					entry.sparkBufVer = ver
					entry.sparkLineIdx = activeLine
					lnTxt := strings.TrimSpace(curBuf[lnStart:lnEnd])
					if len([]rune(lnTxt)) >= 6 {
						sugs := lookupLineSuggestionsCached(lnTxt, entry.docOffset+lnStart, nil)
						if len(sugs) > 0 && sugs[0] != nil {
							entry.sparkHasSug = true
							entry.sparkSug = sugs[0]
						} else {
							entry.sparkHasSug = false
							entry.sparkSug = nil
						}
					} else {
						entry.sparkHasSug = false
						entry.sparkSug = nil
					}
				}
				if entry.sparkHasSug && entry.sparkSug != nil {
					lineTop := float32(st.LineTop(activeLine) - st.ScrollY())
					lineBot := float32(st.LineTop(activeLine+1) - st.ScrollY())
					lineH := lineBot - lineTop
					if lineH < float32(tok.TextBody)*1.3 {
						lineH = float32(tok.TextBody) * 1.56
					}
					if v.MobileCompact {
						btnH := float32(tok.Spacing32)
						// TODO(mygo 1.0): .Top(lineTop + (lineH-btnH)/2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(btnH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.45)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						sparkBtn := ui.ButtonBase().Key(fmt.Sprintf("nl-spark-mb:%s:%d", key, activeLine)).
							Style(style.Position(style.Absolute), style.Top(lineTop+(lineH-btnH)/2), style.Right(2), style.Height(btnH), style.Padding(0, float32(tok.Spacing12)), style.Align(style.Center), style.Justify(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.45))).
							Label("✨ 转结构")
						sparkBtn.Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(lucide.Sparkles()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(style.TextColor(tok.Accent))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("转结构").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
							})
						})
						sparkBtn.OnClick(func() {
							v.OpenMobileNLSheetForLine(key, curBuf, lnStart)
						})
					} else {
						chipIcon, chipLbl := shortNLChipLabel(entry.sparkSug)
						btnH := float32(tok.Spacing24) - 2
						// TODO(mygo 1.0): .Top(lineTop + (lineH-btnH)/2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Height(btnH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.AccentSoftBg.Alpha(0.72)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Accent.Alpha(0.28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						sparkBtn := ui.ButtonBase().Key(fmt.Sprintf("nl-spark:%s:%d", key, activeLine)).
							Style(style.Position(style.Absolute), style.Top(lineTop+(lineH-btnH)/2), style.Right(2), style.Height(btnH), style.Padding(0, float32(tok.Spacing8)), style.Align(style.Center), style.Justify(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg.Alpha(0.72)), style.BorderWidth(1), style.BorderColor(tok.Accent.Alpha(0.28))).
							Label("转为" + chipLbl + "组件")
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if sparkBtn.Hovered() {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							sparkBtn.Background(tok.AccentSoftBg).Border(1, tok.Accent.Alpha(0.55))
						}
						sparkBtn.Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
								// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(chipIcon).Size(float32(tok.Spacing12), float32(tok.Spacing12)).Style(style.TextColor(tok.Accent))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(chipLbl).Style(style.FontSize(float32(tok.TextMeta)-1), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
							})
						})
						components.Tooltip(sparkBtn, "转为交互组件（点击或 Alt+Enter）")
						sparkBtn.OnClick(func() {
							activateNLHoverForLine(curBuf, lnStart, true)
						})
					}
				}
			}
		}

		// Render colorful left-to-right luminous sweep on the exact hovered sentence + non-occluding popover BELOW it
		if !readOnly && v.nlHover != nil && v.nlHover.editorKey == key && v.nlHover.sug != nil {
			lineTop := float32(st.LineTop(v.nlHover.lineIdx) - st.ScrollY())
			lineBot := float32(st.LineTop(v.nlHover.lineIdx+1) - st.ScrollY())
			lineH := lineBot - lineTop
			if lineH < float32(tok.TextBody)*1.3 {
				lineH = float32(tok.TextBody) * 1.56
			}
			nlAnchor := v.renderNLLineSweepHighlight(tok, dark, lineTop, lineH, v.nlHover.openedAt)
			v.renderNLHoverOverlay(tok, dark, altHeld, nlAnchor, v.nlHover, func() {
				v.AltHoverPreviewQuery = ""
				v.nlHover = nil
				st.Run(editor.Cancel)
			})
		}

		// Formatting hotkeys (Ctrl+B bold, Ctrl+I italic) directly inside Live Preview
		if !readOnly && focused {
			if edEl.Shortcut(ui.Cmd, ui.KeyB) {
				v.lastFocusedLiveKey = key
				v.applyMarkdownInlineWrap("**", "**")
			}
			if edEl.Shortcut(ui.Cmd, ui.KeyI) {
				v.lastFocusedLiveKey = key
				v.applyMarkdownInlineWrap("*", "*")
			}
			if edEl.Shortcut(ui.Cmd|ui.Shift, ui.KeyM) {
				v.lastFocusedLiveKey = key
				v.InsertFootnoteAtActiveCursor()
			}
			if edEl.Shortcut(ui.Alt, ui.KeyEnter) {
				activateNLHoverForLine(st.Buffer.String(), st.Cursor(), true)
			}
			// If user pressed Esc to cancel a toolbar-injected lone `/`, cleanly strip it AND close the popup in 1 Esc
			if entry.toolbarSlashActive && edEl.Shortcut(0, ui.KeyEscape) {
				raw := st.Buffer.String()
				s := entry.toolbarSlashStart
				e := s + entry.toolbarSlashLen
				if s >= 0 && e <= len(raw) && strings.HasSuffix(raw[s:e], "/") {
					st.Buffer.Edit(editor.Edit{Start: s, End: e, Text: ""})
					st.Select(s, s)
					cleaned := st.Buffer.String()
					entry.syncedText = cleaned
					if onCommit != nil {
						entry.lastOwnedSource = onCommit(cleaned)
					}
				}
				entry.toolbarSlashActive = false
				entry.toolbarSlashStart = -1
				entry.toolbarSlashLen = 0
				entry.dismissedSlashVer = st.Buffer.Version()
				st.ShowCompletions(-1, nil)
			}
		}

		// Handle deferred focus relay & single-`+` toolbar Slash trigger
		matchesPending := !readOnly && (v.pendingFocusLiveKey == key || (v.pendingFocusLiveKey == "__tail__" && isTail))
		if matchesPending {
			edEl.Focus()
			v.lastFocusedLiveKey = key
			if v.pendingInjectSlash && len(v.SlashItems) > 0 {
				if v.MobileCompact {
					cursor := min(max(0, st.Cursor()), len(st.Buffer.String()))
					v.openMobilePickerAt(key, "slash", cursor, cursor, false, "")
				} else {
					full := st.Buffer.String()
					cursor := min(max(0, st.Cursor()), len(full))
					// Ensure `/` lands on a clean line start so ShouldTriggerSlashAt is guaranteed true
					lineStart := strings.LastIndexByte(full[:cursor], '\n') + 1
					injectStr := "/"
					slashStart := cursor
					if strings.TrimSpace(full[lineStart:cursor]) != "" {
						injectStr = "\n/"
						slashStart = cursor + 1
					}
					st.Buffer.Edit(editor.Edit{Start: cursor, End: cursor, Text: injectStr})
					nextCursor := cursor + len(injectStr)
					st.Select(nextCursor, nextCursor)
					entry.toolbarSlashStart = cursor
					entry.toolbarSlashLen = len(injectStr)
					entry.toolbarSlashActive = true
					entry.syncedText = st.Buffer.String()
					entry.lastCompletionVer = st.Buffer.Version()
					st.ShowCompletions(slashStart, buildSlashItems())
				}
			}
			v.pendingFocusLiveKey = ""
			v.pendingInjectSlash = false
		}
		// Mobile Scheme A: Silky animated inline Tufte accordion note directly beneath the paragraph (zero heavy chrome).
		if v.MobileCompact && strings.Contains(curBuf, "[^") && v.Doc != nil {
			if mbDocFN := v.parsedFootnotes(); mbDocFN != nil {
				v.renderMobileInlineFootnotes(tok, key, curBuf, mbDocFN)
			}
		}
	})
}

func (v *View) renderMobileInlineFootnotes(tok theme.Tokens, key, curBuf string, docFN *FootnoteDoc) {
	if v == nil || docFN == nil {
		return
	}
	var ids []string
	seen := map[string]bool{}
	for pos := 0; pos <= len(curBuf); {
		nl := strings.IndexByte(curBuf[pos:], '\n')
		lnEnd := len(curBuf)
		nextPos := len(curBuf) + 1
		if nl >= 0 {
			lnEnd = pos + nl
			nextPos = lnEnd + 1
		}
		lnTxt := curBuf[pos:lnEnd]
		if strings.Contains(lnTxt, "[^") && reFootnoteDefLine.FindStringIndex(lnTxt) == nil {
			for _, fm := range reMDFootnoteRef.FindAllStringSubmatchIndex(lnTxt, -1) {
				if fm[1] < len(lnTxt) && lnTxt[fm[1]] == ':' {
					continue
				}
				fid := strings.TrimSpace(lnTxt[fm[2]:fm[3]])
				if fid != "" && !seen[fid] {
					seen[fid] = true
					ids = append(ids, fid)
				}
			}
		}
		pos = nextPos
	}
	if len(ids) == 0 {
		return
	}
	for _, fid := range ids {
		fn := docFN.ByID[fid]
		if fn == nil || !v.MobileInlineFootnoteExpanded(fn.ID) {
			continue
		}
		// TODO(mygo 1.0): .Margin(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		inner := ui.Row().Key("mb-fn-card:"+key+":"+fn.ID).Style(style.Width(style.Fill), style.Margin(float32(tok.Spacing4), 0, float32(tok.Spacing4), 0), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Overflow(style.Clip)).Transition(theme.MobileInlineAccordionTransition())

		inner.Children(func() {
			// TODO(mygo 1.0): .Background(tok.Accent.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(2), style.Height(style.Fill), style.Background(tok.Accent.Alpha(0.75)))
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Gap(float32(tok.Spacing4))).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%d", fn.Number).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.NoShrink(true))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(firstNonEmpty(strings.TrimSpace(fn.Body), "暂无批注内容")).
						Style(style.FontSize(float32(tok.TextData)), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if !v.ReadOnly && v.Can(PermDocumentEdit) {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						editBtn := ui.ButtonBase().Key("mb-fn-edit:"+key+":"+fn.ID).
							Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Label("编辑批注")
						editBtn.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("编辑").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
						})
						editBtn.OnClick(func() {
							v.OpenMobileFootnoteSheet(fn.ID)
							mygo.Haptics.Selection()
						})
					}
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					foldBtn := ui.ButtonBase().Key("mb-fn-fold:"+key+":"+fn.ID).
						Style(style.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), style.Align(style.Center), style.Justify(style.Center)).Label("收起批注")
					foldBtn.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("收起").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
					})
					// TODO(mygo 1.0): this handler changes v.mobileExpandedFootnotes[fn.ID], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					foldBtn.OnClick(func() {
						v.mobileExpandedFootnotes[fn.ID] = false
						mygo.Haptics.Light()
					})
				})
			})
		})
	}
}

func slashCompletionKind(si SlashCommandItem) editor.CompletionKind {
	switch si.Kind {
	case "plate":
		return editor.CompletionModule
	case "group_table", "param_table", "data_table":
		return editor.CompletionField
	case "calculator":
		return editor.CompletionFunction
	case "timer":
		return editor.CompletionConstant
	case "checklist":
		return editor.CompletionKeyword
	case "image", "figure", "attachment":
		return editor.CompletionType
	default:
		return editor.CompletionSnippet
	}
}

func completionIconForItem(it editor.Completion) *ui.SVG {
	slash := strings.TrimSpace(it.Detail)
	switch slash {
	case "/plate":
		return lucide.Grid2x2()
	case "/group":
		return lucide.Table2()
	case "/param":
		return lucide.SlidersHorizontal()
	case "/table":
		return lucide.TableProperties()
	case "/calc":
		return lucide.Calculator()
	case "/timer":
		return lucide.Timer()
	case "/check":
		return lucide.ListChecks()
	case "/image":
		return lucide.Image()
	case "/figure":
		return lucide.Shapes()
	case "/file":
		return lucide.Paperclip()
	case "/subflow":
		return lucide.GitBranch()
	case "/prose":
		return lucide.FileText()
	case "/note":
		return lucide.PenLine()
	}
	if strings.HasPrefix(slash, "/step") {
		return lucide.Layers()
	}
	if strings.HasPrefix(it.Detail, "样本") {
		return lucide.Snowflake()
	}
	if strings.HasPrefix(it.Detail, "试剂") {
		return lucide.FlaskConical()
	}
	switch it.Detail {
	case "孔板":
		return lucide.Grid2x2()
	case "计算器":
		return lucide.Calculator()
	case "参数表":
		return lucide.SlidersHorizontal()
	case "分组", "分组表", "实验分组":
		return lucide.Table2()
	case "步骤", "步骤引用":
		return lucide.Layers()
	case "实验文档", "实验库文件":
		return lucide.FileText()
	}
	if strings.HasPrefix(it.Label, "@") {
		return lucide.Link2()
	}
	return lucide.Sparkles()
}

// renderStyledCompletionMenu renders a clean TopInspo / Notion / Linear-inspired command
// dropdown for `/`, `@`, `{@`, and `[[` completions.
// UI-18: For `/` component commands, uses a crisp 2-column visual picker (compact list on left,
// live GPU vector wireframe mini-preview on right — zero verbose text walls!).
func (v *View) renderStyledCompletionMenu(panel ui.Element, m *editor.CompletionMenu) {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	dark := t != nil && t.Dark
	items := m.Items()
	if len(items) == 0 {
		return
	}
	borderCol := tok.Border
	if dark {
		borderCol = tok.BorderStrong
	}
	isSlashMenu := strings.HasPrefix(strings.TrimSpace(items[0].Detail), "/")
	headerTitle := "插入科研组件"
	if strings.HasPrefix(items[0].Label, "@") {
		headerTitle = "引用试剂、组件或文档"
	} else if items[0].Detail == "实验库文件" || items[0].Detail == "实验文档" {
		headerTitle = "引用实验库文件"
	}

	panelW := float32(tok.Spacing48) * 6.8
	if isSlashMenu && !v.MobileCompact {
		panelW = float32(tok.Spacing48) * 9.2
	}
	if v.MobileCompact {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		if winW, _ := c.Size(); winW > 32 && panelW > winW-24 {
			panelW = winW - 24
		}
	}
	panel.Background(tok.Surface).
		Border(1, borderCol).
		Radius(float32(tok.PanelRadius)).
		Shadow(0, float32(tok.Spacing8), float32(tok.Spacing24), 0, tok.Text.Alpha(0.16)).
		Padding(float32(tok.Spacing4)).
		Width(panelW).
		MaxHeight(float32(tok.Spacing48) * 7.2)

	panel.Children(func() {
		// Micro-header with keyboard affordance hints
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(headerTitle).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			ui.Spacer()
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("↑↓ · Enter").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
		})
		// TODO(mygo 1.0): .Background(tok.Border.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Margin(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.Border.Alpha(0.55)), style.Margin(0, 0, float32(tok.Spacing4), 0))

		renderList := func() {
			// TODO(mygo 1.0): .MaxHeight(float32(tok.Spacing48) * 5.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.ScrollView().Key("slash-rows").Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*5.8)).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
					for i, it := range items {
						if i >= 40 {
							break
						}
						sel := i == m.Selected()
						row := m.Item(i).Row().FillWidth().AlignItems(style.Center).
							Gap(float32(tok.Spacing8)).
							Padding(float32(tok.Spacing4)*1.25, float32(tok.Spacing8)).
							Radius(float32(tok.ControlRadius))
						if v.MobileCompact {
							row.MinHeight(float32(tok.Spacing48))
						}
						if sel {
							row.Background(tok.AccentSoftBg)
						} else if row.Hovered() {
							row.Background(tok.Text.Alpha(0.04))
						}
						row.Children(func() {
							iconBg := tok.Elevated
							iconCol := tok.TextMuted
							if sel {
								iconBg = tok.Surface
								iconCol = tok.Accent
							}
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(iconBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Size(float32(tok.Spacing24), float32(tok.Spacing24)).Style(style.Align(style.Center), style.Justify(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(iconBg), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.65)), style.NoShrink(true)).Children(func() {
								// TODO(mygo 1.0): .TextColor(iconCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(completionIconForItem(it)).Size(float32(tok.Spacing12)+2, float32(tok.Spacing12)+2).Style(style.TextColor(iconCol))
							})
							lblCol := tok.Text
							if sel {
								lblCol = tok.Accent
							}
							// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(lblCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(it.Label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(lblCol), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
							if it.Detail != "" {
								badgeBg := tok.Elevated
								badgeFg := tok.TextMuted
								if sel {
									badgeBg = tok.Accent.Alpha(0.14)
									badgeFg = tok.Accent
								}
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(badgeBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.3, float32(tok.Spacing8)*0.65), style.Radius(float32(tok.ControlRadius)), style.Background(badgeBg), style.NoShrink(true)).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(badgeFg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(it.Detail).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(badgeFg), style.FontFeatures("tnum"), style.SingleLine(true))
								})
							}
						})
					}
				})
			})
		}

		if !isSlashMenu {
			renderList()
			return
		}

		selIdx := m.Selected()
		if selIdx < 0 || selIdx >= len(items) {
			selIdx = 0
		}
		activeItem := items[selIdx]

		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(renderList)
			// TODO(mygo 1.0): .Background(tok.Border.Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(1), style.Background(tok.Border.Alpha(0.55)))
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*3.8), style.NoShrink(true), style.Padding(float32(tok.Spacing8)), style.Gap(float32(tok.Spacing8)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				renderSlashVisualPreview(tok, activeItem)
				// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(activeItem.Label).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if activeItem.Documentation != "" {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(activeItem.Documentation).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				}
			})
		})
	})
}

// renderSlashVisualPreview draws a crisp GPU vector wireframe miniature of each scientific component
// so users recognize `/plate`, `/calc`, `/timer`, `/group`, `/table`, `/param`, `/image`, `/figure`
// instantaneously without reading paragraphs.
func renderSlashVisualPreview(tok theme.Tokens, it editor.Completion) {
	slash := strings.TrimSpace(it.Detail)
	// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Height(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Key("slash-prev:"+slash).
		Style(style.Width(float32(tok.Spacing48)*3.2), style.Height(float32(tok.Spacing48)*2.0), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.75)))
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		pad := float32(10)
		ix, iy := r.X+pad, r.Y+pad
		iw, ih := r.W-pad*2, r.H-pad*2
		mutedBar := tok.TextMuted.Alpha(0.24)
		accentSoft := tok.Accent.Alpha(0.24)
		switch slash {
		case "/plate":
			// 4x3 well plate miniature with color-coded experimental groups
			cols, rows := 4, 3
			cellW := iw / float32(cols)
			cellH := ih / float32(rows)
			rad := min(cellW, cellH) * 0.34
			rowCols := []style.Color{tok.Accent, tok.Success, tok.Warning}
			for rr := 0; rr < rows; rr++ {
				for cc := 0; cc < cols; cc++ {
					cx := ix + (float32(cc)+0.5)*cellW
					cy := iy + (float32(rr)+0.5)*cellH
					col := rowCols[rr%len(rowCols)]
					if cc == cols-1 {
						col = mutedBar
					}
					p.Fill(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, col.Alpha(0.78), rad)
				}
			}
		case "/group":
			// 3 color-coded experimental group rows
			rowCols := []style.Color{tok.Accent, tok.Success, tok.Warning}
			rh := (ih - 8) / 3
			for rr := 0; rr < 3; rr++ {
				y := iy + float32(rr)*(rh+4)
				p.Fill(ui.Rect{X: ix, Y: y, W: 6, H: rh}, rowCols[rr], 3)
				p.Fill(ui.Rect{X: ix + 12, Y: y + 3, W: iw * 0.44, H: rh - 6}, mutedBar, 3)
				p.Fill(ui.Rect{X: ix + iw*0.64, Y: y + 3, W: iw * 0.34, H: rh - 6}, accentSoft, 3)
			}
		case "/calc":
			// Centered fraction equation + highlighted result pill
			p.Fill(ui.Rect{X: ix + 6, Y: iy + 8, W: iw * 0.42, H: 8}, mutedBar, 3)
			p.Fill(ui.Rect{X: ix + 4, Y: iy + 20, W: iw * 0.46, H: 2}, tok.TextMuted.Alpha(0.55), 1)
			p.Fill(ui.Rect{X: ix + 14, Y: iy + 26, W: iw * 0.28, H: 8}, mutedBar, 3)
			p.Fill(ui.Rect{X: ix + iw*0.58, Y: iy + 12, W: iw * 0.38, H: 18}, tok.Accent.Alpha(0.22), 5)
			p.Fill(ui.Rect{X: ix + iw*0.64, Y: iy + 18, W: iw * 0.26, H: 6}, tok.Accent, 3)
			// Bottom 2 input lines
			p.Fill(ui.Rect{X: ix, Y: iy + ih - 18, W: iw * 0.44, H: 8}, mutedBar, 3)
			p.Fill(ui.Rect{X: ix + iw*0.52, Y: iy + ih - 18, W: iw * 0.48, H: 8}, mutedBar, 3)
		case "/timer":
			// Sleek compact timer strip + countdown digits bar + play pill
			cy := iy + ih*0.32
			p.Fill(ui.Rect{X: ix, Y: cy, W: iw, H: 28}, tok.Surface, 6)
			p.Fill(ui.Rect{X: ix + 8, Y: cy + 8, W: 12, H: 12}, tok.Accent, 6)
			p.Fill(ui.Rect{X: ix + 26, Y: cy + 9, W: iw * 0.36, H: 10}, tok.Accent.Alpha(0.72), 3)
			p.Fill(ui.Rect{X: ix + iw - 28, Y: cy + 6, W: 20, H: 16}, tok.Accent.Alpha(0.22), 4)
		case "/table":
			// 3x3 data matrix with shaded header row
			p.Fill(ui.Rect{X: ix, Y: iy, W: iw, H: 14}, accentSoft, 3)
			for rr := 0; rr < 3; rr++ {
				y := iy + 18 + float32(rr)*16
				for cc := 0; cc < 3; cc++ {
					cw := (iw - 8) / 3
					p.Fill(ui.Rect{X: ix + float32(cc)*(cw+4), Y: y, W: cw, H: 10}, mutedBar, 2)
				}
			}
		case "/param":
			// Compact 2-column key-value parameter strip
			for rr := 0; rr < 3; rr++ {
				y := iy + float32(rr)*20 + 6
				p.Fill(ui.Rect{X: ix, Y: y, W: iw * 0.34, H: 10}, mutedBar, 3)
				p.Fill(ui.Rect{X: ix + iw*0.42, Y: y, W: iw * 0.56, H: 10}, accentSoft, 3)
			}
		default:
			// Framed image / schematic diagram thumbnail
			p.Fill(ui.Rect{X: ix + 6, Y: iy + 4, W: iw - 12, H: ih - 8}, tok.Surface, 6)
			p.Fill(ui.Rect{X: ix + 16, Y: iy + 14, W: 14, H: 14}, tok.Accent.Alpha(0.65), 7)
			p.Fill(ui.Rect{X: ix + 14, Y: iy + ih - 24, W: iw - 28, H: 12}, tok.Success.Alpha(0.32), 4)
		}
	})
}

func (v *View) focusRelationTarget(objectID, subTarget string) {
	if objectID == "" || v.Doc == nil {
		return
	}
	if p, _ := v.findPlate(objectID); p != nil {
		if subTarget != "" {
			v.SetPlateSelection(p.ID, []string{strings.ToUpper(subTarget)})
		}
		v.ScrollToModuleID = p.ID
		return
	}
	flat, _ := flattenModules(v.Doc.Modules)
	for _, m := range flat {
		if m.ID == objectID {
			if m.Kind == "step" {
				v.ScrollToStepID = m.ID
			} else {
				v.ScrollToModuleID = m.ID
			}
			return
		}
		if m.Kind == "group_table" {
			for _, g := range v.Doc.GroupList() {
				if g.ID == objectID {
					v.ScrollToModuleID = m.ID
					return
				}
			}
		}
	}
	if stTree := ParseStepTree(v.Doc.Source, v.Doc); stTree != nil {
		for _, sn := range stTree.Flat {
			if sn.ID == objectID {
				v.ScrollToStepID = sn.ID
				return
			}
		}
	}
}

func sanitizeInlineMentionLabel(s string) string {
	s = strings.TrimSpace(s)
	repl := strings.NewReplacer("[", "(", "]", ")", "\r", " ", "\n", " ")
	return strings.TrimSpace(repl.Replace(s))
}

func (v *View) buildRelationTargetCompletions(alreadyInBraces bool) []editor.Completion {
	if alreadyInBraces {
		if v.Doc == nil {
			return nil
		}
		var out []editor.Completion
		flat, _ := flattenModules(v.Doc.Modules)
		for _, m := range flat {
			switch m.Kind {
			case "plate":
				title := firstNonEmpty(textValue(m.Data, "title"), m.ID)
				out = append(out, editor.Completion{
					Label:      "@" + title,
					Detail:     "孔板",
					Kind:       editor.CompletionModule,
					Insert:     "@" + m.ID,
					FilterText: "@" + m.ID + " " + title + " 孔板",
				})
				var p *Plate
				if m.Plate != nil {
					p = m.Plate
				} else if parsed, err := plateFromData(m.Data); err == nil {
					cp := parsed
					p = &cp
				}
				if p != nil {
					lblMap := PlateGroupLabelMap(v.Doc)
					for well, gid := range p.WellGroups() {
						gLbl := firstNonEmpty(lblMap[gid], gid)
						out = append(out, editor.Completion{
							Label:      fmt.Sprintf("@%s · %s", title, well),
							Detail:     gLbl,
							Kind:       editor.CompletionField,
							Insert:     "@" + m.ID + ":" + well,
							FilterText: "@" + m.ID + ":" + well + " " + title + " " + well + " " + gLbl,
						})
					}
				}
			case "calculator":
				title := firstNonEmpty(textValue(m.Data, "title"), "计算器")
				out = append(out, editor.Completion{
					Label:      "@" + title,
					Detail:     "计算器",
					Kind:       editor.CompletionFunction,
					Insert:     "@" + m.ID,
					FilterText: "@" + m.ID + " " + title + " 计算器",
				})
			case "step":
				title := firstNonEmpty(textValue(m.Data, "title"), m.ID)
				out = append(out, editor.Completion{
					Label:      "@步骤 · " + title,
					Detail:     "步骤",
					Kind:       editor.CompletionFunction,
					Insert:     "@" + m.ID,
					FilterText: "@" + m.ID + " " + title + " 步骤",
				})
			}
		}
		for _, g := range v.Doc.GroupList() {
			name := firstNonEmpty(g.Name, g.ID)
			out = append(out, editor.Completion{
				Label:      "@" + name,
				Detail:     "实验分组",
				Kind:       editor.CompletionVariable,
				Insert:     "@" + g.ID,
				FilterText: "@" + g.ID + " " + name + " 分组",
			})
		}
		if stTree := ParseStepTree(v.Doc.Source, v.Doc); stTree != nil {
			for _, sn := range stTree.Flat {
				if sn.SourceKind != "heading" {
					continue
				}
				out = append(out, editor.Completion{
					Label:      fmt.Sprintf("@步骤 %s · %s", sn.Number, sn.Title),
					Detail:     "步骤引用",
					Kind:       editor.CompletionFunction,
					Insert:     "@" + sn.ID,
					FilterText: "@" + sn.ID + " " + sn.Title + " " + sn.Number + " 步骤",
				})
			}
		}
		return out
	}

	// Option A: Lightweight standalone `@` entity mention popup (reagents -> doc objects -> vault docs)
	var out []editor.Completion
	seenPantry := map[string]bool{}
	for _, pm := range v.PantryCompletionItems {
		name := sanitizeInlineMentionLabel(pm.Name)
		code := firstNonEmpty(pm.LabelCode, pm.ID, name)
		if name == "" || code == "" || seenPantry[code] {
			continue
		}
		seenPantry[code] = true
		tag := "试剂"
		kind := editor.CompletionConstant
		if pm.ItemType == "biosample" {
			tag = "样本"
			kind = editor.CompletionType
		}
		switch pm.Status {
		case "expired":
			tag += " · 已过期"
		case "near_expiry":
			tag += " · 临期"
		case "exhausted":
			tag += " · 已耗尽"
		}
		out = append(out, editor.Completion{
			Label:      "@" + name,
			Detail:     tag,
			Kind:       kind,
			Insert:     fmt.Sprintf("[@%s](asterlab://pantry?code=%s)", name, url.QueryEscape(code)),
			FilterText: "@" + name + " " + pm.LabelCode + " " + pm.Location + " " + tag,
		})
	}

	if v.Doc != nil {
		flat, _ := flattenModules(v.Doc.Modules)
		for _, m := range flat {
			var detail string
			var kind editor.CompletionKind
			var fallbackTitle string
			switch m.Kind {
			case "plate":
				detail, kind, fallbackTitle = "孔板", editor.CompletionModule, "孔板"
			case "calculator":
				detail, kind, fallbackTitle = "计算器", editor.CompletionFunction, "计算器"
			case "param_table":
				detail, kind, fallbackTitle = "参数表", editor.CompletionField, "参数表"
			case "group_table":
				detail, kind, fallbackTitle = "分组表", editor.CompletionField, "实验分组"
			case "data_table":
				detail, kind, fallbackTitle = "数据表", editor.CompletionField, "数据记录表"
			default:
				continue
			}
			title := sanitizeInlineMentionLabel(firstNonEmpty(textValue(m.Data, "title"), fallbackTitle, m.ID))
			out = append(out, editor.Completion{
				Label:      "@" + title,
				Detail:     detail,
				Kind:       kind,
				Insert:     fmt.Sprintf("[@%s](#%s)", title, m.ID),
				FilterText: "@" + title + " " + m.ID + " " + detail,
			})
		}
		for _, g := range v.Doc.GroupList() {
			name := sanitizeInlineMentionLabel(firstNonEmpty(g.Name, g.ID))
			if name == "" {
				continue
			}
			out = append(out, editor.Completion{
				Label:      "@" + name,
				Detail:     "分组",
				Kind:       editor.CompletionVariable,
				Insert:     fmt.Sprintf("[@%s](#%s)", name, g.ID),
				FilterText: "@" + name + " " + g.ID + " 实验分组",
			})
		}
		if stTree := ParseStepTree(v.Doc.Source, v.Doc); stTree != nil {
			for _, sn := range stTree.Flat {
				title := sanitizeInlineMentionLabel(firstNonEmpty(sn.Title, sn.ID))
				if title == "" {
					continue
				}
				lbl := fmt.Sprintf("步骤 %s · %s", sn.Number, title)
				if sn.Number == "" {
					lbl = "步骤 · " + title
				}
				out = append(out, editor.Completion{
					Label:      "@" + lbl,
					Detail:     "步骤",
					Kind:       editor.CompletionFunction,
					Insert:     fmt.Sprintf("[@%s](#%s)", lbl, sn.ID),
					FilterText: "@" + lbl + " " + sn.ID + " " + title + " 步骤",
				})
			}
		}
	}

	for _, tgt := range v.VaultCompletionTargets {
		tgt = strings.TrimSpace(tgt)
		if tgt == "" {
			continue
		}
		base := strings.TrimSuffix(filepath.Base(tgt), filepath.Ext(tgt))
		insert := "[[" + tgt + "|" + base + "]]"
		if strings.TrimSuffix(tgt, filepath.Ext(tgt)) == base {
			insert = "[[" + tgt + "]]"
		}
		out = append(out, editor.Completion{
			Label:      "@" + base,
			Detail:     "实验文档",
			Kind:       editor.CompletionSnippet,
			Insert:     insert,
			FilterText: "@" + base + " " + tgt + " 实验文档",
		})
	}
	return out
}

func isAtTriggerBoundaryRune(r rune) bool {
	if unicode.IsSpace(r) || unicode.Is(unicode.Han, r) {
		return true
	}
	switch r {
	case '(', '[', '{', ',', ':', ';', '，', '、', '：', '；', '（', '【', '「':
		return true
	}
	return false
}

func findRelationAtTrigger(text string, cursor int) (atPos int, alreadyInBraces bool, ok bool) {
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(text) {
		cursor = len(text)
	}
	lineStart := strings.LastIndexByte(text[:cursor], '\n') + 1
	before := text[lineStart:cursor]
	// Case 1: Inside `{@ ...` (backward compatible for attach/plate relations)
	openBrace := strings.LastIndexByte(before, '{')
	closeBrace := strings.LastIndexByte(before, '}')
	if openBrace >= 0 && closeBrace <= openBrace {
		if atIdx := strings.LastIndexByte(before[openBrace:], '@'); atIdx >= 0 {
			absAt := lineStart + openBrace + atIdx
			tail := text[absAt+1 : cursor]
			if !strings.ContainsAny(tail, " \t}") {
				return absAt, true, true
			}
		}
	}
	// Case 2: Zero-brace standalone `@` (start of line, punctuation, whitespace, or CJK character; NEVER `#@` or email!)
	atIdx := strings.LastIndexByte(before, '@')
	if atIdx < 0 {
		return 0, false, false
	}
	if atIdx > 0 {
		prevRune, _ := utf8.DecodeLastRuneInString(before[:atIdx])
		if !isAtTriggerBoundaryRune(prevRune) {
			return 0, false, false
		}
	}
	absAt := lineStart + atIdx
	tail := text[absAt+1 : cursor]
	if strings.ContainsAny(tail, " \t}\n])") {
		return 0, false, false
	}
	return absAt, false, true
}

func findWikiTrigger(text string, cursor int) (int, bool) {
	lineStart := strings.LastIndexByte(text[:cursor], '\n') + 1
	before := text[lineStart:cursor]
	open := strings.LastIndex(before, "[[")
	close := strings.LastIndex(before, "]]")
	if open < 0 || close > open {
		return 0, false
	}
	return lineStart + open, true
}

var reSlashSentinel = regexp.MustCompile(`__ASTER_SLASH__([^|]+)\|([^|]*)\|([^_]*)__`)

func extractSlashSentinel(text string, items []SlashCommandItem) (cleaned string, chosen SlashCommandItem, slashPos int, ok bool) {
	m := reSlashSentinel.FindStringSubmatchIndex(text)
	if m == nil {
		return text, SlashCommandItem{}, 0, false
	}
	cmdID := text[m[2]:m[3]]
	kind := text[m[4]:m[5]]
	preset := text[m[6]:m[7]]
	slashPos = m[0]
	cleaned = text[:m[0]] + text[m[1]:]
	// Trim redundant trailing horizontal whitespace on the slash line
	cleaned = strings.TrimRightFunc(cleaned, func(r rune) bool { return unicode.IsSpace(r) && r != '\n' })
	for _, it := range items {
		if it.CommandID == cmdID && it.Kind == kind && it.Preset == preset {
			return cleaned, it, slashPos, true
		}
	}
	return cleaned, SlashCommandItem{CommandID: cmdID, Kind: kind, Preset: preset}, slashPos, true
}

// renderRelationHoverContent renders the unified scientific context card shared by
// Live Preview hover, Embed Card chip hover, and Plate well reverse inspection.
func (v *View) renderRelationHoverContent(tok theme.Tokens, rr ResolvedRelation) {
	c := ui.Current()
	t := c.Theme()
	dark := t != nil && t.Dark
	idxMap := plateGroupPaletteMap(v.Doc, nil)
	allRels := ResolveRelations(v.Doc)

	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .MaxWidth(float32(tok.Spacing48) * 7) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Gap(float32(tok.Spacing8)), style.MaxWidth(float32(tok.Spacing48)*7)).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.Link2()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Accent))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(filepath.Base(rr.Asset)).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
			if rr.Timepoint != "" {
				components.Badge(rr.Timepoint)
			}
			if rr.FOV > 0 {
				components.Badge(fmt.Sprintf("FOV %d", rr.FOV))
			}
		})
		for _, tc := range rr.Contexts {
			tc := tc
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.Gap(float32(tok.Spacing4))).Children(func() {
				if !tc.Valid {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(tc.Diagnostic).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Warning))
					return
				}
				title := tc.ObjectTitle
				if tc.SubTarget != "" {
					title += " · 孔 " + tc.SubTarget
				}
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
					if tc.GroupID != "" {
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(plateui.GroupColorIndexed(tc.GroupID, idxMap, dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Size(float32(tok.Spacing8), float32(tok.Spacing8)).
							Style(style.Radius(float32(tok.ControlRadius)), style.Background(plateui.GroupColorIndexed(tc.GroupID, idxMap, dark)))
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					ui.Spacer()
					if tc.Excluded {
						components.Badge("异常孔", components.BadgeOptions{Tone: components.BadgeWarning})
					}
				})
				var details []string
				if tc.GroupName != "" {
					details = append(details, "组别: "+tc.GroupName)
				}
				if tc.WellRole != "" {
					details = append(details, "角色: "+tc.WellRole)
				}
				for k, val := range tc.Factors {
					details = append(details, k+"="+val)
				}
				if len(details) > 0 {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(strings.Join(details, " · ")).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				}
				if tc.SubTarget != "" {
					siblings := RelationsForTarget(allRels, tc.ObjectID, tc.SubTarget)
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("该孔已关联 %d 条实验图像/附件记录", len(siblings)).
						Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Accent), style.FontFeatures("tnum"))
				}
			})
		}
		if rr.Note != "" {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("备注: "+rr.Note).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
	})
}

// OpenMobilePickerSheet opens the full-width bottom Sheet picker for "slash" (/) or "mention" (@).
func (v *View) OpenMobilePickerSheet(mode string) {
	if v == nil || v.ReadOnly || v.LabMode {
		return
	}
	if mode != "mention" {
		mode = "slash"
	}
	targetKey, ent := v.targetWritableLiveEntry()
	off := 0
	if ent != nil && ent.state != nil && ent.state.Buffer != nil {
		off = min(max(0, ent.state.Cursor()), len(ent.state.Buffer.String()))
	}
	v.openMobilePickerAt(targetKey, mode, off, off, false, "")
}

func (v *View) openMobilePickerAt(targetKey, mode string, replaceStart, replaceEnd int, inBraces bool, query string) {
	if mode != "mention" {
		mode = "slash"
	}
	v.mobilePickerMode = mode
	v.mobilePickerTargetKey = targetKey
	v.mobilePickerReplaceStart = replaceStart
	v.mobilePickerReplaceEnd = replaceEnd
	v.mobilePickerInBraces = inBraces
	v.mobilePickerQuery = query
	v.mobilePickerOpen = true
	if v.MobileCompact {
		mygo.Haptics.Selection()
	}
}

func (v *View) renderMobilePickerSheet(tok theme.Tokens) {
	if v == nil {
		return
	}
	if !v.MobileCompact {
		v.mobilePickerOpen = false
		return
	}
	isMention := v.mobilePickerMode == "mention"
	title := "插入科学组件 (/)"
	searchPh := "搜索组件、步骤、表格或 / 命令…"
	if isMention {
		title = "引用试剂、组件或文档 (@)"
		searchPh = "搜索试剂、样本、孔板、步骤或文档…"
	}

	mobile.Sheet(&v.mobilePickerOpen, mobile.SheetOptions{
		Detents:    []float32{0.62, 0.92},
		Background: &tok.Surface,
		Label:      title,
	}, func() {
		q := strings.ToLower(strings.TrimSpace(v.mobilePickerQuery))
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key("mb-picker-sheet:"+v.mobilePickerMode).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing16), float32(tok.Spacing16), float32(tok.Spacing16)), style.Gap(float32(tok.Spacing12))).Children(func() {
			// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				ico := lucide.Plus()
				if isMention {
					ico = lucide.AtSign()
				}
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(ico).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(tok.Accent))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				clsBtn := ui.ButtonBase().Key("mb-pk-close").Size(float32(tok.Spacing48), float32(tok.Spacing48)).
					Style(style.Radius(float32(tok.ControlRadius)), style.Align(style.Center), style.Justify(style.Center)).Label("关闭选择器")
				clsBtn.Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.X()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(tok.TextMuted))
				})
				// TODO(mygo 1.0): this handler changes v.mobilePickerOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				clsBtn.OnClick(func() {
					v.mobilePickerOpen = false
				})
			})

			ui.Box().Style(style.Width(style.Fill)).Children(func() {
				components.TextBox(&v.mobilePickerQuery, components.TextBoxOptions{
					LeadingIcon: lucide.Search(),
				}).FillWidth().MinHeight(float32(tok.Spacing48)).Placeholder(searchPh).Keyboard(ui.KeyboardSearch)
			})

			ui.ScrollView().Key("mb-pk-scroll").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0)).Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if !isMention {
						shown := 0
						for idx, si := range v.SlashItems {
							if q != "" {
								hay := strings.ToLower(si.Label + " " + si.Slash + " " + si.Detail + " " + si.SearchTerms)
								if !strings.Contains(hay, q) {
									continue
								}
							}
							shown++
							si := si
							comp := editor.Completion{Label: si.Label, Detail: si.Slash}
							// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							row := ui.ButtonBase().Key(fmt.Sprintf("mb-pk-slash:%d:%s", idx, si.CommandID)).
								Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.65))).
								Label(si.Label)
							// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
							if row.Pressed() {
								// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								row.Background(tok.AccentSoftBg).Border(1, tok.Accent.Alpha(0.45))
							}
							row.Children(func() {
								// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Size(float32(tok.Spacing32), float32(tok.Spacing32)).Style(style.Align(style.Center), style.Justify(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.75)), style.NoShrink(true)).Children(func() {
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Icon(completionIconForItem(comp)).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(tok.Accent))
									})
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(si.Label).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
										if si.Detail != "" {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(si.Detail).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
										}
									})
									if si.Slash != "" {
										// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.NoShrink(true)).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(si.Slash).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.FontFeatures("tnum"), style.SingleLine(true))
										})
									}
								})
							})
							row.OnClick(func() {
								mygo.Haptics.Selection()
								v.applyMobileSlashSelection(si)
								v.mobilePickerOpen = false
							})
						}
						if shown == 0 {
							// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("未找到匹配的组件命令").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							})
						}
						return
					}

					items := v.buildRelationTargetCompletions(v.mobilePickerInBraces)
					shown := 0
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for idx, it := range items {
						if q != "" {
							hay := strings.ToLower(it.Label + " " + it.Detail + " " + it.FilterText)
							if !strings.Contains(hay, q) {
								continue
							}
						}
						shown++
						it := it
						// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						row := ui.ButtonBase().Key(fmt.Sprintf("mb-pk-at:%d:%s", idx, it.Insert)).
							Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.65))).
							Label(it.Label)
						// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
						if row.Pressed() {
							// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							row.Background(tok.AccentSoftBg).Border(1, tok.Accent.Alpha(0.45))
						}
						row.Children(func() {
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing12))).Children(func() {
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Border(tok.Border.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Size(float32(tok.Spacing32), float32(tok.Spacing32)).Style(style.Align(style.Center), style.Justify(style.Center), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border.Alpha(0.75)), style.NoShrink(true)).Children(func() {
									// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(completionIconForItem(it)).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(style.TextColor(tok.Accent))
								})
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(it.Label).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
								if it.Detail != "" {
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.AccentSoftBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.AccentSoftBg), style.NoShrink(true)).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(it.Detail).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
									})
								}
							})
						})
						row.OnClick(func() {
							mygo.Haptics.Selection()
							v.applyMobileMentionSelection(it)
							v.mobilePickerOpen = false
						})
					}
					if shown == 0 {
						// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.MinHeight(float32(tok.Spacing48)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("未找到匹配的试剂、组件或文档").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						})
					}
				})
			})
		})
	})
}

func (v *View) applyMobileSlashSelection(si SlashCommandItem) {
	if v == nil {
		return
	}
	insertAt := -1
	stepID := ""
	if v.liveEditors != nil {
		if ent := v.liveEditors[v.mobilePickerTargetKey]; ent != nil && ent.state != nil && ent.state.Buffer != nil && !ent.state.ReadOnly {
			stepID = ent.stepID
			bufStr := ent.state.Buffer.String()
			s := min(max(0, v.mobilePickerReplaceStart), len(bufStr))
			e := min(max(s, v.mobilePickerReplaceEnd), len(bufStr))
			if e > s {
				ent.state.Buffer.Edit(editor.Edit{Start: s, End: e, Text: ""})
				ent.state.Select(s, s)
				v.commitLiveEditorEntry(v.mobilePickerTargetKey, ent)
			}
			insertAt = ent.docOffset + s
		}
	}
	if v.OnExecuteSlash != nil {
		v.OnExecuteSlash(si, stepID, insertAt)
		return
	}
	if v.Doc != nil && v.OnChange != nil && si.Kind != "" {
		blk := DefaultStarterBlockWithPrefs(v.Doc, stepID, si.Kind, v.DefaultPlateFormat, v.DefaultExcessPct)
		if nextSrc, _, err := InsertTopLevelModuleInSource(v.Doc.Source, insertAt, blk); err == nil {
			v.OnChange(nextSrc)
		}
	}
}

func (v *View) applyMobileMentionSelection(it editor.Completion) {
	if v == nil || it.Insert == "" {
		return
	}
	if v.liveEditors != nil {
		targetKey := v.mobilePickerTargetKey
		ent := v.liveEditors[targetKey]
		if ent == nil {
			targetKey, ent = v.targetWritableLiveEntry()
		}
		if ent != nil && ent.state != nil && ent.state.Buffer != nil && !ent.state.ReadOnly {
			bufStr := ent.state.Buffer.String()
			s := min(max(0, v.mobilePickerReplaceStart), len(bufStr))
			e := min(max(s, v.mobilePickerReplaceEnd), len(bufStr))
			if targetKey != v.mobilePickerTargetKey {
				s = min(max(0, ent.state.Cursor()), len(bufStr))
				e = s
			}
			ent.state.Buffer.Edit(editor.Edit{Start: s, End: e, Text: it.Insert})
			nextCur := s + len(it.Insert)
			ent.state.Select(nextCur, nextCur)
			v.commitLiveEditorEntry(targetKey, ent)
			return
		}
	}
	if v.Doc != nil && v.OnChange != nil {
		src := v.Doc.Source
		insPos := len(src)
		if fnDoc := v.parsedFootnotes(); fnDoc != nil && fnDoc.TrailingDefStart >= 0 && fnDoc.TrailingDefStart < insPos {
			insPos = fnDoc.TrailingDefStart
		}
		if nextSrc, err := ReplaceByteRange(src, insPos, insPos, it.Insert); err == nil {
			v.OnChange(nextSrc)
		}
	}
}
