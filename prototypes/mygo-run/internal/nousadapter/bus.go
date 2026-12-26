package nousadapter

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/labio"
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
// `.asterlab/config.json`, and real `.asterml` vault files).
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

	// KRT
	ExtractKRT(scope, relPath, folderRel string) (labio.KRTResult, error)
	SyncKRTToPantry(rows []labio.KRTRow) (int, error)
	ExportKRT(scope, relPath, folderRel, format string, syncToPantry bool) (filename string, data []byte, savedPath string, rowCount int, syncedCount int, err error)

	// Config
	ReadConfig() (map[string]any, error)
	UpdateConfig(patch map[string]any) (map[string]any, error)
}

// CalendarExperimentEntry is a lightweight bridge projection of a scheduled
// `.asterml` experiment or derived multi-day step.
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
// all 67 canonical actions) onto a fresh WorkspaceBus bound to adapter a.
func BuildDefaultWorkspaceBus(a *adapter) *WorkspaceBus {
	bus := NewWorkspaceBus()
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

func loadCanonicalPantryStore(vaultRoot string) (canonicalPantryStore, error) {
	st := canonicalPantryStore{
		Items:    []runs.PantryItem{},
		Meta:     map[string]tools.PantryItemMeta{},
		Boxes:    []tools.PantryBox{},
		Vivarium: []tools.VivariumCage{},
	}
	raw, err := os.ReadFile(canonicalPantryPath(vaultRoot))
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return st, err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	itemsByID := map[string]runs.PantryItem{}
	boxesByID := map[string]tools.PantryBox{}
	vivByID := map[string]tools.VivariumCage{}
	var itemOrder, boxOrder, vivOrder []string

	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		var probe struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(line, &probe) != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(probe.Type)) {
		case "schema":
			continue
		case "box":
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
			var vr canonicalVivariumRec
			if json.Unmarshal(line, &vr) != nil || strings.TrimSpace(vr.ID) == "" {
				continue
			}
			if _, ok := vivByID[vr.ID]; !ok {
				vivOrder = append(vivOrder, vr.ID)
			}
			vivByID[vr.ID] = vr.VivariumCage
		case "meta":
			var mr struct {
				ID   string               `json:"id"`
				Meta tools.PantryItemMeta `json:"meta"`
			}
			if json.Unmarshal(line, &mr) == nil && strings.TrimSpace(mr.ID) != "" {
				st.Meta[mr.ID] = mr.Meta
			}
		case "reagent", "item", "":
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
			itemsByID[rr.ID] = derivePantryItemStatus(it, time.Now())
			if rr.Meta != nil {
				st.Meta[rr.ID] = *rr.Meta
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
	return st, nil
}

func saveCanonicalPantryStore(vaultRoot string, st canonicalPantryStore) error {
	path := canonicalPantryPath(vaultRoot)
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
		if m, ok := st.Meta[it.ID]; ok {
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
		if seenMeta[id] {
			continue
		}
		if err := writeLine(struct {
			Type string               `json:"type"`
			ID   string               `json:"id"`
			Meta tools.PantryItemMeta `json:"meta"`
		}{Type: "meta", ID: id, Meta: m}); err != nil {
			return err
		}
	}
	for _, cg := range st.Vivarium {
		if err := writeLine(canonicalVivariumRec{Type: "vivarium", VivariumCage: cg}); err != nil {
			return err
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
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
