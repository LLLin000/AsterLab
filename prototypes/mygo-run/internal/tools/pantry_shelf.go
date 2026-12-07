package tools

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"

	"asterlab-mygo-prototype/internal/reagent"
	"asterlab-mygo-prototype/internal/schedule"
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
	RestockBy         string              `json:"restockBy,omitempty"`
	StockLedger       []reagent.StockTx   `json:"stockLedger,omitempty"`
}

type pantryImageCacheEntry struct {
	img image.Image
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

// MetaForPantryItem returns the metadata for item, auto-suggesting an appropriate BioRender
// vessel silhouette from its name and storage location when unset.
func (w *Workspace) MetaForPantryItem(item runs.PantryItem) PantryItemMeta {
	w.EnsurePantryMetaLoaded()
	m := w.PantryMeta[item.ID]
	if m.VesselID == "" {
		m.VesselID = labsticker.SuggestVesselID(item.Name, item.Location)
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
			ExpiresOn:           it.ExpiresOn,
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

// OpenPantryDetail opens the reagent detail dialog pre-populated for an existing reagent.
func (w *Workspace) OpenPantryDetail(item runs.PantryItem) {
	w.EditPantry(item)
	w.pantryDraftMeta = clonePantryMeta(w.MetaForPantryItem(item))
	if w.pantryDraftMeta.BoxSlot != "" {
		w.pantryDraftMeta.BoxSlot = NormalizeBoxSlot(w.pantryDraftMeta.BoxSlot)
	}
	switch {
	case item.Exhausted || item.Status == "exhausted":
		w.pantryStatusIdx = 2
	case item.OpenedOn != "" || item.Status == "opened" || item.Status == "near_expiry" || item.Status == "expired":
		w.pantryStatusIdx = 1
	default:
		w.pantryStatusIdx = 0
	}
	w.pantryPickerOpen = false
	w.pantryConfirmDel = false
	w.pantryDialogErr = ""
	w.PantryDialogOpen = true
}

// OpenNewPantryDialog opens the reagent detail dialog in creation mode, optionally pre-filling location.
func (w *Workspace) OpenNewPantryDialog(presetLocation string) {
	w.clearPantryForm()
	w.PantryLocation = strings.TrimSpace(presetLocation)
	w.pantryDraftMeta = PantryItemMeta{
		VesselID: labsticker.SuggestVesselID("", w.PantryLocation),
	}
	w.pantryStatusIdx = 0
	w.pantryPickerOpen = false
	w.pantryConfirmDel = false
	w.pantryDialogErr = ""
	w.PantryDialogOpen = true
}

func zonePresetLocation(zone string) string {
	switch strings.TrimSpace(zone) {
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
	w.pantryDraftMeta.VesselID = v
	w.pantryDraftMeta.CustomStickerRel = ""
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
	if w.pantryCustomImages != nil {
		delete(w.pantryCustomImages, storedRel)
	}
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
		locationOut = FormatBoxLocation(box.ZoneKey, box.Name, FormatSlotList(ItemBoxSlots(meta)))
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

	if meta.VesselID == "" {
		meta.VesselID = labsticker.SuggestVesselID(saved.Name, saved.Location)
	}
	meta.CatalogNo = strings.TrimSpace(meta.CatalogNo)
	meta.LotNo = strings.TrimSpace(meta.LotNo)
	meta.VolumeNote = strings.TrimSpace(meta.VolumeNote)
	meta.Notes = strings.TrimSpace(meta.Notes)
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
	w.ReloadPantry()
	if w.Callbacks.OnScheduleChanged != nil {
		w.Callbacks.OnScheduleChanged()
	}
	if w.Error == "" {
		w.Status = "已保存试剂档案：" + saved.Name
	}
	return true
}

func (w *Workspace) loadCustomStickerImage(rel string) image.Image {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return nil
	}
	if w.pantryCustomImages == nil {
		w.pantryCustomImages = map[string]pantryImageCacheEntry{}
	}
	if cached, ok := w.pantryCustomImages[rel]; ok {
		return cached.img
	}
	abs := rel
	if w.Callbacks.ResolvePantryFile != nil {
		if resolved := w.Callbacks.ResolvePantryFile(rel); resolved != "" {
			abs = resolved
		}
	}
	f, err := os.Open(abs)
	if err != nil {
		w.pantryCustomImages[rel] = pantryImageCacheEntry{}
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		w.pantryCustomImages[rel] = pantryImageCacheEntry{}
		return nil
	}
	w.pantryCustomImages[rel] = pantryImageCacheEntry{img: img}
	return img
}

func pantryZoneCategory(location string) (key, title, subtitle string) {
	loc := strings.ToLower(strings.TrimSpace(location))
	switch {
	case strings.Contains(loc, "-80") || strings.Contains(loc, "超低温") || strings.Contains(loc, "液氮"):
		return "-80", "-80°C 超低温与细胞冻存架", "抗体原液 · 冻存盒与超低温样品管"
	case strings.Contains(loc, "-20") || strings.Contains(loc, "酶盒") || strings.Contains(loc, "冻存"):
		return "-20", "-20°C 酶与核酸冻存架", "分子生物学酶 · 预混液与引物母液"
	case strings.Contains(loc, "4°c") || strings.Contains(loc, "4℃") || strings.Contains(loc, "冷藏"):
		return "4C", "4°C 冷藏培养基与缓冲液架", "日常培养基 · 无菌缓冲液与前处理试剂"
	default:
		return "ambient", "常温与避光干燥试剂柜", "标准品 · 固定液与无水缓冲耗材"
	}
}

func pantryMatchesFilter(item runs.PantryItem, meta PantryItemMeta, query, zoneFilter string) bool {
	if zoneFilter != "" && zoneFilter != "all" {
		if zoneFilter == "near_expiry" {
			if item.Status != "near_expiry" && item.Status != "expired" {
				return false
			}
		} else {
			zk, _, _ := pantryZoneCategory(item.Location)
			if zk != zoneFilter {
				return false
			}
		}
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	hay := strings.ToLower(strings.Join([]string{
		item.Name,
		item.Location,
		pantryItemStatus(item),
		meta.CatalogNo,
		meta.LotNo,
		meta.VolumeNote,
		meta.Notes,
	}, " "))
	return strings.Contains(hay, q)
}

func toLabStickerStatus(item runs.PantryItem) (labsticker.ItemStatus, string) {
	switch item.Status {
	case "near_expiry":
		return labsticker.StatusNearExpiry, "临期"
	case "expired":
		return labsticker.StatusExpired, "已过期"
	case "exhausted":
		return labsticker.StatusExhausted, "已用尽"
	case "opened":
		return labsticker.StatusOpened, "已开封"
	default:
		return labsticker.StatusOK, ""
	}
}

func (w *Workspace) buildShelfTiers(items []runs.PantryItem) ([]labsticker.ShelfTier, map[string]string) {
	w.EnsurePantryBoxesLoaded()
	boxMatchSlot := map[string]string{}
	zoneOrder := []string{"-80", "-20", "4C", "ambient"}
	zoneMeta := map[string]struct{ title, subtitle string }{
		"-80":     {"-80°C 超低温与细胞冻存架", "长期保藏 · 抗体冻存盒与超低温样品管"},
		"-20":     {"-20°C 酶与核酸冻存架", "常用分子酶 · EP 离心管盒与 PCR 孔盒"},
		"4C":      {"4°C 冷藏培养基与常用缓冲液架", "高频取用 · 培养基瓶与 15/50 mL 离心管架"},
		"ambient": {"常温与避光干燥试剂柜", "冻干标准品 · 固定液与避光试剂"},
	}
	buckets := map[string][]labsticker.ShelfItem{}

	// 1. Place storage boxes & racks first in their temperature zones.
	boxByID := map[string]PantryBox{}
	q := strings.ToLower(strings.TrimSpace(w.pantrySearch))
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
		boxHay := strings.ToLower(strings.Join([]string{box.Name, spec.Title, spec.ShortTitle, box.ShelfPos, box.Notes}, " "))
		boxSelfMatches := q != "" && strings.Contains(boxHay, q)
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
		if box.ShelfPos != "" {
			metaLine = box.ShelfPos + " · " + occText
		}
		tip := fmt.Sprintf("%s (%s %d×%d · 已放 %d 管/%s)", box.Name, spec.Title, box.Rows, box.Cols, uniqueItems, occText)
		if tubeMatched {
			tip += " · 搜索命中孔位 " + strings.Join(matchSlots, ", ")
		} else {
			tip += " · 点击打开盒内孔位图"
		}
		buckets[box.ZoneKey] = append(buckets[box.ZoneKey], labsticker.ShelfItem{
			ID:             "box:" + box.ID,
			Name:           box.Name,
			Location:       box.ShelfPos,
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
		if !pantryMatchesFilter(item, meta, w.pantrySearch, w.pantryZoneFilter) {
			continue
		}
		zk, _, _ := pantryZoneCategory(item.Location)
		st, badge := toLabStickerStatus(item)
		metaLine := strings.TrimSpace(meta.VolumeNote)
		if metaLine == "" {
			if item.Location != "" {
				metaLine = item.Location
			} else if spec, ok := labsticker.Lookup(meta.VesselID); ok {
				metaLine = spec.VolumeLabel
			}
		}
		if item.ExpiresOn != "" && (item.Status == "near_expiry" || item.Status == "expired") && metaLine == "" {
			metaLine = "效期 " + item.ExpiresOn
		}
		tooltip := item.Name
		if item.Location != "" {
			tooltip += " · " + item.Location
		}
		if meta.CatalogNo != "" {
			tooltip += " · 货号 " + meta.CatalogNo
		}
		if len(meta.Manuals) > 0 {
			tooltip += fmt.Sprintf(" · 含 %d 份说明书", len(meta.Manuals))
		}
		if meta.ProductURL != "" {
			tooltip += " · 已绑定产品主页"
		}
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
		tiers = append(tiers, labsticker.ShelfTier{
			Title:    info.title,
			Subtitle: info.subtitle,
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

func pantryView(w *Workspace, tok theme.Tokens) {
	c := ui.Current()
	t := c.Theme()
	w.EnsurePantryMetaLoaded()
	w.EnsurePantryBoxesLoaded()
	mobileLayout := isMobileToolsLayout()

	// Level 2 Drill-Down: Spatial Storage Box / Tube Rack Interior View (desktop split layout)
	if !mobileLayout && w.pantryDomainTab == 0 && w.activeBoxID != "" {
		if box, ok := w.FindPantryBox(w.activeBoxID); ok {
			renderPantryBoxInteriorView(w, tok, box)
			return
		}
		w.activeBoxID = ""
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if mobileLayout {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("储藏室").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true), s.NoShrink(true))
				ui.Spacer()
				components.Tabs(&w.pantryDomainTab, components.TabsSegmented, "试剂耗材", "动物房")
			})
			if w.pantryDomainTab == 0 {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
					newBoxBtn := components.Button("+ 收纳盒", components.ButtonSecondary).
						Grow(1).Basis(0).MinHeight(float32(tok.Spacing48))
					newReagentBtn := components.Button("+ 新试剂", components.ButtonPrimary).
						Grow(1).Basis(0).MinHeight(float32(tok.Spacing48))
					if newBoxBtn.Clicked() {
						zone := w.pantryZoneFilter
						if zone == "" || zone == "all" || zone == "near_expiry" {
							zone = "-80"
						}
						w.OpenNewBoxDialog(zone)
					}
					if newReagentBtn.Clicked() {
						w.OpenNewPantryDialog(zonePresetLocation(w.pantryZoneFilter))
					}
				})
			}
		})
	} else {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("储藏室").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true), s.NoShrink(true))
				components.Tabs(&w.pantryDomainTab, components.TabsSegmented, "试剂耗材", "动物房")
			})
			if w.pantryDomainTab == 0 {
				components.Tabs(&w.pantryViewTab, components.TabsSegmented, "贴纸货架", "台账表格")
				if components.Button("+ 收纳盒", components.ButtonSecondary).Clicked() {
					zone := w.pantryZoneFilter
					if zone == "" || zone == "all" || zone == "near_expiry" {
						zone = "-80"
					}
					w.OpenNewBoxDialog(zone)
				}
				if components.Button("+ 新试剂", components.ButtonPrimary).Clicked() {
					w.OpenNewPantryDialog(zonePresetLocation(w.pantryZoneFilter))
				}
			}
		})
	}
	if w.pantryDomainTab == 1 {
		renderVivariumView(w, tok)
		return
	}

	// Count zone stats & expiring alerts
	total := len(w.Pantry.Items)
	nearCount := 0
	zoneCounts := map[string]int{}
	boxByID := map[string]PantryBox{}
	for _, b := range w.PantryBoxes {
		boxByID[b.ID] = b
	}
	for _, it := range w.Pantry.Items {
		if it.Status == "near_expiry" || it.Status == "expired" {
			nearCount++
		}
		meta := w.MetaForPantryItem(it)
		zk, _, _ := pantryZoneCategory(it.Location)
		if b, ok := boxByID[meta.BoxID]; ok && b.ZoneKey != "" {
			zk = b.ZoneKey
		}
		zoneCounts[zk]++
	}

	filters := []struct {
		key   string
		label string
	}{
		{"all", fmt.Sprintf("全部 (%d)", total)},
		{"-80", fmt.Sprintf("-80°C (%d)", zoneCounts["-80"])},
		{"-20", fmt.Sprintf("-20°C (%d)", zoneCounts["-20"])},
		{"4C", fmt.Sprintf("4°C (%d)", zoneCounts["4C"])},
		{"ambient", fmt.Sprintf("常温避光 (%d)", zoneCounts["ambient"])},
		{"near_expiry", fmt.Sprintf("临期 (%d)", nearCount)},
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if mobileLayout {
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			components.TextBox(&w.pantrySearch, components.TextBoxOptions{
				LeadingIcon: lucide.Search(),
			}).Placeholder("搜试剂、货号、盒子或孔位…")

			// Horizontal scrollable temperature-zone chips
			ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill)).Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
					for _, f := range filters {
						f := f
						active := w.pantryZoneFilter == f.key || (w.pantryZoneFilter == "" && f.key == "all")
						bg, fg, bd := tok.Surface, tok.Text, tok.Border
						if active {
							bg, fg, bd = tok.AccentSoftBg, tok.Accent, tok.Accent
						}
						// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(bd) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						chip := ui.ButtonBase().Key("m-pantry-zone-"+f.key).Label(f.label).
							Style(s.MinHeight(float32(tok.Spacing48)), s.Padding(t.Space(2), t.Space(3)), s.Radius(float32(tok.ControlRadius)), s.Background(bg), s.BorderWidth(1), s.BorderColor(bd), s.NoShrink(true)).
							OnClick(func() {
								mygo.Haptics.Selection()
								w.pantryZoneFilter = f.key
							})
						chip.Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							txt := ui.Text(f.label).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(fg), s.SingleLine(true))
							if active {
								// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
								txt.Bold()
							}
						})
					}
				})
			})
		})
	} else {
		// Top Search & Zone Filter Capsule Toolbar (tight width/gap keeps all controls cleanly in one bar)
		// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing4) + 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Padding(t.Space(2), t.Space(2.5)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Gap(float32(tok.Spacing4)+2)).Children(func() {
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(float32(tok.Spacing48)*3.8), s.NoShrink(true)).Children(func() {
				components.TextBox(&w.pantrySearch, components.TextBoxOptions{
					LeadingIcon: lucide.Search(),
				}).Placeholder("搜试剂、货号、盒子或孔位…")
			})
			// TODO(mygo 1.0): .Width(t.Space(0) + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.BorderStrong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(t.Space(0)+1), s.Height(t.Space(4)), s.NoShrink(true), s.Background(tok.BorderStrong))
			for _, f := range filters {
				f := f
				active := w.pantryZoneFilter == f.key || (w.pantryZoneFilter == "" && f.key == "all")
				variant := components.ButtonGhost
				if active {
					variant = components.ButtonToolbar
				}
				if components.Button(f.label, variant).Shrink(0).FontFeatures("tnum").Clicked() {
					w.pantryZoneFilter = f.key
				}
			}
			ui.Spacer()
			if components.Button("导出贴标", components.ButtonGhost).Shrink(0).Clicked() {
				w.ExportPantryLabels()
			}
			if components.Button("刷新", components.ButtonGhost).Shrink(0).Clicked() {
				w.ReloadPantry()
			}
		})
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !w.PantryLoaded && len(w.Pantry.Items) == 0 && len(w.PantryBoxes) == 0 {
		// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("正在载入储藏室台账…").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
		return
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(w.Pantry.Items) == 0 && len(w.PantryBoxes) == 0 {
		// TODO(mygo 1.0): .Padding(t.Space(6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(6)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("储藏室货架暂无在库试剂与收纳盒，点击右上方「+ 新建收纳盒」或「+ 新试剂上架」。").
				Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Gap(t.Space(2))).Children(func() {
				if components.Button("新建收纳盒", components.ButtonSecondary).Clicked() {
					w.OpenNewBoxDialog("-80")
				}
				if components.Button("录入第一支试剂", components.ButtonSecondary).Clicked() {
					w.OpenNewPantryDialog("4°C 冷藏架")
				}
			})
		})
		return
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if mobileLayout {
		tiers, boxMatchSlot := w.buildShelfTiers(w.Pantry.Items)
		if len(tiers) == 0 {
			// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(4)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("当前筛选条件下没有匹配的收纳盒或试剂。").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0))
				if components.Button("重置筛选", components.ButtonSecondary).MinHeight(float32(tok.Spacing48)).Clicked() {
					w.pantrySearch = ""
					w.pantryZoneFilter = "all"
				}
			})
		} else {
			renderMobilePantryCardList(w, tok, tiers, boxMatchSlot)
		}
		renderMobilePantryBoxSheet(w, tok)
	} else if w.pantryViewTab == 0 {
		tiers, boxMatchSlot := w.buildShelfTiers(w.Pantry.Items)
		if len(tiers) == 0 {
			// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(4)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("当前筛选条件下没有匹配的收纳盒或试剂。").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				ui.Spacer()
				if components.Button("重置筛选", components.ButtonSecondary).Clicked() {
					w.pantrySearch = ""
					w.pantryZoneFilter = "all"
				}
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
						return
					}
					if item, ok := findPantryItemByID(w.Pantry.Items, si.ID); ok {
						w.OpenPantryDetail(item)
					}
				},
				OnAddBoxInTier: func(tier labsticker.ShelfTier) {
					w.OpenNewBoxDialog(tier.ZoneKey)
				},
				OnAddInTier: func(tier labsticker.ShelfTier) {
					preset := "常温避光柜"
					switch tier.ZoneKey {
					case "-80":
						preset = "-80°C 超低温冻存架"
					case "-20":
						preset = "-20°C 酶盒"
					case "4C":
						preset = "4°C 冷藏架"
					}
					w.OpenNewPantryDialog(preset)
				},
			})
		}
	} else {
		renderPantryTableView(w, tok)
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if w.PantryExportJSON != "" {
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("贴标清单明细").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			components.TextBox(&w.PantryExportJSON, components.TextBoxOptions{Multiline: true, ReadOnly: true})
		})
	}
}

func renderMobilePantryCardList(

	w *Workspace,
	tok theme.Tokens,
	tiers []labsticker.ShelfTier,
	boxMatchSlot map[string]string,
) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
		for _, tier := range tiers {
			tier := tier
			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Key("m-tier-"+tier.ZoneKey).Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(tier.Title).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
					components.Badge(fmt.Sprintf("%d 件", len(tier.Items)), components.BadgeOptions{Tone: components.BadgeNeutral})
				})
				for _, si := range tier.Items {
					si := si
					cardLabel := si.Name
					if si.IsBox {
						cardLabel = "打开盒子 " + si.Name
					}
					borderCol := tok.Border
					if si.MatchHighlight {
						borderCol = tok.Accent
					}
					// TODO(mygo 1.0): .MinHeight(float32(tok.Spacing48)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(borderCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					card := ui.ButtonBase().Key("m-pantry-card-"+si.ID).Label(cardLabel).
						Style(s.Width(s.Fill), s.MinHeight(float32(tok.Spacing48)), s.Padding(t.Space(2), t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(borderCol)).
						OnClick(func() {
							mygo.Haptics.Selection()
							if si.IsBox && strings.HasPrefix(si.ID, "box:") {
								boxID := strings.TrimPrefix(si.ID, "box:")
								w.OpenPantryBox(boxID, boxMatchSlot[boxID])
								return
							}
							if item, ok := findPantryItemByID(w.Pantry.Items, si.ID); ok {
								w.OpenPantryDetail(item)
							}
						})
					card.Children(func() {
						// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(3))).Children(func() {
							labsticker.RenderSticker(si.Vessel, si.CustomImage, labsticker.StickerOptions{
								TargetHeightDIP: float32(tok.Spacing32) + float32(tok.Spacing4),
								BorderDIP:       2,
								Exhausted:       si.Status == labsticker.StatusExhausted,
							})
							// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(0))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(si.Name).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"))
								sub := firstNonEmptyStr(si.MetaLine, si.Location)
								if si.IsBox && si.OccupancyText != "" && !strings.Contains(sub, si.OccupancyText) {
									if sub != "" {
										sub += " · " + si.OccupancyText
									} else {
										sub = si.OccupancyText
									}
								}
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if sub != "" {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(sub).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
								}
							})
							if si.BadgeText != "" {
								tone := components.BadgeNeutral
								if si.Status == labsticker.StatusNearExpiry {
									tone = components.BadgeWarning
								} else if si.Status == labsticker.StatusExpired || si.Status == labsticker.StatusExhausted {
									tone = components.BadgeDanger
								} else if si.IsBox {
									tone = components.BadgeAccent
								}
								components.Badge(si.BadgeText, components.BadgeOptions{Tone: tone})
							}
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.ChevronRight()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(s.TextColor(tok.TextMuted))
						})
					})
				}
			})
		}
	})
}

func renderPantryTableView(w *Workspace, tok theme.Tokens) {
	c := ui.Current()
	t := c.Theme()
	var filtered []runs.PantryItem
	for _, it := range w.Pantry.Items {
		if pantryMatchesFilter(it, w.MetaForPantryItem(it), w.pantrySearch, w.pantryZoneFilter) {
			filtered = append(filtered, it)
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		return filtered[i].Status == "near_expiry" && filtered[j].Status != "near_expiry"
	})

	cols := []ui.TableColumn{
		{ID: "name", Title: "试剂 / 耗材名称", MinWidth: 168},
		{ID: "cat", Title: "货号 / 批号", Width: 136},
		{ID: "loc", Title: "存放位置", Width: 136},
		{ID: "status", Title: "状态", Width: 88},
		{ID: "exp", Title: "到期日", Width: 104, Align: s.End},
		{ID: "docs", Title: "资料与链接", Width: 112},
		{ID: "act", Title: "操作", Width: 88, Fixed: true},
	}
	components.Table(nil, cols, func() {
		for _, item := range filtered {
			item := item
			meta := w.MetaForPantryItem(item)
			_, _ = toLabStickerStatus(item)
			components.TableRow(item.ID, item.Name, false, func(col int) {
				switch col {
				case 0:
					nameBtn := ui.ButtonBase().Key("pantry-row-open-"+item.ID).Label("查看 "+item.Name+" 详情").
						Style(s.Width(s.Fill), s.Justify(s.Start)).OnClick(func() {
						w.OpenPantryDetail(item)
					})
					nameBtn.Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(item.Name).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
					})
				case 1:
					label := firstNonEmptyStr(meta.CatalogNo, meta.LotNo, "—")
					if meta.CatalogNo != "" && meta.LotNo != "" {
						label = meta.CatalogNo + " · " + meta.LotNo
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
				case 2:
					dispLoc := firstNonEmptyStr(w.FormatPantryDisplayLocation(item), "—")
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if box, ok := w.FindPantryBox(meta.BoxID); ok {
						slots := ItemBoxSlots(meta)
						firstSlot := "A1"
						if len(slots) > 0 {
							firstSlot = slots[0]
						}
						if components.Button(box.Name+" · "+firstNonEmptyStr(FormatSlotList(slots), firstSlot), components.ButtonGhost).Clicked() {
							w.OpenPantryBox(box.ID, firstSlot)
						}
					} else {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(dispLoc).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
					}
				case 3:
					tone := components.BadgeNeutral
					switch item.Status {
					case "near_expiry":
						tone = components.BadgeWarning
					case "expired", "exhausted":
						tone = components.BadgeDanger
					case "opened":
						tone = components.BadgeAccent
					}
					components.Badge(pantryItemStatus(item), components.BadgeOptions{Tone: tone})
				case 4:
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(pantryDate(item.ExpiresOn)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
				case 5:
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Align(s.Center), s.Gap(t.Space(1))).Children(func() {
						if len(meta.Manuals) > 0 {
							components.Badge(fmt.Sprintf("说明书×%d", len(meta.Manuals)), components.BadgeOptions{Tone: components.BadgeAccent})
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if strings.TrimSpace(meta.ProductURL) != "" {
							// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(lucide.Globe()).Size(t.Space(4), t.Space(4)).Style(s.TextColor(tok.Accent))
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if len(meta.Manuals) == 0 && strings.TrimSpace(meta.ProductURL) == "" {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("—").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						}
					})
				case 6:
					if components.Button("详情", components.ButtonGhost).Clicked() {
						w.OpenPantryDetail(item)
					}
				}
			})
		}
	})
}

func (w *Workspace) renderPantryDetailDialog() {
	c := ui.Current()
	t := c.Theme()
	tok := theme.GetTokens(t)
	title := "新增储藏室试剂"
	if w.PantryID != "" {
		title = "试剂档案 · " + firstNonEmptyStr(w.PantryName, "详情与说明书")
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if isMobileToolsLayout() {
		if !w.PantryDialogOpen {
			return
		}
		ui.Overlay(func() {
			w.renderMobilePantryDetailPage(tok, title)
		})
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !w.PantryDialogOpen {
		ui.Box().Key("pantry-detail-dlg").Children(func() {
			components.Dialog(&w.PantryDialogOpen, components.DialogOptions{
				Label: "新增储藏室试剂",
			}, nil)
		})
		return
	}

	ui.Box().Key("pantry-detail-dlg").Children(func() {
		components.Dialog(&w.PantryDialogOpen, components.DialogOptions{
			Label: title,
		}, func(panel ui.Element) {
			dlgW := float32(tok.Spacing48) * 15.5
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			if vw, _ := c.Size(); vw > 0 && vw < mobileBreakpointWidth {
				dlgW = vw - float32(tok.Spacing24)
			}
			panel.Width(dlgW).Padding(t.Space(3)).Radius(float32(tok.DialogRadius)).
				Background(tok.Surface).Border(1, tok.BorderStrong)

			// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
				// Header strip
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.FlaskConical()).Size(t.Space(4), t.Space(4)).Style(s.TextColor(tok.Accent))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
					if w.PantryID != "" {
						if curItem, ok := findPantryItemByID(w.Pantry.Items, w.PantryID); ok {
							kit.Badge(pantryItemStatus(curItem), components.BadgeOptions{Tone: detailStatusTone(curItem.Status)})
						} else {
							kit.Badge("在库试剂", components.BadgeOptions{Tone: components.BadgeNeutral})
						}
					} else {
						kit.Badge("新试剂上架", components.BadgeOptions{Tone: components.BadgeAccent})
					}
				})

				// Scrollable body keeps dialog reachable even at 900x600 when vessel picker expands;
				// TODO(mygo 1.0): .MaxHeight(float32(tok.Spacing48) * 13.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(float32(tok.Spacing48)*13.8)).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
						// 1. Hero Continuity Card: large white-bordered sticker + identity inputs + segmented status
						// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2)), s.Align(s.Start)).Children(func() {
							// Left recessed sticker pedestal (Continuity from shelf sticker -> hero preview)
							// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 3.1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .LinearGradient(ui.LinearGradient{Angle: 180, Oklab: true, From: tok.Canvas.Mix(tok.BorderStrong, 0.22), To: tok.Surface}) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LinearGradient(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .InsetShadow(tok.Text.Alpha(0.06)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.InsetShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							pedestal := ui.Column().Style(s.Width(float32(tok.Spacing48)*3.1), s.Padding(t.Space(2)), s.Radius(float32(tok.ControlRadius)), s.BorderWidth(1), s.BorderColor(tok.Border), ui.GradientFill(ui.LinearGradient{
								Angle: 180, Oklab: true,
								From: tok.Canvas.Mix(tok.BorderStrong, 0.22),
								To:   tok.Surface,
							}), s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 4, Spread: 0, Color: tok.Text.Alpha(0.06), Inset: true}), s.Align(s.Center), s.Gap(t.Space(2)))
							pedestal.Children(func() {
								customImg := w.loadCustomStickerImage(w.pantryDraftMeta.CustomStickerRel)
								labsticker.RenderSticker(w.pantryDraftMeta.VesselID, customImg, labsticker.StickerOptions{
									TargetHeightDIP: 84,
									BorderDIP:       4.5,
									Exhausted:       w.pantryStatusIdx == 2,
								})
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if spec, ok := labsticker.Lookup(w.pantryDraftMeta.VesselID); ok {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(spec.Title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
								}
								btnLabel := "更换器皿贴纸"
								if w.pantryPickerOpen {
									btnLabel = "收起贴纸库"
								}
								if components.Button(btnLabel, components.ButtonSecondary).Clicked() {
									w.pantryPickerOpen = !w.pantryPickerOpen
								}
							})
							// TODO(mygo 1.0): DroppedFiles() is gone: use .OnFileDrop(func(files []string) { … })
							if files := pedestal.DroppedFiles(); len(files) > 0 {
								if err := w.SetDraftCustomSticker(files[0]); err != nil {
									w.pantryDialogErr = err.Error()
								}
							}

							// Right structured identity + stock fields (UI-12: Dual-mode Reagent vs Biosample/Cell/Strain)
							isBio := w.pantryDraftMeta.ItemType == "biosample"
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(2))).Children(func() {
								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("条目类型").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(2)).Children(func() {
										for _, opt := range []struct{ key, lbl string }{
											{"reagent", "试剂 / 耗材"},
											{"biosample", "生物样本（细胞 / 菌株 / 质粒）"},
										} {
											opt := opt
											active := (opt.key == "biosample") == isBio
											bg, fg := s.Transparent, tok.TextMuted
											if active {
												bg, fg = tok.AccentSoftBg, tok.Accent
											}
											// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											btn := ui.ButtonBase().Key("pantry-type-"+opt.key).Label(opt.lbl).
												Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)-1), s.Background(bg)).
												OnClick(func() {
													w.pantryDraftMeta.ItemType = opt.key
													if opt.key == "biosample" && w.pantryDraftMeta.SampleKind == "" {
														w.pantryDraftMeta.SampleKind = "细胞株"
													}
												})
											btn.Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												txt := ui.Text(opt.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
												if active {
													// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
													txt.Bold()
												}
											})
										}
									})
								})

								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.End)).Children(func() {
									// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
										nameLbl := "试剂 / 耗材名称 *"
										namePH := "例如：SYBR Green Premix Ex Taq (2×)"
										if isBio {
											nameLbl = "细胞株 / 菌株 / 样本名称 *"
											namePH = "例如：HUVEC / S. aureus ATCC 25923 / pEGFP-N1"
										}
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(nameLbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										components.TextBox(&w.PantryName, components.TextBoxOptions{}).
											Placeholder(namePH)
									})
									// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
									if !isBio {
										// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(s.Gap(t.Space(1))).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("在库状态").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
											// NOTE: Do NOT use components.Tabs inside components.Dialog — Onevra's
											// Tabs.Draw captures a frame-local ui.Element for slideBehind(), which
											// panics ("element from pass N used in pass M") during Dialog's exit transition.
											// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Row().Style(s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(2)).Children(func() {
												for idx, lbl := range []string{"未开封", "已开封", "已用尽"} {
													idx, lbl := idx, lbl
													active := w.pantryStatusIdx == idx
													bg, fg := s.Transparent, tok.TextMuted
													if active {
														bg, fg = tok.AccentSoftBg, tok.Accent
													}
													// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													seg := ui.ButtonBase().Key(fmt.Sprintf("pantry-status-%d", idx)).Label(lbl).
														Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)-1), s.Background(bg)).
														OnClick(func() { w.pantryStatusIdx = idx })
													seg.Children(func() {
														// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														txt := ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
														if active {
															// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
															txt.Bold()
														}
													})
												}
											})
										})
									} else {
										// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(s.Gap(t.Space(1))).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("样本类别").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
											// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Row().Style(s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(2)).Children(func() {
												for _, sk := range []string{"细胞株", "菌株", "质粒", "组织"} {
													sk := sk
													active := w.pantryDraftMeta.SampleKind == sk
													bg, fg := s.Transparent, tok.TextMuted
													if active {
														bg, fg = tok.AccentSoftBg, tok.Accent
													}
													// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													seg := ui.ButtonBase().Key("pantry-sk-"+sk).Label(sk).
														Style(s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)-1), s.Background(bg)).
														OnClick(func() { w.pantryDraftMeta.SampleKind = sk })
													seg.Children(func() {
														// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														txt := ui.Text(sk).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
														if active {
															// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
															txt.Bold()
														}
													})
												}
											})
										})
									}
								})
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if !isBio {
									// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
										// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("品牌与货号 (Catalog #)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
											components.TextBox(&w.pantryDraftMeta.CatalogNo, components.TextBoxOptions{}).
												Placeholder("如 Takara RR820A")
										})
										// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("批次号 (Lot #)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
											components.TextBox(&w.pantryDraftMeta.LotNo, components.TextBoxOptions{}).
												Placeholder("如 AJF1042A")
										})
										// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("货架标签说明").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
											components.TextBox(&w.pantryDraftMeta.VolumeNote, components.TextBoxOptions{}).
												Placeholder("如 2 mL · 余 40%")
										})
									})
								} else {
									// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
										// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.8) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(s.Width(float32(tok.Spacing48)*1.8), s.Gap(t.Space(1))).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("代次 (Passage)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
											components.TextBox(&w.pantryDraftMeta.Passage, components.TextBoxOptions{}).
												Placeholder("如 P4 / 原代")
										})
										// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("冻存液 / 保护体系").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
											components.TextBox(&w.pantryDraftMeta.CryoMedium, components.TextBoxOptions{}).
												Placeholder("如 90% FBS + 10% DMSO / 25% 甘油")
										})
										// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("浓度 / 细胞数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
											components.TextBox(&w.pantryDraftMeta.Concentration, components.TextBoxOptions{}).
												Placeholder("如 1×10⁶ cells/mL · 1 mL")
										})
										// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(s.Width(float32(tok.Spacing48)*2.0), s.Gap(t.Space(1))).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("冻存人 / 来源").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
											components.TextBox(&w.pantryDraftMeta.Operator, components.TextBoxOptions{}).
												Placeholder("如 小林 / ATCC")
										})
									})
								}
							})
						})

						renderLinkedExperimentsCard(tok, "pantry-linked-"+w.PantryID, w.pantryLinkedDocs(), func(relPath, docTitle string) {
							w.PantryDialogOpen = false
							if w.Callbacks.OnOpenLinkedDoc != nil {
								w.Callbacks.OnOpenLinkedDoc(relPath, docTitle)
							}
						})

						// 2. Collapsible 12-vessel BioRender sticker picker & custom image import
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if w.pantryPickerOpen {
							// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("选择容器样式").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
									ui.Spacer()
									if components.Button("上传自定义图片", components.ButtonSecondary).Clicked() && w.Callbacks.PickStickerImage != nil {
										if p, err := w.Callbacks.PickStickerImage(); err == nil && p != "" {
											if err := w.SetDraftCustomSticker(p); err != nil {
												w.pantryDialogErr = err.Error()
											}
										}
									}
								})
								specs := labsticker.AllVessels()
								const cols = 6
								for start := 0; start < len(specs); start += cols {
									end := min(start+cols, len(specs))
									// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
										for _, spec := range specs[start:end] {
											spec := spec
											chosen := w.pantryDraftMeta.CustomStickerRel == "" && w.pantryDraftMeta.VesselID == spec.ID
											bg := tok.Surface
											border := tok.Border
											if chosen {
												bg = tok.AccentSoftBg
												border = tok.Accent
											}
											// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .Border(border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											tile := ui.ButtonBase().Key("pick-vessel-"+string(spec.ID)).Label("选用 "+spec.Title).
												Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(t.Space(1)), s.Radius(float32(tok.ControlRadius)), s.Background(bg), s.BorderWidth(1), s.BorderColor(border)).
												OnClick(func() {
													w.SelectDraftVessel(spec.ID)
												})
											tile.Children(func() {
												// TODO(mygo 1.0): .Gap(t.Space(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(0))).Children(func() {
													labsticker.RenderSticker(spec.ID, nil, labsticker.StickerOptions{
														TargetHeightDIP: 42,
														BorderDIP:       3.0,
													})
													// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
													ui.Text(spec.Title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
												})
											})
										}
									})
								}
							})
						}

						// 3. Storage Location & Dates
						// UI-13: When already placed inside a storage box (e.g. -80°C freezer box),
						// hide the redundant manual "存放柜层" & freezer quick-picker to avoid confusion.
						w.EnsurePantryBoxesLoaded()
						activeBox, placedInBox := w.FindPantryBox(w.pantryDraftMeta.BoxID)
						if placedInBox {
							w.PantryLocation = FormatBoxLocation(activeBox.ZoneKey, activeBox.Name, w.pantryDraftMeta.BoxSlot)
						}
						// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								secTitle := "存放位置与效期记录"
								if placedInBox {
									secTitle = "盒内定位与效期记录"
								}
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(secTitle).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
								ui.Spacer()
								if placedInBox {
									components.Badge(fmt.Sprintf("%s · %s · 孔位 %s", ZoneDisplayPrefix(activeBox.ZoneKey), activeBox.Name, firstNonEmptyStr(w.pantryDraftMeta.BoxSlot, "未选")), components.BadgeOptions{Tone: components.BadgeAccent})
								} else {
									curZoneKey := ""
									if strings.TrimSpace(w.PantryLocation) != "" {
										curZoneKey, _, _ = pantryZoneCategory(w.PantryLocation)
									}
									for _, zp := range []struct {
										zoneKey string
										preset  string
									}{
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
										if components.Button(zp.preset, variant).Shrink(0).Clicked() {
											w.PantryLocation = zp.preset
										}
									}
								}
							})
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								if !placedInBox {
									// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Column().Style(s.Grow(2), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text("存放柜层").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										components.TextBox(&w.PantryLocation, components.TextBoxOptions{}).
											Placeholder("点击上方温区或填写位置（留空归常温避光）")
									})
								}
								// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("购入日期").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									components.TextBox(&w.PantryPurchasedOn, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD")
								})
								// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("开封日期").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									components.TextBox(&w.PantryOpenedOn, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD")
								})
								// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Width(float32(tok.Spacing48)*2.0), s.Gap(t.Space(1))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("保质期(天)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									components.TextBox(&w.PantryShelfLifeDays, components.TextBoxOptions{}).Placeholder("365")
								})
							})

							// Optional nested Box / Rack & Slot placement row
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if len(w.PantryBoxes) > 0 {
								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(t.Space(2))).Children(func() {
									// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Column().Style(s.Grow(2), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text("放入收纳盒 / 离心管架（可选）").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										boxSel := components.Select(&w.pantryDraftMeta.BoxID)
										boxSel.Trigger.Children(func() {
											lbl := "独立摆放（不放入盒子）"
											if bx, ok := w.FindPantryBox(w.pantryDraftMeta.BoxID); ok {
												lbl = fmt.Sprintf("%s · %s (%d×%d)", ZoneDisplayPrefix(bx.ZoneKey), bx.Name, bx.Rows, bx.Cols)
											}
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"))
										})
										boxSel.Popup(func(panel ui.Element) {
											// TODO(mygo 1.0): .MaxHeight(float32(tok.Spacing48) * 5.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(float32(tok.Spacing48)*5.2)).Children(func() {
												ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
													noneItem := boxSel.Item("")
													noneItem.Children(func() {
														// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
														ui.Text("独立摆放（不放入盒子）").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
													})
													if noneItem.Clicked() {
														w.pantryDraftMeta.BoxID = ""
														w.pantryDraftMeta.BoxSlot = ""
														w.pantryDraftMeta.BoxSlots = nil
													}
													for _, bx := range w.PantryBoxes {
														bx := bx
														it := boxSel.Item(bx.ID)
														it.Children(func() {
															// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
															ui.Textf("%s · %s (%d×%d)", ZoneDisplayPrefix(bx.ZoneKey), bx.Name, bx.Rows, bx.Cols).
																Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
														})
														if it.Clicked() {
															w.pantryDraftMeta.BoxID = bx.ID
															if w.pantryDraftMeta.BoxSlot == "" {
																w.pantryDraftMeta.BoxSlot = w.FirstEmptyBoxSlot(bx)
															}
															w.PantryLocation = FormatBoxLocation(bx.ZoneKey, bx.Name, w.pantryDraftMeta.BoxSlot)
														}
													}
												})
											})
										})
									})
									if bx, ok := w.FindPantryBox(w.pantryDraftMeta.BoxID); ok {
										// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.0) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Column().Style(s.Width(float32(tok.Spacing48)*2.0), s.Gap(t.Space(1))).Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("盒内孔位").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
											components.TextBox(&w.pantryDraftMeta.BoxSlot, components.TextBoxOptions{}).Placeholder("如 C2")
										})
										if components.Button("选空位", components.ButtonSecondary).Clicked() {
											if free := w.FirstEmptyBoxSlot(bx); free != "" {
												w.pantryDraftMeta.BoxSlot = free
												w.PantryLocation = FormatBoxLocation(bx.ZoneKey, bx.Name, free)
											}
										}
									}
								})
							}
						})

						// 4. Manuals / Datasheets Upload + Vendor Product URL
						// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(lucide.FileText()).Size(t.Space(4), t.Space(4)).Style(s.TextColor(tok.Accent))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("说明书与产品网址").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
								ui.Spacer()
								if len(w.pantryDraftMeta.Manuals) > 0 {
									components.Badge(fmt.Sprintf("%d 份文档", len(w.pantryDraftMeta.Manuals)), components.BadgeOptions{Tone: components.BadgeAccent})
								}
							})

							// Vendor / Catalog URL row
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
									components.TextBox(&w.pantryDraftMeta.ProductURL, components.TextBoxOptions{
										LeadingIcon: lucide.Globe(),
									}).Placeholder("官网产品页 / 说明书链接（https://...）")
								})
								if host := extractURLHost(w.pantryDraftMeta.ProductURL); host != "" {
									components.Badge(host, components.BadgeOptions{Tone: components.BadgeNeutral})
								}
								if components.Button("打开网页", components.ButtonSecondary).Clicked() {
									_ = w.ValidateAndOpenProductURL(w.pantryDraftMeta.ProductURL)
								}
							})

							// Manual / COA / SDS upload dropzone + file list
							// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							dropBox := ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2)))
							dropBox.Children(func() {
								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Icon(lucide.Upload()).Size(t.Space(4), t.Space(4)).Style(s.TextColor(tok.TextMuted))
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("拖入或选择试剂说明书、COA 质检单、SDS (PDF / 图片 / Word)").
										Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
									if components.Button("上传说明书", components.ButtonSecondary).Clicked() && w.Callbacks.PickManualFiles != nil {
										if paths, err := w.Callbacks.PickManualFiles(); err == nil && len(paths) > 0 {
											_ = w.AttachManualFiles(paths)
										}
									}
								})
								// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
								for _, manual := range w.pantryDraftMeta.Manuals {
									manual := manual
									// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(1), t.Space(2)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
										components.FileIcon(manual.FileName)
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										ui.Text(manual.FileName).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
										if manual.SizeBytes > 0 {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text(formatByteSize(manual.SizeBytes)).Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
										}
										if components.Button("查阅", components.ButtonGhost).Clicked() {
											_ = w.OpenManualFile(manual)
										}
										if components.IconButton(lucide.Trash(), "移除说明书", components.IconButtonCompact).Clicked() {
											w.RemoveManualFile(manual.ID)
										}
									})
								}
							})
							// TODO(mygo 1.0): DroppedFiles() is gone: use .OnFileDrop(func(files []string) { … })
							if dropped := dropBox.DroppedFiles(); len(dropped) > 0 {
								_ = w.AttachManualFiles(dropped)
							}
						})

						// 5. Reagent Engine: Remaining Qty, Low-Stock Threshold, Restock Date & Ledger Transactions
						// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Icon(lucide.Gauge()).Size(t.Space(4), t.Space(4)).Style(s.TextColor(tok.Accent))
								// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("库存余量、计划补货与领用流水").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
								if w.pantryDraftMeta.LowStockThreshold > 0 && w.pantryDraftMeta.RemainingQty <= w.pantryDraftMeta.LowStockThreshold {
									kit.Badge("低库存预警", components.BadgeOptions{Tone: components.BadgeWarning})
								}
							})
							if w.pantryDraftMeta.QtyUnit == "" {
								w.pantryDraftMeta.QtyUnit = "mL"
							}
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.End), s.Gap(t.Space(2))).Children(func() {
								ui.Column().Style(s.Gap(4)).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("当前余量").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
									kit.ScrubNumber("rg-rem-qty", tok, &w.pantryDraftMeta.RemainingQty, kit.ScrubOptions{
										Unit: w.pantryDraftMeta.QtyUnit, Min: 0, Max: 100000, Step: 0.5, Decimals: 1, Width: float32(tok.Spacing48) * 2.6,
									})
								})
								// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.3) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Width(float32(tok.Spacing48)*1.3), s.Gap(4)).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("单位").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
									components.TextBox(&w.pantryDraftMeta.QtyUnit, components.TextBoxOptions{}).Placeholder("mL")
								})
								ui.Column().Style(s.Gap(4)).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("低库存警戒线").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
									kit.ScrubNumber("rg-low-thr", tok, &w.pantryDraftMeta.LowStockThreshold, kit.ScrubOptions{
										Unit: w.pantryDraftMeta.QtyUnit, Min: 0, Max: 10000, Step: 0.5, Decimals: 1, Width: float32(tok.Spacing48) * 2.6,
									})
								})
								// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 2.9) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Width(float32(tok.Spacing48)*2.9), s.Gap(4)).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("计划补货 (日历)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
									components.TextBox(&w.pantryDraftMeta.RestockBy, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD")
								})
							})
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								if components.Button("- 记领用 1 份", components.ButtonSecondary).Clicked() {
									reagent.ApplyTransaction(&w.pantryDraftMeta.RemainingQty, &w.pantryDraftMeta.StockLedger, reagent.StockTx{
										Kind: reagent.TxOut, Delta: -1, Unit: w.pantryDraftMeta.QtyUnit, Note: "实验领用",
									})
								}
								if components.Button("+ 记入库 5 份", components.ButtonSecondary).Clicked() {
									reagent.ApplyTransaction(&w.pantryDraftMeta.RemainingQty, &w.pantryDraftMeta.StockLedger, reagent.StockTx{
										Kind: reagent.TxIn, Delta: 5, Unit: w.pantryDraftMeta.QtyUnit, Note: "采购入库",
									})
								}
								// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Textf("最近流水：%s %s%.1f %s（%s）",
										reagent.TxKindLabel(last.Kind), sign, absDelta, last.Unit, last.DateYMD).
										Style(s.FontSize(float32(tok.TextMeta)), s.FontFeatures("tnum"), s.TextColor(tok.TextMuted))
								}
							})
						})

						// 6. Notes
						// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("配制与存放备注").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							components.TextBox(&w.pantryDraftMeta.Notes, components.TextBoxOptions{}).
								Placeholder("如分装体积、避免反复冻融、配制比例…")
						})
					})
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if w.pantryDialogErr != "" {
					// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2), t.Space(3)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.DangerBg), s.BorderWidth(1), s.BorderColor(tok.Danger), s.Align(s.Center)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(w.pantryDialogErr).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
					})
				}

				// Footer action bar: 001 single Primary CTA + 009 inline delete Popconfirm
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if w.PantryID != "" {
						if !w.pantryConfirmDel {
							if components.Button("删除试剂", components.ButtonGhost).Clicked() {
								w.pantryConfirmDel = true
							}
						} else {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("确认从台账移除？").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
							if components.Button("确认删除", components.ButtonSecondary).Clicked() {
								if it, ok := findPantryItemByID(w.Pantry.Items, w.PantryID); ok {
									w.DeletePantry(it)
								}
								w.PantryDialogOpen = false
								w.pantryConfirmDel = false
							}
							// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
							if components.Button(c.Key("pantry-del-cancel"), "取消", components.ButtonGhost).Clicked() {
								w.pantryConfirmDel = false
							}
						}
					}
					ui.Spacer()
					if components.Button(c.Key("pantry-dlg-cancel"), "取消", components.ButtonSecondary).Clicked() {
						w.PantryDialogOpen = false
						w.pantryConfirmDel = false
						w.pantryDialogErr = ""
					}
					if components.Button(c.Key("pantry-dlg-save"), "保存试剂档案", components.ButtonPrimary).Clicked() {
						_ = w.SavePantryDetail()
					}
				})
			})
		})
	})
}

func (w *Workspace) renderMobilePantryDetailPage(tok theme.Tokens, title string) {
	c := ui.Current()
	t := c.Theme()
	// TODO(mygo 1.0): c.SafeArea() returns a ui.Reader[ui.Insets] in 1.0: read it with Get in a binding to follow it
	topSafe, rightSafe, bottomSafe, leftSafe := c.SafeArea()
	// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("mb-rg-root").Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Canvas)).Modal().Children(func() {
		// Full-Screen Form Navigation Bar: Cancel | Title | Primary Save
		// TODO(mygo 1.0): .Padding(t.Space(2) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MinHeight(t.Space(12) + topSafe) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2)+topSafe, t.Space(4)+rightSafe, t.Space(2), t.Space(4)+leftSafe), s.MinHeight(t.Space(12)+topSafe), s.Align(s.Center), s.Gap(t.Space(2)), s.Background(tok.Surface)).Children(func() {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			if components.Button(c.Key("mb-pantry-dlg-cancel"), "取消", components.ButtonGhost).Shrink(0).Clicked() {
				w.PantryDialogOpen = false
				w.pantryConfirmDel = false
				w.pantryDialogErr = ""
			}
			// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
			if components.Button(c.Key("mb-pantry-dlg-save"), "保存试剂档案", components.ButtonPrimary).Shrink(0).Clicked() {
				_ = w.SavePantryDetail()
			}
		})
		// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))

		// Clipped Single-Column Scroll Body
		ui.ScrollView().Key("mb-rg-scroll").Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			// TODO(mygo 1.0): .Padding(t.Space(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(4), t.Space(4)+rightSafe, t.Space(8)+bottomSafe, t.Space(4)+leftSafe), s.Gap(t.Space(3))).Children(func() {
				isBio := w.pantryDraftMeta.ItemType == "biosample"
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.FlaskConical()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(s.TextColor(tok.Accent))
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("台账状态").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0))
					if w.PantryID != "" {
						if curItem, ok := findPantryItemByID(w.Pantry.Items, w.PantryID); ok {
							kit.Badge(pantryItemStatus(curItem), components.BadgeOptions{Tone: detailStatusTone(curItem.Status)})
						} else {
							kit.Badge("在库试剂", components.BadgeOptions{Tone: components.BadgeNeutral})
						}
					} else {
						kit.Badge("新试剂上架", components.BadgeOptions{Tone: components.BadgeAccent})
					}
				})

				// 1. Compact Mobile Sticker + Identity Card
				// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(3))).Children(func() {
						customImg := w.loadCustomStickerImage(w.pantryDraftMeta.CustomStickerRel)
						labsticker.RenderSticker(w.pantryDraftMeta.VesselID, customImg, labsticker.StickerOptions{
							TargetHeightDIP: 56,
							BorderDIP:       3.5,
							Exhausted:       w.pantryStatusIdx == 2,
						})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
							if spec, ok := labsticker.Lookup(w.pantryDraftMeta.VesselID); ok {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(spec.Title).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"))
							}
							btnLabel := "更换器皿贴纸"
							if w.pantryPickerOpen {
								btnLabel = "收起贴纸库"
							}
							if components.Button(c.Key("mb-rg-sticker"), btnLabel, components.ButtonSecondary).Clicked() {
								w.pantryPickerOpen = !w.pantryPickerOpen
							}
						})
					})

					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if w.pantryPickerOpen {
						// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("选择容器样式").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
								if components.Button(c.Key("mb-rg-custom-stk"), "上传自定义图片", components.ButtonGhost).Clicked() && w.Callbacks.PickStickerImage != nil {
									if p, err := w.Callbacks.PickStickerImage(); err == nil && p != "" {
										if err := w.SetDraftCustomSticker(p); err != nil {
											w.pantryDialogErr = err.Error()
										}
									}
								}
							})
							specs := labsticker.AllVessels()
							const cols = 3
							for start := 0; start < len(specs); start += cols {
								end := min(start+cols, len(specs))
								// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
									for _, spec := range specs[start:end] {
										spec := spec
										chosen := w.pantryDraftMeta.CustomStickerRel == "" && w.pantryDraftMeta.VesselID == spec.ID
										bg, bd := tok.Elevated, tok.Border
										if chosen {
											bg, bd = tok.AccentSoftBg, tok.Accent
										}
										// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .Border(bd) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										tile := ui.ButtonBase().Key("mb-pick-vessel-"+string(spec.ID)).Label("选用 "+spec.Title).
											Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(t.Space(1)), s.Radius(float32(tok.ControlRadius)), s.Background(bg), s.BorderWidth(1), s.BorderColor(bd)).
											OnClick(func() {
												w.SelectDraftVessel(spec.ID)
											})
										tile.Children(func() {
											// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(1))).Children(func() {
												labsticker.RenderSticker(spec.ID, nil, labsticker.StickerOptions{
													TargetHeightDIP: 36,
													BorderDIP:       3.0,
												})
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Text(spec.Title).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
											})
										})
									}
								})
							}
						})
					}

					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("条目类型").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(2)).Children(func() {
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
								// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								btn := ui.ButtonBase().Key("mb-pantry-type-"+opt.key).Label(opt.lbl).
									Style(s.Grow(1), s.Basis(0), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)-1), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).
									OnClick(func() {
										w.pantryDraftMeta.ItemType = opt.key
										if opt.key == "biosample" && w.pantryDraftMeta.SampleKind == "" {
											w.pantryDraftMeta.SampleKind = "细胞株"
										}
									})
								btn.Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									txt := ui.Text(opt.lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
									if active {
										// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
										txt.Bold()
									}
								})
							}
						})
					})

					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
						nameLbl := "试剂 / 耗材名称 *"
						namePH := "例如：SYBR Green Premix Ex Taq (2×)"
						if isBio {
							nameLbl = "细胞株 / 菌株 / 样本名称 *"
							namePH = "例如：HUVEC / S. aureus ATCC 25923"
						}
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(nameLbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						components.TextBox(&w.PantryName, components.TextBoxOptions{}).Placeholder(namePH).FillWidth()
					})

					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if !isBio {
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("在库状态").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(2)).Children(func() {
								for idx, lbl := range []string{"未开封", "已开封", "已用尽"} {
									idx, lbl := idx, lbl
									active := w.pantryStatusIdx == idx
									bg, fg := s.Transparent, tok.TextMuted
									if active {
										bg, fg = tok.AccentSoftBg, tok.Accent
									}
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									seg := ui.ButtonBase().Key(fmt.Sprintf("mb-pantry-status-%d", idx)).Label(lbl).
										Style(s.Grow(1), s.Basis(0), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius)-1), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).
										OnClick(func() { w.pantryStatusIdx = idx })
									seg.Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										txt := ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
										if active {
											// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
											txt.Bold()
										}
									})
								}
							})
						})
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
							// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("品牌与货号 (Catalog #)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
								components.TextBox(&w.pantryDraftMeta.CatalogNo, components.TextBoxOptions{}).Placeholder("如 Takara RR820A").FillWidth()
							})
							// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("批次号 (Lot #)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.SingleLine(true))
								components.TextBox(&w.pantryDraftMeta.LotNo, components.TextBoxOptions{}).Placeholder("如 AJF1042A").FillWidth()
							})
						})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("货架标签说明").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							components.TextBox(&w.pantryDraftMeta.VolumeNote, components.TextBoxOptions{}).Placeholder("如 2 mL · 余 40%").FillWidth()
						})
					} else {
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("样本类别").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							// TODO(mygo 1.0): .Padding(float32(tok.Spacing4) * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4)*0.5), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(2)).Children(func() {
								for _, sk := range []string{"细胞株", "菌株", "质粒", "组织"} {
									sk := sk
									active := w.pantryDraftMeta.SampleKind == sk
									bg, fg := s.Transparent, tok.TextMuted
									if active {
										bg, fg = tok.AccentSoftBg, tok.Accent
									}
									// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius) - 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									seg := ui.ButtonBase().Key("mb-pantry-sk-"+sk).Label(sk).
										Style(s.Grow(1), s.Basis(0), s.Padding(float32(tok.Spacing4), float32(tok.Spacing4)), s.Radius(float32(tok.ControlRadius)-1), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).
										OnClick(func() { w.pantryDraftMeta.SampleKind = sk })
									seg.Children(func() {
										// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
										txt := ui.Text(sk).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(fg), s.SingleLine(true))
										if active {
											// TODO(mygo 1.0): .Bold is an attribute now: put s.Bold(…) in the element's Style, given a signal or a function of the state
											txt.Bold()
										}
									})
								}
							})
						})
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
							// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("代次 (Passage)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								components.TextBox(&w.pantryDraftMeta.Passage, components.TextBoxOptions{}).Placeholder("如 P4").FillWidth()
							})
							// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("冻存人 / 来源").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								components.TextBox(&w.pantryDraftMeta.Operator, components.TextBoxOptions{}).Placeholder("如 ATCC").FillWidth()
							})
						})
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
							// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("冻存液 / 保护体系").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								components.TextBox(&w.pantryDraftMeta.CryoMedium, components.TextBoxOptions{}).Placeholder("如 90% FBS + 10% DMSO").FillWidth()
							})
							// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text("浓度 / 细胞数").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
								components.TextBox(&w.pantryDraftMeta.Concentration, components.TextBoxOptions{}).Placeholder("如 1×10⁶ cells/mL").FillWidth()
							})
						})
					}
				})

				// 2. Storage Location & Dates
				w.EnsurePantryBoxesLoaded()
				activeBox, placedInBox := w.FindPantryBox(w.pantryDraftMeta.BoxID)
				if placedInBox {
					w.PantryLocation = FormatBoxLocation(activeBox.ZoneKey, activeBox.Name, w.pantryDraftMeta.BoxSlot)
				}
				// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
					secTitle := "存放位置与效期记录"
					if placedInBox {
						secTitle = "盒内定位与效期记录"
					}
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(secTitle).Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if placedInBox {
						components.Badge(fmt.Sprintf("%s · %s · 孔位 %s", ZoneDisplayPrefix(activeBox.ZoneKey), activeBox.Name, firstNonEmptyStr(w.pantryDraftMeta.BoxSlot, "未选")), components.BadgeOptions{Tone: components.BadgeAccent})
					} else {
						curZoneKey := ""
						if strings.TrimSpace(w.PantryLocation) != "" {
							curZoneKey, _, _ = pantryZoneCategory(w.PantryLocation)
						}
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(t.Space(2))).Children(func() {
							for _, zp := range []struct{ zoneKey, preset string }{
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
								if components.Button(zp.preset, variant).Clicked() {
									w.PantryLocation = zp.preset
								}
							}
						})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("存放柜层").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							components.TextBox(&w.PantryLocation, components.TextBoxOptions{}).
								Placeholder("点击上方温区或填写位置").FillWidth()
						})
					}
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("购入日期").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							components.TextBox(&w.PantryPurchasedOn, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD").FillWidth()
						})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("开封日期").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							components.TextBox(&w.PantryOpenedOn, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD").FillWidth()
						})
					})
					// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("保质期 (天)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
						components.TextBox(&w.PantryShelfLifeDays, components.TextBoxOptions{}).Placeholder("365").FillWidth()
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(w.PantryBoxes) > 0 {
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("放入收纳盒 / 离心管架（可选）").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							boxSel := components.Select(&w.pantryDraftMeta.BoxID)
							boxSel.Trigger.FillWidth().Children(func() {
								lbl := "独立摆放（不放入盒子）"
								if bx, ok := w.FindPantryBox(w.pantryDraftMeta.BoxID); ok {
									lbl = fmt.Sprintf("%s · %s (%d×%d)", ZoneDisplayPrefix(bx.ZoneKey), bx.Name, bx.Rows, bx.Cols)
								}
								// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(lbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text), s.SingleLine(true), s.Ellipsis("…"))
							})
							boxSel.Popup(func(panel ui.Element) {
								// TODO(mygo 1.0): .MaxHeight(float32(tok.Spacing48) * 5.2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(float32(tok.Spacing48)*5.2)).Children(func() {
									ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
										noneItem := boxSel.Item("")
										noneItem.Children(func() {
											// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
											ui.Text("独立摆放（不放入盒子）").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
										})
										if noneItem.Clicked() {
											w.pantryDraftMeta.BoxID = ""
											w.pantryDraftMeta.BoxSlot = ""
											w.pantryDraftMeta.BoxSlots = nil
										}
										for _, bx := range w.PantryBoxes {
											bx := bx
											it := boxSel.Item(bx.ID)
											it.Children(func() {
												// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
												ui.Textf("%s · %s (%d×%d)", ZoneDisplayPrefix(bx.ZoneKey), bx.Name, bx.Rows, bx.Cols).
													Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Text))
											})
											if it.Clicked() {
												w.pantryDraftMeta.BoxID = bx.ID
												if w.pantryDraftMeta.BoxSlot == "" {
													w.pantryDraftMeta.BoxSlot = w.FirstEmptyBoxSlot(bx)
												}
												w.PantryLocation = FormatBoxLocation(bx.ZoneKey, bx.Name, w.pantryDraftMeta.BoxSlot)
											}
										}
									})
								})
							})
						})
						if bx, ok := w.FindPantryBox(w.pantryDraftMeta.BoxID); ok {
							// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(t.Space(2))).Children(func() {
								// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
									// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text("盒内孔位").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
									components.TextBox(&w.pantryDraftMeta.BoxSlot, components.TextBoxOptions{}).Placeholder("如 C2").FillWidth()
								})
								if components.Button(c.Key("mb-rg-pick-slot"), "选空位", components.ButtonSecondary).Clicked() {
									if free := w.FirstEmptyBoxSlot(bx); free != "" {
										w.pantryDraftMeta.BoxSlot = free
										w.PantryLocation = FormatBoxLocation(bx.ZoneKey, bx.Name, free)
									}
								}
							})
						}
					}
				})

				// 3. Manuals & Vendor URL
				// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.FileText()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(s.TextColor(tok.Accent))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("说明书与产品网址").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
						if len(w.pantryDraftMeta.Manuals) > 0 {
							components.Badge(fmt.Sprintf("%d 份文档", len(w.pantryDraftMeta.Manuals)), components.BadgeOptions{Tone: components.BadgeAccent})
						}
					})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
						ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							components.TextBox(&w.pantryDraftMeta.ProductURL, components.TextBoxOptions{
								LeadingIcon: lucide.Globe(),
							}).Placeholder("官网产品页链接（https://...）").FillWidth()
						})
						if components.Button(c.Key("mb-rg-open-url"), "打开网页", components.ButtonSecondary).Shrink(0).Clicked() {
							_ = w.ValidateAndOpenProductURL(w.pantryDraftMeta.ProductURL)
						}
					})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("说明书 / COA / SDS (PDF · 图片)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.Grow(1), s.MinWidth(0))
						if components.Button(c.Key("mb-rg-upload"), "上传说明书", components.ButtonSecondary).Clicked() && w.Callbacks.PickManualFiles != nil {
							if paths, err := w.Callbacks.PickManualFiles(); err == nil && len(paths) > 0 {
								_ = w.AttachManualFiles(paths)
							}
						}
					})
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					for _, manual := range w.pantryDraftMeta.Manuals {
						manual := manual
						// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
							components.FileIcon(manual.FileName)
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(manual.FileName).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
							if components.Button("查阅", components.ButtonGhost).Clicked() {
								_ = w.OpenManualFile(manual)
							}
							if components.IconButton(lucide.Trash(), "移除说明书", components.IconButtonCompact).Clicked() {
								w.RemoveManualFile(manual.ID)
							}
						})
					}
				})

				// 4. Stock Ledger
				if w.pantryDraftMeta.QtyUnit == "" {
					w.pantryDraftMeta.QtyUnit = "mL"
				}
				// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(2))).Children(func() {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(lucide.Gauge()).Size(float32(tok.IconMd), float32(tok.IconMd)).Style(s.TextColor(tok.Accent))
						// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("库存余量、计划补货与领用流水").Style(s.FontSize(float32(tok.TextBody)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
						if w.pantryDraftMeta.LowStockThreshold > 0 && w.pantryDraftMeta.RemainingQty <= w.pantryDraftMeta.LowStockThreshold {
							kit.Badge("低库存预警", components.BadgeOptions{Tone: components.BadgeWarning})
						}
					})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.End), s.Gap(t.Space(2))).Children(func() {
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("当前余量").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							kit.ScrubNumber("mb-rg-rem-qty", tok, &w.pantryDraftMeta.RemainingQty, kit.ScrubOptions{
								Unit: w.pantryDraftMeta.QtyUnit, Min: 0, Max: 100000, Step: 0.5, Decimals: 1, Width: float32(tok.Spacing48) * 2.8,
							})
						})
						// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 1.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(float32(tok.Spacing48)*1.6), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("单位").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							components.TextBox(&w.pantryDraftMeta.QtyUnit, components.TextBoxOptions{}).Placeholder("mL").FillWidth()
						})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("低库存警戒线").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							kit.ScrubNumber("mb-rg-low-thr", tok, &w.pantryDraftMeta.LowStockThreshold, kit.ScrubOptions{
								Unit: w.pantryDraftMeta.QtyUnit, Min: 0, Max: 10000, Step: 0.5, Decimals: 1, Width: float32(tok.Spacing48) * 2.8,
							})
						})
						// TODO(mygo 1.0): .MinWidth(float32(tok.Spacing48) * 2.6) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MinWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Grow(1), s.MinWidth(float32(tok.Spacing48)*2.6), s.Gap(t.Space(1))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("计划补货 (日历)").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							components.TextBox(&w.pantryDraftMeta.RestockBy, components.TextBoxOptions{}).Placeholder("YYYY-MM-DD").FillWidth()
						})
					})
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
						if components.Button(c.Key("mb-rg-tx-out"), "- 记领用 1 份", components.ButtonSecondary).Clicked() {
							reagent.ApplyTransaction(&w.pantryDraftMeta.RemainingQty, &w.pantryDraftMeta.StockLedger, reagent.StockTx{
								Kind: reagent.TxOut, Delta: -1, Unit: w.pantryDraftMeta.QtyUnit, Note: "实验领用",
							})
						}
						if components.Button(c.Key("mb-rg-tx-in"), "+ 记入库 5 份", components.ButtonSecondary).Clicked() {
							reagent.ApplyTransaction(&w.pantryDraftMeta.RemainingQty, &w.pantryDraftMeta.StockLedger, reagent.StockTx{
								Kind: reagent.TxIn, Delta: 5, Unit: w.pantryDraftMeta.QtyUnit, Note: "采购入库",
							})
						}
					})
				})

				// 5. Notes
				// TODO(mygo 1.0): .Padding(t.Space(3)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(t.Space(3)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(t.Space(1))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("配制与存放备注").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
					components.TextBox(&w.pantryDraftMeta.Notes, components.TextBoxOptions{}).
						Placeholder("如分装体积、避免反复冻融…").FillWidth()
				})

				renderLinkedExperimentsCard(tok, "mb-pantry-linked-"+w.PantryID, w.pantryLinkedDocs(), func(relPath, docTitle string) {
					w.PantryDialogOpen = false
					if w.Callbacks.OnOpenLinkedDoc != nil {
						w.Callbacks.OnOpenLinkedDoc(relPath, docTitle)
					}
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if w.pantryDialogErr != "" {
					// TODO(mygo 1.0): .Padding(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Padding(t.Space(2), t.Space(3)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.DangerBg), s.BorderWidth(1), s.BorderColor(tok.Danger)).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(w.pantryDialogErr).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
					})
				}

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if w.PantryID != "" {
					// TODO(mygo 1.0): .Gap(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(t.Space(2))).Children(func() {
						if !w.pantryConfirmDel {
							if components.Button("删除试剂", components.ButtonGhost).Clicked() {
								w.pantryConfirmDel = true
							}
						} else {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("确认从台账移除？").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText))
							if components.Button("确认删除", components.ButtonSecondary).Clicked() {
								if it, ok := findPantryItemByID(w.Pantry.Items, w.PantryID); ok {
									w.DeletePantry(it)
								}
								w.PantryDialogOpen = false
								w.pantryConfirmDel = false
							}
							if components.Button(c.Key("mb-pantry-del-cancel"), "取消", components.ButtonGhost).Clicked() {
								w.pantryConfirmDel = false
							}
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
