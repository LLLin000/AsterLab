package tools

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"asterlab-mygo-prototype/internal/assays"
	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/blocks"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
	"asterlab-mygo-prototype/modules/runs"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/LLLin000/asterui/icons/lucide"
)

type Tool string

const (
	ToolPantry   Tool = "pantry"
	ToolSOP      Tool = "sop"
	ToolPlate    Tool = "plate"
	ToolDilution Tool = "dilution"
)

const (
	SubTargetShelf    = "shelf"
	SubTargetTable    = "table"
	SubTargetBoxes    = "boxes"
	SubTargetVivarium = "vivarium"
)

const (
	WritebackModeInsert = "insert"
	WritebackModeUpdate = "update"
)

// ToolWritebackTarget binds an explicit experiment document target (never inferred
// from the currently active UI tab) when writing tool outputs back to an experiment.
type ToolWritebackTarget struct {
	DocumentPath    string `json:"documentPath"`
	StepID          string `json:"stepId,omitempty"`
	AnchorID        string `json:"anchorId,omitempty"`
	Mode            string `json:"mode,omitempty"` // "insert" | "update"
	ExpectedDocHash string `json:"expectedDocHash,omitempty"`
	TargetKind      string `json:"targetKind,omitempty"`
	TargetSchema    int    `json:"targetSchema,omitempty"`
}

type WritebackPayloadKind string

const (
	WritebackPayloadBlock WritebackPayloadKind = "block"
	WritebackPayloadPlate WritebackPayloadKind = "plate"
)

// WritebackPreview holds a pending tool output awaiting explicit user confirmation.
type WritebackPreview struct {
	Target      ToolWritebackTarget
	PayloadKind WritebackPayloadKind
	Summary     string
	Block       map[string]any
	PlateSource string
	PlateID     string
}

type WritebackStepOption struct {
	ID    string
	Title string
}

type WritebackDocOption struct {
	RelPath string
	Title   string
	DocHash string
	Steps   []WritebackStepOption
}

type Draft struct {
	Block *blocks.Instance
	Assay *assays.Design
}

// LinkedDocRef is a lightweight read-only projection of an .asterml experiment
// referencing a Pantry reagent or Vivarium cage (ADR-0003 Track E).
type LinkedDocRef struct {
	RelPath string
	Title   string
	Date    string
	Status  string
}

type Callbacks struct {
	UseInDesigner          func(blocks.Instance)
	UseAsterPlate          func(source string, plateID string)
	InsertAsterBlock       func(block map[string]any)
	ListSOPs               func() []SOPEntry
	ExportSOPPDF           func(title, source string)
	CreateDesignFromSOP    func(title, source string)
	ListPantry             func() (runs.PantryLedger, error)
	UpsertPantry           func(runs.PantryUpsert) (runs.PantryItem, error)
	DeletePantry           func(runs.PantryDelete) error
	ExportPantry           func() (runs.PantryLabels, error)
	LoadPantryMeta         func() (map[string]PantryItemMeta, error)
	SavePantryMeta         func(map[string]PantryItemMeta) error
	LoadPantryBoxes        func() ([]PantryBox, error)
	SavePantryBoxes        func([]PantryBox) error
	LoadVivarium           func() ([]VivariumCage, error)
	SaveVivarium           func([]VivariumCage) error
	PickManualFiles        func() ([]string, error)
	PickStickerImage       func() (string, error)
	ImportPantryFile       func(itemKey, srcPath string) (storedRel, fileName string, sizeBytes int64, err error)
	ResolvePantryFile      func(storedRel string) string
	OpenLocalFile          func(absPath string) error
	OpenExternalURL        func(rawURL string) error
	LoadPlateHistory       func() ([]PlateHistoryEntry, error)
	SavePlateHistory       func([]PlateHistoryEntry) error
	SavePlateFile          func(defaultName, format string, data []byte) (string, error)
	CreateDraft            func(Draft)
	OnToast                func(kit.Toast)
	OnScheduleChanged      func()
	OnMobilePullRefresh    func(c *ui.Context, el ui.Element)
	LinkedDocsForPantry    func(codes ...string) []LinkedDocRef
	LinkedDocsForCage      func(codes ...string) []LinkedDocRef
	OnOpenLinkedDoc        func(relPath, title string)
	WritebackToTarget      func(target ToolWritebackTarget, preview WritebackPreview) error
	ListWritebackTargets   func() []WritebackDocOption
	LookupWritebackDocHash func(docPath string) string
}

// Workspace holds editable tool drafts until an explicit handoff action.
type Workspace struct {
	Active               Tool
	Plate                blocks.Plate
	PlateFormat          int
	PlateTopology        string
	ActivePlatePreset    string
	plateDoc             *asterdoc.Document
	plateView            *asterdoc.View
	PlateHistory         []PlateHistoryEntry
	currentHistoryID     string
	ActiveSOPID          string
	sopView              *asterdoc.View
	sopViewKey           string
	sopDocErr            string
	BenchCalc            BenchCalcState
	Group                string
	Stock, Final, Volume string
	Error                string
	Status               string
	NextDraftID          uint64
	Callbacks            Callbacks

	Pantry                    runs.PantryLedger
	PantryID                  string
	PantryName                string
	PantryLocation            string
	PantryPurchasedOn         string
	PantryOpenedOn            string
	PantryShelfLifeDays       string
	PantryOpenedShelfLifeDays *uint32
	PantryExhausted           bool
	PantryLoaded              bool
	PantryRetry               func()
	PantryExportJSON          string

	// Sticker shelf & reagent archive metadata
	PantryMeta         map[string]PantryItemMeta
	pantryMetaLoaded   bool
	pantrySearch       string
	pantryZoneFilter   string
	pantryViewTab      int
	PantryDialogOpen   bool
	pantryPickerOpen   bool
	pantryConfirmDel   bool
	pantryDialogErr    string
	pantryStatusIdx    int
	pantryDraftMeta    PantryItemMeta
	pantryCustomImages map[string]pantryImageCacheEntry

	// Level 2 Storage Boxes & Tube Racks (冻存盒 / EP 盒 / 离心管架 / PCR 盒)
	PantryBoxes         []PantryBox
	pantryBoxesLoaded   bool
	activeBoxID         string
	selectedBoxSlot     string
	boxMoveItemID       string
	boxMoveFromSlot     string
	PantryBoxDialogOpen bool
	boxDraft            PantryBox
	boxDraftRowsStr     string
	boxDraftColsStr     string
	boxDialogErr        string
	boxConfirmDel       bool
	boxEditingID        string

	// Level 3 Vivarium (动物房: 实验动物笼卡与繁育/福利/伦理合规台账)
	pantryDomainTab      int // 0 = 试剂耗材, 1 = 动物房
	VivariumCages        []VivariumCage
	vivariumLoaded       bool
	vivariumViewTab      int // 0 = 笼架视图, 1 = 动物台账
	vivariumSearch       string
	vivariumFilter       string // ""|"all"|"SPF"|"in_study"|"quarantine_breeding"|"density_alert"
	VivariumDialogOpen   bool
	vivariumDraft        VivariumCage
	vivariumMaleF        float64
	vivariumFemaleF      float64
	vivariumWeightF      float64
	vivariumEditingID    string
	vivariumDialogErr    string
	vivariumHoldDelReady bool
	vivariumFilterState  kit.FilterBarState
	VivariumPeekOpen     bool
	vivariumPeekID       string
	lastDeletedCage      *VivariumCage
	lastDeletedCageIdx   int
	vivariumMsKindIdx    int // 0=收样取材, 1=计划称重, 2=造模给药
	vivariumMsDateDraft  string
	vivariumMsTitleDraft string

	// Explicit writeback context & preview/confirm state (never inferred from active tab)
	WritebackTarget      ToolWritebackTarget
	PendingWriteback     *WritebackPreview
	WritebackConfirmOpen bool
	WritebackErr         string
}

func New(cb Callbacks) *Workspace {
	w := &Workspace{
		Active:    ToolPantry,
		Plate:     blocks.NewPlate(),
		Stock:     "100",
		Final:     "10",
		Volume:    "100",
		BenchCalc: defaultBenchCalcState(),
		Callbacks: cb,
	}
	w.initPlateStudio()
	w.ReloadPantry()
	w.EnsurePantryMetaLoaded()
	w.EnsurePantryBoxesLoaded()
	w.EnsureVivariumLoaded()
	return w
}

func (w *Workspace) ReloadPantry() {
	if w.Callbacks.ListPantry == nil {
		return
	}
	ledger, err := w.Callbacks.ListPantry()
	if err != nil {
		w.Error, w.Status = err.Error(), ""
		w.PantryRetry = w.ReloadPantry
		return
	}
	w.Pantry, w.PantryLoaded = ledger, true
	w.Error, w.Status, w.PantryRetry = "", "", nil
}

// ResetPantryState clears all cached pantry ledger, metadata, box, and dialog state
// and reloads fresh data from the currently active Vault/callbacks.
func (w *Workspace) ResetPantryState() {
	w.Pantry = runs.PantryLedger{}
	w.PantryLoaded = false
	w.PantryMeta = nil
	w.pantryMetaLoaded = false
	w.PantryBoxes = nil
	w.pantryBoxesLoaded = false
	w.pantryCustomImages = nil
	w.activeBoxID = ""
	w.selectedBoxSlot = ""
	w.boxMoveItemID = ""
	w.boxMoveFromSlot = ""
	w.PantryDialogOpen = false
	w.PantryBoxDialogOpen = false
	w.pantryPickerOpen = false
	w.pantryConfirmDel = false
	w.boxConfirmDel = false
	w.pantryDialogErr = ""
	w.boxDialogErr = ""
	w.PantryExportJSON = ""
	w.Error = ""
	w.Status = ""
	w.ReloadPantry()
	w.EnsurePantryMetaLoaded()
	w.EnsurePantryBoxesLoaded()
}

func (w *Workspace) SavePantry() {
	w.PantryRetry = nil
	if w.Callbacks.UpsertPantry == nil {
		return
	}
	name := strings.TrimSpace(w.PantryName)
	if name == "" {
		w.Error, w.Status = "请输入名称", ""
		return
	}
	var days *uint32
	if value := strings.TrimSpace(w.PantryShelfLifeDays); value != "" {
		n, err := strconv.ParseUint(value, 10, 32)
		if err != nil || n == 0 {
			w.Error, w.Status = "保质期请输入正整数天数", ""
			return
		}
		d := uint32(n)
		days = &d
	}
	input := runs.PantryUpsert{
		ID: w.PantryID, Name: name, Location: strings.TrimSpace(w.PantryLocation),
		PurchasedOn: strings.TrimSpace(w.PantryPurchasedOn), OpenedOn: strings.TrimSpace(w.PantryOpenedOn),
		ShelfLifeDays: days, OpenedShelfLifeDays: w.PantryOpenedShelfLifeDays,
		Exhausted: w.PantryExhausted,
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
	if _, err := w.Callbacks.UpsertPantry(input); err != nil {
		w.Error, w.Status = err.Error(), ""
		w.PantryRetry = w.SavePantry
		return
	}
	w.clearPantryForm()
	w.ReloadPantry()
	if w.Error == "" {
		w.Status = "已保存"
	}
}

func (w *Workspace) EditPantry(item runs.PantryItem) {
	w.PantryID, w.PantryName, w.PantryLocation = item.ID, item.Name, item.Location
	w.PantryPurchasedOn, w.PantryOpenedOn, w.PantryExhausted = item.PurchasedOn, item.OpenedOn, item.Exhausted
	w.PantryOpenedShelfLifeDays = item.OpenedShelfLifeDays
	w.PantryShelfLifeDays = ""
	if item.ShelfLifeDays != nil {
		w.PantryShelfLifeDays = strconv.FormatUint(uint64(*item.ShelfLifeDays), 10)
	}
	w.Error, w.Status, w.PantryRetry = "", "", nil
}

func (w *Workspace) DeletePantry(item runs.PantryItem) {
	w.PantryRetry = nil
	if w.Callbacks.DeletePantry == nil {
		return
	}
	if err := w.Callbacks.DeletePantry(runs.PantryDelete{ID: item.ID, ExpectedRevision: &item.Revision}); err != nil {
		w.Error, w.Status = err.Error(), ""
		w.PantryRetry = func() { w.DeletePantry(item) }
		return
	}
	if w.PantryID == item.ID {
		w.clearPantryForm()
	}
	w.ReloadPantry()
}

func (w *Workspace) clearPantryForm() {
	w.PantryID, w.PantryName, w.PantryLocation = "", "", ""
	w.PantryPurchasedOn, w.PantryOpenedOn, w.PantryShelfLifeDays = "", "", ""
	w.PantryOpenedShelfLifeDays = nil
	w.PantryExhausted = false

}
func (w *Workspace) ExportPantryLabels() {
	w.PantryRetry, w.PantryExportJSON = nil, ""
	w.Error, w.Status = "", ""
	if w.Callbacks.ExportPantry == nil {
		return
	}
	labels, err := w.Callbacks.ExportPantry()
	if err != nil {
		w.Error, w.Status = err.Error(), ""
		w.PantryRetry = w.ExportPantryLabels
		return
	}
	data, err := json.MarshalIndent(labels, "", "  ")
	if err != nil {
		w.Error, w.Status = err.Error(), ""
		w.PantryRetry = w.ExportPantryLabels
		return
	}
	w.PantryExportJSON = string(data)
	w.Error, w.Status, w.PantryRetry = "", fmt.Sprintf("贴标清单已就绪 · %d 项", len(labels.Labels)), nil
}

func blockInstance(kind blocks.BlockType, props any) (blocks.Instance, error) {
	return blocks.NewInstance("tool-draft", blocks.Definition{ID: "tool." + string(kind), Version: 1, Type: kind, Props: props})
}

func (w *Workspace) plateDraft() (blocks.Instance, error) {
	return blockInstance(blocks.TypePlate96, w.Plate.Props)
}
func (w *Workspace) dilutionDraft() (blocks.Instance, error) {
	stock, e1 := strconv.ParseFloat(strings.TrimSpace(w.Stock), 64)
	final, e2 := strconv.ParseFloat(strings.TrimSpace(w.Final), 64)
	volume, e3 := strconv.ParseFloat(strings.TrimSpace(w.Volume), 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return blocks.Instance{}, fmt.Errorf("enter numeric concentrations and volume")
	}
	p := blocks.DilutionPropsFromInput(blocks.DilutionInput{StockConc: stock, FinalConc: final, FinalVol: volume})
	if !p.Valid {
		return blocks.Instance{}, fmt.Errorf("%s", p.Error)
	}
	return blockInstance(blocks.TypeDilutionCalculator, p)
}

// OpenTarget routes the unified Workbench directly to a tool and optional sub-target
// (e.g. Cryo Box boxID, "shelf", "vivarium", Plate preset, BenchCalc mode, or Examples SOP ID)
// while preserving all in-progress tool drafts across switches.
// Returns false if an unknown tool or missing target degraded to a safe root fallback.
func (w *Workspace) OpenTarget(tool Tool, subTarget string) bool {
	if w == nil {
		return false
	}
	normTool := Tool(strings.ToLower(strings.TrimSpace(string(tool))))
	sub := strings.TrimSpace(subTarget)
	w.Error = ""
	if w.PantryRetry == nil {
		w.Status = ""
	}

	switch normTool {
	case ToolPantry:
		w.Active = ToolPantry
		lowerSub := strings.ToLower(sub)
		switch {
		case sub == "", lowerSub == SubTargetShelf:
			w.pantryDomainTab = 0
			w.pantryViewTab = 0
			w.ClosePantryBox()
			return true
		case lowerSub == SubTargetTable:
			w.pantryDomainTab = 0
			w.pantryViewTab = 1
			w.ClosePantryBox()
			return true
		case lowerSub == SubTargetBoxes:
			w.pantryDomainTab = 0
			w.pantryViewTab = 0
			w.ClosePantryBox()
			return true
		case lowerSub == SubTargetVivarium:
			w.pantryDomainTab = 1
			w.ClosePantryBox()
			w.EnsureVivariumLoaded()
			return true
		case strings.HasPrefix(lowerSub, "vivarium:") || strings.HasPrefix(lowerSub, "cage:"):
			cageID := sub
			if idx := strings.Index(sub, ":"); idx >= 0 {
				cageID = strings.TrimSpace(sub[idx+1:])
			}
			w.ClosePantryBox()
			if !w.OpenVivariumCageByID(cageID) {
				w.Error = fmt.Sprintf("未找到动物笼卡 %q，已打开动物房列表", cageID)
				return false
			}
			return true
		case strings.HasPrefix(lowerSub, "item:") || strings.HasPrefix(lowerSub, "reagent:"):
			itemID := sub
			if idx := strings.Index(sub, ":"); idx >= 0 {
				itemID = strings.TrimSpace(sub[idx+1:])
			}
			w.ClosePantryBox()
			if !w.OpenPantryByID(itemID) {
				w.Error = fmt.Sprintf("未找到试剂 %q，已回到储藏室货架", itemID)
				return false
			}
			return true
		case strings.HasPrefix(lowerSub, "box:"):
			spec := strings.TrimSpace(sub[4:])
			boxID, slot := splitBoxTarget(spec)
			w.pantryDomainTab = 0
			w.pantryViewTab = 0
			if _, ok := w.FindPantryBox(boxID); !ok {
				w.ClosePantryBox()
				w.Error = fmt.Sprintf("未找到冻存盒 %q（可能已被删除），已回到储藏室货架", boxID)
				return false
			}
			w.OpenPantryBox(boxID, slot)
			return true
		default:
			boxID, slot := splitBoxTarget(sub)
			if _, ok := w.FindPantryBox(boxID); ok {
				w.pantryDomainTab = 0
				w.pantryViewTab = 0
				w.OpenPantryBox(boxID, slot)
				return true
			}
			w.pantryDomainTab = 0
			w.pantryViewTab = 0
			w.ClosePantryBox()
			w.Error = fmt.Sprintf("未找到目标 %q，已回到储藏室货架", sub)
			return false
		}

	case ToolPlate:
		w.Active = ToolPlate
		if w.plateDoc == nil || w.plateView == nil {
			w.initPlateStudio()
		}
		if sub == "" {
			return true
		}
		lowerSub := strings.ToLower(sub)
		if strings.HasPrefix(lowerSub, "history:") {
			histID := strings.TrimSpace(sub[len("history:"):])
			if !w.LoadHistoryEntry(histID) {
				w.Error = fmt.Sprintf("未找到孔板历史 %q", histID)
				return false
			}
			return true
		}
		if _, ok := presetForKey(lowerSub); ok {
			w.SelectPlatePreset(lowerSub)
			return true
		}
		w.Error = fmt.Sprintf("未知孔板目标 %q，已保留当前草稿", sub)
		return false

	case ToolDilution:
		w.Active = ToolDilution
		w.ensureBenchCalcInit()
		switch strings.ToLower(sub) {
		case "":
			return true
		case "molar", "0":
			w.BenchCalc.Mode = 0
			return true
		case "dilution", "1":
			w.BenchCalc.Mode = 1
			return true
		case "cell", "seeding", "2":
			w.BenchCalc.Mode = 2
			return true
		case "mastermix", "pcr", "3":
			w.BenchCalc.Mode = 3
			return true
		default:
			w.Error = fmt.Sprintf("未知配液子模式 %q，已保留当前草稿", sub)
			return false
		}

	case ToolSOP:
		w.Active = ToolSOP
		if sub == "" {
			return true
		}
		for _, item := range w.availableSOPs() {
			if item.ID == sub {
				w.ActiveSOPID = sub
				return true
			}
		}
		w.Error = fmt.Sprintf("未找到参考示例 %q", sub)
		return false

	default:
		w.Active = ToolPantry
		w.pantryDomainTab = 0
		w.pantryViewTab = 0
		w.ClosePantryBox()
		w.Error = fmt.Sprintf("未知工具 %q，已回到储藏室工作台", tool)
		return false
	}
}

func splitBoxTarget(spec string) (boxID, slot string) {
	if at := strings.Index(spec, "@"); at >= 0 {
		return strings.TrimSpace(spec[:at]), strings.TrimSpace(spec[at+1:])
	}
	return strings.TrimSpace(spec), ""
}

// SetWritebackTarget binds an explicit experiment target for subsequent tool writebacks.
func (w *Workspace) SetWritebackTarget(target ToolWritebackTarget) {
	if w == nil {
		return
	}
	target.DocumentPath = strings.TrimSpace(target.DocumentPath)
	target.StepID = strings.TrimSpace(target.StepID)
	target.AnchorID = strings.TrimSpace(target.AnchorID)
	target.Mode = normalizeWritebackMode(target.Mode)
	target.ExpectedDocHash = strings.TrimSpace(target.ExpectedDocHash)
	target.TargetKind = strings.TrimSpace(target.TargetKind)
	w.WritebackTarget = target
	w.WritebackErr = ""
}

// ClearWritebackTarget clears any bound writeback target and pending preview.
func (w *Workspace) ClearWritebackTarget() {
	if w == nil {
		return
	}
	w.WritebackTarget = ToolWritebackTarget{}
	w.PendingWriteback = nil
	w.WritebackConfirmOpen = false
	w.WritebackErr = ""
}

// HasExplicitWritebackTarget reports whether a target document path is currently bound.
func (w *Workspace) HasExplicitWritebackTarget() bool {
	return w != nil && strings.TrimSpace(w.WritebackTarget.DocumentPath) != ""
}

func normalizeWritebackMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case WritebackModeUpdate:
		return WritebackModeUpdate
	case "", WritebackModeInsert:
		return WritebackModeInsert
	default:
		return strings.ToLower(strings.TrimSpace(mode))
	}
}

func formatWritebackSummary(kind WritebackPayloadKind, label string, target ToolWritebackTarget) string {
	action := "插入"
	if normalizeWritebackMode(target.Mode) == WritebackModeUpdate {
		action = "更新"
	}
	if strings.TrimSpace(target.DocumentPath) == "" {
		return fmt.Sprintf("待%s「%s」：请先选择目标实验文档", action, label)
	}
	loc := target.DocumentPath
	if target.StepID != "" {
		loc += " · 步骤 " + target.StepID
	}
	if target.AnchorID != "" {
		loc += " · 模块 " + target.AnchorID
	}
	kindName := "模块"
	if kind == WritebackPayloadPlate {
		kindName = "孔板"
	}
	return fmt.Sprintf("将%s「%s」%s至 %s", kindName, label, action, loc)
}

// PreparePlateWriteback builds a WritebackPreview for the current Plate Studio draft
// using the explicit ToolWritebackTarget (never inferring from active tab).
func (w *Workspace) PreparePlateWriteback() (WritebackPreview, error) {
	if w == nil || w.plateDoc == nil {
		return WritebackPreview{}, fmt.Errorf("孔板设计器尚未就绪")
	}
	plate := findPrimaryPlate(w.plateDoc)
	if plate == nil {
		return WritebackPreview{}, fmt.Errorf("未找到可回写的孔板")
	}
	title := strings.TrimSpace(plate.Title)
	if title == "" {
		title = presetForPlate(plate).DefaultTitle
	}
	target := w.WritebackTarget
	target.Mode = normalizeWritebackMode(target.Mode)
	preview := WritebackPreview{
		Target:      target,
		PayloadKind: WritebackPayloadPlate,
		Summary:     formatWritebackSummary(WritebackPayloadPlate, title, target),
		PlateSource: w.plateDoc.Source,
		PlateID:     studioPlateID,
	}
	w.PendingWriteback = &preview
	w.WritebackConfirmOpen = true
	w.WritebackErr = ""
	return preview, nil
}

// PrepareBenchBlockWriteback builds a WritebackPreview for a generated calculator/table block
// using the explicit ToolWritebackTarget.
func (w *Workspace) PrepareBenchBlockWriteback(label string, block map[string]any) (WritebackPreview, error) {
	if w == nil || len(block) == 0 {
		return WritebackPreview{}, fmt.Errorf("回写模块内容不能为空")
	}
	if strings.TrimSpace(label) == "" {
		if t, _ := block["title"].(string); strings.TrimSpace(t) != "" {
			label = strings.TrimSpace(t)
		} else {
			label = "配液计算结果"
		}
	}
	target := w.WritebackTarget
	target.Mode = normalizeWritebackMode(target.Mode)
	preview := WritebackPreview{
		Target:      target,
		PayloadKind: WritebackPayloadBlock,
		Summary:     formatWritebackSummary(WritebackPayloadBlock, label, target),
		Block:       block,
	}
	w.PendingWriteback = &preview
	w.WritebackConfirmOpen = true
	w.WritebackErr = ""
	return preview, nil
}

func (w *Workspace) lookupTargetDocHash(docPath string) string {
	if w == nil {
		return ""
	}
	docPath = strings.TrimSpace(docPath)
	if docPath == "" {
		return ""
	}
	if w.Callbacks.LookupWritebackDocHash != nil {
		return strings.TrimSpace(w.Callbacks.LookupWritebackDocHash(docPath))
	}
	if w.Callbacks.ListWritebackTargets != nil {
		for _, d := range w.Callbacks.ListWritebackTargets() {
			if d.RelPath == docPath {
				return strings.TrimSpace(d.DocHash)
			}
		}
	}
	return ""
}

// ReloadWritebackTargetHash refreshes ExpectedDocHash from the current live target document
// and clears any previous writeback conflict error so the user can retry safely.
func (w *Workspace) ReloadWritebackTargetHash() bool {
	if w == nil {
		return false
	}
	docPath := strings.TrimSpace(w.WritebackTarget.DocumentPath)
	if docPath == "" && w.PendingWriteback != nil {
		docPath = strings.TrimSpace(w.PendingWriteback.Target.DocumentPath)
	}
	if docPath == "" {
		return false
	}
	nextHash := w.lookupTargetDocHash(docPath)
	if nextHash == "" {
		return false
	}
	w.WritebackTarget.ExpectedDocHash = nextHash
	if w.PendingWriteback != nil {
		w.PendingWriteback.Target.ExpectedDocHash = nextHash
	}
	w.WritebackErr = ""
	w.Error = ""
	return true
}

// SelectWritebackTargetDoc binds/retargets the pending writeback preview to docPath + step/anchor/mode.
func (w *Workspace) SelectWritebackTargetDoc(docPath, stepID, anchorID, mode string) {
	if w == nil {
		return
	}
	prev := w.WritebackTarget
	normDoc := strings.TrimSpace(docPath)
	normAnchor := strings.TrimSpace(anchorID)
	target := ToolWritebackTarget{
		DocumentPath: normDoc,
		StepID:       strings.TrimSpace(stepID),
		AnchorID:     normAnchor,
		Mode:         normalizeWritebackMode(mode),
	}
	if normDoc != "" && normDoc == prev.DocumentPath {
		target.ExpectedDocHash = prev.ExpectedDocHash
		if normAnchor == prev.AnchorID {
			target.TargetKind = prev.TargetKind
			target.TargetSchema = prev.TargetSchema
		}
	}
	if target.ExpectedDocHash == "" && normDoc != "" {
		target.ExpectedDocHash = w.lookupTargetDocHash(normDoc)
	}
	w.WritebackTarget = target
	w.WritebackErr = ""
	if w.PendingWriteback != nil {
		w.PendingWriteback.Target = target
		label := "内容"
		if w.PendingWriteback.PayloadKind == WritebackPayloadPlate {
			if plate := findPrimaryPlate(w.plateDoc); plate != nil && strings.TrimSpace(plate.Title) != "" {
				label = strings.TrimSpace(plate.Title)
			} else {
				label = "孔板设计"
			}
		} else if t, _ := w.PendingWriteback.Block["title"].(string); strings.TrimSpace(t) != "" {
			label = strings.TrimSpace(t)
		}
		w.PendingWriteback.Summary = formatWritebackSummary(w.PendingWriteback.PayloadKind, label, target)
	}
}

// ConfirmWriteback validates the explicit target and commits PendingWriteback.
// On validation or write failure, PendingWriteback is retained so the user can fix/retry safely.
func (w *Workspace) ConfirmWriteback() error {
	if w == nil || w.PendingWriteback == nil {
		return fmt.Errorf("没有待确认的回写内容")
	}
	p := *w.PendingWriteback
	target := p.Target
	target.DocumentPath = strings.TrimSpace(target.DocumentPath)
	target.StepID = strings.TrimSpace(target.StepID)
	target.AnchorID = strings.TrimSpace(target.AnchorID)
	target.Mode = normalizeWritebackMode(target.Mode)
	p.Target = target

	if target.DocumentPath == "" {
		err := fmt.Errorf("请先选择目标实验文档")
		w.WritebackErr = err.Error()
		return err
	}
	if target.Mode != WritebackModeInsert && target.Mode != WritebackModeUpdate {
		err := fmt.Errorf("不支持的回写模式 %q", target.Mode)
		w.WritebackErr = err.Error()
		return err
	}
	if target.Mode == WritebackModeUpdate && p.PayloadKind == WritebackPayloadBlock && target.AnchorID == "" {
		err := fmt.Errorf("更新模式必须指定目标模块锚点 (AnchorID)")
		w.WritebackErr = err.Error()
		return err
	}

	if w.Callbacks.WritebackToTarget != nil {
		if err := w.Callbacks.WritebackToTarget(target, p); err != nil {
			w.WritebackErr = err.Error()
			w.Error = err.Error()
			w.Status = ""
			return err
		}
	} else if p.PayloadKind == WritebackPayloadPlate && w.Callbacks.UseAsterPlate != nil {
		w.Callbacks.UseAsterPlate(p.PlateSource, p.PlateID)
	} else if p.PayloadKind == WritebackPayloadBlock && w.Callbacks.InsertAsterBlock != nil {
		w.Callbacks.InsertAsterBlock(p.Block)
	} else {
		err := fmt.Errorf("未配置实验回写处理器")
		w.WritebackErr = err.Error()
		return err
	}

	if p.PayloadKind == WritebackPayloadPlate && w.activePlateAssignedCount() > 0 {
		_, _ = w.SaveCurrentPlateToHistory()
	}
	if w.WritebackTarget.DocumentPath == target.DocumentPath {
		w.WritebackTarget.ExpectedDocHash = w.lookupTargetDocHash(target.DocumentPath)
	}
	w.PendingWriteback = nil
	w.WritebackConfirmOpen = false
	w.WritebackErr = ""
	w.Error = ""
	w.Status = "已回写至 " + target.DocumentPath
	if w.Callbacks.OnToast != nil {
		w.Callbacks.OnToast(kit.Toast{Tone: kit.ToastSuccess, Message: w.Status})
	}
	return nil
}

// CancelWriteback closes the confirmation preview without mutating any document.
func (w *Workspace) CancelWriteback() {
	if w == nil {
		return
	}
	w.PendingWriteback = nil
	w.WritebackConfirmOpen = false
	w.WritebackErr = ""
}

func (w *Workspace) handoff() {
	if w.Active == ToolPlate && (w.Callbacks.WritebackToTarget != nil || w.HasExplicitWritebackTarget()) {
		_, _ = w.PreparePlateWriteback()
		return
	}
	if w.Active == ToolPlate && w.Callbacks.UseAsterPlate != nil && (w.activePlateAssignedCount() > 0 || len(w.Plate.Props.Groups) == 0) && w.plateDoc != nil {
		if w.activePlateAssignedCount() > 0 {
			_, _ = w.SaveCurrentPlateToHistory()
		}
		w.Error, w.Status = "", "已应用孔板到当前设计"
		w.Callbacks.UseAsterPlate(w.plateDoc.Source, studioPlateID)
		return
	}
	var inst blocks.Instance
	var err error
	switch w.Active {
	case ToolPlate:
		inst, err = w.plateDraft()
	case ToolDilution:
		inst, err = w.dilutionDraft()
	default:
		w.Error = "请先选择一个有效草稿再导入"
		return
	}
	if err != nil {
		w.Error = err.Error()
		return
	}
	w.NextDraftID++
	inst.ID = fmt.Sprintf("tool-draft-%d", w.NextDraftID)
	w.Error, w.Status = "", "草稿已就绪"
	if w.Callbacks.UseInDesigner != nil {
		w.Callbacks.UseInDesigner(inst)
	}
	if w.Callbacks.CreateDraft != nil {
		w.Callbacks.CreateDraft(Draft{Block: &inst})
	}
}

// ViewPantry renders the standalone Pantry reagent shelf and box-slot view
// without the legacy 4-tool switcher chrome.
func ViewPantry(w *Workspace) {
	c := ui.Current()
	if w == nil {
		return
	}
	t := c.Theme()
	tok := theme.GetTokens(t)
	padTop := float32(tok.Spacing16)
	padBottom := float32(tok.Spacing16)
	padH := float32(tok.Spacing16)
	mobileLayout := isMobileToolsLayout()
	var scrollTopInset, scrollBottomInset float32
	if mobileLayout {
		if tok.LiquidGlass {
			// Clear floating 48dp Liquid Glass top bar (MyGo root already pads OS SafeArea insets).
			scrollTopInset = float32(tok.Spacing48) + float32(tok.Spacing4)
		} else {
			scrollTopInset = float32(tok.Spacing12)
		}
		scrollBottomInset = float32(tok.Spacing48) + float32(tok.Spacing24)
		padTop = scrollTopInset
		padBottom = scrollBottomInset
		padH = float32(tok.Spacing12)
	}
	// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	sc := ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Canvas))
	if mobileLayout {
		sc.ScrollbarInsets(scrollTopInset, 0, scrollBottomInset, 0)
		if w.Callbacks.OnMobilePullRefresh != nil {
			w.Callbacks.OnMobilePullRefresh(sc)
		}
	}
	sc.Children(func() {
		// TODO(mygo 1.0): .Padding(padTop) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Padding(padTop, padH, padBottom, padH), s.Gap(float32(tok.Spacing12))).Children(func() {
			pantryView(w, tok)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if w.Error != "" {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.DangerBg), s.BorderWidth(1), s.BorderColor(tok.Danger), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(w.Error).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText), s.Grow(1), s.MinWidth(0))
					if w.PantryRetry != nil && components.Button("重试", components.ButtonSecondary).Clicked() {
						w.PantryRetry()
					}
				})
			} else if w.Status != "" {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.SuccessBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Success.Alpha(.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.SuccessBg), s.BorderWidth(1), s.BorderColor(tok.Success.Alpha(.4)), s.Align(s.Center)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.SuccessText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(w.Status).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.SuccessText))
				})
			}
		})
	})
	w.renderPantryDetailDialog()
	w.renderPantryBoxDialog()
	renderVivariumSidePeek(w, theme.GetTokens(c.Theme()))
	renderVivariumDialog(w, theme.GetTokens(c.Theme()))
}

func View(w *Workspace) {
	c := ui.Current()
	if w == nil {
		return
	}
	t := c.Theme()
	tok := theme.GetTokens(t)
	// TODO(mygo 1.0): .Background(tok.Canvas) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.Canvas), s.Padding(float32(tok.Spacing16)), s.Gap(float32(tok.Spacing12))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .FontSize(float32(tok.TextPage)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("资料与工具").Style(s.FontSize(float32(tok.TextPage)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
		})
		// UX-P1/UX-LAYOUT: bounded scrollable main pane so 900x600 stays reachable.
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Gap(float32(tok.Spacing12)), s.Align(s.Stretch)).Children(func() {
			// TODO(mygo 1.0): .Width(float32(tok.Spacing48) * 4.4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(float32(tok.Spacing48)*4.4), s.Height(s.Fill), s.Padding(float32(tok.Spacing8)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(float32(tok.Spacing4))).Children(func() {
				components.Sidebar().Children(func() {
					components.SidebarSection("资料与工具", func() {
						navItems := []struct {
							tool  Tool
							label string
							icon  *ui.SVG
						}{
							{ToolPantry, "储藏室货架", lucide.FlaskConical()},
							{ToolSOP, "参考示例", lucide.BookOpen()},
							{ToolPlate, "孔板速排", lucide.Grid2x2()},
							{ToolDilution, "实验台速算", lucide.Calculator()},
						}
						for _, item := range navItems {
							item := item
							if components.SidebarItem(item.label, item.icon, w.Active == item.tool).Clicked() {
								w.Active = item.tool
								if w.PantryRetry == nil {
									w.Error, w.Status = "", ""
								}
							}
						}
					})
				})
			})
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0)).Children(func() {
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing16)), s.Radius(float32(tok.PanelRadius)), s.Gap(float32(tok.Spacing12)), s.Background(tok.Surface), s.BorderWidth(1), s.BorderColor(tok.Border)).Children(func() {
					switch w.Active {
					case ToolPantry:
						pantryView(w, tok)
					case ToolSOP:
						sopLibraryView(w, tok)
					case ToolPlate:
						plateView(w, tok)
					case ToolDilution:
						dilutionView(w, tok)
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if w.Error != "" {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.DangerBg), s.BorderWidth(1), s.BorderColor(tok.Danger), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(w.Error).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText), s.Grow(1), s.MinWidth(0))
							if w.PantryRetry != nil && components.Button("重试", components.ButtonSecondary).Clicked() {
								w.PantryRetry()
							}
						})
					} else if w.Status != "" {
						// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(tok.SuccessBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Border(tok.Success.Alpha(.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.SuccessBg), s.BorderWidth(1), s.BorderColor(tok.Success.Alpha(.4)), s.Align(s.Center)).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.SuccessText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(w.Status).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.SuccessText))
						})
					}
				})
			})
		})
	})
	if w.Active == ToolPlate && w.plateView != nil {
		w.plateView.RenderPlateOverlay()
	}
	if w.Active == ToolSOP && w.sopView != nil {
		w.sopView.RenderPlateOverlay()
	}
	if w.Active == ToolPantry {
		w.renderPantryDetailDialog()
		w.renderPantryBoxDialog()
		renderVivariumSidePeek(w, tok)
		renderVivariumDialog(w, tok)
	}
	w.renderWritebackConfirmDialog(tok)
}

func (w *Workspace) renderWritebackConfirmDialog(tok theme.Tokens) {
	c := ui.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !w.WritebackConfirmOpen || w.PendingWriteback == nil {
		ui.Box().Key("writeback-confirm-dlg").Children(func() {
			components.Dialog(&w.WritebackConfirmOpen, components.DialogOptions{
				Label: "确认回写实验",
			}, nil)
		})
		return
	}
	t := c.Theme()
	preview := w.PendingWriteback
	ui.Box().Key("writeback-confirm-dlg").Children(func() {
		components.Dialog(&w.WritebackConfirmOpen, components.DialogOptions{
			Label: "确认回写实验",
		}, func(panel ui.Element) {
			dlgW := float32(tok.Spacing48) * 11
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			if vw, _ := c.Size(); vw > 0 && vw < mobileBreakpointWidth {
				dlgW = vw - float32(tok.Spacing24)
			}
			panel.Width(dlgW).Padding(t.Space(4)).Radius(float32(tok.DialogRadius)).
				Background(tok.Surface).Border(1, tok.BorderStrong)

			// TODO(mygo 1.0): .Gap(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
				// TODO(mygo 1.0): .FontSize(float32(tok.TextSection)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("确认回写到实验文档").Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
				// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border)).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextBody)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(preview.Summary).Style(s.FontSize(float32(tok.TextBody)), s.TextColor(tok.Text))
				})

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if w.Callbacks.ListWritebackTargets != nil {
					docs := w.Callbacks.ListWritebackTargets()
					if len(docs) > 0 {
						// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing8))).Children(func() {
							// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text("目标实验与步骤").Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
							// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
								for _, d := range docs {
									d := d
									variant := components.ButtonGhost
									if preview.Target.DocumentPath == d.RelPath {
										variant = components.ButtonSecondary
									}
									lbl := firstNonEmptyStr(d.Title, d.RelPath)
									if components.Button(lbl, variant).Clicked() {
										firstStep := ""
										if len(d.Steps) > 0 {
											firstStep = d.Steps[0].ID
										}
										w.SelectWritebackTargetDoc(d.RelPath, firstStep, preview.Target.AnchorID, preview.Target.Mode)
									}
								}
							})
							for _, d := range docs {
								if d.RelPath == preview.Target.DocumentPath && len(d.Steps) > 0 {
									// TODO(mygo 1.0): .Gap(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(float32(tok.Spacing4))).Children(func() {
										for _, st := range d.Steps {
											st := st
											variant := components.ButtonGhost
											if preview.Target.StepID == st.ID {
												variant = components.ButtonSecondary
											}
											if components.Button(firstNonEmptyStr(st.Title, st.ID), variant).Clicked() {
												w.SelectWritebackTargetDoc(d.RelPath, st.ID, preview.Target.AnchorID, preview.Target.Mode)
											}
										}
									})
									break
								}
							}
						})
					}
				}

				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if w.WritebackErr != "" {
					// TODO(mygo 1.0): .Padding(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(tok.DangerBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(tok.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing8), float32(tok.Spacing12)), s.Radius(float32(tok.ControlRadius)), s.Background(tok.DangerBg), s.BorderWidth(1), s.BorderColor(tok.Danger), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.DangerText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(w.WritebackErr).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.DangerText), s.Grow(1), s.MinWidth(0))
						if preview.Target.DocumentPath != "" && (w.Callbacks.LookupWritebackDocHash != nil || w.Callbacks.ListWritebackTargets != nil) {
							if components.Button("重新加载目标", components.ButtonSecondary).Clicked() {
								w.ReloadWritebackTargetHash()
							}
						}
					})
				}

				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(float32(tok.Spacing8))).Children(func() {
					if components.Button("取消", components.ButtonGhost).Clicked() {
						w.CancelWriteback()
					}
					if components.Button("确认写入", components.ButtonPrimary).Clicked() {
						_ = w.ConfirmWriteback()
					}
				})
			})
		})
	})
}

func pantryDate(value string) string {
	if value == "" {
		return "—"
	}
	return value
}

func pantryDays(days *uint32) string {
	if days == nil {
		return "—"
	}
	return strconv.FormatUint(uint64(*days), 10) + "天"
}

func groupPantryItems(items []runs.PantryItem) (near, other []runs.PantryItem) {
	for _, item := range items {
		if item.Status == "near_expiry" {
			near = append(near, item)
		} else {
			other = append(other, item)
		}
	}
	return near, other
}

func pantryStatusText(exhausted, opened bool) string {
	if exhausted {
		return "已用尽"
	}
	if opened {
		return "已开封"
	}
	return "未开封"
}

func pantryItemStatus(item runs.PantryItem) string {
	switch item.Status {
	case "near_expiry":
		return "临期"
	case "expired":
		return "已过期"
	case "exhausted":
		return "已用尽"
	case "opened":
		return "已开封"
	default:
		return "未开封"
	}
}

func linkedDocStageMeta(status string) (string, components.BadgeTone) {
	switch strings.TrimSpace(strings.ToLower(status)) {
	case "in_progress":
		return "进行中", components.BadgeAccent
	case "completed":
		return "已完成", components.BadgeSuccess
	default:
		return "计划中", components.BadgeNeutral
	}
}

func renderLinkedExperimentsCard(tok theme.Tokens, keyPrefix string, docs []LinkedDocRef, onOpen func(relPath, title string)) {
	if len(docs) == 0 {
		return
	}
	// TODO(mygo 1.0): .Padding(float32(tok.Spacing12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Radius(float32(tok.PanelRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(tok.Elevated) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(tok.Border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing12)), s.Radius(float32(tok.PanelRadius)), s.Background(tok.Elevated), s.BorderWidth(1), s.BorderColor(tok.Border), s.Gap(float32(tok.Spacing8))).Children(func() {
		// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
			// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(lucide.FileText()).Size(float32(tok.IconSm), float32(tok.IconSm)).Style(s.TextColor(tok.Accent))
			// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("关联实验").Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
			kit.Badge(fmt.Sprintf("%d 份", len(docs)), components.BadgeOptions{Tone: components.BadgeNeutral})
		})
		for i, doc := range docs {
			doc := doc
			if i > 0 {
				// TODO(mygo 1.0): .Background(tok.BorderSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
			}
			title := firstNonEmptyStr(doc.Title, doc.RelPath)
			stageLabel, stageTone := linkedDocStageMeta(doc.Status)
			// TODO(mygo 1.0): .Padding(float32(tok.Spacing4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(float32(tok.ControlRadius)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			btn := ui.ButtonBase().Key(keyPrefix+"-"+doc.RelPath).Label("打开关联实验 "+title).
				Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)), s.Radius(float32(tok.ControlRadius))).
				OnClick(func() {
					if onOpen != nil {
						onOpen(doc.RelPath, title)
					}
				})
			btn.Children(func() {
				// TODO(mygo 1.0): .Gap(float32(tok.Spacing8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
					// TODO(mygo 1.0): .FontSize(float32(tok.TextData)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(tok.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
					if strings.TrimSpace(doc.Date) != "" {
						// TODO(mygo 1.0): .FontSize(float32(tok.TextMeta)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(tok.TextMuted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(doc.Date).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"), s.SingleLine(true), s.NoShrink(true))
					}
					kit.Badge(stageLabel, components.BadgeOptions{Tone: stageTone})
					// TODO(mygo 1.0): .TextColor(tok.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(lucide.ArrowUpRight()).Size(float32(tok.IconSm), float32(tok.IconSm)).
						Style(s.TextColor(tok.Accent), s.NoShrink(true))
				})
			})
		}
	})
}
