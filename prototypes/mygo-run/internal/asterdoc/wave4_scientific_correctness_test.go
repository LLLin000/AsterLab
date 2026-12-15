package asterdoc

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	"github.com/LLLin000/AsterCore/scimath"
	"gopkg.in/yaml.v3"
)

func mustYAMLTest(t *testing.T, v any) string {
	t.Helper()
	b, err := yaml.Marshal(v)
	if err != nil {
		t.Fatalf("yaml.Marshal: %v", err)
	}
	return string(b)
}

func makeWave4LargePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	var s uint32 = 0x12345678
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

type wave4VaultStoreAdapter struct {
	vaultRoot string
}

func (s *wave4VaultStoreAdapter) StoreExternalAttachment(raw []byte, origName, mediaType string) (ExternalAttachmentRef, error) {
	sum := sha256.Sum256(raw)
	sumHex := hex.EncodeToString(sum[:])
	rel := "./assets/blobs/" + sumHex[:2] + "/" + sumHex + ".png"
	abs := filepath.Join(s.vaultRoot, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return ExternalAttachmentRef{}, err
	}
	if err := os.WriteFile(abs, raw, 0o644); err != nil {
		return ExternalAttachmentRef{}, err
	}
	return ExternalAttachmentRef{
		AssetPath: rel,
		SHA256:    sumHex,
		OrigName:  origName,
		SizeBytes: int64(len(raw)),
	}, nil
}

func (s *wave4VaultStoreAdapter) ReadAndVerifyExternalAttachment(ref ExternalAttachmentRef) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(s.vaultRoot, filepath.FromSlash(ref.AssetPath)))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != ref.SHA256 {
		return nil, os.ErrInvalid
	}
	return b, nil
}

func TestWave4_StrictUnitIsolation_KDaVsBpVsMMAndGelPreflight(t *testing.T) {
	// 1. Unit isolation in scimath
	for _, pair := range [][2]string{
		{"kDa", "bp"},
		{"bp", "kDa"},
		{"kDa", "mm"},
		{"mm", "kDa"},
		{"bp", "mm"},
		{"mm", "bp"},
	} {
		if _, ok, same := scimath.Convert(10, pair[0], pair[1]); ok || same {
			t.Fatalf("forbidden cross-unit conversion succeeded: %s -> %s", pair[0], pair[1])
		}
	}

	// 2. Non-linear log10 Rf migration check
	marks := []coreasterdoc.GelLadderBand{
		{Size: 1000, Unit: "bp", Rf: 0.20},
		{Size: 100, Unit: "bp", Rf: 0.80},
	}
	rf, ok := coreasterdoc.LogRfFromSize(marks, 316.227766) // 10^2.5
	if !ok || math.Abs(rf-0.50) > 1e-3 {
		t.Fatalf("expected log10(10^2.5) at Rf=0.50, got %v", rf)
	}

	// 3. Well volume overflow MUST block StartScientificRun
	gel := coreasterdoc.DefaultGelLanesModel("sds_page")
	gel.Lanes[1].LoadVolUL = 40 // > MaxWellVolUL 30 uL
	grp := map[string]any{
		"kind": "group_table", "id": "gt-gel", "schema": 1, "title": "实验分组",
		"rows": []any{
			map[string]any{"id": "Marker", "name": "Marker", "independent_n": 1, "role": "standard"},
			map[string]any{"id": "Control", "name": "Control", "independent_n": 2, "role": "control"},
			map[string]any{"id": "Model", "name": "Model", "independent_n": 2, "role": "treatment"},
		},
	}
	gelData := coreasterdoc.SerializeGelLanesToPlateData("plate-gel", "SDS-PAGE", gel)
	src := "---\nasterml: \"2.1\"\nid: exp-gel-block\ntitle: Gel Block\nstage: planned\n---\n\n```asterlab\n" +
		mustYAMLTest(t, grp) + "```\n\n```asterlab\n" + mustYAMLTest(t, gelData) + "```\n"
	if _, err := StartScientificRun("gel.asterml", src, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "超出单孔梳齿上限") {
		t.Fatalf("expected gel comb overflow to block StartScientificRun, got err=%v", err)
	}
}

func TestWave4_WBMembrane_CutCollisionHostConflictAndLargeECLBlob(t *testing.T) {
	// 1. Cut proximity <5 kDa emits risk warning with log dRf margin (not hard-blocking), while bp/mm hard-blocks StartScientificRun
	wbBadUnit := coreasterdoc.DefaultWBMembraneModel()
	wbBadUnit.AxisUnit = "bp"
	badUnitData := coreasterdoc.SerializeWBMembraneToAttachment("att-wb-bad", "WB Bad Unit", wbBadUnit)
	badUnitSrc := "---\nasterml: \"2.1\"\nid: exp-wb-bad\ntitle: WB Bad\nstage: planned\n---\n\n```asterlab\n" + mustYAMLTest(t, badUnitData) + "```\n"
	if _, err := StartScientificRun("wb_bad.asterml", badUnitSrc, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "仅允许 kDa") {
		t.Fatalf("expected invalid non-kDa WB unit to block StartScientificRun, got err=%v", err)
	}

	wbWarn := coreasterdoc.NewWBMembraneFromGel("plate-gel", coreasterdoc.DefaultGelLanesModel("sds_page"))
	wbWarn.CutLines = append(wbWarn.CutLines, coreasterdoc.WBCutLine{ID: "cut-coll", CutKDa: 38.0, Label: "38 kDa"})
	coreasterdoc.AssignTargetsToStrips(&wbWarn)
	issuesWarn := coreasterdoc.ValidateWBMembrane(wbWarn)
	foundProx := false
	for _, it := range issuesWarn {
		if it.Code == "cut_band_collision" && it.Severity == "warning" && !it.Blocking && strings.Contains(it.Message, "ΔRf") {
			foundProx = true
		}
	}
	if !foundProx {
		t.Fatalf("expected non-blocking cut proximity warning with ΔRf margin, got %+v", issuesWarn)
	}
	if wbWarn.GelRef != "plate-gel" || wbWarn.CalibrationSource != "planned_from_gel" || !wbWarn.Strips[0].Extrapolated {
		t.Fatalf("expected Gel -> Membrane provenance & extrapolation flag, got %+v", wbWarn)
	}

	// 2. Clean WB plan freezes & captures >2 MiB ECL PNG externally + preserves SHA-256 on ROI
	wb := coreasterdoc.DefaultWBMembraneModel()
	goodData := coreasterdoc.SerializeWBMembraneToAttachment("att-wb", "WB 裁膜", wb)
	goodSrc := "---\nasterml: \"2.1\"\nid: exp-wb-good\ntitle: WB Good\nstage: planned\n---\n\n```asterlab\n" + mustYAMLTest(t, goodData) + "```\n"
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("wb.asterml", goodSrc, 1, now)
	if err != nil {
		t.Fatalf("StartScientificRun WB failed: %v", err)
	}

	vaultRoot := filepath.Join(t.TempDir(), "VaultWB")
	store := &wave4VaultStoreAdapter{vaultRoot: vaultRoot}
	pngBytes := makeWave4LargePNG(t, 1180, 1180)
	if len(pngBytes) <= ExternalAttachmentThresholdBytes {
		t.Fatalf("expected >2 MiB PNG fixture, got %d bytes", len(pngBytes))
	}
	if err := AttachRunWBStripECLImage(run, "att-wb", "strip-1", "ecl_col1_vinc.png", pngBytes, store, 1180, 1180, 450, now.Add(time.Minute)); err != nil {
		t.Fatalf("AttachRunWBStripECLImage: %v", err)
	}
	shaBeforeROI := run.Operations[0].WBMembrane.Model.Strips[0].ECLSlot.SHA256
	assetRel := run.Operations[0].WBMembrane.Model.Strips[0].ECLSlot.AssetPath
	if shaBeforeROI == "" || assetRel == "" {
		t.Fatalf("expected SHA-256 and external assetPath, got %+v", run.Operations[0].WBMembrane.Model.Strips[0].ECLSlot)
	}
	if err := AddRunWBStripROI(run, "att-wb", "strip-1", coreasterdoc.ImageROIBox{
		ID: "roi-col1", Label: "COL1A1 Band", X: 0.2, Y: 0.18, W: 0.6, H: 0.12, ColorKey: "accent",
	}, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("AddRunWBStripROI: %v", err)
	}
	shaAfterROI := run.Operations[0].WBMembrane.Model.Strips[0].ECLSlot.SHA256
	if shaAfterROI != shaBeforeROI {
		t.Fatalf("ROI must remain non-destructive: sha changed %s -> %s", shaBeforeROI, shaAfterROI)
	}
	diskBytes, err := os.ReadFile(filepath.Join(vaultRoot, filepath.FromSlash(assetRel)))
	if err != nil || !bytes.Equal(diskBytes, pngBytes) {
		t.Fatalf("external blob read/compare failed: err=%v len=%d", err, len(diskBytes))
	}
	diskSum := sha256.Sum256(diskBytes)
	if hex.EncodeToString(diskSum[:]) != shaAfterROI {
		t.Fatalf("external blob SHA mismatch")
	}
	rawRunJSON, _ := json.Marshal(run)
	if len(rawRunJSON) > 64*1024 || bytes.Contains(rawRunJSON, []byte("iVBORw0KGgo")) {
		t.Fatalf("Run JSON must stay compact without inline base64 PNG (size=%d)", len(rawRunJSON))
	}
	if _, err := os.Stat(filepath.Join(vaultRoot, filepath.FromSlash(assetRel))); err != nil {
		t.Fatalf("expected external blob file on disk: %v", err)
	}
}

func TestWave4_Thermocycler_LidBlockRampTimeAndSC21Bridge(t *testing.T) {
	// 1. Low lid temp 90C warns rather than hard-blocking, while out-of-range lid temp 140C blocks StartScientificRun
	tcWarn := coreasterdoc.DefaultThermocyclerModel("standard_pcr")
	tcWarn.LidTempC = 90
	evWarn := coreasterdoc.EvaluateThermocycler(tcWarn)
	if _, blk := coreasterdoc.HasBlockingThermocyclerIssue(evWarn); blk {
		t.Fatalf("90C lid temp should warn rather than hard-block")
	}
	tcOutOfRange := coreasterdoc.DefaultThermocyclerModel("standard_pcr")
	tcOutOfRange.LidTempC = 140
	badSrc := "---\nasterml: \"2.1\"\nid: exp-tc-bad\ntitle: TC Bad\nstage: planned\n---\n\n```asterlab\n" +
		mustYAMLTest(t, coreasterdoc.SerializeThermocyclerToTimer("tc-1", "PCR", tcOutOfRange)) + "```\n"
	if _, err := StartScientificRun("tc_bad.asterml", badSrc, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "热盖温度") {
		t.Fatalf("expected out-of-range lid_temp 140C to block StartScientificRun, got err=%v", err)
	}

	// 2. Valid qPCR bridges to SC-21 interval & records Run confirmation
	qpcr := coreasterdoc.DefaultThermocyclerModel("rt_qpcr_sybr")
	iv := qpcr.ToTimelineInterval("分子间", 10)
	if iv.ActionKind != "wait" || iv.DurationMin <= 0 {
		t.Fatalf("expected valid SC-21 bridge interval, got %+v", iv)
	}
	goodSrc := "---\nasterml: \"2.1\"\nid: exp-tc-good\ntitle: TC Good\nstage: planned\n---\n\n```asterlab\n" +
		mustYAMLTest(t, coreasterdoc.SerializeThermocyclerToTimer("tc-1", "qPCR", qpcr)) + "```\n"
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("tc_good.asterml", goodSrc, 1, now)
	if err != nil {
		t.Fatalf("StartScientificRun qPCR failed: %v", err)
	}
	if err := ConfirmRunThermocyclerActual(run, "tc-1", run.Operations[0].Timer.PlannedSec+45, 105.0, "Melt clean", now.Add(time.Hour)); err != nil {
		t.Fatalf("ConfirmRunThermocyclerActual: %v", err)
	}
	if run.Operations[0].Timer.Status != "completed" || *run.Operations[0].Thermocycler.ActualLidTempC != 105.0 {
		t.Fatalf("unexpected thermocycler Run record: %+v", run.Operations[0])
	}
}

func TestWave4_MasterMix_OrderConservationAndOverVolumeBlock(t *testing.T) {
	// 1. Over-volume blocks StartScientificRun
	mmBad := coreasterdoc.DefaultMasterMixBlockModel()
	mmBad.ReactionVolUL = 5.0 // 2X SYBR Mix (0.5*5=2.5) + Fwd (0.2) + Rev (0.2) + cDNA (2.0) = 4.9 -> add enzyme 1.0 -> 5.9 > 5.0
	mmBad.Components = append(mmBad.Components, scimath.MasterMixComponent{
		ID: "mm-extra", Name: "Spike", Mode: scimath.MasterMixModeFixedVol, StepOrder: 6, PerRxnUL: 1.0,
	})
	badSrc := "---\nasterml: \"2.1\"\nid: exp-mm-bad\ntitle: MM Bad\nstage: planned\n---\n\n```asterlab\n" +
		mustYAMLTest(t, coreasterdoc.SerializeMasterMixToCalculator("calc-mm", "MM", mmBad)) + "```\n"
	if _, err := StartScientificRun("mm_bad.asterml", badSrc, 1, time.Now()); err == nil || !strings.Contains(err.Error(), "超过设定总体积") {
		t.Fatalf("expected Master Mix over-volume to block StartScientificRun, got err=%v", err)
	}

	// 2. Ordered Run checkoff preserves user StepOrder strictly
	mmGood := coreasterdoc.DefaultMasterMixBlockModel()
	goodSrc := "---\nasterml: \"2.1\"\nid: exp-mm-good\ntitle: MM Good\nstage: planned\n---\n\n```asterlab\n" +
		mustYAMLTest(t, coreasterdoc.SerializeMasterMixToCalculator("calc-mm", "MM", mmGood)) + "```\n"
	now := time.Date(2026, 12, 16, 13, 0, 0, 0, time.UTC)
	run, err := StartScientificRun("mm_good.asterml", goodSrc, 1, now)
	if err != nil {
		t.Fatalf("StartScientificRun MM failed: %v", err)
	}
	steps := run.Operations[0].MasterMix.Steps
	if len(steps) != 5 || steps[0].ID != "mm-1" || steps[4].ID != "mm-5" || !steps[4].ExcludeFromMasterMix {
		t.Fatalf("MasterMix steps order/exclusion mismatch: %+v", steps)
	}
	v := steps[0].PlannedUL
	if err := CheckOffRunMasterMixStep(run, "calc-mm", "mm-1", &v, now.Add(time.Minute)); err != nil {
		t.Fatalf("CheckOffRunMasterMixStep: %v", err)
	}
	if !run.Operations[0].MasterMix.Steps[0].Checked {
		t.Fatalf("expected step mm-1 to be checked")
	}
	proj := ProjectRunOperation(run.Operations[0])
	if proj.TargetBadge != "1/5 加样步序" || strings.Contains(proj.TargetBadge, "0 孔") || proj.PlannedSummary == "—" || proj.ResolvedSummary == "—" {
		t.Fatalf("unexpected RunOperationProjection for MasterMix: %+v", proj)
	}
}
