package shell

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/vault"
)

func TestCSVPreview_256KBStreamingLargeFile(t *testing.T) {
	tmp := t.TempDir()
	csvAbs := filepath.Join(tmp, "flow_cytometry_large.csv")
	var sb strings.Builder
	// Prepend UTF-8 BOM to verify clean stripping.
	sb.WriteString("\xEF\xBB\xBF")
	sb.WriteString("EventID,Sample,FSC_A,SSC_A,Conc_uM,PValue,Note\n")
	for i := 1; i <= 20000; i++ {
		fmt.Fprintf(&sb, "%06d,Sample_%05d,%d,%d,12.5 µM,< 0.001,measurement_payload_%06d\n", i, i, 1000+i%5000, 400+i%900, i)
	}
	if sb.Len() <= int(CSVPreviewMaxStreamBytes)*4 {
		t.Fatalf("expected test CSV > 1 MiB, got %d bytes", sb.Len())
	}
	if err := os.WriteFile(csvAbs, []byte(sb.String()), 0o644); err != nil {
		t.Fatalf("write large csv: %v", err)
	}

	data := LoadFilePreview("ExoGel/data/Fig1/flow_cytometry_large.csv", csvAbs, nil)
	if !data.IsTabular {
		t.Fatalf("expected tabular preview")
	}
	if data.StreamedBytes != CSVPreviewMaxStreamBytes {
		t.Fatalf("StreamedBytes = %d, want exactly %d (256 KiB cap)", data.StreamedBytes, CSVPreviewMaxStreamBytes)
	}
	if !data.TruncatedAtBytes || data.TotalRowsKnown {
		t.Fatalf("expected TruncatedAtBytes=true TotalRowsKnown=false, got truncated=%v known=%v", data.TruncatedAtBytes, data.TotalRowsKnown)
	}
	if len(data.Rows) != MaxCSVPreviewRows {
		t.Fatalf("len(Rows) = %d, want %d", len(data.Rows), MaxCSVPreviewRows)
	}
	if data.Headers[0] != "EventID" {
		t.Fatalf("UTF-8 BOM not stripped cleanly: headers[0] = %q", data.Headers[0])
	}
	if data.Encoding != "UTF-8" {
		t.Fatalf("Encoding = %q, want UTF-8", data.Encoding)
	}

	meta := FormatPreviewStatusMeta(data)
	if !strings.Contains(meta, "已预览前 50 行") || !strings.Contains(meta, "MB") {
		t.Fatalf("unexpected status meta for large CSV: %q", meta)
	}

	// Numeric columns (EventID, FSC_A, SSC_A, Conc_uM with unit, PValue with '<') auto-detected.
	numCols := detectPreviewNumericCols(data.Rows, data.TotalCols)
	for _, ci := range []int{0, 2, 3, 4, 5} {
		if !numCols[ci] {
			t.Fatalf("expected column %d (%s) detected as numeric for right-aligned tnum", ci, data.Headers[ci])
		}
	}
	if numCols[1] || numCols[6] {
		t.Fatalf("expected text columns 1 and 6 left-aligned, got %v", numCols)
	}

	// Render preview and verify crisp truncation footer + honest TSV copy menu + Nous handoff.
	var sentRel string
	sh := &Shell{
		VaultPathInput:   tmp,
		OnSendFileToNous: func(rel string) { sentRel = rel },
	}
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.withHost(func() {
			sh.RenderFilePreview(theme.GetTokens(c.Theme()), data)
		})
	}, 1024, 700, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()

	wantFooter := fmt.Sprintf("已预览前 50 行 · 共 %s（只读预览）", FormatFileSizeZH(data.SizeBytes))
	if !tt.HasText(wantFooter) {
		t.Fatalf("missing truncation footer %q; texts=%v", wantFooter, tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: 280, Y: 220})
	tt.Frame()
	if !tt.HasText("复制当前预览前 50 行 (TSV)") {
		t.Fatalf("expected honest truncated TSV menu item; texts=%v", tt.Texts())
	}
	if !tt.HasText("发给 AsterNous 分析") {
		t.Fatalf("expected 发给 AsterNous 分析 in CSV right-click menu")
	}
	if err := tt.Click("发给 AsterNous 分析"); err != nil {
		t.Fatalf("click 发给 AsterNous 分析: %v", err)
	}
	tt.Frame()
	if sentRel != "ExoGel/data/Fig1/flow_cytometry_large.csv" {
		t.Fatalf("sentRel = %q, want ExoGel/data/Fig1/flow_cytometry_large.csv", sentRel)
	}
}

func TestCSVPreview_UTF16SemicolonAndWideColGuard(t *testing.T) {
	tmp := t.TempDir()

	// 1. UTF-16LE BOM + semicolon delimiter.
	var buf bytes.Buffer
	buf.Write([]byte{0xFF, 0xFE})
	txt := "样本;温度;浓度\r\n对照组;37.0 °C;1.2e-4\r\n给药组;37.2 °C;2.5e-4\r\n"
	for _, u := range utf16.Encode([]rune(txt)) {
		_ = binary.Write(&buf, binary.LittleEndian, u)
	}
	u16Path := filepath.Join(tmp, "instrument_eu.csv")
	if err := os.WriteFile(u16Path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	d1 := LoadFilePreview("data/instrument_eu.csv", u16Path, nil)
	if d1.Encoding != "UTF-16LE" || d1.Delimiter != ';' || d1.TotalCols != 3 || d1.Headers[0] != "样本" {
		t.Fatalf("unexpected UTF-16LE semicolon parse: enc=%q delim=%q cols=%d headers=%v err=%q",
			d1.Encoding, d1.Delimiter, d1.TotalCols, d1.Headers, d1.ParseErr)
	}

	// 2. Wide matrix (> 60 columns) capped cleanly at MaxCSVPreviewCols.
	var wide strings.Builder
	cols := make([]string, 85)
	vals := make([]string, 85)
	for i := range cols {
		cols[i] = fmt.Sprintf("G%03d", i)
		vals[i] = fmt.Sprintf("%.2f", float64(i)*0.1)
	}
	wide.WriteString(strings.Join(cols, ",") + "\n")
	wide.WriteString(strings.Join(vals, ",") + "\n")
	widePath := filepath.Join(tmp, "wide.csv")
	if err := os.WriteFile(widePath, []byte(wide.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	d2 := LoadFilePreview("data/wide.csv", widePath, nil)
	if !d2.ColsTruncated || d2.TotalCols != MaxCSVPreviewCols {
		t.Fatalf("expected ColsTruncated=true TotalCols=%d, got truncated=%v cols=%d",
			MaxCSVPreviewCols, d2.ColsTruncated, d2.TotalCols)
	}
}

func TestFileTree_FolderAndFileUnifiedNousHandoffWithSealGuard(t *testing.T) {
	root := t.TempDir()
	v, err := vault.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	nestedPNG := v.AbsPath("ExoGel/data/Fig1/wb.png")
	if err := os.MkdirAll(filepath.Dir(nestedPNG), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nestedPNG, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	tree, files, err := v.ScanTree()
	if err != nil {
		t.Fatal(err)
	}

	var handed []string
	sh := &Shell{
		VaultTree:        tree,
		VaultFiles:       files,
		OnSendFileToNous: func(rel string) { handed = append(handed, rel) },
		IsDocumentSealed: func(rel string) bool { return rel == "ExoGel/data/Fig1/wb.png" },
	}
	tt := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		sh.RenderNavigation()
	}, 1280, 800, ui.TesterOptions{})
	defer tt.Close()
	tt.Frame()

	// Folder right-click exposes unified 发给 AsterNous 分析 (even when folder holds a sealed file!).
	if err := tt.RightClick("ExoGel"); err != nil {
		t.Fatalf("right click folder ExoGel: %v", err)
	}
	tt.Frame()
	if !menuContains(tt, "发给 AsterNous 分析") {
		t.Fatalf("expected 发给 AsterNous 分析 in folder context menu; menu=%v texts=%v", tt.Menu(), tt.Texts())
	}
	clickMenuItem(t, tt, "发给 AsterNous 分析")
	if len(handed) != 1 || handed[0] != "ExoGel/" {
		t.Fatalf("expected folder handoff 'ExoGel/', got %v", handed)
	}

	// Expand custom/default data/ and nested Fig1/, then verify sealed leaf file still exposes Nous handoff.
	if err := tt.Click("data"); err != nil {
		t.Fatalf("expand data/: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Fig1") {
		t.Fatalf("expected nested Fig1/ visible under data/, texts=%v", tt.Texts())
	}
	if err := tt.RightClick("wb.png"); err != nil {
		t.Fatalf("right click nested wb.png: %v", err)
	}
	tt.Frame()
	clickMenuItem(t, tt, "发给 AsterNous 分析")
	if len(handed) != 2 || handed[1] != "ExoGel/data/Fig1/wb.png" {
		t.Fatalf("expected nested file handoff 'ExoGel/data/Fig1/wb.png', got %v", handed)
	}
}

func TestLightbox_PointerCenteredZoom8xAndLayerStackEsc(t *testing.T) {
	// 1. Mathematical invariant for pointer-centered zoom from 1.0x -> 2.0x -> 8.0x -> 0.5x.
	cursorX, cursorY := float32(120), float32(-80)
	pan1, z1 := kit.ComputeLightboxPointerZoom(cursorX, cursorY, ui.Point{}, 1.0, 2.0)
	if z1 != 2.0 {
		t.Fatalf("z1 = %v, want 2.0", z1)
	}
	if math.Abs(float64(pan1.X-(-120))) > 0.01 || math.Abs(float64(pan1.Y-80)) > 0.01 {
		t.Fatalf("pan1 = %+v, want (-120, 80)", pan1)
	}

	// Chained zoom to ceiling 8.0x (clamping 12.0 -> 8.0).
	pan2, z2 := kit.ComputeLightboxPointerZoom(cursorX, cursorY, pan1, z1, 12.0)
	if z2 != 8.0 {
		t.Fatalf("expected zoom ceiling clamped to 8.0, got %v", z2)
	}
	// Focal pixel (image coord 120,-80) must still map to screen (120,-80) relative to center.
	screenX := pan2.X + z2*cursorX
	screenY := pan2.Y + z2*cursorY
	if math.Abs(float64(screenX-cursorX)) > 0.05 || math.Abs(float64(screenY-cursorY)) > 0.05 {
		t.Fatalf("focal drift at 8.0x: screen=(%.2f, %.2f) want (%.2f, %.2f)", screenX, screenY, cursorX, cursorY)
	}

	// Zoom below min clamps to 0.5x with centered zero pan.
	panMin, zMin := kit.ComputeLightboxPointerZoom(cursorX, cursorY, pan2, z2, 0.2)
	if zMin != 0.5 || panMin != (ui.Point{}) {
		t.Fatalf("expected min zoom 0.5 with zero pan, got z=%v pan=%+v", zMin, panMin)
	}

	// 2. Shell LayerStack TierLightbox Esc arbitration.
	sh := &Shell{}
	drawerOpen := true
	lbOpen := true
	sh.RegisterLightboxLayer("test-lb", lbOpen, func() bool {
		if drawerOpen {
			drawerOpen = false
			return true
		}
		lbOpen = false
		return true
	})
	top, ok := sh.layerArbiter().TopSpec()
	if !ok || top.Tier != TierLightbox || top.ID != "test-lb" {
		t.Fatalf("expected TierLightbox top spec, got %+v ok=%v", top, ok)
	}
	// First Esc consumes drawer only (re-registered on next frame).
	if id, hit := sh.UnwindTopOnEsc(false); !hit || id != "test-lb" || drawerOpen || !lbOpen {
		t.Fatalf("first Esc: id=%q hit=%v drawerOpen=%v lbOpen=%v", id, hit, drawerOpen, lbOpen)
	}
	sh.RegisterLightboxLayer("test-lb", lbOpen, func() bool {
		lbOpen = false
		return true
	})
	// Second Esc closes lightbox cleanly.
	if id, hit := sh.UnwindTopOnEsc(false); !hit || id != "test-lb" || lbOpen {
		t.Fatalf("second Esc: id=%q hit=%v lbOpen=%v", id, hit, lbOpen)
	}
}
