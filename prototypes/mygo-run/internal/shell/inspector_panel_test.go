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

	// 3. Save as custom component persists into Vault .asterlab/components/ and registers in DefaultRegistry.
	if err := tt.Click("保存为我的组件"); err != nil {
		t.Fatalf("click 保存为我的组件: %v", err)
	}
	tt.Frame()
	if gotSaved == nil {
		t.Fatalf("expected OnSaveCustom callback fired (lastErr=%q)", sh.InspectorState().LastError)
	}
	saveID = gotSaved.ID
	if _, err := v.LoadCustomComponent(gotSaved.ID); err != nil {
		t.Fatalf("expected saved custom component in vault %s: %v", filepath.Join(v.ComponentsDir(), gotSaved.ID+".json"), err)
	}
	if _, ok := registry.DefaultRegistry().Get(gotSaved.ID); !ok {
		t.Fatalf("expected saved custom component %q registered in DefaultRegistry", gotSaved.ID)
	}

	// 4. Fork L3 component.
	if err := tt.Click("派生为自定义组合组件"); err != nil {
		t.Fatalf("click 派生为自定义组合组件: %v", err)
	}
	tt.Frame()
	if gotForked == nil {
		t.Fatalf("expected OnForkCustom callback fired (lastErr=%q)", sh.InspectorState().LastError)
	}
	customID = gotForked.ID
	if gotForked.BaseL3Ref != "plate" || gotForked.Origin != ir.OriginCustom {
		t.Fatalf("unexpected forked def: %+v", gotForked)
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
