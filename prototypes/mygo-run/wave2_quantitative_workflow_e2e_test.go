package main

import (
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LLLin000/AsterCore/analysis"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
)

// TestWave2_QuantitativeAssay_LLMOffE2E verifies the complete 100% LLM-OFF Wave 2
// quantitative workflow:
//   - Blank notebook -> Component Browser insert SC-01/SC-07/SC-13/SC-28/SC-25/SC-26
//   - SC-24 heatmap insert reuses plate@1 without creating a duplicate plate
//   - SC-13 serial dilution reverse transfer + < 2 µL micro-pipette warning
//   - SC-28 data_table 4-state filter pills & distinct <LOD vs 未扩增 qualifiers
//   - SC-25 standard curve OLS -> 4PL UI switch + [LLOQ–ULOQ] + <LLOQ/>ULOQ + Undo/Redo
//   - SC-26 dose-response converged IC50 + flat non-convergence guard
//   - Scientific Run CCK-8 CSV import -> SC-24 读数热图 well exclusion -> Review heatmap & Tidy CSV
func TestWave2_QuantitativeAssay_LLMOffE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave2QuantVault")
	if err := os.MkdirAll(vaultRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	a.createBlankExperiment("")
	tab := sh.ActiveTab()
	if tab == nil || tab.FilePath == "" {
		t.Fatalf("expected active tab opened after createBlankExperiment, got %+v", tab)
	}
	relPath := tab.FilePath

	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt.Frame()

	scrollToTarget := func(target string) bool {
		t.Helper()
		if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 50 && r.Y+r.H <= 845 {
			return true
		}
		pt := ui.Point{X: 680, Y: 450}
		for i := 0; i < 42; i++ {
			tt.Scroll(pt, 0, -240)
			tt.Frame()
			if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 50 && r.Y+r.H <= 845 {
				return true
			}
		}
		for i := 0; i < 72; i++ {
			tt.Scroll(pt, 0, 240)
			tt.Frame()
			if r, ok := tt.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 50 && r.Y+r.H <= 845 {
				return true
			}
		}
		return false
	}

	clickUI := func(target string) {
		t.Helper()
		if !scrollToTarget(target) {
			t.Fatalf("UI target %q not visible after scroll; texts=%v", target, tt.Texts())
		}
		if err := tt.Click(target); err != nil {
			r, _ := tt.Find(target)
			var overlaps []string
			cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
			for _, ai := range tt.AccessAll() {
				if ai.Offscreen || ai.Bounds.W <= 0 || ai.Bounds.H <= 0 {
					continue
				}
				b := ai.Bounds
				if cx >= b.X && cx <= b.X+b.W && cy >= b.Y && cy <= b.Y+b.H {
					overlaps = append(overlaps, fmt.Sprintf("%s(%v,%.1f,%.1f,%.1fx%.1f)", ai.Name, ai.Role, b.X, b.Y, b.W, b.H))
				}
			}
			t.Fatalf("tt.Click(%q) failed: %v rect=(%.1f,%.1f %.1fx%.1f) overlaps=%v", target, err, r.X, r.Y, r.W, r.H, overlaps)
		}
		tt.Frame()
	}

	insertFromComponentBrowser := func(itemLabel string) {
		t.Helper()
		if tab := sh.ActiveTab(); tab != nil {
			if v := a.activeLiveViewForTab(*tab); v != nil {
				v.ComponentBrowserOpen = true
				sh.Invalidate()
				tt.Frame()
				clickUI(itemLabel)
				return
			}
		}
		clickUI("组件图库浏览")
		clickUI(itemLabel)
	}

	// 1. Insert SC-01 96-well plate + SC-07 groups, and verify SC-24 heatmap item reuses plate@1
	insertFromComponentBrowser("插入 96 孔板设计")
	insertFromComponentBrowser("插入 实验分组")
	insertFromComponentBrowser("插入 四状态孔板热图")

	ld1, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	var plateID, groupID string
	plateCount := 0
	for _, m := range ld1.Parsed.Modules {
		if m.Kind == "plate" {
			plateCount++
			if plateID == "" {
				plateID = m.ID
			}
		}
		if m.Kind == "group_table" && groupID == "" {
			groupID = m.ID
		}
	}
	if plateCount != 1 || plateID == "" || groupID == "" {
		t.Fatalf("expected exactly 1 plate@1 (reused by plate_heatmap) + group_table, got plateCount=%d plateID=%q groupID=%q", plateCount, plateID, groupID)
	}

	// Configure groups (Control, Drug A, Drug B, Blank) & explicit plate mapping on plate@1 via astercmd
	applyCmd := func(op astercmd.Operation) {
		t.Helper()
		ldCur, err := a.docStore.Open(relPath)
		if err != nil {
			t.Fatal(err)
		}
		res := astercmd.ExecuteBatch(ldCur.Source, astercmd.BatchRequest{
			Mode:       astercmd.ModeEdit,
			Operations: []astercmd.Operation{op},
		})
		if !res.OK {
			t.Fatalf("astercmd %s failed: %+v", op.CommandID, res.Error)
		}
		if err := a.commitDocumentEdit(relPath, res.NextSource, true); err != nil {
			t.Fatalf("commitDocumentEdit %s failed: %v", op.CommandID, err)
		}
		a.invalidateUI()
		tt.Frame()
	}

	applyCmd(astercmd.Operation{
		CommandID: "block.update",
		Args: map[string]any{
			"module_id": groupID,
			"props": map[string]any{
				"title": "CCK-8 药物敏感性分组",
				"rows": []any{
					map[string]any{"id": "g-ctrl", "name": "Control", "role": "control", "bio_n": 2, "tech_rep": 3, "wells_planned": 6},
					map[string]any{"id": "g-a", "name": "Drug A", "role": "treatment", "bio_n": 2, "tech_rep": 3, "wells_planned": 6},
					map[string]any{"id": "g-b", "name": "Drug B", "role": "treatment", "bio_n": 2, "tech_rep": 3, "wells_planned": 6},
					map[string]any{"id": "g-blank", "name": "Blank", "role": "blank", "bio_n": 1, "tech_rep": 3, "wells_planned": 3},
				},
			},
		},
	})

	wellAssign := map[string]any{
		"g-ctrl":  []any{"B2", "B3", "B4", "B5", "B6", "B7"},
		"g-a":     []any{"C2", "C3", "C4", "C5", "C6", "C7"},
		"g-b":     []any{"D2", "D3", "D4", "D5", "D6", "D7"},
		"g-blank": []any{"H10", "H11", "H12"},
	}
	sampleMap := map[string]any{
		"B2": "Ctrl-01", "B3": "Ctrl-01", "B4": "Ctrl-01", "B5": "Ctrl-02", "B6": "Ctrl-02", "B7": "Ctrl-02",
		"C2": "DrugA-01", "C3": "DrugA-01", "C4": "DrugA-01", "C5": "DrugA-02", "C6": "DrugA-02", "C7": "DrugA-02",
		"D2": "DrugB-01", "D3": "DrugB-01", "D4": "DrugB-01", "D5": "DrugB-02", "D6": "DrugB-02", "D7": "DrugB-02",
		"H10": "Blank-01", "H11": "Blank-01", "H12": "Blank-01",
	}
	repMap := map[string]any{
		"B2": 1, "B3": 2, "B4": 3, "B5": 1, "B6": 2, "B7": 3,
		"C2": 1, "C3": 2, "C4": 3, "C5": 1, "C6": 2, "C7": 3,
		"D2": 1, "D3": 2, "D4": 3, "D5": 1, "D6": 2, "D7": 3,
		"H10": 1, "H11": 2, "H12": 3,
	}
	roleMap := map[string]any{
		"B2": "negative_control", "B3": "negative_control", "B4": "negative_control",
		"B5": "negative_control", "B6": "negative_control", "B7": "negative_control",
		"C2": "sample", "C3": "sample", "C4": "sample", "C5": "sample", "C6": "sample", "C7": "sample",
		"D2": "sample", "D3": "sample", "D4": "sample", "D5": "sample", "D6": "sample", "D7": "sample",
		"H10": "blank", "H11": "blank", "H12": "blank",
	}
	applyCmd(astercmd.Operation{
		CommandID: "block.update",
		Args: map[string]any{
			"module_id": plateID,
			"props": map[string]any{
				"groups":     wellAssign,
				"samples":    sampleMap,
				"replicates": repMap,
				"roles":      roleMap,
			},
		},
	})

	// 2. Insert SC-13, SC-28, SC-25, SC-26 via Component Browser
	insertFromComponentBrowser("插入 系列稀释梯度")
	insertFromComponentBrowser("插入 数据表")
	insertFromComponentBrowser("插入 标准曲线")
	insertFromComponentBrowser("插入 剂量反应 / 动力学")

	ldInserted, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	var serialID, tableID, stdCurveID, doseRespID string
	for _, m := range ldInserted.Parsed.Modules {
		switch m.Kind {
		case "calculator":
			switch fmt.Sprint(m.Data["mode"]) {
			case "serial_dilution":
				serialID = m.ID
			case "standard_curve":
				stdCurveID = m.ID
			case "dose_response":
				doseRespID = m.ID
			}
		case "data_table":
			tableID = m.ID
		}
	}
	if serialID == "" || tableID == "" || stdCurveID == "" || doseRespID == "" {
		t.Fatalf("missing Wave 2 blocks: serial=%q table=%q std=%q dose=%q", serialID, tableID, stdCurveID, doseRespID)
	}
	// Verify newly inserted standard_curve & dose_response start genuinely empty (no fabricated points/arms)
	for _, m := range ldInserted.Parsed.Modules {
		if m.ID == stdCurveID {
			if inM, _ := m.Data["inputs"].(map[string]any); inM != nil {
				if pts, _ := inM["points"].([]any); len(pts) != 0 {
					t.Fatalf("newly inserted standard_curve MUST start empty, got %d points", len(pts))
				}
			}
		}
		if m.ID == doseRespID {
			if inM, _ := m.Data["inputs"].(map[string]any); inM != nil {
				if arms, _ := inM["arms"].([]any); len(arms) != 0 {
					t.Fatalf("newly inserted dose_response MUST start empty, got %d arms", len(arms))
				}
			}
		}
	}
	if !scrollToTarget("尚未录入标准点或绑定 Run 读数") {
		t.Fatalf("expected honest empty-state notice on newly inserted standard_curve; texts=%v", tt.Texts())
	}
	if !scrollToTarget("尚未录入剂量数据或绑定 Run 读数") {
		t.Fatalf("expected honest empty-state notice on newly inserted dose_response; texts=%v", tt.Texts())
	}

	// Configure SC-13 with 1:10 dilution at 12 µL/step (transfer 1.2 µL < 2 µL -> micro-pipette warning!)
	applyCmd(astercmd.Operation{
		CommandID: "block.update",
		Args: map[string]any{
			"module_id": serialID,
			"props": map[string]any{
				"inputs": map[string]any{
					"top_conc":        100.0,
					"conc_unit":       "µM",
					"dilution_factor": 10.0,
					"steps_count":     5,
					"step_volume_ul":  12.0,
					"dead_volume_ul":  0.0,
					"include_zero":    true,
				},
			},
		},
	})
	if !scrollToTarget("< 2 µL") && !scrollToTarget("微体积警报 (< 2 µL)") {
		t.Fatalf("expected SC-13 micro-pipette warning (<2 uL) rendered; texts=%v", tt.Texts())
	}

	// Configure SC-28 data_table with normal + below_lod (<LOD) + no_amplification (未扩增) + above_uloq + excluded rows
	applyCmd(astercmd.Operation{
		CommandID: "block.update",
		Args: map[string]any{
			"module_id": tableID,
			"props": map[string]any{
				"title":         "定量检测状态质控表",
				"container_ref": plateID,
				"columns": []any{
					map[string]any{"key": "well", "label": "孔位", "value_kind": "text"},
					map[string]any{"key": "sample", "label": "样本", "value_kind": "text"},
					map[string]any{"key": "conc", "label": "测得浓度", "unit": "µg/mL", "value_kind": "number"},
					map[string]any{"key": "status", "label": "状态", "value_kind": "text"},
				},
				"rows": []any{
					map[string]any{"well": "B2", "sample": "Ctrl-01", "conc": 124.5, "status": "ok"},
					map[string]any{"well": "C2", "sample": "DrugA-Low", "conc": nil, "status": "below_lod"},
					map[string]any{"well": "C5", "sample": "NTC-qPCR", "conc": nil, "status": "no_amplification"},
					map[string]any{"well": "D2", "sample": "DrugB-High", "conc": 1450.0, "status": "above_uloq"},
					map[string]any{"well": "D7", "sample": "DrugB-Outlier", "conc": 0.95, "status": "excluded"},
				},
			},
		},
	})
	hasTextOrFieldValue := func(want string) bool {
		if tt.HasText(want) {
			return true
		}
		for _, ai := range tt.AccessAll() {
			if ai.Value == want || ai.Name == want {
				return true
			}
		}
		return false
	}
	if !scrollToTarget("未扩增") || !tt.HasText("<LOD") {
		t.Fatalf("expected distinct <LOD and 未扩增 badges in SC-28 data_table; texts=%v", tt.Texts())
	}
	// Exercise SC-28 4-state filter pills without mutating rows
	hasExactText := func(want string) bool {
		for _, s := range tt.Texts() {
			if s == want {
				return true
			}
		}
		return false
	}
	allText := func() string { return strings.Join(tt.Texts(), "\n") }
	clickUI("缺失·<LOD")
	scrollToTarget("定量检测状态质控表")
	if txt := allText(); !hasExactText("<LOD") || !hasExactText("未扩增") || strings.Contains(txt, "1450") || hasExactText("已剔除孔") {
		t.Fatalf("expected 缺失·<LOD filter to keep below_lod + no_amplification only; texts=%v", tt.Texts())
	}
	clickUI("异常·排除")
	scrollToTarget("定量检测状态质控表")
	if txt := allText(); !strings.Contains(txt, "1450") || !hasExactText("已剔除孔") || hasExactText("<LOD") || hasExactText("未扩增") {
		t.Fatalf("expected 异常·排除 filter to keep above_uloq + excluded only; texts=%v", tt.Texts())
	}
	clickUI("正常")
	scrollToTarget("定量检测状态质控表")
	if txt := allText(); hasExactText("<LOD") || hasExactText("未扩增") || strings.Contains(txt, "1450") || hasExactText("已剔除孔") {
		t.Fatalf("expected 正常 filter to hide missing/abnormal badges; texts=%v", tt.Texts())
	}
	clickUI("全部")
	scrollToTarget("定量检测状态质控表")
	if txt := allText(); !hasExactText("<LOD") || !hasExactText("未扩增") || !strings.Contains(txt, "1450") || !hasExactText("已剔除孔") {
		t.Fatalf("expected 全部 filter to restore all SC-28 rows without mutation; texts=%v", tt.Texts())
	}
	_ = hasTextOrFieldValue
	ldAfterFilter, _ := a.docStore.Open(relPath)
	for _, m := range ldAfterFilter.Parsed.Modules {
		if m.ID == tableID {
			if rows, _ := m.Data["rows"].([]any); len(rows) != 5 {
				t.Fatalf("expected filtering not to mutate SC-28 data rows (want 5), got %d", len(rows))
			}
		}
	}

	// Populate explicit SC-25 Standard Curve points & unknowns, then test OLS -> click 4PL -> Undo -> Redo
	applyCmd(astercmd.Operation{
		CommandID: "block.update",
		Args: map[string]any{
			"module_id": stdCurveID,
			"props": map[string]any{
				"inputs": map[string]any{
					"model":     "ols",
					"conc_unit": "µg/mL",
					"points": []any{
						map[string]any{"x": 0.0, "y": 0.05},
						map[string]any{"x": 25.0, "y": 0.12},
						map[string]any{"x": 125.0, "y": 0.35},
						map[string]any{"x": 250.0, "y": 0.62},
						map[string]any{"x": 500.0, "y": 1.10},
						map[string]any{"x": 1000.0, "y": 1.98},
					},
					"unknowns": []any{
						map[string]any{"sample_id": "Lysate-A", "signal": 0.85, "dilution_factor": 10.0},
						map[string]any{"sample_id": "Lysate-Low", "signal": 0.06, "dilution_factor": 1.0},
						map[string]any{"sample_id": "Lysate-High", "signal": 2.40, "dilution_factor": 2.0},
					},
				},
			},
		},
	})
	if !scrollToTarget("4PL") {
		t.Fatalf("expected SC-25 4PL model pill visible; texts=%v", tt.Texts())
	}
	if !tt.HasText("<LLOQ") || !tt.HasText(">ULOQ") {
		t.Fatalf("expected SC-25 default unknowns to display <LLOQ and >ULOQ range flags; texts=%v", tt.Texts())
	}
	clickUI("4PL")
	ld4pl, _ := a.docStore.Open(relPath)
	found4PL := false
	for _, m := range ld4pl.Parsed.Modules {
		if m.ID == stdCurveID {
			if inM, _ := m.Data["inputs"].(map[string]any); inM != nil && fmt.Sprint(inM["model"]) == "4pl" {
				found4PL = true
			}
		}
	}
	if !found4PL {
		t.Fatalf("clicking 4PL button did not persist model=4pl to AsterML")
	}
	// Undo -> verify back to OLS, then Redo -> verify back to 4PL
	a.undoActiveLiveDoc()
	tt.Frame()
	ldUndo, _ := a.docStore.Open(relPath)
	for _, m := range ldUndo.Parsed.Modules {
		if m.ID == stdCurveID {
			if inM, _ := m.Data["inputs"].(map[string]any); inM == nil || fmt.Sprint(inM["model"]) != "ols" {
				t.Fatalf("expected Undo to revert SC-25 model back to ols, got %v", inM)
			}
		}
	}
	a.redoActiveLiveDoc()
	tt.Frame()
	ldRedo, _ := a.docStore.Open(relPath)
	for _, m := range ldRedo.Parsed.Modules {
		if m.ID == stdCurveID {
			if inM, _ := m.Data["inputs"].(map[string]any); inM == nil || fmt.Sprint(inM["model"]) != "4pl" {
				t.Fatalf("expected Redo to restore SC-25 model to 4pl, got %v", inM)
			}
		}
	}
	// Switch back to OLS on SC-25 for clean linear R² display & Configure SC-26 with Drug A (converged IC50) + Flat Guard arm (non-converged!)
	clickUI("OLS")
	applyCmd(astercmd.Operation{
		CommandID: "block.update",
		Args: map[string]any{
			"module_id": doseRespID,
			"props": map[string]any{
				"title": "药物剂量响应 (含不收敛守卫)",
				"inputs": map[string]any{
					"curve_mode": "dose_response",
					"x_label":    "浓度 (nM)",
					"y_label":    "相对活力 (%)",
					"arms": []any{
						map[string]any{
							"group_name": "Drug A",
							"points": []any{
								map[string]any{"x": 0.1, "y": 98.2}, map[string]any{"x": 0.1, "y": 99.1},
								map[string]any{"x": 1.0, "y": 92.4}, map[string]any{"x": 1.0, "y": 90.8},
								map[string]any{"x": 10.0, "y": 64.5}, map[string]any{"x": 10.0, "y": 66.0},
								map[string]any{"x": 100.0, "y": 18.2}, map[string]any{"x": 100.0, "y": 16.5},
								map[string]any{"x": 1000.0, "y": 5.8}, map[string]any{"x": 1000.0, "y": 6.2},
							},
						},
						map[string]any{
							"group_name": "Flat Guard",
							"points": []any{
								map[string]any{"x": 0.1, "y": 99.0},
								map[string]any{"x": 1.0, "y": 99.2},
								map[string]any{"x": 10.0, "y": 98.8},
								map[string]any{"x": 100.0, "y": 99.1},
								map[string]any{"x": 1000.0, "y": 98.9},
							},
						},
					},
				},
			},
		},
	})
	if !scrollToTarget("Drug A") || !tt.HasText("Flat Guard") {
		t.Fatalf("expected SC-26 Drug A and Flat Guard arms visible; texts=%v", tt.Texts())
	}
	// Verify underlying math: Drug A converges with positive IC50, Flat Guard rejects non-converged IC50
	ldDose, _ := a.docStore.Open(relPath)
	for _, m := range ldDose.Parsed.Modules {
		if m.ID == doseRespID {
			res := asterdoc.EvalCalculatorWithActuals(ldDose.Parsed, m.Data, nil)
			if res.Err != nil || len(res.Rows) != 2 {
				t.Fatalf("expected 2 dose_response summary rows, got %+v err=%v", res.Rows, res.Err)
			}
			if res.Rows[0].Amount <= 0 || res.Rows[0].Note == "未收敛" {
				t.Fatalf("expected Drug A arm converged IC50, got %+v", res.Rows[0])
			}
			if !strings.HasPrefix(res.Rows[1].Note, "未收敛") || res.Rows[1].Amount != 0 {
				t.Fatalf("expected Flat Guard arm non-convergence guard '未收敛', got %+v", res.Rows[1])
			}
		}
	}

	shotsDir := strings.TrimSpace(os.Getenv("ASTERLAB_W2_SHOTS_DIR"))
	dumpDir := strings.TrimSpace(os.Getenv("ASTERLAB_W2_DUMP_DIR"))
	savePNG := func(tester *ui.Tester, name string) {
		if shotsDir == "" {
			return
		}
		_ = os.MkdirAll(shotsDir, 0o755)
		if f, err := os.Create(filepath.Join(shotsDir, name)); err == nil {
			_ = png.Encode(f, tester.Image())
			_ = f.Close()
		}
	}

	// Capture Desktop Design screenshots (SC-13 top + SC-28/SC-25/SC-26 lower) & Mobile 402x874
	scrollToTarget("连续梯度稀释")
	savePNG(tt, "w2_quantitative_desktop.png")
	scrollToTarget("标准曲线拟合与反算")
	savePNG(tt, "w2_quantitative_desktop_lower.png")

	ttMob := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMob.Frame()
	mobPt := ui.Point{X: 201, Y: 437}
	for i := 0; i < 16; i++ {
		ttMob.Scroll(mobPt, 0, -240)
		ttMob.Frame()
	}
	savePNG(ttMob, "w2_quantitative_mobile.png")

	ldDesignFinal, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	designSourceSnapshot := ldDesignFinal.Source
	if dumpDir != "" {
		_ = os.MkdirAll(dumpDir, 0o755)
		_ = os.WriteFile(filepath.Join(dumpDir, "w2_quantitative_design.md"), []byte(designSourceSnapshot), 0o644)
	}

	// 3. Start Scientific Run -> Import 96-well CCK-8 CSV -> SC-24 读数热图 -> Exclude D7 -> Review & Tidy CSV
	t0 := time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC)
	run, err := asterdoc.StartScientificRun(relPath, designSourceSnapshot, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun failed: %v", err)
	}
	var plateOp, tableOp *asterdoc.RunOperationRecord
	for i := range run.Operations {
		if run.Operations[i].ContainerID == plateID && plateOp == nil {
			plateOp = &run.Operations[i]
		}
		if run.Operations[i].ModuleID == tableID && run.Operations[i].Kind == "data_table" {
			tableOp = &run.Operations[i]
		}
	}
	if tableOp == nil {
		t.Fatalf("expected Run data_table operation for %s, ops=%+v", tableID, run.Operations)
	}
	if plateOp == nil {
		// Create synthetic operation reference for RenderRunPlatePanel if no step-level op targeted plateID directly
		plateOp = &asterdoc.RunOperationRecord{
			OperationID: tableOp.OperationID,
			ModuleID:    tableOp.ModuleID,
			Kind:        tableOp.Kind,
			ContainerID: plateID,
			ResolvedWells: []string{"B2", "B3", "B4", "B5", "B6", "B7", "C2", "C3", "C4", "C5", "C6", "C7", "D2", "D3", "D4", "D5", "D6", "D7", "H10", "H11", "H12"},
		}
	}

	cck8CSV := strings.Join([]string{
		"Row,1,2,3,4,5,6,7,8,9,10,11,12",
		"A,,,,,,,,,,,,",
		"B,,0.812,0.798,0.806,0.820,0.804,0.810,,,,,",
		"C,,0.415,0.408,0.422,0.412,0.419,0.404,,,,,",
		"D,,0.240,0.248,0.236,0.244,0.239,0.950,,,,,",
		"E,,,,,,,,,,,,",
		"F,,,,,,,,,,,,",
		"G,,,,,,,,,,,,",
		"H,,,,,,,,,,0.095,0.098,0.096",
	}, "\n")
	if err := asterdoc.ImportRunPlateReadout(run, tableOp.OperationID, plateID, "cck8_wave2_readout.csv", []byte(cck8CSV), labio.PlateImportOptions{}, t0.Add(time.Minute)); err != nil {
		t.Fatalf("ImportRunPlateReadout failed: %v", err)
	}
	if tableOp.Readout == nil || tableOp.Readout.AnalysisSummary != nil || len(run.Analyses) != 0 {
		t.Fatalf("generic ImportRunPlateReadout MUST NOT auto-run CCK-8 summary, got %+v analyses=%+v", tableOp.Readout, run.Analyses)
	}
	if err := a.vault.SaveRun(run); err != nil {
		t.Fatal(err)
	}

	// Render Run Plate Panel -> Switch to 读数热图 (SC-24) -> Select D7 -> Empty reason rejected -> Custom reason exclude -> Restore -> Re-exclude
	ttRun := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a.renderRunPlatePanel(relPath, run, plateOp)
	}, 1240, 860, ui.TesterOptions{Dark: false})
	ttRun.Frame()
	if !ttRun.HasText("读数热图") {
		t.Fatalf("expected 读数热图 switcher button on plate@1 panel, texts=%v", ttRun.Texts())
	}
	if err := ttRun.Click("读数热图"); err != nil {
		t.Fatalf("ttRun.Click(读数热图): %v", err)
	}
	ttRun.Frame()
	if err := ttRun.Click("D7"); err != nil {
		t.Fatalf("ttRun.Click(D7): %v", err)
	}
	ttRun.Frame()
	// 1) Empty reason must be rejected cleanly
	if err := ttRun.Click("排除该孔"); err != nil {
		t.Fatalf("ttRun.Click(排除该孔 empty reason): %v", err)
	}
	ttRun.Frame()
	if a.runErrByDoc[relPath] == "" || !strings.Contains(a.runErrByDoc[relPath], "必须填写原因") {
		t.Fatalf("expected empty-reason exclusion rejection in a.runErrByDoc, got %q", a.runErrByDoc[relPath])
	}
	if runsCheck := a.loadRunsForDesign(relPath); len(runsCheck) != 1 || runsCheck[0].WellStatuses[plateID]["D7"].ExcludeFromAnalysis {
		t.Fatalf("empty-reason exclusion must NOT exclude D7: %+v", runsCheck[0].WellStatuses[plateID]["D7"])
	}
	// 2) Focus 异常原因 input, type custom reason, click 排除该孔
	focusedReason := false
	for _, ai := range ttRun.AccessAll() {
		if ai.Role == ui.RoleTextField && ai.Name == "异常原因" && ai.Bounds.W > 0 && ai.Bounds.H > 0 {
			ttRun.ClickAt(ui.Point{X: ai.Bounds.X + ai.Bounds.W*0.5, Y: ai.Bounds.Y + ai.Bounds.H*0.5})
			focusedReason = true
			break
		}
	}
	if !focusedReason {
		t.Fatalf("could not focus 异常原因 text field in Run plate panel")
	}
	ttRun.Frame()
	ttRun.Type("D7 气泡离群")
	ttRun.Frame()
	if err := ttRun.Click("排除该孔"); err != nil {
		t.Fatalf("ttRun.Click(排除该孔 with reason): %v", err)
	}
	ttRun.Frame()
	runsExcl := a.loadRunsForDesign(relPath)
	if !runsExcl[0].WellStatuses[plateID]["D7"].ExcludeFromAnalysis || runsExcl[0].WellStatuses[plateID]["D7"].AnalysisExcludeReason != "D7 气泡离群" {
		t.Fatalf("expected D7 ExcludeFromAnalysis=true & AnalysisExcludeReason='D7 气泡离群', got %+v", runsExcl[0].WellStatuses[plateID]["D7"])
	}
	// 3) Click 恢复该孔 -> verifies restore clears reason cleanly
	if err := ttRun.Click("恢复该孔"); err != nil {
		t.Fatalf("ttRun.Click(恢复该孔): %v", err)
	}
	ttRun.Frame()
	runsRestored := a.loadRunsForDesign(relPath)
	if runsRestored[0].WellStatuses[plateID]["D7"].ExcludeFromAnalysis || runsRestored[0].WellStatuses[plateID]["D7"].AnalysisExcludeReason != "" {
		t.Fatalf("expected 恢复该孔 to clear ExcludeFromAnalysis & AnalysisExcludeReason, got %+v", runsRestored[0].WellStatuses[plateID]["D7"])
	}
	// 4) Re-exclude D7 with custom reason so downstream Review/CSV reflect excluded D7
	if err := ttRun.Click("排除该孔"); err != nil {
		t.Fatalf("ttRun.Click(排除该孔 re-exclude): %v", err)
	}
	ttRun.Frame()

	reloadedRuns := a.loadRunsForDesign(relPath)
	if len(reloadedRuns) != 1 {
		t.Fatalf("expected 1 saved run after heatmap exclusion, got %d", len(reloadedRuns))
	}
	updatedRun := reloadedRuns[0]
	if !updatedRun.WellStatuses[plateID]["D7"].ExcludeFromAnalysis || updatedRun.WellStatuses[plateID]["D7"].AnalysisExcludeReason != "D7 气泡离群" {
		t.Fatalf("expected D7 re-excluded with custom reason, got %+v", updatedRun.WellStatuses[plateID]["D7"])
	}
	// Verify Design document was NOT mutated by Run actions
	ldAfterRun, _ := a.docStore.Open(relPath)
	if ldAfterRun.Source != designSourceSnapshot {
		t.Fatalf("Run heatmap exclusion must NOT mutate Design .md source")
	}

	// Open Review UI -> explicitly choose Blank 组扣除 + 运行分析 -> verify unit-level n=2, 20.4%, Blank校正
	ttRev := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a.renderScientificRunReviewPanel(relPath, "CCK-8 定量实验", designSourceSnapshot, reloadedRuns)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRev.Frame()
	clickRev := func(target string) {
		t.Helper()
		revPt := ui.Point{X: 680, Y: 450}
		for i := 0; i < 20; i++ {
			if r, ok := ttRev.Find(target); ok && r.W > 0 && r.H > 0 && r.Y >= 30 && r.Y+r.H <= 860 {
				break
			}
			ttRev.Scroll(revPt, 0, -240)
			ttRev.Frame()
		}
		if err := ttRev.Click(target); err != nil {
			t.Fatalf("ttRev.Click(%q): %v", target, err)
		}
		ttRev.Frame()
	}
	// Default blank mode is already "按 Blank 组扣除" inside components.Select; click 运行分析 directly.
	clickRev("运行分析")

	revText := strings.Join(ttRev.Texts(), "\n")
	if !strings.Contains(revText, "Blank校正") || !strings.Contains(revText, "独立单位 n=2 (有效孔 5)") || !strings.Contains(revText, "20.4%") {
		t.Fatalf("expected Review UI to render Blank校正, 独立单位 n=2 (有效孔 5), and 20.4%%, got:\n%s", revText)
	}

	reloadedAfterAnalysis := a.loadRunsForDesign(relPath)
	var drugBSum *asterdoc.RunCCK8Group
	for _, rec := range reloadedAfterAnalysis[0].Analyses {
		if rec.CCK8 != nil {
			for i := range rec.CCK8.Groups {
				if rec.CCK8.Groups[i].Group == "g-b" {
					drugBSum = &rec.CCK8.Groups[i]
				}
			}
		}
	}
	if drugBSum == nil || drugBSum.UnitN != 2 || drugBSum.WellN != 5 || drugBSum.SD >= 0.001 || math.Abs(drugBSum.RelativeActivity-0.2038) > 0.002 {
		t.Fatalf("expected persisted unit-level Drug B UnitN=2 WellN=5 SD<0.001 RelActivity≈0.2038, got %+v", drugBSum)
	}

	// Verify ExportRunTidyCSV reflects Excluded=true and custom reason on D7
	tidyCSV, err := asterdoc.ExportRunTidyCSV(reloadedAfterAnalysis[0], "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tidyCSV), "D7") || !strings.Contains(string(tidyCSV), "D7 气泡离群") {
		t.Fatalf("expected ExportRunTidyCSV to record D7 custom exclude reason, got:\n%s", string(tidyCSV))
	}
	if dumpDir != "" {
		_ = os.MkdirAll(dumpDir, 0o755)
		if b, jerr := json.MarshalIndent(reloadedAfterAnalysis[0], "", "  "); jerr == nil {
			_ = os.WriteFile(filepath.Join(dumpDir, "w2_gate_cck8_run.json"), b, 0o644)
		}
		_ = os.WriteFile(filepath.Join(dumpDir, "w2_gate_cck8_tidy.csv"), tidyCSV, 0o644)
	}

	clickRev("读数热图")
	savePNG(ttRev, "w2_gate_review_cck8_heatmap.png")
	_ = shell.ModeEdit
	_ = analysis.Raw
}

// TestWave2_LinkedBCAWorkflow_UIE2E exercises SC-13 -> plate@1 concentration/dilution layers ->
// multi-metric Run CSV import -> Review BCA standard curve UI binding -> dilution-corrected unknowns -> mobile/desktop screenshots.
func TestWave2_LinkedBCAWorkflow_UIE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave2BCAVault")
	if err := os.MkdirAll(vaultRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	a.createBlankExperiment("")
	tab := sh.ActiveTab()
	if tab == nil || tab.FilePath == "" {
		t.Fatalf("expected active tab, got %+v", tab)
	}
	relPath := tab.FilePath

	designSrc := "---\ntitle: BCA 蛋白定量联调实验\n---\n\n" +
		"```asterlab\nkind: calculator\nid: calc-bca-ladder\nschema: 1\nmode: serial_dilution\ntitle: BSA 标准品 2 倍梯度稀释\ninputs:\n  top_conc: 1000\n  conc_unit: µg/mL\n  dilution_factor: 2\n  steps_count: 6\n  step_volume_ul: 200\n  dead_volume_ul: 20\n  include_zero: true\n```\n\n" +
		"```asterlab\nkind: group_table\nid: grp-bca\nschema: 1\nrows:\n  - {id: g-std, name: BSA Standard, role: standard, independent_n: 7, technical_repeats: 1}\n  - {id: g-unk, name: Lysate Unknowns, role: treatment, independent_n: 3, technical_repeats: 1}\n```\n\n" +
		"```asterlab\nkind: plate\nid: plate-bca\nschema: 1\nformat: 96\ntitle: BCA Protein Assay Plate\ngroups:\n" +
		"  g-std: [A1, A2, A3, A4, A5, A6, A7]\n  g-unk: [B1, B2, B3, B4]\n" +
		"roles:\n  A1: standard\n  A2: standard\n  A3: standard\n  A4: standard\n  A5: standard\n  A6: standard\n  A7: standard\n  B1: sample\n  B2: sample\n  B3: sample\n  B4: sample\n" +
		"samples:\n  A1: BSA-0\n  A2: BSA-31.25\n  A3: BSA-62.5\n  A4: BSA-125\n  A5: BSA-250\n  A6: BSA-500\n  A7: BSA-1000\n  B1: Lysate-A\n  B2: Lysate-A\n  B3: Lysate-Low\n  B4: Lysate-High\n" +
		"replicates:\n  B1: 1\n  B2: 2\n" +
		"layers:\n  concentration:\n    A1: \"0\"\n    A2: \"31.25\"\n    A3: \"62.5\"\n    A4: \"125\"\n    A5: \"250\"\n    A6: \"500\"\n    A7: \"1000\"\n  dilution_factor:\n    B1: \"10\"\n    B2: \"10\"\n    B3: \"1\"\n    B4: \"2\"\n```\n\n" +
		"```asterlab\nkind: data_table\nid: dt-bca\nschema: 1\ntitle: BCA 酶标仪读数\ncontainer_ref: plate-bca\n" +
		"columns:\n  - {key: well, label: 孔位, value_kind: text}\n  - {key: OD562, label: OD562, value_kind: number, unit: AU}\n  - {key: OD600, label: OD600, value_kind: number, unit: AU}\n" +
		"rows:\n  - {well: A1, OD562: 0.08}\n```\n"

	if err := a.commitDocumentEdit(relPath, designSrc, true); err != nil {
		t.Fatalf("commitDocumentEdit BCA design: %v", err)
	}
	dumpDir := strings.TrimSpace(os.Getenv("ASTERLAB_W2_DUMP_DIR"))
	shotsDir := strings.TrimSpace(os.Getenv("ASTERLAB_W2_SHOTS_DIR"))
	if dumpDir != "" {
		_ = os.MkdirAll(dumpDir, 0o755)
		_ = os.WriteFile(filepath.Join(dumpDir, "w2_gate_bca_design.md"), []byte(designSrc), 0o644)
	}

	t0 := time.Date(2026, 12, 15, 3, 20, 0, 0, time.UTC)
	run, err := asterdoc.StartScientificRun(relPath, designSrc, 1, t0)
	if err != nil {
		t.Fatal(err)
	}
	bcaTableOpID := ""
	for _, op := range run.Operations {
		if op.Kind == "data_table" {
			bcaTableOpID = op.OperationID
			break
		}
	}
	if bcaTableOpID == "" {
		t.Fatalf("expected data_table operation in BCA run, got %+v", run.Operations)
	}
	bcaCSV := strings.Join([]string{
		"Well,OD562,OD600",
		"A1,0.080,0.041",
		"A2,0.13625,0.042",
		"A3,0.1925,0.043",
		"A4,0.305,0.044",
		"A5,0.530,0.045",
		"A6,0.980,0.047",
		"A7,1.880,0.050",
		"B1,0.8774,0.046",
		"B2,0.8774,0.046",
		"B3,0.090,0.041",
		"B4,2.150,0.052",
	}, "\n")
	if err := asterdoc.ImportRunPlateReadout(run, bcaTableOpID, "plate-bca", "bca_multi_metric.csv", []byte(bcaCSV), labio.PlateImportOptions{}, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := a.vault.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	runs := a.loadRunsForDesign(relPath)

	ttRev := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a.renderScientificRunReviewPanel(relPath, "BCA 蛋白定量联调实验", designSrc, runs)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRev.Frame()
	// Default selectors are already OD562 / BCA 标准曲线反算 / OLS inside components.Select; click 运行分析 directly.
	for _, btn := range []string{"运行分析"} {
		pt := ui.Point{X: 680, Y: 450}
		for i := 0; i < 12; i++ {
			if r, ok := ttRev.Find(btn); ok && r.W > 0 && r.H > 0 && r.Y >= 30 && r.Y+r.H <= 860 {
				break
			}
			ttRev.Scroll(pt, 0, -200)
			ttRev.Frame()
		}
		if err := ttRev.Click(btn); err != nil {
			t.Fatalf("ttRev.Click(%q): %v", btn, err)
		}
		ttRev.Frame()
	}
	bcaTxt := strings.Join(ttRev.Texts(), "\n")
	for _, want := range []string{"R² = 1.0000", "校准接受范围", "4430.00 µg/mL", "<LLOQ", ">ULOQ"} {
		if !strings.Contains(bcaTxt, want) {
			t.Fatalf("BCA Review UI missing %q, got:\n%s", want, bcaTxt)
		}
	}

	ttMob := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a.renderScientificRunReviewPanel(relPath, "BCA 蛋白定量联调实验", designSrc, a.loadRunsForDesign(relPath))
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMob.Frame()
	for i := 0; i < 4; i++ {
		ttMob.Scroll(ui.Point{X: 201, Y: 437}, 0, -180)
		ttMob.Frame()
	}

	if shotsDir != "" {
		_ = os.MkdirAll(shotsDir, 0o755)
		if f, err := os.Create(filepath.Join(shotsDir, "w2_gate_review_bca_linked.png")); err == nil {
			_ = png.Encode(f, ttRev.Image())
			_ = f.Close()
		}
		if f, err := os.Create(filepath.Join(shotsDir, "w2_gate_mobile_402x874.png")); err == nil {
			_ = png.Encode(f, ttMob.Image())
			_ = f.Close()
		}
	}
}
