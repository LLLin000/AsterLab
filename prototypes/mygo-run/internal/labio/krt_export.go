package labio

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// KRTCategory defines the five standard Cell Press / Nature Key Resources Table categories.
type KRTCategory string

const (
	KRTAntibodies KRTCategory = "Antibodies"
	KRTChemicals  KRTCategory = "Chemicals & Reagents"
	KRTAssays     KRTCategory = "Commercial Assays"
	KRTModels     KRTCategory = "Experimental Models"
	KRTSoftware   KRTCategory = "Software & Instruments"
)

// KRTCategories returns the five KRT categories in canonical Cell Press / Nature order.
func KRTCategories() []KRTCategory {
	return []KRTCategory{
		KRTAntibodies,
		KRTChemicals,
		KRTAssays,
		KRTModels,
		KRTSoftware,
	}
}

func krtCategoryOrder(cat KRTCategory) int {
	switch cat {
	case KRTAntibodies:
		return 0
	case KRTChemicals:
		return 1
	case KRTAssays:
		return 2
	case KRTModels:
		return 3
	case KRTSoftware:
		return 4
	default:
		return 5
	}
}

// KRTCategoryLabelZH returns the concise Chinese display label for a KRT category.
func KRTCategoryLabelZH(cat KRTCategory) string {
	switch cat {
	case KRTAntibodies:
		return "抗体"
	case KRTChemicals:
		return "化学与试剂"
	case KRTAssays:
		return "试剂盒/耗材"
	case KRTModels:
		return "实验模型"
	case KRTSoftware:
		return "软件与仪器"
	}
	raw := strings.TrimSpace(string(cat))
	switch strings.ToLower(raw) {
	case "antibody", "antibodies", "抗体":
		return "抗体"
	case "material", "materials", "biomaterial", "biomaterials", "hydrogel", "scaffold", "polymer", "材料":
		return "材料"
	case "reagent", "reagents", "chemical", "chemicals", "chemicals & reagents", "buffer", "drug", "solvent", "化学试剂", "试剂", "化学与试剂", "试剂与材料":
		return "化学与试剂"
	case "kit", "assay", "assays", "assay_kit", "commercial_assay", "commercial assays", "consumable", "consumables", "商业试剂盒", "试剂盒/耗材":
		return "试剂盒/耗材"
	case "model", "models", "organism", "animal", "cell", "cell_line", "biosample", "experimental_model", "experimental models", "实验模型":
		return "实验模型"
	case "software", "algorithm", "instrument", "equipment", "software & instruments", "软件与仪器", "软件与算法":
		return "软件与仪器"
	case "oligo", "primer", "oligonucleotide", "引物与探针":
		return "引物与探针"
	case "", "other", "unknown":
		return "其他资源"
	default:
		for _, r := range raw {
			if r >= 0x4E00 && r <= 0x9FFF {
				return raw
			}
		}
		return "其他资源"
	}
}

// KRTCategoryFromLabel maps either an English canonical category or its Chinese label back to KRTCategory.
func KRTCategoryFromLabel(label string) KRTCategory {
	s := strings.TrimSpace(label)
	switch strings.ToLower(s) {
	case strings.ToLower(string(KRTAntibodies)), "antibody", "antibodies", "抗体":
		return KRTAntibodies
	case strings.ToLower(string(KRTChemicals)), "chemical", "chemicals", "reagent", "reagents", "material", "materials", "biomaterial", "biomaterials", "化学试剂", "化学与试剂", "化学与生化试剂", "材料", "试剂与材料":
		return KRTChemicals
	case strings.ToLower(string(KRTAssays)), "assay", "assays", "kit", "assay_kit", "commercial_assay", "consumable", "consumables", "试剂盒/耗材", "商业试剂盒":
		return KRTAssays
	case strings.ToLower(string(KRTModels)), "model", "models", "organism", "animal", "cell_line", "biosample", "experimental_model", "实验模型", "实验模型（细胞/动物）":
		return KRTModels
	case strings.ToLower(string(KRTSoftware)), "software", "instrument", "equipment", "algorithm", "软件与仪器", "软件与算法":
		return KRTSoftware
	default:
		return KRTChemicals
	}
}

// KRTDocInput represents one `.asterml` document snapshot passed into KRT extraction.
type KRTDocInput struct {
	Name    string `json:"name"`
	RelPath string `json:"relPath,omitempty"`
	Source  string `json:"source"`
}

// KRTPantrySnapshot captures the relevant fields of a Pantry reagent archive entry.
type KRTPantrySnapshot struct {
	ID          string `json:"id"`
	LabelCode   string `json:"labelCode,omitempty"`
	Name        string `json:"name"`
	Vendor      string `json:"vendor,omitempty"`
	CatalogNo   string `json:"catalogNo,omitempty"`
	RRID        string `json:"rrid,omitempty"`
	LotNo       string `json:"lotNo,omitempty"`
	Category    string `json:"category,omitempty"`
	StorageTemp string `json:"storageTemp,omitempty"`
	Notes       string `json:"notes,omitempty"`
}

// KRTCageSnapshot captures one Vivarium cage snapshot for Experimental Models aggregation.
type KRTCageSnapshot struct {
	Code           string `json:"code"`
	Species        string `json:"species"`
	Strain         string `json:"strain"`
	Genotype       string `json:"genotype,omitempty"`
	Sex            string `json:"sex,omitempty"`
	AgeWeeks       string `json:"ageWeeks,omitempty"`
	Count          int    `json:"count"`
	MaleCount      int    `json:"maleCount,omitempty"`
	FemaleCount    int    `json:"femaleCount,omitempty"`
	Vendor         string `json:"vendor,omitempty"`
	CatalogNo      string `json:"catalogNo,omitempty"`
	EthicsApproval string `json:"ethicsApproval,omitempty"`
	RemovedCount   int    `json:"removedCount,omitempty"`
	RemovalReasons string `json:"removalReasons,omitempty"`
	ExperimentRef  string `json:"experimentRef,omitempty"`
}

// KRTExtractInput bundles documents, pantry reagent archives, and vivarium cage cards.
type KRTExtractInput struct {
	Docs   []KRTDocInput       `json:"docs"`
	Pantry []KRTPantrySnapshot `json:"pantry,omitempty"`
	Cages  []KRTCageSnapshot   `json:"cages,omitempty"`
}

// KRTRow is one deduplicated Key Resources Table entry.
// Empty Vendor / CatalogNo / RRID / LotNo fields are NEVER fabricated; missing critical fields
// are recorded in Missing.
type KRTRow struct {
	ID         string      `json:"id"`
	Category   KRTCategory `json:"category"`
	Name       string      `json:"name"`
	Vendor     string      `json:"vendor"`
	CatalogNo  string      `json:"catalogNo"`
	RRID       string      `json:"rrid"`
	LotNo      string      `json:"lotNo"`
	Notes      string      `json:"notes"`
	PantryID   string      `json:"pantryId,omitempty"`
	SourceDocs []string    `json:"sourceDocs,omitempty"`
	Missing    []string    `json:"missing,omitempty"`
}

// KRTResult is the complete deterministic output of ExtractKRT.
type KRTResult struct {
	Rows         []KRTRow `json:"rows"`
	MissingCount int      `json:"missingCount"`
	DocCount     int      `json:"docCount"`
}

var (
	reKRTPantryRef = regexp.MustCompile(`(?:@pantry\.|#pantry:|pantry_code:\s*)([A-Za-z0-9._-]+)`)
	reKRTCageRef   = regexp.MustCompile(`(?:@cage\.|#cage:|cage_code:\s*)([A-Za-z0-9._-]+)`)
	reKRTRRID      = regexp.MustCompile(`(?i)\bRRID\s*:\s*([A-Z]{2,6}_[A-Za-z0-9-]+)`)
	reKRTFence     = regexp.MustCompile("(?s)```asterlab\\s*\\n(.*?)\\n```")
	reKRTFront     = regexp.MustCompile("(?s)^---\\s*\\n(.*?)\\n---(?:\\s*\\n|$)")
	reKRTLotPrefix = regexp.MustCompile(`(?i)^(?:lot\s*#?\s*:?\s*|#\s*)`)
	reKRTCatSplit  = regexp.MustCompile(`[,;、，；/\n]+`)
	reKRTNonAlnum  = regexp.MustCompile(`[^a-z0-9\p{Han}]+`)
	reKRTSWHint    = regexp.MustCompile(`(?i)\b(GraphPad\s*Prism|ImageJ|Fiji|FlowJo|QuantStudio|Bio-Rad\s*ChemiDoc|ChemiDoc|SpectraMax|Cytation|Synergy\s*H1|BD\s*FACSAria|FACSAria|NanoDrop|MATLAB|RStudio|SPSS|Zeiss\s*LSM\s*\d+|Leica\s*[A-Za-z0-9-]+|Olympus\s*[A-Za-z0-9-]+|Nikon\s*[A-Za-z0-9-]+)(?:\s+v?\d+(?:\.\d+)*)?`)
)

// ExtractRRIDFromText extracts the first canonical `RRID:...` token from s, or "".
func ExtractRRIDFromText(s string) string {
	m := reKRTRRID.FindStringSubmatch(s)
	if len(m) < 2 {
		return ""
	}
	return "RRID:" + strings.ToUpper(strings.TrimSpace(m[1]))
}

// UpsertRRIDInNotes inserts or replaces an `RRID:...` token inside a free-form notes string
// while preserving all other text.
func UpsertRRIDInNotes(notes, rrid string) string {
	norm := normalizeRRID(rrid)
	trimmed := strings.TrimSpace(notes)
	if norm == "" {
		return trimmed
	}
	if reKRTRRID.MatchString(trimmed) {
		return strings.TrimSpace(reKRTRRID.ReplaceAllString(trimmed, norm))
	}
	if trimmed == "" {
		return norm
	}
	return trimmed + "; " + norm
}

// JoinCatalogRRID formats CatalogNo and RRID for compact single-column display/editing.
func JoinCatalogRRID(catalogNo, rrid string) string {
	c := strings.TrimSpace(catalogNo)
	r := normalizeRRID(rrid)
	switch {
	case c != "" && r != "":
		if strings.Contains(strings.ToUpper(c), strings.ToUpper(r)) {
			return c
		}
		return c + " / " + r
	case c != "":
		return c
	case r != "":
		return r
	default:
		return ""
	}
}

// SplitCatalogRRID splits a combined `CatalogNo / RRID` cell value back into separate fields.
func SplitCatalogRRID(raw string) (catalogNo, rrid string) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "[待补]" || s == "待补" {
		return "", ""
	}
	if m := reKRTRRID.FindStringIndex(s); m != nil {
		rrid = normalizeRRID(s[m[0]:m[1]])
		rem := strings.TrimSpace(s[:m[0]] + " " + s[m[1]:])
		rem = strings.Trim(rem, " /;,|、，；")
		catalogNo = strings.TrimSpace(rem)
		return catalogNo, rrid
	}
	return s, ""
}

// ParsePantryVendorCatalog heuristically splits a Pantry `CatalogNo` field that may follow
// AsterLab's `"Vendor CatNo"` format (e.g. `"CST #9102"` -> `"CST"`, `"#9102"`).
// Single-token values without a clear vendor prefix are returned as catalogNo only (never guessed).
func ParsePantryVendorCatalog(combined string) (vendor, catalogNo string) {
	s := strings.TrimSpace(combined)
	if s == "" {
		return "", ""
	}
	if r := ExtractRRIDFromText(s); r != "" {
		s = strings.TrimSpace(reKRTRRID.ReplaceAllString(s, ""))
		s = strings.Trim(s, " /;,|、，；")
		if s == "" {
			return "", ""
		}
	}
	parts := strings.Fields(s)
	if len(parts) < 2 {
		return "", s
	}
	last := parts[len(parts)-1]
	if looksLikeCatalogToken(last) {
		return strings.TrimSpace(strings.Join(parts[:len(parts)-1], " ")), strings.TrimSpace(last)
	}
	return "", s
}

func looksLikeCatalogToken(tok string) bool {
	t := strings.TrimPrefix(strings.TrimSpace(tok), "#")
	t = strings.TrimPrefix(strings.ToUpper(t), "CAT.")
	t = strings.TrimPrefix(t, "CAT#")
	t = strings.TrimPrefix(t, "NO.")
	if len(t) < 2 {
		return false
	}
	hasDigit := false
	for _, r := range t {
		if unicode.IsDigit(r) {
			hasDigit = true
			break
		}
	}
	return hasDigit
}

// RowMissingFields reports whether critical KRT fields are missing for r.
// Critical fields are Vendor and Identifier (CatalogNo or RRID).
func RowMissingFields(r KRTRow) (vendorMissing, idMissing bool) {
	v := strings.TrimSpace(r.Vendor)
	vendorMissing = v == "" || v == "[待补]" || v == "待补"
	c := strings.TrimSpace(r.CatalogNo)
	rr := strings.TrimSpace(r.RRID)
	hasCat := c != "" && c != "[待补]" && c != "待补"
	hasRRID := rr != "" && rr != "[待补]" && rr != "待补"
	idMissing = !hasCat && !hasRRID
	return vendorMissing, idMissing
}

// ComputeKRTMissing recomputes each row's Missing slice and returns the total missing-field count.
func ComputeKRTMissing(rows []KRTRow) int {
	total := 0
	for i := range rows {
		vm, im := RowMissingFields(rows[i])
		var missing []string
		if vm {
			missing = append(missing, "vendor")
		}
		if im {
			missing = append(missing, "catalogNo/rrid")
		}
		rows[i].Missing = missing
		total += len(missing)
	}
	return total
}

// ClassifyKRTCategory assigns a resource into one of the five standard KRT categories.
func ClassifyKRTCategory(name, rawCategory, rrid, sourceHint string) KRTCategory {
	rr := strings.ToUpper(strings.TrimSpace(rrid))
	if rr != "" {
		switch {
		case strings.Contains(rr, "AB_"):
			return KRTAntibodies
		case strings.Contains(rr, "CVCL_") || strings.Contains(rr, "IMSR_"):
			return KRTModels
		case strings.Contains(rr, "SCR_"):
			return KRTSoftware
		}
	}

	catLower := strings.ToLower(strings.TrimSpace(rawCategory))
	hintLower := strings.ToLower(strings.TrimSpace(sourceHint))
	nameLower := strings.ToLower(strings.TrimSpace(name))
	combined := catLower + " " + nameLower

	// Explicit hint from block/field source (e.g., figure instrument / software).
	if hintLower == "software" || hintLower == "instrument" || hintLower == "equipment" || hintLower == "device" {
		return KRTSoftware
	}

	// Explicit category takes priority before name heuristics.
	if catLower != "" {
		switch {
		case hasAny(catLower, "antibod", "抗体", "igg", "mab", "pab", "一抗", "二抗") || hasWordAb(catLower):
			return KRTAntibodies
		case hasAny(catLower, "assay", "kit", "reagent kit", "consumable", "试剂盒", "耗材", "elisa", "cck-8", "cck8", "qpcr mix", "mastermix", "master mix"):
			return KRTAssays
		case hasAny(catLower, "model", "cell line", "cell", "biosample", "organism", "strain", "animal", "tissue", "organoid", "细胞", "动物", "品系", "类器官", "生物样本", "样本"):
			return KRTModels
		case hasAny(catLower, "software", "instrument", "equipment", "device", "microscope", "软件", "仪器", "设备", "显微镜"):
			return KRTSoftware
		case hasAny(catLower, "chemical", "reagent", "buffer", "drug", "solvent", "化学", "试剂", "缓冲液", "药物", "溶剂"):
			return KRTChemicals
		}
	}

	// Name-based classification.
	if hasAny(nameLower, "antibody", "antibodies", "抗体", "igg", "mab", "pab", "anti-", "一抗", "二抗", "monoclonal", "polyclonal", "alexa fluor") || hasWordAb(nameLower) {
		return KRTAntibodies
	}
	if hasAny(nameLower, "kit", "cck-8", "cck8", "elisa", "qpcr mix", "sybr green", "sybr mix", "mastermix", "master mix", "pcr mix", "assay", "试剂盒", "耗材", "bca", "tunel", "annexin", "celltiter", "primescript", "transwell", "封板膜", "培养皿", "培养板", "孔板", "pvdf") {
		return KRTAssays
	}
	if hasAny(nameLower, "cell line", "cells", "细胞株", "细胞", "huvec", "hela", "hek293", "hek-293", "a549", "mcf-7", "mcf7", "raw264", "c57bl/6", "balb/c", "sprague-dawley", "sd大鼠", "小鼠", "大鼠", "斑马鱼", "zebrafish", "organoid", "类器官", "mouse", "mice", "strain", "品系", "biosample") {
		return KRTModels
	}
	if hasAny(combined, "software", "instrument", "equipment", "microscope", "quantstudio", "graphpad", "prism", "imagej", "fiji", "flowjo", "matlab", "rstudio", "spss", "asterlab", "zeiss", "nikon", "leica", "olympus", "chemidoc", "spectramax", "cytation", "synergy h1", "facsaria", "nanodrop", "软件", "仪器", "设备", "显微镜", "酶标仪", "流式", "pcr仪", "离心机", "培养箱") {
		return KRTSoftware
	}
	return KRTChemicals
}

func hasAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func hasWordAb(s string) bool {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, f := range fields {
		if f == "ab" || f == "mab" || f == "pab" || f == "igg" {
			return true
		}
	}
	return false
}

type krtMergeEntry struct {
	row        KRTRow
	lotOrder   []string
	lotSeen    map[string]bool
	docSeen    map[string]bool
	noteSeen   map[string]bool
	fromPantry bool
}

func newKRTMergeEntry(r KRTRow) *krtMergeEntry {
	docs := append([]string(nil), r.SourceDocs...)
	notes := r.Notes
	r.SourceDocs = nil
	r.Notes = ""
	e := &krtMergeEntry{
		row:      r,
		lotSeen:  map[string]bool{},
		docSeen:  map[string]bool{},
		noteSeen: map[string]bool{},
	}
	e.addLots(r.LotNo)
	e.addDocs(docs...)
	e.addNote(notes)
	return e
}

func (e *krtMergeEntry) addLots(raw string) {
	for _, tok := range splitLotTokens(raw) {
		key := strings.ToLower(tok)
		if key == "" || e.lotSeen[key] {
			continue
		}
		e.lotSeen[key] = true
		e.lotOrder = append(e.lotOrder, tok)
	}
}

func (e *krtMergeEntry) addDocs(docs ...string) {
	for _, d := range docs {
		t := strings.TrimSpace(d)
		if t == "" || e.docSeen[t] {
			continue
		}
		e.docSeen[t] = true
		e.row.SourceDocs = append(e.row.SourceDocs, t)
	}
}

func (e *krtMergeEntry) addNote(note string) {
	for _, part := range strings.Split(note, ";") {
		t := strings.TrimSpace(part)
		if t == "" {
			continue
		}
		low := strings.ToLower(t)
		if e.noteSeen[low] {
			continue
		}
		e.noteSeen[low] = true
		if e.row.Notes == "" {
			e.row.Notes = t
		} else {
			e.row.Notes += "; " + t
		}
	}
}

func (e *krtMergeEntry) finalize() KRTRow {
	r := e.row
	if len(e.lotOrder) > 0 {
		r.LotNo = formatMergedLots(e.lotOrder)
	}
	if len(r.SourceDocs) > 1 {
		sort.Strings(r.SourceDocs)
	}
	return r
}

func splitLotTokens(raw string) []string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "[待补]" || s == "待补" {
		return nil
	}
	parts := reKRTCatSplit.Split(s, -1)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		t = strings.TrimSpace(reKRTLotPrefix.ReplaceAllString(t, ""))
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// NormalizeKRTLots merges one or more raw lot strings into canonical display format
// (e.g., `"2401", "2604"` -> `"Lot#2401, #2604"`).
func NormalizeKRTLots(lots ...string) string {
	seen := map[string]bool{}
	var order []string
	for _, raw := range lots {
		for _, tok := range splitLotTokens(raw) {
			k := strings.ToLower(tok)
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			order = append(order, tok)
		}
	}
	return formatMergedLots(order)
}

func formatMergedLots(lots []string) string {
	if len(lots) == 0 {
		return ""
	}
	var b strings.Builder
	for i, l := range lots {
		if i == 0 {
			b.WriteString("Lot#")
			b.WriteString(l)
		} else {
			b.WriteString(", #")
			b.WriteString(l)
		}
	}
	return b.String()
}

func normalizeRRID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if m := reKRTRRID.FindStringSubmatch(s); len(m) >= 2 {
		return "RRID:" + strings.ToUpper(strings.TrimSpace(m[1]))
	}
	up := strings.ToUpper(s)
	if strings.HasPrefix(up, "AB_") || strings.HasPrefix(up, "CVCL_") || strings.HasPrefix(up, "SCR_") || strings.HasPrefix(up, "IMSR_") {
		return "RRID:" + up
	}
	return s
}

func normCatalogKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return reKRTNonAlnum.ReplaceAllString(s, "")
}

func normNameKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	// Strip parenthetical concentration notes only for loose matching? Keep simple punctuation fold.
	return reKRTNonAlnum.ReplaceAllString(s, "")
}

func mergeInto(dst, src *krtMergeEntry) {
	if dst.row.Vendor == "" && src.row.Vendor != "" {
		dst.row.Vendor = src.row.Vendor
	}
	if dst.row.CatalogNo == "" && src.row.CatalogNo != "" {
		dst.row.CatalogNo = src.row.CatalogNo
	}
	if dst.row.RRID == "" && src.row.RRID != "" {
		dst.row.RRID = src.row.RRID
	}
	if dst.row.PantryID == "" && src.row.PantryID != "" {
		dst.row.PantryID = src.row.PantryID
	}
	if dst.row.Category == KRTChemicals && src.row.Category != "" && src.row.Category != KRTChemicals {
		dst.row.Category = src.row.Category
	}
	if len(strings.TrimSpace(src.row.Name)) > len(strings.TrimSpace(dst.row.Name)) && dst.row.Name == "" {
		dst.row.Name = src.row.Name
	}
	for _, l := range src.lotOrder {
		dst.addLots(l)
	}
	dst.addDocs(src.row.SourceDocs...)
	dst.addNote(src.row.Notes)
	if src.fromPantry {
		dst.fromPantry = true
	}
}

type pantryIndex struct {
	byID      map[string]KRTPantrySnapshot
	byCode    map[string]KRTPantrySnapshot
	byRRID    map[string]KRTPantrySnapshot
	byCatalog map[string]KRTPantrySnapshot
	byName    map[string]KRTPantrySnapshot
}

func buildPantryIndex(items []KRTPantrySnapshot) pantryIndex {
	idx := pantryIndex{
		byID:      map[string]KRTPantrySnapshot{},
		byCode:    map[string]KRTPantrySnapshot{},
		byRRID:    map[string]KRTPantrySnapshot{},
		byCatalog: map[string]KRTPantrySnapshot{},
		byName:    map[string]KRTPantrySnapshot{},
	}
	for _, it := range items {
		if id := strings.ToLower(strings.TrimSpace(it.ID)); id != "" {
			idx.byID[id] = it
		}
		if code := strings.ToLower(strings.TrimSpace(it.LabelCode)); code != "" {
			idx.byCode[code] = it
		}
		if rr := normalizeRRID(it.RRID); rr != "" {
			idx.byRRID[strings.ToUpper(rr)] = it
		}
		if cat := normCatalogKey(it.CatalogNo); cat != "" {
			idx.byCatalog[cat] = it
		}
		if nm := normNameKey(it.Name); nm != "" {
			idx.byName[nm] = it
		}
	}
	return idx
}

func (idx pantryIndex) lookupByCode(code string) (KRTPantrySnapshot, bool) {
	k := strings.ToLower(strings.TrimSpace(code))
	if k == "" {
		return KRTPantrySnapshot{}, false
	}
	if p, ok := idx.byCode[k]; ok {
		return p, true
	}
	if p, ok := idx.byID[k]; ok {
		return p, true
	}
	return KRTPantrySnapshot{}, false
}

func (idx pantryIndex) lookupMatch(name, catalogNo, rrid string) (KRTPantrySnapshot, bool) {
	if rr := normalizeRRID(rrid); rr != "" {
		if p, ok := idx.byRRID[strings.ToUpper(rr)]; ok {
			return p, true
		}
	}
	if cat := normCatalogKey(catalogNo); cat != "" {
		if p, ok := idx.byCatalog[cat]; ok {
			return p, true
		}
	}
	if nm := normNameKey(name); nm != "" {
		if p, ok := idx.byName[nm]; ok {
			return p, true
		}
	}
	return KRTPantrySnapshot{}, false
}

func enrichRowFromPantry(r *KRTRow, p KRTPantrySnapshot) {
	if r.PantryID == "" {
		r.PantryID = p.ID
	}
	if r.Name == "" {
		r.Name = strings.TrimSpace(p.Name)
	}
	vendor := strings.TrimSpace(p.Vendor)
	catNo := strings.TrimSpace(p.CatalogNo)
	if vendor == "" && catNo != "" {
		if pv, pc := ParsePantryVendorCatalog(catNo); pv != "" {
			vendor, catNo = pv, pc
		}
	}
	if r.Vendor == "" && vendor != "" {
		r.Vendor = vendor
	}
	if r.CatalogNo == "" && catNo != "" {
		r.CatalogNo = catNo
	}
	rrid := normalizeRRID(p.RRID)
	if rrid == "" {
		rrid = ExtractRRIDFromText(p.Notes)
	}
	if r.RRID == "" && rrid != "" {
		r.RRID = rrid
	}
	if r.LotNo == "" && strings.TrimSpace(p.LotNo) != "" {
		r.LotNo = strings.TrimSpace(p.LotNo)
	}
	if p.StorageTemp != "" && !strings.Contains(strings.ToLower(r.Notes), strings.ToLower(p.StorageTemp)) {
		if r.Notes == "" {
			r.Notes = p.StorageTemp
		} else {
			r.Notes += "; " + p.StorageTemp
		}
	}
	if r.Category == "" || r.Category == KRTChemicals {
		r.Category = ClassifyKRTCategory(firstNonEmptyKRT(r.Name, p.Name), p.Category, r.RRID, "")
	}
}

// ExtractKRT deterministically extracts, classifies, deduplicates, merges lot numbers,
// aggregates animal strain ARRIVE 2.0 summaries, and counts missing critical fields.
func ExtractKRT(in KRTExtractInput) KRTResult {
	pIdx := buildPantryIndex(in.Pantry)
	var rawEntries []*krtMergeEntry
	referencedCageDocs := map[string][]string{} // lower(cageCode) -> doc names

	addRow := func(r KRTRow, fromPantry bool) {
		r.Name = strings.TrimSpace(r.Name)
		r.Vendor = strings.TrimSpace(r.Vendor)
		r.CatalogNo = strings.TrimSpace(r.CatalogNo)
		r.RRID = normalizeRRID(r.RRID)
		r.LotNo = strings.TrimSpace(r.LotNo)
		r.Notes = strings.TrimSpace(r.Notes)
		if r.Name == "" {
			return
		}
		if p, ok := pIdx.lookupMatch(r.Name, r.CatalogNo, r.RRID); ok {
			enrichRowFromPantry(&r, p)
			fromPantry = true
		}
		if r.Category == "" {
			r.Category = ClassifyKRTCategory(r.Name, "", r.RRID, "")
		}
		e := newKRTMergeEntry(r)
		e.fromPantry = fromPantry
		rawEntries = append(rawEntries, e)
	}

	for _, doc := range in.Docs {
		docName := strings.TrimSpace(doc.Name)
		if docName == "" {
			docName = strings.TrimSpace(doc.RelPath)
		}
		src := doc.Source
		if strings.TrimSpace(src) == "" {
			continue
		}

		// 1. Inline pantry references (@pantry.CODE, #pantry:CODE, pantry_code: CODE).
		for _, m := range reKRTPantryRef.FindAllStringSubmatch(src, -1) {
			if len(m) < 2 {
				continue
			}
			code := strings.TrimSpace(m[1])
			if p, ok := pIdx.lookupByCode(code); ok {
				row := KRTRow{
					Name:       strings.TrimSpace(p.Name),
					PantryID:   p.ID,
					SourceDocs: []string{docName},
				}
				enrichRowFromPantry(&row, p)
				addRow(row, true)
			}
		}

		// 2. Inline cage references (@cage.CODE, #cage:CODE, cage_code: CODE).
		for _, m := range reKRTCageRef.FindAllStringSubmatch(src, -1) {
			if len(m) < 2 {
				continue
			}
			code := strings.ToLower(strings.TrimSpace(m[1]))
			if code != "" && docName != "" {
				referencedCageDocs[code] = append(referencedCageDocs[code], docName)
			}
		}

		// 3. Frontmatter metadata (instrument/software/reagents/antibodies/cell_lines).
		if fm := reKRTFront.FindStringSubmatch(src); len(fm) >= 2 {
			for _, r := range extractKRTFromFrontmatter(fm[1], docName) {
				addRow(r, false)
			}
		}

		// 4. Fenced asterlab blocks.
		for _, bm := range reKRTFence.FindAllStringSubmatch(src, -1) {
			if len(bm) < 2 {
				continue
			}
			for _, r := range extractKRTFromAsterlabBlock(bm[1], docName, pIdx) {
				addRow(r, r.PantryID != "")
			}
		}

		// 5. Known software / instrument mentions in document body/tables.
		for _, sw := range reKRTSWHint.FindAllString(src, -1) {
			name := strings.TrimSpace(sw)
			if name == "" {
				continue
			}
			addRow(KRTRow{
				Category:   KRTSoftware,
				Name:       name,
				SourceDocs: []string{docName},
			}, false)
		}
	}

	// 6. Include pantry items only when explicitly referenced by docs, OR when no docs were passed at all.
	if len(in.Docs) == 0 {
		for _, p := range in.Pantry {
			row := KRTRow{
				Name:     strings.TrimSpace(p.Name),
				PantryID: p.ID,
			}
			enrichRowFromPantry(&row, p)
			addRow(row, true)
		}
	}

	// 7. Aggregate vivarium cages by (species, strain, genotype) into Experimental Models rows.
	cageRows := aggregateKRTCages(in.Cages, referencedCageDocs, in.Docs)
	for _, cr := range cageRows {
		rawEntries = append(rawEntries, newKRTMergeEntry(cr))
	}

	// 8. Two-pass deterministic deduplication & lot merging.
	rows := dedupAndFinalizeKRTRows(rawEntries)
	missingCount := ComputeKRTMissing(rows)
	return KRTResult{
		Rows:         rows,
		MissingCount: missingCount,
		DocCount:     len(in.Docs),
	}
}

func dedupAndFinalizeKRTRows(entries []*krtMergeEntry) []KRTRow {
	byRRID := map[string]*krtMergeEntry{}
	byCat := map[string]*krtMergeEntry{}
	byName := map[string]*krtMergeEntry{}
	var merged []*krtMergeEntry

	for _, e := range entries {
		rrKey := strings.ToUpper(normalizeRRID(e.row.RRID))
		catKey := normCatalogKey(e.row.CatalogNo)
		nameKey := normNameKey(e.row.Name)

		var target *krtMergeEntry
		if rrKey != "" {
			target = byRRID[rrKey]
		}
		if target == nil && catKey != "" {
			target = byCat[catKey]
		}
		if target == nil && nameKey != "" {
			// Merge by normalized name when at least one side lacks a distinct catalog/RRID,
			// or when both share identical normalized name in the same category.
			if cand := byName[nameKey]; cand != nil {
				candCat := normCatalogKey(cand.row.CatalogNo)
				candRR := strings.ToUpper(normalizeRRID(cand.row.RRID))
				sameCategory := cand.row.Category == e.row.Category || cand.row.Category == KRTChemicals || e.row.Category == KRTChemicals
				if sameCategory && (catKey == "" || candCat == "" || catKey == candCat) && (rrKey == "" || candRR == "" || rrKey == candRR) {
					target = cand
				}
			}
		}

		if target != nil {
			mergeInto(target, e)
		} else {
			target = e
			merged = append(merged, target)
		}

		if tk := strings.ToUpper(normalizeRRID(target.row.RRID)); tk != "" {
			byRRID[tk] = target
		}
		if ck := normCatalogKey(target.row.CatalogNo); ck != "" {
			byCat[ck] = target
		}
		if nk := normNameKey(target.row.Name); nk != "" {
			byName[nk] = target
		}
	}

	out := make([]KRTRow, 0, len(merged))
	for _, e := range merged {
		out = append(out, e.finalize())
	}

	sort.SliceStable(out, func(i, j int) bool {
		ci, cj := krtCategoryOrder(out[i].Category), krtCategoryOrder(out[j].Category)
		if ci != cj {
			return ci < cj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	for i := range out {
		out[i].ID = fmt.Sprintf("krt-%03d", i+1)
	}
	return out
}

func aggregateKRTCages(cages []KRTCageSnapshot, refDocs map[string][]string, docs []KRTDocInput) []KRTRow {
	if len(cages) == 0 {
		return nil
	}
	// If any doc referenced cages explicitly, keep only matched cages (or cages whose ExperimentRef matches a doc).
	hasDocRefs := len(refDocs) > 0
	docNameSet := map[string]string{} // lower(name/rel) -> display name
	for _, d := range docs {
		nm := firstNonEmptyKRT(d.Name, d.RelPath)
		if d.Name != "" {
			docNameSet[strings.ToLower(strings.TrimSpace(d.Name))] = nm
		}
		if d.RelPath != "" {
			docNameSet[strings.ToLower(strings.TrimSpace(d.RelPath))] = nm
		}
	}

	type strainGroup struct {
		key       string
		species   string
		strain    string
		genotype  string
		totalN    int
		maleN     int
		femaleN   int
		sexSet    map[string]bool
		ageList   []string
		ageSeen   map[string]bool
		vendors   []string
		vendSeen  map[string]bool
		cats      []string
		catSeen   map[string]bool
		ethics    []string
		ethSeen   map[string]bool
		removed   int
		reasons   []string
		reasSeen  map[string]bool
		docs      []string
		docSeen   map[string]bool
	}
	var order []string
	groups := map[string]*strainGroup{}

	addUnique := func(dst *[]string, seen map[string]bool, val string) {
		t := strings.TrimSpace(val)
		if t == "" {
			return
		}
		k := strings.ToLower(t)
		if seen[k] {
			return
		}
		seen[k] = true
		*dst = append(*dst, t)
	}

	for _, cg := range cages {
		codeKey := strings.ToLower(strings.TrimSpace(cg.Code))
		matchedDocs := append([]string(nil), refDocs[codeKey]...)
		if ref := strings.TrimSpace(cg.ExperimentRef); ref != "" {
			if nm, ok := docNameSet[strings.ToLower(ref)]; ok {
				matchedDocs = append(matchedDocs, nm)
			}
		}
		if hasDocRefs && len(matchedDocs) == 0 && len(docs) > 0 {
			continue
		}

		species := strings.TrimSpace(cg.Species)
		strain := strings.TrimSpace(cg.Strain)
		geno := strings.TrimSpace(cg.Genotype)
		if strain == "" && species == "" {
			continue
		}
		gKey := strings.ToLower(species) + "|" + strings.ToLower(strain) + "|" + strings.ToLower(geno)
		g := groups[gKey]
		if g == nil {
			g = &strainGroup{
				key:      gKey,
				species:  species,
				strain:   strain,
				genotype: geno,
				sexSet:   map[string]bool{},
				ageSeen:  map[string]bool{},
				vendSeen: map[string]bool{},
				catSeen:  map[string]bool{},
				ethSeen:  map[string]bool{},
				reasSeen: map[string]bool{},
				docSeen:  map[string]bool{},
			}
			groups[gKey] = g
			order = append(order, gKey)
		}

		count := cg.Count
		if count <= 0 && (cg.MaleCount > 0 || cg.FemaleCount > 0) {
			count = max(0, cg.MaleCount) + max(0, cg.FemaleCount)
		}
		g.totalN += max(0, count)
		g.maleN += max(0, cg.MaleCount)
		g.femaleN += max(0, cg.FemaleCount)
		if sex := strings.TrimSpace(cg.Sex); sex != "" {
			g.sexSet[sex] = true
		}
		if age := strings.TrimSpace(cg.AgeWeeks); age != "" {
			if !strings.Contains(age, "周") && !strings.Contains(strings.ToLower(age), "w") {
				age = age + " 周"
			}
			addUnique(&g.ageList, g.ageSeen, age)
		}
		addUnique(&g.vendors, g.vendSeen, cg.Vendor)
		addUnique(&g.cats, g.catSeen, cg.CatalogNo)
		addUnique(&g.ethics, g.ethSeen, cg.EthicsApproval)
		g.removed += max(0, cg.RemovedCount)
		if strings.TrimSpace(cg.RemovalReasons) != "" {
			for _, part := range strings.FieldsFunc(cg.RemovalReasons, func(r rune) bool {
				return r == ',' || r == ';' || r == '，' || r == '；' || r == '、'
			}) {
				addUnique(&g.reasons, g.reasSeen, part)
			}
		}
		for _, dn := range matchedDocs {
			addUnique(&g.docs, g.docSeen, dn)
		}
	}

	out := make([]KRTRow, 0, len(order))
	for _, k := range order {
		g := groups[k]
		name := strings.TrimSpace(g.strain)
		if g.species != "" {
			spLabel := speciesDisplayZH(g.species)
			if name == "" {
				name = spLabel
			} else if !strings.Contains(strings.ToLower(name), strings.ToLower(spLabel)) {
				name = name + " " + spLabel
			}
		}
		if g.genotype != "" {
			name += " (" + g.genotype + ")"
		}

		var notes []string
		if g.totalN > 0 {
			notes = append(notes, fmt.Sprintf("n=%d", g.totalN))
		}
		switch {
		case g.maleN > 0 || g.femaleN > 0:
			notes = append(notes, fmt.Sprintf("雄%d/雌%d", g.maleN, g.femaleN))
		case len(g.sexSet) > 0:
			var sexes []string
			for s := range g.sexSet {
				sexes = append(sexes, s)
			}
			sort.Strings(sexes)
			notes = append(notes, "性别: "+strings.Join(sexes, "/"))
		}
		if len(g.ageList) > 0 {
			notes = append(notes, "周龄: "+strings.Join(g.ageList, ", "))
		}
		if len(g.ethics) > 0 {
			notes = append(notes, "伦理: "+strings.Join(g.ethics, ", "))
		}
		if g.removed > 0 {
			summary := fmt.Sprintf("ARRIVE 2.0 减员: %d", g.removed)
			if len(g.reasons) > 0 {
				summary += " (" + strings.Join(g.reasons, ", ") + ")"
			}
			notes = append(notes, summary)
		}

		out = append(out, KRTRow{
			Category:   KRTModels,
			Name:       name,
			Vendor:     strings.Join(g.vendors, "; "),
			CatalogNo:  strings.Join(g.cats, "; "),
			Notes:      strings.Join(notes, "; "),
			SourceDocs: g.docs,
		})
	}
	return out
}

func speciesDisplayZH(sp string) string {
	switch strings.ToLower(strings.TrimSpace(sp)) {
	case "mouse", "mouse_white", "mouse_black", "mice", "小鼠":
		return "小鼠"
	case "rat", "rats", "大鼠":
		return "大鼠"
	case "zebrafish", "斑马鱼":
		return "斑马鱼"
	case "rabbit", "兔":
		return "兔"
	default:
		return sp
	}
}

func extractKRTFromFrontmatter(fm, docName string) []KRTRow {
	var out []KRTRow
	lines := strings.Split(fm, "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:idx]))
		v := unquoteYAML(line[idx+1:])
		if v == "" || v == "[]" {
			continue
		}
		switch k {
		case "instrument", "device", "equipment", "microscope":
			out = append(out, KRTRow{
				Category:   KRTSoftware,
				Name:       v,
				SourceDocs: []string{docName},
			})
		case "software", "analysis_software":
			out = append(out, KRTRow{
				Category:   KRTSoftware,
				Name:       v,
				SourceDocs: []string{docName},
			})
		}
	}
	return out
}

func extractKRTFromAsterlabBlock(body, docName string, pIdx pantryIndex) []KRTRow {
	lines := strings.Split(body, "\n")
	kv := map[string]string{}
	for _, raw := range lines {
		if strings.HasPrefix(raw, " ") || strings.HasPrefix(raw, "\t") || strings.HasPrefix(strings.TrimSpace(raw), "-") {
			continue
		}
		line := strings.TrimSpace(raw)
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:idx]))
		kv[k] = unquoteYAML(line[idx+1:])
	}
	kind := strings.ToLower(kv["kind"])
	var out []KRTRow

	switch kind {
	case "material":
		row := KRTRow{
			Name:       firstNonEmptyKRT(kv["name"], kv["title"], kv["reagent"]),
			Vendor:     firstNonEmptyKRT(kv["vendor"], kv["source"], kv["brand"], kv["manufacturer"]),
			CatalogNo:  firstNonEmptyKRT(kv["catalog_no"], kv["catalog"], kv["cat_no"], kv["cat"]),
			RRID:       normalizeRRID(kv["rrid"]),
			LotNo:      firstNonEmptyKRT(kv["lot_no"], kv["lot"], kv["batch"]),
			Notes:      firstNonEmptyKRT(kv["notes"], kv["note"]),
			SourceDocs: []string{docName},
		}
		if pc := kv["pantry_code"]; pc != "" {
			if p, ok := pIdx.lookupByCode(pc); ok {
				enrichRowFromPantry(&row, p)
			}
		}
		rawCat := firstNonEmptyKRT(kv["category"], kv["type"], kv["material_type"])
		row.Category = ClassifyKRTCategory(row.Name, rawCat, row.RRID, "")
		if row.Name != "" {
			out = append(out, row)
		}

	case "calculator":
		for _, item := range parseYAMLListItems(lines, "components") {
			name := firstNonEmptyKRT(item["name"], item["reagent"], item["component"])
			if name == "" {
				continue
			}
			rrid := normalizeRRID(item["rrid"])
			rawCat := firstNonEmptyKRT(item["category"], item["type"])
			row := KRTRow{
				Category:   ClassifyKRTCategory(name, rawCat, rrid, ""),
				Name:       name,
				Vendor:     firstNonEmptyKRT(item["vendor"], item["source"]),
				CatalogNo:  firstNonEmptyKRT(item["catalog_no"], item["catalog"], item["cat_no"]),
				RRID:       rrid,
				LotNo:      firstNonEmptyKRT(item["lot_no"], item["lot"]),
				Notes:      firstNonEmptyKRT(item["notes"], item["note"]),
				SourceDocs: []string{docName},
			}
			out = append(out, row)
		}

	case "figure", "data_table":
		for _, key := range []string{"instrument", "device", "equipment", "microscope", "platform"} {
			if v := strings.TrimSpace(kv[key]); v != "" {
				out = append(out, KRTRow{
					Category:   KRTSoftware,
					Name:       v,
					Vendor:     firstNonEmptyKRT(kv["vendor"], kv["manufacturer"]),
					CatalogNo:  firstNonEmptyKRT(kv["model"], kv["version"], kv["catalog_no"]),
					RRID:       normalizeRRID(kv["rrid"]),
					SourceDocs: []string{docName},
				})
			}
		}
		for _, key := range []string{"software", "source_software", "analysis_software"} {
			if v := strings.TrimSpace(kv[key]); v != "" {
				out = append(out, KRTRow{
					Category:   KRTSoftware,
					Name:       v,
					Vendor:     firstNonEmptyKRT(kv["software_vendor"], kv["developer"]),
					CatalogNo:  firstNonEmptyKRT(kv["version"], kv["software_version"]),
					RRID:       normalizeRRID(firstNonEmptyKRT(kv["software_rrid"], kv["rrid"])),
					SourceDocs: []string{docName},
				})
			}
		}

	case "param_table":
		for _, item := range parseYAMLListItems(lines, "rows") {
			label := strings.ToLower(firstNonEmptyKRT(item["label"], item["key"]))
			val := strings.TrimSpace(item["value"])
			if val == "" {
				continue
			}
			switch {
			case hasAny(label, "仪器", "设备", "显微镜", "instrument", "equipment", "microscope", "软件", "software"):
				out = append(out, KRTRow{
					Category:   KRTSoftware,
					Name:       val,
					SourceDocs: []string{docName},
				})
			case hasAny(label, "抗体", "antibody"):
				out = append(out, KRTRow{
					Category:   KRTAntibodies,
					Name:       val,
					SourceDocs: []string{docName},
				})
			case hasAny(label, "细胞株", "cell line"):
				out = append(out, KRTRow{
					Category:   KRTModels,
					Name:       val,
					SourceDocs: []string{docName},
				})
			}
		}
	}
	return out
}

func parseYAMLListItems(lines []string, listKey string) []map[string]string {
	var items []map[string]string
	inList := false
	listIndent := -1
	var cur map[string]string
	flush := func() {
		if len(cur) > 0 {
			items = append(items, cur)
			cur = nil
		}
	}
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " \t"))
		if !inList {
			if strings.HasPrefix(strings.ToLower(trimmed), listKey+":") {
				inList = true
				listIndent = indent
			}
			continue
		}
		if indent <= listIndent && !strings.HasPrefix(trimmed, "-") {
			break
		}
		if strings.HasPrefix(trimmed, "- ") {
			flush()
			cur = map[string]string{}
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
			if idx := strings.IndexByte(rest, ':'); idx > 0 {
				k := strings.ToLower(strings.TrimSpace(rest[:idx]))
				cur[k] = unquoteYAML(rest[idx+1:])
			}
			continue
		}
		if cur != nil {
			if idx := strings.IndexByte(trimmed, ':'); idx > 0 {
				k := strings.ToLower(strings.TrimSpace(trimmed[:idx]))
				cur[k] = unquoteYAML(trimmed[idx+1:])
			}
		}
	}
	flush()
	return items
}

func unquoteYAML(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

func firstNonEmptyKRT(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func krtCellDisplay(val string) string {
	if strings.TrimSpace(val) == "" {
		return "[待补]"
	}
	return strings.TrimSpace(val)
}

func escapeMDCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", "\\|")
	return strings.TrimSpace(s)
}

// RenderKRTMarkdown renders a grouped Cell Press / Nature style Markdown Key Resources Table.
// Missing critical fields (Vendor, CatalogNo/RRID) are explicitly marked `[待补]`.
func RenderKRTMarkdown(rows []KRTRow) string {
	var b strings.Builder
	b.WriteString("# Key Resources Table (论文材料表)\n\n")

	grouped := map[KRTCategory][]KRTRow{}
	for _, r := range rows {
		cat := r.Category
		if cat == "" {
			cat = KRTChemicals
		}
		grouped[cat] = append(grouped[cat], r)
	}

	wroteAny := false
	for _, cat := range KRTCategories() {
		list := grouped[cat]
		if len(list) == 0 {
			continue
		}
		wroteAny = true
		fmt.Fprintf(&b, "## %s\n\n", cat)
		b.WriteString("| Reagent or Resource | Source | Identifier | Lot No. | Notes |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, r := range list {
			idText := JoinCatalogRRID(r.CatalogNo, r.RRID)
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
				escapeMDCell(r.Name),
				escapeMDCell(krtCellDisplay(r.Vendor)),
				escapeMDCell(krtCellDisplay(idText)),
				escapeMDCell(r.LotNo),
				escapeMDCell(r.Notes),
			)
		}
		b.WriteString("\n")
	}
	if !wroteAny {
		b.WriteString("_暂无可导出的材料条目。_\n")
	}
	return b.String()
}

// RenderKRTCSV renders an Excel-friendly UTF-8 BOM CSV byte slice.
func RenderKRTCSV(rows []KRTRow) []byte {
	var buf bytes.Buffer
	// UTF-8 BOM for Microsoft Excel compatibility with CJK text.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	w := csv.NewWriter(&buf)
	_ = w.Write([]string{
		"Category",
		"Reagent or Resource",
		"Source (Vendor)",
		"Catalog No.",
		"RRID",
		"Lot No.",
		"Notes",
		"Source Docs",
		"Missing Fields",
	})
	for _, r := range rows {
		vm, im := RowMissingFields(r)
		var miss []string
		if vm {
			miss = append(miss, "vendor")
		}
		if im {
			miss = append(miss, "catalogNo/rrid")
		}
		_ = w.Write([]string{
			string(r.Category),
			r.Name,
			r.Vendor,
			r.CatalogNo,
			r.RRID,
			r.LotNo,
			r.Notes,
			strings.Join(r.SourceDocs, "; "),
			strings.Join(miss, "; "),
		})
	}
	w.Flush()
	return buf.Bytes()
}

// RenderKRTWordDOCX generates a pure-Go OOXML `.docx` file formatted as an academic
// three-line table (三线表) ready for Microsoft Word and WPS Office.
func RenderKRTWordDOCX(title string, rows []KRTRow) ([]byte, error) {
	if strings.TrimSpace(title) == "" {
		title = "Key Resources Table (论文材料表)"
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	files := []struct {
		name string
		data []byte
	}{
		{name: "[Content_Types].xml", data: buildContentTypesXML(false, false)},
		{name: "_rels/.rels", data: buildRootRelsXML()},
		{name: "word/_rels/document.xml.rels", data: buildDocRelsXML(nil, false)},
		{name: "word/styles.xml", data: buildKRTStylesXML()},
		{name: "word/document.xml", data: buildKRTDocumentXML(title, rows)},
	}
	for _, f := range files {
		w, err := zw.Create(f.name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildKRTStylesXML() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:docDefaults><w:rPrDefault><w:rPr>` +
		`<w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Microsoft YaHei"/>` +
		`<w:sz w:val="18"/><w:szCs w:val="18"/>` +
		`<w:color w:val="111827"/>` +
		`</w:rPr></w:rPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:rPr><w:b/><w:sz w:val="28"/><w:szCs w:val="28"/></w:rPr></w:style>` +
		`</w:styles>`)
}

func sanitizeXMLText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == 0x9 || r == 0xA || r == 0xD || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF) {
			b.WriteRune(r)
		}
	}
	return xmlEsc(b.String())
}

func buildKRTDocumentXML(title string, rows []KRTRow) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">`)
	b.WriteString(`<w:body>`)

	// Title
	fmt.Fprintf(&b,
		`<w:p><w:pPr><w:pStyle w:val="Title"/><w:spacing w:after="120"/></w:pPr><w:r><w:t xml:space="preserve">%s</w:t></w:r></w:p>`,
		sanitizeXMLText(title),
	)

	// Column widths in twips (landscape A4 = 16838 wide - 2*900 margins = 15038 usable).
	colWidths := []int{3400, 2300, 2800, 1900, 4638}
	totalW := 0
	for _, w := range colWidths {
		totalW += w
	}

	b.WriteString(`<w:tbl>`)
	fmt.Fprintf(&b, `<w:tblPr><w:tblW w:w="%d" w:type="dxa"/><w:tblLayout w:type="fixed"/>`+
		`<w:tblBorders>`+
		`<w:top w:val="single" w:sz="12" w:space="0" w:color="111827"/>`+
		`<w:bottom w:val="single" w:sz="12" w:space="0" w:color="111827"/>`+
		`<w:left w:val="none"/><w:right w:val="none"/>`+
		`<w:insideH w:val="none"/><w:insideV w:val="none"/>`+
		`</w:tblBorders>`+
		`<w:tblCellMar><w:top w:w="80" w:type="dxa"/><w:left w:w="100" w:type="dxa"/><w:bottom w:w="80" w:type="dxa"/><w:right w:w="100" w:type="dxa"/></w:tblCellMar>`+
		`</w:tblPr>`, totalW)

	b.WriteString(`<w:tblGrid>`)
	for _, w := range colWidths {
		fmt.Fprintf(&b, `<w:gridCol w:w="%d"/>`, w)
	}
	b.WriteString(`</w:tblGrid>`)

	// Header row (three-line table middle rule under header + repeats on page breaks).
	headers := []string{"REAGENT or RESOURCE", "SOURCE", "IDENTIFIER", "LOT NO.", "NOTES"}
	b.WriteString(`<w:tr><w:trPr><w:tblHeader/><w:cantSplit/></w:trPr>`)
	for i, h := range headers {
		fmt.Fprintf(&b,
			`<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/>`+
				`<w:tcBorders><w:top w:val="single" w:sz="12" w:space="0" w:color="111827"/>`+
				`<w:bottom w:val="single" w:sz="6" w:space="0" w:color="111827"/></w:tcBorders>`+
				`</w:tcPr>`+
				`<w:p><w:pPr><w:spacing w:before="20" w:after="20"/></w:pPr>`+
				`<w:r><w:rPr><w:b/><w:sz w:val="18"/><w:szCs w:val="18"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p></w:tc>`,
			colWidths[i], sanitizeXMLText(h),
		)
	}
	b.WriteString(`</w:tr>`)

	grouped := map[KRTCategory][]KRTRow{}
	for _, r := range rows {
		cat := r.Category
		if cat == "" {
			cat = KRTChemicals
		}
		grouped[cat] = append(grouped[cat], r)
	}

	wroteAny := false
	for _, cat := range KRTCategories() {
		list := grouped[cat]
		if len(list) == 0 {
			continue
		}
		wroteAny = true
		// Category banner row spanning all 5 columns.
		fmt.Fprintf(&b,
			`<w:tr><w:trPr><w:cantSplit/></w:trPr>`+
				`<w:tc><w:tcPr><w:gridSpan w:val="5"/><w:tcW w:w="%d" w:type="dxa"/>`+
				`<w:shd w:val="clear" w:color="auto" w:fill="F3F4F6"/>`+
				`<w:tcBorders><w:bottom w:val="single" w:sz="4" w:space="0" w:color="CBD5E1"/></w:tcBorders>`+
				`</w:tcPr>`+
				`<w:p><w:pPr><w:spacing w:before="30" w:after="30"/></w:pPr>`+
				`<w:r><w:rPr><w:b/><w:sz w:val="18"/><w:szCs w:val="18"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p></w:tc></w:tr>`,
			totalW, sanitizeXMLText(string(cat)),
		)
		for _, r := range list {
			idText := JoinCatalogRRID(r.CatalogNo, r.RRID)
			cells := []string{
				r.Name,
				krtCellDisplay(r.Vendor),
				krtCellDisplay(idText),
				r.LotNo,
				r.Notes,
			}
			b.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
			for i, val := range cells {
				colorHex := "111827"
				if val == "[待补]" {
					colorHex = "9A3412"
				}
				fmt.Fprintf(&b,
					`<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/></w:tcPr>`+
						`<w:p><w:pPr><w:spacing w:before="20" w:after="20"/></w:pPr>`+
						`<w:r><w:rPr><w:color w:val="%s"/><w:sz w:val="17"/><w:szCs w:val="17"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p></w:tc>`,
					colWidths[i], colorHex, sanitizeXMLText(val),
				)
			}
			b.WriteString(`</w:tr>`)
		}
	}
	if !wroteAny {
		fmt.Fprintf(&b,
			`<w:tr><w:trPr><w:cantSplit/></w:trPr><w:tc><w:tcPr><w:gridSpan w:val="5"/><w:tcW w:w="%d" w:type="dxa"/></w:tcPr>`+
				`<w:p><w:r><w:t xml:space="preserve">暂无可导出的材料条目</w:t></w:r></w:p></w:tc></w:tr>`,
			totalW,
		)
	}
	b.WriteString(`</w:tbl>`)

	// Compact footnote hint below table.
	missingTotal := ComputeKRTMissing(append([]KRTRow(nil), rows...))
	noteText := fmt.Sprintf("Generated by AsterLab · Total items: %d · Missing critical fields: %d", len(rows), missingTotal)
	fmt.Fprintf(&b,
		`<w:p><w:pPr><w:spacing w:before="100"/></w:pPr><w:r><w:rPr><w:color w:val="6B7280"/><w:sz w:val="15"/><w:szCs w:val="15"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`,
		sanitizeXMLText(noteText),
	)

	// Landscape A4 section geometry.
	b.WriteString(`<w:sectPr><w:pgSz w:w="16838" w:h="11906" w:orient="landscape"/>` +
		`<w:pgMar w:top="900" w:right="900" w:bottom="900" w:left="900"/></w:sectPr>`)
	b.WriteString(`</w:body></w:document>`)
	return []byte(b.String())
}
