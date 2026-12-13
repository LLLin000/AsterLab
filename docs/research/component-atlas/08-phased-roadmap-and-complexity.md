# 08 · 分阶段实施路线图、优先级评分与验收门禁（Phased Roadmap）

- **日期**：2026-12-13
- **波次**：Wave 2C（AsterLab Scientific Component Atlas 工程实施规划）
- **上游依据**：
  - [03 · 科学组件完整目录与七大共享引擎架构](file:///D:/L/AI/AsterLab/AsterLab/docs/research/component-atlas/03-scientific-component-catalog.md)
  - [04 · 探索集实验 × 科学组件覆盖率矩阵与饱和度分析](file:///D:/L/AI/AsterLab/AsterLab/docs/research/component-atlas/04-experiment-component-coverage-matrix.md)
  - [05 · 已有能力与缺口审计](file:///D:/L/AI/AsterLab/AsterLab/docs/research/component-atlas/05-existing-capability-gap-audit.md)
  - [06 · 盲测留出集覆盖率与边界验证报告](file:///D:/L/AI/AsterLab/AsterLab/docs/research/component-atlas/06-holdout-coverage-validation.md)

> 说明：本路线图严格遵循 `05` 审计结论——**先完成底层收口与双轨清理，再补齐高频核心与高价值原生差异化组件，禁止继续在 `mygo-run/internal/` 扩张任何平行实现**。工作量按「单一职责 PR 人天」估算，对应 AsterLab `VPS Dev`（Core / CLI / Linux 单测）与 `Windows Gate`（MyGo GUI / 截图实测）双泳道分工。

---

## 一、优先级评分矩阵（Engines & Components Scoring）

评分公式参考四维权重：**科研频次（来自 `04` E01–E40 命中数，0–5 分）+ 竞品壁垒价值（0–5 分）+ 阻塞/双轨风险紧迫度（0–5 分）**；复杂度分档为 `S`（1–2 d）、`M`（3–5 d）、`L`（6–10 d）、`XL`（10+ d）。

### 1.1 七大共享引擎实施定位

| 引擎 ID | 引擎名称 | 代码现状定位（据 `05`） | 主要待办工作 | 复杂度 | 归属阶段 |
|---|---|---|---|---|---|
| **`ENG-07`** | Editorial & Manuscript | `astercmd` / `LiveDocument` / `HarnessGate` 已完备；旧壳双轨严重 | **全面淘汰 `mygo-run/internal/manuscript` 7 个旧渲染器与本地 `asterdoc` 镜像，统一 Undo 栈至 `astercmd`** | `L` | **Phase 0** |
| **`ENG-03`** | SciMath & Formula | `scimath` 核心已成熟；`right_drawer.go` 有重复算法 | **清退 `right_drawer.go` 本地计算，补全细胞计数/接种、离心 RCF 互转、MW 与纯度配方公式** | `M` | **Phase 0 / 1** |
| **`ENG-01`** | Spatial Grid | `PlateLayoutPlan` 与 `projection_plate.go` 已成熟 | 将 `mygo-run` 旧孔板切至 `AsterCore/vizui`；补强 `rack_1d`/`dish`/`cohort` 通用绑定 | `M` | **Phase 0 / 1** |
| **`ENG-02`** | Sample & Relation Mapping | `SciGraph` 与 `allocation_matrix` 已就绪 | 强化 `n_basis_id` 防伪重复诊断；新增确定性区组随机化与双盲编码服务 | `M` | **Phase 1 / 2** |
| **`ENG-04`** | Time & Schedule | 后端 `ScheduleProjection` 完备；缺独立 `vizui` 时间轴渲染 | 新增 `AsterCore/vizui/projection_timeline.go` 与热循环程序模型 | `M` | **Phase 1 / 2** |
| **`ENG-05`** | Analysis & Curve | `AnalyzeCCK8`/`AnalyzeQPCR`/OLS 已有；缺 4PL 与检验 | 补齐 **4PL/5PL 非线性回归、IC50 收敛校验、超量程 `<LOD` 标记及 t-test / ANOVA 统计引擎** | `L` | **Phase 1 / 2** |
| **`ENG-06`** | Geometry & LabSticker | `geometry_canvas` 与 26 枚 SVG 齐全 | 增强 `Quantitative` 等轴标尺校验、WB 对数迁移率轴模型与动态移液拓扑连线 | `M` | **Phase 2** |

### 1.2 34 个科学组件优先级分级表（`SC-01..SC-34`）

| 优先级/阶段 | 组件 ID & 名称 | 科研频次（E01–40） | 代码基础（据 `05`） | 关键增量范围 | 复杂度 |
|---|---|---:|---|---|---|
| **P0 · Phase 0/1** | `SC-34` 正文/公式/参数表/旁注/清单 | 40 | 核心完备，`checklist` 缺 L2 UI | 切至 `vizui` 单渲染树，补 `checklist` 投影与内联变量绑定 | `M` |
| **P0 · Phase 1** | `SC-07` 实验分组与对照设计器 | 29 | 已成熟 | 统一 `astercmd` 写入、`n_basis_id` 伪重复硬告警与四密度切换 | `S` |
| **P0 · Phase 1** | `SC-01` 微孔板布局器（6–384 孔） | 21 | 已成熟（`projection_plate`） | 替换旧壳渲染，补全框选/行列拖拽/`edge_guard` LLM-OFF 编辑 | `M` |
| **P0 · Phase 1** | `SC-28` 通用实验数据记录表 | 34 | 已成熟（`data_table@1`） | 强制接入四态枚举（`Raw/Missing/Invalid/Undetected`）+ 衍生公式列 | `M` |
| **P0 · Phase 1** | `SC-11` 单次稀释与比例配液 | 17 | 已成熟（`projection_ratio`） | 确保 `V_diluent<0` 红线报错不截断、补全手机端纵向算式对齐 | `S` |
| **P0 · Phase 1** | `SC-12` 多组分工作液 / Master Mix | 16 | 已成熟（`projection_multicomp`） | 绑定 `SC-01`/`SC-07` 反应数、`Run` 态逐试剂打勾清单 | `S` |
| **P0 · Phase 1** | `SC-13` 连续梯度稀释阶梯 | 7 | 已成熟（`projection_ladder`） | 死体积倒推与 `<0.5 µL` 移液量程警示 + 孔板联动映射 | `S` |
| **P0 · Phase 1** | `SC-21` 比例区间时间线 | 28 | 有后端，缺 `projection_timeline.go` | 新建 `vizui` 比例区间条渲染文件 + `Run` 计划/实际偏差对比条 | `M` |
| **P0 · Phase 1** | `SC-14` 细胞计数与接种密度计算器 | 9 | **完全缺失** | `scimath` 补细胞密度/活率/接种公式 + `vizui` 面板 + `Run` 沉淀 | `M` |
| **P0 · Phase 1** | `SC-24` 孔板原始读数与热图 | 10 | 矩阵解析已有，缺四态热图 | `projection_plate.go` 增加读数色阶与坏孔 `Invalid` 右键剔除 | `M` |
| **P0 · Phase 1** | `SC-25` 标准曲线与未知样反算 | 7 | OLS 已有，缺 4PL/外推标记 | 升级 OLS+4PL、`<LOD`/超量程红线标记、未知样反算导出 | `M` |
| **P0 · Phase 1** | `SC-26` 剂量响应与生长/动力学曲线 | 9 | `AnalyzeCCK8` 纯函数，缺看板 | IC50 4PL 拟合 + 均值±SD/SEM 曲线看板 + 纵向生长/缓释切换 | `L` |
| **P0 · Phase 1** | `SC-27` 相对定量与组间对比图 | 12 | `AnalyzeQPCR` 纯函数，缺看板 | 补 t-test/ANOVA/非参数引擎 + 误差棒散点柱状图 + `n<3` 保护 | `L` |
| **P1 · Phase 2** | `SC-30` WB 裁膜与 Marker 规划器 | 3 | **完全缺失** | 分子量对数轴迁移模型 + 拖拽裁切线碰撞红线（高壁垒差异化） | `L` |
| **P1 · Phase 2** | `SC-05` 电泳凝胶泳道规划器 | 5 | 缺条带对数标尺 | 共用 `SC-30` 对数标尺内核，支持核酸/蛋白泳道顺序规划与实拍对齐 | `M` |
| **P1 · Phase 2** | `SC-10` 随机化与设盲分配器 | 3 | **完全缺失** | `AsterCore` 随机种子分组/分层算法 + 折叠盲码卡与授权揭盲流 | `M` |
| **P1 · Phase 2** | `SC-09` 样本-检测映射矩阵 | 10 | 已成熟 | 支持更大矩阵滚动冻结与 `1→N` 拆分自动建项联动 | `S` |
| **P1 · Phase 2** | `SC-08` 多因素正交矩阵 | 3+ | 数据模型已有，缺 UI | 多维笛卡尔矩阵网格编辑器（支撑药效协同/工艺矩阵） | `M` |
| **P1 · Phase 2** | `SC-17` 试剂与耗材预算校验器 | 16 | 有 `pantry_store.go`，缺校验 UI | 全文档需求聚合对比 `pantry://` + 一键批号绑定出库预扣 | `M` |
| **P1 · Phase 2** | `SC-23` 温控与热循环程序编辑器 | 5 | 缺交互折线编辑器 | 阶梯温控折线图 + `[×N]` 循环区块 + 荧光采光点标记 | `M` |
| **P1 · Phase 2** | `SC-19` 液体转移与分装关系图 | 12 | `SciGraph` + `labsticker` 已有 | 专属 `1→N` / `N→1` 转移连线投影与源管守恒校验 | `M` |
| **P1 · Phase 2** | `SC-31` 定量二维尺寸与标尺画布 | 5 | 已成熟（`geometry_canvas`） | 绑定实测值回写至 `SC-28`，强化 `Quantitative` 物理等轴锁 | `S` |
| **P1 · Phase 2** | `SC-32` 实拍图 ROI 与多条件对照 | 12 | `SciCamera` + `overlay` 已有 | 标准 `Facet` 多条件排版模板 + 统一标尺同步缩放 | `M` |
| **P2 · Phase 3** | `SC-22` 跨天/周期排程日历 | 8 | 已成熟（`calendar.go`） | 周期性规则编辑器 + 基于关键节点的整链动态顺延（对标 LaBook） | `M` |
| **P2 · Phase 3** | `SC-18` 顺序与并行分支流程图 | 10 | 有 `catalog`，缺连线编排 UI | 高保真分支引导线 + `Join` 状态同步与子流程折叠 | `M` |
| **P2 · Phase 3** | `SC-16` 摩尔与质量体积配液器 | 5 | 核心已有，壳层重复 | 淘汰 `right_drawer.go` 重复代码，接入纯度与 `Run` 实测反算 | `S` |
| **P2 · Phase 3** | `SC-15` 离心换算器 | 6 | 缺转子库与 UI | 补内置常见转子半径表 + `instrument_profile@2` 绑定 | `S` |
| **P2 · Phase 3** | `SC-02` 冻存盒与样本架 | 4 | 需视觉精修 | 9×9 网格可视化盘点 + 出入库扫码/点选日志 | `M` |
| **P2 · Phase 3** | `SC-03` 培养皿与小室（Transwell/Dome） | 9 | 部分已有（`dish`） | 增强 ALI 上下双室双态校验与 Matrigel Dome 布局 | `M` |
| **P2 · Phase 3** | `SC-04` 玻片与染色架布局 | 3 | 缺独立玻片视图 | 对照独立置底规范图 + 滴加体积总量估算联动 | `S` |
| **P2 · Phase 3** | `SC-06` 动物笼位与采样分配器 | 3 | 已有动物 SVG，缺笼位视图 | 按 `Cage_ID` 卡片布局 + `1 Mouse → N Tissues` 取材分流 | `M` |
| **P2 · Phase 3** | `SC-20` 条件排障分支卡 | 4 | 契约基础已有 | 强化 `Run` 态分支记录与 `abort_flag` 阻断状态流 | `S` |
| **P2 · Phase 3** | `SC-29` 多层结构截面 | 2 | 有几何画布，缺约束卡 | 封装多层厚度累加约束滑块组件 | `S` |
| **P2 · Phase 3** | `SC-33` 自由二维科学示意图 | 3 | 已成熟（`Schematic`） | 强化语义锚点关联与固定“示意声明”脚注样式 | `S` |

---

## 二、分阶段研发路线图与工作量估算

### Phase 0：底座收口与双轨清理（约 12–16 人天｜VPS Dev 为主）
- **核心目标**：落实 `05` 第 3 节四项“禁止平行架构”合并工程，确保后续新增任何组件只在 `AsterCore` / `AsterUI` / `AsterLab` 唯一路径上生长。
- **关键 PR 切片**：
  1. 将 `mygo-run/design_page.go`, `run_page.go`, `notebook_page.go`, `experiment_page.go` 从本地 `internal/asterdoc` 切换至 `AsterCore` 单一权威包，冻结并清理冗余本地镜像；
  2. 移除 `mygo-run/internal/manuscript/projection.go` 7 个旧渲染器与 `right_drawer.go` 重复计算函数，全量委托 `AsterCore/vizui` 与 `AsterCore/scimath`；
  3. 统一 `aster_draft.go` Undo/Redo 至 `astercmd.ExecuteBatch` 文档命令栈；
  4. 锁死 `AsterNous` 生产路由仅走 `pkg/host/astercore`（`standalone` 仅限单测）。

### Phase 1：高频湿实验核心闭环（约 24–32 人天｜Core + UI 协同）
- **核心目标**：打通覆盖 E01–E40 **80% 以上频次**的主干工作流——无 AI 空白画布插入 → 分组/孔板/配液/计数 → 比例时间线 → 四态数据表/热图 → 标曲/IC50/对比图，完整贯穿 `Design → Reading → Run`。
- **关键 PR 切片**：
  1. **Core**：`scimath` 补细胞计数接种（`SC-14`）；`analysis` 补 4PL 拟合、IC50 收敛守卫、t-test / ANOVA（`SC-25..27`）；
  2. **VizUI**：新建 `projection_timeline.go`（`SC-21`）、`checklist` 投影（`SC-34`）、四态板读热图（`SC-24`）、`SC-25/26/27` 科学图表看板；
  3. **交互壳层（Windows Gate）**：实现 `/` 斜杠插入与全部 Phase 1 组件的 LLM-OFF 原位表单/鼠标编辑、`Run` 态冻结版本锁与实测录入、`SciGraph` 跨组件毫秒级反应式联动。

### Phase 2：差异化科学视觉壁垒与高级统计（约 20–26 人天｜Core + UI 协同）
- **核心目标**：上线对标 LabRhytm / Benchling / NC3Rs EDA 的高壁垒原生交互组件，拉开与通用 AI 聊天软件及传统 ELN 的体验代差。
- **关键 PR 切片**：
  1. **`SC-30` WB 裁膜与 `SC-05` 电泳泳道规划器**：分子量对数迁移率计算、拖动裁切碰撞警示线与实拍条带对齐视图；
  2. **`SC-10` 随机化设盲与 `SC-08` 多因素矩阵**：区组随机生成与盲码控制流；
  3. **`SC-17` `pantry://` 库存预扣闭环** + **`SC-23` 热循环折线编辑器** + **`SC-19` 1→N 分装拓扑图** + **`SC-31/32` 定量标尺回写与多图 Facet 对照**。

### Phase 3：长尾容器全覆盖与移动端深度适配（约 16–22 人天｜Core + UI + Mobile）
- **核心目标**：完成全部 34 个组件的长尾抛光与 `<680dp` 移动实验台面体验对齐。
- **关键 PR 切片**：
  1. 补齐 `SC-02` 9×9 冻存盘点、`SC-03` Transwell ALI/Dome、`SC-04` 玻片架、`SC-06` 动物笼位、`SC-15` 转子库、`SC-18` 并行分支连线与 `SC-22` 动态周期顺延；
  2. 完成 `<680dp`（`402×874`）全套响应式重排、`mobile.Sheet` 详情抽屉与台面单手录入体验验证。

---

## 三、阶段间 Go / No-Go 验收门禁（Hard Gates）

任意阶段声明完成并进入下一阶段前，必须通过以下四道确定性门禁（严禁仅靠单元测试或“视觉看一眼”放行）：

| 门禁类型 | 验收方法与执行命令/要求 | 硬性通过标准（Go Criteria） |
|---|---|---|
| **G1 · 架构与 UI 规范门禁** | Linux CI + `python scripts/ci/check_ui_hygiene.py` + `go test ./...`（覆盖 `AsterCore` / `AsterNous` / `AsterLab`） | 1. 活跃 UI 包 **0 违规**（无 `ui.Hex`/字面量字号圆角）；<br>2. 零平行科学内核回潮（`mygo-run/internal/` 无新增计算/文档模型）；<br>3. `AsterCore`、`AsterNous` 与 `AsterLab` 全量单测 100% 通过。 |
| **G2 · 双端真实渲染截图视觉验收** | `Windows Gate` 导出桌面宽屏（$\ge 1280\text{px}$）与移动端（`402×874`）真实渲染态截图逐帧核查（`UX-DESIGN`） | 1. 90/10 极简纸面无嵌套边框与堆叠废话；<br>2. 移动视口无算式撕裂（如等号跨行）、无文字截断或按钮遮挡；<br>3. 四级密度（`Micro/S/M/L`）切换真实切换视觉编码而非仅藏节点。 |
| **G3 · LLM-OFF 端到端闭环验收** | 在断网且不配置任何 LLM API Key 的环境下完整跑通 Phase 1 代表场景（如 `E07 CCK-8`、`E28 WB`、`E33 IF`） | 用户通过 `/` 斜杠菜单自由创建实验→修改分组自动联动孔板与配液→冻结 Run 录入实测数据并产出拟合曲线与统计图，全链 0 报错且支持跨端 Undo/Redo。 |
| **G4 · 多模型真实 `AsterNous` 科学评测** | 使用至少 2 类真实模型通过 `AsterNous` `viz`/`edit`/`calc` 对接 `AsterCore`（无预制 Demo 注入） | 1. 模型仅输出语义 Schema，由 `AsterCore` 确定性出图与算量；<br>2. 非法配液或超量程输入 100% 触发引擎拦截提示，不产生虚假合规结果；<br>3. 模型生成的组件可由人类在同一视图无损二次手动编辑。 |
