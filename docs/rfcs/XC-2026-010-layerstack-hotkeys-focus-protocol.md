# [XC-2026-010] 全局 `LayerStack` `Esc` 退栈仲裁、跨端快捷键路由与焦点归位协议

- **状态**：`Implemented · L1 Verified (Pending L2)`（Wave 0 已落地 `internal/shell/layer_stack_arbiter.go` 10 级退栈与焦点归位栈，同步弹窗已接入 `LayerStack`；待 L2 实机像素审验）
- **模板类型**：横切交叉架构协议（`XC-RFC` · Cross-Cutting）
- **审计基线**：`AsterLab@697063d` · `AsterUI@a0c7371`
- **为何独立拆分（触发全部 3 条拆分条件）**：
  1. **跨 ≥ 10 份 RFC 共享机制**：覆盖右键菜单（`FE-2026-001`）、双链悬浮卡（`FE-2026-004`）、内嵌块手势取消（`XC-2026-005`）、实时日程拖拽（`FS-2026-008`）、悬浮备料速记本（`FE-2026-010`）、图库灯箱（`FE-2026-013`）、快速切换与命令面板（`FS-2026-018`）、插件详情页（`FS-2026-020`）、设置与快捷键中心（`FE-2026-021`）、全端壳层与同步弹窗（`FS-2026-022` / `XC-2026-011`）及 AsterNous 浮层（`FS-2026-023`）。
  2. **多表面控制权冲突**：目前全仓存在多套割裂的 `Esc` 监听器与 3 套不一致的弹窗活跃态判定（`s.Layers`、`AnyModalOpen()`、`hasTooltipBlockingOverlay()`），导致一次 `Esc` 误穿透多层或底层 Tooltip 穿帮。
  3. **独立完整状态机**：拥有严格的层叠优先级拓扑、IME 组合态预拦截协议、快捷键单真源表与关闭后焦点归位栈。
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/uikit/kit/{layer_stack.go, commands.go}`
  - `AsterLab/prototypes/mygo-run/internal/shell/{commands_registry.go, hotkeys.go, shell.go, command_palette.go, settings.go, search_modal.go, sync_modals.go, asternous.go, tour.go, calendar.go, calendar_day_view.go}`
  - `AsterNous/ui/composer.go`
  - `AsterUI/components/overlays.go`（`SyncTooltipSuppression`）
- **对标标杆**：Ariakit / React-Aria `DismissableLayer` 栈 × VS Code `KeybindingService` (`when` Context Keys) × Obsidian 零鼠标全键盘退栈流

```yaml rfc-status
module: "跨模块基础协议"
ceo_summary: "10 级 LayerStack Esc 退栈仲裁与焦点归位栈已在 Wave 0 落地并通过 L1，待真机签收。"
rings:
  outer: done
  middle: done
  l1: done
  l2: pending
rigor:
  six_dim: done
  domain: na
open_gaps: 0
ceo_decisions: []
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 统一退栈与快捷键契约** | `[x]` Wave 0 已落地 | 10 级权威 `Esc` 退栈、`OpenSeq` 单帧单消锁、同步模态框阻塞注册与 `FocusAnchor` 焦点归位栈已实现（D-XC10-1/2 已按推荐落地） | 2026-12-30 |
| **中环 · 八维契约与六轴矩阵** | `8/8` 已就绪 | 全量核验 HEAD 行号、锁定升级版 `kit.LayerStack` Go 接口、焦点归位契约与六轴防冲突矩阵 | 2026-12-30 |
| **内环 · L1 机器下限** | `[x]` Wave 0 已通过 | `internal/shell/layer_stack_arbiter_test.go`（`TestXC010_10TierEscapeUnwindOrderAndSingleConsume` / `TestXC010_SameTierOpenSeqAndFocusRestoration` / `TestXC010_SyncModalsLayerStackRegistrationAndBlocking`）`-race` 全绿；*`Alt+M` 快捷键注册表全量收口列后续跟踪* | 2026-12-30 |
| **内环 · L2 像素上限** | `[ ]` 待 L2 实机像素审验 | 模态叠层时底层零 Tooltip 穿帮、聚焦环准确归位至原编辑器/按钮实机 `@2x` 验收 | 2026-12-30 |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 真实源码缺口清单（全部核验至 `AsterLab@697063d` / `AsterUI@a0c7371`）

| # | 严重度 | 核验源码位置 | 实查缺口与影响 |
|---|---|---|---|
| **G-XC10-1** | **P0 `LayerStack` 大量缺漏且回调破坏响应链** | `internal/shell/commands_registry.go:196-220` & `internal/uikit/kit/layer_stack.go:13-74` | ① `registerShellOverlays()` 仅注册了 9 个层，**完全漏掉**：备料速记本（`FE-2026-010`）、媒体/SVG 灯箱（`asternous.go:2403, 2520`）、同步冲突与安全弹窗（`sync_modals.go:123, 389`）、日历/内嵌块拖拽取消（`XC-2026-005`）、AsterNous 根层 Overlay（`asternous.go:2665, 2755`）；② 已注册回调直接写裸布尔（如 `s.PaletteOpen = false` / `s.GlobalSearchOpen = false`），漏调 `openSig.Set(false)` 与 `closePalette()` 焦点归位；③ `LayerStack.Register` 按调用顺序追加（`layer_stack.go:26-38`），**没有 `LayerTier` 与 `OpenSeq`**，先注册的顶层会盖住后打开的嵌套弹窗。 |
| **G-XC10-2** | **P0 多套 `Esc` 监听器相互穿透竞争** | `shell.go:1347`, `command_palette.go:621-622`, `search_modal.go:412`, `sync_modals.go:123, 389`, `asternous.go:2755`, `calendar.go:720`, `calendar_day_view.go:1072`, `tour.go:291, 395`, `AsterNous/ui/composer.go:262, 349` | 各面板各自注册 `OnShortcut(0, ui.KeyEscape)`、`OverlayShortcut(0, ui.KeyEscape)` 与全局 `ui.Shortcut(0, ui.KeyEscape)`，缺乏统一的「单帧单消锁（Single-Consume Latch）」，一次 `Esc` 可能同时关闭两层或误中断流式回复。 |
| **G-XC10-3** | **P1 三处“是否有弹窗打开”判定互相漂移** | `shell.go:846-859` (`AnyModalOpen`), `shell.go:1884-1892` (`hasTooltipBlockingOverlay`), `commands_registry.go:196` (`s.Layers`) | 三处各自手工罗列布尔字段且互不一致：`SyncConflictModalOpen`、`SyncAlertModalOpen`、`nousMediaLightboxStates`、`nousZoomSVGStates` 均未计入 `AnyModalOpen` 与 `hasTooltipBlockingOverlay`（`AsterUI/components/overlays.go:78` `SyncTooltipSuppression`），导致打开这些弹窗时底层 Tooltip 穿透与周视图网格悬停未冻结（`calendar.go:2734-3229`）。 |
| **G-XC10-4** | **P1 `CommandRegistry` 与 `defaultHotkeySpecs` / `handleGlobalShortcuts` 三头割裂** | `commands_registry.go:125-182`, `settings.go:498-517`, `shell.go:1356-1549` | `defaultHotkeySpecs` 声明了 18 个快捷键，`commands_registry.go` 仅注册了 9 个；`shell.go` 另有 `Ctrl+Tab` / `Ctrl+Shift+Tab`（`:1439-1445`）、`Ctrl+=` / `Ctrl+-` / `Ctrl+0`（`:1531-1548`）及 `Ctrl+Shift+Z`（`:1516`）硬编码绑定；**实查 `doc.materials_steno`（`Alt+M`）仅在 `settings.go:511` 声明，在 `shell/` 中完全没有任何快捷键绑定！** |
| **G-XC10-5** | **P1 弹窗关闭时焦点丢失（仅 `command_palette` 做了归位）** | `command_palette.go:367-387` vs `search_modal.go:412`, `settings.go:26-42`, `sync_modals.go:123, 389` | 只有 `closePalette()` 做了响应式 `openSig.Set(false)` + `ctx.Post` `fallbackFocusEl` 兜底归位；`search_modal`、`CloseSettings`、`sync_modals` 关闭时均直接 `s.Invalidate()`，关闭后焦点掉空。 |

### 待用户拍板的设计决策（Decisions）

| 决策 ID | 议题 | 推荐方案 | 备选方案 |
|---|---|---|---|
| **D-XC10-1** | 同一帧内 `Esc` 退栈的严格分层顺序（由顶到底，每次 `Esc` 只退 1 层） | **(Recommended)** 固化 **10 级权威退栈优先级**（见 §1.2 表）：IME → 快捷键录制/拖拽取消 → 右键/悬浮卡/补全 → 备料速记本 → 阻塞模态与嵌套子层 → 媒体/SVG 灯箱 → 面板子视图回退 → 主模态框 → AsterNous 子层/停止流式 → 编辑器局部高亮清除。 | 全部交由 MyGo 控件自由竞争 `KeyEscape`（缺点：顺序不可控、经常双层穿透）。 |
| **D-XC10-2** | 弹窗关闭后的焦点归位机制 | **(Recommended)** 在 `LayerStack` 引入 **焦点保存栈（Focus Restoration Stack）**：每层从关闭切至打开时捕获当前活跃 `ui.Element` 与编辑器 `(tabID, caretByteOffset)`；出栈时走响应 Signal 关闭，并在下帧 `c.Post` 优先还原锚点元素（失效则降级至「当前活跃编辑器 → `fallbackFocusEl`」）。 | 各自写 `c.Post` 补丁（缺点：必然遗漏新弹窗，焦点反复回归损坏）。 |

---

## 1. 单一权威协议设计

### 1.1 升级版 `kit.LayerStack` Go 接口契约

```go
// AsterLab/prototypes/mygo-run/internal/uikit/kit/layer_stack.go
package kit

import "github.com/egoist/mygo/ui"

// LayerTier 决定 Esc 退栈优先级（数值越高越先消费）。
type LayerTier uint8

const (
    TierEditorLocal   LayerTier = 10 // 编辑器内联搜索高亮/多选区清除
    TierNousComposer  LayerTier = 15 // AsterNous 子智能体钻取/追问跳过/流式停止（仅聚焦 Composer）
    TierModalMain     LayerTier = 20 // 设置 / Ctrl+O / Ctrl+P / Ctrl+Shift+F / KRT / 储藏室盒位 / Tour
    TierLightbox      LayerTier = 30 // 图库灯箱 / SVG / 媒体灯箱
    TierModalNested   LayerTier = 40 // 设置内嵌 /login /model / 插件详情 / 同步冲突与安全阻塞弹窗
    TierFloatingTool  LayerTier = 50 // 备料速记本 (Alt+M)
    TierPopoverMenu   LayerTier = 60 // ContextMenu / [[双链]]悬浮卡 / @ 或 / 补全
    TierTransientDrag LayerTier = 70 // 进行中的快捷键录制 / 日历拖选 / XC-2026-005 内嵌块手势取消
)

// FocusAnchor 记录入栈瞬间的焦点现场，供关闭出栈后精准归位。
type FocusAnchor struct {
    Element         ui.Element
    EditorTabID     string
    CaretByteOffset int // 仅 EditorTabID != "" 时有效，若文件已变经安全夹紧恢复
}

type LayerSpec struct {
    ID            string
    Tier          LayerTier
    OpenSeq       uint64      // 单调递增打开序号，同 Tier 内后开者先关
    BlocksTooltip bool        // true 时自动纳入 components.SyncTooltipSuppression
    BlocksCanvas  bool        // true 时自动纳入 Shell.AnyModalOpen 冻结底层悬停/拖选
    OnDismiss     func() bool // 返回 true 表示已消费本次 Esc（如子视图退一级不关闭主层）
}

type LayerStack struct {
    entries        []LayerSpec
    anchors        map[string]FocusAnchor
    nextSeq        uint64
    lastConsumedID string
    lastFrameSeq   uint64
    focusFallback  func(FocusAnchor) // 宿主提供：原 Element 失效时回退至当前编辑器/fallbackFocusEl
}

func (s *LayerStack) BeginFrame()
func (s *LayerStack) Register(spec LayerSpec, open bool)
func (s *LayerStack) CaptureFocus(layerID string, anchor FocusAnchor)
// DispatchEscape 在同一输入事件帧 (frameSeq) 内最多执行 1 次最高 (Tier, OpenSeq) 层的 OnDismiss。
func (s *LayerStack) DispatchEscape(frameSeq uint64, imeComposing bool) bool
func (s *LayerStack) RestoreFocusFor(layerID string, ctx *ui.Context)
func (s *LayerStack) HasBlockingCanvas() bool
func (s *LayerStack) HasBlockingTooltip() bool
func (s *LayerStack) TopID() string
```

- **单一活跃态真源**：
  - `Shell.AnyModalOpen()`（`shell.go:846`）统一收敛为 `s.ExternalModalOpen || (s.IsExternalModalOpen != nil && s.IsExternalModalOpen()) || s.Layers.HasBlockingCanvas()`；
  - `Shell.hasTooltipBlockingOverlay()`（`shell.go:1884`）统一收敛为 `s.openShellMenus > 0 || s.Layers.HasBlockingTooltip()`（下发 `components.SyncTooltipSuppression`）；
  - 彻底消灭 3 套手工布尔清单互相漂移的问题。

### 1.2 10 级权威 `Esc` 退栈优先级表

| 优先级 | 归属层 / 场景 | 对应 `LayerTier` | `BlocksCanvas` | `BlocksTooltip` | 消费行为 |
|---|---|---|---|---|---|
| **①** | 中文 IME 组合态（`Composing()==true`） | 系统前置短路 | — | — | **宿主绝对放行**，返回 `false` 交 OS IME 取消候选窗 |
| **②** | 快捷键录制 / 日历拖选 / 内嵌块手势取消（`XC-2026-005`） | `TierTransientDrag (70)` | `false` | `false` | 回滚拖拽草稿或取消录制，0 字节写盘 |
| **③** | 右键 `ContextMenu` / `[[双链]]` 悬浮卡 / `@` 或 `/` 补全 | `TierPopoverMenu (60)` | `false` | `true` | 收起浮窗并保留编辑器焦点 |
| **④** | 备料速记本（`FE-2026-010`, `Alt+M`） | `TierFloatingTool (50)` | `false` | `true` | `OnDismiss` 先从 P.2 退回 P.1，再收起速记本 |
| **⑤** | 同步冲突/安全阻塞弹窗、设置内嵌 `/login`/`/model`、插件详情返回 | `TierModalNested (40)` | `true` | `true` | 仅关顶层子模态，底下的设置/工作区状态零破坏 |
| **⑥** | 全屏媒体/图库/SVG 灯箱（`asternous.go:2403, 2520` / `FE-2026-013`） | `TierLightbox (30)` | `true` | `true` | 关闭灯箱，归还焦点至触发缩略图 |
| **⑦** | 检索/命令面板子视图回退（如命令参数二级页） | `TierModalMain (20)` + `OnDismiss` 局部返回 | `true` | `true` | 仅退回面板顶层，不关闭面板本身 |
| **⑧** | 设置 / `Ctrl+O` / `Ctrl+P` / `Ctrl+Shift+F` / KRT / 储藏室盒位 / Tour | `TierModalMain (20)` | `true` | `true` | 响应式 Signal 关闭并触发焦点归位栈 |
| **⑨** | AsterNous 子智能体钻取 / 追问跳过 / 流式停止（`composer.go:262`） | `TierNousComposer (15)` | `false` | `false` | 仅聚焦 Composer 时响应，绝不穿透关闭父弹窗 |
| **⑩** | 编辑器内联搜索高亮 / 多选区清除 | `TierEditorLocal (10)` | `false` | `false` | 折叠选区或清除高亮，光标原地不动 |

### 1.3 焦点归位契约（Focus Restoration Contract）
1. **入栈捕获**：层状态从 `closed → open` 的跃迁瞬间，调用 `s.Layers.CaptureFocus(id, anchor)`（仅首次打开捕获，重绘帧严禁覆盖已有锚点）。
2. **出栈恢复**：层关闭走响应式 `openSig.Set(false)`（**禁止全树破坏性 `Invalidate()`**），并在下一帧 `ctx.Post(...)` 按以下确定性顺序归位：
   - **优先 1**：`anchor.Element.Valid()` 且未处隐藏态 → `anchor.Element.Focus(ui.FocusOptions{NoRing: true})`；
   - **优先 2**：若 `anchor.EditorTabID != ""` 且该标签仍打开 → 聚焦其编辑器并按最新长度安全夹紧恢复 `CaretByteOffset`；
   - **优先 3**：当前激活标签页主编辑器 → `s.fallbackFocusEl`（`command_palette.go:378`）。
3. **无泄漏清理**：层被外部直接置 `false` 或标签销毁时，下帧 `BeginFrame` 清理对应悬空 `anchors` 条目。

### 1.4 单一快捷键与 `when` 上下文真源（`CommandRegistry`）
- 废除 `settings.go:498`（`defaultHotkeySpecs`）与 `shell.go:1356-1549` 的重复维护，统一收敛至 `kit.CommandSpec` 声明式单真源表（新增 `Configurable bool` 与平台适配渲染）：
  - `Settings -> 快捷键` 读取此表生成分组列表与冲突检测（经 `hotkeys.go:88-115` `formatKeyShortcutAccelerator` 支持 `Ctrl+\` 等标点键往返持久化）；
  - `Ctrl+P` 命令面板读取此表渲染标题、分类与快捷键胶囊；
  - `Shell.handleGlobalShortcuts()` 遍历此表统一绑定（含补齐缺失的 `doc.materials_steno` `Alt+M`），并内置前置守卫：① **IME 守卫**（`Composing()==true` 放行非修饰键与导航键）；② **文本输入守卫**（`c.FocusTakesText()==true` 不劫持 `F2`/`Del`/`Ctrl+Z`/`Ctrl+Y`）。

---

### 1.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

- **适用性声明**：**不适用**物理量纲计算与统计拟合（本协议为全局 `LayerStack`、`Esc` 退栈与跨端快捷键路由）。
- **科学安全护栏**：① `Esc` 逐层退栈必须先保护中文 IME 组合态与未保存科学表单草稿（取消拖拽/关闭弹层绝不静默提交或清空已有合法参数，`SCI-002.5`）；② 高优先级安全审批/封存弹窗压栈时，底层表单快捷键与拖拽彻底冻结（`SCI-005.1` / `SCI-005.3`）。

---

## 2. 六轴组合交叉矩阵 & 反重复定义边界表

### 2.1 六轴组合交叉矩阵（本 XC-RFC 必签表）

| 组合轴 | 明确不变量 | 覆盖回归测试 |
|---|---|---|
| **× 插入/创建路径 × 全局快捷键** | 新建实验 / 打开弹窗 / 切换标签时，快捷键聚焦不误触底层的 `/ ` 菜单或展开非光标处 YAML | `TestXC010_HotkeyTransitionsSafeCaret` |
| **× 拖拽手势 × `Esc` 优先级（与 `XC-2026-005` 联动）** | 在设置/弹窗底层或文档中拖拽孔板/日历时间段时按 `Esc`：`TierTransientDrag (70)` 优先消费并回滚草稿，底层模态框不被误关闭 | `TestLayerStack_10TierEscapeUnwindNoDoubleConsume` |
| **× 中文 IME 组合态 × `Esc` / `Enter` / 导航键** | 在命令面板、全文搜索、编辑器、Composer 拼音组合期按 `Esc`：仅取消 OS 候选词，弹窗与流式回复零关闭、零中断 | `TestHotkeys_IMECompositionNeverHijacked` |
| **× 嵌套叠层 × 单帧单消与 Tooltip 抑制** | 同时打开编辑器 → 设置 → `/model` → 右键菜单：底层零 Tooltip 穿帮、日历周网格悬停冻结；连按 3 次 `Esc` 严格逐层关闭（单帧绝不双消） | `TestLayerStack_SingleSourceAnyModalAndTooltipSuppression` |
| **× 关闭出栈 × 焦点归位与 Undo/Redo** | 打开 `Ctrl+P` / `Ctrl+Shift+F` / 设置 / 同步弹窗后按 `Esc` 关闭，焦点精准归回原编辑器光标偏移，紧接按 `Ctrl+Z` 或打字零丢失 | `TestLayerStack_FocusRestorationAfterDismiss` |
| **× 全量快捷键一致性 & 标点键持久化** | `CommandRegistry` 与设置页、命令面板、`handleGlobalShortcuts` 100% 对齐（含 `Alt+M`），`Ctrl+\` 可解绑并重新录制往返持久化 | `TestHotkeys_SingleRegistryParityAndBackslashRoundTrip` |

### 2.2 反重复定义边界表（消费域只引用、严禁另起炉灶）

| 消费 RFC | 本协议承担的职责 | 消费 RFC 只需做的接线 |
|---|---|---|
| [`FE-2026-001`](FE-2026-001-editor-context-menu.md) / [`FE-2026-004`](FE-2026-004-wikilink-hover-preview.md) | `TierPopoverMenu (60)` 退栈与 Tooltip 抑制 | 注册 `LayerSpec{Tier: TierPopoverMenu, BlocksTooltip: true}` |
| [`XC-2026-005`](XC-2026-005-inline-block-gesture-arbitration.md) / [`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md) | `TierTransientDrag (70)` 取消拖拽/手势 | 开始拖拽注册 `TierTransientDrag`，`Esc` 回滚草稿 |
| [`FE-2026-010`](FE-2026-010-floating-prep-pad.md) | `Alt+M` 绑定 + `TierFloatingTool (50)` 退栈 | `OnDismiss` 先从 P.2 退回 P.1 再收起速记本 |
| [`FE-2026-013`](FE-2026-013-gallery-and-lightbox.md) | `TierLightbox (30)` 退栈 + 冻结底层画廊 | 打开灯箱注册 `TierLightbox{BlocksCanvas: true, BlocksTooltip: true}` |
| [`FS-2026-018`](FS-2026-018-search-and-command-palette.md) | `Ctrl+O`/`Ctrl+P`/`Ctrl+Shift+F` 互斥、子视图退栈与归焦 | `OnDismiss` 子视图退回顶层，再关面板自动归焦 |
| [`FS-2026-020`](FS-2026-020-plugin-host-protocol.md) / [`FE-2026-021`](FE-2026-021-settings-and-model-hub.md) | 设置主层 + 插件详情返回 + 嵌套 `/login` `/model` | 嵌套层注册 `TierModalNested (40)`，零破坏底层态 |
| [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md) / [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) | 同步冲突/安全阻塞弹窗栈顶优先与底层冻结 | 注册 `LayerSpec{Tier: TierModalNested, BlocksCanvas: true, BlocksTooltip: true}` |
| [`FS-2026-023`](FS-2026-023-asternous-agent-surface.md) | AsterNous 根层 Overlay 与 Composer `Esc` 秩序 | 统一走 `LayerStack`，消除 3 处 `Esc` 竞态 |

---

## 3. 内环：双层验收门禁（L1 + L2）

- [x] **L1（Wave 0 核心已通过）**：`internal/shell/layer_stack_arbiter.go` + `layer_stack_arbiter_test.go`（`TestXC010_10TierEscapeUnwindOrderAndSingleConsume`、`TestXC010_SameTierOpenSeqAndFocusRestoration`、`TestXC010_SyncModalsLayerStackRegistrationAndBlocking`）在 `go test -race` 全绿。*后续可继续补全 `CommandRegistry` 全量快捷键对齐（含 `Alt+M`）测试。*
- [ ] **L2**：待 L2 实机像素审验（真实窗口实测连开设置 → `/model` → 按 `Esc` 回设置 → 按 `Esc` 回编辑器立即打字，确认光标零丢失且零残余 Tooltip）。

---

## 4. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 跨城域架构审计 | 多套 `Esc` 竞争、3 套弹窗活跃态清单漂移、`LayerStack` 漏注同步/灯箱/速记本/AsterNous 浮层、仅 `command_palette` 做了焦点归位、快捷键表 3 处重复维护 | `commands_registry.go:196`、`kit/layer_stack.go`、`shell.go:846,1347,1884`、`settings.go:498` | 覆盖全部 10 个弹窗/浮层消费域 | `TestLayerStack_*` & `TestHotkeys_*` | 按交叉拆分规则独立建档 `XC-2026-010` 并全网双向互链 |
| 2026-12-30 / `697063d` | 补齐全仓精确 `file:line` 核验（新增 `calendar.go:720`、`calendar_day_view.go:1072`、`tour.go:291,395`、`sync_modals.go:389`、`asternous.go:2520,2665`、`AsterNous/ui/composer.go:262,349`）、证实 `Alt+M` 无实际绑定、补充 `FocusAnchor` 契约与六轴交叉矩阵 | 消除 RFC 与当前 HEAD 偏差，对齐 `WORKFLOW_AND_RELEASE.md §1.5` 全部必填项 | `shell/` 全文件 + `AsterNous/ui/composer.go` + `AsterUI/components/overlays.go` | `TestXC010_HotkeyTransitionsSafeCaret`、`TestLayerStack_FocusRestorationAfterDismiss` | 升格为可实施蓝图 |
| 2026-12-30 / `feat/wave0-wave1-p0` | **Wave 0 落地**：新增 `internal/shell/layer_stack_arbiter.go`（10 级 `LayerTier` + `OpenSeq` 单帧单消 + `FocusAnchor` 焦点归位栈），并将 `sync_modals.go` 同步冲突/告警模态框注册至 `LayerStack` | — | `internal/shell/sync_modals.go` | `TestXC010_10TierEscapeUnwindOrderAndSingleConsume`、`TestXC010_SameTierOpenSeqAndFocusRestoration`、`TestXC010_SyncModalsLayerStackRegistrationAndBlocking` | 标为 L1 Verified（待 L2 像素审验） |
