package asterdoc

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	coreanalysis "github.com/LLLin000/AsterCore/analysis"
	coreasterdoc "github.com/LLLin000/AsterCore/asterdoc"
	corescimath "github.com/LLLin000/AsterCore/scimath"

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
	PlannedSec     int                   `json:"plannedSec"`
	ActualSec      *int                  `json:"actualSec,omitempty"`
	ActionKind     string                `json:"actionKind,omitempty"` // "wait" | "hands_on"
	StartedAt      *time.Time            `json:"startedAt,omitempty"`
	FinishedAt     *time.Time            `json:"finishedAt,omitempty"`
	Status         string                `json:"status,omitempty"`
	AccumulatedSec int                   `json:"accumulatedSec,omitempty"`
	WindowMinSec   int                   `json:"windowMinSec,omitempty"`
	WindowMaxSec   int                   `json:"windowMaxSec,omitempty"`
	OvertimeSec    int                   `json:"overtimeSec,omitempty"`
	Phases         []RunTimerPhaseRecord `json:"phases,omitempty"`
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

// RunExperimentalUnitStat tracks unit-level biological summary inside a CCK-8 group.
type RunExperimentalUnitStat struct {
	SampleID       string    `json:"sampleID"`
	PlateID        string    `json:"plateID,omitempty"`
	ReplicateCount int       `json:"replicateCount"`
	Mean           float64   `json:"mean"`
	SD             float64   `json:"sd"`
	CV             float64   `json:"cv"`
	SDEstimable    bool      `json:"sdEstimable"`
	CVEstimable    bool      `json:"cvEstimable"`
	Values         []float64 `json:"values,omitempty"`
}

// RunCCK8Group mirrors coreanalysis.CCK8Group with camelCase JSON tags.
type RunCCK8Group struct {
	Group            string                    `json:"group"`
	N                int                       `json:"n"`
	UnitN            int                       `json:"unitN"`
	WellN            int                       `json:"wellN"`
	Missing          int                       `json:"missing"`
	Invalid          int                       `json:"invalid"`
	Undetected       int                       `json:"undetected"`
	Excluded         int                       `json:"excluded"`
	Mean             float64                   `json:"mean"`
	SD               float64                   `json:"sd"`
	SDEstimable      bool                      `json:"sdEstimable"`
	WellMean         float64                   `json:"wellMean"`
	WellSD           float64                   `json:"wellSD"`
	WellSDEstimable  bool                      `json:"wellSDEstimable"`
	CorrectedMean    *float64                  `json:"correctedMean,omitempty"`
	RelativeActivity float64                   `json:"relativeActivity"`
	Units            []RunExperimentalUnitStat `json:"units,omitempty"`
}

// RunCCK8Summary is the persisted CCK-8 analysis for one bound readout dataset.
type RunCCK8Summary struct {
	Metric            string         `json:"metric,omitempty"`
	Unit              string         `json:"unit,omitempty"`
	ControlGroup      string         `json:"controlGroup,omitempty"`
	PlateIDs          []string       `json:"plateIDs,omitempty"`
	AggregationLevel  string         `json:"aggregationLevel,omitempty"`
	BlankMode         string         `json:"blankMode,omitempty"`
	BlankGroup        string         `json:"blankGroup,omitempty"`
	BlankMean         *float64       `json:"blankMean,omitempty"`
	NormalizationMode string         `json:"normalizationMode,omitempty"`
	DatasetSHA256     string         `json:"datasetSHA256,omitempty"`
	DatasetRevision   int            `json:"datasetRevision,omitempty"`
	Groups            []RunCCK8Group `json:"groups,omitempty"`
}

// RunReadoutRecord holds raw data-table readout recording state for one Run operation.
type RunReadoutRecord struct {
	TableID           string              `json:"tableID"`
	TableTitle        string              `json:"tableTitle,omitempty"`
	RecordedRows      int                 `json:"recordedRows"`
	Note              string              `json:"note,omitempty"`
	RecordedAt        *time.Time          `json:"recordedAt,omitempty"`
	SourceFileName     string              `json:"sourceFileName,omitempty"`
	SourceFormat       string              `json:"sourceFormat,omitempty"`
	SourceSHA256       string              `json:"sourceSHA256,omitempty"`
	RawSourceBase64    string              `json:"rawSourceBase64,omitempty"`
	RawSourceAssetPath string              `json:"rawSourceAssetPath,omitempty"`
	RawSourceSizeBytes int64               `json:"rawSourceSizeBytes,omitempty"`
	DatasetRevision    int                 `json:"datasetRevision,omitempty"`
	PlateID           string              `json:"plateID,omitempty"`
	MetricColumns     []string            `json:"metricColumns,omitempty"`
	MetricUnits       map[string]string   `json:"metricUnits,omitempty"`
	Rows              []RunReadoutWellRow `json:"rows,omitempty"`
	AnalysisSummary   *RunCCK8Summary     `json:"analysisSummary,omitempty"`
	ManualSummaryOnly bool                `json:"manualSummaryOnly,omitempty"`
}

// RunAnalysisBinding explicitly binds an analysis method to a Run readout dataset and parameters.
type RunAnalysisBinding struct {
	AnalysisID              string             `json:"analysisID,omitempty"`
	OperationID             string             `json:"operationID,omitempty"`
	TableID                 string             `json:"tableID,omitempty"`
	PlateID                 string             `json:"plateID,omitempty"`
	Method                  string             `json:"method"` // "cck8_viability" | "standard_curve_bca"
	Metric                  string             `json:"metric"`
	Unit                    string             `json:"unit,omitempty"`
	ControlGroup            string             `json:"controlGroup,omitempty"`
	BlankMode               string             `json:"blankMode,omitempty"` // "none" | "already_subtracted" | "group" | "fixed_value"
	BlankGroup              string             `json:"blankGroup,omitempty"`
	BlankValue              *float64           `json:"blankValue,omitempty"`
	NormalizationMode       string             `json:"normalizationMode,omitempty"`
	CurveModel              string             `json:"curveModel,omitempty"` // "ols" | "wls_1_x" | "wls_1_x2" | "4pl"
	ConcUnit                string             `json:"concUnit,omitempty"`
	StandardConcByWell      map[string]float64 `json:"standardConcByWell,omitempty"`
	UnknownDilutionBySample map[string]float64 `json:"unknownDilutionBySample,omitempty"`
}

// RunStdCurveDilutionResult holds back-calculated concentration for one (sample, dilution) condition.
type RunStdCurveDilutionResult struct {
	DilutionFactor float64  `json:"dilutionFactor"`
	Well           string   `json:"well,omitempty"`
	WellCount      int      `json:"wellCount,omitempty"`
	Signal         float64  `json:"signal"`
	DilutedConc    *float64 `json:"dilutedConc,omitempty"`
	UndilutedConc  *float64 `json:"undilutedConc,omitempty"`
	RangeFlag      string   `json:"rangeFlag"`
}

// RunStdCurveUnknownResult holds back-calculated concentration (diluted and dilution-corrected)
// for an unknown well or experimental unit, rolling up across distinct dilutions when present.
type RunStdCurveUnknownResult struct {
	SampleID         string                      `json:"sampleID"`
	Well             string                      `json:"well,omitempty"`
	WellCount        int                         `json:"wellCount,omitempty"`
	Signal           float64                     `json:"signal"`
	DilutionFactor   float64                     `json:"dilutionFactor"`
	DilutedConc      *float64                    `json:"dilutedConc,omitempty"`
	UndilutedConc    *float64                    `json:"undilutedConc,omitempty"`
	UndilutedSD      *float64                    `json:"undilutedSD,omitempty"`
	InRangeDilutionN int                         `json:"inRangeDilutionN,omitempty"`
	RangeFlag        string                      `json:"rangeFlag"`
	Dilutions        []RunStdCurveDilutionResult `json:"dilutions,omitempty"`
}

// RunStdCurveResult holds the fitted standard curve and back-calculated unknowns for a Run readout.
type RunStdCurveResult struct {
	Model              string                     `json:"model"`
	Converged          bool                       `json:"converged"`
	ErrorMsg           string                     `json:"errorMsg,omitempty"`
	R2                 float64                    `json:"r2"`
	RMSE               float64                    `json:"rmse"`
	Slope              float64                    `json:"slope,omitempty"`
	Intercept          float64                    `json:"intercept,omitempty"`
	CalibrationMin     float64                    `json:"calibrationMin,omitempty"`
	CalibrationMax     float64                    `json:"calibrationMax,omitempty"`
	HasAcceptedRange   bool                       `json:"hasAcceptedRange"`
	AcceptedMin        float64                    `json:"acceptedMin,omitempty"`
	AcceptedMax        float64                    `json:"acceptedMax,omitempty"`
	AcceptedPointCount int                        `json:"acceptedPointCount,omitempty"`
	LLOQ               float64                    `json:"lloq"`
	ULOQ               float64                    `json:"uloq"`
	ConcUnit           string                     `json:"concUnit,omitempty"`
	StandardPointN     int                        `json:"standardPointN"`
	ExcludedStdN       int                        `json:"excludedStdN,omitempty"`
	Unknowns           []RunStdCurveUnknownResult `json:"unknowns,omitempty"`
}

// RunAnalysisRecord stores a version-pinned analytical projection bound to one Run readout dataset.
type RunAnalysisRecord struct {
	AnalysisID      string             `json:"analysisID"`
	Binding         RunAnalysisBinding `json:"binding"`
	DatasetSHA256   string             `json:"datasetSHA256,omitempty"`
	DatasetRevision int                `json:"datasetRevision,omitempty"`
	Stale           bool               `json:"stale,omitempty"`
	StaleReason     string             `json:"staleReason,omitempty"`
	CCK8            *RunCCK8Summary    `json:"cck8,omitempty"`
	StandardCurve   *RunStdCurveResult `json:"standardCurve,omitempty"`
	ComputedAt      time.Time          `json:"computedAt"`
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
	ContainerID           string    `json:"containerID"`
	WellID                string    `json:"wellID"`
	Stage                 string    `json:"stage,omitempty"`
	Flagged               bool      `json:"flagged,omitempty"`
	FlagReason            string    `json:"flagReason,omitempty"`
	ExcludeFromOps        []string  `json:"excludeFromOps,omitempty"`
	ExcludeFromAnalysis   bool      `json:"excludeFromAnalysis,omitempty"`
	AnalysisExcludeReason string    `json:"analysisExcludeReason,omitempty"`
	Removed               bool      `json:"removed,omitempty"`
	UpdatedAt             time.Time `json:"updatedAt"`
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
	Status              RunOperationStatus                `json:"status"`
	BlockReason         string                            `json:"blockReason,omitempty"`
	BlockingGateReasons map[string]string                 `json:"blockingGateReasons,omitempty"`
	CellCount          *RunCellCountRecord               `json:"cellCount,omitempty"`
	SeedingDerived     *RunSeedingDerived                `json:"seedingDerived,omitempty"`
	RatioDerived       *RunRatioDerived                  `json:"ratioDerived,omitempty"`
	CompletedAt        *time.Time                        `json:"completedAt,omitempty"`
	StepID             string                            `json:"stepId,omitempty"`
	StepNumber         string                            `json:"stepNumber,omitempty"`
	StepTitle          string                            `json:"stepTitle,omitempty"`
	DayOffset          *int                              `json:"dayOffset,omitempty"`
	CheckItems         []RunChecklistItem                `json:"checkItems,omitempty"`
	Timer              *RunTimerRecord                   `json:"timer,omitempty"`
	Readout            *RunReadoutRecord                 `json:"readout,omitempty"`
	ImageCapture       *RunImageCaptureRecord            `json:"imageCapture,omitempty"`
	AllocationAudit    *coreasterdoc.AllocationAuditSummary `json:"allocationAudit,omitempty"`
	AllocationModel    *coreasterdoc.AllocationMatrixModel  `json:"allocationModel,omitempty"`
	AllocationProgress map[string]string                    `json:"allocationProgress,omitempty"`
	SampleIdentities   map[string]RunSampleIdentityRecord   `json:"sampleIdentities,omitempty"`
	GelLanes           *RunGelLanesRecord                `json:"gelLanes,omitempty"`
	WBMembrane         *RunWBMembraneRecord              `json:"wbMembrane,omitempty"`
	Thermocycler       *RunThermocyclerRecord            `json:"thermocycler,omitempty"`
	MasterMix          *RunMasterMixRecord               `json:"masterMix,omitempty"`
	Wave5              *RunWave5Record                   `json:"wave5,omitempty"`
	Wave6              *RunWave6Record                   `json:"wave6,omitempty"`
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
	Analyses             []RunAnalysisRecord                       `json:"analyses,omitempty"`
	ExcludedWellsByPlate map[string][]string                       `json:"excludedWellsByPlate,omitempty"`
	Deviations           []RunDeviationRecord                      `json:"deviations,omitempty"`
	Conclusion           string                                    `json:"conclusion,omitempty"`
	NextIterationNote    string                                    `json:"nextIterationNote,omitempty"`
}

// RunReviewOpComparison compares frozen planned metrics vs Run-recorded actuals for one operation.
type RunReviewOpComparison struct {
	OperationID        string                `json:"operationID"`
	Title              string                `json:"title"`
	Kind               string                `json:"kind"`
	ContainerID        string                `json:"containerID,omitempty"`
	ContainerTitle     string                `json:"containerTitle,omitempty"`
	TargetWellCount    int                   `json:"targetWellCount"`
	TargetBadge        string                `json:"targetBadge,omitempty"`
	Status             RunOperationStatus    `json:"status"`
	BlockReason        string                `json:"blockReason,omitempty"`
	PlannedSummary     string                `json:"plannedSummary"`
	ActualSummary      string                `json:"actualSummary"`
	DeviationSummary   string                `json:"deviationSummary,omitempty"`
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
		return nil, fmt.Errorf("实验设计正文为空，无法开始执行")
	}
	if runNumber <= 0 {
		runNumber = 1
	}
	if now.IsZero() {
		now = time.Now()
	}
	frozenDoc, err := Parse(designSource)
	if err != nil {
		return nil, fmt.Errorf("实验设计存在语法错误，无法开始执行：%w", err)
	}
	if preErr := validateWave4RunPreflight(frozenDoc); preErr != nil {
		return nil, preErr
	}
	if preErr := validateWave5RunPreflight(frozenDoc); preErr != nil {
		return nil, preErr
	}
	if preErr := validateWave6RunPreflight(frozenDoc); preErr != nil {
		return nil, preErr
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
	isExecutableModule := func(mod Module) bool {
		if mod.Kind == "calculator" || mod.Kind == "timer" {
			return true
		}
		if mod.Kind == "data_table" {
			if coreasterdoc.IsFactorialMatrixModule(mod.Data) {
				if fac, ok := coreasterdoc.ParseFactorialMatrix(mod.Data); ok && fac.DesignOnly {
					return false
				}
			}
			return true
		}
		if mod.Kind == "subflow" && coreasterdoc.IsWorkflowDAGSubflow(mod.Data) {
			return true
		}
		if mod.Kind == "checklist" && coreasterdoc.IsQCGateChecklist(mod.Data) {
			return true
		}
		if mod.Kind == "attachment" && (coreasterdoc.IsImageCompareAttachment(mod.Data) || coreasterdoc.IsWBMembraneAttachment(mod.Data) || coreasterdoc.IsQuantCanvasAttachment(mod.Data)) {
			return true
		}
		if mod.Kind == "plate" && mod.Plate != nil {
			cp := localPlateToCorePlate(mod.Plate)
			if coreasterdoc.IsSlideRackPlate(cp) || coreasterdoc.IsGelLanesPlate(cp) || coreasterdoc.IsCryoBoxPlate(cp) || coreasterdoc.IsCultureDishPlate(cp) || coreasterdoc.IsAnimalCagePlate(cp) {
				return true
			}
		}
		return false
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
				if cm, ok := modulesByID[mid]; ok && cm.Kind == "checklist" && !coreasterdoc.IsQCGateChecklist(cm.Data) {
					checks = append(checks, checklistModuleItems(cm, mid)...)
				}
			}
			var owned []Module
			for _, mid := range sn.OwnedModuleIDs {
				if consumedModules[mid] {
					continue
				}
				m, ok := modulesByID[mid]
				if !ok || !isExecutableModule(m) {
					continue
				}
				owned = append(owned, m)
			}
			if len(owned) == 0 {
				title := strings.TrimSpace(sn.Number + " " + sn.Title)
				if title == "" {
					title = strings.TrimSpace(sn.Title)
				}
				var stepTimer *RunTimerRecord
				if durSec := stepNodeDurationSec(sn); durSec > 0 {
					ak := strings.TrimSpace(string(sn.Mode))
					if ak == "" {
						ak = strings.TrimSpace(string(sn.ActionKind))
					}
					if ak == "" {
						ak = "hands_on"
					}
					stepTimer = &RunTimerRecord{
						PlannedSec: durSec,
						ActionKind: ak,
						Status:     "idle",
					}
				}
				ops = append(ops, RunOperationRecord{
					OperationID: sn.ID,
					ModuleID:    sn.ID,
					StepID:      sn.ID,
					StepNumber:  sn.Number,
					StepTitle:   sn.Title,
					DayOffset:   cloneIntPtr(sn.DayOffset),
					Title:       title,
					Kind:        "step",
					CheckItems:  checks,
					Timer:       stepTimer,
					Status:      RunOpPending,
				})
				continue
			}
			for i, m := range owned {
				op := buildRunOpForModule(frozenDoc, opCtx, platesByID, m, now)
				op.StepID = sn.ID
				op.StepNumber = sn.Number
				op.StepTitle = sn.Title
				op.DayOffset = cloneIntPtr(sn.DayOffset)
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
		if consumedModules[m.ID] || !isExecutableModule(m) {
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
			if m.Kind == "checklist" && !coreasterdoc.IsQCGateChecklist(m.Data) {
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

	activeOpID := selectInitialActiveOperationID(ops)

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
		if b, ok := rm["blocking"].(bool); ok && b {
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

func cloneIntPtr(v *int) *int {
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

func parseTimerQuantitySec(v any) int {
	dm, ok := v.(map[string]any)
	if !ok || dm == nil {
		return 0
	}
	val, ok2 := numericValue(dm["value"])
	if !ok2 || val <= 0 {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(textValue(dm, "unit"))) {
	case "d", "day", "days":
		return int(math.Round(val * 86400))
	case "h", "hr", "hrs", "hour", "hours":
		return durationToSec(val, "h")
	case "min", "m", "mins", "minute", "minutes":
		return durationToSec(val, "min")
	default:
		return durationToSec(val, "s")
	}
}

func buildRunTimerOp(m Module) RunOperationRecord {
	inMap := calcInputsMap(m.Data)
	mode := strings.ToLower(strings.TrimSpace(firstNonEmpty(textValue(m.Data, "mode"), textValue(inMap, "mode"))))
	sec := 0
	switch mode {
	case "window":
		if off := parseTimerQuantitySec(firstPresentValue(m.Data, inMap, "offset")); off > 0 {
			sec = off
		} else if d := parseTimerQuantitySec(firstPresentValue(m.Data, inMap, "duration")); d > 0 {
			sec = d
		} else if v, ok := numericValue(firstPresentValue(m.Data, inMap, "duration_sec")); ok && v > 0 {
			sec = int(math.Round(v))
		} else if v, ok := numericValue(firstPresentValue(m.Data, inMap, "duration_min")); ok && v > 0 {
			sec = int(math.Round(v * 60))
		}
	case "cycle":
		rounds := 1
		if rv, ok := numericValue(firstPresentValue(m.Data, inMap, "rounds")); ok && rv >= 1 {
			rounds = int(math.Round(rv))
		}
		phases := mapSlice(m.Data["phases"])
		if len(phases) == 0 {
			phases = mapSlice(inMap["phases"])
		}
		perRound := 0
		for _, ph := range phases {
			if ph == nil {
				continue
			}
			if ps := parseTimerQuantitySec(ph["duration"]); ps > 0 {
				perRound += ps
			} else if v, ok := numericValue(ph["duration_sec"]); ok && v > 0 {
				perRound += int(math.Round(v))
			} else if v, ok := numericValue(ph["duration_min"]); ok && v > 0 {
				perRound += int(math.Round(v * 60))
			}
		}
		if perRound > 0 {
			sec = rounds * perRound
		}
	}
	if sec <= 0 {
		if v, ok := numericValue(firstPresentValue(m.Data, inMap, "duration_sec")); ok && v > 0 {
			sec = int(math.Round(v))
		} else if v, ok := numericValue(firstPresentValue(m.Data, inMap, "duration_min")); ok && v > 0 {
			sec = int(math.Round(v * 60))
		} else if d := parseTimerQuantitySec(firstPresentValue(m.Data, inMap, "duration")); d > 0 {
			sec = d
		} else if off := parseTimerQuantitySec(firstPresentValue(m.Data, inMap, "offset")); off > 0 {
			sec = off
		}
	}
	actionKind := strings.ToLower(strings.TrimSpace(firstNonEmpty(textValue(m.Data, "action"), textValue(inMap, "action"))))
	if actionKind == "" && mode == "window" {
		actionKind = "wait"
	} else if actionKind == "active" {
		actionKind = "hands_on"
	}
	return RunOperationRecord{
		OperationID: firstNonEmpty(textValue(m.Data, "operation_id"), textValue(inMap, "operation_id"), m.ID),
		ModuleID:    m.ID,
		Title:       firstNonEmpty(textValue(m.Data, "title"), textValue(inMap, "title"), "计时"),
		Kind:        "timer",
		Status:      RunOpPending,
		Timer: &RunTimerRecord{
			PlannedSec: sec,
			ActionKind: actionKind,
			Status:     "idle",
		},
	}
}

// RunTimerElapsedSec computes live elapsed seconds for a standard RunTimerRecord,
// recovering elapsed wall-clock time from StartedAt when Status == "running".
func RunTimerElapsedSec(tr *RunTimerRecord, now time.Time) int {
	if tr == nil {
		return 0
	}
	now = normalizeRunNow(now)
	base := tr.AccumulatedSec
	if base < 0 {
		base = 0
	}
	if tr.Status == "running" && tr.StartedAt != nil {
		if delta := int(now.Sub(*tr.StartedAt).Seconds()); delta > 0 {
			base += delta
		}
	}
	if tr.Status == "completed" && tr.ActualSec != nil && *tr.ActualSec > base {
		return *tr.ActualSec
	}
	return base
}

// StartRunTimer starts or resumes a standard timer operation with a wall-clock StartedAt anchor.
func StartRunTimer(run *ScientificRun, opID string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可启动计时", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Status == RunOpCompleted {
		return fmt.Errorf("操作已完成，请使用更正记录 (Amend) 修改计时")
	}
	now = normalizeRunNow(now)
	if op.Timer == nil {
		op.Timer = &RunTimerRecord{}
	}
	if op.Timer.Status != "running" {
		ts := now.UTC()
		op.Timer.StartedAt = &ts
		op.Timer.Status = "running"
	}
	run.UpdatedAt = now
	return nil
}

// PauseRunTimer pauses a running standard timer operation, preserving accumulated seconds.
func PauseRunTimer(run *ScientificRun, opID string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可暂停计时", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.Timer == nil {
		return fmt.Errorf("操作 %q 无计时器状态", opID)
	}
	now = normalizeRunNow(now)
	if op.Timer.Status == "running" {
		op.Timer.AccumulatedSec = RunTimerElapsedSec(op.Timer, now)
		op.Timer.StartedAt = nil
		op.Timer.Status = "paused"
	}
	run.UpdatedAt = now
	return nil
}

// CompleteRunTimer finishes a standard timer operation, setting ActualSec and OvertimeSec,
// marking Status = "completed", and recording an overtime deviation if OvertimeSec > 0.
func CompleteRunTimer(run *ScientificRun, opID string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可结束计时", run.Status)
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
	elapsed := RunTimerElapsedSec(op.Timer, now)
	op.Timer.AccumulatedSec = elapsed
	op.Timer.StartedAt = nil
	ts := now.UTC()
	op.Timer.FinishedAt = &ts
	act := elapsed
	op.Timer.ActualSec = &act
	op.Timer.Status = "completed"
	limit := op.Timer.WindowMaxSec
	if limit <= 0 {
		limit = op.Timer.PlannedSec
	}
	if limit > 0 && elapsed > limit {
		op.Timer.OvertimeSec = elapsed - limit
	} else {
		op.Timer.OvertimeSec = 0
	}
	op.ActualConfirmation = ActualMeasured
	setActualInput(op, "actualSec", elapsed)
	setActualInput(op, "actualConfirmation", string(ActualMeasured))
	if op.Timer.OvertimeSec > 0 {
		recordRunDeviation(run, op.OperationID, "timer_overtime",
			fmt.Sprintf("计时操作 %s 超出计划时长（实测 %s，超时 +%s）",
				op.Title, FormatTimerClockHMS(elapsed), FormatTimerPlannedLabel(op.Timer.OvertimeSec)), now)
	}
	run.UpdatedAt = now
	return nil
}

// FormatTimerClockHMS formats seconds as MM:SS or HH:MM:SS.
func FormatTimerClockHMS(sec int) string {
	return formatClockHMS(sec)
}

// FormatTimerPlannedLabel formats planned or overtime seconds into a compact human label (e.g. 16h, 15m, 1h 30m, 45s).
func FormatTimerPlannedLabel(sec int) string {
	if sec <= 0 {
		return "0s"
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	switch {
	case h > 0 && m > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case h > 0:
		return fmt.Sprintf("%dh", h)
	case m > 0 && s > 0:
		return fmt.Sprintf("%dm %ds", m, s)
	case m > 0:
		return fmt.Sprintf("%dm", m)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

// StepRefMaterial is one lightweight doc-level material@1 item surfaced inside Run mode.
type StepRefMaterial struct {
	ID        string
	Name      string
	Condition string
	Role      string
}

// StepRefProse is one prose@1 block belonging to the active Run step.
type StepRefProse struct {
	ID    string
	Title string
	Tone  string
	Body  string
}

// StepRefParam is one param_table@1 row belonging to the active Run step.
type StepRefParam struct {
	TableID      string
	TableTitle   string
	Key          string
	Label        string
	PlannedValue string
	Unit         string
	RecordActual bool
}

// StepRefSummary holds pure read-only reference context derived from FrozenDesignSource.
// StepRefQuickItem summarizes a plate or subflow block belonging to a Run step
// so Run Console users can immediately see and jump to bench containers/checklists.
type StepRefQuickItem struct {
	ID    string
	Kind  string
	Title string
	Meta  string
}

type StepRefSummary struct {
	Materials  []StepRefMaterial
	StepProse  []StepRefProse
	StepParams []StepRefParam
	QuickItems []StepRefQuickItem
}

// HasAny reports whether the summary contains any material, prose, param, or quick-access rows.
func (s StepRefSummary) HasAny() bool {
	return len(s.Materials) > 0 || len(s.StepProse) > 0 || len(s.StepParams) > 0 || len(s.QuickItems) > 0
}

// ShouldAutoExpand reports whether the Run reference strip should expand by default
// (when step prose has tone == "warning" or any param row requires record_actual).
func (s StepRefSummary) ShouldAutoExpand() bool {
	for _, p := range s.StepProse {
		if strings.EqualFold(strings.TrimSpace(p.Tone), "warning") {
			return true
		}
	}
	for _, pr := range s.StepParams {
		if pr.RecordActual {
			return true
		}
	}
	return false
}

// ExtractStepRefSummary extracts doc-level material@1 blocks plus step-owned prose@1
// and param_table@1 rows directly from frozenSource without bloating Run schema.
func ExtractStepRefSummary(frozenSource, stepID string) StepRefSummary {
	var out StepRefSummary
	if strings.TrimSpace(frozenSource) == "" {
		return out
	}
	doc, err := Parse(frozenSource)
	if err != nil || doc == nil {
		return out
	}
	flat, _ := flattenModules(doc.Modules)
	modulesByID := map[string]Module{}
	seenMat := map[string]bool{}
	for _, m := range flat {
		if m.ID != "" {
			modulesByID[m.ID] = m
		}
		if m.Kind == "material" {
			if m.ID != "" && seenMat[m.ID] {
				continue
			}
			if m.ID != "" {
				seenMat[m.ID] = true
			}
			name := firstNonEmpty(textValue(m.Data, "name"), textValue(m.Data, "title"), m.ID)
			cond := firstNonEmpty(textValue(m.Data, "condition"), textValue(m.Data, "note"), textValue(m.Data, "storage"), textValue(m.Data, "source"))
			role := strings.TrimSpace(textValue(m.Data, "role"))
			if name != "" {
				out.Materials = append(out.Materials, StepRefMaterial{
					ID:        m.ID,
					Name:      name,
					Condition: cond,
					Role:      role,
				})
			}
		}
	}
	stepID = strings.TrimSpace(stepID)
	if stepID == "" {
		return out
	}
	var ownedMods []Module
	seenMod := map[string]bool{}
	appendMod := func(m Module) {
		key := m.ID
		if key != "" {
			if seenMod[key] {
				return
			}
			seenMod[key] = true
		}
		ownedMods = append(ownedMods, m)
	}
	if st := CachedParseStepTree(frozenSource, doc, -1); st != nil {
		for _, sn := range st.Flat {
			if sn != nil && sn.ID == stepID {
				for _, mid := range sn.OwnedModuleIDs {
					if m, ok := modulesByID[mid]; ok {
						appendMod(m)
					}
				}
				break
			}
		}
	}
	for _, m := range doc.Modules {
		if m.Kind == "step" && m.ID == stepID {
			for _, bm := range mapSlice(m.Data["blocks"]) {
				k := textValue(bm, "kind")
				id := textValue(bm, "id")
				if k != "" {
					appendMod(Module{Kind: k, ID: id, Data: bm, Start: m.Start})
				}
			}
		}
	}
	for _, m := range ownedMods {
		switch m.Kind {
		case "plate":
			pTitle := strings.TrimSpace(textValue(m.Data, "title"))
			if pTitle == "" || IsRawIdentifier(pTitle) {
				if pFmt := int(numOrZero(m.Data["format"])); pFmt > 0 {
					pTitle = fmt.Sprintf("%d 孔板", pFmt)
				} else {
					pTitle = "孔板布局"
				}
			}
			meta := ""
			if pFmt := int(numOrZero(m.Data["format"])); pFmt > 0 {
				meta = fmt.Sprintf("%d 孔", pFmt)
			}
			out.QuickItems = append(out.QuickItems, StepRefQuickItem{
				ID:    m.ID,
				Kind:  "plate",
				Title: pTitle,
				Meta:  meta,
			})
		case "subflow":
			sfTitle := firstNonEmpty(textValue(m.Data, "title"), "子流程清单")
			items := mapSlice(m.Data["items"])
			doneCnt := 0
			for _, it := range items {
				if d, _ := it["done"].(bool); d {
					doneCnt++
				}
			}
			meta := fmt.Sprintf("%d 项", len(items))
			if len(items) > 0 && doneCnt > 0 {
				meta = fmt.Sprintf("%d/%d", doneCnt, len(items))
			}
			out.QuickItems = append(out.QuickItems, StepRefQuickItem{
				ID:    m.ID,
				Kind:  "subflow",
				Title: sfTitle,
				Meta:  meta,
			})
		case "prose":
			title := strings.TrimSpace(textValue(m.Data, "title"))
			tone := strings.ToLower(strings.TrimSpace(firstNonEmpty(textValue(m.Data, "tone"), "note")))
			body := strings.TrimSpace(firstNonEmpty(textValue(m.Data, "body"), textValue(m.Data, "text"), textValue(m.Data, "markdown"), textValue(m.Data, "content")))
			if title != "" || body != "" {
				out.StepProse = append(out.StepProse, StepRefProse{
					ID:    m.ID,
					Title: title,
					Tone:  tone,
					Body:  body,
				})
			}
		case "param_table":
			tableID := m.ID
			tableTitle := firstNonEmpty(textValue(m.Data, "title"), "参数表")
			for idx, rm := range mapSlice(m.Data["rows"]) {
				if rm == nil {
					continue
				}
				key := firstNonEmpty(textValue(rm, "key"), textValue(rm, "id"), fmt.Sprintf("r%d", idx))
				label := firstNonEmpty(textValue(rm, "label"), textValue(rm, "name"), key)
				unit := strings.TrimSpace(textValue(rm, "unit"))
				planned := ""
				if qm, ok := rm["value"].(map[string]any); ok && qm != nil {
					if qv := qm["value"]; qv != nil {
						planned = formatParamScalar(qv)
					}
					if unit == "" {
						unit = strings.TrimSpace(textValue(qm, "unit"))
					}
				} else if rm["value"] != nil {
					planned = formatParamScalar(rm["value"])
				}
				recAct := false
				if b, ok := rm["record_actual"].(bool); ok && b {
					recAct = true
				}
				out.StepParams = append(out.StepParams, StepRefParam{
					TableID:      tableID,
					TableTitle:   tableTitle,
					Key:          key,
					Label:        label,
					PlannedValue: planned,
					Unit:         unit,
					RecordActual: recAct,
				})
			}
		}
	}
	return out
}

func formatParamScalar(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

// RecordRunParamActual persists an inline record_actual parameter value into op.ActualInputs["param:<tableID>:<key>"].
func RecordRunParamActual(run *ScientificRun, opID, tableID, key, value string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可记录参数实测值", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	now = normalizeRunNow(now)
	ak := "param:" + strings.TrimSpace(tableID) + ":" + strings.TrimSpace(key)
	val := strings.TrimSpace(value)
	if val == "" {
		setActualInput(op, ak, nil)
	} else {
		setActualInput(op, ak, val)
	}
	run.UpdatedAt = now
	return nil
}

// RunResumeSummary holds derived multi-day resume context computed strictly from run.Operations.
type RunResumeSummary struct {
	HasLastCompleted bool
	LastTitle        string
	ElapsedText      string
	ActiveDay        *int
	DayPendingCount  int
	TotalPending     int
	SummaryText      string
}

// FormatRelativeElapsed formats a duration as a compact Chinese relative timestamp (e.g. "2h 15m 前", "12m 前", "刚刚").
func FormatRelativeElapsed(d time.Duration) string {
	if d < time.Minute {
		return "刚刚"
	}
	totalMin := int(d.Minutes())
	if totalMin < 60 {
		return fmt.Sprintf("%dm 前", totalMin)
	}
	h := totalMin / 60
	m := totalMin % 60
	if h >= 48 {
		days := h / 24
		remH := h % 24
		if remH > 0 {
			return fmt.Sprintf("%dd %dh 前", days, remH)
		}
		return fmt.Sprintf("%dd 前", days)
	}
	if m > 0 {
		return fmt.Sprintf("%dh %dm 前", h, m)
	}
	return fmt.Sprintf("%dh 前", h)
}

// BuildRunResumeSummary derives a calm bench resume line from existing Run operations without new persisted fields.
func BuildRunResumeSummary(run *ScientificRun, now time.Time) RunResumeSummary {
	var out RunResumeSummary
	if run == nil {
		return out
	}
	now = normalizeRunNow(now)
	var latestOp *RunOperationRecord
	distinctDays := map[int]bool{}
	var activeOp *RunOperationRecord
	for i := range run.Operations {
		op := &run.Operations[i]
		if op.DayOffset != nil {
			distinctDays[*op.DayOffset] = true
		}
		if op.OperationID == run.ActiveOperationID {
			activeOp = op
		}
		if op.Status != RunOpCompleted && op.Status != RunOpSkipped {
			out.TotalPending++
		}
		if op.Status == RunOpCompleted && op.CompletedAt != nil {
			if latestOp == nil || latestOp.CompletedAt == nil || op.CompletedAt.After(*latestOp.CompletedAt) {
				latestOp = op
			}
		}
	}
	isMultiDay := len(distinctDays) >= 2
	if activeOp != nil && activeOp.DayOffset != nil {
		d := *activeOp.DayOffset
		out.ActiveDay = &d
		for i := range run.Operations {
			op := &run.Operations[i]
			if op.DayOffset != nil && *op.DayOffset == d && op.Status != RunOpCompleted && op.Status != RunOpSkipped {
				out.DayPendingCount++
			}
		}
	}
	if latestOp != nil && latestOp.CompletedAt != nil {
		out.HasLastCompleted = true
		out.LastTitle = firstNonEmpty(latestOp.Title, latestOp.OperationID)
		out.ElapsedText = FormatRelativeElapsed(now.Sub(*latestOp.CompletedAt))
		if isMultiDay && out.ActiveDay != nil {
			out.SummaryText = fmt.Sprintf("上次完成：%s（%s） · 今日 D%d 待办 %d 项", out.LastTitle, out.ElapsedText, *out.ActiveDay, out.DayPendingCount)
		} else {
			out.SummaryText = fmt.Sprintf("上次完成：%s（%s） · 待办 %d 项", out.LastTitle, out.ElapsedText, out.TotalPending)
		}
	} else {
		runPrefix := "首次执行"
		if run.RunNumber > 1 {
			runPrefix = fmt.Sprintf("第 %d 次执行", run.RunNumber)
		}
		if isMultiDay && out.ActiveDay != nil {
			out.SummaryText = fmt.Sprintf("%s · D%d 待办 %d 项", runPrefix, *out.ActiveDay, out.DayPendingCount)
		} else {
			out.SummaryText = fmt.Sprintf("%s · 待办 %d 项", runPrefix, out.TotalPending)
		}
	}
	return out
}

// RunReviewKPIs aggregates executive Plan-vs-Actual metrics for a completed or active Run.
type RunReviewKPIs struct {
	DeviationCount    int
	MaxOvertimeSec    int
	ExcludedUnitCount int
	AmendmentCount    int
	CompletedCount    int
	TotalCount        int
}

// ComputeRunReviewKPIs derives compact KPI counters from RunReviewSummary and ScientificRun.
func ComputeRunReviewKPIs(rev RunReviewSummary, run *ScientificRun) RunReviewKPIs {
	kpis := RunReviewKPIs{
		DeviationCount: len(rev.Deviations),
		CompletedCount: rev.CompletedCount,
		TotalCount:     len(rev.Operations),
	}
	opToContainer := map[string]string{}
	if run != nil {
		for _, op := range run.Operations {
			if op.OperationID != "" && op.ContainerID != "" {
				opToContainer[op.OperationID] = op.ContainerID
			}
			if op.Timer != nil && op.Timer.OvertimeSec > kpis.MaxOvertimeSec {
				kpis.MaxOvertimeSec = op.Timer.OvertimeSec
			}
		}
	}
	for _, op := range rev.Operations {
		kpis.AmendmentCount += op.AmendmentCount
	}
	excludedUnits := map[string]bool{}
	addUnit := func(scope, well string) {
		nw := strings.ToUpper(strings.TrimSpace(well))
		if nw == "" {
			return
		}
		excludedUnits[scope+":"+nw] = true
	}
	for pid, ws := range rev.AnalysisExcludedWellsByPlate {
		for _, w := range ws {
			addUnit(pid, w)
		}
	}
	for pid, ws := range rev.ExcludedWellsByPlate {
		for _, w := range ws {
			addUnit(pid, w)
		}
	}
	for oid, ws := range rev.OpExcludedWellsByOp {
		scope := opToContainer[oid]
		if scope == "" {
			scope = oid
		}
		for _, w := range ws {
			addUnit(scope, w)
		}
	}
	kpis.ExcludedUnitCount = len(excludedUnits)
	return kpis
}

// FormatRunConclusionMarkdown formats Conclusion and NextIterationNote for Run Markdown export.
func FormatRunConclusionMarkdown(run *ScientificRun) string {
	if run == nil {
		return ""
	}
	conc := strings.TrimSpace(run.Conclusion)
	next := strings.TrimSpace(run.NextIterationNote)
	if conc == "" && next == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n### 复盘结论与下次改进\n")
	if conc != "" {
		fmt.Fprintf(&b, "- 复盘结论：%s\n", conc)
	}
	if next != "" {
		fmt.Fprintf(&b, "- 下次改进要点：%s\n", next)
	}
	return b.String()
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
		if coreasterdoc.IsThermocyclerTimer(m.Data) {
			return buildWave4ThermocyclerOp(m)
		}
		if coreasterdoc.IsScheduleCalendarTimer(m.Data) {
			return buildWave5ScheduleOp(m)
		}
		if coreasterdoc.IsProportionalTimelineTimer(m.Data) {
			return buildWave3TimerOp(m, now)
		}
		return buildRunTimerOp(m)
	}
	if m.Kind == "subflow" && coreasterdoc.IsWorkflowDAGSubflow(m.Data) {
		return buildWave5WorkflowDAGOp(m)
	}
	if m.Kind == "checklist" && coreasterdoc.IsQCGateChecklist(m.Data) {
		return buildWave5QCGateOp(m)
	}
	if m.Kind == "plate" && m.Plate != nil {
		cp := localPlateToCorePlate(m.Plate)
		if coreasterdoc.IsSlideRackPlate(cp) {
			return buildWave3SlideRackOp(m)
		}
		if coreasterdoc.IsGelLanesPlate(cp) {
			return buildWave4GelLanesOp(m)
		}
		if op, ok := buildWave6PlateOp(m); ok {
			return op
		}
	}
	if m.Kind == "data_table" {
		if coreasterdoc.IsFactorialMatrixModule(m.Data) {
			return buildWave5FactorialOp(m)
		}
		if coreasterdoc.IsAliquotTransferModule(m.Data) {
			return buildWave5AliquotOp(m)
		}
		if coreasterdoc.IsGroupCompareModule(m.Data) {
			return buildWave5GroupCompareOp(m)
		}
		if op, ok := buildWave6DataTableOp(m); ok {
			return op
		}
		op := buildRunDataTableOp(m)
		populateAllocationAuditOnOp(m, &op, now)
		populateAllocationRunStateOnOp(m, &op)
		return op
	}
	if m.Kind == "attachment" && coreasterdoc.IsWBMembraneAttachment(m.Data) {
		return buildWave4WBMembraneOp(m, platesByID)
	}
	if m.Kind == "attachment" && coreasterdoc.IsImageCompareAttachment(m.Data) {
		return buildRunImageCompareOp(m, platesByID)
	}
	if m.Kind == "attachment" {
		if op, ok := buildWave6AttachmentOp(m); ok {
			return op
		}
	}
	if m.Kind == "calculator" && coreasterdoc.IsWave4MasterMixCalculator(m.Data) {
		return buildWave4MasterMixOp(doc, m, platesByID)
	}
	if m.Kind == "calculator" {
		if op, ok := buildWave6CalculatorOp(m); ok {
			return op
		}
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

func isScheduleOverviewOp(op RunOperationRecord) bool {
	return op.Wave5 != nil && op.Wave5.SubKind == Wave5ScheduleCalendar
}

// selectInitialActiveOperationID picks the first pending bench operation, skipping
// pure schedule_calendar overview ops whenever a real bench operation exists.
func selectInitialActiveOperationID(ops []RunOperationRecord) string {
	fallback := ""
	for _, op := range ops {
		if op.Status == RunOpCompleted || op.Status == RunOpSkipped {
			continue
		}
		if fallback == "" {
			fallback = op.OperationID
		}
		if !isScheduleOverviewOp(op) {
			return op.OperationID
		}
	}
	return fallback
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
				s := fmt.Sprintf("实测时长 %d 秒", *op.Timer.ActualSec)
				if op.Timer.OvertimeSec > 0 {
					s += fmt.Sprintf("（超时 +%d 分钟）", op.Timer.OvertimeSec/60)
				}
				return s
			}
		case "image_compare":
			if op.ImageCapture != nil {
				return fmt.Sprintf("已采集 %d/%d 图像槽", countCapturedImageSlots(op.ImageCapture.Model), len(op.ImageCapture.Model.Slots))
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
	if op.Wave5 != nil {
		if err := ValidateWave5OpCompletion(op); err != nil {
			return err
		}
	}
	if op.Wave6 != nil {
		if err := ValidateWave6OpCompletion(op); err != nil {
			return err
		}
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
					excludeReason = firstNonEmpty(strings.TrimSpace(st.FlagReason), "removed")
				} else if st.ExcludeFromAnalysis {
					excluded = true
					excludeReason = firstNonEmpty(strings.TrimSpace(st.AnalysisExcludeReason), strings.TrimSpace(st.FlagReason), "exclude_from_analysis")
				}
			}
		}
		makeRow := func(metric string, val *float64, raw, unit string) RunReadoutWellRow {
			status := labio.ClassifyValueStatus(raw, val)
			if ws := strings.ToLower(strings.TrimSpace(rd.ValueStatus)); ws != "" && ws != "ok" {
				status = ws
			}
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

// RecoverRunReadoutSourceBytes decodes the persisted raw source bytes and verifies SHA-256 integrity.
func RecoverRunReadoutSourceBytes(ro *RunReadoutRecord) ([]byte, error) {
	return RecoverRunReadoutSourceBytesWithStore(ro, nil)
}

// RecoverRunReadoutSourceBytesWithStore recovers raw readout bytes from the external blob store
// (when RawSourceAssetPath is present) or inline Base64 fallback, verifying SHA-256 integrity.
func RecoverRunReadoutSourceBytesWithStore(ro *RunReadoutRecord, store ExternalAttachmentStore) ([]byte, error) {
	if ro == nil {
		return nil, fmt.Errorf("未保存原始读数文件字节快照")
	}
	if strings.TrimSpace(ro.RawSourceAssetPath) != "" && store != nil {
		return store.ReadAndVerifyExternalAttachment(ExternalAttachmentRef{
			AssetPath: ro.RawSourceAssetPath,
			SHA256:    ro.SourceSHA256,
			OrigName:  ro.SourceFileName,
			SizeBytes: ro.RawSourceSizeBytes,
		})
	}
	if strings.TrimSpace(ro.RawSourceBase64) == "" {
		if strings.TrimSpace(ro.RawSourceAssetPath) != "" {
			return nil, fmt.Errorf("原始读数存储于外部附件 %s，需要 Vault 附件存储上下文读取", ro.RawSourceAssetPath)
		}
		return nil, fmt.Errorf("未保存原始读数文件字节快照")
	}
	raw, err := base64.StdEncoding.DecodeString(ro.RawSourceBase64)
	if err != nil {
		return nil, fmt.Errorf("原始读数解码失败：%w", err)
	}
	if ro.SourceSHA256 != "" {
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != ro.SourceSHA256 {
			return nil, fmt.Errorf("原始读数 SHA-256 校验失败")
		}
	}
	return raw, nil
}

func resolveReadoutOpAndPlate(run *ScientificRun, frozenDoc *Document, opID, tableID string) (*RunOperationRecord, *Plate, error) {
	if run == nil {
		return nil, nil, fmt.Errorf("Run 实例为空")
	}
	var op *RunOperationRecord
	for i := range run.Operations {
		cur := &run.Operations[i]
		if cur.Readout == nil || cur.Readout.ManualSummaryOnly || len(cur.Readout.Rows) == 0 {
			continue
		}
		if strings.TrimSpace(opID) != "" && cur.OperationID == strings.TrimSpace(opID) {
			op = cur
			break
		}
		if strings.TrimSpace(tableID) != "" && (cur.ModuleID == strings.TrimSpace(tableID) || cur.Readout.TableID == strings.TrimSpace(tableID)) {
			op = cur
			break
		}
		if strings.TrimSpace(opID) == "" && strings.TrimSpace(tableID) == "" {
			op = cur
			break
		}
	}
	if op == nil || op.Readout == nil {
		return nil, nil, fmt.Errorf("未找到绑定分析的已导入读数数据集")
	}
	var pl *Plate
	if frozenDoc != nil {
		flat, _ := flattenModules(frozenDoc.Modules)
		for _, m := range flat {
			if m.Kind == "plate" && m.Plate != nil && (op.Readout.PlateID == "" || m.ID == op.Readout.PlateID) {
				pl = m.Plate
				break
			}
		}
	}
	return op, pl, nil
}

func resolveExplicitMetric(ro *RunReadoutRecord, metric string) (string, string, error) {
	m := strings.TrimSpace(metric)
	cols := ro.MetricColumns
	if len(cols) == 0 {
		seen := map[string]bool{}
		for _, r := range ro.Rows {
			if r.Metric != "" && !seen[r.Metric] {
				seen[r.Metric] = true
				cols = append(cols, r.Metric)
			}
		}
	}
	if m == "" {
		if len(cols) > 1 {
			return "", "", fmt.Errorf("检测到多指标读数 (%s)，请显式指定分析指标 Metric", strings.Join(cols, ", "))
		}
		if len(cols) == 1 {
			m = cols[0]
		} else {
			m = "value"
		}
	} else if len(cols) > 0 {
		found := false
		for _, c := range cols {
			if c == m {
				found = true
				break
			}
		}
		if !found {
			return "", "", fmt.Errorf("读数数据集中不存在指定指标 %q（可用：%s）", m, strings.Join(cols, ", "))
		}
	}
	unit := ""
	if ro.MetricUnits != nil {
		unit = ro.MetricUnits[m]
	}
	if unit == "" {
		for _, r := range ro.Rows {
			if r.Metric == m && r.Unit != "" {
				unit = r.Unit
				break
			}
		}
	}
	return m, unit, nil
}

func buildCoreAnalysisCellsForMetric(frozenDoc *Document, plate *Plate, ro *RunReadoutRecord, metric string) ([]coreanalysis.Cell, map[string]string, error) {
	groupRole := map[string]string{}
	if frozenDoc != nil {
		for _, gi := range frozenDoc.GroupList() {
			groupRole[gi.ID] = strings.TrimSpace(gi.Role)
			if gi.Name != "" {
				groupRole[gi.Name] = strings.TrimSpace(gi.Role)
			}
		}
	}
	plateSet := map[string]bool{}
	for _, r := range ro.Rows {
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
			return nil, nil, fmt.Errorf("跨多块孔板读数未确认样本关联 (sample_linkage)，拒绝未确认的跨板合并")
		}
	}
	var cells []coreanalysis.Cell
	linkage := ""
	if plate != nil {
		linkage = strings.TrimSpace(plate.SampleLinkage)
	}
	for _, r := range ro.Rows {
		if r.Metric != metric {
			continue
		}
		gid := firstNonEmpty(r.GroupID, r.GroupName)
		if gid == "" {
			continue
		}
		var st coreanalysis.CellStatus
		var valPtr *float64
		if r.Excluded {
			st = coreanalysis.Excluded
		} else {
			vs := strings.ToLower(strings.TrimSpace(r.ValueStatus))
			switch vs {
			case "above_uloq", "overflow", "invalid":
				st = coreanalysis.Invalid
			case "below_lod", "no_amplification", "not_detected", "undetected":
				st = coreanalysis.Undetected
			case "missing":
				st = coreanalysis.Missing
			default:
				if r.Value == nil || math.IsNaN(*r.Value) || math.IsInf(*r.Value, 0) {
					st = coreanalysis.Missing
				} else {
					v := *r.Value
					valPtr = &v
					st = coreanalysis.Raw
				}
			}
		}
		cells = append(cells, coreanalysis.Cell{
			PlateID:       firstNonEmpty(r.PlateID, ro.PlateID),
			SampleLinkage: linkage,
			Group:         gid,
			SampleID:      r.SampleID,
			Replicate:     r.Replicate,
			Value:         valPtr,
			Status:        st,
		})
	}
	return cells, groupRole, nil
}

// RunCCK8Analysis executes an explicitly bound CCK-8 viability analysis over a Run's imported readout dataset.
func RunCCK8Analysis(run *ScientificRun, binding RunAnalysisBinding, now time.Time) (*RunAnalysisRecord, error) {
	if run == nil {
		return nil, fmt.Errorf("Run 实例为空")
	}
	frozenDoc, err := Parse(run.FrozenDesignSource)
	if err != nil {
		return nil, fmt.Errorf("冻结设计解析失败：%w", err)
	}
	op, plate, err := resolveReadoutOpAndPlate(run, frozenDoc, binding.OperationID, binding.TableID)
	if err != nil {
		return nil, err
	}
	ro := op.Readout
	metric, unit, err := resolveExplicitMetric(ro, binding.Metric)
	if err != nil {
		return nil, err
	}
	cells, groupRole, err := buildCoreAnalysisCellsForMetric(frozenDoc, plate, ro, metric)
	if err != nil {
		return nil, err
	}
	if len(cells) == 0 {
		return nil, fmt.Errorf("指标 %q 下没有可分析的分组读数", metric)
	}
	controlGroup := strings.TrimSpace(binding.ControlGroup)
	if controlGroup == "" {
		return nil, fmt.Errorf("CCK-8 分析必须显式指定对照组 (controlGroup)")
	}
	if strings.EqualFold(groupRole[controlGroup], "blank") || strings.EqualFold(controlGroup, "blank") {
		return nil, fmt.Errorf("Blank 对照组 %q 不能作为 CCK-8 处理对照组", controlGroup)
	}
	blankMode := strings.TrimSpace(binding.BlankMode)
	if blankMode == "" {
		blankMode = "none"
	}
	blankGroup := strings.TrimSpace(binding.BlankGroup)
	if blankMode == "group" && blankGroup == "" {
		// Resolve explicitly tagged blank group from frozen design only when user chose BlankMode="group"
		for _, c := range cells {
			if strings.EqualFold(groupRole[c.Group], "blank") || strings.EqualFold(c.Group, "blank") {
				blankGroup = c.Group
				break
			}
		}
		if blankGroup == "" {
			return nil, fmt.Errorf("BlankMode=group 需要孔板中存在 Blank 组或显式指定 blankGroup")
		}
	}
	linkage := ""
	if plate != nil {
		linkage = strings.TrimSpace(plate.SampleLinkage)
	}
	res, err := coreanalysis.AnalyzeCCK8WithOptions(
		cells,
		controlGroup,
		coreanalysis.Provenance{BatchID: firstNonEmpty(ro.SourceSHA256, run.RunID), EventID: fmt.Sprintf("cck8:%s:rev%d", op.OperationID, ro.DatasetRevision)},
		coreanalysis.CCK8Options{
			SampleLinkage:     linkage,
			BlankMode:         blankMode,
			BlankGroup:        blankGroup,
			BlankValue:        binding.BlankValue,
			NormalizationMode: binding.NormalizationMode,
		},
	)
	if err != nil {
		return nil, err
	}
	sum := &RunCCK8Summary{
		Metric:            metric,
		Unit:              unit,
		ControlGroup:      res.ControlGroup,
		PlateIDs:          append([]string(nil), res.PlateIDs...),
		AggregationLevel:  res.AggregationLevel,
		BlankMode:         res.BlankMode,
		BlankGroup:        res.BlankGroup,
		BlankMean:         res.BlankMean,
		NormalizationMode: res.NormalizationMode,
		DatasetSHA256:     ro.SourceSHA256,
		DatasetRevision:   ro.DatasetRevision,
	}
	for _, g := range res.Groups {
		var units []RunExperimentalUnitStat
		for _, u := range g.Units {
			units = append(units, RunExperimentalUnitStat{
				SampleID: u.SampleID, PlateID: u.PlateID, ReplicateCount: u.ReplicateCount,
				Mean: u.Mean, SD: u.SD, CV: u.CV, SDEstimable: u.SDEstimable, CVEstimable: u.CVEstimable,
				Values: append([]float64(nil), u.Values...),
			})
		}
		sum.Groups = append(sum.Groups, RunCCK8Group{
			Group: g.Group, N: g.N, UnitN: g.UnitN, WellN: g.WellN,
			Missing: g.Missing, Invalid: g.Invalid, Undetected: g.Undetected, Excluded: g.Excluded,
			Mean: g.Mean, SD: g.SD, SDEstimable: g.SDEstimable,
			WellMean: g.WellMean, WellSD: g.WellSD, WellSDEstimable: g.WellSDEstimable,
			CorrectedMean: g.CorrectedMean, RelativeActivity: g.RelativeActivity, Units: units,
		})
	}
	now = normalizeRunNow(now)
	binding.Method = "cck8_viability"
	binding.OperationID = op.OperationID
	binding.TableID = ro.TableID
	binding.PlateID = ro.PlateID
	binding.Metric = metric
	binding.Unit = unit
	binding.ControlGroup = res.ControlGroup
	binding.BlankMode = res.BlankMode
	binding.BlankGroup = res.BlankGroup
	binding.NormalizationMode = res.NormalizationMode
	aid := firstNonEmpty(strings.TrimSpace(binding.AnalysisID), fmt.Sprintf("cck8-%s-%s", op.OperationID, metric))
	binding.AnalysisID = aid
	rec := RunAnalysisRecord{
		AnalysisID:      aid,
		Binding:         binding,
		DatasetSHA256:   ro.SourceSHA256,
		DatasetRevision: ro.DatasetRevision,
		CCK8:            sum,
		ComputedAt:      now,
	}
	upsertRunAnalysis(run, rec)
	ro.AnalysisSummary = sum
	run.UpdatedAt = now
	return &rec, nil
}

// RunStandardCurveAnalysis executes an explicitly bound BCA/ELISA standard-curve fit and unknown back-calculation
// directly over a Run's imported readout dataset and frozen plate concentration/dilution metadata.
func RunStandardCurveAnalysis(run *ScientificRun, binding RunAnalysisBinding, now time.Time) (*RunAnalysisRecord, error) {
	if run == nil {
		return nil, fmt.Errorf("Run 实例为空")
	}
	frozenDoc, err := Parse(run.FrozenDesignSource)
	if err != nil {
		return nil, fmt.Errorf("冻结设计解析失败：%w", err)
	}
	op, plate, err := resolveReadoutOpAndPlate(run, frozenDoc, binding.OperationID, binding.TableID)
	if err != nil {
		return nil, err
	}
	ro := op.Readout
	metric, unit, err := resolveExplicitMetric(ro, binding.Metric)
	if err != nil {
		return nil, err
	}
	modelName := strings.TrimSpace(binding.CurveModel)
	if modelName == "" {
		modelName = "ols"
	}
	var model coreanalysis.StandardCurveModel
	switch strings.ToLower(modelName) {
	case "ols":
		model = coreanalysis.StandardCurveOLS
	case "wls_1_x", "wls_1x":
		model = coreanalysis.StandardCurveWLS1X
	case "wls_1_x2", "wls_1x2":
		model = coreanalysis.StandardCurveWLS1X2
	case "4pl":
		model = coreanalysis.StandardCurve4PL
	default:
		return nil, fmt.Errorf("不支持的标准曲线拟合模型 %q", modelName)
	}

	groupRole := map[string]string{}
	for _, gi := range frozenDoc.GroupList() {
		groupRole[gi.ID] = strings.TrimSpace(gi.Role)
		if gi.Name != "" {
			groupRole[gi.Name] = strings.TrimSpace(gi.Role)
		}
	}

	concUnit := firstNonEmpty(strings.TrimSpace(binding.ConcUnit), "µg/mL")

	parseConcToTargetUnit := func(raw string) (float64, bool, error) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return 0, false, nil
		}
		if v, err := strconv.ParseFloat(trimmed, 64); err == nil {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return 0, false, fmt.Errorf("标准品浓度 %q 不是有效有限数值", raw)
			}
			return v, true, nil
		}
		q, err := corescimath.ParseQuantity(trimmed)
		if err != nil {
			return 0, false, fmt.Errorf("标准品浓度 %q 解析失败：%w", raw, err)
		}
		if math.IsNaN(q.Base) || math.IsInf(q.Base, 0) {
			return 0, false, fmt.Errorf("标准品浓度 %q 不是有效有限数值", raw)
		}
		qTarget, tErr := corescimath.NewQuantity(1, concUnit)
		if tErr != nil || qTarget.Base == 0 {
			if strings.EqualFold(q.DisplayUnit, corescimath.NormalizeUnit(concUnit)) {
				return q.Base, true, nil
			}
			return 0, false, fmt.Errorf("无法将浓度 %q 换算到目标单位 %q", raw, concUnit)
		}
		if !q.Dim.Equal(qTarget.Dim) {
			return 0, false, fmt.Errorf("标准品浓度 %q 与目标单位 %q 物理量纲不匹配", raw, concUnit)
		}
		return q.Base / qTarget.Base, true, nil
	}

	parseDilutionValue := func(raw string) (float64, bool, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			return 0, false, nil
		}
		s = strings.TrimSpace(strings.TrimRight(s, "×xX"))
		if s == "" {
			return 0, false, fmt.Errorf("稀释倍数 %q 无效", raw)
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return 0, false, fmt.Errorf("稀释倍数 %q 必须为正数", raw)
		}
		return v, true, nil
	}

	resolveStandardConc := func(well string) (float64, bool, error) {
		if binding.StandardConcByWell != nil {
			if c, ok := binding.StandardConcByWell[well]; ok {
				if math.IsNaN(c) || math.IsInf(c, 0) || c < 0 {
					return 0, false, fmt.Errorf("标准品孔位 %s 浓度 %v 无效", well, c)
				}
				return c, true, nil
			}
		}
		if plate != nil {
			if layer, ok := plate.Layers["concentration"]; ok {
				if raw, ok2 := layer[well]; ok2 {
					v, ok3, perr := parseConcToTargetUnit(raw)
					if perr != nil {
						return 0, false, fmt.Errorf("标准品孔位 %s：%w", well, perr)
					}
					if ok3 {
						return v, true, nil
					}
				}
			}
			for key, vals := range plate.Factors {
				if strings.Contains(strings.ToLower(key), "conc") {
					if raw, ok2 := vals[well]; ok2 {
						v, ok3, perr := parseConcToTargetUnit(raw)
						if perr != nil {
							return 0, false, fmt.Errorf("标准品孔位 %s：%w", well, perr)
						}
						if ok3 {
							return v, true, nil
						}
					}
				}
			}
		}
		return 0, false, nil
	}

	resolveDilution := func(sampleID, well string) (float64, error) {
		if binding.UnknownDilutionBySample != nil {
			if d, ok := binding.UnknownDilutionBySample[sampleID]; ok && d > 0 {
				return d, nil
			}
		}
		if plate != nil {
			if layer, ok := plate.Layers["dilution_factor"]; ok {
				if raw, ok2 := layer[well]; ok2 {
					v, ok3, perr := parseDilutionValue(raw)
					if perr != nil {
						return 0, fmt.Errorf("孔位 %s：%w", well, perr)
					}
					if ok3 {
						return v, nil
					}
				}
			}
		}
		return 1.0, nil
	}

	var stdPts []coreanalysis.StandardPoint
	excludedStdN := 0
	type unitBucket struct {
		sampleID string
		wells    []string
		signals  []float64
		dilution float64
		flags    []string
	}
	sampleDilBuckets := map[string]map[string]*unitBucket{}
	var sampleOrder []string
	seenSamples := map[string]bool{}

	for _, r := range ro.Rows {
		if r.Metric != metric {
			continue
		}
		well := strings.ToUpper(strings.TrimSpace(r.Well))
		role := strings.ToLower(strings.TrimSpace(firstNonEmpty(r.Role, groupRole[r.GroupID], groupRole[r.GroupName])))
		if role == "blank" {
			continue
		}
		_, explicitStdBinding := binding.StandardConcByWell[well]
		isStd := role == "standard" || explicitStdBinding
		vs := strings.ToLower(strings.TrimSpace(r.ValueStatus))
		badState := r.Excluded || vs == "overflow" || vs == "above_uloq" || vs == "invalid" || vs == "missing" || vs == "below_lod" || vs == "no_amplification" || vs == "not_detected" || r.Value == nil
		if isStd {
			conc, hasConc, cErr := resolveStandardConc(well)
			if cErr != nil {
				return nil, cErr
			}
			if !hasConc {
				return nil, fmt.Errorf("标准品孔位 %s 缺少有效的已知浓度声明（StandardConcByWell 或 concentration 图层）", well)
			}
			sigVal := 0.0
			if r.Value != nil {
				sigVal = *r.Value
			}
			if badState {
				excludedStdN++
			}
			stdPts = append(stdPts, coreanalysis.StandardPoint{
				Concentration: conc,
				Signal:        sigVal,
				Excluded:      badState,
			})
			continue
		}
		sid := firstNonEmpty(strings.TrimSpace(r.SampleID), well)
		df, dErr := resolveDilution(sid, well)
		if dErr != nil {
			return nil, dErr
		}
		if !seenSamples[sid] {
			seenSamples[sid] = true
			sampleOrder = append(sampleOrder, sid)
			sampleDilBuckets[sid] = map[string]*unitBucket{}
		}
		dkey := fmt.Sprintf("%.8g", df)
		ub := sampleDilBuckets[sid][dkey]
		if ub == nil {
			ub = &unitBucket{sampleID: sid, dilution: df}
			sampleDilBuckets[sid][dkey] = ub
		}
		ub.wells = append(ub.wells, well)
		if !badState && r.Value != nil {
			ub.signals = append(ub.signals, *r.Value)
		} else if !r.Excluded && vs != "" && vs != "ok" && vs != "zero" {
			ub.flags = append(ub.flags, vs)
		}
	}

	if len(stdPts) == 0 {
		return nil, fmt.Errorf("未找到标准曲线校准点（请指定 StandardConcByWell 或在孔板中设置 standard 角色与 concentration 层）")
	}
	fit := coreanalysis.FitStandardCurve(stdPts, model)

	var outUnks []RunStdCurveUnknownResult
	for _, sid := range sampleOrder {
		bmap := sampleDilBuckets[sid]
		buckets := make([]*unitBucket, 0, len(bmap))
		for _, ub := range bmap {
			buckets = append(buckets, ub)
		}
		sort.Slice(buckets, func(i, j int) bool { return buckets[i].dilution < buckets[j].dilution })

		var unksIn []coreanalysis.UnknownSampleInput
		var unksMeta []*unitBucket
		dilResultsByDf := make([]RunStdCurveDilutionResult, len(buckets))
		validIdx := make([]int, 0, len(buckets))

		for idx, ub := range buckets {
			if len(ub.signals) == 0 {
				flag := "missing"
				if len(ub.flags) > 0 {
					flag = ub.flags[0]
				}
				dilResultsByDf[idx] = RunStdCurveDilutionResult{
					DilutionFactor: ub.dilution,
					Well:           strings.Join(ub.wells, ","),
					WellCount:      len(ub.wells),
					RangeFlag:      flag,
				}
				continue
			}
			sumSig := 0.0
			for _, v := range ub.signals {
				sumSig += v
			}
			meanSig := sumSig / float64(len(ub.signals))
			unksIn = append(unksIn, coreanalysis.UnknownSampleInput{
				SampleID:       sid,
				Signal:         meanSig,
				DilutionFactor: ub.dilution,
			})
			unksMeta = append(unksMeta, ub)
			validIdx = append(validIdx, idx)
		}
		if len(unksIn) > 0 {
			back := coreanalysis.BackCalculateUnknowns(fit, unksIn)
			for i, b := range back {
				ub := unksMeta[i]
				dilResultsByDf[validIdx[i]] = RunStdCurveDilutionResult{
					DilutionFactor: b.DilutionFactor,
					Well:           strings.Join(ub.wells, ","),
					WellCount:      len(ub.wells),
					Signal:         b.Signal,
					DilutedConc:    b.UndilutedConc,
					UndilutedConc:  b.StockConc,
					RangeFlag:      b.RangeFlag,
				}
			}
		}

		if len(dilResultsByDf) == 1 {
			d0 := dilResultsByDf[0]
			inRangeN := 0
			if d0.RangeFlag == "ok" && d0.UndilutedConc != nil {
				inRangeN = 1
			}
			outUnks = append(outUnks, RunStdCurveUnknownResult{
				SampleID:         sid,
				Well:             d0.Well,
				WellCount:        d0.WellCount,
				Signal:           d0.Signal,
				DilutionFactor:   d0.DilutionFactor,
				DilutedConc:      d0.DilutedConc,
				UndilutedConc:    d0.UndilutedConc,
				InRangeDilutionN: inRangeN,
				RangeFlag:        d0.RangeFlag,
				Dilutions:        dilResultsByDf,
			})
			continue
		}

		// Multi-dilution rollup: back-calculate each (sample, dilution) separately first,
		// then roll up ONLY dilutions within the accepted calibration range.
		var allWells []string
		totalWells := 0
		var okDilutions []RunStdCurveDilutionResult
		var okStocks []float64
		for _, d := range dilResultsByDf {
			if d.Well != "" {
				allWells = append(allWells, d.Well)
			}
			totalWells += d.WellCount
			if d.RangeFlag == "ok" && d.UndilutedConc != nil {
				okDilutions = append(okDilutions, d)
				okStocks = append(okStocks, *d.UndilutedConc)
			}
		}
		if len(okStocks) > 0 {
			sumStock := 0.0
			for _, v := range okStocks {
				sumStock += v
			}
			meanStock := sumStock / float64(len(okStocks))
			var sdPtr *float64
			if len(okStocks) >= 2 {
				sq := 0.0
				for _, v := range okStocks {
					diff := v - meanStock
					sq += diff * diff
				}
				sd := math.Sqrt(sq / float64(len(okStocks)-1))
				sdPtr = &sd
			}
			resUnk := RunStdCurveUnknownResult{
				SampleID:         sid,
				Well:             strings.Join(allWells, ","),
				WellCount:        totalWells,
				UndilutedConc:    &meanStock,
				UndilutedSD:      sdPtr,
				InRangeDilutionN: len(okStocks),
				RangeFlag:        "ok",
				Dilutions:        dilResultsByDf,
			}
			if len(okDilutions) == 1 {
				resUnk.DilutionFactor = okDilutions[0].DilutionFactor
				resUnk.Signal = okDilutions[0].Signal
				resUnk.DilutedConc = okDilutions[0].DilutedConc
			}
			outUnks = append(outUnks, resUnk)
		} else {
			failFlag := dilResultsByDf[0].RangeFlag
			for _, d := range dilResultsByDf[1:] {
				if d.RangeFlag != failFlag {
					failFlag = "all_out_of_range"
					break
				}
			}
			outUnks = append(outUnks, RunStdCurveUnknownResult{
				SampleID:         sid,
				Well:             strings.Join(allWells, ","),
				WellCount:        totalWells,
				InRangeDilutionN: 0,
				RangeFlag:        failFlag,
				Dilutions:        dilResultsByDf,
			})
		}
	}
	sort.Slice(outUnks, func(i, j int) bool { return outUnks[i].SampleID < outUnks[j].SampleID })

	scRes := &RunStdCurveResult{
		Model:              string(model),
		Converged:          fit.Converged,
		ErrorMsg:           fit.ErrorMsg,
		R2:                 fit.R2,
		RMSE:               fit.RMSE,
		Slope:              fit.Slope,
		Intercept:          fit.Intercept,
		CalibrationMin:     fit.CalibrationMin,
		CalibrationMax:     fit.CalibrationMax,
		HasAcceptedRange:   fit.HasAcceptedRange,
		AcceptedMin:        fit.AcceptedMin,
		AcceptedMax:        fit.AcceptedMax,
		AcceptedPointCount: fit.AcceptedPointCount,
		LLOQ:               fit.LLOQ,
		ULOQ:               fit.ULOQ,
		ConcUnit:           concUnit,
		StandardPointN:     len(stdPts) - excludedStdN,
		ExcludedStdN:       excludedStdN,
		Unknowns:           outUnks,
	}
	now = normalizeRunNow(now)
	binding.Method = "standard_curve_bca"
	binding.OperationID = op.OperationID
	binding.TableID = ro.TableID
	binding.PlateID = ro.PlateID
	binding.Metric = metric
	binding.Unit = unit
	binding.CurveModel = string(model)
	binding.ConcUnit = concUnit
	aid := firstNonEmpty(strings.TrimSpace(binding.AnalysisID), fmt.Sprintf("stdcurve-%s-%s", op.OperationID, metric))
	binding.AnalysisID = aid
	rec := RunAnalysisRecord{
		AnalysisID:      aid,
		Binding:         binding,
		DatasetSHA256:   ro.SourceSHA256,
		DatasetRevision: ro.DatasetRevision,
		StandardCurve:   scRes,
		ComputedAt:      now,
	}
	upsertRunAnalysis(run, rec)
	run.UpdatedAt = now
	return &rec, nil
}

func upsertRunAnalysis(run *ScientificRun, rec RunAnalysisRecord) {
	if run == nil {
		return
	}
	for i := range run.Analyses {
		if run.Analyses[i].AnalysisID == rec.AnalysisID {
			run.Analyses[i] = rec
			return
		}
	}
	run.Analyses = append(run.Analyses, rec)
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

func applyRunPlateReadout(run *ScientificRun, op *RunOperationRecord, plateID, sourceName string, rawBytes []byte, opts labio.PlateImportOptions, store ExternalAttachmentStore, now time.Time, note string) error {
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
	var extRef ExternalAttachmentRef
	if len(rawBytes) > ExternalAttachmentThresholdBytes {
		if store == nil {
			return fmt.Errorf("读数文件大小 %d 字节超过 2 MiB，必须配置 ExternalAttachmentStore 落盘，禁止静默丢弃或内联写入", len(rawBytes))
		}
		ref, sErr := store.StoreExternalAttachment(rawBytes, sourceName, "text/csv")
		if sErr != nil {
			return fmt.Errorf("归档大文件原始读数失败: %w", sErr)
		}
		extRef = ref
	}
	if op.Readout == nil {
		op.Readout = &RunReadoutRecord{TableID: op.ModuleID, TableTitle: op.Title}
	}
	op.Readout.SourceFileName = sourceName
	op.Readout.SourceFormat = readoutFormatOf(res, sourceName, opts)
	op.Readout.SourceSHA256 = sha
	op.Readout.RawSourceSizeBytes = int64(len(rawBytes))
	if len(rawBytes) > ExternalAttachmentThresholdBytes {
		op.Readout.RawSourceAssetPath = extRef.AssetPath
		op.Readout.RawSourceBase64 = ""
	} else {
		op.Readout.RawSourceBase64 = base64.StdEncoding.EncodeToString(rawBytes)
		op.Readout.RawSourceAssetPath = ""
	}
	op.Readout.DatasetRevision++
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
	op.Readout.AnalysisSummary = nil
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
	syncRunReadoutExclusionsAndSummary(run)
	run.UpdatedAt = now
	return nil
}

// ImportRunPlateReadout imports a real plate-reader file into a running Run operation.
func ImportRunPlateReadout(run *ScientificRun, opID, plateID, sourceName string, rawBytes []byte, opts labio.PlateImportOptions, now time.Time) error {
	return ImportRunPlateReadoutWithStore(run, opID, plateID, sourceName, rawBytes, opts, nil, now)
}

// ImportRunPlateReadoutWithStore imports a plate-reader file, storing > 2 MiB payloads externally via store.
func ImportRunPlateReadoutWithStore(run *ScientificRun, opID, plateID, sourceName string, rawBytes []byte, opts labio.PlateImportOptions, store ExternalAttachmentStore, now time.Time) error {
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
	return applyRunPlateReadout(run, op, plateID, sourceName, rawBytes, opts, store, now, op.ActualNote)
}

// AmendRunReadout audited-corrects a readout operation with a newly imported file.
func AmendRunReadout(run *ScientificRun, opID, plateID, sourceName string, rawBytes []byte, opts labio.PlateImportOptions, note, reason string, now time.Time) error {
	return AmendRunReadoutWithStore(run, opID, plateID, sourceName, rawBytes, opts, nil, note, reason, now)
}

// AmendRunReadoutWithStore audited-corrects a readout operation using an optional external attachment store.
func AmendRunReadoutWithStore(run *ScientificRun, opID, plateID, sourceName string, rawBytes []byte, opts labio.PlateImportOptions, store ExternalAttachmentStore, note, reason string, now time.Time) error {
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
	if err := applyRunPlateReadout(run, op, plateID, sourceName, rawBytes, opts, store, now, note); err != nil {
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

// SetRunWellAnalysisExclusion toggles/sets decoupled statistical analysis exclusion with an audited reason.
// Excluding requires a non-empty reason; restoring clears ExcludeFromAnalysis and AnalysisExcludeReason cleanly
// without touching ExcludeFromOps, Removed, or sibling Runs.
func SetRunWellAnalysisExclusion(run *ScientificRun, containerID, wellID string, excluded bool, reason string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，恢复运行后才可更新分析排除状态", run.Status)
	}
	containerID = strings.TrimSpace(containerID)
	wellID = strings.ToUpper(strings.TrimSpace(wellID))
	if containerID == "" || !isCanonicalWellCoord(wellID) {
		return fmt.Errorf("请提供有效的容器与孔位坐标（例如 D7）")
	}
	if err := validateRunWell(run, containerID, wellID); err != nil {
		return err
	}
	trimmedReason := strings.TrimSpace(reason)
	if excluded && trimmedReason == "" {
		return fmt.Errorf("排除孔位 %s 进行统计分析时必须填写原因（例如 气泡 / 污染）", wellID)
	}
	now = normalizeRunNow(now)
	var st RunWellStatusRecord
	if run.WellStatuses != nil && run.WellStatuses[containerID] != nil {
		st = run.WellStatuses[containerID][wellID]
	}
	st.ExcludeFromAnalysis = excluded
	if excluded {
		st.AnalysisExcludeReason = trimmedReason
	} else {
		st.AnalysisExcludeReason = ""
	}
	if err := SetRunWellStatus(run, containerID, wellID, st, now); err != nil {
		return err
	}
	kind := "analysis_well_restored"
	msg := fmt.Sprintf("恢复孔位 %s 纳入统计分析", wellID)
	if excluded {
		kind = "analysis_well_excluded"
		msg = fmt.Sprintf("排除孔位 %s 统计分析（%s）", wellID, trimmedReason)
	}
	recordRunDeviation(run, run.ActiveOperationID, kind, msg, now)
	run.UpdatedAt = now
	return nil
}

func syncRunReadoutExclusionsAndSummary(run *ScientificRun) {
	if run == nil {
		return
	}
	for i := range run.Operations {
		op := &run.Operations[i]
		ro := op.Readout
		if ro == nil || ro.ManualSummaryOnly || len(ro.Rows) == 0 {
			continue
		}
		changed := false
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
			nextExcl := false
			nextReason := ""
			if hasWS && ws.Removed {
				nextExcl = true
				nextReason = firstNonEmpty(strings.TrimSpace(ws.FlagReason), "removed")
			} else if hasWS && ws.ExcludeFromAnalysis {
				nextExcl = true
				nextReason = firstNonEmpty(strings.TrimSpace(ws.AnalysisExcludeReason), strings.TrimSpace(ws.FlagReason), "exclude_from_analysis")
			}
			if r.Excluded != nextExcl || r.ExcludeReason != nextReason {
				r.Excluded = nextExcl
				r.ExcludeReason = nextReason
				changed = true
			}
		}
		if changed {
			ro.DatasetRevision++
		}
		if ro.AnalysisSummary != nil {
			ro.AnalysisSummary.DatasetRevision = ro.DatasetRevision
		}
	}
	// Recompute explicitly bound analyses for this Run (decoupled from generic plate import)
	for i := 0; i < len(run.Analyses); i++ {
		rec := run.Analyses[i]
		switch rec.Binding.Method {
		case "cck8_viability":
			updated, uErr := RunCCK8Analysis(run, rec.Binding, time.Now())
			if uErr != nil {
				run.Analyses[i].Stale = true
				run.Analyses[i].StaleReason = uErr.Error()
				if op, _, oErr := resolveReadoutOpAndPlate(run, nil, rec.Binding.OperationID, rec.Binding.TableID); oErr == nil && op.Readout != nil {
					op.Readout.AnalysisSummary = nil
				}
			} else if updated != nil {
				run.Analyses[i].Stale = false
				run.Analyses[i].StaleReason = ""
			}
		case "standard_curve_bca":
			updated, uErr := RunStandardCurveAnalysis(run, rec.Binding, time.Now())
			if uErr != nil {
				run.Analyses[i].Stale = true
				run.Analyses[i].StaleReason = uErr.Error()
			} else if updated != nil {
				run.Analyses[i].Stale = false
				run.Analyses[i].StaleReason = ""
			}
		}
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

// EffectiveRunOperationStatus reconciles checklist completion for pure step operations:
// when a step has checklist items and all of them are checked, it displays and counts as completed.
func EffectiveRunOperationStatus(op RunOperationRecord) RunOperationStatus {
	if op.Status == RunOpCompleted || op.Status == RunOpSkipped || op.Status == RunOpBlocked {
		return op.Status
	}
	if op.Kind == "step" && len(op.CheckItems) > 0 {
		for _, ci := range op.CheckItems {
			if !ci.Checked {
				return op.Status
			}
		}
		return RunOpCompleted
	}
	return op.Status
}

// EnsureStepDurationTimer returns op.Timer if already populated, or lazily initializes it
// from the frozen design source's `<step duration="..." mode="...">` attributes.
func EnsureStepDurationTimer(frozenSource string, op *RunOperationRecord) *RunTimerRecord {
	if op == nil {
		return nil
	}
	if op.Timer != nil && op.Timer.PlannedSec > 0 {
		return op.Timer
	}
	if strings.TrimSpace(frozenSource) == "" {
		return op.Timer
	}
	doc, err := Parse(frozenSource)
	if err != nil || doc == nil {
		return op.Timer
	}
	st := CachedParseStepTree(frozenSource, doc, -1)
	if st == nil {
		return op.Timer
	}
	sid := strings.TrimSpace(op.StepID)
	snum := strings.TrimRight(strings.TrimSpace(op.StepNumber), ".、:： \t")
	var target *StepNode
	for _, sn := range st.Flat {
		if sn == nil {
			continue
		}
		if sid != "" && sn.ID == sid {
			target = sn
			break
		}
		if target == nil && snum != "" && strings.TrimRight(strings.TrimSpace(sn.Number), ".、:： \t") == snum {
			target = sn
		}
	}
	if target != nil {
		if durSec := stepNodeDurationSec(target); durSec > 0 {
			ak := strings.TrimSpace(string(target.Mode))
			if ak == "" {
				ak = strings.TrimSpace(string(target.ActionKind))
			}
			if ak == "" {
				ak = "hands_on"
			}
			op.Timer = &RunTimerRecord{
				PlannedSec: durSec,
				ActionKind: ak,
				Status:     "idle",
			}
		}
	}
	return op.Timer
}

func stepNodeDurationSec(sn *StepNode) int {
	if sn == nil {
		return 0
	}
	if strings.TrimSpace(sn.Duration) != "" {
		if d, ok := coreasterdoc.ParseDurationString(sn.Duration); ok && d > 0 {
			return int(math.Round(d.Seconds()))
		}
	}
	if sn.HasDuration && sn.DurationMin > 0 {
		return sn.DurationMin * 60
	}
	return 0
}

// PauseRun transitions a running ScientificRun into RunStatusPaused while keeping all recorded data.
func PauseRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("执行记录为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("仅进行中状态可暂停")
	}
	if now.IsZero() {
		now = time.Now()
	}
	pauseRunWave3TimerPhases(run, now)
	ts := now
	run.Status = RunStatusPaused
	run.PausedAt = &ts
	run.UpdatedAt = now
	return nil
}

// ResumeRun resumes a paused ScientificRun back to RunStatusRunning.
func ResumeRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("执行记录为空")
	}
	if run.Status != RunStatusPaused {
		return fmt.Errorf("仅已暂停状态可恢复")
	}
	if now.IsZero() {
		now = time.Now()
	}
	ts := now
	run.Status = RunStatusRunning
	run.ResumedAt = &ts
	resumeRunWave3TimerPhases(run, now)
	run.UpdatedAt = now
	return nil
}

// CompleteRun completes a running execution only when no operation is pending or blocked and at least one completed.
func CompleteRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("执行记录为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前执行状态为 %s，仅进行中状态可完成执行", run.Status)
	}
	now = normalizeRunNow(now)
	ts := now
	completed := 0
	var incomplete []string
	for i := range run.Operations {
		op := &run.Operations[i]
		if op.Status == RunOpPending && EffectiveRunOperationStatus(*op) == RunOpCompleted {
			op.Status = RunOpCompleted
			op.CompletedAt = &ts
		}
		switch op.Status {
		case RunOpCompleted:
			if op.Wave5 != nil {
				if err := ValidateWave5OpCompletion(op); err != nil {
					return fmt.Errorf("操作 %q 尚未满足内部科学完成门禁：%w", firstNonEmpty(op.Title, op.OperationID), err)
				}
			}
			if op.Wave6 != nil {
				if err := ValidateWave6OpCompletion(op); err != nil {
					return fmt.Errorf("操作 %q 尚未满足内部科学完成门禁：%w", firstNonEmpty(op.Title, op.OperationID), err)
				}
			}
			completed++
		case RunOpBlocked, RunOpPending:
			incomplete = append(incomplete, firstNonEmpty(op.Title, op.OperationID))
		}
	}
	if len(incomplete) > 0 {
		return fmt.Errorf("尚有未完成或阻塞操作（%s），请先完成、明确跳过并说明原因，或提前结束执行", strings.Join(incomplete, "、"))
	}
	if len(run.Operations) > 0 && completed == 0 {
		return fmt.Errorf("未完成任何有效操作；若全程跳过或中断，请使用「提前结束执行」并记录原因")
	}
	// Cleanly stop any still-running timers so the completed Run UI never keeps a live ticker alive.
	for i := range run.Operations {
		tr := run.Operations[i].Timer
		if tr == nil || tr.Status != "running" {
			continue
		}
		elapsed := RunTimerElapsedSec(tr, now)
		tr.AccumulatedSec = elapsed
		tr.StartedAt = nil
		if tr.ActualSec == nil {
			v := elapsed
			tr.ActualSec = &v
		}
		if tr.PlannedSec > 0 && elapsed > tr.PlannedSec {
			tr.OvertimeSec = elapsed - tr.PlannedSec
		}
		tr.Status = "completed"
	}
	run.Status = RunStatusCompleted
	run.CompletedAt = &ts
	run.Revision++
	run.UpdatedAt = now
	return nil
}

// TerminateRun terminates a running or paused execution with an audited reason.
func TerminateRun(run *ScientificRun, reason string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("执行记录为空")
	}
	if run.Status != RunStatusRunning && run.Status != RunStatusPaused {
		return fmt.Errorf("当前执行状态为 %s，仅进行中或已暂停状态可结束执行", run.Status)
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
	recordRunDeviation(run, "", "terminated", fmt.Sprintf("提前结束执行（%s）", reason), now)
	run.Revision++
	run.UpdatedAt = now
	return nil
}

// ReopenRun reopens a completed or terminated execution for further recording.
func ReopenRun(run *ScientificRun, now time.Time) error {
	if run == nil {
		return fmt.Errorf("执行记录为空")
	}
	if run.Status != RunStatusCompleted && run.Status != RunStatusTerminated {
		return fmt.Errorf("当前执行状态为 %s，仅已完成或已终止状态可重新打开", run.Status)
	}
	now = normalizeRunNow(now)
	ts := now
	run.Status = RunStatusRunning
	run.ResumedAt = &ts
	run.CompletedAt = nil
	run.TerminatedAt = nil
	recordRunDeviation(run, "", "reopened", "重新开启执行", now)
	run.Revision++
	run.UpdatedAt = now
	return nil
}

// BuildRunReviewSummary builds the Planned vs Actual + Deviation summary for one isolated ScientificRun.
// CanonicalDesignSource strips volatile frontmatter lifecycle lines (stage/updated_at)
// and normalizes CRLF -> LF so automatic planned->in_progress->completed transitions
// never trigger false "原设计已更新" divergence banners on freshly started or completed runs.
func CanonicalDesignSource(src string) string {
	norm := strings.ReplaceAll(strings.TrimSpace(src), "\r\n", "\n")
	if !strings.HasPrefix(norm, "---\n") {
		return norm
	}
	rest := norm[4:]
	endIdx := strings.Index(rest, "\n---")
	if endIdx < 0 {
		return norm
	}
	fmLines := strings.Split(rest[:endIdx], "\n")
	kept := make([]string, 0, len(fmLines))
	for _, ln := range fmLines {
		tr := strings.TrimSpace(ln)
		if strings.HasPrefix(tr, "stage:") || strings.HasPrefix(tr, "updated_at:") || strings.HasPrefix(tr, "updated:") {
			continue
		}
		kept = append(kept, ln)
	}
	return "---\n" + strings.Join(kept, "\n") + rest[endIdx:]
}

// DesignSourceDiverged reports whether currentDesignSource has meaningful content
// differences from the Run's frozen snapshot (ignoring CRLF and lifecycle stage transitions).
func DesignSourceDiverged(run *ScientificRun, currentDesignSource string) bool {
	if run == nil || strings.TrimSpace(currentDesignSource) == "" {
		return false
	}
	if strings.TrimSpace(run.FrozenDesignSource) != "" {
		return CanonicalDesignSource(currentDesignSource) != CanonicalDesignSource(run.FrozenDesignSource)
	}
	return SourceSHA256Hex(currentDesignSource) != run.DesignSnapshotSHA
}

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
		DesignDiverged:               DesignSourceDiverged(run, currentDesignSource),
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
		proj := ProjectRunOperation(op)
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
			TargetBadge:        proj.TargetBadge,
			Status:             op.Status,
			BlockReason:        op.BlockReason,
			PlannedSummary:     proj.PlannedSummary,
			ResolvedSummary:    proj.ResolvedSummary,
			ActualSummary:      proj.ActualSummary,
			DeviationSummary:   proj.DeviationSummary,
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

func buildWave3SlideRackOp(m Module) RunOperationRecord {
	cp := localPlateToCorePlate(m.Plate)
	rack, _ := coreasterdoc.ParseSlideRackFromPlate(cp)
	var resolved []string
	for _, reg := range rack.Regions {
		if !reg.Excluded && strings.TrimSpace(reg.SlotID) != "" {
			resolved = append(resolved, reg.SlotID)
		}
	}
	return RunOperationRecord{
		OperationID:    m.ID,
		ModuleID:       m.ID,
		Title:          firstNonEmpty(rack.Title, m.Plate.Title, "玻片与染色架布局"),
		Kind:           "slide_rack",
		ContainerID:    m.ID,
		ContainerTitle: firstNonEmpty(rack.Title, m.Plate.Title),
		ResolvedWells:  resolved,
		Status:         RunOpPending,
	}
}

func populateAllocationRunStateOnOp(m Module, op *RunOperationRecord) {
	if op == nil || op.AllocationAudit == nil {
		return
	}
	if alloc, err := coreasterdoc.ParseAllocationMatrix(m.Data); err == nil {
		cp := alloc
		op.AllocationModel = &cp
	}
	if op.AllocationProgress == nil {
		op.AllocationProgress = map[string]string{}
	}
}

// SyncRunSlideRackState persists SC-04 slide-rack run staining stages and region exclusions into run.WellStatuses.
func SyncRunSlideRackState(run *ScientificRun, containerID string, model coreasterdoc.SlideRackModel, stages map[string]string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可更新玻片染色状态", run.Status)
	}
	containerID = strings.TrimSpace(containerID)
	if containerID == "" {
		return fmt.Errorf("容器 ID 不能为空")
	}
	now = normalizeRunNow(now)
	if run.WellStatuses == nil {
		run.WellStatuses = map[string]map[string]RunWellStatusRecord{}
	}
	if run.WellStatuses[containerID] == nil {
		run.WellStatuses[containerID] = map[string]RunWellStatusRecord{}
	}
	for _, reg := range model.Regions {
		slotID := strings.TrimSpace(reg.SlotID)
		if slotID == "" {
			continue
		}
		ws := run.WellStatuses[containerID][slotID]
		ws.ContainerID = containerID
		ws.WellID = slotID
		ws.UpdatedAt = now
		stage := strings.TrimSpace(stages[slotID])
		if reg.Excluded {
			stage = "脱片异常"
		}
		ws.Stage = stage
		if reg.Excluded && !ws.Flagged {
			recordRunDeviation(run, containerID, "outlier_well",
				fmt.Sprintf("玻片槽 %s (%s) 标记异常：%s", slotID, reg.SampleID, firstNonEmpty(strings.TrimSpace(reg.ExcludeReason), "脱片/干片")), now)
		} else if !reg.Excluded && ws.Flagged {
			recordRunDeviation(run, containerID, "outlier_well_cleared",
				fmt.Sprintf("玻片槽 %s (%s) 恢复正常", slotID, reg.SampleID), now)
		}
		ws.Flagged = reg.Excluded
		ws.FlagReason = strings.TrimSpace(reg.ExcludeReason)
		ws.ExcludeFromAnalysis = reg.Excluded
		ws.AnalysisExcludeReason = strings.TrimSpace(reg.ExcludeReason)
		run.WellStatuses[containerID][slotID] = ws
	}
	syncRunExcludedWells(run)
	syncRunReadoutExclusionsAndSummary(run)
	run.UpdatedAt = now
	return nil
}

// SyncRunAllocationProgress persists SC-09 sample-by-assay execution checkpoints into RunOperationRecord.
func SyncRunAllocationProgress(run *ScientificRun, opID string, progress map[string]string, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可更新分配进度", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	now = normalizeRunNow(now)
	cp := make(map[string]string, len(progress))
	sampledN, completedN := 0, 0
	for k, v := range progress {
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		if key == "" || val == "" {
			continue
		}
		cp[key] = val
		switch val {
		case "sampled":
			sampledN++
		case "completed":
			completedN++
		}
	}
	op.AllocationProgress = cp
	setActualInput(op, "allocationSampledCells", sampledN)
	setActualInput(op, "allocationCompletedCells", completedN)
	if sampledN+completedN > 0 && op.ActualConfirmation == "" {
		op.ActualConfirmation = ActualMeasured
	}
	run.UpdatedAt = now
	return nil
}

// SyncRunImageCompareModel persists non-destructive ROI overlays and unconfirmed slot statuses from SC-32 Run UI.
func SyncRunImageCompareModel(run *ScientificRun, opID string, model coreasterdoc.ImageCompareModel, now time.Time) error {
	if run == nil {
		return fmt.Errorf("Run 实例为空")
	}
	if run.Status != RunStatusRunning {
		return fmt.Errorf("当前 Run 状态为 %s，仅进行中状态可更新图像对照状态", run.Status)
	}
	op, err := findRunOperation(run, opID)
	if err != nil {
		return err
	}
	if op.ImageCapture == nil {
		return fmt.Errorf("操作 %q 不是图像采集操作", opID)
	}
	now = normalizeRunNow(now)
	prevByID := make(map[string]coreasterdoc.ImagePanelSlot, len(op.ImageCapture.Model.Slots))
	for _, sl := range op.ImageCapture.Model.Slots {
		prevByID[sl.SlotID] = sl
	}
	nextSlots := make([]coreasterdoc.ImagePanelSlot, len(model.Slots))
	for i, sl := range model.Slots {
		if prev, ok := prevByID[sl.SlotID]; ok && prev.Confirmed && prev.Status == "captured" {
			// Preserve confirmed image provenance bytes/SHA-256 while permitting non-destructive ROI overlays.
			preserved := prev
			preserved.ROIs = append([]coreasterdoc.ImageROIBox(nil), sl.ROIs...)
			nextSlots[i] = preserved
			continue
		}
		if prev, ok := prevByID[sl.SlotID]; ok && prev.Status != sl.Status && (sl.Status == "missing" || sl.Status == "abnormal") {
			recordRunDeviation(run, op.OperationID, "image_"+sl.Status,
				fmt.Sprintf("图像槽 %s 标记为 %s：%s", sl.SlotID, sl.Status, firstNonEmpty(strings.TrimSpace(sl.MissingReason), "视野缺失/对焦异常")), now)
		}
		sl.ROIs = append([]coreasterdoc.ImageROIBox(nil), sl.ROIs...)
		nextSlots[i] = sl
	}
	model.Slots = nextSlots
	op.ImageCapture.Model = model
	setActualInput(op, "capturedSlots", countCapturedImageSlots(model))
	run.UpdatedAt = now
	return nil
}
