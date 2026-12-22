// Code generated to eliminate the scimath fork; single source of truth is AsterCore/scimath.
package scimath

import (
	corescimath "github.com/LLLin000/AsterCore/scimath"
)

// --- Exported Types ---
type (
	CellCountInput = corescimath.CellCountInput
	CellCountResult = corescimath.CellCountResult
	CellSeedingInput = corescimath.CellSeedingInput
	CellSeedingResult = corescimath.CellSeedingResult
	CentrifugeInput = corescimath.CentrifugeInput
	CentrifugeResult = corescimath.CentrifugeResult
	Dim = corescimath.Dim
	Dimension = corescimath.Dimension
	MasterMixComponent = corescimath.MasterMixComponent
	MasterMixComponentMode = corescimath.MasterMixComponentMode
	MasterMixComputedRow = corescimath.MasterMixComputedRow
	MasterMixInput = corescimath.MasterMixInput
	MasterMixPlan = corescimath.MasterMixPlan
	MathBinOp = corescimath.MathBinOp
	MathFrac = corescimath.MathFrac
	MathFunc = corescimath.MathFunc
	MathIdent = corescimath.MathIdent
	MathNode = corescimath.MathNode
	MathNum = corescimath.MathNum
	MathParen = corescimath.MathParen
	MathSqrt = corescimath.MathSqrt
	MathSub = corescimath.MathSub
	MathSup = corescimath.MathSup
	MathUnary = corescimath.MathUnary
	MolarityInput = corescimath.MolarityInput
	MolarityResult = corescimath.MolarityResult
	OpReadiness = corescimath.OpReadiness
	Quantity = corescimath.Quantity
	RatioDilutionInput = corescimath.RatioDilutionInput
	RatioDilutionResult = corescimath.RatioDilutionResult
	SerialDilutionInput = corescimath.SerialDilutionInput
	SerialDilutionResult = corescimath.SerialDilutionResult
	SerialDilutionStep = corescimath.SerialDilutionStep
)

// --- Exported Constants ---
const (
	DimCellConc = corescimath.DimCellConc
	DimCellCount = corescimath.DimCellCount
	DimMass = corescimath.DimMass
	DimMassConc = corescimath.DimMassConc
	DimMolarConc = corescimath.DimMolarConc
	DimMolecularWeight = corescimath.DimMolecularWeight
	DimNucleicAcidLength = corescimath.DimNucleicAcidLength
	DimTime = corescimath.DimTime
	DimUnknown = corescimath.DimUnknown
	DimVolume = corescimath.DimVolume
	MasterMixModeBalanceWater = corescimath.MasterMixModeBalanceWater
	MasterMixModeConc = corescimath.MasterMixModeConc
	MasterMixModeFixedVol = corescimath.MasterMixModeFixedVol
	MasterMixModePercent = corescimath.MasterMixModePercent
	MaxReactiveExprDepth = corescimath.MaxReactiveExprDepth
	MaxReactiveExprLen = corescimath.MaxReactiveExprLen
	MaxReactiveExprNodes = corescimath.MaxReactiveExprNodes
	OpReadinessDraftWaitingCount = corescimath.OpReadinessDraftWaitingCount
	OpReadinessInvalidInput = corescimath.OpReadinessInvalidInput
	OpReadinessInvalidInsufficientStock = corescimath.OpReadinessInvalidInsufficientStock
	OpReadinessInvalidTooDilute = corescimath.OpReadinessInvalidTooDilute
	OpReadinessReady = corescimath.OpReadinessReady
)

// --- Exported Variables ---
var (
	ErrUnknownReactiveFunc = corescimath.ErrUnknownReactiveFunc
)

// --- Exported Functions ---
var (
	ComputeCellSeeding = corescimath.ComputeCellSeeding
	ComputeCentrifuge = corescimath.ComputeCentrifuge
	ComputeMolarity = corescimath.ComputeMolarity
	ComputeRatioDilution = corescimath.ComputeRatioDilution
	ComputeSerialDilution = corescimath.ComputeSerialDilution
	ConcFactorToBase = corescimath.ConcFactorToBase
	Convert = corescimath.Convert
	ConvertConcWithMW = corescimath.ConvertConcWithMW
	CountCells = corescimath.CountCells
	DilutionC1V1 = corescimath.DilutionC1V1
	DimensionOf = corescimath.DimensionOf
	Eval = corescimath.Eval
	EvalConstraint = corescimath.EvalConstraint
	EvalMasterMix = corescimath.EvalMasterMix
	EvalQuantity = corescimath.EvalQuantity
	EvalReactive = corescimath.EvalReactive
	EvalReactiveBool = corescimath.EvalReactiveBool
	ExtractReactiveRefs = corescimath.ExtractReactiveRefs
	ExtractVars = corescimath.ExtractVars
	FlattenMathText = corescimath.FlattenMathText
	FormatNumber = corescimath.FormatNumber
	FormatQuantity = corescimath.FormatQuantity
	MakeIdentNode = corescimath.MakeIdentNode
	NewQuantity = corescimath.NewQuantity
	NormalizeUnit = corescimath.NormalizeUnit
	NormalizeVarLookup = corescimath.NormalizeVarLookup
	Parse = corescimath.Parse
	ParseQuantity = corescimath.ParseQuantity
	Round4 = corescimath.Round4
	Validate = corescimath.Validate
)
