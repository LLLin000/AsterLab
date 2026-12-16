package labio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// SOPImportOptions configures deterministic SOP-to-AsterML ingestion.
type SOPImportOptions struct {
	Title        string
	DefaultStage string // defaults to "planned"
}

// SOPImportResult contains the generated AsterML document and extraction counts.
type SOPImportResult struct {
	Title        string `json:"title"`
	SourceFormat string `json:"sourceFormat"` // docx | md | txt
	AsterML      string `json:"asterml"`
	StepsCount   int    `json:"stepsCount"`
	TimersCount  int    `json:"timersCount"`
	ParamsCount  int    `json:"paramsCount"`
	ChecksCount  int    `json:"checksCount"`
}

type sopElementKind string

const (
	sopElemTitle   sopElementKind = "title"
	sopElemHeading sopElementKind = "heading"
	sopElemBullet  sopElementKind = "bullet"
	sopElemCheck   sopElementKind = "check"
	sopElemNumber  sopElementKind = "numbered"
	sopElemTable   sopElementKind = "table"
	sopElemPara    sopElementKind = "para"
)

type sopElement struct {
	kind  sopElementKind
	level int
	text  string
	done  bool
	rows  [][]string // for tables
}

type sopParam struct {
	Key   string
	Label string
	Value any
	Unit  string
	Note  string
}

type sopTimer struct {
	Title string
	Value float64
	Unit  string // s | min | h | d
}

type sopCheck struct {
	Label    string
	Blocking bool
}

type sopStep struct {
	Title  string
	Prose  []string
	Params []sopParam
	Timers []sopTimer
	Checks []sopCheck
}

var (
	reMDHeading      = regexp.MustCompile(`^(#{1,6})\s+(.+)$`)
	reMDCheckbox     = regexp.MustCompile(`^(?:[-*+]|•)\s+\[([ xX])\]\s+(.+)$`)
	reBareCheckbox   = regexp.MustCompile(`^\[([ xX])\]\s+(.+)$`)
	reMDBullet       = regexp.MustCompile(`^(?:[-*+]|•)\s+(.+)$`)
	reNumberedStep   = regexp.MustCompile(`^(\d+)[.)、]\s+(.+)$`)
	reExplicitStep   = regexp.MustCompile(`(?i)^(?:step|步骤)\s*(\d+|[一二三四五六七八九十]+)\s*[:：.\-]?\s*(.*)$`)
	reDurationExpr   = regexp.MustCompile(`(?i)\b(\d+(?:\.\d+)?)\s*(seconds?|secs?|s|minutes?|mins?|min|hours?|hrs?|hr|h|days?|d)\b|(\d+(?:\.\d+)?)\s*(秒|分钟|分|小时|天)`)
	reOvernightExpr  = regexp.MustCompile(`(?i)\bovernight\b|过夜`)
	reKeyValueLine   = regexp.MustCompile(`^([^:：\n]{2,48})\s*[:：]\s*(.+)$`)
	reQuantityInline = regexp.MustCompile(`(?i)(-?\d+(?:\.\d+)?)\s*(°C|℃|degC|Cel|mg/mL|ug/mL|µg/mL|μg/mL|ng/mL|pg/mL|ng/uL|ng/µL|g/L|mg/L|ug/L|g/mL|mol/L|mM|uM|µM|μM|nM|M|mL|uL|µL|μL|nL|L|kg|mg|ug|µg|μg|ng|g|mmol|umol|µmol|nmol|mol|cells/mL|cells/well|CFU/mL|CFU/well|CFU|U/mL|U|rpm|x\s*g|×\s*g|xg|% ?v/v|% ?w/v|%|mm|cm|um|µm|μm|nm|m|V)\b`)
	rePHExpr         = regexp.MustCompile(`(?i)\bpH\s*[:=]?\s*(\d+(?:\.\d+)?)\b`)
)

// ImportSOP deterministically parses a `.docx`, `.md`, or `.txt` SOP file without any LLM
// and converts headings, numbered steps, durations, parameters/concentrations, and
// verification items into valid editable AsterML v2.
func ImportSOP(data []byte, filenameOrFormat string, opts ...SOPImportOptions) (*SOPImportResult, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("labio: empty SOP input")
	}
	var opt SOPImportOptions
	if len(opts) > 0 {
		opt = opts[0]
	}

	format := detectSOPFormat(data, filenameOrFormat)
	var elems []sopElement
	var err error
	switch format {
	case "docx":
		elems, err = parseDocxSOPElements(data)
		if err != nil {
			return nil, err
		}
	default:
		elems = parseMarkdownTextSOPElements(string(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	}
	if len(elems) == 0 {
		return nil, errors.New("labio: no SOP content extracted")
	}

	title := strings.TrimSpace(opt.Title)
	if title == "" {
		title = inferSOPTitle(elems, filenameOrFormat)
	}
	stage := strings.TrimSpace(opt.DefaultStage)
	if stage == "" {
		stage = "planned"
	}

	steps := buildSOPSteps(elems)
	if len(steps) == 0 {
		return nil, errors.New("labio: no steps or instructions found in SOP")
	}

	asterml, timersN, paramsN, checksN, err := renderSOPAsterML(title, stage, steps)
	if err != nil {
		return nil, err
	}
	return &SOPImportResult{
		Title:        title,
		SourceFormat: format,
		AsterML:      asterml,
		StepsCount:   len(steps),
		TimersCount:  timersN,
		ParamsCount:  paramsN,
		ChecksCount:  checksN,
	}, nil
}

func detectSOPFormat(data []byte, nameOrFmt string) string {
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(filepath.Ext(nameOrFmt)), "."))
	hint := strings.ToLower(strings.TrimSpace(nameOrFmt))
	if ext == "docx" || hint == "docx" || (len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 0x03 && data[3] == 0x04) {
		return "docx"
	}
	if ext == "md" || ext == "markdown" || hint == "md" || hint == "markdown" {
		return "md"
	}
	if ext == "txt" || hint == "txt" {
		return "txt"
	}
	if strings.Contains(string(data), "# ") || strings.Contains(string(data), "## ") {
		return "md"
	}
	return "txt"
}

func inferSOPTitle(elems []sopElement, filenameOrFormat string) string {
	for _, el := range elems {
		if el.kind == sopElemTitle && strings.TrimSpace(el.text) != "" {
			return strings.TrimSpace(el.text)
		}
		if el.kind == sopElemHeading && el.level == 1 && strings.TrimSpace(el.text) != "" {
			return strings.TrimSpace(el.text)
		}
	}
	if len(elems) >= 2 && elems[0].kind == sopElemPara && looksLikeDocumentHeader(elems[0].text) {
		return strings.TrimSpace(elems[0].text)
	}
	base := strings.TrimSpace(filepath.Base(filenameOrFormat))
	if ext := filepath.Ext(base); ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	if base != "" && base != "." && base != "md" && base != "txt" && base != "docx" {
		return base
	}
	return "Imported SOP"
}

func looksLikeDocumentHeader(text string) bool {
	tr := strings.TrimSpace(text)
	if tr == "" || len([]rune(tr)) > 80 {
		return false
	}
	if strings.HasSuffix(tr, ".") || strings.HasSuffix(tr, "。") {
		return false
	}
	if reDurationExpr.MatchString(tr) || reQuantityInline.MatchString(tr) || isCheckDirective(tr) {
		return false
	}
	return true
}

func parseMarkdownTextSOPElements(raw string) []sopElement {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")

	var elems []sopElement
	var tableRows [][]string
	flushTable := func() {
		if len(tableRows) > 0 {
			elems = append(elems, sopElement{kind: sopElemTable, rows: tableRows})
			tableRows = nil
		}
	}

	inFence := false
	for _, ln := range lines {
		tr := strings.TrimSpace(ln)
		if strings.HasPrefix(tr, "```") {
			flushTable()
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if tr == "" {
			flushTable()
			continue
		}
		// Markdown pipe table row
		if strings.HasPrefix(tr, "|") && strings.Contains(tr[1:], "|") {
			if isMarkdownTableSep(tr) {
				continue
			}
			tableRows = append(tableRows, splitMarkdownPipeRow(tr))
			continue
		}
		flushTable()

		if m := reMDHeading.FindStringSubmatch(tr); len(m) == 3 {
			elems = append(elems, sopElement{
				kind:  sopElemHeading,
				level: len(m[1]),
				text:  strings.TrimSpace(m[2]),
			})
			continue
		}
		if m := reMDCheckbox.FindStringSubmatch(tr); len(m) == 3 {
			elems = append(elems, sopElement{
				kind: sopElemCheck,
				done: strings.EqualFold(m[1], "x"),
				text: strings.TrimSpace(m[2]),
			})
			continue
		}
		if m := reBareCheckbox.FindStringSubmatch(tr); len(m) == 3 {
			elems = append(elems, sopElement{
				kind: sopElemCheck,
				done: strings.EqualFold(m[1], "x"),
				text: strings.TrimSpace(m[2]),
			})
			continue
		}
		if m := reExplicitStep.FindStringSubmatch(tr); len(m) == 3 {
			lbl := strings.TrimSpace(m[2])
			if lbl == "" {
				lbl = tr
			}
			elems = append(elems, sopElement{
				kind:  sopElemHeading,
				level: 2,
				text:  lbl,
			})
			continue
		}
		if m := reNumberedStep.FindStringSubmatch(tr); len(m) == 3 {
			elems = append(elems, sopElement{
				kind: sopElemNumber,
				text: strings.TrimSpace(m[2]),
			})
			continue
		}
		if m := reMDBullet.FindStringSubmatch(tr); len(m) == 2 {
			elems = append(elems, sopElement{
				kind: sopElemBullet,
				text: strings.TrimSpace(m[1]),
			})
			continue
		}
		elems = append(elems, sopElement{
			kind: sopElemPara,
			text: tr,
		})
	}
	flushTable()
	return elems
}

func isMarkdownTableSep(tr string) bool {
	cleaned := strings.Trim(tr, "| \t")
	if cleaned == "" {
		return false
	}
	for _, r := range cleaned {
		if r != '-' && r != ':' && r != '|' && r != ' ' {
			return false
		}
	}
	return strings.Contains(cleaned, "-")
}

func splitMarkdownPipeRow(tr string) []string {
	trimmed := strings.Trim(tr, "|")
	parts := strings.Split(trimmed, "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

// --- Pure-Go OOXML word/document.xml SOP parser ---

func parseDocxSOPElements(data []byte) ([]sopElement, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("labio: open docx zip: %w", err)
	}
	var docXML []byte
	for _, f := range zr.File {
		name := strings.TrimPrefix(filepath.ToSlash(f.Name), "/")
		if name == "word/document.xml" {
			docXML, err = readZipBytes(f)
			if err != nil {
				return nil, err
			}
			break
		}
	}
	if len(docXML) == 0 {
		return nil, errors.New("labio: docx missing word/document.xml")
	}

	dec := xml.NewDecoder(bytes.NewReader(docXML))
	var elems []sopElement

	inBody := false
	inTable := false
	inTableRow := false
	inTableCell := false
	inPara := false
	inRun := false
	inText := false
	inPPr := false

	var curRows [][]string
	var curRow []string
	var curCellBuf strings.Builder
	var curParaBuf strings.Builder
	var curStyle string
	hasNumPr := false

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("labio: parse word/document.xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			local := t.Name.Local
			switch local {
			case "body":
				inBody = true
			case "tbl":
				if inBody && !inTable {
					inTable = true
					curRows = nil
				}
			case "tr":
				if inTable {
					inTableRow = true
					curRow = nil
				}
			case "tc":
				if inTableRow {
					inTableCell = true
					curCellBuf.Reset()
				}
			case "p":
				if inBody {
					inPara = true
					curParaBuf.Reset()
					curStyle = ""
					hasNumPr = false
				}
			case "pPr":
				if inPara {
					inPPr = true
				}
			case "pStyle":
				if inPPr {
					for _, attr := range t.Attr {
						if attr.Name.Local == "val" {
							curStyle = attr.Value
						}
					}
				}
			case "numPr":
				if inPPr {
					hasNumPr = true
				}
			case "r":
				if inPara {
					inRun = true
				}
			case "t":
				if inRun {
					inText = true
				}
			case "tab":
				if inRun {
					curParaBuf.WriteByte(' ')
				}
			case "br":
				if inRun {
					curParaBuf.WriteByte('\n')
				}
			}
		case xml.CharData:
			if inText {
				curParaBuf.Write(t)
			}
		case xml.EndElement:
			local := t.Name.Local
			switch local {
			case "t":
				inText = false
			case "r":
				inRun = false
			case "pPr":
				inPPr = false
			case "p":
				if inPara {
					txt := strings.TrimSpace(curParaBuf.String())
					if inTableCell {
						if txt != "" {
							if curCellBuf.Len() > 0 {
								curCellBuf.WriteByte(' ')
							}
							curCellBuf.WriteString(txt)
						}
					} else if txt != "" {
						elems = append(elems, classifyDocxParagraph(txt, curStyle, hasNumPr))
					}
					inPara = false
				}
			case "tc":
				if inTableCell {
					curRow = append(curRow, strings.TrimSpace(curCellBuf.String()))
					inTableCell = false
				}
			case "tr":
				if inTableRow {
					if !isAllEmptyCells(curRow) {
						curRows = append(curRows, curRow)
					}
					inTableRow = false
				}
			case "tbl":
				if inTable {
					if len(curRows) > 0 {
						elems = append(elems, sopElement{kind: sopElemTable, rows: curRows})
					}
					inTable = false
				}
			case "body":
				inBody = false
			}
		}
	}
	return elems, nil
}

func classifyDocxParagraph(txt, style string, hasNumPr bool) sopElement {
	ls := strings.ToLower(strings.TrimSpace(style))
	switch {
	case ls == "title":
		return sopElement{kind: sopElemTitle, text: txt}
	case strings.HasPrefix(ls, "heading") || ls == "1" || ls == "2" || ls == "3":
		lvl := 1
		for _, ch := range ls {
			if ch >= '1' && ch <= '6' {
				lvl = int(ch - '0')
				break
			}
		}
		return sopElement{kind: sopElemHeading, level: lvl, text: txt}
	}
	if m := reMDCheckbox.FindStringSubmatch(txt); len(m) == 3 {
		return sopElement{kind: sopElemCheck, done: strings.EqualFold(m[1], "x"), text: strings.TrimSpace(m[2])}
	}
	if m := reBareCheckbox.FindStringSubmatch(txt); len(m) == 3 {
		return sopElement{kind: sopElemCheck, done: strings.EqualFold(m[1], "x"), text: strings.TrimSpace(m[2])}
	}
	if m := reExplicitStep.FindStringSubmatch(txt); len(m) == 3 {
		lbl := strings.TrimSpace(m[2])
		if lbl == "" {
			lbl = txt
		}
		return sopElement{kind: sopElemHeading, level: 2, text: lbl}
	}
	if m := reNumberedStep.FindStringSubmatch(txt); len(m) == 3 {
		return sopElement{kind: sopElemNumber, text: strings.TrimSpace(m[2])}
	}
	if m := reMDBullet.FindStringSubmatch(txt); len(m) == 2 {
		return sopElement{kind: sopElemBullet, text: strings.TrimSpace(m[1])}
	}
	if hasNumPr {
		return sopElement{kind: sopElemNumber, text: txt}
	}
	return sopElement{kind: sopElemPara, text: txt}
}

// --- Deterministic Structure Extraction -> sopStep[] ---

func buildSOPSteps(elems []sopElement) []sopStep {
	var steps []*sopStep
	var current *sopStep
	ensureStep := func(title string) *sopStep {
		if current == nil {
			s := &sopStep{Title: firstNonEmptyStr(title, "Protocol Procedure")}
			steps = append(steps, s)
			current = s
		}
		return current
	}
	newStep := func(title string) *sopStep {
		s := &sopStep{Title: firstNonEmptyStr(title, fmt.Sprintf("Step %d", len(steps)+1))}
		steps = append(steps, s)
		current = s
		return s
	}

	titleConsumed := false
	for idx, el := range elems {
		if idx == 0 && el.kind == sopElemPara && !titleConsumed && len(elems) > 1 && looksLikeDocumentHeader(el.text) {
			// Skip standalone document title line before numbered/headed steps.
			if elems[1].kind == sopElemHeading || elems[1].kind == sopElemNumber {
				titleConsumed = true
				continue
			}
		}
		switch el.kind {
		case sopElemTitle:
			if !titleConsumed {
				titleConsumed = true
				continue
			}
			newStep(el.text)
		case sopElemHeading:
			if el.level == 1 && !titleConsumed && len(steps) == 0 {
				titleConsumed = true
				continue
			}
			newStep(el.text)
		case sopElemNumber:
			// Numbered top-level lines become steps if no headings exist yet or if they look like discrete procedural steps.
			s := newStep(shortenStepTitle(el.text))
			if m := reBareCheckbox.FindStringSubmatch(el.text); len(m) == 3 {
				s.Checks = append(s.Checks, sopCheck{
					Label:    strings.TrimSpace(m[2]),
					Blocking: isBlockingCheckText(m[2]),
				})
			} else if isCheckDirective(el.text) {
				s.Checks = append(s.Checks, sopCheck{
					Label:    el.text,
					Blocking: isBlockingCheckText(el.text),
				})
			} else if shortenStepTitle(el.text) != el.text {
				s.Prose = append(s.Prose, el.text)
			}
			extractInlineSignals(s, el.text)
		case sopElemCheck:
			s := ensureStep("Protocol Procedure")
			s.Checks = append(s.Checks, sopCheck{
				Label:    el.text,
				Blocking: isBlockingCheckText(el.text),
			})
		case sopElemBullet:
			s := ensureStep("Protocol Procedure")
			if m := reBareCheckbox.FindStringSubmatch(el.text); len(m) == 3 {
				s.Checks = append(s.Checks, sopCheck{
					Label:    strings.TrimSpace(m[2]),
					Blocking: isBlockingCheckText(m[2]),
				})
			} else if isCheckDirective(el.text) {
				s.Checks = append(s.Checks, sopCheck{
					Label:    el.text,
					Blocking: isBlockingCheckText(el.text),
				})
			} else {
				s.Prose = append(s.Prose, "- "+el.text)
			}
			extractInlineSignals(s, el.text)
		case sopElemTable:
			s := ensureStep("Protocol Parameters")
			s.Params = append(s.Params, extractTableParams(el.rows)...)
		case sopElemPara:
			s := ensureStep("Protocol Procedure")
			if isCheckDirective(el.text) {
				s.Checks = append(s.Checks, sopCheck{
					Label:    el.text,
					Blocking: isBlockingCheckText(el.text),
				})
			} else {
				s.Prose = append(s.Prose, el.text)
			}
			extractInlineSignals(s, el.text)
		}
	}

	out := make([]sopStep, 0, len(steps))
	for _, s := range steps {
		if s.Title == "" && len(s.Prose) == 0 && len(s.Params) == 0 && len(s.Timers) == 0 && len(s.Checks) == 0 {
			continue
		}
		s.Params = dedupeParams(s.Params)
		s.Timers = dedupeTimers(s.Timers)
		out = append(out, *s)
	}
	return out
}

func shortenStepTitle(line string) string {
	tr := strings.TrimSpace(line)
	runes := []rune(tr)
	if len(runes) <= 64 {
		return tr
	}
	for i, r := range runes {
		if i >= 12 && i <= 64 && (r == '.' || r == '。' || r == ';' || r == '；' || r == ':' || r == '：') {
			return strings.TrimSpace(string(runes[:i]))
		}
	}
	return strings.TrimSpace(string(runes[:60])) + "..."
}

func isCheckDirective(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	for _, p := range []string{"verify ", "confirm ", "check ", "ensure ", "inspect ", "qc:", "verify:", "check:", "确认", "检查", "核对", "确保", "必检"} {
		if strings.HasPrefix(low, p) {
			return true
		}
	}
	return false
}

func isBlockingCheckText(text string) bool {
	low := strings.ToLower(text)
	return strings.Contains(low, "required") || strings.Contains(low, "must") ||
		strings.Contains(low, "critical") || strings.Contains(low, "必检") ||
		strings.Contains(low, "必须") || strings.Contains(low, "verify") ||
		strings.Contains(low, "confirm")
}

func extractTableParams(rows [][]string) []sopParam {
	if len(rows) == 0 {
		return nil
	}
	startIdx := 0
	if len(rows) >= 2 && len(rows[0]) >= 2 {
		h0 := strings.ToLower(strings.TrimSpace(rows[0][0]))
		h1 := strings.ToLower(strings.TrimSpace(rows[0][1]))
		if h0 == "parameter" || h0 == "param" || h0 == "field" || h0 == "key" || h0 == "参数" || h0 == "名称" ||
			h1 == "value" || h1 == "target" || h1 == "数值" || h1 == "计划值" {
			startIdx = 1
		}
	}
	var params []sopParam
	for i := startIdx; i < len(rows); i++ {
		r := rows[i]
		if len(r) < 2 {
			continue
		}
		label := strings.TrimSpace(r[0])
		valRaw := strings.TrimSpace(r[1])
		if label == "" || valRaw == "" {
			continue
		}
		explicitUnit := ""
		note := ""
		if len(r) >= 3 {
			explicitUnit = strings.TrimSpace(r[2])
		}
		if len(r) >= 4 {
			note = strings.TrimSpace(r[3])
		}
		val, unit, extraNote := parseParamValueAndUnit(valRaw, explicitUnit)
		if extraNote != "" && note == "" {
			note = extraNote
		}
		params = append(params, sopParam{
			Key:   slugifySOPKey(label, len(params)+1),
			Label: label,
			Value: val,
			Unit:  unit,
			Note:  note,
		})
	}
	return params
}

func extractInlineSignals(step *sopStep, text string) {
	// 1. Durations -> timer@1
	for _, m := range reDurationExpr.FindAllStringSubmatch(text, -1) {
		numStr := m[1]
		unitStr := m[2]
		if numStr == "" {
			numStr = m[3]
			unitStr = m[4]
		}
		val, err := strconv.ParseFloat(numStr, 64)
		if err != nil || val <= 0 {
			continue
		}
		if u := normalizeTimeUnit(unitStr); u != "" {
			step.Timers = append(step.Timers, sopTimer{
				Title: fmt.Sprintf("%s (%s %s)", truncateRunes(step.Title, 24), strconv.FormatFloat(val, 'g', -1, 64), u),
				Value: val,
				Unit:  u,
			})
		}
	}
	if reOvernightExpr.MatchString(text) && len(step.Timers) == 0 {
		step.Timers = append(step.Timers, sopTimer{
			Title: "Overnight Incubation",
			Value: 12,
			Unit:  "h",
		})
	}

	// 2. Explicit Key: Value lines -> param_table@1
	if kv := reKeyValueLine.FindStringSubmatch(strings.TrimSpace(text)); len(kv) == 3 {
		lbl := strings.TrimSpace(kv[1])
		rhs := strings.TrimSpace(kv[2])
		lowLbl := strings.ToLower(lbl)
		if !strings.HasPrefix(lowLbl, "note") && !strings.HasPrefix(lowLbl, "warning") &&
			!strings.HasPrefix(lowLbl, "step") && !strings.HasPrefix(lowLbl, "步骤") &&
			!strings.HasPrefix(lowLbl, "http") {
			val, unit, note := parseParamValueAndUnit(rhs, "")
			if unit != "" || isNumericScalar(val) {
				step.Params = append(step.Params, sopParam{
					Key:   slugifySOPKey(lbl, len(step.Params)+1),
					Label: lbl,
					Value: val,
					Unit:  unit,
					Note:  note,
				})
				return
			}
		}
	}

	// 3. Inline physical quantities (concentrations, temperatures, centrifuge speeds, volumes)
	for _, qm := range reQuantityInline.FindAllStringSubmatch(text, -1) {
		numStr, rawUnit := qm[1], qm[2]
		val, err := strconv.ParseFloat(numStr, 64)
		if err != nil {
			continue
		}
		ucum := normalizeUCUMUnit(rawUnit)
		if ucum == "" {
			continue
		}
		// Avoid duplicating pure duration values already represented as timers.
		if isTimeUCUM(ucum) {
			continue
		}
		lbl := inferParamLabelFromUnit(ucum)
		step.Params = append(step.Params, sopParam{
			Key:   slugifySOPKey(lbl, len(step.Params)+1),
			Label: lbl,
			Value: val,
			Unit:  ucum,
		})
	}

	// 4. Inline pH
	if pm := rePHExpr.FindStringSubmatch(text); len(pm) == 2 {
		if v, err := strconv.ParseFloat(pm[1], 64); err == nil {
			step.Params = append(step.Params, sopParam{
				Key:   "ph",
				Label: "pH",
				Value: v,
				Unit:  "1",
			})
		}
	}
}

func parseParamValueAndUnit(valRaw, explicitUnit string) (any, string, string) {
	if explicitUnit != "" {
		ucum := normalizeUCUMUnit(explicitUnit)
		if f, err := strconv.ParseFloat(strings.TrimSpace(valRaw), 64); err == nil {
			if ucum != "" {
				return f, ucum, ""
			}
			return fmt.Sprintf("%s %s", valRaw, explicitUnit), "", ""
		}
		if ucum != "" {
			return valRaw, ucum, ""
		}
		return valRaw, "", explicitUnit
	}

	if qm := reQuantityInline.FindStringSubmatch(valRaw); len(qm) == 3 {
		if f, err := strconv.ParseFloat(qm[1], 64); err == nil {
			if ucum := normalizeUCUMUnit(qm[2]); ucum != "" {
				return f, ucum, ""
			}
		}
	}
	if f, err := strconv.ParseFloat(strings.TrimSpace(valRaw), 64); err == nil {
		return f, "", ""
	}
	return valRaw, "", ""
}

func isNumericScalar(v any) bool {
	switch v.(type) {
	case int, int64, float64:
		return true
	}
	return false
}

func normalizeTimeUnit(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "s", "sec", "secs", "second", "seconds", "秒":
		return "s"
	case "min", "mins", "minute", "minutes", "分钟", "分":
		return "min"
	case "h", "hr", "hrs", "hour", "hours", "小时":
		return "h"
	case "d", "day", "days", "天":
		return "d"
	default:
		return ""
	}
}

func isTimeUCUM(u string) bool {
	return u == "s" || u == "min" || u == "h" || u == "d"
}

func normalizeUCUMUnit(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "µ", "u")
	s = strings.ReplaceAll(s, "μ", "u")
	s = strings.ReplaceAll(s, "×", "x")
	low := strings.ToLower(s)
	switch low {
	case "°c", "℃", "degc", "cel":
		return "Cel"
	case "s", "sec", "secs", "second", "seconds", "秒":
		return "s"
	case "min", "mins", "minute", "minutes", "分钟":
		return "min"
	case "h", "hr", "hrs", "hour", "hours", "小时":
		return "h"
	case "d", "day", "days", "天":
		return "d"
	case "l":
		return "L"
	case "ml":
		return "mL"
	case "ul":
		return "uL"
	case "nl":
		return "nL"
	case "g":
		return "g"
	case "mg":
		return "mg"
	case "ug":
		return "ug"
	case "ng":
		return "ng"
	case "kg":
		return "kg"
	case "mol":
		return "mol"
	case "mmol":
		return "mmol"
	case "umol":
		return "umol"
	case "nmol":
		return "nmol"
	case "m":
		return "M"
	case "mol/l":
		return "mol/L"
	case "mm":
		if s == "mM" {
			return "mM"
		}
		return "mm"
	case "um":
		if s == "uM" {
			return "uM"
		}
		return "um"
	case "nm":
		if s == "nM" {
			return "nM"
		}
		return "nm"
	case "cm":
		return "cm"
	case "g/ml":
		return "g/mL"
	case "g/l":
		return "g/L"
	case "mg/ml":
		return "mg/mL"
	case "mg/l":
		return "mg/L"
	case "ug/ml":
		return "ug/mL"
	case "ng/ul":
		return "ng/uL"
	case "ug/l":
		return "ug/L"
	case "ng/ml":
		return "ng/mL"
	case "ng/l":
		return "ng/L"
	case "pg/ml":
		return "pg/mL"
	case "% w/v", "%w/v":
		return "% w/v"
	case "% v/v", "%v/v":
		return "% v/v"
	case "%":
		return "%"
	case "cells/ml":
		return "cells/mL"
	case "cells/well":
		return "cells/well"
	case "cfu":
		return "CFU"
	case "cfu/well":
		return "CFU/well"
	case "cfu/ml":
		return "CFU/mL"
	case "u":
		return "U"
	case "u/ml":
		return "U/mL"
	case "au":
		return "AU"
	case "od":
		return "OD"
	case "rpm":
		return "rpm"
	case "xg", "x g", "x  g":
		return "xg"
	case "mg/kg":
		return "mg/kg"
	case "v":
		return "V"
	case "1":
		return "1"
	}
	return ""
}

func inferParamLabelFromUnit(ucum string) string {
	switch ucum {
	case "Cel":
		return "Temperature"
	case "rpm", "xg":
		return "Centrifuge Speed"
	case "L", "mL", "uL", "nL":
		return "Volume"
	case "M", "mol/L", "mM", "uM", "nM", "mg/mL", "ug/mL", "ng/mL", "pg/mL", "ng/uL", "%", "% v/v", "% w/v":
		return "Concentration"
	case "cells/mL", "cells/well":
		return "Cell Density"
	default:
		return "Parameter"
	}
}

func slugifySOPKey(label string, idx int) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range strings.ToLower(strings.TrimSpace(label)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevUnderscore = false
		} else if !prevUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	s := strings.Trim(b.String(), "_")
	if s == "" {
		return fmt.Sprintf("param_%d", idx)
	}
	return s
}

func dedupeParams(in []sopParam) []sopParam {
	if len(in) == 0 {
		return nil
	}
	seenVal := map[string]bool{}
	usedKeys := map[string]int{}
	var out []sopParam
	for _, p := range in {
		sig := fmt.Sprintf("%s|%v|%s", p.Label, p.Value, p.Unit)
		if seenVal[sig] {
			continue
		}
		seenVal[sig] = true
		usedKeys[p.Key]++
		if usedKeys[p.Key] > 1 {
			p.Key = fmt.Sprintf("%s_%d", p.Key, usedKeys[p.Key])
		}
		out = append(out, p)
	}
	return out
}

func dedupeTimers(in []sopTimer) []sopTimer {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []sopTimer
	for _, tm := range in {
		sig := fmt.Sprintf("%g|%s", tm.Value, tm.Unit)
		if seen[sig] {
			continue
		}
		seen[sig] = true
		out = append(out, tm)
	}
	return out
}

func renderSOPAsterML(title, stage string, steps []sopStep) (string, int, int, int, error) {
	var b strings.Builder
	fm := map[string]any{
		"asterml": "2.1",
		"title":   title,
		"stage":   stage,
	}
	fmBytes, err := yaml.Marshal(fm)
	if err != nil {
		return "", 0, 0, 0, err
	}
	b.WriteString("---\n")
	b.Write(fmBytes)
	b.WriteString("---\n\n")
	fmt.Fprintf(&b, "# %s\n\n", title)

	expBlock := map[string]any{
		"kind":   "experiment",
		"id":     "exp-sop",
		"schema": 1,
		"title":  title,
		"status": stage,
	}
	if err := writeAsterlabFence(&b, expBlock); err != nil {
		return "", 0, 0, 0, err
	}

	timersTotal := 0
	paramsTotal := 0
	checksTotal := 0

	for sIdx, st := range steps {
		stepNum := sIdx + 1
		stepID := fmt.Sprintf("step-%d", stepNum)
		var blocks []map[string]any

		if len(st.Prose) > 0 {
			blocks = append(blocks, map[string]any{
				"kind":   "prose",
				"id":     fmt.Sprintf("blk-%s-prose-1", stepID),
				"schema": 1,
				"title":  "Instructions",
				"tone":   "plain",
				"body":   strings.Join(st.Prose, "\n\n"),
			})
		}

		if len(st.Params) > 0 {
			rows := make([]map[string]any, 0, len(st.Params))
			for _, p := range st.Params {
				row := map[string]any{
					"key":   p.Key,
					"label": p.Label,
					"value": p.Value,
				}
				if p.Unit != "" {
					row["unit"] = p.Unit
				}
				if p.Note != "" {
					row["note"] = p.Note
				}
				rows = append(rows, row)
			}
			blocks = append(blocks, map[string]any{
				"kind":   "param_table",
				"id":     fmt.Sprintf("blk-%s-params-1", stepID),
				"schema": 1,
				"title":  "Parameters",
				"rows":   rows,
			})
			paramsTotal += len(rows)
		}

		for tIdx, tm := range st.Timers {
			blocks = append(blocks, map[string]any{
				"kind":   "timer",
				"id":     fmt.Sprintf("blk-%s-timer-%d", stepID, tIdx+1),
				"schema": 1,
				"title":  tm.Title,
				"mode":   "countdown",
				"duration": map[string]any{
					"value": tm.Value,
					"unit":  tm.Unit,
				},
			})
			timersTotal++
		}

		if len(st.Checks) > 0 {
			items := make([]map[string]any, 0, len(st.Checks))
			for cIdx, ch := range st.Checks {
				it := map[string]any{
					"id":    fmt.Sprintf("chk-%d-%d", stepNum, cIdx+1),
					"label": ch.Label,
				}
				if ch.Blocking {
					it["blocking"] = true
				}
				items = append(items, it)
			}
			blocks = append(blocks, map[string]any{
				"kind":   "checklist",
				"id":     fmt.Sprintf("blk-%s-check-1", stepID),
				"schema": 1,
				"title":  "Check Items",
				"items":  items,
			})
			checksTotal += len(items)
		}

		if len(blocks) == 0 {
			blocks = append(blocks, map[string]any{
				"kind":   "prose",
				"id":     fmt.Sprintf("blk-%s-prose-1", stepID),
				"schema": 1,
				"title":  "Instructions",
				"tone":   "plain",
				"body":   st.Title,
			})
		}

		stepMod := map[string]any{
			"kind":      "step",
			"id":        stepID,
			"schema":    1,
			"title":     st.Title,
			"execution": "executable",
			"order":     stepNum,
			"blocks":    blocks,
		}
		if err := writeAsterlabFence(&b, stepMod); err != nil {
			return "", 0, 0, 0, err
		}
	}

	return b.String(), timersTotal, paramsTotal, checksTotal, nil
}

func writeAsterlabFence(b *strings.Builder, obj map[string]any) error {
	raw, err := yaml.Marshal(obj)
	if err != nil {
		return err
	}
	b.WriteString("```asterlab\n")
	b.Write(raw)
	b.WriteString("```\n\n")
	return nil
}
