package asterdoc

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labguide"
	"asterlab-mygo-prototype/internal/theme"
)

func TestContextMenus_StepHeaderAndProse(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: \"菜单验收实验\"",
		"date: 2026-08-01",
		"---",
		"",
		"这是一段实验背景说明用于右键菜单测试。",
		"",
		"<step day=\"0\" at=\"09:00\" duration=\"30m\" mode=\"hands_on\">",
		"### 01 配制前驱液",
		"",
		"- [ ] 称量 0.5 g GelMA",
		"</step>",
		"",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tree := ParseStepTree(src, doc)
	if len(tree.Roots) != 1 {
		t.Fatalf("expected 1 <step> root, got %d", len(tree.Roots))
	}
	stepID := tree.Roots[0].ID

	latestSrc := src
	var v *View
	v = &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
		OnChange: func(next string) {
			latestSrc = next
			if p, pErr := Parse(next); pErr == nil {
				v.Doc = p
			}
		},
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 960, 760)
	defer tt.Close()
	tt.Frame()

	// 1. Right-click directly on a line inside `<step>` in the continuous single-buffer live editor opens lean step menu.
	bodyEnt := v.liveEditors["prose-flow:"+stepID+":1"]
	if bodyEnt == nil {
		bodyEnt = v.liveEditors["prose-flow:root:1"]
	}
	if bodyEnt == nil || !bodyEnt.edEl.Valid() {
		t.Fatalf("expected continuous live editor for step body (editors=%d)", len(v.liveEditors))
	}
	clickPt := bodyEnt.edEl.Bounds().Center()
	if bodyEnt.state != nil && bodyEnt.state.Buffer != nil {
		if idx := strings.Index(bodyEnt.state.Buffer.String(), "称量 0.5 g"); idx >= 0 {
			if rc, ok := bodyEnt.state.Rect(idx); ok {
				b := bodyEnt.edEl.Bounds()
				clickPt = ui.Point{X: b.X + rc.X + 4, Y: b.Y + rc.Y + rc.H/2}
				bodyEnt.lastPointerPt = ui.Point{X: rc.X + 4, Y: rc.Y + rc.H/2}
				bodyEnt.pointerInside = true
			}
		}
	}
	tt.RightClickAt(clickPt)
	tt.Frame()
	for _, want := range []string{"时间与时长", "切换 人工 / 等待", "解散步骤"} {
		if !tt.HasText(want) {
			t.Fatalf("expected step body editor context menu item %q, texts=%v", want, tt.Texts())
		}
	}
	for _, forbidden := range []string{"Toggle Comment", "Select Next Occurrence", "Transform"} {
		if tt.HasText(forbidden) {
			t.Fatalf("unexpected raw editor menu item %q in step body editor menu", forbidden)
		}
	}
	// Dismiss menu and verify right-click on the step header pill opens the same 3-item menu.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	stepRect, ok := tt.Find("时间 D0 · 09:00")
	if !ok {
		t.Fatalf("expected step header pill in rendered doc, texts=%v", tt.Texts())
	}
	tt.RightClickAt(stepRect.Center())
	tt.Frame()
	for _, want := range []string{"设定天次 / 时间 / 时长", "切换 人工操作 / 等待", "解散为普通正文"} {
		if !tt.HasText(want) {
			t.Fatalf("expected step header context menu item %q, texts=%v", want, tt.Texts())
		}
	}
	for _, forbidden := range []string{"Toggle Comment", "Select Next Occurrence", "Transform"} {
		if tt.HasText(forbidden) {
			t.Fatalf("unexpected raw editor menu item %q in step header menu", forbidden)
		}
	}

	// Click "设定天次 / 时间 / 时长" -> opens true floating schedule/duration popover with zero layout shift.
	bodyBeforeY := bodyEnt.edEl.Bounds().Y
	if err := tt.Click("设定天次 / 时间 / 时长"); err != nil {
		t.Fatalf("Click 设定天次 / 时间 / 时长 failed: %v", err)
	}
	tt.Frame()
	if v.openDayOffsetStepID != stepID {
		t.Fatalf("expected openDayOffsetStepID=%q, got %q", stepID, v.openDayOffsetStepID)
	}
	if !tt.HasText("接上步") || !tt.HasText("次日") || !tt.HasText("D0") {
		t.Fatalf("expected floating sequential day stepper (接上步 / 次日 / D0) micro-popover opened, texts=%v", tt.Texts())
	}
	if dy := bodyEnt.edEl.Bounds().Y - bodyBeforeY; dy > 1 || dy < -1 {
		t.Fatalf("expected floating schedule popover to cause zero vertical shift in step body, shifted by %.1fpx", dy)
	}

	// Right-click step header again -> toggle hands_on -> wait.
	stepRect, ok = tt.Find("时间 D0 · 09:00")
	if !ok {
		t.Fatalf("expected step header pill after popover open, texts=%v", tt.Texts())
	}
	tt.RightClickAt(stepRect.Center())
	tt.Frame()
	if err := tt.Click("切换 人工操作 / 等待"); err != nil {
		t.Fatalf("Click 切换 人工操作 / 等待 failed: %v", err)
	}
	tt.Frame()
	if !strings.Contains(latestSrc, `mode="wait"`) {
		t.Fatalf("expected mode=\"wait\" after toggle, got:\n%s", latestSrc)
	}

	// Toggle back wait -> hands_on.
	stepRect, ok = tt.Find("时间 D0 · 09:00")
	if !ok {
		t.Fatalf("expected step header pill after mode toggle, texts=%v", tt.Texts())
	}
	tt.RightClickAt(stepRect.Center())
	tt.Frame()
	if err := tt.Click("切换 人工操作 / 等待"); err != nil {
		t.Fatalf("second Click 切换 人工操作 / 等待 failed: %v", err)
	}
	tt.Frame()
	if !strings.Contains(latestSrc, `mode="hands_on"`) {
		t.Fatalf("expected mode=\"hands_on\" after second toggle, got:\n%s", latestSrc)
	}

	// Right-click prose block -> FE-2026-001 unified QuickStrip + Insert + Paste Plain Text menu.
	proseEnt := v.liveEditors["prose-flow:root:1"]
	if proseEnt == nil {
		for k, ent := range v.liveEditors {
			if strings.HasPrefix(k, "prose-flow:root:") && ent != nil && ent.edEl.Valid() {
				proseEnt = ent
				break
			}
		}
	}
	if proseEnt == nil || !proseEnt.edEl.Valid() {
		t.Fatalf("expected live editor for prose block, keys=%v", len(v.liveEditors))
	}
	proseRect := proseEnt.edEl.Bounds()
	prosePt := proseRect.Center()
	if proseEnt.state != nil && proseEnt.state.Buffer != nil {
		if idx := strings.Index(proseEnt.state.Buffer.String(), "这是一段实验背景"); idx >= 0 {
			if rc, okR := proseEnt.state.Rect(idx); okR {
				prosePt = ui.Point{X: proseRect.X + rc.X + 4, Y: proseRect.Y + rc.Y + rc.H/2}
				proseEnt.lastPointerPt = ui.Point{X: rc.X + 4, Y: rc.Y + rc.H/2}
				proseEnt.pointerInside = true
			}
		}
	}
	tt.RightClickAt(prosePt)
	tt.Frame()
	for _, want := range []string{"插入", "粘贴纯文本"} {
		if !tt.HasText(want) {
			t.Fatalf("expected unified prose context menu item %q, texts=%v", want, tt.Texts())
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Select prose text and right-click inside selection -> QuickStrip + 转为 -> 步骤 wraps into <step>...</step>.
	if proseEnt.state != nil && proseEnt.state.Buffer != nil {
		buf := proseEnt.state.Buffer.String()
		if idx := strings.Index(buf, "这是一段实验背景说明用于右键菜单测试。"); idx >= 0 {
			end := idx + len("这是一段实验背景说明用于右键菜单测试。")
			proseEnt.state.Select(idx, end)
			if rc, okR := proseEnt.state.Rect(idx); okR {
				prosePt = ui.Point{X: proseRect.X + rc.X + 8, Y: proseRect.Y + rc.Y + rc.H/2}
				proseEnt.lastPointerPt = ui.Point{X: rc.X + 8, Y: rc.Y + rc.H/2}
				proseEnt.pointerInside = true
			}
		}
	}
	tt.Frame()
	tt.RightClickAt(prosePt)
	tt.Frame()
	for _, want := range []string{"转为", "复制为", "问 AsterNous"} {
		if !tt.HasText(want) {
			t.Fatalf("expected selection context menu item %q, texts=%v", want, tt.Texts())
		}
	}
	tt.SetClipboard("")
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("Click 复制 failed: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); !strings.Contains(got, "这是一段实验背景说明用于右键菜单测试。") {
		t.Fatalf("expected paragraph text copied to clipboard, got %q", got)
	}

	tt.RightClickAt(prosePt)
	tt.Frame()
	if err := tt.Click("转为"); err != nil {
		t.Fatalf("Click 转为 failed: %v", err)
	}
	tt.Frame()
	if err := tt.Click("步骤"); err != nil {
		t.Fatalf("Click 步骤 submenu item failed: %v", err)
	}
	tt.Frame()
	if strings.Count(latestSrc, "</step>") != 2 {
		t.Fatalf("expected prose wrapped into second <step>, got:\n%s", latestSrc)
	}

	// Unwrap original step via context menu.
	stepRect, ok = tt.Find("时间 D0 · 09:00")
	if !ok {
		t.Fatalf("expected original step header pill before unwrap, texts=%v", tt.Texts())
	}
	tt.RightClickAt(stepRect.Center())
	tt.Frame()
	if err := tt.Click("解散为普通正文"); err != nil {
		t.Fatalf("Click 解散为普通正文 failed: %v", err)
	}
	tt.Frame()
	if strings.Count(latestSrc, "</step>") != 1 || !strings.Contains(latestSrc, "### 01 配制前驱液") {
		t.Fatalf("expected original <step> unwrapped cleanly, got:\n%s", latestSrc)
	}
}

func TestContextMenus_GFMTableCopyTSVAndMarkdown(t *testing.T) {
	rawTable := strings.Join([]string{
		"| 组别 | 配方 | 成胶温度 | 样本数 |",
		"| :--- | :--- | :---: | ---: |",
		"| **对照组** | PBS 缓冲液 |  | 6 |",
		"| 实验组 | `ExoGel-DM` | 32 °C | 6 |",
	}, "\n")

	src := "---\ntitle: \"GFM 表格右键测试\"\n---\n\n" + rawTable + "\n"
	chunks := splitProseAroundGFMTables(rawTable)
	if len(chunks) != 1 || !chunks[0].IsTable || chunks[0].Table == nil {
		t.Fatalf("expected 1 parsed GFM table chunk, got %+v", chunks)
	}

	gotTSV := formatGFMTableAsTSV(chunks[0].Table)
	wantTSV := "组别\t配方\t成胶温度\t样本数\n对照组\tPBS 缓冲液\t\t6\n实验组\tExoGel-DM\t32 °C\t6"
	if gotTSV != wantTSV {
		t.Fatalf("formatGFMTableAsTSV mismatch:\ngot:  %q\nwant: %q", gotTSV, wantTSV)
	}

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		Allowed:     map[string]bool{PermDocumentEdit: true},
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		v.Render()
	}, 900, 640)
	defer tt.Close()
	tt.Frame()

	cellRect, ok := tt.Find("ExoGel-DM")
	if !ok {
		t.Fatalf("expected rendered GFM table cell ExoGel-DM, texts=%v", tt.Texts())
	}

	// 1. Right-click directly on a table cell -> FS-2026-002 crisp table menu.
	tt.RightClickAt(cellRect.Center())
	tt.Frame()
	if !tt.HasText("复制 TSV") || !tt.HasText("复制 Markdown") {
		t.Fatalf("expected GFM table context menu items, texts=%v", tt.Texts())
	}

	tt.SetClipboard("")
	if err := tt.Click("复制 TSV"); err != nil {
		t.Fatalf("Click 复制 TSV failed: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != wantTSV {
		t.Fatalf("TSV clipboard mismatch:\ngot:  %q\nwant: %q", got, wantTSV)
	}

	// 2. Right-click again -> 复制 Markdown copies raw pipe table text.
	tt.RightClickAt(cellRect.Center())
	tt.Frame()
	tt.SetClipboard("")
	if err := tt.Click("复制 Markdown"); err != nil {
		t.Fatalf("Click 复制 Markdown failed: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != rawTable {
		t.Fatalf("Markdown clipboard mismatch:\ngot:  %q\nwant: %q", got, rawTable)
	}
}

func TestContextMenus_PrepPadP1RowMenu(t *testing.T) {
	src := strings.Join([]string{
		"---",
		"title: \"WB 备料测试\"",
		"---",
		"",
		"<step>",
		"### 1. 配液与孵育",
		"- 配制 50 mM Tris-HCl 100 mL",
		"- 使用 @Anti-Akt 1:1000 5 mL 过夜孵育。",
		"</step>",
	}, "\n")

	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	pantry := []labguide.PantryStockSnapshot{
		{
			ID:                "p-akt",
			Name:              "Anti-Akt (pan)",
			Location:          "-20°C 冰箱 · 盒#1",
			BoxSlot:           "A1",
			RemainingQty:      20,
			LowStockThreshold: 10,
			QtyUnit:           "μL",
		},
	}

	locatedCode := ""
	deductedCode := ""
	deductedQty := 0.0
	deductedUnit := ""

	v := &View{
		Doc:             doc,
		DefaultOperator: "林博士",
		MaterialsPantryProvider: func() []labguide.PantryStockSnapshot {
			return pantry
		},
		OnLocatePantryCode: func(code string) {
			locatedCode = code
		},
		OnDeductPantryReagent: func(codeOrID string, delta float64, unit, operator, note string) (ReagentCapsuleInfo, error) {
			deductedCode = codeOrID
			deductedQty = delta
			deductedUnit = unit
			pantry[0].RemainingQty -= delta
			return ReagentCapsuleInfo{
				ID:           codeOrID,
				RemainingQty: pantry[0].RemainingQty,
				QtyUnit:      pantry[0].QtyUnit,
			}, nil
		},
	}
	v.SetStenoPadOpen(true)

	tok := theme.LightTokens()
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		ui.Box().Style(style.Position(style.Relative), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			v.RenderFloatingStenoPad(tok)
		})
	}, 960, 720)
	defer tt.Close()
	tt.Frame()

	// 1. Linked Pantry row ("Anti-Akt (pan)") shows all 3 lean actions.
	aktRect, ok := tt.Find("Anti-Akt (pan)")
	if !ok {
		t.Fatalf("expected Anti-Akt (pan) row in Prep Pad P.1, texts=%v", tt.Texts())
	}
	tt.RightClickAt(aktRect.Center())
	tt.Frame()
	for _, want := range []string{"在储藏室定位", "快速领用 1 份", "复制用量信息"} {
		if !tt.HasText(want) {
			t.Fatalf("expected Prep Pad Pantry row menu item %q, texts=%v", want, tt.Texts())
		}
	}

	if err := tt.Click("在储藏室定位"); err != nil {
		t.Fatalf("Click 在储藏室定位 failed: %v", err)
	}
	tt.Frame()
	if locatedCode != "p-akt" {
		t.Fatalf("expected locatedCode='p-akt', got %q", locatedCode)
	}

	// Quick deduct 1 portion.
	tt.RightClickAt(aktRect.Center())
	tt.Frame()
	if err := tt.Click("快速领用 1 份"); err != nil {
		t.Fatalf("Click 快速领用 1 份 failed: %v", err)
	}
	tt.Frame()
	if deductedCode != "p-akt" || deductedQty <= 0 || deductedUnit == "" {
		t.Fatalf("unexpected deduct call: code=%q qty=%v unit=%q", deductedCode, deductedQty, deductedUnit)
	}

	// Copy usage info for linked row.
	tt.RightClickAt(aktRect.Center())
	tt.Frame()
	tt.SetClipboard("")
	if err := tt.Click("复制用量信息"); err != nil {
		t.Fatalf("Click 复制用量信息 failed: %v", err)
	}
	tt.Frame()
	gotAktCopy := tt.Clipboard()
	if !strings.Contains(gotAktCopy, "Anti-Akt") || !strings.Contains(gotAktCopy, "-20°C 冰箱") || !strings.Contains(gotAktCopy, "1:1000") {
		t.Fatalf("expected name + location + concentration/volume in copied text, got %q", gotAktCopy)
	}

	// 2. Unlinked row ("Tris-HCl") shows ONLY 复制用量信息 (no Pantry items).
	trisRect, ok := tt.Find("Tris-HCl")
	if !ok {
		t.Fatalf("expected Tris-HCl row in Prep Pad P.1, texts=%v", tt.Texts())
	}
	tt.RightClickAt(trisRect.Center())
	tt.Frame()
	if !tt.HasText("复制用量信息") {
		t.Fatalf("expected 复制用量信息 on unlinked row, texts=%v", tt.Texts())
	}
	if tt.HasText("在储藏室定位") || tt.HasText("快速领用 1 份") {
		t.Fatalf("unlinked row must not show Pantry actions, texts=%v", tt.Texts())
	}
	tt.SetClipboard("")
	if err := tt.Click("复制用量信息"); err != nil {
		t.Fatalf("Click 复制用量信息 on Tris-HCl failed: %v", err)
	}
	tt.Frame()
	gotTrisCopy := tt.Clipboard()
	if !strings.Contains(gotTrisCopy, "Tris-HCl") || !strings.Contains(gotTrisCopy, "50 mM") || !strings.Contains(gotTrisCopy, "100 mL") {
		t.Fatalf("expected Tris-HCl usage info copied, got %q", gotTrisCopy)
	}
}
