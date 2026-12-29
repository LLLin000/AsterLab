package asterdoc

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"asterlab-mygo-prototype/internal/theme"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	reLatexTextCmd  = regexp.MustCompile(`\\(?:text|mathrm|operatorname|mathbf|mathit|mathsf|mathtt|mathbb|mathcal)\{([^{}]*)\}`)
	reLatexFracCmd  = regexp.MustCompile(`\\d?frac\{([^{}]*)\}\{([^{}]*)\}`)
	reLatexSqrtCmd  = regexp.MustCompile(`\\sqrt\{([^{}]*)\}`)
	reLatexSupBrace = regexp.MustCompile(`\^\{([^{}]+)\}`)
	reLatexSubBrace = regexp.MustCompile(`_\{([^{}]+)\}`)
	reLatexSupOne   = regexp.MustCompile(`\^([0-9+\-n])`)
	reLatexSubOne   = regexp.MustCompile(`_([0-9+\-a-zA-Z])`)
	reLatexSpaces   = regexp.MustCompile(`[ \t]{2,}`)
	reLatexOpCmd = regexp.MustCompile(`\\(limsup|liminf|arcsin|arccos|arctan|sinh|cosh|tanh|min|max|log|ln|exp|sin|cos|tan|cot|sec|csc|lim|sup|inf|arg|det|deg|gcd|Pr|bmod|pmod|mod)([^a-zA-Z]|$)`)
)

// looksLikeInlineLatex guards `$...$` against accidental currency spans like "$10 to $20".
// Matches Obsidian/MathJax inline math rules: no leading/trailing space next to `$`,
// and contains at least one LaTeX command, variable letter, or mathematical operator.
func looksLikeInlineLatex(inner string) bool {
	if len(inner) == 0 {
		return false
	}
	if strings.HasPrefix(inner, " ") || strings.HasSuffix(inner, " ") || strings.HasPrefix(inner, "\t") || strings.HasSuffix(inner, "\t") {
		return false
	}
	hasAlphaOrCmd := false
	for _, r := range inner {
		if r == '\\' || r == '^' || r == '_' || r == '=' || unicode.IsLetter(r) {
			hasAlphaOrCmd = true
			break
		}
	}
	return hasAlphaOrCmd
}

func normalizeLatexCommands(expr string) string {
	s := strings.TrimSpace(expr)
	if s == "" {
		return ""
	}
	for pass := 0; pass < 3; pass++ {
		prev := s
		s = reLatexTextCmd.ReplaceAllString(s, "$1")
		s = reLatexFracCmd.ReplaceAllString(s, "($1)/($2)")
		s = reLatexSqrtCmd.ReplaceAllString(s, "√($1)")
		if s == prev {
			break
		}
	}
	s = reLatexOpCmd.ReplaceAllString(s, "$1$2")
	s = latexSymbolReplacer.Replace(s)
	s = reLatexSpaces.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// formatLatexInlinePretty turns scientific LaTeX expressions such as
// `V = \pi r^2 h \approx 201.1\ \mu\text{L}` or `T_{\text{gel}} \approx 31\text{–}33\ ^\circ\text{C}`
// into clean, readable Unicode mathematical typography for labels, widths, and accessibility.
func formatLatexInlinePretty(expr string) string {
	s := normalizeLatexCommands(expr)
	if s == "" {
		return ""
	}

	s = reLatexSupBrace.ReplaceAllStringFunc(s, func(m string) string {
		sub := reLatexSupBrace.FindStringSubmatch(m)
		return toUnicodeSuperscript(sub[1])
	})
	s = reLatexSupOne.ReplaceAllStringFunc(s, func(m string) string {
		sub := reLatexSupOne.FindStringSubmatch(m)
		return toUnicodeSuperscript(sub[1])
	})
	s = reLatexSubBrace.ReplaceAllStringFunc(s, func(m string) string {
		sub := reLatexSubBrace.FindStringSubmatch(m)
		return toUnicodeSubscriptFull(sub[1])
	})
	s = reLatexSubOne.ReplaceAllStringFunc(s, func(m string) string {
		sub := reLatexSubOne.FindStringSubmatch(m)
		return toUnicodeSubscriptFull(sub[1])
	})
	s = strings.ReplaceAll(s, `\{`, "{")
	s = strings.ReplaceAll(s, `\}`, "}")
	return strings.Join(strings.Fields(s), " ")
}

var latexSymbolReplacer = strings.NewReplacer(
	// Degree forms MUST precede bare \circ / \degree so `^\circ` renders directly as `°`
	// with zero leftover `^` and zero UTF-8 byte-splitting.
	`^{\circ}`, "°",
	`^\circ`, "°",
	`^{\degree}`, "°",
	`^\degree`, "°",
	`^°`, "°",
	`\times`, "×",
	`\cdot`, "·",
	`\div`, "÷",
	`\approx`, "≈",
	`\simeq`, "≃",
	`\cong`, "≅",
	`\sim`, "~",
	`\pm`, "±",
	`\mp`, "∓",
	`\leq`, "≤",
	`\le`, "≤",
	`\geq`, "≥",
	`\ge`, "≥",
	`\neq`, "≠",
	`\ne`, "≠",
	`\equiv`, "≡",
	`\propto`, "∝",
	`\ll`, "≪",
	`\gg`, "≫",
	`\leftrightarrow`, "↔",
	`\rightarrow`, "→",
	`\leftarrow`, "←",
	`\Rightarrow`, "⇒",
	`\implies`, "⇒",
	`\iff`, "⇔",
	`\mapsto`, "↦",
	`\uparrow`, "↑",
	`\downarrow`, "↓",
	`\to`, "→",
	`\infty`, "∞",
	`\partial`, "∂",
	`\nabla`, "∇",
	`\sum`, "∑",
	`\prod`, "∏",
	`\int`, "∫",
	`\ldots`, "…",
	`\cdots`, "⋯",
	`\dots`, "…",
	`\subseteq`, "⊆",
	`\supseteq`, "⊇",
	`\subset`, "⊂",
	`\supset`, "⊃",
	`\notin`, "∉",
	`\in`, "∈",
	`\forall`, "∀",
	`\exists`, "∃",
	`\emptyset`, "∅",
	`\varnothing`, "∅",
	`\cup`, "∪",
	`\cap`, "∩",
	`\langle`, "⟨",
	`\rangle`, "⟩",
	`\varepsilon`, "ε",
	`\epsilon`, "ε",
	`\vartheta`, "ϑ",
	`\varphi`, "φ",
	`\phi`, "φ",
	`\varrho`, "ϱ",
	`\varsigma`, "ς",
	`\varpi`, "ϖ",
	`\upsilon`, "υ",
	`\Upsilon`, "Υ",
	`\psi`, "ψ",
	`\chi`, "χ",
	`\tau`, "τ",
	`\eta`, "η",
	`\iota`, "ι",
	`\kappa`, "κ",
	`\nu`, "ν",
	`\xi`, "ξ",
	`\Xi`, "Ξ",
	`\zeta`, "ζ",
	`\alpha`, "α",
	`\beta`, "β",
	`\gamma`, "γ",
	`\delta`, "δ",
	`\Delta`, "Δ",
	`\Gamma`, "Γ",
	`\Sigma`, "Σ",
	`\Phi`, "Φ",
	`\Psi`, "Ψ",
	`\Theta`, "Θ",
	`\Lambda`, "Λ",
	`\Pi`, "Π",
	`\lambda`, "λ",
	`\pi`, "π",
	`\mu`, "μ",
	`\rho`, "ρ",
	`\sigma`, "σ",
	`\theta`, "θ",
	`\omega`, "ω",
	`\Omega`, "Ω",
	`\degree`, "°",
	`\circ`, "°",
	`\ell`, "ℓ",
	`\hbar`, "ℏ",
	`\%`, "%",
	`\_`, "_",
	`\qquad`, "  ",
	`\quad`, " ",
	`\,`, " ",
	`\;`, " ",
	`\:`, " ",
	`\!`, "",
	`\ `, " ",
	`\left`, "",
	`\right`, "",
)

func toUnicodeSuperscript(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '0':
			b.WriteRune('⁰')
		case '1':
			b.WriteRune('¹')
		case '2':
			b.WriteRune('²')
		case '3':
			b.WriteRune('³')
		case '4':
			b.WriteRune('⁴')
		case '5':
			b.WriteRune('⁵')
		case '6':
			b.WriteRune('⁶')
		case '7':
			b.WriteRune('⁷')
		case '8':
			b.WriteRune('⁸')
		case '9':
			b.WriteRune('⁹')
		case '+':
			b.WriteRune('⁺')
		case '-':
			b.WriteRune('⁻')
		case 'n':
			b.WriteRune('ⁿ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func toUnicodeSubscriptFull(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '0':
			b.WriteRune('₀')
		case '1':
			b.WriteRune('₁')
		case '2':
			b.WriteRune('₂')
		case '3':
			b.WriteRune('₃')
		case '4':
			b.WriteRune('₄')
		case '5':
			b.WriteRune('₅')
		case '6':
			b.WriteRune('₆')
		case '7':
			b.WriteRune('₇')
		case '8':
			b.WriteRune('₈')
		case '9':
			b.WriteRune('₉')
		case '+':
			b.WriteRune('₊')
		case '-':
			b.WriteRune('₋')
		case 'a':
			b.WriteRune('ₐ')
		case 'e':
			b.WriteRune('ₑ')
		case 'i':
			b.WriteRune('ᵢ')
		case 'n':
			b.WriteRune('ₙ')
		case 'o':
			b.WriteRune('ₒ')
		case 'r':
			b.WriteRune('ᵣ')
		case 't':
			b.WriteRune('ₜ')
		case 'x':
			b.WriteRune('ₓ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

type scriptRunKind uint8

const (
	scriptNormal scriptRunKind = iota
	scriptSup
	scriptSub
)

type scriptRun struct {
	Kind scriptRunKind
	Text string
}

// parseRichScriptRuns parses LaTeX/scientific inline text into native normal,
// superscript (^), and subscript (_) runs so the UI renders real raised/lowered
// smaller spans (UI-01) instead of uneven Unicode superscript/subscript glyphs.
func parseRichScriptRuns(expr string) []scriptRun {
	s := normalizeLatexCommands(expr)
	if s == "" {
		return nil
	}

	var runs []scriptRun
	var normBuf strings.Builder
	flushNormal := func() {
		if normBuf.Len() > 0 {
			runs = append(runs, scriptRun{Kind: scriptNormal, Text: normBuf.String()})
			normBuf.Reset()
		}
	}

	for i := 0; i < len(s); {
		ch := s[i]
		if (ch == '^' || ch == '_') && i+1 < len(s) {
			kind := scriptSup
			if ch == '_' {
				kind = scriptSub
			}
			j := i + 1
			var content string
			if s[j] == '{' {
				depth := 1
				k := j + 1
				for k < len(s) && depth > 0 {
					if s[k] == '{' {
						depth++
					} else if s[k] == '}' {
						depth--
					}
					k++
				}
				if depth == 0 {
					content = s[j+1 : k-1]
					i = k
				} else {
					normBuf.WriteByte(ch)
					i++
					continue
				}
			} else if kind == scriptSup && (s[j] == '-' || s[j] == '+') && j+1 < len(s) && s[j+1] >= '0' && s[j+1] <= '9' {
				k := j + 1
				for k < len(s) && s[k] >= '0' && s[k] <= '9' {
					k++
				}
				content = s[j:k]
				i = k
			} else {
				r, sz := utf8.DecodeRuneInString(s[j:])
				if r == utf8.RuneError && sz == 1 {
					i = j + 1
					continue
				}
				// Degree sign is already superscripted in Unicode; keep as normal glyph.
				if kind == scriptSup && r == '°' {
					normBuf.WriteRune('°')
					i = j + sz
					continue
				}
				content = s[j : j+sz]
				i = j + sz
			}
			flushNormal()
			if content != "" {
				runs = append(runs, scriptRun{Kind: kind, Text: content})
			}
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && sz == 1 {
			i++
			continue
		}
		normBuf.WriteRune(r)
		i += sz
	}
	flushNormal()
	for i := range runs {
		runs[i].Text = strings.ReplaceAll(strings.ReplaceAll(runs[i].Text, `\{`, "{"), `\}`, "}")
	}
	return runs
}

// estimateProportionalTextWidth computes a realistic pixel advance for scientific inline text
// (avoiding treating symbols like ≈, –, °, µ as full-width CJK ideographs and avoiding
// overestimating Latin/numeric glyphs that caused trailing whitespace after inline math).
func estimateProportionalTextWidth(s string, fontSize float32) float32 {
	var w float32
	for _, r := range s {
		switch {
		case r == ' ':
			w += fontSize * 0.30
		case r == '.' || r == ',' || r == ':' || r == ';' || r == '!' || r == '\'' || r == 'i' || r == 'l' || r == 'I' || r == '|' || r == '·':
			w += fontSize * 0.34
		case r == '(' || r == ')' || r == '[' || r == ']' || r == '{' || r == '}' || r == '/' || r == '-' || r == '°' || r == 't' || r == 'f' || r == 'r' || r == 'j':
			w += fontSize * 0.42
		case (r >= '⁰' && r <= '⁹') || r == '⁺' || r == '⁻' || r == 'ⁿ' || (r >= '₀' && r <= '₉') || r == 'ₐ' || r == 'ₑ' || r == 'ᵢ' || r == 'ₙ' || r == 'ₒ' || r == 'ᵣ' || r == 'ₜ' || r == 'ₓ':
			w += fontSize * 0.50
		case r == 'm' || r == 'w':
			w += fontSize * 0.88
		case r == 'M' || r == 'W':
			w += fontSize * 0.96
		case r == '–' || r == '−' || r == '+' || r == '=' || r == '~' || r == '≈' || r == '±' || r == '×' || r == '≤' || r == '≥' || r == '≠' || r == '÷' || r == '→' || r == '←' || r == '↔':
			w += fontSize * 0.68
		case (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z'):
			w += fontSize * 0.62
		case r >= 'A' && r <= 'Z':
			w += fontSize * 0.74
		case unicode.Is(unicode.Han, r) || (r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF):
			w += fontSize * 1.02
		default:
			// Greek letters, math symbols, Latin extended, etc.
			w += fontSize * 0.66
		}
	}
	return w
}

func measureInlineTextSpanWidth(text string, fontSize float32, italic bool) float32 {
	if text == "" {
		return 0
	}
	w := estimateProportionalTextWidth(text, fontSize)
	if italic {
		w *= 1.05
	}
	return w
}

func measureMathNodeWidth(node MathNode, baseSize float32) float32 {
	if node == nil {
		return 0
	}
	if baseSize < 11 {
		baseSize = 11
	}
	switch x := node.(type) {
	case MathNum:
		return measureInlineTextSpanWidth(x.Raw, baseSize, false)
	case MathIdent:
		w := measureInlineTextSpanWidth(x.Display, baseSize, true)
		if x.Sub != "" {
			w += measureInlineTextSpanWidth(x.Sub, maxFloat32(10, baseSize*0.66), false) + 1
		}
		return w
	case MathUnary:
		return measureInlineTextSpanWidth("−", baseSize, false) + 1 + measureMathNodeWidth(x.Expr, baseSize)
	case MathParen:
		return measureInlineTextSpanWidth("()", baseSize*1.08, false) + 4 + measureMathNodeWidth(x.Inner, baseSize)
	case MathBinOp:
		return measureMathNodeWidth(x.Left, baseSize) + measureMathNodeWidth(x.Right, baseSize) + baseSize*0.62 + 8
	case MathFrac:
		subSz := maxFloat32(11, baseSize*0.86)
		nw := measureMathNodeWidth(x.Num, subSz)
		dw := measureMathNodeWidth(x.Den, subSz)
		return maxFloat32(nw, dw) + 12
	case MathSup:
		return measureMathNodeWidth(x.Base, baseSize) + measureMathNodeWidth(x.Exp, maxFloat32(10, baseSize*0.66)) + 1
	case MathSub:
		return measureMathNodeWidth(x.Base, baseSize) + measureMathNodeWidth(x.Sub, maxFloat32(10, baseSize*0.66)) + 1
	case MathSqrt:
		return baseSize*0.65 + 4 + measureMathNodeWidth(x.Arg, baseSize*0.95)
	case MathFunc:
		w := measureInlineTextSpanWidth(x.Name, baseSize, false)
		if x.Sub != nil {
			w += measureMathNodeWidth(x.Sub, maxFloat32(10, baseSize*0.64)) + 1
		}
		return w + 2 + measureMathNodeWidth(x.Arg, baseSize)
	default:
		return 0
	}
}

// measureInlineLatexWidth returns a snug pixel width for an inline `$...$` replacement slot
// measured from the rendered Unicode string (never the raw LaTeX source length) so rendered
// math never clips and never leaves a giant trailing blank gap before punctuation.
func measureInlineLatexWidth(tok theme.Tokens, expr, pretty string, use2D bool, baseSize float32) float32 {
	var parsed MathNode
	if use2D {
		if n, err := ParseLatexMath(expr); err == nil {
			parsed = n
		}
	}
	return measureInlineLatexNodeWidth(tok, expr, pretty, parsed, use2D, baseSize)
}

const mathSerifFont = "serif"

func measureInlineLatexNodeWidth(tok theme.Tokens, expr, pretty string, parsedNode MathNode, use2D bool, baseSize float32) float32 {
	if use2D {
		padX := float32(4)
		var w float32
		if parsedNode != nil {
			w = measureMathNodeWidth(parsedNode, baseSize) + padX
		} else {
			w = measureInlineTextSpanWidth(pretty, baseSize, true) + padX
		}
		if minW := baseSize * 0.72; w < minW {
			w = minW
		}
		return w
	}
	padX := float32(2)
	runs := parseRichScriptRuns(expr)
	if len(runs) == 0 {
		w := measureInlineTextSpanWidth(pretty, baseSize, true) + padX
		if minW := baseSize * 0.72; w < minW {
			w = minW
		}
		return w
	}
	scriptSize := baseSize * 0.72
	if scriptSize < 10 {
		scriptSize = 10
	}
	var total float32
	for _, r := range runs {
		if r.Kind == scriptSup || r.Kind == scriptSub {
			total += measureInlineTextSpanWidth(r.Text, scriptSize, false) + 0.5
		} else {
			total += measureInlineTextSpanWidth(r.Text, baseSize, true)
		}
	}
	w := total + padX
	if minW := baseSize * 0.72; w < minW {
		w = minW
	}
	return w
}

// renderNativeScriptRow renders scientific expressions with native raised superscript
// and lowered subscript ui.Text spans, vertically centered with Height(Fill) and Math Serif typography.
func renderNativeScriptRow(tok theme.Tokens, expr string, baseSize float32, col style.Color, italic bool, bold bool) {
	runs := parseRichScriptRuns(expr)
	if len(runs) == 0 {
		return
	}
	scriptSize := baseSize * 0.72
	if scriptSize < 10 {
		scriptSize = 10
	}
	offset := baseSize * 0.28
	ui.Row().Style(style.Height(style.Fill), style.Align(style.Center), style.Gap(0)).Children(func() {
		for _, r := range runs {
			switch r.Kind {
			case scriptSup:
				ui.Box().Style(style.Padding(0, 0, offset, 0), style.AlignSelf(style.Center), style.NoShrink(true)).Children(func() {
					attrs := []style.Attr{style.Font(mathSerifFont), style.FontSize(scriptSize), style.TextColor(col), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true)}
					if bold {
						attrs = append(attrs, style.FontWeight(style.Bold))
					}
					ui.Text(r.Text).Style(attrs...)
				})
			case scriptSub:
				ui.Box().Style(style.Padding(offset, 0, 0, 0), style.AlignSelf(style.Center), style.NoShrink(true)).Children(func() {
					attrs := []style.Attr{style.Font(mathSerifFont), style.FontSize(scriptSize), style.TextColor(col), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true)}
					if bold {
						attrs = append(attrs, style.FontWeight(style.Bold))
					}
					ui.Text(r.Text).Style(attrs...)
				})
			default:
				attrs := []style.Attr{style.Font(mathSerifFont), style.FontSize(baseSize), style.TextColor(col), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true)}
				if italic {
					attrs = append(attrs, style.Italic(true))
				}
				if bold {
					attrs = append(attrs, style.FontWeight(style.Bold))
				}
				ui.Text(r.Text).Style(attrs...)
			}
		}
	})
}

// formatSciParts formats numbers with >= 3 zeros (|v| >= 1000 or 0 < |v| <= 0.001)
// into scientific notation parts (mantissa, exponent) per UI-05.
func formatSciParts(v float64) (mantissa string, exp int, isSci bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v == 0 {
		return formatNumber(v), 0, false
	}
	absV := math.Abs(v)
	if absV < 1000 && absV > 0.001 {
		return formatNumber(round4(v)), 0, false
	}
	exp = int(math.Floor(math.Log10(absV)))
	m := v / math.Pow(10, float64(exp))
	m = math.Round(m*100) / 100
	if math.Abs(m) >= 10 {
		m /= 10
		exp++
	}
	mantissa = strconv.FormatFloat(m, 'f', -1, 64)
	return mantissa, exp, true
}

// formatSciCompactText formats a value using scientific notation when |v| >= 1000
// or 0 < |v| <= 0.001 (e.g. 1000000 -> "10⁶", 14200000 -> "1.42×10⁷", 0.0001 -> "10⁻⁴").
func formatSciCompactText(v float64) string {
	m, exp, isSci := formatSciParts(v)
	if !isSci {
		return m
	}
	if m == "1" {
		return "10" + toUnicodeSuperscript(strconv.Itoa(exp))
	}
	return m + "×10" + toUnicodeSuperscript(strconv.Itoa(exp))
}

// renderSciNumber renders a number with native raised exponent when |v| >= 1000 or 0 < |v| <= 0.001 (UI-05).
func renderSciNumber(tok theme.Tokens, v float64, unit string, baseSize float32, col style.Color, bold bool) {
	m, exp, isSci := formatSciParts(v)
	var expr string
	if !isSci {
		expr = m
	} else if m == "1" {
		expr = fmt.Sprintf("1×10^{%d}", exp)
	} else {
		expr = fmt.Sprintf("%s×10^{%d}", m, exp)
	}
	if strings.TrimSpace(unit) != "" {
		expr += " " + DisplayUnit(unit)
	}
	renderNativeScriptRow(tok, expr, baseSize, col, false, bold)
}

var (
	reStandaloneCel = regexp.MustCompile(`\bCel\b`)
	reTextSciPower  = regexp.MustCompile(`(\b(?:10|[a-zA-Z]{1,3}))\^(?:\{([+-]?[0-9a-zA-Z]+)\}|([+-]?[0-9]+))`)
)

// FormatDisplayText converts UCUM unit tokens like "37 Cel" -> "37 °C" and inline powers
// like "10^-3 ~ 10^-5" -> "10⁻³ ~ 10⁻⁵" for clean display in titles, chips, and summaries (UI-04, UI-06).
func FormatDisplayText(s string) string {
	if s == "" {
		return s
	}
	out := reStandaloneCel.ReplaceAllString(s, "°C")
	out = reTextSciPower.ReplaceAllStringFunc(out, func(m string) string {
		sub := reTextSciPower.FindStringSubmatch(m)
		exp := sub[2]
		if exp == "" {
			exp = sub[3]
		}
		return sub[1] + toUnicodeSuperscript(exp)
	})
	return out
}

// FormatSciStat formats statistical metrics (mean, SD, blank) using scientific notation
// whenever |v| >= 1000 or 0 < |v| <= 0.001 (UI-07), otherwise clean 3-decimal notation.
func FormatSciStat(v float64) string {
	if _, _, isSci := formatSciParts(v); isSci {
		return formatSciCompactText(v)
	}
	return fmt.Sprintf("%.3f", v)
}
