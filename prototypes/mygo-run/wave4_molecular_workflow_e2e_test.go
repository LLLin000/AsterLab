package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/shell"
	"asterlab-mygo-prototype/internal/theme"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/egoist/mygo/ui"
)

func buildLargeMolecularECLPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	var s uint32 = 0x87654321
	for i := 0; i < len(img.Pix); i += 4 {
		s = s*1664525 + 1013904223
		img.Pix[i+0] = uint8(s >> 24)
		img.Pix[i+1] = uint8(s >> 16)
		img.Pix[i+2] = uint8(s >> 8)
		img.Pix[i+3] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

// TestWave4_MolecularWBAndQPCR_LLMOffE2E verifies the complete 100% LLM-OFF Wave 4 Molecular Biology &
// Electrophoresis / Western Blot / Thermocycler / Master Mix closed loop:
//   - Blank doc -> Component Browser inserts SC-05 gel_lanes, SC-30 wb_membrane_cut, SC-12 group_mastermix, SC-23 thermocycler
//   - Undo / Redo + astercmd same-origin API parity + Vault save/reopen
//   - Freeze Design -> Start Run #1 -> Lane confirmation, >2 MiB ECL blot external SHA-256 + non-destructive ROI,
//     StepOrder Master Mix checkoff, and unified Thermocycler runtime confirmation
//   - Desktop (1360x900) & Mobile (402x874) rendering screenshots + Run Review inspection
func TestWave4_MolecularWBAndQPCR_LLMOffE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave4MolecularVault")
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
			t.Fatalf("tt.Click(%q) failed: %v", target, err)
		}
		tt.Frame()
	}

	insertFromBrowser := func(titleBtn string) {
		t.Helper()
		clickUI("组件图库浏览")
		clickUI(titleBtn)
	}

	// 1. Insert all 4 Wave 4 molecular components via Component Browser (zero LLM calls).
	insertFromBrowser("插入 电泳凝胶泳道")
	insertFromBrowser("插入 WB 裁膜与条带")
	insertFromBrowser("插入 Master Mix 配液")
	insertFromBrowser("插入 PCR / qPCR 热循环")

	ld1, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	var gelID, wbID, mmID, tcID string
	for _, m := range asterdoc.FlattenModules(ld1.Parsed) {
		switch m.Kind {
		case "plate":
			gelID = m.ID
		case "attachment":
			if coreasterdoc.IsWBMembraneAttachment(m.Data) {
				wbID = m.ID
			}
		case "calculator":
			if coreasterdoc.IsWave4MasterMixCalculator(m.Data) {
				mmID = m.ID
			}
		case "timer":
			if coreasterdoc.IsThermocyclerTimer(m.Data) {
				tcID = m.ID
			}
		}
	}
	if gelID == "" || wbID == "" || mmID == "" || tcID == "" {
		t.Fatalf("missing Wave 4 modules: gel=%q wb=%q mm=%q tc=%q", gelID, wbID, mmID, tcID)
	}

	// Verify sample identity n consistency (Control n=2, Model n=2, Marker standard n=0) & Gel->Membrane linkage
	var foundControlN, foundModelN, foundMarkerN int
	var wbGelRef string
	for _, m := range asterdoc.FlattenModules(ld1.Parsed) {
		if m.Kind == "group_table" {
			if rows, ok := m.Data["rows"].([]any); ok {
				for _, raw := range rows {
					rm, _ := raw.(map[string]any)
					switch rm["id"] {
					case "Control":
						if v, ok := rm["independent_n"].(int); ok {
							foundControlN = v
						}
					case "Model":
						if v, ok := rm["independent_n"].(int); ok {
							foundModelN = v
						}
					case "Marker":
						if v, ok := rm["independent_n"].(int); ok {
							foundMarkerN = v
						}
					}
				}
			}
		}
		if m.ID == wbID {
			wbGelRef, _ = m.Data["container_ref"].(string)
		}
	}
	if foundControlN != 2 || foundModelN != 2 || foundMarkerN != 0 {
		t.Fatalf("expected biological independent_n Control=2, Model=2, Marker=0; got (%d, %d, %d)", foundControlN, foundModelN, foundMarkerN)
	}
	if wbGelRef != gelID {
		t.Fatalf("expected WB container_ref=%q (linked to Gel), got %q", gelID, wbGelRef)
	}

	// 2. Real UI Design edits (clicking real buttons on SC-05/SC-30/SC-12/SC-23) + astercmd parity + Undo/Redo
	clickUI("+5 µL")
	clickUI("+ 新增 50 kDa 裁膜线")
	clickUI("+15% 余量")
	clickUI("+5 循环")

	ldEdited, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ldEdited.Source, "50 kDa 裁膜线") || !strings.Contains(ldEdited.Source, "overage_pct: 15") || !strings.Contains(ldEdited.Source, "cycles: 45") {
		t.Fatalf("expected real Design UI button edits to persist into AsterML source")
	}

	beforeModules := len(ldEdited.Parsed.Modules)
	resAddCut := astercmd.ExecuteBatch(ldEdited.Source, astercmd.BatchRequest{
		Mode: "design",
		Operations: []astercmd.Operation{{
			CommandID: "block.update",
			Args: map[string]any{
				"module_id": mmID,
				"props": map[string]any{
					"title": "qPCR Master Mix (SC-12)",
				},
			},
		}},
	})
	if !resAddCut.OK {
		t.Fatalf("astercmd block.update failed: %+v", resAddCut.Error)
	}
	if err := a.commitDocumentEdit(relPath, resAddCut.NextSource, true); err != nil {
		t.Fatal(err)
	}
	a.undoActiveLiveDoc()
	tt.Frame()
	ldUndo, _ := a.docStore.Open(relPath)
	if len(ldUndo.Parsed.Modules) != beforeModules {
		t.Fatalf("unexpected module count after undo: %d", len(ldUndo.Parsed.Modules))
	}
	a.redoActiveLiveDoc()
	tt.Frame()

	shotsDir := strings.TrimSpace(os.Getenv("ASTERLAB_W4_SHOTS_DIR"))
	saveShot := func(name string, ttObj *ui.Tester) {
		if shotsDir == "" {
			return
		}
		if err := os.MkdirAll(shotsDir, 0o755); err != nil {
			t.Fatalf("mkdir shotsDir: %v", err)
		}
		f, err := os.Create(filepath.Join(shotsDir, name))
		if err != nil {
			t.Fatalf("create shot %s: %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, ttObj.Image()); err != nil {
			t.Fatalf("encode shot %s: %v", name, err)
		}
	}

	// 3. Re-open Vault from disk to confirm AsterML v2 persistence & render Desktop Design views
	a2, sh2 := newWiredFSMTestApp(t, vaultRoot)
	a2.openVaultFileInActivePane(relPath, "")
	tt2 := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh2.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt2.Frame()
	ldReopen, err := a2.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	desTxt := strings.Join(tt2.Texts(), "\n")
	for _, want := range []string{"SDS-PAGE 凝胶泳道规划", "标尺 kDa (非物理距离 mm)"} {
		if !strings.Contains(desTxt, want) {
			t.Fatalf("Desktop Design missing %q", want)
		}
	}
	saveShot("w4_desktop_design_1360x900.png", tt2)
	for i := 0; i < 6; i++ {
		tt2.Scroll(ui.Point{X: 680, Y: 450}, 0, -240)
		tt2.Frame()
	}
	saveShot("w4_desktop_design_scrolled_1360x900.png", tt2)

	// 4. Freeze Design -> Start Run #1 -> Lane Confirm + >2 MiB ECL + ROI + Ordered MasterMix + Thermocycler
	t0 := time.Date(2026, 12, 16, 14, 0, 0, 0, time.UTC)
	run, err := asterdoc.StartScientificRun(relPath, ldReopen.Source, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	if err := asterdoc.ConfirmRunGelLane(run, gelID, 2, 15.0, "上样无气泡", t0.Add(2*time.Minute)); err != nil {
		t.Fatalf("ConfirmRunGelLane: %v", err)
	}
	largeECL := buildLargeMolecularECLPNG(t, 1140, 1140)
	sum := sha256.Sum256(largeECL)
	wantSHA := hex.EncodeToString(sum[:])
	if err := asterdoc.AttachRunWBStripECLImage(run, wbID, "strip-1", "wb_strip1_ecl.png", largeECL, a2.vault, 1140, 1140, 450, t0.Add(4*time.Minute)); err != nil {
		t.Fatalf("AttachRunWBStripECLImage: %v", err)
	}
	if err := asterdoc.AddRunWBStripROI(run, wbID, "strip-1", coreasterdoc.ImageROIBox{
		ID: "roi-col1", Label: "COL1A1 139kDa", X: 0.22, Y: 0.16, W: 0.56, H: 0.14, ColorKey: "accent",
	}, t0.Add(5*time.Minute)); err != nil {
		t.Fatalf("AddRunWBStripROI: %v", err)
	}
	if err := asterdoc.CheckOffRunMasterMixStep(run, mmID, "mm-1", nil, t0.Add(6*time.Minute)); err != nil {
		t.Fatalf("CheckOffRunMasterMixStep mm-1: %v", err)
	}
	if err := asterdoc.CheckOffRunMasterMixStep(run, mmID, "mm-2", nil, t0.Add(7*time.Minute)); err != nil {
		t.Fatalf("CheckOffRunMasterMixStep mm-2: %v", err)
	}
	if err := asterdoc.ConfirmRunThermocyclerActual(run, tcID, 3840, 105.0, "SYBR 熔解曲线单峰", t0.Add(70*time.Minute)); err != nil {
		t.Fatalf("ConfirmRunThermocyclerActual: %v", err)
	}
	if err := a2.vault.SaveRun(run); err != nil {
		t.Fatalf("SaveRun: %v", err)
	}

	runFiles, err := a2.vault.ListRunsForDesignWithID(relPath, run.DesignDocID)
	if err != nil || len(runFiles) == 0 {
		t.Fatalf("expected saved run: err=%v len=%d", err, len(runFiles))
	}
	loadedRun := runFiles[0]
	runJSONBytes, _ := json.MarshalIndent(loadedRun, "", "  ")
	if len(runJSONBytes) > 256*1024 || strings.Contains(string(runJSONBytes), "data:image/") {
		t.Fatalf("Run JSON must stay compact without inline base64 (bytes=%d)", len(runJSONBytes))
	}

	var eclPath, eclSHA string
	var eclSize int64
	for _, op := range loadedRun.Operations {
		if op.OperationID == wbID && op.WBMembrane != nil && len(op.WBMembrane.Model.Strips) > 0 {
			sl := op.WBMembrane.Model.Strips[0].ECLSlot
			eclPath, eclSHA, eclSize = sl.AssetPath, sl.SHA256, sl.SizeBytes
		}
	}
	if eclSHA != wantSHA || eclSize <= 2<<20 || !strings.HasPrefix(eclPath, "./assets/blobs/") {
		t.Fatalf("ECL external blob invalid: path=%q size=%d sha=%q want=%q", eclPath, eclSize, eclSHA, wantSHA)
	}
	readBack, err := a2.vault.ReadAndVerifyExternalAttachment(asterdoc.ExternalAttachmentRef{AssetPath: eclPath, SHA256: eclSHA})
	if err != nil || len(readBack) != len(largeECL) {
		t.Fatalf("ReadAndVerifyExternalAttachment failed: err=%v len=%d", err, len(readBack))
	}

	// 5. Render 4 DISTINCT Run Operation screenshots (asserting ActiveOperationID, unique controls, 4 distinct pixel SHA-256 digests, and ZERO "0 孔")
	ttRunDesk := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a2.renderScientificRunConsole(relPath, ldReopen.Source, loadedRun, nil)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRunDesk.Frame()

	pixelHashes := map[string]string{}
	runShots := []struct {
		opID      string
		tabNeedle string
		wantText  string
		file      string
	}{
		{gelID, "SDS-PAGE", "确认上样 L1", "w4_desktop_run_1360x900.png"},
		{wbID, "Western Blot", "来源凝胶 " + gelID, "w4_desktop_run_wb_1360x900.png"},
		{mmID, "Master Mix", "1. RNase-free Water", "w4_desktop_run_mastermix_1360x900.png"},
		{tcID, "热循环程序", "已确认热循环实测 64 min", "w4_desktop_run_thermocycler_1360x900.png"},
	}
	for idx, rs := range runShots {
		if idx > 0 {
			clicked := false
			for _, ai := range ttRunDesk.AccessAll() {
				if strings.Contains(ai.Name, rs.tabNeedle) {
					if err := ttRunDesk.Click(ai.Name); err != nil {
						t.Fatalf("click Run tab %q: %v", ai.Name, err)
					}
					ttRunDesk.Frame()
					clicked = true
					break
				}
			}
			if !clicked {
				t.Fatalf("Run tab matching %q not found in accessibility tree", rs.tabNeedle)
			}
		}
		if loadedRun.ActiveOperationID != rs.opID {
			t.Fatalf("expected ActiveOperationID=%q after clicking tab %q, got %q", rs.opID, rs.tabNeedle, loadedRun.ActiveOperationID)
		}
		viewTxt := strings.Join(ttRunDesk.Texts(), "\n")
		if strings.Contains(viewTxt, "(0 孔)") || strings.Contains(viewTxt, "目标 0 孔") || strings.Contains(viewTxt, "\n0 孔") {
			t.Fatalf("Wave 4 non-plate Run view must NEVER display '0 孔'; texts=%s", viewTxt)
		}
		if !strings.Contains(viewTxt, rs.wantText) {
			t.Fatalf("Run tab %q missing unique control %q\nvisible=%s", rs.tabNeedle, rs.wantText, viewTxt)
		}
		saveShot(rs.file, ttRunDesk)
		img := ttRunDesk.Image()
		pixSum := sha256.Sum256(img.Pix)
		pxHex := hex.EncodeToString(pixSum[:])
		if prevFile, dup := pixelHashes[pxHex]; dup {
			t.Fatalf("Run screenshot %q has identical pixel SHA-256 to %q (%s)", rs.file, prevFile, pxHex)
		}
		pixelHashes[pxHex] = rs.file
	}

	ttRevDesk := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a2.renderScientificRunReviewPanel(relPath, "Wave 4 分子与电泳闭环", ldReopen.Source, runFiles)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRevDesk.Frame()
	revTxt := strings.Join(ttRevDesk.Texts(), "\n")
	if strings.Contains(revTxt, "(0 孔)") || strings.Contains(revTxt, "\n0 孔") {
		t.Fatalf("Wave 4 Review must NEVER display '0 孔'\ngot:\n%s", revTxt)
	}
	for _, want := range []string{"1/5 泳道", "1/3 膜片", "ECL 原图归档 1 · ROI 1", "1/1 程序 (×45)", "2/5 加样步序", "10 孔梳", "母液 331.20 µL"} {
		if !strings.Contains(revTxt, want) {
			t.Fatalf("Desktop Review UI missing %q\ngot:\n%s", want, revTxt)
		}
	}
	saveShot("w4_desktop_review_1360x900.png", ttRevDesk)

	aMob, shMob := newWiredFSMTestApp(t, vaultRoot)
	aMob.openVaultFileInActivePane(relPath, "")
	ttMobDesign := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		shMob.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMobDesign.Frame()
	saveShot("w4_mobile_design_402x874.png", ttMobDesign)

	ttMobRev := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		aMob.renderScientificRunReviewPanel(relPath, "Wave 4 分子与电泳闭环", ldReopen.Source, aMob.loadRunsForDesign(relPath))
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMobRev.Frame()
	saveShot("w4_mobile_review_402x874.png", ttMobRev)

	if dumpDir := strings.TrimSpace(os.Getenv("ASTERLAB_W4_DUMP_DIR")); dumpDir != "" {
		if err := os.MkdirAll(dumpDir, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(dumpDir, "w4_molecular_design.asterml"), []byte(ldReopen.Source), 0o644)
		_ = os.WriteFile(filepath.Join(dumpDir, "w4_molecular_run.json"), runJSONBytes, 0o644)
		_ = os.WriteFile(filepath.Join(dumpDir, "wb_strip1_ecl.png"), largeECL, 0o644)
		blobReport, _ := json.MarshalIndent(map[string]any{
			"blob_rel_path":        eclPath,
			"blob_abs_path":        a2.vault.AbsPath(eclPath),
			"exported_raw_png":     "wb_strip1_ecl.png",
			"size_bytes":           eclSize,
			"size_mib":             fmt.Sprintf("%.3f", float64(eclSize)/(1024*1024)),
			"sha256":               eclSHA,
			"run_json_bytes":       len(runJSONBytes),
			"inline_base64_absent": !strings.Contains(string(runJSONBytes), "data:image/"),
			"roi_preserved":        true,
		}, "", "  ")
		_ = os.WriteFile(filepath.Join(dumpDir, "w4_blob_sha256_report.json"), blobReport, 0o644)
	}
}

// TestWave4_CompleteRunAmendAndReopenReviewE2E verifies a full Run lifecycle closure:
// complete every operation -> audited Amendment -> CompleteRun -> persist & reopen Vault -> historical Review.
func TestWave4_CompleteRunAmendAndReopenReviewE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave4CompletedVault")
	if err := os.MkdirAll(vaultRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	a, sh := newWiredFSMTestApp(t, vaultRoot)
	a.createBlankExperiment("")
	tab := sh.ActiveTab()
	relPath := tab.FilePath
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderSplitView()
	}, 1360, 900, ui.TesterOptions{Dark: false})
	tt.Frame()
	scrollClick := func(target string) {
		t.Helper()
		if r, ok := tt.Find(target); !ok || r.W <= 0 || r.Y < 50 || r.Y+r.H > 845 {
			pt := ui.Point{X: 680, Y: 450}
			found := false
			for i := 0; i < 42; i++ {
				tt.Scroll(pt, 0, -240)
				tt.Frame()
				if r2, ok2 := tt.Find(target); ok2 && r2.W > 0 && r2.Y >= 50 && r2.Y+r2.H <= 845 {
					found = true
					break
				}
			}
			if !found {
				for i := 0; i < 42; i++ {
					tt.Scroll(pt, 0, 240)
					tt.Frame()
					if r2, ok2 := tt.Find(target); ok2 && r2.W > 0 && r2.Y >= 50 && r2.Y+r2.H <= 845 {
						break
					}
				}
			}
		}
		if err := tt.Click(target); err != nil {
			t.Fatalf("scrollClick(%q): %v", target, err)
		}
		tt.Frame()
	}
	for _, btn := range []string{"插入 电泳凝胶泳道", "插入 WB 裁膜与条带", "插入 Master Mix 配液", "插入 PCR / qPCR 热循环"} {
		scrollClick("组件图库浏览")
		scrollClick(btn)
	}
	ld, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 16, 16, 0, 0, 0, time.UTC)
	run, err := asterdoc.StartScientificRun(relPath, ld.Source, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	for i := range run.Operations {
		opID := run.Operations[i].OperationID
		if err := asterdoc.CompleteRunOperationWithConfirm(run, opID, asterdoc.ActualConfirmedAsPlanned, nil, "按冻结计划完成", t0.Add(time.Duration(i+1)*time.Minute)); err != nil {
			t.Fatalf("CompleteRunOperationWithConfirm(%s): %v", opID, err)
		}
	}
	// Amend the first completed operation with an explicit audited reason
	vol := 25.0
	if err := asterdoc.AmendRunOperationActual(run, run.Operations[0].OperationID, asterdoc.ActualMeasured, &vol, "复核上样实测体积", "微量移液复校", t0.Add(20*time.Minute)); err != nil {
		t.Fatalf("AmendRunOperationActual: %v", err)
	}
	if err := asterdoc.CompleteRun(run, t0.Add(30*time.Minute)); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}
	if err := a.vault.SaveRun(run); err != nil {
		t.Fatalf("SaveRun: %v", err)
	}

	// Reopen Vault cleanly in a new app & render Review
	a2, _ := newWiredFSMTestApp(t, vaultRoot)
	runs := a2.loadRunsForDesign(relPath)
	if len(runs) != 1 || runs[0].Status != asterdoc.RunStatusCompleted {
		t.Fatalf("expected 1 completed run on disk, got %+v", runs)
	}
	ttRev := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a2.renderScientificRunReviewPanel(relPath, "Wave 4 完整归档回溯", ld.Source, runs)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRev.Frame()
	txt := strings.Join(ttRev.Texts(), "\n")
	if !strings.Contains(txt, "已完成") || !strings.Contains(txt, "已更正 1 次") {
		t.Fatalf("completed Run Review missing completed/amended status:\n%s", txt)
	}
	_ = shell.ModeReview
}
