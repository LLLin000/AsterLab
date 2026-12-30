package tools

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	xdraw "golang.org/x/image/draw"

	"github.com/LLLin000/AsterUI/components"
	"github.com/LLLin000/AsterUI/geo"
	"github.com/LLLin000/AsterUI/icons/lucide"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/labguide"
	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/schedule"
	"asterlab-mygo-prototype/internal/search"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/internal/uikit/labsticker"
	"asterlab-mygo-prototype/modules/runs"
)

// PantryManual stores a locally managed reagent datasheet, COA, or SDS attachment.
type PantryManual struct {
	ID        string `json:"id"`
	FileName  string `json:"fileName"`
	StoredRel string `json:"storedRel"`
	SizeBytes int64  `json:"sizeBytes,omitempty"`
	AddedOn   string `json:"addedOn,omitempty"`
}

// PantryItemMeta persists rich UI & documentation metadata per PantryItem.ID
// alongside Core's authoritative PantryLedger without changing native FFI structs.
type PantryItemMeta struct {
	ItemType          string              `json:"itemType,omitempty"` // ""|"reagent" | "biosample" (cells/strains/plasmids/tissues)
	SampleKind        string              `json:"sampleKind,omitempty"`
	Passage           string              `json:"passage,omitempty"`
	FrozenOn          string              `json:"frozenOn,omitempty"`
	CryoMedium        string              `json:"cryoMedium,omitempty"`
	Concentration     string              `json:"concentration,omitempty"`
	Operator          string              `json:"operator,omitempty"`
	VesselID          labsticker.VesselID `json:"vesselId,omitempty"`
	CustomStickerRel  string              `json:"customStickerRel,omitempty"`
	Vendor            string              `json:"vendor,omitempty"`
	CatalogNo         string              `json:"catalogNo,omitempty"`
	LotNo             string              `json:"lotNo,omitempty"`
	VolumeNote        string              `json:"volumeNote,omitempty"`
	ProductURL        string              `json:"productUrl,omitempty"`
	Notes             string              `json:"notes,omitempty"`
	Manuals           []PantryManual      `json:"manuals,omitempty"`
	BoxID             string              `json:"boxId,omitempty"`
	BoxSlot           string              `json:"boxSlot,omitempty"`
	BoxSlots          []string            `json:"boxSlots,omitempty"`
	RemainingQty      float64             `json:"remainingQty,omitempty"`
	QtyUnit           string              `json:"qtyUnit,omitempty"`
	LowStockThreshold float64             `json:"lowStockThreshold,omitempty"`
	ExpiresOn         string              `json:"expiresOn,omitempty"`
	RestockBy         string              `json:"restockBy,omitempty"`
	StockLedger       []reagent.StockTx   `json:"stockLedger,omitempty"`
}

const (
	maxCustomStickerCacheEntries = 64
	maxCustomStickerDim          = 192
)

type pantryImageCacheEntry struct {
	img      image.Image
	lastUsed uint64
}

var (
	customStickerMu       sync.Mutex
	customStickerTick     atomic.Uint64
	customStickerInflight = map[string]bool{}
)

func downsampleStickerImage(src image.Image, maxDim int) image.Image {
	if src == nil || maxDim <= 0 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	if w <= maxDim && h <= maxDim {
		return src
	}
	var dstW, dstH int
	if w >= h {
		dstW = maxDim
		dstH = max(1, (h*maxDim+w/2)/w)
	} else {
		dstH = maxDim
		dstW = max(1, (w*maxDim+h/2)/h)
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	return dst
}

func evictCustomStickerLRULocked(m map[string]pantryImageCacheEntry) {
	for len(m) > maxCustomStickerCacheEntries {
		var oldestKey string
		var oldestTick uint64
		first := true
		for k, v := range m {
			if first || v.lastUsed < oldestTick {
				first = false
				oldestKey = k
				oldestTick = v.lastUsed
			}
		}
		if first {
			return
		}
		delete(m, oldestKey)
	}
}

// EnsurePantryMetaLoaded lazily loads extended pantry metadata via Callbacks.LoadPantryMeta.
func (w *Workspace) EnsurePantryMetaLoaded() {
	if w.PantryMeta == nil {
		w.PantryMeta = map[string]PantryItemMeta{}
	}
	if w.pantryMetaLoaded {
		return
	}
	w.pantryMetaLoaded = true
	if w.Callbacks.LoadPantryMeta == nil {
		return
	}
	if meta, err := w.Callbacks.LoadPantryMeta(); err == nil && meta != nil {
		w.PantryMeta = meta
	}
}

func (w *Workspace) savePantryMeta() error {
	if w.PantryMeta == nil {
		w.PantryMeta = map[string]PantryItemMeta{}
	}
	if w.Callbacks.SavePantryMeta != nil {
		return w.Callbacks.SavePantryMeta(w.PantryMeta)
	}
	return nil
}

var pantryVolumeRe = regexp.MustCompile(`(?i)(?:^|[^0-9.])(\d+(?:\.\d+)?)\s*(ml|l)(?:[^a-zA-Z]|$)`)

func parseLargestVolumeML(texts ...string) float64 {
	var best float64
	for _, raw := range texts {
		for _, m := range pantryVolumeRe.FindAllStringSubmatch(raw, -1) {
			if len(m) < 3 {
				continue
			}
			v, err := strconv.ParseFloat(m[1], 64)
			if err != nil || v <= 0 {
				continue
			}
			unit := strings.ToLower(m[2])
			if unit == "l" {
				v *= 1000
			}
			if v > best {
				best = v
			}
		}
	}
	return best
}

// SuggestPantryVesselIDWithProfile infers the container silhouette using both
// free-text cues and structured profile attributes from the 19 KB reagent model
// (itemType, sampleKind, packQty, packUnit, lightSensitive).
func SuggestPantryVesselIDWithProfile(name, location, volumeNote, itemType, sampleKind string, packQty float64, packUnit string, lightSensitive bool) labsticker.VesselID {
	combined := strings.ToLower(strings.TrimSpace(name + " " + volumeNote + " " + location))
	it := strings.ToLower(strings.TrimSpace(itemType))
	sk := strings.ToLower(strings.TrimSpace(sampleKind))
	unit := strings.ToLower(strings.TrimSpace(packUnit))
	unit = strings.ReplaceAll(unit, "µ", "u")
	unit = strings.ReplaceAll(unit, "μ", "u")

	isLight := lightSensitive || strings.Contains(combined, "避光") || strings.Contains(combined, "amber") || strings.Contains(combined, "棕色")
	isExplicitTube := (strings.Contains(combined, "离心管") || strings.Contains(combined, "falcon") || strings.Contains(combined, "ep管") || strings.Contains(combined, "ep 管")) && !strings.Contains(combined, "瓶")
	isCryoZone := strings.Contains(combined, "-196") || strings.Contains(combined, "液氮") || strings.Contains(combined, "ln2") || strings.Contains(combined, "冻存") || strings.Contains(combined, "cryo")

	// PCR strips always take priority.
	if strings.Contains(combined, "pcr") && (strings.Contains(combined, "条") || strings.Contains(combined, "联") || strings.Contains(combined, "strip") || strings.Contains(combined, "0.2")) {
		return labsticker.VesselPCRStrip
	}

	// Structured biosample routing (cells/strains/tissues -> cryovial; plasmids -> microcentrifuge tube).
	if it == "biosample" {
		if strings.Contains(sk, "细胞") || strings.Contains(sk, "cell") || strings.Contains(sk, "菌") || strings.Contains(sk, "strain") || strings.Contains(sk, "组织") || strings.Contains(sk, "tissue") || isCryoZone {
			return labsticker.VesselCryovial2
		}
		if strings.Contains(sk, "质粒") || strings.Contains(sk, "plasmid") {
			return labsticker.VesselEP15
		}
	}
	if isCryoZone && (packQty <= 0 || unit == "" || (unit == "ml" && packQty <= 5) || unit == "ul" || unit == "nl" || unit == "vial" || unit == "支") {
		return labsticker.VesselCryovial2
	}

	// Convert explicit pack quantity into mL (liquids) or mg (solids).
	volML := -1.0
	massMG := -1.0
	if packQty > 0 && unit != "" {
		switch unit {
		case "nl":
			volML = packQty * 1e-6
		case "ul":
			volML = packQty * 1e-3
		case "ml":
			volML = packQty
		case "l":
			volML = packQty * 1000
		case "ng":
			massMG = packQty * 1e-6
		case "ug":
			massMG = packQty * 1e-3
		case "mg":
			massMG = packQty
		case "g":
			massMG = packQty * 1000
		case "kg":
			massMG = packQty * 1e6
		}
	}
	if volML < 0 {
		if parsed := parseLargestVolumeML(name, volumeNote, location); parsed > 0 {
			volML = parsed
		}
	}

	// Explicit liquid volume rules.
	if volML >= 0 {
		if volML >= 50 && !isExplicitTube {
			if isLight || strings.Contains(combined, "戊二醛") || strings.Contains(combined, "glutaraldehyde") || strings.Contains(combined, "pfa") || strings.Contains(combined, "多聚甲醛") || strings.Contains(combined, "trizol") || strings.Contains(combined, "ecl") {
				return labsticker.VesselAmberBottle500
			}
			if strings.Contains(combined, "dmem") || strings.Contains(combined, "rpmi") || strings.Contains(combined, "培养基") || strings.Contains(combined, "fbs") || strings.Contains(combined, "胎牛血清") || strings.Contains(combined, "血清") {
				if strings.Contains(combined, "lb") || strings.Contains(combined, "摇瓶") {
					return labsticker.VesselErlenmeyer250
				}
				return labsticker.VesselMediaBottle500
			}
			return labsticker.VesselReagentGL45
		}
		if volML > 15 && volML <= 50 {
			return labsticker.VesselFalcon50
		}
		if volML > 2 && volML <= 15 {
			return labsticker.VesselFalcon15
		}
		if volML <= 2 {
			if isLight {
				return labsticker.VesselAmberMicrovial
			}
			return labsticker.VesselEP15
		}
	}

	// Explicit solid / lyophilized powder rules.
	if massMG >= 0 {
		if massMG >= 50000 { // >= 50 g bulk powder bottle
			if isLight {
				return labsticker.VesselAmberBottle500
			}
			return labsticker.VesselReagentGL45
		}
		if isLight && massMG <= 1000 {
			return labsticker.VesselAmberMicrovial
		}
		return labsticker.VesselSerumVial
	}

	if strings.Contains(combined, "冻干") || strings.Contains(combined, "西林瓶") || strings.Contains(combined, "lyophil") || unit == "iu" || unit == "u" || unit == "units" {
		return labsticker.VesselSerumVial
	}
	if isLight {
		return labsticker.VesselAmberMicrovial
	}
	return SuggestPantryVesselID(name, location, volumeNote)
}

// SuggestPantryVesselID infers the container silhouette for a pantry reagent,
// ensuring large bottles, buffers, media, solvents, and >= 50 mL containers
// get bottle/flask silhouettes rather than a 1.5 mL microcentrifuge EP tube.
func SuggestPantryVesselID(name, location, volumeNote string) labsticker.VesselID {
	combined := strings.ToLower(strings.TrimSpace(name + " " + volumeNote + " " + location))
	volML := parseLargestVolumeML(name, volumeNote, location)
	isLightSensitive := strings.Contains(combined, "避光") || strings.Contains(combined, "amber") || strings.Contains(combined, "棕色")
	isExplicitTube := (strings.Contains(combined, "离心管") || strings.Contains(combined, "falcon") || strings.Contains(combined, "ep管") || strings.Contains(combined, "ep 管")) && !strings.Contains(combined, "瓶")

	switch {
	case strings.Contains(combined, "pcr") && (strings.Contains(combined, "条") || strings.Contains(combined, "联") || strings.Contains(combined, "strip") || strings.Contains(combined, "0.2")):
		return labsticker.VesselPCRStrip
	case strings.Contains(combined, "dmem") || strings.Contains(combined, "rpmi") || strings.Contains(combined, "培养基") || strings.Contains(combined, "fbs") || strings.Contains(combined, "胎牛血清") || strings.Contains(combined, "血清"):
		if strings.Contains(combined, "lb") || strings.Contains(combined, "摇瓶") {
			return labsticker.VesselErlenmeyer250
		}
		return labsticker.VesselMediaBottle500
	case strings.Contains(combined, "戊二醛") || strings.Contains(combined, "glutaraldehyde") || strings.Contains(combined, "pfa") || strings.Contains(combined, "多聚甲醛") || strings.Contains(combined, "trizol") || strings.Contains(combined, "ecl"):
		return labsticker.VesselAmberBottle500
	case strings.Contains(combined, "pbs") || strings.Contains(combined, "hbss") || strings.Contains(combined, "tae") || strings.Contains(combined, "tbe") || strings.Contains(combined, "tbst") || strings.Contains(combined, "buffer") || strings.Contains(combined, "缓冲") || strings.Contains(combined, "乙醇") || strings.Contains(combined, "ethanol") || strings.Contains(combined, "甲醇") || strings.Contains(combined, "丙酮") || strings.Contains(combined, "异丙醇"):
		if isLightSensitive {
			return labsticker.VesselAmberBottle500
		}
		return labsticker.VesselReagentGL45
	case strings.Contains(combined, "瓶") && !strings.Contains(combined, "摇瓶") && !strings.Contains(combined, "西林瓶") && !strings.Contains(combined, "冻干"):
		if isLightSensitive {
			return labsticker.VesselAmberBottle500
		}
		return labsticker.VesselReagentGL45
	case volML >= 50 && !isExplicitTube:
		if isLightSensitive {
			return labsticker.VesselAmberBottle500
		}
		return labsticker.VesselReagentGL45
	default:
		return labsticker.SuggestVesselID(name+" "+volumeNote, location)
	}
}

// MetaForPantryItem returns the metadata for item, auto-suggesting an appropriate BioRender
// vessel silhouette from its name, volume note, and storage location when unset.
func (w *Workspace) MetaForPantryItem(item runs.PantryItem) PantryItemMeta {
	w.EnsurePantryMetaLoaded()
	m := w.PantryMeta[item.ID]
	if m.VesselID == "" {
		m.VesselID = SuggestPantryVesselID(item.Name, item.Location, m.VolumeNote)
	}
	return m
}

func clonePantryMeta(m PantryItemMeta) PantryItemMeta {
	out := m
	if len(m.Manuals) > 0 {
		out.Manuals = append([]PantryManual(nil), m.Manuals...)
	}
	if len(m.BoxSlots) > 0 {
		out.BoxSlots = append([]string(nil), m.BoxSlots...)
	}
	if len(m.StockLedger) > 0 {
		out.StockLedger = append([]reagent.StockTx(nil), m.StockLedger...)
	}
	return out
}

// OpenPantryByID switches Pantry to the reagents domain, locates item by ID, and opens its detail dialog.
func (w *Workspace) OpenPantryByID(id string) bool {
	w.pantryDomainTab = 0
	w.activeBoxID = ""
	w.ReloadPantry()
	if item, ok := findPantryItemByID(w.Pantry.Items, id); ok {
		w.OpenPantryDetail(item)
		return true
	}
	return false
}

// OpenNewPantryDialogOnDate opens the new reagent registration dialog pre-filled with PurchasedOn=dateYMD.
func (w *Workspace) OpenNewPantryDialogOnDate(dateYMD string) {
	w.pantryDomainTab = 0
	w.activeBoxID = ""
	w.pantryDateSigs = nil
	w.pantryDateOpen = nil
	w.OpenNewPantryDialog("")
	if strings.TrimSpace(dateYMD) != "" {
		w.PantryPurchasedOn = dateYMD
	}
}

// ProjectReagentCalendarEvents projects reagent purchase, opening, restock, and dual-expiry milestones.
func (w *Workspace) ProjectReagentCalendarEvents(today time.Time) []schedule.Event {
	w.EnsurePantryMetaLoaded()
	inputs := make([]reagent.LifecycleInput, 0, len(w.Pantry.Items))
	for _, it := range w.Pantry.Items {
		meta := w.MetaForPantryItem(it)
		inputs = append(inputs, reagent.LifecycleInput{
			ID:                  it.ID,
			Name:                it.Name,
			Location:            it.Location,
			PurchasedOn:         it.PurchasedOn,
			OpenedOn:            it.OpenedOn,
			ExpiresOn:           firstNonEmptyStr(meta.ExpiresOn, it.ExpiresOn),
			RestockBy:           meta.RestockBy,
			Status:              it.Status,
			ShelfLifeDays:       it.ShelfLifeDays,
			OpenedShelfLifeDays: it.OpenedShelfLifeDays,
			Exhausted:           it.Exhausted,
			RemainingQty:        meta.RemainingQty,
			LowStockThreshold:   meta.LowStockThreshold,
			QtyUnit:             meta.QtyUnit,
		})
	}
	return reagent.ProjectCalendarEvents(inputs, today)
}

type pantrySprint5State struct {
	mobileFiltersOpen  bool
	mobileEditMode     bool
	moreComplianceOpen bool
	customDeductOpen   bool
	spotlightBoxID     string
	spotlightSlot      string
	spotlightLabel     string
}

var (
	pantryS5Mu    sync.Mutex
	pantryS5Store = map[*Workspace]*pantrySprint5State{}
)

func (w *Workspace) pantryS5() *pantrySprint5State {
	pantryS5Mu.Lock()
	defer pantryS5Mu.Unlock()
	st := pantryS5Store[w]
	if st == nil {
		st = &pantrySprint5State{}
		pantryS5Store[w] = st
	}
	return st
}

func (w *Workspace) draftHasComplianceFields() bool {
	m := w.pantryDraftMeta
	return strings.TrimSpace(m.Vendor) != "" ||
		strings.TrimSpace(m.CatalogNo) != "" ||
		strings.TrimSpace(m.LotNo) != "" ||
		strings.TrimSpace(m.VolumeNote) != "" ||
		strings.TrimSpace(w.PantryPurchasedOn) != "" ||
		strings.TrimSpace(w.PantryOpenedOn) != "" ||
		strings.TrimSpace(w.pantryExpiresOn) != "" ||
		strings.TrimSpace(w.PantryShelfLifeDays) != "" ||
		strings.TrimSpace(w.pantryOpenedDaysStr) != "" ||
		strings.TrimSpace(m.ProductURL) != "" ||
		len(m.Manuals) > 0 ||
		strings.TrimSpace(m.Notes) != "" ||
		m.LowStockThreshold > 0 ||
		strings.TrimSpace(m.RestockBy) != "" ||
		isHarvestedTissueTube(w.PantryID, m) ||
		hasContradictoryPantryDates(w.PantryPurchasedOn, w.pantryExpiresOn)
}

func (w *Workspace) pantryVesselSignal() *ui.Signal[string] {
	if w == nil {
		return ui.NewSignal("")
	}
	if w.pantryVesselSig == nil {
		w.pantryVesselSig = ui.NewSignal(string(w.pantryDraftMeta.VesselID))
	}
	return w.pantryVesselSig
}

func (w *Workspace) syncDraftVesselSignal() {
	if w == nil || w.pantryVesselSig == nil {
		return
	}
	next := string(w.pantryDraftMeta.VesselID)
	if w.pantryVesselSig.Peek() != next {
		w.pantryVesselSig.Set(next)
	}
}

func (w *Workspace) setDraftVesselID(v labsticker.VesselID) {
	if w == nil {
		return
	}
	w.pantryDraftMeta.VesselID = v
	w.syncDraftVesselSignal()
}

// OpenPantryDetail opens the reagent detail dialog pre-populated for an existing reagent.
func (w *Workspace) OpenPantryDetail(item runs.PantryItem) {
	w.EditPantry(item)
	w.pantryDraftMeta = clonePantryMeta(w.MetaForPantryItem(item))
	if w.pantryDraftMeta.BoxSlot != "" {
		w.pantryDraftMeta.BoxSlot = NormalizeBoxSlot(w.pantryDraftMeta.BoxSlot)
	}
	switch {
	case item.Exhausted || item.Status == "exhausted" || pantryIsDepleted(item, w.pantryDraftMeta):
		w.pantryStatusIdx = 2
	case item.OpenedOn != "" || item.Status == "opened" || item.Status == "near_expiry" || item.Status == "expired":
		w.pantryStatusIdx = 1
	default:
		w.pantryStatusIdx = 0
	}
	w.pantryPickerOpen = false
	w.pantryConfirmDel = false
	w.setPantryDirtyConfirm(false)
	w.pantryNeedInitialFocus = true
	w.pantryVesselUserPicked = true
	w.pantryLocationUserEdited = true
	w.pantryDispenseStr = ""
	w.pantryDispenseUnit = firstNonEmptyStr(w.pantryDraftMeta.QtyUnit, "mL")
	w.pantryExpiresOn = firstNonEmptyStr(w.pantryDraftMeta.ExpiresOn, item.ExpiresOn)
	w.mobileDispenseOpen = false
	w.pantryDialogErr = ""
	w.pantryDateSigs = nil
	w.pantryDateOpen = nil
	w.pantryCalScrollPending = ""
	p5 := w.pantryS5()
	p5.mobileEditMode = false
	p5.customDeductOpen = false
	p5.moreComplianceOpen = w.draftHasComplianceFields()
	w.PantryDialogOpen = true
	w.syncDraftVesselSignal()
	w.capturePantryFormSnapshot()
	w.Invalidate()
}

// OpenNewPantryDialog opens the reagent detail dialog in creation mode, optionally pre-filling location.
func (w *Workspace) OpenNewPantryDialog(presetLocation string) {
	w.clearPantryForm()
	w.PantryLocation = strings.TrimSpace(presetLocation)
	w.pantryDraftMeta = PantryItemMeta{
		VesselID: SuggestPantryVesselID("", w.PantryLocation, ""),
		QtyUnit:  "mL",
	}
	w.pantryStatusIdx = 0
	w.pantryPickerOpen = false
	w.pantryConfirmDel = false
	w.setPantryDirtyConfirm(false)
	w.pantryNeedInitialFocus = true
	w.pantryVesselUserPicked = false
	w.pantryLocationUserEdited = false
	w.pantryDispenseStr = ""
	w.pantryDispenseUnit = "mL"
	w.pantryExpiresOn = ""
	w.mobileDispenseOpen = false
	w.pantryDialogErr = ""
	w.pantryDateSigs = nil
	w.pantryDateOpen = nil
	w.pantryCalScrollPending = ""
	p5 := w.pantryS5()
	p5.mobileEditMode = true
	p5.customDeductOpen = false
	p5.moreComplianceOpen = false
	w.PantryDialogOpen = true
	w.syncDraftVesselSignal()
	w.capturePantryFormSnapshot()
	w.Invalidate()
}

func (w *Workspace) draftCabinetCompatibilityNotice() (string, bool) {
	loc := strings.TrimSpace(w.PantryLocation)
	if loc == "" {
		return "", false
	}
	draftHz, ok := labguide.LookupChemicalHazard(w.PantryName)
	if !ok && strings.TrimSpace(w.pantryDraftMeta.Notes) != "" {
		draftHz, ok = labguide.LookupChemicalHazard(w.pantryDraftMeta.Notes)
	}
	if !ok || len(draftHz.Tags) == 0 {
		return "", false
	}
	existing := map[string][]string{}
	for _, it := range w.Pantry.Items {
		if w.PantryID != "" && it.ID == w.PantryID {
			continue
		}
		if it.Exhausted || it.Status == "exhausted" {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(it.Location), loc) {
			continue
		}
		hz, exOK := labguide.LookupChemicalHazard(it.Name)
		if !exOK {
			meta := w.MetaForPantryItem(it)
			if strings.TrimSpace(meta.Notes) != "" {
				hz, exOK = labguide.LookupChemicalHazard(meta.Notes)
			}
		}
		if exOK && len(hz.Tags) > 0 {
			existing[it.Name] = hz.Tags
		}
	}
	if len(existing) == 0 {
		return "", false
	}
	return labguide.CheckCabinetCompatibility(draftHz.Tags, existing)
}

func zonePresetLocation(zone string) string {
	switch strings.TrimSpace(zone) {
	case "-196":
		return "-196°C 液氮"
	case "-80":
		return "-80°C"
	case "-20":
		return "-20°C 酶盒"
	case "4C":
		return "4°C 冷藏架"
	case "ambient":
		return "常温避光"
	default:
		return ""
	}
}

// SelectDraftVessel sets the BioRender vessel sticker in the currently open reagent dialog.
func (w *Workspace) SelectDraftVessel(v labsticker.VesselID) {
	w.setDraftVesselID(v)
	w.pantryDraftMeta.CustomStickerRel = ""
	w.pantryVesselUserPicked = true
}

// SetDraftCustomSticker imports an external PNG/JPG and binds it as the reagent's die-cut sticker.
func (w *Workspace) SetDraftCustomSticker(srcPath string) error {
	srcPath = strings.TrimSpace(srcPath)
	if srcPath == "" {
		return fmt.Errorf("未选择图片文件")
	}
	ext := strings.ToLower(filepath.Ext(srcPath))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		return fmt.Errorf("贴纸图片仅支持 PNG 或 JPG 格式")
	}
	itemKey := w.PantryID
	if itemKey == "" {
		itemKey = fmt.Sprintf("draft-%d", time.Now().Unix()%100000)
	}
	storedRel := srcPath
	if w.Callbacks.ImportPantryFile != nil {
		rel, _, _, err := w.Callbacks.ImportPantryFile(itemKey, srcPath)
		if err != nil {
			return err
		}
		storedRel = rel
	}
	w.pantryDraftMeta.CustomStickerRel = storedRel
	w.pantryVesselUserPicked = true
	customStickerMu.Lock()
	if w.pantryCustomImages != nil {
		delete(w.pantryCustomImages, storedRel)
	}
	customStickerMu.Unlock()
	w.pantryDialogErr = ""
	return nil
}

// AttachManualFiles imports one or more local reagent manuals/datasheets (PDF, image, doc)
// into the current dialog draft and persists metadata immediately when editing an existing item.
func (w *Workspace) AttachManualFiles(paths []string) error {
	w.EnsurePantryMetaLoaded()
	itemKey := w.PantryID
	if itemKey == "" {
		itemKey = fmt.Sprintf("draft-%d", time.Now().Unix()%100000)
	}
	added := 0
	var firstPDFPath, firstPDFName string
	for _, src := range paths {
		src = strings.TrimSpace(src)
		if src == "" {
			continue
		}
		storedRel := src
		name := filepath.Base(src)
		var sizeBytes int64
		if st, err := os.Stat(src); err == nil {
			sizeBytes = st.Size()
		}
		if w.Callbacks.ImportPantryFile != nil {
			rel, importedName, sz, err := w.Callbacks.ImportPantryFile(itemKey, src)
			if err != nil {
				w.pantryDialogErr = fmt.Sprintf("导入说明书 %q 失败：%v", name, err)
				return err
			}
			storedRel = rel
			if importedName != "" {
				name = importedName
			}
			sizeBytes = sz
		}
		manual := PantryManual{
			ID:        fmt.Sprintf("man-%d-%d", time.Now().UnixNano()%1000000, len(w.pantryDraftMeta.Manuals)+1),
			FileName:  name,
			StoredRel: storedRel,
			SizeBytes: sizeBytes,
			AddedOn:   time.Now().Format("2006-01-02"),
		}
		w.pantryDraftMeta.Manuals = append(w.pantryDraftMeta.Manuals, manual)
		if firstPDFPath == "" && (strings.EqualFold(filepath.Ext(name), ".pdf") || strings.EqualFold(filepath.Ext(src), ".pdf")) {
			if sizeBytes <= maxManualPDFParseBytes {
				firstPDFPath = src
				firstPDFName = name
			}
		}
		added++
	}
	if added > 0 && w.PantryID != "" {
		w.PantryMeta[w.PantryID] = clonePantryMeta(w.pantryDraftMeta)
		if err := w.savePantryMeta(); err != nil {
			w.pantryDialogErr = err.Error()
			return err
		}
	}
	w.pantryDialogErr = ""
	if firstPDFPath != "" {
		w.parseManualPDFForLookup(firstPDFPath, firstPDFName)
	}
	return nil
}

// RemoveManualFile removes a manual attachment from the current reagent draft.
func (w *Workspace) RemoveManualFile(manualID string) {
	kept := make([]PantryManual, 0, len(w.pantryDraftMeta.Manuals))
	for _, m := range w.pantryDraftMeta.Manuals {
		if m.ID != manualID {
			kept = append(kept, m)
		}
	}
	w.pantryDraftMeta.Manuals = kept
	if w.PantryID != "" {
		w.EnsurePantryMetaLoaded()
		w.PantryMeta[w.PantryID] = clonePantryMeta(w.pantryDraftMeta)
		_ = w.savePantryMeta()
	}
}

// OpenManualFile opens an attached reagent datasheet/manual in the system viewer.
func (w *Workspace) OpenManualFile(m PantryManual) error {
	abs := m.StoredRel
	if w.Callbacks.ResolvePantryFile != nil {
		if resolved := w.Callbacks.ResolvePantryFile(m.StoredRel); resolved != "" {
			abs = resolved
		}
	}
	if w.Callbacks.OpenLocalFile != nil {
		if err := w.Callbacks.OpenLocalFile(abs); err != nil {
			w.pantryDialogErr = "打开说明书失败：" + err.Error()
			return err
		}
	}
	w.pantryDialogErr = ""
	return nil
}

// ValidateProductURL normalizes and validates a user-entered reagent catalog/vendor URL.
func ValidateProductURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	candidate := trimmed
	if !strings.Contains(candidate, "://") && (strings.HasPrefix(candidate, "www.") || strings.Contains(candidate, ".")) && !strings.ContainsAny(candidate, " \t\n:") {
		candidate = "https://" + candidate
	}
	u, err := url.Parse(candidate)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("产品网址需以 http:// 或 https:// 开头（当前：%q）", trimmed)
	}
	return u.String(), nil
}

// ValidateAndOpenProductURL checks the URL scheme and opens it in the external browser.
func (w *Workspace) ValidateAndOpenProductURL(raw string) error {
	normalized, err := ValidateProductURL(raw)
	if err != nil {
		w.pantryDialogErr = err.Error()
		return err
	}
	if normalized == "" {
		w.pantryDialogErr = "请先填写产品主页或货号链接"
		return fmt.Errorf("%s", w.pantryDialogErr)
	}
	w.pantryDraftMeta.ProductURL = normalized
	if w.Callbacks.OpenExternalURL != nil {
		if err := w.Callbacks.OpenExternalURL(normalized); err != nil {
			w.pantryDialogErr = "打开产品网址失败：" + err.Error()
			return err
		}
	}
	w.pantryDialogErr = ""
	return nil
}

// SavePantryDetail validates and commits both Core PantryItem fields and extended metadata
// (vessel sticker, vendor URL, and attached manuals) from the detail dialog.
func (w *Workspace) SavePantryDetail() bool {
	w.pantryDialogErr = ""
	w.EnsurePantryMetaLoaded()

	name := strings.TrimSpace(w.PantryName)
	if name == "" {
		w.pantryDialogErr = "请输入试剂或耗材名称"
		return false
	}
	normalizedURL, err := ValidateProductURL(w.pantryDraftMeta.ProductURL)
	if err != nil {
		w.pantryDialogErr = err.Error()
		return false
	}
	w.pantryDraftMeta.ProductURL = normalizedURL

	var days *uint32
	if value := strings.TrimSpace(w.PantryShelfLifeDays); value != "" {
		n, err := strconv.ParseUint(value, 10, 32)
		if err != nil || n == 0 {
			w.pantryDialogErr = "保质期请输入正整数天数"
			return false
		}
		d := uint32(n)
		days = &d
	}

	var openedDays *uint32
	if value := strings.TrimSpace(w.pantryOpenedDaysStr); value != "" {
		n, err := strconv.ParseUint(value, 10, 32)
		if err != nil || n == 0 {
			w.pantryDialogErr = "开封后保质期请输入正整数天数"
			return false
		}
		d := uint32(n)
		openedDays = &d
	}
	w.PantryOpenedShelfLifeDays = openedDays

	switch w.pantryStatusIdx {
	case 0:
		w.PantryExhausted = false
	case 1:
		w.PantryExhausted = false
		if strings.TrimSpace(w.PantryOpenedOn) == "" {
			w.PantryOpenedOn = time.Now().Format("2006-01-02")
		}
	case 2:
		w.PantryExhausted = true
	}

	// Validate optional storage box & slot coordinate assignment before saving.
	w.EnsurePantryBoxesLoaded()
	locationOut := strings.TrimSpace(w.PantryLocation)
	meta := clonePantryMeta(w.pantryDraftMeta)
	// Avoid marking brand-new or legacy untracked items with untouched default "mL" and 0 qty as exhausted.
	if !w.PantryExhausted && meta.RemainingQty <= 0 && meta.LowStockThreshold <= 0 && len(meta.StockLedger) == 0 && strings.TrimSpace(meta.QtyUnit) == "mL" {
		wasTracked := false
		if w.PantryID != "" {
			if prevMeta, ok := w.PantryMeta[w.PantryID]; ok {
				wasTracked = pantryHasQtyTracking(prevMeta)
			}
		}
		if !wasTracked {
			meta.QtyUnit = ""
		}
	}
	if pantryHasQtyTracking(meta) && meta.RemainingQty <= 0 {
		w.PantryExhausted = true
	}
	if strings.TrimSpace(meta.BoxID) == "" {
		meta.BoxID = ""
		meta.BoxSlot = ""
		meta.BoxSlots = nil
	} else {
		box, ok := w.FindPantryBox(meta.BoxID)
		if !ok {
			w.pantryDialogErr = "所选收纳盒不存在，请重新选择"
			return false
		}
		normSlot := NormalizeBoxSlot(meta.BoxSlot)
		if normSlot == "" {
			normSlot = w.FirstEmptyBoxSlot(box)
		}
		if normSlot == "" {
			w.pantryDialogErr = fmt.Sprintf("收纳盒「%s」已满，请切换盒子或改放货架", box.Name)
			return false
		}
		if _, _, valid := ParseBoxSlot(normSlot, box.Rows, box.Cols); !valid {
			w.pantryDialogErr = fmt.Sprintf("孔位 %q 超出「%s」范围（最大 %c%d）", normSlot, box.Name, 'A'+box.Rows-1, box.Cols)
			return false
		}
		slotMap := w.BoxSlotMap(box)
		if existing, taken := slotMap[normSlot]; taken && existing.ID != w.PantryID {
			w.pantryDialogErr = fmt.Sprintf("孔位 %s 已被「%s」占用，请换其他空位", normSlot, existing.Name)
			return false
		}
		meta.BoxSlot = normSlot
		if len(meta.BoxSlots) > 1 {
			meta.BoxSlots[0] = normSlot
			meta.BoxSlots = ItemBoxSlots(meta)
			meta.BoxSlot = meta.BoxSlots[0]
		} else {
			meta.BoxSlots = nil
		}
		locationOut = formatBoxItemLocation(box, FormatSlotList(ItemBoxSlots(meta)))
		w.PantryLocation = locationOut
	}

	if w.Callbacks.UpsertPantry == nil {
		w.pantryDialogErr = "储藏室保存回调未配置"
		return false
	}

	input := runs.PantryUpsert{
		ID:                  w.PantryID,
		Name:                name,
		Location:            locationOut,
		PurchasedOn:         strings.TrimSpace(w.PantryPurchasedOn),
		OpenedOn:            strings.TrimSpace(w.PantryOpenedOn),
		ShelfLifeDays:       days,
		OpenedShelfLifeDays: w.PantryOpenedShelfLifeDays,
		Exhausted:           w.PantryExhausted,
	}
	if w.PantryID != "" {
		for _, item := range w.Pantry.Items {
			if item.ID == w.PantryID {
				revision := item.Revision
				input.ExpectedRevision = &revision
				break
			}
		}
	}

	saved, err := w.Callbacks.UpsertPantry(input)
	if err != nil {
		w.pantryDialogErr = err.Error()
		return false
	}

	if meta.CustomStickerRel == "" && (meta.VesselID == "" || (w.PantryID == "" && !w.pantryVesselUserPicked)) {
		meta.VesselID = SuggestPantryVesselID(saved.Name, saved.Location, meta.VolumeNote)
	}
	meta.Vendor = strings.TrimSpace(meta.Vendor)
	meta.CatalogNo = strings.TrimSpace(meta.CatalogNo)
	meta.LotNo = strings.TrimSpace(meta.LotNo)
	meta.VolumeNote = strings.TrimSpace(meta.VolumeNote)
	meta.Notes = strings.TrimSpace(meta.Notes)
	meta.ExpiresOn = strings.TrimSpace(w.pantryExpiresOn)
	w.PantryMeta[saved.ID] = meta
	if err := w.savePantryMeta(); err != nil {
		w.pantryDialogErr = "档案附加信息保存失败：" + err.Error()
		return false
	}

	if meta.BoxID != "" && w.activeBoxID == meta.BoxID {
		w.selectedBoxSlot = meta.BoxSlot
	}

	w.PantryDialogOpen = false
	w.pantryConfirmDel = false
	w.setPantryDirtyConfirm(false)
	w.pantryInitialSnapshot = ""
	w.pantryDateSigs = nil
	w.pantryDateOpen = nil
	w.ReloadPantry()
	if w.Callbacks.OnScheduleChanged != nil {
		w.Callbacks.OnScheduleChanged()
	}
	if w.Error == "" {
		w.Status = "已保存试剂档案：" + saved.Name
	}
	return true
}

func (w *Workspace) pantryFormSnapshot() string {
	return strings.Join([]string{
		w.PantryName,
		w.PantryLocation,
		w.PantryPurchasedOn,
		w.PantryOpenedOn,
		w.PantryShelfLifeDays,
		w.pantryExpiresOn,
		w.pantryOpenedDaysStr,
		strconv.Itoa(w.pantryStatusIdx),
		w.pantryDraftMeta.ItemType,
		w.pantryDraftMeta.SampleKind,
		w.pantryDraftMeta.Vendor,
		w.pantryDraftMeta.CatalogNo,
		w.pantryDraftMeta.LotNo,
		w.pantryDraftMeta.VolumeNote,
		w.pantryDraftMeta.ProductURL,
		w.pantryDraftMeta.Notes,
		w.pantryDraftMeta.Passage,
		w.pantryDraftMeta.CryoMedium,
		w.pantryDraftMeta.Concentration,
		w.pantryDraftMeta.Operator,
		w.pantryDraftMeta.BoxID,
		w.pantryDraftMeta.BoxSlot,
		strconv.FormatFloat(w.pantryDraftMeta.RemainingQty, 'f', 3, 64),
		strconv.FormatFloat(w.pantryDraftMeta.LowStockThreshold, 'f', 3, 64),
		firstNonEmptyStr(w.pantryDraftMeta.QtyUnit, "mL"),
		w.pantryDraftMeta.RestockBy,
		strconv.Itoa(len(w.pantryDraftMeta.Manuals)),
	}, "\x00")
}

func (w *Workspace) capturePantryFormSnapshot() {
	w.pantryInitialSnapshot = w.pantryFormSnapshot()
}

// IsPantryFormDirty reports whether the open reagent dialog has unsaved user edits.
func (w *Workspace) IsPantryFormDirty() bool {
	if !w.PantryDialogOpen {
		return false
	}
	return w.pantryInitialSnapshot != "" && w.pantryFormSnapshot() != w.pantryInitialSnapshot
}

// RequestClosePantryDialog closes the reagent dialog cleanly when untouched, or opens
// an inline confirmation guard when unsaved edits exist.
func (w *Workspace) RequestClosePantryDialog() bool {
	if w.IsPantryFormDirty() {
		w.setPantryDirtyConfirm(true)
		return false
	}
	w.PantryDialogOpen = false
	w.pantryConfirmDel = false
	w.setPantryDirtyConfirm(false)
	w.pantryDialogErr = ""
	w.Invalidate()
	return true
}

// ForceClosePantryDialog discards unsaved edits and closes the reagent dialog.
func (w *Workspace) ForceClosePantryDialog() {
	w.PantryDialogOpen = false
	w.pantryConfirmDel = false
	w.setPantryDirtyConfirm(false)
	w.pantryDialogErr = ""
	w.pantryInitialSnapshot = ""
	w.resetPantryLookupState()
	w.Invalidate()
}

// SetPantryDraftZone switches the reagent dialog's temperature zone and cleanly
// detaches any previously assigned storage box/slot from a different zone so
// 4°C/RT items are never silently locked into a -20°C/-80°C cryo box.
func (w *Workspace) SetPantryDraftZone(zoneKey string) {
	if w.pantryDraftMeta.BoxID != "" {
		if bx, ok := w.FindPantryBox(w.pantryDraftMeta.BoxID); !ok || bx.ZoneKey != zoneKey {
			w.pantryDraftMeta.BoxID = ""
			w.pantryDraftMeta.BoxSlot = ""
			w.pantryDraftMeta.BoxSlots = nil
		}
	}
	w.PantryLocation = zonePresetLocation(zoneKey)
	w.pantryLocationUserEdited = true
	w.Invalidate()
}

// SyncPantryShelfLifeFromExpiresOn bi-directionally updates PantryShelfLifeDays
// when the user picks an explicit EXP date directly.
func (w *Workspace) SyncPantryShelfLifeFromExpiresOn() {
	expStr := strings.TrimSpace(w.pantryExpiresOn)
	w.pantryDraftMeta.ExpiresOn = expStr
	if expStr == "" {
		return
	}
	exp, err := time.ParseInLocation("2006-01-02", expStr, time.Local)
	if err != nil {
		return
	}
	base := w.pantryAsOfTime()
	if pStr := strings.TrimSpace(w.PantryPurchasedOn); pStr != "" {
		if p, pErr := time.ParseInLocation("2006-01-02", pStr, time.Local); pErr == nil {
			base = p
		}
	} else {
		base = time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, time.Local)
	}
	expDay := time.Date(exp.Year(), exp.Month(), exp.Day(), 0, 0, 0, 0, time.Local)
	days := int(expDay.Sub(base).Hours()/24 + 0.5)
	if days > 0 {
		w.PantryShelfLifeDays = strconv.Itoa(days)
	}
}

// SyncPantryExpiresOnFromShelfLife bi-directionally updates the direct EXP date
// preview when PurchasedOn or ShelfLifeDays changes.
func (w *Workspace) SyncPantryExpiresOnFromShelfLife() {
	daysStr := strings.TrimSpace(w.PantryShelfLifeDays)
	if daysStr == "" {
		return
	}
	n, err := strconv.Atoi(daysStr)
	if err != nil || n <= 0 {
		return
	}
	pStr := strings.TrimSpace(w.PantryPurchasedOn)
	if pStr == "" {
		return
	}
	p, pErr := time.ParseInLocation("2006-01-02", pStr, time.Local)
	if pErr != nil {
		return
	}
	expStr := p.AddDate(0, 0, n).Format("2006-01-02")
	w.pantryExpiresOn = expStr
	w.pantryDraftMeta.ExpiresOn = expStr
}

// SavePantryDetailAndContinue saves the current new reagent and immediately resets
// the entire form for batch onboarding without cross-writing ledger/unit/notes or
// locking the user into the previous cryo box.
func (w *Workspace) SavePantryDetailAndContinue() bool {
	prevLoc := w.PantryLocation
	prevBoxID := w.pantryDraftMeta.BoxID
	prevItemType := w.pantryDraftMeta.ItemType
	prevSampleKind := w.pantryDraftMeta.SampleKind
	if prevBoxID != "" {
		if bx, ok := w.FindPantryBox(prevBoxID); ok {
			prevLoc = zonePresetLocation(bx.ZoneKey)
		}
	}
	if !w.SavePantryDetail() {
		return false
	}
	savedMsg := w.Status
	w.OpenNewPantryDialog(prevLoc)
	if prevItemType != "" {
		w.pantryDraftMeta.ItemType = prevItemType
	}
	if prevSampleKind != "" {
		w.pantryDraftMeta.SampleKind = prevSampleKind
	}
	w.capturePantryFormSnapshot()
	if savedMsg != "" {
		w.Status = savedMsg + "，可继续录入下一项"
	} else {
		w.Status = "已保存，可继续录入下一项"
	}
	w.Invalidate()
	return true
}

func normalizeVolumeUnit(u string) string {
	s := strings.ToLower(strings.TrimSpace(u))
	switch s {
	case "μl", "ul", "µl", "微升":
		return "ul"
	case "ml", "毫升":
		return "ml"
	case "l", "升":
		return "l"
	default:
		return s
	}
}

func convertVolumeUnit(amount float64, fromUnit, toUnit string) (float64, error) {
	f := normalizeVolumeUnit(fromUnit)
	t := normalizeVolumeUnit(toUnit)
	if f == "" || t == "" || f == t {
		return amount, nil
	}
	toML := map[string]float64{"ul": 0.001, "ml": 1.0, "l": 1000.0}
	fm, fok := toML[f]
	tm, tok := toML[t]
	if !fok || !tok {
		return 0, fmt.Errorf("无法从 %s 换算至库存单位 %s", fromUnit, toUnit)
	}
	return amount * fm / tm, nil
}

func normalizeMassUnit(u string) string {
	s := strings.ToLower(strings.TrimSpace(u))
	switch s {
	case "μg", "ug", "µg", "微克":
		return "ug"
	case "mg", "毫克":
		return "mg"
	case "g", "克":
		return "g"
	case "kg", "千克", "公斤":
		return "kg"
	default:
		return s
	}
}

func isVolumeUnit(u string) bool {
	switch normalizeVolumeUnit(u) {
	case "ul", "ml", "l":
		return true
	default:
		return false
	}
}

func isMassUnit(u string) bool {
	switch normalizeMassUnit(u) {
	case "ug", "mg", "g", "kg":
		return true
	default:
		return false
	}
}

var asciiMicroUnitRE = regexp.MustCompile(`(^|[^A-Za-z])u([LgM])([^A-Za-z]|$)`)

// normalizeDisplayMicroUnits converts ASCII micro-unit tokens (uL, ug, uM)
// into SI symbols (µL, µg, µM) for user-facing labels and readouts.
func normalizeDisplayMicroUnits(s string) string {
	if s == "" || (!strings.Contains(s, "uL") && !strings.Contains(s, "ug") && !strings.Contains(s, "uM")) {
		return s
	}
	out := asciiMicroUnitRE.ReplaceAllString(s, "${1}µ${2}${3}")
	return asciiMicroUnitRE.ReplaceAllString(out, "${1}µ${2}${3}")
}

func dispenseUnitFamily(u string) []string {
	switch {
	case isVolumeUnit(u):
		return []string{"μL", "mL", "L"}
	case isMassUnit(u):
		return []string{"µg", "mg", "g", "kg"}
	default:
		u = strings.TrimSpace(u)
		if u == "" {
			return []string{"μL", "mL", "L"}
		}
		return []string{normalizeDisplayMicroUnits(u)}
	}
}

func samePhysicalUnit(a, b string) bool {
	if a == b {
		return true
	}
	if isVolumeUnit(a) && isVolumeUnit(b) {
		return normalizeVolumeUnit(a) == normalizeVolumeUnit(b)
	}
	if isMassUnit(a) && isMassUnit(b) {
		return normalizeMassUnit(a) == normalizeMassUnit(b)
	}
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// ConvertQuantityUnit converts amount from fromUnit to toUnit for supported
// volume (uL/mL/L) and mass (ug/mg/g/kg) families.
func ConvertQuantityUnit(amount float64, fromUnit, toUnit string) (float64, error) {
	return convertQuantityUnit(amount, fromUnit, toUnit)
}

func convertQuantityUnit(amount float64, fromUnit, toUnit string) (float64, error) {
	if samePhysicalUnit(fromUnit, toUnit) {
		return amount, nil
	}
	if isMassUnit(fromUnit) && isMassUnit(toUnit) {
		f := normalizeMassUnit(fromUnit)
		t := normalizeMassUnit(toUnit)
		if f == t {
			return amount, nil
		}
		toG := map[string]float64{"ug": 1e-6, "mg": 0.001, "g": 1.0, "kg": 1000.0}
		return amount * toG[f] / toG[t], nil
	}
	return convertVolumeUnit(amount, fromUnit, toUnit)
}

type quickDeductPreset struct {
	Delta float64
	Unit  string
	Label string
}

func quickDeductPresetsForUnit(unit string) []quickDeductPreset {
	trimmed := strings.TrimSpace(unit)
	if isVolumeUnit(trimmed) {
		switch normalizeVolumeUnit(trimmed) {
		case "ul":
			return []quickDeductPreset{
				{Delta: -5, Unit: "μL", Label: "-5 μL"},
				{Delta: -10, Unit: "μL", Label: "-10 μL"},
				{Delta: -50, Unit: "μL", Label: "-50 μL"},
				{Delta: -100, Unit: "μL", Label: "-100 μL"},
			}
		case "ml":
			return []quickDeductPreset{
				{Delta: -1, Unit: "mL", Label: "-1 mL"},
				{Delta: -5, Unit: "mL", Label: "-5 mL"},
				{Delta: -25, Unit: "mL", Label: "-25 mL"},
				{Delta: -50, Unit: "mL", Label: "-50 mL"},
			}
		case "l":
			return []quickDeductPreset{
				{Delta: -0.1, Unit: "L", Label: "-0.1 L"},
				{Delta: -0.5, Unit: "L", Label: "-0.5 L"},
				{Delta: -1, Unit: "L", Label: "-1 L"},
				{Delta: -2, Unit: "L", Label: "-2 L"},
			}
		}
	}
	if isMassUnit(trimmed) {
		switch normalizeMassUnit(trimmed) {
		case "ug":
			return []quickDeductPreset{
				{Delta: -1, Unit: "µg", Label: "-1 µg"},
				{Delta: -5, Unit: "µg", Label: "-5 µg"},
				{Delta: -10, Unit: "µg", Label: "-10 µg"},
				{Delta: -50, Unit: "µg", Label: "-50 µg"},
			}
		case "mg":
			return []quickDeductPreset{
				{Delta: -1, Unit: "mg", Label: "-1 mg"},
				{Delta: -5, Unit: "mg", Label: "-5 mg"},
				{Delta: -10, Unit: "mg", Label: "-10 mg"},
				{Delta: -50, Unit: "mg", Label: "-50 mg"},
			}
		case "g":
			return []quickDeductPreset{
				{Delta: -0.1, Unit: "g", Label: "-0.1 g"},
				{Delta: -0.5, Unit: "g", Label: "-0.5 g"},
				{Delta: -1, Unit: "g", Label: "-1 g"},
				{Delta: -5, Unit: "g", Label: "-5 g"},
			}
		case "kg":
			return []quickDeductPreset{
				{Delta: -0.1, Unit: "kg", Label: "-0.1 kg"},
				{Delta: -0.5, Unit: "kg", Label: "-0.5 kg"},
				{Delta: -1, Unit: "kg", Label: "-1 kg"},
				{Delta: -2, Unit: "kg", Label: "-2 kg"},
			}
		}
	}
	if trimmed == "" {
		return []quickDeductPreset{
			{Delta: -1, Unit: "", Label: "-1"},
			{Delta: -2, Unit: "", Label: "-2"},
			{Delta: -5, Unit: "", Label: "-5"},
			{Delta: -10, Unit: "", Label: "-10"},
		}
	}
	disp := normalizeDisplayMicroUnits(trimmed)
	return []quickDeductPreset{
		{Delta: -1, Unit: disp, Label: fmt.Sprintf("-1 %s", disp)},
		{Delta: -2, Unit: disp, Label: fmt.Sprintf("-2 %s", disp)},
		{Delta: -5, Unit: disp, Label: fmt.Sprintf("-5 %s", disp)},
		{Delta: -10, Unit: disp, Label: fmt.Sprintf("-10 %s", disp)},
	}
}

func ensureDispenseUnitInFamily(w *Workspace, stockUnit string) []string {
	opts := dispenseUnitFamily(stockUnit)
	for _, u := range opts {
		if samePhysicalUnit(w.pantryDispenseUnit, u) {
			return opts
		}
	}
	if len(opts) > 0 {
		w.pantryDispenseUnit = firstNonEmptyStr(normalizeDisplayMicroUnits(stockUnit), opts[0])
	}
	return opts
}

// renderPantryQtyAndUnitFields renders clearly separated quantity-number and unit inputs
// so users never accidentally type a numeric quantity into the unit text field.
func renderPantryQtyAndUnitFields(w *Workspace, tok theme.Tokens, scrubKey, qtyLabel, unitKey string, mobile bool) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	scrubW := float32(tok.Spacing48) * 2.4
	unitMinW := float32(tok.Spacing48) * 2.0
	if mobile {
		scrubW = float32(tok.Spacing48) * 2.6
		unitMinW = float32(tok.Spacing48) * 2.2
	}
	ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Text(qtyLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
		kit.ScrubNumber(scrubKey, tok, &w.pantryDraftMeta.RemainingQty, kit.ScrubOptions{
			Unit: "", Min: 0, Max: 100000, Step: 0.5, Decimals: 1, Width: scrubW,
		})
	})
	ui.Box().Style(s.Width(1), s.Height(float32(tok.Spacing24)), s.Background(tok.HairlineDivider), s.NoShrink(true))
	unitCol := ui.Column().Style(s.MinWidth(unitMinW), s.Gap(float32(tok.Spacing4)))
	if mobile {
		unitCol.Style(s.Grow(1))
	} else {
		unitCol.Style(s.Width(float32(tok.Spacing48) * 2.4))
	}
	unitCol.Children(func() {
		ui.Text("单位").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
		ui.Box().Style(
			s.Width(s.Fill),
			s.Radius(float32(tok.ControlRadius)),
			s.Background(tok.RecessedWell),
		).Children(func() {
			tb := bindPantryTextBox(w, unitKey, &w.pantryDraftMeta.QtyUnit, components.TextBoxOptions{Placeholder: "如 mL / µL / µg / g"})
			if mobile {
				tb.Style(s.Width(s.Fill), s.MinHeight(t.Space(11)))
			} else {
				tb.Style(s.Width(s.Fill))
			}
		})
	})
}

// ApplyCustomPantryDispense parses w.pantryDispenseStr with unit w.pantryDispenseUnit
// (µL / mL / L or µg / mg / g / kg), converts to the reagent's stock unit, and logs a TxOut ledger transaction.
func (w *Workspace) ApplyCustomPantryDispense() error {
	raw := strings.TrimSpace(w.pantryDispenseStr)
	if raw == "" {
		err := fmt.Errorf("请输入领用数量")
		w.pantryDialogErr = err.Error()
		return err
	}
	amt, err := strconv.ParseFloat(raw, 64)
	if err != nil || amt <= 0 {
		e := fmt.Errorf("领用数量须为大于 0 的数字")
		w.pantryDialogErr = e.Error()
		return e
	}
	targetUnit := firstNonEmptyStr(w.pantryDraftMeta.QtyUnit, "mL")
	srcUnit := firstNonEmptyStr(w.pantryDispenseUnit, targetUnit)
	delta, cErr := convertQuantityUnit(amt, srcUnit, targetUnit)
	if cErr != nil {
		w.pantryDialogErr = cErr.Error()
		return cErr
	}
	w.pantryDraftMeta.QtyUnit = targetUnit
	prevQty := w.pantryDraftMeta.RemainingQty
	actualDelta := -delta
	note := fmt.Sprintf("实验领用 %s %s", raw, srcUnit)
	if prevQty+actualDelta < 0 {
		actualDelta = -prevQty
		actualDisp := -actualDelta
		if conv, cErr2 := convertQuantityUnit(actualDisp, targetUnit, srcUnit); cErr2 == nil {
			actualDisp = conv
		}
		note = fmt.Sprintf("实验领用 %g %s（请求 %s %s，按实扣清）", actualDisp, srcUnit, raw, srcUnit)
	}
	reagent.ApplyTransaction(&w.pantryDraftMeta.RemainingQty, &w.pantryDraftMeta.StockLedger, reagent.StockTx{
		Kind:  reagent.TxOut,
		Delta: actualDelta,
		Unit:  targetUnit,
		Note:  note,
	})
	w.syncDraftStatusAfterStockChange(true)
	w.pantryDispenseStr = ""
	w.pantryDialogErr = ""
	// Immediately persist ledger updates when inspecting an existing reagent.
	if w.PantryID != "" {
		w.EnsurePantryMetaLoaded()
		cur := w.PantryMeta[w.PantryID]
		cur.RemainingQty = w.pantryDraftMeta.RemainingQty
		cur.QtyUnit = w.pantryDraftMeta.QtyUnit
		cur.StockLedger = append([]reagent.StockTx(nil), w.pantryDraftMeta.StockLedger...)
		w.PantryMeta[w.PantryID] = cur
		_ = w.savePantryMeta()
		w.syncPantryItemStatusAfterStockChange(w.PantryID, cur, true)
		msg := fmt.Sprintf("已登记领用 %s %s（余 %.1f %s）", raw, normalizeDisplayMicroUnits(srcUnit), w.pantryDraftMeta.RemainingQty, normalizeDisplayMicroUnits(targetUnit))
		w.emitToolsToast(kit.ToastSuccess, msg)
	}
	w.Invalidate()
	return nil
}

func (w *Workspace) loadCustomStickerImage(rel string) image.Image {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return nil
	}
	customStickerMu.Lock()
	if w.pantryCustomImages == nil {
		w.pantryCustomImages = map[string]pantryImageCacheEntry{}
	}
	if cached, ok := w.pantryCustomImages[rel]; ok {
		cached.lastUsed = customStickerTick.Add(1)
		w.pantryCustomImages[rel] = cached
		customStickerMu.Unlock()
		return cached.img
	}
	abs := rel
	if w.Callbacks.ResolvePantryFile != nil {
		if resolved := w.Callbacks.ResolvePantryFile(rel); resolved != "" {
			abs = resolved
		}
	}
	inflightKey := fmt.Sprintf("%p|%s", w, rel)
	if kit.SafeCurrentContext() != nil {
		if customStickerInflight[inflightKey] {
			customStickerMu.Unlock()
			return nil
		}
		customStickerInflight[inflightKey] = true
		customStickerMu.Unlock()

		go func() {
			img := decodeAndDownsampleSticker(abs, maxCustomStickerDim)
			customStickerMu.Lock()
			delete(customStickerInflight, inflightKey)
			if w.pantryCustomImages == nil {
				w.pantryCustomImages = map[string]pantryImageCacheEntry{}
			}
			w.pantryCustomImages[rel] = pantryImageCacheEntry{
				img:      img,
				lastUsed: customStickerTick.Add(1),
			}
			evictCustomStickerLRULocked(w.pantryCustomImages)
			customStickerMu.Unlock()
			w.Invalidate()
		}()
		return nil
	}
	customStickerMu.Unlock()

	img := decodeAndDownsampleSticker(abs, maxCustomStickerDim)
	customStickerMu.Lock()
	if w.pantryCustomImages == nil {
		w.pantryCustomImages = map[string]pantryImageCacheEntry{}
	}
	w.pantryCustomImages[rel] = pantryImageCacheEntry{
		img:      img,
		lastUsed: customStickerTick.Add(1),
	}
	evictCustomStickerLRULocked(w.pantryCustomImages)
	customStickerMu.Unlock()
	return img
}

func decodeAndDownsampleSticker(abs string, maxDim int) image.Image {
	f, err := os.Open(abs)
	if err != nil {
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	return downsampleStickerImage(img, maxDim)
}

func pantryZoneCategory(location string) (key, title, subtitle string) {
	loc := strings.ToLower(strings.TrimSpace(location))
	switch {
	case strings.Contains(loc, "-196") || strings.Contains(loc, "液氮") || strings.Contains(loc, "ln2"):
		return "-196", "-196°C 液氮罐与细胞种子库", "细胞种子管 · 液氮提桶与冻存架"
	case strings.Contains(loc, "-80") || strings.Contains(loc, "超低温"):
		return "-80", "-80°C 超低温与细胞冻存架", "抗体原液 · 冻存盒与超低温样品管"
	case strings.Contains(loc, "-20") || strings.Contains(loc, "酶盒") || strings.Contains(loc, "冻存"):
		return "-20", "-20°C 酶与核酸冻存架", "分子生物学酶 · 预混液与引物母液"
	case strings.Contains(loc, "4°c") || strings.Contains(loc, "4℃") || strings.Contains(loc, "冷藏"):
		return "4C", "4°C 冷藏培养基与缓冲液架", "日常培养基 · 无菌缓冲液与前处理试剂"
	default:
		return "ambient", "常温与避光干燥试剂柜", "标准品 · 固定液与无水缓冲耗材"
	}
}

func (w *Workspace) pantryAsOfTime() time.Time {
	if w != nil {
		raw := strings.TrimSpace(w.Pantry.AsOf)
		if len(raw) >= 10 {
			if t, err := reagent.ParseLocalYMD(raw[:10], time.Local); err == nil {
				return t
			}
		}
	}
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
}

func pantryLifecycleInput(item runs.PantryItem, meta PantryItemMeta) reagent.LifecycleInput {
	var daysRem *int
	if item.DaysRemaining != nil {
		d := int(*item.DaysRemaining)
		daysRem = &d
	}
	return reagent.LifecycleInput{
		ID:                  item.ID,
		Name:                item.Name,
		Location:            item.Location,
		PurchasedOn:         item.PurchasedOn,
		OpenedOn:            item.OpenedOn,
		ExpiresOn:           firstNonEmptyStr(meta.ExpiresOn, item.ExpiresOn),
		RestockBy:           meta.RestockBy,
		Status:              item.Status,
		ShelfLifeDays:       item.ShelfLifeDays,
		OpenedShelfLifeDays: item.OpenedShelfLifeDays,
		Exhausted:           item.Exhausted,
		HasQtyTracking:      pantryHasQtyTracking(meta),
		RemainingQty:        meta.RemainingQty,
		LowStockThreshold:   meta.LowStockThreshold,
		QtyUnit:             meta.QtyUnit,
		DaysRemaining:       daysRem,
	}
}

func pantryEffectiveLifecycle(item runs.PantryItem, meta PantryItemMeta, asOf time.Time) reagent.LifecycleStatus {
	return reagent.EvaluateLifecycle(pantryLifecycleInput(item, meta), asOf)
}

type pantryHealth struct {
	Depleted   bool
	Expired    bool
	NearExpiry bool
	LowStock   bool
	DaysRem    *int
	Canonical  string // "exhausted", "expired", "near_expiry", "low", "in_stock"
}

func pantryHasQtyTracking(meta PantryItemMeta) bool {
	return strings.TrimSpace(meta.QtyUnit) != "" || meta.LowStockThreshold > 0 || len(meta.StockLedger) > 0 || meta.RemainingQty > 0
}

func pantryIsDepleted(item runs.PantryItem, meta PantryItemMeta) bool {
	if item.Exhausted || strings.EqualFold(strings.TrimSpace(item.Status), "exhausted") {
		return true
	}
	return pantryHasQtyTracking(meta) && meta.RemainingQty <= 0
}

func evaluatePantryHealth(item runs.PantryItem, meta PantryItemMeta, asOf time.Time) pantryHealth {
	if asOf.IsZero() {
		now := time.Now()
		asOf = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	}
	f := reagent.EvaluateHealth(pantryLifecycleInput(item, meta), asOf)
	return pantryHealth{
		Depleted:   f.Depleted,
		Expired:    f.Expired,
		NearExpiry: f.ExpiringSoon,
		LowStock:   f.LowStock,
		DaysRem:    f.DaysRemaining,
		Canonical:  f.PrimaryStatus,
	}
}

// EvaluatePantryHealthFlags exposes the single authoritative reagent.HealthFlags
// evaluation for host projections (Home, Right Drawer, Calendar, Nous).
func EvaluatePantryHealthFlags(item runs.PantryItem, meta PantryItemMeta, asOf time.Time) reagent.HealthFlags {
	if asOf.IsZero() {
		now := time.Now()
		asOf = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	}
	return reagent.EvaluateHealth(pantryLifecycleInput(item, meta), asOf)
}

// ClassifyPantryItemStatusAt returns the canonical health status
// ("exhausted", "expired", "near_expiry", "low", or "in_stock") evaluated at asOf.
func ClassifyPantryItemStatusAt(item runs.PantryItem, meta PantryItemMeta, asOf time.Time) string {
	return evaluatePantryHealth(item, meta, asOf).Canonical
}

// ClassifyPantryItemStatus returns the canonical health status
// ("exhausted", "expired", "near_expiry", "low", or "in_stock") evaluated as of today.
func ClassifyPantryItemStatus(item runs.PantryItem, meta PantryItemMeta) string {
	now := time.Now()
	asOf := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	return ClassifyPantryItemStatusAt(item, meta, asOf)
}

// EffectivePantryItemStatus returns the single authoritative canonical status
// ("exhausted", "expired", "near_expiry", "low", or "in_stock") for item+meta
// using the workspace's active evaluation date.
func (w *Workspace) EffectivePantryItemStatus(item runs.PantryItem, meta PantryItemMeta) string {
	return ClassifyPantryItemStatusAt(item, meta, w.pantryAsOfTime())
}

func (w *Workspace) syncDraftStatusAfterStockChange(deducted bool) {
	if w == nil {
		return
	}
	today := w.pantryAsOfTime().Format("2006-01-02")
	if pantryHasQtyTracking(w.pantryDraftMeta) && w.pantryDraftMeta.RemainingQty <= 0 {
		w.pantryStatusIdx = 2
		w.PantryExhausted = true
		if deducted && strings.TrimSpace(w.PantryOpenedOn) == "" {
			w.PantryOpenedOn = today
		}
		return
	}
	if w.pantryDraftMeta.RemainingQty > 0 {
		if w.pantryStatusIdx == 2 || w.PantryExhausted {
			w.pantryStatusIdx = 1
			w.PantryExhausted = false
			if strings.TrimSpace(w.PantryOpenedOn) == "" {
				w.PantryOpenedOn = today
			}
		} else if deducted && w.pantryStatusIdx == 0 {
			w.pantryStatusIdx = 1
			w.PantryExhausted = false
			if strings.TrimSpace(w.PantryOpenedOn) == "" {
				w.PantryOpenedOn = today
			}
		}
	}
}

func (w *Workspace) applyDraftStockTx(kind reagent.TxKind, delta float64, note string) {
	if w == nil {
		return
	}
	unit := firstNonEmptyStr(w.pantryDraftMeta.QtyUnit, "mL")
	w.pantryDraftMeta.QtyUnit = unit
	actualDelta := delta
	actualNote := note
	if kind == reagent.TxOut {
		if actualDelta > 0 {
			actualDelta = -actualDelta
		}
		prev := w.pantryDraftMeta.RemainingQty
		if prev+actualDelta < 0 {
			actualDelta = -prev
			actualNote = fmt.Sprintf("%s %g %s（请求 %g %s，按实扣清）", note, -actualDelta, unit, -delta, unit)
		}
	}
	reagent.ApplyTransaction(&w.pantryDraftMeta.RemainingQty, &w.pantryDraftMeta.StockLedger, reagent.StockTx{
		Kind:  kind,
		Delta: actualDelta,
		Unit:  unit,
		Note:  actualNote,
	})
	w.syncDraftStatusAfterStockChange(kind == reagent.TxOut)
}

func (w *Workspace) draftPantryBadgeItemAndMeta(curItem runs.PantryItem) (runs.PantryItem, PantryItemMeta) {
	draft := curItem
	draft.OpenedOn = strings.TrimSpace(w.PantryOpenedOn)
	draft.PurchasedOn = strings.TrimSpace(w.PantryPurchasedOn)
	draft.ExpiresOn = firstNonEmptyStr(strings.TrimSpace(w.pantryExpiresOn), curItem.ExpiresOn)
	switch w.pantryStatusIdx {
	case 2:
		draft.Exhausted = true
		draft.Status = "exhausted"
	case 1:
		draft.Exhausted = false
		draft.Status = "opened"
	default:
		draft.Exhausted = false
		draft.Status = "unopened"
	}
	draftMeta := w.pantryDraftMeta
	draftMeta.ExpiresOn = strings.TrimSpace(w.pantryExpiresOn)
	// Preserve untracked zero-qty legacy items during render when dialog defaulted QtyUnit="mL".
	if w.PantryID != "" && !draft.Exhausted && draftMeta.RemainingQty <= 0 && draftMeta.LowStockThreshold <= 0 && len(draftMeta.StockLedger) == 0 && strings.TrimSpace(draftMeta.QtyUnit) == "mL" {
		if !pantryHasQtyTracking(w.MetaForPantryItem(curItem)) {
			draftMeta.QtyUnit = ""
		}
	}
	return draft, draftMeta
}

func (w *Workspace) syncPantryItemStatusAfterStockChange(itemID string, meta PantryItemMeta, deducted bool) {
	if w == nil || strings.TrimSpace(itemID) == "" {
		return
	}
	idx := -1
	for i := range w.Pantry.Items {
		if w.Pantry.Items[i].ID == itemID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	it := w.Pantry.Items[idx]
	today := w.pantryAsOfTime().Format("2006-01-02")
	desiredExhausted := it.Exhausted
	desiredOpenedOn := strings.TrimSpace(it.OpenedOn)
	desiredStatus := strings.TrimSpace(it.Status)

	if pantryHasQtyTracking(meta) && meta.RemainingQty <= 0 {
		desiredExhausted = true
		desiredStatus = "exhausted"
		if deducted && desiredOpenedOn == "" {
			desiredOpenedOn = today
		}
	} else if meta.RemainingQty > 0 {
		if desiredExhausted || strings.EqualFold(desiredStatus, "exhausted") {
			desiredExhausted = false
			desiredStatus = "opened"
			if desiredOpenedOn == "" {
				desiredOpenedOn = today
			}
		} else if deducted && (desiredStatus == "" || strings.EqualFold(desiredStatus, "unopened") || desiredOpenedOn == "") {
			desiredExhausted = false
			desiredStatus = "opened"
			if desiredOpenedOn == "" {
				desiredOpenedOn = today
			}
		}
	}

	changed := desiredExhausted != it.Exhausted || desiredOpenedOn != strings.TrimSpace(it.OpenedOn) || desiredStatus != strings.TrimSpace(it.Status)
	if changed {
		if w.Callbacks.UpsertPantry != nil {
			rev := it.Revision
			updated, err := w.Callbacks.UpsertPantry(runs.PantryUpsert{
				ID:                  it.ID,
				Name:                it.Name,
				Location:            it.Location,
				PurchasedOn:         it.PurchasedOn,
				OpenedOn:            desiredOpenedOn,
				ShelfLifeDays:       it.ShelfLifeDays,
				OpenedShelfLifeDays: it.OpenedShelfLifeDays,
				Exhausted:           desiredExhausted,
				ExpectedRevision:    &rev,
			})
			if err == nil && updated.ID != "" {
				if desiredExhausted && !updated.Exhausted {
					updated.Exhausted = true
				}
				if desiredExhausted && strings.TrimSpace(updated.Status) == "" {
					updated.Status = "exhausted"
				} else if !desiredExhausted && strings.TrimSpace(updated.Status) == "" && desiredStatus != "" {
					updated.Status = desiredStatus
				}
				w.Pantry.Items[idx] = updated
			} else {
				w.Pantry.Items[idx].Exhausted = desiredExhausted
				w.Pantry.Items[idx].OpenedOn = desiredOpenedOn
				w.Pantry.Items[idx].Status = desiredStatus
			}
		} else {
			w.Pantry.Items[idx].Exhausted = desiredExhausted
			w.Pantry.Items[idx].OpenedOn = desiredOpenedOn
			w.Pantry.Items[idx].Status = desiredStatus
		}
	}

	if w.PantryDialogOpen && w.PantryID == itemID {
		w.PantryExhausted = desiredExhausted
		if desiredOpenedOn != "" {
			w.PantryOpenedOn = desiredOpenedOn
		}
		if desiredExhausted {
			w.pantryStatusIdx = 2
		} else if desiredOpenedOn != "" || strings.EqualFold(desiredStatus, "opened") {
			w.pantryStatusIdx = 1
		}
	}
}

func pantryMatchesStatusFilter(item runs.PantryItem, meta PantryItemMeta, statusFilter string, asOf time.Time) bool {
	h := evaluatePantryHealth(item, meta, asOf)
	switch strings.TrimSpace(statusFilter) {
	case "", "all":
		return true
	case "low_stock":
		return h.LowStock
	case "depleted":
		return h.Depleted
	case "near_expiry":
		return h.NearExpiry || h.Expired
	default:
		return true
	}
}

// formatPantryExpiryDisplay returns a compact single-line EXP / opened shelf-life label and tone.
func formatPantryExpiryDisplay(item runs.PantryItem, meta PantryItemMeta, asOf time.Time) (text string, tone string) {
	lc := pantryEffectiveLifecycle(item, meta, asOf)
	daysRem := lc.DaysRemaining
	if daysRem == nil && item.DaysRemaining != nil {
		d := int(*item.DaysRemaining)
		daysRem = &d
	}
	if lc.IsExpired || item.Status == "expired" || (daysRem != nil && *daysRem < 0) {
		if daysRem != nil && *daysRem < 0 {
			return fmt.Sprintf("已过期 %dd", -*daysRem), "danger"
		}
		return "已过期", "danger"
	}
	expStr := firstNonEmptyStr(lc.ExpiresOn, item.ExpiresOn)
	openedPart := ""
	if item.OpenedShelfLifeDays != nil && *item.OpenedShelfLifeDays > 0 {
		openedPart = fmt.Sprintf("开封 %dd", *item.OpenedShelfLifeDays)
	}
	isNear := lc.IsNearExpiry || item.Status == "near_expiry" || (daysRem != nil && *daysRem >= 0 && *daysRem <= 30)
	if isNear {
		tone = "warning"
		shortDay := expStr
		if len(expStr) >= 10 {
			shortDay = expStr[5:10]
		}
		var base string
		if daysRem != nil {
			if *daysRem == 0 {
				if shortDay != "" {
					base = shortDay + " · 今日到期"
				} else {
					base = "今日到期"
				}
			} else if *daysRem > 0 {
				if shortDay != "" {
					base = fmt.Sprintf("%s · 剩%dd", shortDay, *daysRem)
				} else {
					base = fmt.Sprintf("剩%dd", *daysRem)
				}
			}
		}
		if base == "" {
			if shortDay != "" {
				base = shortDay + " · 临期"
			} else {
				base = "临期"
			}
		}
		if openedPart != "" {
			return base + " · " + openedPart, tone
		}
		return base, tone
	}
	shortExp := expStr
	if len(expStr) >= 7 {
		shortExp = expStr[:7]
	}
	tone = "normal"
	switch {
	case shortExp != "" && openedPart != "":
		return shortExp + " · " + openedPart, tone
	case shortExp != "":
		return shortExp, tone
	case openedPart != "":
		return openedPart, tone
	default:
		return "—", "normal"
	}
}

func quickDispenseSpec(item runs.PantryItem, meta PantryItemMeta, asOf time.Time) (label string, delta float64, unit string, isDiscard bool) {
	effKey, _ := pantryEffectiveStatusKey(item, meta, asOf)
	if effKey == "expired" {
		return "报废", 0, firstNonEmptyStr(meta.QtyUnit, "mL"), true
	}
	unit = firstNonEmptyStr(meta.QtyUnit, "mL")
	dispUnit := normalizeDisplayMicroUnits(unit)
	norm := strings.ToLower(strings.TrimSpace(unit))
	switch {
	case norm == "管" || norm == "vial" || norm == "tube" || meta.ItemType == "biosample":
		return "-1 管", -1, firstNonEmptyStr(meta.QtyUnit, "管"), false
	case norm == "μl" || norm == "ul" || norm == "µl":
		return "-5 µL", -5, dispUnit, false
	case norm == "μg" || norm == "ug" || norm == "µg":
		return "-1 µg", -1, dispUnit, false
	case norm == "ml" && meta.RemainingQty >= 100:
		return "-10 mL", -10, unit, false
	case norm == "l":
		return "-0.1 L", -0.1, unit, false
	case norm == "mg":
		return "-1 mg", -1, unit, false
	case norm == "g" && meta.RemainingQty >= 100:
		return "-5 g", -5, unit, false
	default:
		return "-1 " + dispUnit, -1, unit, false
	}
}

// QuickDispensePantryItem deducts delta from item's remaining quantity and records an operator-tagged TxOut.
func (w *Workspace) QuickDispensePantryItem(itemID string, delta float64, unit, operator string) error {
	w.EnsurePantryMetaLoaded()
	it, ok := findPantryItemByID(w.Pantry.Items, itemID)
	if !ok {
		return fmt.Errorf("未找到试剂记录")
	}
	meta := w.MetaForPantryItem(it)
	targetUnit := firstNonEmptyStr(meta.QtyUnit, unit, "mL")
	srcUnit := firstNonEmptyStr(unit, targetUnit)
	amt := delta
	if amt > 0 {
		amt = -amt
	}
	conv, err := convertQuantityUnit(-amt, srcUnit, targetUnit)
	if err != nil {
		return fmt.Errorf("[UNIT_MISMATCH] 无法将领用单位 %q 换算为库存单位 %q（%v） | hint: 请使用与当前库存单位 %s 兼容的量纲单位", srcUnit, targetUnit, err, targetUnit)
	}
	amt = -conv
	op := strings.TrimSpace(firstNonEmptyStr(operator, meta.Operator))
	prevQty := meta.RemainingQty
	actualDelta := amt // amt <= 0
	clamped := false
	if prevQty+actualDelta < 0 {
		actualDelta = -prevQty
		clamped = true
	}
	reqDisp := -delta
	if reqDisp < 0 {
		reqDisp = delta
	}
	actualDisp := -actualDelta
	if conv, err := convertQuantityUnit(actualDisp, targetUnit, srcUnit); err == nil {
		actualDisp = conv
	}
	note := fmt.Sprintf("快捷领用 %g %s", reqDisp, srcUnit)
	if clamped {
		note = fmt.Sprintf("快捷领用 %g %s（请求 %g %s，按实扣清）", actualDisp, srcUnit, reqDisp, srcUnit)
	}
	if op != "" {
		note += " · 领用人:" + op
		meta.Operator = op
	}
	meta.QtyUnit = targetUnit
	reagent.ApplyTransaction(&meta.RemainingQty, &meta.StockLedger, reagent.StockTx{
		Kind:  reagent.TxOut,
		Delta: actualDelta,
		Unit:  targetUnit,
		Note:  note,
	})
	w.PantryMeta[itemID] = meta
	if err := w.savePantryMeta(); err != nil {
		w.emitToolsErrorToast(err.Error())
		return err
	}
	w.syncPantryItemStatusAfterStockChange(itemID, meta, true)
	msg := fmt.Sprintf("已登记「%s」%s（余 %g %s）", it.Name, normalizeDisplayMicroUnits(note), meta.RemainingQty, normalizeDisplayMicroUnits(targetUnit))
	w.emitToolsToast(kit.ToastSuccess, msg)
	return nil
}

// SetPantrySearch updates the Pantry search filter query programmatically (e.g. from reagent:// deep links).
func (w *Workspace) SetPantrySearch(query string) {
	if w == nil {
		return
	}
	w.pantrySearch = strings.TrimSpace(query)
	if w.signals != nil {
		w.signals.String("pantry-search", &w.pantrySearch).Set(w.pantrySearch)
	}
}

// DiscardPantryItem logs a TxDiscard transaction and marks the reagent exhausted when UpsertPantry is wired.
func (w *Workspace) DiscardPantryItem(itemID, operator string) error {
	w.EnsurePantryMetaLoaded()
	it, ok := findPantryItemByID(w.Pantry.Items, itemID)
	if !ok {
		return fmt.Errorf("未找到试剂记录")
	}
	meta := w.MetaForPantryItem(it)
	prevQty := meta.RemainingQty
	op := strings.TrimSpace(firstNonEmptyStr(operator, meta.Operator))
	note := "过期报废清理"
	if op != "" {
		note += " · 操作人:" + op
	}
	reagent.ApplyTransaction(&meta.RemainingQty, &meta.StockLedger, reagent.StockTx{
		Kind:  reagent.TxDiscard,
		Delta: -prevQty,
		Unit:  firstNonEmptyStr(meta.QtyUnit, "mL"),
		Note:  note,
	})
	w.PantryMeta[itemID] = meta
	if err := w.savePantryMeta(); err != nil {
		return err
	}
	if w.Callbacks.UpsertPantry != nil {
		rev := it.Revision
		updated, err := w.Callbacks.UpsertPantry(runs.PantryUpsert{
			ID:                  it.ID,
			Name:                it.Name,
			Location:            it.Location,
			PurchasedOn:         it.PurchasedOn,
			OpenedOn:            it.OpenedOn,
			ShelfLifeDays:       it.ShelfLifeDays,
			OpenedShelfLifeDays: it.OpenedShelfLifeDays,
			Exhausted:           true,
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
	} else {
		for i := range w.Pantry.Items {
			if w.Pantry.Items[i].ID == it.ID {
				w.Pantry.Items[i].Exhausted = true
				w.Pantry.Items[i].Status = "exhausted"
				break
			}
		}
	}
	msg := fmt.Sprintf("已登记报废「%s」", it.Name)
	w.emitToolsToast(kit.ToastWarning, msg)
	return nil
}

// TogglePantrySelection toggles one reagent row in the contextual multi-select set.
func (w *Workspace) TogglePantrySelection(id string) {
	if w == nil || strings.TrimSpace(id) == "" {
		return
	}
	if w.pantrySelectedIDs == nil {
		w.pantrySelectedIDs = map[string]bool{}
	}
	if w.pantrySelectedIDs[id] {
		delete(w.pantrySelectedIDs, id)
	} else {
		w.pantrySelectedIDs[id] = true
	}
	if len(w.pantrySelectedIDs) == 0 {
		w.pantryBatchMoveOpen = false
	}
	w.notifySelectionChanged()
}

// SelectPantryIDs replaces the current multi-select set with the given IDs.
func (w *Workspace) SelectPantryIDs(ids []string) {
	if w == nil {
		return
	}
	w.pantrySelectedIDs = map[string]bool{}
	for _, id := range ids {
		if strings.TrimSpace(id) != "" {
			w.pantrySelectedIDs[id] = true
		}
	}
	if len(w.pantrySelectedIDs) == 0 {
		w.pantryBatchMoveOpen = false
	}
	w.notifySelectionChanged()
}

// ClearPantrySelection clears all selected pantry rows and collapses the batch bar.
func (w *Workspace) ClearPantrySelection() {
	if w == nil {
		return
	}
	w.pantrySelectedIDs = nil
	w.pantryBatchMoveOpen = false
	w.pantryBatchLocation = ""
	w.notifySelectionChanged()
}

// SelectedPantryCount returns the number of currently checked pantry items.
func (w *Workspace) SelectedPantryCount() int {
	if w == nil || len(w.pantrySelectedIDs) == 0 {
		return 0
	}
	n := 0
	for id, sel := range w.pantrySelectedIDs {
		if sel {
			if _, ok := findPantryItemByID(w.Pantry.Items, id); ok {
				n++
			}
		}
	}
	return n
}

// SelectedPantryIDs returns sorted IDs of currently checked pantry items.
func (w *Workspace) SelectedPantryIDs() []string {
	if w == nil || len(w.pantrySelectedIDs) == 0 {
		return nil
	}
	ids := make([]string, 0, len(w.pantrySelectedIDs))
	for id, sel := range w.pantrySelectedIDs {
		if sel {
			if _, ok := findPantryItemByID(w.Pantry.Items, id); ok {
				ids = append(ids, id)
			}
		}
	}
	sort.Strings(ids)
	return ids
}

// BatchRelocateSelectedPantry updates temperature zone and/or location for all selected rows.
// Items currently inside a box of a different zone are cleanly detached so zone filters stay truthful.
func (w *Workspace) BatchRelocateSelectedPantry(zoneKey, customLocation string) (int, error) {
	ids := w.SelectedPantryIDs()
	if len(ids) == 0 {
		return 0, fmt.Errorf("请先勾选需要迁移的试剂或细胞株")
	}
	targetLoc := strings.TrimSpace(customLocation)
	if targetLoc == "" {
		targetLoc = zonePresetLocation(zoneKey)
	}
	if targetLoc == "" {
		return 0, fmt.Errorf("请选择目标温区或填写位置")
	}
	targetZone, _, _ := pantryZoneCategory(targetLoc)
	if zoneKey != "" {
		targetZone = zoneKey
	}
	w.EnsurePantryMetaLoaded()
	w.EnsurePantryBoxesLoaded()
	metaChanged := false
	moved := 0
	for _, id := range ids {
		it, ok := findPantryItemByID(w.Pantry.Items, id)
		if !ok {
			continue
		}
		meta := w.MetaForPantryItem(it)
		if meta.BoxID != "" {
			if bx, hasBox := w.FindPantryBox(meta.BoxID); !hasBox || bx.ZoneKey != targetZone {
				meta.BoxID = ""
				meta.BoxSlot = ""
				meta.BoxSlots = nil
				w.PantryMeta[id] = meta
				metaChanged = true
			}
		}
		w.syncPantryLocationRecord(it, targetLoc)
		moved++
	}
	if metaChanged {
		if err := w.savePantryMeta(); err != nil {
			return moved, err
		}
	}
	w.pantryBatchMoveOpen = false
	w.pantryBatchLocation = ""
	msg := fmt.Sprintf("已批量迁移 %d 项至 %s", moved, targetLoc)
	w.emitToolsToast(kit.ToastSuccess, msg)
	return moved, nil
}

// BatchMarkDepletedSelectedPantry marks all selected pantry items exhausted/depleted and logs TxDiscard.
func (w *Workspace) BatchMarkDepletedSelectedPantry() (int, error) {
	ids := w.SelectedPantryIDs()
	if len(ids) == 0 {
		return 0, fmt.Errorf("请先勾选需要标为耗尽的试剂或细胞株")
	}
	w.EnsurePantryMetaLoaded()
	count := 0
	for _, id := range ids {
		it, ok := findPantryItemByID(w.Pantry.Items, id)
		if !ok {
			continue
		}
		meta := w.MetaForPantryItem(it)
		prevQty := meta.RemainingQty
		unit := firstNonEmptyStr(meta.QtyUnit, "mL")
		note := "批量标耗尽"
		if meta.Operator != "" {
			note += " · 操作人:" + meta.Operator
		}
		reagent.ApplyTransaction(&meta.RemainingQty, &meta.StockLedger, reagent.StockTx{
			Kind:  reagent.TxDiscard,
			Delta: -prevQty,
			Unit:  unit,
			Note:  note,
		})
		w.PantryMeta[id] = meta
		if w.Callbacks.UpsertPantry != nil {
			rev := it.Revision
			updated, err := w.Callbacks.UpsertPantry(runs.PantryUpsert{
				ID:                  it.ID,
				Name:                it.Name,
				Location:            it.Location,
				PurchasedOn:         it.PurchasedOn,
				OpenedOn:            it.OpenedOn,
				ShelfLifeDays:       it.ShelfLifeDays,
				OpenedShelfLifeDays: it.OpenedShelfLifeDays,
				Exhausted:           true,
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
		} else {
			for i := range w.Pantry.Items {
				if w.Pantry.Items[i].ID == it.ID {
					w.Pantry.Items[i].Exhausted = true
					w.Pantry.Items[i].Status = "exhausted"
					break
				}
			}
		}
		count++
	}
	if err := w.savePantryMeta(); err != nil {
		return count, err
	}
	w.pantryBatchMoveOpen = false
	msg := fmt.Sprintf("已批量标耗尽 %d 项", count)
	w.emitToolsToast(kit.ToastWarning, msg)
	return count, nil
}

func foldPantrySearchText(s string) string {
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
	var b strings.Builder
	b.Grow(len(s))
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
			r = []rune(strings.ToLower(string(r)))[0]
		}
		b.WriteRune(r)
	}
	return b.String()
}

func pantryMatchesAllTerms(hay, query string) bool {
	pq := search.ParseSearchQuery(query)
	if len(pq.Terms) == 0 {
		return true
	}
	if _, ok := search.FuzzyMatchPrepared(search.GetPreparedFuzzyText(hay), pq); ok {
		return true
	}
	for _, t := range pq.Terms {
		if t.Negated || t.Kind != search.SearchTermFuzzy {
			return false
		}
	}
	foldHay := foldPantrySearchText(hay)
	for _, term := range strings.Fields(strings.TrimSpace(query)) {
		ft := foldPantrySearchText(term)
		if ft == "" || !strings.Contains(foldHay, ft) {
			return false
		}
	}
	return true
}

func pantryMatchesFilter(item runs.PantryItem, meta PantryItemMeta, query, zoneFilter string, asOf time.Time) bool {
	effKey, effLabel := pantryEffectiveStatusKey(item, meta, asOf)
	if zoneFilter != "" && zoneFilter != "all" {
		if zoneFilter == "near_expiry" {
			if effKey != "near_expiry" && effKey != "expired" {
				return false
			}
		} else {
			zk, _, _ := pantryZoneCategory(item.Location)
			if zk != zoneFilter {
				return false
			}
		}
	}
	if strings.TrimSpace(query) == "" {
		return true
	}
	hay := strings.Join([]string{
		item.Name,
		item.Location,
		effLabel,
		pantryItemStatus(item),
		meta.Vendor,
		meta.CatalogNo,
		meta.LotNo,
		meta.VolumeNote,
		meta.Notes,
	}, " ")
	return pantryMatchesAllTerms(hay, query)
}

func formatPantryVendorCatalogMeta(vendor, catalogNo string) string {
	v := strings.TrimSpace(vendor)
	c := strings.TrimSpace(catalogNo)
	switch {
	case v != "" && c != "":
		lowC := strings.ToLower(c)
		lowV := strings.ToLower(v)
		if lowC == lowV || strings.HasPrefix(lowC, lowV+" ") || strings.HasPrefix(lowC, lowV+" ·") {
			return c
		}
		return v + " · " + c
	case v != "":
		return v
	default:
		return c
	}
}

func toLabStickerStatus(item runs.PantryItem, meta PantryItemMeta, asOf time.Time) (labsticker.ItemStatus, string) {
	effKey, effLabel := pantryEffectiveStatusKey(item, meta, asOf)
	switch effKey {
	case "near_expiry", "low":
		return labsticker.StatusNearExpiry, effLabel
	case "expired":
		return labsticker.StatusExpired, effLabel
	case "exhausted":
		return labsticker.StatusExhausted, effLabel
	case "opened":
		return labsticker.StatusOpened, effLabel
	default:
		return labsticker.StatusOK, ""
	}
}

func (w *Workspace) buildShelfTiers(items []runs.PantryItem) ([]labsticker.ShelfTier, map[string]string) {
	w.EnsurePantryBoxesLoaded()
	asOf := w.pantryAsOfTime()
	boxMatchSlot := map[string]string{}
	zoneOrder := []string{"-196", "-80", "-20", "4C", "ambient"}
	zoneMeta := map[string]struct{ title, subtitle string }{
		"-196":    {"-196°C 液氮罐与细胞种子库", "长期液氮保藏 · 细胞种子管与提桶架位（与 -80°C 隔离）"},
		"-80":     {"-80°C 超低温与细胞冻存架", "长期保藏 · 抗体冻存盒与超低温样品管"},
		"-20":     {"-20°C 酶与核酸冻存架", "常用分子酶 · EP 离心管盒与 PCR 孔盒"},
		"4C":      {"4°C 冷藏培养基与常用缓冲液架", "高频取用 · 培养基瓶与 15/50 mL 离心管架"},
		"ambient": {"常温与避光干燥试剂柜", "冻干标准品 · 固定液与避光试剂"},
	}
	buckets := map[string][]labsticker.ShelfItem{}
	zoneBoxCount := map[string]int{}
	zoneBoxedItems := map[string]int{}
	zoneLooseCount := map[string]int{}

	// 1. Place storage boxes & racks first in their temperature zones.
	boxByID := map[string]PantryBox{}
	q := strings.TrimSpace(w.pantrySearch)
	for _, box := range w.PantryBoxes {
		boxByID[box.ID] = box
		occSlots, uniqueItems, alertCnt, matchSlots := w.BoxStats(box, w.pantrySearch)
		spec := LookupPantryBoxSpec(box.Kind)
		if w.pantryZoneFilter != "" && w.pantryZoneFilter != "all" {
			if w.pantryZoneFilter == "near_expiry" {
				if alertCnt == 0 {
					continue
				}
			} else if box.ZoneKey != w.pantryZoneFilter {
				continue
			}
		}
		if w.pantryStatusFilter != "" && w.pantryStatusFilter != "all" {
			hasStatusMatch := false
			for _, it := range w.Pantry.Items {
				meta := w.MetaForPantryItem(it)
				if meta.BoxID == box.ID && pantryMatchesStatusFilter(it, meta, w.pantryStatusFilter, asOf) {
					hasStatusMatch = true
					break
				}
			}
			if !hasStatusMatch {
				continue
			}
		}
		boxHay := strings.Join([]string{box.Name, spec.Title, spec.ShortTitle, box.Canister, box.Rack, box.ShelfPos, box.Notes}, " ")
		boxSelfMatches := q != "" && pantryMatchesAllTerms(boxHay, q)
		tubeMatched := len(matchSlots) > 0
		if q != "" && !boxSelfMatches && !tubeMatched {
			continue
		}
		if len(matchSlots) > 0 {
			boxMatchSlot[box.ID] = matchSlots[0]
		}
		totalCap := max(1, box.Rows*box.Cols)
		occText := fmt.Sprintf("%d/%d 孔", occSlots, totalCap)
		badgeText := occText
		st := labsticker.StatusOK
		if alertCnt > 0 {
			st = labsticker.StatusNearExpiry
			badgeText = fmt.Sprintf("含 %d 临期", alertCnt)
		}
		metaLine := fmt.Sprintf("%s · %d 管", spec.ShortTitle, uniqueItems)
		if box.ZoneKey == "-196" && (box.Canister != "" || box.Rack != "") {
			metaLine = FormatLN2Coord(box.Canister, box.Rack, "", occText)
		} else if box.ShelfPos != "" {
			metaLine = box.ShelfPos + " · " + occText
		}
		tip := fmt.Sprintf("%s (%s %d×%d · 已放 %d 管/%s)", box.Name, spec.Title, box.Rows, box.Cols, uniqueItems, occText)
		if tubeMatched {
			tip += " · 搜索命中孔位 " + strings.Join(matchSlots, ", ")
		} else {
			tip += " · 点击打开盒内孔位图"
		}
		zoneBoxCount[box.ZoneKey]++
		zoneBoxedItems[box.ZoneKey] += uniqueItems
		buckets[box.ZoneKey] = append(buckets[box.ZoneKey], labsticker.ShelfItem{
			ID:             "box:" + box.ID,
			Name:           box.Name,
			Location:       firstNonEmptyStr(box.ShelfPos, box.Canister),
			Vessel:         spec.StickerID,
			Status:         st,
			MetaLine:       metaLine,
			BadgeText:      badgeText,
			TooltipText:    tip,
			IsBox:          true,
			OccupancyText:  occText,
			MatchHighlight: tubeMatched,
		})
	}

	// 2. Place standalone (unboxed) bottles & reagents alongside the boxes on their shelves.
	for _, item := range items {
		meta := w.MetaForPantryItem(item)
		if meta.BoxID != "" {
			if _, boxed := boxByID[meta.BoxID]; boxed {
				continue
			}
		}
		if !pantryMatchesFilter(item, meta, w.pantrySearch, w.pantryZoneFilter, asOf) {
			continue
		}
		if !pantryMatchesStatusFilter(item, meta, w.pantryStatusFilter, asOf) {
			continue
		}
		zk, _, _ := pantryZoneCategory(item.Location)
		st, badge := toLabStickerStatus(item, meta, asOf)
		metaLine := normalizeDisplayMicroUnits(strings.TrimSpace(meta.VolumeNote))
		if metaLine == "" {
			if item.Location != "" {
				metaLine = item.Location
			} else if spec, ok := labsticker.Lookup(meta.VesselID); ok {
				metaLine = spec.VolumeLabel
			}
		}
		if item.ExpiresOn != "" && (st == labsticker.StatusNearExpiry || st == labsticker.StatusExpired) && metaLine == "" {
			metaLine = "效期 " + item.ExpiresOn
		}
		tooltip := item.Name
		if item.Location != "" {
			tooltip += " · " + item.Location
		}
		if vc := formatPantryVendorCatalogMeta(meta.Vendor, meta.CatalogNo); vc != "" {
			tooltip += " · " + vc
		}
		if len(meta.Manuals) > 0 {
			tooltip += fmt.Sprintf(" · 含 %d 份说明书", len(meta.Manuals))
		}
		if meta.ProductURL != "" {
			tooltip += " · 已绑定产品主页"
		}
		zoneLooseCount[zk]++
		buckets[zk] = append(buckets[zk], labsticker.ShelfItem{
			ID:          item.ID,
			Name:        item.Name,
			Location:    item.Location,
			Vessel:      meta.VesselID,
			CustomImage: w.loadCustomStickerImage(meta.CustomStickerRel),
			Status:      st,
			MetaLine:    metaLine,
			BadgeText:   badge,
			TooltipText: tooltip,
			HasManual:   len(meta.Manuals) > 0,
			HasURL:      strings.TrimSpace(meta.ProductURL) != "",
		})
	}
	var tiers []labsticker.ShelfTier
	for _, zk := range zoneOrder {
		list := buckets[zk]
		if len(list) == 0 {
			continue
		}
		info := zoneMeta[zk]
		sub := info.subtitle
		if bc := zoneBoxCount[zk]; bc > 0 {
			totReagents := zoneBoxedItems[zk] + zoneLooseCount[zk]
			if zoneLooseCount[zk] > 0 {
				sub = fmt.Sprintf("共 %d 项试剂（含 %d 个冻存盒内 %d 项 · 独立 %d 项）", totReagents, bc, zoneBoxedItems[zk], zoneLooseCount[zk])
			} else {
				sub = fmt.Sprintf("共 %d 项试剂（收纳于 %d 个冻存盒内）", totReagents, bc)
			}
		}
		tiers = append(tiers, labsticker.ShelfTier{
			Title:    info.title,
			Subtitle: sub,
			ZoneKey:  zk,
			Items:    list,
		})
	}
	return tiers, boxMatchSlot
}

func findPantryItemByID(items []runs.PantryItem, id string) (runs.PantryItem, bool) {
	for _, it := range items {
		if it.ID == id {
			return it, true
		}
	}
	return runs.PantryItem{}, false
}

// bindPantryTextBox wraps components.TextBox and synchronously mirrors every keystroke
// back into *ptr via OnChange so clicking a sibling button (e.g. zone or preset) before
// blur can never wipe or revert unfocused text.
func bindPantryTextBox(w *Workspace, key string, ptr *string, opts components.TextBoxOptions) *ui.TextInputElement {
	sig := w.pool().String(key, ptr)
	el := components.TextBox(sig, opts)
	el.Key(key)
	guardTextInputIME(el)
	el.OnChange(func() {
		if ui.Untrack(el.Composing) {
			return
		}
		if ptr != nil {
			*ptr = sig.Peek()
		}
	})
	return el
}

func pantryDateSigForKey(w *Workspace, key, trimmed string) *ui.Signal[time.Time] {
	var dtSig *ui.Signal[time.Time]
	if w != nil {
		if w.pantryDateSigs == nil {
			w.pantryDateSigs = map[string]*ui.Signal[time.Time]{}
		}
		dtSig = w.pantryDateSigs[key]
	}
	if dtSig == nil {
		initial := time.Now()
		if parsed, err := time.ParseInLocation("2006-01-02", trimmed, time.Local); err == nil {
			initial = parsed
		}
		dtSig = ui.NewSignal(initial)
		if w != nil {
			w.pantryDateSigs[key] = dtSig
		}
	}
	return dtSig
}

func renderPantryDateInput(w *Workspace, tok theme.Tokens, key, label string, field *string, onChanged func()) {
	trimmed := ""
	if field != nil {
		trimmed = strings.TrimSpace(*field)
	}
	var openMap map[string]bool
	if w != nil {
		if w.pantryDateOpen == nil {
			w.pantryDateOpen = map[string]bool{}
		}
		openMap = w.pantryDateOpen
	}
	isOpen := openMap != nil && openMap[key]
	displayText := "未设置"
	textColor := tok.TextMuted
	if trimmed != "" {
		displayText = trimmed
		textColor = tok.Text
	}
	borderColor := tok.Border
	if isOpen {
		borderColor = tok.Accent
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
		btnLabel := label + " " + displayText
		btn := ui.ButtonBase().Key(key).Label(btnLabel).
			Style(
				s.Grow(1),
				s.MinWidth(0),
				s.MinHeight(float32(tok.InputHeight)),
				s.Padding(0, float32(tok.Spacing8)),
				s.Radius(float32(tok.ControlRadius)),
				s.Background(tok.Surface),
				s.BorderWidth(1),
				s.BorderColor(borderColor),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(float32(tok.Spacing4)),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(tok.ElementHover), s.BorderColor(tok.BorderStrong)),
			).
			OnClick(func() {
				if openMap != nil {
					next := !openMap[key]
					for k := range openMap {
						delete(openMap, k)
					}
					if next {
						openMap[key] = true
						if w != nil {
							w.pantryCalScrollPending = key
						}
						// Seed picker cursor from current saved date (or today) without writing *field yet.
						_ = pantryDateSigForKey(w, key, trimmed)
					} else if w != nil && w.pantryCalScrollPending == key {
						w.pantryCalScrollPending = ""
					}
				}
				if w != nil {
					w.Invalidate()
				}
			})
		btn.Children(func() {
			ui.Text(displayText).Style(s.FontSize(float32(tok.TextData)), s.FontFeatures("tnum"), s.TextColor(textColor), s.SingleLine(true), s.Ellipsis("…"))
			ui.Icon(lucide.Calendar()).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.TextMuted), s.NoShrink(true))
		})
		if trimmed != "" {
			components.IconButton(lucide.X(), "清除"+label, components.ButtonGhost).Key(key + "-clear").Style(s.NoShrink(true)).OnClick(func() {
				if field != nil {
					*field = ""
				}
				if w != nil {
					delete(w.pantryDateOpen, key)
					delete(w.pantryDateSigs, key)
				}
				if onChanged != nil {
					onChanged()
				}
				if w != nil {
					w.Invalidate()
				}
			})
		}
	})
}

// renderPantryInlineCalendarIfOpen renders an in-flow calendar panel inside the dialog's
// scrollable body so choosing a date never escapes the dialog bounds onto the backdrop.
func renderPantryInlineCalendarIfOpen(w *Workspace, tok theme.Tokens, key, label string, field *string, onChanged func()) {
	if w == nil || w.pantryDateOpen == nil || !w.pantryDateOpen[key] {
		return
	}
	trimmed := ""
	if field != nil {
		trimmed = strings.TrimSpace(*field)
	}
	dtSig := pantryDateSigForKey(w, key, trimmed)
	commitDay := func(day time.Time) {
		dtSig.Set(day)
		if field != nil {
			*field = day.Format("2006-01-02")
		}
		delete(w.pantryDateOpen, key)
		if onChanged != nil {
			onChanged()
		}
		w.Invalidate()
	}
	calCard := ui.Column().Key(key+"-inline-cal").Style(
		s.Width(s.Fill),
		s.NoShrink(true),
		s.Padding(float32(tok.Spacing12)),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.RecessedWell),
		s.BorderWidth(1),
		s.BorderColor(tok.Border),
		s.Gap(float32(tok.Spacing8)),
	)
	if w.pantryCalScrollPending == key {
		calCard.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.End})
		w.pantryCalScrollPending = ""
	}
	calCard.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text("选择"+label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
			ui.Spacer()
			components.Button("今天", components.ButtonSecondary).Key(key + "-today").OnClick(func() {
				commitDay(time.Now())
			})
			components.Button("清除", components.ButtonGhost).Key(key + "-cal-clear").OnClick(func() {
				if field != nil {
					*field = ""
				}
				delete(w.pantryDateOpen, key)
				delete(w.pantryDateSigs, key)
				if onChanged != nil {
					onChanged()
				}
				w.Invalidate()
			})
			components.Button("收起", components.ButtonGhost).Key(key + "-cal-close").OnClick(func() {
				delete(w.pantryDateOpen, key)
				w.Invalidate()
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
			cal := ui.Calendar(dtSig).Browse().OnChoose(commitDay)
			cal.Label(label + "日历")
		})
	})
}

func (w *Workspace) hasOpenPantryDateCalendar() bool {
	if w == nil {
		return false
	}
	for _, open := range w.pantryDateOpen {
		if open {
			return true
		}
	}
	return false
}

func (w *Workspace) closeAllPantryDateCalendars() {
	if w == nil {
		return
	}
	for k := range w.pantryDateOpen {
		delete(w.pantryDateOpen, k)
	}
	w.pantryCalScrollPending = ""
}

func isHarvestedTissueTube(id string, meta PantryItemMeta) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(id)), "harv-") ||
		strings.Contains(strings.ToLower(meta.Notes), "@trace")
}

func hasContradictoryPantryDates(purchasedOn, expiresOn string) bool {
	p := strings.TrimSpace(purchasedOn)
	e := strings.TrimSpace(expiresOn)
	if len(p) >= 10 && len(e) >= 10 {
		return p[:10] > e[:10]
	}
	return false
}

func renderPantrySearchField(tok theme.Tokens, key string, searchSig *ui.Signal[string], onChange func()) {
	renderPantrySearchFieldWithPlaceholder(tok, key, "搜试剂、货号、盒子或孔位…", "搜索试剂、货号、盒子或孔位", searchSig, onChange)
}

func renderPantrySearchFieldWithPlaceholder(tok theme.Tokens, key, placeholder, label string, searchSig *ui.Signal[string], onChange func()) {
	sf := ui.SearchField(searchSig).
		Placeholder(placeholder)
	guardTextInputIME(sf)
	el := sf.
		Key(key).
		Label(label).
		Style(
			s.Width(s.Fill),
			s.MinHeight(float32(tok.InputHeight)),
			s.Radius(float32(tok.ControlRadius)),
			s.FontSize(float32(tok.TextData)),
			s.Background(tok.Surface),
			s.BorderColor(tok.Border),
			s.TextColor(tok.Text),
		)
	if onChange != nil {
		el.OnChange(func() {
			if ui.Untrack(sf.Composing) {
				return
			}
			onChange()
		})
	}
}

type pantryViewToggleOpt struct {
	val   int
	label string
	a11y  string
	icon  *ui.SVG
}

func renderPantryDomainUnderlineTabs(w *Workspace, tok theme.Tokens) {
	tabH := float32(tok.Spacing32 + tok.Spacing8)
	ui.Row().Key("pantry-domain-tabs").Style(
		s.Align(s.Center),
		s.Gap(float32(tok.Spacing20)),
		s.NoShrink(true),
	).Children(func() {
		for _, opt := range []struct {
			val   int
			label string
		}{
			{0, "试剂耗材"},
			{1, "动物房"},
		} {
			opt := opt
			active := w.pantryDomainTab == opt.val
			fg := tok.TextMuted
			fw := s.Regular
			if active {
				fg = tok.Text
				fw = s.Semibold
			}
			btn := ui.ButtonBase().Key(fmt.Sprintf("pantry-domain-tab-%d", opt.val)).Label(opt.label).
				Style(
					s.Position(s.Relative),
					s.Height(tabH),
					s.Padding(0),
					s.Background(s.Transparent),
					s.BorderWidth(0),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.NoShrink(true),
					s.Hover(s.TextColor(tok.Text)),
				).
				OnClick(func() {
					if w.pantryDomainTab != opt.val {
						w.pantryDomainTab = opt.val
						w.notifySelectionChanged()
						w.Invalidate()
					}
				})
			btn.Children(func() {
				ui.Text(opt.label).Style(
					s.FontSize(float32(tok.TextSection)),
					s.FontWeight(fw),
					s.TextColor(fg),
					s.SingleLine(true),
				)
				if active {
					ui.Box().Key(fmt.Sprintf("pantry-domain-underline-%d", opt.val)).Style(
						s.Position(s.Absolute),
						s.Left(0),
						s.Right(0),
						s.Bottom(0),
						s.Height(2),
						s.Background(tok.Accent),
					)
				}
			})
		}
	})
}

func renderPantryCompactViewToggle(tok theme.Tokens, keyPrefix string, selected int, opts []pantryViewToggleOpt, onSelect func(int)) {
	ui.Row().Key(keyPrefix).Style(
		s.Align(s.Center),
		s.Background(tok.RecessedWell),
		s.BorderWidth(1),
		s.BorderColor(tok.BorderSubtle),
		s.Radius(float32(tok.ControlRadius)),
		s.NoShrink(true),
	).Children(func() {
		for _, opt := range opts {
			opt := opt
			active := selected == opt.val
			bg := s.Transparent
			fg := tok.TextMuted
			fw := s.Regular
			btnStyle := []s.Attr{
				s.Height(float32(tok.Spacing24)),
				s.Padding(0, float32(tok.Spacing8)),
				s.Radius(tok.InnerControlRadius(1)),
				s.Gap(float32(tok.Spacing4)),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.BorderWidth(0),
				s.Cursor(s.CursorPointer),
				s.NoShrink(true),
			}
			if active {
				bg = tok.Surface
				fg = tok.Text
				fw = s.Medium
				btnStyle = append(btnStyle, s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: tok.ShadowAmbient}))
			} else {
				btnStyle = append(btnStyle, s.Hover(s.Background(tok.GhostHover), s.TextColor(tok.Text)))
			}
			btnStyle = append(btnStyle, s.Background(bg))
			a11y := opt.a11y
			if a11y == "" {
				a11y = opt.label
			}
			btn := ui.ButtonBase().Key(fmt.Sprintf("%s-%d", keyPrefix, opt.val)).Label(a11y).
				Style(btnStyle...).
				OnClick(func() {
					if selected != opt.val && onSelect != nil {
						onSelect(opt.val)
					}
				})
			btn.Children(func() {
				if opt.icon != nil {
					ui.Icon(opt.icon).Style(
						s.Width(float32(tok.IconMd)),
						s.Height(float32(tok.IconMd)),
						s.TextColor(fg),
						s.NoShrink(true),
					)
				}
				ui.Text(opt.label).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(fw),
					s.TextColor(fg),
					s.SingleLine(true),
				)
			})
		}
	})
}

func pantryStockMeterLevels(tok theme.Tokens, remaining, lowThreshold float64) (maxVal float64, levels *ui.MeterLevels) {
	if remaining < 0 {
		remaining = 0
	}
	if lowThreshold > 0 {
		maxVal = max(remaining, lowThreshold*4)
		return maxVal, &ui.MeterLevels{
			Warning:       lowThreshold * 1.5,
			Critical:      lowThreshold,
			NormalColor:   tok.Success,
			WarningColor:  tok.Warning,
			CriticalColor: tok.Danger,
		}
	}
	maxVal = max(remaining, 10)
	return maxVal, &ui.MeterLevels{
		Warning:       maxVal * 0.4,
		Critical:      maxVal * 0.2,
		NormalColor:   tok.Success,
		WarningColor:  tok.Warning,
		CriticalColor: tok.Danger,
	}
}

func pantryStockStatus(remaining, lowThreshold float64, hasLedger, exhausted bool) (statusTxt string, alertLevel int) {
	if exhausted {
		return "已用尽", 3
	}
	if lowThreshold > 0 {
		if remaining <= lowThreshold {
			return "低库存告警", 3
		}
		if remaining <= lowThreshold*1.5 {
			return "偏低", 2
		}
		return "充足", 1
	}
	if remaining > 0 {
		return "充足", 1
	}
	if hasLedger {
		return "已耗尽", 3
	}
	return "未配置库存", 0
}

func renderPantryStockMeter(tok theme.Tokens, remaining, lowThreshold float64, unit string) {
	renderPantryStockMeterState(tok, remaining, lowThreshold, unit, false, false)
}

func renderPantryStockMeterState(tok theme.Tokens, remaining, lowThreshold float64, unit string, hasLedger, exhausted bool) {
	if unit == "" {
		unit = "mL"
	}
	unit = normalizeDisplayMicroUnits(unit)
	val := remaining
	if val < 0 {
		val = 0
	}
	statusTxt, level := pantryStockStatus(val, lowThreshold, hasLedger, exhausted)
	statusCol := tok.TextMuted
	switch level {
	case 1:
		statusCol = tok.Success
	case 2:
		statusCol = tok.Warning
	case 3:
		statusCol = tok.Danger
	}
	maxVal, levels := pantryStockMeterLevels(tok, val, lowThreshold)
	if level == 0 {
		levels = &ui.MeterLevels{
			Warning:       maxVal,
			Critical:      -1,
			NormalColor:   tok.TextMuted,
			WarningColor:  tok.Warning,
			CriticalColor: tok.Danger,
		}
	} else if lowThreshold <= 0 && val > 0 {
		levels = &ui.MeterLevels{
			Warning:       -1,
			Critical:      -1,
			NormalColor:   tok.Success,
			WarningColor:  tok.Warning,
			CriticalColor: tok.Danger,
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			if level == 0 {
				ui.Text("未启用余量追踪").Style(
					s.FontSize(float32(tok.TextMeta)),
					s.TextColor(tok.TextMuted),
				)
			} else {
				ui.Textf("余量 %.1f %s", val, unit).Style(
					s.FontSize(float32(tok.TextMeta)),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(tok.Text),
				)
				if lowThreshold > 0 {
					ui.Textf("警戒线 %.1f %s", lowThreshold, unit).Style(
						s.FontSize(float32(tok.TextMeta)),
						s.FontFeatures("tnum"),
						s.TextColor(tok.TextMuted),
					)
				}
			}
			ui.Spacer()
			ui.Text(statusTxt).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Semibold),
				s.TextColor(statusCol),
			)
		})
		components.Meter(val, 0, maxVal, levels).
			Label(fmt.Sprintf("库存余量 %.1f %s（%s）", val, unit, statusTxt)).
			Style(s.Width(s.Fill))
	})
}

func pantryView(w *Workspace, tok theme.Tokens) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	w.EnsurePantryMetaLoaded()
	w.EnsurePantryBoxesLoaded()

	root := ui.Column().Key("pantry-shelf-root").Style(s.Width(s.Fill), s.Gap(t.Space(2)))
	rootSize := root.Size()
	isNarrow := func() bool {
		if runtime.GOOS == "android" || runtime.GOOS == "ios" {
			return true
		}
		if cw := rootSize.Get().Width; cw > 0 {
			return cw < mobileBreakpointWidth
		}
		vw := c.Size().Get().Width
		return vw > 0 && vw < mobileBreakpointWidth
	}

	root.Children(func() {
		ui.DynamicOn(isNarrow, func(mobileLayout bool) {
			// Level 2 Drill-Down: Spatial Storage Box / Tube Rack Interior View (desktop split layout)
			if !mobileLayout && w.pantryDomainTab == 0 && w.activeBoxID != "" {
				if box, ok := w.FindPantryBox(w.activeBoxID); ok {
					renderPantryBoxInteriorView(w, tok, box)
					return
				}
				w.activeBoxID = ""
			}

			hasInventory := len(w.Pantry.Items) > 0 || len(w.PantryBoxes) > 0

			if mobileLayout {
				ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
						ui.Text("储藏室").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.SingleLine(true))
						ui.Spacer()
						if w.pantryDomainTab == 0 && hasInventory {
							newBoxBtn := components.ButtonWith("+ 收纳盒", components.ButtonOptions{
								Variant: components.ButtonGhost,
							}).Style(
								s.MinHeight(t.Space(11)),
								s.Padding(0, float32(tok.Spacing8)),
							)
							newReagentBtn := components.ButtonWith("+ 新建试剂", components.ButtonOptions{
								Variant: components.ButtonPrimary,
							}).Style(
								s.MinHeight(t.Space(11)),
								s.Padding(0, float32(tok.Spacing12)),
							)
							newBoxBtn.OnClick(func() {
								zone := w.pantryZoneFilter
								if zone == "" || zone == "all" || zone == "near_expiry" {
									zone = "-80"
								}
								w.OpenNewBoxDialog(zone)
								w.Invalidate()
							})
							newReagentBtn.OnClick(func() {
								w.OpenNewPantryDialog(zonePresetLocation(w.pantryZoneFilter))
								w.Invalidate()
							})
						}
					})
					// Mobile >= 44px touch-friendly segmented control for 试剂耗材 / 动物房
					ui.Row().Key("m-pantry-domain-seg").Style(
						s.Width(s.Fill),
						s.MinHeight(t.Space(11)),
						s.Padding(float32(tok.Spacing4)),
						s.Radius(float32(tok.PanelRadius)),
						s.Background(tok.RecessedWell),
						s.Gap(float32(tok.Spacing4)),
					).Children(func() {
						for _, opt := range []struct {
							val   int
							label string
						}{
							{0, "试剂耗材"},
							{1, "动物房"},
						} {
							opt := opt
							active := w.pantryDomainTab == opt.val
							bg, fg, fw := s.Transparent, tok.TextMuted, s.Medium
							if active {
								bg, fg, fw = tok.Surface, tok.Text, s.Semibold
							}
							btn := ui.ButtonBase().Key(fmt.Sprintf("m-pantry-domain-%d", opt.val)).Label(opt.label).
								Style(
									s.Grow(1),
									s.Basis(0),
									s.MinHeight(t.Space(11)),
									s.Radius(tok.InnerPanelRadius(tok.Spacing4)),
									s.Background(bg),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Cursor(s.CursorPointer),
								).
								OnClick(func() {
									if w.pantryDomainTab != opt.val {
										mygo.Haptics.Selection()
										w.pantryDomainTab = opt.val
										w.notifySelectionChanged()
										w.Invalidate()
									}
								})
							btn.Children(func() {
								ui.Text(opt.label).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(fw), s.TextColor(fg), s.SingleLine(true))
							})
						}
					})
				})
			} else {
				// Row 1 (desktop): Editorial underline domain tabs + right-aligned integrated tool cluster
				ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
					ui.Row().Key("pantry-header-row-1").Style(
						s.Width(s.Fill),
						s.MinWidth(0),
						s.MinHeight(float32(tok.Spacing32+tok.Spacing8)),
						s.Wrap(true),
						s.Align(s.Center),
						s.Gap(float32(tok.Spacing8)),
					).Children(func() {
						renderPantryDomainUnderlineTabs(w, tok)
						ui.Spacer()
						if w.pantryDomainTab == 0 && hasInventory {
							searchSig := w.pool().String("pantry-search", &w.pantrySearch)
							ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8)), s.NoShrink(true)).Children(func() {
								ui.Box().Style(
									s.Width(float32(tok.Spacing48)*4.5),
									s.MinWidth(float32(tok.Spacing48)*4.0),
									s.MaxWidth(float32(tok.Spacing48)*5.0),
									s.Shrink(1),
								).Children(func() {
									renderPantrySearchFieldWithPlaceholder(
										tok,
										"pantry-search-desktop",
										"搜名称 / 货号 / 孔位…",
										"搜索名称、货号或孔位",
										searchSig,
										func() {
											w.pantrySearch = searchSig.Peek()
										},
									)
								})
								renderPantryCompactViewToggle(tok, "pantry-view-toggle", w.pantryViewTab, []pantryViewToggleOpt{
									{val: 0, label: "货架", a11y: "贴纸货架", icon: lucide.LayoutGrid()},
									{val: 1, label: "表格", a11y: "台账表格", icon: lucide.Table2()},
								}, func(cur int) {
									w.pantryViewTab = cur
									w.Invalidate()
								})
								components.Button("+ 盒", components.ButtonSecondary).Key("pantry-new-box-btn").Label("+ 盒").Style(s.NoShrink(true)).OnClick(func() {
									zone := w.pantryZoneFilter
									if zone == "" || zone == "all" || zone == "near_expiry" {
										zone = "-80"
									}
									w.OpenNewBoxDialog(zone)
									w.Invalidate()
								})
								components.Button("+ 试剂", components.ButtonPrimary).Key("pantry-new-item-btn").Label("+ 试剂").Style(s.NoShrink(true)).OnClick(func() {
									w.OpenNewPantryDialog(zonePresetLocation(w.pantryZoneFilter))
									w.Invalidate()
								})
							})
						} else if w.pantryDomainTab == 1 {
							w.EnsureVivariumLoaded()
							if len(w.VivariumCages) > 0 {
								totalAnimals := 0
								for _, cg := range w.VivariumCages {
									if cg.Status != "archived" {
										totalAnimals += cg.TotalAnimals()
									}
								}
								ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8)), s.NoShrink(true)).Children(func() {
									ui.Textf("%d 笼 · %d 只/尾", len(w.VivariumCages), totalAnimals).Style(
										s.FontSize(float32(tok.TextMeta)),
										s.TextColor(tok.TextMuted),
										s.FontFeatures("tnum"),
										s.SingleLine(true),
										s.NoShrink(true),
									)
									renderPantryCompactViewToggle(tok, "viv-view-toggle", w.vivariumViewTab, []pantryViewToggleOpt{
										{val: 0, label: "笼架", a11y: "笼架视图", icon: lucide.LayoutGrid()},
										{val: 1, label: "台账", a11y: "动物台账", icon: lucide.Table2()},
									}, func(cur int) {
										w.vivariumViewTab = cur
										w.Invalidate()
									})
									components.Button("连续称重", components.ButtonSecondary).Key("viv-open-weigh").Style(s.NoShrink(true)).OnClick(func() {
										w.OpenVivariumWeighSheet("")
									})
									components.Button("+ 新建笼卡", components.ButtonPrimary).Key("viv-new-cage").Style(s.NoShrink(true)).OnClick(func() {
										w.OpenNewVivariumDialog()
										w.Invalidate()
									})
								})
							}
						}
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				})
			}
			if w.pantryDomainTab == 1 {
				renderVivariumViewBody(w, tok, false)
				return
			}

			if !w.PantryLoaded && !hasInventory {
				ui.Text("正在载入储藏室台账…").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				return
			}

			if !hasInventory {
				ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing32), float32(tok.Spacing16)), s.Align(s.Center), s.Gap(float32(tok.Spacing12))).Children(func() {
					kit.IconBox(tok, lucide.FlaskConical(), tok.TextMuted)
					ui.Text("暂无试剂与收纳盒").Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						components.Button("+ 新建收纳盒", components.ButtonSecondary).OnClick(func() {
							w.OpenNewBoxDialog("-80")
							w.Invalidate()
						})
						components.Button("+ 新建试剂", components.ButtonPrimary).OnClick(func() {
							w.OpenNewPantryDialog("4°C 冷藏架")
							w.Invalidate()
						})
					})
				})
				return
			}

			// Count zone stats & independent geometric status alerts
			asOf := w.pantryAsOfTime()
			total := len(w.Pantry.Items)
			lowStockCount := 0
			depletedCount := 0
			nearCount := 0
			zoneCounts := map[string]int{}
			zoneBoxCounts := map[string]int{}
			boxByID := map[string]PantryBox{}
			for _, b := range w.PantryBoxes {
				boxByID[b.ID] = b
				if b.ZoneKey != "" {
					zoneBoxCounts[b.ZoneKey]++
				}
			}
			for _, it := range w.Pantry.Items {
				meta := w.MetaForPantryItem(it)
				if pantryMatchesStatusFilter(it, meta, "low_stock", asOf) {
					lowStockCount++
				}
				if pantryMatchesStatusFilter(it, meta, "depleted", asOf) {
					depletedCount++
				}
				if pantryMatchesStatusFilter(it, meta, "near_expiry", asOf) {
					nearCount++
				}
				zk, _, _ := pantryZoneCategory(it.Location)
				if b, ok := boxByID[meta.BoxID]; ok && b.ZoneKey != "" {
					zk = b.ZoneKey
				}
				zoneCounts[zk]++
			}

			filters := []struct {
				key   string
				label string
				count int
			}{
				{"all", fmt.Sprintf("全部 (%d)", total), total},
				{"-196", fmt.Sprintf("-196°C 液氮 (%d)", zoneCounts["-196"]), zoneCounts["-196"]},
				{"-80", fmt.Sprintf("-80°C (%d)", zoneCounts["-80"]), zoneCounts["-80"]},
				{"-20", fmt.Sprintf("-20°C (%d)", zoneCounts["-20"]), zoneCounts["-20"]},
				{"4C", fmt.Sprintf("4°C (%d)", zoneCounts["4C"]), zoneCounts["4C"]},
				{"ambient", fmt.Sprintf("常温避光 (%d)", zoneCounts["ambient"]), zoneCounts["ambient"]},
			}

			statusPills := []struct {
				key   string
				label string
				tone  string
				count int
			}{
				{"low_stock", fmt.Sprintf("低库存 · %d", lowStockCount), "warning", lowStockCount},
				{"depleted", fmt.Sprintf("已耗尽 · %d", depletedCount), "neutral", depletedCount},
				{"near_expiry", fmt.Sprintf("临期/过期 · %d", nearCount), "danger", nearCount},
			}

			renderStatusPillRow := func(showHint, includeNearExpiry bool) {
				ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
					for _, sp := range statusPills {
						if !includeNearExpiry && sp.key == "near_expiry" {
							continue
						}
						sp := sp
						active := w.pantryStatusFilter == sp.key
						if mobileLayout && sp.count == 0 && !active {
							continue
						}
						bg, fg, bd := tok.RecessedWell, tok.TextMuted, tok.BorderSubtle
						switch sp.tone {
						case "warning":
							if active {
								bg, fg, bd = tok.WarningBg, tok.WarningText, tok.Warning
							} else if lowStockCount > 0 {
								bg, fg, bd = tok.WarningBg.Alpha(0.55), tok.WarningText, tok.Warning.Alpha(0.45)
							}
						case "danger":
							if active {
								bg, fg, bd = tok.DangerBg, tok.DangerText, tok.Danger
							} else if nearCount > 0 {
								bg, fg, bd = tok.DangerBg.Alpha(0.55), tok.DangerText, tok.Danger.Alpha(0.45)
							}
						default:
							if active {
								bg, fg, bd = tok.SelectedRow, tok.Text, tok.BorderStrong
							}
						}
						pillStyle := []s.Attr{
							s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
							s.Radius(float32(tok.PillRadius)),
							s.Background(bg),
							s.BorderWidth(1),
							s.BorderColor(bd),
							s.Cursor(s.CursorPointer),
							s.NoShrink(true),
						}
						if mobileLayout {
							pillStyle = append(pillStyle, s.MinHeight(t.Space(11)))
						}
						pill := ui.ButtonBase().Key("pantry-status-pill-" + sp.key).Label(sp.label).
							Style(pillStyle...).
							OnClick(func() {
								if w.pantryStatusFilter == sp.key {
									w.pantryStatusFilter = ""
								} else {
									w.pantryStatusFilter = sp.key
								}
								w.pantryTablePage = 0
								w.Invalidate()
							})
						pill.Children(func() {
							txt := ui.Text(sp.label).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(fg), s.SingleLine(true))
							if active {
								txt.Style(s.FontWeight(s.Semibold))
							}
						})
					}
					if w.pantryStatusFilter != "" && w.pantryStatusFilter != "all" {
						resetBtn := components.Button("重置状态", components.ButtonGhost).Key("pantry-status-reset").OnClick(func() {
							w.pantryStatusFilter = ""
							w.pantryTablePage = 0
							w.Invalidate()
						})
						if mobileLayout {
							resetBtn.Style(s.MinHeight(t.Space(11)))
						}
					}
					if showHint && w.pantryViewTab == 1 && w.SelectedPantryCount() == 0 {
						ui.Spacer()
						ui.Text("勾选后浮出批量条").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
					}
				})
			}

			searchSig := w.pool().String("pantry-search", &w.pantrySearch)

			if mobileLayout {
				p5 := w.pantryS5()
				hasExtraFilter := func() bool {
					return strings.TrimSpace(searchSig.Get()) != "" || (w.pantryStatusFilter != "" && w.pantryStatusFilter != "all")
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
					// Compact row of non-empty temperature pills + filter icon toggle (hide zero-count pills unless active)
					mobileFilters := append(append([]struct {
						key   string
						label string
						count int
					}(nil), filters...), struct {
						key   string
						label string
						count int
					}{"near_expiry", fmt.Sprintf("临期 (%d)", nearCount), nearCount})
					ui.Row().Key("m-pantry-filter-row").Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Start), s.Gap(t.Space(2))).Children(func() {
						ui.Row().Key("m-pantry-zone-chips").Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.Wrap(true)).Children(func() {
							for _, f := range mobileFilters {
								f := f
								active := w.pantryZoneFilter == f.key || (w.pantryZoneFilter == "" && f.key == "all")
								if f.key != "all" && f.count == 0 && !active {
									continue
								}
								bg, fg := tok.RecessedWell, tok.TextMuted
								if active {
									bg, fg = tok.SelectedRow, tok.Text
								}
								chip := ui.ButtonBase().Key("m-pantry-zone-"+f.key).Label(f.label).
									Style(s.MinHeight(t.Space(11)), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(bg), s.BorderWidth(0), s.NoShrink(true), s.Cursor(s.CursorPointer)).
									OnClick(func() {
										mygo.Haptics.Selection()
										w.pantryZoneFilter = f.key
										w.Invalidate()
									})
								chip.Children(func() {
									txt := ui.Text(f.label).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(fg), s.SingleLine(true))
									if active {
										txt.Style(s.FontWeight(s.Semibold))
									}
								})
							}
						})
						filterBtn := ui.ButtonBase().Key("m-pantry-filter-toggle").Label("筛选").
							Style(
								s.Width(t.Space(11)),
								s.Height(t.Space(11)),
								s.Radius(float32(tok.ControlRadius)),
								s.Background(func() s.Color {
									if p5.mobileFiltersOpen || hasExtraFilter() {
										return tok.SelectedRow
									}
									return tok.RecessedWell
								}),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.NoShrink(true),
							).
							OnClick(func() {
								mygo.Haptics.Selection()
								p5.mobileFiltersOpen = !p5.mobileFiltersOpen
								w.Invalidate()
							})
						filterBtn.Children(func() {
							ui.Icon(lucide.SlidersHorizontal()).Style(
								s.Width(float32(tok.IconMd)),
								s.Height(float32(tok.IconMd)),
								s.TextColor(func() s.Color {
									if p5.mobileFiltersOpen || hasExtraFilter() {
										return tok.Text
									}
									return tok.TextMuted
								}),
							)
						})
					})
					ui.Show(func() bool { return p5.mobileFiltersOpen || hasExtraFilter() }, func() {
						ui.Column().Key("m-pantry-filter-drawer").Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
							renderPantrySearchField(tok, "pantry-search-mobile", searchSig, func() {
								w.pantrySearch = searchSig.Peek()
							})
							renderStatusPillRow(false, false)
						})
					})
				})
			} else {
				// Row 2 (desktop): Single unified filter strip (zone buttons left, smart status + export + refresh right)
				desktopZones := []struct {
					key   string
					label string
					count int
				}{
					{"all", "全部", total},
					{"-196", "液氮", zoneCounts["-196"]},
					{"-80", "-80°C", zoneCounts["-80"]},
					{"-20", "-20°C", zoneCounts["-20"]},
					{"4C", "4°C", zoneCounts["4C"]},
					{"ambient", "常温", zoneCounts["ambient"]},
				}
				desktopStatuses := []struct {
					key   string
					label string
					count int
					tone  string
				}{
					{"low_stock", "低库存", lowStockCount, "warning"},
					{"depleted", "已耗尽", depletedCount, "neutral"},
					{"near_expiry", "临期", nearCount, "danger"},
				}
				hasActiveStatus := w.pantryStatusFilter != "" && w.pantryStatusFilter != "all"
				hasAnyAlert := lowStockCount > 0 || depletedCount > 0 || nearCount > 0

				ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
					ui.Row().Key("pantry-header-row-2").Style(
						s.Width(s.Fill),
						s.MinWidth(0),
						s.Wrap(true),
						s.Align(s.Center),
						s.Padding(float32(tok.Spacing8), 0),
						s.Gap(float32(tok.Spacing4)),
					).Children(func() {
						// Left: temperature zone buttons (never show (0); dim empty zones)
						for _, f := range desktopZones {
							f := f
							active := w.pantryZoneFilter == f.key || (w.pantryZoneFilter == "" && f.key == "all")
							bg := s.Transparent
							fg := tok.TextMuted
							fw := s.Regular
							if f.count == 0 && !active {
								fg = tok.TextMuted.Alpha(0.55)
							}
							if active {
								bg = tok.SelectedRow
								fg = tok.Text
								fw = s.Semibold
							}
							a11y := f.label
							if f.count > 0 {
								a11y = fmt.Sprintf("%s %d", f.label, f.count)
							}
							btnStyle := []s.Attr{
								s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
								s.Radius(float32(tok.ControlRadius)),
								s.Background(bg),
								s.BorderWidth(0),
								s.Gap(float32(tok.Spacing4)),
								s.Align(s.Center),
								s.Cursor(s.CursorPointer),
								s.NoShrink(true),
							}
							if !active {
								btnStyle = append(btnStyle, s.Hover(s.Background(tok.GhostHover)))
							}
							boxCnt := zoneBoxCounts[f.key]
							if f.key == "all" {
								boxCnt = len(w.PantryBoxes)
							}
							zoneTip := fmt.Sprintf("%s：共 %d 项试剂", f.label, f.count)
							if boxCnt > 0 {
								zoneTip = fmt.Sprintf("%s：共 %d 项试剂（含 %d 个冻存盒内条目）", f.label, f.count, boxCnt)
							}
							zoneBtn := ui.ButtonBase().Key("pantry-zone-btn-" + f.key).Label(a11y).
								Style(btnStyle...).
								OnClick(func() {
									w.pantryZoneFilter = f.key
									w.pantryTablePage = 0
									w.Invalidate()
								})
							zoneBtn.Tooltip(zoneTip)
							zoneBtn.Children(func() {
								ui.Text(f.label).Style(
									s.FontSize(float32(tok.TextData)),
									s.FontWeight(fw),
									s.TextColor(fg),
									s.SingleLine(true),
								)
								if f.count > 0 {
									cntColor := tok.TextMuted
									if active {
										cntColor = tok.Text.Alpha(0.75)
									}
									ui.Text(strconv.Itoa(f.count)).Style(
										s.FontSize(float32(tok.TextMeta)),
										s.FontFeatures("tnum"),
										s.TextColor(cntColor),
										s.SingleLine(true),
									)
								}
							})
						}

						ui.Spacer()

						// Right: smart status summary / active anomaly pills + hairline + export + refresh
						ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8)), s.NoShrink(true)).Children(func() {
							if !hasAnyAlert && !hasActiveStatus {
								ui.Text("库存均正常").Style(
									s.FontSize(float32(tok.TextMeta)),
									s.TextColor(tok.TextMuted.Alpha(0.75)),
									s.SingleLine(true),
									s.NoShrink(true),
								)
							} else {
								ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
									for _, sp := range desktopStatuses {
										if sp.count == 0 && w.pantryStatusFilter != sp.key {
											continue
										}
										sp := sp
										active := w.pantryStatusFilter == sp.key
										bg, fg, bd, dotCol := tok.RecessedWell, tok.TextMuted, tok.BorderSubtle, tok.TextMuted
										switch sp.tone {
										case "warning":
											dotCol = tok.Warning
											fg = tok.WarningText
											if active {
												bg, bd = tok.WarningBg, tok.Warning
											} else {
												bg, bd = tok.WarningBg.Alpha(0.65), tok.Warning.Alpha(0.35)
											}
										case "danger":
											dotCol = tok.Danger
											fg = tok.DangerText
											if active {
												bg, bd = tok.DangerBg, tok.Danger
											} else {
												bg, bd = tok.DangerBg.Alpha(0.65), tok.Danger.Alpha(0.35)
											}
										default:
											if active {
												bg, fg, bd = tok.SelectedRow, tok.Text, tok.BorderStrong
											}
										}
										labelTxt := fmt.Sprintf("%s %d", sp.label, sp.count)
										pill := ui.ButtonBase().Key("pantry-status-pill-" + sp.key).Label(labelTxt).
											Style(
												s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
												s.Radius(float32(tok.PillRadius)),
												s.Background(bg),
												s.BorderWidth(1),
												s.BorderColor(bd),
												s.Gap(float32(tok.Spacing4)),
												s.Align(s.Center),
												s.Cursor(s.CursorPointer),
												s.NoShrink(true),
											).
											OnClick(func() {
												if w.pantryStatusFilter == sp.key {
													w.pantryStatusFilter = ""
												} else {
													w.pantryStatusFilter = sp.key
												}
												w.pantryTablePage = 0
												w.Invalidate()
											})
										pill.Children(func() {
											ui.Box().Style(
												s.Width(6),
												s.Height(6),
												s.Radius(float32(tok.PillRadius)),
												s.Background(dotCol),
												s.NoShrink(true),
											)
											txt := ui.Text(labelTxt).Style(
												s.FontSize(float32(tok.TextMeta)),
												s.FontFeatures("tnum"),
												s.TextColor(fg),
												s.SingleLine(true),
											)
											if active {
												txt.Style(s.FontWeight(s.Semibold))
											}
										})
									}
									if hasActiveStatus {
										components.Button("重置", components.ButtonGhost).Key("pantry-status-reset").Label("重置状态").Style(
											s.Padding(0, float32(tok.Spacing8)),
											s.MinHeight(float32(tok.Spacing24)),
											s.FontSize(float32(tok.TextMeta)),
											s.NoShrink(true),
										).OnClick(func() {
											w.pantryStatusFilter = ""
											w.pantryTablePage = 0
											w.Invalidate()
										})
									}
								})
							}
							ui.Box().Style(s.Width(1), s.Height(float32(tok.Spacing16)), s.Background(tok.HairlineDivider), s.NoShrink(true))
							ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
								exportTrig := components.Button("↓ 导出", components.ButtonGhost).
									Key("pantry-export-menu").
									Label("导出盘点/补货").
									Style(
										s.Padding(0, float32(tok.Spacing8)),
										s.MinHeight(float32(tok.Spacing24)),
										s.FontSize(float32(tok.TextMeta)),
										s.NoShrink(true),
									)
								kit.PopoverMenuButton(exportTrig, func(m *ui.Menu) {
									m.Item("全库盘点表 (CSV)").OnClick(func() {
										_, csvData, savedPath, _, err := w.ExportPantryData(ExportInventory, "csv", false)
										if err == nil && savedPath == "" && len(csvData) > 0 {
											c.WriteClipboard(string(csvData))
										}
										w.Invalidate()
									})
									m.Item("全库盘点表 (XLSX)").OnClick(func() {
										_, _, _, _, _ = w.ExportPantryData(ExportInventory, "xlsx", false)
										w.Invalidate()
									})
									m.Separator()
									m.Item("采购补货与临期单 (CSV)").OnClick(func() {
										_, csvData, savedPath, _, err := w.ExportPantryData(ExportRestock, "csv", false)
										if err == nil && savedPath == "" && len(csvData) > 0 {
											c.WriteClipboard(string(csvData))
										}
										w.Invalidate()
									})
									m.Item("采购补货与临期单 (XLSX)").OnClick(func() {
										_, _, _, _, _ = w.ExportPantryData(ExportRestock, "xlsx", false)
										w.Invalidate()
									})
									m.Separator()
									m.Item("复制全库盘点 CSV").OnClick(func() {
										rows := BuildPantryExportRows(w, ExportInventory, false, w.pantryAsOfTime())
										c.WriteClipboard(string(BuildPantryCSV(rows)))
										w.Status = fmt.Sprintf("已复制全库盘点 CSV（%d 条）", len(rows))
										w.Invalidate()
									})
									m.Item("导出贴标清单 JSON").OnClick(func() {
										w.ExportPantryLabels()
										w.Invalidate()
									})
								})
								components.IconButton(lucide.RefreshCw(), "刷新", components.ButtonGhost).
									Key("pantry-refresh-btn").
									Style(
										s.Width(float32(tok.Spacing24)),
										s.Height(float32(tok.Spacing24)),
										s.MinHeight(float32(tok.Spacing24)),
										s.NoShrink(true),
									).
									OnClick(func() {
										w.ReloadPantry()
										w.Invalidate()
									})
							})
						})
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
				})
			}

			ui.DynamicOn(searchSig.Get, func(q string) {
				w.pantrySearch = q
				if mobileLayout {
					tiers, boxMatchSlot := w.buildShelfTiers(w.Pantry.Items)
					if len(tiers) == 0 {
						ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(4)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							ui.Text("当前筛选条件下没有匹配的收纳盒或试剂。").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0))
							components.Button("重置筛选", components.ButtonSecondary).Style(s.MinHeight(float32(tok.Spacing48))).OnClick(func() {
								w.pantrySearch = ""
								searchSig.Set("")
								w.pantryZoneFilter = "all"
								w.pantryStatusFilter = ""
								w.Invalidate()
							})
						})
					} else {
						renderMobilePantryCardList(w, tok, tiers, boxMatchSlot)
					}
					renderMobilePantryBoxSheet(w, tok)
				} else if w.pantryViewTab == 0 {
					tiers, boxMatchSlot := w.buildShelfTiers(w.Pantry.Items)
					if len(tiers) == 0 {
						ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(4)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							ui.Text("当前筛选条件下没有匹配的收纳盒或试剂。").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							ui.Spacer()
							components.Button("重置筛选", components.ButtonSecondary).OnClick(func() {
								w.pantrySearch = ""
								searchSig.Set("")
								w.pantryZoneFilter = "all"
								w.pantryStatusFilter = ""
								w.Invalidate()
							})
						})
					} else {
						selectedID := ""
						if w.PantryDialogOpen {
							selectedID = w.PantryID
						}
						labsticker.RenderShelfGrid(tiers, labsticker.ShelfRenderOptions{
							SelectedID: selectedID,
							OnSelect: func(si labsticker.ShelfItem) {
								if si.IsBox && strings.HasPrefix(si.ID, "box:") {
									boxID := strings.TrimPrefix(si.ID, "box:")
									w.OpenPantryBox(boxID, boxMatchSlot[boxID])
									w.Invalidate()
									return
								}
								if item, ok := findPantryItemByID(w.Pantry.Items, si.ID); ok {
									w.OpenPantryDetail(item)
									w.Invalidate()
								}
							},
							OnContextMenu: func(el ui.Element, si labsticker.ShelfItem) {
								if si.IsBox && strings.HasPrefix(si.ID, "box:") {
									boxID := strings.TrimPrefix(si.ID, "box:")
									attachPantryBoxContextMenu(el, tok, w, boxID, boxMatchSlot[boxID])
									return
								}
								if item, ok := findPantryItemByID(w.Pantry.Items, si.ID); ok {
									attachPantryReagentContextMenu(el, tok, item, w)
								}
							},
							OnAddBoxInTier: func(tier labsticker.ShelfTier) {
								w.OpenNewBoxDialog(tier.ZoneKey)
								w.Invalidate()
							},
							OnAddInTier: func(tier labsticker.ShelfTier) {
								preset := "常温避光柜"
								switch tier.ZoneKey {
								case "-196":
									preset = "-196°C 液氮"
								case "-80":
									preset = "-80°C 超低温冻存架"
								case "-20":
									preset = "-20°C 酶盒"
								case "4C":
									preset = "4°C 冷藏架"
								}
								w.OpenNewPantryDialog(preset)
								w.Invalidate()
							},
						})
					}
				} else {
					renderPantryTableView(w, tok)
				}
			})

			if w.PantryExportJSON != "" {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
					s.Radius(float32(tok.PanelRadius)),
					s.Background(tok.InfoBg),
					s.BorderWidth(0),
					s.Gap(float32(tok.Spacing8)),
				).Children(func() {
					ui.Text("贴标清单明细已就绪").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.InfoText))
					ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						components.Button("复制 JSON", components.ButtonSecondary).OnClick(func() {
							c.WriteClipboard(w.PantryExportJSON)
							w.Status = "已复制贴标清单 JSON"
							w.Invalidate()
						})
						components.Button("关闭", components.ButtonGhost).OnClick(func() {
							w.PantryExportJSON = ""
							w.Invalidate()
						})
					})
				})
			}
		})
	})
}

func renderMobilePantryCardList(

	w *Workspace,
	tok theme.Tokens,
	tiers []labsticker.ShelfTier,
	boxMatchSlot map[string]string,
) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
		for _, tier := range tiers {
			tier := tier
			ui.Column().Key("m-tier-"+tier.ZoneKey).Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
					ui.Text(tier.Title).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
					boxCnt := 0
					looseCnt := 0
					for _, si := range tier.Items {
						if si.IsBox {
							boxCnt++
						} else {
							looseCnt++
						}
					}
					badgeLbl := fmt.Sprintf("%d 项试剂", looseCnt)
					if boxCnt > 0 {
						if looseCnt > 0 {
							badgeLbl = fmt.Sprintf("含 %d 盒 · %d 独立项", boxCnt, looseCnt)
						} else {
							badgeLbl = fmt.Sprintf("含 %d 个冻存盒", boxCnt)
						}
					}
					components.Badge(badgeLbl, components.BadgeNeutral)
				})
				ui.Column().Style(
					s.Width(s.Fill),
					s.Radius(float32(tok.PanelRadius)),
					s.Background(tok.Surface),
					s.BorderWidth(1),
					s.BorderColor(tok.BorderSubtle),
					s.Overflow(s.Clip),
				).Children(func() {
					for idx, si := range tier.Items {
						si := si
						if idx > 0 {
							ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))
						}
						cardLabel := si.Name
						if si.IsBox {
							cardLabel = "打开盒子 " + si.Name
						}
						rowBg := s.Transparent
						if si.MatchHighlight {
							rowBg = tok.InfoBg.Alpha(0.35)
						}
						card := ui.ButtonBase().Key("m-pantry-card-"+si.ID).Label(cardLabel).
							Style(s.Width(s.Fill), s.MinHeight(float32(tok.Spacing48)), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Background(rowBg), s.BorderWidth(0), s.Hover(s.Background(tok.GhostHover)), s.Cursor(s.CursorPointer)).
							OnClick(func() {
								mygo.Haptics.Selection()
								if si.IsBox && strings.HasPrefix(si.ID, "box:") {
									boxID := strings.TrimPrefix(si.ID, "box:")
									w.OpenPantryBox(boxID, boxMatchSlot[boxID])
									w.Invalidate()
									return
								}
								if item, ok := findPantryItemByID(w.Pantry.Items, si.ID); ok {
									w.OpenPantryDetail(item)
									w.Invalidate()
								}
							})
						card.Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(3))).Children(func() {
								labsticker.RenderSticker(si.Vessel, si.CustomImage, labsticker.StickerOptions{
									TargetHeightDIP: float32(tok.Spacing32) + float32(tok.Spacing4),
									BorderDIP:       2,
									Exhausted:       si.Status == labsticker.StatusExhausted,
								})
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(0))).Children(func() {
									ui.Text(si.Name).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).TooltipTruncated()
									sub := firstNonEmptyStr(si.MetaLine, si.Location)
									if si.IsBox && si.OccupancyText != "" && !strings.Contains(sub, si.OccupancyText) {
										if sub != "" {
											sub += " · " + si.OccupancyText
										} else {
											sub = si.OccupancyText
										}
									}
									if sub != "" {
										ui.Text(sub).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).TooltipTruncated()
									}
								})
								if !si.IsBox {
									if item, ok := findPantryItemByID(w.Pantry.Items, si.ID); ok {
										meta := w.MetaForPantryItem(item)
										if meta.RemainingQty > 0 || meta.LowStockThreshold > 0 {
											maxVal, levels := pantryStockMeterLevels(tok, meta.RemainingQty, meta.LowStockThreshold)
											frac := float32(0)
											if maxVal > 0 {
												frac = float32(meta.RemainingQty / maxVal)
											}
											dOpts := []geo.DensityOption{
												geo.WithDensityWidth(float32(tok.Spacing48)),
												geo.WithDensityHeight(float32(tok.Spacing4) * 1.5),
												geo.WithDensityLabel(fmt.Sprintf("%s 余量 %.1f %s", item.Name, meta.RemainingQty, firstNonEmptyStr(meta.QtyUnit, "mL"))),
											}
											if levels != nil && meta.RemainingQty <= levels.Critical {
												dOpts = append(dOpts, geo.WithDensityColor(tok.Danger))
											}
											geo.DensityMeter(tok.Tokens, frac, dOpts...)
										}
									}
								}
								if si.BadgeText != "" {
									if si.Status == labsticker.StatusNearExpiry || si.Status == labsticker.StatusExpired || si.Status == labsticker.StatusExhausted {
										stState := geo.StatusBlocked
										stCol := tok.WarningText
										if si.Status == labsticker.StatusExpired || si.Status == labsticker.StatusExhausted {
											stState = geo.StatusDanger
											stCol = tok.DangerText
										}
										ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4)), s.NoShrink(true)).Children(func() {
											geo.StatusGlyph(tok.Tokens, stState, geo.WithStatusSize(float32(tok.Spacing12)), geo.WithStatusLabel(si.BadgeText))
											ui.Text(si.BadgeText).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(stCol), s.SingleLine(true))
										})
									} else {
										tone := components.BadgeNeutral
										if si.IsBox {
											tone = components.BadgeAccent
										}
										components.Badge(si.BadgeText, tone)
									}
								}
								ui.Icon(lucide.ChevronRight()).Style(s.Width(float32(tok.IconMd)), s.Height(float32(tok.IconMd)), s.TextColor(tok.TextMuted))
							})
						})
						if si.IsBox && strings.HasPrefix(si.ID, "box:") {
							boxID := strings.TrimPrefix(si.ID, "box:")
							attachPantryBoxContextMenu(card, tok, w, boxID, boxMatchSlot[boxID])
						} else if item, ok := findPantryItemByID(w.Pantry.Items, si.ID); ok {
							attachPantryReagentContextMenu(card, tok, item, w)
						}
					}
				})
			})
		}
	})
}

func renderPantrySelectionFloatingBar(w *Workspace, tok theme.Tokens) {
	c := ui.Current()
	selCount := w.SelectedPantryCount()
	if selCount <= 0 {
		return
	}
	if w.pantryBatchZoneKey == "" {
		w.pantryBatchZoneKey = "-196"
	}
	ui.Column().Key("pantry-selection-bar").Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
		s.Radius(float32(tok.PanelRadius)),
		s.Background(tok.DarkroomSurface),
		s.BorderWidth(1),
		s.BorderColor(tok.DarkroomBorder),
		s.Gap(float32(tok.Spacing8)),
		s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: float32(tok.Spacing16), Spread: 0, Color: tok.ShadowAmbient}),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Textf("已选 %d 项", selCount).Style(
				s.FontSize(float32(tok.TextData)),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(tok.DarkroomText),
				s.SingleLine(true),
			)
			ui.Spacer()
			moveBtn := ui.ButtonBase().Key("pantry-batch-move-toggle").Label("批量改温区/位置").
				Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.DarkroomElevated),
					s.BorderWidth(1),
					s.BorderColor(tok.DarkroomBorder),
					s.Cursor(s.CursorPointer),
					s.NoShrink(true),
				).OnClick(func() {
				w.pantryBatchMoveOpen = !w.pantryBatchMoveOpen
				w.Invalidate()
			})
			moveBtn.Children(func() {
				ui.Text("批量改温区/位置").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.DarkroomText), s.SingleLine(true))
			})
			depBtn := ui.ButtonBase().Key("pantry-batch-deplete").Label("批量标耗尽").
				Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.DarkroomElevated),
					s.BorderWidth(1),
					s.BorderColor(tok.Danger.Alpha(0.65)),
					s.Cursor(s.CursorPointer),
					s.NoShrink(true),
				).OnClick(func() {
				if _, err := w.BatchMarkDepletedSelectedPantry(); err != nil {
					w.Error = err.Error()
				}
				w.Invalidate()
			})
			depBtn.Children(func() {
				ui.Text("批量标耗尽").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.DarkroomText), s.SingleLine(true))
			})
			expBtn := ui.ButtonBase().Key("pantry-batch-export-csv").Label("生成采购补货单 CSV").
				Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(tok.DarkroomElevated),
					s.BorderWidth(1),
					s.BorderColor(tok.DarkroomBorder),
					s.Cursor(s.CursorPointer),
					s.NoShrink(true),
				).OnClick(func() {
				_, csvData, savedPath, _, err := w.ExportPantryData(ExportRestock, "csv", true)
				if err == nil && savedPath == "" && len(csvData) > 0 {
					c.WriteClipboard(string(csvData))
				}
				w.Invalidate()
			})
			expBtn.Children(func() {
				ui.Text("生成采购补货单 CSV").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.DarkroomText), s.SingleLine(true))
			})
			clearBtn := ui.ButtonBase().Key("pantry-batch-clear").Label("取消选择").
				Style(
					s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
					s.Radius(float32(tok.ControlRadius)),
					s.Background(s.Transparent),
					s.Cursor(s.CursorPointer),
					s.NoShrink(true),
				).OnClick(func() {
				w.ClearPantrySelection()
				w.Invalidate()
			})
			clearBtn.Children(func() {
				ui.Icon(lucide.X()).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.DarkroomMuted))
			})
		})
		if w.pantryBatchMoveOpen {
			ui.Row().Key("pantry-batch-move-panel").Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
				for _, z := range []struct{ key, lbl string }{
					{"-196", "-196°C 液氮"},
					{"-80", "-80°C"},
					{"-20", "-20°C"},
					{"4C", "4°C"},
					{"ambient", "RT"},
				} {
					z := z
					active := w.pantryBatchZoneKey == z.key
					bg := tok.DarkroomElevated
					bd := tok.DarkroomBorder
					if active {
						bg = tok.Accent
						bd = tok.Accent
					}
					zb := ui.ButtonBase().Key("pantry-batch-zone-"+z.key).Label(z.lbl).
						Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(bg), s.BorderWidth(1), s.BorderColor(bd), s.Cursor(s.CursorPointer)).
						OnClick(func() {
							w.pantryBatchZoneKey = z.key
							w.Invalidate()
						})
					zb.Children(func() {
						ui.Text(z.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DarkroomText), s.SingleLine(true))
					})
				}
				ui.Box().Style(s.Grow(1), s.MinWidth(float32(tok.Spacing48)*2.5)).Children(func() {
					bindPantryTextBox(w, "pantry-batch-loc", &w.pantryBatchLocation, components.TextBoxOptions{
						Placeholder: "可选：自定义位置（如 LN2 · 罐#1 · T2-R3）",
					})
				})
				applyBtn := ui.ButtonBase().Key("pantry-batch-move-apply").Label("应用迁移").
					Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Accent), s.Cursor(s.CursorPointer), s.NoShrink(true)).
					OnClick(func() {
						if _, err := w.BatchRelocateSelectedPantry(w.pantryBatchZoneKey, w.pantryBatchLocation); err != nil {
							w.Error = err.Error()
						}
						w.Invalidate()
					})
				applyBtn.Children(func() {
					ui.Text("应用迁移").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.DarkroomText), s.SingleLine(true))
				})
			})
		}
	})
}

func writeToolsClipboard(c *ui.Context, text string) {
	if c == nil {
		c = ui.Current()
	}
	if c != nil {
		c.WriteClipboard(text)
	}
}

func (w *Workspace) emitToolsToast(tone kit.ToastTone, msg string) {
	if w == nil || strings.TrimSpace(msg) == "" {
		return
	}
	w.Status = msg
	if w.Callbacks.OnToast != nil {
		w.statusToastEmitted = true
		w.lastToastedStatus = msg
		w.Callbacks.OnToast(kit.Toast{Tone: tone, Message: msg})
	} else {
		w.statusToastEmitted = false
	}
}

func (w *Workspace) emitToolsErrorToast(msg string) {
	if w == nil || strings.TrimSpace(msg) == "" {
		return
	}
	w.Error = msg
	if w.Callbacks.OnToast != nil {
		w.errorToastEmitted = true
		w.lastToastedError = msg
		w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastDanger, Message: msg})
	} else {
		w.errorToastEmitted = false
	}
}

func formatPantryKRTLine(item runs.PantryItem, meta PantryItemMeta) string {
	parts := make([]string, 0, 4)
	if name := strings.TrimSpace(item.Name); name != "" {
		parts = append(parts, name)
	} else if id := strings.TrimSpace(item.ID); id != "" {
		parts = append(parts, id)
	}
	if v := strings.TrimSpace(meta.Vendor); v != "" {
		parts = append(parts, v)
	}
	if cat := strings.TrimSpace(meta.CatalogNo); cat != "" {
		parts = append(parts, "Cat# "+cat)
	}
	if lot := strings.TrimSpace(meta.LotNo); lot != "" {
		parts = append(parts, "Lot "+lot)
	}
	return strings.Join(parts, " | ")
}

func formatPantryMentionRef(item runs.PantryItem) string {
	code := strings.TrimSpace(firstNonEmptyStr(item.LabelCode, item.ID))
	if code != "" {
		return "@pantry." + code
	}
	if name := strings.TrimSpace(item.Name); name != "" {
		return "@" + name
	}
	return ""
}

func attachPantryBoxContextMenu(el ui.Element, tok theme.Tokens, w *Workspace, boxID, matchSlot string) {
	if w == nil || !el.Valid() || strings.TrimSpace(boxID) == "" {
		return
	}
	kit.ContextMenu(el, tok, func(m *kit.Menu) {
		m.Item("打开收纳盒").Icon(lucide.Grid3x3()).OnClick(func() {
			w.OpenPantryBox(boxID, matchSlot)
			w.Invalidate()
		})
		if bx, ok := w.FindPantryBox(boxID); ok {
			m.Item("编辑盒子信息").Icon(lucide.Pencil()).OnClick(func() {
				w.OpenEditBoxDialog(bx)
				w.Invalidate()
			})
		}
	})
}

func attachPantryReagentContextMenu(el ui.Element, tok theme.Tokens, item runs.PantryItem, w *Workspace) {
	if w == nil || !el.Valid() {
		return
	}
	c := ui.Current()
	itemID := item.ID
	kit.ContextMenu(el, tok, func(m *kit.Menu) {
		curItem := item
		if latest, ok := findPantryItemByID(w.Pantry.Items, itemID); ok {
			curItem = latest
		}
		m.Item("查看 / 编辑").Icon(lucide.Pencil()).OnClick(func() {
			w.OpenPantryDetail(curItem)
			w.Invalidate()
		})
		m.Item("领用 1 份").Icon(lucide.CircleMinus()).OnClick(func() {
			if !w.allowQuickAction("pantry-ctx-dispense:" + curItem.ID) {
				return
			}
			meta := w.MetaForPantryItem(curItem)
			unit := firstNonEmptyStr(meta.QtyUnit, "mL")
			_ = w.QuickDispensePantryItem(curItem.ID, 1, unit, meta.Operator)
			w.Invalidate()
		})
		m.Item("复制 KRT 信息").Icon(lucide.Copy()).OnClick(func() {
			meta := w.MetaForPantryItem(curItem)
			writeToolsClipboard(c, formatPantryKRTLine(curItem, meta))
			w.emitToolsToast(kit.ToastSuccess, "已复制 KRT 信息")
			w.Invalidate()
		})
		m.Item("复制 @试剂 引用").Icon(lucide.AtSign()).OnClick(func() {
			if ref := formatPantryMentionRef(curItem); ref != "" {
				writeToolsClipboard(c, ref)
				w.emitToolsToast(kit.ToastSuccess, "已复制 "+ref)
				w.Invalidate()
			}
		})
		m.Separator()
		m.Item("删除").Icon(lucide.Trash()).Danger().OnClick(func() {
			w.DeletePantry(curItem)
			w.Invalidate()
		})
	})
}

func renderPantryTableView(w *Workspace, tok theme.Tokens) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	asOf := w.pantryAsOfTime()
	w.EnsurePantryBoxesLoaded()
	boxByID := map[string]PantryBox{}
	for _, b := range w.PantryBoxes {
		boxByID[b.ID] = b
	}
	var filtered []runs.PantryItem
	for _, it := range w.Pantry.Items {
		meta := w.MetaForPantryItem(it)
		// Match effective box zone so zone badge counts and table rows stay 100% consistent.
		filterZone := w.pantryZoneFilter
		if filterZone != "" && filterZone != "all" && filterZone != "near_expiry" {
			zk, _, _ := pantryZoneCategory(it.Location)
			if b, ok := boxByID[meta.BoxID]; ok && b.ZoneKey != "" {
				zk = b.ZoneKey
			}
			if zk != filterZone {
				continue
			}
			if !pantryMatchesFilter(it, meta, w.pantrySearch, "all", asOf) {
				continue
			}
		} else if !pantryMatchesFilter(it, meta, w.pantrySearch, filterZone, asOf) {
			continue
		}
		if !pantryMatchesStatusFilter(it, meta, w.pantryStatusFilter, asOf) {
			continue
		}
		filtered = append(filtered, it)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		ki, _ := pantryEffectiveStatusKey(filtered[i], w.MetaForPantryItem(filtered[i]), asOf)
		kj, _ := pantryEffectiveStatusKey(filtered[j], w.MetaForPantryItem(filtered[j]), asOf)
		pi := ki == "expired" || ki == "near_expiry"
		pj := kj == "expired" || kj == "near_expiry"
		return pi && !pj
	})

	const tablePageSize = 15
	pageItems, pageIdx, totalPages, startIdx, endIdx := paginateSlice(filtered, w.pantryTablePage, tablePageSize, w.pantryTableShowAll)
	w.pantryTablePage = pageIdx

	cols := []ui.TableColumn{
		{ID: "sel", Title: "", Width: 44, Fixed: true},
		{ID: "name", Title: "试剂 / 细胞株", MinWidth: 280},
		{ID: "loc", Title: "几何坐标", Width: 168, MinWidth: 132},
		{ID: "exp", Title: "EXP · 开封", Width: 148, MinWidth: 120},
		{ID: "qty", Title: "真实余量", Width: 160, MinWidth: 136},
		{ID: "act", Title: "", Width: 88, Fixed: true},
	}
	components.Table(pageItems, func(item runs.PantryItem) string { return item.ID }, cols, func(item runs.PantryItem, col int) {
		meta := w.MetaForPantryItem(item)
		effKey, effLbl := pantryEffectiveStatusKey(item, meta, asOf)
		cellJustify := s.Start
		if col == 0 {
			cellJustify = s.Center
		}
		cellWrap := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Justify(cellJustify))
		cellWrap.Children(func() {
			switch col {
			case 0:
				isSel := w.pantrySelectedIDs != nil && w.pantrySelectedIDs[item.ID]
				cbBg := tok.Surface
				cbBorder := tok.BorderStrong
				if isSel {
					cbBg = tok.Accent
					cbBorder = tok.Accent
				}
				cbBtn := ui.ButtonBase().Key("pantry-sel-"+item.ID).Label("选择 "+item.Name).
					Style(
						s.Width(float32(tok.Spacing20)),
						s.Height(float32(tok.Spacing20)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(cbBg),
						s.BorderWidth(1),
						s.BorderColor(cbBorder),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
					).
					OnClick(func() {
						w.TogglePantrySelection(item.ID)
						w.Invalidate()
					})
				if isSel {
					cbBtn.Children(func() {
						ui.Icon(lucide.Check()).Style(s.Width(float32(tok.Spacing12)), s.Height(float32(tok.Spacing12)), s.TextColor(tok.DarkroomText))
					})
				}
			case 1:
				subParts := make([]string, 0, 3)
				if vc := formatPantryVendorCatalogMeta(meta.Vendor, meta.CatalogNo); vc != "" {
					subParts = append(subParts, vc)
				}
				if meta.LotNo != "" {
					subParts = append(subParts, "批号 "+meta.LotNo)
				}
				if meta.VolumeNote != "" && len(subParts) < 2 {
					subParts = append(subParts, meta.VolumeNote)
				}
				opTag := strings.TrimSpace(meta.Operator)
				if opTag == "" && len(meta.StockLedger) > 0 {
					opTag = extractOperatorFromNote(meta.StockLedger[len(meta.StockLedger)-1].Note)
				}
				if opTag != "" {
					subParts = append(subParts, opTag)
				}
				nameBtn := ui.ButtonBase().Key("pantry-row-open-"+item.ID).Label("查看 "+item.Name+" 详情").
					Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Start), s.Align(s.Center), s.Padding(float32(tok.Spacing4), 0)).OnClick(func() {
					w.OpenPantryDetail(item)
					w.Invalidate()
				})
				nameBtn.Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Justify(s.Center), s.Gap(float32(tok.Spacing4)*0.5)).Children(func() {
						ui.Text(item.Name).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).TooltipTruncated()
						if len(subParts) > 0 {
							ui.Text(strings.Join(subParts, " · ")).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).TooltipTruncated()
						}
					})
				})
			case 2:
				dispLoc := firstNonEmptyStr(w.FormatPantryDisplayLocation(item), "—")
				if box, ok := w.FindPantryBox(meta.BoxID); ok {
					slots := ItemBoxSlots(meta)
					firstSlot := "A1"
					if len(slots) > 0 {
						firstSlot = slots[0]
					}
					pillText := box.Name + " · " + firstNonEmptyStr(FormatSlotList(slots), firstSlot)
					if box.ZoneKey == "-196" {
						pillText = formatBoxItemLocation(box, FormatSlotList(slots))
					}
					pillBtn := ui.ButtonBase().Key("pantry-loc-pill-"+item.ID).Label("打开 "+dispLoc).
						Style(
							s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.RecessedWell),
							s.BorderWidth(1),
							s.BorderColor(tok.BorderSubtle),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
						w.OpenPantryBox(box.ID, firstSlot)
						w.Invalidate()
					})
					pillBtn.Children(func() {
						ui.Text(pillText).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"))
					})
				} else {
					ui.Box().Style(
						s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
						s.Radius(float32(tok.ControlRadius)),
						s.Background(tok.RecessedWell),
					).Children(func() {
						ui.Text(dispLoc).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
					})
				}
			case 3:
				expTxt, expTone := formatPantryExpiryDisplay(item, meta, asOf)
				expCol := tok.TextMuted
				if expTone == "warning" {
					expCol = tok.WarningText
				} else if expTone == "danger" {
					expCol = tok.DangerText
				}
				ui.Text(expTxt).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(expCol), s.SingleLine(true), s.Ellipsis("…"))
			case 4:
				unit := normalizeDisplayMicroUnits(firstNonEmptyStr(meta.QtyUnit, "mL"))
				maxVal, levels := pantryStockMeterLevels(tok, meta.RemainingQty, meta.LowStockThreshold)
				frac := float32(0)
				if maxVal > 0 {
					frac = float32(meta.RemainingQty / maxVal)
				}
				isDepleted := pantryIsDepleted(item, meta)
				isLow := !isDepleted && levels != nil && meta.LowStockThreshold > 0 && meta.RemainingQty <= meta.LowStockThreshold
				qtyColor := tok.Text
				if isDepleted {
					qtyColor = tok.DangerText
				} else if isLow {
					qtyColor = tok.WarningText
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
					if pantryHasQtyTracking(meta) {
						dOpts := []geo.DensityOption{
							geo.WithDensityWidth(float32(tok.Spacing48)),
							geo.WithDensityHeight(float32(tok.Spacing4)),
							geo.WithDensityLabel(fmt.Sprintf("%s 余量 %.1f %s", item.Name, meta.RemainingQty, unit)),
						}
						if isDepleted {
							dOpts = append(dOpts, geo.WithDensityColor(tok.Danger))
						} else if isLow {
							dOpts = append(dOpts, geo.WithDensityColor(tok.Warning))
						}
						geo.DensityMeter(tok.Tokens, frac, dOpts...)
						ui.Textf("%g %s", meta.RemainingQty, unit).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(qtyColor), s.SingleLine(true))
						if effKey == "exhausted" || effKey == "expired" || effKey == "near_expiry" || effKey == "low" {
							ui.Text(effLbl).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(boxStatusTextColor(tok, effKey)), s.SingleLine(true))
						}
					} else {
						stCol := boxStatusTextColor(tok, effKey)
						ui.Text(effLbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(stCol), s.SingleLine(true))
					}
				})
			case 5:
				actLbl, actDelta, actUnit, isDiscard := quickDispenseSpec(item, meta, asOf)
				variant := components.ButtonSecondary
				if isDiscard {
					variant = components.ButtonGhost
				}
				components.Button(actLbl, variant).Key("pantry-quick-act-" + item.ID).OnClick(func() {
					if !w.allowQuickAction("pantry-quick-act:" + item.ID) {
						return
					}
					if isDiscard {
						_ = w.DiscardPantryItem(item.ID, meta.Operator)
					} else {
						_ = w.QuickDispensePantryItem(item.ID, actDelta, actUnit, meta.Operator)
					}
					w.Invalidate()
				})
			}
		})
		attachPantryReagentContextMenu(cellWrap, tok, item, w)
	}).RowHeight(t.Space(12))
	if len(filtered) > tablePageSize {
		ui.Row().Key("pantry-tbl-pager").Style(
			s.Width(s.Fill),
			s.Wrap(true),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Padding(float32(tok.Spacing8), 0),
			s.Gap(float32(tok.Spacing8)),
		).Children(func() {
			ui.Textf("显示 %d–%d / 共 %d 项", startIdx+1, endIdx, len(filtered)).
				Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"), s.SingleLine(true))
			ui.Row().Style(s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
				if !w.pantryTableShowAll && totalPages > 1 {
					prevBtn := components.Button("上一页", components.ButtonSecondary).Key("pantry-tbl-prev").OnClick(func() {
						if w.pantryTablePage > 0 {
							w.pantryTablePage--
							w.Invalidate()
						}
					})
					if pageIdx <= 0 {
						prevBtn.Disabled(true)
					}
					ui.Textf("第 %d / %d 页", pageIdx+1, totalPages).
						Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"), s.Padding(0, float32(tok.Spacing8)), s.SingleLine(true))
					nextBtn := components.Button("下一页", components.ButtonSecondary).Key("pantry-tbl-next").OnClick(func() {
						if w.pantryTablePage+1 < totalPages {
							w.pantryTablePage++
							w.Invalidate()
						}
					})
					if pageIdx+1 >= totalPages {
						nextBtn.Disabled(true)
					}
				}
				toggleLbl := "显示全部"
				if w.pantryTableShowAll {
					toggleLbl = "分页显示"
				}
				components.Button(toggleLbl, components.ButtonGhost).Key("pantry-tbl-toggle-all").OnClick(func() {
					w.pantryTableShowAll = !w.pantryTableShowAll
					if !w.pantryTableShowAll {
						w.pantryTablePage = 0
					}
					w.Invalidate()
				})
			})
		})
	}
}

func (w *Workspace) renderPantryDetailDialog() {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	tok := theme.GetTokens(t)
	w.syncDraftVesselSignal()
	dirtySig := w.pantryDirtyConfirmSignal()
	if dirtySig.Peek() != w.pantryDirtyConfirmOpen {
		target := w.pantryDirtyConfirmOpen
		c.Post(func() {
			if dirtySig.Peek() != target {
				dirtySig.Set(target)
			}
		})
	}
	title := "新增储藏室试剂"
	if w.PantryID != "" {
		title = "试剂档案 · " + firstNonEmptyStr(w.PantryName, "详情与说明书")
	}
	if isMobileToolsLayout() {
		if !w.PantryDialogOpen {
			return
		}
		ui.Overlay(func() {
			w.renderMobilePantryDetailPage(tok, title)
		})
		return
	}
	openSig := w.pool().Bool("pantry-detail-dlg-open", nil)
	if !w.PantryDialogOpen {
		if openSig.Peek() {
			c.Post(func() {
				if !w.PantryDialogOpen && openSig.Peek() {
					openSig.Set(false)
				}
			})
		}
		ui.Box().Key("pantry-detail-dlg").Children(func() {
			components.Dialog(openSig, func(ui.Element) {})
		})
		return
	}
	if !openSig.Peek() {
		c.Post(func() {
			if w.PantryDialogOpen && !openSig.Peek() {
				openSig.Set(true)
			}
		})
	}
	var nameInputEl *ui.TextInputElement
	// Esc / backdrop dismissal guard: unbacked openSig ensures kit/reactive.go
	// never clears w.PantryDialogOpen before this watch runs.
	guardInit := false
	ui.Watch(openSig.Get, func(cur, prev bool) {
		if !guardInit {
			guardInit = true
			return
		}
		if prev && !cur && w.PantryDialogOpen {
			// Close the inline lookup Diff preview card before closing the dialog.
			if w.DismissPantryLookupDiff() {
				openSig.Set(true)
				return
			}
			// If an inline date calendar is currently open, close only the calendar first.
			if w.hasOpenPantryDateCalendar() {
				w.closeAllPantryDateCalendars()
				openSig.Set(true)
				w.Invalidate()
				return
			}
			// Second Escape while dirty confirmation guard is visible: dismiss guard and resume editing.
			if w.pantryDirtyConfirmOpen {
				w.setPantryDirtyConfirm(false)
				openSig.Set(true)
				if nameInputEl != nil && nameInputEl.Valid() {
					c.Post(func() {
						if nameInputEl != nil && nameInputEl.Valid() {
							nameInputEl.Focus(ui.FocusOptions{PreventScroll: true})
						}
					})
				}
				return
			}
			if w.IsPantryFormDirty() {
				w.setPantryDirtyConfirm(true)
				openSig.Set(true)
			} else {
				w.PantryDialogOpen = false
				w.pantryConfirmDel = false
				w.setPantryDirtyConfirm(false)
				w.pantryDialogErr = ""
				w.Invalidate()
			}
		}
	})

	ui.Box().Key("pantry-detail-dlg").Children(func() {
		components.Dialog(openSig, func(panel ui.Element) {
			sz := c.Size().Peek()
			dlgW := float32(tok.Spacing48) * 15.5
			if sz.Width > 0 && sz.Width < mobileBreakpointWidth {
				dlgW = sz.Width - float32(tok.Spacing24)
			} else if sz.Width > 0 && sz.Width-float32(tok.Spacing48) < dlgW {
				dlgW = max(float32(360), sz.Width-float32(tok.Spacing48))
			}
			var maxHAttr s.Attr
			scrollMaxH := float32(tok.Spacing48) * 11
			var dlgMaxH float32
			var baseChromeH float32
			if sz.Height > 0 {
				dlgMaxH = max(float32(360), min(float32(tok.Spacing48)*18, sz.Height*0.90))
				maxHAttr = s.MaxHeight(dlgMaxH)
				baseChromeH = float32(tok.Spacing48)*2 + float32(tok.Spacing20)
				if w.pantryDialogErr != "" {
					baseChromeH += float32(tok.Spacing48)
				}
			} else {
				maxHAttr = s.MaxHeight(s.Percent(84))
			}
			panel.Label(title).Style(
				s.Width(dlgW),
				s.MaxWidth(dlgW),
				maxHAttr,
				s.Padding(0),
				s.Gap(0),
				s.Overflow(s.Clip),
			)
			kit.ApplyElevation(panel, tok, kit.ElevationModal)
			panel.OnFileDrop(func(dropped []string) {
				if len(dropped) == 0 {
					return
				}
				_ = w.AttachManualFiles(dropped)
				w.Invalidate()
			})

			// Header strip
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing16), float32(tok.Spacing20)),
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing8)),
				s.NoShrink(true),
			).Children(func() {
				kit.IconBox(tok, lucide.FlaskConical(), tok.Accent)
				ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				if w.PantryID != "" {
					if curItem, ok := findPantryItemByID(w.Pantry.Items, w.PantryID); ok {
						draftItem, draftMeta := w.draftPantryBadgeItemAndMeta(curItem)
						effKey, effLbl := pantryEffectiveStatusKey(draftItem, draftMeta, w.pantryAsOfTime())
						kit.Badge(effLbl, detailStatusTone(effKey))
					} else {
						kit.Badge("在库试剂", components.BadgeNeutral)
					}
				} else {
					kit.Badge("新试剂上架", components.BadgeAccent)
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider), s.NoShrink(true))

			// Scrollable body clamped to viewport-safe dialog MaxHeight with clip so scrolled hits never leak to backdrop
			bodyBottomPad := float32(tok.Spacing16)
			if w.pantryDateOpen != nil && w.pantryDateOpen["pantry-restock-by-date"] {
				bodyBottomPad = t.Space(12)
			}
			dlgScroll := ui.ScrollView().Key("pantry-dlg-scroll").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
			if sz.Height > 0 {
				dlgScroll.Style(s.Dynamic(func() s.Attr {
					chromeH := baseChromeH
					if dirtySig.Get() {
						chromeH += float32(tok.Spacing48)
					}
					return s.MaxHeight(max(float32(tok.Spacing48)*3, dlgMaxH-chromeH))
				}))
			} else {
				dlgScroll.Style(s.MaxHeight(scrollMaxH))
			}
			dlgScroll.Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Padding(float32(tok.Spacing16), float32(tok.Spacing20), bodyBottomPad, float32(tok.Spacing20)),
					s.Gap(float32(tok.Spacing16)),
				).Children(func() {
					// 1. Hero Continuity Row: recessed sticker pedestal + essential identity inputs
					if w.pantryDraftMeta.QtyUnit == "" {
						w.pantryDraftMeta.QtyUnit = "mL"
					}
					if w.pantryDispenseUnit == "" {
						w.pantryDispenseUnit = firstNonEmptyStr(w.pantryDraftMeta.QtyUnit, "mL")
					}
					p5 := w.pantryS5()
					isBio := w.pantryDraftMeta.ItemType == "biosample"
					ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing16)), s.Align(s.Start)).Children(func() {
						// Left recessed sticker pedestal (calm RecessedWell surface, zero gradient, zero extra border)
						pedestal := ui.Column().Style(
							s.Width(float32(tok.Spacing48)*3.1),
							s.Padding(float32(tok.Spacing12)),
							s.Radius(float32(tok.PanelRadius)),
							s.Background(tok.RecessedWell),
							s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: tok.InsetShadow, Inset: true}),
							s.Align(s.Center),
							s.Gap(float32(tok.Spacing8)),
						)
						pedestal.Children(func() {
							vesselSig := w.pantryVesselSignal()
							customImg := w.loadCustomStickerImage(w.pantryDraftMeta.CustomStickerRel)
							ui.DynamicOn(vesselSig.Get, func(vidStr string) {
								vid := labsticker.VesselID(vidStr)
								labsticker.RenderSticker(vid, customImg, labsticker.StickerOptions{
									TargetHeightDIP: 84,
									BorderDIP:       4.5,
									Exhausted:       w.pantryStatusIdx == 2,
								})
								if spec, ok := labsticker.Lookup(vid); ok {
									ui.Text(spec.Title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
								}
							})
							btnLabel := "更换器皿贴纸"
							if w.pantryPickerOpen {
								btnLabel = "收起贴纸库"
							}
							components.Button(btnLabel, components.ButtonSecondary).Key("pantry-sticker-toggle").OnClick(func() {
								w.pantryPickerOpen = !w.pantryPickerOpen
								w.Invalidate()
							})
						})
						pedestal.OnFileDrop(func(files []string) {
							if len(files) > 0 {
								if err := w.SetDraftCustomSticker(files[0]); err != nil {
									w.pantryDialogErr = err.Error()
								}
								w.Invalidate()
							}
						})

						// Right structured identity + stock fields (UI-12: Dual-mode Reagent vs Biosample/Cell/Strain)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(2))).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								ui.Text("条目类型").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								ui.Row().Style(s.Padding(float32(tok.Spacing4)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.RecessedWell), s.Gap(float32(tok.Spacing4))).Children(func() {
									for _, opt := range []struct{ key, lbl string }{
										{"reagent", "试剂 / 耗材"},
										{"biosample", "生物样本（细胞 / 菌株 / 质粒）"},
									} {
										opt := opt
										active := (opt.key == "biosample") == isBio
										bg, fg := s.Transparent, tok.TextMuted
										if active {
											bg, fg = tok.Surface, tok.Text
										}
										btn := ui.ButtonBase().Key("pantry-type-"+opt.key).Label(opt.lbl).
											Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(tok.InnerControlRadius(tok.Spacing4)), s.Background(bg)).
											OnClick(func() {
												w.pantryDraftMeta.ItemType = opt.key
												if opt.key == "biosample" && w.pantryDraftMeta.SampleKind == "" {
													w.pantryDraftMeta.SampleKind = "细胞株"
												}
												w.Invalidate()
											})
										btn.Children(func() {
											txt := ui.Text(opt.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
											if active {
												txt.Style(s.FontWeight(s.Semibold))
											}
										})
									}
								})
							})

							ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.End)).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
									nameLbl := "试剂 / 耗材名称 *"
									namePH := "例如：SYBR Green Premix Ex Taq (2×)"
									if isBio {
										nameLbl = "细胞株 / 菌株 / 样本名称 *"
										namePH = "例如：HUVEC / S. aureus ATCC 25923 / pEGFP-N1"
									}
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(t.Space(1))).Children(func() {
										ui.Text(nameLbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
										w.renderPantryLookupTrailingChip(tok, "name")
									})
									nameInputEl = w.pantryTextBoxWithSniff("pantry-name", "name", &w.PantryName, components.TextBoxOptions{Placeholder: namePH}, func() {
										if w.PantryID == "" && !w.pantryVesselUserPicked && w.pantryDraftMeta.CustomStickerRel == "" {
											w.setDraftVesselID(SuggestPantryVesselID(w.PantryName, w.PantryLocation, w.pantryDraftMeta.VolumeNote))
										}
									})
									if w.pantryNeedInitialFocus {
										w.pantryNeedInitialFocus = false
										nameInputEl.AutoFocus(ui.FocusOptions{PreventScroll: true})
									}
								})
								if !isBio {
									ui.Column().Style(s.Gap(t.Space(1))).Children(func() {
										ui.Text("在库状态").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										// NOTE: Do NOT use components.Tabs inside components.Dialog — Onevra's
										// Tabs.Draw captures a frame-local ui.Element for slideBehind(), which
										// panics ("element from pass N used in pass M") during Dialog's exit transition.
										ui.Row().Style(s.Padding(float32(tok.Spacing4)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.RecessedWell), s.Gap(float32(tok.Spacing4))).Children(func() {
											for idx, lbl := range []string{"未开封", "已开封", "已用尽"} {
												idx, lbl := idx, lbl
												active := w.pantryStatusIdx == idx
												bg, fg := s.Transparent, tok.TextMuted
												if active {
													bg, fg = tok.Surface, tok.Text
												}
												seg := ui.ButtonBase().Key(fmt.Sprintf("pantry-status-%d", idx)).Label(lbl).
													Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(tok.InnerControlRadius(tok.Spacing4)), s.Background(bg)).
													OnClick(func() { w.pantryStatusIdx = idx; w.Invalidate() })
												seg.Children(func() {
													txt := ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
													if active {
														txt.Style(s.FontWeight(s.Semibold))
													}
												})
											}
										})
									})
								} else {
									ui.Column().Style(s.Gap(t.Space(1))).Children(func() {
										ui.Text("样本类别").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										ui.Row().Style(s.Padding(float32(tok.Spacing4)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.RecessedWell), s.Gap(float32(tok.Spacing4))).Children(func() {
											for _, sk := range []string{"细胞株", "菌株", "质粒", "组织"} {
												sk := sk
												active := w.pantryDraftMeta.SampleKind == sk
												bg, fg := s.Transparent, tok.TextMuted
												if active {
													bg, fg = tok.Surface, tok.Text
												}
												seg := ui.ButtonBase().Key("pantry-sk-"+sk).Label(sk).
													Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(tok.InnerControlRadius(tok.Spacing4)), s.Background(bg)).
													OnClick(func() { w.pantryDraftMeta.SampleKind = sk; w.Invalidate() })
												seg.Children(func() {
													txt := ui.Text(sk).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
													if active {
														txt.Style(s.FontWeight(s.Semibold))
													}
												})
											}
										})
									})
								}
							})
							if !isBio {
								w.renderPantryLookupDiffCardIfAnchored(tok, "name")
								// Essential core field #3 (desktop): clearly separated 余量数值 + 单位
								ui.Row().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12)), s.Align(s.End)).Children(func() {
									renderPantryQtyAndUnitFields(w, tok, "rg-rem-qty-core", "余量数值", "pantry-qty-unit-core", false)
								})
							} else {
								w.renderPantryLookupDiffCardIfAnchored(tok, "name")
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(t.Space(2))).Children(func() {
									ui.Column().Style(s.Width(float32(tok.Spacing48)*1.8), s.Gap(t.Space(1))).Children(func() {
										ui.Text("代次 (Passage)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										bindPantryTextBox(w, "pantry-passage", &w.pantryDraftMeta.Passage, components.TextBoxOptions{Placeholder: "如 P4 / 原代"})
									})
									ui.Column().Style(s.Grow(1), s.MinWidth(float32(tok.Spacing48)*2.8), s.Gap(t.Space(1))).Children(func() {
										ui.Text("冻存液 / 保护体系").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										bindPantryTextBox(w, "pantry-cryomed", &w.pantryDraftMeta.CryoMedium, components.TextBoxOptions{Placeholder: "如 90% FBS + 10% DMSO"})
									})
									ui.Column().Style(s.Grow(1), s.MinWidth(float32(tok.Spacing48)*2.6), s.Gap(t.Space(1))).Children(func() {
										ui.Text("浓度 / 细胞数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										bindPantryTextBox(w, "pantry-conc", &w.pantryDraftMeta.Concentration, components.TextBoxOptions{Placeholder: "如 1×10⁶ cells/mL"})
									})
									ui.Column().Style(s.Grow(1), s.MinWidth(float32(tok.Spacing48)*2.8), s.Gap(t.Space(1))).Children(func() {
										ui.Text("冻存人 / 来源").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										bindPantryTextBox(w, "pantry-op", &w.pantryDraftMeta.Operator, components.TextBoxOptions{Placeholder: "如 小林 / ATCC"})
									})
								})
							}
						})
					})

					renderLinkedExperimentsCard(tok, "pantry-linked-"+w.PantryID, w.pantryLinkedDocs(), func(relPath, docTitle string) {
						w.PantryDialogOpen = false
						openSig.Set(false)
						if w.Callbacks.OnOpenLinkedDoc != nil {
							w.Callbacks.OnOpenLinkedDoc(relPath, docTitle)
						}
						w.Invalidate()
					})

					// 2. Collapsible 12-vessel BioRender sticker picker & custom image import
					if w.pantryPickerOpen {
						ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.RecessedWell), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								ui.Text("选择容器样式").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
								ui.Spacer()
								components.Button("上传自定义图片", components.ButtonSecondary).OnClick(func() {
									if w.Callbacks.PickStickerImage != nil {
										if p, err := w.Callbacks.PickStickerImage(); err == nil && p != "" {
											if err := w.SetDraftCustomSticker(p); err != nil {
												w.pantryDialogErr = err.Error()
											}
										}
										w.Invalidate()
									}
								})
							})
							specs := labsticker.AllVessels()
							const cols = 6
							for start := 0; start < len(specs); start += cols {
								end := min(start+cols, len(specs))
								ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
									for _, spec := range specs[start:end] {
										spec := spec
										chosen := w.pantryDraftMeta.CustomStickerRel == "" && w.pantryDraftMeta.VesselID == spec.ID
										bg := tok.Surface
										fg := tok.TextMuted
										if chosen {
											bg = tok.AccentSoftBg
											fg = tok.Text
										}
										tile := ui.ButtonBase().Key("pick-vessel-"+string(spec.ID)).Label("选用 "+spec.Title).
											Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(float32(tok.Spacing4)), s.Radius(float32(tok.ControlRadius)), s.Background(bg)).
											OnClick(func() {
												w.SelectDraftVessel(spec.ID)
												w.Invalidate()
											})
										tile.Children(func() {
											ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(0))).Children(func() {
												labsticker.RenderSticker(spec.ID, nil, labsticker.StickerOptions{
													TargetHeightDIP: 42,
													BorderDIP:       3.0,
												})
												titleEl := ui.Text(spec.Title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
												if chosen {
													titleEl.Style(s.FontWeight(s.Semibold))
												}
											})
										})
									}
								})
							}
						})
					}

					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))

					// 3. Storage Location & Dates
					// UI-13: When already placed inside a storage box (e.g. -80°C freezer box),
					// hide the redundant manual "存放柜层" & freezer quick-picker to avoid confusion.
					w.EnsurePantryBoxesLoaded()
					activeBox, placedInBox := w.FindPantryBox(w.pantryDraftMeta.BoxID)
					if placedInBox {
						w.PantryLocation = formatBoxItemLocation(activeBox, w.pantryDraftMeta.BoxSlot)
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							secTitle := "存放位置与效期记录"
							if placedInBox {
								secTitle = "盒内定位与效期记录"
							}
							ui.Text(secTitle).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
							ui.Spacer()
							if placedInBox {
								spotSlot := NormalizeBoxSlot(firstNonEmptyStr(w.pantryDraftMeta.BoxSlot, "A1"))
								if slots := ItemBoxSlots(w.pantryDraftMeta); len(slots) > 0 {
									spotSlot = slots[0]
								}
								components.Badge(fmt.Sprintf("%s · %s · 孔位 %s", ZoneDisplayPrefix(activeBox.ZoneKey), activeBox.Name, firstNonEmptyStr(w.pantryDraftMeta.BoxSlot, "未选")), components.BadgeAccent)
								components.Button("定位冻存盒", components.ButtonSecondary).Key("pantry-locate-box").Style(s.NoShrink(true)).OnClick(func() {
									w.ActivateBoxSpotlight(activeBox.ID, spotSlot, w.PantryName)
								})
								components.Button("移出收纳盒", components.ButtonGhost).Key("pantry-detach-box").Style(s.NoShrink(true)).OnClick(func() {
									w.pantryDraftMeta.BoxID = ""
									w.pantryDraftMeta.BoxSlot = ""
									w.pantryDraftMeta.BoxSlots = nil
									w.PantryLocation = zonePresetLocation(activeBox.ZoneKey)
									w.pantryLocationUserEdited = true
									w.Invalidate()
								})
							}
						})
						// Always show temperature-zone quick-picker so switching zone cleanly detaches any incompatible cryo box
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(1))).Children(func() {
							curZoneKey := ""
							if placedInBox {
								curZoneKey = activeBox.ZoneKey
							} else if strings.TrimSpace(w.PantryLocation) != "" {
								curZoneKey, _, _ = pantryZoneCategory(w.PantryLocation)
							}
							for _, zp := range []struct {
								zoneKey string
								preset  string
							}{
								{"-196", "-196°C 液氮"},
								{"-80", "-80°C"},
								{"-20", "-20°C 酶盒"},
								{"4C", "4°C 冷藏架"},
								{"ambient", "常温避光"},
							} {
								zp := zp
								variant := components.ButtonGhost
								if curZoneKey == zp.zoneKey {
									variant = components.ButtonSecondary
								}
								components.Button(zp.preset, variant).Key("pantry-zone-btn-" + zp.zoneKey).Style(s.NoShrink(true)).OnClick(func() {
									w.SetPantryDraftZone(zp.zoneKey)
								})
							}
						})
						if !placedInBox {
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(t.Space(2))).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(float32(tok.Spacing48)*4), s.Gap(t.Space(1))).Children(func() {
									ui.Text("存放柜层").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									locSig := w.pool().String("pantry-location", &w.PantryLocation)
									locBox := components.TextBox(locSig, components.TextBoxOptions{
										Placeholder: "点击上方温区或填写位置（留空归常温避光）",
									})
									locBox.Key("pantry-location")
									guardTextInputIME(locBox)
									locBox.OnChange(func() {
										if ui.Untrack(locBox.Composing) {
											return
										}
										w.pantryLookup.mu.Lock()
										suppressed := w.pantryLookup.suppressSniff
										w.pantryLookup.mu.Unlock()
										w.PantryLocation = locSig.Peek()
										if !suppressed {
											w.pantryLocationUserEdited = true
										}
									})
								})
							})
						}
						if msg, warn := w.draftCabinetCompatibilityNotice(); warn {
							ui.Box().Key("pantry-cabinet-compat-notice").Style(s.Width(s.Fill)).Children(func() {
								labguide.RenderNoticeInline(tok, msg)
							})
						}

						// Optional nested Box / Rack & Slot placement row
						if len(w.PantryBoxes) > 0 {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(t.Space(2))).Children(func() {
								ui.Column().Style(s.Grow(2), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
									ui.Text("放入收纳盒 / 离心管架（可选）").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									boxOpts := []components.SelectOption[string]{{Value: "", Label: "独立摆放（不放入盒子）"}}
									for _, bx := range w.PantryBoxes {
										boxOpts = append(boxOpts, components.SelectOption[string]{
											Value: bx.ID,
											Label: fmt.Sprintf("%s · %s (%d×%d)", ZoneDisplayPrefix(bx.ZoneKey), bx.Name, bx.Rows, bx.Cols),
										})
									}
									boxSig := w.pool().String("pantry-draft-box-id", &w.pantryDraftMeta.BoxID)
									firstBoxWatch := true
									ui.Watch(boxSig.Get, func(cur, prev string) {
										if firstBoxWatch {
											firstBoxWatch = false
											return
										}
										if cur == prev {
											return
										}
										if cur == "" {
											w.pantryDraftMeta.BoxID = ""
											w.pantryDraftMeta.BoxSlot = ""
											w.pantryDraftMeta.BoxSlots = nil
										} else if bx, ok := w.FindPantryBox(cur); ok {
											w.pantryDraftMeta.BoxID = bx.ID
											if w.pantryDraftMeta.BoxSlot == "" {
												w.pantryDraftMeta.BoxSlot = w.FirstEmptyBoxSlot(bx)
											}
											w.PantryLocation = formatBoxItemLocation(bx, w.pantryDraftMeta.BoxSlot)
										}
										w.Invalidate()
									})
									components.Select(boxSig, boxOpts, "放入收纳盒 / 离心管架").Style(s.Width(s.Fill))
								})
								if bx, ok := w.FindPantryBox(w.pantryDraftMeta.BoxID); ok {
									ui.Column().Style(s.Width(float32(tok.Spacing48)*2.0), s.Gap(t.Space(1))).Children(func() {
										ui.Text("盒内孔位").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										bindPantryTextBox(w, "pantry-draft-boxslot", &w.pantryDraftMeta.BoxSlot, components.TextBoxOptions{Placeholder: "如 C2"})
									})
									components.Button("选空位", components.ButtonSecondary).OnClick(func() {
										if free := w.FirstEmptyBoxSlot(bx); free != "" {
											w.pantryDraftMeta.BoxSlot = free
											w.PantryLocation = formatBoxItemLocation(bx, free)
										}
										w.Invalidate()
									})
								}
							})
						}
					})

					if w.pantryDraftMeta.QtyUnit == "" {
						w.pantryDraftMeta.QtyUnit = "mL"
					}
					if w.pantryDispenseUnit == "" {
						w.pantryDispenseUnit = firstNonEmptyStr(w.pantryDraftMeta.QtyUnit, "mL")
					}
					dispUnitOpts := ensureDispenseUnitInFamily(w, w.pantryDraftMeta.QtyUnit)

					renderDispenseRow := func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							ui.Box().Style(s.Width(float32(tok.Spacing48) * 2.0)).Children(func() {
								bindPantryTextBox(w, "pantry-dispense-qty", &w.pantryDispenseStr, components.TextBoxOptions{Placeholder: "领用量"})
							})
							ui.Row().Style(s.Padding(float32(tok.Spacing4)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.RecessedWell), s.Gap(float32(tok.Spacing4))).Children(func() {
								for _, unitOpt := range dispUnitOpts {
									unitOpt := unitOpt
									active := samePhysicalUnit(w.pantryDispenseUnit, unitOpt)
									bg, fg := s.Transparent, tok.TextMuted
									if active {
										bg, fg = tok.Surface, tok.Text
									}
									uBtn := ui.ButtonBase().Key("pantry-disp-unit-"+unitOpt).Label("领用单位 "+unitOpt).
										Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(tok.InnerControlRadius(tok.Spacing4)), s.Background(bg)).
										OnClick(func() {
											w.pantryDispenseUnit = unitOpt
											w.Invalidate()
										})
									uBtn.Children(func() {
										ut := ui.Text(unitOpt).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
										if active {
											ut.Style(s.FontWeight(s.Semibold))
										}
									})
								}
							})
							components.Button("领用", components.ButtonSecondary).Key("pantry-disp-apply").OnClick(func() {
								if !w.allowQuickAction("pantry-disp-apply:" + w.PantryID) {
									return
								}
								_ = w.ApplyCustomPantryDispense()
							})
							components.Button("- 记领用 1 份", components.ButtonGhost).Key("pantry-tx-out-1").OnClick(func() {
								if !w.allowQuickAction("pantry-tx-out-1:" + w.PantryID) {
									return
								}
								w.applyDraftStockTx(reagent.TxOut, -1, "实验领用")
								w.Invalidate()
							})
							components.Button("+ 记入库 5 份", components.ButtonGhost).Key("pantry-tx-in-5").OnClick(func() {
								if !w.allowQuickAction("pantry-tx-in-5:" + w.PantryID) {
									return
								}
								w.applyDraftStockTx(reagent.TxIn, 5, "采购入库")
								w.Invalidate()
							})
							if len(w.pantryDraftMeta.StockLedger) > 0 {
								last := w.pantryDraftMeta.StockLedger[len(w.pantryDraftMeta.StockLedger)-1]
								absDelta := last.Delta
								if absDelta < 0 {
									absDelta = -absDelta
								}
								sign := "+"
								if last.Kind == reagent.TxOut {
									sign = "-"
								}
								ui.Textf("最近流水：%s %s%.1f %s（%s）",
									reagent.TxKindLabel(last.Kind), sign, absDelta, normalizeDisplayMicroUnits(last.Unit), last.DateYMD).
									Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
							}
						})
					}

					if w.PantryID != "" {
						ui.Column().Key("pantry-quick-dispense-card").Style(
							s.Width(s.Fill),
							s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.Elevated),
							s.BorderWidth(1),
							s.BorderColor(tok.BorderSubtle),
							s.Gap(float32(tok.Spacing4)),
						).Children(func() {
							renderPantryStockMeterState(tok, w.pantryDraftMeta.RemainingQty, w.pantryDraftMeta.LowStockThreshold, w.pantryDraftMeta.QtyUnit, len(w.pantryDraftMeta.StockLedger) > 0, w.pantryStatusIdx == 2)
							renderDispenseRow()
						})
					}

					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))

					moreIcon := lucide.ChevronRight()
					if p5.moreComplianceOpen {
						moreIcon = lucide.ChevronDown()
					}
					ui.ButtonBase().Key("pantry-more-fields-toggle").Label("更多合规字段").
						Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Align(s.Center), s.Justify(s.Start), s.Gap(float32(tok.Spacing4))).
						OnClick(func() {
							p5.moreComplianceOpen = !p5.moreComplianceOpen
							w.Invalidate()
						}).
						Children(func() {
							ui.Icon(moreIcon).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.TextMuted))
							ui.Text("更多合规字段").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
						})

					if p5.moreComplianceOpen {
						// 4a. Compliance Dates row (immediately below disclosure toggle)
						purchaseDateLabel := "购入日期"
						if isHarvestedTissueTube(w.PantryID, w.pantryDraftMeta) {
							purchaseDateLabel = "取材日期"
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(t.Space(2))).Children(func() {
								ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(float32(tok.Spacing48)*3.3), s.Gap(t.Space(1))).Children(func() {
									ui.Text(purchaseDateLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									renderPantryDateInput(w, tok, "pantry-purchased-date", purchaseDateLabel, &w.PantryPurchasedOn, func() {
										w.SyncPantryExpiresOnFromShelfLife()
									})
								})
								ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(float32(tok.Spacing48)*3.3), s.Gap(t.Space(1))).Children(func() {
									ui.Text("开封日期").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									renderPantryDateInput(w, tok, "pantry-opened-date", "开封日期", &w.PantryOpenedOn, nil)
								})
								ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(float32(tok.Spacing48)*3.3), s.Gap(t.Space(1))).Children(func() {
									ui.Text("到期日 (EXP)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									renderPantryDateInput(w, tok, "pantry-expires-date", "到期日 (EXP)", &w.pantryExpiresOn, func() {
										w.SyncPantryShelfLifeFromExpiresOn()
									})
								})
							})
							if hasContradictoryPantryDates(w.PantryPurchasedOn, w.pantryExpiresOn) {
								ui.Row().Key("pantry-date-order-warn").Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.WarningBg), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Text("购入日期晚于到期日，请核对").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
								})
							}
							renderPantryInlineCalendarIfOpen(w, tok, "pantry-purchased-date", purchaseDateLabel, &w.PantryPurchasedOn, func() {
								w.SyncPantryExpiresOnFromShelfLife()
							})
							renderPantryInlineCalendarIfOpen(w, tok, "pantry-opened-date", "开封日期", &w.PantryOpenedOn, nil)
							renderPantryInlineCalendarIfOpen(w, tok, "pantry-expires-date", "到期日 (EXP)", &w.pantryExpiresOn, func() {
								w.SyncPantryShelfLifeFromExpiresOn()
							})
						})

						// 4b. Manuals / Datasheets Upload + Vendor Product URL
						ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								kit.IconBox(tok, lucide.FileText(), tok.Accent)
								ui.Text("说明书与产品网址").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text))
								ui.Spacer()
								if len(w.pantryDraftMeta.Manuals) > 0 {
									components.Badge(fmt.Sprintf("%d 份文档", len(w.pantryDraftMeta.Manuals)), components.BadgeAccent)
								}
							})

							// Vendor / Catalog URL row
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
									w.pantryTextBoxWithSniff("pantry-product-url", "url", &w.pantryDraftMeta.ProductURL, components.TextBoxOptions{
										Placeholder: "官网产品页 / 说明书链接（https://...）",
									}, func() {
										w.Invalidate()
									})
								})
								w.renderPantryLookupTrailingChip(tok, "url")
								if host := extractURLHost(w.pantryDraftMeta.ProductURL); host != "" {
									components.Badge(host, components.BadgeNeutral)
								}
								components.Button("打开网页", components.ButtonSecondary).OnClick(func() {
									_ = w.ValidateAndOpenProductURL(w.pantryDraftMeta.ProductURL)
									w.Invalidate()
								})
							})
							w.renderPantryLookupDiffCardIfAnchored(tok, "url")

							// Manual / COA / SDS upload dropzone + file list
							dropBox := ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.RecessedWell), s.Gap(float32(tok.Spacing8)))
							dropBox.Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
									kit.IconBox(tok, lucide.Upload(), tok.TextMuted)
									ui.Text("拖入或选择试剂说明书、COA 质检单、SDS (PDF / 图片 / Word)").
										Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
									components.Button("上传说明书", components.ButtonSecondary).OnClick(func() {
										if w.Callbacks.PickManualFiles != nil {
											if paths, err := w.Callbacks.PickManualFiles(); err == nil && len(paths) > 0 {
												_ = w.AttachManualFiles(paths)
											}
											w.Invalidate()
										}
									})
								})
								for _, manual := range w.pantryDraftMeta.Manuals {
									manual := manual
									ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(tok.InnerPanelRadius(tok.Spacing4)), s.Background(tok.Surface), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
										kit.IconBox(tok, lucide.FileText(), tok.Accent)
										ui.Text(manual.FileName).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Medium), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
										if manual.SizeBytes > 0 {
											ui.Text(formatByteSize(manual.SizeBytes)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
										}
										components.Button("查阅", components.ButtonGhost).OnClick(func() {
											_ = w.OpenManualFile(manual)
											w.Invalidate()
										})
										components.IconButton(lucide.Trash(), "移除说明书", components.ButtonGhost).OnClick(func() {
											w.RemoveManualFile(manual.ID)
											w.Invalidate()
										})
									})
								}
							})
							dropBox.OnFileDrop(func(dropped []string) {
								if len(dropped) > 0 {
									_ = w.AttachManualFiles(dropped)
									w.Invalidate()
								}
							})
						})

						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))

						// 4c. Vendor, Catalog #, Lot #, Volume Note & Shelf-Life Days
						if !isBio {
							ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
										ui.Text("供应商 (Vendor)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
										bindPantryTextBox(w, "pantry-vendor", &w.pantryDraftMeta.Vendor, components.TextBoxOptions{Placeholder: "如 EFL / Sigma / CST"})
									})
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(t.Space(1))).Children(func() {
											ui.Text("货号 (Catalog #)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
											w.renderPantryLookupTrailingChip(tok, "catalog")
										})
										w.pantryTextBoxWithSniff("pantry-catalog", "catalog", &w.pantryDraftMeta.CatalogNo, components.TextBoxOptions{Placeholder: "如 Takara RR820A"}, nil)
									})
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
										ui.Text("批次号 (Lot #)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										bindPantryTextBox(w, "pantry-lot", &w.pantryDraftMeta.LotNo, components.TextBoxOptions{Placeholder: "如 AJF1042A"})
									})
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
										ui.Text("货架标签说明").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										volBox := bindPantryTextBox(w, "pantry-volnote", &w.pantryDraftMeta.VolumeNote, components.TextBoxOptions{Placeholder: "如 2 mL · 余 40%"})
										volBox.OnChange(func() {
											if ui.Untrack(volBox.Composing) {
												return
											}
											if w.PantryID == "" && !w.pantryVesselUserPicked && w.pantryDraftMeta.CustomStickerRel == "" {
												w.setDraftVesselID(SuggestPantryVesselID(w.PantryName, w.PantryLocation, w.pantryDraftMeta.VolumeNote))
											}
										})
									})
								})
								w.renderPantryLookupDiffCardIfAnchored(tok, "catalog")
							})
						}
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(t.Space(2))).Children(func() {
							ui.Column().Style(s.Width(float32(tok.Spacing48)*2.4), s.Gap(t.Space(1))).Children(func() {
								ui.Text("保质期(天)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								slSig := w.pool().String("pantry-shelflife", &w.PantryShelfLifeDays)
								slBox := components.TextBox(slSig, components.TextBoxOptions{Placeholder: "365"})
								slBox.Key("pantry-shelflife")
								guardTextInputIME(slBox)
								slBox.OnChange(func() {
									if ui.Untrack(slBox.Composing) {
										return
									}
									w.PantryShelfLifeDays = slSig.Peek()
									prevExp := w.pantryExpiresOn
									w.SyncPantryExpiresOnFromShelfLife()
									if w.pantryExpiresOn != prevExp {
										w.Invalidate()
									}
								})
							})
							ui.Column().Style(s.Width(float32(tok.Spacing48)*2.4), s.Gap(t.Space(1))).Children(func() {
								ui.Text("开封后(天)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								bindPantryTextBox(w, "pantry-opened-shelflife", &w.pantryOpenedDaysStr, components.TextBoxOptions{Placeholder: "如 14"})
							})
						})

						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))

						// 5. Reagent Engine: Low-Stock Threshold, Restock Date & Ledger Transactions (no duplicate 余量数值/单位 for reagents)
						ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								kit.IconBox(tok, lucide.Gauge(), tok.Accent)
								ui.Text("库存预警线、计划补货与领用流水").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
								if w.PantryID == "" && w.pantryDraftMeta.LowStockThreshold > 0 && w.pantryDraftMeta.RemainingQty <= w.pantryDraftMeta.LowStockThreshold {
									kit.Badge("低库存预警", components.BadgeWarning)
								}
							})
							if w.PantryID == "" {
								renderPantryStockMeterState(tok, w.pantryDraftMeta.RemainingQty, w.pantryDraftMeta.LowStockThreshold, w.pantryDraftMeta.QtyUnit, len(w.pantryDraftMeta.StockLedger) > 0, w.pantryStatusIdx == 2)
							}
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.End), s.Gap(float32(tok.Spacing12))).Children(func() {
								if isBio {
									renderPantryQtyAndUnitFields(w, tok, "rg-rem-qty", "余量数值", "pantry-qty-unit", false)
								}
								ui.Column().Style(s.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Text("低库存警戒线").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
									kit.ScrubNumber("rg-low-thr", tok, &w.pantryDraftMeta.LowStockThreshold, kit.ScrubOptions{
										Unit: normalizeDisplayMicroUnits(w.pantryDraftMeta.QtyUnit), Min: 0, Max: 10000, Step: 0.5, Decimals: 1, Width: float32(tok.Spacing48) * 2.6,
									})
								})
								ui.Column().Style(s.Width(float32(tok.Spacing48)*2.9), s.Gap(float32(tok.Spacing4))).Children(func() {
									ui.Text("计划补货 (日历)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
									renderPantryDateInput(w, tok, "pantry-restock-by-date", "计划补货日期", &w.pantryDraftMeta.RestockBy, nil)
								})
							})
							renderPantryInlineCalendarIfOpen(w, tok, "pantry-restock-by-date", "计划补货日期", &w.pantryDraftMeta.RestockBy, nil)
							if w.PantryID == "" {
								renderDispenseRow()
							}
						})

						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))

						// 6. Notes
						ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing4))).Children(func() {
							ui.Text("配制与存放备注").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							bindPantryTextBox(w, "pantry-notes", &w.pantryDraftMeta.Notes, components.TextBoxOptions{
								Placeholder: "如分装体积、避免反复冻融、配制比例…",
							})
						})
					}
				})
			})

			if w.pantryDialogErr != "" {
				ui.Box().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing20)), s.NoShrink(true)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.DangerBg), s.Align(s.Center)).Children(func() {
						ui.Text(w.pantryDialogErr).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
					})
				})
			}

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider), s.NoShrink(true))

			// Footer action bar: 001 single Primary CTA + reactive dirty-form guard + batch onboarding + 009 inline delete Popconfirm
			ui.Show(dirtySig.Get, func() {
				ui.Box().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing20)), s.NoShrink(true)).Children(func() {
					ui.Row().Key("pantry-dirty-guard").Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.WarningBg), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						ui.Text("表单有未保存修改，确定放弃吗？").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.WarningText), s.Grow(1), s.MinWidth(0))
						discardBtn := components.Button("放弃修改", components.ButtonGhost).Key("pantry-dirty-discard").OnClick(func() {
							w.ForceClosePantryDialog()
							openSig.Set(false)
						})
						discardBtn.AutoFocus(ui.FocusOptions{FocusVisible: true, PreventScroll: true})
						components.Button("继续编辑", components.ButtonSecondary).Key("pantry-dirty-keep").OnClick(func() {
							w.setPantryDirtyConfirm(false)
							if nameInputEl != nil && nameInputEl.Valid() {
								nameInputEl.Focus(ui.FocusOptions{PreventScroll: true})
							}
						})
					})
				})
			})
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(float32(tok.Spacing12), float32(tok.Spacing20)),
				s.Align(s.Center),
				s.Gap(float32(tok.Spacing8)),
				s.NoShrink(true),
			).Children(func() {
				if w.PantryID != "" {
					if !w.pantryConfirmDel {
						components.Button("删除试剂", components.ButtonGhost).OnClick(func() {
							w.pantryConfirmDel = true
							w.Invalidate()
						})
					} else {
						ui.Text("确认从台账移除？").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
						components.Button("确认删除", components.ButtonSecondary).OnClick(func() {
							if it, ok := findPantryItemByID(w.Pantry.Items, w.PantryID); ok {
								w.DeletePantry(it)
							}
							w.ForceClosePantryDialog()
							openSig.Set(false)
						})
						components.Button("取消", components.ButtonGhost).Key("pantry-del-cancel").OnClick(func() {
							w.pantryConfirmDel = false
							w.Invalidate()
						})
					}
				}
				ui.Spacer()
				components.Button("取消", components.ButtonSecondary).Key("pantry-dlg-cancel").OnClick(func() {
					if w.RequestClosePantryDialog() {
						openSig.Set(false)
					}
				})
				if w.PantryID == "" {
					components.Button("保存并继续", components.ButtonSecondary).Key("pantry-dlg-save-next").OnClick(func() {
						_ = w.SavePantryDetailAndContinue()
					})
				}
				components.Button("保存试剂档案", components.ButtonPrimary).Key("pantry-dlg-save").OnClick(func() {
					_ = w.SavePantryDetail()
					if !w.PantryDialogOpen {
						openSig.Set(false)
					}
					w.Invalidate()
				})
			})
		})
	})
}

func (w *Workspace) renderMobilePantryQuickDeductPage(tok theme.Tokens, title string) {
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	sa := c.SafeArea().Peek()
	topSafe, rightSafe, bottomSafe, leftSafe := sa.Top, sa.Right, sa.Bottom, sa.Left
	p5 := w.pantryS5()
	item, foundItem := findPantryItemByID(w.Pantry.Items, w.PantryID)
	meta := w.pantryDraftMeta
	if foundItem {
		meta = w.MetaForPantryItem(item)
	}
	unit := firstNonEmptyStr(meta.QtyUnit, "mL")
	locText := strings.TrimSpace(firstNonEmptyStr(item.Location, w.PantryLocation))
	w.EnsurePantryBoxesLoaded()
	locatedBox, inCryoBox := w.FindPantryBox(meta.BoxID)
	if inCryoBox {
		locText = formatBoxItemLocation(locatedBox, meta.BoxSlot)
	}
	if locText == "" {
		locText = "常温避光"
	}
	dispName := firstNonEmptyStr(item.Name, w.PantryName, title)
	btnH := max(float32(tok.Spacing48), t.Space(12))

	// Adaptive glove-friendly deduct presets based on reagent unit (μL/mL/L, mg/g/kg, or count)
	presets := quickDeductPresetsForUnit(unit)
	dispUnitOpts := ensureDispenseUnitInFamily(w, unit)

	ui.Column().Key("mb-rg-quick-root").Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Canvas)).Modal().Children(func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			w.ForceClosePantryDialog()
		})
		// Minimal top navigation bar: Back | Title | Edit switch
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe),
			s.MinHeight(t.Space(12)+topSafe),
			s.Align(s.Center),
			s.Gap(t.Space(2)),
			s.Background(tok.Surface),
		).Children(func() {
			components.Button("← 返回", components.ButtonGhost).Key("mb-rg-quick-back").Style(s.MinHeight(t.Space(11)), s.NoShrink(true)).OnClick(func() {
				w.ForceClosePantryDialog()
			})
			ui.Text(dispName).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
			components.Button("编辑", components.ButtonSecondary).Key("mb-rg-edit-btn").Label("编辑").Style(s.MinHeight(t.Space(11)), s.NoShrink(true)).OnClick(func() {
				p5.mobileEditMode = true
				w.Invalidate()
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))

		ui.ScrollView().Key("mb-rg-quick-scroll").Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), s.Gap(t.Space(4))).Children(func() {
				// Clean Read-Only Reagent Identity & Location Card
				ui.Column().Key("mb-rg-readonly-card").Style(
					s.Width(s.Fill),
					s.Padding(t.Space(4)),
					s.Radius(float32(tok.PanelRadius)),
					s.Background(tok.Surface),
					s.BorderWidth(1),
					s.BorderColor(tok.Border),
					s.Gap(t.Space(3)),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(3))).Children(func() {
						customImg := w.loadCustomStickerImage(meta.CustomStickerRel)
						ui.Box().Style(
							s.Padding(float32(tok.Spacing8)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.RecessedWell),
							s.NoShrink(true),
						).Children(func() {
							labsticker.RenderSticker(meta.VesselID, customImg, labsticker.StickerOptions{
								TargetHeightDIP: 60,
								BorderDIP:       3.5,
								Exhausted:       w.pantryStatusIdx == 2,
							})
						})
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Start), s.Gap(t.Space(1))).Children(func() {
							ui.Text(dispName).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
							if inCryoBox {
								spotSlot := NormalizeBoxSlot(firstNonEmptyStr(meta.BoxSlot, "A1"))
								if slots := ItemBoxSlots(meta); len(slots) > 0 {
									spotSlot = slots[0]
								}
								locBtn := ui.ButtonBase().Key("mb-rg-locate-box-btn").Label("定位冻存盒 "+locText).
									Style(
										s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
										s.MinHeight(float32(tok.Spacing32)),
										s.Radius(float32(tok.ControlRadius)),
										s.Background(tok.RecessedWell),
										s.BorderWidth(1),
										s.BorderColor(tok.BorderSubtle),
										s.Align(s.Center),
										s.Gap(t.Space(1)),
										s.MaxWidth(s.Fill),
									).
									OnClick(func() {
										mygo.Haptics.Selection()
										w.ActivateBoxSpotlight(locatedBox.ID, spotSlot, dispName)
									})
								theme.ApplyTactilePress(locBtn)
								locBtn.Children(func() {
									ui.Icon(lucide.Crosshair()).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.Accent), s.NoShrink(true))
									ui.Text(locText).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Medium), s.TextColor(tok.Text), s.FontFeatures("tnum"), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
									ui.Icon(lucide.ChevronRight()).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.TextMuted), s.NoShrink(true))
								})
							} else {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(1))).Children(func() {
									ui.Icon(lucide.MapPin()).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.TextMuted), s.NoShrink(true))
									ui.Text(locText).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
								})
							}
							if foundItem {
								effKey, effLbl := pantryEffectiveStatusKey(item, meta, w.pantryAsOfTime())
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.Start)).Children(func() {
									kit.Badge(effLbl, detailStatusTone(effKey))
								})
							}
						})
					})

					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.HairlineDivider))

					// Big tabular remaining stock readout + full-width clean stock bar
					ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
						stTxt, stLvl := pantryStockStatus(meta.RemainingQty, meta.LowStockThreshold, len(meta.StockLedger) > 0, w.pantryStatusIdx == 2)
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Justify(s.SpaceBetween), s.Gap(t.Space(2))).Children(func() {
							stLabel := "当前余量"
							if stTxt != "" {
								stLabel = "当前余量 · " + stTxt
							}
							ui.Text(stLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							ui.Textf("%.1f %s", meta.RemainingQty, unit).
								Style(s.FontSize(float32(tok.TextPage)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true))
						})
						maxVal, _ := pantryStockMeterLevels(tok, meta.RemainingQty, meta.LowStockThreshold)
						frac := float32(0)
						if maxVal > 0 {
							frac = float32(meta.RemainingQty / maxVal)
						}
						if frac < 0 {
							frac = 0
						} else if frac > 1 {
							frac = 1
						}
						barCol := tok.Accent
						if stLvl == 3 {
							barCol = tok.Danger
						} else if stLvl == 2 {
							barCol = tok.Warning
						} else if stLvl == 1 {
							barCol = tok.Success
						}
						ui.Box().Style(
							s.Width(s.Fill),
							s.Height(float32(tok.Spacing8)),
							s.Radius(float32(tok.PillRadius)),
							s.Background(tok.RecessedWell),
							s.Overflow(s.Clip),
						).Children(func() {
							if frac > 0 {
								ui.Box().Style(
									s.Width(s.Percent(frac*100)),
									s.Height(s.Fill),
									s.Radius(float32(tok.PillRadius)),
									s.Background(barCol),
								)
							}
						})
					})
				})

				// Big Glove-Friendly Quick-Deduct Grid (>= 48px tall buttons)
				ui.Column().Key("mb-rg-quick-deduct-grid").Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
					ui.Text("快速扣减").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
					for i := 0; i < len(presets); i += 2 {
						ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
							for j := i; j < min(i+2, len(presets)); j++ {
								pr := presets[j]
								btn := ui.ButtonBase().Key("mb-rg-deduct-"+pr.Label).Label(pr.Label).
									Style(
										s.Grow(1),
										s.Basis(0),
										s.MinHeight(btnH),
										s.Radius(float32(tok.ControlRadius)),
										s.Background(tok.Surface),
										s.BorderWidth(1),
										s.BorderColor(tok.Border),
										s.Align(s.Center),
										s.Justify(s.Center),
									).
									OnClick(func() {
										if !w.allowQuickAction("mb-rg-deduct:" + w.PantryID + ":" + pr.Label) {
											return
										}
										mygo.Haptics.Selection()
										if err := w.QuickDispensePantryItem(w.PantryID, pr.Delta, pr.Unit, ""); err == nil {
											if cur, ok := w.PantryMeta[w.PantryID]; ok {
												w.pantryDraftMeta = clonePantryMeta(cur)
											}
										}
										w.Invalidate()
									})
								theme.ApplyTactilePress(btn)
								btn.Children(func() {
									ui.Text(pr.Label).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true))
								})
							}
						})
					}

					// Custom deduct toggle (>= 48px)
					customBtn := ui.ButtonBase().Key("mb-rg-custom-deduct-toggle").Label("自定义扣减").
						Style(
							s.Width(s.Fill),
							s.MinHeight(btnH),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.RecessedWell),
							s.BorderWidth(1),
							s.BorderColor(tok.Border),
							s.Align(s.Center),
							s.Justify(s.Center),
						).
						OnClick(func() {
							mygo.Haptics.Selection()
							p5.customDeductOpen = !p5.customDeductOpen
							w.Invalidate()
						})
					theme.ApplyTactilePress(customBtn)
					customBtn.Children(func() {
						ui.Text("自定义扣减").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.Text), s.SingleLine(true))
					})

					if p5.customDeductOpen {
						ui.Column().Key("mb-rg-custom-deduct-panel").Style(
							s.Width(s.Fill),
							s.Padding(t.Space(3)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.Surface),
							s.BorderWidth(1),
							s.BorderColor(tok.Border),
							s.Gap(t.Space(2)),
						).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
									bindPantryTextBox(w, "mb-rg-custom-deduct-qty", &w.pantryDispenseStr, components.TextBoxOptions{Placeholder: "输入扣减量"}).Style(s.Width(s.Fill), s.MinHeight(btnH))
								})
								if len(dispUnitOpts) > 1 {
									for _, uOpt := range dispUnitOpts {
										uOpt := uOpt
										active := samePhysicalUnit(w.pantryDispenseUnit, uOpt)
										bg, fg := tok.RecessedWell, tok.TextMuted
										if active {
											bg, fg = tok.SelectedRow, tok.Text
										}
										ui.ButtonBase().Key("mb-rg-cust-unit-"+uOpt).Label(uOpt).
											Style(s.MinHeight(btnH), s.Padding(0, float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).
											OnClick(func() {
												w.pantryDispenseUnit = uOpt
												w.Invalidate()
											}).
											Children(func() {
												ui.Text(uOpt).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true))
											})
									}
								} else if unit != "" {
									ui.Box().Style(s.MinHeight(btnH), s.Padding(0, float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.RecessedWell), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
										ui.Text(unit).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted), s.SingleLine(true))
									})
								}
							})
							components.Button("确认扣减", components.ButtonPrimary).Key("mb-rg-custom-deduct-confirm").Style(s.Width(s.Fill), s.MinHeight(btnH)).OnClick(func() {
								if !w.allowQuickAction("mb-rg-custom-deduct:" + w.PantryID) {
									return
								}
								amt, err := strconv.ParseFloat(strings.TrimSpace(w.pantryDispenseStr), 64)
								if err != nil || amt <= 0 {
									w.pantryDialogErr = "请输入大于 0 的扣减量"
									w.Invalidate()
									return
								}
								w.pantryDialogErr = ""
								if err := w.QuickDispensePantryItem(w.PantryID, -amt, w.pantryDispenseUnit, ""); err == nil {
									if cur, ok := w.PantryMeta[w.PantryID]; ok {
										w.pantryDraftMeta = clonePantryMeta(cur)
									}
									w.pantryDispenseStr = ""
									p5.customDeductOpen = false
								}
								w.Invalidate()
							})
						})
					}
				})

				if w.pantryDialogErr != "" {
					ui.Text(w.pantryDialogErr).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
				}

				// Compact read-only compliance summary (only non-empty values)
				var infoLines []string
				if vc := formatPantryVendorCatalogMeta(meta.Vendor, meta.CatalogNo); vc != "" {
					infoLines = append(infoLines, vc)
				}
				if meta.LotNo != "" {
					infoLines = append(infoLines, "批号 "+meta.LotNo)
				}
				if exp := firstNonEmptyStr(meta.ExpiresOn, item.ExpiresOn); exp != "" {
					infoLines = append(infoLines, "效期 "+exp)
				}
				if len(infoLines) > 0 {
					ui.Text(strings.Join(infoLines, " · ")).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
				}

				if len(meta.StockLedger) > 0 {
					last := meta.StockLedger[len(meta.StockLedger)-1]
					absD := last.Delta
					if absD < 0 {
						absD = -absD
					}
					ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.RecessedWell), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(t.Space(2))).Children(func() {
						ui.Text("最近记录").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.NoShrink(true))
						ui.Textf("%s %.1f %s · %s", reagent.TxKindLabel(last.Kind), absD, last.Unit, last.DateYMD).
							Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"))
					})
				}

				renderLinkedExperimentsCard(tok, "mb-rg-quick-linked-"+w.PantryID, w.pantryLinkedDocs(), func(relPath, docTitle string) {
					w.PantryDialogOpen = false
					if w.Callbacks.OnOpenLinkedDoc != nil {
						w.Callbacks.OnOpenLinkedDoc(relPath, docTitle)
					}
				})
			})
		})
	})
}

func (w *Workspace) renderMobilePantryDetailPage(tok theme.Tokens, title string) {
	p5 := w.pantryS5()
	if w.PantryID != "" && !p5.mobileEditMode {
		w.renderMobilePantryQuickDeductPage(tok, title)
		return
	}
	c := ui.Current()
	t := ui.Untrack(c.Theme)
	sa := c.SafeArea().Peek()
	topSafe, rightSafe, bottomSafe, leftSafe := sa.Top, sa.Right, sa.Bottom, sa.Left
	dirtySig := w.pantryDirtyConfirmSignal()
	vesselSig := w.pantryVesselSignal()
	var nameInputEl *ui.TextInputElement
	ui.Column().Key("mb-rg-root").Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Canvas)).Modal().Children(func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			if w.DismissPantryLookupDiff() {
				return
			}
			if dirtySig.Peek() {
				w.setPantryDirtyConfirm(false)
				if nameInputEl != nil && nameInputEl.Valid() {
					nameInputEl.Focus(ui.FocusOptions{PreventScroll: true})
				}
				return
			}
			_ = w.RequestClosePantryDialog()
		})
		// Full-Screen Form Navigation Bar: Cancel | Title | Primary Save
		ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), s.MinHeight(t.Space(12)+topSafe), s.Align(s.Center), s.Gap(t.Space(2)), s.Background(tok.Surface)).Children(func() {
			components.Button("取消", components.ButtonGhost).Key("mb-pantry-dlg-cancel").Style(s.MinHeight(t.Space(11)), s.NoShrink(true)).OnClick(func() {
				_ = w.RequestClosePantryDialog()
			})
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
			components.Button("保存试剂档案", components.ButtonPrimary).Key("mb-pantry-dlg-save").Style(s.MinHeight(t.Space(11)), s.NoShrink(true)).OnClick(func() {
				_ = w.SavePantryDetail()
				w.Invalidate()
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))

		// Sticky top action bar: primary 领用 action immediately visible on mobile without scrolling 2 screens
		if w.PantryID != "" {
			if w.pantryDraftMeta.QtyUnit == "" {
				w.pantryDraftMeta.QtyUnit = "mL"
			}
			if w.pantryDispenseUnit == "" {
				w.pantryDispenseUnit = firstNonEmptyStr(w.pantryDraftMeta.QtyUnit, "mL")
			}
			stTxt, stLvl := pantryStockStatus(w.pantryDraftMeta.RemainingQty, w.pantryDraftMeta.LowStockThreshold, len(w.pantryDraftMeta.StockLedger) > 0, w.pantryStatusIdx == 2)
			stockLabel := "未配置库存"
			stockColor := tok.TextMuted
			if stLvl > 0 {
				stockLabel = fmt.Sprintf("余量 %.1f %s · %s", w.pantryDraftMeta.RemainingQty, w.pantryDraftMeta.QtyUnit, stTxt)
				switch stLvl {
				case 1:
					stockColor = tok.Success
				case 2:
					stockColor = tok.WarningText
				case 3:
					stockColor = tok.DangerText
				}
			}
			ui.Column().Key("mb-rg-sticky-dispense").Style(s.Width(s.Fill), s.Padding(t.Space(2), t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), s.Background(tok.Surface), s.Gap(t.Space(2))).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
					ui.Text(stockLabel).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(stockColor), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
					dispLabel := "领用"
					if w.mobileDispenseOpen {
						dispLabel = "收起"
					}
					components.Button(dispLabel, components.ButtonPrimary).Key("mb-rg-sticky-disp-btn").Label(dispLabel).Style(s.MinHeight(t.Space(11)), s.Padding(0, float32(tok.Spacing16)), s.NoShrink(true)).OnClick(func() {
						w.mobileDispenseOpen = !w.mobileDispenseOpen
						w.Invalidate()
					})
				})
				if w.mobileDispenseOpen {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
						ui.Box().Style(s.Grow(1), s.MinWidth(float32(tok.Spacing48)*2.0)).Children(func() {
							bindPantryTextBox(w, "mb-pantry-dispense-qty", &w.pantryDispenseStr, components.TextBoxOptions{Placeholder: "领用量"}).Style(s.Width(s.Fill), s.MinHeight(t.Space(11)))
						})
						for _, unitOpt := range ensureDispenseUnitInFamily(w, w.pantryDraftMeta.QtyUnit) {
							unitOpt := unitOpt
							active := samePhysicalUnit(w.pantryDispenseUnit, unitOpt)
							variant := components.ButtonGhost
							if active {
								variant = components.ButtonSecondary
							}
							components.Button(unitOpt, variant).Key("mb-disp-unit-"+unitOpt).Style(s.MinHeight(t.Space(11)), s.NoShrink(true)).OnClick(func() {
								w.pantryDispenseUnit = unitOpt
								w.Invalidate()
							})
						}
						components.Button("确认领用", components.ButtonPrimary).Key("mb-disp-confirm").Style(s.MinHeight(t.Space(11)), s.NoShrink(true)).OnClick(func() {
							if !w.allowQuickAction("mb-disp-confirm:" + w.PantryID) {
								return
							}
							if err := w.ApplyCustomPantryDispense(); err == nil {
								w.mobileDispenseOpen = false
							}
						})
						components.Button("-1 份", components.ButtonSecondary).Key("mb-disp-quick-1").Style(s.MinHeight(t.Space(11)), s.NoShrink(true)).OnClick(func() {
							if !w.allowQuickAction("mb-disp-quick-1:" + w.PantryID) {
								return
							}
							w.applyDraftStockTx(reagent.TxOut, -1, "实验领用")
							w.Invalidate()
						})
					})
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2), t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), s.Background(tok.Surface), s.Align(s.Center), s.Justify(s.End), s.Gap(t.Space(2))).Children(func() {
				ui.Text("批量上架模式").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0))
				components.Button("保存并继续", components.ButtonSecondary).Key("mb-pantry-dlg-save-next").Style(s.MinHeight(t.Space(11)), s.NoShrink(true)).OnClick(func() {
					_ = w.SavePantryDetailAndContinue()
				})
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
		}
		ui.Show(dirtySig.Get, func() {
			ui.Row().Key("mb-pantry-dirty-guard").Style(s.Width(s.Fill), s.Padding(t.Space(2), t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), s.Background(tok.WarningBg), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
				ui.Text("表单有未保存修改，确定放弃吗？").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.WarningText), s.Grow(1), s.MinWidth(0))
				discardBtn := components.Button("放弃修改", components.ButtonGhost).Key("mb-pantry-dirty-discard").Style(s.MinHeight(t.Space(11))).OnClick(func() {
					w.ForceClosePantryDialog()
				})
				discardBtn.AutoFocus(ui.FocusOptions{FocusVisible: true, PreventScroll: true})
				components.Button("继续编辑", components.ButtonSecondary).Key("mb-pantry-dirty-keep").Style(s.MinHeight(t.Space(11))).OnClick(func() {
					w.setPantryDirtyConfirm(false)
					if nameInputEl != nil {
						nameInputEl.Focus()
					}
				})
			})
		})

		// Clipped Single-Column Scroll Body
		ui.ScrollView().Key("mb-rg-scroll").Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), s.Gap(t.Space(3))).Children(func() {
				isBio := w.pantryDraftMeta.ItemType == "biosample"
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
					ui.Icon(lucide.FlaskConical()).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.Accent))
					ui.Text("台账状态").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0))
					if w.PantryID != "" {
						if curItem, ok := findPantryItemByID(w.Pantry.Items, w.PantryID); ok {
							draftItem, draftMeta := w.draftPantryBadgeItemAndMeta(curItem)
							effKey, effLbl := pantryEffectiveStatusKey(draftItem, draftMeta, w.pantryAsOfTime())
							kit.Badge(effLbl, detailStatusTone(effKey))
						} else {
							kit.Badge("在库试剂", components.BadgeNeutral)
						}
					} else {
						kit.Badge("新试剂上架", components.BadgeAccent)
					}
				})

				// 1. Compact Mobile Sticker + Identity Card
				ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(3))).Children(func() {
						customImg := w.loadCustomStickerImage(w.pantryDraftMeta.CustomStickerRel)
						ui.DynamicOn(vesselSig.Get, func(vidStr string) {
							vid := labsticker.VesselID(vidStr)
							labsticker.RenderSticker(vid, customImg, labsticker.StickerOptions{
								TargetHeightDIP: 56,
								BorderDIP:       3.5,
								Exhausted:       w.pantryStatusIdx == 2,
							})
						})
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
							ui.DynamicOn(vesselSig.Get, func(vidStr string) {
								if spec, ok := labsticker.Lookup(labsticker.VesselID(vidStr)); ok {
									ui.Text(spec.Title).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"))
								}
							})
							btnLabel := "更换器皿贴纸"
							if w.pantryPickerOpen {
								btnLabel = "收起贴纸库"
							}
							components.Button(btnLabel, components.ButtonSecondary).Key("mb-rg-sticker").OnClick(func() {
								w.pantryPickerOpen = !w.pantryPickerOpen
								w.Invalidate()
							})
						})
					})

					if w.pantryPickerOpen {
						ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								ui.Text("选择容器样式").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
								components.Button("上传自定义图片", components.ButtonGhost).Key("mb-rg-custom-stk").OnClick(func() {
									if w.Callbacks.PickStickerImage != nil {
										if p, err := w.Callbacks.PickStickerImage(); err == nil && p != "" {
											if err := w.SetDraftCustomSticker(p); err != nil {
												w.pantryDialogErr = err.Error()
											}
										}
										w.Invalidate()
									}
								})
							})
							specs := labsticker.AllVessels()
							const cols = 3
							for start := 0; start < len(specs); start += cols {
								end := min(start+cols, len(specs))
								ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
									for _, spec := range specs[start:end] {
										spec := spec
										chosen := w.pantryDraftMeta.CustomStickerRel == "" && w.pantryDraftMeta.VesselID == spec.ID
										bg, bd := tok.Elevated, tok.Border
										if chosen {
											bg, bd = tok.AccentSoftBg, tok.Accent
										}
										tile := ui.ButtonBase().Key("mb-pick-vessel-"+string(spec.ID)).Label("选用 "+spec.Title).
											Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(t.Space(1)), s.Radius(float32(tok.ControlRadius)), s.Background(bg), s.BorderWidth(1), s.BorderColor(bd)).
											OnClick(func() {
												w.SelectDraftVessel(spec.ID)
												w.Invalidate()
											})
										tile.Children(func() {
											ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(1))).Children(func() {
												labsticker.RenderSticker(spec.ID, nil, labsticker.StickerOptions{
													TargetHeightDIP: 36,
													BorderDIP:       3.0,
												})
												ui.Text(spec.Title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
											})
										})
									}
								})
							}
						})
					}

					ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
						ui.Text("条目类型").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(float32(tok.Spacing4))).Children(func() {
							for _, opt := range []struct{ key, lbl string }{
								{"reagent", "试剂 / 耗材"},
								{"biosample", "生物样本"},
							} {
								opt := opt
								active := (opt.key == "biosample") == isBio
								bg, fg := s.Transparent, tok.TextMuted
								if active {
									bg, fg = tok.AccentSoftBg, tok.Accent
								}
								btn := ui.ButtonBase().Key("mb-pantry-type-"+opt.key).Label(opt.lbl).
									Style(s.Grow(1), s.Basis(0), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)-1), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).
									OnClick(func() {
										w.pantryDraftMeta.ItemType = opt.key
										if opt.key == "biosample" && w.pantryDraftMeta.SampleKind == "" {
											w.pantryDraftMeta.SampleKind = "细胞株"
										}
										w.Invalidate()
									})
								btn.Children(func() {
									txt := ui.Text(opt.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
									if active {
										txt.Style(s.FontWeight(s.Bold))
									}
								})
							}
						})
					})

					ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
						nameLbl := "试剂 / 耗材名称 *"
						namePH := "例如：SYBR Green Premix Ex Taq (2×)"
						if isBio {
							nameLbl = "细胞株 / 菌株 / 样本名称 *"
							namePH = "例如：HUVEC / S. aureus ATCC 25923"
						}
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(t.Space(1))).Children(func() {
							ui.Text(nameLbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
							w.renderPantryLookupTrailingChip(tok, "name")
						})
						nameInputEl = w.pantryTextBoxWithSniff("pantry-name", "name", &w.PantryName, components.TextBoxOptions{Placeholder: namePH}, func() {
							if w.PantryID == "" && !w.pantryVesselUserPicked && w.pantryDraftMeta.CustomStickerRel == "" {
								w.setDraftVesselID(SuggestPantryVesselID(w.PantryName, w.PantryLocation, w.pantryDraftMeta.VolumeNote))
							}
						})
						nameInputEl.Style(s.Width(s.Fill))
						if w.pantryNeedInitialFocus {
							w.pantryNeedInitialFocus = false
							nameInputEl.AutoFocus(ui.FocusOptions{PreventScroll: true})
						}
					})
					w.renderPantryLookupDiffCardIfAnchored(tok, "name")

					if !isBio {
						if w.pantryDraftMeta.QtyUnit == "" {
							w.pantryDraftMeta.QtyUnit = "mL"
						}
						// Essential core field #3 (mobile): clearly separated 余量数值 + 单位
						ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(float32(tok.Spacing12))).Children(func() {
							renderPantryQtyAndUnitFields(w, tok, "mb-rg-rem-qty-core", "余量数值", "pantry-qty-unit-core", true)
						})
					} else {
						ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
							ui.Text("样本类别").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(float32(tok.Spacing4))).Children(func() {
								for _, sk := range []string{"细胞株", "菌株", "质粒", "组织"} {
									sk := sk
									active := w.pantryDraftMeta.SampleKind == sk
									bg, fg := s.Transparent, tok.TextMuted
									if active {
										bg, fg = tok.AccentSoftBg, tok.Accent
									}
									seg := ui.ButtonBase().Key("mb-pantry-sk-"+sk).Label(sk).
										Style(s.Grow(1), s.Basis(0), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), s.Radius(float32(tok.ControlRadius)-1), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).
										OnClick(func() { w.pantryDraftMeta.SampleKind = sk; w.Invalidate() })
									seg.Children(func() {
										txt := ui.Text(sk).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
										if active {
											txt.Style(s.FontWeight(s.Bold))
										}
									})
								}
							})
						})
						ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								ui.Text("代次 (Passage)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								bindPantryTextBox(w, "pantry-passage", &w.pantryDraftMeta.Passage, components.TextBoxOptions{Placeholder: "如 P4"}).Style(s.Width(s.Fill))
							})
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								ui.Text("冻存人 / 来源").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								bindPantryTextBox(w, "pantry-op", &w.pantryDraftMeta.Operator, components.TextBoxOptions{Placeholder: "如 ATCC"}).Style(s.Width(s.Fill))
							})
						})
						ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								ui.Text("冻存液 / 保护体系").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								bindPantryTextBox(w, "pantry-cryomed", &w.pantryDraftMeta.CryoMedium, components.TextBoxOptions{Placeholder: "如 90% FBS + 10% DMSO"}).Style(s.Width(s.Fill))
							})
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								ui.Text("浓度 / 细胞数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								bindPantryTextBox(w, "pantry-conc", &w.pantryDraftMeta.Concentration, components.TextBoxOptions{Placeholder: "如 1×10⁶ cells/mL"}).Style(s.Width(s.Fill))
							})
						})
					}
				})

				// 2. Storage Location & Dates
				w.EnsurePantryBoxesLoaded()
				activeBox, placedInBox := w.FindPantryBox(w.pantryDraftMeta.BoxID)
				if placedInBox {
					w.PantryLocation = formatBoxItemLocation(activeBox, w.pantryDraftMeta.BoxSlot)
				}
				ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
					secTitle := "存放位置与效期记录"
					if placedInBox {
						secTitle = "盒内定位与效期记录"
					}
					ui.Text(secTitle).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
					if placedInBox {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							components.Badge(fmt.Sprintf("%s · %s · 孔位 %s", ZoneDisplayPrefix(activeBox.ZoneKey), activeBox.Name, firstNonEmptyStr(w.pantryDraftMeta.BoxSlot, "未选")), components.BadgeAccent)
							components.Button("移出收纳盒", components.ButtonGhost).Key("mb-pantry-detach-box").OnClick(func() {
								w.pantryDraftMeta.BoxID = ""
								w.pantryDraftMeta.BoxSlot = ""
								w.pantryDraftMeta.BoxSlots = nil
								w.PantryLocation = zonePresetLocation(activeBox.ZoneKey)
								w.pantryLocationUserEdited = true
								w.Invalidate()
							})
						})
					}
					curZoneKey := ""
					if placedInBox {
						curZoneKey = activeBox.ZoneKey
					} else if strings.TrimSpace(w.PantryLocation) != "" {
						curZoneKey, _, _ = pantryZoneCategory(w.PantryLocation)
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(t.Space(2))).Children(func() {
						for _, zp := range []struct{ zoneKey, preset string }{
							{"-196", "-196°C 液氮"},
							{"-80", "-80°C"},
							{"-20", "-20°C 酶盒"},
							{"4C", "4°C 冷藏架"},
							{"ambient", "常温避光"},
						} {
							zp := zp
							variant := components.ButtonGhost
							if curZoneKey == zp.zoneKey {
								variant = components.ButtonSecondary
							}
							components.Button(zp.preset, variant).Key("mb-pantry-zone-btn-" + zp.zoneKey).OnClick(func() {
								w.SetPantryDraftZone(zp.zoneKey)
							})
						}
					})
					if !placedInBox {
						ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
							ui.Text("存放柜层").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							locSig := w.pool().String("pantry-location", &w.PantryLocation)
							locEl := components.TextBox(locSig, components.TextBoxOptions{
								Placeholder: "点击上方温区或填写位置",
							})
							locEl.Key("pantry-location").Style(s.Width(s.Fill))
							guardTextInputIME(locEl)
							locEl.OnChange(func() {
								if ui.Untrack(locEl.Composing) {
									return
								}
								w.pantryLookup.mu.Lock()
								suppressed := w.pantryLookup.suppressSniff
								w.pantryLookup.mu.Unlock()
								w.PantryLocation = locSig.Peek()
								if !suppressed {
									w.pantryLocationUserEdited = true
								}
							})
						})
					}
					if msg, warn := w.draftCabinetCompatibilityNotice(); warn {
						ui.Box().Key("mb-pantry-cabinet-compat-notice").Style(s.Width(s.Fill)).Children(func() {
							labguide.RenderNoticeInline(tok, msg)
						})
					}
					if len(w.PantryBoxes) > 0 {
						ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
							ui.Text("放入收纳盒 / 离心管架（可选）").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							boxOpts := []components.SelectOption[string]{{Value: "", Label: "独立摆放（不放入盒子）"}}
							for _, bx := range w.PantryBoxes {
								boxOpts = append(boxOpts, components.SelectOption[string]{
									Value: bx.ID,
									Label: fmt.Sprintf("%s · %s (%d×%d)", ZoneDisplayPrefix(bx.ZoneKey), bx.Name, bx.Rows, bx.Cols),
								})
							}
							boxSig := w.pool().String("pantry-draft-box-id", &w.pantryDraftMeta.BoxID)
							firstBoxWatch := true
							ui.Watch(boxSig.Get, func(cur, prev string) {
								if firstBoxWatch {
									firstBoxWatch = false
									return
								}
								if cur == prev {
									return
								}
								if cur == "" {
									w.pantryDraftMeta.BoxID = ""
									w.pantryDraftMeta.BoxSlot = ""
									w.pantryDraftMeta.BoxSlots = nil
								} else if bx, ok := w.FindPantryBox(cur); ok {
									w.pantryDraftMeta.BoxID = bx.ID
									if w.pantryDraftMeta.BoxSlot == "" {
										w.pantryDraftMeta.BoxSlot = w.FirstEmptyBoxSlot(bx)
									}
									w.PantryLocation = formatBoxItemLocation(bx, w.pantryDraftMeta.BoxSlot)
								}
								w.Invalidate()
							})
							components.Select(boxSig, boxOpts, "放入收纳盒 / 离心管架").Style(s.Width(s.Fill))
						})
						if bx, ok := w.FindPantryBox(w.pantryDraftMeta.BoxID); ok {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(t.Space(2))).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
									ui.Text("盒内孔位").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									bindPantryTextBox(w, "pantry-draft-boxslot", &w.pantryDraftMeta.BoxSlot, components.TextBoxOptions{Placeholder: "如 C2"}).Style(s.Width(s.Fill))
								})
								components.Button("选空位", components.ButtonSecondary).Key("mb-rg-pick-slot").OnClick(func() {
									if free := w.FirstEmptyBoxSlot(bx); free != "" {
										w.pantryDraftMeta.BoxSlot = free
										w.PantryLocation = formatBoxItemLocation(bx, free)
									}
									w.Invalidate()
								})
							})
						}
					}
				})

				mbMoreIcon := lucide.ChevronRight()
				if p5.moreComplianceOpen {
					mbMoreIcon = lucide.ChevronDown()
				}
				ui.ButtonBase().Key("mb-pantry-more-fields-toggle").Label("更多合规字段").
					Style(s.Width(s.Fill), s.MinHeight(t.Space(11)), s.Align(s.Center), s.Justify(s.Start), s.Gap(t.Space(1))).
					OnClick(func() {
						p5.moreComplianceOpen = !p5.moreComplianceOpen
						w.Invalidate()
					}).
					Children(func() {
						ui.Icon(mbMoreIcon).Style(s.Width(float32(tok.IconSm)), s.Height(float32(tok.IconSm)), s.TextColor(tok.TextMuted))
						ui.Text("更多合规字段").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Semibold), s.TextColor(tok.TextMuted))
					})

				if p5.moreComplianceOpen {
					// 3a. Status, Vendor / Catalog / Lot / VolumeNote & Shelf-Life Dates (strictly below disclosure toggle)
					ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
						if !isBio {
							ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
								ui.Text("在库状态").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(float32(tok.Spacing4))).Children(func() {
									for idx, lbl := range []string{"未开封", "已开封", "已用尽"} {
										idx, lbl := idx, lbl
										active := w.pantryStatusIdx == idx
										bg, fg := s.Transparent, tok.TextMuted
										if active {
											bg, fg = tok.AccentSoftBg, tok.Accent
										}
										seg := ui.ButtonBase().Key(fmt.Sprintf("mb-pantry-status-%d", idx)).Label(lbl).
											Style(s.Grow(1), s.Basis(0), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(tok.InnerControlRadius(tok.Spacing4)), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).
											OnClick(func() { w.pantryStatusIdx = idx; w.Invalidate() })
										seg.Children(func() {
											txt := ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
											if active {
												txt.Style(s.FontWeight(s.Bold))
											}
										})
									}
								})
							})
							ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
								ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
									ui.Text("供应商 (Vendor)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
									bindPantryTextBox(w, "pantry-vendor", &w.pantryDraftMeta.Vendor, components.TextBoxOptions{Placeholder: "如 EFL / Sigma"}).Style(s.Width(s.Fill))
								})
								ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(t.Space(1))).Children(func() {
										ui.Text("货号 (Catalog #)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
										w.renderPantryLookupTrailingChip(tok, "catalog")
									})
									w.pantryTextBoxWithSniff("pantry-catalog", "catalog", &w.pantryDraftMeta.CatalogNo, components.TextBoxOptions{Placeholder: "如 Takara RR820A"}, nil).Style(s.Width(s.Fill))
								})
							})
							ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
								ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
									ui.Text("批次号 (Lot #)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
									bindPantryTextBox(w, "pantry-lot", &w.pantryDraftMeta.LotNo, components.TextBoxOptions{Placeholder: "如 AJF1042A"}).Style(s.Width(s.Fill))
								})
								ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
									ui.Text("货架标签说明").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
									volEl := bindPantryTextBox(w, "pantry-volnote", &w.pantryDraftMeta.VolumeNote, components.TextBoxOptions{Placeholder: "如 2 mL · 余 40%"})
									volEl.Style(s.Width(s.Fill)).OnChange(func() {
										if ui.Untrack(volEl.Composing) {
											return
										}
										if w.PantryID == "" && !w.pantryVesselUserPicked && w.pantryDraftMeta.CustomStickerRel == "" {
											w.setDraftVesselID(SuggestPantryVesselID(w.PantryName, w.PantryLocation, w.pantryDraftMeta.VolumeNote))
										}
									})
								})
							})
							w.renderPantryLookupDiffCardIfAnchored(tok, "catalog")
						}
						mbPurchaseDateLabel := "购入日期"
						if isHarvestedTissueTube(w.PantryID, w.pantryDraftMeta) {
							mbPurchaseDateLabel = "取材日期"
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								ui.Text(mbPurchaseDateLabel).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								renderPantryDateInput(w, tok, "mb-pantry-purchased-date", mbPurchaseDateLabel, &w.PantryPurchasedOn, func() {
									w.SyncPantryExpiresOnFromShelfLife()
								})
							})
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								ui.Text("开封日期").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								renderPantryDateInput(w, tok, "mb-pantry-opened-date", "开封日期", &w.PantryOpenedOn, nil)
							})
						})
						if hasContradictoryPantryDates(w.PantryPurchasedOn, w.pantryExpiresOn) {
							ui.Row().Key("mb-pantry-date-order-warn").Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.WarningBg), s.Align(s.Center), s.Gap(float32(tok.Spacing4))).Children(func() {
								ui.Text("购入日期晚于到期日，请核对").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.WarningText))
							})
						}
						renderPantryInlineCalendarIfOpen(w, tok, "mb-pantry-purchased-date", mbPurchaseDateLabel, &w.PantryPurchasedOn, func() {
							w.SyncPantryExpiresOnFromShelfLife()
						})
						renderPantryInlineCalendarIfOpen(w, tok, "mb-pantry-opened-date", "开封日期", &w.PantryOpenedOn, nil)
						ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
							ui.Text("到期日 (EXP)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							renderPantryDateInput(w, tok, "mb-pantry-expires-date", "到期日 (EXP)", &w.pantryExpiresOn, func() {
								w.SyncPantryShelfLifeFromExpiresOn()
							})
						})
						renderPantryInlineCalendarIfOpen(w, tok, "mb-pantry-expires-date", "到期日 (EXP)", &w.pantryExpiresOn, func() {
							w.SyncPantryShelfLifeFromExpiresOn()
						})
						ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								ui.Text("保质期 (天)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								slSig := w.pool().String("pantry-shelflife", &w.PantryShelfLifeDays)
								slEl := components.TextBox(slSig, components.TextBoxOptions{Placeholder: "365"})
								slEl.Key("pantry-shelflife").Style(s.Width(s.Fill))
								guardTextInputIME(slEl)
								slEl.OnChange(func() {
									if ui.Untrack(slEl.Composing) {
										return
									}
									prevExp := w.pantryExpiresOn
									w.PantryShelfLifeDays = slSig.Peek()
									w.SyncPantryExpiresOnFromShelfLife()
									if w.pantryExpiresOn != prevExp {
										w.Invalidate()
									}
								})
							})
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								ui.Text("开封后 (天)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								bindPantryTextBox(w, "pantry-opened-shelflife", &w.pantryOpenedDaysStr, components.TextBoxOptions{Placeholder: "如 14"}).Style(s.Width(s.Fill))
							})
						})
					})

					// 3b. Manuals & Vendor URL
					ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							ui.Icon(lucide.FileText()).Style(s.Width(float32(tok.IconMd)), s.Height(float32(tok.IconMd)), s.TextColor(tok.Accent))
							ui.Text("说明书与产品网址").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
							if len(w.pantryDraftMeta.Manuals) > 0 {
								components.Badge(fmt.Sprintf("%d 份文档", len(w.pantryDraftMeta.Manuals)), components.BadgeAccent)
							}
						})
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								w.pantryTextBoxWithSniff("pantry-product-url", "url", &w.pantryDraftMeta.ProductURL, components.TextBoxOptions{
									Placeholder: "官网产品页链接（https://...）",
								}, nil).Style(s.Width(s.Fill))
							})
							w.renderPantryLookupTrailingChip(tok, "url")
							components.Button("打开网页", components.ButtonSecondary).Key("mb-rg-open-url").Style(s.NoShrink(true)).OnClick(func() {
								_ = w.ValidateAndOpenProductURL(w.pantryDraftMeta.ProductURL)
								w.Invalidate()
							})
						})
						w.renderPantryLookupDiffCardIfAnchored(tok, "url")
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							ui.Text("说明书 / COA / SDS (PDF · 图片)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0))
							components.Button("上传说明书", components.ButtonSecondary).Key("mb-rg-upload").OnClick(func() {
								if w.Callbacks.PickManualFiles != nil {
									if paths, err := w.Callbacks.PickManualFiles(); err == nil && len(paths) > 0 {
										_ = w.AttachManualFiles(paths)
									}
									w.Invalidate()
								}
							})
						})
						for _, manual := range w.pantryDraftMeta.Manuals {
							manual := manual
							ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								ui.Icon(lucide.FileText()).Style(s.Width(float32(tok.IconMd)), s.Height(float32(tok.IconMd)), s.TextColor(tok.Accent))
								ui.Text(manual.FileName).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
								components.Button("查阅", components.ButtonGhost).OnClick(func() {
									_ = w.OpenManualFile(manual)
									w.Invalidate()
								})
								components.IconButton(lucide.Trash(), "移除说明书", components.ButtonGhost).OnClick(func() {
									w.RemoveManualFile(manual.ID)
									w.Invalidate()
								})
							})
						}
					})

					// 4. Stock Ledger (no duplicate 余量数值/单位 for reagents)
					if w.pantryDraftMeta.QtyUnit == "" {
						w.pantryDraftMeta.QtyUnit = "mL"
					}
					ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							ui.Icon(lucide.Gauge()).Style(s.Width(float32(tok.IconMd)), s.Height(float32(tok.IconMd)), s.TextColor(tok.Accent))
							ui.Text("库存预警线、计划补货与领用流水").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
							if w.pantryDraftMeta.LowStockThreshold > 0 && w.pantryDraftMeta.RemainingQty <= w.pantryDraftMeta.LowStockThreshold {
								kit.Badge("低库存预警", components.BadgeWarning)
							}
						})
						renderPantryStockMeterState(tok, w.pantryDraftMeta.RemainingQty, w.pantryDraftMeta.LowStockThreshold, w.pantryDraftMeta.QtyUnit, len(w.pantryDraftMeta.StockLedger) > 0, w.pantryStatusIdx == 2)
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.End), s.Gap(float32(tok.Spacing12))).Children(func() {
							if isBio {
								renderPantryQtyAndUnitFields(w, tok, "mb-rg-rem-qty", "余量数值", "pantry-qty-unit", true)
							}
							ui.Column().Style(s.Gap(t.Space(1))).Children(func() {
								ui.Text("低库存警戒线").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								kit.ScrubNumber("mb-rg-low-thr", tok, &w.pantryDraftMeta.LowStockThreshold, kit.ScrubOptions{
									Unit: normalizeDisplayMicroUnits(w.pantryDraftMeta.QtyUnit), Min: 0, Max: 10000, Step: 0.5, Decimals: 1, Width: float32(tok.Spacing48) * 2.8,
								})
							})
							ui.Column().Style(s.Grow(1), s.MinWidth(float32(tok.Spacing48)*2.6), s.Gap(t.Space(1))).Children(func() {
								ui.Text("计划补货 (日历)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								renderPantryDateInput(w, tok, "mb-pantry-restock-by-date", "计划补货日期", &w.pantryDraftMeta.RestockBy, nil)
							})
						})
						renderPantryInlineCalendarIfOpen(w, tok, "mb-pantry-restock-by-date", "计划补货日期", &w.pantryDraftMeta.RestockBy, nil)
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							components.Button("- 记领用 1 份", components.ButtonSecondary).Key("mb-rg-tx-out").OnClick(func() {
								if !w.allowQuickAction("mb-rg-tx-out:" + w.PantryID) {
									return
								}
								w.applyDraftStockTx(reagent.TxOut, -1, "实验领用")
								w.Invalidate()
							})
							components.Button("+ 记入库 5 份", components.ButtonSecondary).Key("mb-rg-tx-in").OnClick(func() {
								if !w.allowQuickAction("mb-rg-tx-in:" + w.PantryID) {
									return
								}
								w.applyDraftStockTx(reagent.TxIn, 5, "采购入库")
								w.Invalidate()
							})
						})
					})

					// 5. Notes
					ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(1))).Children(func() {
						ui.Text("配制与存放备注").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						bindPantryTextBox(w, "pantry-notes", &w.pantryDraftMeta.Notes, components.TextBoxOptions{
							Placeholder: "如分装体积、避免反复冻融…",
						}).Style(s.Width(s.Fill))
					})
				}

				renderLinkedExperimentsCard(tok, "mb-pantry-linked-"+w.PantryID, w.pantryLinkedDocs(), func(relPath, docTitle string) {
					w.PantryDialogOpen = false
					if w.Callbacks.OnOpenLinkedDoc != nil {
						w.Callbacks.OnOpenLinkedDoc(relPath, docTitle)
					}
				})

				if w.pantryDialogErr != "" {
					ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2), t.Space(3)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.DangerBg), s.BorderWidth(1), s.BorderColor(tok.Danger)).Children(func() {
						ui.Text(w.pantryDialogErr).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
					})
				}

				if w.PantryID != "" {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
						if !w.pantryConfirmDel {
							components.Button("删除试剂", components.ButtonGhost).OnClick(func() {
								w.pantryConfirmDel = true
								w.Invalidate()
							})
						} else {
							ui.Text("确认从台账移除？").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
							components.Button("确认删除", components.ButtonSecondary).OnClick(func() {
								if it, ok := findPantryItemByID(w.Pantry.Items, w.PantryID); ok {
									w.DeletePantry(it)
								}
								w.PantryDialogOpen = false
								w.pantryConfirmDel = false
								w.Invalidate()
							})
							components.Button("取消", components.ButtonGhost).Key("mb-pantry-del-cancel").OnClick(func() {
								w.pantryConfirmDel = false
								w.Invalidate()
							})
						}
					})
				}
			})
		})
	})
}

func extractURLHost(raw string) string {
	norm, err := ValidateProductURL(raw)
	if err != nil || norm == "" {
		return ""
	}
	u, err := url.Parse(norm)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

func formatByteSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func (w *Workspace) pantryLinkedDocs() []LinkedDocRef {
	if w.PantryID == "" || w.Callbacks.LinkedDocsForPantry == nil {
		return nil
	}
	var codes []string
	if curItem, ok := findPantryItemByID(w.Pantry.Items, w.PantryID); ok {
		if strings.TrimSpace(curItem.LabelCode) != "" {
			codes = append(codes, curItem.LabelCode)
		}
	}
	codes = append(codes, w.PantryID)
	return w.Callbacks.LinkedDocsForPantry(codes...)
}
