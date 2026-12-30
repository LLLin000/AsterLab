package shell

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

// TagsCapsuleState tracks the progressive #tag collapsible capsule mounted beside
// the left-sidebar quick filter without introducing a 4th column (FS-2026-019 D-019-1).
type TagsCapsuleState struct {
	Expanded  bool
	ActiveTag string
	revSig    *ui.Signal[int]
}

func (c *TagsCapsuleState) ensureRev() *ui.Signal[int] {
	if c.revSig == nil {
		c.revSig = ui.NewSignal(0)
	}
	return c.revSig
}

func (c *TagsCapsuleState) bumpRev() {
	if c == nil {
		return
	}
	if c.revSig != nil {
		c.revSig.Set(c.revSig.Peek() + 1)
	}
}

// Toggle flips the expanded state of the progressive tag capsule.
func (c *TagsCapsuleState) Toggle() bool {
	if c == nil {
		return false
	}
	c.Expanded = !c.Expanded
	return c.Expanded
}

// TagAggregate summarizes a canonical tag (without leading '#') and its document count,
// including nested descendant roll-ups (e.g. #assay/elisa counts toward #assay).
type TagAggregate struct {
	Tag       string
	Count     int
	DirectCnt int
}

// AggregateTagCounts computes deterministic tag counts (nested roll-up enabled).
func AggregateTagCounts(tagsByPath map[string][]string) []TagAggregate {
	directDocs := map[string]map[string]struct{}{}
	rollupDocs := map[string]map[string]struct{}{}
	displayName := map[string]string{}

	addDoc := func(m map[string]map[string]struct{}, key, rel string) {
		set, ok := m[key]
		if !ok {
			set = map[string]struct{}{}
			m[key] = set
		}
		set[rel] = struct{}{}
	}

	for rel, tags := range tagsByPath {
		for _, raw := range tags {
			norm := normalizeTagToken(raw)
			if norm == "" {
				continue
			}
			low := strings.ToLower(norm)
			if _, exists := displayName[low]; !exists {
				displayName[low] = norm
			}
			addDoc(directDocs, low, rel)
			parts := strings.Split(low, "/")
			for i := 1; i <= len(parts); i++ {
				ancestor := strings.Join(parts[:i], "/")
				if _, exists := displayName[ancestor]; !exists {
					origParts := strings.Split(norm, "/")
					displayName[ancestor] = strings.Join(origParts[:i], "/")
				}
				addDoc(rollupDocs, ancestor, rel)
			}
		}
	}

	out := make([]TagAggregate, 0, len(rollupDocs))
	for low, set := range rollupDocs {
		out = append(out, TagAggregate{
			Tag:       displayName[low],
			Count:     len(set),
			DirectCnt: len(directDocs[low]),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return strings.ToLower(out[i].Tag) < strings.ToLower(out[j].Tag)
	})
	return out
}

func normalizeTagToken(raw string) string {
	t := strings.TrimSpace(raw)
	t = strings.TrimPrefix(t, "#")
	t = strings.Trim(t, "/")
	if t == "" || strings.ContainsAny(t, " \t\r\n") {
		return ""
	}
	if isAllDigitsTag(t) {
		return ""
	}
	return t
}

func isAllDigitsTag(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

var hexColorTagRe = regexp.MustCompile(`^[0-9a-fA-F]{3,8}$`)

// RenderTagsCapsule renders the compact, progressive #tag collapsible capsule right
// beside the left-sidebar quick filter input (never adding a 4th column).
func (s *Shell) RenderTagsCapsule(tok theme.Tokens, state *TagsCapsuleState, onSelectTag func(tag string)) {
	if state == nil {
		return
	}
	rev := state.ensureRev()
	ui.Dynamic(func() {
		_ = rev.Get()
		stats := AggregateTagCounts(s.VaultTagsByPath)
		label := "标签"
		if len(stats) > 0 {
			label = fmt.Sprintf("标签 %d", len(stats))
		}
		chevron := lucide.ChevronRight()
		if state.Expanded {
			chevron = lucide.ChevronDown()
		}

		btn := ui.ButtonBase().Key("sidebar-tags-capsule").Label(label).Style(
			style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
			style.Radius(float32(tok.PillRadius)),
			style.Background(func() style.Color {
				if state.Expanded || state.ActiveTag != "" {
					return tok.SelectedRow
				}
				return tok.RecessedWell
			}()),
			style.Hover(style.Background(tok.GhostHover)),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing4)),
			style.NoShrink(true),
		).OnClick(func() {
			state.Toggle()
			state.bumpRev()
			if s != nil {
				s.Invalidate()
			}
		})
		btn.Children(func() {
			ui.Icon(lucide.Hash()).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
			ui.Text(label).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.FontFeatures("tnum"), style.SingleLine(true))
			ui.Icon(chevron).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
		})

		if !state.Expanded {
			return
		}
		ui.Row().Key("sidebar-tags-capsule-drawer").Style(
			style.Width(style.Fill),
			style.Wrap(true),
			style.Gap(float32(tok.Spacing4)),
			style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
		).Children(func() {
			if len(stats) == 0 {
				ui.Text("在笔记中输入 #标签 即可聚合").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
				)
				return
			}
			for _, st := range stats {
				st := st
				active := strings.EqualFold(state.ActiveTag, st.Tag)
				bg := tok.RecessedWell
				if active {
					bg = tok.SelectedRow
				}
				chip := ui.ButtonBase().Key("sidebar-tag-chip-"+st.Tag).Label("#"+st.Tag).Style(
					style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
					style.Radius(float32(tok.PillRadius)),
					style.Background(bg),
					style.Hover(style.Background(tok.GhostHover)),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing4)),
				).OnClick(func() {
					if active {
						state.ActiveTag = ""
					} else {
						state.ActiveTag = st.Tag
					}
					if onSelectTag != nil {
						onSelectTag(state.ActiveTag)
					}
					state.bumpRev()
					if s != nil {
						s.Invalidate()
					}
				})
				chip.Children(func() {
					ui.Text("#"+st.Tag).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true))
					ui.Text(fmt.Sprintf("%d", st.Count)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.SingleLine(true))
				})
			}
		})
	})
}

// TagRenameEdit represents a planned rewrite for a single unsealed document.
type TagRenameEdit struct {
	RelPath      string
	Original     string
	Updated      string
	Replacements int
}

// TagRenamePlan summarizes the preview of a global #tag rename (FS-2026-019 D-019-2).
type TagRenamePlan struct {
	OldTag             string
	NewTag             string
	Edits              []TagRenameEdit
	TotalReplacements  int
	SkippedSealedCount int
	SkippedSealedPaths []string
}

// TagRenameResult reports the outcome of applying a TagRenamePlan.
type TagRenameResult struct {
	UpdatedFiles       int
	TotalReplacements  int
	SkippedSealedCount int
	SkippedSealedPaths []string
	FailedPaths        []string
	SummaryMessage     string
}

// PlanGlobalTagRename builds a deterministic global #tag rename plan across docs.
// Documents where isSealed(rel) reports true are strictly skipped (never modifying
// 21 CFR Part 11 signed records) and explicitly counted in SkippedSealedCount / SkippedSealedPaths.
func PlanGlobalTagRename(docs map[string]string, oldTag, newTag string, isSealed func(rel string) bool) (TagRenamePlan, error) {
	oldNorm := normalizeTagToken(oldTag)
	newNorm := normalizeTagToken(newTag)
	if oldNorm == "" {
		return TagRenamePlan{}, fmt.Errorf("旧标签名无效: %q", oldTag)
	}
	if newNorm == "" {
		return TagRenamePlan{}, fmt.Errorf("新标签名无效: %q", newTag)
	}

	keys := make([]string, 0, len(docs))
	for k := range docs {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	plan := TagRenamePlan{
		OldTag: oldNorm,
		NewTag: newNorm,
	}

	for _, rel := range keys {
		src := docs[rel]
		updated, count := rewriteTagInMarkdown(src, oldNorm, newNorm)
		if count == 0 {
			continue
		}
		if isSealed != nil && isSealed(rel) {
			plan.SkippedSealedCount++
			plan.SkippedSealedPaths = append(plan.SkippedSealedPaths, rel)
			continue
		}
		plan.Edits = append(plan.Edits, TagRenameEdit{
			RelPath:      rel,
			Original:     src,
			Updated:      updated,
			Replacements: count,
		})
		plan.TotalReplacements += count
	}
	return plan, nil
}

// PlanGlobalTagRename plans a global #tag rename bound to Shell.IsDocumentSealed.
func (s *Shell) PlanGlobalTagRename(docs map[string]string, oldTag, newTag string) (TagRenamePlan, error) {
	var sealCheck func(rel string) bool
	if s != nil && s.IsDocumentSealed != nil {
		sealCheck = func(rel string) bool {
			return s.IsDocumentSealed(rel)
		}
	}
	return PlanGlobalTagRename(docs, oldTag, newTag, sealCheck)
}

// ApplyGlobalTagRename writes each planned edit via writeDoc and returns a user-facing
// summary explicitly disclosing how many sealed documents were skipped.
func ApplyGlobalTagRename(plan TagRenamePlan, writeDoc func(rel, content string) error) TagRenameResult {
	res := TagRenameResult{
		SkippedSealedCount: plan.SkippedSealedCount,
		SkippedSealedPaths: append([]string(nil), plan.SkippedSealedPaths...),
	}
	for _, edit := range plan.Edits {
		if writeDoc != nil {
			if err := writeDoc(edit.RelPath, edit.Updated); err != nil {
				res.FailedPaths = append(res.FailedPaths, edit.RelPath)
				continue
			}
		}
		res.UpdatedFiles++
		res.TotalReplacements += edit.Replacements
	}
	if res.SkippedSealedCount > 0 {
		res.SummaryMessage = fmt.Sprintf(
			"已将 #%s 重命名为 #%s（更新 %d 篇，跳过 %d 篇已封存文档）",
			plan.OldTag, plan.NewTag, res.UpdatedFiles, res.SkippedSealedCount,
		)
	} else {
		res.SummaryMessage = fmt.Sprintf(
			"已将 #%s 重命名为 #%s（更新 %d 篇）",
			plan.OldTag, plan.NewTag, res.UpdatedFiles,
		)
	}
	return res
}

// rewriteTagInMarkdown replaces matching YAML frontmatter `tags:` entries and inline
// `#tag` tokens (including nested descendants like `#old/sub` -> `#new/sub`) while
// strictly ignoring fenced code blocks, inline code spans, headings (`# Title`),
// URL fragments, hex colors (`#ffffff`), and pure numeric tokens (`#123`).
func rewriteTagInMarkdown(src, oldTag, newTag string) (string, int) {
	if src == "" {
		return src, 0
	}
	oldLow := strings.ToLower(oldTag)
	oldPrefix := oldLow + "/"
	matchAndReplace := func(tok string) (string, bool) {
		low := strings.ToLower(tok)
		if low == oldLow {
			return newTag, true
		}
		if strings.HasPrefix(low, oldPrefix) {
			return newTag + tok[len(oldTag):], true
		}
		return tok, false
	}

	lineSep := "\n"
	if strings.Contains(src, "\r\n") {
		lineSep = "\r\n"
	}
	lines := strings.Split(src, lineSep)
	total := 0
	inFrontmatter := len(lines) > 0 && strings.TrimSpace(lines[0]) == "---"
	inTagsList := false
	inFence := false
	fenceChar := byte(0)

	for i, line := range lines {
		if inFrontmatter {
			if i > 0 && (strings.TrimSpace(line) == "---" || strings.TrimSpace(line) == "...") {
				inFrontmatter = false
				inTagsList = false
				continue
			}
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "tags:") {
				after := strings.TrimSpace(strings.TrimPrefix(trim, "tags:"))
				if after == "" {
					inTagsList = true
					continue
				}
				inTagsList = false
				if strings.HasPrefix(after, "[") && strings.HasSuffix(after, "]") {
					inner := after[1 : len(after)-1]
					items := strings.Split(inner, ",")
					changed := false
					for idx, it := range items {
						rawIt := strings.TrimSpace(it)
						quote := ""
						if len(rawIt) >= 2 && (rawIt[0] == '"' || rawIt[0] == '\'') && rawIt[len(rawIt)-1] == rawIt[0] {
							quote = string(rawIt[0])
							rawIt = rawIt[1 : len(rawIt)-1]
						}
						hasHash := strings.HasPrefix(rawIt, "#")
						clean := strings.TrimPrefix(rawIt, "#")
						if repl, ok := matchAndReplace(clean); ok {
							prefix := ""
							if hasHash {
								prefix = "#"
							}
							lead := it[:len(it)-len(strings.TrimLeft(it, " \t"))]
							trail := it[len(strings.TrimRight(it, " \t")):]
							items[idx] = lead + quote + prefix + repl + quote + trail
							total++
							changed = true
						}
					}
					if changed {
						pos := strings.Index(line, "[")
						end := strings.LastIndex(line, "]")
						lines[i] = line[:pos+1] + strings.Join(items, ",") + line[end:]
					}
				}
				continue
			}
			if inTagsList {
				if strings.HasPrefix(trim, "- ") {
					val := strings.TrimSpace(strings.TrimPrefix(trim, "- "))
					quote := ""
					if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
						quote = string(val[0])
						val = val[1 : len(val)-1]
					}
					hasHash := strings.HasPrefix(val, "#")
					clean := strings.TrimPrefix(val, "#")
					if repl, ok := matchAndReplace(clean); ok {
						dashPos := strings.Index(line, "- ")
						prefix := ""
						if hasHash {
							prefix = "#"
						}
						lines[i] = line[:dashPos+2] + quote + prefix + repl + quote
						total++
					}
					continue
				}
				if trim != "" && !strings.HasPrefix(trim, "#") {
					inTagsList = false
				}
			}
			continue
		}

		trimLeft := strings.TrimLeft(line, " \t")
		if len(trimLeft) >= 3 && (trimLeft[0] == '`' || trimLeft[0] == '~') {
			ch := trimLeft[0]
			if trimLeft[1] == ch && trimLeft[2] == ch {
				if !inFence {
					inFence = true
					fenceChar = ch
				} else if ch == fenceChar {
					inFence = false
					fenceChar = 0
				}
				continue
			}
		}
		if inFence {
			continue
		}

		updatedLine, n := replaceInlineTagsInLine(line, matchAndReplace)
		if n > 0 {
			lines[i] = updatedLine
			total += n
		}
	}

	if total == 0 {
		return src, 0
	}
	return strings.Join(lines, lineSep), total
}

func replaceInlineTagsInLine(line string, match func(tok string) (string, bool)) (string, int) {
	var b strings.Builder
	b.Grow(len(line))
	n := len(line)
	inCode := false
	replaced := 0

	for i := 0; i < n; {
		ch := line[i]
		if ch == '`' {
			inCode = !inCode
			b.WriteByte(ch)
			i++
			continue
		}
		if !inCode && ch == '#' {
			// Check left boundary: start-of-line, whitespace, or CJK/punctuation delimiter.
			validLeft := i == 0
			if !validLeft {
				r, _ := utf8.DecodeLastRuneInString(line[:i])
				validLeft = unicode.IsSpace(r) || r == '(' || r == '[' || r == '（' || r == '，' || r == '。' || r == '、' || r == ';' || r == '；' || r == ':' || r == '：'
			}
			// Reject markdown headings ("# Title", "## Sub") and standalone "#".
			if validLeft && i+1 < n {
				nextR, _ := utf8.DecodeRuneInString(line[i+1:])
				if !unicode.IsSpace(nextR) && nextR != '#' {
					j := i + 1
					for j < n {
						r, sz := utf8.DecodeRuneInString(line[j:])
						if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '/' {
							j += sz
							continue
						}
						break
					}
					tok := line[i+1 : j]
					if tok != "" && !isAllDigitsTag(tok) && !hexColorTagRe.MatchString(tok) {
						if repl, ok := match(tok); ok {
							b.WriteByte('#')
							b.WriteString(repl)
							replaced++
							i = j
							continue
						}
					}
				}
			}
		}
		b.WriteByte(ch)
		i++
	}
	if replaced == 0 {
		return line, 0
	}
	return b.String(), replaced
}
