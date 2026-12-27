package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

// ReagentInputHint is a decoupled L0 local classification of a reagent input.
type ReagentInputHint struct {
	Kind       string // "plain_name" | "catalog_no" | "cas" | "rrid" | "url" | "pasted_text"
	Vendor     string
	CatalogNo  string
	CAS        string
	RRID       string
	ProductURL string
	Lookupable bool
}

// ReagentLookupPreview is a decoupled reagent profile preview consumed by the
// zero-new-box inline Diff card and Ctrl+O prefill handoff.
type ReagentLookupPreview struct {
	Name                string
	Vendor              string
	CatalogNo           string
	LotNo               string
	ExpiresOn           string
	CAS                 string
	RRID                string
	MolecularFormula    string
	MolecularWeight     string
	StorageTemp         string // "-196°C" | "-80°C" | "-20°C" | "4°C" | "RT"
	LightSensitive      bool
	PackQty             float64
	PackUnit            string
	VolumeNote          string
	ShelfLifeDays       int
	OpenedShelfLifeDays int
	ProductURL          string
	SDSURL              string
	Notes               string
	ItemType            string // "" | "reagent" | "biosample"
	SampleKind          string // "" | "细胞株" | "质粒" | "菌株" | "组织"
	AdapterName         string // e.g. "CST 专精适配", "Addgene 直连", "Cellosaurus API", "碧云天 · 本地粘贴解析"
	AdapterTier         string // "api" | "direct" | "paste"
	Sources             map[string]string // field -> "api" | "jsonld" | "kb_model" | "url_rule"
	SourceLabel         string
	FromCache           bool
	NeedsTextPaste      bool
	Notice              string
}

type pantryLookupState struct {
	mu           sync.Mutex
	anchorField  string // "name" | "catalog" | "url"
	chipField    string
	chipLabel    string // "补全" | "查档案"
	query        string
	lastHint     ReagentInputHint
	loading      bool
	loadingField string
	reqSeq       uint64
	cancel       context.CancelFunc
	preview      *ReagentLookupPreview
	diffOpen     bool
	errMsg       string
	// prevByField stores the last short value before a pasted-text dump replaces it.
	prevByField map[string]string
	// Suppress re-entrancy when programmatic signal sync triggers OnChange.
	suppressSniff bool
	// rev drives fine-grained reactive updates for lookup chips and inline diff cards
	// without issuing a coarse Workspace.Invalidate() while the user is typing.
	rev *ui.Signal[uint64]
}

func (w *Workspace) pantryLookupRevSignal() *ui.Signal[uint64] {
	if w == nil {
		return ui.NewSignal[uint64](0)
	}
	st := &w.pantryLookup
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.rev == nil {
		st.rev = ui.NewSignal[uint64](0)
	}
	return st.rev
}

func (w *Workspace) bumpPantryLookupRev() {
	if w == nil {
		return
	}
	st := &w.pantryLookup
	st.mu.Lock()
	sig := st.rev
	st.mu.Unlock()
	if sig == nil {
		return
	}
	sig.Update(func(n uint64) uint64 { return n + 1 })
}

func (w *Workspace) resetPantryLookupState() {
	if w == nil {
		return
	}
	st := &w.pantryLookup
	st.mu.Lock()
	cancel := st.cancel
	st.anchorField = ""
	st.chipField = ""
	st.chipLabel = ""
	st.query = ""
	st.lastHint = ReagentInputHint{}
	st.loading = false
	st.loadingField = ""
	st.reqSeq++
	st.cancel = nil
	st.preview = nil
	st.diffOpen = false
	st.errMsg = ""
	st.prevByField = nil
	st.suppressSniff = false
	st.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.bumpPantryLookupRev()
}

// DismissPantryLookupDiff hides the inline Diff preview card if open.
// Returns true when a card was dismissed (so Esc handlers can consume the key).
func (w *Workspace) DismissPantryLookupDiff() bool {
	if w == nil {
		return false
	}
	st := &w.pantryLookup
	st.mu.Lock()
	wasOpen := st.diffOpen || st.errMsg != ""
	st.diffOpen = false
	st.errMsg = ""
	st.mu.Unlock()
	if wasOpen {
		w.bumpPantryLookupRev()
	}
	return wasOpen
}

func (w *Workspace) isExternalLookupOffline() bool {
	return w != nil && w.Callbacks.ExternalLookupOffline != nil && w.Callbacks.ExternalLookupOffline()
}

func formatCatalogWithVendor(vendor, catalogNo string) string {
	v := strings.TrimSpace(vendor)
	c := strings.TrimSpace(catalogNo)
	if v == "" {
		return c
	}
	if c == "" {
		return v
	}
	if strings.Contains(strings.ToLower(c), strings.ToLower(v)) {
		return c
	}
	return v + " " + c
}

func cleanNameFromURLHint(hint ReagentInputHint) string {
	v := strings.TrimSpace(hint.Vendor)
	c := strings.TrimSpace(hint.CatalogNo)
	switch {
	case v != "" && c != "":
		if strings.HasPrefix(c, "#") || strings.Contains(strings.ToLower(c), strings.ToLower(v)) {
			return v + " " + c
		}
		return v + " #" + c
	case c != "":
		return c
	default:
		return ""
	}
}

func (w *Workspace) syncPantryFieldSignals() {
	if w == nil || w.signals == nil {
		return
	}
	w.pantryLookup.mu.Lock()
	w.pantryLookup.suppressSniff = true
	w.pantryLookup.mu.Unlock()
	defer func() {
		w.pantryLookup.mu.Lock()
		w.pantryLookup.suppressSniff = false
		w.pantryLookup.mu.Unlock()
	}()

	w.pool().SetString("pantry-name", w.PantryName)
	w.pool().SetString("pantry-catalog", w.pantryDraftMeta.CatalogNo)
	w.pool().SetString("pantry-lot", w.pantryDraftMeta.LotNo)
	w.pool().SetString("pantry-product-url", w.pantryDraftMeta.ProductURL)
	w.pool().SetString("pantry-location", w.PantryLocation)
	w.pool().SetString("pantry-volnote", w.pantryDraftMeta.VolumeNote)
	w.pool().SetString("pantry-shelflife", w.PantryShelfLifeDays)
	w.pool().SetString("pantry-opened-shelflife", w.pantryOpenedDaysStr)
	w.pool().SetString("pantry-notes", w.pantryDraftMeta.Notes)
	w.pool().SetString("pantry-qty-unit-core", w.pantryDraftMeta.QtyUnit)
	w.pool().SetString("pantry-qty-unit", w.pantryDraftMeta.QtyUnit)
	w.pool().SetFloat("rg-rem-qty-core", w.pantryDraftMeta.RemainingQty)
	w.pool().SetFloat("rg-rem-qty", w.pantryDraftMeta.RemainingQty)
	w.pool().SetFloat("mb-rg-rem-qty-core", w.pantryDraftMeta.RemainingQty)
}

func (w *Workspace) pantryTextBoxWithSniff(key, field string, ptr *string, opts components.TextBoxOptions, extra func()) *ui.TextInputElement {
	sig := w.pool().String(key, ptr)
	el := components.TextBox(sig, opts)
	el.Key(key)
	guardTextInputIME(el)
	el.OnChange(func() {
		if ui.Untrack(el.Composing) {
			return
		}
		prev := ""
		if ptr != nil {
			prev = *ptr
		}
		next := sig.Peek()
		if ptr != nil {
			*ptr = next
		}
		if extra != nil {
			extra()
		}
		w.handlePantryFieldInput(field, prev, next)
	})
	return el
}

// handlePantryFieldInput runs L0 instant local classification (0 network calls)
// on the existing 名称 / 品牌与货号 / 官网产品页链接 fields.
func (w *Workspace) handlePantryFieldInput(field, prev, raw string) {
	if w == nil {
		return
	}
	st := &w.pantryLookup
	st.mu.Lock()
	suppressed := st.suppressSniff
	st.mu.Unlock()
	if suppressed {
		return
	}

	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		cleared := false
		st.mu.Lock()
		if st.chipField == field {
			st.chipField = ""
			st.chipLabel = ""
			st.query = ""
			st.lastHint = ReagentInputHint{}
			cleared = true
		}
		if st.prevByField != nil {
			st.prevByField[field] = ""
		}
		st.mu.Unlock()
		if cleared {
			w.bumpPantryLookupRev()
		}
		return
	}

	if w.Callbacks.ClassifyReagentInput == nil {
		return
	}
	hint := w.Callbacks.ClassifyReagentInput(raw)

	switch hint.Kind {
	case "pasted_text":
		// Pure local extraction (0 network requests) -> immediately expand inline Diff preview.
		prevVal := prev
		if strings.Contains(prevVal, "\n") || len([]rune(prevVal)) > 80 {
			prevVal = ""
		}
		switch field {
		case "name":
			w.PantryName = prevVal
		case "catalog":
			w.pantryDraftMeta.CatalogNo = prevVal
		case "url":
			w.pantryDraftMeta.ProductURL = prevVal
		}
		var preview ReagentLookupPreview
		if w.Callbacks.ExtractReagentFromText != nil {
			preview = w.Callbacks.ExtractReagentFromText(raw, w.pantryDraftMeta.ProductURL)
		}
		if strings.TrimSpace(preview.SourceLabel) == "" {
			preview.SourceLabel = "本地文本解析"
		}
		st.mu.Lock()
		st.anchorField = field
		st.chipField = ""
		st.chipLabel = ""
		st.lastHint = hint
		st.loading = false
		st.loadingField = ""
		st.errMsg = ""
		st.preview = &preview
		st.diffOpen = true
		st.mu.Unlock()
		w.syncPantryFieldSignals()
		w.bumpPantryLookupRev()
		return

	case "url":
		targetURL := strings.TrimSpace(hint.ProductURL)
		if targetURL == "" {
			targetURL = trimmed
		}
		anchor := field
		openedCompliance := false
		if field == "name" || field == "catalog" {
			w.pantryDraftMeta.ProductURL = targetURL
			if hint.CatalogNo != "" && strings.TrimSpace(w.pantryDraftMeta.CatalogNo) == "" {
				w.pantryDraftMeta.CatalogNo = formatCatalogWithVendor(hint.Vendor, hint.CatalogNo)
			}
			if field == "name" {
				cleaned := cleanNameFromURLHint(hint)
				w.PantryName = cleaned
			} else if field == "catalog" && hint.CatalogNo != "" {
				w.pantryDraftMeta.CatalogNo = formatCatalogWithVendor(hint.Vendor, hint.CatalogNo)
			} else if field == "catalog" {
				w.pantryDraftMeta.CatalogNo = ""
			}
			if !w.pantryS5().moreComplianceOpen {
				w.pantryS5().moreComplianceOpen = true
				openedCompliance = true
			}
			anchor = field
			w.syncPantryFieldSignals()
		}
		st.mu.Lock()
		st.chipField = anchor
		st.chipLabel = "查档案"
		st.anchorField = anchor
		st.query = targetURL
		st.lastHint = hint
		st.errMsg = ""
		st.mu.Unlock()
		if openedCompliance {
			w.Invalidate()
		} else {
			w.bumpPantryLookupRev()
		}
		return

	case "catalog_no", "cas", "rrid":
		if hint.Lookupable {
			st.mu.Lock()
			st.chipField = field
			st.chipLabel = "补全"
			st.anchorField = field
			st.query = trimmed
			st.lastHint = hint
			st.errMsg = ""
			if st.prevByField == nil {
				st.prevByField = map[string]string{}
			}
			st.prevByField[field] = raw
			st.mu.Unlock()
			w.bumpPantryLookupRev()
			return
		}
	}

	// Plain custom name or non-lookupable string: keep trailing chip hidden (0 noise, 0 modal rebuild).
	cleared := false
	st.mu.Lock()
	if st.chipField == field {
		st.chipField = ""
		st.chipLabel = ""
		st.query = ""
		st.lastHint = hint
		cleared = true
	}
	if st.prevByField == nil {
		st.prevByField = map[string]string{}
	}
	st.prevByField[field] = raw
	st.mu.Unlock()
	if cleared {
		w.bumpPantryLookupRev()
	}
}

func (w *Workspace) pantryChipForField(field string) (label string, loading bool, show bool) {
	if w == nil {
		return "", false, false
	}
	st := &w.pantryLookup
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.loading && st.loadingField == field {
		return "查询中…", true, true
	}
	if st.chipField == field && st.chipLabel != "" {
		return st.chipLabel, false, true
	}
	return "", false, false
}

// TriggerPantryLookup starts (or cancels if already running) an explicit L1 lookup.
// It never fires automatically on typing.
func (w *Workspace) TriggerPantryLookup(field string) {
	if w == nil {
		return
	}
	st := &w.pantryLookup
	st.mu.Lock()
	if st.loading {
		cancel := st.cancel
		st.loading = false
		st.loadingField = ""
		st.cancel = nil
		st.reqSeq++
		st.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		w.bumpPantryLookupRev()
		return
	}
	query := strings.TrimSpace(st.query)
	if query == "" || st.chipField != field {
		switch field {
		case "url":
			query = strings.TrimSpace(w.pantryDraftMeta.ProductURL)
		case "catalog":
			query = strings.TrimSpace(w.pantryDraftMeta.CatalogNo)
		case "name":
			query = strings.TrimSpace(w.PantryName)
		}
	}
	if query == "" || w.Callbacks.LookupReagent == nil {
		st.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	st.reqSeq++
	seq := st.reqSeq
	st.loading = true
	st.loadingField = field
	st.anchorField = field
	st.cancel = cancel
	st.errMsg = ""
	st.diffOpen = false
	lookupFn := w.Callbacks.LookupReagent
	st.mu.Unlock()
	w.bumpPantryLookupRev()

	go func() {
		res, err := lookupFn(ctx, query)
		if ctx.Err() != nil {
			return
		}
		applyResult := func() {
			st.mu.Lock()
			if st.reqSeq != seq {
				st.mu.Unlock()
				return
			}
			st.loading = false
			st.loadingField = ""
			st.cancel = nil
			if err != nil {
				st.errMsg = "未查到匹配档案：" + err.Error()
				st.preview = nil
				st.diffOpen = true
			} else {
				cp := res
				st.errMsg = ""
				st.preview = &cp
				st.diffOpen = true
			}
			st.mu.Unlock()
			w.bumpPantryLookupRev()
		}
		if w.viewCtx != nil {
			w.viewCtx.Post(applyResult)
		} else {
			applyResult()
		}
	}()
}

// OpenNewPantryDialogWithProfile opens the new-reagent dialog prefilled from an
// external reagent lookup preview (used by Ctrl+O "+ 预填入库").
func (w *Workspace) OpenNewPantryDialogWithProfile(p ReagentLookupPreview) {
	w.OpenNewPantryDialog("")
	w.applyReagentPreview(p, true)
	w.pantryS5().moreComplianceOpen = w.draftHasComplianceFields()
	w.capturePantryFormSnapshot()
	w.Invalidate()
}

func storageTempToZoneKey(temp string) string {
	t := strings.ToLower(strings.TrimSpace(temp))
	switch {
	case t == "":
		return ""
	case strings.Contains(t, "-196") || strings.Contains(t, "液氮") || strings.Contains(t, "ln2"):
		return "-196"
	case strings.Contains(t, "-80"):
		return "-80"
	case strings.Contains(t, "-20"):
		return "-20"
	case strings.Contains(t, "4") || strings.Contains(t, "2~8") || strings.Contains(t, "2-8"):
		return "4C"
	case strings.Contains(t, "rt") || strings.Contains(t, "室温") || strings.Contains(t, "ambient") || strings.Contains(t, "常温"):
		return "ambient"
	default:
		return ""
	}
}

func formatReagentLookupNotes(p ReagentLookupPreview) string {
	var parts []string
	if cas := strings.TrimSpace(p.CAS); cas != "" {
		parts = append(parts, "CAS "+cas)
	}
	if rrid := strings.TrimSpace(p.RRID); rrid != "" {
		parts = append(parts, rrid)
	}
	if mf := strings.TrimSpace(p.MolecularFormula); mf != "" {
		parts = append(parts, "分子式 "+mf)
	}
	if mw := strings.TrimSpace(p.MolecularWeight); mw != "" {
		parts = append(parts, "MW "+mw)
	}
	if p.LightSensitive {
		parts = append(parts, "避光保存")
	}
	if sds := strings.TrimSpace(p.SDSURL); sds != "" {
		parts = append(parts, "SDS: "+sds)
	}
	if n := strings.TrimSpace(p.Notes); n != "" {
		parts = append(parts, n)
	}
	return strings.Join(parts, " · ")
}

func previewVolumeNote(p ReagentLookupPreview) string {
	if vn := strings.TrimSpace(p.VolumeNote); vn != "" {
		return vn
	}
	if p.PackQty > 0 && strings.TrimSpace(p.PackUnit) != "" {
		return fmt.Sprintf("%g %s", p.PackQty, strings.TrimSpace(p.PackUnit))
	}
	return ""
}

// ApplyPantryLookup applies the currently open Diff preview card to the pantry form.
// When overwrite is false, ONLY empty fields are populated; existing user input is NEVER overwritten.
func (w *Workspace) ApplyPantryLookup(overwrite bool) int {
	if w == nil {
		return 0
	}
	st := &w.pantryLookup
	st.mu.Lock()
	if st.preview == nil {
		st.diffOpen = false
		st.mu.Unlock()
		return 0
	}
	p := *st.preview
	st.diffOpen = false
	st.errMsg = ""
	st.mu.Unlock()

	filled := w.applyReagentPreview(p, overwrite)
	w.pantryS5().moreComplianceOpen = w.draftHasComplianceFields()
	w.syncPantryFieldSignals()
	action := "填入"
	if overwrite {
		action = "覆写"
	}
	if filled > 0 {
		msg := fmt.Sprintf("已%s %d 项试剂档案字段", action, filled)
		w.Status = msg
		if w.Callbacks.OnToast != nil {
			w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: msg})
		}
	} else {
		msg := "没有可填入的空字段"
		w.Status = msg
		if w.Callbacks.OnToast != nil {
			w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastInfo, Message: msg})
		}
	}
	w.Invalidate()
	return filled
}

func (w *Workspace) isPantryLocationReplaceable() bool {
	loc := strings.TrimSpace(w.PantryLocation)
	if loc == "" {
		return true
	}
	return w.PantryID == "" && !w.pantryLocationUserEdited && w.pantryDraftMeta.BoxID == "" && loc == zonePresetLocation("4C")
}

func (w *Workspace) applyReagentPreview(p ReagentLookupPreview, overwrite bool) int {
	filled := 0

	if strings.TrimSpace(p.ItemType) == "biosample" {
		if overwrite || w.pantryDraftMeta.ItemType != "biosample" {
			w.pantryDraftMeta.ItemType = "biosample"
			filled++
		}
		if sk := strings.TrimSpace(p.SampleKind); sk != "" {
			if overwrite || strings.TrimSpace(w.pantryDraftMeta.SampleKind) == "" {
				w.pantryDraftMeta.SampleKind = sk
				filled++
			}
		} else if strings.TrimSpace(w.pantryDraftMeta.SampleKind) == "" {
			w.pantryDraftMeta.SampleKind = "细胞株"
		}
	}

	if name := strings.TrimSpace(p.Name); name != "" {
		if overwrite || strings.TrimSpace(w.PantryName) == "" {
			w.PantryName = name
			filled++
		}
	}

	if cat := formatCatalogWithVendor(p.Vendor, p.CatalogNo); cat != "" {
		if overwrite || strings.TrimSpace(w.pantryDraftMeta.CatalogNo) == "" {
			w.pantryDraftMeta.CatalogNo = cat
			filled++
		}
	}

	if lot := strings.TrimSpace(p.LotNo); lot != "" {
		if overwrite || strings.TrimSpace(w.pantryDraftMeta.LotNo) == "" {
			w.pantryDraftMeta.LotNo = lot
			filled++
		}
	}

	if exp := strings.TrimSpace(p.ExpiresOn); exp != "" {
		if overwrite || strings.TrimSpace(w.pantryExpiresOn) == "" {
			w.pantryExpiresOn = exp
			w.pantryDraftMeta.ExpiresOn = exp
			if w.pantryDateSigs != nil {
				delete(w.pantryDateSigs, "pantry-expires-date")
				delete(w.pantryDateSigs, "mb-pantry-expires-date")
			}
			filled++
		}
	}

	if temp := strings.TrimSpace(p.StorageTemp); temp != "" {
		if overwrite || w.isPantryLocationReplaceable() {
			if zk := storageTempToZoneKey(temp); zk != "" {
				loc := zonePresetLocation(zk)
				if zk == "ambient" && !p.LightSensitive {
					loc = "常温"
				}
				if overwrite && w.pantryDraftMeta.BoxID != "" {
					if bx, ok := w.FindPantryBox(w.pantryDraftMeta.BoxID); !ok || bx.ZoneKey != zk {
						w.pantryDraftMeta.BoxID = ""
						w.pantryDraftMeta.BoxSlot = ""
						w.pantryDraftMeta.BoxSlots = nil
					}
				}
				if w.pantryDraftMeta.BoxID == "" {
					w.PantryLocation = loc
					filled++
				}
			} else if w.pantryDraftMeta.BoxID == "" {
				w.PantryLocation = temp
				filled++
			}
		}
	}

	if p.PackQty > 0 {
		if overwrite || w.pantryDraftMeta.RemainingQty == 0 {
			w.pantryDraftMeta.RemainingQty = p.PackQty
			filled++
		}
	}
	if unit := strings.TrimSpace(p.PackUnit); unit != "" {
		if overwrite || strings.TrimSpace(w.pantryDraftMeta.QtyUnit) == "" || (p.PackQty > 0 && w.pantryDraftMeta.RemainingQty == p.PackQty) {
			w.pantryDraftMeta.QtyUnit = unit
			w.pantryDispenseUnit = unit
		}
	}
	if vn := previewVolumeNote(p); vn != "" {
		if overwrite || strings.TrimSpace(w.pantryDraftMeta.VolumeNote) == "" {
			w.pantryDraftMeta.VolumeNote = vn
			filled++
		}
	}

	if p.ShelfLifeDays > 0 {
		if overwrite || strings.TrimSpace(w.PantryShelfLifeDays) == "" {
			w.PantryShelfLifeDays = strconv.Itoa(p.ShelfLifeDays)
			if strings.TrimSpace(w.pantryExpiresOn) == "" {
				w.SyncPantryExpiresOnFromShelfLife()
			}
			filled++
		}
	}
	if p.OpenedShelfLifeDays > 0 {
		if overwrite || strings.TrimSpace(w.pantryOpenedDaysStr) == "" {
			w.pantryOpenedDaysStr = strconv.Itoa(p.OpenedShelfLifeDays)
			filled++
		}
	}

	if u := strings.TrimSpace(p.ProductURL); u != "" {
		if overwrite || strings.TrimSpace(w.pantryDraftMeta.ProductURL) == "" {
			w.pantryDraftMeta.ProductURL = u
			filled++
		}
	}

	if notes := formatReagentLookupNotes(p); notes != "" {
		if overwrite || strings.TrimSpace(w.pantryDraftMeta.Notes) == "" {
			w.pantryDraftMeta.Notes = notes
			filled++
		}
	}

	if w.PantryID == "" && !w.pantryVesselUserPicked && w.pantryDraftMeta.CustomStickerRel == "" {
		w.setDraftVesselID(SuggestPantryVesselIDWithProfile(
			w.PantryName,
			w.PantryLocation,
			w.pantryDraftMeta.VolumeNote,
			w.pantryDraftMeta.ItemType,
			w.pantryDraftMeta.SampleKind,
			w.pantryDraftMeta.RemainingQty,
			w.pantryDraftMeta.QtyUnit,
			p.LightSensitive,
		))
	}
	return filled
}

type diffFieldRow struct {
	Label      string
	Value      string
	Provenance string // "api" | "jsonld" | "kb_model" | "url_rule"
	Occupied   bool
}

func (w *Workspace) buildLookupDiffRows(p ReagentLookupPreview) []diffFieldRow {
	var rows []diffFieldRow
	prov := func(keys ...string) string {
		for _, k := range keys {
			if p.Sources != nil {
				if src := strings.TrimSpace(p.Sources[k]); src != "" {
					return src
				}
			}
		}
		return "kb_model"
	}
	if strings.TrimSpace(p.ItemType) == "biosample" {
		bioVal := "生物样本"
		if sk := strings.TrimSpace(p.SampleKind); sk != "" {
			bioVal = "生物样本 · " + sk
		}
		rows = append(rows, diffFieldRow{
			Label: "条目类型", Value: bioVal, Provenance: prov("itemType", "sampleKind"),
			Occupied: w.pantryDraftMeta.ItemType == "biosample" && (strings.TrimSpace(p.SampleKind) == "" || strings.TrimSpace(w.pantryDraftMeta.SampleKind) != ""),
		})
	}
	if v := strings.TrimSpace(p.Name); v != "" {
		rows = append(rows, diffFieldRow{
			Label: "名称", Value: v, Provenance: prov("name"),
			Occupied: strings.TrimSpace(w.PantryName) != "",
		})
	}
	if v := formatCatalogWithVendor(p.Vendor, p.CatalogNo); v != "" {
		rows = append(rows, diffFieldRow{
			Label: "品牌/货号", Value: v, Provenance: prov("catalogNo", "vendor"),
			Occupied: strings.TrimSpace(w.pantryDraftMeta.CatalogNo) != "",
		})
	}
	if v := strings.TrimSpace(p.LotNo); v != "" {
		rows = append(rows, diffFieldRow{
			Label: "批次号", Value: v, Provenance: prov("lotNo"),
			Occupied: strings.TrimSpace(w.pantryDraftMeta.LotNo) != "",
		})
	}
	if v := strings.TrimSpace(p.ExpiresOn); v != "" {
		rows = append(rows, diffFieldRow{
			Label: "到期日", Value: v, Provenance: prov("expiresOn"),
			Occupied: strings.TrimSpace(w.pantryExpiresOn) != "",
		})
	}
	if v := strings.TrimSpace(p.StorageTemp); v != "" {
		display := v
		if p.LightSensitive {
			display += " · 避光"
		}
		rows = append(rows, diffFieldRow{
			Label: "保存温度", Value: display, Provenance: prov("storageTemp"),
			Occupied: !w.isPantryLocationReplaceable(),
		})
	} else if p.LightSensitive {
		rows = append(rows, diffFieldRow{
			Label: "保存条件", Value: "避光保存", Provenance: prov("lightSensitive", "storageTemp"),
			Occupied: !w.isPantryLocationReplaceable(),
		})
	}
	if vn := previewVolumeNote(p); vn != "" {
		rows = append(rows, diffFieldRow{
			Label: "规格/余量", Value: vn, Provenance: prov("packQty", "packUnit", "volumeNote"),
			Occupied: w.pantryDraftMeta.RemainingQty > 0 && strings.TrimSpace(w.pantryDraftMeta.VolumeNote) != "",
		})
	}
	if v := strings.TrimSpace(p.CAS); v != "" {
		rows = append(rows, diffFieldRow{
			Label: "CAS", Value: v, Provenance: prov("cas"),
			Occupied: strings.TrimSpace(w.pantryDraftMeta.Notes) != "",
		})
	}
	if v := strings.TrimSpace(p.RRID); v != "" {
		rows = append(rows, diffFieldRow{
			Label: "RRID", Value: v, Provenance: prov("rrid"),
			Occupied: strings.TrimSpace(w.pantryDraftMeta.Notes) != "",
		})
	}
	if v := strings.TrimSpace(p.MolecularWeight); v != "" {
		val := v
		if mf := strings.TrimSpace(p.MolecularFormula); mf != "" {
			val = mf + " · " + v
		}
		rows = append(rows, diffFieldRow{
			Label: "分子量", Value: val, Provenance: prov("mw", "molecularWeight"),
			Occupied: strings.TrimSpace(w.pantryDraftMeta.Notes) != "",
		})
	}
	if p.ShelfLifeDays > 0 {
		val := fmt.Sprintf("%d 天", p.ShelfLifeDays)
		if p.OpenedShelfLifeDays > 0 {
			val += fmt.Sprintf("（开封后 %d 天）", p.OpenedShelfLifeDays)
		}
		rows = append(rows, diffFieldRow{
			Label: "有效期", Value: val, Provenance: prov("shelfLifeDays"),
			Occupied: strings.TrimSpace(w.PantryShelfLifeDays) != "",
		})
	}
	if v := strings.TrimSpace(p.ProductURL); v != "" {
		display := v
		if h := extractURLHost(v); h != "" {
			display = h
		}
		rows = append(rows, diffFieldRow{
			Label: "官网", Value: display, Provenance: prov("productUrl"),
			Occupied: strings.TrimSpace(w.pantryDraftMeta.ProductURL) != "",
		})
	}
	if v := strings.TrimSpace(p.SDSURL); v != "" {
		rows = append(rows, diffFieldRow{
			Label: "SDS", Value: firstNonEmptyStr(extractURLHost(v), "已附链接"), Provenance: prov("sdsUrl"),
			Occupied: strings.TrimSpace(w.pantryDraftMeta.Notes) != "",
		})
	}
	return rows
}

func (w *Workspace) renderPantryLookupTrailingChip(tok theme.Tokens, field string) {
	if w == nil {
		return
	}
	revSig := w.pantryLookupRevSignal()
	ui.DynamicOn(revSig.Get, func(uint64) {
		label, loading, show := w.pantryChipForField(field)
		if !show {
			return
		}
		// When offline and no lookup service can go online, still allow local URL/cache check.
		chipText := "✦ " + label
		if loading {
			chipText = label
		}
		fg := tok.Accent
		bg := tok.AccentSoftBg
		if loading {
			fg = tok.TextMuted
			bg = tok.RecessedWell
		}
		btn := ui.ButtonBase().Key("pantry-lookup-chip-"+field).Label(chipText).
			Style(
				s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
				s.Radius(float32(tok.PillRadius)),
				s.Background(bg),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.NoShrink(true),
			).
			OnClick(func() {
				w.TriggerPantryLookup(field)
			})
		btn.Children(func() {
			ui.Text(chipText).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Medium),
				s.TextColor(fg),
				s.SingleLine(true),
			)
		})
	})
}

func (w *Workspace) renderPantryLookupDiffCardIfAnchored(tok theme.Tokens, field string) {
	if w == nil {
		return
	}
	revSig := w.pantryLookupRevSignal()
	ui.DynamicOn(revSig.Get, func(uint64) {
		st := &w.pantryLookup
		st.mu.Lock()
		open := st.diffOpen && st.anchorField == field
		errMsg := st.errMsg
		var p *ReagentLookupPreview
		if st.preview != nil {
			cp := *st.preview
			p = &cp
		}
		st.mu.Unlock()
		if !open {
			return
		}

		ui.Column().Key("pantry-lookup-diff-"+field).Style(
			s.Width(s.Fill),
			s.Padding(float32(tok.Spacing12)),
			s.Radius(float32(tok.PanelRadius)),
			s.Background(tok.Elevated),
			s.BorderWidth(1),
			s.BorderColor(tok.BorderSubtle),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			if errMsg != "" && p == nil {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Icon(lucide.Search()).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.TextMuted), s.NoShrink(true))
					ui.Text(errMsg).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0))
					components.Button("忽略", components.ButtonGhost).Key("pantry-lookup-dismiss").OnClick(func() {
						w.DismissPantryLookupDiff()
					})
				})
				return
			}
			if p == nil {
				return
			}

			// Header: title + transparent adapter pill + optional biosample kind + cache flag
			isBio := strings.TrimSpace(p.ItemType) == "biosample"
			cardTitle := "试剂档案预演"
			if isBio {
				cardTitle = "生物样本预演"
			}
			adapterLabel := firstNonEmptyStr(strings.TrimSpace(p.AdapterName), strings.TrimSpace(p.SourceLabel))
			adapterDot := lookupAdapterDotColor(tok, *p)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				ui.Icon(lucide.Sparkles()).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.Accent), s.NoShrink(true))
				ui.Text(cardTitle).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.NoShrink(true))
				if isBio {
					bioTag := firstNonEmptyStr(strings.TrimSpace(p.SampleKind), "生物样本")
					components.Badge(bioTag, components.BadgeNeutral).Key("pantry-lookup-biosample-tag")
				}
				if adapterLabel != "" {
					ui.Row().Key("pantry-lookup-adapter-pill").Style(
						s.Align(s.Center),
						s.Gap(float32(tok.Spacing4)),
						s.Padding(float32(tok.Spacing4)*0.5, float32(tok.Spacing8)),
						s.Radius(float32(tok.PillRadius)),
						s.Background(tok.RecessedWell),
						s.NoShrink(true),
					).Children(func() {
						ui.Box().Style(
							s.Width(float32(tok.Spacing4)*1.5),
							s.Height(float32(tok.Spacing4)*1.5),
							s.Radius(float32(tok.PillRadius)),
							s.Background(adapterDot),
							s.NoShrink(true),
						)
						ui.Text(adapterLabel).Style(
							s.FontSize(float32(tok.TextMeta)),
							s.TextColor(tok.TextMuted),
							s.SingleLine(true),
						)
					})
				}
				if p.FromCache {
					ui.Text("缓存").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.NoShrink(true))
				}
				ui.Spacer()
			})

			if p.NeedsTextPaste {
				noticeText := firstNonEmptyStr(strings.TrimSpace(p.Notice), "该官网启用了反爬保护，可在浏览器复制商品页文字后直接粘贴到此框，本地离线解析填入。")
				ui.Row().Key("pantry-lookup-botwall-notice").Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.RecessedWell),
					s.Align(s.Center),
					s.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Text(noticeText).
						Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0))
				})
			} else if notice := strings.TrimSpace(p.Notice); notice != "" {
				ui.Text(notice).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			}

			rows := w.buildLookupDiffRows(*p)
			if len(rows) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
					for _, r := range rows {
						dotColor := tok.Success
						if r.Provenance == "kb_model" {
							dotColor = tok.Warning
						}
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Box().Style(
								s.Width(float32(tok.Spacing4)*1.5),
								s.Height(float32(tok.Spacing4)*1.5),
								s.Radius(float32(tok.PillRadius)),
								s.Background(dotColor),
								s.NoShrink(true),
							)
							ui.Text(r.Label).Style(
								s.Width(float32(tok.Spacing48)*1.3),
								s.FontSize(float32(tok.TextMeta)),
								s.TextColor(tok.TextMuted),
								s.SingleLine(true),
								s.NoShrink(true),
							)
							ui.Text(r.Value).Style(
								s.FontSize(float32(tok.TextMeta)),
								s.FontWeight(s.Medium),
								s.TextColor(tok.Text),
								s.Grow(1),
								s.MinWidth(0),
								s.SingleLine(true),
								s.Ellipsis("…"),
							)
							if r.Occupied {
								ui.Text("保留当前").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.NoShrink(true))
							}
						})
					}
				})
			}

			// Provenance legend + action row
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				if len(rows) > 0 {
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
						ui.Box().Style(s.Width(float32(tok.Spacing4)*1.5), s.Height(float32(tok.Spacing4)*1.5), s.Radius(float32(tok.PillRadius)), s.Background(tok.Success))
						ui.Text("API/规则").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Box().Style(s.Width(float32(tok.Spacing4)*1.5), s.Height(float32(tok.Spacing4)*1.5), s.Radius(float32(tok.PillRadius)), s.Background(tok.Warning))
						ui.Text("KB 解析").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					})
				}
				ui.Spacer()
				components.Button("忽略", components.ButtonGhost).Key("pantry-lookup-dismiss").OnClick(func() {
					w.DismissPantryLookupDiff()
				})
				if len(rows) > 0 {
					components.Button("覆写全部", components.ButtonSecondary).Key("pantry-lookup-overwrite").OnClick(func() {
						w.ApplyPantryLookup(true)
					})
					components.Button("填入空字段", components.ButtonPrimary).Key("pantry-lookup-fill-empty").OnClick(func() {
						w.ApplyPantryLookup(false)
					})
				}
			})
		})
	})
}

func lookupAdapterDotColor(tok theme.Tokens, p ReagentLookupPreview) s.Color {
	switch strings.ToLower(strings.TrimSpace(p.AdapterTier)) {
	case "api", "direct":
		return tok.Success
	case "paste":
		return tok.Warning
	}
	hasGreen := false
	hasAmber := false
	for _, prov := range p.Sources {
		switch prov {
		case "api", "jsonld", "url_rule":
			hasGreen = true
		case "kb_model":
			hasAmber = true
		}
	}
	if hasGreen {
		return tok.Success
	}
	if hasAmber {
		return tok.Warning
	}
	return tok.TextMuted
}

func lookupAdapterDisplayLabel(p ReagentLookupPreview) string {
	return firstNonEmptyStr(strings.TrimSpace(p.AdapterName), strings.TrimSpace(p.SourceLabel))
}

const maxManualPDFParseBytes int64 = 16 << 20

// parseManualPDFForLookup runs local, zero-network PDF reagent extraction for an
// attached datasheet/COA/SDS PDF and opens the inline Diff preview anchored to "name".
func (w *Workspace) parseManualPDFForLookup(srcPath, fileName string) {
	if w == nil || w.Callbacks.ExtractReagentFromPDF == nil {
		return
	}
	ext := strings.ToLower(filepath.Ext(fileName))
	if ext != ".pdf" {
		ext = strings.ToLower(filepath.Ext(srcPath))
	}
	if ext != ".pdf" {
		return
	}
	stInfo, err := os.Stat(srcPath)
	if err != nil || stInfo.IsDir() || stInfo.Size() <= 0 || stInfo.Size() > maxManualPDFParseBytes {
		return
	}
	raw, err := os.ReadFile(srcPath)
	if err != nil || len(raw) == 0 {
		return
	}
	preview, err := w.Callbacks.ExtractReagentFromPDF(raw, firstNonEmptyStr(strings.TrimSpace(fileName), filepath.Base(srcPath)))
	if err != nil {
		return
	}
	if strings.TrimSpace(preview.SourceLabel) == "" {
		preview.SourceLabel = "PDF 说明书解析"
	}
	st := &w.pantryLookup
	st.mu.Lock()
	st.anchorField = "name"
	st.chipField = ""
	st.chipLabel = ""
	st.loading = false
	st.loadingField = ""
	st.errMsg = ""
	st.preview = &preview
	st.diffOpen = true
	st.mu.Unlock()
	w.bumpPantryLookupRev()
	w.Invalidate()
}
