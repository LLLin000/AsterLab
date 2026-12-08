package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"asterlab-mygo-prototype/internal/asterdoc"
	"asterlab-mygo-prototype/internal/manuscript"
	"asterlab-mygo-prototype/internal/theme"
)

// buildSEPStressComplexAsterML synthesizes a realistic 32-step, 54-module complex
// longitudinal multi-branch bone-remodeling & enzyme-kinetics study fixture:
//   - 32 steps (#@ 01 .. #@ 32)
//   - 54 scientific modules across all 8 required kinds:
//     group_table (2), plate (6: 96/96/24/24/12/12), calculator (7),
//     param_table (8), timer (7), data_table (9), figure (8), checklist (7)
//   - 3 independent assay branches: Quantification / Imaging / Molecular
//   - 22 inline linked images (![[...]]{...})
//   - 7 cross-day timepoints (D0, D1, D2, D3, D5, D7, D14)
//   - Mixed missing data (null, "", "ND", omitted numeric cells, excluded_wells)
//   - Long biological units: µmol/(L·min·mg protein)
//   - Sparse margin deviations (> 偏差：... on 5 of 32 steps; remaining 27 steps empty margin)
func buildSEPStressComplexAsterML() string {
	var b strings.Builder

	b.WriteString(`---
id: exp-sep-stress-001
project: osteo-remodeling
title: GelMA-Cu 多模态骨缺损微环境重塑与酶动力学纵贯研究
subtitle: 3 分支并行评价（酶活定量 Quantification / 共聚焦成像 Imaging / 分子表达 Molecular）· 7 跨日时间点 · 6 多规格孔板
---

# GelMA-Cu 多模态骨缺损微环境重塑与酶动力学纵贯研究

`)

	// Step 01: Group design (group_table #1 + checklist #1) [2 modules]
	b.WriteString(`#@ 01 实验分组设计与独立样本单位确认 {#step-01}
- [x] 确认四组独立原代 BMSC 供体来源（n = 4 独立生物学重复，非同孔技术复孔）
- 酶活性测定目标单位统一记录为 µmol/(L·min·mg protein)，各分支严禁跨容器混淆样本编号。

` + "```asterlab" + `
kind: group_table
id: gt-main
schema: 1
title: 主实验分组（4 条件 × 4 独立生物学重复）
rows:
  - id: ctrl
    name: 空白水凝胶对照
    role: control
    condition: GelMA 5% w/v（无铜离子）
    independent_n: 4
    technical_repeats: 3
  - id: cu_lo
    name: 低铜缓释组
    role: treatment
    condition: GelMA-Cu 25 uM
    independent_n: 4
    technical_repeats: 3
  - id: cu_mid
    name: 中铜缓释组
    role: treatment
    condition: GelMA-Cu 50 uM
    independent_n: 4
    technical_repeats: 3
  - id: cu_hi
    name: 高铜缓释组
    role: treatment
    condition: GelMA-Cu 100 uM
    independent_n: 4
    technical_repeats: 3
` + "```" + `

` + "```asterlab" + `
kind: checklist
id: chk-design
schema: 1
title: 实验入组与伦理核查
items:
  - id: chk-bio-unit
    label: 已确认独立实验单位为独立供体批次（n = 4）而非复孔数
    blocking: true
    done: true
  - id: chk-blind
    label: 定量与成像评价孔板已完成盲法编码
    blocking: true
    done: true
` + "```" + `

`)

	// Step 02: Molecular sub-cohort & hydrogel formulation (group_table #2 + calculator #1 + param_table #1 + timer #1) [4 modules -> crowded step!]
	b.WriteString(`#@ 02 水凝胶前驱液与分子亚队列配置 {#step-02}
- [x] 配制 5% w/v GelMA + 0.25% LAP 光引发剂前驱液（37 °C 避光水浴溶解）
- 混合体积按各组工作液配方精准量取，避光 ⏱ 15 min 静置消泡。

` + "```asterlab" + `
kind: group_table
id: gt-mol-sub
schema: 1
title: 分子支路配对亚队列分组
rows:
  - id: ctrl_m
    name: 对照亚队列
    role: control
    condition: GelMA 5% w/v
    independent_n: 4
    technical_repeats: 2
  - id: cu_m
    name: GelMA-Cu 50 uM 亚队列
    role: treatment
    condition: GelMA-Cu 50 uM
    independent_n: 4
    technical_repeats: 2
` + "```" + `

` + "```asterlab" + `
kind: calculator
id: calc-gelma-formula
schema: 1
title: 异构前驱液与母液分装配方
mode: formula
rows:
  - key: gelma_base
    label: 5% GelMA 基础液
    value: 12.6
    unit: mL
  - key: lap_stock
    label: 2.5% LAP 光引发剂
    value: 126
    unit: uL
  - key: cu_stock
    label: 10 mM CuCl2 母液
    value: 63.0
    unit: uL
` + "```" + `

` + "```asterlab" + `
kind: param_table
id: pt-gel-prep
schema: 1
title: 水凝胶交联参数
rows:
  - key: bath_temp
    label: 水浴溶解温度
    value: 37
    unit: Cel
  - key: uv_irradiance
    label: 405 nm 光强
    value: 25
    unit: mW/cm2
` + "```" + `

` + "```asterlab" + `
kind: timer
id: tmr-degas
schema: 1
title: 前驱液避光消泡计时
mode: countdown
duration: {value: 15, unit: min}
` + "```" + `

`)

	// Step 03: Multi-format plate seeding across 96 / 24 / 12 plates [plate #1 (96), plate #2 (96), plate #3 (24)]
	b.WriteString(`#@ 03 三分支多孔板同步接种与铺板（D0 基线建立） {#step-03}
- [ ] 分支 A（Quantification）接种于两块 96 孔板（每组 3 复孔 × 2 指标面板）
- [ ] 分支 B（Imaging）接种于 24 孔玻璃底板（2×10^4 cells/well）
- D0 基线接种后于 37 °C、5% CO2 静置贴壁。

` + "```asterlab" + `
kind: plate
id: plate-quant-96a
schema: 1
title: A1 · Quantification 96 孔板（D0-D2 LDH / ALP）
format: 96
topology: plate
timepoint: D0
rows: 8
columns: 12
groups:
  ctrl: [B2, B3, B4, B5]
  cu_lo: [C2, C3, C4, C5]
  cu_mid: [D2, D3, D4, D5]
  cu_hi: [E2, E3, E4, E5]
excluded_wells: [H12]
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-quant-96b
schema: 1
title: A2 · Quantification 96 孔板（D3-D14 CCK-8 / 酶活）
format: 96
topology: plate
timepoint: D3
rows: 8
columns: 12
groups:
  ctrl: [B6, B7, B8, B9]
  cu_lo: [C6, C7, C8, C9]
  cu_mid: [D6, D7, D8, D9]
  cu_hi: [E6, E7, E8, E9]
excluded_wells: [A1, H12]
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-img-24a
schema: 1
title: B1 · Imaging 24 孔板（D0-D3 活死染色）
format: 24
topology: plate
timepoint: D1
rows: 4
columns: 6
groups:
  ctrl: [A1, A2, A3]
  cu_lo: [B1, B2, B3]
  cu_mid: [C1, C2, C3]
  cu_hi: [D1, D2, D3]
` + "```" + `

`)

	// Step 04: Remaining 3 plates (24, 12, 12) + figure #1 (plate layout schematic) [4 modules -> crowded step!]
	b.WriteString(`#@ 04 成像二期 24 孔板与分子支路双 12 孔板布板 {#step-04}
- [ ] 完成分支 B 二期免疫荧光 24 孔板及分支 C（Molecular）双 12 孔裂解板分区标识
- 记录所有 6 块多规格孔板（96/24/12）空间拓扑并留存布局示意。

` + "```asterlab" + `
kind: plate
id: plate-img-24b
schema: 1
title: B2 · Imaging 24 孔板（D5-D14 Runx2 IF）
format: 24
topology: plate
timepoint: D5
rows: 4
columns: 6
groups:
  ctrl: [A4, A5, A6]
  cu_lo: [B4, B5, B6]
  cu_mid: [C4, C5, C6]
  cu_hi: [D4, D5, D6]
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-mol-12a
schema: 1
title: C1 · Molecular 12 孔板（D1-D5 RNA 提取）
format: 12
topology: plate
timepoint: D2
rows: 3
columns: 4
groups:
  ctrl: [A1, A2, A3]
  cu_lo: [B1, B2, B3]
  cu_mid: [C1, C2, C3]
` + "```" + `

` + "```asterlab" + `
kind: plate
id: plate-mol-12b
schema: 1
title: C2 · Molecular 12 孔板（D7-D14 蛋白裂解）
format: 12
topology: plate
timepoint: D7
rows: 3
columns: 4
groups:
  ctrl: [A1, A2, A3]
  cu_mid: [B1, B2, B3]
  cu_hi: [C1, C2, C3]
` + "```" + `

` + "```asterlab" + `
kind: figure
id: fig-plate-topo
schema: 1
title: 三分支六孔板空间耦合拓扑示意
caption: 96 / 24 / 12 孔板跨容器仅通过 SharedCondition 关联实验分组
svg: |
  <svg viewBox="0 0 360 120" xmlns="http://www.w3.org/2000/svg">
    <rect x="8" y="16" width="104" height="88" rx="6" fill="#f4f4f5" stroke="#71717a"/>
    <rect x="128" y="16" width="104" height="88" rx="6" fill="#f4f4f5" stroke="#71717a"/>
    <rect x="248" y="16" width="104" height="88" rx="6" fill="#f4f4f5" stroke="#71717a"/>
    <text x="60" y="64" text-anchor="middle" font-size="11" fill="#18181b">Quant 96x2</text>
    <text x="180" y="64" text-anchor="middle" font-size="11" fill="#18181b">Img 24x2</text>
    <text x="300" y="64" text-anchor="middle" font-size="11" fill="#18181b">Mol 12x2</text>
  </svg>
` + "```" + `

`)

	// Step 05..13: Branch A (Quantification) across D0, D1, D2, D3, D5, D7, D14
	// Includes calculators (dilution, serial_dilution, group_mastermix, formula with µmol/(L·min·mg protein)),
	// param_tables, timers, data_tables with mixed missing data, figures, checklists.
	b.WriteString(`#@ 05 [分支 A · Quantification] D0 初始活率与 CCK-8 显色稀释 {#step-05}
- [ ] 配置 10× CCK-8 工作液（10 mL 总体积），D0 接种后 4 h 测 450 nm 基线
- D0 吸光度基线用于后续 D1–D14 相对增殖率归一化。

` + "```asterlab" + `
kind: calculator
id: calc-cck8-dil
schema: 1
title: CCK-8 工作液稀释（10× -> 1×）
mode: dilution
stock: {value: 10, unit: mM}
target: {value: 1, unit: mM}
final_volume: {value: 10, unit: mL}
` + "```" + `

` + "```asterlab" + `
kind: param_table
id: pt-reader-od450
schema: 1
title: 酶标仪 OD450 读取参数
rows:
  - key: wavelength
    label: 检测波长
    value: 450
    unit: nm
  - key: path_temp
    label: 舱室温度
    value: 37
    unit: Cel
` + "```" + `

![[quant_d0_baseline.png]]{t="D0" branch="Quantification" aspect=wide live=4 dead=0 note="D0 基线 OD450"}

#@ 06 [分支 A · Quantification] D1 ALP 酶动力学底物梯度与工作液 {#step-06}
- [ ] 配制 pNPP 底物梯度稀释系列（6 梯度 2 倍稀释），建立动力学标准曲线
- 反应速率单位严格以 µmol/(L·min·mg protein) 标定并扣除无细胞空白对照。

> 偏差：D1 首轮比色因酶标仪预热延迟 12 min，D1 读数窗口已相应顺延并记录于动力学偏移栏。

` + "```asterlab" + `
kind: calculator
id: calc-alp-serial
schema: 1
title: pNPP 对硝基苯酚标准梯度稀释
mode: serial_dilution
dilution_factor: 2
steps_count: 6
stock: {value: 10, unit: mM}
final_volume: {value: 1, unit: mL}
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-quant-d0d1
schema: 1
title: A · D0–D1 酶活性与细胞活力读数（含混合缺失）
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: group
    label: 分组
    value_kind: text
  - key: value
    label: 比活力
    value_kind: number
  - key: status
    label: 质控状态
    value_kind: text
rows:
  - timepoint: D0
    group: ctrl
    value: 1.42
    unit: "µmol/(L·min·mg protein)"
    status: ok
  - timepoint: D1
    group: cu_mid
    value: 3.86
    unit: "µmol/(L·min·mg protein)"
    status: ok
  - timepoint: D1
    group: cu_hi
    value: null
    unit: "µmol/(L·min·mg protein)"
    status: ND
` + "```" + `

` + "```asterlab" + `
kind: timer
id: tmr-alp-incub
schema: 1
title: ALP 37 °C 底物显色孵育
mode: countdown
duration: {value: 30, unit: min}
` + "```" + `

![[quant_d1_alp.png]]{t="D1" branch="Quantification" aspect=square live=3 dead=1 note="D1 ALP 3.86"}

#@ 07 [分支 A · Quantification] D2 LDH 细胞毒性渗漏率测定 {#step-07}
- [ ] 收集 D2 上清 50 µL 转移至新 96 孔板，加入 LDH 显色底物避光反应 ⏱ 25 min
- 高铜组若出现 >15% 膜损伤率需标记毒性警戒并结合活死成像核验。

` + "```asterlab" + `
kind: calculator
id: calc-ldh-mix
schema: 1
title: LDH 显色混合工作液（按 96 孔板分组）
mode: group_mastermix
plate_ref: plate-quant-96a
volume_per_unit: {value: 50, unit: uL}
excess_ratio: 0.15
components:
  - name: INT 显色底物
    volume_per_unit: {value: 25, unit: uL}
  - name: 乳酸钠缓冲液
    volume_per_unit: {value: 25, unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: figure
id: fig-ldh-curve
schema: 1
title: D2 LDH 动力学吸光度曲线示意
caption: 490 nm / 680 nm 双波长差值拟合
svg: |
  <svg viewBox="0 0 320 100" xmlns="http://www.w3.org/2000/svg">
    <polyline points="20,80 90,72 160,55 230,38 300,25" fill="none" stroke="#18181b" stroke-width="2"/>
  </svg>
` + "```" + `

![[quant_d2_ldh.png]]{t="D2" branch="Quantification" aspect=square live=3 dead=1 note="D2 LDH 490nm"}

#@ 08 [分支 A · Quantification] D3 换液后代谢酶活比活力重标定 {#step-08}
- [ ] D3 更换新鲜成骨诱导培养基，按 BCA 总蛋白含量标定 ALP 比活力（µmol/(L·min·mg protein)）
- 缺失样本孔（如 H12 气泡孔）在数据表中保留缺失占位而不插值覆盖。

` + "```asterlab" + `
kind: calculator
id: calc-alp-norm-d3
schema: 1
title: D3 ALP 比活力归一化公式（含长生物单位）
mode: formula
rows:
  - key: rate_ctrl
    label: 对照组酶促转化率
    value: 4.18
    unit: "µmol/(L·min·mg protein)"
  - key: rate_cu50
    label: GelMA-Cu 50 uM 比活力
    value: 9.74
    unit: "µmol/(L·min·mg protein)"
  - key: rate_cu100
    label: GelMA-Cu 100 uM 比活力
    value: 7.12
    unit: "µmol/(L·min·mg protein)"
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-quant-d2d3
schema: 1
title: A · D2–D3 ALP 比活力与 CCK-8 联合汇总
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: group
    label: 分组
    value_kind: text
  - key: value
    label: 酶比活力
    value_kind: number
rows:
  - timepoint: D2
    group: cu_mid
    value: 6.15
    unit: "µmol/(L·min·mg protein)"
  - timepoint: D3
    group: cu_mid
    value: 9.74
    unit: "µmol/(L·min·mg protein)"
  - timepoint: D3
    group: ctrl
    value: ""
    unit: "µmol/(L·min·mg protein)"
` + "```" + `

![[quant_d3_alp.png]]{t="D3" branch="Quantification" aspect=wide live=4 dead=0 note="D3 比活力峰值"}

#@ 09 [分支 A · Quantification] D5 钙结节前期胶原分泌定量 {#step-09}
- [ ] D5 取上清测定 I 型前胶原前肽浓度，记录 450 nm 读数及质控窗。

` + "```asterlab" + `
kind: param_table
id: pt-elisa-d5
schema: 1
title: D5 ELISA 显色参数
rows:
  - key: stop_time
    label: 终止液后读数窗
    value: 10
    unit: min
  - key: std_top
    label: 标准曲线上限
    value: 200
    unit: ng/mL
` + "```" + `

` + "```asterlab" + `
kind: checklist
id: chk-elisa-d5
schema: 1
title: D5 洗板与显色核查
items:
  - id: chk-wash-5
    label: PBST 洗板 5 次并拍干残液
    blocking: true
    done: false
` + "```" + `

#@ 10 [分支 A · Quantification] D7 碱性磷酸酶峰值定量（多模块协同） {#step-10}
- [ ] D7 对 96 孔板 A2 进行第 5 个跨日时间点扫描，核查 100 uM 组是否出现饱和抑制。

` + "```asterlab" + `
kind: data_table
id: dt-quant-d5d7
schema: 1
title: A · D5–D7 定量读数表（含缺失孔）
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: group
    label: 分组
    value_kind: text
  - key: value
    label: 酶比活力
    value_kind: number
rows:
  - timepoint: D5
    group: cu_mid
    value: 14.32
    unit: "µmol/(L·min·mg protein)"
  - timepoint: D7
    group: cu_mid
    value: 18.65
    unit: "µmol/(L·min·mg protein)"
  - timepoint: D7
    group: cu_hi
    status: missing
    unit: "µmol/(L·min·mg protein)"
` + "```" + `

` + "```asterlab" + `
kind: figure
id: fig-alp-d7
schema: 1
title: D7 ALP 组间比活力趋势图
caption: Cu 50 uM 在 D7 达 18.65 µmol/(L·min·mg protein)
svg: |
  <svg viewBox="0 0 320 100" xmlns="http://www.w3.org/2000/svg">
    <rect x="30" y="60" width="40" height="30" fill="#a1a1aa"/>
    <rect x="100" y="42" width="40" height="48" fill="#52525b"/>
    <rect x="170" y="18" width="40" height="72" fill="#18181b"/>
    <rect x="240" y="34" width="40" height="56" fill="#71717a"/>
  </svg>
` + "```" + `

![[quant_d5_elisa.png]]{t="D5" branch="Quantification" aspect=square live=4 dead=0 note="D5 前胶原"}
![[quant_d7_alp.png]]{t="D7" branch="Quantification" aspect=tall live=4 dead=0 note="D7 18.65"}

#@ 11 [分支 A · Quantification] D14 茜素红矿化溶解定量 {#step-11}
- [ ] D14 以 10% CPC 溶解茜素红钙结节 ⏱ 30 min，于 562 nm 测定矿化基质沉积量。

` + "```asterlab" + `
kind: timer
id: tmr-ars-dissolve
schema: 1
title: 10% CPC 钙结节洗脱计时
mode: countdown
duration: {value: 30, unit: min}
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-quant-d14
schema: 1
title: A · D14 矿化溶解 OD562
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: group
    label: 分组
    value_kind: text
  - key: value
    label: OD562
    value_kind: number
    unit: AU
rows:
  - timepoint: D14
    group: ctrl
    value: 0.412
    unit: AU
  - timepoint: D14
    group: cu_mid
    value: 1.284
    unit: AU
  - timepoint: D14
    group: cu_hi
    value: 0.905
    unit: AU
` + "```" + `

![[quant_d14_ars.png]]{t="D14" branch="Quantification" aspect=wide live=4 dead=0 note="D14 ARS 1.284"}

#@ 12 [分支 A · Quantification] 分支 A 跨 7 时间点全曲线质量复核 {#step-12}
- [ ] 核对 D0/D1/D2/D3/D5/D7/D14 酶动力学积分面积与空白孔扣除一致性。

> 偏差：A2 板 H12 孔于 D5 发现培养基微渗漏，已在 plate-quant-96b 标记 excluded_wells 并从均值统计剔除。

` + "```asterlab" + `
kind: checklist
id: chk-quant-qc
schema: 1
title: 分支 A 定量数据放行核查
items:
  - id: chk-q-blank
    label: 已扣除各时间点无细胞空白水凝胶孔本底
    blocking: true
  - id: chk-q-unit
    label: 酶活性全部折算为 µmol/(L·min·mg protein)
    blocking: true
` + "```" + `

#@ 13 [分支 A · Quantification] 分支 A 数据封存与统计交接 {#step-13}
- [ ] 导出原始酶标仪 CSV 至 Vault 归档并锁存时间点摘要（独立样本量 n = 4，显著性阈值 α = 0.05）。

`)

	// Step 14..22: Branch B (Imaging)
	b.WriteString(`#@ 14 [分支 B · Imaging] D0 明场细胞铺展基线采图 {#step-14}
- [ ] 对 24 孔板 B1 每孔固定 3 个坐标视野采集 10× 明场相衬图像，确认贴壁均匀性。

` + "```asterlab" + `
kind: param_table
id: pt-img-brightfield
schema: 1
title: 明场采图光学参数
rows:
  - key: exposure_ms
    label: 相衬曝光时间
    value: 18
    unit: s
  - key: z_step
    label: 视野抽样数
    value: 3
    unit: 1
` + "```" + `

![[img_d0_bf.png]]{t="D0" branch="Imaging" aspect=square live=4 dead=0 note="D0 明场基线"}

#@ 15 [分支 B · Imaging] D1 Calcein-AM / PI 活死染色配液与孵育 {#step-15}
- [ ] 配制 Calcein-AM (2 µM) + PI (4 µM) 双染工作液，37 °C 避光孵育 ⏱ 20 min。

` + "```asterlab" + `
kind: calculator
id: calc-livedead-dil
schema: 1
title: Calcein-AM / PI 活死染色工作液稀释
mode: dilution
stock: {value: 2, unit: mM}
target: {value: 2, unit: uM}
final_volume: {value: 6, unit: mL}
` + "```" + `

` + "```asterlab" + `
kind: timer
id: tmr-livedead
schema: 1
title: 活死双染 37 °C 避光孵育
mode: countdown
duration: {value: 20, unit: min}
` + "```" + `

![[img_d1_ld_ctrl.png]]{t="D1" branch="Imaging" aspect=square live=4 dead=0 note="D1 Ctrl 活率 96%"}

#@ 16 [分支 B · Imaging] D2 共聚焦 Z-stack 三维重构采图 {#step-16}
- [ ] 使用 488 nm / 561 nm 双通道采集 120 µm 厚度水凝胶内三维细胞骨架。

` + "```asterlab" + `
kind: figure
id: fig-clsm-zstack
schema: 1
title: D2 共聚焦 Z-stack 穿透深度示意
caption: 步长 4 um，共 30 层光学切片
svg: |
  <svg viewBox="0 0 320 100" xmlns="http://www.w3.org/2000/svg">
    <rect x="40" y="16" width="240" height="14" fill="#d4d4d8"/>
    <rect x="40" y="38" width="240" height="14" fill="#a1a1aa"/>
    <rect x="40" y="60" width="240" height="14" fill="#52525b"/>
  </svg>
` + "```" + `

![[img_d2_zstack.png]]{t="D2" branch="Imaging" aspect=tall live=3 dead=1 note="D2 Z-stack 120µm"}

#@ 17 [分支 B · Imaging] D3 鬼笔环肽 F-actin 细胞铺展定量 {#step-17}
- [ ] 4% PFA 固定 15 min 后 Triton X-100 通透，TRITC-Phalloidin 染色定量细胞铺展面积。

` + "```asterlab" + `
kind: data_table
id: dt-img-d2d3
schema: 1
title: B · D2–D3 细胞铺展面积与汇合度
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: group
    label: 分组
    value_kind: text
  - key: value
    label: 铺展面积
    value_kind: number
    unit: um
rows:
  - timepoint: D2
    group: ctrl
    value: 1420
    unit: um
  - timepoint: D3
    group: cu_mid
    value: 2680
    unit: um
  - timepoint: D3
    group: cu_hi
    value: null
    unit: um
` + "```" + `

![[img_d3_factin_ctrl.png]]{t="D3" branch="Imaging" aspect=square live=3 dead=1 note="D3 Ctrl 铺展"}

#@ 18 [分支 B · Imaging] D5 Runx2 核转位免疫荧光双标 {#step-18}
- [ ] 抗 Runx2 一抗 4 °C 过夜孵育后，Alexa Fluor 647 二抗避光孵育 1 h 并以 DAPI 复染。

> 偏差：D5 共聚焦 640 nm 激光器功率漂移 8%，已使用荧光微球校准并维持同批次增益一致。

` + "```asterlab" + `
kind: param_table
id: pt-if-laser
schema: 1
title: 共聚焦激光增益校准参数
rows:
  - key: gain_488
    label: 488 nm 通道增益
    value: 620
    unit: V
  - key: gain_647
    label: 647 nm 通道增益
    value: 685
    unit: V
` + "```" + `

` + "```asterlab" + `
kind: checklist
id: chk-if-d5
schema: 1
title: D5 激光功率与曝光一致核查
items:
  - id: chk-laser-cal
    label: 已用标准荧光微球校正 640 nm 通道功率
    blocking: true
    done: true
` + "```" + `

![[img_d5_runx2_ctrl.png]]{t="D5" branch="Imaging" aspect=square live=2 dead=1 note="D5 Runx2 Ctrl"}

#@ 19 [分支 B · Imaging] D7 CD31 / OCN 血管-成骨偶联共染色 {#step-19}
- [ ] 采集 B2 板 D7 荧光全景拼接图，统计管腔样结构长度与 OCN 阳性面积占比。

` + "```asterlab" + `
kind: data_table
id: dt-img-d5d7
schema: 1
title: B · D5–D7 核质比与管腔特征定量
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: group
    label: 分组
    value_kind: text
  - key: value
    label: 阳性率
    value_kind: number
    unit: "%"
rows:
  - timepoint: D5
    group: cu_mid
    value: 46.8
    unit: "%"
  - timepoint: D7
    group: cu_mid
    value: 68.4
    unit: "%"
  - timepoint: D7
    group: ctrl
    value: 24.1
    unit: "%"
` + "```" + `

![[img_d7_ocn_cu50.png]]{t="D7" branch="Imaging" aspect=wide live=4 dead=0 note="D7 OCN 阳性 68.4%"}

#@ 20 [分支 B · Imaging] D14 矿化基质暗场与茜素红显微成像 {#step-20}
- [ ] 于 4× 物镜下采集全孔拼接图，避免边缘弯月面光晕干扰矿化结节阈值分割。

` + "```asterlab" + `
kind: figure
id: fig-ars-stitch
schema: 1
title: D14 茜素红矿化结节分布热力示意
caption: 中央 ROI 有效面积占比分析
svg: |
  <svg viewBox="0 0 320 100" xmlns="http://www.w3.org/2000/svg">
    <circle cx="80" cy="50" r="32" fill="#e4e4e7" stroke="#52525b"/>
    <circle cx="160" cy="50" r="32" fill="#a1a1aa" stroke="#27272a"/>
    <circle cx="240" cy="50" r="32" fill="#52525b" stroke="#18181b"/>
  </svg>
` + "```" + `

![[img_d14_ars_ctrl.png]]{t="D14" branch="Imaging" aspect=square live=2 dead=1 note="D14 Ctrl 少结节"}
![[img_d14_ars_cu50.png]]{t="D14" branch="Imaging" aspect=tall live=4 dead=0 note="D14 Cu50 密结节"}

#@ 21 [分支 B · Imaging] 多视野图像 ROI 自动分割与盲法质检 {#step-21}
- [ ] 对全部 22 张跨日关联影像执行相同 Otsu 阈值分割参数，排除焦平面偏移样本。

` + "```asterlab" + `
kind: timer
id: tmr-img-batch
schema: 1
title: 批处理图像分割耗时记录
mode: stopwatch
duration: {value: 12, unit: min}
` + "```" + `

#@ 22 [分支 B · Imaging] 分支 B 图像通道完整性归档 {#step-22}
- [ ] 核对 TIFF 原始元数据（像素标尺 µm/px、激光通道与时间点标签）无遗漏。

` + "```asterlab" + `
kind: checklist
id: chk-img-archive
schema: 1
title: 分支 B 原始影像归档核查
items:
  - id: chk-tiff-scale
    label: 全部显微图像均附带比例尺与通道元数据
    blocking: true
    done: true
` + "```" + `

`)

	// Step 23..30: Branch C (Molecular)
	b.WriteString(`#@ 23 [分支 C · Molecular] D1 TRIzol 细胞裂解与总 RNA 提取 {#step-23}
- [ ] 自 12 孔板 C1 吸弃培养基，每孔加入 500 µL TRIzol 充分吹打裂解并室温静置 5 min。

` + "```asterlab" + `
kind: param_table
id: pt-rna-extract
schema: 1
title: RNA 提取离心与洗脱参数
rows:
  - key: spin_g
    label: 氯仿分相离心力
    value: 12000
    unit: xg
  - key: spin_min
    label: 离心时长
    value: 15
    unit: min
` + "```" + `

![[mol_d1_rna_qc.png]]{t="D1" branch="Molecular" aspect=wide band=1 note="D1 RNA 28S/18S"}

#@ 24 [分支 C · Molecular] D2 NanoDrop 定量与逐样本反转录配平 {#step-24}
- [ ] 测定 A260/A280 纯度，将所有样本反转录体系上样 RNA 总量配平至 1000 ng / 20 µL。

` + "```asterlab" + `
kind: calculator
id: calc-rt-norm
schema: 1
title: 反转录逐样本 RNA 上样量配平
mode: sample_normalize
sample_count: 12
volume_per_unit: {value: 20, unit: uL}
` + "```" + `

` + "```asterlab" + `
kind: data_table
id: dt-mol-rna-qc
schema: 1
title: C · D1–D2 RNA 浓度与纯度（含低产率缺失标记）
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: group
    label: 分组
    value_kind: text
  - key: value
    label: RNA 浓度
    value_kind: number
    unit: ng/uL
rows:
  - timepoint: D1
    group: ctrl
    value: 184.5
    unit: ng/uL
  - timepoint: D2
    group: cu_mid
    value: 246.0
    unit: ng/uL
  - timepoint: D2
    group: cu_hi
    value: ""
    unit: ng/uL
` + "```" + `

![[mol_d2_cdna.png]]{t="D2" branch="Molecular" aspect=square band=2 note="D2 cDNA 质检"}

#@ 25 [分支 C · Molecular] D3 RT-qPCR（Runx2 / Col1a1 / Gapdh）多步热循环 {#step-25}
- [ ] 配置 SYBR Green 10 µL 反应体系，运行 40 轮三步法扩增与熔解曲线验证单一峰。

> 偏差：D3 扩增板第 3 复孔个别引物二聚体偏高，已按预设熔解曲线规则剔除该技术复孔。

` + "```asterlab" + `
kind: timer
id: tmr-qpcr-cycle
schema: 1
title: RT-qPCR 40 轮热循环流程
mode: cycle
rounds: 40
phases:
  - name: 95 °C 变性
    duration: {value: 10, unit: s}
  - name: 60 °C 退火延伸
    duration: {value: 30, unit: s}
` + "```" + `

` + "```asterlab" + `
kind: figure
id: fig-qpcr-amp
schema: 1
title: D3 Runx2 / Col1a1 扩增曲线与熔解峰示意
caption: Ct 值范围 18.4 – 24.9，单峰熔解温度 84.2 °C
svg: |
  <svg viewBox="0 0 320 100" xmlns="http://www.w3.org/2000/svg">
    <path d="M 20 85 Q 140 84 180 50 T 300 18" fill="none" stroke="#18181b" stroke-width="2"/>
    <path d="M 20 85 Q 170 84 210 56 T 300 28" fill="none" stroke="#71717a" stroke-width="2"/>
  </svg>
` + "```" + `

![[mol_d3_qpcr.png]]{t="D3" branch="Molecular" aspect=wide band=3 note="D3 Runx2 3.4×"}

#@ 26 [分支 C · Molecular] D5 qPCR 2^-ΔΔCt 相对表达量汇算 {#step-26}
- [ ] 以 Gapdh 为内参计算 D3/D5 成骨转录因子相对折叠变化。

` + "```asterlab" + `
kind: data_table
id: dt-mol-qpcr
schema: 1
title: C · D3–D5 成骨基因相对表达（2^-ΔΔCt）
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: group
    label: 分组
    value_kind: text
  - key: value
    label: 相对表达量
    value_kind: number
    unit: ratio
rows:
  - timepoint: D3
    group: cu_mid
    value: 3.42
    unit: ratio
  - timepoint: D5
    group: cu_mid
    value: 5.18
    unit: ratio
  - timepoint: D5
    group: ctrl
    value: 1.00
    unit: ratio
` + "```" + `

![[mol_d5_qpcr_col1.png]]{t="D5" branch="Molecular" aspect=square band=4 note="D5 Col1a1 5.18×"}

#@ 27 [分支 C · Molecular] D7 RIPA 裂解与 BCA 总蛋白浓度配平 {#step-27}
- [ ] 自 12 孔板 C2 收集 D7 细胞裂解液，BCA 法测定后统一配平至 2.0 µg/µL（30 µg/泳道）用于后续酶活标定与 WB。

` + "```asterlab" + `
kind: param_table
id: pt-wb-sds
schema: 1
title: SDS-PAGE 电泳与湿转参数
rows:
  - key: gel_volt
    label: 恒压电泳电压
    value: 120
    unit: V
  - key: transfer_min
    label: 湿转时长
    value: 90
    unit: min
` + "```" + `

![[mol_d7_wb_smad.png]]{t="D7" branch="Molecular" aspect=wide band=4 note="D7 p-Smad1/5"}

#@ 28 [分支 C · Molecular] D14 OCN / p-Smad1/5 / GAPDH 同膜显影 {#step-28}
- [ ] 内参 GAPDH 与目的蛋白同膜条带切割显影，避免跨膜转印效率差异。

` + "```asterlab" + `
kind: data_table
id: dt-mol-wb-d14
schema: 1
title: C · D7–D14 蛋白灰度归一化比值
columns:
  - key: timepoint
    label: 时间点
    value_kind: text
  - key: group
    label: 分组
    value_kind: text
  - key: value
    label: 灰度比值
    value_kind: number
    unit: ratio
rows:
  - timepoint: D7
    group: cu_mid
    value: 0.89
    unit: ratio
  - timepoint: D14
    group: cu_mid
    value: 1.16
    unit: ratio
  - timepoint: D14
    group: cu_hi
    value: null
    unit: ratio
` + "```" + `

` + "```asterlab" + `
kind: figure
id: fig-wb-bands
schema: 1
title: D14 Western Blot 条带密度定量示意
caption: p-Smad1/5 (60 kDa) / GAPDH (37 kDa)
svg: |
  <svg viewBox="0 0 320 90" xmlns="http://www.w3.org/2000/svg">
    <rect x="36" y="20" width="44" height="10" rx="2" fill="#71717a"/>
    <rect x="106" y="18" width="44" height="12" rx="2" fill="#27272a"/>
    <rect x="176" y="16" width="44" height="14" rx="2" fill="#18181b"/>
    <rect x="246" y="20" width="44" height="10" rx="2" fill="#52525b"/>
    <rect x="36" y="54" width="44" height="10" rx="2" fill="#18181b"/>
    <rect x="106" y="54" width="44" height="10" rx="2" fill="#18181b"/>
    <rect x="176" y="54" width="44" height="10" rx="2" fill="#18181b"/>
    <rect x="246" y="54" width="44" height="10" rx="2" fill="#18181b"/>
  </svg>
` + "```" + `

![[mol_d14_wb_ocn.png]]{t="D14" branch="Molecular" aspect=wide band=4 note="D14 OCN 1.16"}

#@ 29 [分支 C · Molecular] 分子支路溶血/内毒素干扰复核 {#step-29}
- [ ] 核查低丰度样本扩增效率（90%–110%）及蛋白裂解缓冲液蛋白酶抑制剂批次。

` + "```asterlab" + `
kind: checklist
id: chk-mol-qc
schema: 1
title: 分支 C 分子检测质控核查
items:
  - id: chk-qpcr-eff
    label: 各引物扩增效率处于 90%–110% 区间
    blocking: true
  - id: chk-wb-same-membrane
    label: 内参 GAPDH 与目的条带同膜显影
    blocking: true
    done: true
` + "```" + `

#@ 30 [分支 C · Molecular] 蛋白酶活与分子表达关联表汇总 {#step-30}
- [ ] 汇合酶比活力单位 µmol/(L·min·mg protein) 与 Runx2 转录折叠倍数建立双变量对照表（仅关联，不推断因果）。

> 偏差：D14 高铜组 1 个生物学重复因蛋白裂解液浓缩管破损缺失，已在数据表中记为 null 缺失占位。

` + "```asterlab" + `
kind: param_table
id: pt-cross-unit
schema: 1
title: 跨分支单位一致性校验参数
rows:
  - key: min_protein
    label: BCA 最低定量下限
    value: 0.2
    unit: mg/mL
  - key: kinetic_window
    label: 线性动力学积分窗
    value: 10
    unit: min
` + "```" + `


`)

	// Step 31..32: Cross-Branch Synthesis & Final Archive
	b.WriteString(`#@ 31 三分支跨时间点纵贯整合与缺失值审计 {#step-31}
- [ ] 检查 Quantification / Imaging / Molecular 三支路在 D0–D14 共 7 个跨日时间点上的数据完整性
- 所有缺失条目保留原始缺失限定词（null / "" / ND），严禁静默插值或把技术复孔当独立样本。

` + "```asterlab" + `
kind: figure
id: fig-tri-branch-map
schema: 1
title: 三分支 7 时间点耦合演化总览
caption: D0 -> D1 -> D2 -> D3 -> D5 -> D7 -> D14
svg: |
  <svg viewBox="0 0 360 110" xmlns="http://www.w3.org/2000/svg">
    <line x1="24" y1="30" x2="336" y2="30" stroke="#18181b" stroke-width="2"/>
    <line x1="24" y1="55" x2="336" y2="55" stroke="#52525b" stroke-width="2"/>
    <line x1="24" y1="80" x2="336" y2="80" stroke="#71717a" stroke-width="2"/>
    <circle cx="80" cy="30" r="4" fill="#18181b"/>
    <circle cx="180" cy="55" r="4" fill="#52525b"/>
    <circle cx="280" cy="80" r="4" fill="#71717a"/>
  </svg>
` + "```" + `

` + "```asterlab" + `
kind: timer
id: tmr-final-audit
schema: 1
title: 终末复核与归档操作窗
mode: window
schedule_window: "D14 + 24 h"
` + "```" + `

![[synth_d7_overlay.png]]{t="D7" branch="Quantification" aspect=wide live=4 dead=0 note="D7 多模态叠加"}

#@ 32 全文锁定冻结准备与手稿交付校验 {#step-32}
- [ ] 完成 54 个科学模块（8 类原语）与 22 幅关联影像的最终可读性、零溢出及单位一致性检验
- 确认酶活性单位 µmol/(L·min·mg protein) 与独立重复数 n = 4 完整随文档冻结。

` + "```asterlab" + `
kind: checklist
id: chk-final-freeze
schema: 1
title: 冻结前终末放行清单
items:
  - id: chk-all-54
    label: 全文 32 步 / 54 模块解析无错误且无幽灵加和
    blocking: true
    done: true
  - id: chk-missing-preserved
    label: 混合缺失数据保留原始限定词
    blocking: true
    done: true
` + "```" + `

## 结论

GelMA-Cu 50 uM 在 Quantification（ALP 比活力 D7 达 18.65 µmol/(L·min·mg protein)、D14 矿化 OD562 = 1.284 AU）、Imaging（Runx2 入核与 OCN 阳性率 68.4%）及 Molecular（Col1a1 5.18×、p-Smad1/5/GAPDH 1.16）三个独立支路均呈现一致的成骨微环境正向重塑趋势；高铜组（100 uM）在 D1–D2 出现早期膜完整性下降信号，最终统计显著性待独立生物学重复（n = 4）混合效应模型检验。
`)

	return b.String()
}

func assertNoHorizontalOverflowViewport(t *testing.T, tt *ui.Tester, screen string, viewportW float32) {
	t.Helper()
	var offenders []string
	for _, info := range tt.AccessAll() {
		if info.Offscreen || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
			continue
		}
		if info.Bounds.X < -1.5 || info.Bounds.X+info.Bounds.W > viewportW+1.5 {
			offenders = append(offenders, fmt.Sprintf("role=%v name=%q value=%q bounds=%+v",
				info.Role, info.Name, info.Value, info.Bounds))
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("[%s] found %d horizontal overflow element(s) on %.0fdp viewport:\n  %s",
			screen, len(offenders), viewportW, strings.Join(offenders, "\n  "))
	}
}

func saveSEPStressPNG(t *testing.T, outDir, filename string, tt *ui.Tester) string {
	t.Helper()
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}
	img := tt.Image()
	if img == nil {
		t.Fatalf("tt.Image() returned nil for %s", filename)
	}
	dst := filepath.Join(outDir, filename)
	f, err := os.Create(dst)
	if err != nil {
		t.Fatalf("create %s: %v", dst, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", dst, err)
	}
	return dst
}

func TestSEPStressManuscript_ComplexScaleAndPerf(t *testing.T) {
	src := buildSEPStressComplexAsterML()

	// 1. Parse & Structural Inventory Verification
	doc, err := asterdoc.Parse(src)
	if err != nil {
		t.Fatalf("asterdoc.Parse failed: %v", err)
	}
	if len(doc.Modules) != 54 {
		t.Fatalf("expected 54 scientific modules, got %d", len(doc.Modules))
	}

	kindCounts := map[string]int{}
	plateFormats := map[int]int{}
	for _, m := range doc.Modules {
		kindCounts[m.Kind]++
		if m.Kind == "plate" && m.Plate != nil {
			plateFormats[m.Plate.Format]++
		}
	}
	wantKinds := []string{"group_table", "param_table", "calculator", "plate", "data_table", "timer", "figure", "checklist"}
	for _, k := range wantKinds {
		if kindCounts[k] == 0 {
			t.Fatalf("missing required module kind %q in stress fixture (counts=%v)", k, kindCounts)
		}
	}
	if kindCounts["plate"] != 6 || plateFormats[96] < 1 || plateFormats[24] < 1 || plateFormats[12] < 1 {
		t.Fatalf("expected 6 multi-format plates covering 96/24/12, got count=%d formats=%v", kindCounts["plate"], plateFormats)
	}

	inlineRels := asterdoc.ExtractInlineRelations(src, false)
	if len(inlineRels) != 22 {
		t.Fatalf("expected 22 inline linked images, got %d", len(inlineRels))
	}
	if !strings.Contains(src, "µmol/(L·min·mg protein)") {
		t.Fatalf("expected long biological unit µmol/(L·min·mg protein)")
	}

	// 2. Instrument BuildSciGraph + manuscript.Compose wall time
	tComposeStart := time.Now()
	graph := asterdoc.BuildSciGraph(doc)
	md := manuscript.Compose(doc, graph)
	composeMS := float64(time.Since(tComposeStart).Microseconds()) / 1000.0

	if len(md.Steps) != 32 {
		t.Fatalf("expected 32 composed steps, got %d", len(md.Steps))
	}
	if md.AlignAxis != manuscript.AxisTimepoint || len(md.AxisItems) != 7 {
		t.Fatalf("expected AxisTimepoint with 7 cross-day timepoints, got axis=%q items=%d", md.AlignAxis, len(md.AxisItems))
	}

	// Verify sparse margin deviations (only 5 steps carry margin notes; 27 steps have empty margin)
	marginStepCount := 0
	emptyMarginStepCount := 0
	for _, step := range md.Steps {
		if len(step.MarginNotes) > 0 {
			marginStepCount++
		} else {
			emptyMarginStepCount++
		}
	}
	if marginStepCount != 5 || emptyMarginStepCount != 27 {
		t.Fatalf("expected sparse margins (5 with notes, 27 empty), got %d with / %d empty", marginStepCount, emptyMarginStepCount)
	}
	tokLight := theme.LightTokens()
	if got := manuscript.MarginColumnWidth(tokLight, false, false); got != 0 {
		t.Fatalf("empty margin must occupy 0 width, got %v", got)
	}
	if got := manuscript.MarginColumnWidth(tokLight, true, true); got != 0 {
		t.Fatalf("mobile margin must occupy 0 width, got %v", got)
	}

	// 3. Visual Budget Check: crowded steps (e.g. step-02, step-04) must NOT render all modules in ModeBody simultaneously
	st := manuscript.NewState(doc, graph)

	outDir := os.Getenv("ASTERLAB_SEP_STRESS_SHOTS")
	if outDir == "" {
		outDir = t.TempDir()
	}

	// 4. Desktop Light (1360x900) — full perf instrumentation + idle stability + scroll P95 + heap delta + PNG
	runtime.GC()
	var memStart runtime.MemStats
	runtime.ReadMemStats(&memStart)

	tInitStart := time.Now()
	ttDesk := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		manuscript.View(st)
	}, 1360, 900, ui.TesterOptions{Dark: false})
	initialRenderMS := float64(time.Since(tInitStart).Microseconds()) / 1000.0

	// Settle any pending initial layout/style frames before measuring idle stability
	for i := 0; i < 6 && (ttDesk.FrameRequested() || ttDesk.Animating()); i++ {
		ttDesk.Frame()
	}

	// Idle zero-redraw check after settling
	beforeIdle := ttDesk.Stats()
	for i := 0; i < 10; i++ {
		ttDesk.Advance(16 * time.Millisecond)
	}
	afterIdle := ttDesk.Stats()
	idleDeltaFrames := afterIdle.Frames - beforeIdle.Frames
	idleDeltaPainted := afterIdle.Painted - beforeIdle.Painted
	if ttDesk.FrameRequested() {
		t.Fatalf("expected FrameRequested() == false when idle on 32-step stress manuscript")
	}
	if idleDeltaFrames != 0 || idleDeltaPainted != 0 {
		t.Fatalf("expected 0 idle frames & 0 idle painted nodes after settling, got frames=%d painted=%d (timers=%d animating=%v)",
			idleDeltaFrames, idleDeltaPainted, ttDesk.Timers(), ttDesk.Animating())
	}

	// Verify visual budget demotion across crowded steps so all 54 modules don't render at heavy ModeBody simultaneously:
	// - step-02: calc-gelma-formula (2nd heavy) demotes to Compact (no Body "组分 / 参数" header)
	// - step-03: plate-quant-96b (2nd heavy) demotes to Compact ("8×12 孔板 · 16 孔已分配"), plate-img-24a (3rd) to Micro
	// - step-04: plate-mol-12a (2nd heavy) demotes to Compact ("3×4 孔板 · 9 孔已分配"), fig-plate-topo (4th) to Micro ("FIG · ...")
	if !ttDesk.HasText("展开") {
		t.Fatalf("expected visual budget demotion '展开' triggers for crowded multi-module steps")
	}
	if rStep3, ok3 := ttDesk.Find("A1 · Quantification 96 孔板（D0-D2 LDH / ALP）"); ok3 {
		if rHdr, okH := ttDesk.Find("组分 / 参数"); okH && rHdr.Y < rStep3.Y {
			t.Fatalf("expected secondary calculator calc-gelma-formula in step-02 to demote below ModeBody (header at Y=%.1f before step-03 Y=%.1f)", rHdr.Y, rStep3.Y)
		}
	}
	if !ttDesk.HasText("8×12 孔板 · 16 孔已分配") {
		t.Fatalf("expected secondary plate-quant-96b in step-03 to demote to ModeCompact summary")
	}
	if ttDesk.HasText("4×6 孔板 · 12 孔已分配") {
		t.Fatalf("expected 3rd plate plate-img-24a in step-03 to demote past ModeCompact to ModeMicro")
	}
	if !ttDesk.HasText("3×4 孔板 · 9 孔已分配") || !ttDesk.HasText("FIG · 三分支六孔板空间耦合拓扑示意") {
		t.Fatalf("expected crowded step-04 secondary plate/figure to demote to Compact/Micro")
	}
	wantStressTPs := []string{"D0", "D1", "D2", "D3", "D5", "D7", "D14"}
	if len(md.AxisItems) != len(wantStressTPs) {
		t.Fatalf("stress timepoints = %v, want %v", md.AxisItems, wantStressTPs)
	}
	for i, wtp := range wantStressTPs {
		if md.AxisItems[i].Label != wtp {
			t.Fatalf("stress timepoint[%d] = %q, want %q", i, md.AxisItems[i].Label, wtp)
		}
	}
	for _, forbiddenLeak := range []string{"checklist", "param_table", "01 实验分组设计与独立样本单位确认"} {
		if ttDesk.HasText(forbiddenLeak) {
			t.Fatalf("unexpected raw fallback or duplicate step prefix in stress manuscript: %q", forbiddenLeak)
		}
	}
	// Verify empty-margin step without aside object spans full paper inner width (zero margin column)
	if paperRect, ok := ttDesk.Find("GelMA-Cu 多模态骨缺损微环境重塑与酶动力学纵贯研究"); ok {
		if step13Chk, ok13 := ttDesk.Find("导出原始酶标仪 CSV 至 Vault 归档并锁存时间点摘要（独立样本量 n = 4，显著性阈值 α = 0.05）。"); ok13 {
			if step13Chk.W < paperRect.W*0.85 {
				t.Fatalf("step-13 with empty margin did not span full paper width: chkW=%.1f paperTitleW=%.1f", step13Chk.W, paperRect.W)
			}
		} else {
			t.Fatalf("expected step-13 empty-margin checkbox to render")
		}
	}

	assertNoHorizontalOverflowViewport(t, ttDesk, "DesktopLightTop_1360x900", 1360)
	shotDeskLight := saveSEPStressPNG(t, outDir, "sep_stress_desktop_light_1360x900.png", ttDesk)

	// Continuous scroll / interaction P95 over 30 frames (CPU/headless ui.Tester scope)
	const scrollFrames = 30
	scrollDurations := make([]time.Duration, 0, scrollFrames)
	for i := 0; i < scrollFrames; i++ {
		dy := float32(280)
		if i >= 20 {
			dy = -280
		}
		fStart := time.Now()
		ttDesk.Scroll(ui.Point{X: 680, Y: 450}, 0, dy)
		ttDesk.Frame()
		scrollDurations = append(scrollDurations, time.Since(fStart))
		assertNoHorizontalOverflowViewport(t, ttDesk, fmt.Sprintf("DesktopLightScroll_%d", i), 1360)
	}
	slices.Sort(scrollDurations)
	p95Dur := scrollDurations[int(float64(len(scrollDurations)-1)*0.95)]
	headlessScrollP95MS := float64(p95Dur.Microseconds()) / 1000.0

	runtime.GC()
	var memEnd runtime.MemStats
	runtime.ReadMemStats(&memEnd)
	heapAllocMBDelta := (float64(memEnd.HeapAlloc) - float64(memStart.HeapAlloc)) / (1024 * 1024)

	// 5. Desktop Dark (1360x900)
	stDark := manuscript.NewState(doc, graph)
	ttDark := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.DarkTheme())
		manuscript.View(stDark)
	}, 1360, 900, ui.TesterOptions{Dark: true})
	ttDark.Frame()
	for i := 0; i < 4 && ttDark.FrameRequested(); i++ {
		ttDark.Frame()
	}
	assertNoHorizontalOverflowViewport(t, ttDark, "DesktopDark_1360x900", 1360)
	shotDeskDark := saveSEPStressPNG(t, outDir, "sep_stress_desktop_dark_1360x900.png", ttDark)

	// 6. Mobile Reading (402x874) — single-column degradation + scroll overflow check + PNG
	stMob := manuscript.NewState(doc, graph)
	ttMob := ui.NewTesterWith(func() {
		c := ui.Current()
		c.SetTheme(theme.LightTheme())
		manuscript.View(stMob)
	}, 402, 874, ui.TesterOptions{Dark: false})
	ttMob.Frame()
	for i := 0; i < 4 && ttMob.FrameRequested(); i++ {
		ttMob.Frame()
	}
	assertNoHorizontalOverflowViewport(t, ttMob, "MobileTop_402x874", 402)
	shotMob := saveSEPStressPNG(t, outDir, "sep_stress_mobile_402x874.png", ttMob)

	// Also scroll mobile across 10 frames to verify zero horizontal overflow throughout
	for i := 0; i < 10; i++ {
		ttMob.Scroll(ui.Point{X: 201, Y: 437}, 0, 320)
		ttMob.Frame()
		assertNoHorizontalOverflowViewport(t, ttMob, fmt.Sprintf("MobileScroll_%d", i), 402)
	}

	// Verify mobile execution mode renders cleanly too
	stMob.MobileMode.Set("execute")
	ttMob.Frame()
	if !ttMob.HasText("下一步骤") {
		t.Fatalf("expected mobile execution mode '下一步骤' button")
	}
	assertNoHorizontalOverflowViewport(t, ttMob, "MobileExecute_402x874", 402)

	t.Logf(
		"SEP_STRESS_FIXTURE: steps=%d modules=%d kinds=%v plates=%v inline_images=%d timepoints=%d sparse_margins=%d/%d",
		len(md.Steps), len(doc.Modules), kindCounts, plateFormats, len(inlineRels), len(md.AxisItems), marginStepCount, len(md.Steps),
	)
	t.Logf(
		"SEP_STRESS_PERF (CPU/headless ui.Tester scope, NOT GPU display photon latency): compose_ms=%.2f initial_render_ms=%.2f idle_delta_frames=%d idle_delta_painted=%d headless_scroll_p95_ms=%.2f heap_alloc_mb_delta=%.2f",
		composeMS, initialRenderMS, idleDeltaFrames, idleDeltaPainted, headlessScrollP95MS, heapAllocMBDelta,
	)
	t.Logf("SEP_STRESS_SHOTS: desktop_light=%s desktop_dark=%s mobile=%s", shotDeskLight, shotDeskDark, shotMob)
}
