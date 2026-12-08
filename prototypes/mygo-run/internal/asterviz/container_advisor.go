package asterviz

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ContainerAdvisorDisclaimer is the mandatory safety disclaimer for all container advice results.
const ContainerAdvisorDisclaimer = "仅按容量与操作初筛，具体以实际定容与材料相容性为准"

// ContainerOperation classifies the intended laboratory unit operation (Tier 2).
type ContainerOperation string

const (
	OpStorage    ContainerOperation = "storage"
	OpMix        ContainerOperation = "mix"
	OpCentrifuge ContainerOperation = "centrifuge"
	OpCulture    ContainerOperation = "culture"
	OpReaction   ContainerOperation = "reaction"
	OpVolumetric ContainerOperation = "volumetric"
)

// NormalizeContainerOperation normalizes an operation string to a known ContainerOperation.
func NormalizeContainerOperation(op ContainerOperation) ContainerOperation {
	switch strings.ToLower(strings.TrimSpace(string(op))) {
	case string(OpStorage):
		return OpStorage
	case string(OpMix):
		return OpMix
	case string(OpCentrifuge):
		return OpCentrifuge
	case string(OpCulture):
		return OpCulture
	case string(OpReaction):
		return OpReaction
	case string(OpVolumetric):
		return OpVolumetric
	default:
		return OpMix
	}
}

// ContainerRequest describes the 3-tier input for AdviseContainers.
type ContainerRequest struct {
	// Tier 1: Capacity (working liquid volume in mL; if 0 and VolumeUL > 0, VolumeUL/1000 is used).
	VolumeML float64
	VolumeUL float64

	// Tier 2: Operation (storage / mix / centrifuge / culture / reaction / volumetric).
	Operation ContainerOperation

	// Tier 3: Optional lab inventory filter (part IDs currently in stock).
	AvailablePartIDs []string
	RequireInStock   bool

	// MaxResults caps returned candidates (default 4 when <= 0).
	MaxResults int
}

// ContainerCandidate represents one ranked container recommendation from the 3-tier advisor.
type ContainerCandidate struct {
	PartID       string
	Name         string
	NominalML    float64
	FillFraction float64
	HeadroomPct  float64
	Operation    ContainerOperation
	InStock      bool
	HasInventory bool
	Score        float64
	Rationale    string
	Disclaimer   string
}

type vesselSpec struct {
	PartID       string
	Name         string
	NominalML    float64
	MaxFill      map[ContainerOperation]float64
	OpPreference map[ContainerOperation]float64
}

var defaultVesselCatalog = []vesselSpec{
	{
		PartID:    "pcr_strip",
		Name:      "0.2 mL PCR 管",
		NominalML: 0.2,
		MaxFill: map[ContainerOperation]float64{
			OpReaction:   0.75,
			OpCentrifuge: 0.75,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpReaction: 1.0, OpCentrifuge: 0.85, OpStorage: 0.7},
	},
	{
		PartID:    "ep_1_5ml",
		Name:      "1.5 mL 离心管",
		NominalML: 1.5,
		MaxFill: map[ContainerOperation]float64{
			OpMix:        0.75,
			OpCentrifuge: 0.75,
			OpReaction:   0.78,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpCentrifuge: 1.0, OpMix: 0.9, OpReaction: 0.95, OpStorage: 0.85},
	},
	{
		PartID:    "screw_tube_2ml",
		Name:      "2.0 mL 螺口管",
		NominalML: 2.0,
		MaxFill: map[ContainerOperation]float64{
			OpMix:        0.78,
			OpCentrifuge: 0.75,
			OpReaction:   0.80,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpMix: 0.95, OpCentrifuge: 0.95, OpReaction: 0.9, OpStorage: 0.95},
	},
	{
		PartID:    "cryovial_2ml",
		Name:      "2.0 mL 冻存管",
		NominalML: 2.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage:    0.80,
			OpMix:        0.75,
			OpCentrifuge: 0.75,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 1.0, OpMix: 0.8, OpCentrifuge: 0.8},
	},
	{
		PartID:    "amber_microvial",
		Name:      "2.0 mL 棕色避光管",
		NominalML: 2.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage:  0.80,
			OpReaction: 0.75,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 0.9, OpReaction: 0.85},
	},
	{
		PartID:    "falcon_5ml",
		Name:      "5 mL 离心管",
		NominalML: 5.0,
		MaxFill: map[ContainerOperation]float64{
			OpMix:        0.78,
			OpCentrifuge: 0.75,
			OpReaction:   0.78,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpMix: 0.95, OpCentrifuge: 0.95, OpReaction: 0.9, OpStorage: 0.85},
	},
	{
		PartID:    "falcon_15ml",
		Name:      "15 mL 离心管",
		NominalML: 15.0,
		MaxFill: map[ContainerOperation]float64{
			OpMix:        0.78,
			OpCentrifuge: 0.75,
			OpCulture:    0.70,
			OpReaction:   0.78,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpMix: 1.0, OpCentrifuge: 1.0, OpCulture: 0.8, OpReaction: 0.9, OpStorage: 0.9},
	},
	{
		PartID:    "falcon_50ml",
		Name:      "50 mL 离心管",
		NominalML: 50.0,
		MaxFill: map[ContainerOperation]float64{
			OpMix:        0.78,
			OpCentrifuge: 0.75,
			OpCulture:    0.70,
			OpReaction:   0.78,
			OpStorage:    0.80,
		},
		OpPreference: map[ContainerOperation]float64{OpMix: 1.0, OpCentrifuge: 1.0, OpCulture: 0.85, OpReaction: 0.9, OpStorage: 0.9},
	},
	{
		PartID:    "volumetric_flask_50ml",
		Name:      "50 mL 容量瓶",
		NominalML: 50.0,
		MaxFill: map[ContainerOperation]float64{
			OpVolumetric: 1.00,
		},
		OpPreference: map[ContainerOperation]float64{OpVolumetric: 1.0},
	},
	{
		PartID:    "volumetric_flask_100ml",
		Name:      "100 mL 容量瓶",
		NominalML: 100.0,
		MaxFill: map[ContainerOperation]float64{
			OpVolumetric: 1.00,
		},
		OpPreference: map[ContainerOperation]float64{OpVolumetric: 1.0},
	},
	{
		PartID:    "erlenmeyer_250ml",
		Name:      "250 mL 三角摇瓶",
		NominalML: 250.0,
		MaxFill: map[ContainerOperation]float64{
			OpCulture:  0.70,
			OpMix:      0.75,
			OpReaction: 0.75,
		},
		OpPreference: map[ContainerOperation]float64{OpCulture: 1.0, OpMix: 0.9, OpReaction: 0.9},
	},
	{
		PartID:    "volumetric_flask_250ml",
		Name:      "250 mL 容量瓶",
		NominalML: 250.0,
		MaxFill: map[ContainerOperation]float64{
			OpVolumetric: 1.00,
		},
		OpPreference: map[ContainerOperation]float64{OpVolumetric: 1.0},
	},
	{
		PartID:    "media_bottle_500ml",
		Name:      "500 mL 培养基瓶",
		NominalML: 500.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage:    0.80,
			OpMix:        0.78,
			OpCulture:    0.70,
			OpVolumetric: 0.85,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 0.95, OpMix: 0.95, OpCulture: 0.75, OpVolumetric: 0.65},
	},
	{
		PartID:    "reagent_bottle_gl45",
		Name:      "500 mL GL45 试剂瓶",
		NominalML: 500.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage: 0.80,
			OpMix:     0.78,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 1.0, OpMix: 0.9},
	},
	{
		PartID:    "amber_bottle_500ml",
		Name:      "500 mL 棕色试剂瓶",
		NominalML: 500.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage: 0.80,
			OpMix:     0.75,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 0.95, OpMix: 0.8},
	},
	{
		PartID:    "volumetric_flask_500ml",
		Name:      "500 mL 容量瓶",
		NominalML: 500.0,
		MaxFill: map[ContainerOperation]float64{
			OpVolumetric: 1.00,
		},
		OpPreference: map[ContainerOperation]float64{OpVolumetric: 1.0},
	},
	{
		PartID:    "media_bottle_1000ml",
		Name:      "1000 mL 试剂瓶",
		NominalML: 1000.0,
		MaxFill: map[ContainerOperation]float64{
			OpStorage:    0.80,
			OpMix:        0.78,
			OpVolumetric: 0.85,
		},
		OpPreference: map[ContainerOperation]float64{OpStorage: 0.95, OpMix: 0.95, OpVolumetric: 0.65},
	},
	{
		PartID:    "volumetric_flask_1000ml",
		Name:      "1000 mL 容量瓶",
		NominalML: 1000.0,
		MaxFill: map[ContainerOperation]float64{
			OpVolumetric: 1.00,
		},
		OpPreference: map[ContainerOperation]float64{OpVolumetric: 1.0},
	},
}

// AdviseContainers ranks suitable lab vessels using the 3-tier ContainerAdvisor:
// Tier 1: Capacity with ~70-80% working headroom (e.g. 1.5 mL liquid never picks a 1.5 mL tube).
// Tier 2: Operation compatibility (storage/mix/centrifuge/culture/reaction/volumetric).
// Tier 3: Optional lab inventory filter (AvailablePartIDs).
func AdviseContainers(req ContainerRequest) []ContainerCandidate {
	volML := req.VolumeML
	if volML <= 0 && req.VolumeUL > 0 {
		volML = req.VolumeUL / 1000.0
	}
	if math.IsNaN(volML) || math.IsInf(volML, 0) || volML <= 0 {
		return nil
	}

	op := NormalizeContainerOperation(req.Operation)
	maxRes := req.MaxResults
	if maxRes <= 0 {
		maxRes = 4
	}

	hasInv := len(req.AvailablePartIDs) > 0
	invSet := make(map[string]bool, len(req.AvailablePartIDs))
	for _, id := range req.AvailablePartIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed != "" {
			invSet[trimmed] = true
		}
	}

	candidates := make([]ContainerCandidate, 0, len(defaultVesselCatalog))
	for _, v := range defaultVesselCatalog {
		maxFill, ok := v.MaxFill[op]
		if !ok {
			continue
		}
		fillFrac := volML / v.NominalML
		// Tier 1: Enforce working headroom (~70-80% max fill for non-volumetric; 100% for volumetric).
		if fillFrac > maxFill+1e-9 {
			continue
		}
		// Avoid grossly oversized vessels (< 2% fill) unless it's the smallest possible option.
		if fillFrac < 0.02 && v.NominalML > 2.0 {
			continue
		}

		inStock := !hasInv || invSet[v.PartID]
		if hasInv && req.RequireInStock && !inStock {
			continue
		}

		// Score fit: sweet spot around 45%-75% fill for general ops, or 95%-100% for volumetric.
		targetFill := 0.62
		if op == OpVolumetric {
			targetFill = 0.98
		}
		fitDist := math.Abs(fillFrac - targetFill)
		capacityScore := math.Max(0, 1.0-fitDist)
		opScore := v.OpPreference[op]
		if opScore <= 0 {
			opScore = 0.5
		}
		invBonus := 0.0
		if hasInv && inStock {
			invBonus = 2.0 // Strongly prefer in-stock inventory when provided.
		}

		score := invBonus + opScore*1.2 + capacityScore
		headroomPct := math.Max(0, (1.0-fillFrac)*100.0)
		rationale := buildContainerRationale(v, volML, fillFrac, headroomPct, op, hasInv, inStock)

		candidates = append(candidates, ContainerCandidate{
			PartID:       v.PartID,
			Name:         v.Name,
			NominalML:    v.NominalML,
			FillFraction: fillFrac,
			HeadroomPct:  headroomPct,
			Operation:    op,
			InStock:      inStock,
			HasInventory: hasInv,
			Score:        score,
			Rationale:    rationale,
			Disclaimer:   ContainerAdvisorDisclaimer,
		})
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if math.Abs(candidates[i].Score-candidates[j].Score) > 1e-6 {
			return candidates[i].Score > candidates[j].Score
		}
		if candidates[i].NominalML != candidates[j].NominalML {
			return candidates[i].NominalML < candidates[j].NominalML
		}
		return candidates[i].PartID < candidates[j].PartID
	})

	if len(candidates) > maxRes {
		candidates = candidates[:maxRes]
	}
	return candidates
}

func buildContainerRationale(v vesselSpec, volML, fillFrac, headroomPct float64, op ContainerOperation, hasInv, inStock bool) string {
	fillPct := fillFrac * 100.0
	invTag := ""
	if hasInv {
		if inStock {
			invTag = " · 在库"
		} else {
			invTag = " · 缺货"
		}
	}
	if op == OpVolumetric {
		return fmt.Sprintf("体积 %.2f mL / 标称 %.0f mL（占容 %.0f%%，定容适配%s）", volML, v.NominalML, fillPct, invTag)
	}
	return fmt.Sprintf("体积 %.2f mL / 标称 %.0f mL（占容 %.0f%%，余量 %.0f%%，适配 %s%s）", volML, v.NominalML, fillPct, headroomPct, op, invTag)
}
