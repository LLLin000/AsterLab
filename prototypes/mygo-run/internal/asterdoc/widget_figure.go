package asterdoc

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"
	_ "golang.org/x/image/tiff"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

type svgTextLabel struct {
	X        float64
	Y        float64
	Anchor   string
	Baseline string
	Fill     string
	Text     string
	Size     float64
}

var (
	reViewBox      = regexp.MustCompile(`viewBox\s*=\s*["']([^"']+)["']`)
	reSVGToken     = regexp.MustCompile(`(?s)<g\b([^>]*)>|</g>|<text\b([^>]*)>(.*?)</text>`)
	reTranslate    = regexp.MustCompile(`translate\(\s*([-+]?[0-9]*\.?[0-9]+)(?:[\s,]+([-+]?[0-9]*\.?[0-9]+))?\s*\)`)
	reAttrX        = regexp.MustCompile(`\bx\s*=\s*["']([^"']+)["']`)
	reAttrY        = regexp.MustCompile(`\by\s*=\s*["']([^"']+)["']`)
	reAttrSize     = regexp.MustCompile(`\bfont-size\s*=\s*["']([^"']+)["']`)
	reAttrAnch     = regexp.MustCompile(`\btext-anchor\s*=\s*["']([^"']+)["']`)
	reAttrFill     = regexp.MustCompile(`\bfill\s*=\s*["']([^"']+)["']`)
	reAttrBaseline = regexp.MustCompile(`\bdominant-baseline\s*=\s*["']([^"']+)["']`)
	reTagStrip     = regexp.MustCompile(`<[^>]+>`)
	reStripSVGText = regexp.MustCompile(`(?is)<text\b[^>]*>.*?</text>`)
)

func parseTranslateAttr(attrs string) (float64, float64) {
	m := reTranslate.FindStringSubmatch(attrs)
	if len(m) < 2 {
		return 0, 0
	}
	tx, _ := strconv.ParseFloat(m[1], 64)
	var ty float64
	if len(m) > 2 && strings.TrimSpace(m[2]) != "" {
		ty, _ = strconv.ParseFloat(m[2], 64)
	}
	return tx, ty
}

func estimateSVGTextWidth(text string, fsize float32) float32 {
	var units float32
	for _, r := range text {
		if r > 0x7F {
			units += 0.96
		} else {
			units += 0.54
		}
	}
	return units * fsize
}

func parseSVGMetricsAndLabels(rawSVG string) (vbX, vbY, vbW, vbH float64, labels []svgTextLabel) {
	vbW, vbH = 360, 260
	if m := reViewBox.FindStringSubmatch(rawSVG); len(m) == 2 {
		parts := strings.Fields(m[1])
		if len(parts) == 4 {
			if x, err := strconv.ParseFloat(parts[0], 64); err == nil {
				vbX = x
			}
			if y, err := strconv.ParseFloat(parts[1], 64); err == nil {
				vbY = y
			}
			if w, err := strconv.ParseFloat(parts[2], 64); err == nil && w > 0 {
				vbW = w
			}
			if h, err := strconv.ParseFloat(parts[3], 64); err == nil && h > 0 {
				vbH = h
			}
		}
	}
	var stack [][2]float64
	var curX, curY float64
	for _, match := range reSVGToken.FindAllStringSubmatch(rawSVG, -1) {
		tok := match[0]
		switch {
		case strings.HasPrefix(tok, "</g"):
			if n := len(stack); n > 0 {
				curX -= stack[n-1][0]
				curY -= stack[n-1][1]
				stack = stack[:n-1]
			}
		case strings.HasPrefix(tok, "<g"):
			gAttrs := match[1]
			if strings.HasSuffix(strings.TrimSpace(gAttrs), "/") {
				continue
			}
			tx, ty := parseTranslateAttr(gAttrs)
			stack = append(stack, [2]float64{tx, ty})
			curX += tx
			curY += ty
		default:
			attrs, body := match[2], strings.TrimSpace(reTagStrip.ReplaceAllString(match[3], ""))
			if body == "" {
				continue
			}
			var x, y float64
			size := 12.0
			anchor := "start"
			baseline := ""
			fillAttr := ""
			if xm := reAttrX.FindStringSubmatch(attrs); len(xm) == 2 {
				x, _ = strconv.ParseFloat(xm[1], 64)
			}
			if ym := reAttrY.FindStringSubmatch(attrs); len(ym) == 2 {
				y, _ = strconv.ParseFloat(ym[1], 64)
			}
			if sm := reAttrSize.FindStringSubmatch(attrs); len(sm) == 2 {
				size, _ = strconv.ParseFloat(strings.TrimSuffix(sm[1], "px"), 64)
			}
			if am := reAttrAnch.FindStringSubmatch(attrs); len(am) == 2 {
				anchor = am[1]
			}
			if bm := reAttrBaseline.FindStringSubmatch(attrs); len(bm) == 2 {
				baseline = strings.ToLower(strings.TrimSpace(bm[1]))
			}
			if fm := reAttrFill.FindStringSubmatch(attrs); len(fm) == 2 {
				fillAttr = strings.TrimSpace(fm[1])
			}
			labels = append(labels, svgTextLabel{
				X:        x + curX,
				Y:        y + curY,
				Anchor:   anchor,
				Baseline: baseline,
				Fill:     fillAttr,
				Text:     body,
				Size:     size,
			})
		}
	}
	return vbX, vbY, vbW, vbH, labels
}

func (v *View) renderFigure(data map[string]any) {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	moduleID := textValue(data, "id")
	title := firstNonEmpty(textValue(data, "title"), "示意图 / 实验照片")
	caption := textValue(data, "caption")
	src := textValue(data, "src")
	svgRaw := textValue(data, "svg")
	maxH := float32(220)
	if mh, ok := numericValue(data["max_height"]); ok && mh >= 60 {
		maxH = float32(mh)
	}
	editableDesign := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)

	var annotations []svgTextLabel
	for _, am := range mapSlice(data["annotations"]) {
		ax, _ := numericValue(am["x"])
		ay, _ := numericValue(am["y"])
		lbl := textValue(am, "label")
		if lbl != "" {
			annotations = append(annotations, svgTextLabel{X: ax, Y: ay, Anchor: "middle", Text: lbl, Size: 11})
		}
	}

	badge := "补充视觉表达"
	if svgRaw != "" {
		badge = "矢量 SVG"
	} else if src != "" {
		badge = "本地图片"
	}

	if v.FigureZoom <= 0 {
		v.FigureZoom = 1
	}

	if v.UnifiedLive {
		v.renderUnifiedFigure(tok, moduleID, title, caption, src, svgRaw, annotations, maxH, editableDesign)
		return
	}

	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Column().Key("fig-card:"+moduleID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)))
	kit.ApplyElevation(card, tok, kit.ElevationCard)
	openFig := v.figureOpen && v.ExpandedFigureID == moduleID
	openLightbox := func() {
		v.ExpandedFigureID = moduleID
		v.FigureZoom = 1
		v.figureOpen = true
	}
	card.Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.Image()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.Accent), style.NoShrink(true))
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center)).Children(func() {
					renderInlineEditableTitle(v, moduleID, title, editableDesign)
				})
				inlineBadge(badge)
				zoomBtn := components.IconButton(lucide.Maximize2(), "放大查看", components.IconButtonCompact)
				components.Tooltip(zoomBtn, "放大查看示意图与文字标注")
				if zoomBtn.Clicked() {
					openLightbox()
				}
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
		})

		heroBox := ui.Column().Key("fig-inline-hero:" + moduleID).Style(style.Width(style.Fill))
		if !openFig {
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			heroBox.Transition(theme.HeroFlyTransition(figureHeroMatch{ID: moduleID}))
		}
		heroBox.Children(func() {
			v.drawFigureCanvasInteractive(moduleID, src, svgRaw, annotations, maxH, 1, openLightbox)
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if caption != "" {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(caption).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if editableDesign {
			openEd := v.ensureWidgetBool("fig_ed:" + moduleID)
			components.Collapsible("编辑 SVG / 图片路径与图注（支持直接拖入本地文件）", openEd, components.CollapsibleOptions{}, func() {
				srcBuf := v.ensureWidgetDraft("fig:"+moduleID+":src", src)
				capBuf := v.ensureWidgetDraft("fig:"+moduleID+":cap", caption)
				svgBuf := v.ensureWidgetDraft("fig:"+moduleID+":svg", svgRaw)
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing8), 0, 0, 0)).Children(func() {
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Align(style.Center)).Children(func() {
						ui.Box().Style(style.Width(style.Fill)).Children(func() {
							components.TextBox(srcBuf, components.TextBoxOptions{}).Placeholder("本地图片路径（可选，支持直接拖入文件）")
						})
						if v.OnPickFigureFile != nil {
							if components.Button("选择文件", components.ButtonOutline).Clicked() {
								v.OnPickFigureFile(v.StepID, moduleID)
							}
						}
					})
					components.TextBox(capBuf, components.TextBoxOptions{}).Placeholder("图注 caption")
					components.TextBox(svgBuf, components.TextBoxOptions{Multiline: true}).
						Placeholder("内嵌 <svg viewBox=\"0 0 360 260\">…</svg> 源码").Lines(4, 10)
					if components.Button("应用示意图", components.ButtonSecondary).Clicked() {
						props := map[string]any{"caption": strings.TrimSpace(*capBuf)}
						if strings.TrimSpace(*srcBuf) != "" {
							props["src"] = strings.TrimSpace(*srcBuf)
						}
						if strings.TrimSpace(*svgBuf) != "" {
							props["svg"] = strings.TrimSpace(*svgBuf)
						}
						v.emitAnyModuleEdit(moduleID, props)
					}
				})
			})
		}
	})

	var heroKey any = figureHeroMatch{ID: moduleID}
	if strings.TrimSpace(src) == "" && strings.TrimSpace(svgRaw) == "" {
		heroKey = nil
	}
	v.renderDarkroomFigureLightbox(tok, figureLightboxOptions{
		Key:          "fig-darkroom-lb:" + moduleID,
		ModuleID:     moduleID,
		Title:        title,
		Src:          src,
		SVGRaw:       svgRaw,
		Annotations:  annotations,
		MetaSummary:  figureDefaultMetaSummary(v, src, svgRaw, annotations),
		Caption:      caption,
		HeroMatchKey: heroKey,
	})
	if editableDesign {
		// TODO(mygo 1.0): FileDragOver() is gone: use .OnFileDragOver(func(over bool) { … })
		if card.FileDragOver() {
			// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
			card.Border(2, tok.Accent)
		}
		// TODO(mygo 1.0): DroppedFiles() is gone: use .OnFileDrop(func(files []string) { … })
		if dropped := card.DroppedFiles(); len(dropped) > 0 {
			picked := dropped[0]
			srcVal := portableFigureAssetSrc(v.BaseDir, picked)
			props := map[string]any{"src": srcVal}
			if strings.EqualFold(filepath.Ext(picked), ".svg") {
				if rawBytes, readErr := os.ReadFile(picked); readErr == nil && strings.Contains(string(rawBytes), "<svg") {
					props["svg"] = string(rawBytes)
				}
			}
			v.emitAnyModuleEdit(moduleID, props)
		}
	}
}

func (v *View) renderUnifiedFigure(tok theme.Tokens, moduleID, title, caption, src, svgRaw string, annotations []svgTextLabel, maxH float32, editableDesign bool) {
	c := ui.Current()
	pasteFromClipboard := func() {
		if v.ReadOnly {
			return
		}
		// TODO(mygo 1.0): c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
		data := c.Services().ReadClipboardData(transfer.PNG, transfer.FileList)
		if b, err := data.Read(transfer.PNG); err == nil && len(b) > 0 {
			fname := fmt.Sprintf("paste_%d.png", time.Now().UnixMilli())
			if v.OnImportAssetBytes != nil {
				if srcPath, impErr := v.OnImportAssetBytes(b, fname); impErr == nil && srcPath != "" {
					v.emitAnyModuleEdit(moduleID, map[string]any{"src": srcPath, "svg": ""})
					return
				}
			}
			if v.BaseDir != "" {
				assetsDir := filepath.Join(v.BaseDir, "assets")
				if mkErr := os.MkdirAll(assetsDir, 0o755); mkErr == nil {
					dest := filepath.Join(assetsDir, fname)
					if wErr := os.WriteFile(dest, b, 0o644); wErr == nil {
						v.emitAnyModuleEdit(moduleID, map[string]any{"src": "./assets/" + fname, "svg": ""})
						return
					}
				}
			}
		}
		if files, err := data.Files(); err == nil && len(files) > 0 {
			picked := files[0]
			srcVal := portableFigureAssetSrc(v.BaseDir, picked)
			if v.OnImportAssetBytes != nil {
				if raw, rErr := os.ReadFile(picked); rErr == nil && len(raw) > 0 {
					if srcPath, impErr := v.OnImportAssetBytes(raw, filepath.Base(picked)); impErr == nil && srcPath != "" {
						srcVal = srcPath
					}
				}
			}
			props := map[string]any{"src": srcVal}
			if strings.EqualFold(filepath.Ext(picked), ".svg") {
				if rawBytes, readErr := os.ReadFile(picked); readErr == nil && strings.Contains(string(rawBytes), "<svg") {
					props["svg"] = string(rawBytes)
				}
			}
			v.emitAnyModuleEdit(moduleID, props)
		}
	}

	if v.FigureZoom <= 0 {
		v.FigureZoom = 1
	}

	trimSVG := strings.TrimSpace(svgRaw)
	isPlaceholderSVG := trimSVG == "" || (strings.HasPrefix(trimSVG, "<svg") && strings.HasSuffix(trimSVG, "></svg>") && strings.Count(trimSVG, "<") == 2)
	hasGraphic := strings.TrimSpace(src) != "" || !isPlaceholderSVG
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Column().Key("live-fig:"+moduleID).Focusable().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing8)), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)))
	kit.ApplyElevation(card, tok, kit.ElevationCard)

	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	cardHover := card.Hovered()
	// TODO(mygo 1.0): FileDragOver() is gone: use .OnFileDragOver(func(over bool) { … })
	if editableDesign && card.FileDragOver() {
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		card.Border(2, tok.Accent)
	}
	openFig := v.figureOpen && v.ExpandedFigureID == moduleID
	openLightbox := func() {
		v.ExpandedFigureID = moduleID
		v.FigureZoom = 1
		v.figureOpen = true
	}
	card.Children(func() {
		if hasGraphic {
			heroBox := ui.Column().Key("fig-inline-hero:" + moduleID).Style(style.Width(style.Fill))
			if !openFig {
				// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
				heroBox.Transition(theme.HeroFlyTransition(figureHeroMatch{ID: moduleID}))
			}
			heroBox.Children(func() {
				v.drawFigureCanvasInteractive(moduleID, src, svgRaw, annotations, maxH, 1, openLightbox)
			})
		} else {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(tok.InnerPanelRadius(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated.Alpha(0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			dropBox := ui.Row().Key("live-fig-empty:"+moduleID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12), float32(tok.Spacing16)), style.Radius(tok.InnerPanelRadius(tok.Spacing8)), style.Background(tok.Elevated.Alpha(0.7)), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Align(style.Center), style.Gap(float32(tok.Spacing12)))
			theme.ApplyRecessedWell(dropBox, tok)
			dropBox.Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.Image()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.TextMuted), style.NoShrink(true))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("拖入或点击添加实验图 / SVG").
					Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.NoShrink(true), style.Gap(float32(tok.Spacing4))).Children(func() {
					if v.OnPickFigureFile != nil && editableDesign {
						if components.Button("选择文件", components.ButtonGhost).Clicked() {
							v.OnPickFigureFile(v.StepID, moduleID)
						}
					}
					if editableDesign {
						if components.Button("粘贴", components.ButtonGhost).Clicked() {
							pasteFromClipboard()
						}
					}
				})
			})
		}

		// Clean inline caption below figure (wraps naturally at rest; single click enters inline edit)
		capBuf := v.ensureWidgetDraft("fig:"+moduleID+":cap", caption)
		capFocusKey := "figcap:" + moduleID
		editingCap := editableDesign && (v.FocusedTableCell == capFocusKey || strings.TrimSpace(*capBuf) == "")
		showCapRow := hasGraphic || strings.TrimSpace(*capBuf) != "" || cardHover
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if showCapRow && (editableDesign || caption != "" || hasGraphic) {
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				if editingCap {
					ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						capPh := ""
						if cardHover || v.FocusedTableCell == capFocusKey || strings.TrimSpace(*capBuf) != "" {
							capPh = "添加图注…"
						}
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ti := BorderlessTextInput(tok, capBuf, float32(tok.TextMeta), false, capPh).
							Style(style.TextColor(tok.TextMuted), style.FontFeatures("tnum"))
						ti.FocusBind(&v.FocusedTableCell, capFocusKey)
						// TODO(mygo 1.0): this handler changes v.FocusedTableCell, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						ti.OnSubmit(func() {
							v.FocusedTableCell = ""
						})
						// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
						if ti.Submitted() || (!ti.Focused() && strings.TrimSpace(*capBuf) != strings.TrimSpace(caption)) {
							v.emitAnyModuleEdit(moduleID, map[string]any{"caption": strings.TrimSpace(*capBuf)})
						}
					})
				} else if strings.TrimSpace(*capBuf) != "" {
					if editableDesign {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						capBtn := ui.ButtonBase().Key("fig-cap-btn:"+moduleID).
							Style(style.Grow(1), style.MinWidth(0), style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius))).Label("编辑图注")
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if capBtn.Hovered() {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							capBtn.Background(tok.Text.Alpha(0.04))
						}
						capBtn.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(*capBuf).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Width(style.Fill))
						})
						capBtn.OnClick(func() {
							v.FocusedTableCell = capFocusKey
						})
					} else {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(*capBuf).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.FontFeatures("tnum"), style.Grow(1), style.MinWidth(0))
					}
				} else {
					ui.Spacer()
				}
				if hasGraphic {
					zoomOp := float32(0)
					if cardHover || v.MobileCompact {
						zoomOp = 1.0
					}
					zoomWrap := ui.Box().Key("fig-zoom-wrap:" + moduleID).Style(style.NoShrink(true))
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
					zoomWrap.Style(ui.LiveOpacity(zoomWrap.AnimateTo("fz-op", zoomOp, theme.MotionMicroFade))).Children(func() {
						if components.IconButton(lucide.Maximize2(), "放大查看", components.IconButtonCompact).Clicked() {
							openLightbox()
						}
					})
				}
			})
		}
	})

	if editableDesign {
		card.OnClick(func() {
			card.Focus()
		})
		// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
		if card.Shortcut(ui.Cmd, ui.KeyV) {
			pasteFromClipboard()
		}
		// TODO(mygo 1.0): DroppedFiles() is gone: use .OnFileDrop(func(files []string) { … })
		if dropped := card.DroppedFiles(); len(dropped) > 0 {
			picked := dropped[0]
			srcVal := portableFigureAssetSrc(v.BaseDir, picked)
			if v.OnImportAssetBytes != nil {
				if raw, rErr := os.ReadFile(picked); rErr == nil && len(raw) > 0 {
					if srcPath, impErr := v.OnImportAssetBytes(raw, filepath.Base(picked)); impErr == nil && srcPath != "" {
						srcVal = srcPath
					}
				}
			}
			props := map[string]any{"src": srcVal}
			if strings.EqualFold(filepath.Ext(picked), ".svg") {
				if rawBytes, readErr := os.ReadFile(picked); readErr == nil && strings.Contains(string(rawBytes), "<svg") {
					props["svg"] = string(rawBytes)
				}
			}
			v.emitAnyModuleEdit(moduleID, props)
		}
	}

	svgEdOpen := v.ensureWidgetBool("fig_svg_dlg:" + moduleID)
	asterContextMenu(card, func(m *asterMenu) {
		if editableDesign && v.OnPickFigureFile != nil {
			if m.Item("从本地选择图片…").Chosen() {
				v.OnPickFigureFile(v.StepID, moduleID)
			}
		}
		if editableDesign {
			if m.Item("从剪贴板粘贴图片").Shortcut("Ctrl+V").Chosen() {
				pasteFromClipboard()
			}
		}
		if hasGraphic {
			if m.Item("放大查看").Chosen() {
				v.ExpandedFigureID = moduleID
				v.FigureZoom = 1
				v.figureOpen = true
			}
		}
		if editableDesign {
			m.Separator()
			if m.Item("编辑 SVG 源码…").Chosen() {
				*svgEdOpen = true
			}
			if hasGraphic && m.Item("清除当前图像").Chosen() {
				v.emitAnyModuleEdit(moduleID, map[string]any{"src": "", "svg": ""})
			}
		}
	})

	var heroKey any
	if hasGraphic {
		heroKey = figureHeroMatch{ID: moduleID}
	}
	v.renderDarkroomFigureLightbox(tok, figureLightboxOptions{
		Key:          "fig-darkroom-lb:" + moduleID,
		ModuleID:     moduleID,
		Title:        title,
		Src:          src,
		SVGRaw:       svgRaw,
		Annotations:  annotations,
		MetaSummary:  figureDefaultMetaSummary(v, src, svgRaw, annotations),
		Caption:      strings.TrimSpace(*v.ensureWidgetDraft("fig:"+moduleID+":cap", caption)),
		HeroMatchKey: heroKey,
	})

	if editableDesign {
		svgBuf := v.ensureWidgetDraft("fig:"+moduleID+":svg", svgRaw)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if *svgEdOpen && isMobileAsterdocViewport(v) {
			renderMobileSVGEditorPage(tok, "mb-fig-svg-ed:"+moduleID, svgEdOpen, svgBuf, func(val string) {
				v.emitAnyModuleEdit(moduleID, map[string]any{"svg": val})
			})
		} else {
			ui.Box().Key("fig-svg-ed:" + moduleID).Children(func() {
				components.Dialog(svgEdOpen, components.DialogOptions{Label: "编辑 SVG 矢量源码"}, func(panel ui.Element) {
					panel.Width(float32(tok.Spacing48) * 11).Gap(float32(tok.Spacing12)).Children(func() {
						components.TextBox(svgBuf, components.TextBoxOptions{Multiline: true}).
							Placeholder("<svg viewBox=\"0 0 360 220\">…</svg>").Lines(8, 16)
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Spacer()
							if components.Button("取消", components.ButtonOutline).Clicked() {
								*svgEdOpen = false
							}
							if components.Button("应用 SVG", components.ButtonPrimary).Clicked() {
								v.emitAnyModuleEdit(moduleID, map[string]any{"svg": strings.TrimSpace(*svgBuf)})
								*svgEdOpen = false
							}
						})
					})
				})
			})
		}
	}
}

func isMobileAsterdocViewport(v *View) bool {
	c := ui.Current()
	if (v != nil && v.MobileCompact) || runtime.GOOS == "ios" || runtime.GOOS == "android" {
		return true
	}
	if c != nil {
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		if w, _ := c.Size(); w > 0 && w < 680 {
			return true
		}
	}
	return false
}

func renderResponsiveLightboxPage(

	key any,
	tok theme.Tokens,
	title string,
	onClose func(),
	toolbar func(),
	body func(maxCanvasH float32),
	footer func(),
) {
	c := ui.Current()
	ui.Overlay(func() {
		t := c.Theme()
		// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
		topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, vh := c.Size()
		maxH := float32(tok.Spacing48) * 9
		if vh > 0 {
			maxH = max(float32(tok.Spacing48)*5, vh-topSafe-bottomSafe-float32(tok.Spacing48)*4)
		}
		// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key(key).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas)).Modal().Children(func() {
			// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if components.Button(c.Key("mb-lb-close"), "关闭", components.ButtonGhost).Shrink(0).Clicked() && onClose != nil {
					onClose()
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if toolbar != nil {
				// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(t.Space(2), t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Elevated)).Children(toolbar)
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			}
			ui.ScrollView().Key("mb-lb-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
				// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3), t.Space(4)+rightSafe, t.Space(6)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
					if body != nil {
						body(maxH)
					}
					if footer != nil {
						footer()
					}
				})
			})
		})
	})
}

type figureHeroMatch struct{ ID string }

type figureLightboxOptions struct {
	Key          string
	ModuleID     string
	Title        string
	Src          string
	SVGRaw       string
	Annotations  []svgTextLabel
	MetaSummary  string
	Caption      string
	HeroMatchKey any
	ExtraActions []kit.DarkroomLightboxAction
}

func figureFormatBadge(src, svgRaw string) string {
	trimSVG := strings.TrimSpace(svgRaw)
	if trimSVG != "" && !(strings.HasPrefix(trimSVG, "<svg") && strings.HasSuffix(trimSVG, "></svg>") && strings.Count(trimSVG, "<") == 2) {
		return "SVG"
	}
	ext := strings.TrimPrefix(strings.ToUpper(filepath.Ext(strings.TrimSpace(src))), ".")
	switch ext {
	case "JPEG":
		return "JPG"
	case "TIFF":
		return "TIF"
	default:
		return ext
	}
}

// formatFigureDisplayName keeps short filenames/titles untouched and middle-truncates
// overly long asset names (>32 runes on mobile, >48 runes on desktop) cleanly.
func formatFigureDisplayName(v *View, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	maxRunes := 48
	if isMobileAsterdocViewport(v) {
		maxRunes = 32
	}
	return kit.MiddleTruncate(trimmed, maxRunes)
}

func figureDefaultMetaSummary(v *View, src, svgRaw string, annotations []svgTextLabel) string {
	var parts []string
	if trimSrc := strings.TrimSpace(src); trimSrc != "" {
		parts = append(parts, formatFigureDisplayName(v, filepath.Base(trimSrc)))
	} else if strings.TrimSpace(svgRaw) != "" {
		_, _, vbW, vbH, _ := CachedSVGMetrics(svgRaw)
		parts = append(parts, fmt.Sprintf("矢量 %.0f×%.0f", vbW, vbH))
	}
	if len(annotations) > 0 {
		parts = append(parts, fmt.Sprintf("%d 处标注", len(annotations)))
	}
	return strings.Join(parts, " · ")
}

func applyDarkSpecularRim(el ui.Element, tok theme.Tokens, rad float32) {
	if tok.Dark && tok.SpecularRim.A > 0 {
		rim := tok.SpecularRim
		el.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if r.W > 4 && r.H > 4 {
				p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, rim, 1, theme.ConcentricRadius(rad, 1))
			}
		})
	}
}

func (v *View) renderDarkroomFigureLightbox(tok theme.Tokens, opts figureLightboxOptions) {
	openFig := v.figureOpen && v.ExpandedFigureID == opts.ModuleID
	if !openFig {
		return
	}

	trimSVG := strings.TrimSpace(opts.SVGRaw)
	hasSVG := trimSVG != "" && !(strings.HasPrefix(trimSVG, "<svg") && strings.HasSuffix(trimSVG, "></svg>") && strings.Count(trimSVG, "<") == 2)

	var imgSrc ui.ImageSource
	var loadErr string
	if !hasSVG && strings.TrimSpace(opts.Src) != "" {
		resolved := resolveFigurePath(v.BaseDir, opts.Src)
		imgSrc, loadErr = v.cachedImageFile(resolved)
	}

	title := formatFigureDisplayName(v, firstNonEmpty(strings.TrimSpace(opts.Title), filepath.Base(strings.TrimSpace(opts.Src)), "示意图 / 实验照片"))
	formatBadge := figureFormatBadge(opts.Src, opts.SVGRaw)

	actions := make([]kit.DarkroomLightboxAction, 0, len(opts.ExtraActions)+2)
	actions = append(actions, opts.ExtraActions...)
	if strings.TrimSpace(opts.Src) != "" && v.OnOpenExternalAsset != nil {
		srcPath := opts.Src
		modID := opts.ModuleID
		actions = append(actions, kit.DarkroomLightboxAction{
			ID:    "open-external",
			Label: "系统打开",
			Icon:  lucide.ExternalLink(),
			OnClick: func() {
				v.OnOpenExternalAsset(AssetThumb{
					AssetID:  modID,
					Label:    title,
					FilePath: resolveFigurePath(v.BaseDir, srcPath),
				})
			},
		})
	}
	if strings.TrimSpace(opts.Src) != "" && v.OnOpenVaultLink != nil {
		srcPath := opts.Src
		actions = append(actions, kit.DarkroomLightboxAction{
			ID:    "locate-vault",
			Label: "定位文件",
			Icon:  lucide.FolderOpen(),
			OnClick: func() {
				v.OnOpenVaultLink(srcPath)
			},
		})
	}

	props := kit.DarkroomLightboxProps{
		Key:          opts.Key,
		Title:        title,
		FormatBadge:  formatBadge,
		MetaSummary:  opts.MetaSummary,
		Caption:      opts.Caption,
		HeroMatchKey: opts.HeroMatchKey,
		Actions:      actions,
		OnClose: func() {
			v.figureOpen = false
			v.FigureZoom = 1
		},
	}

	if !hasSVG && len(opts.Annotations) == 0 && imgSrc != nil {
		props.Image = imgSrc
	} else if hasSVG || strings.TrimSpace(opts.Src) != "" {
		props.RenderImage = func(zoom float32) {
			v.FigureZoom = zoom
			v.drawDarkroomFigureStage(opts.Src, opts.SVGRaw, opts.Annotations, imgSrc, loadErr, zoom)
		}
	}

	kit.DarkroomLightbox(tok, &openFig, nil, props)
	if !openFig && v.ExpandedFigureID == opts.ModuleID {
		v.figureOpen = false
		v.FigureZoom = 1
	}
}

func (v *View) drawDarkroomFigureStage(src, svgRaw string, annotations []svgTextLabel, imgSrc ui.ImageSource, loadErr string, zoom float32) {
	c := ui.Current()
	dtok := theme.GetTokens(c.Theme())
	if zoom <= 0 {
		zoom = 1
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	vw, vh := c.Size()
	baseH := float32(320)
	if vh > 0 {
		baseH = min(float32(460), max(float32(220), vh*0.56))
	}
	maxW := float32(820)
	if vw > 0 {
		maxW = max(float32(dtok.Spacing48)*4, vw-float32(dtok.Spacing32))
	}

	if strings.TrimSpace(svgRaw) != "" {
		vbX, vbY, vbW, vbH, labels := CachedSVGMetrics(svgRaw)
		allLabels := append(labels, annotations...)
		drawH := baseH * zoom
		drawW := float32(vbW/vbH) * drawH
		if zoom <= 1 && drawW > maxW {
			drawW = maxW
			drawH = float32(vbH/vbW) * drawW
		} else if zoom > 1 && drawW > maxW*zoom {
			drawW = maxW * zoom
			drawH = float32(vbH/vbW) * drawW
		}
		parsedSVG, err := v.cachedSVG(svgRaw)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if err != nil {
			// TODO(mygo 1.0): .Padding(float32(dtok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(dtok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(dtok.DarkroomSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(dtok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Padding(float32(dtok.Spacing8), float32(dtok.Spacing12)), style.Radius(float32(dtok.ControlRadius)), style.Background(dtok.DarkroomSurface), style.BorderWidth(1), style.BorderColor(dtok.Danger)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(dtok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(dtok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("SVG 解析失败："+err.Error()).Style(style.FontSize(float32(dtok.TextMeta)), style.TextColor(dtok.DangerText))
			})
			return
		}
		frameRad := float32(dtok.PanelRadius)
		// TODO(mygo 1.0): .Padding(float32(dtok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(frameRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(dtok.DarkroomSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(dtok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		frame := ui.Row().Style(style.Justify(style.Center), style.Padding(float32(dtok.Spacing16)), style.Radius(frameRad), style.Background(dtok.DarkroomSurface), style.BorderWidth(1), style.BorderColor(dtok.DarkroomBorder), style.Overflow(style.Clip))
		applyDarkSpecularRim(frame, dtok, frameRad)
		frame.Children(func() {
			ui.Box().Size(drawW, drawH).DrawOver(func(p *ui.Painter, r ui.Rect) {
				v.paintSVGLabels(p, r, dtok, vbX, vbY, vbW, vbH, allLabels, zoom)
			}).Children(func() {
				ui.Image(parsedSVG).Size(drawW, drawH)
			})
		})
		return
	}

	if imgSrc != nil {
		frameRad := float32(dtok.ControlRadius)
		// TODO(mygo 1.0): .Radius(frameRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Radius(frameRad), style.Overflow(style.Clip)).Children(func() {
			// TODO(mygo 1.0): .Radius(frameRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Image(imgSrc).Fit(ui.Contain).Style(style.Width(maxW*zoom), style.Height(baseH*zoom), style.Radius(frameRad))
		})
		return
	}

	// TODO(mygo 1.0): .Width(min(maxW, float32(dtok.Spacing48)*7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(dtok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(dtok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(dtok.DarkroomSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(dtok.DarkroomBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(dtok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(min(maxW, float32(dtok.Spacing48)*7)), style.Padding(float32(dtok.Spacing16)), style.Radius(float32(dtok.PanelRadius)), style.Background(dtok.DarkroomSurface), style.BorderWidth(1), style.BorderColor(dtok.DarkroomBorder), style.Align(style.Center), style.Justify(style.Center), style.Gap(float32(dtok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .TextColor(dtok.DarkroomMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(lucide.Image()).Size(float32(dtok.IconLg), float32(dtok.IconLg)).Style(style.TextColor(dtok.DarkroomMuted))
		dispSrc := formatFigureDisplayName(v, firstNonEmpty(filepath.Base(src), src))
		// TODO(mygo 1.0): .FontSize(float32(dtok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(dtok.DarkroomMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("图片引用："+dispSrc+"（"+firstNonEmpty(loadErr, "暂无可预览图像")+"）").
			Style(style.FontSize(float32(dtok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(dtok.DarkroomMuted), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
	})
}

func renderMobileSVGEditorPage(tok theme.Tokens, key any, open *bool, svgBuf *string, onApply func(string)) {
	c := ui.Current()
	ui.Overlay(func() {
		t := c.Theme()
		// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
		topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
		// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Key(key).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas)).Modal().Children(func() {
			// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
				// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
				if components.Button(c.Key("mb-svg-cancel"), "取消", components.ButtonGhost).Shrink(0).Clicked() {
					*open = false
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("编辑 SVG 矢量源码").Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				if components.Button(c.Key("mb-svg-apply"), "应用 SVG", components.ButtonPrimary).Shrink(0).Clicked() {
					if onApply != nil {
						onApply(strings.TrimSpace(*svgBuf))
					}
					*open = false
				}
			})
			// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))
			// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(6)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(2))).Children(func() {
				components.TextBox(svgBuf, components.TextBoxOptions{Multiline: true}).
					Placeholder("<svg viewBox=\"0 0 360 220\">…</svg>").Lines(10, 20).FillWidth()
			})
		})
	})
}

// PortableFigureAssetPath resolves or copies a user-selected image into
// `<baseDir>/assets/<filename>` when baseDir is set, returning `./assets/<filename>`.
func PortableFigureAssetPath(baseDir, picked string) string {
	return portableFigureAssetSrc(baseDir, picked)
}

func resolveFigurePath(baseDir, src string) string {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" || filepath.IsAbs(trimmed) || baseDir == "" {
		return trimmed
	}
	return filepath.Join(baseDir, filepath.FromSlash(trimmed))
}

func portableFigureAssetSrc(baseDir, picked string) string {
	trimmed := strings.TrimSpace(picked)
	if baseDir == "" || trimmed == "" {
		return trimmed
	}
	if rawBytes, err := os.ReadFile(trimmed); err == nil {
		assetsDir := filepath.Join(baseDir, "assets")
		if mkErr := os.MkdirAll(assetsDir, 0o755); mkErr == nil {
			base := filepath.Base(trimmed)
			dest := filepath.Join(assetsDir, base)
			if writeErr := os.WriteFile(dest, rawBytes, 0o644); writeErr == nil {
				return "./assets/" + base
			}
		}
	}
	if rel, err := filepath.Rel(baseDir, trimmed); err == nil && !strings.HasPrefix(rel, "..") {
		slash := filepath.ToSlash(rel)
		if !strings.HasPrefix(slash, "./") {
			slash = "./" + slash
		}
		return slash
	}
	return trimmed
}

func (v *View) paintSVGLabels(p *ui.Painter, r ui.Rect, tok theme.Tokens, vbX, vbY, vbW, vbH float64, allLabels []svgTextLabel, zoom float32) {
	sx := float64(r.W) / vbW
	sy := float64(r.H) / vbH
	for _, lbl := range allLabels {
		px := r.X + float32((lbl.X-vbX)*sx)
		py := r.Y + float32((lbl.Y-vbY)*sy)
		fsize := float32(lbl.Size * sx)
		if fsize < 9.5 {
			fsize = 9.5
		}
		if fsize > float32(tok.TextSection)*zoom {
			fsize = float32(tok.TextSection) * zoom
		}
		textW := estimateSVGTextWidth(lbl.Text, fsize)
		if lbl.Anchor == "middle" {
			px -= textW * 0.5
		} else if lbl.Anchor == "end" {
			px -= textW
		}
		// SVG y denotes the alphabetic baseline; MyGo Painter draws from top-left Y.
		topOffset := fsize * 0.84
		switch lbl.Baseline {
		case "middle", "central":
			topOffset = fsize * 0.50
		case "hanging", "text-before-edge":
			topOffset = 0
		}
		col := tok.Text
		if lbl.Fill != "" {
			if parsedCol, ok := theme.ParseHexColor(lbl.Fill); ok {
				luma := 0.299*float64(parsedCol.R) + 0.587*float64(parsedCol.G) + 0.114*float64(parsedCol.B)
				if !(tok.Dark && luma < 90) {
					col = parsedCol
				}
			}
		}
		p.Text(px, py-topOffset, lbl.Text, fsize, col)
	}
}

func (v *View) drawFigureCanvas(moduleID, src, svgRaw string, annotations []svgTextLabel, maxH float32, zoom float32) {
	v.drawFigureCanvasInteractive(moduleID, src, svgRaw, annotations, maxH, zoom, nil)
}

func (v *View) drawFigureCanvasInteractive(moduleID, src, svgRaw string, annotations []svgTextLabel, maxH float32, zoom float32, onTap func()) {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	if zoom <= 0 {
		zoom = 1
	}
	maxInlineW := float32(480)
	if v.inPairedRow {
		maxInlineW = 360
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	if vw, _ := c.Size(); vw > 0 && (v.MobileCompact || vw < 680) {
		mobileMax := max(float32(tok.Spacing48)*4, vw-float32(tok.Spacing48)*2.0)
		if mobileMax < maxInlineW {
			maxInlineW = mobileMax
		}
	}
	frameRad := tok.InnerPanelRadius(tok.Spacing8)
	imgRad := tok.InnerRadius(int(frameRad), tok.Spacing4)

	if svgRaw != "" {
		vbX, vbY, vbW, vbH, labels := CachedSVGMetrics(svgRaw)
		allLabels := append(labels, annotations...)
		drawH := maxH * zoom
		drawW := float32(vbW/vbH) * drawH
		if zoom <= 1 && drawW > maxInlineW {
			drawW = maxInlineW
			drawH = float32(vbH/vbW) * drawW
		} else if zoom > 1 && drawW > 960 {
			drawW = 960
			drawH = float32(vbH/vbW) * drawW
		}
		parsedSVG, err := v.cachedSVG(svgRaw)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if err != nil {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(frameRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Danger.Alpha(.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(frameRad), style.Background(tok.Danger.Alpha(.08)), style.BorderWidth(1), style.BorderColor(tok.Danger)).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("SVG 解析失败："+err.Error()).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Danger))
			})
			return
		}
		buildSVGContent := func() {
			ui.Box().Size(drawW, drawH).DrawOver(func(p *ui.Painter, r ui.Rect) {
				v.paintSVGLabels(p, r, tok, vbX, vbY, vbW, vbH, allLabels, zoom)
			}).Children(func() {
				ui.Image(parsedSVG).Size(drawW, drawH)
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if onTap != nil && zoom <= 1 {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(frameRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			svgFrame := ui.ButtonBase().Key("fig-svg-btn:"+moduleID).Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(float32(tok.Spacing12)), style.Radius(frameRad), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Overflow(style.Clip)).
				Label("预览大图")
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if svgFrame.Hovered() {
				// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
				svgFrame.Border(1, tok.Border)
			}
			applyDarkSpecularRim(svgFrame, tok, frameRad)
			svgFrame.Children(buildSVGContent)
			svgFrame.OnClick(func() {
				onTap()
			})
		} else {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(frameRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			svgFrame := ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(float32(tok.Spacing12)), style.Radius(frameRad), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Overflow(style.Clip))
			applyDarkSpecularRim(svgFrame, tok, frameRad)
			svgFrame.Children(buildSVGContent)
		}
		return
	}

	if src != "" {
		resolved := resolveFigurePath(v.BaseDir, src)
		imgSrc, loadErr := v.cachedImageFile(resolved)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if loadErr != "" {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(frameRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			errRow := ui.Row().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), style.Radius(frameRad), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Gap(float32(tok.Spacing8)), style.Align(style.Center))
			applyDarkSpecularRim(errRow, tok, frameRad)
			errRow.Children(func() {
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.Image()).Size(float32(tok.Spacing16), float32(tok.Spacing16)).Style(style.TextColor(tok.TextMuted), style.NoShrink(true))
				dispSrc := formatFigureDisplayName(v, firstNonEmpty(filepath.Base(src), src))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("图片引用："+dispSrc+"（"+loadErr+"）").Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			})
			return
		}
		renderImg := func(frameEl ui.Element, hovered, pressed bool) {
			// TODO(mygo 1.0): .Radius(imgRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			imgEl := ui.Image(imgSrc).Style(style.Height(maxH*zoom), style.Radius(imgRad))
			if zoom <= 1 {
				// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
				imgEl.MaxWidth(maxInlineW)
			}
			if tok.Dark && zoom <= 1 {
				op := float32(0.86)
				if hovered || pressed {
					op = 1.0
				}
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				imgEl.Style(ui.LiveOpacity(frameEl.AnimateTo("fig-dark-op", op, theme.MotionMicroFade)))
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if onTap != nil && zoom <= 1 {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(frameRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			imgBtn := ui.ButtonBase().Key("fig-img-btn:"+moduleID).Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(float32(tok.Spacing12)), style.Radius(frameRad), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Overflow(style.Clip)).
				Label("预览大图")
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if imgBtn.Hovered() {
				// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
				imgBtn.Border(1, tok.Border)
			}
			applyDarkSpecularRim(imgBtn, tok, frameRad)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			hov, prs := imgBtn.Hovered(), imgBtn.Pressed()
			imgBtn.Children(func() {
				renderImg(imgBtn, hov, prs)
			})
			imgBtn.OnClick(func() {
				onTap()
			})
		} else {
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(frameRad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			imgRow := ui.Row().Key("fig-img-row:"+moduleID).Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(float32(tok.Spacing12)), style.Radius(frameRad), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderSubtle), style.Overflow(style.Clip))
			applyDarkSpecularRim(imgRow, tok, frameRad)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			hov, prs := imgRow.Hovered(), imgRow.Pressed()
			imgRow.Children(func() {
				renderImg(imgRow, hov, prs)
			})
		}
	}
}

func (v *View) cachedSVG(raw string) (*ui.SVG, error) {
	if v.svgCache == nil {
		v.svgCache = map[string]*ui.SVG{}
	}
	if s, ok := v.svgCache[raw]; ok {
		return s, nil
	}
	// UI-01: MyGo v0.10+ natively renders SVG <text>, which collided with our
	// CJK-safe DrawOver text pass and created double labels. Strip <text> from
	// the vector geometry before parsing so each label renders cleanly once.
	geomOnly := reStripSVGText.ReplaceAllString(raw, "")
	s, err := ui.ParseSVG([]byte(geomOnly))
	if err != nil {
		return nil, err
	}
	v.svgCache[raw] = s
	return s, nil
}

func (v *View) cachedImageFile(path string) (ui.ImageSource, string) {
	if v.imgCache == nil {
		v.imgCache = map[string]ui.ImageSource{}
	}
	if v.imgErrCache == nil {
		v.imgErrCache = map[string]string{}
	}
	if v.imgLoading == nil {
		v.imgLoading = map[string]bool{}
	}
	if img, ok := v.imgCache[path]; ok {
		return img, ""
	}
	if errText, ok := v.imgErrCache[path]; ok {
		return nil, errText
	}
	if v.imgLoading[path] {
		return nil, "加载缩略图中…"
	}
	if !v.AsyncDecode {
		bytes, err := os.ReadFile(path)
		if err != nil {
			v.imgErrCache[path] = "未找到本地文件"
			return nil, v.imgErrCache[path]
		}
		img, err := ui.DecodeImage(bytes)
		if err != nil {
			v.imgErrCache[path] = "图像解码失败"
			return nil, v.imgErrCache[path]
		}
		v.imgCache[path] = img
		return img, ""
	}
	v.imgLoading[path] = true
	go func(p string) {
		rawBytes, readErr := os.ReadFile(p)
		var decoded ui.ImageSource
		var errText string
		if readErr != nil {
			errText = "未找到本地文件"
		} else {
			img, decErr := ui.DecodeImage(rawBytes)
			if decErr != nil {
				errText = "图像解码失败"
			} else {
				decoded = img
			}
		}
		mygo.RunOnMain(func() {
			delete(v.imgLoading, p)
			if decoded != nil {
				v.imgCache[p] = decoded
			} else {
				v.imgErrCache[p] = errText
			}
			if v.OnAsyncInvalidate != nil {
				v.OnAsyncInvalidate()
			}
		})
	}(path)
	return nil, "加载缩略图中…"
}
