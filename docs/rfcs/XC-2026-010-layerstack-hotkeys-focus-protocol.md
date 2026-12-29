# [XC-2026-010] 全局 `LayerStack` `Esc` 退栈仲裁、跨端快捷键路由与焦点归位协议

- **状态**：`Audited · Ready for Review`（横切基础协议，须先于消费域改造完成拍板）
- **模板类型**：横切交叉架构协议（`XC-RFC` · Cross-Cutting）
- **为何独立拆分（触发全部 3 条拆分条件）**：
  1. **跨 ≥ 10 份 RFC 共享机制**：覆盖右键菜单（`FE-2026-001`）、双链悬浮卡（`FE-2026-004`）、实时日程拖拽（`FS-2026-008`）、悬浮备料速记本（`FE-2026-010`）、图库灯箱（`FE-2026-013`）、快速切换与命令面板（`FS-2026-018`）、插件详情页（`FS-2026-020`）、设置与快捷键中心（`FE-2026-021`）、全端壳层与同步弹窗（`FS-2026-022` / `XC-2026-011`）及 AsterNous 浮层（`FS-2026-023`）。
  2. **多表面控制权冲突**：目前全仓存在 4 套割裂的 `Esc` 监听器与 3 套不一致的弹窗活跃态判定（`s.Layers`、`AnyModalOpen()`、`hasTooltipBlockingOverlay()`），导致一次 `Esc` 误穿透关闭多层或底层 Tooltip 穿帮。
  3. **独立完整状态机**：拥有严格的层叠优先级拓扑、IME 组合态预拦截协议、快捷键单真源表与关闭后焦点归位栈。
- **归属模块**：
  - `AsterLab/prototypes/mygo-run/internal/uikit/kit/{layer_stack.go, commands.go}`
  - `AsterLab/prototypes/mygo-run/internal/shell/{commands_registry.go, hotkeys.go, shell.go, command_palette.go, settings.go, search_modal.go, sync_modals.go, asternous.go}`
  - `AsterUI/components/overlays.go`（`SyncTooltipSuppression`）
- **对标标杆**：Ariakit / React-Aria `DismissableLayer` 栈 × VS Code `KeybindingService` (`when` Context Keys) × Obsidian 零鼠标全键盘退栈流

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 统一退栈与快捷键契约** | `[~]` 已深审待批 | 确定 10 级全局 `Esc` 退栈优先级链 + `CommandRegistry` 唯一快捷键真源 + 焦点锚定归位栈 | 2026-12-29 |
| **中环 · 八维契约与边界表** | `8/8` 已深审 | 消灭 4 套割裂 `Esc` 竞争、统一 `AnyModalOpen`/`TooltipSuppression`/`LayerStack` 单真源、消除 `Invalidate()` 砸焦 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | 多层叠开逐层 `Esc` 退栈测试、IME 组合期全局短路测试、焦点归位断言、全快捷键无冲突契约测试 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | 模态叠层时底层零 Tooltip 穿帮、聚焦环准确归位至原编辑器/按钮实机验收 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 真实源码缺口清单（按严重度排序）

| # | 严重度 | 源码位置 | 实查缺口与影响 |
|---|---|---|---|
| **G-XC10-1** | **P0 `LayerStack` 大量缺漏且回调破坏响应链** | `internal/shell/commands_registry.go:196-220` & `kit/layer_stack.go:13-74` | ① `registerShellOverlays()` 仅注册了 9 个层，**完全漏掉**：备料速记本（`FE-2026-010`）、图库/SVG/媒体灯箱（`FE-2026-013` / `asternous.go:2403`）、同步冲突与安全弹窗（`sync_modals.go`）、储藏室盒位详情、KRT 弹窗、日历拖拽取消（`FS-2026-008`）、AsterNous 根层 Overlay（`/login`/`/model`/`/sessions`）；② 已注册回调直接改裸布尔（如 `s.PaletteOpen = false` / `s.GlobalSearchOpen = false`），**漏调 `openSig.Set(false)` 与 `closePalette()` 焦点归位逻辑**；③ `LayerStack.Register` 按固定代码顺序追加而非真实“打开时间戳/活跃层序”，后打开的底层弹窗会被先注册的层盖住退栈顺序。 |
| **G-XC10-2** | **P0 多套 `Esc` 监听器相互穿透竞争** | `shell.go:1347`, `command_palette.go:621-622`, `search_modal.go:412`, `sync_modals.go:123`, `asternous.go:2755`, `AsterNous/ui/composer.go:262` | 各面板各自注册 `OnShortcut(0, KeyEscape)`、`OverlayShortcut(0, KeyEscape)` 与全局 `ui.Shortcut(0, KeyEscape)`，缺乏统一的「已消费（handled）单帧去重锁」，导致按一次 `Esc` 可能同时关闭上层子视图和下层父弹窗（或同时关掉 AsterNous 浮窗并误中断流式回复）。 |
| **G-XC10-3** | **P1 三处“是否有弹窗打开”判定互相漂移** | `shell.go:846-859` (`AnyModalOpen`), `shell.go:1884-1892` (`hasTooltipBlockingOverlay`), `commands_registry.go:196` (`s.Layers`) | 三处各自手工罗列十几枚布尔字段且互不相同：`SyncConflictModalOpen`、`SyncAlertModalOpen`、`nousMediaLightbox`、`nousZoomSVG` 均未计入 `AnyModalOpen` 与 `hasTooltipBlockingOverlay`，导致这些弹窗打开时底层 Tooltip 穿透与周视图网格悬停未冻结。 |
| **G-XC10-4** | **P1 `CommandRegistry` 与 `defaultHotkeySpecs` / `handleGlobalShortcuts` 三头割裂** | `commands_registry.go:125-179`, `settings.go:498-517`, `shell.go:1356-1549` | `defaultHotkeySpecs` 声明了 18 个快捷键，`commands_registry.go` 仅注册了 9 个，且 `shell.go` 另有 `Ctrl+Tab`/`Ctrl+Shift+Tab`/`Ctrl+=`/`Ctrl+-`/`Ctrl+0` 硬编码注册，三处重复维护极易漂移（例如 `doc.materials_steno` `Alt+M` 在 `settings.go:511` 声明却未在 `shell.go` 统一绑定）。 |
| **G-XC10-5** | **P1 弹窗关闭时焦点丢失（仅 `command_palette` 做了归位）** | `command_palette.go:367-387` vs `search_modal.go:412`, `settings.go:26-42`, `sync_modals.go:123` | 只有 `closePalette()` 做了响应式关闭 + `fallbackFocusEl` 兜底归位；`search_modal`、`settings`、`sync_modals`、`krt_modal` 关闭时均直接 `s.Invalidate()`，关闭后焦点掉回空（桌面无法直接继续打字或按快捷键）。 |

### 待用户拍板的设计决策（Decisions）

| 决策 ID | 议题 | 推荐方案 | 备选方案 |
|---|---|---|---|
| **D-XC10-1** | 同一帧内 `Esc` 退栈的严格分层顺序（由顶到底，每次 `Esc` 只退 1 层） | **(Recommended)** 固化 **10 级权威退栈优先级**：① 中文 IME 组合态（系统自消，宿主绝对放行）→ ② 快捷键录制/行内拖拽取消（`rightCalDrag`/`DragSession`）→ ③ 上下文菜单与轻量悬浮浮窗（`kit.ContextMenu` / `[[双链]]` 预览卡 / `@` 补全 / `/` 菜单）→ ④ 备料速记本翻页/收起（`FE-2026-010`）→ ⑤ 阻塞模态与嵌套子层（同步冲突/安全弹窗、设置内嵌 `/login`/`/model`、插件详情返回列表）→ ⑥ 全屏媒体灯箱（图库/SVG/媒体）→ ⑦ 检索/命令面板子视图回退 → ⑧ 检索/命令面板/设置/KRT/储藏室盒位主模态框 → ⑨ AsterNous 子智能体钻取/追问跳过/流式停止（仅聚焦 Composer 时）→ ⑩ 编辑器多选区/搜索高亮清除。 | 全部交由 MyGo 控件自由竞争 `KeyEscape`（缺点：顺序不可控、经常双层穿透）。 |
| **D-XC10-2** | 弹窗关闭后的焦点归位机制 | **(Recommended)** 在 `LayerStack` 引入 **焦点保存栈（Focus Restoration Stack）**：每当任意模态/浮层入栈时自动捕获当前活跃 `ui.Element`（及编辑器的 `(tabID, caretByteOffset)`）；出栈时通过响应 Signal 关闭而非破坏性全树 `Invalidate()`，并在下帧 `c.Post` 优先还原保存的元素，若元素已卸载则按次序降级至「当前激活编辑器 → `fallbackFocusEl`」。 | 仅依靠各弹窗各自写 `c.Post` 补丁（缺点：必然遗漏新弹窗，焦点反复回归损坏）。 |

---

## 1. 单一权威协议设计

### 1.1 升级版 `kit.LayerStack`（支持层级、Z-Order 与焦点锚定）
```go
type LayerTier uint8

const (
    TierEditorLocal   LayerTier = 10 // 编辑器内联搜索/选区清除
    TierModalMain     LayerTier = 20 // 设置 / Ctrl+O / Ctrl+P / Ctrl+Shift+F / KRT / 储藏室盒位
    TierLightbox      LayerTier = 30 // 图库灯箱 / SVG / 媒体灯箱
    TierModalNested   LayerTier = 40 // 设置内嵌 /login /model / 插件详情 / 同步冲突与安全阻塞弹窗
    TierFloatingTool  LayerTier = 50 // 备料速记本 (Alt+M)
    TierPopoverMenu   LayerTier = 60 // ContextMenu / [[双链]]悬浮卡 / @ 或 / 补全
    TierTransientDrag LayerTier = 70 // 进行中的快捷键录制 / 日历或块拖拽取消
)

type LayerSpec struct {
    ID            string
    Tier          LayerTier
    BlocksTooltip bool      // true 时自动纳入 SyncTooltipSuppression
    BlocksCanvas  bool      // true 时自动纳入 AnyModalOpen 冻结底层悬停/拖选
    OnDismiss     func() bool // 返回 true 表示已消费本次 Esc（如子视图回退一级但不关闭自身）
}
```
- **单帧单消锁（Single-Consume Latch）**：`LayerStack.DispatchEscape(frameSeq uint64)` 在同一输入事件帧内最多执行 **1 次**最高 `(Tier, OpenSeq)` 层的 `OnDismiss()`，彻底物理杜绝多监听器双重穿透。
- **单一活跃态真源**：
  - `Shell.AnyModalOpen()` 彻底收敛为 `s.Layers.HasBlockingCanvas()`；
  - `Shell.hasTooltipBlockingOverlay()` 彻底收敛为 `s.Layers.HasBlockingTooltip()`；
  - 从根上消灭 3 套布尔清单互相漂移的维护灾难。

### 1.2 单一快捷键与 `when` 上下文真源（`CommandRegistry`）
- 废除 `settings.go:498`（`defaultHotkeySpecs`）与 `shell.go:1356` 的重复定义，将全应用全部快捷键收敛为一份声明式 `CommandSpec` 表（含 `ID`、`Title`、`Group`、`DefaultShortcut`、`Configurable`、`When(CommandContext)`、`Run`）：
  - `Settings -> 快捷键` 读取此表生成分组列表与冲突检测（使用 `formatKeyShortcutAccelerator` 支持 `Ctrl+\` 等全部标点键）；
  - `Ctrl+P` 命令面板读取此表生成核心命令与快捷键胶囊；
  - `Shell.handleGlobalShortcuts()` 遍历此表统一注册绑定，并内置统一前置守卫：
    1. **IME 守卫**：若当前焦点文本控件 `Composing()==true`，**所有非 `Cmd/Ctrl` 单键与导航键直接放行给 OS IME**；
    2. **文本输入守卫**：`F2`/`Del`/`Ctrl+Z`/`Ctrl+Y` 等键在 `c.FocusTakesText()==true` 时不劫持原生输入框编辑；
    3. **平台适配**：macOS 自动映射 `Cmd` 显示为 `⌘`、Windows/Linux 显示为 `Ctrl+`。

### 1.3 反重复定义边界表（消费域只引用、严禁另起炉灶）

| 消费 RFC | 本协议承担的职责 | 消费 RFC 只需做的接线 |
|---|---|---|
| [`FE-2026-001`](FE-2026-001-editor-context-menu.md) / [`FE-2026-004`](FE-2026-004-wikilink-hover-preview.md) | `TierPopoverMenu` `Esc` 退栈与 Tooltip 抑制 | 注册 `LayerSpec{Tier: TierPopoverMenu}` |
| [`FS-2026-008`](FS-2026-008-live-schedule-sidebar.md) | `TierTransientDrag` 取消拖选时间段 | 拖拽开始注册 `TierTransientDrag`，`Esc` 回滚草稿 |
| [`FE-2026-010`](FE-2026-010-floating-prep-pad.md) | `Alt+M` 绑定 + `TierFloatingTool` 翻页/收起退栈 | `OnDismiss` 先从 P.2 退回 P.1 再收起速记本 |
| [`FE-2026-013`](FE-2026-013-gallery-and-lightbox.md) | `TierLightbox` 退栈 + 冻结底层画廊 | 打开灯箱注册 `TierLightbox` |
| [`FS-2026-018`](FS-2026-018-search-and-command-palette.md) | `Ctrl+O`/`Ctrl+P`/`Ctrl+Shift+F` 互斥、子视图退栈与焦点归位 | `OnDismiss` 子视图退回顶层，再关面板由 `LayerStack` 自动归焦 |
| [`FS-2026-020`](FS-2026-020-plugin-host-protocol.md) / [`FE-2026-021`](FE-2026-021-settings-and-model-hub.md) | 设置弹窗 + 插件详情返回 + 嵌套 `/login` `/model` 退栈 | 嵌套层注册 `TierModalNested`，零破坏设置页底层态 |
| [`FS-2026-022`](FS-2026-022-shell-responsive-feedback.md) / [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) | 同步冲突/安全阻塞弹窗栈顶优先与底层冻结 | 注册 `TierModalNested{BlocksCanvas: true, BlocksTooltip: true}` |
| [`FS-2026-023`](FS-2026-023-asternous-agent-surface.md) | AsterNous 根层 Overlay 与 Composer 内部 `Esc` 秩序 | 统一走 `LayerStack`，消除 3 处 `Esc` 竞态 |

---

## 2. 内环：双层验收门禁（L1 + L2）
- [ ] **L1**：`TestLayerStack_10TierEscapeUnwindNoDoubleConsume`（同时打开编辑器 → 设置 → `/model` → 上下文菜单，连按 3 次 `Esc` 严格逐层关闭，最终焦点精准归回原编辑器光标偏移）。
- [ ] **L1**：`TestLayerStack_SingleSourceAnyModalAndTooltipSuppression`（验证同步冲突弹窗、灯箱、备料速记本自动触发 `AnyModalOpen` 与 Tooltip 抑制）。
- [ ] **L1**：`TestHotkeys_SingleRegistryParityAndBackslashRoundTrip`（验证 `CommandRegistry` 与设置页、命令面板、`handleGlobalShortcuts` 100% 同步，且 `Ctrl+\` 可解绑并重新录制）。
- [ ] **L1**：`TestHotkeys_IMECompositionNeverHijacked`（所有输入框在中文预编辑态按 `Esc`/`Enter`/`Backspace`/`↑↓` 零劫持）。
- [ ] **L2**：真实窗口实测连开设置 → `/model` → 按 `Esc` 回设置 → 按 `Esc` 回编辑器立即打字，确认光标零丢失且零残余 Tooltip。

---

## 3. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 跨城域架构审计 | 4 套 `Esc` 竞争、3 套弹窗活跃态清单漂移、`LayerStack` 漏注同步/灯箱/速记本/AsterNous 浮层、仅 `command_palette` 做了焦点归位、快捷键表 3 处重复维护 | `commands_registry.go:196`、`kit/layer_stack.go`、`shell.go:846,1347,1884`、`settings.go:498` | 覆盖全部 10 个弹窗/浮层消费域 | 待落 `TestLayerStack_*` & `TestHotkeys_*` | 按交叉拆分规则独立建档 `XC-2026-010` 并全网双向互链 |
