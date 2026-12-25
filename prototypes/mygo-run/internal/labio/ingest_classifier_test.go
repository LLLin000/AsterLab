package labio

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"
)

func sha256Hex(raw []byte) string {
	s := sha256.Sum256(raw)
	return hex.EncodeToString(s[:])
}

func encodeUTF16LE(s string) []byte {
	u16 := utf16.Encode([]rune(s))
	out := make([]byte, 2+len(u16)*2)
	out[0], out[1] = 0xff, 0xfe
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(out[2+i*2:], v)
	}
	return out
}

func buildTestMatrixRows(rows, cols int, valFn func(r, c int) string, rowLabel bool) []string {
	var lines []string
	for r := 0; r < rows; r++ {
		var cells []string
		if rowLabel {
			cells = append(cells, string(rune('A'+r)))
		}
		for c := 0; c < cols; c++ {
			cells = append(cells, valFn(r, c))
		}
		lines = append(lines, strings.Join(cells, "\t"))
	}
	return lines
}

func TestClassifySpectraMaxSoftMaxPro(t *testing.T) {
	var lines []string
	lines = append(lines,
		"##BLOCKS= 1",
		"Plate:\tPlate1\t1.3\tPlateFormat\tEndpoint\tAbsorbance\tRaw\tFALSE\t1\t\t\t\t\t\t\t\t1\t450\t1\t12\t96\t1\t8",
		"\tTemperature(°C)\t1\t2\t3\t4\t5\t6\t7\t8\t9\t10\t11\t12",
		"\t25.1\t0.101\t0.102\t0.103\t0.451\t0.462\t0.455\t0.890\t0.901\t0.895\t0.044\t0.045\tOVRFLW",
	)
	for r := 1; r < 8; r++ {
		row := []string{"", ""}
		for c := 0; c < 12; c++ {
			row = append(row, fmt.Sprintf("%.3f", 0.1+float64(r)*0.01+float64(c)*0.02))
		}
		lines = append(lines, strings.Join(row, "\t"))
	}
	lines = append(lines, "~End")
	raw := encodeUTF16LE(strings.Join(lines, "\r\n"))

	dec := ClassifyAndIngestFile("cck8_plate1.txt", raw)
	if dec.Kind != IngestPlateReader {
		t.Fatalf("expected IngestPlateReader, got %q (%s)", dec.Kind, dec.Notice)
	}
	if dec.InstrumentBrand != "SpectraMax" {
		t.Fatalf("expected SpectraMax, got %q", dec.InstrumentBrand)
	}
	if dec.RawSHA256 != sha256Hex(raw) {
		t.Fatalf("RawSHA256 mismatch")
	}
	if len(dec.Rows) != 8 || len(dec.Headers) != 13 {
		t.Fatalf("expected 8x13 (Row + 12 cols), got %dx%d", len(dec.Rows), len(dec.Headers))
	}
	// Exact raw strings preserved (zero value alteration!).
	if dec.Rows[0][1] != "0.101" || dec.Rows[0][12] != "OVRFLW" {
		t.Fatalf("raw values altered: A1=%q A12=%q", dec.Rows[0][1], dec.Rows[0][12])
	}
}

func TestClassifyBioTekGen5SkipsLayoutPicksRead1(t *testing.T) {
	var lines []string
	lines = append(lines,
		"Software Version\t3.11.19",
		"Experiment File Path:\tD:\\Data\\elisa.xpt",
		"Reader Type:\tSynergy H1",
		"Actual Temperature:\t25.0",
		"",
		"Layout",
		"\t1\t2\t3\t4\t5\t6\t7\t8\t9\t10\t11\t12",
	)
	lines = append(lines, buildTestMatrixRows(8, 12, func(r, c int) string { return "SPL1" }, true)...)
	lines = append(lines,
		"",
		"Read 1:450",
		"\t1\t2\t3\t4\t5\t6\t7\t8\t9\t10\t11\t12",
	)
	lines = append(lines, buildTestMatrixRows(8, 12, func(r, c int) string {
		if r == 0 && c == 11 {
			return "OVER"
		}
		return fmt.Sprintf("%.4f", 0.0500+float64(r*12+c)*0.0125)
	}, true)...)

	raw := []byte(strings.Join(lines, "\n"))
	dec := ClassifyAndIngestFile("elisa_gen5_export.txt", raw)
	if dec.Kind != IngestPlateReader || dec.InstrumentBrand != "BioTek Gen5" {
		t.Fatalf("expected BioTek Gen5 plate reader, got kind=%q brand=%q notice=%q", dec.Kind, dec.InstrumentBrand, dec.Notice)
	}
	if !strings.Contains(dec.TableTitle, "Read 1:450") {
		t.Fatalf("expected TableTitle to reference Read 1:450, got %q", dec.TableTitle)
	}
	if dec.Rows[0][1] != "0.0500" || dec.Rows[0][12] != "OVER" {
		t.Fatalf("expected raw Read 1 values (not Layout!), got A1=%q A12=%q", dec.Rows[0][1], dec.Rows[0][12])
	}
}

func TestClassifyTecanMatrix384AndLongForm(t *testing.T) {
	// 1. 16x24 matrix with <> corner header
	var lines []string
	hdr := []string{"<>"}
	for c := 1; c <= 24; c++ {
		hdr = append(hdr, fmt.Sprintf("%d", c))
	}
	lines = append(lines, "Application: SparkControl Magellan", "Measurement mode: Absorbance", strings.Join(hdr, "\t"))
	lines = append(lines, buildTestMatrixRows(16, 24, func(r, c int) string {
		if r == 15 && c == 23 {
			return "1.23e-4"
		}
		return fmt.Sprintf("%.3f", 0.200+float64(c)*0.01)
	}, true)...)
	raw384 := []byte(strings.Join(lines, "\n"))

	dec := ClassifyAndIngestFile("tecan_384.txt", raw384)
	if dec.Kind != IngestPlateReader || dec.InstrumentBrand != "Tecan" {
		t.Fatalf("expected Tecan plate reader, got kind=%q brand=%q", dec.Kind, dec.InstrumentBrand)
	}
	if len(dec.Rows) != 16 || len(dec.Headers) != 25 {
		t.Fatalf("expected 16x25 matrix, got %dx%d", len(dec.Rows), len(dec.Headers))
	}
	if dec.Rows[15][24] != "1.23e-4" {
		t.Fatalf("scientific notation altered: P24=%q", dec.Rows[15][24])
	}

	// 2. Long-form Tecan Well / Absorbance CSV
	longCSV := strings.Join([]string{
		"Instrument,Tecan Infinite M200",
		"Well,Sample,Absorbance",
		"A1,Blank,0.042",
		"A2,Ctrl,0.815",
		"B1,Drug,0.403",
	}, "\n")
	decLong := ClassifyAndIngestFile("tecan_long.csv", []byte(longCSV))
	if decLong.Kind != IngestPlateReader || decLong.InstrumentBrand != "Tecan" {
		t.Fatalf("expected Tecan long-form, got kind=%q brand=%q", decLong.Kind, decLong.InstrumentBrand)
	}
	if len(decLong.Rows) != 3 || decLong.Rows[0][2] != "0.042" {
		t.Fatalf("unexpected long-form rows: %+v", decLong.Rows)
	}
}

func TestClassifyQPCRQuantStudioAndBioRadCFX(t *testing.T) {
	// 1. Applied Biosystems QuantStudio with preamble & UTF-16LE
	qsText := strings.Join([]string{
		"* Block Type = 96-Well Fast",
		"* Instrument Type = QuantStudio 5 System",
		"* Chemistry = SYBR_GREEN",
		"",
		"Well\tWell Position\tSample Name\tTarget Name\tTask\tCt",
		"1\tA1\tCtrl-1\tGAPDH\tUNKNOWN\t18.423",
		"2\tA2\tCtrl-1\tIL6\tUNKNOWN\t26.110",
		"3\tH12\tNTC\tIL6\tNTC\tUndetermined",
	}, "\n")
	qsRaw := encodeUTF16LE(qsText)
	decQS := ClassifyAndIngestFile("run_results.txt", qsRaw)
	if decQS.Kind != IngestQPCRResults || decQS.InstrumentBrand != "QuantStudio" {
		t.Fatalf("expected QuantStudio qPCR, got kind=%q brand=%q notice=%q", decQS.Kind, decQS.InstrumentBrand, decQS.Notice)
	}
	if decQS.RawSHA256 != sha256Hex(qsRaw) {
		t.Fatalf("RawSHA256 mismatch")
	}
	if len(decQS.Headers) != 6 || len(decQS.Rows) != 3 {
		t.Fatalf("expected 6 cols x 3 rows, got %d x %d", len(decQS.Headers), len(decQS.Rows))
	}
	if decQS.Rows[2][5] != "Undetermined" {
		t.Fatalf("Undetermined token altered: %q", decQS.Rows[2][5])
	}

	// 2. Bio-Rad CFX export
	cfxCSV := strings.Join([]string{
		"Run Started,2026-12-20 09:00:00",
		"Instrument,Bio-Rad CFX96",
		"Well,Fluor,Target,Content,Sample,Cq",
		"A01,SYBR,ACTB,Unkn-01,Ctrl,17.85",
		"A02,SYBR,TNFa,Unkn-02,Treat,24.12",
		"H12,SYBR,TNFa,NTC,Blank,NaN",
	}, "\n")
	decCFX := ClassifyAndIngestFile("cfx_quant.csv", []byte(cfxCSV))
	if decCFX.Kind != IngestQPCRResults || decCFX.InstrumentBrand != "Bio-Rad CFX" {
		t.Fatalf("expected Bio-Rad CFX qPCR, got kind=%q brand=%q", decCFX.Kind, decCFX.InstrumentBrand)
	}
	if len(decCFX.Rows) != 3 || decCFX.Rows[2][5] != "NaN" {
		t.Fatalf("expected raw Cq rows with NaN preserved, got %+v", decCFX.Rows)
	}
}

func TestClassifyGenericCSVAndXLSX(t *testing.T) {
	csvBytes := []byte("Sample,Concentration,Unit\nS1,10.5,mg/mL\nS2,5.2,mg/mL\n")
	dec := ClassifyAndIngestFile("protein_conc.csv", csvBytes)
	if dec.Kind != IngestGenericTable {
		t.Fatalf("expected IngestGenericTable, got %q", dec.Kind)
	}
	if len(dec.Headers) != 3 || len(dec.Rows) != 2 || dec.Rows[0][1] != "10.5" {
		t.Fatalf("unexpected generic CSV result: %+v", dec)
	}

	// XLSX reuse test via existing minimal XLSX fixture builder
	xlsxBytes := buildMinimalXLSX(t)
	decXLSX := ClassifyAndIngestFile("workbook.xlsx", xlsxBytes)
	if decXLSX.Kind != IngestGenericTable && decXLSX.Kind != IngestPlateReader {
		t.Fatalf("expected table/plate from XLSX, got %q (%s)", decXLSX.Kind, decXLSX.Notice)
	}
	if decXLSX.RawSHA256 != sha256Hex(xlsxBytes) {
		t.Fatalf("XLSX RawSHA256 mismatch")
	}
}

func makeSyntheticPDF(plainText string, compress bool) []byte {
	var body []byte
	if compress {
		var zbuf bytes.Buffer
		zw := zlib.NewWriter(&zbuf)
		_, _ = zw.Write([]byte("BT /F1 12 Tf (" + plainText + ") Tj ET"))
		_ = zw.Close()
		body = append([]byte("stream\n"), zbuf.Bytes()...)
		body = append(body, []byte("\nendstream\n")...)
	} else {
		body = []byte("BT /F1 12 Tf (" + plainText + ") Tj ET\n")
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n1 0 obj << /Length ")
	out.WriteString(fmt.Sprintf("%d", len(body)))
	out.WriteString(" >>\n")
	out.Write(body)
	out.WriteString("endobj\n%%EOF\n")
	return out.Bytes()
}

func TestClassifyPDFDatasheetSOPAndGenericFallback(t *testing.T) {
	coaPDF := makeSyntheticPDF("Certificate of Analysis Catalog No: P0013B Lot No: AJF1042A Storage Temp: -20 C Expiry Date: 2028-06-30", false)
	decCOA := ClassifyAndIngestFile("document_01.pdf", coaPDF)
	if decCOA.Kind != IngestReagentDatasheet {
		t.Fatalf("expected IngestReagentDatasheet, got %q (%s)", decCOA.Kind, decCOA.Notice)
	}

	sdsCompressed := makeSyntheticPDF("Safety Data Sheet CAS No: 67-68-5 Molecular Weight: 78.13 Storage Conditions: RT", true)
	decSDS := ClassifyAndIngestFile("msds_dmso.pdf", sdsCompressed)
	if decSDS.Kind != IngestReagentDatasheet {
		t.Fatalf("expected IngestReagentDatasheet for compressed PDF, got %q (%s)", decSDS.Kind, decSDS.Notice)
	}

	sopPDF := makeSyntheticPDF("Standard Operating Procedure Step 1: Incubate for 30 min. Step 2: Centrifuge at 300 xg. Wash buffer blocking buffer.", false)
	decSOP := ClassifyAndIngestFile("assay_flow.pdf", sopPDF)
	if decSOP.Kind != IngestSOPDocument {
		t.Fatalf("expected IngestSOPDocument, got %q (%s)", decSOP.Kind, decSOP.Notice)
	}

	invoicePDF := makeSyntheticPDF("Monthly Cafeteria Invoice Total Due: $42.50 Thank you for your order.", false)
	decInv := ClassifyAndIngestFile("invoice.pdf", invoicePDF)
	if decInv.Kind != IngestAttachment {
		t.Fatalf("unrelated PDF must fall back to IngestAttachment, got %q", decInv.Kind)
	}
}

func TestClassifySOPDocxAndMarkdown(t *testing.T) {
	md := []byte("# Western Blot SOP\n\n## Step 1: Blocking\nIncubate for 60 min with blocking buffer.\n\n## Step 2: Washing\nWash 3x with TBST.\n")
	decMD := ClassifyAndIngestFile("wb_protocol.md", md)
	if decMD.Kind != IngestSOPDocument {
		t.Fatalf("expected IngestSOPDocument for md SOP, got %q", decMD.Kind)
	}

	docxBytes, err := ExportDocx(DocxDocument{
		Title: "Cell Passaging SOP",
		Sections: []DocxSection{
			{
				Heading:    "1. Trypsinize cells",
				Level:      1,
				Paragraphs: []DocxPara{{Text: "Incubate for 3 min at 37 C and centrifuge at 300 xg."}},
			},
		},
	})
	if err != nil {
		t.Fatalf("ExportDocx failed: %v", err)
	}
	decDocx := ClassifyAndIngestFile("passaging.docx", docxBytes)
	if decDocx.Kind != IngestSOPDocument {
		t.Fatalf("expected IngestSOPDocument for docx SOP, got %q (%s)", decDocx.Kind, decDocx.Notice)
	}
}

func TestClassifyImageAndSafeUnknownFallbacks(t *testing.T) {
	pngBytes := buildTestPNG(t, 16, 16)
	decImg := ClassifyAndIngestFile("gel_band.png", pngBytes)
	if decImg.Kind != IngestImage || decImg.RawSHA256 != sha256Hex(pngBytes) {
		t.Fatalf("expected IngestImage, got %+v", decImg)
	}

	// Plain text disguised as .png must NOT pass as IngestImage.
	fakePNG := []byte("hello world not a real png")
	decFake := ClassifyAndIngestFile("fake.png", fakePNG)
	if decFake.Kind != IngestAttachment {
		t.Fatalf("fake .png must safely fall back to IngestAttachment, got %q", decFake.Kind)
	}

	// Random ZIP archive must safely fall back to IngestAttachment.
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	w, _ := zw.Create("readme.txt")
	_, _ = w.Write([]byte("arbitrary zip contents"))
	_ = zw.Close()
	decZip := ClassifyAndIngestFile("archive.zip", zbuf.Bytes())
	if decZip.Kind != IngestAttachment {
		t.Fatalf("arbitrary zip must fall back to IngestAttachment, got %q", decZip.Kind)
	}

	// Arbitrary binary blob must safely fall back to IngestAttachment.
	bin := []byte{0x00, 0x01, 0x7f, 0xfe, 0x00, 0xaa, 0xbb, 0xcc, 0x10, 0x00}
	decBin := ClassifyAndIngestFile("raw_dump.dat", bin)
	if decBin.Kind != IngestAttachment {
		t.Fatalf("arbitrary binary must fall back to IngestAttachment, got %q", decBin.Kind)
	}

	// Random short prose note must safely fall back to IngestAttachment.
	note := []byte("Remember to call the supplier about delayed delivery tomorrow afternoon.")
	decNote := ClassifyAndIngestFile("todo.txt", note)
	if decNote.Kind != IngestAttachment {
		t.Fatalf("random note must fall back to IngestAttachment, got %q", decNote.Kind)
	}

	// Empty file must safely fall back to IngestAttachment.
	decEmpty := ClassifyAndIngestFile("empty.csv", nil)
	if decEmpty.Kind != IngestAttachment {
		t.Fatalf("empty file must fall back to IngestAttachment, got %q", decEmpty.Kind)
	}
}
