package tools

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/theme"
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
	ZoneKey  string        `json:"zoneKey"`            // "-80" | "-20" | "4C" | "ambient"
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

// FormatBoxLocation formats a canonical display location string when a reagent lives in a box.
func FormatBoxLocation(zoneKey, boxName, slot string) string {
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
			return FormatBoxLocation(box.ZoneKey, box.Name, slotDisp)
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
				hay := strings.ToLower(strings.Join([]string{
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
				}, " "))
				if strings.Contains(hay, q) {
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
	if norm := NormalizeBoxSlot(selectSlot); norm != "" {
		w.selectedBoxSlot = norm
		return
	}
	slotMap := w.BoxSlotMap(box)
	for r := 0; r < box.Rows; r++ {
		for c := 0; c < box.Cols; c++ {
			coord := FormatBoxSlot(r, c)
			if _, occupied := slotMap[coord]; occupied {
				w.selectedBoxSlot = coord
				return
			}
		}
	}
	w.selectedBoxSlot = "A1"
}

// ClosePantryBox returns from a box interior view back up to Level 1 shelves.
func (w *Workspace) ClosePantryBox() {
	w.activeBoxID = ""
	w.selectedBoxSlot = ""
	w.boxMoveItemID = ""
	w.boxMoveFromSlot = ""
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
			w.OpenPantryBox(meta.BoxID, sel)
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
		ShelfPos: strings.TrimSpace(w.boxDraft.ShelfPos),
		Rows:     rows,
		Cols:     cols,
		Notes:    strings.TrimSpace(w.boxDraft.Notes),
	}
	prevBoxes := append([]PantryBox(nil), w.PantryBoxes...)
	if box.ID == "" {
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
	w.PantryBoxDialogOpen = false
	w.boxDialogErr = ""
	w.boxConfirmDel = false
	w.Status = "已保存收纳盒：" + box.Name
	return true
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
	w.syncPantryLocationRecord(item, FormatBoxLocation(box.ZoneKey, box.Name, FormatSlotList(nextSlots)))
	w.selectedBoxSlot = norm
	w.Error = ""
	w.Status = fmt.Sprintf("已将「%s」放入 %s · %s", item.Name, box.Name, norm)
	return nil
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
	w.syncPantryLocationRecord(item, FormatBoxLocation(box.ZoneKey, box.Name, FormatSlotList(stripSlots)))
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
	w.syncPantryLocationRecord(item, FormatBoxLocation(box.ZoneKey, box.Name, FormatSlotList(ItemBoxSlots(meta))))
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
		w.syncPantryLocationRecord(item, FormatBoxLocation(box.ZoneKey, box.Name, FormatSlotList(kept)))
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
	if err == nil {
		for i := range w.Pantry.Items {
			if w.Pantry.Items[i].ID == updated.ID {
				w.Pantry.Items[i] = updated
				break
			}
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
	w.PantryLocation = FormatBoxLocation(box.ZoneKey, box.Name, norm)
	itemType := "reagent"
	sampleKind := ""
	if box.Kind == BoxCryo9x9 || box.Kind == BoxCryo10x10 || box.ZoneKey == "-80" {
		// UI-12: Cryo boxes primarily store frozen cells, bacterial strains, plasmids, or tissue samples.
		itemType = "biosample"
		sampleKind = "细胞株"
	}
	w.pantryDraftMeta = PantryItemMeta{
		ItemType:   itemType,
		SampleKind: sampleKind,
		FrozenOn:   time.Now().Format("2006-01-02"),
		VesselID:   spec.DefaultTubeVessel,
		BoxID:      box.ID,
		BoxSlot:    norm,
	}
	w.pantryStatusIdx = 0
	w.pantryPickerOpen = false
	w.pantryConfirmDel = false
	w.pantryDialogErr = ""
	w.PantryDialogOpen = true
}

func boxSlotSearchMatches(query string, box PantryBox, slotMap map[string]runs.PantryItem, w *Workspace) map[string]bool {
	out := map[string]bool{}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return out
	}
	for coord, it := range slotMap {
		meta := w.MetaForPantryItem(it)
		hay := strings.ToLower(strings.Join([]string{
			coord,
			it.Name,
			pantryItemStatus(it),
			meta.CatalogNo,
			meta.LotNo,
			meta.VolumeNote,
			meta.Notes,
			box.Name,
		}, " "))
		if strings.Contains(hay, q) {
			out[coord] = true
		}
	}
	return out
}

func renderPantryBoxInteriorView(w *Workspace, tok theme.Tokens, box PantryBox) {
	c := ui.Current()
	t := c.Theme()
	spec := LookupPantryBoxSpec(box.Kind)
	slotMap := w.BoxSlotMap(box)
	occupied, uniqueCnt, alertCnt, _ := w.BoxStats(box, "")
	totalSlots := box.Rows * box.Cols
	if w.selectedBoxSlot == "" {
		w.selectedBoxSlot = "A1"
	} else if _, _, ok := ParseBoxSlot(w.selectedBoxSlot, box.Rows, box.Cols); !ok {
		w.selectedBoxSlot = "A1"
	}

	// 1. Breadcrumb Header
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
		if components.Button("← 返回货架", components.ButtonSecondary).Clicked() {
			w.ClosePantryBox()
			return
		}
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(ZoneDisplayPrefix(box.ZoneKey)+" /").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(box.Name).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
			components.Badge(fmt.Sprintf("%s · %d×%d", spec.ShortTitle, box.Rows, box.Cols), components.BadgeOptions{Tone: components.BadgeNeutral})
			occTone := components.BadgeAccent
			if alertCnt > 0 {
				occTone = components.BadgeWarning
			}
			components.Badge(fmt.Sprintf("已放 %d 管 / %d/%d 孔", uniqueCnt, occupied, totalSlots), components.BadgeOptions{Tone: occTone})
		})
		if components.Button("编辑盒子", components.ButtonGhost).Clicked() {
			w.OpenEditBoxDialog(box)
		}
		if components.Button("+ 在空位新增试剂", components.ButtonPrimary).Clicked() {
			targetSlot := w.selectedBoxSlot
			if _, taken := slotMap[targetSlot]; taken {
				targetSlot = w.FirstEmptyBoxSlot(box)
			}
			w.OpenNewPantryDialogInBox(box, targetSlot)
		}
	})

	// 2. Quick Box Switcher Strip
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(w.PantryBoxes) > 1 {
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("切换收纳盒：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			for _, bx := range w.PantryBoxes {
				bx := bx
				active := bx.ID == box.ID
				variant := components.ButtonGhost
				if active {
					variant = components.ButtonToolbar
				}
				if components.Button(bx.Name, variant).Clicked() && !active {
					w.OpenPantryBox(bx.ID, "")
				}
			}
		})
	}

	// 3. Inline Search + Move Banner
	// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
		// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 5.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(float32(tok.Spacing48) * 5.6)).Children(func() {
			components.TextBox(&w.pantrySearch, components.TextBoxOptions{
				LeadingIcon: lucide.Search(),
			}).Placeholder("搜盒内试剂、货号、批号或孔位…")
		})
		if strings.TrimSpace(w.pantrySearch) != "" {
			if components.Button("清除高亮", components.ButtonGhost).Clicked() {
				w.pantrySearch = ""
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if w.boxMoveItemID != "" {
			moveLabel := "请选择空孔位"
			if it, ok := findPantryItemByID(w.Pantry.Items, w.boxMoveItemID); ok {
				moveLabel = fmt.Sprintf("移动模式：请点击左侧空孔位将「%s」从 %s 移入", it.Name, w.boxMoveFromSlot)
			}
			components.Badge(moveLabel, components.BadgeOptions{Tone: components.BadgeAccent})
			if components.Button("取消移动", components.ButtonSecondary).Clicked() {
				w.boxMoveItemID = ""
				w.boxMoveFromSlot = ""
			}
		} else {
			ui.Spacer()
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(spec.TubeHint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
		}
	})

	// 4. Two-Column Spatial Grid (Left) + Inspector & Sorted Manifest (Right) — stacked vertically on narrow screens
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if isMobileToolsLayout() {
		// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(3))).Children(func() {
			renderBoxSlotGrid(w, tok, box, spec, slotMap)
			renderBoxInspectorPanel(w, tok, box, spec, slotMap)
		})
		return
	}
	// TODO(mygo 1.0): .Gap(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(4)), style.Align(style.Start)).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(2))).Children(func() {
			renderBoxSlotGrid(w, tok, box, spec, slotMap)
		})
		// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 6.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(float32(tok.Spacing48)*6.4), style.NoShrink(true), style.Gap(t.Space(3))).Children(func() {
			renderBoxInspectorPanel(w, tok, box, spec, slotMap)
		})
	})
}

type mobileBoxSheetKey struct{ w *Workspace }
type mobileBoxZoomKey struct{ w *Workspace }
type mobileLastBoxKey struct{ w *Workspace }

func renderMobilePantryBoxSheet(w *Workspace, tok theme.Tokens) {
	c := ui.Current()
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	boxSheetOpen := ui.Local(c.Root(), mobileBoxSheetKey{w}, func() bool { return false })
	boxZoom := ui.Local(c.Root(), mobileBoxZoomKey{w}, func() mobile.ZoomState { return mobile.ZoomState{Scale: 1} })
	lastBoxID := ui.Local(c.Root(), mobileLastBoxKey{w}, func() string { return "" })

	if w.activeBoxID != "" && *lastBoxID != w.activeBoxID {
		*boxSheetOpen = true
		boxZoom.Reset()
		*lastBoxID = w.activeBoxID
	} else if !*boxSheetOpen && w.activeBoxID != "" && *lastActiveOrEmpty(lastBoxID) == w.activeBoxID {
		w.ClosePantryBox()
		*lastBoxID = ""
	} else if w.activeBoxID == "" {
		*boxSheetOpen = false
		*lastBoxID = ""
	}

	box, hasBox := w.FindPantryBox(w.activeBoxID)
	label := "冻存盒孔位"
	if hasBox {
		label = box.Name
	}

	mobile.Sheet(boxSheetOpen, mobile.SheetOptions{
		Detents: []float32{0.94},
		Label:   label,
	}, func() {
		if !hasBox {
			*boxSheetOpen = false
			return
		}
		t := c.Theme()
		// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
		_, winH := c.Size()
		// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
		_, _, bottomSafe, _ := c.SafeArea()
		sheetBodyH := winH*0.94 - float32(tok.Spacing24) - bottomSafe
		if sheetBodyH < float32(tok.Spacing48)*6 {
			sheetBodyH = float32(tok.Spacing48) * 6
		}
		spec := LookupPantryBoxSpec(box.Kind)
		slotMap := w.BoxSlotMap(box)
		occupied, uniqueCnt, alertCnt, _ := w.BoxStats(box, "")
		totalSlots := box.Rows * box.Cols
		if w.selectedBoxSlot == "" {
			w.selectedBoxSlot = "A1"
		} else if _, _, ok := ParseBoxSlot(w.selectedBoxSlot, box.Rows, box.Cols); !ok {
			w.selectedBoxSlot = "A1"
		}
		if boxZoom.Scale == 0 {
			boxZoom.Scale = 1
		}

		// TODO(mygo 1.0): .Height(sheetBodyH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Height(sheetBodyH), style.Padding(t.Space(3)), style.Gap(t.Space(2))).Children(func() {
			// Sheet Header
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(0))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(box.Name).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%s · %d×%d · 已放 %d 管 (%d/%d 孔)", ZoneDisplayPrefix(box.ZoneKey), box.Rows, box.Cols, uniqueCnt, occupied, totalSlots).
						Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				})
				if alertCnt > 0 {
					components.Badge(fmt.Sprintf("含 %d 临期", alertCnt), components.BadgeOptions{Tone: components.BadgeWarning})
				}
				if components.IconButton(lucide.ZoomOut(), "缩小冻存盒", components.IconButtonCompact).Clicked() {
					boxZoom.Scale = max(1, boxZoom.Scale-0.5)
				}
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%.0f%%", boxZoom.Scale*100).
					Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
				if components.IconButton(lucide.ZoomIn(), "放大冻存盒", components.IconButtonCompact).Clicked() {
					boxZoom.Scale = min(4, boxZoom.Scale+0.5)
				}
				if components.Button("重置", components.ButtonGhost).Clicked() {
					boxZoom.Reset()
				}
				if components.Button("关闭", components.ButtonPrimary).MinHeight(float32(tok.ButtonHeight)).Clicked() {
					mygo.Haptics.Light()
					*boxSheetOpen = false
					w.ClosePantryBox()
					*lastBoxID = ""
				}
			})

			// Quick search + move mode status inside box
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
				ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					components.TextBox(&w.pantrySearch, components.TextBoxOptions{
						LeadingIcon: lucide.Search(),
					}).Placeholder("搜盒内试剂、货号或孔位…")
				})
				if w.boxMoveItemID != "" {
					if components.Button("取消移动", components.ButtonSecondary).Clicked() {
						w.boxMoveItemID = ""
						w.boxMoveFromSlot = ""
					}
				}
			})

			// Pinch-zoomable 9x9 (or custom) box slot grid
			// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			zoomFrame := ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Canvas), style.BorderWidth(1), style.BorderColor(tok.Border), style.Overflow(style.Clip))
			zoomFrame.Children(func() {
				mobile.Zoomable(boxZoom, mobile.ZoomOptions{
					Min:       1,
					Max:       4,
					DoubleTap: 2.2,
				}, func() {
					// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(t.Space(2))).Children(func() {
						renderBoxSlotGrid(w, tok, box, spec, slotMap)
					})
				}).Fill()
			})

			// Selected slot inspector card (thumb-friendly actions >= 48dp)
			selSlot := w.selectedBoxSlot
			item, isOcc := slotMap[selSlot]
			// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					components.Badge("孔位 "+selSlot, components.BadgeOptions{Tone: components.BadgeAccent})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if isOcc {
						components.Badge(pantryItemStatus(item), components.BadgeOptions{Tone: detailStatusTone(item.Status)})
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(item.Name).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					} else {
						components.Badge("空孔位", components.BadgeOptions{Tone: components.BadgeNeutral})
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("点击任意孔位查看或放入试剂").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					}
				})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2))).Children(func() {
					if isOcc {
						if components.Button("查看档案", components.ButtonPrimary).MinHeight(float32(tok.Spacing48)).Clicked() {
							w.OpenPantryDetail(item)
						}
						if components.Button("移至其他孔位", components.ButtonSecondary).MinHeight(float32(tok.Spacing48)).Clicked() {
							w.boxMoveItemID = item.ID
							w.boxMoveFromSlot = selSlot
						}
						if components.Button("移出本盒", components.ButtonGhost).MinHeight(float32(tok.Spacing48)).Clicked() {
							_ = w.RemoveReagentFromBox(item.ID)
						}
					} else {
						if components.Button("+ 在 "+selSlot+" 新建试剂", components.ButtonPrimary).MinHeight(float32(tok.Spacing48)).Clicked() {
							w.OpenNewPantryDialogInBox(box, selSlot)
						}
						if loose := w.looseReagentsForBox(box); len(loose) > 0 {
							firstLoose := loose[0]
							if components.Button("放入 "+truncateRunes(firstLoose.Name, 8), components.ButtonSecondary).MinHeight(float32(tok.Spacing48)).Clicked() {
								if err := w.PlaceReagentInBoxSlot(firstLoose.ID, box.ID, selSlot, false); err != nil {
									w.Error = err.Error()
								} else {
									mygo.Haptics.Success()
								}
							}
						}
					}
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
	t := c.Theme()
	dark := t.Dark
	matches := boxSlotSearchMatches(w.pantrySearch, box, slotMap, w)
	hasQuery := strings.TrimSpace(w.pantrySearch) != ""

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

	// TODO(mygo 1.0): .Padding(gridPad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.BorderStrong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .InsetShadow(tok.Text.Alpha(0.05)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(gridPad), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.BorderStrong), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: tok.Text.Alpha(0.05), Inset: true}), style.Gap(t.Space(1))).Children(func() {
		// Column numbers header (1..Cols)
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
			// TODO(mygo 1.0): .Width(rowAxisW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(rowAxisW))
			for col := 0; col < box.Cols; col++ {
				ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(strconv.Itoa(col+1)).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				})
			}
		})

		// Spatial grid rows (A..rows)
		for row := 0; row < box.Rows; row++ {
			rowLabel := fmt.Sprintf("%c", 'A'+row)
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Stretch), style.Gap(t.Space(1))).Children(func() {
				// TODO(mygo 1.0): .Width(rowAxisW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(rowAxisW), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(rowLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
				})
				for col := 0; col < box.Cols; col++ {
					coord := FormatBoxSlot(row, col)
					item, occupied := slotMap[coord]
					selected := coord == w.selectedBoxSlot
					isMatch := matches[coord]

					bg := tok.Surface.Alpha(0.75)
					border := tok.Border
					var borderW float32 = 1

					if occupied {
						capCol := theme.CategoricalColor(item.ID, dark)
						if item.Status == "exhausted" {
							bg = tok.Surface
						} else {
							bg = capCol.Alpha(0.14)
							if dark {
								bg = capCol.Alpha(0.20)
							}
						}
						border = capCol.Alpha(0.45)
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

					// TODO(mygo 1.0): .MinHeight(cellMinH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(cellRadius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					cellBtn := ui.ButtonBase().Key("box-slot-"+box.ID+"-"+coord).
						Label("孔位 "+coord).
						Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.MinHeight(cellMinH), style.Padding(t.Space(1), t.Space(0)), style.Radius(cellRadius), style.Align(style.Center), style.Justify(style.Center)).
						OnClick(func() {
							if w.boxMoveItemID != "" && !occupied {
								if err := w.MoveReagentSlot(w.boxMoveItemID, box.ID, w.boxMoveFromSlot, coord); err != nil {
									w.Error = err.Error()
								}
								return
							}
							w.selectedBoxSlot = coord
						})

					targetBorder := border
					targetBg := bg
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if cellBtn.Hovered() && !selected {
						targetBorder = tok.Accent.Alpha(0.75)
						targetBg = bg.Mix(tok.Accent, 0.04)
					}
					// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
					cellBtn.Background(cellBtn.AnimateColor("cell-bg", targetBg, theme.MotionSnappy)).
						Border(borderW, cellBtn.AnimateColor("cell-bdr", targetBorder, theme.MotionSnappy))

					cellBtn.Children(func() {
						renderBoxCellContent(tok, box, spec, coord, item, occupied, selected, isMatch, dark)
					})

					// TODO(mygo 1.0): DoubleClicked() is gone: use .OnPointer and the event's click count
					if cellBtn.DoubleClicked() {
						// UI-12: Double-clicking an empty slot immediately creates a new reagent in that slot;
						// double-clicking an occupied slot opens its detail dialog.
						w.selectedBoxSlot = coord
						if occupied {
							w.OpenPantryDetail(item)
						} else {
							w.OpenNewPantryDialogInBox(box, coord)
						}
					}

					if occupied {
						tip := fmt.Sprintf("%s · %s · %s · 双击查看详情", coord, item.Name, pantryItemStatus(item))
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
				}
			})
		}

		// Compact bottom legend
		// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(3)), style.Padding(t.Space(2), t.Space(1), t.Space(0), t.Space(1))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("图例：").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
				dotSz := float32(tok.Spacing12)
				// TODO(mygo 1.0): .Radius(dotSz * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(dotSz, dotSz).Style(style.Radius(dotSz*0.5), style.Background(tok.Accent))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("在库试剂管（按试剂配色）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
				dotSz := float32(tok.Spacing12)
				// TODO(mygo 1.0): .Radius(dotSz * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Warning) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(dotSz, dotSz).Style(style.Radius(dotSz*0.5), style.Background(tok.Warning))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("临期/过期警戒").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
				dotSz := float32(tok.Spacing12)
				// TODO(mygo 1.0): .Radius(dotSz * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.BorderStrong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Size(dotSz, dotSz).Style(style.Radius(dotSz*0.5), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.BorderStrong))
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("空孔位（点选后在右侧快捷放入）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			})
		})
	})
}

func renderBoxCellContent(

	tok theme.Tokens,
	box PantryBox,
	spec PantryBoxSpec,
	coord string,
	item runs.PantryItem,
	occupied, selected, isMatch, dark bool,
) {
	c := ui.Current()
	t := c.Theme()
	if !occupied {
		coordColor := tok.TextMuted.Alpha(0.75)
		if selected {
			coordColor = tok.Accent
		}
		// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(0))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(coordColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(coord).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(coordColor))
		})
		return
	}

	capCol := theme.CategoricalColor(item.ID, dark)
	if item.Status == "exhausted" {
		capCol = tok.TextMuted.Alpha(0.55)
	}
	ringColor := tok.Surface
	if item.Status == "near_expiry" {
		ringColor = tok.Warning
	} else if item.Status == "expired" {
		ringColor = tok.Danger
	} else if isMatch || selected {
		ringColor = tok.Accent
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if isMobileToolsLayout() && box.Cols > 5 {
		dotSz := float32(tok.Spacing12)
		// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(t.Space(0))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(coord).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted), style.SingleLine(true))
			// TODO(mygo 1.0): .Radius(dotSz * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(capCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(t.Space(0) + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(dotSz, dotSz).Style(style.Radius(dotSz*0.5), style.Background(capCol), style.BorderWidth(t.Space(0)+1), style.BorderColor(ringColor))
		})
		return
	}
	// TODO(mygo 1.0): .Padding(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(0), t.Space(1)), style.Align(style.Center), style.Gap(t.Space(0))).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(t.Space(1))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(coord).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.FontWeight(style.Bold), style.TextColor(tok.TextMuted))
			// TODO(mygo 1.0): .Radius(capSz * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(capCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(t.Space(0) + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Size(capSz, capSz).Style(style.Radius(capSz*0.5), style.Background(capCol), style.BorderWidth(t.Space(0)+1), style.BorderColor(ringColor))
		})
		if box.Cols <= 5 {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(item.Name).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
			if box.Cols <= 4 {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(boxStatusTextColor(tok, item.Status)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(pantryItemStatus(item)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(boxStatusTextColor(tok, item.Status)))
			}
		} else if box.Cols <= 10 {
			shortLabel := truncateRunes(item.Name, 5)
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(shortLabel).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
		} else {
			// Compact 96-well PCR grid: clear single initial or strip badge + cap dot above
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(truncateRunes(item.Name, 3)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.Text), style.SingleLine(true), style.MinWidth(0))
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
	t := c.Theme()
	selSlot := w.selectedBoxSlot
	item, occupied := slotMap[selSlot]

	// Card A: Selected Coordinate Inspector
	// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(2))).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
			components.Badge("孔位 "+selSlot, components.BadgeOptions{Tone: components.BadgeAccent})
			if occupied {
				components.Badge(pantryItemStatus(item), components.BadgeOptions{Tone: detailStatusTone(item.Status)})
			} else {
				components.Badge("空孔位", components.BadgeOptions{Tone: components.BadgeNeutral})
			}
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if occupied {
				// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(lucide.FlaskConical()).Size(t.Space(4), t.Space(4)).Style(style.TextColor(tok.Accent))
			}
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if occupied {
			meta := w.MetaForPantryItem(item)
			allSlots := ItemBoxSlots(meta)
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Start), style.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Padding(t.Space(1)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border)).Children(func() {
					labsticker.RenderSticker(meta.VesselID, w.loadCustomStickerImage(meta.CustomStickerRel), labsticker.StickerOptions{
						TargetHeightDIP: 52,
						BorderDIP:       3.5,
						Exhausted:       item.Status == "exhausted",
					})
				})
				// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(0))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(item.Name).Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
					if meta.CatalogNo != "" || meta.LotNo != "" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(strings.Trim(meta.CatalogNo+" · Lot "+meta.LotNo, " ·Lot")).
							Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					}
					if item.ExpiresOn != "" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("效期 "+item.ExpiresOn).Style(style.FontSize(float32(tok.TextMeta)), style.FontFeatures("tnum"), style.TextColor(tok.TextMuted))
					}
					if len(allSlots) > 1 {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(strings.Join(linkNotes, " · ")).
							Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					}
				})
			})

			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2))).Children(func() {
				if components.Button("查看档案与说明书", components.ButtonPrimary).Clicked() {
					w.OpenPantryDetail(item)
				}
				if components.Button("移至其他孔位", components.ButtonSecondary).Clicked() {
					w.boxMoveItemID = item.ID
					w.boxMoveFromSlot = selSlot
				}
				if len(allSlots) > 1 {
					if components.Button("释放此孔", components.ButtonGhost).Clicked() {
						_ = w.RemoveSlotFromReagent(item.ID, selSlot)
					}
				} else {
					if components.Button("移出本盒", components.ButtonGhost).Clicked() {
						_ = w.RemoveReagentFromBox(item.ID)
					}
				}
			})
		} else {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("当前选中空孔位 %s，可以直接新增管/试剂，或从货架未入盒试剂快速放进来。", selSlot).
				Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))

			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2))).Children(func() {
				if components.Button("+ 在 "+selSlot+" 新建试剂", components.ButtonPrimary).Clicked() {
					w.OpenNewPantryDialogInBox(box, selSlot)
				}
				if box.Kind == BoxPCR96 {
					rIdx, _, valid := ParseBoxSlot(selSlot, box.Rows, box.Cols)
					if valid && box.Cols >= 8 {
						// Quick helper if there's a loose PCR strip or any loose reagent in -20°C
						if loose := w.looseReagentsForBox(box); len(loose) > 0 {
							firstLoose := loose[0]
							if components.Button(fmt.Sprintf("整排放入 %s", truncateRunes(firstLoose.Name, 6)), components.ButtonSecondary).Clicked() {
								if err := w.PlaceReagentInPCRStrip(firstLoose.ID, box.ID, rIdx); err != nil {
									w.Error = err.Error()
								}
							}
						}
					}
				}
			})

			loose := w.looseReagentsForBox(box)
			if len(loose) > 0 {
				ui.Divider()
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("从货架快速放入 "+selSlot+"：").Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text))
				limit := min(5, len(loose))
				for _, cand := range loose[:limit] {
					cand := cand
					// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Key("loose-"+cand.ID).Style(style.Width(style.Fill), style.Padding(t.Space(1), t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.Elevated), style.BorderWidth(1), style.BorderColor(tok.Border), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(cand.Name).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
						if components.Button("放入", components.ButtonGhost).Clicked() {
							if err := w.PlaceReagentInBoxSlot(cand.ID, box.ID, selSlot, false); err != nil {
								w.Error = err.Error()
							}
						}
					})
				}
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

	// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(3)), style.Radius(float32(tok.PanelRadius)), style.Background(tok.Surface), style.BorderWidth(1), style.BorderColor(tok.Border), style.Gap(t.Space(2))).Children(func() {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("盒内试剂清单").Style(style.FontSize(float32(tok.TextBody)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
			components.Badge(fmt.Sprintf("%d 项", len(entries)), components.BadgeOptions{Tone: components.BadgeNeutral})
		})
		if len(entries) == 0 {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("盒内暂无已摆放的试剂，点击左侧任意空孔位放入。").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
			return
		}
		// TODO(mygo 1.0): .MaxHeight(float32(tok.Spacing48) * 5.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(float32(tok.Spacing48)*5.4)).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
				for _, e := range entries {
					e := e
					meta := w.MetaForPantryItem(e.item)
					slotsDisp := FormatSlotList(ItemBoxSlots(meta))
					isCur := e.slot == selSlot || (occupied && item.ID == e.item.ID)
					rowBg := tok.Elevated
					rowBorder := tok.Border
					if isCur {
						rowBg = tok.AccentSoftBg
						rowBorder = tok.Accent
					}
					// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(rowBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(rowBorder) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					btn := ui.ButtonBase().Key("manifest-"+e.item.ID).Label("定位 "+e.item.Name).
						Style(style.Width(style.Fill), style.Padding(t.Space(1), t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(rowBg), style.BorderWidth(1), style.BorderColor(rowBorder)).
						OnClick(func() {
							w.selectedBoxSlot = e.slot
						})
					btn.Children(func() {
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
							components.Badge(slotsDisp, components.BadgeOptions{Tone: components.BadgeNeutral})
							dotSz := float32(tok.Spacing8)
							// TODO(mygo 1.0): .Radius(dotSz * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(theme.CategoricalColor(e.item.ID, t.Dark)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Size(dotSz, dotSz).Style(style.Radius(dotSz*0.5), style.Background(theme.CategoricalColor(e.item.ID, t.Dark)), style.NoShrink(true))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(e.item.Name).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(pantryItemStatus(e.item)).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.NoShrink(true))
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
	t := c.Theme()
	tok := theme.GetTokens(t)
	title := "新建储藏室收纳盒 / 离心管架"
	if w.boxEditingID != "" {
		title = "编辑收纳盒 · " + firstNonEmptyStr(w.boxDraft.Name, "配置")
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if isMobileToolsLayout() {
		if !w.PantryBoxDialogOpen {
			return
		}
		ui.Overlay(func() {
			w.renderMobilePantryBoxPage(tok, title)
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !w.PantryBoxDialogOpen {
		ui.Box().Key("pantry-box-dlg").Children(func() {
			components.Dialog(&w.PantryBoxDialogOpen, components.DialogOptions{
				Label: "新建储藏室收纳盒 / 离心管架",
			}, nil)
		})
		return
	}

	ui.Box().Key("pantry-box-dlg").Children(func() {
		components.Dialog(&w.PantryBoxDialogOpen, components.DialogOptions{
			Label: title,
		}, func(panel ui.Element) {
			boxDlgW := float32(tok.Spacing48) * 14
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			if vw, _ := c.Size(); vw > 0 && vw < mobileBreakpointWidth {
				boxDlgW = vw - float32(tok.Spacing24)
			}
			panel.Width(boxDlgW).Padding(t.Space(4)).Radius(float32(tok.DialogRadius)).
				Background(tok.Surface).Border(1, tok.BorderStrong)

			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.Grid3x3()).Size(t.Space(4), t.Space(4)).Style(style.TextColor(tok.Accent))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0))
					if r, er := strconv.Atoi(strings.TrimSpace(w.boxDraftRowsStr)); er == nil {
						if col, ec := strconv.Atoi(strings.TrimSpace(w.boxDraftColsStr)); ec == nil && r > 0 && col > 0 {
							components.Badge(fmt.Sprintf("共 %d 孔位", r*col), components.BadgeOptions{Tone: components.BadgeAccent})
						}
					}
				})

				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("选择容器规格（贴纸与默认管型自动匹配）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
				specs := AllPantryBoxSpecs()
				const cols = 3
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i := 0; i < len(specs); i += cols {
					end := min(i+cols, len(specs))
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
							// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(bd) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							tile := ui.ButtonBase().Key("box-spec-"+string(sp.Kind)).Label("选用 "+sp.Title).
								Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(bd)).
								OnClick(func() {
									w.selectBoxDraftPreset(sp.Kind)
								})
							tile.Children(func() {
								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
									labsticker.RenderSticker(sp.StickerID, nil, labsticker.StickerOptions{
										TargetHeightDIP: 42,
										BorderDIP:       3.0,
									})
									// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(0))).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(sp.ShortTitle).Style(style.FontSize(float32(tok.TextMeta)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(sp.TubeHint).
											Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
									})
								})
							})
						}
					})
				}

				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(2), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("盒子名称 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TextBox(&w.boxDraft.Name, components.TextBoxOptions{}).Placeholder("如 抗体冻存盒 #1 / qPCR 引物 96 孔盒")
					})
					// UI-10: PCR 96-well box has fixed standard 8×12 dimensions; other boxes let user edit rows/cols freely.
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if w.boxDraft.Kind != BoxPCR96 {
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(float32(tok.Spacing48)*2.0), style.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("行数 (2–12)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							components.TextBox(&w.boxDraftRowsStr, components.TextBoxOptions{})
						})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Width(float32(tok.Spacing48)*2.0), style.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("列数 (2–12)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							components.TextBox(&w.boxDraftColsStr, components.TextBoxOptions{})
						})
					}
				})

				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("所属温区货架").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						zones := []struct{ k, lbl string }{
							{"-80", "-80°C"},
							{"-20", "-20°C"},
							{"4C", "4°C"},
							{"ambient", "常温避光"},
						}
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Gap(t.Space(1))).Children(func() {
							for _, z := range zones {
								z := z
								variant := components.ButtonGhost
								if w.boxDraft.ZoneKey == z.k {
									variant = components.ButtonSecondary
								}
								if components.Button(z.lbl, variant).Clicked() {
									w.boxDraft.ZoneKey = z.k
								}
							}
						})
					})
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("架层补充位置").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
						components.TextBox(&w.boxDraft.ShelfPos, components.TextBoxOptions{}).Placeholder("如 二层左 / 门架顶格")
					})
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if w.boxDialogErr != "" {
					// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.DangerBg), style.BorderWidth(1), style.BorderColor(tok.Danger)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(w.boxDialogErr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
					})
				}

				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if w.boxEditingID != "" {
						if !w.boxConfirmDel {
							if components.Button("删除收纳盒", components.ButtonGhost).Clicked() {
								w.boxConfirmDel = true
							}
						} else {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("盒内试剂将退回货架，不会被删除：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
							if components.Button("确认移除盒子", components.ButtonSecondary).Clicked() {
								_ = w.DeletePantryBox(w.boxEditingID)
								w.PantryBoxDialogOpen = false
								w.boxConfirmDel = false
							}
							// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
							if components.Button(c.Key("box-del-cancel"), "取消", components.ButtonGhost).Clicked() {
								w.boxConfirmDel = false
							}
						}
					}
					ui.Spacer()
					if components.Button(c.Key("box-dlg-cancel"), "取消", components.ButtonSecondary).Clicked() {
						w.PantryBoxDialogOpen = false
						w.boxConfirmDel = false
						w.boxDialogErr = ""
					}
					if components.Button(c.Key("box-dlg-save"), "保存收纳盒", components.ButtonPrimary).Clicked() {
						_ = w.SavePantryBoxDialog()
					}
				})
			})
		})
	})
}

func (w *Workspace) renderMobilePantryBoxPage(tok theme.Tokens, title string) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
	// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("mb-box-root").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(tok.Canvas)).Modal().Children(func() {
		// Full-Screen Form Navigation Bar: Cancel | Title | Save
		// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), style.MinHeight(t.Space(12)+topSafe), style.Align(style.Center), style.Gap(t.Space(2)), style.Background(tok.Surface)).Children(func() {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if components.Button(c.Key("mb-box-dlg-cancel"), "取消", components.ButtonGhost).Shrink(0).Clicked() {
				w.PantryBoxDialogOpen = false
				w.boxConfirmDel = false
				w.boxDialogErr = ""
			}
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(float32(tok.TextSection)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			if components.Button(c.Key("mb-box-dlg-save"), "保存收纳盒", components.ButtonPrimary).Shrink(0).Clicked() {
				_ = w.SavePantryBoxDialog()
			}
		})
		// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(tok.BorderSubtle))

		// Clipped Single-Column Scroll Body
		ui.ScrollView().Key("mb-box-scroll").Style(style.Width(style.Fill), style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
			// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(style.Fill), style.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), style.Gap(t.Space(3))).Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("选择容器规格（贴纸与默认管型自动匹配）").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.Grow(1), style.MinWidth(0))
					if r, er := strconv.Atoi(strings.TrimSpace(w.boxDraftRowsStr)); er == nil {
						if col, ec := strconv.Atoi(strings.TrimSpace(w.boxDraftColsStr)); ec == nil && r > 0 && col > 0 {
							components.Badge(fmt.Sprintf("共 %d 孔位", r*col), components.BadgeOptions{Tone: components.BadgeAccent})
						}
					}
				})
				specs := AllPantryBoxSpecs()
				const cols = 2
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i := 0; i < len(specs); i += cols {
					end := min(i+cols, len(specs))
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
						for _, sp := range specs[i:end] {
							sp := sp
							chosen := w.boxDraft.Kind == sp.Kind
							bg, bd := tok.Elevated, tok.Border
							if chosen {
								bg, bd = tok.AccentSoftBg, tok.Accent
							}
							// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(bd) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							tile := ui.ButtonBase().Key("mb-box-spec-"+string(sp.Kind)).Label("选用 "+sp.Title).
								Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(t.Space(2)), style.Radius(float32(tok.ControlRadius)), style.Background(bg), style.BorderWidth(1), style.BorderColor(bd)).
								OnClick(func() {
									w.selectBoxDraftPreset(sp.Kind)
								})
							tile.Children(func() {
								// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(t.Space(1))).Children(func() {
									labsticker.RenderSticker(sp.StickerID, nil, labsticker.StickerOptions{
										TargetHeightDIP: 36,
										BorderDIP:       3.0,
									})
									// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(sp.ShortTitle).Style(style.FontSize(float32(tok.TextData)), style.FontWeight(style.Bold), style.TextColor(tok.Text), style.SingleLine(true), style.Ellipsis("…"))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(sp.TubeHint).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
								})
							})
						}
					})
				}

				// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("盒子名称 *").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					components.TextBox(&w.boxDraft.Name, components.TextBoxOptions{}).Placeholder("如 抗体冻存盒 #1 / qPCR 引物 96 孔盒").FillWidth()
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if w.boxDraft.Kind != BoxPCR96 {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("行数 (2–12)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							components.TextBox(&w.boxDraftRowsStr, components.TextBoxOptions{}).FillWidth()
						})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("列数 (2–12)").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
							components.TextBox(&w.boxDraftColsStr, components.TextBoxOptions{}).FillWidth()
						})
					})
				}

				// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("所属温区货架").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					zones := []struct{ k, lbl string }{
						{"-80", "-80°C"},
						{"-20", "-20°C"},
						{"4C", "4°C"},
						{"ambient", "常温避光"},
					}
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(t.Space(2))).Children(func() {
						for _, z := range zones {
							z := z
							variant := components.ButtonGhost
							if w.boxDraft.ZoneKey == z.k {
								variant = components.ButtonSecondary
							}
							if components.Button(z.lbl, variant).Clicked() {
								w.boxDraft.ZoneKey = z.k
							}
						}
					})
				})

				// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.Width(style.Fill), style.Gap(t.Space(1))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("架层补充位置").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.TextMuted))
					components.TextBox(&w.boxDraft.ShelfPos, components.TextBoxOptions{}).Placeholder("如 二层左 / 门架顶格").FillWidth()
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if w.boxDialogErr != "" {
					// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Padding(t.Space(2), t.Space(3)), style.Radius(float32(tok.ControlRadius)), style.Background(tok.DangerBg), style.BorderWidth(1), style.BorderColor(tok.Danger)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(w.boxDialogErr).Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
					})
				}

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if w.boxEditingID != "" {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(t.Space(2)), style.Padding(t.Space(2), 0, 0, 0)).Children(func() {
						if !w.boxConfirmDel {
							if components.Button("删除收纳盒", components.ButtonGhost).Clicked() {
								w.boxConfirmDel = true
							}
						} else {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("盒内试剂将退回货架：").Style(style.FontSize(float32(tok.TextMeta)), style.TextColor(tok.DangerText))
							if components.Button("确认移除盒子", components.ButtonSecondary).Clicked() {
								_ = w.DeletePantryBox(w.boxEditingID)
								w.PantryBoxDialogOpen = false
								w.boxConfirmDel = false
							}
							if components.Button(c.Key("mb-box-del-cancel"), "取消", components.ButtonGhost).Clicked() {
								w.boxConfirmDel = false
							}
						}
					})
				}
			})
		})
	})
}

func detailStatusTone(status string) components.BadgeTone {
	switch status {
	case "near_expiry":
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
	case "near_expiry":
		return tok.WarningText
	case "expired", "exhausted":
		return tok.DangerText
	default:
		return tok.TextMuted
	}
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(strings.TrimSpace(s))
	if maxLen <= 0 || len(r) <= maxLen {
		return string(r)
	}
	return string(r[:maxLen]) + "…"
}
