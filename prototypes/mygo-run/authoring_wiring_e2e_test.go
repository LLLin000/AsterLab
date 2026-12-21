package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	vizreg "github.com/LLLin000/AsterCore/asterviz/registry"
	"github.com/LLLin000/AsterNous/pkg/host"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/nousadapter"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/vault"
)

func TestAuthoringLiveWiringFullChainE2E(t *testing.T) {
	vaultRoot := t.TempDir()

	// Seed a persisted custom component in `.asterlab/components/` BEFORE opening Vault
	// to verify automatic reload on cold startup / vault switch.
	seedVault, err := vault.Open(vaultRoot)
	if err != nil {
		t.Fatalf("vault.Open seed: %v", err)
	}
	customDef, err := vizreg.DefaultRegistry().ForkFromL3("plate", "custom_elisa_wiring", "ELISA 96 孔定量板", nil)
	if err != nil {
		t.Fatalf("ForkFromL3: %v", err)
	}
	customDef.Subtitle = "带波长与预设参数"
	if customDef.Defaults == nil {
		customDef.Defaults = map[string]any{}
	}
	customDef.Defaults["wavelength_nm"] = 450 // not in plate@1 schema -> must be filtered out
	customDef.Defaults["timepoint"] = "24h"   // valid plate@1 field -> must survive re-insert
	customDef.Defaults["kind"] = "bogus"      // internal key -> must be excluded
	customDef.PropsSchema = append(customDef.PropsSchema, ir.PropSpec{
		Name: "wavelength_nm", Label: "测定波长", Type: "number", Unit: "nm", Mutability: ir.MutabilityParamEditable,
	})
	customDef.ExposedProps = append(customDef.ExposedProps, "wavelength_nm")
	if err := seedVault.SaveCustomComponent(customDef); err != nil {
		t.Fatalf("SaveCustomComponent: %v", err)
	}
	// Ensure clean starting registry (simulate cold app restart)
	_ = vizreg.DefaultRegistry().UnregisterCustom("custom_elisa_wiring")
	t.Cleanup(func() {
		_ = vizreg.DefaultRegistry().UnregisterCustom("custom_elisa_wiring")
	})

	// 1. Open Vault via real app wiring -> must auto-load `.asterlab/components/` & bind LiveDoc
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	loadedDef, ok := vizreg.DefaultRegistry().Get("custom_elisa_wiring")
	if !ok || loadedDef == nil || loadedDef.Version != 1 {
		t.Fatalf("expected custom_elisa_wiring v1 auto-loaded on initVaultWorkspace, got ok=%v def=%+v", ok, loadedDef)
	}

	// Create and open a real experiment document
	relPath := "2026-12-20-elisa-dogfood.asterml"
	if err := os.WriteFile(a.vault.AbsPath(relPath), []byte("# ELISA 实测验证\n\n#@ 准备孔板\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	a.openVaultFileInActivePane(relPath, "ELISA 实测验证")
	ld := a.activeLiveDoc()
	if ld == nil {
		t.Fatalf("expected activeLiveDoc() non-nil after opening tab")
	}

	// 2. Insert Custom component + L1/L2 primitives via resolveRegistryInsertPlan + astercmd
	var customModID string
	for _, id := range []string{"custom_elisa_wiring", "slider", "stat_plot"} {
		plan, handled := resolveRegistryInsertPlan(id)
		if !handled {
			t.Fatalf("expected resolveRegistryInsertPlan(%q) handled=true", id)
		}
		if id == "custom_elisa_wiring" {
			propsArg, ok := plan.Op.Args["props"].(map[string]any)
			if !ok || propsArg["timepoint"] != "24h" {
				t.Fatalf("expected valid default timepoint=24h in Args[props], got %#v", plan.Op.Args["props"])
			}
			if _, leaked := propsArg["wavelength_nm"]; leaked {
				t.Fatalf("unexpected non-schema default wavelength_nm leaked into Args[props]: %#v", propsArg)
			}
			if _, leaked := propsArg["kind"]; leaked {
				t.Fatalf("unexpected internal key kind leaked into Args[props]: %#v", propsArg)
			}
		}
		res := astercmd.ExecuteBatch(ld.Source, astercmd.BatchRequest{
			Mode:        astercmd.ModeEdit,
			PlateFormat: 96,
			ExcessPct:   10,
			Operations:  []astercmd.Operation{plan.Op},
		})
		if !res.OK {
			t.Fatalf("insert %q via astercmd failed: %+v", id, res.Error)
		}
		nextSrc := res.NextSource
		if len(res.AffectedIDs) > 0 {
			nextSrc = applyInsertDirectives(nextSrc, res.AffectedIDs[0], plan.Directives)
			if id == "custom_elisa_wiring" {
				customModID = res.AffectedIDs[0]
			}
		}
		if err := ld.ApplyEdit(nextSrc); err != nil {
			t.Fatalf("ApplyEdit(%q): %v", id, err)
		}
	}
	if !strings.Contains(ld.Source, "# @custom_def: custom_elisa_wiring@1") ||
		!strings.Contains(ld.Source, "timepoint: 24h") ||
		!strings.Contains(ld.Source, "# @asterviz_primitive: slider") ||
		!strings.Contains(ld.Source, "# @asterviz_primitive: stat_plot") {
		t.Fatalf("expected custom defaults + custom/L1/L2 directives persisted in .asterml, got:\n%s", ld.Source)
	}
	if customModID == "" {
		t.Fatalf("inserted custom_elisa_wiring module ID missing")
	}

	// 3. Open live Inspector -> verify Prop write, Layout write, Undo, single-save (no double bump/toast), real Upgrade v1->v2, Fork rebind, AskAI
	applyLive := func(next string) {
		if err := ld.ApplyEdit(next); err != nil {
			t.Fatalf("applyLive: %v", err)
		}
		_ = ld.Flush()
	}
	a.openLiveModuleInspector(relPath, ld, nil, customModID, "plate", false, applyLive)
	if !sh.RightOpen || sh.RightTab != shell.RightTabInspector {
		t.Fatalf("expected Inspector open on RightTabInspector, got open=%v tab=%d", sh.RightOpen, sh.RightTab)
	}
	st := sh.InspectorState()
	if st == nil || st.Target == nil || st.Target.DefID != "custom_elisa_wiring" || st.Target.DefVersion != 1 {
		t.Fatalf("unexpected InspectorTarget: %+v", st)
	}

	// Edit valid AsterML v2 param (`title`) -> writes into LiveDocument & can Undo cleanly
	st.Callbacks.OnSetProp(customModID, "title", "ELISA 96 孔定量板 (已校准)")
	if !strings.Contains(ld.Source, "ELISA 96 孔定量板 (已校准)") {
		t.Fatalf("expected OnSetProp title persisted in source:\n%s", ld.Source)
	}
	if !ld.Undo() || strings.Contains(ld.Source, "ELISA 96 孔定量板 (已校准)") {
		t.Fatalf("expected LiveDocument.Undo() to revert OnSetProp cleanly")
	}
	if !ld.Redo() || !strings.Contains(ld.Source, "ELISA 96 孔定量板 (已校准)") {
		t.Fatalf("expected LiveDocument.Redo() to restore OnSetProp cleanly")
	}

	// Edit layout -> writes `# @density: small` + `# @layout: full` directives
	st.Callbacks.OnSetLayout(customModID, "compact", "full")
	if !strings.Contains(ld.Source, "# @density: small") || !strings.Contains(ld.Source, "# @layout: full") {
		t.Fatalf("expected OnSetLayout directives persisted in source:\n%s", ld.Source)
	}

	// Save v2 ONCE into Vault; verify OnSaveCustom does NOT double-save/double-bump or push duplicate toast.
	sh.Toasts = nil
	v2Def := loadedDef.Clone()
	v2Def.Subtitle = "带波长与空白扣除"
	v2Def.Defaults["sample_linkage"] = "linked" // newly added valid non-locked default -> must merge on upgrade
	v2Def.Defaults["format"] = 384              // locked field -> must NOT overwrite format: 96
	v2Def.Defaults["wavelength_nm"] = 540       // non-schema field -> must be ignored cleanly
	if err := a.vault.SaveCustomComponent(v2Def); err != nil {
		t.Fatalf("SaveCustomComponent v2: %v", err)
	}
	persistedV2, err := a.vault.LoadCustomComponent("custom_elisa_wiring")
	if err != nil || persistedV2.Version != 2 {
		t.Fatalf("expected vault v2, got err=%v ver=%v", err, persistedV2)
	}
	if err := vizreg.DefaultRegistry().RegisterCustom(persistedV2); err != nil {
		t.Fatalf("RegisterCustom v2: %v", err)
	}
	st.Callbacks.OnSaveCustom(persistedV2)
	afterCb, err := a.vault.LoadCustomComponent("custom_elisa_wiring")
	if err != nil || afterCb.Version != 2 {
		t.Fatalf("OnSaveCustom must NOT double-save/bump version, got err=%v ver=%d", err, afterCb.Version)
	}
	if sh.Toasts != nil && sh.Toasts.Len() != 0 {
		t.Fatalf("OnSaveCustom must NOT push a duplicate toast, got %+v", sh.Toasts.Items())
	}

	// Real Upgrade v1 -> v2: merges newly added valid non-locked default `sample_linkage: linked`,
	// does NOT overwrite locked `format: 96`, bumps `# @custom_def: custom_elisa_wiring@2`, and pushes no duplicate toast.
	st.Callbacks.OnUpgradeVersion(customModID, 2)
	if !strings.Contains(ld.Source, "# @custom_def: custom_elisa_wiring@2") {
		t.Fatalf("expected OnUpgradeVersion to update # @custom_def directive to @2:\n%s", ld.Source)
	}
	if !strings.Contains(ld.Source, "sample_linkage: linked") {
		t.Fatalf("expected OnUpgradeVersion to merge newly added valid default sample_linkage: linked:\n%s", ld.Source)
	}
	if strings.Contains(ld.Source, "format: 384") {
		t.Fatalf("OnUpgradeVersion must NOT overwrite locked format field:\n%s", ld.Source)
	}
	if sh.Toasts != nil && sh.Toasts.Len() != 0 {
		t.Fatalf("OnUpgradeVersion callback must NOT push duplicate toast (inspector_panel pushes the single toast), got %+v", sh.Toasts.Items())
	}

	// Fork rebind: OnForkCustom writes `# @custom_def: <fork>@1` without double-saving or double-toasting,
	// so closing & reopening Inspector stays bound to the forked custom component.
	forkDef, err := vizreg.DefaultRegistry().ForkFromL3("plate", "custom_elisa_forked_rebind", "ELISA 派生板", nil)
	if err != nil {
		t.Fatalf("ForkFromL3 rebind: %v", err)
	}
	t.Cleanup(func() { _ = vizreg.DefaultRegistry().UnregisterCustom(forkDef.ID) })
	if err := a.vault.SaveCustomComponent(forkDef); err != nil {
		t.Fatalf("SaveCustomComponent fork: %v", err)
	}
	forkLoaded, err := a.vault.LoadCustomComponent(forkDef.ID)
	if err != nil || forkLoaded.Version != 1 {
		t.Fatalf("expected fork v1 in vault, got err=%v def=%+v", err, forkLoaded)
	}
	if err := vizreg.DefaultRegistry().RegisterCustom(forkLoaded); err != nil {
		t.Fatalf("RegisterCustom fork: %v", err)
	}
	sh.Toasts = nil
	st.Callbacks.OnForkCustom(forkLoaded)
	if !strings.Contains(ld.Source, "# @custom_def: custom_elisa_forked_rebind@1") {
		t.Fatalf("expected OnForkCustom to rebind # @custom_def in .asterml:\n%s", ld.Source)
	}
	recheckFork, err := a.vault.LoadCustomComponent(forkDef.ID)
	if err != nil || recheckFork.Version != 1 {
		t.Fatalf("OnForkCustom must NOT double-save/bump fork version, got err=%v ver=%d", err, recheckFork.Version)
	}
	if sh.Toasts != nil && sh.Toasts.Len() != 0 {
		t.Fatalf("OnForkCustom must NOT push duplicate toast, got %+v", sh.Toasts.Items())
	}
	// Close and reopen Inspector on customModID -> must stay bound to custom_elisa_forked_rebind@1.
	sh.SetInspectorState(nil)
	a.openLiveModuleInspector(relPath, ld, nil, customModID, "plate", false, applyLive)
	reopened := sh.InspectorState()
	if reopened == nil || reopened.Target == nil || reopened.Target.DefID != "custom_elisa_forked_rebind" || reopened.Target.DefVersion != 1 || reopened.Target.Origin != ir.OriginCustom {
		t.Fatalf("expected reopened Inspector bound to forked custom def, got %+v", reopened)
	}

	// Ask AI -> binds selection and opens AsterNous drawer (RightTab == 3)
	reopened.Callbacks.OnAskAI("请帮我优化 ELISA 96 孔定量板的对照排布")
	if sh.RightTab != 3 {
		t.Fatalf("expected OnAskAI to switch to AsterNous RightTab=3, got %d", sh.RightTab)
	}

	// 4. Verify nousadapter forwards host.SceneIRHost (GetSceneIR + ApplyScenePatch)
	nh := nousadapter.NewHost(nousadapter.DocProvider{
		VaultRoot: func() string { return vaultRoot },
		Path:      func() string { return relPath },
		Source:    func() string { return ld.Source },
		LiveDoc:   a.activeLiveDoc,
	})
	irHost, ok := nh.Viz.(host.SceneIRHost)
	if !ok {
		t.Fatalf("expected nousadapter Viz host to implement host.SceneIRHost")
	}
	spec := `{"id":"elisa_live_1","title":"ELISA 计算","groups":["Ctrl"],"nodes":[{"id":"n1","kind":"vessel","role":"primary","label":"总液量","bind":"total_ml"}],"inputs":[{"id":"wells","label":"孔数","value":24,"unit":"uL"}],"derived":[{"id":"total_ml","label":"总液量","expr":"wells * 2","unit":"uL"}]}`
	if _, err := nh.Viz.Compose("elisa_live_1", json.RawMessage(spec)); err != nil {
		t.Fatalf("nousadapter Viz.Compose: %v", err)
	}
	rawIR, err := irHost.GetSceneIR("elisa_live_1")
	if err != nil {
		t.Fatalf("nousadapter GetSceneIR: %v", err)
	}
	var gotIR map[string]any
	if err := json.Unmarshal([]byte(rawIR), &gotIR); err != nil {
		t.Fatalf("unmarshal GetSceneIR: %v", err)
	}
	if gotIR["id"] != "elisa_live_1" {
		t.Fatalf("unexpected scene IR id: %v", gotIR["id"])
	}
	patchJSON := `{"expect_rev":1,"author":"agent","ops":[{"op":"set_layout","node_id":"n1","field":"density","value":"compact"}]}`
	patched, err := irHost.ApplyScenePatch("elisa_live_1", patchJSON)
	if err != nil {
		t.Fatalf("nousadapter ApplyScenePatch: %v", err)
	}
	if !strings.Contains(patched, `"compact"`) {
		t.Fatalf("expected patched density compact in response, got: %s", patched)
	}
}

func TestResolveRegistryInsertPlanAllWave36HostKinds(t *testing.T) {
	cases := []struct {
		base     string
		wantCmd  string
		wantKind string
		wantPres string
	}{
		// timer presets
		{"proportional_timeline", "block.insert", "timer", "proportional_timeline"},
		{"thermocycler", "block.insert", "timer", "thermocycler"},
		{"schedule_calendar", "block.insert", "timer", "schedule_calendar"},
		// attachment presets
		{"image_compare", "block.insert", "attachment", "image_compare"},
		{"wb_membrane_cut", "block.insert", "attachment", "wb_membrane_cut"},
		{"quantitative_canvas", "block.insert", "attachment", "quantitative_canvas"},
		// subflow / checklist / figure presets
		{"workflow_dag", "block.insert", "subflow", "workflow_dag"},
		{"qc_gate", "block.insert", "checklist", "qc_gate"},
		{"conceptual_schematic", "block.insert", "figure", "conceptual_schematic"},
		// plate presets
		{"slide_rack", "plate.create", "", "slide_rack"},
		{"gel_lanes", "plate.create", "", "gel_lanes"},
		{"cryo_box", "plate.create", "", "cryo_box"},
		{"culture_dish", "plate.create", "", "culture_dish"},
		{"animal_cage", "plate.create", "", "animal_cage"},
		// data_table presets
		{"allocation_matrix", "block.insert", "data_table", "allocation_matrix"},
		{"factorial_matrix", "block.insert", "data_table", "factorial_matrix"},
		{"aliquot_transfer", "block.insert", "data_table", "aliquot_transfer"},
		{"group_compare", "block.insert", "data_table", "group_compare"},
		{"randomization_blinding", "block.insert", "data_table", "randomization_blinding"},
		{"reagent_budget", "block.insert", "data_table", "reagent_budget"},
		{"multilayer_stack", "block.insert", "data_table", "multilayer_stack"},
		// calculator presets
		{"centrifuge_calc", "block.insert", "calculator", "centrifuge_calc"},
		{"molarity_calc", "block.insert", "calculator", "molarity_calc"},
		{"group_mastermix", "block.insert", "calculator", "group_mastermix"},
	}

	reg := vizreg.DefaultRegistry()
	baseDoc := "# Wave 3-6 Host Mapping Verification\n\n"
	for _, tc := range cases {
		tc := tc
		customID := "custom_w36_" + tc.base
		fork, err := reg.ForkFromL3(tc.base, customID, "自定义 "+tc.base, nil)
		if err != nil {
			t.Fatalf("ForkFromL3(%s): %v", tc.base, err)
		}
		if err := reg.RegisterCustom(fork); err != nil {
			t.Fatalf("RegisterCustom(%s): %v", customID, err)
		}
		t.Cleanup(func() { _ = reg.UnregisterCustom(customID) })

		plan, ok := resolveRegistryInsertPlan(customID)
		if !ok {
			t.Fatalf("resolveRegistryInsertPlan(%s) returned handled=false", customID)
		}
		if plan.Op.CommandID != tc.wantCmd {
			t.Fatalf("%s: CommandID = %q, want %q", tc.base, plan.Op.CommandID, tc.wantCmd)
		}
		if tc.wantKind != "" && plan.Op.Args["kind"] != tc.wantKind {
			t.Fatalf("%s: Args[kind] = %v, want %q", tc.base, plan.Op.Args["kind"], tc.wantKind)
		}
		if plan.Op.Args["preset"] != tc.wantPres {
			t.Fatalf("%s: Args[preset] = %v, want %q", tc.base, plan.Op.Args["preset"], tc.wantPres)
		}

		// Execute real astercmd insertion + directive annotation and confirm asterdoc.Parse succeeds.
		res := astercmd.ExecuteBatch(baseDoc, astercmd.BatchRequest{
			Mode:        astercmd.ModeEdit,
			PlateFormat: 96,
			ExcessPct:   10,
			Operations:  []astercmd.Operation{plan.Op},
		})
		if !res.OK {
			t.Fatalf("%s: astercmd.ExecuteBatch failed: %+v", tc.base, res.Error)
		}
		annotated := applyInsertDirectives(res.NextSource, res.AffectedIDs[0], plan.Directives)
		if _, err := asterdoc.Parse(annotated); err != nil {
			t.Fatalf("%s: asterdoc.Parse failed after insert+directives: %v\n%s", tc.base, err, annotated)
		}
	}
}

func TestAuthoringStepNestedDirectivesLayoutAndUpgrade(t *testing.T) {
	vaultRoot := t.TempDir()
	a, sh := newWiredFSMTestApp(t, vaultRoot)

	customID := "custom_nested_timer_test"
	t.Cleanup(func() { _ = vizreg.DefaultRegistry().UnregisterCustom(customID) })

	v1Def := &ir.ComponentDef{
		ID:      customID,
		Version: 1,
		Origin:  ir.OriginCustom,
		Tier:    ir.TierL2,
		Title:   "嵌套计时器",
		Defaults: map[string]any{
			"title": "嵌套计时器 v1",
		},
	}
	if err := a.vault.SaveCustomComponent(v1Def); err != nil {
		t.Fatalf("SaveCustomComponent v1: %v", err)
	}
	v1Loaded, err := a.vault.LoadCustomComponent(customID)
	if err != nil {
		t.Fatalf("LoadCustomComponent v1: %v", err)
	}
	if err := vizreg.DefaultRegistry().RegisterCustom(v1Loaded); err != nil {
		t.Fatalf("RegisterCustom v1: %v", err)
	}

	relPath := "2026-12-20-nested-step.asterml"
	src := "# 步骤嵌套测试\n\n" +
		"```asterlab\n" +
		"kind: step\n" +
		"id: step-nest-1\n" +
		"schema: 1\n" +
		"title: 孵育阶段\n" +
		"blocks:\n" +
		"  # @custom_def: custom_nested_timer_test@1\n" +
		"  - kind: timer\n" +
		"    id: blk-nest-timer\n" +
		"    schema: 1\n" +
		"    title: 嵌套计时器 v1\n" +
		"    mode: countdown\n" +
		"    duration:\n" +
		"      value: 15\n" +
		"      unit: min\n" +
		"  - kind: prose\n" +
		"    id: blk-nest-note\n" +
		"    schema: 1\n" +
		"    body: 保持恒温。\n" +
		"```\n"
	if err := os.WriteFile(a.vault.AbsPath(relPath), []byte(src), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	a.openVaultFileInActivePane(relPath, "步骤嵌套测试")
	ld := a.activeLiveDoc()
	if ld == nil {
		t.Fatalf("expected activeLiveDoc non-nil")
	}

	applyLive := func(next string) {
		if err := ld.ApplyEdit(next); err != nil {
			t.Fatalf("applyLive: %v", err)
		}
		_ = ld.Flush()
	}

	a.openLiveModuleInspector(relPath, ld, nil, "blk-nest-timer", "timer", false, applyLive)
	st := sh.InspectorState()
	if st == nil || st.Target == nil || st.Target.DefID != customID || st.Target.DefVersion != 1 {
		t.Fatalf("expected nested block bound to %s@1, got %+v", customID, st)
	}

	// Density + full-width layout directives on step-nested block must succeed and round-trip Parse.
	st.Callbacks.OnSetLayout("blk-nest-timer", "compact", "full")
	if _, err := asterdoc.Parse(ld.Source); err != nil {
		t.Fatalf("Parse after nested layout directives: %v\n%s", err, ld.Source)
	}
	if got := asterdoc.ReadModuleDirectiveFromSource(ld.Source, "blk-nest-timer", "density"); got != "small" {
		t.Fatalf("expected nested density directive small, got %q\n%s", got, ld.Source)
	}
	if got := asterdoc.ReadModuleDirectiveFromSource(ld.Source, "blk-nest-timer", "layout"); got != "full" {
		t.Fatalf("expected nested layout directive full, got %q\n%s", got, ld.Source)
	}
	// Sibling nested block must NOT inherit blk-nest-timer's directives.
	if got := asterdoc.ReadModuleDirectiveFromSource(ld.Source, "blk-nest-note", "density"); got != "" {
		t.Fatalf("sibling nested block must not inherit density directive, got %q", got)
	}

	// Save v2 with a newly added valid default (`anchor: "step-nest-1"`) and updated default title, then upgrade nested block.
	v2Def := v1Loaded.Clone()
	v2Def.Defaults["title"] = "嵌套计时器 v2"
	v2Def.Defaults["anchor"] = "step-nest-1"
	if err := a.vault.SaveCustomComponent(v2Def); err != nil {
		t.Fatalf("SaveCustomComponent v2: %v", err)
	}
	v2Loaded, err := a.vault.LoadCustomComponent(customID)
	if err != nil {
		t.Fatalf("LoadCustomComponent v2: %v", err)
	}
	if err := vizreg.DefaultRegistry().RegisterCustom(v2Loaded); err != nil {
		t.Fatalf("RegisterCustom v2: %v", err)
	}

	st.Callbacks.OnUpgradeVersion("blk-nest-timer", 2)
	if _, err := asterdoc.Parse(ld.Source); err != nil {
		t.Fatalf("Parse after nested upgrade: %v\n%s", err, ld.Source)
	}
	if got := asterdoc.ReadModuleDirectiveFromSource(ld.Source, "blk-nest-timer", "custom_def"); got != customID+"@2" {
		t.Fatalf("expected nested custom_def upgraded to @2, got %q\n%s", got, ld.Source)
	}
	if got := asterdoc.ReadModuleDirectiveFromSource(ld.Source, "blk-nest-timer", "density"); got != "small" {
		t.Fatalf("expected nested density directive preserved across upgrade, got %q\n%s", got, ld.Source)
	}
	if !strings.Contains(ld.Source, "嵌套计时器 v2") || !strings.Contains(ld.Source, "anchor: step-nest-1") {
		t.Fatalf("expected nested upgrade to merge new defaults via block.update:\n%s", ld.Source)
	}

	// Reopen Inspector on nested block -> sees v2, compact density, full width.
	sh.SetInspectorState(nil)
	a.openLiveModuleInspector(relPath, ld, nil, "blk-nest-timer", "timer", false, applyLive)
	reopened := sh.InspectorState()
	if reopened == nil || reopened.Target == nil || reopened.Target.DefVersion != 2 || reopened.Target.Density != "compact" || reopened.Target.WidthMode != "full" {
		t.Fatalf("unexpected reopened nested InspectorTarget: %+v", reopened)
	}
}

func TestAuthoringSaveCustomWritesDirectiveAndSlotPersistenceE2E(t *testing.T) {
	vaultRoot := t.TempDir()
	a, sh := newWiredFSMTestApp(t, vaultRoot)

	customID := "custom_plate_save_bind_e2e"
	t.Cleanup(func() { _ = vizreg.DefaultRegistry().UnregisterCustom(customID) })

	relPath := "2026-12-21-save-bind-slots.asterml"
	baseRes := astercmd.ExecuteBatch("# 保存绑定与插槽持久化测试\n\n", astercmd.BatchRequest{
		Mode:        astercmd.ModeEdit,
		PlateFormat: 96,
		ExcessPct:   10,
		Operations: []astercmd.Operation{{
			CommandID: "plate.create",
			Args:      map[string]any{"title": "原始 96 孔板", "format": 96},
		}},
	})
	if !baseRes.OK || len(baseRes.AffectedIDs) == 0 {
		t.Fatalf("seed plate.create failed: %+v", baseRes.Error)
	}
	plateID := baseRes.AffectedIDs[0]
	if err := os.WriteFile(a.vault.AbsPath(relPath), []byte(baseRes.NextSource), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	a.openVaultFileInActivePane(relPath, "保存绑定与插槽持久化测试")
	ld := a.activeLiveDoc()
	if ld == nil {
		t.Fatalf("expected activeLiveDoc non-nil")
	}
	applyLive := func(next string) {
		if err := ld.ApplyEdit(next); err != nil {
			t.Fatalf("applyLive: %v", err)
		}
		_ = ld.Flush()
	}

	// Open Inspector on an unlinked built-in plate module.
	a.openLiveModuleInspector(relPath, ld, nil, plateID, "plate", false, applyLive)
	st := sh.InspectorState()
	if st == nil || st.Callbacks.OnSaveCustom == nil || st.Callbacks.OnSetStructure == nil {
		t.Fatalf("expected OnSaveCustom and OnSetStructure wired")
	}

	// 1. P0-7: OnSaveCustom MUST write `# @custom_def: <id>@<version>` into `.asterml`.
	fork, err := vizreg.DefaultRegistry().ForkFromL3("plate", customID, "我的 96 孔板", nil)
	if err != nil {
		t.Fatalf("ForkFromL3: %v", err)
	}
	if err := a.vault.SaveCustomComponent(fork); err != nil {
		t.Fatalf("SaveCustomComponent v1: %v", err)
	}
	savedV1, err := a.vault.LoadCustomComponent(customID)
	if err != nil {
		t.Fatalf("LoadCustomComponent v1: %v", err)
	}
	if err := vizreg.DefaultRegistry().RegisterCustom(savedV1); err != nil {
		t.Fatalf("RegisterCustom v1: %v", err)
	}
	st.Callbacks.OnSaveCustom(savedV1)

	diskBytes, err := os.ReadFile(a.vault.AbsPath(relPath))
	if err != nil {
		t.Fatalf("ReadFile after OnSaveCustom: %v", err)
	}
	if !strings.Contains(string(diskBytes), "# @custom_def: "+customID+"@1") {
		t.Fatalf("expected # @custom_def: %s@1 persisted in .asterml after OnSaveCustom, got:\n%s", customID, string(diskBytes))
	}

	// Publish v2 and verify reopening Inspector stays bound to v1 (so the upgrade banner appears).
	v2 := savedV1.Clone()
	v2.Title = "我的 96 孔板 v2"
	if err := a.vault.SaveCustomComponent(v2); err != nil {
		t.Fatalf("SaveCustomComponent v2: %v", err)
	}
	savedV2, err := a.vault.LoadCustomComponent(customID)
	if err != nil || savedV2.Version != 2 {
		t.Fatalf("expected v2 saved, err=%v def=%+v", err, savedV2)
	}
	if err := vizreg.DefaultRegistry().RegisterCustom(savedV2); err != nil {
		t.Fatalf("RegisterCustom v2: %v", err)
	}

	// 2. P0-6: OnSetStructure persists `# @slots:` into `.asterml` and survives reopen.
	if err := st.Callbacks.OnSetStructure(plateID, map[string][]string{"annotations": {"badge", "metric"}}); err != nil {
		t.Fatalf("OnSetStructure persist: %v", err)
	}
	diskBytes, err = os.ReadFile(a.vault.AbsPath(relPath))
	if err != nil {
		t.Fatalf("ReadFile after OnSetStructure: %v", err)
	}
	if !strings.Contains(string(diskBytes), "# @slots:") {
		t.Fatalf("expected # @slots: directive persisted in .asterml, got:\n%s", string(diskBytes))
	}

	// Reopen Inspector cleanly and verify both custom_def v1 binding AND slot structure survived.
	sh.SetInspectorState(nil)
	a.openLiveModuleInspector(relPath, ld, nil, plateID, "plate", false, applyLive)
	reopened := sh.InspectorState()
	if reopened == nil || reopened.Target == nil {
		t.Fatalf("expected reopened InspectorTarget")
	}
	if reopened.Target.DefID != customID || reopened.Target.DefVersion != 1 {
		t.Fatalf("expected reopened target bound to %s@1 for upgrade banner, got %s@%d", customID, reopened.Target.DefID, reopened.Target.DefVersion)
	}
	gotSlots := reopened.Target.SlotChildren["annotations"]
	if len(gotSlots) != 2 || gotSlots[0] != "badge" || gotSlots[1] != "metric" {
		t.Fatalf("expected reopened slot structure [badge metric], got %v", reopened.Target.SlotChildren)
	}

	// Clearing slots removes `# @slots:` directive cleanly.
	if err := reopened.Callbacks.OnSetStructure(plateID, nil); err != nil {
		t.Fatalf("OnSetStructure clear: %v", err)
	}
	if strings.Contains(ld.Source, "# @slots:") {
		t.Fatalf("expected # @slots: cleared when empty:\n%s", ld.Source)
	}
}
