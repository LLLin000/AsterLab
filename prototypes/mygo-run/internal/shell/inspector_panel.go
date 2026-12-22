package shell

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

// RightTabInspector is the right-drawer tab index for the context-aware
// component Inspector. Indices 0..3 remain unchanged (大纲 / 速算计时 / 关联体检 / AsterNous).
const RightTabInspector = 4

// InspectorTarget identifies the currently focused component instance shown in
// the right-drawer Inspector panel.
type InspectorTarget struct {
	NodeID       string
	DefID        string
	DefVersion   int
	Title        string
	Origin       ir.Origin
	Tier         ir.Tier
	Density      string // micro | compact | body | operate
	WidthMode    string // auto | full
	Props        map[string]any
	SlotChildren map[string][]string
}

// InspectorCallbacks connects Inspector actions back to the host document/IR runtime.
type InspectorCallbacks struct {
	OnSetProp        func(nodeID, propName string, value any)
	OnSetLayout      func(nodeID, density, widthMode string)
	OnSetStructure   func(moduleID string, slots map[string][]string) error
	OnForkCustom     func(forkDef *ir.ComponentDef)
	OnSaveCustom     func(def *ir.ComponentDef)
	OnUpgradeVersion func(nodeID string, targetVersion int)
	OnAskAI          func(selectionPrompt string)
}

// InspectorState holds the active Inspector target, selected editing section, and callbacks.
type InspectorState struct {
	Target      *InspectorTarget
	Section     string // "params" | "layout" | "structure"
	Callbacks   InspectorCallbacks
	LastError    string
	LastStatus   string
	ShowTechMeta bool
	propSynced   map[string]string
	openAddSlot  string
}

var inspectorStates weakShellMap[*InspectorState]

// SetInspectorState binds the active Inspector state to this Shell instance.
func (s *Shell) SetInspectorState(st *InspectorState) {
	inspectorStates.set(s, st)
}

// InspectorState returns the bound Inspector state for this Shell instance, if any.
func (s *Shell) InspectorState() *InspectorState {
	st, _ := inspectorStates.get(s)
	return st
}

// OpenInspector opens the right companion drawer on the component Inspector tab.
func (s *Shell) OpenInspector(target *InspectorTarget, callbacks ...InspectorCallbacks) {
	if s == nil {
		return
	}
	st := s.InspectorState()
	if st == nil {
		st = &InspectorState{Section: "params"}
	}
	if st.Section == "" {
		st.Section = "params"
	}
	st.Target = target
	st.LastError = ""
	st.LastStatus = ""
	st.propSynced = nil
	st.openAddSlot = ""
	if len(callbacks) > 0 {
		st.Callbacks = callbacks[0]
	}
	s.SetInspectorState(st)
	s.RightOpen = true
	s.RightTab = RightTabInspector
	s.autoCollapseOppositeForNarrowDesktop(true)
	s.Invalidate()
}

var inspectorHumanLabels = map[string]string{
	"sample_linkage": "跨容器样本关联",
	"topology":       "容器形态",
	"format":         "规格孔数",
	"rows":           "行数",
	"columns":        "列数",
	"assay":          "检测项目",
	"timepoint":      "时间点",
	"title":          "标题",
	"groups":         "孔位分组",
	"samples":        "独立样本",
	"roles":          "孔位角色",
	"replicates":     "技术复孔",
	"factors":        "实验因子",
}

func inspectorPropLabel(name, schemaLabel string) string {
	normName := strings.ToLower(strings.TrimSpace(name))
	lbl := strings.TrimSpace(schemaLabel)
	if lbl != "" && !strings.EqualFold(lbl, normName) {
		if mapped, ok := inspectorHumanLabels[strings.ToLower(lbl)]; ok {
			return mapped
		}
		return lbl
	}
	if mapped, ok := inspectorHumanLabels[normName]; ok {
		return mapped
	}
	if lbl != "" {
		return lbl
	}
	return name
}

func inspectorPropSubtitleAndTip(ps ir.PropSpec) (sub, tip string) {
	desc := strings.TrimSpace(ps.Description)
	if ps.Unit != "" {
		return "单位：" + ps.Unit, desc
	}
	if desc == "" {
		return "", ""
	}
	// Keep inline subtitle clean & un-truncated; verbose option lists move to tooltip.
	if len([]rune(desc)) <= 14 && !strings.Contains(desc, "/") {
		return desc, ""
	}
	return "", desc
}

func renderInspectorField(
	tok theme.Tokens,
	inspSize ui.Reader[ui.Size],
	key, label, sub, tip string,
	mut craft.MutabilityKind,
	control func(stacked bool),
) {
	isNarrow := func() bool {
		if inspSize == nil {
			return false
		}
		w := inspSize.Get().Width
		return w > 0 && w < 320
	}
	ui.DynamicOn(isNarrow, func(stacked bool) {
		if !stacked {
			var ctrlFn func()
			if control != nil {
				ctrlFn = func() { control(false) }
			}
			row := craft.InspectorFieldRow(tok.Tokens, key, label, sub, mut, ctrlFn)
			if tip != "" {
				components.Tooltip(row, tip)
			}
			return
		}
		locked := mut.IsLocked()
		labelColor := tok.Text
		if locked {
			labelColor = tok.TextMuted
		}
		col := ui.Column().
			Key(key + "-stack").
			Label(label).
			Style(
				style.Width(style.Fill),
				style.MinWidth(0),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				style.Gap(float32(tok.Spacing4)),
				style.BorderWidth(0, 0, 1, 0),
				style.BorderColor(tok.HairlineDivider),
				style.When(!locked, style.Hover(style.Background(tok.GhostHover))),
			)
		if tip != "" {
			components.Tooltip(col, tip)
		}
		col.Children(func() {
			ui.Row().Style(
				style.Width(style.Fill),
				style.MinWidth(0),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				ui.Text(label).Style(
					style.Grow(1),
					style.MinWidth(0),
					style.FontSize(float32(tok.TextData)),
					style.FontWeight(style.Medium),
					style.TextColor(labelColor),
					style.SingleLine(true),
					style.Ellipsis("…"),
				).TooltipTruncated()
				if sub != "" {
					ui.Text(sub).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.SingleLine(true),
						style.Ellipsis("…"),
						style.NoShrink(true),
					).TooltipTruncated()
				}
				if locked {
					badge := ui.Row().
						Label("科学参数已保护").
						Style(
							style.Align(style.Center),
							style.MinHeight(float32(tok.IconBoxSize)),
							style.Padding(0, float32(tok.Spacing8), 0, float32(tok.Spacing4)),
							style.Radius(float32(tok.ControlRadius)),
							style.Background(tok.Elevated),
							style.Gap(float32(tok.Spacing4)),
							style.NoShrink(true),
						)
					badge.Children(func() {
						geo.StatusGlyph(tok.Tokens, geo.StatusLocked, geo.WithStatusSize(12), geo.WithStatusLabel("已保护"))
						ui.Text("已保护").Style(
							style.FontSize(float32(tok.TextMeta)),
							style.FontWeight(style.Medium),
							style.TextColor(tok.TextMuted),
							style.SingleLine(true),
						)
					})
					components.Tooltip(badge, "受科学规则保护，当前不可直接修改")
				}
			})
			if control != nil {
				ui.Box().Style(style.Width(style.Fill), style.MinWidth(0)).Children(func() {
					control(true)
				})
			}
		})
	})
}

func (s *Shell) vaultHandleForComponents() *vault.Vault {
	root := strings.TrimSpace(s.VaultPathInput)
	if root == "" {
		return nil
	}
	return &vault.Vault{Root: root}
}

func (s *Shell) resolveInspectorDefs(target *InspectorTarget) (activeDef, latestDef *ir.ComponentDef) {
	if target == nil || strings.TrimSpace(target.DefID) == "" {
		return nil, nil
	}
	reg := registry.DefaultRegistry()
	if v := s.vaultHandleForComponents(); v != nil {
		if saved, err := v.LoadCustomComponent(target.DefID); err == nil && saved != nil {
			latestDef = saved
			_ = reg.RegisterCustom(saved)
		}
	}
	if latestDef == nil {
		if d, ok := reg.Get(target.DefID); ok {
			latestDef = d
		}
	}
	if target.DefVersion > 0 {
		if d, ok := reg.GetVersion(target.DefID, target.DefVersion); ok {
			activeDef = d
		}
	}
	if activeDef == nil {
		activeDef = latestDef
	}
	return activeDef, latestDef
}

func mapIRMutability(m ir.Mutability, isLocked bool) craft.MutabilityKind {
	if isLocked || m == ir.MutabilityScientificLocked {
		return craft.MutabilityScientificLocked
	}
	switch m {
	case ir.MutabilityPresentationEditable:
		return craft.MutabilityPresentationEditable
	case ir.MutabilityStructureEditable:
		return craft.MutabilityStructureEditable
	default:
		return craft.MutabilityParamEditable
	}
}

func formatInspectorVal(v any) string {
	if v == nil {
		return "—"
	}
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) == "" {
			return "—"
		}
		return x
	case bool:
		if x {
			return "已开启"
		}
		return "已关闭"
	case float64:
		return fmt.Sprintf("%g", x)
	case map[string]any:
		if len(x) == 0 {
			return "未配置"
		}
		return fmt.Sprintf("已配置 %d 项", len(x))
	default:
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.Map {
			if rv.IsNil() || rv.Len() == 0 {
				return "未配置"
			}
			return fmt.Sprintf("已配置 %d 项", rv.Len())
		}
		return fmt.Sprintf("%v", x)
	}
}

func hydrateTargetSlotChildren(target *InspectorTarget, def *ir.ComponentDef) {
	if target == nil || target.SlotChildren != nil || def == nil {
		return
	}
	if def.TemplateRoot == "" || len(def.TemplateNodes) == 0 {
		return
	}
	rootNode := def.TemplateNodes[def.TemplateRoot]
	if rootNode == nil || len(rootNode.SlotChildren) == 0 {
		return
	}
	target.SlotChildren = make(map[string][]string, len(rootNode.SlotChildren))
	for slotName, children := range rootNode.SlotChildren {
		if len(children) > 0 {
			target.SlotChildren[slotName] = append([]string(nil), children...)
		}
	}
}

func cloneSlotChildren(src map[string][]string) map[string][]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string][]string, len(src))
	for k, v := range src {
		if len(v) > 0 {
			out[k] = append([]string(nil), v...)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s *Shell) commitSlotStructure(st *InspectorState, target *InspectorTarget, prev map[string][]string, actionLabel string) {
	st.LastError = ""
	if st.Callbacks.OnSetStructure != nil {
		if err := st.Callbacks.OnSetStructure(target.NodeID, cloneSlotChildren(target.SlotChildren)); err != nil {
			target.SlotChildren = prev
			st.LastError = err.Error()
			st.LastStatus = ""
			s.PushToast(kit.Toast{Tone: kit.ToastDanger, Message: fmt.Sprintf("保存插槽结构失败：%v", err)})
			s.Invalidate()
			return
		}
		st.LastStatus = actionLabel + "，已保存"
		s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: st.LastStatus})
		s.Invalidate()
		return
	}
	st.LastStatus = actionLabel
	s.Invalidate()
}

func applySlotChildrenToDef(def *ir.ComponentDef, slotChildren map[string][]string) {
	if def == nil || slotChildren == nil {
		return
	}
	cleaned := make(map[string][]string)
	for slotName, children := range slotChildren {
		if len(children) > 0 {
			cleaned[slotName] = append([]string(nil), children...)
		}
	}
	if len(cleaned) == 0 {
		if def.TemplateRoot != "" && def.TemplateNodes != nil {
			if rootNode := def.TemplateNodes[def.TemplateRoot]; rootNode != nil {
				rootNode.SlotChildren = nil
			}
		}
		return
	}
	rootKey := def.TemplateRoot
	if rootKey == "" {
		rootKey = "root"
		def.TemplateRoot = rootKey
	}
	if def.TemplateNodes == nil {
		def.TemplateNodes = map[string]*ir.ComponentInstance{}
	}
	rootNode := def.TemplateNodes[rootKey]
	if rootNode == nil {
		rootNode = &ir.ComponentInstance{
			ID:     rootKey,
			DefID:  def.ID,
			Origin: def.Origin,
			Title:  def.Title,
		}
		def.TemplateNodes[rootKey] = rootNode
	}
	rootNode.SlotChildren = cleaned
}

func buildCustomDefFromTarget(target *InspectorTarget, baseDef *ir.ComponentDef) *ir.ComponentDef {
	rawID := target.DefID
	if rawID == "" {
		rawID = "custom_block"
	}
	if baseDef != nil && baseDef.Origin == ir.OriginCustom {
		cp := baseDef.Clone()
		if target.Title != "" {
			cp.Title = target.Title
		}
		cp.Origin = ir.OriginCustom
		if len(target.Props) > 0 {
			if cp.Defaults == nil {
				cp.Defaults = make(map[string]any, len(target.Props))
			}
			for k, v := range target.Props {
				cp.Defaults[k] = v
			}
		}
		applySlotChildrenToDef(cp, target.SlotChildren)
		return cp
	}
	sanitized := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, rawID)
	customID := "custom_" + strings.Trim(sanitized, "_-")
	if target.NodeID != "" {
		nodeClean := strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
				return r
			}
			return '_'
		}, target.NodeID)
		if nodeClean != "" {
			customID = "custom_" + strings.Trim(nodeClean, "_")
		}
	}
	if len(customID) > 60 {
		customID = customID[:60]
	}
	if !ir.IsValidID(customID) {
		customID = "custom_component"
	}

	title := strings.TrimSpace(target.Title)
	if title == "" && baseDef != nil {
		title = baseDef.Title
	}
	if title == "" {
		title = customID
	}

	var def *ir.ComponentDef
	if baseDef != nil && baseDef.Origin == ir.OriginBuiltin && baseDef.Tier == ir.TierL3 {
		if forked, err := registry.DefaultRegistry().ForkFromL3(baseDef.ID, customID, title, nil); err == nil {
			def = forked
		}
	}
	if def == nil {
		tier := target.Tier
		if !tier.Valid() {
			tier = ir.TierL3
		}
		def = &ir.ComponentDef{
			ID:      customID,
			Version: 1,
			Origin:  ir.OriginCustom,
			Tier:    tier,
			Title:   title,
		}
		if baseDef != nil {
			def.Category = baseDef.Category
			def.PropsSchema = append([]ir.PropSpec(nil), baseDef.PropsSchema...)
			def.Slots = append([]ir.SlotSpec(nil), baseDef.Slots...)
			def.LockedFields = append([]string(nil), baseDef.LockedFields...)
			def.Constraints = append([]ir.ScientificConstraint(nil), baseDef.Constraints...)
		}
	}
	if len(target.Props) > 0 {
		def.Defaults = make(map[string]any, len(target.Props))
		for k, v := range target.Props {
			def.Defaults[k] = v
		}
	}
	applySlotChildrenToDef(def, target.SlotChildren)
	return def
}

func (s *Shell) inspectorSelectionPrompt(target *InspectorTarget, def *ir.ComponentDef) string {
	title := target.Title
	if title == "" && def != nil {
		title = def.Title
	}
	return fmt.Sprintf("选中组件：%s (node=%s, def=%s@%d, origin=%s)", title, target.NodeID, target.DefID, max(1, target.DefVersion), target.Origin)
}

func (s *Shell) renderDrawerInspector(tok theme.Tokens) {
	st := s.InspectorState()
	if st == nil || st.Target == nil {
		ui.Box().Key("rd-inspector-empty").Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing24), float32(tok.Spacing8)),
			style.Align(style.Center),
			style.Justify(style.Center),
		).Children(func() {
			ui.Text("未选中组件").Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
			)
		})
		return
	}

	target := st.Target
	if st.Section == "" {
		st.Section = "params"
	}
	activeDef, latestDef := s.resolveInspectorDefs(target)
	origin := target.Origin
	if origin == "" && activeDef != nil {
		origin = activeDef.Origin
	}
	tier := target.Tier
	if !tier.Valid() && activeDef != nil {
		tier = activeDef.Tier
	}
	isBuiltinL3 := origin == ir.OriginBuiltin && tier == ir.TierL3

	title := target.Title
	if title == "" && activeDef != nil {
		title = activeDef.Title
	}
	if title == "" {
		title = target.DefID
	}

	inspRoot := ui.Column().Key("rd-inspector-root").Style(
		style.Width(style.Fill),
		style.MinWidth(0),
		style.Gap(float32(tok.Spacing12)),
	)
	inspSize := inspRoot.Size()
	inspRoot.Children(func() {
		// Header summary (calm 90/10 hierarchy; raw IDs tucked under 技术属性 disclosure)
		ui.Column().Key("rd-inspector-head").Style(
			style.Width(style.Fill),
			style.Gap(float32(tok.Spacing4)),
		).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(float32(tok.Spacing8))).Children(func() {
				kit.IconBox(tok, lucide.Layers(), tok.Text)
				ui.Text(title).Style(
					style.FontSize(float32(tok.TextBody)),
					style.FontWeight(style.Semibold),
					style.TextColor(tok.Text),
					style.SingleLine(true),
					style.Ellipsis("…"),
					style.Grow(1),
					style.MinWidth(0),
				).TooltipTruncated()
				techToggle := ui.ButtonBase().Key("rd-inspector-tech-toggle").Style(
					style.Padding(0, float32(tok.Spacing4)),
					style.Radius(float32(tok.ControlRadius)),
					style.Hover(style.Background(tok.GhostHover)),
					style.NoShrink(true),
				).Label("技术属性")
				techToggle.Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Text("技术属性").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true))
						chev := lucide.ChevronRight()
						if st.ShowTechMeta {
							chev = lucide.ChevronDown()
						}
						ui.Icon(chev).Style(style.Width(float32(tok.IconSm)), style.Height(float32(tok.IconSm)), style.TextColor(tok.TextMuted))
					})
				})
				techToggle.OnClick(func() {
					st.ShowTechMeta = !st.ShowTechMeta
					s.Invalidate()
				})
			})
			if st.ShowTechMeta {
				meta := fmt.Sprintf("%s · %s · v%d · %s", target.DefID, string(tier), max(1, target.DefVersion), string(origin))
				ui.Text(meta).Key("rd-inspector-tech-meta").Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
					style.Padding(0, 0, 0, float32(tok.Spacing32)),
					style.SingleLine(true),
					style.Ellipsis("…"),
				).TooltipTruncated()
			}
		})

		// Snapshot-by-default Version Upgrade Banner (only when stored custom def is strictly newer)
		if latestDef != nil && latestDef.Origin == ir.OriginCustom && target.DefVersion > 0 && target.DefVersion < latestDef.Version {
			banner := ui.Row().Key("rd-inspector-upgrade-banner").Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.InfoBg),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
			)
			banner.Children(func() {
				kit.IconBox(tok, lucide.CircleArrowUp(), tok.InfoText)
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(fmt.Sprintf("新版 v%d · 当前 v%d", latestDef.Version, target.DefVersion)).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.FontWeight(style.Medium),
						style.TextColor(tok.InfoText),
						style.FontFeatures("tnum"),
					)
				})
				components.Button("升级到新版", components.ButtonSecondary).Key("rd-inspector-upgrade-btn").OnClick(func() {
					if st.Callbacks.OnUpgradeVersion != nil {
						st.Callbacks.OnUpgradeVersion(target.NodeID, latestDef.Version)
					}
					target.DefVersion = latestDef.Version
					st.propSynced = nil
					s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已升级至 v%d", latestDef.Version)})
					s.Invalidate()
				})
			})
		}

		if st.LastError != "" {
			ui.Row().Key("rd-inspector-err").Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.DangerBg),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				geo.StatusGlyph(tok.Tokens, geo.StatusBlocked, geo.WithStatusSize(13), geo.WithStatusColor(tok.DangerText), geo.WithStatusLabel("错误"))
				ui.Text(st.LastError).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.DangerText),
					style.Grow(1),
					style.MinWidth(0),
				)
			})
		} else if st.LastStatus != "" {
			ui.Row().Key("rd-inspector-status").Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Elevated),
				style.Align(style.Center),
				style.Gap(float32(tok.Spacing8)),
			).Children(func() {
				geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithStatusSize(13), geo.WithSignalDone(), geo.WithStatusLabel("已保存"))
				ui.Text(st.LastStatus).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.SingleLine(true),
					style.Ellipsis("…"),
				).TooltipTruncated()
			})
		}

		// All 5 user-requested actions via Wave A craft.InspectorActionStrip
		actions := []craft.InspectorAction{
			{
				Key:   "insp-act-params",
				Label: "编辑参数",
				Icon:  lucide.SlidersHorizontal(),
				Tone:  craft.InspectorActionTonal,
				OnClick: func() {
					st.Section = "params"
					st.LastError = ""
					s.Invalidate()
				},
			},
			{
				Key:   "insp-act-layout",
				Label: "编辑布局",
				Icon:  lucide.LayoutGrid(),
				Tone:  craft.InspectorActionTonal,
				OnClick: func() {
					st.Section = "layout"
					st.LastError = ""
					s.Invalidate()
				},
			},
			{
				Key:   "insp-act-structure",
				Label: "编辑内部结构",
				Icon:  lucide.Layers(),
				Tone:  craft.InspectorActionTonal,
				OnClick: func() {
					st.Section = "structure"
					st.LastError = ""
					s.Invalidate()
				},
			},
			{
				Key:     "insp-act-ai",
				Label:   "让 AI 修改",
				Icon:    lucide.Sparkles(),
				Tone:    craft.InspectorActionCobalt,
				Primary: true,
				OnClick: func() {
					prompt := s.inspectorSelectionPrompt(target, activeDef)
					if st.Callbacks.OnAskAI != nil {
						st.Callbacks.OnAskAI(prompt)
					} else {
						s.BindNousSelection(prompt, true)
					}
				},
			},
			{
				Key:   "insp-act-save-custom",
				Label: "保存为我的组件",
				Icon:  lucide.BookmarkPlus(),
				Tone:  craft.InspectorActionGhost,
				OnClick: func() {
					s.handleInspectorSaveCustom(st, target, activeDef)
				},
			},
		}
		craft.InspectorActionStrip(tok.Tokens, actions)

		switch st.Section {
		case "layout":
			s.renderInspectorLayoutSection(tok, inspSize, st, target)
		case "structure":
			s.renderInspectorStructureSection(tok, inspSize, st, target, activeDef, isBuiltinL3)
		default:
			s.renderInspectorParamsSection(tok, inspSize, st, target, activeDef)
		}
	})
}

func (s *Shell) handleInspectorSaveCustom(st *InspectorState, target *InspectorTarget, baseDef *ir.ComponentDef) {
	def := buildCustomDefFromTarget(target, baseDef)
	saved := def
	if v := s.vaultHandleForComponents(); v != nil {
		if err := v.SaveCustomComponent(def); err != nil {
			st.LastError = err.Error()
			s.Invalidate()
			return
		}
		if loaded, err := v.LoadCustomComponent(def.ID); err == nil && loaded != nil {
			saved = loaded
		}
	}
	if err := registry.DefaultRegistry().RegisterCustom(saved); err != nil {
		st.LastError = err.Error()
		s.Invalidate()
		return
	}
	target.DefID = saved.ID
	target.DefVersion = saved.Version
	target.Origin = ir.OriginCustom
	st.LastError = ""
	s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已保存「%s」至我的组件 (v%d)", saved.Title, saved.Version)})
	if st.Callbacks.OnSaveCustom != nil {
		st.Callbacks.OnSaveCustom(saved)
	}
	s.Invalidate()
}

func isInternalAsterDocProp(name string) bool {
	switch strings.TrimSpace(name) {
	case "kind", "id", "schema":
		return true
	default:
		return false
	}
}

func formatInspectorInputVal(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	default:
		return fmt.Sprintf("%v", x)
	}
}

func classifyEditablePrimitive(v any) (string, bool) {
	switch v.(type) {
	case bool:
		return ir.PropBool, true
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return ir.PropNumber, true
	case string:
		return ir.PropString, true
	default:
		return "", false
	}
}

func parseInspectorNumber(raw string, minVal, maxVal *float64) (any, error) {
	tr := strings.TrimSpace(raw)
	if tr == "" {
		return nil, fmt.Errorf("不能为空")
	}
	f, err := strconv.ParseFloat(tr, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, fmt.Errorf("需要有效数字")
	}
	if minVal != nil && f < *minVal {
		return nil, fmt.Errorf("不能小于 %g", *minVal)
	}
	if maxVal != nil && f > *maxVal {
		return nil, fmt.Errorf("不能大于 %g", *maxVal)
	}
	if !strings.ContainsAny(tr, ".eE") {
		if iv, iErr := strconv.ParseInt(tr, 10, 64); iErr == nil {
			return int(iv), nil
		}
	}
	return f, nil
}

func (s *Shell) inspectorPropSignal(st *InspectorState, nodeID, propName, committed string) (*ui.Signal[string], string) {
	sigKey := fmt.Sprintf("insp-prop-%s-%s", nodeID, propName)
	sig := s.signalPool().String(sigKey, nil)
	if st.propSynced == nil {
		st.propSynced = map[string]string{}
	}
	if prev, ok := st.propSynced[sigKey]; !ok || prev != committed {
		sig.Set(committed)
		st.propSynced[sigKey] = committed
	}
	return sig, sigKey
}

func (s *Shell) renderEditableBoolControl(st *InspectorState, target *InspectorTarget, propName string, val any) {
	cur, _ := val.(bool)
	components.Button(formatInspectorVal(cur), components.ButtonGhost).Key("insp-bool-" + propName).OnClick(func() {
		next := !cur
		if target.Props == nil {
			target.Props = map[string]any{}
		}
		target.Props[propName] = next
		st.LastError = ""
		if st.Callbacks.OnSetProp != nil {
			st.Callbacks.OnSetProp(target.NodeID, propName, next)
		}
		s.Invalidate()
	})
}

func (s *Shell) renderEditableNumberControl(tok theme.Tokens, st *InspectorState, target *InspectorTarget, propName, label, unit string, minVal, maxVal *float64, val any, stacked bool) {
	committed := formatInspectorInputVal(val)
	sig, sigKey := s.inspectorPropSignal(st, target.NodeID, propName, committed)
	commit := func() {
		parsed, err := parseInspectorNumber(sig.Peek(), minVal, maxVal)
		if err != nil {
			st.LastError = fmt.Sprintf("参数「%s」%s", label, err.Error())
			s.Invalidate()
			return
		}
		if target.Props == nil {
			target.Props = map[string]any{}
		}
		target.Props[propName] = parsed
		normText := formatInspectorInputVal(parsed)
		if st.propSynced == nil {
			st.propSynced = map[string]string{}
		}
		st.propSynced[sigKey] = normText
		sig.Set(normText)
		st.LastError = ""
		if st.Callbacks.OnSetProp != nil {
			st.Callbacks.OnSetProp(target.NodeID, propName, parsed)
		}
		s.Invalidate()
	}
	placeholder := unit
	if placeholder == "" {
		placeholder = "数值"
	}
	rowStyle := []style.Attr{style.Align(style.Center), style.Gap(float32(tok.Spacing4))}
	if stacked {
		rowStyle = append(rowStyle, style.Width(style.Fill), style.MinWidth(0))
	}
	ui.Row().Style(rowStyle...).Children(func() {
		tb := components.TextBox(sig, components.TextBoxOptions{
			Placeholder: placeholder,
			Label:       label,
		})
		tb.Keyboard(ui.KeyboardDecimal)
		tb.OnSubmit(commit)
		tb.OnFocus(func(focused bool) {
			if !focused && (st.propSynced == nil || sig.Peek() != st.propSynced[sigKey]) {
				commit()
			}
		})
		if stacked {
			tb.Key("insp-input-" + propName).Style(
				style.Grow(1),
				style.MinWidth(0),
				style.FontFeatures("tnum"),
			)
		} else {
			tb.Key("insp-input-" + propName).Style(
				style.Width(float32(tok.Spacing48)*2),
				style.FontFeatures("tnum"),
			)
		}
		components.IconButton(lucide.Check(), "应用 "+label, components.ButtonSecondary).
			Key("insp-apply-" + propName).
			OnClick(commit)
	})
}

func (s *Shell) renderEditableStringControl(tok theme.Tokens, st *InspectorState, target *InspectorTarget, propName, label string, val any, stacked bool) {
	committed := formatInspectorInputVal(val)
	sig, sigKey := s.inspectorPropSignal(st, target.NodeID, propName, committed)
	commit := func() {
		next := sig.Peek()
		if target.Props == nil {
			target.Props = map[string]any{}
		}
		target.Props[propName] = next
		if propName == "title" && strings.TrimSpace(next) != "" {
			target.Title = strings.TrimSpace(next)
		}
		if st.propSynced == nil {
			st.propSynced = map[string]string{}
		}
		st.propSynced[sigKey] = next
		st.LastError = ""
		if st.Callbacks.OnSetProp != nil {
			st.Callbacks.OnSetProp(target.NodeID, propName, next)
		}
		s.Invalidate()
	}
	rowStyle := []style.Attr{style.Align(style.Center), style.Gap(float32(tok.Spacing4))}
	if stacked {
		rowStyle = append(rowStyle, style.Width(style.Fill), style.MinWidth(0))
	}
	ui.Row().Style(rowStyle...).Children(func() {
		tb := components.TextBox(sig, components.TextBoxOptions{
			Placeholder: label,
			Label:       label,
		})
		tb.OnSubmit(commit)
		tb.OnFocus(func(focused bool) {
			if !focused && (st.propSynced == nil || sig.Peek() != st.propSynced[sigKey]) {
				commit()
			}
		})
		if stacked {
			tb.Key("insp-input-" + propName).Style(
				style.Grow(1),
				style.MinWidth(0),
			)
		} else {
			tb.Key("insp-input-" + propName).Style(
				style.Width(float32(tok.Spacing24)*5),
			)
		}
		components.IconButton(lucide.Check(), "应用 "+label, components.ButtonSecondary).
			Key("insp-apply-" + propName).
			OnClick(commit)
	})
}

func (s *Shell) renderInspectorParamsSection(tok theme.Tokens, inspSize ui.Reader[ui.Size], st *InspectorState, target *InspectorTarget, def *ir.ComponentDef) {
	lockedSet := map[string]bool{}
	if def != nil {
		for _, f := range def.LockedFields {
			lockedSet[f] = true
		}
	}

	craft.InspectorSection(tok.Tokens, "rd-insp-params", "参数属性", "", func() {
		if def != nil && len(def.PropsSchema) > 0 {
			rendered := 0
			for _, ps := range def.PropsSchema {
				ps := ps
				if isInternalAsterDocProp(ps.Name) {
					continue
				}
				rendered++
				val, has := target.Props[ps.Name]
				if !has {
					val = ps.Default
				}
				lbl := inspectorPropLabel(ps.Name, ps.Label)
				sub, tip := inspectorPropSubtitleAndTip(ps)
				mut := mapIRMutability(ps.Mutability, lockedSet[ps.Name])
				renderInspectorField(tok, inspSize, "insp-prop-"+ps.Name, lbl, sub, tip, mut, func(stacked bool) {
					if mut.IsLocked() {
						ui.Text(formatInspectorVal(val)).Style(
							style.FontSize(float32(tok.TextData)),
							style.TextColor(tok.TextMuted),
							style.FontFeatures("tnum"),
						).TooltipTruncated()
						return
					}
					switch ps.Type {
					case ir.PropBool:
						s.renderEditableBoolControl(st, target, ps.Name, val)
					case ir.PropEnum:
						if len(ps.Enum) > 0 {
							cur := formatInspectorVal(val)
							if cur == "—" {
								cur = ps.Enum[0]
							}
							sig, sigKey := s.inspectorPropSignal(st, target.NodeID, ps.Name, cur)
							ui.Watch(sig.Get, func(nextVal, prevVal string) {
								if nextVal == "" || nextVal == prevVal {
									return
								}
								if prevSynced, ok := st.propSynced[sigKey]; ok && prevSynced == nextVal {
									return
								}
								if target.Props == nil {
									target.Props = map[string]any{}
								}
								target.Props[ps.Name] = nextVal
								st.propSynced[sigKey] = nextVal
								st.LastError = ""
								if st.Callbacks.OnSetProp != nil {
									st.Callbacks.OnSetProp(target.NodeID, ps.Name, nextVal)
								}
								s.Invalidate()
							})
							sel := components.SelectString(sig, ps.Enum, lbl).Key("insp-enum-" + ps.Name)
							if stacked {
								sel.Style(style.Width(style.Fill))
							}
							return
						}
						s.renderEditableStringControl(tok, st, target, ps.Name, lbl, val, stacked)
					case ir.PropNumber:
						s.renderEditableNumberControl(tok, st, target, ps.Name, lbl, ps.Unit, ps.Min, ps.Max, val, stacked)
					case ir.PropString:
						s.renderEditableStringControl(tok, st, target, ps.Name, lbl, val, stacked)
					default:
						if ptype, ok := classifyEditablePrimitive(val); ok && ps.Type == "" {
							switch ptype {
							case ir.PropBool:
								s.renderEditableBoolControl(st, target, ps.Name, val)
							case ir.PropNumber:
								s.renderEditableNumberControl(tok, st, target, ps.Name, lbl, ps.Unit, ps.Min, ps.Max, val, stacked)
							case ir.PropString:
								s.renderEditableStringControl(tok, st, target, ps.Name, lbl, val, stacked)
							}
							return
						}
						ui.Text(formatInspectorVal(val)).Style(
							style.FontSize(float32(tok.TextData)),
							style.TextColor(tok.Text),
							style.FontFeatures("tnum"),
						).TooltipTruncated()
					}
				})
			}
			if rendered == 0 {
				craft.InspectorFieldRow(tok.Tokens, "insp-prop-empty", "暂无可配置参数", "该组件未声明额外参数", craft.MutabilityParamEditable, nil)
			}
			return
		}

		keys := make([]string, 0, len(target.Props))
		for k, val := range target.Props {
			if isInternalAsterDocProp(k) {
				continue
			}
			if _, ok := classifyEditablePrimitive(val); !ok {
				continue
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if len(keys) == 0 {
			craft.InspectorFieldRow(tok.Tokens, "insp-prop-empty", "暂无可配置参数", "该组件未声明额外参数", craft.MutabilityParamEditable, nil)
			return
		}
		for _, k := range keys {
			k := k
			val := target.Props[k]
			ptype, _ := classifyEditablePrimitive(val)
			lbl := inspectorPropLabel(k, "")
			mut := mapIRMutability(ir.MutabilityParamEditable, lockedSet[k])
			renderInspectorField(tok, inspSize, "insp-prop-"+k, lbl, "", "", mut, func(stacked bool) {
				if mut.IsLocked() {
					ui.Text(formatInspectorVal(val)).Style(
						style.FontSize(float32(tok.TextData)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
					).TooltipTruncated()
					return
				}
				switch ptype {
				case ir.PropBool:
					s.renderEditableBoolControl(st, target, k, val)
				case ir.PropNumber:
					s.renderEditableNumberControl(tok, st, target, k, lbl, "", nil, nil, val, stacked)
				case ir.PropString:
					s.renderEditableStringControl(tok, st, target, k, lbl, val, stacked)
				}
			})
		}
	})
}

func (s *Shell) renderInspectorLayoutSection(tok theme.Tokens, inspSize ui.Reader[ui.Size], st *InspectorState, target *InspectorTarget) {
	curDensity := string(ir.NormalizeDensity(target.Density))
	if curDensity == "" {
		curDensity = string(ir.DensityBody)
	}
	curWidth := target.WidthMode
	if curWidth == "" {
		curWidth = "auto"
	}

	craft.InspectorSection(tok.Tokens, "rd-insp-layout", "布局与密度", "表现层", func() {
		renderInspectorField(tok, inspSize, "insp-layout-density", "显示密度", "", "micro / compact / body / operate", craft.MutabilityPresentationEditable, func(_ bool) {
			ui.Row().Style(style.Gap(float32(tok.Spacing4)), style.Wrap(true)).Children(func() {
				for _, opt := range []struct {
					val, lbl string
				}{
					{string(ir.DensityMicro), "micro"},
					{string(ir.DensityCompact), "compact"},
					{string(ir.DensityBody), "body"},
					{string(ir.DensityOperate), "operate"},
				} {
					opt := opt
					kind := components.ButtonGhost
					if curDensity == opt.val {
						kind = components.ButtonSecondary
					}
					components.Button(opt.lbl, kind).Key("insp-density-" + opt.val).OnClick(func() {
						target.Density = opt.val
						if st.Callbacks.OnSetLayout != nil {
							st.Callbacks.OnSetLayout(target.NodeID, opt.val, curWidth)
						}
						s.Invalidate()
					})
				}
			})
		})

		renderInspectorField(tok, inspSize, "insp-layout-width", "宽度模式", "自适应或独占整行", "", craft.MutabilityPresentationEditable, func(_ bool) {
			ui.Row().Style(style.Gap(float32(tok.Spacing4))).Children(func() {
				for _, opt := range []struct {
					val, lbl string
				}{
					{"auto", "自动"},
					{"full", "整行"},
				} {
					opt := opt
					kind := components.ButtonGhost
					if curWidth == opt.val {
						kind = components.ButtonSecondary
					}
					components.Button(opt.lbl, kind).Key("insp-width-" + opt.val).OnClick(func() {
						target.WidthMode = opt.val
						if st.Callbacks.OnSetLayout != nil {
							st.Callbacks.OnSetLayout(target.NodeID, curDensity, opt.val)
						}
						s.Invalidate()
					})
				}
			})
		})
	})
}

type slotChildCandidate struct {
	ID    string
	Title string
	Tier  ir.Tier
}

func tierSortRank(t ir.Tier) int {
	switch t {
	case ir.TierL1:
		return 1
	case ir.TierL2:
		return 2
	default:
		return 3
	}
}

func allowedSlotCandidates(spec ir.SlotSpec, excludeDefID string) []slotChildCandidate {
	reg := registry.DefaultRegistry()
	if len(spec.AllowedTypes) > 0 {
		out := make([]slotChildCandidate, 0, len(spec.AllowedTypes))
		seen := map[string]bool{}
		for _, raw := range spec.AllowedTypes {
			id := strings.TrimSpace(raw)
			if id == "" || id == excludeDefID || seen[id] {
				continue
			}
			seen[id] = true
			cand := slotChildCandidate{ID: id, Title: id, Tier: ir.TierL1}
			if d, ok := reg.Get(id); ok && d != nil {
				if strings.TrimSpace(d.Title) != "" {
					cand.Title = d.Title
				}
				cand.Tier = d.Tier
			}
			out = append(out, cand)
		}
		return out
	}

	allowedTiers := map[ir.Tier]bool{}
	for _, t := range spec.AllowedTiers {
		allowedTiers[t] = true
	}
	if len(allowedTiers) == 0 {
		allowedTiers[ir.TierL1] = true
		allowedTiers[ir.TierL2] = true
	}

	var out []slotChildCandidate
	for _, d := range reg.List() {
		if d == nil || d.ID == excludeDefID || !allowedTiers[d.Tier] {
			continue
		}
		title := strings.TrimSpace(d.Title)
		if title == "" {
			title = d.ID
		}
		out = append(out, slotChildCandidate{ID: d.ID, Title: title, Tier: d.Tier})
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := tierSortRank(out[i].Tier), tierSortRank(out[j].Tier)
		if ri != rj {
			return ri < rj
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func (s *Shell) renderInspectorStructureSection(tok theme.Tokens, inspSize ui.Reader[ui.Size], st *InspectorState, target *InspectorTarget, def *ir.ComponentDef, isBuiltinL3 bool) {
	if isBuiltinL3 {
		craft.InspectorSection(tok.Tokens, "rd-insp-structure-locked", "内部结构", "L3 内置模块", func() {
			craft.InspectorFieldRow(
				tok.Tokens,
				"insp-l3-guard",
				"内置科学契约",
				"禁止静默拆解 L3 模块，需先派生为自定义组合组件后编辑插槽。",
				craft.MutabilityScientificLocked,
				nil,
			)
			ui.Row().Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing12)),
				style.Justify(style.End),
			).Children(func() {
				components.Button("派生为自定义组合组件", components.ButtonSecondary).Key("insp-fork-l3-btn").OnClick(func() {
					forkID := "custom_" + target.DefID + "_fork"
					if target.NodeID != "" {
						clean := strings.Map(func(r rune) rune {
							if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
								return r
							}
							return '_'
						}, target.NodeID)
						if clean != "" {
							forkID = "custom_" + strings.Trim(clean, "_") + "_fork"
						}
					}
					if len(forkID) > 60 {
						forkID = forkID[:60]
					}
					forkTitle := target.Title
					if forkTitle == "" && def != nil {
						forkTitle = def.Title
					}
					forkTitle += "（派生）"
					fork, err := registry.DefaultRegistry().ForkFromL3(target.DefID, forkID, forkTitle, nil)
					if err != nil {
						st.LastError = err.Error()
						s.Invalidate()
						return
					}
					if len(target.Props) > 0 {
						fork.Defaults = make(map[string]any, len(target.Props))
						for k, v := range target.Props {
							fork.Defaults[k] = v
						}
					}
					applySlotChildrenToDef(fork, target.SlotChildren)
					if v := s.vaultHandleForComponents(); v != nil {
						if err := v.SaveCustomComponent(fork); err != nil {
							st.LastError = err.Error()
							s.Invalidate()
							return
						}
						if loaded, err := v.LoadCustomComponent(fork.ID); err == nil && loaded != nil {
							fork = loaded
						}
					}
					if err := registry.DefaultRegistry().RegisterCustom(fork); err != nil {
						st.LastError = err.Error()
						s.Invalidate()
						return
					}
					target.DefID = fork.ID
					target.DefVersion = fork.Version
					target.Origin = ir.OriginCustom
					st.LastError = ""
					s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已派生自定义组件：%s", fork.Title)})
					if st.Callbacks.OnForkCustom != nil {
						st.Callbacks.OnForkCustom(fork)
					}
					s.Invalidate()
				})
			})
		})
		return
	}

	hydrateTargetSlotChildren(target, def)

	craft.InspectorSection(tok.Tokens, "rd-insp-structure-slots", "内部插槽结构", "", func() {
		if len(target.SlotChildren) == 0 && (def == nil || len(def.Slots) == 0) {
			craft.InspectorFieldRow(tok.Tokens, "insp-slot-empty", "暂无声明插槽", "可让 AI 协助添加或调整子组件", craft.MutabilityStructureEditable, nil)
			return
		}
		slotMap := map[string]ir.SlotSpec{}
		var slotNames []string
		if def != nil {
			for _, sl := range def.Slots {
				if _, exists := slotMap[sl.Name]; !exists {
					slotMap[sl.Name] = sl
					slotNames = append(slotNames, sl.Name)
				}
			}
		}
		for name := range target.SlotChildren {
			if _, exists := slotMap[name]; !exists {
				slotMap[name] = ir.SlotSpec{Name: name, Label: name}
				slotNames = append(slotNames, name)
			}
		}
		sort.Strings(slotNames)

		for _, name := range slotNames {
			name := name
			spec := slotMap[name]
			children := target.SlotChildren[name]
			slotLabel := strings.TrimSpace(spec.Label)
			if slotLabel == "" {
				slotLabel = name
			}
			sub := "空插槽"
			if len(children) > 0 {
				if spec.MaxChildren > 0 {
					sub = fmt.Sprintf("%d / %d 项", len(children), spec.MaxChildren)
				} else {
					sub = fmt.Sprintf("%d 项", len(children))
				}
			} else if spec.MaxChildren > 0 {
				sub = fmt.Sprintf("0 / %d 项", spec.MaxChildren)
			}
			canAdd := spec.MaxChildren <= 0 || len(children) < spec.MaxChildren

			renderInspectorField(tok, inspSize, "insp-slot-"+name, slotLabel, sub, "", craft.MutabilityStructureEditable, func(_ bool) {
				if canAdd {
					addTone := components.ButtonSecondary
					if st.openAddSlot == name {
						addTone = components.ButtonGhost
					}
					components.Button("+ 添加子项", addTone).Key("insp-slot-add-" + name).OnClick(func() {
						if st.openAddSlot == name {
							st.openAddSlot = ""
						} else {
							st.openAddSlot = name
						}
						s.Invalidate()
					})
				} else {
					ui.Textf("%d/%d", len(children), spec.MaxChildren).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
					)
				}
			})

			if st.openAddSlot == name && canAdd {
				cands := allowedSlotCandidates(spec, target.DefID)
				ui.Row().Key("insp-slot-picker-" + name).Style(
					style.Width(style.Fill),
					style.MinWidth(0),
					style.Wrap(true),
					style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					style.Gap(float32(tok.Spacing4)),
					style.Background(tok.Elevated),
					style.BorderWidth(0, 0, 1, 0),
					style.BorderColor(tok.HairlineDivider),
				).Children(func() {
					if len(cands) == 0 {
						ui.Text("暂无可用子组件").Style(
							style.FontSize(float32(tok.TextMeta)),
							style.TextColor(tok.TextMuted),
						)
						return
					}
					for _, cand := range cands {
						cand := cand
						lbl := cand.Title
						if lbl != cand.ID {
							lbl = fmt.Sprintf("%s (%s)", cand.Title, cand.ID)
						}
						components.Button(lbl, components.ButtonGhost).Key("insp-slot-pick-" + name + "-" + cand.ID).OnClick(func() {
							prev := cloneSlotChildren(target.SlotChildren)
							if target.SlotChildren == nil {
								target.SlotChildren = map[string][]string{}
							}
							target.SlotChildren[name] = append(target.SlotChildren[name], cand.ID)
							st.openAddSlot = ""
							s.commitSlotStructure(st, target, prev, fmt.Sprintf("已添加子项「%s」", cand.Title))
						})
					}
				})
			}

			for idx, childID := range children {
				idx := idx
				childID := childID
				childTitle := childID
				if cd, ok := registry.DefaultRegistry().Get(childID); ok && cd != nil && strings.TrimSpace(cd.Title) != "" && cd.Title != childID {
					childTitle = fmt.Sprintf("%s · %s", cd.Title, childID)
				}
				ui.Row().Key(fmt.Sprintf("insp-slot-%s-child-%d", name, idx)).Style(
					style.Width(style.Fill),
					style.MinWidth(0),
					style.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					style.Align(style.Center),
					style.Gap(float32(tok.Spacing8)),
					style.BorderWidth(0, 0, 1, 0),
					style.BorderColor(tok.HairlineDivider),
				).Children(func() {
					ui.Textf("%d.", idx+1).Style(
						style.FontSize(float32(tok.TextMeta)),
						style.TextColor(tok.TextMuted),
						style.FontFeatures("tnum"),
						style.NoShrink(true),
					)
					ui.Text(childTitle).Style(
						style.Grow(1),
						style.MinWidth(0),
						style.FontSize(float32(tok.TextData)),
						style.TextColor(tok.Text),
						style.SingleLine(true),
						style.Ellipsis("…"),
					)
					ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(float32(tok.Spacing4))).Children(func() {
						components.IconButton(lucide.ArrowUp(), fmt.Sprintf("上移 %s", childID), components.ButtonGhost).
							Key(fmt.Sprintf("insp-slot-%s-up-%d", name, idx)).
							Disabled(idx == 0).
							OnClick(func() {
								list := target.SlotChildren[name]
								if idx > 0 && idx < len(list) {
									prev := cloneSlotChildren(target.SlotChildren)
									next := append([]string(nil), list...)
									next[idx-1], next[idx] = next[idx], next[idx-1]
									target.SlotChildren[name] = next
									s.commitSlotStructure(st, target, prev, fmt.Sprintf("已上移「%s」", childID))
								}
							})
						components.IconButton(lucide.ArrowDown(), fmt.Sprintf("下移 %s", childID), components.ButtonGhost).
							Key(fmt.Sprintf("insp-slot-%s-down-%d", name, idx)).
							Disabled(idx == len(children)-1).
							OnClick(func() {
								list := target.SlotChildren[name]
								if idx >= 0 && idx+1 < len(list) {
									prev := cloneSlotChildren(target.SlotChildren)
									next := append([]string(nil), list...)
									next[idx], next[idx+1] = next[idx+1], next[idx]
									target.SlotChildren[name] = next
									s.commitSlotStructure(st, target, prev, fmt.Sprintf("已下移「%s」", childID))
								}
							})
						components.IconButton(lucide.X(), fmt.Sprintf("移除 %s", childID), components.ButtonGhost).
							Key(fmt.Sprintf("insp-slot-%s-rm-%d", name, idx)).
							OnClick(func() {
								list := target.SlotChildren[name]
								if idx >= 0 && idx < len(list) {
									prev := cloneSlotChildren(target.SlotChildren)
									next := append([]string(nil), list[:idx]...)
									next = append(next, list[idx+1:]...)
									if len(next) == 0 {
										delete(target.SlotChildren, name)
									} else {
										target.SlotChildren[name] = next
									}
									s.commitSlotStructure(st, target, prev, fmt.Sprintf("已移除「%s」", childID))
								}
							})
					})
				})
			}
		}
	})
}
