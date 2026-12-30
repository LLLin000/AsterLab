# [FS-2026-005F] 孔板设计器（`plate` · 6/12/24/48/96/384 孔）：多图层笔刷、保护性自动排布、防伪重复守卫与台面加样闭环

- **状态**：`Partially Implemented (W1 P0 + W3 Shrink Guard & OOB Drag L1 Verified) · M2 Pending`（Wave 1 已落地 `edge_pbs` 与 `blank` 分离、`excluded_wells` 保角色、中文标签与越界/`PointerCancel` 清理；**Wave 3 已落地 `ComputePlateShrinkImpact` / `ApplyPlateFormatSwitchChecked` 缩容防损守卫（`D-005F-2`）及 `internal/uikit/plate` `GestureArbiter` 越界释放/`edge_pbs` 独立统计**；三套 UI 栈收敛 `D-005F-1` 与 384 孔微缩卡 `D-005F-3` 待 M2/M3）
- **模板类型**：前后端混合全链路需求（`FS-RFC` · 必须先交付交互 Prototype）
- **归属模块（实查源码体量总计 ~12,286 LOC）**：
  - 核心模型与排布内核：`AsterCore/asterdoc/{plate_layout.go (1,161 LOC), plate_target.go (592 LOC), asterdoc.go, units.go}`、`AsterCore/docengine/{engine.go, drag_session.go (189 LOC), materialize.go}`
  - 公共可视化组件与交互原语：`AsterCore/vizui/{plate_designer.go (828 LOC), compact_plate.go (203 LOC), projection_plate.go (375 LOC)}`、`AsterUI/geo/interact/matrix_brush.go (553 LOC)`
  - 桌面/移动端宿主与台面加样：`AsterLab/prototypes/mygo-run/internal/uikit/plate/{plate.go (4,226 LOC), export.go (367 LOC)}`、`AsterLab/prototypes/mygo-run/internal/asterdoc/{plate_ops.go (3,147 LOC), docengine_bridge.go (841 LOC), view.go, plate_png.go, component_export.go}`
- **双向互链关联 RFC**：
  - 父底座：[`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)（内嵌科学块生命周期与防丢焦/防震荡）
  - 所属组件族：[`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md)（空间网格与笔刷布局族）
  - 下游科学消费方：[`FS-2026-005A`](FS-2026-005A-sciblocks-calc-prep.md)（`seeding`/`ratio_dilution`/`serial_dilution`/`group_mastermix` 关联孔板孔数）、[`FS-2026-005C`](FS-2026-005C-sciblocks-design-matrix.md)（`group_table` 独立 `n` × 复孔联动）、[`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)（`plate_heatmap`/`data_table` 孔位读数映射）
  - 横切协议：[`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)（孔板框选/梯度笔刷 vs 外层文本拖选仲裁）、[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（单真源原子写回与 Undo）、[`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（放大模态/移动端 Sheet 入栈）、[`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)（已封存实验 Seal 只读守卫：禁止改分组/清孔/改规格/标异常孔）
- **交互原型**：[`prototypes/proto-plate-384-and-brush.html`](prototypes/proto-plate-384-and-brush.html)（96/384 孔切换、内嵌微缩热图 vs 放大模态小地图、含样本/空白对照/外圈 PBS 严格分离、单框智能标注条、梯度笔刷越界释放与 `Esc` 取消、`excluded_wells` 保留原角色）
- **对标标杆**：Benchling Plate Designer（多图层着色 + 96/384 孔连续梯度填充 + 样本独立单位溯源）+ GraphPad Prism / FlowJo Plate Editor（点击行列头快选 + `Ctrl/Shift` 框选 + 8/12 道移液器方向契合）+ Figma Direct Manipulation（60fps `DragSession` 预览 + 单步原子 Undo）

```yaml rfc-status
module: "嵌入式科学组件"
ceo_summary: "edge_pbs 隔离、缩容防呆与越界拖拽修复已过 L1；待拍板孔板 UI 栈收敛与 384 孔默认密度。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: done
open_gaps: 2
ceo_decisions:
  - id: "D-005F-1"
    question: "三套孔板 UI 栈如何收敛？"
    options:
      - "推荐：收敛至 AsterCore/vizui/plate 单一权威组件双端复用"
      - "继续分端维护"
  - id: "D-005F-3"
    question: "384 孔板在内嵌文档流中的默认视觉密度？"
    options:
      - "推荐：微缩热色点阵卡 + 统计胶囊 + 一键放大精编"
      - "直接展开完整 16×24 交互网格"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 孔板语义与纯 `.md` 单真源闭环** | `[~]` W1+W3 核心已落地 | **已做（Wave 1）**：`edge_pbs` 脱离 `blank` 统计（G-005F-1 / `D-005F-4`）、修复两处 `excluded_wells` 改写为 `blank`（G-005F-2）、清除英文枚举（G-005F-5）与 `PointerCancel` 清理（G-005F-4）。**已做（Wave 3）**：缩容防数据丢失守卫 `ComputePlateShrinkImpact` / `ApplyPlateFormatSwitchChecked` + 默认取消确认横幅（G-005F-6 / `D-005F-2`），以及 `internal/uikit/plate/plate.go` `GestureArbiter` 越界释放与 `CountWellCategories` 分离 `edge_pbs`/`blank`。**待做（M2/M3）**：三栈收敛（`D-005F-1`）、384 孔微缩卡（`D-005F-3`） | 2026-12-30 |
| **中环 · 内核与前端八维完备契约** | `8/8` 已深审 | 补齐统一 Go 组件 API（`AsterCore/vizui/plate`）、三套 UI 栈精确收敛迁移表、形式化科学不变量、定位到内嵌与放大两处 `excluded_wells -> blank` 篡改点 | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` W1+W3 已通过 | `AsterCore/vizui/plate_designer_test.go` + `internal/asterdoc/host_p0_fixes_test.go` + **Wave 3 `AsterCore/asterdoc/plate_shrink_w3_test.go`（`TestPlateShrinkImpact_EmptyAndPureEdgePBSDoNotBlock` / `TestPlateShrinkImpact_DetectsAssignedPinnedExcludedSamplesAndBlank` / `TestPlateShrinkImpactInDoc_DetectsDataTableReadings`）+ `internal/asterdoc/plate_shrink_guard_test.go`（`TestPlateFormatSwitchChecked_GuardsDataLossWithoutMutation` / `TestPlateUI_EdgePBSBlankSeparationAndLocalizedRoles` / `TestPlateUI_OOBReleaseAndPointerCancelNeverStick` / `TestPlateUI_ShrinkConfirmGuardDefaultsToCancel`）** `-race` 全绿 | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 3.2K 真机签收 | 对照交互原型，在 96/384/24/6 孔板内嵌态、桌面放大模态、移动端全屏 Sheet、Run 加样态的 4 视口×4 主题 3.2K `@2x` 审验待执行 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确源码）

| 编号 | 严重度 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|
| **G-005F-1** | `P0 · 科学铁律违规` | **`vizui/plate_designer.go` 把 `edge_pbs` 混入吸光度 `blank` 统计**：`AsterCore/vizui/plate_designer.go:120-138`（`WellCounts`）写死 `if role == "blank" \|\| role == "edge_pbs" { blank++ }`（`:132`），违背核心铁律 3（**绝不把 `edge_pbs` 护城河孔混入吸光度 `blank`**）；后端 `AsterCore/asterdoc/plate_layout.go:48-49, 197, 261` 已明确区分 `BlankWells` 与 `EdgePBSWells`，但前端统计将其合二为一。 | `vizui/plate_designer.go` / 下游酶标仪空白扣除 |
| **G-005F-2** | `P0 · 科学语义篡改（双点命中）` | **内嵌渲染与放大模态两处同时把无角色的异常排除孔静默改成 `blank`**：实查命中两处——① 内嵌孔板转换 `AsterLab/prototypes/mygo-run/internal/asterdoc/view.go:4383-4384`；② 放大模态 `plateOverlay()`（`:5488`）的 `view.go:5539-5540`——均写死 `if excludedSet[strings.ToUpper(well)] && roleVal == "" { roleVal = "blank" }`！导致被标记为气泡/污染排除（`excluded_wells`）的实验孔在两处视图都被误渲染成空白对照孔，污染视觉判读。 | 内嵌孔板视图 & 放大模态 |
| **G-005F-3** | `P0 · 三套平行 UI 栈分裂` | **`plate` 存在 3 套互相割裂的前端实现（违反铁律 4 单一权威内核）**：① `AsterLab/prototypes/mygo-run/internal/uikit/plate/plate.go`（4,226 LOC）+ `plate_ops.go`（3,147 LOC）负责编辑器内嵌、放大模态、移动端 Sheet 与 Run 态 `DosingChecklistState`（`:233`）；② `AsterLab/prototypes/mygo-run/internal/asterdoc/docengine_bridge.go:550-680`（841 LOC）用 `interact.MatrixBrush` 另搭一套绝对定位叠绘的梯度笔刷画布；③ `AsterCore/vizui/plate_designer.go`（828 LOC）另建一套独立 `PlateDesignerState`（`:18`，甚至**缺失 6 孔与 384 孔支持** `:52-59`、自建脱离文档的 `UndoStack` `:32-33`）。同一组件在主应用、Storybook 与 AsterNous 之间行为分裂。 | `AsterCore/vizui` ↔ `AsterLab/uikit/plate` ↔ `AsterNous` |
| **G-005F-4** | `P0 · 指针拖出边界卡死` | **孔板拖拽框选未接入统一手势仲裁器**：① `internal/uikit/plate/plate.go:1540-1600` 把 `handleBrushPointer` 逐孔挂在 `btn` 上，移出孔板外框松手易丢 `PointerRelease`；② `AsterCore/vizui/plate_designer.go:629-685` 无 `PointerCancel` 与窗口级越界转发，`st.dragActive` 易卡死；详细仲裁机制收口于 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)。 | 桌面框选 / 移动端笔刷 |
| **G-005F-5** | `P1 · 工程黑话与英文枚举泄漏` | **面向科研用户界面直接输出英文原始枚举与默认标题**：`AsterCore/vizui/plate_designer.go:61` 默认标题写死 `"%d-well plate"`；`:721` 按钮写死 `"Blank"`；`:757` 悬停 HUD 直接拼原始 `ws.Role`（如 `"当前孔位 B2 · Control (treatment)"`），违反铁律 1。 | `vizui/plate_designer.go` |
| **G-005F-6** | `P1 · 已有实测数据保护断链` | **`PlateHasRecordedData` 未拦截缩容切换**：`AsterCore/asterdoc/plate_layout.go:298-355` 已完善检测异常孔、样本号、关联 `data_table` 读数与 `attachment` 照片，但 `BuildPlateFormatSwitchPatch`（`plate_ops.go:1629`）与 `ApplyPlateFormatSwitch`（`:1644`）直接调用 `PrunePlateForDimensions`（`:1458`）静默裁剪越界孔位，若越界孔已有 `data_table` 读数将导致历史数据孤儿化。 | 规格切换 / 一键自动排布 |
| **G-005F-7** | `P1 · 梯度笔刷双轨叠加对齐脆弱` | **`docengine_bridge.go:617-670` 用绝对定位空 `ui.Box` 手绘孔圈叠加在 `MatrixBrush` 上**，一旦缩放比例或字体度量在 3.2K/402px 产生 `0.5px` 像素取整漂移，组色环与 `⊘` 排除标记会与底层笔刷格子错位，且切换「梯度笔刷模式」会整块替换 `plateui.View` 产生视觉跳变。 | 梯度稀释拖选模式 |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-005F-1** | **三套孔板 UI 栈（`uikit/plate` vs `vizui/plate_designer` vs `MatrixBrush`）如何收敛？** | **A（推荐）· 以 `AsterCore/vizui/plate` 为唯一权威引擎吸收 `uikit/plate` 全部生产能力 + 原生内嵌 `MatrixBrush` 梯度图层**：分阶段沉降收敛（供 `AsterLab` 与 `AsterNous` 100% 同源复用），废除 `docengine_bridge.go` 的双层叠加 hack 与 `plate_designer.go` 的私有 `UndoStack`。<br>**B · 保留 `AsterLab/uikit/plate` 为桌面主实现，仅在 `vizui/plate_designer.go` 补齐 bug**。 | **推荐 A**：一次收敛彻底对齐铁律 4（单一权威内核与人机同源）。 |
| **D-005F-2** | **96 孔板「缩容改规格」（如 96 → 24 孔）或「已有读数重排」时的防呆策略** | **A（已按推荐落地 · W3）· 检测受影响孔位后克制中性确认框**：`ComputePlateShrinkImpact` / `ComputePlateShrinkImpactInDoc` 扫描越界已分配/锁定/排除/样本孔及关联 `data_table`/`attachment` 读数（纯 `edge_pbs` 不阻断），`ApplyPlateFormatSwitchChecked` 与 `ShrinkConfirmState` 横幅默认推荐安全 `取消（保留原板）`，仅用户显式确认才裁剪。<br>**B · 直接裁剪并在右上角 Toast 给撤销**。 | **`[x]` 已落地（W3）**：彻底消除缩容导致实测读数孤儿化的风险。 |
| **D-005F-3** | **384 孔板（16×24）在内嵌文档流中的默认视觉密度** | **A（推荐）· 内嵌态默认展示「高密度微缩热色矩阵卡 + 统计胶囊 + 一键放大精编」**：384 孔在 720px 文档列宽下每孔仅 `22px`；内嵌态展示清晰 16×24 几何点阵与图例（悬停看详情、点击整行/整列快选），单孔精编或梯度拖选一键打开居中放大模态（支持 `60%–200%` 缩放与小地图定位，参见 [`prototypes/proto-plate-384-and-brush.html`](prototypes/proto-plate-384-and-brush.html)）。<br>**B · 内嵌态直接铺开 `ScrollX` 超宽 384 孔板**。 | **推荐 A**：兼顾 3.2K/1440/960/402 四档视口可读性与零横滚疲劳。 |
| **D-005F-4** | **`edge_pbs` 外圈 PBS 护城河的默认开关与统计展示** | **A（推荐）· 96 孔板新建默认关闭外圈 PBS（仅在用户右键/按钮或语义明确要求时开启），开启后顶栏独立计数 `含样本 X · 空白对照 Y · 外圈 PBS Z`**：三类孔位用三种明确几何语言区分（实心色点 = 样本、空心细圈 = 吸光度 `blank`、灰斜线虚圈 = `edge_pbs` 护城河），绝不混淆。 | **推荐 A**：彻底落实铁律 3（绝不静默假定外圈 PBS，绝不把 `edge_pbs` 混入 `blank`）。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 1.1 核心目标（In-Scope）
1. **全规格湿实验容器覆盖**：原生支持 `6 (2×3)`、`12 (3×4)`、`24 (4×6)`、`48 (6×8)`、`96 (8×12)`、`384 (16×24)` 标准孔板及自定义 `rows × cols`（上限 `32×48`），完整支持 `row`（12 道移液器横向）与 `col`（8 道移液器纵向）排布方向。
2. **直觉式多图层标注与笔刷**：框选/点击/`Ctrl` 增选/`Shift` 矩形选/行列头全选/键盘方向键选中孔位后，通过底部**单框智能标注条**（`ApplyUnifiedPlateAnnotation`，`plate_ops.go:43`）一步写入分组、独立样本（`样本:M1,M2,M3`）、角色（`角色:空白/NTC/标准品/阴性对照/阳性对照`）、正交实验因子（`药物:Cisplatin`）或连续梯度稀释（`浓度:100/2 uM` 或梯度笔刷拖线）。
3. **保护性自动排布与锁孔机制**：`Pinned` 与 `GroupID/Role` 严格正交；「自动排布」强制先出非破坏性 `LayoutDiffPreview`（保留锁定/新增/移动/移除/冲突），确认后单步提交；超容量自动提示拆板（`PlateLayoutPlan.Plates`）。
4. **Run 台面逐孔加样与 Seal 只读守卫**：`ModeRun` 自动锁定结构编辑，启用 `DosingChecklistState`（按 8/12 道排枪顺序逐孔高亮、跳过 `edge_pbs` 与已排除孔、标记 `excluded_wells`）；[`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) `ModeSealed` 下**全部写操作（含加样打卡与异常孔标记）彻底只读禁用**，保留悬停查详情与导出只读快照。

### 1.2 明确不做（Non-Goals）
- 不在孔板设计器内直接做 4PL 曲线拟合或显著性检验（定量分析归 [`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)）。
- 不做 3D 液体晃动或拟物移液枪动画（严守几何化优先铁律 2）。
- 不将孔板数据拆出独立二进制文件（100% 持久化于纯 `.md` ```` ```asterlab ```` `kind: plate` `schema: 1`）。

---

## 2. 外环：面包板业务流（6 步回路）+ 8 列标准纯 `.md` Schema 契约表

### 2.1 六步业务回路
1. **入口触点（含互斥规则）**：底部 `+` / `/` / 右键 `插入 ▸ 96 孔板设计` / `ComponentBrowser("plate")` / AsterNous 写入；点击孔板右上角「放大」打开居中模态（桌面）或全屏 Sheet（移动端）。**互斥规则**：放大模态入 `Shell.Layers`（[`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)）阻断底文档快捷键；进入梯度笔刷模式隐藏文本标注输入框；手势主权严格服从 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md)。
2. **前置防呆**：坐标边界校验、`PlateHasRecordedData` 拦截缩容/重排、`ModeRun` 禁用结构修改、[`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) `ModeSealed` 全面只读守卫（顶部显示只读封存微标，禁任何写入回调）。
3. **过程反馈**：框选与梯度拖线通过 `docengine.DragSession`（`AsterCore/docengine/drag_session.go:13`）内存中 60fps 预览浓度与脏子树，期间零 YAML 写盘、零 Undo 压栈；悬停绘制十字准星与固定高度中文 HUD。
4. **终态收敛**：松手/回车/确认 → 单次 `ApplySemanticTx` 原子写回纯 `.md` `plate@1` 块，产生 **1 条文档级 Undo 记录**；自身哈希登记入自回声抑制，零子树重建、零丢焦。
5. **ERP 可恢复错误**：非法梯度参数轻摇输入框并保留已选孔位；锁定孔冲突按 `PolicySkipPinned` 跳过并单行告知「已保留 N 个锁定孔位」。
6. **跨表面同步**：变更即时同步至下游 `seeding`/`ratio_dilution`/`serial_dilution`/`group_mastermix`（`ScopeCellSeededWells` 排除 `blank` 与 `edge_pbs`）、`group_table` 复孔校验、`plate_heatmap`/`data_table`、悬浮备料速记本及 SVG/PNG/Tidy CSV 导出。

### 2.2 八列标准纯 `.md` Schema 契约表（`plate@1`）

| # | 字段 / 语法 | 载体 | 规范定义 | 权威归属 | 默认值 | 科学校验与红线 | 兼容性 |
|---|---|---|---|---|---|---|---|
| 1 | `kind: plate`, `schema: 1`, `id`, `title` | ```` ```asterlab ```` | 块标识与人类可读标题（绝不默认英文 `"96-well plate"`） | `AsterCore/asterdoc/asterdoc.go` | `title: "96 孔板"` | `id` 文档内唯一；对用户界面零暴露 `blk-` 前缀 | 100% 兼容既有 `.md` |
| 2 | `format`, `topology`, `rows`, `columns` | `plate@1` | `format ∈ {6,12,24,48,96,384}`；`topology: "plate"` | `plate_layout.go:116` | `format: 96, rows: 8, columns: 12` | 缩容时若存在越界已占孔/实测读数必须按 D-005F-2 确认 | 兼容未写 `rows/columns` 的旧板 |
| 3 | `groups` | `map[groupID][]well` | 逻辑组到规范大写坐标（无前导零 `"A1"`）映射 | `plate_layout.go` + `plate_ops.go` | `{}` | 同一孔位最多归属 1 个组；按行/列序去重排序 | 100% 兼容 |
| 4 | `samples` | `map[well]sampleID` | 独立生物样本/实验单位 ID（如 `"Ctrl-1"`, `"M03"`） | `plate_ops.go:236-312` | `{}` | **防伪重复铁律**：同一 `sampleID` 占 3 孔时独立 `n=1, tech_repeats=3` | 与 `group_table` / `group_compare` 强绑定 |
| 5 | `roles` | `map[well]role` | `sample \| vehicle \| blank \| edge_pbs \| positive_control \| negative_control \| standard \| ntc` | `plate_target.go:258` + `plate_layout.go:197, 261` | 缺省为 `""`（未指定角色） | **`edge_pbs` 与 `blank` 物理隔离**：详见 §3.2 形式化不变量 | 兼容旧 `"control"` → `"vehicle"` |
| 6 | `layers` & `factors` | `map[dim]map[well]val` | 正交实验维度（浓度/药物/时间点等），无组空白板梯度存 `layers`，有组同步写 `factors` | `plate_ops.go:905-940` | `{}` | 支持连续数值色阶解析与多值过滤 | 向后兼容仅含 `factors` 旧文档 |
| 7 | `fill_ops` & `overrides` | `[]FillOp`, `[]CellOverride` | 声明式梯度操作（Stratum-1）与人工单孔锁定 `pinned: true`（Stratum-2） | `docengine/materialize.go` | `[]` | `pinned: true` 与 `GroupID/Role` 正交；重排按 `PolicySkipPinned` 保留 | 兼容无 `fill_ops` 静态板 |
| 8 | `excluded_wells` | `[]well` | 运行/质控排除的异常孔（污染/气泡/漏加） | `plate_ops.go:1909` | `[]` | **绝对禁止改写原 `roles[w]` 或 `groups[w]`**（修复 G-005F-2 双处 bug） | 供 `plate_heatmap` / `analysis` 自动过滤 |

### 2.3 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

#### ① 引用公理清单
- `SCI-001`：浓度梯度显式单位（默认 `µM`，支持 `nM/mM/µg·mL⁻¹`），按 3 位有效数字修约（禁 `33.3333 uM`）。
- `SCI-002`：按 12 道行/8 道列排枪习惯填充与加样；梯度非法参数与规格缩容切换零静默覆写或静默裁剪。
- `SCI-003`：`edge_pbs` ≠ `blank` ≠ `sample` 严格隔离；`excluded_wells` 正交叠绘 `⊘` 不改原角色；CRD/RCBD 含尾块洗牌且锁 `pinned`/`blank`/`edge_pbs`/`excluded`。
- `SCI-004` / `SCI-005`：关联读数表时缩容必经确认弹窗（修复 1-based `c >= 1 && c <= targetCols` 假阳性）；导出 SVG/PNG 分离三元统计；全中文角色文案，禁红框/绿勾/英文枚举。

#### ② 内核 ↔ UI 字段映射矩阵（`plate@1`）
| 内核字段 | UI 状态 | 说明 / 修复要点 |
| :--- | :--- | :--- |
| `Format / Rows / Columns / Topology` | 主面板露出 | 缩容经 `ApplyPlateFormatSwitchChecked` + `ShrinkConfirmState` |
| `Groups / Samples / Replicates` | 主面板露出 | 分开统计独立样本 `n` 与复孔数 |
| `Roles` (`sample`/`blank`/`edge_pbs`/`vehicle`/对照/标准/ntc) | 主面板露出 | 三元独立计数；修复 `plate_target.go` 不再混 `edge_pbs` 入 `blank` |
| `Layers / Factors / FillOps` | 主面板露出（梯度条） | 暴露 `Include0` 末孔 0 浓度开关与 `Direction` |
| `PinnedWells / ExcludedWells` | 主面板露出 | 补齐移动端 `RenderMobilePlateStudio` 透传，移除残留 `excluded -> blank` |
| `Direction` (`row`/`col`) & `RandomizePlateLayout` | 折叠进阶 | 驱动加样顺序（跳过空孔/外圈/排除孔）；补 RCBD 尾块洗牌 |

#### ③ 默认模式与台面心智声明
- 默认 `96 孔板 (8×12)`、**默认关闭 `edge_pbs`**（用户按需一键开启，避免误判仅 60 孔可用）、默认按行（`row` 适配 12 道排枪）；台面加样 `ActiveWells` 仅遍历已分配有效孔。

#### ④ 单位、仪器修约精度与零静默覆写表
| 字段 | 单位控件 | 显示修约 | 输入 `0` / 非法值行为 |
| :--- | :--- | :--- | :--- |
| 梯度起始浓度 `TopVal` | 同行单位框（默认 `µM`） | 3 位有效数字（禁 `33.3333`） | 保留草稿并提示 `> 0`，不回退 `100` |
| 稀释倍数 `Factor` | 预设 `÷2/÷3/÷3.162/÷10` + 自输 | 最多 3 位小数 | `≤1`/非法提示 `> 1`，不回退 `2` |
| 规格 `Format` | 下拉（`6/12/24/48/96/384`） | 整数孔数 | 越界缩容默认取消，取消则零修改 |

#### ⑤ 真实湿实验手算演练（Bench Walkthrough）
- 96 孔板 CCK-8 药敏：开启外圈 PBS（36 孔 `edge_pbs`），`B2–D2` 光学空白（3 孔 `blank`），`B3–D10` 3 复孔 × 8 浓度 3 倍比梯度（`100 → 33.3 → 11.1 → 3.70 → 1.23 → 0.412 → 0.137 → 0 µM`），`C5` 标异常排除。
- 验收真值：统计栏显示 `含样本 24（已排除 1）· 空白对照 3 · 外圈 PBS 36`（总 `63/96`）；`C5` 叠绘 `⊘` 不变 `blank`；缩容至 24 孔正确拦截 `B7–D10` 且**不误伤第 6 列 `B6–D6`**。

---

## 3. 统一 Go 组件 API、科学不变量与三栈收敛迁移方案

### 3.1 统一 Go 组件 API（`AsterCore/vizui/plate`）

```go
package plate // github.com/LLLin000/AsterCore/vizui/plate (唯一权威 UI 内核，供 AsterLab 与 AsterNous 同源复用)

type PlateFormat int

const (
	Format6   PlateFormat = 6   // 2×3
	Format12  PlateFormat = 12  // 3×4
	Format24  PlateFormat = 24  // 4×6
	Format48  PlateFormat = 48  // 6×8
	Format96  PlateFormat = 96  // 8×12
	Format384 PlateFormat = 384 // 16×24
)

type WellRole string

const (
	RoleUnset     WellRole = ""
	RoleSample    WellRole = "sample"
	RoleVehicle   WellRole = "vehicle"
	RoleBlank     WellRole = "blank"     // 仅光学/酶标仪空白扣除；严禁与 edge_pbs 混计
	RoleEdgePBS   WellRole = "edge_pbs"  // 仅防蒸发外圈护城河；不计样本、不计 blank
	RolePosCtrl   WellRole = "positive_control"
	RoleNegCtrl   WellRole = "negative_control"
	RoleStandard  WellRole = "standard"
	RoleNTC       WellRole = "ntc"
)

type PlateMode uint8

const (
	ModeDesignInline  PlateMode = iota // 文档内嵌态（384 孔自动微缩热色矩阵卡）
	ModeDesignModal                    // 桌面居中放大模态 / 移动端全屏 Sheet（含小地图与缩放）
	ModeGradientBrush                  // 单图层原生集成梯度笔刷（取代 docengine_bridge 绝对定位叠绘）
	ModeRunDosing                      // 台面逐孔加样打卡（锁定结构，仅允许打卡与标 excluded_wells）
	ModeSealedReadOnly                 // XC-2026-012 电子签章封存只读态（硬禁全部写操作）
)

type PlateWell struct {
	Coord      string            // 规范大写无前导零，如 "A1".."P24"
	GroupID    string
	SampleID   string
	Replicate  int
	Role       WellRole
	Pinned     bool
	Excluded   bool              // 独立于 Role/GroupID！渲染 RED ⊘，绝不篡改 Role 为 blank
	Layers     map[string]string // 正交维度：concentration / drug / timepoint ...
	HasReading bool              // 来自绑定 data_table 实测读数标记
}

// WellSummaryCounts 严格分离三类互不相容的科学计数，从类型系统根治 G-005F-1。
type WellSummaryCounts struct {
	SampleWells  int // 含细胞/样本孔（排除 blank、edge_pbs 与无分配空孔）
	BlankWells   int // 仅光学空白 Role == RoleBlank
	EdgePBSWells int // 仅外圈护城河 Role == RoleEdgePBS
	Excluded     int // 异常排除孔（与以上可重叠，不篡改原 Role）
	Pinned       int // 人工锁定孔
	EmptyWells   int // 未分配空孔
}

type PlateModel struct {
	ID        string
	Title     string // 默认中文，如 "96 孔板"，严禁英文 "96-well plate"
	Format    PlateFormat
	Rows      int
	Cols      int
	Direction asterdoc.PlateLayoutDirection
	Wells     map[string]PlateWell
	Groups    []GroupMeta
}

type PlateSelection struct {
	Selected   map[string]bool
	AnchorWell string
	Hovered    string
	FocusCoord string // 键盘方向键聚焦孔
}

type PlateDosingState struct {
	CurrentWell string
	DosedWells  map[string]bool
	Skipped     map[string]bool
	Order       []string // 自动跳过 edge_pbs 与 excluded_wells
}

// PlateHostCallbacks 全部写入统一经宿主提交至 XC-2026-001 文档 Undo 栈（废除私有 UndoStack）。
type PlateHostCallbacks struct {
	OnAnnotate     func(wells []string, rawInput string) error
	OnCommitFillOp func(op asterdoc.FillOp) error
	OnTogglePin    func(wells []string) error
	OnToggleExcl   func(wells []string, reason string) error // ModeSealedReadOnly 下宿主亦二次硬拦
	OnSwitchFormat func(next PlateFormat, confirmedPrune bool) error
	OnApplyAuto    func(plan asterdoc.LayoutDiffPreview) error
	OnDosingMark   func(well string, dosed bool) error
	OnOpenModal    func()
	OnExport       func(kind string) error // "svg" | "png" | "tidy_csv"
	GestureArbiter GestureLeaseProvider    // 接入 XC-2026-005 指针租约，越界/PointerCancel 零卡死
}

type PlateRenderProps struct {
	Model        PlateModel
	Selection    *PlateSelection
	Mode         PlateMode
	ColorLayer   string // "group" | "role" | "factor:<dim>" | "dosing"
	Zoom         float32
	ShowMinimap  bool
	Dosing       *PlateDosingState
	PendingDiff  *asterdoc.LayoutDiffPreview
	ReadOnlyHint string // 如 XC-2026-012 传入「已电子签章封存 · 仅只读查看」
	Callbacks    PlateHostCallbacks
}

func ComputeWellCounts(m PlateModel) WellSummaryCounts
func RenderPlate(tok tokens.Tokens, props PlateRenderProps)
```

### 3.2 `edge_pbs` vs `blank` 与 `excluded_wells` 形式化不变量

1. **三元互斥角色不变量（`edge_pbs` ≠ `blank` ≠ `sample`）**：
   - `∀w ∈ Plate: IsSampleWell(w) ⟺ (w.Role ∉ {blank, edge_pbs}) ∧ (w.Role ≠ "" ∨ w.GroupID ≠ "")`；
   - `∀w ∈ Plate: IsOpticalBlank(w) ⟺ (w.Role == "blank")`（**严禁写成 `role == "blank" || role == "edge_pbs"`**）；
   - `∀w ∈ Plate: IsEdgePBS(w) ⟺ (w.Role == "edge_pbs")`；
   - **消费方约束**：配液 `ScopeCellSeededWells`（`plate_target.go:279`）排除 `blank` 与 `edge_pbs`；酶标仪空白扣除与 `plate_heatmap` 仅采集 `IsOpticalBlank(w)`；Run 加样打卡 `PlateDosingState.Order` 自动跳过 `edge_pbs` 与 `excluded_wells`。
2. **异常孔保角色不变量（`excluded_wells` 正交原则）**：
   - `Excluded(w)` 是独立布尔维度（源存于 `plate.ExcludedWells`），**任何渲染、转换、导出或放大模态不得因 `Excluded(w) == true` 而改写 `w.Role`、`w.GroupID` 或 `w.SampleID`**（彻底修复 `view.go:4383-4384` 与 `:5539-5540` 两处 bug）；
   - 统计口径：有效定量分析样本集合 `ValidAnalysisWells = { w | w ∈ SampleWells ∧ ¬Excluded(w) }`，UI 同步披露「含样本 X（已排除 E）· 空白对照 Y · 外圈 PBS Z」；
   - 当 `Mode == ModeSealedReadOnly`（[`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)）时，禁止修改 `excluded_wells`。
3. **零静默截断与保护锁孔不变量**：
   - `ComputePlateLayout`（`plate_layout.go:116`）超容量必拆多板并报中文说明；
   - `PlateHasRecordedData`（`plate_layout.go:298`）返回 `true` 时，自动重排或缩容切换（`BuildPlateFormatSwitchPatch` `plate_ops.go:1629`）必须经用户显式确认且支持 1 步 `Ctrl+Z` 恢复。
4. **零歧义多板目标解析**：文档存在 ≥2 块孔板时，`ResolveOperationTargetInContext`（`plate_target.go:181-205`）强制要求显式 `ContainerID`。

### 3.3 三套 UI 栈收敛迁移方案（3-Stack Convergence Plan）

| 现有文件 / 类型 | 当前职责 (LOC) | 迁移处置 | 收敛目标 | 阶段 |
|---|---|---|---|---|
| `AsterCore/asterdoc/plate_layout.go` | 核心排布/溢板/`PlateHasRecordedData` (1,161) | **保留（Keep）** | 继续作唯一排布与数据保护算法核 | — |
| `AsterCore/asterdoc/plate_target.go` | 目标孔位解析 (592) | **保留（Keep）** | 继续作下游计算唯一目标解析核 | — |
| `AsterCore/docengine/drag_session.go` | 60fps 拖拽预览事务 (189) | **保留（Keep）** | 被 `AsterCore/vizui/plate` 直接驱动 | — |
| `AsterUI/geo/interact/matrix_brush.go` | 底层梯度拖线数学与命中原语 (553) | **保留并下沉（Keep）** | 由 `vizui/plate` 在同一坐标网格内原生绘制（消除双层叠加） | M2 |
| `AsterCore/vizui/compact_plate.go` & `projection_plate.go` | 紧凑卡 / 投影卡 (203 + 375) | **吸收合并（Absorb）** | 归入 `AsterCore/vizui/plate` 内嵌/紧凑视图预设 | M2 |
| `AsterCore/vizui/plate_designer.go` (`PlateDesignerState`, 私有 `UndoStack`) | 第二套孔板 UI (828) | **废弃（Deprecate & Remove）** | 先修 P0（`edge_pbs`/英文枚举）后迁入 `vizui/plate`，删除私有 `UndoStack` | M1→M2 |
| `AsterLab/.../internal/asterdoc/docengine_bridge.go:550-680`（绝对定位叠绘 `ui.Box`） | 梯度笔刷双轨叠加 hack (841 中 ~200) | **废弃（Deprecate & Remove）** | 由 `vizui/plate` `ModeGradientBrush` 单画布同坐标渲染替代 | M2 |
| `AsterLab/.../internal/uikit/plate/plate.go` (`Props`, `DosingChecklistState`, `TouchMode`) | 主应用内嵌/放大/Sheet UI (4,226) | **逐步迁移为薄包装（Migrate→Thin Wrapper）** | 核心渲染、384 微缩卡、加样打卡、手势租约上收至 `AsterCore/vizui/plate`；原包留薄兼容适配层并在 M3 完成调用方切换后归档 | M2→M3 |
| `AsterLab/.../internal/uikit/plate/export.go` | SVG/PNG/CSV 导出 (367) | **保留导出适配（Keep）** | 与 [`FS-2026-024`](FS-2026-024-export-manuscript-archive.md) 导出管线共享 | — |
| `AsterLab/.../internal/asterdoc/plate_ops.go` | 纯逻辑标注/按键/格式切换/排除孔 (3,147) | **拆分保留（Split & Keep）** | 纯算法下沉 `AsterCore/asterdoc`，宿主接线留在 `internal/asterdoc` | M2 |

### 3.4 L1 人类真实操作测试矩阵（`TestPlateDesigner_*`）

| 用例 ID | 模拟人类真实操作步骤 | 必过断言 |
|---|---|---|
| `TestPlateDesigner_BoxDragAndOutOfBoundsRelease` | 鼠标在 `B2` 按下拖至 `D5` 再拖出孔板右下方 `+60px` 松手 | 选区按坐标钳制、`dragActive == false`、后续滑过不改选区、外层编辑器零文本选区 |
| `TestPlateDesigner_EdgePBSNotCountedAsBlank` | 开启外圈 PBS + 将 `B2,B3` 设为光学 `blank` + 将 `C2:C4` 设为 `treatment` | 顶栏显示 `含样本 3 · 空白对照 2 · 外圈 PBS 36`；`ScopeCellSeededWells` 返回精确 3 孔 |
| `TestPlateDesigner_ExcludedWellPreservesRoleInInlineAndModal` | 将 `C2`（`treatment`）标记异常排除，同时核查内嵌视图与 `plateOverlay` 放大模态 | 两处 `C2` 均保留 `treatment` 并叠绘红色 `⊘`，绝不被改写为 `blank`（回归 `view.go:4383, 5539`） |
| `TestPlateDesigner_UnifiedAnnotationAndGradientBrush` | 框选 `B2:B7` 输入 `浓度:100/2 uM` 回车；再拖梯度笔刷 `C2→C7` 并中途按 `Esc` | `B2:B7` 写入精确梯度且 1 步 `Ctrl+Z` 完整撤销；`C2→C7` 按 `Esc` 后 0 变更、0 写盘 |
| `TestPlateDesigner_ProtectedAutoFillAndPinnedSkip` | 锁定 `B2` 后点「自动排布」查看差异预览，先「取消」再「应用」 | 取消 0 变更；应用后 `B2` 100% 保持原组与锁定状态 |
| `TestPlateDesigner_RecordedDataBlocksSilentShrink` | 绑定 `data_table` 含 `H12` 读数后尝试 96 → 24 孔缩容 | 触发保护拦截提示受影响孔位，取消后原板 100% 无损 |
| `TestPlateDesigner_RunModeDosingAndSealedReadOnly` | 切 Run 态用空格打卡并标 1 孔异常；再切 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) `ModeSealedReadOnly` | Run 态自动跳过 `edge_pbs`/`excluded_wells`；Sealed 态禁一切写操作（含打卡与标异常） |
| `TestPlateDesigner_4ViewportsDefensiveLayout` | 3.2K / 1440 / 960 / 402 × 4 主题渲染 6/24/96/384 孔板 | 402px 下渲染紧凑汇总卡不爆宽，点击展全屏 Sheet；384 孔内嵌呈微缩热图+小地图模态；0 规范违规 |

---

## 4. 中环前端八维契约与六轴组合交叉矩阵

- **① `5+N` 状态机**：`Empty` / `Ideal` / `PreviewDiff` / `GradientBrush` / `RunDosing` / `SealedReadOnly`（[`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md)） / `ErrorGuard`。
- **② 焦点 / IME / 键盘**：单框标注条本地草稿 Signal + `st.Composing()` 保护；网格支持 `↑↓←→` + `Shift` + `Enter` + `Delete` + `Esc` 退选区；模态关闭焦点归位（[`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)）。
- **③ 4 视口防御布局**：3.2K/1440 居中限宽，960 紧凑单列，402px 自动切紧凑汇总卡（展全屏 Sheet）；标注条原子 `Label+Input` 防孤立换行。
- **④ 原子 Undo/Redo**：移除 `vizui/plate_designer.go:32-33` 私有 `UndoStack`，统一走文档主 Undo 栈（[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)）。
- **⑤ 文案红线**：全中文科学术语（`空白对照` / `外圈 PBS` / `阴性对照` / `阳性对照` / `标准品` / `无模板对照` / `实验样本`），零 `treatment`/`vehicle`/`96-well plate`/`SC-01`。
- **⑥ 单真源 & ⑦ 兄弟清扫**：收敛三套 UI 栈至单一权威 `AsterCore/vizui/plate`，同步清扫 `plate_heatmap`（[`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)）与 `cryo_box`（[`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md)）共用同一套坐标解析、色板与 [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) 手势仲裁器。
- **⑧ 六轴组合交叉矩阵**：
  1. `× 插入路径`：`+`/`/`/右键插入默认 96 孔板后光标落 `CloseLine + 1`，首帧渲染完整卡片；
  2. `× 跨块拖拽（1→2→3）`：走 `FS-2026-005` 拖拽冻结遮罩 + `XC-2026-005` 外层拖选静音；
  3. `× 块内填表/刷孔 × 外层同步`：经 `LastSelfHash` 自回声抑制，刷孔与敲中文组名 0 丢焦、0 整树重建；
  4. `× <step> 嵌套与 BOF/EOF`：支持嵌在 `<step>` 内，删板不破坏 `</step>`；
  5. `× Undo/分屏/Run/Seal`：分屏镜像刷孔不抢焦点；Run 态结构只读可打卡；Seal 态全面只读；
  6. `× 4 视口极端宽度`：384 孔与 96 孔在窄分屏/402px 零截断、零横向溢出卡片。

---

## 5. 分阶段里程碑、内环验收与 PDCA 台账

### 分阶段里程碑
- **M1（P0 红线清零）**：修复 `edge_pbs` 混入 `blank` 计数（G-005F-1）、修复 `view.go:4383` 与 `:5539` 两处把异常孔改写为 `blank`（G-005F-2）、清理英文枚举（G-005F-5）、接入 `XC-2026-005` 手势仲裁（G-005F-4）与 `XC-2026-012` Seal 只读守卫。
- **M2（单一权威栈收敛）**：落地 `AsterCore/vizui/plate` API，废除 `docengine_bridge.go` 双层叠加与 `plate_designer.go` 私有 `UndoStack`（D-005F-1），补齐缩容/重排实测数据保护弹窗（G-005F-6）。
- **M3（384 孔与移动端打磨）**：384 孔微缩内嵌卡 + 放大模态小地图（对齐 [`prototypes/proto-plate-384-and-brush.html`](prototypes/proto-plate-384-and-brush.html)），4 视口×4 主题 `@2x` 像素终审。

### 内环验收门禁
- [x] L1（Wave 1 P0 + Wave 3 缩容守卫 & OOB 拖拽已通过）：`TestPlateDesigner_EdgePBSNotCountedAsBlank`、`TestPlateDesigner_OutOfBoundsAndPointerCancelDragCleanup`、`TestPlateDesigner_LocalizedChineseLabels`、`TestHostP0_ExcludedWellPreservesEmptyRole_G005F2`、`TestPlateShrinkImpact_EmptyAndPureEdgePBSDoNotBlock`、`TestPlateShrinkImpact_DetectsAssignedPinnedExcludedSamplesAndBlank`、`TestPlateShrinkImpactInDoc_DetectsDataTableReadings`、`TestPlateFormatSwitchChecked_GuardsDataLossWithoutMutation`、`TestPlateUI_EdgePBSBlankSeparationAndLocalizedRoles`、`TestPlateUI_OOBReleaseAndPointerCancelNeverStick`、`TestPlateUI_ShrinkConfirmGuardDefaultsToCancel` 在 `go test -race` 全绿；`check_ui_hygiene.py` & `check_mygo_vet.py` 0 违规。*M2/M3 待落三栈收敛与 384 孔微缩卡*。
- [ ] L2：待 3.2K 真机像素审验（对照交互原型，96/384/24 孔板 4 视口 × 4 主题 `@2x`）。

### PDCA 台账
| 日期 / 版本 | 真机 / 审计现象 | 根因 | 兄弟清扫 | 新增回归 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / `v0.1.20` | 审计发现 `plate` 逾 10k LOC 分裂为 3 套 UI 栈、`edge_pbs` 混入 `blank` 计数、放大模态把异常孔变 `blank`、拖出界卡死 | 历史波次分别在 `uikit/plate`、`docengine_bridge`、`vizui` 叠床架屋；缺跨块手势租约 | 同步清扫 `FS-2026-005B` 与 `plate_heatmap` | 立项 §3.4 8 项回归 + `XC-2026-005` | 正式升格独立 `FS-2026-005F` |
| 2026-12-30 / 实现级深审 | 复核 `view.go` 发现 `excluded_wells -> blank` 篡改同时存在于内嵌（`:4383-4384`）与放大模态（`:5539-5540`）两处；补齐 `AsterCore/vizui/plate` API 与三栈迁移表 | 放大模态代码复制了内嵌渲染转换逻辑导致双份缺陷 | 联动 [`XC-2026-012`](XC-2026-012-esign-seal-worm-audit.md) Seal 守卫与交互原型 | 更新 `TestPlateDesigner_ExcludedWellPreservesRoleInInlineAndModal` 与 `TestPlateDesigner_RunModeDosingAndSealedReadOnly` | 校正行号并补齐 §3.1-§3.3 与原型互链 |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 1 M1 P0 落地**：修复 `plate_designer.go` `edge_pbs` 与 `blank` 分离计数、越界与 `PointerCancel` 清理、中文化标签，并修复 `view.go` 两处 `excluded_wells` 保角色；M2 三栈收敛与缩容拦截、M3 384 孔微缩卡待实施 | — | `AsterCore/vizui/plate_designer.go` + `internal/asterdoc/view.go` | `TestPlateDesigner_EdgePBSNotCountedAsBlank`、`TestPlateDesigner_OutOfBoundsAndPointerCancelDragCleanup`、`TestPlateDesigner_LocalizedChineseLabels`、`TestHostP0_ExcludedWellPreservesEmptyRole_G005F2` | 标为 Partially Implemented · M2 Pending |
| 2026-12-30 / `feat/wave25-wave3` | **Wave 3 M2 缩容防损守卫 & `uikit/plate` OOB 拖拽落地**：`AsterCore/asterdoc/plate_layout.go` 新增 `ComputePlateShrinkImpact` / `ComputePlateShrinkImpactInDoc`；`internal/asterdoc/plate_ops.go` 新增 `ApplyPlateFormatSwitchChecked` / `ApplyPlateFormatSwitchConfirmed`；`internal/uikit/plate/plate.go` 接通 `vizui.GestureArbiter` 越界释放、`ShrinkConfirmState` 默认取消横幅、`CountWellCategories` 分离 `edge_pbs`/`blank`（并保留 `RenderCompactSummaryCard` `"已排 1 / 96 孔"` 兼容）与中文 `RoleLabel` | — | `plate_layout.go` / `plate_ops.go` / `uikit/plate/plate.go` | `TestPlateShrinkImpact_*`、`TestPlateFormatSwitchChecked_GuardsDataLossWithoutMutation`、`TestPlateUI_EdgePBSBlankSeparationAndLocalizedRoles`、`TestPlateUI_OOBReleaseAndPointerCancelNeverStick`、`TestPlateUI_ShrinkConfirmGuardDefaultsToCancel` | `D-005F-2` 标 `[x]`；状态升为 `Partially Implemented (W1 P0 + W3 Shrink Guard & OOB Drag L1 Verified) · M2 Pending` |
