package vault

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const (
	IndexCacheFile          = "cache/index.json"
	IndexCacheSchemaVersion = 5
	indexSaveDebounceDelay  = 500 * time.Millisecond
)

type indexCacheFile struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Docs          map[string]IndexedDoc `json:"docs"`
}

// IndexedDoc holds cached Obsidian-MetadataCache-equivalent metadata for one `.asterml` file.
type IndexedDoc struct {
	RelPath       string               `json:"relPath"`
	Title         string               `json:"title"`
	Folder        string               `json:"folder"`
	Date          string               `json:"date"`
	StartTime     string               `json:"startTime,omitempty"`
	Status        string               `json:"status"`
	RepeatOf      string               `json:"repeatOf,omitempty"`
	PlanSnapshot  string               `json:"planSnapshot,omitempty"`
	Tags          []string             `json:"tags,omitempty"`
	IsTemplate    bool                 `json:"isTemplate,omitempty"`
	Steps         []string             `json:"steps,omitempty"`
	StepSummaries []IndexedStepSummary `json:"stepSummaries,omitempty"`
	PantryCodes   []string             `json:"pantryCodes,omitempty"`
	CageCodes     []string             `json:"cageCodes,omitempty"`
	WikiLinks     []string             `json:"wikiLinks,omitempty"`
	Relations     []IndexedRelation    `json:"relations,omitempty"`
	ActiveTimers  []VaultTimerEntry    `json:"activeTimers,omitempty"`
	GroupCount    int                  `json:"groupCount,omitempty"`
	HandsOnMin    int                  `json:"handsOnMin,omitempty"`
	TotalSpanMin  int                  `json:"totalSpanMin,omitempty"`
	Preview       string               `json:"preview,omitempty"`
	Lines         []string             `json:"-"`
	ModTimeUnix   int64                `json:"modTimeUnix"`
	Size          int64                `json:"size"`

	// Precomputed lowercased fields for zero-allocation search (in-memory only).
	lowerTitle  string
	lowerHeader string
	lowerLines  []string
	linesLoaded bool
}

// IndexedStepSummary holds lightweight derived schedule & completion metadata per step.
type IndexedStepSummary struct {
	StepID          string `json:"stepId"`
	Number          string `json:"number"`
	Title           string `json:"title"`
	ActionKind      string `json:"actionKind,omitempty"`
	TimeConstraint  string `json:"timeConstraint,omitempty"`
	Status          string `json:"status,omitempty"`
	PlannedAtRFC    string `json:"plannedAt,omitempty"`
	ForecastAtRFC   string `json:"forecastAt,omitempty"`
	ActualAtRFC     string `json:"actualAt,omitempty"`
	CompletedAtRFC  string `json:"completedAt,omitempty"`
	WindowEndRFC    string `json:"windowEnd,omitempty"`
	ChecksDone      int    `json:"checksDone,omitempty"`
	ChecksTotal     int    `json:"checksTotal,omitempty"`
	HasRunningTimer bool   `json:"hasRunningTimer,omitempty"`
	RunningTimerID  string `json:"runningTimerId,omitempty"`
	ObsCount        int    `json:"obsCount,omitempty"`
	DurationMin     int    `json:"durationMin,omitempty"`
	HandsOnMin      int    `json:"handsOnMin,omitempty"`
	DayOffset       *int   `json:"dayOffset,omitempty"`
}

// DocRef is a lightweight back-reference from Pantry/Vivarium or Unscheduled agenda to an `.asterml` file.
type DocRef struct {
	RelPath string `json:"relPath"`
	Title   string `json:"title"`
	Folder  string `json:"folder"`
	Date    string `json:"date"`
	Status  string `json:"status"`
}

// AgendaEntry represents one scheduled/overdue/waiting/completed step projected into Calendar or Home Agenda.
type AgendaEntry struct {
	RelPath        string    `json:"relPath"`
	DocTitle       string    `json:"docTitle"`
	Folder         string    `json:"folder"`
	Stage          string    `json:"stage"`
	DocDate        string    `json:"docDate,omitempty"`
	StepID         string    `json:"stepId"`
	StepTitle      string    `json:"stepTitle"`
	ActionKind     string    `json:"actionKind"`
	TimeConstraint string    `json:"timeConstraint"`
	Status         string    `json:"status"`
	PlannedAt      time.Time `json:"plannedAt,omitempty"`
	ForecastAt     time.Time `json:"forecastAt,omitempty"`
	ActualAt       time.Time `json:"actualAt,omitempty"`
	CompletedAt    time.Time `json:"completedAt,omitempty"`
	ChecksDone     int       `json:"checksDone,omitempty"`
	ChecksTotal    int       `json:"checksTotal,omitempty"`
	RunningTimer   string    `json:"runningTimer,omitempty"`
	ResumeStepID   string    `json:"resumeStepId,omitempty"`
}

// DayAgendaProjection holds the dual-dimension Agenda-first projection derived purely in memory
// from VaultIndex: Date-scoped buckets (DateActions, DateCompleted) follow targetDate, while
// real-time status buckets (OverdueIncomplete, Waiting, Unscheduled) are always anchored to now.
type DayAgendaProjection struct {
	TargetDate        string        `json:"targetDate"`
	DateActions       []AgendaEntry `json:"dateActions,omitempty"`
	DateCompleted     []AgendaEntry `json:"dateCompleted,omitempty"`
	OverdueIncomplete []AgendaEntry `json:"overdueIncomplete,omitempty"`
	Waiting           []AgendaEntry `json:"waiting,omitempty"`
	Unscheduled       []DocRef      `json:"unscheduled,omitempty"`
}

// TodayAgendaProjection holds the 4-section Today Agenda derived purely in memory from VaultIndex.
type TodayAgendaProjection struct {
	TodayActions      []AgendaEntry `json:"todayActions,omitempty"`
	OverdueIncomplete []AgendaEntry `json:"overdueIncomplete,omitempty"`
	Waiting           []AgendaEntry `json:"waiting,omitempty"`
	Unscheduled       []DocRef      `json:"unscheduled,omitempty"`
}

// VaultTimerEntry represents a running/paused timer inside any `.asterml` file in the Vault.
type VaultTimerEntry struct {
	RelPath     string `json:"relPath"`
	DocTitle    string `json:"docTitle"`
	StepID      string `json:"stepId"`
	TimerID     string `json:"timerId"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	Mode        string `json:"mode"`
	PlannedSec  int    `json:"plannedSec"`
	ElapsedSec  int    `json:"elapsedSec"`
	StartedAt   string `json:"startedAt,omitempty"`
}

// SearchHit describes one full-text match across the Vault.
type SearchHit struct {
	RelPath  string `json:"relPath"`
	Title    string `json:"title"`
	Folder   string `json:"folder"`
	LineNum  int    `json:"lineNum"`
	Snippet  string `json:"snippet"`
	Date     string `json:"date,omitempty"`
	Status   string `json:"status,omitempty"`
}

// LinkRef describes a backlink or repeat lineage link pointing to a target document.
type LinkRef struct {
	SourceRel   string `json:"sourceRel"`
	SourceTitle string `json:"sourceTitle"`
	SourceDate  string `json:"sourceDate,omitempty"`
	Kind        string `json:"kind"` // "wikilink" | "repeat_of"
}

// IndexedRelation caches one explicit inline or attachment scientific relation for fast bidirectional lookup.
type IndexedRelation struct {
	RelPath   string `json:"relPath"`
	Asset     string `json:"asset"`
	ObjectID  string `json:"objectId"`
	SubTarget string `json:"subTarget,omitempty"`
	Timepoint string `json:"timepoint,omitempty"`
	FOV       int    `json:"fov,omitempty"`
	Role      string `json:"role,omitempty"`
	Line      int    `json:"line,omitempty"`
	Valid     bool   `json:"valid"`
}

// BasesQuery defines structured filtering for cross-experiment LabBases queries.
type BasesQuery struct {
	FolderPrefix string `json:"folderPrefix,omitempty"`
	Status       string `json:"status,omitempty"`
	Tag          string `json:"tag,omitempty"`
	Keyword      string `json:"keyword,omitempty"`
}

// BasesRow is one normalized row returned by QueryBases.
type BasesRow struct {
	RelPath    string   `json:"relPath"`
	Title      string   `json:"title"`
	Folder     string   `json:"folder"`
	Date       string   `json:"date"`
	Status     string   `json:"status"`
	GroupCount int      `json:"groupCount"`
	StepCount  int      `json:"stepCount"`
	Tags       []string `json:"tags,omitempty"`
	RepeatOf   string   `json:"repeatOf,omitempty"`
}

type runSearchEntry struct {
	badge     string
	text      string
	lowerText string
}

type cachedRunFile struct {
	modTimeUnix int64
	size        int64
	designRel   string
	designTitle string
	runID       string
	runNumber   int
	entries     []runSearchEntry
}

// VaultIndex provides incremental caching, inverted bigram/trigram full-text search,
// backlinks, global timer aggregation, and cross-experiment LabBases queries over a local Vault.
type VaultIndex struct {
	mu          sync.RWMutex
	vault       *Vault
	docs        map[string]IndexedDoc
	sortedKeys  []string
	keysDirty   bool
	linesDirty  bool
	ngrams      map[uint64][]uint32
	ngramsBuilt bool
	docIDByRel  map[string]uint32
	relByDocID  []string
	docNgramSet []map[uint64]struct{}
	cacheDirty  bool
	saveTimer   *time.Timer
	saveMu      sync.Mutex
	semMu       sync.RWMutex
	semCache    map[string]semanticDocEntry
	runCacheMu  sync.Mutex
	runCache    map[string]cachedRunFile
}

// NewVaultIndex creates (and loads any cached `.asterlab/cache/index.json` for) v.
func NewVaultIndex(v *Vault) *VaultIndex {
	idx := &VaultIndex{
		vault: v,
		docs:  map[string]IndexedDoc{},
	}
	idx.loadCache()
	return idx
}

func (idx *VaultIndex) cachePath() string {
	return idx.vault.systemPath(filepath.FromSlash(IndexCacheFile))
}

func (idx *VaultIndex) loadCache() {
	if idx == nil || idx.vault == nil {
		return
	}
	raw, err := os.ReadFile(idx.cachePath())
	if err != nil {
		return
	}
	var env indexCacheFile
	if json.Unmarshal(raw, &env) == nil && env.SchemaVersion == IndexCacheSchemaVersion && env.Docs != nil {
		for k, d := range env.Docs {
			d.lowerTitle = strings.ToLower(d.Title)
			d.lowerHeader = buildLowerHeader(d.Title, d.Folder, d.PantryCodes)
			d.linesLoaded = false
			env.Docs[k] = d
		}
		idx.mu.Lock()
		idx.docs = env.Docs
		idx.keysDirty = true
		idx.ngramsBuilt = false
		idx.linesDirty = len(env.Docs) > 0
		idx.mu.Unlock()
	}
	// Legacy bare-map caches (v0.1.16) or mismatched schema versions are intentionally
	// discarded so Refresh() re-indexes all files with modern AsterML semantics.
}

func (idx *VaultIndex) scheduleSaveCacheLocked() {
	if idx == nil || idx.vault == nil {
		return
	}
	idx.cacheDirty = true
	if idx.saveTimer == nil {
		idx.saveTimer = time.AfterFunc(indexSaveDebounceDelay, func() {
			_ = idx.FlushCache()
		})
		return
	}
	idx.saveTimer.Reset(indexSaveDebounceDelay)
}

// FlushCache writes any pending dirty index cache snapshot to disk immediately.
func (idx *VaultIndex) FlushCache() error {
	if idx == nil || idx.vault == nil {
		return nil
	}
	idx.mu.Lock()
	if idx.saveTimer != nil {
		idx.saveTimer.Stop()
		idx.saveTimer = nil
	}
	if !idx.cacheDirty {
		idx.mu.Unlock()
		return nil
	}
	idx.cacheDirty = false
	docsCopy := make(map[string]IndexedDoc, len(idx.docs))
	for k, d := range idx.docs {
		docsCopy[k] = d
	}
	cachePath := idx.cachePath()
	idx.mu.Unlock()

	idx.saveMu.Lock()
	defer idx.saveMu.Unlock()
	data, err := json.Marshal(indexCacheFile{
		SchemaVersion: IndexCacheSchemaVersion,
		Docs:          docsCopy,
	})
	if err != nil {
		idx.mu.Lock()
		idx.cacheDirty = true
		idx.mu.Unlock()
		return err
	}
	if err := asterdoc.WriteFileAtomic(cachePath, data); err != nil {
		idx.mu.Lock()
		idx.cacheDirty = true
		idx.mu.Unlock()
		return err
	}
	return nil
}

// Refresh incrementally re-indexes only `.asterml` files whose ModTime or Size changed.
func (idx *VaultIndex) Refresh() error {
	if idx == nil || idx.vault == nil {
		return nil
	}
	_, files, err := idx.vault.ScanTree()
	if err != nil {
		return err
	}
	return idx.RefreshWithEntries(files)
}

// RefreshWithEntries incrementally re-indexes using already-scanned FileEntry values,
// eliminating duplicate full-vault ScanTree() disk walks.
func (idx *VaultIndex) RefreshWithEntries(files []FileEntry) error {
	if idx == nil || idx.vault == nil {
		return nil
	}
	present := make(map[string]bool, len(files))
	idx.mu.Lock()

	dirty := false
	for _, f := range files {
		if f.IsAsset {
			continue
		}
		present[f.RelPath] = true
		mtime := f.ModTime.UnixNano()
		if existing, ok := idx.docs[f.RelPath]; ok && existing.ModTimeUnix == mtime && existing.Size == f.Size {
			continue
		}
		rawBytes, rErr := os.ReadFile(f.AbsPath)
		if rErr != nil {
			continue
		}
		rec := indexOneSource(f, string(rawBytes), mtime)
		idx.docs[f.RelPath] = rec
		if idx.ngramsBuilt {
			idx.indexDocNgramsLocked(f.RelPath, rec)
		}
		dirty = true
	}
	for k := range idx.docs {
		if !present[k] {
			delete(idx.docs, k)
			if idx.docIDByRel != nil {
				if id, ok := idx.docIDByRel[k]; ok {
					idx.relByDocID[id] = ""
					idx.docNgramSet[id] = nil
					delete(idx.docIDByRel, k)
				}
			}
			dirty = true
		}
	}
	if dirty {
		idx.keysDirty = true
		idx.cacheDirty = true
	}
	idx.mu.Unlock()
	if dirty {
		_ = idx.FlushCache()
	}
	return nil
}

// UpsertSource updates the in-memory index entry immediately and debounces cache persistence.
func (idx *VaultIndex) UpsertSource(relPath, source string) {
	if idx == nil || idx.vault == nil || relPath == "" {
		return
	}
	abs := idx.vault.AbsPath(relPath)
	var mtime, size int64
	if st, err := os.Stat(abs); err == nil {
		mtime = st.ModTime().UnixNano()
		size = st.Size()
	} else {
		mtime = time.Now().UnixNano()
		size = int64(len(source))
	}
	folder := filepath.ToSlash(filepath.Dir(relPath))
	if folder == "." {
		folder = ""
	}
	fe := FileEntry{
		RelPath:    relPath,
		AbsPath:    abs,
		Name:       strings.TrimSuffix(filepath.Base(relPath), filepath.Ext(relPath)),
		Folder:     folder,
		IsTemplate: folder == TemplatesDirName || strings.HasPrefix(folder, TemplatesDirName+"/"),
		Size:       size,
	}
	rec := indexOneSource(fe, source, mtime)
	idx.mu.Lock()
	if _, existed := idx.docs[relPath]; !existed {
		idx.keysDirty = true
	}
	idx.docs[relPath] = rec
	if idx.ngramsBuilt {
		idx.indexDocNgramsLocked(relPath, rec)
	}
	idx.scheduleSaveCacheLocked()
	idx.mu.Unlock()
}

func indexOneSource(f FileEntry, src string, mtime int64) IndexedDoc {
	fm, _, _ := asterdoc.ScanFrontmatter(src)
	title := strings.TrimSpace(fm.Title)
	if title == "" {
		title = f.Name
	}
	status := normalizeStatus(fm.Stage)
	if status == "" {
		status = f.Status
	}
	date := asterdoc.NormalizeDateYMD(fm.ScheduledDate)
	if date == "" {
		date = f.Date
	}

	var steps []string
	var stepSummaries []IndexedStepSummary
	var pantryCodes []string
	var cageCodes []string
	var timers []VaultTimerEntry
	var relations []IndexedRelation
	groupCount := 0
	handsOnMin := 0
	totalSpanMin := 0

	pantrySeen := map[string]bool{}
	addPantry := func(c string) {
		c = strings.TrimSpace(c)
		if c != "" && !pantrySeen[c] {
			pantrySeen[c] = true
			pantryCodes = append(pantryCodes, c)
		}
	}
	cageSeen := map[string]bool{}
	addCage := func(c string) {
		c = strings.TrimSpace(c)
		if c != "" && !cageSeen[c] {
			cageSeen[c] = true
			cageCodes = append(cageCodes, c)
		}
	}

	if strings.Contains(src, "pantry") {
		for _, c := range extractInlineResourceRefs(src, reInlinePantryRef) {
			addPantry(c)
		}
	}
	if strings.Contains(src, "cage") {
		for _, c := range extractInlineResourceRefs(src, reInlineCageRef) {
			addCage(c)
		}
	}

	if parsed, _ := asterdoc.ParseResilient(src); parsed != nil {
		graph := asterdoc.BuildSciGraph(parsed)
		proj := asterdoc.ProjectSchedule(parsed, graph, time.Now())
		handsOnMin = (proj.HandsOnSec + 59) / 60
		totalSpanMin = (proj.TotalSpanSec + 59) / 60

		if graph != nil {
			groupCount = len(graph.Groups)
		}
		for _, st := range proj.Steps {
			steps = append(steps, firstNonEmptyStr(st.Title, st.StepID))
			var pRFC, fRFC, aRFC, cRFC, wRFC string
			if !st.PlannedAt.IsZero() {
				pRFC = st.PlannedAt.Format(time.RFC3339)
			}
			if !st.ForecastAt.IsZero() {
				fRFC = st.ForecastAt.Format(time.RFC3339)
			}
			if !st.ActualAt.IsZero() {
				aRFC = st.ActualAt.Format(time.RFC3339)
			}
			if !st.CompletedAt.IsZero() {
				cRFC = st.CompletedAt.Format(time.RFC3339)
			}
			if !st.WindowEnd.IsZero() {
				wRFC = st.WindowEnd.Format(time.RFC3339)
			}
			var durMin, handsOnStepMin int
			if st.DurationSec > 0 {
				durMin = (st.DurationSec + 59) / 60
			}
			if st.HandsOnSec > 0 {
				handsOnStepMin = (st.HandsOnSec + 59) / 60
			}
			stepSummaries = append(stepSummaries, IndexedStepSummary{
				StepID:          st.StepID,
				Number:          st.Number,
				Title:           st.Title,
				ActionKind:      string(st.ActionKind),
				TimeConstraint:  string(st.TimeConstraint),
				Status:          string(st.Status),
				PlannedAtRFC:    pRFC,
				ForecastAtRFC:   fRFC,
				ActualAtRFC:     aRFC,
				CompletedAtRFC:  cRFC,
				WindowEndRFC:    wRFC,
				ChecksDone:      st.ChecksDone,
				ChecksTotal:     st.ChecksTotal,
				HasRunningTimer: st.HasRunningTimer,
				RunningTimerID:  st.RunningTimerID,
				ObsCount:        len(st.Observations),
				DurationMin:     durMin,
				HandsOnMin:      handsOnStepMin,
				DayOffset:       st.DayOffset,
			})
		}
		for _, tm := range proj.ActiveTimers {
			timers = append(timers, VaultTimerEntry{
				RelPath:    f.RelPath,
				DocTitle:   title,
				StepID:     tm.StepID,
				TimerID:    tm.TimerID,
				Title:      tm.Title,
				Status:     tm.Status,
				Mode:       tm.Mode,
				PlannedSec: tm.PlannedSec,
				ElapsedSec: tm.ElapsedSec,
				StartedAt:  tm.StartedAt,
			})
		}
		for _, m := range parsed.Modules {
			switch m.Kind {
			case "material":
				if pc, _ := m.Data["pantry_code"].(string); pc != "" {
					addPantry(pc)
				}
			case "group":
				if groupCount == 0 {
					groupCount++
				}
			}
		}
		if strings.Contains(src, "[[") || strings.Contains(src, "](") || strings.Contains(src, "attachment") || strings.Contains(src, "figure") || strings.Contains(src, "relations") {
			for _, rr := range asterdoc.ResolveRelations(parsed) {
				for _, tc := range rr.Contexts {
					relations = append(relations, IndexedRelation{
						RelPath:   f.RelPath,
						Asset:     rr.Asset,
						ObjectID:  tc.ObjectID,
						SubTarget: tc.SubTarget,
						Timepoint: rr.Timepoint,
						FOV:       rr.FOV,
						Role:      rr.Role,
						Line:      rr.Line,
						Valid:     tc.Valid,
					})
				}
			}
		}
	}

	normSrc := src
	if strings.ContainsRune(src, '\r') {
		normSrc = strings.ReplaceAll(src, "\r\n", "\n")
	}
	rawLines := strings.Split(normSrc, "\n")
	lines, lowerLines, preview := splitNonEmptyLines(rawLines)

	var wikiLinks []string
	if strings.Contains(src, "[[") {
		wikiLinks = ExtractWikiLinks(src)
	}

	return IndexedDoc{
		RelPath:       f.RelPath,
		Title:         title,
		Folder:        f.Folder,
		Date:          date,
		StartTime:     fm.StartTime,
		Status:        status,
		RepeatOf:      strings.TrimSpace(fm.RepeatOf),
		PlanSnapshot:  strings.TrimSpace(fm.PlanSnapshot),
		Tags:          append([]string(nil), fm.Tags...),
		IsTemplate:    f.IsTemplate,
		Steps:         steps,
		StepSummaries: stepSummaries,
		PantryCodes:   pantryCodes,
		CageCodes:     cageCodes,
		WikiLinks:     wikiLinks,
		Relations:     relations,
		ActiveTimers:  timers,
		GroupCount:    groupCount,
		HandsOnMin:    handsOnMin,
		TotalSpanMin:  totalSpanMin,
		Preview:       preview,
		Lines:         lines,
		ModTimeUnix:   mtime,
		Size:          f.Size,
		lowerTitle:    strings.ToLower(title),
		lowerHeader:   buildLowerHeader(title, f.Folder, pantryCodes),
		lowerLines:    lowerLines,
		linesLoaded:   true,
	}
}

func buildLowerHeader(title, folder string, pantryCodes []string) string {
	if len(pantryCodes) == 0 {
		return strings.ToLower(title + " " + folder + " ")
	}
	return strings.ToLower(title + " " + folder + " " + strings.Join(pantryCodes, " "))
}

func splitNonEmptyLines(rawLines []string) (lines, lowerLines []string, preview string) {
	lines = make([]string, 0, len(rawLines))
	lowerLines = make([]string, 0, len(rawLines))
	inFence := false
	for _, ln := range rawLines {
		tr := strings.TrimSpace(ln)
		if tr == "" {
			continue
		}
		lines = append(lines, tr)
		lowerLines = append(lowerLines, strings.ToLower(tr))
		if preview == "" {
			if strings.HasPrefix(tr, "```") {
				inFence = !inFence
				continue
			}
			if !inFence && tr != "---" && !strings.HasPrefix(tr, "#") && !strings.HasPrefix(tr, "asterml:") && !strings.HasPrefix(tr, "id:") && !strings.HasPrefix(tr, "schema:") {
				if len([]rune(tr)) > 96 {
					preview = string([]rune(tr)[:96]) + "…"
				} else {
					preview = tr
				}
			}
		}
	}
	return lines, lowerLines, preview
}

// packBigram packs two Unicode runes (each <= 0x10FFFF, 21 bits) with tag bit 63 = 0.
func packBigram(r0, r1 rune) uint64 {
	return (uint64(r0) << 21) | uint64(r1)
}

// packTrigram packs three Unicode runes (each <= 0x10FFFF, 21 bits) with tag bit 63 = 1.
func packTrigram(r0, r1, r2 rune) uint64 {
	return (uint64(1) << 63) | (uint64(r0) << 42) | (uint64(r1) << 21) | uint64(r2)
}

// emitTextNgrams invokes fn for every 2-rune non-ASCII bigram (e.g. CJK) and 3-rune trigram in s.
// Expects s to already be lowercased.
func emitTextNgrams(s string, fn func(uint64)) {
	var r0, r1 rune
	count := 0
	for _, r := range s {
		if count >= 1 && r1 >= 0x80 && r >= 0x80 {
			fn(packBigram(r1, r))
		}
		if count >= 2 {
			fn(packTrigram(r0, r1, r))
		}
		r0, r1 = r1, r
		count++
	}
}

func extractQueryNgrams(q string) []uint64 {
	var out []uint64
	seen := make(map[uint64]struct{}, 16)
	emitTextNgrams(q, func(g uint64) {
		if _, ok := seen[g]; !ok {
			seen[g] = struct{}{}
			out = append(out, g)
		}
	})
	return out
}

func (idx *VaultIndex) ensureSortedKeysLocked() {
	if !idx.keysDirty {
		return
	}
	keys := idx.sortedKeys[:0]
	if cap(keys) < len(idx.docs) {
		keys = make([]string, 0, len(idx.docs))
	}
	for k := range idx.docs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	idx.sortedKeys = keys
	idx.keysDirty = false
}

func (idx *VaultIndex) ensureSearchStructures() {
	idx.mu.RLock()
	ready := !idx.keysDirty && !idx.linesDirty && idx.ngramsBuilt
	idx.mu.RUnlock()
	if ready {
		return
	}

	idx.mu.Lock()
	defer idx.mu.Unlock()

	if idx.linesDirty && idx.vault != nil {
		for k, d := range idx.docs {
			if d.linesLoaded {
				continue
			}
			rawBytes, err := os.ReadFile(idx.vault.AbsPath(d.RelPath))
			if err != nil {
				d.linesLoaded = true
				idx.docs[k] = d
				continue
			}
			rawLines := strings.Split(strings.ReplaceAll(string(rawBytes), "\r\n", "\n"), "\n")
			lines, lowerLines, preview := splitNonEmptyLines(rawLines)
			d.Lines = lines
			d.lowerLines = lowerLines
			if d.Preview == "" {
				d.Preview = preview
			}
			d.linesLoaded = true
			idx.docs[k] = d
		}
		idx.linesDirty = false
	}
	idx.ensureSortedKeysLocked()
	if !idx.ngramsBuilt {
		idx.rebuildNgramsLocked()
	}
}

func (idx *VaultIndex) rebuildNgramsLocked() {
	idx.ngrams = make(map[uint64][]uint32, len(idx.docs)*16)
	idx.docIDByRel = make(map[string]uint32, len(idx.docs))
	idx.relByDocID = make([]string, 0, len(idx.docs))
	idx.docNgramSet = make([]map[uint64]struct{}, 0, len(idx.docs))
	for _, k := range idx.sortedKeys {
		d := idx.docs[k]
		if d.IsTemplate {
			continue
		}
		idx.indexDocNgramsLocked(k, d)
	}
	idx.ngramsBuilt = true
}

func (idx *VaultIndex) indexDocNgramsLocked(rel string, d IndexedDoc) {
	if d.IsTemplate {
		if id, ok := idx.docIDByRel[rel]; ok {
			idx.relByDocID[id] = ""
			idx.docNgramSet[id] = nil
			delete(idx.docIDByRel, rel)
		}
		return
	}
	id, ok := idx.docIDByRel[rel]
	if !ok {
		id = uint32(len(idx.relByDocID))
		idx.docIDByRel[rel] = id
		idx.relByDocID = append(idx.relByDocID, rel)
		idx.docNgramSet = append(idx.docNgramSet, nil)
	}
	seen := idx.docNgramSet[id]
	if seen == nil {
		seen = make(map[uint64]struct{}, len(d.lowerLines)*8+16)
		idx.docNgramSet[id] = seen
	}
	add := func(g uint64) {
		if _, exists := seen[g]; exists {
			return
		}
		seen[g] = struct{}{}
		idx.ngrams[g] = append(idx.ngrams[g], id)
	}
	emitTextNgrams(d.lowerHeader, add)
	for _, ln := range d.lowerLines {
		emitTextNgrams(ln, add)
	}
}

func (idx *VaultIndex) candidateKeysLocked(q string, qNgrams []uint64) []string {
	if len(qNgrams) == 0 || !idx.ngramsBuilt {
		idx.ensureSortedKeysLocked()
		return idx.sortedKeys
	}
	lists := make([][]uint32, 0, len(qNgrams))
	for _, g := range qNgrams {
		p := idx.ngrams[g]
		if len(p) == 0 {
			return nil
		}
		lists = append(lists, p)
	}
	sort.Slice(lists, func(i, j int) bool { return len(lists[i]) < len(lists[j]) })

	// Intersect shortest posting lists first.
	cands := make([]uint32, 0, len(lists[0]))
	for _, id := range lists[0] {
		if int(id) < len(idx.relByDocID) && idx.relByDocID[id] != "" {
			cands = append(cands, id)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	for _, nextList := range lists[1:] {
		if len(cands) == 0 {
			return nil
		}
		present := make(map[uint32]struct{}, len(nextList))
		for _, id := range nextList {
			present[id] = struct{}{}
		}
		dst := cands[:0]
		for _, id := range cands {
			if _, ok := present[id]; ok {
				dst = append(dst, id)
			}
		}
		cands = dst
	}
	if len(cands) == 0 {
		return nil
	}
	keys := make([]string, 0, len(cands))
	for _, id := range cands {
		if rel := idx.relByDocID[id]; rel != "" {
			keys = append(keys, rel)
		}
	}
	if len(keys) > 1 {
		sort.Strings(keys)
	}
	return keys
}

// SearchFullText searches titles, steps, metadata, every line of non-template `.asterml` files,
// and persisted `.asterlab/runs/` execution records (deviations, observations, notes, and review conclusions).
func (idx *VaultIndex) SearchFullText(query string, limit int) []SearchHit {
	q := strings.ToLower(strings.TrimSpace(query))
	if idx == nil || q == "" {
		return nil
	}
	if limit <= 0 {
		limit = 50
	}

	idx.ensureSearchStructures()
	qNgrams := extractQueryNgrams(q)

	var hits []SearchHit
	seen := map[string]bool{}
	addHit := func(h SearchHit) {
		key := h.RelPath + "\x00" + h.Snippet
		if seen[key] {
			return
		}
		seen[key] = true
		hits = append(hits, h)
	}

	idx.mu.RLock()
	keys := idx.candidateKeysLocked(q, qNgrams)

	for _, k := range keys {
		d, ok := idx.docs[k]
		if !ok || d.IsTemplate {
			continue
		}
		if strings.Contains(d.lowerHeader, q) {
			addHit(SearchHit{
				RelPath: d.RelPath,
				Title:   d.Title,
				Folder:  d.Folder,
				LineNum: 0,
				Snippet: fmt.Sprintf("%s · %s", firstNonEmptyStr(d.Folder, "根目录"), firstNonEmptyStr(d.Date, "未排期")),
				Date:    d.Date,
				Status:  d.Status,
			})
			if len(hits) >= limit {
				idx.mu.RUnlock()
				return hits
			}
			continue
		}
		for li, lln := range d.lowerLines {
			if strings.Contains(lln, q) {
				rawLine := lln
				if li < len(d.Lines) {
					rawLine = d.Lines[li]
				}
				addHit(SearchHit{
					RelPath: d.RelPath,
					Title:   d.Title,
					Folder:  d.Folder,
					LineNum: li + 1,
					Snippet: truncateMatchSnippet(rawLine, q, 110),
					Date:    d.Date,
					Status:  d.Status,
				})
				break
			}
		}
		if len(hits) >= limit {
			idx.mu.RUnlock()
			return hits
		}
	}
	idx.mu.RUnlock()

	if len(hits) >= limit || idx.vault == nil {
		return hits
	}

	runFiles := idx.loadRunSearchEntries()
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	for _, rf := range runFiles {
		d, hasDoc := idx.docs[rf.designRel]
		if hasDoc && d.IsTemplate {
			continue
		}
		title := rf.designTitle
		folder := filepath.ToSlash(filepath.Dir(rf.designRel))
		if folder == "." {
			folder = ""
		}
		date := ""
		status := ""
		if hasDoc {
			if strings.TrimSpace(d.Title) != "" {
				title = d.Title
			}
			folder = d.Folder
			date = d.Date
			status = d.Status
		}
		if strings.TrimSpace(title) == "" {
			title = strings.TrimSuffix(filepath.Base(rf.designRel), filepath.Ext(rf.designRel))
		}
		for _, ent := range rf.entries {
			if !strings.Contains(ent.lowerText, q) {
				continue
			}
			prefix := fmt.Sprintf("%s · 第 %d 次执行：", ent.badge, rf.runNumber)
			if rf.runNumber <= 0 {
				prefix = ent.badge + "："
			}
			snip := prefix + truncateMatchSnippet(ent.text, q, 110)
			addHit(SearchHit{
				RelPath: rf.designRel,
				Title:   title,
				Folder:  folder,
				LineNum: 0,
				Snippet: snip,
				Date:    date,
				Status:  status,
			})
			if len(hits) >= limit {
				return hits
			}
		}
	}
	return hits
}

func truncateMatchSnippet(raw, lowerQuery string, maxRunes int) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	qRunes := []rune(lowerQuery)
	lowerRunes := []rune(strings.ToLower(s))
	matchIdx := -1
	if len(qRunes) > 0 && len(qRunes) <= len(lowerRunes) {
		for i := 0; i <= len(lowerRunes)-len(qRunes); i++ {
			match := true
			for j := range qRunes {
				if lowerRunes[i+j] != qRunes[j] {
					match = false
					break
				}
			}
			if match {
				matchIdx = i
				break
			}
		}
	}
	if matchIdx < 0 || matchIdx+len(qRunes) <= maxRunes {
		return string(runes[:maxRunes]) + "…"
	}
	start := matchIdx - maxRunes/3
	if start < 0 {
		start = 0
	}
	end := start + maxRunes
	if end > len(runes) {
		end = len(runes)
		start = end - maxRunes
		if start < 0 {
			start = 0
		}
	}
	out := string(runes[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out
}

func extractRunSearchEntries(run *asterdoc.ScientificRun) []runSearchEntry {
	var out []runSearchEntry
	add := func(badge, text string) {
		t := strings.TrimSpace(text)
		if t == "" {
			return
		}
		out = append(out, runSearchEntry{
			badge:     badge,
			text:      t,
			lowerText: strings.ToLower(t),
		})
	}
	for _, dev := range run.Deviations {
		badge := "运行记录"
		switch dev.Kind {
		case "deviation":
			badge = "运行偏离"
		case "observation":
			badge = "现场观察"
		case "outlier_well":
			if strings.TrimSpace(dev.WellID) != "" {
				badge = "异常孔 " + strings.TrimSpace(dev.WellID)
			} else {
				badge = "异常孔"
			}
		case "outlier_well_cleared":
			if strings.TrimSpace(dev.WellID) != "" {
				badge = "恢复孔 " + strings.TrimSpace(dev.WellID)
			} else {
				badge = "恢复孔"
			}
		}
		add(badge, dev.Content)
	}
	add("复盘结论", run.Conclusion)
	add("下次改进", run.NextIterationNote)
	add("提前终止", run.TerminationReason)
	for _, op := range run.Operations {
		opLabel := strings.TrimSpace(op.Title)
		withOp := func(base string) string {
			if opLabel == "" {
				return base
			}
			return base + "（" + opLabel + "）"
		}
		add(withOp("执行备注"), op.ActualNote)
		add(withOp("跳过步骤"), op.SkipReason)
		if op.Readout != nil {
			add(withOp("读数备注"), op.Readout.Note)
		}
		for _, am := range op.Amendments {
			parts := make([]string, 0, 3)
			if s := strings.TrimSpace(am.Reason); s != "" {
				parts = append(parts, s)
			}
			if s := strings.TrimSpace(am.BeforeSummary); s != "" {
				parts = append(parts, s)
			}
			if s := strings.TrimSpace(am.AfterSummary); s != "" {
				parts = append(parts, s)
			}
			if len(parts) > 0 {
				add(withOp("实测更正"), strings.Join(parts, " → "))
			}
		}
	}
	return out
}

func (idx *VaultIndex) loadRunSearchEntries() []cachedRunFile {
	if idx == nil || idx.vault == nil || idx.vault.Root == "" {
		return nil
	}
	dir := idx.vault.runsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			idx.runCacheMu.Lock()
			idx.runCache = nil
			idx.runCacheMu.Unlock()
		}
		return nil
	}

	present := make(map[string]bool, len(entries))
	out := make([]cachedRunFile, 0, len(entries))

	idx.runCacheMu.Lock()
	if idx.runCache == nil {
		idx.runCache = map[string]cachedRunFile{}
	}
	for _, de := range entries {
		name := de.Name()
		lower := strings.ToLower(name)
		if de.IsDir() || strings.Contains(lower, ".sync-conflict-") || !strings.HasSuffix(lower, ".json") {
			continue
		}
		info, iErr := de.Info()
		if iErr != nil {
			continue
		}
		present[name] = true
		mtime := info.ModTime().UnixNano()
		size := info.Size()
		if cached, ok := idx.runCache[name]; ok && cached.modTimeUnix == mtime && cached.size == size {
			if cached.designRel != "" && len(cached.entries) > 0 {
				out = append(out, cached)
			}
			continue
		}
		raw, rErr := os.ReadFile(filepath.Join(dir, name))
		if rErr != nil {
			continue
		}
		var run asterdoc.ScientificRun
		if json.Unmarshal(raw, &run) != nil {
			continue
		}
		cf := cachedRunFile{
			modTimeUnix: mtime,
			size:        size,
			designRel:   normalizeRunDesignRelPath(run.DesignRelPath),
			designTitle: strings.TrimSpace(run.DesignTitle),
			runID:       strings.TrimSpace(run.RunID),
			runNumber:   run.RunNumber,
			entries:     extractRunSearchEntries(&run),
		}
		idx.runCache[name] = cf
		if cf.designRel != "" && len(cf.entries) > 0 {
			out = append(out, cf)
		}
	}
	for k := range idx.runCache {
		if !present[k] {
			delete(idx.runCache, k)
		}
	}
	idx.runCacheMu.Unlock()

	sort.Slice(out, func(i, j int) bool {
		if out[i].designRel != out[j].designRel {
			return out[i].designRel < out[j].designRel
		}
		if out[i].runNumber != out[j].runNumber {
			return out[i].runNumber < out[j].runNumber
		}
		return out[i].runID < out[j].runID
	})
	return out
}

// BacklinksFor returns all experiments referencing targetRel via [[wikilinks]] or `repeat_of`.
func (idx *VaultIndex) BacklinksFor(targetRel string) []LinkRef {
	if idx == nil || strings.TrimSpace(targetRel) == "" {
		return nil
	}
	norm := strings.TrimSuffix(filepath.ToSlash(targetRel), ".asterml")
	base := strings.TrimSuffix(filepath.Base(targetRel), filepath.Ext(targetRel))
	idx.mu.RLock()
	targetTitle := base
	if td, ok := idx.docs[targetRel]; ok && td.Title != "" {
		targetTitle = td.Title
	}
	var out []LinkRef
	for rel, d := range idx.docs {
		if rel == targetRel {
			continue
		}
		if d.RepeatOf != "" && (d.RepeatOf == targetRel || d.RepeatOf == norm || strings.EqualFold(d.RepeatOf, base) || strings.EqualFold(d.RepeatOf, targetTitle)) {
			out = append(out, LinkRef{SourceRel: rel, SourceTitle: d.Title, SourceDate: d.Date, Kind: "repeat_of"})
			continue
		}
		for _, wl := range d.WikiLinks {
			wNorm := strings.TrimSuffix(filepath.ToSlash(wl), ".asterml")
			if wNorm == norm || strings.EqualFold(wNorm, base) || strings.EqualFold(wNorm, targetTitle) {
				out = append(out, LinkRef{SourceRel: rel, SourceTitle: d.Title, SourceDate: d.Date, Kind: "wikilink"})
				break
			}
		}
	}
	idx.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].SourceTitle < out[j].SourceTitle })
	return out
}

// RelationsFor returns cached bidirectional relations targeting (objectID, subTarget).
// When relPath is empty, searches across all Vault documents.
func (idx *VaultIndex) RelationsFor(relPath, objectID, subTarget string) []IndexedRelation {
	if idx == nil || strings.TrimSpace(objectID) == "" {
		return nil
	}
	objectID = strings.TrimSpace(objectID)
	subTarget = strings.ToUpper(strings.TrimSpace(subTarget))
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	var out []IndexedRelation
	for p, d := range idx.docs {
		if relPath != "" && p != relPath {
			continue
		}
		for _, r := range d.Relations {
			if r.ObjectID != objectID {
				continue
			}
			if subTarget != "" && !strings.EqualFold(r.SubTarget, subTarget) {
				continue
			}
			out = append(out, r)
		}
	}
	return out
}

// ActiveTimers aggregates running/paused timers across all Vault `.asterml` files.
func (idx *VaultIndex) ActiveTimers() []VaultTimerEntry {
	if idx == nil {
		return nil
	}
	idx.mu.RLock()
	var out []VaultTimerEntry
	for _, d := range idx.docs {
		if d.IsTemplate {
			continue
		}
		out = append(out, d.ActiveTimers...)
	}
	idx.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Status != out[j].Status {
			return out[i].Status == "running"
		}
		return out[i].DocTitle < out[j].DocTitle
	})
	return out
}

// QueryBases executes a structured cross-experiment query over indexed metadata (LabBases foundation).
func (idx *VaultIndex) QueryBases(q BasesQuery) []BasesRow {
	if idx == nil {
		return nil
	}
	kw := strings.ToLower(strings.TrimSpace(q.Keyword))
	idx.mu.RLock()
	var rows []BasesRow
	for _, d := range idx.docs {
		if d.IsTemplate {
			continue
		}
		if q.FolderPrefix != "" && !strings.HasPrefix(d.Folder, q.FolderPrefix) {
			continue
		}
		if q.Status != "" && d.Status != q.Status {
			continue
		}
		if q.Tag != "" {
			hasTag := false
			for _, tg := range d.Tags {
				if strings.EqualFold(tg, q.Tag) {
					hasTag = true
					break
				}
			}
			if !hasTag {
				continue
			}
		}
		if kw != "" && !strings.Contains(strings.ToLower(d.Title+" "+d.Folder+" "+strings.Join(d.Steps, " ")), kw) {
			continue
		}
		rows = append(rows, BasesRow{
			RelPath:    d.RelPath,
			Title:      d.Title,
			Folder:     d.Folder,
			Date:       d.Date,
			Status:     d.Status,
			GroupCount: d.GroupCount,
			StepCount:  len(d.Steps),
			Tags:       append([]string(nil), d.Tags...),
			RepeatOf:   d.RepeatOf,
		})
	}
	idx.mu.RUnlock()
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date > rows[j].Date
		}
		return rows[i].Title < rows[j].Title
	})
	return rows
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func intFromAny(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func durationSecondsFromMap(raw any) int {
	m, _ := raw.(map[string]any)
	if m == nil {
		return 0
	}
	var v float64
	switch n := m["value"].(type) {
	case int:
		v = float64(n)
	case float64:
		v = n
	}
	u, _ := m["unit"].(string)
	switch strings.TrimSpace(u) {
	case "h":
		return int(v * 3600)
	case "min":
		return int(v * 60)
	case "d":
		return int(v * 86400)
	default:
		return int(v)
	}
}

var (
	reInlinePantryRef = regexp.MustCompile(`(?:@pantry\.|#pantry:|pantry_code:\s*)([A-Za-z0-9._-]+)`)
	reInlineCageRef   = regexp.MustCompile(`(?:@cage\.|#cage:|cage_code:\s*)([A-Za-z0-9._-]+)`)
)

func extractInlineResourceRefs(src string, re *regexp.Regexp) []string {
	if src == "" || re == nil {
		return nil
	}
	matches := re.FindAllStringSubmatch(src, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, 0, len(matches))
	seen := map[string]bool{}
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		code := strings.TrimSpace(m[1])
		if code != "" && !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out
}

// DocByRelPath returns the cached IndexedDoc snapshot for relPath if present.
func (idx *VaultIndex) DocByRelPath(relPath string) (IndexedDoc, bool) {
	if idx == nil || strings.TrimSpace(relPath) == "" {
		return IndexedDoc{}, false
	}
	norm := filepath.ToSlash(strings.TrimSpace(relPath))
	idx.mu.RLock()
	d, ok := idx.docs[norm]
	idx.mu.RUnlock()
	return d, ok
}

// DocsUsingPantry returns all indexed non-template documents referencing pantryCode.
func (idx *VaultIndex) DocsUsingPantry(pantryCode string) []DocRef {
	return idx.docsUsingResource(pantryCode, false)
}

// DocsUsingCage returns all indexed non-template documents referencing cageCode.
func (idx *VaultIndex) DocsUsingCage(cageCode string) []DocRef {
	return idx.docsUsingResource(cageCode, true)
}

func (idx *VaultIndex) docsUsingResource(code string, cage bool) []DocRef {
	want := strings.TrimSpace(code)
	if idx == nil || want == "" {
		return nil
	}
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	var out []DocRef
	for _, d := range idx.docs {
		if d.IsTemplate {
			continue
		}
		list := d.PantryCodes
		if cage {
			list = d.CageCodes
		}
		for _, c := range list {
			if strings.EqualFold(strings.TrimSpace(c), want) {
				out = append(out, DocRef{
					RelPath: d.RelPath,
					Title:   d.Title,
					Folder:  d.Folder,
					Date:    d.Date,
					Status:  d.Status,
				})
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date > out[j].Date
		}
		return out[i].RelPath < out[j].RelPath
	})
	return out
}

// SelectResumeStepFromSummaries chooses the canonical resume step ID using
// asterdoc.SelectResumeStep so Calendar, TodayAgenda, and VaultTree share one rule (P1-04).
func SelectResumeStepFromSummaries(summaries []IndexedStepSummary, now time.Time) string {
	if len(summaries) == 0 {
		return ""
	}
	if now.IsZero() {
		now = time.Now()
	}
	loc := now.Location()
	proj := asterdoc.ScheduleProjection{
		Steps: make([]asterdoc.ScheduledStep, 0, len(summaries)),
	}
	for _, ss := range summaries {
		planned, _ := parseRFC3339Local(ss.PlannedAtRFC, loc)
		forecast, _ := parseRFC3339Local(ss.ForecastAtRFC, loc)
		actual, _ := parseRFC3339Local(ss.ActualAtRFC, loc)
		completed, _ := parseRFC3339Local(ss.CompletedAtRFC, loc)
		windowEnd, _ := parseRFC3339Local(ss.WindowEndRFC, loc)
		proj.Steps = append(proj.Steps, asterdoc.ScheduledStep{
			StepID:          ss.StepID,
			Number:          ss.Number,
			Title:           ss.Title,
			ActionKind:      asterdoc.ActionKind(ss.ActionKind),
			TimeConstraint:  asterdoc.TimeConstraintKind(ss.TimeConstraint),
			Status:          asterdoc.StepStatus(ss.Status),
			PlannedAt:       planned,
			WindowEnd:       windowEnd,
			ForecastAt:      forecast,
			ActualAt:        actual,
			CompletedAt:     completed,
			ChecksDone:      ss.ChecksDone,
			ChecksTotal:     ss.ChecksTotal,
			HasRunningTimer: ss.HasRunningTimer,
			RunningTimerID:  ss.RunningTimerID,
		})
	}
	if chosen := asterdoc.SelectResumeStep(proj, now); chosen != nil {
		return chosen.StepID
	}
	return ""
}

// AgendaForDate projects all non-template indexed documents into a dual-dimension agenda
// purely in memory: Date-scoped buckets (DateActions, DateCompleted) reflect targetDate, while
// Real-time status buckets (OverdueIncomplete, Waiting, Unscheduled) are always anchored to now
// so selecting a future date never marks upcoming items as overdue.
func (idx *VaultIndex) AgendaForDate(targetDate, now time.Time) DayAgendaProjection {
	if idx == nil {
		return DayAgendaProjection{}
	}
	if now.IsZero() {
		now = time.Now()
	}
	loc := now.Location()
	if targetDate.IsZero() {
		targetDate = now
	}
	tLocal := targetDate.In(loc)
	startOfTarget := time.Date(tLocal.Year(), tLocal.Month(), tLocal.Day(), 0, 0, 0, 0, loc)
	endOfTarget := time.Date(tLocal.Year(), tLocal.Month(), tLocal.Day(), 23, 59, 59, 0, loc)
	targetYMD := startOfTarget.Format("2006-01-02")

	startOfNow := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	nowYMD := startOfNow.Format("2006-01-02")

	idx.mu.RLock()
	docs := make([]IndexedDoc, 0, len(idx.docs))
	for _, d := range idx.docs {
		if !d.IsTemplate {
			docs = append(docs, d)
		}
	}
	idx.mu.RUnlock()

	sort.Slice(docs, func(i, j int) bool { return docs[i].RelPath < docs[j].RelPath })

	proj := DayAgendaProjection{TargetDate: targetYMD}
	for _, d := range docs {
		resumeStepID := SelectResumeStepFromSummaries(d.StepSummaries, now)

		// 1. Date-scoped pass (for targetDate, including completed records on past dates).
		matchedDateBucket := false
		hasAnyStepTimestamp := false
		for _, ss := range d.StepSummaries {
			if ss.Status == string(asterdoc.StepSkipped) {
				continue
			}
			planned, _ := parseRFC3339Local(ss.PlannedAtRFC, loc)
			forecast, _ := parseRFC3339Local(ss.ForecastAtRFC, loc)
			actual, _ := parseRFC3339Local(ss.ActualAtRFC, loc)
			completed, _ := parseRFC3339Local(ss.CompletedAtRFC, loc)
			if !planned.IsZero() || !forecast.IsZero() || !actual.IsZero() || !completed.IsZero() {
				hasAnyStepTimestamp = true
			}

			isStepCompleted := ss.Status == string(asterdoc.StepCompleted)
			dateAnchor := planned
			if !forecast.IsZero() {
				dateAnchor = forecast
			}
			if !actual.IsZero() {
				dateAnchor = actual
			}
			if isStepCompleted && !completed.IsZero() {
				dateAnchor = completed
			}

			if d.Status != "completed" && !isStepCompleted && ss.ActionKind == string(asterdoc.ActionWait) && (ss.HasRunningTimer || ss.Status == string(asterdoc.StepInProgress)) {
				if !dateAnchor.IsZero() && !dateAnchor.Before(startOfTarget) && !dateAnchor.After(endOfTarget) {
					matchedDateBucket = true
				}
				continue
			}
			if !dateAnchor.IsZero() && !dateAnchor.Before(startOfTarget) && !dateAnchor.After(endOfTarget) {
				entry := AgendaEntry{
					RelPath:        d.RelPath,
					DocTitle:       d.Title,
					Folder:         d.Folder,
					Stage:          d.Status,
					DocDate:        d.Date,
					StepID:         ss.StepID,
					StepTitle:      ss.Title,
					ActionKind:     ss.ActionKind,
					TimeConstraint: ss.TimeConstraint,
					Status:         ss.Status,
					PlannedAt:      planned,
					ForecastAt:     forecast,
					ActualAt:       actual,
					CompletedAt:    completed,
					ChecksDone:     ss.ChecksDone,
					ChecksTotal:    ss.ChecksTotal,
					RunningTimer:   ss.RunningTimerID,
					ResumeStepID:   firstNonEmptyStr(resumeStepID, ss.StepID),
				}
				// Doc-level stage=completed must NEVER mark an individual pending/in_progress step as completed.
				if isStepCompleted {
					proj.DateCompleted = append(proj.DateCompleted, entry)
				} else {
					proj.DateActions = append(proj.DateActions, entry)
				}
				matchedDateBucket = true
			}
		}
		if !matchedDateBucket && d.Date == targetYMD && (len(d.StepSummaries) == 0 || !hasAnyStepTimestamp) {
			docEntry := AgendaEntry{
				RelPath:      d.RelPath,
				DocTitle:     d.Title,
				Folder:       d.Folder,
				Stage:        d.Status,
				DocDate:      d.Date,
				StepTitle:    d.Title,
				ActionKind:   string(asterdoc.ActionActive),
				Status:       d.Status,
				ResumeStepID: resumeStepID,
			}
			if d.Status == "completed" {
				if len(d.StepSummaries) == 0 {
					proj.DateCompleted = append(proj.DateCompleted, docEntry)
				} else {
					hasCompletedStep := false
					for _, ss := range d.StepSummaries {
						if ss.Status == string(asterdoc.StepCompleted) {
							hasCompletedStep = true
							break
						}
					}
					if hasCompletedStep {
						proj.DateCompleted = append(proj.DateCompleted, docEntry)
					}
				}
			} else {
				proj.DateActions = append(proj.DateActions, docEntry)
			}
		}

		// 2. Real-time status pass (always anchored to real now; completed docs are never overdue/waiting/unscheduled).
		if d.Status == "completed" {
			continue
		}
		matchedRealTime := false
		for _, ss := range d.StepSummaries {
			if ss.Status == string(asterdoc.StepCompleted) || ss.Status == string(asterdoc.StepSkipped) {
				continue
			}
			planned, _ := parseRFC3339Local(ss.PlannedAtRFC, loc)
			forecast, _ := parseRFC3339Local(ss.ForecastAtRFC, loc)
			actual, _ := parseRFC3339Local(ss.ActualAtRFC, loc)
			completed, _ := parseRFC3339Local(ss.CompletedAtRFC, loc)
			windowEnd, _ := parseRFC3339Local(ss.WindowEndRFC, loc)
			eff := planned
			if !forecast.IsZero() {
				eff = forecast
			}
			if !actual.IsZero() {
				eff = actual
			}
			entry := AgendaEntry{
				RelPath:        d.RelPath,
				DocTitle:       d.Title,
				Folder:         d.Folder,
				Stage:          d.Status,
				DocDate:        d.Date,
				StepID:         ss.StepID,
				StepTitle:      ss.Title,
				ActionKind:     ss.ActionKind,
				TimeConstraint: ss.TimeConstraint,
				Status:         ss.Status,
				PlannedAt:      planned,
				ForecastAt:     forecast,
				ActualAt:       actual,
				CompletedAt:    completed,
				ChecksDone:     ss.ChecksDone,
				ChecksTotal:    ss.ChecksTotal,
				RunningTimer:   ss.RunningTimerID,
				ResumeStepID:   firstNonEmptyStr(resumeStepID, ss.StepID),
			}

			if ss.ActionKind == string(asterdoc.ActionWait) && (ss.HasRunningTimer || ss.Status == string(asterdoc.StepInProgress)) {
				proj.Waiting = append(proj.Waiting, entry)
				matchedRealTime = true
				continue
			}

			isOverdue := false
			switch asterdoc.TimeConstraintKind(ss.TimeConstraint) {
			case asterdoc.TimeFixed, asterdoc.TimeRelative:
				if !eff.IsZero() && eff.Before(now) {
					isOverdue = true
				}
			case asterdoc.TimeWindow:
				if !windowEnd.IsZero() {
					isOverdue = windowEnd.Before(now)
				} else if !eff.IsZero() {
					isOverdue = eff.Before(now)
				}
			default: // TimeUnscheduled or untimed date-only
				if !eff.IsZero() && eff.Before(startOfNow) {
					isOverdue = true
				}
			}

			if isOverdue {
				proj.OverdueIncomplete = append(proj.OverdueIncomplete, entry)
				matchedRealTime = true
				continue
			}
			if !eff.IsZero() && !eff.Before(startOfNow) {
				// Step is scheduled for today (not yet overdue) or a future date:
				// ensures documents with any scheduled future step never enter Unscheduled.
				matchedRealTime = true
				continue
			}
		}

		if !matchedRealTime {
			if d.Date != "" && d.Date < nowYMD {
				proj.OverdueIncomplete = append(proj.OverdueIncomplete, AgendaEntry{
					RelPath:      d.RelPath,
					DocTitle:     d.Title,
					Folder:       d.Folder,
					Stage:        d.Status,
					DocDate:      d.Date,
					StepTitle:    d.Title,
					ActionKind:   string(asterdoc.ActionActive),
					Status:       d.Status,
					ResumeStepID: resumeStepID,
				})
			} else if d.Date == "" {
				proj.Unscheduled = append(proj.Unscheduled, DocRef{
					RelPath: d.RelPath,
					Title:   d.Title,
					Folder:  d.Folder,
					Date:    d.Date,
					Status:  d.Status,
				})
			}
		}
	}
	return proj
}

// TodayAgenda projects all non-template indexed documents into the 4-section
// Today Agenda purely in memory (zero disk I/O or file re-parsing).
func (idx *VaultIndex) TodayAgenda(now time.Time) TodayAgendaProjection {
	ag := idx.AgendaForDate(now, now)
	return TodayAgendaProjection{
		TodayActions:      ag.DateActions,
		OverdueIncomplete: ag.OverdueIncomplete,
		Waiting:           ag.Waiting,
		Unscheduled:       ag.Unscheduled,
	}
}

func parseRFC3339Local(raw string, loc *time.Location) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	if loc == nil {
		loc = time.Local
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(loc), true
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
