package shell

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/LLLin000/AsterCore/asterviz/registry"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/vault"
)

func TestNousLiveDocProviderNilSafeAndWired(t *testing.T) {
	sh := &Shell{VaultPathInput: t.TempDir()}

	// Without active tab or provider, LiveDoc must be nil-safe.
	if got := sh.nousDocProvider().LiveDoc(); got != nil {
		t.Fatalf("expected nil LiveDoc when no tab is open, got %v", got)
	}

	ld := &vault.LiveDocument{RelPath: "exp/demo.asterml", Source: "# Demo"}
	sh.SetNousLiveDocProvider(func() *vault.LiveDocument { return ld })

	// Still nil when no file tab is active (EnsureTabs opens Home tab; clear RootPane first to verify true nil-tab safety).
	if got := sh.nousDocProvider().LiveDoc(); got != nil {
		t.Fatalf("expected nil LiveDoc with no active tab even when provider set")
	}

	// Open a file tab and confirm LiveDoc connects directly.
	sh.EnsureTabs()
	sh.OpenFileInPane("", "exp/demo.asterml", "Demo", ModeEdit, false)
	if got := sh.nousDocProvider().LiveDoc(); got != ld {
		t.Fatalf("expected wired LiveDoc pointer, got %v", got)
	}
}

func TestInspectorAllFiveActionsAndL3Fork(t *testing.T) {
	tmpVault := t.TempDir()
	v, err := vault.Open(tmpVault)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	customID := "custom_insp_fork_test_v1"
	saveID := "custom_insp_node_a_save"
	t.Cleanup(func() {
		_ = registry.DefaultRegistry().UnregisterCustom(customID)
		_ = registry.DefaultRegistry().UnregisterCustom(saveID)
	})

	var (
		gotLayoutDensity string
		gotLayoutWidth   string
		gotAskAI         string
		gotSaved         *ir.ComponentDef
		gotForked        *ir.ComponentDef
	)

	sh := &Shell{
		VaultPathInput: tmpVault,
		Toasts:         nil,
	}
	sh.EnsureTabs()
	sh.OpenInspector(&InspectorTarget{
		NodeID:     "insp_node_a",
		DefID:      "plate",
		DefVersion: 1,
		Title:      "96 孔实验板",
		Origin:     ir.OriginBuiltin,
		Tier:       ir.TierL3,
		Density:    "body",
		WidthMode:  "auto",
		Props: map[string]any{
			"title": "96 孔实验板",
		},
	}, InspectorCallbacks{
		OnSetLayout: func(nodeID, density, widthMode string) {
			gotLayoutDensity = density
			gotLayoutWidth = widthMode
		},
		OnAskAI: func(prompt string) {
			gotAskAI = prompt
			sh.BindNousSelection(prompt, true)
		},
		OnSaveCustom: func(def *ir.ComponentDef) {
			gotSaved = def
		},
		OnForkCustom: func(def *ir.ComponentDef) {
			gotForked = def
		},
	})

	if !sh.RightOpen || sh.RightTab != RightTabInspector {
		t.Fatalf("expected right drawer open on RightTabInspector (%d), got open=%v tab=%d", RightTabInspector, sh.RightOpen, sh.RightTab)
	}

	tt := ui.NewTester(func() {
		sh.withHost(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			tok := theme.GetTokens(c.Theme())
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing12))).Children(func() {
					sh.renderDrawerInspector(tok)
				})
			})
		})
	}, 420, 900)
	tt.Frame()

	joined := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"编辑参数", "编辑布局", "编辑内部结构", "让 AI 修改", "保存为我的组件"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing action %q in Inspector texts: %q", want, joined)
		}
	}

	// 1. Switch to layout section and change density + width.
	if err := tt.Click("编辑布局"); err != nil {
		t.Fatalf("click 编辑布局: %v", err)
	}
	tt.Frame()
	if sh.InspectorState().Section != "layout" {
		t.Fatalf("expected Section=layout after click, got %q", sh.InspectorState().Section)
	}
	if err := tt.Click("compact"); err != nil {
		t.Fatalf("click compact: %v", err)
	}
	tt.Frame()
	if err := tt.Click("整行"); err != nil {
		t.Fatalf("click 整行: %v", err)
	}
	tt.Frame()
	if gotLayoutDensity != "compact" || gotLayoutWidth != "full" {
		t.Fatalf("expected layout compact/full, got %q/%q", gotLayoutDensity, gotLayoutWidth)
	}

	// 2. Switch to structure section -> L3 module must forbid silent detach and offer fork.
	if err := tt.Click("编辑内部结构"); err != nil {
		t.Fatalf("click 编辑内部结构: %v", err)
	}
	tt.Frame()
	structText := strings.Join(tt.Texts(), " ")
	if !strings.Contains(structText, "派生为自定义组合组件") {
		t.Fatalf("expected L3 fork CTA in structure section, got %q", structText)
	}

	// 3. Fork L3 component -> persists once at v1, pushes ONE toast, and updates target to custom.
	if err := tt.Click("派生为自定义组合组件"); err != nil {
		t.Fatalf("click 派生为自定义组合组件: %v", err)
	}
	tt.Frame()
	if gotForked == nil {
		t.Fatalf("expected OnForkCustom callback fired (lastErr=%q)", sh.InspectorState().LastError)
	}
	customID = gotForked.ID
	if gotForked.BaseL3Ref != "plate" || gotForked.Origin != ir.OriginCustom || gotForked.Version != 1 {
		t.Fatalf("unexpected forked def: %+v", gotForked)
	}
	if sh.Toasts == nil || sh.Toasts.Len() != 1 {
		t.Fatalf("expected exactly 1 toast after fork, got %v", sh.Toasts)
	}
	if sh.InspectorState().Target.DefID != gotForked.ID || sh.InspectorState().Target.Origin != ir.OriginCustom || sh.InspectorState().Target.DefVersion != 1 {
		t.Fatalf("expected target updated to forked custom v1, got %+v", sh.InspectorState().Target)
	}

	// 4. Save as custom component on the forked custom def -> single save bumps v1 -> v2 and pushes ONE toast.
	if err := tt.Click("保存为我的组件"); err != nil {
		t.Fatalf("click 保存为我的组件: %v", err)
	}
	tt.Frame()
	if gotSaved == nil {
		t.Fatalf("expected OnSaveCustom callback fired (lastErr=%q)", sh.InspectorState().LastError)
	}
	saveID = gotSaved.ID
	if gotSaved.Version != 2 {
		t.Fatalf("expected single save to bump v1->v2 without double bump, got v%d", gotSaved.Version)
	}
	if sh.Toasts == nil || sh.Toasts.Len() != 2 {
		t.Fatalf("expected exactly 1 additional toast after save (total 2), got %v", sh.Toasts)
	}
	loadedSaved, err := v.LoadCustomComponent(gotSaved.ID)
	if err != nil {
		t.Fatalf("expected saved custom component in vault %s: %v", filepath.Join(v.ComponentsDir(), gotSaved.ID+".json"), err)
	}
	if loadedSaved.Version != 2 {
		t.Fatalf("expected vault persisted version 2, got %d", loadedSaved.Version)
	}
	if _, ok := registry.DefaultRegistry().Get(gotSaved.ID); !ok {
		t.Fatalf("expected saved custom component %q registered in DefaultRegistry", gotSaved.ID)
	}

	// 5. Ask AI pre-binds selection and switches RightTab to AsterNous (index 3).
	if err := tt.Click("让 AI 修改"); err != nil {
		t.Fatalf("click 让 AI 修改: %v", err)
	}
	tt.Frame()
	if sh.RightTab != 3 || !sh.RightOpen {
		t.Fatalf("expected RightTab=3 (AsterNous) open after 让 AI 修改, got open=%v tab=%d", sh.RightOpen, sh.RightTab)
	}
	if gotAskAI == "" || sh.nousDocProvider().ActiveSelection() == "" {
		t.Fatalf("expected selection bound for AI turn, callback=%q provider=%q", gotAskAI, sh.nousDocProvider().ActiveSelection())
	}
}

func TestInspectorVersionUpgradeBanner(t *testing.T) {
	tmpVault := t.TempDir()
	v, err := vault.Open(tmpVault)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	id := "custom_upgrade_banner_test"
	t.Cleanup(func() { _ = registry.DefaultRegistry().UnregisterCustom(id) })

	def := &ir.ComponentDef{
		ID:     id,
		Title:  "升级测试卡",
		Tier:   ir.TierL3,
		Origin: ir.OriginCustom,
	}
	if err := v.SaveCustomComponent(def); err != nil {
		t.Fatalf("save v1: %v", err)
	}
	def.Title = "升级测试卡 v2"
	if err := v.SaveCustomComponent(def); err != nil {
		t.Fatalf("save v2: %v", err)
	}

	var upgradedTo int
	sh := &Shell{VaultPathInput: tmpVault}
	sh.OpenInspector(&InspectorTarget{
		NodeID:     "node_up_1",
		DefID:      id,
		DefVersion: 1,
		Title:      "升级测试卡",
		Origin:     ir.OriginCustom,
		Tier:       ir.TierL3,
	}, InspectorCallbacks{
		OnUpgradeVersion: func(nodeID string, targetVersion int) {
			upgradedTo = targetVersion
		},
	})

	tt := ui.NewTester(func() {
		sh.withHost(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			tok := theme.GetTokens(c.Theme())
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing12))).Children(func() {
					sh.renderDrawerInspector(tok)
				})
			})
		})
	}, 420, 900)
	tt.Frame()

	joined := strings.Join(tt.Texts(), " ")
	if !strings.Contains(joined, "升级到新版") || !strings.Contains(joined, "v2") {
		t.Fatalf("expected version upgrade banner for v2, got %q", joined)
	}
	if err := tt.Click("升级到新版"); err != nil {
		t.Fatalf("click 升级到新版: %v", err)
	}
	tt.Frame()
	if upgradedTo != 2 || sh.InspectorState().Target.DefVersion != 2 {
		t.Fatalf("expected upgrade to v2, callback=%d target=%d", upgradedTo, sh.InspectorState().Target.DefVersion)
	}
	if sh.Toasts == nil || sh.Toasts.Len() != 1 {
		t.Fatalf("expected exactly 1 toast on upgrade, got %v", sh.Toasts)
	}
}

func TestInspectorEditableNumberStringAndSchemalessProps(t *testing.T) {
	tmpVault := t.TempDir()
	v, err := vault.Open(tmpVault)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	defID := "custom_editable_params_test"
	t.Cleanup(func() { _ = registry.DefaultRegistry().UnregisterCustom(defID) })

	minWave := 200.0
	def := &ir.ComponentDef{
		ID:     defID,
		Title:  "可编辑参数组件",
		Tier:   ir.TierL3,
		Origin: ir.OriginCustom,
		PropsSchema: []ir.PropSpec{
			{Name: "title", Label: "标题", Type: ir.PropString, Default: "初始标题", Mutability: ir.MutabilityParamEditable},
			{Name: "wavelength_nm", Label: "波长", Type: ir.PropNumber, Unit: "nm", Min: &minWave, Default: 450, Mutability: ir.MutabilityParamEditable},
			{Name: "format", Label: "规格", Type: ir.PropNumber, Default: 96, Mutability: ir.MutabilityScientificLocked},
		},
		LockedFields: []string{"format"},
	}
	if err := v.SaveCustomComponent(def); err != nil {
		t.Fatalf("SaveCustomComponent: %v", err)
	}

	gotProps := map[string]any{}
	sh := &Shell{VaultPathInput: tmpVault}
	sh.OpenInspector(&InspectorTarget{
		NodeID:     "node_edit_1",
		DefID:      defID,
		DefVersion: 1,
		Title:      "初始标题",
		Origin:     ir.OriginCustom,
		Tier:       ir.TierL3,
		Props: map[string]any{
			"title":         "初始标题",
			"wavelength_nm": 450,
			"format":        96,
		},
	}, InspectorCallbacks{
		OnSetProp: func(nodeID, propName string, value any) {
			gotProps[propName] = value
		},
	})

	tt := ui.NewTester(func() {
		sh.withHost(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			tok := theme.GetTokens(c.Theme())
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing12))).Children(func() {
					sh.renderDrawerInspector(tok)
				})
			})
		})
	}, 420, 900)
	tt.Frame()

	// Locked field must show 已保护 and have no Apply button.
	if !strings.Contains(strings.Join(tt.Texts(), " "), "已保护") {
		t.Fatalf("expected locked badge 已保护 in texts: %v", tt.Texts())
	}
	if err := tt.Click("应用 规格"); err == nil {
		t.Fatalf("locked field 规格 must not expose an apply button")
	}

	// Edit PropString ("title") via TextBox + Apply button.
	if err := tt.Click("标题"); err != nil {
		t.Fatalf("focus 标题 TextBox: %v", err)
	}
	tt.Frame()
	sh.signalPool().String("insp-prop-node_edit_1-title", nil).Set("新实验标题")
	tt.Frame()
	if err := tt.Click("应用 标题"); err != nil {
		t.Fatalf("click 应用 标题: %v", err)
	}
	tt.Frame()
	if gotProps["title"] != "新实验标题" || sh.InspectorState().Target.Props["title"] != "新实验标题" {
		t.Fatalf("expected updated string prop, callback=%v target=%v", gotProps["title"], sh.InspectorState().Target.Props["title"])
	}

	// Edit PropNumber ("wavelength_nm") with decimal value via TextBox + Enter (OnSubmit).
	sh.signalPool().String("insp-prop-node_edit_1-wavelength_nm", nil).Set("540.5")
	tt.Frame()
	if err := tt.Click("应用 波长"); err != nil {
		t.Fatalf("click 应用 波长: %v", err)
	}
	tt.Frame()
	if gotProps["wavelength_nm"] != 540.5 || sh.InspectorState().Target.Props["wavelength_nm"] != 540.5 {
		t.Fatalf("expected updated float64 prop 540.5, callback=%#v target=%#v", gotProps["wavelength_nm"], sh.InspectorState().Target.Props["wavelength_nm"])
	}

	// Edit PropNumber with integer value -> parses as int.
	sh.signalPool().String("insp-prop-node_edit_1-wavelength_nm", nil).Set("600")
	tt.Frame()
	if err := tt.Click("应用 波长"); err != nil {
		t.Fatalf("click 应用 波长 int: %v", err)
	}
	tt.Frame()
	if gotProps["wavelength_nm"] != 600 {
		t.Fatalf("expected updated int prop 600, got %#v", gotProps["wavelength_nm"])
	}

	// Invalid number -> sets LastError and does not overwrite committed prop.
	sh.signalPool().String("insp-prop-node_edit_1-wavelength_nm", nil).Set("abc")
	tt.Frame()
	if err := tt.Click("应用 波长"); err != nil {
		t.Fatalf("click 应用 波长 invalid: %v", err)
	}
	tt.Frame()
	if sh.InspectorState().LastError == "" || gotProps["wavelength_nm"] != 600 {
		t.Fatalf("expected LastError on invalid number without overwriting 600, err=%q prop=%#v", sh.InspectorState().LastError, gotProps["wavelength_nm"])
	}

	// Schema-less fallback: primitive string/number/bool are editable, while kind/id/schema and nested maps/slices are skipped.
	gotSchemaless := map[string]any{}
	sh.OpenInspector(&InspectorTarget{
		NodeID:     "node_schemaless_1",
		DefID:      "unknown_custom_no_schema",
		DefVersion: 1,
		Title:      "无 Schema 组件",
		Origin:     ir.OriginCustom,
		Tier:       ir.TierL2,
		Props: map[string]any{
			"kind":    "param_table",
			"id":      "node_schemaless_1",
			"schema":  1,
			"note":    "旧备注",
			"repeats": 3,
			"enabled": false,
			"nested":  map[string]any{"x": 1},
			"items":   []any{"a", "b"},
		},
	}, InspectorCallbacks{
		OnSetProp: func(nodeID, propName string, value any) {
			gotSchemaless[propName] = value
		},
	})
	tt.Frame()

	schemalessTexts := strings.Join(tt.Texts(), " ")
	for _, hidden := range []string{"nested", "items"} {
		if strings.Contains(schemalessTexts, hidden) {
			t.Fatalf("schema-less fallback must skip complex key %q, got texts: %v", hidden, tt.Texts())
		}
	}
	sh.signalPool().String("insp-prop-node_schemaless_1-note", nil).Set("新备注")
	sh.signalPool().String("insp-prop-node_schemaless_1-repeats", nil).Set("5")
	tt.Frame()
	if err := tt.Click("应用 note"); err != nil {
		t.Fatalf("click 应用 note: %v", err)
	}
	tt.Frame()
	if err := tt.Click("应用 repeats"); err != nil {
		t.Fatalf("click 应用 repeats: %v", err)
	}
	tt.Frame()
	if err := tt.Click("已关闭"); err != nil {
		t.Fatalf("click bool toggle 已关闭: %v", err)
	}
	tt.Frame()
	if gotSchemaless["note"] != "新备注" || gotSchemaless["repeats"] != 5 || gotSchemaless["enabled"] != true {
		t.Fatalf("unexpected schemaless callback props: %#v", gotSchemaless)
	}
}

func TestInspectorStructureSlotAddReorderRemoveAndPersist(t *testing.T) {
	tmpVault := t.TempDir()
	v, err := vault.Open(tmpVault)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	defID := "custom_slot_struct_test"
	t.Cleanup(func() { _ = registry.DefaultRegistry().UnregisterCustom(defID) })

	def := &ir.ComponentDef{
		ID:     defID,
		Title:  "插槽编辑测试",
		Tier:   ir.TierL3,
		Origin: ir.OriginCustom,
		Slots: []ir.SlotSpec{
			{Name: "annotations", Label: "附加标注", AllowedTypes: []string{"badge", "metric", "text"}, MaxChildren: 4},
		},
	}
	if err := v.SaveCustomComponent(def); err != nil {
		t.Fatalf("SaveCustomComponent: %v", err)
	}

	sh := &Shell{VaultPathInput: tmpVault}
	sh.OpenInspector(&InspectorTarget{
		NodeID:     "node_slot_1",
		DefID:      defID,
		DefVersion: 1,
		Title:      "插槽编辑测试",
		Origin:     ir.OriginCustom,
		Tier:       ir.TierL3,
	})
	sh.InspectorState().Section = "structure"

	tt := ui.NewTester(func() {
		sh.withHost(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			tok := theme.GetTokens(c.Theme())
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing12))).Children(func() {
					sh.renderDrawerInspector(tok)
				})
			})
		})
	}, 420, 900)
	tt.Frame()

	// Add two children: badge, then metric.
	if err := tt.Click("+ 添加子项"); err != nil {
		t.Fatalf("click + 添加子项 (1): %v", err)
	}
	tt.Frame()
	if err := tt.Click("Badge (badge)"); err != nil {
		t.Fatalf("pick badge: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("+ 添加子项"); err != nil {
		t.Fatalf("click + 添加子项 (2): %v", err)
	}
	tt.Frame()
	if err := tt.Click("Metric (metric)"); err != nil {
		t.Fatalf("pick metric: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	got := sh.InspectorState().Target.SlotChildren["annotations"]
	if len(got) != 2 || got[0] != "badge" || got[1] != "metric" {
		t.Fatalf("expected [badge metric], got %v", got)
	}

	// Move metric up -> [metric badge].
	if err := tt.Click("上移 metric"); err != nil {
		t.Fatalf("click 上移 metric: %v", err)
	}
	tt.Frame()
	got = sh.InspectorState().Target.SlotChildren["annotations"]
	if len(got) != 2 || got[0] != "metric" || got[1] != "badge" {
		t.Fatalf("expected [metric badge] after move up, got %v", got)
	}

	// Move metric down -> [badge metric].
	if err := tt.Click("下移 metric"); err != nil {
		t.Fatalf("click 下移 metric: %v", err)
	}
	tt.Frame()
	got = sh.InspectorState().Target.SlotChildren["annotations"]
	if len(got) != 2 || got[0] != "badge" || got[1] != "metric" {
		t.Fatalf("expected [badge metric] after move down, got %v", got)
	}

	// Remove badge -> [metric].
	if err := tt.Click("移除 badge"); err != nil {
		t.Fatalf("click 移除 badge: %v", err)
	}
	tt.Frame()
	got = sh.InspectorState().Target.SlotChildren["annotations"]
	if len(got) != 1 || got[0] != "metric" {
		t.Fatalf("expected [metric] after remove, got %v", got)
	}

	// Save persists slot children into Vault JSON (single bump v1 -> v2, single toast).
	if err := tt.Click("保存为我的组件"); err != nil {
		t.Fatalf("click 保存为我的组件: %v", err)
	}
	tt.Frame()
	if sh.Toasts == nil || sh.Toasts.Len() != 1 {
		t.Fatalf("expected 1 toast after save, got %v", sh.Toasts)
	}
	reloaded, err := v.LoadCustomComponent(defID)
	if err != nil {
		t.Fatalf("LoadCustomComponent: %v", err)
	}
	if reloaded.Version != 2 {
		t.Fatalf("expected single bump v2, got v%d", reloaded.Version)
	}
	rootNode := reloaded.TemplateNodes[reloaded.TemplateRoot]
	if rootNode == nil || len(rootNode.SlotChildren["annotations"]) != 1 || rootNode.SlotChildren["annotations"][0] != "metric" {
		t.Fatalf("expected persisted slot_children annotations=[metric], got root=%+v", rootNode)
	}
}

func TestInspectorSlotStructureCallsOnSetStructureAndRollsBackOnError(t *testing.T) {
	tmpVault := t.TempDir()
	v, err := vault.Open(tmpVault)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	defID := "custom_slot_cb_test"
	t.Cleanup(func() { _ = registry.DefaultRegistry().UnregisterCustom(defID) })
	def := &ir.ComponentDef{
		ID:     defID,
		Title:  "插槽回调测试",
		Tier:   ir.TierL3,
		Origin: ir.OriginCustom,
		Slots: []ir.SlotSpec{
			{Name: "body", Label: "正文插槽", AllowedTypes: []string{"badge", "metric"}, MaxChildren: 4},
		},
	}
	if err := v.SaveCustomComponent(def); err != nil {
		t.Fatalf("SaveCustomComponent: %v", err)
	}

	var calls int
	var lastSlots map[string][]string
	var failNext error

	sh := &Shell{VaultPathInput: tmpVault}
	sh.OpenInspector(&InspectorTarget{
		NodeID:     "node_slot_cb",
		DefID:      defID,
		DefVersion: 1,
		Title:      "插槽回调测试",
		Origin:     ir.OriginCustom,
		Tier:       ir.TierL3,
	}, InspectorCallbacks{
		OnSetStructure: func(moduleID string, slots map[string][]string) error {
			calls++
			if failNext != nil {
				return failNext
			}
			lastSlots = cloneSlotChildren(slots)
			return nil
		},
	})
	sh.InspectorState().Section = "structure"

	tt := ui.NewTester(func() {
		sh.withHost(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			tok := theme.GetTokens(c.Theme())
			ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing12)), style.Gap(float32(tok.Spacing12))).Children(func() {
					sh.renderDrawerInspector(tok)
				})
			})
		})
	}, 420, 900)
	tt.Frame()

	// Add badge -> persists immediately via OnSetStructure.
	if err := tt.Click("+ 添加子项"); err != nil {
		t.Fatalf("click + 添加子项: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Badge (badge)"); err != nil {
		t.Fatalf("pick badge: %v", err)
	}
	tt.Frame()
	if calls != 1 || len(lastSlots["body"]) != 1 || lastSlots["body"][0] != "badge" {
		t.Fatalf("expected OnSetStructure called once with [badge], calls=%d slots=%v", calls, lastSlots)
	}
	if !strings.Contains(sh.InspectorState().LastStatus, "已保存") {
		t.Fatalf("expected saved confirmation status, got %q", sh.InspectorState().LastStatus)
	}

	// Failure rolls back in-memory slot state cleanly.
	failNext = os.ErrPermission
	if err := tt.Click("移除 badge"); err != nil {
		t.Fatalf("click 移除 badge: %v", err)
	}
	tt.Frame()
	if calls != 2 || len(sh.InspectorState().Target.SlotChildren["body"]) != 1 || sh.InspectorState().Target.SlotChildren["body"][0] != "badge" {
		t.Fatalf("expected rollback to [badge] on OnSetStructure error, got %v", sh.InspectorState().Target.SlotChildren["body"])
	}
	if sh.InspectorState().LastError == "" {
		t.Fatalf("expected LastError set on OnSetStructure failure")
	}
}

func TestInspectorAskAIFallbackWithoutCallback(t *testing.T) {
	sh := &Shell{VaultPathInput: t.TempDir()}
	sh.EnsureTabs()
	sh.OpenInspector(&InspectorTarget{
		NodeID:     "node_ai_fb",
		DefID:      "plate",
		DefVersion: 1,
		Title:      "Fallback 板",
		Origin:     ir.OriginBuiltin,
		Tier:       ir.TierL3,
	})

	tt := ui.NewTester(func() {
		sh.withHost(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			tok := theme.GetTokens(c.Theme())
			ui.Column().Style(style.Width(style.Fill), style.Gap(float32(tok.Spacing12))).Children(func() {
				sh.renderDrawerInspector(tok)
			})
		})
	}, 420, 900)
	tt.Frame()

	if err := tt.Click("让 AI 修改"); err != nil {
		t.Fatalf("click 让 AI 修改: %v", err)
	}
	tt.Frame()
	if !sh.RightOpen || sh.RightTab != 3 {
		t.Fatalf("expected fallback to open AsterNous RightTab=3, got open=%v tab=%d", sh.RightOpen, sh.RightTab)
	}
	if !strings.Contains(sh.nousDocProvider().ActiveSelection(), "node_ai_fb") {
		t.Fatalf("expected fallback selection bound, got %q", sh.nousDocProvider().ActiveSelection())
	}
}

func TestExportInspectorScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_INSPECTOR_SHOT_DIR")
	if outDir == "" {
		t.Skip("ASTERLAB_INSPECTOR_SHOT_DIR not set")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	tmpVault := t.TempDir()
	v, err := vault.Open(tmpVault)
	if err != nil {
		t.Fatalf("Open vault: %v", err)
	}

	id := "custom_elisa_plate_shot"
	t.Cleanup(func() { _ = registry.DefaultRegistry().UnregisterCustom(id) })

	fork, err := registry.DefaultRegistry().ForkFromL3("plate", id, "ELISA 96 孔定量板", nil)
	if err != nil {
		t.Fatalf("ForkFromL3: %v", err)
	}
	fork.PropsSchema = []ir.PropSpec{
		{Name: "title", Label: "组件标题", Type: ir.PropString, Default: "ELISA 96 孔定量板", Mutability: ir.MutabilityParamEditable},
		{Name: "format", Label: "孔板规格", Type: ir.PropNumber, Unit: "wells", Default: 96.0, Mutability: ir.MutabilityScientificLocked, Description: "已冻结科学容器规格"},
		{Name: "wavelength_nm", Label: "测定波长", Type: ir.PropNumber, Unit: "nm", Default: 450.0, Mutability: ir.MutabilityParamEditable},
		{Name: "show_legend", Label: "显示图例", Type: ir.PropBool, Default: true, Mutability: ir.MutabilityParamEditable},
	}
	if err := v.SaveCustomComponent(fork); err != nil {
		t.Fatalf("save v1: %v", err)
	}
	fork.Title = "ELISA 96 孔定量板 (v2)"
	if err := v.SaveCustomComponent(fork); err != nil {
		t.Fatalf("save v2: %v", err)
	}

	shots := []struct {
		name   string
		dark   bool
		mobile bool
		w, h   float32
	}{
		{"inspector_desktop_light_1280x820.png", false, false, 1280, 820},
		{"inspector_desktop_dark_1280x820.png", true, false, 1280, 820},
		{"inspector_mobile_light_402x874.png", false, true, 402, 874},
	}

	for _, tc := range shots {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			sh := &Shell{
				VaultPathInput: tmpVault,
				Page:           Design,
				RightOpen:      true,
				RightTab:       RightTabInspector,
				nousStaticOrb:  true,
				Tabs: []WorkspaceTab{{
					ID: "tab-elisa", Title: "ELISA 实验", Kind: TabFile, Mode: ModeEdit,
					FilePath: "exp-elisa.asterml",
				}},
				ActiveTabID: "tab-elisa",
			}
			sh.EnsureTabs()
			sh.OpenInspector(&InspectorTarget{
				NodeID:     "node_elisa_1",
				DefID:      id,
				DefVersion: 1,
				Title:      "ELISA 96 孔定量板",
				Origin:     ir.OriginCustom,
				Tier:       ir.TierL3,
				Density:    "body",
				WidthMode:  "auto",
				Props: map[string]any{
					"title":         "ELISA 96 孔定量板",
					"format":        96,
					"wavelength_nm": 450,
					"show_legend":   true,
				},
			})

			var tt *ui.Tester
			if tc.mobile {
				tt = ui.NewTesterWith(func() {
					sh.withHost(func() {
						c := ui.Current()
						c.SetTheme(theme.LightTheme())
						tok := theme.GetTokens(c.Theme())
						ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.SidebarBackground)).Children(func() {
							sh.rightDrawerBodyOnly(tok)
						})
					})
				}, tc.w, tc.h, ui.TesterOptions{Dark: tc.dark})
			} else {
				tt = ui.NewTesterWith(func() {
					sh.RenderSplitView()
				}, tc.w, tc.h, ui.TesterOptions{Dark: tc.dark})
			}
			theme.SetActiveLook(theme.PresetPaper, false)
			tt.Advance(300 * time.Millisecond)

			img := tt.Image()
			if img == nil {
				t.Fatalf("nil image for %s", tc.name)
			}
			dest := filepath.Join(outDir, tc.name)
			f, err := os.Create(dest)
			if err != nil {
				t.Fatalf("create %s: %v", dest, err)
			}
			if err := png.Encode(f, img); err != nil {
				_ = f.Close()
				t.Fatalf("encode %s: %v", dest, err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("close %s: %v", dest, err)
			}
		})
	}
}
