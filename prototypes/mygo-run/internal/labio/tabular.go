// Package labio provides Pure-Go, stdlib-only scientific data import/export:
//   - CSV, TSV, and minimal XLSX plate-reader & tabular parsing (`ImportPlateMatrix`, `ParseTabularData`)
//   - Tidy long-format CSV export for GraphPad Prism, R, and Python (`ExportTidyCSV`)
//   - Standards-compliant OOXML `.docx` report generation (`ExportDocx`)
package labio

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// TabularData represents a normalized 2D table parsed from CSV, TSV, or XLSX.
type TabularData struct {
	Format string     `json:"format"` // csv | tsv | xlsx
	Sheet  string     `json:"sheet,omitempty"`
	Rows   [][]string `json:"rows"`
}

// TabularOptions configures how raw CSV/TSV/XLSX bytes are parsed.
type TabularOptions struct {
	Format    string // optional hint: "csv", "tsv", "xlsx"; auto-detected when empty
	Delimiter rune   // optional override for delimited text
	SheetName string // optional worksheet name for XLSX (defaults to first sheet)
}

// PlateWellReading holds one parsed well value from a 96-well or 384-well import.
type PlateWellReading struct {
	Coord         string              `json:"coord"`
	Row           int                 `json:"row"` // 0-based
	Col           int                 `json:"col"` // 0-based
	Value         *float64            `json:"value,omitempty"`
	Raw           string              `json:"raw"`
	ValueStatus   string              `json:"valueStatus,omitempty"`
	PlateID       string              `json:"plateId,omitempty"`
	SampleID      string              `json:"sampleId,omitempty"`
	Group         string              `json:"group,omitempty"`
	Role          string              `json:"role,omitempty"`
	Timepoint     string              `json:"timepoint,omitempty"`
	Replicate     int                 `json:"replicate,omitempty"`
	BioReplicate  int                 `json:"bioReplicate,omitempty"`
	TechReplicate int                 `json:"techReplicate,omitempty"`
	MetricValues  map[string]*float64 `json:"metricValues,omitempty"`
	MetricRaws    map[string]string   `json:"metricRaws,omitempty"`
}

// PlateImportOptions configures plate matrix import.
type PlateImportOptions struct {
	TabularOptions
	ExpectedFormat int // 0 (auto), 96, or 384
}

// PlateImportResult contains the structured plate grid and ordered well readings.
type PlateImportResult struct {
	Format        int                         `json:"format"` // 96 or 384
	Rows          int                         `json:"rows"`
	Cols          int                         `json:"cols"`
	Wells         map[string]PlateWellReading `json:"wells"`
	Ordered       []PlateWellReading          `json:"ordered"`
	Table         *TabularData                `json:"table,omitempty"`
	MetricColumns []string                    `json:"metricColumns,omitempty"`
	MetricUnits   map[string]string           `json:"metricUnits,omitempty"`
	FromLongTable bool                        `json:"fromLongTable,omitempty"`
	Instrument    string                      `json:"instrument,omitempty"`
}

// PlateImportPreview summarizes parsed plate readings before binding and commit.
type PlateImportPreview struct {
	Format        string            `json:"format"`
	Sheet         string            `json:"sheet,omitempty"`
	PlateFormat   int               `json:"plateFormat"`
	RowCount      int               `json:"rowCount"`
	WellCount     int               `json:"wellCount"`
	Wells         []string          `json:"wells"`
	Columns       []string          `json:"columns"`
	MetricColumns []string          `json:"metricColumns"`
	MetricUnits   map[string]string `json:"metricUnits,omitempty"`
	MissingCount  int               `json:"missingCount"`
	OverflowCount int               `json:"overflowCount"`
	ZeroCount     int               `json:"zeroCount"`
	HasGroup      bool              `json:"hasGroup"`
	HasRole       bool              `json:"hasRole"`
	HasTimepoint  bool              `json:"hasTimepoint"`
	HasReplicate  bool              `json:"hasReplicate"`
	HasSampleID   bool              `json:"hasSampleId"`
}

// TidyObservation is one normalized long-format data row for Prism / R / Python.
type TidyObservation struct {
	Experiment    string            `json:"experiment,omitempty"`
	TableID       string            `json:"tableId,omitempty"`
	PlateID       string            `json:"plateId,omitempty"`
	SampleID      string            `json:"sampleId,omitempty"`
	Well          string            `json:"well,omitempty"`
	Group         string            `json:"group"`
	Role          string            `json:"role,omitempty"`
	BioReplicate  int               `json:"bioReplicate,omitempty"`
	TechReplicate int               `json:"techReplicate,omitempty"`
	ReplicateKind string            `json:"replicateKind,omitempty"` // biological | technical | biological_and_technical | unclassified
	Replicate     int               `json:"replicate,omitempty"`
	Timepoint     string            `json:"timepoint,omitempty"`
	Metric        string            `json:"metric"`
	Value         float64           `json:"value"`
	ValueStatus   string            `json:"valueStatus,omitempty"` // ok | missing | zero | overflow
	Missing       bool              `json:"missing,omitempty"`
	RawValue      string            `json:"rawValue,omitempty"`
	Unit          string            `json:"unit,omitempty"`
	DataKind      string            `json:"dataKind,omitempty"` // raw | derived
	Excluded      bool              `json:"excluded,omitempty"`
	ExcludeReason string            `json:"excludeReason,omitempty"`
	Extra         map[string]string `json:"extra,omitempty"`
}

// TidyCSVOptions configures ExportTidyCSV formatting.
type TidyCSVOptions struct {
	IncludeUTF8BOM bool
	Precision      int // decimal places for float64 (<=0 uses shortest representation 'g')
}

var wellCoordRe = regexp.MustCompile(`^([A-Pa-p])0?([1-9]|1[0-9]|2[0-4])$`)

// ParseTabularData parses CSV, TSV, or XLSX bytes into normalized string rows.
func ParseTabularData(data []byte, opts ...TabularOptions) (*TabularData, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("labio: empty tabular input")
	}
	var opt TabularOptions
	if len(opts) > 0 {
		opt = opts[0]
	}

	fmtHint := strings.ToLower(strings.TrimSpace(opt.Format))
	if fmtHint == "xlsx" || (fmtHint == "" && len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 0x03 && data[3] == 0x04) {
		return parseXLSX(data, opt.SheetName)
	}

	cleaned := bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	text := strings.ReplaceAll(string(cleaned), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	delim := opt.Delimiter
	detectedFmt := "csv"
	if delim == 0 {
		if fmtHint == "tsv" {
			delim = '\t'
			detectedFmt = "tsv"
		} else {
			delim = detectDelimiter(text)
			if delim == '\t' {
				detectedFmt = "tsv"
			}
		}
	} else if delim == '\t' {
		detectedFmt = "tsv"
	}

	r := csv.NewReader(strings.NewReader(text))
	r.Comma = delim
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = false

	rawRows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("labio: parse %s: %w", detectedFmt, err)
	}
	rows := make([][]string, 0, len(rawRows))
	for _, row := range rawRows {
		if isAllEmptyCells(row) {
			continue
		}
		trimmed := make([]string, len(row))
		for i, c := range row {
			trimmed[i] = strings.TrimSpace(c)
		}
		rows = append(rows, trimmed)
	}
	if len(rows) == 0 {
		return nil, errors.New("labio: no non-empty rows found")
	}
	return &TabularData{
		Format: detectedFmt,
		Rows:   rows,
	}, nil
}

// DirtyMatrixCell represents a single cell parsed by ParsePlateReaderMatrixTolerant.
// For abnormal instrument tokens (OVRFLW, NaN, N/A, ERR, etc.), Value is always nil
// (never NaN/Inf floats) and Raw preserves the exact instrument token text.
type DirtyMatrixCell struct {
	Coord    string   `json:"coord"`
	Row      int      `json:"row"` // 0-based
	Col      int      `json:"col"` // 0-based
	Raw      string   `json:"raw"`
	Value    *float64 `json:"value,omitempty"`
	Abnormal bool     `json:"abnormal,omitempty"`
	Token    string   `json:"token,omitempty"`
}

// DirtyMatrixPreview summarizes a raw-data-only tolerant plate-reader matrix parse
// prior to user confirmation. No statistical fitting is performed.
type DirtyMatrixPreview struct {
	Rows            int               `json:"rows"`
	Cols            int               `json:"cols"`
	Cells           []DirtyMatrixCell `json:"cells"`
	ValidCount      int               `json:"validCount"`
	AbnormalCount   int               `json:"abnormalCount"`
	EmptyCount      int               `json:"emptyCount"`
	AbnormalTokens  []string          `json:"abnormalTokens,omitempty"`
	IsPartial       bool              `json:"isPartial"`
	NeedsConfirm    bool              `json:"needsConfirm"`
	SkippedMetadata int               `json:"skippedMetadata"`
	Delimiter       rune              `json:"-"`
}

// ParsePlateReaderMatrixTolerant parses a full (e.g. 8×12) or partial (e.g. 4×6)
// plate-reader matrix from pasted/exported TSV, CSV, or semicolon-delimited text.
// It strips blank/metadata lines cleanly, supports scientific notation (e.g. 1.23e-4),
// and flags instrument overflow/error tokens (OVRFLW, OVER, NaN, N/A, ERR, #VALUE!,
// ****) as raw text + abnormal wells without ever emitting NaN/Inf floats.
func ParsePlateReaderMatrixTolerant(raw []byte, maxRows, maxCols int) (*DirtyMatrixPreview, error) {
	if maxRows <= 0 {
		maxRows = 8
	}
	if maxCols <= 0 {
		maxCols = 12
	}
	cleaned := bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	text := strings.ReplaceAll(string(cleaned), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("labio: empty matrix input")
	}

	// Detect delimiter across comma, tab, and semicolon.
	delim := detectTolerantDelimiter(text)
	rawLines := strings.Split(text, "\n")

	type rawDataLine struct {
		rowIdx int // -1 if unlabeled
		cells  []string
	}
	var dataLines []rawDataLine
	skippedMeta := 0
	started := false

	for _, ln := range rawLines {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		fields := splitTolerantFields(ln, delim)
		// Trim trailing completely empty fields from trailing delimiters.
		for len(fields) > 0 && strings.TrimSpace(fields[len(fields)-1]) == "" {
			fields = fields[:len(fields)-1]
		}
		if len(fields) == 0 {
			continue
		}

		// Column header line (e.g. "1,2,3..." or "OD450,1,2,3...").
		if !started {
			if _, _, ok := detectColumnHeaderRow(fields); ok {
				skippedMeta++
				continue
			}
		}

		// Check optional leading row letter (A..P).
		rowLetterIdx := -1
		dataFields := fields
		if len(fields) >= 2 {
			if rl, ok := parsePlateRowLetter(fields[0]); ok && rl < maxRows {
				rowLetterIdx = rl
				dataFields = fields[1:]
			}
		}

		numHits, abnHits := 0, 0
		for _, cell := range dataFields {
			cs := strings.TrimSpace(cell)
			if cs == "" || cs == "-" || cs == "—" {
				continue
			}
			if _, ok := classifyAbnormalMatrixToken(cs); ok {
				abnHits++
				continue
			}
			if _, err := parseFiniteFloat(cs); err == nil {
				numHits++
			}
		}

		// Determine whether this line is a genuine plate data row or metadata/preamble/footer.
		isDataRow := false
		if rowLetterIdx >= 0 && (numHits+abnHits) >= 1 && (numHits+abnHits)*2 >= nonEmptyCount(dataFields) {
			isDataRow = true
		} else if len(fields) >= 2 && (numHits+abnHits) >= 2 && (numHits+abnHits)*2 >= nonEmptyCount(dataFields) {
			isDataRow = true
		} else if started && len(dataFields) >= 2 && (numHits+abnHits) >= 1 && rowLetterIdx >= 0 {
			isDataRow = true
		}

		if !isDataRow {
			if !started {
				skippedMeta++
				continue
			}
			// After matrix rows begin, skip trailing footer metadata lines cleanly.
			skippedMeta++
			continue
		}
		started = true
		dataLines = append(dataLines, rawDataLine{
			rowIdx: rowLetterIdx,
			cells:  dataFields,
		})
	}

	if len(dataLines) == 0 {
		return nil, errors.New("labio: no valid plate reader matrix rows found")
	}

	// Only trust leading row labels when ALL rows have valid non-decreasing row labels.
	useRowLabels := true
	for i, dl := range dataLines {
		if dl.rowIdx < 0 || (i > 0 && dl.rowIdx <= dataLines[i-1].rowIdx) {
			useRowLabels = false
			break
		}
	}

	prev := &DirtyMatrixPreview{
		SkippedMetadata: skippedMeta,
		Delimiter:       delim,
	}
	seenToken := map[string]bool{}
	maxRSeen, maxCSeen := -1, -1

	for i, dl := range dataLines {
		r := i
		if useRowLabels {
			r = dl.rowIdx
		}
		if r >= maxRows {
			break
		}
		if r > maxRSeen {
			maxRSeen = r
		}
		for c, rawCell := range dl.cells {
			if c >= maxCols {
				break
			}
			if c > maxCSeen {
				maxCSeen = c
			}
			cs := strings.TrimSpace(rawCell)
			if cs == "" || cs == "-" || cs == "—" {
				prev.EmptyCount++
				continue
			}
			coord := fmt.Sprintf("%c%d", 'A'+r, c+1)
			if tok, isAbn := classifyAbnormalMatrixToken(cs); isAbn {
				prev.Cells = append(prev.Cells, DirtyMatrixCell{
					Coord:    coord,
					Row:      r,
					Col:      c,
					Raw:      cs,
					Value:    nil,
					Abnormal: true,
					Token:    tok,
				})
				prev.AbnormalCount++
				if !seenToken[tok] {
					seenToken[tok] = true
					prev.AbnormalTokens = append(prev.AbnormalTokens, tok)
				}
				continue
			}
			val, err := parseFiniteFloat(cs)
			if err != nil {
				// Treat unexpected non-numeric token inside a data row as raw abnormal text.
				prev.Cells = append(prev.Cells, DirtyMatrixCell{
					Coord:    coord,
					Row:      r,
					Col:      c,
					Raw:      cs,
					Value:    nil,
					Abnormal: true,
					Token:    cs,
				})
				prev.AbnormalCount++
				if !seenToken[cs] {
					seenToken[cs] = true
					prev.AbnormalTokens = append(prev.AbnormalTokens, cs)
				}
				continue
			}
			vc := val
			prev.Cells = append(prev.Cells, DirtyMatrixCell{
				Coord:    coord,
				Row:      r,
				Col:      c,
				Raw:      cs,
				Value:    &vc,
				Abnormal: false,
			})
			prev.ValidCount++
		}
	}

	if maxRSeen >= 0 {
		prev.Rows = maxRSeen + 1
	}
	if maxCSeen >= 0 {
		prev.Cols = maxCSeen + 1
	}
	if prev.ValidCount == 0 && prev.AbnormalCount == 0 {
		return nil, errors.New("labio: no numeric or instrument readings found in matrix")
	}
	prev.IsPartial = prev.Rows < maxRows || prev.Cols < maxCols
	prev.NeedsConfirm = prev.IsPartial || prev.AbnormalCount > 0
	return prev, nil
}

func detectTolerantDelimiter(text string) rune {
	lines := strings.Split(text, "\n")
	tabLines, semiLines, commaLines := 0, 0, 0
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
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
	if tabLines > 0 && tabLines >= commaLines && tabLines >= semiLines {
		return '\t'
	}
	if semiLines > 0 && semiLines >= commaLines {
		return ';'
	}
	return ','
}

func splitTolerantFields(line string, delim rune) []string {
	r := csv.NewReader(strings.NewReader(line))
	r.Comma = delim
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	rec, err := r.Read()
	if err != nil {
		parts := strings.Split(line, string(delim))
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		return parts
	}
	for i := range rec {
		rec[i] = strings.TrimSpace(rec[i])
	}
	return rec
}

func nonEmptyCount(fields []string) int {
	n := 0
	for _, f := range fields {
		s := strings.TrimSpace(f)
		if s != "" && s != "-" && s != "—" {
			n++
		}
	}
	return n
}

func parseFiniteFloat(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("empty")
	}
	// Do not strip commas if this is clearly not a thousands-grouped number.
	clean := strings.ReplaceAll(s, ",", "")
	f, err := strconv.ParseFloat(clean, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, errors.New("non-finite")
	}
	return f, nil
}

func classifyAbnormalMatrixToken(s string) (string, bool) {
	t := strings.TrimSpace(s)
	if t == "" {
		return "", false
	}
	u := strings.ToUpper(t)
	switch u {
	case "OVRFLW", "OVER", "OVERFLOW", "SAT", "SATURATED", ">ULOQ", "ABOVE_ULOQ", "+INF", "-INF", "INF", "∞":
		return t, true
	case "NAN", "N/A", "NA", "NULL", "NONE", "ND", "NOT_DETECTED", "ERR", "ERROR",
		"#VALUE!", "#REF!", "#DIV/0!", "#NAME?", "#N/A", "#NUM!", "UNDETERMINED", "NO_AMPLIFICATION":
		return t, true
	}
	if len(u) >= 3 && strings.Trim(u, "*") == "" {
		return t, true
	}
	if strings.HasPrefix(u, "OVRFLW") || strings.HasPrefix(u, "OVERFLOW") ||
		strings.HasPrefix(u, ">ULOQ") || strings.HasPrefix(u, "<LOD") ||
		strings.HasPrefix(u, "ERR:") || (strings.HasPrefix(u, "#") && strings.HasSuffix(u, "!")) {
		return t, true
	}
	return "", false
}

// ParsePlateReaderMatrix8x12 parses an 8×12 (96-well) plate-reader export from
// pasted TSV/CSV text, CSV bytes, or XLSX bytes. It handles:
//   - optional instrument metadata preamble lines (SpectraMax / BioTek / Tecan)
//   - optional column header row (1..12, with or without leading corner label)
//   - optional row label column (A..H)
//   - bare 8×12 numeric grids without any headers
//
// Raw cell strings are preserved intact (including excluded/bubble or overflow
// markers) alongside parsed *float64 values, aligned to A1..H12.
func ParsePlateReaderMatrix8x12(data []byte, opts ...TabularOptions) (*PlateImportResult, error) {
	var opt TabularOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	tbl, err := ParseTabularData(data, opt)
	if err != nil {
		return nil, err
	}

	// 1. Labeled matrix (A..H row labels, optional 1..12 column header, optional reader preamble).
	if res, ok := tryParseLabeledMatrix(tbl, 96); ok && res.Rows == 8 && res.Cols == 12 && len(res.Wells) > 0 {
		return res, nil
	}

	// 2. Column-header-only matrix (1..12 header row followed by 8 unlabeled numeric rows).
	if res, ok := tryParseHeaderOnly8x12(tbl); ok {
		return res, nil
	}

	// 3. Bare unlabeled 8×12 numeric grid (possibly after metadata lines).
	for start := 0; start <= len(tbl.Rows)-8; start++ {
		slice := tbl.Rows[start : start+8]
		if looksLike8x12NumericBlock(slice) {
			res := newPlateResult(96, 8, 12, tbl)
			for r := 0; r < 8; r++ {
				for c := 0; c < 12; c++ {
					setPlateWell(res, r, c, slice[r][c], "", "", 0)
				}
			}
			for k := 0; k < start; k++ {
				pre := tbl.Rows[k]
				if len(pre) >= 2 {
					kLow := strings.ToLower(strings.TrimSpace(pre[0]))
					if kLow == "instrument" || kLow == "device" || kLow == "reader" || kLow == "仪器" {
						if v := strings.TrimSpace(pre[1]); v != "" {
							res.Instrument = v
						}
					}
				}
			}
			finalizePlateOrder(res)
			return res, nil
		}
	}

	return nil, errors.New("labio: expected an 8x12 plate reader matrix (with or without A-H / 1-12 headers)")
}

func tryParseHeaderOnly8x12(tbl *TabularData) (*PlateImportResult, bool) {
	for rIdx := 0; rIdx+8 < len(tbl.Rows); rIdx++ {
		if nCols, sCol, ok := detectColumnHeaderRow(tbl.Rows[rIdx]); ok && nCols == 12 {
			block := tbl.Rows[rIdx+1 : rIdx+9]
			res := newPlateResult(96, 8, 12, tbl)
			validRows := 0
			for r := 0; r < 8; r++ {
				row := block[r]
				if len(row) < sCol+12 {
					return nil, false
				}
				numericHits := 0
				for c := 0; c < 12; c++ {
					cell := strings.TrimSpace(row[sCol+c])
					if _, err := parseFloatCell(cell); err == nil || IsMissingValue(cell) || IsOverflowValue(cell) {
						numericHits++
					}
				}
				if numericHits < 8 {
					return nil, false
				}
				validRows++
				for c := 0; c < 12; c++ {
					setPlateWell(res, r, c, row[sCol+c], "", "", 0)
				}
			}
			if validRows == 8 {
				finalizePlateOrder(res)
				return res, true
			}
		}
	}
	return nil, false
}

func looksLike8x12NumericBlock(rows [][]string) bool {
	if len(rows) != 8 {
		return false
	}
	numericCells := 0
	for r := 0; r < 8; r++ {
		if len(rows[r]) != 12 {
			return false
		}
		for c := 0; c < 12; c++ {
			cell := strings.TrimSpace(rows[r][c])
			if _, err := parseFloatCell(cell); err == nil {
				numericCells++
			} else if !IsMissingValue(cell) && !IsOverflowValue(cell) {
				return false
			}
		}
	}
	return numericCells > 0
}

// DataTableRawRecord holds a single raw well/group reading exported directly to
// GraphPad Prism (.pzfx), Excel (.xlsx), or Tidy CSV (.csv) with zero in-app
// statistical fitting or destructive deletion of excluded readings.
type DataTableRawRecord struct {
	Well          string   `json:"well"`
	Row           string   `json:"row,omitempty"`
	Col           int      `json:"col,omitempty"`
	Group         string   `json:"group"`
	SampleID      string   `json:"sampleId,omitempty"`
	Role          string   `json:"role,omitempty"`
	Concentration string   `json:"concentration,omitempty"`
	Metric        string   `json:"metric"`
	Value         *float64 `json:"value,omitempty"`
	RawValue      string   `json:"rawValue"`
	Unit          string   `json:"unit,omitempty"`
	Excluded      bool     `json:"excluded,omitempty"`
	ExcludeReason string   `json:"excludeReason,omitempty"`
}

// ExportDataTableRawCSV exports clean raw readings with explicit `excluded` and
// `exclude_reason` columns so excluded readings remain preserved intact.
func ExportDataTableRawCSV(records []DataTableRawRecord, opts ...TidyCSVOptions) ([]byte, error) {
	obs := make([]TidyObservation, 0, len(records))
	for _, r := range records {
		raw := strings.TrimSpace(r.RawValue)
		var val float64
		missing := false
		status := "ok"
		if r.Value != nil {
			val = *r.Value
			if raw == "" {
				raw = strconv.FormatFloat(val, 'g', -1, 64)
			}
			if val == 0 {
				status = "zero"
			}
		} else if parsed, err := parseFloatCell(raw); err == nil {
			val = parsed
			if val == 0 {
				status = "zero"
			}
		} else if IsOverflowValue(raw) {
			missing = true
			status = "overflow"
		} else {
			missing = true
			status = "missing"
		}
		extra := map[string]string{}
		if strings.TrimSpace(r.Concentration) != "" {
			extra["concentration"] = strings.TrimSpace(r.Concentration)
		}
		if len(extra) == 0 {
			extra = nil
		}
		metric := strings.TrimSpace(r.Metric)
		if metric == "" {
			metric = "raw_value"
		}
		obs = append(obs, TidyObservation{
			SampleID:      strings.TrimSpace(r.SampleID),
			Well:          strings.ToUpper(strings.TrimSpace(r.Well)),
			Group:         strings.TrimSpace(r.Group),
			Role:          strings.TrimSpace(r.Role),
			Metric:        metric,
			Value:         val,
			ValueStatus:   status,
			Missing:       missing,
			RawValue:      raw,
			Unit:          strings.TrimSpace(r.Unit),
			DataKind:      "raw",
			Excluded:      r.Excluded,
			ExcludeReason: strings.TrimSpace(r.ExcludeReason),
			Extra:         extra,
		})
	}
	return ExportTidyCSV(obs, opts...)
}

// ExportDataTableRawXLSX exports raw readings as a two-sheet OOXML workbook:
// Sheet 1 ("Raw Readings") with explicit Excluded flag, and Sheet 2 ("Plate 8x12")
// preserving raw values (marked with " ⊘" when excluded). No statistical fitting is emitted.
func ExportDataTableRawXLSX(title string, records []DataTableRawRecord) ([]byte, error) {
	if len(records) == 0 {
		return nil, errors.New("labio: no raw records to export")
	}
	sheetTitle := strings.TrimSpace(title)
	if sheetTitle == "" {
		sheetTitle = "Raw Readings"
	}
	typedRows := make([][]XLSXCell, 0, len(records)+1)
	typedRows = append(typedRows, []XLSXCell{
		StringCell("Well", true),
		StringCell("Group", true),
		StringCell("Sample ID", true),
		StringCell("Role", true),
		StringCell("Concentration", true),
		StringCell("Metric", true),
		StringCell("Raw Value", true),
		StringCell("Unit", true),
		StringCell("Excluded", true),
		StringCell("Exclude Reason", true),
	})
	gridVals := map[string]string{}
	for _, r := range records {
		well := strings.ToUpper(strings.TrimSpace(r.Well))
		raw := strings.TrimSpace(r.RawValue)
		valCell := StringCell(raw)
		if r.Value != nil && !math.IsNaN(*r.Value) && !math.IsInf(*r.Value, 0) {
			valCell = NumberCell(*r.Value)
			if raw == "" {
				raw = strconv.FormatFloat(*r.Value, 'g', -1, 64)
			}
		} else if parsed, err := parseFloatCell(raw); err == nil {
			valCell = NumberCell(parsed)
		}
		exclFlag := r.Excluded
		typedRows = append(typedRows, []XLSXCell{
			StringCell(well),
			StringCell(strings.TrimSpace(r.Group)),
			StringCell(strings.TrimSpace(r.SampleID)),
			StringCell(strings.TrimSpace(r.Role)),
			StringCell(strings.TrimSpace(r.Concentration)),
			StringCell(strings.TrimSpace(r.Metric)),
			valCell,
			StringCell(strings.TrimSpace(r.Unit)),
			{Bool: &exclFlag, Kind: XLSXCellBool},
			StringCell(strings.TrimSpace(r.ExcludeReason)),
		})
		if well != "" {
			cellText := raw
			if r.Excluded && cellText != "" {
				cellText += " ⊘"
			} else if r.Excluded {
				cellText = "⊘"
			}
			gridVals[well] = cellText
		}
	}

	sheets := []XLSXSheet{
		{
			Name:      "Raw Readings",
			TypedRows: typedRows,
			FreezeTop: true,
		},
	}

	if len(gridVals) > 0 {
		matrixRows := make([][]string, 0, 8)
		for row := 0; row < 8; row++ {
			rowCells := make([]string, 13)
			rowCells[0] = string(rune('A' + row))
			for col := 0; col < 12; col++ {
				wID := fmt.Sprintf("%c%d", 'A'+row, col+1)
				rowCells[col+1] = gridVals[wID]
			}
			matrixRows = append(matrixRows, rowCells)
		}
		headers := []string{sheetTitle, "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"}
		sheets = append(sheets, XLSXSheet{
			Name:      "Plate 8x12",
			Headers:   headers,
			Rows:      matrixRows,
			FreezeTop: true,
		})
	}
	return ExportXLSX(sheets)
}

// ExportDataTablePrismPZFX exports raw readings grouped by human group name as a
// GraphPad Prism `.pzfx` XML document, preserving excluded wells via `<d Excluded="1">`.
// AsterLab performs zero in-app statistical fitting; Prism consumes these raw columns directly.
func ExportDataTablePrismPZFX(title string, records []DataTableRawRecord) ([]byte, error) {
	if len(records) == 0 {
		return nil, errors.New("labio: no raw records to export to pzfx")
	}
	tblTitle := strings.TrimSpace(title)
	if tblTitle == "" {
		tblTitle = "Raw Plate Readings"
	}
	var groupOrder []string
	groupData := map[string][]PZFXDatum{}
	for _, r := range records {
		raw := strings.TrimSpace(r.RawValue)
		if r.Value == nil && raw == "" {
			continue
		}
		grp := strings.TrimSpace(r.Group)
		if grp == "" {
			if strings.TrimSpace(r.SampleID) != "" {
				grp = strings.TrimSpace(r.SampleID)
			} else {
				grp = "Ungrouped"
			}
		}
		if _, seen := groupData[grp]; !seen {
			groupOrder = append(groupOrder, grp)
		}
		var valPtr *float64
		if r.Value != nil && !math.IsNaN(*r.Value) && !math.IsInf(*r.Value, 0) {
			vc := *r.Value
			valPtr = &vc
			if raw == "" {
				raw = strconv.FormatFloat(vc, 'g', -1, 64)
			}
		} else if parsed, err := parseFloatCell(raw); err == nil {
			vc := parsed
			valPtr = &vc
		}
		groupData[grp] = append(groupData[grp], PZFXDatum{
			Value:    valPtr,
			Raw:      raw,
			Excluded: r.Excluded,
		})
	}
	if len(groupOrder) == 0 {
		return nil, errors.New("labio: no non-empty raw readings to export to pzfx")
	}
	yCols := make([]PZFXColumn, 0, len(groupOrder))
	for _, grp := range groupOrder {
		yCols = append(yCols, PZFXColumn{
			Title:      grp,
			Width:      120,
			Decimals:   3,
			Subcolumns: [][]PZFXDatum{groupData[grp]},
		})
	}
	doc := PZFXDocument{
		PrismXMLVersion: "5.00",
		Infos: []PZFXInfo{
			{
				ID:    "Info0",
				Title: tblTitle,
				Notes: "Exported from AsterLab (raw data only; perform curve fitting/statistics in GraphPad Prism).",
			},
		},
		Tables: []PZFXTable{
			{
				ID:         "Table0",
				Title:      tblTitle,
				TableType:  PZFXTableOneWay,
				XFormat:    "none",
				YFormat:    "replicates",
				Replicates: 1,
				YColumns:   yCols,
			},
		},
	}
	return ExportPZFX(doc)
}

// ImportPlateMatrix parses a 96-well (8x12) or 384-well (16x24) plate-reader export
// from CSV, TSV, or XLSX — supporting labeled matrices (rows A..H/P, cols 1..12/24
// with optional instrument header rows), bare numeric grids, and long-table formats
// with a `Well` column.
func ImportPlateMatrix(data []byte, opts ...PlateImportOptions) (*PlateImportResult, error) {
	var opt PlateImportOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	tbl, err := ParseTabularData(data, opt.TabularOptions)
	if err != nil {
		return nil, err
	}

	// Strategy 1: Try labeled matrix detection (e.g. header row 1..12 + row labels A..H).
	if res, ok := tryParseLabeledMatrix(tbl, opt.ExpectedFormat); ok {
		return res, nil
	}

	// Strategy 2: Try long-table format with a "Well" column.
	if res, ok := tryParseLongWellTable(tbl, opt.ExpectedFormat); ok {
		return res, nil
	}

	// Strategy 3: Try bare unlabeled 8x12 or 16x24 numeric matrix.
	if res, ok := tryParseBareMatrix(tbl, opt.ExpectedFormat); ok {
		return res, nil
	}

	return nil, errors.New("labio: could not recognize 96-well or 384-well plate matrix or Well column")
}

// ExportTidyCSV writes normalized long-format observations as RFC-4180 CSV suitable
// for GraphPad Prism, R (tidyverse), and Python (pandas).
func ExportTidyCSV(rows []TidyObservation, opts ...TidyCSVOptions) ([]byte, error) {
	var opt TidyCSVOptions
	if len(opts) > 0 {
		opt = opts[0]
	}

	extraSet := map[string]struct{}{}
	for _, r := range rows {
		for k := range r.Extra {
			if strings.TrimSpace(k) != "" {
				extraSet[k] = struct{}{}
			}
		}
	}
	extraKeys := make([]string, 0, len(extraSet))
	for k := range extraSet {
		extraKeys = append(extraKeys, k)
	}
	sort.Strings(extraKeys)

	var buf bytes.Buffer
	if opt.IncludeUTF8BOM {
		buf.Write([]byte{0xef, 0xbb, 0xbf})
	}
	w := csv.NewWriter(&buf)

	header := []string{
		"experiment",
		"table_id",
		"plate_id",
		"sample_id",
		"well",
		"group",
		"role",
		"bio_replicate",
		"tech_replicate",
		"replicate_kind",
		"timepoint",
		"metric",
		"value",
		"value_status",
		"unit",
		"data_kind",
		"excluded",
		"exclude_reason",
	}
	header = append(header, extraKeys...)
	if err := w.Write(header); err != nil {
		return nil, err
	}

	for _, r := range rows {
		bioRepStr := ""
		if r.BioReplicate > 0 {
			bioRepStr = strconv.Itoa(r.BioReplicate)
		}
		techRep := r.TechReplicate
		if techRep == 0 {
			techRep = r.Replicate
		}
		techRepStr := ""
		if techRep > 0 {
			techRepStr = strconv.Itoa(techRep)
		}
		repKind := strings.TrimSpace(r.ReplicateKind)
		if repKind == "" {
			switch {
			case r.BioReplicate > 0 && techRep > 0:
				repKind = "biological_and_technical"
			case r.BioReplicate > 0:
				repKind = "biological"
			case techRep > 0:
				repKind = "technical"
			default:
				repKind = "unclassified"
			}
		}

		status := strings.ToLower(strings.TrimSpace(r.ValueStatus))
		if status == "" {
			switch {
			case r.Missing && IsOverflowValue(r.RawValue):
				status = "overflow"
			case r.Missing || math.IsNaN(r.Value):
				status = "missing"
			case math.IsInf(r.Value, 0):
				status = "overflow"
			case r.Value == 0:
				status = "zero"
			default:
				status = "ok"
			}
		}

		valStr := ""
		switch status {
		case "missing":
			if strings.TrimSpace(r.RawValue) != "" {
				valStr = r.RawValue
			} else {
				valStr = "NA"
			}
		case "overflow":
			if strings.TrimSpace(r.RawValue) != "" {
				valStr = r.RawValue
			} else {
				valStr = "OVRFLW"
			}
		default:
			if opt.Precision > 0 {
				valStr = strconv.FormatFloat(r.Value, 'f', opt.Precision, 64)
			} else {
				valStr = strconv.FormatFloat(r.Value, 'g', -1, 64)
			}
		}

		dataKind := strings.ToLower(strings.TrimSpace(r.DataKind))
		if dataKind == "" {
			dataKind = "raw"
		}
		exclStr := "false"
		if r.Excluded {
			exclStr = "true"
		}

		rec := make([]string, 0, len(header))
		rec = append(rec,
			r.Experiment,
			r.TableID,
			r.PlateID,
			r.SampleID,
			r.Well,
			r.Group,
			r.Role,
			bioRepStr,
			techRepStr,
			repKind,
			r.Timepoint,
			r.Metric,
			valStr,
			status,
			r.Unit,
			dataKind,
			exclStr,
			r.ExcludeReason,
		)
		for _, ek := range extraKeys {
			rec = append(rec, r.Extra[ek])
		}
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func tryParseLabeledMatrix(tbl *TabularData, expectedFmt int) (*PlateImportResult, bool) {
	for rIdx, row := range tbl.Rows {
		if len(row) == 0 {
			continue
		}
		first := strings.TrimSpace(row[0])
		rowLetter, ok := parsePlateRowLetter(first)
		if !ok {
			continue
		}
		// Check if previous row was a numeric column header (1..12 or 1..24) to determine startCol.
		startCol := 1
		maxCols := 12
		if rIdx > 0 {
			prev := tbl.Rows[rIdx-1]
			if detectedCols, sCol, hasHdr := detectColumnHeaderRow(prev); hasHdr {
				startCol = sCol
				maxCols = detectedCols
			}
		}
		// Collect consecutive row-letter rows (A..H or A..P).
		var matrixRows []struct {
			rowIdx int
			cells  []string
		}
		for j := rIdx; j < len(tbl.Rows); j++ {
			cur := tbl.Rows[j]
			if len(cur) == 0 {
				break
			}
			rl, ok := parsePlateRowLetter(cur[0])
			if !ok {
				break
			}
			if len(cur)-startCol > maxCols {
				maxCols = len(cur) - startCol
			}
			var vals []string
			if startCol < len(cur) {
				vals = cur[startCol:]
			}
			matrixRows = append(matrixRows, struct {
				rowIdx int
				cells  []string
			}{rowIdx: rl, cells: vals})
		}
		if len(matrixRows) < 2 {
			continue
		}
		// Check if this is at least a plate-like slice starting at row A (0).
		if rowLetter != 0 && len(matrixRows) < 4 {
			continue
		}
		format, rowsN, colsN := inferPlateDimensions(expectedFmt, maxRowIndex(matrixRows)+1, maxCols)
		res := newPlateResult(format, rowsN, colsN, tbl)
		for k := 0; k < rIdx; k++ {
			pre := tbl.Rows[k]
			if len(pre) >= 2 {
				kLow := strings.ToLower(strings.TrimSpace(pre[0]))
				if kLow == "instrument" || kLow == "device" || kLow == "reader" || kLow == "仪器" {
					if v := strings.TrimSpace(pre[1]); v != "" {
						res.Instrument = v
					}
				}
			}
		}
		for _, mr := range matrixRows {
			if mr.rowIdx >= rowsN {
				continue
			}
			for c := 0; c < len(mr.cells) && c < colsN; c++ {
				setPlateWell(res, mr.rowIdx, c, mr.cells[c], "", "", 0)
			}
		}
		finalizePlateOrder(res)
		return res, true
	}
	return nil, false
}

// ParseMetricHeaderUnit extracts a metric label and optional embedded unit from headers
// like "OD450 [AU]", "Protein [mg/mL]", "LDH [U/mL]", or "OD450 (AU)".
func ParseMetricHeaderUnit(header string) (label string, unit string) {
	h := strings.TrimSpace(header)
	if h == "" {
		return "", ""
	}
	if strings.HasSuffix(h, "]") {
		if idx := strings.LastIndex(h, "["); idx > 0 {
			lbl := strings.TrimSpace(h[:idx])
			u := strings.TrimSpace(h[idx+1 : len(h)-1])
			if lbl != "" && u != "" {
				return lbl, u
			}
		}
	}
	if strings.HasSuffix(h, ")") {
		if idx := strings.LastIndex(h, "("); idx > 0 {
			lbl := strings.TrimSpace(h[:idx])
			u := strings.TrimSpace(h[idx+1 : len(h)-1])
			if lbl != "" && u != "" {
				return lbl, u
			}
		}
	}
	return h, ""
}

func isKnownLongMetaHeader(lh string) bool {
	switch lh {
	case "well", "coord", "coordinate", "position", "孔位",
		"plate_id", "plate id", "plateid", "plate", "孔板", "孔板id",
		"sample_id", "sample id", "sampleid", "样本", "样本id", "sample",
		"group", "condition", "分组",
		"timepoint", "time", "时间点",
		"replicate", "rep", "复孔",
		"bio_replicate", "biological_replicate", "bioreplicate", "bio_rep", "生物学重复",
		"tech_replicate", "technical_replicate", "techreplicate", "tech_rep", "技术重复",
		"role", "角色", "unit", "单位", "note", "备注", "excluded", "exclude_reason":
		return true
	}
	return false
}

func isKnownMetricHeader(lh string) bool {
	switch lh {
	case "value", "od", "od450", "od600", "od570", "ct", "cq", "readout",
		"intensity", "signal", "fluorescence", "luminescence", "absorbance", "abs",
		"读数", "数值", "吸光度", "荧光":
		return true
	}
	return false
}

func tryParseLongWellTable(tbl *TabularData, expectedFmt int) (*PlateImportResult, bool) {
	if len(tbl.Rows) < 2 {
		return nil, false
	}
	hdr := tbl.Rows[0]
	wellCol, plateCol, sampleCol, grpCol, roleCol, tpCol, repCol, bioRepCol, techRepCol, statusCol := -1, -1, -1, -1, -1, -1, -1, -1, -1, -1
	for i, h := range hdr {
		lh := strings.ToLower(strings.TrimSpace(h))
		switch lh {
		case "well", "coord", "coordinate", "position", "孔位":
			if wellCol == -1 {
				wellCol = i
			}
		case "plate_id", "plate id", "plateid", "plate", "孔板", "孔板id":
			if plateCol == -1 {
				plateCol = i
			}
		case "sample_id", "sample id", "sampleid", "样本", "样本id":
			if sampleCol == -1 {
				sampleCol = i
			}
		case "sample":
			if sampleCol == -1 {
				sampleCol = i
			}
		case "group", "condition", "分组":
			if grpCol == -1 {
				grpCol = i
			}
		case "role", "角色":
			if roleCol == -1 {
				roleCol = i
			}
		case "timepoint", "time", "时间点":
			if tpCol == -1 {
				tpCol = i
			}
		case "replicate", "rep", "复孔":
			if repCol == -1 {
				repCol = i
			}
		case "bio_replicate", "biological_replicate", "bioreplicate", "bio_rep", "生物学重复":
			if bioRepCol == -1 {
				bioRepCol = i
			}
		case "tech_replicate", "technical_replicate", "techreplicate", "tech_rep", "技术重复":
			if techRepCol == -1 {
				techRepCol = i
			}
		case "status", "value_status", "valuestatus", "qc_status", "状态":
			if statusCol == -1 {
				statusCol = i
			}
		}
	}
	if wellCol < 0 {
		return nil, false
	}
	// Preserve legacy behavior if table only had a `sample` column and no `group` column.
	if grpCol < 0 && sampleCol >= 0 && strings.EqualFold(strings.TrimSpace(hdr[sampleCol]), "sample") {
		grpCol = sampleCol
		sampleCol = -1
	}

	var metricCols []int
	for c, h := range hdr {
		if c == wellCol || c == plateCol || c == sampleCol || c == grpCol || c == roleCol || c == tpCol || c == repCol || c == bioRepCol || c == techRepCol || c == statusCol {
			continue
		}
		lh := strings.ToLower(strings.TrimSpace(h))
		if isKnownLongMetaHeader(lh) {
			continue
		}
		if isKnownMetricHeader(lh) {
			metricCols = append(metricCols, c)
			continue
		}
		hasNumericOrStatus := false
		for _, row := range tbl.Rows[1:] {
			if c >= len(row) {
				continue
			}
			cell := strings.TrimSpace(row[c])
			if cell == "" {
				continue
			}
			if _, err := parseFloatCell(cell); err == nil || IsOverflowValue(cell) {
				hasNumericOrStatus = true
				break
			}
		}
		if hasNumericOrStatus {
			metricCols = append(metricCols, c)
		}
	}
	if len(metricCols) == 0 {
		return nil, false
	}
	valCol := metricCols[0]

	var readings []PlateWellReading
	maxR, maxC := 0, 0
	for _, row := range tbl.Rows[1:] {
		if wellCol >= len(row) {
			continue
		}
		r, c, ok := parseWellCoord(row[wellCol])
		if !ok {
			continue
		}
		if r > maxR {
			maxR = r
		}
		if c > maxC {
			maxC = c
		}
		coord := fmt.Sprintf("%c%d", 'A'+r, c+1)
		rawVal := ""
		if valCol < len(row) {
			rawVal = strings.TrimSpace(row[valCol])
		}
		var pid, sid, grp, role, tp, vstatus string
		var rep, bioRep, techRep int
		if plateCol >= 0 && plateCol < len(row) {
			pid = strings.TrimSpace(row[plateCol])
		}
		if statusCol >= 0 && statusCol < len(row) {
			vstatus = strings.ToLower(strings.TrimSpace(row[statusCol]))
		}
		if sampleCol >= 0 && sampleCol < len(row) {
			sid = strings.TrimSpace(row[sampleCol])
		}
		if grpCol >= 0 && grpCol < len(row) {
			grp = strings.TrimSpace(row[grpCol])
		}
		if roleCol >= 0 && roleCol < len(row) {
			role = strings.TrimSpace(row[roleCol])
		}
		if tpCol >= 0 && tpCol < len(row) {
			tp = strings.TrimSpace(row[tpCol])
		}
		if repCol >= 0 && repCol < len(row) {
			rep, _ = strconv.Atoi(strings.TrimSpace(row[repCol]))
		}
		if bioRepCol >= 0 && bioRepCol < len(row) {
			bioRep, _ = strconv.Atoi(strings.TrimSpace(row[bioRepCol]))
		}
		if techRepCol >= 0 && techRepCol < len(row) {
			techRep, _ = strconv.Atoi(strings.TrimSpace(row[techRepCol]))
		}
		rd := PlateWellReading{
			Coord:         coord,
			Row:           r,
			Col:           c,
			Raw:           rawVal,
			ValueStatus:   vstatus,
			PlateID:       pid,
			SampleID:      sid,
			Group:         grp,
			Role:          role,
			Timepoint:     tp,
			Replicate:     rep,
			BioReplicate:  bioRep,
			TechReplicate: techRep,
		}
		if v, err := parseFloatCell(rawVal); err == nil {
			vc := v
			rd.Value = &vc
		}
		if len(metricCols) > 0 {
			rd.MetricValues = make(map[string]*float64, len(metricCols))
			rd.MetricRaws = make(map[string]string, len(metricCols))
			for _, mc := range metricCols {
				colName := strings.TrimSpace(hdr[mc])
				if colName == "" {
					colName = fmt.Sprintf("col_%d", mc+1)
				}
				mRaw := ""
				if mc < len(row) {
					mRaw = strings.TrimSpace(row[mc])
				}
				rd.MetricRaws[colName] = mRaw
				if mv, err := parseFloatCell(mRaw); err == nil {
					mvc := mv
					rd.MetricValues[colName] = &mvc
				}
			}
		}
		readings = append(readings, rd)
	}
	if len(readings) == 0 {
		return nil, false
	}
	format, rowsN, colsN := inferPlateDimensions(expectedFmt, maxR+1, maxC+1)
	res := newPlateResult(format, rowsN, colsN, tbl)
	res.FromLongTable = true
	res.MetricUnits = make(map[string]string, len(metricCols))
	for _, mc := range metricCols {
		colName := strings.TrimSpace(hdr[mc])
		if colName == "" {
			colName = fmt.Sprintf("col_%d", mc+1)
		}
		res.MetricColumns = append(res.MetricColumns, colName)
		if _, u := ParseMetricHeaderUnit(colName); u != "" {
			res.MetricUnits[colName] = u
		}
	}
	for _, rd := range readings {
		if rd.Row < rowsN && rd.Col < colsN {
			if _, exists := res.Wells[rd.Coord]; !exists {
				res.Wells[rd.Coord] = rd
			}
			res.Ordered = append(res.Ordered, rd)
		}
	}
	if len(res.Ordered) == len(res.Wells) {
		finalizePlateOrder(res)
	}
	return res, true
}

func tryParseBareMatrix(tbl *TabularData, expectedFmt int) (*PlateImportResult, bool) {
	rowsN := len(tbl.Rows)
	colsN := 0
	for _, r := range tbl.Rows {
		if len(r) > colsN {
			colsN = len(r)
		}
	}
	is96 := rowsN == 8 && colsN == 12
	is384 := rowsN == 16 && colsN == 24
	if !is96 && !is384 {
		return nil, false
	}
	format := 96
	if is384 || expectedFmt == 384 {
		format = 384
	}
	res := newPlateResult(format, rowsN, colsN, tbl)
	for r := 0; r < rowsN; r++ {
		for c := 0; c < len(tbl.Rows[r]) && c < colsN; c++ {
			setPlateWell(res, r, c, tbl.Rows[r][c], "", "", 0)
		}
	}
	finalizePlateOrder(res)
	return res, true
}

func newPlateResult(format, rowsN, colsN int, tbl *TabularData) *PlateImportResult {
	return &PlateImportResult{
		Format: format,
		Rows:   rowsN,
		Cols:   colsN,
		Wells:  make(map[string]PlateWellReading, rowsN*colsN),
		Table:  tbl,
	}
}

func setPlateWell(res *PlateImportResult, r, c int, raw, grp, tp string, rep int) {
	coord := fmt.Sprintf("%c%d", 'A'+r, c+1)
	reading := PlateWellReading{
		Coord:     coord,
		Row:       r,
		Col:       c,
		Raw:       strings.TrimSpace(raw),
		Group:     strings.TrimSpace(grp),
		Timepoint: strings.TrimSpace(tp),
		Replicate: rep,
	}
	if v, err := parseFloatCell(raw); err == nil {
		reading.Value = &v
	}
	res.Wells[coord] = reading
}

func finalizePlateOrder(res *PlateImportResult) {
	res.Ordered = make([]PlateWellReading, 0, len(res.Wells))
	for r := 0; r < res.Rows; r++ {
		for c := 0; c < res.Cols; c++ {
			coord := fmt.Sprintf("%c%d", 'A'+r, c+1)
			if w, ok := res.Wells[coord]; ok {
				res.Ordered = append(res.Ordered, w)
			}
		}
	}
}

func parsePlateRowLetter(s string) (int, bool) {
	s = strings.TrimSpace(strings.ToUpper(s))
	if len(s) != 1 || s[0] < 'A' || s[0] > 'P' {
		return 0, false
	}
	return int(s[0] - 'A'), true
}

func parseWellCoord(raw string) (int, int, bool) {
	m := wellCoordRe.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) != 3 {
		return 0, 0, false
	}
	row := int(strings.ToUpper(m[1])[0] - 'A')
	col, err := strconv.Atoi(m[2])
	if err != nil || col < 1 || col > 24 {
		return 0, 0, false
	}
	return row, col - 1, true
}

func detectColumnHeaderRow(row []string) (colCount int, startCol int, ok bool) {
	if len(row) < 3 {
		return 0, 0, false
	}
	start := 0
	if _, err := strconv.Atoi(strings.TrimSpace(row[0])); err != nil {
		start = 1
	}
	expected := 1
	matched := 0
	for i := start; i < len(row); i++ {
		s := strings.TrimSpace(row[i])
		if s == "" {
			continue
		}
		n, err := strconv.Atoi(s)
		if err != nil || n != expected {
			return 0, 0, false
		}
		expected++
		matched++
	}
	if matched < 2 {
		return 0, 0, false
	}
	return matched, start, true
}

func inferPlateDimensions(expectedFmt, seenRows, seenCols int) (format, rowsN, colsN int) {
	if expectedFmt == 384 || seenRows > 8 || seenCols > 12 {
		return 384, 16, 24
	}
	return 96, 8, 12
}

func maxRowIndex(rows []struct {
	rowIdx int
	cells  []string
}) int {
	maxR := 0
	for _, r := range rows {
		if r.rowIdx > maxR {
			maxR = r.rowIdx
		}
	}
	return maxR
}

// IsOverflowValue reports whether raw represents an instrument overflow/saturation marker.
func IsOverflowValue(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "ovrflw", "overflow", ">uloq", "above_uloq", "sat", "saturated", "+inf", "inf", "∞":
		return true
	}
	return strings.HasPrefix(s, ">uloq") || strings.Contains(s, "ovrflw") || strings.Contains(s, "overflow")
}

// IsMissingValue reports whether raw represents a missing/below-LOD/undetected marker.
func IsMissingValue(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "na", "n/a", "nan", "null", "none", "-", "—", "nd", "not_detected", "未检出", "<lod", "below_lod", "no_amplification", "undetermined", "未扩增":
		return true
	}
	return strings.HasPrefix(s, "<lod")
}

// ClassifyValueStatus distinguishes ok, zero, overflow, above_uloq, below_lod, no_amplification, not_detected, and missing states.
func ClassifyValueStatus(raw string, val *float64) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if val != nil {
		if math.IsInf(*val, 0) {
			return "overflow"
		}
		if math.IsNaN(*val) {
			return "missing"
		}
		if s == ">uloq" || s == "above_uloq" || strings.HasPrefix(s, ">uloq") {
			return "above_uloq"
		}
		if *val == 0 {
			return "zero"
		}
		return "ok"
	}
	switch {
	case s == "<lod" || s == "below_lod" || strings.HasPrefix(s, "<lod"):
		return "below_lod"
	case s == "no_amplification" || s == "undetermined" || s == "未扩增":
		return "no_amplification"
	case s == ">uloq" || s == "above_uloq" || strings.HasPrefix(s, ">uloq"):
		return "above_uloq"
	case s == "not_detected" || s == "nd" || s == "未检出":
		return "not_detected"
	case IsOverflowValue(raw):
		return "overflow"
	default:
		return "missing"
	}
}

// SummarizePlateImport computes a preview summary for the 7-step import dialog.
func SummarizePlateImport(res *PlateImportResult) PlateImportPreview {
	if res == nil {
		return PlateImportPreview{}
	}
	p := PlateImportPreview{
		PlateFormat:   res.Format,
		MetricColumns: append([]string(nil), res.MetricColumns...),
	}
	if len(res.MetricUnits) > 0 {
		p.MetricUnits = make(map[string]string, len(res.MetricUnits))
		for k, v := range res.MetricUnits {
			p.MetricUnits[k] = v
		}
	}
	if res.Table != nil {
		p.Format = res.Table.Format
		p.Sheet = res.Table.Sheet
	}
	seenWells := map[string]bool{}
	for _, w := range res.Ordered {
		hasAny := w.Value != nil || w.Raw != ""
		if !hasAny && len(w.MetricRaws) > 0 {
			for _, mr := range w.MetricRaws {
				if strings.TrimSpace(mr) != "" {
					hasAny = true
					break
				}
			}
		}
		if !hasAny && !res.FromLongTable {
			continue
		}
		p.RowCount++
		if !seenWells[w.Coord] {
			seenWells[w.Coord] = true
			p.Wells = append(p.Wells, w.Coord)
		}
		if w.Group != "" {
			p.HasGroup = true
		}
		if w.Role != "" {
			p.HasRole = true
		}
		if w.Timepoint != "" {
			p.HasTimepoint = true
		}
		if w.Replicate > 0 || w.TechReplicate > 0 || w.BioReplicate > 0 {
			p.HasReplicate = true
		}
		if w.SampleID != "" {
			p.HasSampleID = true
		}
		if len(res.MetricColumns) > 0 && len(w.MetricRaws) > 0 {
			for _, mc := range res.MetricColumns {
				st := ClassifyValueStatus(w.MetricRaws[mc], w.MetricValues[mc])
				if ws := strings.ToLower(strings.TrimSpace(w.ValueStatus)); ws != "" && ws != "ok" {
					st = ws
				}
				switch st {
				case "overflow", "above_uloq":
					p.OverflowCount++
				case "missing", "below_lod", "no_amplification", "not_detected":
					p.MissingCount++
				case "zero":
					p.ZeroCount++
				}
			}
		} else {
			st := ClassifyValueStatus(w.Raw, w.Value)
			if ws := strings.ToLower(strings.TrimSpace(w.ValueStatus)); ws != "" && ws != "ok" {
				st = ws
			}
			switch st {
			case "overflow", "above_uloq":
				p.OverflowCount++
			case "missing", "below_lod", "no_amplification", "not_detected":
				p.MissingCount++
			case "zero":
				p.ZeroCount++
			}
		}
	}
	p.WellCount = len(p.Wells)
	p.Columns = append(p.Columns, "well")
	if p.HasSampleID {
		p.Columns = append(p.Columns, "sample_id")
	}
	if p.HasGroup {
		p.Columns = append(p.Columns, "group")
	}
	if p.HasRole {
		p.Columns = append(p.Columns, "role")
	}
	if p.HasTimepoint {
		p.Columns = append(p.Columns, "timepoint")
	}
	if p.HasReplicate {
		p.Columns = append(p.Columns, "replicate")
	}
	if len(p.MetricColumns) > 0 {
		p.Columns = append(p.Columns, p.MetricColumns...)
	} else {
		p.Columns = append(p.Columns, "value")
	}
	return p
}

func parseFloatCell(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if IsMissingValue(s) || IsOverflowValue(s) {
		return 0, errors.New("non-numeric cell")
	}
	s = strings.ReplaceAll(s, ",", "")
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, errors.New("non-numeric cell")
	}
	return f, nil
}

func detectDelimiter(text string) rune {
	lines := strings.Split(text, "\n")
	tabHits, commaHits, semiHits := 0, 0, 0
	checked := 0
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		tabHits += strings.Count(ln, "\t")
		commaHits += strings.Count(ln, ",")
		semiHits += strings.Count(ln, ";")
		checked++
		if checked >= 5 {
			break
		}
	}
	if tabHits > 0 && tabHits >= commaHits && tabHits >= semiHits {
		return '\t'
	}
	if semiHits > commaHits && commaHits == 0 {
		return ';'
	}
	return ','
}

func isAllEmptyCells(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// --- Minimal Pure-Go XLSX Reader (stdlib archive/zip + encoding/xml) ---

type xlsxSST struct {
	Items []xlsxSI `xml:"si"`
}

type xlsxSI struct {
	Text string      `xml:"t"`
	Runs []xlsxRun   `xml:"r"`
}

type xlsxRun struct {
	Text string `xml:"t"`
}

type xlsxWorkbook struct {
	Sheets []xlsxSheetRef `xml:"sheets>sheet"`
}

type xlsxSheetRef struct {
	Name    string `xml:"name,attr"`
	SheetID string `xml:"sheetId,attr"`
	RelID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
}

type xlsxRels struct {
	Rels []xlsxRel `xml:"Relationship"`
}

type xlsxRel struct {
	ID     string `xml:"Id,attr"`
	Target string `xml:"Target,attr"`
}

type xlsxWorksheet struct {
	Rows []xlsxRow `xml:"sheetData>row"`
}

type xlsxRow struct {
	RowNum int        `xml:"r,attr"`
	Cells  []xlsxCell `xml:"c"`
}

type xlsxCell struct {
	Ref    string      `xml:"r,attr"`
	Type   string      `xml:"t,attr"`
	Value  string      `xml:"v"`
	Inline *xlsxInline `xml:"is"`
}

type xlsxInline struct {
	Text string    `xml:"t"`
	Runs []xlsxRun `xml:"r"`
}

func parseXLSX(data []byte, wantSheet string) (*TabularData, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("labio: open xlsx zip: %w", err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[strings.TrimPrefix(filepath.ToSlash(f.Name), "/")] = f
	}

	var shared []string
	if f, ok := files["xl/sharedStrings.xml"]; ok {
		raw, rErr := readZipBytes(f)
		if rErr != nil {
			return nil, rErr
		}
		var sst xlsxSST
		if uErr := xml.Unmarshal(raw, &sst); uErr != nil {
			return nil, fmt.Errorf("labio: parse sharedStrings.xml: %w", uErr)
		}
		shared = make([]string, len(sst.Items))
		for i, si := range sst.Items {
			if len(si.Runs) > 0 {
				var b strings.Builder
				for _, run := range si.Runs {
					b.WriteString(run.Text)
				}
				shared[i] = b.String()
			} else {
				shared[i] = si.Text
			}
		}
	}

	sheetPath, sheetName := resolveXLSXSheet(files, wantSheet)
	sf, ok := files[sheetPath]
	if !ok {
		return nil, fmt.Errorf("labio: worksheet %q not found in xlsx", sheetPath)
	}
	rawSheet, err := readZipBytes(sf)
	if err != nil {
		return nil, err
	}
	var ws xlsxWorksheet
	if err := xml.Unmarshal(rawSheet, &ws); err != nil {
		return nil, fmt.Errorf("labio: parse %s: %w", sheetPath, err)
	}

	maxRow, maxCol := 0, 0
	type cellPos struct {
		r, c int
		val  string
	}
	var cells []cellPos
	for rowOrder, row := range ws.Rows {
		rIdx := rowOrder
		if row.RowNum > 0 {
			rIdx = row.RowNum - 1
		}
		if rIdx > maxRow {
			maxRow = rIdx
		}
		for colOrder, c := range row.Cells {
			cIdx := colOrder
			if parsedR, parsedC, ok := parseExcelCellRef(c.Ref); ok {
				rIdx = parsedR
				cIdx = parsedC
				if rIdx > maxRow {
					maxRow = rIdx
				}
			}
			if cIdx > maxCol {
				maxCol = cIdx
			}
			val := resolveXLSXCellValue(c, shared)
			cells = append(cells, cellPos{r: rIdx, c: cIdx, val: val})
		}
	}
	if len(cells) == 0 {
		return nil, errors.New("labio: xlsx worksheet has no cells")
	}

	grid := make([][]string, maxRow+1)
	for i := range grid {
		grid[i] = make([]string, maxCol+1)
	}
	for _, cp := range cells {
		grid[cp.r][cp.c] = strings.TrimSpace(cp.val)
	}

	nonEmpty := make([][]string, 0, len(grid))
	for _, row := range grid {
		if !isAllEmptyCells(row) {
			nonEmpty = append(nonEmpty, row)
		}
	}
	if len(nonEmpty) == 0 {
		return nil, errors.New("labio: xlsx worksheet contains only empty cells")
	}
	return &TabularData{
		Format: "xlsx",
		Sheet:  sheetName,
		Rows:   nonEmpty,
	}, nil
}

func resolveXLSXSheet(files map[string]*zip.File, wantSheet string) (string, string) {
	defaultPath := "xl/worksheets/sheet1.xml"
	wbFile, ok := files["xl/workbook.xml"]
	if !ok {
		return defaultPath, ""
	}
	wbRaw, err := readZipBytes(wbFile)
	if err != nil {
		return defaultPath, ""
	}
	var wb xlsxWorkbook
	if xml.Unmarshal(wbRaw, &wb) != nil || len(wb.Sheets) == 0 {
		return defaultPath, ""
	}

	relsMap := map[string]string{}
	if rf, rOk := files["xl/_rels/workbook.xml.rels"]; rOk {
		if rRaw, rErr := readZipBytes(rf); rErr == nil {
			var rels xlsxRels
			if xml.Unmarshal(rRaw, &rels) == nil {
				for _, rel := range rels.Rels {
					target := strings.TrimPrefix(filepath.ToSlash(rel.Target), "/")
					if !strings.HasPrefix(target, "xl/") {
						target = "xl/" + target
					}
					relsMap[rel.ID] = target
				}
			}
		}
	}

	chosen := wb.Sheets[0]
	if strings.TrimSpace(wantSheet) != "" {
		for _, s := range wb.Sheets {
			if strings.EqualFold(s.Name, strings.TrimSpace(wantSheet)) {
				chosen = s
				break
			}
		}
	}
	if target, ok := relsMap[chosen.RelID]; ok {
		return target, chosen.Name
	}
	return defaultPath, chosen.Name
}

func resolveXLSXCellValue(c xlsxCell, shared []string) string {
	switch c.Type {
	case "s":
		idx, err := strconv.Atoi(strings.TrimSpace(c.Value))
		if err == nil && idx >= 0 && idx < len(shared) {
			return shared[idx]
		}
		return c.Value
	case "inlineStr":
		if c.Inline != nil {
			if len(c.Inline.Runs) > 0 {
				var b strings.Builder
				for _, r := range c.Inline.Runs {
					b.WriteString(r.Text)
				}
				return b.String()
			}
			return c.Inline.Text
		}
	case "b":
		if strings.TrimSpace(c.Value) == "1" {
			return "TRUE"
		}
		return "FALSE"
	}
	return c.Value
}

func parseExcelCellRef(ref string) (row, col int, ok bool) {
	ref = strings.TrimSpace(strings.ToUpper(ref))
	if ref == "" {
		return 0, 0, false
	}
	split := 0
	for split < len(ref) && ref[split] >= 'A' && ref[split] <= 'Z' {
		split++
	}
	if split == 0 || split == len(ref) {
		return 0, 0, false
	}
	colVal := 0
	for i := 0; i < split; i++ {
		colVal = colVal*26 + int(ref[i]-'A'+1)
	}
	rowVal, err := strconv.Atoi(ref[split:])
	if err != nil || rowVal < 1 || colVal < 1 {
		return 0, 0, false
	}
	return rowVal - 1, colVal - 1, true
}

func readZipBytes(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, 64<<20))
}
