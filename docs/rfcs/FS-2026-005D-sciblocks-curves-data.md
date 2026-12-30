# [FS-2026-005D] 科学组件族 D：定量曲线、热图与图像族（7 组件真源码审计与全生命周期契约）

- **状态**：`Partially Implemented (P0 L1 Verified) · M2 Pending`（Wave 1 已落地 `standard_curve` 残差对齐与禁拖改、`dose_response` 多臂独立曲线与只读守卫、`group_compare` 强制显式对照组/`PairID` 透传/Wilcoxon 小样本守卫；`plate_heatmap`、`image_compare`、`quantitative_canvas` 2D 画布与 `data_table` 多板选择器待 M2）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 必须先交付交互 Prototype）
- **覆盖组件（7 项）**：`plate_heatmap`（四状态孔板热图）、`standard_curve`（标准曲线拟合与反算）、`dose_response`（剂量–反应与动力学曲线）、`group_compare`（独立样本统计比较与 qPCR ΔΔCt 定量）、`data_table`（结构化定量数据表）、`image_compare`（多条件显微图像对照）、`quantitative_canvas`（定量二维物理标尺画布）
- **归属模块**：
  - 后端算法与模型：`AsterCore/analysis/{analysis.go, assay_qc.go, compare.go, dose_response.go, standard_curve.go}` + `AsterCore/asterdoc/{readout.go, group_compare.go, image_compare.go, wave6_structures.go, asterdoc.go, spec.go}`
  - 跨端可视化组件：`AsterCore/vizui/{plate_heatmap.go, standard_curve_block.go, dose_response_block.go, group_compare_block.go, image_compare_block.go, wave6_blocks.go, projection_curve.go, projection_multicomp.go, component_browser.go}`
  - 编辑器接线与运行态：`AsterLab/prototypes/mygo-run/internal/asterdoc/{widget_tables.go, widget_figure.go, widget_ops.go, wave3_editors.go, wave5_editors.go, wave6_editors.go, wave2_widgets_test.go, wave3_run_lifecycle.go, wave5_run_lifecycle.go, wave6_run_lifecycle.go}` + `AsterLab/prototypes/mygo-run/{run_lifecycle_ui.go, authoring_wiring.go}`
- **关联与横切 RFC（单一权威，双向互链，禁止重复定义横切协议）**：
  - 父底座：[FS-2026-005 单缓冲内嵌科学组件全生命周期、表单稳定与防闪烁拖拽契约](FS-2026-005-scientific-blocks-lifecycle.md)
  - 关联域 RFC：[FS-2026-005F 96 孔板设计器（`plate` 孔位/角色绑定 `plate_heatmap`）](FS-2026-005F-plate-designer-96well.md) · [FS-2026-005C 实验设计与分组矩阵族（`group_table`/`randomization_blinding` 绑定 `group_compare` 独立 `n` 与盲态）](FS-2026-005C-sciblocks-design-matrix.md) · [FS-2026-002 GFM 表格编辑器（纯文档 GFM 表 vs `data_table` 科学读数表边界）](FS-2026-002-gfm-table-editor.md) · `FE-2026-013`（图库与暗房灯箱 → 与 `image_compare` / `figure` 联动）
  - 横切协议 RFC：[XC-2026-005 内嵌科学块指针手势与外层拖选仲裁](XC-2026-005-inline-block-gesture-arbitration.md)（画布/标尺/热图/曲线节点手势仲裁单一权威） · [XC-2026-001 外部表面写回纯 `.md` 最小字节补丁与 Undo](XC-2026-001-surgical-md-patch-and-undo.md)
- **对标标杆**：GraphPad Prism（4PL 诚实拟合/歧义标注/残差审计/多臂误差棒/无缝 `.pzfx` 原始数据交付）、Benchling（结构化读数表与孔板映射/Run 态锁样本身份与更正审计）、ImageJ / Fiji（显微图像物理像素比例尺校准与非破坏性 ROI）、Obsidian（纯 `.md` 单真源与本地文件零锁定）

```yaml rfc-status
module: "嵌入式科学组件"
ceo_summary: "standard_curve/dose_response/group_compare/quant_canvas 已完成 SCI-005.4/005.5 收敛并通过 vizui -race（#145，AsterCore@5def244）；待定量曲线 L2 截图签收。"
rings:
  outer: partial
  middle: done
  l1: done
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 2
ceo_decisions:
  - id: "D-005D-1"
    question: "超出定量区间（<LLOQ / >ULOQ）的未知样本反算值如何呈现？"
    options:
      - "推荐：主列显示 <LLOQ/>ULOQ，悬停灰显删除线参考值"
      - "直接显示外推数值加星号"
  - id: "D-005D-6"
    question: "定量曲线与统计组件的数据录入联动策略？"
    options:
      - "推荐：优先绑定上游数据表/Run 读数 + 折叠就地编辑表"
      - "仅手录本地数据"
verified_commit: "5def244"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 业务与纯 `.md` 单真源闭环** | `[~]` P0 已落地 | **已做（Wave 1）**：`standard_curve`（排除点对齐残差 + 禁拖改实测值 `D-005D-2`）、`dose_response`（多臂独立曲线 + 只读守卫）、`group_compare`（`PairID` 透传 + 强制 `control_group` `D-005D-5` + Wilcoxon 防伪重复 UI）。**待做（M2）**：`plate_heatmap` / `image_compare` 比例尺 / `quantitative_canvas` 2D 绘制 / `data_table` 多板选择器与其余决策（`D-005D-1/3/4/6/7`） | 2026-12-30 |
| **中环 · 内核与前端八维完备契约** | `8/8` 已深审 | 定位 14 项 P0/P1 级真实源码缺陷（含 4PL 排除点残差消失、多臂曲线丢失、图槽比例尺因 `ui.Contain` 失真、qPCR `PairID` 漏传、定量画布缺 2D 绘制与缓存键错用 `measurements` 等） | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` 统计/曲线 P0 已通过 | `AsterCore/analysis/compare_p0_test.go`（`TestCompareGroups_ControlGroupRequiredNoFallback` / `TestCompareGroups_PairIDAntiPseudoreplicationAndWilcoxon` / `TestStandardCurve_ResidualsAlignedWithExcludedOutlier`）+ `AsterCore/asterdoc/group_compare_p0_test.go`（`TestGroupCompare_PairIDForwardedInDeltaDeltaCt`）+ `AsterCore/vizui/stats_p0_fixes_test.go`（`TestStandardCurve_ExcludedPointKeepsResidualsAndNoDragMutation` / `TestDoseResponse_MultiArmDistinctCurvesAndReadOnly` / `TestGroupCompare_WilcoxonAndPairingWarnUI`）`-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 L2 实机像素审验 | 4 视口（`3.2K / 1440 / 960 / 402`）× 4 主题下 7 组件满数据 / 空态 / 异常态 `@2x` 人工像素审验 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确 `file.go:line`）

| 编号 | 严重度 | 归属组件 | 现状与实查代码根因 | 科学 / 体验后果 |
|---|---|---|---|---|
| **G-005D-1** | `P0 · 科学精度缺陷` | `standard_curve` | **三大核心断层**：① `widget_ops.go:2125-2169` 直接将 `fit.Residuals`（仅含未排除点，见 `standard_curve.go:41-43, 510-512`）赋给 `st.Residuals`，与含排除点的 `st.Points` 长度不等 → 一旦排除任意 1 个离群点，`standard_curve_block.go:339` 判定 `len(Residuals) != len(Points)` 为假，**整个 4PL / 加权残差图直接消失**；② `widget_ops.go:2142-2144` 只传 `u.UndilutedConc` 彻底丢弃 `u.StockConc` 与 `u.DilutionFactor`，10× 稀释未知样本只显示稀释后浓度；③ `standard_curve_block.go:365` 4PL 曲线强制线性 X 轴，跨越 3 个数量级（如 1–1000 pg/mL）时低浓度点全部挤在最左 2 像素；④ `widget_ops.go:2160` 每帧重建 `StandardCurveBlockState`（无缓存）且走 `emitAnyModuleEdit` 触发整树重建丢焦。 | 排除离群点残差审计失效、稀释倍数原液浓度漏算、4PL 图形可读性崩坏 |
| **G-005D-2** | `P0 · 多臂拟合丢失` | `dose_response` | **多臂拟合与质控严重截断**：① `dose_response_block.go:41, 285-309` 仅在顶层保留单一 `st.CurveSamples` 且 `widget_ops.go:2243-2255` 仅 `if ai == 0` 写入；当 Arm 0 收敛时，**Arm 1/2/… 的平滑 4PL 曲线完全不绘制**（且跳过 `FittedY` 回退），Arm 1+ 的 `ExtrapolatedIC50` / `IncompletePlateau` / `AmbiguousFit` 告警全部被丢弃；② `widget_ops.go:2220, 2241` 将所有点的 `XLabel` 误设为轴标题 `st.XLabel`（如 `"浓度"`），导致明细行打印 `"浓度: 96±1 · 浓度: 82±2"`；③ `analysis.ComputeAssayQC`（`assay_qc.go:27`）从未在 `widget_ops.go:2192-2260` 接线，`ZPrime` 永远为空；④ 宽表列宽 `112+96+80+96 = 384px`（`dose_response_block.go:428-443`）无 `ScrollX`，`402px` 移动端必溢卡。 | 多药/多组 IC50 对比时第二条起无拟合曲线且丢告警、明细无法区分剂量点 |
| **G-005D-3** | `P0 · 比例尺物理失真` | `image_compare` | **显微图像比例尺几何失真与多 FOV 静默覆盖**：① `image_compare_block.go:470` 使用 `ui.Contain` 绘制图像，但 `image_compare_block.go:499` 用 `barW = float32(sb.BarFraction) * r.W` 按外框全宽计算比例尺像素宽；当图像宽高比与 `116px` 视口不一致产生左右黑边时，**标尺物理长度明显偏长（测量失真）**；② `image_compare_block.go:370-373` 按 `sl.Condition+"::"+sl.Channel` 建表，同条件多视野（`FOVIndex=1,2,3`）或多样本被**静默覆盖仅剩最后 1 张**；③ `wave3_editors.go:405-413` 在渲染线程同步读取外部 `>2 MiB` 附件并 `ui.DecodeImage`，引发主线程卡顿；④ `wave3_run_lifecycle.go:455` 落盘硬编码 `"image/png"`，误标 `.tif`/`.jpg` 原始显微图。 | 比例尺长度失真违背科研底线；多视野丢图；大图拖卡 UI |
| **G-005D-4** | `P0 · 统计配对断链与 Run 只读锁死` | `group_compare` | **三大统计与交互断层**：① `asterdoc/group_compare.go:184-191` 组装 `analysis.DeltaCtInput` 时**遗漏 `PairID: r.PairID`**，导致 `ddct_qpcr` 模式下选 `Paired t` 必然报错（`compare.go:608`）；② `wave5_editors.go:401` 写死 `st.ReadOnly = v.ReadOnly || !editableDesign`，导致 **Run 模式下完全锁死切换检验方法与审计解盲**，且未接 `st.OnUnblindAudit` 至 `UnblindRunGroupCompare`（`wave5_run_lifecycle.go:643`）；③ `analysis/compare.go:239` 在 `ControlGroup == ""` 时静默回退 `groupOrder[0]`（违背铁律 3 零猜测）；④ `group_compare_block.go` 无数据行增删改入口、无模式/尺度/效率切换、无散点/箱线图可视化。 | 配对 qPCR 不可用；Run 态无法审计解盲；缺对照组时静默猜测第 0 组 |
| **G-005D-5** | `P0 · 热图角色混淆与枚举泄漏` | `plate_heatmap` | **四状态热图与孔板角色断层**：① `vizui/plate_heatmap.go:14-23` 与 `run_lifecycle_ui.go:3505-3531` 完全未读入 `plate.Roles[wellID]`，导致 **`edge_pbs` 护城河孔无法与 `blank` / `sample` 视觉隔离**，且若有读数会混入 `st.valueRange()`（`plate_heatmap.go:111-127`）污染色阶；② `run_lifecycle_ui.go:3466-3472` 多指标读数时静默取 `ro.MetricColumns[0]` 无显式切换器；③ `plate_heatmap.go:196, 200, 204, 208, 323-331, 349, 365-369` 直接渲染原始英文枚举 `ok` / `missing` / `overflow` / `excluded` / `over`（违背铁律 1）；④ `plateHeatmapDims`（`plate_heatmap.go:40-53`）漏支持 6 孔板（回退成 96 孔）且 96/384 孔无 `ScrollX` 容器；⑤ `plate_heatmap` 在设计态（`view.go:2898`）仅创建 `plate@1`，仅 Run/复盘态渲染热图，缺乏设计态只读预览或与 `data_table` 矩阵视图的清晰衔接。 | `edge_pbs` 污染色阶与空白认知；英文枚举直露；6 孔板错绘为 96 孔 |
| **G-005D-6** | `P0 · 画布未绘制且缓存失效` | `quantitative_canvas` | **半成品渲染与缓存键错误**：① `vizui/wave6_blocks.go:751-794` 仅输出标题徽章与纯文字列表，**完全未绘制任何 2D 物理画布、mm/µm 标尺刻度、背景图或卡尺/圆形/矩形对象**，也无像素标定输入与交互测距能力；② `wave6_editors.go:378, 393` 的缓存签名取 `data["measurements"]`（实际存储在 `data["files"]`，见 `wave6_structures.go:235-243`），导致 `measurements` 恒为 `<nil>`，修改坐标/校准值后缓存签名不变化、画面停滞不刷新；③ `wave6_structures.go:143-152, 192-207` `QuantShape` 仅有 `DiameterMM`（矩形/卡尺缺宽/高或终点坐标），且多错误时 `BlockingIssue` 单字符串互相覆盖。 | 定量二维画布无画布实体且 Undo/外部更新后视图僵死 |
| **G-005D-7** | `P1 · 多板绑定死锁与宽表挤压` | `data_table` | **数据表多板/多列歧义与响应式缺口**：① `widget_tables.go:2086-2104` 正确拒绝在 `≥2` 块孔板时静默绑定第 0 块，但 `widget_tables.go:2387-2391` 在 `pl == nil` 时隐藏了 `"行来源：关联孔板孔位"` 菜单且无多板显式选择器 → **多板文档无法通过 UI 绑定任何孔板**；② `widget_tables.go:2125-2131, 2238` 多数值列时默认写入 `numericCols[0]`，粘贴 8×12 矩阵前未提示确认目标列；③ `renderUnifiedDataTable`（`widget_tables.go:2547-2760`）既无 `ScrollX` 又无移动端卡片回退（`402px` 多列压扁），且 `widget_tables.go:2571` 在渲染体内裸建 `ui.NewSignal`；④ `renderDataTableXYCurve`（`widget_tables.go:6569-6583`）切换 X 列与 `log10` 仅存临时草稿不写回 `curve_config`，重开文档即丢。 | 多板实验无法绑定数据表；窄屏宽表不可用；XY 轴配置重开丢失 |
| **G-005D-8** | `P1 · 录入编辑入口普遍缺失` | `standard_curve` / `dose_response` / `group_compare` / `image_compare` / `quantitative_canvas` | 除 `data_table` 外，其余 5 个数据/图像组件在编辑器内**缺少就地新增/编辑/粘贴实测数据行、上游 `data_table`/`plate` 一键绑定拉取、或标尺/曝光参数编辑表单**；同时 `standard_curve_block.go:521-555` 用 `interact.CurveNode` 允许用户直接拖动标准点的实测 `(X, Y)` 值，易误改原始读数。 | 科研用户被迫手写 YAML 才能录入标准点、剂量臂、Ct 行或校准参数 |
| **G-005D-9** | `P1 · 内部英文报错直吐界面` | `standard_curve` / `dose_response` / `group_compare` | `standard_curve.go:424-435`、`dose_response.go:146-205`、`compare.go:650-784` 返回的英文诊断文本（如 `"insufficient doses: need >= 4..."`、`"4PL top/bottom span..."`、`"excellent"`、`"relative"`）直接透传给 `vizui` 徽章渲染，违背铁律 1。 | 界面中英混杂、出现内部枚举词 |
| **G-005D-10** | `P2 · 旧版投影卡片线性误导` | `projection_curve.go` | `AsterCore/vizui/projection_curve.go:132, 223, 266-275, 411` 无条件绘制线性 OLS 直线、用点极值冒充 LLOQ/ULOQ 并硬编码 `"6 standards"`，需与 `standard_curve_block.go` 统一走真实 `CurveSamples` 与 `HasAcceptedRange`。 | 预览/画廊卡片与主组件科学口径不一致 |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-005D-1** | **超出定量区间（`<LLOQ` / `>ULOQ`）的未知样本反算值如何呈现？** | **A（推荐）· 强制屏蔽主数值，灰显悬停参考值**：主结果列显示 `< LLOQ` 或 `> ULOQ`（不以粗体呈现外推数值），悬停/展开审计明细时以删除线弱显「外推参考值（不可用于报告）」，同时明确呈现 `稀释后浓度` 与 `× 稀释倍数 = 原液浓度` 两列（修复 `G-005D-1` 丢 `StockConc`）。<br>**B · 主列继续显示外推值 + 旁挂警告徽章**：保持当前显示 `*u.UndilutedConc`，仅靠下方小字提示不可信。 | **推荐 A**：呼应铁律 3「定量区间外推阻断」与 GraphPad Prism / FDA 生物分析指南，防止科研人员误把外推数值抄进论文。 |
| **D-005D-2** | **标准曲线 `standard_curve` 标准点是否允许通过拖拽改变 `(X, Y)` 实测值？** | **A（推荐）· 禁止拖拽改实测值，仅允许点击切换「纳入 / 排除（填原因）」**：标准点属于实测校准数据，卡片上点选仅做「纳入/排除」离群点审计（与 GraphPad Prism 一致）；修改数值必须经展开的「校准点数据表」或上游绑定 `data_table` 显式编辑。<br>**B · 保留 `CurveNode` 仅在设计态允许拖动模拟，Run/绑定态锁定**。 | **推荐 A**：消除误触篡改实测信号的风险，并减少与 `XC-2026-005` 拖选的指针冲突。 |
| **D-005D-3** | **`standard_curve` 4PL 模型的 X 轴刻度策略？** | **A（推荐）· 4PL 默认 `log₁₀(浓度)`（含 0 浓度断轴锚点），提供 `线性 | 对数` 显式切换胶囊**：与 `dose_response_block.go:113-187` 统一，自动处理 `0` 浓度空白点（左侧虚线断轴），OLS/WLS 默认线性。<br>**B · 全部模型维持线性 X 轴**。 | **推荐 A**：ELISA / 4PL 跨数量级标曲在真对数轴上呈标准 S 形，读数与 LLOQ/ULOQ 带宽一目了然。 |
| **D-005D-4** | **`plate_heatmap` 在设计态与 `data_table` 矩阵视图的关系如何收口？** | **A（推荐）· 单一底层模型，角色分离**：`plate_heatmap` 作为绑定到 `plate@1` + 读数源（Run `RunReadoutRecord` 或同文档 `data_table`）的**只读/排除审计热图投影**；在设计态若无读数，展示关联孔板的「分组排布 + 空白/PBS 护城河预览」并引导在 Run 态或绑定 `data_table` 后激活热度着色；绝不引入重复的第二份孔板数据源。<br>**B · 设计态不允许插入 `plate_heatmap`，仅在 Run 态自动出现**。 | **推荐 A**：兼顾设计期预置复盘看板与 `plate@1` 单一事实源（联动 `FS-2026-005F`），避免两份孔板定义分叉。 |
| **D-005D-5** | **当 `group_compare`（qPCR ΔΔCt）未指定 `control_group` 时如何处理？** | **A（推荐）· 硬报错要求显式指定对照组**：移除 `compare.go:239` 静默回退 `groupOrder[0]`，UI 顶部提供「基准对照组」下拉选择器，未选时显示引导徽章「请选择对照组以计算 ΔΔCt」。<br>**B · 保留默认取第 0 组，仅加提示标签**。 | **推荐 A**：严格遵守铁律 3（零猜测、绝不静默回退第 0 项），避免组别顺序变化导致 Fold Change 基准静默翻转。 |
| **D-005D-6** | **定量曲线/统计组件的数据录入与联动策略？** | **A（推荐）· 「绑定上游 `data_table` / Run 读数（主推）」+「折叠就地数据表（手录/粘贴 TSV）」双轨**：默认折叠数据明细保持卡片极简，点击「编辑数据 / 绑定数据表」展开轻量编辑表或选择同文档 `data_table`（显式选定 X/Y/组别/样本列，绝不猜测）。<br>**B · 仅允许绑定 `data_table`，禁止组件内手录点**。 | **推荐 A**：既支持完整实验台面流（孔板→读数表→标曲/IC50/统计），也支持科研人员直接粘贴 6 个标准点做快速复盘。 |
| **D-005D-7** | **`quantitative_canvas` 的 2D 画布交互深度定位？** | **A（推荐）· 轻量级物理标尺与卡尺测量画布（标定 + 拖放圆/矩形/两点卡尺 + 背景显微图底图）**：严格服务「抑菌圈直径 / 划痕宽度 / 组织截面」等物理测距，必须先画 2 点已知长度标尺（如 `10 mm` 或 `100 µm`）解锁物理读数，绝不做重型 CAD/矢量绘图软件。<br>**B · 仅保留表单化坐标列表，不做交互画布**。 | **推荐 A**：兑现 `quantitative_canvas` 的核心科研价值（对标 ImageJ Set Scale + Straight Line），同时守住反膨胀红线。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 1.1 核心目标（In-Scope）
1. **统一科学可信度基线**：7 个定量与图像组件全部由 `AsterCore/analysis` 与 `AsterCore/asterdoc` 提供纯函数确定性内核，**零伪造收敛、零线性冒充非线性、零伪重复膨胀、零未校准物理读数、零外推误导**。
2. **完整台面闭环**：打通 `plate`（设计孔位与 `blank`/`edge_pbs` 角色） → `data_table`（仪器读数导入 / 四状态过滤 / 矩阵与 XY 预览） → `plate_heatmap`（热图质控与离群孔排除审计） → `standard_curve` / `dose_response` / `group_compare`（定量拟合、反算与独立样本检验）与 `image_compare` / `quantitative_canvas`（显微与宏观物理尺寸取证），并支持无损导出 `.pzfx` / `.xlsx` / `.csv` 原始数据无缝交棒 GraphPad Prism / R / Python。
3. **单缓冲纯 `.md` 稳定编辑**：全族统一接入 [FS-2026-005](FS-2026-005-scientific-blocks-lifecycle.md) 的组件级独立 `RevSig` + 自回声抑制 + 拖拽期高度锁定，并遵守 [XC-2026-005](XC-2026-005-inline-block-gesture-arbitration.md) 画布/热图/标尺手势仲裁，杜绝改参丢焦、60Hz 拖拽闪烁与主线程同步解码大图卡顿。

### 1.2 成熟产品对标矩阵
| 能力维度 | 行业标杆 | AsterLab 吸收并超越的设计 |
|---|---|---|
| 非线性拟合与诚实诊断 | GraphPad Prism | 原生 4PL（LM 阻尼高斯-牛顿）+ WLS `1/x` / `1/x²` + 80–120% 回收率 LLOQ/ULOQ + 平台未收敛/陡峭 HillSlope 歧义标识 + 一键导出 `.pzfx` 原始数据 |
| 结构化读数表与孔板映射 | Benchling Results | `data_table` 三视图（列表 / 8×12 孔板矩阵 / XY 曲线）+ 剪贴板脏值容错预检 + `import_batches` / `overwrite_history` 批次留痕 + Run 态样本身份锁定与更正审计 |
| 物理标尺与显微图像取证 | ImageJ / Fiji | `image_compare` 同通道曝光一致性警告 + `> 2 MiB` 外部 SHA-256 哈希不可变归档 + 非破坏性 ROI；`quantitative_canvas` 未校准硬阻断一切物理尺寸输出 |
| 纯文本单真源与零打扰阅读 | Obsidian | 全部结构化参数、拟合配置、排除记录与 ROI 坐标无损落盘纯 `.md`（大二进制文件外置 `.asterlab/blobs/` 按 SHA-256 引用），Git 可审计且外部编辑器无损可读 |

### 1.3 明确不做（Non-Goals）
- **不做院内重型统计套件或任意拟合弹窗**（遵守铁律 9）：不内置多因素方差分析事后多重比较矩阵、生存曲线 Cox 回归、PCA/聚类热图或交互式论文出图排版器——复杂高级统计通过 `data_table` 一键导出 `.pzfx` / `.csv` 交由 GraphPad Prism / R / Python。
- **不做破坏性图像后期处理器**：`image_compare` 与 `quantitative_canvas` 严禁提供按单张图独立调亮度/对比度/擦除条带功能，杜绝学术不端风险；所有 ROI 与标尺均为非破坏性叠加层，原图 SHA-256 永不改变。
- **不把 `> 2 MiB` 原始显微图 / TIFF 内联进 `.md` 或 Run JSON**：严格强制走 `ExternalAttachmentStore` 内容寻址外置存储。
- **不另建实验专用平行模型**：全部 7 组件复用现有 `plate@1` / `data_table@1` / `calculator@1` / `attachment@1` 标准内核载荷，零新增专有 DSL。

---

## 2. 外环：面包板业务流（6 步回路）+ 8 列标准纯 `.md` Schema 契约表

### 2.1 六步业务回路（Places → Affordances → Connections）

1. **入口触点（含互斥规则）**：
   - 文档编辑器内通过 `/` 斜杠命令、底部 `+` 组件浏览器（`vizui/component_browser.go:38-94`）、右键 `插入 ▸ 数据呈现` 或 AsterNous `edit` 插入；
   - Run 台面模式自动将文档中关联 `plate`、`data_table`、`image_compare`、`group_compare`、`quantitative_canvas` 投影为可执行操作卡（`run_lifecycle_ui.go`、`wave3/5/6_run_lifecycle.go`）；
   - **互斥规则**：组件内弹层（列设置 Popover、脏矩阵导入确认条、解盲审计表单、暗房灯箱、标尺校准工具栏）统一受 `Shell.Layers` 与 `XC-2026-005` 会话锁互斥管理，任意时刻至多 1 个模态/弹层打开，绝不与外层文档右键菜单叠加。
2. **前置防呆**：
   - **零捏造空态**：新建 `standard_curve`、`dose_response`、`group_compare`、`quantitative_canvas` 强制从空数据起手（已由 `wave2_widgets_test.go:40-45` 断言验证），绝不注入伪造标准点或假 Ct；
   - **显式消除歧义**：多板（`≥2` 块 `plate`）或多数值列（`≥2` 列）存在歧义时强制显式选择绑定目标，绝不静默取第 0 项；
   - **科学前置门禁**：qPCR `ddct_qpcr` 缺失内参/存在多靶基因未指定/缺对照组时前置阻断；`quantitative_canvas` 未标定 `px_per_mm` 前禁用物理读数录入与 Run 确认；`image_compare` 已确认图槽禁止静默覆盖。
3. **过程反馈（`>300ms` 真实进度/可取消）**：
   - 4PL 拟合、Welch/ANOVA 统计、8×12 矩阵渲染均 `< 10ms` 同步微帧完成；
   - `> 2 MiB` 显微 TIFF/PNG 导入、SHA-256 计算、异步图像解码及 `.xlsx/.pzfx` 导出走后台 goroutine + 行内轻进度条 + 可取消 + `reqID` 过期回调丢弃，结果经 `c.Post` 回 UI 线程（根治 `G-005D-3` 同步解码卡顿）。
4. **终态收敛（原子写回纯 `.md` / Run 状态）**：
   - 设计态所有修改（切换拟合模型、排除/恢复标准点、编辑数据表单元格、添加 ROI、标定比例尺）经 `emitModuleSelfEdit` 原子写回对应 ```` ```asterlab ```` 围栏并同步更新模块级缓存签名，零丢焦；
   - Run 态所有实测采集（孔板读数、排除孔理由、审计解盲、显微图槽 `Capture/Amend`、物理画布校准）原子写入 `ScientificRun` 并记录 `RunDeviation` / `RunAmendmentRecord`，严禁静默篡改冻结的设计基线 `FrozenDesignSource`。
5. **ERP 可恢复错误（出了什么事 + 数据安全 + 下一步）**：
   - 模型未收敛、定量区间未建立、伪重复风险、曝光/比例尺不一致、SHA-256 缺失、越界/未校准等全部以纯中文克制徽章或区块内说明呈现（零英文原错与工程码），明确告知「原始测量数据完整保留」与「下一步修复动作（如补充剂量点 / 切换模型 / 完成标尺标定 / 填写解盲原因）」。
6. **跨表面同步**：
   - 编辑器 ↔ 分屏 ↔ Run 执行态 ↔ 就地复盘 ↔ 暗房灯箱（`FE-2026-013`）↔ `SciGraph` 语义图 ↔ `.pzfx/.xlsx/.csv` 导出 ↔ AsterNous 读取（盲态下强制经 `BlindRedactedView` 脱敏，绝不向 AI 泄漏真实组名）同源一致。

### 2.2 八列标准纯 `.md` Schema 契约表

| # | 组件名 | 宿主 `kind@schema` 与判别键 | 核心持久化字段（YAML 围栏内） | 权威归属（解析 / 校验） | 可选 / 默认值 | 科学校验与安全红线 | 向后兼容策略 |
|---|---|---|---|---|---|---|---|
| 1 | `plate_heatmap` | `plate@1`（+ Run `RunReadoutRecord` 或绑定 `data_table@1`） | `format`, `rows`, `columns`, `groups`, `samples`, `replicates`, `roles` (`sample\|blank\|edge_pbs\|...`), `excluded_wells`；热图读数源自绑定读数表或 Run 读数 | `AsterCore/asterdoc/asterdoc.go:1200` + `run_lifecycle_ui.go:3460` | `format=96`, `layer_mode="heatmap"` | `edge_pbs` 永不混入 `blank`；`nil` 值永不按 `0` 计；多指标列强制显式选定 `metric` | 100% 兼容既有 `plate@1` 与 `data_table@1` `container_ref` |
| 2 | `standard_curve` | `calculator@1` + `mode: standard_curve` | `inputs: {model, metric, x_unit, x_scale, source_ref, x_col, y_col, points: [{label, x, y, excluded}], unknowns: [{sample_id, signal, dilution_factor}]}` | `AsterCore/asterdoc/spec.go:539` + `AsterCore/analysis/standard_curve.go` | `model="ols"`, `dilution_factor=1`, 4PL 默认 `x_scale="log10"` | `model ∈ {ols, wls_1_x, wls_1_x2, 4pl}`；`x,y` 必有限；WLS 剔除 `x<=0`；4PL 需 `≥4` 独立浓度；80–120% 回收率建立 LLOQ/ULOQ | 兼容旧别名 `wls_1x` / `wls_1x2` 与顶层 `points` 回退读取 |
| 3 | `dose_response` | `calculator@1` + `mode: dose_response` | `inputs: {curve_mode, x_label, y_label, error_bar, source_ref, qc_pos_group, qc_neg_group, arms: [{group_name, points: [{x, y, time_unit, excluded}]}]}` | `AsterCore/asterdoc/spec.go:567` + `AsterCore/analysis/{dose_response.go, assay_qc.go}` | `curve_mode="dose_response"`, `error_bar="sd"` | `curve_mode ∈ {dose_response, kinetic}`；≥4 独立正剂量且动态范围 ≥20%；IC50 超剂量域硬判 `Converged=false` | 兼容无 `error_bar` / `qc_*` 旧块，默认 `sd` 且不伪造 Z' |
| 4 | `group_compare` | `data_table@1` + `schema_id: group_compare` | `source_ref`, `columns`, `rows[0]` (`_meta: group_compare_config`, `compare_mode`, `test_kind`, `test_scale`, `amplification_efficiency`, `control_group`, `reference_gene`, `target_gene`, `metric_unit`, `blinded`, `unblind_audit[]`) + 实测行 (`group`, `sample_id`, `pair_id`, `gene`, `is_reference`, `tech_rep`, `value`) | `AsterCore/asterdoc/group_compare.go` + `AsterCore/analysis/compare.go` | `compare_mode="ddct_qpcr"`, `test_kind="welch_t"`, `test_scale="delta_ct"`, `E=2.0` | 必填 `sample_id` 按单位聚合防伪重复；`paired_t` 必具显式 `pair_id`；`E>1.0`；多靶基因硬阻断；盲态下 `BlindRedactedView` 脱敏；解盲必填 `reason` | 兼容 `rows` 首行 `_meta` 编码；缺 `test_scale` 默认 `delta_ct` |
| 5 | `data_table` | `data_table@1`（通用，无特化 `schema_id`） | `columns: [{key, label, value_kind, unit, min, max, formula, axis}]`, `rows`, `layout` (`rows\|matrix\|xy_curve`), `container_ref`, `source_ref`, `curve_config`, `import_batches`, `overwrite_history` | `AsterCore/asterdoc/{spec.go:426, readout.go}` + `widget_tables.go` | `layout="rows"`, `value_kind="text"` | 列 key 唯一；`unit` 属 UCUM 子集；`min<=max`；公式列必声明 `value_kind: formula`；缺失原因枚举严格校验；多板/多列禁止静默取第 0 项 | 与 [FS-2026-002](FS-2026-002-gfm-table-editor.md) GFM 表格正交共存，支持互转导出 |
| 6 | `image_compare` | `attachment@1` + `media_hint: image_compare` | `scope: step_evidence`, `container_ref`, `slots_per_cell`, `files[]`: `{slot_id, sample_id, group, condition, timepoint, channel, fov_index, name, path, sha256, size_bytes, width_px, height_px, um_per_pixel, scale_bar_um, exposure_ms, objective, rois[], status, missing_reason, confirmed}` | `AsterCore/asterdoc/image_compare.go` + `wave3_run_lifecycle.go:407` | `default_scale_bar_um=50`, `fov_index=1`, `row_dimension="condition"`, `col_dimension="channel"` | `>2 MiB` 强制 `ExternalAttachmentStore` + SHA-256；校验 `IMG-SHA-MISSING` / `IMG-SCALE-MISSING` / `IMG-SCALE-MISMATCH` / `IMG-EXPOSURE-MISMATCH`；已确认槽禁静默覆写 | 兼容 `path`/`asset_path` 与 `name`/`orig_name` 双键读取 |
| 7 | `quantitative_canvas` | `attachment@1` + `media_hint: quantitative_canvas` | `scope: step_evidence`, `files[0]` (`kind: quant_canvas_meta`, `width_mm`, `height_mm`, `unit`, `pixel_calibrated`, `px_per_mm`, `bg_asset_path`, `bg_sha256`) + `files[1..]` (`kind: quant_shape`, `id`, `name`, `shape_kind`, `x_mm`, `y_mm`, `w_mm`, `h_mm`, `x2_mm`, `y2_mm`, `diameter_mm`, `measured_mm`, `confirmed`) | `AsterCore/asterdoc/wave6_structures.go:142` + `wave6_run_lifecycle.go:98, 258, 330` | `90×90 mm`, `pixel_calibrated=false` | `!PixelCalibrated \|\| PxPerMM<=0` 时有 `MeasuredMM>0` 硬阻断；几何对象越出画布物理边界硬阻断；Run 确认前须显式校准 | 兼容旧仅有 `diameter_mm` 的圆形记录，新增 `w_mm`/`h_mm`/`x2_mm`/`y2_mm` 可选扩展 |
| 8 | 跨组件纯 `.md` 兼容与导出 | 纯 `.md` 围栏 + `.asterlab/blobs/<sha256>` | 围栏内严格标准 YAML（零二进制 Base64）；`data_table` 导出 `.pzfx` / `.xlsx` / `.csv` 仅含原始测量与 `excluded` 标记 | `AsterCore/asterdoc/asterdoc.go` + `widget_tables.go:2293` | 导出默认 UTF-8 / 标准 XML | `ParseResilient` 单块语法错不拖垮整篇笔记；严禁把衍生拟合值冒充原始数据写入 `.pzfx` | 完全淘汰 `.asterml`，全库单一 `.md` 事实源 |

### 2.3 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

#### ① 引用公理清单
- `SCI-001`：浓度/信号/时间/曝光/像素标尺全量显式带单位（禁裸数字 IC50、禁无单位均值）；`mm ↔ µm` 显式换算禁混算。
- `SCI-003`：`edge_pbs` 隔离出 `blank` 与热度色阶；复孔与独立样本 `n` 分离；盲态 `BlindRedactedView` 脱敏且解盲审计。
- `SCI-004`：实测点只读禁拖改；4PL 对数轴准确绘制 `LLOQ/ULOQ`、对齐残差、外推屏蔽主值、递增 4PL `Bottom < Top`；`dose_response` 全臂曲线独立渲染且非收敛 `R²` 显 `—`；Mann-Whitney/Wilcoxon 小样本守卫 + ANOVA 多重比较披露；比例尺严按 `ui.Contain` 实绘区计算。
- `SCI-005`：`>2 MiB` 原图 SHA-256 归档；正文禁用红底横幅、冗余绿勾及英文内部枚举。

#### ② 内核 ↔ UI 字段映射矩阵
| 组件 | 主面板露出 | 折叠进阶 / 诊断 | 明确不暴露 |
| :--- | :--- | :--- | :--- |
| `standard_curve` | `Model`, `Points[]`, `Excluded`, `R2`, `RMSE`, `LLOQ/ULOQ`, `ResidualsAligned`, `XUnit/YUnit`, `XScale`, `StockConc/DF` | `BlankMode`, `LOD`, `RelativeErrorsPct`, 4PL 参数与诊断 | 原始英文 `ConvergenceErr` |
| `dose_response` | `Mode`, **全部 `Arms[]`** 曲线/参数/`IC50`+`DoseUnit`/`R²` (`—` if fail), `ResponseUnit` | `SD \| SEM` 切换、`AssayQC` (`Z'`, `S/B`)、诊断告警 | — |
| `plate_heatmap` | `Format (6..384)`, `Metric` 切换器, `Unit`, `LayerMode`, `Wells[].{Role, Status, Value, ExcludeReason}` | 去空白/相对对照倍数预览 | 内部状态英文码 |
| `group_compare` | `CompareMode`, `TestKind`, `ControlGroup`, `MetricUnit`, `Blinded/UnblindAudit`（Run 可解盲）, `Statistic/PValue` | `TestScale`, `E`, `PairID`, 伪重复/多重比较提示 | 盲态明文组名 |
| `data_table` | `Layout`, 多板绑定选择器, `Columns[].{Label, ValueKind, Unit}`, 四态筛选 | `CurveConfig`, `ImportBatches`, `Min/Max` | — |
| `image_compare` | 分面矩阵 + 真实 `ui.Contain` 比例尺/ROI + 多 `FOV` 切换 | `UmPerPixel`, `ExposureMs`, 灯箱缩放 | 内部 `slotID` / 单图破坏性调亮 |
| `quantitative_canvas` | 2D 物理标尺画布, 统一 `Unit`, `PxPerUnit > 0`, `Shapes[]` | 背景参考图叠加 | 未标定态禁止输出实测值 |

#### ③ 默认模式与台面心智声明
- **`standard_curve`**：常规 `OLS`，ELISA `4PL` 默认 `log₁₀` X 轴；未知样外推主列屏蔽显 `< LLOQ` / `> ULOQ`。
- **`dose_response`**：默认 `log₁₀(剂量)` + `均值 ± SD` + 保留 `0` 剂量溶剂对照锚点。
- **`plate_heatmap`**：默认 `读数热图` 并隔离 `edge_pbs` 出色阶；`nil ≠ 0` 四态独立编码。
- **`group_compare`**：qPCR 默认 `ΔCt` 检验尺度与 `E=2.0`；2 组默认 `Welch t`，≥3 组默认 `One-way ANOVA` 并披露多重比较提示。
- **`image_compare` / `quantitative_canvas`**：同通道标尺/曝光校验防偏倚；定量画布先 `Set Scale` 再 `Measure`。

#### ④ 单位、仪器修约精度与零静默覆写表
| 字段类别 | 单位控件 | 显示修约规则 | 非收敛 / 空值 / 非法值行为 |
| :--- | :--- | :--- | :--- |
| 浓度 (`X`, `IC50`, `StockConc`) | `pg/mL`..`mM` | 4 位有效数字 | 允许 `0`（断轴）；非法保留草稿 |
| 信号 (`OD`, `RFU`, `Ct`) | `YUnit`/`MetricUnit` | OD 3 位、Ct 2 位、RFU 整数 | `0.0` 为有效实测；空=`missing` |
| 统计量 (`R²`, `p`, `Z'`, `Fold`) | 无量纲标注 | `R²`/`p` 4 位、`Z'` 3 位、`Fold` 2 位 | 非收敛/小样本不可估计显 `—`（禁 `0.0000`） |
| 比例尺 (`UmPerPixel`, `PxPerUnit`) | `µm/px`, `px/mm`, `px/µm` | 2–3 位小数 | `≤0` 视为未校定，硬阻断读数 |

#### ⑤ 真实湿实验手算演练（Bench Walkthrough）
1. **IL-6 ELISA 4PL + 10× 血清**：外圈 36 孔 `edge_pbs` 不入色阶；`4PL` 在 `log₁₀` 轴精准绘制 `LLOQ = 7.8`、`ULOQ = 250 pg/mL` 虚线；`S-01`（`10×`, 孔内 `62.5 pg/mL`）→ 原液 **`625.0 pg/mL`**；`S-02`（`2.1 pg/mL < LLOQ`）→ 主列显示 **`< LLOQ`**。
2. **配对 qPCR + 显微比例尺**：3 对小鼠 `ΔΔCt = [-1.9, -2.0, -2.1]` → `FoldChange = 4.01× ± 0.28`，`paired_t` `df=2, t=-34.64, p=0.0008`；`1000×2000 px` 图（`0.5 µm/px`, `50 µm` 标尺占 10%）在 `240×116` `ui.Contain` 下实绘宽 `58 px`，标尺精确绘制 **`5.8 px`**（而非 `24 px`）。

---

## 3. 族内逐组件真源码深度契约

### 3.1 `plate_heatmap` — 四状态孔板热图

1. **真实源码全链路位置**：
   - 后端分析与孔板校验：`AsterCore/analysis/analysis.go:13-373`（`CellStatus` 四态 + `AnalyzeCCK8WithOptions` 空白扣除与跨板守卫）、`AsterCore/asterdoc/asterdoc.go:1291-1301`（孔角色 `sample | blank | edge_pbs | vehicle | positive_control | negative_control | standard | ntc`）、`AsterCore/asterdoc/readout.go:46-61`（缺失原因枚举）。
   - UI 可视化组件：`AsterCore/vizui/plate_heatmap.go:14-417`（`PlateHeatmapWell`、`PlateHeatmapState`、`Counts()`、`valueRange()`、`RenderPlateHeatmap()`）、`AsterCore/vizui/component_browser.go:40, 654-657`。
   - 编辑器接线与运行态：`AsterLab/prototypes/mygo-run/run_lifecycle_ui.go:3460-3534`（`buildRunPlateHeatmapState`）、`3750-3773`（Run 态热图）、`6143-6145`（复盘态热图）、`internal/asterdoc/view.go:2898-2899`、`authoring_wiring.go:656-659`。
2. **字段与操作清单**：
   - 字段：`PlateID`、`PlateTitle`、`Format`（新增支持 `6/12/24/48/96/384`）、`Metric`、`AvailableMetrics[]`（新增）、`Unit`、`LayerMode`（`heatmap` 读数热图 | `groups` 分组排布 | `blank_subtracted` 去空白预览）、`Wells[wellID]`（含新增 `Role`、`WellID`、`GroupID`、`GroupName`、`SampleID`、`Value`、`RawValue`、`Status`、`ExcludeReason`）、`SelectedWell`、`ReadOnly`。
   - 操作：切换图层（读数热图 / 分组排布）、多指标列切换、单击选孔查看下方检查条（组别 / 样本 ID / 孔角色 / 原始值 / 相对空白差值）、非只读态「排除该孔（填写排除原因）/ 恢复该孔」、悬停高亮同组孔位。
3. **后端科学铁律守卫**：
   - **护城河与空白严格隔离**：`plate.Roles[wellID] == "edge_pbs"` 强制独立标识为「边缘护城河（PBS）」，**绝不计入 `blank` 吸光度空白均值**，且默认排除在 `valueRange()` 热度色阶极值计算之外；
   - **四态严格区分（`nil ≠ 0`）**：`有效`（有限数值且未超量程）、`缺失`（空孔 / `missing` / `below_lod` / `not_detected` / `no_amplification`）、`溢出`（`overflow` / `above_uloq`）、`排除`（孔板 `ExcludedWells` 或 Run 级 `ExcludeFromAnalysis` / `opExcluded`）四态各自独立图形编码（`geo.StatusGlyph` + 色彩），零值 `0.0` 永远不与缺失混淆；
   - **多指标/多板零静默回退**：当 `RunReadoutRecord.MetricColumns` 长度 `≥ 2` 时提供显式指标切换器并记住当前所选列，并在标题栏明示当前呈现的指标名与单位；跨板合并须经 `SampleLinkage` 显式确认（`analysis.go:153-155`）。
4. **当前源码实查缺口**：
   - `vizui/plate_heatmap.go:14-23` 与 `run_lifecycle_ui.go:3505-3531` 缺失 `Role` 字段，未区分 `edge_pbs` 与 `blank`；
   - `vizui/plate_heatmap.go:196, 200, 204, 208, 323-331, 349, 365-369, 403` 直出英文原词 `ok` / `missing` / `overflow` / `excluded` / `over`；
   - `vizui/plate_heatmap.go:40-53` 漏 `case 6: return 2, 3`，6 孔板错绘为 96 孔；`224-305` 网格缺 `ScrollX` 包装，384 孔与 `402px` 窄屏挤压不可读；
   - `vizui/plate_heatmap.go:391-393` 排除孔硬编码 `"手动排除"`，无原因输入与单步 Undo；
   - `run_lifecycle_ui.go:3466-3472` 静默固定取 `MetricColumns[0]`。
5. **L1 人类真实操作测试矩阵**：
   - `TestPlateHeatmap_FourStatesAndEdgePBSIsolation`：构造含 `sample`、`blank`、`edge_pbs`（带高/低读数）、`overflow`、`missing`、`excluded` 的 96 孔板 → 断言色阶极值不含 `edge_pbs`、统计条全中文（零 `ok/missing/overflow/excluded` 英文原词）、6/24/96/384 孔行列数精确匹配；
   - `TestPlateHeatmap_SelectExcludeWithReasonAndUndo`：点击 `B3` → 填原因「气泡干扰」排除 → 断言 `excluded` 计数 `+1`、色阶重算且落入 `RunWellStatus` → 点恢复或 Undo 恢复原态；
   - `TestPlateHeatmap_MultiMetricExplicitSwitch`：读数含 `OD450` / `OD570` 两列 → 切换指标断言色阶与单孔检查条数值同步切换。

---

### 3.2 `standard_curve` — 标准曲线拟合与反算

1. **真实源码全链路位置**：
   - 后端拟合与反算：`AsterCore/analysis/standard_curve.go:9-655`（`FitStandardCurve` 支持 `ols` / `wls_1_x` / `wls_1_x2` / `4pl`、`fit4PLInternal` + `lm4PL` 阻尼高斯-牛顿、`finalizeFit` 80–120% 回收率区间与 80 点曲线采样、`BackCalculateUnknowns` 含稀释倍数 `StockConc`）、`AsterCore/asterdoc/spec.go:539-566`。
   - UI 可视化组件：`AsterCore/vizui/standard_curve_block.go:17-928`（主视图 + Compact 视图）、`AsterCore/vizui/projection_curve.go:15-451`（旧版 4 密度投影）、`AsterCore/vizui/component_browser.go:42, 449-453`。
   - 编辑器接线与测试：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_ops.go:577-589, 2121-2191`、`composer.go:764-775`、`wave2_widgets_test.go:112-149, 305-345`。
2. **字段与操作清单**：
   - 字段：`Title`、`Metric`、`Unit`（浓度单位）、`Model`（`ols | wls_1_x | wls_1_x2 | 4pl`）、`XScale`（新增：`linear | log10`，4PL 默认 `log10`）、`SourceRef`（可选绑定同文档 `data_table`）、`Points[]`（`Label, X, Y, Excluded`）、`Unknowns[]`（`SampleID, Signal, DilutionFactor`）；派生只读：`Converged, R2, RMSE, CalibrationMin/Max, HasAcceptedRange, LLOQ, ULOQ, EquationText, CurveSamples, ResidualsAligned, RelativeErrorsPctAligned, ReplicateCVs, AmbiguousFit, FitWarnings`。
   - 操作：分段切换拟合模型（`OLS | 1/x | 1/x² | 4PL`）、切换 `线性 | 对数` X 轴、点击标准点芯片切换「纳入 / 剔除」并保留空心叉号审计可见、展开轻量校准点与未知样本数据表增删改或一键绑定上游 `data_table`（显式指定 X/Y 列）、切换未知样本稀释倍数。
3. **后端科学铁律守卫**：
   - **严禁线性近似冒充 4PL / 加权拟合**：`standard_curve_block.go:214, 417-438, 576-659` 仅在 `OLS` 时允许直线计算；`4PL` / `WLS 1/x` / `WLS 1/x²` 必须渲染真实 `CurveSamples`（80 点，4PL 对数均匀采样）与真实模型残差；无提供采样点/残差时诚实说明绝不画伪直线；
   - **80–120% 回收率定量区间与外推阻断**：`standard_curve.go:332-370` 仅当至少 1 个正标准点反算回收率落入 `[80%, 120%]` 时建立 `HasAcceptedRange=true` 与 `[LLOQ, ULOQ]`；零通过点时 `BackCalculateUnknowns` 返回 `no_accepted_range` 且 `UndilutedConc=nil`；落入 `<LLOQ` 或 `>ULOQ` 时按决策 `D-005D-1` 阻断主列外推数值显示；
   - **4PL 诚实诊断与原液浓度守恒**：`standard_curve.go:419-436` 检测平坦跨度、跨度超实测 10×、`EC50` 越界、`|HillSlope| > 5` 并置 `AmbiguousFit=true`（前端必须中文化展示）；`StockConc = UndilutedConc × DilutionFactor` 必须完整呈现；`ReplicateCVs` 展示同浓度复孔 `%CV`。
4. **当前源码实查缺口**：
   - `widget_ops.go:2125-2169` 与 `standard_curve.go:41-43` 对齐错位：排除任一标准点后 `len(fit.Residuals) < len(st.Points)`，导致 `standard_curve_block.go:339` 使 **4PL/WLS 残差图完全消失**（须对排除点也用拟合模型计算 `y - predict(x)` 并按 `Points` 索引完整对齐，供空心叉号残差审计渲染）；
   - `widget_ops.go:2143` 丢弃 `u.StockConc` 与 `u.DilutionFactor`；
   - `standard_curve_block.go:365` 4PL 仍用线性 X 轴，且 `521-555` 用 `interact.CurveNode` 允许拖动篡改标准点实测坐标；
   - `widget_ops.go:2160-2190` 每帧新建 `StandardCurveBlockState` 且走 `emitAnyModuleEdit` 无自回声抑制，且绕过 `v.UnifiedLive`（`widget_ops.go:577-589`）；
   - `standard_curve.go:152-157` 递增 4PL 时把 `bottom` 赋为 `maxY`、`top` 赋为 `minY`，导致 `widget_ops.go:2148` 方程文本出现 `Top < Bot` 反直觉显示（应在展示层或参数规范化中明确高低渐近线并增加多初值 LM 防局部极小）；
   - `standard_curve.go:424-435` 英文 `FitWarnings` 直出前端徽章；
   - `projection_curve.go:132, 223, 266-275, 411` 硬编码线性直线与 `"6 standards"`。
5. **L1 人类真实操作测试矩阵**：
   - `TestStandardCurve_ExcludePointKeeps4PLResidualPlot`：6 点 4PL 曲线点击排除最高浓度离群点 → 断言模型重算、残差图仍存在且被排除点以空心叉号显示、不发生丢焦；
   - `TestStandardCurve_DilutionFactorShowsStockConcAndBlocksExtrapolation`：未知样本 `DilutionFactor=10` 分别落入量程内、`<LLOQ`、`>ULOQ` → 断言量程内精确展示稀释后与 `10×` 原液浓度，`<LLOQ`/`>ULOQ` 主列阻断外推值并显示中文警示；
   - `TestStandardCurve_ModelSwitchOLS_WLS_4PL_NoLinearFabrication`：依次切换 `OLS → 1/x → 1/x² → 4PL` → 断言 4PL 启用 `log10` 轴与 80 点 S 型采样，零英文告警串漏出。

---

### 3.3 `dose_response` — 剂量–反应与动力学曲线

1. **真实源码全链路位置**：
   - 后端算法：`AsterCore/analysis/dose_response.go:9-266`（`AnalyzeDoseResponse` 4PL 拟合与收敛守卫、`AggregateTimeSeries` 动力学聚合）、`AsterCore/analysis/assay_qc.go:8-104`（`ComputeAssayQC` 计算 Zhang `Z'` / `S/B` / `S/N` / `SSMD`）、`AsterCore/asterdoc/spec.go:567-572`。
   - UI 可视化组件：`AsterCore/vizui/dose_response_block.go:15-639`（主视图 + Compact 视图）、`AsterCore/vizui/component_browser.go:43, 454-458`。
   - 编辑器接线与测试：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_ops.go:577-589, 2192-2260`、`composer.go:776-788`、`wave2_widgets_test.go:151-184, 346-384`。
2. **字段与操作清单**：
   - 字段：`Title`、`Mode`（`dose_response | kinetic`）、`XLabel`、`YLabel`、`ErrorBarMode`（新增：`sd | sem`）、`Arms[]`（每臂独立携带 `GroupName, ColorIdx, Converged, ConvergenceErr, IC50Text, IC50Type, R2, Bottom, Top, HillSlope, ExtrapolatedIC50, IncompletePlateau, AmbiguousFit, CurveSamples[], Points[]`）、可选 `AssayQC`（`ZPrime, ZPrimeGrade, SignalToBackground, SignalToNoise, SSMD`）、`ReadOnly`。
   - 操作：分段切换 `剂量–反应 | 动力学`、切换误差棒 `均值 ± SD | 均值 ± SEM`、悬停数据点显示精确 `(剂量/时间, n, 均值, SD, SEM)`、展开轻量多臂数据录入表或绑定上游 `data_table`（显式指定剂量/时间列、响应列、分组列）、可选指定阳性/阴性对照臂实时计算 `Z'` 窗口质控。
3. **后端科学铁律守卫**：
   - **收敛与可识别性硬守卫**：`dose_response.go:145-159` 强制要求 `≥ 4` 个不同正剂量且动态范围 `(maxMean - minMean) ≥ 20% × maxAbsMean`；若拟合得到的 `IC50` 落于 `[minPosDose, maxPosDose]` 之外，强制置 `Converged=false`、`IC50=nil`、`ExtrapolatedIC50=true` 并以空心圆点+预警条声明「拟合未收敛 · 暂不输出 IC50」，**绝不捏造 IC50**；
   - **Prism 级诚实诊断（按每臂独立评估）**：`dose_response.go:169-206` 独立检查每条臂的最低/最高剂量距渐近线偏差 `>15%`（`IncompletePlateau`）、`|HillSlope| > 5` 或跨度异常（`AmbiguousFit`），逐臂明示；
   - **真 `log₁₀(剂量)` 对数轴与 0 剂量断轴**：`dose_response_block.go:113-187, 279-282` 剂量模式强制 `log₁₀` 轴，若含 `Dose == 0` 溶剂对照则在最左单独开辟虚线断轴锚点，绝不把 `0` 丢进 `log(0)`；
   - **窗口质控 `Z'` 零猜测**：`assay_qc.go:27-103` 要求阳/阴对照各 `n ≥ 2` 且均值差 `> 0`，计算 `Z' = 1 - 3(SD_p + SD_n)/|μ_p - μ_n|`，分档为中文「优秀 (≥0.5) / 临界 (0–0.5) / 不可用 (≤0)」。
4. **当前源码实查缺口**：
   - `dose_response_block.go:41, 285-309` 与 `widget_ops.go:2243-2255` 把 `CurveSamples` 和所有诊断标志放在块级并仅取 `ai == 0`，导致 **2+ 臂时 Arm 1/2/… 无拟合 S 曲线且丢全部诊断警告**；
   - `widget_ops.go:2220, 2241` 将每点 `XLabel` 错赋为轴名 `st.XLabel`，明细行全部重复打印 `"浓度: ..."`；
   - `widget_ops.go:2192-2260` 从未调用 `analysis.ComputeAssayQC`，也未设置 `st.ReadOnly = v.ReadOnly`（只读态切模式仍会调用 `emitAnyModuleEdit` 写盘！）；
   - `dose_response_block.go:453-455` 仅用 `arm.Points[0].N` 代表整臂样本量；`428-443` 固定总宽 `384px` 无 `ScrollX` 在 `402px` 移动端溢出；
   - `dose_response_block.go:233, 400, 406` 直出英文 `ConvergenceErr`、`relative`、`excellent/marginal/unusable`。
5. **L1 人类真实操作测试矩阵**：
   - `TestDoseResponse_MultiArmIndependentCurvesAndWarnings`：双臂（Arm 0 收敛、Arm 1 收敛但平台未完备、Arm 2 平坦响应）→ 断言 Arm 0 & Arm 1 各自绘制独立平滑 4PL 曲线，Arm 1 独立报「平台未完全收敛」，Arm 2 `IC50=nil` 显示「未收敛」且为非实心点；
   - `TestDoseResponse_ReadOnlyModeBlocksWrite`：`ReadOnly=true` 下点击切换模式不触发 `.md` 写回；
   - `TestDoseResponse_AssayQCZPrimeAndMobileNoOverflow`：配置阳/阴对照臂断言中文 `Z'` 评级正确；`402×874` 视口下汇总表零溢出。

---

### 3.4 `group_compare` — 独立样本统计比较与 qPCR ΔΔCt 定量

1. **真实源码全链路位置**：
   - 后端算法与模型：`AsterCore/analysis/compare.go:10-873`（`ComputeDeltaDeltaCtWithOptions`、`CompareGroups`、`welchTTest`、`pairedTTest`、`mannWhitneyUTest`、`oneWayANOVA`、`regularizedBeta`）、`AsterCore/asterdoc/group_compare.go:10-345`（`GroupCompareModel`、`BlindRedactedView`、`UnblindGroupCompare`、`EvaluateGroupCompare`、`ToBlockMap`/`ParseGroupCompare`）。
   - UI 可视化组件：`AsterCore/vizui/group_compare_block.go:17-266`、`AsterCore/vizui/component_browser.go:76, 521-526`。
   - 编辑器接线与运行态：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave5_editors.go:380-413`（`renderGroupCompare`）、`wave5_run_lifecycle.go:77-83, 217-231, 336-347, 642-660`（Run 预检、完成门禁与 `UnblindRunGroupCompare`）、`widget_tables.go:3250-3253`、`composer.go:1034-1041`。
2. **字段与操作清单**：
   - 字段：`ID`、`Title`、`SourceRef`（关联 `group_table` / `factorial_matrix` / `data_table` / `randomization_blinding`）、`CompareMode`（`ddct_qpcr | group_metric`）、`TestKind`（`auto | welch_t | paired_t | mann_whitney | one_way_anova`）、`TestScale`（`delta_ct | fold_change`）、`AmplificationEfficiency`（默认 `2.0`）、`ControlGroup`、`ReferenceGene`、`TargetGene`、`MetricUnit`、`Blinded`、`UnblindAudit[]`（`UnblindedAt, Operator, Reason`）、`Rows[]`（`Group, SampleID, PairID, Gene, IsReference, TechnicalRepID, Value`）。
   - 操作：切换分析模式（qPCR ΔΔCt / 常规组间比较）、显式选择对照组/内参基因/靶基因/检验尺度/扩增效率 `E`、切换假设检验方法、展开数据录入表或从上游 `data_table` 拉取实测行、盲态下填写操作人与**必填解盲原因**执行审计解盲（设计态写 `.md`，Run 态写 `ScientificRun` + 偏差日志）、查看独立单位均值散点与误差棒几何图。
3. **后端科学铁律守卫**：
   - **防伪重复铁律（`Repeats ≠ n`）**：`compare.go:406-446` 强制每行必填 `SampleID`，默认先按 `(Group, SampleID)` 对技术复孔求均值得到**独立生物学实验单位**后再执行统计检验；若总测点数 `> 独立单位数` 且最小组 `n < 3`，明确输出 `PseudoReplicationWarn`；前端配合 `geo.DotMatrix` 几何呈现「独立单位 × 技术复孔」层级；
   - **qPCR ΔΔCt 科学规范**：默认在正态对称的 `ΔCt` 尺度做假设检验（而非偏态 `2^-ΔΔCt`），显式声明扩增效率假设 `E`（必须 `> 1.0`），检测到多个非内参靶基因且未显式指定 `TargetGene` 时硬阻断禁止跨基因池化（`compare.go:227-234`）；
   - **统计不可估计诚实降级**：组内方差为 0 或生物重复 `n < 2` 时 `Estimable=false` 明确给出不可估计原因，严禁输出虚假 `p=0.0000` 或 `p=1.0`；`paired_t` 严禁按数组下标盲配，必须显式匹配 `PairID`（`compare.go:589-609`）；
   - **盲态保护与审计留痕**：`Blinded == true` 时对 UI 与 AsterNous AI 统一提供 `BlindRedactedView()`（组名脱敏为 `盲组 A/B`，样本号脱敏为 `样本-01/02`）；解盲必须填写非空 `Reason` 并追加不可变 `UnblindAudit` 时间戳记录（与 [FS-2026-005C](FS-2026-005C-sciblocks-design-matrix.md) 的 `randomization_blinding` 保持同一审计契约）。
4. **当前源码实查缺口**：
   - `AsterCore/asterdoc/group_compare.go:184-191` 构造 `analysis.DeltaCtInput` 时**漏传 `PairID: r.PairID`**，导致 qPCR 模式下 `Paired t` 100% 失败；
   - `wave5_editors.go:401` 令 `st.ReadOnly = v.ReadOnly || !editableDesign`，导致 **Run 模式下无法切换检验或审计解盲**，且未将 `st.OnUnblindAudit` 接线到 `UnblindRunGroupCompare`；
   - `AsterCore/analysis/compare.go:238-240` 在 `ControlGroup == ""` 时静默取 `groupOrder[0]`（须按 `D-005D-5` 改为显式校验）；
   - `AsterCore/analysis/compare.go:691-749` `mannWhitneyUTest` 在极小样本（如 `n1=1, n2=1` 或 `n < 5`）下直接套用连续性校正正态近似且 `Estimable` 恒为 `true`，需补小样本不可估计守卫或精确提示；
   - `vizui/group_compare_block.go:97, 102, 107, 109, 150, 234, 257` 混用英文原始枚举（`delta_ct`、`Display Mask`、`Unit n=`、`Welch t-test requires...`）；无模式/对照组/基因配置 UI 与数据行编辑入口；解盲输入未挂 `guardTextInputIME` 且未与标签原子成组。
5. **L1 人类真实操作测试矩阵**：
   - `TestGroupCompare_QPCRPairedTPropagatesPairID`：录入含 `PairID` 的配对 qPCR 数据选 `paired_t` → 断言 `PairID` 正确透传并算出精确配对 `t` 与 `p`；
   - `TestGroupCompare_PseudoReplicationGuardAndBlankControlBlocked`：每组 2 个独立样本各 4 复孔（共 16 测点）→ 断言检验以 `n=2` 计算且触发防伪重复警示；未指定 `ControlGroup` 时硬阻断不静默猜第 0 组；
   - `TestGroupCompare_RunModeAuditedUnblind`：在 Run 模式空原因点解盲被拦截 → 填写原因后解盲成功、真实组名显现、写入 `UnblindAudit` 与 `RunDeviation`，盲态下 `BlindRedactedView` 零泄漏原始组名与样本前缀。

---

### 3.5 `data_table` — 结构化定量数据表（列表 / 孔板矩阵 / XY 曲线三视图）

1. **真实源码全链路位置**：
   - 后端 Schema 与读数校验：`AsterCore/asterdoc/spec.go:426-472`（列唯一性、UCUM 单位、`min/max`、`formula` 校验）、`AsterCore/asterdoc/readout.go:8-138`（`missing_reasons`、`source_kinds`、`table_columns`）。
   - 编辑器三视图与导入导出：`AsterLab/prototypes/mygo-run/internal/asterdoc/widget_tables.go:2073-3222`（`renderUnifiedDataTable`、状态分类与筛选 `classifyDataTableToken` / `dataTableRowQualifier` / `renderDataTableStateFilterPills`）、`3223-4055`（经典 `renderDataTable` 与移动端卡片 `renderMobileDataTableCards`）、`4335-4650`（8×12 孔板矩阵视图 `renderDataTableMatrix`）、`6170-6900`（XY 曲线视图 `extractXYCurveSeries` / `renderDataTableXYCurve`）、`wave2_widgets_test.go:199-277`。
   - 组件目录与导出：`AsterCore/vizui/component_browser.go:44, 618-627`、`pdf_sheet.go:923`、`component_export.go:591`。
2. **字段与操作清单**：
   - 字段：`ID`、`Title`、`SchemaID`、`Endpoint`、`Layout`（`rows | matrix | xy_curve`）、`ContainerRef`（绑定 `plate` ID）、`SourceRef`（`"" | "@groups" | "@plate.<id>"`）、`Columns[]`（`key, label, value_kind [text|number|categorical|formula], unit, min, max, formula, axis [y|y2]`）、`Rows[]`、`CurveConfig`（`x_col, x_scale, y_scale, group_col, y_axes, ref_lines, events`）、`ImportBatches[]`、`OverwriteHistory[]`。
   - 操作：三视图切换（列表 / 孔板矩阵 / XY 曲线）、四态过滤胶囊（`全部 | 正常 | 缺失·<LOD | 异常·排除`）、列头点击 Popover 配置（列名 / 类型 / 单位 / 公式 / 阈值 / 删列）、剪贴板粘贴 TSV/CSV 或 8×12 酶标仪矩阵（含脏值容错预检确认条）、导入本地仪器文件（`.csv/.tsv/.xlsx`）、一键导出/复制原始数据（`.pzfx` / `.xlsx` / Tidy `.csv`）、Run 态逐行修饰状态与「保存本表数据」提交。
3. **后端科学铁律守卫**：
   - **与 GFM 表格清晰边界**：普通叙述性 Markdown 表格归 [FS-2026-002](FS-2026-002-gfm-table-editor.md)；凡带科学列类型、UCUM 单位、公式列、阈值检查、四态缺失/溢出标记、孔板矩阵联读、多批次导入留痕或 `.pzfx` 导出的结构化读数一律归 `data_table@1`；
   - **状态标记完备性**：严格保留 `ok`（正常）、`below_lod`（`<LOD`）、`no_amplification`（未扩增）、`above_uloq`（`>ULOQ`）、`overflow`（溢出）、`missing` / `not_detected`（缺失）、`excluded` / `invalid`（已剔除孔）语义分类，绝不将缺失/未扩增静默转写为 `0`；
   - **多板/多列歧义显式指定**：文档存在 `≥2` 块 `plate` 且未指定 `container_ref` 时禁止隐式绑定第 0 块板（`widget_tables.go:2086-2104`）；存在 `≥2` 个数值列时，在矩阵导入或曲线绘图前必须显式指定目标列并持久化，绝不静默覆盖第 0 列；
   - **仅导出原始数据原则**：`.pzfx` / `.xlsx` / Tidy `.csv` 导出严格交付原始读数与 `excluded` 标记，记录 `import_batches` 与 `overwrite_history` 审计留痕。
4. **当前源码实查缺口**：
   - `widget_tables.go:2387-2391` 多板文档中 `pl == nil` 时菜单直接隐藏孔板绑定入口，缺少「选择目标孔板」显式子菜单，导致多板场景无法通过 UI 关联孔板；
   - `widget_tables.go:2125-2131, 2238` 多数值列时默认把剪贴板 8×12 矩阵导入写入 `numericCols[0]`，未在多列时强制确认目标写入列；
   - `widget_tables.go:2547-2760` `renderUnifiedDataTable` 缺少外层 `ScrollX` 与 `402px` 移动端卡片视图（经典路径 `3467` 虽有卡片视图，但单缓冲统一模式被绕过），且 `2571` 在渲染体内直接 `ui.NewSignal`（违反 MyGo 响应式池化规范）；
   - `widget_tables.go:2143` `syncRowEdit` 调用 `emitAnyModuleEdit` 而非 `emitModuleSelfEdit`，连续输入表格单元格触发外层重建丢焦；
   - `widget_tables.go:6569-6583, 6686-6715` `renderDataTableXYCurve` 的 X 列与 `lin/log10` 切换仅写临时草稿，未持久化到 `curve_config`；且 `lin`/`log10` 按钮标签含英文缩写。
5. **L1 人类真实操作测试矩阵**：
   - `TestDataTable_MultiPlateExplicitPickerAndNoSilentZero`：文档含 2 块 96 孔板 → 断言未绑定时不静默取第 0 板，菜单列出全部可选孔板，选定 `plate-2` 后 `container_ref` 精确写入并激活矩阵视图；
   - `TestDataTable_Dirty8x12ClipboardImportPreviewAndCommit`：剪贴板粘贴含 `OVRFLW` / `NA` 的 8×12 矩阵 → 断言弹出脏值确认条、多数值列要求确认目标列、确认后有效数与异常标记无损落盘；
   - `TestDataTable_InlineEditNoFocusLossAndCurveConfigPersist`：连续键入多列单元格（含中文 IME 与小数点）0 次丢焦；切 XY 曲线改 `对数` 轴并持久化，重载 `.md` 后配置完整还原。

---

### 3.6 `image_compare` — 多条件显微图像对照

1. **真实源码全链路位置**：
   - 后端模型与校验：`AsterCore/asterdoc/image_compare.go:10-389`（`ImageROIBox`、`ImagePanelSlot`、`ImageCompareModel`、`ComputeScaleBarSpec`、`ParseImageCompareFromAttachment` / `SerializeImageCompareToAttachment`、`ValidateImageCompare`）。
   - UI 可视化组件：`AsterCore/vizui/image_compare_block.go:14-608`（4 密度 `micro/small/medium/large`、桌面分面矩阵、移动端通道筛选堆叠、非破坏性 ROI 与比例尺叠加）、`AsterCore/vizui/component_browser.go:54, 686-691`。
   - 编辑器接线、灯箱与运行态：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave3_editors.go:60-84, 357-455`（`storeExternalBlob` / `readExternalBlob` / `renderImageCompare`）、`widget_figure.go:717-796`（暗房灯箱）、`wave3_run_lifecycle.go:11, 45-51, 149-166, 404-633`（`CaptureRunImageSlot`、`AmendRunImageSlot`、`AddRunImageROI`、`MarkRunImageSlotStatus`）。
2. **字段与操作清单**：
   - 字段：`Title`、`ContainerRef`、`RowDimension`（`condition | sample`）、`ColDimension`（`channel | timepoint`）、`Conditions[]`、`Channels[]`、`DefaultScaleBarUm`、`Slots[]`（`SlotID, SampleID, Group, Condition, Timepoint, Channel, FOVIndex, OrigName, AssetPath, SHA256, SizeBytes, WidthPx, HeightPx, UmPerPixel, ScaleBarUm, ExposureMs, Objective, ROIs[], Status [empty|captured|missing|abnormal], MissingReason, Confirmed`）。
   - 操作：设计态增删/重命名条件组与通道、从本地文件或 AsterLab 图库（`FE-2026-013`）导入图像、拖拽调整/新增/删除非破坏性 ROI 框、编辑物理标定（`µm/px`、标尺长度、物镜、曝光 ms）、多视野 `FOV 1/2/3` 切换胶囊、标记视野缺失/异常并填原因、点击任一图槽打开暗房灯箱（支持同组联动缩放对比）、Run 态确认归档与带原因更正（`Amend`）。
3. **后端科学铁律守卫**：
   - **比例尺物理绑定与真实绘制区校准**：`ComputeScaleBarSpec`（`image_compare.go:92-112`）严格由 `ScaleBarUm / UmPerPixel / WidthPx` 推导比例；渲染层必须基于 `ui.Contain` 计算后的**实际图像渲染矩形 `imgRect.W`**（而非外框 `r.W`）绘制标尺，确保任意宽高比下物理长度 100% 精确；同一对照面板内出现不同 `UmPerPixel` 时强制触发 `IMG-SCALE-MISMATCH` 警示；
   - **同通道曝光一致性守卫**：`ValidateImageCompare`（`image_compare.go:366-378`）检测同一 `Channel` 下不同组别 `ExposureMs` 偏差 `> 0.5 ms` 即报 `IMG-EXPOSURE-MISMATCH`，防范单独拉亮对照组/实验组掩盖差异；
   - **`> 2 MiB` 强制外部内容寻址与 SHA-256 完整性**：`wave3_run_lifecycle.go:11, 434-436` 强制 `> 2 MiB` 原图落 `ExternalAttachmentStore` 并写入 64 位 SHA-256（缺哈希报 `IMG-SHA-MISSING` 阻断级错误）；所有 ROI 仅为归一化 `[0..1]` 叠加坐标，永不篡改原图字节；
   - **已确认图槽不可静默覆写**：`Confirmed == true` 的已采集槽位禁止直接覆盖或标缺失，仅允许经 `AmendRunImageSlot` 填写必填原因并记录前后 SHA-256 审计链。
4. **当前源码实查缺口**：
   - **物理比例尺失真（高危）**：`image_compare_block.go:470, 499` 在 `ui.Contain` 缩放后仍以 `r.W` 乘 `BarFraction` 画标尺，宽图/竖图产生黑边时标尺严重偏长；
   - **多 FOV 静默丢图**：`image_compare_block.go:370-373` 用 `sl.Condition+"::"+sl.Channel` 扁平 map 索引，同条件多视野/多样本被静默覆盖；
   - **主线程同步 IO 与解码**：`wave3_editors.go:405-413` 在 `LoadImage` 内同步读盘、验 SHA-256 与 `ui.DecodeImage`，`> 2 MiB` TIFF 卡顿掉帧；
   - **MIME 硬编码**：`wave3_run_lifecycle.go:455` 无论文件后缀一律传 `"image/png"`；
   - **交互能力不完整**：无条件/通道重命名与删除、无 `UmPerPixel`/`ExposureMs`/`Objective` 参数表单、无 ROI 拖拽/缩放/删除、无点开暗房灯箱（`FE-2026-013`）入口、桌面多通道矩阵缺 `ScrollX` 容器，且 `image_compare_block.go:454` 在 `darkTok` 暗房卡内混用了浅色外层 `tok` 徽章、`459-508` 存在多处裸数字尺寸常量。
5. **L1 人类真实操作测试矩阵**：
   - `TestImageCompare_ScaleBarMatchesContainedImageRect`：导入 `1000×2000` 竖图（`0.5 µm/px`，`50 µm` 标尺 → 占图宽 10%）渲染于 `240×116` 视口 → 断言标尺像素宽精确等于 `imgRect.W × 0.10`（而非 `240 × 0.10`）；
   - `TestImageCompare_Large2MiBExternalSHAAndExposureMismatch`：导入 `2.5 MiB` 原图并注入同通道不同曝光（`50 ms` vs `120 ms`）→ 断言走外部存储且写 64 位 SHA-256、触发曝光不一致警告；尝试直接覆盖已确认槽被拒，经 `Amend` 填原因成功并留前后哈希；
   - `TestImageCompare_MultiFOVPreservedAndAsyncDecode`：同一 `(Control, DAPI)` 含 `FOV 1` 与 `FOV 2` → 断言双视野均可切换浏览零丢失；异步加载不阻塞首帧渲染。

---

### 3.7 `quantitative_canvas` — 定量二维物理标尺画布

1. **真实源码全链路位置**：
   - 后端模型与硬守卫：`AsterCore/asterdoc/wave6_structures.go:142-277`（`QuantShape`、`QuantCanvasModel`、`QuantCanvasEval`、`EvaluateQuantCanvas`、`ToBlockMap`/`ParseQuantCanvasFromAttachment`）。
   - UI 可视化组件：`AsterCore/vizui/wave6_blocks.go:736-794`（`QuantCanvasState`、`RenderQuantCanvasBlock`、`RenderQuantCanvasContent`）、`AsterCore/vizui/component_browser.go:91, 603-608`。
   - 编辑器接线与运行态：`AsterLab/prototypes/mygo-run/internal/asterdoc/wave6_editors.go:371-401`（`renderQuantCanvas`）、`wave6_run_lifecycle.go:98-106`（Run 预检）、`184-193`、`258-269`（完成门禁）、`330-347`（`CalibrateRunQuantCanvas`）、`405-411`（`ConfirmRunWave6ExecutionFlag`）。
2. **字段与操作清单**：
   - 字段：`ID`、`Title`、`CanvasWidthMM`、`CanvasHeightMM`、`Unit`（`mm | µm`）、`PixelCalibrated`、`PxPerMM`、`BgAssetPath` / `BgSHA256`（新增可选底图，如培养皿抑菌圈/划痕实拍图）、`Shapes[]`（`ID, Label, ShapeKind [circle|rect|caliper_line], XMM, YMM, WidthMM, HeightMM, X2MM, Y2MM, DiameterMM, MeasuredMM, Confirmed`）。
   - 操作：设定画布物理尺寸与单位（`mm` / `µm`）、可选导入实拍底图（`>2 MiB` 同走外部 SHA-256）、**两步比例尺标定**（在画布上拖出已知参考线段并输入实际物理长度 → 自动算得 `PxPerMM` 并置 `PixelCalibrated=true`）、选择工具（`两点卡尺 | 圆形抑菌圈 | 矩形区域`）在 1:1 物理网格上放置/拖动并实时读取物理长度/直径/面积、单对象确认与删除。
3. **后端科学铁律守卫**：
   - **未校定标尺硬阻断物理读数**：`wave6_structures.go:202-204` 强制当 `!m.PixelCalibrated || m.PxPerMM <= 0` 时，任何 `MeasuredMM > 0` 立即触发阻断错误（Run 预检 `wave6_run_lifecycle.go:101-104`、完成门禁 `259-263` 与执行确认 `406-408` 三道硬闸门全面拦截），**绝不允许在未校定像素比例尺下输出虚假 mm/µm 测量值**；
   - **物理边界越界硬阻断**：`wave6_structures.go:198-201` 校验全部几何对象严格位于 `[0, CanvasWidthMM] × [0, CanvasHeightMM]` 内（升级后按 `circle` 圆心±半径、`rect` `X+W`/`Y+H`、`caliper_line` 双端点分别精确判定），并返回完整 `BlockingIssues[]` 列表不再互相覆盖；
   - **手势与外层编辑器严格隔离**：画布内标尺拖动与卡尺绘线期间依据 [XC-2026-005](XC-2026-005-inline-block-gesture-arbitration.md) 持有局部指针捕获锁，绝不触发外层文档选字或块高度震荡。
4. **当前源码实查缺口**：
   - `vizui/wave6_blocks.go:751-794` **完全没有 2D 物理画布绘制与交互**：仅渲染标题徽章和纯文本列表，既不画标尺网格，也不画几何图形，甚至未展示 `MeasuredMM` 与坐标，无任何校准或增删图形控件；
   - `wave6_editors.go:378, 393` **缓存签名字段名写错**：引用不存在的 `data["measurements"]`（实际存于 `data["files"]`），导致外部/Undo/Run 变更后画布视图永远不刷新；
   - `wave6_structures.go:143-152, 198-205` `QuantShape` 缺 `WidthMM/HeightMM/X2MM/Y2MM` 字段（无法真正表达 `rect` 和 `caliper_line`），且 `BlockingIssue` 为单字符串，多条阻断同时存在时静默丢失前几条。
5. **L1 人类真实操作测试矩阵**：
   - `TestQuantCanvas_UncalibratedBlocksPhysicalReadout`：未校准（`PixelCalibrated=false`）画布尝试录入或确认物理测距 → 断言 UI 禁用读数输出并提示先完成两点标尺标定，后端 `EvaluateQuantCanvas` 与 `ConfirmRunWave6ExecutionFlag` 均硬阻断；
   - `TestQuantCanvas_CalibrateDrawCaliperAndBoundsGuard`：拖出 100px 参考线输入 `10 mm` → 断言 `PxPerMM = 10` 解锁测距 → 绘 `150px` 卡尺精确读出 `15.0 mm` → 拖出 `90×90 mm` 边界触发越界阻断；
   - `TestQuantCanvas_CacheSigUpdatesOnFilesEdit`：通过外部补丁或 `Ctrl+Z` 修改 `files` 中的校准值与图形坐标 → 断言 `renderQuantCanvas` 缓存签名立即命中刷新。

---

## 4. 中环内核与前端八维完备契约

### 4.1 核心架构接口、缓存规范与性能预算

```go
// 1. AsterCore/vizui/plate_heatmap.go — 补齐孔角色与多指标显式选择
type PlateHeatmapWell struct {
    WellID        string
    Role          string   // "sample" | "blank" | "edge_pbs" | "positive_control" | "negative_control" | ...
    GroupID       string
    GroupName     string
    SampleID      string
    Value         *float64
    RawValue      string
    Status        string   // 内部规范态: "ok" | "missing" | "overflow" | "excluded"（UI 层统一映射中文）
    ExcludeReason string
}

// 2. AsterCore/vizui/dose_response_block.go — 曲线采样与诚实诊断下沉至每条臂
type DoseResponseArm struct {
    GroupName         string
    ColorIdx          int
    Converged         bool
    ConvergenceErr    string
    IC50Text          string
    IC50Type          string
    Bottom            float64
    Top               float64
    HillSlope         float64
    R2                float64
    ExtrapolatedIC50  bool
    IncompletePlateau bool
    AmbiguousFit      bool
    CurveSamples      []CurvePlotPoint // 每臂独立 100 点对数采样
    Points            []DoseSummarySpec
}

// 3. AsterCore/vizui/standard_curve_block.go — 补齐稀释原液浓度与对齐残差
type UnknownReadoutSpec struct {
    Label          string
    Signal         float64
    DilutionFactor float64
    UndilutedConc  *float64
    StockConc      *float64 // UndilutedConc × DilutionFactor
    Flag           string   // "ok" | "<LLOQ" | ">ULOQ" | "out_of_domain" | "no_accepted_range" | "not_converged"
}

// 4. AsterLab/prototypes/mygo-run/internal/asterdoc — 统一组件级状态缓存与异步图像解码
type asyncImageSlotEntry struct {
    AssetPath string
    SHA256    string
    Loading   bool
    Err       string
    Img       ui.ImageSource
    NaturalW  int
    NaturalH  int
}
```

| 性能 / 安全指标项 | 目标预算（P95） | 保证机制 |
|---|---|---|
| 384 孔板 `plate_heatmap` 渲染与选孔重绘 | `≤ 8 ms` | 独立 `st.Rev` Signal + `ScrollX` 容器 + 局部重绘 |
| `standard_curve` 4PL（16 标点）LM 拟合与 80 点采样 | `≤ 2 ms` | 纯 Go 阻尼高斯-牛顿（≤500 次迭代 + 多初值收敛保护），结果按输入哈希缓存 |
| `dose_response` 6 臂并行 4PL + `ComputeAssayQC` | `≤ 6 ms` | 独立组件状态缓存（根治 `widget_ops.go:2160, 2195` 每帧重建），输入未变 0 重算 |
| `image_compare` 8 张 `5 MiB` 显微 TIFF 缩略图加载 | 首帧 `< 16 ms` | 后台 goroutine 校验 SHA-256 + 缩略分桶解码 + `c.Post` 回主线程；灯箱按需全分辨率解码 |
| 1,000 行 `data_table` 过滤与 XY 曲线绘制 | `≤ 12 ms` | 按状态计数缓存 + 曲线边界预计算，严禁在渲染体内裸建 `ui.NewSignal` |

### 4.2 `5+N` 有限状态机（全族 7 组件统一契约）

1. **`Ideal`（理想完备态）**：数据/图像齐全、模型收敛、比例尺已校定，完整渲染几何可视化、定量指标与审计标记；
2. **`Loading`（异步处理态）**：`> 2 MiB` 显微图解码、SHA-256 验真、仪器 `.xlsx` 解析与 `.pzfx` 导出时显示卡片局部轻进度，绝不锁死文档其余区域；
3. **`Partial`（部分有效 / 降级态）**：部分孔位缺失/溢出/排除、部分臂未收敛、部分标准点被剔除、部分图槽未采集或未校准时，**有效部分正常呈现，异常部分独立标记并阻断虚假汇总**；
4. **`Empty-FirstRun`（诚实空态）**：新建空白组件零伪造示例点，居中给出清晰短引导（「录入数据 / 绑定上游数据表 / 导入图像」）；
5. **`Empty-Filter`（筛选无命中）**：`data_table` 状态筛选（如仅看 `异常·排除`）或移动端 `image_compare` 通道筛选无结果时显示「当前筛选下无记录」+ 一键「显示全部」；
6. **`Empty-UnboundAmbiguous`（多板/多列歧义待指定）**：存在 `≥2` 块孔板或 `≥2` 数值列未指定时，呈现显式选择器卡片而非静默取第 0 项；
7. **`Blocked-Scientific`（科学红线硬阻断态）**：未收敛 `IC50`、零通过回收率标准点（`no_accepted_range`）、未标定 `PxPerMM` 物理画布、配对检验缺 `PairID`、qPCR 多靶基因未指定、已确认图槽防覆盖，一律以克制中文阻断条说明原因与修复出口；
8. **`Stale-Callback`（过期回调丢弃）**：异步图像解码或文件导入回调携带单调 `reqID` 与模块 `rev`，切换文档/删除块/替换图槽后自动丢弃旧回调。

### 4.3 交互、焦点、中文 IME 与手势仲裁（引用 `XC-2026-005`）

- **单缓冲防丢焦（遵循 `FS-2026-005` §3.1）**：7 组件全部接入模块级 `cachedState` 与 `emitModuleSelfEdit`，杜绝自身写回引发外层 `inlineBlocksRevSig` 整树重建与 `Buffer.Reset` 抢焦；所有数值输入使用本地草稿 Signal + `Blur`/`Enter` 规范化写回，绝不吞掉用户正在输入的 `"0."` 或负号。
- **中文 IME 护栏**：`data_table` 单元格、`group_compare` 解盲原因/操作人、`plate_heatmap` 排除原因、`image_compare` 条件/通道/缺失原因、`quantitative_canvas` 标注名称全部挂 `guardTextInputIME`，组合态（`Composing() == true`）下不响应 `Enter` 提交或 `Esc` 误退。
- **内部指针手势 vs 外层拖选仲裁（单一权威见 [XC-2026-005](XC-2026-005-inline-block-gesture-arbitration.md)）**：
  - `plate_heatmap` 点选孔位、`image_compare` ROI 拖拽、`quantitative_canvas` 标尺与卡尺拖绘、`data_table` XY 曲线悬停探针均在 `PointerDown` 命中内部交互区时申请局部手势会话锁，禁止触发外层编辑选字；
  - 鼠标从块外跨块拖选经过任意本族组件时，严格执行拖拽期高度锁（`H_view` 不变 + 顶部半透明整块选区遮罩），0 次 60Hz 震荡。
- **`Esc` 退栈顺序**：暗房灯箱 / 标尺绘线取消 → 列设置 Popover / 脏矩阵预览条 / 右键菜单 → 单元格内编辑退回只读展示 → 清除选孔/选中图形。

### 4.4 防御式 MyGo 布局（4 视口 × 4 主题）

| 视口 / 主题 | 布局与视觉契约 |
|---|---|
| **`3.2K` / `1440px`（宽桌面）** | `plate_heatmap` 96 孔满宽等比排布；`standard_curve` 曲线+残差同井对齐；`image_compare` 多通道分面矩阵并排对比；`quantitative_canvas` 左 1:1 物理画布 + 右侧参数/对象清单 |
| **`960px`（窄桌面 / 分屏）** | `plate_heatmap` 384 孔、`data_table` 宽表、`image_compare` `≥4` 通道矩阵、`dose_response` 汇总表全部外包 `ScrollX` + 卡片顶层 `Overflow(Clip)`；所有 `Label + Input` 封装为原子 `Row` 绝不孤立折行 |
| **`402×874`（移动端）** | `data_table` 统一启用垂直字段卡片（`UnifiedLive` 补齐 `renderMobileDataTableCards`）；`image_compare` 启用顶部通道筛选胶囊 + 单列暗房图卡；`plate_heatmap` 缩紧孔高且支持横滑；`quantitative_canvas` 切换为上下布局（画布上置 + 对象列表下置）；所有触控热区 `≥ 44px` |
| **4 套主题（默认 / 暖纸 / 冷灰 / 纯黑）** | 100% 使用 `theme.GetTokens(c.Theme())` 与 `tokens.CategoricalPalette(tok.Dark)`，清除 `image_compare_block.go` 内裸数字与 `darkTok`/`tok` 混用；所有数值、坐标、p 值、R²、SHA-256 前缀统一 `FontFeatures("tnum")`；数值与单位间保留 1 空格（`50 µm`、`100 ms`、`4 °C`） |

### 4.5 文案与权威词汇红线

- **彻底清零英文原始枚举与内部编号**：
  - 清除前端界面中所有 `SC-24..SC-32` 编号（仅 `DebugMode == true` 时允许角标展示）；
  - `plate_heatmap` 枚举统一映射为：`有效`、`缺失`、`溢出`、`已排除`、`边缘护城河 (PBS)`；
  - `standard_curve` / `dose_response` 诊断全面中文化：`外推 IC50`、`平台未完全收敛`、`拟合存在歧义（斜率过陡/跨度异常）`、`剂量不足（至少需要 4 个不同正浓度）`、`响应平坦（动态范围 < 20%）`、`相对 IC50`、`Z' 优秀 / 临界 / 不可用`；
  - `group_compare` 统一中文状态：`盲态脱敏中`、`已审计解盲`、`检验尺度：ΔCt / 倍数变化`、`独立样本 n=3（共 6 复孔）`、`Welch t 检验 / 配对 t 检验 / Mann-Whitney U / 单因素方差分析`；
  - `data_table` 坐标轴切换统一 `线性 | 对数`（替代 `lin | log10`）。

### 4.6 横向兄弟组件清扫表（Horizontal Sibling Sweep）

| 兄弟表面 / 文件 | 需同步对齐的同类隐患 | 状态 |
|---|---|---|
| `AsterCore/vizui/projection_curve.go:132, 223, 266-275, 411` | 清除硬编码线性回归直线、极值冒充 LLOQ/ULOQ 与 `"6 standards"`，统一消费真实 `CurveSamples` 与 `HasAcceptedRange` | `[ ]` 待实施 |
| `AsterCore/vizui/wave6_blocks.go:349-354`（`RandomizationState`） | 与 `group_compare_block.go:141-146` 共用同一「操作人 + 必填原因」原子解盲组件与 IME 护栏 | `[ ]` 待实施 |
| `AsterLab/.../internal/asterdoc/widget_ops.go:577-589, 2121-2260` | 将 `standard_curve`、`dose_response`、`serial_dilution` 全部纳入 `v.UnifiedLive` 外壳 + 组件级缓存 + `emitModuleSelfEdit` | `[ ]` 待实施 |
| `AsterLab/.../internal/asterdoc/wave6_editors.go:96-401` | 全面复核 9 个 Wave 6 缓存签名 `sig`（重点修复 `quantCanvas` 错取 `data["measurements"]`，以及 `cryoBox`/`cultureDish`/`animalCage` 仅含 `len(Slots)` 漏检字段修改） | `[ ]` 待实施 |
| `AsterLab/.../internal/asterdoc/widget_figure.go:717-796` | 将 `renderDarkroomFigureLightbox` 抽象复用到 `image_compare` 单槽放大与多槽联动对比（联动 `FE-2026-013`） | `[ ]` 待实施 |
| `AsterLab/.../internal/asterdoc/component_export.go` & `pdf_sheet.go` | 同步 `plate_heatmap`（含 `edge_pbs`）、`standard_curve`（4PL 曲线）、`dose_response`（多臂）、`quantitative_canvas`（标尺画布）的静态 SVG/PDF 导出口径 | `[ ]` 待实施 |

### 4.7 六轴组合交叉矩阵（Cross-Feature Interaction Matrix）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **1. × 插入/创建路径**（`/`、底部 `+`、右键、AsterNous `edit`） | 7 组件插入后全部首帧即渲染交互卡片（零 YAML 闪现），光标落至 `CloseLine + 1`，数值类空起手零捏造点 | `TestSciBlockD_InsertAll7RendersCleanEmpty` |
| **2. × 跨块拖拽与高度差**（热图/双图曲线/多行图像矩阵 `H_view ≫ H_src`） | 跨块拖选 1→2→3 期间高度零跳变、0 次 `SetBlocks` 震荡；块内画布/标尺/ROI 手势由 `XC-2026-005` 独占不泄给外层 | `TestSciBlockD_DragHeightStabilityAndGestureLock` |
| **3. × 块内填表 × 外层同步 × IME** | 在 `data_table`、`standard_curve`、`group_compare` 解盲框、`quantitative_canvas` 标尺输入框连续键入数字/中文 IME，0 次丢焦、0 次跳光标 | `TestSciBlockD_InPlaceEditAndIMENoFocusLoss` |
| **4. × 容器嵌套与文件边界**（`<step>` 首/尾行、BOF、EOF、多板文档） | 置于 `<step>` 末行 `↓` 正常离开、`↑` 进源码；多板文档中 `data_table` / `plate_heatmap` 显式绑定不猜第 0 板 | `TestSciBlockD_StepNestingAndMultiPlateBinding` |
| **5. × Undo/Redo & 分屏 & Run 态** | 排除孔/改模型/标定标尺/改表后 `Ctrl+Z` 一步回滚；分屏同步不抢焦；Run 态锁定设计基线、允许采集/解盲/更正审计 | `TestSciBlockD_UndoSplitAndRunAuditLifecycle` |
| **6. × 多视口极端宽度**（`3.2K / 1440 / 960 / 402` × 4 主题） | 384 孔热图、宽数据表、6 通道图像对照、多臂 IC50 表在 `960px`/`402px` 零溢卡、零孤立折行、比例尺精度 100% 保持 | `TestSciBlockD_DefensiveLayout4Viewports` |

---

## 5. 端到端同步、外部大附件与原子 Undo

1. **纯 `.md` 最小补丁与原子 Undo（衔接 [XC-2026-001](XC-2026-001-surgical-md-patch-and-undo.md)）**：
   - 7 组件在设计态的任何编辑（包括表格单元格、标准点剔除、模型切换、XY `curve_config`、ROI 新增、标尺标定）均经 `emitModuleSelfEdit` 仅替换对应 ```` ```asterlab ```` 围栏字节区间，并压入外层单缓冲统一 Undo 栈；按 `Ctrl+Z` 一步回退 YAML 与渲染态，并刷新对应组件缓存签名。
2. **大附件（`> 2 MiB`）不可变外置与同步**：
   - `image_compare` 与 `quantitative_canvas` 底图 `> 2 MiB` 时强制写入 `<Vault>/.asterlab/blobs/<sha256>.<ext>`（保留真实 MIME 与扩展名），`.md` 与 `ScientificRun` 仅存相对路径 + 64 位 SHA-256 + 尺寸元数据；
   - 局域网/云同步时，纯 `.md` 文本保持 KB 级秒同步，大二进制按 SHA-256 去重惰性拉取；若本地暂缺大文件，UI 呈「待同步原图（SHA 校验中）」而非报错崩溃。
3. **Design ↔ Run ↔ Review 单向冻结与审计回流**：
   - 启动 Run 时冻结 `FrozenDesignSource`；Run 态产生的读数、孔位排除原因、显微图采集/更正、解盲审计与物理画布校准全部落 `ScientificRun`；复盘视图直接消费同一 `Run` 与 `AsterCore/analysis` 计算结果，绝不反向污染原始设计模板。

---

## 6. 分阶段里程碑与 Prototype 清单

- **Phase 0（Prototype 交付与决策拍板）**：交付可交互 Prototype（覆盖：4PL 对数轴+对齐残差+原液浓度/阻断外推、多臂剂量曲线+Z' 质控、四状态热图含 `edge_pbs` 隔离、qPCR/组间统计解盲+单位散点、定量二维物理标尺画布交互标定与测距），确认 `D-005D-1 ~ D-005D-7`。
- **Phase 1（后端科学红线修复 · `AsterCore`）**：
  1. `standard_curve.go`：输出全点对齐残差（含排除点按拟合模型预测残差）、递增 4PL 渐近线规范化与多初值 LM、中文化错误码映射表；
  2. `dose_response.go` & `dose_response_block.go`：曲线采样与诚实诊断全部下沉至 `DoseResponseArm`；
  3. `asterdoc/group_compare.go` & `analysis/compare.go`：补透传 `PairID`、移除静默回退第 0 对照组、补齐 Mann-Whitney 极小样本守卫；
  4. `asterdoc/wave6_structures.go`：`QuantShape` 补全 `rect`/`caliper_line` 几何字段与多错误列表 `BlockingIssues[]`；
  5. `vizui/plate_heatmap.go` & `image_compare_block.go`：补 `Role`（`edge_pbs` 隔离）、6 孔板维度、全中文枚举、修正 `ui.Contain` 比例尺几何计算与多 FOV 索引。
- **Phase 2（编辑器接线与真实交互闭环 · `AsterLab`）**：
  1. `widget_ops.go`：`standard_curve` / `dose_response` 接入组件状态缓存、`UnifiedLive` 外壳、`emitModuleSelfEdit`、稀释 `StockConc`、多臂循环、`ComputeAssayQC`、`ReadOnly` 守卫与轻量就地编辑/上游绑定；
  2. `wave5_editors.go` & `wave6_editors.go`：打通 `group_compare` Run 态审计解盲；修复 `quantCanvas` 缓存签名错用 `data["measurements"]` 并实现真正 2D 物理标尺画布交互；
  3. `wave3_editors.go` & `wave3_run_lifecycle.go`：`image_compare` 异步后台验真解码 + 真实 MIME 检测 + 暗房灯箱联动（`FE-2026-013`）+ ROI 交互与参数表单；
  4. `widget_tables.go`：`data_table` 补多板显式选择器、多列矩阵导入确认、`UnifiedLive` 移动端卡片与 `ScrollX`、`curve_config` 持久化及清零渲染体裸建 `ui.NewSignal`。
- **Phase 3（兄弟清扫与双层门禁验真）**：完成 §4.6 全部兄弟清扫（含 `projection_curve.go` 与 SVG/PDF 导出）、L1 全套自动化回归与 L2 4 视口 × 4 主题 `@2x` 实机像素审验。

---

## 7. 内环：双层验收门禁（L1 + L2）

- [x] **L1 · 曲线与统计 P0 单元测试（Wave 1 已通过）**：`AsterCore/analysis/compare_p0_test.go`（3 项）、`AsterCore/asterdoc/group_compare_p0_test.go`（1 项）、`AsterCore/vizui/stats_p0_fixes_test.go`（3 项）在 `go test -race` 全绿。
- [ ] **L1 · 其余组件（待 M2）**：`plate_heatmap`、`image_compare` `ui.Contain` 比例尺、`quantitative_canvas` 2D 标尺画布与 `data_table` 多板选择器回归测试。
- [ ] **L2 · 真实窗口 `@2x` 像素审验**：待 L2 实机像素审验（4 视口 × 4 主题）。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因（精确源码） | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 全量源码审计 | ① 4PL 排除任意标点后残差图消失、丢 `StockConc`、无对数 X 轴；② 多臂剂量曲线仅画 Arm 0、点标签错打成 `"浓度"`、Z' 未接线 | `widget_ops.go:2125-2169, 2220-2255`；`standard_curve_block.go:339, 365`；`dose_response_block.go:41, 285-309` | 同步清扫 `projection_curve.go` 线性硬编码与 `widget_ops.go` 全部 Wave 2 缓存与 `UnifiedLive` 接线 | 待落 `TestStandardCurve_*` & `TestDoseResponse_*` | 本 RFC §0.5 & §3.2–3.3 |
| 2026-12-29 / 全量源码审计 | ① 显微图比例尺在 `ui.Contain` 缩放后物理失真、多 FOV 被覆盖、大图主线程同步解码；② 定量二维画布无 2D 绘制且缓存签名错用 `data["measurements"]` | `image_compare_block.go:370-373, 470, 499`；`wave3_editors.go:405-413`；`wave6_blocks.go:751-794`；`wave6_editors.go:378, 393` | 同步审计 `wave6_editors.go` 全部 9 个缓存签名与 `widget_figure.go` 暗房灯箱复用 | 待落 `TestImageCompare_ScaleBarMatchesContainedImageRect` & `TestQuantCanvas_*` | 本 RFC §0.5 & §3.6–3.7 |
| 2026-12-29 / 全量源码审计 | ① 热图未隔离 `edge_pbs`、直出英文枚举、缺 6 孔板；② qPCR 配对检验漏传 `PairID`、Run 态锁死解盲、静默取第 0 对照组；③ 多板文档无法通过 UI 绑定 `data_table` 且 `UnifiedLive` 缺 `ScrollX`/移动卡片 | `plate_heatmap.go:14-53, 196-369`；`run_lifecycle_ui.go:3466-3531`；`asterdoc/group_compare.go:184-191`；`compare.go:239`；`wave5_editors.go:401`；`widget_tables.go:2086-2131, 2387, 2547-2571` | 同步清扫 `RandomizationState` 解盲组件与 `data_table` 全部渲染路径的裸建 Signal | 待落 `TestPlateHeatmap_*`、`TestGroupCompare_*`、`TestDataTable_*` | 本 RFC §0.5 & §3.1, §3.4–3.5 |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 1 落地**：`standard_curve` 对齐排除点残差并禁用拖拽篡改实测值；`dose_response` 支持多臂独立曲线与 `ReadOnly` 守卫；`group_compare` 透传 `PairID`、移除静默回退 `groupOrder[0]` 并补 Wilcoxon/配对警示 UI；其余 `plate_heatmap`/`image_compare`/`quant_canvas`/`data_table` 留 M2 | — | `AsterCore/analysis/{compare,standard_curve}.go`、`AsterCore/asterdoc/group_compare.go`、`AsterCore/vizui/{standard_curve,dose_response,group_compare}_block.go` | `TestCompareGroups_ControlGroupRequiredNoFallback`、`TestCompareGroups_PairIDAntiPseudoreplicationAndWilcoxon`、`TestStandardCurve_ResidualsAlignedWithExcludedOutlier`、`TestGroupCompare_PairIDForwardedInDeltaDeltaCt`、`TestStandardCurve_ExcludedPointKeepsResidualsAndNoDragMutation`、`TestDoseResponse_MultiArmDistinctCurvesAndReadOnly`、`TestGroupCompare_WilcoxonAndPairingWarnUI` | 标为 Partially Implemented · M2 Pending |
