package storybook

import (
	"fmt"
	"strings"

	"github.com/LLLin000/AsterUI/icons/lucide"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/manuscript"
	"asterlab-mygo-prototype/internal/theme"
	"asterlab-mygo-prototype/internal/uikit/kit"
)

// SCCBiofilmDiagnosticFixture intentionally preserves the raw contradictory Biofilm
// specification so DiagnoseDocument demonstrates detection of SCI-01..04 without auto-mutation.
const SCCBiofilmDiagnosticFixture = `---
id: exp-007-raw
project: biofilm
title: Biofilm assay（原始矛盾诊断）
subtitle: 验证 SCI-01..04 自动识别 3/4/6 数量张力、role=synergy、缺少 CLSM 皿结构与母液缺失
stage: planned
---

` + "```asterlab" + `
kind: group_table
id: grp-raw
schema: 1
title: 实验分组
rows:
  - {id: hama, name: HAMA, role: control, condition: 载体对照, independent_n: 3, technical_repeats: 3}
  - {id: van, name: Van, role: treatment, condition: 单药, independent_n: 3, technical_repeats: 3}
  - {id: lys, name: Lys, role: treatment, condition: 单药, independent_n: 3, technical_repeats: 3}
  - {id: vl, name: Van + Lys, role: synergy, condition: 联合处理组, independent_n: 3, technical_repeats: 3}
` + "```" + `

#@ 样本制备与配液 {#prep-raw}
- 96孔板按每组 6 孔准备浸提液，同时分配至 CLSM 共聚焦玻底皿 3 皿。

` + "```asterlab" + `
kind: plate
id: plate-cv-raw
schema: 1
title: CV 96 孔板（B2–E5）
format: 96
rows: 8
columns: 12
groups:
  hama: [B2, B3, B4, B5]
  van: [C2, C3, C4, C5]
  lys: [D2, D3, D4, D5]
  vl: [E2, E3, E4, E5]
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc-raw
schema: 1
title: 各组工作液配方
mode: formula
rows:
  - {key: vol_hama, label: 空白凝胶浸提液, value: 4.32, unit: mL}
  - {key: vol_van, label: Van 20 µg/mL 母液, value: 21.6, unit: µL}
  - {key: vol_lys, label: Lys 50 µg/mL 母液, value: 43.2, unit: µL}
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-cv-raw
schema: 1
title: CV · OD590
columns:
  - {key: group, label: 分组, value_kind: text}
  - {key: value, label: OD590, value_kind: number, unit: AU}
rows:
  - {group: hama, value: 0.858, unit: AU}
  - {group: van, value: 0.422, unit: AU}
  - {group: lys, value: 0.577, unit: AU}
  - {group: vl, value: 0.203, unit: AU}
` + "```" + `
`

// SCCWesternBlotDiagnosticFixture preserves the incomplete WB structure so
// DiagnoseDocument surfaces SCI-01 (collapsed g-wb), SCI-05 (advisory significance claim), and SCI-06.
const SCCWesternBlotDiagnosticFixture = `---
id: exp-019-raw
project: signaling
title: Western Blot（原始诊断）
subtitle: 验证 SCI-01 单一聚合组、SCI-05 单次观测显著性提醒、SCI-06 条带图像强关联检查
stage: planned
---

#@ 蛋白定量与电泳转膜 {#wb-raw}
- 每泳道上样 20 µg，内参 GAPDH 与 p-AKT 同膜显影。

` + "```asterlab" + `
kind: group
id: g-wb
schema: 1
name: WB Lanes
` + "```" + `

` + "```asterlab" + `
kind: sample
id: smp-ctrl-raw
schema: 1
sample_id: Lane 1 · Ctrl
group_ref: g-wb
amount: {value: 10, unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: sample
id: smp-lps-raw
schema: 1
sample_id: Lane 2 · LPS
group_ref: g-wb
amount: {value: 10, unit: uL}
` + "```" + `

![[wb_ctrl.png]]{sample="Lane 1 · Ctrl" aspect=wide band=1 note="60 / 37 kDa"}
![[wb_lps.png]]{sample="Lane 2 · LPS" aspect=wide band=4 note="60 / 37 kDa"}

` + "```asterlab" + `
kind: data_table
id: dt-wb-raw
schema: 1
title: 归一化灰度比值 (p-AKT / GAPDH)
columns:
  - {key: sample, label: 泳道, value_kind: text}
  - {key: value, label: 灰度比值, value_kind: number}
rows:
  - {sample: Lane 1 · Ctrl, value: 0.24}
  - {sample: Lane 2 · LPS, value: 0.94}
` + "```" + `

## 结论

LPS 刺激后 p-AKT 蛋白表达较对照组显著上调。
`

// SCCBiofilmCleanFixture is the Storybook schema-reference Biofilm document reusing ONLY
// existing AsterML v2 fields (group_table.factors, plate samples/replicates, topology: dish,
// group_mastermix components/plate_ref, provenance-tagged replicate data_table).
const SCCBiofilmCleanFixture = `---
id: exp-007-scc
project: biofilm
title: Biofilm assay（双支路规范对照）
subtitle: HAMA / Van / Lys 因素矩阵 · CV 96 孔板与 CLSM 玻底皿独立容器对照 · n=3 生物学重复
stage: executed
---

` + "```asterlab" + `
kind: group_table
id: grp-bf
schema: 1
title: 实验分组与正交因素矩阵
factors: [HAMA, Van, Lys]
rows:
  - id: hama
    name: HAMA
    role: control
    condition: 载体对照
    independent_n: 3
    technical_repeats: 3
    factors: {HAMA: true, Van: false, Lys: false}
  - id: van
    name: Van
    role: treatment
    condition: 单药处理
    independent_n: 3
    technical_repeats: 3
    factors: {HAMA: true, Van: "20 µg/mL", Lys: false}
  - id: lys
    name: Lys
    role: treatment
    condition: 单药处理
    independent_n: 3
    technical_repeats: 3
    factors: {HAMA: true, Van: false, Lys: "50 µg/mL"}
  - id: vl
    name: Van + Lys
    role: treatment
    condition: 联合处理组
    independent_n: 3
    technical_repeats: 3
    factors: {HAMA: true, Van: "20 µg/mL", Lys: "50 µg/mL"}
` + "```" + `

#@ 样本制备与双容器布板 {#prep}
- [ ] 制备金黄色葡萄球菌菌液（OD600 = 0.1 AU）
- [ ] 确认 3 组独立菌液对应 36 个孔位及 12 个玻底皿样本编号
- 于 37 °C 接种 100 µL 至 96 孔板与共聚焦玻底皿，静置成膜 ⏱ 48 h

> 红线提示：96 孔板每组 3 个独立生物重复各含 3 个技术复孔（共 9 孔），CLSM 每组 3 个独立玻底皿仅共享处理条件。

` + "```asterlab" + `
kind: plate
id: plate-cv
schema: 1
title: CV 96 孔板（B2–E10 · 3×3 重复）
format: 96
topology: plate
rows: 8
columns: 12
groups:
  hama: [B2, B3, B4, B5, B6, B7, B8, B9, B10]
  van: [C2, C3, C4, C5, C6, C7, C8, C9, C10]
  lys: [D2, D3, D4, D5, D6, D7, D8, D9, D10]
  vl: [E2, E3, E4, E5, E6, E7, E8, E9, E10]
samples:
  B2: H1
  B3: H1
  B4: H1
  B5: H2
  B6: H2
  B7: H2
  B8: H3
  B9: H3
  B10: H3
  C2: V1
  C3: V1
  C4: V1
  C5: V2
  C6: V2
  C7: V2
  C8: V3
  C9: V3
  C10: V3
  D2: L1
  D3: L1
  D4: L1
  D5: L2
  D6: L2
  D7: L2
  D8: L3
  D9: L3
  D10: L3
  E2: VL1
  E3: VL1
  E4: VL1
  E5: VL2
  E6: VL2
  E7: VL2
  E8: VL3
  E9: VL3
  E10: VL3
replicates:
  B2: 1
  B3: 2
  B4: 3
  B5: 1
  B6: 2
  B7: 3
  B8: 1
  B9: 2
  B10: 3
  C2: 1
  C3: 2
  C4: 3
  C5: 1
  C6: 2
  C7: 3
  C8: 1
  C9: 2
  C10: 3
  D2: 1
  D3: 2
  D4: 3
  D5: 1
  D6: 2
  D7: 3
  D8: 1
  D9: 2
  D10: 3
  E2: 1
  E3: 2
  E4: 3
  E5: 1
  E6: 2
  E7: 3
  E8: 1
  E9: 2
  E10: 3
` + "```" + `

` + "```asterlab" + `
kind: plate
id: dish-clsm
schema: 1
title: CLSM 共聚焦玻底皿（每组 3 皿）
format: 12
topology: dish
rows: 3
columns: 4
groups:
  hama: [A1, A2, A3]
  van: [B1, B2, B3]
  lys: [C1, C2, C3]
  vl: [A4, B4, C4]
samples:
  A1: CLSM-H1
  A2: CLSM-H2
  A3: CLSM-H3
  B1: CLSM-V1
  B2: CLSM-V2
  B3: CLSM-V3
  C1: CLSM-L1
  C2: CLSM-L2
  C3: CLSM-L3
  A4: CLSM-VL1
  B4: CLSM-VL2
  C4: CLSM-VL3
` + "```" + `

#@ 配液与定容计算 {#treat}
- 按孔板规模配制联合工作液 **4.32 mL**（含 20% 操作余量），避光作用 ⏱ 8 h。

> 安全红线：Van 与 Lys 母液配制后须确认总定容体积，不可超母液浓度上限（+2 h 执行偏差同步顺延成像窗口）。

` + "```asterlab" + `
kind: calculator
id: calc-bf
schema: 1
title: 96 孔板工作液组分配液
mode: group_mastermix
plate_ref: plate-cv
sample_count: 36
volume_per_unit: {value: 100, unit: uL}
excess_ratio: 0.2
stock: {value: 4, unit: mg/mL}
target: {value: 20, unit: ug/mL}
components:
  - {name: HAMA 无菌浸提基础液, volume_per_unit: {value: 98.5, unit: uL}, role: solvent}
  - {name: Van 母液 (4 mg/mL), volume_per_unit: {value: 0.5, unit: uL}, role: reagent}
  - {name: Lys 母液 (5 mg/mL), volume_per_unit: {value: 1.0, unit: uL}, role: reagent}
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-cv-clean
schema: 1
title: CV 定量读数 (OD590 · n=3 生物重复)
source_name: BioTek_OD590_20261207.csv
instrument: BioTek Synergy H1
columns:
  - {key: group, label: 分组, value_kind: text}
  - {key: value, label: OD590, value_kind: number, unit: AU}
rows:
  - {group: hama, value: 0.84, unit: AU}
  - {group: hama, value: 0.89, unit: AU}
  - {group: hama, value: 0.85, unit: AU}
  - {group: van, value: 0.39, unit: AU}
  - {group: van, value: 0.44, unit: AU}
  - {group: van, value: 0.41, unit: AU}
  - {group: lys, value: 0.55, unit: AU}
  - {group: lys, value: 0.60, unit: AU}
  - {group: lys, value: 0.58, unit: AU}
  - {group: vl, value: 0.18, unit: AU}
  - {group: vl, value: 0.21, unit: AU}
  - {group: vl, value: 0.22, unit: AU}
` + "```" + `

![[clsm_hama.png]]{@hama aspect=square live=4 dead=1 note="18.4 µm · 均值" source="CLSM-H1"}
![[clsm_van.png]]{@van aspect=wide live=2 dead=2 note="10.2 µm · 均值" source="CLSM-V1"}
![[clsm_lys.png]]{@lys aspect=square live=3 dead=2 note="13.1 µm · 均值" source="CLSM-L1"}
![[clsm_vl.png]]{@vl aspect=tall live=1 dead=4 note="4.6 µm · 均值" source="CLSM-VL1"}

## 结论

联合处理组（Van + Lys）在 CV 定量（均值 0.203 AU）与 CLSM 生物膜厚度（4.6 µm）均呈现更低残留水平，需结合独立重复统计学检验进一步确认组间交互效应。
`

// SCCWesternBlotCleanFixture is the Storybook schema-reference WB fixture reusing ONLY
// existing AsterML v2 fields (group_table factors, plate topology: rack_1d, typed @sample image links,
// and provenance-tagged single-observation data_table without fabricated replicates).
const SCCWesternBlotCleanFixture = `---
id: exp-019-scc
project: signaling
title: Western Blot · p-AKT / GAPDH（规范泳道对齐）
subtitle: 1D 泳道容器（rack_1d）× 分组因素 × 独立条带图像血缘 · 探索性单次比值
stage: executed
---

` + "```asterlab" + `
kind: group_table
id: grp-wb
schema: 1
title: 泳道处理条件与因素矩阵
factors: [LPS, InhA, InhB]
rows:
  - id: ctrl
    name: Lane 1 · Ctrl
    role: negative_control
    condition: 空白溶剂对照
    independent_n: 1
    technical_repeats: 1
    factors: {LPS: false, InhA: false, InhB: false}
  - id: lps
    name: Lane 2 · LPS
    role: positive_control
    condition: 炎症刺激对照
    independent_n: 1
    technical_repeats: 1
    factors: {LPS: true, InhA: false, InhB: false}
  - id: lps_a
    name: Lane 3 · +A
    role: treatment
    condition: LPS + 抑制剂 A
    independent_n: 1
    technical_repeats: 1
    factors: {LPS: true, InhA: "10 µM", InhB: false}
  - id: lps_b
    name: Lane 4 · +B
    role: treatment
    condition: LPS + 抑制剂 B
    independent_n: 1
    technical_repeats: 1
    factors: {LPS: true, InhA: false, InhB: "10 µM"}
` + "```" + `

#@ 蛋白定量与电泳转膜 {#wb}
- [ ] BCA 蛋白定量并配平至 **2.0 µg/µL**
- [ ] 确认 1–4 号泳道样品编号与上样顺序一致
- 每泳道上样 20 µg（10.0 µL），120 V 电泳 ⏱ 75 min 后转膜显影。

> 安全红线：4 张条带图为同一批次探索性单次显影结果，禁止在缺少重复数据前自动归并或下显著性结论。

` + "```asterlab" + `
kind: plate
id: rack-wb
schema: 1
title: SDS-PAGE 1D 电泳泳道槽位（Lane 1–4）
format: 6
topology: rack_1d
rows: 1
columns: 4
groups:
  ctrl: ["1"]
  lps: ["2"]
  lps_a: ["3"]
  lps_b: ["4"]
samples:
  "1": WB-S1-Ctrl
  "2": WB-S2-LPS
  "3": WB-S3-InhA
  "4": WB-S4-InhB
roles:
  "1": negative_control
  "2": positive_control
  "3": sample
  "4": sample
` + "```" + `

` + "```asterlab" + `
kind: sample
id: smp-ctrl
schema: 1
sample_id: WB-S1-Ctrl
group_ref: ctrl
amount: {value: 10, unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: sample
id: smp-lps
schema: 1
sample_id: WB-S2-LPS
group_ref: lps
amount: {value: 10, unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: sample
id: smp-a
schema: 1
sample_id: WB-S3-InhA
group_ref: lps_a
amount: {value: 10, unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: sample
id: smp-b
schema: 1
sample_id: WB-S4-InhB
group_ref: lps_b
amount: {value: 10, unit: uL}
` + "```" + `

![[wb_ctrl.png]]{@smp-ctrl group=ctrl aspect=wide band=1 note="60 / 37 kDa" source="WB_20261206_L1.tif"}
![[wb_lps.png]]{@smp-lps group=lps aspect=wide band=4 note="60 / 37 kDa" source="WB_20261206_L2.tif"}
![[wb_lpsa.png]]{@smp-a group=lps_a aspect=wide band=3 note="60 / 37 kDa" source="WB_20261206_L3.tif"}
![[wb_lpsb.png]]{@smp-b group=lps_b aspect=wide band=2 note="60 / 37 kDa" source="WB_20261206_L4.tif"}

` + "```asterlab" + `
kind: data_table
id: dt-wb-clean
schema: 1
title: 归一化灰度比值 (p-AKT / GAPDH)
source_name: ImageJ_pAKT_GAPDH_20261206.csv
instrument: Bio-Rad ChemiDoc MP
columns:
  - {key: group, label: 条件, value_kind: text}
  - {key: value, label: 灰度比值, value_kind: number}
rows:
  - {group: ctrl, value: 0.24}
  - {group: lps, value: 0.94}
  - {group: lps_a, value: 0.62}
  - {group: lps_b, value: 0.36}
` + "```" + `

## 结论

单次实验灰度比值显示 LPS 泳道为 0.94（Ctrl 为 0.24），抑制剂 A/B 分别测得 0.62 与 0.36；需补充至少 n = 3 独立生物重复后开展统计检验。
`

// RenderSCCDiagnosticPanel renders a clean cardless hairline SCI-01..07 diagnostic strip.
func RenderSCCDiagnosticPanel(tok theme.Tokens, title string, diags []asterdoc.ScientificDiagnostic) {
	blk, cfm, adv := 0, 0, 0
	for _, d := range diags {
		switch d.Severity {
		case asterdoc.SeverityBlocking:
			blk++
		case asterdoc.SeverityNeedsConfirmation:
			cfm++
		case asterdoc.SeverityAdvisory:
			adv++
		}
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(float32(tok.Spacing12), float32(tok.Spacing16)),
		s.Background(tok.Surface),
		s.Radius(float32(tok.PanelRadius)),
		s.BorderWidth(1),
		s.BorderColor(tok.Border),
		s.Gap(float32(tok.Spacing8)),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
			ui.Text(title).Style(s.FontSize(float32(tok.TextSection)), s.FontWeight(s.Bold), s.TextColor(tok.Text))
			ui.Spacer()
			ui.Text(fmt.Sprintf("阻断 %d · 待确认 %d · 建议 %d", blk, cfm, adv)).Style(
				s.FontSize(float32(tok.TextMeta)),
				s.FontWeight(s.Bold),
				s.TextColor(tok.TextMuted),
				s.FontFeatures("tnum"),
			)
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderStrong))
		if len(diags) == 0 {
			ui.Text("0 项科学矛盾或未确认字段，结构化科学关系完整。").Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.Success))
			return
		}
		for _, d := range diags {
			d := d
			sevLbl := "建议"
			sevCol := tok.TextMuted
			switch d.Severity {
			case asterdoc.SeverityBlocking:
				sevLbl = "阻断"
				sevCol = tok.Danger
			case asterdoc.SeverityNeedsConfirmation:
				sevLbl = "待确认"
				sevCol = tok.Warning
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(float32(tok.Spacing4), 0), s.Gap(float32(tok.Spacing4)/2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
					ui.Text(fmt.Sprintf("%s · %s", d.Code, sevLbl)).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(sevCol), s.FontFeatures("tnum"))
					ui.Text(d.Summary).Style(s.FontSize(float32(tok.TextData)), s.FontWeight(s.Bold), s.TextColor(tok.Text), s.Grow(1), s.MinWidth(0))
				})
				if d.Evidence != "" {
					ui.Text("证据: "+d.Evidence).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted))
				}
				if d.NextAction != "" {
					ui.Text("下一步: "+d.NextAction).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.Accent))
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(tok.BorderSubtle))
		}
	})
}

func buildSCCCraftSection() kit.StorySection {
	activeKey := ui.NewSignal("bf_clean")
	diagOpen := ui.NewSignal(false)
	return kit.StorySection{
		ID:       "scc-craft",
		Group:    "科学手稿",
		NavTitle: "SCC 对照与诊断",
		Title:    "SCC-01~08 · 真实实验关系图版与按需诊断",
		Subtitle: "默认保持安静纸面阅读体验；仅在主动点开「关联体检」或存在 100% 确定性物理阻断错误时展开诊断",
		Icon:     lucide.Microscope(),
		Render: func(c *ui.Context, tok theme.Tokens) {
			tabs := []struct {
				key   string
				label string
				src   string
			}{
				{"bf_clean", "Biofilm 规范稿", SCCBiofilmCleanFixture},
				{"bf_raw", "Biofilm 原始稿（参考）", SCCBiofilmDiagnosticFixture},
				{"wb_clean", "WB 泳道规范稿", SCCWesternBlotCleanFixture},
				{"wb_raw", "WB 原始稿（参考）", SCCWesternBlotDiagnosticFixture},
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(float32(tok.Spacing12))).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(float32(tok.Spacing8))).Children(func() {
					for _, tb := range tabs {
						tb := tb
						btn := ui.ButtonBase().Key("scc-tab:"+tb.key).Style(
							s.Padding(float32(tok.Spacing4), float32(tok.Spacing12)),
							s.Radius(float32(tok.PillRadius)),
							s.Background(func() s.Color {
								if activeKey.Get() == tb.key {
									return tok.Accent
								}
								return tok.Elevated
							}),
							s.BorderWidth(1),
							s.BorderColor(tok.BorderSubtle),
						).Label(tb.label)
						btn.Children(func() {
							ui.Text(tb.label).Style(s.FontSize(float32(tok.TextMeta)), s.FontWeight(s.Bold), s.TextColor(func() s.Color {
								if activeKey.Get() == tb.key {
									return tok.AccentText
								}
								return tok.Text
							}))
						})
						btn.OnClick(func() {
							activeKey.Set(tb.key)
						})
					}
				})
				ui.Dynamic(func() {
					cur := activeKey.Get()
					src := SCCBiofilmCleanFixture
					lbl := "Biofilm 规范稿"
					for _, tb := range tabs {
						if tb.key == cur {
							src = tb.src
							lbl = tb.label
							break
						}
					}
					doc, err := asterdoc.Parse(src)
					if err != nil {
						ui.Text(fmt.Sprintf("解析失败: %v", err)).Style(s.FontSize(float32(tok.TextData)), s.TextColor(tok.Danger))
						return
					}
					graph := asterdoc.BuildSciGraph(doc)
					diags := asterdoc.DiagnoseDocument(doc, graph)
					hasBlocking := false
					for _, d := range diags {
						if d.Severity == asterdoc.SeverityBlocking {
							hasBlocking = true
							break
						}
					}
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(float32(tok.Spacing8))).Children(func() {
						toggleLbl := fmt.Sprintf("关联体检（%d 条参考提示）", len(diags))
						if len(diags) == 0 {
							toggleLbl = "关联体检（0 项提示）"
						}
						tBtn := ui.ButtonBase().Key("scc-diag-toggle").Style(
							s.Padding(float32(tok.Spacing4), float32(tok.Spacing8)),
							s.Radius(float32(tok.ControlRadius)),
							s.Background(tok.Elevated),
						).Label(toggleLbl)
						tBtn.Children(func() {
							ui.Text(toggleLbl).Style(s.FontSize(float32(tok.TextMeta)), s.TextColor(tok.TextMuted), s.FontFeatures("tnum"))
						})
						tBtn.OnClick(func() {
							diagOpen.Set(!diagOpen.Peek())
						})
					})
					if hasBlocking || diagOpen.Get() {
						RenderSCCDiagnosticPanel(tok, strings.TrimSpace(lbl+" · 科学关联体检"), diags)
					}
					st := manuscript.NewState(doc, graph)
					manuscript.View(st)
				})
			})
		},
	}
}
