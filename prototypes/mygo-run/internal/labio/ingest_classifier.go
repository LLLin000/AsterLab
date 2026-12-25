package labio

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// IngestKind identifies the normalized scientific ingestion category for any
// dropped or file-picker-selected file.
type IngestKind string

const (
	IngestImage            IngestKind = "image"
	IngestPlateReader      IngestKind = "plate_reader"      // SpectraMax / BioTek Gen5 / Tecan 8x12 / 16x24
	IngestQPCRResults      IngestKind = "qpcr_results"      // QuantStudio / Bio-Rad CFX long-form Well/Sample/Target/Ct(Cq)
	IngestGenericTable     IngestKind = "generic_table"     // Plain CSV/TSV/XLSX
	IngestReagentDatasheet IngestKind = "reagent_datasheet" // PDF datasheet / COA / SDS
	IngestSOPDocument      IngestKind = "sop_document"      // SOP Word / PDF / Markdown
	IngestAttachment       IngestKind = "attachment"        // Safe fallback attachment (never mangles document)
)

// IngestDecision describes the classification outcome and raw extracted rows
// (with zero statistical fitting or value modification).
type IngestDecision struct {
	Kind            IngestKind
	InstrumentBrand string // e.g. "SpectraMax", "BioTek Gen5", "Tecan", "QuantStudio", "Bio-Rad CFX"
	Confidence      float64
	TableTitle      string
	Headers         []string
	Rows            [][]string
	RawSHA256       string
	Notice          string
}

var (
	reBioTekReadTitle = regexp.MustCompile(`(?i)^\s*(read\s*\d+\s*[:\-]\s*[^\t,;]+|wavelength\s*[:\-]?\s*\d+\s*nm|abs\s*\d{3}\b)`)
	reSpectraMaxBlock = regexp.MustCompile(`(?i)(?:^##\s*blocks=|^plate:\s*|^~end$|softmax\s*pro|spectramax)`)
	rePDFStringLit    = regexp.MustCompile(`\(([^()\\]*(?:\\.[^()\\]*)*)\)`)
	rePDFStream       = regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`)
	reSOPStepMarker   = regexp.MustCompile(`(?im)(?:^|\n)\s*(?:#{1,3}\s+.+|step\s*\d+|步骤\s*[\d一二三四五六七八九十]+|\d+[.)、]\s+\S)`)
)

// ClassifyAndIngestFile is the single pure-Go ingestion entry point shared by
// drag-and-drop and open-file dialogs. It preserves raw instrument values and
// computes RawSHA256 for provenance; unrecognized files safely become IngestAttachment.
func ClassifyAndIngestFile(fileName string, raw []byte) IngestDecision {
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])

	base := filepath.Base(strings.TrimSpace(fileName))
	ext := strings.ToLower(filepath.Ext(base))
	lowerName := strings.ToLower(base)

	if len(raw) == 0 {
		return IngestDecision{
			Kind:       IngestAttachment,
			Confidence: 0,
			RawSHA256:  hash,
			Notice:     "空文件，已作为附件安全保存",
		}
	}

	// 1. Images (magic bytes first so disguised text never passes as an image).
	if imgLabel, ok := detectImageMagic(raw); ok {
		return IngestDecision{
			Kind:       IngestImage,
			Confidence: 0.99,
			TableTitle: base,
			RawSHA256:  hash,
			Notice:     "识别为图片 (" + imgLabel + ")",
		}
	}
	if ext == ".svg" && bytes.Contains(bytes.ToLower(raw[:min(len(raw), 4096)]), []byte("<svg")) {
		return IngestDecision{
			Kind:       IngestImage,
			Confidence: 0.95,
			TableTitle: base,
			RawSHA256:  hash,
			Notice:     "识别为矢量图 (SVG)",
		}
	}

	// 2. PDF documents (datasheet/COA/SDS vs SOP vs safe attachment fallback).
	if isPDFBytes(raw) {
		return classifyPDFBytes(base, lowerName, raw, hash)
	}

	// 3. ZIP-based containers: inspect strictly without extracting to disk.
	if len(raw) >= 4 && raw[0] == 'P' && raw[1] == 'K' && raw[2] == 0x03 && raw[3] == 0x04 {
		return classifyZipContainer(base, ext, lowerName, raw, hash)
	}

	// 4. Reject unknown binary files before attempting text parsing (allow UTF-16 BOM).
	if isLikelyBinary(raw) {
		return IngestDecision{
			Kind:       IngestAttachment,
			Confidence: 0.2,
			TableTitle: base,
			RawSHA256:  hash,
			Notice:     "未识别的二进制文件，已作为附件安全保存",
		}
	}

	// 5. Decode UTF-8 / UTF-16 text (common for SpectraMax and QuantStudio exports).
	text := decodeScientificText(raw)
	if strings.TrimSpace(text) == "" {
		return IngestDecision{
			Kind:       IngestAttachment,
			Confidence: 0,
			TableTitle: base,
			RawSHA256:  hash,
			Notice:     "无可读文本内容，已作为附件安全保存",
		}
	}

	// 6. Check structured instrument exports first (qPCR, then Plate Reader).
	if dec, ok := classifyQPCRText(base, lowerName, text, hash); ok {
		return dec
	}
	if dec, ok := classifyPlateReaderText(base, lowerName, text, hash); ok {
		return dec
	}

	// 7. Markdown / plain text SOP detection (before generic table fallback so prose notes stay safe).
	if isSOPExtensionOrText(ext, lowerName, text) {
		return IngestDecision{
			Kind:       IngestSOPDocument,
			Confidence: sopConfidence(lowerName, text),
			TableTitle: base,
			RawSHA256:  hash,
			Notice:     "识别为 SOP / 实验流程文档",
		}
	}

	// 8. Generic CSV/TSV table fallback for tabular extensions or clearly delimited multi-column data.
	if dec, ok := classifyGenericDelimitedText(base, ext, text, hash); ok {
		return dec
	}

	// 9. Safe default: attach without altering document body.
	return IngestDecision{
		Kind:       IngestAttachment,
		Confidence: 0.3,
		TableTitle: base,
		RawSHA256:  hash,
		Notice:     "已作为普通附件安全保存",
	}
}

func detectImageMagic(raw []byte) (string, bool) {
	if len(raw) >= 8 && bytes.Equal(raw[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "PNG", true
	}
	if len(raw) >= 3 && raw[0] == 0xff && raw[1] == 0xd8 && raw[2] == 0xff {
		return "JPEG", true
	}
	if len(raw) >= 6 && (bytes.Equal(raw[:6], []byte("GIF87a")) || bytes.Equal(raw[:6], []byte("GIF89a"))) {
		return "GIF", true
	}
	if len(raw) >= 12 && bytes.Equal(raw[:4], []byte("RIFF")) && bytes.Equal(raw[8:12], []byte("WEBP")) {
		return "WebP", true
	}
	if len(raw) >= 2 && raw[0] == 'B' && raw[1] == 'M' && len(raw) >= 14 {
		return "BMP", true
	}
	if len(raw) >= 4 && (bytes.Equal(raw[:4], []byte{'I', 'I', '*', 0x00}) || bytes.Equal(raw[:4], []byte{'M', 'M', 0x00, '*'})) {
		return "TIFF", true
	}
	return "", false
}

func isPDFBytes(raw []byte) bool {
	head := raw
	if len(head) > 1024 {
		head = head[:1024]
	}
	return bytes.Contains(head, []byte("%PDF-"))
}

func classifyZipContainer(base, ext, lowerName string, raw []byte, hash string) IngestDecision {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return IngestDecision{
			Kind:       IngestAttachment,
			Confidence: 0.2,
			TableTitle: base,
			RawSHA256:  hash,
			Notice:     "压缩包无法解析，已作为附件安全保存",
		}
	}
	hasWordDoc := false
	hasWorkbook := false
	for _, f := range zr.File {
		name := strings.TrimPrefix(filepath.ToSlash(f.Name), "/")
		switch name {
		case "word/document.xml":
			hasWordDoc = true
		case "xl/workbook.xml":
			hasWorkbook = true
		}
	}

	if hasWorkbook {
		tbl, err := ParseTabularData(raw, TabularOptions{Format: "xlsx"})
		if err == nil && tbl != nil && len(tbl.Rows) > 0 {
			return classifyTabularRows(base, lowerName, tbl.Rows, hash, tbl.Sheet)
		}
		return IngestDecision{
			Kind:       IngestAttachment,
			Confidence: 0.3,
			TableTitle: base,
			RawSHA256:  hash,
			Notice:     "Excel 文件未含可读数据表，已作为附件安全保存",
		}
	}

	if hasWordDoc && (ext == ".docx" || ext == "") {
		elems, err := parseDocxSOPElements(raw)
		if err == nil && len(elems) > 0 {
			var b strings.Builder
			for _, el := range elems {
				if el.text != "" {
					b.WriteString(el.text)
					b.WriteByte('\n')
				}
			}
			txt := b.String()
			if scoreReagentDatasheet(lowerName, txt) >= 3 && scoreSOPText(lowerName, txt) < scoreReagentDatasheet(lowerName, txt) {
				return IngestDecision{
					Kind:       IngestReagentDatasheet,
					Confidence: 0.8,
					TableTitle: base,
					RawSHA256:  hash,
					Notice:     "识别为试剂说明书/COA 文档",
				}
			}
			if scoreSOPText(lowerName, txt) >= 2 || hasSOPFilenameHint(lowerName) || len(elems) >= 2 && hasStructuralSOPDocx(elems) {
				return IngestDecision{
					Kind:       IngestSOPDocument,
					Confidence: sopConfidence(lowerName, txt),
					TableTitle: base,
					RawSHA256:  hash,
					Notice:     "识别为 Word SOP 文档",
				}
			}
		}
	}

	return IngestDecision{
		Kind:       IngestAttachment,
		Confidence: 0.25,
		TableTitle: base,
		RawSHA256:  hash,
		Notice:     "压缩文件已作为附件安全保存",
	}
}

func hasStructuralSOPDocx(elems []sopElement) bool {
	numbered, headings, checks := 0, 0, 0
	for _, el := range elems {
		switch el.kind {
		case sopElemNumber:
			numbered++
		case sopElemHeading:
			headings++
		case sopElemCheck:
			checks++
		}
	}
	return numbered >= 2 || checks >= 1 || headings >= 2
}

func classifyPDFBytes(base, lowerName string, raw []byte, hash string) IngestDecision {
	extracted := extractPDFSearchableText(raw)
	reagentScore := scoreReagentDatasheet(lowerName, extracted)
	sopScore := scoreSOPText(lowerName, extracted)

	if reagentScore >= 2 && reagentScore >= sopScore {
		conf := min(0.96, 0.65+0.07*float64(reagentScore))
		return IngestDecision{
			Kind:       IngestReagentDatasheet,
			Confidence: conf,
			TableTitle: base,
			RawSHA256:  hash,
			Notice:     "识别为试剂说明书 / COA / SDS",
		}
	}
	if hasReagentFilenameHint(lowerName) && reagentScore >= 1 && sopScore <= reagentScore {
		return IngestDecision{
			Kind:       IngestReagentDatasheet,
			Confidence: 0.82,
			TableTitle: base,
			RawSHA256:  hash,
			Notice:     "识别为试剂说明书 / COA / SDS",
		}
	}
	if sopScore >= 2 || (hasSOPFilenameHint(lowerName) && sopScore >= 1) {
		conf := min(0.94, 0.62+0.07*float64(sopScore))
		return IngestDecision{
			Kind:       IngestSOPDocument,
			Confidence: conf,
			TableTitle: base,
			RawSHA256:  hash,
			Notice:     "识别为 PDF SOP / 实验方案",
		}
	}
	return IngestDecision{
		Kind:       IngestAttachment,
		Confidence: 0.4,
		TableTitle: base,
		RawSHA256:  hash,
		Notice:     "普通 PDF 文件，已作为附件安全保存",
	}
}

func extractPDFSearchableText(raw []byte) string {
	const maxPDFScan = 4 << 20
	data := raw
	if len(data) > maxPDFScan {
		data = data[:maxPDFScan]
	}
	var out strings.Builder
	// 1. Direct PDF string literals & readable UTF-8 metadata (covers uncompressed PDFs and /Title).
	appendPDFStrings(&out, data)
	// 2. Bounded zlib FlateDecode stream scanning for standard compressed PDFs.
	matches := rePDFStream.FindAllSubmatchIndex(data, 64)
	for _, idx := range matches {
		if out.Len() > 64<<10 {
			break
		}
		stream := data[idx[2]:idx[3]]
		zr, err := zlib.NewReader(bytes.NewReader(stream))
		if err != nil {
			continue
		}
		dec, err := io.ReadAll(io.LimitReader(zr, 256<<10))
		_ = zr.Close()
		if err != nil || len(dec) == 0 {
			continue
		}
		appendPDFStrings(&out, dec)
	}
	return out.String()
}

func appendPDFStrings(dst *strings.Builder, chunk []byte) {
	for _, m := range rePDFStringLit.FindAllSubmatch(chunk, 1024) {
		s := unescapePDFString(m[1])
		if len(strings.TrimSpace(s)) >= 2 {
			dst.WriteString(s)
			dst.WriteByte(' ')
		}
	}
	// Also keep any UTF-8 CJK/ASCII readable runs directly present in metadata/content.
	if len(chunk) <= 256<<10 {
		if utf8.Valid(chunk) {
			dst.Write(chunk)
			dst.WriteByte('\n')
		}
	}
}

func unescapePDFString(in []byte) string {
	if !bytes.ContainsRune(in, '\\') {
		return string(in)
	}
	var b strings.Builder
	for i := 0; i < len(in); i++ {
		if in[i] == '\\' && i+1 < len(in) {
			i++
			switch in[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '(', ')', '\\':
				b.WriteByte(in[i])
			default:
				b.WriteByte(in[i])
			}
			continue
		}
		if in[i] >= 0x20 || in[i] == '\n' || in[i] == '\t' {
			b.WriteByte(in[i])
		}
	}
	return b.String()
}

func hasReagentFilenameHint(lowerName string) bool {
	for _, kw := range []string{"coa", "sds", "msds", "datasheet", "manual", "说明书", "质检", "安全技术"} {
		if strings.Contains(lowerName, kw) {
			return true
		}
	}
	return false
}

func hasSOPFilenameHint(lowerName string) bool {
	for _, kw := range []string{"sop", "protocol", "procedure", "workflow", "实验流程", "操作规程", "实验步骤", "实验方案"} {
		if strings.Contains(lowerName, kw) {
			return true
		}
	}
	return false
}

func scoreReagentDatasheet(lowerName, text string) int {
	combined := lowerName + "\n" + strings.ToLower(text)
	strong := []string{
		"certificate of analysis", "safety data sheet", "material safety data sheet",
		"msds", "coa", "sds", "catalog no", "cat. no", "cat #", "cat#", "catalog number",
		"lot no", "lot#", "lot number", "batch no", "cas no", "cas:", "cas number",
		"molecular weight", "molecular formula", "reconstitution", "expiration date",
		"expiry date", "storage temp", "storage conditions", "产品说明书", "安全技术说明书",
		"质检报告", "检验报告", "货号", "批号", "批次号", "保存温度", "储存条件", "有效期", "分子量", "分子式",
	}
	score := 0
	for _, kw := range strong {
		if strings.Contains(combined, kw) {
			score++
		}
	}
	return score
}

func scoreSOPText(lowerName, text string) int {
	combined := lowerName + "\n" + strings.ToLower(text)
	cues := []string{
		"standard operating procedure", "sop", "materials and methods",
		"protocol", "procedure", "incubate for", "centrifuge at",
		"wash buffer", "blocking buffer", "before starting", "critical step",
		"标准操作规程", "操作规程", "实验步骤", "操作步骤", "实验流程", "注意事项",
		"孵育", "离心", "重悬", "封板", "配制", "灭菌",
	}
	score := 0
	for _, kw := range cues {
		if strings.Contains(combined, kw) {
			score++
		}
	}
	if len(reSOPStepMarker.FindAllString(text, 6)) >= 2 {
		score++
	}
	return score
}

func isSOPExtensionOrText(ext, lowerName, text string) bool {
	if ext == ".csv" || ext == ".tsv" || ext == ".xlsx" || ext == ".xls" {
		return false
	}
	s := scoreSOPText(lowerName, text)
	if ext == ".md" || ext == ".markdown" {
		return s >= 2 || hasSOPFilenameHint(lowerName)
	}
	if ext == ".txt" || ext == "" {
		return s >= 3 || (hasSOPFilenameHint(lowerName) && s >= 1)
	}
	return false
}

func sopConfidence(lowerName, text string) float64 {
	s := scoreSOPText(lowerName, text)
	c := 0.62 + 0.06*float64(s)
	if hasSOPFilenameHint(lowerName) {
		c += 0.08
	}
	if c > 0.95 {
		c = 0.95
	}
	return c
}

func isLikelyBinary(raw []byte) bool {
	if len(raw) >= 2 && ((raw[0] == 0xff && raw[1] == 0xfe) || (raw[0] == 0xfe && raw[1] == 0xff)) {
		return false // UTF-16 BOM
	}
	sample := raw
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	ctrl := 0
	for _, b := range sample {
		if b == 0 {
			return true
		}
		if b < 0x09 || (b > 0x0d && b < 0x20) {
			ctrl++
		}
	}
	return ctrl*20 > len(sample) // >5% control chars
}

func decodeScientificText(raw []byte) string {
	var text string
	switch {
	case len(raw) >= 2 && raw[0] == 0xff && raw[1] == 0xfe:
		text = decodeUTF16(raw[2:], binary.LittleEndian)
	case len(raw) >= 2 && raw[0] == 0xfe && raw[1] == 0xff:
		text = decodeUTF16(raw[2:], binary.BigEndian)
	default:
		text = string(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return text
}

func decodeUTF16(b []byte, order binary.ByteOrder) string {
	n := len(b) / 2
	u16 := make([]uint16, n)
	for i := 0; i < n; i++ {
		u16[i] = order.Uint16(b[i*2 : i*2+2])
	}
	return string(utf16.Decode(u16))
}

// --- qPCR Parser (QuantStudio & Bio-Rad CFX) ---

func classifyQPCRText(base, lowerName, text, hash string) (IngestDecision, bool) {
	lines := strings.Split(text, "\n")
	delim := detectInstrumentDelimiter(lines)
	rows := make([][]string, 0, len(lines))
	for _, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			rows = append(rows, nil)
			continue
		}
		rows = append(rows, splitTolerantFields(ln, delim))
	}
	return classifyQPCRRows(base, lowerName, text, rows, hash)
}

func classifyQPCRRows(base, lowerName, fullText string, rows [][]string, hash string) (IngestDecision, bool) {
	lowerText := strings.ToLower(fullText)
	if len(lowerText) > 8192 {
		lowerText = lowerText[:8192]
	}

	headerIdx := -1
	brand := ""
	conf := 0.0

	for i, row := range rows {
		if i > 80 {
			break
		}
		if len(row) < 4 {
			continue
		}
		colSet := map[string]bool{}
		for _, cell := range row {
			colSet[normalizeHeaderToken(cell)] = true
		}

		hasWell := colSet["well"] || colSet["well position"]
		hasSample := colSet["sample"] || colSet["sample name"]
		hasTarget := colSet["target"] || colSet["target name"]
		hasCtCq := colSet["ct"] || colSet["cq"] || colSet["cт"] || colSet["ct mean"] || colSet["cq mean"]
		hasTask := colSet["task"]
		hasFluor := colSet["fluor"]
		hasContent := colSet["content"]

		if !hasWell || !hasCtCq || (!hasSample && !hasTarget) {
			continue
		}

		switch {
		case strings.Contains(lowerText, "quantstudio") || strings.Contains(lowerText, "applied biosystems") ||
			strings.Contains(lowerName, "quantstudio") || (colSet["well position"] && colSet["sample name"] && colSet["target name"]):
			brand = "QuantStudio"
			conf = 0.96
			if hasTask || colSet["well position"] {
				conf = 0.98
			}
			headerIdx = i
		case strings.Contains(lowerText, "bio-rad") || strings.Contains(lowerText, "cfx") ||
			strings.Contains(lowerName, "cfx") || (hasFluor && hasContent && colSet["cq"]):
			brand = "Bio-Rad CFX"
			conf = 0.96
			if hasFluor && hasContent {
				conf = 0.98
			}
			headerIdx = i
		case hasWell && hasTarget && hasCtCq && (hasSample || hasTask || hasContent):
			if colSet["cq"] && (hasFluor || hasContent) {
				brand = "Bio-Rad CFX"
			} else if colSet["ct"] || hasTask {
				brand = "QuantStudio"
			} else {
				brand = "qPCR"
			}
			conf = 0.90
			headerIdx = i
		}
		if headerIdx >= 0 {
			break
		}
	}

	if headerIdx < 0 {
		return IngestDecision{}, false
	}

	headers := trimTrailingEmptySlice(rows[headerIdx])
	nCols := len(headers)
	dataRows := make([][]string, 0, len(rows)-headerIdx-1)
	for _, r := range rows[headerIdx+1:] {
		if len(r) == 0 || isAllEmptyCells(r) {
			continue
		}
		// Stop before trailing empty-separated summary metadata blocks that lack well coordinates.
		norm := make([]string, nCols)
		for c := 0; c < nCols && c < len(r); c++ {
			norm[c] = strings.TrimSpace(r[c])
		}
		// Keep all genuine well/measurement rows verbatim (including Undetermined, NaN, NTC).
		if looksLikeQPCRDataRow(headers, norm) {
			dataRows = append(dataRows, norm)
		}
	}
	if len(dataRows) == 0 {
		return IngestDecision{}, false
	}

	title := base
	if brand != "" {
		title = brand + " · qPCR Results"
	}
	return IngestDecision{
		Kind:            IngestQPCRResults,
		InstrumentBrand: brand,
		Confidence:      conf,
		TableTitle:      title,
		Headers:         headers,
		Rows:            dataRows,
		RawSHA256:       hash,
		Notice:          fmt.Sprintf("识别为 %s qPCR 原始长表（%d 行）", brand, len(dataRows)),
	}, true
}

func looksLikeQPCRDataRow(headers, row []string) bool {
	wellIdx := -1
	for i, h := range headers {
		nh := normalizeHeaderToken(h)
		if nh == "well" || nh == "well position" {
			wellIdx = i
			break
		}
	}
	if wellIdx >= 0 && wellIdx < len(row) {
		w := strings.TrimSpace(row[wellIdx])
		if w == "" {
			return false
		}
		// Accept standard well coords (A1, A01, P24) or numeric well indices (1..384).
		if _, _, ok := parseWellCoord(w); ok {
			return true
		}
		if n, err := strconv.Atoi(w); err == nil && n >= 1 && n <= 384 {
			return true
		}
		return false
	}
	return !isAllEmptyCells(row)
}

// --- Plate Reader Parser (SpectraMax / BioTek Gen5 / Tecan) ---

func classifyPlateReaderText(base, lowerName, text, hash string) (IngestDecision, bool) {
	lines := strings.Split(text, "\n")
	delim := detectInstrumentDelimiter(lines)
	rows := make([][]string, 0, len(lines))
	for _, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			rows = append(rows, nil)
			continue
		}
		rows = append(rows, splitTolerantFields(ln, delim))
	}
	return classifyPlateReaderRows(base, lowerName, text, rows, hash)
}

func classifyPlateReaderRows(base, lowerName, fullText string, rows [][]string, hash string) (IngestDecision, bool) {
	brand, brandConf := detectPlateReaderBrand(lowerName, fullText)

	// Strategy A: Matrix block scan (8x12 or 16x24), preferring Read N / numeric measurement blocks over Layout maps.
	if dec, ok := extractBestPlateMatrixBlock(base, brand, brandConf, rows, hash); ok {
		return dec, true
	}

	// Strategy B: Long-form Tecan / plate-reader exports (Well + Absorbance/OD/Fluorescence/Luminescence).
	if brand != "" {
		if dec, ok := extractPlateReaderLongForm(base, brand, brandConf, rows, hash); ok {
			return dec, true
		}
	}

	return IngestDecision{}, false
}

func detectPlateReaderBrand(lowerName, fullText string) (string, float64) {
	head := strings.ToLower(fullText)
	if len(head) > 16384 {
		head = head[:16384]
	}
	combo := lowerName + "\n" + head

	switch {
	case strings.Contains(combo, "spectramax") || strings.Contains(combo, "softmax pro") ||
		strings.Contains(combo, "molecular devices") || reSpectraMaxBlock.MatchString(head):
		return "SpectraMax", 0.97
	case strings.Contains(combo, "biotek") || strings.Contains(combo, "gen5") ||
		strings.Contains(combo, "synergy") || strings.Contains(combo, "cytation") ||
		strings.Contains(combo, "epoch") || (strings.Contains(head, "read 1:") && strings.Contains(head, "actual temperature")):
		return "BioTek Gen5", 0.97
	case strings.Contains(combo, "tecan") || strings.Contains(combo, "magellan") ||
		strings.Contains(combo, "sparkcontrol") || strings.Contains(combo, "infinite m") ||
		strings.Contains(combo, "infinite f") || strings.Contains(combo, "sunrise") ||
		strings.Contains(head, "<>\t1\t2\t3") || strings.Contains(head, "<>,1,2,3"):
		return "Tecan", 0.97
	default:
		return "", 0
	}
}

type matrixCandidate struct {
	headers     []string
	rows        [][]string
	titleHint   string
	plateRows   int
	plateCols   int
	numericHits int
	isReadBlock bool
	isLayout    bool
}

func extractBestPlateMatrixBlock(base, brand string, brandConf float64, rows [][]string, hash string) (IngestDecision, bool) {
	var best *matrixCandidate
	lastSectionTitle := ""

	for i := 0; i < len(rows); i++ {
		row := rows[i]
		if len(row) == 0 || isAllEmptyCells(row) {
			continue
		}
		joined := strings.TrimSpace(strings.Join(nonEmptySlice(row), " "))
		if reBioTekReadTitle.MatchString(joined) || strings.HasPrefix(strings.ToLower(joined), "plate:") {
			lastSectionTitle = strings.TrimSpace(joined)
		}
		if strings.EqualFold(strings.TrimSpace(row[0]), "layout") {
			lastSectionTitle = "Layout"
		}

		// Candidate 1: Labeled matrix starting with row 'A' (optionally preceded by 1..12/24 or <> header row).
		if rl, ok := parsePlateRowLetter(row[0]); ok && rl == 0 {
			startCol := 1
			colHdrCount := 0
			if i > 0 && len(rows[i-1]) > 0 {
				if nCols, sCol, hasHdr := detectPlateColumnHeader(rows[i-1]); hasHdr {
					startCol = sCol
					colHdrCount = nCols
				}
			}
			// SpectraMax format sometimes puts "Temperature(°C)" + numeric values + 12 columns:
			// handle leading column offset only when header confirmed or columns clearly exceed 12/24.
			cand, consumed := collectLabeledPlateCandidate(rows[i:], startCol, colHdrCount, lastSectionTitle)
			if cand != nil {
				if best == nil || scoreMatrixCandidate(cand) > scoreMatrixCandidate(best) {
					best = cand
				}
				i += consumed - 1
				continue
			}
		}

		// Candidate 2: SpectraMax / BioTek unlabeled matrix right under a 1..12 or 1..24 column header row.
		if nCols, sCol, hasHdr := detectPlateColumnHeader(row); hasHdr && (nCols == 12 || nCols == 24) {
			if cand := collectHeaderOnlyPlateCandidate(rows[i+1:], sCol, nCols, lastSectionTitle); cand != nil {
				if best == nil || scoreMatrixCandidate(cand) > scoreMatrixCandidate(best) {
					best = cand
				}
			}
		}
	}

	if best == nil {
		return IngestDecision{}, false
	}
	// Avoid false-positiving a tiny non-plate table unless brand matched or exact 8x12 / 16x24.
	if brand == "" && !((best.plateRows == 8 && best.plateCols == 12) || (best.plateRows == 16 && best.plateCols == 24)) {
		return IngestDecision{}, false
	}
	if best.numericHits == 0 {
		return IngestDecision{}, false
	}

	conf := brandConf
	if conf == 0 {
		conf = 0.86
	}
	if best.plateRows == 8 && best.plateCols == 12 || best.plateRows == 16 && best.plateCols == 24 {
		if brand != "" && conf < 0.98 {
			conf = 0.98
		}
	}

	title := base
	if brand != "" && best.titleHint != "" && !strings.EqualFold(best.titleHint, "layout") {
		title = brand + " · " + best.titleHint
	} else if brand != "" {
		title = fmt.Sprintf("%s · %d×%d Plate", brand, best.plateRows, best.plateCols)
	} else {
		title = fmt.Sprintf("Plate %d×%d", best.plateRows, best.plateCols)
	}

	noticeBrand := brand
	if noticeBrand == "" {
		noticeBrand = "酶标仪"
	}
	return IngestDecision{
		Kind:            IngestPlateReader,
		InstrumentBrand: brand,
		Confidence:      conf,
		TableTitle:      title,
		Headers:         best.headers,
		Rows:            best.rows,
		RawSHA256:       hash,
		Notice:          fmt.Sprintf("识别为 %s 原始孔板矩阵（%d×%d）", noticeBrand, best.plateRows, best.plateCols),
	}, true
}

func detectPlateColumnHeader(row []string) (colCount, startCol int, ok bool) {
	if len(row) < 3 {
		return 0, 0, false
	}
	// Standard numeric header (with optional leading label like "", "Read", "<>", "Temperature(°C)").
	if n, s, ok := detectColumnHeaderRow(row); ok {
		return n, s, true
	}
	// SpectraMax exports sometimes have two leading columns: e.g. ["", "Temperature(°C)", "1", "2", ..., "12"].
	for start := 2; start < len(row) && start <= 3; start++ {
		if _, err := strconv.Atoi(strings.TrimSpace(row[start])); err != nil {
			continue
		}
		expected := 1
		matched := 0
		for i := start; i < len(row); i++ {
			cs := strings.TrimSpace(row[i])
			if cs == "" {
				continue
			}
			n, err := strconv.Atoi(cs)
			if err != nil || n != expected {
				matched = 0
				break
			}
			expected++
			matched++
		}
		if matched >= 8 {
			return matched, start, true
		}
	}
	return 0, 0, false
}

func collectLabeledPlateCandidate(tail [][]string, startCol, colHdrCount int, titleHint string) (*matrixCandidate, int) {
	var collected [][]string
	maxCols := colHdrCount
	numericHits := 0
	consumed := 0

	for j := 0; j < len(tail) && j < 16; j++ {
		cur := tail[j]
		if len(cur) == 0 || isAllEmptyCells(cur) {
			break
		}
		rl, ok := parsePlateRowLetter(cur[0])
		if !ok || rl != j {
			break
		}
		consumed++
		var cells []string
		if startCol < len(cur) {
			cells = trimTrailingEmptySlice(cur[startCol:])
		}
		if len(cells) > maxCols {
			maxCols = len(cells)
		}
		for _, c := range cells {
			if _, err := parseFiniteFloat(c); err == nil {
				numericHits++
			}
		}
		rowOut := append([]string{fmt.Sprintf("%c", 'A'+rl)}, cells...)
		collected = append(collected, rowOut)
	}

	nRows := len(collected)
	if nRows != 8 && nRows != 16 {
		return nil, 0
	}
	if maxCols != 12 && maxCols != 24 {
		return nil, 0
	}
	// Normalize every row to exact 1 + maxCols width without modifying any cell text.
	for i := range collected {
		if len(collected[i]) < maxCols+1 {
			padded := make([]string, maxCols+1)
			copy(padded, collected[i])
			collected[i] = padded
		} else if len(collected[i]) > maxCols+1 {
			collected[i] = collected[i][:maxCols+1]
		}
	}
	headers := make([]string, maxCols+1)
	headers[0] = "Row"
	for c := 1; c <= maxCols; c++ {
		headers[c] = strconv.Itoa(c)
	}
	lowTitle := strings.ToLower(titleHint)
	return &matrixCandidate{
		headers:     headers,
		rows:        collected,
		titleHint:   titleHint,
		plateRows:   nRows,
		plateCols:   maxCols,
		numericHits: numericHits,
		isReadBlock: reBioTekReadTitle.MatchString(titleHint) || strings.Contains(lowTitle, "plate:"),
		isLayout:    strings.Contains(lowTitle, "layout"),
	}, consumed
}

func collectHeaderOnlyPlateCandidate(tail [][]string, startCol, nCols int, titleHint string) *matrixCandidate {
	var collected [][]string
	numericHits := 0
	expectedRows := 8
	if nCols == 24 {
		expectedRows = 16
	}
	for j := 0; j < len(tail) && len(collected) < expectedRows; j++ {
		row := tail[j]
		if len(row) == 0 || isAllEmptyCells(row) {
			break
		}
		if len(row) < startCol+nCols {
			return nil
		}
		rowCells := make([]string, nCols)
		rowNum := 0
		rowOK := true
		for c := 0; c < nCols; c++ {
			cs := strings.TrimSpace(row[startCol+c])
			rowCells[c] = cs
			if cs == "" {
				continue
			}
			if _, err := parseFiniteFloat(cs); err == nil {
				rowNum++
				numericHits++
			} else if _, abn := classifyAbnormalMatrixToken(cs); !abn {
				rowOK = false
				break
			}
		}
		if !rowOK || (rowNum == 0 && len(nonEmptySlice(rowCells)) > 0) {
			// Check whether it's all abnormal tokens (valid plate row) or non-data text.
			if !rowOK {
				return nil
			}
		}
		collected = append(collected, append([]string{fmt.Sprintf("%c", 'A'+len(collected))}, rowCells...))
	}
	if len(collected) != expectedRows || numericHits == 0 {
		return nil
	}
	headers := make([]string, nCols+1)
	headers[0] = "Row"
	for c := 1; c <= nCols; c++ {
		headers[c] = strconv.Itoa(c)
	}
	lowTitle := strings.ToLower(titleHint)
	return &matrixCandidate{
		headers:     headers,
		rows:        collected,
		titleHint:   titleHint,
		plateRows:   expectedRows,
		plateCols:   nCols,
		numericHits: numericHits,
		isReadBlock: reBioTekReadTitle.MatchString(titleHint) || strings.Contains(lowTitle, "plate:"),
		isLayout:    strings.Contains(lowTitle, "layout"),
	}
}

func scoreMatrixCandidate(c *matrixCandidate) int {
	s := c.numericHits * 10
	if c.isReadBlock {
		s += 500
	}
	if c.isLayout {
		s -= 1000
	}
	if c.plateRows == 16 && c.plateCols == 24 {
		s += 50
	}
	return s
}

func extractPlateReaderLongForm(base, brand string, brandConf float64, rows [][]string, hash string) (IngestDecision, bool) {
	headerIdx := -1
	for i, row := range rows {
		if i > 60 || len(row) < 2 {
			continue
		}
		colSet := map[string]bool{}
		for _, h := range row {
			colSet[normalizeHeaderToken(h)] = true
		}
		hasWell := colSet["well"] || colSet["well position"] || colSet["wells position"]
		hasSignal := colSet["absorbance"] || colSet["abs"] || colSet["od"] || colSet["od450"] ||
			colSet["od570"] || colSet["od600"] || colSet["fluorescence"] || colSet["luminescence"] ||
			colSet["rfu"] || colSet["rlu"] || colSet["mean"] || colSet["value"] || colSet["readout"]
		if hasWell && hasSignal {
			headerIdx = i
			break
		}
	}
	if headerIdx < 0 {
		return IngestDecision{}, false
	}
	headers := trimTrailingEmptySlice(rows[headerIdx])
	nCols := len(headers)
	wellIdx := -1
	for i, h := range headers {
		nh := normalizeHeaderToken(h)
		if nh == "well" || nh == "well position" || nh == "wells position" {
			wellIdx = i
			break
		}
	}
	var dataRows [][]string
	for _, r := range rows[headerIdx+1:] {
		if len(r) == 0 || isAllEmptyCells(r) {
			continue
		}
		if wellIdx >= 0 && wellIdx < len(r) {
			if _, _, ok := parseWellCoord(r[wellIdx]); !ok {
				continue
			}
		}
		norm := make([]string, nCols)
		for c := 0; c < nCols && c < len(r); c++ {
			norm[c] = strings.TrimSpace(r[c])
		}
		dataRows = append(dataRows, norm)
	}
	if len(dataRows) == 0 {
		return IngestDecision{}, false
	}
	return IngestDecision{
		Kind:            IngestPlateReader,
		InstrumentBrand: brand,
		Confidence:      brandConf,
		TableTitle:      brand + " · Well Readouts",
		Headers:         headers,
		Rows:            dataRows,
		RawSHA256:       hash,
		Notice:          fmt.Sprintf("识别为 %s 孔位长表读数（%d 行）", brand, len(dataRows)),
	}, true
}

// --- XLSX Unified Routing ---

func classifyTabularRows(base, lowerName string, rows [][]string, hash, sheetName string) IngestDecision {
	var textBuf strings.Builder
	maxPreview := min(len(rows), 80)
	for i := 0; i < maxPreview; i++ {
		textBuf.WriteString(strings.Join(rows[i], "\t"))
		textBuf.WriteByte('\n')
	}
	preview := textBuf.String()

	if dec, ok := classifyQPCRRows(base, lowerName, preview, rows, hash); ok {
		return dec
	}
	if dec, ok := classifyPlateReaderRows(base, lowerName, preview, rows, hash); ok {
		return dec
	}

	headers := trimTrailingEmptySlice(rows[0])
	nCols := len(headers)
	if nCols == 0 || len(rows) < 2 {
		return IngestDecision{
			Kind:       IngestAttachment,
			Confidence: 0.3,
			TableTitle: base,
			RawSHA256:  hash,
			Notice:     "表格行数不足，已作为附件安全保存",
		}
	}
	dataRows := make([][]string, 0, len(rows)-1)
	for _, r := range rows[1:] {
		if isAllEmptyCells(r) {
			continue
		}
		norm := make([]string, nCols)
		for c := 0; c < nCols && c < len(r); c++ {
			norm[c] = strings.TrimSpace(r[c])
		}
		dataRows = append(dataRows, norm)
	}
	title := base
	if sheetName != "" {
		title = base + " · " + sheetName
	}
	return IngestDecision{
		Kind:       IngestGenericTable,
		Confidence: 0.85,
		TableTitle: title,
		Headers:    headers,
		Rows:       dataRows,
		RawSHA256:  hash,
		Notice:     fmt.Sprintf("识别为通用数据表（%d 行 × %d 列）", len(dataRows), nCols),
	}
}

func classifyGenericDelimitedText(base, ext, text, hash string) (IngestDecision, bool) {
	isTableExt := ext == ".csv" || ext == ".tsv"
	if !isTableExt {
		return IngestDecision{}, false
	}
	tbl, err := ParseTabularData([]byte(text))
	if err != nil || tbl == nil || len(tbl.Rows) < 2 {
		return IngestDecision{}, false
	}
	headers := trimTrailingEmptySlice(tbl.Rows[0])
	if len(headers) < 2 {
		return IngestDecision{}, false
	}
	nCols := len(headers)
	dataRows := make([][]string, 0, len(tbl.Rows)-1)
	for _, r := range tbl.Rows[1:] {
		if isAllEmptyCells(r) {
			continue
		}
		norm := make([]string, nCols)
		for c := 0; c < nCols && c < len(r); c++ {
			norm[c] = strings.TrimSpace(r[c])
		}
		dataRows = append(dataRows, norm)
	}
	if len(dataRows) == 0 {
		return IngestDecision{}, false
	}
	return IngestDecision{
		Kind:       IngestGenericTable,
		Confidence: 0.82,
		TableTitle: base,
		Headers:    headers,
		Rows:       dataRows,
		RawSHA256:  hash,
		Notice:     fmt.Sprintf("识别为通用表格（%d 行 × %d 列）", len(dataRows), nCols),
	}, true
}

func detectInstrumentDelimiter(lines []string) rune {
	tabLines, semiLines, commaLines := 0, 0, 0
	for _, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		if strings.Contains(ln, "\t") {
			tabLines++
		}
		if strings.Contains(ln, ";") {
			semiLines++
		}
		if strings.Contains(ln, ",") {
			commaLines++
		}
	}
	if tabLines >= 3 && tabLines >= commaLines && tabLines >= semiLines {
		return '\t'
	}
	if commaLines >= 3 && commaLines >= semiLines {
		return ','
	}
	if semiLines >= 3 {
		return ';'
	}
	if tabLines > 0 {
		return '\t'
	}
	return ','
}

func normalizeHeaderToken(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.ReplaceAll(s, "-", " ")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func trimTrailingEmptySlice(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.TrimSpace(s)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

func nonEmptySlice(in []string) []string {
	var out []string
	for _, s := range in {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}
