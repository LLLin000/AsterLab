# [FS-2026-005A] 科学组件族 A：计算与配液表单族（8 组件全链路真源码契约）

- **状态**：`Partially Implemented (P0 & Forms L1 Verified) · M2 Pending`（Wave 1 + Wave 2 已修复 G-005A-1..11 中的科学计算、持久化、离心双上限阻断、5 类真实几何交互表单与 `wave6Caches` 泄漏；`reagent_budget` 实时 Pantry `XC-006` 绑定与全族 `MinPipetteWarnUL` 统一待 M2）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 必须先交付可交互 Prototype）
- **覆盖组件（8 个）**：`seeding`（细胞计数与接种）、`ratio_dilution`（比例工作液配制）、`serial_dilution`（系列稀释梯度）、`group_mastermix`（Master Mix 预混液）、`aliquot_transfer`（1→N 样本分装映射）、`molarity_calc`（摩尔与质量体积配液）、`centrifuge_calc`（离心转速与 RCF 换算）、`reagent_budget`（试剂与耗材预算校验）
- **归属模块**：
  - 科学计算内核：`AsterCore/scimath/{seeding.go, serial_dilution.go, mastermix.go, solvent.go, units.go, wave6_calcs.go, quantity.go, quantity_eval.go}`
  - 文档模型与求值：`AsterCore/asterdoc/{calc_eval.go, mastermix.go, aliquot_transfer.go, wave6_calculators.go}`
  - 可视化交互组件：`AsterCore/vizui/{cell_seeding_block.go, ratio_prep_block.go, serial_dilution_block.go, mastermix_block.go, aliquot_transfer_block.go, wave6_blocks.go, wave1_shared.go, component_browser.go}`
  - 宿主编辑与运行态接线：`AsterLab/prototypes/mygo-run/internal/asterdoc/{widget_ops.go, wave4_editors.go, wave5_editors.go, wave6_editors.go, inline_blocks.go, wave4_run_lifecycle.go, wave5_run_lifecycle.go, wave6_run_lifecycle.go, view.go}`
- **双向关联 RFC**（禁止在本文重复定义横切底层协议）：
  - 父底座：[`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)（单缓冲内嵌科学组件全生命周期、防丢焦/防自回声、原子 `Label+Input` 与防闪烁拖拽）
  - 兄弟科学组件族：[`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md)（空间网格与容器族：`slide_rack`/`gel_lanes`/`culture_dish`）、[`FS-2026-005C`](FS-2026-005C-sciblocks-design-matrix.md)（实验设计与分组矩阵族）、[`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)（`plate` 96/384/24/6 孔板设计器 — 为 `seeding`/`ratio_dilution`/`group_mastermix` 提供上游孔位真源）
  - 关联业务域：[`FS-2026-015`](FS-2026-015-pantry-reagents.md)（试剂库 Pantry — 为 `reagent_budget` 提供库存余量真源）、[`FS-2026-009`](FS-2026-009-run-mode-and-review.md)（台面执行 Run 态与偏差记录）、[`FE-2026-010`](FE-2026-010-floating-prep-pad.md)（悬浮备料速记本）
  - 横切协议：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（外部写回纯 `.md` 最小字节补丁与统一 Undo 栈）、[`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)（内嵌块内部 `ScrubTrack` 滑轨手势 vs 外层编辑器拖选仲裁）、[`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)（`reagent_budget` 与 Vault `pantry.jsonl` 的静态快照 vs 实时绑定双向协议 — 库存同步细节全权指向 `XC-2026-006`）、[`XC-2026-013`](XC-2026-013-minimal-agent-schema-and-backend-inference.md)（最小完备 Agent Schema 与后端自动接管统一协议，遵循 `AGT-001`–`AGT-005`）
- **对标标杆**：Benchling Bioprocess / Molecular Biology Calculator（关联容器孔数自动重算、模板单孔剥离与无损加样顺序）、Thermo Fisher / NEB Master Mix & Molarity Calculator（精确纯度/盐型/密度摩尔守恒 + 微体积移液预警）、GraphPad QuickCalcs & Eppendorf Rotor Calculator（双向 RPM↔×g 换算与转子机械安全上限阻断）

```yaml rfc-status
module: "嵌入式科学组件"
ceo_summary: "8 类配液卡片已同步至 AsterCore/vizui@01cc7c6 并通过 Windows 实机 8/8 像素与交互验收；后端极简 Agent 契约已立项 XC-2026-013。"
rings:
  outer: partial
  middle: done
  l1: done
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 3
ceo_decisions:
  - id: "D-005A-1"
    question: "微体积移液警报阈值是否在 8 类配液组件间统一口径？"
    options:
      - "推荐：全族默认 1.0 µL 且允许卡片覆写"
      - "保持各组件独立默认阈值"
verified_commit: "57328eb"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 真源闭环** | `[~]` P0/表单已落地 | **已做（W1/W2）**：8 组件计算内核与序列化防抹零修复 + `group_mastermix` / `aliquot_transfer` / `molarity_calc` / `centrifuge_calc` / `reagent_budget` 5 类真实几何原地表单（`D-005A-2/3/4/5` 已按推荐落地）。**待做（M2）**：`reagent_budget` 实时绑定 Vault Pantry（`XC-2026-006`）与 `D-005A-1` 统一默认微体积阈值 | 2026-12-30 |
| **中环 · 逐组件深审与八维契约** | `8/8` 已深审 | 定位 14 项 P0/P1 真实源码缺口（含 `serial_dilution` 移出量显示错误、`seeding` 直录浓度不落盘、`group_mastermix` 引擎绕过、`wave6` 表单极简只读与全局缓存泄漏） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` P0 & 表单已通过 | `AsterCore`: `TestAliquotTransfer_DeadVolumeKindAndGuards` / `TestEvalCalculator_Wave4MasterMixAndSerialDilution` / `TestWave6Calculators_RoundTripAndPreserveOnInvalid` / `TestSerialDilution*` / `TestComputeCentrifuge_*` / `TestComputeMolarity_*` / `TestSerialDilutionTransferOutArrowAndNoBlankArrow` / `TestSerialDilutionSolventCarryoverAndLocalization` / `TestRatioPrepInvalidDenomPreserved` / `TestCellSeedingLocalizedErrorsAndWarnings` / `wave6_blocks_forms_test.go`（5 项）；`AsterLab`: `TestHostP0_SeedingPreservesParamsAndPersistsFields_G005A3` / `TestHostP0_SerialDilutionIDSyncReadOnlyAndZH_G005A9_G005A11` / `TestHostP0_CentrifugePreflightHardBlocksRotorLimits_G005A8` / `TestHostP0_Wave6CacheDisposedWithView_G005A10` `-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 L2 实机像素审验 | 8 组件在 `3.2K / 1440 / 960 / 402` × 4 主题填写真实配方数据后 `@2x` 实机人工审验 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确 `file.go:line`）

| 编号 | 严重度 | 所属组件 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|---|
| **G-005A-1** | `P0 · 科学误导风险` | `serial_dilution` | **梯度转移箭头显示错误物理量且指向空白管**：`AsterCore/vizui/serial_dilution_block.go:710-712` 对第 `idx` 级直接打印 `stp.TransferUL`（即**移入**本级的 `TransferInUL`，而非**移出**至下一级的 `TransferOutUL`）；在 `minimal_waste` 逆推模式下每级 `TransferIn ≠ TransferOut`，台面按字面操作将配错浓度！且当 `IncludeZero == true` 时最后一级有效梯度仍渲染箭头指向 `0 (blank)` 管。 | 台面梯度配液安全 |
| **G-005A-2** | `P0 · 引擎结果错误` | `group_mastermix` | **`EvalCalculatorWithActuals` 完全绕过 Wave 4 `EvalMasterMixBlock`**：`AsterCore/asterdoc/calc_eval.go:460-575` 仅执行旧版 `ratio`/`target_percent`/`volume_per_unit` 逻辑，从未检查 `IsWave4MasterMixCalculator(data)`。对于 Wave 4 的 `balance_water` / `concentration` / `per_rxn_ul` 组分，直接落入 `:560-570` 的 `else` 分支并输出 **`Amount: totalVol`**（把每个组分和单孔剥离模板都算成整个反应总体积！），污染 `SciGraph`、CLI 与备料速记本汇总。 | `SciGraph` / CLI / 备料汇总 / Run |
| **G-005A-3** | `P0 · 持久化丢数据` | `seeding` | **直接录入细胞浓度永不落盘 + 空板清零设计参数**：① `AsterLab/prototypes/mygo-run/internal/asterdoc/widget_ops.go:4726-4795` 的 `OnChange` 与 `wave1SeedingDataSig`（`:4625-4637`）完全遗漏 `actual_stock_cells_per_ml` 与 `available_stock_volume_ul`，用户在紧凑态直录活细胞浓度永远写不进 `.md`；② `cell_seeding_block.go:1172-1190` 完整态缺失「直接录入浓度」与「可用原液体积」输入框；③ 当关联孔板暂时为 0 孔时 `calc_eval.go:1515` 返回零值 `Seed`，`widget_ops.go:4655, 4702` 未像 `renderWave1RatioCalculator`（`:4802-4811`）那样保留原有数值，**导致已有每孔细胞数/单孔体积被清零**。 | 细胞接种设计态 & 台面计数 |
| **G-005A-4** | `P0 · 模型字段断层` | `molarity_calc` & `centrifuge_calc` | **`asterdoc` 文档层丢弃 `scimath` 已实现的全部高阶科学字段，且报错时清零用户输入**：① `AsterCore/scimath/wave6_calcs.go:83-86` 已支持 `ConcMGPerML`、`PurityPct`、`SaltFactor`、`DensityGPerML`（液体体积 `LiquidVolumeUL`），但 `AsterCore/asterdoc/wave6_calculators.go:96-173` 的 `MolarityModel` **全部丢弃这 4 个字段**（导致 `mgml_to_mm` 模式无法持久化！）；② `scimath/wave6_calcs.go:16` 已支持 `MaxRotorRCF`，但 `wave6_calculators.go:11-93` 的 `CentrifugeModel` **完全缺失 `MaxRotorRCF`**，且 `ToBlockMap`（`:45-47`）未传 `TempC`；③ `ToBlockMap`（`:61-62, :144-147`）无条件把 `ev.RPM`/`ev.RCF`/`ev.MassMG` 覆写回 `inputs`，一旦输入暂时非法（`ev.Valid == false`）即**将用户输入抹为 `0`**；④ `scimath/wave6_calcs.go:133,149,165,185` 未检测 `NaN/Inf`。 | 摩尔配液 / 离心换算全链路 |
| **G-005A-5** | `P0 · 假可交互表单` | `group_mastermix` / `aliquot_transfer` / `molarity_calc` / `centrifuge_calc` / `reagent_budget` | **5 个组件前端缺失真实表单编辑能力，仅提供占位加减胶囊或纯只读**：① `mastermix_block.go:90-115` 只能切 `+5%/10%/15%`、点 `+4` 与 `↑↓` 排序，无法增删/编辑组分、改单反应体积/精确反应数、切 `ExcludeFromMasterMix` 或绑容器；② `aliquot_transfer_block.go:156-167` 只有 `+10µL`/`-10µL` 按钮（还泄漏内部 `tx-1`），无法增删行、编辑来源/目标管/母液/死体积；③ `wave6_blocks.go:494, 548` 离心和摩尔各只有 1 个 `+1000 ×g` / `+100 mL` 按钮，零数值输入框与模式切换；④ `wave6_blocks.go:576-644` 试剂预算 100% 只读，零增删物料、零 Pantry 绑定、且漏显 `ev.Warnings`；⑤ `widget_ops.go:967-992` 下拉切换「组分配液」生成旧格式路由到 `renderMastermixVisualEditor`，与 Wave 4 割裂成两套不兼容表单。 | 5 个高频配液计算器可用性 |
| **G-005A-6** | `P0 · 溶剂携带假设失真` | `serial_dilution` | **溶剂/DMSO 终浓度模型硬编码假设 `StockConc == TopConc × DF` 且上游未透传**：① `AsterCore/scimath/serial_dilution.go:173` 调用 `ComputeSolventCarryover(in.TopConc*in.DilutionFactor, ...)`，当 10 mM DMSO 母液 1:1000 稀释到 10 µM 起始点（后续 3 倍梯度）时，误算出 `33.3% DMSO` 而非真实 `0.1% DMSO`；② `calc_eval.go:626-636` 与 `vizui/serial_dilution_block.go:119-127` 均未传递 `StockSolventPct`/`DiluentSolventPct`/`MaxSolventPct`/`Mode`/`TargetWells`。 | 药筛 DMSO 毒性守卫 |
| **G-005A-7** | `P0 · 同源死体积双算` | `aliquot_transfer` | **`DeadVolumeKind` 已存未用导致同源多行分装双算管底死体积**：`AsterCore/asterdoc/aliquot_transfer.go:123-130, 166-194`：① 同一 `SourceID` 拆两行分装时，即使 `DeadVolumeKind == "unrecoverable_holdup"`（管底不可吸取死体积，每支母管仅发生 1 次），仍按行累加双算；② 同源两行若填了不同 `StockVolUL`，静默只认第 1 行；③ `ActualDrawnUL` 只校验单行不校验同源累计，且未校验负值/`NaN`；④ `low_residual_volume`（`<10 µL`）仅在 `sourceCount == 1` 时触发，同源多行余量不足时漏报。 | 1→N 分装体积守恒 |
| **G-005A-8** | `P0 · 离心预检漏安全上限` | `centrifuge_calc` | **Run 态预检忽略转子机械上限**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_run_lifecycle.go:85` 调用 `scimath.ComputeCentrifuge` 未传入 `MaxRotorRPM` / `MaxRotorRCF`，且 `scimath/wave6_calcs.go:66-70` 用 `else if` 导致同时超 RPM 与 RCF 时漏报后者，且超限不阻断 Run 启动。 | 台面离心安全守卫 |
| **G-005A-9** | `P1 · 布局拆行与焦点丢失` | `ratio_dilution` / `serial_dilution` | **兄弟表单漏修 `FS-2026-005` 防拆行与防丢焦**：① `AsterCore/vizui/ratio_prep_block.go:849-881` 完整态仍把 `ui.Text("稀释比例 1 :")`、`ui.Text("单孔用量(µL)")` 与输入框平铺在 `Wrap` 行内（未用 `wave1FieldPair`），且用无 `OnFocus` 的 `wave1CompactInput` + `renderCalcBindingBar`（未传 `setFocusedKey`），外部刷新必毁光标；② `serial_dilution_block.go:847-883` 紧凑态同理未用 `wave1FieldPair`、无 `OnFocus` 且 Key 缺 `st.ID`；③ `widget_ops.go:2093-2106` `renderWave2SerialDilutionCalculator` 未设 `st.ID = moduleID`（同文档双梯度稀释 Key 冲突！）、签名变化时直接 `NewSerialDilutionBlockState` 摧毁整个状态而非 `SyncFromExternal`，且 `st.ReadOnly = v.ReadOnly` 忽略了 `editableDesign`！ | 窄屏排版 / 焦点稳定 / 多实例隔离 |
| **G-005A-10** | `P1 · 内存泄漏与非池化 Signal` | `wave6` / `group_mastermix` | **全局缓存无卸载清理 + 渲染体裸建 Signal**：① `wave6_editors.go:70-94` 使用包级全局 `var wave6Caches = map[*View]*wave6ViewCache{}` 且全仓无 `delete(wave6Caches, v)`，每次切换笔记/关标签永久泄漏 `*View`；② `widget_ops.go:4983, 4999` 在 `renderMastermixVisualEditor` 渲染体中裸建 `ui.NewSignal`；③ `component_browser.go:291` 在 `RenderComponentBrowser` 中裸建 `advSig := ui.NewSignal(...)`。 | 长会话内存与帧稳态 |
| **G-005A-11** | `P1 · 工程黑话与原始英文泄漏` | 全族多组件 | **违反铁律 1（零工程黑话/内部 ID/原始英文错误）**：① `widget_ops.go:2103` 直接把 `scimath` 英文错误（`"TopConc must be > 0"`）赋给 `st.ValidationErr`；② `aliquot_transfer_block.go:157, 161` 按钮暴露内部 `tx-1 +10µL`；③ `mastermix_block.go:75` 徽章暴露原始 `ContainerID`（如 `plate-1`）而非孔板标题；④ `wave6_calculators.go:226` 与 `wave6_blocks.go:638` 向用户直吐 `pantry 余量仅...` 与原始 `pantry://...` URI；⑤ `scimath/seeding.go:208, 214, 219` 英文错误信息直接由 `cell_seeding_block.go:859, 871, 1314, 1334` 渲染到界面。 | 科研界面纯净化 |
| **G-005A-12** | `P1 · 库存脱库孤岛` | `reagent_budget` | **`reagent_budget` 与 Vault `pantry.jsonl` 零联动且缺单位换算**：`wave6_calculators.go:218-235` 直接比较静态 `RequiredQty > AvailableStock`（不校验/换算 `µL` vs `mL` 量纲），`wave6_editors.go:307-337` 未接入 Pantry 实时余量查询与登记领用（双向绑定协议全权收敛至 [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)）。 | 实验备料 vs 真实库存 |
| **G-005A-13** | `P2 · 边界口径不一致` | `ratio_dilution` / `mastermix` | **同族边界守卫标准不统一**：① `ratio_dilution` 在 `scimath/seeding.go:286` 允许 `1:1`（`RatioDenom >= 1`），但 `calc_eval.go:1537` 与 `ratio_prep_block.go:204, 853` 强制 `> 1`；② 微体积警报阈值分裂：`seeding`/`ratio_dilution` 默认 `0.5 µL`（可配置），`serial_dilution`/`group_mastermix` 硬编码 `2.0 µL`；③ `scimath/mastermix.go:104-106` 对负余量静默钳位为 `0`，而 `seeding`/`ratio_dilution` 显式报错。 | 后端科学一致性 |
| **G-005A-14** | `P2 · 场景菜单残缺` | 通用计算器壳 | `widget_ops.go:940-951` 计算场景切换菜单未纳入 `molarity_calc` 与 `centrifuge_calc`，且 `widget_ops.go:569-576` 在 `renderUnifiedModuleShell` 之前截胡渲染导致二者丢失统一外框与场景切换能力；`calc_eval.go:1174` 的 `isCalcOp` 列表漏掉 `"serial_dilution"`（误写为 `"dilution_ladder"`）。 | 计算器家族一致性 |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-005A-1** | **微体积移液警报阈值（`MinPipetteWarnUL`）是否在全族统一口径？** | **A（推荐）· 分档统一默认 + 可选自定义**：全族统一默认 `1.0 µL` 警报阈值（覆盖通用 P2/P10 移液器最低可靠下限，同时保留卡片内 `inputs.min_pipette_warn_ul` 可选覆写：细胞/微量体系可下调至 `0.5 µL`，常规梯度/预混液可保持 `2.0 µL`），并在警报提示中明示当前阈值（如「移液量 0.4 µL 低于 1.0 µL 下限，建议先做中间稀释」）。<br>**B · 维持各组件当前分裂硬编码**（`seeding`/`ratio` `0.5 µL`，`serial`/`mastermix` `2.0 µL`）。 | **推荐 A**：既符合湿实验移液器物理精度，又消除同文档中两个相邻计算器对 `1.2 µL` 一个报警一个不报警的困惑。 |
| **D-005A-2** | **`centrifuge_calc` 超出转子上限（`MaxRotorRPM` / `MaxRotorRCF`）时，是否硬阻断 Run 态启动？** | **A（推荐）· 设计态醒目警示 + Run 态预检硬阻断（支持显式更换转子/调整上限）**：设计态仍允许展示换算结果以便用户直观看到超出多少（同时展示危险态进度条与中文警示），但进入 Run 态（`validateWave6RunPreflight`）时若超出任一转子上限，必须硬阻断并提示「更换更高规格转子或降低目标离心力」，杜绝转子机械安全事故。<br>**B · 仅软警告，不阻断 Run**。 | **推荐 A**：离心机转子超速是实验室一级人身与设备安全红线，符合铁律 3 后端语义守卫。 |
| **D-005A-3** | **`group_mastermix` 历史旧格式（`ratio`/`volume_per_unit`）与 Wave 4 顺序配方格式如何收敛？** | **A（推荐）· 单一引擎收敛 + 无损读取旧文档**：① 所有新建/场景切换生成的 `group_mastermix` 统一采用 Wave 4 结构化配方（保留 `step_order`、`comp_mode`、`exclude_from_mastermix`、`balance_water`、`target_scope`）；② `EvalCalculatorWithActuals` 优先调用 `EvalMasterMixBlock`；③ 旧测试夹具/历史 `.md`（如 `huvec-tube.md`、`rt-qpcr.md`）通过适配器无损映射为只读/可升级的统一模型，彻底消灭两套平行渲染器。<br>**B · 长期并行维护两套 `group_mastermix` UI 与求值逻辑**。 | **推荐 A**：遵循铁律 4（单一权威内核），消除 `renderMastermixVisualEditor` 与 `vizui/mastermix_block.go` 长期功能漂移。 |
| **D-005A-4** | **`serial_dilution` 溶剂（DMSO）携带计算是否显式新增可选 `stock_conc` 字段？** | **A（推荐）· 新增可选 `stock_conc`（母液原浓度）+ 显式按需展开「溶剂/DMSO 追踪」折叠行**：默认界面零负担不展示 DMSO 参数；开启溶剂追踪后，必填 `stock_conc`（如 `10 mM`）与 `stock_solvent_pct`（如 `100% DMSO`），按真实稀释比 `TopConc / StockConc` 精确计算每级溶剂终浓度，绝不再用 `TopConc × DF` 猜测母液浓度。<br>**B · 始终假设母液浓度等于 `TopConc × DF`**（药筛高倍稀释场景结果严重失真）。 | **推荐 A**：严格遵守铁律 3（零猜测），准确拦截药筛细胞毒性（如 `>0.5% DMSO`）。 |
| **D-005A-5** | **`aliquot_transfer` 同源多行分装的 `DeadVolumeKind` 扣减规则** | **A（推荐）· 语义区分扣减**：`unrecoverable_holdup`（管底死体积）按唯一 `SourceID` 仅计 1 次（取同源行最大申报值，若同源行 `StockVolUL` 不一致则触发 `source_stock_conflict` 硬阻断）；`pipetting_loss`（移液挂壁损耗）按每行/每支目标分装管累计；两者并存时透明分项列示。<br>**B · 全部按行简单叠加**（多分支拆管时虚增死体积导致误报超支）。 | **推荐 A**：忠实反映真实移液物理守恒，避免多分支实验（如 WB + qPCR 同管分装）误阻断。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 1.1 核心目标（In-Scope）
1. **8 个计算与配液组件 100% 真交互闭环**：彻底补齐 `group_mastermix`、`aliquot_transfer`、`molarity_calc`、`centrifuge_calc`、`reagent_budget` 的完整原地表单编辑能力，与 `seeding`、`ratio_dilution`、`serial_dilution` 达到同等生产级精度。
2. **单一权威数学内核零旁路**：所有前端渲染、`SciGraph` 摘要、CLI 校验、Run 预检与备料速记本汇总 100% 经过 `AsterCore/scimath` + `AsterCore/asterdoc` 唯一求值函数，消灭 `calc_eval.go` 绕过 Wave 4 与双轨求值漂移。
3. **表单稳定性继承 `FS-2026-005`**：全族 8 组件统一「独立 `RevSig` + `LastSelfHash` 防自回声 + `focusedKey` 保护 + `wave1FieldPair` 原子防拆行 + 中文 IME 护栏」，连续输入数字/小数点/逗号/中文名称 0 丢焦、0 跳光标、0 拆行。
4. **物理守恒与台面安全红线**：严格守卫细胞计数未测≠0%、微体积移液下限、补水守恒与防溢体积、模板单孔剥离、死体积不双算、摩尔纯度/盐型/密度守恒、转子 RPM/RCF 机械上限与试剂库存真实校验（库存绑定消费 `XC-2026-006`）。

### 1.2 成熟产品对标矩阵
| 能力维度 | 行业标杆 | AsterLab 吸收并超越的设计 |
|---|---|---|
| 容器联动与配方计算 | Benchling Protocol Calculators | 绑定上游 `plate`/`slide_rack`/`gel_lanes` 后自动按目标作用域（含细胞孔/排除阴性对照/指定组别/抗体面板）实时重算总体系；无容器时无缝切换「独立手动」 |
| 预混液与顺序守恒 | NEB / Thermo Master Mix Calculator | 严格保留科研人员台面加样顺序（先水后酶）、模板单孔剥离不入总管、自动补足水相（`balance_water`）并在超总体积时硬阻断 |
| 摩尔/离心精密换算 | GraphPad QuickCalcs / Eppendorf Rotor | 支持纯度（`PurityPct`）、盐型系数（`SaltFactor`）、液体密度（`DensityGPerML` → 直接输出移液 `µL`）及常见转子半径预设与机械上限阻断 |
| 几何化直觉表达 | AsterUI `geo` 原语体系 | 用 `geo.RatioBar`（含余量斜线 `Overfill`）、`geo.DensityMeter`（梯度衰减/转子负荷）、`interact.ScrubTrack`（直拖调余量）替代冗长表格墙 |

### 1.3 明确不做（Non-Goals）
- 不在本族重复定义 `plate` 96 孔板交互（见 [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)）或曲线拟合/统计分析（见 [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)）。
- 不在本族重复定义 `reagent_budget` 与 Vault `pantry.jsonl` 的底层存储、冲突合并与快照冻结机制（全权指向 [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) 与 [`FS-2026-015`](FS-2026-015-pantry-reagents.md)）。
- 不在本族重复定义滑轨/拖拽与外层编辑器文本拖选的仲裁状态机（全权指向 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)）。
- 不做重型化学结构式绘制、CAS 在线爬虫或全院 ERP 采购审批。

---

## 2. 外环：面包板业务流（6 步回路）+ 8 列标准纯 `.md` Schema 契约表

### 2.1 六步业务回路（Places → Affordances → Connections）

1. **入口触点（含互斥规则）**：
   - 底部浮条 `+` / 行首 `/` / 右键 `插入 ▸ 计算配制` / 组件浏览器（`component_browser.go`）插入 8 类任意组件；
   - 计算器顶栏「计算场景」下拉菜单（统一纳入 6 个 `calculator@1` 形态，不含 `data_table@1` 的 `aliquot_transfer`/`reagent_budget`）；
   - **插入即渲染不变量**（继承 `FS-2026-005`）：插入后经 `EnsureBlockTrailingNewline` 强制光标落至 `CloseLine + 1`，首帧即渲染完整交互表单卡片，零 YAML 闪现；
   - **互斥规则**：场景下拉菜单、转子预设选择器、Pantry 绑定选择器由同一弹出层互斥管理，打开新弹出层自动收起旧层。
2. **前置防呆**：
   - 所有数值输入实行「本地草稿 Signal + 非法态字段级单行中文提示 + 保留用户输入绝不清空」；
   - 负体积、0 分子量、稀释倍数 ≤ 1、非补水组分总和超过单反应体积、分装需求超母液总量、转子超速均在计算前拦截，不输出伪造体积或负数稀释液。
3. **过程反馈（`>300ms` 真实进度/可取消）**：
   - 本地 8 类数学求值均 `< 1 ms` 同步即时响应，关键结果数字带 `motion.NumericRoll()` 平滑滚动过渡；
   - `reagent_budget` 触发异步 Vault Pantry 刷新/批号核验超过 `300ms` 时显示行内轻量进度并支持取消与过期回调丢弃（细节见 `XC-2026-006`）。
4. **终态收敛（原子写回纯 `.md`）**：
   - 所有参数修改经 `v.emitModuleSelfEdit(moduleID, patch)` 原子写回对应 ```` ```asterlab ```` 围栏块，同步登记 `LastSelfHash` 屏蔽自身回声，绝不中途停在「界面显示新值、磁盘还是旧值」的撕裂态；
   - 写回序列化器在 `ev.Valid == false` 时仅保留用户已合法字段与原始输入，绝不覆写为 `0`。
5. **ERP 可恢复错误**：
   - 明确告知「出了什么物理/校验问题 + 你的已填参数已安全保留 + 下一步如何修正」（例如：「母液浓度不足：需取悬液 1200 µL 超过总体系 1000 µL；已保留当前计数，请离心浓缩原液或下调每孔目标细胞数」）；
   - 一切错误文本 100% 面向科研人员的中文自然语言，零英文原始异常、零内部编号。
6. **跨表面同步**：
   - 本族任意参数保存后，同帧更新：同文档下游 `@calc.<id>.<key>` 依赖块、右侧「备料速记本」（`FE-2026-010`）、分屏同文档视口（不抢焦）、Run 态台面执行卡片（`FS-2026-009`）与 `SciGraph`；
   - 上游 `plate` / `group_table` 孔数变化时，通过 `afterInlineModuleMutation`（`view.go:6412`）自动刷新未处于编辑态的关联计算器 `RevSig`。

### 2.2 八列标准纯 `.md` Schema 契约表（8 组件全量）

| # | 组件标识 | 纯 `.md` 围栏 `kind@schema` & 判别键 | 核心字段清单（YAML 权威键） | 权威归属（Go） | 默认值与省略策略 | 后端物理与安全校验红线 | 向后兼容策略 |
|---|---|---|---|---|---|---|---|
| 1 | `seeding` | `calculator@1`<br>`mode: seeding` | `plate_ref`/`container_ref`, `inputs.{source_mode, target_scope, group_ids, explicit_wells, layer_filter, exclude_roles, target_well_count, square_counts[], dead_counts[], dilution_factor, chamber_volume_ml, min_viability_warn_pct, actual_stock_cells_per_ml, available_stock_volume_ul, target_cells_per_well, volume_per_well_ul, overage_pct, min_pipette_warn_ul}` | `scimath/seeding.go` + `asterdoc/calc_eval.go` | `chamber_volume_ml=1e-4`, `min_viability_warn_pct=90`, `dilution_factor=1`, `overage_pct=10`, `min_pipette_warn_ul=1.0` | 无实测计数时严禁伪造体积（`draft_waiting_count`）；`dead_counts` 省略时活率为 `nil`（非 0%/100%）；`stockUL > totalUL` 阻断；`stockUL > available` 阻断 | 兼容仅含 `inputs` 无 `plate_ref` 的手动草稿与 Run 阶段 `RunCellCountOverride` |
| 2 | `ratio_dilution` | `calculator@1`<br>`mode: ratio_dilution` | `plate_ref`/`container_ref`, `inputs.{source_mode, target_scope, group_ids, explicit_wells, layer_filter, exclude_roles, target_well_count, ratio_denom, volume_per_target_ul, overage_pct, stock_label, diluent_label, min_pipette_warn_ul}` | `scimath/seeding.go` + `asterdoc/calc_eval.go` | `ratio_denom=10`, `volume_per_target_ul=100`, `overage_pct=10` | 禁止把负稀释液钳位为 `0`；`ratio_denom < 1` 物理不可能硬阻断；支持按 `stain_panel` 抗体面板过滤 `rack_1d` 滴加区并默认排除阴性对照 | 兼容已有 `ratio_denom > 1` 文档，放开并清晰标注 `1:1`（母液原液使用）语义 |
| 3 | `serial_dilution` | `calculator@1`<br>`mode: serial_dilution` | `serial_mode`, `inputs.{top_conc, conc_unit, dilution_factor, steps_count, step_volume_ul, dead_volume_ul, replicates, include_zero, mode, target_wells[], stock_conc, stock_solvent, stock_solvent_pct, diluent_solvent_pct, max_solvent_pct, min_pipette_warn_ul}` | `scimath/serial_dilution.go` + `scimath/solvent.go` + `asterdoc/calc_eval.go` | `mode="minimal_waste"`, `replicates=1`, `dead_volume_ul=0`, `conc_unit="µM"` | 逆向体积守恒保证每级保留 `availAssay + deadVol`；`minimal_waste` 末级弃液为 0，`equal_volume_discard` 各级等保留；溶剂追踪须基于真实 `stock_conc`；空白级不接收上级转移 | 兼容旧顶层 `dilution_factor`/`steps_count`/`stock`/`volume_per_unit`（通过 `normalizeSerialDilutionInputs` 无损读取） |
| 4 | `group_mastermix` | `calculator@1`<br>`mode: group_mastermix` | `plate_ref`, `sample_count`, `volume_per_unit`, `excess_ratio`, `inputs.{source_mode, preset_name, reaction_count, reaction_vol_ul, overage_pct, target_scope, group_ids, layer_filter, exclude_roles, min_pipette_warn_ul}`, `components[].{id, name, step_order, comp_mode, per_rxn_ul, stock_conc, final_conc, conc_unit, stock_unit, final_unit, stock_percent, target_percent, role, exclude_from_mastermix, note}` | `scimath/mastermix.go` + `asterdoc/mastermix.go` | `reaction_vol_ul=20`, `overage_pct=10`, `comp_mode="fixed_vol"` | 严格保留用户 `step_order` 加样序；最多 1 个 `balance_water` 行；非补水总和 `> reaction_vol_ul` 硬阻断；`exclude_from_mastermix: true` 剥离总预混管；跨单位浓度走 `scimath.Convert` | 旧 `ratio`/`volume_per_unit` 历史文档（`huvec-tube.md` 等）无损适配进同一 `EvalMasterMixBlock` 引擎 |
| 5 | `aliquot_transfer` | `data_table@1`<br>`schema_id: aliquot_transfer` | `source_ref`, `columns[]`, `rows[].{row_id, source_id, sample_id, parent_sample_id, stock_vol_ul, dead_vol_ul, dead_volume_kind, aliquot_vol_ul, dest_count, dest_ids[], dest_ids_text, target_branch, confirmed, actual_drawn_ul}` | `asterdoc/aliquot_transfer.go` | `dead_volume_kind="unrecoverable_holdup"` | 单行与同源累计体积守恒硬阻断；目标管 ID 全局去重硬阻断；`unrecoverable_holdup` 按同源管计 1 次、`pipetting_loss` 按次计；同源 `StockVolUL` 冲突阻断；实吸量累计超母液阻断 | 兼容仅填 `dest_ids_text` 逗号串或 `dest_ids` 数组 |
| 6 | `molarity_calc` | `calculator@1`<br>`mode: formula`<br>`inputs.calc_preset: molarity` | `formula`, `result_unit`, `inputs.{calc_preset, conv_mode, solute_name, mw, conc_mm, vol_ml, mass_mg, percent_wv, conc_mg_ml, purity_pct, salt_factor, density_g_ml}` | `scimath/wave6_calcs.go` + `asterdoc/wave6_calculators.go` | `conv_mode="mass_from_molarity"`, `purity_pct=100`, `salt_factor=1` | 4 模式精确摩尔/质量体积守恒（含纯度除法校正 `pureMass/purity`、有效分子量 `MW × SaltFactor`、液体密度 `MassMG/DensityGPerML → µL`）；全字段拒绝 `NaN/Inf`/负值 | 兼容缺省 `purity_pct`/`salt_factor`/`density_g_ml`/`conc_mg_ml` 的旧 `.md` 块 |
| 7 | `centrifuge_calc` | `calculator@1`<br>`mode: formula`<br>`inputs.calc_preset: centrifuge` | `formula`, `result_unit`, `inputs.{calc_preset, conv_mode, rotor_name, r_mm, rpm, rcf, max_rotor_rpm, max_rotor_rcf, duration_min, temp_c}` | `scimath/wave6_calcs.go` + `asterdoc/wave6_calculators.go` | `conv_mode="rcf_to_rpm"`, `r_mm=85`, `max_rotor_rpm=15000` | 精确公式 $\text{RCF} = 1.118 \times 10^{-5} \cdot r_{\text{cm}} \cdot \text{RPM}^2$ 与逆变换；`r_mm > 0`、`RPM/RCF >= 0`；独立校验并同时报告 `MaxRotorRPM` 与 `MaxRotorRCF` 超限；Run 态预检硬阻断 | 兼容未填写 `max_rotor_rcf` 的旧 `.md` 块 |
| 8 | `reagent_budget` | `data_table@1`<br>`schema_id: reagent_budget` | `columns[]`, `rows[].{item_id, name, pantry_uri, required_qty, available_stock, unit, stock_unit, critical, verified_lot, confirmed, snapshot_at}` | `asterdoc/wave6_calculators.go` + [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) | `critical=false`；已绑定项设计态实时拉取 `pantry.jsonl`，封存态冻结快照 | `scimath.Convert` 统一单位后再比较需求量 vs 库存；跨量纲硬阻断并提示；关键物料（`critical: true`）缺口阻断 Run 启动；严禁因改需求量静默扣库存 | 兼容纯静态 `available_stock` 离库 `.md` 降级可读 |

### 2.3 科学 × UX 耦合契约（全族 8 组件，对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

#### ① 引用公理清单（全族适用）
| 组件 | 受约束公理条款 |
| :--- | :--- |
| `seeding` | `SCI-001`（分度/单位）、`SCI-002`（未测≠0、计数仪直录+血球双入口、零静默篡改）、`SCI-003`（容器作用域隔离）、`SCI-005`（活率未测≠0%/100%、克制提示） |
| `ratio_dilution` | `SCI-001`（µL/mL 分度与微体积提示）、`SCI-002`（`1:1` 合法、禁负稀释液钳零、零静默丢参）、`SCI-003`（染色架排除阴性对照）、`SCI-005`（克制表达） |
| `serial_dilution` | `SCI-001`（显式浓度单位下拉 + 移液器分度修约）、`SCI-002`（默认等体积倍比 `equal_volume_discard`、`StockConc` 显式区分、零静默覆写 `0`）、`SCI-005`（克制中性提示） |
| `group_mastermix` | `SCI-001`（浓度单位选择器、跨单位换算、移液分度）、`SCI-002`（严格保序、模板单孔剥离、补水防溢、禁负余量静默钳零）、`SCI-003`（容器/泳道排除 Marker）、`SCI-005`（禁枚举泄漏与红框） |
| `aliquot_transfer` | `SCI-001`（移液分度、µL/mL）、`SCI-002`（`unrecoverable_holdup` 按源管计 1 次 vs `pipetting_loss` 区分、同源累计余量一致）、`SCI-005`（目标管唯一防串管、禁内部 ID/英文泄漏） |
| `molarity_calc` | `SCI-001`（多量级单位切换 `nM–M`/`µL–L`/`µg–g`、`MW g/mol`、天平/移液分度）、`SCI-002`（纯度/盐型/密度守恒、4 模式精准命名、零抹零）、`SCI-005`（称重 `<1 mg` 提醒、Run 全参数预检） |
| `centrifuge_calc` | `SCI-001`（`r_max (mm)`、整数 RPM/×g 千分位）、`SCI-002`（双向换算与温度空值=室温≠`0°C`）、`SCI-005`（`MaxRotorRPM` + `MaxRotorRCF` 双上限设计警示与 Run 硬阻断、温区软警） |
| `reagent_budget` | `SCI-001`（`scimath.Convert` 跨单位比对、跨量纲显式阻断、受控单位选择）、`SCI-002`（绑定库存只读投影、禁静默扣库存）、`SCI-005`（零 `pantry://`/`库存://` 泄漏、实时真库存校验、批号溯源） |

#### ② 内核 ↔ UI 字段映射矩阵（全族 8 组件关键契约）
| 组件 | 主面板露出 | 折叠进阶 / 条件露出 | 明确不暴露 / 只读 |
| :--- | :--- | :--- | :--- |
| `seeding` | 血球 4 格 + **计数仪直录 `ActualStockCellsPerML`** + `AvailableStockVolumeUL`、接种目标/单孔体积/余量 | `ChamberVolumeML` (`1e-4 mL`)、`MinViabilityWarnPct` (`90%`)、`MinPipetteWarnUL` (`1.0 µL`) | `Multiplier`（派生只读） |
| `ratio_dilution` | 比例 `1:N`（允许 `1:1`）、单孔体积、余量、目标来源 | `StockLabel`/`DiluentLabel`、`MinPipetteWarnUL` (`1.0 µL`) | `Mode`（恒 `simple_dilution`） |
| `serial_dilution` | `TopConc` + `ConcUnit` 下拉、`StockConc`（选填）、`DF`、`Steps`、`每步 µL`、`死体积 µL`、`等体积倍比 \| 省液逆推`、`含空白` | `Replicates`/`TargetWells`（随孔板）、溶剂 DMSO 追踪 | — |
| `group_mastermix` | 反应数/单孔体积/余量、组分表（`comp_mode` 含 `%`）、**浓度 `StockUnit`/`FinalUnit` 下拉**、容器绑定栏 | `MinPipetteWarnUL` (`1.0 µL`)、`Role`/`Note` | 内部 `Component.ID` |
| `aliquot_transfer` | 来源/母液/死体积类型/分装规格/目标管、**同源累计余量** | `SampleID`/`ParentSampleID`；Run 态露 `ActualDrawnUL`/`Confirmed` | 内部 `Row.ID` (`tx-N`) |
| `molarity_calc` | `MW (g/mol)`、**浓度/体积/质量多量级单位下拉**、修正 4 模式名（`质量 \| 浓度 \| % w/v \| mg/mL→mM`） | `PurityPct`、`SaltFactor (×)`、`DensityGPerML (g/mL)` | 派生 `MolarityM`/`MassG` 自动换算展示 |
| `centrifuge_calc` | `r_max (mm)`、双向 `×g ↔ RPM`、`MaxRotorRPM` & `MaxRotorRCF`、`DurationMin`、`TempC`（空=室温） | 预设含 `F45-24-11` / `A-4-62` / `FA-45` / 96 孔板转子 `A-2-MTP` | `RadiusCM`（内部换算） |
| `reagent_budget` | 名称、受控单位下拉、需求量、库存（绑定只读）、缺口/量纲阻断提示 | `VerifiedLot`（批号）、Pantry 绑定选择器 | `PantryURI`（绝不展示） |

#### ③ 默认模式与台面心智声明
- **`seeding`**：血球计数与计数仪直录双入口并列，未测绝不给假体积。
- **`ratio_dilution`**：默认 `1:N` 简单工作液稀释，放开 `1:1` 原液分装。
- **`serial_dilution`**：默认 **`equal_volume_discard`（等体积倍比）**，全程固定枪程；`minimal_waste` 为进阶省液选项。
- **`group_mastermix`**：默认 Wave 4 顺序配方（先水→缓冲→引物→酶，模板单孔直加剥离总管）。
- **`aliquot_transfer`**：默认 `unrecoverable_holdup`（管底死体积按唯一母管仅扣 1 次），所有余量按「同源母管累计」口径呈现。
- **`molarity_calc`**：默认 `mass_from_molarity`（已知摩尔浓度求称重），纯度/盐型/密度折叠按需展开。
- **`centrifuge_calc`**：默认 `rcf_to_rpm`（文献写 `×g` 求 `RPM`），默认转子带齐 `15,000 RPM / 21,300 ×g` 双上限；温度留空代表室温。
- **`reagent_budget`**：已绑定项默认实时库存只读投影，封存态冻结历史快照。
- **全族台面信息层级（对齐 `SCI-005.4` / `SCI-005.5`）**：输入区统一采用 `.split-zones` 与列对齐 `.param-grid`（互斥来源收口为分段开关）；结果表严格执行三层分权——**P1 操作主量**（`serial_dilution` 的「移入」「稀释液」、`group_mastermix` 的「总管」、`seeding`/`ratio_dilution` 的「配制用量」、`molarity_calc` 的主称量/移取、`centrifuge_calc` 的计算目标读数、`reagent_budget` 的「需求量」、`aliquot_transfer` 的「单管」「管数」）加粗主墨色直读；**P2 目标核对**（「目标浓度」「单孔」「占比/说明」「可用余量」「等价换算」）浅灰常规字重降噪；**P3 推算明细**（`serial_dilution` 的「管内总液」「移出/弃液」、`aliquot_transfer` 的「管底死容」「移液损耗」）默认折叠，一键展开核查。

#### ④ 单位、仪器修约精度与零静默覆写统一规范
- **移液器体积（全族共用 `formatPipetteUL`）**：`< 10 µL` 最多 2 位小数、`≥ 10 µL` 最多 1 位小数（去尾零），禁 `216.5625 µL` 与整数截断 `2.5 → 3`。
- **天平质量（`formatMassBenchMG`）**：`< 10 mg` 2 位小数（`< 1 mg` 提示改配母液）、`10–999.9 mg` 1 位小数、`≥ 1000 mg` 显示 `g` 保留 3 位小数。
- **离心读数（`formatIntCommas`）**：`RPM` 与 `×g` 整数 + 千位分隔符；温度留空绝不显示 `0 °C`。
- **零静默覆写红线**：禁用 `formatFloatClean(0) -> "1"`、暂态非法输入抹零、负余量静默钳零、已绑定库存可编辑后被静默覆写；`死体积 = 0` 首帧严格对齐 `deadDraft="0"` 与 `overfillSig=0`。

#### ⑤ 真实湿实验手算演练（Bench Walkthrough — 黄金 L1 夹具）
1. **`serial_dilution`**：`10 mM (10000 µM)` 母液 → `100 µM` 起 `1:2` 六级、每步 `200 µL`、死体积 `0 µL`、等体积倍比 → S1 为 `母液(10000 µM) 4 µL + 稀释液 396 µL`；S2–S6 固定移液 `200 µL`。若 `StockConc == TopConc == 100 µM` → S1 `直接取起始液 400 µL`。
2. **`seeding`**：24 孔板 `50,000 cells/孔`、`500 µL/孔`、`+10%` → 总需 `1.32×10⁶ cells` / `13.2 mL`；血球 `[80,76,84,80]` + 死 `[4,4,4,4]` + `2×` → 活细胞 `1.60×10⁶/mL`（活率 `95.2%`）→ 悬液 `825 µL` + 培养基 `12.38 mL`。
3. **`ratio_dilution`**：16 区 `1:500`、`100 µL/区`、`+20%` → 总 `1,920 µL`（`1.92 mL`），母液 `3.84 µL` + 稀释液 `1,916.2 µL`；边界 `1:1` 合法。
4. **`group_mastermix`**：20 µL qPCR `24` 反应 `+10%`（`×26.4`）：Water `6.4 / 169 µL` + 2× SYBR(`2X→1X`) `10 / 264 µL` + 引物(`10 µM→400 nM`) 各 `0.8 / 21.1 µL` + cDNA(`2 µL` 单孔直加) → 单管母液 `18 µL/孔`，总管 `475.2 µL`。
5. **`aliquot_transfer`**：同源 `300 µL`、`unrecoverable_holdup = 15 µL`、行 1 `2×80 µL` + 行 2 `1×100 µL` → 累计用 `275 µL`，源管与两行统一显 `余 25 µL`。
6. **`molarity_calc`**：NaCl (`MW 58.44 g/mol`) `150 mM × 500 mL` 纯度 `98%` → 实称 `4.472 g`；EtOH (`MW 46.07`, `0.789 g/mL`) `100 mM × 10 mL` → 移取 `58.4 µL`。
7. **`centrifuge_calc`**：`F45-24-11` (`r_max 85 mm`, `15,000 RPM / 21,300 ×g`) 目标 `12,000 ×g` → `11,237 RPM`；目标 `25,000 ×g` → `16,220 RPM`（超双上限硬阻断）。
8. **`reagent_budget`**：需求 `500 µL` vs 库存 `2.0 mL` → 换算后余 `1.5 mL`；需求 `10 mg` vs 库存 `5 mL` → 显式阻断「量纲不兼容」。

---

## 3. 族内逐组件真源码深度契约（8 组件逐节深审）

### 3.1 `seeding`（细胞计数与接种）

#### ① 真实源码全链路位置
- **数学内核**：`AsterCore/scimath/seeding.go:11-225`（`CellCountInput`, `CountCells`, `OpReadiness`, `CellSeedingInput`, `ComputeCellSeeding`）
- **文档求值与上下文构建**：`AsterCore/asterdoc/calc_eval.go:996-1030`（`EvalCalculatorWithActuals` 分支）、`:1403-1528`（`RunCellCountOverride`, `BuildWave1CellSeedingInputsForContext`）
- **可视化组件**：`AsterCore/vizui/cell_seeding_block.go:22-1360`（`CellSeedingBlockState`, `RenderCellSeedingBlock`, `RenderCellSeedingContent`, `renderCellSeedingCompact`, `renderCellSeedingInner`）
- **宿主编辑器接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_ops.go:4625-4797`（`wave1SeedingDataSig`, `renderWave1SeedingCalculator`）

#### ② 完整字段 / 操作清单
- **来源绑定区**（`renderCalcBindingBarWithFocus`）：`关联容器 / 独立手动` 切换、关联容器选择（`plate` / `dish` / `rack`）、目标作用域（`含细胞孔` / `全部占用孔` / `排除阴性对照` / `指定组别` / `手动孔位`）、组别多选胶囊、手动孔位 CSV（`B2, B3, C4`）、手动目标孔数。
- **左区（实测计数）**：各大格活细胞（逗号/空格/顿号分隔整数数组 `square_counts`）、死细胞可选（`dead_counts`）、计数稀释倍数（`dilution_factor`）、**补齐**：直接录入活细胞浓度（`actual_stock_cells_per_ml`）、可用原液体积可选（`available_stock_volume_ul`）、高级参数折叠（计数腔体积 `chamber_volume_ml` 默认 `1e-4 mL`、低活率警示线 `min_viability_warn_pct` 默认 `90%`）。
- **右区（接种配液）**：每孔目标细胞数（`target_cells_per_well`）、单孔接种体积（`volume_per_well_ul`）、配制余量百分比（`overage_pct`）；几何输出：`geo.RatioBar`（细胞悬液 vs 培养基 + 斜线余量）+ 精确等式 `V_悬液 + V_培养基 = V_总混悬液`。

#### ③ 后端科学铁律守卫
1. **未测计数 ≠ 0**：`ActualStockCellsPerML == nil` 且无有效 `SquareCounts` 时返回 `OpReadinessDraftWaitingCount`（`seeding.go:195-198`），仅计算总需细胞数与总混悬液体积，**绝不伪造悬液/培养基体积**。
2. **未测死细胞 ≠ 100% 或 0% 活率**：省略 `DeadCounts` 时 `ViabilityPct` 与 `TotalCellsPerML` 严格为 `nil`（`seeding.go:40-42, 98`）；活+死总数为 0 时 `0/0` 不可判定，`ViabilityPct` 保持 `nil`（`:110-111`）；`len(DeadCounts) != len(SquareCounts)` 硬拒（`:63-66`）。
3. **物理解约束守卫**：`stockUL = TotalCellsNeeded / stock * 1000`；若 `stockUL > TotalSuspensionUL` 返回 `OpReadinessInvalidTooDilute`（浓度过稀，不可把培养基钳位为 0！`:206-210`）；若 `AvailableStockVolumeUL != nil && stockUL > *AvailableStockVolumeUL` 返回 `OpReadinessInvalidInsufficientStock`（`:211-216`）。
4. **微体积移液警报**：`0 < stockUL < minPipette` 触发 `MicroPipetteWarn`（`:217-220`），前端必须以中文自然语言提示（禁止直吐英文 `Warnings[0]`）。

#### ④ 当前源码实查缺口
- `widget_ops.go:4726-4795` 与 `wave1SeedingDataSig`（`:4625-4637`）遗漏序列化 `actual_stock_cells_per_ml`、`available_stock_volume_ul`、`chamber_volume_ml`、`min_viability_warn_pct`、`min_pipette_warn_ul`。
- `cell_seeding_block.go:1172-1190` 完整态（非 Compact）缺失「直接录入活细胞浓度」与「可用原液体积」输入框，仅 Compact 模式（`:884`）可直录浓度。
- `widget_ops.go:4655, 4702` 在 `buildErr != nil`（如关联孔板暂时为 0 孔）时未保留原输入值，将零值 `inputs.Seed` 传给 `SyncFromExternal` 覆盖用户草稿。
- `cell_seeding_block.go:859, 871, 1314, 1334` 直接渲染 `scimath/seeding.go:208, 214, 219` 英文错误信息，未做中文本地化映射。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005A-SEED-1` | 插入 `seeding` → 切 `独立手动` 输入 `24` 孔 → 活细胞大格逐字键入 `"75, 76, 74, 75"` → 稀释倍数改 `"2"` | 0 次丢焦、活细胞浓度 `1.50×10⁶ cells/mL`、写回 `.md` `square_counts: [75,76,74,75]` 与 `dilution_factor: 2` |
| `T-005A-SEED-2` | 补录死细胞 `"10, 12, 11"`（长度 3 ≠ 4）→ 再补 `", 9"` | 长度不等时即时中文报错且不清零草稿；补齐 4 格后活率 `87.7%` 触发低活率警告（`<90%`） |
| `T-005A-SEED-3` | 清空血球计数，在「活细胞浓度」输入 `"5e4"`（过稀）→ 改为 `"2e6"` + 可用原液 `"50"` µL | 分别触发中文「浓度过稀」与「可用原液不足」阻断；改为 `"500"` µL 后正常出 `Stock + Media = Total` 并落盘 `actual_stock_cells_per_ml` |
| `T-005A-SEED-4` | 切回 `关联容器` 选中空 96 孔板（0 孔）→ 在孔板涂 12 个含细胞孔 | 0 孔时展示中文目标空位提示且**不清空**已有每孔细胞数/单孔体积；涂 12 孔后自动重算为 12 孔 |

---

### 3.2 `ratio_dilution`（比例工作液配制 `1:N`）

#### ① 真实源码全链路位置
- **数学内核**：`AsterCore/scimath/seeding.go:227-290`（`RatioDilutionInput`, `RatioDilutionResult`, `ComputeRatioDilution`）
- **文档求值与构建**：`AsterCore/asterdoc/calc_eval.go:1032-1050`、`BuildWave1RatioInputForContext`（`:1535-1565`）
- **可视化组件**：`AsterCore/vizui/ratio_prep_block.go:20-1105`（`RatioPrepBlockState`, `RenderRatioPrepBlock`, `RenderRatioPrepContent`, `renderRatioPrepCompact`, `renderRatioPrepInner`）
- **宿主编辑器接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_ops.go:4639-4651`、`renderWave1RatioCalculator`（`:4799-4953`）

#### ② 完整字段 / 操作清单
- **来源绑定区**：`关联容器 / 独立手动`、容器选择（支持 `plate` 孔位与 `rack_1d` 染色架区域，选 `rack_1d` 自动默认 `ScopeExcludeNegativeControls`）、目标作用域、组别多选、手动孔位、`stain_panel` 抗体/指标层筛选（`ratio_prep_block.go:805-846`）。
- **核心参数**：稀释比例 `1 : N`（`ratio_denom`）、单孔/单区用量（`volume_per_target_ul`）、配制余量直拖滑轨（`interact.ScrubTrack` `overage_pct`）+ 紧凑态文本输入、**补齐**：母液/稀释液自定义标签（`stock_label`/`diluent_label`）行内可编辑。
- **输出**：`geo.RatioBar`（母液占比 vs 稀释液占比 + 余量斜线）+ 融合等式 `V_母液 + V_稀释液 = V_工作液` + 微体积提醒。

#### ③ 后端科学铁律守卫
1. **绝不钳位负稀释液**：`RatioDenom < 1`（目标浓度高于母液）严格返回 `Valid: false`（`seeding.go:286-288`），绝不输出 `DiluentVolumeUL = 0`。
2. **抗体染色架阴性对照自动排除**：当绑定 `rack_1d` 玻片染色架时默认启用 `ScopeExcludeNegativeControls`（`ratio_prep_block.go:725-728`），防止一抗配液把无一抗阴性对照区错算进用量。
3. **微体积移液警报**：`0 < StockVolumeUL < minPipette` 触发 `MicroPipetteWarn`（`seeding.go:285`），提示先做二次中间稀释或提高配制余量。

#### ④ 当前源码实查缺口
- **原子防拆行回归遗漏**：`ratio_prep_block.go:849-881` 完整态把 `ui.Text("稀释比例 1 :")`、`ui.Text("单孔用量(µL)")` 与输入框平铺进 `Wrap` 行，未包裹 `wave1FieldPair`！
- **丢焦隐患**：`ratio_prep_block.go:696` 调用 `renderCalcBindingBar`（未用 `WithFocus`），`:851, :867` 用无 `OnFocus` 的 `wave1CompactInput`，`focusedKey` 永远为空，外部同步必覆盖草稿；且 `:853-856` 在解析失败时把 `val`（`0`）直接写入 `st.Input.RatioDenom`！
- **边界冲突**：`scimath/seeding.go:286` 允许 `1:1`（`>= 1`），但 `calc_eval.go:1537` 与 `ratio_prep_block.go:204, 853` 强制 `> 1`；且 `ScrubTrack`（`:985-1006`）需接入 `XC-2026-005` 手势租约防止拖动时触发外层编辑器选区。
- **未透传字段**：`widget_ops.go:4886-4890` 未保存 `min_pipette_warn_ul`，也不支持界面修改 `stock_label` / `diluent_label`。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005A-RATIO-1` | 切 `独立手动` 输入 `16` 孔 → 键入稀释比例 `"500"`、单孔 `"100"` → 拖动 `ScrubTrack` 余量至 `20%` | 母液 `3.84 µL` + 稀释液 `1916.16 µL` = `1.920 mL`；拖动期 0 外层文本选区激活（`XC-2026-005`），松手原子落盘 |
| `T-005A-RATIO-2` | 将稀释比例改为 `"0.5"` → 再改为 `"5000"`（母液 `<1 µL`） | `"0.5"` 阻断且保留输入框内容 `"0.5"` 不清零；`"5000"` 输出 `0.38 µL` 并展示微体积中文警示 |
| `T-005A-RATIO-3` | 绑定含 2 个 `stain_panel`（`COL1`/`OCN`）及 2 个无一抗阴性对照区的 `slide_rack` → 切 `COL1` 面板 | 自动排除阴性对照区，孔/区数精确等于 `COL1` 实验区数 |

---

### 3.3 `serial_dilution`（系列稀释梯度）

#### ① 真实源码全链路位置
- **数学内核**：`AsterCore/scimath/serial_dilution.go:12-196`（`SerialDilutionInput`, `SerialDilutionStep`, `SerialDilutionResult`, `ComputeSerialDilution`）+ `AsterCore/scimath/solvent.go:8-81`（`ComputeSolventCarryover`）
- **文档求值**：`AsterCore/asterdoc/calc_eval.go:577-735`（同时涵盖新版 `top_conc` 与旧版 `volume_per_unit` 比值阶梯）
- **可视化组件**：`AsterCore/vizui/serial_dilution_block.go:18-888`（`SerialDilutionBlockState`, `RenderSerialDilutionBlock`, `renderSerialDilutionCompact`）
- **宿主编辑器接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_ops.go:2001-2120`（`normalizeSerialDilutionInputs`, `renderWave2SerialDilutionCalculator`）

#### ② 完整字段 / 操作清单
- **核心参数**：起始浓度（`top_conc`）、**补齐**：浓度单位（`conc_unit` 可编辑选择器 `µM / nM / ng/mL / µg/mL / mg/mL / X`）、稀释倍数（`dilution_factor`）、梯度步数（`steps_count`, `2–12`）、每步需求体积（`step_volume_ul`）、每级死体积（`dead_volume_ul` + `ScrubTrack` 余量联动）、**补齐**：每级复孔数（`replicates`）、计算模式切换（`最省母液 minimal_waste` ↔ `等量弃液 equal_volume_discard`）、含空白对照开关（`include_zero`）。
- **高级折叠（按需展开）**：溶剂/DMSO 携带追踪（`stock_conc`、`stock_solvent`、`stock_solvent_pct`、`diluent_solvent_pct`、`max_solvent_pct`）与目标孔位映射（`target_wells`）。
- **几何输出**：逐级浓度衰减 `geo.DensityMeter`（冷钴蓝透明度梯度）+ 精确移液指令（移入 `TransferInUL`、加稀释液 `DiluentUL`、保留 `RetainedUL`、**移出至下一级 `TransferOutUL`**、末级弃液 `DiscardUL`、每级溶剂终浓度 `%`）。

#### ③ 后端科学铁律守卫
1. **双模式精确体积守恒**：
   - `minimal_waste`：从最后一级有效浓度 `i = n-1` 逆推，确保每级移出后精确保留 `AvailableForAssayUL + DeadVolumeUL`，末级弃液严格为 `0`（`serial_dilution.go:124-130`）；
   - `equal_volume_discard`：每级等量移液 `retained / (DF - 1)`，末级显式标出 `DiscardUL`（`:111-122`）。
2. **空白管物理隔离**：`IncludeZero == true` 时空白级 `TransferInUL == 0`、`DiluentUL == retained`、`TransferOutUL == 0`，**倒数第二级（最后有效浓度）绝不向空白管转移液体**！
3. **微体积移液警报**：任一级 `TransferInUL < minPipette` 触发该行高亮与顶部警示。
4. **溶剂携带守卫（`solvent.go`）**：当启用溶剂追踪时，基于**真实 `StockConc`**（而非 `TopConc × DF`）计算每级 `FinalSolventPct`；若稀释液未匹配母液溶剂比例（`|diluentPct - topFinalPct| > 1e-6`）触发 `SolventDriftDetected` 警示；若超显式 `MaxSolventPct` 触发超限告警。

#### ④ 当前源码实查缺口
- **`P0` 错误移液箭头**：`serial_dilution_block.go:710-712` 显示 `stp.TransferUL`（`TransferInUL`）而非 `TransferOutUL`，且指向空白级 `0 (blank)`！必须改为仅在 `stp.TransferOutUL > 0` 时渲染 `↓ 移出 %s µL 至下一梯度`。
- **`P0` 溶剂母液浓度假设失真**：`scimath/serial_dilution.go:173` 硬编码 `in.TopConc * in.DilutionFactor` 为母液浓度；`calc_eval.go:626-636` 与 `serial_dilution_block.go:119-127` 完全未透传溶剂字段、`Mode` 与 `TargetWells`。
- **`P1` 同文档多实例 Key 冲突 + 重建丢焦**：`widget_ops.go:2093-2106` 未赋值 `st.ID = moduleID`、签名变化直接 `NewSerialDilutionBlockState` 销毁焦点、`st.ValidationErr = sdCheck.ErrorMsg` 泄漏原始英文、`st.ReadOnly = v.ReadOnly` 忽略 `editableDesign`。
- **`P1` 紧凑态拆行与无焦点保护**：`serial_dilution_block.go:847-883` 未用 `wave1FieldPair`、无 `OnFocus`、Key 缺 `st.ID`。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005A-SD-1` | 同文档插入 2 个 `serial_dilution` → 在第 1 个键入 `top=100, DF=3, steps=6, vol=100, dead=20, include_zero=true` | 两实例 Key 独立零冲突；第 1 级移入 `TransferIn` ≠ 移出 `TransferOut` 时箭头精确显示 `TransferOutUL`；S6→`0 (blank)` 无转移箭头 |
| `T-005A-SD-2` | 切换 `equal_volume_discard` 模式并设 `replicates=3` | 每级 `Retained = 320 µL`、`TransferIn = TransferOut = 160 µL`、S6 `Discard = 160 µL`，体积守恒误差 `< 1e-6` |
| `T-005A-SD-3` | 展开溶剂追踪：母液 `10 mM`（`100% DMSO`）、顶浓度 `10 µM`、`diluent_solvent_pct=0%`、`max_solvent_pct=0.05%` | S1 终浓度精确 `0.1% DMSO`（非 `33.3%`），触发 `SolventDriftDetected` 与 `ExceedsTolerance` 中文告警 |

---

### 3.4 `group_mastermix`（Master Mix 预混液）

#### ① 真实源码全链路位置
- **数学内核**：`AsterCore/scimath/mastermix.go:11-303`（`MasterMixComponentMode`, `MasterMixComponent`, `MasterMixInput`, `MasterMixPlan`, `EvalMasterMix`）
- **文档模型与序列化**：`AsterCore/asterdoc/mastermix.go:10-334`（`MasterMixBlockModel`, `IsWave4MasterMixCalculator`, `ParseMasterMixFromCalculator`, `EvalMasterMixBlock`, `SerializeMasterMixToCalculator`）
- **旧版求值分叉点**：`AsterCore/asterdoc/calc_eval.go:460-575`（**缺口：未调用 `EvalMasterMixBlock`**）
- **可视化组件**：`AsterCore/vizui/mastermix_block.go:16-373`（`MasterMixState`, `RenderMasterMixBlock`, `RenderMasterMixContent`, `swapMasterMixComponents`）
- **宿主编辑器接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave4_editors.go:164-195`（`renderWave4MasterMix`）+ `widget_ops.go:967-992, 1031-1038, 4957-5181`（旧版 `renderMastermixVisualEditor` 分叉）

#### ② 完整字段 / 操作清单
- **顶部绑定与体系参数**：`renderCalcBindingBarWithFocus`（**补齐**：关联容器 `plate`/`gel_lanes` + 目标作用域，当绑定凝胶泳道且选 `排除阴性对照` 时自动排除 `standard` Marker 泳道 `asterdoc/mastermix.go:321-333`）、反应数 `ReactionCount` 数值输入（手动模式下可任意输入整数，不再仅 `+4`）、单反应总体积 `ReactionVolUL` 数值输入、余量百分比（`+5% / +10% / +15%` 快捷分段 + 自定义输入）。
- **组分配方表（严格保留 `StepOrder`）**：
  - 每行可原地编辑：加样序号（`↑`/`↓` 调整顺序）、组分名称、计算模式（`固定体积` / `按浓度换算` / `按百分比` / `补足体系水`）、对应参数（`PerRxnUL` 或 `StockConc + StockUnit → FinalConc + FinalUnit` 或 `StockPct → TargetPct`）、角色标签（水/缓冲液/引物/酶/模板）、**单孔单独加入开关**（`ExcludeFromMasterMix`）、删除行；
  - 底部 `+ 添加组分`（支持一键插入模板行/补水行/常规试剂行）。
- **输出**：`geo.RatioBar`（按各组分单反应占比着色，单孔剥离组分中性灰隔离）+ 单管预混母液分装量（`MasterMixPerWellUL` / `MasterMixTotalUL`）+ 逐行 `单反应 µL` & `总量 µL`。

#### ③ 后端科学铁律守卫
1. **严格保留加样顺序**：`EvalMasterMix` 使用 `sort.SliceStable` 按 `StepOrder` 稳定排序（`mastermix.go:116-129`），绝不按字母或体积重排（分子生物实验必须先加水与缓冲液、最后加聚合酶）。
2. **模板单孔剥离不入总管**：`ExcludeFromMasterMix == true` 的组分（如各孔不同 `cDNA Template`）计入 `NonBalanceSumPerRxnUL` 以保证单孔总反应体积准确，但其 `TotalUL = 0` 且**不计入 `MasterMixPerWellUL` 与 `MasterMixTotalUL`**（`mastermix.go:254-259`）。
3. **补水唯一性与防溢体积硬阻断**：最多允许 1 个 `balance_water` 行（`:220-223`）；当非补水组分单反应总和 `> ReactionVolUL + 1e-6` 时设置 `OverVolume = true` 并给出 `BlockingErr`（`:226-229`），**绝不输出负补水量**。
4. **跨单位浓度守恒**：浓度模式自动调用 `scimath.Convert(FinalConc, FinalUnit, StockUnit)`（如 `10 µM → 400 nM`），跨量纲直接阻断，且终浓度不得高于母液浓度（`:169-180`）。

#### ④ 当前源码实查缺口
- **`P0` 求值引擎旁路**：`calc_eval.go:460-575` 遇 Wave 4 `group_mastermix` 未调用 `EvalMasterMixBlock`，导致每个组分被误算为 `totalVol`。
- **`P0` 前端无法编辑配方**：`vizui/mastermix_block.go:90-115` 只能切余量/`+4`/上下移，完全不能增删组分、改浓度/体积/名称、切单孔剥离、改单反应体积或选择绑定孔板；且 `:75` 暴露原始 `ContainerID`。
- **`P1` 双轨分裂与信号裸建**：`widget_ops.go:967-992` 下拉新建的仍是旧格式并落入 `renderMastermixVisualEditor`（`:4983, :4999` 渲染体裸建 `ui.NewSignal`）；`wave4_editors.go:170` 的缓存签名漏了 `TargetRef.ContainerID` 与 `SourceMode`。
- **`P2` 校验缺陷**：`scimath/mastermix.go:104-106` 对负余量静默钳为 0 而非报错；`:156` 未防 `NaN/Inf`。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005A-MM-1` | 插入 `group_mastermix` → 手动改反应数为 `24`、单反应体积 `20 µL`、余量 `10%` → 添加 `Forward Primer (10 µM → 400 nM)` 与 `cDNA Template (2 µL, 单孔单独加入)` | Primer 单反应 `0.8 µL`、总量 `21.12 µL`；cDNA `TotalUL == 0` 且不计入 `MasterMixPerWellUL`（`18.0 µL/孔`）；`EvalCalculator` 与 UI 数值 100% 一致 |
| `T-005A-MM-2` | 把某组分固定体积改为 `25 µL`（超过总反应 `20 µL`） | 立即触发 `OverVolume` 红色阻断，补水行显示 `0 µL` 且不出现负体积 |
| `T-005A-MM-3` | 将「聚合酶」上移至第 1 位再下移回倒数第 2 位 | `step_order` 持久化严格保序，重开 `.md` 顺序不变 |

---

### 3.5 `aliquot_transfer`（1→N 样本分装与液体转移映射）

#### ① 真实源码全链路位置
- **文档模型与守恒校验**：`AsterCore/asterdoc/aliquot_transfer.go:10-294`（`AliquotTransferRow`, `AliquotTransferModel`, `AliquotTransferEval`, `EvaluateAliquotTransfer`, `ToBlockMap`, `ParseAliquotTransfer`）
- **可视化组件**：`AsterCore/vizui/aliquot_transfer_block.go:15-181`（`AliquotTransferState`, `RenderAliquotTransferBlock`, `RenderAliquotTransferContent`）
- **宿主编辑器与运行态接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave5_editors.go:117-150`（`renderAliquotTransfer`）、`widget_tables.go:3246-3249`、`wave5_run_lifecycle.go`

#### ② 完整字段 / 操作清单
- **头部总览**：来源数 → 目标分装管总数、总分装 + 总死体积 / 总母液（余量 µL）、体积守恒状态徽章、`geo.RatioBar`（分装 + 余量 + 死体积斜线）。
- **每行分装映射（补齐完整原地编辑）**：来源管 ID（`source_id`）、样本与母样溯源（`sample_id`/`parent_sample_id`）、母液储量（`stock_vol_ul`）、死体积（`dead_vol_ul`）+ 死体积类型切换（`管底残留 unrecoverable_holdup` / `移液损耗 pipetting_loss`）、单管分装量（`aliquot_vol_ul` 数值输入 + `±10 µL` 微调）、目标分装管列表（`dest_ids` 标签输入/CSV）、下游分支标注（`target_branch`）、删除行；底部 `+ 添加分装记录`。
- **Run 态扩展**：每行可勾选 `已分装确认`（`confirmed`）并录入实测吸取量（`actual_drawn_ul`）。

#### ③ 后端科学铁律守卫
1. **单行与同源累计体积守恒硬阻断**：每行 `nDest * AliquotVolUL + DeadVolUL <= StockVolUL`；同源多行按 `D-005A-5` 区分 `unrecoverable_holdup`（每支母管计 1 次）与 `pipetting_loss`（按次累加）校验累计消耗 `<= StockVolUL`，超支必返回 `Blocking: true`。
2. **目标分装管全局唯一性硬阻断**：跨所有行检测 `seenDestIDs`，重复目标管编号返回 `duplicate_dest_tube_id` 硬阻断（`aliquot_transfer.go:152-165`），防止下游 WB/qPCR 样本标签串管。
3. **同源储量一致性与实测吸取量守卫**：同 `SourceID` 多行若申报了不同 `StockVolUL`，返回 `source_stock_conflict` 硬阻断；同源累计 `ActualDrawnUL > StockVolUL` 硬阻断；余量 `< 10 µL`（含同源多行汇总余量）触发低余量移液风险警示。

#### ④ 当前源码实查缺口
- **`P0` `DeadVolumeKind` 存而未用**：`aliquot_transfer.go:129` 无论 `DeadVolumeKind` 为何值都按行叠加，导致同源分装管底死体积被双算；`:123-126` 静默吞掉同源不同 `StockVolUL` 冲突；`:166` 未累计同源 `ActualDrawnUL` 也未防负值/`NaN`；`:178` 漏报同源多行累计低余量。
- **`P0` 前端仅剩 `±10 µL` 按钮**：`aliquot_transfer_block.go:156-167` 无法增删行或编辑任意字段，且按钮文本 `fmt.Sprintf("%s +10µL", r.ID)` 直接泄漏内部 `tx-1`。
- **`P1` 局部余量显示未汇总同源**：`aliquot_transfer_block.go:126` 按单行计算 `rem`，同源多行拆分时界面显示单行余量充足而底部却报累计超支，产生矛盾。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005A-ALIQ-1` | 添加 2 条同源 `Lysate-1`（母液 `300 µL`，`unrecoverable_holdup = 20 µL`）：行 1 分 `2×80 µL`、行 2 分 `1×120 µL` | 累计消耗 `160 + 120 + 20 = 300 µL`（死体积不双算），体积守恒通过、余量 `0 µL` 触发低余量警示 |
| `T-005A-ALIQ-2` | 把行 2 单管量改为 `130 µL`；或将行 2 目标管改为与行 1 同名 `"Aliquot-1A"` | 分别触发 `cumulative_volume_overflow` 与 `duplicate_dest_tube_id` 红色硬阻断 |
| `T-005A-ALIQ-3` | 切换 Run 态录入实测吸取 `310 µL`（>300 µL） | 触发 `actual_drawn_overflow` 阻断并阻止确认完成 |

---

### 3.6 `molarity_calc`（摩尔与质量体积配液）

#### ① 真实源码全链路位置
- **数学内核**：`AsterCore/scimath/wave6_calcs.go:74-199`（`MolarityInput`, `MolarityResult`, `ComputeMolarity`）
- **文档模型与序列化**：`AsterCore/asterdoc/wave6_calculators.go:95-173`（`MolarityModel`, `IsMolarityCalculator`, `ToBlockMap`, `ParseMolarityFromCalculator`）
- **可视化组件**：`AsterCore/vizui/wave6_blocks.go:507-558`（`MolarityState`, `RenderMolarityBlock`, `RenderMolarityContent`）
- **宿主编辑器与运行态接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_editors.go:275-305`、`widget_ops.go:573-576`、`wave6_run_lifecycle.go:90-97`

#### ② 完整字段 / 操作清单
- **模式分段切换（4 态补齐）**：`已知摩尔求称重 (mass_from_molarity)` | `已知称重求摩尔 (molarity_from_mass)` | `质量体积比 (% w/v)` | `质量浓度换算 (mg/mL → mM)`。
- **核心输入（全部补齐原子 `Label+Input`）**：溶质名称（`solute_name`，支持常见缓冲盐预设如 NaCl/Tris/EDTA/SDS）、分子量 `MW (g/mol)`、按模式激活对应输入（目标摩尔浓度 `mM` / 溶液体积 `mL` / 称取质量 `mg` / 质量体积比 `% w/v` / 质量浓度 `mg/mL`）。
- **高级校正折叠区（补齐持久化与 UI）**：试剂纯度（`purity_pct`, 默认 `100%`）、水合物/盐型系数（`salt_factor`, 默认 `1.0`）、液体密度（`density_g_ml`, 填写后自动输出应移取液体体积 `LiquidVolumeUL`）。
- **联动输出**：同步展示等价的 `Mass (mg / g)`、`Liquid (µL)`（若有密度）、`Molarity (mM / M)`、`Conc (mg/mL)`、`% w/v`。

#### ③ 后端科学铁律守卫
1. **精确化学计量守恒**：
   - `effMW = MWGPerMol * SaltFactor`（`SaltFactor <= 0` 视作 `1.0`）；
   - `mass_from_molarity`：$\text{mass}_{\text{pure}}(\text{mg}) = C_{\text{mM}} \cdot V_{\text{mL}} \cdot \text{MW}_{\text{eff}} \times 10^{-3}$，实际称量质量 = $\text{mass}_{\text{pure}} / (\text{PurityPct}/100)$（纯度越低称重越多，`wave6_calcs.go:136-137`）；
   - `molarity_from_mass`：有效溶质 = $\text{MassMG} \times (\text{PurityPct}/100)$（`:152-153`）；
   - 液体溶质换算：$\text{LiquidVolumeUL} = \text{MassMG} / \text{DensityGPerML}$（`mg / (g/mL) = µL`，`:123`）。
2. **全参数有限性校验**：所有浮点字段必须通过 `!math.IsNaN(v) && !math.IsInf(v, 0)`，`PurityPct ∈ (0, 100]`（0 表示默认 100%），`MW > 0`（`percent_wv` 除外，未填 MW 时 `MolarityMM = 0` 且明确标注未算摩尔浓度）。

#### ④ 当前源码实查缺口
- **`P0` 4 大高阶字段在 `asterdoc` 层被完全丢弃**：`wave6_calculators.go:96-173` 缺失 `ConcMGPerML`、`PurityPct`、`SaltFactor`、`DensityGPerML`，导致 `mgml_to_mm` 模式根本无法读写，纯度/盐型/密度后端逻辑成死代码。
- **`P0` 非法输入序列化抹零**：`wave6_calculators.go:144-147` 把 `ev.MolarityMM`/`ev.MassMG` 直接覆写进 `inputs`，输入暂时非法时原输入被清零；`:137-138` `formula` 与 `result_unit` 硬编码不随 `Mode` 变化。
- **`P0` `NaN/Inf` 绕过校验**：`scimath/wave6_calcs.go:133, 149, 165, 185` 未检测 `NaN/Inf`。
- **`P0` 前端仅 1 个 `+100 mL` 按钮**：`wave6_blocks.go:522-558` 无任何文本输入与模式切换，且 `:541` 在 `mgml_to_mm` 模式下错误显示 `= 0.00 mg`。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005A-MOL-1` | 插入 `molarity_calc` → 填 `NaCl`、`MW=58.44`、`150 mM`、`500 mL` → 展开校正填纯度 `98%` | 精确输出 `4472.45 mg`（`4.472 g`）、`8.77 mg/mL`、`0.877% w/v`，落盘含 `purity_pct: 98` |
| `T-005A-MOL-2` | 切换 `mgml_to_mm` 输入 `10 mg/mL`、`MW=50000`（BSA 蛋白类） | 精确输出 `0.20 mM`（`200 µM`），重解析 `.md` 完整保留 `conc_mg_ml: 10` 不归零 |
| `T-005A-MOL-3` | 填纯度 `120%` 或 `MW=0` | 即时中文提示拦截，**不抹零**已填 `vol_ml`/`conc_mm` |

---

### 3.7 `centrifuge_calc`（离心转速与 RCF 换算）

#### ① 真实源码全链路位置
- **数学内核**：`AsterCore/scimath/wave6_calcs.go:9-72`（`CentrifugeInput`, `CentrifugeResult`, `ComputeCentrifuge`）
- **文档模型与序列化**：`AsterCore/asterdoc/wave6_calculators.go:10-93`（`CentrifugeModel`, `IsCentrifugeCalculator`, `ToBlockMap`, `ParseCentrifugeFromCalculator`）
- **可视化组件**：`AsterCore/vizui/wave6_blocks.go:427-505`（`CentrifugeState`, `RenderCentrifugeBlock`, `RenderCentrifugeContent`）
- **宿主编辑器与运行态接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_editors.go:243-273`、`widget_ops.go:569-572`、`wave6_run_lifecycle.go:83-89`

#### ② 完整字段 / 操作清单
- **方向切换**：`已知离心力求转速 (rcf_to_rpm)` ↔ `已知转速求离心力 (rpm_to_rcf)`。
- **转子与核心参数（全部补齐表单输入）**：转子预设下拉（如 `F45-24-11 (r=85 mm, 上限 15,000 RPM / 21,300 ×g)`、`A-4-62 水平转子 (r=180 mm, 上限 4,000 RPM / 3,220 ×g)`、`自定义转子`）、转子半径 `r (mm)`、目标 `RCF (×g)` 或 `RPM`、转子上限 `MaxRotorRPM` & `MaxRotorRCF`（**补齐**）、离心时长 `DurationMin`（min）、温度 `TempC`（°C）。
- **几何输出**：`geo.DensityMeter` 转子负荷条（取 `max(RPM/MaxRPM, RCF/MaxRCF)` 占比，`≥85%` 琥珀警示、`>100%` 红色危险）+ 精确双向结果 + 时长/温度运行摘要。

#### ③ 后端科学铁律守卫
1. **精确离心力公式**：$\text{RCF} = 1.118 \times 10^{-5} \cdot (r_{\text{mm}} / 10) \cdot \text{RPM}^2$ 与逆变换 $\text{RPM} = \sqrt{\text{RCF} / (1.118 \times 10^{-5} \cdot r_{\text{cm}})}$（`wave6_calcs.go:39, 56, 62`）。
2. **双上限独立核查**：同时校验 `MaxRotorRPM` 与 `MaxRotorRCF`（修复 `:68` 的 `else if` 漏报），任意超限置 `OverLimit = true` 并汇总完整中文警示；Run 态预检（`wave6_run_lifecycle.go:85`）必须透传双上限并按 `D-005A-2` 硬阻断超速启动。
3. **参数合法性**：`RadiusMM > 0`、`RPM >= 0`、`RCF >= 0`、`DurationMin >= 0`、`TempC` 有限且建议校验常见离心机区间 `[-20, 45] °C`（超界给软提示）。

#### ④ 当前源码实查缺口
- **`P0` 缺失 `MaxRotorRCF` 与 Run 安全阻断**：`asterdoc/wave6_calculators.go:11-93` 完全缺失 `MaxRotorRCF`；`wave6_run_lifecycle.go:85` 未传 `MaxRotorRPM`/`MaxRotorRCF`；`scimath/wave6_calcs.go:68` 的 `else if` 导致双超限时漏报 RCF。
- **`P0` 仅 1 个 `+1000 ×g` 按钮**：`wave6_blocks.go:442-505` 无任何输入框、无模式切换、无转子选择，也未展示已存储的 `DurationMin` 与 `TempC`。
- **`P0` 序列化抹零与静态公式**：`wave6_calculators.go:61-62` 非法态把 `rpm`/`rcf` 写为 `0`；`:45-47` 未传 `TempC`。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005A-CENT-1` | 选 `rcf_to_rpm`、半径 `85 mm`、输入 `12000 ×g`、上限 `15000 RPM / 21300 ×g` | 精确算出 `11238 RPM`（负荷 `74.9%`），切换 `rpm_to_rcf` 反向算回 `12000 ×g`（误差 `< 1 ×g`） |
| `T-005A-CENT-2` | 输入目标 `25000 ×g`（超上限）→ 尝试进入 Run 态 | 负荷条变红且同时提示 RPM 与 RCF 超限；`validateWave6RunPreflight` 硬阻断 |

---

### 3.8 `reagent_budget`（试剂与耗材预算校验）

> **横切边界声明**：本组件与 Vault `pantry.jsonl` 的实时库存拉取、离线降级快照、实验封存冻结及显式登记领用协议**全权遵循 [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) 与 [`FS-2026-015`](FS-2026-015-pantry-reagents.md)**，本节仅定义组件自身的表单交互与数学校验契约。

#### ① 真实源码全链路位置
- **文档模型与评估**：`AsterCore/asterdoc/wave6_calculators.go:175-295`（`ReagentBudgetItem`, `ReagentBudgetModel`, `ReagentBudgetEval`, `EvaluateReagentBudget`, `ToBlockMap`, `ParseReagentBudget`）
- **可视化组件**：`AsterCore/vizui/wave6_blocks.go:561-644`（`ReagentBudgetState`, `RenderReagentBudgetBlock`, `RenderReagentBudgetContent`）
- **宿主编辑器与运行态接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_editors.go:307-337`、`widget_tables.go:3258-3261`、`wave6_run_lifecycle.go:66-73`

#### ② 完整字段 / 操作清单
- **头部总览与动作**：绑定状态微胶囊（`实时库存` / `已同步快照` / `离线快照` / `已封存冻结`，见 `XC-2026-006`）、缺口数汇总、一键「刷新库存」、一键「从本页计算器汇总需求」（聚合当前文档 `seeding`/`ratio_dilution`/`group_mastermix`/`molarity_calc` 体积/质量需求）。
- **每行物料（补齐原地编辑）**：物料名称、绑定储藏室试剂选择器（搜索 Pantry 显示人类可读名称+批号+温区，**绝不暴露原始 `pantry://` URI**）、需求总量（`required_qty` + `unit`）、可用库存（已绑定时实时投影只读，未绑定规划草稿可手填）、关键物料开关（`critical`，开启后缺口硬阻断 Run）、Run 态批号核验（`verified_lot`）与显式「登记领用」动作（走 `FS-2026-015` 原子扣减 + 5s Undo）。

#### ③ 后端科学铁律守卫
1. **量纲统一比对**：比较 `RequiredQty` 与 `AvailableStock` 前必须经 `scimath.Convert` 统一至同一 SI 单位（如需求 `500 µL` vs 库存 `10 mL` = `10,000 µL`，库存充足！）；跨量纲（如 `mg` vs `mL`）返回中文量纲不兼容阻断，绝不直接做裸浮点比较。
2. **关键物料缺口硬阻断**：`Critical == true` 且短缺入 `ev.Blocks`（阻断 Run 预检）；非关键物料短缺入 `ev.Warnings` 并在 UI 显式呈现（修复当前漏显）。
3. **零静默扣减红线**：调整需求量只写 `.md` 预算表，**绝不静默扣减 `pantry.jsonl`**；唯有用户显式点击「登记领用」才触发原子出库并写入 `ExperimentRef`。

#### ④ 当前源码实查缺口
- **`P0` 100% 静态脱库 + 100% 只读 UI**：`wave6_editors.go:307-337` 未接入 Vault Pantry；`wave6_blocks.go:576-644` 无任何编辑入口、未渲染 `ev.Warnings`（仅渲染 `ev.Blocks`），且 `:638` 与 `wave6_calculators.go:226` 泄漏 `pantry://` 与英文 `pantry`。
- **`P0` 缺单位换算与负值校验**：`wave6_calculators.go:224` 裸比 `it.RequiredQty > it.AvailableStock+1e-6`，`500 µL` 对比 `2 mL` 会误判缺口 `498`！且不拦截负数输入。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005A-BUD-1` | 添加物料绑定 Pantry 某抗体（库存 `2 mL`），填需求 `500 µL` | 自动单位换算判定库存充足（占用 `25%`），界面零 `pantry://` 原始串 |
| `T-005A-BUD-2` | 在 Pantry 扣减该抗体至 `0.2 mL` 并标记 `关键物料` → 回到文档查看预算块并尝试进入 Run | 实时投影刷新为短缺 `300 µL` 并阻断 Run 启动；取消 `关键物料` 后降级为黄色警示且界面可见 |

---

## 4. 中环内核与前端八维完备契约

### 4.1 数据与 `5+N` 有限状态机（全族统一）
1. **`Ideal`（可执行态）**：全部参数合法、绑定容器有效、物理守恒通过 → 展示 `geo.RatioBar`/`DensityMeter` 与精确等式（启用 `FontFeatures("tnum")`）。
2. **`Draft-Waiting`（待实测草案态）**：如 `seeding` 尚未录入血球计数或实测浓度、`reagent_budget` 尚未添加物料 → 仅展示已确定的总需求与「待实测计数/待添加」中性提示，**严禁伪造 0 体积**。
3. **`Warning-NonBlocking`（非阻断科学警示态）**：微体积警报（`< 1.0 µL`）、低细胞活率（`< 90%`）、DMSO 溶剂漂移、低残余体积（`< 10 µL`）、非关键耗材短缺 → 保留正常配液数值，紧贴结果下方呈现克制单行 `tok.WarningText` 提醒。
4. **`Error-Blocking`（物理守恒/安全硬阻断态）**：细胞浓度过稀、可用原液不足、`MasterMix` 组分溢出总反应体积、分装累计超支、重复目标管、转子超速（Run 态）、跨量纲单位、关键试剂缺口 → 隐藏无效/负值配方结果，展示 `tok.DangerBg` + `tok.DangerText` 中文原因与修正指引，**绝不清空用户草稿**。
5. **`Loading / Stale-Callback`**：仅 `reagent_budget` 异步刷新 Pantry 库存时出现局部轻量指示，按 `reqSeq` 丢弃过期回调。
6. **`4 类 Empty / 退化态`**：
   - `Empty-Unbound`（关联容器模式但文档尚无孔板）：提示「当前文档无可用孔板」并提供一键「切换独立手动」；
   - `Empty-ZeroWells`（关联孔板 0 有效孔）：明确提示「所选作用域下为 0 孔」并**保留已填全部配液参数**；
   - `Empty-NoRows`（`aliquot_transfer`/`reagent_budget`/`group_mastermix` 0 行）：居中轻提示 + `+ 添加` 按钮；
   - `ReadOnly / Frozen`（Reading / 历史封存态）：隐藏所有编辑/增删控件，保持结果高可读渲染。

### 4.2 交互、焦点、中文 IME、防自回声与手势仲裁
- **继承 [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md) §3.1 焦点铁律**：
  1. 全部 8 组件的状态结构体均须采用「独立 `RevSig` + `LastSelfHash` 防自回声 + `focusedKey` 保护 + 本地草稿 Signal」模式；
  2. 所有输入框**必须位于 `wave1Show(st.Rev, ...)` 之外**，确保每次重算只刷新输出区与校验提示，绝不卸载正在输入的 `TextInput`；
  3. 严禁在 `OnChange` 中把 `fmt.Sprintf` 结果回写到当前聚焦的输入框，仅在 `Blur` / `Enter`（`OnCommit`）时做 `trimDraftOnCommit`；
  4. 全部文本/名称/溶质/标签输入框挂接中文 IME 保护（组合态 `Composing()` 下不触发写盘与提交）；
  5. 全部 `wave6` 缓存从全局 `wave6Caches` 迁回 `*View` 实例字段，随 `View` 销毁自动 GC，消除内存泄漏。
- **继承 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) 指针手势仲裁**：`ratio_dilution` 与 `serial_dilution` 的 `interact.ScrubTrack` 拖动余量时必须向宿主申请 `GestureLeaseScrub`，阻断外层编辑器文本拖选并支持 `Esc` 原子回滚至拖动前余量。

### 4.3 防御式 MyGo 布局（4 视口 × 4 主题 × 原子 `Label+Input`）
- **100% `theme.GetTokens(c.Theme())`**：严禁字面量色值/字号/间距；所有数值、单位、科学计数法、浓度与负荷百分比强制 `FontFeatures("tnum")`；数值与单位间统一 1 空格（`100 µL`、`12,000 ×g`、`4 °C`）。
- **原子 `Label + Input` 铁律**：全族 8 组件内所有位于 `s.Wrap(true)` 中的标签与输入框**100% 封装于 `wave1FieldPair` / `wave1GrowFieldPair`**，禁止裸 `ui.Text` + `wave1CompactInput` 平铺。
- **4 视口契约**：
  | 视口 | 布局规则 |
  |---|---|
  | **`3.2K` / `1440px`** | `seeding` 双栏并排；`group_mastermix`/`aliquot_transfer`/`reagent_budget` 完整表格列对齐不截断；等式横向单行展示 |
  | **`960px`（窄桌面/分屏）** | 表单原子对流畅换行零孤立标签；多列配方表外包 `ScrollX` + 卡片顶层 `Overflow(Clip)`；容器绑定胶囊自动折行不挤压 |
  | **`402×874`（移动端）** | `seeding` 上下堆叠；`ratio_dilution` 采用纵向非拆裂等式（保留 `ratio_prep_block.go:1040-1069`）；`mastermix`/`aliquot`/`budget` 自动切卡片行布局；触控控件高度 `≥36px` |
  | **4 套主题** | 默认浅 / 暖纸 / 柔暖 / 纯黑暗室全覆盖，`geo.RatioBar` 与 `DensityMeter` 在深浅主题均保持高对比度 |

### 4.4 文案与词汇红线
- 清除全部英文原始报错（`scimath` 输出统一经中文错误映射器渲染）、内部 ID（`tx-1`、`plate-1`、`SC-xx`、`blk-`）与技术协议词（`pantry://`、`minimal_waste`、`balance_water`）。
- 统一标准中文术语：`母液` / `稀释液` / `工作液` / `配制余量` / `死体积` / `单孔单独加入` / `补足水相` / `微体积警报`。

### 4.5 横向兄弟组件清扫表（Horizontal Sibling Sweep）
| 文件与精确位置 | 需同步清扫的同类缺陷 | 状态 |
|---|---|---|
| `AsterCore/vizui/ratio_prep_block.go:696, 849-881` | 改为 `renderCalcBindingBarWithFocus` + `wave1FieldPair` + `wave1CompactInputWith`（补 `OnFocus`/`OnCommit`），修正非法值写 `0` | `[ ]` |
| `AsterCore/vizui/serial_dilution_block.go:710-712, 847-883` | 修正转移箭头为 `TransferOutUL`（空白前无箭头）；紧凑态改 `wave1FieldPair` + `st.ID` 作用域 Key + `OnFocus` | `[ ]` |
| `AsterCore/vizui/cell_seeding_block.go:859, 871, 1172-1190, 1314, 1334` | 完整态补直录浓度/可用原液输入；`scimath` 英文报错与警告 100% 中文化 | `[ ]` |
| `AsterCore/vizui/mastermix_block.go:75, 90-115` | 替换原始 `ContainerID` 为容器标题；补齐完整组分增删改、模式切换、单孔剥离与容器绑定 | `[ ]` |
| `AsterCore/vizui/aliquot_transfer_block.go:126, 156-167` | 清除 `tx-1` 按钮泄漏；同源余量汇总显示；补齐增删行与全字段表单 | `[ ]` |
| `AsterCore/vizui/wave6_blocks.go:442-644` | 补齐离心/摩尔/试剂预算完整交互表单与 `ev.Warnings` 渲染，清除 `pantry://` 裸露 | `[ ]` |
| `AsterCore/vizui/component_browser.go:291` | 移除渲染体裸 `ui.NewSignal(st.ShowAdvanced)`，改为挂入 `ComponentBrowserState` | `[ ]` |
| `AsterLab/.../internal/asterdoc/widget_ops.go:2093-2106, 4625-4797, 4983-4999` | 补 `st.ID = moduleID` 与 `SyncFromExternal`、补 `actual_stock_cells_per_ml` 落盘与空板保留参数、统一 Wave 4 MasterMix 消除旧分支裸 `ui.NewSignal` | `[ ]` |
| `AsterLab/.../internal/asterdoc/wave6_editors.go:70-94` | 消灭全局 `wave6Caches` 泄漏，迁入 `*View` 实例字段 | `[ ]` |

### 4.6 六轴组合交叉矩阵（Cross-Feature Interaction Matrix）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 插入/创建路径**（`+` / `/` / 组件浏览器 / 计算场景切换 / Agent） | 8 组件任一入口插入均自动补尾 `\n` 且光标落 `CloseLine + 1`，首帧即渲染交互卡片零 YAML 闪现；场景切换生成统一规范格式 | `TestCalcPrep_All8InsertAndScenarioSwitch` |
| **2. × 跨块拖拽与高度差**（`1→2→3` 拖拽 + `ScrubTrack`） | 块外拖选扫过任意计算器零 60Hz 折叠震荡（`FS-2026-005`）；块内拖动余量 `ScrubTrack` 锁死外层选区并支持 `Esc` 回滚（`XC-2026-005`） | `TestCalcPrep_DragZeroFlickerAndScrubLease` |
| **3. × 块内填表 × 外层同步 × IME** | 8 组件内连续键入小数点、逗号列表、科学计数法、中文溶质/试剂名，0 次丢焦、0 次跳光标、非法输入不抹零 | `TestCalcPrep_InPlaceEditingAll8Widgets` |
| **4. × 容器嵌套与文件边界**（`<step>` 首/尾行、BOF/EOF、同文档多实例） | 同文档并存 2 个 `serial_dilution` / 2 个 `seeding` 各自 Key 独立零串联；删块不损坏 `</step>` | `TestCalcPrep_MultiInstanceAndStepBoundary` |
| **5. × Undo/Redo & 上游联动 & Run 态** | 改参数后 `Ctrl+Z` 一步回滚（`XC-2026-001`）；上游 `plate` 改孔数自动触发关联计算器重算但不抢焦点；Run 态锁定配方结构但允许实测计数/分装确认/转子预检阻断 | `TestCalcPrep_UndoPlateLinkAndRunPreflight` |
| **6. × 4 视口极端宽度**（`3.2K / 1440 / 960 / 402`） | 全族所有 `Label+Input` 同行不拆散；多列配方表 `ScrollX` 不溢卡；移动端竖排等式零断裂 | `TestCalcPrep_DefensiveLayout4Viewports` |

---

## 5. 端到端同步与原子 Undo

1. **单步原子写回与 Undo（消费 [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)）**：
   - 每个计算器的参数修改合并为一个结构化 `UpdateModule` 最小字节补丁，写入前登记 `LastSelfHash` 屏蔽自身回声；
   - `ScrubTrack` 连续拖动仅在 `OnPreview` 实时重绘本地状态，松手 `OnCommit` 提交 **1 条**原子 Undo 记录（不会产生 60 条拖动垃圾快照）。
2. **上游容器/组别变动跨模块联动**：
   - 当同文档 `plate` 或 `group_table` 变更时，`afterInlineModuleMutation`（`view.go:6412`）递增全部未处于 `LocalEditGuard` 的下游计算器 `RevSig`；
   - 下游 `seeding` / `ratio_dilution` / `group_mastermix` 在重绘时重查 `BuildDocPlateOperationContext(v.Doc)` 刷新有效孔数与总体系，无需重建外层文档视图。
3. **跨表面投影**：`EvalCalculatorWithActuals` 统一对齐 8 组件后，右侧「备料速记本」（`FE-2026-010`）、Run 台面清单（`FS-2026-009`）与 `SciGraph` 自动获得 100% 一致的配液结果。

---

## 6. 分阶段里程碑与 Prototype 清单

- **Phase 0（Prototype 交付与用户拍板）**：交付覆盖 8 组件的交互 Prototype（重点演示：`group_mastermix` 顺序配方编辑器、`molarity_calc` 4 模式+纯度/密度、`centrifuge_calc` 双向换算+转子负荷条、`aliquot_transfer` 同源分装表、`reagent_budget` 实时 Pantry 绑定卡片），拍板 `D-005A-1 ~ D-005A-5`。
- **Phase 1（`AsterCore` 数学与文档内核修复）**：修复 `calc_eval.go` 接通 `EvalMasterMixBlock`、`serial_dilution` 真实 `StockConc` 溶剂模型、`aliquot_transfer` `DeadVolumeKind` 区分守恒、`wave6_calculators.go` 补全 `Molarity`/`Centrifuge` 缺失字段与防抹零、`reagent_budget` 单位换算与 `NaN/Inf` 全量防护。
- **Phase 2（`AsterCore/vizui` 全量表单化 + 兄弟清扫）**：修复 `serial_dilution` 移出箭头与 Key 隔离、`ratio_prep` 原子 `wave1FieldPair` 与 `focusedKey`、`seeding` 完整态直录浓度；补齐 `mastermix` / `aliquot` / `molarity` / `centrifuge` / `reagent_budget` 完整原地编辑表单与纯中文错误映射。
- **Phase 3（宿主接线、内存清理与 L1+L2 验收）**：消除 `wave6Caches` 内存泄漏、接入 `XC-2026-005/006`、`wave6_run_lifecycle` 离心上限预检硬阻断，跑通全部 L1 自动化测试与 L2 4 视口 × 4 主题 `@2x` 人工审验。

---

## 7. 内环：双层验收门禁（L1 + L2）

- [x] **L1 · 科学守卫单测（Wave 1 已通过）**：`aliquot_transfer_test.go`、`calc_eval_test.go`、`wave6_calculators_test.go`、`serial_dilution_test.go`（含 `TestSerialDilutionRealStockConcSolventCarryover`）、`wave6_calcs_test.go`（含 `NaN/Inf` 与双上限）、`calc_p0_fixes_test.go`、`host_p0_fixes_test.go` 全绿。
- [x] **L1 · 5 类几何交互表单单测（Wave 2 已通过）**：`AsterCore/vizui/wave6_blocks_forms_test.go`（`TestMasterMixForm_AddRemoveEditReorderOverflowAndNoRawContainerID`、`TestAliquotTransferForm_AddEditDeadVolKindNoRawIDAndOverdraw`、`TestMolarityForm_FourModesPurityDensityAndDraftGuard`、`TestCentrifugeForm_ModePresetsOverLimitAndDraftGuard`、`TestReagentBudgetForm_AddRemoveWarningsNoPantryURIAndCriticalToggle`）在 `go test -race` 全绿；`reagent_budget` 实时 Pantry `XC-006` 绑定留 M2。
- [x] **L1 · 静态规范门禁**：`python scripts/ci/check_ui_hygiene.py`（0 违规）、`python scripts/ci/check_mygo_vet.py`（0 违规）。
- [ ] **L2 · 真实窗口 `@2x` 像素审验**：待 L2 实机像素审验（8 组件填入真实配方数据后，4 视口 × 4 主题截图逐张核验）。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 全量源码审计 | `serial_dilution` 转移箭头误印 `TransferInUL` 且指向空白管；`group_mastermix` 在 `EvalCalculator` 中被算成全组分 `totalVol` | `serial_dilution_block.go:711` 误取 `TransferUL`；`calc_eval.go:460` 未路由 Wave 4 `EvalMasterMixBlock` | 全量审计 8 个计算与配液组件求值链路 | 待落 `TestCalcPrep_SerialArrowAndMasterMixEval` | 本 RFC §0.5 & §3.3–3.4 |
| 2026-12-29 / 全量源码审计 | `seeding` 直录浓度不落盘、空板清零参数；`molarity`/`centrifuge` 丢 5 个高阶字段且报错抹零；`aliquot` 双算同源死体积 | `widget_ops.go:4726` 漏序列化字段；`wave6_calculators.go:11-173` 字段截断与无条件覆写；`aliquot_transfer.go:129` 忽略 `DeadVolumeKind` | 全族 8 组件序列化往返（round-trip）与非法输入保草稿清扫 | 待落 `TestCalcPrep_RoundTripAndInvalidPreserve` | 本 RFC §2.2 & §3.1/3.5/3.6/3.7 |
| 2026-12-29 / 全量源码审计 | `ratio_prep` / `serial_dilution` 紧凑态仍存在拆行与丢焦；`wave6` 5 组件仅占位按钮或纯只读；`wave6Caches` 全局内存泄漏 | 仅部分迁移 `wave1FieldPair`/`focusedKey`；Wave 4–6 UI 仅做演示桩；`wave6_editors.go:72` 包级 map 永不释放 | 同步纳入 §4.5 全族 9 文件兄弟清扫表 | 待落 `TestCalcPrep_InPlaceEditingAll8Widgets` & `TestCalcPrep_NoViewCacheLeak` | 本 RFC §4.2/4.3/4.5 |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 1 + Wave 2 落地**：修复 `serial_dilution` 转移箭头与真实 `stock_conc` 溶剂携带、`group_mastermix` 统一引擎、`seeding` 直录落盘与空板保参、`aliquot` `DeadVolumeKind` 同源去重、`molarity`/`centrifuge` 补全字段/双上限阻断/防抹零与 `NaN/Inf` 防护、释放 `wave6Caches`，并上线 5 类几何原地交互表单（`mastermix`/`aliquot`/`molarity`/`centrifuge`/`reagent_budget`）；`reagent_budget` 实时 Pantry 绑定与 `D-005A-1` 阈值留 M2 | — | `AsterCore/vizui/{mastermix,aliquot_transfer,wave6}_block*.go` + `internal/asterdoc/wave{4,5,6}_editors.go` | `TestAliquotTransfer_DeadVolumeKindAndGuards`、`TestEvalCalculator_Wave4MasterMixAndSerialDilution`、`TestWave6Calculators_RoundTripAndPreserveOnInvalid`、`TestSerialDilution*`、`TestComputeCentrifuge_*`、`TestComputeMolarity_*`、`calc_p0_fixes_test.go`、`wave6_blocks_forms_test.go`、`TestHostP0_*` | 标为 Partially Implemented · M2 Pending |
