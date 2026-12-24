package shell

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/vault"
)

func makeSwitcherTestShell() *Shell {
	return &Shell{
		TodayDate: "2026-12-24",
		Experiments: []ExperimentItem{
			{ID: "e1", FilePath: "p/wb.asterml", Title: "p-AKT Western Blot", Date: "2026-12-24", Stage: StageReady},
		},
		PantryItems: []QuickPantryItem{
			{ID: "p1", Name: "PBS 缓冲液", Location: "RT-A1", Status: "unopened", CatalogNumber: "P1020"},
		},
		PaletteCages: []PaletteCageItem{
			{ID: "c1", Code: "CAGE-01", Strain: "C57BL/6J", Species: "小鼠", Count: 5, Location: "IVC-2"},
		},
		PaletteCommands: []PaletteCommand{
			{ID: "custom-cmd", Title: "自定义实验命令", Subtitle: "测试动作", OnRun: func() {}},
		},
		VaultFiles: nil,
	}
}

func TestCtrlOSwitcherHasZeroCommandsAndStrictTabs(t *testing.T) {
	sh := makeSwitcherTestShell()
	for _, mode := range []string{"", "files", "pantry", "vivarium"} {
		sh.PaletteMode = mode
		sh.PaletteQuery = ""
		entries := sh.buildPaletteEntries()
		for _, e := range entries {
			if e.kind == paletteAction {
				t.Fatalf("Ctrl+O mode %q must not contain command action %q", mode, e.title)
			}
		}
	}

	sh.PaletteMode = ""
	allEntries := sh.buildPaletteEntries()
	if len(allEntries) != 3 {
		t.Fatalf("expected 3 entries (exp+cage+pantry) in all mode, got %d: %+v", len(allEntries), allEntries)
	}

	sh.PaletteMode = "files"
	fileEntries := sh.buildPaletteEntries()
	if len(fileEntries) != 1 || fileEntries[0].kind != paletteExperiment {
		t.Fatalf("expected only experiment in files mode, got %+v", fileEntries)
	}

	sh.PaletteMode = "pantry"
	pantryEntries := sh.buildPaletteEntries()
	if len(pantryEntries) != 1 || pantryEntries[0].kind != palettePantry {
		t.Fatalf("expected only pantry in pantry mode, got %+v", pantryEntries)
	}

	sh.PaletteMode = "vivarium"
	cageEntries := sh.buildPaletteEntries()
	if len(cageEntries) != 1 || cageEntries[0].kind != paletteCage {
		t.Fatalf("expected only cage in vivarium mode, got %+v", cageEntries)
	}
}

func TestCtrlOTabCycleAndGreaterPrefixPivot(t *testing.T) {
	if got := cyclePaletteSwitcherMode("", 1); got != "files" {
		t.Fatalf("expected ''+1 -> files, got %q", got)
	}
	if got := cyclePaletteSwitcherMode("vivarium", 1); got != "" {
		t.Fatalf("expected vivarium+1 -> '', got %q", got)
	}
	if got := cyclePaletteSwitcherMode("", -1); got != "vivarium" {
		t.Fatalf("expected ''-1 -> vivarium, got %q", got)
	}

	mode, q, ok := pivotGreaterPrefix("pantry", "> 导出")
	if !ok || mode != "commands" || q != "导出" {
		t.Fatalf("unexpected pivot result: ok=%v mode=%q q=%q", ok, mode, q)
	}
	if _, _, ok := pivotGreaterPrefix("commands", ">foo"); ok {
		t.Fatalf("commands mode should not pivot again")
	}

	sh := makeSwitcherTestShell()
	sh.PaletteOpen = true
	sh.PaletteMode = "files"
	tt := render(sh.RenderSplitView, 1360, 880)
	tt.Frame()

	for _, lbl := range []string{"全部", "文件", "试剂库", "动物房"} {
		if !tt.HasText(lbl) {
			t.Fatalf("Ctrl+O missing recessed tab %q: %q", lbl, tt.Texts())
		}
	}
	if tt.HasText("自定义实验命令") {
		t.Fatalf("Ctrl+O rendered command action in files mode")
	}

	// Typing `>` prefix pivots smoothly into pure commands mode stripping `>`.
	sh.signalPool().String("palette-query", &sh.PaletteQuery).Set(">自定义")
	sh.Invalidate()
	tt.Frame()
	if sh.PaletteMode != "commands" || sh.PaletteQuery != "自定义" {
		t.Fatalf("expected '>' pivot to commands with stripped query, mode=%q q=%q", sh.PaletteMode, sh.PaletteQuery)
	}
}

func hasExactText(texts []string, want string) bool {
	for _, txt := range texts {
		if txt == want {
			return true
		}
	}
	return false
}

func TestCtrlPCommandsHasNoTabBarAndTemplatesSubView(t *testing.T) {
	sh := makeSwitcherTestShell()
	sh.PaletteOpen = true
	sh.PaletteMode = "commands"
	tt := render(sh.RenderSplitView, 1360, 880)
	tt.Frame()

	for _, forbidden := range []string{"全部", "文件", "试剂库"} {
		if hasExactText(tt.Texts(), forbidden) {
			t.Fatalf("Ctrl+P commands mode must not render Ctrl+O tab bar (saw exact %q): %q", forbidden, tt.Texts())
		}
	}
	if !tt.HasText("自定义实验命令") || !tt.HasText("插入模板…") {
		t.Fatalf("commands mode missing actions: %q", tt.Texts())
	}

	if err := tt.Click("插入模板…"); err != nil {
		t.Fatalf("click 插入模板…: %v", err)
	}
	tt.Frame()
	if !sh.PaletteOpen || sh.PaletteMode != "templates" {
		t.Fatalf("expected templates sub-view to remain open, open=%v mode=%q", sh.PaletteOpen, sh.PaletteMode)
	}
	if !tt.HasText("返回命令") || !tt.HasText("插入模板") {
		t.Fatalf("templates sub-view missing header: %q", tt.Texts())
	}

	// Clicking 返回命令 returns cleanly to commands mode.
	if err := tt.Click("返回命令"); err != nil {
		t.Fatalf("click 返回命令: %v", err)
	}
	tt.Frame()
	if !sh.PaletteOpen || sh.PaletteMode != "commands" {
		t.Fatalf("expected 返回命令 to return to commands mode, open=%v mode=%q", sh.PaletteOpen, sh.PaletteMode)
	}

	// Esc inside templates returns to commands instead of closing palette.
	sh.PaletteMode = "templates"
	sh.signalPool().String("palette-mode", &sh.PaletteMode).Set("templates")
	sh.Invalidate()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !sh.PaletteOpen || sh.PaletteMode != "commands" {
		t.Fatalf("expected Esc in templates to return to commands, open=%v mode=%q", sh.PaletteOpen, sh.PaletteMode)
	}
}

func TestExternalLookupTrailingRowAndPreviewCardManualOnly(t *testing.T) {
	lookupCalls := 0
	var lastLookupDone func(ExternalReagentPreview, error)
	var prefilled ExternalReagentPreview
	var inserted ExternalReagentPreview

	sh := makeSwitcherTestShell()
	sh.OnClassifyReagentQuery = func(q string) bool {
		return strings.Contains(strings.ToUpper(q), "RR820A")
	}
	sh.OnLookupExternalReagent = func(q string, done func(ExternalReagentPreview, error)) {
		lookupCalls++
		lastLookupDone = done
	}
	sh.OnPrefillNewReagent = func(p ExternalReagentPreview) { prefilled = p }
	sh.OnInsertReagentRef = func(p ExternalReagentPreview) { inserted = p }

	// Offline mode suppresses trailing row entirely.
	sh.ExternalLookupOffline = true
	sh.PaletteMode = "pantry"
	sh.PaletteQuery = "Takara RR820A"
	if sh.shouldShowExternalLookupRow(sh.PaletteQuery, 0) {
		t.Fatalf("offline mode must suppress external lookup row")
	}
	sh.ExternalLookupOffline = false

	// Typing in files/vivarium/commands must NOT show external row.
	for _, m := range []string{"files", "vivarium", "commands", "templates"} {
		sh.PaletteMode = m
		if sh.shouldShowExternalLookupRow("Takara RR820A", 0) {
			t.Fatalf("mode %q must not show external lookup row", m)
		}
	}

	// Open Ctrl+O in pantry tab and type catalog query: zero automatic network calls!
	sh.PaletteOpen = true
	sh.PaletteMode = "pantry"
	sh.PaletteQuery = "Takara RR820A"
	tt := render(sh.RenderSplitView, 1360, 880)
	tt.Frame()
	if lookupCalls != 0 {
		t.Fatalf("typing must NEVER fire network automatically, got %d calls", lookupCalls)
	}
	if !tt.HasText("↵ 联网检索试剂档案：“Takara RR820A”") || !tt.HasText("手动触发") {
		t.Fatalf("missing trailing external lookup row: %q", tt.Texts())
	}

	// Trigger manually via click -> enters loading state while keeping palette open.
	if err := tt.Click("↵ 联网检索试剂档案：“Takara RR820A”"); err != nil {
		t.Fatalf("click trailing lookup row: %v", err)
	}
	tt.Frame()
	if lookupCalls != 1 || !sh.PaletteOpen || !tt.HasText("检索中…") {
		t.Fatalf("expected 1 lookup call + open palette + loading indicator: calls=%d open=%v texts=%q", lookupCalls, sh.PaletteOpen, tt.Texts())
	}

	// Deliver preview payload with anti-bot NeedsTextPaste notice and mixed provenance.
	lastLookupDone(ExternalReagentPreview{
		Name:           "TB Green Premix Ex Taq II",
		Vendor:         "Takara",
		CatalogNo:      "RR820A",
		StorageTemp:    "-20°C",
		LightSensitive: true,
		PackQty:        1,
		PackUnit:       "mL",
		SourceLabel:    "JSON-LD + KB解析",
		Sources: map[string]string{
			"name":        "jsonld",
			"catalogNo":   "url_rule",
			"storageTemp": "kb_model",
		},
		NeedsTextPaste: true,
		Notice:         "该官网启用了反爬保护，可复制页面文字粘贴本地解析。",
	}, nil)
	tt.Frame()

	for _, want := range []string{"TB Green Premix Ex Taq II", "Takara RR820A", "-20°C · 避光", "1 mL", "JSON-LD + KB解析", "反爬保护", "+ 预填入库", "插入 @试剂"} {
		if !tt.HasText(want) {
			t.Fatalf("preview card missing %q: %q", want, tt.Texts())
		}
	}

	// Click + 预填入库
	if err := tt.Click("+ 预填入库"); err != nil {
		t.Fatalf("click + 预填入库: %v", err)
	}
	tt.Frame()
	if prefilled.CatalogNo != "RR820A" || sh.PaletteOpen {
		t.Fatalf("expected prefill callback with RR820A and closed palette, got %+v open=%v", prefilled, sh.PaletteOpen)
	}

	// Re-open, trigger error -> calm inline error notice; verify 插入 @试剂 works on next result.
	sh.PaletteOpen = true
	sh.PaletteMode = "pantry"
	sh.PaletteQuery = "DMSO"
	sh.Invalidate()
	tt.Frame()
	sh.triggerExternalReagentLookup("DMSO")
	lastLookupDone(ExternalReagentPreview{}, errors.New("网络超时"))
	tt.Frame()
	if !tt.HasText("网络超时") {
		t.Fatalf("expected calm error message in preview card, got %q", tt.Texts())
	}

	// Stale callback from previous lookup must be ignored after a new query resets state.
	sh.PaletteQuery = "67-68-5"
	sh.signalPool().String("palette-query", &sh.PaletteQuery).Set("67-68-5")
	sh.Invalidate()
	tt.Frame()
	sh.triggerExternalReagentLookup("67-68-5")
	staleDone := lastLookupDone
	sh.resetExternalLookupState()
	staleDone(ExternalReagentPreview{Name: "STALE_RESULT"}, nil)
	tt.Frame()
	if sh.extLookupPreview != nil || tt.HasText("STALE_RESULT") {
		t.Fatalf("stale external lookup response leaked into UI")
	}

	// Verify 插入 @试剂 button fires OnInsertReagentRef.
	sh.triggerExternalReagentLookup("67-68-5")
	lastLookupDone(ExternalReagentPreview{Name: "DMSO", CAS: "67-68-5", SourceLabel: "PubChem API", Sources: map[string]string{"cas": "api"}}, nil)
	tt.Frame()
	if err := tt.Click("插入 @试剂"); err != nil {
		t.Fatalf("click 插入 @试剂: %v", err)
	}
	tt.Frame()
	if inserted.CAS != "67-68-5" || sh.PaletteOpen {
		t.Fatalf("expected insert ref callback with CAS 67-68-5, got %+v open=%v", inserted, sh.PaletteOpen)
	}
}

func TestMobilePaletteMirrorsSwitcherTabsAndExternalLookup(t *testing.T) {
	sh := makeSwitcherTestShell()
	sh.ForceMobilePreview = true
	sh.PaletteOpen = true
	sh.PaletteMode = ""
	sh.PaletteQuery = "RR820A"
	sh.OnClassifyReagentQuery = func(q string) bool { return true }
	sh.OnLookupExternalReagent = func(q string, done func(ExternalReagentPreview, error)) {
		done(ExternalReagentPreview{Name: "TB Green", CatalogNo: "RR820A", SourceLabel: "API"}, nil)
	}

	tt := render(sh.RenderSplitView, 402, 874)
	tt.Frame()
	for _, want := range []string{"全部", "文件", "试剂库", "动物房", "↵ 联网检索试剂档案：“RR820A”"} {
		if !tt.HasText(want) {
			t.Fatalf("mobile switcher missing %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("自定义实验命令") {
		t.Fatalf("mobile Ctrl+O must not mix in command actions")
	}
	if err := tt.Click("↵ 联网检索试剂档案：“RR820A”"); err != nil {
		t.Fatalf("click mobile external lookup row: %v", err)
	}
	tt.Frame()
	if !tt.HasText("TB Green") || !tt.HasText("+ 预填入库") {
		t.Fatalf("mobile preview card missing: %q", tt.Texts())
	}

	// Mobile commands mode hides the 4-chip tab bar.
	sh.PaletteMode = "commands"
	sh.signalPool().String("palette-mode", &sh.PaletteMode).Set("commands")
	sh.Invalidate()
	tt.Frame()
	if tt.HasText("试剂库") {
		t.Fatalf("mobile commands mode must hide Ctrl+O 4-chip tab bar")
	}
}

func TestSettingsPrivacyExternalLookupModeToggle(t *testing.T) {
	var changed []bool
	sh := &Shell{
		VaultSettingsOpen: true,
		SettingsView:      SettingsState{Category: "sync", Query: "外部试剂"},
		OnExternalLookupModeChanged: func(offline bool) {
			changed = append(changed, offline)
		},
	}
	tt := render(sh.RenderSplitView, 1360, 880)
	tt.Frame()
	for _, want := range []string{"隐私与网络", "外部试剂档案查询", "手动确认（推荐）", "离线模式（禁止外联）"} {
		if !tt.HasText(want) {
			t.Fatalf("settings missing %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("离线模式（禁止外联）"); err != nil {
		t.Fatalf("click offline mode pill: %v", err)
	}
	tt.Frame()
	if !sh.ExternalLookupOffline || len(changed) != 1 || !changed[0] {
		t.Fatalf("expected offline=true and callback fired, got offline=%v changed=%v", sh.ExternalLookupOffline, changed)
	}
}

func TestPaletteFoldedSearchRanking(t *testing.T) {
	sh := &Shell{
		TodayDate: "2026-12-24",
		Experiments: []ExperimentItem{
			{ID: "e-other", FilePath: "p/other.asterml", Title: "常规细胞传代", Summary: "后续安排 cck-8", Date: "2026-12-20", Stage: StageReady},
			{ID: "e-cck8", FilePath: "p/cck8.asterml", Title: "CCK-8 细胞活力测定", Date: "2026-12-24", Stage: StageReady},
			{ID: "e-tnf", FilePath: "p/tnf.asterml", Title: "TNF-α 炎症因子检测", Date: "2026-12-23", Stage: StageReady},
		},
		PantryItems: []QuickPantryItem{
			{ID: "p-other", Name: "PBS 缓冲液", Location: "4℃", Status: "unopened", CatalogNumber: "P1020"},
			{ID: "p-cck8", Name: "CCK-8 试剂盒", Location: "-20℃", Status: "unopened", CatalogNumber: "C0038"},
			{ID: "p-takara", Name: "TB Green Premix", Location: "-20℃", Status: "unopened", CatalogNumber: "RR-820A"},
		},
	}

	sh.PaletteMode = ""
	sh.PaletteQuery = "cck8"
	entries := sh.buildPaletteEntries()
	var expTop, panTop string
	for _, e := range entries {
		if e.kind == paletteExperiment && expTop == "" {
			expTop = e.key
		}
		if e.kind == palettePantry && panTop == "" {
			panTop = e.key
		}
	}
	if expTop != "exp-e-cck8" {
		t.Fatalf("expected CCK-8 experiment ranked first for 'cck8', got %q", expTop)
	}
	if panTop != "pan-p-cck8" {
		t.Fatalf("expected CCK-8 reagent ranked first for 'cck8', got %q", panTop)
	}

	sh.PaletteMode = "pantry"
	sh.PaletteQuery = "rr820a"
	pEntries := sh.buildPaletteEntries()
	if len(pEntries) != 1 || pEntries[0].key != "pan-p-takara" {
		t.Fatalf("expected RR-820A reagent for 'rr820a', got %+v", pEntries)
	}

	sh.PaletteMode = "files"
	sh.PaletteQuery = "tnfa"
	fEntries := sh.buildPaletteEntries()
	if len(fEntries) != 1 || fEntries[0].key != "exp-e-tnf" {
		t.Fatalf("expected TNF-α experiment for 'tnfa', got %+v", fEntries)
	}
}

func TestSearchModalCenterAndSemanticRelevanceFolded(t *testing.T) {
	raw := "这是一段非常长的前置实验背景描述用于测试片段居中窗口裁剪逻辑，随后在关键步骤中加入 CCK-8 工作液进行细胞活力检测并等待两小时读数。"
	centered := centerSearchSnippet(raw, "cck8", 32)
	if !strings.Contains(centered, "CCK-8") {
		t.Fatalf("expected centered snippet to retain 'CCK-8' for query 'cck8', got %q", centered)
	}

	hit := vault.SearchHit{
		RelPath: "assay/viability.asterml",
		Title:   "CCK-8 细胞活力测定",
		Folder:  "assay",
		Snippet: "语义相近 · 使用 10 μL 工作液检测",
	}
	if !isRelevantSemanticHit(hit, "cck8") {
		t.Fatalf("expected isRelevantSemanticHit to accept folded 'cck8' -> 'CCK-8'")
	}
	if !isRelevantSemanticHit(hit, "cck8 10ul") {
		t.Fatalf("expected isRelevantSemanticHit to accept multi-term folded 'cck8 10ul'")
	}
}

func TestCtrlOEmptyStateCopyAndShortcut(t *testing.T) {
	sh := makeSwitcherTestShell()
	sh.PaletteOpen = true
	sh.PaletteMode = ""
	sh.PaletteQuery = "zzzz_no_such_item"
	tt := render(sh.RenderSplitView, 1360, 880)
	tt.Frame()
	if !tt.HasText("未找到匹配文件、试剂或笼卡") {
		t.Fatalf("expected Ctrl+O empty state copy, got %q", tt.Texts())
	}
}

func BenchmarkPaletteFilter_1000Items(b *testing.B) {
	items := make([]paletteEntry, 1000)
	for i := 0; i < 1000; i++ {
		title := fmt.Sprintf("常规细胞培养批次 %04d", i)
		kw := fmt.Sprintf("exp_%04d.asterml batch-%d PBS-%03d", i, i%10, i%50)
		if i == 777 {
			title = "CCK-8 细胞活力测定 RR-820A"
			kw = "cck8.asterml Takara RR-820A IL-6"
		}
		items[i] = paletteEntry{
			kind:     paletteExperiment,
			key:      fmt.Sprintf("exp-%d", i),
			title:    title,
			subtitle: "2026-12-24 · 待开始",
			keywords: kw,
		}
	}
	preparePaletteEntries(items)

	b.Run("Folded_cck8", func(b *testing.B) {
		terms := buildPaletteQueryTerms("cck8")
		for i := 0; i < b.N; i++ {
			out := filterAndRankPaletteEntries(items, terms)
			if len(out) != 1 || out[0].key != "exp-777" {
				b.Fatalf("unexpected palette result: %+v", out)
			}
		}
	})
	b.Run("Folded_rr820a", func(b *testing.B) {
		terms := buildPaletteQueryTerms("rr820a")
		for i := 0; i < b.N; i++ {
			out := filterAndRankPaletteEntries(items, terms)
			if len(out) != 1 || out[0].key != "exp-777" {
				b.Fatalf("unexpected palette result: %+v", out)
			}
		}
	})
}
