# [FS-2026-005E] 科学组件族 E：流程、热循环与结构图族（`thermocycler` / `workflow_dag` / `qc_gate` / `schedule_calendar` / `proportional_timeline` / `multilayer_stack` / `conceptual_schematic`）

- **状态**：`Partially Implemented (W3 P0/P1 Fixes L1 Verified) · M2 Pending`（Wave 3 已修复 `thermocycler` 警告显现/边界守卫/移除硬编码 `0.65`、`workflow_dag` `"active"` 对齐/中文化/环路与只读守卫、`qc_gate` `OpLabels`/`SetGateOutcome`/中文化、`schedule_calendar` 状态与依赖中文化/只读 `ShiftEvent`；`conceptual_schematic` SVG 渲染与 D-005E-1..6 拍板待续）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 必须先交付交互 Prototype）
- **归属模块**：
  - **后端模型与科学守卫**：`AsterCore/asterdoc/{thermocycler.go, workflow_dag.go, qc_gate.go, schedule_calendar.go, timeline.go, wave6_structures.go, schedule.go}`
  - **权威可视化组件（单真源 UI）**：`AsterCore/vizui/{thermocycler_block.go, workflow_dag_block.go, qc_gate_block.go, schedule_calendar_block.go, projection_timeline.go, wave6_blocks.go, component_browser.go}`
  - **编辑器接线与 Run 执行态**：`AsterLab/prototypes/mygo-run/internal/asterdoc/{widget_ops.go, widget_tables.go, widget_figure.go, wave3_editors.go, wave4_editors.go, wave5_editors.go, wave6_editors.go, wave3_run_lifecycle.go, wave4_run_lifecycle.go, wave5_run_lifecycle.go, wave6_run_lifecycle.go, run_lifecycle.go, timeline_solver.go}` + `AsterLab/prototypes/mygo-run/{wave3_run_lifecycle_ui.go, wave4_run_lifecycle_ui.go, wave5_run_lifecycle_ui.go, wave6_run_lifecycle_ui.go}`
- **父底座与双向互链 RFC（禁止重复定义横切协议）**：
  - **父底座**：[`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)（单缓冲内嵌科学组件全生命周期、防自回声丢焦、拖拽零闪烁、原子 `Label+Input` 防拆行）
  - **同族兄弟**：[`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md)（计算与配液） · [`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md)（空间网格） · [`FS-2026-005C`](FS-2026-005C-sciblocks-design-matrix.md)（实验设计矩阵） · [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)（定量曲线与图像） · [`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)（96 孔板设计器）
  - **关联业务域**：[`FS-2026-003`](FS-2026-003-mermaid-native-engine.md)（原生矢量 Mermaid 引擎） · [`FS-2026-007`](FS-2026-007-calendar-three-views.md)（主日历月/周/日三视图） · [`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md)（右侧实时日程） · [`FS-2026-009`](FS-2026-009-run-mode-and-review.md)（台面执行 Run 与就地复盘）
  - **关联横切 RFC（单一权威归属）**：[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（最小字节补丁与统一 Undo） · [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md)（全局多路计时总线 — `thermocycler`/`proportional_timeline` Run 态计时对接归此） · [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)（内嵌科学块指针手势仲裁） · [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)（`schedule_calendar` 内嵌块与主日历单真源绑定协议归此） · [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)（结构化科学图块 vs Mermaid 功能边界、互转与非定量隔离安全红线归此）
- **对标标杆**：Bio-Rad CFX Maestro / Thermo QuantStudio（热循环阶梯曲线、光学采光点与升降温总时长预估）、Benchling Workflows / Protocols.io（分支拓扑与门控止损审计）、Linear Roadmap / Fantastical（跨天基准日顺延与真实比例时间条）、BioRender（清晰非定量概念示意隔离，拒绝伪定量误导）

```yaml rfc-status
module: "嵌入式科学组件"
ceo_summary: "热循环边界守卫、DAG 环路检测与 QC 闸门 P0 已过 L1；待 M2 落地 2D 矢量拓扑与净化 SVG 示意图。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 4
ceo_decisions:
  - id: "D-005E-3"
    question: "workflow_dag 在设计态的图形渲染形态？"
    options:
      - "推荐：复用 Mermaid 布局内核绘制 2D 矢量拓扑 + 可编辑节点行"
      - "仅保留纯文本节点列表"
  - id: "D-005E-6"
    question: "conceptual_schematic 渲染与编辑如何收敛？"
    options:
      - "推荐：纯 Go 白名单净化 SVG 管线 + 不可移除非定量印记"
      - "继续使用占位草图"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 真源闭环** | `[~]` W3 P0/P1 部分落地 | **已做（Wave 3）**：`thermocycler` 非阻断警告可见、循环/温度/时长边界守卫、`-5 循环`、去硬编码 `0.65`、`CancelDrag`；`workflow_dag` `"active"` 状态对齐、中文拓扑与标题反解、环路+只读 `ToggleNodeDone`；`qc_gate` `OpLabels` + 只读 `SetGateOutcome` + 中文化；`schedule_calendar` 状态/依赖名中文化 + 只读 `ShiftEvent`（`AsterCore/vizui`）。**待做（M2）**：`conceptual_schematic` SVG 管线、`multilayer_stack` 编辑与 D-005E-1..6 | 2026-12-30 |
| **中环 · 逐组件内核与前端八维契约** | `8/8` 已深审 | 收敛 `ScheduleCalendar` 重复渲染回 `vizui`、修复 `Schematic` 零 SVG 渲染与安全净化、补齐 7 组件 Design 编辑与 Run 实测/计时总线接入、清除全部英文枚举/内部 ID 泄漏 | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W3 局部已通过 | `AsterCore/vizui/spatial_workflow_w3_test.go`（`TestWorkflow005E_ThermocyclerWarningsVisibleAndCycleTempBounds` / `TestWorkflow005E_DAGCycleAndReadOnlyGuardAndChineseLabels` / `TestWorkflow005E_QCGateAndScheduleCalendarLocalized`）`-race` 全绿；*待 M2 补 `Schematic`/`MultilayerStack`/`Timeline` 回归用例* | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 7 组件 × 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题在 Design/Run 填表实拍 3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确 `file.go:line`）

| 编号 | 严重度 | 现状与实查代码根因 | 影响组件 / 范围 |
|---|---|---|---|
| **G-005E-1** | `P0 · 图形完全消失 + 安全红线` | **`conceptual_schematic` 不渲染 SVG、完全只读且零脚本净化**：① `widget_figure.go:170-173` 在通用图渲染前截胡 `IsSchematicFigure(data)` 转调 `wave6_editors.go:403-414` 的 `renderSchematicFigure`，后者调用 `vizui/wave6_blocks.go:801-812` 的 `RenderSchematicFigureBlock`——**该函数仅画了 1 行标题+徽章，`st.Model.SVG` 从未渲染、无灯箱放大、无编辑能力**（而紧邻下方 `widget_figure.go:175-260` 已有完整 SVG 渲染/灯箱/源码编辑）；② `wave6_structures.go:289-297` 仅靠 `caption` 是否含 `"概念示意"` 或 `"Schematic"` 子串识别，任何普通图注写了 `"Schematic"` 都会被误劫持导致丢图；③ `wave6_structures.go:313-316` 与 `widget_figure.go:1195-1202` 对内嵌 SVG **零安全净化**（未剥离 `<script>`/`on*`/`<foreignObject>`/`javascript:`/`<!ENTITY>`）。 | `conceptual_schematic` · 导出安全 · [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) |
| **G-005E-2** | `P0 · 重复造轮子 + 双口径分裂` | **`wave5_editors.go:219-347` 绕过 `vizui` 重复渲染 `ScheduleCalendar`**：根因是 `AsterCore/vizui/schedule_calendar_block.go:123,132,134,138` 违反铁律 1 暴露了内部 ID（`依赖 ev-d0`、`ev-d0 顺延+1d`）和原始英文状态（`planned`/`shifted`/`done`），开发时未修 `vizui` 而是在 `AsterLab/internal/asterdoc/wave5_editors.go:187-347` 另写平行 UI `renderScheduleCalendarUI`；结果 `wave5_run_lifecycle_ui.go:186` **仍在调旧 `vizui.RenderScheduleCalendarContent`**，导致 Run 态与 `AsterNous` 继续泄漏英文枚举与内部 ID（违反铁律 4 单一权威内核）。同时存在：① `RecurrenceDays` 上界不一致：`AsterCore/asterdoc/schedule.go:872` 用 `d <= cal.TotalDays`（闭区间），而 `AsterLab/.../timeline_solver.go:185` 用 `d < cal.TotalDays`（开区间），D14 复发事件在两个视图出现/消失分裂；② `schedule_calendar.go:187-237` 的 `ToBlockMap` **彻底丢弃 `ShiftLog`**，重载文档后顺延历史蒸发；③ `ShiftEventDay` (`schedule_calendar.go:114-116`) 强行钳位 `DayOffset < 0 → 0`，无法表达 `D-1` 预适应且可能静默叠合到 `D0`。 | `schedule_calendar` · 主日历投影 · Run 态 |
| **G-005E-3** | `P0 · 铁律 1 违规 + 零结构编辑` | **`workflow_dag` 与 `qc_gate` 严重泄漏工程黑话/内部 ID 且无 Design 态结构编辑器**：① `vizui/workflow_dag_block.go:80` 展示 `拓扑序：n-split → n-branch-wb`（原始 ID）、`:143` 展示 `FORK/BRANCH/JOIN`、`:149` 展示 `前置 n-split`、`:156` 展示原始 `pending/done`、`:158-160` 按钮写 `完成节点 n-split`；② `workflow_dag_block.go:106,114` 匹配 `"running"/"in_progress"`，但模型定义 (`workflow_dag.go:17`) 为 `"active"`，导致进行中态永不高亮；③ 两者在 Design 态**均无增删节点/改连边/改时长/改 IF-ELSE 条件/绑定下游 `DependentOperationIDs` 的表单 UI**，且 `workflow_dag` 仅画一维 `StepRail` 无法呈现 2D Fork/Join 并行拓扑与关键路径；④ `vizui/qc_gate_block.go:82,110,112,163,166,170` 暴露 `ABORT`、`g.ID` 与原始操作 ID；`wave5_run_lifecycle_ui.go:82,201` 在 Run 态副标题直吐 `node.ID`/`event.ID`。 | `workflow_dag` · `qc_gate` · Run 态 |
| **G-005E-4** | `P0 · 安全告警隐身 + Run 态硬编码实测` | **`thermocycler` 热盖与采光警告在 UI 完全不可见，且 Run 态未接计时总线并硬编码实测**：① `asterdoc/thermocycler.go:257-264` 将 `lid_temp_too_low` 设为 `Severity: "warning", Blocking: false`（与 `wave4_run_lifecycle.go:60` 注释矛盾），而 `vizui/thermocycler_block.go:138-148` **仅渲染 `isBlocked`（`Blocking: true`）**，导致 `lid_temp_too_low` 和 qPCR `missing_plate_read` 警告在卡片中**零文字提示**；② Design 态仅能切 3 预设、拖第 1 个退火步骤温度、点 `+5 循环`（无 `-5`/自定义循环、无热盖温度/升降温速率编辑、无增删阶段与步骤、无 `PlateRead`/`InfiniteHold`/熔解曲线编辑）；③ `thermocycler_block.go:167` 硬编码 `Progress: 0.65`；④ `wave4_run_lifecycle_ui.go:128-149` 未驱动 `op.Timer` 或 [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) 倒计时，且点「确认上机完成」时直接将理论值 `Eval.TotalSec` 和 `Model.LidTempC` 当作实测值写入 `ConfirmRunThermocyclerActual`（无实际耗时/实测热盖温度输入）；⑤ `thermocycler.go:331-344` 把全局元数据寄存在 `phases[0]`，删/重排首步会丢热盖温度与速率。 | `thermocycler` · Run 态 · [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) |
| **G-005E-5** | `P0 · 只读空壳 + 静默伪造实测` | **`multilayer_stack` Design 态零编辑、Run 态静默伪造实测厚度**：① `vizui/wave6_blocks.go:661-734` 无任何编辑交互，`wave6_editors.go:359-363` 绑定的 `st.OnChange` 永不触发；② `wave6_structures.go:58-74` 的 `EvaluateMultilayerStack` 未拦截 `PlannedThicknessUM <= 0` 或 `ActualThicknessUM < 0`，也未在 Run 态校验实测功能层总厚是否超限；③ `wave6_run_lifecycle.go:401-403` 点击单一批量按钮「确认多层实测厚度」（`wave6_run_lifecycle_ui.go:259`）时，若 `ActualThicknessUM == 0` 直接把 `PlannedThicknessUM` 静默复制为实测值，无逐层实测输入与 `Δ` 偏差记录（触碰铁律 3 零伪造红线）；④ 仅用 8px 横条 `RatioBar` (`wave6_blocks.go:711`)，缺乏自上而下的纵向真实比例截面视图。 | `multilayer_stack` · Run 态 |
| **G-005E-6** | `P1 · 词汇违规 + 跨天守卫缺口 + 总线断连` | **`proportional_timeline` 词汇、多块读取、跨天守卫与计时总线缺口**：① `vizui/projection_timeline.go:231,258,273` 用 `"手操作"`（规范要求 `"人工操作"`）、`:206` 暴露 `"SC-21"`、`:316` 硬编码 `0.65` 进度、`wave3_run_lifecycle_ui.go:108` 残留 `"孵育超时提醒"`（违反权威词汇红线）；② `asterdoc/timeline.go:324-328` 的 `BuildProportionalTimelineFromDoc` 只取第 0 个时间线模块，多模块时静默丢弃后续块（违反铁律 3 零静默回退）；③ `ComputeTimelineMetrics` 检测到 `CrossDayMarks` 但未对跨午夜盲目拼接的连续 `hands_on` 计时器发出守卫诊断；④ `wave3_run_lifecycle_ui.go:64` 未接入 [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) 1Hz 全局时钟与底栏计时坞，Run 态 UI 亦缺失 `record_actual` 手动补录入口（后端 `wave3_run_lifecycle.go:365` 已写但前端未接）；⑤ `wave3_editors.go:304` 的缓存签名 `sig` 漏含 `data["started_at"]`。 | `proportional_timeline` · Run 态 · [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) |
| **G-005E-7** | `P1 · 分派不一致 + 门控空作用域 + 内存泄漏` | **三处结构性隐患**：① `timer@1` 子类型分派顺序冲突：Design (`widget_ops.go:2295-2306`) 为 `ProportionalTimeline → Thermocycler → ScheduleCalendar`，而 Run (`run_lifecycle.go:1641-1648`) 为 `Thermocycler → ScheduleCalendar → ProportionalTimeline`；② `DefaultQCGateModel()` (`qc_gate.go:73-80`) 的 `DependentOperationIDs` 为空，在 Run 态触发 `AbortOnFail` 时 `wave5_run_lifecycle.go:551-562` 阻断 **0 个**下游操作，导致“已触发止损”但下游照常可点完成；③ `wave6_editors.go:70-94` 全局 `wave6Caches = map[*View]*wave6ViewCache{}` 永不回收，每次关闭文档标签都会泄漏 `*View` 与所有 Wave 6 Signal 状态。 | `widget_ops.go` · `qc_gate` · `wave6_editors.go` |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-005E-1** | **热循环 `thermocycler` 热盖温度低于 `峰值模块温度 + 2°C` 时的门禁策略** | **A（推荐）· 默认阻断 Run 启动 + 显式勾选豁免**：物理越界（热盖 `<0°C` 或 `>125°C`、模块 `<0°C` 或 `>105°C`）永久硬阻断；常规冷凝风险（`LidTempC <= MaxStepTempC + 2°C`）默认阻断 Run 预检，但提供显式字段 `lid_override_reason`（如「矿物油封液 / 仪器热盖关闭模式」），勾选并填因后降级为可见警告放行。<br>**B · 纯警告不阻断**：维持当前 `thermocycler.go:261` 的 `Blocking: false`，只在卡片内补全可见警告条。 | **推荐 A**：既守住防蒸发冷凝的分子生物安全底线，又尊重特殊无热盖/矿物油实验协议，不硬卡死真实科研场景。 |
| **D-005E-2** | **`qc_gate` 触发 `AbortOnFail = true` 但未配置 `DependentOperationIDs` 时，Run 态应如何阻断？** | **A（推荐）· 未绑定具体下游时默认阻断本步骤后续未完成操作 + 给出「止损终止 Run」快捷出口**：Design 态提供可视化操作选择器显式勾选 `DependentOperationIDs`；若仍留空，触发 `AbortOnFail` 时在 Run 态明确提示「此门控未指定局部下游，将暂停本步后续操作」并展示「标记补救后重测」或「止损终止本次实验」两个显式动作，**绝不静默放行**。<br>**B · 预检强制要求 `AbortOnFail=true` 的规则至少绑定 1 个 `DependentOperationID`**，否则禁止启动 Run。 | **推荐 A**：降低轻度笔记建档门槛，同时彻底消除“触发了止损但下游 0 阻断”的危险静默漏放。 |
| **D-005E-3** | **`workflow_dag` 的 Design 态图形渲染形态** | **A（推荐）· 2D 矢量有向拓扑图（复用 `AsterCore/mermaid` 布局求解器）+ 可编辑节点行**：上方用纯 Go GPU 矢量绘制 Fork/Join 并行拓扑（自动高亮最长关键路径 + 状态色点 + 环路红线定位），下方保留克制的结构化编辑行（增/删节点、选前置依赖、改时长、设并行分支名、绑定分装模块 `TransferRef`）。详见 [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)。<br>**B · 维持一维 `StepRail` + 列表编辑器**，仅导出 Mermaid 时看 2D 图。 | **推荐 A**：符合铁律 2（少文字多几何），一眼看清多分支并行汇合与关键路径，且复用自研纯 Go 布局核零额外依赖。 |
| **D-005E-4** | **`schedule_calendar` 是否允许负偏移天（`D-7` / `D-1` 预适应、术前禁食）？** | **A（推荐）· 允许 `DayOffset ∈ [-365, +3650]`，仅禁止顺延后晚于/早于显式依赖倒挂**：`D0` 是造模/给药基准日，允许 `D-7 适应性饲养`、`D-1 禁食`、`D0 给药`、`D3 采血`；`ShiftEventDay` 不再硬截断到 `0`，而是在 `-1d` 导致依赖倒挂时阻止或明确提示联动。<br>**B · 强制 `DayOffset >= 0`**，负偏移全部钳位为 `D0`。 | **推荐 A**：动物与临床前纵向实验普遍存在 `D-7` / `D-1` 基线事件，硬钳位到 `0` 会扭曲真实实验时间线。 |
| **D-005E-5** | **`multilayer_stack` Run 态实测记录方式** | **A（推荐）· 逐层实测输入 + 显式「按计划确认」标记**：Run 态默认展开逐层行（展示 `计划 µm` + 可填 `实测 µm` + 自动算 `Δ` 偏差与实测功能层总厚约束校验）；同时保留一键「全部按计划确认（标注 `as_planned`）」以便无台阶仪复测场景快速收尾，**绝不将未测量的计划值冒充为 `ActualMeasured` 实测值**。<br>**B · 强制每层手填实测数值**才允许完成。 | **推荐 A**：严格遵守铁律 3（区分计划确认 vs 真实测量），又不增加常规制备场景的录入负担。 |
| **D-005E-6** | **`conceptual_schematic` 渲染与编辑收敛方案** | **A（推荐）· 彻底移除残缺占位，统一走净化 SVG 矢量管线 + 不可移除非定量印记**：在 `AsterCore/asterdoc` 落地纯 Go `SanitizeSVG` 白名单净化器，在 `AsterCore/vizui` 统一渲染「不可隐藏的非定量印记条 + 矢量 SVG 画布 + 放大灯箱 + 折叠 SVG 源码/图注编辑器」，`widget_figure.go:170` 仅通过显式 `role: "conceptual_schematic"` 路由。<br>**B · 弃用 `conceptual_schematic` 块**，全部引导用户改用 ```` ```mermaid ````。 | **推荐 A**：保留科研自由示意图（如细胞通路/微流控器皿草图等 Mermaid 无法表达的任意矢量图）能力，同时彻底堵死丢图与安全漏洞（详边界见 [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)）。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 1.1 核心目标（In-Scope）
1. **7 组件全链路「可建、可编、可验、可执行、可复盘」**：补齐 `thermocycler`、`workflow_dag`、`qc_gate`、`schedule_calendar`、`proportional_timeline`、`multilayer_stack`、`conceptual_schematic` 在 Design 态的结构化直编能力与 Run 态真实台面记录/计时/止损闭环，消灭所有“能看不能改”或“丢图空壳”。
2. **单一权威 `AsterCore/vizui` 渲染与零工程黑话**：撤销 `wave5_editors.go:219` 平行重复实现，将全部中文友好状态映射、名称反解（禁止显示 `ev-d0` / `n-split` / `qc-rna-purity` / `FORK` / `ABORT` / `SC-21`）沉入 `AsterCore/vizui`，确保桌面编辑、移动端、Run 控制台与 `AsterNous` 聊天预览 100% 同源一致。
3. **科学守卫零漏洞**：强制执行热循环升降温与热盖/采光守卫、DAG 环路硬阻断与关键路径计算、QC 门控止损下游阻断、跨天日程 `±1d` 联动顺延与 `RecurrenceDays` 闭区间统一、比例时间线「人工操作 vs 等待」零混淆与跨天防盲拼、多层结构 `µm` 功能层约束与实测区分、概念示意图非定量隔离与 SVG 零脚本安全。
4. **无缝接入底座与横切协议**：严格遵循 [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md) 防丢焦/防闪烁拖拽，计时对接 [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md)，日程绑定对接 [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)，图块边界与互转对接 [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)。

### 1.2 成熟产品对标矩阵
| 能力维度 | 行业标杆 | AsterLab 吸收并超越的设计 |
|---|---|---|
| PCR / qPCR 热循环编辑 | Bio-Rad CFX Maestro / QuantStudio | 纯 `.md` 声明式热循环曲线（钴蓝面积阶梯图 + 退火温度直拖滑柄 + 荧光采光光晕节点）+ 升降温精确估算 + 直连全局底栏倒计时坞 |
| 并行拓扑与质控门控 | Benchling Workflows / Nextflow | 纯 Go 毫秒级 2D Fork/Join 拓扑与关键路径高亮 + If/Else 质控止损按显式作用域锁死下游操作并记入 Run 偏差审计 |
| 跨天纵向与比例时间线 | Fantastical / Protocols.io | D0 锚点一键 `±1d` 级联顺延（同步写回主日历）+ 真实耗时比例条清晰区分「人工操作」与「等待」，过夜等待绝不误报夜间操作警示 |
| 结构截面与概念示意 | Origin / BioRender | 真实 µm 比例纵向截面规划（自动隔离基底与功能层约束）+ 带不可移除非定量水印与安全净化的自由矢量示意图，与定量实验数据物理防火墙隔离 |

### 1.3 明确不做（Non-Goals）
- 不重复定义容器防丢焦/拖拽防震荡底层机制（归 [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)）。
- 不重复定义全局 1Hz 多路计时总线与底栏计时坞（归 [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md)）。
- 不重复定义内嵌 `schedule_calendar` 块与主日历的双向同步冲突仲裁协议（归 [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md)）。
- 不重复定义 Mermaid 与科学图块的选型树及互转细节（归 [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)）。
- 不做直接硬件串口/蓝牙控制实体 PCR 仪，不做重型 Illustrator 式自由矢量绘图编辑器（`conceptual_schematic` 仅支持模板/粘贴/导入净化 SVG 与标注，不内嵌复杂贝塞尔钢笔工具）。

---

## 2. 外环：面包板业务流（6 步回路）+ 8 列标准纯 `.md` Schema 契约表

### 2.1 六步业务回路（Places → Affordances → Connections）
1. **入口触点（含互斥规则）**：
   - 编辑区底部 `+` 组件浏览器（`AsterCore/vizui/component_browser.go:53,63,72,74,75,90,92`）、行首 `/` 斜杠命令（`/pcr`、`/dag`、`/qc`、`/schedule`、`/timeline`、`/stack`、`/schematic`）、右键 `插入 ▸ 流程与结构图`、或 `AsterNous` `edit` 写入标准 ```` ```asterlab ```` 块；
   - **插入即渲染（遵循 `FS-2026-005`）**：任何 GUI 入口插入后光标强制落至闭合围栏下一空行（`CloseLine + 1`），首帧直接呈现交互卡片，零 YAML 源码闪现；
   - **互斥规则**：卡片内嵌编辑弹层、依赖操作选择器与 SVG 源码弹窗均接入全局模态栈，同一时刻至多 1 个激活浮层。
2. **前置防呆**：
   - 插入后自动生成合法默认骨架且确保 `id` 文档内唯一；
   - `timer@1` 统一显式写入 `schedule_window`（`"thermocycler"` / `"schedule_calendar"` / `"proportional_timeline"`），Design 与 Run 共用唯一权威判定顺序；
   - 非法参数（负时长、负层厚、有向环路、倒挂时间窗、不安全 SVG `<script>`）实时阻断或就地校验，绝不崩溃或清空用户输入。
3. **过程反馈（`>300ms` 真实进度/可取消）**：
   - 本地重算（热循环升降温、Kahn 拓扑排序、时间线比例、层厚求与）均 `< 2 ms` 瞬时响应；
   - SVG 净化与首次解析走 `GlobalSVGCache`（命中 `< 10 µs`）；Run 态活跃计时阶段借 [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) 1Hz 内存时钟局部刷新进度，零每秒写盘 I/O。
4. **终态收敛（原子写回纯 `.md` / `ScientificRun`）**：
   - Design 态编辑登记 `LastSelfHash` 后经 [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md) 最小字节补丁原子写回纯 `.md` 围栏块（零整树重建、零丢焦）；
   - Run 态所有实测记录（热循环实测、DAG 勾选、QC 判定、日程顺延、时间线计时、多层实测）仅写入 `.asterlab/runs/<runID>.json` 并冻结原始计划基线，绝不回改设计原稿。
5. **ERP 可恢复错误**：
   - 阻塞性科学校验失败（环路 / 温度越界 / 厚度超限 / QC 止损 / SVG 危险标签拦截）给出「出了什么事 + 原始 `.md` 安全未损坏 + 具体定位与修复动作」；
   - 每次结构编辑与顺延操作均支持单步原子 `Ctrl+Z` Undo。
6. **跨表面同步**：
   - 编辑区 ↔ 分屏预览 ↔ Run 控制台 ↔ 右侧实时日程 (`FS-2026-008`) ↔ 主日历三视图 (`FS-2026-007` via `XC-2026-006`) ↔ 底栏多路计时坞 (`XC-2026-002`) ↔ `SciGraph` & `AsterNous` 全链路同源同步。

### 2.2 八列标准纯 `.md` Schema 契约表（全部 7 组件）

| # | 组件 Kind & 承载块 | 权威识别判据 | 核心 YAML 字段规范 | 默认值 / 可选 | 后端科学守卫与安全红线 | Run 态与跨表面投影 | 向后兼容策略 |
|---|---|---|---|---|---|---|---|
| 1 | `thermocycler`<br>(`timer@1`) | `kind: timer` + `schedule_window: thermocycler`（顶层优先） | `mode: cycle`, `rounds: 1`, `lid_temp_c`, `ramp_rate_c_per_s`, `preset`, `enable_melt_curve`, `lid_override_reason?`, `phases: [{step_id, name, stage_id, stage_name, stage_kind, cycles, temp_c, duration_sec, duration, mode?, plate_read?, delta_temp_per_cycle?, melt_start_c?, melt_end_c?, melt_rate_c_per_s?}]` | `lid_temp_c: 105`, `ramp_rate_c_per_s: 3.0`, `cycles: 1` | 模块 `[0,105]°C`、热盖 `[0,125]°C` 硬阻断；`Lid <= MaxBlock+2°C` 默认阻断可填因豁免；qPCR 缺 `plate_read` 告警；上机属 `wait` 绝不算 `hands_on` | Run 生成 `RunThermocyclerRecord` + 绑定 `XC-2026-002` 全局计时；可转 `TimelineInterval` | 兼容读取旧版把 `preset/lid_temp_c/ramp_rate_c_per_s` 写在 `phases[0]` 的文档，写回时双写/升格至顶层 |
| 2 | `workflow_dag`<br>(`subflow@1`) | `kind: subflow` + `subflow_kind: workflow_dag`（兼容 item 含 `node_kind`/`parent_ids`） | `collapsed`, `items: [{id, title, node_kind, branch_id, parent_ids, duration_min, transfer_ref?, status}]` | `node_kind: branch`, `status: pending` | Kahn 拓扑排序硬阻断自环/有向环路/重复 ID/悬空父节点/不存在的 `transfer_ref`；自动计算 `CriticalPathMin` | Run 生成 `Wave5WorkflowDAG`，强制前置完成才可勾子节点、子节点已完成禁止回退父节点；可单向导 Mermaid (`XC-2026-007`) | 100% 兼容旧 `subflow@1` 仅凭 `node_kind`/`parent_ids` 识别 |
| 3 | `qc_gate`<br>(`checklist@1`) | `kind: checklist` + item 含 `item_kind: qc_gate` 或 `condition` | `items: [{id, label, item_kind: qc_gate, blocking: true, done, condition, pass_action, fail_action, abort_on_fail, dependent_op_ids?, outcome, note?}]` | `outcome: pending`, `abort_on_fail: false` | Run 预检校验 `dependent_op_ids` 均存在；触发 `fail && abort_on_fail` 强制阻断下游并写偏差日志；禁止跳过未判定/已止损门控直接完成 Run | Run 生成 `Wave5QCGate`，按 `gateKey` 隔离多门控对下游 `RunOpBlocked` 锁定与解锁 | 兼容旧文档仅写 `done: true`（映射为 `outcome: pass`） |
| 4 | `schedule_calendar`<br>(`timer@1`) | `kind: timer` + `schedule_window: schedule_calendar` | `mode: window`, `anchor`, `anchor_date?` (`XC-2026-006`), `offset: {value: N, unit: d}`, `shift_log?`, `phases: [{event_id, name, day_offset, time_of_day?, duration, recurrence_days?, event_kind, action?, depends_on?, cascade_downstream?, status}]` | `anchor: D0`, `duration: 30 min`, `status: planned` | 校验 `empty_schedule` 与 `dependency_inversion`；`ShiftEventDay` 级联平移下游并持久化 `shift_log`；`wait/incubation` 事件 `HandsOnSec=0` | Run 冻结 `PlannedSchedule` 并独立变更 `Schedule`；经 `XC-2026-006` 双向投影主日历 (`FS-2026-007`) | 兼容无 `shift_log` / 无 `anchor_date` 旧块，默认按 frontmatter `date` 锚定 |
| 5 | `proportional_timeline`<br>(`timer@1`) | `kind: timer` + `schedule_window: proportional_timeline`（兼容 `mode: cycle` 且 phase 含 `offset_min`/`lane`） | `mode: cycle`, `rounds: 1`, `started_at?`, `phases: [{id, name, lane, action, offset_min, duration, window_min_min?, window_max_min?, status?, started_at?, completed_at?, actual_min?, elapsed_sec?, note?}]` | `lane: 主流程`, `action: hands_on`, `status: idle` | 严格分离 `HandsOnMin` vs `WaitMin`（铁律 3）；仅 `hands_on` 触发 22:00–07:00 夜间提醒；禁止跨天盲拼连续计时器；校验非正时长/负偏移/倒挂时间窗 | Run 生成多阶段 `RunTimerPhaseRecord`；Run 暂停时**仅暂停 `hands_on`，物理 `wait` 继续走壁钟**；接入 `XC-2026-002` | 兼容 `base_start` 存于 `phases[0]` 与无 `schedule_window` 旧块 |
| 6 | `multilayer_stack`<br>(`data_table@1`) | `kind: data_table` + `schema_id: multilayer_stack` | `columns: [layer_id, name, material, planned_um]`, `rows: [{_meta: stack_config, stack_mode, max_functional_sum_um}, {layer_id, name, material, is_substrate, planned_um, actual_um?, confirmed?, confirm_mode?}]` | `stack_mode: coating`, `max_functional_sum_um: 500` | 基底层 (`is_substrate: true`) 排除出功能层求与；`FunctionalThicknessUM > MaxFunctionalSumUM` 硬阻断 Run 启动；拒绝 `planned_um <= 0` 或 `actual_um < 0`；禁止静默用计划值冒充实测值 | Run 生成 `Wave6MultilayerStack`，逐层录入实测厚度与 `Δ` 偏差并校验实测约束 | 兼容旧块缺少 `confirm_mode` / `actual_um`（默认为未确认） |
| 7 | `conceptual_schematic`<br>(`figure@1`) | `kind: figure` + `role: conceptual_schematic`（兼容旧 `caption` 含 `"概念示意"` / `"Schematic"`） | `role: conceptual_schematic`, `non_quantitative: true`, `title`, `caption`（必含非定量印记）, `svg`（经 `SanitizeSVG` 净化）, `max_height?` | `max_height: 220`, `caption: Schematic · 概念示意（非定量事实源）` | **非定量事实源硬隔离**（绝不进 `SciGraph` 定量抽取、绝不参与 Run 预检放行）；SVG 严格白名单净化（零 `<script>`/`on*`/`<foreignObject>`/`javascript:`/外部引用/XXE） | Design/Reading 渲染净化矢量图 + 灯箱缩放 + 源码编辑；Run 态纯只读参考图，不生成阻塞操作 | 兼容旧块无 `role` 字段（沿用 caption 判定，但带 `src` 的实拍图且 `role != conceptual_schematic` 不误劫持） |

### 2.3 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

#### ① 引用公理清单
- `SCI-001`：温度 `°C`（保留 `0.1°C` 精度）、时长 `s`/`min`/`h`、升降温 `°C/s`、层厚 `µm`（`<10` 2 位/`≥10` 1 位）、周期 `d` 全显式单位。
- `SCI-002`：零静默篡改（禁 `ramp<=0→3.0`、`dur<=0→10s/30min/1min`、`DayOffset<0→0`）；顶层持久化 PCR 全局参数（禁绑在 `phases[0]`）。
- `SCI-003`：严格隔离 `hands_on` 人工操作 vs `wait` 等待/上机；基底层 vs 功能层隔离。
- `SCI-004`：Run 态禁止用计划值伪造 `ActualMeasured` 实测值；非定量示意图隔离于定量统计。
- `SCI-005`：热盖超限/环路/QC 止损/功能层超厚硬阻断；SVG 零脚本净化；清除正文红框/钻石/绿勾/英文枚举/内部 ID。

#### ② 内核 ↔ UI 字段映射矩阵
| 组件 | 主面板露出 | 折叠进阶 | 明确不暴露 |
| :--- | :--- | :--- | :--- |
| `thermocycler` | `Preset`, `LidTempC`(`°C`), `Stages/Steps` (`TempC`, `DurationSec`, `InfiniteHold`, `PlateRead`), 熔解曲线（不双算耗时） | `RampRateCPerSec`, `DeltaTempPerCycle`, `MeltStart/End/Rate`, `LidOverrideReason` | — |
| `workflow_dag` | 中文 `Title`, `NodeKind`, `DurationMin`, `ActionKind`, `CriticalPathMin` | `TransferRef`, `Collapsed` | 内部 `node.ID` / `FORK` / `JOIN` |
| `qc_gate` | `Label`, `Condition`, `Outcome`, 实测依据 `Note` | `DependentOperationIDs`（映射中文名） | 英文 `ABORT` |
| `schedule_calendar` | `Anchor`, `Events[]`（支持 `D-7`/`D-1` 负基线日）, `±1d` 级联平移 | `TotalDays`, `RecurrenceDays` (`<= TotalDays`), `ShiftLog[]` | — |
| `proportional_timeline` | 按真实时长比例条（`人工操作` vs `等待`）、`NightWarningCount`、`CrossDayMarks` | `BaseStartRFC333`, `Lane`, `WindowMin/Max`, `ActualMin` 补录 | 内部英文 `SC-21` |
| `multilayer_stack` | `MaxFunctionalSumUM`, `Layers[]` 规划/实测厚度（区分 `measured` vs `as_planned`） | `StackMode` | — |
| `conceptual_schematic` | 净化后 `SVG` + 不可移除非定量印记 | `MaxHeight`, SVG 源码编辑 | 绝不劫持带 `src` 的实拍 `figure@1` |

#### ③ 默认模式与台面心智声明
- **`thermocycler`**：默认常规 3 步 PCR（`热盖 105°C · 3.0°C/s · 35 循环 · 4°C ∞`），上机恒归 `wait`；`melt_curve` 耗时不与步骤重复累加。
- **`schedule_calendar`**：以 `D0` 为锚点支持 `D-n` 预适应；`Q2D` 等复发周期统一使用闭区间 `<= TotalDays`。
- **`proportional_timeline`**：统一用语「人工操作 / 等待」；仅夜间人工操作触发 `NightWarningCount` 告警。
- **`multilayer_stack` / `thermocycler` Run**：严禁点击完成时把计划值悄悄写入实测值冒充 `ActualMeasured`。

#### ④ 单位、仪器修约精度与零静默覆写表
| 字段 | 单位 | 显示修约 | 输入 `0` / 非法值行为 |
| :--- | :--- | :--- | :--- |
| `TempC` / `LidTempC` | `°C` | `0.1°C`（绝不 `%.0f` 吞 `58.5°C`） | 超 `[0,105]` / `[0,125]` 阻断；`0°C` 热盖需豁免原因 |
| `DurationSec` (PCR) | `s` / `min` | `<60s` 显 `s`、`≥60s` 显 `min`/`m s` | 非 `InfiniteHold` 输 `0` 报错，不改 `10s` |
| `DayOffset` | `D±N` | 整数 | 允许 `D-7`/`D-1`，不静默钳为 `0` |
| `ThicknessUM` | `µm` | `<10` 2 位 / `≥10` 1 位 | 计划厚 `≤0` 或实测 `<0` 阻断；实测留空不填计划值 |

#### ⑤ 真实湿实验手算演练（Bench Walkthrough）
1. **SYBR qPCR 精确耗时**：`热盖 105°C`, `3.0 °C/s`, 预变性 `95°C 180s` + 40 循环 (`95°C 10s` + `60.5°C 30s`) + 熔解 `65→95°C @ 0.5°C/s`（降温 `1.5s` + 熔解 `60.0s`，不双算）→ `60.5°C` 完整保留零舍入；热盖改 `90°C` 触发防冷凝告警。
2. **过夜免疫荧光 + 隔日给药**：`21:30` 加样（`15 min` 人工操作）→ `21:45` 过夜（`720 min` 等待）→ 次日 `09:45` 洗片（`20 min` 人工操作）→ `HandsOnMin=35`、`WaitMin=720`、`NightWarningCount=0`；`D0–D14` `Q2D` 严格生成 8 次（含 `D14`）。

---

## 3. 族内逐组件真源码深度契约（7 组件逐一核验）

### 3.1 `thermocycler` — PCR / qPCR 热循环程序（`timer@1`）

1. **真实源码全链路位置**：
   - **后端模型与校验**：`AsterCore/asterdoc/thermocycler.go:10-476`（`ThermocyclerStep`/`ThermocyclerStage`/`ThermocyclerModel`/`EvaluateThermocycler:182-274`/`HasBlockingThermocyclerIssue:277`/`ToTimelineInterval:287`/`ParseThermocyclerFromTimer:311`/`SerializeThermocyclerToTimer:393`）
   - **UI 组件**：`AsterCore/vizui/thermocycler_block.go:18-589`（`ThermocyclerState` / `RenderThermocyclerBlock:64` / `RenderThermocyclerContent:82`，内含退火温度直拖 `interact.AxisHandle:246` 与钴蓝阶梯面积矢量图 `Draw:297-509`）
   - **组件目录**：`AsterCore/vizui/component_browser.go:63,704-706`
   - **编辑器接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_ops.go:2299-2302` → `wave4_editors.go:128-162`
   - **Run 执行态**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave4_run_lifecycle.go:28-35,86-93,147-166,347-381` + `run_lifecycle.go:1641-1643` + `AsterLab/prototypes/mygo-run/wave4_run_lifecycle_ui.go:107-152`

2. **完整字段与操作清单**：
   - **全局参数**：`Title`、`Preset`（`standard_pcr` / `rt_qpcr_sybr` / `touchdown_pcr` / `custom`）、`LidTempC`（热盖温度 °C）、`RampRateCPerSec`（升降温速率 °C/s）、`EnableMeltCurve`（启用熔解曲线）、`LidOverrideReason`（新增：热盖低温豁免原因）、运行态 `Status / StartedAt / AccumulatedSec`。
   - **阶段 `Stages[]`**：`ID`、`Name`、`Kind`（`initial_denature` / `cycle` / `final_extension` / `melt_curve` / `hold`）、`Cycles`（`>=1`）、熔解段 `MeltStart / MeltEnd / MeltRate`。
   - **步骤 `Steps[]`**：`ID`、`Name`、`TempC`、`DurationSec`、`InfiniteHold`（`4°C ∞`）、`PlateRead`（光学荧光采集点 `[读]`）、`DeltaTempPerCycle`（Touchdown 每循环降落 °C）。
   - **完整交互操作（补齐后）**：切换 3 预设；内联编辑热盖温度（`°C`）与升降温速率（`°C/s`）；退火温度 `AxisHandle` 拖拽直调；阶段卡片内 `-5/+5` 与精确循环数输入、增删阶段/步骤、编辑单步温度/秒数、切换 `∞ 保温` 与 `光学采光` 开关、配置 Touchdown `ΔT/循环` 与熔解起止温度；Run 态启动/暂停/完成实机上机计时（同步 [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md)）并填写实测耗时、实测热盖温度与备注。

3. **后端科学铁律守卫**：
   - **升降温物理总时长**：`EvaluateThermocycler` 从室温 `25.0°C` 起算每个循环每步的 `|effTemp - prevTemp| / RampRate` 累加为 `RampSec`，加上 `DwellSec` 与熔解曲线 `|MeltEnd - MeltStart| / MeltRate` 得 `TotalSec`（严禁忽略升降温时间导致低估 15–30% 上机时长）；`InfiniteHold` 绝不计入有限 `DwellSec`。
   - **温度物理安全与热盖防冷凝守卫**：模块温度超 `[0, 105]°C` 或热盖超 `[0, 125]°C` 永久 `Blocking: true` 硬阻断；`LidTempC <= MaxStepTempC + 2°C` 默认阻断并支持显式填因豁免（`D-005E-1`）。
   - **qPCR 光学采集点守卫**：`Preset` 含 `qpcr` 时扩增循环阶段必须至少勾选 1 个 `PlateRead: true`，否则发出显著中文警告 `missing_plate_read`。
   - **非人工操作隔离**：`ToTimelineInterval` (`thermocycler.go:300`) 固定 `ActionKind: "wait"`，严禁把 1–2 小时的 PCR 上机算入 `HandsOn`。

4. **当前源码实查缺口**：
   - `vizui/thermocycler_block.go:138-148` 只显示 `isBlocked`（`Blocking: true`），导致 `lid_temp_too_low` (`thermocycler.go:258`) 与 `missing_plate_read` (`thermocycler.go:267`) 两条 `warning` **完全隐身**；
   - `vizui/thermocycler_block.go:117-136,544-549` 缺少热盖/速率/循环减法/增删步骤/`PlateRead`/`InfiniteHold`/Touchdown/熔解曲线编辑 UI；
   - `vizui/thermocycler_block.go:167` 硬编码 `StepRailNode.Progress = 0.65`；
   - `wave4_run_lifecycle_ui.go:128-149` 未驱动 `op.Timer` 与 `XC-2026-002`，且直接硬编码理论值 `Eval.TotalSec` 与 `Model.LidTempC` 作为实测值提交；
   - `thermocycler.go:331-344,435-440` 把顶层全局参数塞进 `phases[0]`，若用户删除或重排第 1 个步骤将导致热盖温度和升降温速率丢失；
   - `widget_ops.go:2295-2302` 分派顺序滞后于 `IsProportionalTimelineTimer`。

5. **L1 人类真实操作测试矩阵**：
   - `TestSciBlockE_Thermocycler_PresetsAndAnnealDrag`：切换 `常规 PCR → SYBR qPCR → Touchdown`，拖拽退火 `AxisHandle` 从 `60°C → 58.5°C` 并松手，断言 `TotalSec`（含 `RampSec`）实时重算、无丢焦且无损写回 `.md`。
   - `TestSciBlockE_Thermocycler_LidTempAndOpticalGuard`：将热盖改为 `90°C`（低于 `95°C+2°C`）断言 UI 立即渲染中文警告/阻断且预检拒启 Run；填写豁免理由后放行；将热盖改为 `130°C` 断言永久硬阻断；取消 qPCR 唯一 `PlateRead` 断言显示缺采光提醒。
   - `TestSciBlockE_Thermocycler_StageEditAndRunTimer`：新增/删除步骤、修改循环数与 `4°C ∞`，启动 Run 驱动全局计时器（`XC-2026-002`），录入不同于计划的 `ActualSec` 与 `ActualLidTempC` 断言偏差 `Δ` 准确写入 Run 复盘。

---

### 3.2 `workflow_dag` — 多分支并行实验流程拓扑（`subflow@1`）

1. **真实源码全链路位置**：
   - **后端模型与校验**：`AsterCore/asterdoc/workflow_dag.go:9-263`（`DAGNode` / `WorkflowDAGModel` / `EvaluateWorkflowDAG:96-198` Kahn 拓扑排序与关键路径 / `ToBlockMap:201` / `ParseWorkflowDAGFromSubflow:235`）
   - **UI 组件**：`AsterCore/vizui/workflow_dag_block.go:15-184`（`WorkflowDAGState` / `RenderWorkflowDAGBlock:38` / `RenderWorkflowDAGContent:56`）
   - **组件目录**：`AsterCore/vizui/component_browser.go:72,483-491`
   - **编辑器接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_ops.go:4094-4097` → `wave5_editors.go:82-115`
   - **Run 执行态**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave5_run_lifecycle.go:16,29,84-99,152-166,273-285,383-433` + `run_lifecycle.go:532,1652-1654` + `AsterLab/prototypes/mygo-run/wave5_run_lifecycle_ui.go:64-92`

2. **完整字段与操作清单**：
   - **顶层字段**：`ID`、`Title`、`Collapsed`、`Nodes[]`。
   - **节点 `DAGNode`**：`ID`、`Title`、`NodeKind`（`start` 起点 / `fork` 分流 / `branch` 分支 / `join` 汇合 / `terminal` 终点）、`BranchID`（并行分支显示名，如 `分支 A`）、`ParentIDs[]`（前置依赖节点 ID 列表）、`DurationMin`（预计耗时 min）、`TransferRef`（显式关联的 1→N 分装模块 ID）、`Status`（`pending` 待执行 / `active` 进行中 / `done` 已完成 / `skipped` 已跳过）。
   - **完整交互操作（补齐后）**：Design 态查看 2D 矢量拓扑（自动标出关键路径节点与边）、新增/删除节点、内联编辑节点标题/类型/分支名/耗时、通过多选下拉勾选前置依赖（实时环路预检）、绑定文档内已存在的分装模块 `TransferRef`、右键「导出为 Mermaid 只读视图（`XC-2026-007`）」；Run 态按拓扑序勾选完成或显式标记「跳过分支」，系统强制阻止未完前置就抢跑、或子节点已完时误撤销父节点。

3. **后端科学铁律守卫**：
   - **有向环路硬阻断**：`EvaluateWorkflowDAG` (`workflow_dag.go:135-196`) 完整检测自环 (`self_cycle`)、一般有向环 (`dag_cycle_detected`)、悬空前置 (`missing_parent`)、重复节点 ID (`duplicate_node_id`)、空图 (`empty_dag`)，全部 `Blocking: true`，在 `validateWave5RunPreflight` (`wave5_run_lifecycle.go:92-97`) 硬阻断启动 Run。
   - **跨模块引用存在性**：`wave5_run_lifecycle.go:87-91` 预检验证每个非空 `TransferRef` 必须指向文档中真实存在的模块 ID，绝不静默忽略悬空引用。
   - **关键路径计算**：基于 DAG 最长加权路径精确计算 `CriticalPathMin`（`earliestEnd[cur] = max(earliestEnd[parent]) + DurationMin`），反映并行分支合并后的真实最短总历时，绝不把并行分支时长简单相加。
   - **Run 态双向前置顺序锁**：`ToggleRunDAGNode` (`wave5_run_lifecycle.go:406-425`) 既阻止前置未完成时完成当前节点，又阻止下游子节点已完成时撤销前置父节点；`ValidateWave5OpCompletion` (`281-285`) 要求所有节点为 `done` 或 `skipped`。

4. **当前源码实查缺口**：
   - `vizui/workflow_dag_block.go:80,143,149,156,158-160` 严重违反铁律 1：直接展示 `n-split → n-branch-wb`、`FORK/BRANCH/JOIN`、`前置 n-split`、`pending/done`、`完成节点 n-split`；`wave5_run_lifecycle_ui.go:82` 副标题直接传入 `node.ID`；
   - `vizui/workflow_dag_block.go:106,114` 检查 `n.Status == "running" || n.Status == "in_progress"`，与模型权威值 `"active"` (`workflow_dag.go:17`) 不匹配；
   - Design 态完全缺乏增/删/改节点、连边、时长、分装引用的编辑 UI，仅能切换 `done/pending`（且 Design 态切换绕过前置依赖校验，混淆设计与执行态）；
   - 仅以一维 `StepRail` 展示，无 2D Fork/Join 分叉汇合图形与关键路径视觉标注；
   - Run UI (`wave5_run_lifecycle_ui.go:70-92`) 缺失将某分支标记为 `skipped` 的操作出口（尽管后端 `ValidateWave5OpCompletion` 已支持）；
   - 尚未提供 `ExportWorkflowDAGToMermaid()` 单向只读导出接口（详见 [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md)）。

5. **L1 人类真实操作测试矩阵**：
   - `TestSciBlockE_WorkflowDAG_AddEditAndCycleBlock`：新增节点并设置前置依赖形成 `A→B→C→A` 环路，断言 UI 立即显示中文环路硬阻断提示、高亮成环节点且 Run 预检拒绝启动；拆环后立刻恢复 `拓扑无环` 并正确更新 `CriticalPathMin`。
   - `TestSciBlockE_WorkflowDAG_ZeroRawIDsAndChineseLabels`：渲染默认 4 节点 DAG，断言界面文本树零 `FORK`/`BRANCH`/`JOIN`/`pending`/`done`/`n-split`/`n-branch-wb` 泄漏（前置依赖全部反解为人类可读节点标题）。
   - `TestSciBlockE_WorkflowDAG_RunOrderLockAndSkip`：Run 态尝试越过分流节点直接勾选汇合节点被拒；依次完成分流 → 分支 A → 跳过分支 B → 完成汇合，再尝试撤销分流节点被拒。

---

### 3.3 `qc_gate` — 实验质控决策树（`checklist@1`）

1. **真实源码全链路位置**：
   - **后端模型与校验**：`AsterCore/asterdoc/qc_gate.go:9-191`（`QCGateRule` / `QCGateModel` / `EvaluateQCGates:95-117` / `ToBlockMap:120` / `ParseQCGatesFromChecklist:158`）
   - **UI 组件**：`AsterCore/vizui/qc_gate_block.go:15-186`（`QCGateState` / `RenderQCGateBlock:38` / `RenderQCGateContent:56`）
   - **组件目录**：`AsterCore/vizui/component_browser.go:74,502-510`
   - **编辑器接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_ops.go:59-62` → `wave5_editors.go:152-185`
   - **Run 执行态**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave5_run_lifecycle.go:18,31,35-36,100-111,184-198,304-317,499-592` + `run_lifecycle.go:535,562,641,1655-1657` + `AsterLab/prototypes/mygo-run/wave5_run_lifecycle_ui.go:125-179`

2. **完整字段与操作清单**：
   - **顶层字段**：`ID`、`Title`、`Gates[]`。
   - **规则 `QCGateRule`**：`ID`、`Label`（门控名）、`Condition`（判定阈值条件表达式，如 `A260/A280 ∈ [1.8, 2.1] 且 RIN >= 7.0`）、`PassAction`（放行动作）、`FailAction`（失败止损/补救动作）、`AbortOnFail`（失败是否触发下游硬终止）、`DependentOperationIDs[]`（受本门控锁定的下游操作/模块 ID）、`Outcome`（`pending` 待判定 / `pass` 通过 / `fail` 未通过）、`Note`（判定依据实测值/备注）。
   - **完整交互操作（补齐后）**：Design 态新增/删除/排序门控规则、内联编辑标题/条件/通过动作/失败动作、切换「失败阻断下游」开关、通过文档操作下拉选择器勾选 `DependentOperationIDs`（界面显示操作中文标题而非 ID）；Run 态针对每条门控填写实测依据 `Note` 后点击「放行通过 / 判定失败 / 重置待判」，触发 `AbortOnFail` 时清晰展示被锁定下游列表并提供「记录补救后重测」或「止损终止本次 Run」。

3. **后端科学铁律守卫**：
   - **显式作用域隔离阻断**：`RecordRunQCGateOutcome` (`wave5_run_lifecycle.go:535-575`) 严格按每条门控独立的 `BlockingGateReasons[opID:gateID]` 映射向下游 `DependentOperationIDs` 施加/解除 `RunOpBlocked`（绝不按数组顺序盲锁，也不因 A 门控解锁而误解 B 门控施加的锁）。
   - **止损偏差审计与完工拦阻**：触发 `fail && AbortOnFail` 强制写入 `qc_abort` Run 偏差记录 (`wave5_run_lifecycle.go:577`)；`ValidateWave5OpCompletion` (`308-317`) 禁止存在 `HasAbortTriggered` 或任何 `pending` 未判定门控时将操作标为完成。
   - **预检引用完整性**：`validateWave5RunPreflight` (`wave5_run_lifecycle.go:100-111`) 校验所有 `DependentOperationIDs` 均在文档模块中真实存在。

4. **当前源码实查缺口**：
   - `vizui/qc_gate_block.go:82,110,112,163,166,170` 违反铁律 1：暴露 `ABORT`、`g.ID`（`判定通过 qc-rna-purity`）、原始 `DependentOperationIDs` 内部编号，且 `IF 条件` / `PASS →` / `ELSE →` 混用英文关键字；
   - Design 态**零门控编辑 UI**：无法添加/删除规则，无法编辑 `Condition`/`PassAction`/`FailAction`，无法配置 `AbortOnFail` 与 `DependentOperationIDs`；
   - `DefaultQCGateModel()` (`qc_gate.go:73-80`) 的 `DependentOperationIDs` 为空，Run 态点击失败触发 `AbortOnFail` 后下游 **0 个操作被锁定**（见 `D-005E-2`）；
   - `wave5_run_lifecycle_ui.go:158,168` 硬编码判定备注 `"质控放行"` / `"未达 QC 阈值"`，无实测备注输入框，且 Run 态无「重置待判/补救重测」与「止损终止 Run」联动出口。

5. **L1 人类真实操作测试矩阵**：
   - `TestSciBlockE_QCGate_AuthoringAndDepPicker`：Design 态新建门控、编辑条件与失败动作、勾选绑定下游 2 个操作，断言界面显示下游中文名而非 ID、`.md` 写回保留 `dependent_op_ids`。
   - `TestSciBlockE_QCGate_MultiGateIsolatedBlocking`：Run 态两条门控 A、B 同时绑定下游操作 X；A 失败 → X 锁定；B 失败 → X 保留双原因；A 重测通过 → X 仍因 B 保持锁定；B 通过 → X 自动恢复 `Pending`。
   - `TestSciBlockE_QCGate_ZeroRawIDsAndAbortExit`：验证渲染文本零 `ABORT` / `qc-rna-purity` / 原始模块 ID 泄漏；未完成判定或止损触发时拒绝 `CompleteRun`。

---

### 3.4 `schedule_calendar` — 跨天纵向实验日程表（`timer@1`）

> **边界声明**：本块与主日历（[`FS-2026-007`](FS-2026-007-calendar-three-views.md)）之间的「静态模板快照 vs 绝对日期锚定双向同步、冲突仲裁与外部写回」由横切 RFC [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) 统一权威定义，本节仅规范组件自身数据模型、UI 收敛与 Run 态行为，**不重复定义跨表面同步协议**。

1. **真实源码全链路位置**：
   - **后端模型与顺延引擎**：`AsterCore/asterdoc/schedule_calendar.go:10-289`（`ScheduleEvent` / `ScheduleCalendarModel` / `ShiftEventDay:88-142` / `EvaluateScheduleCalendar:145-184` / `ToBlockMap:187` / `ParseScheduleCalendarFromTimer:240`）
   - **日历与时间线投影**：`AsterCore/asterdoc/schedule.go:243,858-935` + `AsterLab/prototypes/mygo-run/internal/asterdoc/timeline_solver.go:171-218`
   - **UI 组件（存在双实现分裂！）**：
     - 权威库（已过时）：`AsterCore/vizui/schedule_calendar_block.go:14-156`
     - 编辑器重复实现：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave5_editors.go:187-378`（`renderScheduleCalendarUI:219-347`）
   - **组件目录**：`AsterCore/vizui/component_browser.go:75,511-520`
   - **编辑器接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_ops.go:2303-2306` → `wave5_editors.go:349-378`
   - **Run 执行态**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave5_run_lifecycle.go:19,32-33,37,112-122,200-215,318-335,595-640` + `run_lifecycle.go:1644-1646,1903` + `AsterLab/prototypes/mygo-run/wave5_run_lifecycle_ui.go:181-221`

2. **完整字段与操作清单**：
   - **顶层字段**：`ID`、`Title`、`Anchor`（如 `D0`）、`AnchorDate`（可选 `YYYY-MM-DD`，遵循 `XC-2026-006`）、`TotalDays`、`Events[]`、`ShiftLog[]`（顺延审计记录）。
   - **事件 `ScheduleEvent`**：`ID`、`Name`、`DayOffset`（相对锚点天差，按 `D-005E-4` 支持负基线日）、`TimeOfDay`（`HH:MM`）、`DurationMin`、`RecurrenceDays`（如 `2` 表示 Q2D 隔日重复）、`EventKind`（`dosing` 给药 / `sampling` 采样 / `imaging` 成像 / `endpoint` 终点取材 / `wait` 等待 / `incubation` 孵育）、`Action`（`active` 人工操作 / `wait` 等待）、`DependsOn`（上游事件 ID）、`CascadeDownstream`（上游顺延时是否联动顺延）、`Status`（`planned` 待执行 / `done` 已完成 / `shifted` 已顺延 / `skipped` 已跳过）。
   - **完整交互操作（补齐后）**：统一收敛进 `AsterCore/vizui/schedule_calendar_block.go` — 支持新增/删除事件、内联编辑事件名/天偏移/时刻/时长/重复周期/类型/是否联动顺延/前置事件下拉（显示事件中文名而非 ID）；每行保留紧凑 `-1d` / `+1d` 联动顺延按钮（附联动项数轻提示与原子 Undo）；Run 态保留 `PlannedSchedule` 只读基线对比（显示 `原 D7 → 现 D8 (+1d)`），支持 `-1d`/`+1d` 填因顺延、勾选完成/撤销完成、标记跳过。

3. **后端科学铁律守卫**：
   - **依赖时序守卫**：`EvaluateScheduleCalendar` (`schedule_calendar.go:173-182`) 检测 `ev.DayOffset < parent.DayOffset` 报 `dependency_inversion` 硬阻断 Run 预检 (`wave5_run_lifecycle.go:113-122`)。
   - **确定性级联顺延**：`ShiftEventDay` (`schedule_calendar.go:88-142`) 按 BFS 传递顺延全部 `CascadeDownstream == true` 的下游节点，绝不遗漏二级/三级依赖；Run 态 `ShiftRunScheduleEvent` (`wave5_run_lifecycle.go:595-618`) 严禁修改冻结的 `PlannedSchedule`，并强制写入 `schedule_shift` 偏差审计。
   - **等待不计人工操作**：`schedule.go:911-919` 与 `timeline_solver.go:196-207` 明确将 `action=wait` / `event_kind=wait|incubation` 投影为 `ActionWait`、`HandsOnSec = 0`。

4. **当前源码实查缺口（含 `wave5_editors.go:219` 根因专题核查）**：
   - **为何 `wave5_editors.go:219` 重复渲染 `ScheduleCalendar` 而未用 `vizui`**：核对两份源码可见，最初 `AsterCore/vizui/schedule_calendar_block.go` 在 `:123` 写了 `"依赖 " + ev.DependsOn`、`:132` 直传英文 `ev.Status`、`:134,138` 按钮文案拼入 `ev.ID`（`ev-d0 顺延+1d`）；后续修复生物膜 UX 问题（见 `biofilm_ux_fixes_test.go:109`）时，开发者没有将修复提交到 `AsterCore/vizui`，而是直接在 `AsterLab/.../wave5_editors.go:187-347` 重写了整套 `renderScheduleCalendarUI` + `schedulePhaseStatusLabel` + `resolveSchedulePredecessorName`，导致：**① `AsterCore/vizui` 成为腐烂死分支；② Run 态 `wave5_run_lifecycle_ui.go:186` 仍在调用 `vizui.RenderScheduleCalendarContent`，英文 `planned/shifted` 与内部 `ev-d0` 漏洞在 Run 态继续暴露；③ 违反铁律 4 单一权威内核**。本 RFC 强制将 `wave5_editors.go:187-347` 的全部中文化/名称反解/紧凑按钮回迁至 `AsterCore/vizui/schedule_calendar_block.go` 并删除 `wave5_editors.go` 重复副本！
   - **`RecurrenceDays` 边界分裂**：`AsterCore/asterdoc/schedule.go:872` 用 `d <= cal.TotalDays`，`AsterLab/.../timeline_solver.go:185` 用 `d < cal.TotalDays`，必须统一收敛为 `<= cal.TotalDays`（单一公式）；
   - **`ShiftLog` 序列化丢失**：`schedule_calendar.go:187-237` 的 `ToBlockMap` 未写入 `shift_log`，`ParseScheduleCalendarFromTimer` (`240-288`) 亦未读取；
   - **`ShiftEventDay` 硬钳位 `0`**（`114-116`）不支持 `D-1` 预适应且可能引发隐性依赖重叠；
   - **Design 态无事件增删改表单；Run 态 (`wave5_run_lifecycle_ui.go:201,210`) 副标题暴露 `event.ID`、只有 `+1d` 缺 `-1d` 与顺延原因输入**。

5. **L1 人类真实操作测试矩阵**：
   - `TestSciBlockE_ScheduleCalendar_UnifiedVizUIZeroRawEnums`：Design 与 Run 共用 `vizui.RenderScheduleCalendarContent`，断言零 `planned`/`shifted`/`done`/`ev-d0` 泄漏，前置均显示中文事件名。
   - `TestSciBlockE_ScheduleCalendar_CascadeShiftAndPersistLog`：对 `D3` 点击 `+1d`，断言 `D7→D8`、`D14→D15`、`TotalDays=15`、`ShiftLog` 落盘纯 `.md` 后重载无损保留；`Ctrl+Z` 一步回滚。
   - `TestSciBlockE_ScheduleCalendar_RecurrenceParityCoreVsSolver`：设 `TotalDays=14`、`D0` 每 `Q2D` 重复，断言 `AsterCore/asterdoc.ProjectSchedule` 与 `timeline_solver` 产出的日程节点天数集合 100% 相同（均含 `D14`）。

---

### 3.5 `proportional_timeline` — 比例时间线（`timer@1`）

> **边界声明**：本组件 Run 态多路活跃计时器跨标签页常驻、1Hz 零写盘时钟、到点轻提示与底栏多路计时坞由横切 RFC [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) 统一规范，本节聚焦组件自身模型、视觉画布、设计与 Run 交互契约。

1. **真实源码全链路位置**：
   - **后端模型与度量引擎**：`AsterCore/asterdoc/timeline.go:12-556`（`TimelineInterval` / `ProportionalTimelineModel` / `IntervalHasNightWorkWarning:53-82` / `IsProportionalTimelineTimer:117` / `RecoverLiveElapsedSec:139` / `ParseProportionalTimelineFromTimer:182` / `SerializeProportionalTimelineToTimer:240` / `BuildProportionalTimelineFromDoc:320` / `ComputeTimelineMetrics:384-537`）
   - **UI 组件**：`AsterCore/vizui/projection_timeline.go:17-594`（`ProportionalTimelineState` / `AddInterval:63` / `AdjustDuration:85` / `ToggleActionKind:106` / `TriggerRunAction:118` / `RenderProportionalTimelineBlock:165` / `RenderProportionalTimelineContent:183` / `renderProportionalTimelineCanvas:387-593`）
   - **组件目录**：`AsterCore/vizui/component_browser.go:53,459-467`
   - **编辑器接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_ops.go:2295-2298` → `wave3_editors.go:300-355`
   - **Run 执行态**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave3_run_lifecycle.go:14-32,53-108,168-402,727-780` + `run_lifecycle.go:1647-1649` + `AsterLab/prototypes/mygo-run/wave3_run_lifecycle_ui.go:29-126`

2. **完整字段与操作清单**：
   - **顶层字段**：`Title`、`BaseStartRFC333`（基准起始时刻）、`Intervals[]`；派生字段 `Lanes[]`、`TotalSpanMin`、`HandsOnMin`、`WaitMin`、`ActualTotalMin`、`HasOvertime`、`NightWarningCount`、`CrossDayMarks[]`、`Diagnostics[]`。
   - **区间 `TimelineInterval`**：`ID`、`Label`、`Lane`（并行泳道名）、`ActionKind`（`hands_on` 人工操作 / `wait` 等待）、`OffsetMin`、`DurationMin`、`WindowMinMin` / `WindowMaxMin`（允许时间窗上下限）、运行态 `Status / StartedAt / CompletedAt / ActualMin / AccumulatedSec / Note`。
   - **完整交互操作（补齐后）**：4 级密度自适应（`micro / small / medium / large`）；Design 态新增/删除区间、内联编辑名称/泳道/起始偏移/计划时长/时间窗上下限/基准时刻、一键切换「人工操作 / 等待」、`-15m/+15m` 联动后移同泳道后续区间；Run 态单区间「开始计时 / 暂停 / 完成 / 补录实测时长（`record_actual`）」，实测条与计划条双轨对比，超窗标红、低于下限标黄。

3. **后端科学铁律守卫**：
   - **严禁把等待/孵育算成人工操作（铁律 3）**：`ComputeTimelineMetrics` (`timeline.go:442-446`) 严格分账 `WaitMin` vs `HandsOnMin`；`IntervalHasNightWorkWarning` (`timeline.go:53-56`) 对 `actionKind == "wait"` 恒返回 `false`（4°C 过夜孵育绝不误报夜间操作警示）；Run 暂停时 `pauseRunWave3TimerPhases` (`wave3_run_lifecycle.go:743-747`) 仅暂停 `hands_on`，物理 `wait` 持续走真实壁钟！
   - **严禁跨天盲目拼接计时器（铁律 3）**：新增 `TIME-CROSSDAY-HANDSON-SPLICE` 诊断守卫——当两个 `hands_on` 区间在无显式跨天等待或无日锚点间隔情况下跨越午夜 `00:00` 首尾紧邻拼接时，明确告警并禁止自动串联启动次日计时器。
   - **极短步骤防淹没与壁钟崩溃恢复**：`WidthFrac < 0.09` 自动置 `NeedsExternalLabel = true` 引出外部引线标注（防 12h 孵育吞掉 5min 上样标签）；`RecoverLiveElapsedSec` (`timeline.go:139-155`) 基于 `StartedAt` RFC3339 壁钟时间戳，进程重启或跨夜休眠无损恢复精准耗时。
   - **多时间线模块零静默回退**：修正 `BuildProportionalTimelineFromDoc` (`timeline.go:324-328`)，新增 `BuildProportionalTimelinesFromDoc(doc, now) []ProportionalTimelineModel` 与按 `moduleID` 显式查找，不再静默忽略第 2 个时间线块。

4. **当前源码实查缺口**：
   - **权威词汇违规**：`vizui/projection_timeline.go:231,258,273` 写 `"手操作"`（应统一为 `"人工操作"`）；`wave3_run_lifecycle_ui.go:108` 写 `"孵育超时提醒"`（应统一为 `"等待超时提醒"` / `"超时提醒"`）；`projection_timeline.go:206` 在 `DebugMode` 暴露 `"SC-21"`；
   - **视觉与数据失真**：`projection_timeline.go:316` 运行态圆环硬编码 `WithStatusProgress(0.65)` 而未用 `float32(LiveElapsedSec) / float32(DurationMin*60)`；
   - **编辑与补录缺失**：Design 态无法改区间标题/泳道/删除区间/设时间窗/设 `BaseStartRFC333`；Run 态无 `record_actual` 手动录入 UI；
   - **总线断连与缓存漏键**：`wave3_run_lifecycle_ui.go:64` 每次重绘重建 `ProportionalTimelineState` 且未订阅 [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) 1Hz 时钟；`wave3_editors.go:304` 的 `sig` 漏掉 `data["started_at"]`。

5. **L1 人类真实操作测试矩阵**：
   - `TestSciBlockE_Timeline_WaitNeverCountsAsHandsOnOrNightWarn`：构造「21:30 人工加样 15 min + 过夜等待 12 h + 次日 09:45 人工收样 20 min」，断言 `HandsOnMin == 35`、`WaitMin == 720`、`NightWarningCount == 0`、`len(CrossDayMarks) == 1`。
   - `TestSciBlockE_Timeline_CrossDayHandsOnSpliceGuard`：构造 23:40 `hands_on` 30 min 紧接 00:10 `hands_on` 20 min，断言产出 `TIME-CROSSDAY-HANDSON-SPLICE` 诊断且 Run 态不会自动串联次日计时。
   - `TestSciBlockE_Timeline_RunPauseKeepsWaitWallClockAndManualActual`：并行启动 1 路 `hands_on` 与 1 路 `wait`，暂停 Run 30 min 后恢复，断言 `hands_on` 暂停而 `wait` 真实增长 30 min；通过 UI `record_actual` 补录超窗实测值断言触发 `TIME-OVERTIME` 偏差与 `XC-2026-002` 底栏同步。

---

### 3.6 `multilayer_stack` — 多层结构截面规划（`data_table@1`）

1. **真实源码全链路位置**：
   - **后端模型与校验**：`AsterCore/asterdoc/wave6_structures.go:9-140`（`StackLayer` / `MultilayerStackModel` / `MultilayerStackEval` / `IsMultilayerStackModule:36` / `BlankMultilayerStackModel:46` / `EvaluateMultilayerStack:58-74` / `ToBlockMap:76` / `ParseMultilayerStack:112`）
   - **UI 组件**：`AsterCore/vizui/wave6_blocks.go:646-734`（`MultilayerStackState` / `RenderMultilayerStackBlock:654` / `RenderMultilayerStackContent:661`）
   - **组件目录**：`AsterCore/vizui/component_browser.go:90,590-602`
   - **编辑器接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_tables.go:3262-3265` → `wave6_editors.go:339-369`（含 `wave6Caches:70-94`）
   - **Run 执行态**：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_run_lifecycle.go:22,39,74-81,156-162,250-257,391-404` + `run_lifecycle.go:1680` + `AsterLab/prototypes/mygo-run/wave6_run_lifecycle_ui.go:251-276`

2. **完整字段与操作清单**：
   - **顶层字段**：`ID`、`Title`、`StackMode`（`coating` 涂层堆叠 / `tissue` 组织切片 / `gradient` 浓度梯度层）、`MaxFunctionalSumUM`（功能层总厚上限 `µm`）、`Layers[]`（自表层至底层的有序层列表）。
   - **单层 `StackLayer`**：`ID`、`Name`、`Material`（材料/组分）、`IsSubstrate`（是否为刚性基底层，不计入功能层总厚）、`PlannedThicknessUM`（计划厚度 `µm`）、`ActualThicknessUM`（Run 态实测厚度 `µm`）、`Confirmed`（Run 态是否确认）、`ConfirmMode`（新增：`measured` 实测确认 / `as_planned` 按计划确认）。
   - **完整交互操作（补齐后）**：Design 态切换 `StackMode`（涂层 / 组织 / 梯度）、修改 `MaxFunctionalSumUM`、新增/删除/上下移动层、内联编辑每层名称/材料/计划厚度（`µm`）/切换「基底层」标识，上方实时渲染**纵向分层比例截面图**（带 µm 标尺与基底斜线纹理）；Run 态逐层录入 `ActualThicknessUM`（实时算 `Δ = 实测 - 计划` 与实测功能层总厚校验）或显式按 `D-005E-5` 点击「按计划确认」。

3. **后端科学铁律守卫**：
   - **功能层 vs 基底层严格隔离**：`EvaluateMultilayerStack` (`wave6_structures.go:58-74`) 仅累加 `!l.IsSubstrate` 的功能层厚度并与 `MaxFunctionalSumUM` 对比；超限触发 `ExceedsConstraint = true` 并在 `validateWave6RunPreflight` (`wave6_run_lifecycle.go:74-81`) 硬阻断 Run 启动。
   - **新增物理正值与实测约束守卫**：补齐 `PlannedThicknessUM <= 0` 与 `ActualThicknessUM < 0` 校验阻断；Run 态当实测功能层总厚超出 `MaxFunctionalSumUM` 时立即发出超限警示并写入 Run 偏差审计。
   - **禁止静默伪造实测值**：撤销 `wave6_run_lifecycle.go:401-403` 自动将 `PlannedThicknessUM` 覆盖进 `ActualThicknessUM` 的静默赋值，显式区分 `ConfirmMode = "measured"` vs `"as_planned"`。

4. **当前源码实查缺口**：
   - `vizui/wave6_blocks.go:661-734` **零编辑 UI**，`wave6_editors.go:359` 的 `st.OnChange` 成为死代码；
   - `wave6_structures.go:58-74` 漏校验 `PlannedThicknessUM <= 0` / `ActualThicknessUM < 0` 及 Run 态实测总厚超限；
   - `wave6_run_lifecycle.go:401-403` 与 `wave6_run_lifecycle_ui.go:255-276` 缺少逐层实测输入，点击「确认多层实测厚度」直接用计划值伪造实测值；
   - `vizui/wave6_blocks.go:711` 仅画 8px 横条 `RatioBar`，无法直观表达多层垂直堆叠物理结构；
   - `wave6_editors.go:70-94` 全局 `wave6Caches` 缺卸载清理，导致 `*View` 泄漏。

5. **L1 人类真实操作测试矩阵**：
   - `TestSciBlockE_MultilayerStack_AuthoringAndThicknessBlock`：Design 态在 `MaxFunctionalSumUM = 500 µm` 下添加 `1000 µm` 基底层（不触发超限）+ `300 µm` + `250 µm` 两功能层（总计 `550 µm > 500 µm`），断言立即红标超限并阻断 Run 启动；改回 `150 µm` 后放行。
   - `TestSciBlockE_MultilayerStack_NegativeRejectedAndRunActualDelta`：输入 `-10 µm` 断言被阻断；Run 态逐层录入 `ActualThicknessUM` 断言计算精确 `Δ` 且 `as_planned` 模式绝不伪装成 `measured`。
   - `TestSciBlockE_MultilayerStack_ViewDisposeCleansWave6Cache`：创建并销毁 `View` 后断言 `wave6Caches` 中对应条目已清除。

---

### 3.7 `conceptual_schematic` — 自由概念示意图（`figure@1`）

> **边界声明**：本组件与原生 Mermaid（[`FS-2026-003`](FS-2026-003-mermaid-native-engine.md)）、可执行 `workflow_dag`/`qc_gate`、定量 `quantitative_canvas`（[`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)）的四象限边界、非定量隔离防火墙与 `SanitizeSVG` 完整安全白名单协议由横切 RFC [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) 权威定义。

1. **真实源码全链路位置**：
   - **后端模型与印记**：`AsterCore/asterdoc/wave6_structures.go:279-325`（`SchematicFigureModel` / `SchematicNonQuantitativeBanner:287` / `IsSchematicFigure:289-297` / `BlankSchematicFigureModel:299` / `ToBlockMap:308-325`）
   - **UI 组件（严重残缺占位！）**：`AsterCore/vizui/wave6_blocks.go:796-812`（`SchematicFigureState` / `RenderSchematicFigureBlock:801-812`）
   - **组件目录**：`AsterCore/vizui/component_browser.go:92,609-617`
   - **编辑器接线**：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_figure.go:170-173` → `wave6_editors.go:403-414`（截胡后直接丢弃 `widget_figure.go:175-1203` 已有的 SVG 渲染/灯箱/编辑能力！）
   - **Run 执行态**：**刻意不生成可执行/阻塞 `RunOperationRecord`**（验证 `wave6_run_lifecycle.go:14-24` 无 `Wave6Schematic` 枚举 — 符合非定量只读参考原则）。

2. **完整字段与操作清单**：
   - **核心字段**：`ID`、`Title`、`Role`（新增显式值 `"conceptual_schematic"`）、`NonQuantitative`（固定 `true`）、`Caption`（强制包含非定量印记）、`SVG`（经 `SanitizeSVG` 净化后的纯安全矢量源码）、`MaxHeight`（默认 `220`）。
   - **完整交互操作（补齐后）**：Design 态渲染净化后的真实矢量 SVG 画布（支持深/浅主题 `currentColor` 自适应与 CJK-safe 文本绘制 `paintSVGLabels`）、顶部恒显克制中性「概念示意 · 非定量」角标、点击进入 1×–6× 无极矢量灯箱（复用 `widget_figure.go:787`）、折叠/弹窗编辑 SVG 源码与图注（支持从剪贴板粘贴/拖入 `.svg` 文件并实时跑 `SanitizeSVG` 提示被拦截危险元素）、右键「复制安全 SVG / 导出 PNG」；Run 态纯只读展示。

3. **后端科学铁律与安全守卫**：
   - **非定量事实源防火墙（[`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) §3）**：`ToBlockMap` 强制锁定 `role: "conceptual_schematic"`、`non_quantitative: true` 与 `SchematicNonQuantitativeBanner`；`SciGraph` 严禁从此块解析数值、浓度或统计结论；Run 态严禁作为实验实测证据。
   - **SVG 零脚本安全净化（[`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) §3.3）**：所有写入和渲染路径必须经过纯 Go `asterdoc.SanitizeSVG` 白名单净化——剥离 `<script>`、`on*` 事件、`<foreignObject>`、`javascript:`/`data:text/html`、外部 `http(s)/file` 引用与 `<!ENTITY>` XXE 攻击向量，限制体积 `≤ 512 KiB`、节点数 `≤ 2000`。
   - **显式 Schema 判据防误劫持**：`IsSchematicFigure` 优先判定 `role == "conceptual_schematic"` 或 `non_quantitative == true`；仅当无 `src` 实拍图片路径且旧文档 `caption` 含 `SchematicNonQuantitativeBanner` 时走兼容分支，绝不误劫持带实拍图的普通 `figure@1`。

4. **当前源码实查缺口（专题核查 `wave6_editors.go:403` 与 SVG 渲染）**：
   - **为何 `wave6_editors.go:403` 只读且不显示图**：`renderSchematicFigure` (`wave6_editors.go:403-414`) 未传入 `editableDesign`、`OnChange`、`cachedSVG` 或灯箱回调，直接构造一个无 Signal 无回调的 `vizui.SchematicFigureState` 交给 `vizui.RenderSchematicFigureBlock` (`wave6_blocks.go:801-812`)；而 `RenderSchematicFigureBlock` 本身只写了 10 行代码（1 个 `ui.Row` 放图标+标题+徽章），**完全没有调用 `ui.ParseSVG` 或绘制任何图形**！与此同时，紧邻的 `widget_figure.go:1048-1203` 已经具备 `drawFigureCanvasInteractive` + `GlobalSVGCache` + `ui.ParseSVG` + CJK `paintSVGLabels` + 灯箱 + 桌面/移动端 SVG 源码编辑器——只因 `widget_figure.go:170` 提前 `return` 而全部被绕过！
   - **当前 SVG 渲染安全盲区**：`widget_figure.go:1195-1202` 的 `cachedSVG` 仅剥离 `<text>` 后直接喂给 `ui.ParseSVG`，保存至 `.md`（`widget_figure.go:262,572,969`）与 `wave6_structures.go:313-316` 均**零安全过滤**，导出 HTML/SVG 或跨平台打开存在 XSS/XXE 隐患。

5. **L1 人类真实操作测试矩阵**：
   - `TestSciBlockE_Schematic_RendersSVGAndEditsInPlace`：插入 `conceptual_schematic` 断言首帧渲染非空矢量 SVG 画布 + 不可隐藏非定量印记；通过编辑器修改 `<svg>` 图形与标题，断言画布实时更新、灯箱放大 2× 正常、写回 `.md` 无损。
   - `TestSciBlockE_Schematic_SanitizeBlocksXSSAndXXE`：粘贴含 `<script>alert(1)</script>`、`onload="evil()"`、`<foreignObject>`、`href="javascript:..."`、`<!ENTITY xxe ...>` 的恶意 SVG，断言保存与渲染产物 100% 剥离全部危险节点并弹出克制中文安全轻提示。
   - `TestSciBlockE_Schematic_NormalPhotoWithSchematicCaptionNotHijacked`：含 `src: "./assets/rig.png"` 且 `caption: "Schematic of optical rig"` 的普通 `figure@1` 断言仍走正常图片渲染，不被误劫持。

---

## 4. 中环内核与前端八维完备契约

### 4.1 统一收敛接口（`AsterCore/asterdoc` & `AsterCore/vizui`）

```go
// AsterCore/asterdoc — 统一 timer@1 子类型权威分类（Design 与 Run 100% 共用，消灭顺序冲突）
type TimerSubKind string
const (
    TimerSubKindGeneric              TimerSubKind = "generic"
    TimerSubKindThermocycler         TimerSubKind = "thermocycler"
    TimerSubKindScheduleCalendar     TimerSubKind = "schedule_calendar"
    TimerSubKindProportionalTimeline TimerSubKind = "proportional_timeline"
)

// ClassifyTimerModule 按显式 schedule_window 优先，再按启发式兜底，全仓唯一判定入口
func ClassifyTimerModule(data map[string]any) TimerSubKind

// AsterCore/asterdoc — 统一安全 SVG 净化器（由 conceptual_schematic、figure@1 与导出共用，详见 XC-2026-007）
func SanitizeSVG(raw string) (clean string, stripped []string, err error)

// AsterCore/vizui — 统一中文状态与名称反解辅助（彻底清扫 wave5_editors.go 平行重复代码）
func ScheduleStatusChinese(raw string) (label string, tone string)
func DAGNodeKindChinese(raw string) (label string, tone string)
func DAGStatusChinese(raw string) (label string, tone string)
```

### 4.2 前端八维契约逐项签收

1. **① 数据与 `5+N` 有限状态机**：
   - `Ideal`：7 组件均以高密度几何图形 + 精简参数行呈现；
   - `Loading`：仅 SVG 首次解析/外部导入时局部占位，不抖动卡片高度；
   - `Partial`：缺省 `TimeOfDay`/`Material`/`BaseStartRFC333`/`TransferRef` 优雅显示 `—`，不报错不伪造；
   - `Empty-ZeroItems`（0 阶段 / 0 节点 / 0 门控 / 0 事件 / 0 层 / 占位 SVG）：展示克制引导与主按钮（如 `+ 添加阶段`、`+ 添加节点`、`粘贴或导入 SVG`）；
   - `Blocking-Guard`（环路 / 温度越界 / 厚度超限 / QC 止损 / 非法 SVG）：顶部单行语义警示条清晰指明出事节点与修复动作；
   - `Stale-Callback`：组件级独立 `RevSig` + `LastSelfHash` 自回声屏蔽（严格继承 [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md) §3.1），彻底隔离全局 `inlineBlocksRevSig`。
2. **② 交互、焦点、键盘、中文 IME 与手势仲裁**：
   - 所有数字/文本输入框采用本地草稿 `Signal` + `guardTextInputIME(...)`，组合态绝不触发写回或重算抢焦，不以 `fmt.Sprintf` 覆写输入中的 `"58."`；
   - `thermocycler` 退火 `AxisHandle` 拖拽、`workflow_dag` 2D 拓扑平移/点击、`conceptual_schematic` 灯箱缩放，其指针抢占与外层编辑器文本拖选严格遵守 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) 手势仲裁与 [`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md) §3.2 拖拽期零高度突变；
   - `Esc` 严格逐层关闭：源码/选择弹窗 → 取消当前 `AxisHandle` 拖拽并还原初值 → 退出当前卡片内输入框焦点至宿主文档。
3. **③ 防御式 MyGo 布局（4 视口 × 4 主题）**：
   - **`3.2K` / `1440px`**：`thermocycler` 左图（`Grow(3)`）右阶段列表（`Grow(2)`）双栏铺开；`workflow_dag` 2D 拓扑满宽；`multilayer_stack` 左纵向截面右层编辑表；
   - **`960px`（窄分屏）**：双栏卡片自动折为上下单栏；所有 `Label+Input`（如热盖 `°C`、循环数、厚度 `µm`、时间窗 `min`）封装为不可拆原子 `Row`（`NoShrink(true)`，遵守 `FS-2026-005` §3.3）；宽 DAG/时间线画布外包 `ScrollX` + 顶层 `Overflow(Clip)`；
   - **`402×874`（移动端）**：全部组件单列堆叠；Run 态核心动作按钮（放行/失败、开始/暂停/完成、顺延 `±1d`）触控热区 `≥ 44px`；SVG 源码编辑走全屏子页 `renderMobileSVGEditorPage`；
   - **4 套主题**：100% 使用 `theme.GetTokens(c.Theme())` 与 `FontFeatures("tnum")`，零 `ui.Hex` / 字面量字号；SVG 内部 `currentColor` 随浅/深/OLED 主题自动翻转对比度。
4. **④ 错误恢复与单步原子 Undo**：任意设计修改（切预设、改温度、增删节点、改门控、顺延 `±1d`、改层厚、改 SVG）均产生 1 步原子 `.md` 补丁，单次 `Ctrl+Z` 完整还原。
5. **⑤ 权威词汇与零工程黑话红线（全面清扫）**：
   - 彻底清零：`SC-18`/`SC-20`/`SC-21`/`SC-22`/`SC-23`/`SC-29`/`SC-33`（非开发者调试不可见）、`FORK`/`BRANCH`/`JOIN`/`ABORT`/`pending`/`planned`/`shifted`/`done`、`n-split`/`ev-d0`/`qc-rna-purity` 原始 ID 露出、`"手操作"`（统一为 `"人工操作"`）、`"孵育超时提醒"`（统一为 `"等待超时提醒"`）。
6. **⑥ 单真源、缓存与生命周期**：
   - 严禁在 `AsterLab/internal/asterdoc` 复制 `AsterCore/vizui` 的组件渲染逻辑；
   - 将 `wave6_editors.go:70-94` 的全局 `wave6Caches` 迁入 `*View` 实例字段（同 `vizThermocyclerStates` / `vizWorkflowDAGStates`），随 `View` 销毁自动 GC 回收，零内存泄漏；
   - 补齐 `wave3_editors.go:304` 缓存签名含 `started_at`，所有缓存对象按 `moduleID` 维护独立 `RevSig`。

### 4.3 横向兄弟组件清扫表（Horizontal Sibling Sweep）

| 兄弟文件 / 表面 | 需同步对齐的同类缺陷 | 状态 |
|---|---|---|
| `AsterLab/.../asterdoc/wave5_editors.go:187-347` | 删除平行 `renderScheduleCalendarUI`，回迁中文化逻辑至 `AsterCore/vizui/schedule_calendar_block.go` | `[ ]` 待实施 |
| `AsterCore/vizui/{workflow_dag_block.go, qc_gate_block.go, schedule_calendar_block.go}` | 全部清除原始英文枚举与内部 ID 暴露，统一反解中文标题与权威状态词 | `[ ]` 待实施 |
| `AsterCore/vizui/projection_timeline.go:206,231,258,273,316` | `"手操作"→"人工操作"`、去 `"SC-21"`、替换硬编码 `0.65` 为真实进度 | `[ ]` 待实施 |
| `AsterLab/.../wave3_run_lifecycle_ui.go:64,108` & `wave4_run_lifecycle_ui.go:128` | 去 `"孵育超时提醒"`、接入 [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) 1Hz 全局计时总线与实测补录 UI | `[ ]` 待实施 |
| `AsterLab/.../wave5_run_lifecycle_ui.go:82,201,210` | 清除副标题中的 `node.ID`/`event.ID`，补齐日程 `-1d`、DAG 跳过、QC 备注与止损出口 | `[ ]` 待实施 |
| `AsterLab/.../asterdoc/wave6_editors.go:70-94,403-414` | 消除全局 `wave6Caches` 内存泄漏；收敛 `renderSchematicFigure` 至净化 SVG 渲染/灯箱/编辑管线 | `[ ]` 待实施 |
| `AsterLab/.../asterdoc/timeline_solver.go:185` vs `AsterCore/asterdoc/schedule.go:872` | 统一 `RecurrenceDays` 闭区间 `d <= cal.TotalDays` 展开公式 | `[ ]` 待实施 |
| `AsterLab/.../asterdoc/widget_ops.go:2295-2306` vs `run_lifecycle.go:1641-1648` | 统一改调 `coreasterdoc.ClassifyTimerModule(data)` 消灭 Design/Run 分派顺序冲突 | `[ ]` 待实施 |

### 4.4 六轴组合交叉矩阵（Cross-Feature Interaction Matrix）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 插入/创建路径**（`+` / `/` / 右键 / `AsterNous` `edit`） | 7 组件插入后光标均落 `CloseLine + 1`，首帧即现交互卡片（零 YAML 闪现），`conceptual_schematic` 首帧即现 SVG 矢量图 | `TestSciBlockE_All7InsertRendersImmediately` |
| **2. × 跨块拖拽与内部手势**（`FS-2026-005` + `XC-2026-005`） | 跨 7 组件卡片拖选文本 0 次 60Hz 折叠震荡；拖拽 `thermocycler` 退火滑柄或缩放 `schematic` 灯箱不触发外层文档选区 | `TestSciBlockE_DragSelectAndGestureArbitration` |
| **3. × 块内表单回写 × IME × 自回声** | 在 7 组件任意输入框键入数字/小数点/中文 IME 0 次丢焦、0 次打断输入法；自身写回不触发兄弟块重建 | `TestSciBlockE_InPlaceEditIMEZeroFocusLoss` |
| **4. × `<step>` 嵌套与 BOF/EOF 边界** | 7 组件置于 `<step>` 首/尾行或文件 BOF/EOF 时，上下键导览正常、增删节点/层/步骤绝不破坏 `</step>` 闭合标签 | `TestSciBlockE_StepNestingAndFileBounds` |
| **5. × Undo/Redo × Run 态 × 跨表面投影** | Design 修改后 `Ctrl+Z` 原子回滚并同步更新右侧实时日程/主日历 (`XC-2026-006`)；Run 态修改（顺延/计时/止损/实测）仅落 Run JSON 且同步底栏计时坞 (`XC-2026-002`)，绝不污染原稿 | `TestSciBlockE_UndoRunAndCrossSurfaceSync` |
| **6. × 4 视口极端宽度 × 4 主题** | `3.2K / 1440 / 960 / 402` × 浅/暖/深/OLED 下所有 `Label+Input` 同行不拆散、宽时间线/DAG `ScrollX` 不溢卡、SVG `currentColor` 高对比清晰 | `TestSciBlockE_DefensiveLayout4Viewports` |

---

## 5. 端到端同步与原子 Undo

1. **纯 `.md` 单真源原子写回**：7 组件 Design 态编辑均序列化回标准 ```` ```asterlab ```` 块（经 [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md) 最小字节范围补丁写入 `v.Doc.Source`），合并进文档主 Undo 栈。连续拖拽退火温度 `AxisHandle` 时仅在 `OnPreview` 更新局部视图、在 `OnCommit` 产生 **1 条** Undo 记录。
2. **Run 态基线隔离与跨表面广播**：
   - `thermocycler` 与 `proportional_timeline` 在 Run 启动/暂停/完成阶段计时时向 [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) 广播 `GlobalTimerEntry`；
   - `schedule_calendar` 的 Design 修改与 Run 态顺延按 [`XC-2026-006`](XC-2026-006-embedded-block-vault-binding.md) 协议同步至主日历 (`FS-2026-007`) 与右侧实时日程 (`FS-2026-008`)；
   - `qc_gate` 的止损事件与 `workflow_dag` 的进度变更即时反映在 Run 顶栏进度与复盘偏差列表 (`FS-2026-009`)。

---

## 6. 分阶段里程碑与 Prototype 清单

- **Phase 0（Prototype 交付与决策拍板）**：交付覆盖 7 组件核心编辑态与 Run 态的交互 Prototype（重点演示：热循环全参数编辑+警告条、2D DAG 拓扑与关键路径、QC 门控编辑器与止损出口、统一 `vizui` 跨天日程、纵向多层截面与净化 SVG 示意图），确认 `D-005E-1 ~ D-005E-6`。
- **Phase 1（内核守卫与单真源收敛）**：落地 `ClassifyTimerModule`、`SanitizeSVG`、统一 `RecurrenceDays <= TotalDays`、`ShiftLog` 序列化、`thermocycler` 顶层元数据迁移与热盖豁免、`multilayer_stack` 正值校验与 `ConfirmMode`、`timeline` 跨天盲拼守卫与多块读取、`wave6Caches` 迁入 `*View`。
- **Phase 2（`AsterCore/vizui` 权威 UI 升级与编辑闭环）**：回迁并删除 `wave5_editors.go:219` 平行日程实现；清扫全部英文枚举/内部 ID；补齐 7 组件 Design 态表单与 2D DAG/纵向截面/净化 SVG 渲染；修复全部硬编码进度与词汇。
- **Phase 3（Run 态联动与内环验收）**：`thermocycler` / `proportional_timeline` 接入 [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) 计时总线与实测补录；补齐 `qc_gate` 止损出口与 `multilayer_stack` 逐层实测；跑通全量 L1 门禁与 L2 `@2x` 审验。

---

## 7. 内环：双层验收门禁（L1 + L2）

- [ ] **L1 · 7 组件全矩阵单测**：覆盖 §3.1–§3.7 全部 21 项人类操作与科学守卫测试 + §4.4 六轴组合矩阵测试，`go test -race ./...` 在 `AsterCore` 与 `AsterLab` 全绿。
- [ ] **L1 · 安全与 Fuzz 测试**：`FuzzSanitizeSVG` 10 万次零 panic、零 XSS/XXE 逃逸；`FuzzWorkflowDAG` / `FuzzThermocycler` 零 panic。
- [ ] **L1 · 静态与帧不变量门禁**：`python scripts/ci/check_ui_hygiene.py`（0 违规）、`python scripts/ci/check_mygo_vet.py`（0 违规）、`MYGO_CHECK_DAMAGE=1` 全绿、5 端编译通过。
- [ ] **L2 · 真实窗口 `@2x` 像素审验**：7 组件填写真实科研数据后在 `3.2K / 1440 / 960 / 402` × 4 主题下逐张核验（确认无英文枚举/内部 ID、`conceptual_schematic` SVG 清晰且非定量印记不可遮挡、多层纵向截面与 2D DAG 无裁切重叠）。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 全量源码审计 | `conceptual_schematic` 卡片只显示标题栏完全不画 SVG，且全仓无 SVG 安全净化 | `widget_figure.go:170` 截胡至 `wave6_editors.go:403` → `vizui/wave6_blocks.go:801` 仅画了 1 行标题占位；`cachedSVG` 未做安全白名单过滤 | 同步纳管普通 `figure@1` SVG 导入、导出与 [`XC-2026-007`](XC-2026-007-structured-diagram-vs-mermaid-boundary.md) | 待落 `TestSciBlockE_Schematic_*` + `FuzzSanitizeSVG` | 本 RFC §0.5 & §3.7 + `XC-2026-007` |
| 2026-12-29 / 全量源码审计 | `ScheduleCalendar` 在 `wave5_editors.go:219` 重复实现导致 Run 态与 `vizui` 继续泄漏 `planned`/`ev-d0`；`RecurrenceDays` `<=` vs `<` 分裂；`ShiftLog` 序列化丢失 | 修补 UI 时绕过 `AsterCore/vizui` 在 `AsterLab` 另起炉灶；双处重复写复发循环 | 同步清扫 `workflow_dag_block.go` / `qc_gate_block.go` / `wave5_run_lifecycle_ui.go` 同款英文枚举与内部 ID 暴露 | 待落 `TestSciBlockE_ScheduleCalendar_*` & `TestSciBlockE_WorkflowDAG_*` | 本 RFC §0.5 & §3.2–3.4 & §4.3 |
| 2026-12-29 / 全量源码审计 | `thermocycler` 热盖/采光警告隐身且 Run 态硬编码实测值；`multilayer_stack` 零编辑且静默用计划厚度冒充实测；`proportional_timeline` 残留 `"手操作"`/`"孵育"` 且未接计时总线 | `vizui` 仅渲染 `Blocking: true`；Wave 6 卡片只完成展示骨架未接表单；各波次 Run UI 未统一接入全局计时总线 | 同步清扫 `timer@1` Design/Run 分派顺序冲突与 `wave6Caches` 内存泄漏 | 待落 `TestSciBlockE_Thermocycler_*` / `MultilayerStack_*` / `Timeline_*` | 本 RFC §0.5 & §3.1, §3.5, §3.6 |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 P0/P1 修复落地**：`AsterCore/vizui/{thermocycler_block.go, workflow_dag_block.go, qc_gate_block.go, schedule_calendar_block.go}` 可见化 `lid_temp_too_low`/`missing_plate_read` 警告、循环/温度/时长边界守卫、对齐 `"active"` 状态、中文化拓扑/门控/日程标签并补只读守卫，移除硬编码 `0.65` 进度 | — | `thermocycler_block.go` / `workflow_dag_block.go` / `qc_gate_block.go` / `schedule_calendar_block.go` | `TestWorkflow005E_ThermocyclerWarningsVisibleAndCycleTempBounds`、`TestWorkflow005E_DAGCycleAndReadOnlyGuardAndChineseLabels`、`TestWorkflow005E_QCGateAndScheduleCalendarLocalized` | 标为 `Partially Implemented (W3 P0/P1 Fixes L1 Verified) · M2 Pending` |
