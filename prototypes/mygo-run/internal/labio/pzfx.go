package labio

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PZFXTableType identifies a GraphPad Prism data table layout.
type PZFXTableType string

const (
	PZFXTableXY      PZFXTableType = "XY"
	PZFXTableGrouped PZFXTableType = "Grouped"
	PZFXTableOneWay  PZFXTableType = "OneWay"
)

// PZFXDatum represents a single <d> cell inside a Prism subcolumn, preserving Excluded="1" outliers.
type PZFXDatum struct {
	Value    *float64 `json:"value,omitempty"`
	Raw      string   `json:"raw,omitempty"`
	Excluded bool     `json:"excluded,omitempty"`
}

// PZFXColumn represents an XColumn or YColumn with 1..N replicate subcolumns.
type PZFXColumn struct {
	Title      string        `json:"title"`
	Width      int           `json:"width,omitempty"`
	Decimals   int           `json:"decimals,omitempty"`
	Subcolumns [][]PZFXDatum `json:"subcolumns"`
}

// PZFXTable models one Prism <Table> (XY, Grouped, or OneWay).
type PZFXTable struct {
	ID         string        `json:"id,omitempty"`
	Title      string        `json:"title"`
	TableType  PZFXTableType `json:"tableType"` // XY | Grouped | OneWay
	XFormat    string        `json:"xFormat,omitempty"`
	YFormat    string        `json:"yFormat,omitempty"`
	Replicates int           `json:"replicates,omitempty"`
	RowTitles  []string      `json:"rowTitles,omitempty"`
	XColumn    *PZFXColumn   `json:"xColumn,omitempty"`
	YColumns   []PZFXColumn  `json:"yColumns"`
}

// PZFXInfo models an optional Prism <Info> project metadata sheet.
type PZFXInfo struct {
	ID    string `json:"id,omitempty"`
	Title string `json:"title"`
	Notes string `json:"notes,omitempty"`
}

// PZFXDocument represents a complete GraphPad Prism `.pzfx` XML document.
type PZFXDocument struct {
	PrismXMLVersion string      `json:"prismXmlVersion,omitempty"`
	CreatedAt       string      `json:"createdAt,omitempty"`
	Infos           []PZFXInfo  `json:"infos,omitempty"`
	Tables          []PZFXTable `json:"tables"`
}

// ExportPZFX serializes doc into GraphPad Prism `.pzfx` XML (PrismXMLVersion 5.00).
func ExportPZFX(doc PZFXDocument) ([]byte, error) {
	if len(doc.Tables) == 0 {
		return nil, errors.New("labio: pzfx document requires at least one table")
	}
	ver := strings.TrimSpace(doc.PrismXMLVersion)
	if ver == "" {
		ver = "5.00"
	}
	createdAt := strings.TrimSpace(doc.CreatedAt)
	if createdAt == "" {
		createdAt = time.Now().UTC().Format(time.RFC3339)
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	fmt.Fprintf(&b, `<GraphPadPrismFile xmlns="http://graphpad.com/prism/Prism.htm" PrismXMLVersion="%s">`+"\n", xmlEsc(ver))
	b.WriteString("  <Created>\n")
	fmt.Fprintf(&b, `    <OriginalVersion CreatedByProgram="AsterLab" CreatedByVersion="2.0" Login="" DateTime="%s"/>`+"\n", xmlEsc(createdAt))
	b.WriteString("  </Created>\n")

	if len(doc.Infos) > 0 {
		b.WriteString("  <InfoSequence>\n")
		for idx, info := range doc.Infos {
			id := strings.TrimSpace(info.ID)
			if id == "" {
				id = fmt.Sprintf("Info%d", idx)
			}
			sel := ""
			if idx == 0 {
				sel = ` Selected="1"`
			}
			fmt.Fprintf(&b, `    <Ref ID="%s"%s/>`+"\n", xmlEsc(id), sel)
		}
		b.WriteString("  </InfoSequence>\n")
		for idx, info := range doc.Infos {
			id := strings.TrimSpace(info.ID)
			if id == "" {
				id = fmt.Sprintf("Info%d", idx)
			}
			fmt.Fprintf(&b, `  <Info ID="%s">`+"\n", xmlEsc(id))
			fmt.Fprintf(&b, "    <Title>%s</Title>\n", xmlEsc(info.Title))
			if info.Notes != "" {
				fmt.Fprintf(&b, "    <Notes>%s</Notes>\n", xmlEsc(info.Notes))
			}
			b.WriteString("  </Info>\n")
		}
	}

	b.WriteString("  <TableSequence>\n")
	for idx, tbl := range doc.Tables {
		id := strings.TrimSpace(tbl.ID)
		if id == "" {
			id = fmt.Sprintf("Table%d", idx)
		}
		sel := ""
		if idx == 0 {
			sel = ` Selected="1"`
		}
		fmt.Fprintf(&b, `    <Ref ID="%s"%s/>`+"\n", xmlEsc(id), sel)
	}
	b.WriteString("  </TableSequence>\n")

	for idx, tbl := range doc.Tables {
		if err := writePZFXTableXML(&b, idx, tbl); err != nil {
			return nil, err
		}
	}

	b.WriteString("</GraphPadPrismFile>\n")
	return []byte(b.String()), nil
}

func writePZFXTableXML(b *strings.Builder, idx int, tbl PZFXTable) error {
	id := strings.TrimSpace(tbl.ID)
	if id == "" {
		id = fmt.Sprintf("Table%d", idx)
	}
	ttype := tbl.TableType
	if ttype == "" {
		if tbl.XColumn != nil {
			ttype = PZFXTableXY
		} else {
			ttype = PZFXTableGrouped
		}
	}
	maxReps := tbl.Replicates
	for _, yc := range tbl.YColumns {
		if len(yc.Subcolumns) > maxReps {
			maxReps = len(yc.Subcolumns)
		}
	}
	if maxReps <= 0 {
		maxReps = 1
	}

	xFmt := strings.TrimSpace(tbl.XFormat)
	if xFmt == "" {
		if ttype == PZFXTableXY {
			xFmt = "numbers"
		} else {
			xFmt = "none"
		}
	}
	yFmt := strings.TrimSpace(tbl.YFormat)
	if yFmt == "" {
		yFmt = "replicates"
	}

	if ttype == PZFXTableXY && tbl.XColumn == nil {
		return fmt.Errorf("labio: pzfx XY table %q requires XColumn", tbl.Title)
	}

	fmt.Fprintf(b, `  <Table ID="%s" XFormat="%s" YFormat="%s" Replicates="%d" TableType="%s">`+"\n",
		xmlEsc(id), xmlEsc(xFmt), xmlEsc(yFmt), maxReps, xmlEsc(string(ttype)))
	fmt.Fprintf(b, "    <Title>%s</Title>\n", xmlEsc(tbl.Title))

	if len(tbl.RowTitles) > 0 {
		b.WriteString(`    <RowTitlesColumn Width="140">` + "\n")
		b.WriteString("      <Subcolumn>\n")
		for _, rt := range tbl.RowTitles {
			if strings.TrimSpace(rt) == "" {
				b.WriteString("        <d/>\n")
			} else {
				fmt.Fprintf(b, "        <d>%s</d>\n", xmlEsc(rt))
			}
		}
		b.WriteString("      </Subcolumn>\n")
		b.WriteString("    </RowTitlesColumn>\n")
	}

	if tbl.XColumn != nil {
		writePZFXColumnXML(b, "XColumn", *tbl.XColumn)
	}
	for _, yc := range tbl.YColumns {
		writePZFXColumnXML(b, "YColumn", yc)
	}
	b.WriteString("  </Table>\n")
	return nil
}

func writePZFXColumnXML(b *strings.Builder, tag string, col PZFXColumn) {
	w := col.Width
	if w <= 0 {
		w = 120
	}
	dec := col.Decimals
	if dec <= 0 {
		dec = 3
	}
	subCount := len(col.Subcolumns)
	if subCount <= 0 {
		subCount = 1
	}
	fmt.Fprintf(b, `    <%s Width="%d" Decimals="%d" Subcolumns="%d">`+"\n", tag, w, dec, subCount)
	fmt.Fprintf(b, "      <Title>%s</Title>\n", xmlEsc(col.Title))
	if len(col.Subcolumns) == 0 {
		b.WriteString("      <Subcolumn/>\n")
	} else {
		for _, sub := range col.Subcolumns {
			b.WriteString("      <Subcolumn>\n")
			for _, d := range sub {
				excl := ""
				if d.Excluded {
					excl = ` Excluded="1"`
				}
				txt := formatPZFXDatumText(d)
				if txt == "" {
					if excl != "" {
						fmt.Fprintf(b, "        <d%s/>\n", excl)
					} else {
						b.WriteString("        <d/>\n")
					}
				} else {
					fmt.Fprintf(b, "        <d%s>%s</d>\n", excl, xmlEsc(txt))
				}
			}
			b.WriteString("      </Subcolumn>\n")
		}
	}
	fmt.Fprintf(b, "    </%s>\n", tag)
}

func formatPZFXDatumText(d PZFXDatum) string {
	if d.Value != nil && !math.IsNaN(*d.Value) && !math.IsInf(*d.Value, 0) {
		return strconv.FormatFloat(*d.Value, 'g', -1, 64)
	}
	return strings.TrimSpace(d.Raw)
}

// --- XML Unmarshaling for ImportPZFX ---

type rawPZFXFile struct {
	XMLName         xml.Name      `xml:"GraphPadPrismFile"`
	PrismXMLVersion string        `xml:"PrismXMLVersion,attr"`
	Created         rawCreated    `xml:"Created"`
	Infos           []rawPZFXInfo `xml:"Info"`
	Tables          []rawPZFXTbl  `xml:"Table"`
}

type rawCreated struct {
	OriginalVersion struct {
		DateTime string `xml:"DateTime,attr"`
	} `xml:"OriginalVersion"`
}

type rawPZFXInfo struct {
	ID    string `xml:"ID,attr"`
	Title string `xml:"Title"`
	Notes string `xml:"Notes"`
}

type rawPZFXTbl struct {
	ID         string         `xml:"ID,attr"`
	XFormat    string         `xml:"XFormat,attr"`
	YFormat    string         `xml:"YFormat,attr"`
	Replicates int            `xml:"Replicates,attr"`
	TableType  string         `xml:"TableType,attr"`
	Title      string         `xml:"Title"`
	RowTitles  *rawRowTitles  `xml:"RowTitlesColumn"`
	XColumn    *rawPZFXCol    `xml:"XColumn"`
	YColumns   []rawPZFXCol   `xml:"YColumn"`
}

type rawRowTitles struct {
	Subcolumns []rawPZFXSub `xml:"Subcolumn"`
}

type rawPZFXCol struct {
	Title      string       `xml:"Title"`
	Width      int          `xml:"Width,attr"`
	Decimals   int          `xml:"Decimals,attr"`
	Subcolumns []rawPZFXSub `xml:"Subcolumn"`
}

type rawPZFXSub struct {
	Data []rawPZFXD `xml:"d"`
}

type rawPZFXD struct {
	Excluded string `xml:"Excluded,attr"`
	Text     string `xml:",chardata"`
}

// ImportPZFX parses a GraphPad Prism `.pzfx` XML document, preserving XY/Grouped
// structures, subcolumn replicates, and `<d Excluded="1">` outlier annotations.
func ImportPZFX(data []byte) (*PZFXDocument, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("labio: empty pzfx input")
	}
	var raw rawPZFXFile
	if err := xml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("labio: parse pzfx xml: %w", err)
	}
	doc := &PZFXDocument{
		PrismXMLVersion: strings.TrimSpace(raw.PrismXMLVersion),
		CreatedAt:       strings.TrimSpace(raw.Created.OriginalVersion.DateTime),
	}
	for _, inf := range raw.Infos {
		doc.Infos = append(doc.Infos, PZFXInfo{
			ID:    strings.TrimSpace(inf.ID),
			Title: strings.TrimSpace(inf.Title),
			Notes: strings.TrimSpace(inf.Notes),
		})
	}
	for _, rt := range raw.Tables {
		tbl := PZFXTable{
			ID:         strings.TrimSpace(rt.ID),
			Title:      strings.TrimSpace(rt.Title),
			TableType:  normalizePZFXTableType(rt.TableType),
			XFormat:    strings.TrimSpace(rt.XFormat),
			YFormat:    strings.TrimSpace(rt.YFormat),
			Replicates: rt.Replicates,
		}
		if rt.RowTitles != nil && len(rt.RowTitles.Subcolumns) > 0 {
			for _, d := range rt.RowTitles.Subcolumns[0].Data {
				tbl.RowTitles = append(tbl.RowTitles, strings.TrimSpace(d.Text))
			}
		}
		if rt.XColumn != nil {
			xc := convertRawPZFXCol(*rt.XColumn)
			tbl.XColumn = &xc
		}
		for _, yc := range rt.YColumns {
			tbl.YColumns = append(tbl.YColumns, convertRawPZFXCol(yc))
		}
		doc.Tables = append(doc.Tables, tbl)
	}
	if len(doc.Tables) == 0 {
		return nil, errors.New("labio: pzfx file contains no tables")
	}
	return doc, nil
}

func normalizePZFXTableType(raw string) PZFXTableType {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "xy":
		return PZFXTableXY
	case "oneway", "column":
		return PZFXTableOneWay
	default:
		return PZFXTableGrouped
	}
}

func convertRawPZFXCol(rc rawPZFXCol) PZFXColumn {
	col := PZFXColumn{
		Title:    strings.TrimSpace(rc.Title),
		Width:    rc.Width,
		Decimals: rc.Decimals,
	}
	for _, sub := range rc.Subcolumns {
		cells := make([]PZFXDatum, 0, len(sub.Data))
		for _, d := range sub.Data {
			txt := strings.TrimSpace(d.Text)
			excl := d.Excluded == "1" || strings.EqualFold(d.Excluded, "true")
			var valPtr *float64
			if txt != "" {
				if v, err := parseFloatCell(txt); err == nil {
					vc := v
					valPtr = &vc
				}
			}
			cells = append(cells, PZFXDatum{
				Value:    valPtr,
				Raw:      txt,
				Excluded: excl,
			})
		}
		col.Subcolumns = append(col.Subcolumns, cells)
	}
	return col
}

// TidyToPZFXTable converts normalized TidyObservation rows into either:
//   - PZFXTableXY (using Timepoint or numeric Group/Extra["x"] as X values, and Group as Y series)
//   - PZFXTableGrouped (using Timepoint/Extra["row"] as row category and Group as Y columns with replicate subcolumns)
func TidyToPZFXTable(title string, tableType PZFXTableType, obs []TidyObservation, xLabel string) (PZFXTable, error) {
	if len(obs) == 0 {
		return PZFXTable{}, errors.New("labio: no observations to convert to pzfx")
	}
	if tableType == "" {
		tableType = PZFXTableGrouped
	}

	if tableType == PZFXTableXY {
		return buildXYPZFXTable(title, obs, xLabel)
	}
	return buildGroupedPZFXTable(title, obs)
}

func buildXYPZFXTable(title string, obs []TidyObservation, xLabel string) (PZFXTable, error) {
	type xyCellKey struct {
		xKey  string
		group string
		rep   int
	}
	xOrder := []string{}
	seenX := map[string]bool{}
	groupOrder := []string{}
	seenG := map[string]bool{}
	maxRep := 1
	grid := map[xyCellKey]PZFXDatum{}

	for _, o := range obs {
		xStr := strings.TrimSpace(o.Timepoint)
		if xStr == "" && o.Extra != nil {
			xStr = strings.TrimSpace(o.Extra["x"])
		}
		if xStr == "" {
			xStr = strings.TrimSpace(o.SampleID)
		}
		if xStr == "" {
			xStr = "0"
		}
		if !seenX[xStr] {
			seenX[xStr] = true
			xOrder = append(xOrder, xStr)
		}
		grp := strings.TrimSpace(o.Group)
		if grp == "" {
			grp = strings.TrimSpace(o.Metric)
		}
		if grp == "" {
			grp = "Series 1"
		}
		if !seenG[grp] {
			seenG[grp] = true
			groupOrder = append(groupOrder, grp)
		}
		rep := o.TechReplicate
		if rep <= 0 {
			rep = o.Replicate
		}
		if rep <= 0 {
			rep = o.BioReplicate
		}
		if rep <= 0 {
			rep = 1
		}
		if rep > maxRep {
			maxRep = rep
		}
		datum := observationToPZFXDatum(o)
		k := xyCellKey{xKey: xStr, group: grp, rep: rep}
		for {
			if _, exists := grid[k]; !exists {
				grid[k] = datum
				break
			}
			k.rep++
			if k.rep > maxRep {
				maxRep = k.rep
			}
		}
	}

	// Sort X numerically if all X values parse as floats.
	allNum := true
	for _, xs := range xOrder {
		if _, err := strconv.ParseFloat(xs, 64); err != nil {
			allNum = false
			break
		}
	}
	if allNum {
		sort.SliceStable(xOrder, func(i, j int) bool {
			fi, _ := strconv.ParseFloat(xOrder[i], 64)
			fj, _ := strconv.ParseFloat(xOrder[j], 64)
			return fi < fj
		})
	}

	xSub := make([]PZFXDatum, len(xOrder))
	for i, xs := range xOrder {
		if f, err := strconv.ParseFloat(xs, 64); err == nil {
			fc := f
			xSub[i] = PZFXDatum{Value: &fc, Raw: xs}
		} else {
			xSub[i] = PZFXDatum{Raw: xs}
		}
	}
	if strings.TrimSpace(xLabel) == "" {
		xLabel = "X"
	}

	yCols := make([]PZFXColumn, 0, len(groupOrder))
	for _, grp := range groupOrder {
		subs := make([][]PZFXDatum, maxRep)
		for r := 0; r < maxRep; r++ {
			subs[r] = make([]PZFXDatum, len(xOrder))
			for xi, xs := range xOrder {
				if d, ok := grid[xyCellKey{xKey: xs, group: grp, rep: r + 1}]; ok {
					subs[r][xi] = d
				}
			}
		}
		yCols = append(yCols, PZFXColumn{
			Title:      grp,
			Subcolumns: subs,
		})
	}

	xFmt := "numbers"
	if !allNum {
		xFmt = "text"
	}
	return PZFXTable{
		Title:      title,
		TableType:  PZFXTableXY,
		XFormat:    xFmt,
		YFormat:    "replicates",
		Replicates: maxRep,
		XColumn: &PZFXColumn{
			Title:      xLabel,
			Subcolumns: [][]PZFXDatum{xSub},
		},
		YColumns: yCols,
	}, nil
}

func buildGroupedPZFXTable(title string, obs []TidyObservation) (PZFXTable, error) {
	type grpCellKey struct {
		rowTitle string
		group    string
		rep      int
	}
	rowOrder := []string{}
	seenRow := map[string]bool{}
	groupOrder := []string{}
	seenGroup := map[string]bool{}
	maxRep := 1
	grid := map[grpCellKey]PZFXDatum{}

	for _, o := range obs {
		rowTitle := strings.TrimSpace(o.Timepoint)
		if rowTitle == "" && o.Extra != nil {
			rowTitle = strings.TrimSpace(o.Extra["row"])
		}
		if rowTitle == "" {
			rowTitle = strings.TrimSpace(o.Metric)
		}
		if rowTitle == "" {
			rowTitle = "Row 1"
		}
		if !seenRow[rowTitle] {
			seenRow[rowTitle] = true
			rowOrder = append(rowOrder, rowTitle)
		}
		grp := strings.TrimSpace(o.Group)
		if grp == "" {
			grp = "Group 1"
		}
		if !seenGroup[grp] {
			seenGroup[grp] = true
			groupOrder = append(groupOrder, grp)
		}
		rep := o.TechReplicate
		if rep <= 0 {
			rep = o.Replicate
		}
		if rep <= 0 {
			rep = o.BioReplicate
		}
		if rep <= 0 {
			rep = 1
		}
		if rep > maxRep {
			maxRep = rep
		}
		datum := observationToPZFXDatum(o)
		k := grpCellKey{rowTitle: rowTitle, group: grp, rep: rep}
		for {
			if _, exists := grid[k]; !exists {
				grid[k] = datum
				break
			}
			k.rep++
			if k.rep > maxRep {
				maxRep = k.rep
			}
		}
	}

	yCols := make([]PZFXColumn, 0, len(groupOrder))
	for _, grp := range groupOrder {
		subs := make([][]PZFXDatum, maxRep)
		for r := 0; r < maxRep; r++ {
			subs[r] = make([]PZFXDatum, len(rowOrder))
			for ri, rt := range rowOrder {
				if d, ok := grid[grpCellKey{rowTitle: rt, group: grp, rep: r + 1}]; ok {
					subs[r][ri] = d
				}
			}
		}
		yCols = append(yCols, PZFXColumn{
			Title:      grp,
			Subcolumns: subs,
		})
	}

	return PZFXTable{
		Title:      title,
		TableType:  PZFXTableGrouped,
		XFormat:    "none",
		YFormat:    "replicates",
		Replicates: maxRep,
		RowTitles:  rowOrder,
		YColumns:   yCols,
	}, nil
}

func observationToPZFXDatum(o TidyObservation) PZFXDatum {
	if o.Missing || strings.EqualFold(o.ValueStatus, "missing") || strings.EqualFold(o.ValueStatus, "overflow") {
		return PZFXDatum{
			Raw:      o.RawValue,
			Excluded: o.Excluded,
		}
	}
	v := o.Value
	return PZFXDatum{
		Value:    &v,
		Excluded: o.Excluded,
	}
}

// PZFXTableToTidy flattens an imported Prism table into normalized TidyObservation rows,
// preserving replicate subcolumn indices and Excluded="1" outlier flags.
func PZFXTableToTidy(tbl PZFXTable, metric, unit string) []TidyObservation {
	if strings.TrimSpace(metric) == "" {
		metric = firstNonEmptyStr(tbl.Title, "value")
	}
	var out []TidyObservation
	for _, yc := range tbl.YColumns {
		grp := firstNonEmptyStr(yc.Title, "Group")
		for subIdx, sub := range yc.Subcolumns {
			for rowIdx, d := range sub {
				if d.Value == nil && strings.TrimSpace(d.Raw) == "" && !d.Excluded {
					continue
				}
				tp := ""
				if tbl.XColumn != nil && len(tbl.XColumn.Subcolumns) > 0 && rowIdx < len(tbl.XColumn.Subcolumns[0]) {
					xd := tbl.XColumn.Subcolumns[0][rowIdx]
					tp = formatPZFXDatumText(xd)
				} else if rowIdx < len(tbl.RowTitles) {
					tp = tbl.RowTitles[rowIdx]
				}

				obs := TidyObservation{
					TableID:       tbl.ID,
					Group:         grp,
					TechReplicate: subIdx + 1,
					Replicate:     subIdx + 1,
					ReplicateKind: "technical",
					Timepoint:     tp,
					Metric:        metric,
					Unit:          unit,
					RawValue:      d.Raw,
					Excluded:      d.Excluded,
				}
				if d.Value != nil {
					obs.Value = *d.Value
					if *d.Value == 0 {
						obs.ValueStatus = "zero"
					} else {
						obs.ValueStatus = "ok"
					}
				} else {
					obs.Missing = true
					obs.ValueStatus = ClassifyValueStatus(d.Raw, nil)
				}
				if d.Excluded {
					obs.ExcludeReason = "prism_excluded"
				}
				out = append(out, obs)
			}
		}
	}
	return out
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
