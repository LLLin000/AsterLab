package asterdoc

import (
	"path/filepath"
	"strings"

	"asterlab-mygo-prototype/internal/theme"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// inlineModuleLineSpan describes a fenced ```asterlab ... ``` scientific block inside
// a unified single-buffer Markdown editor.
type inlineModuleLineSpan struct {
	OpenLine       int
	CloseLine      int
	OpenLineStart  int
	OpenRawEnd     int
	CloseLineStart int
	CloseLineEnd   int
	CloseRawEnd    int
	Module         *Module
	IsWorkflow     bool
}

// inlineEmbedLineSpan describes a standalone image embed line (`![[img.png]]` or `![alt](img.png)`)
// inside a unified single-buffer Markdown editor.
type inlineEmbedLineSpan struct {
	Line      int
	LineStart int
	LineEnd   int
	RawEnd    int
	Seg       DocSegment
}

// scanInlineAsterlabModules scans a single prose buffer for fenced ```asterlab blocks
// and matches each to its parsed *Module in doc (or parses a lightweight fallback when
// freshly typed). Zero regex overhead; returns nil immediately when no "```" is present.
func scanInlineAsterlabModules(text string, doc *Document, docOffset int) []inlineModuleLineSpan {
	if !strings.Contains(text, "```") {
		return nil
	}
	var out []inlineModuleLineSpan
	n := len(text)
	off := 0
	li := 0
	inFence := false
	fenceTicks := 0
	isAsterFence := false
	openLine := 0
	openLineStart := 0
	openRawEnd := 0

	matchDocModule := func(absBodyStart, absBodyEnd int) *Module {
		if doc == nil {
			return nil
		}
		for i := range doc.Modules {
			m := &doc.Modules[i]
			if m.Start >= absBodyStart-2 && m.End <= absBodyEnd+2 && m.Start < absBodyEnd && m.End > absBodyStart {
				return m
			}
		}
		return nil
	}

	for off < n {
		nl := strings.IndexByte(text[off:], '\n')
		var lineEnd, rawEnd int
		if nl < 0 {
			lineEnd = n
			rawEnd = n
		} else {
			lineEnd = off + nl
			rawEnd = lineEnd + 1
		}
		if lineEnd > off && text[lineEnd-1] == '\r' {
			lineEnd--
		}
		trimmed := strings.TrimSpace(text[off:lineEnd])
		if !inFence {
			if len(trimmed) >= 3 && trimmed[0] == '`' {
				if tk := countLeadingBackticks(trimmed); tk >= 3 {
					inFence = true
					fenceTicks = tk
					info := strings.ToLower(strings.TrimSpace(trimmed[tk:]))
					isAsterFence = info == "asterlab" || strings.HasPrefix(info, "asterlab ") || strings.HasPrefix(info, "asterlab\t")
					openLine = li
					openLineStart = off
					openRawEnd = rawEnd
				}
			}
		} else {
			if len(trimmed) >= 3 && trimmed[0] == '`' && isClosingBacktickFence(trimmed, fenceTicks) {
				if isAsterFence && openRawEnd <= off {
					m := matchDocModule(docOffset+openRawEnd, docOffset+off)
					if m == nil {
						// Fallback parse so freshly typed/pasted asterlab blocks render immediately
						// even before a full View rebuild refreshes v.Doc.Modules.
						rawFence := text[openLineStart:rawEnd]
						if tmpDoc, err := ParseResilient(rawFence); err == nil && tmpDoc != nil && len(tmpDoc.Modules) > 0 {
							mc := tmpDoc.Modules[0]
							mc.Start += docOffset + openLineStart
							mc.End += docOffset + openLineStart
							m = &mc
						}
					}
					if m != nil {
						out = append(out, inlineModuleLineSpan{
							OpenLine:       openLine,
							CloseLine:      li,
							OpenLineStart:  openLineStart,
							OpenRawEnd:     openRawEnd,
							CloseLineStart: off,
							CloseLineEnd:   lineEnd,
							CloseRawEnd:    rawEnd,
							Module:         m,
							IsWorkflow:     m.Kind == "workflow",
						})
					}
				}
				inFence = false
				fenceTicks = 0
				isAsterFence = false
			}
		}
		off = rawEnd
		li++
	}
	return out
}

func isInlineImageAssetExt(path string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(path)))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".tif", ".tiff", ".svg":
		return true
	}
	return false
}

// matchStandaloneInlineEmbedLine checks if lineText is a standalone image embed line
// (`![[img.png]]`, `![[img.png|alt]]`, `![[img.png]]{@...}`, or `![alt](img.png)`), matching
// AsterCore's SplitDocumentSegmentsExcludingLine rules.
func matchStandaloneInlineEmbedLine(lineText string, rawLine string, lineIdx, lineStart, docOffset int) (inlineEmbedLineSpan, bool) {
	trimmed := strings.TrimSpace(lineText)
	if len(trimmed) < 5 || trimmed[0] != '!' || trimmed[1] != '[' {
		return inlineEmbedLineSpan{}, false
	}
	rels := ExtractInlineRelations(trimmed, false)
	if len(rels) != 1 {
		return inlineEmbedLineSpan{}, false
	}
	r := rels[0]
	if r.SpanStart != 0 || r.SpanEnd != len(trimmed) {
		return inlineEmbedLineSpan{}, false
	}
	if r.SyntaxKind != "wiki_embed" && r.SyntaxKind != "md_image" {
		return inlineEmbedLineSpan{}, false
	}
	if r.SyntaxKind == "wiki_embed" && !isInlineImageAssetExt(r.Asset) {
		return inlineEmbedLineSpan{}, false
	}
	leadWS := strings.Index(lineText, trimmed)
	if leadWS < 0 {
		leadWS = 0
	}
	absLineStart := docOffset + lineStart
	r.SpanStart += absLineStart + leadWS
	r.SpanEnd += absLineStart + leadWS
	r.AttrStart += absLineStart + leadWS
	r.AttrEnd += absLineStart + leadWS
	rCopy := r
	return inlineEmbedLineSpan{
		Line:      lineIdx,
		LineStart: lineStart,
		LineEnd:   lineStart + len(lineText),
		RawEnd:    lineStart + len(rawLine),
		Seg: DocSegment{
			Kind:  SegmentEmbed,
			Start: absLineStart,
			End:   absLineStart + len(rawLine),
			Text:  rawLine,
			Embed: &rCopy,
		},
	}, true
}

// renderInlineModuleBlock renders a scientific module (plate, calculator, data_table,
// group_table, timer, etc.) natively inside a single-buffer MyGo editor.Block.
// Clicking inside interacts with the module directly without reverting to raw YAML;
// navigating into it via Up/Down arrow or drag-selecting across it unfolds raw source.
func (v *View) renderInlineModuleBlock(e ui.Element, tok theme.Tokens, fallbackMod Module, editableDesign bool) {
	if v == nil {
		return
	}
	modID := fallbackMod.ID
	if v.inlineBlocksRevSig == nil {
		v.inlineBlocksRevSig = ui.NewSignal(0)
	}
	e.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0))
	e.Children(func() {
		ui.Dynamic(func() {
			_ = v.inlineBlocksRevSig.Get()
			curMod := &fallbackMod
			if v.Doc != nil && modID != "" {
				if live := findModuleByID(v.Doc, modID); live != nil {
					curMod = live
				}
			}
			registry := v.Registry
			if registry == nil {
				registry = BuiltinRegistry()
			}
			modWrap := ui.Column().Key("inline-mod:"+curMod.ID).Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing4))).
				OnHover(func(in bool) {
					if in {
						v.activeModuleID = curMod.ID
					}
				}).
				OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress {
						v.activeModuleID = curMod.ID
					}
				})
			if v.ScrollToModuleID != "" && v.ScrollToModuleID == curMod.ID {
				modWrap.ScrollIntoView(ui.ScrollIntoViewOptions{})
				v.ScrollToModuleID = ""
			}
			modWrap.Children(func() {
				if curMod.CardPreview && v.renderCardPreviewModule(curMod.Kind, curMod.Data) {
					return
				}
				v.renderRegisteredModule(registry, curMod.Kind, curMod.Schema, curMod.ID, curMod.Data)
			})
			if editableDesign && curMod.Kind != "workflow" {
				mCap := *curMod
				asterContextMenu(modWrap, func(menu *asterMenu) {
					if v.OnInspectModule != nil {
						menu.Item("检视组件（参数 / 布局 / 结构）").OnClick(func() {
							v.OnInspectModule(mCap.ID, mCap.Kind)
						})
						menu.Separator()
					}
					menu.Item("上移模块").OnClick(func() {
						if v.OnChange != nil && v.Doc != nil {
							if next, err := MoveTopLevelModuleInSource(v.Doc.Source, mCap.ID, -1); err == nil {
								v.OnChange(next)
							}
						}
					})
					menu.Item("下移模块").OnClick(func() {
						if v.OnChange != nil && v.Doc != nil {
							if next, err := MoveTopLevelModuleInSource(v.Doc.Source, mCap.ID, 1); err == nil {
								v.OnChange(next)
							}
						}
					})
					menu.Item("复制模块（新 ID）").OnClick(func() {
						if v.OnChange != nil && v.Doc != nil {
							if next, _, err := DuplicateTopLevelModuleInSource(v.Doc.Source, mCap.ID); err == nil {
								v.OnChange(next)
							}
						}
					})
					if mCap.Kind == "data_table" && (v.OnImportPlateMatrixFile != nil || v.OnExportTidyCSV != nil) {
						menu.Separator()
						if !v.ReadOnly && v.OnImportPlateMatrixFile != nil {
							menu.Item("导入仪器数据 (CSV / TSV / XLSX)…").OnClick(func() {
								v.OnImportPlateMatrixFile(mCap.ID)
							})
						}
						if v.OnExportTidyCSV != nil {
							menu.Item("导出本表 Tidy CSV…").OnClick(func() {
								v.OnExportTidyCSV(mCap.ID)
							})
						}
					}
					menu.Separator()
					menu.Item("删除模块").OnClick(func() {
						if v.OnChange != nil && v.Doc != nil {
							if next, err := RemoveTopLevelModuleInSource(v.Doc.Source, mCap.ID); err == nil {
								v.OnChange(next)
							}
						}
					})
				})
			}
		})
	})
}

// renderInlineEmbedBlock renders a standalone image embed card natively inside a
// single-buffer MyGo editor.Block (Obsidian image Live Preview semantics).
func (v *View) renderInlineEmbedBlock(e ui.Element, tok theme.Tokens, seg DocSegment, editableDesign bool) {
	if v == nil {
		return
	}
	if v.inlineBlocksRevSig == nil {
		v.inlineBlocksRevSig = ui.NewSignal(0)
	}
	e.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0))
	e.Children(func() {
		ui.Dynamic(func() {
			_ = v.inlineBlocksRevSig.Get()
			v.renderEmbedCard(seg, v.frameResolvedBySpan, editableDesign, !v.ReadOnly)
		})
	})
}

// inlineGFMTableSpan describes a GFM pipe table inside a unified single-buffer editor.
type inlineGFMTableSpan struct {
	OpenLine      int
	CloseLine     int
	OpenLineStart int
	CloseLineEnd  int
	CloseRawEnd   int
	Table         *gfmTableBlock
	RawText       string
}

// scanInlineGFMTables detects GFM pipe tables outside fenced code blocks inside text.
func scanInlineGFMTables(text string) []inlineGFMTableSpan {
	if strings.IndexByte(text, '|') < 0 || !hasGFMPipeTable(text) {
		return nil
	}
	chunks := splitProseAroundGFMTables(text)
	if len(chunks) == 0 {
		return nil
	}
	var out []inlineGFMTableSpan
	for _, ch := range chunks {
		if !ch.IsTable || ch.Table == nil || ch.Start < 0 || ch.End <= ch.Start || ch.End > len(text) {
			continue
		}
		openLine := strings.Count(text[:ch.Start], "\n")
		endTrim := ch.End
		if endTrim > ch.Start && text[endTrim-1] == '\n' {
			endTrim--
		}
		if endTrim > ch.Start && text[endTrim-1] == '\r' {
			endTrim--
		}
		closeLine := strings.Count(text[:endTrim], "\n")
		closeRawEnd := ch.End
		if closeRawEnd < len(text) && closeRawEnd == endTrim {
			if text[closeRawEnd] == '\r' && closeRawEnd+1 < len(text) && text[closeRawEnd+1] == '\n' {
				closeRawEnd += 2
			} else if text[closeRawEnd] == '\n' {
				closeRawEnd++
			}
		}
		out = append(out, inlineGFMTableSpan{
			OpenLine:      openLine,
			CloseLine:     closeLine,
			OpenLineStart: ch.Start,
			CloseLineEnd:  endTrim,
			CloseRawEnd:   closeRawEnd,
			Table:         ch.Table,
			RawText:       ch.Text,
		})
	}
	return out
}

// renderInlineGFMTableBlock renders a GFM pipe table natively inside a single-buffer
// MyGo editor.Block with horizontal scrolling, wrap-first layout, and TSV/Markdown context menu.
func (v *View) renderInlineGFMTableBlock(e ui.Element, tok theme.Tokens, tblKey string, tbl *gfmTableBlock, editable bool, onEditSource func()) {
	if v == nil || tbl == nil {
		return
	}
	e.Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing8), 0))
	e.Children(func() {
		v.renderGFMPipeTableWidget(tok, tblKey, tbl, editable, onEditSource)
	})
}

