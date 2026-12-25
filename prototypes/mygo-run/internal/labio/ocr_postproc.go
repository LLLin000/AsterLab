package labio

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

// ClusterWordsToLines groups unordered word bounding boxes into reading-order
// horizontal lines using adaptive Y-center clustering, then sorts tokens left
// to right within each line. Designed specifically for multi-column instrument
// tables (such as NanoDrop screens) whose raw OCR stream arrives scrambled.
func ClusterWordsToLines(words []OCRWord) []OCRLine {
	if len(words) == 0 {
		return nil
	}
	valid := make([]OCRWord, 0, len(words))
	heights := make([]float64, 0, len(words))
	for _, w := range words {
		txt := strings.TrimSpace(w.Text)
		if txt == "" {
			continue
		}
		w.Text = txt
		valid = append(valid, w)
		if w.H > 0 {
			heights = append(heights, w.H)
		}
	}
	if len(valid) == 0 {
		return nil
	}

	medianH := 16.0
	if len(heights) > 0 {
		sort.Float64s(heights)
		mid := len(heights) / 2
		if len(heights)%2 == 0 {
			medianH = (heights[mid-1] + heights[mid]) / 2
		} else {
			medianH = heights[mid]
		}
	}
	if medianH < 4 {
		medianH = 4
	}

	// Sort by vertical center so nearby tokens are evaluated consecutively.
	sort.SliceStable(valid, func(i, j int) bool {
		ci := valid[i].Y + valid[i].H/2
		cj := valid[j].Y + valid[j].H/2
		if ci != cj {
			return ci < cj
		}
		return valid[i].X < valid[j].X
	})

	type rowBucket struct {
		center float64
		avgH   float64
		minY   float64
		maxY   float64
		words  []OCRWord
	}
	var rows []rowBucket
	for _, w := range valid {
		cy := w.Y + w.H/2
		wh := w.H
		if wh <= 0 {
			wh = medianH
		}
		bestIdx := -1
		bestDist := math.MaxFloat64
		for i := range rows {
			tol := math.Max(medianH*0.55, math.Min(rows[i].avgH, wh)*0.6)
			if tol < 4 {
				tol = 4
			}
			d := math.Abs(cy - rows[i].center)
			if d <= tol && d < bestDist {
				bestDist = d
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			rows = append(rows, rowBucket{
				center: cy,
				avgH:   wh,
				minY:   w.Y,
				maxY:   w.Y + wh,
				words:  []OCRWord{w},
			})
			continue
		}
		rb := &rows[bestIdx]
		n := float64(len(rb.words))
		rb.center = (rb.center*n + cy) / (n + 1)
		rb.avgH = (rb.avgH*n + wh) / (n + 1)
		if w.Y < rb.minY {
			rb.minY = w.Y
		}
		if w.Y+wh > rb.maxY {
			rb.maxY = w.Y + wh
		}
		rb.words = append(rb.words, w)
	}

	// Sort rows top-to-bottom.
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].center != rows[j].center {
			return rows[i].center < rows[j].center
		}
		return rows[i].minY < rows[j].minY
	})

	out := make([]OCRLine, 0, len(rows))
	for _, rb := range rows {
		sort.SliceStable(rb.words, func(i, j int) bool {
			return rb.words[i].X < rb.words[j].X
		})
		joined := joinRowWords(rb.words)
		out = append(out, OCRLine{
			Text:   NormalizeOCRText(joined),
			Words:  rb.words,
			Y:      rb.minY,
			Height: rb.maxY - rb.minY,
		})
	}
	return out
}

func joinRowWords(words []OCRWord) string {
	if len(words) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(words[0].Text)
	for i := 1; i < len(words); i++ {
		prev := words[i-1]
		cur := words[i]
		prevEnd := prev.X + prev.W
		gap := cur.X - prevEnd
		refH := math.Max(prev.H, cur.H)
		if refH <= 0 {
			refH = 12
		}
		// Keep adjacent CJK characters tight; separate distant columns/tokens with a space.
		if isOCRCJKTail(prev.Text) && isOCRCJKHead(cur.Text) && gap < refH*0.8 {
			b.WriteString(cur.Text)
			continue
		}
		if prev.W > 0 && cur.W > 0 && gap < refH*0.12 &&
			(cur.Text == "." || cur.Text == "．" || prev.Text == "." || prev.Text == "．" ||
				cur.Text == "/" || prev.Text == "/" || cur.Text == ":" || cur.Text == "：" ||
				cur.Text == "-" || prev.Text == "-") {
			b.WriteString(cur.Text)
			continue
		}
		b.WriteByte(' ')
		b.WriteString(cur.Text)
	}
	return b.String()
}

var (
	reOCRSpacedDecimal   = regexp.MustCompile(`(\d)\s*[.．。]\s*(\d)`)
	reOCRUnitDegCorrupt  = regexp.MustCompile(`(\d)\s*(?:[°。]\s*[（(]|[。]\s*[Cc]|[°]\s+[Cc]|℃|度\s*C)`)
	reOCRStandaloneNeg   = regexp.MustCompile(`(^|[\s:：(（,，;；=])[-－–—]\s+(\d)`)
	reOCRMultiSpace      = regexp.MustCompile(`[ \t]{2,}`)
	reOCRSpaceAroundSlsh = regexp.MustCompile(`([A-Za-z0-9])\s*/\s*([A-Za-z0-9μµ])`)
	reOCRSpaceBeforeUnit = regexp.MustCompile(`(\d)\s*(°C)`)
	reOCRSpacedCJK       = regexp.MustCompile(`([\p{Han}])[ \t]+([\p{Han}])`)
	reOCRSpacedCJKPunct  = regexp.MustCompile(`([\p{Han}])[ \t]+([，。；：、（）()])|([，。；：、（）()])[ \t]+([\p{Han}])`)
	reOCRWarnPL          = regexp.MustCompile(`(?i)(?:^|[^A-Za-z])(ng\s*/\s*pL|pL)(?:$|[^A-Za-z])`)
	reOCRWarnGL          = regexp.MustCompile(`(?:^|[^A-Za-z])(ng\s*/\s*gL|gL)(?:$|[^A-Za-z])`)
	reOCRWarnZero        = regexp.MustCompile(`(?:^|[^\d.])0\.0{2,}(?:$|[^\d.])`)
	reOCRWarnMixedDeg    = regexp.MustCompile(`[°。]\s*[（(]|。\s*[Cc]\b`)
)

// NormalizeOCRText applies strict-boundary scientific and CJK normalization:
//   - Collapses OCR spaces between adjacent CJK characters.
//   - Repairs spaced decimal points (e.g. "23 ． 8" -> "23.8") without corrupting
//     negative numbers ("-20°C") or hyphenated catalog codes ("D2650-100ML").
//   - Repairs degree-Celsius OCR misreads (e.g. "23 ． 8 。 （" -> "23.8 °C").
//   - Leaves suspicious unit tokens (like "pL" / "gL") untouched so DetectOCRWarnings
//     surfaces them for human confirmation.
func NormalizeOCRText(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = strings.ReplaceAll(s, "　", " ")
	s = strings.ReplaceAll(s, "µ", "μ")

	// Normalize fullwidth ASCII digits and common punctuation ONLY inside clear forms.
	var nb strings.Builder
	nb.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= '０' && r <= '９':
			nb.WriteRune('0' + (r - '０'))
		case r == '．':
			nb.WriteByte('.')
		case r == '－':
			nb.WriteByte('-')
		case r == '℃':
			nb.WriteString("°C")
		default:
			nb.WriteRune(r)
		}
	}
	s = nb.String()

	// Repair degree-Celsius corruption BEFORE decimal cleanup so trailing "。 （"
	// becomes " °C" and is never mistaken for punctuation or a minus sign.
	// Note: "23 ． 8 。 （" -> "23.8 °C".
	s = reOCRUnitDegCorrupt.ReplaceAllString(s, "$1 °C")
	// Also handle trailing standalone "。 （" right after whitespace/punctuation.
	s = strings.ReplaceAll(s, "。（", "°C")
	s = strings.ReplaceAll(s, "。 （", " °C")
	s = strings.ReplaceAll(s, "°（", "°C")

	// Repair spaced decimal points (may run twice for e.g. "1 . 2 . 3" versions).
	s = reOCRSpacedDecimal.ReplaceAllString(s, "$1.$2")
	s = reOCRSpacedDecimal.ReplaceAllString(s, "$1.$2")

	// Collapse space between a standalone minus sign and digits ("- 20" -> "-20"),
	// strictly guarding against touching hyphens inside catalog numbers ("D2650-100ML").
	s = reOCRStandaloneNeg.ReplaceAllString(s, "$1-$2")

	// Tighten slashes in concentration / ratio tokens ("ng / μL" -> "ng/μL", "A260 / 280" -> "A260/280").
	s = reOCRSpaceAroundSlsh.ReplaceAllString(s, "$1/$2")

	// Ensure single space before °C only when following a digit without already having one
	// (keeps "23.8 °C" consistent).
	s = reOCRSpaceBeforeUnit.ReplaceAllString(s, "$1 $2")

	// Merge OCR spaces between adjacent CJK characters (loop for 3+ char runs like "无 水 乙 醇").
	for i := 0; i < 4; i++ {
		next := reOCRSpacedCJK.ReplaceAllString(s, "$1$2")
		if next == s {
			break
		}
		s = next
	}
	s = reOCRSpacedCJKPunct.ReplaceAllString(s, "$1$2$3$4")

	// Collapse duplicate spaces without altering catalog hyphens like "D2650-100ML".
	s = reOCRMultiSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// PostProcessOCRDocument normalizes every line in doc, populates RawText when
// empty, and attaches safety warnings via DetectOCRWarnings.
func PostProcessOCRDocument(doc *OCRDocument) {
	if doc == nil {
		return
	}
	for i := range doc.Lines {
		doc.Lines[i].Text = NormalizeOCRText(doc.Lines[i].Text)
	}
	if doc.RawText == "" && len(doc.Lines) > 0 {
		parts := make([]string, 0, len(doc.Lines))
		for _, ln := range doc.Lines {
			if ln.Text != "" {
				parts = append(parts, ln.Text)
			}
		}
		doc.RawText = strings.Join(parts, "\n")
	}
	doc.Warnings = DetectOCRWarnings(doc)
}

// DetectOCRWarnings scans an OCRDocument for risky OCR artifacts that should
// be confirmed by a human before saving to inventory or experiment tables.
func DetectOCRWarnings(doc *OCRDocument) []OCRWarn {
	if doc == nil {
		return nil
	}
	var warns []OCRWarn
	seen := map[string]bool{}
	add := func(w OCRWarn) {
		key := fmt.Sprintf("%s|%d|%s", w.Code, w.LineIdx, w.Token)
		if seen[key] {
			return
		}
		seen[key] = true
		warns = append(warns, w)
	}

	isZHOnly := strings.HasPrefix(strings.ToLower(doc.EngineLang), "zh-")
	for i, ln := range doc.Lines {
		text := ln.Text
		if text == "" {
			continue
		}
		if m := reOCRWarnPL.FindStringSubmatch(text); m != nil {
			add(OCRWarn{
				Code:    "suspicious_unit_pl",
				Message: fmt.Sprintf("第 %d 行识别到可疑单位 %q（原生 OCR 常将 μL 误读为 pL），请人工核对", i+1, m[1]),
				LineIdx: i,
				Token:   m[1],
			})
		}
		if m := reOCRWarnGL.FindStringSubmatch(text); m != nil {
			add(OCRWarn{
				Code:    "suspicious_unit_gl",
				Message: fmt.Sprintf("第 %d 行识别到可疑单位 %q（可能为 μL/mL 误读），请人工核对", i+1, m[1]),
				LineIdx: i,
				Token:   m[1],
			})
		}
		if m := reOCRWarnZero.FindString(text); m != "" {
			tok := strings.Trim(m, " \t,;:()（）")
			add(OCRWarn{
				Code:    "suspicious_zero_value",
				Message: fmt.Sprintf("第 %d 行包含 %q（可能为去皮/归零或漏读前导数字），请人工核对", i+1, tok),
				LineIdx: i,
				Token:   tok,
			})
		}
	}

	// Check raw unnormalized text for zh-Hans-CN single-language-pack corruptions
	// (e.g. "。 （" or "°（" that NormalizeOCRText repaired into "°C").
	if isZHOnly && reOCRWarnMixedDeg.MatchString(doc.RawText) {
		add(OCRWarn{
			Code:    "zh_pack_english_risk",
			Message: "当前系统仅启用中文 OCR 语言包，检测到 °C 等符号疑似被错读并已自动修正，请黄框核对",
			LineIdx: -1,
			Token:   "°C",
		})
	} else if isZHOnly && len(warns) > 0 {
		add(OCRWarn{
			Code:    "zh_pack_single_lang",
			Message: "当前系统仅启用中文 OCR 语言包，英文/希腊字母单位存在误读风险，请重点复核",
			LineIdx: -1,
		})
	}
	return warns
}

func isOCRCJK(r rune) bool {
	return r >= 0x4E00 && r <= 0x9FFF
}

func isOCRCJKTail(s string) bool {
	rs := []rune(s)
	return len(rs) > 0 && isOCRCJK(rs[len(rs)-1])
}

func isOCRCJKHead(s string) bool {
	rs := []rune(s)
	return len(rs) > 0 && isOCRCJK(rs[0])
}
