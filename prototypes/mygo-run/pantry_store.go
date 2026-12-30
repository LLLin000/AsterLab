package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/modules/runs"
)

const (
	pantryNearExpiryWindowDays uint32 = 30
	pantryJSONLFileName               = "pantry.jsonl"
	pantryJSONLSchemaVersion          = 2
)

type localPantryDisk struct {
	NextSeq int               `json:"nextSeq"`
	Items   []runs.PantryItem `json:"items"`
}

// pantryEntityState tracks v2 revision/timestamp/tombstone metadata per entity
// without forcing unrelated UI packages to alter their struct definitions.
type pantryEntityState struct {
	Revision  int64
	UpdatedAt string
	Deleted   bool
}

// pantryTxKind classifies append-only v2 inventory ledger records (XC-2026-003).
type pantryTxKind string

const (
	pantryTxIn      pantryTxKind = "in"
	pantryTxOut     pantryTxKind = "out"
	pantryTxAliquot pantryTxKind = "aliquot"
	pantryTxDiscard pantryTxKind = "discard"
	pantryTxUndo    pantryTxKind = "undo"
)

// pantryTxRecord is the v2 independent append-only `type: "tx"` line in pantry.jsonl.
type pantryTxRecord struct {
	Type          string       `json:"type"`
	ID            string       `json:"id,omitempty"`
	TxID          string       `json:"txId"`
	ItemID        string       `json:"itemId"`
	DateYMD       string       `json:"dateYMD,omitempty"`
	Kind          pantryTxKind `json:"kind"`
	Delta         float64      `json:"delta"`
	Unit          string       `json:"unit,omitempty"`
	ReversesTxID  string       `json:"reversesTxId,omitempty"`
	ExperimentRef string       `json:"experimentRef,omitempty"`
	Operator      string       `json:"operator,omitempty"`
	DeviceID      string       `json:"deviceId,omitempty"`
	Note          string       `json:"note,omitempty"`
	CreatedAt     string       `json:"createdAt"`
}

// pantryStore holds the unified Vault-local Pantry state persisted in a single
// canonical, line-oriented `<Vault>/.asterlab/pantry.jsonl` file.
type pantryStore struct {
	Items          []runs.PantryItem
	Meta           map[string]tools.PantryItemMeta
	Boxes          []tools.PantryBox
	Vivarium       []tools.VivariumCage
	TxLog          []pantryTxRecord
	BoxStates      map[string]pantryEntityState
	VivariumStates map[string]pantryEntityState
	ItemStates     map[string]pantryEntityState
}

type pantrySchemaRecord struct {
	Type    string `json:"type"`
	Version int    `json:"version"`
}

type pantryBoxRecord struct {
	Type      string              `json:"type"`
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	Kind      tools.PantryBoxKind `json:"kind"`
	ZoneKey   string              `json:"zoneKey"`
	Canister  string              `json:"canister,omitempty"`
	Rack      string              `json:"rack,omitempty"`
	ShelfPos  string              `json:"shelfPos,omitempty"`
	Rows      int                 `json:"rows"`
	Cols      int                 `json:"cols"`
	Notes     string              `json:"notes,omitempty"`
	Revision  int64               `json:"revision,omitempty"`
	UpdatedAt string              `json:"updatedAt,omitempty"`
	Deleted   bool                `json:"deleted,omitempty"`
}

// pantryReagentRecord stores only canonical persisted fields (never volatile
// date-derived fields like daysRemaining/status) so daily clock ticks do not
// cause spurious Git or cloud-sync diffs.
type pantryReagentRecord struct {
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
	Deleted             bool                  `json:"deleted,omitempty"`
	Meta                *tools.PantryItemMeta `json:"meta,omitempty"`
}

type pantryMetaOnlyRecord struct {
	Type string               `json:"type"`
	ID   string               `json:"id"`
	Meta tools.PantryItemMeta `json:"meta"`
}

type pantryVivariumRecord struct {
	Type      string `json:"type"`
	Revision  int64  `json:"revision,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	Deleted   bool   `json:"deleted,omitempty"`
	tools.VivariumCage
}

type pantryJSONLRawLine struct {
	Type                string                `json:"type"`
	Version             int                   `json:"version"`
	ID                  string                `json:"id"`
	LabelCode           string                `json:"labelCode"`
	ProjectID           string                `json:"projectId"`
	Name                string                `json:"name"`
	Location            string                `json:"location"`
	PurchasedOn         string                `json:"purchasedOn"`
	OpenedOn            string                `json:"openedOn"`
	ShelfLifeDays       *uint32               `json:"shelfLifeDays"`
	OpenedShelfLifeDays *uint32               `json:"openedShelfLifeDays"`
	Exhausted           bool                  `json:"exhausted"`
	Revision            int64                 `json:"revision"`
	CreatedAt           string                `json:"createdAt"`
	UpdatedAt           string                `json:"updatedAt"`
	Meta                *tools.PantryItemMeta `json:"meta"`

	// Box fields
	Kind     tools.PantryBoxKind `json:"kind"`
	ZoneKey  string              `json:"zoneKey"`
	Canister string              `json:"canister"`
	Rack     string              `json:"rack"`
	ShelfPos string              `json:"shelfPos"`
	Rows     int                 `json:"rows"`
	Cols     int                 `json:"cols"`
	Notes    string              `json:"notes"`
}

// pantryDataDir returns the storage directory for Pantry data and manuals.
// When a local Vault is active, Pantry data lives strictly inside `<Vault>/.asterlab/`
// so each Vault is self-contained, portable, and isolated from other Vaults or legacy global data.
func (a *app) pantryDataDir() string {
	if a.vault != nil && strings.TrimSpace(a.vault.Root) != "" {
		return filepath.Join(a.vault.Root, ".asterlab")
	}
	return workspaceDataDir()
}

func (a *app) pantryStorePath() string {
	dir := a.pantryDataDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, pantryJSONLFileName)
}

func isEmptyPantryMeta(m tools.PantryItemMeta) bool {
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

type pantryCacheEntry struct {
	size         int64
	modTimeNS    int64
	deltaLines   int
	endsWithNL   bool
	store        pantryStore
	itemsByID    map[string]int
	boxesByID    map[string]int
	vivariumByID map[string]int
	maxSeq       int
}

var (
	pantryStoreCacheMu sync.RWMutex
	pantryStoreCache   = map[string]*pantryCacheEntry{}
	pantryPathCacheMu  sync.RWMutex
	pantryPathCache    = map[string]string{}
)

func pantryAbsPath(dir string) string {
	pantryPathCacheMu.RLock()
	if cached, ok := pantryPathCache[dir]; ok {
		pantryPathCacheMu.RUnlock()
		return cached
	}
	pantryPathCacheMu.RUnlock()

	p := filepath.Join(dir, pantryJSONLFileName)
	res := filepath.Clean(p)
	if abs, err := filepath.Abs(p); err == nil {
		res = filepath.Clean(abs)
	}
	pantryPathCacheMu.Lock()
	if len(pantryPathCache) < 256 {
		pantryPathCache[dir] = res
	}
	pantryPathCacheMu.Unlock()
	return res
}

func clonePantryStore(src pantryStore) pantryStore {
	dst := pantryStore{
		Items:          make([]runs.PantryItem, len(src.Items)),
		Meta:           make(map[string]tools.PantryItemMeta, len(src.Meta)),
		Boxes:          make([]tools.PantryBox, len(src.Boxes)),
		Vivarium:       make([]tools.VivariumCage, len(src.Vivarium)),
		TxLog:          make([]pantryTxRecord, len(src.TxLog)),
		BoxStates:      make(map[string]pantryEntityState, len(src.BoxStates)),
		VivariumStates: make(map[string]pantryEntityState, len(src.VivariumStates)),
		ItemStates:     make(map[string]pantryEntityState, len(src.ItemStates)),
	}
	copy(dst.Items, src.Items)
	copy(dst.Boxes, src.Boxes)
	copy(dst.Vivarium, src.Vivarium)
	copy(dst.TxLog, src.TxLog)
	for k, v := range src.Meta {
		dst.Meta[k] = v
	}
	for k, v := range src.BoxStates {
		dst.BoxStates[k] = v
	}
	for k, v := range src.VivariumStates {
		dst.VivariumStates[k] = v
	}
	for k, v := range src.ItemStates {
		dst.ItemStates[k] = v
	}
	return dst
}

func normalizePantryTimestamp(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.Format(time.RFC3339)
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Format(time.RFC3339)
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t.Format(time.RFC3339)
		}
	}
	return s
}

func deterministicPantryTxID(itemID, dateYMD, kind string, delta float64, note string) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%.6f|%s", itemID, dateYMD, kind, delta, note)))
	return "rtx-m-" + hex.EncodeToString(h[:8])
}

func buildPantryCacheEntry(store pantryStore, size, modTimeNS int64, deltaLines int, endsWithNL bool) *pantryCacheEntry {
	if store.Items == nil {
		store.Items = []runs.PantryItem{}
	}
	if store.Meta == nil {
		store.Meta = map[string]tools.PantryItemMeta{}
	}
	if store.Boxes == nil {
		store.Boxes = []tools.PantryBox{}
	}
	if store.Vivarium == nil {
		store.Vivarium = []tools.VivariumCage{}
	}
	if store.TxLog == nil {
		store.TxLog = []pantryTxRecord{}
	}
	if store.BoxStates == nil {
		store.BoxStates = map[string]pantryEntityState{}
	}
	if store.VivariumStates == nil {
		store.VivariumStates = map[string]pantryEntityState{}
	}
	if store.ItemStates == nil {
		store.ItemStates = map[string]pantryEntityState{}
	}
	itemsByID := make(map[string]int, len(store.Items))
	maxSeq := len(store.Items)
	for i, it := range store.Items {
		itemsByID[it.ID] = i
		code := strings.ToUpper(strings.TrimSpace(it.LabelCode))
		if strings.HasPrefix(code, "PN-") {
			if n, err := strconv.Atoi(strings.TrimPrefix(code, "PN-")); err == nil && n > maxSeq {
				maxSeq = n
			}
		}
	}
	boxesByID := make(map[string]int, len(store.Boxes))
	for i, bx := range store.Boxes {
		boxesByID[bx.ID] = i
	}
	vivByID := make(map[string]int, len(store.Vivarium))
	for i, vc := range store.Vivarium {
		vivByID[vc.ID] = i
	}
	return &pantryCacheEntry{
		size:         size,
		modTimeNS:    modTimeNS,
		deltaLines:   deltaLines,
		endsWithNL:   endsWithNL,
		store:        store,
		itemsByID:    itemsByID,
		boxesByID:    boxesByID,
		vivariumByID: vivByID,
		maxSeq:       maxSeq,
	}
}

// peekJSONLType returns the top-level JSON "type" string field without invoking
// encoding/json so parsePantryJSONL can unmarshal each line directly into its target
// struct in a single pass. Returns ("", false) when the line is malformed or has an
// escaped/missing type value so callers can fall back to standard JSON decoding.
func peekJSONLType(line []byte) (string, bool) {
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

func parsePantryJSONL(data []byte) (pantryStore, error) {
	st, _, err := parsePantryJSONLWithStats(data)
	return st, err
}

func parsePantryJSONLWithStats(data []byte) (pantryStore, int, error) {
	store := pantryStore{
		Items:          []runs.PantryItem{},
		Meta:           map[string]tools.PantryItemMeta{},
		Boxes:          []tools.PantryBox{},
		Vivarium:       []tools.VivariumCage{},
		TxLog:          []pantryTxRecord{},
		BoxStates:      map[string]pantryEntityState{},
		VivariumStates: map[string]pantryEntityState{},
		ItemStates:     map[string]pantryEntityState{},
	}
	itemsByID := map[string]runs.PantryItem{}
	boxesByID := map[string]tools.PantryBox{}
	vivariumByID := map[string]tools.VivariumCage{}
	txByID := map[string]pantryTxRecord{}
	dataLines := 0

	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 || line[0] == '#' || (len(line) >= 2 && line[0] == '/' && line[1] == '/') {
			continue
		}
		rawType, ok := peekJSONLType(line)
		kind := ""
		if ok {
			kind = strings.ToLower(strings.TrimSpace(rawType))
		}
		switch kind {
		case "schema":
			if !json.Valid(line) {
				return pantryStore{}, 0, fmt.Errorf("pantry.jsonl 第 %d 行解析失败：invalid schema JSON", lineNo)
			}
			continue
		case "box":
			dataLines++
			var brec pantryBoxRecord
			if err := json.Unmarshal(line, &brec); err != nil {
				return pantryStore{}, 0, fmt.Errorf("pantry.jsonl 第 %d 行解析失败：%w", lineNo, err)
			}
			id := strings.TrimSpace(brec.ID)
			if id == "" {
				id = fmt.Sprintf("box-line-%d", lineNo)
			}
			rev := brec.Revision
			if rev <= 0 {
				rev = 1
			}
			upd := normalizePantryTimestamp(brec.UpdatedAt)
			store.BoxStates[id] = pantryEntityState{Revision: rev, UpdatedAt: upd, Deleted: brec.Deleted}
			if brec.Deleted {
				delete(boxesByID, id)
				continue
			}
			boxesByID[id] = tools.PantryBox{
				ID:       id,
				Name:     strings.TrimSpace(brec.Name),
				Kind:     brec.Kind,
				ZoneKey:  strings.TrimSpace(brec.ZoneKey),
				Canister: strings.TrimSpace(brec.Canister),
				Rack:     strings.TrimSpace(brec.Rack),
				ShelfPos: strings.TrimSpace(brec.ShelfPos),
				Rows:     brec.Rows,
				Cols:     brec.Cols,
				Notes:    strings.TrimSpace(brec.Notes),
			}
		case "reagent", "item":
			dataLines++
			var rrec pantryReagentRecord
			if err := json.Unmarshal(line, &rrec); err != nil {
				return pantryStore{}, 0, fmt.Errorf("pantry.jsonl 第 %d 行解析失败：%w", lineNo, err)
			}
			id := strings.TrimSpace(rrec.ID)
			if id == "" {
				id = fmt.Sprintf("pantry-line-%d", lineNo)
			}
			rev := rrec.Revision
			if rev <= 0 {
				rev = 1
			}
			upd := normalizePantryTimestamp(rrec.UpdatedAt)
			store.ItemStates[id] = pantryEntityState{Revision: rev, UpdatedAt: upd, Deleted: rrec.Deleted}
			if rrec.Deleted {
				delete(itemsByID, id)
				delete(store.Meta, id)
				continue
			}
			itemsByID[id] = runs.PantryItem{
				ID:                  id,
				LabelCode:           strings.TrimSpace(rrec.LabelCode),
				ProjectID:           strings.TrimSpace(rrec.ProjectID),
				Name:                strings.TrimSpace(rrec.Name),
				Location:            strings.TrimSpace(rrec.Location),
				PurchasedOn:         strings.TrimSpace(rrec.PurchasedOn),
				OpenedOn:            strings.TrimSpace(rrec.OpenedOn),
				ShelfLifeDays:       rrec.ShelfLifeDays,
				OpenedShelfLifeDays: rrec.OpenedShelfLifeDays,
				Exhausted:           rrec.Exhausted,
				Revision:            rev,
				CreatedAt:           strings.TrimSpace(rrec.CreatedAt),
				UpdatedAt:           upd,
			}
			if rrec.Meta != nil {
				if !isEmptyPantryMeta(*rrec.Meta) {
					store.Meta[id] = *rrec.Meta
				} else {
					delete(store.Meta, id)
				}
			}
		case "meta":
			dataLines++
			var mrec pantryMetaOnlyRecord
			if err := json.Unmarshal(line, &mrec); err != nil {
				return pantryStore{}, 0, fmt.Errorf("pantry.jsonl 第 %d 行解析失败：%w", lineNo, err)
			}
			id := strings.TrimSpace(mrec.ID)
			if id != "" {
				if isEmptyPantryMeta(mrec.Meta) {
					delete(store.Meta, id)
				} else {
					store.Meta[id] = mrec.Meta
				}
			}
		case "vivarium":
			dataLines++
			var vrec pantryVivariumRecord
			if err := json.Unmarshal(line, &vrec); err != nil {
				return pantryStore{}, 0, fmt.Errorf("pantry.jsonl 第 %d 行解析失败：%w", lineNo, err)
			}
			vc := vrec.VivariumCage
			vc.ID = strings.TrimSpace(vc.ID)
			if vc.ID == "" {
				vc.ID = fmt.Sprintf("viv-line-%d", lineNo)
			}
			rev := vrec.Revision
			if rev <= 0 {
				rev = 1
			}
			upd := normalizePantryTimestamp(firstNonEmpty(vrec.UpdatedAt, vc.UpdatedAt))
			vc.UpdatedAt = upd
			store.VivariumStates[vc.ID] = pantryEntityState{Revision: rev, UpdatedAt: upd, Deleted: vrec.Deleted}
			if vrec.Deleted {
				delete(vivariumByID, vc.ID)
				continue
			}
			vivariumByID[vc.ID] = vc
		case "tx":
			dataLines++
			var rawTx struct {
				pantryTxRecord
				TxIDSnake string `json:"tx_id"`
				ItemSnake string `json:"item_id"`
				Timestamp string `json:"timestamp"`
			}
			if err := json.Unmarshal(line, &rawTx); err != nil {
				return pantryStore{}, 0, fmt.Errorf("pantry.jsonl 第 %d 行解析失败：%w", lineNo, err)
			}
			rec := rawTx.pantryTxRecord
			rec.Type = "tx"
			rec.TxID = firstNonEmpty(strings.TrimSpace(rec.TxID), strings.TrimSpace(rawTx.TxIDSnake), strings.TrimSpace(rec.ID))
			rec.ItemID = firstNonEmpty(strings.TrimSpace(rec.ItemID), strings.TrimSpace(rawTx.ItemSnake))
			if rec.TxID == "" {
				rec.TxID = deterministicPantryTxID(rec.ItemID, rec.DateYMD, string(rec.Kind), rec.Delta, rec.Note)
			}
			rec.ID = rec.TxID
			rec.CreatedAt = normalizePantryTimestamp(firstNonEmpty(rec.CreatedAt, rawTx.Timestamp))
			if rec.DateYMD == "" && len(rec.CreatedAt) >= 10 {
				rec.DateYMD = rec.CreatedAt[:10]
			}
			txByID[rec.TxID] = rec
		default:
			var rec pantryJSONLRawLine
			if err := json.Unmarshal(line, &rec); err != nil {
				return pantryStore{}, 0, fmt.Errorf("pantry.jsonl 第 %d 行解析失败：%w", lineNo, err)
			}
			inferred := strings.ToLower(strings.TrimSpace(rec.Type))
			if inferred == "" {
				switch {
				case rec.Rows > 0 && rec.Cols > 0:
					inferred = "box"
				case strings.TrimSpace(rec.Name) != "":
					inferred = "reagent"
				case rec.ID != "" && rec.Meta != nil:
					inferred = "meta"
				}
			}
			switch inferred {
			case "schema":
				continue
			case "box":
				dataLines++
				id := strings.TrimSpace(rec.ID)
				if id == "" {
					id = fmt.Sprintf("box-line-%d", lineNo)
				}
				boxesByID[id] = tools.PantryBox{
					ID:       id,
					Name:     strings.TrimSpace(rec.Name),
					Kind:     rec.Kind,
					ZoneKey:  strings.TrimSpace(rec.ZoneKey),
					Canister: strings.TrimSpace(rec.Canister),
					Rack:     strings.TrimSpace(rec.Rack),
					ShelfPos: strings.TrimSpace(rec.ShelfPos),
					Rows:     rec.Rows,
					Cols:     rec.Cols,
					Notes:    strings.TrimSpace(rec.Notes),
				}
			case "reagent", "item":
				dataLines++
				id := strings.TrimSpace(rec.ID)
				if id == "" {
					id = fmt.Sprintf("pantry-line-%d", lineNo)
				}
				rev := rec.Revision
				if rev <= 0 {
					rev = 1
				}
				itemsByID[id] = runs.PantryItem{
					ID:                  id,
					LabelCode:           strings.TrimSpace(rec.LabelCode),
					ProjectID:           strings.TrimSpace(rec.ProjectID),
					Name:                strings.TrimSpace(rec.Name),
					Location:            strings.TrimSpace(rec.Location),
					PurchasedOn:         strings.TrimSpace(rec.PurchasedOn),
					OpenedOn:            strings.TrimSpace(rec.OpenedOn),
					ShelfLifeDays:       rec.ShelfLifeDays,
					OpenedShelfLifeDays: rec.OpenedShelfLifeDays,
					Exhausted:           rec.Exhausted,
					Revision:            rev,
					CreatedAt:           strings.TrimSpace(rec.CreatedAt),
					UpdatedAt:           strings.TrimSpace(rec.UpdatedAt),
				}
				if rec.Meta != nil {
					if !isEmptyPantryMeta(*rec.Meta) {
						store.Meta[id] = *rec.Meta
					} else {
						delete(store.Meta, id)
					}
				}
			case "meta":
				dataLines++
				id := strings.TrimSpace(rec.ID)
				if id != "" && rec.Meta != nil {
					if isEmptyPantryMeta(*rec.Meta) {
						delete(store.Meta, id)
					} else {
						store.Meta[id] = *rec.Meta
					}
				}
			case "vivarium":
				dataLines++
				var vrec pantryVivariumRecord
				if err := json.Unmarshal(line, &vrec); err != nil {
					return pantryStore{}, 0, fmt.Errorf("pantry.jsonl 第 %d 行解析失败：%w", lineNo, err)
				}
				vc := vrec.VivariumCage
				vc.ID = strings.TrimSpace(vc.ID)
				if vc.ID == "" {
					vc.ID = fmt.Sprintf("viv-line-%d", lineNo)
				}
				vivariumByID[vc.ID] = vc
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return pantryStore{}, 0, err
	}

	vivIDs := make([]string, 0, len(vivariumByID))
	for id := range vivariumByID {
		vivIDs = append(vivIDs, id)
	}
	sort.Strings(vivIDs)
	for _, id := range vivIDs {
		store.Vivarium = append(store.Vivarium, vivariumByID[id])
	}

	boxIDs := make([]string, 0, len(boxesByID))
	for id := range boxesByID {
		boxIDs = append(boxIDs, id)
	}
	sort.Strings(boxIDs)
	for _, id := range boxIDs {
		store.Boxes = append(store.Boxes, boxesByID[id])
	}

	itemIDs := make([]string, 0, len(itemsByID))
	for id := range itemsByID {
		itemIDs = append(itemIDs, id)
	}
	sort.Strings(itemIDs)
	for _, id := range itemIDs {
		store.Items = append(store.Items, itemsByID[id])
	}

	// Migrate any v1 embedded meta.StockLedger entries into txByID (idempotent by TxID)
	// and reconcile v2 independent tx lines back into meta.StockLedger for UI readers.
	for itemID, m := range store.Meta {
		for _, stx := range m.StockLedger {
			txID := strings.TrimSpace(stx.ID)
			if txID == "" {
				txID = deterministicPantryTxID(itemID, stx.DateYMD, string(stx.Kind), stx.Delta, stx.Note)
			}
			if _, exists := txByID[txID]; !exists {
				txByID[txID] = pantryTxRecord{
					Type:          "tx",
					ID:            txID,
					TxID:          txID,
					ItemID:        itemID,
					DateYMD:       stx.DateYMD,
					Kind:          pantryTxKind(stx.Kind),
					Delta:         stx.Delta,
					Unit:          stx.Unit,
					ExperimentRef: stx.ExperimentRef,
					Note:          stx.Note,
					CreatedAt:     normalizePantryTimestamp(stx.DateYMD),
				}
			}
		}
	}
	store.TxLog = make([]pantryTxRecord, 0, len(txByID))
	for _, tx := range txByID {
		store.TxLog = append(store.TxLog, tx)
	}
	sort.Slice(store.TxLog, func(i, j int) bool {
		if store.TxLog[i].CreatedAt != store.TxLog[j].CreatedAt {
			return store.TxLog[i].CreatedAt < store.TxLog[j].CreatedAt
		}
		if store.TxLog[i].DateYMD != store.TxLog[j].DateYMD {
			return store.TxLog[i].DateYMD < store.TxLog[j].DateYMD
		}
		return store.TxLog[i].TxID < store.TxLog[j].TxID
	})
	for _, tx := range store.TxLog {
		if tx.ItemID == "" {
			continue
		}
		m := store.Meta[tx.ItemID]
		found := false
		for _, existing := range m.StockLedger {
			exID := strings.TrimSpace(existing.ID)
			if exID == "" {
				exID = deterministicPantryTxID(tx.ItemID, existing.DateYMD, string(existing.Kind), existing.Delta, existing.Note)
			}
			if exID == tx.TxID {
				found = true
				break
			}
		}
		if !found {
			m.StockLedger = append(m.StockLedger, reagent.StockTx{
				ID:            tx.TxID,
				DateYMD:       tx.DateYMD,
				Kind:          reagent.TxKind(tx.Kind),
				Delta:         tx.Delta,
				Unit:          tx.Unit,
				ExperimentRef: tx.ExperimentRef,
				Note:          tx.Note,
			})
			store.Meta[tx.ItemID] = m
		}
	}

	uniqueRecords := len(store.Items) + len(store.Boxes) + len(store.Vivarium) + len(store.TxLog)
	deltaLines := dataLines - uniqueRecords
	if deltaLines < 0 {
		deltaLines = 0
	}
	return store, deltaLines, nil
}

func marshalPantryJSONL(store pantryStore) ([]byte, error) {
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

	if err := writeLine(pantrySchemaRecord{Type: "schema", Version: pantryJSONLSchemaVersion}); err != nil {
		return nil, err
	}

	boxByID := map[string]tools.PantryBox{}
	boxIDs := make([]string, 0, len(store.Boxes)+len(store.BoxStates))
	seenBox := map[string]bool{}
	for _, bx := range store.Boxes {
		boxByID[bx.ID] = bx
		if !seenBox[bx.ID] {
			seenBox[bx.ID] = true
			boxIDs = append(boxIDs, bx.ID)
		}
	}
	for id, st := range store.BoxStates {
		if st.Deleted && !seenBox[id] {
			seenBox[id] = true
			boxIDs = append(boxIDs, id)
		}
	}
	sort.Strings(boxIDs)
	for _, id := range boxIDs {
		st := store.BoxStates[id]
		if st.Revision <= 0 {
			st.Revision = 1
		}
		if bx, ok := boxByID[id]; ok {
			if err := writeLine(pantryBoxRecord{
				Type:      "box",
				ID:        bx.ID,
				Name:      bx.Name,
				Kind:      bx.Kind,
				ZoneKey:   bx.ZoneKey,
				Canister:  bx.Canister,
				Rack:      bx.Rack,
				ShelfPos:  bx.ShelfPos,
				Rows:      bx.Rows,
				Cols:      bx.Cols,
				Notes:     bx.Notes,
				Revision:  st.Revision,
				UpdatedAt: st.UpdatedAt,
			}); err != nil {
				return nil, err
			}
		} else if st.Deleted {
			if err := writeLine(pantryBoxRecord{
				Type:      "box",
				ID:        id,
				Revision:  st.Revision,
				UpdatedAt: st.UpdatedAt,
				Deleted:   true,
			}); err != nil {
				return nil, err
			}
		}
	}

	// Collect all tx records (explicit TxLog + any embedded meta.StockLedger) so v2
	// persists them strictly as independent append-only `type: "tx"` rows.
	txByID := map[string]pantryTxRecord{}
	for _, tx := range store.TxLog {
		id := firstNonEmpty(strings.TrimSpace(tx.TxID), strings.TrimSpace(tx.ID))
		if id == "" {
			id = deterministicPantryTxID(tx.ItemID, tx.DateYMD, string(tx.Kind), tx.Delta, tx.Note)
		}
		tx.Type = "tx"
		tx.ID = id
		tx.TxID = id
		txByID[id] = tx
	}
	for itemID, m := range store.Meta {
		for _, stx := range m.StockLedger {
			id := strings.TrimSpace(stx.ID)
			if id == "" {
				id = deterministicPantryTxID(itemID, stx.DateYMD, string(stx.Kind), stx.Delta, stx.Note)
			}
			if _, ok := txByID[id]; !ok {
				txByID[id] = pantryTxRecord{
					Type:          "tx",
					ID:            id,
					TxID:          id,
					ItemID:        itemID,
					DateYMD:       stx.DateYMD,
					Kind:          pantryTxKind(stx.Kind),
					Delta:         stx.Delta,
					Unit:          stx.Unit,
					ExperimentRef: stx.ExperimentRef,
					Note:          stx.Note,
					CreatedAt:     normalizePantryTimestamp(stx.DateYMD),
				}
			}
		}
	}

	items := append([]runs.PantryItem(nil), store.Items...)
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	emittedMeta := map[string]bool{}
	seenItem := map[string]bool{}
	for _, it := range items {
		seenItem[it.ID] = true
		var metaPtr *tools.PantryItemMeta
		if store.Meta != nil {
			if m, ok := store.Meta[it.ID]; ok {
				mCopy := m
				mCopy.StockLedger = nil
				if !isEmptyPantryMeta(mCopy) {
					metaPtr = &mCopy
				}
				emittedMeta[it.ID] = true
			}
		}
		if err := writeLine(pantryReagentRecord{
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
			return nil, err
		}
	}
	var deletedItemIDs []string
	for id, st := range store.ItemStates {
		if st.Deleted && !seenItem[id] {
			deletedItemIDs = append(deletedItemIDs, id)
		}
	}
	sort.Strings(deletedItemIDs)
	for _, id := range deletedItemIDs {
		st := store.ItemStates[id]
		if st.Revision <= 0 {
			st.Revision = 1
		}
		if err := writeLine(pantryReagentRecord{
			Type:      "reagent",
			ID:        id,
			Revision:  st.Revision,
			UpdatedAt: st.UpdatedAt,
			Deleted:   true,
		}); err != nil {
			return nil, err
		}
	}

	if len(store.Meta) > 0 {
		orphanIDs := make([]string, 0)
		for id, m := range store.Meta {
			mCopy := m
			mCopy.StockLedger = nil
			if !emittedMeta[id] && !isEmptyPantryMeta(mCopy) {
				orphanIDs = append(orphanIDs, id)
			}
		}
		sort.Strings(orphanIDs)
		for _, id := range orphanIDs {
			mCopy := store.Meta[id]
			mCopy.StockLedger = nil
			if err := writeLine(pantryMetaOnlyRecord{
				Type: "meta",
				ID:   id,
				Meta: mCopy,
			}); err != nil {
				return nil, err
			}
		}
	}

	cageByID := map[string]tools.VivariumCage{}
	cageIDs := make([]string, 0, len(store.Vivarium)+len(store.VivariumStates))
	seenCage := map[string]bool{}
	for _, vc := range store.Vivarium {
		cageByID[vc.ID] = vc
		if !seenCage[vc.ID] {
			seenCage[vc.ID] = true
			cageIDs = append(cageIDs, vc.ID)
		}
	}
	for id, st := range store.VivariumStates {
		if st.Deleted && !seenCage[id] {
			seenCage[id] = true
			cageIDs = append(cageIDs, id)
		}
	}
	sort.Strings(cageIDs)
	for _, id := range cageIDs {
		st := store.VivariumStates[id]
		if st.Revision <= 0 {
			st.Revision = 1
		}
		if vc, ok := cageByID[id]; ok {
			upd := firstNonEmpty(st.UpdatedAt, normalizePantryTimestamp(vc.UpdatedAt))
			if err := writeLine(pantryVivariumRecord{
				Type:         "vivarium",
				Revision:     st.Revision,
				UpdatedAt:    upd,
				VivariumCage: vc,
			}); err != nil {
				return nil, err
			}
		} else if st.Deleted {
			if err := writeLine(pantryVivariumRecord{
				Type:      "vivarium",
				Revision:  st.Revision,
				UpdatedAt: st.UpdatedAt,
				Deleted:   true,
				VivariumCage: tools.VivariumCage{
					ID: id,
				},
			}); err != nil {
				return nil, err
			}
		}
	}

	txs := make([]pantryTxRecord, 0, len(txByID))
	for _, tx := range txByID {
		txs = append(txs, tx)
	}
	sort.Slice(txs, func(i, j int) bool {
		if txs[i].CreatedAt != txs[j].CreatedAt {
			return txs[i].CreatedAt < txs[j].CreatedAt
		}
		if txs[i].DateYMD != txs[j].DateYMD {
			return txs[i].DateYMD < txs[j].DateYMD
		}
		return txs[i].TxID < txs[j].TxID
	})
	for _, tx := range txs {
		if err := writeLine(tx); err != nil {
			return nil, err
		}
	}

	return buf.Bytes(), nil
}

// appendPantryTxRecord appends a single independent v2 `type: "tx"` line in O(1) time.
func appendPantryTxRecord(dir string, tx pantryTxRecord) error {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	tx.Type = "tx"
	if strings.TrimSpace(tx.TxID) == "" {
		if strings.TrimSpace(tx.ID) != "" {
			tx.TxID = strings.TrimSpace(tx.ID)
		} else {
			tx.TxID = fmt.Sprintf("rtx-%d", time.Now().UnixNano())
		}
	}
	tx.ID = tx.TxID
	if strings.TrimSpace(tx.CreatedAt) == "" {
		tx.CreatedAt = time.Now().Format(time.RFC3339)
	}
	if strings.TrimSpace(tx.DateYMD) == "" && len(tx.CreatedAt) >= 10 {
		tx.DateYMD = tx.CreatedAt[:10]
	}
	return appendPantryDelta(dir, tx, func(e *pantryCacheEntry) {
		e.store.TxLog = append(e.store.TxLog, tx)
		if tx.ItemID != "" {
			m := e.store.Meta[tx.ItemID]
			m.StockLedger = append(m.StockLedger, reagent.StockTx{
				ID:            tx.TxID,
				DateYMD:       tx.DateYMD,
				Kind:          reagent.TxKind(tx.Kind),
				Delta:         tx.Delta,
				Unit:          tx.Unit,
				ExperimentRef: tx.ExperimentRef,
				Note:          tx.Note,
			})
			e.store.Meta[tx.ItemID] = m
		}
	})
}

// migratePantryV1ToV2 performs an idempotent, backed-up migration from schema v1
// (embedded meta.StockLedger) to schema v2 (independent type:"tx" lines + revision counters).
func migratePantryV1ToV2(dir string) (backupPath string, migrated bool, err error) {
	if strings.TrimSpace(dir) == "" {
		return "", false, nil
	}
	absPath := pantryAbsPath(dir)
	raw, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	schemaVer := 1
	hasEmbeddedLedger := false
	sc := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
	sc.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		tp, ok := peekJSONLType(line)
		if !ok {
			continue
		}
		switch strings.ToLower(tp) {
		case "schema":
			var srec pantrySchemaRecord
			if jErr := json.Unmarshal(line, &srec); jErr == nil && srec.Version > schemaVer {
				schemaVer = srec.Version
			}
		case "reagent", "item", "meta":
			if bytes.Contains(line, []byte(`"stockLedger":[{`)) {
				hasEmbeddedLedger = true
			}
		}
	}
	if err := sc.Err(); err != nil {
		return "", false, err
	}
	if schemaVer >= pantryJSONLSchemaVersion && !hasEmbeddedLedger {
		return "", false, nil
	}

	parsed, _, err := parsePantryJSONLWithStats(raw)
	if err != nil {
		return "", false, err
	}
	v2Bytes, err := marshalPantryJSONL(parsed)
	if err != nil {
		return "", false, err
	}
	// Verify round-trip integrity before replacing the original v1 file.
	verified, _, err := parsePantryJSONLWithStats(v2Bytes)
	if err != nil {
		return "", false, fmt.Errorf("pantry v2 migration verify failed: %w", err)
	}
	if len(verified.Items) != len(parsed.Items) ||
		len(verified.Boxes) != len(parsed.Boxes) ||
		len(verified.Vivarium) != len(parsed.Vivarium) ||
		len(verified.TxLog) != len(parsed.TxLog) {
		return "", false, fmt.Errorf("pantry v2 migration count mismatch")
	}

	histDir := filepath.Join(dir, "history")
	if err := os.MkdirAll(histDir, 0o755); err != nil {
		return "", false, err
	}
	backupPath = filepath.Join(histDir, fmt.Sprintf("pantry-v1-backup-%s.jsonl", time.Now().Format("20060102-150405")))
	if err := asterdoc.WriteFileAtomic(backupPath, raw); err != nil {
		return "", false, err
	}
	if err := asterdoc.WriteFileAtomic(absPath, v2Bytes); err != nil {
		return backupPath, false, err
	}
	invalidatePantryCacheForDir(dir)
	return backupPath, true, nil
}

func loadLegacyPantryFiles(dir string) (pantryStore, bool, error) {
	store := pantryStore{
		Items: []runs.PantryItem{},
		Meta:  map[string]tools.PantryItemMeta{},
		Boxes: []tools.PantryBox{},
	}
	foundAny := false

	if raw, err := os.ReadFile(filepath.Join(dir, "pantry-ledger.json")); err == nil {
		foundAny = true
		var disk localPantryDisk
		if err := json.Unmarshal(raw, &disk); err != nil {
			return pantryStore{}, true, err
		}
		if disk.Items != nil {
			store.Items = disk.Items
		}
	} else if !os.IsNotExist(err) {
		return pantryStore{}, false, err
	}

	if raw, err := os.ReadFile(filepath.Join(dir, "pantry-meta.json")); err == nil {
		foundAny = true
		var meta map[string]tools.PantryItemMeta
		if err := json.Unmarshal(raw, &meta); err != nil {
			return pantryStore{}, true, err
		}
		for k, v := range meta {
			if !isEmptyPantryMeta(v) {
				store.Meta[k] = v
			}
		}
	} else if !os.IsNotExist(err) {
		return pantryStore{}, false, err
	}

	if raw, err := os.ReadFile(filepath.Join(dir, "pantry-boxes.json")); err == nil {
		foundAny = true
		var boxes []tools.PantryBox
		if err := json.Unmarshal(raw, &boxes); err != nil {
			return pantryStore{}, true, err
		}
		if boxes != nil {
			store.Boxes = boxes
		}
	} else if !os.IsNotExist(err) {
		return pantryStore{}, false, err
	}

	return store, foundAny, nil
}

func emptyPantryStore() pantryStore {
	return pantryStore{
		Items:          []runs.PantryItem{},
		Meta:           map[string]tools.PantryItemMeta{},
		Boxes:          []tools.PantryBox{},
		Vivarium:       []tools.VivariumCage{},
		TxLog:          []pantryTxRecord{},
		BoxStates:      map[string]pantryEntityState{},
		VivariumStates: map[string]pantryEntityState{},
		ItemStates:     map[string]pantryEntityState{},
	}
}

// loadPantryStore returns the cached pantryStore for dir when (absPath, size, modTimeNS)
// matches the on-disk pantry.jsonl file (0 disk reads & 0 JSON parses on warm cache hits).
// Callers must treat the returned slices/map as read-only or clone before mutating.
func loadPantryStore(dir string) (pantryStore, error) {
	if strings.TrimSpace(dir) == "" {
		return emptyPantryStore(), nil
	}
	absPath := pantryAbsPath(dir)
	fi, statErr := os.Stat(absPath)
	if statErr == nil {
		size := fi.Size()
		modNS := fi.ModTime().UnixNano()
		pantryStoreCacheMu.RLock()
		if entry, ok := pantryStoreCache[absPath]; ok && entry.size == size && entry.modTimeNS == modNS {
			st := entry.store
			pantryStoreCacheMu.RUnlock()
			return st, nil
		}
		pantryStoreCacheMu.RUnlock()

		raw, err := os.ReadFile(absPath)
		if err != nil {
			return emptyPantryStore(), err
		}
		parsed, deltaLines, err := parsePantryJSONLWithStats(raw)
		if err != nil {
			pantryStoreCacheMu.Lock()
			delete(pantryStoreCache, absPath)
			pantryStoreCacheMu.Unlock()
			return emptyPantryStore(), err
		}
		endsWithNL := len(raw) == 0 || raw[len(raw)-1] == '\n'
		entry := buildPantryCacheEntry(parsed, size, modNS, deltaLines, endsWithNL)
		pantryStoreCacheMu.Lock()
		pantryStoreCache[absPath] = entry
		pantryStoreCacheMu.Unlock()
		return entry.store, nil
	}
	if !os.IsNotExist(statErr) {
		return emptyPantryStore(), statErr
	}
	pantryStoreCacheMu.Lock()
	delete(pantryStoreCache, absPath)
	pantryStoreCacheMu.Unlock()

	// Seamless one-time migration if legacy 3-file JSON exists in this directory.
	legacy, found, lErr := loadLegacyPantryFiles(dir)
	if lErr != nil {
		return emptyPantryStore(), lErr
	}
	if found {
		_ = savePantryStore(dir, legacy)
		return legacy, nil
	}
	return emptyPantryStore(), nil
}

// loadPantryStoreEntryLocked returns the live cache entry for an existing pantry.jsonl.
// Returns (nil, false, nil) when pantry.jsonl does not yet exist on disk.
// Caller must hold pantryStoreCacheMu.Lock().
func loadPantryStoreEntryLocked(absPath, dir string) (*pantryCacheEntry, bool, error) {
	fi, statErr := os.Stat(absPath)
	if statErr == nil {
		size := fi.Size()
		modNS := fi.ModTime().UnixNano()
		if entry, ok := pantryStoreCache[absPath]; ok && entry.size == size && entry.modTimeNS == modNS {
			return entry, true, nil
		}
		raw, err := os.ReadFile(absPath)
		if err != nil {
			return nil, true, err
		}
		parsed, deltaLines, err := parsePantryJSONLWithStats(raw)
		if err != nil {
			delete(pantryStoreCache, absPath)
			return nil, true, err
		}
		endsWithNL := len(raw) == 0 || raw[len(raw)-1] == '\n'
		entry := buildPantryCacheEntry(parsed, size, modNS, deltaLines, endsWithNL)
		pantryStoreCache[absPath] = entry
		return entry, true, nil
	}
	if !os.IsNotExist(statErr) {
		return nil, false, statErr
	}
	delete(pantryStoreCache, absPath)
	legacy, found, lErr := loadLegacyPantryFiles(dir)
	if lErr != nil {
		return nil, false, lErr
	}
	if found {
		if err := savePantryStoreLocked(absPath, dir, legacy); err != nil {
			return nil, false, err
		}
		return pantryStoreCache[absPath], true, nil
	}
	return nil, false, nil
}

func savePantryStoreLocked(absPath, dir string, store pantryStore) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cloned := clonePantryStore(store)
	raw, err := marshalPantryJSONL(cloned)
	if err != nil {
		return err
	}
	if err := asterdoc.WriteFileAtomic(absPath, raw); err != nil {
		return err
	}
	var size, modNS int64
	if fi, err := os.Stat(absPath); err == nil {
		size = fi.Size()
		modNS = fi.ModTime().UnixNano()
	}
	pantryStoreCache[absPath] = buildPantryCacheEntry(cloned, size, modNS, 0, true)
	return nil
}

func savePantryStore(dir string, store pantryStore) error {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	absPath := pantryAbsPath(dir)
	pantryStoreCacheMu.Lock()
	defer pantryStoreCacheMu.Unlock()
	return savePantryStoreLocked(absPath, dir, store)
}

// appendPantryDeltasLocked appends one or more JSONL record lines in a single
// O(1) append write, updates the in-memory stat cache (size, modTimeNS,
// deltaLines), and triggers canonical sorted compaction only when deltaLines
// exceeds max(64, totalRecords).
// Caller must hold pantryStoreCacheMu.Lock().
func appendPantryDeltasLocked(absPath, dir string, entry *pantryCacheEntry, records []any, apply func(*pantryCacheEntry)) error {
	if len(records) == 0 {
		return nil
	}
	var buf bytes.Buffer
	if entry != nil && !entry.endsWithNL && entry.size > 0 {
		buf.WriteByte('\n')
	}
	for _, rec := range records {
		lineBytes, err := json.Marshal(rec)
		if err != nil {
			return err
		}
		buf.Write(lineBytes)
		buf.WriteByte('\n')
	}

	f, err := os.OpenFile(absPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		if os.IsNotExist(err) {
			if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
				return mkErr
			}
			f, err = os.OpenFile(absPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		}
		if err != nil {
			return err
		}
	}
	_, wErr := f.Write(buf.Bytes())
	var fi os.FileInfo
	var sErr error
	if wErr == nil {
		fi, sErr = f.Stat()
	}
	cErr := f.Close()
	if wErr != nil {
		return wErr
	}
	if cErr != nil {
		return cErr
	}

	if entry == nil {
		return nil
	}
	if apply != nil {
		apply(entry)
	}
	entry.deltaLines += len(records)
	entry.endsWithNL = true
	if sErr == nil && fi != nil {
		entry.size = fi.Size()
		entry.modTimeNS = fi.ModTime().UnixNano()
	} else {
		// Force reload on next access if stat failed.
		delete(pantryStoreCache, absPath)
		return nil
	}
	totalRecords := len(entry.store.Items) + len(entry.store.Boxes) + len(entry.store.Vivarium)
	compactLimit := max(64, totalRecords)
	if entry.deltaLines > compactLimit {
		return savePantryStoreLocked(absPath, dir, entry.store)
	}
	return nil
}

// appendPantryDeltaLocked appends a single JSONL record line in O(1) time.
// Caller must hold pantryStoreCacheMu.Lock().
func appendPantryDeltaLocked(absPath, dir string, entry *pantryCacheEntry, record any, apply func(*pantryCacheEntry)) error {
	return appendPantryDeltasLocked(absPath, dir, entry, []any{record}, apply)
}

// appendPantryDeltas appends one or more record lines to pantry.jsonl in O(1) time.
func appendPantryDeltas(dir string, records []any, apply func(*pantryCacheEntry)) error {
	if strings.TrimSpace(dir) == "" || len(records) == 0 {
		return nil
	}
	absPath := pantryAbsPath(dir)
	pantryStoreCacheMu.Lock()
	defer pantryStoreCacheMu.Unlock()
	entry, exists, err := loadPantryStoreEntryLocked(absPath, dir)
	if err != nil {
		return err
	}
	if !exists {
		st := emptyPantryStore()
		tmp := buildPantryCacheEntry(st, 0, 0, 0, true)
		if apply != nil {
			apply(tmp)
		}
		return savePantryStoreLocked(absPath, dir, tmp.store)
	}
	return appendPantryDeltasLocked(absPath, dir, entry, records, apply)
}

// appendPantryDelta appends a single record line to pantry.jsonl in O(1) time.
func appendPantryDelta(dir string, record any, apply func(*pantryCacheEntry)) error {
	return appendPantryDeltas(dir, []any{record}, apply)
}

func invalidatePantryCacheForDir(dir string) {
	if strings.TrimSpace(dir) == "" {
		return
	}
	absPath := pantryAbsPath(dir)
	pantryStoreCacheMu.Lock()
	delete(pantryStoreCache, absPath)
	pantryStoreCacheMu.Unlock()
}

func nextPantrySeq(items []runs.PantryItem) int {
	maxSeq := 0
	for _, it := range items {
		code := strings.ToUpper(strings.TrimSpace(it.LabelCode))
		if strings.HasPrefix(code, "PN-") {
			if n, err := strconv.Atoi(strings.TrimPrefix(code, "PN-")); err == nil && n > maxSeq {
				maxSeq = n
			}
		}
	}
	if maxSeq < len(items) {
		maxSeq = len(items)
	}
	return maxSeq + 1
}

func computePantryDerived(it runs.PantryItem, today time.Time) runs.PantryItem {
	it.ExpiresOn = ""
	it.DaysRemaining = nil
	it.ExpiryBasis = ""

	var anchor string
	var shelf uint32
	if strings.TrimSpace(it.OpenedOn) != "" && it.OpenedShelfLifeDays != nil && *it.OpenedShelfLifeDays > 0 {
		anchor = strings.TrimSpace(it.OpenedOn)
		shelf = *it.OpenedShelfLifeDays
		it.ExpiryBasis = "opened_shelf_life"
	} else if it.ShelfLifeDays != nil && *it.ShelfLifeDays > 0 {
		anchor = firstNonEmpty(strings.TrimSpace(it.PurchasedOn), strings.TrimSpace(it.OpenedOn))
		shelf = *it.ShelfLifeDays
		if anchor != "" {
			it.ExpiryBasis = "shelf_life"
		}
	}

	if anchor != "" && shelf > 0 {
		if baseDate, err := reagent.ParseLocalYMD(anchor, time.Local); err == nil {
			expDate := baseDate.AddDate(0, 0, int(shelf))
			it.ExpiresOn = expDate.Format("2006-01-02")
			rem := int64(expDate.Sub(today).Hours() / 24)
			it.DaysRemaining = &rem
		}
	}

	switch {
	case it.Exhausted:
		it.Status = "exhausted"
	case it.DaysRemaining != nil && *it.DaysRemaining < 0:
		it.Status = "expired"
	case it.DaysRemaining != nil && *it.DaysRemaining <= int64(pantryNearExpiryWindowDays):
		it.Status = "near_expiry"
	case strings.TrimSpace(it.OpenedOn) != "":
		it.Status = "opened"
	default:
		it.Status = "unopened"
	}
	return it
}

func (a *app) localListPantry() (runs.PantryLedger, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	store, err := loadPantryStore(a.pantryDataDir())
	if err != nil {
		return runs.PantryLedger{}, err
	}
	items := make([]runs.PantryItem, 0, len(store.Items))
	for _, it := range store.Items {
		items = append(items, computePantryDerived(it, today))
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].UpdatedAt != items[j].UpdatedAt {
			return items[i].UpdatedAt > items[j].UpdatedAt
		}
		return items[i].Name < items[j].Name
	})
	return runs.PantryLedger{
		AsOf:           today.Format("2006-01-02"),
		NearExpiryDays: pantryNearExpiryWindowDays,
		Items:          items,
	}, nil
}

func (a *app) localUpsertPantry(input runs.PantryUpsert) (runs.PantryItem, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return runs.PantryItem{}, fmt.Errorf("请输入试剂或耗材名称")
	}
	dir := a.pantryDataDir()
	absPath := pantryAbsPath(dir)
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	nowRFC := now.UTC().Format(time.RFC3339)

	pantryStoreCacheMu.Lock()
	defer pantryStoreCacheMu.Unlock()

	entry, exists, err := loadPantryStoreEntryLocked(absPath, dir)
	if err != nil {
		return runs.PantryItem{}, err
	}
	if !exists {
		st := emptyPantryStore()
		if strings.TrimSpace(input.ID) != "" {
			return runs.PantryItem{}, fmt.Errorf("未找到试剂条目：%s", input.ID)
		}
		saved := runs.PantryItem{
			ID:                  fmt.Sprintf("pantry-%d-1", now.UnixMilli()),
			LabelCode:           "PN-001",
			ProjectID:           input.ProjectID,
			Name:                name,
			Location:            strings.TrimSpace(input.Location),
			PurchasedOn:         strings.TrimSpace(input.PurchasedOn),
			OpenedOn:            strings.TrimSpace(input.OpenedOn),
			ShelfLifeDays:       input.ShelfLifeDays,
			OpenedShelfLifeDays: input.OpenedShelfLifeDays,
			Exhausted:           input.Exhausted,
			Revision:            1,
			CreatedAt:           nowRFC,
			UpdatedAt:           nowRFC,
		}
		saved = computePantryDerived(saved, today)
		st.Items = append(st.Items, saved)
		if err := savePantryStoreLocked(absPath, dir, st); err != nil {
			return runs.PantryItem{}, err
		}
		return saved, nil
	}

	idx := -1
	if strings.TrimSpace(input.ID) != "" {
		var ok bool
		idx, ok = entry.itemsByID[input.ID]
		if !ok {
			return runs.PantryItem{}, fmt.Errorf("未找到试剂条目：%s", input.ID)
		}
		if input.ExpectedRevision != nil && entry.store.Items[idx].Revision != *input.ExpectedRevision {
			return runs.PantryItem{}, fmt.Errorf("CONFLICT: 试剂条目已被其他操作更新，请刷新后重试")
		}
	}

	var saved runs.PantryItem
	var seqUsed int
	if idx >= 0 {
		prev := entry.store.Items[idx]
		saved = runs.PantryItem{
			ID:                  prev.ID,
			LabelCode:           prev.LabelCode,
			ProjectID:           firstNonEmpty(input.ProjectID, prev.ProjectID),
			Name:                name,
			Location:            strings.TrimSpace(input.Location),
			PurchasedOn:         strings.TrimSpace(input.PurchasedOn),
			OpenedOn:            strings.TrimSpace(input.OpenedOn),
			ShelfLifeDays:       input.ShelfLifeDays,
			OpenedShelfLifeDays: input.OpenedShelfLifeDays,
			Exhausted:           input.Exhausted,
			Revision:            prev.Revision + 1,
			CreatedAt:           prev.CreatedAt,
			UpdatedAt:           nowRFC,
		}
		saved = computePantryDerived(saved, today)
	} else {
		seqUsed = entry.maxSeq
		if seqUsed < len(entry.store.Items) {
			seqUsed = len(entry.store.Items)
		}
		seqUsed++
		saved = runs.PantryItem{
			ID:                  fmt.Sprintf("pantry-%d-%d", now.UnixMilli(), seqUsed),
			LabelCode:           fmt.Sprintf("PN-%03d", seqUsed),
			ProjectID:           input.ProjectID,
			Name:                name,
			Location:            strings.TrimSpace(input.Location),
			PurchasedOn:         strings.TrimSpace(input.PurchasedOn),
			OpenedOn:            strings.TrimSpace(input.OpenedOn),
			ShelfLifeDays:       input.ShelfLifeDays,
			OpenedShelfLifeDays: input.OpenedShelfLifeDays,
			Exhausted:           input.Exhausted,
			Revision:            1,
			CreatedAt:           nowRFC,
			UpdatedAt:           nowRFC,
		}
		saved = computePantryDerived(saved, today)
	}

	var metaPtr *tools.PantryItemMeta
	if m, ok := entry.store.Meta[saved.ID]; ok && !isEmptyPantryMeta(m) {
		mCopy := m
		metaPtr = &mCopy
	}
	rec := pantryReagentRecord{
		Type:                "reagent",
		ID:                  saved.ID,
		LabelCode:           saved.LabelCode,
		ProjectID:           saved.ProjectID,
		Name:                saved.Name,
		Location:            saved.Location,
		PurchasedOn:         saved.PurchasedOn,
		OpenedOn:            saved.OpenedOn,
		ShelfLifeDays:       saved.ShelfLifeDays,
		OpenedShelfLifeDays: saved.OpenedShelfLifeDays,
		Exhausted:           saved.Exhausted,
		Revision:            saved.Revision,
		CreatedAt:           saved.CreatedAt,
		UpdatedAt:           saved.UpdatedAt,
		Meta:                metaPtr,
	}
	if err := appendPantryDeltaLocked(absPath, dir, entry, rec, func(e *pantryCacheEntry) {
		if idx >= 0 {
			e.store.Items[idx] = saved
		} else {
			e.itemsByID[saved.ID] = len(e.store.Items)
			e.store.Items = append(e.store.Items, saved)
			if seqUsed > e.maxSeq {
				e.maxSeq = seqUsed
			}
		}
	}); err != nil {
		return runs.PantryItem{}, err
	}
	return saved, nil
}

func (a *app) localDeletePantry(input runs.PantryDelete) error {
	if strings.TrimSpace(input.ID) == "" {
		return fmt.Errorf("缺少待删除试剂 ID")
	}
	dir := a.pantryDataDir()
	absPath := pantryAbsPath(dir)
	pantryStoreCacheMu.Lock()
	defer pantryStoreCacheMu.Unlock()

	entry, exists, err := loadPantryStoreEntryLocked(absPath, dir)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("未找到试剂条目：%s", input.ID)
	}
	idx, ok := entry.itemsByID[input.ID]
	if !ok {
		return fmt.Errorf("未找到试剂条目：%s", input.ID)
	}
	if input.ExpectedRevision != nil && entry.store.Items[idx].Revision != *input.ExpectedRevision {
		return fmt.Errorf("试剂条目已被其他操作更新，请刷新后重试")
	}
	next := clonePantryStore(entry.store)
	next.Items = append(next.Items[:idx], next.Items[idx+1:]...)
	delete(next.Meta, input.ID)
	return savePantryStoreLocked(absPath, dir, next)
}

func (a *app) localExportPantryLabels() (runs.PantryLabels, error) {
	ledger, err := a.localListPantry()
	if err != nil {
		return runs.PantryLabels{}, err
	}
	labels := make([]runs.PantryLabel, 0, len(ledger.Items))
	for _, it := range ledger.Items {
		labels = append(labels, runs.PantryLabel{
			LabelCode:     it.LabelCode,
			PantryItemID:  it.ID,
			Name:          it.Name,
			Location:      it.Location,
			Status:        it.Status,
			ExpiresOn:     it.ExpiresOn,
			DaysRemaining: it.DaysRemaining,
			Revision:      it.Revision,
		})
	}
	return runs.PantryLabels{
		SchemaVersion:  1,
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339),
		AsOf:           ledger.AsOf,
		NearExpiryDays: ledger.NearExpiryDays,
		Labels:         labels,
	}, nil
}

func pantryMetaEqual(a, b tools.PantryItemMeta) bool {
	return a.ItemType == b.ItemType &&
		a.SampleKind == b.SampleKind &&
		a.Passage == b.Passage &&
		a.FrozenOn == b.FrozenOn &&
		a.CryoMedium == b.CryoMedium &&
		a.Concentration == b.Concentration &&
		a.Operator == b.Operator &&
		a.VesselID == b.VesselID &&
		a.CustomStickerRel == b.CustomStickerRel &&
		a.Vendor == b.Vendor &&
		a.CatalogNo == b.CatalogNo &&
		a.LotNo == b.LotNo &&
		a.VolumeNote == b.VolumeNote &&
		a.ProductURL == b.ProductURL &&
		a.Notes == b.Notes &&
		a.BoxID == b.BoxID &&
		a.BoxSlot == b.BoxSlot &&
		a.RemainingQty == b.RemainingQty &&
		a.QtyUnit == b.QtyUnit &&
		a.LowStockThreshold == b.LowStockThreshold &&
		a.ExpiresOn == b.ExpiresOn &&
		a.RestockBy == b.RestockBy &&
		slices.Equal(a.Manuals, b.Manuals) &&
		slices.Equal(a.BoxSlots, b.BoxSlots) &&
		slices.Equal(a.StockLedger, b.StockLedger)
}

func vivariumCageEqual(a, b tools.VivariumCage) bool {
	return a.ID == b.ID &&
		a.CageCode == b.CageCode &&
		a.Species == b.Species &&
		a.Strain == b.Strain &&
		a.Genotype == b.Genotype &&
		a.MaleCount == b.MaleCount &&
		a.FemaleCount == b.FemaleCount &&
		a.FacilityGrade == b.FacilityGrade &&
		a.Room == b.Room &&
		a.RackPos == b.RackPos &&
		a.DOB == b.DOB &&
		a.ArrivedOn == b.ArrivedOn &&
		a.QuarantineDays == b.QuarantineDays &&
		a.WeightG == b.WeightG &&
		a.IACUCNo == b.IACUCNo &&
		a.IACUCExpiresOn == b.IACUCExpiresOn &&
		a.Vendor == b.Vendor &&
		a.CertNo == b.CertNo &&
		a.IDMethod == b.IDMethod &&
		a.AnimalIDs == b.AnimalIDs &&
		a.Status == b.Status &&
		a.ExperimentRef == b.ExperimentRef &&
		a.Group == b.Group &&
		a.HealthNotes == b.HealthNotes &&
		a.UpdatedAt == b.UpdatedAt &&
		slices.Equal(a.WeightHistory, b.WeightHistory) &&
		slices.Equal(a.Milestones, b.Milestones) &&
		slices.Equal(a.IndividualWeights, b.IndividualWeights) &&
		slices.Equal(a.HarvestRefs, b.HarvestRefs) &&
		slices.Equal(a.Attritions, b.Attritions)
}

