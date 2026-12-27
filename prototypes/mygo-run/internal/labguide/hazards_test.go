package labguide

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// bruteForceScanFatalSafetyRules is the unoptimized reference implementation used
// to prove 100% behavioral equivalence with the pre-filtered ScanFatalSafetyRules.
func bruteForceScanFatalSafetyRules(docSource string) []FatalOrderAlert {
	if strings.TrimSpace(docSource) == "" {
		return nil
	}
	lines := strings.Split(docSource, "\n")
	inFence := false
	var alerts []FatalOrderAlert
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence || trimmed == "" {
			continue
		}
		negated := reNegationCue.MatchString(trimmed)
		for _, rule := range fatalRules {
			if rule.negate && negated {
				continue
			}
			if rule.re.MatchString(trimmed) {
				alerts = append(alerts, FatalOrderAlert{
					RuleID:  rule.id,
					LineNum: i + 1,
					Title:   rule.title,
					Detail:  rule.detail,
				})
			}
		}
	}
	return alerts
}

func build2000LineLabDoc(withHazard bool) string {
	var b strings.Builder
	b.WriteString("---\ntitle: Mega2000 Benchmark\ndate: 2026-12-27\n---\n\n")
	for i := 1; i <= 2000; i++ {
		if withHazard && i == 1000 {
			b.WriteString("- 把去离子水直接倒入浓硫酸并摇匀。\n")
			continue
		}
		if i%50 == 0 {
			fmt.Fprintf(&b, "## Step %d 细胞培养与 PBS 洗涤\n", i/50)
			continue
		}
		fmt.Fprintf(&b, "- Line %04d: Incubate HUVEC cells in DMEM + 10%% FBS at 37C for 30 min, wash twice with PBS (pH 7.4), record OD450 = 0.%03d.\n", i, i%999)
	}
	return b.String()
}

func TestScanFatalSafetyRulesEquivalenceAndPerf2000Lines(t *testing.T) {
	// 1. Equivalence across mixed dangerous, safe, negated, uppercase, and fenced lines.
	corpus := strings.Join([]string{
		"正常使用 PBS 缓冲液洗涤细胞。",
		"POUR DI WATER INTO CONC. H2SO4",
		"切勿将水倒入浓硫酸",
		"Never add water to concentrated sulfuric acid.",
		"将84消毒液与盐酸混合清洗台面",
		"Mix BLEACH with HCl immediately",
		"将叠氮化钠废液倒入铜管下水道",
		"将乙醚放在烘箱烘干",
		"TIGHTLY CAP GLASS BOTTLE IN AUTOCLAVE",
		"从LN2取出的冻存管未松盖直接水浴解冻",
		"Perchloric acid heated with ethanol",
		"用玻璃烧杯盛装HF溶液",
		"Directly rinse Sodium Metal with water",
		"Piranha solution mixed with acetone",
		"TRIzol heated in microwave",
		"Evaporate THF to dryness",
		"Liquid nitrogen dewar hermetic seal",
		"将密封瓶放入微波炉加热",
		"Mix fuming nitric with glycerol",
		"Add HCl to KCN solution",
		"Dry ice tightly cap in bottle",
		"Run centrifuge unbalanced with single tube",
		"Autoclave chloroform waste",
		"UV lamp stared at unprotected",
		"```asterlab",
		"note: 把水倒入浓硫酸",
		"```",
	}, "\n")

	got := ScanFatalSafetyRules(corpus)
	want := bruteForceScanFatalSafetyRules(corpus)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ScanFatalSafetyRules mismatch vs reference:\ngot  = %+v\nwant = %+v", got, want)
	}
	if len(got) < 18 {
		t.Fatalf("expected >= 18 alerts across full rule corpus, got %d: %+v", len(got), got)
	}

	// 2. Performance gate on 2000-line document (< 5ms per scan, both clean and with hazard).
	for _, tc := range []struct {
		name       string
		withHazard bool
		wantAlerts int
	}{
		{"clean_2000", false, 0},
		{"hazard_2000", true, 1},
	} {
		doc := build2000LineLabDoc(tc.withHazard)
		// Warm up once then measure 10 runs average and worst-case.
		_ = ScanFatalSafetyRules(doc)
		const runs = 10
		start := time.Now()
		var last []FatalOrderAlert
		for i := 0; i < runs; i++ {
			last = ScanFatalSafetyRules(doc)
		}
		avg := time.Since(start) / runs
		if len(last) != tc.wantAlerts {
			t.Fatalf("%s: got %d alerts, want %d", tc.name, len(last), tc.wantAlerts)
		}
		if avg >= 5*time.Millisecond {
			t.Fatalf("%s: ScanFatalSafetyRules avg=%v exceeded 5ms budget", tc.name, avg)
		}
		t.Logf("%s: ScanFatalSafetyRules avg=%v (budget < 5ms)", tc.name, avg)
	}
}

func BenchmarkScanFatalSafetyRules_2000Lines_BaselineBruteForce(b *testing.B) {
	doc := build2000LineLabDoc(false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = bruteForceScanFatalSafetyRules(doc)
	}
}

func BenchmarkScanFatalSafetyRules_2000Lines_Clean(b *testing.B) {
	doc := build2000LineLabDoc(false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ScanFatalSafetyRules(doc)
	}
}

func BenchmarkScanFatalSafetyRules_2000Lines_WithHazard(b *testing.B) {
	doc := build2000LineLabDoc(true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ScanFatalSafetyRules(doc)
	}
}
