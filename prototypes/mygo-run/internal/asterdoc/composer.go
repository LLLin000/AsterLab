package asterdoc

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

type paletteEntry struct {
	Kind   string
	Label  string
	Icon   *ui.SVG
	Origin ir.Origin
	Tier   ir.Tier
}

func paletteIconForKind(kind string) *ui.SVG {
	switch kind {
	case "group_table", "data_table":
		return lucide.Table2()
	case "plate":
		return lucide.Grid2x2()
	case "calculator":
		return lucide.Calculator()
	case "timer":
		return lucide.Timer()
	case "param_table":
		return lucide.SlidersHorizontal()
	case "figure":
		return lucide.Image()
	case "checklist":
		return lucide.ListChecks()
	case "subflow":
		return lucide.Workflow()
	default:
		return lucide.Box()
	}
}

// localizedStepBlockLabel maps canonical registry kinds to the short Chinese
// labels expected in StepBlockComposer and its tests, falling back to def.Title.
func localizedStepBlockLabel(kind, fallback string) string {
	switch kind {
	case "prose":
		return "步骤 / 正文"
	case "group_table":
		return "分组表"
	case "plate":
		return "孔板 / 平皿"
	case "calculator":
		return "配液计算器"
	case "data_table":
		return "数据记录表"
	case "timer":
		return "计时器"
	case "param_table":
		return "关键参数"
	case "checklist":
		return "检查清单"
	case "figure":
		return "示意图 / 采图"
	case "attachment":
		return "附件"
	case "subflow":
		return "子流程"
	default:
		if fallback != "" {
			return fallback
		}
		return kind
	}
}

var coreStepComposableOrder = []string{
	"prose",
	"group_table",
	"param_table",
	"plate",
	"data_table",
	"calculator",
	"checklist",
	"timer",
	"figure",
	"attachment",
	"subflow",
}

// rawUIPrimitiveIDs enumerates low-level layout/UI primitives that must NEVER appear
// in the user-facing experiment component insertion picker.
var rawUIPrimitiveIDs = map[string]bool{
	"badge":    true,
	"button":   true,
	"callout":  true,
	"card":     true,
	"column":   true,
	"divider":  true,
	"svg":      true,
	"row":      true,
	"stack":    true,
	"text":     true,
	"grid":     true,
	"input":    true,
	"slider":   true,
	"select":   true,
	"table":    true,
	"chart":    true,
	"metric":   true,
	"tabs":     true,
	"progress": true,
}

// IsRawUIPrimitiveID reports whether id/label refers to a raw frontend UI primitive
// that should be hidden from researchers in experiment component pickers.
func IsRawUIPrimitiveID(id string) bool {
	return rawUIPrimitiveIDs[strings.ToLower(strings.TrimSpace(id))]
}

// DefaultStepSlashItem returns the beginner-friendly /step slash command entry
// so researchers insert clean native Markdown step headings (`## 步骤 N`).
func DefaultStepSlashItem() SlashCommandItem {
	return SlashCommandItem{
		CommandID:   "step.create",
		Label:       "新建实验步骤",
		Detail:      "Day +N / 连环计时 / 试剂胶囊",
		Slash:       "/step",
		Kind:        "step",
		Preset:      "blank",
		SearchTerms: "step buzhou 步骤 新建 ## day timer",
	}
}

// InsertNewHeadingStepInSource inserts a clean paired `<step>...</step>` block
// containing a Markdown heading and starter checklist item with an auto-incremented
// step number (stripping any redundant manual number prefix so users never see
// duplicate numbering).
func InsertNewHeadingStepInSource(source string, insertOffset int, title string) (nextSource string, stepNumber int, err error) {
	doc, pErr := Parse(source)
	if pErr != nil {
		return source, 0, pErr
	}
	tree := ParseStepTree(source, doc)
	nextNum := 1
	if tree != nil {
		nextNum = len(tree.Roots) + 1
		for _, rn := range tree.Roots {
			if n, convErr := strconv.Atoi(strings.TrimSpace(rn.Number)); convErr == nil && n >= nextNum {
				nextNum = n + 1
			}
		}
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle != "" {
		cleanTitle = strings.TrimSpace(StripLeadingStepNumber(cleanTitle))
	}
	if cleanTitle == "" {
		cleanTitle = fmt.Sprintf("步骤 %d", nextNum)
	}
	stepBlock := FormatStepTagBlock("### "+cleanTitle, "- [ ] ", StepTagAttrs{})

	_, bodyStart, _ := ScanFrontmatter(source)
	pos := insertOffset
	if pos < 0 || pos > len(source) {
		pos = len(source)
	}
	if pos < bodyStart {
		pos = bodyStart
	}
	// Never nest a sibling `<step>` inside an existing paired `<step>...</step>` block
	// or split a `</step>` delimiter line: advance insertion cleanly after `</step>`.
	if tree != nil {
		if ow := StepOwnerAtOffset(tree, pos); ow != nil && ow.IsStepTag && ow.CloseTagEnd > pos && ow.CloseTagEnd <= len(source) {
			pos = ow.CloseTagEnd
			for pos < len(source) && (source[pos] == '\r' || source[pos] == '\n') {
				pos++
			}
		}
	}
	prefix := source[:pos]
	suffix := source[pos:]
	var b strings.Builder
	b.WriteString(prefix)
	if len(prefix) > 0 && !strings.HasSuffix(prefix, "\n\n") {
		if strings.HasSuffix(prefix, "\n") {
			b.WriteString("\n")
		} else {
			b.WriteString("\n\n")
		}
	}
	b.WriteString(stepBlock)
	// Always leave a trailing blank prose line below `</step>` so clicking below
	// the newly inserted step lands on normal Markdown prose instead of `</step>`.
	b.WriteString("\n\n")
	b.WriteString(strings.TrimLeft(suffix, "\r\n"))
	next := b.String()
	if _, vErr := Parse(next); vErr != nil {
		return source, 0, vErr
	}
	return next, nextNum, nil
}

// FilterScientificSlashItems removes raw frontend UI primitives from slash/picker menus
// while preserving all true AsterML scientific blocks.
func FilterScientificSlashItems(items []SlashCommandItem) []SlashCommandItem {
	out := make([]SlashCommandItem, 0, len(items))
	for _, it := range items {
		if IsRawUIPrimitiveID(it.Kind) || IsRawUIPrimitiveID(it.Label) || IsRawUIPrimitiveID(it.Preset) {
			continue
		}
		out = append(out, it)
	}
	return out
}

// registryPaletteEntries sources the StepBlockComposer insert menu directly from
// registry.DefaultRegistry(), keeping core scientific step modules (including timer)
// plus Custom/Generated components, and always excluding raw L1 UI primitives.
func registryPaletteEntries(includeAdvanced bool) []paletteEntry {
	reg := registry.DefaultRegistry()
	seen := make(map[string]bool, len(coreStepComposableOrder))
	out := make([]paletteEntry, 0, len(coreStepComposableOrder))
	for _, kind := range coreStepComposableOrder {
		if def, ok := reg.Get(kind); ok {
			seen[def.ID] = true
			out = append(out, paletteEntry{
				Kind:   def.ID,
				Label:  localizedStepBlockLabel(def.ID, def.Title),
				Icon:   paletteIconForKind(def.ID),
				Origin: def.Origin,
				Tier:   def.Tier,
			})
			continue
		}
		// Guarantee canonical AsterML scientific blocks (like timer/checklist/prose)
		// remain prominently selectable even if absent from a custom registry subset.
		seen[kind] = true
		out = append(out, paletteEntry{
			Kind:   kind,
			Label:  localizedStepBlockLabel(kind, kind),
			Icon:   paletteIconForKind(kind),
			Origin: ir.OriginBuiltin,
			Tier:   ir.TierL3,
		})
	}
	for _, d := range reg.PickerItems(includeAdvanced) {
		if seen[d.ID] || d.Tier == ir.TierL1 || IsRawUIPrimitiveID(d.ID) || IsRawUIPrimitiveID(d.Title) {
			continue
		}
		if d.Origin == ir.OriginCustom || d.Origin == ir.OriginGenerated {
			seen[d.ID] = true
			icon := lucide.Bookmark()
			if d.Origin == ir.OriginGenerated {
				icon = lucide.Sparkles()
			}
			out = append(out, paletteEntry{
				Kind:   d.ID,
				Label:  d.Title,
				Icon:   icon,
				Origin: d.Origin,
				Tier:   d.Tier,
			})
		} else if includeAdvanced && d.Tier == ir.TierL2 {
			seen[d.ID] = true
			out = append(out, paletteEntry{
				Kind:   d.ID,
				Label:  d.Title,
				Icon:   paletteIconForKind(d.ID),
				Origin: d.Origin,
				Tier:   d.Tier,
			})
		}
	}
	return out
}

type stepBlockDrag struct {
	StepID    string
	BlockID   string
	FromIndex int
}

// StepBlockComposer renders the Design-mode interactive step workbench:
// step metadata header + ordered composable blocks[] + block_refs + 10-module insert palette.
func StepBlockComposer(v *View, step *Module) {
	if v == nil || step == nil {
		return
	}
	if !v.inHostRender {
		host, _ := v.ensureUI()
		host.Render(func() {
			v.inHostRender = true
			defer func() { v.inHostRender = false }()
			stepBlockComposerBody(v, step)
		})
		return
	}
	stepBlockComposerBody(v, step)
}

func stepBlockComposerBody(v *View, step *Module) {
	c := ui.Current()
	if v == nil || c == nil || step == nil {
		return
	}
	if v.UnifiedLive {
		renderLiveStepComposer(v, step)
		return
	}
	tok := theme.GetTokens(c.Theme())
	v.StepID = step.ID
	stepTitle := firstNonEmpty(textValue(step.Data, "title"), step.ID)
	execMode := firstNonEmpty(textValue(step.Data, "execution"), "executable")
	assayRef := textValue(step.Data, "assay")
	editable := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)

	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
		// Step Header Card (skipped when parent workbench/Run card already renders header)
		if !v.HideStepHeader {
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					if editable {
						titleBuf := v.ensureWidgetDraft("step_title:"+step.ID, stepTitle)
						titleSig := stringSignalFromPtr(v, "step_title:"+step.ID, titleBuf)
						ui.Box().Style(s.Width(s.Fill)).Children(func() {
							components.TextBox(titleSig, components.TextBoxOptions{Placeholder: "步骤标题"})
						})
						ui.Show(func() bool {
							t := titleSig.Get()
							return t != stepTitle && strings.TrimSpace(t) != ""
						}, func() {
							components.Button("保存标题", components.ButtonSecondary).OnClick(func() {
								if v.OnUpdateModule != nil {
									v.OnUpdateModule(step.ID, map[string]any{"title": strings.TrimSpace(titleSig.Peek())})
								}
							})
						})
					} else {
						ui.Text(stepTitle).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
						ui.Spacer()
					}
					if execMode == "organizational" {
						inlineBadge("组织分组")
					} else {
						inlineBadge("可执行步骤", components.BadgeAccent)
					}
					if assayRef != "" {
						inlineBadge(assayRef)
					}
				})
				if editable {
					ui.Row().Style(s.Gap(float32(tok.Spacing8)), s.Align(s.Center)).Children(func() {
						ui.Textf("ID: %s · 自由组合模块（无步骤类型限制）", step.ID).
							Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Spacer()
						toggleLabel := "转为组织分组"
						nextExec := "organizational"
						if execMode == "organizational" {
							toggleLabel = "转为可执行步骤"
							nextExec = "executable"
						}
						if len(mapSlice(step.Data["blocks"])) == 0 && v.OnUpdateModule != nil {
							components.Button(toggleLabel, components.ButtonGhost).OnClick(func() {
								props := map[string]any{"execution": nextExec}
								if nextExec == "organizational" {
									props["path"] = ""
									props["assay"] = ""
								}
								v.OnUpdateModule(step.ID, props)
							})
						}
					})
				}
			})
		}

		// Ordered inline blocks[] stream
		blocks := mapSlice(step.Data["blocks"])
		if len(blocks) == 0 && len(stringList(step.Data, "block_refs")) == 0 {
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing24)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Text("该步骤暂无内容模块").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
				ui.Text("从下方模块栏选择参数表、示意图/SVG、检查清单、计算器或数据表自由组合。").
					Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			})
		}

		for idx, bm := range blocks {
			idx := idx
			bk := textValue(bm, "kind")
			bid := textValue(bm, "id")
			bs := int(numOrZero(bm["schema"]))
			if bs <= 0 {
				bs = 1
			}
			dragOver := ui.NewSignal(false)
			wrapper := ui.Column().Style(
				s.Width(s.Fill),
				s.Gap(float32(tok.Spacing4)),
				s.Radius(float32(tok.PanelRadius)),
				s.When(dragOver, s.BorderWidth(1), s.BorderColor(tok.InfoText), s.Background(tok.InfoBg)),
			).Children(func() {
				if editable {
					hdr := ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.Hover(s.Background(tok.GhostHover)), ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Icon(lucide.GripVertical()).Style(s.Width(float32(tok.Spacing16)), s.Height(float32(tok.Spacing16)), s.TextColor(tok.TextMuted))
						ui.Textf("#%d · %s", idx+1, blockKindLabel(bk)).
							Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
						ui.Spacer()
						if idx > 0 && (v.OnMoveStepBlock != nil || v.OnMoveStepBlockIndex != nil) {
							upBtn := compactIconButton(lucide.ArrowUp(), "上移模块", components.ButtonGhost)
							upBtn.Style(ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}))
							theme.ApplyTactilePress(upBtn)
							components.Tooltip(upBtn, "上移此模块")
							upBtn.OnClick(func() {
								if v.OnMoveStepBlock != nil {
									v.OnMoveStepBlock(step.ID, bid, "up")
								} else if v.OnMoveStepBlockIndex != nil {
									v.OnMoveStepBlockIndex(step.ID, bid, idx-1)
								}
							})
						}
						if idx < len(blocks)-1 && (v.OnMoveStepBlock != nil || v.OnMoveStepBlockIndex != nil) {
							dnBtn := compactIconButton(lucide.ArrowDown(), "下移模块", components.ButtonGhost)
							dnBtn.Style(ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}))
							theme.ApplyTactilePress(dnBtn)
							components.Tooltip(dnBtn, "下移此模块")
							dnBtn.OnClick(func() {
								if v.OnMoveStepBlock != nil {
									v.OnMoveStepBlock(step.ID, bid, "down")
								} else if v.OnMoveStepBlockIndex != nil {
									v.OnMoveStepBlockIndex(step.ID, bid, idx+1)
								}
							})
						}
						if v.OnRemoveStepBlock != nil {
							rmBtn := compactIconButton(lucide.Trash(), "移除模块", components.ButtonGhost)
							rmBtn.Style(ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}))
							theme.ApplyTactilePress(rmBtn)
							components.Tooltip(rmBtn, "从步骤中移除此模块")
							rmBtn.OnClick(func() {
								v.OnRemoveStepBlock(step.ID, bid)
							})
						}
					})
					hdr.Style(s.Cursor(s.CursorGrab)).Drag(stepBlockDrag{
						StepID:    step.ID,
						BlockID:   bid,
						FromIndex: idx,
					})
				}
				v.RenderModule(bk, bs, bm)
			})
			if editable {
				wrapper.OnDragOver(func(dragged stepBlockDrag, over bool) {
					dragOver.Set(over && dragged.StepID == step.ID && dragged.FromIndex != idx)
				})
				wrapper.OnDrop(func(dragged stepBlockDrag, _ ui.Point) {
					dragOver.Set(false)
					if dragged.StepID == step.ID && dragged.FromIndex != idx {
						if v.OnMoveStepBlockIndex != nil {
							v.OnMoveStepBlockIndex(step.ID, dragged.BlockID, idx)
						} else if v.OnMoveStepBlock != nil {
							if dragged.FromIndex < idx {
								for stepMove := dragged.FromIndex; stepMove < idx; stepMove++ {
									v.OnMoveStepBlock(step.ID, dragged.BlockID, "down")
								}
							} else {
								for stepMove := dragged.FromIndex; stepMove > idx; stepMove-- {
									v.OnMoveStepBlock(step.ID, dragged.BlockID, "up")
								}
							}
						}
					}
				})
			}
		}

		// Resolved top-level block_refs previews (e.g. shared plate)
		for _, refID := range stringList(step.Data, "block_refs") {
			refID := refID
			if v.Doc == nil {
				continue
			}
			for i := range v.Doc.Modules {
				if v.Doc.Modules[i].ID == refID {
					m := v.Doc.Modules[i]
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						inlineBadge("引用全局模块 · " + firstNonEmpty(textValue(m.Data, "title"), blockKindLabel(m.Kind)))
						ui.Spacer()
						if editable && v.OnUpdateModule != nil {
							unBtn := compactIconButton(lucide.Trash(), "取消引用", components.ButtonGhost)
							components.Tooltip(unBtn, "移除模块引用")
							unBtn.OnClick(func() {
								nextRefs := removeString(append([]string{}, stringList(step.Data, "block_refs")...), refID)
								v.OnUpdateModule(step.ID, map[string]any{"block_refs": nextRefs})
							})
						}
					})
					v.RenderModule(m.Kind, m.Schema, m.Data)
					break
				}
			}
		}

		// UI-02 & UI-05: Focused Core-5 scientific modules + compact param_table & figure
		// (retiring redundant checklist/prose/subflow from primary insert menus while preserving
		// full SciGraph semantics, native Markdown `- [ ]`, and backward read compatibility).
		if editable && execMode != "organizational" && v.OnInsertStepBlock != nil {
			entries := registryPaletteEntries(v.ShowAdvancedPrimitives)
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(lucide.Plus()).Style(s.Width(float32(tok.Spacing16)), s.Height(float32(tok.Spacing16)), s.TextColor(tok.Accent))
					ui.Text("向本步骤插入通用模块").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
					ui.Spacer()
					menuBtn := iconButton(lucide.Plus(), "模块菜单", components.ButtonSecondary)
					kit.PopoverMenuButton(menuBtn, func(m *ui.Menu) {
						for i, ent := range entries {
							ent := ent
							if i == 5 || i == 9 {
								m.Separator()
							}
							m.Item(ent.Label).OnClick(func() {
								v.OnInsertStepBlock(step.ID, -1, defaultStarterBlock(v.Doc, step.ID, ent.Kind))
							})
						}
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
					for _, ent := range entries {
						ent := ent
						iconButton(ent.Icon, ent.Label, components.ButtonSecondary).OnClick(func() {
							blk := defaultStarterBlock(v.Doc, step.ID, ent.Kind)
							v.OnInsertStepBlock(step.ID, -1, blk)
						})
					}
				})
			})
		}
	})
}

func blockKindLabel(kind string) string {
	switch kind {
	case "prose":
		return "富文本"
	case "group_table":
		return "分组表"
	case "param_table":
		return "参数表"
	case "figure":
		return "示意图 / 图片"
	case "data_table":
		return "数据记录表"
	case "checklist":
		return "检查清单"
	case "calculator":
		return "计算器"
	case "timer":
		return "计时器"
	case "attachment":
		return "附件 / 采图"
	case "subflow":
		return "子流程"
	case "plate":
		return "容器 / 孔板"
	default:
		return kind
	}
}

func defaultStarterBlock(doc *Document, stepID, kind string) map[string]any {
	return DefaultStarterBlock(doc, stepID, kind)
}

// DefaultStarterBlock builds a ready-to-insert generic AsterML v2 module map.
func DefaultStarterBlock(doc *Document, stepID, kind string) map[string]any {
	return DefaultStarterBlockWithPrefs(doc, stepID, kind, 0, 0)
}

// DefaultStarterBlockWithPrefs builds a ready-to-insert generic AsterML v2 module map
// honoring user preferences for default plate format and mastermix excess percentage.
func DefaultStarterBlockWithPrefs(doc *Document, stepID, kind string, plateFormat, excessPct int) map[string]any {
	id := nextUniqueBlockID(doc, stepID+"-"+sanitizeIDFrag(kind))
	switch kind {
	case "prose":
		return map[string]any{"kind": "prose", "id": id, "schema": 1, "tone": "plain", "body": ""}
	case "group_table":
		return map[string]any{"kind": "group_table", "id": id, "schema": 1, "title": "实验分组", "rows": []any{}}
	case "param_table":
		return map[string]any{"kind": "param_table", "id": id, "schema": 1, "title": "实验条件", "rows": []any{
			map[string]any{"key": "volume", "label": "反应体积", "value": 100, "unit": "uL", "record_actual": true},
		}}
	case "figure":
		return map[string]any{
			"kind": "figure", "id": id, "schema": 1, "title": "图片 / 示意图",
			"caption": "",
			"svg":     `<svg viewBox="0 0 360 160"></svg>`,
		}
	case "data_table":
		return map[string]any{"kind": "data_table", "id": id, "schema": 1, "title": "数据记录表", "columns": []any{
			map[string]any{"key": "sample", "label": "样本", "value_kind": "text"},
			map[string]any{"key": "reading", "label": "测定值", "value_kind": "number", "unit": "AU"},
		}}
	case "checklist":
		return map[string]any{"kind": "checklist", "id": id, "schema": 1, "items": []any{
			map[string]any{"id": id + "-c1", "label": "核对实验器材与试剂", "blocking": false},
		}}
	case "calculator":
		blk := DefaultCalculatorPreset(doc, stepID, "dilution")
		if excessPct > 0 {
			blk["excess_ratio"] = float64(excessPct) / 100.0
		}
		return blk
	case "timer":
		return map[string]any{
			"kind": "timer", "id": id, "schema": 1, "title": "培养计时", "mode": "countdown",
			"duration": map[string]any{"value": 30, "unit": "min"},
		}
	case "attachment":
		return map[string]any{"kind": "attachment", "id": id, "schema": 1, "title": "实验照片/附件", "scope": "step_evidence"}
	case "subflow":
		return map[string]any{"kind": "subflow", "id": id, "schema": 1, "title": "详细子步骤", "items": []any{}}
	case "plate":
		fmtVal := plateFormat
		switch fmtVal {
		case 4, 6, 12, 24, 48, 96, 384:
		default:
			fmtVal = 12
		}
		return map[string]any{"kind": "plate", "id": id, "schema": 1, "title": fmt.Sprintf("%d 孔板布局", fmtVal), "format": fmtVal, "groups": map[string]any{}}
	}
	return map[string]any{"kind": "prose", "id": id, "schema": 1, "body": "新模块"}
}

func nextUniqueBlockID(doc *Document, base string) string {
	used := map[string]bool{}
	if doc != nil {
		flat, _ := flattenModules(doc.Modules)
		for _, m := range flat {
			used[m.ID] = true
		}
	}
	if !used[base] {
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if !used[cand] {
			return cand
		}
	}
}

// CalculatorFormulaPreset describes one universal formula template inside calculator@1 (mode: formula).
type CalculatorFormulaPreset struct {
	ID           string
	Label        string
	Category     string
	ShortFormula string
}

// CalculatorFormulaPresets returns the curated library of universal wet-lab formula presets.
// Every preset compiles strictly to generic `calculator@1` (`mode: formula`) with zero custom schemas.
func CalculatorFormulaPresets() []CalculatorFormulaPreset {
	return []CalculatorFormulaPreset{
		{ID: "dilution", Label: "稀释 C₁V₁ = C₂V₂", Category: "溶液稀释", ShortFormula: "V₁ = C₂V₂ / C₁"},
		{ID: "ratio_dilution", Label: "比例稀释 (1:N)", Category: "溶液稀释", ShortFormula: "V₁ = V₂ / N"},
		{ID: "serial_dilution", Label: "连续倍比稀释", Category: "溶液稀释", ShortFormula: "V_tr = V_step / (D - 1)"},
		{ID: "weighing_wv", Label: "% w/v 称量配液", Category: "称量配液", ShortFormula: "m = C(%) × V × 10"},
		{ID: "weighing", Label: "摩尔称量配液", Category: "称量配液", ShortFormula: "m = C · V · MW / 1000"},
		{ID: "mastermix", Label: "孔板预混液 (含余量)", Category: "孔板与细胞", ShortFormula: "V_tot = N · V₀ · (1 + r)"},
		{ID: "seeding", Label: "细胞接种稀释", Category: "孔板与细胞", ShortFormula: "V_cell = n_w · N / ρ"},
		{ID: "rcf_rpm", Label: "离心力换算 (RCF ↔ RPM)", Category: "通用物理", ShortFormula: "RCF = 1.118e-5 · r · RPM²"},
		{ID: "custom", Label: "自定义 LaTeX 公式", Category: "自由公式", ShortFormula: "自由输入变量与 LaTeX"},
	}
}

func latestPlateIDInDoc(doc *Document) string {
	if doc == nil {
		return ""
	}
	flat, _ := flattenModules(doc.Modules)
	last := ""
	for _, m := range flat {
		if m.Kind == "plate" && m.ID != "" {
			last = m.ID
		}
	}
	return last
}

// DefaultCalculatorPreset constructs a formula-centered LaTeX calculator preset.
func DefaultCalculatorPreset(doc *Document, stepID, preset string) map[string]any {
	id := nextUniqueBlockID(doc, stepID+"-calc")
	plateWellsRef := func() any {
		if doc != nil {
			if g := BuildSciGraph(doc); g != nil {
				if pl := g.PrimaryPlate(); pl != nil {
					if pl.BlankWells > 0 {
						return "@plate.sample_wells"
					}
					return "@plate.wells"
				}
			}
		}
		return 12
	}
	switch preset {
	case "mastermix":
		wellsVal := plateWellsRef()
		wellsLabel := "有效实验孔数"
		if wellsVal == "@plate.wells" {
			wellsLabel = "反应孔数"
		}
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "孔板预混液配制", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "N", "label": wellsLabel, "kind": "input", "value": wellsVal, "unit": "孔"},
				map[string]any{"key": "V_0", "label": "单孔加样体积", "kind": "input", "value": 200, "unit": "uL"},
				map[string]any{"key": "r", "label": "富余比例 (15% = 0.15)", "kind": "input", "value": 0.15, "unit": ""},
				map[string]any{"key": "V_tot", "label": "预混液总体积", "kind": "formula", "formula": `N \times V_{0} \times (1 + r)`, "unit": "uL"},
			},
		}
	case "ratio_dilution":
		plateRef := latestPlateIDInDoc(doc)
		inputs := map[string]any{
			"ratio_denom":          10,
			"volume_per_target_ul": 100,
			"overage_pct":          10,
			"target_scope":         "all_occupied_wells",
			"stock_label":          "工作母液",
			"diluent_label":        "完全培养基",
		}
		out := map[string]any{
			"kind":   "calculator",
			"id":     id,
			"schema": 1,
			"title":  "工作液比例配制",
			"mode":   "ratio_dilution",
			"inputs": inputs,
		}
		if plateRef != "" {
			inputs["source_mode"] = "bound"
			out["plate_ref"] = plateRef
		} else {
			inputs["source_mode"] = "manual"
			inputs["target_well_count"] = 12
		}
		return out
	case "serial_dilution":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "连续梯度稀释", "mode": "serial_dilution",
			"inputs": map[string]any{"top_conc": 100.0, "conc_unit": "µM", "dilution_factor": 2.0, "steps_count": 6, "step_volume_ul": 200.0, "dead_volume_ul": 20.0, "include_zero": true},
		}
	case "standard_curve":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "标准曲线拟合与反算", "mode": "standard_curve",
			"inputs": map[string]any{
				"model":       "ols",
				"metric":      "",
				"x_unit":      "µg/mL",
				"source_mode": "manual",
				"points":      []any{},
				"unknowns":    []any{},
			},
		}
	case "dose_response":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "剂量响应 / IC50 曲线", "mode": "dose_response",
			"inputs": map[string]any{
				"curve_mode": "dose_response",
				"x_label":    "浓度",
				"y_label":    "响应",
				"arms":       []any{},
			},
		}
	case "weighing_wv":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "% w/v 称量配液计算", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "C_w", "label": "目标质量体积浓度", "kind": "input", "value": 5, "unit": "% w/v"},
				map[string]any{"key": "V", "label": "配制终体积", "kind": "input", "value": 2, "unit": "mL"},
				map[string]any{"key": "m", "label": "需称取干粉质量", "kind": "formula", "formula": `C_{w} \times V \times 10`, "unit": "mg"},
			},
		}
	case "molar", "weighing":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "摩尔称量配液计算", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "C", "label": "目标摩尔浓度", "kind": "input", "value": 10, "unit": "mM"},
				map[string]any{"key": "V", "label": "配制终体积", "kind": "input", "value": 5, "unit": "mL"},
				map[string]any{"key": "MW", "label": "分子量", "kind": "input", "value": 543.5, "unit": "g/mol"},
				map[string]any{"key": "m", "label": "需称取溶质质量", "kind": "formula", "formula": `\frac{C \times V \times MW}{1000}`, "unit": "mg"},
			},
		}
	case "seeding":
		plateRef := latestPlateIDInDoc(doc)
		inputs := map[string]any{
			"target_cells_per_well": 5000,
			"volume_per_well_ul":    100,
			"overage_pct":           10,
			"dilution_factor":       1,
			"target_scope":          "cell_seeded_wells",
		}
		out := map[string]any{
			"kind":   "calculator",
			"id":     id,
			"schema": 1,
			"title":  "细胞计数与接种",
			"mode":   "seeding",
			"inputs": inputs,
		}
		if plateRef != "" {
			inputs["source_mode"] = "bound"
			out["plate_ref"] = plateRef
		} else {
			inputs["source_mode"] = "manual"
			inputs["target_well_count"] = 12
		}
		return out
	case "rcf_rpm":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "离心力换算 (RCF ↔ RPM)", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "r", "label": "转子有效半径", "kind": "input", "value": 10, "unit": "cm"},
				map[string]any{"key": "RPM", "label": "设定转速", "kind": "input", "value": 1500, "unit": "rpm"},
				map[string]any{"key": "RCF", "label": "相对离心力", "kind": "formula", "formula": `0.00001118 \times r \times RPM^{2}`, "unit": "×g"},
			},
		}
	case "blank", "custom":
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "自定义公式计算器", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "C_1", "label": "输入参数 1", "kind": "input", "value": 5, "unit": "% w/v"},
				map[string]any{"key": "V", "label": "配制体积", "kind": "input", "value": 2, "unit": "mL"},
				map[string]any{"key": "m", "label": "计算结果", "kind": "formula", "formula": `C_{1} \times V \times 10`, "unit": "mg"},
			},
		}
	default: // dilution
		return map[string]any{
			"kind": "calculator", "id": id, "schema": 1, "title": "溶液稀释配制 (C₁V₁ = C₂V₂)", "mode": "formula",
			"rows": []any{
				map[string]any{"key": "C_1", "label": "母液浓度", "kind": "input", "value": 100, "unit": "ug/mL"},
				map[string]any{"key": "C_2", "label": "目标浓度", "kind": "input", "value": 0.05, "unit": "ug/mL"},
				map[string]any{"key": "V_2", "label": "配制终体积", "kind": "input", "value": 5000, "unit": "uL"},
				map[string]any{"key": "V_1", "label": "取母液体积", "kind": "formula", "formula": `\frac{C_{2} \times V_{2}}{C_{1}}`, "unit": "uL"},
				map[string]any{"key": "V_dil", "label": "补加稀释液", "kind": "formula", "formula": `V_{2} - \frac{C_{2} \times V_{2}}{C_{1}}`, "unit": "uL"},
			},
		}
	}
}

// DefaultWave3Preset constructs a spec-valid AsterML v2 starter block for Wave 3 scientific components:
// "allocation_matrix" (SC-09), "slide_rack" (SC-04), "proportional_timeline" (SC-21), "image_compare" (SC-32).
func DefaultWave3Preset(doc *Document, stepID, preset string) map[string]any {
	prefix := firstNonEmpty(strings.TrimSpace(stepID), "w3")
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "allocation_matrix":
		id := nextUniqueBlockID(doc, prefix+"-alloc")
		return coreasterdoc.SerializeAllocationMatrix(id, "样本–检测分配矩阵", coreasterdoc.AllocationMatrixModel{
			Title: "样本–检测分配矩阵",
			Assays: []coreasterdoc.AllocationAssayTarget{
				{Key: "assay_col1", Label: "COL1", ControlEnabled: true, ControlLabel: "Ctrl-COL1 (No-1°)"},
				{Key: "assay_ocn", Label: "OCN", ControlEnabled: true, ControlLabel: "Ctrl-OCN (No-1°)"},
			},
			Samples: []coreasterdoc.AllocationSampleRow{
				{SampleID: "S01", Group: "Control", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
				{SampleID: "S02", Group: "Control", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
				{SampleID: "S03", Group: "Model", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
			},
		})
	case "slide_rack":
		id := nextUniqueBlockID(doc, prefix+"-rack")
		alloc := coreasterdoc.AllocationMatrixModel{
			Title: "样本–检测分配矩阵",
			Assays: []coreasterdoc.AllocationAssayTarget{
				{Key: "assay_col1", Label: "COL1", ControlEnabled: true, ControlLabel: "Ctrl-COL1 (No-1°)"},
				{Key: "assay_ocn", Label: "OCN", ControlEnabled: true, ControlLabel: "Ctrl-OCN (No-1°)"},
			},
			Samples: []coreasterdoc.AllocationSampleRow{
				{SampleID: "S01", Group: "Control", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
				{SampleID: "S02", Group: "Model", Role: "sample", Assignments: map[string]bool{"assay_col1": true, "assay_ocn": true}},
			},
		}
		rack := coreasterdoc.GenerateSlideRackFromAllocation(alloc, 1, "independent")
		rack.DefaultVolumePerRegionUL = 100
		p := coreasterdoc.BuildPlateFromSlideRack(id, "玻片与染色架布局", rack)
		if m := corePlateToLocalMap(p); m != nil {
			return m
		}
		return defaultStarterBlock(doc, stepID, "plate")
	case "proportional_timeline":
		id := nextUniqueBlockID(doc, prefix+"-timeline")
		return coreasterdoc.SerializeProportionalTimelineToTimer(id, "染色与孵育时间分布", coreasterdoc.ProportionalTimelineModel{
			Title:           "染色与孵育时间分布",
			BaseStartRFC333: time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local).Format(time.RFC3339),
			Intervals: []coreasterdoc.TimelineInterval{
				{ID: "iv-1", Label: "脱蜡复水与抗原修复", Lane: "主流程", ActionKind: "hands_on", OffsetMin: 0, DurationMin: 30, WindowMinMin: 20, WindowMaxMin: 40},
				{ID: "iv-2", Label: "血清封闭", Lane: "主流程", ActionKind: "wait", OffsetMin: 30, DurationMin: 60, WindowMinMin: 45, WindowMaxMin: 75},
				{ID: "iv-3", Label: "一抗 4℃ 过夜孵育", Lane: "主流程", ActionKind: "wait", OffsetMin: 90, DurationMin: 720, WindowMinMin: 600, WindowMaxMin: 840},
				{ID: "iv-4", Label: "二抗避光孵育与封片", Lane: "主流程", ActionKind: "wait", OffsetMin: 810, DurationMin: 60, WindowMinMin: 50, WindowMaxMin: 75},
			},
		})
	case "image_compare":
		id := nextUniqueBlockID(doc, prefix+"-imgcmp")
		return coreasterdoc.SerializeImageCompareToAttachment(id, "多条件显微图像对照", coreasterdoc.ImageCompareModel{
			Title:             "多条件显微图像对照",
			RowDimension:      "condition",
			ColDimension:      "channel",
			Conditions:        []string{"Control", "Model", "No-1° Ctrl"},
			Channels:          []string{"DAPI", "COL1", "OCN"},
			DefaultScaleBarUm: 50,
			Slots: []coreasterdoc.ImagePanelSlot{
				{SlotID: "slot-1", Condition: "Control", Channel: "DAPI", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
				{SlotID: "slot-2", Condition: "Control", Channel: "COL1", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
				{SlotID: "slot-3", Condition: "Control", Channel: "OCN", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
				{SlotID: "slot-4", Condition: "Model", Channel: "DAPI", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
				{SlotID: "slot-5", Condition: "Model", Channel: "COL1", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
				{SlotID: "slot-6", Condition: "Model", Channel: "OCN", FOVIndex: 1, Status: "empty", ScaleBarUm: 50},
			},
		})
	}
	return defaultStarterBlock(doc, stepID, "prose")
}

// DefaultWave4Preset constructs a spec-valid AsterML v2 starter block for Wave 4 molecular biology
// components: "gel_lanes" (SC-05), "wb_membrane_cut" (SC-30), "thermocycler" (SC-23), "group_mastermix" (SC-12).
func DefaultWave4Preset(doc *Document, stepID, preset string) map[string]any {
	prefix := firstNonEmpty(strings.TrimSpace(stepID), "w4")
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "gel_lanes":
		id := nextUniqueBlockID(doc, prefix+"-gel")
		gel := coreasterdoc.DefaultGelLanesModel("sds_page")
		p := coreasterdoc.BuildPlateFromGelLanes(id, "SDS-PAGE 凝胶泳道规划", gel)
		if m := corePlateToLocalMap(p); m != nil {
			return m
		}
		return defaultStarterBlock(doc, stepID, "plate")
	case "wb_membrane_cut":
		id := nextUniqueBlockID(doc, prefix+"-wb")
		var wb coreasterdoc.WBMembraneModel
		linked := false
		if doc != nil {
			flat, _ := flattenModules(doc.Modules)
			for _, m := range flat {
				if m.Kind == "plate" && m.Plate != nil {
					cp := localPlateToCorePlate(m.Plate)
					if coreasterdoc.IsGelLanesPlate(cp) {
						if gel, ok := coreasterdoc.ParseGelLanesFromPlate(cp); ok {
							wb = coreasterdoc.NewWBMembraneFromGel(m.ID, gel)
							linked = true
							break
						}
					}
				}
			}
		}
		if !linked {
			wb = coreasterdoc.DefaultWBMembraneModel()
		}
		return coreasterdoc.SerializeWBMembraneToAttachment(id, "Western Blot 裁膜与条带校准", wb)
	case "thermocycler":
		id := nextUniqueBlockID(doc, prefix+"-thermocycler")
		tc := coreasterdoc.DefaultThermocyclerModel("rt_qpcr_sybr")
		tc.ID = id
		return coreasterdoc.SerializeThermocyclerToTimer(id, "SYBR Green qPCR 热循环程序", tc)
	case "group_mastermix":
		id := nextUniqueBlockID(doc, prefix+"-mastermix")
		mm := coreasterdoc.DefaultMasterMixBlockModel()
		return coreasterdoc.SerializeMasterMixToCalculator(id, "qPCR Master Mix 配制清单", mm)
	}
	return defaultStarterBlock(doc, stepID, "prose")
}

// DefaultWave5Preset constructs a spec-valid blank/linked AsterML v2 starter block for Wave 5 components.
// Component Browser insertions never fabricate Ct measurements, confounded BlockIDs, or dangling hardcoded IDs.
func DefaultWave5Preset(doc *Document, stepID, preset string) map[string]any {
	prefix := firstNonEmpty(strings.TrimSpace(stepID), "w5")
	findFirstModuleID := func(match func(Module) bool) string {
		if doc == nil {
			return ""
		}
		flat, _ := flattenModules(doc.Modules)
		for _, m := range flat {
			if match(m) && m.ID != "" {
				return m.ID
			}
		}
		return ""
	}

	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "factorial_matrix":
		id := nextUniqueBlockID(doc, prefix+"-factorial")
		m := coreasterdoc.BlankFactorialMatrixModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "workflow_dag":
		id := nextUniqueBlockID(doc, prefix+"-dag")
		aliqID := findFirstModuleID(func(mod Module) bool { return mod.Kind == "data_table" && coreasterdoc.IsAliquotTransferModule(mod.Data) })
		m := coreasterdoc.BlankWorkflowDAGModel(aliqID)
		m.ID = id
		return m.ToBlockMap(id)
	case "aliquot_transfer":
		id := nextUniqueBlockID(doc, prefix+"-aliquot")
		facID := findFirstModuleID(func(mod Module) bool { return mod.Kind == "data_table" && coreasterdoc.IsFactorialMatrixModule(mod.Data) })
		m := coreasterdoc.BlankAliquotTransferModel(facID)
		m.ID = id
		return m.ToBlockMap(id)
	case "qc_gate":
		id := nextUniqueBlockID(doc, prefix+"-qcgate")
		cmpID := findFirstModuleID(func(mod Module) bool { return mod.Kind == "data_table" && coreasterdoc.IsGroupCompareModule(mod.Data) })
		deps := map[string][]string{}
		if cmpID != "" {
			deps["qc-rna-purity"] = []string{cmpID}
		}
		m := coreasterdoc.BlankQCGateModel(deps)
		m.ID = id
		return m.ToBlockMap(id)
	case "schedule_calendar":
		id := nextUniqueBlockID(doc, prefix+"-schedule")
		m := coreasterdoc.BlankScheduleCalendarModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "group_compare":
		id := nextUniqueBlockID(doc, prefix+"-compare")
		facID := findFirstModuleID(func(mod Module) bool { return mod.Kind == "data_table" && coreasterdoc.IsFactorialMatrixModule(mod.Data) })
		m := coreasterdoc.BlankGroupCompareModel(facID)
		m.ID = id
		return m.ToBlockMap(id)
	}
	return defaultStarterBlock(doc, stepID, "prose")
}

// ExampleWave5LinkedWorkflowBlocks builds an explicitly linked Wave 5 workflow fixture with matching
// module IDs, shared ParentSampleID identities (S01..S06), and explicit QC DependentOperationIDs.
func ExampleWave5LinkedWorkflowBlocks(prefix string) []map[string]any {
	p := firstNonEmpty(strings.TrimSpace(prefix), "w5")
	facID := p + "-factorial"
	aliqID := p + "-aliquot"
	dagID := p + "-dag"
	qcID := p + "-qcgate"
	calID := p + "-schedule"
	cmpID := p + "-compare"

	fac := coreasterdoc.DefaultFactorialMatrixModel()
	fac.ID = facID
	// 2x2 factorial where Treatment (Vehicle vs DrugX) shares balanced n=3 units
	aliq := coreasterdoc.DefaultAliquotTransferModel()
	aliq.ID = aliqID
	aliq.SourceRef = facID

	dag := coreasterdoc.DefaultWorkflowDAGModel()
	dag.ID = dagID
	for i := range dag.Nodes {
		if dag.Nodes[i].TransferRef != "" {
			dag.Nodes[i].TransferRef = aliqID
		}
	}

	qc := coreasterdoc.BlankQCGateModel(map[string][]string{
		"qc-rna-purity": {cmpID},
	})
	qc.ID = qcID

	cal := coreasterdoc.BlankScheduleCalendarModel()
	cal.ID = calID

	cmp := coreasterdoc.DefaultGroupCompareModel()
	cmp.ID = cmpID
	cmp.SourceRef = facID

	return []map[string]any{
		fac.ToBlockMap(facID),
		aliq.ToBlockMap(aliqID),
		dag.ToBlockMap(dagID),
		qc.ToBlockMap(qcID),
		cal.ToBlockMap(calID),
		cmp.ToBlockMap(cmpID),
	}
}

// DefaultWave6Preset constructs a clean blank spec-valid AsterML v2 starter block for all 10
// Wave 6 long-tail capabilities without fabricating experimental results or uncalibrated measurements.
func DefaultWave6Preset(doc *Document, stepID, preset string) map[string]any {
	prefix := firstNonEmpty(strings.TrimSpace(stepID), "w6")
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "cryo_box":
		id := nextUniqueBlockID(doc, prefix+"-cryo")
		p := coreasterdoc.BuildPlateFromCryoBox(id, coreasterdoc.BlankCryoBoxModel())
		if m := corePlateToLocalMap(p); m != nil {
			return m
		}
		return defaultStarterBlock(doc, stepID, "plate")
	case "culture_dish":
		id := nextUniqueBlockID(doc, prefix+"-dish")
		p := coreasterdoc.BuildPlateFromCultureDish(id, coreasterdoc.BlankCultureDishModel())
		if m := corePlateToLocalMap(p); m != nil {
			return m
		}
		return defaultStarterBlock(doc, stepID, "plate")
	case "animal_cage":
		id := nextUniqueBlockID(doc, prefix+"-cage")
		p := coreasterdoc.BuildPlateFromAnimalCage(id, coreasterdoc.BlankAnimalCageModel())
		if m := corePlateToLocalMap(p); m != nil {
			return m
		}
		return defaultStarterBlock(doc, stepID, "plate")
	case "randomization_blinding":
		id := nextUniqueBlockID(doc, prefix+"-rnd")
		m := coreasterdoc.BlankRandomizationModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "centrifuge_calc":
		id := nextUniqueBlockID(doc, prefix+"-cent")
		m := coreasterdoc.BlankCentrifugeModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "molarity_calc":
		id := nextUniqueBlockID(doc, prefix+"-mol")
		m := coreasterdoc.BlankMolarityModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "reagent_budget":
		id := nextUniqueBlockID(doc, prefix+"-budget")
		m := coreasterdoc.BlankReagentBudgetModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "multilayer_stack":
		id := nextUniqueBlockID(doc, prefix+"-stack")
		m := coreasterdoc.BlankMultilayerStackModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "quantitative_canvas":
		id := nextUniqueBlockID(doc, prefix+"-quant")
		m := coreasterdoc.BlankQuantCanvasModel()
		m.ID = id
		return m.ToBlockMap(id)
	case "conceptual_schematic":
		id := nextUniqueBlockID(doc, prefix+"-schematic")
		m := coreasterdoc.BlankSchematicFigureModel()
		m.ID = id
		return m.ToBlockMap(id)
	}
	return defaultStarterBlock(doc, stepID, "prose")
}

// ExampleWave6LongtailWorkflowBlocks builds an explicitly linked Wave 6 workflow fixture
// covering all 10 long-tail capabilities with consistent identities and calibrated constraints.
func ExampleWave6LongtailWorkflowBlocks(prefix string) []map[string]any {
	p := firstNonEmpty(strings.TrimSpace(prefix), "w6")

	cryo := coreasterdoc.BlankCryoBoxModel()
	cryo.Title = "细胞冻存盒存储索引"
	cryo.Slots = []coreasterdoc.CryoSlot{
		{Slot: "A1", SampleID: "CRYO-01", ParentSampleID: "U1", CellLine: "Ctrl", Passage: "P12", Occupied: true},
		{Slot: "A2", SampleID: "CRYO-02", ParentSampleID: "U2", CellLine: "Drug", Passage: "P12", Occupied: true},
	}
	cryoMap := corePlateToLocalMap(coreasterdoc.BuildPlateFromCryoBox(p+"-cryo", cryo))

	dish := coreasterdoc.BlankCultureDishModel()
	dish.Title = "Transwell 小室与 TEER 记录"
	dish.Slots = []coreasterdoc.CultureVesselSlot{
		{Slot: "A1", Group: "Ctrl", SampleID: "TW-01", VesselKind: "transwell_12mm", GrowthAreaCM2: 1.12, InsertID: "INS-01", TEEROhmsCM2: 245},
		{Slot: "A2", Group: "Drug", SampleID: "TW-02", VesselKind: "transwell_12mm", GrowthAreaCM2: 1.12, InsertID: "INS-02", TEEROhmsCM2: 310},
	}
	dishMap := corePlateToLocalMap(coreasterdoc.BuildPlateFromCultureDish(p+"-dish", dish))

	cage := coreasterdoc.BlankAnimalCageModel()
	cage.Title = "动物房笼位分配与个体编码"
	cage.MaxPerCage = 3
	cage.Animals = []coreasterdoc.AnimalUnit{
		{Slot: "A1", AnimalID: "M01", CageID: "C1", Group: "Ctrl"},
		{Slot: "A2", AnimalID: "M02", CageID: "C1", Group: "Drug"},
	}
	cageMap := corePlateToLocalMap(coreasterdoc.BuildPlateFromAnimalCage(p+"-cage", cage))

	rnd := coreasterdoc.BlankRandomizationModel()
	rnd.ID = p + "-rnd"
	rnd.BlockSize = 4
	_ = coreasterdoc.PermutedBlockRandomize(&rnd, []string{"U1", "U2", "U3", "U4"}, []string{"Male", "Male", "Female", "Female"})

	cent := coreasterdoc.BlankCentrifugeModel()
	cent.ID = p + "-cent"

	mol := coreasterdoc.BlankMolarityModel()
	mol.ID = p + "-mol"

	bud := coreasterdoc.BlankReagentBudgetModel()
	bud.ID = p + "-budget"
	bud.Items = []coreasterdoc.ReagentBudgetItem{
		{ID: "b1", Name: "DMEM 完全培养基", PantryURI: "pantry://dmem", RequiredQty: 50, AvailableStock: 250, Unit: "mL", Critical: true},
		{ID: "b2", Name: "Matrigel 基质胶", PantryURI: "pantry://matrigel", RequiredQty: 2, AvailableStock: 5, Unit: "mL", Critical: false},
	}

	stack := coreasterdoc.BlankMultilayerStackModel()
	stack.ID = p + "-stack"
	stack.MaxFunctionalSumUM = 600
	stack.Layers = []coreasterdoc.StackLayer{
		{ID: "l1", Name: "PDMS 微流控基底", IsSubstrate: true, PlannedThicknessUM: 180},
		{ID: "l2", Name: "GelMA 水凝胶层", PlannedThicknessUM: 240},
	}

	qc := coreasterdoc.BlankQuantCanvasModel()
	qc.ID = p + "-quant"
	qc.PixelCalibrated = true
	qc.PxPerMM = 10.0
	qc.Shapes = []coreasterdoc.QuantShape{
		{ID: "s1", Label: "抑菌环 #1", ShapeKind: "circle", XMM: 22, YMM: 20, DiameterMM: 18, MeasuredMM: 18.2},
	}

	fig := coreasterdoc.BlankSchematicFigureModel()
	fig.ID = p + "-schematic"

	return []map[string]any{
		cryoMap,
		dishMap,
		cageMap,
		rnd.ToBlockMap(rnd.ID),
		cent.ToBlockMap(cent.ID),
		mol.ToBlockMap(mol.ID),
		bud.ToBlockMap(bud.ID),
		stack.ToBlockMap(stack.ID),
		qc.ToBlockMap(qc.ID),
		fig.ToBlockMap(fig.ID),
	}
}

func renderLiveStepComposer(v *View, step *Module) {
	c := ui.Current()
	tok := theme.GetTokens(c.Theme())
	prevStep := v.StepID
	v.StepID = step.ID
	defer func() { v.StepID = prevStep }()
	editable := v.Mode == ModeDesign && !v.ReadOnly && v.Can(PermDocumentEdit)
	stepTitle := firstNonEmpty(textValue(step.Data, "title"), step.ID)
	blocks := mapSlice(step.Data["blocks"])

	buildInsertMenu := func(m *ui.Menu, insertIdx int) {
		m.Item("文本段落").OnClick(func() {
			v.OnInsertStepBlock(step.ID, insertIdx, defaultStarterBlock(v.Doc, step.ID, "prose"))
		})
		m.Item("检查清单").OnClick(func() {
			v.OnInsertStepBlock(step.ID, insertIdx, defaultStarterBlock(v.Doc, step.ID, "checklist"))
		})
		m.Item("计时器").OnClick(func() {
			v.OnInsertStepBlock(step.ID, insertIdx, defaultStarterBlock(v.Doc, step.ID, "timer"))
		})
		m.Separator()
		m.Item("实验分组表").OnClick(func() {
			v.OnInsertStepBlock(step.ID, insertIdx, defaultStarterBlock(v.Doc, step.ID, "group_table"))
		})
		m.Item("实验条件参数表").OnClick(func() {
			v.OnInsertStepBlock(step.ID, insertIdx, defaultStarterBlock(v.Doc, step.ID, "param_table"))
		})
		m.Item("孔板 / 管架").OnClick(func() {
			v.OnInsertStepBlock(step.ID, insertIdx, defaultStarterBlock(v.Doc, step.ID, "plate"))
		})
		m.Item("通用数据记录表").OnClick(func() {
			v.OnInsertStepBlock(step.ID, insertIdx, defaultStarterBlock(v.Doc, step.ID, "data_table"))
		})
		m.Submenu("定量计算表", func(sub *ui.Menu) {
			sub.Item("母液稀释 (C1·V1=C2·V2)").OnClick(func() {
				v.OnInsertStepBlock(step.ID, insertIdx, DefaultCalculatorPreset(v.Doc, step.ID, "dilution"))
			})
			sub.Item("预混液体系配制").OnClick(func() {
				v.OnInsertStepBlock(step.ID, insertIdx, DefaultCalculatorPreset(v.Doc, step.ID, "mastermix"))
			})
			sub.Item("摩尔配液称量").OnClick(func() {
				v.OnInsertStepBlock(step.ID, insertIdx, DefaultCalculatorPreset(v.Doc, step.ID, "molar"))
			})
			sub.Item("细胞计数铺板").OnClick(func() {
				v.OnInsertStepBlock(step.ID, insertIdx, DefaultCalculatorPreset(v.Doc, step.ID, "seeding"))
			})
			sub.Item("空白参数公式表").OnClick(func() {
				v.OnInsertStepBlock(step.ID, insertIdx, DefaultCalculatorPreset(v.Doc, step.ID, "blank"))
			})
		})
		m.Separator()
		m.Item("图片 / 示意图").OnClick(func() {
			v.OnInsertStepBlock(step.ID, insertIdx, defaultStarterBlock(v.Doc, step.ID, "figure"))
		})
		m.Item("附件与采图").OnClick(func() {
			v.OnInsertStepBlock(step.ID, insertIdx, defaultStarterBlock(v.Doc, step.ID, "attachment"))
		})
		m.Item("子流程").OnClick(func() {
			v.OnInsertStepBlock(step.ID, insertIdx, defaultStarterBlock(v.Doc, step.ID, "subflow"))
		})
		if sharedBlockClipboard != nil {
			m.Separator()
			m.Item("粘贴已复制组件").Shortcut(ui.Cmd, ui.KeyV).OnClick(func() {
				clone := cloneAnyMap(sharedBlockClipboard)
				delete(clone, "id")
				v.OnInsertStepBlock(step.ID, insertIdx, clone)
			})
		}
	}

	renderHoverInsertGap := func(insertIdx int, alwaysShow bool) {
		if !editable || v.OnInsertStepBlock == nil {
			return
		}
		gapHovered := ui.NewSignal(false)
		gapBox := ui.Row().Key(fmt.Sprintf("gap-%s-%d", step.ID, insertIdx)).Style(
			s.Width(s.Fill),
			s.Height(float32(tok.Spacing16)),
			s.Align(s.Center),
			s.Gap(float32(tok.Spacing4)),
			ui.LiveOpacity(ui.AnimateTo(func() float32 {
				if gapHovered.Get() || alwaysShow {
					return 1
				}
				return 0
			}, theme.MotionMicroFade)),
		).OnHover(gapHovered.Set)
		gapBox.Children(func() {
			ui.Box().Style(s.Grow(1), s.Height(1), s.Background(tok.Accent.Alpha(.35)))
			plusBtn := compactIconButton(lucide.Plus(), "在此处插入组件", components.ButtonGhost)
			plusBtn.Style(ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}))
			theme.ApplyTactilePress(plusBtn)
			kit.PopoverMenuButton(plusBtn, func(m *ui.Menu) {
				buildInsertMenu(m, insertIdx)
			})
			ui.Box().Style(s.Grow(1), s.Height(1), s.Background(tok.Accent.Alpha(.35)))
		})
	}

	// Compute subtle step-checklist completion state for instrument-style indicator settle
	totalStepChecks, doneStepChecks := 0, 0
	for _, bm := range blocks {
		if textValue(bm, "kind") == "checklist" {
			for _, it := range mapSlice(bm["items"]) {
				totalStepChecks++
				cid := textValue(it, "id")
				doneInline, _ := it["done"].(bool)
				if doneInline || v.CheckedItems[cid] || v.CheckedItems[step.ID+":"+cid] {
					doneStepChecks++
				}
			}
		}
	}

	if v.stepCollapsed == nil {
		v.stepCollapsed = map[string]bool{}
	}
	collapsed := v.stepCollapsed[step.ID]
	stepMatchesSearch := false
	if sq := strings.ToLower(strings.TrimSpace(v.SearchQuery)); sq != "" {
		if strings.Contains(strings.ToLower(stepTitle), sq) {
			stepMatchesSearch = true
		} else {
			for _, bm := range blocks {
				if strings.Contains(strings.ToLower(fmt.Sprintf("%v", bm)), sq) {
					stepMatchesSearch = true
					collapsed = false
					break
				}
			}
		}
	}

	// Compute 1-based ordinal index of this step among all steps in the document.
	stepOrdinal := 0
	if v != nil && v.Doc != nil {
		for _, m := range v.Doc.Modules {
			if m.Kind == "step" {
				stepOrdinal++
				if m.ID == step.ID {
					break
				}
			}
		}
	}

	stepBox := ui.Column().Style(s.Width(s.Fill), s.Overflow(s.Clip))
	kit.ApplyElevation(stepBox, tok, kit.ElevationCard)
	if stepMatchesSearch {
		stepBox.Style(s.BorderWidth(1), s.BorderColor(tok.Accent.Alpha(0.55)))
	}
	stepBox.Children(func() {
		// Distinct native Step Card header band so steps are unmistakably separated from inner components.
		hdrRow := ui.Row().Key("live-step-hdr:"+step.ID).Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing16)), s.Background(tok.Elevated.Alpha(0.5)), s.Align(s.Center), s.Gap(float32(tok.Spacing8)))
		if v.ScrollToStepID != "" && v.ScrollToStepID == step.ID {
			hdrRow.ScrollIntoView(ui.ScrollIntoViewOptions{})
			v.ScrollToStepID = ""
		}
		hdrRow.Children(func() {
			chev := lucide.ChevronDown()
			chevTip := "折叠本步骤"
			if collapsed {
				chev = lucide.ChevronRight()
				chevTip = "展开本步骤"
			}
			foldBtn := compactIconButton(chev, chevTip, components.ButtonGhost)
			foldBtn.Style(ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}))
			theme.ApplyTactilePress(foldBtn)
			foldBtn.OnClick(func() {
				v.stepCollapsed[step.ID] = !collapsed
				v.markManualStepCollapse()
				v.invalidate()
			})
			if stepOrdinal > 0 {
				ui.Textf("%02d", stepOrdinal).
					Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Medium), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"), s.SingleLine(true), s.NoShrink(true))
			}
			displayStepTitle := stepTitle
			if stepOrdinal > 0 {
				displayStepTitle = stripLeadingStepNumber(stepTitle)
			}
			if editable {
				stBuf := v.ensureWidgetDraft("live_step_t:"+step.ID, displayStepTitle)
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					commitStepTitle := func() {
						nextTitle := strings.TrimSpace(*stBuf)
						if nextTitle == "" || nextTitle == stepTitle || nextTitle == displayStepTitle {
							return
						}
						if v.OnUpdateModule != nil {
							v.OnUpdateModule(step.ID, map[string]any{"title": nextTitle})
						} else if v.Doc != nil && v.OnChange != nil {
							if nextSrc, uErr := v.Doc.UpdateModule(step.ID, map[string]any{"title": nextTitle}); uErr == nil {
								v.OnChange(nextSrc)
							}
						}
					}
					ti := BorderlessTextInput(tok, stBuf, float32(tok.TextSection), false, "输入步骤名称…")
					ti.Style(s.FontWeight(s.Semibold))
					ti.OnSubmit(commitStepTitle)
					ti.OnFocus(func(foc bool) {
						if !foc {
							commitStepTitle()
						}
					})
				})
			} else {
				ui.Text(displayStepTitle).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
			}
			if collapsed && len(blocks) > 0 {
				inlineBadge(fmt.Sprintf("%d 个组件", len(blocks)))
			}
			if totalStepChecks > 0 {
				allDone := doneStepChecks == totalStepChecks
				targetFg := tok.TextMuted
				dotCol := tok.BorderStrong
				if allDone {
					targetFg = tok.Success
					dotCol = tok.Success
				}
				pillBox := ui.Row().Key("step-chk-prog:"+step.ID).Style(
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing4)),
					s.NoShrink(true),
				)
				pillBox.Children(func() {
					if allDone {
						ui.Icon(lucide.Check()).Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.TextColor(targetFg)).ContentTransition(theme.IconMorph())
					} else {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(float32(tok.PillRadius)), s.Background(dotCol), s.NoShrink(true))
					}
					ui.Textf("%d/%d", doneStepChecks, totalStepChecks).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(targetFg), s.SingleLine(true), s.FontFeatures("tnum")).ContentTransition(theme.NumericRoll(false))
				})
			}
			if editable && v.OnInsertStepBlock != nil {
				addBtn := components.Button("+ 添加组件", components.ButtonGhost)
				kit.PopoverMenuButton(addBtn, func(m *ui.Menu) {
					buildInsertMenu(m, len(blocks))
				})
			}
		})
		if collapsed {
			return
		}
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))

		// Step Card body containing all nested components clearly scoped to this step.
		ui.Column().Key("live-step-body:"+step.ID).Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing16))).Children(func() {
			if len(blocks) == 0 && len(stringList(step.Data, "block_refs")) == 0 {
				if editable && v.OnInsertStepBlock != nil {
					slotBtn := ui.ButtonBase().Key("empty-step-slot:"+step.ID).Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(s.Transparent),
						s.Hover(s.Background(tok.GhostHover)),
						s.AlignSelf(s.Start),
						ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
					).Label("+ 添加内容")
					theme.ApplyTactilePress(slotBtn)
					slotBtn.Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Icon(lucide.Plus()).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.TextMuted))
							ui.Text("添加内容").Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.TextMuted))
						})
					})
					kit.PopoverMenuButton(slotBtn, func(m *ui.Menu) {
						buildInsertMenu(m, 0)
					})
				} else {
					ui.Text("暂无内容").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				}
				return
			}

			for idx, bm := range blocks {
				idx, bm := idx, bm
				bk := textValue(bm, "kind")
				bid := textValue(bm, "id")
				bs := int(numOrZero(bm["schema"]))
				if bs <= 0 {
					bs = 1
				}

				rowHovered := ui.NewSignal(false)
				rowDragging := ui.NewSignal(false)
				dragOver := ui.NewSignal(false)
				blockRow := ui.Row().Key("blk-row-"+bid).Style(
					s.Width(s.Fill),
					s.Align(s.Start),
					s.Gap(float32(tok.Spacing4)),
					theme.AccordionTransition(),
					s.When(rowDragging, s.Opacity(0.45)),
					s.When(dragOver, s.BorderWidth(1), s.BorderColor(tok.InfoText), s.Background(tok.InfoBg)),
				).OnHover(rowHovered.Set)
				if v.ScrollToModuleID != "" && v.ScrollToModuleID == bid {
					blockRow.ScrollIntoView(ui.ScrollIntoViewOptions{})
					v.ScrollToModuleID = ""
				}
				blockRow.Children(func() {
					if editable {
						grip := ui.Box().Key("grip-"+bid).Style(
							s.Width(float32(tok.Spacing16)),
							s.Height(float32(tok.Spacing24)),
							s.Radius(float32(tok.ControlRadius)),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorGrab),
							s.Hover(s.Background(tok.GhostHover)),
							ui.Animate(&ui.Transition{Animation: theme.MotionMicro, Colors: true}),
							ui.LiveOpacity(ui.AnimateTo(func() float32 {
								if rowHovered.Get() {
									return 1
								}
								return 0
							}, theme.MotionMicroFade)),
						).Label("操作块 · " + firstNonEmpty(textValue(bm, "title"), blockKindLabel(bk)))
						theme.ApplyTactilePress(grip)
						grip.Children(func() {
							ui.Icon(lucide.GripVertical()).Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.TextColor(tok.TextMuted))
						})
						grip.Drag(stepBlockDrag{StepID: step.ID, BlockID: bid, FromIndex: idx}).OnDragging(rowDragging.Set)
						asterContextMenu(grip, func(m *asterMenu) {
							v.buildBlockContextMenu(m, step.ID, bid, idx, len(blocks), bk, bs, bm, editable)
						})
					}
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						v.RenderModule(bk, bs, bm)
					})
				})

				asterContextMenu(blockRow, func(m *asterMenu) {
					v.buildBlockContextMenu(m, step.ID, bid, idx, len(blocks), bk, bs, bm, editable)
				})
				if editable {
					blockRow.OnDragOver(func(dragged stepBlockDrag, over bool) {
						dragOver.Set(over && dragged.StepID == step.ID && dragged.FromIndex != idx)
					})
					blockRow.OnDrop(func(dragged stepBlockDrag, _ ui.Point) {
						dragOver.Set(false)
						if dragged.StepID == step.ID && dragged.FromIndex != idx {
							if v.OnMoveStepBlockIndex != nil {
								v.OnMoveStepBlockIndex(step.ID, dragged.BlockID, idx)
							} else if v.OnMoveStepBlock != nil {
								if idx > dragged.FromIndex {
									v.OnMoveStepBlock(step.ID, dragged.BlockID, "down")
								} else {
									v.OnMoveStepBlock(step.ID, dragged.BlockID, "up")
								}
							}
						}
					})
					// Check slash menu open trigger from prose block
					slashOpen := boolSignalFromPtr(v, "slash-menu-step:"+step.ID+":"+bid, v.ensureWidgetBool("slash-menu-step:"+step.ID+":"+bid))
					if v.OnInsertStepBlock != nil {
						components.Popover(blockRow, slashOpen, func(panel ui.Element) {
							panel.Style(s.Width(float32(tok.Spacing48)*5), s.Padding(float32(tok.Spacing8)), s.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("插入组件").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.TextMuted))
								for _, ent := range registryPaletteEntries(v.ShowAdvancedPrimitives) {
									ent := ent
									components.Button(ent.Label, components.ButtonGhost).OnClick(func() {
										slashOpen.Set(false)
										v.OnInsertStepBlock(step.ID, idx+1, DefaultStarterBlockWithPrefs(v.Doc, step.ID, ent.Kind, v.DefaultPlateFormat, v.DefaultExcessPct))
									})
								}
							})
						})
					}
				}
				if idx < len(blocks)-1 {
					renderHoverInsertGap(idx+1, false)
				}
			}

			// Resolved top-level block_refs
			for _, refID := range stringList(step.Data, "block_refs") {
				if v.Doc == nil {
					continue
				}
				for i := range v.Doc.Modules {
					if v.Doc.Modules[i].ID == refID {
						m := v.Doc.Modules[i]
						v.RenderModule(m.Kind, m.Schema, m.Data)
						break
					}
				}
			}
		})
	})
}

func (v *View) buildBlockContextMenu(m *asterMenu, stepID, blockID string, idx, total int, kind string, schema int, bm map[string]any, editable bool) {
	if editable {
		m.Item("剪切").Shortcut("Ctrl+X").OnClick(func() {
			sharedBlockClipboard = cloneAnyMap(bm)
			if v.OnRemoveStepBlock != nil {
				v.OnRemoveStepBlock(stepID, blockID)
			}
		})
		m.Item("复制块").Shortcut("Ctrl+C").OnClick(func() {
			sharedBlockClipboard = cloneAnyMap(bm)
		})
		m.Item("粘贴到下方").Shortcut("Ctrl+V").Disabled(sharedBlockClipboard == nil || v.OnInsertStepBlock == nil).OnClick(func() {
			if sharedBlockClipboard == nil || v.OnInsertStepBlock == nil {
				return
			}
			clone := cloneAnyMap(sharedBlockClipboard)
			delete(clone, "id")
			v.OnInsertStepBlock(stepID, idx+1, clone)
		})
		m.Item("创建副本").Shortcut("Ctrl+D").OnClick(func() {
			if v.OnDuplicateBlock != nil {
				v.OnDuplicateBlock(stepID, blockID)
			} else if v.OnInsertStepBlock != nil {
				clone := cloneAnyMap(bm)
				delete(clone, "id")
				v.OnInsertStepBlock(stepID, idx+1, clone)
			}
		})
		m.Separator()
		m.Item("上移").Disabled(idx == 0).OnClick(func() {
			if v.OnMoveStepBlockIndex != nil {
				v.OnMoveStepBlockIndex(stepID, blockID, idx-1)
			} else if v.OnMoveStepBlock != nil {
				v.OnMoveStepBlock(stepID, blockID, "up")
			}
		})
		m.Item("下移").Disabled(idx >= total-1).OnClick(func() {
			if v.OnMoveStepBlockIndex != nil {
				v.OnMoveStepBlockIndex(stepID, blockID, idx+1)
			} else if v.OnMoveStepBlock != nil {
				v.OnMoveStepBlock(stepID, blockID, "down")
			}
		})
		m.Separator()
		if v.OnRemoveStepBlock != nil {
			m.Item("删除").Shortcut("Del").OnClick(func() {
				v.OnRemoveStepBlock(stepID, blockID)
			})
		}
		m.Separator()
	}
	v.buildComponentShareMenu(m, kind, schema, bm)
}
