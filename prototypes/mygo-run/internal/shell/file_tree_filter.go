package shell

import (
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/text/encoding/simplifiedchinese"

	"asterlab-mygo-prototype/internal/vault"
)

// gbkPinyinInitialBounds maps the GB2312 Level-1 Hanzi 2-byte boundary codes
// (0xB0A1..0xD7F9) to their canonical Pinyin initial letter ('a'..'z', excluding i/u/v).
var gbkPinyinInitialBounds = []struct {
	minCode uint16
	letter  byte
}{
	{0xB0A1, 'a'},
	{0xB0C5, 'b'},
	{0xB2C1, 'c'},
	{0xB4EE, 'd'},
	{0xB6EA, 'e'},
	{0xB7A2, 'f'},
	{0xB8C1, 'g'},
	{0xB9FE, 'h'},
	{0xBBF7, 'j'},
	{0xBFA6, 'k'},
	{0xC0AC, 'l'},
	{0xC2E8, 'm'},
	{0xC4C3, 'n'},
	{0xC5B6, 'o'},
	{0xC5BE, 'p'},
	{0xC6DA, 'q'},
	{0xC8BB, 'r'},
	{0xC8F6, 's'},
	{0xCBFA, 't'},
	{0xCDDA, 'w'},
	{0xCEF4, 'x'},
	{0xD1B9, 'y'},
	{0xD4D1, 'z'},
}

// scientificFullPinyin provides full-syllable pinyin for common wet-lab & notebook
// Chinese characters so both full-pinyin ("xibao", "chuangmian", "shiyan") and
// initial-only ("xb", "cm", "sy") queries match naturally.
var scientificFullPinyin = map[rune]string{
	'实': "shi", '验': "yan", '笔': "bi", '记': "ji", '细': "xi", '胞': "bao",
	'水': "shui", '凝': "ning", '胶': "jiao", '创': "chuang", '面': "mian",
	'愈': "yu", '合': "he", '小': "xiao", '鼠': "shu", '大': "da", '抗': "kang",
	'菌': "jun", '毒': "du", '性': "xing", '免': "mian", '疫': "yi", '组': "zu",
	'化': "hua", '蛋': "dan", '白': "bai", '转': "zhuan", '录': "lu", '测': "ce",
	'序': "xu", '数': "shu", '据': "ju", '表': "biao", '格': "ge", '图': "tu",
	'片': "pian", '方': "fang", '案': "an", '模': "mo", '板': "ban", '药': "yao",
	'敏': "min", '培': "pei", '养': "yang", '冻': "dong", '存': "cun", '切': "qie",
	'染': "ran", '色': "se", '定': "ding", '报': "bao", '告': "gao", '总': "zong",
	'结': "jie", '周': "zhou", '文': "wen", '献': "xian", '原': "yuan", '始': "shi",
	'果': "guo", '分': "fen", '析': "xi", '配': "pei", '液': "ye", '孔': "kong",
	'血': "xue", '清': "qing", '缓': "huan", '冲': "chong", '糖': "tang", '尿': "niao",
	'病': "bing", '肿': "zhong", '瘤': "liu", '耐': "nai", '课': "ke", '题': "ti",
	'活': "huo", '力': "li", '增': "zeng", '殖': "zhi", '凋': "diao", '亡': "wang",
	'迁': "qian", '移': "yi", '成': "cheng", '管': "guan", '炎': "yan",
	'症': "zheng", '因': "yin", '子': "zi", '体': "ti", '内': "nei", '外': "wai",
	'评': "ping", '估': "gu", '筛': "shai", '选': "xuan", '批': "pi", '次': "ci",
	'第': "di", '轮': "lun", '天': "tian", '日': "ri", '程': "cheng", '步': "bu",
	'骤': "zhou", '单': "dan", '试': "shi", '剂': "ji",
	'材': "cai", '料': "liao", '动': "dong", '物': "wu", '皮': "pi",
	'下': "xia", '植': "zhi", '抑': "yi", '生': "sheng", '相': "xiang",
	'容': "rong", '显': "xian", '微': "wei", '镜': "jing", '荧': "ying", '光': "guang",
	'流': "liu", '式': "shi", '质': "zhi", '粒': "li", '株': "zhu", '浓': "nong",
	'度': "du", '梯': "ti", '标': "biao", '准': "zhun", '曲': "qu", '线': "xian",
	'读': "du", '酶': "mei", '温': "wen", '孵': "fu", '育': "yu", '洗': "xi",
	'涤': "di", '封': "feng", '闭': "bi", '备': "bei", '注': "zhu",
	'复': "fu", '照': "zhao", '对': "dui", '空': "kong", '样': "yang",
	'品': "pin", '本': "ben", '库': "ku", '档': "dang", '夹': "jia", '目': "mu",
}

func gbkInitialForRune(r rune) (byte, bool) {
	if r < 0x4E00 || r > 0x9FFF {
		return 0, false
	}
	enc := simplifiedchinese.GBK.NewEncoder()
	buf, err := enc.Bytes([]byte(string(r)))
	if err != nil || len(buf) != 2 {
		return 0, false
	}
	code := uint16(buf[0])<<8 | uint16(buf[1])
	if code < 0xB0A1 || code > 0xD7F9 {
		return 0, false
	}
	for i := len(gbkPinyinInitialBounds) - 1; i >= 0; i-- {
		if code >= gbkPinyinInitialBounds[i].minCode {
			return gbkPinyinInitialBounds[i].letter, true
		}
	}
	return 0, false
}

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
		if full, ok := scientificFullPinyin[r]; ok && len(full) > 0 {
			b.WriteByte(full[0])
			continue
		}
		if ch, ok := gbkInitialForRune(r); ok {
			b.WriteByte(ch)
		}
	}
	return b.String()
}

// ChinesePinyinFull expands known scientific/notebook Chinese characters to full lowercase
// pinyin syllables (falling back to GBK initials for rare chars) and keeps ASCII alphanumerics.
// E.g. "细胞活力" -> "xibaohuoli".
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
		if full, ok := scientificFullPinyin[r]; ok {
			b.WriteString(full)
			continue
		}
		if ch, ok := gbkInitialForRune(r); ok {
			b.WriteByte(ch)
		}
	}
	return b.String()
}

// MatchesTreeFilter tests whether a leaf vault TreeNode matches a sidebar quick-filter query.
// Supported space-separated AND tokens:
//   - `ext:csv` / `ext:.png` / `ext:md` (extension filter)
//   - `#tag` (frontmatter / indexed tag filter)
//   - plain substring, folded scientific text, Chinese Pinyin initials ("xbhl"), or full Pinyin ("xibao")
func MatchesTreeFilter(node *vault.TreeNode, query string, extraTags []string) bool {
	if node == nil || node.IsDir {
		return false
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return true
	}
	tokens := strings.Fields(q)
	if len(tokens) == 0 {
		return true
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

	hayRaw := strings.ToLower(title + " " + node.Name + " " + node.RelPath)
	hayFold := vault.FoldSearchText(title + " " + node.Name + " " + node.RelPath)
	hayInit := ChinesePinyinInitials(title + " " + node.Name)
	hayFull := ChinesePinyinFull(title + " " + node.Name)

	for _, rawTok := range tokens {
		tok := strings.TrimSpace(rawTok)
		if tok == "" {
			continue
		}
		low := strings.ToLower(tok)
		switch {
		case strings.HasPrefix(low, "ext:"):
			wantExt := strings.TrimPrefix(strings.TrimSpace(low[len("ext:"):]), ".")
			if wantExt == "" {
				continue
			}
			if ext != wantExt {
				return false
			}
		case strings.HasPrefix(low, "#"):
			wantTag := vault.FoldSearchText(strings.TrimPrefix(low, "#"))
			if wantTag == "" {
				continue
			}
			matchedTag := false
			for _, tg := range tags {
				tf := vault.FoldSearchText(tg)
				if tf != "" && strings.Contains(tf, wantTag) {
					matchedTag = true
					break
				}
			}
			if !matchedTag {
				return false
			}
		default:
			tokFold := vault.FoldSearchText(low)
			matched := strings.Contains(hayRaw, low) ||
				(tokFold != "" && strings.Contains(hayFold, tokFold)) ||
				(tokFold != "" && strings.Contains(hayInit, tokFold)) ||
				(tokFold != "" && strings.Contains(hayFull, tokFold))
			if !matched {
				return false
			}
		}
	}
	return true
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
