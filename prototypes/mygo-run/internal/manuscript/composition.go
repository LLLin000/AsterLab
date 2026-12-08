package manuscript

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"asterlab-mygo-prototype/internal/asterdoc"
)

// CompositionRule classifies how a section or band is arranged by the Semantic Composition Engine.
type CompositionRule string

const (
	RuleSequence    CompositionRule = "Sequence"
	RuleParallel    CompositionRule = "Parallel"
	RuleAssociation CompositionRule = "Association"
	RuleAlignment   CompositionRule = "Alignment"
	RuleLinear      CompositionRule = "Linear"
)

// AlignmentAxis identifies the shared scientific coordinate across aligned panels.
type AlignmentAxis string

const (
	AxisNone          AlignmentAxis = ""
	AxisGroup         AlignmentAxis = "group"
	AxisTimepoint     AlignmentAxis = "timepoint"
	AxisSample        AlignmentAxis = "sample"
	AxisConcentration AlignmentAxis = "concentration"
)

// BandKind classifies a top-level composed band in a ManuscriptDoc.
type BandKind string

const (
	BandDesignIndex    BandKind = "DesignIndex"
	BandStep           BandKind = "Step"
	BandParallelBranch BandKind = "ParallelBranch"
	BandAlignedResults BandKind = "AlignedResults"
	BandLinearProse    BandKind = "LinearProse"
)

// AxisItem represents one coordinate entry along the shared alignment axis.
type AxisItem struct {
	ID       string
	Label    string
	Sublabel string
	Role     string
	Repeats  int
}

// InlineSegment represents one semantic inline span inside step prose.
// Static numeric values use Kind == "plain" (de-pilled tnum); only editable
// parameters, calculated outputs, timers, and explicit refs carry interactive styling.
type InlineSegment struct {
	Text      string
	Kind      string // "plain" | "editable" | "calc" | "timer" | "sample_ref" | "well_ref"
	TargetID  string
	SubTarget string
	AxisID    string
}

// StepCheck represents one actionable checklist item inside a step.
type StepCheck struct {
	Key     string
	Text    string
	Checked bool
}

// MarginAnnotation represents a card-free book-margin note with a left vertical hairline.
type MarginAnnotation struct {
	Text     string
	IsWarn   bool
	TargetID string
	EdgeKind EdgeKind
}

// ModuleRef wraps a read-only asterdoc.Module (and optional SciContainer) for projection.
type ModuleRef struct {
	ID        string
	Kind      string
	Title     string
	Module    *asterdoc.Module
	Container *asterdoc.SciContainer
	Data      map[string]any
	AxisID    string
	Timepoint string
	SampleIDs []string
}

// AlignedCell represents one cell aligned to a specific AxisItem column.
type AlignedCell struct {
	AxisID     string
	Value      float64
	ValueText  string
	SubText    string
	Aspect     string // "square" | "wide" | "tall"
	PlateRow   int
	PlateCol0  int
	PlateCol1  int
	WellIDs    []string
	ModuleID   string
	BandWeight int
	LiveN      int
	DeadN      int
}

// AlignedPanel represents one horizontal strip of cells aligned on the shared axis.
type AlignedPanel struct {
	ID       string
	Label    string
	Kind     string // "bar_quant" | "image_series" | "plate_glyphs" | "table_summary"
	ModuleID string
	Cells    []AlignedCell
}

// ComposedStep represents one composed experimental step in sequence.
type ComposedStep struct {
	ID              string
	Number          string
	Title           string
	Subtitle        string
	Anchor          string
	Checks          []StepCheck
	Paragraphs      [][]InlineSegment
	MarginNotes     []MarginAnnotation
	PrimaryObject   *ModuleRef
	ParallelObjects []ModuleRef
	Rule            CompositionRule
	StartOffset     int
}

// ComposedBand is one deterministic layout band in the composed manuscript.
type ComposedBand struct {
	Kind   BandKind
	Rule   CompositionRule
	Step   *ComposedStep
	Panels []AlignedPanel
}

// ManuscriptDoc is the read-only composed presentation model derived from
// asterdoc.Document + asterdoc.SciGraph. It never duplicates or mutates AsterML data.
type ManuscriptDoc struct {
	Eyebrow        string
	Title          string
	Subtitle       string
	AlignAxis      AlignmentAxis
	AlignLabel     string
	AxisItems      []AxisItem
	AxisIndex      map[string]int
	AxisLabels     map[string]string
	DesignFootnote string
	Steps             []ComposedStep
	LinearBands       []ComposedStep
	AlignedTitle      string
	AlignedPanels     []AlignedPanel
	Bands             []ComposedBand
	Conclusion        string
	Relations         []asterdoc.ResolvedRelation
	RegionCount       int // Guaranteed <= 2 content regions by default
	UnitStatus        string
	IndependentNKnown bool
}

// Compose deterministically transforms a read-only asterdoc.Document + asterdoc.SciGraph
// into a ManuscriptDoc using Sequence / Parallel / Association / Alignment / Linear rules.
// No experiment-specific IDs or hardcoding are used.
func Compose(doc *asterdoc.Document, graph *asterdoc.SciGraph) *ManuscriptDoc {
	out := &ManuscriptDoc{
		AxisIndex:   map[string]int{},
		AxisLabels:  map[string]string{},
		RegionCount: 1,
	}
	if doc == nil {
		return out
	}
	if graph == nil {
		graph = asterdoc.BuildSciGraph(doc)
	}

	fm, bodyStart, _ := asterdoc.ScanFrontmatter(doc.Source)
	extractFrontmatterMeta(fm, doc.Source[:bodyStart], out)
	if out.Title == "" {
		out.Title = extractFirstH1(doc.Source[bodyStart:])
	}
	if out.Title == "" {
		out.Title = "Untitled Manuscript"
	}

	out.Relations = asterdoc.ResolveRelations(doc)
	out.UnitStatus = graph.UnitStatus
	out.IndependentNKnown = graph.IndependentNKnown
	modByID := indexModules(doc)
	containerByID := indexContainers(graph)

	// 1. Detect shared alignment axis deterministically from SciGraph + Modules.
	detectAlignmentAxis(doc, graph, out)

	// 1b. Extract conclusion before composeSteps so composeSteps won't duplicate it into BandLinearProse.
	out.Conclusion = extractConclusion(doc.Source[bodyStart:])

	// 2. Compose ordered steps (Sequence + Association + Parallel) + top-level content.
	composeSteps(doc, graph, modByID, containerByID, out)

	// 3. Compose aligned result panels when an alignment axis exists.
	if out.AlignAxis != AxisNone && len(out.AxisItems) > 0 {
		composeAlignedPanels(doc, graph, containerByID, out)
	}

	// 4. Assemble deterministic bands (default <= 2 content regions).
	assembleBands(out)

	return out
}

func extractFrontmatterMeta(fm asterdoc.EnvelopeFrontmatter, rawFM string, out *ManuscriptDoc) {
	if strings.TrimSpace(fm.Title) != "" {
		out.Title = strings.TrimSpace(fm.Title)
	}
	if strings.TrimSpace(fm.ID) != "" {
		out.Eyebrow = strings.ToUpper(strings.TrimSpace(fm.ID))
	}
	for _, line := range strings.Split(rawFM, "\n") {
		tr := strings.TrimSpace(line)
		if strings.HasPrefix(tr, "subtitle:") {
			out.Subtitle = strings.TrimSpace(strings.TrimPrefix(tr, "subtitle:"))
		} else if strings.HasPrefix(tr, "project:") {
			proj := strings.TrimSpace(strings.TrimPrefix(tr, "project:"))
			if proj != "" && out.Eyebrow != "" {
				out.Eyebrow = out.Eyebrow + " / " + strings.ToUpper(proj)
			} else if proj != "" {
				out.Eyebrow = strings.ToUpper(proj)
			}
		} else if strings.HasPrefix(tr, "eyebrow:") {
			out.Eyebrow = strings.TrimSpace(strings.TrimPrefix(tr, "eyebrow:"))
		}
	}
}

func extractFirstH1(body string) string {
	for _, line := range strings.Split(body, "\n") {
		tr := strings.TrimSpace(line)
		if strings.HasPrefix(tr, "# ") && !strings.HasPrefix(tr, "#@") {
			return strings.TrimSpace(strings.TrimPrefix(tr, "# "))
		}
	}
	return ""
}

func indexModules(doc *asterdoc.Document) map[string]*asterdoc.Module {
	m := make(map[string]*asterdoc.Module, len(doc.Modules))
	for i := range doc.Modules {
		mod := &doc.Modules[i]
		m[mod.ID] = mod
	}
	return m
}

func indexContainers(graph *asterdoc.SciGraph) map[string]*asterdoc.SciContainer {
	m := make(map[string]*asterdoc.SciContainer, len(graph.Containers))
	for i := range graph.Containers {
		c := &graph.Containers[i]
		m[c.ID] = c
	}
	return m
}

func detectAlignmentAxis(doc *asterdoc.Document, graph *asterdoc.SciGraph, out *ManuscriptDoc) {
	// Check explicit alignment hints or axis-bearing modules without experiment-specific hardcoding.
	timepoints := collectDistinctTimepoints(doc, graph)
	samples := collectDistinctSamples(doc)
	concs := collectDistinctConcentrations(doc)

	switch {
	case len(graph.Groups) >= 2 && len(timepoints) < 2:
		out.AlignAxis = AxisGroup
		out.AlignLabel = "DESIGN · 按实验分组对齐"
		for i, g := range graph.Groups {
			id := g.ID
			if id == "" {
				id = fmt.Sprintf("g%d", i+1)
			}
			lbl := g.Name
			if lbl == "" {
				lbl = id
			}
			sub := g.Condition
			if sub == "" {
				sub = neutralizeRoleLabel(g.Role)
			}
			out.AxisItems = append(out.AxisItems, AxisItem{
				ID:       id,
				Label:    lbl,
				Sublabel: sub,
				Role:     g.Role,
				Repeats:  g.Repeats,
			})
			out.AxisIndex[id] = i
			out.AxisLabels[id] = lbl
		}
		out.DesignFootnote = buildDesignFootnote(graph)

	case len(timepoints) >= 2:
		out.AlignAxis = AxisTimepoint
		out.AlignLabel = "TIMEPOINTS · 按时间点对齐"
		for i, tp := range timepoints {
			out.AxisItems = append(out.AxisItems, AxisItem{
				ID:    tp,
				Label: tp,
			})
			out.AxisIndex[tp] = i
			out.AxisLabels[tp] = tp
		}
		out.DesignFootnote = "按时间点对齐读数、孔板与显微视野"

	case len(samples) >= 2:
		out.AlignAxis = AxisSample
		out.AlignLabel = "SAMPLES · 按样本泳道对齐"
		for i, s := range samples {
			out.AxisItems = append(out.AxisItems, s)
			out.AxisIndex[s.ID] = i
			out.AxisLabels[s.ID] = s.Label
		}
		out.DesignFootnote = "按独立样本/泳道纵向对齐成像与定量结果"

	case len(concs) >= 2:
		out.AlignAxis = AxisConcentration
		out.AlignLabel = "CONCENTRATIONS · 按浓度梯度对齐"
		for i, c := range concs {
			out.AxisItems = append(out.AxisItems, AxisItem{
				ID:    c,
				Label: c,
			})
			out.AxisIndex[c] = i
			out.AxisLabels[c] = c
		}
		out.DesignFootnote = "按浓度梯度轴对齐配液与响应读数"

	default:
		out.AlignAxis = AxisNone
		out.AlignLabel = ""
	}
}

func neutralizeRoleLabel(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "synergy", "synergistic":
		// Scientific redline: never assume synergy before CI test; use neutral "联合处理组".
		return "联合处理组"
	case "control", "vehicle":
		return "对照"
	case "treatment":
		return "处理组"
	default:
		return role
	}
}

func buildDesignFootnote(graph *asterdoc.SciGraph) string {
	var parts []string
	maxBioRep := 0
	for _, g := range graph.Groups {
		if g.Repeats > maxBioRep {
			maxBioRep = g.Repeats
		}
	}
	if maxBioRep > 0 {
		parts = append(parts, fmt.Sprintf("每组 n = %d 独立生物重复", maxBioRep))
	} else if graph.ExperimentalUnitIndependence == "unknown" && len(graph.BiologicalUnits) > 0 {
		parts = append(parts, "独立实验单位 n 待确认（未证实随机化/独立处理分配）")
	}
	if len(graph.Containers) > 0 {
		c := graph.Containers[0]
		if c.SampleWells > 0 && len(graph.Groups) > 0 {
			techPerGroup := c.SampleWells / len(graph.Groups)
			if techPerGroup > 0 {
				parts = append(parts, fmt.Sprintf("%s 每组 %d 孔技术复孔", c.Title, techPerGroup))
			}
		}
	}
	if len(graph.Containers) > 1 || len(graph.Groups) > 0 {
		parts = append(parts, "跨容器仅共享实验条件（SharedCondition），不直接等同于同一物理孔位")
	}
	return strings.Join(parts, " · ")
}

func collectDistinctTimepoints(doc *asterdoc.Document, graph *asterdoc.SciGraph) []string {
	seen := map[string]bool{}
	var list []string
	add := func(tp string) {
		tp = strings.TrimSpace(tp)
		if tp != "" && !seen[tp] {
			seen[tp] = true
			list = append(list, tp)
		}
	}
	for _, m := range doc.Modules {
		if m.Plate != nil && m.Plate.Timepoint != "" {
			add(m.Plate.Timepoint)
		}
		if m.Data != nil {
			if tp, ok := m.Data["timepoint"].(string); ok {
				add(tp)
			}
			if rows, ok := m.Data["rows"].([]any); ok {
				for _, r := range rows {
					if rm, ok := r.(map[string]any); ok {
						if tp, ok := rm["timepoint"].(string); ok {
							add(tp)
						}
					}
				}
			}
		}
	}
	for _, rel := range asterdoc.ExtractInlineRelations(doc.Source, false) {
		if rel.Timepoint != "" {
			add(rel.Timepoint)
		}
	}
	_ = graph
	sortTimepointsNatural(list)
	return list
}

var (
	reTimepointUnit = regexp.MustCompile(`(?i)^\s*(?:d|day)?\s*(\d+(?:\.\d+)?)\s*(s|sec|secs|m|min|mins|h|hr|hrs|d|day|days|w|wk|wks|week|weeks|mo|month|months|小时|分|分钟|天|日|周|月)?\s*$`)
	reTimepointPref = regexp.MustCompile(`(?i)^\s*(?:d|day|t|tp|w|wk|h|hr|时间点)[-_:\s]*(\d+(?:\.\d+)?)\s*$`)
)

type timepointSortKey struct {
	bucket  int // 0=baseline, 1=duration, 2=ordinal, 3=other
	seconds float64
	raw     string
}

func parseTimepointSortKey(tp string) timepointSortKey {
	tr := strings.TrimSpace(tp)
	low := strings.ToLower(tr)
	if low == "baseline" || low == "pre" || low == "ctrl" || low == "control" || strings.Contains(tr, "基线") || strings.Contains(tr, "对照") {
		return timepointSortKey{bucket: 0, seconds: -1, raw: low}
	}
	if m := reTimepointPref.FindStringSubmatch(tr); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			mult := 86400.0
			switch strings.ToLower(tr[:1]) {
			case "h":
				mult = 3600.0
			case "w":
				mult = 7 * 86400.0
			case "t":
				return timepointSortKey{bucket: 2, seconds: v, raw: low}
			}
			return timepointSortKey{bucket: 1, seconds: v * mult, raw: low}
		}
	}
	if m := reTimepointUnit.FindStringSubmatch(tr); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			unit := strings.ToLower(m[2])
			mult := 1.0
			hasDayPrefix := strings.HasPrefix(low, "d") || strings.HasPrefix(low, "day")
			switch unit {
			case "s", "sec", "secs":
				mult = 1
			case "m", "min", "mins", "分", "分钟":
				mult = 60
			case "h", "hr", "hrs", "小时":
				mult = 3600
			case "d", "day", "days", "天", "日":
				mult = 86400
			case "w", "wk", "wks", "week", "weeks", "周":
				mult = 7 * 86400
			case "mo", "month", "months", "月":
				mult = 30 * 86400
			case "":
				if hasDayPrefix {
					mult = 86400
				} else {
					return timepointSortKey{bucket: 2, seconds: v, raw: low}
				}
			}
			return timepointSortKey{bucket: 1, seconds: v * mult, raw: low}
		}
	}
	return timepointSortKey{bucket: 3, raw: low}
}

func sortTimepointsNatural(list []string) {
	if len(list) <= 1 {
		return
	}
	sort.SliceStable(list, func(i, j int) bool {
		ka := parseTimepointSortKey(list[i])
		kb := parseTimepointSortKey(list[j])
		if ka.bucket != kb.bucket {
			return ka.bucket < kb.bucket
		}
		if ka.seconds != kb.seconds {
			return ka.seconds < kb.seconds
		}
		return ka.raw < kb.raw
	})
}

func collectDistinctSamples(doc *asterdoc.Document) []AxisItem {
	seen := map[string]bool{}
	var items []AxisItem
	for _, m := range doc.Modules {
		if m.Kind == "sample" && m.Data != nil {
			if sid, ok := m.Data["sample_id"].(string); ok && strings.TrimSpace(sid) != "" {
				sid = strings.TrimSpace(sid)
				if !seen[sid] {
					seen[sid] = true
					sub, _ := m.Data["group_ref"].(string)
					items = append(items, AxisItem{ID: sid, Label: sid, Sublabel: sub})
				}
			} else if rows, ok := m.Data["rows"].([]any); ok {
				for _, r := range rows {
					if rm, ok := r.(map[string]any); ok {
						id, _ := rm["id"].(string)
						lbl, _ := rm["name"].(string)
						sub, _ := rm["condition"].(string)
						if id == "" {
							id = lbl
						}
						if lbl == "" {
							lbl = id
						}
						if id != "" && !seen[id] {
							seen[id] = true
							items = append(items, AxisItem{ID: id, Label: lbl, Sublabel: sub})
						}
					}
				}
			}
		}
		if m.Kind == "data_table" && m.Data != nil {
			if rows, ok := m.Data["rows"].([]any); ok {
				for _, r := range rows {
					if rm, ok := r.(map[string]any); ok {
						sid, _ := rm["sample"].(string)
						if sid != "" && !seen[sid] {
							seen[sid] = true
							sub, _ := rm["label"].(string)
							items = append(items, AxisItem{ID: sid, Label: sid, Sublabel: sub})
						}
					}
				}
			}
		}
	}
	return items
}

func collectDistinctConcentrations(doc *asterdoc.Document) []string {
	seen := map[string]bool{}
	var list []string
	for _, m := range doc.Modules {
		if m.Data == nil {
			continue
		}
		if rows, ok := m.Data["rows"].([]any); ok {
			for _, r := range rows {
				if rm, ok := r.(map[string]any); ok {
					if c, ok := rm["concentration"].(string); ok && strings.TrimSpace(c) != "" {
						c = strings.TrimSpace(c)
						if !seen[c] {
							seen[c] = true
							list = append(list, c)
						}
					}
				}
			}
		}
	}
	return list
}

var reStepDupPrefix = regexp.MustCompile(`^\s*0*(\d+)\s*(?:[.、:：\-]|\s)\s*(.+)$`)

func stripDuplicateStepPrefix(stepIndex int, title string) string {
	tr := strings.TrimSpace(title)
	if m := reStepDupPrefix.FindStringSubmatch(tr); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n == stepIndex {
			if rest := strings.TrimSpace(m[2]); rest != "" {
				return rest
			}
		}
	}
	return tr
}

var (
	reStepChkLine   = regexp.MustCompile(`^\s*-\s*\[([ xX])\]\s*(.+)$`)
	reStepBulLine   = regexp.MustCompile(`^\s*[-*]\s+(.+)$`)
	reStepOrdLine   = regexp.MustCompile(`^\s*(\d+[.)])\s+(.+)$`)
	reTableSepLine  = regexp.MustCompile(`^\s*\|?(?:\s*:?-{2,}:?\s*\|)+\s*:?-{2,}:?\s*\|?\s*$`)
	reHeadingPrefix = regexp.MustCompile(`^(#{1,6})\s+(.+)$`)
)

func appendMarkdownProseIntoStep(step *ComposedStep, text string, outTitle string, hasConclusion bool) {
	if step == nil || strings.TrimSpace(text) == "" {
		return
	}
	var paraBuf []string
	flushPara := func() {
		if len(paraBuf) == 0 {
			return
		}
		joined := strings.TrimSpace(strings.Join(paraBuf, " "))
		paraBuf = nil
		if joined != "" {
			step.Paragraphs = append(step.Paragraphs, parseInlineSegments(joined))
		}
	}
	skipConclusion := false
	for _, rawLn := range strings.Split(text, "\n") {
		tr := strings.TrimSpace(rawLn)
		if tr == "" {
			flushPara()
			continue
		}
		if strings.HasPrefix(tr, "```") || strings.HasPrefix(tr, "#@") || tr == "---" || tr == "***" {
			flushPara()
			continue
		}
		if hm := reHeadingPrefix.FindStringSubmatch(tr); hm != nil {
			flushPara()
			headingTxt := strings.TrimSpace(hm[2])
			low := strings.ToLower(headingTxt)
			if hasConclusion && (strings.Contains(low, "结论") || strings.Contains(low, "conclusion") || strings.Contains(low, "小结")) {
				skipConclusion = true
				continue
			}
			skipConclusion = false
			if len(hm[1]) == 1 && outTitle != "" && headingTxt == outTitle {
				continue
			}
			if step.Title == "" && len(step.Paragraphs) == 0 && len(step.Checks) == 0 {
				step.Title = headingTxt
			} else {
				step.Paragraphs = append(step.Paragraphs, []InlineSegment{{Text: headingTxt, Kind: "plain"}})
			}
			continue
		}
		if skipConclusion {
			continue
		}
		if strings.HasPrefix(tr, "> ") {
			flushPara()
			note := strings.TrimSpace(strings.TrimPrefix(tr, "> "))
			if note != "" {
				isWarn := strings.Contains(note, "偏差") || strings.Contains(note, "注意") ||
					strings.Contains(note, "警告") || strings.Contains(strings.ToLower(note), "warn")
				// Only add margin note here when not already present.
				exists := false
				for _, mn := range step.MarginNotes {
					if mn.Text == note {
						exists = true
						break
					}
				}
				if !exists {
					step.MarginNotes = append(step.MarginNotes, MarginAnnotation{
						Text:     note,
						IsWarn:   isWarn,
						TargetID: step.ID,
						EdgeKind: EdgeCalcDependency,
					})
				}
			}
			continue
		}
		if cm := reStepChkLine.FindStringSubmatch(tr); cm != nil {
			flushPara()
			step.Checks = append(step.Checks, StepCheck{
				Key:     fmt.Sprintf("%s:%d", step.ID, len(step.Checks)),
				Text:    strings.TrimSpace(cm[2]),
				Checked: cm[1] != " ",
			})
			continue
		}
		if bm := reStepBulLine.FindStringSubmatch(tr); bm != nil {
			flushPara()
			step.Paragraphs = append(step.Paragraphs, parseInlineSegments("• "+strings.TrimSpace(bm[1])))
			continue
		}
		if om := reStepOrdLine.FindStringSubmatch(tr); om != nil {
			flushPara()
			step.Paragraphs = append(step.Paragraphs, parseInlineSegments(om[1]+" "+strings.TrimSpace(om[2])))
			continue
		}
		if strings.HasPrefix(tr, "|") && strings.Contains(tr[1:], "|") {
			flushPara()
			if reTableSepLine.MatchString(tr) {
				continue
			}
			cells := strings.Split(strings.Trim(tr, "|"), "|")
			cleaned := make([]string, 0, len(cells))
			for _, cell := range cells {
				if c := strings.TrimSpace(cell); c != "" {
					cleaned = append(cleaned, c)
				}
			}
			if len(cleaned) > 0 {
				step.Paragraphs = append(step.Paragraphs, parseInlineSegments(strings.Join(cleaned, " · ")))
			}
			continue
		}
		paraBuf = append(paraBuf, tr)
	}
	flushPara()
}

func appendLinearSegmentToBands(
	bands *[]ComposedStep,
	seg asterdoc.DocSegment,
	containerByID map[string]*asterdoc.SciContainer,
	out *ManuscriptDoc,
	usedModules map[string]bool,
) {
	switch seg.Kind {
	case asterdoc.SegmentProse:
		if strings.TrimSpace(seg.Text) == "" {
			return
		}
		// Split prose segments on `## ` headings so each top-level section renders cleanly.
		var curHeading string
		var curOffset = seg.Start
		var curLines []string
		flushChunk := func() {
			rawChunk := strings.Join(curLines, "\n")
			curLines = nil
			if strings.TrimSpace(rawChunk) == "" && curHeading == "" {
				return
			}
			tmp := ComposedStep{
				ID:          fmt.Sprintf("linear-%d", len(*bands)+1),
				Title:       curHeading,
				Rule:        RuleLinear,
				StartOffset: curOffset,
			}
			appendMarkdownProseIntoStep(&tmp, rawChunk, out.Title, out.Conclusion != "")
			if tmp.Title == "" && len(tmp.Paragraphs) == 0 && len(tmp.Checks) == 0 && len(tmp.MarginNotes) == 0 {
				return
			}
			*bands = append(*bands, tmp)
			curHeading = ""
		}
		off := seg.Start
		for _, ln := range strings.SplitAfter(seg.Text, "\n") {
			tr := strings.TrimSpace(strings.TrimSuffix(ln, "\n"))
			if hm := reHeadingPrefix.FindStringSubmatch(tr); hm != nil {
				headingTxt := strings.TrimSpace(hm[2])
				low := strings.ToLower(headingTxt)
				if out.Conclusion != "" && (strings.Contains(low, "结论") || strings.Contains(low, "conclusion") || strings.Contains(low, "小结")) {
					flushChunk()
					return
				}
				if len(hm[1]) == 1 && out.Title != "" && headingTxt == out.Title {
					off += len(ln)
					continue
				}
				flushChunk()
				curHeading = headingTxt
				curOffset = off
				off += len(ln)
				continue
			}
			curLines = append(curLines, strings.TrimSuffix(ln, "\n"))
			off += len(ln)
		}
		flushChunk()

	case asterdoc.SegmentEmbed:
		if seg.Embed == nil {
			return
		}
		// If aligned panel already consumed this embed into AlignedPanels, avoid duplicate card; still preserve unaligned standalone images.
		if matchInlineRelationAxis(*seg.Embed, out) != "" {
			return
		}
		label := firstNonEmptyStr(seg.Embed.Note, seg.Embed.Label, seg.Embed.Asset)
		*bands = append(*bands, ComposedStep{
			ID:          fmt.Sprintf("linear-img-%d", len(*bands)+1),
			Rule:        RuleLinear,
			StartOffset: seg.Start,
			Paragraphs:  [][]InlineSegment{{{Text: fmt.Sprintf("附图：%s", label), Kind: "plain"}}},
		})

	case asterdoc.SegmentModule:
		mod := seg.Module
		if mod == nil || usedModules[mod.ID] || mod.Kind == "step" || mod.Kind == "workflow" {
			return
		}
		if mod.Kind == "group_table" && out.AlignAxis == AxisGroup {
			usedModules[mod.ID] = true
			return
		}
		usedModules[mod.ID] = true
		ref := makeModuleRef(mod, containerByID[mod.ID])
		cs := ComposedStep{
			ID:          fmt.Sprintf("linear-mod-%s", mod.ID),
			Rule:        RuleAssociation,
			StartOffset: seg.Start,
		}
		assignStepObjects(&cs, []ModuleRef{ref})
		*bands = append(*bands, cs)
	}
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func composeSteps(
	doc *asterdoc.Document,
	graph *asterdoc.SciGraph,
	modByID map[string]*asterdoc.Module,
	containerByID map[string]*asterdoc.SciContainer,
	out *ManuscriptDoc,
) {
	var stepNodes []*asterdoc.StepNode
	if graph.Steps != nil && len(graph.Steps.Roots) > 0 {
		stepNodes = graph.Steps.Roots
	}

	segs := asterdoc.SplitDocumentSegments(doc.Source, doc)
	usedModules := map[string]bool{}
	type byteSpan struct {
		start int
		end   int
	}
	stepSpans := make([]byteSpan, 0, len(stepNodes))

	for idx, sn := range stepNodes {
		stepSpans = append(stepSpans, byteSpan{start: sn.LineStart, end: sn.ScopeEnd})
		cs := ComposedStep{
			ID:          sn.ID,
			Number:      fmt.Sprintf("%02d", idx+1),
			Title:       stripDuplicateStepPrefix(idx+1, sn.Title),
			Anchor:      sn.Anchor,
			Rule:        RuleSequence,
			StartOffset: sn.LineStart,
		}
		if sn.ActionKind == asterdoc.ActionWait {
			cs.Subtitle = "Incubation / Wait"
		}

		// Render all prose/lists/tables/images inside [sn.LineEnd, sn.ScopeEnd) in exact source byte order.
		var attached []ModuleRef
		seenItems := false
		for _, seg := range segs {
			if seg.End <= sn.LineEnd || seg.Start >= sn.ScopeEnd {
				continue
			}
			switch seg.Kind {
			case asterdoc.SegmentProse:
				sliceStart := maxInt(seg.Start, sn.LineEnd)
				sliceEnd := minInt(seg.End, sn.ScopeEnd)
				if sliceEnd > sliceStart {
					appendMarkdownProseIntoStep(&cs, doc.Source[sliceStart:sliceEnd], out.Title, out.Conclusion != "")
					seenItems = true
				}
			case asterdoc.SegmentEmbed:
				if seg.Embed != nil && matchInlineRelationAxis(*seg.Embed, out) == "" {
					label := firstNonEmptyStr(seg.Embed.Note, seg.Embed.Label, seg.Embed.Asset)
					cs.Paragraphs = append(cs.Paragraphs, []InlineSegment{{Text: fmt.Sprintf("附图：%s", label), Kind: "plain"}})
				}
			case asterdoc.SegmentModule:
				if seg.Module != nil {
					mod := modByID[seg.Module.ID]
					if mod == nil {
						mod = seg.Module
					}
					if !usedModules[mod.ID] && mod.Kind != "step" && mod.Kind != "workflow" {
						usedModules[mod.ID] = true
						attached = append(attached, makeModuleRef(mod, containerByID[mod.ID]))
					}
				}
			}
		}

		if !seenItems {
			for _, item := range sn.Items {
				switch item.Kind {
				case "action":
					if item.HasCheckbox {
						cs.Checks = append(cs.Checks, StepCheck{
							Key:     fmt.Sprintf("%s:%d", sn.ID, len(cs.Checks)),
							Text:    item.Text,
							Checked: item.Checked,
						})
					} else if strings.TrimSpace(item.Text) != "" {
						cs.Paragraphs = append(cs.Paragraphs, parseInlineSegments(item.Text))
					}
				case "module":
					if mod, ok := modByID[item.ModuleID]; ok && !usedModules[mod.ID] {
						usedModules[mod.ID] = true
						attached = append(attached, makeModuleRef(mod, containerByID[mod.ID]))
					}
				}
			}
		}

		// Ensure any remaining step-scoped modules (legacy/child modules) are attached.
		for i := range doc.Modules {
			mod := &doc.Modules[i]
			if usedModules[mod.ID] || mod.Kind == "step" || mod.Kind == "workflow" || mod.Kind == "group_table" {
				continue
			}
			if mod.Start >= sn.LineStart && mod.Start <= sn.ScopeEnd {
				usedModules[mod.ID] = true
				attached = append(attached, makeModuleRef(mod, containerByID[mod.ID]))
			}
		}

		assignStepObjects(&cs, attached)
		if !seenItems {
			extractStepMarginNotes(doc, sn, &cs)
		}
		out.Steps = append(out.Steps, cs)
	}

	// Preserve all top-level prose, headings, lists, tables, images, and standalone modules outside #@ steps in exact source order.
	insideStep := func(seg asterdoc.DocSegment) bool {
		mid := seg.Start
		for _, sp := range stepSpans {
			if mid >= sp.start && mid < sp.end {
				return true
			}
		}
		return false
	}

	for _, seg := range segs {
		if seg.Kind == asterdoc.SegmentProse && len(stepSpans) > 0 {
			// Emit only parts of this prose segment outside any overlapping step span.
			cur := seg.Start
			for _, sp := range stepSpans {
				if sp.end <= cur || sp.start >= seg.End {
					continue
				}
				if sp.start > cur {
					sub := asterdoc.DocSegment{Kind: asterdoc.SegmentProse, Start: cur, End: sp.start, Text: doc.Source[cur:sp.start]}
					appendLinearSegmentToBands(&out.LinearBands, sub, containerByID, out, usedModules)
				}
				if sp.end > cur {
					cur = sp.end
				}
			}
			if cur < seg.End {
				sub := asterdoc.DocSegment{Kind: asterdoc.SegmentProse, Start: cur, End: seg.End, Text: doc.Source[cur:seg.End]}
				appendLinearSegmentToBands(&out.LinearBands, sub, containerByID, out, usedModules)
			}
			continue
		}
		if insideStep(seg) {
			continue
		}
		appendLinearSegmentToBands(&out.LinearBands, seg, containerByID, out, usedModules)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func makeModuleRef(mod *asterdoc.Module, sc *asterdoc.SciContainer) ModuleRef {
	title, _ := mod.Data["title"].(string)
	if title == "" && sc != nil {
		title = sc.Title
	}
	if title == "" {
		title = mod.ID
	}
	tp, _ := mod.Data["timepoint"].(string)
	if tp == "" && mod.Plate != nil {
		tp = mod.Plate.Timepoint
	}
	return ModuleRef{
		ID:        mod.ID,
		Kind:      mod.Kind,
		Title:     title,
		Module:    mod,
		Container: sc,
		Data:      mod.Data,
		Timepoint: tp,
	}
}

func assignStepObjects(cs *ComposedStep, attached []ModuleRef) {
	if len(attached) == 0 {
		if cs.Rule != RuleLinear {
			cs.Rule = RuleLinear
		}
		return
	}
	if len(attached) == 1 {
		cs.Rule = RuleAssociation
		obj := attached[0]
		cs.PrimaryObject = &obj
		return
	}
	// Multiple objects in one step: primary + parallel branches (<= 2 regions).
	cs.Rule = RuleParallel
	obj := attached[0]
	cs.PrimaryObject = &obj
	cs.ParallelObjects = append(cs.ParallelObjects, attached[1:]...)
}

func extractStepMarginNotes(doc *asterdoc.Document, sn *asterdoc.StepNode, cs *ComposedStep) {
	if sn.ScopeEnd <= sn.LineEnd || sn.ScopeEnd > len(doc.Source) {
		return
	}
	slice := doc.Source[sn.LineEnd:sn.ScopeEnd]
	for _, line := range strings.Split(slice, "\n") {
		tr := strings.TrimSpace(line)
		if strings.HasPrefix(tr, "> ") {
			note := strings.TrimSpace(strings.TrimPrefix(tr, "> "))
			if note == "" {
				continue
			}
			isWarn := strings.Contains(note, "偏差") || strings.Contains(note, "注意") ||
				strings.Contains(note, "警告") || strings.Contains(strings.ToLower(note), "warn")
			cs.MarginNotes = append(cs.MarginNotes, MarginAnnotation{
				Text:     note,
				IsWarn:   isWarn,
				TargetID: cs.ID,
				EdgeKind: EdgeCalcDependency,
			})
		}
	}
}

func parseInlineSegments(text string) []InlineSegment {
	// Split cleanly on `{...}` or numeric+unit tokens while keeping static numbers as plain tnum.
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	segs := make([]InlineSegment, 0, len(words))
	pushSeg := func(textSeg, kind string) {
		if kind == "plain" && len(segs) > 0 && segs[len(segs)-1].Kind == "plain" {
			segs[len(segs)-1].Text += textSeg
			return
		}
		segs = append(segs, InlineSegment{Text: textSeg, Kind: kind})
	}
	for i, w := range words {
		if i > 0 {
			pushSeg(" ", "plain")
		}
		kind := "plain"
		switch {
		case strings.HasPrefix(w, "⏱"):
			kind = "timer"
		case strings.HasPrefix(w, "=") && len(w) > 1 || strings.HasPrefix(w, "@calc"):
			kind = "calc"
		case strings.HasPrefix(w, "@sample"):
			kind = "sample_ref"
		case strings.HasPrefix(w, "@plate"):
			kind = "well_ref"
		}
		pushSeg(w, kind)
	}
	return segs
}

func composeAlignedPanels(
	doc *asterdoc.Document,
	graph *asterdoc.SciGraph,
	containerByID map[string]*asterdoc.SciContainer,
	out *ManuscriptDoc,
) {
	out.AlignedTitle = fmt.Sprintf("%02d 结果与跨模块对齐", len(out.Steps)+1)

	for i := range doc.Modules {
		mod := &doc.Modules[i]
		switch mod.Kind {
		case "data_table":
			panel := buildDataTableAlignedPanel(mod, out)
			if len(panel.Cells) > 0 {
				out.AlignedPanels = append(out.AlignedPanels, panel)
			}
		case "figure":
			panel := buildFigureAlignedPanel(mod, out)
			if len(panel.Cells) > 0 {
				out.AlignedPanels = append(out.AlignedPanels, panel)
			}
		case "plate":
			if sc, ok := containerByID[mod.ID]; ok && len(sc.GroupWells) > 0 && out.AlignAxis == AxisGroup {
				panel := buildPlateGlyphPanel(sc, out)
				if len(panel.Cells) > 0 {
					out.AlignedPanels = append(out.AlignedPanels, panel)
				}
			}
		}
	}
	// Also collect inline image series relations (`![[img.png]]{@...}`) grouped on the alignment axis.
	var inlineCells []AlignedCell
	for _, rel := range asterdoc.ExtractInlineRelations(doc.Source, false) {
		if rel.SyntaxKind != "wiki_embed" && rel.SyntaxKind != "md_image" {
			continue
		}
		axisID := matchInlineRelationAxis(rel, out)
		if axisID == "" {
			continue
		}
		aspect := rel.Extra["aspect"]
		if aspect == "" {
			aspect = "square"
		}
		bandW, _ := strconv.Atoi(rel.Extra["band"])
		liveN, _ := strconv.Atoi(rel.Extra["live"])
		deadN, _ := strconv.Atoi(rel.Extra["dead"])
		sub := rel.Note
		if sub == "" {
			sub = rel.Label
		}
		inlineCells = append(inlineCells, AlignedCell{
			AxisID:     axisID,
			SubText:    sub,
			Aspect:     aspect,
			BandWeight: bandW,
			LiveN:      liveN,
			DeadN:      deadN,
		})
	}
	if len(inlineCells) > 0 {
		imgPanel := AlignedPanel{
			ID:    "inline-image-series",
			Label: "B · 显微 / 条带成像对照",
			Kind:  "image_series",
			Cells: inlineCells,
		}
		sortAlignedPanelCellsByAxis(out, &imgPanel)
		out.AlignedPanels = append(out.AlignedPanels, imgPanel)
	}
	_ = graph
}

func matchInlineRelationAxis(rel asterdoc.InlineRelation, out *ManuscriptDoc) string {
	for _, key := range []string{rel.Timepoint, rel.Extra["group"], rel.Extra["sample"], rel.Extra["axis"]} {
		k := strings.TrimSpace(key)
		if k != "" {
			if _, ok := out.AxisIndex[k]; ok {
				return k
			}
		}
	}
	for _, t := range rel.Targets {
		if _, ok := out.AxisIndex[t.ObjectID]; ok {
			return t.ObjectID
		}
	}
	return ""
}

func buildDataTableAlignedPanel(mod *asterdoc.Module, out *ManuscriptDoc) AlignedPanel {
	title, _ := mod.Data["title"].(string)
	if title == "" {
		title = mod.ID
	}
	panel := AlignedPanel{
		ID:       mod.ID,
		Label:    title,
		Kind:     "bar_quant",
		ModuleID: mod.ID,
	}
	rows, _ := mod.Data["rows"].([]any)
	maxVal := 0.0
	type rawCell struct {
		axisID string
		val    float64
		text   string
		sub    string
	}
	var raw []rawCell
	for _, r := range rows {
		rm, ok := r.(map[string]any)
		if !ok {
			continue
		}
		axisID := matchAxisID(rm, out)
		if axisID == "" {
			continue
		}
		val, valText := extractNumericCell(rm)
		if val > maxVal {
			maxVal = val
		}
		sub, _ := rm["unit"].(string)
		raw = append(raw, rawCell{axisID: axisID, val: val, text: valText, sub: sub})
	}
	for _, rc := range raw {
		norm := rc.val
		if maxVal > 0 {
			norm = rc.val / maxVal
		}
		panel.Cells = append(panel.Cells, AlignedCell{
			AxisID:    rc.axisID,
			Value:     norm,
			ValueText: rc.text,
			SubText:   rc.sub,
			ModuleID:  mod.ID,
		})
	}
	sortAlignedPanelCellsByAxis(out, &panel)
	return panel
}

func sortAlignedPanelCellsByAxis(out *ManuscriptDoc, panel *AlignedPanel) {
	if out == nil || panel == nil || len(panel.Cells) <= 1 {
		return
	}
	sort.SliceStable(panel.Cells, func(i, j int) bool {
		idxI, okI := out.AxisIndex[panel.Cells[i].AxisID]
		idxJ, okJ := out.AxisIndex[panel.Cells[j].AxisID]
		if okI != okJ {
			return okI
		}
		return idxI < idxJ
	})
}

func buildFigureAlignedPanel(mod *asterdoc.Module, out *ManuscriptDoc) AlignedPanel {
	title, _ := mod.Data["title"].(string)
	if title == "" {
		title = mod.ID
	}
	panel := AlignedPanel{
		ID:       mod.ID,
		Label:    title,
		Kind:     "image_series",
		ModuleID: mod.ID,
	}
	rows, _ := mod.Data["panels"].([]any)
	if len(rows) == 0 {
		rows, _ = mod.Data["rows"].([]any)
	}
	for _, r := range rows {
		rm, ok := r.(map[string]any)
		if !ok {
			continue
		}
		axisID := matchAxisID(rm, out)
		if axisID == "" {
			continue
		}
		aspect, _ := rm["aspect"].(string)
		if aspect == "" {
			aspect = "square"
		}
		sub, _ := rm["caption"].(string)
		if sub == "" {
			sub, _ = rm["subtext"].(string)
		}
		bandW := intValue(rm["band_weight"])
		liveN := intValue(rm["live_n"])
		deadN := intValue(rm["dead_n"])
		panel.Cells = append(panel.Cells, AlignedCell{
			AxisID:     axisID,
			SubText:    sub,
			Aspect:     aspect,
			ModuleID:   mod.ID,
			BandWeight: bandW,
			LiveN:      liveN,
			DeadN:      deadN,
		})
	}
	return panel
}

func buildPlateGlyphPanel(sc *asterdoc.SciContainer, out *ManuscriptDoc) AlignedPanel {
	panel := AlignedPanel{
		ID:       sc.ID + ":glyphs",
		Label:    sc.Title + " · 空间位置",
		Kind:     "plate_glyphs",
		ModuleID: sc.ID,
	}
	for _, item := range out.AxisItems {
		wells := sc.GroupWells[item.ID]
		if len(wells) == 0 {
			continue
		}
		sorted := append([]string(nil), wells...)
		sort.Strings(sorted)
		r0, c0 := parseWellCoord(sorted[0])
		_, c1 := parseWellCoord(sorted[len(sorted)-1])
		panel.Cells = append(panel.Cells, AlignedCell{
			AxisID:    item.ID,
			PlateRow:  r0,
			PlateCol0: c0,
			PlateCol1: c1,
			WellIDs:   sorted,
			ModuleID:  sc.ID,
		})
	}
	return panel
}

func matchAxisID(rm map[string]any, out *ManuscriptDoc) string {
	for _, key := range []string{"axis_id", "group", "group_id", "timepoint", "sample", "concentration"} {
		if v, ok := rm[key].(string); ok {
			v = strings.TrimSpace(v)
			if _, exists := out.AxisIndex[v]; exists {
				return v
			}
		}
	}
	return ""
}

func extractNumericCell(rm map[string]any) (float64, string) {
	for _, key := range []string{"value", "mean", "od", "ratio", "reading"} {
		if raw, exists := rm[key]; exists {
			switch v := raw.(type) {
			case float64:
				return v, strconv.FormatFloat(v, 'f', 3, 64)
			case int:
				return float64(v), strconv.Itoa(v)
			case string:
				if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					return f, strings.TrimSpace(v)
				}
			}
		}
	}
	return 0, ""
}

func intValue(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case float64:
		return int(x)
	default:
		return 0
	}
}

func parseWellCoord(well string) (int, int) {
	well = strings.ToUpper(strings.TrimSpace(well))
	if len(well) < 2 {
		return 0, 0
	}
	row := int(well[0] - 'A')
	col, _ := strconv.Atoi(well[1:])
	if col > 0 {
		col--
	}
	return row, col
}

func assembleBands(out *ManuscriptDoc) {
	if out.AlignAxis != AxisNone && len(out.AxisItems) > 0 {
		out.Bands = append(out.Bands, ComposedBand{
			Kind: BandDesignIndex,
			Rule: RuleAlignment,
		})
	}
	type orderedStep struct {
		offset int
		seq    int
		step   *ComposedStep
		linear bool
	}
	var combined []orderedStep
	for i := range out.Steps {
		st := &out.Steps[i]
		combined = append(combined, orderedStep{offset: st.StartOffset, seq: len(combined), step: st, linear: false})
	}
	for i := range out.LinearBands {
		lb := &out.LinearBands[i]
		combined = append(combined, orderedStep{offset: lb.StartOffset, seq: len(combined), step: lb, linear: true})
	}
	sort.SliceStable(combined, func(i, j int) bool {
		if combined[i].offset != combined[j].offset {
			return combined[i].offset < combined[j].offset
		}
		return combined[i].seq < combined[j].seq
	})
	for _, entry := range combined {
		st := entry.step
		kind := BandStep
		if entry.linear || (st.Rule == RuleLinear && st.PrimaryObject == nil) {
			kind = BandLinearProse
		} else if st.Rule == RuleParallel {
			kind = BandParallelBranch
			out.RegionCount = 2
		} else if st.PrimaryObject != nil {
			kind = BandStep
			out.RegionCount = 2
		}
		if st.PrimaryObject != nil {
			out.RegionCount = 2
		}
		out.Bands = append(out.Bands, ComposedBand{
			Kind: kind,
			Rule: st.Rule,
			Step: st,
		})
	}
	if out.AlignAxis != AxisNone && len(out.AlignedPanels) > 0 {
		out.Bands = append(out.Bands, ComposedBand{
			Kind:   BandAlignedResults,
			Rule:   RuleAlignment,
			Panels: out.AlignedPanels,
		})
	}
	// Enforce <= 2 content regions invariant.
	if out.RegionCount > 2 {
		out.RegionCount = 2
	}
}

func extractConclusion(body string) string {
	lines := strings.Split(body, "\n")
	inConclusion := false
	var buf []string
	for _, line := range lines {
		tr := strings.TrimSpace(line)
		if strings.HasPrefix(tr, "## ") || strings.HasPrefix(tr, "# ") {
			lower := strings.ToLower(tr)
			inConclusion = strings.Contains(lower, "结论") || strings.Contains(lower, "conclusion") || strings.Contains(lower, "小结")
			continue
		}
		if inConclusion && tr != "" && !strings.HasPrefix(tr, "```") {
			buf = append(buf, tr)
		}
	}
	return strings.Join(buf, " ")
}
