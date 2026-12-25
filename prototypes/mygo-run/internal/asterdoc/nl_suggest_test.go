package asterdoc

import (
	"encoding/json"
	"testing"
)

func TestAnalyzeLabSentenceExtractsSchemaValidModules(t *testing.T) {
	cases := []struct {
		text     string
		wantKind string
		wantMode string
		wantMods int
	}{
		// Active 6 core NL component targets in v2.0.0 (timer.stopwatch, calculator.dilution,
		// calculator.weighing, and attachment.grid were intentionally pruned in favor of the
		// deterministic inline chemistry engine and Lab Gallery).
		{"80°C 水浴 5 min 与冰上 10 min 交替 3 轮至澄清", "timer", "cycle", 1},
		{"37°C 培养箱孵育 30 min 使其充分聚合成胶", "timer", "countdown", 1},
		{"4°C 完全培养基浸泡平衡至少 2 小时（可并行处理其他实验）", "timer", "window", 1},
		{"24 孔板预混液（多配 15% 余量）：每孔 2x Mix 10 uL、引物 1.6 uL", "calculator", "mastermix", 1},
		{"实测 HUVEC 悬液密度 5e5 cells/mL，每孔接种 5e4 细胞（500 uL/孔），共 14 孔", "calculator", "seeding", 1},
		{"12 孔板，3% / 5% / 7% GelMA 各 3 个技术复孔，第 4 列加无菌 PBS 作空白对照", "plate_group", "", 2},
	}
	for _, tc := range cases {
		sug := AnalyzeLabSentence(nil, tc.text, nil)
		if sug == nil {
			t.Fatalf("expected suggestion for %q, got nil", tc.text)
		}
		if sug.Kind != tc.wantKind || sug.Mode != tc.wantMode || len(sug.Modules) != tc.wantMods {
			t.Fatalf("for %q: got kind=%q mode=%q mods=%d, want %q/%q/%d",
				tc.text, sug.Kind, sug.Mode, len(sug.Modules), tc.wantKind, tc.wantMode, tc.wantMods)
		}
	}

	// Hard negatives must return nil
	negs := []string{
		"用无菌 PBS 轻柔清洗细胞 2 遍后吸弃上清",
		"用 1 mL 移液枪轻柔吹打混匀 3 次，注意避免产生气泡",
		"剩余 GelMA 冻干粉避光密封保存于 -20°C 冰箱",
		"评估 GelMA 浓度梯度对 HUVEC 体外成管的影响",
		"本批次细胞传代至 P5，汇合度约 85%，状态良好",
		"复核上次实验中 5% GelMA 组管腔长度偏高的原因",
	}
	for _, n := range negs {
		if sug := AnalyzeLabSentence(nil, n, nil); sug != nil {
			t.Fatalf("expected nil for hard negative %q, got %+v", n, sug)
		}
	}
}

func TestExpandCompactSlotSchemasRoundTrip(t *testing.T) {
	reg, err := LoadNLSchemaRegistry()
	if err != nil {
		t.Fatalf("LoadNLSchemaRegistry failed: %v", err)
	}
	allowedAtoms := map[string]bool{}
	for _, a := range reg.AtomicSlotTypes {
		allowedAtoms[a] = true
	}
	if len(allowedAtoms) != 5 {
		t.Fatalf("expected exactly 5 closed atomic slot primitives, got %v", reg.AtomicSlotTypes)
	}
	schemas := NLComponentSchemas()
	if len(schemas) != 10 {
		t.Fatalf("expected 10 compact component input schemas, got %d", len(schemas))
	}
	// Verify ALL 10 targets obey the 4 Ironclad Principles & round-trip cleanly into valid AsterML v2 modules
	for _, sc := range schemas {
		if sc.ID == "" || sc.WhenToSuggest == "" || sc.WhenNotToSuggest == "" {
			t.Fatalf("schema %+v missing required Trigger Descriptor fields", sc)
		}
		for _, f := range sc.Fields {
			if !allowedAtoms[f.Type] {
				t.Fatalf("schema %s field %s uses non-atomic type %q (allowed: %v)", sc.ID, f.Key, f.Type, reg.AtomicSlotTypes)
			}
		}
		var slots map[string]any
		if err := json.Unmarshal([]byte(sc.ExampleJSON), &slots); err != nil {
			t.Fatalf("schema %s example JSON invalid: %v", sc.ID, err)
		}
		sug, err := ExpandCompactSlot(nil, sc.Kind, sc.Mode, slots)
		if err != nil {
			t.Fatalf("ExpandCompactSlot(%s) failed: %v", sc.ID, err)
		}
		if len(sug.Modules) == 0 {
			t.Fatalf("ExpandCompactSlot(%s) produced 0 modules", sc.ID)
		}
	}
}

func TestMissingParameterFallback(t *testing.T) {
	// 1. Cycle timer (active v2.0.0 core target) missing phase durations
	sugC := AnalyzeLabSentence(nil, "水浴与冰上交替循环 4 轮加速溶解", nil)
	if sugC == nil || sugC.Kind != "timer" || sugC.Mode != "cycle" {
		t.Fatalf("expected cycle timer fallback suggestion, got %+v", sugC)
	}
	if len(sugC.MissingSlots) == 0 {
		t.Fatalf("expected missing phase durations recorded, got %v", sugC.MissingSlots)
	}

	// 2. Direct deterministic dilution/weighing compiler fallback (used when invoked explicitly
	// without the pruned ONNX calculator.dilution / calculator.weighing route heads).
	sugD := buildValidatedSuggestion(nil, ScientificLineContext{}, false, "将 VEGF 母液稀释至 50 ng/mL 工作液", "calculator", "dilution", 0.9, 0.9, "direct")
	if sugD == nil || len(sugD.MissingSlots) != 2 {
		t.Fatalf("expected direct dilution compiler 2 missing slots (C1, V2), got %+v", sugD)
	}
	if !sugD.Params[0].IsDefault || sugD.Params[1].IsDefault || !sugD.Params[2].IsDefault {
		t.Fatalf("expected C1 & V2 marked IsDefault=true and C2=false, got %+v", sugD.Params)
	}
}

func TestMultiReagentMixRecipeSuggestion(t *testing.T) {
	line := "• VL3 联用药液 (1 mL)：10 µL Van 母液 (10 mg/mL) + 20 µL Lys 母液 (100 mg/mL) + 970 µL PBS → 单片加样 10 µL 含 Van 1 µg + Lys 20 µg。"
	sug := AnalyzeLabSentence(nil, line, nil)
	if sug == nil || sug.Kind != "calculator" || sug.Mode != "mix_recipe" {
		t.Fatalf("expected mix_recipe calculator suggestion for VL3 recipe, got %+v", sug)
	}
	if len(sug.Modules) != 1 {
		t.Fatalf("expected 1 calculator module, got %d", len(sug.Modules))
	}
	res := EvalCalculator(nil, sug.Modules[0])
	if res.Err != nil {
		t.Fatalf("EvalCalculator failed: %v", res.Err)
	}
	if len(res.Rows) != 5 {
		t.Fatalf("expected 2 inputs + 3 formula rows, got %d", len(res.Rows))
	}
	if res.Rows[2].Amount != 10 || res.Rows[3].Amount != 20 || res.Rows[4].Amount != 970 {
		t.Fatalf("unexpected recipe amounts: %.2f, %.2f, %.2f", res.Rows[2].Amount, res.Rows[3].Amount, res.Rows[4].Amount)
	}
}
