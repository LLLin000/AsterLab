package main

import (
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	vizreg "github.com/LLLin000/AsterCore/asterviz/registry"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

// syncVaultCustomComponents reloads Vault-scoped custom ComponentDefs from
// `.asterlab/components/*.json` into the unified AsterViz registry whenever
// a Vault is opened or switched.
func (a *app) syncVaultCustomComponents() {
	reg := vizreg.DefaultRegistry()
	if reg == nil {
		return
	}
	for _, existing := range reg.ListByOrigin(ir.OriginCustom) {
		if existing != nil && existing.ID != "" {
			_ = reg.UnregisterCustom(existing.ID)
		}
	}
	if a == nil || a.vault == nil {
		return
	}
	defs, err := a.vault.ListCustomComponents()
	if err != nil {
		return
	}
	for _, def := range defs {
		if def != nil {
			_ = reg.RegisterCustom(def)
		}
	}
}

// activeLiveDoc returns the currently active document's *vault.LiveDocument
// for AsterNous LiveDoc undo/redo integration, or nil when no document tab is active.
func (a *app) activeLiveDoc() *vault.LiveDocument {
	if a == nil || a.docStore == nil || a.shell == nil {
		return nil
	}
	rel := a.activeDocRelPath()
	if rel == "" {
		return nil
	}
	ld, err := a.docStore.Open(rel)
	if err != nil {
		return nil
	}
	return ld
}

// wireShellAuthoring binds LiveDoc undo/redo and resets stale Inspector targets
// whenever a Vault workspace is initialized.
func (a *app) wireShellAuthoring() {
	if a == nil || a.shell == nil {
		return
	}
	a.shell.SetNousLiveDocProvider(a.activeLiveDoc)
	a.shell.SetInspectorState(nil)
}

func densityIRToAsterDocDirective(d string) string {
	switch ir.NormalizeDensity(d) {
	case ir.DensityMicro:
		return "micro"
	case ir.DensityCompact:
		return "small"
	case ir.DensityOperate:
		return "large"
	default:
		return "medium"
	}
}

func parseDirectiveValue(body, key string) string {
	prefix := "# @" + strings.ToLower(strings.TrimSpace(key)) + ":"
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "#") {
			if t != "" {
				break
			}
			continue
		}
		if strings.HasPrefix(strings.ToLower(t), prefix) {
			return strings.TrimSpace(t[len(prefix):])
		}
	}
	return ""
}

func parseCustomDefDirective(body string) (defID string, ver int) {
	raw := parseDirectiveValue(body, "custom_def")
	if raw == "" {
		return "", 0
	}
	if idx := strings.LastIndex(raw, "@"); idx > 0 {
		id := strings.TrimSpace(raw[:idx])
		v, err := strconv.Atoi(strings.TrimSpace(raw[idx+1:]))
		if err == nil && v > 0 {
			return id, v
		}
		return id, 1
	}
	return raw, 1
}

func resolveModuleDefIdentity(mod *asterdoc.Module) (defID string, defVersion int) {
	if mod == nil {
		return "", 1
	}
	if cid, ver := parseCustomDefDirective(mod.Body); cid != "" {
		return cid, ver
	}
	if prim := parseDirectiveValue(mod.Body, "asterviz_primitive"); prim != "" {
		return prim, 1
	}
	if mod.Data != nil {
		if preset, ok := mod.Data["preset"].(string); ok && strings.TrimSpace(preset) != "" {
			return strings.TrimSpace(preset), 1
		}
		if mode, ok := mod.Data["mode"].(string); ok && strings.TrimSpace(mode) != "" {
			if _, found := vizreg.DefaultRegistry().Get(strings.TrimSpace(mode)); found {
				return strings.TrimSpace(mode), 1
			}
		}
	}
	return strings.TrimSpace(mod.Kind), 1
}

// openLiveModuleInspector opens the right-drawer Inspector for a module in an
// active Vault LiveDocument, wiring parameter edits, layout updates, L3 fork,
// custom component save, version upgrade, and "让 AI 修改" directly to LiveDocument.
func (a *app) openLiveModuleInspector(
	relPath string,
	ld *vault.LiveDocument,
	v *asterdoc.View,
	moduleID, kind string,
	isSealed bool,
	applyLiveSource func(string),
) {
	if a == nil || a.shell == nil || ld == nil || ld.Parsed == nil {
		return
	}
	var mod *asterdoc.Module
	mods := asterdoc.FlattenModules(ld.Parsed)
	for i := range mods {
		if mods[i].ID == moduleID {
			mod = &mods[i]
			break
		}
	}
	if mod == nil {
		return
	}

	defID, defVersion := resolveModuleDefIdentity(mod)
	if defID == "" {
		defID = strings.TrimSpace(kind)
	}
	reg := vizreg.DefaultRegistry()
	def, _ := reg.Get(defID)

	origin := ir.OriginBuiltin
	tier := ir.TierL3
	if def != nil {
		origin = def.Origin
		tier = def.Tier
		if defVersion <= 0 {
			defVersion = def.Version
		}
	}

	props := map[string]any{}
	if mod.Data != nil {
		maps.Copy(props, mod.Data)
	}
	modTitle := ""
	if mod.Plate != nil && strings.TrimSpace(mod.Plate.Title) != "" {
		modTitle = strings.TrimSpace(mod.Plate.Title)
	} else if tStr, ok := mod.Data["title"].(string); ok && strings.TrimSpace(tStr) != "" {
		modTitle = strings.TrimSpace(tStr)
	}
	if modTitle != "" {
		props["title"] = modTitle
	}

	curDensity := string(ir.NormalizeDensity(asterdoc.ReadModuleDensityDirective(mod.Body)))
	widthMode := "auto"
	if strings.EqualFold(parseDirectiveValue(mod.Body, "layout"), "full") {
		widthMode = "full"
	}

	target := &shell.InspectorTarget{
		NodeID:     mod.ID,
		DefID:      defID,
		DefVersion: max(1, defVersion),
		Title:      firstNonEmpty(modTitle, mod.Kind),
		Origin:     origin,
		Tier:       tier,
		Density:    curDensity,
		WidthMode:  widthMode,
		Props:      props,
	}

	callbacks := shell.InspectorCallbacks{
		OnSetProp: func(nodeID, propName string, value any) {
			if isSealed || strings.TrimSpace(nodeID) == "" || strings.TrimSpace(propName) == "" {
				return
			}
			res := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
				Mode: astercmd.ModeEdit,
				Operations: []astercmd.Operation{{
					CommandID: "block.update",
					Args: map[string]any{
						"module_id": nodeID,
						"props":     map[string]any{propName: value},
					},
				}},
			})
			if res.OK {
				applyLiveSource(res.NextSource)
				if v != nil {
					v.Doc = ld.Parsed
					v.Invalidate()
				}
			} else if res.Error != nil && a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: res.Error.Message})
			}
		},
		OnSetLayout: func(nodeID, density, nextWidth string) {
			if isSealed || strings.TrimSpace(nodeID) == "" {
				return
			}
			src := ld.Source
			changed := false
			if strings.TrimSpace(density) != "" {
				if next, err := asterdoc.SetTopLevelModuleDensityInSource(src, nodeID, densityIRToAsterDocDirective(density)); err == nil && next != src {
					src = next
					changed = true
				}
			}
			if nextWidth == "full" || nextWidth == "auto" {
				if next, err := asterdoc.ToggleTopLevelModuleFullWidthInSource(src, nodeID, nextWidth == "full"); err == nil && next != src {
					src = next
					changed = true
				}
			}
			if changed {
				applyLiveSource(src)
				if v != nil {
					v.Doc = ld.Parsed
					v.Invalidate()
				}
			}
		},
		OnForkCustom: func(forkDef *ir.ComponentDef) {
			if forkDef == nil {
				return
			}
			if a.vault != nil {
				_ = a.vault.SaveCustomComponent(forkDef)
				if persisted, err := a.vault.LoadCustomComponent(forkDef.ID); err == nil && persisted != nil {
					forkDef = persisted
				}
			}
			_ = vizreg.DefaultRegistry().RegisterCustom(forkDef)
			if v != nil {
				v.Invalidate()
			}
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已派生自定义组件：%s", forkDef.Title)})
			}
		},
		OnSaveCustom: func(saved *ir.ComponentDef) {
			if saved == nil {
				return
			}
			if a.vault != nil {
				_ = a.vault.SaveCustomComponent(saved)
				if persisted, err := a.vault.LoadCustomComponent(saved.ID); err == nil && persisted != nil {
					saved = persisted
				}
			}
			_ = vizreg.DefaultRegistry().RegisterCustom(saved)
			if v != nil {
				v.Invalidate()
			}
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已保存到我的组件库：%s (v%d)", saved.Title, saved.Version)})
			}
		},
		OnUpgradeVersion: func(nodeID string, targetVersion int) {
			if isSealed || strings.TrimSpace(nodeID) == "" || targetVersion <= 0 {
				return
			}
			nextSrc, err := asterdoc.SetTopLevelModuleDirectiveInSource(ld.Source, nodeID, "custom_def", fmt.Sprintf("%s@%d", defID, targetVersion))
			if err != nil {
				if a.shell != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
				}
				return
			}
			applyLiveSource(nextSrc)
			if v != nil {
				v.Doc = ld.Parsed
				v.Invalidate()
			}
			if a.shell != nil {
				a.shell.PushToast(kit.Toast{Tone: kit.ToastSuccess, Message: fmt.Sprintf("已升级组件实例到 v%d", targetVersion)})
			}
		},
		OnAskAI: func(selectionPrompt string) {
			if relPath != "" && strings.TrimSpace(selectionPrompt) != "" {
				a.setDocActiveSelection(relPath, selectionPrompt)
			}
			if a.shell != nil {
				a.shell.BindNousSelection(selectionPrompt, true)
			}
		},
	}

	a.shell.OpenInspector(target, callbacks)
}

func isNativeAsterDocBlockKind(kind string) bool {
	switch strings.TrimSpace(kind) {
	case "prose", "group_table", "param_table", "figure", "data_table",
		"checklist", "calculator", "timer", "attachment", "subflow", "plate":
		return true
	default:
		return false
	}
}

type registryInsertPlan struct {
	Op         astercmd.Operation
	Directives map[string]string // YAML comment directives (`# @key: val`) keeping AsterML v2 fields 100% strict
}

// resolveRegistryInsertPlan maps a unified registry DefID (Custom, Generated,
// L2 scientific primitive, or L1 UI primitive) into an authoritative astercmd.Operation
// plus AsterML-v2-safe `# @directive:` annotations (zero illegal YAML keys).
func resolveRegistryInsertPlan(defID string) (registryInsertPlan, bool) {
	id := strings.TrimSpace(defID)
	if id == "" || isNativeAsterDocBlockKind(id) {
		return registryInsertPlan{}, false
	}
	reg := vizreg.DefaultRegistry()
	def, ok := reg.Get(id)
	if !ok || def == nil {
		return registryInsertPlan{}, false
	}
	if def.Origin == ir.OriginBuiltin && def.Tier == ir.TierL3 {
		return registryInsertPlan{}, false
	}

	title := strings.TrimSpace(def.Title)
	if title == "" {
		title = def.ID
	}

	if def.Origin == ir.OriginCustom || def.Origin == ir.OriginGenerated {
		dirs := map[string]string{
			"custom_def": fmt.Sprintf("%s@%d", def.ID, max(1, def.Version)),
		}
		base := strings.TrimSpace(def.BaseL3Ref)
		switch base {
		case "plate":
			return registryInsertPlan{
				Op:         astercmd.Operation{CommandID: "plate.create", Args: map[string]any{"title": title}},
				Directives: dirs,
			}, true
		case "group_table":
			return registryInsertPlan{
				Op:         astercmd.Operation{CommandID: "group.create", Args: map[string]any{"title": title}},
				Directives: dirs,
			}, true
		case "seeding", "ratio_dilution", "serial_dilution", "standard_curve",
			"dose_response", "centrifuge_calc", "molarity_calc", "group_mastermix":
			return registryInsertPlan{
				Op:         astercmd.Operation{CommandID: "block.insert", Args: map[string]any{"kind": "calculator", "preset": base, "title": title}},
				Directives: dirs,
			}, true
		case "allocation_matrix", "proportional_timeline", "image_compare", "wb_membrane_cut",
			"thermocycler", "factorial_matrix", "workflow_dag", "aliquot_transfer", "qc_gate",
			"schedule_calendar", "group_compare", "randomization_blinding", "reagent_budget",
			"multilayer_stack", "quantitative_canvas", "conceptual_schematic":
			return registryInsertPlan{
				Op:         astercmd.Operation{CommandID: "block.insert", Args: map[string]any{"kind": "data_table", "preset": base, "title": title}},
				Directives: dirs,
			}, true
		default:
			hostKind := "param_table"
			if isNativeAsterDocBlockKind(base) {
				hostKind = base
			}
			return registryInsertPlan{
				Op:         astercmd.Operation{CommandID: "block.insert", Args: map[string]any{"kind": hostKind, "title": title}},
				Directives: dirs,
			}, true
		}
	}

	// Non-native L1 / L2 primitive: route cleanly to a valid AsterML v2 host module.
	// Respect figure@1 non-structured-data rule: visual-only -> figure; tabular -> data_table; controls -> param_table.
	dirs := map[string]string{
		"asterviz_primitive": def.ID,
		"asterviz_tier":      string(def.Tier),
	}
	hostKind := "param_table"
	switch def.ID {
	case "svg", "chart", "stat_plot", "spatial_annotation", "scale_bar", "axis", "legend", "curve", "group_band":
		hostKind = "figure"
	case "table", "matrix", "transfer":
		hostKind = "data_table"
	}
	return registryInsertPlan{
		Op:         astercmd.Operation{CommandID: "block.insert", Args: map[string]any{"kind": hostKind, "title": title}},
		Directives: dirs,
	}, true
}

func applyInsertDirectives(source, targetID string, directives map[string]string) string {
	if strings.TrimSpace(targetID) == "" || len(directives) == 0 {
		return source
	}
	out := source
	for k, val := range directives {
		if next, err := asterdoc.SetTopLevelModuleDirectiveInSource(out, targetID, k, val); err == nil {
			out = next
		}
	}
	return out
}
