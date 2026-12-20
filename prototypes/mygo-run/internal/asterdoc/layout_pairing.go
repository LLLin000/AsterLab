package asterdoc

import (
	"fmt"
	"math"
	"strings"

	"gopkg.in/yaml.v3"
)

const layoutFullDirectiveLine = "# @layout: full"

func moduleDirectivePrefix(key string) string {
	return "# @" + strings.ToLower(strings.TrimSpace(key)) + ":"
}

func moduleDirectiveValue(body, key string) string {
	pref := moduleDirectivePrefix(key)
	for _, ln := range strings.Split(body, "\n") {
		tr := strings.TrimSpace(ln)
		if strings.HasPrefix(strings.ToLower(tr), pref) {
			return strings.TrimSpace(tr[len(pref):])
		}
	}
	return ""
}

func isModuleDirectiveLine(ln string) bool {
	tr := strings.TrimSpace(ln)
	return strings.HasPrefix(tr, "# @") && strings.Contains(tr, ":")
}

// leadingModuleDirectives collects every `# @key: value` directive line in body
// as a newline-terminated prefix so UpdateModule rewrites never drop them.
func leadingModuleDirectives(body string) string {
	var b strings.Builder
	for _, ln := range strings.Split(body, "\n") {
		tr := strings.TrimSpace(ln)
		if isModuleDirectiveLine(tr) {
			b.WriteString(tr)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func stripModuleDirective(body, key string) string {
	pref := moduleDirectivePrefix(key)
	lines := strings.SplitAfter(body, "\n")
	var kept []string
	for _, ln := range lines {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(ln)), pref) {
			continue
		}
		kept = append(kept, ln)
	}
	return strings.Join(kept, "")
}

func parseDirectiveLines(lines []string) map[string]string {
	out := map[string]string{}
	for _, ln := range lines {
		tr := strings.TrimSpace(ln)
		if !strings.HasPrefix(tr, "# @") {
			continue
		}
		rest := tr[len("# @"):]
		colon := strings.IndexByte(rest, ':')
		if colon <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(rest[:colon]))
		v := strings.TrimSpace(rest[colon+1:])
		if k != "" {
			out[k] = v
		}
	}
	return out
}

func leadingSpaces(line string) string {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return line[:i]
}

// findStepBlockItemLine locates the 0-based line index of the `- ...` YAML sequence item
// inside a step@1 body whose mapping contains `id: <blockID>`, along with its indentation.
func findStepBlockItemLine(stepBody, blockID string) (itemIdx int, indent string, ok bool) {
	if strings.TrimSpace(stepBody) == "" || strings.TrimSpace(blockID) == "" {
		return 0, "", false
	}
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(stepBody), &root); err != nil {
		return 0, "", false
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 {
		return 0, "", false
	}
	stepMap := root.Content[0]
	if stepMap.Kind != yaml.MappingNode {
		return 0, "", false
	}
	var blocksSeq *yaml.Node
	for i := 0; i+1 < len(stepMap.Content); i += 2 {
		if stepMap.Content[i].Value == "blocks" && stepMap.Content[i+1].Kind == yaml.SequenceNode {
			blocksSeq = stepMap.Content[i+1]
			break
		}
	}
	if blocksSeq == nil {
		return 0, "", false
	}
	lines := strings.SplitAfter(stepBody, "\n")
	for _, item := range blocksSeq.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		matched := false
		for i := 0; i+1 < len(item.Content); i += 2 {
			if item.Content[i].Value == "id" && strings.TrimSpace(item.Content[i+1].Value) == blockID {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		idx := item.Line - 1
		if idx < 0 || idx >= len(lines) {
			return 0, "", false
		}
		// If the YAML list marker `-` is on the immediately preceding line, attach comments above `-`.
		if !strings.HasPrefix(strings.TrimSpace(lines[idx]), "-") && idx > 0 && strings.TrimSpace(lines[idx-1]) == "-" {
			idx--
		}
		return idx, leadingSpaces(lines[idx]), true
	}
	return 0, "", false
}

// SetModuleDirectiveInSource sets or clears `# @<key>: <value>` on either a top-level
// module fence or a step-nested block inside `step@1.blocks[]` without touching validated
// AsterML YAML keys. Comment indentation preserves valid YAML and round-trips through Parse.
func SetModuleDirectiveInSource(source, moduleID, key, value string) (string, error) {
	k := strings.TrimSpace(key)
	if k == "" {
		return "", fmt.Errorf("directive key is empty")
	}
	doc, err := Parse(source)
	if err != nil {
		return "", err
	}
	for _, m := range doc.Modules {
		if m.ID != moduleID {
			continue
		}
		cleaned := strings.TrimLeft(stripModuleDirective(m.Body, k), "\r\n")
		nextBody := cleaned
		if strings.TrimSpace(value) != "" {
			nextBody = fmt.Sprintf("# @%s: %s\n%s", k, strings.TrimSpace(value), cleaned)
		}
		nextSrc := source[:m.Start] + nextBody + source[m.End:]
		if _, err := Parse(nextSrc); err != nil {
			return "", err
		}
		return nextSrc, nil
	}
	pref := moduleDirectivePrefix(k)
	for _, m := range doc.Modules {
		if m.Kind != "step" {
			continue
		}
		itemIdx, indent, ok := findStepBlockItemLine(m.Body, moduleID)
		if !ok {
			continue
		}
		lines := strings.SplitAfter(m.Body, "\n")
		commentStart := itemIdx
		for commentStart > 0 && strings.HasPrefix(strings.TrimSpace(lines[commentStart-1]), "#") {
			commentStart--
		}
		var header strings.Builder
		for i := commentStart; i < itemIdx; i++ {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(lines[i])), pref) {
				continue
			}
			header.WriteString(lines[i])
		}
		if strings.TrimSpace(value) != "" {
			header.WriteString(fmt.Sprintf("%s# @%s: %s\n", indent, k, strings.TrimSpace(value)))
		}
		nextBody := strings.Join(lines[:commentStart], "") + header.String() + strings.Join(lines[itemIdx:], "")
		nextSrc := source[:m.Start] + nextBody + source[m.End:]
		if _, err := Parse(nextSrc); err != nil {
			return "", err
		}
		return nextSrc, nil
	}
	return "", fmt.Errorf("module %q is not in this document", moduleID)
}

// ReadModuleDirectivesFromSource returns all `# @key: value` directives attached to either
// a top-level module fence or a step-nested block inside `step@1.blocks[]`.
func ReadModuleDirectivesFromSource(source, moduleID string) map[string]string {
	if strings.TrimSpace(source) == "" || strings.TrimSpace(moduleID) == "" {
		return nil
	}
	doc, err := Parse(source)
	if err != nil {
		return nil
	}
	for _, m := range doc.Modules {
		if m.ID == moduleID {
			var lead []string
			for _, ln := range strings.Split(m.Body, "\n") {
				tr := strings.TrimSpace(ln)
				if strings.HasPrefix(tr, "#") {
					lead = append(lead, ln)
					continue
				}
				if tr != "" {
					break
				}
			}
			return parseDirectiveLines(lead)
		}
	}
	for _, m := range doc.Modules {
		if m.Kind != "step" {
			continue
		}
		itemIdx, _, ok := findStepBlockItemLine(m.Body, moduleID)
		if !ok {
			continue
		}
		lines := strings.SplitAfter(m.Body, "\n")
		commentStart := itemIdx
		for commentStart > 0 && strings.HasPrefix(strings.TrimSpace(lines[commentStart-1]), "#") {
			commentStart--
		}
		return parseDirectiveLines(lines[commentStart:itemIdx])
	}
	return nil
}

// ReadModuleDirectiveFromSource returns the value of `# @<key>:` on a top-level or step-nested module.
func ReadModuleDirectiveFromSource(source, moduleID, key string) string {
	dirs := ReadModuleDirectivesFromSource(source, moduleID)
	if len(dirs) == 0 {
		return ""
	}
	return dirs[strings.ToLower(strings.TrimSpace(key))]
}

// SetTopLevelModuleDirectiveInSource sets or clears `# @<key>: <value>` on a top-level
// module fence or step-nested block without touching validated AsterML YAML keys.
func SetTopLevelModuleDirectiveInSource(source, moduleID, key, value string) (string, error) {
	return SetModuleDirectiveInSource(source, moduleID, key, value)
}

func findModuleByID(doc *Document, moduleID string) *Module {
	if doc == nil || moduleID == "" {
		return nil
	}
	for i := range doc.Modules {
		if doc.Modules[i].ID == moduleID {
			return &doc.Modules[i]
		}
	}
	return nil
}

func hasLayoutFullDirective(body string) bool {
	return strings.EqualFold(moduleDirectiveValue(body, "layout"), "full")
}

// ToggleTopLevelModuleFullWidthInSource persists or clears `# @layout: full` on
// a top-level module fence or step-nested block without altering any validated AsterML YAML keys.
func ToggleTopLevelModuleFullWidthInSource(source, moduleID string, full bool) (string, error) {
	val := ""
	if full {
		val = "full"
	}
	return SetModuleDirectiveInSource(source, moduleID, "layout", val)
}

// ReadModuleDensityDirective returns the persisted `# @density:` directive ("micro"|"small"|"medium"|"large"),
// defaulting to "" when unset.
func ReadModuleDensityDirective(body string) string {
	val := strings.ToLower(strings.TrimSpace(moduleDirectiveValue(body, "density")))
	switch val {
	case "micro", "small", "medium", "large":
		return val
	default:
		return ""
	}
}

// SetTopLevelModuleDensityInSource persists `# @density: <tier>` (or clears it when empty/"medium")
// on a top-level module fence or step-nested block, surviving save, Undo/Redo, and disk reload.
func SetTopLevelModuleDensityInSource(source, moduleID, density string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(density))
	if norm == "medium" || norm == "auto" {
		norm = ""
	}
	switch norm {
	case "", "micro", "small", "large":
	default:
		return "", fmt.Errorf("unsupported density %q", density)
	}
	return SetModuleDirectiveInSource(source, moduleID, "density", norm)
}

// isPairableModuleKind reports whether a top-level module kind can participate in
// automatic rectangular twin pairing.
func isPairableModuleKind(kind string) bool {
	switch kind {
	case "timer", "calculator", "group_table", "plate", "figure", "param_table", "attachment":
		return true
	default:
		return false
	}
}

func pairClassForSegment(vs visualFlowSeg) string {
	if vs.isStepHeader {
		return ""
	}
	switch vs.seg.Kind {
	case SegmentEmbed:
		return "media"
	case SegmentModule:
		if vs.seg.Module == nil {
			return ""
		}
		switch vs.seg.Module.Kind {
		case "timer", "calculator", "group_table", "plate", "param_table", "attachment":
			return vs.seg.Module.Kind
		case "figure":
			return "media"
		}
	}
	return ""
}

func segmentHasFullLayoutOptOut(vs visualFlowSeg) bool {
	if vs.seg.Kind == SegmentModule && vs.seg.Module != nil {
		return hasLayoutFullDirective(vs.seg.Module.Body)
	}
	return false
}

func figureDataHasGraphic(data map[string]any) bool {
	src := strings.TrimSpace(textValue(data, "src"))
	if src != "" {
		return true
	}
	trimSVG := strings.TrimSpace(textValue(data, "svg"))
	isPlaceholder := trimSVG == "" || (strings.HasPrefix(trimSVG, "<svg") && strings.HasSuffix(trimSVG, "></svg>") && strings.Count(trimSVG, "<") == 2)
	return !isPlaceholder
}

type pairSegmentMetrics struct {
	minW        float32
	estH        float32
	class       string
	plateFormat int
}

func estimatePairMetrics(vs visualFlowSeg) (pairSegmentMetrics, bool) {
	cls := pairClassForSegment(vs)
	if cls == "" || segmentHasFullLayoutOptOut(vs) {
		return pairSegmentMetrics{}, false
	}
	if vs.seg.Kind == SegmentEmbed {
		return pairSegmentMetrics{minW: 300, estH: 240, class: "media"}, true
	}
	m := vs.seg.Module
	if m == nil {
		return pairSegmentMetrics{}, false
	}
	data := m.Data
	switch m.Kind {
	case "timer":
		return pairSegmentMetrics{minW: 280, estH: 54, class: "timer"}, true
	case "calculator":
		if strings.EqualFold(textValue(data, "mode"), "serial_dilution") ||
			strings.EqualFold(textValue(data, "formula"), "serial_dilution") {
			return pairSegmentMetrics{}, false
		}
		nRows := len(mapSlice(data["rows"]))
		if inN := len(mapSlice(data["inputs"])); inN > nRows {
			nRows = inN
		}
		if nRows < 1 {
			nRows = 1
		}
		return pairSegmentMetrics{
			minW:  310,
			estH:  148 + float32(nRows)*34,
			class: "calculator",
		}, true
	case "group_table":
		rows := len(mapSlice(data["rows"]))
		if rows > 8 {
			return pairSegmentMetrics{}, false
		}
		effRows := rows
		if effRows < 2 {
			effRows = 2
		}
		return pairSegmentMetrics{
			minW:  280,
			estH:  88 + float32(effRows)*36,
			class: "group_table",
		}, true
	case "plate":
		p, err := plateFromData(data)
		if err != nil {
			return pairSegmentMetrics{}, false
		}
		geom, ok := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
		if !ok {
			return pairSegmentMetrics{}, false
		}
		if p.Topology == "rack_1d" || p.Format > 96 || geom.Columns > 12 || geom.Rows > 8 {
			return pairSegmentMetrics{}, false
		}
		var minW, rowPitch float32 = 340, 46
		switch {
		case p.Format >= 48 || geom.Columns >= 8:
			minW, rowPitch = 360, 26
		case p.Format >= 24 || geom.Columns >= 6:
			minW, rowPitch = 360, 40
		case p.Format <= 6:
			minW, rowPitch = 310, 52
		}
		estH := 106 + float32(geom.Rows)*rowPitch
		if len(p.Layers) > 0 {
			estH += 36
		}
		if len(p.Groups) > 0 {
			estH += 24
		}
		return pairSegmentMetrics{minW: minW, estH: estH, class: "plate", plateFormat: p.Format}, true
	case "figure":
		if !figureDataHasGraphic(data) {
			return pairSegmentMetrics{minW: 280, estH: 86, class: "media"}, true
		}
		estH := float32(250)
		if mh, hasH := numericValue(data["max_height"]); hasH && mh >= 40 {
			estH = float32(mh) + 64
		}
		return pairSegmentMetrics{minW: 300, estH: estH, class: "media"}, true
	case "param_table":
		nRows := len(mapSlice(data["rows"]))
		if nRows > 8 {
			return pairSegmentMetrics{}, false
		}
		effRows := nRows
		if effRows < 1 {
			effRows = 1
		}
		return pairSegmentMetrics{
			minW:  300,
			estH:  88 + float32((effRows+1)/2)*58,
			class: "param_table",
		}, true
	case "attachment":
		return pairSegmentMetrics{minW: 300, estH: 150, class: "attachment"}, true
	}
	return pairSegmentMetrics{}, false
}

// canPairVisualSegments determines whether two adjacent visual segments form a
// safe, rectangular twin pair at availW (both width-fit and height-balanced <= 1.50).
func canPairVisualSegments(doc *Document, a, b visualFlowSeg, availW float32) bool {
	_ = doc
	if availW < 740 {
		return false
	}
	ma, okA := estimatePairMetrics(a)
	mb, okB := estimatePairMetrics(b)
	if !okA || !okB {
		return false
	}
	pairAllowed := false
	isPlateGroupPair := (ma.class == "group_table" && mb.class == "plate") || (ma.class == "plate" && mb.class == "group_table")
	maxPlateFmt := ma.plateFormat
	if mb.plateFormat > maxPlateFmt {
		maxPlateFmt = mb.plateFormat
	}
	switch {
	case ma.class == "timer" && mb.class == "timer":
		pairAllowed = true
	case ma.class == "calculator" && mb.class == "calculator":
		pairAllowed = true
	case isPlateGroupPair:
		if maxPlateFmt <= 24 {
			pairAllowed = availW >= 780
		} else {
			pairAllowed = availW >= 880
		}
	case ma.class == "media" && mb.class == "media":
		pairAllowed = true
	case ma.class == "param_table" && mb.class == "param_table":
		pairAllowed = true
	case (ma.class == "param_table" && mb.class == "plate") || (ma.class == "plate" && mb.class == "param_table"):
		pairAllowed = maxPlateFmt <= 24 && availW >= 780
	case (ma.class == "param_table" && mb.class == "attachment") || (ma.class == "attachment" && mb.class == "param_table"):
		pairAllowed = true
	case (ma.class == "plate" && mb.class == "attachment") || (ma.class == "attachment" && mb.class == "plate"):
		pairAllowed = maxPlateFmt <= 24 && availW >= 780
	case ma.class == "attachment" && mb.class == "attachment":
		pairAllowed = true
	}
	if !pairAllowed {
		return false
	}
	const gap = float32(12)
	if availW < ma.minW+mb.minW+gap {
		return false
	}
	maxH := float32(math.Max(float64(ma.estH), float64(mb.estH)))
	minH := float32(math.Min(float64(ma.estH), float64(mb.estH)))
	maxRatio := float32(1.50)
	if isPlateGroupPair {
		maxRatio = 2.20
	}
	if minH <= 0 || maxH/minH > maxRatio {
		return false
	}
	return true
}

// nextNonBlankVisualSegIndex returns the index of the next renderable segment after
// `afterIdx` (skipping whitespace-only prose segments rendered as nothing), or -1 if
// the immediately following segment is non-blank prose or step header, or endIdx is reached.
func nextNonBlankVisualSegIndex(visualSegs []visualFlowSeg, afterIdx, endIdx int) int {
	for idx := afterIdx + 1; idx < endIdx; idx++ {
		vs := visualSegs[idx]
		if vs.isStepHeader {
			return -1
		}
		if vs.seg.Kind == SegmentProse {
			if strings.TrimSpace(vs.seg.Text) == "" {
				continue
			}
			return -1
		}
		return idx
	}
	return -1
}
