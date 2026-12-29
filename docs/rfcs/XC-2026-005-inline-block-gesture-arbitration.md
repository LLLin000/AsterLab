# [XC-2026-005] 内嵌科学块内部指针手势 vs 外层单缓冲编辑器文本拖选与滚动仲裁协议

- **状态**：`Audited · Needs User Decisions`（横切交叉机制独立拆分 RFC，待用户拍板 §0.5 决策项后进入实施）
- **模板类型**：横切交叉架构协议（`XC-RFC` · 跨 ≥2 域共享控制权仲裁，遵循 `WORKFLOW_AND_RELEASE.md` §1.5 交叉拆分规则）
- **归属模块**：
  - 外层单缓冲编辑器宿主：`AsterLab/prototypes/mygo-run/internal/asterdoc/{live_markdown.go, inline_blocks.go}`
  - 几何交互原语内核：`AsterUI/geo/interact/{engine.go, axis_handle.go, matrix_brush.go, scrub_track.go, curve_node.go, arc_connect.go}`
  - 科学组件消费方：`AsterLab/prototypes/mygo-run/internal/uikit/plate/plate.go`、`AsterLab/prototypes/mygo-run/internal/asterdoc/docengine_bridge.go`、`AsterCore/vizui/{plate_designer.go, wb_membrane_block.go, plate_heatmap.go, image_compare_block.go, wave6_blocks.go, workflow_dag_block.go, projection_timeline.go}`
- **双向互链关联 RFC**（禁止在下列子 RFC 中重复定义手势仲裁状态机）：
  - 容器底座：[`FS-2026-005`](FS-2026-005-scientific-blocks-lifecycle.md)（单缓冲内嵌科学组件生命周期与 `1→2→3` 拖拽防震荡）
  - 独立单组件：[`FS-2026-005F`](FS-2026-005F-plate-designer-96well.md)（`plate` 96/384/24/6 孔板框选/梯度笔刷/触控缩放）
  - 科学组件族：[`FS-2026-005B`](FS-2026-005B-sciblocks-spatial-grid.md)（`slide_rack`/`gel_lanes`/`wb_membrane_cut`/`cryo_box`/`culture_dish`/`animal_cage`）、[`FS-2026-005D`](FS-2026-005D-sciblocks-curves-data.md)（`plate_heatmap`/`image_compare`/`quantitative_canvas`）、[`FS-2026-005E`](FS-2026-005E-sciblocks-workflow-instruments.md)（`thermocycler`/`workflow_dag`/`proportional_timeline`）
  - 兄弟内嵌块：[`FS-2026-002`](FS-2026-002-gfm-table-editor.md)（GFM 表格选区/列宽拖拽）、[`FS-2026-003`](FS-2026-003-mermaid-native-engine.md)（Mermaid 节点悬停/缩放灯箱）、[`XC-2026-001`](XC-2026-001-surgical-md-patch-and-undo.md)（外部写回焦点保护）、[`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)（全局 `LayerStack` `Esc` 退栈第 0 层接入）
- **对标标杆**：Figma Canvas Pointer Capture（严格单主权拖拽租约 + `Esc`/`PointerCancel` 原子回滚）+ Notion / CodeMirror 6（块外起拖整块覆盖不误触块内、块内起拖锁死外层选区）+ Apple iOS UIGestureRecognizer（`Pan` vs `Brush` vs `Pinch` 明确状态竞争）

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 跨表面手势主权闭环** | `[~]` 已深审待拍板 | 统一「起拖来源定主权」铁律、4 类指针租约类型、滚轮缩放与页面滚动防劫持契约（待拍板 D-XC005-1..3） | 2026-12-29 |
| **中环 · 内核仲裁器与六轴矩阵** | `8/8` 已深审 | 定位 5 项真代码手势撕裂/粘滞缺陷，设计 `BlockGestureArbiter`（零分配、兼容 MyGo `OnPointer` 与 `interact.SessionController`） | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 块内拖出边界释放、块外 1→2→3 扫过孔板/裁膜轨零误改、`Esc` 瞬时撤回、滚轮不误缩放自动化回归 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 桌面 1440 / 移动端 402 下孔板框选、裁膜线微调、画布标尺与跨块文本拖选 `@2x` 实机核验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### A. 现有代码实查缺口清单（全部定位至精确源码）

| 编号 | 严重度 | 现状与实查代码根因 | 影响范围 |
|---|---|---|---|
| **G-XC005-1** | `P0 · 块内拖出边界粘滞` | **指针拖出画布后 `PointerRelease` 丢失导致拖拽态永久卡死**：`AsterCore/vizui/plate_designer.go:629-685`（`canvas.OnPointer`）未注册窗口级捕获或 `PointerCancel` 兜底——用户在 96 孔板内按住左键拉框选区，一旦鼠标移出 `gridRect` 边界松手，`st.dragActive` 保持 `true` 不复原，鼠标再次滑过孔板时持续篡改选区；同类问题见 `AsterLab/prototypes/mygo-run/internal/uikit/plate/plate.go:1547-1600`（`btn.OnPointer` 挂在单个孔位按钮上，跨孔拖拽依赖每个兄弟 `btn.OnPointerMove` 转发，移出孔板外框松手后 `st.pointerDown` 无法收到 `PointerRelease`）。 | `plate` / `plate_designer` / `MatrixBrush` |
| **G-XC005-2** | `P0 · 内外双层手势互抢` | **外层 `editor.View` 拖选与块内笔刷/滑杆缺乏互斥租约**：`inline_blocks.go:630-639` 仅在 `PointerPress` 时设置 `LocalEditGuard = true`，**并未通知外层 `live_markdown.go:240` 的 `pointerDragging` 状态机，也未阻止块外起拖时的内部 `OnPointerMove`/`OnHover` 响应**。当用户从块下方（位置 1）向上拖选文本经过孔板或 WB 裁膜轨（位置 2→3）时，虽然 `FS-2026-005` 的 `dragFrozen` 阻止了高度塌缩，但内嵌块内的 `OnHover` 与按钮高亮仍会闪烁响应，且在部分组合路径下可能误触发 `OnPointer` 内部交互。 | 全系列可拖拽内嵌科学块 |
| **G-XC005-3** | `P1 · 移动端单指滚页 vs 笔刷冲突` | **窄屏 `402×874` 触控交互模式分散且不一致**：`uikit/plate/plate.go:1536-1542` 在移动端实现了 `TouchMode`（`Tap` / `RowCol` / `Brush`）与双指 `mobile.Zoom` 协同，但 `vizui/plate_designer.go`、`wb_membrane_block.go`（`AxisHandle`）、`wave6_blocks.go`（`QuantCanvas`）与 `image_compare_block.go` 均未接入统一移动端触控模式切换或防误滑阈值，导致手指试图垂直滚动文档时误拖 WB 裁膜线或误画孔板选区。 | 移动端全科学组件 |
| **G-XC005-4** | `P1 · Esc 取消手势断链` | **多套手势控制器未统一接入全局 `Esc` 退栈**：`AsterUI/geo/interact/engine.go` 的 `SessionController` 支持 `OnCancel`，但 `plate_designer.go:629` 与 `uikit/plate/plate.go:1524` 各自维护私有的 `dragActive` / `st.dragging` 布尔位，未挂入文档级或 Shell 级 `Esc` 取消钩子；拖拽孔板框选或梯度稀释中途按 `Esc` 无法原子回滚选区与预览态。 | `plate` / `wb_membrane_cut` / `thermocycler` / `quantitative_canvas` |
| **G-XC005-5** | `P1 · 滚轮劫持风险` | **嵌入可缩放组件（`plate` / `image_compare` / `quantitative_canvas`）缺乏「非修饰键放行页面滚动」红线**：桌面用户滚动长实验笔记经过孔板/显微图/定量画布时，若组件直接拦截裸滚轮做缩放，会导致页面滚到一半卡死在画布里。必须全仓统一为：裸滚轮归外层文档 `ScrollView`，`Ctrl/Cmd + 滚轮`（或显式进入灯箱/放大模态）才归画布缩放。 | `plate` / `image_compare` / `quantitative_canvas` / `Mermaid` |

### B. 待拍板设计决策（需用户确认）

| 决策编号 | 决策问题 | 候选方案 | 推荐与影响 |
|---|---|---|---|
| **D-XC005-1** | **移动端（`402×874`）内嵌画布/网格的默认单指手势主权** | **A（推荐）· 内嵌卡片默认只读预览/点击展开全屏 Sheet（单指恒归文档滚屏），全屏 Sheet 内启用 `移动 \| 笔刷 \| 行列` 触控模式**：文档流中单指垂直滑动 100% 顺滑滚页，零误改孔板或误拖裁膜线；点击孔板/标尺画布右上角展开（或双指捏合触发）进入全屏 Sheet 后放开笔刷/平移/缩放。<br>**B · 内嵌卡片内直接允许单指笔刷，依赖 15° 角度阈值区分上下滚页 vs 左右笔刷**。 | **推荐 A**：已与 `uikit/plate/plate.go:936`（`shouldRenderCompactMobileCard`）及 `FS-2026-016` 移动端冻存盒 Sheet 一致，彻底根治手指滑文档误改实验数据的 P0 风险。 |
| **D-XC005-2** | **桌面端从内嵌科学块「边缘外侧空白」拖选 vs「内部交互控件」拖拽的分界** | **A（推荐）· 严格按 `PointerPress` 落点判定主权（Origin-Wins Lease）**：① 落点在块外正文或块卡片标题空白留白区 → 主权归**外层编辑器**（`OwnerOuterTextDrag`），本次拖拽结束前屏蔽一切块内 `OnPointerMove`/`OnHover`；② 落点在块内已声明交互热区（孔板网格、裁膜滑杆、定量画布、流程图节点）→ 主权归**该块内手势控制器**（`OwnerInnerGesture`），期间外层编辑器冻结文本选区更新与自动展开 YAML，即使鼠标拖出块外边界仍由该组件独占 `PointerMove`/`PointerRelease`。<br>**B · 按住 `Alt` 强制切为外层文本选区**（作为 A 的辅助捷径）。 | **推荐 A（可叠加 B 作为高手捷径）**：符合 Figma / Notion / CodeMirror 6 的零心智负担直觉。 |
| **D-XC005-3** | **桌面端内嵌画布滚轮缩放的修饰键策略** | **A（推荐）· 裸滚轮永远滚文档，`Ctrl/Cmd + 滚轮` 或点击「放大」进模态灯箱才缩放**：保证阅读长实验记录绝不被画布吞掉滚轮。<br>**B · 点击聚焦画布后裸滚轮直接缩放**。 | **推荐 A**：Google Maps Embed / Notion / Figma Embed 的行业共识，零滚动陷阱。 |

---

## 1. 为什么必须独立拆出 `XC-2026-005`？

本机制同时跨越 **4 个产品域与 10+ 交互组件**：
1. **外层单缓冲 Markdown 编辑器**（`FS-2026-005`、`live_markdown.go`）：需要支持从文档任意位置（1→2→3）顺滑跨块拖选整块 YAML 而不闪烁、不错位；
2. **空间网格与笔刷类组件**（`FS-2026-005F` `plate`、`FS-2026-005B` `slide_rack`/`gel_lanes`/`wb_membrane_cut`/`cryo_box`）：需要按住拖拽框选孔位、拉浓度梯度箭头、拖动 kDa 裁膜滑杆；
3. **曲线、热图与定量画布组件**（`FS-2026-005D` `plate_heatmap`/`image_compare`/`quantitative_canvas`）：需要在图像上拖拽校准标尺线段、绘制 ROI、双指或按键缩放平移；
4. **流程与时间线组件 + 兄弟内嵌块**（`FS-2026-005E` `thermocycler`/`workflow_dag`/`proportional_timeline` + `FS-2026-002` GFM 表格 + `FS-2026-003` Mermaid）：拖拽温度退火滑杆、拖拽时间段长度、表格多格框选。

若各组件各自在 `OnPointer` 里写一套 ad-hoc 的 `dragActive` 标志位，必然出现：① 块内拖出界粘滞卡死；② 外层拖选穿透误改孔板；③ `Esc` 取消不一致；④ 移动端滚页与笔刷互杀。因此收敛为唯一权威横切协议 `XC-2026-005`。

---

## 2. 外环：手势主权仲裁状态机（Origin-Wins Lease）

```
                   ┌──────────────────────────────┐
                   │        GestureIdle           │
                   │  (外层与所有内嵌块均自由悬停)  │
                   └──────┬────────────────┬──────┘
                          │                │
    PointerPress 在块外    │                │  PointerPress 在块内交互热区
    或卡片空白安全区       │                │  (网格 / 滑杆 / 画布 / 节点)
                          ▼                ▼
         ┌────────────────────────┐  ┌─────────────────────────────┐
         │   OwnerOuterTextDrag   │  │      OwnerInnerGesture      │
         │ - 触发 FS-005 dragFrozen│  │ - 锁定 BlockID + SessionID  │
         │ - 整块半透明选区遮罩    │  │ - 外层 editor 禁选区/禁展开  │
         │ - 静音一切块内悬停/输入 │  │ - 窗口级保底接收 Move/Up    │
         └────────────┬───────────┘  └──────────────┬──────────────┘
                      │                             │
      PointerUp /     │                             │  PointerUp → 单次原子 Commit
      PointerCancel / │                             │  Esc / PointerCancel → 原子 Cancel
      WindowBlur      ▼                             ▼
                   ┌──────────────────────────────┐
                   │   GestureIdle (100% 清理)     │
                   └──────────────────────────────┘
```

### 六步闭环不变量
1. **入口互斥**：同一时刻整个 `asterdoc.View` 最多存在 **1 个活跃指针租约**（`GestureLease`）；`GestureIdle` 以外的任何二次 `PointerPress`（如右键/中键干扰）或窗口失焦（`WindowBlur`）立即按 `Cancel` 安全收口。
2. **启动死区防呆**：连续拖拽（笔刷框选、梯度拖线、裁膜滑杆、标尺拉线）统一遵守 `≥ 3.0 DIP` 启动阈值（复用 `interact.DefaultDragThresholdPx`），小于阈值视为单击（选单孔 / 切换状态 / 打开行内精确输入），杜绝轻微手抖误画。
3. **过程 60fps 隔离**：`OwnerInnerGesture` 期间仅发射 `OnPreview`（配合 `docengine.DragSession` 或局部 Signal），**零 YAML 序列化、零磁盘写盘、零 Undo 压栈、零 `SetBlocks` 重建**。
4. **终态原子收敛**：
   - `PointerRelease` → 仅当发生真实位移时触发 **1 次 `OnCommit`** → 通过 `emitModuleSelfEdit` / `ApplySemanticTx` 写入纯 `.md` 并产生 **1 条 Undo 记录**；
   - `Esc` / `PointerCancel` / `WindowBlur` → 触发 **`OnCancel`**，100% 恢复拖拽前选区/数值并释放租约，0 字节写盘。
5. **跨边界兜底**：当 `OwnerInnerGesture` 处于激活态，即便鼠标指针移出内嵌块 `ui.Rect` 或移出 `editor.View`，外层宿主视图根容器负责将 `PointerMove`（坐标钳制至热区边缘）与 `PointerRelease`/`PointerCancel` 路由回当前租约持有者，**物理杜绝松手丢事件导致的粘滞拖拽**。
6. **滚轮与快捷键隔离**：
   - 裸鼠标滚轮（`Mods == 0`）永远不消费，直通外层文档 `ScrollView`；
   - 仅当 `Mods & (ui.Ctrl|ui.Cmd) != 0` 且光标位于可缩放画布热区（`plate` 放大态 / `image_compare` / `quantitative_canvas` / `Mermaid` 灯箱）时消费滚轮做缩放；
   - `Shift` 在 `OwnerInnerGesture` 期间传递给内部引擎作为精调倍率（`interact.DefaultFineScale = 0.1×`）或矩形增选修饰键，外层编辑器不得在 `OwnerInnerGesture` 期间响应 `Shift` 扩展文本选区。

---

## 3. 中环：权威 Go 接口契约（零循环依赖）

```go
// AsterLab/prototypes/mygo-run/internal/asterdoc/gesture_arbiter.go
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
	InnerGestureAxisScrub                         // WB 裁膜线 / PCR 退火 / 余量滑杆（interact.AxisHandle）
	InnerGestureCanvas                            // 定量画布标尺/ROI / 显微图平移缩放
	InnerGestureTableCell                         // GFM 表格多格选区
)

// GestureLease 是内嵌组件向宿主视图申请的唯一指针主权租约。
type GestureLease struct {
	Owner      GestureOwner
	BlockID    string
	Kind       InnerGestureKind
	CancelFn   func()                // Esc / PointerCancel / WindowBlur 强制回调
	ForwardFn  func(ui.PointerEvent) // 指针越界时宿主根容器兜底转发 Move/Release/Cancel
}

type BlockGestureArbiter struct {
	active *GestureLease
	sig    *ui.Signal[GestureOwner] // 供内嵌块低成本判断是否被外层拖选静音
}

func (a *BlockGestureArbiter) TryAcquireOuter() bool
func (a *BlockGestureArbiter) TryAcquireInner(blockID string, kind InnerGestureKind, cancel func(), forward func(ui.PointerEvent)) bool
func (a *BlockGestureArbiter) Release(blockID string)
func (a *BlockGestureArbiter) CancelActive() bool // 接入 Shell/View 全局 Esc 退栈第 0 层
func (a *BlockGestureArbiter) IsMutedForInner() bool { return a != nil && a.active != nil && a.active.Owner == OwnerOuterTextDrag }
```

### 宿主与组件接线红线
1. **外层 `live_markdown.go`**：
   - `InputPointerDown` 时若 `arbiter.ActiveOwner() == OwnerInnerGesture`，**立即返回 `true` 消费并不启动外层文本选区**；
   - 外层启动文本拖拽时调 `arbiter.TryAcquireOuter()`，并置 `dragFrozen = true`（驱动 `FS-2026-005` 整块遮罩）；`InputPointerUp` / `Cancel` 调 `arbiter.Release("")`。
2. **`AsterUI/geo/interact.SessionController` 对接**：
   - `DragHooks.OnBegin` 自动向宿主申请 `OwnerInnerGesture`；`OnCommit`/`OnCancel` 自动释放租约；`CancelFn` 绑定 `SessionController.CancelActive()`。
3. **孔板与画布组件对接**：
   - `uikit/plate/plate.go`（`handleBrushPointer`）与 `vizui/plate_designer.go`（`canvas.OnPointer`）统一改为面板级单一 `OnPointer` 坐标映射（替代 96 个子按钮各自转发）+ 向 `BlockGestureArbiter` 申请 `InnerGestureMarquee`，彻底消除跨孔失焦与拖出边界卡死。

---

## 4. 全组件手势仲裁覆盖清扫表

| 组件 / 块类型 | 所属 RFC | 内部手势类型 | 拖拽预览机制 | 取消回滚（`Esc`） | 滚轮行为 | 移动端（`402px`）策略 |
|---|---|---|---|---|---|---|
| `plate` (96/384/24/6 孔板) | `FS-2026-005F` | `Marquee` + `Gradient` | `docengine.DragSession` / 本地选区 | 恢复 `baseSelected` / 取消 `DragSession` | 裸滚轮滚文档；放大模态 `Ctrl+滚轮` 缩放 | 文档流紧凑卡点击展全屏 Sheet（`Tap/RowCol/Brush`） |
| `wb_membrane_cut` | `FS-2026-005B` | `AxisScrub`（裁膜 kDa 线） | `interact.AxisHandle` `OnPreview` | 恢复起始 `CutKDa` | 裸滚轮滚文档 | 底部 `Vernier` 游标微调轨（`48dp`） |
| `slide_rack` / `gel_lanes` / `cryo_box` | `FS-2026-005B` | `Marquee`（槽位/泳道点选与框选） | 本地选区 Signal | 恢复原选区 | 裸滚轮滚文档 | 点击单槽检查器 / 全屏 Sheet |
| `plate_heatmap` | `FS-2026-005D` | `Marquee`（热图孔位选择/排除） | 本地选区 | 恢复原选区 | 裸滚轮滚文档 | 紧凑预览 + 全屏 Sheet |
| `image_compare` | `FS-2026-005D` | `Canvas`（平移/同步缩放/ROI） | 变换矩阵 Signal | 重置视口或取消 ROI | 裸滚轮滚文档；灯箱/修饰键缩放 | 点击进全屏灯箱（`FE-2026-013`） |
| `quantitative_canvas` | `FS-2026-005D` | `Canvas`（标尺两点校定 + 测距线） | 临时矢量预览 | 丢弃未闭合线段 | 裸滚轮滚文档；`Ctrl+滚轮` 缩放 | 点击进全屏测量 Sheet |
| `seeding` / `ratio_dilution` / `serial_dilution` / `group_mastermix` | `FS-2026-005A` | `AxisScrub`（余量% 滑杆） | `interact.ScrubTrack` `OnPreview` | 恢复原百分比 | 裸滚轮滚文档 | 紧凑输入 + 底部游标轨 |
| `thermocycler` / `proportional_timeline` | `FS-2026-005E` | `AxisScrub`（退火 `Tm` / 时长） | `interact.AxisHandle` `OnPreview` | 恢复原温度/时长 | 裸滚轮滚文档 | 紧凑输入 + 底部游标轨 |
| GFM 表格 / Mermaid | `002` / `003` | `TableCell` / 灯箱缩放 | `DragSelSig` 遮罩 | 取消选区 / 关灯箱 | 裸滚轮滚文档 | 表格 `ScrollX` / 图块点开灯箱 |

---

## 5. 内环验收门禁（L1 + L2）

- [ ] **L1 边界粘滞回归（`TestGestureArbiter_PlateDragOutOfBoundsRelease`）**：在 `plate` 内 `B2` 按下左键拖至块外下方 `+80px` 处松手，断言选区收敛至最右下角合法孔、`dragActive == false`、后续鼠标滑过不再改选区、外层编辑器未产生文本选区。
- [ ] **L1 外层拖选静音回归（`TestGestureArbiter_OuterDragAcrossPlateZeroMutation`）**：从块下正文（位置 1）拖选经 96 孔板与 WB 裁膜线到块上正文（位置 3），断言孔板选区与 WB `CutKDa` 变化数为 `0`、0 次高度震荡、整块 YAML 完整进入文本选区。
- [ ] **L1 Esc 中断回归（`TestGestureArbiter_EscCancelsInnerDrag`）**：孔板框选 / WB 裁膜线拖拽中途触发 `KeyEscape`，断言 100% 恢复原值且 `OnChange` 调用次数为 `0`。
- [ ] **L1 滚轮不劫持回归（`TestGestureArbiter_BareWheelScrollsDocument`）**：鼠标悬停孔板与定量画布上发送裸滚轮事件，断言外层文档 `ScrollY` 正常滚动且画布缩放比保持 `1.0`。
- [ ] **L2 实机体验验收**：桌面 `1440×900` 与移动端 `402×874` 实机验证 1→2→3 跨块拖选、孔板框选拖出边界松手、WB 裁膜拖到 5 kDa 硬墙回弹与 `Esc` 撤回。
