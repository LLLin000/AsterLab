package tools

import (
	"math"
	"testing"

	"github.com/LLLin000/AsterCore/scimath"
)

func TestBenchCalcMatchesAsterCoreSciMath(t *testing.T) {
	// 1. Molar stock parity with scimath.ComputeMolarity
	massMg, volML, warn, err := ComputeMolarStock(10, "mM", 5, "mL", 1449.25)
	if err != nil {
		t.Fatalf("ComputeMolarStock unexpected error: %v", err)
	}
	wantMol := scimath.ComputeMolarity(scimath.MolarityInput{
		Mode:       "mass_from_molarity",
		MWGPerMol:  1449.25,
		MolarityMM: 10,
		VolumeML:   5,
	})
	if !wantMol.Valid || math.Abs(massMg-wantMol.MassMG) > 1e-9 || math.Abs(volML-5.0) > 1e-9 || warn != "" {
		t.Fatalf("molar parity mismatch: got (%v, %v, %q), scimath=%+v", massMg, volML, warn, wantMol)
	}

	// Micro-sign normalization (µM, µL)
	massMicro, volMicroML, lowWarn, err := ComputeMolarStock(500, "µM", 500, "µL", 500)
	if err != nil {
		t.Fatalf("ComputeMolarStock unicode micro failed: %v", err)
	}
	if math.Abs(massMicro-0.125) > 1e-9 || math.Abs(volMicroML-0.5) > 1e-9 || lowWarn == "" {
		t.Fatalf("unexpected unicode micro result: (%v, %v, %q)", massMicro, volMicroML, lowWarn)
	}

	// 2. Unit dilution parity with scimath.DilutionC1V1 and equality edge case
	v1, dil, unit, err := ComputeUnitDilution(100, "µg/mL", 50, "ng/mL", 4, "mL")
	if err != nil {
		t.Fatalf("ComputeUnitDilution unexpected error: %v", err)
	}
	wantV1UL, wantDilUL, dErr := scimath.DilutionC1V1(100, "ug/mL", 50, "ng/mL", 4, "mL", 0)
	if dErr != nil {
		t.Fatalf("scimath.DilutionC1V1 failed: %v", dErr)
	}
	if unit != "mL" || math.Abs(v1-wantV1UL/1000) > 1e-6 || math.Abs(dil-wantDilUL/1000) > 1e-6 {
		t.Fatalf("dilution parity mismatch: got (%v, %v, %q), want (%v, %v)", v1, dil, unit, wantV1UL/1000, wantDilUL/1000)
	}

	// Equal stock and target concentration
	v1Eq, dilEq, _, err := ComputeUnitDilution(10, "mM", 10000, "µM", 2, "mL")
	if err != nil || math.Abs(v1Eq-2.0) > 1e-9 || math.Abs(dilEq) > 1e-9 {
		t.Fatalf("equal concentration dilution = (%v, %v, %v)", v1Eq, dilEq, err)
	}

	// Target > stock rejected
	if _, _, _, err := ComputeUnitDilution(10, "mM", 20, "mM", 2, "mL"); err == nil {
		t.Fatal("expected error when target concentration exceeds stock")
	}

	// 3. Cell seeding parity with scimath.ComputeCellSeeding
	suspML, mediaML, totalML, err := ComputeCellSeeding(1.2, "×10⁶/mL", 15000, 12, 500, 15)
	if err != nil {
		t.Fatalf("ComputeCellSeeding unexpected error: %v", err)
	}
	stockCells := 1.2e6
	wantSeed := scimath.ComputeCellSeeding(scimath.CellSeedingInput{
		TargetCellsPerWell:    15000,
		VolumePerWellUL:       500,
		TargetWellCount:       12,
		OveragePct:            15,
		ActualStockCellsPerML: &stockCells,
	})
	if wantSeed.Readiness != scimath.OpReadinessReady ||
		math.Abs(suspML-*wantSeed.StockSuspensionUL/1000) > 1e-9 ||
		math.Abs(mediaML-*wantSeed.MediaVolumeUL/1000) > 1e-9 ||
		math.Abs(totalML-wantSeed.TotalSuspensionUL/1000) > 1e-9 {
		t.Fatalf("seeding parity mismatch: got (%v, %v, %v), scimath=%+v", suspML, mediaML, totalML, wantSeed)
	}

	// Too dilute error
	if _, _, _, err := ComputeCellSeeding(1, "×10⁴/mL", 50000, 12, 100, 10); err == nil {
		t.Fatal("expected too-dilute error")
	}

	// 4. MasterMix parity with scimath.EvalMasterMix
	comps := []MasterMixComponent{
		{Name: "2x Mix", PerWellUL: "10"},
		{Name: "Fwd", PerWellUL: "0.8"},
		{Name: "Rev", PerWellUL: "0.8"},
		{Name: "Water", PerWellUL: "6.4"},
		{Name: "cDNA", PerWellUL: "2.0", IsTemplate: true},
	}
	rows, mixUL, singleUL, err := ComputeMasterMix(24, 15, comps)
	if err != nil {
		t.Fatalf("ComputeMasterMix unexpected error: %v", err)
	}
	wantMM := scimath.EvalMasterMix(scimath.MasterMixInput{
		ReactionCount: 24,
		ReactionVolUL: 20,
		OveragePct:    15,
		Components: []scimath.MasterMixComponent{
			{ID: "0", Name: "2x Mix", Mode: scimath.MasterMixModeFixedVol, StepOrder: 1, PerRxnUL: 10},
			{ID: "1", Name: "Fwd", Mode: scimath.MasterMixModeFixedVol, StepOrder: 2, PerRxnUL: 0.8},
			{ID: "2", Name: "Rev", Mode: scimath.MasterMixModeFixedVol, StepOrder: 3, PerRxnUL: 0.8},
			{ID: "3", Name: "Water", Mode: scimath.MasterMixModeFixedVol, StepOrder: 4, PerRxnUL: 6.4},
			{ID: "4", Name: "cDNA", Mode: scimath.MasterMixModeFixedVol, StepOrder: 5, PerRxnUL: 2.0, ExcludeFromMasterMix: true},
		},
	})
	if len(rows) != len(wantMM.Rows) || math.Abs(mixUL-wantMM.MasterMixTotalUL) > 1e-6 || math.Abs(singleUL-wantMM.TotalRxnBudgetUL) > 1e-6 {
		t.Fatalf("mastermix parity mismatch: got (mix=%v, single=%v, rows=%+v), want=%+v", mixUL, singleUL, rows, wantMM)
	}
}
