package manuscript

import (
	"fmt"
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
	Steps          []ComposedStep
	AlignedTitle   string
	AlignedPanels  []AlignedPanel
	Bands          []ComposedBand
	Conclusion     string
	Relations      []asterdoc.ResolvedRelation
	RegionCount    int // Guaranteed <= 2 content regions by default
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
	modByID := indexModules(doc)
	containerByID := indexContainers(graph)

	// 1. Detect shared alignment axis deterministically from SciGraph + Modules.
	detectAlignmentAxis(doc, graph, out)

	// 2. Compose ordered steps (Sequence + Association + Parallel).
	composeSteps(doc, graph, modByID, containerByID, out)

	// 3. Compose aligned result panels when an alignment axis exists.
	if out.AlignAxis != AxisNone && len(out.AxisItems) > 0 {
		composeAlignedPanels(doc, graph, containerByID, out)
	}

	// 4. Assemble deterministic bands (default <= 2 content regions).
	assembleBands(out)

	// 5. Extract conclusion / trailing note if present.
	out.Conclusion = extractConclusion(doc.Source[bodyStart:])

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
	return list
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

func composeSteps(
	doc *asterdoc.Document,
	graph *asterdoc.SciGraph,
	modByID map[string]*asterdoc.Module,
	containerByID map[string]*asterdoc.SciContainer,
	out *ManuscriptDoc,
) {
	// If SciGraph has parsed StepTree roots, compose from them; otherwise derive from step modules.
	var stepNodes []*asterdoc.StepNode
	if graph.Steps != nil && len(graph.Steps.Roots) > 0 {
		stepNodes = graph.Steps.Roots
	}

	usedModules := map[string]bool{}
	for idx, sn := range stepNodes {
		cs := ComposedStep{
			ID:       sn.ID,
			Number:   fmt.Sprintf("%02d", idx+1),
			Title:    sn.Title,
			Anchor:   sn.Anchor,
			Rule:     RuleSequence,
		}
		if sn.ActionKind == asterdoc.ActionWait {
			cs.Subtitle = "Incubation / Wait"
		}

		var attached []ModuleRef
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
				if mod, ok := modByID[item.ModuleID]; ok {
					usedModules[mod.ID] = true
					ref := makeModuleRef(mod, containerByID[mod.ID])
					attached = append(attached, ref)
				}
			}
		}

		// Also associate any modules whose byte offset falls within this step scope.
		for i := range doc.Modules {
			mod := &doc.Modules[i]
			if usedModules[mod.ID] || mod.Kind == "step" || mod.Kind == "group_table" {
				continue
			}
			if mod.Start >= sn.LineStart && mod.Start <= sn.ScopeEnd {
				usedModules[mod.ID] = true
				attached = append(attached, makeModuleRef(mod, containerByID[mod.ID]))
			}
		}

		assignStepObjects(&cs, attached)
		extractStepMarginNotes(doc, sn, &cs)
		out.Steps = append(out.Steps, cs)
	}

	// Fallback if no StepTree nodes were parsed: build a single linear step from remaining prose/modules.
	if len(out.Steps) == 0 {
		cs := ComposedStep{
			ID:     "step-01",
			Number: "01",
			Title:  out.Title,
			Rule:   RuleLinear,
		}
		var attached []ModuleRef
		for i := range doc.Modules {
			mod := &doc.Modules[i]
			if mod.Kind == "group_table" {
				continue
			}
			attached = append(attached, makeModuleRef(mod, containerByID[mod.ID]))
		}
		assignStepObjects(&cs, attached)
		out.Steps = append(out.Steps, cs)
	}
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
	for i, w := range words {
		if i > 0 {
			segs = append(segs, InlineSegment{Text: " ", Kind: "plain"})
		}
		kind := "plain"
		switch {
		case strings.HasPrefix(w, "⏱"):
			kind = "timer"
		case strings.HasPrefix(w, "=") || strings.HasPrefix(w, "@calc"):
			kind = "calc"
		case strings.HasPrefix(w, "@sample"):
			kind = "sample_ref"
		case strings.HasPrefix(w, "@plate"):
			kind = "well_ref"
		}
		segs = append(segs, InlineSegment{Text: w, Kind: kind})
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
		out.AlignedPanels = append(out.AlignedPanels, AlignedPanel{
			ID:    "inline-image-series",
			Label: "B · 显微 / 条带成像对照",
			Kind:  "image_series",
			Cells: inlineCells,
		})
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
	return panel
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
	for i := range out.Steps {
		st := &out.Steps[i]
		kind := BandStep
		if st.Rule == RuleLinear && st.PrimaryObject == nil {
			kind = BandLinearProse
		} else if st.Rule == RuleParallel {
			kind = BandParallelBranch
			out.RegionCount = 2
		} else if st.PrimaryObject != nil {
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
