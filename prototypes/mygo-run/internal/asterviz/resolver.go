package asterviz

import "strings"

// DensityLevel defines the 4 semantic zoom / information density levels (SEH-03).
type DensityLevel string

const (
	DensityMicro   DensityLevel = "micro"
	DensityCompact DensityLevel = "compact"
	DensityBody    DensityLevel = "body"
	DensityOperate DensityLevel = "operate"
)

// AllDensityLevels returns the 4 canonical density levels in ascending detail order.
func AllDensityLevels() []DensityLevel {
	return []DensityLevel{DensityMicro, DensityCompact, DensityBody, DensityOperate}
}

// IsValidDensity reports whether d is one of the 4 canonical density levels.
func IsValidDensity(d DensityLevel) bool {
	switch d {
	case DensityMicro, DensityCompact, DensityBody, DensityOperate:
		return true
	default:
		return false
	}
}

// VisualFamily identifies the structural visual projection family selected by ProjectionResolver.
type VisualFamily string

const (
	VisualInlineReadout  VisualFamily = "inline_readout"
	VisualRatioBar       VisualFamily = "ratio_bar"
	VisualMultiComponent VisualFamily = "multi_component"
	VisualDilutionLadder VisualFamily = "dilution_ladder"
	VisualAlignedMatrix  VisualFamily = "aligned_matrix"
	VisualStandardCurve  VisualFamily = "standard_curve"
	VisualFormulaTable   VisualFamily = "formula_table"
)

// IsValidVisualFamily reports whether f is one of the 7 canonical visual families.
func IsValidVisualFamily(f VisualFamily) bool {
	switch f {
	case VisualInlineReadout,
		VisualRatioBar,
		VisualMultiComponent,
		VisualDilutionLadder,
		VisualAlignedMatrix,
		VisualStandardCurve,
		VisualFormulaTable:
		return true
	default:
		return false
	}
}

// ScientificStructureKind classifies the pure scientific structure of an object,
// independent of experiment title or free-text labels.
type ScientificStructureKind string

const (
	StructSingleDilution  ScientificStructureKind = "single_dilution"
	StructMultiComponent  ScientificStructureKind = "multi_component"
	StructSerialDilution  ScientificStructureKind = "serial_dilution"
	StructAlignedMatrix   ScientificStructureKind = "aligned_matrix"
	StructStandardCurve   ScientificStructureKind = "standard_curve"
	StructFormulaTable    ScientificStructureKind = "formula_table"
	StructScalarReadout   ScientificStructureKind = "scalar_readout"
)

// ProjectionRequest carries ONLY structural, viewport, and container parameters.
// Free text / experiment titles are intentionally excluded so composition never
// drifts on wording changes (SEH-03).
type ProjectionRequest struct {
	ObjectID         string
	ModuleKind       string
	Structure        ScientificStructureKind
	ViewportWidth    float32
	ComponentCount   int
	SeriesSteps      int
	HasCurveData     bool
	RequestedDensity DensityLevel
	VolumeML         float64
	Operation        ContainerOperation
	AvailableParts   []string
}

// UserProjectionPrefs holds persisted user overrides per object ID or globally.
type UserProjectionPrefs struct {
	PinnedFamily   map[string]VisualFamily
	PinnedDensity  map[string]DensityLevel
	DefaultFamily  VisualFamily
	DefaultDensity DensityLevel
}

// ProjectionDecision is the deterministic output of ResolveProjection.
type ProjectionDecision struct {
	Density             DensityLevel
	Family              VisualFamily
	FallbackFamily      VisualFamily
	ContainerCandidates []ContainerCandidate
	OverriddenByUser    bool
	Rationale           string
}

// ResolveProjection deterministically selects a DensityLevel and VisualFamily from
// scientific structure, viewport width, and persisted UserProjectionPrefs.
// Volume changes (e.g. 14 mL -> 16 mL) never alter VisualFamily; only ContainerCandidates update.
func ResolveProjection(req ProjectionRequest, prefs UserProjectionPrefs) ProjectionDecision {
	density := resolveDensity(req, prefs)
	structuralFamily := resolveStructuralFamily(req, density)

	family := structuralFamily
	overridden := false
	rationale := "按科学结构与视口宽度自动选择投影"

	if req.ObjectID != "" {
		if pinned, ok := prefs.PinnedFamily[req.ObjectID]; ok && IsValidVisualFamily(pinned) {
			family = pinned
			overridden = true
			rationale = "使用对象级用户显式视觉偏好"
		}
	}
	if !overridden && IsValidVisualFamily(prefs.DefaultFamily) {
		family = prefs.DefaultFamily
		overridden = true
		rationale = "使用全局用户显式视觉偏好"
	}

	var cands []ContainerCandidate
	if req.VolumeML > 0 {
		cands = AdviseContainers(ContainerRequest{
			VolumeML:         req.VolumeML,
			Operation:        req.Operation,
			AvailablePartIDs: req.AvailableParts,
		})
	}

	return ProjectionDecision{
		Density:             density,
		Family:              family,
		FallbackFamily:      VisualFormulaTable,
		ContainerCandidates: cands,
		OverriddenByUser:    overridden,
		Rationale:           rationale,
	}
}

func resolveDensity(req ProjectionRequest, prefs UserProjectionPrefs) DensityLevel {
	if req.ObjectID != "" {
		if pinned, ok := prefs.PinnedDensity[req.ObjectID]; ok && IsValidDensity(pinned) {
			return pinned
		}
	}
	if IsValidDensity(req.RequestedDensity) {
		return req.RequestedDensity
	}
	if IsValidDensity(prefs.DefaultDensity) {
		return prefs.DefaultDensity
	}
	vw := req.ViewportWidth
	switch {
	case vw > 0 && vw < 360:
		return DensityMicro
	case vw > 0 && vw < 560:
		return DensityCompact
	case vw > 0 && vw < 960:
		return DensityBody
	default:
		return DensityOperate
	}
}

func resolveStructuralFamily(req ProjectionRequest, density DensityLevel) VisualFamily {
	if density == DensityMicro {
		return VisualInlineReadout
	}

	switch req.Structure {
	case StructSerialDilution:
		return VisualDilutionLadder
	case StructMultiComponent:
		return VisualMultiComponent
	case StructSingleDilution:
		return VisualRatioBar
	case StructStandardCurve:
		return VisualStandardCurve
	case StructAlignedMatrix:
		return VisualAlignedMatrix
	case StructFormulaTable:
		return VisualFormulaTable
	case StructScalarReadout:
		return VisualInlineReadout
	}

	// Infer deterministically from structural counts & module kind when Structure is omitted.
	if req.HasCurveData {
		return VisualStandardCurve
	}
	if req.SeriesSteps >= 2 {
		return VisualDilutionLadder
	}
	if req.ComponentCount >= 3 {
		return VisualMultiComponent
	}

	switch strings.ToLower(strings.TrimSpace(req.ModuleKind)) {
	case "calculator":
		return VisualRatioBar
	case "plate", "group_table":
		return VisualAlignedMatrix
	case "data_table", "param_table":
		return VisualFormulaTable
	case "timer":
		return VisualInlineReadout
	default:
		return VisualFormulaTable
	}
}
