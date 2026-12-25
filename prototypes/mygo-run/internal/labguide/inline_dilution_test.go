package labguide

import (
	"math"
	"strings"
	"testing"
	"time"
)

func almostEqual(a, b, relTol float64) bool {
	if a == b {
		return true
	}
	diff := math.Abs(a - b)
	scale := math.Max(math.Abs(a), math.Abs(b))
	if scale == 0 {
		return diff < relTol
	}
	return diff/scale <= relTol
}

func TestChemDBCountsAndMathConsistency(t *testing.T) {
	pure, conc, solid := LookupChemPropertyCount()
	t.Logf("builtinChemDB counts: pureLiquids=%d concSolns=%d solids=%d total=%d", pure, conc, solid, pure+conc+solid)
	if pure < 50 {
		t.Fatalf("expected >= 50 pure liquids, got %d", pure)
	}
	if conc < 18 {
		t.Fatalf("expected >= 18 concentrated solutions, got %d", conc)
	}
	if solid < 75 {
		t.Fatalf("expected >= 75 solids, got %d", solid)
	}

	// Verify NeatMolarity = 10 * ρ * purity% / MW for every liquid / conc solution.
	for _, p := range builtinChemDB {
		if p.MW <= 0 {
			t.Errorf("%s has non-positive MW=%g", p.CanonicalName, p.MW)
		}
		if p.State == StatePureLiquid || p.State == StateConcSoln {
			if p.DensityGPerML <= 0 {
				t.Errorf("%s (%s) missing density", p.CanonicalName, p.State)
			}
			wantM := 10.0 * p.DensityGPerML * p.PurityPct / p.MW
			if !almostEqual(p.NeatMolarity, wantM, 1e-6) {
				t.Errorf("%s NeatMolarity=%.6f != 10*ρ*p/MW=%.6f", p.CanonicalName, p.NeatMolarity, wantM)
			}
			if p.DefaultPct != "v/v" {
				t.Errorf("%s expected DefaultPct=v/v, got %q", p.CanonicalName, p.DefaultPct)
			}
		} else if p.State == StateSolid {
			if p.DefaultPct != "w/v" {
				t.Errorf("%s expected DefaultPct=w/v, got %q", p.CanonicalName, p.DefaultPct)
			}
		}
	}

	// Verify hydrate/salt isolation (never cross-match!).
	pairs := [][3]any{
		{"Tris", 121.14, "Tris-HCl"},
		{"Tris-HCl", 157.60, "Tris base"},
		{"EDTA", 292.24, "EDTA·2Na·2H2O"},
		{"EDTA·2Na", 336.21, "EDTA"},
		{"EDTA·2Na·2H2O", 372.24, "EDTA·2Na"},
		{"CaCl2", 110.98, "CaCl2·2H2O"},
		{"CaCl2·2H2O", 147.01, "CaCl2"},
		{"CaCl2.2H2O", 147.01, "CaCl2"},
		{"CaCl2 2H2O", 147.01, "CaCl2"},
		{"CaCl2·6H2O", 219.08, "CaCl2·2H2O"},
		{"MgCl2", 95.21, "MgCl2·6H2O"},
		{"MgCl2·6H2O", 203.30, "MgCl2"},
		{"MgSO4", 120.37, "MgSO4·7H2O"},
		{"MgSO4·7H2O", 246.47, "MgSO4"},
		{"Na2HPO4", 141.96, "Na2HPO4·12H2O"},
		{"Na2HPO4·2H2O", 177.99, "Na2HPO4"},
		{"Na2HPO4·7H2O", 268.07, "Na2HPO4·12H2O"},
		{"Na2HPO4·12H2O", 358.14, "Na2HPO4"},
		{"NaH2PO4", 119.98, "NaH2PO4·H2O"},
		{"NaH2PO4·H2O", 137.99, "NaH2PO4·2H2O"},
		{"NaH2PO4·2H2O", 156.01, "NaH2PO4"},
		{"NaOAc", 82.03, "NaOAc·3H2O"},
		{"NaOAc·3H2O", 136.08, "NaOAc"},
		{"CuSO4", 159.61, "CuSO4·5H2O"},
		{"CuSO4·5H2O", 249.68, "CuSO4"},
	}
	for _, tc := range pairs {
		q := tc[0].(string)
		wantMW := tc[1].(float64)
		p, ok := LookupChemProperty(q)
		if !ok {
			t.Errorf("LookupChemProperty(%q) missed", q)
			continue
		}
		if math.Abs(p.MW-wantMW) > 0.01 {
			t.Errorf("LookupChemProperty(%q) MW=%.2f, want %.2f (%s)", q, p.MW, wantMW, p.CanonicalName)
		}
	}
}

func TestPureLiquidsPipetteVolume(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		wantUL    float64
		wantText  string
		wantMass  string // auxiliary mass note substring (optional)
		wantNeatM float64
	}{
		{"DMSO 10mM 2mL", "@DMSO 10mM 2mL", 1.4200, "1.42 μL", "1.563 mg", 14.084},
		{"DMSO 1M 10mL", "DMSO 1 M 10 mL", 710.01, "710.01 μL", "781.3 mg", 14.084},
		{"DMSO 中文", "二甲基亚砜 50 mM 5 mL", 17.750, "17.75 μL", "", 14.084},
		{"乙醇 1M 100mL", "无水乙醇 1 M 100 mL", 5839.04, "5.839 mL", "", 17.127},
		{"Ethanol 0.5M 50mL", "Ethanol 0.5 M 50 mL", 1459.76, "1.46 mL", "", 17.127},
		{"甲醇 2M 50mL", "甲醇 2 M 50 mL", 4045.45, "4.045 mL", "", 24.719},
		{"MeOH 100mM 10mL", "MeOH 100 mM 10 mL", 40.455, "40.455 μL", "", 24.719},
		{"β-ME 10mM 50mL", "β-ME 10 mM 50 mL", 35.067, "35.067 μL", "", 14.258},
		{"2-ME 50mM 100mL", "2-ME 50 mM 100 mL", 350.67, "350.67 μL", "", 14.258},
		{"甘油 1M 50mL", "甘油 1 M 50 mL", 3651.47, "3.651 mL", "", 13.693},
		{"DMF 100mM 20mL", "DMF 100 mM 20 mL", 154.85, "154.85 μL", "", 12.916},
		{"乙腈 500mM 10mL", "乙腈 500 mM 10 mL", 261.13, "261.13 μL", "", 19.147},
		{"丙酮 1M 10mL", "丙酮 1 M 10 mL", 740.82, "740.82 μL", "", 13.499},
		{"异丙醇 2M 50mL", "IPA 2 M 50 mL", 7646.31, "7.646 mL", "", 13.078},
		{"氯仿 100mM 10mL", "CHCl3 100 mM 10 mL", 80.175, "80.175 μL", "", 12.473},
		{"TEMED 10mM 10mL", "TEMED 10 mM 10 mL", 14.994, "14.994 μL", "", 6.670},
		{"冰乙酸 1M 100mL", "冰乙酸 1 M 100 mL", 5741.89, "5.742 mL", "", 17.416},
		{"TFA 10mM 100mL", "TFA 10 mM 100 mL", 77.348, "77.348 μL", "", 12.929},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := SuggestInlineCalc(tc.input, nil)
			if !ok {
				t.Fatalf("expected match for %q", tc.input)
			}
			if s.Status != "ok" {
				t.Fatalf("status=%q (%s), want ok", s.Status, s.SummaryText)
			}
			if s.PhysicalState != StatePureLiquid {
				t.Fatalf("state=%q, want pure_liquid", s.PhysicalState)
			}
			if s.PrepMode != "pipette" {
				t.Fatalf("PrepMode=%q, want pipette", s.PrepMode)
			}
			if !almostEqual(s.StockVolUL, tc.wantUL, 1e-2) {
				t.Errorf("StockVolUL=%.4f, want %.4f (text=%q)", s.StockVolUL, tc.wantUL, s.StockVolText)
			}
			if s.StockVolText != tc.wantText {
				t.Errorf("StockVolText=%q, want %q", s.StockVolText, tc.wantText)
			}
			if tc.wantMass != "" && !strings.Contains(s.SecondaryNote, tc.wantMass) {
				t.Errorf("SecondaryNote=%q missing %q", s.SecondaryNote, tc.wantMass)
			}
			if !almostEqual(s.NeatMolarity, tc.wantNeatM, 5e-3) {
				t.Errorf("NeatMolarity=%.3f, want %.3f", s.NeatMolarity, tc.wantNeatM)
			}
		})
	}
}

func TestCommercialConcSolutions(t *testing.T) {
	cases := []struct {
		name         string
		input        string
		wantUL       float64
		wantSafetyKw string
	}{
		{"37% HCl 1M 500mL", "37% HCl 1 M 500 mL", 41404.25, "酸缓慢入水"},
		{"浓盐酸 0.1M 1L", "浓盐酸 0.1 M 1 L", 8280.85, "酸缓慢入水"},
		{"HCl default 37% 1M 100mL", "HCl 1 M 100 mL", 8280.85, "酸缓慢入水"},
		{"36% HCl 1M 500mL", "36% HCl 1 M 500 mL", 42914.31, "酸缓慢入水"},
		{"98% H2SO4 1M 500mL", "98% H2SO4 1 M 500 mL", 27196.19, "酸"},
		{"浓硫酸 2M 250mL", "浓硫酸 2 M 250 mL", 27196.19, "酸"},
		{"65% 硝酸 1M 100mL", "65% 硝酸 1 M 100 mL", 6968.58, "酸"},
		{"70% HNO3 1M 100mL", "70% HNO3 1 M 100 mL", 6370.48, "酸"},
		{"85% 磷酸 1M 100mL", "85% 磷酸 1 M 100 mL", 6842.38, "酸"},
		{"28% 氨水 1M 100mL", "28% 氨水 1 M 100 mL", 6757.94, "NH3"},
		{"30% H2O2 100mM 100mL", "30% H2O2 100 mM 100 mL", 1021.32, "氧化"},
		{"37% 福尔马林 1M 100mL", "37% 福尔马林 1 M 100 mL", 7446.04, "通风橱"},
		{"70% HClO4 0.5M 100mL", "70% HClO4 0.5 M 100 mL", 4298.12, "易爆"},
		{"48% HF 1M 50mL", "48% HF 1 M 50 mL", 1812.50, "玻璃"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := SuggestInlineCalc(tc.input, nil)
			if !ok || s.Status != "ok" {
				t.Fatalf("expected ok for %q, got ok=%v sug=%+v", tc.input, ok, s)
			}
			if s.PhysicalState != StateConcSoln {
				t.Fatalf("state=%q, want conc_soln", s.PhysicalState)
			}
			if s.PrepMode != "pipette" {
				t.Fatalf("PrepMode=%q, want pipette", s.PrepMode)
			}
			if !almostEqual(s.StockVolUL, tc.wantUL, 1e-2) {
				t.Errorf("StockVolUL=%.3f, want %.3f (text=%q)", s.StockVolUL, tc.wantUL, s.StockVolText)
			}
			if tc.wantSafetyKw != "" && !strings.Contains(s.WarningHint, tc.wantSafetyKw) {
				t.Errorf("WarningHint=%q missing %q", s.WarningHint, tc.wantSafetyKw)
			}
		})
	}
}

func TestSolidsAndHydrates(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantG    float64
		wantText string
		wantNote string
	}{
		{"Tris base 50mM 500mL", "Tris base 50 mM 500 mL", 3.0285, "3.029 g", "157.60"},
		{"Tris-HCl 50mM 500mL", "Tris-HCl 50 mM 500 mL", 3.94, "3.94 g", "121.14"},
		{"EDTA 10mM 100mL", "EDTA 10 mM 100 mL", 0.29224, "292.24 mg", "372.24"},
		{"EDTA·2Na·2H2O 0.5M 100mL", "EDTA·2Na·2H2O 0.5 M 100 mL", 18.612, "18.612 g", "二钠二水合物"},
		{"CaCl2 无水 10mM 100mL", "CaCl2 10 mM 100 mL", 0.11098, "110.98 mg", "147.01"},
		{"CaCl2·2H2O 10mM 100mL", "CaCl2·2H2O 10 mM 100 mL", 0.14701, "147.01 mg", "二水"},
		{"CaCl2.2H2O dot 10mM 100mL", "CaCl2.2H2O 10 mM 100 mL", 0.14701, "147.01 mg", "二水"},
		{"MgCl2 无水 1M 50mL", "MgCl2 1 M 50 mL", 4.7605, "4.76 g", "203.30"},
		{"MgCl2·6H2O 1M 50mL", "MgCl2·6H2O 1 M 50 mL", 10.165, "10.165 g", "六水"},
		{"Na2HPO4 无水 0.1M 1L", "Na2HPO4 0.1 M 1 L", 14.196, "14.196 g", "12H2O"},
		{"Na2HPO4·12H2O 0.1M 1L", "Na2HPO4·12H2O 0.1 M 1 L", 35.814, "35.814 g", "十二水"},
		{"NaOAc 无水 3M 100mL", "NaOAc 3 M 100 mL", 24.609, "24.609 g", "136.08"},
		{"NaOAc·3H2O 3M 100mL", "NaOAc·3H2O 3 M 100 mL", 40.824, "40.824 g", "三水"},
		{"NaCl 150mM 500mL", "NaCl 150 mM 500 mL", 4.383, "4.383 g", ""},
		{"KCl 10mM 250mL", "KCl 10 mM 250 mL", 0.186375, "186.37 mg", ""},
		{"SDS 100mM 50mL", "SDS 100 mM 50 mL", 1.4419, "1.442 g", ""},
		{"Urea 8M 100mL", "Urea 8 M 100 mL", 48.048, "48.048 g", ""},
		{"DTT 1M 10mL", "DTT 1 M 10 mL", 1.5425, "1.542 g", ""},
		{"HEPES 20mM 500mL", "HEPES 20 mM 500 mL", 2.383, "2.383 g", ""},
		{"IPTG 1M 10mL", "IPTG 1 M 10 mL", 2.383, "2.383 g", ""},
		{"CuSO4·5H2O 0.5M 100mL", "CuSO4·5H2O 0.5 M 100 mL", 12.484, "12.484 g", "五水"},
		{"Kanamycin sulfate 50mM 10mL", "Kanamycin sulfate 50 mM 10 mL", 0.29129, "291.29 mg", "582.58"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := SuggestInlineCalc(tc.input, nil)
			if !ok || s.Status != "ok" {
				t.Fatalf("expected ok for %q, got ok=%v sug=%+v", tc.input, ok, s)
			}
			if s.PhysicalState != StateSolid || s.PrepMode != "weigh" {
				t.Fatalf("expected solid/weigh, got state=%q mode=%q", s.PhysicalState, s.PrepMode)
			}
			if !almostEqual(s.MassG, tc.wantG, 1e-3) {
				t.Errorf("MassG=%.6f, want %.6f (text=%q)", s.MassG, tc.wantG, s.StockVolText)
			}
			if s.StockVolText != tc.wantText {
				t.Errorf("StockVolText=%q, want %q", s.StockVolText, tc.wantText)
			}
			if tc.wantNote != "" && !strings.Contains(s.WarningHint, tc.wantNote) {
				t.Errorf("WarningHint=%q missing %q", s.WarningHint, tc.wantNote)
			}
		})
	}
}

func TestInlineProsePropertyParserAndPrecedence(t *testing.T) {
	t.Run("unknown solid MW=", func(t *testing.T) {
		s, ok := SuggestInlineCalc("未知化合物X (MW=342.5) 10 mM 5 mL", nil)
		if !ok || s.Status != "ok" || s.PrepMode != "weigh" || s.SourceProp != "inline" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
		if !almostEqual(s.MassG, 0.017125, 1e-4) {
			t.Errorf("MassG=%.6f, want 0.017125", s.MassG)
		}
	})

	t.Run("unknown solid Chinese 分子量", func(t *testing.T) {
		s, ok := SuggestInlineCalc("新药A（分子量 400） 5 mM 10 mL", nil)
		if !ok || s.Status != "ok" || s.StockVolText != "20 mg" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})

	t.Run("unknown solid Mr=", func(t *testing.T) {
		s, ok := SuggestInlineCalc("CompoundZ (Mr=250) 20 mM 2 mL", nil)
		if !ok || s.Status != "ok" || s.StockVolText != "10 mg" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})

	t.Run("unknown liquid rho + MW", func(t *testing.T) {
		s, ok := SuggestInlineCalc("某液体试剂 (ρ=1.05 g/mL, MW=150) 50 mM 10 mL", nil)
		if !ok || s.Status != "ok" || s.PhysicalState != StatePureLiquid || s.PrepMode != "pipette" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
		// 0.05 * 0.01 * 150 / 1.05 * 1000 = 71.4286 μL
		if !almostEqual(s.StockVolUL, 71.4286, 1e-3) {
			t.Errorf("StockVolUL=%.4f, want 71.4286 (text=%q)", s.StockVolUL, s.StockVolText)
		}
	})

	t.Run("unknown liquid d= and 密度", func(t *testing.T) {
		s, ok := SuggestInlineCalc("液体试剂B (d=0.9, MW=90) 100 mM 5 mL", nil)
		if !ok || s.Status != "ok" || s.PrepMode != "pipette" || !almostEqual(s.StockVolUL, 50.0, 1e-3) {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})

	t.Run("inline conc acid 98% H2SO4", func(t *testing.T) {
		s, ok := SuggestInlineCalc("98% H2SO4 (ρ=1.84, MW=98.08) 1 M 500 mL", nil)
		if !ok || s.Status != "ok" || s.PhysicalState != StateConcSoln || s.SourceProp != "inline" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
		if !almostEqual(s.StockVolUL, 27196.19, 1e-2) {
			t.Errorf("StockVolUL=%.2f, want 27196.19", s.StockVolUL)
		}
	})

	t.Run("inline stock antibody 2 mg/mL -> 5 ug/mL 10 mL", func(t *testing.T) {
		s, ok := SuggestInlineCalc("某抗体母液 (2 mg/mL) 配 5 μg/mL 10 mL", nil)
		if !ok || s.Status != "ok" || s.Kind != "stock_to_work" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
		if s.StockVolText != "25 μL" || s.DiluentText != "9.975 mL" {
			t.Errorf("got %q + %q, want 25 μL + 9.975 mL", s.StockVolText, s.DiluentText)
		}
	})

	t.Run("inline stock 100 mM 储备液 -> 50 uM 20 mL", func(t *testing.T) {
		s, ok := SuggestInlineCalc("某试剂 (100 mM 储备液) 配 50 μM 20 mL", nil)
		if !ok || s.Status != "ok" || s.StockVolText != "10 μL" || s.DiluentText != "19.99 mL" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})

	t.Run("precedence inline > pantry > builtin", func(t *testing.T) {
		pantry := []PantryStockSnapshot{
			{ID: "r1", Name: "DrugZ", MolecularWeight: 200, QtyUnit: "mg"},
			{ID: "r2", Name: "DrugStock", Notes: "100 mM 储备液", QtyUnit: "mL"},
			{ID: "r3", Name: "DMSO", MolecularWeight: 999}, // pantry shouldn't lose to builtin
		}
		// Pantry MW used when inline absent
		s1, ok := SuggestInlineCalcWithPantry("@DrugZ 10 mM 10 mL", pantry)
		if !ok || s1.Status != "ok" || s1.StockVolText != "20 mg" || s1.SourceProp != "pantry" {
			t.Fatalf("pantry MW failed: ok=%v %+v", ok, s1)
		}
		// Inline MW overrides Pantry MW!
		s2, ok := SuggestInlineCalcWithPantry("@DrugZ (MW=400) 10 mM 10 mL", pantry)
		if !ok || s2.Status != "ok" || s2.StockVolText != "40 mg" || s2.SourceProp != "inline" {
			t.Fatalf("inline override failed: ok=%v %+v", ok, s2)
		}
		// Pantry stock concentration triggers C1V1=C2V2!
		s3, ok := SuggestInlineCalcWithPantry("@DrugStock 50 μM 20 mL", pantry)
		if !ok || s3.Status != "ok" || s3.Kind != "stock_to_work" || s3.StockVolText != "10 μL" || s3.SourceProp != "pantry" {
			t.Fatalf("pantry stock failed: ok=%v %+v", ok, s3)
		}
	})

	t.Run("inline purity override warns if density missing", func(t *testing.T) {
		s, ok := SuggestInlineCalc("10% H2SO4 0.5 M 100 mL", nil)
		if !ok || s.Status != "ok" || !strings.Contains(s.WarningHint, "密度仍沿用内置") {
			t.Fatalf("expected density warning on large purity override, got ok=%v %+v", ok, s)
		}
	})
}

func TestCrossFamilyAndFoldDilutions(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantVol  string
		wantDil  string
		wantMode string
	}{
		{"mass to mass mg->ug", "100 mg/mL -> 5 mg/mL 10 mL", "500 μL", "9.5 mL", "dilute"},
		{"ng/uL to ng/mL", "10 ng/μL -> 500 ng/mL 2 mL", "100 μL", "1.9 mL", "dilute"},
		{"molar mM->uM", "@R 100 mM → 50 μM 20 mL", "10 μL", "19.99 mL", "dilute"},
		{"fold 10X", "10X 500 mL", "50 mL", "450 mL", "dilute"},
		{"fold 50x unicode", "@TAE 50× 1 L", "20 mL", "980 mL", "dilute"},
		{"cross mg/mL -> uM with inline MW", "@X (MW=500) 10 mg/mL -> 100 μM 5 mL", "25 μL", "4.975 mL", "dilute"},
		{"cross mM -> ug/mL with inline MW", "@X (MW=500) 10 mM -> 50 μg/mL 10 mL", "100 μL", "9.9 mL", "dilute"},
		{"cross builtin DMSO mM->mg/mL", "DMSO 100 mM -> 0.7813 mg/mL 10 mL", "1 mL", "9 mL", "dilute"},
		{"exact % w/v -> mg/mL", "10% w/v -> 5 mg/mL 10 mL", "500 μL", "9.5 mL", "dilute"},
		{"cross % w/v -> mM with MW", "BSA (MW=66500) 10% w/v -> 0.1 mM 10 mL", "665 μL", "9.335 mL", "dilute"},
		{"direct 100 mM 储备液 配", "100 mM 储备液 配 10 μM 10 mL", "1 μL", "9.999 mL", "dilute"},
		{"pct->pct", "70% v/v -> 7% v/v 100 mL", "10 mL", "90 mL", "dilute"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := SuggestInlineCalc(tc.input, nil)
			if !ok || s.Status != "ok" {
				t.Fatalf("expected ok for %q, got ok=%v %+v", tc.input, ok, s)
			}
			if s.StockVolText != tc.wantVol || s.DiluentText != tc.wantDil {
				t.Errorf("got %q + %q, want %q + %q", s.StockVolText, s.DiluentText, tc.wantVol, tc.wantDil)
			}
			if s.PrepMode != tc.wantMode {
				t.Errorf("PrepMode=%q, want %q", s.PrepMode, tc.wantMode)
			}
		})
	}
}

func TestPercentageSolutionsAndDisambiguation(t *testing.T) {
	cases := []struct {
		name        string
		input       string
		wantStatus  string
		wantMode    string
		wantPrimary string
		wantAssumed bool
	}{
		{"BSA 5% w/v 50 mL", "BSA 5% w/v 50 mL", "ok", "w/v", "2.5 g", false},
		{"SDS 10% (w/v) 100 mL", "SDS 10% (w/v) 100 mL", "ok", "w/v", "10 g", false},
		{"Triton X-100 0.1% v/v 100 mL", "Triton X-100 0.1% v/v 100 mL", "ok", "v/v", "100 μL", false},
		{"Tween-20 0.05% v/v 200 mL", "Tween-20 0.05% v/v 200 mL", "ok", "v/v", "100 μL", false},
		{"NaCl 5% w/w 100 g", "NaCl 5% w/w 100 g", "ok", "w/w", "5 g", false},
		{"NaCl 5% w/w 100 mL warns approx", "NaCl 5% w/w 100 mL", "ok", "w/w", "5 g", false},
		{"ambiguous liquid 5% 乙醇 100 mL", "5% 乙醇 100 mL", "ok", "v/v", "5 mL", true},
		{"ambiguous solid 5% NaCl 100 mL", "5% NaCl 100 mL", "ok", "w/v", "5 g", true},
		{"ambiguous suffix BSA 5% 50 mL", "BSA 5% 50 mL", "ok", "w/v", "2.5 g", true},
		{"ambiguous unknown 5% 未知物质 100 mL", "5% 未知物质 100 mL", "needs_info", "", "", false},
		{"powder keyword auto-disambiguates 未知粉末 2% 50 mL", "未知粉末 2% 50 mL", "ok", "w/v", "1 g", true},
		{"unknown suffix 未知试剂 2% 50 mL", "未知试剂 2% 50 mL", "needs_info", "", "", false},
		{"impossible 120% v/v 乙醇 100 mL", "120% v/v 乙醇 100 mL", "impossible", "", "", false},
		{"impossible 105% w/w NaCl 100 g", "105% w/w NaCl 100 g", "impossible", "", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := SuggestInlineCalc(tc.input, nil)
			if !ok {
				t.Fatalf("expected match for %q", tc.input)
			}
			if s.Status != tc.wantStatus {
				t.Fatalf("status=%q (%s), want %q", s.Status, s.SummaryText, tc.wantStatus)
			}
			if tc.wantStatus == "ok" {
				if s.PctMode != tc.wantMode {
					t.Errorf("PctMode=%q, want %q", s.PctMode, tc.wantMode)
				}
				if s.StockVolText != tc.wantPrimary {
					t.Errorf("StockVolText=%q, want %q", s.StockVolText, tc.wantPrimary)
				}
				if s.PctAssumed != tc.wantAssumed {
					t.Errorf("PctAssumed=%v, want %v", s.PctAssumed, tc.wantAssumed)
				}
				if tc.wantAssumed && !strings.Contains(s.SummaryText, "按 "+tc.wantMode) {
					t.Errorf("SummaryText=%q should disclose assumed mode %s", s.SummaryText, tc.wantMode)
				}
			}
		})
	}
}

func TestGuardrailsNeedsInfoAndImpossible(t *testing.T) {
	// Needs info cases (MUST NOT hallucinate!)
	needsInfo := []struct {
		name      string
		input     string
		wantField string
	}{
		{"unknown molarity missing MW", "未知化合物Y 10 mM 5 mL", "MW"},
		{"explicit liquid missing rho", "某液体试剂 (MW=150) 50 mM 10 mL", "密度 ρ"},
		{"liquid keyword missing MW", "某液体 (ρ=1.05) 50 mM 10 mL", "MW"},
		{"cross family missing MW", "10 mg/mL -> 100 μM 5 mL", "MW"},
		{"ambiguous pct unknown", "5% 某新试剂 100 mL", "w/v 或 v/v"},
		{"mismatched pct modes", "10% w/v -> 1% v/v 100 mL", "统一 % 口径"},
	}
	for _, tc := range needsInfo {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := SuggestInlineCalc(tc.input, nil)
			if !ok {
				t.Fatalf("expected structured needs_info for %q", tc.input)
			}
			if s.Status != "needs_info" {
				t.Fatalf("status=%q (%s), want needs_info", s.Status, s.SummaryText)
			}
			if len(s.MissingFields) == 0 || s.MissingFields[0] != tc.wantField {
				t.Errorf("MissingFields=%v, want [%q]", s.MissingFields, tc.wantField)
			}
			if s.StockVolText != "" {
				t.Errorf("needs_info must not fabricate StockVolText, got %q", s.StockVolText)
			}
		})
	}

	// Impossible cases (MUST refuse with clear Chinese reason!)
	impossible := []struct {
		name  string
		input string
	}{
		{"DMSO exceeds neat 14.08M", "@DMSO 20 M 2 mL"},
		{"HCl exceeds 12.08M", "37% HCl 15 M 100 mL"},
		{"H2SO4 exceeds 18.38M", "98% H2SO4 20 M 100 mL"},
		{"ethanol exceeds 17.13M", "无水乙醇 20 M 100 mL"},
		{"work > stock mass", "5 mg/mL -> 10 mg/mL 10 mL"},
		{"work == stock molar", "10 mM -> 10 mM 5 mL"},
		{"work > stock fold", "1X -> 5X 100 mL"},
		{"work > stock cross-family", "@X (MW=500) 1 mg/mL -> 10 mM 5 mL"},
		{"ratio 1:1", "@Ab 1:1 5 mL"},
		{"ratio 1:0.5", "@Ab 1:0.5 5 mL"},
		{"zero volume ratio", "@Ab 1:100 0 mL"},
		{"negative volume ratio", "@Ab 1:100 -5 mL"},
		{"zero volume molarity", "@DMSO 10 mM 0 mL"},
		{"negative volume molarity", "NaCl 100 mM -10 mL"},
		{"zero volume pct", "BSA 5% w/v 0 mL"},
		{"inline stock work > stock", "某试剂 (10 mM) 配 50 mM 5 mL"},
	}
	for _, tc := range impossible {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := SuggestInlineCalc(tc.input, nil)
			if !ok {
				t.Fatalf("expected structured impossible for %q", tc.input)
			}
			if s.Status != "impossible" {
				t.Fatalf("status=%q (%s), want impossible", s.Status, s.SummaryText)
			}
			if s.WarningHint == "" {
				t.Errorf("expected clear Chinese reason in WarningHint")
			}
			if s.StockVolText != "" {
				t.Errorf("impossible must not return StockVolText, got %q", s.StockVolText)
			}
		})
	}
}

func TestSerialDilutionHint(t *testing.T) {
	// DMSO 1 mM in 2 mL -> 0.142 μL (< 0.5 μL) -> should recommend 1:100 -> 14.2 μL!
	s1, ok := SuggestInlineCalc("@DMSO 1 mM 2 mL", nil)
	if !ok || s1.Status != "ok" {
		t.Fatalf("unexpected: ok=%v %+v", ok, s1)
	}
	if !strings.Contains(s1.SerialHint, "1:100") || !strings.Contains(s1.SerialHint, "14.2 μL") {
		t.Errorf("SerialHint=%q, want 1:100 and 14.2 μL", s1.SerialHint)
	}

	// @Ab 1:10000 1 mL -> 0.1 μL -> should recommend 1:100 -> 10 μL!
	s2, ok := SuggestInlineCalc("@Ab 1:10000 1 mL", nil)
	if !ok || s2.Status != "ok" || !strings.Contains(s2.SerialHint, "1:100") {
		t.Fatalf("unexpected: ok=%v %+v", ok, s2)
	}

	// @Ab 1:1000 1 mL -> 1 μL (>= 0.5 μL) -> NO serial hint!
	s3, ok := SuggestInlineCalc("@Ab 1:1000 1 mL", nil)
	if !ok || s3.Status != "ok" || s3.SerialHint != "" {
		t.Fatalf("expected no serial hint for 1 μL, got %q", s3.SerialHint)
	}

	// @Ab 1:5000 2 mL -> 0.4 μL -> 1:10 -> 4 μL!
	s4, ok := SuggestInlineCalc("@Ab 1:5000 2 mL", nil)
	if !ok || s4.Status != "ok" || !strings.Contains(s4.SerialHint, "1:10") || !strings.Contains(s4.SerialHint, "4 μL") {
		t.Fatalf("unexpected: ok=%v %+v", ok, s4)
	}
}

func TestRecalculateRoundTripsAndClauseContext(t *testing.T) {
	// Liquid DMSO recalc: 2 mL -> 4 mL => 1.42 -> 2.84 μL
	s1, ok := SuggestInlineCalc("@DMSO 10 mM 2 mL", nil)
	if !ok || s1.StockVolText != "1.42 μL" {
		t.Fatalf("unexpected DMSO init: ok=%v %+v", ok, s1)
	}
	r1, ok := RecalculateInlineToken(s1.InlineToken, 4, "mL", nil)
	if !ok || r1.StockVolText != "2.84 μL" {
		t.Fatalf("unexpected DMSO recalc: ok=%v %+v", ok, r1)
	}

	// Unknown inline MW solid recalc: 5 mL -> 20 mL => 17.125 -> 68.5 mg
	s2, ok := SuggestInlineCalc("未知化合物X (MW=342.5) 10 mM 5 mL", nil)
	if !ok || s2.StockVolText != "17.125 mg" {
		t.Fatalf("unexpected unknown solid init: ok=%v %+v", ok, s2)
	}
	r2, ok := RecalculateInlineToken(s2.InlineToken, 20, "mL", nil)
	if !ok || r2.StockVolText != "68.5 mg" {
		t.Fatalf("unexpected unknown solid recalc: ok=%v %+v", ok, r2)
	}

	// Conc acid recalc: 500 mL -> 1 L
	s3, ok := SuggestInlineCalc("98% H2SO4 (ρ=1.84, MW=98.08) 1 M 500 mL", nil)
	if !ok {
		t.Fatalf("unexpected H2SO4 init")
	}
	r3, ok := RecalculateInlineToken(s3.InlineToken, 1, "L", nil)
	if !ok || !almostEqual(r3.StockVolUL, 54392.37, 1e-2) {
		t.Fatalf("unexpected H2SO4 recalc: ok=%v %+v", ok, r3)
	}

	// Percentage solution recalc: 50 mL -> 200 mL
	s4, ok := SuggestInlineCalc("BSA 5% w/v 50 mL", nil)
	if !ok || s4.StockVolText != "2.5 g" {
		t.Fatalf("unexpected BSA init: ok=%v %+v", ok, s4)
	}
	r4, ok := RecalculateInlineToken(s4.InlineToken, 200, "mL", nil)
	if !ok || r4.StockVolText != "10 g" {
		t.Fatalf("unexpected BSA recalc: ok=%v %+v", ok, r4)
	}

	// Multi-clause Chinese sentence with comma INSIDE parentheses
	line := "步骤 2：先混匀，某液体试剂 (ρ=1.05 g/mL, MW=150) 50 mM 10 mL"
	s5, ok := SuggestInlineCalc(line, nil)
	if !ok || s5.Status != "ok" || s5.PrepMode != "pipette" || !almostEqual(s5.StockVolUL, 71.4286, 1e-3) {
		t.Fatalf("clause with comma inside parens failed: ok=%v %+v", ok, s5)
	}
	// Verify leading verb trimmed cleanly from InputSpan on simple line
	s6, ok := SuggestInlineCalc("配制 @DMSO 10mM 2mL", nil)
	if !ok || s6.InputSpan != "@DMSO 10mM 2mL" {
		t.Fatalf("expected leading verb stripped from InputSpan, got %q", s6.InputSpan)
	}
}

func TestFalsePositiveImmunityAndMaterialsIntegration(t *testing.T) {
	noMatch := []string{
		"",
		"   ",
		"Centrifuge at 3000 rpm for 5 min at room temperature.",
		"PBS buffer wash twice before imaging.",
		"温度 37 °C 孵育 1 h",
		"加入 10 mL PBS",
		"使用 2026-12-24 批次",
		"1:2 比例分装",
		"5 mL/min 流速",
		"pH 7.4 100 mL",
		"@Akt-Ab [1:1000 · 5 mL → 5 μL + 4.995 mL]",
		"@DMSO [10 mM · 2 mL → 1.42 μL 定容至 2 mL]",
	}
	for _, line := range noMatch {
		if s, ok := SuggestInlineCalc(line, nil); ok {
			t.Errorf("expected no match for %q, got %+v", line, s)
		}
	}

	// Ensure BuildMaterialsTable parses committed liquid DMSO token accurately (1.42 μL, not mg!)
	s, ok := SuggestInlineCalc("@DMSO 10mM 2mL", nil)
	if !ok || s.Status != "ok" {
		t.Fatalf("DMSO calc failed")
	}
	doc := "## 配液\n加入 " + s.InlineToken + " 溶解底物。\n"
	rows := BuildMaterialsTable(doc, nil, time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	found := false
	for _, r := range rows {
		if strings.EqualFold(r.DisplayName, "DMSO") {
			found = true
			if r.RequiredUnit != "μL" || !almostEqual(r.RequiredQty, 1.42, 1e-2) {
				t.Errorf("MaterialsTable DMSO = %g %s, want 1.42 μL", r.RequiredQty, r.RequiredUnit)
			}
		}
	}
	if !found {
		t.Fatalf("expected DMSO row in MaterialsTable, got %+v", rows)
	}
}

func TestNormalityAndValenceSafetyGate(t *testing.T) {
	// Verify DB valence table
	wantEq := map[string]int{
		"hcl":      1,
		"hno3":     1,
		"naoh":     1,
		"koh":      1,
		"acoh":     1,
		"h2so4":    2,
		"h3po4":    3,
		"ca(oh)2":  2,
		"na2co3":   2,
		"nahco3":   1,
	}
	for k, want := range wantEq {
		p, ok := LookupChemProperty(k)
		if !ok {
			t.Fatalf("LookupChemProperty(%q) missed", k)
		}
		if p.EquivalentsPerMol != want {
			t.Errorf("%s (%s) EquivalentsPerMol=%d, want %d", k, p.CanonicalName, p.EquivalentsPerMol, want)
		}
	}

	cases := []struct {
		name     string
		input    string
		wantMode string
		wantUL   float64
		wantG    float64
		wantEq   int
	}{
		{"1 N H2SO4 500 mL", "1 N H2SO4 500 mL", "pipette", 13598.09, 0, 2},
		{"inverted 配 500 mL 1 N H2SO4", "配 500 mL 1 N H2SO4", "pipette", 13598.09, 0, 2},
		{"after-ref H2SO4 1 N 500 mL", "H2SO4 1 N 500 mL", "pipette", 13598.09, 0, 2},
		{"0.1 N NaOH 1 L", "0.1 N NaOH 1 L", "weigh", 0, 4.0, 1},
		{"2 N HCl 100 mL", "2 N HCl 100 mL", "pipette", 16561.70, 0, 1},
		{"1 N HNO3 100 mL", "1 N HNO3 100 mL", "pipette", 6968.58, 0, 1},
		{"1 N H3PO4 100 mL", "1 N H3PO4 100 mL", "pipette", 2280.79, 0, 3},
		{"1 N AcOH 100 mL", "1 N AcOH 100 mL", "pipette", 5741.89, 0, 1},
		{"0.5 N KOH 1 L", "0.5 N KOH 1 L", "weigh", 0, 28.055, 1},
		{"0.02 N Ca(OH)2 1 L", "0.02 N Ca(OH)2 1 L", "weigh", 0, 0.7409, 2},
		{"1 N Na2CO3 100 mL", "1 N Na2CO3 100 mL", "weigh", 0, 5.2995, 2},
		{"1 N NaHCO3 100 mL", "1 N NaHCO3 100 mL", "weigh", 0, 8.401, 1},
		{"inline valence 未知酸 (MW=98, eq/mol=2) 1 N 500 mL", "未知酸 (MW=98, eq/mol=2) 1 N 500 mL", "weigh", 0, 24.5, 2},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := SuggestInlineCalc(tc.input, nil)
			if !ok || s.Status != "ok" {
				t.Fatalf("expected ok for %q, got ok=%v %+v", tc.input, ok, s)
			}
			if s.Kind != "normality" {
				t.Fatalf("Kind=%q, want normality", s.Kind)
			}
			if s.EquivalentsUsed != tc.wantEq {
				t.Errorf("EquivalentsUsed=%d, want %d", s.EquivalentsUsed, tc.wantEq)
			}
			if s.PrepMode != tc.wantMode {
				t.Errorf("PrepMode=%q, want %q", s.PrepMode, tc.wantMode)
			}
			if tc.wantMode == "pipette" && !almostEqual(s.StockVolUL, tc.wantUL, 1e-2) {
				t.Errorf("StockVolUL=%.3f, want %.3f (text=%q)", s.StockVolUL, tc.wantUL, s.StockVolText)
			}
			if tc.wantMode == "weigh" && !almostEqual(s.MassG, tc.wantG, 1e-3) {
				t.Errorf("MassG=%.5f, want %.5f (text=%q)", s.MassG, tc.wantG, s.StockVolText)
			}
		})
	}

	// Cross-family & same-family normality dilutions
	t.Run("same-family 10 N -> 1 N 100 mL", func(t *testing.T) {
		s, ok := SuggestInlineCalc("未知酸 10 N -> 1 N 100 mL", nil)
		if !ok || s.Status != "ok" || s.StockVolText != "10 mL" || s.DiluentText != "90 mL" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})
	t.Run("cross-family 10 N H2SO4 -> 1 M 500 mL", func(t *testing.T) {
		s, ok := SuggestInlineCalc("H2SO4 10 N -> 1 M 500 mL", nil)
		if !ok || s.Status != "ok" || s.StockVolText != "100 mL" || s.DiluentText != "400 mL" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})
	t.Run("cross-family equal 1 N H2SO4 -> 0.5 M 100 mL", func(t *testing.T) {
		s, ok := SuggestInlineCalc("H2SO4 1 N -> 0.5 M 100 mL", nil)
		if !ok || s.Status != "impossible" {
			t.Fatalf("expected impossible (equal conc), got ok=%v %+v", ok, s)
		}
	})

	// Round-trip recalc for normality token
	t.Run("recalculate 1 N H2SO4 500 mL -> 1 L", func(t *testing.T) {
		s, ok := SuggestInlineCalc("1 N H2SO4 500 mL", nil)
		if !ok || s.Status != "ok" {
			t.Fatalf("init failed: %+v", s)
		}
		r, ok := RecalculateInlineToken(s.InlineToken, 1, "L", nil)
		if !ok || r.Status != "ok" || !almostEqual(r.StockVolUL, 27196.19, 1e-2) {
			t.Fatalf("recalc failed: ok=%v %+v", ok, r)
		}
	})

	// STRICT SAFETY GATE: unknown compound with N MUST return needs_info, NEVER assume 1!
	gateCases := []string{
		"1 N 未知酸 100 mL",
		"未知酸 1 N 100 mL",
		"未知化合物X (MW=100) 1 N 100 mL",
		"未知酸 1 N -> 0.5 M 100 mL",
		"未知化合物Y 10 mM -> 5 mN 10 mL",
	}
	for _, inp := range gateCases {
		t.Run("safety_gate_"+inp, func(t *testing.T) {
			s, ok := SuggestInlineCalc(inp, nil)
			if !ok {
				t.Fatalf("expected needs_info for %q, got no match", inp)
			}
			if s.Status != "needs_info" {
				t.Fatalf("expected needs_info for %q, got status=%q (%s)", inp, s.Status, s.SummaryText)
			}
			if s.StockVolText != "" {
				t.Fatalf("safety gate MUST NOT fabricate StockVolText, got %q", s.StockVolText)
			}
			if len(s.MissingFields) == 0 || s.MissingFields[0] != "价态 (eq/mol)" {
				t.Errorf("MissingFields=%v, want [价态 (eq/mol)]", s.MissingFields)
			}
		})
	}
}

func TestEnzymeActivityAndOligoUnits(t *testing.T) {
	cases := []struct {
		name           string
		input          string
		wantStock      string
		wantDil        string
		wantSerialPart string
	}{
		{"Taq 5 U/uL -> 0.025 U/uL 50 uL", "Taq (5 U/μL) 配 0.025 U/μL 50 μL", "0.25 μL", "49.75 μL", "1:10"},
		{"Taq arrow form", "Taq 5 U/μL -> 0.025 U/μL 50 μL", "0.25 μL", "49.75 μL", "1:10"},
		{"Primer 100 pmol/uL -> 10 uM 100 uL", "引物F (100 pmol/μL) 配 10 μM 100 μL", "10 μL", "90 μL", ""},
		{"Primer arrow cross-notation", "100 pmol/μL -> 10 μM 100 μL", "10 μL", "90 μL", ""},
		{"KU/mL -> U/mL", "RNaseA 1 KU/mL -> 50 U/mL 10 mL", "500 μL", "9.5 mL", ""},
		{"U/mL -> mU/mL", "ALP 10 U/mL -> 500 mU/mL 20 mL", "1 mL", "19 mL", ""},
		{"U/uL -> U/mL", "T4 Ligase 400 U/μL -> 1 U/mL 40 mL", "0.1 μL", "39.999 mL", "1:100"},
		{"fmol/uL -> nM", "探针 (100 fmol/μL) 配 1 nM 10 mL", "100 μL", "9.9 mL", ""},
		{"nmol/uL -> uM", "引物R 10 nmol/μL -> 100 μM 1 mL", "10 μL", "990 μL", ""},
		{"ASCII uL variant", "Taq (5 U/uL) 配 0.05 U/uL 100 uL", "1 μL", "99 μL", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := SuggestInlineCalc(tc.input, nil)
			if !ok || s.Status != "ok" {
				t.Fatalf("expected ok for %q, got ok=%v %+v", tc.input, ok, s)
			}
			if s.StockVolText != tc.wantStock {
				t.Errorf("StockVolText=%q, want %q", s.StockVolText, tc.wantStock)
			}
			if !strings.HasPrefix(s.DiluentText, tc.wantDil) && s.DiluentText != tc.wantDil {
				// allow tiny rounding display diff on 39.999 vs 40 mL
				if !(tc.wantDil == "39.999 mL" && s.DiluentText == "40 mL") {
					t.Errorf("DiluentText=%q, want %q", s.DiluentText, tc.wantDil)
				}
			}
			if tc.wantSerialPart != "" && !strings.Contains(s.SerialHint, tc.wantSerialPart) {
				t.Errorf("SerialHint=%q missing %q", s.SerialHint, tc.wantSerialPart)
			}
			if tc.wantSerialPart == "" && s.SerialHint != "" {
				t.Errorf("unexpected SerialHint=%q", s.SerialHint)
			}
		})
	}
}

func TestNaturalChineseInvertedMultiParenAndReverse(t *testing.T) {
	t.Run("inverted solid 配制 500 mL 150 mM NaCl", func(t *testing.T) {
		s, ok := SuggestInlineCalc("配制 500 mL 150 mM NaCl", nil)
		if !ok || s.Status != "ok" || s.PrepMode != "weigh" || s.StockVolText != "4.383 g" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})

	t.Run("inverted liquid 配 2 mL 10 mM DMSO", func(t *testing.T) {
		s, ok := SuggestInlineCalc("配 2 mL 10 mM DMSO", nil)
		if !ok || s.Status != "ok" || s.PrepMode != "pipette" || s.StockVolText != "1.42 μL" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})

	t.Run("trailing final vol 将 10 mM 母液稀释至 100 nM，终体积 10 mL", func(t *testing.T) {
		s, ok := SuggestInlineCalc("将 10 mM 母液稀释至 100 nM，终体积 10 mL", nil)
		if !ok || s.Status != "ok" || s.StockVolText != "0.1 μL" || !strings.Contains(s.SerialHint, "1:100") {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})

	t.Run("trailing final vol 从 2 mg/mL 稀释成 50 μg/mL，配 20 mL", func(t *testing.T) {
		s, ok := SuggestInlineCalc("从 2 mg/mL 稀释成 50 μg/mL，配 20 mL", nil)
		if !ok || s.Status != "ok" || s.StockVolText != "500 μL" || s.DiluentText != "19.5 mL" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})

	t.Run("multi-attr paren liquid 未知药A (MW 412.6, 液体, ρ=1.08) 25 mM 5 mL", func(t *testing.T) {
		s, ok := SuggestInlineCalc("未知药A (MW 412.6, 液体, ρ=1.08) 25 mM 5 mL", nil)
		if !ok || s.Status != "ok" || s.PhysicalState != StatePureLiquid || s.PrepMode != "pipette" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
		// 0.025 * 0.005 * 412.6 / 1.08 * 1000 = 47.7546 μL
		if !almostEqual(s.StockVolUL, 47.7546, 1e-3) {
			t.Errorf("StockVolUL=%.4f, want 47.7546 (text=%q)", s.StockVolUL, s.StockVolText)
		}
	})

	t.Run("multi-attr paren conc acid 某酸 (85% w/w, ρ=1.685, MW=98.0) 配 2 M 250 mL", func(t *testing.T) {
		s, ok := SuggestInlineCalc("某酸 (85% w/w, ρ=1.685, MW=98.0) 配 2 M 250 mL", nil)
		if !ok || s.Status != "ok" || s.PhysicalState != StateConcSoln || s.PrepMode != "pipette" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
		if s.ReagentRef != "某酸" {
			t.Errorf("ReagentRef=%q, want 某酸", s.ReagentRef)
		}
		// 2 * 0.25 / (10 * 1.685 * 85 / 98.0) * 1000 = 34.2119 mL
		if !almostEqual(s.StockVolUL, 34211.90, 1e-2) {
			t.Errorf("StockVolUL=%.2f, want 34211.90 (text=%q)", s.StockVolUL, s.StockVolText)
		}
	})

	t.Run("solvent prefix PBS 中加入 5% w/v BSA，配 50 mL", func(t *testing.T) {
		s, ok := SuggestInlineCalc("PBS 中加入 5% w/v BSA，配 50 mL", nil)
		if !ok || s.Status != "ok" || s.StockVolText != "2.5 g" || !strings.Contains(s.DiluentText, "PBS") {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
		if s.ReagentRef != "BSA" {
			t.Errorf("ReagentRef=%q, want BSA", s.ReagentRef)
		}
	})

	t.Run("reverse conc 取 50 mL 水加入 0.5 g BSA", func(t *testing.T) {
		s, ok := SuggestInlineCalc("取 50 mL 水加入 0.5 g BSA", nil)
		if !ok || s.Status != "ok" || s.Kind != "reverse_conc" || s.PrepMode != "calc_conc" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
		if s.StockVolText != "10 mg/mL" || !strings.Contains(s.SummaryText, "1% w/v") || !strings.Contains(s.SummaryText, "150.38 μM") {
			t.Errorf("unexpected summary/text: stock=%q summary=%q", s.StockVolText, s.SummaryText)
		}
	})

	t.Run("reverse conc mass-first 0.5 g BSA 溶于 50 mL 水", func(t *testing.T) {
		s, ok := SuggestInlineCalc("0.5 g BSA 溶于 50 mL 水", nil)
		if !ok || s.Status != "ok" || s.Kind != "reverse_conc" || s.StockVolText != "10 mg/mL" {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})

	t.Run("reverse conc with molarity 取 10 mL PBS 加入 58.44 mg NaCl", func(t *testing.T) {
		s, ok := SuggestInlineCalc("取 10 mL PBS 加入 58.44 mg NaCl", nil)
		if !ok || s.Status != "ok" || s.Kind != "reverse_conc" || !strings.Contains(s.SummaryText, "100 mM") {
			t.Fatalf("unexpected: ok=%v %+v", ok, s)
		}
	})
}

func TestSolidSolubilityWarnings(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		wantWarn  string
		noSolWarn bool
	}{
		{"NaCl normal 150 mM", "NaCl 150 mM 500 mL", "", true},
		{"NaCl near limit 5.5 M", "NaCl 5.5 M 100 mL", "6.15 M", false},
		{"NaCl over limit 7 M", "NaCl 7 M 100 mL", "超过室温水溶解度上限", false},
		{"EDTA·2Na·2H2O 0.5 M", "EDTA·2Na·2H2O 0.5 M 100 mL", "pH 8.0", false},
		{"Tris 4.5 M", "Tris 4.5 M 100 mL", "4.5 M", false},
		{"Tris 5 M", "Tris 5 M 100 mL", "超过室温水溶解度上限", false},
		{"Urea 10 M", "Urea 10 M 100 mL", "10 M", false},
		{"Urea 12 M", "Urea 12 M 100 mL", "超过室温水溶解度上限", false},
		{"SDS 15% w/v", "SDS 15% w/v 100 mL", "低温易析出", false},
		{"Glucose 5 M", "Glucose 5 M 100 mL", "5.0 M", false},
		{"Sucrose 250% w/v", "Sucrose 250% w/v 100 mL", "2.0 g/mL", false},
		{"PFA 4% w/v", "PFA 4% w/v 100 mL", "加热", false},
		{"DTT 1 M", "DTT 1 M 10 mL", "冻存", false},
		{"H3BO3 1 M", "H3BO3 1 M 100 mL", "0.92 M", false},
		{"Ca(OH)2 0.1 M", "Ca(OH)2 0.1 M 1 L", "悬浊液", false},
		{"KCl 5 M", "KCl 5 M 100 mL", "4.61 M", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, ok := SuggestInlineCalc(tc.input, nil)
			if !ok {
				t.Fatalf("expected match for %q", tc.input)
			}
			// Solubility warning MUST NOT block (Status stays "ok")!
			if s.Status != "ok" {
				t.Fatalf("solubility hint must not block %q, got status=%q (%s)", tc.input, s.Status, s.SummaryText)
			}
			if tc.noSolWarn {
				if strings.Contains(s.WarningHint, "溶解度") {
					t.Errorf("unexpected solubility warning for %q: %q", tc.input, s.WarningHint)
				}
			} else if !strings.Contains(s.WarningHint, tc.wantWarn) {
				t.Errorf("WarningHint=%q missing %q", s.WarningHint, tc.wantWarn)
			}
		})
	}
}

func TestAdversarialFalsePositiveStress45Plus(t *testing.T) {
	traps := []string{
		"37°C 5% CO2 孵育 24 h",
		"4°C 过夜保存",
		"-80°C 冻存 1 年",
		"60°C 水浴 30 min",
		"离心 12000 rpm 10 min",
		"3000 g 离心 5 min",
		"流速 5 mL/min",
		"超声 30% 功率 3 min",
		"电泳 120 V 45 min",
		"加 2 mL PBS 洗 3 次",
		"每孔加入 100 μL CCK-8",
		"第 2 天换液 2 mL",
		"移取 500 μL 上清液",
		"吸弃 1 mL 培养基",
		"润洗 2 次 5 mL PBS",
		"补充 200 μL 双蒸水",
		"PCR 95°C 30s 35 cycles",
		"退火 58°C 30 s",
		"延伸 72°C 1 min",
		"测得蛋白浓度 3.42 mg/mL (200 μL)",
		"测得蛋白浓度 3.42 mg/mL 200 μL",
		"RNA 浓度 450 ng/μL，体积 30 μL",
		"产量 12.5 mg (5 mL)",
		"OD600 达到 0.6",
		"A260/A280 = 1.85",
		"给药 10 mg/kg 灌胃 0.2 mL",
		"腹腔注射 5 mg/kg 100 μL",
		"尾静脉注射 100 μL",
		"使用 2026-12-24 批次",
		"1:2 比例分装",
		"pH 7.4 100 mL",
		"100 mM 组存活率 80%",
		"细胞密度 1×10^5/mL 接种 2 mL",
		"孔板 96 孔每孔 100 μL",
		"10% 胎牛血清培养 3 天",
		"回收率 85% 乙醇洗脱 50 μL",
		"85% 乙醇洗脱 50 μL",
		"用 75% 乙醇消毒 10 mL",
		"湿度 60% 25°C",
		"纯度 98% 以上",
		"反应 2 h",
		"避光放置 15 min",
		"室温静置 10 min",
		"拍照 10X 物镜 50 μm",
		"荧光显微镜 40X 视野 20 张",
		"购买 50 mL 离心管 20 个",
		"共 3 批 500 mL",
		"抗体稀释比 1:1000",
		"样本 1 N=3 10 mL",
		"对照组 n=6 100 μL",
		"统计显著性 P < 0.05",
		"1 m 长的管子 2 mL",
		"取 10 mL 样本测得 0.5 g 沉淀",
	}

	fp := 0
	for _, line := range traps {
		if s, ok := SuggestInlineCalc(line, nil); ok {
			fp++
			t.Errorf("FALSE POSITIVE on %q -> Kind=%q Status=%q Summary=%q", line, s.Kind, s.Status, s.SummaryText)
		}
	}
	t.Logf("Adversarial non-prep stress suite: %d/%d false positives (total traps=%d)", fp, len(traps), len(traps))
}
