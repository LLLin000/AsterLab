package shell

import (
	"fmt"
	"sort"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/craft"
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
	OnForkCustom     func(forkDef *ir.ComponentDef)
	OnSaveCustom     func(def *ir.ComponentDef)
	OnUpgradeVersion func(nodeID string, targetVersion int)
	OnAskAI          func(selectionPrompt string)
}

// InspectorState holds the active Inspector target, selected editing section, and callbacks.
type InspectorState struct {
	Target    *InspectorTarget
	Section   string // "params" | "layout" | "structure"
	Callbacks InspectorCallbacks
	LastError string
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
	if len(callbacks) > 0 {
		st.Callbacks = callbacks[0]
	}
	s.SetInspectorState(st)
	s.RightOpen = true
	s.RightTab = RightTabInspector
	s.Invalidate()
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
	default:
		return fmt.Sprintf("%v", x)
	}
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
		empty := ui.Column().Key("rd-inspector-empty").Style(
			style.Width(style.Fill),
			style.Padding(float32(tok.Spacing16)),
			style.Radius(float32(tok.PanelRadius)),
			style.Background(tok.Surface),
			style.Align(style.Center),
			style.Gap(float32(tok.Spacing8)),
		)
		empty.Children(func() {
			kit.IconBox(tok, lucide.SlidersHorizontal(), tok.TextMuted)
			ui.Text("未选中组件").Style(
				style.FontSize(float32(tok.TextData)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
			)
			ui.Text("在文档中点击任意组件的「检视组件」即可调整参数、布局或结构。").Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.TextAlign(style.Center),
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

	// Header summary (calm 90/10 Porcelain/Obsidian hierarchy)
	ui.Row().Key("rd-inspector-head").Style(
		style.Width(style.Fill),
		style.Align(style.Center),
		style.Gap(float32(tok.Spacing8)),
	).Children(func() {
		kit.IconBox(tok, lucide.Layers(), tok.Text)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(float32(tok.Spacing4))).Children(func() {
			ui.Text(title).Style(
				style.FontSize(float32(tok.TextBody)),
				style.FontWeight(style.Semibold),
				style.TextColor(tok.Text),
				style.SingleLine(true),
				style.Ellipsis("…"),
			)
			meta := fmt.Sprintf("%s · %s · v%d", target.DefID, string(tier), max(1, target.DefVersion))
			ui.Text(meta).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.TextMuted),
				style.FontFeatures("tnum"),
				style.SingleLine(true),
			)
		})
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
			ui.Text(st.LastError).Style(
				style.FontSize(float32(tok.TextMeta)),
				style.TextColor(tok.DangerText),
			)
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
				s.BindNousSelection(prompt, true)
				if st.Callbacks.OnAskAI != nil {
					st.Callbacks.OnAskAI(prompt)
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
		s.renderInspectorLayoutSection(tok, st, target)
	case "structure":
		s.renderInspectorStructureSection(tok, st, target, activeDef, isBuiltinL3)
	default:
		s.renderInspectorParamsSection(tok, st, target, activeDef)
	}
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
	st.LastError = ""
	if st.Callbacks.OnSaveCustom != nil {
		st.Callbacks.OnSaveCustom(saved)
	}
	s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已保存「%s」至我的组件 (v%d)", saved.Title, saved.Version)})
	s.Invalidate()
}

func (s *Shell) renderInspectorParamsSection(tok theme.Tokens, st *InspectorState, target *InspectorTarget, def *ir.ComponentDef) {
	lockedSet := map[string]bool{}
	if def != nil {
		for _, f := range def.LockedFields {
			lockedSet[f] = true
		}
	}

	craft.InspectorSection(tok.Tokens, "rd-insp-params", "参数属性", fmt.Sprintf("%s", target.DefID), func() {
		if def != nil && len(def.PropsSchema) > 0 {
			for _, ps := range def.PropsSchema {
				ps := ps
				val, has := target.Props[ps.Name]
				if !has {
					val = ps.Default
				}
				lbl := ps.Label
				if lbl == "" {
					lbl = ps.Name
				}
				sub := ps.Description
				if ps.Unit != "" && sub == "" {
					sub = "单位：" + ps.Unit
				}
				mut := mapIRMutability(ps.Mutability, lockedSet[ps.Name])
				craft.InspectorFieldRow(tok.Tokens, "insp-prop-"+ps.Name, lbl, sub, mut, func() {
					if mut.IsLocked() {
						ui.Text(formatInspectorVal(val)).Style(
							style.FontSize(float32(tok.TextData)),
							style.TextColor(tok.TextMuted),
							style.FontFeatures("tnum"),
						)
						return
					}
					if ps.Type == ir.PropBool {
						cur, _ := val.(bool)
						components.Button(formatInspectorVal(cur), components.ButtonGhost).OnClick(func() {
							next := !cur
							if target.Props == nil {
								target.Props = map[string]any{}
							}
							target.Props[ps.Name] = next
							if st.Callbacks.OnSetProp != nil {
								st.Callbacks.OnSetProp(target.NodeID, ps.Name, next)
							}
							s.Invalidate()
						})
						return
					}
					if ps.Type == ir.PropEnum && len(ps.Enum) > 0 {
						cur := formatInspectorVal(val)
						ui.Row().Style(style.Gap(float32(tok.Spacing4)), style.Wrap(true)).Children(func() {
							for _, opt := range ps.Enum {
								opt := opt
								kind := components.ButtonGhost
								if opt == cur {
									kind = components.ButtonSecondary
								}
								components.Button(opt, kind).OnClick(func() {
									if target.Props == nil {
										target.Props = map[string]any{}
									}
									target.Props[ps.Name] = opt
									if st.Callbacks.OnSetProp != nil {
										st.Callbacks.OnSetProp(target.NodeID, ps.Name, opt)
									}
									s.Invalidate()
								})
							}
						})
						return
					}
					ui.Text(formatInspectorVal(val)).Style(
						style.FontSize(float32(tok.TextData)),
						style.TextColor(tok.Text),
						style.FontFeatures("tnum"),
					)
				})
			}
			return
		}

		keys := make([]string, 0, len(target.Props))
		for k := range target.Props {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if len(keys) == 0 {
			craft.InspectorFieldRow(tok.Tokens, "insp-prop-empty", "暂无可配置参数", "该组件未声明额外参数", craft.MutabilityParamEditable, nil)
			return
		}
		for _, k := range keys {
			val := target.Props[k]
			mut := mapIRMutability(ir.MutabilityParamEditable, lockedSet[k])
			craft.InspectorFieldRow(tok.Tokens, "insp-prop-"+k, k, "", mut, func() {
				ui.Text(formatInspectorVal(val)).Style(
					style.FontSize(float32(tok.TextData)),
					style.TextColor(tok.Text),
					style.FontFeatures("tnum"),
				)
			})
		}
	})
}

func (s *Shell) renderInspectorLayoutSection(tok theme.Tokens, st *InspectorState, target *InspectorTarget) {
	curDensity := string(ir.NormalizeDensity(target.Density))
	if curDensity == "" {
		curDensity = string(ir.DensityBody)
	}
	curWidth := target.WidthMode
	if curWidth == "" {
		curWidth = "auto"
	}

	craft.InspectorSection(tok.Tokens, "rd-insp-layout", "布局与密度", "表现层", func() {
		craft.InspectorFieldRow(tok.Tokens, "insp-layout-density", "显示密度", "micro / compact / body / operate", craft.MutabilityPresentationEditable, func() {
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

		craft.InspectorFieldRow(tok.Tokens, "insp-layout-width", "宽度模式", "自适应或独占整行", craft.MutabilityPresentationEditable, func() {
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

func (s *Shell) renderInspectorStructureSection(tok theme.Tokens, st *InspectorState, target *InspectorTarget, def *ir.ComponentDef, isBuiltinL3 bool) {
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
					if st.Callbacks.OnForkCustom != nil {
						st.Callbacks.OnForkCustom(fork)
					}
					s.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: "已派生为自定义组合组件"})
					s.Invalidate()
				})
			})
		})
		return
	}

	craft.InspectorSection(tok.Tokens, "rd-insp-structure-slots", "内部插槽结构", string(target.Origin), func() {
		if len(target.SlotChildren) == 0 && (def == nil || len(def.Slots) == 0) {
			craft.InspectorFieldRow(tok.Tokens, "insp-slot-empty", "暂无声明插槽", "可让 AI 协助添加或调整子组件", craft.MutabilityStructureEditable, nil)
			return
		}
		slotSet := map[string]bool{}
		var slotNames []string
		if def != nil {
			for _, sl := range def.Slots {
				if !slotSet[sl.Name] {
					slotSet[sl.Name] = true
					slotNames = append(slotNames, sl.Name)
				}
			}
		}
		for name := range target.SlotChildren {
			if !slotSet[name] {
				slotSet[name] = true
				slotNames = append(slotNames, name)
			}
		}
		sort.Strings(slotNames)
		for _, name := range slotNames {
			children := target.SlotChildren[name]
			sub := "空插槽"
			if len(children) > 0 {
				sub = strings.Join(children, " · ")
			}
			craft.InspectorFieldRow(tok.Tokens, "insp-slot-"+name, name, sub, craft.MutabilityStructureEditable, func() {
				ui.Textf("%d", len(children)).Style(
					style.FontSize(float32(tok.TextMeta)),
					style.TextColor(tok.TextMuted),
					style.FontFeatures("tnum"),
				)
			})
		}
	})
}
