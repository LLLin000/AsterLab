package nousadapter

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/tools"
	"asterlab-mygo-prototype/internal/vivarium"
	"asterlab-mygo-prototype/modules/runs"
	"github.com/LLLin000/AsterNous/pkg/host"
	"github.com/LLLin000/AsterNous/pkg/tx"
)

type pantryAdapter struct {
	a *adapter
}

func (p *pantryAdapter) Scheme() string { return "pantry" }

func (p *pantryAdapter) Actions() []string {
	return []string{
		"pantry.upsert",
		"pantry.batch_upsert",
		"pantry.delete",
		"pantry.dispense",
		"pantry.discard",
		"pantry.relocate",
		"pantry.deplete",
		"pantry.attach_manual",
		"pantry.box_upsert",
		"pantry.box_delete",
		"pantry.place_slots",
		"pantry.move_slot",
		"pantry.remove_slot",
		"pantry.export",
	}
}

type pantryItemView struct {
	ID                string                `json:"id"`
	LabelCode         string                `json:"label_code,omitempty"`
	Name              string                `json:"name"`
	Location          string                `json:"location,omitempty"`
	Status            string                `json:"status,omitempty"`
	PurchasedOn       string                `json:"purchased_on,omitempty"`
	OpenedOn          string                `json:"opened_on,omitempty"`
	ExpiresOn         string                `json:"expires_on,omitempty"`
	Exhausted         bool                  `json:"exhausted,omitempty"`
	Revision          int64                 `json:"revision,omitempty"`
	Vendor            string                `json:"vendor,omitempty"`
	CatalogNo         string                `json:"catalog_no,omitempty"`
	LotNo             string                `json:"lot_no,omitempty"`
	ItemType          string                `json:"item_type,omitempty"`
	SampleKind        string                `json:"sample_kind,omitempty"`
	RemainingQty      float64               `json:"remaining_qty,omitempty"`
	QtyUnit           string                `json:"qty_unit,omitempty"`
	LowStockThreshold float64               `json:"low_stock_threshold,omitempty"`
	BoxID             string                `json:"box_id,omitempty"`
	BoxSlot           string                `json:"box_slot,omitempty"`
	BoxSlots          []string              `json:"box_slots,omitempty"`
	Notes             string                `json:"notes,omitempty"`
	Meta              *tools.PantryItemMeta `json:"meta,omitempty"`
}

func (p *pantryAdapter) loadAll() ([]runs.PantryItem, map[string]tools.PantryItemMeta, []tools.PantryBox, error) {
	if p.a.p.Bridge != nil {
		ledger, meta, boxes, err := p.a.p.Bridge.ListPantry()
		return ledger.Items, meta, boxes, err
	}
	st, err := loadCanonicalPantryStoreReadOnly(p.a.p.vaultRoot())
	if err != nil {
		return nil, nil, nil, err
	}
	// If disk store is empty and legacy DocProvider.PantryItems closure is populated (e.g. unit tests),
	// project those items transparently without mutating the cached snapshot.
	if len(st.Items) == 0 && p.a.p.PantryItems != nil {
		legacy := p.a.p.PantryItems()
		projItems := make([]runs.PantryItem, 0, len(legacy))
		projMeta := make(map[string]tools.PantryItemMeta, len(legacy))
		for _, pe := range legacy {
			projItems = append(projItems, runs.PantryItem{
				ID:        pe.ID,
				Name:      pe.Name,
				Location:  pe.Location,
				Status:    pe.Status,
				ExpiresOn: pe.ExpiresOn,
			})
			if pe.Vendor != "" || pe.LotNumber != "" || pe.CatalogNumber != "" {
				projMeta[pe.ID] = tools.PantryItemMeta{
					Vendor:    pe.Vendor,
					LotNo:     pe.LotNumber,
					CatalogNo: pe.CatalogNumber,
				}
			}
		}
		return projItems, projMeta, st.Boxes, nil
	}
	return st.Items, st.Meta, st.Boxes, nil
}

func (p *pantryAdapter) selectedIDs() []string {
	if p.a.p.Bridge != nil {
		return p.a.p.Bridge.SelectedPantryIDs()
	}
	return p.a.headlessSelectedPantryIDs()
}

func effectivePantryItemStatus(it runs.PantryItem, meta tools.PantryItemMeta) string {
	st := it.Status
	if st == "" {
		if it.Exhausted {
			st = "exhausted"
		} else {
			st = "unopened"
		}
	}
	if meta.LowStockThreshold > 0 && meta.RemainingQty <= meta.LowStockThreshold && !it.Exhausted {
		st = "low"
	}
	return st
}

func effectivePantryExpiresOn(it runs.PantryItem, meta tools.PantryItemMeta) string {
	exp := strings.TrimSpace(meta.ExpiresOn)
	if exp == "" {
		exp = it.ExpiresOn
	}
	return exp
}

func toPantryItemView(it runs.PantryItem, meta tools.PantryItemMeta) pantryItemView {
	mc := meta
	return pantryItemView{
		ID:                it.ID,
		LabelCode:         it.LabelCode,
		Name:              it.Name,
		Location:          it.Location,
		Status:            effectivePantryItemStatus(it, meta),
		PurchasedOn:       it.PurchasedOn,
		OpenedOn:          it.OpenedOn,
		ExpiresOn:         effectivePantryExpiresOn(it, meta),
		Exhausted:         it.Exhausted,
		Revision:          it.Revision,
		Vendor:            meta.Vendor,
		CatalogNo:         meta.CatalogNo,
		LotNo:             meta.LotNo,
		ItemType:          meta.ItemType,
		SampleKind:        meta.SampleKind,
		RemainingQty:      meta.RemainingQty,
		QtyUnit:           meta.QtyUnit,
		LowStockThreshold: meta.LowStockThreshold,
		BoxID:             meta.BoxID,
		BoxSlot:           meta.BoxSlot,
		BoxSlots:          tools.ItemBoxSlots(meta),
		Notes:             meta.Notes,
		Meta:              &mc,
	}
}

func containsASCIILower(hay, needleLower string) bool {
	if len(needleLower) == 0 {
		return true
	}
	if len(hay) < len(needleLower) {
		return false
	}
	for i := 0; i < len(hay); i++ {
		if hay[i] >= 0x80 {
			return strings.Contains(strings.ToLower(hay), needleLower)
		}
	}
	n := len(needleLower)
	first := needleLower[0]
	limit := len(hay) - n
	for i := 0; i <= limit; i++ {
		c := hay[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != first {
			continue
		}
		matched := true
		for j := 1; j < n; j++ {
			hc := hay[i+j]
			if hc >= 'A' && hc <= 'Z' {
				hc += 'a' - 'A'
			}
			if hc != needleLower[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func isASCIIString(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

const (
	supportedPantryItemFilters = "status, location, zone, vendor, catalog_no, lot_no, item_type, type, sample_kind, box_id, expires_on, remaining_qty, qty, exhausted"
	supportedPantryBoxFilters  = "zone_key, zone, kind"
	supportedPantrySortFields  = "id, name, vendor, status, expires_on, remaining_qty, qty"
)

func validatePantryItemFilters(u host.ParsedURI) error {
	for k := range u.Filters {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "status", "location", "zone", "vendor", "brand", "manufacturer", "supplier",
			"catalog_no", "catalog_number", "catalog",
			"lot_no", "lot_number", "lot", "item_type", "type", "sample_kind",
			"box_id", "expires_on", "remaining_qty", "qty", "exhausted":
		default:
			return fmt.Errorf("[INVALID_FILTER] unsupported pantry filter %q | hint: supported filters are %s", k, supportedPantryItemFilters)
		}
	}
	for _, sp := range u.Sort {
		switch strings.ToLower(strings.TrimSpace(sp.Field)) {
		case "", "id", "name", "vendor", "status", "expires_on", "remaining_qty", "qty":
		default:
			return fmt.Errorf("[INVALID_FILTER] unsupported pantry sort field %q | hint: supported sort fields are %s", sp.Field, supportedPantrySortFields)
		}
	}
	return nil
}

func validatePantryBoxFilters(u host.ParsedURI) error {
	for k := range u.Filters {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "zone_key", "zone", "kind":
		default:
			return fmt.Errorf("[INVALID_FILTER] unsupported pantry box filter %q | hint: supported filters are %s", k, supportedPantryBoxFilters)
		}
	}
	return nil
}

func matchPantryItemFilters(it runs.PantryItem, meta tools.PantryItemMeta, u host.ParsedURI, qLower string, qASCII bool, qHasSpace bool) bool {
	status := ""
	statusComputed := false
	getStatus := func() string {
		if !statusComputed {
			status = effectivePantryItemStatus(it, meta)
			statusComputed = true
		}
		return status
	}

	for k, expr := range u.Filters {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "status":
			st := getStatus()
			if !matchStringFilterFast(st, expr) {
				// Legacy "low" includes exhausted.
				if !(u.LegacyAlias == "low" && strings.EqualFold(st, "exhausted")) {
					return false
				}
			}
		case "location", "zone":
			if !matchStringFilterFast(it.Location, expr) {
				return false
			}
		case "vendor", "brand", "manufacturer", "supplier":
			if !matchStringFilterFast(meta.Vendor, expr) {
				return false
			}
		case "catalog_no", "catalog_number", "catalog":
			if !matchStringFilterFast(meta.CatalogNo, expr) {
				return false
			}
		case "lot_no", "lot_number", "lot":
			if !matchStringFilterFast(meta.LotNo, expr) {
				return false
			}
		case "item_type", "type":
			if !matchStringFilterFast(meta.ItemType, expr) {
				return false
			}
		case "sample_kind":
			if !matchStringFilterFast(meta.SampleKind, expr) {
				return false
			}
		case "box_id":
			if !matchStringFilterFast(meta.BoxID, expr) {
				return false
			}
		case "expires_on":
			if !matchStringFilterFast(effectivePantryExpiresOn(it, meta), expr) {
				return false
			}
		case "remaining_qty", "qty":
			if !host.MatchFloatFilter(meta.RemainingQty, expr) {
				return false
			}
		case "exhausted":
			if !host.MatchFilter(it.Exhausted, expr) {
				return false
			}
		default:
			return false
		}
	}

	if qLower != "" {
		st := getStatus()
		if qHasSpace {
			hay := strings.ToLower(strings.Join([]string{
				it.ID, it.LabelCode, it.Name, it.Location, st,
				meta.Vendor, meta.CatalogNo, meta.LotNo, meta.ItemType, meta.SampleKind, meta.BoxID, meta.Notes,
			}, " "))
			if !strings.Contains(hay, qLower) {
				return false
			}
		} else if qASCII {
			if !containsASCIILower(it.Name, qLower) &&
				!containsASCIILower(it.ID, qLower) &&
				!containsASCIILower(it.LabelCode, qLower) &&
				!containsASCIILower(it.Location, qLower) &&
				!containsASCIILower(st, qLower) &&
				!containsASCIILower(meta.Vendor, qLower) &&
				!containsASCIILower(meta.CatalogNo, qLower) &&
				!containsASCIILower(meta.LotNo, qLower) &&
				!containsASCIILower(meta.ItemType, qLower) &&
				!containsASCIILower(meta.SampleKind, qLower) &&
				!containsASCIILower(meta.BoxID, qLower) &&
				!containsASCIILower(meta.Notes, qLower) {
				return false
			}
		} else {
			if !strings.Contains(strings.ToLower(it.Name), qLower) &&
				!strings.Contains(strings.ToLower(it.ID), qLower) &&
				!strings.Contains(strings.ToLower(it.LabelCode), qLower) &&
				!strings.Contains(strings.ToLower(it.Location), qLower) &&
				!strings.Contains(strings.ToLower(st), qLower) &&
				!strings.Contains(strings.ToLower(meta.Vendor), qLower) &&
				!strings.Contains(strings.ToLower(meta.CatalogNo), qLower) &&
				!strings.Contains(strings.ToLower(meta.LotNo), qLower) &&
				!strings.Contains(strings.ToLower(meta.ItemType), qLower) &&
				!strings.Contains(strings.ToLower(meta.SampleKind), qLower) &&
				!strings.Contains(strings.ToLower(meta.BoxID), qLower) &&
				!strings.Contains(strings.ToLower(meta.Notes), qLower) {
				return false
			}
		}
	}
	return true
}

func findPantryItemIdx(items []runs.PantryItem, idOrCode string) (int, runs.PantryItem, bool) {
	want := strings.TrimSpace(idOrCode)
	for i, it := range items {
		if it.ID == want {
			return i, it, true
		}
	}
	for i, it := range items {
		if strings.EqualFold(strings.TrimSpace(it.LabelCode), want) {
			return i, it, true
		}
	}
	return -1, runs.PantryItem{}, false
}

func (p *pantryAdapter) Read(_ context.Context, u host.ParsedURI) (any, error) {
	if u.LegacyAlias == "matched" && p.a.p.MatchedReagents != nil {
		items := p.a.p.MatchedReagents()
		return map[string]any{
			"engine": "asterlab-live",
			"view":   "matched",
			"total":  len(items),
			"items":  paginateSlice(items, u.Offset, u.Limit),
		}, nil
	}

	items, metaMap, boxes, err := p.loadAll()
	if err != nil {
		return nil, err
	}

	// Box views: pantry://boxes, pantry://box/<id>, pantry://box/<id>/slots[/<slice>]
	if u.Collection == "boxes" || u.ResourceType == "box" {
		switch u.Selector {
		case host.SelectorSingle:
			for _, bx := range boxes {
				if bx.ID == u.ID || strings.EqualFold(bx.Name, u.ID) {
					return map[string]any{"engine": "asterlab-live", "box": bx, "slots": p.buildBoxSlots(bx, items, metaMap, nil)}, nil
				}
			}
			return nil, fmt.Errorf("[NOT_FOUND] pantry box %q not found", u.ID)
		case host.SelectorSubResource:
			for _, bx := range boxes {
				if bx.ID == u.ID || strings.EqualFold(bx.Name, u.ID) {
					return map[string]any{
						"engine": "asterlab-live",
						"box":    bx,
						"slots":  p.buildBoxSlots(bx, items, metaMap, u.SubSlice),
					}, nil
				}
			}
			return nil, fmt.Errorf("[NOT_FOUND] pantry box %q not found", u.ID)
		default:
			if err := validatePantryBoxFilters(u); err != nil {
				return nil, err
			}
			filtered := make([]tools.PantryBox, 0, len(boxes))
			for _, bx := range boxes {
				if u.Query != "" && !strings.Contains(strings.ToLower(bx.ID+" "+bx.Name+" "+bx.ZoneKey+" "+bx.ShelfPos), strings.ToLower(u.Query)) {
					continue
				}
				if expr, ok := u.Filters["zone_key"]; ok && !host.MatchStringFilter(bx.ZoneKey, expr) {
					continue
				}
				if expr, ok := u.Filters["zone"]; ok && !host.MatchStringFilter(bx.ZoneKey, expr) {
					continue
				}
				if expr, ok := u.Filters["kind"]; ok && !host.MatchStringFilter(string(bx.Kind), expr) {
					continue
				}
				filtered = append(filtered, bx)
			}
			return map[string]any{
				"engine": "asterlab-live",
				"total":  len(filtered),
				"boxes":  paginateSlice(filtered, u.Offset, u.Limit),
			}, nil
		}
	}

	switch u.Selector {
	case host.SelectorSelection:
		selIDs := p.selectedIDs()
		selSet := make(map[string]bool, len(selIDs))
		for _, id := range selIDs {
			selSet[id] = true
		}
		var matched []pantryItemView
		for _, it := range items {
			if selSet[it.ID] {
				matched = append(matched, toPantryItemView(it, metaMap[it.ID]))
			}
		}
		return map[string]any{
			"engine":       "asterlab-live",
			"selector":     "selection",
			"selected_ids": selIDs,
			"total":        len(matched),
			"items":        matched,
		}, nil

	case host.SelectorSingle:
		_, it, ok := findPantryItemIdx(items, u.ID)
		if !ok {
			return nil, fmt.Errorf("[NOT_FOUND] pantry item %q not found", u.ID)
		}
		return map[string]any{"engine": "asterlab-live", "item": toPantryItemView(it, metaMap[it.ID])}, nil

	case host.SelectorSubResource:
		_, it, ok := findPantryItemIdx(items, u.ID)
		if !ok {
			return nil, fmt.Errorf("[NOT_FOUND] pantry item %q not found", u.ID)
		}
		meta := metaMap[it.ID]
		switch u.SubResource {
		case "trace":
			if p.a.p.Bridge != nil {
				ref, traced := p.a.p.Bridge.TraceAnimalFromPantryItem(it.ID)
				return map[string]any{"item_id": it.ID, "traced": traced, "trace": ref}, nil
			}
			ref, traced := vivarium.ParseTraceLine(meta.Notes)
			return map[string]any{"item_id": it.ID, "traced": traced, "trace": ref}, nil
		case "ledger":
			return map[string]any{"item_id": it.ID, "remaining_qty": meta.RemainingQty, "qty_unit": meta.QtyUnit, "stock_ledger": meta.StockLedger}, nil
		default:
			return nil, fmt.Errorf("[INVALID_URI] unsupported pantry sub-resource %q", u.SubResource)
		}

	case host.SelectorMultiID:
		var matched []pantryItemView
		for _, id := range u.IDs {
			if _, it, ok := findPantryItemIdx(items, id); ok {
				matched = append(matched, toPantryItemView(it, metaMap[it.ID]))
			}
		}
		return map[string]any{"engine": "asterlab-live", "total": len(matched), "items": matched}, nil

	default:
		if err := validatePantryItemFilters(u); err != nil {
			return nil, err
		}
		qLower := strings.ToLower(strings.TrimSpace(u.Query))
		qASCII := isASCIIString(qLower)
		qHasSpace := strings.ContainsRune(qLower, ' ')
		initCap := len(items)
		if (len(u.Filters) > 0 || qLower != "") && initCap > 64 {
			initCap = 64
		}
		views := make([]pantryItemView, 0, initCap)
		for _, it := range items {
			meta := metaMap[it.ID]
			if matchPantryItemFilters(it, meta, u, qLower, qASCII, qHasSpace) {
				views = append(views, toPantryItemView(it, meta))
			}
		}
		sortBySpecs(views, u.Sort, func(a, b pantryItemView, field string) int {
			switch field {
			case "name":
				return strings.Compare(a.Name, b.Name)
			case "vendor":
				return strings.Compare(a.Vendor, b.Vendor)
			case "status":
				return strings.Compare(a.Status, b.Status)
			case "expires_on":
				return strings.Compare(a.ExpiresOn, b.ExpiresOn)
			case "remaining_qty", "qty":
				return cmpFloat(a.RemainingQty, b.RemainingQty)
			default:
				return strings.Compare(a.ID, b.ID)
			}
		})
		if u.CountOnly {
			res := map[string]any{"engine": "asterlab-live", "total": len(views)}
			if u.GroupBy != "" {
				res["groups"] = groupCounts(views, func(it pantryItemView) string { return pantryGroupKey(it, u.GroupBy) })
			}
			return res, nil
		}
		out := map[string]any{
			"engine": "asterlab-live",
			"view":   u.LegacyAlias,
			"total":  len(views),
			"items":  paginateSlice(views, u.Offset, u.Limit),
		}
		if u.GroupBy != "" {
			out["groups"] = groupCounts(views, func(it pantryItemView) string { return pantryGroupKey(it, u.GroupBy) })
		}
		return out, nil
	}
}

func pantryGroupKey(it pantryItemView, field string) string {
	switch strings.ToLower(strings.TrimSpace(field)) {
	case "status":
		return it.Status
	case "vendor", "brand", "manufacturer", "supplier":
		return it.Vendor
	case "location", "zone":
		return it.Location
	case "item_type", "type":
		return it.ItemType
	case "box_id":
		return it.BoxID
	default:
		return it.Status
	}
}

func (p *pantryAdapter) buildBoxSlots(box tools.PantryBox, items []runs.PantryItem, metaMap map[string]tools.PantryItemMeta, filterSlots []string) map[string]any {
	want := map[string]bool{}
	for _, sl := range filterSlots {
		if norm := tools.NormalizeBoxSlot(sl); norm != "" {
			want[norm] = true
		}
	}
	res := map[string]any{}
	for _, it := range items {
		m := metaMap[it.ID]
		if m.BoxID != box.ID {
			continue
		}
		for _, sl := range tools.ItemBoxSlots(m) {
			norm := tools.NormalizeBoxSlot(sl)
			if len(want) > 0 && !want[norm] {
				continue
			}
			res[norm] = map[string]any{
				"item_id":    it.ID,
				"label_code": it.LabelCode,
				"name":       it.Name,
				"lot_no":     m.LotNo,
			}
		}
	}
	return res
}

func (p *pantryAdapter) targetIDs(u host.ParsedURI, params map[string]any) []string {
	switch u.Selector {
	case host.SelectorSelection:
		return p.selectedIDs()
	case host.SelectorMultiID:
		return append([]string(nil), u.IDs...)
	case host.SelectorSingle, host.SelectorSubResource:
		if u.ID != "" {
			return []string{u.ID}
		}
	}
	if ids := stringSliceField(params, "item_ids", "ids"); len(ids) > 0 {
		return ids
	}
	if id := strField(params, "item_id", "id"); id != "" {
		return []string{id}
	}
	return nil
}

func buildPantryUpsertAndMeta(id string, base *runs.PantryItem, baseMeta tools.PantryItemMeta, params map[string]any) (runs.PantryUpsert, tools.PantryItemMeta) {
	up := runs.PantryUpsert{ID: id}
	if base != nil {
		up.ID = base.ID
		up.ProjectID = base.ProjectID
		up.Name = base.Name
		up.Location = base.Location
		up.PurchasedOn = base.PurchasedOn
		up.OpenedOn = base.OpenedOn
		up.ShelfLifeDays = base.ShelfLifeDays
		up.OpenedShelfLifeDays = base.OpenedShelfLifeDays
		up.Exhausted = base.Exhausted
	}
	if s := strField(params, "name"); s != "" {
		up.Name = s
	}
	if s := strField(params, "location"); s != "" {
		up.Location = s
	}
	if s := strField(params, "purchased_on", "purchasedOn"); s != "" {
		up.PurchasedOn = s
	}
	if s := strField(params, "opened_on", "openedOn"); s != "" {
		up.OpenedOn = s
	}
	if n, ok := intField(params, "shelf_life_days", "shelfLifeDays"); ok && n > 0 {
		v := uint32(n)
		up.ShelfLifeDays = &v
	}
	if n, ok := intField(params, "opened_shelf_life_days", "openedShelfLifeDays"); ok && n > 0 {
		v := uint32(n)
		up.OpenedShelfLifeDays = &v
	}
	if b, ok := boolField(params, "exhausted"); ok {
		up.Exhausted = b
	}

	meta := baseMeta
	if s := strField(params, "vendor", "brand", "manufacturer", "supplier"); s != "" {
		meta.Vendor = s
	}
	if s := strField(params, "catalog_no", "catalog_number", "catalogNo"); s != "" {
		meta.CatalogNo = s
	}
	if s := strField(params, "lot_no", "lot_number", "lotNo"); s != "" {
		meta.LotNo = s
	}
	if s := strField(params, "item_type", "itemType"); s != "" {
		meta.ItemType = s
	}
	if s := strField(params, "sample_kind", "sampleKind"); s != "" {
		meta.SampleKind = s
	}
	if s := strField(params, "concentration"); s != "" {
		meta.Concentration = s
	}
	if s := strField(params, "operator"); s != "" {
		meta.Operator = s
	}
	if s := strField(params, "volume_note", "volumeNote"); s != "" {
		meta.VolumeNote = s
	}
	if s := strField(params, "product_url", "productUrl", "url"); s != "" {
		meta.ProductURL = s
	}
	if s := strField(params, "notes", "note"); s != "" {
		meta.Notes = s
	}
	if s := strField(params, "expires_on", "expiresOn"); s != "" {
		meta.ExpiresOn = s
	}
	if s := strField(params, "restock_by", "restockBy"); s != "" {
		meta.RestockBy = s
	}
	if f, ok := floatField(params, "remaining_qty", "remainingQty"); ok {
		meta.RemainingQty = f
	}
	if s := strField(params, "qty_unit", "qtyUnit", "unit"); s != "" {
		meta.QtyUnit = s
	}
	if f, ok := floatField(params, "low_stock_threshold", "lowStockThreshold"); ok {
		meta.LowStockThreshold = f
	}
	if s := strField(params, "box_id", "boxId"); s != "" {
		meta.BoxID = s
	}
	if s := strField(params, "box_slot", "boxSlot"); s != "" {
		meta.BoxSlot = tools.NormalizeBoxSlot(s)
	}
	return up, meta
}

func (p *pantryAdapter) Prepare(_ context.Context, action string, u host.ParsedURI, params map[string]any) (*host.WorkspaceEditPrepared, error) {
	payload := cloneMap(params)
	if u.Raw != "" {
		payload["_target_uri"] = u.Raw
	}
	ids := p.targetIDs(u, params)
	if len(ids) > 0 {
		payload["_item_ids"] = ids
	}
	if len(u.SubSlice) > 0 {
		payload["_sub_slice"] = append([]string(nil), u.SubSlice...)
	}
	if u.ResourceType == "box" && u.ID != "" {
		payload["_box_id"] = u.ID
	}

	var oldStr, newStr, summary string
	autoApprove := false

	switch action {
	case "pantry.upsert":
		var id string
		if len(ids) > 0 {
			id = ids[0]
		}
		var basePtr *runs.PantryItem
		var baseMeta tools.PantryItemMeta
		if id != "" {
			items, metaMap, _, err := p.loadAll()
			if err != nil {
				return nil, err
			}
			if _, cur, ok := findPantryItemIdx(items, id); ok {
				cp := cur
				basePtr = &cp
				baseMeta = metaMap[cur.ID]
				ob, _ := json.MarshalIndent(toPantryItemView(cur, baseMeta), "", "  ")
				oldStr = string(ob) + "\n"
			}
		}
		up, meta := buildPantryUpsertAndMeta(id, basePtr, baseMeta, params)
		if strings.TrimSpace(up.Name) == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.upsert requires name")
		}
		nb, _ := json.MarshalIndent(map[string]any{"item": up, "meta": meta}, "", "  ")
		newStr = string(nb) + "\n"
		summary = fmt.Sprintf("Upsert pantry item %q", up.Name)

	case "pantry.batch_upsert":
		rawItems, ok := params["items"].([]any)
		if !ok || len(rawItems) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.batch_upsert requires non-empty items array")
		}
		nb, _ := json.MarshalIndent(rawItems, "", "  ")
		newStr = string(nb) + "\n"
		summary = fmt.Sprintf("Batch upsert %d pantry items", len(rawItems))

	case "pantry.delete":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.delete requires target item id(s)")
		}
		items, metaMap, _, _ := p.loadAll()
		var names []string
		var lines []string
		for _, id := range ids {
			if _, cur, ok := findPantryItemIdx(items, id); ok {
				label := firstNonEmptyStr(cur.Name, cur.LabelCode, id)
				names = append(names, label)
				m := metaMap[cur.ID]
				detail := label
				if cur.Location != "" {
					detail += "（位置：" + cur.Location + "）"
				}
				if m.RemainingQty > 0 {
					detail += fmt.Sprintf(" · 余量 %g %s", m.RemainingQty, firstNonEmptyStr(m.QtyUnit, "mL"))
				}
				lines = append(lines, "• "+detail)
			} else {
				names = append(names, id)
				lines = append(lines, "• "+id)
			}
		}
		summary = fmt.Sprintf("永久删除 %d 项试剂库存：%s", len(ids), strings.Join(names, "、"))
		preview := fmt.Sprintf("将永久删除以下 %d 项试剂库存记录（删除后无法恢复）：\n%s", len(ids), strings.Join(lines, "\n"))
		return &host.WorkspaceEditPrepared{
			Action:          action,
			Target:          u.Raw,
			Summary:         summary,
			DiffPreview:     preview,
			AutoApprove:     false,
			RequireApproval: true,
			Payload:         payload,
		}, nil

	case "pantry.dispense":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.dispense requires target item id")
		}
		qty, ok := floatField(params, "qty", "delta", "amount")
		if !ok || qty <= 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.dispense requires positive qty")
		}
		summary = fmt.Sprintf("Dispense %g %s from %s", qty, strField(params, "unit"), ids[0])
		newStr = summary + "\n"

	case "pantry.discard":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.discard requires target item id(s)")
		}
		if q, hasQ := floatField(params, "qty", "amount"); hasQ && q > 0 {
			summary = fmt.Sprintf("报废 %d 项试剂库存（各 %g %s）", len(ids), q, strField(params, "unit"))
		} else {
			summary = fmt.Sprintf("报废清理 %d 项试剂库存", len(ids))
		}
		newStr = summary + "\n"

	case "pantry.relocate":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.relocate requires target item id(s) or selection")
		}
		loc := strField(params, "location", "zone_key", "zone")
		if loc == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.relocate requires location or zone_key")
		}
		summary = fmt.Sprintf("Relocate %d pantry item(s) to %s", len(ids), loc)
		newStr = summary + "\n"

	case "pantry.deplete":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.deplete requires target item id(s) or selection")
		}
		summary = fmt.Sprintf("Mark %d pantry item(s) depleted", len(ids))
		newStr = summary + "\n"

	case "pantry.attach_manual":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.attach_manual requires target item id")
		}
		summary = fmt.Sprintf("Attach manual to pantry item %s", ids[0])
		nb, _ := json.MarshalIndent(params, "", "  ")
		newStr = string(nb) + "\n"

	case "pantry.box_upsert":
		bx := tools.PantryBox{ID: firstNonEmptyStr(strField(payload, "_box_id"), strField(params, "id", "box_id"))}
		if bx.ID != "" {
			_, _, boxes, err := p.loadAll()
			if err != nil {
				return nil, err
			}
			for _, cur := range boxes {
				if cur.ID == bx.ID {
					bx = cur
					ob, _ := json.MarshalIndent(cur, "", "  ")
					oldStr = string(ob) + "\n"
					break
				}
			}
		}
		if s := strField(params, "name"); s != "" {
			bx.Name = s
		}
		if s := strField(params, "kind"); s != "" {
			bx.Kind = tools.PantryBoxKind(s)
		}
		if s := strField(params, "zone_key", "zoneKey"); s != "" {
			bx.ZoneKey = s
		}
		if s := strField(params, "canister"); s != "" {
			bx.Canister = s
		}
		if s := strField(params, "rack"); s != "" {
			bx.Rack = s
		}
		if s := strField(params, "shelf_pos", "shelfPos"); s != "" {
			bx.ShelfPos = s
		}
		if n, ok := intField(params, "rows"); ok && n > 0 {
			bx.Rows = n
		}
		if n, ok := intField(params, "cols"); ok && n > 0 {
			bx.Cols = n
		}
		if s := strField(params, "notes"); s != "" {
			bx.Notes = s
		}
		if bx.Name == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.box_upsert requires name")
		}
		nb, _ := json.MarshalIndent(bx, "", "  ")
		newStr = string(nb) + "\n"
		summary = fmt.Sprintf("Upsert pantry box %q", bx.Name)

	case "pantry.box_delete":
		boxID := firstNonEmptyStr(strField(payload, "_box_id"), strField(params, "box_id", "id"))
		if boxID == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.box_delete requires box_id")
		}
		boxLabel := boxID
		zoneLabel := ""
		if _, _, boxes, err := p.loadAll(); err == nil {
			for _, cur := range boxes {
				if cur.ID == boxID || strings.EqualFold(cur.Name, boxID) {
					boxLabel = firstNonEmptyStr(cur.Name, cur.ID)
					zoneLabel = cur.ZoneKey
					break
				}
			}
		}
		summary = fmt.Sprintf("删除冻存盒「%s」", boxLabel)
		preview := fmt.Sprintf("将永久删除冻存盒「%s」（删除后盒内槽位绑定将解除，不可恢复）", boxLabel)
		if zoneLabel != "" {
			preview += fmt.Sprintf("\n温区位置：%s", zoneLabel)
		}
		return &host.WorkspaceEditPrepared{
			Action:          action,
			Target:          u.Raw,
			Summary:         summary,
			DiffPreview:     preview,
			AutoApprove:     false,
			RequireApproval: true,
			Payload:         payload,
		}, nil

	case "pantry.place_slots":
		boxID := firstNonEmptyStr(strField(payload, "_box_id"), strField(params, "box_id"))
		itemID := strField(params, "item_id")
		slots := stringSliceField(params, "slots")
		if len(slots) == 0 {
			slots = u.SubSlice
		}
		if boxID == "" || itemID == "" || len(slots) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.place_slots requires box_id, item_id, and slots")
		}
		payload["_box_id"] = boxID
		payload["_slots"] = slots
		summary = fmt.Sprintf("Place %s in box %s slots %v", itemID, boxID, slots)
		newStr = summary + "\n"

	case "pantry.move_slot":
		boxID := firstNonEmptyStr(strField(payload, "_box_id"), strField(params, "box_id"))
		fromSlot := strField(params, "from_slot", "from")
		toSlot := strField(params, "to_slot", "to")
		if boxID == "" || fromSlot == "" || toSlot == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.move_slot requires box_id, from_slot, and to_slot")
		}
		payload["_box_id"] = boxID
		summary = fmt.Sprintf("Move slot %s -> %s in box %s", fromSlot, toSlot, boxID)
		newStr = summary + "\n"

	case "pantry.remove_slot":
		boxID := firstNonEmptyStr(strField(payload, "_box_id"), strField(params, "box_id"))
		slots := stringSliceField(params, "slots")
		if len(slots) == 0 {
			slots = u.SubSlice
		}
		if boxID == "" && strField(params, "item_id") == "" {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.remove_slot requires box_id or item_id")
		}
		payload["_box_id"] = boxID
		payload["_slots"] = slots
		summary = fmt.Sprintf("Remove slot(s) %v from box %s", slots, boxID)
		oldStr = summary + "\n"

	case "pantry.export":
		autoApprove = true
		summary = fmt.Sprintf("Export pantry inventory (%s)", firstNonEmptyStr(strField(params, "format"), "csv"))
		newStr = summary + "\n"

	default:
		return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported pantry action %q", action)
	}

	diff := tx.UnifiedDiff(oldStr, newStr, ".asterlab/pantry.jsonl")
	if strings.TrimSpace(diff) == "" {
		diff = summary
	}
	return &host.WorkspaceEditPrepared{
		Action:      action,
		Target:      u.Raw,
		Summary:     summary,
		DiffPreview: diff,
		AutoApprove: autoApprove,
		Payload:     payload,
	}, nil
}

func (p *pantryAdapter) upsertOne(id string, params map[string]any) (runs.PantryItem, tools.PantryItemMeta, error) {
	items, metaMap, _, err := p.loadAll()
	if err != nil {
		return runs.PantryItem{}, tools.PantryItemMeta{}, err
	}
	var basePtr *runs.PantryItem
	var baseMeta tools.PantryItemMeta
	if id != "" {
		if _, cur, ok := findPantryItemIdx(items, id); ok {
			cp := clonePantryItem(cur)
			basePtr = &cp
			baseMeta = clonePantryItemMeta(metaMap[cur.ID])
		}
	}
	up, meta := buildPantryUpsertAndMeta(id, basePtr, baseMeta, params)
	if strings.TrimSpace(up.Name) == "" {
		return runs.PantryItem{}, tools.PantryItemMeta{}, fmt.Errorf("[INVALID_ARGS] pantry item requires name")
	}
	if p.a.p.Bridge != nil {
		// Bridge's localUpsertPantry creates a fresh ID when basePtr == nil.
		if basePtr == nil {
			up.ID = ""
		}
		return p.a.p.Bridge.UpsertPantryItem(up, &meta)
	}
	st, err := loadCanonicalPantryStoreReadOnly(p.a.p.vaultRoot())
	if err != nil {
		return runs.PantryItem{}, tools.PantryItemMeta{}, err
	}
	now := time.Now()
	nowRFC := now.UTC().Format(time.RFC3339)
	_, existing, found := findPantryItemIdx(st.Items, id)
	var saved runs.PantryItem
	if found {
		saved = clonePantryItem(existing)
		saved.Name = up.Name
		saved.Location = up.Location
		saved.PurchasedOn = up.PurchasedOn
		saved.OpenedOn = up.OpenedOn
		saved.ShelfLifeDays = up.ShelfLifeDays
		saved.OpenedShelfLifeDays = up.OpenedShelfLifeDays
		saved.Exhausted = up.Exhausted
		saved.Revision = existing.Revision + 1
		saved.UpdatedAt = nowRFC
		saved = derivePantryItemStatus(saved, now)
	} else {
		newID := id
		if newID == "" {
			newID = fmt.Sprintf("pantry-%d-%d", now.UnixMilli(), len(st.Items)+1)
		}
		saved = derivePantryItemStatus(runs.PantryItem{
			ID:                  newID,
			LabelCode:           nextCanonicalLabelCode(st.Items),
			Name:                up.Name,
			Location:            up.Location,
			PurchasedOn:         up.PurchasedOn,
			OpenedOn:            up.OpenedOn,
			ShelfLifeDays:       up.ShelfLifeDays,
			OpenedShelfLifeDays: up.OpenedShelfLifeDays,
			Exhausted:           up.Exhausted,
			Revision:            1,
			CreatedAt:           nowRFC,
			UpdatedAt:           nowRFC,
		}, now)
	}
	if err := appendCanonicalPantryDelta(p.a.p.vaultRoot(), canonicalPantryDelta{
		UpsertItems: []runs.PantryItem{saved},
		UpsertMeta:  map[string]tools.PantryItemMeta{saved.ID: meta},
	}); err != nil {
		return runs.PantryItem{}, tools.PantryItemMeta{}, err
	}
	return saved, meta, nil
}

func (p *pantryAdapter) Commit(_ context.Context, prepared *host.WorkspaceEditPrepared) (*host.WorkspaceEditResult, error) {
	params := prepared.Payload
	if params == nil {
		params = map[string]any{}
	}
	ids := stringSliceField(params, "_item_ids")

	switch prepared.Action {
	case "pantry.upsert":
		var id string
		if len(ids) > 0 {
			id = ids[0]
		}
		saved, meta, err := p.upsertOne(id, params)
		if err != nil {
			return nil, err
		}
		p.a.notifyWorkspaceMutated("pantry", saved.ID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Saved %s (%s)", saved.Name, saved.LabelCode),
			AffectedIDs: []string{saved.ID},
			Data:        map[string]any{"item": toPantryItemView(saved, meta)},
		}, nil

	case "pantry.batch_upsert":
		rawItems, _ := params["items"].([]any)
		var aff []string
		for _, raw := range rawItems {
			m, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			saved, _, err := p.upsertOne(strField(m, "id"), m)
			if err != nil {
				return nil, err
			}
			aff = append(aff, saved.ID)
		}
		p.a.notifyWorkspaceMutated("pantry", strings.Join(aff, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Batch upserted %d pantry items", len(aff)),
			AffectedIDs: aff,
		}, nil

	case "pantry.delete":
		var aff []string
		for _, id := range ids {
			if p.a.p.Bridge != nil {
				if err := p.a.p.Bridge.DeletePantryItem(id, nil); err != nil {
					return nil, err
				}
				aff = append(aff, id)
			} else {
				st, err := loadCanonicalPantryStore(p.a.p.vaultRoot())
				if err != nil {
					return nil, err
				}
				idx, cur, ok := findPantryItemIdx(st.Items, id)
				if !ok {
					return nil, fmt.Errorf("[NOT_FOUND] pantry item %q not found", id)
				}
				st.Items = append(st.Items[:idx], st.Items[idx+1:]...)
				delete(st.Meta, cur.ID)
				if err := saveCanonicalPantryStore(p.a.p.vaultRoot(), st); err != nil {
					return nil, err
				}
				aff = append(aff, cur.ID)
			}
		}
		p.a.notifyWorkspaceMutated("pantry", strings.Join(aff, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Deleted %d pantry item(s)", len(aff)),
			AffectedIDs: aff,
		}, nil

	case "pantry.dispense":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] missing item id")
		}
		qty, _ := floatField(params, "qty", "delta", "amount")
		unit := strField(params, "unit")
		op := strField(params, "operator")
		resolvedID := ids[0]
		var remQty float64
		var remUnit string
		if p.a.p.Bridge != nil {
			if err := p.a.p.Bridge.DispensePantryItem(ids[0], qty, unit, op); err != nil {
				return nil, err
			}
			if items, metaMap, _, lErr := p.loadAll(); lErr == nil {
				if _, cur, ok := findPantryItemIdx(items, ids[0]); ok {
					resolvedID = cur.ID
					m := metaMap[cur.ID]
					remQty = m.RemainingQty
					remUnit = firstNonEmptyStr(m.QtyUnit, unit, "mL")
				}
			}
		} else {
			cur, curMeta, ok, err := lookupCanonicalPantryItemAndMeta(p.a.p.vaultRoot(), ids[0])
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, fmt.Errorf("[NOT_FOUND] pantry item %q not found", ids[0])
			}
			resolvedID = cur.ID
			m := clonePantryItemMeta(curMeta)
			targetUnit := firstNonEmptyStr(m.QtyUnit, unit, "mL")
			srcUnit := firstNonEmptyStr(unit, targetUnit)
			conv, cErr := tools.ConvertQuantityUnit(qty, srcUnit, targetUnit)
			if cErr != nil {
				return nil, fmt.Errorf("[UNIT_MISMATCH] cannot dispense %g %s from stock in %s (%v) | hint: use a unit dimensionally compatible with %s", qty, srcUnit, targetUnit, cErr, targetUnit)
			}
			deduct := conv
			m.QtyUnit = targetUnit
			delta := -deduct
			clamped := false
			if m.RemainingQty+delta < 0 {
				delta = -m.RemainingQty
				clamped = true
			}
			note := strField(params, "note")
			if note == "" {
				if clamped {
					actualDisp := -delta
					if conv, cErr := tools.ConvertQuantityUnit(actualDisp, targetUnit, srcUnit); cErr == nil {
						actualDisp = conv
					}
					note = fmt.Sprintf("领用 %g %s（请求 %g %s，按实扣清）", actualDisp, srcUnit, qty, srcUnit)
				} else {
					note = fmt.Sprintf("领用 %g %s", qty, srcUnit)
				}
			}
			effOp := strings.TrimSpace(firstNonEmptyStr(op, m.Operator))
			if effOp != "" {
				note += " · 领用人:" + effOp
				m.Operator = effOp
			}
			reagent.ApplyTransaction(&m.RemainingQty, &m.StockLedger, reagent.StockTx{
				Kind:  reagent.TxOut,
				Delta: delta,
				Unit:  targetUnit,
				Note:  note,
			})
			if err := appendCanonicalPantryDelta(p.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertMeta: map[string]tools.PantryItemMeta{cur.ID: m},
			}); err != nil {
				return nil, err
			}
			remQty = m.RemainingQty
			remUnit = m.QtyUnit
		}
		p.a.notifyWorkspaceMutated("pantry", resolvedID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Dispensed %g %s from %s (remaining %g %s)", qty, firstNonEmptyStr(unit, remUnit), resolvedID, remQty, remUnit),
			AffectedIDs: []string{resolvedID},
			Data: map[string]any{
				"item_id":       resolvedID,
				"remaining_qty": remQty,
				"qty_unit":      remUnit,
			},
		}, nil

	case "pantry.discard":
		op := strField(params, "operator")
		reason := firstNonEmptyStr(strField(params, "reason"), "报废清理")
		partQty, hasPartQty := floatField(params, "qty", "amount")
		if hasPartQty && partQty <= 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.discard qty must be positive | hint: omit qty to discard all remaining stock")
		}
		discUnit := strField(params, "unit")
		if p.a.p.Bridge != nil {
			if !hasPartQty {
				for _, id := range ids {
					if err := p.a.p.Bridge.DiscardPantryItem(id, op); err != nil {
						return nil, err
					}
				}
			} else {
				items, metaMap, _, err := p.loadAll()
				if err != nil {
					return nil, err
				}
				for _, id := range ids {
					_, cur, ok := findPantryItemIdx(items, id)
					if !ok {
						return nil, fmt.Errorf("[NOT_FOUND] pantry item %q not found", id)
					}
					m := clonePantryItemMeta(metaMap[cur.ID])
					targetUnit := firstNonEmptyStr(m.QtyUnit, discUnit, "mL")
					srcUnit := firstNonEmptyStr(discUnit, targetUnit)
					deduct, cErr := tools.ConvertQuantityUnit(partQty, srcUnit, targetUnit)
					if cErr != nil {
						return nil, fmt.Errorf("[UNIT_MISMATCH] cannot discard %g %s from stock in %s (%v) | hint: use a unit dimensionally compatible with %s", partQty, srcUnit, targetUnit, cErr, targetUnit)
					}
					if deduct > m.RemainingQty {
						deduct = m.RemainingQty
					}
					note := fmt.Sprintf("%s（部分报废 %g %s）", reason, partQty, srcUnit)
					if op != "" {
						note += " · 操作人:" + op
					}
					m.QtyUnit = targetUnit
					reagent.ApplyTransaction(&m.RemainingQty, &m.StockLedger, reagent.StockTx{
						Kind:  reagent.TxDiscard,
						Delta: -deduct,
						Unit:  targetUnit,
						Note:  note,
					})
					exhausted := m.RemainingQty <= 0
					rev := cur.Revision
					if _, _, uErr := p.a.p.Bridge.UpsertPantryItem(runs.PantryUpsert{
						ID:                  cur.ID,
						Name:                cur.Name,
						Location:            cur.Location,
						PurchasedOn:         cur.PurchasedOn,
						OpenedOn:            cur.OpenedOn,
						ShelfLifeDays:       cur.ShelfLifeDays,
						OpenedShelfLifeDays: cur.OpenedShelfLifeDays,
						Exhausted:           exhausted,
						ExpectedRevision:    &rev,
					}, &m); uErr != nil {
						return nil, uErr
					}
				}
			}
		} else {
			st, err := loadCanonicalPantryStoreReadOnly(p.a.p.vaultRoot())
			if err != nil {
				return nil, err
			}
			var updItems []runs.PantryItem
			updMeta := make(map[string]tools.PantryItemMeta, len(ids))
			for _, id := range ids {
				_, cur, ok := findPantryItemIdx(st.Items, id)
				if !ok {
					return nil, fmt.Errorf("[NOT_FOUND] pantry item %q not found", id)
				}
				m := clonePantryItemMeta(st.Meta[cur.ID])
				targetUnit := firstNonEmptyStr(m.QtyUnit, discUnit, "mL")
				deduct := m.RemainingQty
				note := reason
				if hasPartQty {
					srcUnit := firstNonEmptyStr(discUnit, targetUnit)
					conv, cErr := tools.ConvertQuantityUnit(partQty, srcUnit, targetUnit)
					if cErr != nil {
						return nil, fmt.Errorf("[UNIT_MISMATCH] cannot discard %g %s from stock in %s (%v) | hint: use a unit dimensionally compatible with %s", partQty, srcUnit, targetUnit, cErr, targetUnit)
					}
					deduct = conv
					if deduct > m.RemainingQty {
						deduct = m.RemainingQty
					}
					note = fmt.Sprintf("%s（部分报废 %g %s）", reason, partQty, srcUnit)
				}
				if op != "" {
					note += " · 操作人:" + op
				}
				m.QtyUnit = targetUnit
				reagent.ApplyTransaction(&m.RemainingQty, &m.StockLedger, reagent.StockTx{
					Kind:  reagent.TxDiscard,
					Delta: -deduct,
					Unit:  targetUnit,
					Note:  note,
				})
				it := clonePantryItem(cur)
				if m.RemainingQty <= 0 {
					it.Exhausted = true
					it.Status = "exhausted"
				}
				updItems = append(updItems, it)
				updMeta[cur.ID] = m
			}
			if err := appendCanonicalPantryDelta(p.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertItems: updItems,
				UpsertMeta:  updMeta,
			}); err != nil {
				return nil, err
			}
		}
		p.a.notifyWorkspaceMutated("pantry", strings.Join(ids, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Discarded %d item(s)", len(ids)),
			AffectedIDs: ids,
		}, nil

	case "pantry.relocate":
		zoneKey := strField(params, "zone_key", "zone")
		loc := strField(params, "location")
		if p.a.p.Bridge != nil {
			n, err := p.a.p.Bridge.BatchRelocatePantry(ids, zoneKey, loc)
			if err != nil {
				return nil, err
			}
			p.a.notifyWorkspaceMutated("pantry", strings.Join(ids, ","))
			return &host.WorkspaceEditResult{
				OK:          true,
				Action:      prepared.Action,
				Target:      prepared.Target,
				Summary:     fmt.Sprintf("Relocated %d item(s)", n),
				AffectedIDs: ids,
			}, nil
		}
		st, err := loadCanonicalPantryStoreReadOnly(p.a.p.vaultRoot())
		if err != nil {
			return nil, err
		}
		targetLoc := firstNonEmptyStr(loc, zoneKey)
		var updItems []runs.PantryItem
		updMeta := make(map[string]tools.PantryItemMeta)
		bxID := strField(params, "box_id")
		sl := strField(params, "box_slot")
		for _, id := range ids {
			if _, cur, ok := findPantryItemIdx(st.Items, id); ok {
				it := clonePantryItem(cur)
				it.Location = targetLoc
				it.Revision++
				updItems = append(updItems, it)
				if bxID != "" {
					m := clonePantryItemMeta(st.Meta[cur.ID])
					m.BoxID = bxID
					if sl != "" {
						m.BoxSlot = tools.NormalizeBoxSlot(sl)
					}
					updMeta[cur.ID] = m
				}
			}
		}
		if len(updItems) <= 16 {
			if err := appendCanonicalPantryDelta(p.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertItems: updItems,
				UpsertMeta:  updMeta,
			}); err != nil {
				return nil, err
			}
		} else {
			full := cloneCanonicalPantryStore(st)
			for _, it := range updItems {
				if idx, _, ok := findPantryItemIdx(full.Items, it.ID); ok {
					full.Items[idx] = it
				}
			}
			for id, m := range updMeta {
				full.Meta[id] = m
			}
			if err := saveCanonicalPantryStore(p.a.p.vaultRoot(), full); err != nil {
				return nil, err
			}
		}
		p.a.notifyWorkspaceMutated("pantry", strings.Join(ids, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Relocated %d item(s) to %s", len(ids), targetLoc),
			AffectedIDs: ids,
		}, nil

	case "pantry.deplete":
		if p.a.p.Bridge != nil {
			n, err := p.a.p.Bridge.BatchDepletePantry(ids)
			if err != nil {
				return nil, err
			}
			p.a.notifyWorkspaceMutated("pantry", strings.Join(ids, ","))
			return &host.WorkspaceEditResult{
				OK:          true,
				Action:      prepared.Action,
				Target:      prepared.Target,
				Summary:     fmt.Sprintf("Depleted %d item(s)", n),
				AffectedIDs: ids,
			}, nil
		}
		st, err := loadCanonicalPantryStoreReadOnly(p.a.p.vaultRoot())
		if err != nil {
			return nil, err
		}
		var updItems []runs.PantryItem
		updMeta := make(map[string]tools.PantryItemMeta, len(ids))
		for _, id := range ids {
			if _, cur, ok := findPantryItemIdx(st.Items, id); ok {
				it := clonePantryItem(cur)
				it.Exhausted = true
				it.Status = "exhausted"
				updItems = append(updItems, it)
				m := clonePantryItemMeta(st.Meta[cur.ID])
				m.RemainingQty = 0
				updMeta[cur.ID] = m
			}
		}
		if len(updItems) <= 16 {
			if err := appendCanonicalPantryDelta(p.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertItems: updItems,
				UpsertMeta:  updMeta,
			}); err != nil {
				return nil, err
			}
		} else {
			full := cloneCanonicalPantryStore(st)
			for _, it := range updItems {
				if idx, _, ok := findPantryItemIdx(full.Items, it.ID); ok {
					full.Items[idx] = it
				}
			}
			for id, m := range updMeta {
				full.Meta[id] = m
			}
			if err := saveCanonicalPantryStore(p.a.p.vaultRoot(), full); err != nil {
				return nil, err
			}
		}
		p.a.notifyWorkspaceMutated("pantry", strings.Join(ids, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Depleted %d item(s)", len(ids)),
			AffectedIDs: ids,
		}, nil

	case "pantry.attach_manual":
		if len(ids) == 0 {
			return nil, fmt.Errorf("[INVALID_ARGS] missing item id")
		}
		items, metaMap, _, err := p.loadAll()
		if err != nil {
			return nil, err
		}
		_, cur, ok := findPantryItemIdx(items, ids[0])
		if !ok {
			return nil, fmt.Errorf("[NOT_FOUND] pantry item %q not found", ids[0])
		}
		m := clonePantryItemMeta(metaMap[cur.ID])
		if u := strField(params, "url"); u != "" {
			m.ProductURL = u
		}
		if fPath := strField(params, "path"); fPath != "" {
			m.Manuals = append(m.Manuals, tools.PantryManual{
				ID:        fmt.Sprintf("man-%d", time.Now().UnixNano()),
				FileName:  firstNonEmptyStr(strField(params, "title"), filepath.Base(fPath)),
				StoredRel: fPath,
				AddedOn:   time.Now().Format("2006-01-02"),
			})
		}
		if p.a.p.Bridge != nil {
			if _, _, err := p.a.p.Bridge.UpsertPantryItem(runs.PantryUpsert{
				ID:                  cur.ID,
				ProjectID:           cur.ProjectID,
				Name:                cur.Name,
				Location:            cur.Location,
				PurchasedOn:         cur.PurchasedOn,
				OpenedOn:            cur.OpenedOn,
				ShelfLifeDays:       cloneUint32Ptr(cur.ShelfLifeDays),
				OpenedShelfLifeDays: cloneUint32Ptr(cur.OpenedShelfLifeDays),
				Exhausted:           cur.Exhausted,
			}, &m); err != nil {
				return nil, err
			}
		} else {
			if err := appendCanonicalPantryDelta(p.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertMeta: map[string]tools.PantryItemMeta{cur.ID: m},
			}); err != nil {
				return nil, err
			}
		}
		p.a.notifyWorkspaceMutated("pantry", cur.ID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Attached manual to %s", cur.Name),
			AffectedIDs: []string{cur.ID},
		}, nil

	case "pantry.box_upsert":
		boxID := firstNonEmptyStr(strField(params, "_box_id"), strField(params, "id", "box_id"))
		bx := tools.PantryBox{ID: boxID}
		// Preserve existing box fields on partial update.
		if _, _, existingBoxes, lErr := p.loadAll(); lErr == nil && boxID != "" {
			for _, cur := range existingBoxes {
				if cur.ID == boxID {
					bx = cur
					break
				}
			}
		}
		if s := strField(params, "name"); s != "" {
			bx.Name = s
		}
		if s := strField(params, "kind"); s != "" {
			bx.Kind = tools.PantryBoxKind(s)
		}
		if s := strField(params, "zone_key", "zoneKey"); s != "" {
			bx.ZoneKey = s
		}
		if s := strField(params, "canister"); s != "" {
			bx.Canister = s
		}
		if s := strField(params, "rack"); s != "" {
			bx.Rack = s
		}
		if s := strField(params, "shelf_pos", "shelfPos"); s != "" {
			bx.ShelfPos = s
		}
		if s := strField(params, "notes"); s != "" {
			bx.Notes = s
		}
		if n, ok := intField(params, "rows"); ok && n > 0 {
			bx.Rows = n
		}
		if n, ok := intField(params, "cols"); ok && n > 0 {
			bx.Cols = n
		}
		spec := tools.LookupPantryBoxSpec(bx.Kind)
		if bx.Kind == "" {
			bx.Kind = spec.Kind
		}
		if bx.ZoneKey == "" {
			bx.ZoneKey = spec.DefaultZone
		}
		if bx.Rows <= 0 {
			bx.Rows = spec.DefaultRows
		}
		if bx.Cols <= 0 {
			bx.Cols = spec.DefaultCols
		}
		var saved tools.PantryBox
		if p.a.p.Bridge != nil {
			var err error
			saved, err = p.a.p.Bridge.UpsertPantryBox(bx)
			if err != nil {
				return nil, err
			}
		} else {
			if bx.ID == "" {
				bx.ID = fmt.Sprintf("box-%d", time.Now().UnixNano()%1000000)
			}
			if err := appendCanonicalPantryDelta(p.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertBoxes: []tools.PantryBox{bx},
			}); err != nil {
				return nil, err
			}
			saved = bx
		}
		p.a.notifyWorkspaceMutated("pantry", saved.ID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Saved box %s", saved.Name),
			AffectedIDs: []string{saved.ID},
			Data:        map[string]any{"box": saved},
		}, nil

	case "pantry.box_delete":
		boxID := firstNonEmptyStr(strField(params, "_box_id"), strField(params, "box_id", "id"))
		if p.a.p.Bridge != nil {
			if err := p.a.p.Bridge.DeletePantryBox(boxID); err != nil {
				return nil, err
			}
		} else {
			st, err := loadCanonicalPantryStore(p.a.p.vaultRoot())
			if err != nil {
				return nil, err
			}
			kept := make([]tools.PantryBox, 0, len(st.Boxes))
			for _, b := range st.Boxes {
				if b.ID != boxID {
					kept = append(kept, b)
				}
			}
			st.Boxes = kept
			for id, m := range st.Meta {
				if m.BoxID == boxID {
					m.BoxID = ""
					m.BoxSlot = ""
					m.BoxSlots = nil
					st.Meta[id] = m
				}
			}
			if err := saveCanonicalPantryStore(p.a.p.vaultRoot(), st); err != nil {
				return nil, err
			}
		}
		p.a.notifyWorkspaceMutated("pantry", boxID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Deleted box %s", boxID),
			AffectedIDs: []string{boxID},
		}, nil

	case "pantry.place_slots":
		boxID := firstNonEmptyStr(strField(params, "_box_id"), strField(params, "box_id"))
		itemID := strField(params, "item_id")
		slots := stringSliceField(params, "_slots", "slots")
		if p.a.p.Bridge != nil {
			if err := p.a.p.Bridge.PlacePantryInBoxSlots(itemID, boxID, slots, false); err != nil {
				return nil, err
			}
		} else {
			st, err := loadCanonicalPantryStoreReadOnly(p.a.p.vaultRoot())
			if err != nil {
				return nil, err
			}
			_, cur, ok := findPantryItemIdx(st.Items, itemID)
			if !ok {
				return nil, fmt.Errorf("[NOT_FOUND] pantry item %q not found", itemID)
			}
			normSlots := make([]string, 0, len(slots))
			for _, sl := range slots {
				normSlots = append(normSlots, tools.NormalizeBoxSlot(sl))
			}
			m := clonePantryItemMeta(st.Meta[cur.ID])
			m.BoxID = boxID
			m.BoxSlot = normSlots[0]
			if len(normSlots) > 1 {
				m.BoxSlots = normSlots
			} else {
				m.BoxSlots = nil
			}
			if err := appendCanonicalPantryDelta(p.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertMeta: map[string]tools.PantryItemMeta{cur.ID: m},
			}); err != nil {
				return nil, err
			}
		}
		p.a.notifyWorkspaceMutated("pantry", itemID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Placed %s into %s slots %v", itemID, boxID, slots),
			AffectedIDs: []string{itemID, boxID},
		}, nil

	case "pantry.move_slot":
		boxID := firstNonEmptyStr(strField(params, "_box_id"), strField(params, "box_id"))
		fromSlot := tools.NormalizeBoxSlot(strField(params, "from_slot", "from"))
		toSlot := tools.NormalizeBoxSlot(strField(params, "to_slot", "to"))
		itemID := strField(params, "item_id")
		if p.a.p.Bridge != nil {
			if itemID == "" {
				if _, metaMap, _, lErr := p.loadAll(); lErr == nil {
					for id, m := range metaMap {
						if m.BoxID != boxID {
							continue
						}
						for _, sl := range tools.ItemBoxSlots(m) {
							if tools.NormalizeBoxSlot(sl) == fromSlot {
								itemID = id
								break
							}
						}
						if itemID != "" {
							break
						}
					}
				}
			}
			if itemID == "" {
				return nil, fmt.Errorf("[NOT_FOUND] slot %s not occupied in box %s", fromSlot, boxID)
			}
			if err := p.a.p.Bridge.MovePantryBoxSlot(itemID, boxID, fromSlot, toSlot); err != nil {
				return nil, err
			}
		} else {
			st, err := loadCanonicalPantryStoreReadOnly(p.a.p.vaultRoot())
			if err != nil {
				return nil, err
			}
			moved := false
			var updatedMeta tools.PantryItemMeta
			for id, mOrig := range st.Meta {
				if mOrig.BoxID != boxID {
					continue
				}
				if itemID != "" && id != itemID {
					continue
				}
				m := clonePantryItemMeta(mOrig)
				slots := tools.ItemBoxSlots(m)
				for i, sl := range slots {
					if tools.NormalizeBoxSlot(sl) == fromSlot {
						slots[i] = toSlot
						moved = true
					}
				}
				if moved {
					if toBox := strField(params, "to_box_id"); toBox != "" {
						m.BoxID = toBox
					}
					m.BoxSlot = slots[0]
					if len(slots) > 1 {
						m.BoxSlots = slots
					} else {
						m.BoxSlots = nil
					}
					updatedMeta = m
					itemID = id
					break
				}
			}
			if !moved {
				return nil, fmt.Errorf("[NOT_FOUND] slot %s not occupied in box %s", fromSlot, boxID)
			}
			if err := appendCanonicalPantryDelta(p.a.p.vaultRoot(), canonicalPantryDelta{
				UpsertMeta: map[string]tools.PantryItemMeta{itemID: updatedMeta},
			}); err != nil {
				return nil, err
			}
		}
		p.a.notifyWorkspaceMutated("pantry", itemID)
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Moved slot %s -> %s", fromSlot, toSlot),
			AffectedIDs: []string{itemID},
		}, nil

	case "pantry.remove_slot":
		boxID := firstNonEmptyStr(strField(params, "_box_id"), strField(params, "box_id"))
		slots := stringSliceField(params, "_slots", "slots")
		itemID := strField(params, "item_id")
		var aff []string
		if p.a.p.Bridge != nil {
			var err error
			aff, err = p.a.p.Bridge.RemovePantryBoxSlots(itemID, boxID, slots)
			if err != nil {
				return nil, err
			}
		} else {
			removeSet := map[string]bool{}
			for _, sl := range slots {
				removeSet[tools.NormalizeBoxSlot(sl)] = true
			}
			st, err := loadCanonicalPantryStoreReadOnly(p.a.p.vaultRoot())
			if err != nil {
				return nil, err
			}
			updMeta := make(map[string]tools.PantryItemMeta)
			for id, mOrig := range st.Meta {
				if boxID != "" && mOrig.BoxID != boxID {
					continue
				}
				if itemID != "" && id != itemID {
					continue
				}
				curSlots := tools.ItemBoxSlots(mOrig)
				var kept []string
				for _, sl := range curSlots {
					if len(removeSet) == 0 || removeSet[tools.NormalizeBoxSlot(sl)] {
						continue
					}
					kept = append(kept, sl)
				}
				if len(kept) != len(curSlots) {
					m := clonePantryItemMeta(mOrig)
					if len(kept) == 0 {
						m.BoxID = ""
						m.BoxSlot = ""
						m.BoxSlots = nil
					} else {
						m.BoxSlot = kept[0]
						if len(kept) > 1 {
							m.BoxSlots = kept
						} else {
							m.BoxSlots = nil
						}
					}
					updMeta[id] = m
					aff = append(aff, id)
				}
			}
			if len(updMeta) > 0 {
				if err := appendCanonicalPantryDelta(p.a.p.vaultRoot(), canonicalPantryDelta{
					UpsertMeta: updMeta,
				}); err != nil {
					return nil, err
				}
			}
		}
		p.a.notifyWorkspaceMutated("pantry", strings.Join(aff, ","))
		return &host.WorkspaceEditResult{
			OK:          true,
			Action:      prepared.Action,
			Target:      prepared.Target,
			Summary:     fmt.Sprintf("Removed slots from %d item(s)", len(aff)),
			AffectedIDs: aff,
		}, nil

	case "pantry.export":
		rawFmt := strings.ToLower(strings.TrimPrefix(firstNonEmptyStr(strField(params, "format"), "csv"), "."))
		if rawFmt == "markdown" {
			rawFmt = "md"
		}
		switch rawFmt {
		case "csv", "tsv", "md", "xlsx":
		default:
			return nil, fmt.Errorf("[INVALID_ARGS] unsupported pantry.export format %q (supported: csv, tsv, md, xlsx)", rawFmt)
		}
		scope := tools.ExportInventory
		if strings.EqualFold(strField(params, "scope"), "restock") {
			scope = tools.ExportRestock
		}
		if p.a.p.Bridge != nil {
			fn, data, savedPath, rowCount, err := p.a.p.Bridge.ExportPantry(scope, rawFmt, false)
			if err != nil {
				return nil, err
			}
			return &host.WorkspaceEditResult{
				OK:      true,
				Action:  prepared.Action,
				Target:  prepared.Target,
				Summary: fmt.Sprintf("Exported %d pantry rows (%s)", rowCount, fn),
				Data:    map[string]any{"filename": fn, "format": rawFmt, "saved_path": savedPath, "row_count": rowCount, "preview": string(data)},
			}, nil
		}
		if rawFmt == "xlsx" {
			return nil, fmt.Errorf("[INVALID_ARGS] pantry.export format %q requires live desktop bridge (headless supports csv, tsv, md)", rawFmt)
		}
		items, metaMap, _, err := p.loadAll()
		if err != nil {
			return nil, err
		}
		headers := []string{"id", "label_code", "name", "location", "catalog_no", "lot_no", "status", "remaining_qty", "qty_unit"}
		var rows [][]string
		for _, it := range items {
			m := metaMap[it.ID]
			stStr := effectivePantryItemStatus(it, m)
			if scope == tools.ExportRestock && stStr != "low" && stStr != "exhausted" && stStr != "near_expiry" && stStr != "expired" {
				continue
			}
			rows = append(rows, []string{
				it.ID,
				it.LabelCode,
				it.Name,
				it.Location,
				m.CatalogNo,
				m.LotNo,
				stStr,
				strconv.FormatFloat(m.RemainingQty, 'g', -1, 64),
				m.QtyUnit,
			})
		}
		content := formatHeadlessPantryExport(rawFmt, headers, rows)
		outPath := strField(params, "output_path")
		if outPath != "" {
			abs := outPath
			if !filepath.IsAbs(abs) {
				abs = filepath.Join(p.a.p.vaultRoot(), abs)
			}
			if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
				return nil, err
			}
		}
		return &host.WorkspaceEditResult{
			OK:      true,
			Action:  prepared.Action,
			Target:  prepared.Target,
			Summary: fmt.Sprintf("Exported %d pantry rows (%s)", len(rows), rawFmt),
			Data:    map[string]any{"row_count": len(rows), "format": rawFmt, "content": content},
		}, nil
	}
	return nil, fmt.Errorf("[UNKNOWN_ACTION] unsupported pantry action %q", prepared.Action)
}

func formatHeadlessPantryExport(format string, headers []string, rows [][]string) string {
	switch format {
	case "tsv":
		var buf bytes.Buffer
		cw := csv.NewWriter(&buf)
		cw.Comma = '\t'
		_ = cw.Write(headers)
		for _, r := range rows {
			_ = cw.Write(r)
		}
		cw.Flush()
		return buf.String()
	case "md":
		var b strings.Builder
		esc := func(s string) string {
			s = strings.ReplaceAll(s, "\r\n", " ")
			s = strings.ReplaceAll(s, "\n", " ")
			return strings.ReplaceAll(s, "|", `\|`)
		}
		b.WriteByte('|')
		for _, h := range headers {
			b.WriteByte(' ')
			b.WriteString(esc(h))
			b.WriteString(" |")
		}
		b.WriteByte('\n')
		b.WriteByte('|')
		for range headers {
			b.WriteString(" --- |")
		}
		b.WriteByte('\n')
		for _, r := range rows {
			b.WriteByte('|')
			for _, c := range r {
				b.WriteByte(' ')
				b.WriteString(esc(c))
				b.WriteString(" |")
			}
			b.WriteByte('\n')
		}
		return b.String()
	default:
		var buf bytes.Buffer
		cw := csv.NewWriter(&buf)
		_ = cw.Write(headers)
		for _, r := range rows {
			_ = cw.Write(r)
		}
		cw.Flush()
		return buf.String()
	}
}
