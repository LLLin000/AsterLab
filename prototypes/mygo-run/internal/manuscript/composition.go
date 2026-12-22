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
	ID          string
	Label       string
	Sublabel    string
	Role        string
	Repeats     int
	PlannedN    int
	TechRepeats int
	Factors     map[string]string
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
	AxisID          string
	Value           float64
	RawValue        float64
	ValueText       string
	SubText         string
	Aspect          string // "square" | "wide" | "tall"
	Topology        string // "plate" | "dish" | "rack_1d" | "cohort"
	PlateRow        int
	PlateCol0       int
	PlateCol1       int
	WellIDs         []string
	SampleLabels    []string
	SourceLabel     string
	ModuleID        string
	BandWeight      int
	LiveN           int
	DeadN           int
	Missing         bool
	Excluded        bool
	ReplicateValues []float64
}

// AlignedPanel represents one horizontal strip of cells aligned on the shared axis.
type AlignedPanel struct {
	ID        string
	Label     string
	Kind      string // "bar_quant" | "image_series" | "plate_glyphs" | "table_summary"
	ModuleID  string
	Unit      string
	DataMax   float64
	DataKind  string // "single" | "summary" | "replicates"
	Topology  string // "plate" | "dish" | "rack_1d" | "cohort"
	PlateRows int
	Caption   string
	Cells     []AlignedCell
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
	DesignFootnote    string
	FactorCols        []string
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
		out.AlignLabel = "按实验分组对齐"
		factorCols, factorMap, indNMap, techMap := extractStructuredGroupMatrix(doc)
		out.FactorCols = factorCols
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
			plannedN := indNMap[id]
			if plannedN == 0 {
				plannedN = g.IndependentN
			}
			techR := techMap[id]
			if techR == 0 {
				techR = g.TechnicalRepeats
			}
			out.AxisItems = append(out.AxisItems, AxisItem{
				ID:          id,
				Label:       lbl,
				Sublabel:    sub,
				Role:        g.Role,
				Repeats:     g.Repeats,
				PlannedN:    plannedN,
				TechRepeats: techR,
				Factors:     factorMap[id],
			})
			out.AxisIndex[id] = i
			out.AxisLabels[id] = lbl
		}
		out.DesignFootnote = buildDesignFootnote(graph)

	case len(timepoints) >= 2:
		out.AlignAxis = AxisTimepoint
		out.AlignLabel = "按时间点对齐"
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
		out.AlignLabel = "按样本泳道对齐"
		for i, s := range samples {
			out.AxisItems = append(out.AxisItems, s)
			out.AxisIndex[s.ID] = i
			out.AxisLabels[s.ID] = s.Label
		}
		out.DesignFootnote = "按独立样本/泳道纵向对齐成像与定量结果"

	case len(concs) >= 2:
		out.AlignAxis = AxisConcentration
		out.AlignLabel = "按浓度梯度对齐"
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

func isNonExperimentalGroupRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "blank", "edge_pbs", "standard", "ntc", "other":
		return true
	default:
		return false
	}
}

func buildDesignFootnote(graph *asterdoc.SciGraph) string {
	var parts []string
	minBioN, maxBioN := 0, 0
	sampleGroupCount := 0
	for _, g := range graph.Groups {
		if isNonExperimentalGroupRole(g.Role) {
			continue
		}
		sampleGroupCount++
		if g.IndependentN > 0 {
			if minBioN == 0 || g.IndependentN < minBioN {
				minBioN = g.IndependentN
			}
			if g.IndependentN > maxBioN {
				maxBioN = g.IndependentN
			}
		}
	}
	if maxBioN > 0 {
		if minBioN == maxBioN {
			parts = append(parts, fmt.Sprintf("每组 n = %d 独立生物重复", maxBioN))
		} else {
			parts = append(parts, fmt.Sprintf("各组独立生物重复 n = %d–%d", minBioN, maxBioN))
		}
	} else if graph.ExperimentalUnitIndependence == "unknown" && len(graph.BiologicalUnits) > 0 {
		parts = append(parts, "独立实验单位 n 待确认（未证实随机化/独立处理分配）")
	}
	if len(graph.Containers) > 0 && sampleGroupCount > 0 {
		c := graph.Containers[0]
		if c.SampleWells > 0 {
			wellsPerGroup := c.SampleWells / sampleGroupCount
			if wellsPerGroup > 0 {
				if minBioN > 0 && minBioN == maxBioN && wellsPerGroup%minBioN == 0 {
					techPerUnit := wellsPerGroup / minBioN
					parts = append(parts, fmt.Sprintf("%s 每组 %d 孔（每独立样本 %d 复孔）", c.Title, wellsPerGroup, techPerUnit))
				} else {
					parts = append(parts, fmt.Sprintf("%s 每组 %d 孔技术复孔", c.Title, wellsPerGroup))
				}
			}
		}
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

func extractStructuredGroupMatrix(doc *asterdoc.Document) ([]string, map[string]map[string]string, map[string]int, map[string]int) {
	var cols []string
	colSeen := map[string]bool{}
	factorsByGroup := map[string]map[string]string{}
	indNByGroup := map[string]int{}
	techByGroup := map[string]int{}
	if doc == nil {
		return nil, factorsByGroup, indNByGroup, techByGroup
	}
	for _, m := range doc.Modules {
		if m.Kind != "group_table" || m.Data == nil {
			continue
		}
		if fc, ok := m.Data["factors"].([]any); ok {
			for _, raw := range fc {
				if colName := strings.TrimSpace(fmt.Sprint(raw)); colName != "" && !colSeen[colName] {
					colSeen[colName] = true
					cols = append(cols, colName)
				}
			}
		}
		if rows, ok := m.Data["rows"].([]any); ok {
			for _, rr := range rows {
				rm, _ := rr.(map[string]any)
				if rm == nil {
					continue
				}
				gid, _ := rm["id"].(string)
				gid = strings.TrimSpace(gid)
				if gid == "" {
					continue
				}
				if n := intValue(rm["independent_n"]); n > 0 {
					indNByGroup[gid] = n
				}
				if tr := intValue(rm["technical_repeats"]); tr > 0 {
					techByGroup[gid] = tr
				}
				if rf, ok := rm["factors"].(map[string]any); ok && len(rf) > 0 {
					fm := make(map[string]string, len(rf))
					for k, v := range rf {
						k = strings.TrimSpace(k)
						if k == "" {
							continue
						}
						if !colSeen[k] {
							colSeen[k] = true
							cols = append(cols, k)
						}
						switch b := v.(type) {
						case bool:
							if b {
								fm[k] = "+"
							} else {
								fm[k] = "−"
							}
						default:
							fm[k] = strings.TrimSpace(fmt.Sprint(v))
						}
					}
					factorsByGroup[gid] = fm
				}
			}
		}
	}
	return cols, factorsByGroup, indNByGroup, techByGroup
}

func collectDistinctSamples(doc *asterdoc.Document) []AxisItem {
	seen := map[string]bool{}
	groupTitles := map[string]string{}
	for _, g := range doc.GroupList() {
		if g.ID != "" {
			groupTitles[g.ID] = g.Name
		}
	}
	for _, m := range doc.Modules {
		if m.Kind == "group" && m.ID != "" && m.Data != nil {
			if nm, ok := m.Data["name"].(string); ok && strings.TrimSpace(nm) != "" {
				groupTitles[m.ID] = strings.TrimSpace(nm)
			}
		}
	}
	var items []AxisItem
	for _, m := range doc.Modules {
		if m.Kind == "sample" && m.Data != nil {
			if sid, ok := m.Data["sample_id"].(string); ok && strings.TrimSpace(sid) != "" {
				sid = strings.TrimSpace(sid)
				if !seen[sid] {
					seen[sid] = true
					sub, _ := m.Data["group_ref"].(string)
					if lbl := groupTitles[strings.TrimSpace(sub)]; lbl != "" {
						sub = lbl
					}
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
			headingTxt := stripInlineMarkdown(strings.TrimSpace(hm[2]))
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
			note := stripInlineMarkdown(strings.TrimSpace(strings.TrimPrefix(tr, "> ")))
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
			chkText := stripInlineMarkdown(strings.TrimSpace(cm[2]))
			step.Checks = append(step.Checks, StepCheck{
				Key:     fmt.Sprintf("%s:%d", step.ID, len(step.Checks)),
				Text:    chkText,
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
				headingTxt := stripInlineMarkdown(strings.TrimSpace(hm[2]))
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
		if nm, ok := mod.Data["name"].(string); ok && strings.TrimSpace(nm) != "" {
			title = strings.TrimSpace(nm)
		}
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
			note := stripInlineMarkdown(strings.TrimSpace(strings.TrimPrefix(tr, "> ")))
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

var (
	reInlineMDTokens = regexp.MustCompile(`\*\*([^*]+)\*\*|` + "`([^`]+)`" + `|\*([^*\r\n]+)\*`)
)

func stripInlineMarkdown(s string) string {
	if s == "" {
		return ""
	}
	cleaned := reInlineMDTokens.ReplaceAllStringFunc(s, func(tok string) string {
		m := reInlineMDTokens.FindStringSubmatch(tok)
		if len(m) == 4 {
			switch {
			case m[1] != "":
				return m[1]
			case m[2] != "":
				return m[2]
			case m[3] != "":
				return m[3]
			}
		}
		return tok
	})
	cleaned = strings.ReplaceAll(cleaned, "**", "")
	cleaned = strings.ReplaceAll(cleaned, "`", "")
	return cleaned
}

func parseInlineSegments(text string) []InlineSegment {
	// Parse **bold**, `code`, and *italic* spans first so literal markdown delimiters
	// never leak into UI, then split remaining plain text on semantic tokens.
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var segs []InlineSegment
	pushSeg := func(textSeg, kind string) {
		if textSeg == "" {
			return
		}
		if kind == "plain" && len(segs) > 0 && segs[len(segs)-1].Kind == "plain" {
			segs[len(segs)-1].Text += textSeg
			return
		}
		segs = append(segs, InlineSegment{Text: textSeg, Kind: kind})
	}
	parseChunk := func(chunk string) {
		chunk = strings.ReplaceAll(chunk, "**", "")
		chunk = strings.ReplaceAll(chunk, "`", "")
		words := strings.Fields(chunk)
		if len(words) == 0 {
			if strings.TrimSpace(chunk) == "" && chunk != "" {
				pushSeg(" ", "plain")
			}
			return
		}
		if strings.HasPrefix(chunk, " ") {
			pushSeg(" ", "plain")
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
		if strings.HasSuffix(chunk, " ") {
			pushSeg(" ", "plain")
		}
	}

	pos := 0
	for _, loc := range reInlineMDTokens.FindAllStringSubmatchIndex(text, -1) {
		if loc[0] > pos {
			parseChunk(text[pos:loc[0]])
		}
		switch {
		case loc[2] >= 0 && loc[3] > loc[2]:
			if inner := strings.TrimSpace(text[loc[2]:loc[3]]); inner != "" {
				pushSeg(inner, "bold")
			}
		case loc[4] >= 0 && loc[5] > loc[4]:
			if inner := text[loc[4]:loc[5]]; inner != "" {
				pushSeg(inner, "code")
			}
		case loc[6] >= 0 && loc[7] > loc[6]:
			if inner := strings.TrimSpace(text[loc[6]:loc[7]]); inner != "" {
				pushSeg(inner, "italic")
			}
		}
		pos = loc[1]
	}
	if pos < len(text) {
		parseChunk(text[pos:])
	}
	return segs
}

var reLeadingPanelLetter = regexp.MustCompile(`^\s*[A-Z]\s*·\s*`)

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
			if sc, ok := containerByID[mod.ID]; ok && len(sc.GroupWells) > 0 && (out.AlignAxis == AxisGroup || sc.Topology == "rack_1d") {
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
		srcLbl := strings.TrimSpace(rel.Extra["source"])
		if srcLbl == "" {
			srcLbl = strings.TrimSpace(rel.Asset)
		}
		inlineCells = append(inlineCells, AlignedCell{
			AxisID:      axisID,
			SubText:     sub,
			SourceLabel: srcLbl,
			Aspect:      aspect,
			BandWeight:  bandW,
			LiveN:       liveN,
			DeadN:       deadN,
		})
	}
	if len(inlineCells) > 0 {
		capText := "各独立分组原始影像对照"
		if out.AlignAxis == AxisSample {
			capText = "每条带保留独立原始图像与来源标识（非跨泳道拼接膜图）"
		}
		imgPanel := AlignedPanel{
			ID:      "inline-image-series",
			Label:   "显微 / 条带成像对照",
			Kind:    "image_series",
			Caption: capText,
			Cells:   inlineCells,
		}
		sortAlignedPanelCellsByAxis(out, &imgPanel)
		out.AlignedPanels = append(out.AlignedPanels, imgPanel)
	}
	// Normalize sequential A ·, B ·, C · ... lettering so duplicate prefixes never occur.
	for i := range out.AlignedPanels {
		cleanLbl := strings.TrimSpace(reLeadingPanelLetter.ReplaceAllString(out.AlignedPanels[i].Label, ""))
		if cleanLbl != "" {
			out.AlignedPanels[i].Label = fmt.Sprintf("%c · %s", 'A'+i, cleanLbl)
		}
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
		for _, sub := range t.SubTargets {
			if _, ok := out.AxisIndex[sub]; ok {
				return sub
			}
		}
	}
	// Fallback: match target ID prefix/sample_id against AxisLabels
	for _, t := range rel.Targets {
		for axID, lbl := range out.AxisLabels {
			if strings.EqualFold(t.ObjectID, lbl) || strings.Contains(strings.ToLower(t.ObjectID), strings.ToLower(axID)) {
				return axID
			}
		}
	}
	return ""
}

func buildDataTableAlignedPanel(mod *asterdoc.Module, out *ManuscriptDoc) AlignedPanel {
	title, _ := mod.Data["title"].(string)
	if title == "" {
		if nm, ok := mod.Data["name"].(string); ok && strings.TrimSpace(nm) != "" {
			title = strings.TrimSpace(nm)
		}
	}
	if title == "" {
		title = mod.ID
	}
	panelUnit := ""
	hasSummaryCol := false
	if cols, ok := mod.Data["columns"].([]any); ok {
		for _, c := range cols {
			if cm, ok := c.(map[string]any); ok {
				k, _ := cm["key"].(string)
				u, _ := cm["unit"].(string)
				vk, _ := cm["value_kind"].(string)
				if vk == "number" && strings.TrimSpace(u) != "" && panelUnit == "" {
					panelUnit = strings.TrimSpace(u)
				}
				kl := strings.ToLower(k)
				if strings.Contains(kl, "mean") || strings.Contains(kl, "sd") || strings.Contains(kl, "sem") {
					hasSummaryCol = true
				}
			}
		}
	}
	panel := AlignedPanel{
		ID:       mod.ID,
		Label:    title,
		Kind:     "bar_quant",
		ModuleID: mod.ID,
		Unit:     panelUnit,
	}
	rows, _ := mod.Data["rows"].([]any)
	type groupedObs struct {
		axisID   string
		vals     []float64
		text     string
		sub      string
		missing  bool
		excluded bool
	}
	byAxis := map[string]*groupedObs{}
	var order []string
	maxVal := 0.0
	for _, r := range rows {
		rm, ok := r.(map[string]any)
		if !ok {
			continue
		}
		axisID := matchAxisID(rm, out)
		if axisID == "" {
			continue
		}
		obs, exists := byAxis[axisID]
		if !exists {
			obs = &groupedObs{axisID: axisID}
			byAxis[axisID] = obs
			order = append(order, axisID)
		}
		if excl, ok := rm["excluded"].(bool); ok && excl {
			obs.excluded = true
		}
		if stStr, _ := rm["status"].(string); strings.EqualFold(stStr, "excluded") {
			obs.excluded = true
		} else if strings.EqualFold(stStr, "missing") || strings.EqualFold(stStr, "na") {
			obs.missing = true
		}
		val, valText, okNum := extractNumericCellStatus(rm)
		if !okNum {
			obs.missing = true
			if obs.text == "" {
				obs.text = "缺失"
			}
			continue
		}
		obs.vals = append(obs.vals, val)
		obs.text = valText
		if sub, _ := rm["unit"].(string); strings.TrimSpace(sub) != "" {
			obs.sub = strings.TrimSpace(sub)
			if panel.Unit == "" {
				panel.Unit = obs.sub
			}
		}
	}
	hasReplicates := false
	for _, aid := range order {
		obs := byAxis[aid]
		if len(obs.vals) > 1 {
			hasReplicates = true
		}
		meanV := 0.0
		if len(obs.vals) > 0 {
			for _, v := range obs.vals {
				meanV += v
			}
			meanV /= float64(len(obs.vals))
			if meanV > maxVal {
				maxVal = meanV
			}
			for _, v := range obs.vals {
				if v > maxVal {
					maxVal = v
				}
			}
		}
	}
	panel.DataMax = maxVal
	switch {
	case hasReplicates:
		panel.DataKind = "replicates"
		panel.Caption = "均值柱高与真实独立重复散点（非虚拟误差线）"
	case hasSummaryCol:
		panel.DataKind = "summary"
		panel.Caption = "分组汇总值（未附原始单孔散点）"
	default:
		panel.DataKind = "single"
		panel.Caption = "单次观测值（未提供重复散点）"
	}
	for _, aid := range order {
		obs := byAxis[aid]
		meanV := 0.0
		valTxt := obs.text
		if len(obs.vals) > 0 {
			for _, v := range obs.vals {
				meanV += v
			}
			meanV /= float64(len(obs.vals))
			if len(obs.vals) > 1 {
				valTxt = strconv.FormatFloat(meanV, 'f', 3, 64)
			}
		}
		norm := 0.0
		if maxVal > 0 && !obs.missing && !obs.excluded {
			norm = meanV / maxVal
		}
		panel.Cells = append(panel.Cells, AlignedCell{
			AxisID:          obs.axisID,
			Value:           norm,
			RawValue:        meanV,
			ValueText:       valTxt,
			SubText:         obs.sub,
			ModuleID:        mod.ID,
			Missing:         obs.missing && len(obs.vals) == 0,
			Excluded:        obs.excluded,
			ReplicateValues: obs.vals,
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
		if nm, ok := mod.Data["name"].(string); ok && strings.TrimSpace(nm) != "" {
			title = strings.TrimSpace(nm)
		}
	}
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
	topo := strings.TrimSpace(sc.Topology)
	if topo == "" {
		topo = "plate"
	}
	capText := "共享处理条件 · 独立物理容器"
	if topo == "rack_1d" {
		capText = "1D 电泳泳道与样品血缘对齐"
	}
	panel := AlignedPanel{
		ID:        sc.ID + ":glyphs",
		Label:     sc.Title + " · 空间位置",
		Kind:      "plate_glyphs",
		ModuleID:  sc.ID,
		Topology:  topo,
		PlateRows: sc.Rows,
		Caption:   capText,
	}
	maxRowUsed := 3
	for _, item := range out.AxisItems {
		wells := sc.GroupWells[item.ID]
		if len(wells) == 0 {
			continue
		}
		sorted := append([]string(nil), wells...)
		sort.SliceStable(sorted, func(i, j int) bool {
			ri, ci := parseWellCoord(sorted[i])
			rj, cj := parseWellCoord(sorted[j])
			if ri != rj {
				return ri < rj
			}
			if ci != cj {
				return ci < cj
			}
			return sorted[i] < sorted[j]
		})
		var sampleNames []string
		for _, w := range sorted {
			if sn := strings.TrimSpace(sc.SampleByWell[w]); sn != "" {
				sampleNames = append(sampleNames, sn)
			}
		}
		subTxt := ""
		switch topo {
		case "dish":
			subTxt = fmt.Sprintf("%d 皿", len(sorted))
			if len(sampleNames) > 0 {
				subTxt += " · " + strings.Join(sampleNames, ", ")
			}
		case "rack_1d":
			subTxt = fmt.Sprintf("Lane %s", strings.Join(sorted, ","))
			if len(sampleNames) > 0 {
				subTxt += " · " + strings.Join(sampleNames, ", ")
			}
		default:
			if len(sorted) > 0 {
				subTxt = fmt.Sprintf("%s–%s (%d 孔)", sorted[0], sorted[len(sorted)-1], len(sorted))
			}
		}
		r0, c0 := parseWellCoord(sorted[0])
		_, c1 := parseWellCoord(sorted[len(sorted)-1])
		if r0 > maxRowUsed {
			maxRowUsed = r0
		}
		panel.Cells = append(panel.Cells, AlignedCell{
			AxisID:       item.ID,
			SubText:      subTxt,
			Topology:     topo,
			PlateRow:     r0,
			PlateCol0:    c0,
			PlateCol1:    c1,
			WellIDs:      sorted,
			SampleLabels: sampleNames,
			ModuleID:     sc.ID,
		})
	}
	if panel.PlateRows < maxRowUsed+1 {
		panel.PlateRows = maxRowUsed + 1
	}
	if panel.PlateRows > 8 {
		panel.PlateRows = 8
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

func extractNumericCellStatus(rm map[string]any) (float64, string, bool) {
	for _, key := range []string{"value", "mean", "od", "ratio", "reading"} {
		if raw, exists := rm[key]; exists && raw != nil {
			switch v := raw.(type) {
			case float64:
				return v, strconv.FormatFloat(v, 'f', 3, 64), true
			case int:
				return float64(v), strconv.Itoa(v), true
			case string:
				tr := strings.TrimSpace(v)
				if tr == "" || strings.EqualFold(tr, "na") || strings.EqualFold(tr, "null") {
					return 0, "缺失", false
				}
				if f, err := strconv.ParseFloat(tr, 64); err == nil {
					return f, tr, true
				}
			}
		}
	}
	return 0, "", false
}

func extractNumericCell(rm map[string]any) (float64, string) {
	v, t, _ := extractNumericCellStatus(rm)
	return v, t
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
	if well == "" {
		return 0, 0
	}
	if idx, err := strconv.Atoi(well); err == nil && idx >= 1 {
		return 0, idx - 1
	}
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
			buf = append(buf, stripInlineMarkdown(tr))
		}
	}
	return strings.Join(buf, " ")
}
