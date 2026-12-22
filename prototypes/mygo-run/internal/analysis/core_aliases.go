// Code generated to eliminate the analysis fork; single source of truth is AsterCore/analysis.
package analysis

import (
	coreanalysis "github.com/LLLin000/AsterCore/analysis"
)

// --- Exported Types ---
type (
	CCK8Group = coreanalysis.CCK8Group
	CCK8Options = coreanalysis.CCK8Options
	CCK8Result = coreanalysis.CCK8Result
	Cell = coreanalysis.Cell
	CellStatus = coreanalysis.CellStatus
	DeltaCtGroupSummary = coreanalysis.DeltaCtGroupSummary
	DeltaCtInput = coreanalysis.DeltaCtInput
	DeltaDeltaCtOptions = coreanalysis.DeltaDeltaCtOptions
	DeltaDeltaCtResult = coreanalysis.DeltaDeltaCtResult
	DosePoint = coreanalysis.DosePoint
	DoseResponseResult = coreanalysis.DoseResponseResult
	DoseResponseSummaryPoint = coreanalysis.DoseResponseSummaryPoint
	ExperimentalUnitStat = coreanalysis.ExperimentalUnitStat
	GroupCompareOptions = coreanalysis.GroupCompareOptions
	GroupCompareResult = coreanalysis.GroupCompareResult
	GroupMeasurement = coreanalysis.GroupMeasurement
	GroupSummaryStat = coreanalysis.GroupSummaryStat
	Provenance = coreanalysis.Provenance
	QPCRGroup = coreanalysis.QPCRGroup
	QPCRResult = coreanalysis.QPCRResult
	StandardCurveFitResult = coreanalysis.StandardCurveFitResult
	StandardCurveModel = coreanalysis.StandardCurveModel
	StandardPoint = coreanalysis.StandardPoint
	TimeSeriesPoint = coreanalysis.TimeSeriesPoint
	TimeSeriesSummaryPoint = coreanalysis.TimeSeriesSummaryPoint
	UnitDeltaCt = coreanalysis.UnitDeltaCt
	UnknownSampleInput = coreanalysis.UnknownSampleInput
	UnknownSampleResult = coreanalysis.UnknownSampleResult
)

// --- Exported Constants ---
const (
	Excluded = coreanalysis.Excluded
	Invalid = coreanalysis.Invalid
	Missing = coreanalysis.Missing
	Raw = coreanalysis.Raw
	StandardCurve4PL = coreanalysis.StandardCurve4PL
	StandardCurveOLS = coreanalysis.StandardCurveOLS
	StandardCurveWLS1X = coreanalysis.StandardCurveWLS1X
	StandardCurveWLS1X2 = coreanalysis.StandardCurveWLS1X2
	Undetected = coreanalysis.Undetected
)

// --- Exported Functions ---
var (
	AggregateTimeSeries = coreanalysis.AggregateTimeSeries
	AnalyzeCCK8 = coreanalysis.AnalyzeCCK8
	AnalyzeCCK8WithOptions = coreanalysis.AnalyzeCCK8WithOptions
	AnalyzeDoseResponse = coreanalysis.AnalyzeDoseResponse
	AnalyzeQPCR = coreanalysis.AnalyzeQPCR
	BackCalculateUnknowns = coreanalysis.BackCalculateUnknowns
	CompareGroups = coreanalysis.CompareGroups
	ComputeDeltaDeltaCt = coreanalysis.ComputeDeltaDeltaCt
	ComputeDeltaDeltaCtWithOptions = coreanalysis.ComputeDeltaDeltaCtWithOptions
	FitStandardCurve = coreanalysis.FitStandardCurve
)
