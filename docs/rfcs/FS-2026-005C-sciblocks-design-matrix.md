# [FS-2026-005C] 科学组件族 C：实验设计与分组矩阵族（4 组件全链路真源码契约）

- **状态**：`Partially Implemented (P0 L1 Verified) · M2 Pending`（Wave 1 已落地 `randomization_blinding` 无偏尾块截断、严格 `BlockSize` 校验与分离密封盲底防明文泄密；`group_table` 双脑收敛、删组软拦截模态、`allocation_matrix` 与 `factorial_matrix` 编辑补全待 M2）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 必须先交付可交互 Prototype）
- **覆盖组件（4 个）**：`group_table`（实验分组表）、`allocation_matrix`（样本–检测分配矩阵）、`factorial_matrix`（多因素实验设计矩阵）、`randomization_blinding`（分层区组随机与盲码分配）
- **归属模块**：
  - 文档模型、验证与随机化引擎：`AsterCore/asterdoc/{asterdoc.go, allocation.go, factorial.go, wave6_randomization.go, stratum.go, units.go}`
  - 可视化交互组件：`AsterCore/vizui/{groups_editor.go, allocation_matrix_block.go, factorial_block.go, wave6_blocks.go, wave1_shared.go, component_browser.go}`
  - 宿主编辑与运行态接线：`AsterLab/prototypes/mygo-run/internal/asterdoc/{widget_tables.go, wave3_editors.go, wave5_editors.go, wave6_editors.go, inline_blocks.go, wave3_run_lifecycle.go, wave5_run_lifecycle.go, wave6_run_lifecycle.go, view.go}`
- **双向关联 RFC**（禁止在本文重复定义横切底层协议）：
  - 父底座：[`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)（单缓冲内嵌科学组件全生命周期、防丢焦/防自回声、原子 `Label+Input` 与防闪烁拖拽）
  - 兄弟科学组件族：[`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md)（计算与配液表单族 — 消费本族组别/样本数）、[`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md)（空间网格族 — `slide_rack` 与 `allocation_matrix` 同步生成玻片）、[`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)（定量曲线与统计族 — `group_compare` 消费本族独立 `n` 与盲态脱敏）、[`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)（`plate` 96 孔板设计器 — 引用 `group_table` 组别真源）
  - 关联业务域：[`FS-2026-015`](FS-2026-015-pantry-reagents.md)（试剂库）、[`FS-2026-017`](FS-2026-017-vivarium-animals.md)（动物房独立个体 ID 与分组联动）、[`FS-2026-009`](FS-2026-009-run-mode-and-review.md)（台面执行 Run 态）
  - 横切协议：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（外部写回纯 `.md` 最小字节补丁与统一 Undo 栈）、[`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)（矩阵拖拽勾画手势 vs 外层编辑器拖选仲裁）、[`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)（嵌入式块与 Vault 真源绑定协议）
- **对标标杆**：NC3Rs Experimental Design Assistant / ARRIVE 2.0（严格隔离独立生物学样本 `n` 与技术复孔 `Repeats`，内置防伪重复守卫与分层区组随机盲法审计）、Benchling Study Design（样本–检测矩阵自动驱动下游玻片/孔板排布）、GraphPad Prism Grouping（零摩擦组别建表与清晰角色色标）

```yaml rfc-status
module: "嵌入式科学组件"
ceo_summary: "随机化尾块洗牌与分离密封盲底已过 L1；待 M2 收敛 group_table 双 UI 与删组防呆。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 3
ceo_decisions:
  - id: "D-005C-3"
    question: "group_table 两套 UI 如何收敛？"
    options:
      - "推荐：收敛至 AsterCore/vizui/groups_editor.go 单一权威组件"
      - "保留宿主独立表格视图"
  - id: "D-005C-4"
    question: "删除已被孔板引用的分组行时如何防呆？"
    options:
      - "推荐：软拦截三选一模态（同步清空/迁移/取消）"
      - "禁止删除已引用分组"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 真源闭环** | `[~]` P0 已落地 | **已做（Wave 1）**：`randomization_blinding` 完整随机区组截断、非法 `BlockSize` 报错与分离密封盲底（`D-005C-1/2` 已落地）。**待做（M2）**：`group_table` UI 收敛（`D-005C-3`）、删组引用软拦截（`D-005C-4`）、`allocation_matrix` Run 进度落盘（`D-005C-5`）与 `factorial_matrix` 因素轴编排 | 2026-12-30 |
| **中环 · 逐组件深审与八维契约** | `8/8` 已深审 | 定位 11 项 P0/P1 真实源码缺口（含 `randomization` 解盲入口断线+尾块确定性偏倚+明文泄密、`allocation` 静默锚定第 0 指标、`group_table` 双脑分裂+删组炸引用、`factorial` 因素只读+盲增空白 `n`） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` P0 已通过 | `AsterCore/asterdoc/wave6_randomization_p0_test.go`（`TestRandomization_TailBlockUnbiasedStatistical` / `TestRandomization_InvalidBlockSizeAndArmsRejected` / `TestRandomization_SealedBlindingNoPlaintextLeak`）+ `internal/asterdoc/wave6_scientific_correctness_test.go`（`TestWave6NegativeCompletionGatesSchematicNonExecAndProjection`）`-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 L2 实机像素审验 | 4 组件在 `3.2K / 1440 / 960 / 402` × 4 主题填写真实分组/矩阵/盲码后 `@2x` 实机人工审验 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确 `file.go:line`）

| 编号 | 严重度 | 所属组件 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|---|
| **G-005C-1** | `P0 · 统计学随机性失效` | `randomization_blinding` | **残余尾块 100% 确定性偏向第 0 组 + 非整倍区组被静默篡改**：① `AsterCore/asterdoc/wave6_randomization.go:133-141` 在某分层样本数不能被 `blockSize` 整除时，尾块 `pool` 从 `m.Arms[0]` 开始按 `i % len(m.Arms)` 顺序截取——当尾块仅剩 1 例（如 5 只小鼠分 2 组、区组大小 4）时，**该余数样本 100% 固定分入 `m.Arms[0]`，完全丧失随机性**！② `:105-109` 当用户输入非臂数倍数的 `BlockSize`（如 3 组配区组 4）时，静默覆写为 `len(m.Arms)*2` 无任何提示。 | 随机化科学合法性（ARRIVE 2.0） |
| **G-005C-2** | `P0 · 解盲入口完全不可达` | `randomization_blinding` | **编辑器未接线解盲回调，导致盲码永远解不开；且无法在 UI 配置随机化**：① `AsterCore/vizui/wave6_blocks.go:347` 仅当 `st.OnUnblind != nil \|\| st.OnUnblindAudit != nil` 时才渲染解盲输入栏与「解盲」按钮，但 `AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_editors.go:210-241`（`renderRandomization`）**从未赋值这两个回调**，导致活文档中解盲界面彻底消失！② `wave6_blocks.go:316-424` 完全没有 UI 可编辑 `Seed`、`Arms`、`BlockSize`、导入独立 `UnitID` / `Stratum` 或触发 `PermutedBlockRandomize`；③ `:348-388` 把解盲输入框放进了 `wave1Show(st.Rev, ...)` 内部且未用 `wave1FieldPair`；④ `:375` 审计时间戳用 `time.Now().UTC()` 违反本地时区红线；⑤ `wave6_randomization.go:165` 盲态脱敏硬编码英文 `"[BLINDED]"`。 | 盲法执行与审计闭环 |
| **G-005C-3** | `P0 · 盲码明文写盘泄密` | `randomization_blinding` | **盲态开启时 `.md` 源码直接明文写入真实 `arm`**：`AsterCore/asterdoc/wave6_randomization.go:215-224` 在 `m.Blinded == true` 时仍将真实 `arm: a.Arm` 明文写入纯 `.md` YAML！一旦操作者切换源码视图、全局搜索或让 AsterNous 读取该 `.md`，真实分组立即暴露，击穿双盲防线。 | 盲态数据隔离安全 |
| **G-005C-4** | `P0 · 违反铁律 3 静默回退第 0 项` | `allocation_matrix` | **未勾指标的独立对照行被静默锚定到 `m.Assays[0]`**：`AsterCore/asterdoc/allocation.go:205-210` 当显式阴性对照行未勾选任何 `assay_*` 列时，代码静默执行 `assignedKeys = []string{m.Assays[0].Key}`！直接违反核心铁律 3（存在歧义绝不静默回退第 0 项）。此外 `:374-404` 对空 `SampleID` 行不报诊断错误却仍计入 `AssayUnitCount`。 | 样本–检测矩阵语义精度 |
| **G-005C-5** | `P0 · 删组击穿下游引用` | `group_table` | **删除仍被孔板引用的分组直接损坏文档，且新组 ID 存在碰撞风险**：① `AsterLab/prototypes/mygo-run/internal/asterdoc/widget_tables.go:163-167, 220-225, 770-774` 删除分组行时**零引用检查**，而 `AsterCore/asterdoc/asterdoc.go:884-889` 强制校验 `plate.groups` 引用的每个组必须存在——删掉已被孔板使用的组会立刻导致整篇文档验证报错；② `widget_tables.go:246` 与 `vizui/groups_editor.go:105-107` 用 `len(rows)+1` 生成组 ID，删除中间组后再新增必然产生重复 `id`（`asterdoc.go:826-833` 也未检测 `group_table` 内部重复 `id`）。 | 文档引用完整性 & 孔板联动 |
| **G-005C-6** | `P0 · 多因素设计与盲加空白` | `factorial_matrix` | **因素轴不可编辑 + `RandomizationScope` 假支持 + 「全组 n+1」污染空白对照**：① `AsterCore/vizui/factorial_block.go:82-179` 仅只读展示 `Factors` 徽章，无法增删/重命名因素、编辑水平列表或重算笛卡尔积，也无法编辑每格 `TechReplicates`、`Role` 或 `BlockID`；② `:97-102` 点击「全组 n+1」连 `role == "blank"` 的无细胞空白格也强制 `IndependentN++`！③ `AsterCore/asterdoc/factorial.go:229-233` 均衡检查未排除 `blank` 格导致有空白对照的全均衡实验误报 `unbalanced_cells`；④ `factorial.go:41, 159-180` 声明支持 `independent_units` 随机域但实现仅打乱条件格顺序；⑤ `factorial.go:141-144` 笛卡尔积展开盲目把 `i == 0` 标为 `control`。 | 多因素实验设计与统计学严谨性 |
| **G-005C-7** | `P1 · 双脑分裂与焦点跳失` | `group_table` | **`AsterCore/vizui/groups_editor.go` 与 `AsterLab/widget_tables.go` 长期割裂成两套实现**：① `AsterCore/vizui/groups_editor.go`（359 LOC）在 AsterLab 宿主中**零调用**，而 `widget_tables.go:92-1475` 自行维护两套内联渲染（传统表 + Unified 表）；② `widget_tables.go:512, 588, 630, 716` 每次编辑均调用 `v.emitAnyModuleEdit` + `v.invalidate()`（未走 `emitModuleSelfEdit` 防自回声），在单缓冲文档中编辑组名/条件/n 时整块刷新丢焦；③ `widget_tables.go:577, 1201` 在行循环中裸建 `ui.NewSignal`；④ `vizui/groups_editor.go:51, 108, 183` 硬编码英文 `"Experimental groups"` / `"Treatment %d"`，且 `:195, 281-290` 用无 Key 的 `wave1Pill`（多个 `"+1"` 按钮碰撞）。 | 单一权威内核 & 表单稳定 |
| **G-005C-8** | `P1 · 矩阵编辑残缺与宽表溢出` | `allocation_matrix` | **`allocation_matrix_block.go` 编辑半截且 Run 进度易失、宽表无横向滚动**：① `allocation_matrix_block.go:54-115, 300-310` 只能尾部增删样本与加固定名 `"Target N"` 指标，无法重命名样本/分组/指标、删指定行/列、或录入 `AliquotUL`/`AvailableUL`（后端 `SCI-ALLOC-LOW-VOL` 校验无 UI 入口）；② `:58-59` 用 `len+1` 命名 `S%02d` 易撞号；③ `:349-355` 桌面矩阵无 `ScrollX`，8+ 指标在 `960px` 视口直接溢卡；④ `:379-381` 超过 12 样本静默折叠却无行内「展开全部」按钮；⑤ `:124-138` Run 态进度仅存于内存 `st.RunProgress`，切换笔记即丢失。 | 组织学/多指标实验可用性 |
| **G-005C-9** | `P1 · 原始英文枚举与内部 ID 泄漏` | `factorial_matrix` / `allocation_matrix` / `randomization_blinding` | **违反铁律 1**：① `factorial_block.go:136` 直接渲染原始英文角色 `c.Role`（`"control"`/`"treatment"`/`"blank"`）；② `:156, 162` 按钮暴露内部 `cell-1 n-1`；③ `wave6_blocks.go:418` 暴露 `"[BLINDED]"`；④ `allocation_matrix_block.go:86, 307` 默认指标名用英文 `"Marker %d"` / `"Target %d"`。 | 科研界面纯净化 |
| **G-005C-10** | `P1 · 伪重复后端校验缺口` | `group_table` | **后端校验缺少防伪重复诊断**：`vizui/groups_editor.go:254` 与 `factorial_block.go:141` 在前端对 `BioN == 1 && TechReplicates >= 4` 绘制警告点，但 `AsterCore/asterdoc/asterdoc.go:826-833` 与 `widget_tables.go` **完全没有**对应的后端诊断与提示，导致 `n=1 × 6 复孔` 伪重复设计无声流入下游 `group_compare` 与统计。 | 防伪重复科学红线 |
| **G-005C-11** | `P2 · 全局缓存泄漏` | `randomization_blinding` | `wave6_editors.go:70-94` 将 `cachedRandomizationState` 存入包级 `wave6Caches[*View]` 且永不释放（与 `FS-2026-005A` 同源问题）。 | 长会话内存安全 |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-005C-1** | **`randomization_blinding` 在盲态（`Blinded == true`）下如何防止 `.md` 原文或 AI 意外泄密真实分组？** | **A（推荐）· 分离密封盲底（Sealed Key Envelope）+ 纯 `.md` 脱敏投影**：盲态开启时，`.md` 内的 `randomization_blinding` 仅保存脱敏分配行（`unit_id`、`stratum`、`block_id`、`blind_code`，`arm` 字段省略或写 `sealed`）+ 指向 `<Vault>/.asterlab/blind_keys/<doc-hash>-<mod-id>.json` 的校验哈希（`seal_sha256`）；点击「审计解盲」并填写操作人与原因后，核验哈希将真实 `arm` 与不可篡改 `unblind_audit` 记录原子回写进 `.md`；若离线脱离 Vault 或选「轻量盲态」，则支持用户显式勾选「单文件自包含（Base64/混淆盲封）」。<br>**B · 维持真实 `arm` 明文存于 `.md`，仅在 UI 视觉遮挡**（源码模式/全文搜索/AsterNous 一眼看穿）。 | **推荐 A**：真正守住盲法评估的科研合规性，同时提供「单文件自包含盲封」兜底确保跨设备共享纯 `.md` 不丢盲底。 |
| **D-005C-2** | **`PermutedBlockRandomize` 尾块样本数不足完整 `BlockSize` 时如何保证无偏随机？** | **A（推荐）· 完整随机区组截断（Shuffled Full-Block Truncation）**：对尾块先构造完整平衡池（长度 `BlockSize`，每组精确 `BlockSize / len(Arms)` 份），用确定性 PRNG 对完整池洗牌后再取前 `chunkLen` 项（若 `chunkLen < len(Arms)` 则从全臂集合洗牌抽取 `chunkLen` 个不重复臂）——既保持最大均衡度（各组差 `≤ 1`），又保证单余数样本落入各臂概率严格均等 `1/K`；同时当 `BlockSize % len(Arms) != 0` 时返回显式错误而非静默修改。<br>**B · 仍按 `Arms[0..chunkLen-1]` 截取后洗牌**（余数为 1 时 100% 偏向 `Arms[0]`，存在严重统计学偏倚）。 | **推荐 A**：消除 `G-005C-1` 严重统计学缺陷，符合随机对照试验（RCT）标准区组随机规范。 |
| **D-005C-3** | **`group_table` 存在两套 UI（`AsterCore/vizui/groups_editor.go` vs `AsterLab/widget_tables.go`），如何统一？** | **A（推荐）· 单一权威架构收敛至 `AsterCore/vizui/groups_editor.go`**：将 `widget_tables.go` 中的 `renderUnifiedGroupTable` 优秀特性（多因子矩阵列、原地编辑组名/角色下拉/处理条件/`n`/复孔、`blank` 空白孔语义与 `geo.DotMatrix` 排布点阵）回流并收敛进 `AsterCore/vizui/groups_editor.go`；`AsterLab` 仅保留轻量宿主适配器（接入 `emitModuleSelfEdit` + 删前引用守卫），彻底删除重复渲染代码。<br>**B · 废弃 `vizui/groups_editor.go`，全部留在 `AsterLab`**（违反铁律 4，破坏桌面/移动/CLI 同源）。 | **推荐 A**：严格遵守铁律 4（单一权威内核），同步根治双脑分裂与丢焦问题。 |
| **D-005C-4** | **删除已被 `plate` 或 `allocation_matrix` 引用的分组行时如何防呆？** | **A（推荐）· 软拦截三选一模态**：删除前扫描同文档全部 `plate`/`assay`/`allocation_matrix` 引用，若发现 `≥1` 处引用（例如「96 孔板中有 12 个孔位使用该组别」），弹出克制中性确认框提供：① `取消（推荐）`；② `删除并同步清空对应孔位/引用`（单步原子事务 + `Ctrl+Z` 一键全回滚）。无引用时直接删除并可 `Ctrl+Z` 撤销。<br>**B · 直接禁止删除，要求用户先手动去孔板擦空 12 个孔**。 | **推荐 A**：零损坏文档引用，同时避免用户陷入繁琐手动清理死循环。 |
| **D-005C-5** | **`allocation_matrix` 在 Run 态勾选采样进度（`待测 → 进行中 → 完成`）的持久化位置？** | **A（推荐）· 写入 Run 执行记录（`RunOperationRecord`），不污染 Design 态 `.md` 模板**：Run 态点击矩阵单元格实时持久化至当前运行的 `run_*.json`（与 `FS-2026-009` 统一），复盘时自动汇总完成度；Design 态 `.md` 保持纯净设计蓝图。<br>**B · 直接把 `run_progress` 字段写回 `.md` 原文**（重复执行同一实验模板会污染原方案）。 | **推荐 A**：符合 Design（蓝图）与 Run（实例记录）分离原则。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 1.1 核心目标（In-Scope）
1. **统计学铁律全链路落地**：在 4 个实验设计组件中彻底贯彻核心铁律 3——**独立生物学样本 `n` ≠ 技术复孔 `Repeats` ≠ 阴性/空白对照孔**，内置防伪重复守卫（`n = 1` 且复孔 `≥ 4` 明确警示）、无偏分层区组随机与真盲态隔离。
2. **4 组件从「局部预览」升级为「完整可编排工作台」**：补齐 `factorial_matrix` 因素轴与水平编排、`allocation_matrix` 样本/指标/体积编排、`randomization_blinding` 配置/抽签/解盲闭环，并统一收敛 `group_table` 单一权威组件。
3. **上下游无损联动**：`group_table` → `plate`（`FS-2026-005F`）引用守卫、`allocation_matrix` ↔ `slide_rack`（`FS-2026-005B`）双向同步、`factorial_matrix` → `aliquot_transfer`（`FS-2026-005A`）与 `group_compare`（`FS-2026-005D`）溯源传递、`randomization_blinding` → `group_compare` 盲态审计传递。

### 1.2 成熟产品对标矩阵
| 能力维度 | 行业标杆 | AsterLab 吸收并超越的设计 |
|---|---|---|
| 实验设计合规与防伪重复 | NC3Rs EDA / ARRIVE 2.0 | 用 `geo.DotMatrix`（分簇独立单位 × 簇内技术复孔）直观区分 `n` 与 `Repeats`，空白/阴性对照独立分区永不混入 `n` |
| 样本–检测与多模态分配 | Benchling Study / Assay Matrix | 单矩阵勾选 `独立样本 × 检测指标` 自动计算检测单元与独立无一抗对照，一键同步生成下游 `slide_rack` 玻片布局并实时提示差异 |
| 分层区组随机与盲法审计 | REDCap / R `blockrand` | 确定性 Seed 可复现分层区组随机 + 残余尾块无偏截断 + 密封盲底隔离 + 带操作人/原因/本地时间戳的解盲审计日志 |

### 1.3 明确不做（Non-Goals）
- 不在本族做假设检验计算（Welch t-test / ANOVA / Mann-Whitney / ΔΔCt 归 [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md) 的 `group_compare`）。
- 不在本族做 96 孔板空间几何涂抹与覆盖层（归 [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)）或玻片染色架网格渲染（归 [`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md)）。
- 不做重型临床多中心 IWRS 药物随机化服务器（专注湿实验本地离线可复现随机与盲法合规）。

---

## 2. 外环：面包板业务流（6 步回路）+ 8 列标准纯 `.md` Schema 契约表

### 2.1 六步业务回路（Places → Affordances → Connections）

1. **入口触点（含互斥规则）**：
   - 底部浮条 `+` / 行首 `/` / 右键 `插入 ▸ 实验设计` / 组件浏览器插入 4 类组件；插入后光标强制落 `CloseLine + 1`，首帧即渲染交互卡片（`FS-2026-005`）；
   - 互斥规则：角色下拉菜单、删组引用确认模态、解盲审计确认框由 `Shell.Layers` 互斥管理。
2. **前置防呆**：
   - 组别/样本 ID 唯一性自动分配（基于现有最大序号+防重碰撞，绝不再用 `len+1`）；
   - 删除被下游引用的分组触发软拦截模态（`D-005C-4`）；
   - 解盲前强制填写非空审计原因；区组大小必须为臂数正整数倍。
3. **过程反馈**：
   - 组别变更、矩阵勾选、笛卡尔积展开、区组随机重排均 `< 2 ms` 即时响应；
   - `allocation_matrix` 一键「同步生成玻片」完成后通过右上角 Obsidian 风格半透明轻提示反馈「已更新玻片布局（共 X 区域）」并附 `定位` / `撤销`。
4. **终态收敛**：
   - 4 组件全部走 `v.emitModuleSelfEdit(moduleID, patch)` 原子写回纯 `.md`，登记 `LastSelfHash` 屏蔽自身回声；
   - 盲态下按 `D-005C-1` 密封盲底并写 `seal_sha256`，解盲后原子写入明文 `arm` + `unblind_audit`。
5. **ERP 可恢复错误**：
   - 伪重复警告、缺对照组警告、余量不足警告、阴性对照混入样本行警告（`SCI-ALLOC-CTRL-POLLUTION`）均以克制中文单行诊断展示，并提供一键修复微动作（如「移入独立对照区」）。
6. **跨表面同步**：
   - `group_table` 变更同帧刷新同文档 `plate` 色标与选项、`seeding`/`ratio_dilution`/`group_mastermix` 组别过滤胶囊与 `SciGraph`；
   - `randomization_blinding` 盲态变更同帧同步至下游 `group_compare` 的盲态锁；
   - `allocation_matrix` 变更实时重算与 `slide_rack` 的 `SyncDiffNotice`。

### 2.2 八列标准纯 `.md` Schema 契约表（4 组件全量）

| # | 组件标识 | 纯 `.md` 围栏 `kind@schema` & 判别键 | 核心字段清单（YAML 权威键） | 权威归属（Go） | 默认值与省略策略 | 后端科学校验与安全红线 | 向后兼容策略 |
|---|---|---|---|---|---|---|---|
| 1 | `group_table` | `group_table@1` | `title`, `factors[]`（可选因子列名）, `rows[].{id, name, role, condition, independent_n, technical_repeats, factors{}}` | `asterdoc/asterdoc.go` + `vizui/groups_editor.go` | `role="treatment"`, 仅在非空时写 `technical_repeats` / `factors` | 组 `id` 不可重复；`blank` 行永不计入独立样本 `n`；`independent_n == 1 && technical_repeats >= 4` 触发伪重复警告；删组前强制校验下游 `plate`/`assay` 引用 | 兼容旧 `replicate_count` 键与单列 `condition` 无因子格式 |
| 2 | `allocation_matrix` | `data_table@1`<br>`schema_id: allocation_matrix` | `title`, `source_ref`, `columns[]`（固定列 + `assay_*` 布尔列）, `rows[].{sample_id, group, role, control_kind, aliquot_ul, available_ul, assay_*: "1"\|"0"}` | `asterdoc/allocation.go` | `role="sample"`, `control_kind="no_primary"` | 独立样本 `n`、检测单元、独立对照严格三分离；禁止把未勾指标的对照行静默回退到 `Assays[0]`；检测重复 `sample_id`（错误）、疑似对照混入样本行（警示）、单样分配体积超 `available_ul`（警示）、缺无一抗对照（警示） | 兼容单元格 `bool`/`1`/`0`/`●`/`✓` 解析与多对照共存 |
| 3 | `factorial_matrix` | `data_table@1`<br>`schema_id: factorial_matrix` | `title`, `columns[]`, `rows[0]`（`_meta: factorial_axes`, `seed`, `design_only`, `randomization_scope`, `factors[].{name, levels[]}`）, `rows[1..]`（`cell_id`, `group_label`, `role`, `independent_n`, `tech_replicates`, `block_id`, `random_order`, `factor_values{}`） | `asterdoc/factorial.go` | `seed=1`, `randomization_scope="cell_order_only"`, `tech_replicates=1` | 至少 1 因素且无空水平/重复水平/重复因素名；非空白格 `independent_n >= 1` 硬守卫；均衡性校验排除 `blank` 格；不完整的笛卡尔积与缺失 `control` 基准臂触发警示；`independent_units` 域真实按独立单位展开区组随机 | 兼容无 `_meta` 行的旧表（从 `factor_values` 重建 `Factors`） |
| 4 | `randomization_blinding` | `data_table@1`<br>`schema_id: randomization_blinding` | `title`, `columns[]`, `rows[0]`（`_meta: randomization_config`, `seed`, `arms[]`, `block_size`, `blinded`, `seal_sha256`, `seal_ref`, `unblind_audit[].{unblinded_at, operator, reason}`）, `rows[1..]`（`unit_id`, `stratum`, `block_id`, `arm`, `blind_code`, `confirmed`） | `asterdoc/wave6_randomization.go` | `seed=101`, `block_size=2*len(arms)`, `blinded=true` | 至少 2 臂、≥1 独立单位、自动去重 `unit_id`；`block_size` 必须为臂数正整数倍（非法报错不静默改）；尾块采用无偏整块截断随机；盲态分离密封盲底防明文泄密；解盲强制非空原因 + 本地时区 RFC3339 时间戳 | 兼容历史明文 `arm` 的 `.md`（读取后提示可一键升级密封盲态） |

### 2.3 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

#### ① 引用公理清单
- `SCI-001`：分装/余量 `µL`、处理剂量单位全显式标注，`<10 µL` 2 位/`≥10 µL` 1 位修约。
- `SCI-002`：零静默篡改用户输入（禁静默回退 `Assays[0]`、禁非法 `n`/`BlockSize` 静默覆写、禁 `ToBlockMap` 抛弃随机盐毁坏盲底）。
- `SCI-003`：空白/对照角色隔离；独立生物学样本 `n` 与技术复孔严格分离与防伪重复；分层区组尾块无偏洗牌、密封盲底与解盲审计。
- `SCI-005`：禁用刺眼红框、钻石/绿勾装饰与英文/内部 ID 泄漏；盲底 SHA-256 防篡改。

#### ② 内核 ↔ UI 字段映射矩阵
| 组件 | 主面板露出 | 折叠进阶 | 明确不暴露 / 只读 |
| :--- | :--- | :--- | :--- |
| `group_table` | `name`, `role`, `condition`(含剂量+单位), `factors{}`, `independent_n`, `technical_repeats`, 伪重复诊断 | 下游引用计数、删前软拦截 | `id`（防重自动分配） |
| `allocation_matrix` | `SampleID`, `Group`, `Assignments`, `Assays[].Label`, `Controls[]` | `AliquotUL` (`µL`), `AvailableUL` (`µL`), `SourceRef`, 每格复孔 | — |
| `factorial_matrix` | `Factors[]`, `Cells[].{GroupLabel, Role, IndependentN, TechReplicates, RandomOrder}` | `Seed`, `RandomizationScope`, `BlockID`, `DesignOnly` | `blank` 格 `n` 锁定空/`—` |
| `randomization_blinding` | `Arms[]`, `BlockSize`, `UnitID/Stratum`, `Blinded`, `Assignments[]`, `UnblindAudit[]` | `Seed`, `SealSHA256`, `SealRef` | 盲态下不展示明文 `arm` |

#### ③ 默认模式与台面心智声明
- **`group_table`**：默认单条件列 + `n`，空白对照自动剥离 `n`；删除前扫描 `plate`/`assay` 下游引用。
- **`allocation_matrix`**：默认 1 行 = 1 独立生物学样本，底部独立无一抗对照区；未绑定指标的对照行不静默挂 `Assays[0]`。
- **`factorial_matrix`**：默认全因子笛卡尔积 + `cell_order_only` 条件序随机；`blank` 格排除出均衡与总生物样本数。
- **`randomization_blinding`**：默认开启 `Blinded = true` + 分离密封盲底；必须显式调用 `SealRandomization` 持久化盲底后才剥离明文 `arm`。

#### ④ 单位、仪器修约精度与零静默覆写表
| 字段 | 单位控件 | 显示修约 | 输入 `0` / 空值 / 非法值行为 |
| :--- | :--- | :--- | :--- |
| `independent_n` / `technical_repeats` | 整数计数（`独立 n` / `复孔`） | 整数 `tnum` | 非空白输 `0`/负保留草稿并提示「需 ≥ 1」；`blank` 锁空 |
| `AliquotUL` / `AvailableUL` | `µL`（可切 `mL`） | `<10` 2 位 / `≥10` 1 位 | 空/`0` 关闭余量校验；负数阻断 |
| `BlockSize` / `Seed` | 整数 | 整数 `tnum` | `BlockSize % K != 0` 显式阻断，不静默覆写 |

#### ⑤ 真实湿实验手算演练（Bench Walkthrough）
1. **双臂分层区组随机**：10 只小鼠按性别分层（雄 5 / 雌 5），2 臂，`BlockSize=4`，`Seed=101` → 每层前 4 只严格 `2:2`，第 5 只无偏落入两臂；盲态 `.md` 零明文臂名，凭 `.asterlab/blind_keys/` 验签解盲。
2. **IHC 样本分配**：4 份独立样本（各 `100 µL`，单次 `40 µL`）× 3 指标 + 3 独立无一抗对照 → `独立样本 n=4`、`检测单元=12`、`独立对照=3`；`3×40=120 > 100` 精准触发低余量缺口 `20 µL`。

---

## 3. 族内逐组件真源码深度契约（4 组件逐节深审）

### 3.1 `group_table`（实验分组表）

#### ① 真实源码全链路位置
- **文档解析、引用验证与提取**：`AsterCore/asterdoc/asterdoc.go:826-833`（收集组 ID）、`:884-889`（校验 `plate` 组引用）、`:905-916`（类型化引用注册）、`:1565-1632`（`GroupInfo`, `Document.GroupList`）
- **权威可视化组件（待收敛激活）**：`AsterCore/vizui/groups_editor.go:14-359`（`ExperimentalGroupSpec`, `GroupsEditorState`, `RenderGroupsEditor`, `RenderPlateAndGroupsComposition`）+ `AsterCore/vizui/wave1_shared.go:286-331`（`RenderPairedReplicateDots`）
- **当前宿主重复实现**：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_tables.go:27-57`（`geoRoleForGroup`, `renderGroupDotMatrix`）、`:92-337`（`renderGroupTable` 传统版）、`:339-1475`（`extractGroupTableFactors`, `renderUnifiedGroupTable`, `blankWellCountForGroup`, `groupRoleLabel`）

#### ② 完整字段 / 操作清单
- **头部与模式**：中文标题（`实验分组表`）、总组数 / 独立实验单位 `n` / 含细胞孔 / 空白对照孔 KPI 摘要（底栏或顶栏精简展示）、`+ 添加组`、`+ 复孔列`（按需显隐技术复孔列）、`+ 因子列`（多因素表格模式）。
- **每行组别（全原地编辑，零丢焦）**：色标点（与 `plate` 调色板同源一致）、组别名称（中文/英文原地输入）、角色下拉（`处理组` / `对照组` / `阳性对照` / `阴性对照` / `空白对照` — 100% 中文化映射）、处理条件或各因子水平列、独立生物学样本量 `n`（空白对照隐藏 `n` 仅显示空白孔数）、技术复孔数 `Repeats`、`geo.DotMatrix` 簇点图直观呈现 `n × Repeats`、删除组按钮（带引用守卫）。

#### ③ 后端科学铁律守卫
1. **严格分离 `n` 与 `Repeats`**：`Totals()`（`groups_editor.go:58-73`）与 `GroupList()`（`asterdoc.go:1596-1615`）始终分别保留 `IndependentN` 与 `TechnicalRepeats`，**绝不把技术复孔数冒充独立样本 `n`**。
2. **空白对照绝不污染 `n`**：`role == "blank"` 仅贡献 `blankWells`，`bioUnits` 严格不累加（`groups_editor.go:65-70`），UI 不向空白行暴露 `n=` 编辑框（`widget_tables.go:1242-1250`）。
3. **防伪重复守卫**：对非空白组若 `IndependentN == 1 && TechnicalRepeats >= 4`，前后端同时标记伪重复警示（`geo.DotWarn` 琥珀簇点 + 中文单行提醒：「当前独立样本 n=1，技术复孔不可替代生物学重复」）。
4. **组 ID 唯一性与引用完整性**：组 ID 分配遍历现有 `rows` 避碰；删组前扫描同文档 `plate`/`assay` 引用并按 `D-005C-4` 拦截或原子级联清理；`asterdoc.go` 增加 `group_table` 重复组 `id` 校验。

#### ④ 当前源码实查缺口
- `AsterCore/vizui/groups_editor.go` 在 `AsterLab` 中零调用，且自身缺少组名/角色/条件输入、存在英文标题 `"Experimental groups"` / `"Treatment %d"`（`:51, :108, :183`）、`len+1` 重复 ID（`:105-107`）与无 Key 的 `wave1Pill`（`:281-290`）。
- `widget_tables.go:512, 588, 630, 716` 全部用 `emitAnyModuleEdit` + `invalidate()` 导致单缓冲内嵌编辑丢焦；`:577, :1201` 循环内裸建 `ui.NewSignal`；`:163, :220, :770` 删组无下游引用检查；`:246` 新组 ID 用 `len+1` 会撞号。
- `asterdoc.go:826-833` 未校验 `group_table` 重复行 ID 与伪重复警告。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005C-GRP-1` | 插入 `group_table` → 连续改 3 行组名（含中文 IME）、切角色为 `对照组`/`处理组`/`空白对照`、键入 `n=3, 复孔=2` | 0 丢焦、KPI 显示 `独立单位 6 · 含细胞孔 12 · 空白孔 3`、`blank` 不计入 `n` |
| `T-005C-GRP-2` | 将某处理组设为 `n=1, 复孔=6` | 触发伪重复警示与 `geo.DotWarn` 视觉标识 |
| `T-005C-GRP-3` | 96 孔板涂抹 8 孔归属 `g-drug` → 点击删除 `g-drug` → 点「取消」再点「删除并清空孔位」→ `Ctrl+Z` | 首次拦截保护文档不崩；级联删除后文档 `Parse` 无错且 8 孔清空；`Ctrl+Z` 一步同时恢复组与 8 孔 |

---

### 3.2 `allocation_matrix`（样本–检测分配矩阵）

#### ① 真实源码全链路位置
- **文档模型与审计引擎**：`AsterCore/asterdoc/allocation.go:10-444`（`AllocationAssayTarget`, `AllocationSampleRow`, `AllocationControlRow`, `AllocationMatrixModel`, `AuditAllocationMatrix`, `ParseAllocationMatrix`, `SerializeAllocationMatrix`）
- **可视化组件**：`AsterCore/vizui/allocation_matrix_block.go:16-615`（`AllocationMatrixBlockState`, `RenderAllocationMatrixBlock`, `RenderAllocationMatrixContent`, `renderAllocationDesktopMatrix`, `renderAllocationMobileCards`, `renderAllocationControlBand`）
- **宿主编辑器与玻片联动**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave3_editors.go:86-211`（`renderAllocationMatrix`, `syncSlideRackFromAllocation`, `syncSlideRackToPlate`）、`widget_tables.go:3238-3241`、`wave3_run_lifecycle.go`

#### ② 完整字段 / 操作清单
- **头部总览与下游联动**：独立样本数 `n`（严格不含对照）、检测单元数、独立阴性对照数、下游 `slide_rack` 差异提醒（`SyncDiffNotice`）与一键「同步生成玻片」。
- **矩阵编排工具栏与网格（补齐完整编辑）**：
  - `+ 样本`（防重自动编号 `S01, S02...`）、`+ 检测指标`（行内命名输入，替代硬编码 `"Target N"`）；
  - 每行样本支持原地编辑 `SampleID`、所属 `Group`、可选单次分装体积 `AliquotUL` 与可用余量 `AvailableUL`、以及按行删除；
  - 每列指标支持重命名、删除列与整列全选/反选；
  - 矩阵单元格：Design 态单击或拖拽连续勾画分配（拖拽接入 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) 租约）；Run 态点击在 `待测 → 进行中 → ✓ 完成` 轮转并按 `D-005C-5` 持久化至 Run 记录。
- **底部独立阴性对照区（`renderAllocationControlBand`）**：每个指标独立开关无一抗对照（`No-primary`），支持自定义对照类型（`no_primary` / `isotype_control` / `blank`）与对照名称，绝不混入上方样本区。

#### ③ 后端科学铁律守卫
1. **三计数器严格分离**：`IndependentSampleCount`（唯一非对照样本数）、`AssayUnitCount`（样本×指标已分配单元格数）、`ControlCount`（独立对照数）互不混算（`allocation.go:361-443`）。
2. **绝不静默回退第 0 个指标**：删除 `allocation.go:205-210` 的 `m.Assays[0].Key` 静默锚定；未绑定指标的对照行发射 `SCI-ALLOC-UNBOUND-CTRL` 错误并要求显式指定指标。
3. **阴性对照混入污染拦截**：若样本行 `SampleID` 命中对照命名线索（`no-primary`/`neg_ctrl`/`blank` 等）却标为 `role: sample`，触发 `SCI-ALLOC-CTRL-POLLUTION` 警示并提供一键「移入独立对照区」（`allocation.go:120-131, 388-395`）。
4. **单样本分装余量与缺对照守卫**：`assignedCount * AliquotUL > AvailableUL` 触发 `SCI-ALLOC-LOW-VOL`；有分配样本但无阴性对照的指标触发 `SCI-ALLOC-NO-CTRL`；重复 `SampleID` 触发 `SCI-ALLOC-DUP-SAMPLE` 硬错误。

#### ④ 当前源码实查缺口
- **`P0` 静默锚定第 0 项**：`allocation.go:205-210` 违反铁律 3；`:374-404` 空 `SampleID` 漏报错误却累加 `AssayUnitCount`。
- **`P1` 编辑与布局缺口**：`allocation_matrix_block.go` 无法重命名样本/分组/指标、无法删指定行/列、无 `AliquotUL`/`AvailableUL` 编辑入口、`:58-59` 用 `len+1` 易重号、`:307` 默认指标名英文 `"Target %d"`、`:349` 桌面宽矩阵缺 `ScrollX`、`:379` 超 12 行静默折叠无展开按钮、`:124-138` Run 进度仅存内存易失。
- **`P2` 多对照覆写**：`allocation.go:224-227` 同指标挂载多条独立对照时后项覆盖 `Assays[aIdx].ControlLabel`。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005C-ALLOC-1` | 建 4 样本 × 3 指标（`COL1`/`OCN`/`DAPI`）+ 3 独立无一抗对照 → 点击「同步生成玻片」 | `n=4`、`检测单元=12`、`独立对照=3`（对照不计入 `n`）；下游 `slide_rack` 生成 15 区域 |
| `T-005C-ALLOC-2` | 新增样本名 `"No-Primary-1"`；再设 `S01` `Aliquot=50 µL, Available=100 µL` 并勾 3 项指标 | 分别触发 `SCI-ALLOC-CTRL-POLLUTION` 与 `SCI-ALLOC-LOW-VOL` 中文警示 |
| `T-005C-ALLOC-3` | 构造未勾选任何指标的对照行解析 | 返回 `SCI-ALLOC-UNBOUND-CTRL` 错误，**绝不**自动挂到第 0 列指标 |

---

### 3.3 `factorial_matrix`（多因素实验设计矩阵）

#### ① 真实源码全链路位置
- **文档模型、展开与评估**：`AsterCore/asterdoc/factorial.go:9-431`（`FactorAxis`, `FactorialCell`, `FactorialMatrixModel`, `BuildFactorialCells`, `AssignFactorialRandomOrder`, `EvaluateFactorialMatrix`, `ToBlockMap`, `ParseFactorialMatrix`）
- **可视化组件**：`AsterCore/vizui/factorial_block.go:14-180`（`FactorialMatrixState`, `RenderFactorialMatrixBlock`, `RenderFactorialMatrixContent`）
- **宿主编辑器与运行态接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave5_editors.go:47-80`（`renderFactorialMatrix`）、`widget_tables.go:3242-3245`、`wave5_run_lifecycle.go`

#### ② 完整字段 / 操作清单
- **因素轴编排区（补齐完整编辑）**：支持添加/删除因素轴（2–4 因素，如 `基因型: WT / KO` × `处理: 溶媒 / 药物X` × `时间点: 24h / 72h`）、原地编辑因素名与水平标签（逗号/回车增删水平）、一键「按因素展开全因子格」（保留已有同因子组合的 `n`/`Repeats`/`Role`，避免无谓清零）。
- **全局设计控制**：随机域切换（`仅打乱条件格顺序 cell_order_only` ↔ `独立实验单位级随机 independent_units`）、随机种子 `Seed` 数值输入与「重排随机序」、纯设计参考开关（`DesignOnly`）、批量调整非空白格 `全组 n+1 / n-1`。
- **条件格列表（全字段可编）**：随机序 `#k`、条件组合标签、中文角色下拉（`对照组` / `处理组` / `阳性对照` / `空白对照` — 消除原始英文 `c.Role`）、`geo.DotMatrix` 簇点图、独立样本 `n`（空白格锁定为 0）与技术复孔 `rep` 数值微调、区组标识 `BlockID` 编辑。

#### ③ 后端科学铁律守卫
1. **因素与水平合法性硬守卫**：至少 1 个因素、无空因素名/重复因素名、每因素至少 1 水平且无重复水平（`factorial.go:190-216`）。
2. **生物 `n` 与空白隔离**：非 `blank` 条件格强制 `IndependentN >= 1`（`Blocking: true`，`:223-228`）；**均衡性判断（`Balanced`）与批量 `全组 n±1` 必须跳过 `role == "blank"` 格**，防止空白对照误触发非均衡告警或被错加细胞数。
3. **不完整全因子与无基准对照警示**：`len(nonBlankCells) != ExpectedCombinations` 触发 `incomplete_design` 警示；缺少 `control` 格触发 `missing_control_arm` 警示。
4. **独立单位级随机兑现**：当 `RandomizationScope == "independent_units"` 时，确定性生成各条件格下属的独立单位序列（或一键派生关联 `randomization_blinding` 块），并在表头如实标注当前随机域（绝不硬编码「条件序随机」）。

#### ④ 当前源码实查缺口
- **`P0` 因素轴与多数单元格字段完全不可编**：`factorial_block.go:82-168` 无法增删改因素/水平、无法改 `TechReplicates` / `Role` / `BlockID` / `Seed` 数值 / `RandomizationScope`。
- **`P0` 空白格污染**：`factorial_block.go:97-102` 的「全组 n+1」连 `blank` 格也递增 `n`；`factorial.go:229-233` 均衡检查未跳过 `blank` 格。
- **`P0` `independent_units` 随机域空声明**：`factorial.go:41, 159-180` 仅实现了 `cell_order_only`。
- **`P1` 原始英文枚举与内部 ID 泄漏**：`factorial_block.go:136` 直出 `c.Role`（`"control"`/`"treatment"`），`:156, 162` 按钮暴露 `"cell-1 n-1"`；`factorial.go:141-144` 盲目把第 0 格设为 `control`。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005C-FAC-1` | 建 `2×3` 因素（`基因型: WT, KO` × `剂量: 0, 10, 50 µM`）→ 展开全因子 → 改各格 `n=4, rep=2` 并加 1 个 `空白对照` 格 | 生成 6 条件格 + 1 空白格，总 `n=24`、`复孔槽=48`（含空白槽另计），均衡状态仍为「各组 n 均衡」；点击「全组 n+1」空白格 `n` 保持 `0` |
| `T-005C-FAC-2` | 输入重复水平 `"WT, WT"` 或把某非空白格 `n` 改为 `0` | 分别触发 `duplicate_level` 与 `missing_biological_n` 红色硬阻断 |
| `T-005C-FAC-3` | 界面检查所有徽章与按钮文本 | 零 `"control"`/`"treatment"`/`"cell-1"` 英文与内部编号泄漏 |

---

### 3.4 `randomization_blinding`（分层区组随机与盲码分配）

#### ① 真实源码全链路位置
- **随机化与解盲审计引擎**：`AsterCore/asterdoc/wave6_randomization.go:10-278`（`RandomizeAssignment`, `RandomizationModel`, `PermutedBlockRandomize`, `RedactedAssignments`, `UnblindRandomization`, `ToBlockMap`, `ParseRandomization`）
- **可视化组件**：`AsterCore/vizui/wave6_blocks.go:295-424`（`RandomizationState`, `RenderRandomizationBlock`, `RenderRandomizationContent`）
- **宿主编辑器与运行态接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_editors.go:210-241`（`renderRandomization`）、`widget_tables.go:3254-3257`、`wave6_run_lifecycle.go:141-148`

#### ② 完整字段 / 操作清单
- **随机化配置区（补齐完整编辑，盲态锁定前可配置）**：
  - 处理臂列表（`arms[]`，如 `溶媒对照组` / `药物低剂量` / `药物高剂量`，至少 2 臂）；
  - 分层区组大小（`block_size`，下拉提供合法倍数 `1×K / 2×K / 3×K` 或整数输入校验）；
  - 随机种子（`seed` 整数输入，保证结果 100% 可复现）；
  - 独立实验单位录入（手动批量粘贴 `UnitID, 分层`，或一键从同文档 `factorial_matrix` / `animal_cage` 导入独立单位 ID）；
  - 「生成区组随机表」按钮（已有分配且处于盲态时需二次确认防误重抽！）。
- **盲态脱敏分配表**：展示盲码（`BND-01..N`）、独立单位 ID、分层/区组编号、分组列（盲态显示柔和锁图标 + `已设盲`，解盲后显示真实分组名称）、Run 态已执行勾选（`confirmed`）。
- **解盲审计控制栏（修复断链 + 移出 `wave1Show`）**：操作人输入框、解盲原因（必填）、`审计解盲` 按钮（支持二次确认模态）；底部不可篡改展示全部历史解盲审计日志（操作人 · 原因 · 本地时区时间戳）。

#### ③ 后端科学铁律守卫
1. **无偏分层区组随机（修复 `G-005C-1`）**：
   - 每个 `Stratum` 内部按 `BlockSize` 切分，完整区组内每臂精确等频（零区组×处理混杂）；
   - **残余尾块（`chunkLen < BlockSize`）采用整块洗牌截断**（`D-005C-2`），通过 $\chi^2$ 均匀性统计单测验证 10,000 次不同 Seed 下余数样本落入各臂概率严格趋近 `1/K`（误差 `< 2%`）；
   - `BlockSize < len(Arms) || BlockSize % len(Arms) != 0` 直接返回中文错误，绝不静默篡改。
2. **真盲态隔离与防泄密（按 `D-005C-1`）**：
   - `Blinded == true` 时 UI 经 `RedactedAssignments()` 脱敏为中文 `已设盲`（无 `[BLINDED]`），纯 `.md` 落盘走密封盲底（`seal_sha256` + `.asterlab/blind_keys/` 或显式单文件盲封），阻断源码查看、搜索与 AsterNous 意外透视。
3. **不可篡改解盲审计**：`UnblindRandomization` 强校验非空原因、使用 `time.Now().In(time.Local).Format(time.RFC3339)` 记录本地时间戳、禁止对已解盲状态重复静默覆盖；若重新设盲必须保留既有解盲审计记录以符合科研诚信留痕。

#### ④ 当前源码实查缺口
- **`P0` 尾块非随机偏倚**：`wave6_randomization.go:135-137` 余数 1 例时 100% 分入 `Arms[0]`；`:106-109` 静默覆盖非法 `BlockSize`。
- **`P0` 解盲 UI 彻底失效**：`wave6_editors.go:210-241` 未接线 `OnUnblind` / `OnUnblindAudit`，导致 `wave6_blocks.go:347` 条件恒为 `false`。
- **`P0` `.md` 明文泄密**：`wave6_randomization.go:220` 盲态下仍明文写 `arm: a.Arm`。
- **`P0` 无配置/生成随机表 UI**：`wave6_blocks.go:316-424` 无法录入单位、配置臂/区组大小/种子或触发抽签；且 `:348-388` 输入框包在 `wave1Show` 内会丢焦，`:375` 用 `time.Now().UTC()`，`:418` 直出 `"[BLINDED]"`。

#### ⑤ L1 人类真实操作测试矩阵
| 用例编号 | 真人模拟步骤 | 强断言 |
|---|---|---|
| `T-005C-RND-1` | 配置 2 臂（`溶媒`/`给药`）、区组 `4`、输入 2 分层各 5 例（共 10 例）→ 点击「生成区组随机表」 | 完整区组内精确 `2:2` 平衡；10,000 次随机种子统计测试下各分层第 5 例落入两臂比例在 `[48%, 52%]` 内；盲态下 `.md` 正文与搜索结果零真实臂名泄漏 |
| `T-005C-RND-2` | 输入非法区组 `3`（非 2 的倍数） | 返回中文错误提示，绝不静默改为 `4` |
| `T-005C-RND-3` | 盲态下留空原因点「解盲」→ 填原因 `"全部样本完成盲态读数与质控"` 点「解盲」 | 空原因阻断且输入不丢焦；填原因后成功解盲展示真实分组，审计日志记录本地时区时间戳，刷新重开仍持久保留 |

---

## 4. 中环内核与前端八维完备契约

### 4.1 数据与 `5+N` 有限状态机
1. **`Ideal`（设计就绪态）**：分组/矩阵/因子/盲码结构合法且无阻塞诊断 → 正常展示 `geo.DotMatrix` / 矩阵色块 / 盲态锁徽章。
2. **`Warning-Scientific`（科学风险警示态）**：伪重复（`n=1, rep≥4`）、非均衡设计、缺对照组、疑似对照混入样本行、单样分配超可用体积 → 保留完整交互，在底部展示克制中文诊断条 + 一键修正微动作。
3. **`Error-Blocking`（结构错误阻断态）**：重复组/样本 ID、非法区组大小、非空白格 `n < 1`、未绑定指标的孤立对照行、盲底哈希校验失败 → 清晰标红对应行/项，绝不丢弃用户草稿。
4. **`Blinded-Sealed`（盲态锁定态，专用于 `randomization_blinding`）**：锁定臂名展示与防误重抽，仅开放「审计解盲」受控入口。
5. **`4 类 Empty / 退化态`**：
   - `Empty-NoGroups` / `Empty-NoSamples` / `Empty-NoUnits`：轻引导 + `+ 添加` / `从上游导入`；
   - `Empty-LargeMatrixFold`（`allocation_matrix` > 12 样本）：默认折叠但**提供行内「展开全部 N 样本」按钮**，绝不强迫用户离页；
   - `ReadOnly`（Reading 模式）：隐藏全部结构按钮，保持高密度清晰阅读；
   - `Run-LockedStructure`（Run 模式）：锁定增删组/改因子结构，仅开放 `allocation_matrix` 采样进度勾选与 `randomization_blinding` 确认/受控解盲。

### 4.2 交互、焦点、中文 IME、防自回声与手势仲裁
- **继承 [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md) §3.1**：
  1. `group_table` 彻底迁离 `emitAnyModuleEdit` + `invalidate()`，与其余 3 组件统一走 `emitModuleSelfEdit` + `LastSelfHash` 防自回声 + `focusedKey` 保护；
  2. `randomization_blinding` 解盲输入框与配置输入框全部移出 `wave1Show(st.Rev, ...)` 之外，并全部封装 `wave1FieldPair` + 中文 IME `Composing()` 护栏；
  3. 消除 `widget_tables.go:577, 1201` 循环内裸 `ui.NewSignal` 与 `wave6_editors.go:72` 全局 `*View` 缓存泄漏。
- **继承 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)**：`allocation_matrix` 桌面拖拽连选单元格必须走 `GestureLeaseBrush` 租约，支持 `Esc` 回滚且不触发外层编辑器文本拖选。

### 4.3 防御式 MyGo 布局（4 视口 × 4 主题）
- **100% `theme.GetTokens(c.Theme())`** + `FontFeatures("tnum")`（全部 `n`、`Repeats`、孔数、盲码、随机序 `#k`）。
- **4 视口契约**：
  | 视口 | 布局规则 |
  |---|---|
  | **`3.2K` / `1440px`** | `group_table` 完整单行表格含 `geo.DotMatrix`；`allocation_matrix` 全矩阵直览；`factorial_matrix` 因素轴与条件格舒展对齐 |
  | **`960px`（窄桌面/分屏）** | `allocation_matrix` 宽矩阵外包 `ScrollX` + 顶层 `Overflow(Clip)` 绝不溢卡；`group_table` 因子列超 4 列自动启用水平滚轴；所有配置表单 `wave1FieldPair` 原子换行 |
  | **`402×874`（移动端）** | `group_table` 与 `allocation_matrix` 自动切卡片式每行单样本/单组（保留 `renderAllocationMobileCards` 并补全指标增删）；`randomization_blinding` 解盲栏纵向堆叠按钮 `≥44px` |
  | **4 套主题** | 浅/暖纸/柔暖/纯黑暗室下，色标点取自 `tokens.CategoricalPalette(tok.Dark)`，对照区 `RecessedWell` 层次分明零透字 |

### 4.4 文案与词汇红线
- 全族清除 `"Experimental groups"`、`"Treatment %d"`、`"Marker %d"`、`"Target %d"`、`"[BLINDED]"`、原始英文枚举（`"control"`/`"treatment"`/`"positive_control"`/`"blank"`）及内部 ID（`cell-1`、`SC-07..SC-10`）。
- 统一角色中文映射：`对照组` / `处理组` / `阳性对照` / `阴性对照` / `空白对照`。

### 4.5 横向兄弟组件清扫表（Horizontal Sibling Sweep）
| 文件与精确位置 | 需同步清扫的同类缺陷 | 状态 |
|---|---|---|
| `AsterCore/asterdoc/wave6_randomization.go:106-109, 135-137, 165, 220` | 修复尾块随机偏倚、禁止静默改 `BlockSize`、中文化脱敏词、接入盲底密封协议 | `[ ]` |
| `AsterCore/asterdoc/allocation.go:205-210, 224-227, 374-404` | 删除静默锚定 `m.Assays[0]`、补空 `SampleID` 诊断、支持同指标多对照 | `[ ]` |
| `AsterCore/asterdoc/factorial.go:141-144, 159-180, 229-233` | 均衡性排除 `blank`、兑现 `independent_units` 随机域、取消盲目将 `i==0` 标为 `control` | `[ ]` |
| `AsterCore/asterdoc/asterdoc.go:826-833` | 补充 `group_table` 重复组 ID 校验与伪重复诊断出口 | `[ ]` |
| `AsterCore/vizui/groups_editor.go:51, 105-108, 183, 281-290` | 清除英文默认文案、修复 `len+1` 撞号与无 Key 按钮、收敛 `widget_tables.go` 原地编辑能力 | `[ ]` |
| `AsterCore/vizui/allocation_matrix_block.go:58-59, 86, 124-138, 307, 349, 379` | 补全重命名/删指定行列/体积编辑、`ScrollX`、行内展开全部、Run 进度持久化回调 | `[ ]` |
| `AsterCore/vizui/factorial_block.go:72, 82-168` | 补齐因素轴与水平编辑、禁止「全组 n+1」改空白格、清除原始英文 `c.Role` 与 `cell-1` | `[ ]` |
| `AsterCore/vizui/wave6_blocks.go:316-424` | 补齐随机化配置/抽签 UI、将解盲输入框移出 `wave1Show` + `wave1FieldPair`、本地时区时间戳 | `[ ]` |
| `AsterLab/.../internal/asterdoc/widget_tables.go:163, 220, 246, 512-774, 1201` | 接入删组引用软拦截模态、迁走裸 `ui.NewSignal`、改走 `emitModuleSelfEdit` 并收敛至 `vizui.GroupsEditor` | `[ ]` |
| `AsterLab/.../internal/asterdoc/wave6_editors.go:70-94, 210-241` | 接线 `OnUnblindAudit` 解盲回调 + 密封盲底存储；销毁全局 `wave6Caches` 迁入 `*View` | `[ ]` |

### 4.6 六轴组合交叉矩阵（Cross-Feature Interaction Matrix）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 插入/创建路径**（`+` / `/` / 组件浏览器 / Agent） | 4 组件插入即渲染零 YAML 闪现；空白模板绝不伪造混淆 `BlockID` 或虚拟受试者 | `TestDesignMatrix_InsertRendersCleanTemplate` |
| **2. × 跨块拖拽与高度差**（`1→2→3` 拖拽 + 矩阵连选） | 块外拖选扫过宽矩阵零 60Hz 震荡（`FS-2026-005`）；`allocation_matrix` 块内拖选锁死外层选区（`XC-2026-005`） | `TestDesignMatrix_DragZeroFlickerAndBrushLease` |
| **3. × 块内填表 × 外层同步 × IME** | `group_table` 组名/条件、`allocation` 样本/指标名、`factorial` 因素水平、`randomization` 解盲原因输入中文 IME 0 丢焦 0 跳光标 | `TestDesignMatrix_InPlaceEditingAndIME` |
| **4. × 容器嵌套与文件边界**（`<step>` 嵌套 / BOF / EOF / 多实例） | 同文档并存 2 个 `group_table` 或 2 个 `allocation_matrix` 时 Key/同步目标完全隔离 | `TestDesignMatrix_MultiInstanceAndStepBoundary` |
| **5. × Undo/Redo & 跨组件级联 & Run 态** | 删组级联清理孔板后 `Ctrl+Z` 单步同时还原组与孔位（`XC-2026-001`）；`allocation` 同步玻片可一步 Undo；`randomization` 盲态向下游 `group_compare` 传递且 Run 态结构锁死 | `TestDesignMatrix_CascadeUndoAndBlindPropagation` |
| **6. × 4 视口极端宽度**（`3.2K / 1440 / 960 / 402`） | 8+ 指标宽矩阵在 `960px` 流畅 `ScrollX` 零溢卡；移动端自动卡片化且按钮触控区 `≥44px` | `TestDesignMatrix_DefensiveLayout4Viewports` |

---

## 5. 端到端同步与原子 Undo

1. **跨模块原子事务与 Undo（消费 [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)）**：
   - `group_table` 删组并级联清理 `plate` 孔位、`allocation_matrix` 一键同步更新/创建 `slide_rack` 均打包为单次多块原子 `SourceBytePatch`，按 `Ctrl+Z` 一步完整回退；
   - 普通组名/矩阵勾选/因素调整走 `emitModuleSelfEdit` 屏蔽自身回声，并通过 `afterInlineModuleMutation`（`view.go:6412`）通知下游未编辑模块刷新（如 `plate` 组色标与 `seeding` 组别胶囊）。
2. **盲底密封同步安全**：
   - 盲态密钥文件（`.asterlab/blind_keys/<doc-hash>-<mod-id>.json`）纳入同步忽略或可选端到端加密同步，确保在未授权解盲前局域网/云同步不会提前泄露；一旦执行审计解盲，真实 `arm` 与 `unblind_audit` 一同落入纯 `.md` 实现永久归档。

---

## 6. 分阶段里程碑与 Prototype 清单

- **Phase 0（Prototype 交付与用户拍板）**：交付覆盖 4 组件的交互 Prototype（重点演示：收敛后的 `group_table` 原地编辑+删组引用确认框、`allocation_matrix` 全可编矩阵+宽表滚轴+独立对照区、`factorial_matrix` 因素水平编排器、`randomization_blinding` 抽签配置+盲态密封+审计解盲栏），拍板 `D-005C-1 ~ D-005C-5`。
- **Phase 1（`AsterCore/asterdoc` 统计学与校验内核修复）**：修复 `PermutedBlockRandomize` 无偏尾块截断与非法区组报错、实现盲底密封协议、移除 `allocation.go` 静默锚定 `Assays[0]`、修复 `factorial.go` 空白均衡排除与 `independent_units` 随机、补齐 `group_table` 重复 ID 与伪重复校验。
- **Phase 2（`AsterCore/vizui` 单一权威组件收敛与补全）**：将 `widget_tables.go` 的 `group_table` 收敛回 `vizui/groups_editor.go`；补全 `allocation_matrix` / `factorial_matrix` / `randomization_blinding` 全部编辑表单与中文化文案、清除英文枚举与内部 ID。
- **Phase 3（宿主接线、级联守卫与 L1+L2 验收）**：接线 `wave6_editors.go` 解盲回调与密封存储、消灭全局 `wave6Caches` 泄漏、落地删组引用软拦截模态与 Run 进度持久化，跑通全部 L1 自动化门禁与 L2 4 视口 × 4 主题 `@2x` 人工审验。

---

## 7. 内环：双层验收门禁（L1 + L2）

- [x] **L1 · 随机化与盲态安全 P0（Wave 1 已通过）**：`AsterCore/asterdoc/wave6_randomization_p0_test.go`（`TestRandomization_TailBlockUnbiasedStatistical`、`TestRandomization_InvalidBlockSizeAndArmsRejected`、`TestRandomization_SealedBlindingNoPlaintextLeak`）与 `internal/asterdoc/wave6_scientific_correctness_test.go`（`TestWave6NegativeCompletionGatesSchematicNonExecAndProjection`）`-race` 全绿。
- [ ] **L1 · 其余 3 组件（待 M2）**：`allocation_matrix`、`factorial_matrix`、`group_table` 双脑收敛与删组引用守卫回归测试。
- [ ] **L2 · 真实窗口 `@2x` 像素审验**：待 L2 实机像素审验（4 视口 × 4 主题）。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 全量源码审计 | `randomization_blinding` 尾块单余数 100% 固定落入第 0 组、编辑器未接解盲回调导致解盲按钮不可见、盲态 `.md` 明文泄密 | `wave6_randomization.go:135-137, 220` 顺序截取与明文序列化；`wave6_editors.go:210-241` 未设 `OnUnblindAudit` | 同步审计全部 Wave 6 编辑器回调接线与全局缓存生命周期 | 待落 `TestRandomization_TrailingBlockUnbiased10kSeeds` & `TestRandomization_SealedBlindedNoPlaintextArm` | 本 RFC §0.5 & §3.4 |
| 2026-12-29 / 全量源码审计 | `allocation_matrix` 未勾指标对照行静默回退 `Assays[0]`；`factorial_matrix` 「全组 n+1」错增空白格 `n` 且因素轴只读 | `allocation.go:207` 违背铁律 3 静默取第 0 项；`factorial_block.go:97` 与 `factorial.go:229` 未跳过 `blank` | 同步清扫本族全部 4 组件英文枚举/内部 ID 泄漏与 `blank` 隔离 | 待落 `TestAllocation_UnboundControlNoSilentFallback` & `TestFactorial_BlankExcludedFromBalanceAndBulkN` | 本 RFC §3.2 & §3.3 |
| 2026-12-29 / 全量源码审计 | `group_table` 存在 `vizui` 与 `AsterLab` 双脑分裂、编辑触发整块刷新丢焦、删组无下游孔板引用拦截导致文档验证崩坏 | `widget_tables.go:512-774` 独立实现且用 `emitAnyModuleEdit`+`invalidate()`，删除零引用检查 | 同步收敛 `vizui/groups_editor.go` 为唯一权威渲染并清扫循环内裸 `ui.NewSignal` | 待落 `TestGroupTable_DeleteReferencedGroupGuardAndPseudoRepWarn` & `TestDesignMatrix_InPlaceEditingAndIME` | 本 RFC §3.1 & §4.5 |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 1 落地**：修复 `wave6_randomization.go` 尾块完整区组无偏截断、拒绝非法 `BlockSize` 与分离密封盲底防明文 `arm` 写盘泄密（并同步对齐 `wave6_scientific_correctness_test.go` 验证 `SealRandomization → ToBlockMap → ParseRandomization → UnblindWithSealedKey`）；`group_table`/`allocation_matrix`/`factorial_matrix` 留 M2 | — | `AsterCore/asterdoc/wave6_randomization.go` + `internal/asterdoc/wave6_scientific_correctness_test.go` | `TestRandomization_TailBlockUnbiasedStatistical`、`TestRandomization_InvalidBlockSizeAndArmsRejected`、`TestRandomization_SealedBlindingNoPlaintextLeak`、`TestWave6NegativeCompletionGatesSchematicNonExecAndProjection` | 标为 Partially Implemented · M2 Pending |
