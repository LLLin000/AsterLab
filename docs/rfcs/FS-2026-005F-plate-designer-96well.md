# [FS-2026-005F] 孔板设计器（`plate` · 6/12/24/48/96/384 孔）：多图层笔刷、保护性自动排布、防伪重复守卫与台面加样闭环

- **状态**：`Audited · Needs User Decisions`（单组件升格独立活 RFC：因 `plate` 真源码逾 10,000 LOC 且拥有完整独立状态机与三端渲染栈，从 [`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md) 独立升格并双向互链）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 必须先交付交互 Prototype）
- **归属模块**：
  - 核心模型与排布内核：`AsterCore/asterdoc/{plate_layout.go, plate_target.go, asterdoc.go, units.go}`、`AsterCore/docengine/{engine.go, drag_session.go, materialize.go}`
  - 公共可视化组件与交互原语：`AsterCore/vizui/{plate_designer.go, compact_plate.go, projection_plate.go}`、`AsterUI/geo/interact/matrix_brush.go`
  - 桌面/移动端宿主与台面加样：`AsterLab/prototypes/mygo-run/internal/uikit/plate/{plate.go, export.go}`、`AsterLab/prototypes/mygo-run/internal/asterdoc/{plate_ops.go, docengine_bridge.go, view.go, plate_png.go, component_export.go}`
- **双向互链关联 RFC**：
  - 父底座：[`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)（内嵌科学块生命周期与防丢焦/防震荡）
  - 所属组件族：[`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md)（空间网格与笔刷布局族）
  - 下游科学消费方：[`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md)（`seeding`/`ratio_dilution`/`serial_dilution`/`group_mastermix` 关联孔板孔数）、[`FS-2026-005C`](FS-2026-005C-sciblocks-design-matrix.md)（`group_table` 独立 `n` × 复孔联动）、[`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)（`plate_heatmap`/`data_table` 孔位读数映射）
  - 横切协议：[`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)（孔板框选/梯度笔刷 vs 外层文本拖选仲裁）、[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（单真源原子写回与 Undo）
- **对标标杆**：Benchling Plate Designer（多图层着色 + 96/384 孔连续梯度填充 + 样本独立单位溯源）+ GraphPad Prism / FlowJo Plate Editor（点击行列头快选 + `Ctrl/Shift` 框选 + 8/12 道移液器方向契合）+ Figma Direct Manipulation（60fps `DragSession` 预览 + 单步原子 Undo）

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 孔板语义与纯 `.md` 单真源闭环** | `[~]` 已深审待拍板 | 6/12/24/48/96/384 规格切换防裁切、多图层（分组/样本/角色/正交因子）统一语法、`edge_pbs` vs `blank` 严格隔离、Run 态逐孔加样清单 | 2026-12-29 |
| **中环 · 内核与前端八维完备契约** | `8/8` 已深审 | 定位 7 项 P0/P1 真源码缺口（三套 UI 栈分裂、`edge_pbs` 混入 `blank` 计数、异常孔被静默改写为 `blank`、拖出界卡死、英文枚举泄漏、双 Undo 栈分裂） | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 全规格布局/溢板/锁孔保护/防伪重复/`edge_pbs` 隔离/拖拽防卡死/键盘导航自动化回归 + `check_ui_hygiene.py` | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 96/384/24/6 孔板在内嵌态、桌面放大模态、移动端全屏 Sheet、Run 加样态的 4 视口×4 主题 `@2x` 审验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确源码）

| 编号 | 严重度 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|
| **G-005F-1** | `P0 · 科学铁律违规` | **`vizui/plate_designer.go` 把 `edge_pbs` 混入吸光度 `blank` 统计**：`AsterCore/vizui/plate_designer.go:132-134` 的 `WellCounts()` 写死 `if role == "blank" || role == "edge_pbs" { blank++ }`，顶栏直接展示 `36 空白`，严重违背核心铁律 3（**绝不把 `edge_pbs` 护城河孔混入吸光度 `blank`**）；后端 `plate_layout.go:48-49` 已明确区分 `BlankWells` 与 `EdgePBSWells`，但前端统计将其合二为一。 | `vizui/plate_designer.go` / 下游酶标仪空白扣除 |
| **G-005F-2** | `P0 · 科学语义篡改` | **放大模态把无角色的异常排除孔静默改成 `blank`**：`AsterLab/prototypes/mygo-run/internal/asterdoc/view.go:5035-5037`（`plateOverlay`）写死 `if excludedSet[strings.ToUpper(well)] && roleVal == "" { roleVal = "blank" }`，导致一个被标记为「气泡/污染排除（`excluded_wells`）」的实验孔在放大视图被误渲染成空白对照孔，污染视觉判读。 | 桌面/移动端放大孔板模态 |
| **G-005F-3** | `P0 · 三套平行 UI 栈分裂` | **`plate` 存在 3 套互相割裂的前端实现（违反铁律 4 单一权威内核）**：① `AsterLab/internal/uikit/plate/plate.go`（4,227 LOC）+ `plate_ops.go`（3,148 LOC）负责编辑器内嵌、放大模态、移动端 Sheet 与 Run 态 `DosingChecklistState`；② `AsterLab/internal/asterdoc/docengine_bridge.go:550-720` 用 `interact.MatrixBrush` 另搭一套叠加绘制的梯度笔刷画布；③ `AsterCore/vizui/plate_designer.go`（829 LOC）另建一套独立 `PlateDesignerState`（甚至**缺失 6 孔与 384 孔支持** `L52-59`、自建脱离文档的 `UndoStack` `L32-33`）。同一实验组件在主应用、Storybook 与 AsterNous 预览之间行为分裂。 | `AsterCore/vizui` ↔ `AsterLab/uikit/plate` ↔ `AsterNous` |
| **G-005F-4** | `P0 · 指针拖出边界卡死` | **孔板拖拽框选未接入统一手势仲裁器**：① `uikit/plate/plate.go:1547-1602` 把 `handleBrushPointer` 逐孔挂在 96 个 `btn` 上，移出孔板外框松手后 `st.pointerDown` 丢失 `PointerRelease`；② `vizui/plate_designer.go:629-685` 无 `PointerCancel` 与窗口级越界转发，`st.dragActive` 易卡死；详细仲裁机制收口于 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)。 | 桌面框选 / 移动端笔刷 |
| **G-005F-5** | `P1 · 工程黑话与英文枚举泄漏` | **面向科研用户界面直接输出英文原始枚举与默认标题**：`vizui/plate_designer.go:61, 445` 默认标题写死 `"%d-well plate"`；`L721` 按钮写死 `"Blank"`；`L757` 悬停 HUD 直接拼原始 `ws.Role`（如 `"当前孔位 B2 · Control (treatment)"`），违反铁律 1。 | `vizui/plate_designer.go` |
| **G-005F-6** | `P1 · 已有实测数据保护断链` | **`PlateHasRecordedData` 仅在部分路径调用，手动改规格或清孔缺少统一软拦截**：`AsterCore/asterdoc/plate_layout.go:298-344` 已完善检测异常孔、样本号、关联 `data_table` 读数与 `attachment` 照片，但 `plate_ops.go:1644`（`ApplyPlateFormatSwitch`）切换规格（如 96 孔缩到 24 孔）时直接 `PrunePlateForDimensions` 静默裁剪越界孔位，若越界孔已有 `data_table` 读数将导致历史数据孤儿化。 | 规格切换 / 一键自动排布 |
| **G-005F-7** | `P1 · 梯度笔刷双轨叠加对齐脆弱` | **`docengine_bridge.go:617-670` 用绝对定位空 `ui.Box` 手绘孔圈叠加在 `MatrixBrush` 上**，一旦缩放比例或字体度量在 3.2K/402px 产生 `0.5px` 像素取整漂移，组色环与 `⊘` 排除标记会与底层笔刷格子错位，且切换「梯度笔刷模式」会整块替换 `plateui.View` 产生视觉跳变。 | 梯度稀释拖选模式 |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-005F-1** | **三套孔板 UI 栈（`uikit/plate` vs `vizui/plate_designer` vs `MatrixBrush`）如何收敛？** | **A（推荐）· 以 `AsterCore/vizui` 为唯一权威引擎吸收 `uikit/plate` 全部生产能力 + 原生内嵌 `MatrixBrush` 梯度图层**：分阶段把 `plateui.View` 的全规格（6/12/24/48/96/384）、单输入智能标注条、多图层着色、移动端 Sheet 与 Run 态 `DosingChecklistState` 沉降收敛至 `AsterCore/vizui/plate`（供 `AsterLab` 与 `AsterNous` 100% 同源复用），废除 `docengine_bridge.go` 的双层叠加 hack 与 `plate_designer.go` 的私有 `UndoStack`。<br>**B · 保留 `AsterLab/uikit/plate` 为桌面主实现，仅在 `vizui/plate_designer.go` 补齐 bug**（持续双倍维护成本且违反铁律 4）。 | **推荐 A**：一次收敛彻底对齐铁律 4（单一权威内核与人机同源）。 |
| **D-005F-2** | **96 孔板「缩容改规格」（如 96 → 24 孔）或「已有读数重排」时的防呆策略** | **A（推荐）· 检测受影响孔位后克制中性确认框 + 可选「仅重排未锁定空孔 / 保留原板另建新板」**：调用 `PlateHasRecordedData` 与越界检查，若存在已有读数或将被裁剪的已分配孔，弹出克制中性模态明示受影响孔位范围（如 `E1–H12 共 24 孔已有分组/读数`），默认推荐「取消」或「新建副本板」，仅用户显式确认才裁剪且支持单步 `Ctrl+Z` 恢复。<br>**B · 直接裁剪并在右上角 Toast 给撤销**。 | **推荐 A**：科研孔板一旦录了酶标仪读数，静默裁剪会造成灾难性错位，符合铁律 3。 |
| **D-005F-3** | **384 孔板（16×24）在内嵌文档流中的默认视觉密度** | **A（推荐）· 内嵌态默认展示「高密度微缩热色矩阵卡 + 统计胶囊 + 一键放大精编」**：384 孔在 720px 文档列宽下每孔仅 `22px`，强行在内嵌态放文字标签必然不可读；内嵌态展示清晰 16×24 几何点阵与图例（支持悬停看孔位详情与点击整行/整列快选），单孔精编或梯度拖选一键打开居中放大模态（支持 `60%–200%` 缩放与小地图定位）。<br>**B · 内嵌态直接铺开 `ScrollX` 超宽 384 孔板**。 | **推荐 A**：兼顾 3.2K/1440/960/402 四档视口可读性与零横滚疲劳。 |
| **D-005F-4** | **`edge_pbs` 外圈 PBS 护城河的默认开关与统计展示** | **A（推荐）· 96 孔板新建默认关闭外圈 PBS（仅在用户右键/按钮或语义明确要求时开启），开启后顶栏独立计数 `含样本 X · 空白对照 Y · 外圈 PBS Z`**：与 `plate_layout.go:35` 规范一致，三类孔位用三种明确几何语言区分（实心色点 = 样本、空心细圈 = 吸光度 `blank`、灰斜线虚圈 = `edge_pbs` 护城河），绝不混淆。 | **推荐 A**：彻底落实铁律 3（绝不静默假定外圈 PBS，绝不把 `edge_pbs` 混入 `blank`）。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 1.1 核心目标（In-Scope）
1. **全规格湿实验容器覆盖**：原生支持 `6 (2×3)`、`12 (3×4)`、`24 (4×6)`、`48 (6×8)`、`96 (8×12)`、`384 (16×24)` 标准孔板及自定义 `rows × cols`（上限 `32×48`），完整支持 `row`（12 道移液器横向）与 `col`（8 道移液器纵向）排布方向。
2. **直觉式多图层标注与笔刷**：框选/点击/`Ctrl` 增选/`Shift` 矩形选/行列头全选/键盘方向键（`PlateKeyState`）选中孔位后，通过底部**单框智能标注条**（`ApplyUnifiedPlateAnnotation`）一步写入分组、独立样本（`样本:M1,M2,M3`）、角色（`角色:空白/NTC/标准品/阴性对照/阳性对照`）、正交实验因子（`药物:Cisplatin`）或连续梯度稀释（`浓度:100/2 uM` 或梯度笔刷拖线）。
3. **保护性自动排布与锁孔机制**：支持任意孔位独立锁定（`Pinned` 与 `GroupID/Role` 严格正交）；执行「自动排布」前强制先出非破坏性 `LayoutDiffPreview`（保留锁定 / 新增 / 移动 / 移除 / 冲突），确认后单步提交；超出单板可用容量时自动提示拆板（`PlateLayoutPlan.Plates`），零静默截断。
4. **Run 台面逐孔加样与异常记录闭环**：切换至「执行（Run）」态后自动锁定孔板结构防止误改分组，就地激活 `DosingChecklistState`（按 8/12 道排枪顺序逐孔高亮当前目标孔、一键确认已加样/跳过、标记 `excluded_wells` 气泡或污染异常孔 `⊘`），并可一键导出出版级矢量 SVG / 高清 PNG / Tidy CSV。

### 1.2 明确不做（Non-Goals）
- 不在孔板设计器内直接做 4PL 曲线拟合或显著性检验（定量分析归 `plate_heatmap` / `standard_curve` / `dose_response` / `group_compare`，见 `FS-2026-005D`）。
- 不做 3D 液体晃动或拟物移液枪动画（严守几何化优先铁律 2）。
- 不将孔板数据拆出独立二进制文件（100% 持久化于纯 `.md` ```` ```asterlab ```` `kind: plate` `schema: 1`）。

---

## 2. 外环：面包板业务流（6 步回路）+ 8 列标准纯 `.md` Schema 契约表

### 2.1 六步业务回路
1. **入口触点（含互斥规则）**：底部 `+` / `/` / 右键 `插入 ▸ 96 孔板设计` / `ComponentBrowser("plate")` / AsterNous 写入；点击孔板卡片右上角「放大」打开居中模态（桌面）或全屏 Sheet（移动端）。**互斥规则**：打开孔板放大模态时挂入 `Shell.Layers` 顶级层，阻断底文档快捷键；进入「梯度笔刷模式」时隐藏文本标注输入框防止双模混淆；手势主权严格服从 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)。
2. **前置防呆**：
   - `ValidPlateWell` 校验坐标边界（防 `Z99` 或前导零 `A01` 污染）；
   - `PlateHasRecordedData` 拦截已有实测读数/照片的孔板被自动重排或缩容裁剪；
   - 已封存（Sealed）或 `ModeRun` 下禁用结构修改按钮（增删分组/改规格/清孔），仅开放台面加样打卡与异常孔 `⊘` 标记。
3. **过程反馈**：
   - 框选与梯度拖线通过 `docengine.DragSession`（`drag_session.go:24-189`）在内存中 60fps（`< 4ms`）实时计算浓度预览与脏子树，期间零 YAML 写盘、零 Undo 压栈；
   - 悬停孔位实时绘制十字准星 + 高亮行列头 + 底部固定高度 HUD（零垂直抖动，全部中文角色标签）。
4. **终态收敛**：
   - 松手 / 回车 / 点击「确认排布」→ 单次 `ApplySemanticTx`（或 `emitModuleSelfEdit`）原子写回纯 `.md` `plate@1` 块，产生 **1 条文档级 Undo 记录**；
   - 自身哈希登记入 `inlineModuleHostState.LastSelfHash`（`FS-2026-005` §3.1），零子树重建、零丢焦。
5. **ERP 可恢复错误**：
   - 非法梯度参数（如起始浓度 `≤0`、倍比 `≤1`）或超界坐标在标注条下方克制单行提示并轻摇输入框（`theme.TriggerNudge`），绝不清空已选孔位或已键入内容；
   - 锁定孔冲突时 `ApplySemanticTx` 按 `PolicySkipPinned` 跳过锁定孔并单行告知「已保留 N 个锁定孔位：B2, B3」。
6. **跨表面同步**：
   - 孔板变更即时经 `SciGraph` 与 `ResolveOperationTargetInContext`（`plate_target.go:181`）同步至：① 下游 `seeding` / `ratio_dilution` / `serial_dilution` / `group_mastermix` 的关联孔数（`ScopeCellSeededWells` 自动排除 `blank` 与 `edge_pbs`）；② `group_table` 实际排布复孔校验；③ `plate_heatmap` 与 `data_table` 孔位分组标签；④ 悬浮备料速记本（`FE-2026-010`）与 PDF/SVG 导出。

### 2.2 八列标准纯 `.md` Schema 契约表（`plate@1`）

| # | 字段 / 语法 | 载体 | 规范定义 | 权威归属 | 默认值 | 科学校验与红线 | 兼容性 |
|---|---|---|---|---|---|---|---|
| 1 | `kind: plate`, `schema: 1`, `id`, `title` | ```` ```asterlab ```` | 块标识与人类可读标题（绝不默认英文 `"96-well plate"`） | `AsterCore/asterdoc/asterdoc.go` | `title: "96 孔板"` | `id` 文档内唯一；对用户界面零暴露 `blk-` 前缀 | 100% 兼容既有 `.md` |
| 2 | `format`, `topology`, `rows`, `columns` | `plate@1` | `format ∈ {6,12,24,48,96,384}`；`topology: "plate"`（区别于 `rack_1d`/`dish`/`cohort`） | `plate_layout.go:118` | `format: 96, rows: 8, columns: 12` | 缩容时若存在越界已占孔/实测读数必须按 D-005F-2 确认 | 兼容未显式写 `rows/columns` 的旧板 |
| 3 | `groups` | `map[groupID][]well` | 逻辑组到规范大写坐标（无前导零 `"A1"`）映射 | `plate_layout.go` + `plate_ops.go` | `{}` | 同一孔位最多归属 1 个组；按行/列序去重排序 | 100% 兼容 |
| 4 | `samples` | `map[well]sampleID` | 独立生物样本/实验单位 ID（如 `"Ctrl-1"`, `"M03"`） | `plate_ops.go:252-314` | `{}` | **防伪重复铁律**：同一 `sampleID` 占 3 孔时独立 `n=1, tech_repeats=3`，绝不把 3 复孔冒充 `n=3` | 与 `group_table` / `group_compare` 强绑定 |
| 5 | `roles` | `map[well]role` | `sample \| vehicle \| blank \| edge_pbs \| positive_control \| negative_control \| standard \| ntc` | `plate_target.go:35` + `plate_layout.go:432` | 缺省为 `sample` | **`edge_pbs` 与 `blank` 物理隔离**：`ScopeCellSeededWells` 排除两者；`plate_heatmap` 与 `standard_curve` 空白扣除仅采 `blank` 严禁混入 `edge_pbs` | 兼容旧 `"control"` → `"vehicle"` |
| 6 | `layers` & `factors` | `map[dim]map[well]val` | 正交实验维度（浓度/药物/时间点等），无组空白板梯度存 `layers`，有组实验因子同步写 `factors` | `plate_ops.go:905-945` | `{}` | 支持连续数值色阶解析（`buildFactorColorScale`）与多值逗号过滤 | 向后兼容仅含 `factors` 旧文档 |
| 7 | `fill_ops` & `overrides` | `[]FillOp`, `[]CellOverride` | 声明式梯度操作（Stratum-1）与人工单孔锁定覆盖 `pinned: true`（Stratum-2） | `docengine/materialize.go` + `plate_layout.go:352` | `[]` | `pinned: true` 与 `GroupID/Role` 正交；重跑自动排布/梯度填充按 `PolicySkipPinned` 保留锁定孔 | 兼容无 `fill_ops` 传统静态板 |
| 8 | `excluded_wells` | `[]well` | 运行/质控阶段排除的异常孔（污染/气泡/漏加） | `plate_ops.go:1909` | `[]` | **禁止改写原 `roles[w]` 或 `groups[w]`**（修复 G-005F-2），保留原分配供审计复盘 | 供 `plate_heatmap` / `analysis` 自动过滤 |

---

## 3. 核心状态机、后端科学铁律守卫与 L1 人类真实操作测试矩阵

### 3.1 完整操作清单（设计态 vs 执行态）
- **选区操作**：单孔点击、`Ctrl/Cmd` 增减选、鼠标矩形框选（走 `XC-2026-005`）、`Shift` 矩形扩展、行头（`A–H`）整行选、列头（`1–12`）整列选、反选（`invertPlateSelection`）、清除选区（`Esc`）、键盘方向键 + `Shift` + `1–9` 快分（`ApplyPlateKeyAction` `plate_ops.go:2996`）。
- **设计态编辑**：单框智能标注（纯名称/分组、`样本:...`、`角色:...`、`维度:值`、`浓度:100/2 uM`）、已有分组胶囊一键归组、梯度稀释拖线笔刷（`MatrixBrush` + `DragSession`）、保护性自动排布预览/确认/取消（`PreviewAutoFill`/`ApplyAutoFill`）、外圈 PBS 护城河开关（`ApplyOuterRingPBS`）、孔位锁定/解锁（`Pinned`）、复制/粘贴孔位标注、清孔、规格切换（6/12/24/48/96/384）、导出 SVG / PNG / Tidy CSV。
- **执行态（Run）台面操作**：锁定结构编辑；启用 `DosingChecklistState`（按行/列排枪顺序高亮当前孔、点击/空格确认已加样、上/下一孔步进、自动跳过 `edge_pbs` 与已排除孔）；右键或快捷按钮标记/恢复异常孔 `⊘`（写 `excluded_wells` 并记录原因）。

### 3.2 后端科学铁律守卫清单
1. **`edge_pbs` ≠ `blank` 铁律**：`ComputePlateLayout`（`plate_layout.go:195`）将外圈护城河标为 `edge_pbs`；`WellCounts`、下游配液 `ResolveOperationTargetWells`（`plate_target.go:279-302`）与读数扣除引擎均严格分离 `edge_pbs`（不计含细胞、不计空白对照）与 `blank`（不计含细胞、仅计光学空白）。
2. **零静默截断溢板铁律**：当总需求孔数超出单板可用孔数（如 96 孔开外圈 PBS 后仅剩 60 可用孔而需求 72 孔），`ComputePlateLayout`（`plate_layout.go:267-270`）显式拆分为多板并给出明确中文提示，绝不静默丢弃多出的孔。
3. **防伪重复独立样本追踪**：`ApplyUnifiedPlateAnnotation`（`plate_ops.go:235-309`）结合 `group_table` 的 `TechnicalRepeats` 自动为同一组切分独立样本单位（如 `G1-1` 占 3 复孔、`G1-2` 占 3 复孔），确保下游统计获得真实 `n` 而非把复孔数充当 `n`。
4. **锁孔正交保护与数据安全守卫**：`ComputeProtectedPlateLayout` 严守 `Pinned` 孔不被覆写；`PlateHasRecordedData`（`plate_layout.go:298`）阻止已有实测读数/照片的孔板被静默重排或无提示缩容裁剪。
5. **零歧义多板目标解析**：文档内存在 ≥2 块孔板时，`ResolveOperationTargetInContext`（`plate_target.go:196-205`）强制要求显式 `ContainerID`，绝不静默回退第 0 块板。

### 3.3 L1 人类真实操作测试矩阵（`TestPlateDesigner_*`）

| 用例 ID | 模拟人类真实操作步骤 | 必过断言 |
|---|---|---|
| `TestPlateDesigner_BoxDragAndOutOfBoundsRelease` | 鼠标在 `B2` 按下拖至 `D5` 再拖出孔板右下方 `+60px` 松手 | 选区精确为 `B2:H12` 或 `B2:D5`（按松手坐标钳制）、`dragActive == false`、后续滑过不改选区、外层编辑器零文本选区 |
| `TestPlateDesigner_EdgePBSNotCountedAsBlank` | 开启外圈 PBS + 将 `B2,B3` 设为光学 `blank` + 将 `C2:C4` 设为 `treatment` | 顶栏显示 `含细胞 3 · 空白对照 2 · 外圈 PBS 36`；`ScopeCellSeededWells` 返回精确 3 孔 |
| `TestPlateDesigner_ExcludedWellPreservesRoleInModal` | 将 `C2`（`treatment`）标记异常排除后打开桌面放大模态 | `C2` 保留 `treatment` 归属并叠绘红色 `⊘`，绝不被改写为 `blank` |
| `TestPlateDesigner_UnifiedAnnotationAndGradientBrush` | 框选 `B2:B7` 输入 `浓度:100/2 uM` 回车；再拖梯度笔刷 `C2→C7` 并中途按 `Esc` | `B2:B7` 精确写入 `100, 50, 25, 12.5, 6.25, 3.125 uM` 且 1 步 `Ctrl+Z` 完整撤销；`C2→C7` 按 `Esc` 后 0 变更、0 写盘 |
| `TestPlateDesigner_ProtectedAutoFillAndPinnedSkip` | 锁定 `B2` 后点「自动排布」查看差异预览，先点「取消」再点「应用」 | 取消 0 变更；应用后 `B2` 100% 保持原组与锁定状态，其余空孔按行/列序排满 |
| `TestPlateDesigner_RecordedDataBlocksSilentShrink` | 绑定 `data_table` 含 `H12` 读数后尝试将 96 孔切为 24 孔 | 触发保护拦截提示受影响孔位，取消后原板 100% 无损 |
| `TestPlateDesigner_RunModeDosingChecklistAndKeyboard` | 切至 Run 态验证设计按钮禁用，用空格逐孔打卡加样并标记 1 孔异常 | 打卡自动跳过 `edge_pbs` 与 `excluded_wells`；设计结构不可修改；异常孔写回 `excluded_wells` |
| `TestPlateDesigner_4ViewportsDefensiveLayout` | 3.2K / 1440 / 960 / 402 × 4 主题渲染 6/24/96/384 孔板 | 402px 下渲染紧凑汇总卡不爆宽，点击展全屏 Sheet 双指缩放与 `Tap/RowCol/Brush` 切换正常；0 `check_ui_hygiene` 违规 |

---

## 4. 中环前端八维契约与六轴组合交叉矩阵

- **① `5+N` 状态机**：`Empty（空白新板，引导点击或拖选）` / `Ideal（已排布多组/多图层）` / `PreviewDiff（自动排布差异预览态）` / `GradientBrush（梯度拖线态）` / `RunDosing（台面逐孔加样态）` / `SealedReadOnly（电子签章只读态）` / `ErrorGuard（超界/非法输入单行回退）`。
- **② 焦点 / IME / 键盘**：单框标注输入框使用本地草稿 Signal + `st.Composing()` 保护（中文输入 `"对照组"` 拼字期不误提交、不触发外层 `inlineBlocksRevSig` 重建）；焦点在网格时支持 `↑↓←→` + `Shift` + `Enter` + `Delete` + `Esc` 退选区；模态关闭焦点归回原孔板卡片。
- **③ 4 视口防御布局**：3.2K/1440 居中限宽（96 孔最大 `560px` 避免孔距拉稀），960 紧凑单列，402px 自动切 `RenderCompactSummaryCard`（点击展全屏 Sheet）；标注条所有 `Label+Input`（如 `起始 / 倍比 / 单位`）封装为不可拆分原子 `Row`（`FS-2026-005` §3.3）。
- **④ 原子 Undo/Redo**：彻底移除 `vizui/plate_designer.go:32-33` 的私有 `UndoStack`，统一走文档主 Undo 栈（`XC-2026-001`），一次框选标注/梯度提交/自动排布对应恰好 1 步 `Ctrl+Z`。
- **⑤ 文案红线**：全中文科学术语（`空白对照` / `外圈 PBS` / `阴性对照` / `阳性对照` / `标准品` / `无模板对照` / `实验样本`），零 `treatment`/`vehicle`/`96-well plate`/`SC-01`。
- **⑥ 单真源 & ⑦ 兄弟清扫**：收敛三套 UI 栈至单一权威 `vizui/plate`，同步清扫 `plate_heatmap`（`FS-2026-005D`）与 `cryo_box`（`FS-2026-005B`）共用同一套坐标解析、色板与手势仲裁器。
- **⑧ 六轴组合交叉矩阵**：
  1. `× 插入路径`：`+`/`/`/右键插入默认 96 孔板后光标落 `CloseLine + 1`，首帧即渲染完整孔板卡片（0 YAML 闪现）；
  2. `× 跨块拖拽（1→2→3）`：严格走 `FS-2026-005` §3.2 拖拽冻结遮罩 + `XC-2026-005` 外层拖选静音；
  3. `× 块内填表/刷孔 × 外层同步`：经 `LastSelfHash` 自回声抑制，刷孔与敲中文组名 0 丢焦、0 整树重建；
  4. `× <step> 嵌套与 BOF/EOF`：支持嵌在 `<step>` 内作为步骤级孔板，删板不破坏 `</step>`；
  5. `× Undo/分屏/Run`：分屏右侧实时镜像刷孔不抢左侧焦点，Run 态结构只读但台面打卡可写回 Run 日志；
  6. `× 4 视口极端宽度`：384 孔与 96 孔在窄分屏/402px 零截断、零横向溢出卡片。

---

## 5. 分阶段里程碑、内环验收与 PDCA 台账

### 分阶段里程碑
- **M1（P0 红线清零）**：修复 `edge_pbs` 混入 `blank` 计数（G-005F-1）、修复放大模态把异常孔改写为 `blank`（G-005F-2）、清理英文枚举（G-005F-5）、接入 `XC-2026-005` 手势仲裁彻底解决拖出界卡死（G-005F-4）。
- **M2（单一权威栈收敛）**：统一 `uikit/plate` + `vizui/plate_designer` + `MatrixBrush` 至唯一组件内核（D-005F-1），补齐缩容/重排实测数据保护弹窗（G-005F-6）与统一文档 Undo。
- **M3（384 孔与移动端打磨）**：384 孔微缩内嵌卡 + 放大模态小地图，4 视口×4 主题 `@2x` 像素终审。

### 内环验收门禁
- [ ] L1：`go test -race ./...`（含 §3.3 全 8 项回归用例）+ `check_ui_hygiene.py` 0 违规 + `check_mygo_vet.py` 0 违规 + `MYGO_CHECK_DAMAGE=1` 全绿。
- [ ] L2：96/384/24 孔板在 `3.2K / 1440 / 960 / 402` × 4 主题实机刷孔、开外圈 PBS、标异常孔、进入 Run 加样态 `@2x` 截图逐张审验。

### PDCA 台账
| 日期 / 版本 | 真机 / 审计现象 | 根因 | 兄弟清扫 | 新增回归 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | 审计发现 `plate` 逾 10k LOC 分裂为 3 套 UI 栈、`edge_pbs` 混入 `blank` 计数、放大模态把异常孔变 `blank`、拖出界卡死 | 历史波次分别在 `uikit/plate`、`docengine_bridge`、`vizui` 叠床架屋；缺跨块手势租约 | 同步清扫 `FS-2026-005B` 空间网格族与 `plate_heatmap` | 立项 §3.3 8 项回归 + `XC-2026-005` | 正式升格独立 `FS-2026-005F` 并拆出 `XC-2026-005` |
