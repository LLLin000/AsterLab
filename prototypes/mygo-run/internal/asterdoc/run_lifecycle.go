package asterdoc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	corescimath "github.com/LLLin000/AsterCore/scimath"

	"asterlab-mygo-prototype/internal/analysis"
	"asterlab-mygo-prototype/internal/labio"
)

// RunLifecycleStatus tracks the execution lifecycle state of one independent ScientificRun.
type RunLifecycleStatus string

const (
	RunStatusRunning    RunLifecycleStatus = "running"
	RunStatusPaused     RunLifecycleStatus = "paused"
	RunStatusCompleted  RunLifecycleStatus = "completed"
	RunStatusTerminated RunLifecycleStatus = "terminated"
)

// RunActualConfirmation records whether actuals were measured, confirmed as planned, or not recorded.
type RunActualConfirmation string

const (
	ActualUnrecorded         RunActualConfirmation = "unrecorded"
	ActualConfirmedAsPlanned RunActualConfirmation = "confirmed_as_planned"
	ActualMeasured           RunActualConfirmation = "measured"
)

// RunOperationStatus tracks operation-level readiness and execution completion inside a Run.
type RunOperationStatus string

const (
	RunOpPending   RunOperationStatus = "pending"
	RunOpBlocked   RunOperationStatus = "blocked"
	RunOpCompleted RunOperationStatus = "completed"
	RunOpSkipped   RunOperationStatus = "skipped"
)

// RunCellCountRecord holds live bench hemocytometer measurements isolated to one ScientificRun.
type RunCellCountRecord struct {
	SquareCounts           []int     `json:"squareCounts,omitempty"`
	DeadCounts             []int     `json:"deadCounts,omitempty"`
	DilutionFactor         float64   `json:"dilutionFactor"`
	ChamberVolumeML        float64   `json:"chamberVolumeML,omitempty"`
	ViableCellsPerML       float64   `json:"viableCellsPerML"`
	TotalCellsPerML        *float64  `json:"totalCellsPerML,omitempty"`
	ViabilityPct           *float64  `json:"viabilityPct,omitempty"`
	LowViabilityWarn       bool      `json:"lowViabilityWarn,omitempty"`
	RecordedAt             time.Time `json:"recordedAt"`
	AvailableStockVolumeUL *float64  `json:"availableStockVolumeUL,omitempty"`
	MinViabilityWarnPct    *float64  `json:"minViabilityWarnPct,omitempty"`
	MinPipetteWarnUL       *float64  `json:"minPipetteWarnUL,omitempty"`
}

// RunSeedingDerived holds deterministic cell-seeding outputs derived inside one ScientificRun.
type RunSeedingDerived struct {
	TargetWells        int      `json:"targetWells"`
	TargetCellsPerWell float64  `json:"targetCellsPerWell"`
	VolumePerWellUL    float64  `json:"volumePerWellUL"`
	OveragePct         float64  `json:"overagePct"`
	TotalCellsNeeded   float64  `json:"totalCellsNeeded"`
	TotalSuspensionUL  float64  `json:"totalSuspensionUL"`
	StockSuspensionUL  *float64 `json:"stockSuspensionUL,omitempty"`
	MediaVolumeUL      *float64 `json:"mediaVolumeUL,omitempty"`
	MicroPipetteWarn   bool     `json:"microPipetteWarn,omitempty"`
	Warnings           []string `json:"warnings,omitempty"`
}

// RunRatioDerived holds deterministic ratio-dilution outputs resolved for one Run operation.
type RunRatioDerived struct {
	RatioDenom        float64 `json:"ratioDenom"`
	VolumePerTargetUL float64 `json:"volumePerTargetUL"`
	TargetWells       int     `json:"targetWells"`
	OveragePct        float64 `json:"overagePct"`
	StockVolumeUL     float64 `json:"stockVolumeUL"`
	DiluentVolumeUL   float64 `json:"diluentVolumeUL"`
	TotalVolumeUL     float64 `json:"totalVolumeUL"`
	StockLabel        string  `json:"stockLabel,omitempty"`
	DiluentLabel      string  `json:"diluentLabel,omitempty"`
	MicroPipetteWarn  bool    `json:"microPipetteWarn,omitempty"`
	Valid             bool    `json:"valid"`
	ErrorMsg          string  `json:"errorMsg,omitempty"`
}

// RunChecklistItem is one checkbox owned by a Run operation.
type RunChecklistItem struct {
	ID        string     `json:"id"`
	Text      string     `json:"text"`
	Checked   bool       `json:"checked"`
	Required  bool       `json:"required,omitempty"`
	CheckedAt *time.Time `json:"checkedAt,omitempty"`
}

// RunTimerRecord holds planned and actual timer duration for one Run operation.
type RunTimerRecord struct {
	PlannedSec int        `json:"plannedSec"`
	ActualSec  *int       `json:"actualSec,omitempty"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// RunReadoutWellRow is one bound well reading imported into a Run.
type RunReadoutWellRow struct {
	RunID         string   `json:"runID,omitempty"`
	RunNumber     int      `json:"runNumber,omitempty"`
	PlateID       string   `json:"plateID,omitempty"`
	Well          string   `json:"well"`
	GroupID       string   `json:"groupID,omitempty"`
	GroupName     string   `json:"groupName,omitempty"`
	Role          string   `json:"role,omitempty"`
	SampleID      string   `json:"sampleID,omitempty"`
	Replicate     int      `json:"replicate,omitempty"`
	Metric        string   `json:"metric,omitempty"`
	Value         *float64 `json:"value,omitempty"`
	ValueStatus   string   `json:"valueStatus,omitempty"`
	RawValue      string   `json:"rawValue,omitempty"`
	Unit          string   `json:"unit,omitempty"`
	Excluded      bool     `json:"excluded,omitempty"`
	ExcludeReason string   `json:"excludeReason,omitempty"`
}

// RunCCK8Group mirrors analysis.CCK8Group with camelCase JSON tags.
type RunCCK8Group struct {
	Group            string  `json:"group"`
	N                int     `json:"n"`
	Missing          int     `json:"missing"`
	Invalid          int     `json:"invalid"`
	Undetected       int     `json:"undetected"`
	Mean             float64 `json:"mean"`
	SD               float64 `json:"sd"`
	RelativeActivity float64 `json:"relativeActivity"`
}

// RunCCK8Summary is the persisted CCK-8 analysis for one imported readout.
type RunCCK8Summary struct {
	ControlGroup string         `json:"controlGroup,omitempty"`
	PlateIDs     []string       `json:"plateIDs,omitempty"`
	Groups       []RunCCK8Group `json:"groups,omitempty"`
}

// RunReadoutRecord holds data-table readout recording state for one Run operation.
type RunReadoutRecord struct {
	TableID           string              `json:"tableID"`
	TableTitle        string              `json:"tableTitle,omitempty"`
	RecordedRows      int                 `json:"recordedRows"`
	Note              string              `json:"note,omitempty"`
	RecordedAt        *time.Time          `json:"recordedAt,omitempty"`
	SourceFileName    string              `json:"sourceFileName,omitempty"`
	SourceFormat      string              `json:"sourceFormat,omitempty"`
	SourceSHA256      string              `json:"sourceSHA256,omitempty"`
	PlateID           string              `json:"plateID,omitempty"`
	MetricColumns     []string            `json:"metricColumns,omitempty"`
	MetricUnits       map[string]string   `json:"metricUnits,omitempty"`
	Rows              []RunReadoutWellRow `json:"rows,omitempty"`
	AnalysisSummary   *RunCCK8Summary     `json:"analysisSummary,omitempty"`
	ManualSummaryOnly bool                `json:"manualSummaryOnly,omitempty"`
}

// RunAmendmentRecord is an audited correction to a Run operation.
type RunAmendmentRecord struct {
	ID            string         `json:"id"`
	Field         string         `json:"field"`
	Reason        string         `json:"reason"`
	BeforeSummary string         `json:"beforeSummary"`
	AfterSummary  string         `json:"afterSummary"`
	BeforeData    map[string]any `json:"beforeData,omitempty"`
	AfterData     map[string]any `json:"afterData,omitempty"`
	AmendedAt     time.Time      `json:"amendedAt"`
}

// RunWellStatusRecord is the decoupled per-well status inside one Run.
type RunWellStatusRecord struct {
	ContainerID         string    `json:"containerID"`
	WellID              string    `json:"wellID"`
	Flagged             bool      `json:"flagged,omitempty"`
	FlagReason          string    `json:"flagReason,omitempty"`
	ExcludeFromOps      []string  `json:"excludeFromOps,omitempty"`
	ExcludeFromAnalysis bool      `json:"excludeFromAnalysis,omitempty"`
	Removed             bool      `json:"removed,omitempty"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

// RunDeviationRecord captures well-level outliers and execution deviations inside a Run.
type RunDeviationRecord struct {
	ID          string    `json:"id"`
	OperationID string    `json:"operationID,omitempty"`
	ContainerID string    `json:"containerID,omitempty"`
	WellID      string    `json:"wellID,omitempty"`
	Kind        string    `json:"kind"` // "deviation" | "observation" | "outlier_well" | "outlier_well_cleared"
	Content     string    `json:"content"`
	RecordedAt  time.Time `json:"recordedAt"`
}

// RunOperationRecord represents one operation node instantiated from the frozen Design.
type RunOperationRecord struct {
	OperationID        string                            `json:"operationID"`
	ModuleID           string                            `json:"moduleID"`
	Title              string                            `json:"title"`
	Kind               string                            `json:"kind"` // "seeding" | "ratio_dilution" | "step"
	ContainerID        string                            `json:"containerID,omitempty"`
	ContainerTitle     string                            `json:"containerTitle,omitempty"`
	Scope              coreasterdoc.OperationTargetScope `json:"scope,omitempty"`
	GroupIDs           []string                          `json:"groupIDs,omitempty"`
	ExplicitWells      []string                          `json:"explicitWells,omitempty"`
	ManualTargetCount  int                               `json:"manualTargetCount,omitempty"`
	SourceMode         string                            `json:"sourceMode,omitempty"` // "bound" | "manual"
	ResolvedWells      []string                          `json:"resolvedWells,omitempty"`
	PlannedVolumeUL    float64                           `json:"plannedVolumeUL,omitempty"`
	ActualVolumeUL     *float64                          `json:"actualVolumeUL,omitempty"`
	ActualNote         string                            `json:"actualNote,omitempty"`
	Status             RunOperationStatus                `json:"status"`
	BlockReason        string                            `json:"blockReason,omitempty"`
	CellCount          *RunCellCountRecord               `json:"cellCount,omitempty"`
	SeedingDerived     *RunSeedingDerived                `json:"seedingDerived,omitempty"`
	RatioDerived       *RunRatioDerived                  `json:"ratioDerived,omitempty"`
	CompletedAt        *time.Time                        `json:"completedAt,omitempty"`
	StepID             string                            `json:"stepId,omitempty"`
	StepNumber         string                            `json:"stepNumber,omitempty"`
	StepTitle          string                            `json:"stepTitle,omitempty"`
	CheckItems         []RunChecklistItem                `json:"checkItems,omitempty"`
	Timer              *RunTimerRecord                   `json:"timer,omitempty"`
	Readout            *RunReadoutRecord                 `json:"readout,omitempty"`
	ActualConfirmation RunActualConfirmation             `json:"actualConfirmation,omitempty"`
	ActualInputs       map[string]any                    `json:"actualInputs,omitempty"`
	SkipReason         string                            `json:"skipReason,omitempty"`
	Amendments         []RunAmendmentRecord              `json:"amendments,omitempty"`
}

// ScientificRun is an isolated, persisted execution instance frozen from one Design snapshot.
// Run measurements, derived calculations, outlier wells, and actual notes belong strictly
// to this Run and never mutate the source Design document or sibling Runs.
type ScientificRun struct {
	RunID                string                                    `json:"runID"`
	RunNumber            int                                       `json:"runNumber"`
	DesignRelPath        string                                    `json:"designRelPath"`
	DesignTitle          string                                    `json:"designTitle"`
	DesignSnapshotSHA    string                                    `json:"designSnapshotSHA"`
	FrozenDesignSource   string                                    `json:"frozenDesignSource"`
	Status               RunLifecycleStatus                        `json:"status"`
	StartedAt            time.Time                                 `json:"startedAt"`
	PausedAt             *time.Time                                `json:"pausedAt,omitempty"`
	ResumedAt            *time.Time                                `json:"resumedAt,omitempty"`
	CompletedAt          *time.Time                                `json:"completedAt,omitempty"`
	UpdatedAt            time.Time                                 `json:"updatedAt"`
	SchemaVersion        int                                       `json:"schemaVersion,omitempty"`
	Revision             int                                       `json:"revision,omitempty"`
	DesignDocID          string                                    `json:"designDocId,omitempty"`
	TerminatedAt         *time.Time                                `json:"terminatedAt,omitempty"`
	TerminationReason    string                                    `json:"terminationReason,omitempty"`
	WellStatuses         map[string]map[string]RunWellStatusRecord `json:"wellStatuses,omitempty"`
	ActiveOperationID    string                                    `json:"activeOperationID,omitempty"`
	Operations           []RunOperationRecord                      `json:"operations,omitempty"`
	ExcludedWellsByPlate map[string][]string                       `json:"excludedWellsByPlate,omitempty"`
	Deviations           []RunDeviationRecord                      `json:"deviations,omitempty"`
}

// RunReviewOpComparison compares frozen planned metrics vs Run-recorded actuals for one operation.
type RunReviewOpComparison struct {
	OperationID        string                `json:"operationID"`
	Title              string                `json:"title"`
	Kind               string                `json:"kind"`
	ContainerID        string                `json:"containerID,omitempty"`
	ContainerTitle     string                `json:"containerTitle,omitempty"`
	TargetWellCount    int                   `json:"targetWellCount"`
	Status             RunOperationStatus    `json:"status"`
	BlockReason        string                `json:"blockReason,omitempty"`
	PlannedSummary     string                `json:"plannedSummary"`
	ActualSummary      string                `json:"actualSummary"`
	PlannedVolumeUL    float64               `json:"plannedVolumeUL,omitempty"`
	ActualVolumeUL     *float64              `json:"actualVolumeUL,omitempty"`
	DeltaVolumeUL      *float64              `json:"deltaVolumeUL,omitempty"`
	DeltaVolumePct     *float64              `json:"deltaVolumePct,omitempty"`
	Note               string                `json:"note,omitempty"`
	CompletedAt        *time.Time            `json:"completedAt,omitempty"`
	ResolvedSummary    string                `json:"resolvedSummary,omitempty"`
	ActualConfirmation RunActualConfirmation `json:"actualConfirmation,omitempty"`
	SkipReason         string                `json:"skipReason,omitempty"`
	AmendmentCount     int                   `json:"amendmentCount,omitempty"`
}

// RunReviewSummary provides isolated Plan-vs-Actual comparison for one ScientificRun.
type RunReviewSummary struct {
	RunID                        string                  `json:"runID"`
	RunNumber                    int                     `json:"runNumber"`
	Status                       RunLifecycleStatus      `json:"status"`
	DesignSnapshotSHA            string                  `json:"designSnapshotSHA"`
	DesignDiverged               bool                    `json:"designDiverged"`
	CompletedCount               int                     `json:"completedCount"`
	BlockedCount                 int                     `json:"blockedCount"`
	PendingCount                 int                     `json:"pendingCount"`
	Operations                   []RunReviewOpComparison `json:"operations,omitempty"`
	ExcludedWellsByPlate         map[string][]string     `json:"excludedWellsByPlate,omitempty"`
	Deviations                   []RunDeviationRecord    `json:"deviations,omitempty"`
	TerminationReason            string                  `json:"terminationReason,omitempty"`
	FlaggedWellsByPlate          map[string][]string     `json:"flaggedWellsByPlate,omitempty"`
	OpExcludedWellsByOp          map[string][]string     `json:"opExcludedWellsByOp,omitempty"`
	AnalysisExcludedWellsByPlate map[string][]string     `json:"analysisExcludedWellsByPlate,omitempty"`
}

// StartScientificRun freezes designSource into a new isolated ScientificRun, builds the
// container + operation registries, and evaluates per-operation preconditions.
// Missing pre-count measurements block only the cell-seeding operation (NOT Run creation).
func StartScientificRun(designRelPath, designSource string, runNumber int, now time.Time) (*ScientificRun, error) {
	if strings.TrimSpace(designSource) == "" {
		return nil, fmt.Errorf("实验设计正文为空，无法启动 Run")
	}
	if runNumber <= 0 {
		runNumber = 1
	}
	if now.IsZero() {
		now = time.Now()
	}
	frozenDoc, err := Parse(designSource)
	if err != nil {
		return nil, fmt.Errorf("实验设计存在语法错误，无法冻结启动 Run：%w", err)
	}
	snapSHA := SourceSHA256Hex(designSource)
	runSalt := SourceSHA256Hex(fmt.Sprintf("%s|%s|%d|%d", filepathToSlashTrim(designRelPath), snapSHA, runNumber, now.UnixNano()))
	shortSalt := runSalt
	if len(shortSalt) > 8 {
		shortSalt = shortSalt[:8]
	}
	fm, _, _ := ScanFrontmatter(designSource)
	title := strings.TrimSpace(fm.Title)
	if title == "" {
		title = "未命名实验"
	}

	platesByID := map[string]*Plate{}
	excludedByPlate := map[string][]string{}
	flat, _ := flattenModules(frozenDoc.Modules)
	for _, m := range flat {
		if m.Kind == "plate" && m.Plate != nil {
			platesByID[m.ID] = m.Plate
			if len(m.Plate.ExcludedWells) > 0 {
				ex := make([]string, 0, len(m.Plate.ExcludedWells))
				for _, w := range m.Plate.ExcludedWells {
					if nw := strings.ToUpper(strings.TrimSpace(w)); nw != "" {
						ex = append(ex, nw)
					}
				}
				sort.Strings(ex)
				excludedByPlate[m.ID] = ex
			}
		}
	}

	opCtx := BuildDocPlateOperationContext(frozenDoc)
	modulesByID := map[string]Module{}
	for _, m := range flat {
		if m.ID != "" {
			modulesByID[m.ID] = m
		}
	}
	isExecutable := func(kind string) bool {
		return kind == "calculator" || kind == "timer" || kind == "data_table"
	}
	consumedModules := map[string]bool{}
	var ops []RunOperationRecord
	stepTree := CachedParseStepTree(designSource, frozenDoc, -1)
	if stepTree != nil {
		for _, sn := range stepTree.Flat {
			var checks []RunChecklistItem
			for idx, item := range sn.Items {
				if item.HasCheckbox {
					txt, req := parseRequiredChecklistText(item.Text)
					checks = append(checks, RunChecklistItem{ID: fmt.Sprintf("%s-chk-%d", sn.ID, idx), Text: txt, Checked: item.Checked, Required: req})
				}
			}
			for _, mid := range sn.OwnedModuleIDs {
				if cm, ok := modulesByID[mid]; ok && cm.Kind == "checklist" {
					checks = append(checks, checklistModuleItems(cm, mid)...)
				}
			}
			var owned []Module
			for _, mid := range sn.OwnedModuleIDs {
				if consumedModules[mid] {
					continue
				}
				m, ok := modulesByID[mid]
				if !ok || !isExecutable(m.Kind) {
					continue
				}
				owned = append(owned, m)
			}
			if len(owned) == 0 {
				title := strings.TrimSpace(sn.Number + " " + sn.Title)
				if title == "" {
					title = strings.TrimSpace(sn.Title)
				}
				ops = append(ops, RunOperationRecord{
					OperationID: sn.ID,
					ModuleID:    sn.ID,
					StepID:      sn.ID,
					StepNumber:  sn.Number,
					StepTitle:   sn.Title,
					Title:       title,
					Kind:        "step",
					CheckItems:  checks,
					Status:      RunOpPending,
				})
				continue
			}
			for i, m := range owned {
				op := buildRunOpForModule(frozenDoc, opCtx, platesByID, m, now)
				op.StepID = sn.ID
				op.StepNumber = sn.Number
				op.StepTitle = sn.Title
				if i == 0 {
					op.CheckItems = checks
				}
				ops = append(ops, op)
				if m.ID != "" {
					consumedModules[m.ID] = true
				}
			}
		}
	}
	for _, m := range flat {
		if consumedModules[m.ID] || !isExecutable(m.Kind) {
			continue
		}
		ops = append(ops, buildRunOpForModule(frozenDoc, opCtx, platesByID, m, now))
		if m.ID != "" {
			consumedModules[m.ID] = true
		}
	}
	// Document-level checklist modules: attach required items to the first op.
	{
		var extra []RunChecklistItem
		for _, m := range flat {
			if m.Kind == "checklist" {
				extra = append(extra, checklistModuleItems(m, m.ID)...)
			}
		}
		seenChk := map[string]bool{}
		for _, op := range ops {
			for _, c := range op.CheckItems {
				seenChk[c.ID] = true
			}
		}
		var fresh []RunChecklistItem
		for _, c := range extra {
			if !seenChk[c.ID] {
				fresh = append(fresh, c)
				seenChk[c.ID] = true
			}
		}
		if len(fresh) > 0 && len(ops) > 0 {
			ops[0].CheckItems = append(ops[0].CheckItems, fresh...)
		}
	}

	activeOpID := ""
	for _, op := range ops {
		if op.Status != RunOpCompleted {
			activeOpID = op.OperationID
			break
		}
	}

	return &ScientificRun{
		RunID:                fmt.Sprintf("run-%04d-%s-%s", runNumber, now.UTC().Format("20060102T150405"), shortSalt),
		RunNumber:            runNumber,
		DesignRelPath:        filepathToSlashTrim(designRelPath),
		DesignTitle:          title,
		DesignSnapshotSHA:    snapSHA,
		FrozenDesignSource:   designSource,
		Status:               RunStatusRunning,
		StartedAt:            now,
		UpdatedAt:            now,
		ActiveOperationID:    activeOpID,
		Operations:           ops,
		SchemaVersion:        2,
		Revision:             1,
		DesignDocID:          fm.ID,
		WellStatuses:         map[string]map[string]RunWellStatusRecord{},
		ExcludedWellsByPlate: excludedByPlate,
	}, nil
}

func filepathToSlashTrim(rel string) string {
	return strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
}

func parseRequiredChecklistText(text string) (string, bool) {
	req := false
	t := text
	for _, marker := range []string{"[!]", "(必需)", "（必需）"} {
		if strings.Contains(t, marker) {
			req = true
			t = strings.ReplaceAll(t, marker, "")
		}
	}
	return strings.TrimSpace(t), req
}

func checklistBlockItems(bm map[string]any, prefix string) []RunChecklistItem {
	var out []RunChecklistItem
	if prefix == "" {
		prefix = "checklist"
	}
	for idx, raw := range mapSlice(bm["items"]) {
		if raw == nil {
			continue
		}
		rm := raw
		id := firstNonEmpty(textValue(rm, "id"), fmt.Sprintf("%s-chk-%d", prefix, idx))
		txt := firstNonEmpty(textValue(rm, "label"), textValue(rm, "text"), textValue(rm, "name"))
		checked := false
		if b, ok := rm["done"].(bool); ok && b {
			checked = true
		}
		if b, ok := rm["checked"].(bool); ok && b {
			checked = true
		}
		req := false
		if b, ok := rm["required"].(bool); ok && b {
			req = true
		}
		clean, markerReq := parseRequiredChecklistText(txt)
		out = append(out, RunChecklistItem{ID: id, Text: clean, Checked: checked, Required: req || markerReq})
	}
	return out
}

func checklistModuleItems(m Module, prefix string) []RunChecklistItem {
	return checklistBlockItems(m.Data, firstNonEmpty(prefix, m.ID))
}

func cloneFloatPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	x := *v
	return &x
}

func setActualInput(op *RunOperationRecord, key string, val any) {
	if op == nil || key == "" {
		return
	}
	if val == nil {
		if op.ActualInputs != nil {
			delete(op.ActualInputs, key)
		}
		return
	}
	if op.ActualInputs == nil {
		op.ActualInputs = map[string]any{}
	}
	op.ActualInputs[key] = val
}

func cellCountData(cc *RunCellCountRecord) map[string]any {
	if cc == nil {
		return nil
	}
	m := map[string]any{
		"squareCounts":     append([]int(nil), cc.SquareCounts...),
		"deadCounts":       append([]int(nil), cc.DeadCounts...),
		"dilutionFactor":   cc.DilutionFactor,
		"chamberVolumeML":  cc.ChamberVolumeML,
		"viableCellsPerML": cc.ViableCellsPerML,
	}
	if cc.AvailableStockVolumeUL != nil {
		m["availableStockVolumeUL"] = *cc.AvailableStockVolumeUL
	}
	if cc.MinViabilityWarnPct != nil {
		m["minViabilityWarnPct"] = *cc.MinViabilityWarnPct
	}
	if cc.MinPipetteWarnUL != nil {
		m["minPipetteWarnUL"] = *cc.MinPipetteWarnUL
	}
	if cc.TotalCellsPerML != nil {
		m["totalCellsPerML"] = *cc.TotalCellsPerML
	}
	if cc.ViabilityPct != nil {
		m["viabilityPct"] = *cc.ViabilityPct
	}
	return m
}

func opActualData(op *RunOperationRecord) map[string]any {
	if op == nil {
		return nil
	}
	m := map[string]any{}
	if op.ActualVolumeUL != nil {
		m["actualVolumeUL"] = *op.ActualVolumeUL
	}
	if op.ActualNote != "" {
		m["actualNote"] = op.ActualNote
	}
	if op.ActualConfirmation != "" {
		m["actualConfirmation"] = string(op.ActualConfirmation)
	}
	if op.CellCount != nil {
		for k, v := range cellCountData(op.CellCount) {
			m[k] = v
		}
	}
	if op.Timer != nil {
		if op.Timer.ActualSec != nil {
			m["actualSec"] = *op.Timer.ActualSec
		}
		m["plannedSec"] = op.Timer.PlannedSec
	}
	if len(op.ActualInputs) > 0 {
		for k, v := range op.ActualInputs {
			m[k] = v
		}
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

func timerDataMap(t *RunTimerRecord) map[string]any {
	if t == nil {
		return nil
	}
	m := map[string]any{"plannedSec": t.PlannedSec}
	if t.ActualSec != nil {
		m["actualSec"] = *t.ActualSec
	}
	return m
}

func readoutDataMap(r *RunReadoutRecord) map[string]any {
	if r == nil {
		return nil
	}
	m := map[string]any{
		"tableID": r.TableID, "recordedRows": r.RecordedRows,
		"sourceFileName": r.SourceFileName, "sourceFormat": r.SourceFormat,
		"sourceSHA256": r.SourceSHA256, "plateID": r.PlateID,
		"manualSummaryOnly": r.ManualSummaryOnly, "rowCount": len(r.Rows),
	}
	if r.Note != "" {
		m["note"] = r.Note
	}
	if len(r.MetricColumns) > 0 {
		m["metricColumns"] = append([]string(nil), r.MetricColumns...)
	}
	if r.AnalysisSummary != nil {
		m["analysisSummary"] = map[string]any{"controlGroup": r.AnalysisSummary.ControlGroup, "plateIDs": append([]string(nil), r.AnalysisSummary.PlateIDs...)}
	}
	return m
}

func anyFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}

func approxEqualFloat(a, b float64) bool {
	if math.IsNaN(a) || math.IsNaN(b) {
		return false
	}
	diff := math.Abs(a - b)
	scale := math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
	return 1e-9 >= diff/scale
}

func buildRunTimerOp(m Module) RunOperationRecord {
	inMap := calcInputsMap(m.Data)
	sec := 0
	if v, ok := numericValue(firstPresentValue(m.Data, inMap, "duration_sec")); ok && v > 0 {
		sec = int(v)
	} else if v, ok := numericValue(firstPresentValue(m.Data, inMap, "duration_min")); ok && v > 0 {
		sec = int(v * 60)
	} else if dm, ok := m.Data["duration"].(map[string]any); ok {
		if v, ok2 := numericValue(dm["value"]); ok2 && v > 0 {
			switch strings.ToLower(strings.TrimSpace(textValue(dm, "unit"))) {
			case "min", "m", "minute", "minutes":
				sec = int(v * 60)
			case "h", "hour", "hours":
				sec = int(v * 3600)
			default:
				sec = int(v)
			}
		}
	}
	return RunOperationRecord{
		OperationID: firstNonEmpty(textValue(m.Data, "operation_id"), textValue(inMap, "operation_id"), m.ID),
		ModuleID:    m.ID,
		Title:       firstNonEmpty(textValue(m.Data, "title"), textValue(inMap, "title"), "计时"),
		Kind:        "timer",
		Status:      RunOpPending,
		Timer:       &RunTimerRecord{PlannedSec: sec},
	}
}

func firstPresentValue(a, b map[string]any, key string) any {
	if v, ok := a[key]; ok && v != nil {
		return v
	}
	return b[key]
}

func buildRunDataTableOp(m Module) RunOperationRecord {
	inMap := calcInputsMap(m.Data)
	rows := 0
	if arr, ok := m.Data["rows"].([]any); ok {
		rows = len(arr)
	} else if arr, ok := inMap["rows"].([]any); ok {
		rows = len(arr)
	}
	title := firstNonEmpty(textValue(m.Data, "title"), textValue(inMap, "title"), "数据记录表")
	return RunOperationRecord{
		OperationID: firstNonEmpty(textValue(m.Data, "operation_id"), textValue(inMap, "operation_id"), m.ID),
		ModuleID:    m.ID,
		Title:       title,
		Kind:        "data_table",
		Status:      RunOpPending,
		Readout:     &RunReadoutRecord{TableID: m.ID, TableTitle: title, RecordedRows: rows},
	}
}

func buildRunGenericCalcOp(m Module) RunOperationRecord {
	inMap := calcInputsMap(m.Data)
	return RunOperationRecord{
		OperationID: firstNonEmpty(textValue(m.Data, "operation_id"), textValue(inMap, "operation_id"), m.ID),
		ModuleID:    m.ID,
		Title:       firstNonEmpty(textValue(m.Data, "title"), textValue(inMap, "title"), "科学计算"),
		Kind:        "calculator",
		ContainerID: firstNonEmpty(textValue(m.Data, "plate_ref"), textValue(m.Data, "container_ref"), textValue(inMap, "plate_ref"), textValue(inMap, "container_ref")),
		Status:      RunOpPending,
	}
}

func buildRunOpForModule(
	doc *Document,
	opCtx coreasterdoc.PlateOperationContext,
	platesByID map[string]*Plate,
	m Module,
	now time.Time,
) RunOperationRecord {
	modeNow := strings.ToLower(strings.TrimSpace(textValue(m.Data, "mode")))
	if m.Kind == "timer" {
		return buildRunTimerOp(m)
	}
	if m.Kind == "data_table" {
		return buildRunDataTableOp(m)
	}
	if m.Kind == "calculator" && modeNow != "seeding" && modeNow != "cell_seeding" && modeNow != "ratio_dilution" {
		return buildRunGenericCalcOp(m)
	}
	normKind := modeNow
	if normKind == "cell_seeding" {
		normKind = "seeding"
	}
	inMap := calcInputsMap(m.Data)
	plateID := firstNonEmpty(
		textValue(m.Data, "plate_ref"),
		textValue(m.Data, "container_ref"),
		textValue(inMap, "plate_ref"),
		textValue(inMap, "container_ref"),
	)
	opID := firstNonEmpty(textValue(m.Data, "operation_id"), textValue(inMap, "operation_id"), m.ID)
	title := strings.TrimSpace(textValue(m.Data, "title"))
	if title == "" {
		if normKind == "seeding" {
			title = "细胞计数与接种"
		} else {
			title = "工作液比例配制"
		}
	}

	defScope := coreasterdoc.ScopeAllOccupiedWells
	if normKind == "seeding" {
		defScope = coreasterdoc.ScopeCellSeededWells
	}
	scopeStr := firstNonEmpty(textValue(inMap, "target_scope"), textValue(m.Data, "target_scope"))
	scope := defScope
	if scopeStr != "" {
		scope = coreasterdoc.OperationTargetScope(scopeStr)
	}
	groupIDs := calcStringSlice(inMap["group_ids"])
	if len(groupIDs) == 0 {
		groupIDs = calcStringSlice(m.Data["group_ids"])
	}
	explicitWells := calcStringSlice(inMap["explicit_wells"])
	if len(explicitWells) == 0 {
		explicitWells = calcStringSlice(m.Data["explicit_wells"])
	}

	sourceMode := strings.ToLower(strings.TrimSpace(firstNonEmpty(textValue(inMap, "source_mode"), textValue(m.Data, "source_mode"))))
	manualCount := 0
	if rawM, ok := numericValue(inMap["target_well_count"]); ok && math.Trunc(rawM) == rawM && int(rawM) > 0 {
		manualCount = int(rawM)
	}
	if sourceMode == "" {
		if plateID == "" && manualCount > 0 {
			sourceMode = "manual"
		} else {
			sourceMode = "bound"
		}
	}

	containerTitle := ""
	if p := platesByID[plateID]; p != nil {
		containerTitle = firstNonEmpty(strings.TrimSpace(p.Title), fmt.Sprintf("%d 孔板", p.Format))
	}

	rec := RunOperationRecord{
		OperationID:       opID,
		ModuleID:          m.ID,
		Title:             title,
		Kind:              normKind,
		ContainerID:       plateID,
		ContainerTitle:    containerTitle,
		Scope:             scope,
		GroupIDs:          groupIDs,
		ExplicitWells:     explicitWells,
		ManualTargetCount: manualCount,
		SourceMode:        sourceMode,
		Status:            RunOpPending,
	}

	if normKind == "seeding" {
		seedingIn, resolvedWells, bErr := BuildWave1CellSeedingInputsForContext(doc, opCtx, m.Data, nil, nil)
		if bErr != nil {
			rec.Status = RunOpBlocked
			rec.BlockReason = bErr.Error()
			return rec
		}
		targetCount := seedingIn.Seed.TargetWellCount
		if sourceMode == "manual" {
			rec.ManualTargetCount = targetCount
		} else if resolvedWells != nil {
			rec.ResolvedWells = resolvedWells
		}
		seedInput := seedingIn.Seed
		if len(seedingIn.Count.SquareCounts) > 0 {
			cRes := corescimath.CountCells(seedingIn.Count)
			rec.CellCount = &RunCellCountRecord{
				SquareCounts:           append([]int(nil), seedingIn.Count.SquareCounts...),
				DeadCounts:             append([]int(nil), seedingIn.Count.DeadCounts...),
				DilutionFactor:         seedingIn.Count.DilutionFactor,
				ChamberVolumeML:        seedingIn.Count.ChamberVolumeML,
				ViableCellsPerML:       cRes.ViableCellsPerML,
				TotalCellsPerML:        cRes.TotalCellsPerML,
				ViabilityPct:           cRes.ViabilityPct,
				LowViabilityWarn:       cRes.LowViabilityWarn,
				RecordedAt:             now,
				AvailableStockVolumeUL: cloneFloatPtr(seedInput.AvailableStockVolumeUL),
				MinViabilityWarnPct:    func() *float64 { v := seedingIn.Count.MinViabilityWarnPct; return &v }(),
				MinPipetteWarnUL:       func() *float64 { v := seedInput.MinPipetteWarnUL; return &v }(),
			}
			if cRes.HasCount && cRes.ViableCellsPerML > 0 && seedInput.ActualStockCellsPerML == nil {
				v := cRes.ViableCellsPerML
				seedInput.ActualStockCellsPerML = &v
			}
		}
		seedRes := corescimath.ComputeCellSeeding(seedInput)
		rec.PlannedVolumeUL = seedRes.TotalSuspensionUL
		rec.SeedingDerived = &RunSeedingDerived{
			TargetWells:        targetCount,
			TargetCellsPerWell: seedInput.TargetCellsPerWell,
			VolumePerWellUL:    seedInput.VolumePerWellUL,
			OveragePct:         seedInput.OveragePct,
			TotalCellsNeeded:   seedRes.TotalCellsNeeded,
			TotalSuspensionUL:  seedRes.TotalSuspensionUL,
			StockSuspensionUL:  seedRes.StockSuspensionUL,
			MediaVolumeUL:      seedRes.MediaVolumeUL,
			MicroPipetteWarn:   seedRes.MicroPipetteWarn,
			Warnings:           append([]string(nil), seedRes.Warnings...),
		}
		if seedRes.Readiness == corescimath.OpReadinessReady {
			rec.Status = RunOpPending
			rec.BlockReason = ""
		} else if seedRes.Readiness == corescimath.OpReadinessDraftWaitingCount || len(seedingIn.Count.SquareCounts) == 0 {
			rec.Status = RunOpBlocked
			rec.BlockReason = "待录入实测细胞计数后可执行"
		} else {
			rec.Status = RunOpBlocked
			rec.BlockReason = firstNonEmpty(seedRes.ErrorMsg, "细胞接种前置条件未满足")
		}
		return rec
	}

	// ratio_dilution
	ratioIn, resolvedWells, bErr := BuildWave1RatioInputForContext(doc, opCtx, m.Data)
	if bErr != nil {
		rec.Status = RunOpBlocked
		rec.BlockReason = bErr.Error()
		return rec
	}
	if sourceMode == "manual" {
		rec.ManualTargetCount = ratioIn.TargetCount
	} else if resolvedWells != nil {
		rec.ResolvedWells = resolvedWells
	}
	stockLbl := firstNonEmpty(textValue(inMap, "stock_label"), "工作母液")
	dilLbl := firstNonEmpty(textValue(inMap, "diluent_label"), "稀释液")
	rRes := corescimath.ComputeRatioDilution(ratioIn)
	rec.RatioDerived = &RunRatioDerived{
		RatioDenom:        ratioIn.RatioDenom,
		VolumePerTargetUL: ratioIn.VolumePerTargetUL,
		TargetWells:       ratioIn.TargetCount,
		OveragePct:        ratioIn.OveragePct,
		StockVolumeUL:     rRes.StockVolumeUL,
		DiluentVolumeUL:   rRes.DiluentVolumeUL,
		TotalVolumeUL:     rRes.TotalVolumeUL,
		StockLabel:        stockLbl,
		DiluentLabel:      dilLbl,
		MicroPipetteWarn:  rRes.MicroPipetteWarn,
		Valid:             rRes.Valid,
		ErrorMsg:          rRes.ErrorMsg,
	}
	if !rRes.Valid {
		rec.Status = RunOpBlocked
		rec.BlockReason = firstNonEmpty(rRes.ErrorMsg, "配液计算前置条件未满足")
		return rec
	}
	rec.PlannedVolumeUL = rRes.TotalVolumeUL
	rec.Status = RunOpPending
	return rec
}

func normalizeRunNow(now time.Time) time.Time {
	if now.IsZero() {
		return time.Now()
	}
	return now
}

func findRunOperation(run *ScientificRun, opID string) (*RunOperationRecord, error) {
	if run == nil {
		return nil, fmt.Errorf("Run 实例为空")
	}
	for i := range run.Operations {
		if run.Operations[i].OperationID == opID || run.Operations[i].ModuleID == opID {
			return &run.Operations[i], nil
		}
	}
	return nil, fmt.Errorf("未找到操作 %q", opID)
}

func advanceActiveOperation(run *ScientificRun) {
	for _, cand := range run.Operations {
		if cand.Status != RunOpCompleted && cand.Status != RunOpSkipped {
			run.ActiveOperationID = cand.OperationID
			return
		}
	}
}

func recordRunDeviation(run *ScientificRun, opID, kind, content string, now time.Time) {
	run.Deviations = append(run.Deviations, RunDeviationRecord{
		ID:          fmt.Sprintf("dev-%d", len(run.Deviations)+1),
		OperationID: firstNonEmpty(strings.TrimSpace(opID), run.ActiveOperationID),
		Kind:        kind,
		Content:     content,
		RecordedAt:  now,
	})
}

func validateRunWell(run *ScientificRun, containerID, wellID string) error {
	frozenDoc, err := Parse(run.FrozenDesignSource)
	if err != nil {
		return nil
	}
	p, found := frozenDoc.PlateByID(containerID)
	if !found || p == nil {
		return fmt.Errorf("冻结设计中不存在容器 %q", containerID)
	}
	geom, ok := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
	if ok {
		row := int(wellID[0] - 'A')
		col, _ := strconv.Atoi(wellID[1:])
		if !(row >= 0) || row >= geom.Rows || col == 0 || col > geom.Columns {
			return fmt.Errorf("孔位 %s 超出容器 %q 范围 (%dx%d)", wellID, containerID, geom.Rows, geom.Columns)
		}
	}
	return nil
}

func syncRunExcludedWells(run *ScientificRun) {
	merged := map[string]map[string]bool{}
	add := func(cid, well string) {
		w := strings.ToUpper(strings.TrimSpace(well))
		if w == "" || strings.TrimSpace(cid) == "" {
			return
		}
		if merged[cid] == nil {
			merged[cid] = map[string]bool{}
		}
		merged[cid][w] = true
	}
	if frozenDoc, err := Parse(run.FrozenDesignSource); err == nil && frozenDoc != nil {
		flat, _ := flattenModules(frozenDoc.Modules)
		for _, m := range flat {
			if m.Kind == "plate" && m.Plate != nil {
				for _, w := range m.Plate.ExcludedWells {
					add(m.ID, w)
				}
			}
		}
	}
	for cid, wells := range run.WellStatuses {
		for well, st := range wells {
			if st.Removed || len(st.ExcludeFromOps) > 0 {
				add(cid, well)
			}
		}
	}
	out := map[string][]string{}
	for cid, set := range merged {
		var list []string
		for w := range set {
			list = append(list, w)
		}
		sort.Strings(list)
		if len(list) > 0 {
			out[cid] = list
		}
	}
	run.ExcludedWellsByPlate = out
}

func runOpActualSummary(op RunOperationRecord) string {
	if op.Status == RunOpSkipped {
		if strings.TrimSpace(op.SkipReason) != "" {
			return "已跳过（" + op.SkipReason + "）"
		}
		return "已跳过"
	}
	if op.ActualConfirmation == ActualMeasured {
		switch op.Kind {
		case "timer":
			if op.Timer != nil && op.Timer.ActualSec != nil {
				return fmt.Sprintf("实测时长 %d 秒", *op.Timer.ActualSec)
			}
		case "data_table":
			if op.Readout != nil {
				return fmt.Sprintf("实测读数 %d 行", op.Readout.RecordedRows)
			}
		case "seeding":
			s := ""
			if op.CellCount != nil {
				s = fmt.Sprintf("实测 %.2f×10⁶ cells/mL", op.CellCount.ViableCellsPerML/1e6)
			}
			if op.ActualVolumeUL != nil {
				if s != "" {
					s += " · "
				}
				s += fmt.Sprintf("实际配液 %s", formatVolSmart(*op.ActualVolumeUL))
			}
			if s != "" {
				return s
			}
		default:
			if op.ActualVolumeUL != nil {
				return fmt.Sprintf("实际配液 %s", formatVolSmart(*op.ActualVolumeUL))
			}
			if op.Timer != nil && op.Timer.ActualSec != nil {
				return fmt.Sprintf("实测时长 %d 秒", *op.Timer.ActualSec)
			}
			if op.Readout != nil {
				return fmt.Sprintf("实测读数 %d 行", op.Readout.RecordedRows)
			}
		}
		return "已记录实测"
	}
	if op.ActualConfirmation == ActualConfirmedAsPlanned {
		return "已确认按计划执行"
	}
	if op.Status == RunOpCompleted {
		return "已完成（未记录实际数值）"
	}
	return "未记录实测"
}

func runSeedingSummaryText(op *RunOperationRecord) string {
	if op.SeedingDerived != nil && op.SeedingDerived.StockSuspensionUL != nil && op.SeedingDerived.MediaVolumeUL != nil {
		return fmt.Sprintf("悬液 %s + 培养基 %s = %s", formatVolSmart(*op.SeedingDerived.StockSuspensionUL), formatVolSmart(*op.SeedingDerived.MediaVolumeUL), formatVolSmart(op.SeedingDerived.TotalSuspensionUL))
	}
	if op.CellCount != nil {
		return fmt.Sprintf("实测 %.2f×10⁶ cells/mL", op.CellCount.ViableCellsPerML/1e6)
	}
	if op.BlockReason != "" {
		return "阻塞：" + op.BlockReason
	}
	return string(op.Status)
}

func recomputeRunSeeding(run *ScientificRun, op *RunOperationRecord, override RunCellCountOverride, now time.Time) error {
	frozenDoc, err := Parse(run.FrozenDesignSource)
	if err != nil {
		return fmt.Errorf("冻结设计解析失败：%w", err)
	}
	flat, _ := flattenModules(frozenDoc.Modules)
	var mod *Module
	for i := range flat {
		if flat[i].ID == op.ModuleID {
			mod = &flat[i]
			break
		}
	}
	if mod == nil {
		return fmt.Errorf("冻结设计中未找到操作模块 %q", op.ModuleID)
	}
	if override.AvailableStockVolumeUL == nil && op.CellCount != nil && op.CellCount.AvailableStockVolumeUL != nil {
		override.AvailableStockVolumeUL = cloneFloatPtr(op.CellCount.AvailableStockVolumeUL)
	}
	opCtx := BuildRunPlateOperationContext(frozenDoc, run)
	inputs, wells, bErr := BuildWave1CellSeedingInputsForContext(frozenDoc, opCtx, mod.Data, nil, &override)
	if bErr != nil {
		return bErr
	}
	targetCount := inputs.Seed.TargetWellCount
	if targetCount == 0 && op.SourceMode == "manual" {
		targetCount = op.ManualTargetCount
	}
	if !(targetCount > 0) {
		return fmt.Errorf("目标孔数为 0，无法计算接种体积")
	}
	if op.SourceMode == "manual" {
		op.ManualTargetCount = targetCount
	} else if wells != nil {
		op.ResolvedWells = wells
	}
	cRes := corescimath.CountCells(inputs.Count)
	seedInput := inputs.Seed
	seedInput.TargetWellCount = targetCount
	if cRes.HasCount && cRes.ViableCellsPerML > 0 && seedInput.ActualStockCellsPerML == nil {
		v := cRes.ViableCellsPerML
		seedInput.ActualStockCellsPerML = &v
	}
	seedRes := corescimath.ComputeCellSeeding(seedInput)
	op.CellCount = &RunCellCountRecord{
		SquareCounts:           append([]int(nil), inputs.Count.SquareCounts...),
		DeadCounts:             append([]int(nil), inputs.Count.DeadCounts...),
		DilutionFactor:         inputs.Count.DilutionFactor,
		ChamberVolumeML:        inputs.Count.ChamberVolumeML,
		ViableCellsPerML:       cRes.ViableCellsPerML,
		TotalCellsPerML:        cRes.TotalCellsPerML,
		ViabilityPct:           cRes.ViabilityPct,
		LowViabilityWarn:       cRes.LowViabilityWarn,
		RecordedAt:             now,
		AvailableStockVolumeUL: cloneFloatPtr(seedInput.AvailableStockVolumeUL),
		MinViabilityWarnPct:    func() *float64 { v := inputs.Count.MinViabilityWarnPct; return &v }(),
		MinPipetteWarnUL:       func() *float64 { v := seedInput.MinPipetteWarnUL; return &v }(),
	}
	// Persist all calculation-affecting actual inputs.
	setActualInput(op, "squareCounts", append([]int(nil), op.CellCount.SquareCounts...))
	setActualInput(op, "deadCounts", append([]int(nil), op.CellCount.DeadCounts...))
	setActualInput(op, "dilutionFactor", op.CellCount.DilutionFactor)
	setActualInput(op, "chamberVolumeML", op.CellCount.ChamberVolumeML)
	if op.CellCount.AvailableStockVolumeUL != nil {
		setActualInput(op, "availableStockVolumeUL", *op.CellCount.AvailableStockVolumeUL)
	}
	if op.CellCount.MinViabilityWarnPct != nil {
		setActualInput(op, "minViabilityWarnPct", *op.CellCount.MinViabilityWarnPct)
	}
	if op.CellCount.MinPipetteWarnUL != nil {
		setActualInput(op, "minPipetteWarnUL", *op.CellCount.MinPipetteWarnUL)
	}
	op.PlannedVolumeUL = seedRes.TotalSuspensionUL
	op.SeedingDerived = &RunSeedingDerived{
		TargetWells:        targetCount,
		TargetCellsPerWell: seedInput.TargetCellsPerWell,
		VolumePerWellUL:    seedInput.VolumePerWellUL,
		OveragePct:         seedInput.OveragePct,
		TotalCellsNeeded:   seedRes.TotalCellsNeeded,
		TotalSuspensionUL:  seedRes.TotalSuspensionUL,
		StockSuspensionUL:  seedRes.StockSuspensionUL,
		MediaVolumeUL:      seedRes.MediaVolumeUL,
		MicroPipetteWarn:   seedRes.MicroPipetteWarn,
		Warnings:           append([]string(nil), seedRes.Warnings...),
	}
	if seedRes.Readiness == corescimath.OpReadinessReady {
		if op.Status != RunOpCompleted {
			op.Status = RunOpPending
		}
		op.BlockReason = ""
	} else {
		op.Status = RunOpBlocked
		op.BlockReason = firstNonEmpty(seedRes.ErrorMsg, "细胞接种前置条件未满足")
		op.CompletedAt = nil
	}
	return nil
}

// BuildRunPlateOperationContext builds the authoritative container + operation context
// from the frozen Design document and the Run's isolated operations & outlier exclusions.
func BuildRunPlateOperationContext(frozenDoc *Document, run *ScientificRun) coreasterdoc.PlateOperationContext {
	ctx := BuildDocPlateOperationContext(frozenDoc)
	if run == nil {
		return ctx
	}
	if ctx.Operations == nil {
		ctx.Operations = map[string]coreasterdoc.PlateOperationDef{}
	}
	for _, op := range run.Operations {
		if op.OperationID == "" || op.SourceMode == "manual" {
			continue
		}
		excludedSet := map[string]bool{}
		for _, w := range run.ExcludedWellsByPlate[op.ContainerID] {
			key := strings.ToUpper(strings.TrimSpace(w))
			if key == "" {
				continue
			}
			if _, okWS := run.WellStatuses[op.ContainerID][key]; okWS {
				continue
			}
			excludedSet[key] = true
		}
		for wellID, ws := range run.WellStatuses[op.ContainerID] {
			key := strings.ToUpper(strings.TrimSpace(wellID))
			if key == "" {
				continue
			}
			if ws.Removed {
				excludedSet[key] = true
				continue
			}
			for _, oid := range ws.ExcludeFromOps {
				if oid == "*" || oid == op.OperationID || oid == op.ModuleID {
					excludedSet[key] = true
				}
			}
		}
		var excluded []string
		for w := range excludedSet {
			excluded = append(excluded, w)
		}
		if existing, ok := ctx.Operations[op.OperationID]; ok {
			merged := map[string]bool{}
			for _, w := range existing.ExcludedWells {
				merged[strings.ToUpper(strings.TrimSpace(w))] = true
			}
			for _, w := range excluded {
				merged[strings.ToUpper(strings.TrimSpace(w))] = true
			}
			var all []string
			for w := range merged {
				if w != "" {
					all = append(all, w)
				}
			}
			sort.Strings(all)
			existing.ExcludedWells = all
			ctx.Operations[op.OperationID] = existing
		} else {
			ctx.Operations[op.OperationID] = coreasterdoc.PlateOperationDef{
				OperationID:   op.OperationID,
				ContainerID:   op.ContainerID,
				DefaultScope:  op.Scope,
				GroupIDs:      append([]string(nil), op.GroupIDs...),
				ExcludedWells: excluded,
			}
		}
	}
	return ctx
}

// RecordRunCellCount validates live bench counts, computes seeding volumes against the frozen
// operation's target wells, and writes the result strictly into run (never modifying Design).
func RecordRunCellCount(run *ScientificRun, opID string, squares, dead []int, dilution float64, now time.Time) error {
	d := dilution
	return RecordRunCellCountWithOverride(run, opID, RunCellCountOverride{
		SquareCounts:   squares,
		DeadCounts:     dead,
		DilutionFactor: &d,
	}, now)
}

// RecordRunCellCountWithOverride records bench counts through the shared context-aware builder,
// inheriting Design chamber/viability/pipette/stock parameters unless explicitly overridden.
func RecordRunCellCountWithOverride(run *ScientificRun, opID string, override RunCellCountOverride, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，恢复运行后才可录入实测计数", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Kind != "seeding" {
		return fmt.Errorf("操作 %q (%s) 不是细胞计数接种操作", op.Title, op.Kind)
	}
	if op.Status == RunOpCompleted {
		return fmt.Errorf("操作已完成，请使用更正流程 (Amend) 并填写更正原因")
	}
	if len(override.SquareCounts) == 0 {
		return fmt.Errorf("请至少录入 1 个各大格活细胞计数")
	}
	for _, sq := range override.SquareCounts {
		if 0 > sq {
			return fmt.Errorf("活细胞计数必须为非负整数")
		}
	}
	for _, dc := range override.DeadCounts {
		if 0 > dc {
			return fmt.Errorf("死细胞计数必须为非负整数")
		}
	}
	if override.DilutionFactor != nil {
		d := *override.DilutionFactor
		if math.IsNaN(d) || math.IsInf(d, 0) || !(d > 0) {
			return fmt.Errorf("稀释倍数必须大于 0")
		}
	}
	if override.AvailableStockVolumeUL != nil {
		v := *override.AvailableStockVolumeUL
		if math.IsNaN(v) || math.IsInf(v, 0) || !(v >= 0) {
			return fmt.Errorf("可用原液体积不能为负")
		}
	}
	now = normalizeRunNow(now)
	if err := recomputeRunSeeding(run, op, override, now); err != nil {
		return err
	}
	run.UpdatedAt = now
	return nil
}

// AmendRunCellCount audited-corrects a completed (or any) seeding operation's bench counts.
func AmendRunCellCount(run *ScientificRun, opID string, override RunCellCountOverride, reason string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可更正细胞计数", run.Status)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fmt.Errorf("更正原因不能为空")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Kind != "seeding" {
		return fmt.Errorf("操作 %q (%s) 不是细胞计数接种操作", op.Title, op.Kind)
	}
	now = normalizeRunNow(now)
	before := runSeedingSummaryText(op)
	beforeData := cellCountData(op.CellCount)
	if err := recomputeRunSeeding(run, op, override, now); err != nil {
		return err
	}
	after := runSeedingSummaryText(op)
	op.Amendments = append(op.Amendments, RunAmendmentRecord{
		ID:            fmt.Sprintf("%s-amend-%d", op.OperationID, len(op.Amendments)+1),
		Field:         "cell_count",
		Reason:        reason,
		BeforeSummary: before,
		AfterSummary:  after,
		BeforeData:    beforeData,
		AfterData:     cellCountData(op.CellCount),
		AmendedAt:     now,
	})
	recordRunDeviation(run, op.OperationID, "amendment", fmt.Sprintf("更正操作 %s（%s）：%s -> %s", op.Title, reason, before, after), now)
	run.Revision++
	run.UpdatedAt = now
	return nil
}

func resolveRunConfirmMode(confirmMode RunActualConfirmation, actualVolUL *float64) (RunActualConfirmation, error) {
	if actualVolUL != nil {
		return ActualMeasured, nil
	}
	if confirmMode == "" {
		return ActualUnrecorded, nil
	}
	switch confirmMode {
	case ActualUnrecorded, ActualConfirmedAsPlanned, ActualMeasured:
		return confirmMode, nil
	}
	return "", fmt.Errorf("无效的实际确认方式 %q", confirmMode)
}

// CompleteRunOperation records actual execution volume & note and completes an unblocked operation.
func CompleteRunOperation(run *ScientificRun, opID string, actualVolUL *float64, note string, now time.Time) error {
	return CompleteRunOperationWithConfirm(run, opID, "", actualVolUL, note, now)
}

// CompleteRunOperationWithConfirm completes an operation with an explicit actual-confirmation mode.
// A measured actual volume always implies ActualMeasured; completion alone never implies confirmed-as-planned.
func CompleteRunOperationWithConfirm(run *ScientificRun, opID string, confirmMode RunActualConfirmation, actualVolUL *float64, note string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可完成操作", run.Status)
	}
	if actualVolUL != nil && (math.IsNaN(*actualVolUL) || math.IsInf(*actualVolUL, 0) || !(*actualVolUL >= 0)) {
		return fmt.Errorf("实测用量必须为非负数值")
	}
	mode, err := resolveRunConfirmMode(confirmMode, actualVolUL)
	if err != nil {
		return err
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Status == RunOpCompleted {
		return fmt.Errorf("操作已完成，请使用更正记录 (Amend) 填写修改原因")
	}
	if op.Status == RunOpBlocked {
		return fmt.Errorf("当前操作前置条件未满足：%s", firstNonEmpty(op.BlockReason, "请先完成前置输入"))
	}
	now = normalizeRunNow(now)
	// Required checklist gate: block unless explicit override note given.
	hasUncheckedRequired := false
	for _, ci := range op.CheckItems {
		if ci.Required && !ci.Checked {
			hasUncheckedRequired = true
			break
		}
	}
	if hasUncheckedRequired && strings.TrimSpace(note) == "" {
		return fmt.Errorf("存在未核对的必需检查项，请勾选或填写偏离/跳过原因后再完成")
	}
	if actualVolUL != nil {
		v := *actualVolUL
		op.ActualVolumeUL = &v
		setActualInput(op, "actualVolumeUL", v)
	}
	op.ActualConfirmation = mode
	op.ActualNote = strings.TrimSpace(note)
	if strings.TrimSpace(note) != "" {
		setActualInput(op, "actualNote", strings.TrimSpace(note))
	}
	setActualInput(op, "actualConfirmation", string(mode))
	op.Status = RunOpCompleted
	op.SkipReason = ""
	op.BlockReason = ""
	ts := now
	op.CompletedAt = &ts
	run.UpdatedAt = now
	if hasUncheckedRequired {
		recordRunDeviation(run, op.OperationID, "unchecked_required_checklist", fmt.Sprintf("必需检查项未勾选即完成操作 %s，偏离原因：%s", op.Title, strings.TrimSpace(note)), now)
	}
	advanceActiveOperation(run)
	return nil
}

// AmendRunOperationActual audited-corrects an operation actual record.
func AmendRunOperationActual(run *ScientificRun, opID string, confirmMode RunActualConfirmation, actualVolUL *float64, note, reason string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可更正操作记录", run.Status)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fmt.Errorf("更正原因不能为空")
	}
	if actualVolUL != nil && (math.IsNaN(*actualVolUL) || math.IsInf(*actualVolUL, 0) || !(*actualVolUL >= 0)) {
		return fmt.Errorf("实测用量必须为非负数值")
	}
	mode, err := resolveRunConfirmMode(confirmMode, actualVolUL)
	if err != nil {
		return err
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Status == RunOpBlocked {
		return fmt.Errorf("当前操作前置条件未满足：%s", firstNonEmpty(op.BlockReason, "请先完成前置输入"))
	}
	now = normalizeRunNow(now)
	before := runOpActualSummary(*op)
	beforeData := opActualData(op)
	if actualVolUL != nil {
		v := *actualVolUL
		op.ActualVolumeUL = &v
		setActualInput(op, "actualVolumeUL", v)
	} else {
		op.ActualVolumeUL = nil
		setActualInput(op, "actualVolumeUL", nil)
	}
	op.ActualConfirmation = mode
	op.ActualNote = strings.TrimSpace(note)
	setActualInput(op, "actualConfirmation", string(mode))
	if strings.TrimSpace(note) != "" {
		setActualInput(op, "actualNote", strings.TrimSpace(note))
	}
	op.Status = RunOpCompleted
	op.SkipReason = ""
	op.BlockReason = ""
	if op.CompletedAt == nil {
		ts := now
		op.CompletedAt = &ts
	}
	after := runOpActualSummary(*op)
	op.Amendments = append(op.Amendments, RunAmendmentRecord{
		ID:            fmt.Sprintf("%s-amend-%d", op.OperationID, len(op.Amendments)+1),
		Field:         "actual",
		Reason:        reason,
		BeforeSummary: before,
		AfterSummary:  after,
		BeforeData:    beforeData,
		AfterData:     opActualData(op),
		AmendedAt:     now,
	})
	recordRunDeviation(run, op.OperationID, "amendment", fmt.Sprintf("更正操作 %s 实际记录（%s）：%s -> %s", op.Title, reason, before, after), now)
	run.Revision++
	run.UpdatedAt = now
	return nil
}

// SkipRunOperation explicitly skips an operation with an audited reason.
func SkipRunOperation(run *ScientificRun, opID, reason string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可跳过操作", run.Status)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fmt.Errorf("跳过原因不能为空")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Status == RunOpCompleted {
		return fmt.Errorf("操作已完成，请使用更正记录 (Amend) 填写修改原因")
	}
	now = normalizeRunNow(now)
	op.Status = RunOpSkipped
	op.SkipReason = reason
	op.BlockReason = ""
	recordRunDeviation(run, op.OperationID, "skipped", fmt.Sprintf("跳过操作 %s（%s）", op.Title, reason), now)
	run.UpdatedAt = now
	advanceActiveOperation(run)
	return nil
}

// ToggleRunChecklistItem toggles one checklist item owned by a Run operation.
func ToggleRunChecklistItem(run *ScientificRun, opID, itemID string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可更新核对项", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	now = normalizeRunNow(now)
	for i := range op.CheckItems {
		if op.CheckItems[i].ID == itemID {
			op.CheckItems[i].Checked = !op.CheckItems[i].Checked
			if op.CheckItems[i].Checked {
				ts := now
				op.CheckItems[i].CheckedAt = &ts
			} else {
				op.CheckItems[i].CheckedAt = nil
			}
			run.UpdatedAt = now
			return nil
		}
	}
	return fmt.Errorf("未找到核对项 %q", itemID)
}

// RecordRunTimerActual records the measured duration for a timer operation.
func RecordRunTimerActual(run *ScientificRun, opID string, actualSec int, note string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可记录计时实测", run.Status)
	}
	if !(actualSec >= 0) {
		return fmt.Errorf("实际时长不能为负")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Status == RunOpCompleted {
		return fmt.Errorf("操作已完成，请使用更正记录 (Amend) 填写修改原因")
	}
	now = normalizeRunNow(now)
	if op.Timer == nil {
		op.Timer = &RunTimerRecord{}
	}
	v := actualSec
	op.Timer.ActualSec = &v
	ts := now
	op.Timer.FinishedAt = &ts
	op.ActualConfirmation = ActualMeasured
	setActualInput(op, "actualSec", actualSec)
	setActualInput(op, "actualConfirmation", string(ActualMeasured))
	if strings.TrimSpace(note) != "" {
		op.ActualNote = strings.TrimSpace(note)
		setActualInput(op, "actualNote", strings.TrimSpace(note))
	}
	run.UpdatedAt = now
	return nil
}

// AmendRunTimerActual audited-corrects a timer actual record.
func AmendRunTimerActual(run *ScientificRun, opID string, actualSec int, note, reason string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可更正计时实测", run.Status)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fmt.Errorf("更正原因不能为空")
	}
	if !(actualSec >= 0) {
		return fmt.Errorf("实际时长不能为负")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	now = normalizeRunNow(now)
	beforeData := timerDataMap(op.Timer)
	before := runOpActualSummary(*op)
	if op.Timer == nil {
		op.Timer = &RunTimerRecord{}
	}
	v := actualSec
	op.Timer.ActualSec = &v
	ts := now
	op.Timer.FinishedAt = &ts
	op.ActualConfirmation = ActualMeasured
	setActualInput(op, "actualSec", actualSec)
	setActualInput(op, "actualConfirmation", string(ActualMeasured))
	if strings.TrimSpace(note) != "" {
		op.ActualNote = strings.TrimSpace(note)
		setActualInput(op, "actualNote", strings.TrimSpace(note))
	}
	op.Status = RunOpCompleted
	op.BlockReason = ""
	if op.CompletedAt == nil {
		ct := now
		op.CompletedAt = &ct
	}
	after := runOpActualSummary(*op)
	op.Amendments = append(op.Amendments, RunAmendmentRecord{
		ID: fmt.Sprintf("%s-amend-%d", op.OperationID, len(op.Amendments)+1), Field: "timer_actual", Reason: reason,
		BeforeSummary: before, AfterSummary: after, BeforeData: beforeData, AfterData: timerDataMap(op.Timer), AmendedAt: now,
	})
	recordRunDeviation(run, op.OperationID, "amendment", fmt.Sprintf("更正操作 %s 计时实测（%s）：%s -> %s", op.Title, reason, before, after), now)
	run.Revision++
	run.UpdatedAt = now
	return nil
}

// RecordRunReadout records readout rows for a data-table operation.
func RecordRunReadout(run *ScientificRun, opID string, recordedRows int, note string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可记录读数", run.Status)
	}
	if !(recordedRows >= 0) {
		return fmt.Errorf("录入行数不能为负")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Status == RunOpCompleted {
		return fmt.Errorf("操作已完成，请使用更正记录 (Amend) 填写修改原因")
	}
	now = normalizeRunNow(now)
	if op.Readout == nil {
		op.Readout = &RunReadoutRecord{TableID: op.ModuleID, TableTitle: op.Title}
	}
	op.Readout.RecordedRows = recordedRows
	op.Readout.Note = strings.TrimSpace(note)
	op.Readout.ManualSummaryOnly = true
	ts := now
	op.Readout.RecordedAt = &ts
	op.ActualConfirmation = ActualMeasured
	op.ActualNote = strings.TrimSpace(note)
	setActualInput(op, "recordedRows", recordedRows)
	setActualInput(op, "manualSummaryOnly", true)
	setActualInput(op, "actualConfirmation", string(ActualMeasured))
	run.UpdatedAt = now
	return nil
}

// RunPlateReadoutPreview summarizes a parsed plate readout before binding/commit.
type RunPlateReadoutPreview struct {
	OperationID     string              `json:"operationID,omitempty"`
	PlateID         string              `json:"plateID,omitempty"`
	SourceFileName  string              `json:"sourceFileName,omitempty"`
	SourceFormat    string              `json:"sourceFormat,omitempty"`
	SourceSHA256    string              `json:"sourceSHA256,omitempty"`
	Format          int                 `json:"format,omitempty"`
	TotalRows       int                 `json:"totalRows"`
	MatchedWells    int                 `json:"matchedWells"`
	UnmatchedWells  int                 `json:"unmatchedWells"`
	SampleBoundRows int                 `json:"sampleBoundRows"`
	ExcludedRows    int                 `json:"excludedRows"`
	Wells           []string            `json:"wells,omitempty"`
	MetricColumns   []string            `json:"metricColumns,omitempty"`
	MetricUnits     map[string]string   `json:"metricUnits,omitempty"`
	Rows            []RunReadoutWellRow `json:"rows,omitempty"`
}

type readoutWellBinding struct {
	groupID, groupName, role, sampleID string
	replicate                          int
	matched                            bool
}

func resolveReadoutPlate(run *ScientificRun, op *RunOperationRecord, plateID string) (*Document, *Plate, string, error) {
	frozenDoc, err := Parse(run.FrozenDesignSource)
	if err != nil {
		return nil, nil, "", fmt.Errorf("冻结设计解析失败：%w", err)
	}
	plateID = strings.TrimSpace(plateID)
	if plateID == "" && op != nil && strings.TrimSpace(op.ContainerID) != "" {
		plateID = strings.TrimSpace(op.ContainerID)
	}
	var plates []*Plate
	var plateIDs []string
	flat, _ := flattenModules(frozenDoc.Modules)
	for _, m := range flat {
		if m.Kind != "plate" {
			continue
		}
		p := m.Plate
		if p == nil {
			if pp, e2 := plateFromData(m.Data); e2 == nil {
				p = &pp
			}
		}
		if p != nil {
			plates = append(plates, p)
			plateIDs = append(plateIDs, m.ID)
		}
	}
	if plateID != "" {
		for i, id := range plateIDs {
			if id == plateID {
				return frozenDoc, plates[i], plateID, nil
			}
		}
		return nil, nil, "", fmt.Errorf("冻结设计中不存在孔板 %q", plateID)
	}
	if len(plates) == 1 {
		return frozenDoc, plates[0], plateIDs[0], nil
	}
	if len(plates) == 0 {
		return nil, nil, "", fmt.Errorf("冻结设计中不存在孔板，无法导入读数")
	}
	return nil, nil, "", fmt.Errorf("存在多块孔板，请指定 plateID 后再导入读数")
}

func readoutFormatOf(res *labio.PlateImportResult, sourceName string, opts labio.PlateImportOptions) string {
	if res != nil && res.Table != nil && strings.TrimSpace(res.Table.Format) != "" {
		return res.Table.Format
	}
	if strings.TrimSpace(opts.Format) != "" {
		return opts.Format
	}
	ext := strings.ToLower(sourceName)
	if strings.HasSuffix(ext, ".tsv") {
		return "tsv"
	}
	if strings.HasSuffix(ext, ".xlsx") {
		return "xlsx"
	}
	if strings.HasSuffix(ext, ".csv") {
		return "csv"
	}
	return ""
}

func buildReadoutRows(run *ScientificRun, frozenDoc *Document, plate *Plate, plateID string, res *labio.PlateImportResult) []RunReadoutWellRow {
	groupInfo := map[string]GroupInfo{}
	for _, gi := range frozenDoc.GroupList() {
		groupInfo[gi.ID] = gi
		if gi.Name != "" {
			groupInfo[gi.Name] = gi
		}
	}
	wellGroup := map[string]string{}
	for gid, wells := range plate.Groups {
		for _, w := range wells {
			wellGroup[strings.ToUpper(strings.TrimSpace(w))] = gid
		}
	}
	metrics := res.MetricColumns
	var rows []RunReadoutWellRow
	for _, rd := range res.Ordered {
		well := strings.ToUpper(strings.TrimSpace(rd.Coord))
		if well == "" {
			continue
		}
		hasMetricVals := len(rd.MetricValues) > 0 || len(rd.MetricRaws) > 0
		if rd.Value == nil && strings.TrimSpace(rd.Raw) == "" && !hasMetricVals {
			continue
		}
		b := readoutWellBinding{matched: false}
		if gid, ok := wellGroup[well]; ok {
			b.groupID = gid
			b.matched = true
			if gi, ok2 := groupInfo[gid]; ok2 {
				b.groupName = firstNonEmpty(gi.Name, gid)
				b.role = strings.TrimSpace(gi.Role)
			} else {
				b.groupName = gid
			}
		}
		if plate.Roles != nil {
			if r, ok := plate.Roles[well]; ok && strings.TrimSpace(r) != "" {
				b.role = strings.TrimSpace(r)
			}
		}
		if rd.Group != "" && b.groupID == "" {
			b.groupID = rd.Group
			b.groupName = rd.Group
			b.matched = true
		}
		if rd.Role != "" && b.role == "" {
			b.role = rd.Role
		}
		if plate.Samples != nil {
			b.sampleID = strings.TrimSpace(plate.Samples[well])
		}
		if b.sampleID == "" {
			b.sampleID = strings.TrimSpace(rd.SampleID)
			if b.sampleID != "" {
				b.matched = true
			}
		}
		if plate.Replicates != nil {
			if rv, ok := plate.Replicates[well]; ok {
				b.replicate = rv
			}
		}
		if b.replicate == 0 {
			b.replicate = rd.Replicate
			if b.replicate == 0 {
				b.replicate = rd.TechReplicate
			}
		}
		excluded := false
		excludeReason := ""
		if run != nil && run.WellStatuses != nil && run.WellStatuses[plateID] != nil {
			if st, ok := run.WellStatuses[plateID][well]; ok {
				if st.Removed {
					excluded = true
					excludeReason = "removed"
				} else if st.ExcludeFromAnalysis {
					excluded = true
					excludeReason = "exclude_from_analysis"
				}
			}
		}
		makeRow := func(metric string, val *float64, raw, unit string) RunReadoutWellRow {
			status := labio.ClassifyValueStatus(raw, val)
			var vcopy *float64
			if val != nil {
				vv := *val
				vcopy = &vv
			}
			return RunReadoutWellRow{
				RunID: run.RunID, RunNumber: run.RunNumber, PlateID: plateID, Well: well,
				GroupID: b.groupID, GroupName: b.groupName, Role: b.role, SampleID: b.sampleID,
				Replicate: b.replicate, Metric: metric, Value: vcopy, ValueStatus: status,
				RawValue: raw, Unit: unit, Excluded: excluded, ExcludeReason: excludeReason,
			}
		}
		if len(metrics) > 0 && hasMetricVals {
			for _, mc := range metrics {
				var mv *float64
				if rd.MetricValues != nil {
					mv = rd.MetricValues[mc]
				}
				raw := ""
				if rd.MetricRaws != nil {
					raw = rd.MetricRaws[mc]
				}
				unit := ""
				if res.MetricUnits != nil {
					unit = res.MetricUnits[mc]
				}
				rows = append(rows, makeRow(mc, mv, raw, unit))
			}
		} else {
			rows = append(rows, makeRow("value", rd.Value, rd.Raw, ""))
		}
		_ = b.matched
	}
	return rows
}

func readoutPreviewCounts(rows []RunReadoutWellRow) (matched, unmatched, sampleBound, excluded int, wells []string) {
	seenWell := map[string]bool{}
	matchedWells := map[string]bool{}
	for _, r := range rows {
		if r.GroupID != "" || r.SampleID != "" {
			matchedWells[r.Well] = true
		}
		if r.SampleID != "" {
			sampleBound++
		}
		if r.Excluded {
			excluded++
		}
		if !seenWell[r.Well] {
			seenWell[r.Well] = true
			wells = append(wells, r.Well)
		}
	}
	matched = len(matchedWells)
	unmatched = len(seenWell) - matched
	if 0 > unmatched {
		unmatched = 0
	}
	sort.Strings(wells)
	return matched, unmatched, sampleBound, excluded, wells
}

func computeCCK8Summary(run *ScientificRun, frozenDoc *Document, plate *Plate, plateID string, rows []RunReadoutWellRow, sha string) *RunCCK8Summary {
	// Cross-plate ambiguity guard: multiple plates without explicit linkage.
	plateSet := map[string]bool{}
	for _, r := range rows {
		if r.PlateID != "" {
			plateSet[r.PlateID] = true
		}
	}
	if len(plateSet) >= 2 {
		linkage := ""
		if plate != nil {
			linkage = strings.TrimSpace(plate.SampleLinkage)
		}
		if linkage != "shared_units" && linkage != "independent_units" {
			return nil
		}
	}
	if len(rows) == 0 {
		return nil
	}
	primary := rows[0].Metric
	groupRole := map[string]string{}
	for _, gi := range frozenDoc.GroupList() {
		groupRole[gi.ID] = strings.TrimSpace(gi.Role)
		if gi.Name != "" {
			groupRole[gi.Name] = strings.TrimSpace(gi.Role)
		}
	}
	control := ""
	for _, r := range rows {
		gid := firstNonEmpty(r.GroupID, r.GroupName)
		role := firstNonEmpty(r.Role, groupRole[gid], groupRole[r.GroupName])
		if strings.EqualFold(role, "control") || strings.EqualFold(role, "negative_control") || strings.EqualFold(groupRole[gid], "control") || strings.EqualFold(groupRole[r.GroupName], "control") {
			control = gid
			break
		}
	}
	if control == "" {
		for _, r := range rows {
			gid := firstNonEmpty(r.GroupID, r.GroupName)
			role := firstNonEmpty(r.Role, groupRole[gid], groupRole[r.GroupName])
			if strings.EqualFold(role, "vehicle") {
				control = gid
				break
			}
		}
	}
	if control == "" {
		return nil
	}
	if strings.EqualFold(groupRole[control], "blank") || strings.EqualFold(control, "blank") {
		return nil
	}
	var cells []analysis.Cell
	for _, r := range rows {
		if r.Metric != primary || r.Excluded || r.Value == nil {
			continue
		}
		gid := firstNonEmpty(r.GroupID, r.GroupName)
		if gid == "" {
			continue
		}
		role := firstNonEmpty(r.Role, groupRole[gid], groupRole[r.GroupName])
		if strings.EqualFold(role, "blank") {
			continue
		}
		st := analysis.Raw
		switch strings.ToLower(r.ValueStatus) {
		case "missing":
			st = analysis.Missing
		case "overflow", "invalid":
			st = analysis.Invalid
		case "undetected":
			st = analysis.Undetected
		}
		cells = append(cells, analysis.Cell{Group: gid, SampleID: r.SampleID, Replicate: r.Replicate, Value: r.Value, Status: st})
	}
	if len(cells) == 0 {
		return nil
	}
	res, err := analysis.AnalyzeCCK8(cells, control, analysis.Provenance{BatchID: sha, EventID: "run-readout:" + sha})
	if err != nil {
		return nil
	}
	sum := &RunCCK8Summary{ControlGroup: res.ControlGroup}
	for pid := range plateSet {
		sum.PlateIDs = append(sum.PlateIDs, pid)
	}
	sort.Strings(sum.PlateIDs)
	for _, g := range res.Groups {
		sum.Groups = append(sum.Groups, RunCCK8Group{Group: g.Group, N: g.N, Missing: g.Missing, Invalid: g.Invalid, Undetected: g.Undetected, Mean: g.Mean, SD: g.SD, RelativeActivity: g.RelativeActivity})
	}
	_ = plateID
	return sum
}

// PreviewRunPlateReadout parses rawBytes and builds bound preview rows without mutating run.
func PreviewRunPlateReadout(run *ScientificRun, opID, plateID, sourceName string, rawBytes []byte, opts labio.PlateImportOptions) (RunPlateReadoutPreview, error) {
	if run == nil {
		return RunPlateReadoutPreview{}, fmt.Errorf("Run 实例为空")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return RunPlateReadoutPreview{}, err
	}
	res, err := labio.ImportPlateMatrix(rawBytes, opts)
	if err != nil {
		return RunPlateReadoutPreview{}, err
	}
	frozenDoc, plate, resolvedPlateID, err := resolveReadoutPlate(run, op, plateID)
	if err != nil {
		return RunPlateReadoutPreview{}, err
	}
	rows := buildReadoutRows(run, frozenDoc, plate, resolvedPlateID, res)
	matched, unmatched, sampleBound, excluded, wells := readoutPreviewCounts(rows)
	metrics := res.MetricColumns
	if len(metrics) == 0 {
		metrics = []string{"value"}
	}
	sum256 := sha256.Sum256(rawBytes)
	return RunPlateReadoutPreview{
		OperationID: op.OperationID, PlateID: resolvedPlateID, SourceFileName: sourceName,
		SourceFormat: readoutFormatOf(res, sourceName, opts), SourceSHA256: hex.EncodeToString(sum256[:]),
		Format: res.Format, TotalRows: len(rows), MatchedWells: matched, UnmatchedWells: unmatched,
		SampleBoundRows: sampleBound, ExcludedRows: excluded, Wells: wells,
		MetricColumns: append([]string(nil), metrics...), MetricUnits: res.MetricUnits, Rows: rows,
	}, nil
}

func applyRunPlateReadout(run *ScientificRun, op *RunOperationRecord, plateID, sourceName string, rawBytes []byte, opts labio.PlateImportOptions, now time.Time, note string) error {
	res, err := labio.ImportPlateMatrix(rawBytes, opts)
	if err != nil {
		return err
	}
	frozenDoc, plate, resolvedPlateID, err := resolveReadoutPlate(run, op, plateID)
	if err != nil {
		return err
	}
	rows := buildReadoutRows(run, frozenDoc, plate, resolvedPlateID, res)
	// Cross-plate ambiguity: rows spanning 2+ plates require explicit linkage.
	plateSet := map[string]bool{}
	for _, r := range rows {
		plateSet[r.PlateID] = true
	}
	if len(plateSet) >= 2 {
		linkage := strings.TrimSpace(plate.SampleLinkage)
		if linkage != "shared_units" && linkage != "independent_units" {
			return fmt.Errorf("跨多块孔板读数未确认样本关联 (sample_linkage)，拒绝未确认的跨板分析")
		}
	}
	sum256 := sha256.Sum256(rawBytes)
	sha := hex.EncodeToString(sum256[:])
	metrics := res.MetricColumns
	if len(metrics) == 0 {
		metrics = []string{"value"}
	}
	summary := computeCCK8Summary(run, frozenDoc, plate, resolvedPlateID, rows, sha)
	if op.Readout == nil {
		op.Readout = &RunReadoutRecord{TableID: op.ModuleID, TableTitle: op.Title}
	}
	op.Readout.SourceFileName = sourceName
	op.Readout.SourceFormat = readoutFormatOf(res, sourceName, opts)
	op.Readout.SourceSHA256 = sha
	op.Readout.PlateID = resolvedPlateID
	op.Readout.MetricColumns = append([]string(nil), metrics...)
	if len(res.MetricUnits) > 0 {
		op.Readout.MetricUnits = map[string]string{}
		for k, v := range res.MetricUnits {
			op.Readout.MetricUnits[k] = v
		}
	} else {
		op.Readout.MetricUnits = nil
	}
	op.Readout.Rows = rows
	op.Readout.AnalysisSummary = summary
	op.Readout.ManualSummaryOnly = false
	op.Readout.RecordedRows = len(rows)
	op.Readout.Note = strings.TrimSpace(note)
	ts := now
	op.Readout.RecordedAt = &ts
	op.ActualConfirmation = ActualMeasured
	if strings.TrimSpace(note) != "" {
		op.ActualNote = strings.TrimSpace(note)
	}
	op.Status = RunOpCompleted
	op.BlockReason = ""
	if op.CompletedAt == nil {
		ct := now
		op.CompletedAt = &ct
	} else {
		ct := now
		op.CompletedAt = &ct
	}
	setActualInput(op, "sourceFileName", sourceName)
	setActualInput(op, "sourceSHA256", sha)
	setActualInput(op, "sourceFormat", op.Readout.SourceFormat)
	setActualInput(op, "plateID", resolvedPlateID)
	setActualInput(op, "recordedRows", len(rows))
	setActualInput(op, "manualSummaryOnly", false)
	setActualInput(op, "actualConfirmation", string(ActualMeasured))
	advanceActiveOperation(run)
	run.UpdatedAt = now
	return nil
}

// ImportRunPlateReadout imports a real plate-reader file into a running Run operation.
func ImportRunPlateReadout(run *ScientificRun, opID, plateID, sourceName string, rawBytes []byte, opts labio.PlateImportOptions, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可导入读数", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Status == RunOpCompleted {
		return fmt.Errorf("请使用更正读数 (AmendRunReadout) 填写修改原因")
	}
	now = normalizeRunNow(now)
	return applyRunPlateReadout(run, op, plateID, sourceName, rawBytes, opts, now, op.ActualNote)
}

// AmendRunReadout audited-corrects a readout operation with a newly imported file.
func AmendRunReadout(run *ScientificRun, opID, plateID, sourceName string, rawBytes []byte, opts labio.PlateImportOptions, note, reason string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可更正读数", run.Status)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fmt.Errorf("更正原因不能为空")
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	now = normalizeRunNow(now)
	beforeData := readoutDataMap(op.Readout)
	before := runOpActualSummary(*op)
	if err := applyRunPlateReadout(run, op, plateID, sourceName, rawBytes, opts, now, note); err != nil {
		return err
	}
	after := runOpActualSummary(*op)
	op.Amendments = append(op.Amendments, RunAmendmentRecord{
		ID: fmt.Sprintf("%s-amend-%d", op.OperationID, len(op.Amendments)+1), Field: "readout", Reason: reason,
		BeforeSummary: before, AfterSummary: after, BeforeData: beforeData, AfterData: readoutDataMap(op.Readout), AmendedAt: now,
	})
	recordRunDeviation(run, op.OperationID, "amendment", fmt.Sprintf("更正操作 %s 读数（%s）：%s -> %s", op.Title, reason, before, after), now)
	run.Revision++
	run.UpdatedAt = now
	return nil
}

// ExportRunTidyCSV exports imported readout rows as tidy CSV.
func ExportRunTidyCSV(run *ScientificRun, opID string) ([]byte, error) {
	if run == nil {
		return nil, fmt.Errorf("Run 实例为空")
	}
	var ops []RunOperationRecord
	if strings.TrimSpace(opID) != "" {
		op, err := findRunOperation(run, opID)
		if err != nil {
			return nil, err
		}
		ops = []RunOperationRecord{*op}
	} else {
		for _, op := range run.Operations {
			if op.Readout != nil && len(op.Readout.Rows) > 0 {
				ops = append(ops, op)
			}
		}
	}
	var obs []labio.TidyObservation
	for _, op := range ops {
		if op.Readout == nil || len(op.Readout.Rows) == 0 {
			continue
		}
		amendCount := strconv.Itoa(len(op.Amendments))
		for _, r := range op.Readout.Rows {
			val := 0.0
			if r.Value != nil {
				val = *r.Value
			}
			status := r.ValueStatus
			if status == "raw" {
				status = "ok"
			}
			if status == "" && r.Value != nil {
				status = "ok"
			}
			obs = append(obs, labio.TidyObservation{
				Experiment: run.DesignTitle, TableID: op.Readout.TableID, PlateID: r.PlateID,
				SampleID: r.SampleID, Well: r.Well, Group: firstNonEmpty(r.GroupName, r.GroupID),
				Role: r.Role, Replicate: r.Replicate, Metric: firstNonEmpty(r.Metric, "value"),
				Value: val, ValueStatus: status, Missing: r.Value == nil, RawValue: r.RawValue,
				Unit: r.Unit, DataKind: "raw", Excluded: r.Excluded, ExcludeReason: r.ExcludeReason,
				Extra: map[string]string{
					"run_id": run.RunID, "run_number": strconv.Itoa(run.RunNumber),
					"source_file": op.Readout.SourceFileName, "source_sha256": op.Readout.SourceSHA256,
					"amendment_count": amendCount,
				},
			})
		}
	}
	if len(obs) == 0 {
		return nil, fmt.Errorf("无真实导入的读数行可导出（ManualSummaryOnly 或空 Rows）")
	}
	return labio.ExportTidyCSV(obs, labio.TidyCSVOptions{IncludeUTF8BOM: true})
}

// RecomputeAndVerifyRun re-runs seeding/ratio calculations from persisted actuals and verifies persisted outputs.
func RecomputeAndVerifyRun(run *ScientificRun) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	frozenDoc, err := Parse(run.FrozenDesignSource)
	if err != nil {
		return fmt.Errorf("冻结设计解析失败：%w", err)
	}
	opCtx := BuildRunPlateOperationContext(frozenDoc, run)
	flat, _ := flattenModules(frozenDoc.Modules)
	modulesByID := map[string]Module{}
	for _, m := range flat {
		if m.ID != "" {
			modulesByID[m.ID] = m
		}
	}
	for i := range run.Operations {
		op := &run.Operations[i]
		if op.Kind != "seeding" && op.Kind != "ratio_dilution" {
			continue
		}
		mod, ok := modulesByID[op.ModuleID]
		if !ok {
			return fmt.Errorf("操作 %s：冻结设计中未找到模块 %q", op.OperationID, op.ModuleID)
		}
		if op.Kind == "seeding" {
			var override *RunCellCountOverride
			if op.CellCount != nil {
				override = &RunCellCountOverride{
					SquareCounts:           append([]int(nil), op.CellCount.SquareCounts...),
					DeadCounts:             append([]int(nil), op.CellCount.DeadCounts...),
					DilutionFactor:         func() *float64 { v := op.CellCount.DilutionFactor; return &v }(),
					AvailableStockVolumeUL: cloneFloatPtr(op.CellCount.AvailableStockVolumeUL),
				}
				// ActualInputs cross-check for available stock.
				if av, ok2 := anyFloat(op.ActualInputs["availableStockVolumeUL"]); ok2 && op.CellCount.AvailableStockVolumeUL != nil && !approxEqualFloat(av, *op.CellCount.AvailableStockVolumeUL) {
					return fmt.Errorf("操作 %s：ActualInputs.availableStockVolumeUL (%v) 与 CellCount.availableStockVolumeUL (%v) 不一致", op.OperationID, av, *op.CellCount.AvailableStockVolumeUL)
				}
			}
			inputs, _, bErr := BuildWave1CellSeedingInputsForContext(frozenDoc, opCtx, mod.Data, nil, override)
			if bErr != nil {
				return fmt.Errorf("操作 %s：重算接种输入失败：%w", op.OperationID, bErr)
			}
			targetCount := inputs.Seed.TargetWellCount
			if targetCount == 0 && op.SourceMode == "manual" {
				targetCount = op.ManualTargetCount
			}
			seedInput := inputs.Seed
			seedInput.TargetWellCount = targetCount
			cRes := corescimath.CountCells(inputs.Count)
			if cRes.HasCount && cRes.ViableCellsPerML > 0 && seedInput.ActualStockCellsPerML == nil {
				v := cRes.ViableCellsPerML
				seedInput.ActualStockCellsPerML = &v
			}
			seedRes := corescimath.ComputeCellSeeding(seedInput)
			fail := func(field string, got, want any) error {
				return fmt.Errorf("操作 %s：重算不一致 %s：持久化=%v 重算=%v", op.OperationID, field, got, want)
			}
			if op.CellCount != nil {
				if !approxEqualFloat(op.CellCount.ChamberVolumeML, inputs.Count.ChamberVolumeML) {
					return fail("chamberVolumeML", op.CellCount.ChamberVolumeML, inputs.Count.ChamberVolumeML)
				}
				if !approxEqualFloat(op.CellCount.ViableCellsPerML, cRes.ViableCellsPerML) {
					return fail("viableCellsPerML", op.CellCount.ViableCellsPerML, cRes.ViableCellsPerML)
				}
				if !approxEqualFloat(op.CellCount.DilutionFactor, inputs.Count.DilutionFactor) {
					return fail("dilutionFactor", op.CellCount.DilutionFactor, inputs.Count.DilutionFactor)
				}
				if op.CellCount.AvailableStockVolumeUL != nil || seedInput.AvailableStockVolumeUL != nil {
					if op.CellCount.AvailableStockVolumeUL == nil || seedInput.AvailableStockVolumeUL == nil {
						return fail("availableStockVolumeUL", op.CellCount.AvailableStockVolumeUL, seedInput.AvailableStockVolumeUL)
					}
					if !approxEqualFloat(*op.CellCount.AvailableStockVolumeUL, *seedInput.AvailableStockVolumeUL) {
						return fail("availableStockVolumeUL", *op.CellCount.AvailableStockVolumeUL, *seedInput.AvailableStockVolumeUL)
					}
				}
				if op.CellCount.MinViabilityWarnPct != nil && !approxEqualFloat(*op.CellCount.MinViabilityWarnPct, inputs.Count.MinViabilityWarnPct) {
					return fail("minViabilityWarnPct", *op.CellCount.MinViabilityWarnPct, inputs.Count.MinViabilityWarnPct)
				}
				if op.CellCount.MinPipetteWarnUL != nil && !approxEqualFloat(*op.CellCount.MinPipetteWarnUL, seedInput.MinPipetteWarnUL) {
					return fail("minPipetteWarnUL", *op.CellCount.MinPipetteWarnUL, seedInput.MinPipetteWarnUL)
				}
			}
			if op.SeedingDerived != nil {
				d := op.SeedingDerived
				if d.TargetWells != targetCount {
					return fail("seedingDerived.targetWells", d.TargetWells, targetCount)
				}
				if !approxEqualFloat(d.TotalSuspensionUL, seedRes.TotalSuspensionUL) {
					return fail("seedingDerived.totalSuspensionUL", d.TotalSuspensionUL, seedRes.TotalSuspensionUL)
				}
				if !approxEqualFloat(d.TotalCellsNeeded, seedRes.TotalCellsNeeded) {
					return fail("seedingDerived.totalCellsNeeded", d.TotalCellsNeeded, seedRes.TotalCellsNeeded)
				}
				if (d.StockSuspensionUL == nil) != (seedRes.StockSuspensionUL == nil) {
					return fail("seedingDerived.stockSuspensionUL", d.StockSuspensionUL, seedRes.StockSuspensionUL)
				}
				if d.StockSuspensionUL != nil && seedRes.StockSuspensionUL != nil && !approxEqualFloat(*d.StockSuspensionUL, *seedRes.StockSuspensionUL) {
					return fail("seedingDerived.stockSuspensionUL", *d.StockSuspensionUL, *seedRes.StockSuspensionUL)
				}
				if (d.MediaVolumeUL == nil) != (seedRes.MediaVolumeUL == nil) {
					return fail("seedingDerived.mediaVolumeUL", d.MediaVolumeUL, seedRes.MediaVolumeUL)
				}
				if d.MediaVolumeUL != nil && seedRes.MediaVolumeUL != nil && !approxEqualFloat(*d.MediaVolumeUL, *seedRes.MediaVolumeUL) {
					return fail("seedingDerived.mediaVolumeUL", *d.MediaVolumeUL, *seedRes.MediaVolumeUL)
				}
			}
			// Status verification for non-terminal ops.
			if op.Status != RunOpCompleted && op.Status != RunOpSkipped {
				if seedRes.Readiness == corescimath.OpReadinessReady {
					if op.Status != RunOpPending {
						return fail("status", op.Status, RunOpPending)
					}
				} else if op.Status != RunOpBlocked {
					return fail("status", op.Status, RunOpBlocked)
				}
			}
			continue
		}
		// ratio_dilution
		ratioIn, _, bErr := BuildWave1RatioInputForContext(frozenDoc, opCtx, mod.Data)
		if bErr != nil {
			return fmt.Errorf("操作 %s：重算配液输入失败：%w", op.OperationID, bErr)
		}
		// ActualInputs may carry ratio overrides; verify they match persisted derived when present.
		rRes := corescimath.ComputeRatioDilution(ratioIn)
		if op.RatioDerived != nil {
			d := op.RatioDerived
			if !approxEqualFloat(d.TotalVolumeUL, rRes.TotalVolumeUL) || !approxEqualFloat(d.StockVolumeUL, rRes.StockVolumeUL) || !approxEqualFloat(d.DiluentVolumeUL, rRes.DiluentVolumeUL) {
				return fmt.Errorf("操作 %s：重算不一致 ratioDerived：持久化 total=%v stock=%v diluent=%v 重算 total=%v stock=%v diluent=%v", op.OperationID, d.TotalVolumeUL, d.StockVolumeUL, d.DiluentVolumeUL, rRes.TotalVolumeUL, rRes.StockVolumeUL, rRes.DiluentVolumeUL)
			}
			if d.Valid != rRes.Valid {
				return fmt.Errorf("操作 %s：重算不一致 ratioDerived.valid：持久化=%v 重算=%v", op.OperationID, d.Valid, rRes.Valid)
			}
		}
		if op.Status != RunOpCompleted && op.Status != RunOpSkipped {
			if rRes.Valid {
				if op.Status != RunOpPending {
					return fmt.Errorf("操作 %s：重算不一致 status：持久化=%s 重算=%s", op.OperationID, op.Status, RunOpPending)
				}
			} else if op.Status != RunOpBlocked {
				return fmt.Errorf("操作 %s：重算不一致 status：持久化=%s 重算=%s", op.OperationID, op.Status, RunOpBlocked)
			}
		}
	}
	return nil
}

// SetRunWellStatus stores one decoupled well status and syncs ExcludedWellsByPlate
// strictly from removed/op-excluded wells (flagged wells never enter it).
func SetRunWellStatus(run *ScientificRun, containerID, wellID string, st RunWellStatusRecord, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，恢复运行后才可更新孔位状态", run.Status)
	}
	containerID = strings.TrimSpace(containerID)
	wellID = strings.ToUpper(strings.TrimSpace(wellID))
	if containerID == "" || !isCanonicalWellCoord(wellID) {
		return fmt.Errorf("请提供有效的容器与孔位坐标（例如 B4）")
	}
	if err := validateRunWell(run, containerID, wellID); err != nil {
		return err
	}
	now = normalizeRunNow(now)
	st.ContainerID = containerID
	st.WellID = wellID
	st.UpdatedAt = now
	var opsList []string
	seen := map[string]bool{}
	for _, oid := range st.ExcludeFromOps {
		oid = strings.TrimSpace(oid)
		if oid != "" && !seen[oid] {
			seen[oid] = true
			opsList = append(opsList, oid)
		}
	}
	st.ExcludeFromOps = opsList
	if run.WellStatuses == nil {
		run.WellStatuses = map[string]map[string]RunWellStatusRecord{}
	}
	if run.WellStatuses[containerID] == nil {
		run.WellStatuses[containerID] = map[string]RunWellStatusRecord{}
	}
	run.WellStatuses[containerID][wellID] = st
	syncRunExcludedWells(run)
	syncRunReadoutExclusionsAndSummary(run)
	run.UpdatedAt = now
	return nil
}

func syncRunReadoutExclusionsAndSummary(run *ScientificRun) {
	if run == nil {
		return
	}
	frozenDoc, err := Parse(run.FrozenDesignSource)
	if err != nil || frozenDoc == nil {
		return
	}
	flat, _ := flattenModules(frozenDoc.Modules)
	plates := map[string]*Plate{}
	for _, m := range flat {
		if m.Kind == "plate" && m.Plate != nil && m.ID != "" {
			plates[m.ID] = m.Plate
		}
	}
	for i := range run.Operations {
		op := &run.Operations[i]
		ro := op.Readout
		if ro == nil || ro.ManualSummaryOnly || len(ro.Rows) == 0 {
			continue
		}
		for j := range ro.Rows {
			r := &ro.Rows[j]
			pid := firstNonEmpty(r.PlateID, ro.PlateID)
			wid := strings.ToUpper(strings.TrimSpace(r.Well))
			if pid == "" || wid == "" {
				continue
			}
			var ws RunWellStatusRecord
			var hasWS bool
			if run.WellStatuses != nil && run.WellStatuses[pid] != nil {
				ws, hasWS = run.WellStatuses[pid][wid]
			}
			if hasWS && ws.Removed {
				r.Excluded = true
				r.ExcludeReason = firstNonEmpty(strings.TrimSpace(ws.FlagReason), "removed")
			} else if hasWS && ws.ExcludeFromAnalysis {
				r.Excluded = true
				r.ExcludeReason = firstNonEmpty(strings.TrimSpace(ws.FlagReason), "exclude_from_analysis")
			} else if r.ExcludeReason == "removed" || r.ExcludeReason == "exclude_from_analysis" {
				r.Excluded = false
				r.ExcludeReason = ""
			}
		}
		ro.AnalysisSummary = computeCCK8Summary(run, frozenDoc, plates[ro.PlateID], ro.PlateID, ro.Rows, ro.SourceSHA256)
	}
}

// ToggleRunOutlierWell toggles only the flagged marker for wellID; it never excludes the well.
func ToggleRunOutlierWell(run *ScientificRun, containerID, wellID, reason string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，恢复运行后才可标记异常孔", run.Status)
	}
	containerID = strings.TrimSpace(containerID)
	wellID = strings.ToUpper(strings.TrimSpace(wellID))
	if containerID == "" || !isCanonicalWellCoord(wellID) {
		return fmt.Errorf("请提供有效的容器与孔位坐标（例如 B4）")
	}
	now = normalizeRunNow(now)
	if err := validateRunWell(run, containerID, wellID); err != nil {
		return err
	}
	var st RunWellStatusRecord
	if run.WellStatuses != nil && run.WellStatuses[containerID] != nil {
		st = run.WellStatuses[containerID][wellID]
	}
	st.Flagged = !st.Flagged
	kind := "outlier_well_cleared"
	msg := fmt.Sprintf("取消容器 %s 异常孔标记 %s", containerID, wellID)
	if st.Flagged {
		st.FlagReason = firstNonEmpty(strings.TrimSpace(reason), "执行异常")
		kind = "outlier_well"
		msg = fmt.Sprintf("标记异常孔 %s（%s）", wellID, st.FlagReason)
	} else {
		st.FlagReason = ""
	}
	if err := SetRunWellStatus(run, containerID, wellID, st, now); err != nil {
		return err
	}
	recordRunDeviation(run, run.ActiveOperationID, kind, msg, now)
	run.UpdatedAt = now
	return nil
}

// AppendRunDeviation appends a dated execution deviation or observation strictly to run.
func AppendRunDeviation(run *ScientificRun, opID, kind, content string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可记录偏离", run.Status)
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return fmt.Errorf("偏离或观察内容不能为空")
	}
	if strings.TrimSpace(kind) == "" {
		kind = "deviation"
	}
	if now.IsZero() {
		now = time.Now()
	}
	run.Deviations = append(run.Deviations, RunDeviationRecord{
		ID:          fmt.Sprintf("dev-%d", len(run.Deviations)+1),
		OperationID: firstNonEmpty(strings.TrimSpace(opID), run.ActiveOperationID),
		Kind:        kind,
		Content:     content,
		RecordedAt:  now,
	})
	run.UpdatedAt = now
	return nil
}

// PauseRun transitions a running ScientificRun into RunStatusPaused while keeping all recorded data.
func PauseRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("仅进行中状态的 Run 可暂停")
	}
	if now.IsZero() {
		now = time.Now()
	}
	ts := now
	run.Status = RunStatusPaused
	run.PausedAt = &ts
	run.UpdatedAt = now
	return nil
}

// ResumeRun resumes a paused ScientificRun back to RunStatusRunning.
func ResumeRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusPaused {
		return fmt.Errorf("仅已暂停状态的 Run 可恢复")
	}
	if now.IsZero() {
		now = time.Now()
	}
	ts := now
	run.Status = RunStatusRunning
	run.ResumedAt = &ts
	run.UpdatedAt = now
	return nil
}

// CompleteRun completes a running Run only when no operation is pending or blocked and at least one completed.
func CompleteRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可完成 Run", run.Status)
	}
	completed := 0
	var incomplete []string
	for _, op := range run.Operations {
		switch op.Status {
		case RunOpCompleted:
			completed++
		case RunOpBlocked, RunOpPending:
			incomplete = append(incomplete, firstNonEmpty(op.Title, op.OperationID))
		}
	}
	if len(incomplete) > 0 {
		return fmt.Errorf("尚有未完成或阻塞操作（%s），请先完成、明确跳过并说明原因，或提前终止 Run", strings.Join(incomplete, "、"))
	}
	if len(run.Operations) > 0 && completed == 0 {
		return fmt.Errorf("未完成任何有效操作；若全程跳过或中断，请使用「提前终止 Run」并记录原因")
	}
	now = normalizeRunNow(now)
	ts := now
	run.Status = RunStatusCompleted
	run.CompletedAt = &ts
	run.Revision++
	run.UpdatedAt = now
	return nil
}

// TerminateRun terminates a running or paused Run with an audited reason.
func TerminateRun(run *ScientificRun, reason string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning && run.Status != RunStatusPaused {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中或已暂停状态可终止 Run", run.Status)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fmt.Errorf("终止原因不能为空")
	}
	now = normalizeRunNow(now)
	ts := now
	run.Status = RunStatusTerminated
	run.TerminatedAt = &ts
	run.TerminationReason = reason
	recordRunDeviation(run, "", "terminated", fmt.Sprintf("终止 Run（%s）", reason), now)
	run.Revision++
	run.UpdatedAt = now
	return nil
}

// ReopenRun reopens a completed or terminated Run for further recording.
func ReopenRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusCompleted && run.Status != RunStatusTerminated {
		return fmt.Errorf("当前 Run 状态为 %s，仅已完成或已终止状态可重新打开", run.Status)
	}
	now = normalizeRunNow(now)
	ts := now
	run.Status = RunStatusRunning
	run.ResumedAt = &ts
	run.CompletedAt = nil
	run.TerminatedAt = nil
	recordRunDeviation(run, "", "reopened", "重新打开 Run", now)
	run.Revision++
	run.UpdatedAt = now
	return nil
}

// BuildRunReviewSummary builds the Planned vs Actual + Deviation summary for one isolated ScientificRun.
func BuildRunReviewSummary(run *ScientificRun, currentDesignSource string) RunReviewSummary {
	if run == nil {
		return RunReviewSummary{}
	}
	flagged := map[string][]string{}
	opExcluded := map[string][]string{}
	analysisExcluded := map[string][]string{}
	var cids []string
	for cid := range run.WellStatuses {
		cids = append(cids, cid)
	}
	sort.Strings(cids)
	for _, cid := range cids {
		var wellIDs []string
		for wid := range run.WellStatuses[cid] {
			wellIDs = append(wellIDs, wid)
		}
		sort.Strings(wellIDs)
		for _, wid := range wellIDs {
			st := run.WellStatuses[cid][wid]
			well := strings.ToUpper(strings.TrimSpace(wid))
			if st.Flagged {
				flagged[cid] = append(flagged[cid], well)
			}
			if st.ExcludeFromAnalysis {
				analysisExcluded[cid] = append(analysisExcluded[cid], well)
			}
			addToOps := func() {
				for _, rop := range run.Operations {
					if rop.ContainerID == cid {
						opExcluded[rop.OperationID] = append(opExcluded[rop.OperationID], well)
					}
				}
			}
			if st.Removed {
				addToOps()
			}
			for _, oid := range st.ExcludeFromOps {
				if oid == "*" {
					addToOps()
				} else {
					opExcluded[oid] = append(opExcluded[oid], well)
				}
			}
		}
	}
	dedupeSorted := func(m map[string][]string) {
		for k, list := range m {
			sort.Strings(list)
			var out []string
			for i, w := range list {
				if i == 0 || w != list[i-1] {
					out = append(out, w)
				}
			}
			m[k] = out
		}
	}
	dedupeSorted(opExcluded)
	summary := RunReviewSummary{
		RunID:                        run.RunID,
		RunNumber:                    run.RunNumber,
		Status:                       run.Status,
		DesignSnapshotSHA:            run.DesignSnapshotSHA,
		DesignDiverged:               strings.TrimSpace(currentDesignSource) != "" && SourceSHA256Hex(currentDesignSource) != run.DesignSnapshotSHA,
		ExcludedWellsByPlate:         run.ExcludedWellsByPlate,
		Deviations:                   append([]RunDeviationRecord(nil), run.Deviations...),
		TerminationReason:            run.TerminationReason,
		FlaggedWellsByPlate:          flagged,
		OpExcludedWellsByOp:          opExcluded,
		AnalysisExcludedWellsByPlate: analysisExcluded,
	}
	for _, op := range run.Operations {
		switch op.Status {
		case RunOpCompleted:
			summary.CompletedCount++
		case RunOpBlocked:
			summary.BlockedCount++
		default:
			summary.PendingCount++
		}
		wellN := len(op.ResolvedWells)
		if op.SourceMode == "manual" {
			wellN = op.ManualTargetCount
		}
		plannedSum := "—"
		resolvedSum := "—"
		switch op.Kind {
		case "seeding":
			if sd := op.SeedingDerived; sd != nil {
				pw := wellN
				if sd.TargetWells > 0 {
					pw = sd.TargetWells
				}
				plannedSum = fmt.Sprintf("%d 孔 · %s 细胞/孔 · %s/孔 · 余量 %s%% · 总需求 %s 细胞 · 计划混悬液 %s（原悬液浓度：待实测）",
					pw,
					formatCompactFloat(sd.TargetCellsPerWell),
					formatVolSmart(sd.VolumePerWellUL),
					formatCompactFloat(sd.OveragePct),
					formatCompactFloat(sd.TotalCellsNeeded),
					formatVolSmart(sd.TotalSuspensionUL),
				)
			}
			if op.CellCount != nil && op.SeedingDerived != nil && op.SeedingDerived.StockSuspensionUL != nil && op.SeedingDerived.MediaVolumeUL != nil {
				resolvedSum = fmt.Sprintf("实测 %.2f×10⁶ cells/mL → 悬液 %s + 培养基 %s = %s",
					op.CellCount.ViableCellsPerML/1e6,
					formatVolSmart(*op.SeedingDerived.StockSuspensionUL),
					formatVolSmart(*op.SeedingDerived.MediaVolumeUL),
					formatVolSmart(op.SeedingDerived.TotalSuspensionUL),
				)
			} else if op.BlockReason != "" {
				resolvedSum = "待解决阻塞：" + op.BlockReason
			} else {
				resolvedSum = "待录入实测计数后生成"
			}
		case "ratio_dilution":
			if rd := op.RatioDerived; rd != nil {
				tw := wellN
				if rd.TargetWells > 0 {
					tw = rd.TargetWells
				}
				plannedSum = fmt.Sprintf("1:%s · %s/孔 · %d 孔",
					strconv.FormatFloat(rd.RatioDenom, 'f', -1, 64),
					formatVolSmart(rd.VolumePerTargetUL),
					tw,
				)
				if rd.Valid {
					resolvedSum = fmt.Sprintf("%s + %s = %s",
						formatVolSmart(rd.StockVolumeUL),
						formatVolSmart(rd.DiluentVolumeUL),
						formatVolSmart(rd.TotalVolumeUL),
					)
				}
			}
			if resolvedSum == "—" {
				if op.BlockReason != "" {
					resolvedSum = "待解决阻塞：" + op.BlockReason
				} else {
					resolvedSum = "待生成配液方案"
				}
			}
		case "timer":
			if op.Timer != nil {
				plannedSum = fmt.Sprintf("计划时长 %d 分钟", op.Timer.PlannedSec/60)
				if op.Timer.ActualSec != nil {
					resolvedSum = fmt.Sprintf("实际时长 %d 分钟", *op.Timer.ActualSec/60)
				} else {
					resolvedSum = plannedSum
				}
			}
		case "data_table":
			plannedSum = "数据记录表 · " + op.Title
			if op.Readout != nil && op.ActualConfirmation == ActualMeasured {
				resolvedSum = fmt.Sprintf("已录入读数 %d 行", op.Readout.RecordedRows)
			} else {
				resolvedSum = "等待检测读数录入"
			}
		case "step":
			done := 0
			for _, ci := range op.CheckItems {
				if ci.Checked {
					done++
				}
			}
			plannedSum = fmt.Sprintf("工作流步骤 · %d 项核对", len(op.CheckItems))
			resolvedSum = fmt.Sprintf("完成核对 %d/%d", done, len(op.CheckItems))
		}
		confirm := op.ActualConfirmation
		if confirm == "" {
			confirm = ActualUnrecorded
		}
		comp := RunReviewOpComparison{
			OperationID:        op.OperationID,
			Title:              op.Title,
			Kind:               op.Kind,
			ContainerID:        op.ContainerID,
			ContainerTitle:     op.ContainerTitle,
			TargetWellCount:    wellN,
			Status:             op.Status,
			BlockReason:        op.BlockReason,
			PlannedSummary:     plannedSum,
			ResolvedSummary:    resolvedSum,
			ActualSummary:      runOpActualSummary(op),
			ActualConfirmation: confirm,
			SkipReason:         op.SkipReason,
			AmendmentCount:     len(op.Amendments),
			PlannedVolumeUL:    op.PlannedVolumeUL,
			ActualVolumeUL:     op.ActualVolumeUL,
			Note:               op.ActualNote,
			CompletedAt:        op.CompletedAt,
		}
		if op.ActualVolumeUL != nil && op.PlannedVolumeUL > 0 {
			delta := *op.ActualVolumeUL - op.PlannedVolumeUL
			pct := (delta / op.PlannedVolumeUL) * 100.0
			comp.DeltaVolumeUL = &delta
			comp.DeltaVolumePct = &pct
		}
		summary.Operations = append(summary.Operations, comp)
	}
	return summary
}

func formatVolSmart(ul float64) string {
	if math.Abs(ul) >= 1000 {
		return fmt.Sprintf("%.3f mL", ul/1000.0)
	}
	return fmt.Sprintf("%.1f µL", ul)
}

func formatCompactFloat(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

func isCanonicalWellCoord(w string) bool {
	if len(w) < 2 || w[0] < 'A' || w[0] > 'P' {
		return false
	}
	col, err := strconv.Atoi(w[1:])
	return err == nil && col >= 1 && w[1:] == strconv.Itoa(col)
}

// PlateFormatDimensions returns resolved physical rows and columns for p.
func PlateFormatDimensions(p *Plate) (int, int) {
	if p == nil {
		return 8, 12
	}
	geom, ok := geometryForPlate(p.Format, p.Topology, p.Rows, p.Columns)
	if !ok || geom.Rows <= 0 || geom.Columns <= 0 {
		return 8, 12
	}
	return geom.Rows, geom.Columns
}
