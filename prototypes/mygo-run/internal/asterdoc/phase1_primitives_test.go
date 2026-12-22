package asterdoc

import (
	"strings"
	"testing"

	"asterlab-mygo-prototype/internal/theme"

	"github.com/egoist/mygo/ui"
)

func TestPhase1CanonicalGroupRoleOptionsUniqueLabels(t *testing.T) {
	if len(canonicalGroupRoleOptions) == 0 {
		t.Fatal("canonicalGroupRoleOptions must not be empty")
	}
	seenLabels := map[string]string{}
	posCount := 0
	negCount := 0
	for _, opt := range canonicalGroupRoleOptions {
		lbl := groupRoleLabel(opt)
		if strings.TrimSpace(lbl) == "" {
			t.Fatalf("role option %q produced empty label", opt)
		}
		if prev, dup := seenLabels[lbl]; dup {
			t.Fatalf("duplicate group role display label %q for %q and %q", lbl, prev, opt)
		}
		seenLabels[lbl] = opt
		if lbl == "阳性对照" {
			posCount++
		}
		if lbl == "阴性对照" {
			negCount++
		}
	}
	if posCount != 1 {
		t.Fatalf("expected 阳性对照 once, got %d (options=%v)", posCount, canonicalGroupRoleOptions)
	}
	if negCount != 1 {
		t.Fatalf("expected 阴性对照 once, got %d (options=%v)", negCount, canonicalGroupRoleOptions)
	}
}

func TestPhase1ParamTableClickOpensEditAndInvalidates(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: Param Click Test",
		"---",
		"",
		"```asterlab",
		"kind: param_table",
		"id: pt-env",
		"schema: 1",
		"title: 环境参数",
		"rows:",
		"  - {key: temp, label: 环境温度, value: 25, unit: \"°C\"}",
		"```",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	view := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		OnChange:    func(string) {},
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		view.Render()
	}, 960, 720)
	tt.Frame()

	// Verify the read-mode parameter button renders before click.
	if _, ok := tt.Find("环境温度 25 °C"); !ok {
		t.Fatalf("expected param_table value button with label '环境温度 25 °C', got texts:\n%s", strings.Join(tt.Texts(), "\n"))
	}
	if _, ok := tt.Find("完成编辑"); ok {
		t.Fatalf("expected inline editor to be closed before clicking value")
	}

	// Clicking the value button must set editingKeyPtr AND call v.invalidate()
	// so the next frame immediately renders inline editing controls.
	if err := tt.Click("环境温度 25 °C"); err != nil {
		t.Fatalf("Click failed: %v", err)
	}
	tt.Frame()

	editPtr := view.ensureWidgetDraft("pt_editing:pt-env", "")
	if *editPtr != "temp" {
		t.Fatalf("expected editing key to be %q after click, got %q", "temp", *editPtr)
	}
	if _, ok := tt.Find("完成编辑"); !ok {
		t.Fatalf("expected clicking param value to invalidate and mount inline editor ('完成编辑' button)")
	}
}

func TestPhase1ComponentBrowserPreservesSearchQueryAcrossRerenders(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: Browser Persistence Test",
		"---",
		"",
		"实验笔记正文。",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	view := &View{
		Doc:                  doc,
		Mode:                 ModeDesign,
		UnifiedLive:          true,
		ComponentBrowserOpen: true,
		Allowed:              map[string]bool{PermDocumentEdit: true},
		OnChange:             func(string) {},
		OnExecuteSlash:       func(SlashCommandItem, string, int) {},
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		view.Render()
	}, 1024, 800)
	tt.Frame()

	if view.componentBrowserState == nil || view.componentBrowserState.Query == nil {
		t.Fatal("expected pooled componentBrowserState to be initialized during render")
	}
	firstPtr := view.componentBrowserState
	view.componentBrowserState.Query.Set("稀释")

	// Trigger a full parent View re-render via invalidate().
	view.invalidate()
	tt.Frame()

	if view.componentBrowserState != firstPtr {
		t.Fatal("expected componentBrowserState pointer to be preserved across parent re-renders")
	}
	if got := view.componentBrowserState.Query.Peek(); got != "稀释" {
		t.Fatalf("expected ComponentBrowserState.Query to remain %q across re-render, got %q", "稀释", got)
	}
}

func TestPhase1ChecklistUniqueIDAndManualCollapseZoomReset(t *testing.T) {
	// Delete chk-2 from [chk-1, chk-2, chk-3] -> next ID must not collide with chk-3.
	items := []map[string]any{
		{"id": "chk-1", "label": "A"},
		{"id": "chk-3", "label": "C"},
	}
	nextID := nextUniqueChecklistID(items)
	if nextID == "chk-3" || nextID == "chk-1" {
		t.Fatalf("nextUniqueChecklistID collided with existing item: got %q", nextID)
	}
	if nextID != "chk-4" {
		t.Fatalf("expected monotonic nextUniqueChecklistID = chk-4, got %q", nextID)
	}

	// Manual step collapse resets docZoomTab so clicking the previously active
	// semantic zoom tab ('全文') re-applies cleanly.
	src := strings.Join([]string{
		"---",
		"title: Zoom Reset Test",
		"---",
		"",
		"#@ 1. 第一步",
		"步骤一正文。",
		"",
		"#@ 2. 第二步",
		"步骤二正文。",
	}, "\n")
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	st := ParseStepTree(src, doc)
	if st == nil || len(st.Roots) < 2 {
		t.Fatalf("expected 2 root steps, got %v", st)
	}
	view := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		docZoomInit: true,
		docZoomTab:  2, // 全文
		OnChange:    func(string) {},
	}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		view.Render()
	}, 960, 720)
	tt.Frame()

	// Manually collapse step 1.
	if err := tt.Click("折叠步骤 " + st.Roots[0].Title); err != nil {
		t.Fatalf("Click fold button failed: %v", err)
	}
	tt.Frame()
	if !view.stepCollapsed[st.Roots[0].ID] {
		t.Fatal("expected step 1 to be collapsed after clicking fold button")
	}

	if view.SemanticZoom() != -1 {
		t.Fatalf("expected SemanticZoom()==-1 after manual collapse, got %d", view.SemanticZoom())
	}

	// Now select '全文' again via SetSemanticZoom(2) — must expand step 1 back out!
	view.SetSemanticZoom(2)
	tt.Frame()
	if view.stepCollapsed[st.Roots[0].ID] {
		t.Fatal("expected SetSemanticZoom(2) after manual collapse to expand step 1")
	}
	if view.SemanticZoom() != 2 {
		t.Fatalf("expected SemanticZoom()==2, got %d", view.SemanticZoom())
	}
}
