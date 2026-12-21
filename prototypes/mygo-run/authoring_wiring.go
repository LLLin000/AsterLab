package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"sort"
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

func parseCustomDefValue(raw string) (defID string, ver int) {
	raw = strings.TrimSpace(raw)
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

func parseCustomDefDirective(body string) (defID string, ver int) {
	return parseCustomDefValue(parseDirectiveValue(body, "custom_def"))
}

func resolveModuleDefIdentityWithDirs(mod *asterdoc.Module, dirs map[string]string) (defID string, defVersion int) {
	if mod == nil {
		return "", 1
	}
	if cid, ver := parseCustomDefValue(dirs["custom_def"]); cid != "" {
		return cid, ver
	}
	if cid, ver := parseCustomDefDirective(mod.Body); cid != "" {
		return cid, ver
	}
	if prim := strings.TrimSpace(dirs["asterviz_primitive"]); prim != "" {
		return prim, 1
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

func resolveModuleDefIdentity(mod *asterdoc.Module) (defID string, defVersion int) {
	return resolveModuleDefIdentityWithDirs(mod, nil)
}

func filterValidDefaultsForKind(hostKind string, defaults map[string]any) map[string]any {
	if len(defaults) == 0 || strings.TrimSpace(hostKind) == "" {
		return nil
	}
	spec, ok := asterdoc.BuiltinRegistry().Lookup(strings.TrimSpace(hostKind), 1)
	if !ok {
		return nil
	}
	allowed := make(map[string]bool, len(spec.Inputs))
	for _, p := range spec.Inputs {
		name := strings.TrimSpace(p.Name)
		if name == "" || name == "kind" || name == "id" || name == "schema" {
			continue
		}
		allowed[name] = true
	}
	out := make(map[string]any)
	for k, v := range defaults {
		if !allowed[k] || v == nil {
			continue
		}
		if k == "title" {
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				continue
			}
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func lockedFieldSetForDef(def *ir.ComponentDef) map[string]bool {
	locked := map[string]bool{}
	if def == nil {
		return locked
	}
	for _, f := range def.LockedFields {
		locked[f] = true
	}
	for _, ps := range def.PropsSchema {
		if ps.Mutability == ir.MutabilityScientificLocked {
			locked[ps.Name] = true
		}
	}
	return locked
}

func isEmptyPropVal(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s) == ""
	}
	return false
}

func restoreModuleDirectives(source, moduleID string, dirs map[string]string, skipKey string) string {
	if len(dirs) == 0 || strings.TrimSpace(moduleID) == "" {
		return source
	}
	keys := make([]string, 0, len(dirs))
	for k := range dirs {
		if strings.EqualFold(k, skipKey) {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := source
	for _, k := range keys {
		if strings.TrimSpace(dirs[k]) == "" {
			continue
		}
		if next, err := asterdoc.SetModuleDirectiveInSource(out, moduleID, k, dirs[k]); err == nil {
			out = next
		}
	}
	return out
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

	modDirs := asterdoc.ReadModuleDirectivesFromSource(ld.Source, mod.ID)
	defID, defVersion := resolveModuleDefIdentityWithDirs(mod, modDirs)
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

	rawDensity := asterdoc.ReadModuleDensityDirective(mod.Body)
	if rawDensity == "" {
		rawDensity = modDirs["density"]
	}
	curDensity := string(ir.NormalizeDensity(rawDensity))
	widthMode := "auto"
	if strings.EqualFold(modDirs["layout"], "full") || strings.EqualFold(parseDirectiveValue(mod.Body, "layout"), "full") {
		widthMode = "full"
	}

	var slotChildren map[string][]string
	if rawSlots := strings.TrimSpace(modDirs["slots"]); rawSlots != "" {
		var parsed map[string][]string
		if err := json.Unmarshal([]byte(rawSlots), &parsed); err == nil && len(parsed) > 0 {
			slotChildren = make(map[string][]string, len(parsed))
			for sl, ch := range parsed {
				if len(ch) > 0 {
					slotChildren[sl] = append([]string(nil), ch...)
				}
			}
		}
	}
	if len(slotChildren) == 0 && def != nil && def.TemplateRoot != "" && len(def.TemplateNodes) > 0 {
		if rootNode := def.TemplateNodes[def.TemplateRoot]; rootNode != nil && len(rootNode.SlotChildren) > 0 {
			slotChildren = make(map[string][]string, len(rootNode.SlotChildren))
			for sl, ch := range rootNode.SlotChildren {
				slotChildren[sl] = append([]string(nil), ch...)
			}
		}
	}

	activeDefID := defID
	activeDefVer := max(1, defVersion)

	target := &shell.InspectorTarget{
		NodeID:       mod.ID,
		DefID:        activeDefID,
		DefVersion:   activeDefVer,
		Title:        firstNonEmpty(modTitle, mod.Kind),
		Origin:       origin,
		Tier:         tier,
		Density:      curDensity,
		WidthMode:    widthMode,
		Props:        props,
		SlotChildren: slotChildren,
	}

	callbacks := shell.InspectorCallbacks{
		OnSetProp: func(nodeID, propName string, value any) {
			if isSealed || strings.TrimSpace(nodeID) == "" || strings.TrimSpace(propName) == "" {
				return
			}
			savedDirs := asterdoc.ReadModuleDirectivesFromSource(ld.Source, nodeID)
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
				nextSrc := restoreModuleDirectives(res.NextSource, nodeID, savedDirs, "")
				applyLiveSource(nextSrc)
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
		OnSetStructure: func(nodeID string, slots map[string][]string) error {
			if isSealed {
				return fmt.Errorf("当前文档已锁定，无法修改内部结构")
			}
			targetID := strings.TrimSpace(nodeID)
			if targetID == "" {
				return fmt.Errorf("未指定组件节点")
			}
			cleaned := map[string][]string{}
			for k, vals := range slots {
				if len(vals) > 0 {
					cleaned[k] = append([]string(nil), vals...)
				}
			}
			encoded := ""
			if len(cleaned) > 0 {
				raw, err := json.Marshal(cleaned)
				if err != nil {
					return fmt.Errorf("序列化插槽结构失败: %w", err)
				}
				encoded = string(raw)
			}
			nextSrc, err := asterdoc.SetModuleDirectiveInSource(ld.Source, targetID, "slots", encoded)
			if err != nil {
				return err
			}
			applyLiveSource(nextSrc)
			if v != nil {
				v.Doc = ld.Parsed
				v.Invalidate()
			}
			return nil
		},
		OnForkCustom: func(forkDef *ir.ComponentDef) {
			if forkDef == nil {
				return
			}
			activeDefID = forkDef.ID
			activeDefVer = max(1, forkDef.Version)
			if !isSealed && strings.TrimSpace(mod.ID) != "" {
				if nextSrc, err := asterdoc.SetModuleDirectiveInSource(
					ld.Source,
					mod.ID,
					"custom_def",
					fmt.Sprintf("%s@%d", forkDef.ID, activeDefVer),
				); err == nil {
					applyLiveSource(nextSrc)
					if v != nil {
						v.Doc = ld.Parsed
					}
				}
			}
			if v != nil {
				v.Invalidate()
			}
		},
		OnSaveCustom: func(saved *ir.ComponentDef) {
			if saved == nil {
				return
			}
			activeDefID = saved.ID
			activeDefVer = max(1, saved.Version)
			if !isSealed && strings.TrimSpace(mod.ID) != "" {
				if nextSrc, err := asterdoc.SetModuleDirectiveInSource(
					ld.Source,
					mod.ID,
					"custom_def",
					fmt.Sprintf("%s@%d", saved.ID, activeDefVer),
				); err == nil {
					applyLiveSource(nextSrc)
					if v != nil {
						v.Doc = ld.Parsed
					}
				}
			}
			if v != nil {
				v.Invalidate()
			}
		},
		OnUpgradeVersion: func(nodeID string, targetVersion int) {
			if isSealed || strings.TrimSpace(nodeID) == "" || targetVersion <= 0 {
				return
			}
			curDefID := activeDefID
			if curDefID == "" && target != nil {
				curDefID = target.DefID
			}
			latestDef, _ := vizreg.DefaultRegistry().GetVersion(curDefID, targetVersion)
			if latestDef == nil {
				latestDef, _ = vizreg.DefaultRegistry().Get(curDefID)
			}
			prevDef, _ := vizreg.DefaultRegistry().GetVersion(curDefID, activeDefVer)

			savedDirs := asterdoc.ReadModuleDirectivesFromSource(ld.Source, nodeID)
			workingSrc := ld.Source

			var curMod *asterdoc.Module
			if ld.Parsed != nil {
				flat := asterdoc.FlattenModules(ld.Parsed)
				for i := range flat {
					if flat[i].ID == nodeID {
						curMod = &flat[i]
						break
					}
				}
			}

			if latestDef != nil && curMod != nil {
				validDefaults := filterValidDefaultsForKind(curMod.Kind, latestDef.Defaults)
				locked := lockedFieldSetForDef(latestDef)
				mergeProps := map[string]any{}
				for k, val := range validDefaults {
					if locked[k] {
						continue
					}
					existing, hasExisting := curMod.Data[k]
					prevDefaultMatch := false
					if prevDef != nil && prevDef.Defaults != nil {
						if prevVal, hadPrev := prevDef.Defaults[k]; hadPrev && reflect.DeepEqual(existing, prevVal) {
							prevDefaultMatch = true
						}
					}
					if !hasExisting || isEmptyPropVal(existing) || prevDefaultMatch {
						mergeProps[k] = val
					}
				}
				if len(mergeProps) > 0 {
					res := astercmd.ExecuteBatch(workingSrc, astercmd.BatchRequest{
						Mode: astercmd.ModeEdit,
						Operations: []astercmd.Operation{{
							CommandID: "block.update",
							Args: map[string]any{
								"module_id": nodeID,
								"props":     mergeProps,
							},
						}},
					})
					if res.OK {
						workingSrc = res.NextSource
						if target.Props == nil {
							target.Props = map[string]any{}
						}
						for k, val := range mergeProps {
							target.Props[k] = val
						}
					} else {
						// Fallback per-key so one incompatible field does not block valid defaults.
						mKeys := make([]string, 0, len(mergeProps))
						for k := range mergeProps {
							mKeys = append(mKeys, k)
						}
						sort.Strings(mKeys)
						for _, k := range mKeys {
							one := astercmd.ExecuteBatch(workingSrc, astercmd.BatchRequest{
								Mode: astercmd.ModeEdit,
								Operations: []astercmd.Operation{{
									CommandID: "block.update",
									Args: map[string]any{
										"module_id": nodeID,
										"props":     map[string]any{k: mergeProps[k]},
									},
								}},
							})
							if one.OK {
								workingSrc = one.NextSource
								if target.Props == nil {
									target.Props = map[string]any{}
								}
								target.Props[k] = mergeProps[k]
							}
						}
					}
					workingSrc = restoreModuleDirectives(workingSrc, nodeID, savedDirs, "custom_def")
				}
			}

			nextSrc, err := asterdoc.SetModuleDirectiveInSource(workingSrc, nodeID, "custom_def", fmt.Sprintf("%s@%d", curDefID, targetVersion))
			if err != nil {
				if a.shell != nil {
					a.shell.PushToast(kit.Toast{Tone: kit.ToastWarning, Message: err.Error()})
				}
				return
			}
			activeDefVer = targetVersion
			applyLiveSource(nextSrc)
			if v != nil {
				v.Doc = ld.Parsed
				v.Invalidate()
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
		var (
			cmdID    string
			hostKind string
			args     map[string]any
		)
		switch base {
		case "plate":
			cmdID = "plate.create"
			hostKind = "plate"
			args = map[string]any{"title": title}
		case "plate_heatmap":
			cmdID = "plate.create"
			hostKind = "plate"
			args = map[string]any{"preset": "heatmap", "title": title}
		case "slide_rack", "gel_lanes", "cryo_box", "culture_dish", "animal_cage":
			cmdID = "plate.create"
			hostKind = "plate"
			args = map[string]any{"preset": base, "title": title}
		case "group_table":
			cmdID = "group.create"
			hostKind = "group_table"
			args = map[string]any{"title": title}
		case "seeding", "ratio_dilution", "serial_dilution", "standard_curve",
			"dose_response", "centrifuge_calc", "molarity_calc", "group_mastermix":
			cmdID = "block.insert"
			hostKind = "calculator"
			args = map[string]any{"kind": "calculator", "preset": base, "title": title}
		case "proportional_timeline", "thermocycler", "schedule_calendar":
			cmdID = "block.insert"
			hostKind = "timer"
			args = map[string]any{"kind": "timer", "preset": base, "title": title}
		case "image_compare", "wb_membrane_cut", "quantitative_canvas":
			cmdID = "block.insert"
			hostKind = "attachment"
			args = map[string]any{"kind": "attachment", "preset": base, "title": title}
		case "workflow_dag":
			cmdID = "block.insert"
			hostKind = "subflow"
			args = map[string]any{"kind": "subflow", "preset": base, "title": title}
		case "qc_gate":
			cmdID = "block.insert"
			hostKind = "checklist"
			args = map[string]any{"kind": "checklist", "preset": base, "title": title}
		case "conceptual_schematic":
			cmdID = "block.insert"
			hostKind = "figure"
			args = map[string]any{"kind": "figure", "preset": base, "title": title}
		case "allocation_matrix", "factorial_matrix", "aliquot_transfer", "group_compare",
			"randomization_blinding", "reagent_budget", "multilayer_stack":
			cmdID = "block.insert"
			hostKind = "data_table"
			args = map[string]any{"kind": "data_table", "preset": base, "title": title}
		default:
			hostKind = "param_table"
			if isNativeAsterDocBlockKind(base) {
				hostKind = base
			}
			cmdID = "block.insert"
			args = map[string]any{"kind": hostKind, "title": title}
		}

		if validDefaults := filterValidDefaultsForKind(hostKind, def.Defaults); len(validDefaults) > 0 {
			args["props"] = validDefaults
			if cmdID == "plate.create" {
				if fmtVal, hasFmt := validDefaults["format"]; hasFmt {
					args["format"] = fmtVal
				}
				if topo, ok := validDefaults["topology"].(string); ok && strings.TrimSpace(topo) != "" {
					args["topology"] = strings.TrimSpace(topo)
				}
				if tStr, ok := validDefaults["title"].(string); ok && strings.TrimSpace(tStr) != "" {
					args["title"] = strings.TrimSpace(tStr)
				}
			} else if cmdID == "group.create" {
				if tStr, ok := validDefaults["title"].(string); ok && strings.TrimSpace(tStr) != "" {
					args["title"] = strings.TrimSpace(tStr)
				}
			}
		}

		return registryInsertPlan{
			Op:         astercmd.Operation{CommandID: cmdID, Args: args},
			Directives: dirs,
		}, true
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

	// For commands such as plate.create/group.create that ignore args["props"], ensure valid
	// custom component defaults are applied onto the inserted module before attaching directives.
	if rawCustom, hasCustom := directives["custom_def"]; hasCustom {
		if cid, ver := parseCustomDefValue(rawCustom); cid != "" {
			def, _ := vizreg.DefaultRegistry().GetVersion(cid, ver)
			if def == nil {
				def, _ = vizreg.DefaultRegistry().Get(cid)
			}
			if def != nil && len(def.Defaults) > 0 {
				if doc, err := asterdoc.Parse(out); err == nil {
					var inserted *asterdoc.Module
					flat := asterdoc.FlattenModules(doc)
					for i := range flat {
						if flat[i].ID == targetID {
							inserted = &flat[i]
							break
						}
					}
					if inserted != nil {
						validDefaults := filterValidDefaultsForKind(inserted.Kind, def.Defaults)
						missing := map[string]any{}
						for k, val := range validDefaults {
							if cur, exists := inserted.Data[k]; !exists || isEmptyPropVal(cur) {
								missing[k] = val
							}
						}
						if len(missing) > 0 {
							res := astercmd.ExecuteBatch(out, astercmd.BatchRequest{
								Mode: astercmd.ModeEdit,
								Operations: []astercmd.Operation{{
									CommandID: "block.update",
									Args: map[string]any{
										"module_id": targetID,
										"props":     missing,
									},
								}},
							})
							if res.OK {
								out = res.NextSource
							}
						}
					}
				}
			}
		}
	}

	keys := make([]string, 0, len(directives))
	for k := range directives {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if next, err := asterdoc.SetModuleDirectiveInSource(out, targetID, k, directives[k]); err == nil {
			out = next
		}
	}
	return out
}

// selectOutlineStep navigates to a step or plain Markdown heading from the Outline drawer,
// switching smoothly out of Review/Manuscript/Source into Edit mode when unlocked.
func (a *app) selectOutlineStep(stepID string) {
	a.designSelected = stepID
	a.scrollToStepID = stepID
	if a.shell == nil {
		return
	}
	tab := a.shell.ActiveTab()
	if tab == nil || tab.Kind != shell.TabFile || tab.FilePath == "" {
		return
	}
	a.setDocSelectedStep(tab.FilePath, stepID)
	a.setDocActiveSelection(tab.FilePath, stepID)
	if !a.isDocumentSealed(tab.FilePath) {
		if tab.Mode == shell.ModeReview || tab.Mode == shell.ModeManuscript || tab.Mode == shell.ModeSource {
			tab.Mode = shell.ModeEdit
			a.saveVaultWorkspace()
		} else if tab.Mode == shell.ModeLab {
			if activeRun := a.activeRunForDesign(tab.FilePath); activeRun != nil && len(activeRun.Operations) > 0 {
				tab.Mode = shell.ModeEdit
				a.saveVaultWorkspace()
			}
		}
	}
	if strings.HasPrefix(stepID, "heading-") && a.docStore != nil {
		if ld, err := a.docStore.Open(tab.FilePath); err == nil && ld != nil {
			outline := asterdoc.CachedParseDocumentOutline(ld.Source, ld.Parsed)
			targetIdx := -1
			for i, on := range outline {
				if on != nil && on.ID == stepID {
					targetIdx = i
					break
				}
			}
			if targetIdx >= 0 {
				target := outline[targetIdx]
				chapterEnd := len(ld.Source)
				var childStepID string
				for j := targetIdx + 1; j < len(outline); j++ {
					next := outline[j]
					if next == nil {
						continue
					}
					if !next.IsStep && next.HeadingLevel <= target.HeadingLevel {
						chapterEnd = next.LineStart
						break
					}
					if next.IsStep && childStepID == "" {
						childStepID = next.ID
					}
				}
				scrolled := false
				if childStepID != "" {
					a.scrollToStepID = childStepID
					scrolled = true
				}
				var activeView *asterdoc.View
				if a.liveViews != nil {
					viewKey := a.shell.ActivePaneID + "|" + tab.ID + "|" + tab.FilePath
					activeView = a.liveViews[viewKey]
					if activeView == nil {
						suffix := "|" + tab.ID + "|" + tab.FilePath
						for k, v := range a.liveViews {
							if strings.HasSuffix(k, suffix) {
								activeView = v
								break
							}
						}
					}
				}
				if !scrolled && ld.Parsed != nil && activeView != nil {
					for i := range ld.Parsed.Modules {
						m := &ld.Parsed.Modules[i]
						if m.Kind == "workflow" {
							continue
						}
						if m.Start >= target.LineStart && m.Start < chapterEnd {
							activeView.ScrollToModuleID = m.ID
							a.scrollToStepID = ""
							scrolled = true
							break
						}
					}
				}
				if !scrolled && activeView != nil {
					a.scrollToStepID = ""
					activeView.RequestFocusTailProse()
				}
				for i := range a.shell.OutlineSteps {
					a.shell.OutlineSteps[i].Active = a.shell.OutlineSteps[i].ID == stepID
				}
				a.shell.PushToast(kit.Toast{
					Tone:    kit.ToastInfo,
					Message: fmt.Sprintf("已定位章节：%s（第 %d 行）", target.Title, target.Line),
				})
			}
		}
	}
	a.invalidateUI()
}
