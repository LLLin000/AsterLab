package shell

import (
	"path/filepath"
	"strings"
	"unicode"

	"asterlab-mygo-prototype/internal/vault"
)

// ChinesePinyinInitials converts Chinese characters in s to their lowercase Pinyin
// initial letters while preserving ASCII letters/digits lowercased.
// E.g. "创面愈合实验.md" -> "cmyhsymd", "细胞活力" -> "xbhl".
func ChinesePinyinInitials(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r < 0x80 {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(unicode.ToLower(r))
			}
			continue
		}
		if full := PrimaryPinyinForRune(r); len(full) > 0 {
			b.WriteByte(full[0])
		}
	}
	return b.String()
}

// ChinesePinyinFull expands Chinese characters in s to their primary lowercase
// pinyin syllables while keeping ASCII alphanumerics.
// E.g. "细胞活力" -> "xibaohuoli", "生物膜" -> "shengwumo".
func ChinesePinyinFull(s string) string {
	var b strings.Builder
	b.Grow(len(s) * 2)
	for _, r := range s {
		if r < 0x80 {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(unicode.ToLower(r))
			}
			continue
		}
		if full := PrimaryPinyinForRune(r); len(full) > 0 {
			b.WriteString(full)
		}
	}
	return b.String()
}

func matchTagTerm(tags []string, t SearchTerm) bool {
	if t.Value == "" {
		return true
	}
	for _, tg := range tags {
		p := GetPreparedFuzzyText(tg)
		if _, ok := FuzzyMatchTermPrepared(p, t); ok {
			return true
		}
	}
	return false
}

func matchLiteralOnlyTerm(p *PreparedFuzzyText, t SearchTerm) (int, bool) {
	if p == nil || p.Raw == "" {
		return 0, false
	}
	if t.Value == "" {
		return 0, true
	}
	if t.Mask != 0 && (p.LiteralMask&t.Mask) != t.Mask {
		return 0, false
	}
	sc, _, ok := matchLiteralPrepared(p, t)
	return sc, ok
}

// ScoreTreeFilter evaluates a leaf vault TreeNode against a sidebar quick-filter query,
// returning a relevance score and whether the node matches.
// Supported space-separated AND tokens:
//   - `ext:csv` / `ext:.png` / `ext:md` (extension filter; `!ext:png` negates)
//   - `#tag` (frontmatter / indexed tag filter, supporting folded & pinyin; `!#tag` negates)
//   - `!term` (negation for any fuzzy/pinyin/literal term)
//   - plain literal, folded scientific text, fzf-v2 fuzzy, and syllable-anchored CJK Pinyin
//     (full: "shengwumo", initials: "swm", mixed: "shengwm"/"swmo"/"shuinj"/"xib"/"chuangm")
func ScoreTreeFilter(node *vault.TreeNode, query string, extraTags []string) (int, bool) {
	if node == nil || node.IsDir {
		return 0, false
	}
	pq := ParseSearchQuery(query)
	if len(pq.Terms) == 0 {
		return 0, true
	}

	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(node.RelPath), "."))
	title := node.Name
	var tags []string
	if node.Entry != nil {
		if strings.TrimSpace(node.Entry.Title) != "" {
			title = node.Entry.Title
		}
		tags = append(tags, node.Entry.Tags...)
	}
	if len(extraTags) > 0 {
		tags = append(tags, extraTags...)
	}

	nameExt := filepath.Ext(node.Name)
	nameStem := strings.TrimSuffix(node.Name, nameExt)
	if nameStem == "" {
		nameStem = node.Name
	}
	relExt := filepath.Ext(node.RelPath)
	relStem := strings.TrimSuffix(node.RelPath, relExt)
	if relStem == "" {
		relStem = node.RelPath
	}

	titlePrep := GetPreparedFuzzyText(title)
	nameStemPrep := GetPreparedFuzzyText(nameStem)
	relStemPrep := GetPreparedFuzzyText(relStem)
	namePrep := GetPreparedFuzzyText(node.Name)
	relPrep := GetPreparedFuzzyText(node.RelPath)

	matchFuzzyTerm := func(t SearchTerm) (int, bool) {
		best := -1 << 30
		matched := false
		if sc, ok := FuzzyMatchTermPrepared(titlePrep, t); ok {
			sc += 2000
			if !matched || sc > best {
				best, matched = sc, true
			}
		}
		if nameStem != title {
			if sc, ok := FuzzyMatchTermPrepared(nameStemPrep, t); ok {
				sc += 1200
				if !matched || sc > best {
					best, matched = sc, true
				}
			}
		}
		if sc, ok := matchLiteralOnlyTerm(namePrep, t); ok {
			sc += 1000
			if !matched || sc > best {
				best, matched = sc, true
			}
		}
		if relStem != nameStem {
			if sc, ok := FuzzyMatchTermPrepared(relStemPrep, t); ok {
				sc += 400
				if !matched || sc > best {
					best, matched = sc, true
				}
			}
		}
		if node.RelPath != node.Name {
			if sc, ok := matchLiteralOnlyTerm(relPrep, t); ok {
				sc += 300
				if !matched || sc > best {
					best, matched = sc, true
				}
			}
		}
		return best, matched
	}

	totalScore := 0
	for _, t := range pq.Terms {
		switch t.Kind {
		case SearchTermExt:
			hit := ext == t.Value
			if t.Negated {
				if hit {
					return 0, false
				}
			} else if !hit {
				return 0, false
			} else {
				totalScore += FuzzyTierExact
			}
		case SearchTermTag:
			hit := matchTagTerm(tags, t)
			if !hit {
				if needle := "#" + strings.ToLower(strings.TrimSpace(t.Value)); needle != "#" {
					if strings.Contains(strings.ToLower(title), needle) ||
						strings.Contains(strings.ToLower(node.Name), needle) ||
						strings.Contains(strings.ToLower(node.RelPath), needle) {
						hit = true
					}
				}
			}
			if t.Negated {
				if hit {
					return 0, false
				}
			} else if !hit {
				return 0, false
			} else {
				totalScore += FuzzyTierPrefix
			}
		default:
			sc, hit := matchFuzzyTerm(t)
			if t.Negated {
				if hit {
					return 0, false
				}
			} else if !hit {
				return 0, false
			} else {
				totalScore += sc
			}
		}
	}
	return totalScore, true
}

// MatchesTreeFilter tests whether a leaf vault TreeNode matches a sidebar quick-filter query.
func MatchesTreeFilter(node *vault.TreeNode, query string, extraTags []string) bool {
	_, ok := ScoreTreeFilter(node, query, extraTags)
	return ok
}

// matchesTreeFolderName tests whether a directory node itself matches a plain fuzzy query
// (returns false if query includes leaf-only filters like `ext:` or `#tag`).
func matchesTreeFolderName(node *vault.TreeNode, query string) bool {
	if node == nil || !node.IsDir {
		return false
	}
	pq := ParseSearchQuery(query)
	if len(pq.Terms) == 0 {
		return true
	}
	for _, t := range pq.Terms {
		if t.Kind != SearchTermFuzzy {
			return false
		}
	}
	disp := treeFolderDisplayName(node)
	if _, ok := FuzzyMatchPrepared(GetPreparedFuzzyText(disp), pq); ok {
		return true
	}
	if node.RelPath != disp {
		if _, ok := FuzzyMatchPrepared(GetPreparedFuzzyText(node.RelPath), pq); ok {
			return true
		}
	}
	return false
}

// treeNodeHasFilterMatch reports whether node or any non-hidden descendant matches query.
func (s *Shell) treeNodeHasFilterMatch(node *vault.TreeNode, query string) bool {
	if node == nil || isHiddenTreeNode(node) {
		return false
	}
	if strings.TrimSpace(query) == "" {
		return true
	}
	if !node.IsDir {
		return MatchesTreeFilter(node, query, s.tagsForRelPath(node.RelPath))
	}
	for _, ch := range node.Children {
		if s.treeNodeHasFilterMatch(ch, query) {
			return true
		}
	}
	return false
}

func (s *Shell) tagsForRelPath(relPath string) []string {
	if s == nil || len(s.VaultTagsByPath) == 0 {
		return nil
	}
	return s.VaultTagsByPath[relPath]
}
