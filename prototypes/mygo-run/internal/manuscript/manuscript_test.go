package manuscript

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/asterviz"
	"asterlab-mygo-prototype/internal/theme"
)

const biofilmAsterML = `---
id: exp-007
project: biofilm
title: Biofilm assay
subtitle: 材料处理与生物膜双支路评价（CV 定量 + CLSM 共聚焦）
---

# Biofilm assay

` + "```asterlab" + `
kind: group_table
id: grp-1
schema: 1
title: 实验分组
rows:
  - id: hama
    name: HAMA
    role: control
    condition: 载体对照
    independent_n: 3
    technical_repeats: 3
  - id: van
    name: Van
    role: treatment
    condition: 单药
    independent_n: 3
    technical_repeats: 3
  - id: lys
    name: Lys
    role: treatment
    condition: 单药
    independent_n: 3
    technical_repeats: 3
  - id: vl
    name: Van + Lys
    role: synergy
    condition: 联合处理组
    independent_n: 3
    technical_repeats: 3
` + "```" + `

#@ 样本制备 {#prep}
- [ ] 制备对数期金黄色葡萄球菌悬液（OD600 = 0.1 AU）
- [ ] 分配至 96 孔板（100 µL/孔）与共聚焦玻底皿
- 于 37 °C 接种 100 µL 菌液，静置成膜 ⏱ 48 h

> n = 3 独立重复；CV 每组 4 孔为技术复孔均值，不计入独立样本量。

` + "```asterlab" + `
kind: plate
id: plate-cv
schema: 1
title: A · CV 96 孔板（B2–E5）
format: 96
topology: plate
rows: 8
columns: 12
groups:
  hama: [B2, B3, B4, B5]
  van: [C2, C3, C4, C5]
  lys: [D2, D3, D4, D5]
  vl: [E2, E3, E4, E5]
` + "```" + `

#@ 配液与处理 {#treat}
- 按实验条件核对各组浸提工作液（单组总配 = 4.32 mL，含 10% 余量），避光作用 ⏱ 8 h

> +2 h 执行偏差：下游染色与成像窗口已同步顺延。

` + "```asterlab" + `
kind: calculator
id: calc-dil
schema: 1
title: 各组工作液配方
mode: formula
rows:
  - key: vol_hama
    label: 空白凝胶浸提液
    value: 4.32
    unit: mL
  - key: vol_van
    label: Van 20 µg/mL 母液
    value: 21.6
    unit: µL
  - key: vol_lys
    label: Lys 50 µg/mL 母液
    value: 43.2
    unit: µL
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-cv
schema: 1
title: A · CV · OD590
columns:
  - key: group
    label: 分组
    value_kind: text
  - key: value
    label: OD590
    value_kind: number
    unit: AU
rows:
  - group: hama
    value: 0.858
    unit: AU
  - group: van
    value: 0.422
    unit: AU
  - group: lys
    value: 0.577
    unit: AU
  - group: vl
    value: 0.203
    unit: AU
` + "```" + `

![[clsm_hama.png]]{group=hama aspect=square live=4 dead=1 note="18.4 µm"}
![[clsm_van.png]]{group=van aspect=wide live=2 dead=2 note="10.2 µm"}
![[clsm_lys.png]]{group=lys aspect=square live=3 dead=2 note="13.1 µm"}
![[clsm_vl.png]]{group=vl aspect=tall live=1 dead=4 note="4.6 µm"}

## 结论

联合处理组（Van + Lys）在 CV 定量（0.203）与 CLSM 膜厚度（4.6 µm）均呈显著下降趋势（是否协同需另行 CI 检验）。
`

const cck8AsterML = `---
id: exp-012
project: viability
title: CCK-8 细胞增殖时间序列
subtitle: L929 成纤维细胞跨 24 h / 48 h / 72 h 增殖活性与形态追踪
---

#@ 细胞接种与分时点检测 {#seed}
- [ ] 每孔接种 100 µL L929 细胞悬液
- [ ] 各时间点前 2 h 加入 10 µL CCK-8 试剂
- 酶标仪 450 nm 测定吸光度 ⏱ 2 h

` + "```asterlab" + `
kind: data_table
id: dt-cck8
schema: 1
title: A · OD450 增殖活性
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: value
    label: OD450
    value_kind: number
    unit: AU
rows:
  - timepoint: 24 h
    value: 0.412
    unit: AU
  - timepoint: 48 h
    value: 0.745
    unit: AU
  - timepoint: 72 h
    value: 0.962
    unit: AU
` + "```" + `

![[cck8_24h.png]]{t="24 h" aspect=square live=1 note="35% 汇合"}
![[cck8_48h.png]]{t="48 h" aspect=square live=3 note="68% 汇合"}
![[cck8_72h.png]]{t="72 h" aspect=square live=4 note="92% 汇合"}
`

const westernBlotAsterML = `---
id: exp-019
project: signaling
title: Western Blot · p-AKT / GAPDH
subtitle: 巨噬细胞炎症刺激及候选小分子抑制后的 AKT 磷酸化水平
---

#@ 蛋白定量与电泳转膜 {#wb}
- [ ] BCA 测定浓度并配平至 2.0 µg/µL
- [ ] 10% SDS-PAGE 恒压 120 V 电泳 75 min
- 每泳道上样 20 µg（= 10.0 µL），一抗 4 °C 孵育过夜

> 曝光控制：内参 GAPDH 与目的条带同膜显影，避免跨膜归一化误差。

` + "```asterlab" + `
kind: group
id: g-wb
schema: 1
name: WB Lanes
` + "```" + `

` + "```asterlab" + `
kind: sample
id: smp-ctrl
schema: 1
sample_id: Lane 1 · Ctrl
group_ref: g-wb
amount: {value: 10, unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: sample
id: smp-lps
schema: 1
sample_id: Lane 2 · LPS
group_ref: g-wb
amount: {value: 10, unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: sample
id: smp-lpsa
schema: 1
sample_id: Lane 3 · +A
group_ref: g-wb
amount: {value: 10, unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: sample
id: smp-lpsb
schema: 1
sample_id: Lane 4 · +B
group_ref: g-wb
amount: {value: 10, unit: uL}
` + "```" + `

![[wb_ctrl.png]]{sample="Lane 1 · Ctrl" aspect=wide band=1 note="60 / 37 kDa"}
![[wb_lps.png]]{sample="Lane 2 · LPS" aspect=wide band=4 note="60 / 37 kDa"}
![[wb_lpsa.png]]{sample="Lane 3 · +A" aspect=wide band=3 note="60 / 37 kDa"}
![[wb_lpsb.png]]{sample="Lane 4 · +B" aspect=wide band=2 note="60 / 37 kDa"}

` + "```asterlab" + `
kind: data_table
id: dt-wb
schema: 1
title: B · 归一化灰度比值 (p-AKT / GAPDH)
columns:
  - key: sample
    label: 泳道
    value_kind: text
  - key: value
    label: 灰度比值
    value_kind: number
rows:
  - sample: Lane 1 · Ctrl
    value: 0.24
  - sample: Lane 2 · LPS
    value: 0.94
  - sample: Lane 3 · +A
    value: 0.62
  - sample: Lane 4 · +B
    value: 0.36
` + "```" + `
`

const linearSOPAsterML = `---
id: sop-buf-01
project: reagent
title: 1× PBS 缓冲液配制（500 mL）
subtitle: 无分组、无孔板的常规线性实验 SOP —— 语义编排引擎自动回退至清爽连续手稿
---

#@ 母液量取与定容 {#dil}
- [ ] 向无菌蓝盖瓶加入超纯水 450 mL
- [ ] 移液加入 10× PBS 母液 50 mL 并磁力搅拌 5 min
- 目标终体积 500 mL，需量取 10× PBS 母液 = 50.0 mL

#@ pH 校核与湿热灭菌 {#auto}
- [ ] 三点校准 pH 计复测至 7.35–7.45
- 于 121 °C 湿热灭菌 ⏱ 20 min 后冷却拧紧瓶盖

> 安全提示：高压灭菌前须将蓝盖旋松半圈。

## 结论

若用于原代细胞洗涤，灭菌冷却后建议经 0.22 µm 滤膜分装至 50 mL 离心管保存。
`

func parseDocAndGraph(t *testing.T, src string) (*asterdoc.Document, *asterdoc.SciGraph) {
	t.Helper()
	doc, err := asterdoc.Parse(src)
	if err != nil {
		t.Fatalf("asterdoc.Parse failed: %v", err)
	}
	graph := asterdoc.BuildSciGraph(doc)
	return doc, graph
}

func TestComposeAllFourExperimentArchetypes(t *testing.T) {
	cases := []struct {
		name     string
		src      string
		wantAxis AlignmentAxis
		wantBand BandKind
	}{
		{"biofilm_group", biofilmAsterML, AxisGroup, BandAlignedResults},
		{"cck8_timepoint", cck8AsterML, AxisTimepoint, BandAlignedResults},
		{"wb_sample", westernBlotAsterML, AxisSample, BandAlignedResults},
		{"linear_sop", linearSOPAsterML, AxisNone, BandLinearProse},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, graph := parseDocAndGraph(t, tc.src)
			md := Compose(doc, graph)
			if md.AlignAxis != tc.wantAxis {
				t.Fatalf("AlignAxis = %q, want %q", md.AlignAxis, tc.wantAxis)
			}
			if md.RegionCount > 2 {
				t.Fatalf("RegionCount = %d, must be <= 2", md.RegionCount)
			}
			found := false
			for _, b := range md.Bands {
				if b.Kind == tc.wantBand {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected band %q in %+v", tc.wantBand, md.Bands)
			}
		})
	}
}

func TestSciAndEngineeringChecksSection7(t *testing.T) {
	doc, graph := parseDocAndGraph(t, biofilmAsterML)
	md := Compose(doc, graph)

	// Check 1: Bio-rep (n = 3) vs tech-rep (4 wells/group) mapping explicit and unambiguous
	if !strings.Contains(md.DesignFootnote, "n = 3") || !strings.Contains(md.DesignFootnote, "4 孔技术复孔") {
		t.Fatalf("expected explicit bio-rep vs tech-rep mapping in DesignFootnote, got %q", md.DesignFootnote)
	}

	// Check 2: Neutral scientific wording ("联合处理组", never "协同组")
	for _, item := range md.AxisItems {
		if strings.Contains(item.Sublabel, "协同组") {
			t.Fatalf("non-neutral synergy label leaked: %q", item.Sublabel)
		}
	}
	if !strings.Contains(md.Conclusion, "联合处理组") {
		t.Fatalf("expected neutral '联合处理组' in conclusion, got %q", md.Conclusion)
	}

	// Check 3: Mixed aspect-ratio & multi-resolution image stability
	hasSquare, hasWide, hasTall := false, false, false
	for _, p := range md.AlignedPanels {
		if p.Kind == "image_series" {
			for _, c := range p.Cells {
				switch c.Aspect {
				case "square":
					hasSquare = true
				case "wide":
					hasWide = true
				case "tall":
					hasTall = true
				}
			}
		}
	}
	if !hasSquare || !hasWide || !hasTall {
		t.Fatalf("expected mixed aspect ratios square/wide/tall, got %v/%v/%v", hasSquare, hasWide, hasTall)
	}

	// Check 4: Content equivalence across composed view
	if len(md.Steps) != 2 || md.Steps[0].Number != "01" || md.Steps[1].Number != "02" {
		t.Fatalf("expected 2 numbered steps 01/02, got %+v", md.Steps)
	}
	if len(md.Steps[0].MarginNotes) == 0 || len(md.Steps[1].MarginNotes) == 0 {
		t.Fatalf("expected margin notes preserved on both steps")
	}

	// Check 5: Operate overlay open/close preserves reading scroll position
	st := NewState(doc, graph)
	st.Focus.ScrollOffset.Set(320)
	st.Focus.OpenOperate("plate-cv")
	if st.Focus.OperateModule.Peek() != "plate-cv" {
		t.Fatalf("expected OperateModule=plate-cv")
	}
	st.Focus.CloseOperate()
	if st.Focus.OperateModule.Peek() != "" {
		t.Fatalf("expected OperateModule cleared on close")
	}
	if st.Focus.ScrollOffset.Peek() != 320 {
		t.Fatalf("ScrollOffset mutated by Operate open/close: got %v, want 320", st.Focus.ScrollOffset.Peek())
	}

	// Check 6: ContextLens zero-reflow & SharedCondition vs ExactObjectRef redline
	if st.Focus.CanPropagateExclusion(EdgeSharedCondition) {
		t.Fatalf("SharedCondition MUST NOT propagate outlier exclusion")
	}
	if !st.Focus.CanPropagateExclusion(EdgeExactObjectRef) {
		t.Fatalf("ExactObjectRef MUST allow outlier exclusion")
	}
	if got := ResolveContextLens(md, st.Focus); got != LensNone {
		t.Fatalf("unfocused ContextLens should be LensNone, got %q", got)
	}

	// Measure title rect before and after activating Focus + ContextLens to prove zero reflow
	measureTitleRect := func(focusID string) (float32, float32) {
		st.Focus.Focus.Set(focusID)
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.SetTheme(theme.LightTheme())
			View(st)
		}, 1360, 900)
		tt.Frame()
		b, ok := tt.Find("Biofilm assay")
		if !ok {
			t.Fatalf("title rect not found")
		}
		return b.X, b.W
	}
	xIdle, wIdle := measureTitleRect("")
	xFocused, wFocused := measureTitleRect("vl")
	if xIdle != xFocused || wIdle != wFocused {
		t.Fatalf("ContextLens caused main paper reflow: idle=(%v,%v), focused=(%v,%v)", xIdle, wIdle, xFocused, wFocused)
	}
}

func TestLayoutMobileDegradationAndEmptyMarginZeroWidth(t *testing.T) {
	tok := theme.LightTokens()
	if got := MarginColumnWidth(tok, false, false); got != 0 {
		t.Fatalf("empty Margin must occupy 0 width, got %v", got)
	}
	if got := MarginColumnWidth(tok, true, true); got != 0 {
		t.Fatalf("mobile Margin must occupy 0 width, got %v", got)
	}
	if !IsMobile(402) || IsMobile(680) || IsMobile(1360) {
		t.Fatalf("IsMobile threshold mismatch at < 680dp")
	}

	doc, graph := parseDocAndGraph(t, biofilmAsterML)
	st := NewState(doc, graph)
	st.MobileMode.Set("execute")
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		View(st)
	}, 402, 874)
	tt.Frame()
	if !tt.HasText("下一步骤") {
		t.Fatalf("mobile execution mode missing '下一步骤'")
	}
}

func TestProjectionRegistryAllSevenKinds(t *testing.T) {
	reg := NewDefaultRegistry()
	wantKinds := []string{"calculator", "data_table", "figure", "group_table", "plate", "sample", "timer"}
	gotKinds := reg.Kinds()
	if len(gotKinds) != len(wantKinds) {
		t.Fatalf("registered kinds = %v, want %v", gotKinds, wantKinds)
	}
	for _, k := range wantKinds {
		entry, ok := reg.Get(k)
		if !ok {
			t.Fatalf("missing kind %q", k)
		}
		if !entry.Capability.SupportsMicro || !entry.Capability.SupportsBody || !entry.Capability.SupportsOperate {
			t.Fatalf("kind %q missing Micro/Body/Operate capability", k)
		}
	}
}

func TestVisualBudgetMultiModuleStepAndUserPinOverride(t *testing.T) {
	multiSrc := `---
id: exp-budget
title: Multi-module Visual Budget Test
---
# Multi-module Visual Budget Test

` + "```asterlab" + `
kind: group_table
id: grp-b
schema: 1
title: 分组
rows:
  - {id: g1, name: 对照, role: control, technical_repeats: 3}
` + "```" + `

#@ 1. 配液与孔板读数 {#multi}
- 按配方配液并分配至孔板

` + "```asterlab" + `
kind: calculator
id: calc-b
schema: 1
title: 工作液配方
mode: formula
rows:
  - {key: vol_a, label: 基础液, value: 4.32, unit: mL}
  - {key: vol_b, label: 助剂, value: 21.6, unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-b
schema: 1
title: 96 孔板分配
format: 96
rows: 8
columns: 12
groups:
  g1: [A1, A2, A3]
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-b
schema: 1
title: 终点读数
columns:
  - {key: group, label: 分组, value_kind: text}
  - {key: value, label: OD590, value_kind: number, unit: AU}
rows:
  - {group: g1, value: 0.72, unit: AU}
` + "```" + `
`
	doc, graph := parseDocAndGraph(t, multiSrc)
	st := NewState(doc, graph)
	if len(st.Composed.Steps) != 1 {
		t.Fatalf("expected 1 composed step, got %d", len(st.Composed.Steps))
	}
	step := st.Composed.Steps[0]
	if step.PrimaryObject == nil || len(step.ParallelObjects) != 2 {
		t.Fatalf("expected 1 primary + 2 parallel modules, got primary=%v parallel=%d", step.PrimaryObject, len(step.ParallelObjects))
	}

	pMode, bModes := resolveStepModuleModes(step, st.ProjectionPrefs, false)
	if pMode != ModeBody || bModes[0] != ModeCompact || bModes[1] != ModeMicro {
		t.Fatalf("expected budget modes (Body, [Compact, Micro]), got (%q, %v)", pMode, bModes)
	}

	// Render with visual budget active: secondary plate & data_table demote gracefully.
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		View(st)
	}, 1360, 900)
	tt.Frame()
	if !tt.HasText("8×12 孔板 · 3 孔已分配") {
		t.Fatalf("expected demoted secondary plate in ModeCompact summary")
	}
	if !tt.HasText("终点读数 (1 行)") {
		t.Fatalf("expected 3rd heavy module demoted to ModeMicro")
	}

	// Explicit user pin in UserProjectionPrefs overrides visual budget for plate-b.
	st.SetModuleDensity("plate-b", asterviz.DensityBody)
	pMode2, bModes2 := resolveStepModuleModes(step, st.ProjectionPrefs, false)
	if pMode2 != ModeBody || bModes2[0] != ModeBody || bModes2[1] != ModeCompact {
		t.Fatalf("expected user pin on plate-b to restore ModeBody (and dt-b as 1st demoted -> ModeCompact), got (%q, %v)", pMode2, bModes2)
	}
	tt.Frame()
	if tt.HasText("8×12 孔板 · 3 孔已分配") {
		t.Fatalf("expected pinned plate-b to render full ModeBody rather than ModeCompact summary")
	}
}

func TestExportManuscriptScreenshots(t *testing.T) {
	outDir := os.Getenv("ASTERLAB_EXPORT_MANUSCRIPT_SHOTS")
	if outDir == "" {
		t.Skip("set ASTERLAB_EXPORT_MANUSCRIPT_SHOTS=<dir> to export PNGs")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	jobs := []struct {
		file string
		dark bool
		w, h float32
	}{
		{"manuscript_desktop_light_1360x900.png", false, 1360, 900},
		{"manuscript_desktop_dark_1360x900.png", true, 1360, 900},
		{"manuscript_mobile_402x874.png", false, 402, 874},
	}

	for _, j := range jobs {
		t.Run(j.file, func(t *testing.T) {
			doc, graph := parseDocAndGraph(t, biofilmAsterML)
			st := NewState(doc, graph)
			th := theme.LightTheme()
			if j.dark {
				th = theme.DarkTheme()
			}
			tt := ui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(th)
				View(st)
			}, j.w, j.h)
			tt.Frame()
			img := tt.Image()
			if img == nil {
				t.Fatalf("Image() returned nil for %s", j.file)
			}
			dst := filepath.Join(outDir, j.file)
			f, err := os.Create(dst)
			if err != nil {
				t.Fatalf("create %s: %v", dst, err)
			}
			defer f.Close()
			if err := png.Encode(f, img); err != nil {
				t.Fatalf("encode %s: %v", dst, err)
			}
		})
	}
}

func TestManuscriptContentFidelityTimepointsAndFallbacks(t *testing.T) {
	src := `---
id: exp-fidelity
title: 完整内容保真与排序回归
---

# 完整内容保真与排序回归

## 研究目的与实验背景

顶层自由散文说明材料处理前的准备事项。

- 准备条目 Alpha
- 准备条目 Beta

| 参数项 | 设定值 | 单位 |
|---|---|---|
| 孵育温度 | 37 | °C |

` + "```asterlab" + `
kind: checklist
id: chk-top
schema: 1
title: 顶层核查清单
items:
  - id: i1
    label: 生物安全柜紫外消杀
    done: true
  - id: i2
    label: 耗材无菌复核
    done: false
` + "```" + `

#@ 01 分时点采样 {#step-1}
- [ ] 记录基线读数

` + "```asterlab" + `
kind: param_table
id: pm-step1
schema: 1
title: 反应条件参数
rows:
  - label: 转速
    value: 200
    unit: rpm
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-tps
schema: 1
title: 时序读数
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: value
    label: OD450
    value_kind: number
rows:
  - timepoint: D14
    value: 1.40
  - timepoint: D3
    value: 0.62
  - timepoint: D0
    value: 0.12
  - timepoint: D1
    value: 0.35
  - timepoint: D7
    value: 1.05
` + "```" + `

## 附注说明

步骤后的独立补充说明段落。
`

	doc, graph := parseDocAndGraph(t, src)
	md := Compose(doc, graph)

	// 1. Timepoints must be sorted chronologically (D0, D1, D3, D7, D14), NOT insertion order.
	wantTPs := []string{"D0", "D1", "D3", "D7", "D14"}
	if len(md.AxisItems) != len(wantTPs) {
		t.Fatalf("AxisItems len = %d, want %d (%v)", len(md.AxisItems), len(wantTPs), md.AxisItems)
	}
	for i, w := range wantTPs {
		if md.AxisItems[i].Label != w {
			t.Fatalf("timepoint[%d] = %q, want %q (all=%+v)", i, md.AxisItems[i].Label, w, md.AxisItems)
		}
	}

	// 2. Duplicate step number prefix `01 ` stripped from step Title.
	if len(md.Steps) != 1 || md.Steps[0].Number != "01" || md.Steps[0].Title != "分时点采样" {
		t.Fatalf("unexpected step numbering/title: %+v", md.Steps)
	}

	// 3. Render in View and verify zero dropped top-level prose/table/checklist/param_table and zero raw kind leaks.
	st := NewState(doc, graph)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		View(st)
	}, 1360, 900)
	tt.Frame()

	for _, wantText := range []string{
		"研究目的与实验背景",
		"顶层自由散文说明材料处理前的准备事项",
		"准备条目 Alpha",
		"孵育温度",
		"顶层核查清单",
		"生物安全柜紫外消杀",
		"反应条件参数",
		"200 rpm",
		"步骤后的独立补充说明段落",
	} {
		if !tt.HasText(wantText) {
			t.Errorf("missing expected content %q in rendered Manuscript, texts=%q", wantText, tt.Texts())
		}
	}
	for _, forbidden := range []string{"checklist", "param_table", "01 分时点采样"} {
		if tt.HasText(forbidden) {
			t.Errorf("leaked raw identifier or duplicate number %q in rendered Manuscript", forbidden)
		}
	}
}
