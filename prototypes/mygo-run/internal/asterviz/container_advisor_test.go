package asterviz

import "testing"

func TestAdviseContainersWorkingHeadroomExcludesFullNominal(t *testing.T) {
	// 1.5 mL liquid must NEVER pick a nominal 1.5 mL tube (100% fill violates 70-80% headroom).
	cands := AdviseContainers(ContainerRequest{
		VolumeML:  1.5,
		Operation: OpCentrifuge,
	})
	if len(cands) == 0 {
		t.Fatalf("expected non-empty candidates for 1.5 mL centrifuge")
	}
	for _, c := range cands {
		if c.PartID == "ep_1_5ml" {
			t.Fatalf("1.5 mL liquid must never pick nominal 1.5 mL tube ep_1_5ml, got %+v", c)
		}
		if c.FillFraction > 0.80 {
			t.Fatalf("candidate %s fill %.2f exceeds 80%% headroom cap", c.PartID, c.FillFraction)
		}
		if c.Disclaimer != ContainerAdvisorDisclaimer {
			t.Fatalf("expected mandatory disclaimer %q, got %q", ContainerAdvisorDisclaimer, c.Disclaimer)
		}
	}
	if cands[0].NominalML < 2.0 {
		t.Fatalf("expected top candidate nominal >= 2.0 mL, got %+v", cands[0])
	}
}

func TestAdviseContainersOperationFiltering(t *testing.T) {
	volCands := AdviseContainers(ContainerRequest{
		VolumeML:  500,
		Operation: OpVolumetric,
	})
	if len(volCands) == 0 {
		t.Fatalf("expected volumetric candidates for 500 mL")
	}
	if volCands[0].PartID != "volumetric_flask_500ml" {
		t.Fatalf("expected volumetric_flask_500ml first for volumetric 500 mL, got %+v", volCands[0])
	}

	cultCands := AdviseContainers(ContainerRequest{
		VolumeML:  150,
		Operation: OpCulture,
	})
	if len(cultCands) == 0 || cultCands[0].PartID != "erlenmeyer_250ml" {
		t.Fatalf("expected erlenmeyer_250ml for 150 mL culture, got %+v", cultCands)
	}
}

func TestAdviseContainersInventoryFilter(t *testing.T) {
	// Tier 3: inventory filter prioritizes in-stock parts, and RequireInStock filters strictly.
	cands := AdviseContainers(ContainerRequest{
		VolumeML:         10,
		Operation:        OpMix,
		AvailablePartIDs: []string{"falcon_50ml"},
	})
	if len(cands) == 0 {
		t.Fatalf("expected candidates with inventory hint")
	}
	if cands[0].PartID != "falcon_50ml" || !cands[0].InStock {
		t.Fatalf("expected in-stock falcon_50ml ranked first, got %+v", cands[0])
	}

	strict := AdviseContainers(ContainerRequest{
		VolumeML:         10,
		Operation:        OpMix,
		AvailablePartIDs: []string{"falcon_50ml"},
		RequireInStock:   true,
	})
	if len(strict) != 1 || strict[0].PartID != "falcon_50ml" {
		t.Fatalf("expected only in-stock falcon_50ml when RequireInStock=true, got %+v", strict)
	}
}

func TestAdviseContainers14vs16MLUpdatesCandidates(t *testing.T) {
	c14 := AdviseContainers(ContainerRequest{VolumeML: 14, Operation: OpMix})
	c16 := AdviseContainers(ContainerRequest{VolumeML: 16, Operation: OpMix})
	if len(c14) == 0 || len(c16) == 0 {
		t.Fatalf("expected candidates for 14 mL and 16 mL")
	}
	// 14 mL > 15*0.78 (11.7 mL), so 15 mL falcon is excluded for both, or if 10 mL vs 12 mL:
	// Verify FillFraction updates deterministically between 14 mL and 16 mL.
	if c14[0].FillFraction == c16[0].FillFraction {
		t.Fatalf("expected fill fraction to update from 14 mL to 16 mL")
	}
}
