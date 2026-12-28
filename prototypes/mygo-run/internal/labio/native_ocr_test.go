package labio

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

func TestOCRBBoxClusteringScrambledNanoDrop(t *testing.T) {
	// Deliberately scrambled multi-column word order (as returned by Windows OCR
	// on NanoDrop tables). Slight Y jitter (+/- 3px) tests adaptive row clustering.
	words := []OCRWord{
		{Text: "2.05", X: 360, Y: 72, W: 45, H: 18},
		{Text: "WT_1", X: 20, Y: 40, W: 52, H: 18},
		{Text: "A260/230", X: 350, Y: 10, W: 90, H: 18},
		{Text: "1.92", X: 240, Y: 41, W: 45, H: 18},
		{Text: "Sample", X: 20, Y: 11, W: 66, H: 18},
		{Text: "245.3", X: 130, Y: 39, W: 58, H: 18},
		{Text: "KO_2", X: 20, Y: 70, W: 54, H: 18},
		{Text: "2.11", X: 360, Y: 42, W: 45, H: 18},
		{Text: "ng/pL", X: 130, Y: 10, W: 58, H: 18},
		{Text: "A260/280", X: 235, Y: 12, W: 90, H: 18},
		{Text: "189.7", X: 130, Y: 71, W: 58, H: 18},
		{Text: "1.86", X: 240, Y: 73, W: 45, H: 18},
	}

	lines := ClusterWordsToLines(words)
	if len(lines) != 3 {
		t.Fatalf("expected 3 clustered lines, got %d: %+v", len(lines), lines)
	}
	if lines[0].Text != "Sample ng/pL A260/280 A260/230" {
		t.Errorf("row 0 mismatch: got %q", lines[0].Text)
	}
	if lines[1].Text != "WT_1 245.3 1.92 2.11" {
		t.Errorf("row 1 mismatch: got %q", lines[1].Text)
	}
	if lines[2].Text != "KO_2 189.7 1.86 2.05" {
		t.Errorf("row 2 mismatch: got %q", lines[2].Text)
	}

	doc := &OCRDocument{
		Lines:      lines,
		EngineLang: "zh-Hans-CN",
	}
	res := ParseInstrumentOCR(doc)
	if res.Kind != InstrumentOCRNanoDrop {
		t.Fatalf("expected Kind=nanodrop, got %q", res.Kind)
	}
	if len(res.NanoDrop) != 2 {
		t.Fatalf("expected 2 NanoDrop rows, got %d: %+v", len(res.NanoDrop), res.NanoDrop)
	}
	r0 := res.NanoDrop[0]
	if r0.Sample != "WT_1" || math.Abs(r0.ConcNgUL-245.3) > 1e-6 || math.Abs(r0.A260280-1.92) > 1e-6 || math.Abs(r0.A260230-2.11) > 1e-6 {
		t.Errorf("unexpected row 0: %+v", r0)
	}
	if r0.ConcUnitRaw != "ng/pL" || r0.ConfidenceNote == "" {
		t.Errorf("expected preserved raw unit ng/pL + confidence warning note, got %+v", r0)
	}
	if !hasOCRWarnCode(res.Warnings, "suspicious_unit_pl") {
		t.Errorf("expected suspicious_unit_pl warning, got %+v", res.Warnings)
	}
}

func TestOCRNormalizationAndWarnings(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"23 ． 8 。 （", "23.8 °C"},
		{"23 . 8 .", "23.8 ."},
		{"无 水 乙 醇", "无水乙醇"},
		{"pH  7 . 42   ATC   25 ° C", "pH 7.42 ATC 25 °C"},
		{"D2650-100ML", "D2650-100ML"},
		{"- 20 ℃ 避 光 保 存", "-20 °C 避光保存"},
		{"-20°C", "-20 °C"},
		{"100 pL", "100 pL"}, // MUST NOT silently rewrite to μL
		{"50 gL", "50 gL"},   // MUST NOT silently rewrite to mL/μL
		{"ng / μL", "ng/μL"},
		{"A260 / 280", "A260/280"},
	}
	for _, tc := range cases {
		if got := NormalizeOCRText(tc.in); got != tc.want {
			t.Errorf("NormalizeOCRText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// Ensure "23 ． 8 。 （" is never misparsed as negative "-8".
	normTemp := NormalizeOCRText("23 ． 8 。 （")
	if strings.Contains(normTemp, "-8") {
		t.Fatalf("temperature misparsed as negative number: %q", normTemp)
	}

	// Warning checks.
	doc := &OCRDocument{
		EngineLang: "zh-Hans-CN",
		RawText:    "体积: 100 pL\n缓冲: 50gL\n读数: 0.00 g\n温度: 23 ． 8 。 （",
		Lines: []OCRLine{
			{Text: "体积: 100 pL"},
			{Text: "缓冲: 50gL"},
			{Text: "读数: 0.00 g"},
			{Text: "温度: 23 ． 8 。 （"},
		},
	}
	PostProcessOCRDocument(doc)
	for _, code := range []string{"suspicious_unit_pl", "suspicious_unit_gl", "suspicious_zero_value", "zh_pack_english_risk"} {
		if !hasOCRWarnCode(doc.Warnings, code) {
			t.Errorf("missing expected warning code %q in %+v", code, doc.Warnings)
		}
	}
	// Verify raw suspicious token stayed intact in normalized line.
	if !strings.Contains(doc.Lines[0].Text, "100 pL") {
		t.Errorf("expected suspicious token 100 pL preserved, got %q", doc.Lines[0].Text)
	}
	if doc.Lines[3].Text != "温度: 23.8 °C" {
		t.Errorf("expected line 3 normalized to %q, got %q", "温度: 23.8 °C", doc.Lines[3].Text)
	}
}

func TestInstrumentOCRBalanceAndSevenSegRejection(t *testing.T) {
	// Normal stable balance reading.
	doc := &OCRDocument{
		Lines: []OCRLine{
			{Text: "STABLE"},
			{Text: "12.345 g"},
		},
	}
	res := ParseInstrumentOCR(doc)
	if res.Kind != InstrumentOCRBalance || res.Balance == nil {
		t.Fatalf("expected balance result, got %+v", res)
	}
	if !res.Balance.HasValue || math.Abs(res.Balance.Value-12.345) > 1e-6 || res.Balance.Unit != "g" || !res.Balance.Stable || res.Balance.SevenSegSuspected {
		t.Errorf("unexpected balance reading: %+v", res.Balance)
	}

	// Zero balance warning.
	zeroDoc := &OCRDocument{
		Lines: []OCRLine{{Text: "0.00 mg STABLE"}},
	}
	zeroRes := ParseInstrumentOCR(zeroDoc)
	if zeroRes.Kind != InstrumentOCRBalance || zeroRes.Balance == nil || zeroRes.Balance.Unit != "mg" {
		t.Fatalf("unexpected zero balance result: %+v", zeroRes)
	}
	if !hasOCRWarnCode(zeroRes.Warnings, "suspicious_zero_value") {
		t.Errorf("expected suspicious_zero_value warning for 0.00 mg, got %+v", zeroRes.Warnings)
	}

	// 7-segment display rejection: saw STABLE without any readable digits.
	segDoc := &OCRDocument{
		Lines: []OCRLine{
			{Text: "STABLE"},
			{Text: "g"},
		},
	}
	segRes := ParseInstrumentOCR(segDoc)
	if segRes.Kind != InstrumentOCRBalance || segRes.Balance == nil {
		t.Fatalf("expected balance rejection result, got %+v", segRes)
	}
	if segRes.Balance.HasValue || !segRes.Balance.SevenSegSuspected || !segRes.Balance.Stable || segRes.Balance.Unit != "g" {
		t.Errorf("expected SevenSegSuspected=true without value, got %+v", segRes.Balance)
	}
	if !hasOCRWarnCode(segRes.Warnings, "seven_seg_unsupported") {
		t.Errorf("expected seven_seg_unsupported warning, got %+v", segRes.Warnings)
	}
	if len(segRes.Hints) == 0 || !strings.Contains(segRes.Hints[0], "7 段") {
		t.Errorf("expected clear 7-segment Chinese hint, got %+v", segRes.Hints)
	}
}

func TestInstrumentOCRPHMeterAndReagentBottle(t *testing.T) {
	// pH meter with corrupted degree symbol.
	phDoc := &OCRDocument{
		EngineLang: "zh-Hans-CN",
		RawText:    "pH 7 . 42 ATC\n23 ． 8 。 （",
		Lines: []OCRLine{
			{Text: "pH 7 . 42 ATC"},
			{Text: "23 ． 8 。 （"},
		},
	}
	phRes := ParseInstrumentOCR(phDoc)
	if phRes.Kind != InstrumentOCRPHMeter || phRes.PH == nil {
		t.Fatalf("expected ph_meter result, got %+v", phRes)
	}
	if !phRes.PH.HasPH || math.Abs(phRes.PH.PH-7.42) > 1e-6 {
		t.Errorf("expected pH=7.42, got %+v", phRes.PH)
	}
	if !phRes.PH.HasTempC || math.Abs(phRes.PH.TempC-23.8) > 1e-6 {
		t.Errorf("expected TempC=23.8, got %+v", phRes.PH)
	}
	if !phRes.PH.ATC {
		t.Errorf("expected ATC=true, got %+v", phRes.PH)
	}

	// Reagent bottle label containing "pH 7.4" MUST stay reagent_bottle, not ph_meter.
	bottleDoc := &OCRDocument{
		EngineLang: "zh-Hans-CN",
		Lines: []OCRLine{
			{Text: "国 药 集 团 化 学 试 剂 有 限 公 司"},
			{Text: "PBS 缓冲液 pH 7.4"},
			{Text: "货号 10009218"},
			{Text: "100 pL"},
			{Text: "常温保存"},
		},
	}
	bRes := ParseInstrumentOCR(bottleDoc)
	if bRes.Kind != InstrumentOCRReagentBottle {
		t.Fatalf("expected reagent_bottle, got %q (%+v)", bRes.Kind, bRes)
	}
	if !strings.Contains(bRes.ReagentText, "国药集团化学试剂有限公司") {
		t.Errorf("expected CJK spaces collapsed in ReagentText, got %q", bRes.ReagentText)
	}
	if !hasOCRWarnCode(bRes.Warnings, "suspicious_unit_pl") {
		t.Errorf("expected suspicious_unit_pl forwarded from reagent bottle, got %+v", bRes.Warnings)
	}
}

func TestNativeOCRWindowsIntegration(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows native OCR integration test runs only on Windows")
	}
	defer CloseNativeOCRWorker()

	pngPath := renderTestOCRImage(t, []string{
		"Sample  Conc  A260/280",
		"WT_1    245.3  1.92",
		"D2650-100ML  CAS 67-68-5",
	})

	// PowerShell + WinRT OcrEngine cold start can exceed 20s on contended CI runners.
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Call 1: lazy-starts warm PowerShell worker.
	doc1, err := NativeOCR(ctx, pngPath)
	if err != nil {
		if errors.Is(err, ErrNativeOCRUnavailable) {
			t.Skipf("native OCR unavailable on this Windows host: %v", err)
		}
		t.Fatalf("NativeOCR first call failed: %v", err)
	}
	if doc1.EngineLang == "" || len(doc1.Lines) == 0 {
		t.Fatalf("expected non-empty EngineLang and Lines, got %+v", doc1)
	}
	joined := strings.ToUpper(doc1.RawText)
	if !strings.Contains(joined, "245") && !strings.Contains(joined, "D2650") && !strings.Contains(joined, "SAMPLE") {
		t.Fatalf("expected OCR to recognize synthetic text, got rawText=%q lines=%+v", doc1.RawText, doc1.Lines)
	}

	// Call 2: reuses warm worker (should be much faster than cold start).
	doc2, err := NativeOCR(ctx, pngPath)
	if err != nil {
		t.Fatalf("NativeOCR warm call failed: %v", err)
	}
	t.Logf("NativeOCR Windows (%s): cold=%dms warm=%dms lines=%d", doc1.EngineLang, doc1.ElapsedMs, doc2.ElapsedMs, len(doc2.Lines))
	if len(doc2.Lines) == 0 || len(doc2.Lines[0].Words) == 0 {
		t.Fatalf("expected bounding-box words in warm OCR result, got %+v", doc2)
	}
}

func hasOCRWarnCode(warns []OCRWarn, code string) bool {
	for _, w := range warns {
		if w.Code == code {
			return true
		}
	}
	return false
}

func renderTestOCRImage(t *testing.T, lines []string) string {
	t.Helper()
	const scale = 3
	w := 280
	h := 30 + len(lines)*24
	small := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(small, small.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)

	d := &font.Drawer{
		Dst:  small,
		Src:  image.NewUniform(color.Black),
		Face: basicfont.Face7x13,
	}
	for i, ln := range lines {
		d.Dot = fixed.P(12, 24+i*22)
		d.DrawString(ln)
	}

	// Upscale 3x nearest-neighbor so Windows.Media.Ocr reads sharp glyphs reliably.
	big := image.NewRGBA(image.Rect(0, 0, w*scale, h*scale))
	for y := 0; y < h*scale; y++ {
		sy := y / scale
		for x := 0; x < w*scale; x++ {
			big.SetRGBA(x, y, small.RGBAAt(x/scale, sy))
		}
	}

	outPath := filepath.Join(t.TempDir(), "ocr_sample_中文.png")
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, big); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return outPath
}
