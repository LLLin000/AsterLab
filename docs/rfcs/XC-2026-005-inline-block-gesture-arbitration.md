# [XC-2026-005] 内嵌科学块内部指针手势 vs 外层单缓冲编辑器文本拖选与滚动仲裁协议

- **状态**：`Partially Implemented (Core Arbiter L1 Verified) · M2 Pending`（Wave 0 已落地 `AsterCore/vizui/gesture_arbiter.go` 与 `plate_designer` 越界/取消修复；全组件与移动端统一接入待 M2）
- **模板类型**：横切交叉架构协议（`XC-RFC` · 跨 ≥2 域共享控制权仲裁，遵循 `WORKFLOW_AND_RELEASE.md` §1.5 交叉拆分规则）
- **审计基线**：`AsterLab@697063d` · `AsterCore@466f28f` · `AsterUI@a0c7371`
- **归属模块**：
  - 外层单缓冲编辑器宿主：`AsterLab/prototypes/mygo-run/internal/asterdoc/{live_markdown.go, inline_blocks.go}`
  - 几何交互原语内核：`AsterUI/geo/interact/{engine.go, axis_handle.go, matrix_brush.go, scrub_track.go, curve_node.go, arc_connect.go, cluster_handle.go, radial_dial.go}`
  - 科学组件消费方：`AsterLab/prototypes/mygo-run/internal/uikit/plate/plate.go`、`AsterLab/prototypes/mygo-run/internal/asterdoc/docengine_bridge.go`、`AsterCore/vizui/{plate_designer.go, ratio_prep_block.go, wb_membrane_block.go, plate_heatmap.go, image_compare_block.go, wave6_blocks.go, workflow_dag_block.go, projection_timeline.go, projection_plate.go, projection_ratio.go, editorial_canvas.go}`
- **双向互链关联 RFC**（禁止在下列子 RFC 中重复定义手势仲裁状态机）：
  - 容器底座：[`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)（单缓冲内嵌科学组件生命周期与 `1→2→3` 拖拽防震荡）
  - 独立单组件：[`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)（`plate` 96/384/24/6 孔板框选/梯度笔刷/触控缩放）
  - 科学组件族：[`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md)（`slide_rack`/`gel_lanes`/`wb_membrane_cut`/`cryo_box`/`culture_dish`/`animal_cage`）、[`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)（`plate_heatmap`/`image_compare`/`quantitative_canvas`）、[`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md)（`thermocycler`/`workflow_dag`/`proportional_timeline`）
  - 兄弟内嵌块：[`FS-2026-002`](FS-2026-002-gfm-table-editor.md)（GFM 表格选区/列宽拖拽）、[`FS-2026-003`](FS-2026-003-mermaid-native-engine.md)（Mermaid 节点悬停/缩放灯箱）、[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（外部写回焦点保护）、[`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（全局 `LayerStack` `TierTransientDrag` `Esc` 退栈接入）
- **对标标杆**：Figma Canvas Pointer Capture（严格单主权拖拽租约 + `Esc`/`PointerCancel` 原子回滚）+ Notion / CodeMirror 6（块外起拖整块覆盖不误触块内、块内起拖锁死外层选区）+ Apple iOS UIGestureRecognizer（`Pan` vs `Brush` vs `Pinch` 明确状态竞争）

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "桌面端 Origin-Wins 手势仲裁器已过 L1；待拍板移动端单指滚屏/全屏 Sheet 策略并完成全链路接线。"
rings:
  outer: partial
  middle: done
  l1: partial
  l2: pending
rigor:
  six_dim: done
  domain: na
open_gaps: 2
ceo_decisions:
  - id: "D-XC005-1"
    question: "移动端（402×874）内嵌画布/网格的默认单指手势主权？"
    options:
      - "推荐：内嵌卡默认只读预览（单指恒滚文档），点开全屏 Sheet 精编"
      - "内嵌态直接允许单指涂抹"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 跨表面手势主权闭环** | `[~]` 部分落地 | **已做（Wave 0）**：落地 `Origin-Wins Lease`、`3 DIP` 死区、越界转发、`CancelAll` 重入安全与裸滚轮隔离（D-XC005-2/3 已按推荐落地）。**待做（M2）**：移动端各科学组件统一接入紧凑卡→全屏 Sheet（D-XC005-1）与 `live_markdown` 全链路接线 | 2026-12-30 |
| **中环 · 内核仲裁器与六轴矩阵** | `8/8` 已就绪 | 定位 5 项真代码手势撕裂/粘滞缺陷，锁定 `BlockGestureArbiter`、`SessionController` 接线、完整指针状态机与六轴矩阵 | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` 核心仲裁器已通过 | `AsterCore/vizui/gesture_arbiter_test.go`（`TestGestureArbiter_OriginWinsLease` / `TestGestureArbiter_Deadzone3DIP` / `TestGestureArbiter_OutOfBoundsMoveAndRelease` / `TestGestureArbiter_CancelAllReentrancySafe` / `TestGestureArbiter_WheelModifierIsolation`）+ `TestPlateDesigner_OutOfBoundsAndPointerCancelDragCleanup` `-race` 全绿；*待 M2 补 `TestXC005_InsertBlockLeavesGestureIdle` 等跨层 E2E* | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 L2 实机像素审验 | 桌面 1440 / 移动端 402 下孔板框选、裁膜线微调、画布标尺与跨块文本拖选 `@2x` 实机核验 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至当前 HEAD 精确源码）

| 编号 | 严重度 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|
| **G-XC005-1** | `P0 · 块内拖出边界粘滞` | **指针拖出画布后 `PointerRelease` / `PointerCancel` 丢失导致拖拽态永久卡死**：`AsterCore/vizui/plate_designer.go:629-685`（`canvas.OnPointer`）仅处理 `PointerPress` / `PointerMove` / `PointerRelease`，**完全缺少 `ui.PointerCancel` 分支与窗口级捕获兜底**——鼠标移出 `gridRect` 边界松手后 `st.dragActive` 永久保持 `true`；同类风险见 `AsterLab/prototypes/mygo-run/internal/uikit/plate/plate.go:1524-1602`（`handleBrushPointer` 虽已处理 `PointerCancel`，但挂在单个孔位按钮上，跨孔拖拽依赖兄弟 `btn.OnPointerMove` 转发，移出孔板外框松手无法收到释放事件）。 | `plate` / `plate_designer` / `MatrixBrush` |
| **G-XC005-2** | `P0 · 内外双层手势互抢` | **外层 `live_markdown.go` 拖选与块内笔刷/滑杆缺乏互斥租约**：`inline_blocks.go:636-643` 仅在 `PointerPress` 时置 `ost.LocalEditGuard = otherID == curMod.ID`，**未通知外层 `live_markdown.go:240-242, 4298, 4365, 4435` 的 `pointerDown`/`pointerDragging` 状态机，也未屏蔽块外起拖时的内部 `OnHover`/`OnPointer` 响应**。从块下方（1）向上拖选经孔板或 WB 裁膜轨（2→3）时，虽然 `dragFrozen`（`live_markdown.go:75, 5786`）锁住高度防震荡，但块内仍会触发悬停高亮闪烁。 | 全系列可拖拽内嵌科学块 |
| **G-XC005-3** | `P1 · 移动端单指滚页 vs 笔刷冲突` | **窄屏 `402×874` 触控交互模式分散**：`uikit/plate/plate.go:34-40, 936, 1536-1542` 已实现 `TouchMode`（`Tap`/`RowCol`/`Brush`）与紧凑卡展开全屏 Sheet，但 `vizui/plate_designer.go`、`wb_membrane_block.go`（`AxisHandle`）、`ratio_prep_block.go`（`ScrubTrack`）、`wave6_blocks.go` 与 `image_compare_block.go` 均未统一接入移动触控模式隔离。 | 移动端全科学组件 |
| **G-XC005-4** | `P1 · Esc 取消手势断链` | **多套手势控制器未统一接入全局 `Esc` 退栈**：`AsterUI/geo/interact/engine.go:551-715` 的 `SessionController` 已具备 `BeginDrag`/`UpdateDrag`/`EndDrag`/`CancelActive`，但 `plate_designer.go:41`（`st.dragActive`）与 `uikit/plate/plate.go:46`（`st.pointerDown`）仍维护私有布尔位，未挂入 `XC-2026-010` 的 `TierTransientDrag`；拖拽中途按 `Esc` 无法原子回滚。 | `plate` / `wb_membrane_cut` / `ratio_prep` / `thermocycler` / `quantitative_canvas` |
| **G-XC005-5** | `P1 · 滚轮劫持风险` | **可缩放组件缺乏「非修饰键放行页面滚动」红线**：桌面滚动长实验笔记经过孔板/显微图/定量画布时，若直接消费裸滚轮做缩放会导致页面卡死在画布里。必须统一为裸滚轮归外层 `ScrollView`，`Ctrl/Cmd + 滚轮`（或放大模态）才归画布缩放。 | `plate` / `image_compare` / `quantitative_canvas` / `Mermaid` |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-XC005-1** | **移动端（`402×874`）内嵌画布/网格的默认单指手势主权** | **A（推荐）· 内嵌卡片默认只读预览/点击展开全屏 Sheet（单指恒归文档滚屏），全屏 Sheet 内启用 `点选 \| 笔刷 \| 行列` 触控模式**：文档流单指滑屏 100% 顺滑零误改；展开全屏 Sheet 后放开笔刷/平移/缩放。<br>**B · 内嵌卡片内直接允许单指笔刷，依赖 15° 角度阈值区分滚页 vs 笔刷**。 | **推荐 A**：已与 `uikit/plate/plate.go:936`（`shouldRenderCompactMobileCard`）及 `FS-2026-016` 移动端冻存盒 Sheet 一致，彻底根治误改实验数据的 P0 风险。 |
| **D-XC005-2** | **桌面端从内嵌科学块「边缘外侧空白」拖选 vs「内部交互控件」拖拽的分界** | **A（推荐）· 严格按 `PointerPress` 落点判定主权（Origin-Wins Lease）**：① 落点在块外正文或卡片空白留白区 → `OwnerOuterTextDrag`，结束前屏蔽一切块内 `OnPointerMove`/`OnHover`；② 落点在块内声明热区（孔板网格、裁膜滑杆、定量画布、流程图节点）→ `OwnerInnerGesture`，期间外层冻结选区更新与展开 YAML，即使拖出边界仍由该组件独占 `Move`/`Release`/`Cancel`。<br>**B · 按住 `Alt` 强制切为外层文本选区**（作为 A 的辅助捷径）。 | **推荐 A（可叠加 B 作为高手捷径）**：符合 Figma / Notion / CodeMirror 6 的零心智负担直觉。 |
| **D-XC005-3** | **桌面端内嵌画布滚轮缩放的修饰键策略** | **A（推荐）· 裸滚轮永远滚文档，`Ctrl/Cmd + 滚轮` 或点击「放大」进模态灯箱才缩放**：保证阅读长实验记录绝不被画布吞掉滚轮。<br>**B · 点击聚焦画布后裸滚轮直接缩放**。 | **推荐 A**：Google Maps Embed / Notion / Figma Embed 共识，零滚动陷阱。 |

---

## 1. 为什么必须独立拆出 `XC-2026-005`？

本机制横跨 **4 个产品域与 10+ 交互组件**：① 外层单缓冲 Markdown 编辑器（`FS-2026-005`、`live_markdown.go`）；② 空间网格与笔刷类（`plate`、`plate_designer`、`slide_rack`/`gel_lanes`/`wb_membrane_cut`/`cryo_box`）；③ 曲线/热图/定量画布与比例尺（`ratio_prep_block`、`plate_heatmap`、`image_compare`、`quantitative_canvas`）；④ 流程时间线与兄弟内嵌块（`thermocycler`/`workflow_dag`/`proportional_timeline`、GFM 表格、Mermaid）。收敛为唯一权威横切协议后，彻底消除各组件私写 `dragActive` 引发的粘滞、互抢、`Esc` 断链与滚页冲突。

---

## 2. 外环：手势主权仲裁与完整指针状态机（Origin-Wins Lease）

```mermaid
stateDiagram-v2
    [*] --> GestureIdle
    GestureIdle --> PendingInner : PointerPress 在块内热区（记录 startPt，暂不提交）
    GestureIdle --> PendingOuter : PointerPress 在块外正文/空白安全区（记录 startPt）

    PendingInner --> GestureIdle : PointerRelease（位移 < 3 DIP → 触发 Click / InlineExact）
    PendingInner --> GestureIdle : PointerCancel / WindowBlur / SecondaryButton
    PendingInner --> OwnerInnerGesture : PointerMove 位移 >= 3 DIP（interact.DefaultDragThresholdPx）

    PendingOuter --> GestureIdle : PointerRelease（位移 < 2 DIP → 光标落点 / 空白点击）
    PendingOuter --> GestureIdle : PointerCancel / WindowBlur
    PendingOuter --> OwnerOuterTextDrag : PointerMove 位移 > 2 DIP（置 dragFrozen=true + 整块遮罩）

    OwnerInnerGesture --> OwnerInnerGesture : 宿主根容器兜底转发 PointerMove（越界坐标钳制至热区边缘）
    OwnerInnerGesture --> GestureIdle : PointerRelease → 单次原子 OnCommit + Release 租约
    OwnerInnerGesture --> GestureIdle : Esc(TierTransientDrag) / PointerCancel / WindowBlur → 原子 OnCancel（0 写盘）+ Release 租约

    OwnerOuterTextDrag --> OwnerOuterTextDrag : 静音一切块内 OnHover/OnPointerMove
    OwnerOuterTextDrag --> GestureIdle : PointerRelease → 扩展选区至完整 [OpenStart, CloseRawEnd) + Release 租约
    OwnerOuterTextDrag --> GestureIdle : PointerCancel / WindowBlur / Esc → clearDragVisualFreeze() + Release 租约
```

### 六步闭环不变量
1. **入口互斥**：同一时刻单个 `asterdoc.View` 最多存在 **1 个活跃 `GestureLease`**；非 `GestureIdle` 时收到二次 `PointerPress`（如右键/中键）或 `WindowBlur` 立即执行 `Cancel` 安全收口。
2. **启动死区防呆**：连续拖拽统一遵守 `≥ 3.0 DIP` 启动阈值（复用 `interact.DefaultDragThresholdPx`，`AsterUI/geo/interact/engine.go:39`），低于阈值判定为单击（选单孔 / 切状态 / 行内精确输入）。
3. **过程 60fps 隔离**：`OwnerInnerGesture` 期间仅触发 `OnPreview`（驱动 `docengine.DragSession` 或局部 Signal），**零 YAML 序列化、零写盘、零 Undo 压栈、零 `SetBlocks` 重建**。已对齐模式见 `ratio_prep_block.go:848`（`ScrubTrack` 置于 `wave1Show(st.Rev)` 外）与 `wb_membrane_block.go:409`（以 `st.cutListRev` 为 Key 防拖拽期卸载）。
4. **终态原子收敛**：
   - 正常 `PointerRelease` → 仅发生真实位移时触发 **1 次 `OnCommit`** → 走 [`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md) 单次写盘与 **1 条 Undo**；
   - `Esc` / `PointerCancel` / `WindowBlur` → 触发 **`OnCancel`**，100% 恢复拖拽前数值/选区并释放租约（0 写盘）。
5. **越界释放兜底**：`OwnerInnerGesture` 激活期间，即使鼠标移出组件 `ui.Rect` 或移出 `editor.View`，宿主根容器通过 `lease.ForwardFn` 持续将 `PointerMove`（坐标钳制至热区边缘）与 `PointerRelease`/`PointerCancel` 路由给租约持有者，**物理杜绝拖出边界松手粘滞**。
6. **滚轮与修饰键隔离**：裸滚轮（`Mods == 0`）直通外层文档 `ScrollView`；仅 `Mods&(ui.Ctrl|ui.Cmd) != 0` 或放大模态消费缩放；`Shift` 在 `OwnerInnerGesture` 中传递为精调倍率（`interact.DefaultFineScale = 0.1`）或矩形增选，外层不得同时扩展文本选区。

---

## 3. 中环：权威 Go 接口契约（零循环依赖）

```go
// AsterLab/prototypes/mygo-run/internal/asterdoc/gesture_arbiter.go
package asterdoc

import "github.com/egoist/mygo/ui"

type GestureOwner uint8

const (
	GestureIdle GestureOwner = iota
	OwnerOuterTextDrag        // 外层单缓冲 Markdown 拖选（FS-2026-005 §3.2）
	OwnerInnerGesture         // 内嵌科学块独占手势（网格笔刷/滑杆/画布/表格）
)

type InnerGestureKind uint8

const (
	InnerGestureMarquee   InnerGestureKind = iota // 孔板/冻存盒/热图矩形框选
	InnerGestureGradient                          // 孔板梯度箭头（MatrixBrush）
	InnerGestureAxisScrub                         // WB 裁膜线 / Ratio 余量 / PCR 退火（AxisHandle/ScrubTrack）
	InnerGestureCanvas                            // 定量画布标尺/ROI / 显微图平移缩放
	InnerGestureTableCell                         // GFM 表格多格选区
)

// GestureLease 是内嵌组件或外层编辑器向宿主申请的唯一指针主权租约。
type GestureLease struct {
	Owner     GestureOwner
	BlockID   string
	Kind      InnerGestureKind
	CancelFn  func()                // Esc(TierTransientDrag) / PointerCancel / WindowBlur 强制回调
	ForwardFn func(ui.PointerEvent) // 越界时宿主根容器兜底转发 Move/Release/Cancel
}

// GestureArbiter 接口供 AsterUI/geo/interact 桥接层与内嵌组件统一依赖（零循环引用）。
type GestureArbiter interface {
	ActiveOwner() GestureOwner
	ActiveBlockID() string
	TryAcquireOuter(cancel func()) bool
	TryAcquireInner(blockID string, kind InnerGestureKind, cancel func(), forward func(ui.PointerEvent)) bool
	ForwardPointer(ev ui.PointerEvent) bool // 越界兜底路由；返回 true 表示已被租约消费
	Release(blockID string)
	CancelActive() bool // 接入 XC-2026-010 TierTransientDrag
	IsMutedForInner() bool
}

type BlockGestureArbiter struct {
	active *GestureLease
	sig    *ui.Signal[GestureOwner]
}
```

### 宿主与组件接线红线
1. **外层 `live_markdown.go`**：`InputPointerDown`（`:4435`）检查 `arbiter.ActiveOwner() == OwnerInnerGesture` 时立即返回 `true` 消费且不启动外层文本选区；启动拖选时调 `arbiter.TryAcquireOuter(clearDragVisualFreeze)`；`InputPointerUp`（`:4365`）/ `PointerCancel` / `WindowBlur` 调 `arbiter.Release("")`。
2. **`AsterUI/geo/interact.SessionController`（`engine.go:551-715`）**：`BeginDrag(id, startVal, onCancel)` 桥接 `TryAcquireInner`；`EndDrag(id, committed, stillHovered)` 桥接 `Release(id)`；`CancelFn` 绑定 `sc.CancelActive()` 并向 `XC-2026-010` 注册 `TierTransientDrag`。
3. **孔板组件收敛**：`uikit/plate/plate.go:1524-1602` 与 `vizui/plate_designer.go:629-685` 统一升级为面板级单一 `OnPointer` 坐标映射 + 申请 `InnerGestureMarquee` + 显式处理 `ui.PointerCancel`（彻底消除跨孔转发失焦与越界粘滞）。

---

### 3.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

- **适用性声明**：**不适用**物理量纲计算与统计拟合（本协议为内嵌科学块指针手势与外层文本拖选的仲裁层）。
- **科学安全护栏**：① 保护 `SCI-003.1` 孔板排布与 `SCI-004.1` 定量曲线在滚动/拖选期间不被误改（`Origin-Wins Lease` + 越界释放安全）；② 跨卡片拖选时冻结视觉切换（零 60Hz 闪烁），避免误触发块内编辑或拖拽篡改实测值。

---

## 4. 全组件手势仲裁覆盖清扫表

| 组件 / 块类型 | 所属 RFC / 源码 | 内部手势类型 | 拖拽预览与防卸载 Key | 取消回滚（`Esc`） | 滚轮行为 | 移动端（`402px`）策略 |
|---|---|---|---|---|---|---|
| `plate` (96/384/24/6 孔板) | `FS-2026-005F` · `uikit/plate/plate.go:1524` | `Marquee` + `Gradient` | `docengine.DragSession` / 面板级单 `OnPointer` | 恢复 `baseSelected` | 裸滚轮滚文档；放大态 `Ctrl+滚轮` | 紧凑卡展全屏 Sheet（`Tap/RowCol/Brush`） |
| `plate_designer` | `FS-2026-005F` · `vizui/plate_designer.go:629` | `Marquee` | 面板级坐标映射 + 补 `PointerCancel` | 恢复拖拽前选区 | 裸滚轮滚文档 | 紧凑卡展全屏 Sheet |
| `wb_membrane_cut` | `FS-2026-005B` · `vizui/wb_membrane_block.go:409` | `AxisScrub` | `AxisHandle` 按 `st.cutListRev` 保活 | 恢复起始 `CutKDa` | 裸滚轮滚文档 | 底部 `Vernier` 游标轨（`48dp`） |
| `ratio_prep` / `seeding` / `serial_dilution` / `group_mastermix` | `FS-2026-005A` · `vizui/ratio_prep_block.go:848` | `AxisScrub` | `ScrubTrack` 置于 `wave1Show(st.Rev)` 外 | 恢复原余量% | 裸滚轮滚文档 | 紧凑输入 + 底部游标轨 |
| `slide_rack` / `gel_lanes` / `cryo_box` | `FS-2026-005B` | `Marquee` | 本地选区 Signal | 恢复原选区 | 裸滚轮滚文档 | 点击单槽检查器 / 全屏 Sheet |
| `plate_heatmap` | `FS-2026-005D` | `Marquee` | 本地选区 | 恢复原选区 | 裸滚轮滚文档 | 紧凑预览 + 全屏 Sheet |
| `image_compare` | `FS-2026-005D` | `Canvas` | 变换矩阵 Signal | 重置视口 / 取消 ROI | 裸滚轮滚文档；灯箱/修饰键缩放 | 点击进全屏灯箱（`FE-2026-013`） |
| `quantitative_canvas` | `FS-2026-005D` | `Canvas` | 临时矢量预览 | 丢弃未闭合线段 | 裸滚轮滚文档；`Ctrl+滚轮` 缩放 | 点击进全屏测量 Sheet |
| `thermocycler` / `proportional_timeline` | `FS-2026-005E` · `timeline_solver.go:877, 1073` | `AxisScrub` | `AxisHandle` `OnPreview` | 恢复原温度/时长 | 裸滚轮滚文档 | 紧凑输入 + 底部游标轨 |
| GFM 表格 / Mermaid | `002` / `003` · `mermaidview/widget.go:474` | `TableCell` / 灯箱 | `DragSelSig` 遮罩 | 取消选区 / 关灯箱 | 裸滚轮滚文档 | 表格 `ScrollX` / 图块点开灯箱 |

---

## 5. 六轴组合交叉矩阵（本 XC-RFC 必签表）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 插入/创建路径 × 热区光标** | 通过 `/`、底部 `+`、Agent 写入插入新孔板/裁膜块后，默认不自动进入 `OwnerInnerGesture` 或展开源码 | `TestXC005_InsertBlockLeavesGestureIdle` |
| **× 块外跨块拖拽（1→2→3）× 高度差** | 从块下正文拖选经 96 孔板/WB 裁膜轨至块上正文：全程 `OwnerOuterTextDrag`、`dragFrozen=true`、静音一切块内 `OnHover`，0 高度震荡、0 数值误改 | `TestGestureArbiter_OuterDragAcrossPlateZeroMutation` |
| **× 内嵌块拖拽 × 外层重绘/回写** | `OwnerInnerGesture` 60fps 预览期间 0 次 `emitModuleEdit`、0 次 `SetBlocks`，`ScrubTrack`/`AxisHandle` 绝不卸载断链 | `TestXC005_InnerDragZeroRebuildAndSingleCommit` |
| **× 容器嵌套与文件边界** | 置于 `<step>` 首/尾行、BOF、EOF/`BottomPadding` 处的孔板或定量画布越界拖至窗口外松手，仍由 `ForwardFn` 收口并释放租约 | `TestGestureArbiter_PlateDragOutOfBoundsRelease` |
| **× `Esc` / `PointerCancel` / Undo 联动** | 拖拽中途触发 `KeyEscape`（经 `XC-2026-010` `TierTransientDrag`）或 `PointerCancel`/`WindowBlur`，100% 原子回滚且 `OnChange` 调用次数 == `0` | `TestGestureArbiter_EscCancelsInnerDrag` |
| **× 滚轮与移动端 `402×874` 极端宽度** | 悬停孔板/画布发送裸滚轮时外层文档 `ScrollY` 正常滚动且缩放比保持 `1.0`；移动端内嵌卡单指滑屏 100% 滚文档零误画 | `TestGestureArbiter_BareWheelScrollsDocument` |

---

## 6. 内环验收门禁与 PDCA 进化台账

- [x] **L1（Wave 0 核心已通过）**：`AsterCore/vizui/gesture_arbiter_test.go` 5 项 + `TestPlateDesigner_OutOfBoundsAndPointerCancelDragCleanup` 在 `go test -race` 全绿；*M2 待补其余跨组件（`wb_membrane`/`image_compare`/`quant_canvas`）接线与 `TestXC005_*` 全链路回归*。
- [ ] **L2**：待 L2 实机像素审验（桌面 `1440×900` 与移动端 `402×874` 实机验证 1→2→3 跨块拖选、孔板框选拖出边界松手、`Esc` 撤回）。

| 日期 / 版本 | 发现来源 | 根因 | 受益兄弟模块 | 新增回归用例 / 门禁 |
|---|---|---|---|---|
| 2026-12-29 / 架构深审 | 孔板拖出界粘滞、外层拖选穿透块内悬停、移动端单指冲突、`Esc` 无法取消拖拽、裸滚轮吞滚动 | `plate_designer.go:629` 无 `PointerCancel`/越界捕获；`inline_blocks.go:636` 未联动 `live_markdown.go:4298` | `plate` / `plate_designer` / `wb_membrane` / `ratio_prep` / `quant_canvas` / `table` | `TestGestureArbiter_*` |
| 2026-12-30 / `697063d` | 补全 `ratio_prep_block.go:848` 与 `wb_membrane_block.go:409` 防卸载真实现状、绑定 `interact.SessionController`（`engine.go:551-715`）精确签名，补齐六轴矩阵与 PDCA 表 | 统一跨 4 仓手势租约与 `XC-2026-010` `TierTransientDrag` 接线契约 | `AsterUI/geo/interact` + `AsterCore/vizui` + `AsterLab/internal/asterdoc` | `TestXC005_InsertBlockLeavesGestureIdle`、`TestXC005_InnerDragZeroRebuildAndSingleCommit` |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 0 落地**：新增 `AsterCore/vizui/gesture_arbiter.go`（Origin-Wins 租约、3 DIP 死区、越界转发、重入安全取消、滚轮修饰键隔离）并接入 `plate_designer.go` `PointerCancel` 清理；其余科学组件移动端 Sheet 收口留 M2 | — | `vizui/plate_designer.go`（待 M2 扩至全科学组件） | `TestGestureArbiter_OriginWinsLease`、`TestGestureArbiter_Deadzone3DIP`、`TestGestureArbiter_OutOfBoundsMoveAndRelease`、`TestGestureArbiter_CancelAllReentrancySafe`、`TestGestureArbiter_WheelModifierIsolation`、`TestPlateDesigner_OutOfBoundsAndPointerCancelDragCleanup` |
