// Code generated to eliminate the labsticker core fork; single source of truth is AsterCore/vizui/labsticker.
package labsticker

import (
	corelabsticker "github.com/LLLin000/AsterCore/vizui/labsticker"
)

// --- Exported Types ---
type (
	AnchorPoint = corelabsticker.AnchorPoint
	AnimalSpec = corelabsticker.AnimalSpec
	AnimalSpeciesID = corelabsticker.AnimalSpeciesID
	DynamicLiquidOpts = corelabsticker.DynamicLiquidOpts
	LiquidPalette = corelabsticker.LiquidPalette
	StickerMetrics = corelabsticker.StickerMetrics
	StickerOptions = corelabsticker.StickerOptions
	VesselID = corelabsticker.VesselID
	VesselSpec = corelabsticker.VesselSpec
)

// --- Exported Constants ---
const (
	AnchorBottom = corelabsticker.AnchorBottom
	AnchorMouth = corelabsticker.AnchorMouth
	AnchorRightWall = corelabsticker.AnchorRightWall
	AnchorSurface = corelabsticker.AnchorSurface
	AnchorTip = corelabsticker.AnchorTip
	AnimalBeagle = corelabsticker.AnimalBeagle
	AnimalGuineaPig = corelabsticker.AnimalGuineaPig
	AnimalMouseBlack = corelabsticker.AnimalMouseBlack
	AnimalMouseNude = corelabsticker.AnimalMouseNude
	AnimalMouseWhite = corelabsticker.AnimalMouseWhite
	AnimalRabbit = corelabsticker.AnimalRabbit
	AnimalRat = corelabsticker.AnimalRat
	AnimalZebrafish = corelabsticker.AnimalZebrafish
	VesselAmberBottle500 = corelabsticker.VesselAmberBottle500
	VesselAmberMicrovial = corelabsticker.VesselAmberMicrovial
	VesselBoxCryo9x9 = corelabsticker.VesselBoxCryo9x9
	VesselBoxEP50 = corelabsticker.VesselBoxEP50
	VesselBoxFalcon15 = corelabsticker.VesselBoxFalcon15
	VesselBoxFalcon50 = corelabsticker.VesselBoxFalcon50
	VesselBoxPCR96 = corelabsticker.VesselBoxPCR96
	VesselCryovial2 = corelabsticker.VesselCryovial2
	VesselEP15 = corelabsticker.VesselEP15
	VesselErlenmeyer250 = corelabsticker.VesselErlenmeyer250
	VesselFalcon15 = corelabsticker.VesselFalcon15
	VesselFalcon50 = corelabsticker.VesselFalcon50
	VesselMediaBottle500 = corelabsticker.VesselMediaBottle500
	VesselPCRStrip = corelabsticker.VesselPCRStrip
	VesselReagentGL45 = corelabsticker.VesselReagentGL45
	VesselScrewTube2 = corelabsticker.VesselScrewTube2
	VesselSerumVial = corelabsticker.VesselSerumVial
)

// --- Exported Variables ---
var (
	LiquidAmber = corelabsticker.LiquidAmber
	LiquidDMEM = corelabsticker.LiquidDMEM
	LiquidPBS = corelabsticker.LiquidPBS
	LiquidStockBlue = corelabsticker.LiquidStockBlue
)

// --- Exported Functions ---
var (
	AllAnimals = corelabsticker.AllAnimals
	AllBoxes = corelabsticker.AllBoxes
	AllVessels = corelabsticker.AllVessels
	ComputeClosedSilhouette = corelabsticker.ComputeClosedSilhouette
	DrawDynamicPipette = corelabsticker.DrawDynamicPipette
	DrawDynamicVessel = corelabsticker.DrawDynamicVessel
	LocalToViewport = corelabsticker.LocalToViewport
	Lookup = corelabsticker.Lookup
	LookupAnimal = corelabsticker.LookupAnimal
	ParseAnimalSVG = corelabsticker.ParseAnimalSVG
	ParseVesselSVG = corelabsticker.ParseVesselSVG
	ParseWellAnchor = corelabsticker.ParseWellAnchor
	PipetteAnchor = corelabsticker.PipetteAnchor
	PrewarmAsync = corelabsticker.PrewarmAsync
	RenderAnimalSticker = corelabsticker.RenderAnimalSticker
	Sticker = corelabsticker.Sticker
	StickerFromImage = corelabsticker.StickerFromImage
	SuggestAnimalID = corelabsticker.SuggestAnimalID
	SuggestVesselID = corelabsticker.SuggestVesselID
	SupportedDynamicVessels = corelabsticker.SupportedDynamicVessels
	VesselAnchor = corelabsticker.VesselAnchor
	VesselHitTest = corelabsticker.VesselHitTest
	WellAnchor = corelabsticker.WellAnchor
)

// --- Helper Aliases for Local Tests ---
var computeClosedSilhouette = corelabsticker.ComputeClosedSilhouette
