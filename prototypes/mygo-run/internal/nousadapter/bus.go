package nousadapter

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/labio"
	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/scicamera"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
	"github.com/LLLin000/AsterNous/pkg/host"
)

// DomainAdapter handles reads and two-phase prepare/commit actions for a single
// AsterLab workspace scheme (e.g. vivarium, pantry, calendar, gallery, krt,
// timer, run, vault, ui, cfg).
type DomainAdapter interface {
	Scheme() string
	Actions() []string
	Read(ctx context.Context, u host.ParsedURI) (any, error)
	Prepare(ctx context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error)
	Commit(ctx context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error)
}

// WorkspaceBridge connects nousadapter's domain adapters directly to the live
// AsterLab *app real stores and UI callbacks. When nil (e.g. in headless unit
// tests), adapters fall back to canonical on-disk AsterLab storage files
// (`pantry.jsonl`, `bench_timer.json`, `assets/<id>.asterphoto.json`,
// `.asterlab/config.json`, and real `.md` vault files).
type WorkspaceBridge interface {
	// UI / Deep-link / Refresh
	NotifyDomainMutated(schemes ...string)
	HandleWorkspaceURI(uri string) error

	// Vivarium
	ListVivariumCages() ([]tools.VivariumCage, error)
	SaveVivariumCages(cages []tools.VivariumCage) error
	UpsertVivariumCage(cage tools.VivariumCage) (tools.VivariumCage, error)
	DeleteVivariumCage(cageID string) error
	SplitVivariumCage(parentID string, splitMale, splitFemale int) (tools.VivariumCage, error)
	PlanGB14925BatchCages(template tools.VivariumCage, totalCount int, commit bool) (vivarium.BatchCagePlan, []tools.VivariumCage, error)
	RecordVivariumWeigh(cageID string, weightsByAnimal map[int]float64, avgWeightG float64, note string) (tools.VivariumCage, error)
	RecordVivariumAttrition(cageID string, rec vivarium.AttritionRecord) (tools.VivariumCage, error)
	ToggleVivariumMilestone(cageID, milestoneID string) (string, bool, error)
	ShiftVivariumMilestones(cageIDs []string, deltaDays int) (int, error)
	ApplyVivariumTemplate(cageIDs []string, tpl vivarium.ScheduleTemplate, startDateYMD string) (int, error)
	HarvestVivariumToCryoBox(cageIDs []string, animalIndices map[string][]int, tissues []string, targetBoxID string) ([]vivarium.HarvestCryoRef, error)
	SelectedVivariumCageIDs() []string
	SelectVivariumCageIDs(ids []string)

	// Pantry & Boxes
	ListPantry() (runs.PantryLedger, map[string]tools.PantryItemMeta, []tools.PantryBox, error)
	UpsertPantryItem(input runs.PantryUpsert, meta *tools.PantryItemMeta) (runs.PantryItem, tools.PantryItemMeta, error)
	DeletePantryItem(itemID string, expectedRevision *int64) error
	DispensePantryItem(itemID string, delta float64, unit, operator string) error
	DiscardPantryItem(itemID, operator string) error
	BatchRelocatePantry(ids []string, zoneKey, customLocation string) (int, error)
	BatchDepletePantry(ids []string) (int, error)
	UpsertPantryBox(box tools.PantryBox) (tools.PantryBox, error)
	DeletePantryBox(boxID string) error
	PlacePantryInBoxSlots(itemID, boxID string, slots []string, appendSlot bool) error
	MovePantryBoxSlot(itemID, boxID, fromSlot, toSlot string) error
	RemovePantryBoxSlots(itemID, boxID string, slots []string) ([]string, error)
	SelectedPantryIDs() []string
	SelectPantryIDs(ids []string)
	ExportPantry(scope tools.PantryExportScope, format string, selectedOnly bool) (filename string, data []byte, savedPath string, rowCount int, err error)
	TraceAnimalFromPantryItem(itemID string) (vivarium.HarvestCryoRef, bool)

	// Calendar
	ListCalendarEvents() ([]schedule.Event, []CalendarExperimentEntry)
	RescheduleExperiment(relPath, newDateYMD, newStartHHMM string, cascade bool) error
	ToggleCalendarEventDone(ev schedule.Event) (string, bool, error)
	CreateExperimentOnDate(folderRel, dateYMD, startTimeHHMM string) (string, error)

	// Gallery
	ListGalleryPhotos(bucket string) ([]scicamera.GalleryItem, error)
	UpdateGalleryPhotoMeta(labPhotoID string, mutate func(*scicamera.PhotoMetadata)) (scicamera.PhotoMetadata, error)
	LinkGalleryPhotoToDoc(labPhotoID, docPath string) (bool, error)
	PickGalleryStackBest(labPhotoID string) error
	RefreshGallery()
	SelectedGalleryIDs() []string

	// KRT
	ExtractKRT(scope, relPath, folderRel string) (labio.KRTResult, error)
	SyncKRTToPantry(rows []labio.KRTRow) (int, error)
	ExportKRT(scope, relPath, folderRel, format string, syncToPantry bool) (filename string, data []byte, savedPath string, rowCount int, syncedCount int, err error)

	// Config
	ReadConfig() (map[string]any, error)
	UpdateConfig(patch map[string]any) (map[string]any, error)
}

// GallerySelectionBridge is an optional extension to WorkspaceBridge that
// allows `ui.select gallery://...` to highlight items directly in the live Gallery UI.
type GallerySelectionBridge interface {
	SelectGalleryIDs(ids []string, add bool) error
}

// CalendarExperimentEntry is a lightweight bridge projection of a scheduled
// `.md` experiment or derived multi-day step.
type CalendarExperimentEntry struct {
	ID          string  `json:"id"`
	FilePath    string  `json:"file_path"`
	Title       string  `json:"title"`
	Date        string  `json:"date"`
	StartHour   float32 `json:"start_hour,omitempty"`
	DurationMin int     `json:"duration_min,omitempty"`
	Stage       string  `json:"stage,omitempty"`
	Folder      string  `json:"folder,omitempty"`
	StepID      string  `json:"step_id,omitempty"`
	StepTitle   string  `json:"step_title,omitempty"`
	DayBadge    string  `json:"day_badge,omitempty"`
}

// WorkspaceBus dispatches workspace URI reads and two-phase domain actions
// across registered pluggable DomainAdapters.
type WorkspaceBus struct {
	mu         sync.RWMutex
	a          *adapter
	byScheme   map[string]DomainAdapter
	byAction   map[string]DomainAdapter
	actionList []string
}

// NewWorkspaceBus constructs an empty WorkspaceBus.
func NewWorkspaceBus() *WorkspaceBus {
	return &WorkspaceBus{
		byScheme: make(map[string]DomainAdapter),
		byAction: make(map[string]DomainAdapter),
	}
}

// BuildDefaultWorkspaceBus registers all 10 AsterLab domain adapters (covering
// all canonical actions) onto a fresh WorkspaceBus bound to adapter a.
func BuildDefaultWorkspaceBus(a *adapter) *WorkspaceBus {
	bus := NewWorkspaceBus()
	bus.a = a
	bus.Register(&vivariumAdapter{a: a})
	bus.Register(&pantryAdapter{a: a})
	bus.Register(&calendarAdapter{a: a})
	bus.Register(&galleryAdapter{a: a})
	bus.Register(&krtAdapter{a: a})
	bus.Register(&timerAdapter{a: a})
	bus.Register(&runAdapter{a: a})
	bus.Register(&vaultAdapter{a: a})
	bus.Register(&uiAdapter{a: a})
	bus.Register(&cfgAdapter{a: a})
	return bus
}

// SetModeLab updates the authoritative ModeLab state immediately so both
// headless/CLI servers and async-posted live GUI sessions see mode transitions
// (e.g. Run -> Design) on the very next read("ui://state") or edit call.
func (b *WorkspaceBus) SetModeLab(lab bool) {
	if b == nil || b.a == nil {
		return
	}
	b.a.setModeLabOverride(lab)
}

// ModeLab returns the current effective ModeLab state of the bound adapter.
func (b *WorkspaceBus) ModeLab() bool {
	if b == nil || b.a == nil {
		return false
	}
	return b.a.modeLab()
}

// Register attaches a DomainAdapter by its canonical scheme and all declared actions.
func (b *WorkspaceBus) Register(da DomainAdapter) {
	if b == nil || da == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	scheme := strings.ToLower(strings.TrimSpace(da.Scheme()))
	if scheme != "" {
		b.byScheme[scheme] = da
	}
	for _, rawAct := range da.Actions() {
		act := strings.ToLower(strings.TrimSpace(rawAct))
		if act == "" {
			continue
		}
		if _, exists := b.byAction[act]; !exists {
			b.actionList = append(b.actionList, act)
		}
		b.byAction[act] = da
	}
}

// HasScheme reports whether a DomainAdapter is registered for scheme.
func (b *WorkspaceBus) HasScheme(scheme string) bool {
	if b == nil {
		return false
	}
	s := normalizeBusScheme(scheme)
	b.mu.RLock()
	_, ok := b.byScheme[s]
	b.mu.RUnlock()
	return ok
}

// HasAction reports whether action (e.g. "vivarium.split") is registered on the bus.
func (b *WorkspaceBus) HasAction(action string) bool {
	if b == nil {
		return false
	}
	act := strings.ToLower(strings.TrimSpace(action))
	b.mu.RLock()
	_, ok := b.byAction[act]
	b.mu.RUnlock()
	return ok
}

// RegisteredActions returns all registered action names in deterministic order.
func (b *WorkspaceBus) RegisteredActions() []string {
	if b == nil {
		return nil
	}
	b.mu.RLock()
	out := append([]string(nil), b.actionList...)
	b.mu.RUnlock()
	return out
}

func normalizeBusScheme(scheme string) string {
	s := strings.ToLower(strings.TrimSpace(scheme))
	if s == "app" {
		return "ui"
	}
	return s
}

// ReadURI parses rawURI via host.ParseWorkspaceURI, applies optional fallback
// query/offset/limit overrides, and dispatches to the registered DomainAdapter.
func (b *WorkspaceBus) ReadURI(ctx context.Context, rawURI, extraQuery string, offset, limit int) (string, error) {
	u, err := host.ParseWorkspaceURI(rawURI)
	if err != nil {
		return "", fmt.Errorf("[INVALID_URI] %w", err)
	}
	if u.Query == "" && strings.TrimSpace(extraQuery) != "" {
		u.Query = strings.TrimSpace(extraQuery)
	}
	if offset > 0 && u.Offset == 0 {
		u.Offset = offset
	}
	if limit > 0 && !u.LimitExplicit {
		u.Limit = limit
	}

	b.mu.RLock()
	da := b.byScheme[normalizeBusScheme(u.Scheme)]
	b.mu.RUnlock()
	if da == nil {
		if b.a != nil && b.a.p.OnPluginReadURI != nil {
			effectiveURI := strings.TrimSpace(rawURI)
			if q := strings.TrimSpace(extraQuery); q != "" && !strings.Contains(effectiveURI, "?") {
				effectiveURI += "?q=" + url.QueryEscape(q)
			}
			body, matched, rerr := b.a.p.OnPluginReadURI(ctx, effectiveURI)
			if matched {
				if rerr != nil {
					return "", rerr
				}
				return body, nil
			}
		}
		return "", fmt.Errorf("[UNSUPPORTED_SCHEME] no domain adapter registered for scheme %q", u.Scheme)
	}
	res, err := da.Read(ctx, u)
	if err != nil {
		return "", err
	}
	if s, ok := res.(string); ok {
		return s, nil
	}
	return marshalJSON(res)
}

// PrepareWorkspaceAction parses req.Target (if non-empty) and dispatches to the
// DomainAdapter owning req.Action.
func (b *WorkspaceBus) PrepareWorkspaceAction(ctx context.Context, req host.ActionRequest) (*host.WorkspaceEditPrepared, error) {
	act := strings.ToLower(strings.TrimSpace(req.Action))
	if act == "" {
		return nil, fmt.Errorf("[INVALID_ARGS] action is required")
	}
	b.mu.RLock()
	da := b.byAction[act]
	b.mu.RUnlock()
	if da == nil {
		return nil, fmt.Errorf("[UNKNOWN_ACTION] no domain adapter registered for action %q", req.Action)
	}
	var parsed host.ParsedURI
	target := strings.TrimSpace(req.Target)
	if target != "" {
		var err error
		parsed, err = host.ParseWorkspaceURI(target)
		if err != nil {
			return nil, fmt.Errorf("[INVALID_URI] %w", err)
		}
	}
	params := req.Params
	if params == nil {
		params = map[string]any{}
	}
	prep, err := da.Prepare(ctx, act, parsed, params)
	if err != nil {
		return nil, err
	}
	if prep == nil {
		prep = &host.WorkspaceEditPrepared{}
	}
	if prep.Action == "" {
		prep.Action = act
	}
	if prep.Target == "" {
		prep.Target = target
	}
	return prep, nil
}

// CommitWorkspaceAction dispatches a prepared action to its owning DomainAdapter.
func (b *WorkspaceBus) CommitWorkspaceAction(ctx context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	if prepared == nil {
		return nil, fmt.Errorf("[INVALID_ARGS] prepared action is nil")
	}
	act := strings.ToLower(strings.TrimSpace(prepared.Action))
	b.mu.RLock()
	da := b.byAction[act]
	b.mu.RUnlock()
	if da == nil {
		return nil, fmt.Errorf("[UNKNOWN_ACTION] no domain adapter registered for action %q", prepared.Action)
	}
	res, err := da.Commit(ctx, prepared)
	if err != nil {
		return nil, err
	}
	if res == nil {
		res = &host.WorkspaceEditResult{OK: true}
	}
	if res.Action == "" {
		res.Action = act
	}
	if res.Target == "" {
		res.Target = prepared.Target
	}
	return res, nil
}

// ---------------------------------------------------------------------------
// Canonical Headless Store Helpers (ZERO shadow files!)
// Reads & writes ONLY real AsterLab files:
//   - `<Vault>/.asterlab/pantry.jsonl` (camelCase reagent+meta / box / vivarium)
//   - `<Vault>/.asterlab/bench_timer.json` (camelCase benchTimerPersist)
//   - `<Vault>/assets/<id>.asterphoto.json` (scicamera.PhotoMetadata)
//   - `<Vault>/.asterlab/config.json` (vault.Config)
// ---------------------------------------------------------------------------

type canonicalPantryStore struct {
	Items    []runs.PantryItem
	Meta     map[string]tools.PantryItemMeta
	Boxes    []tools.PantryBox
	Vivarium []tools.VivariumCage
}

type canonicalSchemaRec struct {
	Type    string `json:"type"`
	Version int    `json:"version"`
}

type canonicalBoxRec struct {
	Type     string              `json:"type"`
	ID       string              `json:"id"`
	Name     string              `json:"name"`
	Kind     tools.PantryBoxKind `json:"kind"`
	ZoneKey  string              `json:"zoneKey"`
	Canister string              `json:"canister,omitempty"`
	Rack     string              `json:"rack,omitempty"`
	ShelfPos string              `json:"shelfPos,omitempty"`
	Rows     int                 `json:"rows"`
	Cols     int                 `json:"cols"`
	Notes    string              `json:"notes,omitempty"`
}

type canonicalReagentRec struct {
	Type                string                `json:"type"`
	ID                  string                `json:"id"`
	LabelCode           string                `json:"labelCode,omitempty"`
	ProjectID           string                `json:"projectId,omitempty"`
	Name                string                `json:"name"`
	Location            string                `json:"location,omitempty"`
	PurchasedOn         string                `json:"purchasedOn,omitempty"`
	OpenedOn            string                `json:"openedOn,omitempty"`
	ShelfLifeDays       *uint32               `json:"shelfLifeDays,omitempty"`
	OpenedShelfLifeDays *uint32               `json:"openedShelfLifeDays,omitempty"`
	Exhausted           bool                  `json:"exhausted,omitempty"`
	Revision            int64                 `json:"revision"`
	CreatedAt           string                `json:"createdAt,omitempty"`
	UpdatedAt           string                `json:"updatedAt,omitempty"`
	Meta                *tools.PantryItemMeta `json:"meta,omitempty"`
}

type canonicalVivariumRec struct {
	Type string `json:"type"`
	tools.VivariumCage
}

func canonicalPantryPath(vaultRoot string) string {
	return filepath.Join(vaultRoot, ".asterlab", "pantry.jsonl")
}

func canonicalPantryCacheKey(path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

func emptyCanonicalPantryStore() canonicalPantryStore {
	return canonicalPantryStore{
		Items:    []runs.PantryItem{},
		Meta:     map[string]tools.PantryItemMeta{},
		Boxes:    []tools.PantryBox{},
		Vivarium: []tools.VivariumCage{},
	}
}

const maxPantrySnapshotCacheEntries = 32

type canonicalMetaRec struct {
	Type string               `json:"type"`
	ID   string               `json:"id"`
	Meta tools.PantryItemMeta `json:"meta"`
}

func isEmptyCanonicalPantryMeta(m tools.PantryItemMeta) bool {
	return m.ItemType == "" &&
		m.SampleKind == "" &&
		m.Passage == "" &&
		m.FrozenOn == "" &&
		m.CryoMedium == "" &&
		m.Concentration == "" &&
		m.Operator == "" &&
		m.VesselID == "" &&
		m.CustomStickerRel == "" &&
		m.Vendor == "" &&
		m.CatalogNo == "" &&
		m.LotNo == "" &&
		m.VolumeNote == "" &&
		m.ProductURL == "" &&
		m.Notes == "" &&
		len(m.Manuals) == 0 &&
		m.BoxID == "" &&
		m.BoxSlot == "" &&
		len(m.BoxSlots) == 0 &&
		m.RemainingQty == 0 &&
		m.QtyUnit == "" &&
		m.LowStockThreshold == 0 &&
		m.ExpiresOn == "" &&
		m.RestockBy == "" &&
		len(m.StockLedger) == 0
}

type pantrySnapshotEntry struct {
	modTimeUnixNano int64
	size            int64
	derivedYear     int
	derivedMonth    time.Month
	derivedDay      int
	insertedSeq     uint64
	deltaLines      int
	endsWithNL      bool
	store           canonicalPantryStore
	metaDelta       map[string]*tools.PantryItemMeta // nil value means deleted; lazily merged into store.Meta on full read
	itemsByID       map[string]int
	boxesByID       map[string]int
	vivByID         map[string]int
}

func (e *pantrySnapshotEntry) metaForID(id string) (tools.PantryItemMeta, bool) {
	if len(e.metaDelta) > 0 {
		if ptr, ok := e.metaDelta[id]; ok {
			if ptr == nil {
				return tools.PantryItemMeta{}, false
			}
			return *ptr, true
		}
	}
	m, ok := e.store.Meta[id]
	return m, ok
}

func (e *pantrySnapshotEntry) materializeMeta() canonicalPantryStore {
	if len(e.metaDelta) == 0 {
		return e.store
	}
	nextMeta := make(map[string]tools.PantryItemMeta, len(e.store.Meta)+len(e.metaDelta))
	for k, v := range e.store.Meta {
		nextMeta[k] = v
	}
	for id, ptr := range e.metaDelta {
		if ptr == nil || isEmptyCanonicalPantryMeta(*ptr) {
			delete(nextMeta, id)
		} else {
			nextMeta[id] = *ptr
		}
	}
	st := e.store
	st.Meta = nextMeta
	return st
}

func buildCanonicalIndices(st canonicalPantryStore) (map[string]int, map[string]int, map[string]int) {
	itemsByID := make(map[string]int, len(st.Items))
	for i, it := range st.Items {
		itemsByID[it.ID] = i
	}
	boxesByID := make(map[string]int, len(st.Boxes))
	for i, bx := range st.Boxes {
		boxesByID[bx.ID] = i
	}
	vivByID := make(map[string]int, len(st.Vivarium))
	for i, cg := range st.Vivarium {
		vivByID[cg.ID] = i
	}
	return itemsByID, boxesByID, vivByID
}

// pantrySnapshotCache caches parsed canonical `pantry.jsonl` snapshots keyed by
// normalized file path and validated against (ModTime().UnixNano(), Size()) plus
// the local calendar date used for derived expiry status.
type pantrySnapshotCache struct {
	mu       sync.RWMutex
	fileMu   sync.RWMutex
	saveMu   sync.Mutex
	writeGen uint64
	seq      uint64
	entries  map[string]pantrySnapshotEntry
}

func newPantrySnapshotCache() *pantrySnapshotCache {
	return &pantrySnapshotCache{
		entries: make(map[string]pantrySnapshotEntry),
	}
}

var canonicalPantryCache = newPantrySnapshotCache()

func (c *pantrySnapshotCache) get(key string, fi os.FileInfo, now time.Time) (canonicalPantryStore, uint64, bool) {
	ent, gen, ok := c.getEntry(key, fi, now)
	if !ok {
		return canonicalPantryStore{}, gen, false
	}
	if len(ent.metaDelta) == 0 {
		return ent.store, gen, true
	}
	// Lazily materialize pending metaDelta once on full read and store back if unchanged.
	st := ent.materializeMeta()
	c.mu.Lock()
	if cur, exists := c.entries[key]; exists && c.writeGen == gen && len(cur.metaDelta) > 0 {
		cur.store = st
		cur.metaDelta = nil
		c.entries[key] = cur
	}
	c.mu.Unlock()
	return st, gen, true
}

func (c *pantrySnapshotCache) getEntry(key string, fi os.FileInfo, now time.Time) (pantrySnapshotEntry, uint64, bool) {
	y, m, d := now.Date()
	c.mu.RLock()
	gen := c.writeGen
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if ok &&
		entry.modTimeUnixNano == fi.ModTime().UnixNano() &&
		entry.size == fi.Size() &&
		entry.derivedYear == y &&
		entry.derivedMonth == m &&
		entry.derivedDay == d {
		return entry, gen, true
	}
	return pantrySnapshotEntry{}, gen, false
}

func (c *pantrySnapshotCache) hasKey(key string) bool {
	c.mu.RLock()
	_, ok := c.entries[key]
	c.mu.RUnlock()
	return ok
}

func (c *pantrySnapshotCache) invalidate(key string) {
	c.mu.Lock()
	c.writeGen++
	delete(c.entries, key)
	c.mu.Unlock()
}

func (c *pantrySnapshotCache) putIfUnchanged(key string, expectedGen uint64, fi os.FileInfo, now time.Time, st canonicalPantryStore, deltaLines int, endsWithNL bool) {
	y, m, d := now.Date()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.writeGen != expectedGen {
		return
	}
	itemsByID, boxesByID, vivByID := buildCanonicalIndices(st)
	c.putEntryLocked(key, pantrySnapshotEntry{
		modTimeUnixNano: fi.ModTime().UnixNano(),
		size:            fi.Size(),
		derivedYear:     y,
		derivedMonth:    m,
		derivedDay:      d,
		deltaLines:      deltaLines,
		endsWithNL:      endsWithNL,
		store:           st,
		itemsByID:       itemsByID,
		boxesByID:       boxesByID,
		vivByID:         vivByID,
	})
}

func (c *pantrySnapshotCache) putAfterSave(key string, fi os.FileInfo, statErr error, now time.Time, st canonicalPantryStore) {
	y, m, d := now.Date()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writeGen++
	if statErr != nil {
		delete(c.entries, key)
		return
	}
	itemsByID, boxesByID, vivByID := buildCanonicalIndices(st)
	c.putEntryLocked(key, pantrySnapshotEntry{
		modTimeUnixNano: fi.ModTime().UnixNano(),
		size:            fi.Size(),
		derivedYear:     y,
		derivedMonth:    m,
		derivedDay:      d,
		deltaLines:      0,
		endsWithNL:      true,
		store:           st,
		itemsByID:       itemsByID,
		boxesByID:       boxesByID,
		vivByID:         vivByID,
	})
}

func (c *pantrySnapshotCache) putEntryAfterDelta(key string, fi os.FileInfo, statErr error, ent pantrySnapshotEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writeGen++
	if statErr != nil || fi == nil {
		delete(c.entries, key)
		return
	}
	ent.modTimeUnixNano = fi.ModTime().UnixNano()
	ent.size = fi.Size()
	c.putEntryLocked(key, ent)
}

func (c *pantrySnapshotCache) putEntryLocked(key string, ent pantrySnapshotEntry) {
	if _, exists := c.entries[key]; !exists && len(c.entries) >= maxPantrySnapshotCacheEntries {
		var oldestKey string
		var oldestSeq uint64
		first := true
		for k, cur := range c.entries {
			if first || cur.insertedSeq < oldestSeq {
				oldestKey = k
				oldestSeq = cur.insertedSeq
				first = false
			}
		}
		if oldestKey != "" {
			delete(c.entries, oldestKey)
		}
	}
	c.seq++
	ent.insertedSeq = c.seq
	c.entries[key] = ent
}

func cloneUint32Ptr(p *uint32) *uint32 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneInt64Ptr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func clonePantryItem(it runs.PantryItem) runs.PantryItem {
	it.ShelfLifeDays = cloneUint32Ptr(it.ShelfLifeDays)
	it.OpenedShelfLifeDays = cloneUint32Ptr(it.OpenedShelfLifeDays)
	it.DaysRemaining = cloneInt64Ptr(it.DaysRemaining)
	return it
}

func clonePantryItemMeta(m tools.PantryItemMeta) tools.PantryItemMeta {
	if len(m.Manuals) > 0 {
		m.Manuals = append([]tools.PantryManual(nil), m.Manuals...)
	} else {
		m.Manuals = nil
	}
	if len(m.BoxSlots) > 0 {
		m.BoxSlots = append([]string(nil), m.BoxSlots...)
	} else {
		m.BoxSlots = nil
	}
	if len(m.StockLedger) > 0 {
		m.StockLedger = append([]reagent.StockTx(nil), m.StockLedger...)
	} else {
		m.StockLedger = nil
	}
	return m
}

func cloneVivariumCage(cg tools.VivariumCage) tools.VivariumCage {
	if len(cg.WeightHistory) > 0 {
		cg.WeightHistory = append([]tools.WeightEntry(nil), cg.WeightHistory...)
	} else {
		cg.WeightHistory = nil
	}
	if len(cg.Milestones) > 0 {
		cg.Milestones = append([]vivarium.Milestone(nil), cg.Milestones...)
	} else {
		cg.Milestones = nil
	}
	if len(cg.IndividualWeights) > 0 {
		cg.IndividualWeights = append([]vivarium.IndividualWeight(nil), cg.IndividualWeights...)
	} else {
		cg.IndividualWeights = nil
	}
	if len(cg.HarvestRefs) > 0 {
		cg.HarvestRefs = append([]vivarium.HarvestCryoRef(nil), cg.HarvestRefs...)
	} else {
		cg.HarvestRefs = nil
	}
	if len(cg.Attritions) > 0 {
		cg.Attritions = append([]vivarium.AttritionRecord(nil), cg.Attritions...)
	} else {
		cg.Attritions = nil
	}
	return cg
}

func cloneCanonicalPantryStore(src canonicalPantryStore) canonicalPantryStore {
	dst := canonicalPantryStore{
		Items:    make([]runs.PantryItem, len(src.Items)),
		Meta:     make(map[string]tools.PantryItemMeta, len(src.Meta)),
		Boxes:    make([]tools.PantryBox, len(src.Boxes)),
		Vivarium: make([]tools.VivariumCage, len(src.Vivarium)),
	}
	for i, it := range src.Items {
		dst.Items[i] = clonePantryItem(it)
	}
	for k, m := range src.Meta {
		dst.Meta[k] = clonePantryItemMeta(m)
	}
	copy(dst.Boxes, src.Boxes)
	for i, cg := range src.Vivarium {
		dst.Vivarium[i] = cloneVivariumCage(cg)
	}
	return dst
}

// normalizeCanonicalPantryStore produces an immutable, deeply-cloned snapshot
// matching the exact deduplication and derived-status semantics of parsing
// `pantry.jsonl` from disk.
func normalizeCanonicalPantryStore(src canonicalPantryStore, now time.Time) canonicalPantryStore {
	dst := canonicalPantryStore{
		Items:    make([]runs.PantryItem, 0, len(src.Items)),
		Meta:     make(map[string]tools.PantryItemMeta, len(src.Meta)),
		Boxes:    make([]tools.PantryBox, 0, len(src.Boxes)),
		Vivarium: make([]tools.VivariumCage, 0, len(src.Vivarium)),
	}

	boxIdx := make(map[string]int, len(src.Boxes))
	for _, bx := range src.Boxes {
		if strings.TrimSpace(bx.ID) == "" {
			continue
		}
		if i, ok := boxIdx[bx.ID]; ok {
			dst.Boxes[i] = bx
		} else {
			boxIdx[bx.ID] = len(dst.Boxes)
			dst.Boxes = append(dst.Boxes, bx)
		}
	}

	itemIdx := make(map[string]int, len(src.Items))
	for _, it := range src.Items {
		if strings.TrimSpace(it.ID) == "" {
			continue
		}
		persisted := runs.PantryItem{
			ID:                  it.ID,
			LabelCode:           it.LabelCode,
			ProjectID:           it.ProjectID,
			Name:                it.Name,
			Location:            it.Location,
			PurchasedOn:         it.PurchasedOn,
			OpenedOn:            it.OpenedOn,
			ShelfLifeDays:       cloneUint32Ptr(it.ShelfLifeDays),
			OpenedShelfLifeDays: cloneUint32Ptr(it.OpenedShelfLifeDays),
			Exhausted:           it.Exhausted,
			Revision:            it.Revision,
			CreatedAt:           it.CreatedAt,
			UpdatedAt:           it.UpdatedAt,
		}
		derived := derivePantryItemStatus(persisted, now)
		if i, ok := itemIdx[it.ID]; ok {
			dst.Items[i] = derived
		} else {
			itemIdx[it.ID] = len(dst.Items)
			dst.Items = append(dst.Items, derived)
		}
	}

	for id, m := range src.Meta {
		if strings.TrimSpace(id) == "" {
			continue
		}
		dst.Meta[id] = clonePantryItemMeta(m)
	}

	vivIdx := make(map[string]int, len(src.Vivarium))
	for _, cg := range src.Vivarium {
		if strings.TrimSpace(cg.ID) == "" {
			continue
		}
		cloned := cloneVivariumCage(cg)
		if i, ok := vivIdx[cg.ID]; ok {
			dst.Vivarium[i] = cloned
		} else {
			vivIdx[cg.ID] = len(dst.Vivarium)
			dst.Vivarium = append(dst.Vivarium, cloned)
		}
	}

	return dst
}

func peekCanonicalJSONLType(line []byte) (string, bool) {
	n := len(line)
	i := 0
	for i < n && (line[i] == ' ' || line[i] == '\t' || line[i] == '\r' || line[i] == '\n') {
		i++
	}
	if i >= n || line[i] != '{' {
		return "", false
	}
	i++
	depth := 1
	inStr := false
	expectKey := true
	for i < n {
		c := line[i]
		if inStr {
			if c == '\\' {
				i += 2
				continue
			}
			if c == '"' {
				inStr = false
			}
			i++
			continue
		}
		switch c {
		case ' ', '\t', '\r', '\n':
			i++
		case '{', '[':
			depth++
			expectKey = (c == '{')
			i++
		case '}', ']':
			depth--
			if depth <= 0 {
				return "", true
			}
			expectKey = false
			i++
		case ',':
			if depth == 1 {
				expectKey = true
			}
			i++
		case '"':
			if depth == 1 && expectKey {
				start := i + 1
				j := start
				escaped := false
				for j < n {
					if line[j] == '\\' {
						escaped = true
						j += 2
						continue
					}
					if line[j] == '"' {
						break
					}
					j++
				}
				if j >= n {
					return "", false
				}
				key := line[start:j]
				i = j + 1
				expectKey = false
				if !escaped && len(key) == 4 && string(key) == "type" {
					for i < n && (line[i] == ' ' || line[i] == '\t' || line[i] == '\r' || line[i] == '\n') {
						i++
					}
					if i >= n || line[i] != ':' {
						return "", false
					}
					i++
					for i < n && (line[i] == ' ' || line[i] == '\t' || line[i] == '\r' || line[i] == '\n') {
						i++
					}
					if i >= n || line[i] != '"' {
						return "", false
					}
					vStart := i + 1
					vEnd := vStart
					for vEnd < n {
						if line[vEnd] == '\\' {
							return "", false
						}
						if line[vEnd] == '"' {
							break
						}
						vEnd++
					}
					if vEnd >= n {
						return "", false
					}
					return string(line[vStart:vEnd]), true
				}
			} else {
				inStr = true
				i++
			}
		default:
			i++
		}
	}
	return "", false
}

func parseCanonicalPantryBytes(raw []byte, now time.Time) canonicalPantryStore {
	st, _ := parseCanonicalPantryBytesWithStats(raw, now)
	return st
}

func parseCanonicalPantryBytesWithStats(raw []byte, now time.Time) (canonicalPantryStore, int) {
	st := emptyCanonicalPantryStore()
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	itemsByID := map[string]runs.PantryItem{}
	boxesByID := map[string]tools.PantryBox{}
	vivByID := map[string]tools.VivariumCage{}
	var itemOrder, boxOrder, vivOrder []string
	dataLines := 0

	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		recType, ok := peekCanonicalJSONLType(line)
		if !ok {
			var probe struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(line, &probe) != nil {
				continue
			}
			recType = probe.Type
		}
		switch strings.ToLower(strings.TrimSpace(recType)) {
		case "schema":
			continue
		case "box":
			dataLines++
			var br canonicalBoxRec
			if json.Unmarshal(line, &br) != nil || strings.TrimSpace(br.ID) == "" {
				continue
			}
			if _, ok := boxesByID[br.ID]; !ok {
				boxOrder = append(boxOrder, br.ID)
			}
			boxesByID[br.ID] = tools.PantryBox{
				ID:       br.ID,
				Name:     br.Name,
				Kind:     br.Kind,
				ZoneKey:  br.ZoneKey,
				Canister: br.Canister,
				Rack:     br.Rack,
				ShelfPos: br.ShelfPos,
				Rows:     br.Rows,
				Cols:     br.Cols,
				Notes:    br.Notes,
			}
		case "vivarium":
			dataLines++
			var vr canonicalVivariumRec
			if json.Unmarshal(line, &vr) != nil || strings.TrimSpace(vr.ID) == "" {
				continue
			}
			if _, ok := vivByID[vr.ID]; !ok {
				vivOrder = append(vivOrder, vr.ID)
			}
			vivByID[vr.ID] = vr.VivariumCage
		case "meta":
			dataLines++
			var mr struct {
				ID   string               `json:"id"`
				Meta tools.PantryItemMeta `json:"meta"`
			}
			if json.Unmarshal(line, &mr) == nil && strings.TrimSpace(mr.ID) != "" {
				if isEmptyCanonicalPantryMeta(mr.Meta) {
					delete(st.Meta, mr.ID)
				} else {
					st.Meta[mr.ID] = mr.Meta
				}
			}
		case "reagent", "item", "":
			dataLines++
			var rr canonicalReagentRec
			if json.Unmarshal(line, &rr) != nil || strings.TrimSpace(rr.ID) == "" {
				continue
			}
			if _, ok := itemsByID[rr.ID]; !ok {
				itemOrder = append(itemOrder, rr.ID)
			}
			it := runs.PantryItem{
				ID:                  rr.ID,
				LabelCode:           rr.LabelCode,
				ProjectID:           rr.ProjectID,
				Name:                rr.Name,
				Location:            rr.Location,
				PurchasedOn:         rr.PurchasedOn,
				OpenedOn:            rr.OpenedOn,
				ShelfLifeDays:       rr.ShelfLifeDays,
				OpenedShelfLifeDays: rr.OpenedShelfLifeDays,
				Exhausted:           rr.Exhausted,
				Revision:            rr.Revision,
				CreatedAt:           rr.CreatedAt,
				UpdatedAt:           rr.UpdatedAt,
			}
			itemsByID[rr.ID] = derivePantryItemStatus(it, now)
			if rr.Meta != nil {
				if isEmptyCanonicalPantryMeta(*rr.Meta) {
					delete(st.Meta, rr.ID)
				} else {
					st.Meta[rr.ID] = *rr.Meta
				}
			}
		}
	}
	for _, id := range itemOrder {
		st.Items = append(st.Items, itemsByID[id])
	}
	for _, id := range boxOrder {
		st.Boxes = append(st.Boxes, boxesByID[id])
	}
	for _, id := range vivOrder {
		st.Vivarium = append(st.Vivarium, vivByID[id])
	}
	uniqueRecords := len(st.Items) + len(st.Boxes) + len(st.Vivarium)
	deltaLines := dataLines - uniqueRecords
	if deltaLines < 0 {
		deltaLines = 0
	}
	return st, deltaLines
}

// loadCanonicalPantryStoreReadOnly returns the cached immutable snapshot of
// `<vaultRoot>/.asterlab/pantry.jsonl` validated by (ModTime().UnixNano(), Size()).
// Callers MUST NOT mutate the returned slices, maps, or nested slices/pointers.
func loadCanonicalPantryStoreReadOnly(vaultRoot string) (canonicalPantryStore, error) {
	path := canonicalPantryPath(vaultRoot)
	key := canonicalPantryCacheKey(path)
	canonicalPantryCache.fileMu.RLock()
	fi, err := os.Stat(path)
	if err != nil {
		canonicalPantryCache.fileMu.RUnlock()
		if os.IsNotExist(err) {
			if canonicalPantryCache.hasKey(key) {
				canonicalPantryCache.invalidate(key)
			}
			return emptyCanonicalPantryStore(), nil
		}
		return emptyCanonicalPantryStore(), err
	}

	now := time.Now()
	if snap, gen, ok := canonicalPantryCache.get(key, fi, now); ok {
		canonicalPantryCache.fileMu.RUnlock()
		return snap, nil
	} else {
		f, openErr := os.Open(path)
		if openErr != nil {
			canonicalPantryCache.fileMu.RUnlock()
			if os.IsNotExist(openErr) {
				if canonicalPantryCache.hasKey(key) {
					canonicalPantryCache.invalidate(key)
				}
				return emptyCanonicalPantryStore(), nil
			}
			return emptyCanonicalPantryStore(), openErr
		}
		readFi, statErr := f.Stat()
		raw, readErr := io.ReadAll(f)
		_ = f.Close()
		canonicalPantryCache.fileMu.RUnlock()
		if statErr != nil {
			return emptyCanonicalPantryStore(), statErr
		}
		if readErr != nil {
			return emptyCanonicalPantryStore(), readErr
		}
		now = time.Now()
		st, deltaLines := parseCanonicalPantryBytesWithStats(raw, now)
		endsWithNL := len(raw) == 0 || raw[len(raw)-1] == '\n'
		canonicalPantryCache.putIfUnchanged(key, gen, readFi, now, st, deltaLines, endsWithNL)
		return st, nil
	}
}

// loadCanonicalPantryStore returns a defensive clone of the cached canonical
// `pantry.jsonl` snapshot so mutating callers can safely edit slices/maps in place.
func loadCanonicalPantryStore(vaultRoot string) (canonicalPantryStore, error) {
	st, err := loadCanonicalPantryStoreReadOnly(vaultRoot)
	if err != nil {
		return emptyCanonicalPantryStore(), err
	}
	return cloneCanonicalPantryStore(st), nil
}

// saveCanonicalPantryStoreLocked atomically writes the full canonical pantry.jsonl
// and refreshes canonicalPantryCache. Caller MUST hold canonicalPantryCache.saveMu.
func saveCanonicalPantryStoreLocked(path, key string, st canonicalPantryStore) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	writeLine := func(v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
		return nil
	}
	if err := writeLine(canonicalSchemaRec{Type: "schema", Version: 1}); err != nil {
		return err
	}
	for _, bx := range st.Boxes {
		if err := writeLine(canonicalBoxRec{
			Type:     "box",
			ID:       bx.ID,
			Name:     bx.Name,
			Kind:     bx.Kind,
			ZoneKey:  bx.ZoneKey,
			Canister: bx.Canister,
			Rack:     bx.Rack,
			ShelfPos: bx.ShelfPos,
			Rows:     bx.Rows,
			Cols:     bx.Cols,
			Notes:    bx.Notes,
		}); err != nil {
			return err
		}
	}
	seenMeta := map[string]bool{}
	for _, it := range st.Items {
		var metaPtr *tools.PantryItemMeta
		if m, ok := st.Meta[it.ID]; ok && !isEmptyCanonicalPantryMeta(m) {
			mc := m
			metaPtr = &mc
			seenMeta[it.ID] = true
		}
		if err := writeLine(canonicalReagentRec{
			Type:                "reagent",
			ID:                  it.ID,
			LabelCode:           it.LabelCode,
			ProjectID:           it.ProjectID,
			Name:                it.Name,
			Location:            it.Location,
			PurchasedOn:         it.PurchasedOn,
			OpenedOn:            it.OpenedOn,
			ShelfLifeDays:       it.ShelfLifeDays,
			OpenedShelfLifeDays: it.OpenedShelfLifeDays,
			Exhausted:           it.Exhausted,
			Revision:            it.Revision,
			CreatedAt:           it.CreatedAt,
			UpdatedAt:           it.UpdatedAt,
			Meta:                metaPtr,
		}); err != nil {
			return err
		}
	}
	for id, m := range st.Meta {
		if seenMeta[id] || isEmptyCanonicalPantryMeta(m) {
			continue
		}
		if err := writeLine(canonicalMetaRec{Type: "meta", ID: id, Meta: m}); err != nil {
			return err
		}
	}
	for _, cg := range st.Vivarium {
		if err := writeLine(canonicalVivariumRec{Type: "vivarium", VivariumCage: cg}); err != nil {
			return err
		}
	}

	now := time.Now()
	cachedSnap := normalizeCanonicalPantryStore(st, now)

	canonicalPantryCache.fileMu.Lock()
	replaceErr := atomicReplaceFile(path, buf.Bytes(), 0o644)
	var fi os.FileInfo
	var statErr error
	if replaceErr == nil {
		fi, statErr = os.Stat(path)
	}
	canonicalPantryCache.fileMu.Unlock()
	if replaceErr != nil {
		canonicalPantryCache.invalidate(key)
		return replaceErr
	}
	canonicalPantryCache.putAfterSave(key, fi, statErr, now, cachedSnap)
	return nil
}

// atomicReplaceFile writes data to a unique sibling temp file and atomically
// renames it over path. On Windows, concurrent readers (os.ReadFile) or AV
// scanners can transiently hold a handle on path and return Access Denied from
// MoveFileExW; bounded backoff retries resolve that cleanly without data loss.
func atomicReplaceFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".asterlab-atomic-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Chmod(perm); err != nil {
		// Best-effort on Windows where chmod bits differ.
		_ = err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 8; attempt++ {
		if err := os.Rename(tmp, path); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(time.Duration(5*(attempt+1)) * time.Millisecond)
	}
	_ = os.Remove(tmp)
	return lastErr
}

func saveCanonicalPantryStore(vaultRoot string, st canonicalPantryStore) error {
	path := canonicalPantryPath(vaultRoot)
	key := canonicalPantryCacheKey(path)
	canonicalPantryCache.saveMu.Lock()
	defer canonicalPantryCache.saveMu.Unlock()
	return saveCanonicalPantryStoreLocked(path, key, st)
}

// canonicalPantryDelta describes a targeted set of record upserts (boxes,
// reagents, meta, vivarium cages) to persist in O(1) via append-only JSONL.
type canonicalPantryDelta struct {
	UpsertBoxes []tools.PantryBox
	UpsertItems []runs.PantryItem
	UpsertMeta  map[string]tools.PantryItemMeta // empty meta deletes key
	UpsertCages []tools.VivariumCage
}

// appendCanonicalPantryDelta appends only the mutated records to
// `<vaultRoot>/.asterlab/pantry.jsonl` in O(1) time, updates
// canonicalPantryCache coherently using copy-on-write on touched collections
// only, and compacts atomically only when deltaLines > max(64, totalRecords).
func appendCanonicalPantryDelta(vaultRoot string, delta canonicalPantryDelta) error {
	if len(delta.UpsertBoxes) == 0 && len(delta.UpsertItems) == 0 && len(delta.UpsertMeta) == 0 && len(delta.UpsertCages) == 0 {
		return nil
	}
	path := canonicalPantryPath(vaultRoot)
	key := canonicalPantryCacheKey(path)

	canonicalPantryCache.saveMu.Lock()
	defer canonicalPantryCache.saveMu.Unlock()

	now := time.Now()
	fi, statErr := os.Stat(path)
	if statErr != nil {
		if !os.IsNotExist(statErr) {
			return statErr
		}
		// File does not exist yet: materialize initial canonical store with schema header.
		st := emptyCanonicalPantryStore()
		for _, bx := range delta.UpsertBoxes {
			st.Boxes = append(st.Boxes, bx)
		}
		for _, it := range delta.UpsertItems {
			st.Items = append(st.Items, derivePantryItemStatus(clonePantryItem(it), now))
		}
		for id, m := range delta.UpsertMeta {
			if !isEmptyCanonicalPantryMeta(m) {
				st.Meta[id] = clonePantryItemMeta(m)
			}
		}
		for _, cg := range delta.UpsertCages {
			st.Vivarium = append(st.Vivarium, cloneVivariumCage(cg))
		}
		return saveCanonicalPantryStoreLocked(path, key, st)
	}

	ent, _, ok := canonicalPantryCache.getEntry(key, fi, now)
	if !ok {
		canonicalPantryCache.fileMu.RLock()
		raw, rErr := os.ReadFile(path)
		canonicalPantryCache.fileMu.RUnlock()
		if rErr != nil {
			return rErr
		}
		parsed, dLines := parseCanonicalPantryBytesWithStats(raw, now)
		itemsByID, boxesByID, vivByID := buildCanonicalIndices(parsed)
		y, m, d := now.Date()
		ent = pantrySnapshotEntry{
			modTimeUnixNano: fi.ModTime().UnixNano(),
			size:            fi.Size(),
			derivedYear:     y,
			derivedMonth:    m,
			derivedDay:      d,
			deltaLines:      dLines,
			endsWithNL:      len(raw) == 0 || raw[len(raw)-1] == '\n',
			store:           parsed,
			itemsByID:       itemsByID,
			boxesByID:       boxesByID,
			vivByID:         vivByID,
		}
	}

	var buf bytes.Buffer
	if !ent.endsWithNL && ent.size > 0 {
		buf.WriteByte('\n')
	}
	linesAppended := 0
	writeLine := func(v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
		linesAppended++
		return nil
	}

	for _, bx := range delta.UpsertBoxes {
		if err := writeLine(canonicalBoxRec{
			Type:     "box",
			ID:       bx.ID,
			Name:     bx.Name,
			Kind:     bx.Kind,
			ZoneKey:  bx.ZoneKey,
			Canister: bx.Canister,
			Rack:     bx.Rack,
			ShelfPos: bx.ShelfPos,
			Rows:     bx.Rows,
			Cols:     bx.Cols,
			Notes:    bx.Notes,
		}); err != nil {
			return err
		}
	}

	emittedMeta := make(map[string]bool, len(delta.UpsertItems))
	for _, it := range delta.UpsertItems {
		var metaPtr *tools.PantryItemMeta
		if m, hasNew := delta.UpsertMeta[it.ID]; hasNew {
			if !isEmptyCanonicalPantryMeta(m) {
				mc := m
				metaPtr = &mc
				emittedMeta[it.ID] = true
			}
		} else if curM, hasCur := ent.metaForID(it.ID); hasCur && !isEmptyCanonicalPantryMeta(curM) {
			mc := curM
			metaPtr = &mc
		}
		if err := writeLine(canonicalReagentRec{
			Type:                "reagent",
			ID:                  it.ID,
			LabelCode:           it.LabelCode,
			ProjectID:           it.ProjectID,
			Name:                it.Name,
			Location:            it.Location,
			PurchasedOn:         it.PurchasedOn,
			OpenedOn:            it.OpenedOn,
			ShelfLifeDays:       it.ShelfLifeDays,
			OpenedShelfLifeDays: it.OpenedShelfLifeDays,
			Exhausted:           it.Exhausted,
			Revision:            it.Revision,
			CreatedAt:           it.CreatedAt,
			UpdatedAt:           it.UpdatedAt,
			Meta:                metaPtr,
		}); err != nil {
			return err
		}
	}

	if len(delta.UpsertMeta) > 0 {
		metaIDs := make([]string, 0, len(delta.UpsertMeta))
		for id := range delta.UpsertMeta {
			if !emittedMeta[id] {
				metaIDs = append(metaIDs, id)
			}
		}
		sort.Strings(metaIDs)
		for _, id := range metaIDs {
			if err := writeLine(canonicalMetaRec{
				Type: "meta",
				ID:   id,
				Meta: delta.UpsertMeta[id],
			}); err != nil {
				return err
			}
		}
	}

	for _, cg := range delta.UpsertCages {
		if err := writeLine(canonicalVivariumRec{Type: "vivarium", VivariumCage: cg}); err != nil {
			return err
		}
	}

	if linesAppended == 0 {
		return nil
	}

	canonicalPantryCache.fileMu.Lock()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		canonicalPantryCache.fileMu.Unlock()
		return err
	}
	_, wErr := f.Write(buf.Bytes())
	var postFi os.FileInfo
	var postStatErr error
	if wErr == nil {
		postFi, postStatErr = f.Stat()
	}
	cErr := f.Close()
	canonicalPantryCache.fileMu.Unlock()
	if wErr != nil {
		canonicalPantryCache.invalidate(key)
		return wErr
	}
	if cErr != nil {
		canonicalPantryCache.invalidate(key)
		return cErr
	}

	// Copy-on-write ONLY the collections touched by this delta so concurrent
	// readers holding prior immutable snapshots never race while untouched
	// collections stay zero-copy.
	nextEnt := ent
	nextEnt.deltaLines = ent.deltaLines + linesAppended
	nextEnt.endsWithNL = true
	y, m, d := now.Date()
	nextEnt.derivedYear = y
	nextEnt.derivedMonth = m
	nextEnt.derivedDay = d

	if len(delta.UpsertBoxes) > 0 {
		nextBoxes := append([]tools.PantryBox(nil), ent.store.Boxes...)
		nextIdx := make(map[string]int, len(ent.boxesByID)+len(delta.UpsertBoxes))
		for k, v := range ent.boxesByID {
			nextIdx[k] = v
		}
		for _, bx := range delta.UpsertBoxes {
			if idx, exists := nextIdx[bx.ID]; exists {
				nextBoxes[idx] = bx
			} else {
				nextIdx[bx.ID] = len(nextBoxes)
				nextBoxes = append(nextBoxes, bx)
			}
		}
		nextEnt.store.Boxes = nextBoxes
		nextEnt.boxesByID = nextIdx
	}

	if len(delta.UpsertItems) > 0 {
		nextItems := append([]runs.PantryItem(nil), ent.store.Items...)
		nextIdx := make(map[string]int, len(ent.itemsByID)+len(delta.UpsertItems))
		for k, v := range ent.itemsByID {
			nextIdx[k] = v
		}
		for _, it := range delta.UpsertItems {
			derived := derivePantryItemStatus(clonePantryItem(it), now)
			if idx, exists := nextIdx[derived.ID]; exists {
				nextItems[idx] = derived
			} else {
				nextIdx[derived.ID] = len(nextItems)
				nextItems = append(nextItems, derived)
			}
		}
		nextEnt.store.Items = nextItems
		nextEnt.itemsByID = nextIdx
	}

	if len(delta.UpsertMeta) > 0 {
		// O(1) pointer-overlay update: avoids copying all 2,000+ PantryItemMeta structs
		// (which are >128B and heap-allocated per map entry in Go's map runtime).
		nextDelta := make(map[string]*tools.PantryItemMeta, len(ent.metaDelta)+len(delta.UpsertMeta))
		for k, v := range ent.metaDelta {
			nextDelta[k] = v
		}
		for id, meta := range delta.UpsertMeta {
			if isEmptyCanonicalPantryMeta(meta) {
				nextDelta[id] = nil
			} else {
				mc := clonePantryItemMeta(meta)
				nextDelta[id] = &mc
			}
		}
		nextEnt.metaDelta = nextDelta
	}

	if len(delta.UpsertCages) > 0 {
		nextViv := append([]tools.VivariumCage(nil), ent.store.Vivarium...)
		nextIdx := make(map[string]int, len(ent.vivByID)+len(delta.UpsertCages))
		for k, v := range ent.vivByID {
			nextIdx[k] = v
		}
		for _, cg := range delta.UpsertCages {
			cloned := cloneVivariumCage(cg)
			if idx, exists := nextIdx[cloned.ID]; exists {
				nextViv[idx] = cloned
			} else {
				nextIdx[cloned.ID] = len(nextViv)
				nextViv = append(nextViv, cloned)
			}
		}
		nextEnt.store.Vivarium = nextViv
		nextEnt.vivByID = nextIdx
	}

	totalRecords := len(nextEnt.store.Items) + len(nextEnt.store.Boxes) + len(nextEnt.store.Vivarium)
	compactLimit := max(64, totalRecords)
	if nextEnt.deltaLines > compactLimit {
		return saveCanonicalPantryStoreLocked(path, key, nextEnt.materializeMeta())
	}

	canonicalPantryCache.putEntryAfterDelta(key, postFi, postStatErr, nextEnt)
	return nil
}

// lookupCanonicalPantryItemAndMeta performs an O(1) warm-cache lookup of a
// single pantry item and its current metadata (including unmaterialized
// metaDelta entries) without copying or materializing the full Meta map.
func lookupCanonicalPantryItemAndMeta(vaultRoot, idOrCode string) (runs.PantryItem, tools.PantryItemMeta, bool, error) {
	path := canonicalPantryPath(vaultRoot)
	key := canonicalPantryCacheKey(path)
	fi, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return runs.PantryItem{}, tools.PantryItemMeta{}, false, nil
		}
		return runs.PantryItem{}, tools.PantryItemMeta{}, false, err
	}
	now := time.Now()
	ent, _, ok := canonicalPantryCache.getEntry(key, fi, now)
	if !ok {
		if _, err := loadCanonicalPantryStoreReadOnly(vaultRoot); err != nil {
			return runs.PantryItem{}, tools.PantryItemMeta{}, false, err
		}
		ent, _, ok = canonicalPantryCache.getEntry(key, fi, now)
		if !ok {
			st, err := loadCanonicalPantryStoreReadOnly(vaultRoot)
			if err != nil {
				return runs.PantryItem{}, tools.PantryItemMeta{}, false, err
			}
			_, cur, found := findPantryItemIdx(st.Items, idOrCode)
			if !found {
				return runs.PantryItem{}, tools.PantryItemMeta{}, false, nil
			}
			return cur, st.Meta[cur.ID], true, nil
		}
	}
	want := strings.TrimSpace(idOrCode)
	if idx, found := ent.itemsByID[want]; found && idx >= 0 && idx < len(ent.store.Items) {
		cur := ent.store.Items[idx]
		m, _ := ent.metaForID(cur.ID)
		return cur, m, true, nil
	}
	_, cur, found := findPantryItemIdx(ent.store.Items, want)
	if !found {
		return runs.PantryItem{}, tools.PantryItemMeta{}, false, nil
	}
	m, _ := ent.metaForID(cur.ID)
	return cur, m, true, nil
}

func derivePantryItemStatus(it runs.PantryItem, now time.Time) runs.PantryItem {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	var anchor string
	var shelf uint32
	if strings.TrimSpace(it.OpenedOn) != "" && it.OpenedShelfLifeDays != nil && *it.OpenedShelfLifeDays > 0 {
		anchor = strings.TrimSpace(it.OpenedOn)
		shelf = *it.OpenedShelfLifeDays
		it.ExpiryBasis = "opened_shelf_life"
	} else if it.ShelfLifeDays != nil && *it.ShelfLifeDays > 0 {
		anchor = strings.TrimSpace(it.PurchasedOn)
		if anchor == "" {
			anchor = strings.TrimSpace(it.OpenedOn)
		}
		shelf = *it.ShelfLifeDays
		if anchor != "" {
			it.ExpiryBasis = "shelf_life"
		}
	}
	if anchor != "" && shelf > 0 {
		if base, err := time.Parse("2006-01-02", anchor); err == nil {
			exp := base.AddDate(0, 0, int(shelf))
			it.ExpiresOn = exp.Format("2006-01-02")
			rem := int64(exp.Sub(today).Hours() / 24)
			it.DaysRemaining = &rem
		}
	}
	switch {
	case it.Exhausted:
		it.Status = "exhausted"
	case it.DaysRemaining != nil && *it.DaysRemaining < 0:
		it.Status = "expired"
	case it.DaysRemaining != nil && *it.DaysRemaining <= 30:
		it.Status = "near_expiry"
	case strings.TrimSpace(it.OpenedOn) != "":
		it.Status = "opened"
	default:
		it.Status = "unopened"
	}
	return it
}

func nextCanonicalLabelCode(items []runs.PantryItem) string {
	maxSeq := len(items)
	for _, it := range items {
		code := strings.ToUpper(strings.TrimSpace(it.LabelCode))
		if strings.HasPrefix(code, "PN-") {
			if n, err := strconv.Atoi(strings.TrimPrefix(code, "PN-")); err == nil && n > maxSeq {
				maxSeq = n
			}
		}
	}
	return fmt.Sprintf("PN-%03d", maxSeq+1)
}

// --- Shared parameter extraction & pagination helpers ---

func intField(m map[string]any, keys ...string) (int, bool) {
	if f, ok := floatField(m, keys...); ok {
		return int(f), true
	}
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
					return n, true
				}
			}
		}
	}
	return 0, false
}

func stringSliceField(m map[string]any, keys ...string) []string {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch arr := v.(type) {
		case []string:
			out := make([]string, 0, len(arr))
			for _, s := range arr {
				if t := strings.TrimSpace(s); t != "" {
					out = append(out, t)
				}
			}
			return out
		case []any:
			out := make([]string, 0, len(arr))
			for _, item := range arr {
				if t := strings.TrimSpace(fmt.Sprint(item)); t != "" {
					out = append(out, t)
				}
			}
			return out
		case string:
			parts := strings.Split(arr, ",")
			out := make([]string, 0, len(parts))
			for _, p := range parts {
				if t := strings.TrimSpace(p); t != "" {
					out = append(out, t)
				}
			}
			return out
		}
	}
	return nil
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func paginateSlice[T any](items []T, offset, limit int) []T {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(items) {
		return []T{}
	}
	end := len(items)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return items[offset:end]
}

func groupCounts[T any](items []T, keyFn func(T) string) map[string]int {
	out := map[string]int{}
	for _, it := range items {
		k := strings.TrimSpace(keyFn(it))
		if k == "" {
			k = "(none)"
		}
		out[k]++
	}
	return out
}

func sortBySpecs[T any](items []T, specs []host.SortSpec, cmpField func(a, b T, field string) int) {
	if len(specs) == 0 || len(items) < 2 {
		return
	}
	sort.SliceStable(items, func(i, j int) bool {
		for _, sp := range specs {
			c := cmpField(items[i], items[j], strings.ToLower(strings.TrimSpace(sp.Field)))
			if c != 0 {
				if sp.Desc {
					return c > 0
				}
				return c < 0
			}
		}
		return false
	})
}

func looksFiniteFloat(s string) bool {
	if len(s) == 0 {
		return false
	}
	hasDigit := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			hasDigit = true
		case c == '+' || c == '-' || c == '.' || c == 'e' || c == 'E':
		default:
			return false
		}
	}
	return hasDigit
}

func matchStringAtomEqFast(vTrim, target string) bool {
	tTrim := strings.TrimSpace(target)
	if strings.EqualFold(vTrim, tTrim) {
		return true
	}
	if !looksFiniteFloat(vTrim) || !looksFiniteFloat(tTrim) {
		return false
	}
	a, err1 := strconv.ParseFloat(vTrim, 64)
	if err1 != nil || math.IsNaN(a) || math.IsInf(a, 0) {
		return false
	}
	b, err2 := strconv.ParseFloat(tTrim, 64)
	if err2 != nil || math.IsNaN(b) || math.IsInf(b, 0) {
		return false
	}
	return math.Abs(a-b) < 1e-9
}

func matchStringTermsFast(vTrim string, terms []host.FilterTerm) (matched bool, ok bool) {
	if len(terms) == 0 {
		return true, true
	}
	hasPositive := false
	matchedPositive := false
	for _, t := range terms {
		if t.Negated || t.Op == host.FilterOpNotEq {
			if matchStringAtomEqFast(vTrim, t.Value) {
				return false, true
			}
			continue
		}
		if t.Op != host.FilterOpEq {
			return false, false
		}
		hasPositive = true
		if !matchedPositive && matchStringAtomEqFast(vTrim, t.Value) {
			matchedPositive = true
		}
	}
	if hasPositive {
		return matchedPositive, true
	}
	return true, true
}

// matchStringFilterFast matches host.MatchStringFilter semantics while avoiding
// strconv.ParseFloat error allocations when comparing non-numeric strings.
func matchStringFilterFast(val string, expr host.FilterExpr) bool {
	if expr.IsEmpty() {
		return true
	}
	vTrim := strings.TrimSpace(val)
	if len(expr.Groups) > 0 {
		for _, grp := range expr.Groups {
			m, ok := matchStringTermsFast(vTrim, grp.Terms)
			if !ok {
				return host.MatchStringFilter(val, expr)
			}
			if !m {
				return false
			}
		}
		return true
	}
	m, ok := matchStringTermsFast(vTrim, expr.Terms)
	if !ok {
		return host.MatchStringFilter(val, expr)
	}
	return m
}
