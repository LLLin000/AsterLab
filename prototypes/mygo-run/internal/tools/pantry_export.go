package tools

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/modules/runs"
)

// PantryExportScope selects full inventory vs restock/expiry cleanup export.
type PantryExportScope string

const (
	ExportInventory PantryExportScope = "inventory"
	ExportRestock   PantryExportScope = "restock"
)

// PantryExportRow represents one flattened ledger record for CSV/XLSX export.
type PantryExportRow struct {
	ID                  string
	LabelCode           string
	Name                string
	ItemType            string
	CatalogNo           string
	LotNo               string
	ZoneKey             string
	ZoneLabel           string
	Location            string
	BoxName             string
	Slots               string
	Status              string
	StatusLabel         string
	RemainingQty        float64
	QtyUnit             string
	LowStockThreshold   float64
	PurchasedOn         string
	OpenedOn            string
	ExpiresOn           string
	OpenedShelfLifeDays uint32
	DaysRemaining       *int
	Operator            string
	VolumeNote          string
	ActionHint          string
	Notes               string
}

var pantryCSVHeaders = []string{
	"编号",
	"贴标码",
	"名称",
	"类型",
	"货号",
	"批号",
	"温区",
	"存放位置",
	"收纳盒",
	"盒位坐标",
	"状态",
	"当前余量",
	"单位",
	"低库存警戒线",
	"购入日期",
	"开封日期",
	"到期日",
	"开封后保质期(天)",
	"剩余天数",
	"领用/冻存人",
	"规格说明",
	"建议动作",
	"备注",
}

// PantryExportFilename returns a dated filename such as inventory_20261223.csv.
func PantryExportFilename(scope PantryExportScope, format string, asOf time.Time) string {
	prefix := "inventory"
	if scope == ExportRestock {
		prefix = "restock"
	}
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(format), "."))
	switch ext {
	case "xlsx", "tsv", "csv":
	case "md", "markdown":
		ext = "md"
	default:
		ext = "csv"
	}
	if asOf.IsZero() {
		asOf = time.Now()
	}
	return fmt.Sprintf("%s_%s.%s", prefix, asOf.Format("20060102"), ext)
}

func pantryActionHint(item runs.PantryItem, meta PantryItemMeta, lc reagent.LifecycleStatus) string {
	switch {
	case lc.IsExpired || item.Status == "expired":
		return "报废清理"
	case pantryIsDepleted(item, meta):
		return "已耗尽待采购"
	case lc.IsLowStock && lc.IsNearExpiry:
		return "采购补货并优先使用"
	case lc.IsLowStock:
		return "采购补货"
	case lc.IsNearExpiry || item.Status == "near_expiry":
		return "临期优先消耗"
	default:
		return "正常在库"
	}
}

func pantryEffectiveZoneKey(w *Workspace, item runs.PantryItem, meta PantryItemMeta) string {
	if meta.BoxID != "" {
		if b, ok := w.FindPantryBox(meta.BoxID); ok && b.ZoneKey != "" {
			return b.ZoneKey
		}
	}
	zk, _, _ := pantryZoneCategory(item.Location)
	return zk
}

// BuildPantryExportRows flattens current pantry items according to export scope and selection.
func BuildPantryExportRows(w *Workspace, scope PantryExportScope, selectedOnly bool, asOf time.Time) []PantryExportRow {
	if w == nil {
		return nil
	}
	w.EnsurePantryMetaLoaded()
	w.EnsurePantryBoxesLoaded()
	if asOf.IsZero() {
		asOf = w.pantryAsOfTime()
	}
	hasSelection := selectedOnly && w.SelectedPantryCount() > 0

	rows := make([]PantryExportRow, 0, len(w.Pantry.Items))
	for _, it := range w.Pantry.Items {
		if hasSelection && !w.pantrySelectedIDs[it.ID] {
			continue
		}
		meta := w.MetaForPantryItem(it)
		lc := pantryEffectiveLifecycle(it, meta, asOf)
		isDepleted := pantryIsDepleted(it, meta)
		isAlert := lc.IsLowStock || isDepleted || lc.IsNearExpiry || lc.IsExpired || it.Status == "near_expiry" || it.Status == "expired"

		if scope == ExportRestock && !hasSelection && !isAlert {
			continue
		}

		zk := pantryEffectiveZoneKey(w, it, meta)
		boxName := ""
		slotsStr := ""
		if meta.BoxID != "" {
			if b, ok := w.FindPantryBox(meta.BoxID); ok {
				boxName = b.Name
				slotsStr = FormatSlotList(ItemBoxSlots(meta))
			}
		}

		itemType := "试剂/耗材"
		if meta.ItemType == "biosample" {
			itemType = firstNonEmptyStr(meta.SampleKind, "生物样本")
		}

		var openedDays uint32
		if it.OpenedShelfLifeDays != nil {
			openedDays = *it.OpenedShelfLifeDays
		}

		_, statusLabel := pantryEffectiveStatusKey(it, meta, asOf)
		if lc.IsLowStock && statusLabel == "未开封" {
			statusLabel = "低库存"
		}

		operator := strings.TrimSpace(meta.Operator)
		if operator == "" && len(meta.StockLedger) > 0 {
			operator = extractOperatorFromNote(meta.StockLedger[len(meta.StockLedger)-1].Note)
		}

		expOn := firstNonEmptyStr(meta.ExpiresOn, lc.ExpiresOn, it.ExpiresOn)
		var daysRem *int
		if lc.DaysRemaining != nil {
			d := *lc.DaysRemaining
			daysRem = &d
		} else if it.DaysRemaining != nil {
			d := int(*it.DaysRemaining)
			daysRem = &d
		}

		rows = append(rows, PantryExportRow{
			ID:                  it.ID,
			LabelCode:           it.LabelCode,
			Name:                it.Name,
			ItemType:            itemType,
			CatalogNo:           meta.CatalogNo,
			LotNo:               meta.LotNo,
			ZoneKey:             zk,
			ZoneLabel:           ZoneDisplayPrefix(zk),
			Location:            w.FormatPantryDisplayLocation(it),
			BoxName:             boxName,
			Slots:               slotsStr,
			Status:              it.Status,
			StatusLabel:         statusLabel,
			RemainingQty:        meta.RemainingQty,
			QtyUnit:             firstNonEmptyStr(meta.QtyUnit, "mL"),
			LowStockThreshold:   meta.LowStockThreshold,
			PurchasedOn:         it.PurchasedOn,
			OpenedOn:            it.OpenedOn,
			ExpiresOn:           expOn,
			OpenedShelfLifeDays: openedDays,
			DaysRemaining:       daysRem,
			Operator:            operator,
			VolumeNote:          meta.VolumeNote,
			ActionHint:          pantryActionHint(it, meta, lc),
			Notes:               meta.Notes,
		})
	}
	return rows
}

func (r PantryExportRow) toRecord() []string {
	openedDays := ""
	if r.OpenedShelfLifeDays > 0 {
		openedDays = strconv.FormatUint(uint64(r.OpenedShelfLifeDays), 10)
	}
	daysRem := ""
	if r.DaysRemaining != nil {
		daysRem = strconv.Itoa(*r.DaysRemaining)
	}
	qty := ""
	if r.RemainingQty > 0 || r.LowStockThreshold > 0 {
		qty = strconv.FormatFloat(r.RemainingQty, 'f', -1, 64)
	}
	lowThr := ""
	if r.LowStockThreshold > 0 {
		lowThr = strconv.FormatFloat(r.LowStockThreshold, 'f', -1, 64)
	}
	return []string{
		r.ID,
		r.LabelCode,
		r.Name,
		r.ItemType,
		r.CatalogNo,
		r.LotNo,
		r.ZoneLabel,
		r.Location,
		r.BoxName,
		r.Slots,
		r.StatusLabel,
		qty,
		r.QtyUnit,
		lowThr,
		r.PurchasedOn,
		r.OpenedOn,
		r.ExpiresOn,
		openedDays,
		daysRem,
		r.Operator,
		r.VolumeNote,
		r.ActionHint,
		r.Notes,
	}
}

// neutralizeCSVFormula prefixes potentially dangerous spreadsheet formula prefixes
// (=, +, -, @, \t, \r) with a leading single quote (CWE-1236) while leaving
// valid numeric literals (e.g. "-1", "3.5", "-20.5") untouched.
func neutralizeCSVFormula(val string) string {
	if val == "" {
		return val
	}
	first := val[0]
	if first != '=' && first != '+' && first != '-' && first != '@' && first != '\t' && first != '\r' {
		return val
	}
	if first == '-' || first == '+' {
		if _, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
			return val
		}
	}
	return "'" + val
}

// BuildPantryCSV encodes rows as UTF-8 BOM CSV so Microsoft Excel opens Chinese headers cleanly.
func BuildPantryCSV(rows []PantryExportRow) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(&buf)
	cw.UseCRLF = true
	_ = cw.Write(pantryCSVHeaders)
	for _, r := range rows {
		rec := r.toRecord()
		for i, cell := range rec {
			rec[i] = neutralizeCSVFormula(cell)
		}
		_ = cw.Write(rec)
	}
	cw.Flush()
	return buf.Bytes()
}

// BuildPantryTSV encodes rows as UTF-8 tab-separated values.
func BuildPantryTSV(rows []PantryExportRow) []byte {
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	cw.Comma = '\t'
	_ = cw.Write(pantryCSVHeaders)
	for _, r := range rows {
		rec := r.toRecord()
		for i, cell := range rec {
			rec[i] = neutralizeCSVFormula(cell)
		}
		_ = cw.Write(rec)
	}
	cw.Flush()
	return buf.Bytes()
}

// BuildPantryMarkdown encodes rows as a GFM Markdown table.
func BuildPantryMarkdown(rows []PantryExportRow) []byte {
	var b strings.Builder
	esc := func(s string) string {
		s = strings.ReplaceAll(s, "\r\n", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		return strings.ReplaceAll(s, "|", `\|`)
	}
	b.WriteByte('|')
	for _, h := range pantryCSVHeaders {
		b.WriteByte(' ')
		b.WriteString(esc(h))
		b.WriteString(" |")
	}
	b.WriteByte('\n')
	b.WriteByte('|')
	for range pantryCSVHeaders {
		b.WriteString(" --- |")
	}
	b.WriteByte('\n')
	for _, r := range rows {
		b.WriteByte('|')
		for _, cell := range r.toRecord() {
			b.WriteByte(' ')
			b.WriteString(esc(cell))
			b.WriteString(" |")
		}
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

func xlsxColName(colIdx int) string {
	name := ""
	n := colIdx + 1
	for n > 0 {
		rem := (n - 1) % 26
		name = string(rune('A'+rem)) + name
		n = (n - 1) / 26
	}
	return name
}

func xmlEscapeString(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func sanitizeSheetName(name string) string {
	replacer := strings.NewReplacer("\\", "_", "/", "_", "?", "_", "*", "_", "[", "(", "]", ")", ":", "_")
	out := strings.TrimSpace(replacer.Replace(name))
	if out == "" {
		return "Pantry"
	}
	runes := []rune(out)
	if len(runes) > 31 {
		out = string(runes[:31])
	}
	return out
}

func buildXLSXDataSheet(rows []PantryExportRow) string {
	return buildXLSXDataSheetWithEmptyNote(rows, "")
}

func buildXLSXDataSheetWithEmptyNote(rows []PantryExportRow, emptyNote string) string {
	var sheet bytes.Buffer
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sheet.WriteString("\n")
	sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	sheet.WriteString(`<sheetData>`)

	// Header row (style index 1: bold + subtle neutral fill)
	sheet.WriteString(`<row r="1">`)
	for cIdx, h := range pantryCSVHeaders {
		ref := xlsxColName(cIdx) + "1"
		fmt.Fprintf(&sheet, `<c r="%s" t="inlineStr" s="1"><is><t>%s</t></is></c>`, ref, xmlEscapeString(h))
	}
	sheet.WriteString(`</row>`)

	if len(rows) == 0 && strings.TrimSpace(emptyNote) != "" {
		fmt.Fprintf(&sheet, `<row r="2"><c r="A2" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c></row>`, xmlEscapeString(emptyNote))
	}

	for rIdx, r := range rows {
		rowNum := rIdx + 2
		fmt.Fprintf(&sheet, `<row r="%d">`, rowNum)
		rec := r.toRecord()
		for cIdx, val := range rec {
			if val == "" {
				continue
			}
			ref := xlsxColName(cIdx) + strconv.Itoa(rowNum)
			// Numeric columns: RemainingQty(11), LowStockThreshold(13), OpenedShelfLifeDays(17), DaysRemaining(18)
			if cIdx == 11 || cIdx == 13 || cIdx == 17 || cIdx == 18 {
				if _, err := strconv.ParseFloat(val, 64); err == nil {
					fmt.Fprintf(&sheet, `<c r="%s"><v>%s</v></c>`, ref, val)
					continue
				}
			}
			fmt.Fprintf(&sheet, `<c r="%s" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, xmlEscapeString(val))
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)
	return sheet.String()
}

func isRestockRow(r PantryExportRow) bool {
	return strings.Contains(r.ActionHint, "采购") ||
		strings.Contains(r.ActionHint, "耗尽") ||
		r.StatusLabel == "低库存" ||
		r.StatusLabel == "已耗尽" ||
		r.Status == "exhausted" ||
		(r.LowStockThreshold > 0 && r.RemainingQty <= r.LowStockThreshold)
}

func isExpiryAlertRow(r PantryExportRow) bool {
	return r.Status == "near_expiry" ||
		r.Status == "expired" ||
		r.StatusLabel == "临期" ||
		r.StatusLabel == "已过期" ||
		strings.Contains(r.ActionHint, "临期") ||
		strings.Contains(r.ActionHint, "报废") ||
		(r.DaysRemaining != nil && *r.DaysRemaining <= 30)
}

func buildXLSXZoneSummarySheet(rows []PantryExportRow) string {
	type zoneBucket struct {
		key   string
		label string
		total int
		low   int
		dep   int
		near  int
		exp   int
	}
	order := []zoneBucket{
		{key: "-196", label: "-196°C"},
		{key: "-80", label: "-80°C"},
		{key: "-20", label: "-20°C"},
		{key: "4C", label: "4°C"},
		{key: "ambient", label: "RT"},
	}
	byKey := map[string]*zoneBucket{}
	for i := range order {
		byKey[order[i].key] = &order[i]
	}
	var sumTotal, sumLow, sumDep, sumNear, sumExp int
	for _, r := range rows {
		zk := r.ZoneKey
		if zk == "" {
			zk = "ambient"
		}
		b, ok := byKey[zk]
		if !ok {
			b = byKey["ambient"]
		}
		b.total++
		sumTotal++
		if r.StatusLabel == "已耗尽" || r.Status == "exhausted" {
			b.dep++
			sumDep++
		} else if (r.LowStockThreshold > 0 && r.RemainingQty <= r.LowStockThreshold) || r.StatusLabel == "低库存" || strings.Contains(r.ActionHint, "采购") {
			b.low++
			sumLow++
		}
		if r.Status == "expired" || r.StatusLabel == "已过期" {
			b.exp++
			sumExp++
		} else if r.Status == "near_expiry" || r.StatusLabel == "临期" || (r.DaysRemaining != nil && *r.DaysRemaining <= 30) {
			b.near++
			sumNear++
		}
	}

	headers := []string{"温区", "总项数", "低库存项数", "已耗尽项数", "临期项数", "已过期项数"}
	var sheet bytes.Buffer
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sheet.WriteString("\n")
	sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	sheet.WriteString(`<sheetData>`)
	sheet.WriteString(`<row r="1">`)
	for cIdx, h := range headers {
		ref := xlsxColName(cIdx) + "1"
		fmt.Fprintf(&sheet, `<c r="%s" t="inlineStr" s="1"><is><t>%s</t></is></c>`, ref, xmlEscapeString(h))
	}
	sheet.WriteString(`</row>`)

	writeZoneRow := func(rowNum int, label string, vals [5]int) {
		fmt.Fprintf(&sheet, `<row r="%d">`, rowNum)
		fmt.Fprintf(&sheet, `<c r="A%d" t="inlineStr"><is><t>%s</t></is></c>`, rowNum, xmlEscapeString(label))
		for i, v := range vals {
			fmt.Fprintf(&sheet, `<c r="%s%d"><v>%d</v></c>`, xlsxColName(i+1), rowNum, v)
		}
		sheet.WriteString(`</row>`)
	}
	for i, b := range order {
		writeZoneRow(i+2, b.label, [5]int{b.total, b.low, b.dep, b.near, b.exp})
	}
	writeZoneRow(len(order)+2, "合计", [5]int{sumTotal, sumLow, sumDep, sumNear, sumExp})
	sheet.WriteString(`</sheetData></worksheet>`)
	return sheet.String()
}

// BuildPantryXLSX emits a standards-compliant 4-sheet OpenXML .xlsx workbook using only Go stdlib:
//  1. sheetName (defaults to "全库盘点"; "采购补货与临期" for restock scope)
//  2. 采购补货 (low-stock / depleted items, with a note row when empty)
//  3. 临期与过期 (near-expiry / expired items including OpenedShelfLifeDays)
//  4. 温区汇总 (summary counts across -196°C, -80°C, -20°C, 4°C, RT)
func BuildPantryXLSX(sheetName string, rows []PantryExportRow) ([]byte, error) {
	s1Name := sanitizeSheetName(sheetName)
	if s1Name == "" || s1Name == "Pantry" {
		s1Name = "全库盘点"
	}
	restockRows := make([]PantryExportRow, 0, len(rows))
	expiryRows := make([]PantryExportRow, 0, len(rows))
	for _, r := range rows {
		if isRestockRow(r) {
			restockRows = append(restockRows, r)
		}
		if isExpiryAlertRow(r) {
			expiryRows = append(expiryRows, r)
		}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	writeEntry := func(name, content string) error {
		fw, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = fw.Write([]byte(content))
		return err
	}

	const contentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/worksheets/sheet3.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/worksheets/sheet4.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
</Types>`

	const rootRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`

	workbookXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="%s" sheetId="1" r:id="rId1"/>
    <sheet name="采购补货" sheetId="2" r:id="rId2"/>
    <sheet name="临期与过期" sheetId="3" r:id="rId3"/>
    <sheet name="温区汇总" sheetId="4" r:id="rId4"/>
  </sheets>
</workbook>`, xmlEscapeString(s1Name))

	const workbookRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/>
  <Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet3.xml"/>
  <Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet4.xml"/>
  <Relationship Id="rId5" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`

	const stylesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <fonts count="2">
    <font><sz val="11"/><name val="Calibri"/></font>
    <font><b/><sz val="11"/><name val="Calibri"/></font>
  </fonts>
  <fills count="3">
    <fill><patternFill patternType="none"/></fill>
    <fill><patternFill patternType="gray125"/></fill>
    <fill><patternFill patternType="solid"><fgColor rgb="FFF4F4F5"/></patternFill></fill>
  </fills>
  <borders count="1">
    <border><left/><right/><top/><bottom/><diagonal/></border>
  </borders>
  <cellStyleXfs count="1">
    <xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>
  </cellStyleXfs>
  <cellXfs count="2">
    <xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>
    <xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1"/>
  </cellXfs>
</styleSheet>`

	files := []struct {
		name    string
		content string
	}{
		{"[Content_Types].xml", contentTypes},
		{"_rels/.rels", rootRels},
		{"xl/workbook.xml", workbookXML},
		{"xl/_rels/workbook.xml.rels", workbookRels},
		{"xl/styles.xml", stylesXML},
		{"xl/worksheets/sheet1.xml", buildXLSXDataSheet(rows)},
		{"xl/worksheets/sheet2.xml", buildXLSXDataSheetWithEmptyNote(restockRows, "当前暂无需要采购补货的条目")},
		{"xl/worksheets/sheet3.xml", buildXLSXDataSheet(expiryRows)},
		{"xl/worksheets/sheet4.xml", buildXLSXZoneSummarySheet(rows)},
	}
	for _, f := range files {
		if err := writeEntry(f.name, f.content); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ExportPantryData generates a CSV (UTF-8 BOM), TSV, Markdown, or XLSX inventory/restock file,
// persists it via SavePantryFile or PantryExportDir when configured, and emits status/toast feedback.
func (w *Workspace) ExportPantryData(scope PantryExportScope, format string, selectedOnly bool) (filename string, data []byte, savedPath string, rowCount int, err error) {
	if w == nil {
		return "", nil, "", 0, fmt.Errorf("工作台未初始化")
	}
	asOf := w.pantryAsOfTime()
	rows := BuildPantryExportRows(w, scope, selectedOnly, asOf)
	normFmt := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(format), "."))
	switch normFmt {
	case "", "csv":
		normFmt = "csv"
	case "tsv":
		normFmt = "tsv"
	case "md", "markdown":
		normFmt = "md"
	case "xlsx":
		normFmt = "xlsx"
	default:
		return "", nil, "", 0, fmt.Errorf("不支持的储藏室导出格式：%q（支持 csv / tsv / md / xlsx）", format)
	}
	filename = PantryExportFilename(scope, normFmt, asOf)
	switch normFmt {
	case "xlsx":
		sheetName := "全库盘点"
		if scope == ExportRestock {
			sheetName = "采购补货与临期"
		}
		data, err = BuildPantryXLSX(sheetName, rows)
		if err != nil {
			w.Error = "生成 XLSX 失败：" + err.Error()
			return filename, nil, "", 0, err
		}
	case "tsv":
		data = BuildPantryTSV(rows)
	case "md":
		data = BuildPantryMarkdown(rows)
	default:
		data = BuildPantryCSV(rows)
	}
	if len(data) == 0 {
		err = fmt.Errorf("导出内容为空（0 字节）")
		w.Error = "导出失败：" + err.Error()
		return filename, nil, "", 0, err
	}

	if w.Callbacks.SavePantryFile != nil {
		savedPath, err = w.Callbacks.SavePantryFile(filename, normFmt, data)
		if err != nil {
			w.Error = "导出失败：" + err.Error()
			return filename, data, "", len(rows), err
		}
	} else if strings.TrimSpace(w.PantryExportDir) != "" {
		if mkErr := os.MkdirAll(w.PantryExportDir, 0o755); mkErr != nil {
			w.Error = "创建导出目录失败：" + mkErr.Error()
			return filename, data, "", len(rows), mkErr
		}
		target := filepath.Join(w.PantryExportDir, filename)
		if wrErr := os.WriteFile(target, data, 0o644); wrErr != nil {
			w.Error = "写入导出文件失败：" + wrErr.Error()
			return filename, data, "", len(rows), wrErr
		}
		savedPath = target
	}

	kindLabel := "全库盘点表"
	if scope == ExportRestock {
		kindLabel = "采购补货与临期清理单"
	}
	if selectedOnly && w.SelectedPantryCount() > 0 {
		kindLabel = fmt.Sprintf("所选 %d 项补货单", len(rows))
	}
	msg := fmt.Sprintf("已生成%s：%s（%d 条，%d 字节）", kindLabel, filename, len(rows), len(data))
	if savedPath != "" {
		msg = fmt.Sprintf("已导出%s至 %s（%d 条，%d 字节）", kindLabel, savedPath, len(rows), len(data))
	}
	w.Error = ""
	w.Status = msg
	if w.Callbacks.OnToast != nil {
		w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: msg})
	}
	return filename, data, savedPath, len(rows), nil
}

func extractOperatorFromNote(note string) string {
	for _, prefix := range []string{"领用人:", "领用人：", "操作人:", "操作人："} {
		if idx := strings.Index(note, prefix); idx >= 0 {
			rest := strings.TrimSpace(note[idx+len(prefix):])
			if cut := strings.IndexAny(rest, " ·|,;"); cut >= 0 {
				rest = rest[:cut]
			}
			return strings.TrimSpace(rest)
		}
	}
	return ""
}
