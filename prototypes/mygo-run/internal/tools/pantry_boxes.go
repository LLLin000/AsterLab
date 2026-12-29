package tools

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"asterlab-mygo-prototype/internal/search"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/modules/runs"
)

// PantryBoxKind distinguishes standard laboratory freezer boxes, EP tube boxes,
// conical tube racks, and 96-well PCR racks that hold positioned reagents.
type PantryBoxKind string

const (
	BoxCryo9x9   PantryBoxKind = "cryobox_9x9"
	BoxCryo10x10 PantryBoxKind = "cryobox_10x10"
	BoxEP50      PantryBoxKind = "tube_box_ep"
	BoxFalcon15  PantryBoxKind = "tube_rack_15ml"
	BoxFalcon50  PantryBoxKind = "tube_rack_50ml"
	BoxPCR96     PantryBoxKind = "pcr_box_96"
)

// PantryBoxSpec describes the geometry, sticker silhouette, and tube defaults of one box preset.
type PantryBoxSpec struct {
	Kind              PantryBoxKind
	Title             string
	ShortTitle        string
	TubeHint          string
	DefaultRows       int
	DefaultCols       int
	DefaultZone       string
	StickerID         labsticker.VesselID
	DefaultTubeVessel labsticker.VesselID
	CellShape         string // "square" | "round" | "pcr"
}

// PantryBox represents a physical freezer box or centrifuge tube rack placed on a pantry tier.
type PantryBox struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Kind     PantryBoxKind `json:"kind"`
	ZoneKey  string        `json:"zoneKey"`            // "-196" | "-80" | "-20" | "4C" | "ambient"
	Canister string        `json:"canister,omitempty"` // LN2 tank/canister label, e.g. "罐#1"
	Rack     string        `json:"rack,omitempty"`     // LN2 rack/goblet coordinate, e.g. "T2-R3"
	ShelfPos string        `json:"shelfPos,omitempty"` // e.g. "二层左"
	Rows     int           `json:"rows"`
	Cols     int           `json:"cols"`
	Notes    string        `json:"notes,omitempty"`
}

var pantryBoxSpecs = []PantryBoxSpec{
	{
		Kind:              BoxCryo9x9,
		Title:             "标准冻存管盒",
		ShortTitle:        "冻存管盒",
		TubeHint:          "适配 1.5 / 2.0 mL 冻存管",
		DefaultRows:       9,
		DefaultCols:       9,
		DefaultZone:       "-80",
		StickerID:         labsticker.VesselBoxCryo9x9,
		DefaultTubeVessel: labsticker.VesselCryovial2,
		CellShape:         "square",
	},
	{
		Kind:              BoxCryo10x10,
		Title:             "小管径冻存盒",
		ShortTitle:        "小管径冻存盒",
		TubeHint:          "适配 0.5 / 1.5 mL 冻存管",
		DefaultRows:       10,
		DefaultCols:       10,
		DefaultZone:       "-80",
		StickerID:         labsticker.VesselBoxCryo9x9,
		DefaultTubeVessel: labsticker.VesselCryovial2,
		CellShape:         "square",
	},
	{
		Kind:              BoxEP50,
		Title:             "EP 离心管盒",
		ShortTitle:        "EP 离心管盒",
		TubeHint:          "适配 1.5 / 2.0 mL EP 管 · 酶管",
		DefaultRows:       5,
		DefaultCols:       10,
		DefaultZone:       "-20",
		StickerID:         labsticker.VesselBoxEP50,
		DefaultTubeVessel: labsticker.VesselEP15,
		CellShape:         "square",
	},
	{
		Kind:              BoxFalcon15,
		Title:             "15 mL 离心管架",
		ShortTitle:        "15 mL 离心管架",
		TubeHint:          "适配 15 mL 锥底离心管",
		DefaultRows:       5,
		DefaultCols:       5,
		DefaultZone:       "4C",
		StickerID:         labsticker.VesselBoxFalcon15,
		DefaultTubeVessel: labsticker.VesselFalcon15,
		CellShape:         "round",
	},
	{
		Kind:              BoxFalcon50,
		Title:             "50 mL 离心管架",
		ShortTitle:        "50 mL 离心管架",
		TubeHint:          "适配 50 mL 大锥底离心管",
		DefaultRows:       4,
		DefaultCols:       4,
		DefaultZone:       "4C",
		StickerID:         labsticker.VesselBoxFalcon50,
		DefaultTubeVessel: labsticker.VesselFalcon50,
		CellShape:         "round",
	},
	{
		Kind:              BoxPCR96,
		Title:             "96 孔 PCR 盒",
		ShortTitle:        "96 孔 PCR 盒",
		TubeHint:          "适配 0.2 mL 单管 / 八联排（固定 8×12）",
		DefaultRows:       8,
		DefaultCols:       12,
		DefaultZone:       "-20",
		StickerID:         labsticker.VesselBoxPCR96,
		DefaultTubeVessel: labsticker.VesselPCRStrip,
		CellShape:         "pcr",
	},
}

// AllPantryBoxSpecs returns the 6 curated storage box and tube rack templates.
func AllPantryBoxSpecs() []PantryBoxSpec {
	out := make([]PantryBoxSpec, len(pantryBoxSpecs))
	copy(out, pantryBoxSpecs)
	return out
}

// LookupPantryBoxSpec returns metadata and default grid size for kind.
func LookupPantryBoxSpec(kind PantryBoxKind) PantryBoxSpec {
	for _, s := range pantryBoxSpecs {
		if s.Kind == kind {
			return s
		}
	}
	return pantryBoxSpecs[0]
}

// FormatBoxSlot converts 0-based (row, col) coordinates into standard plate notation (A1..L12).
func FormatBoxSlot(row, col int) string {
	if row < 0 || row >= 26 || col < 0 {
		return ""
	}
	return fmt.Sprintf("%c%d", 'A'+row, col+1)
}

// NormalizeBoxSlot normalizes inputs like " c02 " -> "C2".
func NormalizeBoxSlot(slot string) string {
	s := strings.ToUpper(strings.TrimSpace(slot))
	if len(s) < 2 {
		return s
	}
	rowChar := s[0]
	if rowChar < 'A' || rowChar > 'Z' {
		return s
	}
	n, err := strconv.Atoi(s[1:])
	if err != nil || n <= 0 {
		return s
	}
	return fmt.Sprintf("%c%d", rowChar, n)
}

// ParseBoxSlot parses "C2" within [0, rows) x [0, cols) to 0-based indices.
func ParseBoxSlot(slot string, rows, cols int) (row, col int, ok bool) {
	s := strings.ToUpper(strings.TrimSpace(slot))
	if len(s) < 2 {
		return 0, 0, false
	}
	r := int(s[0] - 'A')
	c, err := strconv.Atoi(s[1:])
	c--
	if err != nil || r < 0 || c < 0 {
		return 0, 0, false
	}
	if rows > 0 && r >= rows {
		return 0, 0, false
	}
	if cols > 0 && c >= cols {
		return 0, 0, false
	}
	return r, c, true
}

// ItemBoxSlots returns all deduplicated, coordinate-sorted slots occupied by a reagent.
func ItemBoxSlots(meta PantryItemMeta) []string {
	seen := map[string]bool{}
	var slots []string
	add := func(raw string) {
		norm := NormalizeBoxSlot(raw)
		if norm == "" || seen[norm] {
			return
		}
		seen[norm] = true
		slots = append(slots, norm)
	}
	for _, s := range meta.BoxSlots {
		add(s)
	}
	if meta.BoxSlot != "" {
		add(meta.BoxSlot)
	}
	sort.Slice(slots, func(i, j int) bool {
		ri, ci, oki := ParseBoxSlot(slots[i], 26, 99)
		rj, cj, okj := ParseBoxSlot(slots[j], 26, 99)
		if oki && okj {
			if ri != rj {
				return ri < rj
			}
			return ci < cj
		}
		return slots[i] < slots[j]
	})
	return slots
}

// FormatSlotList renders contiguous single-row sequences like "B1–B8" cleanly.
func FormatSlotList(slots []string) string {
	if len(slots) == 0 {
		return ""
	}
	if len(slots) == 1 {
		return slots[0]
	}
	if len(slots) >= 3 {
		r0, c0, ok0 := ParseBoxSlot(slots[0], 26, 99)
		contiguous := ok0
		for i := 1; i < len(slots) && contiguous; i++ {
			ri, ci, oki := ParseBoxSlot(slots[i], 26, 99)
			if !oki || ri != r0 || ci != c0+i {
				contiguous = false
			}
		}
		if contiguous {
			return slots[0] + "–" + slots[len(slots)-1]
		}
	}
	return strings.Join(slots, ", ")
}

// ZoneDisplayPrefix returns a concise human-readable zone prefix for generated locations.
func ZoneDisplayPrefix(zoneKey string) string {
	switch zoneKey {
	case "-196":
		return "-196°C 液氮"
	case "-80":
		return "-80°C 超低温"
	case "-20":
		return "-20°C 冰箱"
	case "4C":
		return "4°C 冷藏"
	case "ambient":
		return "常温避光柜"
	default:
		return "-20°C 冰箱"
	}
}

// FormatLN2Coord formats structured liquid nitrogen coordinates such as
// "LN2 · 罐#1 · T2-R3-B1~B6" to visually isolate LN2 cell stocks from -80°C freezers.
func FormatLN2Coord(canister, rack, boxName, slot string) string {
	can := strings.TrimSpace(canister)
	rk := strings.TrimSpace(rack)
	bn := strings.TrimSpace(boxName)
	sl := strings.TrimSpace(slot)
	// Replace en-dash with tilde for compact LN2 slot range readability.
	compactSlot := strings.ReplaceAll(sl, "–", "~")
	parts := []string{"LN2"}
	if can != "" {
		parts = append(parts, can)
	}
	switch {
	case rk != "" && compactSlot != "":
		parts = append(parts, rk+"-"+compactSlot)
	case rk != "":
		parts = append(parts, rk)
	case bn != "" && compactSlot != "":
		parts = append(parts, bn+" · "+compactSlot)
	case bn != "":
		parts = append(parts, bn)
	case compactSlot != "":
		parts = append(parts, compactSlot)
	}
	return strings.Join(parts, " · ")
}

// FormatBoxLocation formats a canonical display location string when a reagent lives in a box.
func FormatBoxLocation(zoneKey, boxName, slot string) string {
	if zoneKey == "-196" {
		return FormatLN2Coord("", "", boxName, slot)
	}
	parts := make([]string, 0, 3)
	if p := ZoneDisplayPrefix(zoneKey); p != "" {
		parts = append(parts, p)
	}
	if b := strings.TrimSpace(boxName); b != "" {
		parts = append(parts, b)
	}
	if s := strings.TrimSpace(slot); s != "" {
		parts = append(parts, s)
	}
	return strings.Join(parts, " · ")
}

func formatBoxItemLocation(box PantryBox, slot string) string {
	if box.ZoneKey == "-196" {
		return FormatLN2Coord(box.Canister, box.Rack, box.Name, slot)
	}
	return FormatBoxLocation(box.ZoneKey, box.Name, slot)
}

// EnsurePantryBoxesLoaded lazily loads box definitions via Callbacks.LoadPantryBoxes.
func (w *Workspace) EnsurePantryBoxesLoaded() {
	if w.pantryBoxesLoaded {
		return
	}
	w.pantryBoxesLoaded = true
	if w.Callbacks.LoadPantryBoxes == nil {
		return
	}
	if list, err := w.Callbacks.LoadPantryBoxes(); err == nil && list != nil {
		w.PantryBoxes = append([]PantryBox(nil), list...)
	}
}

func (w *Workspace) savePantryBoxes() error {
	if w.Callbacks.SavePantryBoxes != nil {
		return w.Callbacks.SavePantryBoxes(w.PantryBoxes)
	}
	return nil
}

// FindPantryBox returns a box by ID if present.
func (w *Workspace) FindPantryBox(id string) (PantryBox, bool) {
	w.EnsurePantryBoxesLoaded()
	for _, b := range w.PantryBoxes {
		if b.ID == id {
			return b, true
		}
	}
	return PantryBox{}, false
}

// FormatPantryDisplayLocation returns box+slot location when boxed, or item.Location otherwise.
func (w *Workspace) FormatPantryDisplayLocation(item runs.PantryItem) string {
	meta := w.MetaForPantryItem(item)
	if meta.BoxID != "" {
		if box, ok := w.FindPantryBox(meta.BoxID); ok {
			slots := ItemBoxSlots(meta)
			slotDisp := FormatSlotList(slots)
			return formatBoxItemLocation(box, slotDisp)
		}
	}
	return item.Location
}

// BoxSlotMap maps each normalized slot coordinate in box to its stored PantryItem.
func (w *Workspace) BoxSlotMap(box PantryBox) map[string]runs.PantryItem {
	out := map[string]runs.PantryItem{}
	for _, it := range w.Pantry.Items {
		meta := w.MetaForPantryItem(it)
		if meta.BoxID != box.ID {
			continue
		}
		for _, sl := range ItemBoxSlots(meta) {
			if _, _, ok := ParseBoxSlot(sl, box.Rows, box.Cols); ok {
				out[sl] = it
			}
		}
	}
	return out
}

// FirstEmptyBoxSlot finds the first unoccupied slot coordinate in box (row-major).
func (w *Workspace) FirstEmptyBoxSlot(box PantryBox) string {
	slotMap := w.BoxSlotMap(box)
	for r := 0; r < box.Rows; r++ {
		for c := 0; c < box.Cols; c++ {
			coord := FormatBoxSlot(r, c)
			if _, taken := slotMap[coord]; !taken {
				return coord
			}
		}
	}
	return ""
}

// BoxStats summarizes occupancy, expiry warnings inside a box, and matching slots for query.
func (w *Workspace) BoxStats(box PantryBox, query string) (occupiedSlots, uniqueItems, nearOrExpired int, matchingSlots []string) {
	q := strings.ToLower(strings.TrimSpace(query))
	seenItem := map[string]bool{}
	seenMatch := map[string]bool{}
	for _, it := range w.Pantry.Items {
		meta := w.MetaForPantryItem(it)
		if meta.BoxID != box.ID {
			continue
		}
		slots := ItemBoxSlots(meta)
		if len(slots) == 0 {
			continue
		}
		if !seenItem[it.ID] {
			seenItem[it.ID] = true
			uniqueItems++
			if it.Status == "near_expiry" || it.Status == "expired" {
				nearOrExpired++
			}
		}
		for _, sl := range slots {
			if _, _, ok := ParseBoxSlot(sl, box.Rows, box.Cols); ok {
				occupiedSlots++
			}
			if q != "" && !seenMatch[sl] {
				hay := strings.Join([]string{
					it.Name,
					it.Location,
					pantryItemStatus(it),
					meta.CatalogNo,
					meta.LotNo,
					meta.VolumeNote,
					meta.Notes,
					box.Name,
					box.ShelfPos,
					sl,
				}, " ")
				if pantryMatchesAllTerms(hay, query) {
					seenMatch[sl] = true
					matchingSlots = append(matchingSlots, sl)
				}
			}
		}
	}
	sort.Strings(matchingSlots)
	return occupiedSlots, uniqueItems, nearOrExpired, matchingSlots
}

// OpenPantryBox drills down from the Zone Shelf into a storage box interior view.
func (w *Workspace) OpenPantryBox(boxID, selectSlot string) {
	box, ok := w.FindPantryBox(boxID)
	if !ok {
		return
	}
	w.activeBoxID = boxID
	w.boxMoveItemID = ""
	w.boxMoveFromSlot = ""
	p5 := w.pantryS5()
	if norm := NormalizeBoxSlot(selectSlot); norm != "" {
		if p5.spotlightBoxID != boxID || NormalizeBoxSlot(p5.spotlightSlot) != norm {
			p5.spotlightBoxID = ""
			p5.spotlightSlot = ""
			p5.spotlightLabel = ""
		}
		w.selectedBoxSlot = norm
		w.Invalidate()
		return
	}
	p5.spotlightBoxID = ""
	p5.spotlightSlot = ""
	p5.spotlightLabel = ""
	slotMap := w.BoxSlotMap(box)
	for r := 0; r < box.Rows; r++ {
		for c := 0; c < box.Cols; c++ {
			coord := FormatBoxSlot(r, c)
			if _, occupied := slotMap[coord]; occupied {
				w.selectedBoxSlot = coord
				w.Invalidate()
				return
			}
		}
	}
	w.selectedBoxSlot = "A1"
	w.Invalidate()
}

// ActivateBoxSpotlight opens boxID with 30-Second Tube Spotlight focused on slot.
func (w *Workspace) ActivateBoxSpotlight(boxID, slot, label string) {
	boxID = strings.TrimSpace(boxID)
	normSlot := NormalizeBoxSlot(slot)
	if boxID == "" || normSlot == "" {
		return
	}
	p5 := w.pantryS5()
	p5.spotlightBoxID = boxID
	p5.spotlightSlot = normSlot
	p5.spotlightLabel = strings.TrimSpace(label)
	w.PantryDialogOpen = false
	w.pantryDomainTab = 0
	w.OpenPantryBox(boxID, normSlot)
	w.Invalidate()
}

// ClearBoxSpotlight exits the active Tube Spotlight highlight on the cryo box grid.
func (w *Workspace) ClearBoxSpotlight() {
	p5 := w.pantryS5()
	if p5.spotlightBoxID == "" && p5.spotlightSlot == "" && p5.spotlightLabel == "" {
		return
	}
	p5.spotlightBoxID = ""
	p5.spotlightSlot = ""
	p5.spotlightLabel = ""
	w.Invalidate()
}

// ClosePantryBox returns from a box interior view back up to Level 1 shelves.
func (w *Workspace) ClosePantryBox() {
	w.activeBoxID = ""
	w.selectedBoxSlot = ""
	w.boxMoveItemID = ""
	w.boxMoveFromSlot = ""
	w.ClearBoxSpotlight()
	w.Invalidate()
}

// LocatePantryItem navigates straight to an item's box+slot (if boxed) or opens its detail dialog.
func (w *Workspace) LocatePantryItem(itemID string) {
	w.Active = ToolPantry
	w.pantrySearch = ""
	w.pantryZoneFilter = "all"
	w.EnsurePantryBoxesLoaded()
	w.EnsurePantryMetaLoaded()
	it, ok := findPantryItemByID(w.Pantry.Items, itemID)
	if !ok {
		return
	}
	meta := w.MetaForPantryItem(it)
	if meta.BoxID != "" {
		if _, hasBox := w.FindPantryBox(meta.BoxID); hasBox {
			slots := ItemBoxSlots(meta)
			sel := "A1"
			if len(slots) > 0 {
				sel = slots[0]
			}
			w.ActivateBoxSpotlight(meta.BoxID, sel, it.Name)
			return
		}
	}
	w.ClosePantryBox()
	w.OpenPantryDetail(it)
}

// OpenNewBoxDialog opens the create-box dialog with defaults for the target zone.
func (w *Workspace) OpenNewBoxDialog(presetZone string) {
	w.EnsurePantryBoxesLoaded()
	kind := BoxCryo9x9
	switch presetZone {
	case "-196":
		kind = BoxCryo9x9
	case "-20":
		kind = BoxEP50
	case "4C":
		kind = BoxFalcon15
	case "ambient":
		kind = BoxEP50
	}
	spec := LookupPantryBoxSpec(kind)
	zone := presetZone
	if zone == "" {
		zone = spec.DefaultZone
	}
	w.boxEditingID = ""
	w.boxDraft = PantryBox{
		Kind:    kind,
		ZoneKey: zone,
		Rows:    spec.DefaultRows,
		Cols:    spec.DefaultCols,
	}
	w.boxDraftRowsStr = strconv.Itoa(spec.DefaultRows)
	w.boxDraftColsStr = strconv.Itoa(spec.DefaultCols)
	w.boxDialogErr = ""
	w.boxConfirmDel = false
	w.PantryBoxDialogOpen = true
	w.Invalidate()
}

// OpenEditBoxDialog opens the box configuration dialog for an existing storage box.
func (w *Workspace) OpenEditBoxDialog(box PantryBox) {
	w.EnsurePantryBoxesLoaded()
	w.boxEditingID = box.ID
	w.boxDraft = box
	if w.boxDraft.Rows <= 0 || w.boxDraft.Cols <= 0 {
		sp := LookupPantryBoxSpec(box.Kind)
		w.boxDraft.Rows, w.boxDraft.Cols = sp.DefaultRows, sp.DefaultCols
	}
	w.boxDraftRowsStr = strconv.Itoa(w.boxDraft.Rows)
	w.boxDraftColsStr = strconv.Itoa(w.boxDraft.Cols)
	w.boxDialogErr = ""
	w.boxConfirmDel = false
	w.PantryBoxDialogOpen = true
	w.Invalidate()
}

func (w *Workspace) selectBoxDraftPreset(kind PantryBoxKind) {
	spec := LookupPantryBoxSpec(kind)
	w.boxDraft.Kind = kind
	w.boxDraft.Rows = spec.DefaultRows
	w.boxDraft.Cols = spec.DefaultCols
	w.boxDraftRowsStr = strconv.Itoa(spec.DefaultRows)
	w.boxDraftColsStr = strconv.Itoa(spec.DefaultCols)
	if strings.TrimSpace(w.boxDraft.Name) == "" {
		w.boxDraft.Name = spec.Title
	}
}

// SavePantryBoxDialog validates and creates/updates the storage box.
func (w *Workspace) SavePantryBoxDialog() bool {
	w.EnsurePantryBoxesLoaded()
	name := strings.TrimSpace(w.boxDraft.Name)
	if name == "" {
		spec := LookupPantryBoxSpec(w.boxDraft.Kind)
		name = spec.ShortTitle
	}
	rows, errR := strconv.Atoi(strings.TrimSpace(w.boxDraftRowsStr))
	cols, errC := strconv.Atoi(strings.TrimSpace(w.boxDraftColsStr))
	if errR != nil || rows < 2 || rows > 12 {
		w.boxDialogErr = "行数范围需在 2 ~ 12 之间（如 9 或 8）"
		return false
	}
	if errC != nil || cols < 2 || cols > 12 {
		w.boxDialogErr = "列数范围需在 2 ~ 12 之间（如 9 或 12）"
		return false
	}
	zone := w.boxDraft.ZoneKey
	if zone == "" {
		zone = LookupPantryBoxSpec(w.boxDraft.Kind).DefaultZone
	}
	box := PantryBox{
		ID:       w.boxEditingID,
		Name:     name,
		Kind:     w.boxDraft.Kind,
		ZoneKey:  zone,
		Canister: strings.TrimSpace(w.boxDraft.Canister),
		Rack:     strings.TrimSpace(w.boxDraft.Rack),
		ShelfPos: strings.TrimSpace(w.boxDraft.ShelfPos),
		Rows:     rows,
		Cols:     cols,
		Notes:    strings.TrimSpace(w.boxDraft.Notes),
	}
	prevBoxes := append([]PantryBox(nil), w.PantryBoxes...)
	isEdit := box.ID != ""
	if !isEdit {
		box.ID = fmt.Sprintf("box-%d", time.Now().UnixNano()%1000000)
		w.PantryBoxes = append(w.PantryBoxes, box)
	} else {
		updated := false
		for i := range w.PantryBoxes {
			if w.PantryBoxes[i].ID == box.ID {
				w.PantryBoxes[i] = box
				updated = true
				break
			}
		}
		if !updated {
			w.PantryBoxes = append(w.PantryBoxes, box)
		}
	}
	if err := w.savePantryBoxes(); err != nil {
		// Roll back in-memory state on disk failure so no phantom box lingers (UI-11).
		w.PantryBoxes = prevBoxes
		msg := "保存收纳盒失败：" + err.Error()
		if strings.Contains(strings.ToLower(err.Error()), "access is denied") {
			msg += "（本机安全软件可能拦截了未签名程序跨目录写入，请将程序加入白名单或使用正式签名版）"
		}
		w.boxDialogErr = msg
		return false
	}
	if isEdit {
		w.syncBoxResidentsLocation(box)
	}
	w.PantryBoxDialogOpen = false
	w.boxDialogErr = ""
	w.boxConfirmDel = false
	w.Status = "已保存收纳盒：" + box.Name
	return true
}

// syncBoxResidentsLocation atomically updates Location on all pantry items residing inside box
// so freezer-defrost box moves and box renames keep disk records, badges, and filters in sync.
func (w *Workspace) syncBoxResidentsLocation(box PantryBox) {
	w.EnsurePantryMetaLoaded()
	type resident struct {
		item   runs.PantryItem
		newLoc string
	}
	var updates []resident
	for _, it := range w.Pantry.Items {
		meta := w.MetaForPantryItem(it)
		if meta.BoxID != box.ID {
			continue
		}
		newLoc := formatBoxItemLocation(box, FormatSlotList(ItemBoxSlots(meta)))
		if it.Location != newLoc {
			updates = append(updates, resident{item: it, newLoc: newLoc})
		}
	}
	for _, u := range updates {
		w.syncPantryLocationRecord(u.item, u.newLoc)
	}
}

// DeletePantryBox removes the container and safely unboxes all reagents back onto the zone shelf.
func (w *Workspace) DeletePantryBox(boxID string) error {
	w.EnsurePantryBoxesLoaded()
	w.EnsurePantryMetaLoaded()
	target, ok := w.FindPantryBox(boxID)
	if !ok {
		return nil
	}
	// Safely return any boxed reagents to their zone shelf before removing the box.
	metaChanged := false
	for i := range w.Pantry.Items {
		it := w.Pantry.Items[i]
		meta := w.MetaForPantryItem(it)
		if meta.BoxID == boxID {
			meta.BoxID = ""
			meta.BoxSlot = ""
			meta.BoxSlots = nil
			w.PantryMeta[it.ID] = meta
			metaChanged = true
			fallbackLoc := ZoneDisplayPrefix(target.ZoneKey)
			w.syncPantryLocationRecord(it, fallbackLoc)
		}
	}
	if metaChanged {
		_ = w.savePantryMeta()
	}

	kept := make([]PantryBox, 0, len(w.PantryBoxes))
	for _, b := range w.PantryBoxes {
		if b.ID != boxID {
			kept = append(kept, b)
		}
	}
	w.PantryBoxes = kept
	if err := w.savePantryBoxes(); err != nil {
		return err
	}
	if w.activeBoxID == boxID {
		w.ClosePantryBox()
	}
	w.Status = "已移除收纳盒（盒内试剂已保留在对应温区货架）"
	return nil
}

// PlaceReagentInBoxSlot places or appends an existing reagent into (boxID, slot), guarding collisions.
func (w *Workspace) PlaceReagentInBoxSlot(itemID, boxID, slot string, appendSlot bool) error {
	w.EnsurePantryBoxesLoaded()
	w.EnsurePantryMetaLoaded()
	box, ok := w.FindPantryBox(boxID)
	if !ok {
		return fmt.Errorf("未找到目标收纳盒")
	}
	norm := NormalizeBoxSlot(slot)
	if _, _, valid := ParseBoxSlot(norm, box.Rows, box.Cols); !valid {
		return fmt.Errorf("孔位坐标 %q 超出盒子范围（最大 %c%d）", slot, 'A'+box.Rows-1, box.Cols)
	}
	item, ok := findPantryItemByID(w.Pantry.Items, itemID)
	if !ok {
		return fmt.Errorf("未找到试剂记录")
	}
	slotMap := w.BoxSlotMap(box)
	if existing, occupied := slotMap[norm]; occupied && existing.ID != itemID {
		return fmt.Errorf("孔位 %s 已被「%s」占用", norm, existing.Name)
	}

	meta := w.MetaForPantryItem(item)
	var nextSlots []string
	if appendSlot && meta.BoxID == boxID {
		nextSlots = append(nextSlots, ItemBoxSlots(meta)...)
	}
	found := false
	for _, s := range nextSlots {
		if s == norm {
			found = true
			break
		}
	}
	if !found {
		nextSlots = append(nextSlots, norm)
	}
	meta.BoxID = boxID
	meta.BoxSlot = nextSlots[0]
	if len(nextSlots) > 1 {
		meta.BoxSlots = nextSlots
	} else {
		meta.BoxSlots = nil
	}
	w.PantryMeta[itemID] = meta
	if err := w.savePantryMeta(); err != nil {
		return err
	}
	prevActiveBox := w.activeBoxID
	w.syncPantryLocationRecord(item, formatBoxItemLocation(box, FormatSlotList(nextSlots)))
	if prevActiveBox != "" {
		w.activeBoxID = prevActiveBox
	}
	w.selectedBoxSlot = norm
	w.Error = ""
	w.Status = fmt.Sprintf("已将「%s」放入 %s · %s", item.Name, box.Name, norm)
	return nil
}

// FindConsecutiveEmptySlots returns the next count unoccupied slots in box starting at startSlot
// in row-major order without overwriting occupied positions.
func (w *Workspace) FindConsecutiveEmptySlots(box PantryBox, startSlot string, count int) ([]string, error) {
	if count <= 0 {
		return nil, fmt.Errorf("冻存管数须为正整数")
	}
	startR, startC := 0, 0
	if norm := NormalizeBoxSlot(startSlot); norm != "" {
		r, c, ok := ParseBoxSlot(norm, box.Rows, box.Cols)
		if !ok {
			return nil, fmt.Errorf("起始孔位 %q 超出盒子范围（最大 %c%d）", startSlot, 'A'+box.Rows-1, box.Cols)
		}
		startR, startC = r, c
	}
	slotMap := w.BoxSlotMap(box)
	picked := make([]string, 0, count)
	for r := startR; r < box.Rows && len(picked) < count; r++ {
		cBegin := 0
		if r == startR {
			cBegin = startC
		}
		for c := cBegin; c < box.Cols && len(picked) < count; c++ {
			coord := FormatBoxSlot(r, c)
			if _, taken := slotMap[coord]; !taken {
				picked = append(picked, coord)
			}
		}
	}
	if len(picked) < count {
		return nil, fmt.Errorf("从 %s 起剩余空位不足（仅余 %d 个，需要 %d 个）", firstNonEmptyStr(NormalizeBoxSlot(startSlot), "A1"), len(picked), count)
	}
	return picked, nil
}

// PlaceReagentBatchInBox assigns count consecutive free cryo slots in boxID to itemID in one atomic step.
func (w *Workspace) PlaceReagentBatchInBox(itemID, boxID, startSlot string, count int) ([]string, error) {
	w.EnsurePantryBoxesLoaded()
	w.EnsurePantryMetaLoaded()
	box, ok := w.FindPantryBox(boxID)
	if !ok {
		return nil, fmt.Errorf("未找到目标收纳盒")
	}
	item, ok := findPantryItemByID(w.Pantry.Items, itemID)
	if !ok {
		return nil, fmt.Errorf("未找到试剂或细胞株记录")
	}
	freeSlots, err := w.FindConsecutiveEmptySlots(box, startSlot, count)
	if err != nil {
		return nil, err
	}
	meta := w.MetaForPantryItem(item)
	seen := map[string]bool{}
	var nextSlots []string
	add := func(s string) {
		n := NormalizeBoxSlot(s)
		if n == "" || seen[n] {
			return
		}
		seen[n] = true
		nextSlots = append(nextSlots, n)
	}
	if meta.BoxID == boxID {
		for _, s := range ItemBoxSlots(meta) {
			add(s)
		}
	}
	for _, s := range freeSlots {
		add(s)
	}
	meta.BoxID = boxID
	meta.BoxSlot = ""
	meta.BoxSlots = nextSlots
	sorted := ItemBoxSlots(meta)
	meta.BoxSlot = sorted[0]
	if len(sorted) > 1 {
		meta.BoxSlots = sorted
	} else {
		meta.BoxSlots = nil
	}
	w.PantryMeta[itemID] = meta
	if err := w.savePantryMeta(); err != nil {
		return nil, err
	}
	prevActiveBox := w.activeBoxID
	loc := formatBoxItemLocation(box, FormatSlotList(sorted))
	w.syncPantryLocationRecord(item, loc)
	if prevActiveBox != "" {
		w.activeBoxID = prevActiveBox
	}
	w.selectedBoxSlot = freeSlots[0]
	w.Error = ""
	rangeDisp := FormatSlotList(freeSlots)
	w.Status = fmt.Sprintf("已批量冻存「%s」共 %d 管 → %s · %s", item.Name, len(freeSlots), box.Name, rangeDisp)
	return freeSlots, nil
}

// PlaceReagentInPCRStrip assigns an entire 8-well row (columns 1..8) of a PCR box to itemID.
func (w *Workspace) PlaceReagentInPCRStrip(itemID, boxID string, rowIdx int) error {
	box, ok := w.FindPantryBox(boxID)
	if !ok {
		return fmt.Errorf("未找到 PCR 盒")
	}
	if rowIdx < 0 || rowIdx >= box.Rows || box.Cols < 8 {
		return fmt.Errorf("当前行不支持完整 8 联排占位")
	}
	item, ok := findPantryItemByID(w.Pantry.Items, itemID)
	if !ok {
		return fmt.Errorf("未找到试剂记录")
	}
	slotMap := w.BoxSlotMap(box)
	stripSlots := make([]string, 0, 8)
	for col := 0; col < 8; col++ {
		coord := FormatBoxSlot(rowIdx, col)
		if existing, occupied := slotMap[coord]; occupied && existing.ID != itemID {
			return fmt.Errorf("该行 %s 已被「%s」占用，无法整条放置八联排", coord, existing.Name)
		}
		stripSlots = append(stripSlots, coord)
	}
	meta := w.MetaForPantryItem(item)
	meta.BoxID = boxID
	meta.BoxSlot = stripSlots[0]
	meta.BoxSlots = stripSlots
	w.PantryMeta[itemID] = meta
	if err := w.savePantryMeta(); err != nil {
		return err
	}
	w.syncPantryLocationRecord(item, formatBoxItemLocation(box, FormatSlotList(stripSlots)))
	w.selectedBoxSlot = stripSlots[0]
	w.Status = fmt.Sprintf("已整条放置八联排「%s」于 %s %s", item.Name, box.Name, FormatSlotList(stripSlots))
	return nil
}

// MoveReagentSlot moves an item from fromSlot to an empty toSlot inside boxID.
func (w *Workspace) MoveReagentSlot(itemID, boxID, fromSlot, toSlot string) error {
	box, ok := w.FindPantryBox(boxID)
	if !ok {
		return fmt.Errorf("未找到收纳盒")
	}
	fromNorm := NormalizeBoxSlot(fromSlot)
	toNorm := NormalizeBoxSlot(toSlot)
	if _, _, valid := ParseBoxSlot(toNorm, box.Rows, box.Cols); !valid {
		return fmt.Errorf("目标孔位 %q 超出盒子范围", toSlot)
	}
	slotMap := w.BoxSlotMap(box)
	if existing, taken := slotMap[toNorm]; taken {
		return fmt.Errorf("目标孔位 %s 已被「%s」占用", toNorm, existing.Name)
	}
	item, ok := findPantryItemByID(w.Pantry.Items, itemID)
	if !ok {
		return fmt.Errorf("未找到试剂记录")
	}
	meta := w.MetaForPantryItem(item)
	curSlots := ItemBoxSlots(meta)
	if len(curSlots) <= 1 {
		meta.BoxID = boxID
		meta.BoxSlot = toNorm
		meta.BoxSlots = nil
	} else {
		next := make([]string, 0, len(curSlots))
		replaced := false
		for _, s := range curSlots {
			if s == fromNorm {
				next = append(next, toNorm)
				replaced = true
			} else {
				next = append(next, s)
			}
		}
		if !replaced {
			next = append(next, toNorm)
		}
		meta.BoxID = boxID
		meta.BoxSlot = ""
		meta.BoxSlots = next
		normSlots := ItemBoxSlots(meta)
		meta.BoxSlot = normSlots[0]
		meta.BoxSlots = normSlots
	}
	w.PantryMeta[itemID] = meta
	if err := w.savePantryMeta(); err != nil {
		return err
	}
	w.syncPantryLocationRecord(item, formatBoxItemLocation(box, FormatSlotList(ItemBoxSlots(meta))))
	w.selectedBoxSlot = toNorm
	w.boxMoveItemID = ""
	w.boxMoveFromSlot = ""
	w.Status = fmt.Sprintf("已将「%s」移至 %s · %s", item.Name, box.Name, toNorm)
	return nil
}

// RemoveSlotFromReagent frees a single coordinate (or unboxes the item if it only held one slot).
func (w *Workspace) RemoveSlotFromReagent(itemID, slot string) error {
	item, ok := findPantryItemByID(w.Pantry.Items, itemID)
	if !ok {
		return nil
	}
	meta := w.MetaForPantryItem(item)
	slots := ItemBoxSlots(meta)
	norm := NormalizeBoxSlot(slot)
	kept := make([]string, 0, len(slots))
	for _, s := range slots {
		if s != norm {
			kept = append(kept, s)
		}
	}
	if len(kept) == 0 {
		return w.RemoveReagentFromBox(itemID)
	}
	box, hasBox := w.FindPantryBox(meta.BoxID)
	meta.BoxSlot = kept[0]
	if len(kept) > 1 {
		meta.BoxSlots = kept
	} else {
		meta.BoxSlots = nil
	}
	w.PantryMeta[itemID] = meta
	if err := w.savePantryMeta(); err != nil {
		return err
	}
	if hasBox {
		w.syncPantryLocationRecord(item, formatBoxItemLocation(box, FormatSlotList(kept)))
	}
	w.Status = fmt.Sprintf("已释放孔位 %s", norm)
	return nil
}

// RemoveReagentFromBox detaches a reagent from its box and leaves it on its parent temperature shelf.
func (w *Workspace) RemoveReagentFromBox(itemID string) error {
	item, ok := findPantryItemByID(w.Pantry.Items, itemID)
	if !ok {
		return nil
	}
	meta := w.MetaForPantryItem(item)
	zoneFallback := item.Location
	if box, hasBox := w.FindPantryBox(meta.BoxID); hasBox {
		zoneFallback = ZoneDisplayPrefix(box.ZoneKey)
	}
	meta.BoxID = ""
	meta.BoxSlot = ""
	meta.BoxSlots = nil
	w.PantryMeta[itemID] = meta
	if err := w.savePantryMeta(); err != nil {
		return err
	}
	w.syncPantryLocationRecord(item, zoneFallback)
	w.Status = fmt.Sprintf("已将「%s」移出收纳盒，保留在货架", item.Name)
	return nil
}

func (w *Workspace) syncPantryLocationRecord(item runs.PantryItem, loc string) {
	for i := range w.Pantry.Items {
		if w.Pantry.Items[i].ID == item.ID {
			w.Pantry.Items[i].Location = loc
			break
		}
	}
	if w.Callbacks.UpsertPantry == nil {
		return
	}
	rev := item.Revision
	updated, err := w.Callbacks.UpsertPantry(runs.PantryUpsert{
		ID:                  item.ID,
		Name:                item.Name,
		Location:            loc,
		PurchasedOn:         item.PurchasedOn,
		OpenedOn:            item.OpenedOn,
		ShelfLifeDays:       item.ShelfLifeDays,
		OpenedShelfLifeDays: item.OpenedShelfLifeDays,
		Exhausted:           item.Exhausted,
		ExpectedRevision:    &rev,
	})
	if err != nil {
		w.Error = "同步盒内试剂位置失败：" + err.Error()
		return
	}
	for i := range w.Pantry.Items {
		if w.Pantry.Items[i].ID == updated.ID {
			w.Pantry.Items[i] = updated
			break
		}
	}
}

// OpenNewPantryDialogInBox opens the new reagent creation dialog pre-bound to (box, slot).
func (w *Workspace) OpenNewPantryDialogInBox(box PantryBox, slot string) {
	spec := LookupPantryBoxSpec(box.Kind)
	norm := NormalizeBoxSlot(slot)
	if norm == "" {
		norm = w.FirstEmptyBoxSlot(box)
	}
	w.clearPantryForm()
	w.PantryLocation = formatBoxItemLocation(box, norm)
	itemType := "reagent"
	sampleKind := ""
	frozenOn := ""
	if box.Kind == BoxCryo9x9 || box.Kind == BoxCryo10x10 || box.ZoneKey == "-80" || box.ZoneKey == "-196" {
		// UI-12: Cryo boxes primarily store frozen cells, bacterial strains, plasmids, or tissue samples.
		itemType = "biosample"
		sampleKind = "细胞株"
		frozenOn = time.Now().Format("2006-01-02")
	}
	w.pantryDraftMeta = PantryItemMeta{
		ItemType:   itemType,
		SampleKind: sampleKind,
		FrozenOn:   frozenOn,
		VesselID:   spec.DefaultTubeVessel,
		BoxID:      box.ID,
		BoxSlot:    norm,
		QtyUnit:    "mL",
	}
	w.pantryStatusIdx = 0
	w.pantryPickerOpen = false
	w.pantryConfirmDel = false
	w.setPantryDirtyConfirm(false)
	w.pantryNeedInitialFocus = true
	w.pantryVesselUserPicked = false
	w.pantryDispenseStr = ""
	w.pantryDispenseUnit = "mL"
	w.mobileDispenseOpen = false
	w.pantryDialogErr = ""
	w.pantryDateSigs = nil
	w.pantryDateOpen = nil
	p5 := w.pantryS5()
	p5.mobileEditMode = true
	p5.customDeductOpen = false
	p5.moreComplianceOpen = false
	w.PantryDialogOpen = true
	w.syncDraftVesselSignal()
	w.capturePantryFormSnapshot()
	w.Invalidate()
}

func boxSlotSearchMatches(query string, box PantryBox, slotMap map[string]runs.PantryItem, w *Workspace) map[string]bool {
	out := map[string]bool{}
	pq := search.ParseSearchQuery(query)
	if len(pq.Terms) == 0 {
		return out
	}
	for coord, it := range slotMap {
		meta := w.MetaForPantryItem(it)
		hay := strings.Join([]string{
			coord,
			it.Name,
			pantryItemStatus(it),
			meta.Vendor,
			meta.CatalogNo,
			meta.LotNo,
			meta.VolumeNote,
			meta.Notes,
			box.Name,
		}, " ")
		if _, ok := search.FuzzyMatchPrepared(search.GetPreparedFuzzyText(hay), pq); ok {
			out[coord] = true
		}
	}
	return out
}

func handlePantryBoxEscape(w *Workspace, box PantryBox) bool {
	if w == nil || w.activeBoxID == "" {
		return false
	}
	if w.PantryDialogOpen || w.PantryBoxDialogOpen {
		return false
	}
	if w.boxMoveItemID != "" || w.boxMoveFromSlot != "" {
		w.boxMoveItemID = ""
		w.boxMoveFromSlot = ""
		w.Invalidate()
		return true
	}
	if n, err := strconv.Atoi(strings.TrimSpace(w.boxBatchCountStr)); err == nil && n > 1 {
		w.boxBatchCountStr = "1"
		w.Invalidate()
		return true
	}
	p5 := w.pantryS5()
	if p5.spotlightBoxID == box.ID && NormalizeBoxSlot(p5.spotlightSlot) != "" {
		w.ClearBoxSpotlight()
		return true
	}
	w.ClosePantryBox()
	return true
}

func renderPantryBoxInteriorView(w *Workspace, tok theme.Tokens, box PantryBox) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	spec := LookupPantryBoxSpec(box.Kind)
	slotMap := w.BoxSlotMap(box)
	occupied, uniqueCnt, alertCnt, _ := w.BoxStats(box, "")
	totalSlots := box.Rows * box.Cols
	if w.selectedBoxSlot == "" {
		w.selectedBoxSlot = "A1"
	} else if _, _, ok := ParseBoxSlot(w.selectedBoxSlot, box.Rows, box.Cols); !ok {
		w.selectedBoxSlot = "A1"
	}
	ui.Shortcut(0, ui.KeyEscape, func() {
		handlePantryBoxEscape(w, box)
	})

	if box.ZoneKey == "-196" {
		metaLine := formatBoxItemLocation(box, fmt.Sprintf("%d/%d 孔", occupied, totalSlots))
		_ = metaLine
	}
	// 1. Breadcrumb Header
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
		components.Button("← 返回货架", components.ButtonSecondary).OnClick(func() {
			w.ClosePantryBox()
			w.Invalidate()
		})
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
			crumbPrefix := ZoneDisplayPrefix(box.ZoneKey)
			if box.ZoneKey == "-196" && (strings.TrimSpace(box.Canister) != "" || strings.TrimSpace(box.Rack) != "") {
				crumbPrefix = FormatLN2Coord(box.Canister, box.Rack, "", "")
			}
			ui.Text(crumbPrefix+" /").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
			ui.Text(box.Name).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
			occColor := tok.TextMuted
			if alertCnt > 0 {
				occColor = tok.WarningText
			}
			_ = uniqueCnt
			ui.Textf("%d×%d · 已放 %d/%d 孔", box.Rows, box.Cols, occupied, totalSlots).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(occColor), style.SingleLine(true), style.NoShrink(true))
		})
		components.Button("编辑盒子", components.ButtonGhost).OnClick(func() {
			w.OpenEditBoxDialog(box)
			w.Invalidate()
		})
		components.Button("+ 在空位新增试剂", components.ButtonPrimary).OnClick(func() {
			targetSlot := w.selectedBoxSlot
			if _, taken := slotMap[targetSlot]; taken {
				targetSlot = w.FirstEmptyBoxSlot(box)
			}
			w.OpenNewPantryDialogInBox(box, targetSlot)
			w.Invalidate()
		})
	})

	// 2. Quick Box Switcher Strip
	if len(w.PantryBoxes) > 1 {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
			ui.Text("切换收纳盒：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			for _, bx := range w.PantryBoxes {
				bx := bx
				active := bx.ID == box.ID
				variant := components.ButtonGhost
				if active {
					variant = components.ButtonSecondary
				}
				components.Button(bx.Name, variant).OnClick(func() {
					if !active {
						w.OpenPantryBox(bx.ID, "")
						w.Invalidate()
					}
				})
			}
		})
	}

	// 3. Inline Search + Move Banner (flat hairline-separated strip)
	searchSig := w.pool().String("pantry-search", &w.pantrySearch)
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(float32(tok.Spacing4), 0), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
		ui.Box().Style(style.Width(float32(tok.Spacing48) * 5.6)).Children(func() {
			boxSearch := components.TextBox(searchSig, components.TextBoxOptions{Placeholder: "搜盒内试剂、货号、批号或孔位…"})
			boxSearch.Key("pantry-box-search-desktop")
			guardTextInputIME(boxSearch)
			boxSearch.OnChange(func() {
				if ui.Untrack(boxSearch.Composing) {
					return
				}
				w.pantrySearch = searchSig.Peek()
			})
		})
		ui.Show(func() bool { return strings.TrimSpace(searchSig.Get()) != "" }, func() {
			components.Button("清除高亮", components.ButtonGhost).Key("pantry-box-clear-search").OnClick(func() {
				w.pantrySearch = ""
				searchSig.Set("")
			})
		})
		if w.boxMoveItemID != "" {
			moveLabel := "请选择空孔位"
			if it, ok := findPantryItemByID(w.Pantry.Items, w.boxMoveItemID); ok {
				moveLabel = fmt.Sprintf("移动模式：请点击左侧空孔位将「%s」从 %s 移入", it.Name, w.boxMoveFromSlot)
			}
			components.Badge(moveLabel, components.BadgeAccent)
			components.Button("取消移动", components.ButtonSecondary).OnClick(func() {
				w.boxMoveItemID = ""
				w.boxMoveFromSlot = ""
				w.Invalidate()
			})
		} else {
			ui.Spacer()
			renderBoxColorModeToggle(w, tok, "box-color-mode")
			ui.Text(spec.TubeHint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
	})

	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
	// 4. Two-Column Spatial Grid (Left) + Inspector & Sorted Manifest (Right) — stacked vertically on narrow screens (<820px)
	ui.DynamicOn(searchSig.Get, func(q string) {
		w.pantrySearch = q
		if isMobileToolsLayout() || (c.Size().Peek().Width > 0 && c.Size().Peek().Width < 820) {
			ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(3))).Children(func() {
				renderBoxSlotGrid(w, tok, box, spec, slotMap)
				renderBoxInspectorPanel(w, tok, box, spec, slotMap)
			})
			return
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(4)), style.Align(style.Start)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(2))).Children(func() {
				renderBoxSlotGrid(w, tok, box, spec, slotMap)
			})
			ui.Column().Style(style.Width(float32(tok.Spacing48)*6.4), style.NoShrink(true), style.Gap(t.Space(3))).Children(func() {
				renderBoxInspectorPanel(w, tok, box, spec, slotMap)
			})
		})
	})
}

func renderMobilePantryBoxSheet(w *Workspace, tok theme.Tokens) {
	c := ui.Current()
	if w.activeBoxID != "" && w.mobileLastBoxID != w.activeBoxID {
		w.mobileBoxSheetOpen = true
		w.mobileBoxZoom = ui.NewSignal(mobile.Zoom{Scale: 1})
		w.mobileLastBoxID = w.activeBoxID
	} else if w.activeBoxID == "" {
		w.mobileBoxSheetOpen = false
		w.mobileLastBoxID = ""
	}
	if w.mobileBoxZoom == nil {
		w.mobileBoxZoom = ui.NewSignal(mobile.Zoom{Scale: 1})
	}
	boxSheetOpen := w.pool().Bool("mobile-pantry-box-sheet-open", &w.mobileBoxSheetOpen)
	boxZoom := w.mobileBoxZoom
	ui.Watch(boxSheetOpen.Get, func(open, prev bool) {
		if prev && !open && w.activeBoxID != "" {
			w.ClosePantryBox()
			w.mobileLastBoxID = ""
			w.Invalidate()
		}
	})

	box, hasBox := w.FindPantryBox(w.activeBoxID)
	label := "冻存盒孔位"
	if hasBox {
		label = box.Name
	}

	dismiss := func() {
		w.mobileBoxSheetOpen = false
		boxSheetOpen.Set(false)
		if w.activeBoxID != "" {
			w.ClosePantryBox()
			w.mobileLastBoxID = ""
			w.Invalidate()
		}
	}
	ui.Show(boxSheetOpen.Get, func() {
		ui.Overlay(func() {
			scrim := ui.Box().Key("pantry-mobile-box-sheet-scrim").Style(
				style.Position(style.Absolute),
				style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
				style.Background(tok.Scrim),
			).Modal().OverlayShortcut(0, ui.KeyEscape, dismiss).OnClick(dismiss)
			scrim.Children(func() {
				panel := ui.Column().Key("pantry-mobile-box-sheet-panel").Style(
					style.Position(style.Absolute),
					style.Left(0), style.Right(0), style.Bottom(0),
					style.Height(style.Percent(94)),
					style.Background(tok.Canvas),
					style.Radius(float32(tok.PanelRadius)),
					style.Shadow(style.BoxShadow{X: 0, Y: -2, Blur: float32(tok.Spacing16), Color: tok.ShadowAmbient}),
				).Role(ui.RoleDialog).Label(label).OnClick(func() {})
				panel.Children(func() {
					if !hasBox {
						return
					}
					t := ui.Untrack(c.Theme)
					bottomSafe := c.SafeArea().Peek().Bottom
					ui.Box().Style(
						style.Width(float32(tok.Spacing32)+float32(tok.Spacing4)),
						style.Height(float32(tok.Spacing4)),
						style.Radius(float32(tok.PillRadius)),
						style.Background(tok.TextMuted.Alpha(0.35)),
						style.AlignSelf(style.Center),
						style.NoShrink(true),
						style.Margin(float32(tok.Spacing8), 0, float32(tok.Spacing4), 0),
					)
					spec := LookupPantryBoxSpec(box.Kind)
					slotMap := w.BoxSlotMap(box)
					occupied, _, alertCnt, _ := w.BoxStats(box, "")
					totalSlots := box.Rows * box.Cols
					if w.selectedBoxSlot == "" {
						w.selectedBoxSlot = "A1"
					} else if _, _, ok := ParseBoxSlot(w.selectedBoxSlot, box.Rows, box.Cols); !ok {
						w.selectedBoxSlot = "A1"
					}

					ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Padding(t.Space(3), t.Space(3), t.Space(3)+bottomSafe, t.Space(3)), style.Gap(t.Space(2))).OverlayShortcut(0, ui.KeyEscape, func() {
						if handlePantryBoxEscape(w, box) && w.activeBoxID == "" {
							w.mobileBoxSheetOpen = false
							boxSheetOpen.Set(false)
							w.mobileLastBoxID = ""
						}
					}).Children(func() {
						// iOS Sheet Navigation Bar: [关闭 | Box Name + Occupancy | 编辑]
						ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							closeBtn := components.Button("关闭", components.ButtonGhost).Style(style.NoShrink(true)).OnClick(func() {
								mygo.Haptics.Light()
								w.mobileBoxSheetOpen = false
								boxSheetOpen.Set(false)
								w.ClosePantryBox()
								w.mobileLastBoxID = ""
								w.Invalidate()
							})
							theme.ApplyTactilePress(closeBtn)
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(t.Space(0))).Children(func() {
								ui.Text(box.Name).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.TextAlign(style.Center), style.SingleLine(true), style.Ellipsis("…"))
								subLine := fmt.Sprintf("%d 孔 · 已放 %d", totalSlots, occupied)
								if alertCnt > 0 {
									subLine += fmt.Sprintf(" · %d 临期", alertCnt)
								}
								ui.Text(subLine).
									Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.TextAlign(style.Center), style.SingleLine(true), style.Ellipsis("…"))
							})
							editBtn := components.Button("编辑", components.ButtonGhost).Style(style.NoShrink(true), style.TextColor(tok.InfoText), style.FontWeight(style.Semibold)).OnClick(func() {
								w.OpenEditBoxDialog(box)
								w.Invalidate()
							})
							theme.ApplyTactilePress(editBtn)
						})

						// Quick search + move mode status inside box
						searchSig := w.pool().String("pantry-search", &w.pantrySearch)
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
								mbSearch := components.TextBox(searchSig, components.TextBoxOptions{Placeholder: "搜盒内试剂、货号或孔位…"})
								mbSearch.Key("pantry-box-search-mobile")
								guardTextInputIME(mbSearch)
								mbSearch.OnChange(func() {
									if ui.Untrack(mbSearch.Composing) {
										return
									}
									w.pantrySearch = searchSig.Peek()
								})
							})
							if w.boxMoveItemID != "" {
								components.Button("取消移动", components.ButtonSecondary).OnClick(func() {
									w.boxMoveItemID = ""
									w.boxMoveFromSlot = ""
									w.Invalidate()
								})
							} else {
								renderBoxColorModeToggle(w, tok, "mb-box-color-mode")
							}
						})

						// Pinch-zoomable 9x9 (or custom) box slot grid with tucked floating zoom pill
						zoomFrame := ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Canvas), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip))
						zoomFrame.Children(func() {
							mobile.Zoomable(boxZoom, mobile.ZoomOptions{
								Min:       1,
								Max:       4,
								DoubleTap: 2.2,
							}, func() {
								ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(t.Space(2))).Children(func() {
									ui.DynamicOn(searchSig.Get, func(q string) {
										w.pantrySearch = q
										renderBoxSlotGrid(w, tok, box, spec, slotMap)
									})
								})
							}).Style(style.Width(style.Fill), style.Height(style.Fill))

							// Compact floating zoom pill tucked inside bottom-right of zoomFrame
							ui.Row().Key("mb-box-zoom-pill").Style(
								style.Position(style.Absolute),
								style.Bottom(float32(tok.Spacing8)),
								style.Right(float32(tok.Spacing8)),
								style.Align(style.Center),
								style.Gap(float32(tok.Spacing4)),
								style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
								style.Radius(float32(tok.PillRadius)),
								style.Background(tok.Surface),
								style.BorderWidth(0),
								style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: float32(tok.Spacing8), Spread: 0, Color: tok.ShadowAmbient}),
							).Children(func() {
								zOut := components.IconButton(lucide.Minus(), "缩小冻存盒", components.ButtonGhost).OnClick(func() {
									z := boxZoom.Peek()
									if z.Scale == 0 {
										z.Scale = 1
									}
									z.Scale = max(1, z.Scale-0.5)
									boxZoom.Set(z)
								})
								theme.ApplyTactilePress(zOut)
								resetBtn := ui.ButtonBase().Key("mb-box-zoom-reset").Label("重置").
									Style(style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing4)), style.Radius(float32(tok.ControlRadius))).
									OnClick(func() {
										boxZoom.Set(mobile.Zoom{Scale: 1})
									})
								resetBtn.Children(func() {
									ui.Text(func() string {
										sc := boxZoom.Get().Scale
										if sc == 0 {
											sc = 1
										}
										return fmt.Sprintf("%.0f%%", sc*100)
									}).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text))
								})
								theme.ApplyTactilePress(resetBtn)
								zIn := components.IconButton(lucide.Plus(), "放大冻存盒", components.ButtonGhost).OnClick(func() {
									z := boxZoom.Peek()
									if z.Scale == 0 {
										z.Scale = 1
									}
									z.Scale = min(4, z.Scale+0.5)
									boxZoom.Set(z)
								})
								theme.ApplyTactilePress(zIn)
							})
						})

						// Selected slot inspector card (thumb-friendly actions >= 48dp)
						selSlot := w.selectedBoxSlot
						item, isOcc := slotMap[selSlot]
						ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(2))).Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
								components.Badge("孔位 "+selSlot, components.BadgeAccent)
								if isOcc {
									effKey, effLbl := pantryEffectiveStatusKey(item, w.MetaForPantryItem(item), w.pantryAsOfTime())
									components.Badge(effLbl, detailStatusTone(effKey))
									ui.Text(item.Name).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
								} else {
									components.Badge("空孔位", components.BadgeNeutral)
								}
							})
							if isOcc {
								meta := w.MetaForPantryItem(item)
								if bioLine := formatBoxSlotBioSummary(meta); bioLine != "" {
									ui.Text(bioLine).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text))
								}
								if catLot := formatBoxSlotCatalogLot(meta.CatalogNo, meta.LotNo); catLot != "" {
									ui.Text(catLot).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
								}
							}
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2))).Children(func() {
								if isOcc {
									components.Button("查看档案", components.ButtonPrimary).Label("查看档案").Style(style.MinHeight(float32(tok.Spacing48))).OnClick(func() {
										w.OpenPantryDetail(item)
										w.Invalidate()
									})
									components.Button("移至其他孔位", components.ButtonSecondary).Label("移至其他孔位").Style(style.MinHeight(float32(tok.Spacing48))).OnClick(func() {
										w.boxMoveItemID = item.ID
										w.boxMoveFromSlot = selSlot
										w.Invalidate()
									})
									components.Button("移出本盒", components.ButtonGhost).Label("移出本盒").Style(style.MinHeight(float32(tok.Spacing48))).OnClick(func() {
										_ = w.RemoveReagentFromBox(item.ID)
										w.Invalidate()
									})
								} else {
									newLbl := "+ 在 " + selSlot + " 新建试剂"
									components.Button(newLbl, components.ButtonPrimary).Label(newLbl).Style(style.MinHeight(float32(tok.Spacing48))).OnClick(func() {
										w.OpenNewPantryDialogInBox(box, selSlot)
										w.Invalidate()
									})
									if loose := w.looseReagentsForBox(box); len(loose) > 0 {
										firstLoose := loose[0]
										if strings.TrimSpace(w.boxBatchCountStr) == "" {
											w.boxBatchCountStr = "1"
										}
										parsedBatch := 1
										if n, err := strconv.Atoi(strings.TrimSpace(w.boxBatchCountStr)); err == nil && n > 0 {
											parsedBatch = n
										}
										ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
											ui.Text("批量连放管数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
											for _, presetN := range []int{1, 3, 6} {
												pn := presetN
												variant := components.ButtonGhost
												if parsedBatch == pn {
													variant = components.ButtonSecondary
												}
												components.Button(fmt.Sprintf("%d管", pn), variant).Key(fmt.Sprintf("mb-box-batch-preset-%d", pn)).Style(style.MinHeight(t.Space(11))).OnClick(func() {
													w.boxBatchCountStr = strconv.Itoa(pn)
													w.Invalidate()
												})
											}
										})
										if parsedBatch > 1 {
											if previewSlots, err := w.FindConsecutiveEmptySlots(box, selSlot, parsedBatch); err == nil {
												ui.Text("将自动顺填："+FormatSlotList(previewSlots)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Accent))
											} else {
												ui.Text(err.Error()).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
											}
										}
										putLbl := "放入 " + truncateRunes(firstLoose.Name, 8)
										if parsedBatch > 1 {
											putLbl = fmt.Sprintf("连放%d管 %s", parsedBatch, truncateRunes(firstLoose.Name, 6))
										}
										components.Button(putLbl, components.ButtonSecondary).Key("mb-box-place-btn").Label(putLbl).Style(style.MinHeight(float32(tok.Spacing48))).OnClick(func() {
											if parsedBatch > 1 {
												if _, err := w.PlaceReagentBatchInBox(firstLoose.ID, box.ID, selSlot, parsedBatch); err != nil {
													w.Error = err.Error()
												} else {
													mygo.Haptics.Success()
												}
											} else {
												if err := w.PlaceReagentInBoxSlot(firstLoose.ID, box.ID, selSlot, false); err != nil {
													w.Error = err.Error()
												} else {
													mygo.Haptics.Success()
												}
											}
											w.Invalidate()
										})
									}
								}
							})
						})
					})
				})
			})
		})
	})
}

func lastActiveOrEmpty(p *string) *string {
	return p
}

func renderBoxSlotGrid(

	w *Workspace,
	tok theme.Tokens,
	box PantryBox,
	spec PantryBoxSpec,
	slotMap map[string]runs.PantryItem,
) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	dark := t.Dark
	asOf := w.pantryAsOfTime()
	colorByCat := w.boxColorByCategory
	matches := boxSlotSearchMatches(w.pantrySearch, box, slotMap, w)
	hasQuery := strings.TrimSpace(w.pantrySearch) != ""
	p5 := w.pantryS5()
	spotSlot := NormalizeBoxSlot(p5.spotlightSlot)
	spotlightActive := p5.spotlightBoxID == box.ID && spotSlot != ""

	mobileLayout := isMobileToolsLayout()
	var cellMinH float32
	if mobileLayout {
		switch {
		case box.Cols <= 5:
			cellMinH = float32(tok.Spacing48)
		case box.Cols <= 9:
			cellMinH = float32(tok.Spacing32) + float32(tok.Spacing4)
		default:
			cellMinH = float32(tok.Spacing32)
		}
	} else {
		switch {
		case box.Cols <= 4:
			cellMinH = float32(tok.Spacing48) * 1.85
		case box.Cols <= 5:
			cellMinH = float32(tok.Spacing48) * 1.5
		case box.Cols <= 9:
			cellMinH = float32(tok.Spacing48) * 1.05
		case box.Cols <= 10:
			cellMinH = float32(tok.Spacing48) * 0.96
		default:
			cellMinH = float32(tok.Spacing48) * 0.84
		}
	}

	cellRadius := float32(tok.ControlRadius)
	if spec.CellShape == "round" || spec.CellShape == "pcr" {
		cellRadius = cellMinH * 0.5
	}

	rowAxisW := float32(tok.Spacing24)
	gridPad := t.Space(3)
	if mobileLayout {
		rowAxisW = float32(tok.Spacing16)
		gridPad = t.Space(2)
	}

	ui.Column().Style(style.Width(style.Fill), style.Padding(gridPad), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderStrong), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: tok.Text.Alpha(0.05), Inset: true}), style.Gap(t.Space(1))).Children(func() {
		if spotlightActive {
			spotTitle := "聚光定位 · " + spotSlot
			if p5.spotlightLabel != "" {
				spotTitle += " · " + p5.spotlightLabel
			}
			ui.Row().Key("box-spotlight-bar").Style(
				style.Width(style.Fill),
				style.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
				style.Radius(float32(tok.ControlRadius)),
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderStrong),
				style.Align(style.Center),
				style.Gap(t.Space(2)),
			).Children(func() {
				ui.Icon(lucide.Crosshair()).Style(style.Width(float32(tok.IconMd)), style.Height(float32(tok.IconMd)), style.TextColor(tok.Accent), style.NoShrink(true))
				ui.Text(spotTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Semibold), style.FontFeatures("tnum"), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				components.Button("退出聚光", components.ButtonGhost).Key("box-spotlight-exit").Label("退出聚光").Style(style.NoShrink(true)).OnClick(func() {
					w.ClearBoxSpotlight()
				})
			})
		}
		// Column numbers header (1..Cols)
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
			ui.Box().Style(style.Width(rowAxisW))
			for col := 0; col < box.Cols; col++ {
				ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text(strconv.Itoa(col+1)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				})
			}
		})

		// Spatial grid rows (A..rows)
		for row := 0; row < box.Rows; row++ {
			rowLabel := fmt.Sprintf("%c", 'A'+row)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(t.Space(1))).Children(func() {
				ui.Box().Style(style.Width(rowAxisW), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text(rowLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				})
				for col := 0; col < box.Cols; col++ {
					coord := FormatBoxSlot(row, col)
					item, occupied := slotMap[coord]
					selected := coord == w.selectedBoxSlot
					isMatch := matches[coord]
					isSpotlightTarget := spotlightActive && coord == spotSlot
					isSpotlightDim := spotlightActive && !isSpotlightTarget

					bg := tok.Surface.Alpha(0.75)
					border := tok.Border
					var borderW float32 = 1

					var effKey, effLbl string
					if occupied {
						meta := w.MetaForPantryItem(item)
						effKey, effLbl = pantryEffectiveStatusKey(item, meta, asOf)
						if colorByCat {
							capCol := theme.CategoricalColor(item.ID, dark)
							if effKey == "exhausted" {
								bg = tok.Surface
							} else {
								bg = capCol.Alpha(0.14)
								if dark {
									bg = capCol.Alpha(0.20)
								}
							}
							border = capCol.Alpha(0.45)
							if effKey == "expired" {
								border = tok.Danger
							} else if effKey == "near_expiry" {
								border = tok.Warning
							}
						} else {
							switch effKey {
							case "expired":
								bg = tok.DangerBg
								border = tok.Danger
							case "near_expiry":
								bg = tok.WarningBg
								border = tok.Warning
							case "exhausted":
								bg = tok.Surface
								border = tok.Border
							default:
								bg = tok.SuccessBg
								border = tok.Success.Alpha(0.5)
							}
						}
						if hasQuery && !isMatch {
							bg = tok.Surface.Alpha(0.45)
							border = tok.Border
						}
					}
					if isMatch {
						bg = tok.AccentSoftBg
						border = tok.Accent
						borderW = 2
					}
					if selected {
						bg = tok.AccentSoftBg
						border = tok.Accent
						borderW = 2
					}
					if isSpotlightDim {
						bg = tok.Surface.Alpha(0.20)
						border = tok.BorderSubtle.Alpha(0.35)
						borderW = 1
					} else if isSpotlightTarget {
						bg = tok.AccentSoftBg
						border = tok.Accent
						borderW = 3
					}

					cellBtn := ui.ButtonBase().Key("box-slot-"+box.ID+"-"+coord).
						Label("孔位 "+coord).
						Style(
							style.Grow(1),
							style.Basis(0),
							style.MinWidth(0),
							style.MinHeight(cellMinH),
							style.Padding(t.Space(1), t.Space(0)),
							style.Radius(cellRadius),
							style.Align(style.Center),
							style.Justify(style.Center),
							style.Background(bg),
							style.BorderWidth(borderW),
							style.BorderColor(border),
						).
						OnClick(func() {
							if w.boxMoveItemID != "" && !occupied {
								if err := w.MoveReagentSlot(w.boxMoveItemID, box.ID, w.boxMoveFromSlot, coord); err != nil {
									w.Error = err.Error()
								}
								w.Invalidate()
								return
							}
							if spotlightActive && !isSpotlightTarget {
								w.ClearBoxSpotlight()
							}
							w.selectedBoxSlot = coord
							w.Invalidate()
						})

					if isSpotlightTarget {
						cellBtn.Style(style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 6, Spread: 1, Color: tok.Accent.Alpha(0.45)}))
					} else if !selected {
						cellBtn.Style(style.Hover(
							style.BorderColor(tok.Accent.Alpha(0.75)),
							style.Background(bg.Mix(tok.Accent, 0.04)),
						))
					}

					cellBtn.Children(func() {
						renderBoxCellContent(tok, box, spec, coord, item, occupied, selected, isMatch, dark, effKey, effLbl, colorByCat, isSpotlightDim, isSpotlightTarget)
					})

					cellBtn.OnPointer(func(ev ui.PointerEvent) {
						if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
							// UI-12: Double-clicking an empty slot immediately creates a new reagent in that slot;
							// double-clicking an occupied slot opens its detail dialog.
							w.selectedBoxSlot = coord
							if occupied {
								w.OpenPantryDetail(item)
							} else {
								w.OpenNewPantryDialogInBox(box, coord)
							}
							w.Invalidate()
						}
					})

					if occupied {
						tip := fmt.Sprintf("%s · %s · %s · 双击查看详情", coord, item.Name, effLbl)
						if m, ok := w.PantryMeta[item.ID]; ok && m.LotNo != "" {
							tip += " · Lot " + m.LotNo
						}
						components.Tooltip(cellBtn, tip)
					} else {
						tip := coord + " · 空位 · 双击新建试剂"
						if w.boxMoveItemID != "" {
							tip = "点击将试剂移入 " + coord
						}
						components.Tooltip(cellBtn, tip)
					}
					attachBoxSlotContextMenu(cellBtn, tok, w, box, coord, item, occupied)
				}
			})
		}

		// Compact bottom legend
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(3)), style.Padding(t.Space(2), t.Space(1), t.Space(0), t.Space(1))).Children(func() {
			ui.Text("图例：").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			if colorByCat {
				ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
					geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusColor(tok.Accent), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("在库"))
					ui.Text("在库(按品目)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				})
			} else {
				ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
					geo.StatusGlyph(tok.Tokens, geo.StatusDone, geo.WithSignalDone(), geo.WithStatusColor(tok.Success), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("正常"))
					ui.Text("正常").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				})
			}
			ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
				geo.StatusGlyph(tok.Tokens, geo.StatusBlocked, geo.WithStatusColor(tok.Warning), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("临期"))
				ui.Text("临期").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
			ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
				geo.StatusGlyph(tok.Tokens, geo.StatusExcluded, geo.WithStatusColor(tok.Danger), geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("已过期"))
				ui.Text("已过期").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
			ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
				geo.StatusGlyph(tok.Tokens, geo.StatusPlanned, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel("空位"))
				ui.Text("空位").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
		})
	})
}

func formatBoxSlotCoordCopy(box PantryBox, coord string, item runs.PantryItem) string {
	boxTitle := firstNonEmptyStr(strings.TrimSpace(box.Name), box.ID)
	name := strings.TrimSpace(item.Name)
	if name == "" {
		return fmt.Sprintf("%s · %s", boxTitle, coord)
	}
	return fmt.Sprintf("%s · %s (%s)", boxTitle, coord, name)
}

func attachBoxSlotContextMenu(
	el ui.Element,
	tok theme.Tokens,
	w *Workspace,
	box PantryBox,
	coord string,
	item runs.PantryItem,
	occupied bool,
) {
	if w == nil || !el.Valid() {
		return
	}
	c := ui.Current()
	boxID := box.ID
	itemID := item.ID
	kit.ContextMenu(el, tok, func(m *kit.Menu) {
		curBox := box
		if latestBox, ok := w.FindPantryBox(boxID); ok {
			curBox = latestBox
		}
		if !occupied {
			m.Item("存入试剂到此孔位").Icon(lucide.PackagePlus()).OnClick(func() {
				w.boxMoveItemID = ""
				w.boxMoveFromSlot = ""
				w.selectedBoxSlot = coord
				w.OpenNewPantryDialogInBox(curBox, coord)
				w.Invalidate()
			})
			return
		}
		curItem := item
		if latest, ok := findPantryItemByID(w.Pantry.Items, itemID); ok {
			curItem = latest
		}
		m.Item("查看 / 编辑").Icon(lucide.Pencil()).OnClick(func() {
			w.selectedBoxSlot = coord
			w.OpenPantryDetail(curItem)
			w.Invalidate()
		})
		m.Item("领用 1 管").Icon(lucide.CircleMinus()).OnClick(func() {
			if !w.allowQuickAction("box-ctx-dispense:" + curItem.ID + ":" + coord) {
				return
			}
			w.selectedBoxSlot = coord
			meta := w.MetaForPantryItem(curItem)
			unit := firstNonEmptyStr(meta.QtyUnit, "管")
			if err := w.QuickDispensePantryItem(curItem.ID, 1, unit, meta.Operator); err != nil {
				w.emitToolsErrorToast(err.Error())
			}
			w.Invalidate()
		})
		m.Item("复制盒位坐标").Icon(lucide.Copy()).OnClick(func() {
			writeToolsClipboard(c, formatBoxSlotCoordCopy(curBox, coord, curItem))
			w.emitToolsToast(kit.ToastSuccess, "已复制盒位坐标")
			w.Invalidate()
		})
		m.Separator()
		m.Item("从此孔位取出").Icon(lucide.LogOut()).Danger().OnClick(func() {
			if err := w.RemoveSlotFromReagent(curItem.ID, coord); err != nil {
				w.emitToolsErrorToast(err.Error())
			} else {
				if w.boxMoveItemID == curItem.ID && w.boxMoveFromSlot == coord {
					w.boxMoveItemID = ""
					w.boxMoveFromSlot = ""
				}
				w.emitToolsToast(kit.ToastInfo, firstNonEmptyStr(w.Status, "已从孔位 "+coord+" 取出"))
			}
			w.Invalidate()
		})
	})
}

func renderBoxColorModeToggle(w *Workspace, tok theme.Tokens, keyPrefix string) {
	ui.Row().Key(keyPrefix).Style(
		style.Padding(float32(tok.Spacing4)*0.5),
		style.Radius(float32(tok.ControlRadius)),
		style.Background(tok.RecessedWell),
		style.BorderWidth(1),
		style.BorderColor(tok.BorderSubtle),
		style.Gap(float32(tok.Spacing4)*0.5),
		style.NoShrink(true),
	).Children(func() {
		for _, opt := range []struct {
			cat bool
			lbl string
			k   string
		}{
			{false, "按效期", keyPrefix + "-expiry"},
			{true, "按品目", keyPrefix + "-cat"},
		} {
			opt := opt
			active := w.boxColorByCategory == opt.cat
			bg, fg := style.Transparent, tok.TextMuted
			fw := style.Medium
			if active {
				bg, fg = tok.Surface, tok.Text
				fw = style.Semibold
			}
			btn := ui.ButtonBase().Key(opt.k).Label(opt.lbl).
				Style(
					style.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
					style.Radius(tok.InnerControlRadius(tok.Spacing4)),
					style.Background(bg),
					style.Cursor(style.CursorPointer),
					style.NoShrink(true),
				).
				OnClick(func() {
					if w.boxColorByCategory != opt.cat {
						w.boxColorByCategory = opt.cat
						w.Invalidate()
					}
				})
			btn.Children(func() {
				ui.Text(opt.lbl).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(fw), style.TextColor(fg), style.SingleLine(true))
			})
		}
	})
}

func boxLifecycleDotColor(tok theme.Tokens, effKey string) style.Color {
	switch effKey {
	case "expired":
		return tok.Danger
	case "near_expiry":
		return tok.Warning
	case "exhausted":
		return tok.TextMuted.Alpha(0.55)
	default:
		return tok.Success
	}
}

func renderBoxCellContent(

	tok theme.Tokens,
	box PantryBox,
	spec PantryBoxSpec,
	coord string,
	item runs.PantryItem,
	occupied, selected, isMatch, dark bool,
	effKey, effLbl string,
	colorByCat bool,
	spotlightDim, spotlightTarget bool,
) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	if !occupied {
		coordColor := tok.TextMuted.Alpha(0.75)
		if selected || spotlightTarget {
			coordColor = tok.Accent
		} else if spotlightDim {
			coordColor = tok.TextMuted.Alpha(0.20)
		}
		ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(0))).Children(func() {
			ui.Text(coord).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(coordColor))
		})
		return
	}

	capCol := boxLifecycleDotColor(tok, effKey)
	if colorByCat {
		capCol = theme.CategoricalColor(item.ID, dark)
		if effKey == "exhausted" {
			capCol = tok.TextMuted.Alpha(0.55)
		}
	}
	ringColor := tok.Surface
	if spotlightTarget {
		ringColor = tok.Accent
	} else if effKey == "near_expiry" {
		ringColor = tok.Warning
	} else if effKey == "expired" {
		ringColor = tok.Danger
	} else if isMatch || selected {
		ringColor = tok.Accent
	}

	coordFg := tok.TextMuted
	nameFg := tok.Text
	statusFg := boxStatusTextColor(tok, effKey)
	if spotlightTarget {
		coordFg = tok.Accent
	} else if spotlightDim {
		capCol = capCol.Alpha(0.20)
		ringColor = ringColor.Alpha(0.20)
		coordFg = tok.TextMuted.Alpha(0.22)
		nameFg = tok.Text.Alpha(0.22)
		statusFg = statusFg.Alpha(0.22)
	}

	var capSz float32
	switch {
	case box.Cols <= 5:
		capSz = float32(tok.Spacing24)
	case box.Cols <= 10:
		capSz = float32(tok.Spacing16)
	default:
		capSz = float32(tok.Spacing12)
	}

	// Render adaptive content density so 4x4 racks show full names while 9x9/8x12 stay crisp
	if isMobileToolsLayout() && box.Cols > 5 {
		dotSz := float32(tok.Spacing12)
		ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(t.Space(0))).Children(func() {
			ui.Text(coord).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(coordFg), style.SingleLine(true))
			ui.Box().Style(style.Width(dotSz), style.Height(dotSz), style.Radius(dotSz*0.5), style.Background(capCol), style.BorderWidth(t.Space(0)+1), style.BorderColor(ringColor))
		})
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(0), t.Space(1)), style.Align(style.Center), style.Gap(t.Space(0))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(t.Space(1))).Children(func() {
			ui.Text(coord).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(coordFg))
			ui.Box().Style(style.Width(capSz), style.Height(capSz), style.Radius(capSz*0.5), style.Background(capCol), style.BorderWidth(t.Space(0)+1), style.BorderColor(ringColor))
		})
		if box.Cols <= 5 {
			ui.Text(item.Name).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(nameFg), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
			if box.Cols <= 4 {
				ui.Text(effLbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(statusFg))
			}
		} else if box.Cols <= 10 {
			shortLabel := truncateRunes(item.Name, 5)
			ui.Text(shortLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(nameFg), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
		} else {
			// Compact 96-well PCR grid: clear single initial or strip badge + cap dot above
			ui.Text(truncateRunes(item.Name, 3)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(nameFg), style.SingleLine(true), style.MinWidth(0))
		}
	})
}

func renderBoxInspectorPanel(

	w *Workspace,
	tok theme.Tokens,
	box PantryBox,
	spec PantryBoxSpec,
	slotMap map[string]runs.PantryItem,
) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	selSlot := w.selectedBoxSlot
	item, occupied := slotMap[selSlot]

	// Card A: Selected Coordinate Inspector (flat on paper layer)
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0), style.Gap(t.Space(2))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
			components.Badge("孔位 "+selSlot, components.BadgeAccent)
			if occupied {
				effKey, effLbl := pantryEffectiveStatusKey(item, w.MetaForPantryItem(item), w.pantryAsOfTime())
				components.Badge(effLbl, detailStatusTone(effKey))
			} else {
				components.Badge("空孔位", components.BadgeNeutral)
			}
			ui.Spacer()
			if occupied {
				ui.Icon(lucide.FlaskConical()).Style(style.Width(t.Space(4)), style.Height(t.Space(4)), style.TextColor(tok.Accent))
			}
		})

		if occupied {
			meta := w.MetaForPantryItem(item)
			allSlots := ItemBoxSlots(meta)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(t.Space(2))).Children(func() {
				ui.Box().Style(style.Padding(t.Space(1)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.RecessedWell)).Children(func() {
					labsticker.RenderSticker(meta.VesselID, w.loadCustomStickerImage(meta.CustomStickerRel), labsticker.StickerOptions{
						TargetHeightDIP: 52,
						BorderDIP:       3.5,
						Exhausted:       pantryIsDepleted(item, meta),
					})
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(0))).Children(func() {
					ui.Text(item.Name).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					if bioLine := formatBoxSlotBioSummary(meta); bioLine != "" {
						ui.Text(bioLine).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Text))
					}
					if catLot := formatBoxSlotCatalogLot(meta.CatalogNo, meta.LotNo); catLot != "" {
						ui.Text(catLot).
							Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					}
					if item.ExpiresOn != "" {
						ui.Text("效期 "+item.ExpiresOn).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					}
					if len(allSlots) > 1 {
						ui.Text("占用孔位："+FormatSlotList(allSlots)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(tok.Accent))
					}
					var linkNotes []string
					if len(meta.Manuals) > 0 {
						linkNotes = append(linkNotes, fmt.Sprintf("附 %d 份说明书", len(meta.Manuals)))
					}
					if strings.TrimSpace(meta.ProductURL) != "" {
						linkNotes = append(linkNotes, "官网已绑定")
					}
					if len(linkNotes) > 0 {
						ui.Text(strings.Join(linkNotes, " · ")).
							Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					}
				})
			})

			ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
				components.Button("查看档案与说明书", components.ButtonPrimary).Style(style.Width(style.Fill)).OnClick(func() {
					w.OpenPantryDetail(item)
					w.Invalidate()
				})
				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					components.Button("移至其他孔位", components.ButtonSecondary).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).OnClick(func() {
						w.boxMoveItemID = item.ID
						w.boxMoveFromSlot = selSlot
						w.Invalidate()
					})
					if len(allSlots) > 1 {
						components.Button("释放此孔", components.ButtonGhost).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).OnClick(func() {
							_ = w.RemoveSlotFromReagent(item.ID, selSlot)
							w.Invalidate()
						})
					} else {
						components.Button("移出本盒", components.ButtonGhost).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).OnClick(func() {
							_ = w.RemoveReagentFromBox(item.ID)
							w.Invalidate()
						})
					}
				})
			})
		} else {
			ui.Textf("当前选中空孔位 %s，可以直接新增管/试剂，或从货架未入盒试剂快速放进来。", selSlot).
				Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))

			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2))).Children(func() {
				components.Button("+ 在 "+selSlot+" 新建试剂", components.ButtonPrimary).OnClick(func() {
					w.OpenNewPantryDialogInBox(box, selSlot)
					w.Invalidate()
				})
				if box.Kind == BoxPCR96 {
					rIdx, _, valid := ParseBoxSlot(selSlot, box.Rows, box.Cols)
					if valid && box.Cols >= 8 {
						// Quick helper if there's a loose PCR strip or any loose reagent in -20°C
						if loose := w.looseReagentsForBox(box); len(loose) > 0 {
							firstLoose := loose[0]
							components.Button(fmt.Sprintf("整排放入 %s", truncateRunes(firstLoose.Name, 6)), components.ButtonSecondary).OnClick(func() {
								if err := w.PlaceReagentInPCRStrip(firstLoose.ID, box.ID, rIdx); err != nil {
									w.Error = err.Error()
								}
								w.Invalidate()
							})
						}
					}
				}
			})

			loose := w.looseReagentsForBox(box)
			if len(loose) > 0 {
				if strings.TrimSpace(w.boxBatchCountStr) == "" {
					w.boxBatchCountStr = "1"
				}
				parsedBatch := 1
				if n, err := strconv.Atoi(strings.TrimSpace(w.boxBatchCountStr)); err == nil && n > 0 {
					parsedBatch = n
				}
				ui.Divider()
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
					ui.Text("从货架快速放入 "+selSlot).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
					components.Badge(fmt.Sprintf("%d 项", len(loose)), components.BadgeNeutral)
				})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
						ui.Text("批量连放管数").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
						ui.Box().Style(style.Width(float32(tok.Spacing48))).Children(func() {
							cntSig := w.pool().String("box-batch-count", &w.boxBatchCountStr)
							cntBox := components.TextBox(cntSig, components.TextBoxOptions{Placeholder: "1"})
							cntBox.Key("box-batch-count")
							guardTextInputIME(cntBox)
							cntBox.OnChange(func() {
								if ui.Untrack(cntBox.Composing) {
									return
								}
								w.boxBatchCountStr = cntSig.Peek()
								w.Invalidate()
							})
						})
					})
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
						for _, presetN := range []int{1, 3, 6, 9} {
							pn := presetN
							variant := components.ButtonGhost
							if parsedBatch == pn {
								variant = components.ButtonSecondary
							}
							components.Button(fmt.Sprintf("%d管", pn), variant).Key(fmt.Sprintf("box-batch-preset-%d", pn)).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).OnClick(func() {
								w.boxBatchCountStr = strconv.Itoa(pn)
								w.Invalidate()
							})
						}
					})
				})
				if parsedBatch > 1 {
					if previewSlots, err := w.FindConsecutiveEmptySlots(box, selSlot, parsedBatch); err == nil {
						ui.Text("将自动顺填："+FormatSlotList(previewSlots)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.Accent))
					} else {
						ui.Text(err.Error()).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
					}
				}
				looseQuery := ui.NewSignal("")
				looseSF := ui.SearchField(looseQuery).Placeholder("搜索试剂、货号或位置…")
				guardTextInputIME(looseSF)
				looseSF.Key("box-loose-search-"+box.ID).Label("搜索货架待放入试剂").
					Style(style.Width(style.Fill), style.MinHeight(float32(tok.InputHeight)), style.Radius(float32(tok.ControlRadius)), style.FontSize(float32(tok.TextData)), style.Background(tok.Surface), style.BorderColor(tok.Border), style.TextColor(tok.Text))
				ui.DynamicOn(looseQuery.Get, func(q string) {
					pq := search.ParseSearchQuery(q)
					var matches []runs.PantryItem
					for _, cand := range loose {
						if len(pq.Terms) == 0 {
							matches = append(matches, cand)
							continue
						}
						meta := w.MetaForPantryItem(cand)
						hay := strings.Join([]string{cand.Name, cand.Location, meta.Vendor, meta.CatalogNo, meta.LotNo, meta.Notes}, " ")
						if _, ok := search.FuzzyMatchPrepared(search.GetPreparedFuzzyText(hay), pq); ok {
							matches = append(matches, cand)
						}
					}
					if len(matches) == 0 {
						ui.Text("无匹配待放入试剂").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						return
					}
					ui.ScrollView().Key("box-loose-scroll-"+box.ID).Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*4.5)).Children(func() {
						ui.Column().Style(style.Width(style.Fill)).Children(func() {
							for _, cand := range matches {
								cand := cand
								ui.Row().Key("loose-"+cand.ID).Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
									ui.Text(cand.Name).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
									activeBoxBefore := box.ID
									btnLabel := "放入"
									if parsedBatch > 1 {
										btnLabel = fmt.Sprintf("连放%d管", parsedBatch)
									}
									components.Button(btnLabel, components.ButtonGhost).OnClick(func() {
										if parsedBatch > 1 {
											if _, err := w.PlaceReagentBatchInBox(cand.ID, box.ID, selSlot, parsedBatch); err != nil {
												w.Error = err.Error()
											} else {
												w.activeBoxID = activeBoxBefore
											}
										} else {
											if err := w.PlaceReagentInBoxSlot(cand.ID, box.ID, selSlot, false); err != nil {
												w.Error = err.Error()
											} else {
												w.activeBoxID = activeBoxBefore
												w.selectedBoxSlot = selSlot
											}
										}
										w.Invalidate()
									})
								})
								ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
							}
						})
					})
				})
			}
		}
	})

	// Card B: Sorted Box Manifest
	type manifestEntry struct {
		slot string
		item runs.PantryItem
	}
	var entries []manifestEntry
	seen := map[string]bool{}
	for r := 0; r < box.Rows; r++ {
		for col := 0; col < box.Cols; col++ {
			coord := FormatBoxSlot(r, col)
			it, ok := slotMap[coord]
			if !ok || seen[it.ID] {
				continue
			}
			seen[it.ID] = true
			entries = append(entries, manifestEntry{slot: coord, item: it})
		}
	}

	// Card B: Sorted Box Manifest (hairline-separated flat list)
	ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.HairlineDivider))
	ui.Column().Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), 0), style.Gap(t.Space(2))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
			ui.Text("盒内试剂清单").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Semibold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
			ui.Textf("%d 项", len(entries)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
		})
		if len(entries) == 0 {
			ui.Text("暂无已摆放试剂").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			return
		}
		ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*5.4)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(0)).Dividers(style.Rule{Width: 1, Color: tok.HairlineDivider}).Children(func() {
				for _, e := range entries {
					e := e
					meta := w.MetaForPantryItem(e.item)
					slotsDisp := FormatSlotList(ItemBoxSlots(meta))
					isCur := e.slot == selSlot || (occupied && item.ID == e.item.ID)
					rowBg := style.Transparent
					if isCur {
						rowBg = tok.SelectedRow
					}
					btn := ui.ButtonBase().Key("manifest-"+e.item.ID).Label("定位 "+e.item.Name).
						Style(style.Width(style.Fill), style.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), style.Radius(float32(tok.ControlRadius)), style.Background(rowBg), style.Hover(style.Background(tok.GhostHover))).
						OnClick(func() {
							w.selectedBoxSlot = e.slot
							w.Invalidate()
						})
					btn.Children(func() {
						effKey, effLbl := pantryEffectiveStatusKey(e.item, w.MetaForPantryItem(e.item), w.pantryAsOfTime())
						dotCol := boxLifecycleDotColor(tok, effKey)
						if w.boxColorByCategory {
							dotCol = theme.CategoricalColor(e.item.ID, t.Dark)
						}
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							ui.Text(slotsDisp).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.NoShrink(true))
							dotSz := float32(tok.Spacing8)
							ui.Box().Style(style.Width(dotSz), style.Height(dotSz), style.Radius(dotSz*0.5), style.Background(dotCol), style.NoShrink(true))
							ui.Text(e.item.Name).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Medium), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
							ui.Text(effLbl).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(boxStatusTextColor(tok, effKey)), style.NoShrink(true))
						})
					})
				}
			})
		})
	})
}

func (w *Workspace) looseReagentsForBox(box PantryBox) []runs.PantryItem {
	var matchingZone, other []runs.PantryItem
	for _, it := range w.Pantry.Items {
		meta := w.MetaForPantryItem(it)
		if meta.BoxID != "" {
			if _, exists := w.FindPantryBox(meta.BoxID); exists {
				continue
			}
		}
		zk, _, _ := pantryZoneCategory(it.Location)
		if zk == box.ZoneKey {
			matchingZone = append(matchingZone, it)
		} else {
			other = append(other, it)
		}
	}
	return append(matchingZone, other...)
}

func (w *Workspace) renderPantryBoxDialog() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	tok := theme.GetTokens(t)
	title := "新建储藏室收纳盒 / 离心管架"
	if w.boxEditingID != "" {
		title = "编辑收纳盒 · " + firstNonEmptyStr(w.boxDraft.Name, "配置")
	}
	if isMobileToolsLayout() {
		if !w.PantryBoxDialogOpen {
			return
		}
		ui.Overlay(func() {
			w.renderMobilePantryBoxPage(tok, title)
		})
		return
	}
	openSig := w.pool().Bool("pantry-box-dlg-open", &w.PantryBoxDialogOpen)
	if !w.PantryBoxDialogOpen {
		ui.Box().Key("pantry-box-dlg").Children(func() {
			components.Dialog(openSig, func(ui.Element) {})
		})
		return
	}

	ui.Box().Key("pantry-box-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			boxDlgW := float32(tok.Spacing48) * 14
			if vw := c.Size().Peek().Width; vw > 0 && vw < mobileBreakpointWidth {
				boxDlgW = vw - float32(tok.Spacing24)
			}
			panel.Label(title).Style(
				style.Width(boxDlgW),
				style.MaxWidth(boxDlgW),
				style.Padding(t.Space(4)),
				style.Radius(float32(tok.DialogRadius)),
				style.Background(tok.Surface),
				style.BorderWidth(1),
				style.BorderColor(tok.BorderStrong),
			).OverlayShortcut(0, ui.KeyEscape, func() {
				if w.boxConfirmDel {
					w.boxConfirmDel = false
					w.Invalidate()
					return
				}
				w.PantryBoxDialogOpen = false
				openSig.Set(false)
				w.boxConfirmDel = false
				w.boxDialogErr = ""
				w.Invalidate()
			})

			ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					ui.Icon(lucide.Grid3x3()).Style(style.Width(t.Space(4)), style.Height(t.Space(4)), style.TextColor(tok.Accent))
					ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
					if r, er := strconv.Atoi(strings.TrimSpace(w.boxDraftRowsStr)); er == nil {
						if col, ec := strconv.Atoi(strings.TrimSpace(w.boxDraftColsStr)); ec == nil && r > 0 && col > 0 {
							components.Badge(fmt.Sprintf("共 %d 孔位", r*col), components.BadgeAccent)
						}
					}
				})

				ui.Text("选择容器规格（贴纸与默认管型自动匹配）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				specs := AllPantryBoxSpecs()
				const cols = 2
				for i := 0; i < len(specs); i += cols {
					end := min(i+cols, len(specs))
					ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
						for _, sp := range specs[i:end] {
							sp := sp
							chosen := w.boxDraft.Kind == sp.Kind
							bg := tok.Elevated
							bd := tok.Border
							if chosen {
								bg = tok.AccentSoftBg
								bd = tok.Accent
							}
							tile := ui.ButtonBase().Key("box-spec-"+string(sp.Kind)).Label("选用 "+sp.Title).
								Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(bd)).
								OnClick(func() {
									w.selectBoxDraftPreset(sp.Kind)
									w.Invalidate()
								})
							tile.Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
									labsticker.RenderSticker(sp.StickerID, nil, labsticker.StickerOptions{
										TargetHeightDIP: 42,
										BorderDIP:       3.0,
									})
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(0))).Children(func() {
										ui.Text(sp.ShortTitle).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
										ui.Text(sp.TubeHint).
											Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
									})
								})
							})
						}
					})
				}

				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					ui.Column().Style(style.Grow(2), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						ui.Text("盒子名称 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						bindPantryTextBox(w, "box-draft-name", &w.boxDraft.Name, components.TextBoxOptions{Placeholder: "如 抗体冻存盒 #1 / qPCR 引物 96 孔盒"})
					})
					// UI-10: PCR 96-well box has fixed standard 8×12 dimensions; other boxes let user edit rows/cols freely.
					if w.boxDraft.Kind != BoxPCR96 {
						ui.Column().Style(style.Width(float32(tok.Spacing48)*2.0), style.Gap(t.Space(1))).Children(func() {
							ui.Text("行数 (2–12)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							rowsSig := w.pool().String("box-draft-rows", &w.boxDraftRowsStr)
							rowsEl := components.TextBox(rowsSig, components.TextBoxOptions{})
							rowsEl.Key("box-draft-rows")
							guardTextInputIME(rowsEl)
							rowsEl.OnChange(func() {
								if ui.Untrack(rowsEl.Composing) {
									return
								}
								w.boxDraftRowsStr = rowsSig.Peek()
							})
						})
						ui.Column().Style(style.Width(float32(tok.Spacing48)*2.0), style.Gap(t.Space(1))).Children(func() {
							ui.Text("列数 (2–12)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							colsSig := w.pool().String("box-draft-cols", &w.boxDraftColsStr)
							colsEl := components.TextBox(colsSig, components.TextBoxOptions{})
							colsEl.Key("box-draft-cols")
							guardTextInputIME(colsEl)
							colsEl.OnChange(func() {
								if ui.Untrack(colsEl.Composing) {
									return
								}
								w.boxDraftColsStr = colsSig.Peek()
							})
						})
					}
				})

				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.Gap(t.Space(2))).Children(func() {
					ui.Column().Style(style.Gap(t.Space(1))).Children(func() {
						ui.Text("所属温区货架").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						zones := []struct{ k, lbl string }{
							{"-196", "-196°C 液氮"},
							{"-80", "-80°C"},
							{"-20", "-20°C"},
							{"4C", "4°C"},
							{"ambient", "常温避光"},
						}
						ui.Row().Style(style.Wrap(true), style.Gap(t.Space(1))).Children(func() {
							for _, z := range zones {
								z := z
								variant := components.ButtonGhost
								if w.boxDraft.ZoneKey == z.k {
									variant = components.ButtonSecondary
								}
								components.Button(z.lbl, variant).OnClick(func() {
									w.boxDraft.ZoneKey = z.k
									w.Invalidate()
								})
							}
						})
					})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						ui.Text("架层补充位置").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						bindPantryTextBox(w, "box-draft-shelfpos", &w.boxDraft.ShelfPos, components.TextBoxOptions{Placeholder: "如 二层左 / 门架顶格"})
					})
				})
				if w.boxDraft.ZoneKey == "-196" {
					ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							ui.Text("液氮罐号").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							bindPantryTextBox(w, "box-draft-canister", &w.boxDraft.Canister, components.TextBoxOptions{Placeholder: "如 罐#1"})
						})
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							ui.Text("提桶 / 架位").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							bindPantryTextBox(w, "box-draft-rack", &w.boxDraft.Rack, components.TextBoxOptions{Placeholder: "如 T2-R3"})
						})
					})
				}

				if w.boxDialogErr != "" {
					ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.DangerBg), style.BorderWidth(1), style.BorderColor(tok.Danger)).Children(func() {
						ui.Text(w.boxDialogErr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
					})
				}

				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					if w.boxEditingID != "" {
						if !w.boxConfirmDel {
							components.Button("删除收纳盒", components.ButtonGhost).OnClick(func() {
								w.boxConfirmDel = true
								w.Invalidate()
							})
						} else {
							ui.Text("盒内试剂将退回货架，不会被删除：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
							components.Button("确认移除盒子", components.ButtonSecondary).OnClick(func() {
								_ = w.DeletePantryBox(w.boxEditingID)
								w.PantryBoxDialogOpen = false
								w.boxConfirmDel = false
								w.Invalidate()
							})
							components.Button("取消", components.ButtonGhost).Key("box-del-cancel").OnClick(func() {
								w.boxConfirmDel = false
								w.Invalidate()
							})
						}
					}
					ui.Spacer()
					components.Button("取消", components.ButtonSecondary).Key("box-dlg-cancel").OnClick(func() {
						w.PantryBoxDialogOpen = false
						openSig.Set(false)
						w.boxConfirmDel = false
						w.boxDialogErr = ""
						w.Invalidate()
					})
					components.Button("保存收纳盒", components.ButtonPrimary).Key("box-dlg-save").OnClick(func() {
						_ = w.SavePantryBoxDialog()
						if !w.PantryBoxDialogOpen {
							openSig.Set(false)
						}
						w.Invalidate()
					})
				})
			})
		})
	})
}

func (w *Workspace) renderMobilePantryBoxPage(tok theme.Tokens, title string) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	sa := c.SafeArea().Peek()
	topSafe, rightSafe, bottomSafe, leftSafe := sa.Top, sa.Right, sa.Bottom, sa.Left
	ui.Column().Key("mb-box-root").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas)).Modal().OverlayShortcut(0, ui.KeyEscape, func() {
		if w.boxConfirmDel {
			w.boxConfirmDel = false
			w.Invalidate()
			return
		}
		w.PantryBoxDialogOpen = false
		w.boxConfirmDel = false
		w.boxDialogErr = ""
		w.Invalidate()
	}).Children(func() {
		// Full-Screen Form Navigation Bar: Cancel | Title | Save
		ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
			components.Button("取消", components.ButtonGhost).Key("mb-box-dlg-cancel").Style(style.NoShrink(true)).OnClick(func() {
				w.PantryBoxDialogOpen = false
				w.boxConfirmDel = false
				w.boxDialogErr = ""
				w.Invalidate()
			})
			ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			components.Button("保存收纳盒", components.ButtonPrimary).Key("mb-box-dlg-save").Style(style.NoShrink(true)).OnClick(func() {
				_ = w.SavePantryBoxDialog()
				w.Invalidate()
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

		// Clipped Single-Column Scroll Body
		ui.ScrollView().Key("mb-box-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					ui.Text("选择容器规格（贴纸与默认管型自动匹配）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
					if r, er := strconv.Atoi(strings.TrimSpace(w.boxDraftRowsStr)); er == nil {
						if col, ec := strconv.Atoi(strings.TrimSpace(w.boxDraftColsStr)); ec == nil && r > 0 && col > 0 {
							components.Badge(fmt.Sprintf("共 %d 孔位", r*col), components.BadgeAccent)
						}
					}
				})
				specs := AllPantryBoxSpecs()
				const cols = 2
				for i := 0; i < len(specs); i += cols {
					end := min(i+cols, len(specs))
					ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
						for _, sp := range specs[i:end] {
							sp := sp
							chosen := w.boxDraft.Kind == sp.Kind
							bg, bd := tok.Elevated, tok.Border
							if chosen {
								bg, bd = tok.AccentSoftBg, tok.Accent
							}
							tile := ui.ButtonBase().Key("mb-box-spec-"+string(sp.Kind)).Label("选用 "+sp.Title).
								Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(bd)).
								OnClick(func() {
									w.selectBoxDraftPreset(sp.Kind)
									w.Invalidate()
								})
							tile.Children(func() {
								ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
									labsticker.RenderSticker(sp.StickerID, nil, labsticker.StickerOptions{
										TargetHeightDIP: 36,
										BorderDIP:       3.0,
									})
									ui.Text(sp.ShortTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
									ui.Text(sp.TubeHint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
								})
							})
						}
					})
				}

				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					ui.Text("盒子名称 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					bindPantryTextBox(w, "box-draft-name", &w.boxDraft.Name, components.TextBoxOptions{Placeholder: "如 抗体冻存盒 #1 / qPCR 引物 96 孔盒"}).Style(style.Width(style.Fill))
				})

				if w.boxDraft.Kind != BoxPCR96 {
					ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
						ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							ui.Text("行数 (2–12)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							rowsSig := w.pool().String("box-draft-rows", &w.boxDraftRowsStr)
							rowsBox := components.TextBox(rowsSig, components.TextBoxOptions{})
							rowsBox.Key("mb-box-draft-rows")
							guardTextInputIME(rowsBox)
							rowsBox.Style(style.Width(style.Fill)).OnChange(func() {
								if ui.Untrack(rowsBox.Composing) {
									return
								}
								w.boxDraftRowsStr = rowsSig.Peek()
								w.Invalidate()
							})
						})
						ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							ui.Text("列数 (2–12)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							colsSig := w.pool().String("box-draft-cols", &w.boxDraftColsStr)
							colsBox := components.TextBox(colsSig, components.TextBoxOptions{})
							colsBox.Key("mb-box-draft-cols")
							guardTextInputIME(colsBox)
							colsBox.Style(style.Width(style.Fill)).OnChange(func() {
								if ui.Untrack(colsBox.Composing) {
									return
								}
								w.boxDraftColsStr = colsSig.Peek()
								w.Invalidate()
							})
						})
					})
				}

				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					ui.Text("所属温区货架").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					zones := []struct{ k, lbl string }{
						{"-196", "-196°C 液氮"},
						{"-80", "-80°C"},
						{"-20", "-20°C"},
						{"4C", "4°C"},
						{"ambient", "常温避光"},
					}
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2))).Children(func() {
						for _, z := range zones {
							z := z
							variant := components.ButtonGhost
							if w.boxDraft.ZoneKey == z.k {
								variant = components.ButtonSecondary
							}
							components.Button(z.lbl, variant).OnClick(func() {
								w.boxDraft.ZoneKey = z.k
								w.Invalidate()
							})
						}
					})
				})
				if w.boxDraft.ZoneKey == "-196" {
					ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
						ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							ui.Text("液氮罐号").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							bindPantryTextBox(w, "box-draft-canister", &w.boxDraft.Canister, components.TextBoxOptions{Placeholder: "如 罐#1"}).Style(style.Width(style.Fill))
						})
						ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							ui.Text("提桶 / 架位").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							bindPantryTextBox(w, "box-draft-rack", &w.boxDraft.Rack, components.TextBoxOptions{Placeholder: "如 T2-R3"}).Style(style.Width(style.Fill))
						})
					})
				}

				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					ui.Text("架层补充位置").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					bindPantryTextBox(w, "box-draft-shelfpos", &w.boxDraft.ShelfPos, components.TextBoxOptions{Placeholder: "如 二层左 / 门架顶格"}).Style(style.Width(style.Fill))
				})

				if w.boxDialogErr != "" {
					ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.DangerBg), style.BorderWidth(1), style.BorderColor(tok.Danger)).Children(func() {
						ui.Text(w.boxDialogErr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
					})
				}

				if w.boxEditingID != "" {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(2)), style.Padding(t.Space(2), 0, 0, 0)).Children(func() {
						if !w.boxConfirmDel {
							components.Button("删除收纳盒", components.ButtonGhost).OnClick(func() {
								w.boxConfirmDel = true
								w.Invalidate()
							})
						} else {
							ui.Text("盒内试剂将退回货架：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
							components.Button("确认移除盒子", components.ButtonSecondary).OnClick(func() {
								_ = w.DeletePantryBox(w.boxEditingID)
								w.PantryBoxDialogOpen = false
								w.boxConfirmDel = false
								w.Invalidate()
							})
							components.Button("取消", components.ButtonGhost).Key("mb-box-del-cancel").OnClick(func() {
								w.boxConfirmDel = false
								w.Invalidate()
							})
						}
					})
				}
			})
		})
	})
}

func detailStatusTone(status string) components.BadgeVariant {
	switch status {
	case "near_expiry", "low":
		return components.BadgeWarning
	case "expired", "exhausted":
		return components.BadgeDanger
	case "opened":
		return components.BadgeAccent
	default:
		return components.BadgeSuccess
	}
}

func boxStatusTextColor(tok theme.Tokens, status string) style.Color {
	switch status {
	case "near_expiry", "low":
		return tok.WarningText
	case "expired", "exhausted":
		return tok.DangerText
	default:
		return tok.TextMuted
	}
}

// formatBoxSlotCatalogLot formats CatalogNo and LotNo safely without stripping
// characters like a leading 'L' (e.g. "L-7601-C") that strings.Trim would drop.
func formatBoxSlotCatalogLot(catalogNo, lotNo string) string {
	cat := strings.TrimSpace(catalogNo)
	lot := strings.TrimSpace(lotNo)
	switch {
	case cat != "" && lot != "":
		return cat + " · Lot " + lot
	case cat != "":
		return cat
	case lot != "":
		return "Lot " + lot
	default:
		return ""
	}
}

// formatBoxSlotBioSummary formats biosample passage, concentration, and cryo medium
// for direct display on Cryobox slot cards.
func formatBoxSlotBioSummary(meta PantryItemMeta) string {
	var parts []string
	if p := strings.TrimSpace(meta.Passage); p != "" {
		parts = append(parts, "代次 "+p)
	}
	if conc := normalizeDisplayMicroUnits(strings.TrimSpace(meta.Concentration)); conc != "" {
		parts = append(parts, conc)
	}
	if cm := strings.TrimSpace(meta.CryoMedium); cm != "" {
		parts = append(parts, cm)
	}
	return strings.Join(parts, " · ")
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(strings.TrimSpace(s))
	if maxLen <= 0 || len(r) <= maxLen {
		return string(r)
	}
	return string(r[:maxLen]) + "…"
}
