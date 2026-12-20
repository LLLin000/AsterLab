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
	customDef.Defaults["wavelength_nm"] = 450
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
		!strings.Contains(ld.Source, "# @asterviz_primitive: slider") ||
		!strings.Contains(ld.Source, "# @asterviz_primitive: stat_plot") {
		t.Fatalf("expected custom + L1 + L2 directives persisted in .asterml, got:\n%s", ld.Source)
	}
	if customModID == "" {
		t.Fatalf("inserted custom_elisa_wiring module ID missing")
	}

	// 3. Open live Inspector -> verify Prop write, Layout write, Undo, SaveCustom v2, Upgrade v1->v2, AskAI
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

	// Save v2 of custom component and upgrade instance from v1 -> v2
	v2Def := *loadedDef
	v2Def.Subtitle = "带波长与空白扣除"
	st.Callbacks.OnSaveCustom(&v2Def)
	latestDef, ok := vizreg.DefaultRegistry().Get("custom_elisa_wiring")
	if !ok || latestDef.Version != 2 {
		t.Fatalf("expected bumped custom_elisa_wiring v2, got ok=%v ver=%v", ok, latestDef)
	}
	st.Callbacks.OnUpgradeVersion(customModID, 2)
	if !strings.Contains(ld.Source, "# @custom_def: custom_elisa_wiring@2") {
		t.Fatalf("expected OnUpgradeVersion to update # @custom_def directive to @2:\n%s", ld.Source)
	}

	// Ask AI -> binds selection and opens AsterNous drawer (RightTab == 3)
	st.Callbacks.OnAskAI("请帮我优化 ELISA 96 孔定量板的对照排布")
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
