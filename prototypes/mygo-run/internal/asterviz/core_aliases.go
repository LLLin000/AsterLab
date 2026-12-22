// Code generated to eliminate the asterviz core fork; single source of truth is AsterCore/asterviz.
package asterviz

import (
	coreasterviz "github.com/LLLin000/AsterCore/asterviz"
)

// --- Exported Types ---
type (
	Annotation = coreasterviz.Annotation
	CalculatorProjectionProvider = coreasterviz.CalculatorProjectionProvider
	Color = coreasterviz.Color
	ContainerCandidate = coreasterviz.ContainerCandidate
	ContainerOperation = coreasterviz.ContainerOperation
	ContainerRecommendation = coreasterviz.ContainerRecommendation
	ContainerRequest = coreasterviz.ContainerRequest
	ContainerSelectionState = coreasterviz.ContainerSelectionState
	CurvePoint = coreasterviz.CurvePoint
	DeclarativeAnnotation = coreasterviz.DeclarativeAnnotation
	DeclarativeNode = coreasterviz.DeclarativeNode
	DeclarativeScenePayload = coreasterviz.DeclarativeScenePayload
	DeclarativeTransfer = coreasterviz.DeclarativeTransfer
	DeclarativeValidationResult = coreasterviz.DeclarativeValidationResult
	DensityLevel = coreasterviz.DensityLevel
	DilutionParams = coreasterviz.DilutionParams
	DilutionResult = coreasterviz.DilutionResult
	GrammarPreset = coreasterviz.GrammarPreset
	MotionPolicy = coreasterviz.MotionPolicy
	NodeKind = coreasterviz.NodeKind
	Point = coreasterviz.Point
	PrecisionMode = coreasterviz.PrecisionMode
	ProjectionContext = coreasterviz.ProjectionContext
	ProjectionDecision = coreasterviz.ProjectionDecision
	ProjectionMode = coreasterviz.ProjectionMode
	ProjectionProvider = coreasterviz.ProjectionProvider
	ProjectionRequest = coreasterviz.ProjectionRequest
	ReagentPalette = coreasterviz.ReagentPalette
	Rect = coreasterviz.Rect
	RoleWeight = coreasterviz.RoleWeight
	SceneNode = coreasterviz.SceneNode
	SceneRuntime = coreasterviz.SceneRuntime
	SceneSpec = coreasterviz.SceneSpec
	ScientificObject = coreasterviz.ScientificObject
	ScientificStructureKind = coreasterviz.ScientificStructureKind
	Transaction[T any] = coreasterviz.Transaction[T]
	TransferArc = coreasterviz.TransferArc
	TxState = coreasterviz.TxState
	UserProjectionPrefs = coreasterviz.UserProjectionPrefs
	ValidationIssue = coreasterviz.ValidationIssue
	VisualFamily = coreasterviz.VisualFamily
	VisualGrammar = coreasterviz.VisualGrammar
)

// --- Exported Constants ---
const (
	AnchorBottom = coreasterviz.AnchorBottom
	AnchorMouth = coreasterviz.AnchorMouth
	AnchorRightWall = coreasterviz.AnchorRightWall
	AnchorSurface = coreasterviz.AnchorSurface
	AnchorTip = coreasterviz.AnchorTip
	ContainerActual = coreasterviz.ContainerActual
	ContainerAdvisorDisclaimer = coreasterviz.ContainerAdvisorDisclaimer
	ContainerSelected = coreasterviz.ContainerSelected
	ContainerSuggested = coreasterviz.ContainerSuggested
	DensityBody = coreasterviz.DensityBody
	DensityCompact = coreasterviz.DensityCompact
	DensityMicro = coreasterviz.DensityMicro
	DensityOperate = coreasterviz.DensityOperate
	GrammarScientificEditorial = coreasterviz.GrammarScientificEditorial
	MaxAnnotations = coreasterviz.MaxAnnotations
	MaxNodes = coreasterviz.MaxNodes
	MaxTransfers = coreasterviz.MaxTransfers
	ModeInline = coreasterviz.ModeInline
	ModeOperate = coreasterviz.ModeOperate
	ModeTable = coreasterviz.ModeTable
	ModeTransfer = coreasterviz.ModeTransfer
	NodeChart = coreasterviz.NodeChart
	NodePipette = coreasterviz.NodePipette
	NodeReadout = coreasterviz.NodeReadout
	NodeVessel = coreasterviz.NodeVessel
	OpCentrifuge = coreasterviz.OpCentrifuge
	OpCulture = coreasterviz.OpCulture
	OpMix = coreasterviz.OpMix
	OpReaction = coreasterviz.OpReaction
	OpStorage = coreasterviz.OpStorage
	OpVolumetric = coreasterviz.OpVolumetric
	PrecisionCalibrated = coreasterviz.PrecisionCalibrated
	PrecisionIllustrative = coreasterviz.PrecisionIllustrative
	PrecisionProportional = coreasterviz.PrecisionProportional
	RoleContext = coreasterviz.RoleContext
	RolePrimary = coreasterviz.RolePrimary
	RoleSecondary = coreasterviz.RoleSecondary
	RoleSupporting = coreasterviz.RoleSupporting
	StructAlignedMatrix = coreasterviz.StructAlignedMatrix
	StructFormulaTable = coreasterviz.StructFormulaTable
	StructMultiComponent = coreasterviz.StructMultiComponent
	StructPlateSpace = coreasterviz.StructPlateSpace
	StructScalarReadout = coreasterviz.StructScalarReadout
	StructSerialDilution = coreasterviz.StructSerialDilution
	StructSingleDilution = coreasterviz.StructSingleDilution
	StructStandardCurve = coreasterviz.StructStandardCurve
	StructTimeline = coreasterviz.StructTimeline
	TxCommitted = coreasterviz.TxCommitted
	TxCommitting = coreasterviz.TxCommitting
	TxError = coreasterviz.TxError
	TxIdle = coreasterviz.TxIdle
	TxPreview = coreasterviz.TxPreview
	TxValidating = coreasterviz.TxValidating
	VisualAlignedMatrix = coreasterviz.VisualAlignedMatrix
	VisualDilutionLadder = coreasterviz.VisualDilutionLadder
	VisualFormulaTable = coreasterviz.VisualFormulaTable
	VisualInlineReadout = coreasterviz.VisualInlineReadout
	VisualMultiComponent = coreasterviz.VisualMultiComponent
	VisualPlateSpace = coreasterviz.VisualPlateSpace
	VisualRatioBar = coreasterviz.VisualRatioBar
	VisualStandardCurve = coreasterviz.VisualStandardCurve
	VisualTimeline = coreasterviz.VisualTimeline
)

// --- Exported Variables ---
var (
	EditorialGlassTint = coreasterviz.EditorialGlassTint
	EditorialPaletteAmber = coreasterviz.EditorialPaletteAmber
	EditorialPalettePBS = coreasterviz.EditorialPalettePBS
	EditorialPaletteStock = coreasterviz.EditorialPaletteStock
	EditorialSlateInk = coreasterviz.EditorialSlateInk
	EditorialSteelBlue = coreasterviz.EditorialSteelBlue
	EditorialSteelDeep = coreasterviz.EditorialSteelDeep
	EditorialSteelLight = coreasterviz.EditorialSteelLight
	EditorialSteelMist = coreasterviz.EditorialSteelMist
	EditorialWarmAmber = coreasterviz.EditorialWarmAmber
	SafeIDRegexp = coreasterviz.SafeIDRegexp
)

// --- Exported Functions ---
var (
	AdviseContainers = coreasterviz.AdviseContainers
	AdviseRecommendations = coreasterviz.AdviseRecommendations
	AllDensityLevels = coreasterviz.AllDensityLevels
	BuildSceneRuntime = coreasterviz.BuildSceneRuntime
	Clamp01 = coreasterviz.Clamp01
	ComputeDilution = coreasterviz.ComputeDilution
	ComputeFillFraction = coreasterviz.ComputeFillFraction
	DefaultEditorialGrammar = coreasterviz.DefaultEditorialGrammar
	DefaultPBSDilutionParams = coreasterviz.DefaultPBSDilutionParams
	IsAllowedAnchor = coreasterviz.IsAllowedAnchor
	IsAllowedBindTarget = coreasterviz.IsAllowedBindTarget
	IsValidDensity = coreasterviz.IsValidDensity
	IsValidVisualFamily = coreasterviz.IsValidVisualFamily
	NormalizeContainerOperation = coreasterviz.NormalizeContainerOperation
	ParseDeclarativeScene = coreasterviz.ParseDeclarativeScene
	ParseDeclarativeSceneStrict = coreasterviz.ParseDeclarativeSceneStrict
	ReconcileContainerSelection = coreasterviz.ReconcileContainerSelection
	RectsOverlap = coreasterviz.RectsOverlap
	ResolveComponentProjection = coreasterviz.ResolveComponentProjection
	ResolveProjection = coreasterviz.ResolveProjection
	ResolveSceneProjection = coreasterviz.ResolveSceneProjection
	ResolveVisualBudget = coreasterviz.ResolveVisualBudget
	RoleScale = coreasterviz.RoleScale
	SafeFallbackSceneSpec = coreasterviz.SafeFallbackSceneSpec
	SanitizePlainText = coreasterviz.SanitizePlainText
	ShouldShowTickMarks = coreasterviz.ShouldShowTickMarks
	ValidateDilutionParams = coreasterviz.ValidateDilutionParams
	WellAnchor = coreasterviz.WellAnchor
)

// NewTransaction forwards to coreasterviz.NewTransaction for the generic Transaction[T] type.
func NewTransaction[T any](saved T) *Transaction[T] {
	return coreasterviz.NewTransaction(saved)
}

// --- Helper Aliases for Local UI Files & Tests ---
var (
	isAllowedAnchor     = coreasterviz.IsAllowedAnchor
	isAllowedBindTarget = coreasterviz.IsAllowedBindTarget
	rectsOverlap        = coreasterviz.RectsOverlap
	safeIDRegexp        = coreasterviz.SafeIDRegexp
	sanitizePlainText   = coreasterviz.SanitizePlainText
)
