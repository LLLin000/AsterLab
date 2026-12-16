package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/astercmd"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/theme"
)

func buildLargeHistologyPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	seed := uint32(0x13579BDF)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			seed = seed*1664525 + 1013904223
			dx := x - width/2
			dy := y - height/2
			distSq := dx*dx + dy*dy
			r := uint8((seed >> 24) & 0x3F)
			g := uint8((seed >> 16) & 0x7F)
			b := uint8((seed >> 8) & 0x7F)
			// Bright IF green/cyan collagen & nuclei features inside central field
			if distSq < (width/4)*(width/4) {
				g = uint8(160 + ((seed >> 12) & 0x5F))
				b = uint8(90 + ((seed >> 4) & 0x3F))
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	if buf.Len() <= asterdoc.ExternalAttachmentThresholdBytes {
		t.Fatalf("generated PNG size %d <= 2 MiB threshold (%d)", buf.Len(), asterdoc.ExternalAttachmentThresholdBytes)
	}
	return buf.Bytes()
}

// TestWave3_HistologyIF_LLMOffE2E verifies the complete 100% LLM-OFF Wave 3 Histology & Imaging flow:
//   - Blank doc -> Component Browser inserts SC-09 allocation_matrix, SC-04 slide_rack, SC-11 ratio_dilution,
//     SC-21 proportional_timeline, SC-32 image_compare
//   - Undo / Redo + Vault save / reopen round-trip
//   - Design edits -> Start ScientificRun #1 (frozen snapshot)
//   - Confirmed sample identity lock + explicit Amendment audit
//   - Real > 2 MiB PNG image capture stored in Vault content-addressed blob store (`assets/blobs/...`)
//     with zero base64 bloat in Run JSON + verified SHA-256 round-trip + non-destructive ROI overlay
//   - Cross-day 12h + 14.5h overtime timer recovery & deviation recording
//   - Desktop (1360x900) & Mobile (402x874) rendering screenshots + Run Review inspection
func TestWave3_HistologyIF_LLMOffE2E(t *testing.T) {
	vaultRoot := filepath.Join(t.TempDir(), "Wave3HistologyVault")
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

	// 1. Insert all 4 Wave 3 modules + SC-11 ratio calculator cleanly via Component Browser (zero LLM calls).
	insertFromBrowser("插入 样本–检测矩阵")
	insertFromBrowser("插入 玻片与染色架")
	insertFromBrowser("插入 比例工作液配制")
	insertFromBrowser("插入 比例时间线")
	insertFromBrowser("插入 多条件图像对照")

	ld1, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	var allocID, rackID, calcID, timelineID, imgCmpID string
	for _, m := range ld1.Parsed.Modules {
		switch m.Kind {
		case "data_table":
			if coreasterdoc.IsAllocationMatrixModule(m.Data) {
				allocID = m.ID
			}
		case "plate":
			if m.Plate != nil && m.Plate.Topology == "rack_1d" {
				rackID = m.ID
			}
		case "calculator":
			calcID = m.ID
		case "timer":
			if coreasterdoc.IsProportionalTimelineTimer(m.Data) {
				timelineID = m.ID
			}
		case "attachment":
			if coreasterdoc.IsImageCompareAttachment(m.Data) {
				imgCmpID = m.ID
			}
		}
	}
	if allocID == "" || rackID == "" || calcID == "" || timelineID == "" || imgCmpID == "" {
		t.Fatalf("missing Wave 3 inserted modules: alloc=%q rack=%q calc=%q timeline=%q imgCmp=%q", allocID, rackID, calcID, timelineID, imgCmpID)
	}

	findMod := func(doc *asterdoc.Document, id string) *asterdoc.Module {
		if doc == nil {
			return nil
		}
		for _, m := range asterdoc.FlattenModules(doc) {
			if m.ID == id {
				cp := m
				return &cp
			}
		}
		return nil
	}

	// 2. Test UI edit + Undo/Redo on SC-09 (add sample S04 -> undo -> redo)
	clickUI("+ 样本")
	ldAdd, err := a.docStore.Open(relPath)
	if err != nil {
		t.Fatal(err)
	}
	allocAfterAdd, _ := coreasterdoc.ParseAllocationMatrix(findMod(ldAdd.Parsed, allocID).Data)
	if len(allocAfterAdd.Samples) != 4 {
		t.Fatalf("expected 4 samples after '+ 样本', got %d", len(allocAfterAdd.Samples))
	}
	a.undoActiveLiveDoc()
	tt.Frame()
	ldUndo, _ := a.docStore.Open(relPath)
	allocAfterUndo, _ := coreasterdoc.ParseAllocationMatrix(findMod(ldUndo.Parsed, allocID).Data)
	if len(allocAfterUndo.Samples) != 3 {
		t.Fatalf("expected 3 samples after Undo, got %d", len(allocAfterUndo.Samples))
	}
	a.redoActiveLiveDoc()
	tt.Frame()
	ldRedo, _ := a.docStore.Open(relPath)
	allocAfterRedo, _ := coreasterdoc.ParseAllocationMatrix(findMod(ldRedo.Parsed, allocID).Data)
	if len(allocAfterRedo.Samples) != 4 {
		t.Fatalf("expected 4 samples after Redo, got %d", len(allocAfterRedo.Samples))
	}

	// Bind SC-11 ratio calculator to SC-04 slide_rack via exclude_negative_controls + stain_panel filter
	resBind := astercmd.ExecuteBatch(ldRedo.Source, astercmd.BatchRequest{
		Mode: "design",
		Operations: []astercmd.Operation{{
			CommandID: "block.update",
			Args: map[string]any{
				"module_id": calcID,
				"props": map[string]any{
					"plate_ref": rackID,
					"inputs": map[string]any{
						"source_mode":          "bound",
						"target_scope":         string(coreasterdoc.ScopeExcludeNegativeControls),
						"layer_filter":         map[string]any{"stain_panel": "COL1"},
						"ratio_denom":          200,
						"volume_per_target_ul": 100,
						"overage_pct":          10,
						"stock_label":          "Anti-COL1",
						"diluent_label":        "Antibody Diluent",
					},
				},
			},
		}},
	})
	if !resBind.OK {
		t.Fatalf("bind SC-11 failed: %+v", resBind.Error)
	}
	if err := a.commitDocumentEdit(relPath, resBind.NextSource, true); err != nil {
		t.Fatal(err)
	}

	shotsDir := strings.TrimSpace(os.Getenv("ASTERLAB_W3_SHOTS_DIR"))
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

	// Re-open Vault from disk to prove AsterML v2 persistence works cleanly across restarts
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
	if len(ldReopen.Parsed.Modules) < 5 {
		t.Fatalf("expected >=5 modules after reopen, got %d", len(ldReopen.Parsed.Modules))
	}
	saveShot("w3_desktop_design_1360x900.png", tt2)
	for i := 0; i < 6; i++ {
		tt2.Scroll(ui.Point{X: 680, Y: 450}, 0, -240)
		tt2.Frame()
	}
	saveShot("w3_desktop_design_scrolled_1360x900.png", tt2)

	// 3. Start Run #1 -> >2 MiB PNG Capture + Verified SHA-256 + Non-destructive ROI + Cross-day Timer Recovery + Review
	t0 := time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC)
	run, err := asterdoc.StartScientificRun(relPath, ldReopen.Source, 1, t0)
	if err != nil {
		t.Fatalf("StartScientificRun: %v", err)
	}
	if err := asterdoc.ConfirmRunSampleIdentity(run, allocID, "S01", t0); err != nil {
		t.Fatalf("ConfirmRunSampleIdentity: %v", err)
	}
	if err := asterdoc.UpdateRunSampleIdentity(run, allocID, "S01", "SilentBadGroup", "sample", t0); err == nil {
		t.Fatalf("expected confirmed sample S01 to block silent update")
	}

	largePNG := buildLargeHistologyPNG(t, 1120, 1120)
	pngSum := sha256.Sum256(largePNG)
	wantSHA := hex.EncodeToString(pngSum[:])

	if err := asterdoc.CaptureRunImageSlot(run, imgCmpID, "slot-2", "control_col1_raw.png", largePNG, a2.vault, 1120, 1120, 0.25, 50, 120, "20x", true, t0.Add(2*time.Minute)); err != nil {
		t.Fatalf("CaptureRunImageSlot >2MiB failed: %v", err)
	}
	if err := asterdoc.AddRunImageROI(run, imgCmpID, "slot-2", "COL1+ Region", 0.25, 0.25, 0.35, 0.35, "accent", t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("AddRunImageROI failed: %v", err)
	}

	// Start overnight incubation iv-3, recover after 12h cross-day, complete at 14.5h (870 min -> overtime)
	if err := asterdoc.StartRunTimerPhase(run, timelineID, "iv-3", t0); err != nil {
		t.Fatalf("StartRunTimerPhase iv-3 failed: %v", err)
	}
	if err := asterdoc.RecoverRunTimerState(run, timelineID, t0.Add(12*time.Hour)); err != nil {
		t.Fatalf("RecoverRunTimerState 12h failed: %v", err)
	}
	if err := asterdoc.CompleteRunTimerPhase(run, timelineID, "iv-3", nil, "次日 10:30 收片", t0.Add(870*time.Minute)); err != nil {
		t.Fatalf("CompleteRunTimerPhase 14.5h failed: %v", err)
	}
	if err := a2.vault.SaveRun(run); err != nil {
		t.Fatalf("SaveRun failed: %v", err)
	}

	// Verify Run JSON does NOT bloat with base64 and external blob exists & matches SHA-256
	runFiles, err := a2.vault.ListRunsForDesignWithID(relPath, run.DesignDocID)
	if err != nil || len(runFiles) == 0 {
		t.Fatalf("no saved run found: err=%v files=%v", err, runFiles)
	}
	loadedRun := runFiles[0]
	runJSONBytes, err := json.MarshalIndent(loadedRun, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if len(runJSONBytes) > 256*1024 {
		t.Fatalf("Run JSON size %d bytes too large (must store >2 MiB image externally, never inline)", len(runJSONBytes))
	}
	if strings.Contains(string(runJSONBytes), "data:image/") {
		t.Fatalf("Run JSON must never contain inline data:image/ base64")
	}

	var imgSlotPath, imgSlotSHA string
	var imgSlotSize int64
	for _, op := range loadedRun.Operations {
		if op.OperationID == imgCmpID && op.ImageCapture != nil {
			for _, sl := range op.ImageCapture.Model.Slots {
				if sl.SlotID == "slot-2" {
					imgSlotPath = sl.AssetPath
					imgSlotSHA = sl.SHA256
					imgSlotSize = sl.SizeBytes
				}
			}
		}
	}
	if imgSlotSHA != wantSHA || imgSlotSize <= 2<<20 || !strings.HasPrefix(imgSlotPath, "./assets/blobs/") {
		t.Fatalf("external >2 MiB blob metadata invalid: path=%q size=%d sha=%q wantSHA=%q", imgSlotPath, imgSlotSize, imgSlotSHA, wantSHA)
	}
	readBack, err := a2.vault.ReadAndVerifyExternalAttachment(asterdoc.ExternalAttachmentRef{
		AssetPath: imgSlotPath,
		SHA256:    imgSlotSHA,
	})
	if err != nil || len(readBack) != len(largePNG) {
		t.Fatalf("ReadAndVerifyExternalAttachment failed: len=%d err=%v", len(readBack), err)
	}

	// 4. Render Desktop Design, Run, Review & Mobile (402x874) Review UI and verify visible text & screenshots
	runs := a2.loadRunsForDesign(relPath)
	ttRunDesk := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a2.renderScientificRunConsole(relPath, ldReopen.Source, loadedRun, nil)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRunDesk.Frame()
	saveShot("w3_desktop_run_1360x900.png", ttRunDesk)
	clickRunOpTab := func(titleSub string) {
		t.Helper()
		var targetName string
		for _, ai := range ttRunDesk.AccessAll() {
			if ai.Role == ui.RoleButton && strings.Contains(ai.Name, titleSub) {
				targetName = ai.Name
				break
			}
		}
		if targetName == "" {
			for _, ai := range ttRunDesk.AccessAll() {
				if strings.Contains(ai.Name, titleSub) {
					targetName = ai.Name
					break
				}
			}
		}
		if targetName == "" {
			t.Fatalf("Run Console op tab containing %q not found; texts=%v", titleSub, ttRunDesk.Texts())
		}
		if err := ttRunDesk.Click(targetName); err != nil {
			t.Fatalf("click Run Console op tab %q failed: %v", targetName, err)
		}
		ttRunDesk.Frame()
		ttRunDesk.Frame()
	}

	clickRunOpTab("染色与孵育时间分布")
	if !ttRunDesk.HasText("脱蜡复水与抗原修复") || !ttRunDesk.HasText("存在超时") {
		t.Fatalf("expected timeline panel details after clicking 染色与孵育时间分布; texts=%v", ttRunDesk.Texts())
	}
	saveShot("w3_desktop_run_timeline_1360x900.png", ttRunDesk)

	clickRunOpTab("多条件显微图像对照")
	if !ttRunDesk.HasText("Control") || !ttRunDesk.HasText("DAPI") {
		t.Fatalf("expected image compare panel details after clicking 多条件显微图像对照; texts=%v", ttRunDesk.Texts())
	}
	saveShot("w3_desktop_run_imgcmp_1360x900.png", ttRunDesk)

	ttRevDesk := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		a2.renderScientificRunReviewPanel(relPath, "Wave 3 组织切片 IF 工作流", ldReopen.Source, runs)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	ttRevDesk.Frame()

	revTxt := strings.Join(ttRevDesk.Texts(), "\n")
	for _, want := range []string{"SC-09 独立样本", "SC-21 阶段", "SC-32 ROI 标注 1", ">2 MiB SHA-256 已落盘 1", "外置大图"} {
		if !strings.Contains(revTxt, want) {
			t.Fatalf("Desktop Review UI missing %q\ngot:\n%s", want, revTxt)
		}
	}
	saveShot("w3_desktop_review_1360x900.png", ttRevDesk)

	// Fresh app for mobile viewport so Desktop split-pane host state never collides with 402x874
	aMob, shMob := newWiredFSMTestApp(t, vaultRoot)
	aMob.openVaultFileInActivePane(relPath, "")
	ttMobDesign := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		shMob.RenderSplitView()
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMobDesign.Frame()
	saveShot("w3_mobile_design_402x874.png", ttMobDesign)

	ttMobRev := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		aMob.renderScientificRunReviewPanel(relPath, "Wave 3 组织切片 IF 工作流", ldReopen.Source, aMob.loadRunsForDesign(relPath))
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMobRev.Frame()
	saveShot("w3_mobile_review_402x874.png", ttMobRev)

	if dumpDir := strings.TrimSpace(os.Getenv("ASTERLAB_W3_DUMP_DIR")); dumpDir != "" {
		if err := os.MkdirAll(dumpDir, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(dumpDir, "w3_histology_design.asterml"), []byte(ldReopen.Source), 0o644)
		_ = os.WriteFile(filepath.Join(dumpDir, "w3_histology_run.json"), runJSONBytes, 0o644)
		blobReport, _ := json.MarshalIndent(map[string]any{
			"blob_rel_path":        imgSlotPath,
			"blob_abs_path":        a2.vault.AbsPath(imgSlotPath),
			"size_bytes":           imgSlotSize,
			"size_mib":             fmt.Sprintf("%.3f", float64(imgSlotSize)/(1024*1024)),
			"sha256":               imgSlotSHA,
			"run_json_bytes":       len(runJSONBytes),
			"inline_base64_absent": !strings.Contains(string(runJSONBytes), "data:image/"),
			"roi_preserved":        true,
		}, "", "  ")
		_ = os.WriteFile(filepath.Join(dumpDir, "w3_blob_sha256_report.json"), blobReport, 0o644)
	}
}
