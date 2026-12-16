package labio

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// XLSXCellKind specifies the OpenXML cell value encoding.
type XLSXCellKind string

const (
	XLSXCellAuto   XLSXCellKind = ""
	XLSXCellString XLSXCellKind = "s"
	XLSXCellNumber XLSXCellKind = "n"
	XLSXCellBool   XLSXCellKind = "b"
)

// XLSXCell represents one cell in an exported worksheet.
type XLSXCell struct {
	Value  string
	Number *float64
	Bool   *bool
	Kind   XLSXCellKind
	Bold   bool
}

// XLSXSheet describes a single worksheet inside an `.xlsx` workbook.
type XLSXSheet struct {
	Name       string
	Headers    []string
	Rows       [][]string
	TypedRows  [][]XLSXCell // optional; if non-empty, overrides Headers/Rows rendering
	FreezeTop  bool
}

// XLSXMetaRow represents one experiment metadata key-value entry.
type XLSXMetaRow struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Note  string `json:"note,omitempty"`
}

// XLSXGroupRow represents one experimental group definition.
type XLSXGroupRow struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Role          string            `json:"role,omitempty"`
	Condition     string            `json:"condition,omitempty"`
	IndependentN  int               `json:"independentN,omitempty"`
	TechRepeats   int               `json:"techRepeats,omitempty"`
	Factors       map[string]string `json:"factors,omitempty"`
}

// XLSXPlateCell describes a single well assignment inside a plate layout export.
type XLSXPlateCell struct {
	Coord     string `json:"coord"`
	Group     string `json:"group,omitempty"`
	SampleID  string `json:"sampleId,omitempty"`
	Role      string `json:"role,omitempty"`
	Replicate int    `json:"replicate,omitempty"`
	Excluded  bool   `json:"excluded,omitempty"`
}

// XLSXPlateLayout describes a 2D container / plate layout for export.
type XLSXPlateLayout struct {
	Title    string          `json:"title,omitempty"`
	Format   int             `json:"format,omitempty"` // 96 or 384 (defaults to 96)
	Rows     int             `json:"rows,omitempty"`
	Cols     int             `json:"cols,omitempty"`
	Cells    []XLSXPlateCell `json:"cells,omitempty"`
}

// XLSXRecipeItem describes one reagent/component line in a calculator recipe.
type XLSXRecipeItem struct {
	Name          string   `json:"name"`
	Role          string   `json:"role,omitempty"`
	Stock         string   `json:"stock,omitempty"`
	Target        string   `json:"target,omitempty"`
	VolumePerUnit *float64 `json:"volumePerUnit,omitempty"`
	TotalVolume   *float64 `json:"totalVolume,omitempty"`
	Unit          string   `json:"unit,omitempty"`
	Note          string   `json:"note,omitempty"`
}

// XLSXRecipe describes one deterministic calculator recipe (mastermix, serial dilution, etc.).
type XLSXRecipe struct {
	Title       string           `json:"title"`
	Mode        string           `json:"mode,omitempty"`
	SampleCount int              `json:"sampleCount,omitempty"`
	ExcessPct   float64          `json:"excessPct,omitempty"`
	Summary     string           `json:"summary,omitempty"`
	Items       []XLSXRecipeItem `json:"items,omitempty"`
}

// XLSXDataTable describes a raw or analyzed tabular dataset.
type XLSXDataTable struct {
	SheetName string     `json:"sheetName,omitempty"`
	Title     string     `json:"title,omitempty"`
	Headers   []string   `json:"headers"`
	Rows      [][]string `json:"rows"`
}

// ExperimentXLSXData aggregates all structured scientific sections for multi-sheet `.xlsx` export.
type ExperimentXLSXData struct {
	Title          string            `json:"title,omitempty"`
	Metadata       []XLSXMetaRow     `json:"metadata,omitempty"`
	Groups         []XLSXGroupRow    `json:"groups,omitempty"`
	Plates         []XLSXPlateLayout `json:"plates,omitempty"`
	Recipes        []XLSXRecipe      `json:"recipes,omitempty"`
	RawTables      []XLSXDataTable   `json:"rawTables,omitempty"`
	AnalyzedTables []XLSXDataTable   `json:"analyzedTables,omitempty"`
	ExtraSheets    []XLSXSheet       `json:"extraSheets,omitempty"`
}

// StringCell constructs an explicit string XLSXCell.
func StringCell(v string, bold ...bool) XLSXCell {
	b := len(bold) > 0 && bold[0]
	return XLSXCell{Value: v, Kind: XLSXCellString, Bold: b}
}

// NumberCell constructs an explicit numeric XLSXCell.
func NumberCell(v float64, bold ...bool) XLSXCell {
	b := len(bold) > 0 && bold[0]
	vc := v
	return XLSXCell{Number: &vc, Kind: XLSXCellNumber, Bold: b}
}

// ExportExperimentXLSX builds a multi-sheet OpenXML `.xlsx` workbook containing
// experiment metadata, groups/plate layout, calculator recipes, and raw/analyzed tables.
func ExportExperimentXLSX(exp ExperimentXLSXData) ([]byte, error) {
	var sheets []XLSXSheet

	// 1. Metadata sheet
	if exp.Title != "" || len(exp.Metadata) > 0 {
		var rows [][]string
		if strings.TrimSpace(exp.Title) != "" {
			rows = append(rows, []string{"Title", exp.Title, ""})
		}
		for _, m := range exp.Metadata {
			rows = append(rows, []string{m.Key, m.Value, m.Note})
		}
		sheets = append(sheets, XLSXSheet{
			Name:      "Metadata",
			Headers:   []string{"Field", "Value", "Note"},
			Rows:      rows,
			FreezeTop: true,
		})
	}

	// 2. Groups sheet
	if len(exp.Groups) > 0 {
		factorSet := map[string]struct{}{}
		for _, g := range exp.Groups {
			for k := range g.Factors {
				if strings.TrimSpace(k) != "" {
					factorSet[k] = struct{}{}
				}
			}
		}
		factorKeys := sortedMapKeys(factorSet)
		headers := []string{"Group ID", "Name", "Role", "Condition", "Independent N", "Tech Repeats"}
		headers = append(headers, factorKeys...)
		rows := make([][]string, 0, len(exp.Groups))
		for _, g := range exp.Groups {
			indN := ""
			if g.IndependentN > 0 {
				indN = strconv.Itoa(g.IndependentN)
			}
			techR := ""
			if g.TechRepeats > 0 {
				techR = strconv.Itoa(g.TechRepeats)
			}
			row := []string{g.ID, g.Name, g.Role, g.Condition, indN, techR}
			for _, fk := range factorKeys {
				row = append(row, g.Factors[fk])
			}
			rows = append(rows, row)
		}
		sheets = append(sheets, XLSXSheet{
			Name:      "Groups",
			Headers:   headers,
			Rows:      rows,
			FreezeTop: true,
		})
	}

	// 3. Plate Layout sheet(s): both 2D well grid and normalized well map rows
	for idx, pl := range exp.Plates {
		rowsN, colsN := pl.Rows, pl.Cols
		if rowsN <= 0 || colsN <= 0 {
			if pl.Format == 384 {
				rowsN, colsN = 16, 24
			} else {
				rowsN, colsN = 8, 12
			}
		}
		byCoord := map[string]XLSXPlateCell{}
		for _, c := range pl.Cells {
			coord := strings.ToUpper(strings.TrimSpace(c.Coord))
			if coord != "" {
				c.Coord = coord
				byCoord[coord] = c
			}
		}

		var trows [][]XLSXCell
		if strings.TrimSpace(pl.Title) != "" {
			trows = append(trows, []XLSXCell{StringCell("Plate", true), StringCell(pl.Title)})
		}
		// 2D matrix header: "", 1..colsN
		hdr := make([]XLSXCell, colsN+1)
		hdr[0] = StringCell("Row/Col", true)
		for c := 0; c < colsN; c++ {
			hdr[c+1] = NumberCell(float64(c+1), true)
		}
		trows = append(trows, hdr)
		for r := 0; r < rowsN; r++ {
			rowLabel := string(rune('A' + r))
			rCells := make([]XLSXCell, colsN+1)
			rCells[0] = StringCell(rowLabel, true)
			for c := 0; c < colsN; c++ {
				coord := fmt.Sprintf("%s%d", rowLabel, c+1)
				if cell, ok := byCoord[coord]; ok {
					lbl := cell.Group
					if cell.SampleID != "" {
						if lbl != "" {
							lbl += " (" + cell.SampleID + ")"
						} else {
							lbl = cell.SampleID
						}
					}
					if cell.Excluded {
						lbl = "[EXCLUDED] " + lbl
					}
					rCells[c+1] = StringCell(strings.TrimSpace(lbl))
				}
			}
			trows = append(trows, rCells)
		}
		// Blank separator + detailed well list
		trows = append(trows, nil)
		trows = append(trows, []XLSXCell{
			StringCell("Well", true),
			StringCell("Group", true),
			StringCell("SampleID", true),
			StringCell("Role", true),
			StringCell("Replicate", true),
			StringCell("Excluded", true),
		})
		for r := 0; r < rowsN; r++ {
			for c := 0; c < colsN; c++ {
				coord := fmt.Sprintf("%c%d", 'A'+r, c+1)
				cell, ok := byCoord[coord]
				if !ok {
					continue
				}
				repCell := StringCell("")
				if cell.Replicate > 0 {
					repCell = NumberCell(float64(cell.Replicate))
				}
				exclStr := "false"
				if cell.Excluded {
					exclStr = "true"
				}
				trows = append(trows, []XLSXCell{
					StringCell(coord),
					StringCell(cell.Group),
					StringCell(cell.SampleID),
					StringCell(cell.Role),
					repCell,
					StringCell(exclStr),
				})
			}
		}

		sheetName := "Plate Layout"
		if len(exp.Plates) > 1 {
			sheetName = fmt.Sprintf("Plate %d", idx+1)
		}
		sheets = append(sheets, XLSXSheet{
			Name:      sheetName,
			TypedRows: trows,
		})
	}

	// 4. Calculator Recipes sheet
	if len(exp.Recipes) > 0 {
		var trows [][]XLSXCell
		trows = append(trows, []XLSXCell{
			StringCell("Recipe", true),
			StringCell("Mode", true),
			StringCell("Component", true),
			StringCell("Role", true),
			StringCell("Stock", true),
			StringCell("Target", true),
			StringCell("Volume / Unit", true),
			StringCell("Total Volume", true),
			StringCell("Unit", true),
			StringCell("Note", true),
		})
		for _, rec := range exp.Recipes {
			if len(rec.Items) == 0 {
				trows = append(trows, []XLSXCell{
					StringCell(rec.Title),
					StringCell(rec.Mode),
					StringCell(""),
					StringCell(""),
					StringCell(""),
					StringCell(""),
					StringCell(""),
					StringCell(""),
					StringCell(""),
					StringCell(rec.Summary),
				})
				continue
			}
			for _, it := range rec.Items {
				var vpuCell, totCell XLSXCell
				if it.VolumePerUnit != nil {
					vpuCell = NumberCell(*it.VolumePerUnit)
				}
				if it.TotalVolume != nil {
					totCell = NumberCell(*it.TotalVolume)
				}
				note := it.Note
				if note == "" && rec.Summary != "" {
					note = rec.Summary
				}
				trows = append(trows, []XLSXCell{
					StringCell(rec.Title),
					StringCell(rec.Mode),
					StringCell(it.Name),
					StringCell(it.Role),
					StringCell(it.Stock),
					StringCell(it.Target),
					vpuCell,
					totCell,
					StringCell(it.Unit),
					StringCell(note),
				})
			}
		}
		sheets = append(sheets, XLSXSheet{
			Name:      "Calculator Recipes",
			TypedRows: trows,
			FreezeTop: true,
		})
	}

	// 5. Raw Data tables
	for idx, tbl := range exp.RawTables {
		name := strings.TrimSpace(tbl.SheetName)
		if name == "" {
			if len(exp.RawTables) == 1 {
				name = "Raw Data"
			} else {
				name = fmt.Sprintf("Raw Data %d", idx+1)
			}
		}
		sheets = append(sheets, XLSXSheet{
			Name:      name,
			Headers:   tbl.Headers,
			Rows:      tbl.Rows,
			FreezeTop: true,
		})
	}

	// 6. Analyzed tables
	for idx, tbl := range exp.AnalyzedTables {
		name := strings.TrimSpace(tbl.SheetName)
		if name == "" {
			if len(exp.AnalyzedTables) == 1 {
				name = "Analyzed Results"
			} else {
				name = fmt.Sprintf("Analyzed %d", idx+1)
			}
		}
		sheets = append(sheets, XLSXSheet{
			Name:      name,
			Headers:   tbl.Headers,
			Rows:      tbl.Rows,
			FreezeTop: true,
		})
	}

	// 7. Extra sheets
	sheets = append(sheets, exp.ExtraSheets...)

	if len(sheets) == 0 {
		return nil, errors.New("labio: experiment xlsx export has no sheets")
	}
	return ExportXLSX(sheets)
}

// ExportXLSX writes one or more worksheets to a standards-compliant OOXML `.xlsx` archive.
func ExportXLSX(sheets []XLSXSheet) ([]byte, error) {
	if len(sheets) == 0 {
		return nil, errors.New("labio: xlsx workbook requires at least one sheet")
	}

	usedNames := map[string]bool{}
	normNames := make([]string, len(sheets))
	for i, sh := range sheets {
		normNames[i] = uniqueXLSXSheetName(sh.Name, i+1, usedNames)
	}

	// Build shared string table across all sheets.
	sstIndex := map[string]int{}
	var sst []string
	internString := func(s string) int {
		if idx, ok := sstIndex[s]; ok {
			return idx
		}
		idx := len(sst)
		sstIndex[s] = idx
		sst = append(sst, s)
		return idx
	}

	sheetXMLs := make([][]byte, len(sheets))
	for i, sh := range sheets {
		sheetXMLs[i] = buildXLSXWorksheetXML(sh, internString)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	type zipEntry struct {
		name string
		data []byte
	}
	entries := []zipEntry{
		{name: "[Content_Types].xml", data: buildXLSXContentTypesXML(len(sheets))},
		{name: "_rels/.rels", data: buildXLSXRootRelsXML()},
		{name: "xl/workbook.xml", data: buildXLSXWorkbookXML(normNames)},
		{name: "xl/_rels/workbook.xml.rels", data: buildXLSXWorkbookRelsXML(len(sheets))},
		{name: "xl/styles.xml", data: buildXLSXStylesXML()},
		{name: "xl/sharedStrings.xml", data: buildXLSXSharedStringsXML(sst)},
	}
	for i, sx := range sheetXMLs {
		entries = append(entries, zipEntry{
			name: fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1),
			data: sx,
		})
	}

	for _, ent := range entries {
		w, err := zw.Create(ent.name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(ent.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func uniqueXLSXSheetName(raw string, fallbackIdx int, used map[string]bool) string {
	replacer := strings.NewReplacer(
		"\\", "_", "/", "_", "?", "_", "*", "_",
		"[", "(", "]", ")", ":", "_",
		"\r", " ", "\n", " ", "\t", " ",
	)
	s := strings.TrimSpace(replacer.Replace(raw))
	s = strings.Trim(s, "'")
	if s == "" {
		s = fmt.Sprintf("Sheet%d", fallbackIdx)
	}
	s = truncateRunes(s, 31)
	cand := s
	for n := 2; used[strings.ToLower(cand)]; n++ {
		suffix := fmt.Sprintf("_%d", n)
		base := truncateRunes(s, 31-utf8.RuneCountInString(suffix))
		cand = base + suffix
	}
	used[strings.ToLower(cand)] = true
	return cand
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

func excelColName(colZeroIdx int) string {
	n := colZeroIdx + 1
	var b []byte
	for n > 0 {
		rem := (n - 1) % 26
		b = append(b, byte('A'+rem))
		n = (n - 1) / 26
	}
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}

func buildXLSXWorksheetXML(sh XLSXSheet, intern func(string) int) []byte {
	var typedRows [][]XLSXCell
	if len(sh.TypedRows) > 0 {
		typedRows = sh.TypedRows
	} else {
		if len(sh.Headers) > 0 {
			hRow := make([]XLSXCell, len(sh.Headers))
			for i, h := range sh.Headers {
				hRow[i] = StringCell(h, true)
			}
			typedRows = append(typedRows, hRow)
		}
		for _, r := range sh.Rows {
			cRow := make([]XLSXCell, len(r))
			for i, cell := range r {
				cRow[i] = inferXLSXCell(cell)
			}
			typedRows = append(typedRows, cRow)
		}
	}

	maxCols := 1
	colWidths := map[int]int{}
	for _, row := range typedRows {
		if len(row) > maxCols {
			maxCols = len(row)
		}
		for cIdx, c := range row {
			var dispLen int
			switch {
			case c.Number != nil:
				dispLen = len(strconv.FormatFloat(*c.Number, 'g', -1, 64))
			case c.Bool != nil:
				dispLen = 5
			default:
				dispLen = utf8.RuneCountInString(c.Value)
			}
			if dispLen > colWidths[cIdx] {
				colWidths[cIdx] = dispLen
			}
		}
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)

	if sh.FreezeTop {
		b.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	}

	b.WriteString(`<cols>`)
	for c := 0; c < maxCols; c++ {
		w := colWidths[c] + 4
		if w < 10 {
			w = 10
		}
		if w > 48 {
			w = 48
		}
		fmt.Fprintf(&b, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, c+1, c+1, w)
	}
	b.WriteString(`</cols>`)

	b.WriteString(`<sheetData>`)
	for rIdx, row := range typedRows {
		if len(row) == 0 {
			continue
		}
		rNum := rIdx + 1
		fmt.Fprintf(&b, `<row r="%d">`, rNum)
		for cIdx, cell := range row {
			ref := fmt.Sprintf("%s%d", excelColName(cIdx), rNum)
			writeXLSXCellXML(&b, ref, cell, intern)
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)
	return []byte(b.String())
}

func inferXLSXCell(raw string) XLSXCell {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return XLSXCell{Value: "", Kind: XLSXCellString}
	}
	// Preserve leading-zero codes like "0012" or phone/IDs as strings.
	if len(trimmed) > 1 && trimmed[0] == '0' && trimmed[1] >= '0' && trimmed[1] <= '9' {
		return XLSXCell{Value: raw, Kind: XLSXCellString}
	}
	if !strings.Contains(trimmed, ",") {
		if f, err := strconv.ParseFloat(trimmed, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return XLSXCell{Number: &f, Kind: XLSXCellNumber}
		}
	}
	return XLSXCell{Value: raw, Kind: XLSXCellString}
}

func writeXLSXCellXML(b *strings.Builder, ref string, cell XLSXCell, intern func(string) int) {
	styleAttr := ""
	if cell.Bold {
		styleAttr = ` s="1"`
	}
	switch {
	case cell.Kind == XLSXCellNumber || (cell.Kind == XLSXCellAuto && cell.Number != nil):
		if cell.Number == nil || math.IsNaN(*cell.Number) || math.IsInf(*cell.Number, 0) {
			idx := intern("")
			fmt.Fprintf(b, `<c r="%s" t="s"%s><v>%d</v></c>`, ref, styleAttr, idx)
			return
		}
		valStr := strconv.FormatFloat(*cell.Number, 'g', -1, 64)
		fmt.Fprintf(b, `<c r="%s"%s><v>%s</v></c>`, ref, styleAttr, valStr)
	case cell.Kind == XLSXCellBool || (cell.Kind == XLSXCellAuto && cell.Bool != nil):
		v := "0"
		if cell.Bool != nil && *cell.Bool {
			v = "1"
		}
		fmt.Fprintf(b, `<c r="%s" t="b"%s><v>%s</v></c>`, ref, styleAttr, v)
	default:
		if cell.Value == "" && !cell.Bold {
			return
		}
		idx := intern(cell.Value)
		fmt.Fprintf(b, `<c r="%s" t="s"%s><v>%d</v></c>`, ref, styleAttr, idx)
	}
}

func buildXLSXContentTypesXML(sheetCount int) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	b.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	b.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	b.WriteString(`<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>`)
	for i := 1; i <= sheetCount; i++ {
		fmt.Fprintf(&b, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i)
	}
	b.WriteString(`</Types>`)
	return []byte(b.String())
}

func buildXLSXRootRelsXML() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
		`</Relationships>`)
}

func buildXLSXWorkbookXML(sheetNames []string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`)
	b.WriteString(`<sheets>`)
	for i, name := range sheetNames {
		fmt.Fprintf(&b, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEsc(name), i+1, i+1)
	}
	b.WriteString(`</sheets></workbook>`)
	return []byte(b.String())
}

func buildXLSXWorkbookRelsXML(sheetCount int) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i := 1; i <= sheetCount; i++ {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i, i)
	}
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, sheetCount+1)
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>`, sheetCount+2)
	b.WriteString(`</Relationships>`)
	return []byte(b.String())
}

func buildXLSXStylesXML() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<fonts count="2">` +
		`<font><sz val="11"/><name val="Calibri"/></font>` +
		`<font><b/><sz val="11"/><name val="Calibri"/></font>` +
		`</fonts>` +
		`<fills count="2">` +
		`<fill><patternFill patternType="none"/></fill>` +
		`<fill><patternFill patternType="gray125"/></fill>` +
		`</fills>` +
		`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellXfs count="2">` +
		`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
		`<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>` +
		`</cellXfs>` +
		`</styleSheet>`)
}

func buildXLSXSharedStringsXML(sst []string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	fmt.Fprintf(&b, `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="%d" uniqueCount="%d">`, len(sst), len(sst))
	for _, s := range sst {
		fmt.Fprintf(&b, `<si><t xml:space="preserve">%s</t></si>`, xmlEsc(s))
	}
	b.WriteString(`</sst>`)
	return []byte(b.String())
}

func sortedMapKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	// Simple insertion sort to keep file self-contained without extra imports if needed
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
