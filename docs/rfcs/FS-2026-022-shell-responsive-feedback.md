# [FS-2026-022] 全端壳层、3.2K 高分屏与移动端 `402×874` 交互、两级克制反馈体系

- **状态**：`Audited · Ready for Review`（壳层 3.2K 密度断点、轻提示定位与移动端底栏交互改动前须交付 Prototype）
- **模板类型**：前后端混合全链路需求（`FS-RFC`）
- **归属模块**：
  - 桌面与移动壳层：`AsterLab/prototypes/mygo-run/internal/shell/{shell.go, mobile.go, mobile_sci_panel.go, right_drawer.go, sync_modals.go, commands_registry.go}` + `mobile_lifecycle.go`
  - 设计系统与反馈原语：`AsterUI/components/overlays.go`（`ToastsWithRightInset`、`Dialog`）+ `AsterUI/tokens/tokens.go` + `internal/theme/theme.go` + `internal/uikit/kit/toast.go`
- **对标标杆**：Obsidian Desktop（悬浮圆角岛 + 极轻右上角半透明 Notice）× Obsidian iOS / Apple HIG（`402×874` 真全面屏方向手势、键盘锚定卡片与纯黑 `Scrim`）
- **关联与横切互链**：
  - 横切协议（禁止在本 RFC 重复定义）：
    - [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) — 全局 `LayerStack` `Esc` 退栈仲裁、跨端快捷键路由与焦点归位
    - [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) — 跨设备离线同步、防篡改拦截与同步冲突解决协议（本 RFC 仅负责两级反馈视觉容器与模态壳层规范）
    - [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md) — 底部状态栏全球多路计时坞
  - 关联文档：[`FE-2026-021`](FE-2026-021-settings-and-model-hub.md)（外观主题/密度/缩放配置）、[`FE-2026-010`](FE-2026-010-floating-prep-pad.md)（备料速记本跨视图浮窗）、[`FE-2026-013`](FE-2026-013-gallery-and-lightbox.md)（移动端灯箱手势）

```yaml rfc-status
module: "检索、插件与 AI 壳层"
ceo_summary: "已完成全端壳层与两级克制反馈深审；待拍板 3.2K 默认密度与顶部红条清零方案后落地。"
rings:
  outer: partial
  middle: done
  l1: todo
  l2: todo
rigor:
  six_dim: done
  domain: na
open_gaps: 6
ceo_decisions:
  - id: "D-022-1"
    question: "3.2K 高分屏首次启动的默认界面密度？"
    options:
      - "推荐：大屏自动推荐舒适密度（~1.08×），保留用户手动优先"
      - "始终默认标准密度"
  - id: "D-022-3"
    question: "顶部存盘失败红字条 s.Error 的收敛形态？"
    options:
      - "推荐：彻底删除顶部红条，瞬时走右上轻提示、持续阻塞走中性模态"
      - "保留顶部细横幅"
verified_commit: "b144983"
```

---

## 0. 外中内环实时进度看板

| 环层 | 当前状态 | 签收要点 / 阻塞项 | 更新日期 |
|---|---|---|---|
| **外环 · 全端壳层与反馈分级闭环** | `[~]` 已深审待批 | 桌面三栏悬浮岛 + 3.2K 舒适密度 + 移动端 `402×874` 原生手势 + 两级克制反馈（右上轻提示 vs 居中模态解决面板） | 2026-12-29 |
| **中环 · 内核与前端八维契约** | `8/8` 已深审 | 清除残留内联红条与双轨旧 Toast 渲染器；修正 3.2K 宽屏内容行宽与侧栏比例；修复移动端双层 `SafeArea` 风险与轻提示动态避让 | 2026-12-29 |
| **内环 · L1 机器下限** | `[ ]` 待实施 | `3.2K / 1440 / 960 / 402` 四视口无溢出版面测试、Toast 避让右轨与穿透点击测试、移动端方向手势与 `SafeArea` 断言 | — |
| **内环 · L2 像素上限** | `[ ]` 待实施 | `3.2K` 舒适密度 + `402×874` iOS/Android 浅/深/纯黑 `@2x` 真实窗口截图逐张审验 | — |

---

## 0.5 现有代码缺口审计 & 待拍板设计决策（需用户确认）

### 真实源码缺口清单（按严重度排序）

| # | 严重度 | 源码位置 | 实查缺口与影响 |
|---|---|---|---|
| **G-022-1** | **P0 残留双轨旧 Toast 与顶部红字横幅** | `internal/uikit/kit/toast.go:164-241` & `internal/shell/shell.go:1848-1853` | ① `kit.ToastQueue.Render` 仍是旧版厚重深黑胶囊（`bg := tok.Text`、`Right(Spacing16)` **不避让 36px 右侧工具轨**、且最多堆 3 条），与实际生效的 `AsterUI/components/overlays.go:385`（`ToastsWithRightInset` 半透明纸面轻提示、避让右轨+右抽屉、限 2 条）并存造成维护隐患与视觉分裂；② `shell.go:1848-1853` 在主窗口顶部仍保留 `if s.Error != ""` 裸红字横幅，违反 `DESIGN_SYSTEM.md` §5（禁止页面内铺设红横幅，应按阻碍性分级收敛至轻提示或居中解决模态框）。 |
| **G-022-2** | **P1 `ToastsWithRightInset` 静态 `extraRight` 滞后 & 备料速记本重叠** | `internal/shell/shell.go:1873-1880` & `AsterUI/components/overlays.go:385-419` | ① `ToastsWithRightInset(extraRight)` 的 `extraRight` 仅在 `pageLookKey` 重建外层闭包时捕获一次，当用户只开关右抽屉（不改主题/密度）且无整页重建时，右上角轻提示的 `Right` 偏移不会动态平滑左移避让刚打开的 300px/360px 右抽屉；② 当右缘悬浮「备料速记本」（`FE-2026-010`，`Top 15%` 宽 `320px`）滑出时，右上角轻提示未感知其占宽，可能与速记本顶缘重叠。 |
| **G-022-3** | **P1 3.2K 高分屏舒适密度缺少视口自适应策略** | `internal/shell/shell.go:979-980, 1107-1126, 1687` & `AsterUI/tokens/tokens.go` | 在 `3.2K`（3200×2000 @2x = 1600×1000 DIP 或 1.5x = 2133×1333 DIP）高分屏上：① 默认 `DensityDefault` 下若用户未手动调缩放，左侧栏 `260px` 与右抽屉 `300px` 在 2133 DIP 宽屏下显得偏窄，而主编辑区若无舒适阅读最大列宽上限则行长过长；② 尚无基于屏幕逻辑尺寸/高分屏的默认「舒适密度」自动建议或清晰阶梯断点定义。 |
| **G-022-4** | **P1 桌面壳层两套平行窗口定义残留** | `internal/shell/shell.go:929-989` | `NewWindow()` 先构造了旧式 `s.window = kit.NewSidebarShell(...)`（硬编码 `SidebarWidth: 260`），紧接着又构造了真正挂载的 `s.desktopWin = mygo.NewWindow(...)`（走 `RenderSplitView()`）。两套窗口并存导致 `s.window` 成为历史包袱且部分逻辑（如 `setNativeThemeSourceSafe`）混判 `s.window != nil`。 |
| **G-022-5** | **P1 移动端 `402×874` 安全区与键盘交互边界隐患** | `internal/shell/mobile.go:33-40, 120-152` & `AsterUI/components/overlays.go:404` | ① `overlays.go:404` 移动端 Toast 顶距用 `c.SafeArea().Peek().Top + Spacing48 + Spacing12`（静态 `Peek`），若旋转屏幕或刘海安全区变化时未响应式重算；② 移动端全屏二级页（设置/搜索/轻提示）与悬浮底栏玻璃胶囊需统一校验单次 `SafeArea`、滚动收键盘且滚动期严禁重弹键盘、以及 `flingStop = 45 dp/s` 慢滑死区消除。 |
| **G-022-6** | **P2 同步冲突/安全模态框脱离全局 `LayerStack`** | `internal/shell/sync_modals.go:123, 389` & `commands_registry.go:196-220` | `SyncConflictModalOpen` 与 `SyncAlertModalOpen` 既未注册进 `s.Layers`，也未计入 `AnyModalOpen()`（`shell.go:856`）与 `hasTooltipBlockingOverlay()`（`shell.go:1888`），导致冲突弹窗打开时底层周视图仍响应悬浮且底层 Tooltip 可能穿透显示（统一归入 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) 治理）。 |

### 待用户拍板的设计决策（Decisions）

| 决策 ID | 议题 | 推荐方案 | 备选方案 |
|---|---|---|---|
| **D-022-1** | 3.2K 高分屏（逻辑宽 `≥ 1920 DIP` 或物理 `≥ 2880px`）默认密度与阅读列宽策略 | **(Recommended)** 保留用户手动密度优先；首次启动检测大屏/高分屏时推荐 `DensityComfortable`（舒适，字号/行高/内边距微抬 ~1.08×），同时正文单栏编辑区保持 `max-width: 780–840px` 居中纸面（科学宽表/孔板可局部突破至 `min(1120px, 100%)`），既不显空旷也不拉成超长一行。 | 始终锁死 `DensityDefault` 与无上限满屏行宽（缺点：3.2K 屏下文字小且单行 180 字难以阅读）。 |
| **D-022-2** | 桌面右上角轻提示的动态避让优先级 | **(Recommended)** 将 `extraRight` 升级为响应式 `*ui.Signal[float32]`：实时取 `rightRail(36px) + Spacing8 + max(rightDrawerWidthIfOpen, stenoPadWidthIfOpen)`，并开启短弹簧位移平滑让位，**永远不遮挡右轨图标、右抽屉顶栏或备料速记本**。 | 轻提示永远固定在窗口最右上角压盖右抽屉顶栏（缺点：遮挡右抽屉关闭/切换按钮）。 |
| **D-022-3** | 顶部 `s.Error` 存盘失败红字条的收敛形态 | **(Recommended)** 彻底删除 `shell.go:1848` 顶部红字条：瞬时/可自动重试的写盘提示走右上角轻提示；持续性目录无权限或磁盘已满等**阻碍性写盘失败**直接弹出克制中性模态解决面板（说明“当前内存草稿完好未丢 + 原因 + 重试/另存为”）。 | 保留顶部红字横幅（违背 `DESIGN_SYSTEM.md` §5 禁铺横幅红线）。 |

---

## 1. 目标、成熟产品对标与 Non-Goals

### 核心目标（In-Scope）
1. **桌面悬浮圆角岛壳层（`3.2K / 1440 / 960`）**：
   - 外侧 `40px` 无框左侧图标轨（Ribbon）+ `36px` 右侧工具轨 + 中央三栏统一 `12px` 圆角悬浮岛（左「实验库」/ 中「主工作区」/ 右「伴随抽屉」）配 `8px` 桌面留白沟槽 + `26px` 底部状态栏（左：保存/预览元信息/试剂轻提醒；右：全局多路计时坞，契约见 [`XC-2026-002`](XC-2026-002-global-timer-bus-and-dock.md)）。
   - 窄桌面（`< 1040 DIP`）互斥自动折叠对侧边栏，保证主编辑区始终保有可用宽度（`≥ 520px`）。
2. **移动端原生 `402×874`（`< 680dp`）交互架构**：
   - 真全面屏单次 `SafeArea` 消化（画布延伸至 Home Indicator 底部零黑边）；
   - 全画布方向手势仲裁（`|dy| >= |dx|` 永远驱动内层竖滚；`|dx| > |dy|` 先给内层横滑容器，空白处右滑拉左实验库、左滑拉右大纲；全屏二级页支持内容区右滑返回）；
   - `flingStop = 45 dp/s` 消除慢滑死区；竖向滚动自动收起软键盘且滚动期严禁重弹；默认以防误触执行态（`ModeLab`）打开文档；底部玻璃悬浮栏支持左右横滑快切进行中实验，随滚动平滑淡出仅改 `PassThrough`/位移/透明度（零离屏材质重建）；编辑微调卡锚定于软键盘正上方（`safeBottom + Spacing8`）。
   - 全弹层遮罩严格使用 `tok.Scrim` 纯黑半透明（浅 `0.28` / 深 `0.56`），禁用 `tok.Text.Alpha(...)`。
3. **全局两级克制反馈体系（`DESIGN_SYSTEM.md` §5）**：
   - **一级 · 非阻碍性轻提示**：唯一走 `components.ToastsWithRightInset(extraRightSig)`（废除旧 `kit.ToastQueue.Render`），右上角半透明纸面浮层 + `1px` 发丝边 + `5px` 克制语义点 + 单行截断 + 自动去重 + 最多同时显示 2 条 + 3.5s 消隐 + 被动正文完全 `IgnoreInput/PassThrough` 透传点击（不挡下方按钮）+ `Undo` 轻动作可点击 + 后台 goroutine 自动 `c.Post` 切主线程。
   - **二级 · 阻碍性错误 / 同步冲突 / 安全拦截模态面板**：统一走 `components.Dialog`（`DialogRadius(18)`、90% 中性纸面、发丝线分隔、单一 Primary CTA），接入 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md) 层叠栈与 [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) 冲突/防篡改协议；所有错误面向科研用户零底层 Go 英文直吐。

### 明确不做（Non-Goals）
- 不在文件树上给冲突文件贴红标，不在页面顶部/卡片内铺红绿警报横幅。
- 不在移动端等比微缩桌面弹窗（移动端全部使用原生 Sheet / 全屏推入页 / 键盘锚定卡）。
- 不在本 RFC 中重复定义同步协议细节（归属 [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md)）或 `Esc` 退栈状态机（归属 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)）。

---

## 2. 外环：面包板业务流（6 步回路）与四档视口契约表

### 2.1 六步业务回路
1. **入口触点**：应用冷启动（按 OS / 窗口宽自动路由桌面壳层或移动壳层）、窗口缩放跨断点（`680dp` / `1040dp` / `1920dp`）、任意后台/前台操作触发 `PushToast` 或阻碍性 `OpenBlockingModal`。
2. **前置防呆**：
   - 后台线程调用 `PushToast` / `OpenSyncAlertModal` 必须自动 `PostUI` 切回 UI 主线程；
   - 同类轻提示在活跃期自动去重刷新计时，防止循环报错刷屏淹没右上角；
   - 移动端切回前台时重新同步 `SafeArea` 与网络/同步状态。
3. **过程反馈**：
   - 窗口尺寸拖拽、抽屉开合与底部胶囊显隐全程使用弹簧物理（`ReduceMotion` 开启时瞬时退化）；
   - 轻提示入场/离场与右偏移避让使用 `PopSpring` 平滑过渡。
4. **终态收敛**：
   - 非阻碍反馈 3.5s 无痕消隐（含 `撤销` 时点击即执行并立刻关闭）；
   - 阻碍模态框（同步冲突/防篡改/写盘失败）必须由用户显式选择清晰动作收敛，绝不静默吞错。
5. **ERP 可恢复错误**：
   - 报错翻译器强制三段式中文：“发生了什么 + 本地实验数据是否安全 + 下一步点哪里”（技术详情折叠于 `技术详情 ▸` 按需展开）。
6. **跨表面同步**：
   - 窗口缩放、密度变更与主题切换同步通知所有打开分屏、右抽屉、悬浮备料速记本与已启用插件。

### 2.2 八列四档视口与反馈分级契约表

| 序号 | 视口 / 反馈级别 | 触发条件 | 布局几何规范 | 安全区 / 避让规则 | 交互与手势 | 动效与退化 | 错误/边界兜底 |
|---|---|---|---|---|---|---|---|
| 1 | **桌面 3.2K 高分屏** | 逻辑宽 `≥ 1920 DIP` 或物理 `≥ 2880px` | 三栏悬浮圆角岛（左 `260–300px` / 中居中文稿 `≤ 820px`、宽组件 `≤ 1120px` / 右 `320–400px`）+ `DensityComfortable` | `RightRail(36) + Spacing8` | 鼠标拖拽分栏宽度、全快捷键 | `MotionFluid` / `ReduceMotion` 瞬退 | 矢量 `SetZoom` 无模糊 |
| 2 | **桌面标准 `1440×900`** | `1040 ≤ W < 1920` | 左 `240–260px` / 中主区 / 右 `300px`（AI/插件 `360px`），岛圆角 `12px`、沟槽 `8px` | 同上 | 左右双栏可同时展开 | `MotionSnappy` / `MotionFluid` | 无水平滚动条溢出 |
| 3 | **桌面窄窗 `960×600`** | `680 ≤ W < 1040` | 打开文档时自动折左栏；开右抽屉自动折左栏（互斥保主区 `≥ 520px`） | 同上 | `Ctrl+B` / `Ctrl+Shift+R` 随时切出 | 同上 | 工具栏次要项折叠入 `⋯` |
| 4 | **移动端 `402×874`** | `W < 680` 或 iOS/Android 原生 | 真全面屏无桌面轨；顶部导航 + 正文默认 `ModeLab` + 底部玻璃悬浮舱 | 根部 1 次 `SafeArea`；浮层独立读 1 次 | 方向手势仲裁 + `flingStop=45dp/s` + 滚收键盘 | `MotionDrawer` / `MotionSheet`（零离屏重建） | 左上/右上图标兜底 |
| 5 | **一级反馈：轻提示** | 保存/同步/复制/撤销等非阻碍事件 | 右上角半透明瓷面 `tok.Surface.Alpha(0.96)` + `1px tok.Line1` + `5px` 语义点，单行 `MaxWidth 340` | 桌面 `Right = 44 + extraRightSig`，`Top = 136`；移动 `Top = SafeTop + 60` | 正文 `IgnoreInput`/`PassThrough` 穿透，仅 `撤销` 按钮可点 | 最多 2 条、去重、3.5s 消隐 | 后台线程自动 `c.Post` |
| 6 | **二级反馈：同步冲突弹窗** | 同步产生双端分叉 | 桌面双卡并排 / `< 680` 竖排堆叠；多冲突顶部横向步进胶囊 | `DialogRadius(18)` + `tok.Scrim` | 本机 / 对端 / 两份都保留 / 稍后处理 | `LiquidDialogTransition` | 详细契约见 `XC-2026-011` |
| 7 | **二级反馈：安全/写盘阻塞弹窗** | 防篡改/回滚/WORM/设备撤销/持续写盘失败 | `MaxWidth 480` 中性纸面卡 + 要点列表 + 折叠「技术详情」 | 居中遮罩禁底层 Tooltip | 单一 Primary CTA + 可选「重新配对 / 重试」 | 同上 | 严禁裸吐 Go 英文错误 |
| 8 | **底部状态栏（桌面 `26px`）** | 桌面常驻底轨 | 左：保存状态点+字数/步骤或资产元信息+静默待确认胶囊；右：全球计时坞（`XC-2026-002`） | 贴窗底全宽 `RailBackground` | 点击待确认胶囊直达右抽屉关联区 | `NumericRoll` 数值滚动 | 窄宽自动优先保保存态与计时坞 |

---

## 3. 中环内核与壳层接口设计

1. **响应式 Toast 右避让信号（`Shell.ToastRightInsetSig`）**：
   - 将 `components.ToastsWithRightInset` 升级支持 `func() float32`（响应式动态追踪），由 `Shell` 汇总 `RightOpen * RightDrawerWidth` 与 `StenoPadOpen * StenoPadWidth` 取最大值，抽屉或备料速记本开合瞬间轻提示自动平滑左移让位。
   - 彻底废弃/删除 `internal/uikit/kit/toast.go:165` 的旧 `Render` 方法（仅保留 `ToastQueue` 数据结构供无头单测断言），统一全产品走 `AsterUI/components.ToastsWithRightInset`。
2. **清理废弃 `s.window` 双窗口残余**：
   - 移除 `shell.go:929-973` 死代码 `kit.NewSidebarShell`，桌面单一窗口以 `s.desktopWin`（`RenderSplitView`）为唯一入口。
3. **移动端 `SafeArea` 与手势物理常量收口**：
   - `overlays.go:404` 改为 `c.SafeArea().Get().Top` 响应式读取；
   - 保持 `flingStop = 45 dp/s`、软键盘弹起阈值 `120dp`、滚动隐藏底栏仅修改 `PassThrough`/位移/透明度。

---

## 4. 中环前端八维完备契约

1. **① `5+N` 状态机**：`DesktopWide(3.2K)` / `DesktopStandard(1440)` / `DesktopNarrow(960)` / `MobilePortrait(402)` / `MobileKeyboardUp` / `FeedbackIdle` / `ToastVisible(1..2)` / `BlockingModalActive`。
2. **② 交互、焦点与 IME**：桌面壳层快捷键与模态 `Esc` 退栈完全委托 [`XC-2026-010`](XC-2026-010-layerstack-hotkeys-focus-protocol.md)；移动端正文竖滚时调用 `DismissKeyboard()` 且滚动惯性未结束前禁止重弹键盘。
3. **③ 防御式 MyGo 布局**：100% `theme.GetTokens`、四档同心圆角（`12px` 悬浮岛、`18px` 弹窗、`8px` 控件）、全部遮罩统一 `tok.Scrim`、`Overflow(Clip)` + `MinWidth(0)` 杜绝任意视口横向溢出。
4. **④ 错误恢复与 Undo**：带 `OnUndo` 的轻提示（如删除实验、批量扣减、重命名标签）支持 3.5–5s 内一键撤销；阻塞弹窗允许安全重试或切换修复入口且永不丢内存草稿。
5. **⑤ 文案与权威词汇红线**：全壳层零英文枚举、零 Go 底层错误（`connectex`/`manifest rollback` 等全经 `formatSyncErrorZH` / `formatIOErrorZH` 翻译）、状态栏状态词严格遵守 `PRODUCT_AND_UX.md` §3 P8 单一词表。
6. **⑥ 单真源与生命周期**：`Shell` 持有唯一窗口上下文 `hostCtx` 与响应式断点信号；`c.Size()` 与 `c.SafeArea()` Watcher 随窗口生命周期清理。
7. **⑦ 横向兄弟清扫清单**：
   | 兄弟表面 / 文件 | 共用模式 | 对齐核查点 |
   |---|---|---|
   | 全部 `PushToast` 调用点（全仓 ~40 处） | 右上角轻提示 | 统一单行中文、严禁传裸 `err.Error()`、后台线程安全 |
   | 全部移动端二级全屏页（设置/搜索/快切/动物房） | 右滑返回 + 单次 `SafeArea` + `tok.Scrim` | 杜绝双倍顶部留白与 `tok.Text.Alpha` 灰蒙遮罩 |
   | 全部模态框（同步/设置/新建文件夹/KRT/引导） | 居中中性纸面 + 接入 `LayerStack` | 统一对齐 `XC-2026-010` 与 `DialogRadius(18)` |
8. **⑧ 六轴组合交叉矩阵**：
   | 组合轴 | 明确不变量 | 覆盖回归测试 |
   |---|---|---|
   | **× 跨断点实时缩放** | 窗口从 `3.2K` 拖缩至 `1440 → 960 → 402` 再拉回，三栏自动折展无崩溃、无残影、无内容溢框 | `TestShell_LiveResizeAcross4Viewports` |
   | **× Toast 避让 × 右抽屉/速记本** | 开合右抽屉或备料速记本时，右上轻提示实时左移避让，且被动提示 100% 穿透点击下方按钮 | `TestToast_DynamicRightInsetAndPassThrough` |
   | **× 后台线程并发推送 × 去重上限** | 10 个后台 goroutine 并发 `PushToast` 零数据竞争（`-race`），同文案去重，屏幕最多 2 条 | `TestToast_ConcurrentPostUIDedupeAndCap2` |
   | **× 阻塞模态框 × 底层冻结** | 同步冲突/安全弹窗打开时 `AnyModalOpen()==true`，底层 Tooltip 与拖拽完全冻结 | `TestSyncModals_FreezeUnderlyingAndEsc` |
   | **× 移动端方向手势 × 软键盘** | `402×874` 下竖滚正文自动收键盘且不误拉左右抽屉；宽表横滑不误触右滑拉库 | `TestMobile_GestureArbitrationAndKeyboardDismiss` |
   | **× 4 主题 × 纯黑暗室遮罩** | 默认/暖纸/深色/纯黑 4 主题下轻提示、悬浮岛沟槽与 `tok.Scrim` 遮罩对比度清晰，零白边/黑边裁切 | `TestShell_4ThemesScrimAndIslandContrast` |

---

### 4.1 科学 × UX 耦合契约（对齐 `home/standards/SCIENTIFIC-RIGOR-CORE.md` `SCI-001`–`SCI-005`）

- **适用性声明**：**不适用**物理量纲计算与统计算法（本组件为跨端壳层、响应式布局与两级反馈系统）。
- **治理边界约束（`SCI-005.2` 全库视觉总锚点）**：① 正文工作区禁止出现刺眼红色告警标签/底框（统一使用中性 `RecessedWell + BorderSubtle`）及冗余菱形/绿勾装饰图标；② Toast 轻提示严禁直吐裸 `err.Error()`、内部错误码或 `pantry://` URI；③ 阻塞模态框打开时冻结底层科学组件拖拽与 Tooltip，防止误操作修改实验数据。

---

## 5. 端到端同步与原子 Undo
- 壳层外观/密度/缩放变更经 [`FE-2026-021`](FE-2026-021-settings-and-model-hub.md) 原子落盘；同步状态与冲突队列由 [`XC-2026-011`](XC-2026-011-offline-sync-and-conflict-resolution.md) 经 `PostUI` 推送至 `Shell` 驱动状态栏微指示与居中解决模态框。

---

## 6. 分阶段里程碑
- **M1（两级反馈纯化）**：删除旧 `kit.ToastQueue.Render` 与顶部 `shell.go:1848` 裸红字条；升级 `ToastsWithRightInset` 支持响应式右偏移信号（避让右轨、右抽屉与备料速记本）。
- **M2（3.2K 密度与桌面壳层瘦身）**：清理 `shell.go` 废弃 `s.window`；落地 3.2K 高分屏舒适密度推荐与正文居中最大列宽策略。
- **M3（移动端 `402×874` 精修）**：修复 `overlays.go` 移动端 `SafeArea` 响应式读取，补全方向手势/软键盘/纯黑遮罩全量自动化回归与 L2 `@2x` 审验。

---

## 7. 内环：双层验收门禁（L1 + L2）
- [ ] **L1**：`go test -race ./internal/shell/...`（含 `mobile_iphone_viewport_audit_test.go`、`mobile_overflow_audit_test.go`、`mobile_touch_e2e_test.go` 及上述 6 项组合矩阵单测）。
- [ ] **L1 静态与渲染门禁**：`check_ui_hygiene.py` 0 违规、`check_mygo_vet.py` 0 违规、`MYGO_CHECK_DAMAGE=1` 全绿、`smoke_real_app.py` Phase A/B 全绿。
- [ ] **L2 实机像素审验**：`3.2K` 舒适密度、`1440×900`、`960×600`、`402×874`（iOS + Android）× 4 主题 `@2x` 截图逐张检查悬浮岛、轻提示避让、同步冲突弹窗与移动端底栏。

---

## 8. PDCA 缺陷反哺进化台账

| 日期 / 版本 | 发现来源 | 根因 | 兄弟清扫 | 新增回归用例 / 门禁 | 规范更新 |
|---|---|---|---|---|---|
| 2026-12-29 / 源码深审 | ① `kit/toast.go` 残留旧黑胶囊渲染器且顶部残留 `s.Error` 红条；② Toast `extraRight` 非响应式、未避让备料速记本；③ 3.2K 缺高分屏舒适密度与阅读列宽契约；④ 同步弹窗未接入 `AnyModalOpen`/`LayerStack` | `kit/toast.go:164`、`shell.go:929,1848,1873`、`overlays.go:385,404`、`sync_modals.go:123` | 清扫全仓 `PushToast` 调用、全移动端二级页 `SafeArea`/`Scrim` 与全部模态框 | 待落 `TestToast_DynamicRightInsetAndPassThrough`、`TestShell_LiveResizeAcross4Viewports` | 本 RFC 立项并双向拆出 `XC-2026-010` / `XC-2026-011` |
