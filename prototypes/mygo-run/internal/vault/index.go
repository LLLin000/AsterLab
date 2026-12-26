package vault

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"asterlab-mygo-prototype/internal/asterdoc"
)

const (
	IndexCacheFile          = "cache/index.json"
	IndexCacheSchemaVersion = 6
	indexSaveDebounceDelay  = 500 * time.Millisecond
)

type indexCacheFile struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Docs          map[string]IndexedDoc `json:"docs"`
}

// IndexedDoc holds cached Obsidian-MetadataCache-equivalent metadata for one `.md`/`.asterml` note.
type IndexedDoc struct {
	RelPath       string               `json:"relPath"`
	Title         string               `json:"title"`
	Folder        string               `json:"folder"`
	Date          string               `json:"date"`
	StartTime     string               `json:"startTime,omitempty"`
	Duration      string               `json:"duration,omitempty"`
	EndDate       string               `json:"endDate,omitempty"`
	SpanDays      int                  `json:"spanDays,omitempty"`
	StartTimeSet  bool                 `json:"startTimeSet,omitempty"`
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
	MDLinks       []string             `json:"mdLinks,omitempty"`
	Relations     []IndexedRelation    `json:"relations,omitempty"`
	ActiveTimers  []VaultTimerEntry    `json:"activeTimers,omitempty"`
	GroupCount    int                  `json:"groupCount,omitempty"`
	HandsOnMin    int                  `json:"handsOnMin,omitempty"`
	TotalSpanMin  int                  `json:"totalSpanMin,omitempty"`
	Preview       string               `json:"preview,omitempty"`
	Lines         []string             `json:"-"`
	ModTimeUnix   int64                `json:"modTimeUnix"`
	Size          int64                `json:"size"`

	// Precomputed lowercased & folded fields for zero-allocation search (in-memory only).
	lowerTitle   string
	foldedTitle  string
	lowerHeader  string
	foldedHeader string
	lowerLines   []string
	foldedLines  []string
	linesLoaded  bool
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
	DateYMD         string `json:"dateYmd,omitempty"`
	AtHHMM          string `json:"atHhmm,omitempty"`
	HasDuration     bool   `json:"hasDuration,omitempty"`
	DurationSec     int    `json:"durationSec,omitempty"`
	ChecksDone      int    `json:"checksDone,omitempty"`
	ChecksTotal     int    `json:"checksTotal,omitempty"`
	HasRunningTimer bool   `json:"hasRunningTimer,omitempty"`
	RunningTimerID  string `json:"runningTimerId,omitempty"`
	ObsCount        int    `json:"obsCount,omitempty"`
	DurationMin     int    `json:"durationMin,omitempty"`
	HandsOnMin      int    `json:"handsOnMin,omitempty"`
	DayOffset       *int   `json:"dayOffset,omitempty"`
	DayInherited    bool   `json:"dayInherited,omitempty"`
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
	badge      string
	text       string
	lowerText  string
	foldedText string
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

// searchDoc is an immutable in-memory search record stored inside searchSnapshot.
type searchDoc struct {
	relPath      string
	title        string
	folder       string
	date         string
	status       string
	modTimeUnix  int64
	isTemplate   bool
	linesLoaded  bool
	lowerTitle   string
	foldedTitle  string
	lowerMeta    string
	foldedMeta   string
	lowerFolder  string
	foldedFolder string
	lines        []string
	lowerLines   []string
	foldedLines  []string
}

// searchSnapshot is an immutable RCU snapshot of the inverted n-gram index
// plus a small copy-on-write overlay for instant, zero-zombie incremental edits.
type searchSnapshot struct {
	docs       []searchDoc
	docIDByRel map[string]uint32
	ngrams     map[uint64][]uint32 // strictly ascending, deduplicated docIDs
	overlay    map[string]searchDoc
	deleted    map[string]bool
	linesDirty bool
	generation uint64
}

// VaultIndex provides incremental caching, lock-free RCU inverted bigram/trigram full-text search,
// backlinks, global timer aggregation, and cross-experiment LabBases queries over a local Vault.
type VaultIndex struct {
	mu             sync.RWMutex
	vault          *Vault
	docs           map[string]IndexedDoc
	searchSnap     atomic.Pointer[searchSnapshot]
	snapBuildMu    sync.Mutex
	snapGen        atomic.Uint64
	warmRunning    atomic.Bool
	warmStarted    atomic.Bool
	compactMu      sync.Mutex
	compactTimer   *time.Timer
	cacheDirty     bool
	saveTimer      *time.Timer
	saveMu         sync.Mutex
	semMu          sync.RWMutex
	semCache       map[string]semanticDocEntry
	runCacheMu     sync.Mutex
	runCache       map[string]cachedRunFile
	runSortedCache []cachedRunFile
	runDirModTime  int64
	runDirMissing  bool
}

const (
	snapshotCompactDelay = 250 * time.Millisecond
	warmYieldBatchSize   = 24
	syncWarmMaxDocs      = 64
	overlayRebuildThresh = 64
)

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
			d.foldedTitle = FoldSearchText(d.Title)
			d.lowerHeader = buildLowerHeader(d.Title, d.Folder, d.PantryCodes)
			d.foldedHeader = buildFoldedHeader(d.Title, d.Folder, d.PantryCodes)
			d.linesLoaded = false
			env.Docs[k] = d
		}
		idx.mu.Lock()
		idx.docs = env.Docs
		snap := idx.buildSnapshotFromDocsLocked(env.Docs, true)
		idx.searchSnap.Store(snap)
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
	var changedDocs []searchDoc
	var deletedRels []string
	for _, f := range files {
		if f.IsAsset || !IsNoteFileName(f.RelPath) {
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
		changedDocs = append(changedDocs, makeSearchDoc(rec))
		dirty = true
	}
	for k := range idx.docs {
		if !present[k] {
			delete(idx.docs, k)
			deletedRels = append(deletedRels, k)
			dirty = true
		}
	}
	if dirty {
		idx.cacheDirty = true
	}
	curSnap := idx.searchSnap.Load()
	if curSnap == nil || len(changedDocs) > overlayRebuildThresh || len(deletedRels) > overlayRebuildThresh {
		// Initial build or bulk refresh: publish a fresh base snapshot directly from RAM (no extra disk I/O).
		// Any unloaded lines remain marked linesDirty for WarmSearchIndexAsync().
		snap := idx.buildSnapshotFromDocsLocked(idx.docs, false)
		idx.searchSnap.Store(snap)
	} else if len(changedDocs) > 0 || len(deletedRels) > 0 {
		idx.applySnapshotOverlayLocked(changedDocs, deletedRels)
		idx.scheduleSnapshotCompact()
	}
	idx.mu.Unlock()
	if dirty {
		_ = idx.FlushCache()
	}
	return nil
}

// UpsertSource updates the in-memory index entry immediately, publishes a tiny lock-free
// CoW overlay (zero zombie postings, zero full-vault rebuild on the edit hot path),
// and debounces both cache persistence and background snapshot compaction.
func (idx *VaultIndex) UpsertSource(relPath, source string) {
	if idx == nil || idx.vault == nil || relPath == "" || !IsNoteFileName(relPath) {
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
		Name:       trimNoteExt(filepath.Base(relPath)),
		Folder:     folder,
		FileKind:   FileKindNote,
		IsTemplate: idx.vault.isTemplatePath(relPath),
		Size:       size,
	}
	rec := indexOneSource(fe, source, mtime)
	sd := makeSearchDoc(rec)
	idx.mu.Lock()
	idx.docs[relPath] = rec
	if sd.isTemplate {
		idx.applySnapshotOverlayLocked(nil, []string{relPath})
	} else {
		idx.applySnapshotOverlayLocked([]searchDoc{sd}, nil)
	}
	idx.scheduleSaveCacheLocked()
	idx.mu.Unlock()
	idx.scheduleSnapshotCompact()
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
	docDuration := strings.TrimSpace(fm.Duration)
	if docDuration == "" {
		docDuration = f.Duration
	}
	endDate := ""
	spanDays := 0
	startTimeSet := asterdoc.NormalizeStartTimeHHMM(fm.StartTime) != ""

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
		if strings.TrimSpace(proj.DocDuration) != "" {
			docDuration = strings.TrimSpace(proj.DocDuration)
		}
		if strings.TrimSpace(proj.EndDateYMD) != "" {
			endDate = strings.TrimSpace(proj.EndDateYMD)
		}
		if proj.SpanDays > 0 {
			spanDays = proj.SpanDays
		}
		startTimeSet = proj.StartTimeSet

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
			durMin := st.DurationMin
			if durMin == 0 && st.DurationSec > 0 {
				durMin = (st.DurationSec + 59) / 60
			}
			var handsOnStepMin int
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
				DateYMD:         st.DateYMD,
				AtHHMM:          st.AtHHMM,
				HasDuration:     st.HasDuration,
				DurationSec:     st.DurationSec,
				ChecksDone:      st.ChecksDone,
				ChecksTotal:     st.ChecksTotal,
				HasRunningTimer: st.HasRunningTimer,
				RunningTimerID:  st.RunningTimerID,
				ObsCount:        len(st.Observations),
				DurationMin:     durMin,
				HandsOnMin:      handsOnStepMin,
				DayOffset:       st.DayOffset,
				DayInherited:    st.DayInherited,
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
	lines, lowerLines, foldedLines, preview := splitNonEmptyLines(rawLines)

	var wikiLinks []string
	if strings.Contains(src, "[[") {
		wikiLinks = ExtractWikiLinks(src)
	}
	var mdLinks []string
	if strings.Contains(src, "](") {
		mdLinks = ExtractMarkdownLinks(f.RelPath, src)
	}

	return IndexedDoc{
		RelPath:       f.RelPath,
		Title:         title,
		Folder:        f.Folder,
		Date:          date,
		StartTime:     fm.StartTime,
		Duration:      docDuration,
		EndDate:       endDate,
		SpanDays:      spanDays,
		StartTimeSet:  startTimeSet,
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
		MDLinks:       mdLinks,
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
		foldedTitle:   FoldSearchText(title),
		lowerHeader:   buildLowerHeader(title, f.Folder, pantryCodes),
		foldedHeader:  buildFoldedHeader(title, f.Folder, pantryCodes),
		lowerLines:    lowerLines,
		foldedLines:   foldedLines,
		linesLoaded:   true,
	}
}

// FoldSearchText lowercases ASCII/Unicode text, converts fullwidth ASCII to halfwidth,
// normalizes common scientific symbols (µ/μ -> u, ℃ -> c, α -> alpha, β -> beta),
// and strips common separators so queries like "cck8" match "CCK-8", "10ul" matches "10 μL",
// "tnfa" matches "TNF-α", "4c" matches "4℃", and "rr820a" matches "RR-820A".
func FoldSearchText(s string) string {
	clean := true
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b >= 0x80 || (b >= 'A' && b <= 'Z') ||
			b == '-' || b == '_' || b == ' ' || b == '\t' || b == '\r' || b == '\n' ||
			b == '/' || b == '\\' || b == '.' || b == '#' || b == ':' {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	allASCII := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			allASCII = false
			break
		}
	}
	var b strings.Builder
	b.Grow(len(s))
	if allASCII {
		for i := 0; i < len(s); i++ {
			c := s[i]
			switch c {
			case '-', '_', ' ', '\t', '\r', '\n', '/', '\\', '.', '#', ':':
				continue
			}
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			b.WriteByte(c)
		}
		return b.String()
	}
	for _, r := range s {
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		}
		switch r {
		case '-', '_', ' ', '\t', '\r', '\n', '/', '\\', '.', '·', '–', '—', '−', '#', ':', '\u3000', '°':
			continue
		case 'µ', 'μ', 'Μ':
			b.WriteByte('u')
			continue
		case '℃':
			b.WriteByte('c')
			continue
		case 'α', 'Α':
			b.WriteString("alpha")
			continue
		case 'β', 'Β':
			b.WriteString("beta")
			continue
		}
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		} else if r >= 0x80 && (r < 0x4E00 || r > 0x9FFF) {
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// FindFoldedRuneSpan locates the first folded match of query (or its first whitespace-separated
// term) inside s and returns the corresponding original rune offset and rune span in s.
func FindFoldedRuneSpan(s, query string) (startRune, lenRunes int, ok bool) {
	qFold := FoldSearchText(query)
	if qFold == "" {
		return 0, 0, false
	}
	var foldedBuf strings.Builder
	foldedBuf.Grow(len(s))
	origIdx := make([]int, 0, len(s))
	runePos := 0
	for _, r := range s {
		curPos := runePos
		runePos++
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		}
		switch r {
		case '-', '_', ' ', '\t', '\r', '\n', '/', '\\', '.', '·', '–', '—', '−', '#', ':', '\u3000', '°':
			continue
		case 'µ', 'μ', 'Μ':
			foldedBuf.WriteByte('u')
			origIdx = append(origIdx, curPos)
			continue
		case '℃':
			foldedBuf.WriteByte('c')
			origIdx = append(origIdx, curPos)
			continue
		case 'α', 'Α':
			foldedBuf.WriteString("alpha")
			for k := 0; k < 5; k++ {
				origIdx = append(origIdx, curPos)
			}
			continue
		case 'β', 'Β':
			foldedBuf.WriteString("beta")
			for k := 0; k < 4; k++ {
				origIdx = append(origIdx, curPos)
			}
			continue
		}
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		} else if r >= 0x80 && (r < 0x4E00 || r > 0x9FFF) {
			r = unicode.ToLower(r)
		}
		foldedBuf.WriteRune(r)
		origIdx = append(origIdx, curPos)
	}
	folded := foldedBuf.String()
	byteIdx := strings.Index(folded, qFold)
	matchFold := qFold
	if byteIdx < 0 {
		if fields := strings.Fields(query); len(fields) > 1 {
			for _, f := range fields {
				ff := FoldSearchText(f)
				if ff == "" {
					continue
				}
				if bi := strings.Index(folded, ff); bi >= 0 {
					byteIdx = bi
					matchFold = ff
					break
				}
			}
		}
	}
	if byteIdx < 0 {
		return 0, 0, false
	}
	fStart := 0
	for i := 0; i < byteIdx; {
		_, sz := utf8DecodeRune(folded[i:])
		i += sz
		fStart++
	}
	fLen := 0
	for i := 0; i < len(matchFold); {
		_, sz := utf8DecodeRune(matchFold[i:])
		i += sz
		fLen++
	}
	if fStart >= len(origIdx) || fLen <= 0 {
		return 0, 0, false
	}
	endPos := fStart + fLen - 1
	if endPos >= len(origIdx) {
		endPos = len(origIdx) - 1
	}
	origStart := origIdx[fStart]
	origSpan := origIdx[endPos] - origStart + 1
	if origSpan < 1 {
		origSpan = 1
	}
	return origStart, origSpan, true
}

func utf8DecodeRune(s string) (rune, int) {
	if len(s) == 0 {
		return 0, 0
	}
	if s[0] < 0x80 {
		return rune(s[0]), 1
	}
	for _, r := range s {
		return r, len(string(r))
	}
	return 0, 1
}

func buildLowerHeader(title, folder string, pantryCodes []string) string {
	if len(pantryCodes) == 0 {
		return strings.ToLower(title + " " + folder + " ")
	}
	return strings.ToLower(title + " " + folder + " " + strings.Join(pantryCodes, " "))
}

func buildFoldedHeader(title, folder string, pantryCodes []string) string {
	if len(pantryCodes) == 0 {
		return FoldSearchText(title) + " " + FoldSearchText(folder) + " "
	}
	parts := make([]string, 0, 2+len(pantryCodes))
	parts = append(parts, FoldSearchText(title), FoldSearchText(folder))
	for _, pc := range pantryCodes {
		parts = append(parts, FoldSearchText(pc))
	}
	return strings.Join(parts, " ")
}

func buildMetaStrings(tags, pantryCodes, cageCodes []string) (lowerMeta, foldedMeta string) {
	if len(tags) == 0 && len(pantryCodes) == 0 && len(cageCodes) == 0 {
		return "", ""
	}
	var lb, fb strings.Builder
	writePart := func(raw string) {
		tr := strings.TrimSpace(raw)
		if tr == "" {
			return
		}
		if lb.Len() > 0 {
			lb.WriteByte('\x00')
			fb.WriteByte('\x00')
		}
		lb.WriteString(strings.ToLower(tr))
		fb.WriteString(FoldSearchText(tr))
	}
	for _, t := range tags {
		writePart(t)
	}
	for _, p := range pantryCodes {
		writePart(p)
	}
	for _, c := range cageCodes {
		writePart(c)
	}
	return lb.String(), fb.String()
}

func splitNonEmptyLines(rawLines []string) (lines, lowerLines, foldedLines []string, preview string) {
	lines = make([]string, 0, len(rawLines))
	lowerLines = make([]string, 0, len(rawLines))
	foldedLines = make([]string, 0, len(rawLines))
	inFence := false
	for _, ln := range rawLines {
		tr := strings.TrimSpace(ln)
		if tr == "" {
			continue
		}
		low := strings.ToLower(tr)
		lines = append(lines, tr)
		lowerLines = append(lowerLines, low)
		foldedLines = append(foldedLines, FoldSearchText(low))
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
	return lines, lowerLines, foldedLines, preview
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
// Resets window on '\x00' field delimiters to prevent bogus cross-field n-grams.
func emitTextNgrams(s string, fn func(uint64)) {
	var r0, r1 rune
	count := 0
	for _, r := range s {
		if r == '\x00' {
			count = 0
			continue
		}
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

func makeSearchDoc(d IndexedDoc) searchDoc {
	lowerTitle := d.lowerTitle
	if lowerTitle == "" && d.Title != "" {
		lowerTitle = strings.ToLower(d.Title)
	}
	foldedTitle := d.foldedTitle
	if foldedTitle == "" && d.Title != "" {
		foldedTitle = FoldSearchText(d.Title)
	}
	lowerMeta, foldedMeta := buildMetaStrings(d.Tags, d.PantryCodes, d.CageCodes)
	rawFolder := d.Folder + "\x00" + d.RelPath
	lowerFolder := strings.ToLower(d.Folder) + "\x00" + strings.ToLower(d.RelPath)
	foldedFolder := FoldSearchText(d.Folder) + "\x00" + FoldSearchText(d.RelPath)
	_ = rawFolder
	return searchDoc{
		relPath:      d.RelPath,
		title:        d.Title,
		folder:       d.Folder,
		date:         d.Date,
		status:       d.Status,
		modTimeUnix:  d.ModTimeUnix,
		isTemplate:   d.IsTemplate,
		linesLoaded:  d.linesLoaded,
		lowerTitle:   lowerTitle,
		foldedTitle:  foldedTitle,
		lowerMeta:    lowerMeta,
		foldedMeta:   foldedMeta,
		lowerFolder:  lowerFolder,
		foldedFolder: foldedFolder,
		lines:        d.Lines,
		lowerLines:   d.lowerLines,
		foldedLines:  d.foldedLines,
	}
}

func indexSearchDocNgrams(docID uint32, d *searchDoc, ngrams map[uint64][]uint32, seen map[uint64]uint32, stamp uint32) {
	add := func(g uint64) {
		if seen[g] == stamp {
			return
		}
		seen[g] = stamp
		ngrams[g] = append(ngrams[g], docID)
	}
	emitTextNgrams(d.lowerTitle, add)
	if d.foldedTitle != d.lowerTitle {
		emitTextNgrams(d.foldedTitle, add)
	}
	if d.lowerMeta != "" {
		emitTextNgrams(d.lowerMeta, add)
		if d.foldedMeta != d.lowerMeta {
			emitTextNgrams(d.foldedMeta, add)
		}
	}
	emitTextNgrams(d.lowerFolder, add)
	if d.foldedFolder != d.lowerFolder {
		emitTextNgrams(d.foldedFolder, add)
	}
	for i, ln := range d.lowerLines {
		emitTextNgrams(ln, add)
		if i < len(d.foldedLines) && d.foldedLines[i] != ln {
			emitTextNgrams(d.foldedLines[i], add)
		}
	}
}

// buildSnapshotFromDocsLocked constructs an immutable searchSnapshot strictly from already-in-memory
// IndexedDoc records (no disk I/O). Callers must hold idx.mu (read or write).
func (idx *VaultIndex) buildSnapshotFromDocsLocked(docsMap map[string]IndexedDoc, forceLinesDirty bool) *searchSnapshot {
	keys := make([]string, 0, len(docsMap))
	for k, d := range docsMap {
		if !d.IsTemplate {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	docs := make([]searchDoc, len(keys))
	docIDByRel := make(map[string]uint32, len(keys))
	ngrams := make(map[uint64][]uint32, len(keys)*16)
	seen := make(map[uint64]uint32, 256)
	linesDirty := forceLinesDirty

	for i, k := range keys {
		d := docsMap[k]
		if !d.linesLoaded {
			linesDirty = true
		}
		sd := makeSearchDoc(d)
		docs[i] = sd
		docIDByRel[k] = uint32(i)
		indexSearchDocNgrams(uint32(i), &docs[i], ngrams, seen, uint32(i+1))
	}
	return &searchSnapshot{
		docs:       docs,
		docIDByRel: docIDByRel,
		ngrams:     ngrams,
		linesDirty: linesDirty && len(docs) > 0,
		generation: idx.snapGen.Add(1),
	}
}

// applySnapshotOverlayLocked publishes a CoW snapshot with updated overlay/deleted entries
// in O(|changed| + |overlay|), ensuring zero zombie hits and zero full-vault rebuild cost.
// Callers must hold idx.mu.Lock().
func (idx *VaultIndex) applySnapshotOverlayLocked(changed []searchDoc, deleted []string) {
	cur := idx.searchSnap.Load()
	if cur == nil {
		idx.searchSnap.Store(idx.buildSnapshotFromDocsLocked(idx.docs, false))
		return
	}
	var nextOverlay map[string]searchDoc
	if len(cur.overlay) > 0 || len(changed) > 0 {
		nextOverlay = make(map[string]searchDoc, len(cur.overlay)+len(changed))
		for k, v := range cur.overlay {
			nextOverlay[k] = v
		}
	}
	var nextDeleted map[string]bool
	if len(cur.deleted) > 0 || len(deleted) > 0 {
		nextDeleted = make(map[string]bool, len(cur.deleted)+len(deleted))
		for k, v := range cur.deleted {
			nextDeleted[k] = v
		}
	}
	for _, sd := range changed {
		if nextDeleted != nil {
			delete(nextDeleted, sd.relPath)
		}
		if sd.isTemplate {
			if nextOverlay != nil {
				delete(nextOverlay, sd.relPath)
			}
			if _, inBase := cur.docIDByRel[sd.relPath]; inBase {
				if nextDeleted == nil {
					nextDeleted = make(map[string]bool, 1)
				}
				nextDeleted[sd.relPath] = true
			}
			continue
		}
		nextOverlay[sd.relPath] = sd
	}
	for _, rel := range deleted {
		if nextOverlay != nil {
			delete(nextOverlay, rel)
		}
		if _, inBase := cur.docIDByRel[rel]; inBase {
			nextDeleted[rel] = true
		}
	}
	next := &searchSnapshot{
		docs:       cur.docs,
		docIDByRel: cur.docIDByRel,
		ngrams:     cur.ngrams,
		overlay:    nextOverlay,
		deleted:    nextDeleted,
		linesDirty: cur.linesDirty,
		generation: idx.snapGen.Add(1),
	}
	idx.searchSnap.Store(next)
}

func (idx *VaultIndex) scheduleSnapshotCompact() {
	if idx == nil {
		return
	}
	idx.compactMu.Lock()
	if idx.compactTimer == nil {
		idx.compactTimer = time.AfterFunc(snapshotCompactDelay, func() {
			idx.compactSnapshot()
		})
	} else {
		idx.compactTimer.Reset(snapshotCompactDelay)
	}
	idx.compactMu.Unlock()
}

func (idx *VaultIndex) compactSnapshot() {
	if idx == nil {
		return
	}
	idx.snapBuildMu.Lock()
	defer idx.snapBuildMu.Unlock()

	cur := idx.searchSnap.Load()
	if cur == nil || (len(cur.overlay) == 0 && len(cur.deleted) == 0) {
		return
	}
	baseGen := cur.generation

	idx.mu.RLock()
	docsSlice := make([]searchDoc, 0, len(idx.docs))
	for _, d := range idx.docs {
		if !d.IsTemplate {
			docsSlice = append(docsSlice, makeSearchDoc(d))
		}
	}
	idx.mu.RUnlock()

	sort.Slice(docsSlice, func(i, j int) bool { return docsSlice[i].relPath < docsSlice[j].relPath })
	docIDByRel := make(map[string]uint32, len(docsSlice))
	ngrams := make(map[uint64][]uint32, len(docsSlice)*16)
	seen := make(map[uint64]uint32, 256)
	linesDirty := false
	for i := range docsSlice {
		if i > 0 && i%warmYieldBatchSize == 0 {
			runtime.Gosched()
		}
		if !docsSlice[i].linesLoaded {
			linesDirty = true
		}
		docIDByRel[docsSlice[i].relPath] = uint32(i)
		indexSearchDocNgrams(uint32(i), &docsSlice[i], ngrams, seen, uint32(i+1))
	}

	idx.mu.Lock()
	latest := idx.searchSnap.Load()
	var carryOverlay map[string]searchDoc
	var carryDeleted map[string]bool
	if latest != nil && latest.generation != baseGen {
		for k, v := range latest.overlay {
			if latest.overlay[k].modTimeUnix != v.modTimeUnix {
				continue
			}
			// Preserve any edits that arrived after baseGen snapshot started.
			if carryOverlay == nil {
				carryOverlay = make(map[string]searchDoc, len(latest.overlay))
			}
			carryOverlay[k] = v
		}
		for k := range latest.deleted {
			if carryDeleted == nil {
				carryDeleted = make(map[string]bool, len(latest.deleted))
			}
			carryDeleted[k] = true
		}
	}
	idx.searchSnap.Store(&searchSnapshot{
		docs:       docsSlice,
		docIDByRel: docIDByRel,
		ngrams:     ngrams,
		overlay:    carryOverlay,
		deleted:    carryDeleted,
		linesDirty: linesDirty && len(docsSlice) > 0,
		generation: idx.snapGen.Add(1),
	})
	idx.mu.Unlock()
}

// WarmSearchIndexAsync asynchronously warms unloaded document bodies and builds an immutable
// RCU searchSnapshot in the background, yielding every 24 documents so the UI thread never stalls.
func (idx *VaultIndex) WarmSearchIndexAsync() {
	if idx == nil || idx.vault == nil {
		return
	}
	if !idx.warmRunning.CompareAndSwap(false, true) {
		return
	}
	idx.warmStarted.Store(true)
	go func() {
		defer idx.warmRunning.Store(false)
		idx.buildWarmSnapshot(true)
	}()
}

func (idx *VaultIndex) warmSnapshotSync() {
	if idx == nil || idx.vault == nil {
		return
	}
	idx.buildWarmSnapshot(false)
}

func (idx *VaultIndex) buildWarmSnapshot(yield bool) {
	idx.snapBuildMu.Lock()
	defer idx.snapBuildMu.Unlock()

	type pendingLoad struct {
		rel     string
		abs     string
		modTime int64
		size    int64
	}
	idx.mu.RLock()
	baseSnap := idx.searchSnap.Load()
	var baseGen uint64
	if baseSnap != nil {
		baseGen = baseSnap.generation
	}
	needsLoad := make([]pendingLoad, 0)
	keys := make([]string, 0, len(idx.docs))
	for k, d := range idx.docs {
		if d.IsTemplate {
			continue
		}
		keys = append(keys, k)
		if !d.linesLoaded {
			needsLoad = append(needsLoad, pendingLoad{
				rel:     d.RelPath,
				abs:     idx.vault.AbsPath(d.RelPath),
				modTime: d.ModTimeUnix,
				size:    d.Size,
			})
		}
	}
	idx.mu.RUnlock()

	// Phase 1: Disk I/O + line folding completely outside any lock.
	type loadedBody struct {
		rel         string
		modTime     int64
		size        int64
		lines       []string
		lowerLines  []string
		foldedLines []string
		preview     string
	}
	loaded := make(map[string]loadedBody, len(needsLoad))
	for i, pl := range needsLoad {
		if yield && i > 0 && i%warmYieldBatchSize == 0 {
			runtime.Gosched()
		}
		rawBytes, err := os.ReadFile(pl.abs)
		if err != nil {
			loaded[pl.rel] = loadedBody{rel: pl.rel, modTime: pl.modTime, size: pl.size}
			continue
		}
		norm := string(rawBytes)
		if strings.ContainsRune(norm, '\r') {
			norm = strings.ReplaceAll(norm, "\r\n", "\n")
		}
		lines, lowerLines, foldedLines, preview := splitNonEmptyLines(strings.Split(norm, "\n"))
		loaded[pl.rel] = loadedBody{
			rel:         pl.rel,
			modTime:     pl.modTime,
			size:        pl.size,
			lines:       lines,
			lowerLines:  lowerLines,
			foldedLines: foldedLines,
			preview:     preview,
		}
	}

	// Phase 2: Merge loaded bodies back into idx.docs (only if unmodified) and snapshot searchDocs.
	idx.mu.Lock()
	for rel, lb := range loaded {
		d, ok := idx.docs[rel]
		if !ok || d.linesLoaded || d.ModTimeUnix != lb.modTime || d.Size != lb.size {
			continue
		}
		d.Lines = lb.lines
		d.lowerLines = lb.lowerLines
		d.foldedLines = lb.foldedLines
		if d.Preview == "" {
			d.Preview = lb.preview
		}
		d.linesLoaded = true
		idx.docs[rel] = d
	}
	sort.Strings(keys)
	docs := make([]searchDoc, 0, len(keys))
	for _, k := range keys {
		d, ok := idx.docs[k]
		if !ok || d.IsTemplate {
			continue
		}
		docs = append(docs, makeSearchDoc(d))
	}
	idx.mu.Unlock()

	// Phase 3: Build immutable inverted index completely outside idx.mu.
	docIDByRel := make(map[string]uint32, len(docs))
	ngrams := make(map[uint64][]uint32, len(docs)*16)
	seen := make(map[uint64]uint32, 256)
	linesDirty := false
	for i := range docs {
		if yield && i > 0 && i%warmYieldBatchSize == 0 {
			runtime.Gosched()
		}
		if !docs[i].linesLoaded {
			linesDirty = true
		}
		docIDByRel[docs[i].relPath] = uint32(i)
		indexSearchDocNgrams(uint32(i), &docs[i], ngrams, seen, uint32(i+1))
	}

	// Phase 4: Atomically publish, preserving any concurrent overlay edits that arrived during build.
	idx.mu.Lock()
	latest := idx.searchSnap.Load()
	var carryOverlay map[string]searchDoc
	var carryDeleted map[string]bool
	if latest != nil && latest.generation != baseGen {
		if len(latest.overlay) > 0 {
			carryOverlay = make(map[string]searchDoc, len(latest.overlay))
			for k, v := range latest.overlay {
				carryOverlay[k] = v
			}
		}
		if len(latest.deleted) > 0 {
			carryDeleted = make(map[string]bool, len(latest.deleted))
			for k, v := range latest.deleted {
				carryDeleted[k] = v
			}
		}
	}
	idx.searchSnap.Store(&searchSnapshot{
		docs:       docs,
		docIDByRel: docIDByRel,
		ngrams:     ngrams,
		overlay:    carryOverlay,
		deleted:    carryDeleted,
		linesDirty: linesDirty && len(docs) > 0,
		generation: idx.snapGen.Add(1),
	})
	idx.mu.Unlock()
}

func (idx *VaultIndex) activeSearchSnapshot() *searchSnapshot {
	snap := idx.searchSnap.Load()
	if snap == nil {
		idx.mu.RLock()
		if len(idx.docs) == 0 {
			idx.mu.RUnlock()
			return nil
		}
		snap = idx.buildSnapshotFromDocsLocked(idx.docs, false)
		idx.searchSnap.Store(snap)
		idx.mu.RUnlock()
	}
	if snap.linesDirty && !idx.warmRunning.Load() {
		if len(snap.docs) <= syncWarmMaxDocs {
			idx.warmSnapshotSync()
			if updated := idx.searchSnap.Load(); updated != nil {
				return updated
			}
		} else {
			idx.WarmSearchIndexAsync()
		}
	}
	return snap
}

func intersectSortedUint32(dst, a, b []uint32) []uint32 {
	dst = dst[:0]
	i, j := 0, 0
	na, nb := len(a), len(b)
	for i < na && j < nb {
		va, vb := a[i], b[j]
		if va == vb {
			dst = append(dst, va)
			i++
			j++
		} else if va < vb {
			i++
		} else {
			j++
		}
	}
	return dst
}

func hasWhitespace(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f' {
			return true
		}
		if c >= 0x80 {
			for _, r := range s[i:] {
				if unicode.IsSpace(r) {
					return true
				}
			}
			return false
		}
	}
	return false
}

const (
	scoreTitleExact      = 10000
	scoreTitlePrefix     = 8000
	scoreTitleFoldExact  = 7500
	scoreTitleFoldPrefix = 6500
	scoreTitleSub        = 5500
	scoreTitleFoldSub    = 5000
	scoreMetaExact       = 3500
	scoreMetaFold        = 3000
	scoreFolderSub       = 2000
	scoreFolderFold      = 1800
	scoreBodySub         = 1000
	scoreBodyFold        = 850
	scoreRunSub          = 300
	scoreRunFold         = 250
)

type searchQueryTerm struct {
	raw  string
	fold string
}

func appendUniqueNgram(out []uint64, g uint64) []uint64 {
	for _, existing := range out {
		if existing == g {
			return out
		}
	}
	return append(out, g)
}

func scoreDocForTerms(d *searchDoc, terms []searchQueryTerm) (score int, lineNum int, matchTerm string, ok bool) {
	if d == nil || d.isTemplate || len(terms) == 0 {
		return 0, 0, "", false
	}
	totalScore := 0
	for _, t := range terms {
		termScore := 0
		matched := false
		// 1. Title (exact > prefix > folded exact > folded prefix > substring > folded substring)
		if t.raw != "" {
			if d.lowerTitle == t.raw {
				termScore = scoreTitleExact
				matched = true
			} else if strings.HasPrefix(d.lowerTitle, t.raw) {
				termScore = scoreTitlePrefix
				matched = true
			} else if strings.Contains(d.lowerTitle, t.raw) {
				termScore = scoreTitleSub
				matched = true
			}
		}
		if t.fold != "" && d.foldedTitle != "" {
			var fs int
			if d.foldedTitle == t.fold {
				fs = scoreTitleFoldExact
			} else if strings.HasPrefix(d.foldedTitle, t.fold) {
				fs = scoreTitleFoldPrefix
			} else if strings.Contains(d.foldedTitle, t.fold) {
				fs = scoreTitleFoldSub
			}
			if fs > termScore {
				termScore = fs
				matched = true
			}
		}

		// 2. Tags / Pantry / Cage metadata
		if !matched && d.lowerMeta != "" {
			if t.raw != "" && strings.Contains(d.lowerMeta, t.raw) {
				termScore = scoreMetaExact
				matched = true
			} else if t.fold != "" && strings.Contains(d.foldedMeta, t.fold) {
				termScore = scoreMetaFold
				matched = true
			}
		}

		// 3. Folder / RelPath
		if !matched {
			if t.raw != "" && strings.Contains(d.lowerFolder, t.raw) {
				termScore = scoreFolderSub
				matched = true
			} else if t.fold != "" && strings.Contains(d.foldedFolder, t.fold) {
				termScore = scoreFolderFold
				matched = true
			}
		}

		// 4. Body lines (only scanned if header fields missed!)
		if !matched {
			for li, lln := range d.lowerLines {
				if t.raw != "" && strings.Contains(lln, t.raw) {
					termScore = scoreBodySub
					matched = true
					if lineNum == 0 {
						lineNum = li + 1
						matchTerm = t.raw
					}
					break
				}
				if t.fold != "" && li < len(d.foldedLines) && strings.Contains(d.foldedLines[li], t.fold) {
					termScore = scoreBodyFold
					matched = true
					if lineNum == 0 {
						lineNum = li + 1
						matchTerm = t.raw
					}
					break
				}
			}
		}

		if !matched {
			return 0, 0, "", false
		}
		totalScore += termScore
	}
	return totalScore, lineNum, matchTerm, true
}

func buildDocSearchHit(d *searchDoc, lineNum int, matchTerm string) SearchHit {
	var snip string
	if lineNum > 0 && lineNum-1 < len(d.lowerLines) {
		rawLine := d.lowerLines[lineNum-1]
		if lineNum-1 < len(d.lines) {
			rawLine = d.lines[lineNum-1]
		}
		snip = truncateMatchSnippet(rawLine, matchTerm, 110)
	} else {
		folder := d.folder
		if folder == "" {
			folder = "根目录"
		}
		date := d.date
		if date == "" {
			date = "未排期"
		}
		snip = folder + " · " + date
	}
	return SearchHit{
		RelPath: d.relPath,
		Title:   d.title,
		Folder:  d.folder,
		LineNum: lineNum,
		Snippet: snip,
		Date:    d.date,
		Status:  d.status,
	}
}

type scoredDocCandidate struct {
	doc       *searchDoc
	score     int
	modTime   int64
	lineNum   int
	matchTerm string
}

func betterDocCand(a, b scoredDocCandidate) bool {
	if a.score != b.score {
		return a.score > b.score
	}
	if a.modTime != b.modTime {
		return a.modTime > b.modTime
	}
	return a.doc.relPath < b.doc.relPath
}

func insertTopKDocCand(top []scoredDocCandidate, cand scoredDocCandidate, limit int) []scoredDocCandidate {
	if len(top) >= limit && !betterDocCand(cand, top[len(top)-1]) {
		return top
	}
	// Binary search insertion position (keep top sorted descending).
	lo, hi := 0, len(top)
	for lo < hi {
		mid := (lo + hi) >> 1
		if betterDocCand(cand, top[mid]) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	if len(top) < limit {
		top = append(top, scoredDocCandidate{})
	}
	if lo < len(top)-1 {
		copy(top[lo+1:], top[lo:len(top)-1])
	}
	top[lo] = cand
	return top
}

type scoredSearchHit struct {
	hit     SearchHit
	score   int
	modTime int64
}

func betterSearchHit(a, b scoredSearchHit) bool {
	if a.score != b.score {
		return a.score > b.score
	}
	if a.modTime != b.modTime {
		return a.modTime > b.modTime
	}
	return a.hit.RelPath < b.hit.RelPath
}

// SearchFullText performs lock-free RCU inverted n-gram search over titles, tags, reagents,
// folders, every line of non-template `.asterml` files, and persisted `.asterlab/runs/` records,
// with scientific symbol/separator folding, multi-term AND matching, and field-weighted ranking.
func (idx *VaultIndex) SearchFullText(query string, limit int) []SearchHit {
	qTrim := strings.TrimSpace(query)
	if idx == nil || qTrim == "" {
		return nil
	}
	if limit <= 0 {
		limit = 50
	}

	// Build query terms without slice allocation on the single-term hot path.
	var singleTermBuf [1]searchQueryTerm
	var terms []searchQueryTerm
	qLow := strings.ToLower(qTrim)
	if !hasWhitespace(qLow) {
		singleTermBuf[0] = searchQueryTerm{raw: qLow, fold: FoldSearchText(qLow)}
		terms = singleTermBuf[:]
	} else {
		fields := strings.Fields(qLow)
		terms = make([]searchQueryTerm, len(fields))
		for i, f := range fields {
			terms[i] = searchQueryTerm{raw: f, fold: FoldSearchText(f)}
		}
	}

	// Extract deduplicated folded n-grams using a stack buffer (zero heap alloc for <= 32 n-grams).
	var ngramBuf [32]uint64
	qNgrams := ngramBuf[:0]
	for _, t := range terms {
		src := t.fold
		if len([]rune(src)) < 2 {
			src = t.raw
		}
		emitTextNgrams(src, func(g uint64) {
			if len(qNgrams) < 32 {
				qNgrams = appendUniqueNgram(qNgrams, g)
			}
		})
	}

	snap := idx.activeSearchSnapshot()
	var topBuf [64]scoredDocCandidate
	var top []scoredDocCandidate
	if limit <= len(topBuf) {
		top = topBuf[:0]
	} else {
		top = make([]scoredDocCandidate, 0, min(limit, 256))
	}

	if snap != nil {
		// Candidate selection via zero-alloc two-pointer sorted posting-list intersection.
		var listBuf [32][]uint32
		lists := listBuf[:0]
		impossible := false
		if len(qNgrams) > 0 {
			for _, g := range qNgrams {
				p := snap.ngrams[g]
				if len(p) == 0 {
					impossible = true
					break
				}
				lists = append(lists, p)
			}
		}

		hasDeleted := len(snap.deleted) > 0
		hasOverlay := len(snap.overlay) > 0

		if !impossible && len(lists) > 0 {
			// Sort posting lists shortest-first (small insertion sort: zero alloc).
			for i := 1; i < len(lists); i++ {
				cur := lists[i]
				j := i - 1
				for j >= 0 && len(lists[j]) > len(cur) {
					lists[j+1] = lists[j]
					j--
				}
				lists[j+1] = cur
			}
			var candIDs []uint32
			if len(lists) == 1 {
				candIDs = lists[0]
			} else {
				var candBuf [64]uint32
				if len(lists[0]) <= len(candBuf) {
					candIDs = append(candBuf[:0], lists[0]...)
				} else {
					candIDs = make([]uint32, len(lists[0]))
					copy(candIDs, lists[0])
				}
				for _, next := range lists[1:] {
					candIDs = intersectSortedUint32(candIDs, candIDs, next)
					if len(candIDs) == 0 {
						break
					}
				}
			}
			for _, id := range candIDs {
				if int(id) >= len(snap.docs) {
					continue
				}
				d := &snap.docs[id]
				if hasDeleted && snap.deleted[d.relPath] {
					continue
				}
				if hasOverlay {
					if _, overridden := snap.overlay[d.relPath]; overridden {
						continue
					}
				}
				sc, ln, mt, ok := scoreDocForTerms(d, terms)
				if !ok {
					continue
				}
				top = insertTopKDocCand(top, scoredDocCandidate{
					doc:       d,
					score:     sc,
					modTime:   d.modTimeUnix,
					lineNum:   ln,
					matchTerm: mt,
				}, limit)
			}
		} else if len(qNgrams) == 0 {
			// Single-character fallback: scan base docs directly.
			for i := range snap.docs {
				d := &snap.docs[i]
				if hasDeleted && snap.deleted[d.relPath] {
					continue
				}
				if hasOverlay {
					if _, overridden := snap.overlay[d.relPath]; overridden {
						continue
					}
				}
				sc, ln, mt, ok := scoreDocForTerms(d, terms)
				if !ok {
					continue
				}
				top = insertTopKDocCand(top, scoredDocCandidate{
					doc:       d,
					score:     sc,
					modTime:   d.modTimeUnix,
					lineNum:   ln,
					matchTerm: mt,
				}, limit)
			}
		}

		// Always scan tiny CoW overlay (instant visibility for newly edited docs, zero zombie hits).
		if hasOverlay {
			for k := range snap.overlay {
				ov := snap.overlay[k]
				d := &ov
				sc, ln, mt, ok := scoreDocForTerms(d, terms)
				if !ok {
					continue
				}
				top = insertTopKDocCand(top, scoredDocCandidate{
					doc:       d,
					score:     sc,
					modTime:   d.modTimeUnix,
					lineNum:   ln,
					matchTerm: mt,
				}, limit)
			}
		}
	}

	// Materialize SearchHit snippets ONLY for the winning top-K docs.
	if len(top) >= limit || idx.vault == nil {
		if len(top) == 0 {
			return nil
		}
		out := make([]SearchHit, len(top))
		for i := range top {
			out[i] = buildDocSearchHit(top[i].doc, top[i].lineNum, top[i].matchTerm)
		}
		return out
	}

	runFiles := idx.loadRunSearchEntries()
	if len(runFiles) == 0 {
		if len(top) == 0 {
			return nil
		}
		out := make([]SearchHit, len(top))
		for i := range top {
			out[i] = buildDocSearchHit(top[i].doc, top[i].lineNum, top[i].matchTerm)
		}
		return out
	}

	scored := make([]scoredSearchHit, 0, len(top)+4)
	seen := make(map[string]bool, len(top))
	for i := range top {
		h := buildDocSearchHit(top[i].doc, top[i].lineNum, top[i].matchTerm)
		seen[h.RelPath+"\x00"+h.Snippet] = true
		scored = append(scored, scoredSearchHit{
			hit:     h,
			score:   top[i].score,
			modTime: top[i].modTime,
		})
	}

	idx.mu.RLock()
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
		var modTime int64
		if hasDoc {
			if strings.TrimSpace(d.Title) != "" {
				title = d.Title
			}
			folder = d.Folder
			date = d.Date
			status = d.Status
			modTime = d.ModTimeUnix
		}
		if strings.TrimSpace(title) == "" {
			title = strings.TrimSuffix(filepath.Base(rf.designRel), filepath.Ext(rf.designRel))
		}
		for _, ent := range rf.entries {
			allMatch := true
			isExact := true
			for _, t := range terms {
				if t.raw != "" && strings.Contains(ent.lowerText, t.raw) {
					continue
				}
				if t.fold != "" && strings.Contains(ent.foldedText, t.fold) {
					isExact = false
					continue
				}
				allMatch = false
				break
			}
			if !allMatch {
				continue
			}
			prefix := fmt.Sprintf("%s · 第 %d 次执行：", ent.badge, rf.runNumber)
			if rf.runNumber <= 0 {
				prefix = ent.badge + "："
			}
			snip := prefix + truncateMatchSnippet(ent.text, terms[0].raw, 110)
			key := rf.designRel + "\x00" + snip
			if seen[key] {
				continue
			}
			seen[key] = true
			sc := scoreRunFold
			if isExact {
				sc = scoreRunSub
			}
			scored = append(scored, scoredSearchHit{
				hit: SearchHit{
					RelPath: rf.designRel,
					Title:   title,
					Folder:  folder,
					LineNum: 0,
					Snippet: snip,
					Date:    date,
					Status:  status,
				},
				score:   sc,
				modTime: modTime,
			})
		}
	}
	idx.mu.RUnlock()

	if len(scored) > 1 {
		sort.Slice(scored, func(i, j int) bool { return betterSearchHit(scored[i], scored[j]) })
	}
	n := len(scored)
	if n > limit {
		n = limit
	}
	if n == 0 {
		return nil
	}
	out := make([]SearchHit, n)
	for i := 0; i < n; i++ {
		out[i] = scored[i].hit
	}
	return out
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
	if matchIdx < 0 {
		if fStart, fLen, ok := FindFoldedRuneSpan(s, lowerQuery); ok {
			matchIdx = fStart
			qRunes = make([]rune, fLen)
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
			badge:      badge,
			text:       t,
			lowerText:  strings.ToLower(t),
			foldedText: FoldSearchText(t),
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

// InvalidateRunCache clears the cached runs directory state so the next search re-scans immediately.
func (idx *VaultIndex) InvalidateRunCache() {
	if idx == nil {
		return
	}
	idx.runCacheMu.Lock()
	idx.runDirModTime = 0
	idx.runDirMissing = false
	idx.runCache = nil
	idx.runSortedCache = nil
	idx.runCacheMu.Unlock()
}

func (idx *VaultIndex) loadRunSearchEntries() []cachedRunFile {
	if idx == nil || idx.vault == nil || idx.vault.Root == "" {
		return nil
	}
	dir := idx.vault.runsDir()
	st, statErr := os.Stat(dir)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			idx.runCacheMu.Lock()
			if !idx.runDirMissing {
				idx.runDirMissing = true
				idx.runDirModTime = 0
				idx.runCache = nil
				idx.runSortedCache = nil
			}
			idx.runCacheMu.Unlock()
		}
		return nil
	}
	dirMod := st.ModTime().UnixNano()
	idx.runCacheMu.Lock()
	if !idx.runDirMissing && idx.runDirModTime == dirMod && idx.runCache != nil {
		cached := idx.runSortedCache
		idx.runCacheMu.Unlock()
		return cached
	}
	idx.runCacheMu.Unlock()

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			idx.runCacheMu.Lock()
			idx.runDirMissing = true
			idx.runDirModTime = 0
			idx.runCache = nil
			idx.runSortedCache = nil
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
	sort.Slice(out, func(i, j int) bool {
		if out[i].designRel != out[j].designRel {
			return out[i].designRel < out[j].designRel
		}
		if out[i].runNumber != out[j].runNumber {
			return out[i].runNumber < out[j].runNumber
		}
		return out[i].runID < out[j].runID
	})
	idx.runSortedCache = out
	idx.runDirModTime = dirMod
	idx.runDirMissing = false
	idx.runCacheMu.Unlock()
	return out
}

// BacklinksFor returns all experiments/notes referencing targetRel via [[wikilinks]],
// Markdown relative links `[label](rel)`, or `repeat_of`.
func (idx *VaultIndex) BacklinksFor(targetRel string) []LinkRef {
	if idx == nil || strings.TrimSpace(targetRel) == "" {
		return nil
	}
	targetSlash := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(targetRel)), "/")
	isNote := IsNoteFileName(targetSlash)
	norm := trimNoteExt(targetSlash)
	fileName := filepath.Base(targetSlash)
	base := trimNoteExt(fileName)
	idx.mu.RLock()
	targetTitle := base
	if td, ok := idx.docs[targetSlash]; ok && td.Title != "" {
		targetTitle = td.Title
	}
	var out []LinkRef
	for rel, d := range idx.docs {
		if rel == targetSlash {
			continue
		}
		if isNote && d.RepeatOf != "" {
			rNorm := trimNoteExt(strings.TrimPrefix(filepath.ToSlash(d.RepeatOf), "/"))
			if d.RepeatOf == targetSlash || rNorm == norm || strings.EqualFold(rNorm, base) || strings.EqualFold(d.RepeatOf, targetTitle) {
				out = append(out, LinkRef{SourceRel: rel, SourceTitle: d.Title, SourceDate: d.Date, Kind: "repeat_of"})
				continue
			}
		}
		matched := false
		for _, wl := range d.WikiLinks {
			wSlash := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(wl)), "./")
			wSlash = strings.TrimPrefix(wSlash, "/")
			if isNote {
				wNorm := trimNoteExt(wSlash)
				if wSlash == targetSlash || wNorm == norm || strings.EqualFold(wNorm, base) || strings.EqualFold(wNorm, targetTitle) {
					out = append(out, LinkRef{SourceRel: rel, SourceTitle: d.Title, SourceDate: d.Date, Kind: "wikilink"})
					matched = true
					break
				}
			} else {
				if wSlash == targetSlash || strings.EqualFold(wSlash, targetSlash) || strings.EqualFold(wSlash, fileName) {
					out = append(out, LinkRef{SourceRel: rel, SourceTitle: d.Title, SourceDate: d.Date, Kind: "wikilink"})
					matched = true
					break
				}
			}
		}
		if matched {
			continue
		}
		for _, ml := range d.MDLinks {
			if ml == targetSlash || strings.EqualFold(ml, targetSlash) || (isNote && trimNoteExt(ml) == norm) {
				out = append(out, LinkRef{SourceRel: rel, SourceTitle: d.Title, SourceDate: d.Date, Kind: "markdown"})
				break
			}
		}
	}
	idx.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].SourceTitle < out[j].SourceTitle })
	return out
}

// TagsByPath returns a shallow copy mapping each indexed document's relPath to its tags.
func (idx *VaultIndex) TagsByPath() map[string][]string {
	if idx == nil {
		return nil
	}
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	out := make(map[string][]string, len(idx.docs))
	for rel, d := range idx.docs {
		if len(d.Tags) > 0 {
			out[rel] = append([]string(nil), d.Tags...)
		}
	}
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
