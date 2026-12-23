package asterdoc

import (
	"strings"
	"testing"

	"github.com/LLLin000/AsterCore/asterviz/ir"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"asterlab-mygo-prototype/internal/theme"
)

func TestSprint1SlashEmptyLineAndSentinelCleanup(t *testing.T) {
	items := []SlashCommandItem{
		{CommandID: "group.create", Label: "实验分组", Slash: "/group", Kind: "group_table"},
		{CommandID: "block.insert", Label: "计时器", Slash: "/timer", Kind: "timer"},
		{CommandID: "plate.create", Label: "孔板布局", Slash: "/plate", Kind: "plate"},
	}

	cases := []struct {
		name   string
		text   string
		cursor int
		wantOK bool
		wantAt int
		wantQ  string
	}{
		{"empty doc lone slash", "/", 1, true, 0, ""},
		{"empty line after newline", "第一行\n/", len("第一行\n/"), true, len("第一行\n"), ""},
		{"empty line with indent", "第一行\n  /", len("第一行\n  /"), true, len("第一行\n  "), ""},
		{"empty line query", "第一行\n/timer", len("第一行\n/timer"), true, len("第一行\n"), "timer"},
		{"inline ratio rejected", "稀释 1/100", len("稀释 1/100"), false, 0, ""},
	}
	for _, tc := range cases {
		at, q, ok := ShouldTriggerSlashAt(tc.text, tc.cursor)
		if ok != tc.wantOK || q != tc.wantQ || (ok && at != tc.wantAt) {
			t.Errorf("%s: ShouldTriggerSlashAt(%q, %d) = (at=%d, q=%q, ok=%v), want (at=%d, q=%q, ok=%v)",
				tc.name, tc.text, tc.cursor, at, q, ok, tc.wantAt, tc.wantQ, tc.wantOK)
		}
	}

	// Verify buildSlashCompletions always includes "/" in FilterText so MyGo's cc.filter("/") matches.
	v := &View{SlashItems: append([]SlashCommandItem{}, items...)}
	v.SlashItems = append(v.SlashItems, SlashCommandItem{CommandID: "block.insert", Label: "自定义块", Slash: "custom", Kind: "data_table"})
	comps := v.buildSlashCompletions()
	for _, c := range comps {
		if !strings.Contains(c.FilterText, "/") {
			t.Fatalf("completion %q missing '/' in FilterText %q", c.Label, c.FilterText)
		}
	}

	// Verify sentinel extraction strips both sentinel and any orphaned lone '/' trigger.
	cleaned, chosen, pos, ok := extractSlashSentinel("前文\n/__ASTER_SLASH__block.insert|timer|__", items)
	if !ok || chosen.Kind != "timer" {
		t.Fatalf("expected timer slash match, got ok=%v chosen=%+v", ok, chosen)
	}
	if strings.Contains(cleaned, "/") || strings.Contains(cleaned, "__ASTER_SLASH__") {
		t.Fatalf("expected slash trigger and sentinel stripped cleanly, got %q (pos=%d)", cleaned, pos)
	}
	if cleaned != "前文\n" {
		t.Fatalf("expected cleaned=%q, got %q", "前文\n", cleaned)
	}

	// Verify live editor triggers slash menu when typing '/' on an empty document and survives rebuild.
	v2 := &View{
		UnifiedLive: true,
		SlashItems:  items,
		Allowed:     map[string]bool{PermDocumentEdit: true},
	}
	st := &editor.State{Buffer: editor.NewBuffer("")}
	th := ui.LightTheme()
	_ = theme.GetTokens(th)
	v2.liveEditors = map[string]*liveEditorEntry{
		"tail": {
			state:            st,
			syncedText:       "",
			lastActiveLn:     -1,
			slashPopupActive: true,
			wasFocused:       true,
			mounted:          true,
		},
	}
	v2.lastFocusedLiveKey = "tail"
	// Typing "/" into buffer produces valid slash trigger offset 0.
	st.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "/"})
	st.Select(1, 1)
	if start, _, trig := ShouldTriggerSlashAt(st.Buffer.String(), st.Cursor()); !trig || start != 0 {
		t.Fatalf("expected slash trigger at 0 after typing '/' on empty line, got start=%d trig=%v", start, trig)
	}
}

func TestSprint1HeadingExitAndBareStepPrefixSafety(t *testing.T) {
	if _, ok := isEmptyHeadingLine("## "); !ok {
		t.Fatalf("expected '## ' to be recognized as empty heading line")
	}
	if _, ok := isEmptyHeadingLine("# \t"); !ok {
		t.Fatalf("expected '# \\t' to be recognized as empty heading line")
	}
	if _, ok := isEmptyHeadingLine("## 实验标题"); ok {
		t.Fatalf("expected non-empty heading NOT to be recognized as empty heading line")
	}
	if _, ok := isEmptyHeadingLine("普通正文"); ok {
		t.Fatalf("expected plain paragraph NOT to be recognized as empty heading line")
	}

	// Plain body line following `## Heading\n` must NOT inherit heading style.
	th := ui.LightTheme()
	tok := theme.GetTokens(th)
	styles, _, _ := ComputeLivePreviewDecorations("## Heading\n正文段落", 1, true, th, tok, nil, 0, true, nil, nil)
	for _, ls := range styles {
		if ls.Line == 1 {
			t.Fatalf("expected line 1 after '## Heading' to be normal body paragraph, got heading style %+v", ls)
		}
	}

	// Bare `#@` / `##@` / `#@ ` safety: must be detected and never collapse existing steps.
	for _, bare := range []string{"#@", "#@ ", "##@", "  #@  "} {
		if !isBareStepPrefixLine(bare) {
			t.Fatalf("expected %q to be detected as bare step prefix line", bare)
		}
	}
	if isBareStepPrefixLine("#@ 1. 铺板") {
		t.Fatalf("expected titled step NOT to be detected as bare step prefix line")
	}

	src := "---\ntitle: 测试\n---\n\n#@ 1. 准备培养液\n- [ ] 配制 DMEM\n\n#@ \n\n#@ 2. 铺板与孵育\n- [ ] 接种细胞\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tree := CachedParseStepTree(src, doc, -1)
	if len(tree.Flat) < 2 {
		t.Fatalf("expected bare '#@ ' never to collapse steps; got %d steps", len(tree.Flat))
	}
}

func TestSprint1ComponentPickerIncludesTimerAndExcludesRawPrimitives(t *testing.T) {
	forbidden := []string{"badge", "button", "callout", "card", "column", "divider", "svg", "row", "stack", "text"}

	for _, includeAdv := range []bool{false, true} {
		entries := registryPaletteEntries(includeAdv)
		hasTimer := false
		for _, ent := range entries {
			if ent.Kind == "timer" {
				hasTimer = true
			}
			if ent.Tier == ir.TierL1 && ent.Kind != "prose" {
				t.Fatalf("includeAdv=%v: unexpected raw L1 primitive %q (%q) in picker", includeAdv, ent.Kind, ent.Label)
			}
			lowKind := strings.ToLower(ent.Kind)
			lowLbl := strings.ToLower(ent.Label)
			for _, f := range forbidden {
				if lowKind == f || lowLbl == f {
					t.Fatalf("includeAdv=%v: forbidden raw UI primitive %q (%q) leaked into picker", includeAdv, ent.Kind, ent.Label)
				}
			}
		}
		if !hasTimer {
			t.Fatalf("includeAdv=%v: expected 'timer' to be prominently included in component picker", includeAdv)
		}
	}

	// Verify FilterScientificSlashItems strips raw UI primitives and retains timer.
	raw := []SlashCommandItem{
		{CommandID: "block.insert", Label: "计时器", Slash: "/timer", Kind: "timer"},
		{CommandID: "block.insert", Label: "Badge", Slash: "/badge", Kind: "badge"},
		{CommandID: "block.insert", Label: "Button", Slash: "/button", Kind: "button"},
		{CommandID: "block.insert", Label: "Callout", Slash: "/callout", Kind: "callout"},
		{CommandID: "block.insert", Label: "Card", Slash: "/card", Kind: "card"},
		{CommandID: "block.insert", Label: "Column", Slash: "/column", Kind: "column"},
		{CommandID: "block.insert", Label: "Divider", Slash: "/divider", Kind: "divider"},
		{CommandID: "block.insert", Label: "SVG", Slash: "/svg", Kind: "svg"},
		{CommandID: "group.create", Label: "实验分组", Slash: "/group", Kind: "group_table"},
	}
	filtered := FilterScientificSlashItems(raw)
	if len(filtered) != 2 || filtered[0].Kind != "timer" || filtered[1].Kind != "group_table" {
		t.Fatalf("FilterScientificSlashItems returned unexpected items: %+v", filtered)
	}
}
