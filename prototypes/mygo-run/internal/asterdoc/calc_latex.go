package asterdoc

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/scimath"
	"asterlab-mygo-prototype/internal/theme"
)

// MathNode and concrete AST nodes are aliased directly from internal/scimath so
// parsing/evaluation live in the standalone math engine while this file focuses
// purely on native 2D mathematical rendering in MyGo.
type (
	MathNode  = scimath.MathNode
	MathNum   = scimath.MathNum
	MathIdent = scimath.MathIdent
	MathUnary = scimath.MathUnary
	MathBinOp = scimath.MathBinOp
	MathFrac  = scimath.MathFrac
	MathSup   = scimath.MathSup
	MathSub   = scimath.MathSub
	MathSqrt  = scimath.MathSqrt
	MathFunc  = scimath.MathFunc
	MathParen = scimath.MathParen
)

// ParseLatexMath parses a LaTeX or arithmetic expression into a MathNode AST.
func ParseLatexMath(src string) (MathNode, error) {
	return scimath.Parse(src)
}

// EvalLatexMath evaluates a LaTeX or plain arithmetic expression against vars.
func EvalLatexMath(src string, vars map[string]float64) (float64, error) {
	return scimath.Eval(src, vars)
}

// ExtractLatexVars returns unique variable identifiers referenced by a formula.
func ExtractLatexVars(src string) []string {
	return scimath.ExtractVars(src)
}

func makeIdentNode(raw string) MathIdent { return scimath.MakeIdentNode(raw) }

func normalizeVarLookup(s string) string { return scimath.NormalizeVarLookup(s) }

// FormatVarSymbolPretty turns keys like `c1` or `C_2` into human math chips like `C₁` / `C₂`.
func FormatVarSymbolPretty(key string) string {
	id := scimath.MakeIdentNode(strings.TrimSpace(key))
	if id.Sub == "" {
		return id.Display
	}
	return id.Display + toUnicodeSubscript(id.Sub)
}

// FormatVarLatexInsert turns a variable key like `c1` or `C_2` into clean LaTeX (`C_{1}` / `V_{2}`).
func FormatVarLatexInsert(key string) string {
	key = strings.TrimSpace(key)
	id := scimath.MakeIdentNode(key)
	if id.Sub != "" {
		return fmt.Sprintf("%s_{%s}", id.Display, id.Sub)
	}
	return key
}

func toUnicodeSubscript(s string) string {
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
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// RenderMathNode draws a 2D mathematical expression natively inside MyGo using recursive flex boxes.
func RenderMathNode(tok theme.Tokens, node MathNode, baseSize float32, textColor style.Color) {
	if node == nil {
		return
	}
	if baseSize < 11 {
		baseSize = 11
	}
	switch x := node.(type) {
	case MathNum:
		ui.Text(x.Raw).Style(style.FontSize(baseSize), style.TextColor(textColor), style.FontFeatures("tnum"), style.SingleLine(true))
	case MathIdent:
		if x.Sub != "" {
			ui.Row().Style(style.Align(style.End), style.Gap(1)).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(x.Display).Style(style.FontSize(baseSize), style.Italic(true), style.FontWeight(style.Bold), style.TextColor(tok.Accent), style.SingleLine(true))
				ui.Box().Style(style.Padding(0, 0, 0, 0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(maxFloat32(10, baseSize*0.66)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Accent.Alpha(0.88)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(x.Sub).Style(style.FontSize(maxFloat32(10, baseSize*0.66)), style.FontWeight(style.Bold), style.TextColor(tok.Accent.Alpha(0.88)), style.SingleLine(true))
				})
			})
		} else {
			col := tok.Accent
			if x.Display == "□" || strings.EqualFold(x.Name, "pi") {
				col = textColor
			}
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			txt := ui.Text(x.Display).Style(style.FontSize(baseSize), style.FontWeight(style.Bold), style.TextColor(col), style.SingleLine(true))
			if !x.IsGreek && x.Display != "□" {
				// TODO(mygo 1.0): .Italic is an attribute now: put s.Italic(…) in the element's Style, given a signal or a function of the state
				txt.Italic()
			}
		}
	case MathUnary:
		ui.Row().Style(style.Align(style.Center), style.Gap(1)).Children(func() {
			op := x.Op
			if op == "-" {
				op = "−"
			}
			ui.Text(op).Style(style.FontSize(baseSize), style.TextColor(textColor), style.SingleLine(true))
			RenderMathNode(tok, x.Expr, baseSize, textColor)
		})
	case MathParen:
		ui.Row().Style(style.Align(style.Center), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("(").Style(style.FontSize(baseSize*1.08), style.TextColor(tok.TextMuted), style.SingleLine(true))
			RenderMathNode(tok, x.Inner, baseSize, textColor)
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(")").Style(style.FontSize(baseSize*1.08), style.TextColor(tok.TextMuted), style.SingleLine(true))
		})
	case MathBinOp:
		opSym := x.Op
		switch x.Op {
		case "*":
			opSym = "×"
		case "times":
			opSym = "×"
		case "cdot":
			opSym = "·"
		case "/", "div":
			opSym = "÷"
		case "-":
			opSym = "−"
		}
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) * 1.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4)*1.2)).Children(func() {
			RenderMathNode(tok, x.Left, baseSize, textColor)
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(opSym).Style(style.FontSize(baseSize), style.TextColor(tok.TextMuted), style.SingleLine(true))
			RenderMathNode(tok, x.Right, baseSize, textColor)
		})
	case MathFrac:
		subSz := maxFloat32(11, baseSize*0.86)
		// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Align(style.Center), style.Gap(2), style.Padding(0, float32(tok.Spacing4))).Children(func() {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Padding(0, float32(tok.Spacing4))).Children(func() {
				RenderMathNode(tok, x.Num, subSz, textColor)
			})
			// TODO(mygo 1.0): .Background(textColor.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1.5), style.Background(textColor.Alpha(0.75)))
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Padding(0, float32(tok.Spacing4))).Children(func() {
				RenderMathNode(tok, x.Den, subSz, textColor)
			})
		})
	case MathSup:
		ui.Row().Style(style.Align(style.Start), style.Gap(1)).Children(func() {
			ui.Box().Style(style.Padding(baseSize*0.20, 0, 0, 0)).Children(func() {
				RenderMathNode(tok, x.Base, baseSize, textColor)
			})
			RenderMathNode(tok, x.Exp, maxFloat32(10, baseSize*0.66), textColor)
		})
	case MathSub:
		ui.Row().Style(style.Align(style.End), style.Gap(1)).Children(func() {
			RenderMathNode(tok, x.Base, baseSize, textColor)
			RenderMathNode(tok, x.Sub, maxFloat32(10, baseSize*0.66), textColor)
		})
	case MathSqrt:
		ui.Row().Style(style.Align(style.Center), style.Gap(1)).Children(func() {
			ui.Text("√").Style(style.FontSize(baseSize*1.15), style.TextColor(textColor), style.SingleLine(true))
			ui.Column().Style(style.Align(style.Start), style.Gap(1)).Children(func() {
				// TODO(mygo 1.0): .Background(textColor.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1.25), style.Background(textColor.Alpha(0.75)))
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Padding(0, float32(tok.Spacing4)*0.5), style.Align(style.Center)).Children(func() {
					RenderMathNode(tok, x.Arg, baseSize*0.95, textColor)
				})
			})
		})
	case MathFunc:
		ui.Row().Style(style.Align(style.Center), style.Gap(2)).Children(func() {
			if x.Sub != nil {
				ui.Row().Style(style.Align(style.End), style.Gap(1)).Children(func() {
					ui.Text(x.Name).Style(style.FontSize(baseSize), style.TextColor(textColor), style.SingleLine(true))
					RenderMathNode(tok, x.Sub, maxFloat32(10, baseSize*0.64), tok.TextMuted)
				})
			} else {
				ui.Text(x.Name).Style(style.FontSize(baseSize), style.TextColor(textColor), style.SingleLine(true))
			}
			RenderMathNode(tok, x.Arg, baseSize, textColor)
		})
	}
}

func maxFloat32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
