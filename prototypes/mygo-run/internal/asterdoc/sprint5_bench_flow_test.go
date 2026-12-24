package asterdoc

import (
	"strings"
	"testing"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
)

func TestSprint5StepTitleNormalizationAndAnchorGuard(t *testing.T) {
	// Sequential (MyGo ui.Tester shares process signal graph).

	// 1. Strip duplicate numeric prefixes so step badges never render "1 1. ..."
	cases := []struct {
		num  string
		raw  string
		want string
	}{
		{"1", "1. 细胞换液与DAPI染色", "1. 细胞换液与DAPI染色"},
		{"1", "1 1. 细胞换液与DAPI染色", "1. 细胞换液与DAPI染色"},
		{"1", "01、细胞换液与DAPI染色", "1. 细胞换液与DAPI染色"},
		{"2", "Step 2: PBS 润洗 3 次", "2. PBS 润洗 3 次"},
		{"3", "第 3 步 避光孵育", "3. 避光孵育"},
		{"1", "细胞换液与DAPI染色", "1. 细胞换液与DAPI染色"},
	}
	for _, tc := range cases {
		if got := FormatStepHeaderDisplay(tc.num, tc.raw); got != tc.want {
			t.Errorf("FormatStepHeaderDisplay(%q, %q) = %q, want %q", tc.num, tc.raw, got, tc.want)
		}
	}

	// 2. GuardStepHeadingPrefix restores `#@ ` if accidentally deleted while title remains non-empty
	prev := "#@ 1. 细胞换液与DAPI染色\n吸弃旧培养基。"
	deletedPrefix := "1. 细胞换液与DAPI染色\n吸弃旧培养基。"
	guarded, changed := GuardStepHeadingPrefix(prev, deletedPrefix)
	if !changed {
		t.Fatalf("expected GuardStepHeadingPrefix to restore deleted #@ prefix")
	}
	if !strings.HasPrefix(guarded, "#@ ") {
		t.Fatalf("expected guarded line to start with '#@ ', got %q", guarded)
	}
	if !strings.Contains(guarded, "细胞换液与DAPI染色") {
		t.Fatalf("expected title content preserved, got %q", guarded)
	}

	// Deleting the entire line empty is allowed (user intentionally removed the step)
	clearedLine := "\n吸弃旧培养基。"
	guardedEmpty, changedEmpty := GuardStepHeadingPrefix(prev, clearedLine)
	if changedEmpty || guardedEmpty != clearedLine {
		t.Fatalf("expected empty line deletion to be allowed, got (%q, %v)", guardedEmpty, changedEmpty)
	}

	// 3. Active heading line still hides raw `#@` behind the step pill replacement
	src := "#@ 1. 细胞换液与DAPI染色\n\n吸弃旧培养基，每孔加入 2 mL 新鲜培养基，DAPI 染色 10 min。"
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	tok := theme.GetTokens(nil)
	_, repls, _ := ComputeLivePreviewDecorations(src, 0, true, nil, tok, doc, 0, true, nil, nil)
	foundStepPill := false
	for _, r := range repls {
		if r.Start == 0 && strings.HasPrefix(r.Label, "STEP") {
			foundStepPill = true
			break
		}
	}
	if !foundStepPill {
		t.Fatalf("expected active #@ heading line to keep STEP pill replacement so raw #@ stays hidden, got %+v", repls)
	}

	// 4. ExtractStepBodyProse recovers the step instructions beneath `#@ 1. ...`
	prose := ExtractStepBodyProse(src, "", "1")
	if !strings.Contains(prose, "吸弃旧培养基") || !strings.Contains(prose, "DAPI 染色 10 min") {
		t.Fatalf("expected ExtractStepBodyProse to return step instructions, got %q", prose)
	}
}

func TestSprint5WBMembraneLongAntibodyClippedWithinCard(t *testing.T) {
	// Sequential (MyGo ui.Tester shares process signal graph).

	wb := coreasterdoc.DefaultWBMembraneModel()
	wb.Title = "WB 裁膜与条带校准"
	if len(wb.Strips) == 0 {
		t.Fatalf("expected default WB membrane strips")
	}
	longAb := "Anti-COL1A1 + Anti-Vinculin"
	wb.Strips[0].PrimaryAntibody = longAb
	wb.Strips[0].HostSpecies = "Rabbit / Mouse"

	data := coreasterdoc.SerializeWBMembraneToAttachment("wb-s5", wb.Title, wb)
	doc := &Document{
		Modules: []Module{{
			Kind: "attachment",
			ID:   "wb-s5",
			Data: data,
		}},
	}
	v := &View{
		Doc:           doc,
		Mode:          ModeDesign,
		UnifiedLive:   true,
		MobileCompact: true,
	}

	// Mobile 402px viewport — narrowest real target where overflow was captured in Round 5
	tt := ui.NewTesterWith(func() {
		v.renderAttachment(data)
	}, 402, 874, ui.TesterOptions{})

	if !tt.HasText("WB 裁膜与条带校准") {
		t.Fatalf("expected WB membrane title rendered")
	}
	// Verify card title and long antibody text stay strictly within the 402px mobile viewport (clipped by wb-membrane-clip).
	if titleRect, found := tt.Find("WB 裁膜与条带校准"); !found {
		t.Fatalf("expected WB membrane title bounds")
	} else if titleRect.X+titleRect.W > 402.5 {
		t.Fatalf("expected WB membrane title width <= viewport (402), got right=%.1f", titleRect.X+titleRect.W)
	}
	if abRect, found := tt.Find(longAb + " (Rabbit / Mouse)"); found {
		if abRect.X+abRect.W > 402.5 {
			t.Fatalf("antibody pill overflows 402px mobile card edge: abRight=%.1f > 402", abRect.X+abRect.W)
		}
	}
}

func TestSprint5DarkModeDataTableImportButtonRestrained(t *testing.T) {
	// Sequential (MyGo ui.Tester shares process signal graph).

	darkTheme := theme.DarkTheme()
	tok := theme.GetTokens(darkTheme)
	if tok.Text == tok.Surface {
		t.Fatalf("expected dark mode tok.Text and tok.Surface to be distinct")
	}

	dtData := map[string]any{
		"id":      "dt-s5",
		"kind":    "data_table",
		"title":   "CCK-8 OD450 读数",
		"columns": []any{"well", "od450"},
		"rows": []any{
			map[string]any{"well": "A1", "od450": 1.23},
		},
	}
	plData := map[string]any{
		"id":     "pl-s5",
		"kind":   "plate",
		"format": 96,
	}
	doc := &Document{
		Modules: []Module{
			{Kind: "plate", ID: "pl-s5", Data: plData},
			{Kind: "data_table", ID: "dt-s5", Data: dtData},
		},
	}
	v := &View{
		Doc:         doc,
		Mode:        ModeDesign,
		UnifiedLive: true,
		OnImportPlateMatrixFile: func(string) {
		},
	}

	tt := ui.NewTesterWith(func() {
		ui.Current().SetTheme(darkTheme)
		v.renderDataTable(dtData)
	}, 1024, 720, ui.TesterOptions{})

	btnRect, ok := tt.Find("粘贴/导入 8×12")
	if !ok {
		t.Fatalf("expected '粘贴/导入 8×12' button to render")
	}
	if !tt.HasText("↓ 粘贴/导入 8×12") {
		t.Fatalf("expected '↓ 粘贴/导入 8×12' label visible in dark mode")
	}
	// Guard against regression to solid white primary fill (tok.Text) in dark mode
	img := tt.Image()
	if img != nil && btnRect.W > 8 && btnRect.H > 8 {
		// Sample background pixel near inner left edge (avoiding centered glyph strokes)
		c := img.At(int(btnRect.X)+3, int(btnRect.Y)+3)
		r, g, b, _ := c.RGBA()
		lum := 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(b>>8)
		if lum > 160 {
			t.Fatalf("dark mode 粘贴/导入 8×12 button background is glaring white: rgb=(%d,%d,%d) lum=%.1f", r>>8, g>>8, b>>8, lum)
		}
	}
}

func TestSprint5ChecklistRendersInteractiveCheckboxCleanly(t *testing.T) {
	// Sequential (MyGo ui.Tester shares process signal graph).

	// 1. Raw markdown task-list lines render checkbox Replacements on BOTH inactive AND active lines
	md := "- [ ] 预热培养基至 37 °C\n- [x] 检查细胞密度达到 80%"
	tok := theme.GetTokens(nil)
	for _, activeLn := range []int{-1, 0, 1} {
		_, repls, _ := ComputeLivePreviewDecorations(md, activeLn, activeLn >= 0, nil, tok, nil, 0, true, nil, nil)
		checkCount := 0
		for _, r := range repls {
			if r.Label == "未完成" || r.Label == "已完成" {
				checkCount++
			}
		}
		if checkCount != 2 {
			t.Fatalf("activeLine=%d: expected 2 interactive checkbox replacements, got %d (%+v)", activeLn, checkCount, repls)
		}
	}

	// 2. stripRawTaskListPrefix removes accidental raw "- [ ] " prefix from checklist labels
	if got := stripRawTaskListPrefix("- [ ] 准备无菌吸头"); got != "准备无菌吸头" {
		t.Fatalf("stripRawTaskListPrefix = %q, want %q", got, "准备无菌吸头")
	}
	if got := stripRawTaskListPrefix("* [x] 紫外灭菌 30 min"); got != "紫外灭菌 30 min" {
		t.Fatalf("stripRawTaskListPrefix = %q, want %q", got, "紫外灭菌 30 min")
	}

	// 3. Checklist module renders without exposing literal "- [ ]" text
	chkData := map[string]any{
		"id":    "chk-s5",
		"kind":  "checklist",
		"title": "实验前准备",
		"items": []any{
			map[string]any{"id": "i1", "label": "- [ ] 预热 PBS 缓冲液", "done": false},
			map[string]any{"id": "i2", "label": "配置 DAPI 工作液", "done": true},
		},
	}
	v := &View{
		Doc:         &Document{Modules: []Module{{Kind: "checklist", ID: "chk-s5", Data: chkData}}},
		Mode:        ModeDesign,
		UnifiedLive: true,
	}
	tt := ui.NewTesterWith(func() {
		v.renderChecklist(chkData)
	}, 402, 480, ui.TesterOptions{})

	if !tt.HasText("预热 PBS 缓冲液") || !tt.HasText("配置 DAPI 工作液") {
		t.Fatalf("expected checklist item labels rendered cleanly")
	}
	if tt.HasText("- [ ]") {
		t.Fatalf("checklist must not render literal raw '- [ ]' text")
	}
}
