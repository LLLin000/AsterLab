# 03 · 科学组件完整目录与七大共享引擎架构（Component Catalog & Shared Engines）

- **日期**：2026-12-13
- **波次**：Wave 2A（AsterLab Scientific Component Atlas 核心规格）
- **状态**：研究与架构设计规格（不修改生产代码；不突破 `docs/asterdoc-contract.md` 既定模块组合铁律）
- **上游依据**：
  - [01 · 竞品与标准横向对标基准](file:///D:/L/AI/AsterLab/AsterLab/docs/research/component-atlas/01-competitive-and-standards-benchmark.md)
  - [02 · 实验需求分类全集与 40 组探索集拆解](file:///D:/L/AI/AsterLab/AsterLab/docs/research/component-atlas/02-experimental-requirements-taxonomy.md)
  - [05 · 已有能力与缺口审计](file:///D:/L/AI/AsterLab/AsterLab/docs/research/component-atlas/05-existing-capability-gap-audit.md)
  - 代码底座核验：`AsterCore/asterdoc/spec/modules.json`（21 个注册模块）、`AsterCore/asterviz/catalog.go`（44 个注册视觉组件）、`AsterCore/vizui/labsticker/assets/`（26 个矢量耗材/模式动物 SVG）、`AsterLab/docs/asterdoc-contract.md`

---

## 0. 架构定位与硬边界

本目录定义 AsterLab 的 **7 大底层共享引擎（`ENG-01..ENG-07`）** 与 **34 个正交科学组件（`SC-01..SC-34`）**。

1. **产品能力目录，而非 34 个独立底层数据类型**：`SC-01..SC-34` 是**面向科研用户与产品界面的能力编号（Product Capability IDs）**，不等同于 34 个独立 AsterML 数据类型。内部严格区分为四类性质——**科学对象编辑器**（创建与修改科学事实，如孔板 `SC-01`、分组 `SC-07`）、**科学计算工具**（据输入生成确定性配液/换算结果，如 `SC-11..16`）、**科学表达视图**（将同一底层对象投影为热图/标曲/时间轴，如 `SC-21`, `SC-24`, `SC-25..27`）与**独立业务工作台**（`SC-10`, `SC-17`, `SC-18`, `SC-20`, `SC-22`, `SC-23`, `SC-30`）。例如孔板布局（`SC-01`）、执行孔位打卡与孔板读数热图（`SC-24`）**必须共享同一底层 `plate@1` 对象身份与关联读数，绝不重复建表或由 Renderer 自持平行事实**；全部能力仍归约于 `AsterML v2` 通用层-1 模块 + 层-2 科学原语与 `ENG-01..ENG-07`。
2. **三层分离（LLM-Friendly Contract）**：所有组件严格分离为：
   - **语义输入层（LLM Intent/Semantic Schema）**：AI Co-author 只需输出极简科学意图与参数（如 `component: plate`, `format: 96`, `groups`），**严禁让 LLM 手算体积、手绘 SVG 孔板矩形或手排日历坐标**；
   - **确定性引擎层（Engine Kernel）**：由 `AsterCore`（`scimath`、`plate_layout`、`scigraph`、`schedule`、`analysis`、`geometry`、`astercmd`）确定性计算坐标、量纲、守恒、容量与统计结果，并生成可审计校验诊断；
   - **视觉呈现层（VizUI Projection）**：由 `AsterCore/vizui` 按四档密度（`Micro / S / M / L`）与三态（`Design / Reading / Run`）同源渲染，保证 Desktop / Mobile / Nous Chat 一致。
3. **草案宽容与正式产出阻断分离**：空白草案、含待定项或存在计算异常的实验草稿**随时允许保存与恢复**（内联展示红/黄诊断标识）；**仅阻止错误或未收敛的结果进入正式计算输出与可执行 `Run` 计划**，同时严守「**未知 ≠ 否 / 零 / 不适用**」。

---

## 一、底层 7 大共享引擎架构（Shared Engines `ENG-01..ENG-07`）

### 1.1 七大引擎总览矩阵

| 引擎编号 | 引擎名称 | 核心职责与科学不变量 | 权威代码底座（`AsterCore` / `AsterNous`） | 支撑组件 | 当前审计状态（据 `05`） |
|---|---|---|---|---|---|
| **`ENG-01`** | **Spatial Grid Engine**<br>（空间网格与容器引擎） | 离散坐标寻址、行列拓扑校验、方向性序列填充、单孔/单槽物理容量与边缘效应守卫、容器通量推荐 | `AsterCore/asterdoc/asterdoc.go` (`Plate`, `ValidPlateWell`)<br>`AsterCore/asterdoc/plate_layout.go` (`PlateLayoutPlan`, `LayoutRowMajor`)<br>`AsterCore/asterviz/container_advisor.go` (`AdviseContainers`)<br>`AsterCore/vizui/projection_plate.go` (`RenderPlateProjection`) | `SC-01..SC-06` | **主干成熟**：标准孔板与 `rack_1d`/`dish`/`cohort` 契约齐全；冻存库位 UI 需精修，动物笼位/胶泳道需专用投影绑定 |
| **`ENG-02`** | **Sample & Relation Mapping Engine**<br>（样本关系与科学图谱引擎） | 跨模块语义连线、生物来源 `biological_source_id` 与处理分配单位 `allocation_unit_id` 隔离、防伪重复、1→N 衍生谱系追踪 | `AsterCore/asterdoc/scigraph.go` (`SciGraph`, `BuildSciGraph`, `BiologicalUnit`, `ContextAt`)<br>`AsterCore/asterdoc/scigraph_edges.go` (`EdgeExactObjectRef`, `EdgeSampleLineage`, `EdgeCalcDependency`)<br>`AsterCore/asterviz/projections.go` (`AllocationMatrixData`)<br>`AsterCore/vizui/projection_allocation.go` (`RenderAllocationProjection`) | `SC-07..SC-10`, `SC-19` | **图谱成熟，缺随机化**：`SciGraph` 与 `allocation_matrix` 已就绪；区组随机化与盲码映射模块完全缺失 |
| **`ENG-03`** | **SciMath & Formula Engine**<br>（科学计算与量纲引擎） | UCUM 量纲解析与换算、$C_1V_1=C_2V_2$、质量守恒（$\sum f_i=1$）、上游 `SciGraph` 变量联动、物理可行性约束求值 | `AsterCore/scimath/units.go` (`ConcFactorToBase`, `ConvertConcWithMW`, `DilutionC1V1`)<br>`AsterCore/scimath/quantity.go` (`ParseQuantity`, `FormatQuantity`)<br>`AsterCore/scimath/expr.go`, `quantity_eval.go` (`EvalConstraint`)<br>`AsterCore/asterdoc/calc_eval.go` (`EvalCalculator`, `CalcResult`)<br>`AsterCore/vizui/projection_ratio.go`, `projection_multicomp.go`, `projection_ladder.go` | `SC-11..SC-17` | **计算核心成熟，缺细胞计数/离心预设**：`ratio_bar`/`multi_component`/`ladder` 齐全；细胞计数接种与 RPM↔RCF 需补入 `scimath`，须清除 `right_drawer.go` 重复计算 |
| **`ENG-04`** | **Time & Schedule Engine**<br>（时间线与排程引擎） | 相对时间锚点（`offset` + `duration`）、步骤串行/并行拓扑、跨天日历映射与冲突标红、热循环嵌套循环耗时、计划 vs 实际偏差核对 | `AsterCore/schedule/schedule.go` (`Event`, `FilterEvents`, `SummarizeUpcoming`)<br>`AsterCore/asterdoc/schedule.go` (`ScheduleProjection`, `ProjectSchedule`, `PreviewReschedule`, `PlanVsActualReview`)<br>`AsterCore/asterviz/catalog.go` (`timeline`, `sequence`, `parallel`, `repeat`) | `SC-18`, `SC-20..SC-23` | **后端完备，缺独立 UI**：`PlanVsActualReview` 与日历聚合已稳定；`vizui` 缺独立 `projection_timeline.go` 与热循环阶梯编辑器 |
| **`ENG-05`** | **Analysis & Curve Engine**<br>（读数分析与拟合引擎） | 显式数据状态（`Raw/Missing/Invalid/Undetected`，拒绝缺失当零）、OLS/4PL 曲线拟合与超量程警告、IC50、$2^{-\Delta\Delta C_t}$、组间统计对比 | `AsterCore/analysis/analysis.go` (`CellStatus`, `Provenance`, `AnalyzeCCK8`, `AnalyzeQPCR`)<br>`AsterCore/asterviz/projections_extended.go` (`StandardCurveProjectionData`, `ResolveStandardCurveProjection`)<br>`AsterCore/vizui/projection_curve.go` (`RenderStandardCurveProjection`) | `SC-24..SC-28` | **缺高阶模型与结果看板**：仅具线性 OLS 标曲与 CCK-8/qPCR 纯函数；缺 4PL/5PL/IC50 拟合、显著性检验（t/ANOVA）与专用结果 UI |
| **`ENG-06`** | **Geometry, Anchoring & LabSticker Engine**<br>（几何、锚点与耗材贴纸引擎） | 声明式 2D 图元渲染、像素-物理比例尺校准（`scale_bar`）、耗材动态液面与锚点命中（`WellAnchor`/`PipetteAnchor`）、图像 ROI 叠加 | `AsterCore/asterviz/geometry.go` (`GeometryShape`, `GeometryCanvasData`, `ResolveGeometryCanvas`)<br>`AsterCore/vizui/geometry_canvas.go` (`mygo/ui.Painter` 矢量渲染)<br>`AsterCore/vizui/labsticker/` (`catalog.go`, `animals.go`, `anchors.go`, `dynamic_parts.go`, `assets/*.svg` 共 26 枚) | `SC-29..SC-33` | **画布与贴纸成熟，缺专向结构投影**：2D 画布与 26 枚 SVG 完备；WB 裁膜/胶泳道缺基于分子量对数轴的专用投影与碰撞校验 |
| **`ENG-07`** | **Editorial & Manuscript Engine**<br>（文档排版、命令与事务引擎） | 原子文档命令注册、Markdown-First AST 协同编辑、乐观锁与 WAL 审批闸门、多端场景卡渲染、排版组合容器 | `AsterCore/astercmd/registry.go` (`DefaultRegistry`, `ExecuteBatch`)<br>`AsterCore/vault/` (`LiveDocument`, `VaultIndex`, `BasesQuery`)<br>`AsterCore/vizui/` (`editorial_canvas.go`, `scene_card.go`, `coauthor_editor.go`)<br>`AsterNous/pkg/tx/wal.go` (`HarnessGate`) | `SC-34` 及全部组件宿主通道 | **交易与排版底座成熟**：`HarnessGate` 与 `SceneCardState` 已跨端共享；需淘汰 `mygo-run/internal/manuscript/` 7 个旧渲染器并统一 Undo |

### 1.2 七大引擎的分层架构与细节设计

#### `ENG-01` Spatial Grid Engine（空间网格与容器引擎）
- **拓扑体系**：统一抽象四类物理空间——① 二维矩形网格（`4/6/12/24/48/96/384` 标准孔板及 `9×9`/`10×10` 冻存盒与管架）；② 一维线性序列（`rack_1d`，承载琼脂糖/SDS-PAGE 泳道、8 联排 PCR 管、线性染色架）；③ 极坐标/扇区圆形空间（`dish`，35/60/100 mm 培养皿扇区与孔内 Dome 坐标）；④ 离散槽位集合（`cohort`，动物笼位、患者/样本个体池）。
- **核心算法与守卫**：`PlateLayoutPlan` 按 `LayoutRowMajor` / `LayoutColMajor` 自动将分组与技术复孔映射到物理坐标；单孔累加体积不可超过容器额定工作体积（`max_working_vol_ul`）；针对 96/384 孔板支持边缘孔（A1–A12/H1–H12/第 1 与 12 列）蒸发风险提示与自动 PBS 留边填充。
- **与 `05` 审计的衔接**：复用 `AsterCore/vizui/projection_plate.go`，替换 `mygo-run` 早期旧渲染器；冻存盒与仓库（`pantry_store.go`）接入统一槽位网格状态。

#### `ENG-02` Sample & Relation Mapping Engine（样本关系与科学图谱引擎）
- **科学身份三元组**：为杜绝“把 3 个技术复孔误算为 $n=3$”，强制区分 `biological_source_id`（原始供体/动物/细胞批次）、`allocation_unit_id`（独立施加干预的分配单位）与 `n_basis_id`（统计独立样本量计算基准）。
- **依赖图谱（`SciGraph`）**：自动解析 `EdgeExactObjectRef`、`EdgeSharedCondition`、`EdgeSampleLineage`（1→N 分装/传代/切片）与 `EdgeCalcDependency`，使下游配液、板图和读数表实时感知上游分组规模变化。
- **待补能力**：在 `AsterCore/asterdoc` 或 `analysis` 中新增确定性随机数种子驱动的完全随机、区组随机（Block Randomization）与双盲编码对照表生成。

#### `ENG-03` SciMath & Formula Engine（科学计算与量纲引擎）
- **量纲安全**：所有数值携带标准 UCUM 单位（校验自 `spec/units.json`），通过 `ConcFactorToBase` 与 `ConvertConcWithMW` 处理 `M/mM/µM/nM` 与 `mg/mL/µg/mL/ng/µL` 换算，拒绝裸数字拼接。
- **计算原语族**：覆盖单步稀释（$C_1V_1=C_2V_2$）、多组分守恒混合（$\sum V_i = V_{\text{total}}$）、Master Mix 规模乘法（$N_{\text{rxn}} \times (1 + \text{overage\%})$）、连续梯度倒推（保证终管体积充裕且提示小于移液器最小可靠量程如 $<0.5\ \mu\text{L}$ 的步骤）、细胞血球计数与接种换算、离心 `RCF = 1.118 × 10^-5 × r_cm × RPM^2` 互转。
- **待补能力**：补齐细胞计数/接种、离心公式预设，并彻底移除 `mygo-run/internal/shell/right_drawer.go` 中的重复计算函数。

#### `ENG-04` Time & Schedule Engine（时间线与排程引擎）
- **相对时间模型**：每个步骤支持 `offset`（相对实验起始 `t0` 或锚点步骤的偏移，如 `+24 h`、`Day 3`）与 `duration`（操作持续时长），使协议脱离绝对日历仍保持可复用性。
- **动态投影与闭环**：`ProjectSchedule` 将相对时间投影至个人跨文档日历（参考 LaBook 冲突标红）；`PlanVsActualReview` 在 Run 完成后保留计划值与实际值双轨对照；`ThermalProgram` 专用于温控斜率（ramp rate）、保持时长与 `repeat × N` 循环计算。
- **待补能力**：补齐 `AsterCore/vizui/projection_timeline.go` 比例尺时间条及交互式温控折线编辑器。

#### `ENG-05` Analysis & Curve Engine（读数分析与拟合引擎）
- **四态数据卫生**：严格区分 `Raw`（有效实测）、`Missing`（未测/空白）、`Invalid`（污染/气泡剔除）与 `Undetected`（低于检测限 `<LOD` 或 Ct>40），严禁静默填 `0` 参与均值计算。
- **计算与图形分离**：分析纯函数运行于 `AsterCore/analysis`，输出带误差棒、置信区间、回归方程与外推标志的结果对象，交由 `vizui` 绘制标准曲线、IC50 曲线、板热图与组间统计图。
- **待补能力**：将 `ResolveStandardCurveProjection` 从单一 OLS 扩展至 4PL/5PL 非线性拟合与残差展示；在 `AsterCore/analysis` 中补入独立样本 t 检验、单/双因素 ANOVA、Mann-Whitney / Kruskal-Wallis 及生存/动力学汇总接口，并补齐 `AnalyzeCCK8`/`AnalyzeQPCR` 的可视化看板。

#### `ENG-06` Geometry, Anchoring & LabSticker Engine（几何、锚点与耗材贴纸引擎）
- **双模式 2D 画布**：`Quantitative` 模式绑定真实物理长度标尺（`mm` / `µm` / `kDa`），像素位移严格对应物理尺度计算（供抑菌圈、划痕、多层膜厚、WB 裁膜使用）；`Schematic` 模式用于示意通路、实验装置与步骤操作图。
- **动态耗材库（`labsticker`）**：复用 26 枚专业矢量 SVG（1–18 覆盖 PCR 联排/EP 管/冻存管/离心管/瓶/三角瓶/冻存盒/管架/P100 移液器，20–27 覆盖白鼠/黑鼠/裸鼠/大鼠/兔/比格犬/豚鼠/斑马鱼），通过 `DrawDynamicVessel` 依据 `ENG-03` 计算出的体积比例实时渲染液面高度与锚点连线。

#### `ENG-07` Editorial & Manuscript Engine（文档排版、命令与事务引擎）
- **单一写入通道**：不论是人类在界面直接拖拽编辑，还是 AI Co-author 调用 `edit` 工具，所有持久化修改均通过 `AsterCore/astercmd` 原子批处理与 `HarnessGate`（WAL 日志 + `expectedHash` 乐观锁 + 幂等键）执行，确保历史 Run 冻结快照绝不被篡改。
- **统一排版容器**：`catalog.go` 中的 `manuscript`、`column`、`row`、`grid`、`wrap`、`aside`、`margin_note`、`figure`、`prose`、`formula` 构成图文混排与旁注系统，实现 Design / Reading / Run 三态同源显示。

### 1.3 四级密度投影与三态渲染通用契约

为避免下文 34 个组件重复赘述通用机制，此处确立全局四级密度与三态规范，各组件节内仅详述其**特有投影与交互差异**：
- **四级投影密度（`Micro / S / M / L`）**：
  - `Micro`（大纲胶囊 / 芯片 / 状态徽章，高度 24–32 dp）：仅展示组件核心标识、关键计数或 1 个合规状态灯。
  - `S`（Compact 摘要卡，列宽 1/2 或卡片折叠态）：展示核心参数摘要、缩略网格/迷你趋势线与首要结论数字。
  - `M`（Body 标准阅读与轻量交互态，文档主栏常规宽度）：展示完整结构化视图（标准孔板/分组色块/标准曲线/时间条）与关键直接交互。
  - `L`（Operate / Workbench 全功能操作台或弹窗展开态）：解锁全部物理标尺拖拽、批量框选、多维面板、公式溯源与数据导入导出。
- **三态生命周期（`Design / Reading / Run`）**：
  - `Design`：全部结构参数可写；上游变更触发联动重算；显示科学规范预警（如缺少对照、超量程、边缘孔警告）。
  - `Reading`（审阅 / Notebook / AI Card）：只读高密度排版；保留公式溯源悬浮提示、计划 vs 实际偏差徽章与引用跳转。
  - `Run`（冻结执行实例）：设计基线与 Protocol 参数只读锁定；仅开放实测值（`run_actual`）、打卡勾选、异常偏差说明与原始文件/图片挂载。

---

## 二、科学组件完整目录索引（`SC-01..SC-34`）

| ID | 组件名称 | 能力性质 | 所属领域 | 主绑定引擎 | AsterML / AsterViz 载体映射 | 现状定位（据 `05`） |
|---|---|---|---|---|---|---|
| `SC-01` | 微孔板布局器（6–384 孔） | 对象编辑器 | D1 空间与容器 | `ENG-01`, `ENG-02` | `plate@1` (`4..384`) / `plate`, `plate_grid` | 已成熟实现（待替换旧壳渲染） |
| `SC-02` | 冻存盒与样本架（9×9 / 管架） | 对象编辑器 | D1 空间与容器 | `ENG-01`, `ENG-06` | `plate@1` + `pantry://` + `labsticker` (`13..17`) | 需要视觉精修与消耗联动 |
| `SC-03` | 培养皿与小室布局（35/60/100 mm / Transwell / Dome） | 对象编辑器 | D1 空间与容器 | `ENG-01`, `ENG-06` | `plate@1` (`dish`) / `dish`, `canvas` | 部分已有（`dish` 需增强双室/Dome 态） |
| `SC-04` | 玻片与染色架布局 | 对象编辑器 | D1 空间与容器 | `ENG-01`, `ENG-02` | `plate@1` (`rack_1d` / 玻片区) / `allocation_matrix` | 已有底层映射，缺专用玻片切片视图 |
| `SC-05` | 电泳凝胶泳道规划器（琼脂糖/SDS-PAGE） | 对象编辑器 | D1 空间与容器 | `ENG-01`, `ENG-06` | `plate@1` (`rack_1d`) + `ladder` + `canvas` | 缺专用 Marker 对数校准投影 |
| `SC-06` | 动物笼位与采样分配器 | 对象编辑器 | D1 空间与容器 | `ENG-01`, `ENG-02` | `plate@1` (`cohort`) + `labsticker` (`20..27`) | 已有 `cohort` 与动物 SVG，缺笼位视图 |
| `SC-07` | 实验分组与对照设计器 | 对象编辑器 | D2 分组与关系 | `ENG-02` | `group_table@1`, `group@2` / `group_strip` | 已成熟实现（需强化 `n_basis_id` 警告） |
| `SC-08` | 多因素正交矩阵（Factorial Design） | 对象编辑器 | D2 分组与关系 | `ENG-02` | `group_table@1` (`factors`) / `allocation_matrix` | 数据模型已支持，缺多维正交矩阵 UI |
| `SC-09` | 样本-检测映射矩阵（Sample × Assay / 玻片 / 泳道） | 对象编辑器 | D2 分组与关系 | `ENG-02` | `SciGraph` + `sample@2` + `assay@2` / `allocation_matrix` | 已成熟实现 |
| `SC-10` | 随机化与设盲分配器 | 独立工作台 | D2 分组与关系 | `ENG-02`, `ENG-01` | `group_table@1` + `plate@1` + `SciGraph` | **完全缺失（待新建算法与盲码卡）** |
| `SC-11` | 单次稀释与比例配液（`ratio_bar` + $C_1V_1=C_2V_2$） | 计算工具 | D3 计算与配制 | `ENG-03` | `calculator@1` / `ratio_bar` | 已成熟实现 |
| `SC-12` | 多组分工作液 / Master Mix 配制 | 计算工具 | D3 计算与配制 | `ENG-03`, `ENG-02` | `calculator@1` (`group_mastermix`) / `multi_component` | 已成熟实现 |
| `SC-13` | 连续梯度稀释阶梯（倍比/十倍/对数） | 计算工具 | D3 计算与配制 | `ENG-03`, `ENG-01` | `calculator@1` / `ladder` | 已成熟实现 |
| `SC-14` | 细胞计数与接种密度计算器 | 计算工具 | D3 计算与配制 | `ENG-03`, `ENG-01` | `calculator@1` 预设 + `param_table@1` | **完全缺失（待补 `scimath` 公式与 UI）** |
| `SC-15` | 离心换算器（RPM ↔ RCF + 转子半径） | 计算工具 | D3 计算与配制 | `ENG-03` | `calculator@1` 预设 + `instrument_profile@2` | 需补充转子半径库与标准换算 |
| `SC-16` | 摩尔与质量体积配液计算器 | 计算工具 | D3 计算与配制 | `ENG-03` | `calculator@1` + `scimath/units.go` | 核心已有，须淘汰 `right_drawer.go` 重复代码 |
| `SC-17` | 试剂与耗材预算校验器（关联 `pantry://`） | 独立工作台 | D3 计算与配制 | `ENG-03`, `ENG-01` | `material@2` + `calculator@1` + `pantryStore` | 已有底层库存存储，缺消费预扣校验 UI |
| `SC-18` | 顺序与并行分支流程图（Sequence/Parallel/Join） | 独立工作台 | D4 操作与流程 | `ENG-04`, `ENG-06` | Markdown `#@`/`##@` 步骤头（兼容旧 `subflow@1`/`step@1`） / `sequence`, `parallel`, `series` | 已有 `catalog` 注册，缺高保真连线编排 UI |
| `SC-19` | 液体转移与分装关系图（Transfer / Aliquot / 1→N） | 表达视图 | D4 操作与流程 | `ENG-02`, `ENG-06` | `SciGraph` (`EdgeSampleLineage`) + `vessel` / `pipette` | 已有图谱与动态贴纸，缺转移拓扑投影 |
| `SC-20` | 条件排障分支卡（Troubleshooting If/Else） | 独立工作台 | D4 操作与流程 | `ENG-04`, `ENG-07` | `param_table@1` + `checklist@1` / `aside` | 需规范化分支判定契约与 Run 分支记录 |
| `SC-21` | 比例区间时间线（Timeline Strip） | 表达视图 | D5 时间与规划 | `ENG-04` | `timer@1` (`window`) / `timeline` | 已有后端投影，缺 `vizui/projection_timeline.go` |
| `SC-22` | 跨天/周期排程日历（换液/给药/采样） | 独立工作台 | D5 时间与规划 | `ENG-04` | `ScheduleProjection` + `calendar.go` | 已成熟实现（待增强动态顺延联动） |
| `SC-23` | 温控与热循环程序编辑器 | 独立工作台 | D5 时间与规划 | `ENG-04`, `ENG-05` | `timer@1` / `repeat` + `chart`（阶梯折线） | 缺交互式温控阶段折叠/循环曲线 UI |
| `SC-24` | 孔板原始读数与热图（OD/荧光/发光） | 表达视图（复用 `plate@1`） | D6 读数与分析 | `ENG-05`, `ENG-01` | `data_table@1` (`matrix`) + `readout@2` / `plate` | 矩阵解析已有，缺四态热图渲染面板 |
| `SC-25` | 标准曲线与未知样反算（OLS / 加权 / 4PL） | 表达视图 | D6 读数与分析 | `ENG-05`, `ENG-03` | `readout@2` / `standard_curve` | 已有 OLS 标曲；需按检测方法扩展拟合与定量范围诊断 |
| `SC-26` | 剂量响应与生长/动力学曲线（IC50 / 生长 / 缓释） | 表达视图 | D6 读数与分析 | `ENG-05` | `analysis.AnalyzeCCK8` + `readout@2` / `chart` | **缺 IC50/动力学拟合模型与结果看板** |
| `SC-27` | 相对定量与组间对比图（$\Delta\Delta C_t$ / 柱状 / 箱线 / 散点） | 表达视图 | D6 读数与分析 | `ENG-05`, `ENG-02` | `analysis.AnalyzeQPCR` + `chart` | **缺方法感知统计诊断（t/ANOVA）与误差棒结果看板** |
| `SC-28` | 通用结构化实验数据记录表（`data_table`） | 对象编辑器 / 视图 | D6 读数与分析 | `ENG-05`, `ENG-07` | `data_table@1` + `readout@2` | 已成熟实现（需绑定细分未检出原因与矩阵对齐） |
| `SC-29` | 多层结构截面（材料涂层 / 组织 / 液相分层） | 表达视图 | D7 结构与示意 | `ENG-06`, `ENG-03` | `param_table@1` + `canvas` (`Quantitative`) | 已有几何画布，缺层叠厚度约束专项投影 |
| `SC-30` | WB 裁膜与 Marker 抗体规划器 | 独立工作台 | D7 结构与示意 | `ENG-06`, `ENG-02` | `plate@1` (`rack_1d`) + `canvas` + `group_table@1` | **完全缺失（高价值原生交互优先补齐）** |
| `SC-31` | 定量二维尺寸与物理标尺画布（`Quantitative`） | 表达视图 | D7 结构与示意 | `ENG-06`, `ENG-03` | `canvas` + `overlay` + `scale_bar` | 已成熟实现（待绑定实测直径/面积回写） |
| `SC-32` | 实拍图 ROI 标注与多条件对照卡 | 表达视图 | Base 基础表达 | `ENG-06`, `ENG-07` | `figure@1` + `attachment@1` + `overlay` / `facet` | 已有画布与拍照，缺对齐标尺对照面板 |
| `SC-33` | 自由二维几何与分子/通路示意图（`Schematic`） | 表达视图 | Base 基础表达 | `ENG-06`, `ENG-07` | `figure@1` + `canvas` + `labsticker` | 已成熟实现（受 `figure@1` 非数据载体铁律约束） |
| `SC-34` | 科学正文、公式、参数表、旁注与检查清单 | 对象编辑器 | Base 基础表达 | `ENG-07` | `prose@1`, `param_table@1`, `checklist@1`, `formula`, `margin_note` | 核心完备，`checklist` 缺 `vizui` 独立 L2 投影 |

---


## 三、34 个正交科学组件详细规格（`SC-01..SC-34`）

> 说明：以下 34 个组件全部归约于 `ENG-01..ENG-07` 与 AsterML v2 十个通用层-1 模块中；四级密度与三态通用契约已在 §1.3 定义，下文第 7、8 项聚焦各组件**特有的差异化表现**。

---

### D1 · 实验空间与容器（`SC-01..SC-06`）

#### `SC-01` 微孔板布局器（6–384 孔）
1. **科学语义定位**：承载多孔板类实验的物理孔位分配、组别/浓度/复孔映射与边孔蒸发风险控制（如 CCK-8、ELISA、RT-qPCR、MIC）。
2. **所属领域与绑定引擎**：D1 空间与容器 ｜ `ENG-01` Spatial Grid, `ENG-02` Sample Mapping。
3. **AsterML / AsterViz 载体映射**：`plate@1`（`4/6/12/24/48/96/384`）→ `vizui/projection_plate.go`（`plate`, `plate_grid`）。
4. **语义输入契约（LLM Intent Schema）**：`{plate_format, groups[], replicates, fill_direction, edge_guard_mode, control_roles[]}`；禁止模型手算 `A01..H12` 矩形像素坐标。
5. **确定性引擎计算与输出**：`PlateLayoutPlan` 输出逐孔分配表、`well_total_vol_ul`、各组已配孔数与边缘空孔列表。
6. **物理/数学不变量与红线守卫**：单孔累积加样体积 $> \text{max\_working\_vol\_ul}$ 时触发确定性阻断；启用 `edge_guard` 时外圈被分配实验组触发警告；缺失对照触发 Design 告警。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `96W · 72/96 占孔` 胶囊；`S` 为缩略色块热图；`M` 为带行列坐标与分组图例的完整板图；`L` 解锁框选/行填充/排枪对齐与单孔体积审计抽屉。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 支持鼠标拖拽框选、行列整批指派与一键留边；`Reading` 支持悬停查看每孔组分/浓度/体积；`Run` 锁定板图，仅开放单孔状态打卡（异常孔/污染标记）。
9. **上游/下游联动接口**：订阅 `SC-07` 分组与 `SC-13` 梯度；广播实际总孔数/反应数至 `SC-12`（Master Mix）、`SC-14`（接种）与 `SC-24`（孔板读数热图）。
10. **移动端（`<680dp`）降级策略**：96/384 孔板切换为“按组/按行分段摘要 + 可双指缩放局部网格”，点击孔位弹出 `mobile.Sheet` 编辑详情。

#### `SC-02` 冻存盒与样本架（9×9 / 管架）
1. **科学语义定位**：解决细胞冻存管、组织/血清分装管、试剂母液在 `9×9`/`10×10` 冻存盒或试管架中的空间定位与库存追溯。
2. **所属领域与绑定引擎**：D1 空间与容器 ｜ `ENG-01` Spatial Grid, `ENG-06` LabSticker (`13..17`)。
3. **AsterML / AsterViz 载体映射**：`plate@1` (`cryobox_9x9` / `rack`) + `pantry://` + `labsticker` → `projection_plate.go`。
4. **语义输入契约（LLM Intent Schema）**：`{box_id, grid_dims, slot_assignments[], sample_batch_ref, storage_temp}`。
5. **确定性引擎计算与输出**：校验槽位唯一性、空余槽位数、冻存管代次/日期索引及与 `pantry_store` 的出入库差额。
6. **物理/数学不变量与红线守卫**：同一物理槽位不可重复分配两个未出库样本（阻断）；未知样本来源不猜填 `passage=0`，保留 `[待补代次]`。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示盒号与占用率 `64/81`；`S` 为迷你 `9×9` 占位点阵；`M` 显示带样本标签与温度徽章的盒网格；`L` 联动库存搜索、入库/出库/销毁流水线。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 预设拟存入槽位；`Reading` 高亮当前实验关联管位；`Run` 扫码或点选实际入盒/取用管位并同步扣减/更新 `pantry://`。
9. **上游/下游联动接口**：订阅 `SC-01`/`E03` 细胞批次与 `SC-19` 分装输出；联动 `SC-17` 库存台账。
10. **移动端（`<680dp`）降级策略**：`9×9` 网格支持单指滑动定位 + 底部槽位详情条，避免窄屏文字重叠。

#### `SC-03` 培养皿与小室布局（35/60/100 mm / Transwell / Dome）
1. **科学语义定位**：表达非标准矩形孔板的圆形培养器皿（培养皿扇区、玻底皿、Transwell 上下双室、Matrigel Dome 液滴点位）。
2. **所属领域与绑定引擎**：D1 空间与容器 ｜ `ENG-01` Spatial Grid, `ENG-06` Geometry/LabSticker。
3. **AsterML / AsterViz 载体映射**：`plate@1` (`dish` / `transwell` / `dome`) + `canvas` → `vizui` (`dish`, `geometry_canvas.go`)。
4. **语义输入契约（LLM Intent Schema）**：`{vessel_type, diameter_mm, membrane_pore_um, upper_vol_ul, lower_vol_ul, sectors_or_domes[]}`。
5. **确定性引擎计算与输出**：计算有效生长表面积（$\text{cm}^2$）、上下室工作液总需求、Dome 数量与间距约束。
6. **物理/数学不变量与红线守卫**：气液界面（ALI）模式下上室体积必须为 `0`（仅测 TEER 瞬间除外）；液体体积超出器皿安全液面高度触发告警。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为器皿图标+数量徽章；`S` 为单器皿俯视/双室剖面缩略图；`M` 为带上下室参数或 Dome 分布的示意图；`L` 支持多皿并排与双室参数联动编辑。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 点击切换器皿规格与上下室参数；`Reading` 展示有效膜面积与体积配比；`Run` 打卡记录每皿/每小室状态（如漏液/污染/Dome 脱落标记）。
9. **上游/下游联动接口**：向下游 `SC-14` 输出有效生长面积（$\text{cm}^2$）；向 `SC-28` 输出小室 `Insert_ID` 索引（如 TEER 监测）。
10. **移动端（`<680dp`）降级策略**：多皿网格改为水平分页或紧凑双列卡片，双室剖面与参数上下堆叠。

#### `SC-04` 玻片与染色架布局
1. **科学语义定位**：管理免疫荧光（IF）、免疫组化（IHC/H&E）、组织芯片或连续切片在载玻片/染色架上的样本与抗体分配。
2. **所属领域与绑定引擎**：D1 空间与容器 ｜ `ENG-01` Spatial Grid, `ENG-02` Sample Mapping。
3. **AsterML / AsterViz 载体映射**：`plate@1` (`rack_1d` / `slide_box`) + `allocation_matrix` → `projection_allocation.go`。
4. **语义输入契约（LLM Intent Schema）**：`{slides[], sections_per_slide, stain_panels[], negative_control_slides[]}`。
5. **确定性引擎计算与输出**：生成线性染色架槽位清单、每张玻片所需封闭液/抗体滴加体积（如 $50\text{–}100\ \mu\text{L/section}$）及总抗体耗量。
6. **物理/数学不变量与红线守卫**：缺少二抗阴性对照（No-primary control）或同型对照时在 `Design` 触发黄色科学规范警告；同组不同抗体不得混入同一滴加区（除非明确多标共孵）。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示 `14 张玻片` 胶囊；`S` 为样本×指标摘要条；`M` 为独立分组的玻片矩阵（对照玻片单列底部虚线框，不与样本行重复混画）；`L` 支持单切片标签编辑与抗体工作液联动。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 拖拽或点选增删切片与抗体组合；`Reading` 清晰区分实验玻片与独立对照玻片；`Run` 记录实际脱片/边缘干涸异常及共聚焦拍摄关联文件。
9. **上游/下游联动接口**：订阅 `SC-09` 样本-检测映射；向下游 `SC-11`/`SC-12` 输出总滴加次数以计算抗体配液总体积。
10. **移动端（`<680dp`）降级策略**：切片矩阵折叠为按抗体 Panel 分组的手风琴列表，对照玻片固定置顶或置底。

#### `SC-05` 电泳凝胶泳道规划器（琼脂糖/SDS-PAGE）
1. **科学语义定位**：规划核酸琼脂糖凝胶或蛋白 SDS-PAGE 凝胶的上样泳道顺序、Marker 参照带、空白/阴性泳道及预期条带分子量/bp 位置。
2. **所属领域与绑定引擎**：D1 空间与容器 ｜ `ENG-01` Spatial Grid, `ENG-06` Geometry & Anchoring。
3. **AsterML / AsterViz 载体映射**：`plate@1` (`rack_1d`) + `ladder` + `canvas`（独立 `bp`/`kDa` Marker 非线性校准坐标，**不共用 `mm`/`µm` 物理长度标尺语义**）→ `vizui`。
4. **语义输入契约（LLM Intent Schema）**：`{gel_type, gel_percent, well_count, marker_id, lanes[{lane_no, sample_ref, load_ug_or_ng, expected_bands[]}]}`。
5. **确定性引擎计算与输出**：基于选定凝胶浓度与具体 Marker Ladder 的非线性迁移率曲线校准计算条带相对迁移位置（$R_f$）、每孔总蛋白/DNA 上样体积归一化校验（不超梳孔最大容积）。
6. **物理/数学不变量与红线守卫**：草案编辑期允许存在超载或待补参数；转入正式计算输出或 `Run` 计划时，单泳道上样总体积超过梳孔额定容量（如 $10$-well vs $15$-well）触发阻断；未分配 Marker 泳道触发设计警告。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示 `10 孔 · 12% SDS-PAGE`；`S` 为横向泳道编号条；`M` 为带 Marker 刻度与预期条带模拟位置的标准泳道图；`L` 支持拖拽交换泳道顺序、调整胶浓度实时重绘迁移位置。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 拖拽调整泳道、选定 Marker；`Reading` 对齐展示泳道编号、样本名与预期条带；`Run` 锁定泳道规划（严禁悄然改顺序），支持并排挂载实际曝光/UV 胶图做“规划 vs 实拍”对齐。
9. **上游/下游联动接口**：订阅 `SC-25`（BCA 蛋白定量结果）自动计算等质量上样体积；为 `SC-30`（WB 裁膜规划）提供泳道与蛋白分布输入。
10. **移动端（`<680dp`）降级策略**：泳道图转为垂直“泳道列表 + 紧凑条带指示条”，点击泳道查看上样体积与预期 kDa/bp。

#### `SC-06` 动物笼位与采样分配器
1. **科学语义定位**：管理体内实验动物个体（耳标/尾标）、饲养笼位（`Cage_ID`）、分组映射与多脏器/血样终点取材分配（`1 Mouse → N Tissues`）。
2. **所属领域与绑定引擎**：D1 空间与容器 ｜ `ENG-01` Spatial Grid, `ENG-02` Sample Mapping, `ENG-06` LabSticker (`20..27`)。
3. **AsterML / AsterViz 载体映射**：`plate@1` (`cohort`) + `labsticker` (`animals`) → `vizui`。
4. **语义输入契约（LLM Intent Schema）**：`{species, strain, cages[{cage_id, group_id, animal_ids[]}], harvest_tissues[]}`。
5. **确定性引擎计算与输出**：建立 `Mouse_ID ↔ Cage_ID ↔ Group_ID ↔ Tissue_Sample_ID` 全链路谱系，计算每笼动物密度与终点所需固定/冻存管总数。
6. **物理/数学不变量与红线守卫**：单只动物不得同时归属两个互斥处理组（阻断）；严禁为动物实验强塞空白 96 孔板占位；人道终点阈值（如瘤体积 $>2000\ \text{mm}^3$ 或体重下降 $>20\%$）在 `Run` 录入时触发强制高亮警报。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为动物剪影图标 + `4 组 · 24 只`；`S` 为按组汇总笼数与样本数；`M` 为笼位卡片网格（含动物矢量贴纸与耳标号）；`L` 展开逐只动物体重、给药体积与多组织取材分流表。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 设定分组、每笼只数与取材清单；`Reading` 展示笼位分配与独立 $n$ 统计；`Run` 记录逐只动物实际体重、剔除/死亡事件及组织管编码。
9. **上游/下游联动接口**：订阅 `SC-10` 随机分层分组结果；向 `SC-22` 输出周期给药/测瘤日历；向 `SC-02` 输出组织冻存管入盒清单。
10. **移动端（`<680dp`）降级策略**：按 `Cage_ID` 卡片垂直折叠展示，方便动物房现场单手点击录入单只体重与瘤径。

---

### D2 · 实验分组与样本关系（`SC-07..SC-10`）

#### `SC-07` 实验分组与对照设计器
1. **科学语义定位**：定义实验处理组、对照体系（Blank/Vehicle/Positive/Negative/Isotype/FMO）及统计学独立重复基准（`n_basis_id`），从源头防止伪重复。
2. **所属领域与绑定引擎**：D2 分组与关系 ｜ `ENG-02` Sample & Relation Mapping。
3. **AsterML / AsterViz 载体映射**：`group_table@1`, `group@2` → `vizui` (`group_strip`, `editorial_canvas.go`)。
4. **语义输入契约（LLM Intent Schema）**：`{groups[{id, label, role, treatment, bio_n, tech_replicates, n_basis_id}], sample_use_mode}`。
5. **确定性引擎计算与输出**：计算总样本单元数、总技术复孔数、对照完备性检查报告及伪重复风险评级。
6. **物理/数学不变量与红线守卫**：若 `tech_replicates` 被误填为 `bio_n`（或独立动物/供体数 $=1$ 却声明 $n=3$）触发高优先级科学警告；缺少对应模式必需对照（如无 Vehicle 或无 Blank）触发 `Design` 提醒（不阻断空白草案）。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示 `4 组 · n=6` 色点胶囊；`S` 为紧凑分组色带；`M` 为分组表（含颜色标记、对照角色、`bio_n × tech` 分离列）；`L` 解锁 `biological_source_id` / `allocation_unit_id` / `n_basis_id` 谱系审计。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 增删分组、切换对照角色与复孔数；`Reading` 只读色块与对照说明；`Run` 冻结分组数量，仅允许标记某组/某复孔“实际脱落/剔除”并保留原因。
9. **上游/下游联动接口**：作为全局核心 Hub，向下游 `SC-01`（孔板）、`SC-09`（映射）、`SC-12`（Master Mix）、`SC-27`（组间统计）广播分组定义。
10. **移动端（`<680dp`）降级策略**：分组表格转为横向可扫色块卡，突出分组名、对照标签与独立 $n$。

#### `SC-08` 多因素正交矩阵（Factorial Design）
1. **科学语义定位**：处理“处理因素 A × 处理因素 B × 时间点/浓度水平”的多因素交互实验（如基因型 WT/KO × 药物 ± × 时间点，或双药棋盘）。
2. **所属领域与绑定引擎**：D2 分组与关系 ｜ `ENG-02` Sample & Relation Mapping。
3. **AsterML / AsterViz 载体映射**：`group_table@1` (`factors[]`) + `allocation_matrix` → `vizui/projection_allocation.go`。
4. **语义输入契约（LLM Intent Schema）**：`{factors[{name, levels[]}], exclusions[], replicates_per_cell}`。
5. **确定性引擎计算与输出**：自动生成笛卡尔积处理组合表（剔除无效组合）、总细胞/孔数与交互效应检验提示。
6. **物理/数学不变量与红线守卫**：因素水平为空或重复名触发阻断；未声明 `replicates_per_cell` 时标为 `[待定]` 而非默认 `1`。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示 `2×3 因素 (6 组合)`；`S` 为二维紧凑交叉表；`M` 为带色彩编码的多因素矩阵；`L` 支持勾选剔除特定组合与调整各格子复孔数。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 增减因素/水平、点击格子启用/禁用组合；`Reading` 展示完整正交结构；`Run` 锁定组合结构并关联实际执行孔位/样本。
9. **上游/下游联动接口**：展开后直接生成 `SC-07` 扁平化分组或映射至 `SC-01` 孔板网格（含双因素行列交叉排布）。
10. **移动端（`<680dp`）降级策略**：超过 2 因素时使用顶部因素筛选器切换切片展示二维矩阵，避免多层嵌套挤压。

#### `SC-09` 样本-检测映射矩阵（Sample × Assay / 玻片 / 泳道）
1. **科学语义定位**：表达 1 份原始样本拆分至多个检测项目（`1→N`）或样本与多指标/玻片/基因引物的二维交叉分配关系。
2. **所属领域与绑定引擎**：D2 分组与关系 ｜ `ENG-02` Sample & Relation Mapping (`SciGraph`)。
3. **AsterML / AsterViz 载体映射**：`SciGraph` (`sample@2` × `assay@2`) → `vizui/projection_allocation.go` (`allocation_matrix`)。
4. **语义输入契约（LLM Intent Schema）**：`{samples[], assays[], shared_controls[], per_assay_replicates}`。
5. **确定性引擎计算与输出**：`ResolveAllocationProjection` 计算总检测单元数、独立共享对照数量及样本分装体积需求。
6. **物理/数学不变量与红线守卫**：明确隔离“每样本独立检测片”与“每指标独立对照”，禁止视觉上把全局对照重复画成每样本独立对照。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `6 样本 × 2 指标` 徽章；`S` 为分组摘要胶囊；`M` 为对齐矩阵（样本为行、指标为列、共享对照置底独立行）；`L` 支持单元格级勾选排除与实时分装体积汇总。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 鼠标勾选/取消样本×指标交叉点；`Reading` 高亮配对检测路径；`Run` 标记每个交叉点采样/上机完成状态。
9. **上游/下游联动接口**：订阅 `SC-07`；向下游 `SC-01`/`SC-04`/`SC-19` 输出具体槽位与分装需求。
10. **移动端（`<680dp`）降级策略**：列数 $>3$ 时支持横向冻结首列（Sample ID）滑动，或切换为按样本卡片视图。

#### `SC-10` 随机化与设盲分配器
1. **科学语义定位**：为临床前动物、样本或孔板位置生成可审计的随机分组（完全随机/分层区组随机）与盲码对照表，消除选择偏倚与操作批次偏倚。
2. **所属领域与绑定引擎**：D2 分组与关系 ｜ `ENG-02` Sample Mapping, `ENG-01` Spatial Grid。
3. **AsterML / AsterViz 载体映射**：`group_table@1` + `plate@1` + `SciGraph` → `vizui`（新增随机化与盲码视图）。
4. **语义输入契约（LLM Intent Schema）**：`{strategy, seed, strata_var, block_size, groups[], blind_prefix}`。
5. **确定性引擎计算与输出**：基于固定种子输出可复现的 `Sample_ID → Group_ID` 映射、基线变量（如初始瘤体积/体重）均衡性检查、打乱后板图坐标与加密/折叠盲码卡。
6. **物理/数学不变量与红线守卫**：`seed` 与分配表一旦在 `Run` 锁定不可重新摇号（阻断），防止“反复随机直到显著”；`Design` 可预览并重设种子。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示 `区组随机 · 已设盲` 状态灯；`S` 显示种子号与各组基线均值均衡度；`M` 为隐藏真实组名的盲码操作表（支持授权一键揭盲切换）；`L` 提供分层散点预览与板位防聚集热图。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 设置分层字段与区组大小并点击“生成随机方案”；`Reading` 默认遵循盲态保护显示盲码，授权后可对比揭盲结果；`Run` 全程仅展示盲码 `B01..B24`，直到终点分析阶段人工显式执行“揭盲”。
9. **上游/下游联动接口**：订阅 `SC-07` 分组目标与 `SC-06`/`SC-01` 物理槽位；揭盲后向 `SC-27` 提供真实分组标签。
10. **移动端（`<680dp`）降级策略**：`Run` 态仅显示大号盲码与对应操作指令，揭盲按钮需二次确认防误触。

---

### D3 · 科学计算与配制（`SC-11..SC-17`）

#### `SC-11` 单次稀释与比例配液（`ratio_bar` + $C_1V_1=C_2V_2$）
1. **科学语义定位**：处理抗体工作液（如 1:200）、单一母液稀释配制，将比例条、组分用量与定量关系融合为直观科学图。
2. **所属领域与绑定引擎**：D3 计算与配制 ｜ `ENG-03` SciMath & Formula。
3. **AsterML / AsterViz 载体映射**：`calculator@1` → `vizui/projection_ratio.go` (`ratio_bar`)。
4. **语义输入契约（LLM Intent Schema）**：`{stock_name, stock_conc_or_ratio, target_conc, target_vol, diluent_name}`；严禁 LLM 手算 `9.6 µL + 1910.4 µL`。
5. **确定性引擎计算与输出**：`DilutionC1V1` 精确计算 `V_stock`、`V_diluent`、占比百分比与最适单位自动缩放（`µL`/`mL`）。
6. **物理/数学不变量与红线守卫**：**仅在显式声明为“简单稀释模型（`simple_dilution`）”时**，若目标浓度 $>$ 母液浓度或算出 `V_stock > V_total`（即 `V_diluent < 0`）则**严禁截断为 `0`**，必须在草案上触发显眼错误诊断（允许保存草案，但阻断其进入正式配液清单与可执行 `Run` 计划）；浓缩、重悬或蒸干等操作模型不适用该单向约束；`V_stock < 0.5 µL` 时触发微量移液精度告警（建议二步稀释）。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `1:200 · 9.6 µL → 1.92 mL` 内联比例条；`S` 为紧凑比例条 + 两组分数值；`M` 为比例条 + 融合公式 $V_s = V_t/200$ 的手稿主图；`L` 开放目标体积/浓度滑块与输入框实时重算。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 直接修改目标体积、稀释比或母液浓度；`Reading` 只读展示比例关系与公式溯源；`Run` 锁定目标配方，支持录入实际配制体积与偏差备注。
9. **上游/下游联动接口**：订阅 `SC-01`/`SC-04` 孔数/片数自动放大目标总体积；向 `SC-17` 报告母液消耗量。
10. **移动端（`<680dp`）降级策略**：保持数学式阅读完整性，大号数字采用 `组分A + 组分B ↓ 目标总量` 纵向结构，禁止把等号拆散跨行。

#### `SC-12` 多组分工作液 / Master Mix 配制
1. **科学语义定位**：处理多试剂混合体系（PCR Master Mix、封闭液、缓冲液配制），支持按单份配方 × 反应数 × 损耗余量（如 `+10%`）自动缩放。
2. **所属领域与绑定引擎**：D3 计算与配制 ｜ `ENG-03` SciMath & Formula, `ENG-02` Sample Mapping。
3. **AsterML / AsterViz 载体映射**：`calculator@1` (`group_mastermix`) → `vizui/projection_multicomp.go` (`multi_component`)。
4. **语义输入契约（LLM Intent Schema）**：`{mix_name, components[{name, stock_conc, final_conc_or_frac, per_rxn_vol}], rxn_count_ref, overage_pct}`。
5. **确定性引擎计算与输出**：逐组分输出单份用量、总配制体积、补水/溶剂差额及质量/体积守恒校验（$\sum f_i = 1$）。
6. **物理/数学不变量与红线守卫**：各组分体积之和超过总目标体积（或分数之和 $>1$）触发确定性阻断，拒绝静默截断；缺失组分比例保持 `[待填]`。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示组分数量与总配制体积；`S` 为多色分段比例条；`M` 为分段比例条 + 可配置加样顺序组列表（由用户/Protocol 指定并按试剂化学性质排序，如酸入水、酶最后加、避光成分说明，**禁止引擎写死“永远大体积到小体积”**）；`L` 支持动态增删组分、调整加样顺序与余量%、切换目标范围绑定。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 编辑单份配比、损耗%及加样顺序；`Reading` 展示完整配方与总消耗；`Run` 转为逐试剂勾选项（加完一种勾选一种，防漏加酶或引物）。
9. **上游/下游联动接口**：动态订阅 `SC-01`/`SC-07`/`SC-09` 的有效反应数 `rxn_count`；向 `SC-17` 汇总总试剂用量。
10. **移动端（`<680dp`）降级策略**：每个组分占独立紧凑行，右侧大号显示本次实加体积并支持单手点击打勾。

#### `SC-13` 连续梯度稀释阶梯（倍比/十倍/对数）
1. **科学语义定位**：规划标准曲线（BCA/ELISA）、药物 IC50/MIC 梯度或 CFU 菌液十倍稀释的逐级移液方案与死体积倒推。
2. **所属领域与绑定引擎**：D3 计算与配制 ｜ `ENG-03` SciMath & Formula, `ENG-01` Spatial Grid。
3. **AsterML / AsterViz 载体映射**：`calculator@1` (`serial_dilution`) → `vizui/projection_ladder.go` (`ladder`)。
4. **语义输入契约（LLM Intent Schema）**：`{top_conc, dilution_factor, step_count, vol_per_well, replicates, dead_vol_pct, include_zero_ctrl}`。
5. **确定性引擎计算与输出**：从末孔反向精确算出每一步“转移体积 + 稀释液体积 + 剩余可用体积 + 最高浓度管初始配制总体积”。
6. **物理/数学不变量与红线守卫**：转移体积小于移液器最小可靠量程（如 $<0.5\ \mu\text{L}$）或末步余量不足铺板需求时触发阻断/强告警；浓度序列不可出现非单调跳变。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示 `1:2 · 8 梯度` 阶梯图标；`S` 为起止浓度与步数摘要；`M` 为横向阶梯柱图+转移箭头标注；`L` 支持调节稀释倍数、倒推余量与一键映射至 `SC-01` 孔板行列。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 修改最高浓度、倍数、点数与余量；`Reading` 展示逐级浓度与移液量；`Run` 按梯度步骤逐级高亮当前操作管，支持记录实际配制异常。
9. **上游/下游联动接口**：向 `SC-01` 注入梯度浓度标签；向 `SC-25`/`SC-26` 提供标准品/药物真实浓度轴 $X$。
10. **移动端（`<680dp`）降级策略**：横向阶梯自动转为垂直级联卡片流，每级卡片清晰标出“从上一管吸取 $X\ \mu\text{L}$ + 稀释液 $Y\ \mu\text{L}$”。

#### `SC-14` 细胞计数与接种密度计算器
1. **科学语义定位**：打通血球计数板/细胞计数仪原始读数（含台盼蓝稀释与活率）到目标孔板/培养皿接种稀释混匀体积的完整计算链。
2. **所属领域与绑定引擎**：D3 计算与配制 ｜ `ENG-03` SciMath & Formula, `ENG-01` Spatial Grid。
3. **AsterML / AsterViz 载体映射**：`calculator@1` (`cell_seeding`) + `param_table@1` → `vizui`（需在 `scimath` 补全公式与投影）。
4. **语义输入契约（LLM Intent Schema）**：`{target_density_per_well_or_cm2, seeding_vol_ul, vessel_ref, dilution_factor, viability_threshold_pct}`。
5. **确定性引擎计算与输出**：计算活细胞密度（$\text{cells/mL}$）、死细胞比例与活率（%）、目标总细胞数（含余量）、所需原细胞悬液体积与补充培养基体积。
6. **物理/数学不变量与红线守卫**：若所需原细胞悬液体积 $>$ 总接种混合液体积（即当前细胞浓度过稀，需离心浓缩重悬）触发确定性提示；`Run` 态实测活率 $<90\%$（或低于阈值）触发黄色生物质控告警。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示 `1×10⁴/孔 · 活率 96%`；`S` 显示密度与最终配液体积；`M` 分上下区展示“计数→活率”与“取悬液+培养基→铺板”；`L` 支持多格计数录入（4/8 格自动求均值）与孔板总数自动绑定。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 设定目标接种密度与余量；`Reading` 展示标准接种方案；`Run` 开放四象限活/死细胞计数、传代代次（Passage）录入并实时算出台面配液动作。
9. **上游/下游联动接口**：订阅 `SC-01`/`SC-03` 孔数/面积；将 `Run` 实测细胞密度、活率与代次沉淀至文档 `Run` 元数据。
10. **移动端（`<680dp`）降级策略**：计数录入区采用大号数字键盘与 `+1/-1` 快速计数微调，下方直接置顶显示“吸取 $X$ mL 细胞 + $Y$ mL 培养基”。

#### `SC-15` 离心换算器（RPM ↔ RCF + 转子半径）
1. **科学语义定位**：消除不同离心机转子半径差异导致的复现失败，实现 RPM 与相对离心力（RCF/$g$）的精确双向换算与转子档案绑定。
2. **所属领域与绑定引擎**：D3 计算与配制 ｜ `ENG-03` SciMath & Formula。
3. **AsterML / AsterViz 载体映射**：`calculator@1` (`centrifuge`) + `instrument_profile@2` → `vizui`。
4. **语义输入契约（LLM Intent Schema）**：`{target_rcf_g, duration_min, temp_c, rotor_id_or_radius_cm}`。
5. **确定性引擎计算与输出**：基于标准公式 $\text{RCF} = 1.118 \times 10^{-5} \times r_{\text{cm}} \times \text{RPM}^2$ 自动互算，并校验是否超出选定转子最大耐受转速。
6. **物理/数学不变量与红线守卫**：协议推荐以 RCF（$\times g$）为权威基准；未知转子半径时不猜填固定值，标为 `[需选转子]`；超转子额定上限阻断。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `300×g · 5 min · 4°C`；`S` 为 RCF/RPM 对照胶囊；`M` 展示转子型号、半径与换算结果；`L` 提供转子库选择与升降速档位（Acc/Dec）设置。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 锁定科学 RCF；`Reading` 显示 RCF 与参考转速；`Run` 选定本台实际使用离心机转子并记录实际 RPM/温度。
9. **上游/下游联动接口**：嵌入步骤参数或由 `SC-18` 步骤节点关联；时间自动计入 `SC-21` 总时长。
10. **移动端（`<680dp`）降级策略**：单行大号显示目标 `RPM` 与 `×g`，点击快速切换常用转子。

#### `SC-16` 摩尔与质量体积配液计算器
1. **科学语义定位**：根据化合物分子量（MW）、目标摩尔浓度（M/mM/µM）、体积或质量百分比（% w/v, v/v）精确计算称量质量与定容体积。
2. **所属领域与绑定引擎**：D3 计算与配制 ｜ `ENG-03` SciMath & Formula (`scimath/units.go`)。
3. **AsterML / AsterViz 载体映射**：`calculator@1` (`molar_mass`) + `material@2` → `vizui`（淘汰 `right_drawer.go` 本地重复逻辑）。
4. **语义输入契约（LLM Intent Schema）**：`{solute_name, mw_g_mol, target_conc_with_unit, target_vol_with_unit, purity_pct}`。
5. **确定性引擎计算与输出**：`ConvertConcWithMW` 统一 UCUM 量纲换算，输出理论称量质量（`g/mg/µg`）及按纯度校正后的实际称量值。
6. **物理/数学不变量与红线守卫**：草案阶段缺失 MW 允许标为 `[待定]` 并保存；进入正式摩尔↔质量计算或转 `Run` 时未提供有效 MW 则阻断产出正式结果；称量值低于万分之一天平最小可靠称量（如 `<1 mg`）时提示先配高倍母液。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `10 mM · 25.4 mg / 10 mL`；`S` 为紧凑公式摘要；`M` 为带单位换算推导与纯度校正卡片；`L` 联动化合物库查 MW 与快捷调配母液。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 修改目标浓度/体积；`Reading` 只读展示 MW 与理论质量；`Run` 录入天平实测称量值（如 `25.6 mg`），引擎自动反算实际终浓度或建议调整定容体积。
9. **上游/下游联动接口**：为 `SC-11`/`SC-12`/`SC-13` 提供母液配置依据，联动 `SC-17` 消耗扣减。
10. **移动端（`<680dp`）降级策略**：天平旁操作时支持超大字体显示“目标称量区间”与实测称量反算定容体积输入框。

#### `SC-17` 试剂与耗材预算校验器（关联 `pantry://`）
1. **科学语义定位**：在实验设计及启动 Run 前，自动汇总全流程所有配液与耗材消耗，对比 `pantry://` 现有库存并发出短缺/过期/批号预警。
2. **所属领域与绑定引擎**：D3 计算与配制 ｜ `ENG-03` SciMath, `ENG-01` Spatial Grid (`pantry_store.go`)。
3. **AsterML / AsterViz 载体映射**：`material@2` + `calculator@1` + `pantryStore` → `vizui`（新增库存校验面板）。
4. **语义输入契约（LLM Intent Schema）**：`{scope_experiment_ref, reagent_mappings[], batch_lock_policy}`。
5. **确定性引擎计算与输出**：汇总全实验各试剂需求总量（含余量）、匹配 `pantry://` 现存余量与效期、计算缺口与建议申购量。
6. **物理/数学不变量与红线守卫**：库存余量不足或试剂已过期在启动 `Run` 时触发明确警示/确认门禁；未绑定库存项标为 `[未关联库存]`，绝不假定“无限充足”。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为库存状态灯（`试剂齐备` / `2 项不足`）；`S` 为缺口试剂紧凑清单；`M` 为需求量 vs 库存量双栏进度条对比表；`L` 支持一键更换库存批号（Lot）与触发“确认出库预扣”。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 查看需求预测与缺口；`Reading` 展示审计批号与效期；`Run` 执行一步到位扣减库存并绑定真实 `Lot_ID` 至实验记录。
9. **上游/下游联动接口**：全量订阅 `SC-01..SC-06`（耗材件数）与 `SC-11..SC-16`（试剂用量）。
10. **移动端（`<680dp`）降级策略**：转为高对比度采购/领料清单，支持滑动确认已领用试剂并记录批号。


---

### D4 · 实验操作与流程（`SC-18..SC-20`）

#### `SC-18` 顺序与并行分支流程图（Sequence/Parallel/Join）
1. **科学语义定位**：编排实验步骤间的串行先后、并行分支（`Parallel`，如生物膜同一组同时走 CLSM 与 CV 两条检测支路）与汇合点（Join），替代线性纯文本流水账。
2. **所属领域与绑定引擎**：D4 操作与流程 ｜ `ENG-04` Time & Schedule, `ENG-06` Geometry & Anchoring。
3. **AsterML / AsterViz 载体映射**：Canonical Markdown `#@` / `##@` 步骤头（旧 `subflow@1`/`step@1` 仅作历史回放兼容）→ `vizui/component_tree.go` (`sequence`, `parallel`, `series`)。
4. **语义输入契约（LLM Intent Schema）**：`{nodes[{id, title, kind, step_ref}], edges[{from, to, relation_type}]}`。
5. **确定性引擎计算与输出**：自动拓扑排序、识别关键路径（Critical Path）总耗时、检测并行分支间共享样本是否已由 `SC-19` 明确分装比例。
6. **物理/数学不变量与红线守卫**：存在循环有向边（Cycle）时触发确定性阻断；分支未说明分装去向时在 `Design` 提醒。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示 `6 步 · 2 条并行支路`；`S` 为紧凑横向徽章链；`M` 为带真实连接线与关键耗时标记的分支编排图；`L` 支持拖拽节点排序、拆分并行分支与折叠/展开子流程。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 添加串行/并行节点；`Reading` 高亮当前选中步骤关联容器与时间；`Run` 逐节点点亮完成态（允许两条并行分支由不同操作者独立推进）。
9. **上游/下游联动接口**：向 `SC-21` 提供顺序与并行时间跨度布局；与 `SC-19` 联合展示样本分流与操作分支的对齐关系。
10. **移动端（`<680dp`）降级策略**：`Parallel` 并排分支在窄屏自动纵向叠放，左侧保留彩色竖向分支导轨以维持并行语义不丢失。

#### `SC-19` 液体转移与分装关系图（Transfer / Aliquot / 1→N）
1. **科学语义定位**：清晰表达样本的 1→N 分装/拆分（如 `Input / IP / IgG`、细胞上清转双板 LDH、肿瘤一分为二冻存+固定）与 N→1 合并谱系。
2. **所属领域与绑定引擎**：D4 操作与流程 ｜ `ENG-02` Sample Mapping (`SciGraph`), `ENG-06` LabSticker (`vessel`, `pipette`)。
3. **AsterML / AsterViz 载体映射**：`SciGraph` (`EdgeSampleLineage`) + `labsticker` (`DrawDynamicVessel`) → `vizui`（新增转移拓扑投影）。
4. **语义输入契约（LLM Intent Schema）**：`{source_vessel, targets[{vessel_id, volume_or_frac, role, storage_or_assay}]}`。
5. **确定性引擎计算与输出**：校核源管总量守恒（$\sum V_{\text{out}} + V_{\text{dead}} \le V_{\text{source}}$）、自动生成衍生子样本 ID（如 `M01_Tumor_FFPE`）并绘制带动态液面的来源→去向矢量连线。
6. **物理/数学不变量与红线守卫**：分装出库总体积超出源管可用总体积触发阻断；未说明是否保留死体积/余量时提示补充。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `1→3 分装 · 共 450 µL`；`S` 为紧凑树形标签；`M` 为带动态液面高度与移液箭头的 1→N 分装图；`L` 支持逐目标调节分装体积与实时液面预览。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 增删目标分装管与指定体积；`Reading` 展示血缘继承关系与样本编码；`Run` 录入实际分装体积与弃用异常（如某一分管损毁）。
9. **上游/下游联动接口**：向 `SC-02`（冻存盒）、`SC-09`（检测矩阵）输出衍生子样本 ID；订阅 `ENG-03` 计算体积。
10. **移动端（`<680dp`）降级策略**：横向 `源→目标` 树转为自上而下的树形缩进清单，保留每个目标管液面条与体积。

#### `SC-20` 条件排障分支卡（Troubleshooting If/Else）
1. **科学语义定位**：解决湿实验中机器脚本无法表达的人类中间判定点（如“消化脱离 >90% 再中和”“超声条带 200–500 bp 达标后再 IP”“GEM 乳浊液无分层则通过”）。
2. **所属领域与绑定引擎**：D4 操作与流程 ｜ `ENG-04` Time & Schedule, `ENG-07` Editorial & Manuscript。
3. **AsterML / AsterViz 载体映射**：`param_table@1` + `checklist@1` → `vizui` (`aside` / 判定卡投影)。
4. **语义输入契约（LLM Intent Schema）**：`{checkpoint_name, observable_criterion, pass_action, fail_branches[{condition, remediation, abort_flag}]}`。
5. **确定性引擎计算与输出**：结构化记录判定准则、合格率阈值与异常挽救路径，并在 `Run` 态将分支选择写入不可篡改审计轨迹。
6. **物理/数学不变量与红线守卫**：触发 `abort_flag: true` 分支（如细胞活率严重不合格或微流控 Wetting Failure）在 `Run` 态强制标注本次实验“中止/标注异常”状态，禁止继续伪装正常完结。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示 `QC 门控 · 未判定/通过/触发挽救`；`S` 为单行阈值提示；`M` 为“判断条件 + 通过/失败双分支操作”结构化旁注卡；`L` 展示完整故障排除表与历史同类异常参考。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 编辑观察指标与挽救预案；`Reading` 作为高对比警示条或旁注嵌入步骤旁；`Run` 必须由执行者显式点选“通过”或对应失败分支才能继续标记下游重点 QC 步骤。
9. **上游/下游联动接口**：挂载于任意 `SC-18` 步骤节点旁；异常选择同步记录至 `Run` 偏差日志，供 `SC-28`/`SC-27` 剔除异常样本。
10. **移动端（`<680dp`）降级策略**：以单按钮快速判定卡呈现（`达标继续` / `异常：查看挽救方案`），适合戴手套或台面单手点击。

---

### D5 · 时间与实验规划（`SC-21..SC-23`）

#### `SC-21` 比例区间时间线（Timeline Strip）
1. **科学语义定位**：用按真实耗时成比例的连续区间条（而非等距点状连线）直观呈现步骤耗时（如 `1 h 裂解 + 12 h 过夜孵育 + 1.5 h 显色 = 14.5 h`）与多步骤并行重叠。
2. **所属领域与绑定引擎**：D5 时间与规划 ｜ `ENG-04` Time & Schedule。
3. **AsterML / AsterViz 载体映射**：`timer@1` (`window`) / `timeline` → `vizui/projection_timeline.go`（待从后端投影补齐独立视觉渲染文件）。
4. **语义输入契约（LLM Intent Schema）**：`{anchors[{step_id, label, offset_min, duration_min, window_min_max, lane, locked}]}`。
5. **确定性引擎计算与输出**：`ProjectSchedule` 计算总耗时、关键等待窗口（如显色 5–15 min 硬时间锁）及各泳道区间比例坐标。
6. **物理/数学不变量与红线守卫**：步骤结束早于开始或存在无法满足的硬依赖冲突时触发确定性错误；含 `window_min_max` 的关键时间锁不可被忽略，在 `Run` 启用倒计时闹钟。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 显示 `总耗时 14.5 h · 1 过夜`；`S` 为单行彩色比例分段条；`M` 为带关键时刻刻度轴（`0 h / 1 h / 13 h / 14.5 h`）与底部图例的标准区间条；`L` 支持多泳道并行区间展开与单步倒计时控制。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 调整步骤偏移/时长或拖动切换并行泳道；`Reading` 只读展示比例时间占用；`Run` 实时追踪当前正在进行步骤的倒计时进度与计划 vs 实际偏差（如计划 12 h vs 实际 13.5 h）。
9. **上游/下游联动接口**：自动汇总当前文档步骤与 `SC-15`/`SC-23` 耗时；向 `SC-22` 跨天日历投影每日占时块。
10. **移动端（`<680dp`）降级策略**：极短步骤（如 5 min）保留最小可点击视觉宽度并在下方刻度列表展开可读标注，不因比例过窄而文字重叠。

#### `SC-22` 跨天/周期排程日历（换液/给药/采样）
1. **科学语义定位**：解决跨多天、跨周实验（干细胞分化 28 天、小鼠双周测瘤与给药、类器官换液、ALI 气液界面）在真实日历上的投影、并发冲突预警与动态顺延。
2. **所属领域与绑定引擎**：D5 时间与规划 ｜ `ENG-04` Time & Schedule (`ScheduleProjection`, `calendar.go`)。
3. **AsterML / AsterViz 载体映射**：`ScheduleProjection` + `calendar.go` → `vizui` / Shell Calendar。
4. **语义输入契约（LLM Intent Schema）**：`{start_date, milestones[], recurrences[{label, interval_days, duration_days, window_hint}]}`。
5. **确定性引擎计算与输出**：`PreviewReschedule` 生成跨天真实日期事件流、标记跨实验时间冲突（如两项实验同一天需占用 3 h 操作）、支持基于某一关键节点（如“细胞长满提前 1 天”）整体平移下游计划。
6. **物理/数学不变量与红线守卫**：关键采样时间点不允许静默漏排；若平移导致节假日/超时冲突则触发标红预警（不阻止修改，但要求确认）。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `D0–D28 · 下次换液：明天`；`S` 为未来 7 天紧凑事件点阵；`M` 为实验专属周/月排程条（标记已执行/今日/待办）；`L` 全屏聚合多实验跨文档日历与拖拽顺延面板。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 配置周期规则（如 Q2D 给药 / 每 3 天换液）与相对基准 `D0`；`Reading` 展示完整研究周期里程碑；`Run` 实时反映已打卡日期、支持“今天提前/延后执行”并一键触发下游关联日期顺延。
9. **上游/下游联动接口**：订阅 `SC-06`（小鼠采血采样）、`SC-03`（ALI 换液/TEER）与 `SC-21` 单步耗时；向全局 Today Workbench 推送当日待办。
10. **移动端（`<680dp`）降级策略**：切换为垂直“按日时间轴日程流（Agenda Stream）”，置顶今日任务与超时警示。

#### `SC-23` 温控与热循环程序编辑器
1. **科学语义定位**：可视化编程并校核 PCR、RT-qPCR（含熔解曲线）、梯度退火或细菌热激/水浴温控的多阶段阶梯温度曲线与循环嵌套。
2. **所属领域与绑定引擎**：D5 时间与规划 ｜ `ENG-04` Time & Schedule, `ENG-05` Analysis & Curve（阶梯折线）。
3. **AsterML / AsterViz 载体映射**：`timer@1` (`thermal_program`) / `repeat` + `chart` → `vizui`（新增热循环交互编辑器）。
4. **语义输入契约（LLM Intent Schema）**：`{lid_temp_c, stages[{name, repeat_count, steps[{temp_c, duration_sec, ramp_rate, plate_read_flag}]}]}`。
5. **确定性引擎计算与输出**：计算程序总运行时间（含升降温斜率估算）、校准循环次数与荧光信号采集触发点、校验热盖温度常规范围（如 $105^\circ\text{C}$）。
6. **物理/数学不变量与红线守卫**：延伸温度超出常规耐热酶活性范围（如 $>75^\circ\text{C}$）或 qPCR 程序遗漏 `plate_read_flag` 时触发设计告警；循环数 $\le 0$ 或温度超物理阈值（如 $<-80^\circ\text{C}$ / $>120^\circ\text{C}$）阻断。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `95°C/60°C ×40 · 58 min`；`S` 为紧凑阶梯迷你折线；`M` 为标准热循环折线图（`[×40]` 循环括号 + 相机采光图标）；`L` 支持直接点击节点修改温度/秒数、插入梯度退火或熔解曲线阶段。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 增删阶段与嵌套循环、编辑温度时长；`Reading` 只读展示专业热程序图供复现核对；`Run` 记录实际使用仪器 ID、程序文件名及实际循环数偏差。
9. **上游/下游联动接口**：总时长自动并入 `SC-21` 时间线；与 `SC-12`（PCR Master Mix）及 `SC-27`（qPCR Ct 导入）共处同一步骤上下游。
10. **移动端（`<680dp`）降级策略**：保留顶部横向可缩放阶梯概览图，下方转为清晰的“阶段 1 / 循环 ×40 / 熔解曲线”数字卡片编辑列表。

---

### D6 · 实验读数与分析（`SC-24..SC-28`）

#### `SC-24` 孔板原始读数与热图（OD/荧光/发光）
1. **科学语义定位**：承载 6–384 孔板酶标仪/荧光计导入或手工录入的原始矩阵读数（`OD450`/`OD562`/`OD590`/RLU），实现板图映射着色、四态过滤与空间质量异常诊断（如边缘挥发条带）。
2. **所属领域与绑定引擎**：D6 读数与分析 ｜ `ENG-05` Analysis & Curve, `ENG-01` Spatial Grid。
3. **AsterML / AsterViz 载体映射**：`data_table@1` (`matrix`) + `readout@2` / `plate` → `vizui/projection_plate.go`（增加四态热图图层）。
4. **语义输入契约（LLM Intent Schema）**：`{plate_ref, wavelength_or_channel, unit, blank_subtraction_mode, matrix_values[][]}`。
5. **确定性引擎计算与输出**：自动按 `SC-01` 孔位拓扑对齐读数矩阵、计算同板 Blank 均值与扣除后净值、生成连续热图色阶与异常离群孔标记。
6. **物理/数学不变量与红线守卫**：严格执行四态枚举（`Raw/Missing/Invalid/Undetected`），**严禁将空白未测孔或剔除气泡孔当 `0` 纳入分组均值**；行列维度与绑定 `SC-01` 不一致时拒绝错误对齐。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `OD450 · 96W 已读入`；`S` 为缩略矩阵热图；`M` 为带色标刻度、空白孔均值与分组均值的标准热图；`L` 支持导入 CSV/Excel 原始矩阵、逐孔右键标记 `Invalid`（气泡/污染）并查看剔除前后差异。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 预设拟采集波长与 Blank 扣除规则；`Reading` 高亮读数热点并对照 `SC-01` 分组标签；`Run` 粘贴/导入仪器导出矩阵、人工标记坏孔 `Invalid`。
9. **上游/下游联动接口**：订阅 `SC-01` 孔位分组映射；清洗后的有效孔均值即时流向 `SC-25`（标曲）、`SC-26`（IC50）与 `SC-27`（组间对比）。
10. **移动端（`<680dp`）降级策略**：展示按分组汇总统计结果与热图缩略图，点选“核对异常孔”打开可缩放板矩阵抽屉。

#### `SC-25` 标准曲线与未知样反算（OLS / 加权 / 4PL）
1. **科学语义定位**：利用已知梯度标准品读数，依据具体检测方法（Assay）与数据分布选择合适的回归模型（线性 OLS、加权回归、对数线性或 4PL/5PL）拟合标准曲线，反算未知样本及原液浓度并标定有效定量范围。
2. **所属领域与绑定引擎**：D6 读数与分析 ｜ `ENG-05` Analysis & Curve, `ENG-03` SciMath。
3. **AsterML / AsterViz 载体映射**：`readout@2` → `vizui/projection_curve.go` (`standard_curve`)。
4. **语义输入契约（LLM Intent Schema）**：`{fit_model, weighting_mode, x_unit, y_signal_label, standards_ref, unknowns_ref, dilution_factors_ref}`。
5. **确定性引擎计算与输出**：基于 `DataRef` 真实实验点计算拟合参数、收敛状态（Converged / Failed）、$R^2$、加权残差、经过验证的有效定量范围（`LLOQ–ULOQ`）、未知样插值浓度（`conc_diluted`）与回推原液浓度（`conc_original`）。
6. **物理/数学不变量与红线守卫**：**彻底禁止在低于截距或超上限时静默截断为 `0` 充当正常浓度**——拟合模型的选用必须结合检测方法（如 BCA 常规线性 vs ELISA 典型 4PL）并显式呈现收敛状态与残差诊断；低于/高于验证定量限的样本须标为 `<LLOQ` / `<LOD` 或 `>ULOQ (Extrapolated)`；拟合算法不收敛或点数不足自由度时阻止产出正式反算浓度（允许保留草案数据）；严禁任何测试 Fixture 硬编码点。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `BCA OLS · R²=0.996`；`S` 为迷你回归线+外推警告数；`M` 为带标准点散点、95% 置信区间带、量化下/上限虚线框与未知样投影点的完整标曲；`L` 支持切换 OLS vs 4PL 模型、剔除个别偏离标准点并查看完整未知样反算表。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 选择拟合模型（OLS/4PL）并绑定 `SC-13` 标准品梯度；`Reading` 展示方程、$R^2$ 与超量程警示计数；`Run` 自动消费 `SC-24` 读数实时反算并向蛋白上样表/分析表写回结果。
9. **上游/下游联动接口**：订阅 `SC-13`（标准品浓度）与 `SC-24`（OD 信号）；向 `SC-05`（WB 等量上样体积）或 `SC-27` 输出样本真实浓度。
10. **移动端（`<680dp`）降级策略**：标曲图占全宽（`16:10`），未知样反算表与超量程预警折叠于图表下方卡片列表。

#### `SC-26` 剂量响应与生长/动力学曲线（IC50 / 生长 / 缓释）
1. **科学语义定位**：处理带有连续自变量（浓度对数轴、分化/给药天数、释放小时数）的多组曲线拟合与参数提取（IC50/EC50、倍增时间、Korsmeyer-Peppas 释放模型、瘤生长、TEER 动力学）。
2. **所属领域与绑定引擎**：D6 读数与分析 ｜ `ENG-05` Analysis & Curve。
3. **AsterML / AsterViz 载体映射**：`analysis.AnalyzeCCK8` + `readout@2` → `vizui/projection_curve.go` (`chart`)。
4. **语义输入契约（LLM Intent Schema）**：`{curve_kind, x_axis_spec, y_metric, fit_model, group_series_refs[], annotation_lines[]}`。
5. **确定性引擎计算与输出**：输出每组 Mean $\pm$ SD/SEM 误差棒坐标、4PL 非线性拟合 $\text{IC}_{50}$（及 Hill 斜率/95% CI）、曲线下面积（AUC）或时间轴加药垂直标记线。
6. **物理/数学不变量与红线守卫**：剂量响应缺失高/低平台导致 $\text{IC}_{50}$ 不可收敛时明确提示 `IC50 未收敛 / 超出测试浓度上限`（如 `>100 µM`），绝不强行编造数值；缺失时间点断线而非误连为零。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `IC50 = 4.82 µM · 4 组`；`S` 为多色曲线 Sparkline；`M` 为带均值±误差棒、关键标注线（IC50 虚线/Port 加药时间线）的标准科学图表；`L` 支持切换对数/线性坐标、SD/SEM 误差棒、单复孔散点叠加与关键参数表。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 设定横轴类型（浓度对数 vs 时间）与预期指标模型；`Reading` 交互悬停查看各组各点均值±误差及 $\text{IC}_{50}$ 置信区间；`Run` 随时间点或终点读数录入动态长出曲线。
9. **上游/下游联动接口**：订阅 `SC-13`（浓度轴）+ `SC-24`（板读数）或 `SC-28`（纵向测瘤/TEER/缓释表）。
10. **移动端（`<680dp`）降级策略**：支持水平单指触摸十字准线读数；参数摘要表格放在图表下方横滑芯片列中。

#### `SC-27` 相对定量与组间对比图（$\Delta\Delta C_t$ / 柱状 / 箱线 / 散点）
1. **科学语义定位**：呈现在不同处理组/对照之间基于独立生物重复（$n$）的终末统计比较与组间显著性检验（含 qPCR $2^{-\Delta\Delta C_t}$、LDH/划痕/流式比例/瘤重/CFU 统计图）。
2. **所属领域与绑定引擎**：D6 读数与分析 ｜ `ENG-05` Analysis & Curve, `ENG-02` Sample Mapping。
3. **AsterML / AsterViz 载体映射**：`analysis.AnalyzeQPCR` + `chart` → `vizui`（新增组间统计检验引擎与柱状/散点+误差棒看板）。
4. **语义输入契约（LLM Intent Schema）**：`{metric_name, chart_style, group_order[], reference_group_id, stat_test_method, error_bar_type}`。
5. **确定性引擎计算与输出**：依据 `SC-07` 的 `n_basis_id` 严格按独立生物重复汇总均值、SD/SEM/中位数四分位，执行 t 检验 / 单·双因素 ANOVA / 非参数检验并输出精确 $p$ 值与 `* / ** / *** / ns` 标注桥线。
6. **物理/数学不变量与红线守卫**：**执行基于具体统计检验方法、独立实验单位（`n_basis_id`）及模型前提的方法学诊断，不作一刀切的盲目硬封锁**——明确核查技术复孔是否被误作生物独立重复（伪重复强告警），针对样本量与配对/正态前提不足以支撑所选参数检验的情况输出具体诊断提示与备选非参数/描述性展示建议（而非统一对“$n<3$”粗暴禁用统计接口）。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `4 组对比 · p=0.003**`；`S` 为紧凑组间水平条形对比；`M` 为散点叠加柱状/箱线图 + 误差棒 + 显著性括号；`L` 解锁切换检验方法（Parametric vs Non-parametric）、多重比较校正与 $p$ 值全矩阵。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 指定基准对照组与统计方法假设；`Reading` 展示统计结果与独立 $n$ 标注；`Run` 随真实数据录入或揭盲实时更新统计图表。
9. **上游/下游联动接口**：消费 `SC-07` 分组（严格受 `SC-10` 盲态约束，未揭盲前展示盲码）、`SC-25`/`SC-28` 实测值。
10. **移动端（`<680dp`）降级策略**：多组长标签自动切换为横向柱状+散点图，保证组名不倾斜遮挡、显著性数字清晰。

#### `SC-28` 通用结构化实验数据记录表（`data_table`）
1. **科学语义定位**：承载一切无法单纯归入二维孔板的实验数据台账（血球计数、小鼠体重与瘤径纵向表、ChIP Ct 表、TEER 时序、缓释称重、Pooling QC 表等），支持四态标记与确定性公式列。
2. **所属领域与绑定引擎**：D6 读数与分析 ｜ `ENG-05` Analysis & Curve, `ENG-07` Editorial & Manuscript。
3. **AsterML / AsterViz 载体映射**：`data_table@1` + `readout@2` → `vizui` / `AsterCore`。
4. **语义输入契约（LLM Intent Schema）**：`{table_title, row_entity_type, columns[{key, label, unit, kind, formula_expr, validation_rule}]}`。
5. **确定性引擎计算与输出**：基于 `ENG-03` 实时计算衍生公式列（如瘤体积 $LW^2/2$、$\text{TEER}$、$\text{SFU}/10^6$、累积药物释放量）、汇总行均值/SD 并触发逐行阈限校验。
6. **物理/数学不变量与红线守卫**：数据单元格共享顶级状态簇（`Raw / Missing / Invalid / Undetected`），其中 **`Undetected` 必须强制保留检测方法、具体阈值（如 LOD 浓度或 qPCR Ct cutoff）与细分未检出原因**（如 `below_lod` vs `no_amplification` vs `tntc`/`tftc`），禁止把低于检出限与无扩增混为一谈；缺失空单元格**绝不隐式当 `0` 参加衍生公式**；允许保存未填完或标红异常的草案，但存在错误单元格时阻止导出正式汇总结论；触及预设安全/伦理红线（如瘤体积 $>2000\ \text{mm}^3$）该行立刻高亮警示。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `数据表 · 24/24 已录 (2 异常)`；`S` 为表头 + 汇总行摘要；`M` 为带单位标签、计算列区分色与异常高亮的标准科学表格；`L` 支持批量粘贴 CSV/Excel、筛选行状态、公式编辑与导出。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 设计列名、单位与衍生公式；`Reading` 清晰区分人工实测列与引擎计算列（防篡改公式结果）；`Run` 开放实测格录入、快捷键下移及标记 `Invalid`（填剔除原因）。
9. **上游/下游联动接口**：接收 `SC-06`/`SC-09`/`SC-14`/`SC-25` 的实体行或反算值；向 `SC-26`/`SC-27` 提供干净的绘图数据源。
10. **移动端（`<680dp`）降级策略**：冻结首列实体 ID 支持横向流畅滚动；在 Run 录入态支持切换为“逐实体表单卡片”避免横滑误触。

---

### D7 · 科学结构与示意（`SC-29..SC-31`）

#### `SC-29` 多层结构截面（材料涂层 / 组织 / 液相分层）
1. **科学语义定位**：专为生物材料复合涂层（如 `E37` Ti6Al4V + PCL + HAMA + GelMA 多层骨软骨支架）、组织病理分层或密度梯度离心分层设计的参数驱动截面结构与交互工作台。
2. **所属领域与绑定引擎**：D7 结构与示意 ｜ `ENG-06` Geometry & Anchoring, `ENG-03` SciMath。
3. **AsterML / AsterViz 载体映射**：`param_table@1` + `canvas` (`Quantitative`) → `vizui/geometry_canvas.go` + 新增层叠约束绑定。
4. **语义输入契约（LLM Intent Schema）**：`{stack_mode, total_constraint_expr, layers[{id, material, role, thickness_with_unit, is_substrate, optical_or_crosslink_params}]}`。
5. **确定性引擎计算与输出**：按物理厚度或比例模式绘制爆炸视图/剖面叠层图及右对齐引线标注，由 `ENG-03` 精确计算功能层累加厚度（排除基底）并校验总厚上限约束。
6. **物理/数学不变量与红线守卫**：当功能层总厚度超出约束（如 $\sum d_i > 500\ \mu\text{m}$）时触发明确超限警示；层序颠倒或负厚度阻断；界面标注“爆炸视图按结构示意或定量比例”免生歧义。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `4 层 · 功能层 350 µm (合规)`；`S` 为紧凑色条叠层图；`M` 为爆炸剖面图 + 引线标注 + 总厚度统计；`L` 展开各层独立厚度滑块（或定量输入框）实时联动剖面厚薄与约束状态灯。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 拖拽调换层序、微调各层厚度/材料配方与总厚上限；`Reading` 只读展示每层成分、交联条件与厚度占比；`Run` 录入 SEM/台阶仪实测各层厚度对比设计偏离。
9. **上游/下游联动接口**：订阅 `SC-12`/`SC-16` 各层水凝胶配置配方；将每层工艺/固化时间输出至 `SC-21`。
10. **移动端（`<680dp`）降级策略**：剖面图保持等比例居顶，各层厚度滑块垂直列于下方，数值标签与材料名分居左右两端对齐。

#### `SC-30` WB 裁膜与 Marker 抗体规划器
1. **科学语义定位**：解决 Western Blot 最易出错的核心环节——依据胶浓度、预染蛋白 Marker 分子量分布与一抗种属/目标蛋白预期 kDa，科学规划 PVDF 膜横向水平裁切线与多抗体共孵/分别孵育方案。
2. **所属领域与绑定引擎**：D7 结构与示意 ｜ `ENG-06` Geometry & Anchoring (`Quantitative` 对数轴), `ENG-02` Sample Mapping。
3. **AsterML / AsterViz 载体映射**：`plate@1` (`rack_1d`) + `canvas`（独立 Ladder 校准坐标系）+ `group_table@1` → `vizui`（对标 LabRhytm 的**高价值新建原生交互组件**）。
4. **语义输入契约（LLM Intent Schema）**：`{gel_percent, marker_ladder_id, targets[{name, mw_kda, host_species, role}], lanes_ref, safe_margin_kda}`。
5. **确定性引擎计算与输出**：**明确区分分子质量单位（`kDa`）与 `SC-31` 的物理长度单位（`mm`/`µm`）**——依据选定 SDS-PAGE 胶浓度与预染 Marker Ladder 参考校准表独立计算条带非线性相对迁移位置，推算安全水平裁膜线与各膜条分配抗体清单，不共用欧氏几何长度坐标语义。
6. **物理/数学不变量与红线守卫**：**裁膜切线与任一目标/内参条带间距小于安全裕度（如 `< 5–10 kDa` 或像素距离不足）时触发红线碰撞警告**；同一膜片上同时孵育两株不同目标蛋白抗体且条带重叠时警告需分次洗膜/剥离（Stripping）。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `WB 裁膜 · 2 刀 / 3 膜条 (安全)`；`S` 为紧凑 Marker 刻度与裁切虚线缩略图；`M` 为带对数分子量轴、条带位置点、虚线裁切口与各片分配一抗标签的标准规划图；`L` 支持鼠标直接上下拖动水平裁切线，实时重算“安全距离告警”并联动左侧 `SC-05` 泳道列表。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 选择胶浓度与 Ladder、添加目标蛋白及内参、拖动微调裁切位置；`Reading` 展示带 kDa 坐标与抗体种属的安全裁膜蓝图；`Run` 在物理裁膜完成后打卡确认，并允许分片上传多张 ECL 曝光图分别与规划条带对齐比对。
9. **上游/下游联动接口**：订阅 `SC-05` 泳道上样顺序与 `SC-11` 一抗稀释工作液（每张小膜片封闭/孵育体积不同可按膜面积缩放抗体需求）。
10. **移动端（`<680dp`）降级策略**：高对比度纵向全高展示 PVDF 膜与粗体虚线切口，手指拖拽裁切线时提供偏移放大数值气泡防手指遮挡。

#### `SC-31` 定量二维尺寸与物理标尺画布（`Quantitative`）
1. **科学语义定位**：承担必须受真实物理比例尺（`mm`/`µm`）严格约束的二维空间图形设计或测量结果可视化（如抑菌圈圆环 `E17`、细胞划痕间距 `E10`、离体肿瘤排列 `H08`、3D 打印网孔测量 `H07`）。
2. **所属领域与绑定引擎**：D7 结构与示意 ｜ `ENG-06` Geometry & Anchoring (`geometry.go`), `ENG-03` SciMath。
3. **AsterML / AsterViz 载体映射**：`canvas` (`mode: Quantitative`) + `overlay` + `scale_bar` → `vizui/geometry_canvas.go`。
4. **语义输入契约（LLM Intent Schema）**：`{physical_bounds_w_h_unit, scale_bar_spec, objects[{id, shape, physical_coords_or_dims, label}], measurements[]}`。
5. **确定性引擎计算与输出**：**强制采用统一物理坐标系（$1:1$ 等轴缩放，拒绝椭圆畸变）**，确保图上任意图形直径与 `scale_bar` 长度严格成数学真比例（彻底杜绝“标明 22 mm 的圆环画得比 10 mm 标尺还短”）。
6. **物理/数学不变量与红线守卫**：所有物理尺寸与 `scale_bar` 使用同一缩放因子；物体超出物理画布边界（如 90 mm 培养皿放不下的多纸片）时发出边界碰撞提示；未校准像素/物理比例尺时禁止输出实测物理面积/长度。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `22.4 mm · 比例尺 10 mm`；`S` 为紧凑物理缩略图+比例尺；`M` 为等轴比例矢量图形 + 标尺 + 引线标注；`L` 支持交互式卡尺/标尺拖拽测量（两点测距、圆环拟合）并自动把实测 `mm`/`mm²` 回写至 `SC-28`。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 设定物理画板尺寸与预期对象布局（如纸片间距）；`Reading` 只读展示严谨比例图形与实测数据标注；`Run` 导入实拍图片，通过标定已知标尺像素长度完成原位交互测量并写回真实数值。
9. **上游/下游联动接口**：实测物理数值直接写入 `SC-28` 数据表与 `SC-27` 组间统计对比图。
10. **移动端（`<680dp`）降级策略**：保持严格等轴物理比例不变形，支持双指捏合缩放查看高精度微米/毫米标注。

---

### Base · 基础科学表达与文档内核（`SC-32..SC-34`）

#### `SC-32` 实拍图 ROI 标注与多条件对照卡
1. **科学语义定位**：挂载并结构化比对显微荧光通道（DAPI/FITC/TRITC）、明场成管/划痕、`Bioanalyzer`/`FCS`/`ECL` 原始导出的图像附件，支持对齐多组拼图对照（`Facet`）、ROI 放大框与物理比例尺叠加。
2. **所属领域与绑定引擎**：Base 基础表达 ｜ `ENG-06` Geometry & Anchoring, `ENG-07` Editorial & Manuscript。
3. **AsterML / AsterViz 载体映射**：`figure@1` + `attachment@1` + `overlay` / `facet` → `vizui` + `sci_camera_view.go`。
4. **语义输入契约（LLM Intent Schema）**：`{facet_grid_spec, panels[{group_ref, channel_labels[], roi_boxes[], scale_bar_um, image_asset_ref}]}`。
5. **确定性引擎计算与输出**：自动按分组和通道整齐分面排版多图对照阵（`Facet`），确保同一对照卡内所有面板共享统一物理尺度标注与通道色彩图例；保留原图不可篡改哈希。
6. **物理/数学不变量与红线守卫**：严守 `figure@1` 铁律——图片上显示的统计星号或浓度必须链接自结构化模块/数据表，不可用 PS 式手写假数值；缺失比例尺或激光参数在高精度显微组触发规范提醒。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为 `4 张显微对比图 · 已校准标尺`；`S` 为首图与总数徽章；`M` 为分面并排对齐的出版级多条件对比卡；`L` 打开大图灯箱、ROI 放大对比与手绘/矢量箭头标注编辑。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 预设拟采集通道与对照组别空位（Placeholder Slots）；`Reading` 提供同步缩放与通道开关对比；`Run` 通过拍照（`SciCamera`）或拖拽直接填充对应组别图槽。
9. **上游/下游联动接口**：订阅 `SC-07` 分组列表自动生成空槽阵；挂载图像可由 `SC-31` 进行定量测距。
10. **移动端（`<680dp`）降级策略**：多列 `Facet` 转为可横向滑动对比的组别卡片或 2×2 紧凑格，点击单图全屏双指查细节。

#### `SC-33` 自由二维几何与分子/通路示意图（`Schematic`）
1. **科学语义定位**：承接非定量尺度的实验装置示意图、信号通路简图、质粒双酶切线性位点图或操作手法示意图。
2. **所属领域与绑定引擎**：Base 基础表达 ｜ `ENG-06` Geometry & LabSticker (`Schematic`), `ENG-07` Editorial & Manuscript。
3. **AsterML / AsterViz 载体映射**：`figure@1` + `canvas` (`mode: Schematic`) + `labsticker` → `vizui/geometry_canvas.go`。
4. **语义输入契约（LLM Intent Schema）**：`{schematic_caption, disclaimer_visible, nodes[], connectors[], annotations[]}`。
5. **确定性引擎计算与输出**：基于 `ENG-06` 绘制带语义锚点连接线的洁净科学矢量图，并在画布显式标记“概念示意，非真实物理比例（Schematic）”。
6. **物理/数学不变量与红线守卫**：**最高红线：`figure@1` / `Schematic` 绝对不允许作为结构化分组、配液公式或读数表的唯一数据事实源**；所有科学事实必须另存于结构化模块，本组件只做补充表达。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为图标+图题胶囊；`S` 为紧凑示意图；`M` 为手稿嵌入式矢量图+规范免责说明；`L` 提供基础几何图形/LabSticker 矢量编辑。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 由 AI 辅助生成或人类拖放 `LabSticker` 与箭头标注；`Reading` 无边框感洁净嵌入正文或旁注；`Run` 仅作操作视觉参考，不阻断也不替代执行打卡。
9. **上游/下游联动接口**：锚点与文字说明可单向引用 `SC-07`/`SC-11` 公开标签（确保示意文字与最新实验参数同步，不脱节）。
10. **移动端（`<680dp`）降级策略**：保持矢量清晰等比自适应宽度，图注自动折行置底。

#### `SC-34` 科学正文、公式、参数表、旁注与检查清单
1. **科学语义定位**：承担整个科研手稿的文字叙述（`prose`）、内联公式推导（`formula`）、关键仪器/环境参数键值对（`param_table`）、学术旁注与警示（`margin_note` / `aside`）及分步执行核对（`checklist`）。
2. **所属领域与绑定引擎**：Base 基础表达 ｜ `ENG-07` Editorial & Manuscript。
3. **AsterML / AsterViz 载体映射**：`prose@1`, `param_table@1`, `checklist@1` + `formula`, `margin_note`, `aside` → `vizui/editorial_canvas.go` + 独立 `checklist` 投影。
4. **语义输入契约（LLM Intent Schema）**：`{editorial_blocks[{kind, content_or_rows, severity, binding_refs[]}]}`。
5. **确定性引擎计算与输出**：以 Markdown-First AST 统一维护图文混排结构、内联变量动态引用解析（如正文中 `{{v_stock}}` 实时随 `SC-11` 更新而不硬编码过时数字）与 `checklist` 完成进度计算。
6. **物理/数学不变量与红线守卫**：正文嵌入的计算数值必须通过内联变量引用保持与 `ENG-03`/`ENG-05` 一致；`checklist` 关键安全/伦理核对项（如无菌校验、生物安全警示）可设为 Run 完结前置勾选项。
7. **四级投影密度差异（`Micro / S / M / L`）**：`Micro` 为摘要首行+清单进度 `3/5`；`S` 为折叠参数表/要点列表；`M` 为符合 `design-system.md` 90/10 极简留白的出版级手稿排版（含右侧或行内旁注）；`L` 全文 Markdown/AST 结构化原位编辑。
8. **三态交互契约（`Design / Reading / Run`）**：`Design` 支持无障碍空白文本随时起草与 `/` 斜杠插入块；`Reading` 呈现无框干扰的科研手稿阅读体验；`Run` 锁定正文方法描述，激活 `checklist` 勾选与步骤旁注记录实时笔记。
9. **上游/下游联动接口**：作为手稿主骨架与粘合剂，通过 `manuscript` / `aside` 容器自由编排包纳 `SC-01..SC-33` 任意实例。
10. **移动端（`<680dp`）降级策略**：桌面端右侧 `margin_note` 旁注在 `<680dp` 自动折入对应段落下方作为紧凑浅灰提示条，`param_table` 两列键-值对齐不折断。

---

## 四、组合边界与反模式守卫

1. **阶段性收敛与验证边界**：在选定的 40 组探索实验（`E01–E40`）和 12 组留出实验（`H01–H12`）中，本目录初步建立了具有较高复用性的科学能力集，未发现必须推翻现有 `AsterCore` 科学对象架构的重大需求；**但实际产品可用度与工作流覆盖率仍须通过后续纵向产品切片（Wave 1–6）原型与真实实验任务逐项实证验收**。
2. **禁止实验室专用巨型模块回潮**：严格禁止新增诸如 `ImmunofluorescenceCard`、`CCK8Module`、`XenograftWorkbench` 等写死特定实验流程的专用模块或专属字段。
3. **禁止 `figure@1` 篡夺数据事实源**：任何时候不允许把分组表、孔板映射、稀释比例或显著性数值仅画成图片或 SVG 文本；所有图像和示意图只能消费或补充结构化组件状态。
4. **科学方法学诊断优先于“全自动静默处理”**：保留未完成或错误草案的保存权利，阻断错误结果进入正式计算与可执行计划；不在未经依据校验时把复杂科学判断写死为单一布尔规则（如固定加样顺序或统一丢弃小样本检验）。
