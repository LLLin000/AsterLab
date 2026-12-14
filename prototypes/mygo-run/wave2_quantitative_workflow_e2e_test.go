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
	if txt := allText(); !hasExactText("<LOD") || !hasExactText("未扩增") || strings.Contains(txt, "1450") || hasExactText("已排除") {
		t.Fatalf("expected 缺失·<LOD filter to keep below_lod + no_amplification only; texts=%v", tt.Texts())
	}
	clickUI("异常·排除")
	if txt := allText(); !strings.Contains(txt, "1450") || !hasExactText("已排除") || hasExactText("<LOD") || hasExactText("未扩增") {
		t.Fatalf("expected 异常·排除 filter to keep above_uloq + excluded only; texts=%v", tt.Texts())
	}
	clickUI("正常")
	if txt := allText(); hasExactText("<LOD") || hasExactText("未扩增") || strings.Contains(txt, "1450") || hasExactText("已排除") {
		t.Fatalf("expected 正常 filter to hide missing/abnormal badges; texts=%v", tt.Texts())
	}
	clickUI("全部")
	if txt := allText(); !hasExactText("<LOD") || !hasExactText("未扩增") || !strings.Contains(txt, "1450") || !hasExactText("已排除") {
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

	// Verify SC-25 Standard Curve UI: OLS -> click 4PL -> Undo -> Redo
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
		_ = os.WriteFile(filepath.Join(dumpDir, "w2_quantitative_design.asterml"), []byte(designSourceSnapshot), 0o644)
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
	if tableOp.Readout == nil || tableOp.Readout.AnalysisSummary == nil {
		t.Fatalf("expected initial CCK-8 summary after ImportRunPlateReadout, got %+v", tableOp.Readout)
	}
	var preDrugBSD float64
	for _, g := range tableOp.Readout.AnalysisSummary.Groups {
		if g.Group == "g-b" {
			preDrugBSD = g.SD
		}
	}
	if !math.IsNaN(preDrugBSD) && preDrugBSD < 0.2 {
		t.Fatalf("expected D7=0.950 outlier to inflate pre-exclusion Drug B SD (>0.2), got %.4f", preDrugBSD)
	}
	if err := a.vault.SaveRun(run); err != nil {
		t.Fatal(err)
	}

	// Render Run Plate Panel -> Switch to 读数热图 (SC-24) -> Click D7 -> Click 排除该孔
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
	if err := ttRun.Click("排除该孔"); err != nil {
		t.Fatalf("ttRun.Click(排除该孔): %v", err)
	}
	ttRun.Frame()

	reloadedRuns := a.loadRunsForDesign(relPath)
	if len(reloadedRuns) != 1 {
		t.Fatalf("expected 1 saved run after heatmap exclusion, got %d", len(reloadedRuns))
	}
	updatedRun := reloadedRuns[0]
	if !updatedRun.WellStatuses[plateID]["D7"].ExcludeFromAnalysis {
		t.Fatalf("expected D7 ExcludeFromAnalysis=true after clicking 排除该孔 on SC-24 heatmap, got %+v", updatedRun.WellStatuses[plateID]["D7"])
	}
	// Verify post-exclusion CCK-8 summary dropped outlier D7 SD cleanly!
	var postDrugBSD float64 = -1
	var postSummary *asterdoc.RunCCK8Summary
	for _, op := range updatedRun.Operations {
		if op.ModuleID == tableID && op.Readout != nil && op.Readout.AnalysisSummary != nil {
			postSummary = op.Readout.AnalysisSummary
			for _, g := range postSummary.Groups {
				if g.Group == "g-b" {
					postDrugBSD = g.SD
				}
			}
		}
	}
	if postSummary == nil || postDrugBSD < 0 || postDrugBSD >= 0.02 {
		t.Fatalf("expected Drug B SD to shrink below 0.02 after excluding D7 via heatmap, got %v (summary=%+v)", postDrugBSD, postSummary)
	}
	if !math.IsNaN(preDrugBSD) && postDrugBSD >= preDrugBSD {
		t.Fatalf("expected postDrugBSD (%.4f) < preDrugBSD (%.4f)", postDrugBSD, preDrugBSD)
	}
	// Verify ExportRunTidyCSV reflects Excluded=true on D7
	tidyCSV, err := asterdoc.ExportRunTidyCSV(updatedRun, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tidyCSV), "D7") || !strings.Contains(string(tidyCSV), "exclude_from_analysis") {
		t.Fatalf("expected ExportRunTidyCSV to record D7 exclude_from_analysis, got:\n%s", string(tidyCSV))
	}
	// Verify Design document was NOT mutated by Run actions
	ldAfterRun, _ := a.docStore.Open(relPath)
	if ldAfterRun.Source != designSourceSnapshot {
		t.Fatalf("Run heatmap exclusion must NOT mutate Design .asterml source")
	}

	// Switch Review heatmap layer on and capture w2_run_heatmap_review.png
	ttRev := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a.renderScientificRunReviewPanel(relPath, "CCK-8 定量实验", designSourceSnapshot, reloadedRuns)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRev.Frame()
	revPt := ui.Point{X: 680, Y: 450}
	for i := 0; i < 20; i++ {
		if r, ok := ttRev.Find("读数热图"); ok && r.W > 0 && r.H > 0 && r.Y >= 40 && r.Y+r.H <= 860 {
			break
		}
		ttRev.Scroll(revPt, 0, -240)
		ttRev.Frame()
	}
	if err := ttRev.Click("读数热图"); err != nil {
		t.Fatalf("ttRev.Click(读数热图): %v", err)
	}
	ttRev.Frame()
	for i := 0; i < 6; i++ {
		ttRev.Scroll(revPt, 0, -140)
		ttRev.Frame()
	}
	savePNG(ttRev, "w2_run_heatmap_review.png")

	if dumpDir != "" {
		if b, err := json.MarshalIndent(updatedRun, "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(dumpDir, "w2_quantitative_run.json"), b, 0o644)
		}
	}
	_ = shell.ModeEdit
	_ = analysis.Raw
}
